// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// BonusKind: Anlass eines Bonus (spec/credit.md § 6.1).
type BonusKind string

const (
	BonusQuality  BonusKind = "quality"  // objektiv geprüft oder ok eines bewährten Prüfers
	BonusRarity   BonusKind = "rarity"   // seltene Fähigkeit, bewertet, ohne negatives Signal
	BonusVerifier BonusKind = "verifier" // Prüferurteil objektiv bestätigt
	BonusFailed   BonusKind = "failed"   // objektive Prüfung nicht bestanden
)

// bonusFactor: Faktor je Anlass.
var bonusFactor = map[BonusKind]float64{BonusQuality: 1.5, BonusRarity: 1.5, BonusVerifier: 1.5, BonusFailed: 0.5}

// Grenzen des Produkts aller Faktoren einer Quittung (§ 6.1.2).
const (
	minFactor = 0.5
	maxFactor = 2.0
	// pendingMax: so viele Signale ohne Quittung merkt sich das Journal
	// höchstens (eigene Agenten haben nie eine; ältere werden vergessen).
	pendingMax = 2000
	// pendingAge: so lange bleibt ein Signal ohne Quittung beim Aufräumen im
	// Journal; danach kommt keine mehr.
	pendingAge = 24 * time.Hour
)

// BonusFile: Journal der Boni im Datenverzeichnis, neben den Quittungen.
const BonusFile = "credit-bonus.jsonl"

type bonusLine struct {
	Subtask string    `json:"subtask_id"`
	Kind    BonusKind `json:"kind"`
	At      time.Time `json:"at"` // Zeit des Signals, nur zur Nachvollziehbarkeit
}

// receiptInfo: was ein Bonus von seiner Quittung braucht.
type receiptInfo struct {
	coordinator, provider string
	units                 float64
	at                    time.Time
}

type bonusState struct {
	kinds  []BonusKind
	factor float64
}

// Bonuses führt das Journal der Boni und bucht sie ins Konto
// (spec/credit.md § 6.1). Signale beziehen sich auf einen Teilauftrag; kommt
// eines vor seiner Quittung, wartet es auf sie.
type Bonuses struct {
	l    *Ledger
	path string
	self func(coordinator string) bool // eigene Identität: nur eigene Aufträge
	now  func() time.Time

	mu       sync.Mutex
	receipts map[string]receiptInfo // Teilauftrag → Quittung
	state    map[string]*bonusState
	pending  map[string][]BonusKind
	order    []string // Reihenfolge der wartenden Teilaufträge
	totals   map[BonusKind]int
}

// OpenBonuses lädt das Journal aus dir. self erkennt die eigenen Identitäten
// (Koordinator der Quittung); Boni gibt es nur auf eigene Aufträge.
func OpenBonuses(dir string, l *Ledger, self func(coordinator string) bool) (*Bonuses, error) {
	b := &Bonuses{l: l, self: self, now: time.Now, receipts: map[string]receiptInfo{}, state: map[string]*bonusState{},
		pending: map[string][]BonusKind{}, totals: map[BonusKind]int{}}
	if dir == "" {
		return b, nil
	}
	b.path = filepath.Join(dir, BonusFile)
	f, err := os.Open(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var ln bonusLine
		if json.Unmarshal(sc.Bytes(), &ln) == nil && bonusFactor[ln.Kind] > 0 && ln.Subtask != "" {
			b.wait(ln.Subtask, ln.Kind, false)
		}
	}
	return b, sc.Err()
}

// Receipt nimmt eine Quittung auf (receipt.Store.Subscribe) und bucht Boni,
// die auf sie gewartet haben.
func (b *Bonuses) Receipt(r receipt.Receipt) {
	if r.Provider == r.Coordinator || (b.self != nil && !b.self(r.Coordinator)) {
		return
	}
	at := r.FinishedAt
	if now := b.now(); at.IsZero() || at.After(now) {
		at = now
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.receipts[r.SubtaskID] = receiptInfo{coordinator: r.Coordinator, provider: r.Provider, units: Units(r), at: at}
	kinds := b.pending[r.SubtaskID]
	delete(b.pending, r.SubtaskID)
	for _, k := range kinds {
		b.applyLocked(r.SubtaskID, k)
	}
}

// Forget: Der Quittungsspeicher hat diese Quittungen entfernt
// (receipt.Store.SubscribeDropped). Ihre Boni können nicht mehr gebucht
// werden; sie fallen aus dem Speicher und aus dem Journal.
func (b *Bonuses) Forget(dropped []receipt.Receipt) {
	b.mu.Lock()
	for i := range dropped {
		r := &dropped[i]
		if ri, ok := b.receipts[r.SubtaskID]; ok && ri.provider == r.Provider && ri.coordinator == r.Coordinator {
			delete(b.receipts, r.SubtaskID)
			delete(b.state, r.SubtaskID)
		}
	}
	b.mu.Unlock()
	if err := b.Compact(); err != nil {
		slog.Warn("kredit: journal der boni nicht gekürzt", "datei", b.path, "err", err)
	}
}

// Compact kürzt das Journal auf Boni, deren Quittung es noch gibt, und auf
// junge Signale, die noch auf ihre warten. Aufzurufen, wenn alle Quittungen
// bekannt sind (nach receipt.Store.Subscribe).
func (b *Bonuses) Compact() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.path == "" {
		return nil
	}
	data, err := os.ReadFile(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	since := b.now().Add(-pendingAge)
	var kept []byte
	waiting := map[string]bool{}
	for line := range bytes.Lines(data) {
		var ln bonusLine
		if json.Unmarshal(line, &ln) != nil {
			continue // wird auch beim Laden übergangen
		}
		if _, ok := b.receipts[ln.Subtask]; !ok {
			// Wartet es nicht, ist seine Quittung schon weggefallen.
			if _, ok := b.pending[ln.Subtask]; !ok || ln.At.Before(since) {
				continue
			}
			waiting[ln.Subtask] = true
		}
		kept = append(append(kept, bytes.TrimRight(line, "\r\n")...), '\n')
	}
	b.order = slices.DeleteFunc(b.order, func(s string) bool {
		if waiting[s] {
			return false
		}
		delete(b.pending, s)
		return true
	})
	if len(kept) == len(data) {
		return nil
	}
	return writeAtomic(b.path, kept)
}

// writeAtomic ersetzt path erst, wenn der neue Inhalt ganz geschrieben ist.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".credit-bonus-*.tmp") // Rechte 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // nach dem Umbenennen ohne Wirkung
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Signal meldet einen Anlass für den Teilauftrag subtask. Jeder Anlass zählt
// je Teilauftrag höchstens einmal; das Journal überdauert einen Neustart.
func (b *Bonuses) Signal(subtask string, kind BonusKind) error {
	if subtask == "" || bonusFactor[kind] == 0 {
		return fmt.Errorf("bonus %q für %q ungültig", kind, subtask)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if st := b.state[subtask]; st != nil && slices.Contains(st.kinds, kind) {
		return nil
	}
	if slices.Contains(b.pending[subtask], kind) {
		return nil
	}
	if b.path != "" {
		line, _ := json.Marshal(bonusLine{Subtask: subtask, Kind: kind, At: b.now().UTC()})
		f, err := os.OpenFile(b.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(append(line, '\n'))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	b.wait(subtask, kind, true)
	return nil
}

// wait bucht sofort, wenn die Quittung bekannt ist, sonst merkt es sich den
// Anlass. Ohne Sperre nur beim Laden aufrufen; dann ohne Obergrenze, denn die
// Quittungen kommen erst danach (receipt.Store.Subscribe).
func (b *Bonuses) wait(subtask string, kind BonusKind, limit bool) {
	if _, ok := b.receipts[subtask]; ok {
		b.applyLocked(subtask, kind)
		return
	}
	if _, ok := b.pending[subtask]; !ok {
		b.order = append(b.order, subtask)
	}
	b.pending[subtask] = append(b.pending[subtask], kind)
	for limit && len(b.order) > pendingMax {
		delete(b.pending, b.order[0])
		b.order = b.order[1:]
	}
}

// applyLocked: neuer Faktor im Rahmen × 0,5 bis × 2, der Unterschied wird
// zum Zeitpunkt der Quittung gebucht.
func (b *Bonuses) applyLocked(subtask string, kind BonusKind) {
	ri := b.receipts[subtask]
	st := b.state[subtask]
	if st == nil {
		st = &bonusState{factor: 1}
		b.state[subtask] = st
	}
	if slices.Contains(st.kinds, kind) {
		return
	}
	st.kinds = append(st.kinds, kind)
	next := min(max(st.factor*bonusFactor[kind], minFactor), maxFactor)
	if d := (next - st.factor) * ri.units; d != 0 {
		b.l.AddDelta(ri.coordinator, ri.provider, d, ri.at)
	}
	st.factor = next
	b.totals[kind]++
	slog.Debug("kredit: bonus", "teilauftrag", subtask, "anlass", kind, "faktor", next)
}

// Totals: Zahl der gebuchten Boni je Anlass, für die Anzeige.
func (b *Bonuses) Totals() map[BonusKind]int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.totals)
}

// Factor: aktueller Faktor eines Teilauftrags (1 ohne Bonus).
func (b *Bonuses) Factor(subtask string) float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if st := b.state[subtask]; st != nil {
		return st.factor
	}
	return 1
}
