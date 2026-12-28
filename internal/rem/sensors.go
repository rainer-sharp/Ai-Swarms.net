// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// HWSample ist eine Momentaufnahme; die Grenzen werden über Mittelwerte geprüft.
type HWSample struct {
	At          time.Time
	GPUUtil     float64 // Prozent, -1 = unbekannt
	GPUTempC    float64 // -1 = unbekannt
	GPUPowerW   float64 // Summe aller GPUs, -1 = unbekannt
	VRAMUsedGiB float64 // belegter Grafikspeicher aller GPUs, -1 = unbekannt
	RAMAvailGiB float64 // -1 = unbekannt
	// Foreign: Zahl der laufenden Fremdaufträge beim Messen; setzt der
	// Manager (ObserveHW), nicht der Sensor.
	Foreign int
	// ForeignElsewhere: Eine andere Instanz auf diesem Rechner, die weicht
	// (yield), führte beim Messen Aufträge anderer aus; setzt der Manager.
	ForeignElsewhere bool
}

type HWSensor interface {
	Sample(ctx context.Context) HWSample
}

// SystemSensor nutzt nvidia-smi (falls vorhanden) und /proc/meminfo.
// ROCm SMI und macOS-Schnittstellen folgen in Phase 2.
type SystemSensor struct{}

func (SystemSensor) Sample(ctx context.Context) HWSample {
	s := HWSample{At: time.Now(), GPUUtil: -1, GPUTempC: -1, GPUPowerW: -1, VRAMUsedGiB: -1, RAMAvailGiB: memAvailGiB()}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=utilization.gpu,temperature.gpu,power.draw,memory.used",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return s
	}
	return parseNvidiaSMI(s, string(out))
}

// parseNvidiaSMI wertet die Zeilen von nvidia-smi aus (eine je GPU).
// Auslastung und Temperatur: die stärkste Belastung zählt. Leistung und
// Grafikspeicher: Summe aller GPUs, denn die Grenzen gelten für den Rechner.
// Meldet eine GPU einen Wert nicht (etwa „[N/A]“ für den Speicher bei
// gemeinsamem Speicher), gilt die Summe als unbekannt.
func parseNvidiaSMI(s HWSample, out string) HWSample {
	var power, vram float64
	okPower, okVRAM, n := true, true, 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, ",")
		if len(f) < 4 {
			continue
		}
		n++
		s.GPUUtil = max(s.GPUUtil, parse(f[0]))
		s.GPUTempC = max(s.GPUTempC, parse(f[1]))
		if p := parse(f[2]); p >= 0 {
			power += p
		} else {
			okPower = false
		}
		if v := parse(f[3]); v >= 0 {
			vram += v / 1024 // MiB → GiB
		} else {
			okVRAM = false
		}
	}
	if n > 0 && okPower {
		s.GPUPowerW = power
	}
	if n > 0 && okVRAM {
		s.VRAMUsedGiB = vram
	}
	return s
}

func parse(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return -1
	}
	return v
}

func memAvailGiB() float64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return -1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "MemAvailable:"); ok {
			kb := parse(strings.TrimSuffix(strings.TrimSpace(rest), " kB"))
			if kb < 0 {
				return -1
			}
			return kb / (1024 * 1024)
		}
	}
	return -1
}

// window hält Messwerte über ein gleitendes Zeitfenster.
type window struct {
	span    time.Duration
	samples []HWSample
}

func (w *window) add(s HWSample) {
	w.samples = append(w.samples, s)
	cut := 0
	for cut < len(w.samples) && s.At.Sub(w.samples[cut].At) > w.span {
		cut++
	}
	w.samples = w.samples[cut:]
}

// meanGPUUtil liefert -1, wenn keine GPU-Werte vorliegen.
func (w *window) meanGPUUtil() float64 {
	sum, n := 0.0, 0
	for _, s := range w.samples {
		if s.GPUUtil >= 0 {
			sum += s.GPUUtil
			n++
		}
	}
	if n == 0 {
		return -1
	}
	return sum / float64(n)
}

// minIdleSamples: so viele Messungen ohne Fremdauftrag braucht
// meanIdleGPUUtil; eine einzelne kann noch die Last des Auftrags zeigen, der
// gerade endete.
const minIdleSamples = 3

// meanIdleGPUUtil: wie meanGPUUtil, aber nur Messungen ohne Fremdauftrag; -1
// bei weniger als minIdleSamples.
func (w *window) meanIdleGPUUtil() float64 {
	idle := window{}
	for _, s := range w.samples {
		if s.Foreign == 0 && !s.ForeignElsewhere && s.GPUUtil >= 0 {
			idle.samples = append(idle.samples, s)
		}
	}
	if len(idle.samples) < minIdleSamples {
		return -1
	}
	return idle.meanGPUUtil()
}

// meanPower: mittlere Leistung der Messungen mit (busy) oder ohne
// Fremdauftrag im Fenster; -1 ohne solche Messwerte.
func (w *window) meanPower(busy bool) float64 {
	sum, n := 0.0, 0
	for _, s := range w.samples {
		if (s.Foreign > 0) == busy && s.GPUPowerW >= 0 {
			sum += s.GPUPowerW
			n++
		}
	}
	if n == 0 {
		return -1
	}
	return sum / float64(n)
}

// countBusy: Messungen mit Fremdauftrag und Leistungswert im Fenster.
func (w *window) countBusy() int {
	n := 0
	for _, s := range w.samples {
		if s.Foreign > 0 && s.GPUPowerW >= 0 {
			n++
		}
	}
	return n
}

func (w *window) latest() (HWSample, bool) {
	if len(w.samples) == 0 {
		return HWSample{}, false
	}
	return w.samples[len(w.samples)-1], true
}
