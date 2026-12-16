// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitText(t *testing.T) {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	cases := []struct {
		name string
		text string
		max  int
		want []string
	}{
		{"kurz", "Ein Satz.", 600, []string{"Ein Satz."}},
		{"satzenden", "Erster Satz. Zweiter Satz! Dritter?", 20, []string{"Erster Satz.", "Zweiter Satz!", "Dritter?"}},
		{"zusammen", "Eins. Zwei. Drei. Vier.", 12, []string{"Eins. Zwei.", "Drei. Vier."}},
		{"zahlen und kürzel", "Es kostet 3.50 Euro, z.B. heute. Danach mehr.", 34, []string{"Es kostet 3.50 Euro, z.B. heute.", "Danach mehr."}},
		{"komma", "Ein sehr langer Satz, der weitergeht, und noch weiter geht.", 25, []string{"Ein sehr langer Satz,", "der weitergeht,", "und noch weiter geht."}},
		{"zeilen", "Titel\nText darunter.", 10, []string{"Titel", "Text", "darunter."}},
		{"hart", "Donaudampfschifffahrt", 8, []string{"Donaudam", "pfschiff", "fahrt"}},
		{"leer", "  \n ", 10, nil},
	}
	for _, c := range cases {
		got := SplitText(c.text, c.max)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	// Ein langer Text: nichts geht verloren, kein Teil ist zu lang.
	long := strings.Repeat("Der Schwarm verteilt jede Anfrage auf freie Geräte, die gerade Zeit haben. ", 40)
	parts := SplitText(long, 600)
	for i, p := range parts {
		if n := utf8.RuneCountInString(p); n > 600 || n == 0 {
			t.Fatalf("teil %d: %d zeichen", i, n)
		}
	}
	if norm(strings.Join(parts, " ")) != norm(long) || len(parts) < 5 {
		t.Fatalf("%d teile, text verändert", len(parts))
	}
}

// testWAV: PCM 16 Bit mono mit 24 kHz.
func testWAV(data []byte, rate uint32) []byte {
	fmtChunk := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtChunk[0:], 1)
	binary.LittleEndian.PutUint16(fmtChunk[2:], 1)
	binary.LittleEndian.PutUint32(fmtChunk[4:], rate)
	binary.LittleEndian.PutUint32(fmtChunk[8:], rate*2)
	binary.LittleEndian.PutUint16(fmtChunk[12:], 2)
	binary.LittleEndian.PutUint16(fmtChunk[14:], 16)
	return wavFile(wavFormat{fmtChunk: fmtChunk}, data)
}

func TestJoinWAV(t *testing.T) {
	a, b := testWAV([]byte("aaaa"), 24000), testWAV([]byte("bbbbbb"), 24000)
	// Ein Server, der streamt, schreibt als Länge 0xFFFFFFFF.
	binary.LittleEndian.PutUint32(b[len(b)-6-4:], 0xFFFFFFFF)
	got, err := JoinWAV([][]byte{a, b})
	if err != nil {
		t.Fatal(err)
	}
	f, data, err := parseWAV(got)
	if err != nil || string(data) != "aaaabbbbbb" || binary.LittleEndian.Uint32(f.fmtChunk[4:]) != 24000 {
		t.Fatalf("%v %q", err, data)
	}
	if size := binary.LittleEndian.Uint32(got[4:8]); int(size) != len(got)-8 {
		t.Fatalf("riff-länge %d bei %d bytes", size, len(got))
	}
	if _, err := JoinWAV([][]byte{a, testWAV([]byte("cc"), 16000)}); err == nil {
		t.Fatal("verschiedene formate zusammengefügt")
	}
	if _, err := JoinWAV([][]byte{a, []byte("ID3kein wav")}); err == nil {
		t.Fatal("kein wav angenommen")
	}
}

func TestJoinFormats(t *testing.T) {
	ctx := context.Background()
	if got, _ := Join(ctx, "pcm", [][]byte{[]byte("ab"), []byte("cd")}); string(got) != "abcd" {
		t.Fatalf("pcm %q", got)
	}
	one := []byte("nur ein teil")
	if got, _ := Join(ctx, "opus", [][]byte{one}); !bytes.Equal(got, one) {
		t.Fatal("ein teil verändert")
	}
	if PartFormat("opus", 1) != "opus" || PartFormat("flac", 2) != "wav" || PartFormat("mp3", 3) != "mp3" {
		t.Fatal("teilformat")
	}
	// MP3 ohne gültige Frames: ffmpeg scheitert oder fehlt, es bleibt beim Aneinanderhängen.
	if got, err := Join(ctx, "mp3", [][]byte{[]byte("x"), []byte("y")}); err != nil || string(got) != "xy" {
		t.Fatalf("mp3 %q %v", got, err)
	}
	if !FFmpeg() {
		if _, err := Join(ctx, "flac", [][]byte{testWAV([]byte("aa"), 24000), testWAV([]byte("bb"), 24000)}); err != ErrNoFFmpegSpeech {
			t.Fatalf("ohne ffmpeg: %v", err)
		}
		return
	}
	silence := make([]byte, 48000) // 1 s Stille
	for _, f := range []string{"flac", "opus", "aac", "mp3"} {
		parts := [][]byte{testWAV(silence, 24000), testWAV(silence, 24000)}
		if f == "mp3" {
			var err error
			for i := range parts {
				if parts[i], err = ffmpegFile(ctx, parts[i], "in.wav", "out.mp3", "-c:a", "libmp3lame", "-b:a", "48k"); err != nil {
					t.Skip("ffmpeg ohne mp3:", err)
				}
			}
		}
		got, err := Join(ctx, f, parts)
		if err != nil || len(got) < 100 {
			t.Fatalf("%s: %v (%d bytes)", f, err, len(got))
		}
	}
}
