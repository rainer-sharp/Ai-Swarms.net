// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package rem

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// control ist der dauerhaft gespeicherte Bedienzustand: Pause und Sofort-Stopp
// gelten auch nach einem Neustart, bis resume sie aufhebt. Die Datei gibt es
// nur, solange einer von beiden gilt.
type control struct {
	Paused  bool      `json:"paused,omitempty"`
	Stopped bool      `json:"stopped,omitempty"`
	Since   time.Time `json:"since"`
}

// ErrControlUnreadable: Die Steuerdatei ist da, aber nicht lesbar. Der
// Manager geht dann sicherheitshalber in den Sofort-Stopp.
var ErrControlUnreadable = errors.New("steuerdatei unlesbar, sicherheitshalber sofort-stopp")

// Persist liest Pause und Sofort-Stopp aus path und speichert sie dort künftig.
// Fehlt die Datei, nimmt der Knoten wie gewohnt teil.
func (m *Manager) Persist(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ctlPath = path
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var c control
	if err == nil {
		c, err = parseControl(data)
	}
	if err != nil {
		m.stopped, m.since = true, m.now()
		return fmt.Errorf("%w (%s): %v", ErrControlUnreadable, path, err)
	}
	m.paused, m.stopped, m.since = c.Paused, c.Stopped, c.Since
	return nil
}

// parseControl liest die Steuerdatei streng: genau ein JSON-Objekt ohne
// unbekannte Felder, und Pause oder Sofort-Stopp muss gelten. Die Datei gibt
// es nur in diesem Fall – resume löscht sie –, jeder andere Inhalt ist also
// unerwartet und darf einen Stopp nicht stillschweigend aufheben.
func parseControl(data []byte) (control, error) {
	var c control
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return control{}, err
	}
	if dec.More() {
		return control{}, errors.New("daten nach dem json-objekt")
	}
	if !c.Paused && !c.Stopped {
		return control{}, errors.New("weder pause noch sofort-stopp vermerkt")
	}
	return c, nil
}

// saveLocked schreibt den Bedienzustand atomar oder löscht die Datei, wenn
// weder Pause noch Sofort-Stopp gilt. Ohne Persist: nichts zu tun.
func (m *Manager) saveLocked() error {
	if m.ctlPath == "" {
		return nil
	}
	if !m.paused && !m.stopped {
		if err := os.Remove(m.ctlPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(control{Paused: m.paused, Stopped: m.stopped, Since: m.since})
	if err != nil {
		return err
	}
	tmp := m.ctlPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.ctlPath)
}
