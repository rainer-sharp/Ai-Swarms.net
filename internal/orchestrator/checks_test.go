// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

var testChecks = &Checks{Entry: "f", Cases: []sandbox.Case{{Args: []json.RawMessage{json.RawMessage("1")}, Expect: json.RawMessage("2")}}}

// fakeCheck: Eine Antwort besteht, wenn sie "RICHTIG" enthält. Sie zählt
// die Aufrufe und hält fest, ob die Fälle je bei einem Agenten ankamen.
type fakeCheck struct {
	mu    sync.Mutex
	calls int
}

func (f *fakeCheck) check(_ context.Context, answer string, c *Checks) *CheckResult {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if strings.Contains(answer, "RICHTIG") {
		return &CheckResult{Status: CheckPassed, Cases: len(c.Cases), Correct: len(c.Cases)}
	}
	return &CheckResult{Status: CheckFailed, Cases: len(c.Cases)}
}

// noCasesToAgents: Die Prüffälle dürfen in keinem Teilauftrag stehen.
func noCasesToAgents(t *testing.T, fn func(Task) (string, error)) func(Task) (string, error) {
	return func(tk Task) (string, error) {
		for _, m := range tk.Messages {
			if strings.Contains(m.Content, `"expect"`) || strings.Contains(m.Content, "checks") {
				t.Errorf("prüffälle im teilauftrag an %s: %q", tk.Role, m.Content)
			}
		}
		return fn(tk)
	}
}

func TestChecksDraftVerify(t *testing.T) {
	ex := &fakeExec{fn: map[string]func(Task) (string, error){
		"coder": noCasesToAgents(t, func(Task) (string, error) { return "```python\ndef f(x): return x\n```", nil }),
		"llama": noCasesToAgents(t, func(Task) (string, error) { return `{"verdict":"ok","issues":[],"confidence":0.9}`, nil }),
	}}
	fc := &fakeCheck{}
	o := &Orchestrator{Dir: agents[:2], Exec: ex, Check: fc.check}
	// Der Prompt klingt allgemein: mit Prüffällen gilt trotzdem code.python.
	ans, err := o.Run(context.Background(), Request{
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Erkläre mir f"}},
		Pattern:  PatternDraftVerify, Privacy: protocol.PrivacyTrusted, Checks: testChecks,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Skill != SkillCode {
		t.Fatalf("fähigkeit %q", ans.Skill)
	}
	var drafts int
	for _, s := range ans.Steps {
		switch s.Role {
		case protocol.RoleSpecialist:
			drafts++
			if s.Check == nil || s.Check.Status != CheckFailed || s.Check.Cases != 1 {
				t.Fatalf("entwurf ohne prüfung: %+v", s)
			}
		case protocol.RoleVerifier:
			if s.Check != nil {
				t.Fatalf("prüfer geprüft: %+v", s)
			}
		}
	}
	if drafts != 1 || ans.Check == nil || ans.Check.Status != CheckFailed || fc.calls != 2 {
		t.Fatalf("entwürfe %d, antwort %+v, prüfungen %d", drafts, ans.Check, fc.calls)
	}
	if len(ans.Limitations) != 1 || !strings.Contains(ans.Limitations[0], "0 von 1") || strings.Contains(ans.Limitations[0], "entwurf") {
		t.Fatalf("einschränkungen %v", ans.Limitations)
	}
}

// TestChecksParallel: Bestand ein Entwurf, die Endantwort aber nicht, steht
// das in der Antwort.
func TestChecksParallel(t *testing.T) {
	ex := &fakeExec{fn: map[string]func(Task) (string, error){
		"coder": func(Task) (string, error) { return "def f(x): return x + 1  # RICHTIG", nil },
		"llama": func(Task) (string, error) { return "def f(x): return x", nil },
		"local": func(Task) (string, error) { return "def f(x): return x * 3", nil },
	}}
	o := &Orchestrator{Dir: agents, Exec: ex, Parallel: 2, Check: (&fakeCheck{}).check}
	ans, err := o.Run(context.Background(), Request{
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Schreibe f"}},
		Pattern:  PatternParallel, Privacy: protocol.PrivacyTrusted, Checks: testChecks,
	})
	if err != nil {
		t.Fatal(err)
	}
	checked, passed := 0, 0
	for _, s := range ans.Steps {
		if s.Check != nil {
			checked++
			if s.Check.Status == CheckPassed {
				passed++
			}
		}
	}
	if checked != 3 || passed != 1 || ans.Check.Status != CheckFailed {
		t.Fatalf("geprüft %d, bestanden %d, antwort %+v: %+v", checked, passed, ans.Check, ans.Steps)
	}
	if len(ans.Limitations) != 1 || !strings.Contains(ans.Limitations[0], "ein entwurf bestand alle") {
		t.Fatalf("einschränkungen %v", ans.Limitations)
	}
}

// TestChecksUnavailable: Ohne Sandbox wird nichts geprüft, die Antwort sagt es.
func TestChecksUnavailable(t *testing.T) {
	ex := &fakeExec{fn: map[string]func(Task) (string, error){"coder": func(Task) (string, error) { return "def f(x): return x", nil }}}
	o := &Orchestrator{Dir: agents[:1], Exec: ex}
	ans, err := o.Run(context.Background(), Request{
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Schreibe f"}},
		Pattern:  PatternSingle, Privacy: protocol.PrivacyTrusted, Checks: testChecks,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Check == nil || ans.Check.Status != CheckUnavailable || ans.Content != "def f(x): return x" ||
		len(ans.Limitations) != 1 || !strings.Contains(ans.Limitations[0], "keine sandbox") {
		t.Fatalf("antwort %+v, einschränkungen %v", ans.Check, ans.Limitations)
	}
	if _, ok := ans.Steps[0].Check.Signal(); ok {
		t.Fatalf("schritt mit signal: %+v", ans.Steps[0].Check)
	}
}

// TestChecksDecompose: Teilaufgaben werden nicht geprüft, nur die Endantwort.
func TestChecksDecompose(t *testing.T) {
	fc := &fakeCheck{}
	o := &Orchestrator{Dir: agents, Exec: graphExec(testPlan, nil), Default: PatternSingle, Check: fc.check}
	ans, err := o.Run(context.Background(), Request{
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Schreib f in Python, lass sie prüfen und erklär Rekursion."}},
		Pattern:  PatternDecompose, Privacy: protocol.PrivacyTrusted, Checks: testChecks,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ans.Steps {
		if s.Check != nil {
			t.Fatalf("schritt geprüft: %+v", s)
		}
	}
	if fc.calls != 1 || ans.Check == nil {
		t.Fatalf("prüfungen %d, antwort %+v", fc.calls, ans.Check)
	}
}

func TestChecksValidate(t *testing.T) {
	if err := testChecks.Validate(); err != nil {
		t.Fatal(err)
	}
	big := &Checks{Entry: "f", Cases: []sandbox.Case{{Args: []json.RawMessage{json.RawMessage(`"` + strings.Repeat("x", MaxCheckBytes) + `"`)},
		Expect: json.RawMessage("1")}}}
	for _, c := range []*Checks{{Entry: "", Cases: testChecks.Cases}, {Entry: "f()", Cases: testChecks.Cases}, {Entry: "f"}, big} {
		if c.Validate() == nil {
			t.Errorf("angenommen: entry %q, %d fälle", c.Entry, len(c.Cases))
		}
	}
}
