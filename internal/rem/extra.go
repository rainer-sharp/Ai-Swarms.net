// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"fmt"
	"log/slog"
	"time"
)

// Zusatzlast durch Fremdaufträge (docs/concept.md, Ressourcen-Souveränität):
// vram_budget_gib und extra_power_max_w begrenzen nicht die Gesamtwerte des
// Rechners, sondern was Fremdaufträge zusätzlich belegen. Den Grundwert
// misst der Manager, solange kein Fremdauftrag läuft; während Fremdaufträgen
// zählt der Zuwachs – bei der Leistung gemittelt über gpu_window_s, beim
// Grafikspeicher die letzte Messung. Wird eine Grenze überschritten, bricht
// der Manager die laufenden Fremdaufträge ab und merkt sich, wie viel einer
// zusätzlich brauchte; solange diese Schätzung gilt (estimateTTL), nimmt er
// keine Fremdaufträge an, die die Grenze wieder überschreiten würden. So
// pendelt ein Knoten nicht zwischen Annehmen und Abbrechen.
//
// Was der Rechner nicht messen kann (kein nvidia-smi, gemeinsamer Speicher
// ohne Angabe zum Grafikspeicher), begrenzt der Manager nicht; das steht
// einmal im Log und im Status. Eigene Nutzung während eines Fremdauftrags
// zählt mit, denn die Messung kann beides nicht trennen.

const (
	// minBusySamples: so viele Messungen mit Fremdauftrag braucht der
	// Mittelwert der Leistung, damit eine kurze Spitze nicht abbricht.
	minBusySamples = 3
	// estimateTTL: so lange gilt die Schätzung nach einem Abbruch.
	estimateTTL = time.Hour
)

// extraState hält Grundwerte und Schätzungen; geschützt durch Manager.mu.
type extraState struct {
	basePowerW  float64 // -1 = noch kein Grundwert
	baseVRAMGiB float64
	estPowerW   float64 // zusätzliche Leistung je Fremdauftrag beim letzten Abbruch
	estVRAMGiB  float64
	estUntil    time.Time
	warned      map[string]bool
}

func newExtraState() extraState {
	return extraState{basePowerW: -1, baseVRAMGiB: -1, warned: map[string]bool{}}
}

// observeExtraLocked aktualisiert die Grundwerte und bricht Fremdaufträge ab,
// wenn sie zu viel zusätzlich belegen. s ist schon im Fenster.
func (m *Manager) observeExtraLocked(s HWSample) {
	h := m.cfg.Hardware
	x := &m.extra
	if s.Foreign == 0 {
		if s.VRAMUsedGiB >= 0 {
			x.baseVRAMGiB = s.VRAMUsedGiB
		}
		if p := m.hwWin.meanPower(false); p >= 0 {
			x.basePowerW = p
		}
	}
	m.warnUnmeasurableLocked(s)
	if s.Foreign == 0 {
		return
	}
	if lim := h.ExtraPowerMaxW; lim > 0 {
		if e, ok := m.extraPowerLocked(); ok && e >= lim {
			x.estPowerW, x.estUntil = e/float64(s.Foreign), m.now().Add(estimateTTL)
			m.cancelForeignLocked(fmt.Errorf("zusätzliche gpu-leistung %.0f W ≥ %.0f W", e, lim))
		}
	}
	if lim := h.VRAMBudgetGiB; lim > 0 {
		if e, ok := m.extraVRAMLocked(); ok && e >= lim {
			x.estVRAMGiB, x.estUntil = e/float64(s.Foreign), m.now().Add(estimateTTL)
			m.cancelForeignLocked(fmt.Errorf("zusätzlicher grafikspeicher %.1f GiB ≥ %.1f GiB", e, lim))
		}
	}
}

// warnUnmeasurableLocked meldet einmal, wenn eine gesetzte Grenze nicht
// messbar ist.
func (m *Manager) warnUnmeasurableLocked(s HWSample) {
	h := m.cfg.Hardware
	for _, c := range []struct {
		key  string
		set  bool
		have bool
	}{
		{"extra_power_max_w", h.ExtraPowerMaxW > 0, s.GPUPowerW >= 0},
		{"vram_budget_gib", h.VRAMBudgetGiB > 0, s.VRAMUsedGiB >= 0},
	} {
		if c.set && !c.have && !m.extra.warned[c.key] {
			m.extra.warned[c.key] = true
			slog.Warn("grenze nicht messbar, sie greift nicht", "grenze", "resources.hardware."+c.key)
		}
	}
}

// extraPowerLocked: mittlere Leistung der Messungen mit Fremdauftrag im
// Fenster minus Grundwert; ok nur mit Grundwert und genug Messungen.
func (m *Manager) extraPowerLocked() (float64, bool) {
	if m.extra.basePowerW < 0 || m.hwWin.countBusy() < minBusySamples {
		return 0, false
	}
	p := m.hwWin.meanPower(true)
	if p < 0 {
		return 0, false
	}
	return max(0, p-m.extra.basePowerW), true
}

// extraVRAMLocked: Grafikspeicher der letzten Messung minus Grundwert, nur
// wenn dabei ein Fremdauftrag lief.
func (m *Manager) extraVRAMLocked() (float64, bool) {
	s, ok := m.hwWin.latest()
	if !ok || s.Foreign == 0 || s.VRAMUsedGiB < 0 || m.extra.baseVRAMGiB < 0 {
		return 0, false
	}
	return max(0, s.VRAMUsedGiB-m.extra.baseVRAMGiB), true
}

// denyExtraLocked: Grund, keinen weiteren Fremdauftrag anzunehmen, oder "";
// running: so viele liefen mit ihm (verdrängte zählen nicht).
func (m *Manager) denyExtraLocked(now time.Time, running int) string {
	h := m.cfg.Hardware
	x := m.extra
	next := float64(running)
	if lim := h.ExtraPowerMaxW; lim > 0 {
		if e, ok := m.extraPowerLocked(); ok && e >= lim {
			return fmt.Sprintf("zusätzliche gpu-leistung %.0f W ≥ %.0f W", e, lim)
		}
		if now.Before(x.estUntil) && x.estPowerW > 0 && next*x.estPowerW >= lim {
			return fmt.Sprintf("ein fremdauftrag braucht etwa %.0f W zusätzlich, erlaubt sind %.0f W", x.estPowerW, lim)
		}
	}
	if lim := h.VRAMBudgetGiB; lim > 0 {
		if e, ok := m.extraVRAMLocked(); ok && e >= lim {
			return fmt.Sprintf("zusätzlicher grafikspeicher %.1f GiB ≥ %.1f GiB", e, lim)
		}
		if now.Before(x.estUntil) && x.estVRAMGiB > 0 && next*x.estVRAMGiB >= lim {
			return fmt.Sprintf("ein fremdauftrag braucht etwa %.1f GiB grafikspeicher zusätzlich, erlaubt sind %.1f GiB", x.estVRAMGiB, lim)
		}
	}
	return ""
}

// unmeasurableLocked: gesetzte Grenzen, die dieser Rechner nicht messen kann.
func (m *Manager) unmeasurableLocked() []string {
	h := m.cfg.Hardware
	s, ok := m.hwWin.latest()
	if !ok {
		return nil
	}
	var out []string
	if h.ExtraPowerMaxW > 0 && s.GPUPowerW < 0 {
		out = append(out, "extra_power_max_w")
	}
	if h.VRAMBudgetGiB > 0 && s.VRAMUsedGiB < 0 {
		out = append(out, "vram_budget_gib")
	}
	return out
}
