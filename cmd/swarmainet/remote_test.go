// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/remote"
)

// TestClientCommand: anlegen zeigt den Schlüssel einmal, list zeigt ihn nie,
// revoke entfernt den Client (spec/remote-access.md § 4.5).
func TestClientCommand(t *testing.T) {
	path := initAt(t, false)
	var out bytes.Buffer
	if err := cmdClient([]string{"add", "-config", path, "-privacy", "local", "-parallel", "2", "agent-1"}, "", &out); err != nil {
		t.Fatal(err)
	}
	key := regexp.MustCompile(`sk-swarm-[A-Za-z0-9_-]{43}`).FindString(out.String())
	if key == "" || !strings.Contains(out.String(), "remote.enabled ist aus") {
		t.Fatalf("ausgabe:\n%s", out.String())
	}
	cfg := loadCfg(t, path)
	cs, err := remote.LoadClients(cfg.Node.DataDir)
	if err != nil || len(cs) != 1 || cs[0].Privacy != "local" || cs[0].MaxParallel != 2 || cs[0].KeyHash != remote.HashKey(key) {
		t.Fatalf("clients %+v %v", cs, err)
	}
	out.Reset()
	if err := cmdClient([]string{"list", "-config", path}, "", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "agent-1") || strings.Contains(out.String(), key) {
		t.Fatalf("list:\n%s", out.String())
	}
	if err := cmdClient([]string{"add", "-config", path, "agent-1"}, "", &out); err == nil {
		t.Fatal("doppelter name angenommen")
	}
	if err := cmdClient([]string{"revoke", "-config", path, "agent-1"}, "", &out); err != nil {
		t.Fatal(err)
	}
	if cs, _ := remote.LoadClients(cfg.Node.DataDir); len(cs) != 0 {
		t.Fatalf("nach revoke: %+v", cs)
	}
	if err := cmdClient([]string{"unsinn"}, path, &out); err == nil {
		t.Fatal("unbekannter unterbefehl angenommen")
	}
}
