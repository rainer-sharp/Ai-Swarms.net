// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
)

func TestTaskDeadline(t *testing.T) {
	tasks := config.Tasks{Pattern: "draft_verify_synthesize", DeadlineS: 300, DecomposeDeadlineS: 900}
	cases := []struct {
		name    string
		tasks   config.Tasks
		pattern orchestrator.Pattern
		want    time.Duration
	}{
		{"standardmuster", tasks, "", 300 * time.Second},
		{"anderes muster", tasks, orchestrator.PatternSingle, 300 * time.Second},
		{"decompose angefordert", tasks, orchestrator.PatternDecompose, 900 * time.Second},
		{"decompose als standard", config.Tasks{Pattern: "decompose", DeadlineS: 300, DecomposeDeadlineS: 900}, "", 900 * time.Second},
		{"decompose ohne eigene frist", config.Tasks{DeadlineS: 300}, orchestrator.PatternDecompose, 300 * time.Second},
		{"ohne frist", config.Tasks{}, orchestrator.PatternSingle, 0},
	}
	for _, c := range cases {
		if got := taskDeadline(c.tasks, c.pattern); got != c.want {
			t.Errorf("%s: frist %v, erwartet %v", c.name, got, c.want)
		}
	}
}

func TestLocalBackendTimeout(t *testing.T) {
	l := NewLocal([]config.Backend{
		{Name: "langsam", URL: "http://127.0.0.1:1/v1", TimeoutS: 1800, Models: []config.Model{{Name: "m"}}},
		{Name: "standard", URL: "http://127.0.0.1:1/v1", Models: []config.Model{{Name: "m"}}},
	}, nil)
	if got := l.agents["langsam/m"].client.HTTP.Timeout; got != 30*time.Minute {
		t.Fatalf("timeout_s 1800: zeitgrenze %v", got)
	}
	if got := l.agents["standard/m"].client.HTTP.Timeout; got != 10*time.Minute {
		t.Fatalf("ohne timeout_s: zeitgrenze %v", got)
	}
}
