// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/pseudo"
)

// Ersatzanfrage (spec/cooperation.md § 4.4): Ein Anbieter, der den Auftrag
// angenommen hat, aber stumm bleibt – etwa weil er sein Modell erst laden muss
// oder sein Rechner eingeschlafen ist –, hält sonst den Schritt bis zur Frist
// des Auftrags auf. Kommt bis zum Zeitlimit kein erstes Token, geht eine Kopie
// an den nächsten Kandidaten. Wer zuerst Text liefert, gewinnt; der andere
// wird abgebrochen.

// StepCancelled: Status eines Schritts, der abgebrochen wurde, weil die
// Ersatzanfrage (oder der erste Versuch) schneller war. Er zählt weder als
// Erfolg noch als Fehlschlag im Kompetenzprofil.
const StepCancelled = "cancelled"

const (
	// hedgeMin: untere Grenze des gemessenen Zeitlimits; darunter würden
	// kurze Schwankungen schon Kopien auslösen.
	hedgeMin = 15 * time.Second
	// hedgeFloor: kürzeres Zeitlimit (Frist fast abgelaufen): keine Kopie.
	hedgeFloor = 100 * time.Millisecond
	// hedgeFactor: Vielfaches des p90 der Zeit bis zum ersten Token.
	hedgeFactor = 3
	// ttftSamples: so viele Messungen je Agent zählen; ab ttftMinSamples
	// gilt das gemessene Zeitlimit statt der Vorgabe.
	ttftSamples    = 20
	ttftMinSamples = 5
	// ttftAgents: Obergrenze der Agenten mit Messwerten (offenes Netz).
	ttftAgents = 2000
)

// ttftBook: Zeit bis zum ersten Token je Agent (nur im Speicher).
type ttftBook struct {
	mu sync.Mutex
	m  map[string][]time.Duration
}

func (b *ttftBook) add(key string, d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil || len(b.m) >= ttftAgents && b.m[key] == nil {
		b.m = map[string][]time.Duration{}
	}
	s := append(b.m[key], d)
	if len(s) > ttftSamples {
		s = s[len(s)-ttftSamples:]
	}
	b.m[key] = s
}

// p90 der letzten Messungen; ok=false bei zu wenigen.
func (b *ttftBook) p90(key string) (time.Duration, bool) {
	b.mu.Lock()
	s := slices.Clone(b.m[key])
	b.mu.Unlock()
	if len(s) < ttftMinSamples {
		return 0, false
	}
	slices.Sort(s)
	return s[(len(s)*9+9)/10-1], true
}

// firstTokenTimeout: Wartezeit auf das erste Token, bevor eine Ersatzanfrage
// startet; 0: keine. Gemessen 3 × p90 (mindestens hedgeMin), sonst die
// Vorgabe; höchstens die halbe Restzeit bis zur Frist.
func (o *Orchestrator) firstTokenTimeout(ctx context.Context, a Agent) time.Duration {
	if o.FirstToken <= 0 {
		return 0
	}
	d := o.FirstToken
	if p, ok := o.ttft.p90(a.key()); ok {
		d = max(hedgeFactor*p, hedgeMin)
	}
	if dl, ok := ctx.Deadline(); ok {
		d = min(d, time.Until(dl)/2)
	}
	if d < hedgeFloor {
		return 0 // Frist fast abgelaufen
	}
	return d
}

// hedgeable: Schritte dieser Anfrage bekommen bei Bedarf eine Ersatzanfrage.
// Nicht bei Werkzeugen (ein reiner Werkzeug-Aufruf liefert vor dem Ergebnis
// keinen Text, sähe also stumm aus), nicht bei Audio, Bildern, Embeddings,
// Reranking, OCR und Sprachausgabe (kein Stream; Teile haben eigene
// Ersatzkopien, parts.go).
func (r *run) hedgeable() bool {
	q := r.req
	return r.o.FirstToken > 0 && !r.part && len(q.Tools) == 0 && q.Audio == nil && q.ImageGen == nil &&
		q.Embed == nil && q.Rerank == nil && q.OCR == nil && q.Speech == nil
}

// try: ein Versuch eines Schritts bei einem Agenten.
type try struct {
	a     Agent
	t     Task
	view  *pseudo.View
	hedge bool   // Ersatzanfrage
	give  func() // gibt den Platz im Budget zurück (Ersatzanfrage: keiner)
	rc    *race

	start     time.Time
	cancel    context.CancelFunc
	streamed  atomic.Bool // schon Antworttext an die Anwendung gestreamt
	res       protocol.Result
	err       error
	cancelled bool // verloren und abgebrochen (nur race setzt es)
	done      bool // nur race
}

// race: gemeinsamer Zustand der Versuche eines Schritts.
type race struct {
	owner  atomic.Pointer[try] // erster Versuch mit Text: Gewinner
	events chan raceEvent
}

type raceEvent struct {
	tr   *try
	done bool // Versuch beendet; sonst erstes Token
}

func newRace() *race {
	// je Versuch höchstens zwei Ereignisse, höchstens zwei Versuche
	return &race{events: make(chan raceEvent, 4)}
}

// claim: erstes Token dieses Versuchs. Gewinnt er (als erster), meldet er es;
// Text der anderen verwirft der Aufrufer.
func (tr *try) claim() bool {
	if o := tr.rc.owner.Load(); o != nil {
		return o == tr
	}
	if !tr.rc.owner.CompareAndSwap(nil, tr) {
		return tr.rc.owner.Load() == tr
	}
	tr.rc.events <- raceEvent{tr: tr}
	return true
}

// run startet die Versuche: erst first, nach dem Zeitlimit ohne erstes Token
// eine Ersatzanfrage von spare (nil: keine). Sobald ein Versuch Text liefert
// oder fertig ist, werden die anderen abgebrochen. race wartet, bis alle
// beendet sind, und liefert sie in dieser Reihenfolge: abgebrochene zuerst.
func (r *run) race(ctx context.Context, rc *race, first *try, spare func() *try) []*try {
	launch := func(tr *try) {
		tctx, cancel := context.WithCancel(ctx)
		tr.cancel, tr.start = cancel, time.Now()
		go func() {
			done := r.o.load.begin(tr.a)
			tr.res, tr.err = r.o.Exec.Execute(tctx, tr.a, tr.t)
			done()
			if tr.t.flush != nil {
				tr.t.flush()
			}
			cancel()
			rc.events <- raceEvent{tr: tr, done: true}
		}()
	}
	tries := []*try{first}
	launch(first)
	var timer <-chan time.Time
	if spare != nil {
		if d := r.o.firstTokenTimeout(ctx, first.a); d > 0 {
			tm := time.NewTimer(d)
			defer tm.Stop()
			timer = tm.C
		}
	}
	// lose bricht alle Versuche außer w ab.
	lose := func(w *try) {
		for _, tr := range tries {
			if tr != w && !tr.done && !tr.cancelled {
				tr.cancelled = true
				tr.cancel()
				slog.Info("ersatzanfrage: anderer versuch schneller, abgebrochen", "agent", tr.a.ID, "peer", short(tr.a.PeerID),
					"schneller", w.a.ID, "schneller_peer", short(w.a.PeerID))
			}
		}
	}
	var finished []*try
	for running := 1; running > 0; {
		select {
		case <-timer:
			timer = nil
			if rc.owner.Load() != nil {
				continue
			}
			b := spare()
			if b == nil {
				continue
			}
			slog.Info("kein erstes token, ersatzanfrage", "agent", first.a.ID, "peer", short(first.a.PeerID),
				"nach", time.Since(first.start).Round(100*time.Millisecond), "ersatz", b.a.ID, "ersatz_peer", short(b.a.PeerID))
			tries = append(tries, b)
			launch(b)
			running++
		case ev := <-rc.events:
			tr := ev.tr
			if !ev.done {
				r.o.ttft.add(tr.a.key(), time.Since(tr.start))
				lose(tr)
				continue
			}
			tr.done = true
			running--
			finished = append(finished, tr)
			// ohne Stream (ältere Anbieter, Backend ohne Streaming): das
			// Ergebnis ist das erste Lebenszeichen
			if tr.err == nil && !tr.cancelled && rc.owner.CompareAndSwap(nil, tr) {
				r.o.ttft.add(tr.a.key(), time.Since(tr.start))
				lose(tr)
			}
		}
	}
	slices.SortStableFunc(finished, func(a, b *try) int {
		switch {
		case a.cancelled == b.cancelled:
			return 0
		case a.cancelled:
			return -1
		}
		return 1
	})
	return finished
}
