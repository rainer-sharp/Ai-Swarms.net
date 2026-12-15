// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import (
	"slices"
	"testing"
)

func TestEmbedInfo(t *testing.T) {
	v := make([]float32, 768)
	for i := range v {
		v[i] = float32(i%7) / 10
	}
	a := NewEmbedInfo("nomic-embed-text:latest", v)
	if a.Model != "nomic-embed-text" || a.Dims != 768 || len(a.Probe) != EmbedProbeLen || a.Probe[3] != 0.3 {
		t.Fatalf("%+v", a)
	}
	// Kleine Abweichungen (anderer Rechner) gelten als dasselbe Modell.
	w := slices.Clone(v)
	w[1] += 0.0004
	if !SameEmbedModel(a, NewEmbedInfo("nomic-embed-text", w)) {
		t.Fatal("rundungsunterschied gilt als anderes modell")
	}
	other := slices.Clone(v)
	slices.Reverse(other)
	for name, b := range map[string]EmbedInfo{
		"anderer vektor": NewEmbedInfo("nomic-embed-text", other),
		"anderer name":   NewEmbedInfo("bge-m3", v),
		"andere länge":   NewEmbedInfo("nomic-embed-text", append(slices.Clone(v), 0)),
	} {
		if SameEmbedModel(a, b) {
			t.Errorf("%s gilt als dasselbe modell", name)
		}
	}
	if got, err := DecodeVector(EncodeVector([]float32{1.5, -2, 0})); err != nil || !slices.Equal(got, []float32{1.5, -2, 0}) {
		t.Fatalf("%v %v", got, err)
	}
}
