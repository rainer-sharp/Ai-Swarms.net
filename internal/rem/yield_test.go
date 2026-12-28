// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// instances: zwei Manager mit gemeinsamer Sperrdatei, a mit Vorrang, b weicht.
func instances(t *testing.T, mutate func(*config.Resources)) (a, b *Manager, path string) {
	path = filepath.Join(t.TempDir(), "neu", "vorrang.lock")
	make := func(yields bool) *Manager {
		return ownDeviceManager(t, 1, func(c *config.Resources) {
			c.YieldLock, c.Yield = path, yields
			if mutate != nil {
				mutate(c)
			}
		})
	}
	return make(false), make(true), path
}

func TestYieldToOtherInstance(t *testing.T) {
	a, b, _ := instances(t, nil)
	now := time.Now()
	b.now = func() time.Time { return now }
	poll := func() { b.observeYield(b.lock.peerHolds()) }

	s := mustAdmit(t, b, stranger)
	poll()
	if aborted(s) {
		t.Fatal("ohne sperre gewichen")
	}
	if !a.lock.peerHolds() {
		t.Fatal("a sieht den fremdauftrag bei b nicht")
	}
	// Ein eigenes Gerät bei a verdrängt den Fremden bei b.
	d := mustAdmit(t, a, device)
	poll()
	if !aborted(s) {
		t.Fatal("fremder läuft bei b weiter")
	}
	s.Release()
	if a.lock.peerHolds() {
		t.Fatal("b hält die sperre nach dem ende weiter")
	}
	refused(t, b, stranger, "eigene nutzung hat vorrang")
	refused(t, b, member, "eigene nutzung hat vorrang")
	if st := b.Status(); !st.Yielding || st.SlotsNow != 0 || b.SlotsNow(false) != 0 {
		t.Fatalf("status %+v", st)
	}
	// Eigene Geräte verdrängen sich auch über Instanzen hinweg nicht.
	d2 := mustAdmit(t, b, device)
	poll()
	if aborted(d2) {
		t.Fatal("eigenes gerät bei b abgebrochen")
	}
	d2.Release()
	d.Release()
	// Nachlauf, dann wieder frei.
	poll()
	refused(t, b, stranger, "eigene nutzung hat vorrang")
	now = now.Add(yieldLinger)
	mustAdmit(t, b, stranger).Release()

	// Eigene Nutzung bei a, zweimal zugleich.
	done1, done2 := a.BeginOwnUse(), a.BeginOwnUse()
	done1()
	poll()
	refused(t, b, stranger, "eigene nutzung hat vorrang")
	done2()
	if b.lock.peerHolds() {
		t.Fatal("sperre nach eigener nutzung nicht gelöst")
	}
}

// TestYieldOnlyForPriority: Ein Mitglied oder Fremder bei a und eigene
// Nutzung der Instanz, die weicht, sperren nicht.
func TestYieldOnlyForPriority(t *testing.T) {
	a, b, _ := instances(t, nil)
	s := mustAdmit(t, a, member)
	if b.lock.peerHolds() {
		t.Fatal("mitglied bei a hat vorrang bei b")
	}
	s.Release()
	defer b.BeginOwnUse()()
	if b.lock.peerHolds() || a.lock.peerHolds() {
		t.Fatal("die instanz, die weicht, sperrt")
	}
}

type busyGPU struct{}

func (busyGPU) Sample(context.Context) HWSample {
	return HWSample{At: time.Now(), GPUUtil: 100, GPUTempC: 60, GPUPowerW: -1, VRAMUsedGiB: -1, RAMAvailGiB: -1}
}

// TestYieldGPUUtil: Die Last eines Fremden bei b sperrt ein eigenes Gerät bei
// a nicht aus.
func TestYieldGPUUtil(t *testing.T) {
	a, b, _ := instances(t, nil)
	a.hw = busyGPU{}
	s := mustAdmit(t, b, stranger)
	for range 4 {
		a.pollHW(t.Context())
	}
	mustAdmit(t, a, device).Release()
	s.Release()
	for range minIdleSamples {
		a.pollHW(t.Context())
	}
	refused(t, a, device, "gpu-auslastung")
}

// TestYieldTestersDoNotCollide: Mehrere Instanzen, die gleichzeitig prüfen,
// halten sich nicht gegenseitig für eine Instanz mit Vorrang.
func TestYieldTestersDoNotCollide(t *testing.T) {
	_, b, path := instances(t, nil)
	c := ownDeviceManager(t, 1, func(c *config.Resources) { c.YieldLock, c.Yield = path, true })
	var wg sync.WaitGroup
	for _, m := range []*Manager{b, c} {
		wg.Go(func() {
			for range 300 {
				if m.lock.peerHolds() {
					t.Error("prüfung für sperre gehalten")
					return
				}
				time.Sleep(100 * time.Microsecond)
			}
		})
	}
	wg.Wait()
}

// TestYieldCrash: Endet der Prozess, der sperrt, unsauber, ist die Sperre weg.
func TestYieldCrash(t *testing.T) {
	if p := os.Getenv("SWARMAINET_TEST_HOLD"); p != "" {
		l, err := openYieldLock(p, false)
		if err != nil {
			t.Fatal(err)
		}
		l.hold()
		os.Stdout.WriteString("gesperrt\n")
		time.Sleep(time.Minute)
		return
	}
	_, b, path := instances(t, nil)
	cmd := exec.Command(os.Args[0], "-test.run=^TestYieldCrash$")
	cmd.Env = append(os.Environ(), "SWARMAINET_TEST_HOLD="+path)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if line, _ := bufio.NewReader(out).ReadString('\n'); line != "gesperrt\n" {
		t.Fatalf("ausgabe %q", line)
	}
	if !b.lock.peerHolds() {
		t.Fatal("sperre des anderen prozesses nicht gesehen")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if b.lock.peerHolds() {
		t.Fatal("sperre überlebt den absturz")
	}
}

func TestYieldConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Yield = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("yield ohne yield_lock angenommen")
	}
	r := config.Default().Resources
	r.YieldLock = t.TempDir() // ein Verzeichnis lässt sich nicht als Datei öffnen
	if _, err := New(r, nil, nil, nil); err == nil {
		t.Fatal("unbrauchbare sperrdatei angenommen")
	}
	// Ohne yield_lock bleibt alles wie bisher.
	m := ownDeviceManager(t, 1, nil)
	m.BeginOwnUse()()
	mustAdmit(t, m, device).Release()
}
