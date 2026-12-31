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
func signed(t *testing.T, sub string) Receipt { return signedAt(t, sub, time.Now()) }

// signedAt wie signed, abgeschlossen zur Zeit at.
func signedAt(t *testing.T, sub string, at time.Time) Receipt {
	t.Helper()
	coord, _ := identity.New()
	prov, _ := identity.New()
	r := Receipt{TaskID: "t", SubtaskID: sub, Coordinator: coord.ID.String(), Provider: prov.ID.String(),
		Status: "ok", FinishedAt: at.UTC().Truncate(time.Millisecond), DurationMs: 1200, PromptTokens: 10, CompletionTokens: 20}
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
	// Die Datei ist bereinigt, die ungültigen Zeilen sind gesichert.
	if n := lines(t, path); n != 1 {
		t.Fatalf("datei hat %d zeilen, erwartet 1", n)
	}
	if bak, _ := os.ReadFile(path + ".damaged"); !strings.Contains(string(bak), "kein json") || !strings.Contains(string(bak), "99999") {
		t.Fatalf("ungültige zeilen nicht gesichert: %q", bak)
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

func lines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// Beim Start fallen abgelaufene Quittungen weg, auch aus der Datei, und
// erreichen den Kredit nicht mehr (Prüfprotokoll B1).
func TestStoreRetentionAgeOnOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, _ := OpenStore(path)
	now := time.Now()
	for i, age := range []time.Duration{800, 400, 10, 0} {
		if err := s.Add(signedAt(t, fmt.Sprint(i), now.Add(-age*24*time.Hour))); err != nil {
			t.Fatal(err)
		}
	}
	s, err := OpenStoreWith(path, Retention{MaxAge: 720 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	s.Subscribe(func(r Receipt) { got = append(got, r.SubtaskID) })
	if strings.Join(got, ",") != "1,2,3" {
		t.Fatalf("behalten: %v, erwartet 1,2,3", got)
	}
	if n := lines(t, path); n != 3 {
		t.Fatalf("datei hat %d zeilen, erwartet 3", n)
	}
	// Eine schon abgelaufene Quittung wird gar nicht erst gespeichert.
	if err := s.Add(signedAt(t, "alt", now.Add(-1000*24*time.Hour))); err != nil || s.Count() != 3 {
		t.Fatalf("abgelaufene quittung gespeichert: %v count=%d", err, s.Count())
	}
}

// Über der Höchstzahl fallen die ältesten weg; im Betrieb erst, wenn sie um
// ein Zehntel überschritten ist, damit nicht jede Quittung die Datei neu
// schreibt.
func TestStoreRetentionCount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, err := OpenStoreWith(path, Retention{MaxCount: 20})
	if err != nil {
		t.Fatal(err)
	}
	var dropped []string
	s.SubscribeDropped(func(rs []Receipt) {
		for _, r := range rs {
			dropped = append(dropped, r.SubtaskID)
		}
	})
	for i := range 22 {
		if err := s.Add(signed(t, fmt.Sprint(i))); err != nil {
			t.Fatal(err)
		}
	}
	if s.Count() != 22 || lines(t, path) != 22 {
		t.Fatalf("vor der schwelle: count=%d zeilen=%d, erwartet 22", s.Count(), lines(t, path))
	}
	if err := s.Add(signed(t, "22")); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 20 || lines(t, path) != 20 {
		t.Fatalf("nach der schwelle: count=%d zeilen=%d, erwartet 20", s.Count(), lines(t, path))
	}
	if strings.Join(dropped, ",") != "0,1,2" {
		t.Fatalf("als entfernt gemeldet: %v", dropped)
	}
	if all := s.All(); all[0].SubtaskID != "3" || all[19].SubtaskID != "22" {
		t.Fatalf("falsche quittungen behalten: %s … %s", all[0].SubtaskID, all[19].SubtaskID)
	}
	// Nach dem Aufräumen gehen neue Quittungen weiter in die Datei.
	if err := s.Add(signed(t, "23")); err != nil {
		t.Fatal(err)
	}
	s, _ = OpenStoreWith(path, Retention{MaxCount: 10})
	if all := s.All(); len(all) != 10 || all[0].SubtaskID != "14" || all[9].SubtaskID != "23" {
		t.Fatalf("nach neustart mit 10: %d quittungen", len(all))
	}
	if n := lines(t, path); n != 10 {
		t.Fatalf("datei hat %d zeilen, erwartet 10", n)
	}
}

// Ein laufender Knoten sieht einmal am Tag nach abgelaufenen Quittungen.
func TestStoreRetentionAgeWhileRunning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, err := OpenStoreWith(path, Retention{MaxAge: 30 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	s.now = func() time.Time { return clock }
	if err := s.Add(signedAt(t, "a", clock)); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(31 * 24 * time.Hour)
	if err := s.Add(signedAt(t, "b", clock)); err != nil {
		t.Fatal(err)
	}
	if all := s.All(); len(all) != 1 || all[0].SubtaskID != "b" || lines(t, path) != 1 {
		t.Fatalf("nach 31 tagen: %d quittungen, %d zeilen", len(all), lines(t, path))
	}
	// Dieselbe Quittung später noch einmal: abgelaufen, also nicht gespeichert.
	r := signedAt(t, "c", clock.Add(-40*24*time.Hour))
	if err := s.Add(r); err != nil || s.Count() != 1 {
		t.Fatalf("abgelaufene quittung gespeichert: %v count=%d", err, s.Count())
	}
}

// Ohne Grenzen und ohne übersprungene Zeilen bleibt die Datei unberührt.
func TestStoreOpenLeavesCleanFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, _ := OpenStore(path)
	for i := range 3 {
		if err := s.Add(signed(t, fmt.Sprint(i))); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := os.Stat(path)
	if _, err := OpenStoreWith(path, Retention{MaxAge: time.Hour, MaxCount: 10}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) {
		t.Fatal("saubere datei neu geschrieben")
	}
}

// ownRecord: nur vom Anbieter signiert, wie sie ein Anbieter ohne
// gegengezeichnete Quittung speichert.
func ownRecord(t *testing.T, prov *identity.Identity, sub string) Receipt {
	t.Helper()
	coord, _ := identity.New()
	r := Receipt{TaskID: "t", SubtaskID: sub, Coordinator: coord.ID.String(), Provider: prov.ID.String(),
		Status: "ok", FinishedAt: time.Now().UTC().Truncate(time.Millisecond), CompletionTokens: 500}
	if err := r.SignAsProvider(prov); err != nil {
		t.Fatal(err)
	}
	return r
}

// Eigene Aufzeichnungen des Anbieters (spec/credit.md § 8): nur mit seiner
// Signatur, überdauern einen Neustart und verdrängen keine Quittung.
func TestStoreOwnRecords(t *testing.T) {
	prov, _ := identity.New()
	path := filepath.Join(t.TempDir(), "receipts.jsonl")
	s, _ := OpenStore(path)

	own := ownRecord(t, prov, "a")
	if !own.Own() {
		t.Fatal("eigene aufzeichnung nicht erkannt")
	}
	if err := s.Add(own); err == nil {
		t.Fatal("Add nimmt eine quittung ohne signatur des koordinators an")
	}
	if err := s.AddOwn(own); err != nil {
		t.Fatal(err)
	}
	// Manipuliert oder mit fremder Signatur: abgelehnt.
	bad := ownRecord(t, prov, "b")
	bad.CompletionTokens = 99999
	if err := s.AddOwn(bad); err == nil {
		t.Fatal("manipulierte eigene aufzeichnung angenommen")
	}
	other, _ := identity.New()
	forged := ownRecord(t, prov, "c")
	forged.ProviderSig, _ = other.Sign(forged.signingBytes())
	if err := s.AddOwn(forged); err == nil {
		t.Fatal("eigene aufzeichnung mit fremder signatur angenommen")
	}
	// Eine gegengezeichnete Quittung ist keine eigene Aufzeichnung.
	if err := s.AddOwn(signed(t, "d")); err == nil {
		t.Fatal("AddOwn nimmt eine gegengezeichnete quittung an")
	}
	// Zum selben Teilauftrag gilt, was zuerst da war.
	if err := s.AddOwn(own); err != nil || s.Count() != 1 {
		t.Fatalf("doppelt: %v count=%d", err, s.Count())
	}

	s2, got := reopen(t, path)
	if s2.Count() != 1 || len(got) != 1 || !got[0].Own() || got[0].CompletionTokens != 500 {
		t.Fatalf("nach neustart: count=%d %+v", s2.Count(), got)
	}
	// Mit manipulierter Zeile in der Datei: übersprungen.
	line, _ := json.Marshal(bad)
	appendRaw(t, path, string(line)+"\n")
	if s3, _ := reopen(t, path); s3.Count() != 1 {
		t.Fatalf("manipulierte eigene aufzeichnung geladen: count=%d", s3.Count())
	}
}
