// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

func TestCheckSkillsWarns(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)
	checkSkills([]config.Backend{{Name: "b", Models: []config.Model{
		{Name: "gut", Skills: []string{"general", "code"}, Strengths: map[string]int{"code.go": 3}},
		{Name: "recht", Skills: []string{"domain.laws"}, Strengths: map[string]int{"domain.beekeeping": 5}},
	}}})
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "level=WARN") || !strings.Contains(lines[0], "domain.law") ||
		!strings.Contains(lines[1], "level=INFO") || !strings.Contains(lines[1], "feld=strengths") {
		t.Errorf("unerwartete meldungen:\n%s", buf.String())
	}
}
