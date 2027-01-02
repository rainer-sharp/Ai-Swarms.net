// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package config

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// TestKeysDocumented: Jeder Schlüssel der Konfiguration steht in beiden
// Fassungen der Anleitung, im Abschnitt oder in der Tabellenzeile seines
// Bereichs.
func TestKeysDocumented(t *testing.T) {
	var keys []string
	var walk func(reflect.Type, string)
	walk = func(ty reflect.Type, prefix string) {
		for ty.Kind() == reflect.Pointer || ty.Kind() == reflect.Slice || ty.Kind() == reflect.Map {
			ty = ty.Elem()
		}
		if ty.Kind() != reflect.Struct {
			return
		}
		for i := range ty.NumField() {
			name, _, _ := strings.Cut(ty.Field(i).Tag.Get("yaml"), ",")
			if name == "" || name == "-" {
				continue
			}
			keys = append(keys, prefix+name)
			walk(ty.Field(i).Type, prefix+name+".")
		}
	}
	walk(reflect.TypeOf(Config{}), "")
	if len(keys) < 150 {
		t.Fatalf("nur %d schlüssel gefunden", len(keys))
	}
	code := regexp.MustCompile("`[^`\n]+`")
	for _, file := range []string{"../../docs/configuration.md", "../../docs/de/configuration.md"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// Text je Bereich: seine Zeile der ersten Tabelle und sein Abschnitt.
		area := map[string]string{}
		for i, sec := range strings.Split(string(data), "\n## ") {
			if i == 0 {
				for _, line := range strings.Split(sec, "\n") {
					if f := strings.SplitN(line, "`", 3); len(f) == 3 && f[0] == "| " {
						area[f[1]] += strings.Join(code.FindAllString(line, -1), " ")
					}
				}
				continue
			}
			title, _, _ := strings.Cut(sec, "\n")
			for a := range area {
				if strings.Contains(title, "`"+a+".") || strings.Contains(title, "`"+a+"[") || a == "backends" && strings.Contains(title, "`skills`") {
					area[a] += strings.Join(code.FindAllString(sec, -1), " ")
				}
			}
		}
		for _, k := range keys {
			top, _, _ := strings.Cut(k, ".")
			last := k[strings.LastIndexByte(k, '.')+1:]
			if !regexp.MustCompile(`(?:^|[^a-z0-9_])` + last + `(?:$|[^a-z0-9_])`).MatchString(area[top]) {
				t.Errorf("%s: %s fehlt", file, k)
			}
		}
	}
}
