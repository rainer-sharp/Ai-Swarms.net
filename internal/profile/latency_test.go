// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// latencySim: künstliche Tempostufen mit bekannter mittlerer Antwortzeit
// (log-normal gestreut) und Erfolgsquote. Jeder Auftrag läuft auf der Stufe,
// die der Regler gerade vorgibt, und bekommt eine objektive Rückmeldung.
type latencySim struct {
	median, quality map[int]float64
	sigma           float64
}

// run gibt die Stufe je Auftrag, die Zeiten und die Zahl der Wechsel zurück.
func (s latencySim) run(t *testing.T, p *Profile, n int, seed uint64) (levels []int, secs []float64, changes int) {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, seed+1))
	last := 0
	for i := range n {
		lvl := p.Speed("general")
		if lvl != last {
			changes++
			last = lvl
		}
		sec := s.median[lvl] * math.Exp(s.sigma*rng.NormFloat64())
		id := fmt.Sprintf("l%d-%d", seed, i)
		p.Record(TaskInfo{ID: id, Skill: "general", Pattern: "single", Seconds: sec, Latency: true, Speed: lvl,
			Steps: []Step{{Role: RoleSpecialist, Agent: "a", Family: "x", OK: true}}})
		if err := p.Feedback(Feedback{TaskID: id, Good: rng.Float64() < s.quality[lvl], Objective: true}); err != nil {
			t.Fatal(err)
		}
		levels, secs = append(levels, lvl), append(secs, sec)
	}
	return levels, secs, changes
}

var simMedians = map[int]float64{0: 30, 1: 20, 2: 13, 3: 9, 4: 6, 5: 3}

// TestLatencySettles: Sollwert 20 s; erst Stufe 2 schafft einen p90 darunter
// (Median 13 s, p90 etwa 18 s). Der Regler pendelt sich dort ein, wechselt
// eingeschwungen höchstens einmal je 50 Aufträge, und der p90 der Aufträge
// liegt höchstens 20 % über dem Sollwert.
func TestLatencySettles(t *testing.T) {
	sim := latencySim{median: simMedians, sigma: 0.25,
		quality: map[int]float64{0: 0.95, 1: 0.95, 2: 0.95, 3: 0.95, 4: 0.95, 5: 0.95}}
	for seed := uint64(1); seed <= 5; seed++ {
		p := Open("")
		p.SetSelection(Selection{LatencyTargets: map[string]float64{"general": 20}})
		levels, secs, _ := sim.run(t, p, 2000, seed)
		settled, after := levels[300:], secs[300:]
		at2 := 0
		changes := 0
		for i, l := range settled {
			if l == 2 {
				at2++
			}
			if i > 0 && l != settled[i-1] {
				changes++
			}
		}
		if share := float64(at2) / float64(len(settled)); share < 0.85 {
			t.Errorf("seed %d: nur %.2f der aufträge auf stufe 2; regler %+v", seed, share, p.Controls()["general"].Latency)
		}
		if per50 := float64(changes) / float64(len(settled)) * 50; per50 > 1 {
			t.Errorf("seed %d: %.2f wechsel je 50 aufträge", seed, per50)
		}
		if q := p90(after); q > 1.2*20 {
			t.Errorf("seed %d: p90 %.1f s", seed, q)
		}
	}
}

// TestLatencyQualityFirst: Auf Stufe 2 verfehlt die Qualität den Sollwert.
// Der Regler verlässt sie und bleibt darunter, obwohl die Antwortzeit dann
// über dem Sollwert liegt; er betritt sie nur selten zur Probe wieder.
func TestLatencyQualityFirst(t *testing.T) {
	sim := latencySim{median: simMedians, sigma: 0.25,
		quality: map[int]float64{0: 0.95, 1: 0.95, 2: 0.6, 3: 0.95, 4: 0.95, 5: 0.95}}
	p := Open("")
	p.SetSelection(Selection{Targets: map[string]float64{"general": 0.85}, LatencyTargets: map[string]float64{"general": 20}})
	levels, _, _ := sim.run(t, p, 3000, 7)
	high := 0
	for _, l := range levels[500:] {
		if l >= 2 {
			high++
		}
	}
	if share := float64(high) / float64(len(levels)-500); share > 0.05 {
		t.Fatalf("%.2f der aufträge auf stufe 2 oder höher; regler %+v", share, p.Controls()["general"].Latency)
	}
	if l := p.Speed("general"); l != 1 {
		t.Fatalf("stufe %d, erwartet 1", l)
	}
}

// TestLatencyOff: Ohne Sollwert bleibt Stufe 0, und Aufträge, die nicht
// zählen, ändern nichts.
func TestLatencyOff(t *testing.T) {
	sim := latencySim{median: map[int]float64{0: 100}, sigma: 0.1, quality: map[int]float64{0: 0.9}}
	p := Open("")
	sim.run(t, p, 100, 3)
	if l := p.Speed("general"); l != 0 {
		t.Fatalf("stufe %d ohne sollwert", l)
	}
	p.SetSelection(Selection{LatencyTargets: map[string]float64{"general": 20}})
	for i := range 50 {
		p.Record(TaskInfo{ID: fmt.Sprint("w", i), Skill: "general", Pattern: "single", Seconds: 300, Latency: false,
			Steps: []Step{{Role: RoleSpecialist, Agent: "a", Family: "x", OK: true}}})
	}
	if c := p.Controls()["general"].Latency; c.Level != 0 || len(c.Window) != 0 {
		t.Fatalf("nicht gezählte aufträge wirken: %+v", c)
	}
}

// TestChooseSpeedAndDeadline: Die Tempostufe begrenzt den Aufwand, außer der
// Qualitätsregler verlangt mehr; die Fristregel lässt zu langsame Muster weg.
func TestChooseSpeedAndDeadline(t *testing.T) {
	feasible := []string{"single", "cascade", "draft_verify_synthesize", "parallel_verify"}
	p := Open("")
	p.SetSelection(Selection{LatencyTargets: map[string]float64{"general": 20}})
	p.controls("general").Latency.Level = 4
	rng := rand.New(rand.NewPCG(5, 6))
	sel := Selection{Exploration: 0.5}
	for range 200 {
		if x := p.ChooseWithin("general", feasible, "draft_verify_synthesize", sel, 0, rng); effort[x] > 1 {
			t.Fatalf("stufe 4 wählte %s", x)
		}
	}
	// Qualität geht vor: Mindestaufwand 2 schlägt Höchstaufwand 1.
	p.controls("general").Quality.Level = 2
	for range 200 {
		if x := p.ChooseWithin("general", feasible, "single", sel, 0, rng); effort[x] < 2 {
			t.Fatalf("mindestaufwand 2, gewählt %s", x)
		}
	}
	// Fristregel: draft_verify_synthesize braucht 100 s, parallel_verify 30 s.
	p.controls("general").Quality.Level, p.controls("general").Latency.Level = 0, 0
	for range 20 {
		p.recipe("general", "draft_verify_synthesize").Seconds = append(p.recipe("general", "draft_verify_synthesize").Seconds, 100)
		p.recipe("general", "parallel_verify").Seconds = append(p.recipe("general", "parallel_verify").Seconds, 30)
	}
	got := map[string]int{}
	for range 300 {
		got[p.ChooseWithin("general", feasible, "draft_verify_synthesize", sel, 50*time.Second, rng)]++
	}
	if got["draft_verify_synthesize"] != 0 || got["parallel_verify"] == 0 {
		t.Fatalf("frist 50 s: %v", got)
	}
	// Bleibt nichts, gilt die Fristregel nicht.
	if x := p.ChooseWithin("general", []string{"draft_verify_synthesize"}, "", sel, time.Second, rng); x != "draft_verify_synthesize" {
		t.Fatalf("einziges muster verworfen: %q", x)
	}
	if !slices.Contains(feasible, p.ChooseWithin("general", feasible, "", sel, 0, rng)) {
		t.Fatal("ohne frist")
	}
}
