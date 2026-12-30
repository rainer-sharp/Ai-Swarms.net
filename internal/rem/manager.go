// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package rem ist der lokale Ressourcen- und Energiemanager. Er lässt fremde
// Aufträge nur innerhalb der Betreibergrenzen zu; kein Koordinator und kein
// Regler kann ihn überstimmen. Eigene Nutzung hat Vorrang.
package rem

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

type Manager struct {
	cfg    config.Resources
	hw     HWSensor
	energy EnergySource
	usage  *UsageCounter
	now    func() time.Time

	mu       sync.Mutex
	pv       *PVController
	hwWin    *window
	paused   bool
	stopped  bool
	since    time.Time // seit wann pausiert oder gestoppt
	ctlPath  string    // Steuerdatei (Persist), leer: nur im Speicher
	ownUse   int
	nextID   int
	foreign  map[int]*Slot
	billed   map[int]*Slot // bis Release, auch verdrängte: ihre Zeit zählt
	lastDeny string
	lock     *yieldLock // Vorrang über Instanzen hinweg (yield.go); nil: aus
	// yieldUntil: bis dahin hat eine andere Instanz Vorrang (nur mit yield).
	yieldUntil time.Time
	extra      extraState // Zusatzlast durch Fremdaufträge (extra.go)
}

type Slot struct {
	m       *Manager
	id      int
	started time.Time
	booked  time.Time // bis hier zählt die Laufzeit schon als GPU-Zeit
	level   level
	peer    string
	ctx     context.Context
	cancel  context.CancelCauseFunc
	once    sync.Once
	unhold  func() // löst die Sperre für andere Instanzen (yield.go)
}

// Context endet, wenn der REM den Job abbricht (Eigenbedarf, Temperatur, Sofort-Stopp).
func (s *Slot) Context() context.Context { return s.ctx }

func (s *Slot) Release() {
	s.once.Do(func() {
		s.cancel(nil)
		s.unhold()
		m := s.m
		m.mu.Lock()
		delete(m.foreign, s.id) // fehlt schon, wenn der Job verdrängt wurde
		m.bookLocked(m.now())
		delete(m.billed, s.id)
		m.mu.Unlock()
		m.saveUsage()
	})
}

// bookLocked bucht die Laufzeit der laufenden Aufträge bis now, damit das
// Tageslimit sie schon vor ihrem Ende sieht.
func (m *Manager) bookLocked(now time.Time) {
	for _, s := range m.billed {
		if d := now.Sub(s.booked); d > 0 {
			m.usage.Add(now, d)
			s.booked = now
		}
	}
}

func (m *Manager) saveUsage() {
	if err := m.usage.Save(); err != nil {
		slog.Warn("gpu-minuten nicht gespeichert", "err", err)
	}
}

// checkpointUsage speichert die Laufzeit laufender Aufträge; bei einem
// Absturz fehlt höchstens die Zeit seit dem letzten Aufruf.
func (m *Manager) checkpointUsage() {
	m.mu.Lock()
	n := len(m.billed)
	m.bookLocked(m.now())
	m.mu.Unlock()
	if n > 0 {
		m.saveUsage()
	}
}

func New(cfg config.Resources, hw HWSensor, energy EnergySource, usage *UsageCounter) (*Manager, error) {
	if err := ValidateWindows(cfg.Schedule.Windows); err != nil {
		return nil, err
	}
	if usage == nil {
		usage = LoadUsage("")
	}
	span := time.Duration(cfg.Hardware.GPUWindowS) * time.Second
	if span <= 0 {
		span = 120 * time.Second
	}
	lock, err := openYieldLock(cfg.YieldLock, cfg.Yield)
	if err != nil {
		return nil, err
	}
	return &Manager{
		cfg: cfg, hw: hw, energy: energy, usage: usage, now: time.Now,
		pv: NewPVController(cfg.Energy), hwWin: &window{span: span},
		foreign: make(map[int]*Slot), billed: make(map[int]*Slot), extra: newExtraState(), lock: lock,
	}, nil
}

// Run tastet Hardware und Energie periodisch ab, bis ctx endet.
func (m *Manager) Run(ctx context.Context) {
	hwT := time.NewTicker(5 * time.Second)
	enT := time.NewTicker(15 * time.Second)
	usT := time.NewTicker(time.Minute)
	defer usT.Stop()
	defer hwT.Stop()
	defer enT.Stop()
	if m.cfg.Yield {
		go m.watchYield(ctx)
	}
	m.pollHW(ctx)
	m.pollEnergy(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-hwT.C:
			m.pollHW(ctx)
		case <-enT.C:
			m.pollEnergy(ctx)
		case <-usT.C:
			m.checkpointUsage()
		}
	}
}

func (m *Manager) pollHW(ctx context.Context) {
	if m.hw == nil {
		return
	}
	s := m.hw.Sample(ctx)
	// Die Gegenseite sagt, ob eine Instanz, die weicht, gerade Aufträge
	// anderer ausführt.
	s.ForeignElsewhere = !m.cfg.Yield && m.lock.peerHolds()
	m.ObserveHW(s)
}

// ObserveHW verarbeitet einen Hardware-Messwert; bei Übertemperatur werden
// laufende Fremdjobs abgebrochen.
func (m *Manager) ObserveHW(s HWSample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s.Foreign = len(m.foreign)
	m.hwWin.add(s)
	if lim := m.cfg.Hardware.TemperatureStopC; lim > 0 && s.GPUTempC >= lim {
		m.cancelForeignLocked(fmt.Errorf("gpu-temperatur %.0f °C ≥ %.0f °C", s.GPUTempC, lim))
	}
	m.observeExtraLocked(s)
}

func (m *Manager) pollEnergy(ctx context.Context) {
	if m.energy == nil || m.cfg.Energy.Mode == "off" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := m.energy.Read(ctx)
	if err != nil {
		slog.Debug("energiequelle", "err", err)
		return // veraltete Werte führen in Decide zur Ablehnung
	}
	m.ObserveEnergy(s)
}

func (m *Manager) ObserveEnergy(s EnergySample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pv.Update(s)
}

// BeginOwnUse markiert eigene Nutzung. Mit vorrang_eigene_nutzung werden
// laufende Fremdjobs abgebrochen und neue abgelehnt, bis done aufgerufen wird.
func (m *Manager) BeginOwnUse() (done func()) {
	unhold := func() {}
	if m.cfg.PrioritizeOwnUse && !m.cfg.Yield {
		unhold = m.lock.hold()
	}
	m.mu.Lock()
	m.ownUse++
	if m.cfg.PrioritizeOwnUse {
		m.cancelForeignLocked(fmt.Errorf("eigenbedarf des anbieters"))
	}
	m.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			m.ownUse--
			m.mu.Unlock()
			unhold()
		})
	}
}

func (m *Manager) cancelForeignLocked(cause error) {
	for _, s := range m.foreign {
		s.cancel(cause)
	}
}

// level: Rang eines Auftrags von einem anderen Knoten (spec/own-devices.md
// § 1). Eigene Nutzung steht darüber und belegt keinen Slot.
type level int

const (
	levelStranger  level = iota // nicht vertraut
	levelMember                 // vertraut, aber kein eigenes Gerät (Mitgliedsnetz)
	levelOwnDevice              // eigenes Gerät, verdrängt die anderen
)

// AdmitRequest beschreibt einen fremden Auftrag.
type AdmitRequest struct {
	Public bool // von einem nicht vertrauten Peer
	// OwnDevice: von einem eigenen Gerät (privates Netz oder trusted_peers).
	OwnDevice bool
	// Peer: nur für das Log.
	Peer string
	// Preloaded: Das Modell ist dauerhaft geladen; die RAM-Reserve schützt
	// vor dem Nachladen und gilt dann nicht.
	Preloaded bool
}

func (r AdmitRequest) level() level {
	switch {
	case r.Public:
		return levelStranger
	case r.OwnDevice:
		return levelOwnDevice
	}
	return levelMember
}

// displacesLocked: Der Auftrag darf andere verdrängen (prioritize_own_devices).
func (m *Manager) displacesLocked(req AdmitRequest) bool {
	return m.cfg.PrioritizeOwnDevices && req.level() == levelOwnDevice
}

// slotsLocked: Slots, die der Auftrag bekommen könnte; für eigene Geräte
// auch die, die andere belegen.
func (m *Manager) slotsLocked(req AdmitRequest) int {
	n := m.cfg.Hardware.MaxParallelJobs - len(m.foreign)
	if m.displacesLocked(req) {
		for _, s := range m.foreign {
			if s.level != levelOwnDevice {
				n++
			}
		}
	}
	return n
}

// displaceLocked bricht so viele Aufträge anderer ab, dass ein Slot frei ist:
// Fremde vor Mitgliedern, darunter den zuletzt gestarteten zuerst. Der Slot
// ist sofort frei, auch wenn der Modellserver noch kurz weiterrechnet.
func (m *Manager) displaceLocked(req AdmitRequest) {
	for len(m.foreign) >= m.cfg.Hardware.MaxParallelJobs {
		var victim *Slot
		for _, s := range m.foreign {
			if s.level == levelOwnDevice {
				continue
			}
			if victim == nil || s.level < victim.level || s.level == victim.level && s.id > victim.id {
				victim = s
			}
		}
		if victim == nil {
			return
		}
		slog.Info("fremdauftrag verdrängt", "peer", victim.peer, "durch", req.Peer, "lief", m.now().Sub(victim.started).Round(time.Second))
		victim.cancel(fmt.Errorf("vorrang für eigenes gerät"))
		delete(m.foreign, victim.id)
	}
}

// Admit prüft alle Grenzen; es gilt die strengste. Bei Erfolg muss der
// Aufrufer Slot.Release aufrufen. Verdrängt wird erst, wenn keine Grenze
// mehr ablehnt (spec/own-devices.md § 2).
func (m *Manager) Admit(req AdmitRequest) (*Slot, error) {
	s, err := m.admit(req)
	if err != nil {
		return nil, err
	}
	// Andere Instanzen erfahren, dass hier ein eigenes Gerät rechnet oder,
	// mit yield, ein anderer.
	if m.displacesLocked(req) != m.cfg.Yield {
		s.unhold = m.lock.hold()
	}
	return s, nil
}

func (m *Manager) admit(req AdmitRequest) (*Slot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if reason := m.denyLocked(req); reason != "" {
		m.lastDeny = reason
		return nil, fmt.Errorf("abgelehnt: %s", reason)
	}
	if m.displacesLocked(req) {
		m.displaceLocked(req)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	m.nextID++
	now := m.now()
	s := &Slot{m: m, id: m.nextID, started: now, booked: now, level: req.level(), peer: req.Peer, ctx: ctx, cancel: cancel, unhold: func() {}}
	m.foreign[s.id] = s
	m.billed[s.id] = s
	return s, nil
}

func (m *Manager) denyLocked(req AdmitRequest) string {
	c := m.cfg
	now := m.now()
	m.bookLocked(now)
	switch {
	case m.stopped:
		return "teilnahme beendet (sofort-stopp)"
	case m.paused:
		return "manuell pausiert"
	case req.Public && !c.AcceptPublicTasks:
		return "fremde aufträge nicht freigegeben (accept_public_tasks)"
	case c.PrioritizeOwnUse && m.ownUse > 0, m.yieldsLocked(req.level()) && now.Before(m.yieldUntil):
		// derselbe Grund, damit niemand im Netz von der anderen Instanz erfährt
		return "eigene nutzung hat vorrang"
	case m.slotsLocked(req) <= 0:
		return "keine freien slots"
	case !InWindow(now, c.Schedule.Windows):
		return "außerhalb der zeitfenster"
	}
	if lim := c.Schedule.GPUMinutesPerDay; lim > 0 && m.usage.Used(now) >= time.Duration(lim*float64(time.Minute)) {
		return "gpu-minuten für heute verbraucht"
	}
	if lim := c.Hardware.GPUUtilMeanMax; lim > 0 {
		u := m.hwWin.meanGPUUtil()
		if m.displacesLocked(req) {
			// Die Last der Aufträge, die es verdrängen darf, soll ein
			// eigenes Gerät nicht aussperren.
			u = m.hwWin.meanIdleGPUUtil()
		}
		if u >= lim {
			return fmt.Sprintf("mittlere gpu-auslastung %.0f %% ≥ %.0f %%", u, lim)
		}
	}
	if s, ok := m.hwWin.latest(); ok {
		if lim := c.Hardware.TemperatureStopC; lim > 0 && s.GPUTempC >= lim {
			return "gpu-temperatur zu hoch"
		}
		if lim := c.Hardware.RAMReserveGiB; lim > 0 && !req.Preloaded && s.RAMAvailGiB >= 0 && s.RAMAvailGiB < lim {
			return fmt.Sprintf("ram-reserve unterschritten (%.1f GiB frei)", s.RAMAvailGiB)
		}
	}
	if reason := m.denyExtraLocked(now, min(len(m.foreign), c.Hardware.MaxParallelJobs-1)+1); reason != "" {
		return reason
	}
	if ok, reason := m.pv.Decide(now); !ok {
		return reason
	}
	return ""
}

// Pause, Resume und EmergencyStop wirken sofort. Der Fehler sagt nur, dass
// der Zustand nicht gespeichert werden konnte und einen Neustart nicht übersteht.

func (m *Manager) Pause() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.paused && !m.stopped {
		m.since = m.now()
	}
	m.paused = true
	return m.saveLocked()
}

func (m *Manager) Resume() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.paused, m.stopped, m.since = false, false, time.Time{}
	return m.saveLocked()
}

// EmergencyStop beendet die Teilnahme: laufende Fremdjobs werden abgebrochen,
// künftige Annahmen abgelehnt, auch nach einem Neustart.
func (m *Manager) EmergencyStop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		m.since = m.now()
	}
	m.stopped = true
	m.cancelForeignLocked(fmt.Errorf("sofort-stopp"))
	return m.saveLocked()
}

// SlotsNow liefert die aktuell freien Slots (0, wenn eine Grenze greift).
// Nur diese Zahl geht ins Netz, nicht der Grund. Für ein eigenes Gerät zählen
// auch Slots, die es durch Verdrängen bekäme (spec/own-devices.md § 4).
func (m *Manager) SlotsNow(ownDevice bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	req := AdmitRequest{OwnDevice: ownDevice}
	if m.denyLocked(req) != "" {
		return 0
	}
	return m.slotsLocked(req)
}

// ForeignLevels: laufende Aufträge anderer Knoten je Stufe.
type ForeignLevels struct {
	OwnDevices int `json:"own_devices"`
	Members    int `json:"members"`
	Strangers  int `json:"strangers"`
}

func (m *Manager) levelsLocked() (l ForeignLevels) {
	for _, s := range m.foreign {
		switch s.level {
		case levelOwnDevice:
			l.OwnDevices++
		case levelMember:
			l.Members++
		default:
			l.Strangers++
		}
	}
	return l
}

type Status struct {
	Paused  bool       `json:"paused"`
	Stopped bool       `json:"stopped"`
	Since   *time.Time `json:"since,omitempty"` // seit wann pausiert oder gestoppt
	OwnUse  bool       `json:"own_use"`
	// Yielding: Eine andere Instanz auf diesem Rechner hat Vorrang (yield).
	Yielding       bool `json:"yielding,omitempty"`
	ForeignRunning int  `json:"foreign_running"`
	// ForeignLevels: ForeignRunning, aufgeteilt nach eigenen Geräten,
	// Mitgliedern und Fremden.
	ForeignLevels  ForeignLevels `json:"foreign_levels"`
	SlotsNow       int           `json:"slots_now"`
	GPUMinutesUsed float64       `json:"gpu_minutes_used_today"`
	GPUUtilMean    float64       `json:"gpu_util_mean"`
	PVOn           bool          `json:"pv_on"`
	Blocked        string        `json:"blocked,omitempty"`
	// Zusatzlast durch laufende Fremdaufträge; fehlt ohne Messung oder
	// wenn keiner läuft.
	ExtraPowerW  *float64 `json:"extra_power_w,omitempty"`
	ExtraVRAMGiB *float64 `json:"extra_vram_gib,omitempty"`
	// Unmeasurable: gesetzte Grenzen, die dieser Rechner nicht messen kann
	// und die deshalb nicht greifen.
	Unmeasurable []string `json:"unmeasurable,omitempty"`
}

// Status ist nur für die lokale Oberfläche bestimmt.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	reason := m.denyLocked(AdmitRequest{})
	yielding := m.now().Before(m.yieldUntil)
	if yielding && !m.paused && !m.stopped {
		reason = "eine andere instanz auf diesem rechner hat vorrang"
	}
	slots := 0
	if reason == "" {
		slots = m.cfg.Hardware.MaxParallelJobs - len(m.foreign)
	}
	var since *time.Time
	if m.paused || m.stopped {
		s := m.since
		since = &s
	}
	var extraPower, extraVRAM *float64
	if e, ok := m.extraPowerLocked(); ok && len(m.foreign) > 0 {
		extraPower = &e
	}
	if e, ok := m.extraVRAMLocked(); ok && len(m.foreign) > 0 {
		extraVRAM = &e
	}
	return Status{
		ExtraPowerW: extraPower, ExtraVRAMGiB: extraVRAM, Unmeasurable: m.unmeasurableLocked(),
		Paused: m.paused, Stopped: m.stopped, Since: since, OwnUse: m.ownUse > 0, Yielding: yielding,
		ForeignRunning: len(m.foreign), ForeignLevels: m.levelsLocked(), SlotsNow: slots,
		GPUMinutesUsed: m.usage.Used(m.now()).Minutes(),
		GPUUtilMean:    m.hwWin.meanGPUUtil(),
		PVOn:           m.pv.On(), Blocked: reason,
	}
}
