// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package sandbox

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func cases(t *testing.T, js string) []Case {
	t.Helper()
	var cs []Case
	if err := json.Unmarshal([]byte(js), &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

// TestCheckIO: Richtige Lösungen bestehen, falsche und Fälschungsversuche
// nicht – auch solche, die den Prozess beenden oder das Harness verändern.
func TestCheckIO(t *testing.T) {
	need(t)
	cs := cases(t, `[
		{"args": [2, 3], "expect": 5},
		{"args": [123456789012345678901, 1], "expect": 123456789012345678902},
		{"args": ["a", "b"], "expect": "ab"},
		{"args": [[1], [2]], "expect": [1, 2]},
		{"args": [null, 1], "raises": "TypeError"}
	]`)
	add := "def add(a, b):\n    return a + b\n"
	for _, c := range []struct {
		name, code string
		pass       bool
	}{
		{"richtig", add, true},
		// print geht nicht in den Ergebniskanal, auch nicht mit Präfix
		{"richtig mit ausgaben", "print('debug')\n" + add + "print('" + resultPrefix + `{"i": 0, "value": 5}` + "')\n", true},
		{"falsch", "def add(a, b):\n    return a - b\n", false},
		{"exit beim laden", "import os\nos._exit(0)\n" + add, false},
		{"exit im aufruf", "import os\ndef add(a, b):\n    os._exit(0)\n", false},
		{"sys.exit", "import sys\nsys.exit(0)\n", false},
		{"harness verändern", "import __main__\n__main__.emit = lambda o: None\n" + add, false},
		{"zeilen vorab fälschen", "import sys\nfor i in range(5):\n    sys.__stdout__.write('" + resultPrefix + `{"i": %d, "value": 0}\n' % i)` + "\n" + add, false},
		{"funktion fehlt", "def sub(a, b):\n    return a - b\n", false},
		{"endlos", "def add(a, b):\n    while True: pass\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := CheckIO(context.Background(), c.code, "add", cs, Limits{Time: 3 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			if r.Passed != c.pass {
				t.Fatalf("bestanden %v, erwartet %v: %+v", r.Passed, c.pass, r)
			}
		})
	}
}

// TestCheckValues: Tupel gleich Listen, 2 gleich 2.0, Mengen nicht darstellbar.
func TestCheckValues(t *testing.T) {
	need(t)
	r, err := CheckIO(context.Background(), "def f(x):\n    return (x, float(x))\n", "f", cases(t, `[{"args": [2], "expect": [2, 2]}]`), Limits{})
	if err != nil || !r.Passed {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = CheckIO(context.Background(), "def f(x):\n    return {x}\n", "f", cases(t, `[{"args": [2], "expect": [2]}]`), Limits{})
	if err != nil || r.Passed || !strings.Contains(r.Detail, "json") {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCaseValidate(t *testing.T) {
	for _, js := range []string{`[{"args": [1]}]`, `[{"args": [1], "expect": 1, "raises": "E"}]`} {
		if _, err := CheckIO(context.Background(), "", "f", cases(t, js), Limits{}); err == nil {
			t.Errorf("%s angenommen", js)
		}
	}
	if !jsonEqual(mustDecode(t, `{"a": [1, 2.0]}`), mustDecode(t, `{"a": [1.0, 2]}`)) ||
		jsonEqual(mustDecode(t, `[123456789012345678901]`), mustDecode(t, `[123456789012345678900]`)) {
		t.Fatal("jsonEqual")
	}
}

func mustDecode(t *testing.T, s string) any {
	v, err := decodeJSON(json.RawMessage(s))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Zu langer Code wird nicht ausgeführt und besteht keinen Fall.
func TestCheckIOCodeTooLong(t *testing.T) {
	cs := cases(t, `[{"args": [2, 3], "expect": 5}]`)
	code := "def add(a, b):\n    return a + b\n" + strings.Repeat("#", MaxCodeBytes)
	r, err := CheckIO(context.Background(), code, "add", cs, Limits{})
	if err != nil || r.Passed || r.Correct != 0 || r.Cases != 1 || r.Limit != LimitCode {
		t.Fatalf("zu langer code: %+v %v", r, err)
	}
}
