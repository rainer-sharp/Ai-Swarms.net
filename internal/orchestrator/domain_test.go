// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type domainCase struct {
	Set    string `json:"set"`
	Domain string `json:"domain"`
	Text   string `json:"text"`
}

// TestDomainExamples misst die Erkennung der Fachgebiete an Beispielen
// (testdata/domain.jsonl) und hält sie über einer Mindestquote:
//
//   - dev: an diesen Beispielen wurden die Regeln angepasst.
//   - model: von einem Sprachmodell geschrieben, für eine Runde Anpassung
//     benutzt (davor 33 von 100 erkannt, 3 von 100 fälschlich).
//   - control: ebenso, aber erst nach dem Festlegen der Regeln gemessen; die
//     ehrlichste der Zahlen (65 von 100 erkannt, 2 von 100 fälschlich; diese
//     beiden Wendungen zählen seither nur noch zusammen mit anderen). Fehler
//     hier nicht durch einzelne Stichwörter beheben, sonst geht die Kontrolle
//     verloren.
//
// Eine Anfrage ohne Gebiet darf nie eines bekommen.
func TestDomainExamples(t *testing.T) {
	least := map[string]int{"dev": 39, "model": 90, "control": 64}
	hits, total := map[string]int{}, map[string]int{}
	for _, c := range readJSONL[domainCase](t, "testdata/domain.jsonl") {
		got := strings.TrimPrefix(RouteDomain([]protocol.ChatMessage{{Role: "user", Content: c.Text}}), protocol.DomainPrefix)
		if c.Domain == "" {
			if got != "" {
				t.Errorf("%s: %q → %s, erwartet kein Gebiet", c.Set, c.Text, got)
			}
			continue
		}
		total[c.Set]++
		if got == c.Domain {
			hits[c.Set]++
		} else {
			t.Logf("%s: %q → %q, erwartet %s", c.Set, c.Text, got, c.Domain)
		}
	}
	for set, n := range least {
		t.Logf("%-6s %d/%d", set, hits[set], total[set])
		if hits[set] < n {
			t.Errorf("%s: %d von %d erkannt, mindestens %d erwartet", set, hits[set], total[set], n)
		}
	}
}

func TestDomainLongText(t *testing.T) {
	filler := strings.Repeat("Ein ganz gewöhnlicher Satz über das Wetter. ", 3000)
	for _, text := range []string{taxText + filler, filler + taxText} {
		if d := RouteDomain(userMsg(text)); d != "domain.finance" {
			t.Errorf("%q", d)
		}
	}
}

func TestCleanDomain(t *testing.T) {
	for in, want := range map[string]string{"": "", "none": "none", " Finance ": "domain.finance", "domain.law": "domain.law", "finance.tax": "domain.finance.tax", "bee-keeping": "domain.bee-keeping"} {
		if got, err := CleanDomain(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"domain", "domain.", "a b", "finance\nx", "ü", strings.Repeat("x", 40)} {
		if got, err := CleanDomain(in); !errors.Is(err, ErrUnknownDomain) {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

const (
	taxText  = "Wie verbuche ich eine Anzahlung mit Umsatzsteuer?"
	taxCode  = "Schreibe ein Python-Programm, das Rechnungen mit Umsatzsteuer verbucht."
	plainAsk = "Gib mir ein Rezept für Kartoffelsuppe."
)

// domainSetup: ein Generalist, ein Programmiermodell und die übrigen Agenten.
func domainSetup(more ...Agent) (*Orchestrator, *fakeExec) {
	ok := func(Task) (string, error) { return "antwort", nil }
	ex := &fakeExec{fn: map[string]func(Task) (string, error){"gen": ok, "code": ok}}
	dir := staticDir{
		{ID: "gen", Local: true, Trusted: true, Family: "qwen", Skills: []string{"general"}},
		{ID: "code", Local: true, Trusted: true, Family: "mistral", Skills: []string{"code.python"}},
	}
	for _, a := range more {
		ex.fn[a.ID] = ok
		dir = append(dir, a)
	}
	return &Orchestrator{Exec: ex, Dir: dir}, ex
}

func TestDomainRouting(t *testing.T) {
	fin := Agent{ID: "fin", Local: true, Trusted: true, Family: "llama", Skills: []string{"domain.finance"}}
	med := Agent{ID: "med", Local: true, Trusted: true, Family: "llama", Skills: []string{"domain.medicine"}}
	stranger := Agent{ID: "fremd", PeerID: "x", Family: "llama", Skills: []string{"domain.finance"}}
	friend := stranger
	friend.Trusted = true
	for _, c := range []struct {
		name          string
		agents        []Agent
		req           Request
		skill, domain string
		by, agent     string
	}{
		{"fachfrage", []Agent{fin}, Request{}, "domain.finance", "domain.finance", "rules", "fin"},
		{"code behält seine fähigkeit", []Agent{fin}, Request{Messages: userMsg(taxCode)}, "code.python", "domain.finance", "rules", "code"},
		{"niemand bietet es an", nil, Request{}, "general", "domain.finance", "rules", "gen"},
		{"nur ein nachbargebiet", []Agent{med}, Request{}, "general", "domain.finance", "rules", "gen"},
		{"kein gebiet", []Agent{fin}, Request{Messages: userMsg(plainAsk)}, "general", "", "rules", "gen"},
		{"client nennt es", []Agent{fin}, Request{Messages: userMsg(plainAsk), Domain: "finance"}, "domain.finance", "domain.finance", "request", "fin"},
		{"client nennt ein anderes", []Agent{fin, med}, Request{Domain: "medicine"}, "domain.medicine", "domain.medicine", "request", "med"},
		{"client schaltet ab", []Agent{fin}, Request{Domain: "none"}, "general", "", "rules", "gen"},
		{"client nennt die fähigkeit", []Agent{fin}, Request{Skill: "general"}, "general", "", "request", "gen"},
		{"fremder behauptet es nur", []Agent{stranger}, Request{Privacy: protocol.PrivacyPublic}, "general", "domain.finance", "rules", "gen"},
		{"fremder, fähigkeit genannt", []Agent{stranger}, Request{Skill: "domain.finance", Privacy: protocol.PrivacyPublic}, "domain.finance", "", "request", "gen"},
		{"vertrauter peer", []Agent{friend}, Request{}, "domain.finance", "domain.finance", "rules", "fremd"},
		{"vertrauter peer, aber local", []Agent{friend}, Request{Privacy: protocol.PrivacyLocal}, "general", "domain.finance", "rules", "gen"},
	} {
		o, ex := domainSetup(c.agents...)
		c.req.Pattern = PatternSingle
		if c.req.Messages == nil {
			c.req.Messages = userMsg(taxText)
		}
		if c.req.Privacy == "" {
			c.req.Privacy = protocol.PrivacyTrusted
		}
		ans, err := o.Run(t.Context(), c.req)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if ans.Skill != c.skill || ans.Domain != c.domain || ans.RoutedBy != c.by || !slices.Equal(ex.calls, []string{"specialist:" + c.agent}) {
			t.Errorf("%s: skill %s, gebiet %q, durch %s, aufrufe %v", c.name, ans.Skill, ans.Domain, ans.RoutedBy, ex.calls)
		}
	}
	o, _ := domainSetup(fin)
	if _, err := o.Run(t.Context(), Request{Messages: userMsg(taxText), Domain: "a b", Privacy: protocol.PrivacyLocal}); !errors.Is(err, ErrUnknownDomain) {
		t.Errorf("ungültiges gebiet: %v", err)
	}
}

// TestDomainStrangerMeasured: Mit Messwerten zählt das Gebiet eines Fremden.
func TestDomainStrangerMeasured(t *testing.T) {
	o, ex := domainSetup(Agent{ID: "fremd", PeerID: "x", Family: "llama", Skills: []string{"domain.finance"}})
	o.Measure = func(a Agent, skill string) (float64, float64, bool) { return 1700, 50, a.ID == "fremd" }
	var searched []string
	o.Discover = func(_ context.Context, skill string) { searched = append(searched, skill) }
	ans, err := o.Run(t.Context(), Request{Messages: userMsg(taxText), Pattern: PatternSingle, Privacy: protocol.PrivacyPublic})
	if err != nil || ans.Skill != "domain.finance" || !slices.Equal(ex.calls, []string{"specialist:fremd"}) {
		t.Fatalf("%+v %v %v", ans, ex.calls, err)
	}
	// Ein erkanntes Gebiet wird nicht im Netz gesucht, Generalisten schon.
	if !slices.Equal(searched, []string{"general"}) {
		t.Errorf("gesucht: %v", searched)
	}
}

// TestDomainRouterModel: Das Router-Modell wird nur nach dem Gebiet gefragt,
// wenn es ein Fachmodell gibt; Unsinn im zweiten Feld kostet nur das Gebiet.
func TestDomainRouterModel(t *testing.T) {
	const vague = "Was muss ich beim Verkauf meiner Firma beachten?"
	fin := Agent{ID: "fin", Local: true, Trusted: true, Family: "llama", Skills: []string{"domain.finance"}}
	for _, c := range []struct {
		name, answer  string
		agents        []Agent
		schema        string
		skill, domain string
	}{
		{"erkannt", `{"category":"general","domain":"finance"}`, []Agent{fin}, routerDomainSchema, "domain.finance", "domain.finance"},
		{"keins", `{"category":"general","domain":"none"}`, []Agent{fin}, routerDomainSchema, "general", ""},
		{"unsinn", `{"category":"math","domain":"astrology"}`, []Agent{fin}, routerDomainSchema, "reasoning.math", ""},
		{"falscher typ", `{"category":"general","domain":7}`, []Agent{fin}, routerDomainSchema, "general", ""},
		{"ohne fachmodell nicht gefragt", `{"category":"general","domain":"finance"}`, nil, routerSchema, "general", ""},
	} {
		o, ex := domainSetup(append(c.agents, Agent{ID: "router", Local: true, Trusted: true, Family: "phi", Skills: []string{"audio.none"}})...)
		o.RouterAgent = "router"
		var seen Task
		ex.fn["router"] = func(t Task) (string, error) { seen = t; return c.answer, nil }
		ans := ask(t, o, vague, protocol.PrivacyTrusted)
		if ans.Skill != c.skill || ans.Domain != c.domain || ans.RoutedBy != "model" || seen.JSONSchema != c.schema {
			t.Errorf("%s: skill %s, gebiet %q, durch %s, schema %s", c.name, ans.Skill, ans.Domain, ans.RoutedBy, seen.JSONSchema)
		}
	}
}

func userMsg(text string) []protocol.ChatMessage {
	return []protocol.ChatMessage{{Role: "user", Content: text}}
}
