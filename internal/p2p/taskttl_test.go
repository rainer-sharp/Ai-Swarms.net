// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"testing"
	"time"
)

func TestLeaseFor(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	in := func(d time.Duration) time.Time { return now.Add(d) }
	cases := []struct {
		name     string
		deadline time.Time
		trusted  bool
		want     time.Time
	}{
		{"ohne frist, vertraut", time.Time{}, true, in(defaultTaskTTL)},
		{"ohne frist, fremd", time.Time{}, false, in(defaultTaskTTL)},
		{"kurze frist", in(time.Minute), true, in(time.Minute)},
		{"lange frist, vertraut", in(15 * time.Minute), true, in(15 * time.Minute)},
		{"lange frist, fremd", in(15 * time.Minute), false, in(defaultTaskTTL)},
		{"sehr lange frist, vertraut", in(2 * time.Hour), true, in(maxTrustedLease)},
	}
	for _, c := range cases {
		if got := leaseFor(now, c.deadline, c.trusted); !got.Equal(c.want) {
			t.Errorf("%s: lease %v, erwartet %v", c.name, got.Sub(now), c.want.Sub(now))
		}
	}
}
