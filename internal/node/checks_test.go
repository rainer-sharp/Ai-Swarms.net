// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/jobs"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

// TestChecksRecordSignal: Prüffälle einer eigenen Anfrage laufen in der
// Sandbox; bestandener Code hebt die Bewertung in code.python, falscher
// senkt sie, jeweils mit vollem Gewicht.
func TestChecksRecordSignal(t *testing.T) {
	if err := sandbox.Available(); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id, _ := identity.New()
	n := newTestNode(t, ctx, id, "coder", "qwen", []string{"code.python"}, 32000, false)
	checks := &orchestrator.Checks{Entry: "f", Cases: []sandbox.Case{
		{Args: []json.RawMessage{json.RawMessage("1")}, Expect: json.RawMessage("2")},
		{Args: []json.RawMessage{json.RawMessage("41")}, Expect: json.RawMessage("42")},
	}}
	rating := func() profile.Rating {
		for _, v := range n.Profile.Snapshot() {
			if strings.HasSuffix(v.Agent, "fake/coder") {
				return v.Skills["code.python"]
			}
		}
		return profile.Rating{}
	}
	ask := func(code string) *orchestrator.Answer {
		ans, err := n.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "ECHO:```python\n" + code + "```"}},
			Pattern: orchestrator.PatternSingle, Checks: checks})
		if err != nil {
			t.Fatal(err)
		}
		return ans
	}

	ans := ask("def f(x):\n    return x + 1\n")
	if ans.Check == nil || ans.Check.Status != orchestrator.CheckPassed || ans.Steps[0].Check.Correct != 2 || ans.Skill != "code.python" {
		t.Fatalf("antwort %+v, schritt %+v", ans.Check, ans.Steps[0].Check)
	}
	won := rating()
	if won.Games != 1 || won.R <= 1500 {
		t.Fatalf("bestandene prüfung nicht verbucht: %+v", won)
	}

	ans = ask("import os\ndef f(x):\n    os._exit(0)\n")
	if ans.Check.Status != orchestrator.CheckFailed || ans.Check.Correct != 0 || len(ans.Limitations) != 1 {
		t.Fatalf("antwort %+v, einschränkungen %v", ans.Check, ans.Limitations)
	}
	if lost := rating(); lost.Games != 2 || lost.R >= won.R {
		t.Fatalf("gescheiterte prüfung nicht verbucht: vorher %+v, nachher %+v", won, lost)
	}
}

// TestChecksStayLocal: Prüffälle gehen nicht an einen fremden Koordinator.
func TestChecksStayLocal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id, _ := identity.New()
	other, _ := identity.New()
	n := newTestNode(t, ctx, id, "coder", "qwen", []string{"code.python"}, 32000, false, other)
	req := orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "f"}}, Privacy: protocol.PrivacyTrusted,
		Checks: &orchestrator.Checks{Entry: "f", Cases: []sandbox.Case{{Args: []json.RawMessage{json.RawMessage("1")}, Expect: json.RawMessage("1")}}}}
	if _, err := n.SubmitJob(req, "swarmainet", other.ID.String(), ""); !errors.Is(err, jobs.ErrInvalid) || !strings.Contains(err.Error(), "prüffälle") {
		t.Fatalf("fremder koordinator mit prüffällen: %v", err)
	}
}
