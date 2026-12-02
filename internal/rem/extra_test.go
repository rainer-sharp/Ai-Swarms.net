// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// hw: Messung mit Leistung und Grafikspeicher, sonst unbekannt.
func hw(at time.Time, powerW, vramGiB float64) HWSample {
	return HWSample{At: at, GPUUtil: -1, GPUTempC: -1, GPUPowerW: powerW, VRAMUsedGiB: vramGiB, RAMAvailGiB: -1}
}

func extraManager(t *testing.T, powerW, vramGiB float64) (*Manager, *time.Time) {
	t.Helper()
	m := newTestManager(t, func(c *config.Resources) {
		c.Hardware.MaxParallelJobs = 2
		c.Hardware.ExtraPowerMaxW = powerW
		c.Hardware.VRAMBudgetGiB = vramGiB
	})
	now := time.Now()
	m.now = func() time.Time { return now }
	return m, &now
}

// TestExtraPowerLimit: Gezählt wird nur, was über dem Grundwert ohne
// Fremdauftrag liegt, gemittelt; eine kurze Spitze bricht nicht ab. Liegt
// der Mittelwert über der Grenze, werden Fremdaufträge abgebrochen, und
// solange die Schätzung gilt, wird keiner angenommen, der sie wieder
// überschreiten würde.
func TestExtraPowerLimit(t *testing.T) {
	m, now := extraManager(t, 100, 0)
	t0 := *now
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	// Grundwert 150 W (eigene Last zählt nicht als Zusatz)
	for i := range 3 {
		m.ObserveHW(hw(at(5*i), 150, -1))
	}
	s, err := m.Admit(AdmitRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// kurze Spitze: 400 W bei einer Messung, Mittel noch zu wenig Messungen
	m.ObserveHW(hw(at(15), 400, -1))
	m.ObserveHW(hw(at(20), 200, -1))
	if s.Context().Err() != nil {
		t.Fatal("kurze spitze bricht ab")
	}
	// Mittel 230 W → 80 W zusätzlich: bleibt
	m.ObserveHW(hw(at(25), 90, -1))
	if s.Context().Err() != nil {
		t.Fatalf("unter der grenze abgebrochen: %v", context.Cause(s.Context()))
	}
	if st := m.Status(); st.ExtraPowerW == nil || *st.ExtraPowerW < 79 || *st.ExtraPowerW > 81 {
		t.Fatalf("status zusatzleistung %v", st.ExtraPowerW)
	}
	// dauerhaft 300 W → Mittel über 250 W: Abbruch
	for i := range 4 {
		m.ObserveHW(hw(at(30+5*i), 300, -1))
	}
	if c := context.Cause(s.Context()); c == nil || !strings.Contains(c.Error(), "zusätzliche gpu-leistung") {
		t.Fatalf("nicht abgebrochen: %v", c)
	}
	s.Release()
	// Schätzung gilt: kein neuer Fremdauftrag, auch wenn die Leistung fällt
	for i := range 30 {
		m.ObserveHW(hw(at(60+5*i), 150, -1))
	}
	if _, err := m.Admit(AdmitRequest{}); err == nil || !strings.Contains(err.Error(), "braucht etwa") {
		t.Fatalf("annahme trotz schätzung: %v", err)
	}
	// nach estimateTTL wieder
	*now = t0.Add(estimateTTL + time.Minute)
	if s, err := m.Admit(AdmitRequest{}); err != nil {
		t.Fatalf("nach ablauf der schätzung: %v", err)
	} else {
		s.Release()
	}
}

// TestExtraPowerEstimateAllowsSmallJobs: Brauchte ein Auftrag 60 W bei einer
// Grenze von 100 W, ist einer erlaubt, zwei zugleich nicht.
func TestExtraPowerEstimateAllowsSmallJobs(t *testing.T) {
	m, now := extraManager(t, 100, 0)
	t0 := *now
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	m.ObserveHW(hw(at(0), 100, -1))
	a, _ := m.Admit(AdmitRequest{})
	b, err := m.Admit(AdmitRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		m.ObserveHW(hw(at(5+5*i), 220, -1)) // zwei Aufträge: 120 W zusätzlich
	}
	if a.Context().Err() == nil || b.Context().Err() == nil {
		t.Fatal("nicht abgebrochen")
	}
	a.Release()
	b.Release()
	for i := range 30 { // Fenster leeren
		m.ObserveHW(hw(at(30+5*i), 100, -1))
	}
	one, err := m.Admit(AdmitRequest{})
	if err != nil {
		t.Fatalf("ein auftrag (etwa 60 W) abgelehnt: %v", err)
	}
	if _, err := m.Admit(AdmitRequest{}); err == nil {
		t.Fatal("zweiter auftrag trotz schätzung angenommen")
	}
	one.Release()
}

// TestVRAMBudget: Grafikspeicher über dem Grundwert ohne Fremdauftrag zählt;
// über dem Budget wird abgebrochen.
func TestVRAMBudget(t *testing.T) {
	m, now := extraManager(t, 0, 8)
	t0 := *now
	m.ObserveHW(hw(t0, -1, 10)) // eigenes Modell geladen: 10 GiB Grundwert
	s, err := m.Admit(AdmitRequest{})
	if err != nil {
		t.Fatal(err)
	}
	m.ObserveHW(hw(t0.Add(5*time.Second), -1, 15))
	if s.Context().Err() != nil {
		t.Fatal("5 GiB zusätzlich abgebrochen")
	}
	if st := m.Status(); st.ExtraVRAMGiB == nil || *st.ExtraVRAMGiB != 5 {
		t.Fatalf("status %v", st.ExtraVRAMGiB)
	}
	m.ObserveHW(hw(t0.Add(10*time.Second), -1, 19))
	if c := context.Cause(s.Context()); c == nil || !strings.Contains(c.Error(), "grafikspeicher") {
		t.Fatalf("9 GiB zusätzlich nicht abgebrochen: %v", c)
	}
	s.Release()
	if _, err := m.Admit(AdmitRequest{}); err == nil || !strings.Contains(err.Error(), "grafikspeicher") {
		t.Fatalf("annahme trotz schätzung: %v", err)
	}
}

// TestExtraUnmeasurable: Ohne Messwerte greifen die Grenzen nicht; der
// Status nennt sie.
func TestExtraUnmeasurable(t *testing.T) {
	m, now := extraManager(t, 50, 4)
	for i := range 5 {
		m.ObserveHW(hw(now.Add(time.Duration(i)*5*time.Second), -1, -1))
	}
	s, err := m.Admit(AdmitRequest{})
	if err != nil {
		t.Fatalf("ohne messung abgelehnt: %v", err)
	}
	for i := range 5 {
		m.ObserveHW(hw(now.Add(time.Duration(30+5*i)*time.Second), -1, -1))
	}
	if s.Context().Err() != nil {
		t.Fatal("ohne messung abgebrochen")
	}
	if st := m.Status(); strings.Join(st.Unmeasurable, ",") != "extra_power_max_w,vram_budget_gib" || st.ExtraPowerW != nil {
		t.Fatalf("status %+v", st)
	}
}

// TestExtraOffByDefault: Standard 0 – keine Grenze, auch bei hoher Last.
func TestExtraOffByDefault(t *testing.T) {
	m := newTestManager(t, nil)
	if c := config.Default().Resources.Hardware; c.VRAMBudgetGiB != 0 || c.ExtraPowerMaxW != 0 {
		t.Fatalf("standard nicht 0: %+v", c)
	}
	now := time.Now()
	m.ObserveHW(hw(now, 50, 1))
	s, _ := m.Admit(AdmitRequest{})
	for i := range 5 {
		m.ObserveHW(hw(now.Add(time.Duration(5+5*i)*time.Second), 600, 80))
	}
	if s.Context().Err() != nil || len(m.Status().Unmeasurable) != 0 {
		t.Fatal("grenze greift ohne konfiguration")
	}
}

func TestParseNvidiaSMI(t *testing.T) {
	base := HWSample{GPUUtil: -1, GPUTempC: -1, GPUPowerW: -1, VRAMUsedGiB: -1}
	s := parseNvidiaSMI(base, "30, 55, 120.5, 2048\n80, 70, 200.0, 6144\n")
	if s.GPUUtil != 80 || s.GPUTempC != 70 || s.GPUPowerW != 320.5 || s.VRAMUsedGiB != 8 {
		t.Fatalf("%+v", s)
	}
	// gemeinsamer Speicher: memory.used [N/A] → unbekannt, Leistung bleibt
	s = parseNvidiaSMI(base, "12, 45, 30.1, [N/A]\n")
	if s.VRAMUsedGiB != -1 || s.GPUPowerW != 30.1 {
		t.Fatalf("%+v", s)
	}
	if s = parseNvidiaSMI(base, ""); s.GPUPowerW != -1 || s.VRAMUsedGiB != -1 {
		t.Fatalf("leer: %+v", s)
	}
}
