// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package remote

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// fakeAPI steht für die OpenAI-API des Gateways und merkt sich, was ankommt.
type fakeAPI struct {
	mu      sync.Mutex
	privacy []string
	auth    []string
	block   chan struct{} // falls gesetzt: Chat wartet, bis geschlossen
	jobs    int
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.privacy = append(f.privacy, r.Header.Get("X-SwarmAiNet-Privacy"))
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.mu.Unlock()
	switch {
	case r.URL.Path == "/v1/chat/completions" && f.block != nil:
		<-f.block
	case r.URL.Path == "/v1/jobs" && r.Method == http.MethodPost:
		f.mu.Lock()
		f.jobs++
		id := "job" + string(rune('0'+f.jobs))
		f.mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "object": "job"})
		return
	case r.URL.Path == "/v1/jobs" && r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": []map[string]any{{"id": "job1"}, {"id": "job2"}, {"id": "fremd"}}})
		return
	}
	_, _ = w.Write([]byte(`{"ok":true}`))
}

type hub struct {
	t     *testing.T
	dir   string
	s     *Server
	api   *fakeAPI
	h     http.Handler
	clock time.Time
}

func newHub(t *testing.T) *hub {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	hb := &hub{t: t, dir: dir, s: s, api: &fakeAPI{}, clock: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	s.now = func() time.Time { return hb.clock }
	hb.h = s.Handler(hb.api)
	return hb
}

func (hb *hub) add(name string, privacy protocol.PrivacyClass, parallel int) string {
	hb.t.Helper()
	key, err := AddClient(hb.dir, name, privacy, parallel, hb.clock)
	if err != nil {
		hb.t.Fatal(err)
	}
	hb.tick()
	return key
}

// tick lässt die Uhr über das Prüfintervall von clients.json laufen.
func (hb *hub) tick() { hb.clock = hb.clock.Add(reloadEvery + time.Millisecond) }

func (hb *hub) do(method, path, key, from string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.RemoteAddr = from + ":40000"
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	hb.h.ServeHTTP(rec, r)
	return rec
}

func TestKeyFormat(t *testing.T) {
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^sk-swarm-[A-Za-z0-9_-]{43}$`).MatchString(k) {
		t.Fatalf("schlüssel %q", k)
	}
	if k2, _ := NewKey(); k2 == k {
		t.Fatal("zweimal derselbe schlüssel")
	}
}

// TestClientsFile: nur der Hash wird gespeichert, Datei nur für den Besitzer,
// Namen eindeutig und geprüft (§ 4).
func TestClientsFile(t *testing.T) {
	dir := t.TempDir()
	key, err := AddClient(dir, "openwebui", "", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, ClientsFile))
	if strings.Contains(string(data), key) || !strings.Contains(string(data), HashKey(key)) {
		t.Fatalf("datei enthält schlüssel oder keinen hash:\n%s", data)
	}
	if st, _ := os.Stat(filepath.Join(dir, ClientsFile)); st.Mode().Perm() != 0o600 {
		t.Fatalf("rechte %v", st.Mode().Perm())
	}
	cs, _ := LoadClients(dir)
	if len(cs) != 1 || cs[0].Privacy != protocol.PrivacyTrusted || cs[0].MaxParallel != DefaultParallel {
		t.Fatalf("standardwerte %+v", cs)
	}
	for _, bad := range []struct {
		name    string
		privacy protocol.PrivacyClass
	}{{"openwebui", ""}, {"Gross", ""}, {"mit leer", ""}, {"ok", "geheim"}} {
		if _, err := AddClient(dir, bad.name, bad.privacy, 0, time.Now()); err == nil {
			t.Errorf("angenommen: %+v", bad)
		}
	}
	if err := RevokeClient(dir, "openwebui"); err != nil {
		t.Fatal(err)
	}
	if err := RevokeClient(dir, "openwebui"); err == nil {
		t.Fatal("unbekannter client widerrufen")
	}
}

// TestAuthentication: ohne gültigen Schlüssel 401, ohne zu verraten warum;
// der Schlüssel geht nicht an die API weiter (§ 5.1).
func TestAuthentication(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", "", 0)
	for _, k := range []string{"", "sk-swarm-falsch", "irgendwas", strings.TrimSuffix(key, key[len(key)-1:]) + "x"} {
		if rec := hb.do("POST", "/v1/chat/completions", k, "192.168.1.30", nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("schlüssel %q: %d", k, rec.Code)
		}
	}
	rec := hb.do("POST", "/v1/chat/completions", key, "192.168.1.30", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("gültiger schlüssel: %d %s", rec.Code, rec.Body)
	}
	if hb.api.auth[len(hb.api.auth)-1] != "" {
		t.Fatal("schlüssel an die api weitergereicht")
	}
}

// TestEndpoints: an der Fernadresse nur /v1; Verwaltung und Weboberfläche 404,
// auch mit gültigem Schlüssel; kein CORS (§ 6).
func TestEndpoints(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", "", 0)
	for _, ok := range [][2]string{{"GET", "/v1/models"}, {"POST", "/v1/chat/completions"}, {"POST", "/v1/audio/transcriptions"}, {"POST", "/v1/audio/speech"}, {"POST", "/v1/embeddings"}, {"POST", "/v1/rerank"}, {"POST", "/v1/ocr"},
		{"POST", "/v1/images/generations"}, {"POST", "/v1/feedback"}, {"POST", "/v1/jobs"}, {"GET", "/v1/jobs"}} {
		if rec := hb.do(ok[0], ok[1], key, "192.168.1.30", nil); rec.Code/100 != 2 {
			t.Errorf("%s %s: %d", ok[0], ok[1], rec.Code)
		}
	}
	for _, no := range [][2]string{{"GET", "/"}, {"GET", "/api/status"}, {"POST", "/api/stop"}, {"POST", "/api/pause"}, {"GET", "/api/credit"},
		{"POST", "/api/connect"}, {"OPTIONS", "/v1/chat/completions"}, {"GET", "/v1/chat/completions"}, {"GET", "/v1/jobs/a/b"}} {
		rec := hb.do(no[0], no[1], key, "192.168.1.30", nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: %d", no[0], no[1], rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Error("cors-header gesendet")
		}
	}
}

// TestPrivacyPerClient: ohne Header die Klasse des Clients, mit Header nur
// eine geschlossenere (§ 5.3).
func TestPrivacyPerClient(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", protocol.PrivacyTrusted, 0)
	if rec := hb.do("POST", "/v1/chat/completions", key, "192.168.1.30", nil); rec.Code != 200 || hb.api.privacy[0] != "trusted" {
		t.Fatalf("ohne header: %d %v", rec.Code, hb.api.privacy)
	}
	if rec := hb.do("POST", "/v1/chat/completions", key, "192.168.1.30", map[string]string{"X-SwarmAiNet-Privacy": "local"}); rec.Code != 200 || hb.api.privacy[1] != "local" {
		t.Fatalf("geschlossener: %d %v", rec.Code, hb.api.privacy)
	}
	for _, open := range []string{"reduced", "public"} {
		if rec := hb.do("POST", "/v1/chat/completions", key, "192.168.1.30", map[string]string{"X-SwarmAiNet-Privacy": open}); rec.Code != http.StatusForbidden {
			t.Fatalf("%s: %d", open, rec.Code)
		}
	}
	if len(hb.api.privacy) != 2 {
		t.Fatal("abgelehnte anfrage erreichte die api")
	}
}

// TestRevokeWithoutRestart: ein widerrufener Schlüssel wird ohne Neustart
// abgelehnt, ein neuer ohne Neustart angenommen (§ 4.4).
func TestRevokeWithoutRestart(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", "", 0)
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.30", nil); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if err := RevokeClient(hb.dir, "app"); err != nil {
		t.Fatal(err)
	}
	hb.tick()
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.30", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("nach widerruf: %d", rec.Code)
	}
	if reloadEvery > 5*time.Second {
		t.Fatal("widerruf wirkt später als nach 5 s")
	}
}

// TestFailedAttemptsBlock: nach 10 Fehlversuchen einer Adresse 5 Minuten
// Sperre, auch für gültige Schlüssel; andere Adressen nicht betroffen (§ 7.1).
func TestFailedAttemptsBlock(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", "", 0)
	for range failLimit {
		hb.do("GET", "/v1/models", "sk-swarm-falsch", "192.168.1.66", nil)
	}
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.66", nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("gesperrte adresse: %d", rec.Code)
	}
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.30", nil); rec.Code != 200 {
		t.Fatalf("andere adresse: %d", rec.Code)
	}
	hb.clock = hb.clock.Add(failBlock + time.Second)
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.66", nil); rec.Code != 200 {
		t.Fatalf("nach der sperre: %d", rec.Code)
	}
	if _, failed := hb.s.Status(); failed != failLimit {
		t.Fatalf("fehlversuche %d", failed)
	}
}

// TestParallelLimit: höchstens max_parallel Anfragen eines Clients zugleich (§ 5.4).
func TestParallelLimit(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", "", 1)
	other := hb.add("andere", "", 1)
	hb.api.block = make(chan struct{})
	done := make(chan int)
	go func() { done <- hb.do("POST", "/v1/chat/completions", key, "192.168.1.30", nil).Code }()
	for {
		if cs, _ := hb.s.Status(); slices.ContainsFunc(cs, func(c ClientStatus) bool { return c.Name == "app" && c.Active == 1 }) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.30", nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("zweite anfrage: %d", rec.Code)
	}
	if rec := hb.do("GET", "/v1/models", other, "192.168.1.31", nil); rec.Code != 200 {
		t.Fatalf("anderer client: %d", rec.Code)
	}
	close(hb.api.block)
	if code := <-done; code != 200 {
		t.Fatalf("erste anfrage: %d", code)
	}
	cs, _ := hb.s.Status()
	for _, c := range cs {
		if c.Name == "app" && (c.Active != 0 || c.Requests != 1 || c.LastUsed == nil) {
			t.Fatalf("status %+v", c)
		}
	}
}

// TestJobsPerClient: Aufträge gehören dem Client, der sie angelegt hat (§ 5.5).
func TestJobsPerClient(t *testing.T) {
	hb := newHub(t)
	a := hb.add("a", "", 0)
	b := hb.add("b", "", 0)
	if rec := hb.do("POST", "/v1/jobs", a, "192.168.1.30", nil); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "job1") {
		t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
	}
	if rec := hb.do("GET", "/v1/jobs/job1", a, "192.168.1.30", nil); rec.Code != 200 {
		t.Fatalf("eigener auftrag: %d", rec.Code)
	}
	for _, m := range []string{"GET", "DELETE"} {
		if rec := hb.do(m, "/v1/jobs/job1", b, "192.168.1.31", nil); rec.Code != http.StatusNotFound {
			t.Fatalf("fremder auftrag %s: %d", m, rec.Code)
		}
	}
	rec := hb.do("GET", "/v1/jobs", a, "192.168.1.30", nil)
	var list struct {
		Data []struct{ ID string } `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Data) != 1 || list.Data[0].ID != "job1" {
		t.Fatalf("liste: %s", rec.Body)
	}
	rec = hb.do("GET", "/v1/jobs", b, "192.168.1.31", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Data) != 0 {
		t.Fatalf("liste b: %s", rec.Body)
	}
}

// TestUnreadableClientsFile: eine kaputte Datei weist alle Schlüssel ab.
func TestUnreadableClientsFile(t *testing.T) {
	hb := newHub(t)
	key := hb.add("app", "", 0)
	if err := os.WriteFile(filepath.Join(hb.dir, ClientsFile), []byte("{kaputt"), 0o600); err != nil {
		t.Fatal(err)
	}
	hb.tick()
	if rec := hb.do("GET", "/v1/models", key, "192.168.1.30", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("kaputte datei: %d", rec.Code)
	}
}

// TestResolve: private:PORT nimmt jede private Adresse aller Schnittstellen,
// feste Adressen nur, wenn vorhanden (§ 3).
func TestResolve(t *testing.T) {
	ifaces := func() ([]net.Addr, error) {
		var out []net.Addr
		for _, c := range []string{"127.0.0.1/8", "192.168.1.5/24", "172.17.0.1/16", "10.8.0.2/24", "100.64.1.2/10", "169.254.3.4/16", "203.0.113.9/24", "2001:db8::5/64", "fd00::5/64", "fe80::1/64"} {
			ip, n, _ := net.ParseCIDR(c)
			n.IP = ip
			out = append(out, n)
		}
		return out, nil
	}
	addrs, warns, err := Resolve([]string{"private:7712"}, ifaces)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"192.168.1.5:7712", "172.17.0.1:7712", "10.8.0.2:7712", "[fd00::5]:7712"}; !slices.Equal(addrs, want) || len(warns) != 0 {
		t.Fatalf("private: %v %v", addrs, warns)
	}
	addrs, warns, _ = Resolve([]string{"172.17.0.1:7712", "192.168.2.9:7712"}, ifaces)
	if !slices.Equal(addrs, []string{"172.17.0.1:7712"}) || len(warns) != 1 {
		t.Fatalf("fest: %v %v", addrs, warns)
	}
	if _, _, err := Resolve([]string{"0.0.0.0:7712"}, ifaces); err == nil {
		t.Fatal("platzhalter angenommen")
	}
}
