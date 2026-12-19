// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/pdf"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type ocrBackend struct {
	fakeBackend
	last orchestrator.OCRRequest
	err  error
	// fail: Seiten (Position in der Anfrage), die ohne Text zurückkommen.
	fail map[int]bool
}

// OCR: Text je Seite = Format und Größe des Bilds.
func (e *ocrBackend) OCR(_ context.Context, r orchestrator.OCRRequest) (*orchestrator.OCRAnswer, error) {
	e.last = r
	if e.err != nil {
		return nil, e.err
	}
	ans := &orchestrator.OCRAnswer{TaskID: "t1", Model: "swarmainet"}
	for i, p := range r.Pages {
		pg := orchestrator.OCRPage{Index: i, Text: fmt.Sprintf("%s %d", p.MIME, len(p.Data))}
		if e.fail[i] {
			pg = orchestrator.OCRPage{Index: i, Error: "abgebrochen"}
			ans.Failed++
		}
		ans.Pages = append(ans.Pages, pg)
	}
	return ans, nil
}

func postOCR(t *testing.T, b Backend, body any, header ...string) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/ocr", bytes.NewReader(raw))
	req.RemoteAddr, req.Host = "127.0.0.1:5000", "127.0.0.1:7711"
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	Handler(b, testToken).ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func testPNG(w, h int) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)))
	return buf.Bytes()
}

// tinyPDF: ein gültiges PDF mit n leeren A4-Seiten.
func tinyPDF(n int) []byte {
	var objs []string
	kids := make([]string, n)
	for i := range n {
		kids[i] = fmt.Sprintf("%d 0 R", 3+i)
	}
	objs = append(objs, "<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	for range n {
		objs = append(objs, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>")
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

func dataURLOf(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func TestOCREndpointImage(t *testing.T) {
	b := &ocrBackend{}
	img := testPNG(40, 30)
	code, out := postOCR(t, b, map[string]any{"model": "mistral-ocr-latest", "include_image_base64": false,
		"document": map[string]any{"type": "image_url", "image_url": dataURLOf("image/png", img)}}, "X-SwarmAiNet-Privacy", "local")
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	if b.last.Model != "mistral-ocr-latest" || b.last.Privacy != protocol.PrivacyLocal || len(b.last.Pages) != 1 || b.last.Pages[0].MIME != "image/png" {
		t.Fatalf("anfrage %+v", b.last)
	}
	pages := out["pages"].([]any)
	p := pages[0].(map[string]any)
	dims := p["dimensions"].(map[string]any)
	if len(pages) != 1 || p["index"] != 0.0 || p["markdown"] != fmt.Sprintf("image/png %d", len(img)) || dims["width"] != 40.0 || dims["height"] != 30.0 {
		t.Fatalf("antwort %v", out)
	}
	usage := out["usage_info"].(map[string]any)
	if usage["pages_processed"] != 1.0 || usage["doc_size_bytes"] != float64(len(img)) || out["model"] != "swarmainet" {
		t.Fatalf("antwort %v", out)
	}
	// image_url als Objekt
	code, _ = postOCR(t, b, map[string]any{"document": map[string]any{"type": "image_url", "image_url": map[string]string{"url": dataURLOf("image/jpeg", []byte("jpg"))}}})
	if code != http.StatusOK || b.last.Pages[0].MIME != "image/jpeg" {
		t.Fatalf("objekt: %d %+v", code, b.last)
	}
}

func TestOCREndpointPDF(t *testing.T) {
	if !pdf.Available() {
		t.Skip("pdfinfo/pdftoppm fehlen")
	}
	b := &ocrBackend{fail: map[int]bool{1: true}}
	doc := map[string]any{"type": "document_url", "document_url": dataURLOf("application/pdf", tinyPDF(3))}
	code, out := postOCR(t, b, map[string]any{"model": "glm-ocr", "document": doc})
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	pages := out["pages"].([]any)
	if len(pages) != 3 || len(b.last.Pages) != 3 {
		t.Fatalf("seiten %v", out)
	}
	for i, x := range pages {
		p := x.(map[string]any)
		dims := p["dimensions"].(map[string]any)
		// A4 bei 150 dpi: 1240 × 1754 (pdftoppm rundet auf)
		if p["index"] != float64(i) || dims["dpi"] != 150.0 || dims["width"].(float64) < 1239 || dims["height"].(float64) < 1753 {
			t.Fatalf("seite %d: %v", i, p)
		}
		if i == 1 && p["markdown"] != "" || i != 1 && !strings.HasPrefix(p["markdown"].(string), "image/jpeg ") {
			t.Fatalf("seite %d: %v", i, p)
		}
	}
	sw := out["swarmainet"].(map[string]any)
	if errs := sw["page_errors"].([]any); len(errs) != 1 || errs[0].(map[string]any)["index"] != 1.0 || sw["failed_pages"] != 1.0 {
		t.Fatalf("seitenfehler %v", sw)
	}
	// Ausgewählte Seiten, in Seitenreihenfolge und jede einmal.
	b.fail = nil
	doc2 := map[string]any{"model": "glm-ocr", "document": doc, "pages": []int{2, 0, 2}}
	if code, out = postOCR(t, b, doc2); code != http.StatusOK || len(b.last.Pages) != 2 {
		t.Fatalf("auswahl: %d %v", code, out)
	}
	if p := out["pages"].([]any); p[0].(map[string]any)["index"] != 0.0 || p[1].(map[string]any)["index"] != 2.0 {
		t.Fatalf("auswahl: %v", p)
	}
	if code, _ = postOCR(t, b, map[string]any{"document": doc, "pages": []int{3}}); code != http.StatusBadRequest {
		t.Fatalf("seite außerhalb: %d", code)
	}
	if code, _ = postOCR(t, b, map[string]any{"document": map[string]any{"type": "document_url",
		"document_url": dataURLOf("application/pdf", []byte("kein pdf"))}}); code != http.StatusBadRequest {
		t.Fatalf("kaputtes pdf: %d", code)
	}
	if code, _ = postOCR(t, b, map[string]any{"document": map[string]any{"type": "document_url",
		"document_url": dataURLOf("application/pdf", tinyPDF(protocol.MaxOCRPages+1))}}); code != http.StatusBadRequest {
		t.Fatalf("zu viele seiten: %d", code)
	}
}

func TestOCREndpointErrors(t *testing.T) {
	b := &ocrBackend{}
	png := dataURLOf("image/png", testPNG(4, 4))
	for _, tc := range []struct {
		name string
		body any
		want int
	}{
		{"link", map[string]any{"document": map[string]any{"type": "document_url", "document_url": "https://example.org/a.pdf"}}, http.StatusBadRequest},
		{"typ", map[string]any{"document": map[string]any{"type": "file", "document_url": png}}, http.StatusBadRequest},
		{"format", map[string]any{"document": map[string]any{"type": "document_url", "document_url": dataURLOf("text/plain", []byte("x"))}}, http.StatusBadRequest},
		{"ohne base64", map[string]any{"document": map[string]any{"type": "image_url", "image_url": "data:image/png,abc"}}, http.StatusBadRequest},
		{"leer", map[string]any{"document": map[string]any{"type": "image_url", "image_url": "data:image/png;base64,"}}, http.StatusBadRequest},
		{"seite eines bilds", map[string]any{"document": map[string]any{"type": "image_url", "image_url": png}, "pages": []int{1}}, http.StatusBadRequest},
		{"bild zu groß", map[string]any{"document": map[string]any{"type": "image_url",
			"image_url": dataURLOf("image/png", make([]byte, protocol.MaxImageBytes+1))}}, http.StatusRequestEntityTooLarge},
	} {
		if code, out := postOCR(t, b, tc.body); code != tc.want {
			t.Errorf("%s: %d %v", tc.name, code, out)
		}
	}
	img := map[string]any{"document": map[string]any{"type": "image_url", "image_url": png}}
	for _, tc := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("%w: x", orchestrator.ErrUnknownOCRModel), http.StatusNotFound},
		{fmt.Errorf("%w: x", orchestrator.ErrOCRInput), http.StatusBadRequest},
		{fmt.Errorf("%w: x", orchestrator.ErrPrivacy), http.StatusBadRequest},
		{fmt.Errorf("%w: x", orchestrator.ErrNoAgent), http.StatusBadGateway},
	} {
		b.err = tc.err
		if code, _ := postOCR(t, b, img); code != tc.want {
			t.Errorf("%v: %d", tc.err, code)
		}
	}
	// Ohne OCR im Backend: 501.
	if code, _ := postOCR(t, &fakeBackend{}, img); code != http.StatusNotImplemented {
		t.Errorf("ohne ocr: %d", code)
	}
}
