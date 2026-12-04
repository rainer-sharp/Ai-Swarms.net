// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package bench

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPartValueAndNumbers(t *testing.T) {
	answer := "Here you go.\n\nAnswer 1: 41\n**Answer 2:** 1,814,400 seconds\n- Answer 3: `Tungsten`\n> Antwort 4: 22,1 l\nAnswer 1: 42"
	for n, want := range map[int]string{1: "42", 2: "1,814,400 seconds", 3: "Tungsten", 4: "22,1 l"} {
		if got, ok := partValue(answer, n); !ok || got != want {
			t.Errorf("teil %d: %q %v, erwartet %q", n, got, ok, want)
		}
	}
	if _, ok := partValue(answer, 5); ok {
		t.Error("teil 5 gefunden")
	}
	for in, want := range map[string]float64{"1,814,400": 1814400, "22,1 l": 22.1, "39.78 €": 39.78, "-3": -3, "1,234.5": 1234.5, "0.3125.": 0.3125} {
		if got, ok := parseNumber(in); !ok || got != want {
			t.Errorf("%q: %v %v, erwartet %v", in, got, ok, want)
		}
	}
	if !numberCorrect(Part{Answer: "28.27"}, "28.27") || numberCorrect(Part{Answer: "28.27"}, "28.274") ||
		!numberCorrect(Part{Answer: "28.27", Tolerance: 0.01}, "28.274") {
		t.Error("toleranz")
	}
	// Lange ganze Zahlen exakt: float64 hielte beide für gleich.
	long := Part{Answer: "18256104265513790932", Tolerance: 0.5}
	if !numberCorrect(long, "18,256,104,265,513,790,932") || numberCorrect(long, "18256104265513790933") {
		t.Error("lange zahl nicht exakt")
	}
	if !numberCorrect(Part{Answer: "-4742760792330206938"}, "-4742760792330206938") ||
		numberCorrect(Part{Answer: "-4742760792330206938"}, "4742760792330206938") {
		t.Error("vorzeichen")
	}
}

// TestDraftTaskSet: Der Entwurf lädt, und eine vollständige Antwort auf
// mix/04 wird je Teil richtig bewertet, eine teilweise falsche nicht.
func TestDraftTaskSet(t *testing.T) {
	tasks, _, err := LoadTasks(filepath.Join("..", "..", "bench", "tasks-mix-draft.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 10 {
		t.Fatalf("%d aufgaben", len(tasks))
	}
	i := slices.IndexFunc(tasks, func(x Task) bool { return x.ID == "mix/04" })
	task := tasks[i]
	needBwrap(t)
	good := "The total is 5.4.\n\n```python\ndef total_cost(csv_text: str) -> float:\n    total = 0.0\n" +
		"    for line in csv_text.strip().splitlines()[1:]:\n        _, qty, price = line.split(',')\n        total += int(qty) * float(price)\n" +
		"    return total\n```\n\nAnswer 1: 5.4\nAnswer 3: **melon**\n"
	parts, err := GradeParts(context.Background(), task, good, nil)
	if err != nil || !slices.Equal(parts, []bool{true, true, true}) {
		t.Fatalf("richtige antwort: %v %v", parts, err)
	}
	bad := strings.Replace(strings.Replace(good, "Answer 3: **melon**", "Answer 3: apple", 1), "int(qty) * float(price)", "int(qty)", 1)
	if parts, _ = GradeParts(context.Background(), task, bad, nil); !slices.Equal(parts, []bool{true, false, false}) {
		t.Fatalf("falsche antwort: %v", parts)
	}
	var res Result
	if solved(context.Background(), task, good, &res, nil) != true || len(res.PartKinds) != 3 || res.PartKinds[1] != PartCode {
		t.Fatalf("solved: %+v", res)
	}
}

func TestLoadTasksMultiValidation(t *testing.T) {
	for name, line := range map[string]string{
		"ohne teile":     `{"id":"m","kind":"multi","prompt":"p"}`,
		"doppeltes n":    `{"id":"m","kind":"multi","prompt":"p","parts":[{"n":1,"kind":"number","answer":"1"},{"n":1,"kind":"number","answer":"2"}]}`,
		"code ohne test": `{"id":"m","kind":"multi","prompt":"p","parts":[{"n":1,"kind":"code","entry_point":"f"}]}`,
		"keine zahl":     `{"id":"m","kind":"multi","prompt":"p","parts":[{"n":1,"kind":"number","answer":"viele"}]}`,
		"muster":         `{"id":"m","kind":"multi","prompt":"p","parts":[{"n":1,"kind":"text","pattern":"("}]}`,
		"art":            `{"id":"m","kind":"multi","prompt":"p","parts":[{"n":1,"kind":"bild"}]}`,
	} {
		path := filepath.Join(t.TempDir(), "t.jsonl")
		if err := os.WriteFile(path, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := LoadTasks(path); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// TestPartAnalysis: Teile je Art und Abdeckung gegenüber den Einzelmodellen.
func TestPartAnalysis(t *testing.T) {
	kinds := []string{PartCode, PartNumber, PartText}
	r := func(run, task string, swarm bool, parts ...bool) Result {
		res := Result{Run: run, TaskID: task, Kind: KindMulti, Samples: 1, Parts: parts, PartKinds: kinds}
		res.Solved = !slices.Contains(parts, false)
		if swarm {
			res.SwarmTask = "t-" + task
		}
		return res
	}
	results := []Result{
		r("team", "a", true, true, true, true), r("team", "b", true, true, true, true), r("team", "c", true, false, true, true),
		r("coder", "a", false, true, false, true), r("coder", "b", false, true, true, true), r("coder", "c", false, true, false, false),
		r("general", "a", false, false, true, true), r("general", "b", false, false, true, true), r("general", "c", false, false, true, true),
		{Run: "team", TaskID: "x", Kind: KindCode, Solved: true}, // andere Art: nicht mitgezählt
	}
	got := PartAnalysis(results)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	team, coder := got[0], got[1]
	if team.Solved != 2 || team.PartsRight != 8 || team.ByKind[PartCode] != [2]int{2, 3} || team.Coverage != 1 {
		t.Fatalf("team: %+v", team) // a löst kein Einzelmodell, b löst coder
	}
	if coder.Coverage != -1 || coder.Solved != 1 {
		t.Fatalf("coder: %+v", coder)
	}
}

// TestAnswerLinesInCode: Zeilen „Answer <n>:“ im Code-Block (so schreiben es
// kleine Modelle oft) machen den Code nicht ungültig; Python-Namen wie
// answer1 bleiben.
func TestAnswerLinesInCode(t *testing.T) {
	answer := "```python\ndef f():\n    answer1 = 5\n    return answer1\n\n# Output\nAnswer 1: [('a', 3)]\n**Answer 2:** 960\n```"
	code := multiCode(answer)
	if strings.Contains(code, "Answer 1") || strings.Contains(code, "960") || !strings.Contains(code, "answer1 = 5") {
		t.Fatalf("code:\n%s", code)
	}
	if v, ok := partValue(answer, 2); !ok || v != "960" {
		t.Fatalf("wert aus dem block: %q %v", v, ok)
	}
}

// TestReplBlockInCode: Ein Block mit Beispielaufruf im Interpreter („>>>“)
// gehört nicht zum Code; Doctests im Docstring der Funktion bleiben.
func TestReplBlockInCode(t *testing.T) {
	answer := "```python\ndef f(s):\n    \"\"\"\n    >>> f('a')\n    'a'\n    \"\"\"\n    return s\n```\n\nExample:\n```python\n>>> f(\"x\")\n\"x\"\n```"
	code := multiCode(answer)
	if strings.Contains(code, `>>> f("x")`) || !strings.Contains(code, ">>> f('a')") || !strings.Contains(code, "return s") {
		t.Fatalf("code:\n%s", code)
	}
}

// TestImageTasks: Der Bild-Entwurf lädt; Bilder gehen als image_url-Teile
// ans Gateway; ungültige Bilder lehnt LoadTasks ab.
func TestImageTasks(t *testing.T) {
	tasks, _, err := LoadTasks(filepath.Join("..", "..", "bench", "tasks-mix-images-draft.jsonl"))
	if err != nil || len(tasks) != 6 || len(tasks[0].Images) != 1 || tasks[0].Images[0].MIME != "image/png" {
		t.Fatalf("%v %d", err, len(tasks))
	}
	m := chatMessage(tasks[0])
	parts, ok := m["content"].([]map[string]any)
	if !ok || len(parts) != 2 || parts[1]["type"] != "image_url" ||
		!strings.HasPrefix(parts[1]["image_url"].(map[string]string)["url"], "data:image/png;base64,iVBOR") {
		t.Fatalf("nachricht: %v", m["content"])
	}
	if s, ok := chatMessage(Task{Prompt: "p"})["content"].(string); !ok || s != "p" {
		t.Fatal("ohne bild")
	}
	path := filepath.Join(t.TempDir(), "t.jsonl")
	bad := `{"id":"m","kind":"multi","prompt":"p","parts":[{"n":1,"kind":"number","answer":"1"}],"images":[{"mime":"image/svg+xml","data":"PHN2Zy8+"}]}`
	if err := os.WriteFile(path, []byte(bad+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadTasks(path); err == nil {
		t.Fatal("svg angenommen")
	}
}

// TestImageParts: Bilder kommen als data-URL aus der Antwort, der Reihe
// nach an die Bildteile; der Prüfer entscheidet mit YES/NO. Ohne Bild ist
// der Teil falsch.
func TestImageParts(t *testing.T) {
	judged := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		judged++
		verdict := "NO"
		if strings.Contains(string(body), base64.StdEncoding.EncodeToString([]byte("rotes-rad"))) && strings.Contains(string(body), "red bicycle") {
			verdict = "Yes."
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + verdict + `"}}]}`))
	}))
	defer srv.Close()
	judge := &Judge{URL: srv.URL, Model: "vision"}
	task := Task{ID: "gen", Kind: KindMulti, Parts: []Part{
		{N: 1, Kind: PartNumber, Answer: "3"},
		{N: 2, Kind: PartImage, Criteria: "a red bicycle"},
		{N: 3, Kind: PartImage, Criteria: "a red bicycle"},
	}}
	img := func(s string) string { return "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(s)) }
	answer := "Answer 1: 3\n\n![Bild 1](" + img("rotes-rad") + ")\n\n![Bild 2](" + img("blaues-auto") + ")"
	parts, err := GradeParts(context.Background(), task, answer, judge)
	if err != nil || !slices.Equal(parts, []bool{true, true, false}) || judged != 2 {
		t.Fatalf("%v %v, %d prüfungen", parts, err, judged)
	}
	if parts, _ := GradeParts(context.Background(), task, "Answer 1: 3", judge); !slices.Equal(parts, []bool{true, false, false}) {
		t.Fatalf("ohne bild: %v", parts)
	}
	if got := answerImages("x data:image/gif;base64,R0lG y ![a](data:image/svg+xml;base64,PHN2Zz4=)"); len(got) != 1 || got[0].MIME != "image/gif" {
		t.Fatalf("bilder: %+v", got)
	}
}

// TestGradePartsCases: Code-Teile mit Paaren aus Eingabe und Ausgabe; eine
// Antwort, die den Prozess mit Exit 0 beendet, besteht nicht (mit tests
// bestünde sie).
func TestGradePartsCases(t *testing.T) {
	needBwrap(t)
	var cases []sandbox.Case
	if err := json.Unmarshal([]byte(`[{"args": ["abc"], "expect": "cba"}, {"args": [""], "expect": ""}]`), &cases); err != nil {
		t.Fatal(err)
	}
	task := Task{ID: "c", Kind: KindMulti, Parts: []Part{{N: 1, Kind: PartCode, EntryPoint: "rev", Cases: cases}}}
	if err := checkParts(task.Parts); err != nil {
		t.Fatal(err)
	}
	for answer, want := range map[string]bool{
		"```python\ndef rev(s):\n    return s[::-1]\n```":          true,
		"```python\ndef rev(s):\n    return s\n```":                false,
		"```python\nimport os\nos._exit(0)\ndef rev(s): pass\n```": false,
	} {
		got, err := GradeParts(context.Background(), task, answer, nil)
		if err != nil || got[0] != want {
			t.Errorf("%q: %v %v, erwartet %v", answer, got, err, want)
		}
	}
	// zum Vergleich: Mit assert-Tests besteht dieselbe Fälschung (bekannte
	// Grenze, deshalb nur für eigene Modelle)
	task.Parts[0].Cases, task.Parts[0].Tests = nil, "def check(f):\n    assert f('abc') == 'cba'\n"
	if got, _ := GradeParts(context.Background(), task, "```python\nimport os\nos._exit(0)\ndef rev(s): pass\n```", nil); !got[0] {
		t.Fatal("assert-tests: fälschung erkannt, kommentar und spec anpassen")
	}
}
