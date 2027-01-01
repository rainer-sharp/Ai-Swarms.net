// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package sandbox führt nicht vertrauenswürdigen Code aus: Antworten von
// Modellen mit Tests, später Generatoren und Code für andere
// (spec/sandbox.md). Stufe 1: Backend bwrap unter Linux. Der Code sieht nur
// /usr (nur lesbar) und sein eigenes Arbeitsverzeichnis, hat kein Netz, keine
// Umgebung und Grenzen für Zeit, Speicher, Ausgabe und Dateigröße.
package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Limits: Grenzen eines Jobs; Nullwerte bedeuten den Standard (§ 4.1).
type Limits struct {
	Time   time.Duration // Gesamtzeit
	CPU    time.Duration // CPU-Zeit; Standard: wie Time
	Memory int64         // Adressraum in Byte
	Output int           // je stdout und stderr in Byte
	Files  int64         // Größe des Arbeitsverzeichnisses (und /tmp) in Byte
}

// Standardgrenzen laut spec/sandbox.md § 4.1.
var DefaultLimits = Limits{Time: 10 * time.Second, Memory: 256 << 20, Output: 64 << 10, Files: 16 << 20}

func (l Limits) withDefaults() Limits {
	if l.Time <= 0 {
		l.Time = DefaultLimits.Time
	}
	if l.Memory <= 0 {
		l.Memory = DefaultLimits.Memory
	}
	if l.Output <= 0 {
		l.Output = DefaultLimits.Output
	}
	if l.Files <= 0 {
		l.Files = DefaultLimits.Files
	}
	if l.CPU <= 0 || l.CPU > l.Time {
		l.CPU = l.Time
	}
	return l
}

// Job: eine Ausführung. Lang ist zunächst nur "python"; Args gehen an den
// Interpreter, der immer isoliert startet (python3 -I). Files liegen im
// Arbeitsverzeichnis, das zugleich das aktuelle Verzeichnis ist.
type Job struct {
	Lang   string
	Files  map[string][]byte
	Args   []string
	Limits Limits
}

// Grenzen, die ein Job erreichen kann.
const (
	LimitTime   = "time"
	LimitMemory = "memory"
	LimitOutput = "output"
	LimitFiles  = "files"
	LimitCode   = "code" // CheckIO: Code länger als MaxCodeBytes, nicht ausgeführt
)

// Result: Ausgang eines Jobs. Exit ist -1, wenn der Prozess durch ein Signal
// endete (auch nach einer Grenze). Limit nennt die erreichte Grenze oder ist
// leer; die Erkennung von Speicher und Dateigröße stützt sich auf die
// Fehlermeldung des Interpreters und ist ein Hinweis, kein Urteil.
type Result struct {
	Exit      int
	Stdout    []byte
	Stderr    []byte
	Truncated bool // stdout oder stderr an der Grenze abgeschnitten
	Limit     string
	Duration  time.Duration
}

// ErrUnavailable: Auf diesem Rechner gibt es keine nutzbare Sandbox. Dann
// wird nichts ausgeführt, auch nicht ohne Sandbox.
var ErrUnavailable = errors.New("sandbox nicht verfügbar")

var (
	availOnce sync.Once
	availErr  error
)

// Available prüft einmal je Prozess, ob bwrap und python3 vorhanden sind und
// die Abschottung auf diesem System funktioniert (z. B. nicht durch
// AppArmor-Regeln für Namespaces verhindert wird).
func Available() error {
	availOnce.Do(func() {
		for _, p := range []string{"bwrap", "prlimit", "python3"} {
			if _, err := exec.LookPath(p); err != nil {
				availErr = fmt.Errorf("%w: %s fehlt", ErrUnavailable, p)
				return
			}
		}
		r, err := run(context.Background(), Job{Lang: "python", Args: []string{"-c", "pass"}, Limits: Limits{Time: 20 * time.Second}})
		if err != nil {
			availErr = fmt.Errorf("%w: %v", ErrUnavailable, err)
		} else if r.Exit != 0 {
			availErr = fmt.Errorf("%w: probe endete mit %d: %s", ErrUnavailable, r.Exit, strings.TrimSpace(string(r.Stderr)))
		}
	})
	return availErr
}

// Run führt den Job aus. Ein Fehler bedeutet, dass die Sandbox selbst nicht
// lief; ein Fehlschlag des Codes steht im Ergebnis.
func Run(ctx context.Context, j Job) (Result, error) {
	if err := Available(); err != nil {
		return Result{}, err
	}
	return run(ctx, j)
}

func run(ctx context.Context, j Job) (Result, error) {
	if j.Lang != "python" {
		return Result{}, fmt.Errorf("sandbox: sprache %q nicht unterstützt", j.Lang)
	}
	lim := j.Limits.withDefaults()
	var size int64
	for name, data := range j.Files {
		if name == "" || name != filepath.Base(name) || name == "." || name == ".." {
			return Result{}, fmt.Errorf("sandbox: ungültiger dateiname %q", name)
		}
		size += int64(len(data))
	}
	if size > lim.Files {
		return Result{}, fmt.Errorf("sandbox: dateien (%d byte) größer als die grenze %d", size, lim.Files)
	}

	// Dateien gehen über Dateideskriptoren hinein (bwrap --file); kein
	// Verzeichnis des Rechners wird beschreibbar eingebunden.
	staging, err := os.MkdirTemp("", "swarmainet-sandbox-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(staging)
	names := make([]string, 0, len(j.Files))
	for name := range j.Files {
		names = append(names, name)
	}
	slices.Sort(names)
	var extra []*os.File
	defer func() {
		for _, f := range extra {
			f.Close()
		}
	}()
	var fileArgs []string
	for i, name := range names {
		p := filepath.Join(staging, strconv.Itoa(i))
		if err := os.WriteFile(p, j.Files[name], 0o600); err != nil {
			return Result{}, err
		}
		f, err := os.Open(p)
		if err != nil {
			return Result{}, err
		}
		extra = append(extra, f)
		fileArgs = append(fileArgs, "--file", strconv.Itoa(3+i), "/work/"+name)
	}

	ctx, cancel := context.WithTimeout(ctx, lim.Time)
	defer cancel()
	stdout := &limitedWriter{limit: lim.Output, exceeded: cancel}
	stderr := &limitedWriter{limit: lim.Output, exceeded: cancel}
	cmd := exec.CommandContext(ctx, "bwrap", bwrapArgs(lim, fileArgs, j.Args)...)
	cmd.ExtraFiles = extra
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	start := time.Now()
	err = cmd.Run()
	res := Result{Exit: 0, Duration: time.Since(start), Stdout: stdout.buf.Bytes(), Stderr: stderr.buf.Bytes(),
		Truncated: stdout.over || stderr.over}
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.Exit = ee.ExitCode() // -1 nach Signal
	default:
		return res, fmt.Errorf("sandbox: %w", err)
	}
	switch {
	case res.Truncated:
		res.Limit = LimitOutput
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || signalled(ee, "cpu time limit exceeded", 24):
		res.Limit = LimitTime
	case bytes.Contains(res.Stderr, []byte("MemoryError")):
		res.Limit = LimitMemory
	case bytes.Contains(res.Stderr, []byte("No space left on device")) || bytes.Contains(res.Stderr, []byte("File too large")) ||
		signalled(ee, "file size limit exceeded", 25):
		res.Limit = LimitFiles
	}
	return res, nil
}

// signalled: Der Prozess endete durch das Signal sig. Direkt sieht Go das
// Signal; über bwrap kommt es als Exit-Code 128+sig an.
func signalled(ee *exec.ExitError, name string, sig int) bool {
	return ee != nil && (strings.Contains(strings.ToLower(ee.String()), name) || ee.ExitCode() == 128+sig)
}

// bwrapArgs: nur /usr lesbar (dazu /etc/alternatives: Debian legt dort
// Verweise auf Bibliotheken unter /usr ab, ohne sie lädt z. B. numpy nicht;
// fehlt das Verzeichnis, entfällt es), Arbeitsverzeichnis und /tmp als begrenzte
// tmpfs, alle Namespaces getrennt (auch Netz), keine weiteren User-Namespaces,
// keine Umgebung außer PATH, Grenzen über prlimit.
func bwrapArgs(lim Limits, fileArgs, args []string) []string {
	files := strconv.FormatInt(lim.Files, 10)
	// weiche Grenze schickt SIGXCPU (erkennbar), die harte eine Sekunde später SIGKILL
	soft := int(math.Ceil(lim.CPU.Seconds()))
	cpu := strconv.Itoa(soft) + ":" + strconv.Itoa(soft+1)
	a := []string{
		"--ro-bind", "/usr", "/usr", "--ro-bind-try", "/etc/alternatives", "/etc/alternatives",
		"--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--symlink", "usr/bin", "/bin",
		"--proc", "/proc", "--dev", "/dev",
		"--size", files, "--tmpfs", "/tmp",
		"--size", files, "--tmpfs", "/work",
	}
	a = append(a, fileArgs...)
	a = append(a,
		"--chdir", "/work",
		"--unshare-all", "--unshare-user", "--disable-userns", "--die-with-parent", "--new-session",
		"--clearenv", "--setenv", "PATH", "/usr/bin",
		"--", "prlimit", "--as="+strconv.FormatInt(lim.Memory, 10), "--cpu="+cpu, "--fsize="+files,
		"python3", "-I")
	return append(a, args...)
}

// limitedWriter behält die ersten limit Byte; darüber hinaus wird der Job
// abgebrochen, damit ein Prozess den Knoten nicht mit Ausgabe überschwemmt.
type limitedWriter struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int
	over     bool
	exceeded func()
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.limit - w.buf.Len(); len(p) > room {
		w.buf.Write(p[:max(room, 0)])
		if !w.over {
			w.over = true
			w.exceeded()
		}
		return len(p), nil
	}
	return w.buf.Write(p)
}
