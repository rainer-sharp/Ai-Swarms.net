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
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// modelRefs: der zuerst gesehene Fingerabdruck je Modellname, für
// Embedding- und Reranking-Modelle (spec/retrieval.md § 1, § 8.2). Ein
// anderes Modell unter demselben Namen wird nie verwendet.
type modelRefs[T any] struct {
	path   string
	kind   string // „embedding“, „reranking“: für das Log
	name   func(T) string
	same   func(a, b T) bool
	mu     sync.Mutex
	refs   map[string]T
	warned map[string]bool
}

func openModelRefs[T any](dir, file, kind string, name func(T) string, same func(a, b T) bool) *modelRefs[T] {
	e := &modelRefs[T]{kind: kind, name: name, same: same, refs: map[string]T{}, warned: map[string]bool{}}
	if dir == "" {
		return e
	}
	e.path = filepath.Join(dir, file)
	data, err := os.ReadFile(e.path)
	if err == nil {
		err = json.Unmarshal(data, &e.refs)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("bezug der "+kind+"-modelle unlesbar, beginne neu", "datei", e.path, "err", err)
		e.refs = map[string]T{}
	}
	return e
}

func openEmbedRefs(dir string) *modelRefs[protocol.EmbedInfo] {
	return openModelRefs(dir, "embed-models.json", "embedding",
		func(i protocol.EmbedInfo) string { return protocol.EmbedModelName(i.Model) }, protocol.SameEmbedModel)
}

func openRerankRefs(dir string) *modelRefs[protocol.RerankInfo] {
	return openModelRefs(dir, "rerank-models.json", "reranking",
		func(i protocol.RerankInfo) string { return protocol.EmbedModelName(i.Model) }, protocol.SameRerankModel)
}

// accept: info passt zum Bezug seines Namens; ohne Bezug wird es der Bezug.
func (e *modelRefs[T]) accept(info T) bool {
	name := e.name(info)
	e.mu.Lock()
	defer e.mu.Unlock()
	ref, ok := e.refs[name]
	if !ok {
		e.refs[name] = info
		e.save()
		slog.Info(e.kind+"-modell als bezug gespeichert", "modell", name)
		return true
	}
	if e.same(ref, info) {
		return true
	}
	if !e.warned[name] {
		e.warned[name] = true
		slog.Warn(e.kind+"-modell mit anderem fingerabdruck als der bezug, wird nicht verwendet", "modell", name,
			"fingerabdruck", info, "bezug", ref, "datei", e.path)
	}
	return false
}

func (e *modelRefs[T]) save() {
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
		slog.Warn("bezug der "+e.kind+"-modelle nicht gespeichert", "datei", e.path, "err", err)
	}
}

// probeLoop bestimmt die Fingerabdrücke eigener Embedding- oder
// Reranking-Modelle und versucht es bei einem nicht erreichbaren Server jede
// Minute erneut.
func probeLoop(ctx context.Context, kind string, probe func(context.Context) map[string]error) {
	for {
		pctx, cancel := context.WithTimeout(ctx, time.Minute)
		failed := probe(pctx)
		cancel()
		for id, err := range failed {
			slog.Warn(kind+"-modell nicht bereit, neuer versuch in einer minute", "agent", id, "err", err)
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
