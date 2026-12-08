// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package remote erlaubt Clients im lokalen Netz den Zugriff auf die
// OpenAI-API eines Knotens mit einem Schlüssel je Client
// (spec/remote-access.md). Die Verwaltung bleibt auf localhost.
package remote

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// ClientsFile: Clients eines Hubs im Datenverzeichnis, nur für den Besitzer
// lesbar (§ 4.2).
const ClientsFile = "clients.json"

// KeyPrefix: lässt Clients, die das Format von OpenAI-Schlüsseln prüfen,
// den Schlüssel annehmen (§ 4.1).
const KeyPrefix = "sk-swarm-"

// DefaultParallel: höchstens so viele Anfragen eines Clients zugleich (§ 5.4).
const DefaultParallel = 4

// Client ist ein Eintrag in clients.json; den Schlüssel selbst speichert der
// Hub nie, nur dessen Hash.
type Client struct {
	Name        string                `json:"name"`
	KeyHash     string                `json:"key_sha256"`
	Privacy     protocol.PrivacyClass `json:"privacy"`
	MaxParallel int                   `json:"max_parallel"`
	Created     time.Time             `json:"created"`
}

type clientsDoc struct {
	V       int      `json:"v"`
	Clients []Client `json:"clients"`
}

var nameRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// NewKey erzeugt einen Schlüssel mit 256 Bit.
func NewKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return KeyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// HashKey: SHA-256 des Schlüssels, hexadezimal.
func HashKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// LoadClients liest clients.json; eine fehlende Datei heißt: keine Clients.
func LoadClients(dir string) ([]Client, error) {
	data, err := os.ReadFile(filepath.Join(dir, ClientsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc clientsDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", ClientsFile, err)
	}
	for _, c := range doc.Clients {
		if !nameRe.MatchString(c.Name) || len(c.KeyHash) != 64 || !c.Privacy.Valid() || c.MaxParallel < 1 {
			return nil, fmt.Errorf("%s: eintrag %q ungültig", ClientsFile, c.Name)
		}
	}
	return doc.Clients, nil
}

func saveClients(dir string, cs []Client) error {
	data, err := json.MarshalIndent(clientsDoc{V: 1, Clients: cs}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".clients-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, ClientsFile))
}

// AddClient legt einen Client an und liefert seinen Schlüssel; nur dieses
// eine Mal ist er zu sehen (§ 4.2).
func AddClient(dir, name string, privacy protocol.PrivacyClass, parallel int, now time.Time) (string, error) {
	if !nameRe.MatchString(name) {
		return "", fmt.Errorf("name %q: erlaubt sind a-z, 0-9 und -, höchstens 32 zeichen", name)
	}
	if privacy == "" {
		privacy = protocol.PrivacyTrusted
	}
	if !privacy.Valid() {
		return "", fmt.Errorf("freigabeklasse %q: erlaubt sind local, trusted, reduced, public", privacy)
	}
	if parallel == 0 {
		parallel = DefaultParallel
	}
	if parallel < 1 {
		return "", fmt.Errorf("parallel %d: mindestens 1", parallel)
	}
	cs, err := LoadClients(dir)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(cs, func(c Client) bool { return c.Name == name }) {
		return "", fmt.Errorf("client %q gibt es schon; erst widerrufen", name)
	}
	key, err := NewKey()
	if err != nil {
		return "", err
	}
	cs = append(cs, Client{Name: name, KeyHash: HashKey(key), Privacy: privacy, MaxParallel: parallel, Created: now.UTC()})
	return key, saveClients(dir, cs)
}

// RevokeClient entfernt einen Client; laufende Hubs lehnen seinen Schlüssel
// spätestens nach ReloadInterval ab (§ 4.4).
func RevokeClient(dir, name string) error {
	cs, err := LoadClients(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cs, func(c Client) bool { return c.Name == name })
	if i < 0 {
		return fmt.Errorf("client %q unbekannt", name)
	}
	return saveClients(dir, slices.Delete(cs, i, i+1))
}
