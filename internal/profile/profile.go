// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Gewichte der Signale (spec/cooperation.md § 2.2).
const (
	WeightObjective = 1.0
	WeightVerifier  = 0.5
	WeightUser      = 0.25
	// Gegner jeder Partie ist eine feste Referenz.
	referenceR  = 1500.0
	referenceRD = 50.0
	// Ein Prüferurteil zählt erst, wenn der Prüfer so viele objektiv
	// überprüfte Urteile hat und davon mindestens so viele zutrafen.
	verifierMinChecks   = 5
	verifierMinAccuracy = 0.6
	// So viele Aufträge merkt sich das Profil für spätere Rückmeldungen.
	taskMemory = 1024
)

// Rollen wie im Protokoll (protocol.Role), hier als Text.
const (
	RoleSpecialist  = "specialist"
	RoleVerifier    = "verifier"
	RoleSynthesizer = "synthesizer"
)

// Step beschreibt einen Schritt eines Auftrags, so wie ihn das Profil braucht.
type Step struct {
	Role     string
	Agent    string // Schlüssel des Agenten, siehe AgentKey
	Family   string
	OK       bool   // erfolgreich, mit Ergebnis
	Verdict  string // nur Prüfer: "ok" oder "issues", leer ohne gültiges Urteil
	Strength int    // Selbstauskunft für den Startwert
	// Node und Skill: Teilaufgabe des Musters decompose und ihre Fähigkeit;
	// leer: der Auftrag selbst. Ein Prüfer bewertet nur Schritte derselben
	// Teilaufgabe, und gewertet wird in deren Fähigkeit.
	Node  string
	Skill string
	// Subtask: Teilauftrag des Schritts; damit finden die Boni des Kredits
	// die Quittung (spec/credit.md § 6.1). Leer bei eigenen Agenten ohne Netz.
	Subtask string
}

// SignalKind: Art eines Signals für die Boni des Kredits.
type SignalKind string

const (
	SignalPassed    SignalKind = "passed"     // Ergebnis bestand eine objektive Prüfung
	SignalFailed    SignalKind = "failed"     // Ergebnis fiel bei einer objektiven Prüfung durch
	SignalConfirmed SignalKind = "confirmed"  // Prüferurteil objektiv bestätigt (Treffer oder zutreffendes ok)
	SignalTrustedOK SignalKind = "trusted_ok" // bewährter Prüfer urteilte ok
)

// Signal meldet dem Kredit (spec/credit.md § 6.1), was das Profil über einen
// Schritt erfahren hat.
type Signal struct {
	Kind    SignalKind
	Subtask string
	Agent   string
}

// skillOf: Fähigkeit, in der ein Schritt gewertet wird.
func skillOf(s Step, taskSkill string) string {
	if s.Skill != "" {
		return s.Skill
	}
	return taskSkill
}

// localPrefix: Anfang der Schlüssel eigener Agenten.
const localPrefix = "local/"

// AgentKey: Peer-ID und Agent-ID; eigene Agenten heißen "local/<agent>".
func AgentKey(peerID, agentID string) string {
	if peerID == "" {
		return localPrefix + agentID
	}
	return peerID + "/" + agentID
}

// VerifierStats: Wie oft lag ein Prüfer richtig, gemessen an objektiven
// Signalen zum geprüften Ergebnis.
type VerifierStats struct {
	Hit        int `json:"hit"`         // issues, Ergebnis war falsch
	FalseAlarm int `json:"false_alarm"` // issues, Ergebnis war richtig
	CorrectOK  int `json:"correct_ok"`  // ok, Ergebnis war richtig
	Miss       int `json:"miss"`        // ok, Ergebnis war falsch
}

func (v VerifierStats) Checks() int { return v.Hit + v.FalseAlarm + v.CorrectOK + v.Miss }

func (v VerifierStats) Accuracy() float64 {
	if v.Checks() == 0 {
		return 0
	}
	return float64(v.Hit+v.CorrectOK) / float64(v.Checks())
}

// Balanced: ausgewogene Trefferquote, der Mittelwert aus „Fehler erkannt“
// bei falschen und „bestätigt“ bei richtigen Ergebnissen, je mit einem
// halben Urteil Vorwissen. Ein Prüfer, der immer dasselbe sagt, kommt so nie
// über 50 %, wie schief die Mischung auch ist; die einfache Trefferquote
// belohnte einen, der immer „issues“ meldet, sobald viele Ergebnisse falsch
// waren.
func (v VerifierStats) Balanced() float64 {
	catch := (float64(v.Hit) + 0.5) / float64(v.Hit+v.Miss+1)
	accept := (float64(v.CorrectOK) + 0.5) / float64(v.CorrectOK+v.FalseAlarm+1)
	return (catch + accept) / 2
}

// Trusted: Das Urteil dieses Prüfers zählt als Signal.
func (v VerifierStats) Trusted() bool {
	return v.Checks() >= verifierMinChecks && v.Balanced() >= verifierMinAccuracy
}

type agentProfile struct {
	Family   string                    `json:"family,omitempty"`
	Skills   map[string]*Rating        `json:"skills"`
	Verifier map[string]*VerifierStats `json:"verifier,omitempty"`
	// At: letzte Beurteilung; fehlt in älteren Dateien (Open leitet sie ab).
	At time.Time `json:"at,omitzero"`
}

// maxAgents: Obergrenze der Agenten im Profil. Im offenen Netz wechseln die
// Teilnehmer; darüber fällt weg, wer am längsten nicht beurteilt wurde.
const maxAgents = 2000

type task struct {
	id      string
	skill   string
	pattern string
	steps   []Step
	given   map[int]bool // Schritte mit objektivem oder Nutzer-Feedback (-1: Endergebnis)
	// escalated: Die Kaskade hat eskaliert; das Endergebnis stammt nicht
	// von der günstigen Stufe.
	escalated bool
	// speed: Tempostufe des Latenz-Reglers, auf der der Auftrag lief.
	speed int
	// digest: Prüfsumme der Endantwort, um Bewertungen aus Anwendungen ohne
	// Auftrags-ID zuzuordnen (Open WebUI, spec/cooperation.md § 2.6).
	digest string
}

// Profile ist sicher für gleichzeitige Nutzung.
type Profile struct {
	path string
	now  func() time.Time

	mu      sync.Mutex
	agents  map[string]*agentProfile
	recipes map[string]map[string]*RecipeStats // Kategorie → Muster
	ctl     map[string]*Controls               // Regler je Kategorie (control.go)
	sel     Selection                          // Sollwerte für die Regler
	tasks   []*task                            // Ringpuffer, älteste zuerst

	// FirstTokens: Zeit bis zum ersten Token je Agent, mit eigener Sperre.
	// Gespeichert wird mit dem nächsten Auftrag.
	FirstTokens FirstTokens

	// OnSignal, falls gesetzt, bekommt objektive Ergebnisse und Urteile
	// bewährter Prüfer (Boni des Kredits). Läuft unter der Sperre des Profils
	// und darf das Profil nicht benutzen.
	OnSignal func(Signal)
}

func (p *Profile) signal(kind SignalKind, s Step) {
	if p.OnSignal != nil && s.Subtask != "" {
		p.OnSignal(Signal{Kind: kind, Subtask: s.Subtask, Agent: s.Agent})
	}
}

type fileFormat struct {
	Version  int                                `json:"version"`
	Agents   map[string]*agentProfile           `json:"agents"`
	Recipes  map[string]map[string]*RecipeStats `json:"recipes,omitempty"`
	Controls map[string]*Controls               `json:"controls,omitempty"`
	// FirstToken: spec/cooperation.md § 4.4; fehlt in älteren Dateien
	FirstToken map[string]*firstToken `json:"first_token,omitempty"`
}

// Open lädt das Profil aus path oder beginnt leer. Eine unlesbare Datei wird
// nach path+".bad" verschoben, damit sie nicht still überschrieben wird.
func Open(path string) *Profile {
	p := &Profile{path: path, now: time.Now, agents: map[string]*agentProfile{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p
	}
	var f fileFormat
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err != nil || f.Version != 1 {
		slog.Warn("kompetenzprofil unlesbar, beginne neu", "datei", path, "err", err)
		_ = os.Rename(path, path+".bad")
		return p
	}
	for k, a := range f.Agents {
		if a == nil {
			continue
		}
		if a.Skills == nil {
			a.Skills = map[string]*Rating{}
		}
		if a.At.IsZero() {
			for _, r := range a.Skills {
				if r != nil && r.Updated.After(a.At) {
					a.At = r.Updated
				}
			}
		}
		p.agents[k] = a
	}
	p.evict(maxAgents)
	p.recipes, p.ctl = f.Recipes, f.Controls
	p.FirstTokens.load(f.FirstToken, p.now())
	return p
}

// evict löscht die am längsten nicht beurteilten Agenten, bis höchstens keep
// übrig sind. Eigene bleiben: Ihre Zahl begrenzt die Konfiguration.
func (p *Profile) evict(keep int) {
	n := len(p.agents) - keep
	if n <= 0 {
		return
	}
	var keys []string
	for k := range p.agents {
		if !strings.HasPrefix(k, localPrefix) {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b string) int { return p.agents[a].At.Compare(p.agents[b].At) })
	for _, k := range keys[:min(n, len(keys))] {
		delete(p.agents, k)
	}
}

// agent liefert den Eintrag eines Agenten, der gerade beurteilt wird, und
// legt ihn bei Bedarf an.
func (p *Profile) agent(key, family string) *agentProfile {
	a := p.agents[key]
	if a == nil {
		p.evict(maxAgents - 1)
		a = &agentProfile{Skills: map[string]*Rating{}}
		p.agents[key] = a
	}
	if family != "" {
		a.Family = family
	}
	a.At = p.now().UTC().Truncate(time.Second)
	return a
}

func (p *Profile) play(s Step, skill string, score, weight float64) {
	a := p.agent(s.Agent, s.Family)
	r := a.Skills[skill]
	if r == nil {
		nr := NewRating(s.Strength, p.now())
		r = &nr
		a.Skills[skill] = r
	}
	*r = r.Update([]Match{{OppR: referenceR, OppRD: referenceRD, Score: score, Weight: weight}}, p.now())
}

func (p *Profile) verifierStats(key, skill string) *VerifierStats {
	a := p.agent(key, "")
	if a.Verifier == nil {
		a.Verifier = map[string]*VerifierStats{}
	}
	v := a.Verifier[skill]
	if v == nil {
		v = &VerifierStats{}
		a.Verifier[skill] = v
	}
	return v
}

// Reviewed: Index des Schritts, den der Prüfer in Schritt i beurteilt hat
// (für die Boni des Kredits); -1 ohne einen solchen.
func Reviewed(steps []Step, i int) int { return reviewed(steps, i) }

// VerifierTrusted: Gilt das Urteil dieses Prüfers in dieser Fähigkeit als
// Signal (bewährt)?
func (p *Profile) VerifierTrusted(agent, skill string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.verifierTrusted(agent, skill)
}

func (p *Profile) verifierTrusted(agent, skill string) bool {
	a := p.agents[agent]
	return a != nil && a.Verifier[skill] != nil && a.Verifier[skill].Trusted()
}

// reviewed: Index des Schritts, den der Prüfer in Schritt i beurteilt hat,
// also des letzten erfolgreichen Erstellers davor; -1 ohne einen solchen.
func reviewed(steps []Step, i int) int {
	for j := i - 1; j >= 0; j-- {
		if steps[j].Node != steps[i].Node {
			return -1
		}
		if steps[j].OK && (steps[j].Role == RoleSpecialist || steps[j].Role == RoleSynthesizer) {
			return j
		}
	}
	return -1
}

// final: Index des Schritts, dessen Ergebnis die Antwort ist.
func final(steps []Step) int {
	for j := len(steps) - 1; j >= 0; j-- {
		if steps[j].OK && (steps[j].Role == RoleSpecialist || steps[j].Role == RoleSynthesizer) {
			return j
		}
	}
	return -1
}

// TaskInfo beschreibt einen abgeschlossenen Auftrag.
type TaskInfo struct {
	ID      string
	Skill   string
	Pattern string // Muster, nach dem er lief
	Tokens  int    // Verbrauch aller Schritte
	Steps   []Step
	// Escalated: Die Kaskade hat eskaliert (Regler für θ, control.go).
	Escalated bool
	// Seconds: Zeit von der Anfrage bis zur Endantwort; Latency: der Auftrag
	// zählt für den Latenz-Regler (nicht mit Werkzeugen, decompose,
	// asynchron, Kanarien). Speed: seine Tempostufe (latency.go).
	Seconds float64
	Latency bool
	Speed   int
	// Digest: Prüfsumme der Endantwort (leer: keine Zuordnung über den Text).
	Digest string
}

// Record merkt sich einen abgeschlossenen Auftrag, wertet die Urteile
// bewährter Prüfer als Signal für die geprüften Ersteller (Gewicht ½) und
// führt den Verbrauch des Musters nach.
func (p *Profile) Record(ti TaskInfo) {
	taskID, skill, steps := ti.ID, ti.Skill, ti.Steps
	if taskID == "" || skill == "" || len(steps) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if ti.Pattern != "" {
		st := p.recipe(Category(skill), ti.Pattern)
		st.Tasks++
		st.Tokens += (float64(ti.Tokens) - st.Tokens) / float64(st.Tasks)
	}
	if ti.Latency && ti.Seconds > 0 {
		p.recordSeconds(Category(skill), ti.Pattern, ti.Seconds, ti.Speed)
	}
	for i, s := range steps {
		if s.Role != RoleVerifier || s.Verdict == "" {
			continue
		}
		j := reviewed(steps, i)
		if j < 0 || steps[j].Agent == s.Agent || steps[j].Family == s.Family {
			continue // nie sich selbst, nie dieselbe Familie
		}
		sk := skillOf(s, skill)
		if !p.verifierTrusted(s.Agent, sk) {
			continue
		}
		score := 0.0
		if s.Verdict == "ok" {
			score = 1
			p.signal(SignalTrustedOK, steps[j])
		}
		p.play(steps[j], sk, score, WeightVerifier)
	}
	p.tasks = append(p.tasks, &task{id: taskID, skill: skill, pattern: ti.Pattern, steps: slices.Clone(steps), given: map[int]bool{}, escalated: ti.Escalated, speed: ti.Speed, digest: ti.Digest})
	if len(p.tasks) > taskMemory {
		p.tasks = p.tasks[len(p.tasks)-taskMemory:]
	}
	p.saveLocked()
}

// TaskByDigest: jüngster gemerkter Auftrag, dessen Endantwort diese
// Prüfsumme hat; leer, wenn keiner.
func (p *Profile) TaskByDigest(digest string) string {
	if digest == "" {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.tasks) - 1; i >= 0; i-- {
		if p.tasks[i].digest == digest {
			return p.tasks[i].id
		}
	}
	return ""
}

// Feedback ist eine Rückmeldung zu einem Auftrag.
type Feedback struct {
	TaskID string `json:"task_id"`
	Good   bool   `json:"good"`
	// Objective: geprüftes Ergebnis (Tests, exakte Lösung), volles Gewicht;
	// sonst Nutzerfeedback mit Gewicht ¼.
	Objective bool `json:"objective,omitempty"`
	// Step: Index in steps[] der Antwort; ohne Angabe das Endergebnis.
	Step *int `json:"step,omitempty"`
}

var (
	ErrUnknownTask = errors.New("auftrag unbekannt oder zu alt")
	ErrBadStep     = errors.New("schritt ist kein erfolgreicher ersteller")
	ErrDuplicate   = errors.New("rückmeldung zu diesem schritt liegt schon vor")
)

// Feedback wertet eine Rückmeldung als Partie für den Ersteller und, wenn sie
// objektiv ist, als Treffer oder Fehlalarm der Prüfer dieses Ergebnisses.
func (p *Profile) Feedback(fb Feedback) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.tasks, func(t *task) bool { return t.id == fb.TaskID })
	if i < 0 {
		return ErrUnknownTask
	}
	t := p.tasks[i]
	idx, mark := -1, -1
	if fb.Step == nil {
		idx = final(t.steps)
	} else {
		idx, mark = *fb.Step, *fb.Step
	}
	if idx < 0 || idx >= len(t.steps) || !t.steps[idx].OK ||
		(t.steps[idx].Role != RoleSpecialist && t.steps[idx].Role != RoleSynthesizer) {
		return ErrBadStep
	}
	if t.given[mark] {
		return ErrDuplicate
	}
	t.given[mark] = true
	score, weight := 0.0, WeightUser
	if fb.Good {
		score = 1
	}
	if fb.Objective {
		weight = WeightObjective
	}
	p.play(t.steps[idx], skillOf(t.steps[idx], t.skill), score, weight)
	// Bandit und Regler lernen aus dem Endergebnis, nicht aus Zwischenschritten.
	if idx == final(t.steps) && t.pattern != "" {
		st := p.recipe(Category(t.skill), t.pattern)
		st.Alpha += weight * score
		st.Beta += weight * (1 - score)
		p.controlFeedback(t, score, weight)
	}
	if fb.Objective {
		if fb.Good {
			p.signal(SignalPassed, t.steps[idx])
		} else {
			p.signal(SignalFailed, t.steps[idx])
		}
		for k, s := range t.steps {
			if s.Role != RoleVerifier || s.Verdict == "" || reviewed(t.steps, k) != idx {
				continue
			}
			v := p.verifierStats(s.Agent, skillOf(s, t.skill))
			switch {
			case s.Verdict == "issues" && !fb.Good:
				v.Hit++
				p.signal(SignalConfirmed, s)
			case s.Verdict == "issues":
				v.FalseAlarm++
			case fb.Good:
				v.CorrectOK++
				p.signal(SignalConfirmed, s)
			default:
				v.Miss++
			}
		}
	}
	p.saveLocked()
	return nil
}

// AgentView ist eine Zeile der Anzeige.
type AgentView struct {
	Agent  string                   `json:"agent"`
	Family string                   `json:"family,omitempty"`
	Skills map[string]Rating        `json:"skills"`
	Verify map[string]VerifierStats `json:"verifier,omitempty"`
}

// Recipes liefert die Beobachtungen des Bandits je Kategorie und Muster.
func (p *Profile) Recipes() map[string]map[string]RecipeStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]map[string]RecipeStats{}
	for c, m := range p.recipes {
		out[c] = map[string]RecipeStats{}
		for pat, s := range m {
			out[c][pat] = *s
		}
	}
	return out
}

// Snapshot liefert das Profil mit der Unsicherheit von jetzt, sortiert nach Agent.
func (p *Profile) Snapshot() []AgentView {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	out := make([]AgentView, 0, len(p.agents))
	for k, a := range p.agents {
		v := AgentView{Agent: k, Family: a.Family, Skills: map[string]Rating{}}
		for s, r := range a.Skills {
			v.Skills[s] = r.Current(now)
		}
		if len(a.Verifier) > 0 {
			v.Verify = map[string]VerifierStats{}
			for s, st := range a.Verifier {
				v.Verify[s] = *st
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Agent < out[j].Agent })
	return out
}

// saveLocked schreibt atomar (temporäre Datei, dann umbenennen). Fehler
// werden protokolliert; das Profil im Speicher bleibt gültig.
func (p *Profile) saveLocked() {
	if p.path == "" {
		return
	}
	data, err := json.MarshalIndent(fileFormat{Version: 1, Agents: p.agents, Recipes: p.recipes, Controls: p.ctl, FirstToken: p.FirstTokens.saved()}, "", " ")
	if err == nil {
		err = writeAtomic(p.path, data)
	}
	if err != nil {
		slog.Warn("kompetenzprofil nicht gespeichert", "datei", p.path, "err", err)
	}
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("umbenennen: %w", err)
	}
	return nil
}
