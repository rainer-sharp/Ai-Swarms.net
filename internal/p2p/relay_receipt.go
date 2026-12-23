// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// Relay-Quittungen (spec/credit.md § 6.2): Der Client, der die Reservierung
// hält, schickt dem Relay über die vergangene Zeit eine Quittung, das Relay
// zeichnet gegen. Maßgeblich für eine Relay-Quittung ist das Feld kind
// (spec/protocol-v0.1.md § 4.4), nicht die task_id: Die task_id wählt der
// Auftraggeber selbst und wäre sonst auf echte Aufträge übertragbar.
// Gezählt wird die Zeit der Reservierung und die Zahl der vermittelten
// Verbindungen, nicht Bytes.

const (
	// relayReceiptInterval: So oft schickt der Client eine Quittung (§ 6.2.3).
	relayReceiptInterval = time.Hour
	// relayReceiptMaxPeriod: Eine Quittung deckt höchstens zwei Stunden ab.
	relayReceiptMaxPeriod = 2 * time.Hour
	// relayReceiptMinSeconds: Unter so viel Zeit lohnt keine Quittung.
	relayReceiptMinSeconds = 60
	// relayReceiptMaxAge: Der Abschlusszeitpunkt darf nicht älter sein.
	relayReceiptMaxAge = 2 * relayReceiptMaxPeriod
)

// relayReceiptPayload: Nachricht des Clients (spec/protocol-v0.1.md § 4.4).
type relayReceiptPayload struct {
	Receipt receipt.Receipt `json:"receipt"`
}

// relayReceiptResponse: Antwort des Relays: gegengezeichnet oder abgelehnt.
type relayReceiptResponse struct {
	Receipt *receipt.Receipt `json:"receipt,omitempty"`
	Error   string           `json:"error,omitempty"`
}

// relayAccount: zählt für eine Reservierung die Zeit und die vermittelten
// Verbindungen. Die Zeit läuft erst ab dem Augenblick, in dem die Reservierung
// besteht; nach einer Unterbrechung beginnt sie von vorn, sonst zählte eine
// Lücke mit, in der niemand erreichbar war.
type relayAccount struct {
	mu            sync.Mutex
	relay         peer.ID
	start         time.Time // Beginn des laufenden Zeitraums
	circuits      int       // vermittelte Verbindungen im laufenden Zeitraum
	claimedCirc   int       // Verbindungen der zuletzt gesendeten Quittung
	claimedAt     time.Time // Abschlusszeitpunkt dieser Quittung
	seq           uint64    // Nummer des nächsten Zeitraums (Speicherschlüssel)
	lastClaimed   time.Time // Abschluss der letzten bestätigten Quittung
	pending       bool      // eine Quittung ist draußen, aber nicht bestätigt
	sendBlockedAt time.Time // nach Ablehnung bis dahin Pause, kein Dauerschleife
}

func newRelayAccount(relay peer.ID) *relayAccount {
	return &relayAccount{relay: relay, start: time.Now()}
}

// addCircuit: das Relay hat eine Verbindung vermittelt.
func (a *relayAccount) addCircuit() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.circuits++
}

// elapsed: seit wann zählt die Zeit.
func (a *relayAccount) elapsed() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.start).Seconds()
}

// begin: der Zeitraum für die nächste Quittung beginnt jetzt, also genau dann,
// wenn die Reservierung entstanden ist. Eine offene, aber nie bestätigte
// Quittung zählt nicht: ohne Gegenzeichnung ist ihre Zeit verloren, also kann
// der neue Zeitraum dort anfangen, wo die letzte bestätigte endete.
func (a *relayAccount) begin() {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if a.pending && !a.lastClaimed.IsZero() {
		now = a.lastClaimed
	}
	a.start = now
	a.pending = false
	a.circuits = 0
	a.claimedCirc = 0
}

// draft: Daten der nächsten Quittung, ohne die Zählung zurückzusetzen. Erst
// wenn die Gegenzeichnung da ist, rückt die Zählung weiter (commit).
func (a *relayAccount) draft(networkID string, self, relay peer.ID) (receipt.Receipt, time.Time, uint64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	end := time.Now()
	start := a.start
	if a.pending { // die offene Quittung wird wiederholt, nicht übersprungen
		if !a.sendBlockedAt.IsZero() && end.Before(a.sendBlockedAt) {
			return receipt.Receipt{}, time.Time{}, 0, fmt.Errorf("warte auf das ende der pause")
		}
		start = a.claimedAt
		if end.Sub(start) > relayReceiptMaxPeriod {
			end = start.Add(relayReceiptMaxPeriod)
		}
	}
	seconds := int64(end.Sub(start).Seconds())
	if seconds > int64(relayReceiptMaxPeriod.Seconds()) {
		// Die Quittung deckt höchstens zwei Stunden ab; der Rest bleibt für
		// die nächste gezählt. Der Abschlusszeitpunkt rückt mit ihr.
		end = start.Add(relayReceiptMaxPeriod)
		seconds = int64(relayReceiptMaxPeriod.Seconds())
	}
	if seconds < relayReceiptMinSeconds {
		return receipt.Receipt{}, time.Time{}, 0, fmt.Errorf("nur %d sekunden", seconds)
	}
	circuits := a.circuits
	if a.pending {
		circuits -= a.claimedCirc
	}
	if circuits < 0 {
		circuits = 0
	}
	// Die Nummer des Zeitraums hält die Speicherschlüssel auseinander, ohne
	// die Signaturbytes zu verändern: dieselbe wiederholte Quittung bleibt
	// idempotent, die nächste im selben Zeitraum ist eine eigene.
	seq := a.seq
	if !a.pending {
		seq++
	}
	r := receipt.Receipt{
		// task_id ist bei Relay-Quittungen die feste Zeichenkette "relay",
		// subtask_id benennt Netz und Beginn des Zeitraums
		// (spec/protocol-v0.1.md § 4.4).
		TaskID:       receipt.KindRelay,
		SubtaskID:    networkID + "/" + start.UTC().Format(time.RFC3339Nano),
		Coordinator:  self.String(),
		Provider:     relay.String(),
		Status:       protocol.StatusOK,
		FinishedAt:   end.UTC(),
		DurationMs:   seconds * 1000, // dieselbe Arbeit in beiden Zählungen
		Kind:         receipt.KindRelay,
		RelaySeconds: seconds,
		Circuits:     circuits,
	}
	return r, end, seq, nil
}

// commit: die Gegenzeichnung ist da; der Zeitraum gilt als abgerechnet.
func (a *relayAccount) commit(end time.Time, circuits int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seq++
	a.start = end
	a.claimedCirc = circuits
	a.claimedAt = end
	a.lastClaimed = end
	a.pending = false
	a.sendBlockedAt = time.Time{}
}

// markPending: eine Quittung ist unterwegs; die Zählung bleibt stehen, bis
// die Antwort da ist.
func (a *relayAccount) markPending(end time.Time, circuits int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pending = true
	a.claimedAt = end
	a.claimedCirc = circuits
}

// blockSend: nach einer Ablehnung eine Pause, damit kein Dauerschleife entsteht.
func (a *relayAccount) blockSend(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sendBlockedAt = time.Now().Add(d)
}

// sendRelayReceipt: der Client schickt eine Quittung über die vergangene Zeit.
// Schlägt sie fehl, bleibt die gezählte Zeit erhalten und wird beim nächsten
// Versuch mitgeschickt.
func (n *Node) sendRelayReceipt(ctx context.Context, relayID peer.ID, a *relayAccount) error {
	r, end, seq, err := a.draft(n.opts.NetworkID, n.host.ID(), relayID)
	if err != nil {
		return err
	}
	if err := r.SignAsCoordinator(n.id); err != nil {
		return fmt.Errorf("relay-quittung signieren: %w", err)
	}
	// Die Nummer gehört nicht zur Signatur: eine wiederholte Quittung bleibt
	// damit idempotent, die nächste im selben Zeitraum ist eine eigene.
	r.SetRelaySeq(seq)
	a.markPending(end, r.Circuits)
	s, err := n.host.NewStream(ctx, relayID, lp2pproto.ID(protocol.ProtoRelayReceipt))
	if err != nil {
		return fmt.Errorf("relay-quittung stream: %w", err)
	}
	defer s.Close()
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	env, err := protocol.Seal(n.id, protocol.TaskReceipt, r.TaskID, defaultTaskTTL, relayReceiptPayload{Receipt: r})
	if err != nil {
		return fmt.Errorf("relay-quittung versiegeln: %w", err)
	}
	if err := writeMsg(s, env); err != nil {
		_ = s.Reset()
		return fmt.Errorf("relay-quittung senden: %w", err)
	}
	respEnv, err := readMsg(bufio.NewReader(s))
	if err != nil {
		_ = s.Reset()
		return fmt.Errorf("relay-quittung antwort: %w", err)
	}
	// Die Antwort stammt nur vom Relay selbst, und sie muss die Quittung mit
	// beiden Signaturen zurückbringen. Eine leere Antwort ist keine Bestätigung.
	if err := respEnv.Verify(time.Now(), n.replay); err != nil || respEnv.Sender != relayID.String() {
		return fmt.Errorf("relay-quittung antwort ungültig: %v", err)
	}
	var resp relayReceiptResponse
	if err := respEnv.Decode(&resp); err != nil {
		return fmt.Errorf("relay-quittung antwort decode: %w", err)
	}
	if resp.Error != "" {
		a.blockSend(relayReceiptInterval / 2)
		return fmt.Errorf("relay lehnt ab: %s", resp.Error)
	}
	if resp.Receipt == nil || resp.Receipt.Verify() != nil {
		return fmt.Errorf("relay-quittung ohne gegengezeichnete quittung")
	}
	signed := *resp.Receipt
	if !signed.Relay() || signed.Coordinator != n.host.ID().String() || signed.Provider != relayID.String() ||
		signed.SubtaskID != r.SubtaskID || signed.RelaySeconds != r.RelaySeconds {
		return fmt.Errorf("antwort passt nicht zur eigenen quittung")
	}
	signed.CoordinatorSig = r.CoordinatorSig // die eigene Signatur ist maßgeblich
	if n.opts.Receipts != nil {
		if err := n.opts.Receipts.Add(signed); err != nil {
			return fmt.Errorf("relay-quittung speichern: %w", err)
		}
	}
	a.commit(end, r.Circuits)
	slog.Info("relay-quittung bestätigt", "relay", relayID, "sekunden", r.RelaySeconds, "verbindungen", r.Circuits)
	return nil
}

// handleRelayReceipt: das Relay zeichnet eine Quittung gegen oder lehnt ab.
// Abgelehnt wird alles, was nicht zu einem eigenen Dienst passt: eine
// unbekannte Kennung des Clients, ein fremdes Netz, ein unplausibler
// Zeitraum, eine Dauer jenseits der Grenze von zwei Stunden oder ein Client,
// dem gegenüber nie reserviert wurde.
func (n *Node) handleRelayReceipt(s network.Stream) {
	defer s.Close()
	from := s.Conn().RemotePeer()
	// Das Ratenlimit gilt für alle Peer, beschränkte wie vertraute: Quittungen
	// sind klein, ein Missbrauch wäre teuer. Ohne die Antwort bliebe der
	// Client im Unklaren; der Stream bleibt bis zum Schluss offen (Review-
	// Punkt: offene Streams nach dem Limit).
	if !n.relayReceiptLimit.allow(from, time.Now()) {
		n.sendRelayError(s, "ratenlimit überschritten")
		return
	}
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	env, err := readMsg(bufio.NewReader(s))
	if err != nil {
		n.sendRelayError(s, "nachricht nicht lesbar")
		return
	}
	if err := env.Verify(time.Now(), n.replay); err != nil || env.Sender != from.String() {
		n.sendRelayError(s, "nachricht ungültig")
		return
	}
	var payload relayReceiptPayload
	if err := env.Decode(&payload); err != nil {
		n.sendRelayError(s, "payload ungültig")
		return
	}
	r := payload.Receipt
	switch {
	case !r.Relay():
		n.sendRelayError(s, "keine relay-quittung")
		return
	case r.Provider != n.host.ID().String():
		n.sendRelayError(s, "nicht für dieses relay")
		return
	case r.Coordinator != from.String():
		n.sendRelayError(s, "koordinator passt nicht zum absender")
		return
	case r.Status != protocol.StatusOK:
		n.sendRelayError(s, "status nicht ok")
		return
	case r.TaskID != receipt.KindRelay:
		n.sendRelayError(s, "task_id nicht relay")
		return
	case r.PromptTokens != 0 || r.CompletionTokens != 0 || r.ResultDigest != "":
		n.sendRelayError(s, "tokens oder digest in einer relay-quittung")
		return
	case r.RelaySeconds <= 0 || r.RelaySeconds > int64(relayReceiptMaxPeriod.Seconds()):
		n.sendRelayError(s, "zeitraum unplausibel")
		return
	case r.FinishedAt.After(time.Now().Add(5 * time.Minute)):
		n.sendRelayError(s, "abschlusszeitpunkt unplausibel")
		return
	case r.Circuits < 0:
		n.sendRelayError(s, "zahl der verbindungen unplausibel")
		return
	}
	// Der Zeitraum muss zu einem eigenen Dienst passen: Das Netz ist im
	// subtask_id genannt, und der Beginn liegt innerhalb der Zeit, in der wir
	// diesem Kunden gegenüber reserviert haben.
	net, startStr, ok := splitRelaySubtask(r.SubtaskID)
	if !ok || net != n.opts.NetworkID {
		n.sendRelayError(s, "fremdes netz")
		return
	}
	start, err := time.Parse(time.RFC3339Nano, startStr)
	if err != nil || start.After(time.Now()) || r.FinishedAt.Before(start) {
		n.sendRelayError(s, "zeitraum ungültig")
		return
	}
	// Der Beginn muss in die Dienstzeit fallen: Die Zeit zählt das Relay,
	// nicht der Kunde.
	if !n.servedRelayFor(from, start) {
		n.sendRelayError(s, "keine reservierung in diesem zeitraum")
		return
	}
	if err := r.SignAsProvider(n.id); err != nil {
		n.sendRelayError(s, "gegenzeichnen fehlgeschlagen")
		return
	}
	if n.opts.Receipts != nil {
		if err := n.opts.Receipts.Add(r); err != nil {
			n.sendRelayError(s, "quittung nicht gespeichert")
			return
		}
	}
	respEnv, err := protocol.Seal(n.id, protocol.TaskReceipt, r.TaskID, defaultTaskTTL, relayReceiptResponse{Receipt: &r})
	if err != nil {
		n.sendRelayError(s, "antwort nicht signierbar")
		return
	}
	if err := writeMsg(s, respEnv); err != nil {
		slog.Warn("relay-quittung antwort nicht gesendet", "client", from, "err", err)
		return
	}
	slog.Info("relay-quittung gegengezeichnet", "client", from, "sekunden", r.RelaySeconds, "verbindungen", r.Circuits, "dauer_ms", r.DurationMs)
}

// sendRelayError: Ablehnung mit Grund, damit der Client nicht im Unklaren
// bleibt (spec/protocol-v0.1.md § 4.4).
func (n *Node) sendRelayError(s network.Stream, reason string) {
	env, err := protocol.Seal(n.id, protocol.TaskReceipt, receipt.KindRelay, defaultTaskTTL, relayReceiptResponse{Error: reason})
	if err != nil {
		return
	}
	_ = writeMsg(s, env)
}

// splitRelaySubtask: zerlegt subtask_id in Netz und Beginn des Zeitraums.
func splitRelaySubtask(sub string) (net, start string, ok bool) {
	for i := 0; i < len(sub); i++ {
		if sub[i] == '/' {
			return sub[:i], sub[i+1:], sub[:i] != "" && i+1 < len(sub)
		}
	}
	return "", "", false
}

// relayReceiptLoop: der Client schickt etwa stündlich und beim Aufgeben eine
// Quittung über die vergangene Zeit (spec/credit.md § 6.2.3). Das Schließen
// des Knoten ruft die Abschlussquittung selbst auf, damit sie vor dem
// Trennen der Verbindung hinausgeht; der Loop tut es nur, wenn er den
// Abbruch zuerst bemerkt.
func (n *Node) relayReceiptLoop(ctx context.Context) {
	t := time.NewTicker(relayReceiptInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			n.closeRelayReceiptsOnce()
			return
		case <-t.C:
			n.sendRelayReceipts(ctx)
		}
	}
}

// sendRelayReceipts: Quittungen für alle belegten Plätze.
func (n *Node) sendRelayReceipts(ctx context.Context) {
	if n.private || n.RelayService() {
		return
	}
	n.relayReceiptMu.Lock()
	accounts := make([]*relayAccount, 0, len(n.relayAccounts))
	for p, a := range n.relayAccounts {
		if n.hasReservation(p) {
			accounts = append(accounts, a)
		}
	}
	n.relayReceiptMu.Unlock()
	for _, a := range accounts {
		if err := n.sendRelayReceipt(ctx, a.relay, a); err != nil {
			slog.Debug("relay-quittung nicht gesendet", "relay", a.relay, "err", err)
		}
	}
}

// closeRelayReceipts: beim Aufgeben noch eine Quittung über die Restzeit.
// closeRelayReceiptsOnce: die Abschlussquittungen höchstens einmal.
func (n *Node) closeRelayReceiptsOnce() {
	if n.closedRelayReceipts.Swap(true) {
		return
	}
	n.closeRelayReceipts()
}

func (n *Node) closeRelayReceipts() {
	if n.private || n.RelayService() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n.relayReceiptMu.Lock()
	accounts := make([]*relayAccount, 0, len(n.relayAccounts))
	for p, a := range n.relayAccounts {
		if n.hasReservation(p) {
			accounts = append(accounts, a)
		}
	}
	n.relayReceiptMu.Unlock()
	for _, a := range accounts {
		if err := n.sendRelayReceipt(ctx, a.relay, a); err != nil {
			slog.Debug("abschlussquittung nicht gesendet", "relay", a.relay, "err", err)
		}
	}
}

// hasReservation: hält der Knoten gerade einen Platz bei p?
func (n *Node) hasReservation(p peer.ID) bool {
	n.resvMu.Lock()
	defer n.resvMu.Unlock()
	_, ok := n.resv[p]
	return ok
}

// relayAccountOf: die Zählung zu einem Relay, wenn vorhanden.
func (n *Node) relayAccountOf(p peer.ID) *relayAccount {
	n.relayReceiptMu.Lock()
	defer n.relayReceiptMu.Unlock()
	return n.relayAccounts[p]
}

// servedRelayFor: diente der Knoten p gegenüber in dem Zeitraum als Relay,
// den die Quittung nennt? Der Beginn muss in die Zeit fallen, in der wir p
// einen Platz gaben, und darf nicht länger als zwei Quittungszeiträume
// zurückliegen.
func (n *Node) servedRelayFor(p peer.ID, start time.Time) bool {
	n.relayServedMu.Lock()
	since, last := n.relayServed[p], n.relayLastSeen[p]
	n.relayServedMu.Unlock()
	if since.IsZero() {
		return false
	}
	if start.Before(since.Add(-relayReceiptMaxAge)) || start.After(time.Now()) {
		return false
	}
	if !last.IsZero() && start.After(last.Add(relayReceiptMaxAge)) {
		return false
	}
	return true
}

// observeReserve: ein Kunde hat bei uns reserviert. Ab jetzt zählen seine
// Zeit und seine vermittelten Verbindungen; das Konto überlebt das Ende der
// Reservierung, damit die Quittung auch nach dem Ablauf gezählt wird.
func (n *Node) observeReserve(p peer.ID) {
	n.markRelayServed(p)
	n.relayReceiptMu.Lock()
	defer n.relayReceiptMu.Unlock()
	if _, ok := n.relayAccounts[p]; !ok {
		a := newRelayAccount(p)
		a.begin()
		n.relayAccounts[p] = a
	}
}

// servedAccountOf: die Zählung, die wir für einen Kunden führen – also die
// Zeit und die vermittelten Verbindungen, die dieser Kunde bei uns hatte.
// Ein solches Konto entsteht mit der Reservierung des Kunden und bleibt über
// ihr Ende hinaus bestehen.
func (n *Node) servedAccountOf(p peer.ID) *relayAccount {
	n.relayServedMu.Lock()
	_, served := n.relayServed[p]
	n.relayServedMu.Unlock()
	if !served {
		return nil
	}
	n.relayReceiptMu.Lock()
	defer n.relayReceiptMu.Unlock()
	return n.relayAccounts[p]
}

// markRelayServed: wir haben einem Peer gegenüber als Relay gedient.
func (n *Node) markRelayServed(p peer.ID) {
	n.relayServedMu.Lock()
	defer n.relayServedMu.Unlock()
	if n.relayServed == nil {
		n.relayServed = make(map[peer.ID]time.Time)
	}
	if n.relayLastSeen == nil {
		n.relayLastSeen = make(map[peer.ID]time.Time)
	}
	// Der Beginn bleibt der erste Kontakt; ein neuer Platz desselben Kunden
	// verlängert die Dienstzeit, ohne ihren Anfang zu verschieben.
	if _, ok := n.relayServed[p]; !ok {
		n.relayServed[p] = time.Now()
	}
	n.relayLastSeen[p] = time.Now()
}
