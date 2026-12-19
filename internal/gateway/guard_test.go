// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// TestGuardAPI: Ändernde Anfragen an /api/ brauchen JSON, den eigenen
// Ursprung und das Token; /v1 und GET bleiben ohne Token nutzbar
// (spec/settings.md § 6).
func TestGuardAPI(t *testing.T) {
	h := Handler(&fakeBackend{}, testToken)
	send := func(method, path string, hdr map[string]string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{"addr":"x"}`))
		req.RemoteAddr, req.Host = "127.0.0.1:5000", "127.0.0.1:7711"
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	ok := map[string]string{"Content-Type": "application/json", TokenHeader: testToken}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range ok {
			m[a] = b
		}
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	for name, tc := range map[string]struct {
		method, path string
		hdr          map[string]string
		want         int
	}{
		"eigene seite":               {"POST", "/api/pause", with("Origin", "http://127.0.0.1:7711"), 200},
		"befehl ohne browser":        {"POST", "/api/stop", ok, 200},
		"sec-fetch-site none":        {"POST", "/api/resume", with("Sec-Fetch-Site", "none"), 200},
		"ohne token":                 {"POST", "/api/stop", with(TokenHeader, ""), 403},
		"falsches token":             {"POST", "/api/stop", with(TokenHeader, "rate"), 403},
		"formular":                   {"POST", "/api/stop", with("Content-Type", "application/x-www-form-urlencoded"), 403},
		"text/plain (no-cors)":       {"POST", "/api/stop", with("Content-Type", "text/plain"), 403},
		"ohne content-type":          {"POST", "/api/pause", with("Content-Type", ""), 403},
		"fremder ursprung":           {"POST", "/api/stop", with("Origin", "https://evil.example"), 403},
		"ursprung null":              {"POST", "/api/stop", with("Origin", "null"), 403},
		"fremde seite":               {"POST", "/api/connect", with("Sec-Fetch-Site", "cross-site"), 403},
		"gleiche site, anderer port": {"POST", "/api/stop", with("Sec-Fetch-Site", "same-site"), 403},
		"status ohne token":          {"GET", "/api/status", nil, 200},
		"openai-api ohne token":      {"POST", "/v1/chat/completions", nil, 400},
	} {
		if got := send(tc.method, tc.path, tc.hdr); got != tc.want {
			t.Errorf("%s: %d, erwartet %d", name, got, tc.want)
		}
	}
	// Ohne Token beim Start nimmt die Verwaltung keine Änderung an.
	if rec := do(Handler(&fakeBackend{}, ""), "POST", "/api/stop", "", "127.0.0.1:5000", "127.0.0.1:7711"); rec.Code != 403 {
		t.Fatalf("leeres token: %d", rec.Code)
	}
}

// TestIndexToken: Die Seite trägt das Token, nur auf der Verwaltungsadresse.
func TestIndexToken(t *testing.T) {
	rec := do(Handler(&fakeBackend{}, testToken), "GET", "/", "", "127.0.0.1:5000", "127.0.0.1:7711")
	body := rec.Body.String()
	if !strings.Contains(body, `content="`+testToken+`"`) || strings.Contains(body, tokenPlaceholder) {
		t.Fatal("token fehlt in der seite")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("seite mit token darf nicht im cache landen")
	}
	// Der Fernzugriff kennt kein Token (und filtert / ohnehin aus).
	if rec := do(APIHandler(&fakeBackend{}), "GET", "/", "", "192.168.1.5:5000", "192.168.1.2:7712"); strings.Contains(rec.Body.String(), testToken) {
		t.Fatal("fernzugriff liefert token")
	}
}

// TestTokenFile: Token-Datei schreiben und lesen.
func TestTokenFile(t *testing.T) {
	dir := t.TempDir()
	if ReadToken(dir) != "" {
		t.Fatal("token ohne datei")
	}
	tok, err := NewToken()
	if err != nil || len(tok) != 43 {
		t.Fatalf("%q %v", tok, err)
	}
	if err := WriteToken(dir, tok); err != nil || ReadToken(dir) != tok {
		t.Fatalf("gelesen %q, %v", ReadToken(dir), err)
	}
}
