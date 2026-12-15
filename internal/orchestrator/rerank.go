// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Reranking über den Schwarm (spec/retrieval.md § 8): Die Anwendung nennt
// das Modell, und jeder Teil einer Anfrage geht an einen Anbieter genau
// dieses Modells, damit die Werte der Teile vergleichbar sind. Reranking
// liegt auf dem Weg jeder Frage: bis MaxRerankDocs Dokumente ungeteilt an
// einen Anbieter, keine zweiten Kopien.

// SkillRerank: Fähigkeit von Reranking-Modellen.
const SkillRerank = "retrieval.rerank"

var (
	// ErrRerankInput: Die Anfrage selbst ist ungültig (Gateway: 400).
	ErrRerankInput = errors.New("ungültige reranking-anfrage")
	// ErrUnknownRerankModel: Kein Anbieter kennt den Namen (Gateway: 404).
	ErrUnknownRerankModel = errors.New("reranking-modell unbekannt")
)

type RerankRequest struct {
	Model     string
	Query     string
	Documents []string
	// TopN: höchstens so viele Ergebnisse; 0: alle.
	TopN     int
	Privacy  protocol.PrivacyClass
	Deadline time.Time
}

// RerankResult: ein Dokument mit seinem Wert.
type RerankResult struct {
	Index int     `json:"index"`
	Score float64 `json:"relevance_score"`
}

type RerankAnswer struct {
	TaskID string `json:"task_id"`
	Model  string `json:"model"`
	Parts  int    `json:"parts"`
	// Results: nach Wert absteigend, höchstens TopN.
	Results      []RerankResult `json:"-"`
	PromptTokens int            `json:"prompt_tokens"`
	Steps        []Step         `json:"steps"`
}

// RerankModels: Reranking-Modelle, die für privacy in Frage kommen, je Name
// mit der Zahl seiner Anbieter.
func (o *Orchestrator) RerankModels(privacy protocol.PrivacyClass) map[string]int {
	out := map[string]int{}
	for _, a := range o.rerankAgents(privacy) {
		out[a.Rerank.Model]++
	}
	return out
}

func (o *Orchestrator) rerankAgents(privacy protocol.PrivacyClass) []Agent {
	var out []Agent
	for _, a := range o.Dir.Agents() {
		if a.Rerank != nil && slices.Contains(a.Skills, SkillRerank) && allowed(a, privacy) {
			out = append(out, a)
		}
	}
	// Eigene zuerst: Ihr Fingerabdruck wird zum Bezug, wenn es noch keinen gibt.
	slices.SortStableFunc(out, func(a, b Agent) int {
		switch {
		case a.Local == b.Local:
			return 0
		case a.Local:
			return -1
		}
		return 1
	})
	return out
}

// Rerank bewertet die Dokumente zur Frage mit dem genannten Modell und gibt
// sie nach Wert absteigend zurück, höchstens TopN.
func (o *Orchestrator) Rerank(ctx context.Context, req RerankRequest) (*RerankAnswer, error) {
	name := protocol.EmbedModelName(req.Model)
	switch {
	case name == "" || name == "swarmainet" || strings.HasPrefix(name, "swarmainet/"):
		return nil, fmt.Errorf("%w: model muss ein reranking-modell nennen; der schwarm wählt es nicht selbst", ErrRerankInput)
	case strings.TrimSpace(req.Query) == "":
		return nil, fmt.Errorf("%w: query ist leer", ErrRerankInput)
	case len(req.Documents) == 0:
		return nil, fmt.Errorf("%w: documents ist leer", ErrRerankInput)
	case req.TopN < 0:
		return nil, fmt.Errorf("%w: top_n negativ", ErrRerankInput)
	case len(req.Query) > protocol.MaxRerankBytes/2:
		return nil, fmt.Errorf("%w: query größer als %d bytes", ErrRerankInput, protocol.MaxRerankBytes/2)
	}
	for i, d := range req.Documents {
		if strings.TrimSpace(d) == "" {
			return nil, fmt.Errorf("%w: dokument %d ist leer", ErrRerankInput, i)
		}
		if len(req.Query)+len(d) > protocol.MaxRerankBytes {
			return nil, fmt.Errorf("%w: dokument %d mit query größer als %d bytes", ErrRerankInput, i, protocol.MaxRerankBytes)
		}
	}
	privacy, err := retrievalPrivacy(req.Privacy, "reranking", ErrRerankInput)
	if err != nil {
		return nil, err
	}
	var cands []Agent
	other := false // gleicher Name, anderer Fingerabdruck
	for _, a := range o.rerankAgents(privacy) {
		if protocol.EmbedModelName(a.Rerank.Model) != name {
			continue
		}
		if o.RerankRef != nil && !o.RerankRef(*a.Rerank) {
			other = true
			continue
		}
		cands = append(cands, a)
	}
	if len(cands) == 0 {
		if other {
			return nil, fmt.Errorf("%w: unter dem namen %s bieten nur modelle mit anderem fingerabdruck an als beim ersten mal; "+
				"ihre werte passen nicht zu den anderen anbietern (spec/retrieval.md § 8.2)", ErrNoAgent, name)
		}
		var names []string
		for n := range o.RerankModels(privacy) {
			names = append(names, n)
		}
		slices.Sort(names)
		return nil, fmt.Errorf("%w: %s; verfügbar: %s", ErrUnknownRerankModel, name, strings.Join(names, ", "))
	}
	if ctxMax := minContext(cands); ctxMax > 0 {
		for i, d := range req.Documents {
			// grob vier Zeichen je Token; was knapp darüber liegt, weist der Server ab.
			// Nie abschneiden: Ein abgeschnittenes Dokument bekäme einen falschen Wert.
			if tok := (len(req.Query) + len(d)) / 4; tok > ctxMax {
				return nil, fmt.Errorf("%w: dokument %d ist mit der frage zu lang für das modell (etwa %d tokens, kontext %d)",
					ErrRerankInput, i, tok, ctxMax)
			}
		}
	}
	parts := rerankChunks(req.Query, req.Documents)
	ans := &RerankAnswer{TaskID: newID(), Model: name, Parts: len(parts)}
	scores := make([]float64, len(req.Documents))

	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !req.Deadline.IsZero() {
		cctx, cancel = context.WithDeadline(cctx, req.Deadline)
		defer cancel()
	}
	sizes := make([]int, len(parts))
	for i, p := range parts {
		sizes[i] = p[1] - p[0]
	}
	steps, first := o.dispatchParts(cctx, &o.reranks, cands, sizes, false,
		func(ctx context.Context, i int, a Agent) (func(), []Step, error) {
			sc, tokens, st, err := o.rerankPart(ctx, ans.TaskID, privacy, req, parts[i], a)
			return func() {
				copy(scores[parts[i][0]:parts[i][1]], sc)
				ans.PromptTokens += tokens
			}, st, err
		})
	for _, st := range steps {
		ans.Steps = append(ans.Steps, st...)
	}
	if first != nil {
		return ans, first
	}
	ans.Results = rankResults(scores, req.TopN)
	return ans, nil
}

func (o *Orchestrator) rerankPart(ctx context.Context, taskID string, privacy protocol.PrivacyClass, req RerankRequest, p [2]int, a Agent) ([]float64, int, []Step, error) {
	docs := req.Documents[p[0]:p[1]]
	r := &run{o: o, taskID: taskID, budget: &budget{}, part: true, req: Request{Privacy: privacy, Skill: SkillRerank,
		Rerank: &protocol.RerankRequest{Model: a.Rerank.Model, Query: req.Query, Documents: docs},
		Limits: protocol.Limits{PrivacyClass: privacy, Deadline: req.Deadline}}}
	r.ans = &Answer{TaskID: taskID, Skill: SkillRerank, Pattern: PatternSingle}
	res, _, err := r.exec(ctx, protocol.RoleSpecialist, []Agent{a}, asIs, "", out{})
	if err != nil {
		return nil, 0, r.ans.Steps, err
	}
	if len(res.Result.Scores) != len(docs) {
		return nil, 0, r.ans.Steps, fmt.Errorf("%d werte für %d dokumente", len(res.Result.Scores), len(docs))
	}
	return res.Result.Scores, res.Usage.PromptTokens, r.ans.Steps, nil
}

// rerankChunks teilt die Dokumente in Teilaufträge: höchstens MaxRerankDocs
// Dokumente und MaxRerankBytes Text samt Frage. Zurück kommen Bereiche
// [von, bis).
func rerankChunks(query string, docs []string) [][2]int {
	var out [][2]int
	start, size := 0, len(query)
	for i, d := range docs {
		if i > start && (i-start >= protocol.MaxRerankDocs || size+len(d) > protocol.MaxRerankBytes) {
			out = append(out, [2]int{start, i})
			start, size = i, len(query)
		}
		size += len(d)
	}
	return append(out, [2]int{start, len(docs)})
}

// rankResults: nach Wert absteigend, bei Gleichstand in der Reihenfolge der
// Eingabe; topN > 0 schneidet ab.
func rankResults(scores []float64, topN int) []RerankResult {
	out := make([]RerankResult, len(scores))
	for i, s := range scores {
		out[i] = RerankResult{Index: i, Score: s}
	}
	slices.SortStableFunc(out, func(a, b RerankResult) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	if topN > 0 && topN < len(out) {
		out = out[:topN]
	}
	return out
}
