// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Embeddings (spec/retrieval.md): Bezug je Modellname und eigene Anfragen.

// embedRefs: der zuerst gesehene Fingerabdruck je Name, in
// <data_dir>/embed-models.json. Ein anderes Modell unter demselben Namen
// wird nie verwendet (§ 1).
type embedRefs struct {
	path   string
	mu     sync.Mutex
	refs   map[string]protocol.EmbedInfo
	warned map[string]bool
}

func openEmbedRefs(dir string) *embedRefs {
	e := &embedRefs{refs: map[string]protocol.EmbedInfo{}, warned: map[string]bool{}}
	if dir == "" {
		return e
	}
	e.path = filepath.Join(dir, "embed-models.json")
	data, err := os.ReadFile(e.path)
	if err == nil {
		err = json.Unmarshal(data, &e.refs)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("bezug der embedding-modelle unlesbar, beginne neu", "datei", e.path, "err", err)
		e.refs = map[string]protocol.EmbedInfo{}
	}
	return e
}

// accept: info passt zum Bezug seines Namens; ohne Bezug wird es der Bezug.
func (e *embedRefs) accept(info protocol.EmbedInfo) bool {
	name := protocol.EmbedModelName(info.Model)
	e.mu.Lock()
	defer e.mu.Unlock()
	ref, ok := e.refs[name]
	if !ok {
		e.refs[name] = info
		e.save()
		slog.Info("embedding-modell als bezug gespeichert", "modell", name, "länge", info.Dims)
		return true
	}
	if protocol.SameEmbedModel(ref, info) {
		return true
	}
	if !e.warned[name] {
		e.warned[name] = true
		slog.Warn("embedding-modell mit anderem fingerabdruck als der bezug, wird nicht verwendet", "modell", name,
			"länge", info.Dims, "länge_bezug", ref.Dims, "datei", e.path)
	}
	return false
}

func (e *embedRefs) save() {
	if e.path == "" {
		return
	}
	data, err := json.MarshalIndent(e.refs, "", " ")
	if err == nil {
		tmp := e.path + ".tmp"
		if err = os.WriteFile(tmp, data, 0o600); err == nil {
			err = os.Rename(tmp, e.path)
		}
	}
	if err != nil {
		slog.Warn("bezug der embedding-modelle nicht gespeichert", "datei", e.path, "err", err)
	}
}

// Embed bearbeitet eine eigene Embedding-Anfrage mit Freigabeklasse und
// Frist aus der Konfiguration, wenn die Anfrage keine nennt.
func (n *Node) Embed(ctx context.Context, req orchestrator.EmbedRequest) (*orchestrator.EmbedAnswer, error) {
	if req.Privacy == "" {
		req.Privacy = protocol.PrivacyClass(n.Cfg.Tasks.PrivacyClass)
	}
	if req.Deadline.IsZero() && n.Cfg.Tasks.DeadlineS > 0 {
		req.Deadline = time.Now().Add(time.Duration(n.Cfg.Tasks.DeadlineS) * time.Second)
	}
	start := time.Now()
	ans, err := n.Orch.Embed(ctx, req)
	attrs := []any{"modell", req.Model, "texte", len(req.Inputs), "dauer", time.Since(start).Round(time.Millisecond), "err", err}
	if ans != nil {
		attrs = append(attrs, "teile", ans.Chunks, "schritte", len(ans.Steps))
	}
	slog.Info("embeddings", attrs...)
	return ans, err
}

// probeEmbedLoop bestimmt die Fingerabdrücke eigener Embedding-Modelle und
// versucht es bei einem nicht erreichbaren Server jede Minute erneut.
func (n *Node) probeEmbedLoop(ctx context.Context) {
	for {
		pctx, cancel := context.WithTimeout(ctx, time.Minute)
		failed := n.Local.ProbeEmbed(pctx)
		cancel()
		for id, err := range failed {
			slog.Warn("embedding-modell nicht bereit, neuer versuch in einer minute", "agent", id, "err", err)
		}
		if len(failed) == 0 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// EmbedModel: ein Embedding-Modell in der Statusanzeige.
type EmbedModel struct {
	Model     string `json:"model"`
	Dims      int    `json:"dims"`
	Providers int    `json:"providers"`
}

func (n *Node) embedStatus() []EmbedModel {
	var out []EmbedModel
	for _, a := range n.Agents() {
		if a.Embed == nil || !a.Local && !a.Trusted {
			continue
		}
		i := slices.IndexFunc(out, func(m EmbedModel) bool { return m.Model == a.Embed.Model && m.Dims == a.Embed.Dims })
		if i < 0 {
			out = append(out, EmbedModel{Model: a.Embed.Model, Dims: a.Embed.Dims})
			i = len(out) - 1
		}
		out[i].Providers++
	}
	return out
}
