// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/audio"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Sprachausgabe über den Schwarm (spec/speech.md): Ein Text wird an
// Satzenden in Teile geteilt, jeder Teil ist ein Teilauftrag. Alle Teile
// einer Anfrage spricht dasselbe Modell mit derselben Stimme, sonst wechselte
// die Stimme mitten im Text; aus demselben Grund merkt sich der Knoten seine
// Wahl über Anfragen hinweg (§ 4).

// SkillSpeech: Fähigkeit von Sprachmodellen (Text zu Sprache).
const SkillSpeech = "audio.speech"

var (
	// ErrSpeechInput: Die Anfrage selbst ist ungültig (Gateway: 400).
	ErrSpeechInput = errors.New("ungültige sprachanfrage")
	// ErrUnknownSpeechModel: Kein Sprachagent trägt den Namen (Gateway: 404).
	ErrUnknownSpeechModel = errors.New("sprachmodell unbekannt")
	// ErrSpeechUnavailable: Das Sprachmodell ist bekannt, aber kein Anbieter
	// lieferte, etwa weil sein Sprachserver nicht läuft (Gateway: 503).
	ErrSpeechUnavailable = errors.New("sprachmodell nicht verfügbar")
	// ErrSpeechNoFFmpeg: Für das Format eines langen Textes fehlt ffmpeg (Gateway: 501).
	ErrSpeechNoFFmpeg = audio.ErrNoFFmpegSpeech
)

// voiceHold: So lange nach der letzten Nutzung bleibt der Knoten bei einer
// Wahl von Modell und Stimme (spec/speech.md § 4).
const voiceHold = time.Hour

type SpeechRequest struct {
	// Model: Name eines Sprachmodells; leer, swarmainet oder ein Name der
	// OpenAI-Modelle (tts-1 …): der Schwarm wählt (spec/speech.md § 1.3).
	Model string
	Input string
	// Voice: Stimmenname der Anwendung; unbekannte Namen bekommen die
	// Standardstimme des Modells (§ 2).
	Voice string
	// Format: eins aus protocol.SpeechFormats; leer: mp3.
	Format       string
	Speed        float64
	Instructions string
	Privacy      protocol.PrivacyClass
	Deadline     time.Time
}

type SpeechAnswer struct {
	TaskID string `json:"task_id"`
	Model  string `json:"model"`
	Voice  string `json:"voice"`
	Format string `json:"format"`
	Parts  int    `json:"parts"`
	// Audio: die zusammengefügte Datei im gewünschten Format.
	Audio            protocol.Audio `json:"-"`
	PromptTokens     int            `json:"prompt_tokens"`
	CompletionTokens int            `json:"completion_tokens"`
	Steps            []Step         `json:"steps"`
}

// speechAuto: Der Name lässt den Schwarm wählen. Open WebUI schickt
// standardmäßig tts-1.
func speechAuto(name string) bool {
	switch name {
	case "", "swarmainet", "tts-1", "tts-1-hd", "gpt-4o-mini-tts", "gpt-4o-tts":
		return true
	}
	return strings.HasPrefix(name, "swarmainet/")
}

// speechPrivacy: Sprachausgabe wie Chat-Text, reduced zählt als trusted,
// weil Platzhalter vorgelesen würden (spec/speech.md § 5).
func speechPrivacy(p protocol.PrivacyClass) (protocol.PrivacyClass, error) {
	switch p {
	case "", protocol.PrivacyReduced:
		return protocol.PrivacyTrusted, nil
	}
	if !p.Valid() {
		return "", fmt.Errorf("%w: privacy_class %q unbekannt", ErrSpeechInput, p)
	}
	return p, nil
}

func (o *Orchestrator) speechAgents(privacy protocol.PrivacyClass) []Agent {
	var out []Agent
	for _, a := range o.Dir.Agents() {
		if len(a.Voices) > 0 && slices.Contains(a.Skills, SkillSpeech) && allowed(a, privacy) {
			out = append(out, a)
		}
	}
	// eigene zuerst, dann vertraute
	rank := func(a Agent) int {
		switch {
		case a.Local:
			return 0
		case a.Trusted:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b Agent) int { return rank(a) - rank(b) })
	return out
}

// SpeechModel: ein Sprachmodell mit seinen Stimmen und Anbietern.
type SpeechModel struct {
	Model     string   `json:"model"`
	Voices    []string `json:"voices"`
	Providers int      `json:"providers"`
}

// SpeechModels: Sprachmodelle, die für privacy in Frage kommen, nach Namen;
// die Stimmen nennt der erste Anbieter (eigene zuerst).
func (o *Orchestrator) SpeechModels(privacy protocol.PrivacyClass) []SpeechModel {
	var out []SpeechModel
	for _, a := range o.speechAgents(privacy) {
		name := ocrModelName(a)
		i := slices.IndexFunc(out, func(m SpeechModel) bool { return m.Model == name })
		if i < 0 {
			out = append(out, SpeechModel{Model: name, Voices: slices.Clone(a.Voices)})
			i = len(out) - 1
		}
		out[i].Providers++
	}
	slices.SortFunc(out, func(a, b SpeechModel) int { return strings.Compare(a.Model, b.Model) })
	return out
}

// SpeechParts: in wie viele Teile der Text geteilt wird (für die Frist).
func SpeechParts(input string) int {
	return len(audio.SplitText(input, protocol.SpeechPartChars))
}

type voiceChoice struct {
	model, voice string
	used         time.Time
}

// voiceMemory: Wahl von Modell und Stimme je Stimmenname der Anwendung.
type voiceMemory struct {
	mu sync.Mutex
	m  map[string]voiceChoice
}

// bestSpeechModel: die erste Wahl ohne Gedächtnis: eigene Agenten vor
// vertrauten, dann das Modell mit den meisten Anbietern, dann der Name;
// bei gleicher Lage also immer dieselbe.
func bestSpeechModel(agents []Agent) string {
	type score struct {
		name                  string
		local, trusted, count int
	}
	var ss []score
	for _, a := range agents {
		name := ocrModelName(a)
		i := slices.IndexFunc(ss, func(s score) bool { return s.name == name })
		if i < 0 {
			ss = append(ss, score{name: name})
			i = len(ss) - 1
		}
		ss[i].count++
		if a.Local {
			ss[i].local = 1
		}
		if a.Local || a.Trusted {
			ss[i].trusted = 1
		}
	}
	slices.SortFunc(ss, func(a, b score) int {
		return cmp.Or(b.local-a.local, b.trusted-a.trusted, b.count-a.count, strings.Compare(a.name, b.name))
	})
	return ss[0].name
}

// pickSpeech wählt Modell und Stimme. want ist der Stimmenname nach
// tasks.speech_voices; key der Name, unter dem sich der Knoten die Wahl merkt.
func (o *Orchestrator) pickSpeech(agents []Agent, name, want, key string, now time.Time) (model, voice string, cands []Agent, err error) {
	byModel := func(m string) []Agent {
		return slices.DeleteFunc(slices.Clone(agents), func(a Agent) bool { return ocrModelName(a) != m })
	}
	auto := speechAuto(name)
	if auto {
		if len(agents) == 0 {
			return "", "", nil, fmt.Errorf("%w: kein sprachmodell erreichbar (in der modellkonfiguration skills: [%s] und voices)", ErrNoAgent, SkillSpeech)
		}
		o.voices.mu.Lock()
		prev, ok := o.voices.m[key]
		o.voices.mu.Unlock()
		switch {
		case ok && now.Sub(prev.used) < voiceHold && len(byModel(prev.model)) > 0:
			model = prev.model
		default:
			model = bestSpeechModel(agents)
			if ok && now.Sub(prev.used) < voiceHold && prev.model != model {
				slog.Info("sprachmodell nicht mehr erreichbar, die stimme wechselt", "stimme", key, "bisher", prev.model, "jetzt", model)
			}
		}
	} else {
		model = name
	}
	cands = byModel(model)
	if len(cands) == 0 {
		return "", "", nil, fmt.Errorf("%w: %s; verfügbar: %s", ErrUnknownSpeechModel, name, strings.Join(speechModelNames(agents), ", "))
	}
	voice = cands[0].Voices[0]
	if slices.ContainsFunc(cands, func(a Agent) bool { return slices.Contains(a.Voices, want) }) {
		voice = want
	}
	cands = slices.DeleteFunc(cands, func(a Agent) bool { return !slices.Contains(a.Voices, voice) })
	if auto {
		o.voices.mu.Lock()
		if o.voices.m == nil {
			o.voices.m = map[string]voiceChoice{}
		}
		o.voices.m[key] = voiceChoice{model: model, voice: voice, used: now}
		pruneOldest(o.voices.m,
			func(voiceChoice) bool { return false },
			func(c voiceChoice) int64 { return c.used.UnixNano() })
		o.voices.mu.Unlock()
	}
	return model, voice, cands, nil
}

// speechModelNames: die Modellnamen der Agenten, sortiert, jeder einmal.
func speechModelNames(agents []Agent) []string {
	var names []string
	for _, a := range agents {
		names = append(names, ocrModelName(a))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Speech lässt den Text vorlesen. Scheitert ein Teil bei allen Anbietern
// des Modells, scheitert die ganze Anfrage: Ein Text mit Lücke ist
// schlechter als ein Fehler, und ein anderes Modell spräche mit anderer Stimme.
func (o *Orchestrator) Speech(ctx context.Context, req SpeechRequest) (*SpeechAnswer, error) {
	input := strings.TrimSpace(req.Input)
	format := cmp.Or(req.Format, "mp3")
	switch n := utf8.RuneCountInString(input); {
	case n == 0:
		return nil, fmt.Errorf("%w: input ist leer", ErrSpeechInput)
	case n > protocol.MaxSpeechInput:
		return nil, fmt.Errorf("%w: input hat %d zeichen, höchstens %d", ErrSpeechInput, n, protocol.MaxSpeechInput)
	case !protocol.ValidSpeechFormat(format):
		return nil, fmt.Errorf("%w: response_format %q, erlaubt: %s", ErrSpeechInput, format, strings.Join(protocol.SpeechFormatNames, ", "))
	case req.Speed != 0 && (req.Speed < 0.25 || req.Speed > 4):
		return nil, fmt.Errorf("%w: speed %g, erlaubt 0.25 bis 4", ErrSpeechInput, req.Speed)
	}
	privacy, err := speechPrivacy(req.Privacy)
	if err != nil {
		return nil, err
	}
	if o.Discover != nil && privacy == protocol.PrivacyPublic {
		o.Discover(ctx, SkillSpeech)
	}
	texts := audio.SplitText(input, protocol.SpeechPartChars)
	partFormat := audio.PartFormat(format, len(texts))
	if partFormat != format && !audio.FFmpeg() {
		return nil, ErrSpeechNoFFmpeg
	}
	key := strings.TrimSpace(req.Voice)
	want := key
	if v, ok := o.SpeechVoices[key]; ok {
		want = v
	}
	model, voice, cands, err := o.pickSpeech(o.speechAgents(privacy), strings.TrimSpace(req.Model), want, key, time.Now())
	if err != nil {
		return nil, err
	}
	ans := &SpeechAnswer{TaskID: newID(), Model: model, Voice: voice, Format: format, Parts: len(texts)}
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !req.Deadline.IsZero() {
		cctx, cancel = context.WithDeadline(cctx, req.Deadline)
		defer cancel()
	}
	lang := detectLanguage(input)
	sizes := make([]int, len(texts))
	for i, t := range texts {
		sizes[i] = utf8.RuneCountInString(t)
	}
	data := make([][]byte, len(texts))
	rate := 0
	steps, first := o.dispatchParts(cctx, &o.speeches, cands, sizes, true,
		func(ctx context.Context, i int, a Agent) (func(), []Step, error) {
			sp := protocol.SpeechRequest{Input: texts[i], Voice: voice, Format: partFormat, Speed: req.Speed,
				Instructions: req.Instructions, Language: lang}
			au, u, st, err := o.speechPart(ctx, ans.TaskID, privacy, req.Deadline, sp, a)
			if err != nil {
				return nil, st, err
			}
			return func() {
				data[i] = au.Data
				rate = cmp.Or(rate, au.SampleRate)
				ans.PromptTokens += u.PromptTokens
				ans.CompletionTokens += u.CompletionTokens
			}, st, nil
		})
	for _, st := range steps {
		ans.Steps = append(ans.Steps, st...)
	}
	if first != nil {
		if pf := (partFailed{}); errors.As(first, &pf) {
			first = fmt.Errorf("%w: kein anbieter von %s lieferte (%w)", ErrSpeechUnavailable, model, first)
		}
		return ans, first
	}
	joined, err := audio.Join(ctx, format, data)
	if err != nil {
		return ans, fmt.Errorf("teile nicht zusammenzufügen: %w", err)
	}
	ans.Audio = protocol.Audio{Data: joined, MIME: protocol.SpeechFormats[format], SampleRate: rate}
	return ans, nil
}

// speechPart lässt einen Teil von genau einem Agenten sprechen.
func (o *Orchestrator) speechPart(ctx context.Context, taskID string, privacy protocol.PrivacyClass, deadline time.Time, sp protocol.SpeechRequest, a Agent) (*protocol.Audio, protocol.Usage, []Step, error) {
	r := &run{o: o, taskID: taskID, budget: &budget{}, part: true, req: Request{Privacy: privacy, Skill: SkillSpeech, Speech: &sp,
		Limits: protocol.Limits{PrivacyClass: privacy, Deadline: deadline}}}
	r.ans = &Answer{TaskID: taskID, Skill: SkillSpeech, Pattern: PatternSingle}
	res, _, err := r.exec(ctx, protocol.RoleTool, []Agent{a}, asIs, "", out{})
	if err != nil {
		return nil, protocol.Usage{}, r.ans.Steps, err
	}
	return res.Result.Audio, res.Usage, r.ans.Steps, nil
}

// checkSpeech prüft das Audio eines Sprach-Teilauftrags.
func checkSpeech(req *protocol.SpeechRequest, a *protocol.Audio) error {
	switch {
	case a == nil || len(a.Data) == 0:
		return errors.New("kein audio")
	case len(a.Data) > protocol.MaxAudioBytes:
		return fmt.Errorf("audio größer als %d bytes", protocol.MaxAudioBytes)
	case a.MIME != "" && a.MIME != protocol.SpeechFormats[req.Format]:
		return fmt.Errorf("audio als %s statt %s", a.MIME, protocol.SpeechFormats[req.Format])
	}
	return nil
}
