// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

// Texterkennung (spec/ocr.md): Ein OCR-Teilauftrag trägt genau ein Bild in
// ProposePayload.OCR (höchstens MaxImageBytes); der Text kommt in
// ResultBody.Content zurück.

const (
	// MaxOCRPages: höchstens so viele Seiten je Anfrage an /v1/ocr.
	MaxOCRPages = 50
	// MaxOCRBytes: größtes Dokument je Anfrage (PDF oder Bild).
	MaxOCRBytes = 32 << 20
	// OCRMaxTokens: Grenze der Ausgabe je Seite. Wer sie erreicht, ist
	// gescheitert: OCR-Modelle geraten mitunter in eine endlose
	// Wiederholung (spec/ocr.md § 3, § 7).
	OCRMaxTokens = 4096
)
