// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package node verbindet die Module eines Swarm-Knotens: Gateway, Auswahl,
// Orchestrierung, Ressourcenmanager, P2P-Transport und lokale Backends.
package node

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/backend"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/rem"
)

type localAgent struct {
	info   protocol.AgentInfo
	model  string
	client *backend.Client
	offer  bool
	// preloaded: Das Backend hält das Modell dauerhaft geladen (z. B. vLLM)
	// oder läuft auf einem anderen Rechner; ein Auftrag braucht hier keinen
	// zusätzlichen RAM, die RAM-Reserve gilt nicht.
	preloaded bool
	probe     *loadedProbe // welche Modelle des Servers geladen sind
	// ocrPrompt: Anweisung an ein OCR-Modell (ocr_prompt).
	ocrPrompt string
	// speechLanguage: Der Server nimmt das Feld language an (speech_language).
	speechLanguage bool
}

// Local führt Teilaufträge auf den eigenen Backends aus.
type Local struct {
	mu     sync.RWMutex // info.Embed und info.Rerank werden nach dem Start gesetzt
	agents map[string]*localAgent
	order  []string
	probes []*loadedProbe // je Backend
	rem    *rem.Manager
}

func agentID(backendName, model string) string { return backendName + "/" + model }

func NewLocal(backends []config.Backend, m *rem.Manager) *Local {
	l := &Local{agents: make(map[string]*localAgent), rem: m}
	for _, b := range backends {
		ramFree := b.Preloaded || remoteBackend(b.URL)
		c := backend.NewWithTimeout(b.URL, b.APIKey, time.Duration(b.TimeoutS)*time.Second)
		p := &loadedProbe{client: c, preloaded: b.Preloaded}
		l.probes = append(l.probes, p)
		for _, md := range b.Models {
			p.models = append(p.models, md.Name)
			id := agentID(b.Name, md.Name)
			fam := md.Family
			if fam == "" {
				fam = guessFamily(md.Name)
			}
			skills := md.Skills
			if len(skills) == 0 {
				skills = []string{"general"}
			}
			modalities := []string{"text"}
			ocr := slices.Contains(skills, orchestrator.SkillOCR)
			if md.Vision || ocr { // ein OCR-Modell versteht Bilder
				modalities = append(modalities, "image")
			}
			var voices []string
			if slices.Contains(skills, orchestrator.SkillSpeech) {
				voices = slices.Clone(md.Voices)
			}
			l.agents[id] = &localAgent{
				info:           protocol.AgentInfo{AgentID: id, ModelFamily: fam, Skills: skills, Modalities: modalities, ContextMax: md.Context, Strength: md.Strength, Strengths: md.Strengths, Tools: md.Tools, OCR: ocr, Voices: voices},
				model:          md.Name,
				ocrPrompt:      md.OCRPrompt,
				speechLanguage: md.SpeechLanguage,
				client:         c,
				offer:          md.Offer,
				preloaded:      ramFree,
				probe:          p,
			}
			l.order = append(l.order, id)
		}
	}
	return l
}

// remoteBackend: Der Server läuft auf einem anderen Rechner; Modelle, die
// er lädt, belegen hier keinen Arbeitsspeicher. Im Zweifel (Name nicht
// auflösbar, URL unlesbar) gilt er als lokal, die RAM-Reserve schützt dann.
func remoteBackend(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return false
	}
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(addrs) == 0 {
			return false
		}
		ips = ips[:0]
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}
	own, _ := net.InterfaceAddrs()
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsUnspecified() {
			return false
		}
		for _, a := range own {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				return false
			}
		}
	}
	return true
}

// guessFamily leitet die Modellfamilie aus dem Namen ab (z. B. "qwen2.5-coder:7b" → "qwen").
func guessFamily(model string) string {
	name := strings.ToLower(model)
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	for _, f := range []string{"qwen", "llama", "mistral", "mixtral", "gemma", "phi", "deepseek", "granite", "command", "olmo", "falcon", "yi", "glm"} {
		if strings.HasPrefix(name, f) || strings.HasPrefix(name, "code"+f) {
			return f
		}
	}
	name, _, _ = strings.Cut(name, ":")
	return strings.TrimRight(name, "0123456789.-_")
}

// Agents liefert alle lokalen Agenten (für eigene Aufträge).
func (l *Local) Agents() []orchestrator.Agent {
	out := make([]orchestrator.Agent, 0, len(l.order))
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, id := range l.order {
		a := l.agents[id]
		loaded, at := a.probe.get(a.model)
		out = append(out, orchestrator.Agent{ID: id, Local: true, Trusted: true, Family: a.info.ModelFamily, Skills: a.info.Skills, ContextMax: a.info.ContextMax, Strength: a.info.Strength, Strengths: a.info.Strengths, Tools: a.info.Tools,
			Vision: slices.Contains(a.info.Modalities, "image"), Embed: a.info.Embed, Rerank: a.info.Rerank, OCR: a.info.OCR, Voices: a.info.Voices,
			Loaded: loaded, LoadedAt: at})
	}
	return out
}

// Offer liefert nur die zur Bereitstellung freigegebenen Agenten.
func (l *Local) Offer() []protocol.AgentInfo {
	var out []protocol.AgentInfo
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, id := range l.order {
		if a := l.agents[id]; a.offer && (a.info.Embed != nil || !embedModel(a.info)) && (a.info.Rerank != nil || !rerankModel(a.info)) {
			out = append(out, a.info)
		}
	}
	return out
}

func (l *Local) SlotsNow(ownDevice bool) int { return l.rem.SlotsNow(ownDevice) }

func (l *Local) Admit(req rem.AdmitRequest, agentID string) (*rem.Slot, error) {
	a := l.agents[agentID]
	req.Preloaded = a != nil && a.preloaded
	return l.rem.Admit(req)
}

// withSchema ergänzt den Schema-Hinweis. Steht schon eine System-Nachricht am
// Anfang, wird er dort angehängt: manche Chat-Templates (z. B. Qwen in vLLM)
// lehnen mehr als eine System-Nachricht ab.
// Schätzung der Eingabe in Tokens: Bytes je Token (eher zu viele Tokens, also
// eher zu wenig Platz für die Antwort) und pauschal je Bild.
const (
	bytesPerToken  = 3
	tokensPerImage = 1500
	minAnswerRoom  = 256
)

// fitTokens begrenzt max_tokens, damit Eingabe und Antwort in den Kontext des
// Modells passen: vLLM etwa lehnt eine Anfrage ab, deren Summe größer ist.
// Ohne bekannten Kontext bleibt die Grenze, wie sie ist.
func fitTokens(maxTokens, contextMax int, msgs []protocol.ChatMessage, toolBytes int) int {
	if contextMax <= 0 || maxTokens <= 0 {
		return maxTokens
	}
	n := toolBytes
	images := 0
	for _, m := range msgs {
		n += len(m.Content) + len(m.Role) + 8
		for _, c := range m.ToolCalls {
			n += len(c.Function.Name) + len(c.Function.Arguments) + 16
		}
		images += len(m.Images)
	}
	free := contextMax - n/bytesPerToken - images*tokensPerImage
	return max(min(maxTokens, free), minAnswerRoom)
}

func withSchema(msgs []protocol.ChatMessage, schema string) []protocol.ChatMessage {
	if schema == "" {
		return msgs
	}
	hint := "Antworte ausschließlich mit einem JSON-Objekt, das dem folgenden JSON-Schema entspricht. " +
		"Gib nicht das Schema selbst aus, sondern deine ausgefüllte Antwort. Schema: " + schema
	if len(msgs) > 0 && msgs[0].Role == "system" {
		out := slices.Clone(msgs)
		out[0].Content += "\n\n" + hint
		return out
	}
	return append([]protocol.ChatMessage{{Role: "system", Content: hint}}, msgs...)
}

// RunLocal führt einen Teilauftrag auf dem eigenen Backend aus.
func (l *Local) RunLocal(ctx context.Context, id string, t orchestrator.Task) (protocol.Result, error) {
	a, ok := l.agents[id]
	if !ok {
		return protocol.Result{}, fmt.Errorf("agent %q unbekannt", id)
	}
	defer a.probe.stale.Store(true) // der Auftrag hat das Modell geladen, vielleicht ein anderes verdrängt
	start := time.Now()
	if t.Embed != nil {
		return l.runEmbed(ctx, id, a, t, start)
	}
	if t.Rerank != nil {
		return l.runRerank(ctx, id, a, t, start)
	}
	if t.OCR != nil {
		return l.runOCR(ctx, id, a, t, start)
	}
	if t.Speech != nil {
		return l.runSpeech(ctx, id, a, t, start)
	}
	if t.ImageGen != nil {
		imgs, err := a.client.GenerateImages(ctx, a.model, *t.ImageGen)
		if err != nil {
			return protocol.Result{}, err
		}
		return protocol.Result{
			TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
			Result: protocol.ResultBody{Status: protocol.StatusOK, Images: imgs,
				Content: fmt.Sprintf("%d bild(er) erzeugt", len(imgs))},
			Usage: protocol.Usage{DurationMs: time.Since(start).Milliseconds()},
		}, nil
	}
	if t.Audio != nil {
		text, err := a.client.Transcribe(ctx, a.model, *t.Audio)
		if err != nil {
			return protocol.Result{}, err
		}
		return protocol.Result{
			TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
			Result: protocol.ResultBody{Status: protocol.StatusOK, Content: text},
			Usage:  protocol.Usage{DurationMs: time.Since(start).Milliseconds()},
		}, nil
	}
	msgs := withSchema(t.Messages, t.JSONSchema)
	creq := backend.ChatRequest{Model: a.model, Messages: msgs, MaxTokens: fitTokens(t.Limits.MaxTokens, a.info.ContextMax, msgs, len(t.Tools)),
		Tools: t.Tools, ToolChoice: t.ToolChoice, ResponseFormat: backend.SchemaFormat(t.JSONSchema)}
	if t.Limits.Thinking == protocol.ThinkingOff {
		creq.WithoutThinking(a.info.ModelFamily)
	}
	var resp backend.ChatResponse
	var err error
	if t.OnDelta != nil {
		resp, err = a.client.ChatStream(ctx, creq, t.OnDelta)
	} else {
		resp, err = a.client.Chat(ctx, creq)
	}
	if err != nil {
		return protocol.Result{}, err
	}
	return protocol.Result{
		TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
		Result:     protocol.ResultBody{Status: protocol.StatusOK, Content: resp.Content, ToolCalls: resp.ToolCalls},
		Confidence: nil,
		Usage: protocol.Usage{PromptTokens: resp.PromptTokens, CompletionTokens: resp.CompletionTokens,
			DurationMs: time.Since(start).Milliseconds()},
	}, nil
}

// Probe prüft beim Start, ob die Backends erreichbar sind und die Modelle anbieten.
func (l *Local) Probe(ctx context.Context) map[string]error {
	out := map[string]error{}
	byClient := map[*backend.Client][]string{}
	for _, id := range l.order {
		a := l.agents[id]
		models, ok := byClient[a.client]
		if !ok {
			var err error
			models, err = a.client.Models(ctx)
			if err != nil {
				out[id] = err
				continue
			}
			byClient[a.client] = models
		}
		found := false
		for _, m := range models {
			found = found || sameModel(m, a.model)
		}
		if !found {
			out[id] = fmt.Errorf("modell %q nicht im backend gefunden", a.model)
		} else {
			out[id] = nil
		}
	}
	return out
}

// sameModel: Ollama ergänzt einen Modellnamen ohne Tag um „:latest“
// („phi4-mini“ ist „phi4-mini:latest“), nimmt beide Schreibweisen an und
// listet die mit Tag.
func sameModel(listed, configured string) bool {
	return listed == configured || (!strings.Contains(configured, ":") && listed == configured+":latest")
}

// embedModel: Der Agent ist ein Embedding-Modell (spec/retrieval.md). Er
// wird erst angeboten, wenn sein Fingerabdruck feststeht.
func embedModel(info protocol.AgentInfo) bool {
	return slices.Contains(info.Skills, orchestrator.SkillEmbed)
}

func (l *Local) runEmbed(ctx context.Context, id string, a *localAgent, t orchestrator.Task, start time.Time) (protocol.Result, error) {
	l.mu.RLock()
	info := a.info.Embed
	l.mu.RUnlock()
	switch {
	case !embedModel(a.info):
		return protocol.Result{}, fmt.Errorf("agent %s erzeugt keine embeddings", id)
	case info == nil:
		return protocol.Result{}, fmt.Errorf("agent %s: fingerabdruck noch nicht bestimmt", id)
	case protocol.EmbedModelName(t.Embed.Model) != info.Model:
		return protocol.Result{}, fmt.Errorf("agent %s ist %s, nicht %s", id, info.Model, t.Embed.Model)
	}
	vecs, tokens, err := a.client.Embed(ctx, a.model, t.Embed.Inputs, t.Embed.Dimensions)
	if err != nil {
		return protocol.Result{}, err
	}
	out := make([][]byte, len(vecs))
	for i, v := range vecs {
		out[i] = protocol.EncodeVector(v)
	}
	return protocol.Result{
		TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
		Result: protocol.ResultBody{Status: protocol.StatusOK, Vectors: out, Content: fmt.Sprintf("%d vektoren", len(vecs))},
		Usage:  protocol.Usage{PromptTokens: tokens, DurationMs: time.Since(start).Milliseconds()},
	}, nil
}

// ProbeEmbed bestimmt den Fingerabdruck der Embedding-Modelle, die noch
// keinen haben: den Vektor eines festen Testtextes (spec/retrieval.md § 1).
// Zurück kommen die Agenten, bei denen es nicht gelang.
func (l *Local) ProbeEmbed(ctx context.Context) map[string]error {
	out := map[string]error{}
	for _, id := range l.order {
		a := l.agents[id]
		l.mu.RLock()
		done := a.info.Embed != nil
		l.mu.RUnlock()
		if done || !embedModel(a.info) {
			continue
		}
		vecs, _, err := a.client.Embed(ctx, a.model, []string{protocol.EmbedProbeText}, 0)
		if err != nil {
			out[id] = err
			continue
		}
		info := protocol.NewEmbedInfo(a.model, vecs[0])
		l.mu.Lock()
		a.info.Embed = &info
		l.mu.Unlock()
		slog.Info("embedding-modell bereit", "agent", id, "modell", info.Model, "länge", info.Dims)
	}
	return out
}

// rerankModel: Der Agent ist ein Reranking-Modell (spec/retrieval.md § 8).
// Er wird erst angeboten, wenn sein Fingerabdruck feststeht.
func rerankModel(info protocol.AgentInfo) bool {
	return slices.Contains(info.Skills, orchestrator.SkillRerank)
}

func (l *Local) runRerank(ctx context.Context, id string, a *localAgent, t orchestrator.Task, start time.Time) (protocol.Result, error) {
	l.mu.RLock()
	info := a.info.Rerank
	l.mu.RUnlock()
	switch {
	case !rerankModel(a.info):
		return protocol.Result{}, fmt.Errorf("agent %s bewertet keine dokumente", id)
	case info == nil:
		return protocol.Result{}, fmt.Errorf("agent %s: fingerabdruck noch nicht bestimmt", id)
	case protocol.EmbedModelName(t.Rerank.Model) != info.Model:
		return protocol.Result{}, fmt.Errorf("agent %s ist %s, nicht %s", id, info.Model, t.Rerank.Model)
	}
	scores, tokens, err := a.client.Rerank(ctx, a.model, t.Rerank.Query, t.Rerank.Documents)
	if err != nil {
		return protocol.Result{}, err
	}
	if tokens == 0 { // Server ohne Angabe: grob vier Zeichen je Token
		tokens = t.Rerank.Bytes() / 4
	}
	return protocol.Result{
		TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
		Result: protocol.ResultBody{Status: protocol.StatusOK, Scores: scores, Content: fmt.Sprintf("%d werte", len(scores))},
		Usage:  protocol.Usage{PromptTokens: tokens, DurationMs: time.Since(start).Milliseconds()},
	}, nil
}

// ProbeRerank bestimmt den Fingerabdruck der Reranking-Modelle, die noch
// keinen haben: die Werte fester Testdokumente zu einer festen Testfrage
// (spec/retrieval.md § 8.2). Zurück kommen die Agenten, bei denen es nicht
// gelang.
func (l *Local) ProbeRerank(ctx context.Context) map[string]error {
	out := map[string]error{}
	for _, id := range l.order {
		a := l.agents[id]
		l.mu.RLock()
		done := a.info.Rerank != nil
		l.mu.RUnlock()
		if done || !rerankModel(a.info) {
			continue
		}
		scores, _, err := a.client.Rerank(ctx, a.model, protocol.RerankProbeQuery, protocol.RerankProbeDocs)
		if err != nil {
			out[id] = err
			continue
		}
		info := protocol.NewRerankInfo(a.model, scores)
		l.mu.Lock()
		a.info.Rerank = &info
		l.mu.Unlock()
		slog.Info("reranking-modell bereit", "agent", id, "modell", info.Model, "testwerte", info.Probe)
	}
	return out
}

// runOCR erkennt den Text eines Bilds (spec/ocr.md § 5).
func (l *Local) runOCR(ctx context.Context, id string, a *localAgent, t orchestrator.Task, start time.Time) (protocol.Result, error) {
	if !a.info.OCR {
		return protocol.Result{}, fmt.Errorf("agent %s erkennt keinen text", id)
	}
	text, pt, ct, err := a.client.OCR(ctx, a.model, a.ocrPrompt, *t.OCR)
	if err != nil {
		return protocol.Result{}, err
	}
	return protocol.Result{
		TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
		Result: protocol.ResultBody{Status: protocol.StatusOK, Content: text},
		Usage:  protocol.Usage{PromptTokens: pt, CompletionTokens: ct, DurationMs: time.Since(start).Milliseconds()},
	}, nil
}

// runSpeech lässt einen Text vom eigenen Backend sprechen (spec/speech.md § 5).
func (l *Local) runSpeech(ctx context.Context, id string, a *localAgent, t orchestrator.Task, start time.Time) (protocol.Result, error) {
	sp := *t.Speech
	switch {
	case len(a.info.Voices) == 0 || !slices.Contains(a.info.Skills, orchestrator.SkillSpeech):
		return protocol.Result{}, fmt.Errorf("agent %s spricht nicht", id)
	case !slices.Contains(a.info.Voices, sp.Voice):
		return protocol.Result{}, fmt.Errorf("stimme %q unbekannt", sp.Voice)
	}
	out, err := a.client.Speech(ctx, a.model, sp, a.speechLanguage)
	if errors.Is(err, backend.ErrSpeechTruncated) {
		err = fmt.Errorf("%w: %w", protocol.ErrTokenLimit, err)
	}
	if err != nil {
		return protocol.Result{}, err
	}
	// Tokens wie gemeldet, sonst geschätzt: Zeichen / 4 und 12,5 je
	// Sekunde Audio, die Codec-Rate von Qwen3-TTS (spec/speech.md § 5).
	chars := utf8.RuneCountInString(sp.Input)
	pt := cmp.Or(out.PromptTokens, (chars+3)/4)
	ct := out.CompletionTokens
	if ct == 0 {
		ct = int(math.Round(cmp.Or(out.Seconds, float64(chars)*0.08) * 12.5))
	}
	return protocol.Result{
		TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id, ModelFamily: a.info.ModelFamily, Role: t.Role,
		Result: protocol.ResultBody{Status: protocol.StatusOK, Audio: &out.Audio,
			Content: fmt.Sprintf("%d zeichen gesprochen, %d bytes %s", chars, len(out.Audio.Data), out.Audio.MIME)},
		Usage: protocol.Usage{PromptTokens: pt, CompletionTokens: ct, DurationMs: time.Since(start).Milliseconds()},
	}, nil
}
