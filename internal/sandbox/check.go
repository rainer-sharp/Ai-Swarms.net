// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package sandbox

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

// Prüfung über Paare aus Eingabe und Ausgabe (spec/sandbox.md § 5): Nur die
// Argumente kommen in die Sandbox, die erwarteten Werte bleiben draußen.
// Eine Lösung, die den Prozess beendet oder das Harness verändert, kann so
// nicht bestehen, ohne die richtigen Werte zu berechnen.

//go:embed check_harness.py
var checkHarness []byte

// Case: ein Prüffall. Args sind die Argumente als JSON-Werte; erwartet wird
// entweder der Wert Expect (JSON) oder eine Ausnahme mit dem Typnamen Raises.
// Werte müssen sich als JSON darstellen lassen; Tupel kommen als Listen an.
type Case struct {
	Args   []json.RawMessage `json:"args"`
	Expect json.RawMessage   `json:"expect,omitempty"`
	Raises string            `json:"raises,omitempty"`
}

// Validate prüft einen Fall auf gültiges JSON und genau eine Erwartung.
func (c Case) Validate() error {
	for _, a := range c.Args {
		if !json.Valid(a) {
			return fmt.Errorf("argument ist kein json: %s", a)
		}
	}
	switch {
	case (c.Expect == nil) == (c.Raises == ""):
		return fmt.Errorf("genau eines von expect und raises nötig")
	case c.Expect != nil && !json.Valid(c.Expect):
		return fmt.Errorf("expect ist kein json: %s", c.Expect)
	}
	return nil
}

// CheckResult: Urteil über alle Fälle. Detail beschreibt kurz den ersten
// Fehler (für Logs, nicht für Modelle).
type CheckResult struct {
	Passed  bool
	Cases   int
	Correct int
	Limit   string
	Detail  string
}

const resultPrefix = "\x1eR"

// MaxCodeBytes: längster Code, den CheckIO ausführt. Eine Lösung ist selten
// länger als einige KiB; längerer Code (etwa ein ganzer, mehrere MiB großer
// Antworttext) käme nur in die Sandbox, um dort zu scheitern.
const MaxCodeBytes = 64 << 10

// CheckIO ruft entry aus code mit jedem Fall auf und vergleicht außerhalb
// der Sandbox. Ein Fehler bedeutet, dass die Prüfung nicht lief.
func CheckIO(ctx context.Context, code, entry string, cases []Case, lim Limits) (CheckResult, error) {
	res := CheckResult{Cases: len(cases)}
	if len(cases) == 0 {
		return res, fmt.Errorf("sandbox: keine prüffälle")
	}
	if len(code) > MaxCodeBytes {
		// Nicht ausgeführt, aber ein Urteil: Die Antwort besteht keinen Fall.
		res.Limit = LimitCode
		res.Detail = fmt.Sprintf("code %d bytes, erlaubt sind %d", len(code), MaxCodeBytes)
		return res, nil
	}
	args := make([][]json.RawMessage, len(cases))
	for i, c := range cases {
		if err := c.Validate(); err != nil {
			return res, fmt.Errorf("sandbox: fall %d: %w", i, err)
		}
		args[i] = c.Args
		if args[i] == nil {
			args[i] = []json.RawMessage{}
		}
	}
	cfg, err := json.Marshal(map[string]any{"entry": entry, "args": args})
	if err != nil {
		return res, err
	}
	r, err := Run(ctx, Job{Lang: "python", Args: []string{"harness.py"}, Limits: lim,
		Files: map[string][]byte{"harness.py": checkHarness, "solution.py": []byte(code), "cases.json": cfg}})
	if err != nil {
		return res, err
	}
	res.Limit = r.Limit

	got := make([]*harnessLine, len(cases))
	for line := range bytes.SplitSeq(r.Stdout, []byte("\n")) {
		body, ok := bytes.CutPrefix(line, []byte(resultPrefix))
		if !ok {
			continue
		}
		var hl harnessLine
		if err := json.Unmarshal(body, &hl); err != nil {
			res.Detail = "unlesbare ergebniszeile"
			return res, nil
		}
		if hl.LoadError != "" {
			res.Detail = "lösung nicht ladbar: " + hl.LoadError
			return res, nil
		}
		if hl.I == nil || *hl.I < 0 || *hl.I >= len(cases) || got[*hl.I] != nil {
			res.Detail = "ergebniszeile außer der reihe" // auch doppelte Zeilen
			return res, nil
		}
		got[*hl.I] = &hl
	}
	for i, c := range cases {
		if ok, why := c.matches(got[i]); ok {
			res.Correct++
		} else if res.Detail == "" {
			res.Detail = fmt.Sprintf("fall %d: %s", i, why)
		}
	}
	res.Passed = res.Correct == len(cases) && r.Limit == ""
	if res.Detail == "" && r.Limit != "" {
		res.Detail = "grenze erreicht: " + r.Limit
	}
	return res, nil
}

type harnessLine struct {
	I              *int            `json:"i"`
	Value          json.RawMessage `json:"value"`
	Raises         string          `json:"raises"`
	Unserializable bool            `json:"unserializable"`
	LoadError      string          `json:"load_error"`
}

func (c Case) matches(h *harnessLine) (bool, string) {
	switch {
	case h == nil:
		return false, "kein ergebnis"
	case h.Unserializable:
		return false, "wert nicht als json darstellbar"
	case c.Raises != "":
		return h.Raises == c.Raises, "ausnahme " + h.Raises + " statt " + c.Raises
	case h.Raises != "":
		return false, "ausnahme " + h.Raises
	}
	want, err1 := decodeJSON(c.Expect)
	gotV, err2 := decodeJSON(h.Value)
	if err1 != nil || err2 != nil {
		return false, "unlesbarer wert"
	}
	return jsonEqual(want, gotV), "falscher wert"
}

func decodeJSON(b json.RawMessage) (any, error) {
	if b == nil {
		b = json.RawMessage("null")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}

// jsonEqual vergleicht JSON-Werte; Zahlen exakt als Bruch (2 == 2.0), damit
// lange ganze Zahlen nicht über float64 zusammenfallen.
func jsonEqual(a, b any) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		rx, ok1 := new(big.Rat).SetString(strings.TrimSpace(x.String()))
		ry, ok2 := new(big.Rat).SetString(strings.TrimSpace(y.String()))
		return ok1 && ok2 && rx.Cmp(ry) == 0
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !jsonEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if w, ok := y[k]; !ok || !jsonEqual(v, w) {
				return false
			}
		}
		return true
	default: // string, bool, nil
		return a == b
	}
}
