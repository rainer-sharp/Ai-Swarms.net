// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"fmt"
	"strings"
	"testing"
)

// TestChecksBody: Prüffälle im Body gehen an den Orchestrator; ungültige
// und solche zusammen mit Werkzeugen werden mit 400 abgelehnt.
func TestChecksBody(t *testing.T) {
	fb := &fakeBackend{}
	h := Handler(fb, testToken)
	body := func(checks string, extra string) string {
		return `{"model":"swarmainet","messages":[{"role":"user","content":"schreibe f"}]` + extra + `,"swarmainet":{"checks":` + checks + `}}`
	}
	ok := `{"entry":"f","cases":[{"args":[1],"expect":2},{"args":[null],"raises":"TypeError"}]}`
	if rec := do(h, "POST", "/v1/chat/completions", body(ok, ""), "127.0.0.1:5000", "127.0.0.1:7711"); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if c := fb.last.Checks; c == nil || c.Entry != "f" || len(c.Cases) != 2 {
		t.Fatalf("checks nicht übernommen: %+v", c)
	}
	many := make([]string, 101)
	for i := range many {
		many[i] = fmt.Sprintf(`{"args":[%d],"expect":%d}`, i, i)
	}
	for name, b := range map[string]string{
		"kein bezeichner":  body(`{"entry":"os.system","cases":[{"args":[1],"expect":1}]}`, ""),
		"keine fälle":      body(`{"entry":"f","cases":[]}`, ""),
		"zu viele fälle":   body(`{"entry":"f","cases":[`+strings.Join(many, ",")+`]}`, ""),
		"zwei erwartungen": body(`{"entry":"f","cases":[{"args":[1],"expect":1,"raises":"E"}]}`, ""),
		"mit werkzeugen":   body(ok, `,"tools":[{"type":"function","function":{"name":"x"}}]`),
	} {
		fb.last.Checks = nil
		if rec := do(h, "POST", "/v1/chat/completions", b, "127.0.0.1:5000", "127.0.0.1:7711"); rec.Code != 400 || fb.last.Checks != nil {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestCreditEndpoint(t *testing.T) {
	rec := do(Handler(&fakeBackend{}, testToken), "GET", "/api/credit", "", "127.0.0.1:5000", "127.0.0.1:7711")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"credit"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(Handler(&fakeBackend{}, testToken), "GET", "/api/credit", "", "192.168.1.5:5000", "127.0.0.1:7711"); rec.Code != 403 {
		t.Fatalf("fremde adresse: %d", rec.Code)
	}
}
