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
	"slices"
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
	// Kind: Art der Quittung; "relay" für Relay-Quittungen (spec/credit.md
	// § 6.2), leer für Teilaufträge. Quittungen ohne das Feld werden wie
	// bisher signiert, ältere Knoten prüfen Auftragsquittungen also weiter.
	Kind string `json:"kind,omitempty"`
	// RelaySeconds: Zeit der Reservierung im Zeitraum der Quittung, nur bei
	// Relay-Quittungen (spec/credit.md § 6.2).
	RelaySeconds int64 `json:"relay_seconds,omitempty"`
	// Circuits: vermittelte Verbindungen im Zeitraum, nur bei Relay-Quittungen.
	Circuits       int    `json:"circuits,omitempty"`
	CoordinatorSig []byte `json:"coordinator_sig,omitempty"`
	ProviderSig    []byte `json:"provider_sig,omitempty"`

	// relaySeq: laufende Nummer beim Kunden; hält die Speicherschlüssel
	// auseinander, ohne die SignaturBytes älterer Knoten zu verändern.
	relaySeq uint64 `json:"-"`
}

// SetRelaySeq: Nummer des Zeitraums beim Kunden (spec/credit.md § 6.2). Sie
// gehört nicht zur Signatur und hält die Speicherschlüssel auseinander.
func (r *Receipt) SetRelaySeq(n uint64) { r.relaySeq = n }

// KindRelay: Wert von Kind für Relay-Quittungen (spec/protocol-v0.1.md § 4.4).
const KindRelay = "relay"

// Relay: ist es eine Relay-Quittung? Maßgeblich ist nur das Feld Kind.
func (r *Receipt) Relay() bool { return r.Kind == KindRelay }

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

// Own: eigene Aufzeichnung eines Anbieters, ohne Signatur des
// Koordinators. Er bucht so Arbeit, für die keine gegengezeichnete Quittung
// kam (spec/credit.md § 8); für Clearing (§ 7) zählt sie nicht.
func (r *Receipt) Own() bool { return len(r.CoordinatorSig) == 0 }

// VerifyOwn prüft eine eigene Aufzeichnung: nur die Signatur des Anbieters.
func (r *Receipt) VerifyOwn() error {
	if !r.Own() {
		return errors.New("quittung: keine eigene aufzeichnung")
	}
	if err := identity.Verify(r.Provider, r.signingBytes(), r.ProviderSig); err != nil {
		return fmt.Errorf("anbieter: %w", err)
	}
	return nil
}

// valid: gegengezeichnete Quittung oder eigene Aufzeichnung.
func (r *Receipt) valid() error {
	if r.Own() {
		return r.VerifyOwn()
	}
	return r.Verify()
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

// Store ist ein JSONL-Speicher, an den neue Quittungen angehängt werden;
// doppelte Teilaufträge werden ignoriert (idempotent, nichts wird doppelt
// abgerechnet). Mit Retention fallen alte Quittungen weg (spec/credit.md § 3).
type Store struct {
	mu     sync.Mutex
	path   string
	keep   Retention
	now    func() time.Time
	pruned time.Time // letzte Durchsicht nach Retention
	seen   map[string]bool
	all    []Receipt // in der Reihenfolge der Datei, die älteste zuerst
	subs   []func(Receipt)

	skipped int      // beim Einlesen übersprungene Zeilen
	damaged [][]byte // davon ungültige, die nach path+".damaged" gehen
}

// Retention begrenzt, was der Speicher behält. Der Kredit verblasst mit
// credit.half_life_d, alte Quittungen tragen kaum noch etwas bei.
type Retention struct {
	MaxAge   time.Duration // Quittungen mit älterem FinishedAt fallen weg; 0: ohne Altersgrenze
	MaxCount int           // darüber fallen die ältesten weg; 0: ohne Höchstzahl
}

// pruneEvery: so oft sieht ein laufender Knoten nach abgelaufenen Quittungen.
const pruneEvery = 24 * time.Hour

// maxLine: längste Zeile, die OpenStore noch einliest; eine Quittung ist
// wenige hundert Byte groß.
const maxLine = 1 << 20

// OpenStore liest die Quittungen aus path. Es übernimmt nur vollständig
// signierte Quittungen, jede einmal; andere Zeilen werden mit ihrer
// Zeilennummer gemeldet und übersprungen. Ein unvollständiges Dateiende (etwa
// nach einem Absturz mitten im Schreiben) wird nach path+".damaged" gesichert
// und abgeschnitten, damit die nächste Quittung nicht daran hängt und mit ihm
// verloren geht.
func OpenStore(path string) (*Store, error) { return OpenStoreWith(path, Retention{}) }

// OpenStoreWith wie OpenStore, und es behält nur, was keep zulässt. Fällt
// dabei etwas weg oder wurden Zeilen übersprungen, wird die Datei neu
// geschrieben.
func OpenStoreWith(path string, keep Retention) (*Store, error) {
	s := &Store{path: path, keep: keep, now: time.Now, seen: make(map[string]bool)}
	if path == "" {
		return s, nil
	}
	found, err := s.read()
	if err != nil || !found {
		return s, err
	}
	if len(s.damaged) > 0 {
		if err := s.backup(s.damaged...); err != nil {
			return nil, err
		}
	}
	dropped := s.prune(s.now())
	if dropped > 0 || s.skipped > 0 {
		if err := s.rewrite(); err != nil {
			return nil, fmt.Errorf("quittungen: datei nicht neu geschrieben: %w", err)
		}
		slog.Info("quittungen aufgeräumt", "datei", path, "behalten", len(s.all), "abgelaufen", dropped, "übersprungen", s.skipped)
	}
	s.skipped, s.damaged = 0, nil
	return s, nil
}

// read liest die Datei ein und repariert ein unvollständiges Ende; false:
// keine Datei.
func (s *Store) read() (bool, error) {
	f, err := os.OpenFile(s.path, os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	rd := bufio.NewReader(f)
	var off int64 // Anfang der aktuellen Zeile
	for n := 1; ; n++ {
		line, err := rd.ReadBytes('\n')
		if err == io.EOF {
			if len(line) > 0 {
				if err := s.repairTail(f, off, line, n); err != nil {
					return true, err
				}
			}
			return true, nil
		}
		if err != nil {
			return true, err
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
	} else if err := r.valid(); err != nil {
		reason = "signatur ungültig: " + err.Error()
	} else if s.seen[key(&r)] {
		reason = "doppelt"
	}
	if reason != "" {
		slog.Warn("quittungen: zeile übersprungen", "datei", s.path, "zeile", n, "grund", reason)
		s.skipped++
		if reason != "doppelt" {
			s.damaged = append(s.damaged, bytes.TrimRight(line, "\r\n"))
		}
		return false
	}
	s.seen[key(&r)] = true
	s.all = append(s.all, r)
	return true
}

// repairTail behandelt ein Dateiende ohne Zeilenumbruch: Ist es eine gültige
// Quittung, fehlt nur der Umbruch; sonst wird es gesichert und abgeschnitten.
func (s *Store) repairTail(f *os.File, off int64, tail []byte, n int) error {
	skipped, damaged := s.skipped, len(s.damaged)
	if s.load(tail, n) {
		_, err := f.WriteAt([]byte{'\n'}, off+int64(len(tail)))
		return err
	}
	// Das Ende wird gleich gesichert und abgeschnitten, nicht später mit den
	// übrigen übersprungenen Zeilen.
	s.skipped, s.damaged = skipped, s.damaged[:damaged]
	if len(bytes.TrimSpace(tail)) > 0 {
		if err := s.backup(tail); err != nil {
			return err
		}
		slog.Warn("quittungen: unvollständiges dateiende abgeschnitten", "datei", s.path, "zeile", n,
			"bytes", len(tail), "gesichert_in", s.path+".damaged")
	}
	if err := f.Truncate(off); err != nil {
		return fmt.Errorf("quittungen: beschädigtes dateiende nicht abgeschnitten: %w", err)
	}
	return nil
}

// backup hängt unbrauchbare Zeilen an path+".damaged" an.
func (s *Store) backup(lines ...[]byte) error {
	bak, err := os.OpenFile(s.path+".damaged", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("quittungen: beschädigte zeilen nicht gesichert: %w", err)
	}
	w := bufio.NewWriter(bak)
	for _, l := range lines {
		w.Write(l)
		w.WriteByte('\n')
	}
	err = w.Flush()
	if cerr := bak.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("quittungen: beschädigte zeilen nicht gesichert: %w", err)
	}
	return nil
}

// expired: Die Quittung ist älter, als keep zulässt.
func (s *Store) expired(r *Receipt, now time.Time) bool {
	return s.keep.MaxAge > 0 && !r.FinishedAt.IsZero() && r.FinishedAt.Before(now.Add(-s.keep.MaxAge))
}

// prune entfernt aus dem Speicher (nicht aus der Datei), was keep nicht
// zulässt, und liefert die Zahl der entfernten Quittungen. Der Kredit
// behält sie bis zum nächsten Start; ihr Gewicht ist dann ohnehin gering.
func (s *Store) prune(now time.Time) int {
	s.pruned = now
	before := len(s.all)
	all := s.all
	if s.keep.MaxAge > 0 {
		all = slices.DeleteFunc(all, func(r Receipt) bool { return s.expired(&r, now) })
	}
	if s.keep.MaxCount > 0 && len(all) > s.keep.MaxCount {
		all = all[len(all)-s.keep.MaxCount:] // die ältesten stehen vorn
	}
	dropped := before - len(all)
	if dropped == 0 {
		return 0
	}
	s.all = slices.Clone(all) // gibt den Speicher der entfernten frei
	s.seen = make(map[string]bool, len(s.all))
	for i := range s.all {
		s.seen[key(&s.all[i])] = true
	}
	return dropped
}

// rewrite schreibt alle behaltenen Quittungen atomar in die Datei.
func (s *Store) rewrite() error {
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".receipts-*.tmp") // Rechte 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // nach dem Umbenennen ohne Wirkung
	w := bufio.NewWriter(tmp)
	for i := range s.all {
		line, _ := json.Marshal(&s.all[i])
		w.Write(line)
		w.WriteByte('\n')
	}
	err = w.Flush()
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

// maybePrune: im Betrieb nach jeder neuen Quittung. Neu geschrieben wird
// erst, wenn die Höchstzahl um ein Zehntel überschritten ist oder einmal am
// Tag, damit nicht jede Quittung die ganze Datei kostet.
func (s *Store) maybePrune() {
	now := s.now()
	over := s.keep.MaxCount > 0 && len(s.all) > s.keep.MaxCount+max(1, s.keep.MaxCount/10)
	due := s.keep.MaxAge > 0 && now.Sub(s.pruned) >= pruneEvery
	if !over && !due {
		return
	}
	dropped := s.prune(now)
	if dropped == 0 || s.path == "" {
		return
	}
	if err := s.rewrite(); err != nil {
		// Die Datei behält dann mehr; der nächste Start räumt auf.
		slog.Warn("quittungen: datei nicht neu geschrieben", "datei", s.path, "err", err)
		return
	}
	slog.Info("quittungen aufgeräumt", "datei", s.path, "behalten", len(s.all), "entfernt", dropped)
}

// key: Speicherschlüssel. Bei Relay-Quittungen gehört der Client hinzu: Zwei
// Kunden können in derselben Sekunde denselben Zeitraum quittieren
// (spec/credit.md § 6.2).
func key(r *Receipt) string {
	if r.Relay() {
		// Die Nummer des Zeitraums stammt vom Kunden und hält die Schlüssel
		// auseinander, ohne die Signaturbytes zu verändern.
		return fmt.Sprintf("%s/%s/%s/%s/%d", r.TaskID, r.SubtaskID, r.Provider, r.Coordinator, r.relaySeq)
	}
	return r.TaskID + "/" + r.SubtaskID + "/" + r.Provider
}

// Add speichert eine vollständig signierte Quittung.
func (s *Store) Add(r Receipt) error {
	if err := r.Verify(); err != nil {
		return err
	}
	return s.add(r)
}

// AddOwn speichert eine eigene Aufzeichnung des Anbieters (Receipt.Own).
// Gibt es zum Teilauftrag schon eine Quittung, bleibt es bei ihr.
func (s *Store) AddOwn(r Receipt) error {
	if err := r.VerifyOwn(); err != nil {
		return err
	}
	return s.add(r)
}

func (s *Store) add(r Receipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[key(&r)] {
		return nil
	}
	if s.expired(&r, s.now()) {
		return nil // fiele beim nächsten Aufräumen gleich wieder weg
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
	s.maybePrune()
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

// CountOwn: wie viele davon eigene Aufzeichnungen sind (Receipt.Own).
func (s *Store) CountOwn() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for i := range s.all {
		if s.all[i].Own() {
			n++
		}
	}
	return n
}

// Summary: geleistete und empfangene Arbeit pro Peer (Grundlage für den Kredit ab Phase 4).
type Summary struct {
	Given    int `json:"given"`    // ich war Anbieter
	Received int `json:"received"` // ich war Koordinator
	Own      int `json:"own"`      // von Given eigene Aufzeichnungen ohne Quittung des Peers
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
			if r.Own() {
				v.Own++
			}
			out[r.Coordinator] = v
		case r.Coordinator:
			v := out[r.Provider]
			v.Received++
			out[r.Provider] = v
		}
	}
	return out
}
