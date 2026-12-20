// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package receipt

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
)

func TestTwoSidedReceipt(t *testing.T) {
	coord, _ := identity.New()
	prov, _ := identity.New()
	r := Receipt{TaskID: "t", SubtaskID: "s", Coordinator: coord.ID.String(), Provider: prov.ID.String(),
		Status: "ok", FinishedAt: time.Now(), DurationMs: 1200}
	if err := r.SignAsCoordinator(coord); err != nil {
		t.Fatal(err)
	}
	if r.Verify() == nil {
		t.Fatal("einseitig signierte quittung gilt als gültig")
	}
	if err := r.SignAsProvider(prov); err != nil {
		t.Fatal(err)
	}
	if err := r.Verify(); err != nil {
		t.Fatal(err)
	}
	tampered := r
	tampered.DurationMs = 99999
	if tampered.Verify() == nil {
		t.Fatal("manipulierte quittung akzeptiert")
	}

	path := t.TempDir() + "/receipts.jsonl"
	s, _ := OpenStore(path)
	if err := s.Add(r); err != nil {
		t.Fatal(err)
	}
	_ = s.Add(r) // doppelt
	s2, err := OpenStore(path)
	if err != nil || s2.Count() != 1 {
		t.Fatalf("store nach neustart: %v count=%d", err, s2.Count())
	}
	if sum := s2.Summary(prov.ID.String()); sum[coord.ID.String()].Given != 1 {
		t.Fatalf("summary: %+v", sum)
	}
}

// signed: eine von beiden Seiten signierte Quittung für den Teilauftrag sub.
func signed(t *testing.T, sub string) Receipt {
	t.Helper()
	coord, _ := identity.New()
	prov, _ := identity.New()
	r := Receipt{TaskID: "t", SubtaskID: sub, Coordinator: coord.ID.String(), Provider: prov.ID.String(),
		Status: "ok", FinishedAt: time.Now(), DurationMs: 1200, PromptTokens: 10, CompletionTokens: 20}
	if err := r.SignAsCoordinator(coord); err != nil {
		t.Fatal(err)
	}
	if err := r.SignAsProvider(prov); err != nil {
		t.Fatal(err)
	}
	return r
}

func appendRaw(t *testing.T, path, data string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(data); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// reopen öffnet den Speicher neu und zählt, was Subscribe übergibt.
func reopen(t *testing.T, path string) (*Store, []Receipt) {
	t.Helper()
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []Receipt
	s.Subscribe(func(r Receipt) { got = append(got, r) })
	return s, got
}

// Ein unvollständiges Dateiende (Absturz mitten im Schreiben) darf die
// nächste Quittung nicht mitreißen (Prüfprotokoll 7.1).
func TestStoreTruncatedTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, _ := OpenStore(path)
	if err := s.Add(signed(t, "a")); err != nil {
		t.Fatal(err)
	}
	appendRaw(t, path, `{"task_id":"t","subt`)
	s, _ = reopen(t, path)
	if err := s.Add(signed(t, "b")); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 {
		t.Fatalf("vor neustart: count=%d", s.Count())
	}
	s, got := reopen(t, path)
	if s.Count() != 2 || len(got) != 2 {
		t.Fatalf("nach neustart: count=%d subscribe=%d, erwartet 2", s.Count(), len(got))
	}
	bak, err := os.ReadFile(path + ".damaged")
	if err != nil || !strings.Contains(string(bak), `"subt`) {
		t.Fatalf("beschädigtes ende nicht gesichert: %v %q", err, bak)
	}
}

// Fehlt nur der letzte Zeilenumbruch, bleibt die Quittung erhalten.
func TestStoreMissingFinalNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	line, _ := json.Marshal(signed(t, "a"))
	if err := os.WriteFile(path, line, 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := reopen(t, path)
	if err := s.Add(signed(t, "b")); err != nil {
		t.Fatal(err)
	}
	if s, _ := reopen(t, path); s.Count() != 2 {
		t.Fatalf("count=%d, erwartet 2", s.Count())
	}
	if _, err := os.Stat(path + ".damaged"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("gültiges dateiende als beschädigt gesichert: %v", err)
	}
}

// Doppelte Zeilen und ungültige Einträge in der Datei zählen nicht und
// erreichen den Kredit nicht.
func TestStoreSkipsInvalidLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, _ := OpenStore(path)
	r := signed(t, "a")
	if err := s.Add(r); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(path)
	tampered := r
	tampered.CompletionTokens = 99999
	bad, _ := json.Marshal(tampered)
	appendRaw(t, path, string(first)+"{}\n"+string(bad)+"\nkein json\n\n")

	s, got := reopen(t, path)
	if s.Count() != 1 || len(got) != 1 || got[0].SubtaskID != "a" {
		t.Fatalf("count=%d subscribe=%d, erwartet 1", s.Count(), len(got))
	}
	// Die übersprungenen Zeilen behindern weitere Quittungen nicht.
	if err := s.Add(signed(t, "b")); err != nil {
		t.Fatal(err)
	}
	if s, _ := reopen(t, path); s.Count() != 2 {
		t.Fatalf("nach weiterer quittung: count=%d, erwartet 2", s.Count())
	}
}

// Anzahl und Summen bleiben über mehrere Neustarts gleich.
func TestStoreStableAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, _ := OpenStore(path)
	for i := range 50 {
		if err := s.Add(signed(t, fmt.Sprint(i))); err != nil {
			t.Fatal(err)
		}
	}
	want := s.All()
	for range 3 {
		s2, got := reopen(t, path)
		if s2.Count() != len(want) || len(got) != len(want) {
			t.Fatalf("count=%d subscribe=%d, erwartet %d", s2.Count(), len(got), len(want))
		}
		for i := range want {
			if got[i].SubtaskID != want[i].SubtaskID || !got[i].FinishedAt.Equal(want[i].FinishedAt) {
				t.Fatalf("quittung %d nach neustart verändert", i)
			}
		}
	}
}
