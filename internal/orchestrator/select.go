// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"fmt"
	"slices"
	"sort"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Auswahl der Agenten: hart filtern (Freigabe, Fähigkeit), dann nach Eignung
// und Auslastung sortieren.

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
			if a, b := out[i].StrengthIn(skill), out[j].StrengthIn(skill); a != b {
				return a > b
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
		if a, b := out[i].StrengthIn(skill), out[j].StrengthIn(skill); a != b {
			return a > b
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

// skillScore: Eignung nach angegebenen Fähigkeiten: 3 genau diese, 2 eine
// verwandte (bei Fachgebieten nie ein Nachbargebiet), 1 general, 0 keine.
func skillScore(a Agent, skill string) float64 {
	best := 0.0
	for _, s := range a.Skills {
		switch {
		case s == skill:
			return 3
		case protocol.RelatedSkills(s, skill):
			best = max(best, 2)
		case s == "general" && !specialSkill(skill): // Text-Generalisten transkribieren nicht und malen nicht
			best = max(best, 1)
		}
	}
	return best
}
