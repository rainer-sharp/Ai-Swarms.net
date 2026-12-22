// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Die meisten Tests laufen mit nachgebauten pdfinfo und pdftoppm, damit sie
// ohne poppler-utils (CI) und unabhängig von dessen Fassung laufen;
// TestRenderPoppler prüft den echten Aufruf, wo poppler installiert ist.

// fakeJPEG: ein kleines gültiges JPEG mit den Maßen w×h.
func fakeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(0, 0, color.Black)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type fake struct {
	dir string // enthält pdfinfo, pdftoppm und die Bilder
	log string // Aufrufe von pdftoppm, eine Zeile je Aufruf
}

// newFake legt die nachgebauten Programme an und stellt sie vor PATH.
// info ist die Ausgabe von pdfinfo; q90 und q60 sind die Bilder, die
// pdftoppm bei Qualität 90 und 60 liefert (nil: pdftoppm scheitert).
func newFake(t *testing.T, info string, q90, q60 []byte) *fake {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("nachgebaute programme als shell-skript")
	}
	f := &fake{dir: t.TempDir()}
	f.log = filepath.Join(f.dir, "aufrufe")
	write := func(name string, data []byte, perm os.FileMode) {
		if err := os.WriteFile(filepath.Join(f.dir, name), data, perm); err != nil {
			t.Fatal(err)
		}
	}
	write("info.txt", []byte(info), 0o600)
	// pdfinfo: nur Dateien, die mit %PDF beginnen, wie das echte.
	write("pdfinfo", []byte(`#!/bin/sh
head -c 4 "$1" | grep -q '^%PDF' || { echo "Syntax Error" >&2; exit 1; }
cat "`+filepath.Join(f.dir, "info.txt")+`"
`), 0o700)
	for q, img := range map[string][]byte{"90": q90, "60": q60} {
		if img != nil {
			write("q"+q+".jpg", img, 0o600)
		}
	}
	write("pdftoppm", []byte(`#!/bin/sh
echo "$*" >> "`+f.log+`"
for a; do last=$a; done
case "$*" in
*quality=90*) src="`+f.dir+`/q90.jpg" ;;
*) src="`+f.dir+`/q60.jpg" ;;
esac
[ -f "$src" ] || { echo "kaputt" >&2; exit 99; }
cp "$src" "$last.jpg"
`), 0o700)
	t.Setenv("PATH", f.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

func (f *fake) calls(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(f.log)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

var somePDF = []byte("%PDF-1.4\n%%EOF\n")

// TestRenderAllPages: ohne Seitenliste alle Seiten, mit Index, Maßen und
// JPEG; die temporäre Kopie des PDFs ist danach weg.
func TestRenderAllPages(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	f := newFake(t, "Title: x\nPages:           3\nPage size: 595 x 842 pts (A4)\n", fakeJPEG(t, 120, 80), nil)
	pages, n, err := Render(context.Background(), somePDF, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(pages) != 3 {
		t.Fatalf("%d seiten im pdf, %d gerendert", n, len(pages))
	}
	for i, p := range pages {
		if p.Index != i || p.Width != 120 || p.Height != 80 || p.Image.MIME != "image/jpeg" || len(p.Image.Data) == 0 {
			t.Fatalf("seite %d: %+v", i, p)
		}
	}
	calls := f.calls(t)
	if len(calls) != 3 {
		t.Fatalf("aufrufe %q", calls)
	}
	for i, c := range calls {
		want := fmt.Sprintf("-r %d -jpeg -jpegopt quality=90 -f %d -l %d -singlefile ", DPI, i+1, i+1)
		if !strings.HasPrefix(c, want) {
			t.Fatalf("aufruf %d: %q, erwartet %q…", i, c, want)
		}
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Fatalf("temporäre dateien übrig: %v", left)
	}
}

// TestRenderSelectedPages: Seiten werden ab 0 gezählt, pdftoppm ab 1.
func TestRenderSelectedPages(t *testing.T) {
	f := newFake(t, "Pages: 5\n", fakeJPEG(t, 10, 10), nil)
	pages, n, err := Render(context.Background(), somePDF, []int{4, 0}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if n != 5 || len(pages) != 2 || pages[0].Index != 4 || pages[1].Index != 0 {
		t.Fatalf("%d %+v", n, pages)
	}
	calls := f.calls(t)
	if len(calls) != 2 || !strings.Contains(calls[0], "-f 5 -l 5 ") || !strings.Contains(calls[1], "-f 1 -l 1 ") {
		t.Fatalf("aufrufe %q", calls)
	}
}

// TestRenderLimits: zu viele Seiten und Seiten außerhalb des PDFs werden
// abgelehnt, bevor gerendert wird.
func TestRenderLimits(t *testing.T) {
	f := newFake(t, "Pages: 3\n", fakeJPEG(t, 10, 10), nil)
	for name, c := range map[string]struct {
		pages []int
		max   int
		want  string
	}{
		"alle seiten über max":  {nil, 2, "3 seiten, höchstens 2"},
		"seitenliste über max":  {[]int{0, 1, 2}, 2, "3 seiten, höchstens 2"},
		"seite hinter dem ende": {[]int{3}, 10, "seite 3 gibt es nicht"},
		"negative seite":        {[]int{-1}, 10, "seite -1 gibt es nicht"},
	} {
		_, n, err := Render(context.Background(), somePDF, c.pages, c.max)
		if err == nil || !strings.Contains(err.Error(), c.want) || n != 3 {
			t.Errorf("%s: %d %v", name, n, err)
		}
	}
	if calls := f.calls(t); len(calls) != 0 {
		t.Fatalf("trotz ablehnung gerendert: %q", calls)
	}
}

// TestRenderUnreadable: Was pdfinfo nicht als PDF mit Seiten erkennt, ist ErrUnreadable.
func TestRenderUnreadable(t *testing.T) {
	for name, c := range map[string]struct {
		info string
		data []byte
	}{
		"kein pdf":         {"Pages: 1\n", []byte("hallo")},
		"keine seitenzahl": {"Title: x\n", somePDF},
		"null seiten":      {"Pages: 0\n", somePDF},
		"keine zahl":       {"Pages: viele\n", somePDF},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, c.info, fakeJPEG(t, 10, 10), nil)
			if _, _, err := Render(context.Background(), c.data, nil, 10); !errors.Is(err, ErrUnreadable) {
				t.Fatalf("%v", err)
			}
			if calls := f.calls(t); len(calls) != 0 {
				t.Fatalf("trotzdem gerendert: %q", calls)
			}
		})
	}
}

// TestRenderLowerQuality: Wäre das Seitenbild größer als
// protocol.MaxImageBytes, rendert pdftoppm die Seite mit Qualität 60 neu;
// ist auch das zu groß, scheitert die Seite.
func TestRenderLowerQuality(t *testing.T) {
	small := fakeJPEG(t, 30, 20)
	big := append(fakeJPEG(t, 30, 20), make([]byte, protocol.MaxImageBytes)...)
	f := newFake(t, "Pages: 1\n", big, small)
	pages, _, err := Render(context.Background(), somePDF, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pages[0].Image.Data, small) {
		t.Fatalf("%d bytes statt des bildes mit qualität 60", len(pages[0].Image.Data))
	}
	if calls := f.calls(t); len(calls) != 2 || !strings.Contains(calls[1], "quality=60") {
		t.Fatalf("aufrufe %q", calls)
	}

	newFake(t, "Pages: 1\n", big, big)
	if _, _, err := Render(context.Background(), somePDF, nil, 1); err == nil || !strings.Contains(err.Error(), "größer als") {
		t.Fatalf("zu großes bild angenommen: %v", err)
	}
}

// TestRenderErrors: Ein Fehler von pdftoppm oder ein Bild, das kein JPEG
// ist, nennt die Seite.
func TestRenderErrors(t *testing.T) {
	newFake(t, "Pages: 2\n", nil, nil)
	if _, _, err := Render(context.Background(), somePDF, []int{1}, 2); err == nil ||
		!strings.Contains(err.Error(), "seite 1: pdftoppm") || !strings.Contains(err.Error(), "kaputt") {
		t.Fatalf("fehler von pdftoppm: %v", err)
	}
	newFake(t, "Pages: 2\n", []byte("kein jpeg"), nil)
	if _, _, err := Render(context.Background(), somePDF, []int{1}, 2); err == nil || !strings.HasPrefix(err.Error(), "seite 1: ") {
		t.Fatalf("kein jpeg: %v", err)
	}
}

// TestRenderNoPoppler: Ohne pdfinfo und pdftoppm ErrNoPoppler.
func TestRenderNoPoppler(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if Available() {
		t.Fatal("verfügbar ohne programme")
	}
	if _, _, err := Render(context.Background(), somePDF, nil, 1); !errors.Is(err, ErrNoPoppler) {
		t.Fatalf("%v", err)
	}
}

// minimalPDF baut ein gültiges PDF mit Seiten der Größe w×h Punkt.
func minimalPDF(pages, w, h int) []byte {
	var b bytes.Buffer
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	var kids []string
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 3+i))
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages))
	for range pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] >>", w, h))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return b.Bytes()
}

// TestRenderPoppler: mit dem echten poppler, falls installiert.
func TestRenderPoppler(t *testing.T) {
	if !Available() {
		t.Skip("poppler-utils nicht installiert")
	}
	pages, n, err := Render(context.Background(), minimalPDF(2, 144, 72), nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	// 144 × 72 pt bei 150 dpi: 300 × 150 Pixel.
	if n != 2 || len(pages) != 2 || pages[1].Index != 1 || pages[0].Width != 300 || pages[0].Height != 150 {
		t.Fatalf("%d %+v", n, pages)
	}
	if _, _, err := Render(context.Background(), []byte("kein pdf"), nil, 5); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("kein pdf: %v", err)
	}
}
