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

// Embeddings über den Schwarm (spec/retrieval.md): Die Anwendung nennt das
// Modell, und jeder Teil einer Anfrage geht an einen Anbieter genau dieses
// Modells. Kein Muster, kein Prüfer: Vektoren lassen sich nicht prüfen, nur
// ihrem Modell zuordnen.

// SkillEmbed: Fähigkeit von Embedding-Modellen.
const SkillEmbed = "retrieval.embed"

var (
	// ErrEmbedInput: Die Anfrage selbst ist ungültig (Gateway: 400).
	ErrEmbedInput = errors.New("ungültige embedding-anfrage")
	// ErrUnknownEmbedModel: Kein Anbieter kennt den Namen (Gateway: 404).
	ErrUnknownEmbedModel = errors.New("embedding-modell unbekannt")
)

// embedResultBytes: so groß dürfen die Vektoren eines Teilauftrags in der
// Nachricht werden (Base64), mit Luft bis zur Grenze von 4 MiB.
const embedResultBytes = 2<<20 + 512<<10

type EmbedRequest struct {
	Model      string
	Inputs     []string
	Dimensions int
	Privacy    protocol.PrivacyClass
	Deadline   time.Time
}

type EmbedAnswer struct {
	TaskID       string      `json:"task_id"`
	Model        string      `json:"model"`
	Dims         int         `json:"dims"`
	Chunks       int         `json:"chunks"`
	Vectors      [][]float32 `json:"-"`
	PromptTokens int         `json:"prompt_tokens"`
	Steps        []Step      `json:"steps"`
}

// retrievalPrivacy: höchstens trusted (§ 3, § 8.4). reduced gilt wie
// trusted, denn ein pseudonymisierter Text ergäbe einen anderen Vektor oder
// Wert. what nennt die Art („embeddings“), inputErr den Fehler für 400.
func retrievalPrivacy(p protocol.PrivacyClass, what string, inputErr error) (protocol.PrivacyClass, error) {
	switch p {
	case "", protocol.PrivacyReduced:
		return protocol.PrivacyTrusted, nil
	case protocol.PrivacyPublic:
		return "", privacyError{"dokumente gehen nicht an fremde knoten (freigabeklasse public); " + what + " höchstens trusted"}
	}
	if !p.Valid() {
		return "", fmt.Errorf("%w: privacy_class %q unbekannt", inputErr, p)
	}
	return p, nil
}

// EmbedModels: Embedding-Modelle, die für privacy in Frage kommen, je Name
// das erste (eigene zuerst) mit der Zahl seiner Anbieter.
func (o *Orchestrator) EmbedModels(privacy protocol.PrivacyClass) map[string]int {
	out := map[string]int{}
	for _, a := range o.embedAgents(privacy) {
		out[a.Embed.Model]++
	}
	return out
}

func (o *Orchestrator) embedAgents(privacy protocol.PrivacyClass) []Agent {
	var out []Agent
	for _, a := range o.Dir.Agents() {
		if a.Embed != nil && slices.Contains(a.Skills, SkillEmbed) && allowed(a, privacy) {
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

// Embed verwandelt die Texte mit dem genannten Modell in Vektoren, in der
// Reihenfolge der Eingabe. Große Anfragen gehen in Teilen parallel an alle
// Anbieter desselben Modells; scheitert ein Teil, scheitert alles.
func (o *Orchestrator) Embed(ctx context.Context, req EmbedRequest) (*EmbedAnswer, error) {
	name := protocol.EmbedModelName(req.Model)
	switch {
	case name == "" || name == "swarmainet" || strings.HasPrefix(name, "swarmainet/"):
		return nil, fmt.Errorf("%w: model muss ein embedding-modell nennen, etwa nomic-embed-text; der schwarm wählt es nicht selbst", ErrEmbedInput)
	case len(req.Inputs) == 0:
		return nil, fmt.Errorf("%w: input ist leer", ErrEmbedInput)
	case req.Dimensions < 0:
		return nil, fmt.Errorf("%w: dimensions negativ", ErrEmbedInput)
	}
	for i, s := range req.Inputs {
		if strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("%w: text %d ist leer", ErrEmbedInput, i)
		}
		if len(s) > protocol.MaxEmbedBytes {
			return nil, fmt.Errorf("%w: text %d größer als %d bytes", ErrEmbedInput, i, protocol.MaxEmbedBytes)
		}
	}
	privacy, err := retrievalPrivacy(req.Privacy, "embeddings", ErrEmbedInput)
	if err != nil {
		return nil, err
	}
	var cands []Agent
	other := false // gleicher Name, anderer Fingerabdruck
	for _, a := range o.embedAgents(privacy) {
		if protocol.EmbedModelName(a.Embed.Model) != name {
			continue
		}
		if o.EmbedRef != nil && !o.EmbedRef(*a.Embed) {
			other = true
			continue
		}
		cands = append(cands, a)
	}
	if len(cands) == 0 {
		if other {
			return nil, fmt.Errorf("%w: unter dem namen %s bieten nur modelle mit anderem fingerabdruck an als beim ersten mal; "+
				"ihre vektoren passen nicht zum vorhandenen index (spec/retrieval.md § 1)", ErrNoAgent, name)
		}
		var names []string
		for n := range o.EmbedModels(privacy) {
			names = append(names, n)
		}
		slices.Sort(names)
		return nil, fmt.Errorf("%w: %s; verfügbar: %s", ErrUnknownEmbedModel, name, strings.Join(names, ", "))
	}
	dims := cands[0].Embed.Dims
	if ctxMax := minContext(cands); ctxMax > 0 {
		for i, s := range req.Inputs {
			// grob vier Zeichen je Token; was knapp darunter liegt, prüft der Server
			if len(s)/4 > ctxMax {
				return nil, fmt.Errorf("%w: text %d ist zu lang für das modell (etwa %d tokens, kontext %d); dokumente bitte in der anwendung zerlegen",
					ErrEmbedInput, i, len(s)/4, ctxMax)
			}
		}
	}
	want := dims
	if req.Dimensions > 0 {
		want = req.Dimensions
	}
	parts := embedChunks(req.Inputs, want)
	ans := &EmbedAnswer{TaskID: newID(), Model: name, Dims: want, Chunks: len(parts), Vectors: make([][]float32, len(req.Inputs))}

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
	steps, first := o.dispatchParts(cctx, &o.embeds, cands, sizes, true,
		func(ctx context.Context, i int, a Agent) (func(), []Step, error) {
			vecs, tokens, st, err := o.embedPart(ctx, ans.TaskID, privacy, req, parts[i], []Agent{a}, want)
			return func() {
				copy(ans.Vectors[parts[i][0]:parts[i][1]], vecs)
				ans.PromptTokens += tokens
			}, st, err
		})
	for _, st := range steps {
		ans.Steps = append(ans.Steps, st...)
	}
	return ans, first
}

func (o *Orchestrator) embedPart(ctx context.Context, taskID string, privacy protocol.PrivacyClass, req EmbedRequest, p [2]int, cands []Agent, want int) ([][]float32, int, []Step, error) {
	inputs := req.Inputs[p[0]:p[1]]
	r := &run{o: o, taskID: taskID, budget: &budget{}, part: true, req: Request{Privacy: privacy, Skill: SkillEmbed,
		Embed:  &protocol.EmbedRequest{Model: cands[0].Embed.Model, Inputs: inputs, Dimensions: req.Dimensions},
		Limits: protocol.Limits{PrivacyClass: privacy, Deadline: req.Deadline}}}
	r.ans = &Answer{TaskID: taskID, Skill: SkillEmbed, Pattern: PatternSingle}
	res, _, err := r.exec(ctx, protocol.RoleSpecialist, cands, asIs, "", out{})
	if err != nil {
		return nil, 0, r.ans.Steps, err
	}
	if len(res.Result.Vectors) != len(inputs) {
		return nil, 0, r.ans.Steps, fmt.Errorf("%d vektoren für %d texte", len(res.Result.Vectors), len(inputs))
	}
	vecs := make([][]float32, len(inputs))
	for i, b := range res.Result.Vectors {
		v, err := protocol.DecodeVector(b)
		if err != nil {
			return nil, 0, r.ans.Steps, err
		}
		if len(v) != want {
			return nil, 0, r.ans.Steps, fmt.Errorf("vektor mit %d statt %d werten (dimensions vom server nicht unterstützt?)", len(v), want)
		}
		vecs[i] = v
	}
	return vecs, res.Usage.PromptTokens, r.ans.Steps, nil
}

// embedChunks teilt die Eingabe in Teilaufträge: höchstens MaxEmbedInputs
// Texte, MaxEmbedBytes Text und so viele Vektoren der Länge dims, wie in eine
// Nachricht passen. Zurück kommen Bereiche [von, bis).
func embedChunks(inputs []string, dims int) [][2]int {
	maxN := protocol.MaxEmbedInputs
	if dims > 0 {
		maxN = max(1, min(maxN, embedResultBytes/(dims*4*4/3+8)))
	}
	var out [][2]int
	start, size := 0, 0
	for i, s := range inputs {
		if i > start && (i-start >= maxN || size+len(s) > protocol.MaxEmbedBytes) {
			out = append(out, [2]int{start, i})
			start, size = i, 0
		}
		size += len(s)
	}
	return append(out, [2]int{start, len(inputs)})
}

func minContext(as []Agent) int {
	m := 0
	for _, a := range as {
		if a.ContextMax > 0 && (m == 0 || a.ContextMax < m) {
			m = a.ContextMax
		}
	}
	return m
}
