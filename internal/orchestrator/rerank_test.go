// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// rerankExec: Wert je Dokument = seine Länge, damit Reihenfolge und
// Zusammenführung über Teile prüfbar sind; fail lässt Anbieter scheitern.
type rerankExec struct {
	mu    sync.Mutex
	calls map[string]int
	docs  map[string]int // Dokumente je Anbieter
	fail  map[string]bool
	gone  map[string]bool // Anbieter nicht erreichbar (ErrUnavailable)
}

func (e *rerankExec) Execute(_ context.Context, a Agent, t Task) (protocol.Result, error) {
	e.mu.Lock()
	e.calls[a.ID]++
	if t.Rerank != nil {
		e.docs[a.ID] += len(t.Rerank.Documents)
	}
	e.mu.Unlock()
	if t.Rerank == nil {
		return protocol.Result{}, errors.New("kein reranking-auftrag")
	}
	if e.fail[a.ID] {
		return protocol.Result{}, fmt.Errorf("%s ausgefallen", a.ID)
	}
	if e.gone[a.ID] {
		return protocol.Result{}, fmt.Errorf("%s: %w", a.ID, ErrUnavailable)
	}
	scores := make([]float64, len(t.Rerank.Documents))
	for i, d := range t.Rerank.Documents {
		scores[i] = float64(len(d))
	}
	return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Scores: scores, Content: "ok"},
		Usage: protocol.Usage{PromptTokens: len(scores)}}, nil
}

func newRerankExec() *rerankExec {
	return &rerankExec{calls: map[string]int{}, docs: map[string]int{}, fail: map[string]bool{}, gone: map[string]bool{}}
}

func rerankAgent(id string, local, trusted bool, model string, probe ...float64) Agent {
	if len(probe) == 0 {
		probe = []float64{0.99, 0.2, 0.01, 0}
	}
	return Agent{ID: id, PeerID: "p-" + id, Local: local, Trusted: trusted, Skills: []string{SkillRerank}, ContextMax: 8192,
		Rerank: &protocol.RerankInfo{Model: model, Probe: probe}}
}

// docsOfLen: Dokument i hat die Länge lens[i].
func docsOfLen(lens ...int) []string {
	out := make([]string, len(lens))
	for i, n := range lens {
		out[i] = strings.Repeat("x", n)
	}
	return out
}

func TestRerankOrderTopN(t *testing.T) {
	ex := newRerankExec()
	o := &Orchestrator{Dir: staticDir{{ID: "chat", Local: true, Skills: []string{"general"}}, rerankAgent("eins", true, true, "qwen3-reranker")}, Exec: ex}
	ans, err := o.Rerank(context.Background(), RerankRequest{Model: "qwen3-reranker", Query: "frage", Documents: docsOfLen(3, 7, 1, 7, 5), TopN: 3})
	if err != nil {
		t.Fatal(err)
	}
	// nach Wert absteigend, Gleichstand in Eingabereihenfolge, auf top_n gekürzt
	want := []int{1, 3, 4}
	if len(ans.Results) != 3 || ans.Parts != 1 || ex.calls["chat"] != 0 {
		t.Fatalf("ergebnisse %v, teile %d, aufrufe %v", ans.Results, ans.Parts, ex.calls)
	}
	for i, r := range ans.Results {
		if r.Index != want[i] {
			t.Fatalf("reihenfolge %v, erwartet %v", ans.Results, want)
		}
	}
	ans, _ = o.Rerank(context.Background(), RerankRequest{Model: "qwen3-reranker", Query: "frage", Documents: docsOfLen(3, 7, 1)})
	if len(ans.Results) != 3 {
		t.Fatalf("ohne top_n: %v", ans.Results)
	}
}

func TestRerankSplitAndFailover(t *testing.T) {
	dir := staticDir{
		rerankAgent("eins", true, true, "rr"),
		rerankAgent("zwei", false, true, "rr:latest"),
		rerankAgent("anderes", false, true, "bge-reranker"),
		rerankAgent("fremd", false, false, "rr"),
	}
	ex := newRerankExec()
	ex.fail["eins"] = true
	o := &Orchestrator{Dir: dir, Exec: ex}
	lens := make([]int, 150)
	for i := range lens {
		lens[i] = (i*37)%200 + 1
	}
	ans, err := o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "frage", Documents: docsOfLen(lens...)})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Parts != 3 || len(ans.Results) != 150 || ans.PromptTokens != 150 {
		t.Fatalf("teile %d, ergebnisse %d, tokens %d", ans.Parts, len(ans.Results), ans.PromptTokens)
	}
	for i, r := range ans.Results {
		if float64(lens[r.Index]) != r.Score || i > 0 && r.Score > ans.Results[i-1].Score {
			t.Fatalf("ergebnis %d: %+v", i, r)
		}
	}
	// Ausweichen nur auf dasselbe Modell; alle 150 Dokumente bei „zwei“.
	if ex.docs["zwei"] != 150 || ex.calls["anderes"] != 0 || ex.calls["fremd"] != 0 {
		t.Fatalf("aufrufe %v, dokumente %v", ex.calls, ex.docs)
	}
	// Bis 64 Dokumente ungeteilt an einen Anbieter.
	ex = newRerankExec()
	o.Exec = ex
	ans, err = o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "frage", Documents: docsOfLen(lens[:64]...)})
	if err != nil || ans.Parts != 1 || ex.calls["eins"]+ex.calls["zwei"] != 1 {
		t.Fatalf("64 dokumente: %v, teile %d, aufrufe %v", err, ans.Parts, ex.calls)
	}
	// Fallen alle aus, scheitert die Anfrage.
	ex.fail["eins"], ex.fail["zwei"] = true, true
	if _, err := o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "frage", Documents: docsOfLen(1, 2)}); err == nil {
		t.Fatal("anfrage trotz ausfall aller anbieter gelungen")
	}
}

func TestRerankFingerprint(t *testing.T) {
	ex := newRerankExec()
	ref := map[string]protocol.RerankInfo{}
	accept := func(i protocol.RerankInfo) bool {
		r, ok := ref[i.Model]
		if !ok {
			ref[i.Model] = i
			return true
		}
		return protocol.SameRerankModel(r, i)
	}
	o := &Orchestrator{Dir: staticDir{rerankAgent("eigen", true, true, "rr", 0.99, 0.2, 0.01, 0), rerankAgent("anders", false, true, "rr", 0.6, 0.5, 0.4, 0.1)},
		Exec: ex, RerankRef: accept}
	for range 5 {
		if _, err := o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "q", Documents: docsOfLen(1, 2)}); err != nil {
			t.Fatal(err)
		}
	}
	if ex.calls["anders"] != 0 || ex.calls["eigen"] != 5 {
		t.Fatalf("aufrufe: %v", ex.calls)
	}
	o.Dir = staticDir{rerankAgent("anders", false, true, "rr", 0.6, 0.5, 0.4, 0.1)}
	_, err := o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "q", Documents: docsOfLen(1)})
	if !errors.Is(err, ErrNoAgent) || !strings.Contains(err.Error(), "fingerabdruck") {
		t.Fatalf("anderes modell: %v", err)
	}
}

func TestRerankRequestChecks(t *testing.T) {
	o := &Orchestrator{Dir: staticDir{rerankAgent("eigen", true, true, "rr"), embedAgent("emb", true, true, "nomic")}, Exec: newRerankExec()}
	for _, c := range []struct {
		name string
		req  RerankRequest
		want error
	}{
		{"swarmainet", RerankRequest{Model: "swarmainet", Query: "q", Documents: []string{"a"}}, ErrRerankInput},
		{"ohne frage", RerankRequest{Model: "rr", Documents: []string{"a"}}, ErrRerankInput},
		{"ohne dokumente", RerankRequest{Model: "rr", Query: "q"}, ErrRerankInput},
		{"leeres dokument", RerankRequest{Model: "rr", Query: "q", Documents: []string{"a", " "}}, ErrRerankInput},
		{"top_n negativ", RerankRequest{Model: "rr", Query: "q", Documents: []string{"a"}, TopN: -1}, ErrRerankInput},
		{"zu lang", RerankRequest{Model: "rr", Query: "q", Documents: []string{strings.Repeat("wort ", 8000)}}, ErrRerankInput},
		{"unbekannt", RerankRequest{Model: "bge-reranker", Query: "q", Documents: []string{"a"}}, ErrUnknownRerankModel},
		{"embedding-modell", RerankRequest{Model: "nomic", Query: "q", Documents: []string{"a"}}, ErrUnknownRerankModel},
		{"öffentlich", RerankRequest{Model: "rr", Query: "q", Documents: []string{"a"}, Privacy: protocol.PrivacyPublic}, ErrPrivacy},
	} {
		if _, err := o.Rerank(context.Background(), c.req); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if ans, err := o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "q", Documents: []string{"a"}, Privacy: protocol.PrivacyReduced}); err != nil || len(ans.Results) != 1 {
		t.Fatalf("reduced: %v", err)
	}
}

// Reranking-Modelle bekommen keine Chat-Aufträge.
func TestRerankNotForChat(t *testing.T) {
	agents := fitting([]Agent{rerankAgent("rr", true, true, "rr"), {ID: "chat", Skills: []string{"general"}}}, "general")
	if len(agents) != 1 || agents[0].ID != "chat" {
		t.Fatalf("kandidaten für chat: %v", agents)
	}
	if agents := fitting([]Agent{rerankAgent("rr", true, true, "rr"), {ID: "chat", Skills: []string{"general"}}}, SkillRerank); len(agents) != 1 || agents[0].ID != "rr" {
		t.Fatalf("kandidaten für reranking: %v", agents)
	}
}

// Ist ein Anbieter nicht erreichbar (etwa gerade beendet, aber noch im
// Verzeichnis), weicht die Anfrage sofort auf den nächsten aus, statt bis zu
// unavailMaxWait auf ihn zu warten. Auf der Hardware dauerte das 30 s.
func TestRerankUnreachableNoWait(t *testing.T) {
	ex := newRerankExec()
	ex.gone["eins"] = true
	o := &Orchestrator{Dir: staticDir{rerankAgent("eins", true, true, "rr"), rerankAgent("zwei", false, true, "rr")}, Exec: ex}
	start := time.Now()
	ans, err := o.Rerank(context.Background(), RerankRequest{Model: "rr", Query: "q", Documents: docsOfLen(1, 2, 3)})
	if err != nil || len(ans.Results) != 3 || ex.calls["zwei"] != 1 {
		t.Fatalf("%v, aufrufe %v", err, ex.calls)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("auf den nicht erreichbaren anbieter gewartet: %v", d)
	}
	// Embeddings ebenso.
	eex := &embedExec{calls: map[string]int{}, fail: map[string]bool{}, dims: 4}
	eo := &Orchestrator{Dir: staticDir{embedAgent("eins", true, true, "emb"), embedAgent("zwei", false, true, "emb")}, Exec: unreachable{eex, "eins"}}
	start = time.Now()
	if _, err := eo.Embed(context.Background(), EmbedRequest{Model: "emb", Inputs: texts(3), Privacy: protocol.PrivacyTrusted}); err != nil || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("embeddings: %v nach %v", err, time.Since(start))
	}
}

// unreachable: Agent id ist nicht erreichbar, sonst wie inner.
type unreachable struct {
	inner Executor
	id    string
}

func (u unreachable) Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error) {
	if a.ID == u.id {
		return protocol.Result{}, fmt.Errorf("%s: %w", a.ID, ErrUnavailable)
	}
	return u.inner.Execute(ctx, a, t)
}
