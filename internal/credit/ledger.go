// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

import (
	"sort"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// Ledger führt die Konten laufend: Jede neue Quittung wird sofort verbucht,
// damit die Prüfung je Teilauftrag nicht alle Quittungen durchgehen muss.
// Einheiten werden auf einen festen Bezugszeitpunkt hochgerechnet
// gespeichert; das Verblassen ergibt sich erst bei der Abfrage.
type Ledger struct {
	p   Params
	now func() time.Time
	t0  time.Time

	mu  sync.Mutex
	acc map[pair]*entry
}

type pair struct{ self, peer string }

type entry struct {
	given, received float64 // auf t0 bezogen
	receipts        int
	own             int // davon eigene Aufzeichnungen (receipt.Receipt.Own)
	last            time.Time
}

// NewLedger: leeres Konto; now ist die Uhr (nil: time.Now).
func NewLedger(p Params, now func() time.Time) *Ledger {
	if now == nil {
		now = time.Now
	}
	return &Ledger{p: p, now: now, t0: now(), acc: map[pair]*entry{}}
}

// Params: die Einstellungen, mit denen das Konto rechnet.
func (l *Ledger) Params() Params { return l.p }

// Add verbucht eine Quittung bei beiden Beteiligten. Quittungen eines Knotens
// an sich selbst (eigene Agenten über das Netz) zählen nicht. Liegt sie in
// der Zukunft (Uhren gehen auseinander), zählt sie wie jetzt.
func (l *Ledger) Add(r receipt.Receipt) {
	if r.Provider == r.Coordinator {
		return
	}
	at := r.FinishedAt
	if now := l.now(); at.IsZero() || at.After(now) {
		at = now
	}
	l.book(r.Coordinator, r.Provider, Units(r), at, true, r.Own())
}

// AddDelta verbucht zusätzliche (oder bei negativem units weniger) Arbeit,
// die provider für coordinator zur Zeit at geleistet hat, ohne eine Quittung
// zu zählen: Boni (spec/credit.md § 6.1) verblassen wie die Arbeit selbst.
func (l *Ledger) AddDelta(coordinator, provider string, units float64, at time.Time) {
	if provider == coordinator || units == 0 {
		return
	}
	if now := l.now(); at.IsZero() || at.After(now) {
		at = now
	}
	l.book(coordinator, provider, units, at, false, false)
}

// Forget: Der Quittungsspeicher hat diese Quittungen entfernt. Ein Konto ohne
// verbliebene Quittung fällt weg, wie nach einem Neustart; sonst bliebe für
// jeden Peer, der je Arbeit getauscht hat, ein Eintrag. In den übrigen Konten
// zählt die Arbeit bis zum Neustart weiter, sie verblasst ohnehin.
func (l *Ledger) Forget(dropped []receipt.Receipt) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range dropped {
		r := &dropped[i]
		if r.Provider == r.Coordinator {
			continue
		}
		for _, k := range []pair{{r.Provider, r.Coordinator}, {r.Coordinator, r.Provider}} {
			e := l.acc[k]
			if e == nil {
				continue
			}
			e.receipts--
			if r.Own() {
				e.own--
			}
			if e.receipts <= 0 {
				delete(l.acc, k)
			}
		}
	}
}

func (l *Ledger) book(coordinator, provider string, units float64, at time.Time, receipt, own bool) {
	v := units / fade(l.p, l.t0, at)
	l.mu.Lock()
	defer l.mu.Unlock()
	given := l.entry(provider, coordinator, at, receipt, own)
	given.given += v
	received := l.entry(coordinator, provider, at, receipt, own)
	received.received += v
}

func (l *Ledger) entry(self, peer string, at time.Time, receipt, own bool) *entry {
	k := pair{self, peer}
	e := l.acc[k]
	if e == nil {
		e = &entry{}
		l.acc[k] = e
	}
	if receipt {
		e.receipts++
		if own {
			e.own++
		}
		if at.After(e.last) {
			e.last = at
		}
	}
	return e
}

// account: Konto aus einem Eintrag zur Zeit now.
func (l *Ledger) account(peer string, e *entry, now time.Time, exempt bool) Account {
	f := fade(l.p, l.t0, now)
	a := Account{Peer: peer, Given: e.given * f, Received: e.received * f, Receipts: e.receipts, OwnRecords: e.own, Last: e.last, Exempt: exempt}
	a.Balance = a.Received - a.Given
	a.Limit = min(l.p.MaxUnits, l.p.NewcomerUnits+l.p.Growth*a.Received)
	a.OverLimit = !a.Exempt && a.Balance <= -a.Limit
	return a
}

// Account: Konto von peer bei der eigenen Identität self, jetzt; ein Peer
// ohne Quittungen hat nur den Neulingskredit.
func (l *Ledger) Account(self, peer string) Account {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.acc[pair{self, peer}]
	if e == nil {
		e = &entry{}
	}
	return l.account(peer, e, l.now(), false)
}

// Accounts: alle Konten der Identität self zur Zeit now, der niedrigste
// Stand zuerst. exempt sagt, ob ein Peer ausgenommen ist (nil: keiner).
func (l *Ledger) Accounts(self string, now time.Time, exempt func(peer string) bool) []Account {
	l.mu.Lock()
	out := []Account{}
	for k, e := range l.acc {
		if k.self == self {
			out = append(out, l.account(k.peer, e, now, false))
		}
	}
	l.mu.Unlock()
	for i := range out {
		if exempt != nil && exempt(out[i].Peer) {
			out[i].Exempt, out[i].OverLimit = true, false
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Balance != out[j].Balance {
			return out[i].Balance < out[j].Balance
		}
		return out[i].Peer < out[j].Peer
	})
	return out
}
