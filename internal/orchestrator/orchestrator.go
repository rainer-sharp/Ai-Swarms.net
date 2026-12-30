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
	"log/slog"
	mrand "math/rand/v2"
	"regexp"
	"slices"
	"sort"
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
	Tools      bool     `json:"tools,omitempty"`    // beherrscht Werkzeug-Aufrufe
	Vision     bool     `json:"vision,omitempty"`   // versteht Bilder (Modalität "image")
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
	Limits   protocol.Limits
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

// loadTracker verteilt Teilaufträge auf gleich geeignete Agenten: wer gerade
// weniger zu tun hat und länger nicht dran war, kommt zuerst.
type loadTracker struct {
	mu     sync.Mutex
	seq    uint64
	agents map[string]*agentLoad
	peers  map[string]int // laufende Teilaufträge je Peer
}

type agentLoad struct {
	inflight int
	lastPick uint64    // 0 = noch nie gewählt
	full     bool      // eigene laufende Teilaufträge belegen alle gemeldeten Slots des Peers
	answered time.Time // letztes erstes Token
}

func (l *loadTracker) get(a Agent) agentLoad {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out agentLoad
	if s := l.agents[a.key()]; s != nil {
		out = *s
	}
	out.full = !a.Local && a.Slots > 0 && l.peers[a.PeerID] >= a.Slots
	return out
}

// answered merkt sich, dass a eben ein erstes Token geschickt hat.
func (l *loadTracker) answered(a Agent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.agents[a.key()]; s != nil { // begin hat ihn angelegt
		s.answered = time.Now()
	}
}

// peerInflight liefert die eigenen laufenden Teilaufträge bei einem Peer.
func (l *loadTracker) peerInflight(peer string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.peers[peer]
}

// begin markiert einen Teilauftrag als laufend; der Rückgabewert beendet ihn.
func (l *loadTracker) begin(a Agent) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.agents == nil {
		l.agents = map[string]*agentLoad{}
		l.peers = map[string]int{}
	}
	s := l.agents[a.key()]
	if s == nil {
		s = &agentLoad{}
		l.agents[a.key()] = s
	}
	l.seq++
	s.inflight++
	s.lastPick = l.seq
	l.peers[a.PeerID]++
	pruneOldest(l.agents,
		func(s *agentLoad) bool { return s.inflight > 0 },
		func(s *agentLoad) int64 { return int64(s.lastPick) })
	return func() {
		l.mu.Lock()
		s.inflight--
		if l.peers[a.PeerID]--; l.peers[a.PeerID] == 0 {
			delete(l.peers, a.PeerID)
		}
		l.mu.Unlock()
	}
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
	o      *Orchestrator
	req    Request
	taskID string
	ans    *Answer
	budget *budget // verbrauchte Teilaufträge, bei decompose mit den Teilaufgaben geteilt
	en     bool    // englische Anfrage: Texte im Denkbereich englisch (labels.go)
	mu     sync.Mutex
	images bool              // Anfrage mit Bildern: nur Agenten mit Vision
	levels map[string]string // decompose: Stufe je Fähigkeit (fit.go)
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
	if !req.Limits.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, req.Limits.Deadline)
		defer cancel()
	}
	req.Limits.PrivacyClass = req.Privacy
	if hasTools(req) {
		req.Pattern = PatternSingle // Prüfer und Synthese passen nicht in den Werkzeug-Kreislauf
	}
	r := &run{o: o, req: req, taskID: newID(), images: hasImages(req.Messages), budget: &budget{}, en: English(req.Messages)}
	r.ans = &Answer{TaskID: r.taskID, Pattern: req.Pattern, Skill: req.Skill, SelectedBy: "request", RoutedBy: routedBy}
	if routedBy == routedByRules && req.Skill == "general" {
		r.routeModel(ctx)
		req.Skill = r.req.Skill
	}
	if o.Speed != nil && req.Audio == nil && req.ImageGen == nil {
		r.speed = min(max(o.Speed(req.Skill), 0), MaxSpeed)
		r.ans.Speed = r.speed
	}
	if o.Discover != nil && (req.Privacy == protocol.PrivacyPublic || req.Privacy == protocol.PrivacyReduced) {
		o.Discover(ctx, req.Skill)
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

	err := r.runPattern(ctx)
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

// runPattern führt den Auftrag nach r.req.Pattern aus.
func (r *run) runPattern(ctx context.Context) error {
	switch r.req.Pattern {
	case PatternSingle:
		return r.single(ctx)
	case PatternParallel:
		return r.parallel(ctx)
	case PatternParallelVerify:
		return r.parallelVerify(ctx)
	case PatternDraftVerify:
		return r.draftVerify(ctx)
	case PatternCascade:
		return r.cascade(ctx)
	case PatternDecompose:
		return r.decompose(ctx)
	}
	return fmt.Errorf("pattern %q unbekannt", r.req.Pattern)
}

// candidates filtert hart (Freigabeklasse) und sortiert nach Eignung.
func (r *run) candidates(skill string, preferLocal bool, exclude func(Agent) bool) []Agent {
	return r.rank(skill, preferLocal, true, exclude, r.cast(skill, false))
}

// cast: Ziehung je Agent für die Besetzung nach Profil; nil ohne Profil.
func (r *run) cast(skill string, verifier bool) func(Agent) float64 {
	if r.o.Cast == nil {
		return nil
	}
	return func(a Agent) float64 { return r.o.Cast(a, skill, verifier) }
}

// coordinators: Kandidaten für Planer und Synthese (Fähigkeit general,
// eigene Modelle zuerst). Wie bei Prüfern ohne Rotation nach Auslastung:
// Diese Rollen sehen das ganze Bild und führen zusammen, ein schwaches
// Modell verdirbt dort die Arbeit der anderen; bei gleicher Eignung
// entscheidet die Stärke.
func (r *run) coordinators() []Agent {
	return r.rank("general", true, false, nil, nil)
}

// verifierCandidates sortiert Prüfer ohne Rotation: Bei gleicher Eignung
// zählt die Modellstärke mehr als die Auslastung, denn ein schwacher Prüfer,
// der vorschnell "ok" meldet, entwertet die Prüfung.
func (r *run) verifierCandidates(exclude func(Agent) bool) []Agent {
	return r.rank(r.req.Skill, false, false, exclude, r.cast(r.req.Skill, true))
}

// rank filtert und sortiert. balance: bei Gleichstand nach Auslastung im
// Wechsel verteilen; sonst nach Stärke, Kontextgröße, eigene vor entfernten.
// Ausgelastete Peers kommen in beiden Fällen nach hinten. Mit score (Profil)
// entscheidet unter gleich geeigneten, nicht ausgelasteten Agenten die
// Ziehung; einmal je Aufruf gezogen, damit die Reihenfolge stimmig bleibt.
// Bei Erstellern (balance) rückt hinter einen gesichert besser gemessenen
// Agenten, wer die Fähigkeit nur angibt (creatorFit).
func (r *run) rank(skill string, preferLocal, balance bool, exclude func(Agent) bool, score func(Agent) float64) []Agent {
	var out []Agent
	for _, a := range r.o.Dir.Agents() {
		if r.admits(a) && (exclude == nil || !exclude(a)) {
			out = append(out, a)
		}
	}
	out = fitting(out, skill)
	var fit map[string]float64
	if balance {
		fit = r.creatorFit(out, skill)
	}
	fitOf := func(a Agent) float64 {
		if fit != nil {
			return fit[a.key()]
		}
		return skillScore(a, skill)
	}
	loads := make(map[string]agentLoad, len(out))
	scores := make(map[string]float64, len(out))
	for _, a := range out {
		loads[a.key()] = r.o.load.get(a)
		if score != nil {
			scores[a.key()] = score(a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := fitOf(out[i]), fitOf(out[j])
		if preferLocal {
			if out[i].Local {
				si += 0.5
			}
			if out[j].Local {
				sj += 0.5
			}
		}
		if si != sj {
			return si > sj
		}
		// Gleich geeignet: Lastverteilung vor Kontextgröße.
		li, lj := loads[out[i].key()], loads[out[j].key()]
		if bi, bj := out[i].Busy || li.full, out[j].Busy || lj.full; bi != bj {
			return !bi
		}
		if score != nil {
			if ci, cj := scores[out[i].key()], scores[out[j].key()]; ci != cj {
				return ci > cj
			}
		}
		if !balance {
			if out[i].Strength != out[j].Strength {
				return out[i].Strength > out[j].Strength
			}
			if out[i].ContextMax != out[j].ContextMax {
				return out[i].ContextMax > out[j].ContextMax
			}
			return out[i].Local && !out[j].Local
		}
		if li.inflight != lj.inflight {
			return li.inflight < lj.inflight
		}
		if li.lastPick != lj.lastPick {
			return li.lastPick < lj.lastPick
		}
		if out[i].Strength != out[j].Strength {
			return out[i].Strength > out[j].Strength
		}
		return out[i].ContextMax > out[j].ContextMax
	})
	r.preferLoaded(out, func(a Agent) float64 {
		if preferLocal && a.Local {
			return fitOf(a) + 0.5
		}
		return fitOf(a)
	})
	return out
}

// admits: Der Agent kommt für diesen Auftrag überhaupt in Frage.
func (r *run) admits(a Agent) bool {
	return allowed(a, r.req.Privacy) && toolsUsable(a, r.req) && (!r.images || a.Vision) &&
		(len(r.req.Agents) == 0 || slices.Contains(r.req.Agents, a.ID))
}

// noAgentReason erklärt ErrNoAgent, wenn es an der Freigabeklasse liegt
// (dann auch ErrPrivacy) oder gar kein Agent bekannt ist.
// errors.Is(err, ErrNoAgent) bleibt erhalten.
func noAgentReason(agents []Agent, req Request) error {
	if len(req.Agents) > 0 {
		// Ausdrücklich beschränkt: Die Klasse ist nur der Grund, wenn es die
		// gewählten Agenten gibt.
		agents = slices.DeleteFunc(slices.Clone(agents), func(a Agent) bool { return !slices.Contains(req.Agents, a.ID) })
		if len(agents) == 0 {
			return ErrNoAgent
		}
	}
	if len(agents) == 0 {
		return fmt.Errorf("%w: keine modelle in der konfiguration und keine anbieter im netz gefunden", ErrNoAgent)
	}
	usable := slices.DeleteFunc(slices.Clone(agents), func(a Agent) bool { return !allowed(a, req.Privacy) })
	if len(usable) > 0 {
		if hasImages(req.Messages) && !slices.ContainsFunc(usable, func(a Agent) bool { return a.Vision && !audioOnly(a) }) {
			return fmt.Errorf("%w: die anfrage enthält bilder, aber kein erreichbares modell versteht bilder "+
				"(in der modellkonfiguration vision: true)", ErrNoAgent)
		}
		return ErrNoAgent // es gäbe Agenten, sie passen aus anderen Gründen nicht
	}
	if req.Privacy == protocol.PrivacyLocal {
		return privacyError{fmt.Sprintf("%v: freigabeklasse local erlaubt nur modelle dieses knotens, hier ist keins eingerichtet "+
			"(bekannt: %d agenten anderer knoten)", ErrNoAgent, len(agents))}
	}
	// Diese Meldung sieht ein Neuer im offenen Netz ohne eigenes Modell als
	// Erstes, oft in Open WebUI, wo sich kein Header setzen lässt: Sie nennt
	// deshalb auch die Einstellung und folgt der Sprache der Anfrage.
	if English(req.Messages) {
		return privacyError{fmt.Sprintf("no suitable agent: privacy class %s only allows your own and trusted nodes (private "+
			"network, membership network, trusted_peers); known agents of foreign nodes: %d. If the content may be "+
			"public, set tasks.privacy_class: public in the configuration or send the header "+
			"X-SwarmAiNet-Privacy: public", req.Privacy, len(agents))}
	}
	return privacyError{fmt.Sprintf("%v: freigabeklasse %s erlaubt nur eigene und vertraute knoten (privates netz, mitgliedsnetz, "+
		"trusted_peers), bekannte agenten fremder knoten: %d; darf der inhalt öffentlich sein, in der konfiguration "+
		"tasks.privacy_class: public setzen oder die anfrage mit dem header "+
		"X-SwarmAiNet-Privacy: public senden", ErrNoAgent, req.Privacy, len(agents))}
}

// allowed setzt die Freigabeklassen um. Bei reduced kommen auch fremde
// Agenten in Frage; sie bekommen nur pseudonymisierte Teilaufträge
// (pseudo.go), und scheitert die Pseudonymisierung, gar keine.
func allowed(a Agent, p protocol.PrivacyClass) bool {
	switch p {
	case protocol.PrivacyLocal:
		return a.Local
	case protocol.PrivacyTrusted:
		return a.Local || a.Trusted
	case protocol.PrivacyReduced, protocol.PrivacyPublic:
		return true
	}
	return false
}

var imageSizeRe = regexp.MustCompile(`^[1-9][0-9]{1,3}x[1-9][0-9]{1,3}$`)

// audioOnly: Der Agent bietet nur Sonderfähigkeiten an (Transkription,
// Bilderzeugung) und versteht keine Chat-Aufträge.
func audioOnly(a Agent) bool {
	return len(a.Skills) > 0 && !slices.ContainsFunc(a.Skills, func(s string) bool { return !specialSkill(s) })
}

// fitting: Agenten mit nur Sonderfähigkeiten bekommen nur deren Aufträge,
// und Aufträge mit Sonderfähigkeit nur Agenten, die genau sie anbieten.
// Sonst: Passt mindestens ein Agent zur Fähigkeit, fallen Agenten ganz ohne
// passende Fähigkeit weg; passt keiner, bleiben sie als Rückfall.
func fitting(agents []Agent, skill string) []Agent {
	if specialSkill(skill) {
		return slices.DeleteFunc(agents, func(a Agent) bool { return !slices.Contains(a.Skills, skill) })
	}
	agents = slices.DeleteFunc(agents, audioOnly)
	if slices.ContainsFunc(agents, func(a Agent) bool { return skillScore(a, skill) > 0 }) {
		agents = slices.DeleteFunc(agents, func(a Agent) bool { return skillScore(a, skill) == 0 })
	}
	return agents
}

func skillScore(a Agent, skill string) float64 {
	best := 0.0
	domain, _, _ := strings.Cut(skill, ".")
	for _, s := range a.Skills {
		switch {
		case s == skill:
			return 3
		case domain != "" && (s == domain || strings.HasPrefix(s, domain+".")):
			best = max(best, 2)
		case s == "general" && !specialSkill(skill): // Text-Generalisten transkribieren nicht und malen nicht
			best = max(best, 1)
		}
	}
	return best
}

// exec führt eine Teilaufgabe aus und weicht bei Ausfall auf den nächsten
// Kandidaten aus. Ein Peer-Ausfall blockiert den Auftrag nicht. Sind alle
// Kandidaten nur ausgelastet, wartet exec und versucht es erneut, solange
// Deadline und busyMaxWait es zulassen.
func (r *run) exec(ctx context.Context, role protocol.Role, cands []Agent, msgs prompt, schema string, o out) (protocol.Result, Agent, error) {
	if len(cands) == 0 {
		return protocol.Result{}, Agent{}, ErrNoAgent
	}
	start := time.Now()
	wait := busyFirstWait
	var prev error // Grund des vorigen Versuchs
	for {
		res, a, err := r.tryCandidates(ctx, role, cands, msgs, schema, o)
		if prev != nil && err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			// Frist im Warten abgelaufen: der Grund bleibt erkennbar
			return res, a, fmt.Errorf("%w: %w", prev, err)
		}
		busy := errors.Is(err, ErrBusy)
		if err == nil || !busy && !errors.Is(err, ErrUnavailable) {
			return res, a, err
		}
		limit := busyMaxWait
		if !busy {
			if r.part {
				return res, a, err
			}
			limit = unavailMaxWait
		}
		pause := wait + time.Duration(mrand.Int64N(int64(wait/2)+1))
		if d, ok := ctx.Deadline(); time.Since(start)+pause > limit || ok && time.Until(d) < pause {
			return res, a, err
		}
		slog.Info("kein kandidat verfügbar, neuer versuch", "role", role, "ausgelastet", busy, "in", pause.Round(100*time.Millisecond))
		select {
		case <-ctx.Done():
			return protocol.Result{}, Agent{}, fmt.Errorf("%w: %w", err, ctx.Err())
		case <-time.After(pause):
		}
		prev = err
		wait = min(2*wait, busyMaxStep)
	}
}

// errBudget: Das Budget an Teilaufträgen ist erschöpft.
var errBudget = errors.New("budget")

// tryCandidates probiert die Kandidaten einmal der Reihe nach. Der Fehler
// trägt ErrBusy, wenn alle nur ausgelastet waren; solche Absagen zählen
// nicht gegen das Budget und erscheinen nicht als Schritt. Bleibt ein
// Kandidat stumm, bekommt der nächste eine Ersatzanfrage (hedge.go).
func (r *run) tryCandidates(ctx context.Context, role protocol.Role, cands []Agent, msgs prompt, schema string, o out) (protocol.Result, Agent, error) {
	var lastErr error
	allBusy := true
	allRetry := true          // alle nur ausgelastet oder vorübergehend nicht erreichbar
	used := map[string]bool{} // schon als Ersatzanfrage versucht
	for i, a := range cands {
		if used[a.key()] {
			continue
		}
		if ctx.Err() != nil {
			return protocol.Result{}, Agent{}, ctx.Err()
		}
		rc := newRace()
		tr, err := r.prepare(ctx, rc, role, a, msgs, schema, o, false)
		if errors.Is(err, errBudget) {
			return protocol.Result{}, Agent{}, err
		}
		if err != nil {
			lastErr, allBusy, allRetry = err, false, false
			continue
		}
		var spare func() *try
		if r.hedgeable() {
			spare = func() *try {
				for _, b := range r.spareOrder(cands[i+1:]) {
					if used[b.key()] || ctx.Err() != nil {
						continue
					}
					used[b.key()] = true
					tb, err := r.prepare(ctx, rc, role, b, msgs, schema, o, true)
					if err == nil {
						return tb
					}
				}
				return nil
			}
		}
		var won *try
		var wonRes protocol.Result
		for _, f := range r.race(ctx, rc, tr, spare) {
			if f.cancelled {
				// Kein give: Der Platz im Budget deckt nun den Gewinner (die
				// Ersatzanfrage belegt keinen eigenen).
				allBusy = false
				if f.hedge {
					delete(used, f.a.key()) // nicht wirklich versucht
				}
				r.addStep(Step{Role: role, AgentID: f.a.ID, PeerID: f.a.PeerID, Family: f.a.Family, DurationMs: time.Since(f.start).Milliseconds(),
					SubtaskID: f.t.SubtaskID, Thinking: f.t.Limits.Thinking, Status: StepCancelled, Error: "abgebrochen: anderer versuch schneller"})
				continue
			}
			res, err := r.settle(f, o)
			if errors.Is(err, ErrBusy) {
				f.give() // keine Arbeit angefallen
				slog.Info("anbieter ausgelastet", "role", role, "agent", f.a.ID, "peer", short(f.a.PeerID))
				lastErr = err
				continue
			}
			allBusy = false
			step := Step{Role: role, AgentID: f.a.ID, PeerID: f.a.PeerID, Family: f.a.Family, DurationMs: time.Since(f.start).Milliseconds(), SubtaskID: f.t.SubtaskID,
				Thinking: f.t.Limits.Thinking}
			if err != nil {
				if errors.Is(err, ErrUnavailable) {
					f.give() // kein Ergebnis; der neue Versuch soll das Budget nicht aufzehren
				} else {
					allRetry = false
				}
				step.Status, step.Error = protocol.StatusFailed, err.Error()
				r.addStep(step)
				slog.Info("teilauftrag fehlgeschlagen, nächster kandidat", "role", role, "agent", f.a.ID, "peer", short(f.a.PeerID), "err", err)
				lastErr = err
				continue
			}
			step.Status = res.Result.Status
			step.PromptTokens, step.CompletionTokens = res.Usage.PromptTokens, res.Usage.CompletionTokens
			if r.req.Trace {
				step.Output = res.Result.Content
			}
			if r.checkStep(role) {
				step.Check = r.runCheck(ctx, res.Result.Content)
			}
			r.addStep(step)
			won, wonRes = f, res
		}
		if won != nil {
			return wonRes, won.a, nil
		}
	}
	if allBusy {
		return protocol.Result{}, Agent{}, fmt.Errorf("alle kandidaten für %s ausgelastet: %w", role, lastErr)
	}
	if allRetry {
		if !errors.Is(lastErr, ErrUnavailable) {
			lastErr = fmt.Errorf("%w: %w", lastErr, ErrUnavailable)
		}
		return protocol.Result{}, Agent{}, fmt.Errorf("alle kandidaten für %s nicht erreichbar: %w", role, lastErr)
	}
	return protocol.Result{}, Agent{}, fmt.Errorf("alle kandidaten für %s fehlgeschlagen: %w", role, lastErr)
}

// prepare legt den Teilauftrag für einen Agenten an: Budget, bei reduced
// Kürzung und Pseudonymisierung, Überschrift und Streaming. Ein Fehler mit
// errBudget beendet den Schritt, andere überspringen nur diesen Agenten.
func (r *run) prepare(ctx context.Context, rc *race, role protocol.Role, a Agent, msgs prompt, schema string, o out, hedge bool) (*try, error) {
	// Die Ersatzanfrage belegt keinen Platz im Budget: Je Schritt gibt es
	// höchstens eine, und einer der beiden Versuche wird abgebrochen.
	if lim := r.req.Limits.MaxSubtasks; !hedge && !r.budget.take(lim) {
		return nil, fmt.Errorf("%w: maximal %d teilaufträge", errBudget, lim)
	}
	give := func() {
		if !hedge {
			r.budget.give()
		}
	}
	tools, choice := toolsFor(a, r.req)
	t := Task{TaskID: r.taskID, SubtaskID: newID(), Role: role, Skill: r.req.Skill, Limits: r.req.Limits, JSONSchema: schema,
		Tools: tools, ToolChoice: choice, Audio: r.req.Audio, ImageGen: r.req.ImageGen, Embed: r.req.Embed, Rerank: r.req.Rerank, OCR: r.req.OCR, Speech: r.req.Speech, Job: r.req.Job}
	// reduced: für fremde Agenten erst Minimierung und Pseudonymisierung
	// (vor der Überschrift des Schritts, denn beides sind eigene Schritte).
	// Sie bekommen den Teilauftrag aus dem gekürzten Gespräch.
	conv := r.req.Messages
	var pz *pseudo.Mapping
	if r.needsPseudo(a) {
		m, min, err := r.pseudonymizer(ctx)
		if err != nil {
			give() // keine Arbeit angefallen
			return nil, err
		}
		pz, conv = m, min
	}
	t.Messages = msgs(conv)
	if r.thinkingOff(role) {
		t.Limits.Thinking = protocol.ThinkingOff
	}
	if m := o.maxTokens; m > 0 && (t.Limits.MaxTokens == 0 || t.Limits.MaxTokens > m) {
		t.Limits.MaxTokens = m
	}
	var view *pseudo.View
	if pz != nil {
		var err error
		if view, err = pseudoTask(pz, &t); err != nil {
			// nicht sicher zu ersetzen: nicht an diesen Fremden
			give()
			r.limit("teilauftrag nicht pseudonymisierbar, nicht an fremde knoten: " + err.Error())
			return nil, fmt.Errorf("%w: %v", ErrNotPseudonymized, err)
		}
	}
	tr := &try{a: a, view: view, hedge: hedge, rc: rc, give: give}
	if r.streaming() {
		if o.label != "" {
			head := r.tr(o.label) + " · " + agentName(a)
			if t.Limits.Thinking == protocol.ThinkingOff {
				head += " · " + r.tr("ohne Nachdenken")
			}
			if hedge {
				head += " · " + r.tr("Ersatzanfrage")
			}
			r.note("**" + head + "**\n\n")
		}
		switch o.to {
		case toReasoning:
			t.OnDelta = func(c, _ string) { r.emit(EventReasoning, c) }
		case toContent:
			thinking := false // Nachdenken des Modells als eigener Absatz
			t.OnDelta = func(c, rs string) {
				if rs != "" && !thinking {
					thinking = true
					r.note(rs)
					rs = ""
				}
				r.emit(EventReasoning, rs)
				if c != "" {
					tr.streamed.Store(true)
					r.emit(EventContent, c)
				}
			}
		}
	}
	if view != nil {
		pseudoStream(view, &t)
	}
	// Erstes Token: Lebenszeichen für die Ersatzanfrage; Text eines
	// Versuchs, der nicht gewonnen hat, geht nicht an die Anwendung.
	if deliver := t.OnDelta; deliver != nil || r.hedgeable() {
		t.OnDelta = func(c, rs string) {
			if c == "" && rs == "" || !tr.claim() {
				return
			}
			if deliver != nil {
				deliver(c, rs)
			}
		}
	}
	tr.t = t
	return tr, nil
}

// settle prüft das Ergebnis eines beendeten Versuchs; nil: verwendbar.
func (r *run) settle(f *try, o out) (protocol.Result, error) {
	res, err := f.res, f.err
	if err == nil && f.view != nil {
		revertResult(f.view, &res)
	}
	if err == nil && res.Result.Status == protocol.StatusFailed {
		err = fmt.Errorf("agent meldet fehler: %s", res.Result.Summary)
	}
	// Eine leere Seite hat keinen Text; bei OCR ist das kein Fehlschlag.
	if err == nil && r.req.OCR == nil && r.req.Speech == nil && strings.TrimSpace(res.Result.Content) == "" && len(res.Result.ToolCalls) == 0 && len(res.Result.Images) == 0 && len(res.Result.Vectors) == 0 && len(res.Result.Scores) == 0 {
		err = errors.New("leere antwort")
	}
	if err == nil && r.req.Speech != nil {
		err = checkSpeech(r.req.Speech, res.Result.Audio)
	}
	if err == nil {
		err = checkToolCalls(f.a, r.req, res.Result.ToolCalls)
	}
	if err == nil && r.req.ImageGen != nil && len(res.Result.Images) == 0 {
		err = errors.New("kein bild erzeugt")
	}
	if err == nil && !f.a.Local && r.req.Audio == nil && looksLikeInjection(res.Result.Content) {
		err = errors.New("ergebnis enthält anweisungsmuster, verworfen")
	}
	if err != nil && f.streamed.Load() {
		r.emit(EventRestart, "")
	}
	if err != nil && o.label != "" {
		r.note(r.tr("*nicht verwendet: %s*", shortErr(err)))
	}
	return res, err
}

func (r *run) addStep(s Step) {
	r.mu.Lock()
	r.ans.Steps = append(r.ans.Steps, s)
	r.mu.Unlock()
}

// markVerdict trägt das Urteil am letzten Prüfschritt dieses Agenten ein.
func (r *run) markVerdict(a Agent, verdict string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.ans.Steps) - 1; i >= 0; i-- {
		s := &r.ans.Steps[i]
		if s.Role == protocol.RoleVerifier && s.AgentID == a.ID && s.PeerID == a.PeerID && s.Status != protocol.StatusFailed && s.Status != StepCancelled {
			s.Verdict = verdict
			return
		}
	}
}

func (r *run) limit(s string) {
	r.mu.Lock()
	r.ans.Limitations = append(r.ans.Limitations, s)
	r.mu.Unlock()
}

// shortErr: Fehler in einer Zeile für die Denkphase.
func shortErr(err error) string {
	if errors.Is(err, ErrBusy) {
		return "ausgelastet"
	}
	s, _, _ := strings.Cut(err.Error(), "\n")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

func short(id string) string {
	if len(id) > 12 {
		return id[len(id)-8:]
	}
	return id
}

func (r *run) single(ctx context.Context) error {
	res, _, err := r.exec(ctx, protocol.RoleSpecialist, r.candidates(r.req.Skill, false, nil), asIs, "", out{to: toContent})
	if err != nil {
		return err
	}
	r.ans.Content, r.ans.ToolCalls, r.ans.Images = res.Result.Content, res.Result.ToolCalls, res.Result.Images
	return nil
}

func (r *run) draftVerify(ctx context.Context) error {
	draft, drafter, err := r.exec(ctx, protocol.RoleSpecialist, r.candidates(r.req.Skill, false, nil), asIs, "", out{label: "Entwurf", to: toReasoning})
	if err != nil {
		return err
	}
	r.ans.Content = draft.Result.Content
	r.verifyAndRevise(ctx, drafter)
	return nil
}

// verifyAndRevise lässt r.ans.Content von einem Prüfer aus einer anderen
// Familie als author prüfen und bei Mängeln einmal überarbeiten. Fehlschläge
// führen nicht zum Abbruch, sondern zu Einschränkungen in der Antwort.
func (r *run) verifyAndRevise(ctx context.Context, author Agent) {
	v, ok := r.verify(ctx, author)
	if !ok || v.Verdict == "ok" {
		return
	}
	draft := r.ans.Content
	synth, _, err := r.exec(ctx, protocol.RoleSynthesizer, r.coordinators(), func(c []protocol.ChatMessage) []protocol.ChatMessage {
		return withImages(synthPrompt(c, []string{draft}, v.Issues), c)
	}, "", out{label: "Überarbeitung", to: toContent})
	if err != nil {
		r.limit("synthese fehlgeschlagen: antwort mit bekannten mängeln")
		return
	}
	r.ans.Content = synth.Result.Content
}

// verify lässt r.ans.Content von einem Prüfer aus einer anderen Familie als
// author prüfen. ok=false: ungeprüft (als Einschränkung vermerkt).
func (r *run) verify(ctx context.Context, author Agent) (verdict, bool) {
	verifiers := r.verifierCandidates(func(a Agent) bool { return a.Family == author.Family })
	if len(verifiers) == 0 {
		verifiers = r.verifierCandidates(func(a Agent) bool { return a.ID == author.ID && a.PeerID == author.PeerID })
		if len(verifiers) > 0 {
			r.limit("kein prüfer aus anderer modellfamilie verfügbar")
		}
	}
	if len(verifiers) == 0 {
		r.limit("ungeprüft: kein prüfer verfügbar")
		return verdict{}, false
	}
	// Ein unbrauchbares Urteil (kein JSON, Schema statt Antwort …) ist kein
	// Mangelbefund: dann prüft der nächste Kandidat, höchstens maxVerifyTries.
	schema := verdictSchema
	if isMath(r.req.Skill) {
		schema = mathVerdictSchema
	}
	var v verdict
	var judge Agent
	valid, tried := false, 0
	draft := r.ans.Content
	for len(verifiers) > 0 && tried < maxVerifyTries && !valid {
		review, used, err := r.exec(ctx, protocol.RoleVerifier, verifiers, func(c []protocol.ChatMessage) []protocol.ChatMessage {
			return withImages(verifyPrompt(c, draft, r.req.Skill), c)
		}, schema, out{label: "Prüfung"})
		if err != nil {
			break // alle verbleibenden Kandidaten fehlgeschlagen
		}
		tried++
		var perr error
		if v, perr = parseVerdict(review.Result.Content); perr == nil {
			valid, judge = true, used
			break
		}
		slog.Info("prüferurteil nicht auswertbar, nächster prüfer", "agent", used.ID, "peer", short(used.PeerID), "err", perr)
		verifiers = slices.DeleteFunc(verifiers, func(a Agent) bool { return a.key() == used.key() })
	}
	if !valid {
		r.note(r.tr("Urteil: keines, Antwort ungeprüft"))
		if tried > 0 {
			r.limit("ungeprüft: prüferurteil nicht auswertbar")
		} else {
			r.limit("ungeprüft: prüfung fehlgeschlagen")
		}
		return verdict{}, false
	}
	// Mathe: Mängel, die am Ergebnis nichts ändern, lösen keine Überarbeitung aus.
	if v.Verdict == "issues" && isMath(r.req.Skill) && sameResult(v.Result, r.ans.Content) {
		slog.Info("prüfer bestätigt das ergebnis, mängelbefund verworfen", "result", v.Result, "issues", len(v.Issues))
		v.Verdict, v.Issues = "ok", nil
	}
	r.ans.Verdict, r.ans.Issues = v.Verdict, v.Issues
	r.markVerdict(judge, v.Verdict)
	switch {
	case v.Verdict == "ok":
		r.note(r.tr("Urteil: in Ordnung"))
	case len(v.Issues) == 0:
		r.note(r.tr("Urteil: Mängel"))
	default:
		r.note(r.tr("Urteil: Mängel") + "\n- " + strings.Join(v.Issues, "\n- "))
	}
	return v, true
}

func (r *run) parallel(ctx context.Context) error {
	_, err := r.combine(ctx, toContent)
	return err
}

// parallelVerify: unabhängige Lösungen, Synthese, dann Prüfung durch eine
// andere Familie als die der Synthese und bei Mängeln eine Überarbeitung.
func (r *run) parallelVerify(ctx context.Context) error {
	author, err := r.combine(ctx, toReasoning)
	if err != nil {
		return err
	}
	r.verifyAndRevise(ctx, author)
	return nil
}

// combine holt unabhängige Lösungen (je Familie eine) und führt sie zusammen.
// Ergebnis steht in r.ans.Content; zurück kommt der Agent, der es verfasst hat.
// synthTo: wohin die Synthese gestreamt wird (Antwort nur ohne spätere Prüfung).
func (r *run) combine(ctx context.Context, synthTo target) (Agent, error) {
	n := r.o.Parallel
	if n <= 1 {
		n = 3
	}
	// je Familie nur ein Agent: Vielfalt vor Menge. Die Lösungen laufen
	// gleichzeitig, also zählen schon geplante Teilaufträge gegen die Slots
	// eines Peers. Familien, die es nur auf einem Peer gibt, bekommen dort
	// einen Slot reserviert; Familien mit Alternativen weichen aus.
	cands := r.candidates(r.req.Skill, false, nil)
	famPeers := map[string]map[string]bool{}
	for _, a := range cands {
		if famPeers[a.Family] == nil {
			famPeers[a.Family] = map[string]bool{}
		}
		famPeers[a.Family][a.PeerID] = true
	}
	onlyOn := func(fam, peer string) bool { return len(famPeers[fam]) == 1 && famPeers[fam][peer] }
	seen := map[string]bool{}
	planned := map[string]int{}
	fits := func(a Agent) bool {
		if a.Local || a.Slots <= 0 {
			return true
		}
		reserved := 0
		for fam := range famPeers {
			if fam != a.Family && !seen[fam] && onlyOn(fam, a.PeerID) {
				reserved++
			}
		}
		return r.o.load.peerInflight(a.PeerID)+planned[a.PeerID]+reserved < a.Slots
	}
	var picks, spare []Agent
	for _, a := range cands {
		if seen[a.Family] {
			continue
		}
		if !fits(a) {
			spare = append(spare, a)
			continue
		}
		seen[a.Family] = true
		planned[a.PeerID]++
		picks = append(picks, a)
	}
	// Familien, die nur auf vollen Peers vorkommen: lieber versuchen als weglassen.
	for _, a := range spare {
		if !seen[a.Family] {
			seen[a.Family] = true
			picks = append(picks, a)
		}
	}
	if len(picks) > n {
		picks = picks[:n]
	}
	if len(picks) == 0 {
		return Agent{}, ErrNoAgent
	}
	answers := make([]string, len(picks))
	var wg sync.WaitGroup
	for i, a := range picks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, _, err := r.exec(ctx, protocol.RoleSpecialist, []Agent{a}, asIs, "", out{label: "Lösung"})
			if err == nil {
				answers[i] = res.Result.Content
			}
		}()
	}
	wg.Wait()
	var got []string
	var first Agent
	for i, a := range answers {
		if a != "" {
			if len(got) == 0 {
				first = picks[i]
			}
			got = append(got, a)
		}
	}
	switch len(got) {
	case 0:
		return Agent{}, errors.New("keine unabhängige lösung erhalten")
	case 1:
		r.ans.Content = got[0]
		r.limit("nur eine unabhängige lösung")
		return first, nil
	}
	synth, synthesizer, err := r.exec(ctx, protocol.RoleSynthesizer, r.coordinators(), func(c []protocol.ChatMessage) []protocol.ChatMessage {
		return withImages(synthPrompt(c, got, nil), c)
	}, "", out{label: "Synthese", to: synthTo})
	if err != nil {
		r.ans.Content = got[0]
		r.limit("synthese fehlgeschlagen: erste lösung ungeprüft")
		return first, nil
	}
	r.ans.Content = synth.Result.Content
	return synthesizer, nil
}

// prompt baut die Nachrichten eines Teilauftrags aus dem Gespräch. Fremde
// Agenten bekommen bei reduced das minimierte Gespräch (pseudo.go), alle
// anderen das Original.
type prompt func(conv []protocol.ChatMessage) []protocol.ChatMessage

// asIs: der Teilauftrag ist das Gespräch selbst.
func asIs(conv []protocol.ChatMessage) []protocol.ChatMessage { return conv }

// fixed: Nachrichten, die nicht vom Gespräch abhängen.
func fixed(msgs []protocol.ChatMessage) prompt {
	return func([]protocol.ChatMessage) []protocol.ChatMessage { return msgs }
}
