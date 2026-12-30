// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Verteilung von Teilaufträgen an Anbieter desselben Modells, für
// Embeddings und Reranking (spec/retrieval.md § 2, § 8.3). Der Knoten führt
// über alle Anfragen hinweg Buch, wie viele Teile bei jedem Anbieter laufen
// und wie schnell er ist, und schickt jeden Teil dorthin, wo er
// voraussichtlich am schnellsten fertig wird. Mehr Teile, als ein Anbieter
// Plätze hat, schickt er ihm nicht: Abgewiesene Teile warteten mit
// wachsenden Pausen. Scheitert ein Anbieter, gilt er für diese Anfrage als
// ausgefallen, und sein Teil geht an einen anderen. Mit spare: Ist nichts
// mehr offen und läuft ein Teil doppelt so lange wie fertige im Mittel,
// rechnet ein anderer freier Anbieter ihn ein zweites Mal; das erste
// Ergebnis gilt.

type partProvider struct {
	inflight int
	lastPick int64   // laufende Nummer der letzten Wahl
	perItem  float64 // gleitender Mittelwert, Sekunden je Text oder Dokument; 0: unbekannt
}

// partBook: ein Buch je Art von Auftrag (Embeddings, Reranking).
type partBook struct {
	mu    sync.Mutex
	seq   int64
	prov  map[string]*partProvider
	freed chan struct{} // wird bei jeder Freigabe geschlossen und ersetzt
}

// peek liest den Stand eines Anbieters, ohne ihn anzulegen.
func (b *partBook) peek(a Agent) partProvider {
	if p := b.prov[a.key()]; p != nil {
		return *p
	}
	return partProvider{}
}

func (b *partBook) get(key string) *partProvider {
	if b.prov == nil {
		b.prov = map[string]*partProvider{}
	}
	p := b.prov[key]
	if p == nil {
		p = &partProvider{}
		b.prov[key] = p
	}
	return p
}

// waitFree liefert einen Kanal, der bei der nächsten Freigabe schließt.
func (b *partBook) waitFree() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.freed == nil {
		b.freed = make(chan struct{})
	}
	return b.freed
}

// pick belegt einen Platz beim Anbieter, bei dem ein weiterer Teil
// voraussichtlich am frühesten fertig ist; false: keiner frei.
func (b *partBook) pick(cands []Agent, skip func(Agent) bool) (Agent, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	known := 0.0 // für unbekannte Anbieter: der schnellste bekannte, damit sie drankommen
	for _, a := range cands {
		if t := b.peek(a).perItem; t > 0 && (known == 0 || t < known) {
			known = t
		}
	}
	// Auch belegte Anbieter zählen mit: Ist der schnellste belegt, aber
	// trotzdem früher fertig als ein freier langsamer, wird gewartet.
	best, score := -1, 0.0
	for i, a := range cands {
		if skip(a) {
			continue
		}
		p := b.peek(a)
		t := p.perItem
		if t == 0 {
			t = known
		}
		queue := float64(p.inflight/partWorkers(a) + 1)
		if sc := queue * t; best < 0 || sc < score || sc == score && b.peek(cands[best]).inflight >= partWorkers(cands[best]) {
			best, score = i, sc
		}
	}
	if best < 0 || b.peek(cands[best]).inflight >= partWorkers(cands[best]) {
		return Agent{}, false
	}
	p := b.get(cands[best].key())
	b.seq++
	p.inflight++
	p.lastPick = b.seq
	pruneOldest(b.prov,
		func(p *partProvider) bool { return p.inflight > 0 },
		func(p *partProvider) int64 { return p.lastPick })
	return cands[best], true
}

// release gibt den Platz frei und lernt das Tempo aus einem gelungenen Teil.
func (b *partBook) release(a Agent, items int, took time.Duration, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.get(a.key())
	p.inflight--
	if ok && items > 0 {
		t := took.Seconds() / float64(items)
		if p.perItem == 0 {
			p.perItem = t
		} else {
			p.perItem = 0.7*p.perItem + 0.3*t
		}
	}
	if b.freed != nil {
		close(b.freed)
		b.freed = nil
	}
}

// partRun führt Teil i bei Anbieter a aus. apply übernimmt das Ergebnis; der
// Verteiler ruft es nur für die erste gelungene Kopie auf, und nie
// gleichzeitig mit einem anderen apply.
type partRun func(ctx context.Context, i int, a Agent) (apply func(), steps []Step, err error)

type partResult struct {
	i     int
	agent Agent
	apply func()
	steps []Step
	err   error
}

// dispatchParts verteilt die Teile (sizes: Texte oder Dokumente je Teil) auf
// die Kandidaten. Zurück kommen die Schritte je Teil und der Fehler, wenn
// ein Teil auf keinem Anbieter gelang.
func (o *Orchestrator) dispatchParts(ctx context.Context, book *partBook, cands []Agent, sizes []int, spare bool, run partRun) ([][]Step, error) {
	n := len(sizes)
	pending := make([]int, n)
	for i := range pending {
		pending[i] = i
	}
	running := make([]int, n)
	owner := make([]string, n)
	started := make([]time.Time, n)
	done := make([]bool, n)
	steps := make([][]Step, n)
	pctx := make([]context.Context, n)
	pcancel := make([]context.CancelFunc, n)
	for i := range n {
		pctx[i], pcancel[i] = context.WithCancel(ctx)
	}
	defer func() {
		for _, c := range pcancel {
			c()
		}
	}()
	dead := map[string]bool{}
	var took []time.Duration
	results := make(chan partResult)
	quit := make(chan struct{}) // nach dem Ende meldet sich niemand mehr
	defer close(quit)
	active, finished := 0, 0
	var lastErr error

	launch := func(i int, a Agent) {
		running[i]++
		active++
		owner[i], started[i] = a.key(), time.Now()
		go func() {
			start := time.Now()
			apply, st, err := run(pctx[i], i, a)
			book.release(a, sizes[i], time.Since(start), err == nil)
			select {
			case results <- partResult{i: i, agent: a, apply: apply, steps: st, err: err}:
			case <-quit:
			}
		}()
	}
	slow := func(i int) bool {
		if len(took) == 0 {
			return false
		}
		t := slices.Clone(took)
		slices.Sort(t)
		return time.Since(started[i]) > 2*t[len(t)/2]
	}
	for finished < n {
		if ctx.Err() != nil && active == 0 {
			return steps, ctx.Err()
		}
		free := book.waitFree()
		for len(pending) > 0 && ctx.Err() == nil {
			a, ok := book.pick(cands, func(a Agent) bool { return dead[a.key()] })
			if !ok {
				break
			}
			launch(pending[0], a)
			pending = pending[1:]
		}
		if spare && len(pending) == 0 && ctx.Err() == nil {
			for i := range n {
				if done[i] || running[i] != 1 || !slow(i) {
					continue
				}
				own := owner[i]
				if a, ok := book.pick(cands, func(a Agent) bool { return dead[a.key()] || a.key() == own }); ok {
					launch(i, a) // zweite Kopie
				}
			}
		}
		alive := slices.ContainsFunc(cands, func(a Agent) bool { return !dead[a.key()] })
		if active == 0 && (!alive || ctx.Err() != nil) {
			if ctx.Err() != nil {
				return steps, ctx.Err()
			}
			return steps, partFailed{fmt.Errorf("teil %d von %d: %w", pending[0]+1, n, lastErr)}
		}
		var tick <-chan time.Time
		if spare {
			tick = time.After(100 * time.Millisecond) // Takt für langsame Teile
		}
		var r partResult
		select {
		case r = <-results:
		case <-free:
			continue
		case <-tick:
			continue
		case <-ctx.Done():
			if active == 0 {
				return steps, ctx.Err()
			}
			// laufende Teile brechen über ihren Kontext ab und melden sich noch
			r = <-results
		}
		active--
		running[r.i]--
		switch {
		case done[r.i]:
			// die andere Kopie war schneller; ihr Abbruch ist kein Fehler
		case r.err == nil:
			done[r.i] = true
			finished++
			took = append(took, time.Since(started[r.i]))
			steps[r.i] = append(steps[r.i], r.steps...)
			pcancel[r.i]()
			if r.apply != nil {
				r.apply()
			}
		default:
			steps[r.i] = append(steps[r.i], r.steps...)
			lastErr = r.err
			if ctx.Err() == nil {
				dead[r.agent.key()] = true
			}
			if running[r.i] == 0 {
				pending = append(pending, r.i)
			}
		}
	}
	return steps, nil
}

// partFailed: Ein Teil gelang auf keinem der Kandidaten, alle sind
// ausgefallen oder haben abgelehnt; kein Abbruch durch den Aufrufer.
type partFailed struct{ error }

func (e partFailed) Unwrap() error { return e.error }

// partWorkers: gleichzeitige Teilaufträge an einen Anbieter: seine freien
// Plätze, mindestens einer, höchstens vier; eigene Modelle zwei.
func partWorkers(a Agent) int {
	if a.Local {
		return 2
	}
	return max(1, min(a.Slots, 4))
}
