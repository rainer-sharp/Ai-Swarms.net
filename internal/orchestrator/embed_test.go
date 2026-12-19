// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// embedExec: Vektor je Text, letzter Wert = Länge des Textes, damit die
// Reihenfolge prüfbar ist; fail lässt Anbieter scheitern.
type embedExec struct {
	mu    sync.Mutex
	calls map[string]int
	fail  map[string]bool
	dims  int
}

// n: Aufrufe eines Anbieters; auch nach dem Ende laufen zweite Kopien noch
// nach, deshalb nur unter der Sperre lesen.
func (e *embedExec) n(id string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[id]
}

// snapshot: Kopie aller Aufrufe für Fehlermeldungen.
func (e *embedExec) snapshot() map[string]int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return maps.Clone(e.calls)
}

func (e *embedExec) Execute(_ context.Context, a Agent, t Task) (protocol.Result, error) {
	e.mu.Lock()
	e.calls[a.ID]++
	e.mu.Unlock()
	if t.Embed == nil {
		return protocol.Result{}, errors.New("kein embedding-auftrag")
	}
	if e.fail[a.ID] {
		return protocol.Result{}, fmt.Errorf("%s ausgefallen", a.ID)
	}
	var out [][]byte
	for _, s := range t.Embed.Inputs {
		v := make([]float32, e.dims)
		v[e.dims-1] = float32(len(s))
		out = append(out, protocol.EncodeVector(v))
	}
	return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Vectors: out, Content: "ok"},
		Usage: protocol.Usage{PromptTokens: len(t.Embed.Inputs)}}, nil
}

func embedAgent(id string, local, trusted bool, model string, probe ...float64) Agent {
	if len(probe) == 0 {
		probe = []float64{1, 0, 0.5}
	}
	return Agent{ID: id, PeerID: "p-" + id, Local: local, Trusted: trusted, Skills: []string{SkillEmbed}, ContextMax: 2048,
		Embed: &protocol.EmbedInfo{Model: model, Dims: 4, Probe: probe}}
}

func texts(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strings.Repeat("x", i%50+1)
	}
	return out
}

func TestEmbedOrderAndFailover(t *testing.T) {
	dir := staticDir{
		{ID: "chat", Local: true, Skills: []string{"general"}},
		embedAgent("eins", true, true, "nomic-embed-text"),
		embedAgent("zwei", false, true, "nomic-embed-text:latest"),
		embedAgent("anderes", false, true, "bge-m3"),
		embedAgent("fremd", false, false, "nomic-embed-text"),
	}
	ex := &embedExec{calls: map[string]int{}, fail: map[string]bool{"eins": true}, dims: 4}
	o := &Orchestrator{Dir: dir, Exec: ex}
	in := texts(600)
	ans, err := o.Embed(context.Background(), EmbedRequest{Model: "nomic-embed-text:latest", Inputs: in, Privacy: protocol.PrivacyTrusted})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Chunks != 3 || len(ans.Vectors) != 600 || ans.Model != "nomic-embed-text" || ans.PromptTokens != 600 {
		t.Fatalf("teile %d, vektoren %d, modell %s, tokens %d", ans.Chunks, len(ans.Vectors), ans.Model, ans.PromptTokens)
	}
	for i, v := range ans.Vectors {
		if int(v[3]) != len(in[i]) {
			t.Fatalf("vektor %d gehört zu text der länge %v", i, v[3])
		}
	}
	// Ausweichen nur auf dasselbe Modell, nie auf Fremde oder ein anderes Modell.
	if ex.n("zwei") != 3 || ex.n("anderes") != 0 || ex.n("fremd") != 0 || ex.n("chat") != 0 {
		t.Fatalf("aufrufe: %v", ex.snapshot())
	}
	// Fällt auch der zweite aus, scheitert die ganze Anfrage.
	ex.fail["zwei"] = true
	if _, err := o.Embed(context.Background(), EmbedRequest{Model: "nomic-embed-text", Inputs: in, Privacy: protocol.PrivacyTrusted}); err == nil {
		t.Fatal("anfrage trotz ausfall aller anbieter gelungen")
	}
}

func TestEmbedFingerprint(t *testing.T) {
	ex := &embedExec{calls: map[string]int{}, fail: map[string]bool{}, dims: 4}
	ref := map[string]protocol.EmbedInfo{}
	accept := func(i protocol.EmbedInfo) bool {
		r, ok := ref[i.Model]
		if !ok {
			ref[i.Model] = i
			return true
		}
		return protocol.SameEmbedModel(r, i)
	}
	o := &Orchestrator{Dir: staticDir{embedAgent("eigen", true, true, "emb", 1, 0, 0.5), embedAgent("anders", false, true, "emb", 0, 1, -0.5)},
		Exec: ex, EmbedRef: accept}
	for range 5 {
		if _, err := o.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: texts(3), Privacy: protocol.PrivacyTrusted}); err != nil {
			t.Fatal(err)
		}
	}
	if ex.n("anders") != 0 || ex.n("eigen") != 5 {
		t.Fatalf("aufrufe: %v", ex.snapshot())
	}
	// Bleibt nur das andere Modell, scheitert die Anfrage mit klarer Meldung.
	o.Dir = staticDir{embedAgent("anders", false, true, "emb", 0, 1, -0.5)}
	_, err := o.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: texts(3), Privacy: protocol.PrivacyTrusted})
	if !errors.Is(err, ErrNoAgent) || !strings.Contains(err.Error(), "fingerabdruck") {
		t.Fatalf("anderes modell: %v", err)
	}
}

func TestEmbedRequestChecks(t *testing.T) {
	o := &Orchestrator{Dir: staticDir{embedAgent("eigen", true, true, "emb")}, Exec: &embedExec{calls: map[string]int{}, dims: 4}}
	for _, c := range []struct {
		name string
		req  EmbedRequest
		want error
	}{
		{"swarmainet", EmbedRequest{Model: "swarmainet", Inputs: []string{"a"}}, ErrEmbedInput},
		{"leer", EmbedRequest{Model: "emb"}, ErrEmbedInput},
		{"leerer text", EmbedRequest{Model: "emb", Inputs: []string{"a", " "}}, ErrEmbedInput},
		{"zu lang", EmbedRequest{Model: "emb", Inputs: []string{strings.Repeat("wort ", 2000)}}, ErrEmbedInput},
		{"unbekannt", EmbedRequest{Model: "bge-m3", Inputs: []string{"a"}}, ErrUnknownEmbedModel},
		{"öffentlich", EmbedRequest{Model: "emb", Inputs: []string{"a"}, Privacy: protocol.PrivacyPublic}, ErrPrivacy},
		{"gekürzt, server kann es nicht", EmbedRequest{Model: "emb", Inputs: []string{"a"}, Dimensions: 2}, nil},
	} {
		_, err := o.Embed(context.Background(), c.req)
		if c.want == nil && (err == nil || !strings.Contains(err.Error(), "dimensions")) || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// reduced gilt wie trusted; local nur eigene.
	ans, err := o.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: []string{"a"}, Privacy: protocol.PrivacyReduced})
	if err != nil || len(ans.Vectors) != 1 {
		t.Fatalf("reduced: %v", err)
	}
	o.Dir = staticDir{embedAgent("vertraut", false, true, "emb")}
	if _, err := o.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: []string{"a"}, Privacy: protocol.PrivacyLocal}); !errors.Is(err, ErrUnknownEmbedModel) {
		t.Fatalf("local: %v", err)
	}
}

func TestEmbedChunks(t *testing.T) {
	big := strings.Repeat("y", 400<<10)
	for _, c := range []struct {
		name   string
		inputs []string
		dims   int
		want   string
	}{
		{"anzahl", texts(513), 8, "[[0 256] [256 512] [512 513]]"},
		{"bytes", []string{big, big, big}, 8, "[[0 2] [2 3]]"},
		{"lange vektoren", texts(300), 4096, "[[0 119] [119 238] [238 300]]"},
	} {
		if got := fmt.Sprint(embedChunks(c.inputs, c.dims)); got != c.want {
			t.Errorf("%s: %s, erwartet %s", c.name, got, c.want)
		}
	}
}

// TestEmbedNotForChat: Ein Embedding-Modell bekommt nie einen Chat-Auftrag.
func TestEmbedNotForChat(t *testing.T) {
	r := &run{o: &Orchestrator{Dir: staticDir{embedAgent("emb", true, true, "emb"), {ID: "chat", Local: true, Skills: []string{"general"}}}},
		req: Request{Privacy: protocol.PrivacyTrusted}}
	for _, s := range []string{"general", "code.python"} {
		if c := r.candidates(s, false, nil); len(c) != 1 || c[0].ID != "chat" {
			t.Errorf("%s: %+v", s, c)
		}
	}
}

// TestEmbedRequeue: Fällt ein Anbieter mitten im Stapel aus, übernehmen die
// übrigen seine Teile, auch wenn sie selbst ausgelastet sind.
func TestEmbedRequeue(t *testing.T) {
	a, b := embedAgent("eins", false, true, "emb"), embedAgent("zwei", false, true, "emb")
	a.Slots, b.Slots = 1, 1
	ex := &embedExec{calls: map[string]int{}, fail: map[string]bool{}, dims: 4}
	flaky := &failAfter{embedExec: ex, agent: "eins", after: 2}
	o := &Orchestrator{Dir: staticDir{a, b}, Exec: flaky}
	in := texts(10 * protocol.MaxEmbedInputs)
	ans, err := o.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: in, Privacy: protocol.PrivacyTrusted})
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range ans.Vectors {
		if int(v[3]) != len(in[i]) {
			t.Fatalf("vektor %d fehlt oder falsch", i)
		}
	}
	if ex.n("zwei") < 8 {
		t.Fatalf("aufrufe: %v", ex.snapshot())
	}
}

// failAfter lässt einen Anbieter nach einigen Teilen ausfallen.
type failAfter struct {
	*embedExec
	agent string
	after int
	n     int
	mu    sync.Mutex
}

func (f *failAfter) Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error) {
	if a.ID == f.agent {
		f.mu.Lock()
		f.n++
		dead := f.n > f.after
		f.mu.Unlock()
		if dead {
			return protocol.Result{}, fmt.Errorf("%s weg", a.ID)
		}
	}
	return f.embedExec.Execute(ctx, a, t)
}

// slowExec: ein langsamer Anbieter, der sich abbrechen lässt.
type slowExec struct {
	*embedExec
	slow string
}

func (s slowExec) Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error) {
	d := 10 * time.Millisecond
	if a.ID == s.slow {
		d = 2 * time.Second
	}
	select {
	case <-time.After(d):
	case <-ctx.Done():
		return protocol.Result{}, ctx.Err()
	}
	return s.embedExec.Execute(ctx, a, t)
}

// TestEmbedSlowProvider: Der Stapel wartet nicht auf den langsamen Anbieter;
// sein Teil wird vom schnellen ein zweites Mal gerechnet.
func TestEmbedSlowProvider(t *testing.T) {
	a, b := embedAgent("flott", false, true, "emb"), embedAgent("lahm", false, true, "emb")
	a.Slots, b.Slots = 1, 1
	o := &Orchestrator{Dir: staticDir{a, b}, Exec: slowExec{&embedExec{calls: map[string]int{}, fail: map[string]bool{}, dims: 4}, "lahm"}}
	in := texts(4 * protocol.MaxEmbedInputs)
	start := time.Now()
	ans, err := o.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: in, Privacy: protocol.PrivacyTrusted})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("wartete %v auf den langsamen anbieter", d)
	}
	for i, v := range ans.Vectors {
		if int(v[3]) != len(in[i]) {
			t.Fatalf("vektor %d", i)
		}
	}
	for _, s := range ans.Steps {
		if s.Status == protocol.StatusFailed {
			t.Fatalf("abgebrochene kopie als fehler verbucht: %+v", s)
		}
	}
}
