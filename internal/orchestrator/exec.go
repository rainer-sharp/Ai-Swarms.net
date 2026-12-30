// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/pseudo"
)

// Ausführung eines Teilauftrags: Kandidaten der Reihe nach, Ausweichen und
// Warten bei Ausfall oder Auslastung, Schritte festhalten.

// exec führt eine Teilaufgabe aus und weicht bei Ausfall auf den nächsten
// Kandidaten aus. Ein Peer-Ausfall blockiert den Auftrag nicht. Sind alle
// Kandidaten nur ausgelastet, wartet exec und versucht es erneut, solange
// Deadline und busyMaxWait es zulassen.
func (r *run) exec(ctx context.Context, role protocol.Role, cands []Agent, msgs prompt, schema string, o out) (protocol.Result, Agent, error) {
	if len(cands) == 0 {
		return protocol.Result{}, Agent{}, ErrNoAgent
	}
	start := time.Now()
	wait := busyFirstWait
	var prev error // Grund des vorigen Versuchs
	for {
		res, a, err := r.tryCandidates(ctx, role, cands, msgs, schema, o)
		if prev != nil && err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			// Frist im Warten abgelaufen: der Grund bleibt erkennbar
			return res, a, fmt.Errorf("%w: %w", prev, err)
		}
		busy := errors.Is(err, ErrBusy)
		if err == nil || !busy && !errors.Is(err, ErrUnavailable) {
			return res, a, err
		}
		limit := busyMaxWait
		if !busy {
			if r.part {
				return res, a, err
			}
			limit = unavailMaxWait
		}
		pause := wait + time.Duration(mrand.Int64N(int64(wait/2)+1))
		if d, ok := ctx.Deadline(); time.Since(start)+pause > limit || ok && time.Until(d) < pause {
			return res, a, err
		}
		slog.Info("kein kandidat verfügbar, neuer versuch", "role", role, "ausgelastet", busy, "in", pause.Round(100*time.Millisecond))
		select {
		case <-ctx.Done():
			return protocol.Result{}, Agent{}, fmt.Errorf("%w: %w", err, ctx.Err())
		case <-time.After(pause):
		}
		prev = err
		wait = min(2*wait, busyMaxStep)
	}
}

// errBudget: Das Budget an Teilaufträgen ist erschöpft.
var errBudget = errors.New("budget")

// tryCandidates probiert die Kandidaten einmal der Reihe nach. Der Fehler
// trägt ErrBusy, wenn alle nur ausgelastet waren; solche Absagen zählen
// nicht gegen das Budget und erscheinen nicht als Schritt. Bleibt ein
// Kandidat stumm, bekommt der nächste eine Ersatzanfrage (hedge.go).
func (r *run) tryCandidates(ctx context.Context, role protocol.Role, cands []Agent, msgs prompt, schema string, o out) (protocol.Result, Agent, error) {
	var lastErr error
	allBusy := true
	allRetry := true          // alle nur ausgelastet oder vorübergehend nicht erreichbar
	used := map[string]bool{} // schon als Ersatzanfrage versucht
	for i, a := range cands {
		if used[a.key()] {
			continue
		}
		if ctx.Err() != nil {
			return protocol.Result{}, Agent{}, ctx.Err()
		}
		rc := newRace()
		tr, err := r.prepare(ctx, rc, role, a, msgs, schema, o, false)
		if errors.Is(err, errBudget) {
			return protocol.Result{}, Agent{}, err
		}
		if err != nil {
			lastErr, allBusy, allRetry = err, false, false
			continue
		}
		var spare func() *try
		if r.hedgeable() {
			spare = func() *try {
				for _, b := range r.spareOrder(cands[i+1:]) {
					if used[b.key()] || ctx.Err() != nil {
						continue
					}
					used[b.key()] = true
					tb, err := r.prepare(ctx, rc, role, b, msgs, schema, o, true)
					if err == nil {
						return tb
					}
				}
				return nil
			}
		}
		var won *try
		var wonRes protocol.Result
		for _, f := range r.race(ctx, rc, tr, spare) {
			if f.cancelled {
				// Kein give: Der Platz im Budget deckt nun den Gewinner (die
				// Ersatzanfrage belegt keinen eigenen).
				allBusy = false
				if f.hedge {
					delete(used, f.a.key()) // nicht wirklich versucht
				}
				r.addStep(Step{Role: role, AgentID: f.a.ID, PeerID: f.a.PeerID, Family: f.a.Family, DurationMs: time.Since(f.start).Milliseconds(),
					SubtaskID: f.t.SubtaskID, Thinking: f.t.Limits.Thinking, Status: StepCancelled, Error: "abgebrochen: anderer versuch schneller"})
				continue
			}
			res, err := r.settle(f, o)
			if errors.Is(err, ErrBusy) {
				f.give() // keine Arbeit angefallen
				slog.Info("anbieter ausgelastet", "role", role, "agent", f.a.ID, "peer", short(f.a.PeerID))
				lastErr = err
				continue
			}
			allBusy = false
			step := Step{Role: role, AgentID: f.a.ID, PeerID: f.a.PeerID, Family: f.a.Family, DurationMs: time.Since(f.start).Milliseconds(), SubtaskID: f.t.SubtaskID,
				Thinking: f.t.Limits.Thinking}
			if err != nil {
				if errors.Is(err, ErrUnavailable) {
					f.give() // kein Ergebnis; der neue Versuch soll das Budget nicht aufzehren
				} else {
					allRetry = false
				}
				step.Status, step.Error = protocol.StatusFailed, err.Error()
				r.addStep(step)
				slog.Info("teilauftrag fehlgeschlagen, nächster kandidat", "role", role, "agent", f.a.ID, "peer", short(f.a.PeerID), "err", err)
				lastErr = err
				continue
			}
			step.Status = res.Result.Status
			step.PromptTokens, step.CompletionTokens = res.Usage.PromptTokens, res.Usage.CompletionTokens
			if r.req.Trace {
				step.Output = res.Result.Content
			}
			if r.checkStep(role) {
				step.Check = r.runCheck(ctx, res.Result.Content)
			}
			r.addStep(step)
			won, wonRes = f, res
		}
		if won != nil {
			return wonRes, won.a, nil
		}
	}
	if allBusy {
		return protocol.Result{}, Agent{}, fmt.Errorf("alle kandidaten für %s ausgelastet: %w", role, lastErr)
	}
	if allRetry {
		if !errors.Is(lastErr, ErrUnavailable) {
			lastErr = fmt.Errorf("%w: %w", lastErr, ErrUnavailable)
		}
		return protocol.Result{}, Agent{}, fmt.Errorf("alle kandidaten für %s nicht erreichbar: %w", role, lastErr)
	}
	return protocol.Result{}, Agent{}, fmt.Errorf("alle kandidaten für %s fehlgeschlagen: %w", role, lastErr)
}

// prepare legt den Teilauftrag für einen Agenten an: Budget, bei reduced
// Kürzung und Pseudonymisierung, Überschrift und Streaming. Ein Fehler mit
// errBudget beendet den Schritt, andere überspringen nur diesen Agenten.
func (r *run) prepare(ctx context.Context, rc *race, role protocol.Role, a Agent, msgs prompt, schema string, o out, hedge bool) (*try, error) {
	// Die Ersatzanfrage belegt keinen Platz im Budget: Je Schritt gibt es
	// höchstens eine, und einer der beiden Versuche wird abgebrochen.
	if lim := r.req.Limits.MaxSubtasks; !hedge && !r.budget.take(lim) {
		return nil, fmt.Errorf("%w: maximal %d teilaufträge", errBudget, lim)
	}
	give := func() {
		if !hedge {
			r.budget.give()
		}
	}
	tools, choice := toolsFor(a, r.req)
	t := Task{TaskID: r.taskID, SubtaskID: newID(), Role: role, Skill: r.req.Skill, Limits: r.req.Limits, JSONSchema: schema,
		Tools: tools, ToolChoice: choice, Audio: r.req.Audio, ImageGen: r.req.ImageGen, Embed: r.req.Embed, Rerank: r.req.Rerank, OCR: r.req.OCR, Speech: r.req.Speech, Job: r.req.Job}
	// reduced: für fremde Agenten erst Minimierung und Pseudonymisierung
	// (vor der Überschrift des Schritts, denn beides sind eigene Schritte).
	// Sie bekommen den Teilauftrag aus dem gekürzten Gespräch.
	conv := r.req.Messages
	var pz *pseudo.Mapping
	if r.needsPseudo(a) {
		m, min, err := r.pseudonymizer(ctx)
		if err != nil {
			give() // keine Arbeit angefallen
			return nil, err
		}
		pz, conv = m, min
	}
	t.Messages = msgs(conv)
	if r.thinkingOff(role) {
		t.Limits.Thinking = protocol.ThinkingOff
	}
	if m := o.maxTokens; m > 0 && (t.Limits.MaxTokens == 0 || t.Limits.MaxTokens > m) {
		t.Limits.MaxTokens = m
	}
	var view *pseudo.View
	if pz != nil {
		var err error
		if view, err = pseudoTask(pz, &t); err != nil {
			// nicht sicher zu ersetzen: nicht an diesen Fremden
			give()
			r.limit("teilauftrag nicht pseudonymisierbar, nicht an fremde knoten: " + err.Error())
			return nil, fmt.Errorf("%w: %v", ErrNotPseudonymized, err)
		}
	}
	tr := &try{a: a, view: view, hedge: hedge, rc: rc, give: give}
	if r.streaming() {
		if o.label != "" {
			head := r.tr(o.label) + " · " + agentName(a)
			if t.Limits.Thinking == protocol.ThinkingOff {
				head += " · " + r.tr("ohne Nachdenken")
			}
			if hedge {
				head += " · " + r.tr("Ersatzanfrage")
			}
			r.note("**" + head + "**\n\n")
		}
		switch o.to {
		case toReasoning:
			t.OnDelta = func(c, _ string) { r.emit(EventReasoning, c) }
		case toContent:
			thinking := false // Nachdenken des Modells als eigener Absatz
			t.OnDelta = func(c, rs string) {
				if rs != "" && !thinking {
					thinking = true
					r.note(rs)
					rs = ""
				}
				r.emit(EventReasoning, rs)
				if c != "" {
					tr.streamed.Store(true)
					r.emit(EventContent, c)
				}
			}
		}
	}
	if view != nil {
		pseudoStream(view, &t)
	}
	// Erstes Token: Lebenszeichen für die Ersatzanfrage; Text eines
	// Versuchs, der nicht gewonnen hat, geht nicht an die Anwendung.
	if deliver := t.OnDelta; deliver != nil || r.hedgeable() {
		t.OnDelta = func(c, rs string) {
			if c == "" && rs == "" || !tr.claim() {
				return
			}
			if deliver != nil {
				deliver(c, rs)
			}
		}
	}
	tr.t = t
	return tr, nil
}

// settle prüft das Ergebnis eines beendeten Versuchs; nil: verwendbar.
func (r *run) settle(f *try, o out) (protocol.Result, error) {
	res, err := f.res, f.err
	if err == nil && f.view != nil {
		revertResult(f.view, &res)
	}
	if err == nil && res.Result.Status == protocol.StatusFailed {
		err = fmt.Errorf("agent meldet fehler: %s", res.Result.Summary)
	}
	// Eine leere Seite hat keinen Text; bei OCR ist das kein Fehlschlag.
	if err == nil && r.req.OCR == nil && r.req.Speech == nil && strings.TrimSpace(res.Result.Content) == "" && len(res.Result.ToolCalls) == 0 && len(res.Result.Images) == 0 && len(res.Result.Vectors) == 0 && len(res.Result.Scores) == 0 {
		err = errors.New("leere antwort")
	}
	if err == nil && r.req.Speech != nil {
		err = checkSpeech(r.req.Speech, res.Result.Audio)
	}
	if err == nil {
		err = checkToolCalls(f.a, r.req, res.Result.ToolCalls)
	}
	if err == nil && r.req.ImageGen != nil && len(res.Result.Images) == 0 {
		err = errors.New("kein bild erzeugt")
	}
	if err == nil && !f.a.Local && r.req.Audio == nil && looksLikeInjection(res.Result.Content) {
		err = errors.New("ergebnis enthält anweisungsmuster, verworfen")
	}
	if err != nil && f.streamed.Load() {
		r.emit(EventRestart, "")
	}
	if err != nil && o.label != "" {
		r.note(r.tr("*nicht verwendet: %s*", shortErr(err)))
	}
	return res, err
}

func (r *run) addStep(s Step) {
	r.mu.Lock()
	r.ans.Steps = append(r.ans.Steps, s)
	r.mu.Unlock()
}

// markVerdict trägt das Urteil am letzten Prüfschritt dieses Agenten ein.
func (r *run) markVerdict(a Agent, verdict string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.ans.Steps) - 1; i >= 0; i-- {
		s := &r.ans.Steps[i]
		if s.Role == protocol.RoleVerifier && s.AgentID == a.ID && s.PeerID == a.PeerID && s.Status != protocol.StatusFailed && s.Status != StepCancelled {
			s.Verdict = verdict
			return
		}
	}
}

func (r *run) limit(s string) {
	r.mu.Lock()
	r.ans.Limitations = append(r.ans.Limitations, s)
	r.mu.Unlock()
}

// shortErr: Fehler in einer Zeile für die Denkphase.
func shortErr(err error) string {
	if errors.Is(err, ErrBusy) {
		return "ausgelastet"
	}
	s, _, _ := strings.Cut(err.Error(), "\n")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

func short(id string) string {
	if len(id) > 12 {
		return id[len(id)-8:]
	}
	return id
}
