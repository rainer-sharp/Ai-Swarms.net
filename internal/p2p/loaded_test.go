// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"context"
	"testing"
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
