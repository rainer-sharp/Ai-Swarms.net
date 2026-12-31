// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/pseudo"
)

var reducedDir = staticDir{
	{ID: "eigen", Local: true, Family: "mistral", Skills: []string{"general"}},
	{ID: "vertraut", PeerID: "p1", Trusted: true, Family: "llama", Skills: []string{"general"}},
	{ID: "fremd", PeerID: "p9", Family: "qwen", Skills: []string{"general"}},
}

const reducedQuestion = "Schreib Anna Berg (anna.berg@example.org) von Projekt Falke eine Absage."

// detectAnna: Erkennung durch das eigene Modell; „Erfunden“ steht nicht im
// Text und darf nicht übernommen werden.
func detectAnna(t Task) (string, error) {
	if t.Role != protocol.RoleRouter {
		return "Antwort von eigen", nil
	}
	return `{"entities":[{"text":"Anna Berg","kind":"PERSON"},{"text":"Erfunden","kind":"PERSON"}]}`, nil
}

func reducedRun(t *testing.T, fn map[string]func(Task) (string, error), agents []string, stream func(Event)) (*Answer, error) {
	t.Helper()
	o := &Orchestrator{Dir: reducedDir, Exec: &streamExec{fakeExec{fn: fn}}}
	return o.Run(context.Background(), Request{
		Messages: []protocol.ChatMessage{{Role: "user", Content: reducedQuestion}},
		Pattern:  PatternSingle, Privacy: protocol.PrivacyReduced, Agents: agents,
		PseudonymizeTerms: []string{"Projekt Falke"}, Stream: stream,
	})
}

// TestReducedPseudonymizesStrangers: Ein fremder Agent sieht nur Platzhalter
// und den Hinweis dazu; seine Antwort kommt mit den Originalen zurück, auch
// im Stream. Erkannt hat das eigene Modell, die Liste kam dazu.
func TestReducedPseudonymizesStrangers(t *testing.T) {
	var seen string
	fn := map[string]func(Task) (string, error){
		"eigen": detectAnna,
		"fremd": func(t Task) (string, error) {
			for _, m := range t.Messages {
				seen += m.Content + "\n"
			}
			return "Liebe [PERSON_1], zu [TERM_1] schreibe ich an [EMAIL_1].", nil
		},
	}
	ev := &events{}
	ans, err := reducedRun(t, fn, []string{"fremd"}, ev.add)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"Anna Berg", "anna.berg@example.org", "Projekt Falke"} {
		if strings.Contains(seen, leak) {
			t.Fatalf("fremder sieht %q:\n%s", leak, seen)
		}
	}
	if !strings.Contains(seen, "Schreib [PERSON_1] ([EMAIL_1]) von [TERM_1] eine Absage.") || !strings.Contains(seen, pseudo.Hint) {
		t.Fatalf("fremder sieht:\n%s", seen)
	}
	want := "Liebe Anna Berg, zu Projekt Falke schreibe ich an anna.berg@example.org."
	if ans.Content != want || ev.content.String() != want {
		t.Fatalf("antwort %q, stream %q", ans.Content, ev.content.String())
	}
	if len(ans.Steps) != 2 || ans.Steps[0].Role != protocol.RoleRouter || ans.Steps[0].AgentID != "eigen" {
		t.Fatalf("schritte %+v", ans.Steps)
	}
	if !strings.Contains(ev.reasoning.String(), "Für fremde Knoten werden 4 Namen, Firmen, Orte und eigene Begriffe ersetzt") {
		t.Fatalf("denkphase %q", ev.reasoning.String())
	}
}

// TestReducedTrustedSeesOriginal: Vertraute Agenten bekommen das Original,
// ohne Erkennungsschritt.
func TestReducedTrustedSeesOriginal(t *testing.T) {
	var seen string
	fn := map[string]func(Task) (string, error){
		"eigen":    func(Task) (string, error) { return "", errors.New("erkennung nicht nötig") },
		"vertraut": func(t Task) (string, error) { seen = t.Messages[len(t.Messages)-1].Content; return "ok", nil },
	}
	ans, err := reducedRun(t, fn, []string{"vertraut"}, nil)
	if err != nil || seen != reducedQuestion || len(ans.Steps) != 1 {
		t.Fatalf("%v %q %+v", err, seen, ans.Steps)
	}
}

// TestReducedWithoutDetectionStaysTrusted: Scheitert die Erkennung, bekommt
// kein fremder Agent etwas; mit nur Fremden ist das ein Fehler der
// Freigabeklasse (400), kein Ausfall.
func TestReducedWithoutDetectionStaysTrusted(t *testing.T) {
	called := false
	fn := map[string]func(Task) (string, error){
		"eigen": func(Task) (string, error) { return "das ist kein json", nil },
		"fremd": func(Task) (string, error) { called = true; return "x", nil },
	}
	_, err := reducedRun(t, fn, []string{"fremd"}, nil)
	if called || !errors.Is(err, ErrPrivacy) || !strings.Contains(err.Error(), "freigabeklasse reduced") {
		t.Fatalf("fremd aufgerufen %v, fehler %v", called, err)
	}
}

// TestReducedAudioStaysTrusted: Eine Aufnahme lässt sich nicht
// pseudonymisieren und geht bei reduced nie an Fremde.
func TestReducedAudioStaysTrusted(t *testing.T) {
	dir := staticDir{{ID: "whisper", PeerID: "p9", Family: "whisper", Skills: []string{SkillTranscribe}}}
	called := false
	o := &Orchestrator{Dir: dir, Exec: &fakeExec{fn: map[string]func(Task) (string, error){
		"whisper": func(Task) (string, error) { called = true; return "text", nil },
	}}}
	_, err := o.Run(context.Background(), Request{Privacy: protocol.PrivacyReduced,
		Audio: &protocol.Audio{Data: []byte("RIFF"), Filename: "a.wav"}})
	if called || !errors.Is(err, ErrPrivacy) {
		t.Fatalf("fremd aufgerufen %v, fehler %v", called, err)
	}
}

// TestParseEntitiesStrict: Nur eine Antwort nach Schema zählt; fehlt
// entities oder hat ein Pflichtfeld den falschen Typ, gilt die Erkennung als
// gescheitert. Eine leere Liste heißt „nichts gefunden“.
func TestParseEntitiesStrict(t *testing.T) {
	for in, want := range map[string]int{
		`{"entities":[]}`: 0,
		`Hier: {"entities":[{"text":" Anna Berg ","kind":"PERSON"},{"text":"Ulm","kind":"LOCATION"}]}`: 2,
		`{"entities":[{"text":"","kind":"ORG"}]}`:                                                      0,
	} {
		got, err := parseEntities(in)
		if err != nil || len(got) != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, in := range []string{
		`{}`, `{"entities":null}`, `{"entities":"Anna"}`, `{"entities":{"text":"Anna"}}`, `{"names":[]}`,
		`{"entities":[{"text":"Anna"}]}`, `{"entities":[{"kind":"PERSON"}]}`, `{"entities":[{"text":3,"kind":"PERSON"}]}`,
		`{"entities":[{"text":"Anna","kind":"DATE"}]}`, `{"entities":[{"text":"Anna","kind":"TERM"}]}`,
		`{"entities":["Anna"]}`, `kein json`,
	} {
		if got, err := parseEntities(in); err == nil {
			t.Errorf("%s angenommen: %v", in, got)
		}
	}
}

// TestReducedMissingEntitiesStaysTrusted: Eine Erkennung ohne entities ist
// keine Freigabe – Fremde bekommen nichts.
func TestReducedMissingEntitiesStaysTrusted(t *testing.T) {
	called := false
	fn := map[string]func(Task) (string, error){
		"eigen": func(Task) (string, error) { return `{"result":"keine namen"}`, nil },
		"fremd": func(Task) (string, error) { called = true; return "x", nil },
	}
	_, err := reducedRun(t, fn, []string{"fremd"}, nil)
	if called || !errors.Is(err, ErrPrivacy) {
		t.Fatalf("fremd aufgerufen %v, fehler %v", called, err)
	}
}

// TestChunks: Abschnitte sind höchstens n Bytes lang, gültiges UTF-8, decken
// den ganzen Text ab, und jeder Name an einer Grenze steht in einem
// Abschnitt vollständig.
func TestChunks(t *testing.T) {
	name := "Jürgen Ölmüller-Straßenkötter"
	var b strings.Builder
	for i := 0; b.Len() < 5000; i++ {
		switch i % 3 {
		case 0:
			b.WriteString("äöü€𝄞 ") // Mehrbyte-Zeichen
		case 1:
			b.WriteString(name + " ")
		default:
			b.WriteString(strings.Repeat("x", i%40) + "\n")
		}
	}
	long := strings.Repeat("ß", 3000) // ohne Leerraum und Zeilenumbruch
	for _, s := range []string{b.String(), long, long + " " + name + " " + long} {
		for _, n := range []int{97, 500, 1200} {
			cs := chunks(s, n, 60)
			for i, c := range cs {
				if len(c) > n || !utf8.ValidString(c) || c == "" {
					t.Fatalf("n=%d abschnitt %d: länge %d, utf-8 %v", n, i, len(c), utf8.ValidString(c))
				}
			}
			// alles abgedeckt: der Text ergibt sich aus den Abschnitten
			if !strings.HasPrefix(s, cs[0]) || !strings.HasSuffix(s, cs[len(cs)-1]) {
				t.Fatalf("n=%d: anfang oder ende fehlt", n)
			}
			pos := 0
			for _, c := range cs {
				i := strings.Index(s[pos:], c)
				if i < 0 {
					t.Fatalf("n=%d: abschnitt nicht in folge", n)
				}
				pos += i + 1
			}
			// jedes Vorkommen des Namens steht ganz in einem Abschnitt
			want, got := strings.Count(s, name), 0
			for _, c := range cs {
				got += strings.Count(c, name)
			}
			if got < want {
				t.Fatalf("n=%d: name %d-mal im text, nur %d-mal ganz in abschnitten", n, want, got)
			}
		}
	}
	if cs := chunks("kurz", 100, 30); len(cs) != 1 || cs[0] != "kurz" {
		t.Fatalf("%q", cs)
	}
}

// resultExec: Ausführung, die ein ganzes Ergebnis liefert (mit Aufrufen).
type resultExec map[string]func(Task) protocol.Result

func (x resultExec) Execute(_ context.Context, a Agent, t Task) (protocol.Result, error) {
	res := x[a.ID](t)
	res.Role = t.Role
	return res, nil
}

// TestReducedToolsWholeSubtask: Bei reduced mit Werkzeugen sieht ein Fremder
// weder in den Werkzeugdefinitionen noch in Argumenten (auch maskiert) oder
// JSON-Ergebnissen ein Original. Das Gerüst der Werkzeuge bleibt gültig, und
// Argumente seiner Aufrufe kommen als gültiges JSON mit den Originalen zurück,
// auch wenn ein Original Anführungszeichen enthält.
func TestReducedToolsWholeSubtask(t *testing.T) {
	tools := json.RawMessage(`[{"type":"function","function":{"name":"send_mail",` +
		`"description":"Schickt Post im Auftrag von Anna Berg.","parameters":{"type":"object","required":["name","team"],` +
		`"properties":{"name":{"type":"string","description":"Empfänger, etwa Anna Berg","enum":["Anna Berg","Ulm"]},` +
		`"team":{"type":"string"}}}}}]`)
	msgs := []protocol.ChatMessage{
		{Role: "user", Content: "Schick die Unterlagen weiter."},
		{Role: "assistant", ToolCalls: []protocol.ToolCall{{ID: "c1", Type: "function", Function: protocol.ToolFunction{
			Name: "lookup", Arguments: `{"who":"J\u00fcrgen M\u00fcller","team":"Team \"Nord\""}`}}}},
		{Role: "tool", ToolCallID: "c1", Content: `{"mail":"juergen@example.org","boss":"Anna Berg"}`},
	}
	var seen Task
	ex := resultExec{
		"eigen": func(Task) protocol.Result {
			return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK,
				Content: `{"entities":[{"text":"Anna Berg","kind":"PERSON"},{"text":"Jürgen Müller","kind":"PERSON"},{"text":"Ulm","kind":"LOCATION"}]}`}}
		},
		"fremd": func(t Task) protocol.Result {
			seen = t
			// Der Fremde ruft das Werkzeug mit den Platzhaltern auf, die er sah.
			return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, ToolCalls: []protocol.ToolCall{{
				ID: "c2", Type: "function", Function: protocol.ToolFunction{Name: "send_mail", Arguments: t.Messages[2].ToolCalls[0].Function.Arguments}}}}}
		},
	}
	dir := staticDir{
		{ID: "eigen", Local: true, Family: "mistral", Skills: []string{"general"}},
		{ID: "fremd", PeerID: "p9", Family: "qwen", Skills: []string{"general"}, Tools: true, ToolsAllow: []string{"send_mail", "lookup"}},
	}
	o := &Orchestrator{Dir: dir, Exec: ex}
	ans, err := o.Run(context.Background(), Request{Messages: msgs, Tools: tools, Pattern: PatternSingle,
		Privacy: protocol.PrivacyReduced, Agents: []string{"fremd"}, PseudonymizeTerms: []string{`Team "Nord"`}})
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	all.Write(seen.Tools)
	all.WriteString(seen.JSONSchema)
	for _, m := range seen.Messages {
		all.WriteString(m.Content)
		for _, c := range m.ToolCalls {
			all.WriteString(c.Function.Arguments)
		}
	}
	for _, leak := range []string{"Anna Berg", "Müller", `M\u00fcller`, "Ulm", "juergen@example.org", "Nord"} {
		if strings.Contains(all.String(), leak) {
			t.Fatalf("fremder sieht %q:\n%s", leak, all.String())
		}
	}
	// Gerüst unverändert: Name, Typen, Pflichtfelder
	var def []struct {
		Function struct {
			Name       string `json:"name"`
			Parameters struct {
				Type       string                     `json:"type"`
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal(seen.Tools, &def); err != nil || len(def) != 1 || def[0].Function.Name != "send_mail" ||
		def[0].Function.Parameters.Type != "object" || strings.Join(def[0].Function.Parameters.Required, ",") != "name,team" ||
		len(def[0].Function.Parameters.Properties) != 2 {
		t.Fatalf("werkzeug verändert: %v %s", err, seen.Tools)
	}
	if !strings.Contains(string(seen.Tools), `"enum":["[PERSON_`) {
		t.Fatalf("enum nicht ersetzt: %s", seen.Tools)
	}
	// Rücktausch als gültiges JSON mit den Originalen
	if len(ans.ToolCalls) != 1 {
		t.Fatalf("aufrufe %+v", ans.ToolCalls)
	}
	var back map[string]string
	if err := json.Unmarshal([]byte(ans.ToolCalls[0].Function.Arguments), &back); err != nil ||
		back["who"] != "Jürgen Müller" || back["team"] != `Team "Nord"` {
		t.Fatalf("rücktausch %q: %v", ans.ToolCalls[0].Function.Arguments, err)
	}
}

// TestReducedInvalidToolArgsStayTrusted: Ungültiges JSON in Argumenten lässt
// sich nicht sicher ersetzen; der Teilauftrag geht nicht an Fremde.
func TestReducedInvalidToolArgsStayTrusted(t *testing.T) {
	called := false
	ex := resultExec{
		"eigen": func(Task) protocol.Result {
			return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: `{"entities":[]}`}}
		},
		"fremd": func(Task) protocol.Result { called = true; return protocol.Result{} },
	}
	dir := staticDir{
		{ID: "eigen", Local: true, Family: "mistral", Skills: []string{"general"}},
		{ID: "fremd", PeerID: "p9", Family: "qwen", Skills: []string{"general"}, Tools: true, ToolsAllow: []string{"send_mail", "lookup"}},
	}
	o := &Orchestrator{Dir: dir, Exec: ex}
	_, err := o.Run(context.Background(), Request{Pattern: PatternSingle, Privacy: protocol.PrivacyReduced, Agents: []string{"fremd"},
		Tools: json.RawMessage(`[{"type":"function","function":{"name":"lookup"}}]`),
		Messages: []protocol.ChatMessage{{Role: "user", Content: "weiter"},
			{Role: "assistant", ToolCalls: []protocol.ToolCall{{ID: "c1", Type: "function", Function: protocol.ToolFunction{Name: "lookup", Arguments: `{"who": Anna`}}}},
			{Role: "tool", ToolCallID: "c1", Content: "nichts"}}})
	if called || !errors.Is(err, ErrPrivacy) {
		t.Fatalf("fremd aufgerufen %v, fehler %v", called, err)
	}
}

// TestReducedSecrets: Ein Passwort, das nur der Verlauf als solches benennt,
// sieht ein Fremder auch in der gekürzten Aufgabe nicht; in der Antwort steht
// es wieder.
func TestReducedSecrets(t *testing.T) {
	var seen string
	fn := map[string]func(Task) (string, error){
		"eigen": func(t Task) (string, error) {
			if strings.Contains(t.Messages[0].Content, "nur das Nötigste") {
				return `{"task":"Warum scheitert die Anmeldung mit Sommer2026! am Server?"}`, nil
			}
			return `{"entities":[]}`, nil
		},
		"fremd": func(t Task) (string, error) {
			for _, m := range t.Messages {
				seen += m.Content + "\n"
			}
			return "Prüfe, ob [SECRET_1] stimmt.", nil
		},
	}
	o := &Orchestrator{Dir: reducedDir, Exec: &fakeExec{fn: fn}}
	ans, err := o.Run(context.Background(), Request{Pattern: PatternSingle, Privacy: protocol.PrivacyReduced, Agents: []string{"fremd"},
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Mein Passwort: Sommer2026!"}, {Role: "assistant", Content: "Gut."},
			{Role: "user", Content: "Warum geht die Anmeldung nicht?"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(seen, "Sommer2026") || !strings.Contains(seen, "Anmeldung mit [SECRET_1] am Server") {
		t.Fatalf("fremder sieht:\n%s", seen)
	}
	if ans.Content != "Prüfe, ob Sommer2026! stimmt." {
		t.Fatalf("antwort %q", ans.Content)
	}
}

// TestReducedSecretsInToolJSON: In JSON benennt der Name des Felds das
// Geheimnis; ersetzt wird es überall in der Anfrage.
func TestReducedSecretsInToolJSON(t *testing.T) {
	var seen string
	ex := resultExec{
		"eigen": func(Task) protocol.Result {
			return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: `{"entities":[]}`}}
		},
		"fremd": func(t Task) protocol.Result {
			for _, m := range t.Messages {
				seen += m.Content
				for _, c := range m.ToolCalls {
					seen += c.Function.Arguments
				}
			}
			return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: "fertig"}}
		},
	}
	dir := staticDir{
		{ID: "eigen", Local: true, Family: "mistral", Skills: []string{"general"}},
		{ID: "fremd", PeerID: "p9", Family: "qwen", Skills: []string{"general"}, Tools: true, ToolsAllow: []string{"lookup"}},
	}
	o := &Orchestrator{Dir: dir, Exec: ex}
	_, err := o.Run(context.Background(), Request{Pattern: PatternSingle, Privacy: protocol.PrivacyReduced, Agents: []string{"fremd"},
		Tools: json.RawMessage(`[{"type":"function","function":{"name":"lookup"}}]`),
		Messages: []protocol.ChatMessage{{Role: "user", Content: "weiter mit zaunk\u00f6nig"},
			{Role: "assistant", ToolCalls: []protocol.ToolCall{{ID: "c1", Type: "function", Function: protocol.ToolFunction{Name: "lookup", Arguments: `{"db_password":"zaunk\u00f6nig","user":"max"}`}}}},
			{Role: "tool", ToolCallID: "c1", Content: `{"auth":{"client_secret":"abcd1234efgh"}}`}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"zaunk", "abcd1234efgh"} {
		if strings.Contains(seen, leak) {
			t.Fatalf("fremder sieht %q: %s", leak, seen)
		}
	}
	if !strings.Contains(seen, `"user":"max"`) {
		t.Fatalf("zu viel ersetzt: %s", seen)
	}
}
