// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// EnergySample ist ein lokaler Messwert; er verlässt den Knoten nie.
type EnergySample struct {
	At           time.Time
	EinspeisungW float64  // positiv = Überschuss ins Netz
	AkkuSoc      *float64 // Prozent, optional
	PreisEurKWh  *float64 // optional
}

type EnergySource interface {
	Read(ctx context.Context) (EnergySample, error)
}

// StaticSource liefert fest eingestellte Werte (Tests, Inselbetrieb ohne Messung).
type StaticSource struct {
	mu sync.Mutex
	S  EnergySample
}

func (s *StaticSource) Set(sample EnergySample) {
	s.mu.Lock()
	s.S = sample
	s.mu.Unlock()
}

func (s *StaticSource) Read(context.Context) (EnergySample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.S
	out.At = time.Now()
	return out, nil
}

// HomeAssistantSource liest Zustände über die REST-API von Home Assistant (nur lesend).
// Mode ist die Betriebsart (resources.energy.mode): Mit price_only ist der
// Strompreis der nötige Messwert, sonst die Einspeisung.
type HomeAssistantSource struct {
	Cfg    config.HomeAssistant
	Mode   string
	Client *http.Client
	failed map[string]bool // Sensoren, deren Ausfall gemeldet ist
}

// value liest den Sensor, den key in der Konfiguration nennt. Einen Ausfall
// meldet das Protokoll einmal und einmal, wenn der Sensor wieder antwortet.
func (h *HomeAssistantSource) value(ctx context.Context, key, entity string) (float64, error) {
	err := errors.New("nicht gesetzt")
	var v float64
	if entity != "" {
		v, err = h.state(ctx, entity)
	}
	if errors.Is(ctx.Err(), context.Canceled) { // der Knoten beendet sich
		return v, err
	}
	switch {
	case err != nil && !h.failed[key]:
		if h.failed == nil {
			h.failed = map[string]bool{}
		}
		h.failed[key] = true
		slog.Warn("home assistant: kein messwert", "schlüssel", "home_assistant."+key, "sensor", entity, "err", err)
	case err == nil && h.failed[key]:
		delete(h.failed, key)
		slog.Info("home assistant: messwert wieder da", "schlüssel", "home_assistant."+key, "sensor", entity)
	}
	return v, err
}

func (h *HomeAssistantSource) state(ctx context.Context, entity string) (float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.Cfg.URL+"/api/states/"+entity, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv(h.Cfg.TokenEnv))
	resp, err := h.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		if os.Getenv(h.Cfg.TokenEnv) == "" {
			return 0, fmt.Errorf("%s: umgebungsvariable %q (token_env) ist leer", resp.Status, h.Cfg.TokenEnv)
		}
		return 0, fmt.Errorf("%s: token ungültig oder abgelaufen", resp.Status)
	case http.StatusNotFound:
		return 0, fmt.Errorf("%s: sensor unbekannt", resp.Status)
	default:
		return 0, errors.New(resp.Status)
	}
	var st struct {
		State string `json:"state"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return 0, fmt.Errorf("antwort nicht lesbar: %w", err)
	}
	v, err := strconv.ParseFloat(st.State, 64)
	if err != nil {
		return 0, fmt.Errorf("zustand %.40q ist keine zahl", st.State)
	}
	return v, nil
}

func (h *HomeAssistantSource) Read(ctx context.Context) (EnergySample, error) {
	s := EnergySample{At: time.Now()}
	if h.Mode == "price_only" {
		v, err := h.value(ctx, "price", h.Cfg.Price)
		if err != nil {
			return s, err
		}
		s.PreisEurKWh = &v
		h.readBattery(ctx, &s)
		return s, nil
	}
	v, err := h.value(ctx, "grid_export", h.Cfg.GridExport)
	if err != nil {
		return s, err
	}
	s.EinspeisungW = v
	h.readBattery(ctx, &s)
	if h.Cfg.Price != "" {
		if v, err := h.value(ctx, "price", h.Cfg.Price); err == nil {
			s.PreisEurKWh = &v
		}
	}
	return s, nil
}

func (h *HomeAssistantSource) readBattery(ctx context.Context, s *EnergySample) {
	if h.Cfg.BatterySoc == "" {
		return
	}
	if v, err := h.value(ctx, "battery_soc", h.Cfg.BatterySoc); err == nil {
		s.AkkuSoc = &v
	}
}

// PVController schaltet die Energiefreigabe über Schwellen mit Hysterese.
//
//	freigabe_W = max(0, einspeisung_W − reserve_W)
//	ein,  wenn freigabe_W ≥ start_above_w für start_stable_s
//	aus,  wenn freigabe_W < stop_below_w  für stop_stable_s
type PVController struct {
	cfg       config.Energy
	on        bool
	condSince time.Time
	last      *EnergySample
}

func NewPVController(cfg config.Energy) *PVController { return &PVController{cfg: cfg} }

func (p *PVController) Update(s EnergySample) {
	p.last = &s
	free := s.EinspeisungW - p.cfg.ReserveW
	if free < 0 {
		free = 0
	}
	var cond bool
	var hold time.Duration
	if p.on {
		cond = free < p.cfg.StopBelowW
		hold = time.Duration(p.cfg.StopStableS) * time.Second
	} else {
		cond = free >= p.cfg.StartAboveW
		hold = time.Duration(p.cfg.StartStableS) * time.Second
	}
	if !cond {
		p.condSince = time.Time{}
		return
	}
	if p.condSince.IsZero() {
		p.condSince = s.At
	}
	if s.At.Sub(p.condSince) >= hold {
		p.on = !p.on
		p.condSince = time.Time{}
	}
}

func (p *PVController) On() bool { return p.on }

// Decide meldet, ob neue energieabhängige Jobs starten dürfen.
func (p *PVController) Decide(now time.Time) (bool, string) {
	c := p.cfg
	if c.Mode == "off" || c.Mode == "" {
		return true, ""
	}
	maxAge := time.Duration(c.ReadingMaxAgeS) * time.Second
	if p.last == nil || now.Sub(p.last.At) > maxAge {
		if c.StaleReadings == "ignore" {
			return true, ""
		}
		return false, "energie-messwerte fehlen oder sind veraltet"
	}
	if s := p.last.AkkuSoc; s != nil && *s < c.BatterySocMin {
		return false, fmt.Sprintf("hausakku %.0f %% unter mindestladestand", *s)
	}
	priceOK := p.last.PreisEurKWh != nil && *p.last.PreisEurKWh <= c.PriceMaxEurKWh
	switch c.Mode {
	case "pv_only":
		if p.on {
			return true, ""
		}
		return false, "kein pv-überschuss"
	case "price_only":
		if priceOK {
			return true, ""
		}
		return false, "strompreis über grenze oder unbekannt"
	case "pv_preferred":
		if p.on || priceOK {
			return true, ""
		}
		return false, "kein pv-überschuss und strompreis über grenze"
	}
	return false, "unbekannter energiemodus"
}
