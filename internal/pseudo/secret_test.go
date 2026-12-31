// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package pseudo

import (
	"strings"
	"testing"
	"time"
)

// fill: n Zeichen aus Buchstaben und Ziffern. Die Beispielschlüssel entstehen
// erst hier, damit kein Suchwerkzeug sie im Quelltext für echte hält.
func fill(n int) string { return strings.Repeat("a1B2c3D4", n/8+1)[:n] }

// TestSecretTokens: Schlüssel mit bekannter Form werden ohne weiteren Hinweis
// ganz ersetzt.
func TestSecretTokens(t *testing.T) {
	for _, s := range []string{
		"sk-" + "proj-" + fill(48), "sk-" + "ant-api03-" + fill(90), "sk-" + "swarm-" + fill(43),
		"gh" + "p_" + fill(36), "github" + "_pat_" + fill(60), "gl" + "pat-" + fill(20),
		"AK" + "IA" + strings.ToUpper(fill(16)), "AI" + "za" + fill(35), "xo" + "xb-1234567890-" + fill(24),
		"h" + "f_" + fill(34), "gs" + "k_" + fill(40), "sk" + "_live_" + fill(24), "12345678:" + "AA" + fill(33),
		"ey" + "J" + fill(20) + "." + fill(40) + "." + fill(43),
	} {
		in := "Warum geht " + s + ", nicht?"
		m := New()
		out := m.Apply(in)
		if out != "Warum geht [SECRET_1], nicht?" {
			t.Errorf("%q", out)
		}
		if back := m.Revert(out); back != in {
			t.Errorf("zurück: %q", back)
		}
	}
}

// TestSecretKeyBlocks: private Schlüssel als Ganzes, auch abgeschnitten;
// öffentliche bleiben.
func TestSecretKeyBlocks(t *testing.T) {
	body := fill(64) + "\n" + fill(64) + "\n" + fill(20) + "=="
	begin, end := "-----BEGIN OPENSSH "+"PRIVATE KEY-----", "-----END OPENSSH "+"PRIVATE KEY-----"
	for in, want := range map[string]string{
		"Schlüssel:\n" + begin + "\n" + body + "\n" + end + "\nDanke":            "Schlüssel:\n[SECRET_1]\nDanke",
		"k = " + begin + `\n` + fill(64) + `\n` + end + " x":                     "k = [SECRET_1] x",
		"Rest fehlt:\n" + begin + "\n" + body + "\n\nWas ist das?":               "Rest fehlt:\n[SECRET_1]\n\nWas ist das?",
		"Was heißt " + begin + "?":                                               "Was heißt " + begin + "?",
		"-----BEGIN PUBLIC KEY-----\n" + fill(64) + "\n-----END PUBLIC KEY-----": "-----BEGIN PUBLIC KEY-----\n" + fill(64) + "\n-----END PUBLIC KEY-----",
	} {
		if got := New().Apply(in); got != want {
			t.Errorf("\n%q\n%q", got, want)
		}
	}
}

// TestSecretNamed: Werte, die der Text selbst als Passwort oder Schlüssel
// benennt.
func TestSecretNamed(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"password=hunter2", "password=[SECRET_1]"},
		{"DB_PASSWORD=Sommer2026!\nDB_HOST=db", "DB_PASSWORD=[SECRET_1]\nDB_HOST=db"},
		{"Passwort: geheim", "Passwort: [SECRET_1]"},
		{"**Passwort:** Sommer2026!.", "**Passwort:** [SECRET_1]."},
		{"WLAN-Passwort: abc12345, SSID: Heim", "WLAN-Passwort: [SECRET_1], SSID: Heim"},
		{"Passwort für das WLAN: abc12345", "Passwort für das WLAN: [SECRET_1]"},
		{"WLAN-Schlüssel: 12345678901234567890", "WLAN-Schlüssel: [SECRET_1]"},
		{`{"user": "max", "password": "mein hund"}`, `{"user": "max", "password": "[SECRET_1]"}`},
		{`{\"password\": \"hunter2\"}`, `{\"password\": \"[SECRET_1]\"}`},
		{`cfg["api_key"] = 'abcd1234efgh'`, `cfg["api_key"] = '[SECRET_1]'`},
		{"Kennwort: max@web.de", "Kennwort: [SECRET_1]"},
		{"Authorization: Bearer abcdef1234567890", "Authorization: Bearer [SECRET_1]"},
		{"token: Bearer abcdef1234567890", "token: Bearer [SECRET_1]"},
		{"GET /x?access_token=abcd1234efgh HTTP/1.1", "GET /x?access_token=[SECRET_1] HTTP/1.1"},
		{"API-Schlüssel: abcd1234efgh", "API-Schlüssel: [SECRET_1]"},
		{"<password>hunter2</password>", "<password>[SECRET_1]</password>"},
		{"Mein Passwort ist Sommer2026! und geht nicht", "Mein Passwort ist [SECRET_1] und geht nicht"},
		{"my password is p@ssword!", "my password is [SECRET_1]"},
		{"mysql --password hunter22 db", "mysql --password [SECRET_1] db"},
		{"postgres://app:geheim@db/x?password=abc123", "[URL_1]"},
	} {
		m := New()
		out := m.Apply(tc.in)
		if out != tc.want {
			t.Errorf("\n%q\n%q", out, tc.want)
		}
		if back := m.Revert(out); back != tc.in {
			t.Errorf("zurück: %q", back)
		}
	}
}

// TestSecretLeavesHarmless: Code, Vorlagen und gewöhnliche Sätze bleiben.
func TestSecretLeavesHarmless(t *testing.T) {
	for _, in := range []string{
		"max_tokens: 4096", "token: 5", "tokenizer = load(\"qwen3\")", "Das Passwort ist falsch!", "Das Passwort ist 12 Zeichen lang",
		"The password is required.", "password: string", "password: str = None", "password = getpass(\"Passwort: \")",
		"password = os.environ[\"DB_PW\"]", "self.password = form.password", "password = user_input", "if password == confirmPassword:",
		"password: ${DB_PASSWORD}", "PASSWORD=$DB_PASS", "password: <dein-passwort>", "password: ********", "api_key=\"YOUR_API_KEY\"",
		"password: {{ vault_pw }}", "secret: my-app-secret", "Wie erstelle ich ein sicheres Passwort?", "class=\"sk-fading-circle-container-large\"",
		"commit 4ad0fee1c2b3d4e5f60718293a4b5c6d7e8f9012", "id 550e8400-e29b-41d4-a716-446655440000", "Primary key: customer_id2",
		"password: z.string().min(8)", "fn(password: Optional[str])",
	} {
		if got := New().Apply(in); got != in {
			t.Errorf("\n%q\n%q", got, in)
		}
	}
}

// TestSecretEverywhere: Ein gefundenes Passwort wird auch dort ersetzt, wo es
// ohne Benennung steht; ein schlichtes Wort nur an der benannten Stelle.
func TestSecretEverywhere(t *testing.T) {
	m := New()
	m.FindSecrets("Passwort: Sommer2026! Kennwort: sommer")
	m.AddSecret("password", "nur im json")
	m.AddSecret("max_tokens", "abcd1234efgh")
	m.AddSecret("next_token", "seite")
	in := "Anmeldung mit Sommer2026! im sommer, dann nur im json, abcd1234efgh, seite, Sommer2026"
	out := m.View().Apply(in)
	if want := "Anmeldung mit [SECRET_1] im sommer, dann [SECRET_2], abcd1234efgh, seite, Sommer2026"; out != want {
		t.Fatalf("\n%q\n%q", out, want)
	}
	if again := m.Apply(m.Apply("password=Sommer2026!")); strings.Contains(again, "[[") || strings.Contains(again, "Sommer") {
		t.Fatalf("%q", again)
	}
}

// TestSecretLongText: Der Aufwand wächst mit der Länge des Texts, nicht mit
// ihrem Quadrat: vierfacher Text, etwa vierfache Zeit (quadratisch: 16-fach).
// Verglichen wird je die schnellste von drei Messungen, damit die Last des
// Rechners nicht entscheidet.
func TestSecretLongText(t *testing.T) {
	run := func(n int) time.Duration {
		in := strings.Repeat("password: string; token: 5, das Passwort ist falsch. ", n)
		best := time.Hour
		for range 3 {
			start := time.Now()
			if got := New().Apply(in); got != in {
				t.Fatal("harmloser text geändert")
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	short, long := run(250), run(1000)
	if long > 10*short {
		t.Fatalf("%v, bei vierfacher länge %v", short, long)
	}
}
