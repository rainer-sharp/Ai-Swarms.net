// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package bench

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/backend"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Mehrteilige Aufgaben (kind multi, spec/benchmark.md „Mixed task set“): Die
// Antwort enthält allen Code in Python-Blöcken und je Teil, der kein Code
// ist, eine Zeile „Answer <n>: <Wert>“. Jeder Teil wird für sich bewertet.

// partValue liest den Wert der letzten Zeile „Answer <n>: …“ (auch fett,
// als Liste oder Zitat formatiert); ok=false, wenn sie fehlt.
func partValue(answer string, n int) (string, bool) {
	re := regexp.MustCompile(fmt.Sprintf(`(?im)^[\s>*_\-]*(?:answer|antwort)\s*%d\s*\**\s*[:=]\s*(.*?)\s*$`, n))
	m := re.FindAllStringSubmatch(answer, -1)
	if len(m) == 0 {
		return "", false
	}
	v := strings.Trim(m[len(m)-1][1], "*_` ")
	return v, true
}

var firstNumberRe = regexp.MustCompile(`-?\d[\d,.]*`)

// parseNumber liest die erste Zahl eines Werts. Kommas gelten als
// Tausendertrennung, wenn sie Dreiergruppen trennen oder ein Punkt folgt,
// sonst als Dezimalkomma („22,1“).
func parseNumber(s string) (float64, bool) {
	m := firstNumberRe.FindString(s)
	if m == "" {
		return 0, false
	}
	m = strings.TrimRight(m, ".,")
	switch {
	case strings.Contains(m, ",") && strings.Contains(m, "."):
		m = strings.ReplaceAll(m, ",", "")
	case regexp.MustCompile(`^-?\d{1,3}(,\d{3})+$`).MatchString(m):
		m = strings.ReplaceAll(m, ",", "")
	default:
		m = strings.ReplaceAll(m, ",", ".")
	}
	v, err := strconv.ParseFloat(m, 64)
	return v, err == nil
}

// numberCorrect: relative Abweichung höchstens 1e-6, mit Tolerance absolut.
func numberCorrect(p Part, value string) bool {
	want, err := strconv.ParseFloat(p.Answer, 64)
	if err != nil {
		return false
	}
	got, ok := parseNumber(value)
	if !ok {
		return false
	}
	tol := p.Tolerance
	if tol == 0 {
		tol = 1e-6 * math.Max(1, math.Abs(want))
	}
	return math.Abs(got-want) <= tol
}

// answerLineInCodeRe: Zeilen „Answer <n>: …“, die kleine Modelle oft in den
// Code-Block schreiben; sie sind kein Python und gehören nicht zum Code.
var answerLineInCodeRe = regexp.MustCompile(`(?im)^[ \t#>*_\-]*(?:answer|antwort)[ \t]+\d+[ \t]*\**[ \t]*:.*$`)

// multiCode: alle Python-Blöcke der Antwort hintereinander, ohne Zeilen
// „Answer <n>: …“ und ohne Beispielsitzungen (Block beginnt mit „>>>“);
// ohne Block die ganze Antwort.
func multiCode(answer string) string {
	m := codeBlockRe.FindAllStringSubmatch(answer, -1)
	if len(m) == 0 {
		return answerLineInCodeRe.ReplaceAllString(answer, "")
	}
	blocks := make([]string, 0, len(m))
	for _, b := range m {
		if strings.HasPrefix(strings.TrimSpace(b[1]), ">>>") {
			continue // Aufruf im Interpreter, kein Python-Quelltext
		}
		blocks = append(blocks, answerLineInCodeRe.ReplaceAllString(b[1], ""))
	}
	return strings.Join(blocks, "\n\n")
}

// dataImageRe: Bild als data-URL in der Antwort (Markdown-Bild oder bloß).
var dataImageRe = regexp.MustCompile(`data:(image/(?:png|jpeg|webp|gif));base64,([A-Za-z0-9+/]+=*)`)

// answerImages: Bilder, die eine Antwort als data-URL enthält.
func answerImages(answer string) []protocol.Image {
	var out []protocol.Image
	for _, m := range dataImageRe.FindAllStringSubmatch(answer, -1) {
		if data, err := base64.StdEncoding.DecodeString(m[2]); err == nil && len(data) > 0 {
			out = append(out, protocol.Image{MIME: m[1], Data: data})
		}
	}
	return out
}

// judgeImage fragt das Bildmodell, ob das Bild die Kriterien erfüllt.
func judgeImage(ctx context.Context, j *Judge, img protocol.Image, criteria string) (bool, error) {
	if j == nil {
		return false, errors.New("kein judge für bildteile")
	}
	r, err := backend.New(j.URL, j.APIKey).Chat(ctx, backend.ChatRequest{Model: j.Model, MaxTokens: 4096,
		Messages: []protocol.ChatMessage{{Role: "user", Images: []protocol.Image{img},
			Content: "Does this image clearly show the following? " + criteria +
				"\nLook at the image itself only. Answer with exactly one word: YES or NO."}}})
	if err != nil {
		return false, err
	}
	m := yesNoRe.FindStringSubmatch(r.Content)
	return m != nil && strings.EqualFold(m[1], "yes"), nil
}

var yesNoRe = regexp.MustCompile(`(?i)\b(yes|no)\b`)

// GradeParts bewertet jeden Teil einer mehrteiligen Aufgabe. Bildteile
// bekommen der Reihe nach die Bilder der Antwort (erster Bildteil das erste
// Bild usw.) und werden von judge geprüft.
func GradeParts(ctx context.Context, t Task, answer string, judge *Judge) ([]bool, error) {
	out := make([]bool, len(t.Parts))
	code := multiCode(answer)
	imgs := answerImages(answer)
	nextImage := 0
	var firstErr error
	for i, p := range t.Parts {
		switch p.Kind {
		case PartCode:
			r, err := RunCode(ctx, Task{ID: t.ID, Kind: KindCode, EntryPoint: p.EntryPoint, Tests: p.Tests}, code, false)
			if err != nil && firstErr == nil {
				firstErr = err
			}
			out[i] = r == CodePassed
		case PartNumber:
			v, ok := partValue(answer, p.N)
			out[i] = ok && numberCorrect(p, v)
		case PartText:
			v, ok := partValue(answer, p.N)
			out[i] = ok && regexp.MustCompile(p.Pattern).MatchString(v)
		case PartImage:
			if nextImage >= len(imgs) {
				continue // kein Bild erzeugt
			}
			ok, err := judgeImage(ctx, judge, imgs[nextImage], p.Criteria)
			nextImage++
			if err != nil && firstErr == nil {
				firstErr = err
			}
			out[i] = ok
		}
	}
	return out, firstErr
}

// partKinds: Art jedes Teils, für den Bericht.
func partKinds(t Task) []string {
	out := make([]string, len(t.Parts))
	for i, p := range t.Parts {
		out[i] = p.Kind
	}
	return out
}
