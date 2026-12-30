// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"sync"
	"time"
)

// loadTracker verteilt Teilaufträge auf gleich geeignete Agenten: wer gerade
// weniger zu tun hat und länger nicht dran war, kommt zuerst.
type loadTracker struct {
	mu     sync.Mutex
	seq    uint64
	agents map[string]*agentLoad
	peers  map[string]int // laufende Teilaufträge je Peer
}

type agentLoad struct {
	inflight int
	lastPick uint64    // 0 = noch nie gewählt
	full     bool      // eigene laufende Teilaufträge belegen alle gemeldeten Slots des Peers
	answered time.Time // letztes erstes Token
}

func (l *loadTracker) get(a Agent) agentLoad {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out agentLoad
	if s := l.agents[a.key()]; s != nil {
		out = *s
	}
	out.full = !a.Local && a.Slots > 0 && l.peers[a.PeerID] >= a.Slots
	return out
}

// answered merkt sich, dass a eben ein erstes Token geschickt hat.
func (l *loadTracker) answered(a Agent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.agents[a.key()]; s != nil { // begin hat ihn angelegt
		s.answered = time.Now()
	}
}

// peerInflight liefert die eigenen laufenden Teilaufträge bei einem Peer.
func (l *loadTracker) peerInflight(peer string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.peers[peer]
}

// begin markiert einen Teilauftrag als laufend; der Rückgabewert beendet ihn.
func (l *loadTracker) begin(a Agent) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.agents == nil {
		l.agents = map[string]*agentLoad{}
		l.peers = map[string]int{}
	}
	s := l.agents[a.key()]
	if s == nil {
		s = &agentLoad{}
		l.agents[a.key()] = s
	}
	l.seq++
	s.inflight++
	s.lastPick = l.seq
	l.peers[a.PeerID]++
	pruneOldest(l.agents,
		func(s *agentLoad) bool { return s.inflight > 0 },
		func(s *agentLoad) int64 { return int64(s.lastPick) })
	return func() {
		l.mu.Lock()
		s.inflight--
		if l.peers[a.PeerID]--; l.peers[a.PeerID] == 0 {
			delete(l.peers, a.PeerID)
		}
		l.mu.Unlock()
	}
}
