// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/backend"
)

// Geladene Modelle der eigenen Server (spec/cooperation.md § 4.5).

const (
	loadedCache   = 10 * time.Second // so oft wird ein Server höchstens gefragt
	loadedTimeout = time.Second
	loadedMaxAge  = time.Minute // ältere Angaben gelten als unbekannt
)

// loadedProbe fragt einen Server, welche seiner Modelle geladen sind.
type loadedProbe struct {
	client    *backend.Client
	models    []string
	preloaded bool // preloaded: true in der Konfiguration, ohne Abfrage

	mu    sync.Mutex  // eine Abfrage zur Zeit
	stale atomic.Bool // seit der letzten Abfrage lief ein Auftrag
	last  atomic.Pointer[loadedState]
}

type loadedState struct {
	at     time.Time
	models map[string]bool // unbekannte fehlen
}

func (p *loadedProbe) refresh() {
	if p.preloaded {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.last.Load(); s != nil && time.Since(s.at) < loadedCache && !p.stale.Load() {
		return
	}
	p.stale.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), loadedTimeout)
	defer cancel()
	at := time.Now()
	p.last.Store(&loadedState{at: at, models: p.client.Loaded(ctx, p.models)})
}

// get liefert die letzte Angabe (nil: unbekannt) und ihren Zeitpunkt.
func (p *loadedProbe) get(model string) (*bool, time.Time) {
	if p.preloaded {
		return new(true), time.Now()
	}
	s := p.last.Load()
	if s == nil {
		return nil, time.Time{}
	}
	if v, ok := s.models[model]; ok && time.Since(s.at) < loadedMaxAge {
		return &v, s.at
	}
	return nil, s.at
}

// refreshLoaded fragt alle Server gleichzeitig, höchstens loadedTimeout lang.
// Bricht der Aufrufer ab, kehrt es sofort zurück; die Abfragen laufen zu
// Ende, denn ihr Ergebnis gilt auch für andere.
func (l *Local) refreshLoaded(ctx context.Context) {
	var wg sync.WaitGroup
	for _, p := range l.probes {
		wg.Go(p.refresh)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Loaded meldet je Agent, ob sein Modell geladen ist; unbekannte fehlen.
func (l *Local) Loaded(ctx context.Context) map[string]bool {
	l.refreshLoaded(ctx)
	out := map[string]bool{}
	for id, a := range l.agents {
		if v, _ := a.probe.get(a.model); v != nil {
			out[id] = *v
		}
	}
	return out
}
