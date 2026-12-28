// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/rem"
)

const (
	handshakeTimeout = 30 * time.Second
	receiptTimeout   = 30 * time.Second
	defaultTaskTTL   = 5 * time.Minute
	// maxTrustedLease: längste Laufzeit eines Teilauftrags für vertraute
	// Peers, wenn deren Frist länger ist als defaultTaskTTL (langsame
	// Reasoning-Modelle, decompose). Fremde bekommen höchstens defaultTaskTTL.
	maxTrustedLease = 30 * time.Minute
	// receiptClockSkew: so weit dürfen die Uhren von Koordinator und
	// Anbieter auseinandergehen, wenn der Anbieter finished_at prüft.
	receiptClockSkew = 5 * time.Minute
)

// maxDepth: zulässige Delegationstiefe eines Teilauftrags. 0 (fehlt) zählt
// wie 1 und nicht als unbegrenzt: Knoten bis 0.24 schicken bei Embeddings,
// Reranking, OCR und Sprache max_depth 0 (spec/protocol-v0.1.md § 4.2).
func maxDepth(l protocol.Limits) int {
	if l.MaxDepth > 0 {
		return l.MaxDepth
	}
	return 1
}

// plausibleFinish: finished_at einer Quittung liegt zwischen der Annahme des
// Teilauftrags und jetzt, mit Spielraum für abweichende Uhren. Sonst liefe
// eine Quittung aus der Zukunft im Quittungsspeicher nie ab, und eine aus der
// Vergangenheit verblasste im Kredit sofort (spec/protocol-v0.1.md § 4.4).
func plausibleFinish(at, accepted, now time.Time) bool {
	return !at.IsZero() && !at.Before(accepted.Add(-receiptClockSkew)) && !at.After(now.Add(receiptClockSkew))
}

// leaseFor: Laufzeit eines angenommenen Teilauftrags. Ohne Frist oder für
// Fremde höchstens defaultTaskTTL; für vertraute Peers bis zur Frist des
// Auftraggebers, höchstens maxTrustedLease.
func leaseFor(now, deadline time.Time, trusted bool) time.Time {
	limit := defaultTaskTTL
	if trusted && !deadline.IsZero() {
		limit = maxTrustedLease
	}
	lease := now.Add(limit)
	if !deadline.IsZero() && deadline.Before(lease) {
		lease = deadline
	}
	return lease
}

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(h[:])
}

// incoming liest Nachrichten eines Streams in einen Kanal und prüft jede.
func (n *Node) incoming(s network.Stream, from peer.ID) <-chan *protocol.Envelope {
	ch := make(chan *protocol.Envelope, 4)
	go func() {
		defer close(ch)
		r := bufio.NewReader(s)
		for {
			env, err := readMsg(r)
			if err != nil {
				return
			}
			if err := env.Verify(time.Now(), n.replay); err != nil || env.Sender != from.String() {
				slog.Warn("ungültige nachricht verworfen", "peer", from, "err", err)
				return
			}
			ch <- env
		}
	}()
	return ch
}

func (n *Node) send(s network.Stream, typ protocol.MsgType, taskID string, payload any) error {
	env, err := protocol.Seal(n.id, typ, taskID, defaultTaskTTL, payload)
	if err != nil {
		return err
	}
	_ = s.SetWriteDeadline(time.Now().Add(handshakeTimeout))
	return writeMsg(s, env)
}

// --- Anbieterseite ---

func (n *Node) acquireStream(p peer.ID) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.streams[p] >= maxStreamsPeer {
		return false
	}
	n.streams[p]++
	return true
}

func (n *Node) releaseStream(p peer.ID) {
	n.mu.Lock()
	n.streams[p]--
	n.mu.Unlock()
}

func (n *Node) handleTask(s network.Stream) {
	from := s.Conn().RemotePeer()
	if !n.acquireStream(from) {
		_ = s.Reset()
		return
	}
	defer n.releaseStream(from)
	defer s.Close()

	in := n.incoming(s, from)
	var env *protocol.Envelope
	select {
	case env = <-in:
	case <-time.After(handshakeTimeout):
	}
	if env == nil || env.Type != protocol.TaskPropose {
		_ = s.Reset()
		return
	}
	var p protocol.ProposePayload
	if err := env.Decode(&p); err != nil {
		_ = s.Reset()
		return
	}
	rejectWith := func(reason, detail string) {
		_ = n.send(s, protocol.TaskReject, env.TaskID, protocol.RejectPayload{SubtaskID: p.SubtaskID, Reason: reason, Detail: detail})
	}
	reject := func(reason string) { rejectWith(reason, "") }
	if n.limited(from) && !n.taskLimit.allow(from, time.Now()) {
		reject(rejectBusy) // vor jeder weiteren Prüfung, ohne Ressourcenmanager
		return
	}

	trusted := n.Trusted(from)
	switch {
	case p.Limits.PrivacyClass == protocol.PrivacyLocal || !p.Limits.PrivacyClass.Valid():
		reject("freigabeklasse erlaubt keine fremdverarbeitung")
		return
	case !trusted && p.Limits.PrivacyClass != protocol.PrivacyPublic && p.Limits.PrivacyClass != protocol.PrivacyReduced:
		reject("nur für vertrauten kreis bestimmt")
		return
	case !trusted && !n.opts.AcceptsPublic:
		// accept_public_tasks gilt je Netz (spec/p2p-layer.md § 9), für
		// public und für pseudonymisierte reduced-Aufträge.
		reject("keine öffentlichen aufträge in diesem netz")
		return
	case !p.Limits.Deadline.IsZero() && time.Now().After(p.Limits.Deadline):
		reject("deadline überschritten")
		return
	case p.Limits.Depth > maxDepth(p.Limits):
		reject("maximale delegationstiefe erreicht")
		return
	case p.Job != nil && !n.epochs.see(p.Job.ID, p.Job.Epoch, time.Now()):
		// Ein Ersatzkoordinator hat den Auftrag übernommen (spec/cooperation.md § 7.3).
		reject(rejectStaleEpoch)
		return
	}
	var agent *protocol.AgentInfo
	for _, a := range n.opts.Provider.Offer() {
		if a.AgentID == p.AgentID {
			agent = &a
		}
	}
	if agent == nil {
		reject("agent nicht angeboten")
		return
	}
	// Werkzeug-Aufrufe führt der Auftraggeber aus und prüft sie auch dort; der
	// Anbieter rechnet nur und gefährdet sich damit nicht.
	if withTools := len(p.Tools) > 0 && string(p.Tools) != "null" && string(p.Tools) != "[]"; withTools && !agent.Tools {
		reject("agent beherrscht keine werkzeuge")
		return
	}
	// Audio: Stimmen sind personenbezogene Daten, deshalb nie public; nur an
	// Agenten, die Audio verarbeiten (spec/protocol-v0.1.md § 4.2).
	if p.Audio != nil {
		switch {
		case p.Limits.PrivacyClass == protocol.PrivacyPublic || !trusted:
			// Auch nicht als reduced: eine Aufnahme lässt sich nicht pseudonymisieren.
			reject("audio nur im vertrauten kreis")
			return
		case !slices.Contains(agent.Skills, orchestrator.SkillTranscribe):
			reject("agent verarbeitet kein audio")
			return
		case len(p.Audio.Data) == 0 || len(p.Audio.Data) > protocol.MaxAudioBytes:
			reject("aufnahme leer oder zu groß")
			return
		}
	}
	// Bilderzeugung: nur an Agenten mit image.generate; ein solcher Agent
	// bekommt umgekehrt keine Chat-Aufträge (er versteht keine).
	switch {
	case p.ImageGen != nil && !slices.Contains(agent.Skills, orchestrator.SkillImageGen):
		reject("agent erzeugt keine bilder")
		return
	case p.ImageGen != nil && (strings.TrimSpace(p.ImageGen.Prompt) == "" || len(p.ImageGen.Prompt) > protocol.MaxImagePrompt ||
		p.ImageGen.N < 0 || p.ImageGen.N > protocol.MaxGeneratedImages):
		reject("bildauftrag ungültig")
		return
	case p.ImageGen == nil && p.Audio == nil && len(agent.Skills) > 0 && slices.Equal(agent.Skills, []string{orchestrator.SkillImageGen}):
		reject("agent erzeugt nur bilder")
		return
	}
	// Embeddings: nur an das genannte Modell und nur im vertrauten Kreis,
	// denn es geht um ganze Dokumente (spec/retrieval.md § 3, § 4); ein
	// Embedding-Modell bekommt umgekehrt nichts anderes.
	embedOnly := slices.Contains(agent.Skills, orchestrator.SkillEmbed)
	switch e := p.Embed; {
	case e == nil && embedOnly:
		reject("agent erzeugt nur embeddings")
		return
	case e == nil:
	case p.Limits.PrivacyClass == protocol.PrivacyPublic || !trusted:
		reject("embeddings nur im vertrauten kreis")
		return
	case !embedOnly || agent.Embed == nil || protocol.EmbedModelName(e.Model) != protocol.EmbedModelName(agent.Embed.Model):
		reject("agent erzeugt keine embeddings dieses modells")
		return
	case len(e.Inputs) == 0 || len(e.Inputs) > protocol.MaxEmbedInputs || e.Bytes() > protocol.MaxEmbedBytes || e.Dimensions < 0:
		reject("embedding-auftrag leer oder zu groß")
		return
	}
	// Reranking: wie Embeddings nur an das genannte Modell und nur im
	// vertrauten Kreis (spec/retrieval.md § 8.4).
	rerankOnly := slices.Contains(agent.Skills, orchestrator.SkillRerank)
	switch rr := p.Rerank; {
	case rr == nil && rerankOnly:
		reject("agent bewertet nur dokumente (reranking)")
		return
	case rr == nil:
	case p.Embed != nil:
		reject("auftrag mit embed und rerank zugleich")
		return
	case p.Limits.PrivacyClass == protocol.PrivacyPublic || !trusted:
		reject("reranking nur im vertrauten kreis")
		return
	case !rerankOnly || agent.Rerank == nil || protocol.EmbedModelName(rr.Model) != protocol.EmbedModelName(agent.Rerank.Model):
		reject("agent bewertet keine dokumente mit diesem modell")
		return
	case strings.TrimSpace(rr.Query) == "" || len(rr.Documents) == 0 || len(rr.Documents) > protocol.MaxRerankDocs || rr.Bytes() > protocol.MaxRerankBytes:
		reject("reranking-auftrag leer oder zu groß")
		return
	}
	// OCR: nur an Agenten mit vision.ocr, die den Auftrag verstehen, und nur
	// im vertrauten Kreis, denn es geht um ganze Dokumente (spec/ocr.md § 5);
	// ein reiner OCR-Agent bekommt umgekehrt keinen Chat.
	ocrOnly := len(agent.Skills) > 0 && slices.Equal(agent.Skills, []string{orchestrator.SkillOCR})
	switch img := p.OCR; {
	case img == nil && ocrOnly:
		reject("agent erkennt nur text (ocr)")
		return
	case img == nil:
	case p.Embed != nil || p.Rerank != nil || p.Audio != nil || p.ImageGen != nil:
		reject("ocr-auftrag mit weiterem auftrag zugleich")
		return
	case p.Limits.PrivacyClass == protocol.PrivacyPublic || !trusted:
		reject("ocr nur im vertrauten kreis")
		return
	case !agent.OCR || !slices.Contains(agent.Skills, orchestrator.SkillOCR):
		reject("agent erkennt keinen text")
		return
	case len(img.Data) == 0 || len(img.Data) > protocol.MaxImageBytes || !slices.Contains(protocol.ImageMIME, img.MIME):
		reject("bild zu groß oder in unbekanntem format")
		return
	}
	// Sprachausgabe: nur an Agenten mit audio.speech, die den Auftrag
	// verstehen und die Stimme anbieten; ein reiner Sprachagent bekommt
	// umgekehrt keinen Chat. Die Freigabeklasse gilt wie bei Chat-Text
	// (spec/speech.md § 5).
	speechOnly := len(agent.Skills) > 0 && slices.Equal(agent.Skills, []string{orchestrator.SkillSpeech})
	switch sp := p.Speech; {
	case sp == nil && speechOnly:
		reject("agent spricht nur")
		return
	case sp == nil:
	case p.Embed != nil || p.Rerank != nil || p.Audio != nil || p.ImageGen != nil || p.OCR != nil:
		reject("sprachausgabe mit weiterem auftrag zugleich")
		return
	case len(agent.Voices) == 0 || !slices.Contains(agent.Skills, orchestrator.SkillSpeech):
		reject("agent spricht nicht")
		return
	case !slices.Contains(agent.Voices, sp.Voice):
		reject("stimme unbekannt")
		return
	case strings.TrimSpace(sp.Input) == "" || utf8.RuneCountInString(sp.Input) > protocol.MaxSpeechPart:
		reject("text leer oder zu lang")
		return
	case !protocol.ValidSpeechFormat(sp.Format) || sp.Speed < 0 || sp.Speed > 4:
		reject("sprachauftrag ungültig")
		return
	}
	// Bilder: nur an Agenten, die Bilder verstehen; bei reduced nie von
	// Fremden, weil sich ein Bild nicht pseudonymisieren lässt
	// (spec/protocol-v0.1.md § 4.2).
	if slices.ContainsFunc(p.Messages, func(m protocol.ChatMessage) bool { return len(m.Images) > 0 }) {
		switch size := protocol.ImageBytes(p.Messages); {
		case p.Limits.PrivacyClass == protocol.PrivacyReduced && !trusted:
			reject("bilder bei reduced nur im vertrauten kreis")
			return
		case !slices.Contains(agent.Modalities, "image"):
			reject("agent verarbeitet keine bilder")
			return
		case size > protocol.MaxImageBytes || !protocol.ValidImages(p.Messages):
			reject("bilder zu groß oder in unbekanntem format")
			return
		}
	}
	// Kredit vor dem Ressourcenmanager (spec/credit.md § 4); die Ablehnung
	// nennt den Stand nicht.
	if n.opts.Credit != nil && !n.CreditExempt(from) {
		release, unchoked, ok := n.opts.Credit.Admit(n.host.ID().String(), from.String())
		if !ok {
			slog.Info("teilauftrag abgelehnt", "peer", from, "grund", rejectCredit)
			reject(rejectCredit)
			return
		}
		defer release()
		if unchoked {
			slog.Info("teilauftrag über unchoking angenommen", "peer", from)
		}
	}
	slot, err := n.opts.Provider.Admit(rem.AdmitRequest{Public: !trusted, OwnDevice: n.OwnDevice(from), Peer: from.String()}, agent.AgentID)
	if err != nil {
		// Den genauen Grund (Energie, Last, Zeitfenster, Speicher) erfahren
		// nur vertraute Peers; für Fremde bleibt er lokal.
		slog.Info("teilauftrag abgelehnt", "peer", from, "grund", err)
		detail := ""
		if trusted {
			detail = strings.TrimPrefix(err.Error(), "abgelehnt: ")
		}
		rejectWith(rejectNoCapacity, detail)
		return
	}
	defer slot.Release()

	accepted := time.Now()
	lease := leaseFor(accepted, p.Limits.Deadline, trusted)
	if err := n.send(s, protocol.TaskAccept, env.TaskID, protocol.AcceptPayload{SubtaskID: p.SubtaskID, LeaseExpiry: lease}); err != nil {
		return
	}

	ctx, cancel := context.WithDeadline(slot.Context(), lease)
	defer cancel()
	// Abbruch durch den Koordinator oder Verbindungsende
	stopWatch := make(chan struct{})
	receipts := make(chan *protocol.Envelope, 1)
	gone := make(chan struct{}) // Verbindung zum Koordinator beendet
	go func() {
		for {
			select {
			case m, ok := <-in:
				if !ok {
					cancel()
					close(gone)
					return
				}
				switch m.Type {
				case protocol.TaskCancel:
					cancel()
					return
				case protocol.TaskReceipt:
					receipts <- m
					return
				}
			case <-stopWatch:
				return
			}
		}
	}()

	task := orchestrator.Task{TaskID: env.TaskID, SubtaskID: p.SubtaskID, Role: p.Role, Skill: p.Skill,
		Messages: p.Messages, Limits: p.Limits, JSONSchema: p.JSONSchema, Tools: p.Tools, ToolChoice: p.ToolChoice, Audio: p.Audio,
		ImageGen: p.ImageGen, Embed: p.Embed, Rerank: p.Rerank, OCR: p.OCR, Speech: p.Speech}
	var prog *progress
	if p.Stream && p.Audio == nil && p.ImageGen == nil && p.Embed == nil && p.Rerank == nil && p.OCR == nil && p.Speech == nil {
		prog = &progress{send: func(pp protocol.ProgressPayload) error {
			return n.send(s, protocol.TaskProgress, env.TaskID, pp)
		}, subtask: p.SubtaskID}
		task.OnDelta = prog.add
	}
	res, err := n.opts.Provider.RunLocal(ctx, p.AgentID, task)
	if err == nil && protocol.ImageBytes([]protocol.ChatMessage{{Images: res.Result.Images}}) > protocol.MaxImageBytes {
		// passt nicht in eine Nachricht: lieber klar scheitern
		err = fmt.Errorf("erzeugte bilder größer als %d bytes", protocol.MaxImageBytes)
	}
	if err == nil && res.Result.Audio != nil && len(res.Result.Audio.Data) > protocol.MaxAudioBytes {
		err = fmt.Errorf("audio größer als %d bytes", protocol.MaxAudioBytes)
	}
	if prog != nil {
		prog.flush()
	}
	if err != nil {
		slog.Info("teilauftrag nicht ausgeführt", "peer", from, "agent", p.AgentID, "err", err)
		// Nur Gründe ohne Inhalte gehen an den Auftraggeber.
		reason := reasonExecFailed
		switch {
		case context.Cause(slot.Context()) != nil:
			reason = reasonProviderAbort
		case errors.Is(err, protocol.ErrTokenLimit):
			reason = protocol.ReasonTokenLimit
		}
		_ = n.send(s, protocol.TaskCancel, env.TaskID, protocol.CancelPayload{SubtaskID: p.SubtaskID, Reason: reason})
		close(stopWatch)
		return
	}
	res.TaskID, res.SubtaskID, res.ProducerPeer = env.TaskID, p.SubtaskID, n.host.ID().String()
	res.Evidence = append(res.Evidence, protocol.Evidence{Type: "content", Digest: digest(res.Result.Content)})
	if err := n.send(s, protocol.TaskResult, env.TaskID, res); err != nil {
		close(stopWatch)
		return
	}

	// Tokens: wie gemeldet oder auf die plausiblen Obergrenzen gekappt
	// (spec/credit.md § 2); ältere Koordinatoren kappen nicht.
	capped := credit.PlausibleUsage(res.Usage, p)
	own := receipt.Receipt{TaskID: env.TaskID, SubtaskID: p.SubtaskID, Coordinator: from.String(), Provider: n.host.ID().String(),
		Role: string(p.Role), AgentID: agent.AgentID, ModelFamily: agent.ModelFamily, Status: res.Result.Status,
		DurationMs: res.Usage.DurationMs, PromptTokens: capped.PromptTokens, CompletionTokens: capped.CompletionTokens,
		ResultDigest: digest(res.Result.Content)}
	// Das Ergebnis ist draußen: Kommt keine passende Quittung, bucht der
	// Anbieter die Arbeit aus seiner eigenen Aufzeichnung (spec/credit.md § 8).
	countersigned := false
	defer func() {
		if !countersigned {
			n.bookOwn(own)
		}
	}()

	// Quittung: Koordinator signiert zuerst, wir gegenzeichnen.
	var renv *protocol.Envelope
	select {
	case renv = <-receipts:
	case <-gone:
		slog.Info("verbindung ohne quittung beendet", "peer", from, "task", env.TaskID)
		return
	case <-time.After(receiptTimeout):
		close(stopWatch)
		slog.Info("keine quittung erhalten", "peer", from, "task", env.TaskID)
		return
	}
	var rc receipt.Receipt
	if err := renv.Decode(&rc); err != nil {
		return
	}
	if err := receiptMatches(rc, own, res.Usage, accepted, time.Now()); err != nil {
		slog.Warn("quittung passt nicht zur leistung", "peer", from, "grund", err)
		return
	}
	if err := rc.SignAsProvider(n.id); err != nil {
		return
	}
	if err := n.opts.Receipts.Add(rc); err != nil {
		slog.Warn("quittung ungültig", "peer", from, "err", err)
		return
	}
	countersigned = true
	_ = n.send(s, protocol.TaskReceipt, env.TaskID, rc)
}

// SetReceiptHook: nur für Tests. f bekommt jede Quittung, die dieser Knoten
// als Koordinator schicken will, vor seiner Signatur und darf sie ändern;
// false: keine schicken. So lässt sich ein unehrlicher Koordinator
// nachstellen (spec/credit.md § 8). nil: wieder ehrlich.
func (n *Node) SetReceiptHook(f func(*receipt.Receipt) bool) {
	if f == nil {
		n.receiptHook.Store(nil)
		return
	}
	n.receiptHook.Store(&f)
}

// receiptMatches: Die Quittung des Koordinators passt zur eigenen
// Aufzeichnung own. Die Tokens dürfen wie gemeldet (reported) oder auf die
// plausiblen Obergrenzen gekappt sein (own).
func receiptMatches(rc, own receipt.Receipt, reported protocol.Usage, accepted, now time.Time) error {
	switch {
	case rc.Provider != own.Provider || rc.Coordinator != own.Coordinator:
		return errors.New("falsche beteiligte")
	case rc.TaskID != own.TaskID || rc.SubtaskID != own.SubtaskID:
		return errors.New("falscher teilauftrag")
	case rc.ResultDigest != own.ResultDigest:
		return errors.New("falsches ergebnis")
	case rc.CompletionTokens != reported.CompletionTokens && rc.CompletionTokens != own.CompletionTokens,
		rc.PromptTokens != reported.PromptTokens && rc.PromptTokens != own.PromptTokens:
		return errors.New("falsche token-zahlen")
	case !plausibleFinish(rc.FinishedAt, accepted, now):
		return fmt.Errorf("abschlusszeitpunkt %s unplausibel (angenommen %s)",
			rc.FinishedAt.UTC().Format(time.RFC3339), accepted.UTC().Format(time.RFC3339))
	}
	return nil
}

// bookOwn speichert die eigene Aufzeichnung eines Teilauftrags, für den keine
// gegengezeichnete Quittung kam. Sie zählt nur im eigenen Konto.
func (n *Node) bookOwn(own receipt.Receipt) {
	own.FinishedAt = time.Now().UTC().Truncate(time.Millisecond)
	if err := own.SignAsProvider(n.id); err != nil {
		return
	}
	if err := n.opts.Receipts.AddOwn(own); err != nil {
		slog.Warn("eigene aufzeichnung nicht gespeichert", "peer", own.Coordinator, "err", err)
		return
	}
	slog.Info("teilauftrag ohne quittung aus eigener aufzeichnung gebucht", "peer", own.Coordinator, "task", own.TaskID)
}

// progressEvery: Höchstens so oft schickt der Anbieter einen Zwischenstand;
// jeder ist eine signierte Nachricht.
const progressEvery = 100 * time.Millisecond

// progressMaxBytes: Ab so viel gesammeltem Text geht ein Zwischenstand sofort.
const progressMaxBytes = 16 << 10

// progress sammelt gestreamten Text und schickt ihn gebündelt als
// TASK_PROGRESS. Läuft in der Goroutine des Teilauftrags, daher ohne Sperre.
type progress struct {
	send            func(protocol.ProgressPayload) error
	subtask         string
	content, reason strings.Builder
	last            time.Time
	failed          bool
}

func (p *progress) add(content, reasoning string) {
	p.content.WriteString(content)
	p.reason.WriteString(reasoning)
	if time.Since(p.last) >= progressEvery || p.content.Len()+p.reason.Len() >= progressMaxBytes {
		p.flush()
	}
}

func (p *progress) flush() {
	if p.failed || p.content.Len()+p.reason.Len() == 0 {
		return
	}
	err := p.send(protocol.ProgressPayload{SubtaskID: p.subtask, Status: protocol.ProgressDelta,
		Delta: p.content.String(), Reasoning: p.reason.String()})
	p.content.Reset()
	p.reason.Reset()
	p.last = time.Now()
	p.failed = err != nil // Verbindung weg: das Ergebnis scheitert ohnehin
}

// --- Koordinatorseite ---

var ErrRejected = errors.New("teilauftrag abgelehnt")

// reasonExecFailed: Abbruchgrund, wenn das Backend des Anbieters scheiterte.
const reasonExecFailed = "ausführung fehlgeschlagen"

// reasonProviderAbort: Der Ressourcenmanager des Anbieters brach ab, etwa
// wegen eigener Nutzung oder für ein eigenes Gerät (spec/own-devices.md § 3).
const reasonProviderAbort = "abbruch durch anbieter"

// unavailable kennzeichnet einen Ausfall des Anbieters (Verbindung, Absturz,
// Backend) als vorübergehend, damit der Orchestrator es später erneut
// versucht; ein Abbruch durch den Auftraggeber selbst bleibt, was er ist.
func unavailable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	return fmt.Errorf("%w: %w", err, orchestrator.ErrUnavailable)
}

// Absagegründe, die nur vorübergehende Auslastung bedeuten.
const (
	rejectNoCapacity = "keine kapazität"     // Ressourcenmanager
	rejectBusy       = "busy"                // Ratenlimit (spec/p2p-layer.md § 8)
	rejectCredit     = "kredit ausgeschöpft" // spec/credit.md § 4
	rejectStaleEpoch = "veraltete lease-epoche"
)

// newTaskStream öffnet einen Auftrags-Stream. Trifft er auf eine Wählsperre
// (dial backoff), etwa nach einem gescheiterten gleichzeitigen Neuwählen
// beider Seiten (redialLost), hebt er sie für diesen Peer auf und versucht es
// einmal neu: Der Auftrag ist wichtiger als die Schonung des Netzes.
func (n *Node) newTaskStream(ctx context.Context, p peer.ID) (network.Stream, error) {
	s, err := n.host.NewStream(allowLimited(ctx), p, lp2pproto.ID(protocol.ProtoTask))
	if err == nil || !errors.Is(err, swarm.ErrDialBackoff) {
		return s, err
	}
	sw, ok := n.host.Network().(*swarm.Swarm)
	if !ok {
		return nil, err
	}
	slog.Debug("wählsperre aufgehoben, neuer versuch", "peer", p)
	sw.Backoff().Clear(p)
	return n.host.NewStream(allowLimited(ctx), p, lp2pproto.ID(protocol.ProtoTask))
}

// Execute schickt einen Teilauftrag an einen anderen Knoten (implementiert
// orchestrator.Executor für entfernte Agenten).
func (n *Node) Execute(ctx context.Context, a orchestrator.Agent, t orchestrator.Task) (protocol.Result, error) {
	pid, err := peer.Decode(a.PeerID)
	if err != nil {
		return protocol.Result{}, err
	}
	if n.member != nil && (!n.Trusted(pid) || !n.memberCanTask()) {
		return protocol.Result{}, errors.New("mitgliedsnetz: aufträge nur zwischen zugelassenen mitgliedern")
	}
	s, err := n.newTaskStream(ctx, pid)
	if err != nil {
		return protocol.Result{}, unavailable(ctx, err)
	}
	defer s.Close()
	var wmu sync.Mutex // Abbruch und Quittung können gleichzeitig schreiben wollen
	send := func(typ protocol.MsgType, payload any) error {
		wmu.Lock()
		defer wmu.Unlock()
		return n.send(s, typ, t.TaskID, payload)
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = send(protocol.TaskCancel, protocol.CancelPayload{SubtaskID: t.SubtaskID, Reason: "abbruch durch koordinator"})
			_ = s.Reset()
		case <-done:
		}
	}()

	limits := t.Limits
	limits.MaxDepth = maxDepth(limits) // ausdrücklich, nicht 0
	limits.Depth++
	prop := protocol.ProposePayload{
		SubtaskID: t.SubtaskID, Role: t.Role, Skill: t.Skill, AgentID: a.ID,
		Messages: t.Messages, Limits: limits, JSONSchema: t.JSONSchema,
		Tools: t.Tools, ToolChoice: t.ToolChoice, Audio: t.Audio, ImageGen: t.ImageGen, Embed: t.Embed, Rerank: t.Rerank, OCR: t.OCR, Speech: t.Speech,
		Stream: t.OnDelta != nil && t.Embed == nil && t.Rerank == nil && t.OCR == nil && t.Speech == nil, Job: t.Job,
	}
	if err := send(protocol.TaskPropose, prop); err != nil {
		return protocol.Result{}, unavailable(ctx, err)
	}
	in := n.incoming(s, pid)
	state := protocol.StateOffered
	for {
		var env *protocol.Envelope
		select {
		case env = <-in:
		case <-ctx.Done():
			return protocol.Result{}, ctx.Err()
		}
		if env == nil {
			return protocol.Result{}, unavailable(ctx, fmt.Errorf("verbindung zu %s beendet (zustand %s)", pid, state))
		}
		if env.TaskID != t.TaskID {
			return protocol.Result{}, errors.New("antwort zu fremdem auftrag")
		}
		switch env.Type {
		case protocol.TaskReject:
			var r protocol.RejectPayload
			_ = env.Decode(&r)
			reason := r.Reason
			if r.Detail != "" {
				reason += " (" + r.Detail + ")"
			}
			if r.Reason == rejectNoCapacity || r.Reason == rejectBusy || r.Reason == rejectCredit {
				// ausgelastet: der Orchestrator wartet und versucht es erneut
				return protocol.Result{}, fmt.Errorf("%w: %s: %w", ErrRejected, reason, orchestrator.ErrBusy)
			}
			return protocol.Result{}, fmt.Errorf("%w: %s", ErrRejected, r.Reason)
		case protocol.TaskAccept:
			if state, err = state.Next(protocol.StateAccepted); err != nil {
				return protocol.Result{}, err
			}
			state = protocol.StateRunning
		case protocol.TaskProgress:
			var pp protocol.ProgressPayload
			if t.OnDelta != nil && state == protocol.StateRunning && env.Decode(&pp) == nil &&
				pp.SubtaskID == t.SubtaskID && pp.Status == protocol.ProgressDelta {
				t.OnDelta(pp.Delta, pp.Reasoning)
			}
		case protocol.TaskCancel:
			var c protocol.CancelPayload
			_ = env.Decode(&c)
			if c.Reason == protocol.ReasonTokenLimit {
				return protocol.Result{}, fmt.Errorf("anbieter brach ab: %w", protocol.ErrTokenLimit)
			}
			if c.Reason == reasonExecFailed || c.Reason == reasonProviderAbort {
				// Fehler des Backends beim Anbieter oder Vorrang anderer
				// Aufträge dort, beides oft vorübergehend
				return protocol.Result{}, unavailable(ctx, fmt.Errorf("anbieter brach ab: %s", c.Reason))
			}
			return protocol.Result{}, fmt.Errorf("anbieter brach ab: %s", c.Reason)
		case protocol.TaskResult:
			if state != protocol.StateRunning {
				return protocol.Result{}, errors.New("ergebnis ohne annahme")
			}
			var res protocol.Result
			if err := env.Decode(&res); err != nil {
				return protocol.Result{}, err
			}
			if res.SubtaskID != t.SubtaskID || res.ProducerPeer != pid.String() {
				return protocol.Result{}, errors.New("ergebnis passt nicht zum teilauftrag")
			}
			n.exchangeReceipt(send, in, pid, a, t, prop, res)
			return res, nil
		}
	}
}

func (n *Node) exchangeReceipt(send func(protocol.MsgType, any) error, in <-chan *protocol.Envelope, pid peer.ID, a orchestrator.Agent, t orchestrator.Task, prop protocol.ProposePayload, res protocol.Result) {
	// Gemeldete Tokens nur bis zu plausiblen Obergrenzen (spec/credit.md § 2).
	usage := credit.PlausibleUsage(res.Usage, prop)
	if usage != res.Usage {
		slog.Info("tokenzahl der quittung gekappt", "peer", pid, "gemeldet", res.Usage, "quittung", usage)
	}
	rc := receipt.Receipt{
		TaskID: t.TaskID, SubtaskID: t.SubtaskID,
		Coordinator: n.host.ID().String(), Provider: pid.String(),
		Role: string(t.Role), AgentID: a.ID, ModelFamily: a.Family, Status: res.Result.Status,
		FinishedAt: time.Now().UTC().Truncate(time.Millisecond), DurationMs: res.Usage.DurationMs,
		PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens,
		ResultDigest: digest(res.Result.Content),
	}
	if h := n.receiptHook.Load(); h != nil && !(*h)(&rc) {
		return // Test: unehrlicher Koordinator schickt keine Quittung
	}
	if err := rc.SignAsCoordinator(n.id); err != nil {
		return
	}
	if err := send(protocol.TaskReceipt, rc); err != nil {
		return
	}
	select {
	case env := <-in:
		if env == nil || env.Type != protocol.TaskReceipt {
			return
		}
		var signed receipt.Receipt
		if err := env.Decode(&signed); err != nil {
			return
		}
		signed.CoordinatorSig = rc.CoordinatorSig // eigene Signatur ist maßgeblich
		if err := n.opts.Receipts.Add(signed); err != nil {
			slog.Warn("gegengezeichnete quittung ungültig", "peer", pid, "err", err)
		}
	case <-time.After(receiptTimeout):
	}
}
