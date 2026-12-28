// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Vorrang über Instanzen hinweg (spec/own-devices.md § 7): Mehrere Knoten
// desselben Betreibers auf einem Rechner teilen sich zwei leere Dateien, auf
// denen sie Sperren des Betriebssystems halten.
//
//   - yield_lock: gesperrt, solange eine Instanz mit Vorrang (yield: false)
//     eigene Nutzung oder einen Auftrag eines eigenen Geräts ausführt.
//     Instanzen mit yield: true prüfen das und weichen.
//   - yield_lock + ".foreign": gesperrt, solange eine Instanz mit yield: true
//     Aufträge anderer ausführt. Deren GPU-Last soll ein eigenes Gerät bei
//     der Instanz mit Vorrang nicht aussperren.
//
// Stürzt ein Prozess ab, löst das Betriebssystem seine Sperren.
const (
	foreignSuffix = ".foreign"
	// yieldPoll: so oft prüft eine Instanz mit yield: true die Sperre.
	yieldPoll = 250 * time.Millisecond
	// yieldLinger: so lange nach der letzten gesehenen Sperre nimmt sie noch
	// nichts von anderen an. Zwischen den Schritten eines Auftrags ist die
	// Sperre kurz frei; sonst begänne dort jedes Mal ein Auftrag, der gleich
	// wieder abgebrochen würde.
	yieldLinger = 5 * time.Second
	// lockTries, lockPause: Wer prüft, hält die Datei für Mikrosekunden
	// ausschließlich; dagegen helfen ein paar Versuche.
	lockTries = 5
	lockPause = 2 * time.Millisecond
)

// yieldLock hält die Sperre dieser Instanz, solange mindestens ein Grund
// besteht. nil: resources.yield_lock ist nicht gesetzt.
type yieldLock struct {
	path string // Datei, die diese Instanz sperrt
	peer string // Datei, die sie bei anderen prüft

	mu     sync.Mutex
	holds  int
	f      *os.File
	warned bool
}

func openYieldLock(path string, yields bool) (*yieldLock, error) {
	if path == "" {
		if yields {
			return nil, errors.New("resources.yield braucht resources.yield_lock")
		}
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("resources.yield_lock: %w", err)
	}
	l := &yieldLock{path: path, peer: path + foreignSuffix}
	if yields {
		l.path, l.peer = l.peer, l.path
	}
	// Lieber jetzt scheitern als später ohne Vorrang laufen.
	for _, p := range []string{l.path, l.peer} {
		f, err := openLockFile(p)
		if err != nil {
			return nil, fmt.Errorf("resources.yield_lock: %w", err)
		}
		_, err = tryLock(f, false)
		unlock(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("resources.yield_lock %s lässt sich nicht sperren: %w", p, err)
		}
	}
	return l, nil
}

func openLockFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
}

// hold sperrt, bis alle Halter release aufgerufen haben.
func (l *yieldLock) hold() (release func()) {
	if l == nil {
		return func() {}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.holds++
	if l.f == nil {
		f, err := l.acquire()
		if err != nil && !l.warned {
			l.warned = true
			slog.Warn("sperre für andere instanzen nicht gesetzt", "datei", l.path, "err", err)
		}
		l.f = f
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.holds--; l.holds == 0 && l.f != nil {
				unlock(l.f)
				l.f.Close()
				l.f = nil
			}
		})
	}
}

func (l *yieldLock) acquire() (*os.File, error) {
	f, err := openLockFile(l.path)
	if err != nil {
		return nil, err
	}
	for range lockTries {
		var ok bool
		if ok, err = tryLock(f, false); ok {
			return f, nil
		}
		if err != nil {
			break
		}
		time.Sleep(lockPause)
	}
	f.Close()
	if err == nil {
		err = errors.New("dauerhaft ausschließlich gesperrt")
	}
	return nil, err
}

// peerHolds: Eine andere Instanz hält die Gegenseite. Fehler zählen als frei.
func (l *yieldLock) peerHolds() bool {
	if l == nil {
		return false
	}
	f, err := openLockFile(l.peer)
	if err != nil {
		return false
	}
	defer f.Close()
	for i := range lockTries {
		if i > 0 {
			time.Sleep(lockPause)
		}
		if ok, err := tryLock(f, true); ok || err != nil {
			unlock(f)
			return false
		}
	}
	return true
}

// watchYield prüft bei yield: true, ob eine andere Instanz Vorrang hat.
func (m *Manager) watchYield(ctx context.Context) {
	t := time.NewTicker(yieldPoll)
	defer t.Stop()
	for {
		m.observeYield(m.lock.peerHolds())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (m *Manager) observeYield(held bool) {
	if !held {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.yieldUntil = m.now().Add(yieldLinger)
	n := 0
	for _, s := range m.foreign {
		if m.yieldsLocked(s.level) && s.ctx.Err() == nil {
			s.cancel(errors.New("eine andere instanz auf diesem rechner hat vorrang"))
			n++
		}
	}
	if n > 0 {
		slog.Info("fremdaufträge weichen einer anderen instanz auf diesem rechner", "anzahl", n)
	}
}

// yieldsLocked: Aufträge dieser Stufe weichen einer Instanz mit Vorrang;
// eigene Geräte verdrängen sich auch über Instanzen hinweg nicht.
func (m *Manager) yieldsLocked(l level) bool {
	return l != levelOwnDevice || !m.cfg.PrioritizeOwnDevices
}
