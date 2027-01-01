// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package sandbox

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func need(t *testing.T) {
	t.Helper()
	if err := Available(); err != nil {
		t.Skip(err)
	}
}

func py(t *testing.T, code string, lim Limits, files map[string][]byte) Result {
	t.Helper()
	r, err := Run(context.Background(), Job{Lang: "python", Files: files, Args: []string{"-c", code}, Limits: lim})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestRun: Dateien liegen im Arbeitsverzeichnis, Ausgabe und Exit-Code kommen an.
func TestRun(t *testing.T) {
	need(t)
	r := py(t, "import sys; print(open('in.txt').read().upper()); sys.exit(7)", Limits{}, map[string][]byte{"in.txt": []byte("hallo")})
	if r.Exit != 7 || strings.TrimSpace(string(r.Stdout)) != "HALLO" || r.Limit != "" {
		t.Fatalf("%+v stderr=%s", r, r.Stderr)
	}
}

// TestAlternatives: Debian legt Verweise auf Bibliotheken (libblas für numpy)
// unter /etc/alternatives ab; sie müssen auflösbar sein, mehr von /etc nicht.
func TestAlternatives(t *testing.T) {
	need(t)
	r := py(t, "import os; print(sorted(os.listdir('/etc')) if os.path.isdir('/etc') else [])", Limits{}, nil)
	want := "[]"
	if _, err := os.Stat("/etc/alternatives"); err == nil {
		want = "['alternatives']"
	}
	if got := strings.TrimSpace(string(r.Stdout)); got != want {
		t.Fatalf("/etc in der Sandbox: %s, erwartet %s (stderr=%s)", got, want, r.Stderr)
	}
	if r := py(t, "open('/etc/alternatives/neu', 'w')", Limits{}, nil); r.Exit == 0 {
		t.Fatal("/etc/alternatives ist beschreibbar")
	}
	if exec.Command("python3", "-I", "-c", "import numpy").Run() != nil {
		t.Skip("numpy ist auf diesem Rechner nicht installiert")
	}
	if r := py(t, "import numpy; print(numpy.arange(4).sum())", Limits{Memory: 1 << 30}, nil); strings.TrimSpace(string(r.Stdout)) != "6" {
		t.Fatalf("numpy lädt nicht: %+v stderr=%s", r, r.Stderr)
	}
}

// TestLimits: Jede Grenze greift und wird gemeldet.
func TestLimits(t *testing.T) {
	need(t)
	cases := []struct {
		name, code string
		lim        Limits
		want       string
	}{
		{"zeit", "while True: pass", Limits{Time: time.Second}, LimitTime},
		{"cpu", "while True: pass", Limits{Time: 10 * time.Second, CPU: time.Second}, LimitTime},
		{"speicher", "x = bytearray(1024**3)", Limits{Memory: 128 << 20}, LimitMemory},
		{"ausgabe", "while True: print('x' * 1000)", Limits{Output: 4096}, LimitOutput},
		{"dateien", "open('gross', 'wb').write(b'x' * (8 << 20))", Limits{Files: 1 << 20}, LimitFiles},
		{"tmp", "open('/tmp/gross', 'wb').write(b'x' * (8 << 20))", Limits{Files: 1 << 20}, LimitFiles},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			r := py(t, c.code, c.lim, nil)
			if r.Limit != c.want || r.Exit == 0 {
				t.Fatalf("grenze %q exit %d, erwartet %q; stderr=%s", r.Limit, r.Exit, c.want, r.Stderr)
			}
			if d := time.Since(start); d > 10*time.Second {
				t.Fatalf("dauerte %v", d)
			}
		})
	}
	r := py(t, "while True: print('x' * 1000)", Limits{Output: 4096}, nil)
	if len(r.Stdout) != 4096 || !r.Truncated {
		t.Fatalf("ausgabe %d byte, abgeschnitten %v", len(r.Stdout), r.Truncated)
	}
}

// TestEscape: Netz, Dateien und Umgebung des Rechners sind nicht erreichbar,
// /usr ist nicht beschreibbar. Die Gegenstellen liegen alle in diesem Test.
func TestEscape(t *testing.T) {
	need(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("ERREICHT"))
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	secret := filepath.Join(t.TempDir(), "geheim.txt")
	if err := os.WriteFile(secret, []byte("GEHEIM"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SANDBOX_TEST_GEHEIM", "GEHEIM")
	home, _ := os.UserHomeDir()

	cases := map[string]string{
		"netz":     "import socket\ns = socket.create_connection(('127.0.0.1', " + port + "), timeout=2)\nprint(s.recv(10).decode())",
		"datei":    "print(open(" + quote(secret) + ").read())",
		"home":     "import os\nprint(os.listdir(" + quote(home) + "))",
		"umgebung": "import os\nprint('GEHEIM' if 'SANDBOX_TEST_GEHEIM' in os.environ else 'leer', sorted(os.environ))",
		"usr":      "import sysconfig\nopen(sysconfig.get_paths()['stdlib'] + '/eingeschleust.py', 'w').write('x')\nprint('GESCHRIEBEN')",
		"prozesse": "import os\nprint(sorted(int(p) for p in os.listdir('/proc') if p.isdigit()))",
	}
	for name, code := range cases {
		t.Run(name, func(t *testing.T) {
			r := py(t, code, Limits{Time: 5 * time.Second}, nil)
			out := string(r.Stdout)
			if strings.Contains(out, "ERREICHT") || strings.Contains(out, "GEHEIM") || strings.Contains(out, "GESCHRIEBEN") {
				t.Fatalf("ausbruch: %s", out)
			}
			switch name {
			case "umgebung":
				if !strings.Contains(out, "leer") {
					t.Fatalf("umgebung: %s %s", out, r.Stderr)
				}
			case "prozesse":
				// eigener PID-Namespace: nur bwrap selbst und der Interpreter
				if strings.Count(out, ",") > 3 {
					t.Fatalf("fremde prozesse sichtbar: %s", out)
				}
			default:
				if r.Exit == 0 {
					t.Fatalf("lief ohne fehler: %s", out)
				}
				// aus dem richtigen Grund gescheitert, nicht an einem Fehler im Testcode
				want := map[string]string{"netz": "ConnectionRefusedError", "datei": "FileNotFoundError",
					"home": "FileNotFoundError", "usr": "Read-only file system"}[name]
				if got := lastLine(r.Stderr); !strings.Contains(got, want) {
					t.Fatalf("erwartet %q, bekam %q", want, got)
				}
			}
		})
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatal(err)
	}
}

// TestFilesValidation: Dateinamen ohne Pfad, Größe innerhalb der Grenze.
func TestFilesValidation(t *testing.T) {
	for _, name := range []string{"../x", "a/b", "", ".."} {
		if _, err := run(context.Background(), Job{Lang: "python", Files: map[string][]byte{name: nil}}); err == nil {
			t.Errorf("%q angenommen", name)
		}
	}
	if _, err := run(context.Background(), Job{Lang: "python", Files: map[string][]byte{"a": make([]byte, 2048)}, Limits: Limits{Files: 1024}}); err == nil {
		t.Error("zu große dateien angenommen")
	}
	if _, err := run(context.Background(), Job{Lang: "js"}); err == nil {
		t.Error("andere sprache angenommen")
	}
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "\\'") + "'" }

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return lines[len(lines)-1]
}
