// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"math"
	"slices"
	"sync"
	"time"
)

const (
	// firstTokenSamples: so viele Messungen je Agent zählen; ab
	// firstTokenMinSamples gibt es einen p90.
	firstTokenSamples    = 20
	firstTokenMinSamples = 5
	// firstTokenAgents: Obergrenze der Agenten mit Messwerten (offenes Netz).
	firstTokenAgents = 2000
	// firstTokenMaxAge: Ältere Messwerte verfallen beim Start; Modell, Server
	// oder Rechner des Agenten können seitdem andere sein.
	firstTokenMaxAge = 30 * 24 * time.Hour
)

// FirstTokens: Zeit bis zum ersten Token je Agent, für das Zeitlimit der
// Ersatzanfrage (spec/cooperation.md § 4.4). Der Nullwert ist benutzbar und
// hält die Messwerte nur im Speicher; die eines Profils stehen in dessen
// Datei. Sicher für gleichzeitige Nutzung.
type FirstTokens struct {
	mu sync.Mutex
	m  map[string]*firstToken
}

type firstToken struct {
	Seconds []float64 `json:"seconds"` // älteste zuerst
	At      time.Time `json:"at"`      // letzte Messung
}

// Add merkt sich eine Messung.
func (f *FirstTokens) Add(agent string, d time.Duration) { f.add(agent, d, time.Now()) }

func (f *FirstTokens) add(agent string, d time.Duration, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e := f.m[agent]
	if e == nil {
		if f.m == nil {
			f.m = map[string]*firstToken{}
		}
		if len(f.m) >= firstTokenAgents {
			f.evict()
		}
		e = &firstToken{}
		f.m[agent] = e
	}
	// auf Millisekunden, damit die Datei lesbar bleibt
	e.Seconds = append(e.Seconds, math.Round(d.Seconds()*1000)/1000)
	if n := len(e.Seconds) - firstTokenSamples; n > 0 {
		e.Seconds = slices.Delete(e.Seconds, 0, n)
	}
	e.At = now.UTC().Truncate(time.Second)
}

// evict entfernt den Agenten, der am längsten nicht gemessen wurde.
func (f *FirstTokens) evict() {
	var oldest string
	var at time.Time
	for k, e := range f.m {
		if oldest == "" || e.At.Before(at) {
			oldest, at = k, e.At
		}
	}
	delete(f.m, oldest)
}

// P90 der letzten Messungen; ok=false bei zu wenigen.
func (f *FirstTokens) P90(agent string) (d time.Duration, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e := f.m[agent]
	if e == nil || len(e.Seconds) < firstTokenMinSamples {
		return 0, false
	}
	return time.Duration(p90(e.Seconds) * float64(time.Second)), true
}

// load übernimmt gespeicherte Messwerte, ohne verfallene und unsinnige.
func (f *FirstTokens) load(m map[string]*firstToken, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m = map[string]*firstToken{}
	for k, e := range m {
		if e == nil || now.Sub(e.At) > firstTokenMaxAge {
			continue
		}
		e.Seconds = slices.DeleteFunc(e.Seconds, func(s float64) bool { return s < 0 })
		if n := len(e.Seconds) - firstTokenSamples; n > 0 {
			e.Seconds = slices.Delete(e.Seconds, 0, n)
		}
		if len(e.Seconds) == 0 {
			continue
		}
		if len(f.m) >= firstTokenAgents {
			f.evict()
		}
		f.m[k] = e
	}
}

// saved: Kopie für die Datei.
func (f *FirstTokens) saved() map[string]*firstToken {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]*firstToken, len(f.m))
	for k, e := range f.m {
		out[k] = &firstToken{Seconds: slices.Clone(e.Seconds), At: e.At}
	}
	return out
}

// FirstTokenView ist eine Zeile der Anzeige.
type FirstTokenView struct {
	Samples int       `json:"samples"`
	P90     float64   `json:"p90,omitempty"` // Sekunden; fehlt bei zu wenigen Messungen
	At      time.Time `json:"at"`
}

// View liefert die Messwerte je Agent (GET /api/profile).
func (f *FirstTokens) View() map[string]FirstTokenView {
	out := map[string]FirstTokenView{}
	for k, e := range f.saved() {
		v := FirstTokenView{Samples: len(e.Seconds), At: e.At}
		if v.Samples >= firstTokenMinSamples {
			v.P90 = p90(e.Seconds)
		}
		out[k] = v
	}
	return out
}
