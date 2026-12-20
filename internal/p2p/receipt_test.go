// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"testing"
	"time"
)

// Der Anbieter zeichnet nur gegen, wenn finished_at zwischen Annahme und
// jetzt liegt, mit Spielraum für abweichende Uhren.
func TestPlausibleFinish(t *testing.T) {
	accepted := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	now := accepted.Add(2 * time.Minute)
	for _, c := range []struct {
		name string
		at   time.Time
		want bool
	}{
		{"während der arbeit", accepted.Add(time.Minute), true},
		{"jetzt", now, true},
		{"uhr des koordinators vor", now.Add(receiptClockSkew), true},
		{"uhr des koordinators nach", accepted.Add(-receiptClockSkew), true},
		{"zu weit in der zukunft", now.Add(receiptClockSkew + time.Second), false},
		{"vor der annahme", accepted.Add(-receiptClockSkew - time.Second), false},
		{"jahre in der zukunft", now.AddDate(10, 0, 0), false},
		{"jahre zurück", accepted.AddDate(-3, 0, 0), false},
		{"ohne zeitpunkt", time.Time{}, false},
	} {
		if got := plausibleFinish(c.at, accepted, now); got != c.want {
			t.Errorf("%s: %v, erwartet %v", c.name, got, c.want)
		}
	}
}
