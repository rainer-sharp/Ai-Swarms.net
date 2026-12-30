// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"fmt"
	"testing"
	"time"
)

// Viele wechselnde Teilnehmer: Die Bücher bleiben begrenzt, laufende und
// zuletzt benutzte Einträge bleiben erhalten.
func TestTrackersStayBounded(t *testing.T) {
	const peers = 4 * maxTracked
	agent := func(i int) Agent { return Agent{PeerID: fmt.Sprintf("peer%d", i), ID: "a", Slots: 1} }

	t.Run("loadTracker", func(t *testing.T) {
		var l loadTracker
		busy := agent(0)
		done := l.begin(busy)
		for i := 1; i <= peers; i++ {
			l.begin(agent(i))()
			if len(l.agents) > maxTracked {
				t.Fatalf("%d agenten nach %d peers", len(l.agents), i)
			}
		}
		if len(l.peers) != 1 {
			t.Fatalf("%d peers mit laufenden teilaufträgen, erwartet 1", len(l.peers))
		}
		if s := l.get(busy); s.inflight != 1 || !s.full {
			t.Fatalf("laufender eintrag verloren: %+v", s)
		}
		if s := l.get(agent(peers)); s.lastPick == 0 {
			t.Fatal("zuletzt gewählter agent vergessen")
		}
		if s := l.get(agent(1)); s.lastPick != 0 {
			t.Fatal("ältester agent nicht gelöscht")
		}
		done()
		if s := l.get(busy); s.inflight != 0 || l.peerInflight(busy.PeerID) != 0 || len(l.peers) != 0 {
			t.Fatalf("nach dem ende: %+v, peers %v", s, l.peers)
		}
	})

	t.Run("partBook", func(t *testing.T) {
		var b partBook
		none := func(Agent) bool { return false }
		busy := agent(0)
		if _, ok := b.pick([]Agent{busy}, none); !ok {
			t.Fatal("kein platz")
		}
		for i := 1; i <= peers; i++ {
			a, ok := b.pick([]Agent{agent(i)}, none)
			if !ok {
				t.Fatal("kein platz")
			}
			b.release(a, 1, time.Second, true)
			if len(b.prov) > maxTracked {
				t.Fatalf("%d anbieter nach %d peers", len(b.prov), i)
			}
		}
		if p := b.prov[busy.key()]; p == nil || p.inflight != 1 {
			t.Fatalf("laufender eintrag verloren: %+v", p)
		}
		if p := b.prov[agent(peers).key()]; p == nil || p.perItem != 1 {
			t.Fatalf("tempo des letzten anbieters vergessen: %+v", p)
		}
	})

	t.Run("voiceMemory", func(t *testing.T) {
		o := &Orchestrator{}
		agents := []Agent{{ID: "tts", Local: true, Voices: []string{"v"}}}
		now := time.Now()
		for i := range peers {
			name := fmt.Sprintf("stimme%d", i)
			if _, _, _, err := o.pickSpeech(agents, "", name, name, now.Add(time.Duration(i)*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
		}
		if n := len(o.voices.m); n > maxTracked {
			t.Fatalf("%d stimmen", n)
		}
		if _, ok := o.voices.m[fmt.Sprintf("stimme%d", peers-1)]; !ok {
			t.Fatal("letzte stimme vergessen")
		}
	})
}
