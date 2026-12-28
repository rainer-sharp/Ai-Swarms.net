// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/rem"
)

// TestPreloadedSkipsRAMReserve: Für dauerhaft geladene Modelle gilt die
// RAM-Reserve nicht, für Modelle, die erst geladen werden, schon.
func TestPreloadedSkipsRAMReserve(t *testing.T) {
	res := config.Default().Resources
	res.Schedule.Windows = nil
	res.Energy.Mode = "off"
	res.Hardware.RAMReserveGiB = 16
	m, err := rem.New(res, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.ObserveHW(rem.HWSample{At: time.Now(), GPUUtil: -1, GPUTempC: -1, GPUPowerW: -1, RAMAvailGiB: 8})
	l := NewLocal([]config.Backend{
		{Name: "vllm", URL: "http://127.0.0.1:1/v1", Preloaded: true, Models: []config.Model{{Name: "m", Offer: true}}},
		{Name: "ollama", URL: "http://127.0.0.1:1/v1", Models: []config.Model{{Name: "m", Offer: true}}},
	}, m)
	s, err := l.Admit(rem.AdmitRequest{}, "vllm/m")
	if err != nil {
		t.Fatalf("geladenes modell abgelehnt: %v", err)
	}
	s.Release()
	if _, err := l.Admit(rem.AdmitRequest{}, "ollama/m"); err == nil || !strings.Contains(err.Error(), "ram-reserve") {
		t.Fatalf("ram-reserve beim nachladenden backend nicht geprüft: %v", err)
	}
}

// TestRejectDetailOnlyForTrusted: Lehnt der Ressourcenmanager ab, erfährt
// ein vertrauter Auftraggeber den Grund, ein fremder nicht.
func TestRejectDetailOnlyForTrusted(t *testing.T) {
	for _, trusted := range []bool{true, false} {
		t.Run(fmt.Sprintf("vertraut=%v", trusted), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			idA, _ := identity.New()
			idB, _ := identity.New()
			var trustA, trustB []*identity.Identity
			privacy := protocol.PrivacyPublic
			if trusted {
				trustA, trustB, privacy = []*identity.Identity{idB}, []*identity.Identity{idA}, protocol.PrivacyTrusted
			}
			a := newTestNode(t, ctx, idA, "eigen", "mistral", []string{"general"}, 32000, false, trustA...)
			b := newTestNodeWith(t, ctx, idB, "fremd", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
				c.Resources.AcceptPublicTasks = true
			}, trustB...)
			if err := b.REM.Pause(); err != nil {
				t.Fatal(err)
			}
			if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
				t.Fatal(err)
			}
			waitFor(t, func() bool { return len(a.Agents()) == 2 })
			ans, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
				Pattern: orchestrator.PatternSingle, Privacy: privacy, Agents: []string{"fake/fremd"},
				Limits: protocol.Limits{Deadline: time.Now().Add(3 * time.Second)}})
			text := fmt.Sprint(err)
			if ans != nil {
				text += fmt.Sprintf(" %+v", ans.Steps)
			}
			if !strings.Contains(text, "keine kapazität") {
				t.Fatalf("keine ablehnung durch den ressourcenmanager: %s", text)
			}
			if got := strings.Contains(text, "manuell pausiert"); got != trusted {
				t.Fatalf("grund sichtbar: %v, erwartet %v: %s", got, trusted, text)
			}
		})
	}
}
