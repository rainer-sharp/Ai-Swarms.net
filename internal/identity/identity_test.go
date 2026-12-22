// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package identity

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

// mode prüft die Dateirechte; Windows kennt sie nicht.
func mode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Mode().Perm(); got != want {
		t.Fatalf("%s: rechte %o, erwartet %o", path, got, want)
	}
}

// TestLoadOrCreate: Der erste Start legt einen Ed25519-Schlüssel mit 0600 in
// einem Verzeichnis mit 0700 an, jeder weitere liest denselben; die Peer-ID
// bleibt gleich.
func TestLoadOrCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "neu", "node.key")
	a, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if a.Priv.Type() != crypto.Ed25519 {
		t.Fatalf("schlüsseltyp %v", a.Priv.Type())
	}
	mode(t, path, 0o600)
	mode(t, filepath.Dir(path), 0o700)
	if id, err := peer.IDFromPrivateKey(a.Priv); err != nil || id != a.ID {
		t.Fatalf("peer-id %s passt nicht zum schlüssel (%v)", a.ID, err)
	}
	before, _ := os.ReadFile(path)
	b, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if b.ID != a.ID || !bytes.Equal(before, after) {
		t.Fatalf("zweiter start: %s statt %s, datei verändert %v", b.ID, a.ID, !bytes.Equal(before, after))
	}
	c, err := Load(path)
	if err != nil || c.ID != a.ID {
		t.Fatalf("load: %v %v", c, err)
	}
}

// TestLoadOrCreateKeepsBrokenKey: Eine beschädigte oder unlesbare
// Schlüsseldatei ist ein Fehler; sie wird nie durch einen neuen Schlüssel
// ersetzt, sonst verlöre der Knoten still seine Peer-ID.
func TestLoadOrCreateKeepsBrokenKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	broken := []byte("kein schlüssel")
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(path); err == nil {
		t.Fatal("beschädigter schlüssel angenommen")
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, broken) {
		t.Fatal("beschädigter schlüssel überschrieben")
	}
	// Pfad ist ein Verzeichnis: Lesefehler, der kein „fehlt“ ist.
	dir := filepath.Join(t.TempDir(), "node.key")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir); err == nil {
		t.Fatal("verzeichnis als schlüssel angenommen")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("verzeichnis ersetzt: %v", err)
	}
	// Vorhanden, aber nicht lesbar (nur schreibbar): kein neuer Schlüssel.
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	locked := filepath.Join(t.TempDir(), "node.key")
	if err := os.WriteFile(locked, broken, 0o200); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(locked); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("nicht lesbarer schlüssel: %v", err)
	}
	_ = os.Chmod(locked, 0o600)
	if got, _ := os.ReadFile(locked); !bytes.Equal(got, broken) {
		t.Fatal("nicht lesbarer schlüssel überschrieben")
	}
}

// TestLoadNeverCreates: Load legt keinen Schlüssel an (Wurzelschlüssel eines
// Netzes) und lehnt Unlesbares ab.
func TestLoadNeverCreates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "root.key")
	if _, err := Load(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fehlende datei: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("load hat eine datei angelegt")
	}
	if err := os.WriteFile(path, []byte{1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unlesbarer schlüssel angenommen")
	}
}

// TestCreate: Create schreibt mit 0600 und überschreibt keinen vorhandenen Schlüssel.
func TestCreate(t *testing.T) {
	a, err := New()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "netz", "root.key")
	if err := a.Create(path); err != nil {
		t.Fatal(err)
	}
	mode(t, path, 0o600)
	mode(t, filepath.Dir(path), 0o700)
	got, err := Load(path)
	if err != nil || got.ID != a.ID {
		t.Fatalf("zurückgelesen: %v %v", got, err)
	}
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Create(path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("vorhandener schlüssel überschrieben: %v", err)
	}
	if got, _ := Load(path); got.ID != a.ID {
		t.Fatalf("schlüssel gewechselt: %s", got.ID)
	}
}

// TestSignVerify: Eine Signatur gilt nur für dieselben Daten und die
// Peer-ID ihres Schlüssels.
func TestSignVerify(t *testing.T) {
	a, _ := New()
	b, _ := New()
	if a.ID == b.ID {
		t.Fatal("zwei neue identitäten mit derselben peer-id")
	}
	data := []byte("swarmainet test")
	sig, err := a.Sign(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(a.ID.String(), data, sig); err != nil {
		t.Fatalf("gültige signatur abgelehnt: %v", err)
	}
	bad := bytes.Clone(sig)
	bad[0] ^= 1
	for name, c := range map[string]struct {
		id        string
		data, sig []byte
	}{
		"andere daten":        {a.ID.String(), []byte("swarmainet Test"), sig},
		"andere peer-id":      {b.ID.String(), data, sig},
		"veränderte signatur": {a.ID.String(), data, bad},
		"leere signatur":      {a.ID.String(), data, nil},
		"ungültige peer-id":   {"keine-peer-id", data, sig},
	} {
		if err := Verify(c.id, c.data, c.sig); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// TestVerifyIDWithoutKey: Peer-IDs großer Schlüssel (RSA) sind nur ein Hash;
// ohne eingebetteten Schlüssel ist keine Prüfung möglich.
func TestVerifyIDWithoutKey(t *testing.T) {
	priv, _, err := crypto.GenerateKeyPairWithReader(crypto.RSA, 2048, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("x")
	sig, err := priv.Sign(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(id.String(), data, sig); err == nil {
		t.Fatal("peer-id ohne schlüssel angenommen")
	}
}
