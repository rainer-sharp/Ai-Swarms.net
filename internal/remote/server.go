// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package remote

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

const (
	// reloadEvery: so oft prüft der Hub höchstens, ob clients.json sich
	// geändert hat; ein Widerruf wirkt damit nach höchstens dieser Zeit (§ 4.4).
	reloadEvery = time.Second
	// Sperre nach Fehlversuchen (§ 7.1).
	failLimit  = 10
	failWindow = time.Minute
	failBlock  = 5 * time.Minute
	// ownerKeep: so lange merkt sich der Hub, welchem Client ein Auftrag gehört.
	ownerKeep = 7 * 24 * time.Hour
)

type clientStats struct {
	requests int
	active   int
	lastUsed time.Time
}

type failState struct {
	count   int
	since   time.Time
	blocked time.Time
}

type owner struct {
	client string
	at     time.Time
}

// Server prüft Anfragen an die Fernadressen und reicht erlaubte an die
// OpenAI-API des Gateways weiter.
type Server struct {
	dir string
	now func() time.Time

	mu        sync.Mutex
	clients   []Client
	stamp     string // Änderungszeit und Größe von clients.json
	checked   time.Time
	stats     map[string]*clientStats
	fails     map[string]*failState
	failTotal int
	owners    map[string]owner
}

// New lädt die Clients aus dir (Datenverzeichnis des Knotens).
func New(dir string) (*Server, error) {
	s := &Server{dir: dir, now: time.Now, stats: map[string]*clientStats{}, fails: map[string]*failState{}, owners: map[string]owner{}}
	cs, err := LoadClients(dir)
	if err != nil {
		return nil, err
	}
	s.clients, s.stamp = cs, s.fileStamp()
	return s, nil
}

// fileStamp: Hash des Inhalts von clients.json; anders als die Änderungszeit
// erkennt er auch zwei Änderungen in derselben Zeiteinheit.
func (s *Server) fileStamp() string {
	data, err := os.ReadFile(filepath.Join(s.dir, ClientsFile))
	if err != nil {
		return "fehlt"
	}
	return HashKey(string(data))
}

// reloadLocked übernimmt Änderungen an clients.json (§ 4.4). Ist die Datei
// unlesbar, gelten keine Clients mehr: lieber alle abweisen als einen
// widerrufenen Schlüssel weiter annehmen.
func (s *Server) reloadLocked() {
	now := s.now()
	if now.Sub(s.checked) < reloadEvery {
		return
	}
	s.checked = now
	stamp := s.fileStamp()
	if stamp == s.stamp {
		return
	}
	cs, err := LoadClients(s.dir)
	if err != nil {
		slog.Error("fernzugriff: clients unlesbar, alle schlüssel abgewiesen", "err", err)
		cs = nil
	}
	s.clients, s.stamp = cs, stamp
}

// authenticate sucht den Client zum Schlüssel; der Vergleich läuft über alle
// Clients in konstanter Zeit je Eintrag (§ 5.2).
func (s *Server) authenticate(key string) (Client, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	if !strings.HasPrefix(key, KeyPrefix) {
		return Client{}, false
	}
	h := []byte(HashKey(key))
	var found Client
	ok := false
	for _, c := range s.clients {
		if subtle.ConstantTimeCompare(h, []byte(c.KeyHash)) == 1 {
			found, ok = c, true
		}
	}
	return found, ok
}

func (s *Server) blocked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.fails[ip]
	return f != nil && s.now().Before(f.blocked)
}

func (s *Server) recordFail(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.failTotal++
	f := s.fails[ip]
	if f == nil || now.Sub(f.since) > failWindow {
		f = &failState{since: now}
		s.fails[ip] = f
	}
	f.count++
	if f.count >= failLimit {
		f.blocked = now.Add(failBlock)
		slog.Warn("fernzugriff: adresse nach fehlversuchen gesperrt", "adresse", ip, "minuten", int(failBlock.Minutes()))
	}
	if len(s.fails) > 1000 { // alte Einträge vergessen
		for k, v := range s.fails {
			if now.Sub(v.since) > failWindow && now.After(v.blocked) {
				delete(s.fails, k)
			}
		}
	}
}

// acquire zählt eine laufende Anfrage des Clients; false, wenn er schon
// max_parallel Anfragen laufen hat (§ 5.4).
func (s *Server) acquire(c Client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stats[c.Name]
	if st == nil {
		st = &clientStats{}
		s.stats[c.Name] = st
	}
	if st.active >= c.MaxParallel {
		return false
	}
	st.active++
	st.requests++
	st.lastUsed = s.now()
	return true
}

func (s *Server) release(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.stats[c.Name]; st != nil && st.active > 0 {
		st.active--
	}
}

func (s *Server) setOwner(id, client string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.owners[id] = owner{client, now}
	if len(s.owners) > 10000 {
		for k, o := range s.owners {
			if now.Sub(o.at) > ownerKeep {
				delete(s.owners, k)
			}
		}
	}
}

func (s *Server) owns(id, client string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.owners[id]
	return ok && o.client == client
}

// allowed: Pfade, die an der Fernadresse erreichbar sind (§ 6).
func allowed(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case r.Method == http.MethodGet && p == "/v1/models":
	case r.Method == http.MethodPost && (p == "/v1/chat/completions" || p == "/v1/audio/transcriptions" || p == "/v1/audio/speech" || p == "/v1/embeddings" || p == "/v1/rerank" || p == "/v1/ocr" ||
		p == "/v1/images/generations" || p == "/v1/feedback" || p == "/v1/jobs"):
	case r.Method == http.MethodGet && p == "/v1/jobs":
	case (r.Method == http.MethodGet || r.Method == http.MethodDelete) && jobID(p) != "":
	default:
		return false
	}
	return true
}

func jobID(path string) string {
	id, ok := strings.CutPrefix(path, "/v1/jobs/")
	if !ok || id == "" || strings.Contains(id, "/") {
		return ""
	}
	return id
}

func writeError(w http.ResponseWriter, code int, msg, typ string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": msg, "type": typ}})
}

// Handler prüft jede Anfrage nach spec/remote-access.md § 5 bis § 7 und reicht
// erlaubte an api weiter, die OpenAI-API des Gateways ohne dessen
// localhost-Prüfung.
func (s *Server) Handler(api http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if s.blocked(ip) {
			writeError(w, http.StatusTooManyRequests, "zu viele fehlversuche; später erneut versuchen", "rate_limit_error")
			return
		}
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		c, ok := s.authenticate(strings.TrimSpace(key))
		if !ok {
			s.recordFail(ip)
			writeError(w, http.StatusUnauthorized, "ungültiger oder fehlender API-Schlüssel", "invalid_request_error")
			return
		}
		if !allowed(r) {
			writeError(w, http.StatusNotFound, "nicht über den fernzugriff erreichbar", "invalid_request_error")
			return
		}
		// Freigabeklasse: ohne Header die des Clients, mit Header nur eine
		// geschlossenere (§ 5.3).
		switch h := protocol.PrivacyClass(r.Header.Get("X-SwarmAiNet-Privacy")); {
		case h == "":
			r.Header.Set("X-SwarmAiNet-Privacy", string(c.Privacy))
		case h.Valid() && !h.AtLeastAsStrict(c.Privacy):
			writeError(w, http.StatusForbidden, "freigabeklasse "+string(h)+" für diesen client nicht erlaubt (höchstens "+string(c.Privacy)+")", "invalid_request_error")
			return
		}
		if id := jobID(r.URL.Path); id != "" && !s.owns(id, c.Name) {
			writeError(w, http.StatusNotFound, "auftrag unbekannt", "invalid_request_error")
			return
		}
		if !s.acquire(c) {
			writeError(w, http.StatusTooManyRequests, "zu viele gleichzeitige anfragen dieses clients", "rate_limit_error")
			return
		}
		defer s.release(c)
		r.Header.Del("Authorization")
		rec := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		switch {
		case r.URL.Path == "/v1/jobs" && r.Method == http.MethodPost:
			s.serveJobCreate(api, rec, r, c)
		case r.URL.Path == "/v1/jobs" && r.Method == http.MethodGet:
			s.serveJobList(api, rec, r, c)
		default:
			api.ServeHTTP(rec, r)
		}
		slog.Info("fernzugriff", "client", c.Name, "methode", r.Method, "pfad", r.URL.Path, "status", rec.code, "dauer", s.now().Sub(start).Round(time.Millisecond))
	})
}

// serveJobCreate merkt sich, welchem Client ein neuer Auftrag gehört (§ 5.5).
func (s *Server) serveJobCreate(api http.Handler, w *statusWriter, r *http.Request, c Client) {
	buf := newBuffered()
	api.ServeHTTP(buf, r)
	if buf.code/100 == 2 {
		var j struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(buf.body.Bytes(), &j) == nil && j.ID != "" {
			s.setOwner(j.ID, c.Name)
		}
	}
	buf.copyTo(w)
}

// serveJobList zeigt einem Client nur seine eigenen Aufträge.
func (s *Server) serveJobList(api http.Handler, w *statusWriter, r *http.Request, c Client) {
	buf := newBuffered()
	api.ServeHTTP(buf, r)
	var list struct {
		Object string           `json:"object"`
		Data   []map[string]any `json:"data"`
	}
	if buf.code != http.StatusOK || json.Unmarshal(buf.body.Bytes(), &list) != nil {
		buf.copyTo(w)
		return
	}
	mine := []map[string]any{}
	for _, j := range list.Data {
		if id, _ := j["id"].(string); s.owns(id, c.Name) {
			mine = append(mine, j)
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"object": list.Object, "data": mine})
}

// ClientStatus: Nutzung eines Clients für /api/status (§ 7.4).
type ClientStatus struct {
	Name        string                `json:"name"`
	Privacy     protocol.PrivacyClass `json:"privacy"`
	MaxParallel int                   `json:"max_parallel"`
	Requests    int                   `json:"requests"`
	Active      int                   `json:"active"`
	LastUsed    *time.Time            `json:"last_used,omitempty"`
}

// Status: Clients mit Nutzung und Zahl der Fehlversuche seit dem Start.
func (s *Server) Status() (clients []ClientStatus, failed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	for _, c := range s.clients {
		cs := ClientStatus{Name: c.Name, Privacy: c.Privacy, MaxParallel: c.MaxParallel}
		if st := s.stats[c.Name]; st != nil {
			cs.Requests, cs.Active = st.requests, st.active
			if !st.lastUsed.IsZero() {
				t := st.lastUsed
				cs.LastUsed = &t
			}
		}
		clients = append(clients, cs)
	}
	sort.Slice(clients, func(i, j int) bool { return clients[i].Name < clients[j].Name })
	return clients, s.failTotal
}

// statusWriter merkt sich den Statuscode fürs Protokoll; Flush bleibt für
// gestreamte Antworten erhalten.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// buffered hält eine kurze Antwort zurück, um sie zu prüfen.
type buffered struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func newBuffered() *buffered { return &buffered{header: http.Header{}, code: http.StatusOK} }

func (b *buffered) Header() http.Header         { return b.header }
func (b *buffered) WriteHeader(code int)        { b.code = code }
func (b *buffered) Write(p []byte) (int, error) { return b.body.Write(p) }

func (b *buffered) copyTo(w http.ResponseWriter) {
	maps.Copy(w.Header(), b.header)
	w.WriteHeader(b.code)
	_, _ = w.Write(b.body.Bytes())
}
