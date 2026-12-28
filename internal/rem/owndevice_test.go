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

var (
	stranger = AdmitRequest{Public: true, Peer: "fremd"}
	member   = AdmitRequest{Peer: "mitglied"}
	device   = AdmitRequest{OwnDevice: true, Peer: "notebook"}
)

func ownDeviceManager(t *testing.T, slots int, mutate func(*config.Resources)) *Manager {
	return newTestManager(t, func(c *config.Resources) {
		c.AcceptPublicTasks = true
		c.Hardware.MaxParallelJobs = slots
		if mutate != nil {
			mutate(c)
		}
	})
}

func mustAdmit(t *testing.T, m *Manager, req AdmitRequest) *Slot {
	t.Helper()
	s, err := m.Admit(req)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func refused(t *testing.T, m *Manager, req AdmitRequest, reason string) {
	t.Helper()
	if _, err := m.Admit(req); err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("absage %v, erwartet %q", err, reason)
	}
}

func aborted(s *Slot) bool { return s.Context().Err() != nil }

func TestOwnDeviceDisplacesStranger(t *testing.T) {
	m := ownDeviceManager(t, 1, nil)
	s := mustAdmit(t, m, stranger)
	if m.SlotsNow(true) != 1 || m.SlotsNow(false) != 0 {
		t.Fatalf("slots: eigenes gerät %d, fremder %d", m.SlotsNow(true), m.SlotsNow(false))
	}
	refused(t, m, member, "keine freien slots")
	if aborted(s) {
		t.Fatal("mitglied hat verdrängt")
	}
	d := mustAdmit(t, m, device)
	if !aborted(s) || !strings.Contains(context.Cause(s.Context()).Error(), "eigenes gerät") {
		t.Fatalf("fremder nicht verdrängt: %v", context.Cause(s.Context()))
	}
	s.Release() // spätes Ende des verdrängten Jobs gibt keinen Slot frei
	if st := m.Status(); st.ForeignRunning != 1 || st.ForeignLevels != (ForeignLevels{OwnDevices: 1}) {
		t.Fatalf("status %+v", st)
	}
	refused(t, m, stranger, "keine freien slots")
	refused(t, m, device, "keine freien slots") // eigene Geräte verdrängen sich nicht
	if aborted(d) || m.SlotsNow(true) != 0 {
		t.Fatal("eigenes gerät verdrängt")
	}
}

func TestDisplaceOrder(t *testing.T) {
	m := ownDeviceManager(t, 4, nil)
	old := mustAdmit(t, m, stranger)
	young := mustAdmit(t, m, stranger)
	mem := mustAdmit(t, m, member)
	mustAdmit(t, m, device) // freier Slot: niemand muss weichen
	if aborted(old) || aborted(young) || aborted(mem) {
		t.Fatal("trotz freiem slot verdrängt")
	}
	for i, want := range [][3]bool{{false, true, false}, {true, true, false}, {true, true, true}} {
		mustAdmit(t, m, device)
		if got := [3]bool{aborted(old), aborted(young), aborted(mem)}; got != want {
			t.Fatalf("schritt %d: abgebrochen %v, erwartet %v", i, got, want)
		}
	}
	refused(t, m, device, "keine freien slots")
}

// TestNoDisplaceWhenRefused: Lehnt eine andere Grenze ab, läuft der Fremde weiter.
func TestNoDisplaceWhenRefused(t *testing.T) {
	m := ownDeviceManager(t, 1, func(c *config.Resources) {
		c.Schedule.Windows = []config.TimeWindow{{Days: []string{"sat"}, From: "00:00", To: "24:00"}}
	})
	now := at("2026-10-17 23:59") // Sa
	m.now = func() time.Time { return now }
	s := mustAdmit(t, m, stranger)
	now = at("2026-10-18 00:01") // So
	refused(t, m, device, "zeitfenster")
	if aborted(s) || m.SlotsNow(true) != 0 {
		t.Fatal("trotz absage verdrängt")
	}

	m = ownDeviceManager(t, 1, nil)
	s = mustAdmit(t, m, stranger)
	if err := m.Pause(); err != nil {
		t.Fatal(err)
	}
	refused(t, m, device, "pausiert")
	if aborted(s) {
		t.Fatal("trotz pause verdrängt")
	}
	refused(t, ownDeviceManager(t, 0, nil), device, "keine freien slots")
}

func TestOwnDevicesSwitchedOff(t *testing.T) {
	m := ownDeviceManager(t, 1, func(c *config.Resources) { c.PrioritizeOwnDevices = false })
	s := mustAdmit(t, m, stranger)
	refused(t, m, device, "keine freien slots")
	if aborted(s) || m.SlotsNow(true) != 0 {
		t.Fatal("trotz prioritize_own_devices: false verdrängt")
	}
}

// TestOwnDeviceGPUUtil: Die Last eines Fremdauftrags sperrt ein eigenes Gerät
// nicht aus, andere Last schon.
func TestOwnDeviceGPUUtil(t *testing.T) {
	m := ownDeviceManager(t, 1, nil)
	base := time.Now().Add(-time.Minute)
	n := 0
	load := func(count int) {
		for range count {
			m.ObserveHW(HWSample{At: base.Add(time.Duration(n) * 5 * time.Second), GPUUtil: 100, GPUTempC: 60, GPUPowerW: -1, VRAMUsedGiB: -1, RAMAvailGiB: -1})
			n++
		}
	}
	s := mustAdmit(t, m, stranger)
	load(6)
	s.Release()
	load(1) // Nachlauf des Fremdauftrags
	refused(t, m, stranger, "gpu-auslastung")
	mustAdmit(t, m, device).Release()
	load(2)
	refused(t, m, device, "gpu-auslastung")
}

// TestOwnDeviceExtraLoad: Bei der geschätzten Zusatzlast zählt der verdrängte
// Auftrag nicht mit.
func TestOwnDeviceExtraLoad(t *testing.T) {
	m := ownDeviceManager(t, 1, func(c *config.Resources) { c.Hardware.VRAMBudgetGiB = 10 })
	s := mustAdmit(t, m, stranger)
	m.extra.estVRAMGiB, m.extra.estUntil = 6, m.now().Add(time.Hour)
	mustAdmit(t, m, device)
	if !aborted(s) {
		t.Fatal("nicht verdrängt")
	}
}
