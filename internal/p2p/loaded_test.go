// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"context"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Nur vertraute Peers erfahren, welche Modelle geladen sind
// (spec/cooperation.md § 4.5).
func TestLoadedOnlyForTrusted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	friend, stranger := newTestNode(t, ctx, nil), newTestNode(t, ctx, nil)
	prov, _ := newProvider(t, ctx, nil, friend)
	connect(t, ctx, friend, prov)
	connect(t, ctx, stranger, prov)
	for _, c := range []struct {
		name string
		n    *Node
		want bool
	}{{"vertraut", friend, true}, {"fremd", stranger, false}} {
		waitFor(t, func() bool { return len(c.n.RemoteAgents()) == 1 })
		a := c.n.RemoteAgents()[0]
		if (a.Loaded != nil && *a.Loaded) != c.want || (a.Loaded != nil) != c.want || a.LoadedAt.IsZero() {
			t.Errorf("%s: loaded %v, stand %v", c.name, a.Loaded, a.LoadedAt)
		}
	}
}

// boastful gibt überhöhte Stärken an.
type boastful struct{ *testProvider }

func (p boastful) Offer() []protocol.AgentInfo {
	a := p.testProvider.Offer()
	a[0].Strength, a[0].Strengths = 1000, map[string]int{"code": 7, "code.csharp": 500}
	return a
}

// TestStrengthsFromPeer: Die Stärke je Fähigkeit kommt beim Koordinator an,
// begrenzt auf den erlaubten Bereich.
func TestStrengthsFromPeer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	me := newTestNode(t, ctx, nil)
	prov, _ := newProvider(t, ctx, func(o *Options) { o.Provider = boastful{o.Provider.(*testProvider)} }, me)
	connect(t, ctx, me, prov)
	waitFor(t, func() bool { return len(me.RemoteAgents()) == 1 })
	a := me.RemoteAgents()[0]
	for skill, want := range map[string]int{"general": 10, "code.go": 7, "code.csharp": 10} {
		if got := a.StrengthIn(skill); got != want {
			t.Errorf("%s: %d, erwartet %d", skill, got, want)
		}
	}
}
