// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Geladene Modelle (spec/cooperation.md § 4.5). Die Abfragen lesen nur und
// laden kein Modell.

const (
	// loadedMargin: Ollama entlädt ein Modell nach Ablauf von expires_at;
	// was so bald entladen wird, zählt nicht mehr als geladen.
	loadedMargin = time.Minute
	// loadedRetry: so lange wird ein Server, der keine der Abfragen kennt,
	// nicht wieder gefragt.
	loadedRetry = 10 * time.Minute
)

// loadedQuery fragt eine Serverart; known ist falsch, wenn die Antwort nicht
// von einem solchen Server stammt. Modelle, über die er nichts sagt, fehlen.
type loadedQuery func(c *Client, ctx context.Context, models []string) (state map[string]bool, known bool, err error)

var loadedQueries = []loadedQuery{(*Client).loadedOllama, (*Client).loadedRouter, (*Client).loadedVLLM}

// Loaded meldet je Modell, ob der Server es geladen hat; unbekannte fehlen.
// Die Serverart merkt sich der Client. Nicht gleichzeitig aufrufen.
func (c *Client) Loaded(ctx context.Context, models []string) map[string]bool {
	if c.loadedBy != nil {
		state, known, err := c.loadedBy(c, ctx, models)
		if err != nil || known {
			return state
		}
		c.loadedBy = nil // anderer Server unter derselben Adresse
	} else if time.Now().Before(c.loadedNext) {
		return nil
	}
	for _, q := range loadedQueries {
		state, known, err := q(c, ctx, models)
		if err != nil {
			return nil // nicht erreichbar: beim nächsten Mal von vorn
		}
		if known {
			c.loadedBy = q
			return state
		}
	}
	c.loadedNext = time.Now().Add(loadedRetry)
	return nil
}

// loadedOllama: GET /api/ps nennt die geladenen Modelle.
func (c *Client) loadedOllama(ctx context.Context, models []string) (map[string]bool, bool, error) {
	var ps struct {
		Models *[]struct {
			Name      string    `json:"name"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"models"`
	}
	ok, err := c.getJSON(ctx, c.root()+"/api/ps", &ps)
	if err != nil || !ok || ps.Models == nil {
		return nil, false, err
	}
	state := make(map[string]bool, len(models))
	for _, m := range models {
		state[m] = false
		for _, l := range *ps.Models {
			if strings.EqualFold(ollamaName(l.Name), ollamaName(m)) && time.Until(l.ExpiresAt) >= loadedMargin {
				state[m] = true
			}
		}
	}
	return state, true, nil
}

// ollamaName ergänzt das Tag, das Ollama ohne Angabe nimmt.
func ollamaName(m string) string {
	if strings.Contains(m[strings.LastIndex(m, "/")+1:], ":") {
		return m
	}
	return m + ":latest"
}

type loadedModel struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
	Status  struct {
		Value string `json:"value"`
	} `json:"status"`
}

// loadedRouter: llama.cpp als Router nennt in GET /models den Zustand.
func (c *Client) loadedRouter(ctx context.Context, models []string) (map[string]bool, bool, error) {
	return c.loadedList(ctx, c.root()+"/models", models, func(m loadedModel) (bool, bool) {
		return m.Status.Value == "loaded", m.Status.Value != ""
	})
}

// loadedVLLM: vLLM listet nur, was es geladen hat.
func (c *Client) loadedVLLM(ctx context.Context, models []string) (map[string]bool, bool, error) {
	return c.loadedList(ctx, c.BaseURL+"/models", models, func(m loadedModel) (bool, bool) {
		return true, m.OwnedBy == "vllm"
	})
}

func (c *Client) loadedList(ctx context.Context, url string, models []string, read func(loadedModel) (loaded, known bool)) (map[string]bool, bool, error) {
	var list struct {
		Data []loadedModel `json:"data"`
	}
	ok, err := c.getJSON(ctx, url, &list)
	if err != nil || !ok {
		return nil, false, err
	}
	state := make(map[string]bool, len(models))
	found := false
	for _, l := range list.Data {
		loaded, known := read(l)
		if !known {
			continue
		}
		found = true
		for _, m := range models {
			if m == l.ID {
				state[m] = loaded
			}
		}
	}
	return state, found, nil
}

// root: Adresse des Servers ohne /v1.
func (c *Client) root() string { return strings.TrimSuffix(c.BaseURL, "/v1") }

// getJSON liest eine kleine JSON-Antwort. ok ist falsch, wenn der Server die
// Adresse nicht kennt oder etwas anderes antwortet; ein Fehler heißt, dass er
// gerade nicht (richtig) antwortet.
func (c *Client) getJSON(ctx context.Context, url string, v any) (ok bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return false, err
	}
	if resp.StatusCode >= 500 {
		return false, fmt.Errorf("status %d", resp.StatusCode)
	}
	return resp.StatusCode == http.StatusOK && json.Unmarshal(b, v) == nil, nil
}
