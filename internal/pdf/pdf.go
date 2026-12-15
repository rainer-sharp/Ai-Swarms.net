// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package pdf rendert die Seiten eines PDFs als Bilder für die Texterkennung
// (spec/ocr.md § 3). Dazu braucht es pdfinfo und pdftoppm (poppler-utils).
package pdf

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// DPI: Auflösung der Seitenbilder. 150 dpi reichen für normalen Druck;
// oberhalb von etwa 200 dpi verkleinert Ollama das Bild ohnehin (spec/ocr.md § 7).
const DPI = 150

// ErrNoPoppler: pdfinfo oder pdftoppm fehlen.
var ErrNoPoppler = errors.New("für pdfs werden pdfinfo und pdftoppm gebraucht (paket poppler-utils)")

// ErrUnreadable: pdfinfo erkennt die Datei nicht als PDF.
var ErrUnreadable = errors.New("pdf nicht lesbar")

// pageTimeout: Zeitgrenze für das Rendern einer Seite.
const pageTimeout = time.Minute

// Available: pdfinfo und pdftoppm sind installiert.
func Available() bool {
	_, e1 := exec.LookPath("pdfinfo")
	_, e2 := exec.LookPath("pdftoppm")
	return e1 == nil && e2 == nil
}

// Page: Bild einer Seite mit Maßen.
type Page struct {
	Index  int // ab 0
	Image  protocol.Image
	Width  int
	Height int
}

func count(ctx context.Context, path string) (int, error) {
	out, err := exec.CommandContext(ctx, "pdfinfo", path).Output()
	if err != nil {
		return 0, ErrUnreadable
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "Pages:"); ok {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < 1 {
				return 0, ErrUnreadable
			}
			return n, nil
		}
	}
	return 0, ErrUnreadable
}

func tempPDF(data []byte) (dir, path string, err error) {
	dir, err = os.MkdirTemp("", "swarmainet-pdf-")
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return dir, path, nil
}

// Render rendert die genannten Seiten (ab 0; nil: alle, höchstens max) als
// JPEG. PNG wäre bei Scans zehnmal langsamer und fünfmal größer (1,4 s und
// 840 KB je verrauschter A4-Seite statt 0,04 s und 140 KB), bei gleichem
// erkanntem Text (spec/ocr.md § 7). Wäre eine Seite größer als
// protocol.MaxImageBytes, wird sie mit geringerer Qualität gerendert.
func Render(ctx context.Context, data []byte, pages []int, max int) ([]Page, int, error) {
	if !Available() {
		return nil, 0, ErrNoPoppler
	}
	dir, path, err := tempPDF(data)
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(dir)
	n, err := count(ctx, path)
	if err != nil {
		return nil, 0, err
	}
	if pages == nil {
		for i := range n {
			pages = append(pages, i)
		}
	}
	if len(pages) > max {
		return nil, n, fmt.Errorf("%d seiten, höchstens %d je anfrage", len(pages), max)
	}
	out := make([]Page, 0, len(pages))
	for _, p := range pages {
		if p < 0 || p >= n {
			return nil, n, fmt.Errorf("seite %d gibt es nicht (das pdf hat %d seiten, gezählt ab 0)", p, n)
		}
		img, err := renderPage(ctx, path, dir, p)
		if err != nil {
			return nil, n, fmt.Errorf("seite %d: %w", p, err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(img.Data))
		if err != nil {
			return nil, n, fmt.Errorf("seite %d: %w", p, err)
		}
		out = append(out, Page{Index: p, Image: img, Width: cfg.Width, Height: cfg.Height})
	}
	return out, n, nil
}

func renderPage(ctx context.Context, path, dir string, p int) (protocol.Image, error) {
	for _, q := range []int{90, 60} {
		pctx, cancel := context.WithTimeout(ctx, pageTimeout)
		prefix := filepath.Join(dir, "seite")
		pg := strconv.Itoa(p + 1)
		cmd := exec.CommandContext(pctx, "pdftoppm", "-r", strconv.Itoa(DPI), "-jpeg", "-jpegopt", "quality="+strconv.Itoa(q),
			"-f", pg, "-l", pg, "-singlefile", path, prefix)
		msg, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			return protocol.Image{}, fmt.Errorf("pdftoppm: %v: %s", err, strings.TrimSpace(string(msg)))
		}
		data, err := os.ReadFile(prefix + ".jpg")
		if err != nil {
			return protocol.Image{}, err
		}
		if len(data) <= protocol.MaxImageBytes {
			return protocol.Image{MIME: "image/jpeg", Data: data}, nil
		}
	}
	return protocol.Image{}, fmt.Errorf("seitenbild größer als %d bytes", protocol.MaxImageBytes)
}
