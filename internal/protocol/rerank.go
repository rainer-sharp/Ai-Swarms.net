// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import (
	"math"
	"slices"
)

// Reranking über den Schwarm (spec/retrieval.md § 8): wie bei Embeddings
// immer dasselbe Modell, erkannt an Name und den Werten einer festen
// Testfrage zu vier festen Testdokumenten.

const (
	// MaxRerankDocs und MaxRerankBytes begrenzen einen Teilauftrag (§ 8.3).
	MaxRerankDocs  = 64
	MaxRerankBytes = 1 << 20
	// RerankProbeQuery und RerankProbeDocs: feste Testfrage und -dokumente
	// für den Fingerabdruck. Nie ändern: Knoten vergleichen ihre Werte.
	RerankProbeQuery = "How tall is the Eiffel Tower?"
	// rerankSameShare: Ein Wert darf höchstens um diesen Anteil der Spanne
	// der vier Werte abweichen (§ 8.2).
	rerankSameShare = 0.01
)

// RerankProbeDocs: in absteigender Relevanz gedacht; maßgeblich ist aber
// die Reihenfolge, die das Modell selbst ergibt.
var RerankProbeDocs = []string{
	"The Eiffel Tower in Paris is 330 metres tall.",
	"The Eiffel Tower was opened in 1889 for the World's Fair.",
	"Paris is the capital of France.",
	"Bananas are rich in potassium.",
}

// RerankInfo: Identität eines Reranking-Modells in der Fähigkeitsanzeige.
type RerankInfo struct {
	Model string    `json:"model"`
	Probe []float64 `json:"probe"`
}

// RerankRequest: Teilauftrag, Dokumente zu einer Frage zu bewerten.
type RerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
}

// Bytes: Länge von Frage und Dokumenten zusammen.
func (r RerankRequest) Bytes() int {
	n := len(r.Query)
	for _, s := range r.Documents {
		n += len(s)
	}
	return n
}

// NewRerankInfo bildet den Fingerabdruck aus den Werten der Testdokumente,
// auf vier Nachkommastellen gerundet.
func NewRerankInfo(model string, scores []float64) RerankInfo {
	p := make([]float64, len(scores))
	for i, s := range scores {
		p[i] = math.Round(s*1e4) / 1e4
	}
	return RerankInfo{Model: EmbedModelName(model), Probe: p}
}

// SameRerankModel: gleicher Name und kein Wert, der um mehr als 1 % der
// Spanne abweicht. Das hält auch die Reihenfolge aller Testdokumente, deren
// Werte sich deutlich unterscheiden; fast gleiche (etwa zwei Werte nahe 0)
// dürfen auf anderer Hardware die Plätze tauschen.
func SameRerankModel(a, b RerankInfo) bool {
	if EmbedModelName(a.Model) != EmbedModelName(b.Model) || len(a.Probe) != len(RerankProbeDocs) || len(b.Probe) != len(a.Probe) {
		return false
	}
	span := slices.Max(a.Probe) - slices.Min(a.Probe)
	if span <= 0 {
		return false
	}
	for i := range a.Probe {
		if math.Abs(a.Probe[i]-b.Probe[i]) > rerankSameShare*span {
			return false
		}
	}
	return true
}
