// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
)

// Embeddings über den Schwarm (spec/retrieval.md): immer dasselbe Modell,
// erkannt an Name, Länge und dem Vektor eines festen Testtextes.

const (
	// MaxEmbedInputs und MaxEmbedBytes begrenzen einen Teilauftrag (§ 2).
	MaxEmbedInputs = 256
	MaxEmbedBytes  = 1 << 20
	// EmbedProbeLen: so viele Werte des Testvektors nennt ein Anbieter.
	EmbedProbeLen = 32
	// EmbedProbeText: fester Testtext für den Fingerabdruck. Nie ändern:
	// Knoten vergleichen ihre Testvektoren.
	EmbedProbeText = "AI-Swarms.net embedding probe: The quick brown fox jumps over the lazy dog. 1234567890"
	// embedSameCosine: ab dieser Kosinus-Ähnlichkeit der Testvektoren gilt
	// ein Modell als dasselbe (§ 1).
	embedSameCosine = 0.999
)

// EmbedInfo: Identität eines Embedding-Modells in der Fähigkeitsanzeige.
type EmbedInfo struct {
	Model string    `json:"model"`
	Dims  int       `json:"dims"`
	Probe []float64 `json:"probe"`
}

// EmbedRequest: Teilauftrag, Texte in Vektoren zu verwandeln.
type EmbedRequest struct {
	Model  string   `json:"model"`
	Inputs []string `json:"inputs"`
	// Dimensions: gekürzte Vektoren, nur wenn der Server es kann; 0: volle Länge.
	Dimensions int `json:"dimensions,omitempty"`
}

// Bytes: Länge aller Texte zusammen.
func (e EmbedRequest) Bytes() int {
	n := 0
	for _, s := range e.Inputs {
		n += len(s)
	}
	return n
}

// EmbedModelName: Ollama nennt ein Modell ohne Tag mit „:latest“; beide
// Schreibweisen bezeichnen dasselbe.
func EmbedModelName(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), ":latest") }

// NewEmbedInfo bildet den Fingerabdruck aus dem Vektor des Testtextes: die
// ersten Werte, auf vier Nachkommastellen gerundet.
func NewEmbedInfo(model string, probe []float32) EmbedInfo {
	n := min(len(probe), EmbedProbeLen)
	p := make([]float64, n)
	for i := range n {
		p[i] = math.Round(float64(probe[i])*1e4) / 1e4
	}
	return EmbedInfo{Model: EmbedModelName(model), Dims: len(probe), Probe: p}
}

// SameEmbedModel: gleicher Name, gleiche Länge, fast gleicher Testvektor.
func SameEmbedModel(a, b EmbedInfo) bool {
	if EmbedModelName(a.Model) != EmbedModelName(b.Model) || a.Dims != b.Dims || len(a.Probe) != len(b.Probe) || len(a.Probe) == 0 {
		return false
	}
	var dot, na, nb float64
	for i := range a.Probe {
		dot += a.Probe[i] * b.Probe[i]
		na += a.Probe[i] * a.Probe[i]
		nb += b.Probe[i] * b.Probe[i]
	}
	return na > 0 && nb > 0 && dot/math.Sqrt(na*nb) >= embedSameCosine
}

// EncodeVector: 32-Bit-Gleitkommazahlen, Little Endian (im JSON Base64).
func EncodeVector(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func DecodeVector(b []byte) ([]float32, error) {
	if len(b)%4 != 0 {
		return nil, errors.New("vektor: länge kein vielfaches von 4")
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v, nil
}
