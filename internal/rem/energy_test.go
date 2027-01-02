// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// TestHomeAssistantModes: price_only braucht nur den Strompreis, die
// PV-Betriebsarten brauchen die Einspeisung.
func TestHomeAssistantModes(t *testing.T) {
	states := map[string]string{"cheap": "0.10", "dear": "0.40", "grid": "2000", "low": "20", "gone": "unavailable"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"state":%q}`, states[path.Base(r.URL.Path)])
	}))
	defer srv.Close()
	for _, c := range []struct {
		name, mode, grid, battery, price, stale string
		ok                                      bool
	}{
		{"günstig ohne PV", "price_only", "", "", "cheap", "", true},
		{"teuer ohne PV", "price_only", "", "", "dear", "", false},
		{"Preis fehlt", "price_only", "grid", "", "", "", false},
		{"Preis nicht lesbar", "price_only", "", "", "gone", "", false},
		{"Preis nicht lesbar, ignore", "price_only", "", "", "gone", "ignore", true},
		{"Einspeisung nicht lesbar stört nicht", "price_only", "gone", "", "cheap", "", true},
		{"Akku fast leer", "price_only", "", "low", "cheap", "", false},
		{"PV braucht die Einspeisung", "pv_only", "", "", "cheap", "", false},
		{"PV oder Preis braucht die Einspeisung", "pv_preferred", "", "", "cheap", "", false},
		{"PV oder Preis", "pv_preferred", "grid", "", "cheap", "", true},
		{"PV allein", "pv_only", "grid", "", "", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := config.Energy{Mode: c.mode, StartAboveW: 500, StopBelowW: 250, BatterySocMin: 50, PriceMaxEurKWh: 0.18,
				StaleReadings: c.stale, ReadingMaxAgeS: 120,
				HomeAssistant: config.HomeAssistant{URL: srv.URL, GridExport: c.grid, BatterySoc: c.battery, Price: c.price}}
			src := &HomeAssistantSource{Cfg: cfg.HomeAssistant, Mode: cfg.Mode, Client: srv.Client()}
			pv := NewPVController(cfg)
			if s, err := src.Read(context.Background()); err == nil {
				pv.Update(s)
			}
			if ok, reason := pv.Decide(time.Now()); ok != c.ok {
				t.Errorf("erlaubt %v (%s), erwartet %v", ok, reason, c.ok)
			}
		})
	}
}
