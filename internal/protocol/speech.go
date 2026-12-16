// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import "slices"

// Sprachausgabe (spec/speech.md): Ein Sprach-Teilauftrag trägt einen Text in
// ProposePayload.Speech (höchstens MaxSpeechPart Zeichen); das Audio kommt
// in ResultBody.Audio zurück (höchstens MaxAudioBytes).

const (
	// MaxSpeechInput: längster Text je Anfrage an /v1/audio/speech, wie bei OpenAI.
	MaxSpeechInput = 4096
	// MaxSpeechPart: längster Text je Teilauftrag; Anbieter lehnen mehr ab.
	MaxSpeechPart = 1000
	// SpeechPartChars: Länge, bis zu der ein Koordinator Teile bildet
	// (spec/speech.md § 3): als WAV etwa 2,3 MB, unter MaxAudioBytes.
	SpeechPartChars = 600
)

// SpeechFormats: Formate der OpenAI-Sprach-API, mit ihrem MIME-Typ.
var SpeechFormats = map[string]string{
	"mp3":  "audio/mpeg",
	"opus": "audio/ogg",
	"aac":  "audio/aac",
	"flac": "audio/flac",
	"wav":  "audio/wav",
	"pcm":  "audio/pcm",
}

// SpeechFormatNames: die Formate in fester Reihenfolge (Fehlermeldungen).
var SpeechFormatNames = []string{"mp3", "opus", "aac", "flac", "wav", "pcm"}

// ValidSpeechFormat: f ist ein Format der OpenAI-Sprach-API.
func ValidSpeechFormat(f string) bool { return slices.Contains(SpeechFormatNames, f) }

// SpeechRequest: Text, der vorgelesen werden soll, wie in der OpenAI-API.
type SpeechRequest struct {
	Input string `json:"input"`
	// Voice: eine Stimme aus AgentInfo.Voices des Agenten.
	Voice string `json:"voice"`
	// Format: eins aus SpeechFormats.
	Format string `json:"format"`
	// Speed: 0,25 bis 4; 0: Standard des Backends.
	Speed float64 `json:"speed,omitempty"`
	// Instructions: Sprechweise, etwa „ruhig und freundlich“; optional.
	Instructions string `json:"instructions,omitempty"`
	// Language: Sprache des Textes als ISO-639-1 („de“, „en“); leer:
	// unbekannt, das Backend erkennt sie selbst.
	Language string `json:"language,omitempty"`
}
