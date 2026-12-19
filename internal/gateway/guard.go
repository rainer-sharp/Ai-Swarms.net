// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Schutz der Verwaltungsadresse gegen Anfragen fremder Webseiten aus dem
// Browser des Nutzers (CSRF, spec/settings.md § 6). Die localhost-Prüfung
// allein reicht nicht: Eine fremde Seite kann ein einfaches POST an
// 127.0.0.1 schicken; die Antwort sieht sie nicht, die Aktion geschieht.

// TokenHeader trägt das Token eines Starts bei ändernden Anfragen an /api/.
const TokenHeader = "X-SwarmAiNet-Token"

// TokenFile: Datei im Datenverzeichnis, aus der die Befehle (pause, resume,
// stop, ping) und eigene Skripte das Token lesen; nur für den Eigentümer.
const TokenFile = "gateway.token"

// tokenPlaceholder wird in index.html durch das Token ersetzt.
const tokenPlaceholder = "{{SWARMAINET_TOKEN}}"

// NewToken erzeugt das Token eines Starts (32 Zufallsbytes, base64url).
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// WriteToken legt das Token im Datenverzeichnis ab (Modus 0600, atomar).
func WriteToken(dataDir, token string) error {
	path := filepath.Join(dataDir, TokenFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadToken liest das Token des laufenden Knotens; leer, wenn die Datei fehlt.
func ReadToken(dataDir string) string {
	b, err := os.ReadFile(filepath.Join(dataDir, TokenFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// guardAPI lässt ändernde Anfragen an /api/ nur durch, wenn sie JSON sind,
// aus der eigenen Seite oder ohne Browser kommen und das Token tragen. Die
// OpenAI-API unter /v1 bleibt für Anwendungen ohne Token nutzbar.
func guardAPI(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && changing(r.Method) {
			if err := checkChange(r, token); err != nil {
				writeErr(w, http.StatusForbidden, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func changing(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

func checkChange(r *http.Request, token string) error {
	// application/json verlangt im Browser einen Preflight, den das Gateway
	// nicht beantwortet; Formulare und no-cors-Anfragen scheitern hier.
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return errors.New("verwaltung: nur Content-Type application/json")
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		return errors.New("verwaltung: fremder ursprung")
	}
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
		return errors.New("verwaltung: anfrage einer fremden seite")
	}
	got := r.Header.Get(TokenHeader)
	if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
		return errors.New("verwaltung: token fehlt oder falsch (" + TokenHeader + ", Datei " + TokenFile + " im Datenverzeichnis)")
	}
	return nil
}
