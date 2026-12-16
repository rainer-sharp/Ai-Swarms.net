// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sprachausgabe (spec/speech.md § 3): Texte an Satzenden in Teile teilen und
// die gesprochenen Teile wieder zu einer Datei zusammenfügen.

// ErrNoFFmpegSpeech: Für das Format eines langen Textes fehlt ffmpeg.
var ErrNoFFmpegSpeech = errors.New("für lange texte in opus, aac oder flac wird ffmpeg gebraucht; mp3, wav oder pcm gehen ohne")

// FFmpeg: ffmpeg ist installiert (ffprobe braucht die Sprachausgabe nicht).
func FFmpeg() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

// SplitText teilt einen Text in Teile von höchstens max Zeichen: am
// Satzende (. ! ? ; Zeilenumbruch), ein längerer Satz an einem Komma, sonst
// an einem Leerzeichen, notfalls mitten im Wort. Leerraum an den Rändern
// der Teile fällt weg; leere Teile gibt es nicht.
func SplitText(text string, max int) []string {
	var parts []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			parts = append(parts, s)
		}
		cur.Reset()
	}
	for _, s := range sentences(text) {
		if utf8.RuneCountInString(strings.TrimSpace(cur.String()+s)) <= max {
			cur.WriteString(s)
			continue
		}
		flush()
		for _, p := range splitLong(s, max) {
			if utf8.RuneCountInString(strings.TrimSpace(cur.String()+p)) > max {
				flush()
			}
			cur.WriteString(p)
		}
	}
	flush()
	return parts
}

// sentences zerlegt den Text in Sätze; jeder behält sein Satzzeichen und
// den folgenden Leerraum.
func sentences(text string) []string {
	var out []string
	start := 0
	rs := []rune(text)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		end := r == '\n'
		if r == '.' || r == '!' || r == '?' || r == ';' || r == '…' {
			// Satzende nur vor Leerraum oder am Ende: „3.5“ oder „z.B.“ teilen nicht.
			end = i+1 == len(rs) || unicode.IsSpace(rs[i+1])
		}
		if !end {
			continue
		}
		j := i + 1
		for j < len(rs) && unicode.IsSpace(rs[j]) {
			j++
		}
		out = append(out, string(rs[start:j]))
		start, i = j, j-1
	}
	if start < len(rs) {
		out = append(out, string(rs[start:]))
	}
	return out
}

// splitLong teilt einen zu langen Satz an Kommas, dann an Leerzeichen,
// notfalls hart; die Stücke sind höchstens max Zeichen lang.
func splitLong(s string, max int) []string {
	if utf8.RuneCountInString(strings.TrimSpace(s)) <= max {
		return []string{s}
	}
	for _, sep := range []string{", ", " "} {
		fields := strings.SplitAfter(s, sep)
		if len(fields) < 2 {
			continue
		}
		var out []string
		var cur strings.Builder
		for _, f := range fields {
			if cur.Len() > 0 && utf8.RuneCountInString(strings.TrimSpace(cur.String()+f)) > max {
				out = append(out, cur.String())
				cur.Reset()
			}
			cur.WriteString(f)
		}
		out = append(out, cur.String())
		var fine []string
		for _, o := range out {
			fine = append(fine, splitLong(o, max)...)
		}
		return fine
	}
	rs := []rune(s)
	var out []string
	for len(rs) > max {
		out = append(out, string(rs[:max]))
		rs = rs[max:]
	}
	return append(out, string(rs))
}

// wavFormat: die Angaben aus dem fmt-Block einer WAV-Datei.
type wavFormat struct {
	fmtChunk []byte // Inhalt des fmt-Blocks
}

// parseWAV liefert fmt-Block und Audiodaten einer WAV-Datei. Server, die
// streamen, schreiben als Länge oft 0xFFFFFFFF; dann gilt der Rest der Datei.
func parseWAV(b []byte) (wavFormat, []byte, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return wavFormat{}, nil, errors.New("kein wav")
	}
	var f wavFormat
	for p := 12; p+8 <= len(b); {
		id, size := string(b[p:p+4]), int(binary.LittleEndian.Uint32(b[p+4:p+8]))
		body := b[p+8:]
		if size > len(body) || size < 0 {
			size = len(body)
		}
		switch id {
		case "fmt ":
			f.fmtChunk = body[:size]
		case "data":
			if f.fmtChunk == nil {
				return wavFormat{}, nil, errors.New("wav ohne fmt vor den daten")
			}
			return f, body[:size], nil
		}
		p += 8 + size + size%2
	}
	return wavFormat{}, nil, errors.New("wav ohne daten")
}

// wavFile baut eine WAV-Datei aus fmt-Block und Daten.
func wavFile(f wavFormat, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(4+8+len(f.fmtChunk)+8+len(data)))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(f.fmtChunk)))
	b.Write(f.fmtChunk)
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

// JoinWAV hängt WAV-Dateien aneinander; alle müssen dasselbe Format haben.
func JoinWAV(parts [][]byte) ([]byte, error) {
	var f wavFormat
	var data []byte
	for i, p := range parts {
		pf, d, err := parseWAV(p)
		if err != nil {
			return nil, fmt.Errorf("teil %d: %w", i+1, err)
		}
		if i == 0 {
			f = pf
		} else if !bytes.Equal(pf.fmtChunk, f.fmtChunk) {
			return nil, fmt.Errorf("teil %d: anderes wav-format als teil 1", i+1)
		}
		data = append(data, d...)
	}
	return wavFile(f, data), nil
}

// Join fügt die gesprochenen Teile im Format format zusammen. Teile für
// opus, aac und flac kommen als WAV (PartFormat) und werden hier einmal mit
// ffmpeg kodiert. MP3-Frames werden aneinandergehängt und mit ffmpeg einmal
// kopiert, damit die Länge im Kopf stimmt; ohne ffmpeg bleibt es beim
// Aneinanderhängen (spielt richtig, zeigt nur eine falsche Länge).
func Join(ctx context.Context, format string, parts [][]byte) ([]byte, error) {
	if len(parts) == 1 && PartFormat(format, 1) == format {
		return parts[0], nil
	}
	switch format {
	case "pcm":
		return bytes.Join(parts, nil), nil
	case "wav":
		return JoinWAV(parts)
	case "mp3":
		joined := bytes.Join(parts, nil)
		if !FFmpeg() {
			return joined, nil
		}
		out, err := ffmpegFile(ctx, joined, "in.mp3", "out.mp3", "-c", "copy")
		if err != nil {
			return joined, nil // abspielbar bleibt es auch so
		}
		return out, nil
	case "opus", "aac", "flac":
		if !FFmpeg() {
			return nil, ErrNoFFmpegSpeech
		}
		wav, err := JoinWAV(parts)
		if err != nil {
			return nil, err
		}
		args := map[string][]string{
			"opus": {"-c:a", "libopus", "-b:a", "32k", "-f", "ogg"},
			"aac":  {"-c:a", "aac", "-b:a", "64k", "-f", "adts"},
			"flac": {"-c:a", "flac", "-f", "flac"},
		}[format]
		return ffmpegFile(ctx, wav, "in.wav", "out."+format, args...)
	}
	return nil, fmt.Errorf("format %q unbekannt", format)
}

// PartFormat: in welchem Format die Teile eines Textes aus n Teilen
// angefordert werden. Ein einzelner Teil kommt im gewünschten Format.
func PartFormat(format string, n int) string {
	if n > 1 && (format == "opus" || format == "aac" || format == "flac") {
		return "wav"
	}
	return format
}

// ffmpegFile schreibt in in eine Datei, ruft ffmpeg mit args auf und liest
// das Ergebnis; Dateien statt Pipes, weil ffmpeg den Kopf einer MP3 am Ende
// zurückschreibt.
func ffmpegFile(ctx context.Context, in []byte, inName, outName string, args ...string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "swarmainet-speech-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src, dst := filepath.Join(dir, inName), filepath.Join(dir, outName)
	if err := os.WriteFile(src, in, 0o600); err != nil {
		return nil, err
	}
	cmd := append([]string{"-v", "error", "-nostdin", "-y", "-i", src}, args...)
	cmd = append(cmd, dst)
	if out, err := exec.CommandContext(ctx, "ffmpeg", cmd...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return os.ReadFile(dst)
}
