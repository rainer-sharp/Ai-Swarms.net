// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import "testing"

func TestSameRerankModel(t *testing.T) {
	a := NewRerankInfo("rr:latest", []float64{0.99983, 0.0087, 0.0000334, 0.0000233})
	for _, c := range []struct {
		name  string
		probe []float64
		same  bool
	}{
		{"gleich", []float64{0.9998, 0.0087, 0, 0}, true},
		{"andere hardware, plätze nahe 0 getauscht", []float64{0.9991, 0.0101, 0.00001, 0.00004}, true},
		{"abweichung über 1 %", []float64{0.97, 0.0087, 0, 0}, false},
		{"anderes modell", []float64{0.7, 0.6, 0.2, 0.1}, false},
		{"zu wenige werte", []float64{0.99, 0.01}, false},
	} {
		if got := SameRerankModel(a, RerankInfo{Model: "rr", Probe: c.probe}); got != c.same {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if SameRerankModel(a, RerankInfo{Model: "anderer-name", Probe: a.Probe}) {
		t.Error("anderer name gilt als dasselbe modell")
	}
}
