// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package receipt erzeugt und speichert von beiden Seiten signierte Quittungen.
// Aus ihnen führt jeder Knoten seine Konten (gegenseitiger Kredit, internal/credit).
package receipt

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
)

type Receipt struct {
	TaskID           string    `json:"task_id"`
	SubtaskID        string    `json:"subtask_id"`
	Coordinator      string    `json:"coordinator"`
	Provider         string    `json:"provider"`
	Role             string    `json:"role"`
	AgentID          string    `json:"agent_id"`
	ModelFamily      string    `json:"model_family"`
	Status           string    `json:"status"`
	FinishedAt       time.Time `json:"finished_at"`
	DurationMs       int64     `json:"duration_ms"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	ResultDigest     string    `json:"result_digest"`
	CoordinatorSig   []byte    `json:"coordinator_sig,omitempty"`
	ProviderSig      []byte    `json:"provider_sig,omitempty"`
}

func (r *Receipt) signingBytes() []byte {
	c := *r
	c.CoordinatorSig, c.ProviderSig = nil, nil
	c.FinishedAt = c.FinishedAt.UTC()
	b, _ := json.Marshal(c)
	return append([]byte("swarmainet/receipt/v0.1\n"), b...)
}

func (r *Receipt) SignAsCoordinator(id *identity.Identity) error {
	if r.Coordinator != id.ID.String() {
		return errors.New("quittung: falscher koordinator")
	}
	sig, err := id.Sign(r.signingBytes())
	r.CoordinatorSig = sig
	return err
}

func (r *Receipt) SignAsProvider(id *identity.Identity) error {
	if r.Provider != id.ID.String() {
		return errors.New("quittung: falscher anbieter")
	}
	sig, err := id.Sign(r.signingBytes())
	r.ProviderSig = sig
	return err
}

// Verify prüft beide Signaturen.
func (r *Receipt) Verify() error {
	data := r.signingBytes()
	if err := identity.Verify(r.Coordinator, data, r.CoordinatorSig); err != nil {
		return fmt.Errorf("koordinator: %w", err)
	}
	if err := identity.Verify(r.Provider, data, r.ProviderSig); err != nil {
		return fmt.Errorf("anbieter: %w", err)
	}
	return nil
}

// Store ist ein append-only JSONL-Speicher; doppelte Teilaufträge werden
// ignoriert (idempotent, nichts wird doppelt abgerechnet).
type Store struct {
	mu   sync.Mutex
	path string
	seen map[string]bool
	all  []Receipt
	subs []func(Receipt)
}

// maxLine: längste Zeile, die OpenStore noch einliest; eine Quittung ist
// wenige hundert Byte groß.
const maxLine = 1 << 20

// OpenStore liest die Quittungen aus path. Es übernimmt nur vollständig
// signierte Quittungen, jede einmal; andere Zeilen werden mit ihrer
// Zeilennummer gemeldet und übersprungen. Ein unvollständiges Dateiende (etwa
// nach einem Absturz mitten im Schreiben) wird nach path+".damaged" gesichert
// und abgeschnitten, damit die nächste Quittung nicht daran hängt und mit ihm
// verloren geht.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, seen: make(map[string]bool)}
	if path == "" {
		return s, nil
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rd := bufio.NewReader(f)
	var off int64 // Anfang der aktuellen Zeile
	for n := 1; ; n++ {
		line, err := rd.ReadBytes('\n')
		if err == io.EOF {
			if len(line) > 0 {
				if err := s.repairTail(f, off, line, n); err != nil {
					return nil, err
				}
			}
			return s, nil
		}
		if err != nil {
			return nil, err
		}
		off += int64(len(line))
		s.load(line, n)
	}
}

// load übernimmt eine Zeile der Datei, wenn sie eine gültige, noch nicht
// bekannte Quittung enthält.
func (s *Store) load(line []byte, n int) bool {
	if len(bytes.TrimSpace(line)) == 0 {
		return false
	}
	var r Receipt
	reason := ""
	if len(line) > maxLine {
		reason = "zeile zu lang"
	} else if err := json.Unmarshal(line, &r); err != nil {
		reason = "kein gültiges json"
	} else if err := r.Verify(); err != nil {
		reason = "signatur ungültig: " + err.Error()
	} else if s.seen[key(&r)] {
		reason = "doppelt"
	}
	if reason != "" {
		slog.Warn("quittungen: zeile übersprungen", "datei", s.path, "zeile", n, "grund", reason)
		return false
	}
	s.seen[key(&r)] = true
	s.all = append(s.all, r)
	return true
}

// repairTail behandelt ein Dateiende ohne Zeilenumbruch: Ist es eine gültige
// Quittung, fehlt nur der Umbruch; sonst wird es gesichert und abgeschnitten.
func (s *Store) repairTail(f *os.File, off int64, tail []byte, n int) error {
	if s.load(tail, n) {
		_, err := f.WriteAt([]byte{'\n'}, off+int64(len(tail)))
		return err
	}
	if len(bytes.TrimSpace(tail)) > 0 {
		bak, err := os.OpenFile(s.path+".damaged", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("quittungen: beschädigtes dateiende nicht gesichert: %w", err)
		}
		_, err = bak.Write(append(append([]byte(nil), tail...), '\n'))
		if cerr := bak.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("quittungen: beschädigtes dateiende nicht gesichert: %w", err)
		}
		slog.Warn("quittungen: unvollständiges dateiende abgeschnitten", "datei", s.path, "zeile", n,
			"bytes", len(tail), "gesichert_in", s.path+".damaged")
	}
	if err := f.Truncate(off); err != nil {
		return fmt.Errorf("quittungen: beschädigtes dateiende nicht abgeschnitten: %w", err)
	}
	return nil
}

func key(r *Receipt) string { return r.TaskID + "/" + r.SubtaskID + "/" + r.Provider }

// Add speichert eine vollständig signierte Quittung.
func (s *Store) Add(r Receipt) error {
	if err := r.Verify(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[key(&r)] {
		return nil
	}
	if s.path != "" {
		if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		line, _ := json.Marshal(r)
		st, serr := f.Stat()
		_, err = f.Write(append(line, '\n'))
		if err != nil && serr == nil {
			// Keine halbe Zeile stehen lassen, an die die nächste anschließt;
			// gelingt das nicht, repariert OpenStore beim nächsten Start.
			_ = f.Truncate(st.Size())
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	s.seen[key(&r)] = true
	s.all = append(s.all, r)
	for _, f := range s.subs {
		f(r)
	}
	return nil
}

// Subscribe ruft f für jede gespeicherte Quittung auf, erst für alle
// vorhandenen, dann für jede neue (gegenseitiger Kredit, internal/credit).
// f darf den Store nicht selbst benutzen.
func (s *Store) Subscribe(f func(Receipt)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.all {
		f(r)
	}
	s.subs = append(s.subs, f)
}

// All liefert eine Kopie aller gespeicherten Quittungen.
func (s *Store) All() []Receipt {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Receipt(nil), s.all...)
}

func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.all)
}

// Summary: geleistete und empfangene Arbeit pro Peer (Grundlage für den Kredit ab Phase 4).
type Summary struct {
	Given    int `json:"given"`    // ich war Anbieter
	Received int `json:"received"` // ich war Koordinator
}

func (s *Store) Summary(self string) map[string]Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Summary{}
	for _, r := range s.all {
		switch self {
		case r.Provider:
			v := out[r.Coordinator]
			v.Given++
			out[r.Coordinator] = v
		case r.Coordinator:
			v := out[r.Provider]
			v.Received++
			out[r.Provider] = v
		}
	}
	return out
}
