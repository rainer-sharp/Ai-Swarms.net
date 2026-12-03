// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package pseudo

import (
	"slices"
	"strings"
	"testing"
)

// TestRules: Die festen Regeln finden Werte mit fester Form und lassen
// Ähnliches stehen (Datum, Version, ungültige Prüfsummen, Loopback).
func TestRules(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Schreib an anna.berg@example.org bitte", "Schreib an [EMAIL_1] bitte"},
		{"Ruf an: +49 170 1234567 oder 030/12345678", "Ruf an: [PHONE_1] oder [PHONE_2]"},
		{"IBAN DE89 3704 0044 0532 0130 00 überweisen", "IBAN [IBAN_1] überweisen"},
		{"Karte 4111 1111 1111 1111 und 4111 1111 1111 1112", "Karte [CARD_1] und 4111 1111 1111 1112"},
		{"Server 192.168.1.94 und 2a03:4000:f:15bd::1, lokal 127.0.0.1", "Server [IP_1] und [IP_2], lokal 127.0.0.1"},
		{"git clone https://max:geheim@git.example.org/repo.git", "git clone [URL_1]"},
		{"Termin am 2026-11-23, Version 1.27.2, Port 4711", "Termin am 2026-11-23, Version 1.27.2, Port 4711"},
	} {
		if got := New().Apply(tc.in); got != tc.want {
			t.Errorf("\n%q\n%q", got, tc.want)
		}
	}
	// Ungültige Prüfsumme: keine IBAN (Teile darf die Telefonregel verbergen).
	if got := New().Apply("IBAN DE00 3704 0044 0532 0130 00"); strings.Contains(got, "[IBAN") {
		t.Errorf("ungültige iban erkannt: %q", got)
	}
}

// TestNamedAndRevert: Namen nur als ganze Wörter, längere zuerst, gleiche
// Werte überall gleich; Revert stellt das Original her.
func TestNamedAndRevert(t *testing.T) {
	m := New()
	m.Add(Person, "Anna")
	m.Add(Person, "Anna Berg")
	m.Add(Org, "Berg GmbH")
	m.Add(Location, "x") // zu kurz, ignoriert
	in := "Anna Berg von der Berg GmbH. Anna kommt zur Annahme. Mail: anna@berg.de"
	out := m.Apply(in)
	want := "[PERSON_2] von der [ORG_1]. [PERSON_1] kommt zur Annahme. Mail: [EMAIL_1]"
	if out != want {
		t.Fatalf("\n%q\n%q", out, want)
	}
	if again := m.Apply("Grüße an Anna Berg"); again != "Grüße an [PERSON_2]" {
		t.Fatalf("nicht gleich ersetzt: %q", again)
	}
	if back := m.Revert(out + " [PERSON_9]"); back != in+" [PERSON_9]" {
		t.Fatalf("%q", back)
	}
	if strings.Contains(m.Apply(out), "[[") {
		t.Fatal("platzhalter doppelt ersetzt")
	}
}

// TestNamedInsideFixedForm: Meldet das Modell einen Teil eines Werts fester
// Form als Namen (die Domain einer E-Mail-Adresse als Ort, eine Zahlenfolge
// der IBAN), wird trotzdem der ganze Wert ersetzt; vom Rest bleibt nichts
// stehen. Fund beim Test von reduced über Standorte.
func TestNamedInsideFixedForm(t *testing.T) {
	m := New()
	m.Add(Location, "beispiel-mail.de")
	m.Add(Person, "Wendel")
	in := "Bestätigung an k.wendel@beispiel-mail.de, Lastschrift von DE89 3704 0044 0532 0130 00. Frau Wendel wohnt in beispiel-mail.de"
	want := "Bestätigung an [EMAIL_1], Lastschrift von [IBAN_1]. Frau [PERSON_1] wohnt in [LOCATION_1]"
	m.Add(Term, "0532")
	if out := m.Apply(in); out != want {
		t.Fatalf("\n%q\n%q", out, want)
	} else if back := m.Revert(out); back != in {
		t.Fatalf("%q", back)
	}
}

// TestNameParts: Ein erkannter mehrteiliger Personenname schützt auch seine
// Teile („Frau Wendel“, „Jonas“); Titel und Anreden bleiben stehen, und jeder
// Teil kommt in der Antwort zurück. Fund beim Test von reduced über Standorte.
func TestNameParts(t *testing.T) {
	m := New()
	m.Add(Person, "Katharina Wendel")
	m.Add(Person, "Dr. Jonas Albers")
	m.Add(Person, "Lu Xi") // zu kurze Teile: nur der ganze Name
	in := "Sehr geehrte Frau Wendel, Ihr Termin bei Dr. Albers (Jonas Albers) steht. Gruß an Katharina Wendel und Lu Xi, nicht an Lu."
	out := m.Apply(in)
	for _, s := range []string{"Wendel", "Albers", "Jonas", "Katharina", "Xi"} {
		if strings.Contains(out, s) {
			t.Errorf("%q steht noch in %q", s, out)
		}
	}
	for _, s := range []string{"Frau [PERSON_", "Dr. [PERSON_", ", nicht an Lu."} {
		if !strings.Contains(out, s) {
			t.Errorf("%q fehlt in %q", s, out)
		}
	}
	if back := m.Revert(out); back != in {
		t.Fatalf("\n%q\n%q", back, in)
	}
	if got := nameParts("Prof. Dr. med. Anna-Lena von Berg"); !slices.Equal(got, []string{"Anna-Lena", "Berg"}) {
		t.Errorf("namensteile: %q", got)
	}
}

// TestStream: Ein Platzhalter, der über mehrere Stücke verteilt ankommt, wird
// trotzdem zurückgetauscht; gewöhnliche eckige Klammern gehen durch.
func TestStream(t *testing.T) {
	m := New()
	m.Add(Person, "Anna Berg")
	m.Apply("Anna Berg")
	s := m.Stream()
	var out strings.Builder
	for _, c := range []string{"Hallo [PER", "SON_", "1], siehe [Quelle] und a[0", "] und [", "x"} {
		out.WriteString(s.Write(c))
	}
	out.WriteString(s.Flush())
	if out.String() != "Hallo Anna Berg, siehe [Quelle] und a[0] und [x" {
		t.Fatalf("%q", out.String())
	}
}

// TestView: Ein Teilauftrag sieht nur die Nummern seiner eigenen Angaben,
// ab 1; zurückgetauscht wird über die Zuordnung der ganzen Anfrage.
func TestView(t *testing.T) {
	m := New()
	m.Add(Person, "Anna Berg")
	m.Add(Person, "Jörg Brandt")
	m.Add(Org, "Brandt Logistik")
	_ = m.Apply("Anna Berg schreibt an Jörg Brandt von Brandt Logistik.")
	v := m.View()
	got := v.Apply("Mail an Jörg Brandt (Brandt Logistik), Kopie an jb@example.org.")
	if got != "Mail an [PERSON_1] ([ORG_1]), Kopie an [EMAIL_1]." {
		t.Fatalf("view: %q", got)
	}
	if again := v.Apply("Gruß an Jörg Brandt"); again != "Gruß an [PERSON_1]" {
		t.Fatalf("gleiche angabe, andere nummer: %q", again)
	}
	if r := v.Revert("Hallo [PERSON_1] von [ORG_1], [EMAIL_1], [PERSON_2]"); r != "Hallo Jörg Brandt von Brandt Logistik, jb@example.org, [PERSON_2]" {
		t.Fatalf("revert: %q", r)
	}
	s := v.Stream()
	if out := s.Write("Hallo [PERS") + s.Write("ON_1]!") + s.Flush(); out != "Hallo Jörg Brandt!" {
		t.Fatalf("stream: %q", out)
	}
	// Die globale Zuordnung bleibt unberührt (Anna Berg, Anna, Berg, dann
	// Jörg Brandt mit seinen Teilen).
	if r := m.Revert("[PERSON_4]"); r != "Jörg Brandt" {
		t.Fatalf("global: %q", r)
	}
}
