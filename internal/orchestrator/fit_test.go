// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type rated struct{ r, rd float64 }

// measured: feste Messwerte je "agent skill".
func measured(m map[string]rated) func(Agent, string) (float64, float64, bool) {
	return func(a Agent, skill string) (float64, float64, bool) {
		v, ok := m[a.ID+" "+skill]
		return v.r, v.rd, ok
	}
}

var fitDir = staticDir{
	{ID: "chef", Local: true, Family: "qwen", Strength: 9, Skills: []string{"general"}},
	{ID: "coder", Local: true, Family: "llama", Strength: 5, Skills: []string{"code.python"}},
	{ID: "rechner", Local: true, Family: "mistral", Strength: 5, Skills: []string{"reasoning.math"}},
	{ID: "maler", Local: true, Family: "bild", Skills: []string{SkillImageGen}},
}

func TestSkillLevels(t *testing.T) {
	known := []string{"code.python", "general", SkillImageGen, "reasoning.math"}
	for _, c := range []struct {
		name       string
		m          map[string]rated
		code, math string
	}{
		{"ohne messwerte", nil, FitUnknown, FitUnknown},
		{"spezialist besser", map[string]rated{"chef code.python": {1400, 80}, "coder code.python": {1700, 80}}, FitBetter, FitUnknown},
		{"spezialist schlechter", map[string]rated{"chef code.python": {1900, 80}, "coder code.python": {1300, 80}}, FitNotBetter, FitUnknown},
		{"bereiche überschneiden sich", map[string]rated{"chef code.python": {1500, 120}, "coder code.python": {1700, 120}}, FitNotBetter, FitUnknown},
		{"nur der maßstab gemessen", map[string]rated{"chef reasoning.math": {1900, 80}}, FitUnknown, FitUnknown},
		{"nur der spezialist gemessen", map[string]rated{"rechner reasoning.math": {1900, 80}}, FitUnknown, FitUnknown},
	} {
		r := &run{o: &Orchestrator{Dir: fitDir, Measure: measured(c.m)}, req: Request{Privacy: protocol.PrivacyTrusted}}
		want := map[string]string{"code.python": c.code, "reasoning.math": c.math, SkillImageGen: FitMissing}
		if got := r.skillLevels(fitDir[0], known); !maps.Equal(got, want) {
			t.Errorf("%s: %v, erwartet %v", c.name, got, want)
		}
	}
	r := &run{o: &Orchestrator{Dir: fitDir}, req: Request{Privacy: protocol.PrivacyTrusted}}
	if got := r.skillLevels(fitDir[0], known); got != nil {
		t.Errorf("stufen ohne kompetenzprofil: %v", got)
	}
}

// TestCastMeasuredBeforeClaimed: Wer gesichert besser gemessen ist, kommt vor
// einem, der die Fähigkeit nur angibt. Ungemessene behalten ihren Platz,
// Prüfer und Planer werden wie bisher besetzt.
func TestCastMeasuredBeforeClaimed(t *testing.T) {
	dir := staticDir{
		{ID: "chef", Local: true, Skills: []string{"general"}},
		{ID: "schwach", Local: true, Skills: []string{"code.python"}},
		{ID: "neu", Local: true, Skills: []string{"code.python"}},
	}
	m := map[string]rated{"chef code.python": {1900, 80}, "schwach code.python": {1300, 80}}
	ids := func(as []Agent) (out []string) {
		for _, a := range as {
			out = append(out, a.ID)
		}
		return
	}
	for _, c := range []struct {
		name string
		m    map[string]rated
		want []string
	}{
		{"nur angegeben schwach", m, []string{"neu", "chef", "schwach"}},
		{"alle gemessen", map[string]rated{"chef code.python": {1900, 80}, "schwach code.python": {1300, 80}, "neu code.python": {1400, 80}},
			[]string{"chef", "schwach", "neu"}},
		{"nicht gesichert", map[string]rated{"chef code.python": {1600, 150}, "schwach code.python": {1400, 150}}, []string{"schwach", "neu", "chef"}},
		{"ohne messwerte", nil, []string{"schwach", "neu", "chef"}},
	} {
		r := &run{o: &Orchestrator{Dir: dir, Measure: measured(c.m)}, req: Request{Privacy: protocol.PrivacyTrusted, Skill: "code.python"}}
		if got := ids(r.candidates("code.python", false, nil)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, erwartet %v", c.name, got, c.want)
		}
	}
	r := &run{o: &Orchestrator{Dir: dir, Measure: measured(m)}, req: Request{Privacy: protocol.PrivacyTrusted, Skill: "code.python"}}
	if got := ids(r.verifierCandidates(nil)); got[2] != "chef" {
		t.Errorf("prüfer nach erstellerwerten besetzt: %v", got)
	}
}

const codeMathPlan = `{"nodes":[{"id":"a","skill":"code.python","prompt":"Schreibe f.","deps":[]},` +
	`{"id":"b","skill":"reasoning.math","prompt":"Rechne.","deps":[]}],"synthesis":"beides"}`

func fitExec(plan string, seen *Task) *fakeExec {
	fn := func(t Task) (string, error) {
		if t.Role == protocol.RolePlanner {
			*seen = t
			return plan, nil
		}
		return "antwort", nil
	}
	m := map[string]func(Task) (string, error){}
	for _, a := range fitDir {
		m[a.ID] = fn
	}
	return &fakeExec{fn: m}
}

func TestDecomposeUsesLevels(t *testing.T) {
	weak := map[string]rated{"chef code.python": {1900, 80}, "coder code.python": {1300, 80},
		"chef reasoning.math": {1900, 80}, "rechner reasoning.math": {1400, 80}}
	strong := map[string]rated{"chef code.python": {1400, 80}, "coder code.python": {1800, 80},
		"chef reasoning.math": {1900, 80}, "rechner reasoning.math": {1400, 80}}
	onlyGeneral := `{"nodes":[{"id":"a","skill":"general","prompt":"x","deps":[]},{"id":"b","skill":"general","prompt":"y","deps":[]}],"synthesis":""}`
	for _, c := range []struct {
		name, plan string
		measure    func(Agent, string) (float64, float64, bool)
		divided    bool
		a          string // wer Teilaufgabe a bekommt
	}{
		{"keiner besser", codeMathPlan, measured(weak), false, ""},
		{"spezialist besser", codeMathPlan, measured(strong), true, "coder"},
		{"nur general", onlyGeneral, measured(nil), false, ""},
		{"nicht gemessen", codeMathPlan, measured(nil), true, "coder"},
		{"ohne bandit", onlyGeneral, nil, true, "chef"},
	} {
		var seen Task
		o := &Orchestrator{Dir: fitDir, Exec: fitExec(c.plan, &seen), Default: PatternSingle, Measure: c.measure}
		ans, err := o.Run(context.Background(), Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "f und eine Rechnung"}},
			Pattern: PatternDecompose, Privacy: protocol.PrivacyTrusted, Limits: protocol.Limits{MaxTokens: 50000}})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := len(ans.Graph) > 0; got != c.divided {
			t.Errorf("%s: zerlegt %v", c.name, got)
		}
		// Das Profil ist lokal, der Planer kann ein fremdes Modell sein.
		if sys := seen.Messages[0].Content; strings.Contains(sys, "besser") || strings.Contains(sys, "gemessen") {
			t.Errorf("%s: anweisung verrät messwerte:\n%s", c.name, sys)
		}
		if seen.Limits.MaxTokens != planMaxTokens {
			t.Errorf("%s: planer mit %d tokens", c.name, seen.Limits.MaxTokens)
		}
		for _, s := range ans.Steps {
			if s.Node == "a" && s.AgentID != c.a {
				t.Errorf("%s: teilaufgabe a bei %s", c.name, s.AgentID)
			}
		}
		if c.name == "spezialist besser" && (ans.Graph[0].Fit != FitBetter || ans.Graph[1].Fit != FitNotBetter) {
			t.Errorf("stufen in der antwort: %+v", ans.Graph)
		}
		if c.name == "ohne bandit" && ans.Graph[0].Fit != "" {
			t.Errorf("stufe ohne kompetenzprofil: %+v", ans.Graph)
		}
	}
}

func TestPlanContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	p, stop := planContext(ctx)
	defer stop()
	if d, ok := p.Deadline(); !ok || time.Until(d) > 31*time.Second || time.Until(d) < 25*time.Second {
		t.Fatalf("frist des planers: %v", time.Until(d))
	}
	p, stop = planContext(context.Background())
	defer stop()
	if _, ok := p.Deadline(); ok {
		t.Fatal("frist ohne frist des auftrags")
	}
}

func TestMergeRest(t *testing.T) {
	lv := map[string]string{"code.python": FitNotBetter, "reasoning.math": FitBetter, SkillImageGen: FitMissing}
	n := func(id, skill string, deps ...string) planNode {
		return planNode{ID: id, Skill: skill, Prompt: "text " + id, Deps: deps}
	}
	show := func(p plan) (out []string) {
		for _, n := range p.Nodes {
			out = append(out, n.ID+":"+n.Skill+":"+strings.Join(n.Deps, ","))
		}
		return
	}
	for _, c := range []struct {
		name   string
		levels map[string]string
		in     []planNode
		want   []string
	}{
		{"rest wird eins", lv, []planNode{n("a", "code.python"), n("b", SkillImageGen), n("c", "general", "a")}, []string{"a:general:", "b:image.generate:"}},
		{"gleiche fähigkeit bleibt", lv, []planNode{n("a", "code.python"), n("b", "code.python", "a"), n("c", "reasoning.math")}, []string{"a:code.python:", "c:reasoning.math:"}},
		{"nachfolger umgehängt", lv, []planNode{n("a", "general"), n("b", "general"), n("c", "reasoning.math", "a", "b")}, []string{"a:general:", "c:reasoning.math:a"}},
		{"kreis: plan bleibt", lv, []planNode{n("a", "general"), n("b", "reasoning.math", "a"), n("c", "general", "b")}, []string{"a:general:", "b:reasoning.math:a", "c:general:b"}},
		{"nur einer", lv, []planNode{n("a", "code.python"), n("b", SkillImageGen)}, []string{"a:code.python:", "b:image.generate:"}},
		{"ohne profil", nil, []planNode{n("a", "general"), n("b", "general")}, []string{"a:general:", "b:general:"}},
	} {
		if got := show(mergeRest(plan{Nodes: c.in}, c.levels)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, erwartet %v", c.name, got, c.want)
		}
	}
	p := mergeRest(plan{Nodes: []planNode{n("a", "general"), n("b", "general")}}, lv)
	if p.Nodes[0].Prompt != "1) text a\n\n2) text b" {
		t.Errorf("text: %q", p.Nodes[0].Prompt)
	}
}

// TestLearnedCasting: Abnahme aus spec/cooperation.md § 6.3. Künstliche
// Agenten bekannter Güte, einziges Signal sind Kanarien in der Quote des
// Knotens. Nach dem Lernen gehen mindestens 90 % der Code-Aufgaben an den
// besseren Agenten, gleich ob das der Generalist oder der Spezialist ist.
func TestLearnedCasting(t *testing.T) {
	const tasks, tail = 2000, 500
	for _, c := range []struct {
		name        string
		chef, coder float64
		best        string
	}{
		{"starker generalist", 0.95, 0.3, "chef"},
		{"starker spezialist", 0.4, 0.95, "coder"},
	} {
		for seed := uint64(1); seed <= 5; seed++ {
			rng := rand.New(rand.NewPCG(seed, 11))
			p := profile.Open("")
			dir := staticDir{fitDir[0], fitDir[1]}
			o := &Orchestrator{Dir: dir,
				Cast:    func(a Agent, s string, _ bool) float64 { return p.SampleCreator(a.ID, s, a.Strength, rng) },
				Measure: func(a Agent, s string) (float64, float64, bool) { return p.Measured(a.ID, s) }}
			seen, sent := map[string]int{}, map[string]int{}
			hits := 0
			for i := range tasks {
				skill := "code.python"
				if i%2 == 1 {
					skill = "general" // der Alltag des Generalisten; daraus entstehen seine Kanarien
				}
				r := &run{o: o, req: Request{Privacy: protocol.PrivacyTrusted, Skill: skill}}
				a := r.candidates(skill, false, nil)[0]
				if skill == "code.python" && i >= tasks-tail && a.ID == c.best {
					hits++
				}
				// Kanarien wie node/canary.go: der Generalist wechselt zwischen
				// seiner Fähigkeit und der des Spezialisten.
				can := "code.python"
				if a.ID == "chef" && rng.IntN(2) == 0 {
					can = "general"
				}
				rate := 0.05
				if p.Newcomer(a.ID, can, false) {
					rate = 0.2
				}
				seen[a.ID]++
				if float64(sent[a.ID]+1) <= rate*float64(seen[a.ID]) {
					sent[a.ID]++
					q := c.chef
					if a.ID == "coder" {
						q = c.coder
					}
					p.RecordCanary(profile.CanaryResult{Agent: a.ID, Strength: a.Strength, Skill: can, Correct: rng.Float64() < q})
				}
			}
			share := float64(hits) / (tail / 2)
			t.Logf("%s, seed %d: %.0f %% beim besseren", c.name, seed, 100*share)
			if share < 0.9 {
				t.Errorf("%s, seed %d: nur %.0f %% beim besseren agenten", c.name, seed, 100*share)
			}
		}
	}
}
