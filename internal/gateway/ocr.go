// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // Maße der Bilder (DecodeConfig)
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"slices"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/pdf"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Texterkennung (POST /v1/ocr) im Format der Mistral-OCR-API, wie Open WebUI
// sie mit der Engine „Mistral OCR“ und „Base64 verwenden“ aufruft
// (spec/ocr.md § 2). PDFs rendert das Gateway seitenweise (pdftoppm); jede
// Seite wird ein Teilauftrag.

// OCRBackend: Knoten, die Texterkennung vermitteln.
type OCRBackend interface {
	OCR(ctx context.Context, req orchestrator.OCRRequest) (*orchestrator.OCRAnswer, error)
}

// maxOCRBody: größte Anfrage, das Dokument in Base64 mit etwas Rand.
const maxOCRBody = protocol.MaxOCRBytes/3*4 + 1<<20

type ocrRequest struct {
	Model    string      `json:"model"`
	Document ocrDocument `json:"document"`
	Pages    []int       `json:"pages"`
}

type ocrDocument struct {
	Type        string          `json:"type"`
	DocumentURL string          `json:"document_url"`
	ImageURL    json.RawMessage `json:"image_url"` // Zeichenkette oder {"url": …}
}

// url: die Adresse des Dokuments, je nach Typ.
func (d ocrDocument) url() (string, error) {
	switch d.Type {
	case "document_url":
		return d.DocumentURL, nil
	case "image_url":
		var s string
		if err := json.Unmarshal(d.ImageURL, &s); err == nil {
			return s, nil
		}
		var obj struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(d.ImageURL, &obj); err != nil {
			return "", errors.New("document.image_url: zeichenkette oder objekt mit url erwartet")
		}
		return obj.URL, nil
	}
	return "", fmt.Errorf("document.type %q: erwartet document_url oder image_url", d.Type)
}

// dataURL zerlegt eine Data-URL mit Base64. Links auf andere Server holt
// der Knoten nicht.
func dataURL(u string) (string, []byte, error) {
	rest, ok := strings.CutPrefix(u, "data:")
	if !ok {
		return "", nil, errors.New("das dokument muss als data-url mit base64 kommen; links auf andere server holt der knoten nicht " +
			"(in open webui „base64 verwenden“ einschalten)")
	}
	meta, enc, ok := strings.Cut(rest, ",")
	mime, isB64 := strings.CutSuffix(meta, ";base64")
	if !ok || !isB64 {
		return "", nil, errors.New("data-url ohne base64")
	}
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	data, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", nil, fmt.Errorf("data-url: %w", err)
	}
	return strings.ToLower(mime), data, nil
}

type ocrPageOut struct {
	Index      int            `json:"index"`
	Markdown   string         `json:"markdown"`
	Images     []any          `json:"images"`
	Dimensions map[string]int `json:"dimensions"`
}

type ocrPageError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

func ocr(b Backend, w http.ResponseWriter, r *http.Request) {
	ob, ok := b.(OCRBackend)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("texterkennung nicht verfügbar"))
		return
	}
	var req ocrRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxOCRBody)).Decode(&req); err != nil {
		code := http.StatusBadRequest
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			code, err = http.StatusRequestEntityTooLarge, fmt.Errorf("dokument größer als %d MiB", protocol.MaxOCRBytes>>20)
		}
		writeErr(w, code, err)
		return
	}
	u, err := req.Document.url()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	mime, data, err := dataURL(u)
	switch {
	case err != nil:
		writeErr(w, http.StatusBadRequest, err)
		return
	case len(data) == 0:
		writeErr(w, http.StatusBadRequest, errors.New("dokument ist leer"))
		return
	case len(data) > protocol.MaxOCRBytes:
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Errorf("dokument größer als %d MiB", protocol.MaxOCRBytes>>20))
		return
	}
	var pages []pdf.Page
	dpi := 0
	switch {
	case mime == "application/pdf":
		want := slices.Compact(slices.Sorted(slices.Values(req.Pages))) // in Seitenreihenfolge, jede einmal
		pages, _, err = pdf.Render(r.Context(), data, want, protocol.MaxOCRPages)
		switch {
		case errors.Is(err, pdf.ErrNoPoppler):
			writeErr(w, http.StatusNotImplemented, err)
			return
		case err != nil:
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		dpi = pdf.DPI
	case slices.Contains(protocol.ImageMIME, mime):
		if len(req.Pages) > 0 && !slices.Equal(req.Pages, []int{0}) {
			writeErr(w, http.StatusBadRequest, errors.New("ein bild hat nur die seite 0"))
			return
		}
		if len(data) > protocol.MaxImageBytes {
			writeErr(w, http.StatusRequestEntityTooLarge, fmt.Errorf("bild größer als %d bytes; bitte verkleinern oder als jpeg schicken", protocol.MaxImageBytes))
			return
		}
		p := pdf.Page{Image: protocol.Image{MIME: mime, Data: data}}
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			p.Width, p.Height = cfg.Width, cfg.Height
		}
		pages = []pdf.Page{p}
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("format %q: erwartet pdf, png, jpeg, webp oder gif", mime))
		return
	}
	imgs := make([]protocol.Image, len(pages))
	for i, p := range pages {
		imgs[i] = p.Image
	}
	ans, err := ob.OCR(r.Context(), orchestrator.OCRRequest{Model: req.Model, Pages: imgs,
		Privacy: protocol.PrivacyClass(r.Header.Get("X-SwarmAiNet-Privacy"))})
	if err != nil {
		code := http.StatusBadGateway
		switch {
		case errors.Is(err, orchestrator.ErrOCRInput), errors.Is(err, orchestrator.ErrPrivacy):
			code = http.StatusBadRequest
		case errors.Is(err, orchestrator.ErrUnknownOCRModel):
			code = http.StatusNotFound
		}
		writeErr(w, code, err)
		return
	}
	out := make([]ocrPageOut, len(pages))
	var pageErrs []ocrPageError
	for i, p := range pages {
		out[i] = ocrPageOut{Index: p.Index, Markdown: ans.Pages[i].Text, Images: []any{},
			Dimensions: map[string]int{"dpi": dpi, "width": p.Width, "height": p.Height}}
		if e := ans.Pages[i].Error; e != "" {
			pageErrs = append(pageErrs, ocrPageError{Index: p.Index, Error: e})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pages": out, "model": ans.Model,
		"usage_info": map[string]int{"pages_processed": len(pages), "doc_size_bytes": len(data)},
		"swarmainet": struct {
			*orchestrator.OCRAnswer
			PageErrors []ocrPageError `json:"page_errors,omitempty"`
		}{ans, pageErrs},
	})
}
