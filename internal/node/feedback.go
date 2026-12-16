// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Rückmeldungen aus dem Alltag (spec/cooperation.md § 2.6): Ohne sie lernt
// der Bandit nichts über die Muster. Zwei Quellen ohne Zutun der Anwendung:
// „Neu generieren“ (dieselbe Unterhaltung noch einmal) und die Bewertungen
// (Daumen) in Open WebUI.

// answerDigest: Prüfsumme einer Endantwort, unempfindlich gegen Leerraum und
// gegen die Denkphase, die Open WebUI als <details type="reasoning"> in den
// gespeicherten Text schreibt.
func answerDigest(content string) string {
	s := reasoningBlocks.ReplaceAllString(content, "")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

var reasoningBlocks = regexp.MustCompile(`(?s)<details[^>]*>.*?</details>|<think>.*?</think>`)

// regenWindow: so lange gilt dieselbe Unterhaltung als „neu generiert“.
const regenWindow = 10 * time.Minute

// regenMemory merkt sich je Unterhaltung den letzten Auftrag.
type regenMemory struct {
	mu sync.Mutex
	m  map[string]regenEntry
}

type regenEntry struct {
	task string
	at   time.Time
}

// conversationKey: Prüfsumme der Nachrichten einer Anfrage (Rolle, Text,
// Bilder); "" für Anfragen, die nicht zählen.
func conversationKey(req orchestrator.Request) string {
	if req.Trace || req.Job != nil || len(req.Tools) > 0 || req.Audio != nil || req.ImageGen != nil || req.Checks != nil ||
		req.Embed != nil || req.Rerank != nil || req.OCR != nil || req.Speech != nil || len(req.Messages) == 0 {
		return ""
	}
	h := sha256.New()
	_ = json.NewEncoder(h).Encode(req.Messages)
	return hex.EncodeToString(h.Sum(nil))
}

// seen: Kam dieselbe Unterhaltung binnen regenWindow schon einmal, liefert
// es den Auftrag von damals (einmal) und vergisst ihn.
func (r *regenMemory) seen(key string, now time.Time) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.m[key]
	if !ok || now.Sub(e.at) > regenWindow {
		return ""
	}
	delete(r.m, key)
	return e.task
}

func (r *regenMemory) remember(key, task string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil {
		r.m = map[string]regenEntry{}
	}
	for k, e := range r.m {
		if now.Sub(e.at) > regenWindow {
			delete(r.m, k)
		}
	}
	r.m[key] = regenEntry{task: task, at: now}
}

// regenerated wertet eine wiederholte Unterhaltung als Rückmeldung
// „schlecht“ zur vorigen Antwort (Gewicht wie Nutzer-Feedback).
func (n *Node) regenerated(key string) {
	if key == "" || n.Profile == nil || !n.Cfg.Feedback.Regenerate {
		return
	}
	prev := n.regen.seen(key, time.Now())
	if prev == "" {
		return
	}
	err := n.Profile.Feedback(profile.Feedback{TaskID: prev, Good: false})
	slog.Info("neu generiert: vorige antwort gilt als schlecht", "task", prev, "err", err)
}

// openWebUIFeedback liest die Bewertungen aus Open WebUI und ordnet sie über
// den Text der bewerteten Antwort eigenen Aufträgen zu.
type openWebUIFeedback struct {
	url, keyFile string
	interval     time.Duration
	client       *http.Client
	apply        func(digest string, good bool) (string, error)
	seen         map[string]int64 // Bewertung → updated_at
	since        int64            // Zeitpunkt der letzten Abfrage (Unix)
}

// owuiFeedback: ein Eintrag aus /api/v1/evaluations/feedbacks/all/export.
type owuiFeedback struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Data      map[string]any  `json:"data"`
	Meta      map[string]any  `json:"meta"`
	Snapshot  json.RawMessage `json:"snapshot"`
	UpdatedAt int64           `json:"updated_at"`
}

func (n *Node) startOpenWebUIFeedback(ctx context.Context) {
	c := n.Cfg.Feedback.OpenWebUI
	if c == nil || n.Profile == nil {
		return
	}
	f := &openWebUIFeedback{url: strings.TrimRight(c.URL, "/"), keyFile: c.APIKeyFile, interval: time.Minute,
		client: &http.Client{Timeout: 30 * time.Second}, seen: map[string]int64{},
		since: time.Now().Add(-24 * time.Hour).Unix()}
	if c.IntervalS > 0 {
		f.interval = time.Duration(c.IntervalS) * time.Second
	}
	f.apply = func(digest string, good bool) (string, error) {
		task := n.Profile.TaskByDigest(digest)
		if task == "" {
			return "", nil
		}
		return task, n.Profile.Feedback(profile.Feedback{TaskID: task, Good: good})
	}
	go f.run(ctx)
}

func (f *openWebUIFeedback) run(ctx context.Context) {
	failing := false
	for {
		err := f.poll(ctx)
		switch {
		case err != nil && !failing:
			slog.Warn("bewertungen aus open webui nicht lesbar", "url", f.url, "err", err)
			failing = true
		case err == nil && failing:
			slog.Info("bewertungen aus open webui wieder lesbar", "url", f.url)
			failing = false
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(f.interval):
		}
	}
}

// poll holt die Bewertungen seit der letzten Abfrage (mit einer Minute
// Überlappung) und verbucht neue und geänderte.
func (f *openWebUIFeedback) poll(ctx context.Context) error {
	key, err := os.ReadFile(f.keyFile)
	if err != nil {
		return fmt.Errorf("api-schlüssel: %w", err)
	}
	started := time.Now().Unix()
	u := fmt.Sprintf("%s/api/v1/evaluations/feedbacks/all/export?start_date=%d", f.url, f.since-60)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(key)))
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var items []owuiFeedback
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&items); err != nil {
		return fmt.Errorf("antwort unlesbar: %w", err)
	}
	for _, it := range items {
		f.handle(it)
	}
	f.since = started
	// alte Einträge vergessen
	for id, at := range f.seen {
		if started-at > 7*24*3600 {
			delete(f.seen, id)
		}
	}
	return nil
}

func (f *openWebUIFeedback) handle(it owuiFeedback) {
	if prev, ok := f.seen[it.ID]; ok && prev >= it.UpdatedAt {
		return
	}
	f.seen[it.ID] = it.UpdatedAt
	if it.Type != "rating" {
		return
	}
	good, ok := owuiRating(it.Data["rating"])
	if !ok {
		return
	}
	msgID, _ := it.Meta["message_id"].(string)
	content, ok := snapshotMessage(it.Snapshot, msgID)
	if !ok {
		return
	}
	task, err := f.apply(answerDigest(content), good)
	if task == "" {
		return // keine Antwort dieses Knotens (oder zu alt)
	}
	if errors.Is(err, profile.ErrDuplicate) {
		return // schon verbucht; eine geänderte Bewertung zählt nicht doppelt
	}
	slog.Info("bewertung aus open webui", "task", task, "gut", good, "err", err)
}

// owuiRating: 1 gut, -1 schlecht (als Zahl oder Text).
func owuiRating(v any) (good, ok bool) {
	switch r := v.(type) {
	case float64:
		return r > 0, r == 1 || r == -1
	case string:
		return r == "1", r == "1" || r == "-1"
	}
	return false, false
}

// snapshotMessage sucht im Schnappschuss der Unterhaltung die bewertete
// Nachricht (history.messages[message_id] bzw. eine Liste messages[] mit
// dieser id) und liefert ihren Text. Der Aufbau des Schnappschusses ist in
// Open WebUI nicht festgelegt, deshalb sucht es tief.
func snapshotMessage(raw json.RawMessage, id string) (string, bool) {
	if id == "" || len(raw) == 0 {
		return "", false
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	var find func(any, int) (string, bool)
	find = func(x any, depth int) (string, bool) {
		if depth > 12 {
			return "", false
		}
		switch t := x.(type) {
		case map[string]any:
			if m, ok := t[id].(map[string]any); ok {
				if c, ok := assistantText(m); ok {
					return c, true
				}
			}
			if mid, _ := t["id"].(string); mid == id {
				if c, ok := assistantText(t); ok {
					return c, true
				}
			}
			for _, y := range t {
				if c, ok := find(y, depth+1); ok {
					return c, true
				}
			}
		case []any:
			for _, y := range t {
				if c, ok := find(y, depth+1); ok {
					return c, true
				}
			}
		}
		return "", false
	}
	return find(v, 0)
}

func assistantText(m map[string]any) (string, bool) {
	if r, _ := m["role"].(string); r != "" && r != "assistant" {
		return "", false
	}
	c, ok := m["content"].(string)
	return c, ok && c != ""
}

// recordedDigest: Prüfsumme der Endantwort für das Profil; nur bei
// Chat-Antworten mit Text.
func recordedDigest(ans *orchestrator.Answer) string {
	if ans == nil || len(ans.ToolCalls) > 0 || ans.Pattern == "" {
		return ""
	}
	return answerDigest(ans.Content)
}

// finalStep: Index des Schritts in steps[], dessen Ergebnis die Antwort ist
// (letzter erfolgreicher Ersteller oder Synthese); -1 ohne einen solchen.
func finalStep(steps []orchestrator.Step) int {
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if s.Status != protocol.StatusFailed && s.Status != orchestrator.StepCancelled &&
			(s.Role == protocol.RoleSpecialist || s.Role == protocol.RoleSynthesizer) {
			return i
		}
	}
	return -1
}
