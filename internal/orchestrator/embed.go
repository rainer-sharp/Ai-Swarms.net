// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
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

// embedPrivacy: höchstens trusted (§ 3). reduced gilt wie trusted, denn ein
// pseudonymisierter Text ergäbe einen anderen Vektor.
func embedPrivacy(p protocol.PrivacyClass) (protocol.PrivacyClass, error) {
	switch p {
	case "", protocol.PrivacyReduced:
		return protocol.PrivacyTrusted, nil
	case protocol.PrivacyPublic:
		return "", privacyError{"dokumente gehen nicht an fremde knoten (freigabeklasse public); embeddings höchstens trusted"}
	}
	if !p.Valid() {
		return "", fmt.Errorf("%w: privacy_class %q unbekannt", ErrEmbedInput, p)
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
	privacy, err := embedPrivacy(req.Privacy)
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
	steps, first := o.embedDispatch(cctx, ans, privacy, req, parts, cands, want)
	for _, st := range steps {
		ans.Steps = append(ans.Steps, st...)
	}
	return ans, first
}

func (o *Orchestrator) embedPart(ctx context.Context, taskID string, privacy protocol.PrivacyClass, req EmbedRequest, p [2]int, cands []Agent, want int) ([][]float32, int, []Step, error) {
	inputs := req.Inputs[p[0]:p[1]]
	r := &run{o: o, taskID: taskID, budget: &budget{}, req: Request{Privacy: privacy, Skill: SkillEmbed,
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

// embedWorkers: gleichzeitige Teilaufträge an einen Anbieter: seine freien
// Plätze, mindestens einer, höchstens vier; eigene Modelle zwei.
// Verteilung der Teile (spec/retrieval.md § 2). Der Knoten führt über alle
// Anfragen hinweg Buch, wie viele Teile bei jedem Anbieter laufen und wie
// schnell er ist, und schickt jeden Teil dorthin, wo er voraussichtlich am
// schnellsten fertig wird. Mehr Teile, als ein Anbieter Plätze hat, schickt
// er ihm nicht: Abgewiesene Teile warteten mit wachsenden Pausen. Scheitert
// ein Anbieter, gilt er für diese Anfrage als ausgefallen, und sein Teil geht
// an einen anderen. Ist nichts mehr offen und läuft ein Teil doppelt so lange
// wie fertige im Mittel, rechnet ein anderer freier Anbieter ihn ein zweites
// Mal; das erste Ergebnis gilt.

type embedProvider struct {
	inflight int
	perText  float64 // gleitender Mittelwert, Sekunden je Text; 0: unbekannt
}

type embedBook struct {
	mu    sync.Mutex
	prov  map[string]*embedProvider
	freed chan struct{} // wird bei jeder Freigabe geschlossen und ersetzt
}

func (b *embedBook) get(key string) *embedProvider {
	if b.prov == nil {
		b.prov = map[string]*embedProvider{}
	}
	p := b.prov[key]
	if p == nil {
		p = &embedProvider{}
		b.prov[key] = p
	}
	return p
}

// waitFree liefert einen Kanal, der bei der nächsten Freigabe schließt.
func (b *embedBook) waitFree() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.freed == nil {
		b.freed = make(chan struct{})
	}
	return b.freed
}

// pick belegt einen Platz beim Anbieter, bei dem ein weiterer Teil
// voraussichtlich am frühesten fertig ist; false: keiner frei.
func (b *embedBook) pick(cands []Agent, skip func(Agent) bool) (Agent, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	known := 0.0 // für unbekannte Anbieter: der schnellste bekannte, damit sie drankommen
	for _, a := range cands {
		if t := b.get(a.key()).perText; t > 0 && (known == 0 || t < known) {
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
		p := b.get(a.key())
		t := p.perText
		if t == 0 {
			t = known
		}
		queue := float64(p.inflight/embedWorkers(a) + 1)
		if sc := queue * t; best < 0 || sc < score || sc == score && b.get(cands[best].key()).inflight >= embedWorkers(cands[best]) {
			best, score = i, sc
		}
	}
	if best < 0 || b.get(cands[best].key()).inflight >= embedWorkers(cands[best]) {
		return Agent{}, false
	}
	b.get(cands[best].key()).inflight++
	return cands[best], true
}

// release gibt den Platz frei und lernt das Tempo aus einem gelungenen Teil.
func (b *embedBook) release(a Agent, texts int, took time.Duration, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.get(a.key())
	p.inflight--
	if ok && texts > 0 {
		t := took.Seconds() / float64(texts)
		if p.perText == 0 {
			p.perText = t
		} else {
			p.perText = 0.7*p.perText + 0.3*t
		}
	}
	if b.freed != nil {
		close(b.freed)
		b.freed = nil
	}
}

type embedResult struct {
	i      int
	agent  Agent
	vecs   [][]float32
	tokens int
	steps  []Step
	err    error
}

func (o *Orchestrator) embedDispatch(ctx context.Context, ans *EmbedAnswer, privacy protocol.PrivacyClass, req EmbedRequest,
	parts [][2]int, cands []Agent, want int) ([][]Step, error) {
	n := len(parts)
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
	results := make(chan embedResult)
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
			vecs, tokens, st, err := o.embedPart(pctx[i], ans.TaskID, privacy, req, parts[i], []Agent{a}, want)
			o.embeds.release(a, parts[i][1]-parts[i][0], time.Since(start), err == nil)
			select {
			case results <- embedResult{i: i, agent: a, vecs: vecs, tokens: tokens, steps: st, err: err}:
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
		free := o.embeds.waitFree()
		for len(pending) > 0 && ctx.Err() == nil {
			a, ok := o.embeds.pick(cands, func(a Agent) bool { return dead[a.key()] })
			if !ok {
				break
			}
			launch(pending[0], a)
			pending = pending[1:]
		}
		if len(pending) == 0 && ctx.Err() == nil {
			for i := range n {
				if done[i] || running[i] != 1 || !slow(i) {
					continue
				}
				own := owner[i]
				if a, ok := o.embeds.pick(cands, func(a Agent) bool { return dead[a.key()] || a.key() == own }); ok {
					launch(i, a) // zweite Kopie
				}
			}
		}
		alive := slices.ContainsFunc(cands, func(a Agent) bool { return !dead[a.key()] })
		if active == 0 && (!alive || ctx.Err() != nil) {
			if ctx.Err() != nil {
				return steps, ctx.Err()
			}
			return steps, fmt.Errorf("teil %d von %d: %w", pending[0]+1, n, lastErr)
		}
		var r embedResult
		select {
		case r = <-results:
		case <-free:
			continue
		case <-time.After(100 * time.Millisecond): // Takt für langsame Teile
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
			copy(ans.Vectors[parts[r.i][0]:parts[r.i][1]], r.vecs)
			ans.PromptTokens += r.tokens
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

func embedWorkers(a Agent) int {
	if a.Local {
		return 2
	}
	return max(1, min(a.Slots, 4))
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
