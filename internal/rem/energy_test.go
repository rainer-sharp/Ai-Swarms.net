// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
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

// TestHomeAssistantWarnings: Ein Ausfall steht einmal im Protokoll, auch bei
// einem freiwilligen Sensor, und einmal, wenn er vorbei ist.
func TestHomeAssistantWarnings(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)
	const token = "geheimes-token"
	t.Setenv("HA_TEST_TOKEN", token)

	status, state := http.StatusOK, "0.10"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if path.Base(r.URL.Path) == "akku" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"state":%q}`, state)
	}))
	defer srv.Close()
	src := &HomeAssistantSource{Mode: "price_only", Client: srv.Client(),
		Cfg: config.HomeAssistant{URL: srv.URL, TokenEnv: "HA_TEST_TOKEN", Price: "preis", BatterySoc: "akku"}}
	read := func(ctx context.Context) string {
		buf.Reset()
		_, _ = src.Read(ctx)
		_, _ = src.Read(ctx)
		if strings.Contains(buf.String(), token) {
			t.Error("token im protokoll")
		}
		return buf.String()
	}
	check := func(step, out string, lines int, want ...string) {
		t.Helper()
		if n := strings.Count(out, "\n"); n != lines {
			t.Errorf("%s: %d zeilen statt %d:\n%s", step, n, lines, out)
		}
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: %q fehlt:\n%s", step, w, out)
			}
		}
	}
	bg := context.Background()
	check("akku unbekannt", read(bg), 1, "level=WARN", "home_assistant.battery_soc", "sensor unbekannt")
	status = http.StatusUnauthorized
	check("token falsch", read(bg), 1, "level=WARN", "home_assistant.price", "token ungültig")
	status = http.StatusOK
	check("wieder da", read(bg), 1, "level=INFO", "messwert wieder da")
	state = "unavailable"
	check("keine zahl", read(bg), 1, "level=WARN", "unavailable", "keine zahl")
	state = "0.10"
	check("wieder da", read(bg), 1, "level=INFO")
	ctx, cancel := context.WithCancel(bg)
	cancel()
	check("beendet", read(ctx), 0)

	src.Cfg.Price = ""
	check("nicht gesetzt", read(bg), 1, "level=WARN", "nicht gesetzt")
	src.Cfg.Price, src.failed = "preis", nil
	status = http.StatusUnauthorized
	t.Setenv("HA_TEST_TOKEN", "")
	buf.Reset()
	_, _ = src.Read(bg)
	check("token fehlt", buf.String(), 1, "HA_TEST_TOKEN", "ist leer")
}
