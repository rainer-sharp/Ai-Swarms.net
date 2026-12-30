// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Die Kooperationsmuster außer Kaskade (cascade.go) und Zerlegung (decompose.go).

// runPattern führt den Auftrag nach r.req.Pattern aus.
func (r *run) runPattern(ctx context.Context) error {
	switch r.req.Pattern {
	case PatternSingle:
		return r.single(ctx)
	case PatternParallel:
		return r.parallel(ctx)
	case PatternParallelVerify:
		return r.parallelVerify(ctx)
	case PatternDraftVerify:
		return r.draftVerify(ctx)
	case PatternCascade:
		return r.cascade(ctx)
	case PatternDecompose:
		return r.decompose(ctx)
	}
	return fmt.Errorf("pattern %q unbekannt", r.req.Pattern)
}

func (r *run) single(ctx context.Context) error {
	res, _, err := r.exec(ctx, protocol.RoleSpecialist, r.candidates(r.req.Skill, false, nil), asIs, "", out{to: toContent})
	if err != nil {
		return err
	}
	r.ans.Content, r.ans.ToolCalls, r.ans.Images = res.Result.Content, res.Result.ToolCalls, res.Result.Images
	return nil
}

func (r *run) draftVerify(ctx context.Context) error {
	draft, drafter, err := r.exec(ctx, protocol.RoleSpecialist, r.candidates(r.req.Skill, false, nil), asIs, "", out{label: "Entwurf", to: toReasoning})
	if err != nil {
		return err
	}
	r.ans.Content = draft.Result.Content
	r.verifyAndRevise(ctx, drafter)
	return nil
}

// verifyAndRevise lässt r.ans.Content von einem Prüfer aus einer anderen
// Familie als author prüfen und bei Mängeln einmal überarbeiten. Fehlschläge
// führen nicht zum Abbruch, sondern zu Einschränkungen in der Antwort.
func (r *run) verifyAndRevise(ctx context.Context, author Agent) {
	v, ok := r.verify(ctx, author)
	if !ok || v.Verdict == "ok" {
		return
	}
	draft := r.ans.Content
	synth, _, err := r.exec(ctx, protocol.RoleSynthesizer, r.coordinators(), func(c []protocol.ChatMessage) []protocol.ChatMessage {
		return withImages(synthPrompt(c, []string{draft}, v.Issues), c)
	}, "", out{label: "Überarbeitung", to: toContent})
	if err != nil {
		r.limit("synthese fehlgeschlagen: antwort mit bekannten mängeln")
		return
	}
	r.ans.Content = synth.Result.Content
}

// verify lässt r.ans.Content von einem Prüfer aus einer anderen Familie als
// author prüfen. ok=false: ungeprüft (als Einschränkung vermerkt).
func (r *run) verify(ctx context.Context, author Agent) (verdict, bool) {
	verifiers := r.verifierCandidates(func(a Agent) bool { return a.Family == author.Family })
	if len(verifiers) == 0 {
		verifiers = r.verifierCandidates(func(a Agent) bool { return a.ID == author.ID && a.PeerID == author.PeerID })
		if len(verifiers) > 0 {
			r.limit("kein prüfer aus anderer modellfamilie verfügbar")
		}
	}
	if len(verifiers) == 0 {
		r.limit("ungeprüft: kein prüfer verfügbar")
		return verdict{}, false
	}
	// Ein unbrauchbares Urteil (kein JSON, Schema statt Antwort …) ist kein
	// Mangelbefund: dann prüft der nächste Kandidat, höchstens maxVerifyTries.
	schema := verdictSchema
	if isMath(r.req.Skill) {
		schema = mathVerdictSchema
	}
	var v verdict
	var judge Agent
	valid, tried := false, 0
	draft := r.ans.Content
	for len(verifiers) > 0 && tried < maxVerifyTries && !valid {
		review, used, err := r.exec(ctx, protocol.RoleVerifier, verifiers, func(c []protocol.ChatMessage) []protocol.ChatMessage {
			return withImages(verifyPrompt(c, draft, r.req.Skill), c)
		}, schema, out{label: "Prüfung"})
		if err != nil {
			break // alle verbleibenden Kandidaten fehlgeschlagen
		}
		tried++
		var perr error
		if v, perr = parseVerdict(review.Result.Content); perr == nil {
			valid, judge = true, used
			break
		}
		slog.Info("prüferurteil nicht auswertbar, nächster prüfer", "agent", used.ID, "peer", short(used.PeerID), "err", perr)
		verifiers = slices.DeleteFunc(verifiers, func(a Agent) bool { return a.key() == used.key() })
	}
	if !valid {
		r.note(r.tr("Urteil: keines, Antwort ungeprüft"))
		if tried > 0 {
			r.limit("ungeprüft: prüferurteil nicht auswertbar")
		} else {
			r.limit("ungeprüft: prüfung fehlgeschlagen")
		}
		return verdict{}, false
	}
	// Mathe: Mängel, die am Ergebnis nichts ändern, lösen keine Überarbeitung aus.
	if v.Verdict == "issues" && isMath(r.req.Skill) && sameResult(v.Result, r.ans.Content) {
		slog.Info("prüfer bestätigt das ergebnis, mängelbefund verworfen", "result", v.Result, "issues", len(v.Issues))
		v.Verdict, v.Issues = "ok", nil
	}
	r.ans.Verdict, r.ans.Issues = v.Verdict, v.Issues
	r.markVerdict(judge, v.Verdict)
	switch {
	case v.Verdict == "ok":
		r.note(r.tr("Urteil: in Ordnung"))
	case len(v.Issues) == 0:
		r.note(r.tr("Urteil: Mängel"))
	default:
		r.note(r.tr("Urteil: Mängel") + "\n- " + strings.Join(v.Issues, "\n- "))
	}
	return v, true
}

func (r *run) parallel(ctx context.Context) error {
	_, err := r.combine(ctx, toContent)
	return err
}

// parallelVerify: unabhängige Lösungen, Synthese, dann Prüfung durch eine
// andere Familie als die der Synthese und bei Mängeln eine Überarbeitung.
func (r *run) parallelVerify(ctx context.Context) error {
	author, err := r.combine(ctx, toReasoning)
	if err != nil {
		return err
	}
	r.verifyAndRevise(ctx, author)
	return nil
}

// combine holt unabhängige Lösungen (je Familie eine) und führt sie zusammen.
// Ergebnis steht in r.ans.Content; zurück kommt der Agent, der es verfasst hat.
// synthTo: wohin die Synthese gestreamt wird (Antwort nur ohne spätere Prüfung).
func (r *run) combine(ctx context.Context, synthTo target) (Agent, error) {
	n := r.o.Parallel
	if n <= 1 {
		n = 3
	}
	// je Familie nur ein Agent: Vielfalt vor Menge. Die Lösungen laufen
	// gleichzeitig, also zählen schon geplante Teilaufträge gegen die Slots
	// eines Peers. Familien, die es nur auf einem Peer gibt, bekommen dort
	// einen Slot reserviert; Familien mit Alternativen weichen aus.
	cands := r.candidates(r.req.Skill, false, nil)
	famPeers := map[string]map[string]bool{}
	for _, a := range cands {
		if famPeers[a.Family] == nil {
			famPeers[a.Family] = map[string]bool{}
		}
		famPeers[a.Family][a.PeerID] = true
	}
	onlyOn := func(fam, peer string) bool { return len(famPeers[fam]) == 1 && famPeers[fam][peer] }
	seen := map[string]bool{}
	planned := map[string]int{}
	fits := func(a Agent) bool {
		if a.Local || a.Slots <= 0 {
			return true
		}
		reserved := 0
		for fam := range famPeers {
			if fam != a.Family && !seen[fam] && onlyOn(fam, a.PeerID) {
				reserved++
			}
		}
		return r.o.load.peerInflight(a.PeerID)+planned[a.PeerID]+reserved < a.Slots
	}
	var picks, spare []Agent
	for _, a := range cands {
		if seen[a.Family] {
			continue
		}
		if !fits(a) {
			spare = append(spare, a)
			continue
		}
		seen[a.Family] = true
		planned[a.PeerID]++
		picks = append(picks, a)
	}
	// Familien, die nur auf vollen Peers vorkommen: lieber versuchen als weglassen.
	for _, a := range spare {
		if !seen[a.Family] {
			seen[a.Family] = true
			picks = append(picks, a)
		}
	}
	if len(picks) > n {
		picks = picks[:n]
	}
	if len(picks) == 0 {
		return Agent{}, ErrNoAgent
	}
	answers := make([]string, len(picks))
	var wg sync.WaitGroup
	for i, a := range picks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, _, err := r.exec(ctx, protocol.RoleSpecialist, []Agent{a}, asIs, "", out{label: "Lösung"})
			if err == nil {
				answers[i] = res.Result.Content
			}
		}()
	}
	wg.Wait()
	var got []string
	var first Agent
	for i, a := range answers {
		if a != "" {
			if len(got) == 0 {
				first = picks[i]
			}
			got = append(got, a)
		}
	}
	switch len(got) {
	case 0:
		return Agent{}, errors.New("keine unabhängige lösung erhalten")
	case 1:
		r.ans.Content = got[0]
		r.limit("nur eine unabhängige lösung")
		return first, nil
	}
	synth, synthesizer, err := r.exec(ctx, protocol.RoleSynthesizer, r.coordinators(), func(c []protocol.ChatMessage) []protocol.ChatMessage {
		return withImages(synthPrompt(c, got, nil), c)
	}, "", out{label: "Synthese", to: synthTo})
	if err != nil {
		r.ans.Content = got[0]
		r.limit("synthese fehlgeschlagen: erste lösung ungeprüft")
		return first, nil
	}
	r.ans.Content = synth.Result.Content
	return synthesizer, nil
}

// prompt baut die Nachrichten eines Teilauftrags aus dem Gespräch. Fremde
// Agenten bekommen bei reduced das minimierte Gespräch (pseudo.go), alle
// anderen das Original.
type prompt func(conv []protocol.ChatMessage) []protocol.ChatMessage

// asIs: der Teilauftrag ist das Gespräch selbst.
func asIs(conv []protocol.ChatMessage) []protocol.ChatMessage { return conv }

// fixed: Nachrichten, die nicht vom Gespräch abhängen.
func fixed(msgs []protocol.ChatMessage) prompt {
	return func([]protocol.ChatMessage) []protocol.ChatMessage { return msgs }
}
