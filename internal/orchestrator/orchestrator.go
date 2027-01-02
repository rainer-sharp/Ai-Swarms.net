// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package orchestrator führt einen Auftrag nach einem Kooperationsmuster aus:
// single, parallel, Entwurf + Prüfer + Synthese (MVP-Muster) oder
// parallel mit anschließender Prüfung.
// Grundregel: Ersteller und Prüfer stammen aus verschiedenen Modellfamilien.
package orchestrator

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/pseudo"
)

// Agent ist ein Modell auf einem Knoten, lokal oder entfernt.
type Agent struct {
	ID         string   `json:"agent_id"`
	PeerID     string   `json:"peer_id"`
	Network    string   `json:"network,omitempty"` // Netz des entfernten Agenten
	Local      bool     `json:"local"`
	Trusted    bool     `json:"trusted"`
	Family     string   `json:"model_family"`
	Skills     []string `json:"skills"`
	ContextMax int      `json:"context_max"`
	Strength   int      `json:"strength,omitempty"` // 1–10, 0 = unbekannt
	// Strengths: abweichende Stärke je Fähigkeit oder Bereich (StrengthIn).
	Strengths map[string]int `json:"strengths,omitempty"`
	Tools     bool           `json:"tools,omitempty"`  // beherrscht Werkzeug-Aufrufe
	Vision    bool           `json:"vision,omitempty"` // versteht Bilder (Modalität "image")
	// ToolsRestricted: Dieser Agent sieht nur die Werkzeuge aus ToolsAllow und
	// keinen Verlauf mit anderen Werkzeugen.
	ToolsRestricted bool     `json:"tools_restricted,omitempty"`
	ToolsAllow      []string `json:"tools_allow,omitempty"`
	// Busy: der Peer meldete zuletzt keine freien Slots.
	Busy bool `json:"busy,omitempty"`
	// Slots: zuletzt gemeldete freie Slots des Peers (nur entfernte Agenten).
	Slots int `json:"slots,omitempty"`
	// Embed: Identität eines Embedding-Modells (spec/retrieval.md § 1).
	Embed *protocol.EmbedInfo `json:"embed,omitempty"`
	// Rerank: Identität eines Reranking-Modells (spec/retrieval.md § 8.2).
	Rerank *protocol.RerankInfo `json:"rerank,omitempty"`
	// OCR: erkennt Text in Bildern und versteht OCR-Teilaufträge (spec/ocr.md).
	OCR bool `json:"ocr,omitempty"`
	// Voices: Stimmen eines Sprachagenten, der Sprachaufträge versteht
	// (spec/speech.md § 5).
	Voices []string `json:"voices,omitempty"`
	// Loaded: Das Modell ist geladen; nil: unbekannt (loaded.go). LoadedAt:
	// Zeitpunkt dieser Angabe.
	Loaded   *bool     `json:"loaded,omitempty"`
	LoadedAt time.Time `json:"-"`
}

func (a Agent) key() string { return a.PeerID + "/" + a.ID }

// StrengthIn: Selbstauskunft zur Stärke in einer Fähigkeit, sonst im Bereich,
// sonst allgemein; 0 = unbekannt.
func (a Agent) StrengthIn(skill string) int {
	return protocol.StrengthIn(a.Strength, a.Strengths, skill)
}

type Task struct {
	TaskID     string
	SubtaskID  string
	Role       protocol.Role
	Skill      string
	Messages   []protocol.ChatMessage
	Limits     protocol.Limits
	JSONSchema string
	// Werkzeuge der aufrufenden Anwendung (OpenAI-Format), unverändert.
	Tools      json.RawMessage
	ToolChoice json.RawMessage
	// Audio: Aufnahme für eine Transkription.
	Audio *protocol.Audio
	// ImageGen: Bilderzeugung.
	ImageGen *protocol.ImageRequest
	// Embed: Texte in Vektoren verwandeln (embed.go).
	Embed *protocol.EmbedRequest
	// Rerank: Dokumente zu einer Frage bewerten (rerank.go).
	Rerank *protocol.RerankRequest
	// OCR: Text in einem Bild erkennen (ocr.go).
	OCR *protocol.Image
	// Speech: Text vorlesen (speech.go).
	Speech *protocol.SpeechRequest
	// Job: asynchroner Auftrag mit Lease, zu dem der Teilauftrag gehört.
	Job *protocol.JobRef
	// OnDelta: nicht nil, wenn der Schritt gestreamt wird. Der Executor meldet
	// neuen Antworttext (content) und Text der Denkphase des Modells
	// (reasoning); maßgeblich bleibt das Ergebnis.
	OnDelta func(content, reasoning string)
	// flush gibt nach dem Teilauftrag aus, was das Zurücktauschen der
	// Platzhalter beim Streaming noch zurückhält (reduced).
	flush func()
}

type Executor interface {
	Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error)
}

type Directory interface {
	Agents() []Agent
}

type Pattern string

const (
	PatternSingle      Pattern = "single"
	PatternParallel    Pattern = "parallel"
	PatternDraftVerify Pattern = "draft_verify_synthesize"
	// PatternParallelVerify: parallel, danach Prüfung und ggf. Überarbeitung.
	PatternParallelVerify Pattern = "parallel_verify"
	// PatternCascade: erst ein günstiges Modell, Prüfung durch eine andere
	// Familie, nur bei Mängeln löst das beste Modell neu (spec/cooperation.md § 5).
	PatternCascade Pattern = "cascade"
	// PatternDecompose: Ein Planer zerlegt den Auftrag in einen Graphen aus
	// Teilaufgaben, jede mit eigenem Muster; eine Synthese führt die
	// Ergebnisse zusammen (spec/cooperation.md § 6, decompose.go).
	PatternDecompose Pattern = "decompose"
)

// Patterns: die Muster, zwischen denen der Bandit wählt. decompose gehört
// (noch) nicht dazu: Es lohnt sich nur bei mehrteiligen Aufträgen, und ob es
// das tut, ist ungemessen. Es läuft nur auf ausdrücklichen Wunsch.
var Patterns = []Pattern{PatternSingle, PatternParallel, PatternDraftVerify, PatternParallelVerify, PatternCascade}

// KnownPattern: p ist ein Muster, das Run ausführen kann.
func KnownPattern(p Pattern) bool { return p == PatternDecompose || slices.Contains(Patterns, p) }

// CheckPattern: nil, wenn p leer (Standard) oder bekannt ist, sonst
// ErrUnknownPattern mit den erlaubten Mustern.
func CheckPattern(p Pattern) error {
	if p == "" || KnownPattern(p) {
		return nil
	}
	return fmt.Errorf("%w: %q (%s)", ErrUnknownPattern, p, patternList())
}

// ErrUnknownPattern: Die Anfrage nennt ein Muster, das es nicht gibt (etwa
// ein Tippfehler im Modellnamen); das Gateway antwortet mit 400.
var ErrUnknownPattern = errors.New("muster unbekannt")

// Choice beschreibt, zwischen welchen Mustern ein Auftrag wählen kann.
type Choice struct {
	Skill    string
	Feasible []Pattern // mit den verfügbaren Agenten besetzbar
	Default  Pattern   // Muster nach Regel (tasks.pattern)
	// Remaining: Zeit bis zur Frist der Anfrage; 0: keine Frist.
	Remaining time.Duration
}

type Request struct {
	Messages []protocol.ChatMessage
	Pattern  Pattern
	Privacy  protocol.PrivacyClass
	Skill    string // leer: Router entscheidet
	// Domain: Fachgebiet (domain.finance), none: nicht erkennen; leer: Der
	// Router erkennt es, wenn auch Skill leer ist (domain.go).
	Domain string
	Limits protocol.Limits
	// Agents begrenzt die Auswahl auf diese Agent-IDs (leer: alle). Für
	// Messungen und Ablationen, z. B. um Modellwechsel auf einem Server zu vermeiden.
	Agents []string
	// Trace liefert die Texte der Zwischenschritte in Step.Output mit (für
	// Messungen: Trefferquote des Prüfers, Wirkung der Synthese).
	Trace bool
	// Tools: Werkzeuge der aufrufenden Anwendung, etwa eines Coding-Agenten.
	// Mit Werkzeugen gilt immer das Muster single, nur werkzeugfähige Agenten
	// und nie die Freigabeklasse public (Werkzeug-Aufrufe führt die Anwendung
	// auf dem eigenen Rechner aus).
	Tools      json.RawMessage
	ToolChoice json.RawMessage
	// Audio: Transkription statt Chat. Läuft immer als single mit der
	// Fähigkeit audio.transcribe und nie in der Freigabeklasse public.
	Audio *protocol.Audio
	// ImageGen: Bilderzeugung statt Chat. Läuft immer als single mit der
	// Fähigkeit image.generate; reduced gilt dabei wie trusted.
	ImageGen *protocol.ImageRequest
	// Embed: Embedding-Teilauftrag (embed.go); nur über Orchestrator.Embed.
	Embed *protocol.EmbedRequest
	// Rerank: Reranking-Teilauftrag (rerank.go); nur über Orchestrator.Rerank.
	Rerank *protocol.RerankRequest
	// OCR: OCR-Teilauftrag (ocr.go); nur über Orchestrator.OCR.
	OCR *protocol.Image
	// Speech: Sprach-Teilauftrag (speech.go); nur über Orchestrator.Speech.
	Speech *protocol.SpeechRequest
	// PseudonymizeTerms: eigene Begriffe, die bei reduced für fremde Knoten
	// immer ersetzt werden (tasks.pseudonymize_terms).
	PseudonymizeTerms []string
	// Job: asynchroner Auftrag mit Lease; geht mit jedem Teilauftrag an die
	// Anbieter (Epoche gegen doppelte Ausführung, spec/cooperation.md § 7.3).
	Job *protocol.JobRef
	// Resume: Prüfpunkt, ab dem ein Ersatzkoordinator fortsetzt;
	// OnCheckpoint meldet neue Prüfpunkte. Beides nutzt bisher nur decompose:
	// Plan und fertige Teilergebnisse. Andere Muster beginnen neu.
	Resume       *Checkpoint
	OnCheckpoint func(Checkpoint)
	// Checks: Prüffälle für den Code der Antwort (spec/cooperation.md § 2.5);
	// sie gehen an keinen Agenten. nil: keine Prüfung.
	Checks *Checks
	// Stream: nicht nil, wenn die Antwort gestreamt wird. Run ruft es aus
	// mehreren Goroutinen auf, nie gleichzeitig. Audio wird nicht gestreamt,
	// Werkzeug-Aufrufe nicht als Zwischenstand (nur der Text).
	Stream func(Event)
}

// EventKind: Art eines Zwischenstands beim Streaming.
type EventKind int

const (
	// EventReasoning: Text der Denkphase: Überschriften der Schritte, Entwürfe,
	// Prüfurteile und das Nachdenken des Modells, das die Antwort schreibt.
	EventReasoning EventKind = iota
	// EventContent: Text der Antwort, nur aus einem Schritt, nach dem keine
	// Prüfung mehr folgt.
	EventContent
	// EventRestart: Der bisher gestreamte Antworttext ist verworfen (Schritt
	// fehlgeschlagen); es folgt eine neue Fassung.
	EventRestart
)

// Event ist ein Zwischenstand beim Streaming.
type Event struct {
	Kind EventKind
	Text string
}

// SkillTranscribe: Fähigkeit von Transkriptionsmodellen.
const SkillTranscribe = "audio.transcribe"

// SkillImageGen: Fähigkeit von Bildmodellen, die Bilder erzeugen.
const SkillImageGen = "image.generate"

// specialSkill: Fähigkeit eines Modells, das keine Chat-Aufträge versteht
// (Transkription, Bilderzeugung). Solche Aufträge gehen nur an Agenten, die
// genau diese Fähigkeit anbieten, und diese Agenten bekommen nichts anderes.
func specialSkill(s string) bool {
	return strings.HasPrefix(s, "audio.") || s == SkillImageGen || s == SkillEmbed || s == SkillRerank || s == SkillOCR
}

type Step struct {
	Role       protocol.Role `json:"role"`
	AgentID    string        `json:"agent_id"`
	PeerID     string        `json:"peer_id"`
	Family     string        `json:"model_family"`
	Status     string        `json:"status"`
	DurationMs int64         `json:"duration_ms"`
	// Tokens laut Backend; 0 bei Fehlschlag.
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	Error            string `json:"error,omitempty"`
	// Verdict: Urteil eines Prüfers ("ok" oder "issues"), nur bei gültigem
	// Urteil; Grundlage für das Kompetenzprofil (spec/cooperation.md § 2.2).
	Verdict string `json:"verdict,omitempty"`
	// Output: Text des Schritts, nur bei Request.Trace und Erfolg.
	Output string `json:"output,omitempty"`
	// Node und Skill: Teilaufgabe des Musters decompose, zu der der Schritt
	// gehört, und ihre Fähigkeit (sonst leer: die des Auftrags).
	Node  string `json:"node,omitempty"`
	Skill string `json:"skill,omitempty"`
	// Check: Ergebnis der Prüffälle (Request.Checks) für diesen Ersteller.
	Check *CheckResult `json:"check,omitempty"`
	// SubtaskID: Teilauftrag des Schritts, wie in seiner Quittung
	// (spec/credit.md § 6.1).
	SubtaskID string `json:"subtask_id,omitempty"`
	// Thinking: "off", wenn der Schritt ohne Nachdenken laufen sollte
	// (Latenz-Regler, spec/cooperation.md § 4.3).
	Thinking string `json:"thinking,omitempty"`
}

// Answer trägt Herkunft, Prüfurteil und Einschränkungen.
type Answer struct {
	TaskID    string              `json:"task_id"`
	Content   string              `json:"-"`
	ToolCalls []protocol.ToolCall `json:"-"`
	// Images: erzeugte Bilder (Bilderzeugung).
	Images  []protocol.Image `json:"-"`
	Pattern Pattern          `json:"pattern"`
	Skill   string           `json:"skill"`
	// Domain: Fachgebiet der Anfrage, genannt oder erkannt, auch wenn es
	// niemand anbietet und deshalb nichts bewirkt (spec/domains.md § 3).
	Domain string `json:"domain,omitempty"`
	// SelectedBy: wer das Muster gewählt hat: request, rules oder bandit.
	SelectedBy string `json:"selected_by,omitempty"`
	// RoutedBy: wer die Aufgabenart (Skill) bestimmt hat: request, rules oder
	// model (Router-Modell, spec/cooperation.md § 3.4).
	RoutedBy string `json:"routed_by,omitempty"`
	// Escalated: In der Kaskade hat das beste Modell neu gelöst.
	Escalated   bool     `json:"escalated,omitempty"`
	Verdict     string   `json:"verdict,omitempty"`
	Issues      []string `json:"issues,omitempty"`
	Limitations []string `json:"limitations,omitempty"`
	Steps       []Step   `json:"steps"`
	// Graph: Teilaufgaben des Musters decompose, ohne ihre Texte.
	Graph []GraphNode `json:"graph,omitempty"`
	// Check: Ergebnis der Prüffälle für die Endantwort (Request.Checks).
	Check *CheckResult `json:"check,omitempty"`
	// Speed: Tempostufe des Latenz-Reglers für diesen Auftrag (0–5,
	// spec/cooperation.md § 4.3).
	Speed int `json:"speed_level,omitempty"`
}

type Orchestrator struct {
	Dir      Directory
	Exec     Executor
	Parallel int // Zahl unabhängiger Lösungen im Muster parallel
	// Default: Muster, wenn die Anfrage keines nennt (leer: draft_verify_synthesize).
	Default Pattern
	// Choose wählt das Muster, wenn die Anfrage keines nennt (Bandit, spec/
	// cooperation.md § 3); nil: Default.
	Choose func(Choice) Pattern
	// Rate liefert die gemessene Bewertung eines Agenten in einer Fähigkeit
	// (Kompetenzprofil); ok=false, wenn noch keine vorliegt.
	Rate func(a Agent, skill string) (r float64, ok bool)
	// Cast besetzt Rollen nach Kompetenzprofil (spec/cooperation.md § 3.1):
	// eine Ziehung aus der Bewertung des Agenten als Ersteller oder, mit
	// verifier, als Prüfer; höher ist besser. Sie entscheidet unter gleich
	// geeigneten, nicht ausgelasteten Agenten. nil: bisherige Regeln
	// (Ersteller nach Auslastung im Wechsel, Prüfer nach Stärke).
	Cast func(a Agent, skill string, verifier bool) float64
	// Measure liefert Bewertung und Unsicherheit eines Agenten als Ersteller
	// für Vergleiche bei Planung und Besetzung (spec/cooperation.md § 6.3,
	// fit.go); ok=false, solange Messdaten fehlen. nil: ohne Messwerte.
	Measure func(a Agent, skill string) (r, rd float64, ok bool)
	// Theta liefert die Konfidenzschwelle der Kaskade (Regler, spec/
	// cooperation.md § 4.1); nil oder 0: Kriterium 3 ist aus.
	Theta func(skill string) float64
	// Check prüft den Code einer Antwort mit den Prüffällen der Anfrage in
	// der Sandbox (spec/cooperation.md § 2.5); nil: keine Sandbox.
	Check func(ctx context.Context, answer string, c *Checks) *CheckResult

	// RouterAgent: Agent-ID des Modells, das Anfragen einordnet, die die
	// Regeln für general halten (spec/cooperation.md § 3.4); leer: nur Regeln.
	RouterAgent string
	// Discover sucht Anbieter einer Fähigkeit im offenen Netz, bevor ein
	// Auftrag mit Freigabeklasse public oder reduced besetzt wird; nil: keine
	// Suche.
	Discover func(ctx context.Context, skill string)

	// EmbedRef prüft, ob ein Embedding-Modell zum Bezug für seinen Namen
	// passt, und legt beim ersten Mal den Bezug an (spec/retrieval.md § 1);
	// nil: jeder Anbieter mit passendem Namen.
	EmbedRef func(protocol.EmbedInfo) bool
	// RerankRef: dasselbe für Reranking-Modelle (spec/retrieval.md § 8.2).
	RerankRef func(protocol.RerankInfo) bool
	// Speed liefert die Tempostufe des Latenz-Reglers für eine Fähigkeit
	// (0–5, spec/cooperation.md § 4.3); nil oder 0: wie bisher.
	Speed func(skill string) int
	// ImageOCR: Bilder einer Chat-Anfrage zuerst von OCR-Agenten lesen
	// lassen (spec/ocr.md § 4): fallback (auch leer), always, never.
	ImageOCR string
	// SpeechVoices ordnet Stimmennamen der Anwendungen Stimmen der
	// Sprachmodelle zu (tasks.speech_voices, spec/speech.md § 2).
	SpeechVoices map[string]string
	// FirstToken: Wartezeit auf das erste Token eines Schritts, bevor eine
	// Ersatzanfrage an den nächsten Kandidaten geht, solange für den Agenten
	// keine Messwerte vorliegen (spec/cooperation.md § 4.4); 0: keine
	// Ersatzanfragen.
	FirstToken time.Duration
	// FirstTokens: gemessene Zeiten bis zum ersten Token; der Knoten nimmt die
	// des Kompetenzprofils, damit sie einen Neustart überdauern. nil: nur im
	// Speicher.
	FirstTokens *profile.FirstTokens

	load     loadTracker
	ttft     profile.FirstTokens
	router   routerState
	embeds   partBook
	reranks  partBook
	ocrs     partBook
	speeches partBook
	voices   voiceMemory
}

var ErrNoAgent = errors.New("kein passender agent verfügbar")

// ErrPrivacy: Kein Agent ist wählbar, weil die Freigabeklasse der Anfrage alle
// bekannten ausschließt. Ein solcher Fehler ist zugleich ErrNoAgent; die
// Ursache liegt in der Anfrage, das Gateway antwortet mit 400.
var ErrPrivacy = errors.New("freigabeklasse schließt alle agenten aus")

// privacyError trägt die erklärende Meldung und gilt als ErrNoAgent und ErrPrivacy.
type privacyError struct{ msg string }

func (e privacyError) Error() string        { return e.msg }
func (e privacyError) Is(target error) bool { return target == ErrNoAgent || target == ErrPrivacy }

// ErrToolsNotAllowed: Die Werkzeug-Aufrufe eines Modells führt die Anwendung auf
// dem eigenen Rechner aus. Ohne Agent, dem die Werkzeuge freigegeben sind, läuft
// ein solcher Auftrag nicht (spec/privacy-classes.md).
var ErrToolsNotAllowed = errors.New("kein agent mit freigabe für diese werkzeuge")

// patternList: die erlaubten Muster für Fehlermeldungen.
func patternList() string {
	names := []string{}
	for _, p := range append(slices.Clone(Patterns), PatternDecompose) {
		names = append(names, string(p))
	}
	return "erlaubt: " + strings.Join(names, ", ")
}

// hasTools: Bringt die Anfrage Werkzeuge mit?
func hasTools(req Request) bool {
	t := strings.TrimSpace(string(req.Tools))
	return t != "" && t != "null" && t != "[]"
}

// ErrBusy: Der Anbieter ist gerade ausgelastet (keine freien Slots,
// Ratenlimit). Anders als andere Absagen lohnt hier ein späterer Versuch.
var ErrBusy = errors.New("anbieter ausgelastet")

// ErrUnavailable: Der Anbieter war vorübergehend nicht erreichbar oder fiel
// während des Teilauftrags aus (Verbindung, Absturz, Fehler seines Backends).
// Sind alle Kandidaten so ausgefallen oder ausgelastet, wartet exec kurz und
// versucht es erneut – ein Knoten, der gerade neu startet, ist oft nach
// Sekunden zurück.
var ErrUnavailable = errors.New("anbieter nicht erreichbar")

// Warten auf ausgelastete Anbieter: wachsende Abstände mit Zufall, insgesamt
// höchstens busyMaxWait und nie über die Deadline des Auftrags hinaus.
var (
	busyFirstWait = time.Second
	busyMaxStep   = 8 * time.Second
	busyMaxWait   = 2 * time.Minute
	// unavailMaxWait: höchstens so lange auf Anbieter warten, die nur
	// ausgefallen sind (nicht ausgelastet); ein dauerhafter Fehler soll den
	// Auftrag nicht lange aufhalten.
	unavailMaxWait = 30 * time.Second
)

// maxVerifyTries begrenzt die Prüfversuche, wenn Urteile unbrauchbar sind.
const maxVerifyTries = 2

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// run hält den Zustand eines Auftragsgraphen.
type run struct {
	domainBy string // wer das Fachgebiet bestimmt hat (RoutedBy)
	o        *Orchestrator
	req      Request
	taskID   string
	ans      *Answer
	budget   *budget // verbrauchte Teilaufträge, bei decompose mit den Teilaufgaben geteilt
	en       bool    // englische Anfrage: Texte im Denkbereich englisch (labels.go)
	mu       sync.Mutex
	images   bool              // Anfrage mit Bildern: nur Agenten mit Vision
	levels   map[string]string // decompose: Stufe je Fähigkeit (fit.go)
	// speed: Tempostufe des Latenz-Reglers (thinkingOff).
	speed int
	// part: Teilauftrag von dispatchParts (parts.go). Ist der Anbieter nicht
	// erreichbar, kehrt exec sofort zurück: Die Verteilung weicht selbst auf
	// einen anderen aus, statt bis zu unavailMaxWait auf diesen zu warten.
	part bool

	// Pseudonymisierung bei reduced, angelegt beim ersten fremden Agenten.
	pzMu   sync.Mutex
	pz     *pseudo.Mapping
	pzConv []protocol.ChatMessage // gekürztes Gespräch für fremde Agenten
	pzErr  error

	emitMu   sync.Mutex
	reasoned bool // schon Text in der Denkphase
	blank    bool // Denkphase endet mit einer Leerzeile
}

// MaxSpeed: höchste Tempostufe des Latenz-Reglers.
const MaxSpeed = 5

// thinkingOff: Auf Tempostufe 1 antworten Prüfer ohne Nachdenken, ab Stufe 2
// auch Synthese und Planer (spec/cooperation.md § 4.3). Ersteller denken
// immer wie gewohnt: Ihre Antwort ist das Ergebnis.
func (r *run) thinkingOff(role protocol.Role) bool {
	switch role {
	case protocol.RoleVerifier:
		return r.speed >= 1
	case protocol.RoleSynthesizer, protocol.RolePlanner:
		return r.speed >= 2
	}
	return false
}

// budget zählt die Teilaufträge eines Auftrags gegen limits.max_subtasks.
type budget struct {
	mu sync.Mutex
	n  int
}

// take belegt einen Teilauftrag; false, wenn das Budget erschöpft ist.
func (b *budget) take(lim int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if lim > 0 && b.n >= lim {
		return false
	}
	b.n++
	return true
}

// give gibt einen Teilauftrag zurück, bei dem keine Arbeit anfiel.
func (b *budget) give() {
	b.mu.Lock()
	b.n--
	b.mu.Unlock()
}

// target: wohin der Text eines Schritts beim Streaming geht.
type target int

const (
	toNone      target = iota // nur die Überschrift
	toReasoning               // Denkphase: ungeprüfter Text
	toContent                 // Antwort: danach folgt keine Prüfung
)

// out beschreibt das Streaming eines Schritts. label: Überschrift in der
// Denkphase (leer: keine). Der Nullwert streamt nichts.
type out struct {
	label string
	to    target
	// maxTokens begrenzt die Ausgabe zusätzlich zur Grenze der Anfrage.
	maxTokens int
}

// streaming: Diese Anfrage wird gestreamt. Mit Werkzeugen läuft nur der
// Text live; die Aufrufe kommen erst mit dem geprüften Ergebnis
// (checkToolCalls), damit kein nicht freigegebener Aufruf den Client erreicht.
func (r *run) streaming() bool {
	return r.req.Stream != nil && r.req.Audio == nil && r.req.ImageGen == nil
}

func (r *run) emit(k EventKind, s string) {
	if !r.streaming() || s == "" && k != EventRestart {
		return
	}
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	if k == EventReasoning {
		r.reasoned, r.blank = true, strings.HasSuffix(s, "\n\n")
	}
	r.req.Stream(Event{Kind: k, Text: s})
}

// note schreibt einen eigenen Absatz in die Denkphase.
func (r *run) note(s string) {
	r.emitMu.Lock()
	sep := r.reasoned && !r.blank
	r.emitMu.Unlock()
	if sep {
		s = "\n\n" + s
	}
	r.emit(EventReasoning, s)
}

// agentName: kurzer Name für die Denkphase (Modell ohne Backend-Präfix).
func agentName(a Agent) string {
	return a.ID[strings.LastIndex(a.ID, "/")+1:]
}

func (o *Orchestrator) Run(ctx context.Context, req Request) (*Answer, error) {
	if err := CheckPattern(req.Pattern); err != nil {
		return nil, err
	}
	if !req.Privacy.Valid() {
		return nil, fmt.Errorf("privacy_class %q unbekannt", req.Privacy)
	}
	var err error
	if req.Domain, err = CleanDomain(req.Domain); err != nil {
		return nil, err
	}
	if req.Audio != nil {
		// Stimmen sind personenbezogene Daten: Audio nur bis trusted.
		if req.Privacy == protocol.PrivacyPublic {
			return nil, privacyError{"audio geht nicht an fremde knoten (freigabeklasse public); höchstens trusted"}
		}
		if len(req.Audio.Data) == 0 || len(req.Audio.Data) > protocol.MaxAudioBytes {
			return nil, fmt.Errorf("aufnahme leer oder größer als %d bytes", protocol.MaxAudioBytes)
		}
		req.Skill, req.Pattern, req.Tools = SkillTranscribe, PatternSingle, nil
		// Eine Aufnahme lässt sich nicht pseudonymisieren: reduced bleibt
		// bei Audio im vertrauten Kreis.
		if req.Privacy == protocol.PrivacyReduced {
			req.Privacy = protocol.PrivacyTrusted
		}
	}
	if g := req.ImageGen; g != nil {
		switch {
		case strings.TrimSpace(g.Prompt) == "" || len(g.Prompt) > protocol.MaxImagePrompt:
			return nil, fmt.Errorf("bildbeschreibung leer oder länger als %d bytes", protocol.MaxImagePrompt)
		case g.N < 0 || g.N > protocol.MaxGeneratedImages:
			return nil, fmt.Errorf("höchstens %d bilder je auftrag", protocol.MaxGeneratedImages)
		case g.Size != "" && !imageSizeRe.MatchString(g.Size):
			return nil, fmt.Errorf("bildgröße %q: erwartet breitexhöhe, z. b. 1024x1024", g.Size)
		}
		req.Skill, req.Pattern, req.Tools, req.Audio = SkillImageGen, PatternSingle, nil, nil
		// Eine pseudonymisierte Beschreibung ergäbe ein Bild mit Platzhaltern:
		// reduced bleibt bei der Bilderzeugung im vertrauten Kreis.
		if req.Privacy == protocol.PrivacyReduced {
			req.Privacy = protocol.PrivacyTrusted
		}
	}
	imageTrusted := false
	if hasImages(req.Messages) {
		if n := protocol.ImageBytes(req.Messages); n > protocol.MaxImageBytes {
			return nil, fmt.Errorf("bilder zusammen %d bytes, erlaubt sind %d", n, protocol.MaxImageBytes)
		}
		// Ein Bild lässt sich nicht pseudonymisieren: reduced bleibt bei
		// Bildern im vertrauten Kreis.
		if req.Privacy == protocol.PrivacyReduced {
			req.Privacy, imageTrusted = protocol.PrivacyTrusted, true
		}
	}
	// Bilder zuerst als Text lesen lassen, wenn sonst niemand sie versteht
	// oder es so eingestellt ist (spec/ocr.md § 4).
	req, ocrAns, ocrErr := o.imageOCR(ctx, req)
	if ocrErr != nil && cmp.Or(o.ImageOCR, ImageOCRFallback) != ImageOCRAlways {
		ans := &Answer{TaskID: newID(), Pattern: req.Pattern, Skill: req.Skill}
		if ocrAns != nil {
			ans.Steps = ocrAns.Steps
		}
		return ans, fmt.Errorf("texterkennung der bilder gescheitert: %w", ocrErr)
	}
	if req.Checks != nil && req.Skill == "" {
		req.Skill = SkillCode
	}
	routedBy := routedByRequest
	if req.Skill == "" {
		req.Skill, routedBy = Route(req.Messages), routedByRules
	}
	domainBy := routedByRequest
	if req.Domain == "" && routedBy == routedByRules {
		req.Domain, domainBy = RouteDomain(req.Messages), routedByRules
	}
	if specialSkill(req.Skill) {
		req.Domain = ""
	}
	if !req.Limits.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, req.Limits.Deadline)
		defer cancel()
	}
	req.Limits.PrivacyClass = req.Privacy
	if hasTools(req) {
		req.Pattern = PatternSingle // Prüfer und Synthese passen nicht in den Werkzeug-Kreislauf
	}
	r := &run{o: o, req: req, taskID: newID(), images: hasImages(req.Messages), budget: &budget{}, en: English(req.Messages), domainBy: domainBy}
	r.ans = &Answer{TaskID: r.taskID, Pattern: req.Pattern, Skill: req.Skill, SelectedBy: "request", RoutedBy: routedBy}
	if routedBy == routedByRules && req.Skill == "general" {
		r.routeModel(ctx)
	}
	r.applyDomain()
	req.Skill, req.Domain = r.req.Skill, r.req.Domain
	if o.Speed != nil && req.Audio == nil && req.ImageGen == nil {
		r.speed = min(max(o.Speed(req.Skill), 0), MaxSpeed)
		r.ans.Speed = r.speed
	}
	if o.Discover != nil && (req.Privacy == protocol.PrivacyPublic || req.Privacy == protocol.PrivacyReduced) {
		if !isDomain(req.Skill) || routedBy == routedByRequest {
			o.Discover(ctx, req.Skill)
		}
		// Ein Fachgebiet bieten wenige an, und Fremde zählen dafür erst mit
		// Messwerten: Auch Generalisten kommen in Frage.
		if isDomain(req.Skill) {
			o.Discover(ctx, "general")
		}
		// Viele Anbieter geben nur code an, nicht jede Sprache einzeln.
		if strings.HasPrefix(req.Skill, "code.") && !slices.ContainsFunc(o.Dir.Agents(), func(a Agent) bool { return slices.Contains(a.Skills, req.Skill) }) {
			o.Discover(ctx, "code")
		}
	}
	if ocrAns != nil {
		r.ans.Steps = append(r.ans.Steps, ocrAns.Steps...)
	}
	if ocrErr != nil {
		r.limit("texterkennung der bilder gescheitert, die modelle sehen nur die bilder: " + ocrErr.Error())
	}
	if imageTrusted {
		r.limit("bilder lassen sich nicht pseudonymisieren: reduced gilt für diese anfrage wie trusted, nur eigene und vertraute knoten")
	}
	if req.Pattern == "" {
		r.req.Pattern, r.ans.SelectedBy = cmp.Or(o.Default, PatternDraftVerify), "rules"
		if o.Choose != nil {
			var remaining time.Duration
			if d := req.Limits.Deadline; !d.IsZero() {
				remaining = max(time.Until(d), time.Millisecond)
			}
			if p := o.Choose(Choice{Skill: req.Skill, Feasible: r.feasible(), Default: r.req.Pattern, Remaining: remaining}); p != "" {
				r.req.Pattern, r.ans.SelectedBy = p, "bandit"
			}
		}
		r.ans.Pattern = r.req.Pattern
	}
	req = r.req

	err = r.runPattern(ctx)
	switch {
	case hasTools(req) && errors.Is(err, ErrNoAgent):
		err = ErrToolsNotAllowed
	case errors.Is(err, ErrNoAgent) && req.ImageGen != nil && !errors.Is(err, ErrPrivacy):
		err = fmt.Errorf("%w: kein modell zur bilderzeugung erreichbar (in der modellkonfiguration skills: [%s])", ErrNoAgent, SkillImageGen)
	case errors.Is(err, ErrNoAgent):
		err = noAgentReason(o.Dir.Agents(), req)
		if imageTrusted && errors.Is(err, ErrPrivacy) {
			err = privacyError{"bilder lassen sich nicht pseudonymisieren, deshalb gilt reduced hier wie trusted: " + err.Error()}
		}
	case errors.Is(err, ErrNotPseudonymized):
		// Nur fremde Agenten, und für sie fehlt die Pseudonymisierung: die
		// Ursache liegt in Anfrage und Einrichtung, nicht bei einem Peer.
		err = privacyError{fmt.Sprintf("%v: freigabeklasse reduced schickt fremden knoten nur pseudonymisierte anfragen, "+
			"und namen erkennt ein eigenes oder vertrautes modell; das ging nicht (%v). "+
			"darf der inhalt öffentlich sein, die anfrage mit X-SwarmAiNet-Privacy: public senden", ErrNoAgent, r.pzErr)}
	}
	if err != nil {
		return r.ans, err
	}
	r.checkAnswer(ctx)
	return r.ans, nil
}

var imageSizeRe = regexp.MustCompile(`^[1-9][0-9]{1,3}x[1-9][0-9]{1,3}$`)
