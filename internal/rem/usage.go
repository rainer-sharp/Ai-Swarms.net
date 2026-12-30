// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// UsageCounter zählt GPU-Sekunden für fremde Aufträge pro Tag; neustartfest.
type UsageCounter struct {
	mu   sync.Mutex
	path string
	Date string  `json:"date"`
	Secs float64 `json:"secs"`
}

// LoadUsage liest den Zähler. Beim ersten Start fehlt die Datei; ist sie
// unlesbar oder beschädigt, beginnt der Tag mit einer Warnung bei null.
func LoadUsage(path string) *UsageCounter {
	u := &UsageCounter{path: path}
	if path == "" {
		return u
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return u
	}
	// erst getrennt lesen, damit nichts halb übernommen wird
	var saved struct {
		Date string  `json:"date"`
		Secs float64 `json:"secs"`
	}
	if err == nil {
		err = json.Unmarshal(data, &saved)
	}
	if err == nil && saved.Secs < 0 {
		err = errors.New("negativer verbrauch")
	}
	if err != nil {
		slog.Warn("gpu-minuten nicht lesbar, der heutige verbrauch beginnt bei null", "datei", path, "err", err)
		return u
	}
	u.Date, u.Secs = saved.Date, saved.Secs
	return u
}

func (u *UsageCounter) roll(now time.Time) {
	if d := now.Format("2006-01-02"); d != u.Date {
		u.Date, u.Secs = d, 0
	}
}

func (u *UsageCounter) Used(now time.Time) time.Duration {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.roll(now)
	return time.Duration(u.Secs * float64(time.Second))
}

// Add bucht die Zeit d, die bei now endet. Was davon vor Mitternacht liegt,
// gehört zum Vortag und zählt heute nicht. Save speichert den Stand.
func (u *UsageCounter) Add(now time.Time, d time.Duration) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.roll(now)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	u.Secs += min(d, now.Sub(midnight)).Seconds()
}

// Save schreibt den Stand in die Datei.
func (u *UsageCounter) Save() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.path == "" {
		return nil
	}
	data, _ := json.Marshal(u)
	tmp := u.path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(u.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, u.path)
}
