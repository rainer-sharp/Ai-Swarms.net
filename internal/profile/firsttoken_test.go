// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestFirstTokenP90(t *testing.T) {
	var f FirstTokens
	for i := range firstTokenMinSamples - 1 {
		f.Add("a", time.Duration(i+1)*time.Second)
	}
	if _, ok := f.P90("a"); ok {
		t.Fatal("p90 bei zu wenigen messungen")
	}
	for range firstTokenSamples {
		f.Add("a", 1500*time.Millisecond)
	}
	if d, ok := f.P90("a"); !ok || d != 1500*time.Millisecond {
		t.Fatalf("p90 %v %v: nur die letzten %d messungen zählen", d, ok, firstTokenSamples)
	}
}

// Messwerte überdauern einen Neustart, zusammen mit dem übrigen Profil.
func TestFirstTokenSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	p := Open(path)
	for range firstTokenMinSamples {
		p.FirstTokens.Add("peer/m", 7*time.Second)
	}
	draftTask(p, "peer/m", "", "") // jeder Auftrag speichert
	p = Open(path)
	if d, ok := p.FirstTokens.P90("peer/m"); !ok || d != 7*time.Second {
		t.Fatalf("nach neustart %v %v", d, ok)
	}
	if v := p.FirstTokens.View()["peer/m"]; v.Samples != firstTokenMinSamples || v.P90 != 7 {
		t.Fatalf("anzeige %+v", v)
	}
	if n := len(p.Recipes()); n != 0 {
		t.Fatalf("%d muster aus dem nichts", n)
	}
}

func TestFirstTokenLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	now := time.Now()
	entry := func(age time.Duration, s string) string {
		return fmt.Sprintf(`{"seconds":[%s],"at":%q}`, s, now.Add(-age).UTC().Format(time.RFC3339))
	}
	data := fmt.Sprintf(`{"version":1,"agents":{},"first_token":{"neu":%s,"alt":%s,"unsinn":%s,"leer":null}}`,
		entry(time.Hour, "1,1,1,1,1,-5"), entry(firstTokenMaxAge+time.Hour, "1,1,1,1,1"), entry(0, "-1"))
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	v := Open(path).FirstTokens.View()
	if len(v) != 1 || v["neu"].Samples != 5 {
		t.Fatalf("geladen: %+v", v)
	}
	// Profil einer älteren Version, noch ohne Messwerte
	if err := os.WriteFile(path, []byte(`{"version":1,"agents":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := Open(path)
	p.FirstTokens.Add("a", time.Second)
	if v := p.FirstTokens.View(); len(v) != 1 {
		t.Fatalf("ältere datei: %+v", v)
	}
}

// Ist die Obergrenze erreicht, weicht nur der älteste Agent.
func TestFirstTokenBounded(t *testing.T) {
	var f FirstTokens
	start := time.Now()
	for i := range firstTokenAgents + 1 {
		f.add(fmt.Sprint(i), time.Second, start.Add(time.Duration(i)*time.Second))
	}
	if v := f.View(); len(v) != firstTokenAgents || v["0"].Samples != 0 || v["1"].Samples != 1 {
		t.Fatalf("%d agenten, ältester %+v", len(v), v["0"])
	}
}

// Messen und Speichern laufen gleichzeitig (go test -race).
func TestFirstTokenConcurrent(t *testing.T) {
	p := Open(filepath.Join(t.TempDir(), "profile.json"))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 50 {
				p.FirstTokens.Add("a", time.Second)
				p.FirstTokens.P90("a")
			}
		})
	}
	for range 20 {
		draftTask(p, "a", "", "")
	}
	wg.Wait()
}
