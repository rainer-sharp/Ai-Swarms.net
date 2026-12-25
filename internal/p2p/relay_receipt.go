// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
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
// (spec/protocol-v0.1.md § 4.4), nicht die task_id: Die wählt der
// Auftraggeber selbst.

const (
	// relayReceiptInterval: So oft schickt der Client eine Quittung.
	relayReceiptInterval = time.Hour
	// relayReceiptMaxPeriod: Eine Quittung deckt höchstens zwei Stunden ab.
	relayReceiptMaxPeriod = 2 * time.Hour
	// relayReceiptMinPeriod: Unter so viel Zeit lohnt keine Quittung.
	relayReceiptMinPeriod = time.Minute
	// relayReceiptSkew: Spielraum für abweichende Uhren.
	relayReceiptSkew = 5 * time.Minute
	// relayReceiptTimeout: für einen Austausch mit dem Relay.
	relayReceiptTimeout = 10 * time.Second
	// maxRelayClients: so viele Kunden merkt sich ein Relay höchstens. Einen
	// Eintrag bekommt nur, wem es einen Platz gab.
	maxRelayClients = 1024
)

// errNothingDue: Es gibt (noch) keine Zeit zu quittieren.
var errNothingDue = errors.New("keine zeit zu quittieren")

// relayReceiptPayload: Nachricht des Clients (spec/protocol-v0.1.md § 4.4).
type relayReceiptPayload struct {
	Receipt receipt.Receipt `json:"receipt"`
}

// relayReceiptResponse: Antwort des Relays: gegengezeichnet oder abgelehnt.
type relayReceiptResponse struct {
	Receipt *receipt.Receipt `json:"receipt,omitempty"`
	Error   string           `json:"error,omitempty"`
}

// relayTime: die Uhr der Relay-Quittungen. Tests stellen sie vor, um
// Stunden zu überspringen.
func (n *Node) relayTime() time.Time {
	return time.Now().Add(time.Duration(n.relayClock.Load()))
}

// relayReceipts: Quittungen gibt es nur im offenen Netz und mit Speicher.
func (n *Node) relayReceipts() bool { return !n.private && n.opts.Receipts != nil }

// ---- Client ----

// relayAccount zählt beim Client die Zeit eines Platzes. Es lebt so lange wie
// der ununterbrochene Platz: Verlängern lässt die Zählung laufen, mit einer
// Trennung verfällt das Konto (relayDisconnected).
type relayAccount struct {
	relay peer.ID

	mu    sync.Mutex
	start time.Time        // Beginn der noch nicht quittierten Zeit
	until time.Time        // bis dahin gilt der Platz
	open  *receipt.Receipt // geschickt, aber noch ohne Gegenzeichnung
}

// relayHeld: Der Platz bei p besteht ab jetzt für ttl.
func (n *Node) relayHeld(p peer.ID, ttl time.Duration) {
	if !n.relayReceipts() {
		return
	}
	now := n.relayTime()
	n.relayAccountsMu.Lock()
	a := n.relayAccounts[p]
	if a == nil {
		a = &relayAccount{relay: p}
		n.relayAccounts[p] = a
	}
	n.relayAccountsMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if now.After(a.until) { // neu oder zwischendurch abgelaufen
		a.start, a.open = relayStamp(now), nil
	}
	a.until = now.Add(ttl)
}

// relayStamp: ohne monotone Uhr, damit eine Zeit auf beiden Seiten gleich ist.
func relayStamp(t time.Time) time.Time { return t.Round(0).UTC() }

// next liefert die nächste Quittung. Eine offene wird unverändert
// wiederholt: Hat das Relay sie schon gebucht und nur die Antwort ging
// verloren, erkennt es sie wieder, und beide Seiten buchen dasselbe.
func (a *relayAccount) next(n *Node) (receipt.Receipt, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.open != nil {
		return *a.open, nil
	}
	end := n.relayTime()
	if end.After(a.until) {
		end = a.until
	}
	period := min(end.Sub(a.start), relayReceiptMaxPeriod).Truncate(time.Second)
	if period < relayReceiptMinPeriod {
		return receipt.Receipt{}, errNothingDue
	}
	r := receipt.Receipt{
		TaskID:       receipt.KindRelay,
		SubtaskID:    n.opts.NetworkID + "/" + a.start.Format(time.RFC3339Nano),
		Coordinator:  n.host.ID().String(),
		Provider:     a.relay.String(),
		Status:       protocol.StatusOK,
		FinishedAt:   a.start.Add(period),
		DurationMs:   period.Milliseconds(),
		Kind:         receipt.KindRelay,
		RelaySeconds: int64(period.Seconds()),
		// Circuits bleibt 0: Der Client zählt vermittelte Verbindungen noch
		// nicht; weniger als das Relay darf er angeben (§ 6.2, Regel 4).
	}
	if err := r.SignAsCoordinator(n.id); err != nil {
		return receipt.Receipt{}, err
	}
	a.open = &r
	return r, nil
}

// settle: r ist erledigt; die nächste Quittung beginnt bei start.
func (a *relayAccount) settle(r receipt.Receipt, start time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.open != nil && a.open.SubtaskID == r.SubtaskID {
		a.start, a.open = relayStamp(start), nil
	}
}

// sendRelayReceipt schickt die nächste Quittung und bucht sie, wenn das Relay
// gegenzeichnet. Kommt keine Antwort, bleibt sie offen und wird wiederholt.
// Lehnt das Relay ab, verfällt ihre Zeit: Es kennt den Zeitraum nicht (etwa
// nach einem Neustart), und jede Wiederholung scheiterte genauso.
func (n *Node) sendRelayReceipt(ctx context.Context, a *relayAccount) error {
	r, err := a.next(n)
	if err != nil {
		return err
	}
	resp, err := n.exchangeRelayReceipt(ctx, a.relay, r)
	if err != nil {
		return fmt.Errorf("relay-quittung: %w", err)
	}
	if resp.Error != "" {
		a.settle(r, n.relayTime())
		return fmt.Errorf("relay lehnt ab: %q", resp.Error)
	}
	if resp.Receipt == nil {
		return errors.New("relay-quittung: antwort ohne quittung")
	}
	// Vom Relay zählt nur seine Signatur, und zwar unter der eigenen Quittung.
	r.ProviderSig = resp.Receipt.ProviderSig
	if err := n.opts.Receipts.Add(r); err != nil {
		return fmt.Errorf("relay-quittung nicht gespeichert: %w", err)
	}
	a.settle(r, r.FinishedAt)
	slog.Info("relay-quittung bestätigt", "relay", a.relay, "sekunden", r.RelaySeconds)
	return nil
}

// exchangeRelayReceipt schickt r an das Relay und liest seine Antwort.
func (n *Node) exchangeRelayReceipt(ctx context.Context, relayID peer.ID, r receipt.Receipt) (resp relayReceiptResponse, err error) {
	ctx, cancel := context.WithTimeout(ctx, relayReceiptTimeout)
	defer cancel()
	s, err := n.host.NewStream(ctx, relayID, lp2pproto.ID(protocol.ProtoRelayReceipt))
	if err != nil {
		return resp, err
	}
	defer func() {
		if err != nil {
			_ = s.Reset()
			return
		}
		_ = s.Close()
	}()
	_ = s.SetDeadline(time.Now().Add(relayReceiptTimeout))
	env, err := protocol.Seal(n.id, protocol.TaskReceipt, r.TaskID, defaultTaskTTL, relayReceiptPayload{Receipt: r})
	if err != nil {
		return resp, err
	}
	if err := writeMsg(s, env); err != nil {
		return resp, err
	}
	if env, err = readMsg(bufio.NewReader(s)); err != nil {
		return resp, err
	}
	if err := env.Verify(time.Now(), n.replay); err != nil {
		return resp, err
	}
	if env.Sender != relayID.String() {
		return resp, errors.New("antwort nicht vom relay")
	}
	return resp, env.Decode(&resp)
}

// relayReceiptLoop: Der Client schickt etwa stündlich eine Quittung und beim
// Beenden eine letzte. Meist ist Close schneller, solange die Verbindung noch
// steht.
func (n *Node) relayReceiptLoop(ctx context.Context) {
	t := time.NewTicker(relayReceiptInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			n.closeRelayReceipts()
			return
		case <-t.C:
			n.sendRelayReceipts(ctx)
		}
	}
}

// sendRelayReceipts quittiert allen Relays die offene Zeit. Nach einem
// Ausfall stehen mehrere Zeiträume an; je Aufruf gehen höchstens drei hinaus.
func (n *Node) sendRelayReceipts(ctx context.Context) {
	n.relayAccountsMu.Lock()
	accounts := make([]*relayAccount, 0, len(n.relayAccounts))
	for _, a := range n.relayAccounts {
		accounts = append(accounts, a)
	}
	n.relayAccountsMu.Unlock()
	for _, a := range accounts {
		for range 3 {
			err := n.sendRelayReceipt(ctx, a)
			if err == nil {
				continue
			}
			if !errors.Is(err, errNothingDue) {
				slog.Info("relay-quittung nicht bestätigt", "relay", a.relay, "err", err)
			}
			break
		}
	}
}

// closeRelayReceipts: die Abschlussquittungen, höchstens einmal.
func (n *Node) closeRelayReceipts() {
	if n.relayReceiptsClosed.Swap(true) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n.sendRelayReceipts(ctx)
}

// relayDisconnected: Zu p besteht keine direkte Verbindung mehr. Damit sind
// Plätze in beiden Richtungen weg: circuitv2 löscht sie bei der Trennung.
func (n *Node) relayDisconnected(p peer.ID) {
	if n.host.Network().Connectedness(p) == network.Connected {
		return
	}
	n.resvMu.Lock()
	_, held := n.resv[p]
	delete(n.resv, p)
	n.resvMu.Unlock()
	if held {
		n.host.ConnManager().Unprotect(p, "relay")
	}
	n.relayAccountsMu.Lock()
	delete(n.relayAccounts, p)
	n.relayAccountsMu.Unlock()

	now := n.relayTime()
	n.relayClientsMu.Lock()
	defer n.relayClientsMu.Unlock()
	if c := n.relayClients[p]; c != nil && c.until.After(now) {
		c.until = now
	}
}

// ---- Relay ----

// relayClient: was das Relay über einen Kunden selbst beobachtet hat.
type relayClient struct {
	since    time.Time        // Beginn des ununterbrochenen Platzes
	until    time.Time        // sein Ablauf oder die Trennung
	acked    time.Time        // bis dahin ist quittiert
	last     *receipt.Receipt // zuletzt gegengezeichnet, für Wiederholungen
	circuits int              // vermittelt und noch nicht quittiert
}

// relayGranted: Der Dienst gab p einen Platz bis expire oder verlängerte ihn.
func (n *Node) relayGranted(p peer.ID, expire time.Time) {
	now := n.relayTime()
	n.relayClientsMu.Lock()
	defer n.relayClientsMu.Unlock()
	c := n.relayClients[p]
	if c == nil {
		if len(n.relayClients) >= maxRelayClients {
			n.evictRelayClient()
		}
		c = &relayClient{}
		n.relayClients[p] = c
	}
	if !now.Before(c.until) { // neu, abgelaufen oder getrennt
		c.since, c.circuits = now, 0
	}
	c.until = now.Add(time.Until(expire))
}

// evictRelayClient entfernt den Kunden, dessen Platz am längsten vorbei ist.
func (n *Node) evictRelayClient() {
	var oldest peer.ID
	var at time.Time
	for p, c := range n.relayClients {
		if oldest == "" || c.until.Before(at) {
			oldest, at = p, c.until
		}
	}
	delete(n.relayClients, oldest)
}

// relayCircuit: Der Dienst vermittelte eine Verbindung zum Kunden p.
func (n *Node) relayCircuit(p peer.ID) {
	n.relayClientsMu.Lock()
	defer n.relayClientsMu.Unlock()
	if c := n.relayClients[p]; c != nil {
		c.circuits++
	}
}

// handleRelayReceipt: Das Relay zeichnet eine Quittung gegen oder nennt den
// Grund der Ablehnung.
func (n *Node) handleRelayReceipt(s network.Stream) {
	defer s.Close()
	_ = s.SetDeadline(time.Now().Add(relayReceiptTimeout))
	from := s.Conn().RemotePeer()
	var resp relayReceiptResponse
	r, err := n.acceptRelayReceipt(s, from)
	if err != nil {
		slog.Debug("relay-quittung abgelehnt", "client", from, "grund", err)
		resp.Error = err.Error()
	} else {
		resp.Receipt = &r
	}
	env, err := protocol.Seal(n.id, protocol.TaskReceipt, receipt.KindRelay, defaultTaskTTL, resp)
	if err != nil {
		_ = s.Reset()
		return
	}
	if err := writeMsg(s, env); err != nil {
		slog.Debug("antwort auf relay-quittung nicht gesendet", "client", from, "err", err)
	}
}

func (n *Node) acceptRelayReceipt(s network.Stream, from peer.ID) (receipt.Receipt, error) {
	var none receipt.Receipt
	if !n.relayReceiptLimit.allow(from, time.Now()) {
		return none, errors.New("ratenlimit überschritten")
	}
	env, err := readMsg(bufio.NewReader(s))
	if err != nil {
		return none, errors.New("nachricht nicht lesbar")
	}
	if err := env.Verify(time.Now(), n.replay); err != nil || env.Sender != from.String() {
		return none, errors.New("nachricht ungültig")
	}
	var payload relayReceiptPayload
	if env.Type != protocol.TaskReceipt || env.Decode(&payload) != nil {
		return none, errors.New("payload ungültig")
	}
	r := payload.Receipt
	start, err := n.checkRelayReceipt(r, from)
	if err != nil {
		return none, err
	}
	return n.countersignRelay(r, from, start)
}

// checkRelayReceipt prüft, was die Quittung für sich allein hergibt, und
// liefert den Beginn ihres Zeitraums.
func (n *Node) checkRelayReceipt(r receipt.Receipt, from peer.ID) (time.Time, error) {
	netID, startStr, _ := strings.Cut(r.SubtaskID, "/")
	start, err := time.Parse(time.RFC3339Nano, startStr)
	period := time.Duration(r.RelaySeconds) * time.Second
	switch {
	case !r.Relay() || r.TaskID != receipt.KindRelay:
		return start, errors.New("keine relay-quittung")
	case r.Provider != n.host.ID().String():
		return start, errors.New("nicht für dieses relay")
	case r.Coordinator != from.String():
		return start, errors.New("koordinator ist nicht der absender")
	case r.Status != protocol.StatusOK:
		return start, errors.New("status nicht ok")
	case r.PromptTokens != 0 || r.CompletionTokens != 0 || r.ResultDigest != "":
		return start, errors.New("tokens oder digest in einer relay-quittung")
	case netID != n.opts.NetworkID:
		return start, errors.New("fremdes netz")
	case err != nil:
		return start, errors.New("beginn des zeitraums ungültig")
	case r.RelaySeconds <= 0 || r.RelaySeconds > int64(relayReceiptMaxPeriod/time.Second):
		return start, errors.New("dauer unplausibel")
	case r.DurationMs != period.Milliseconds() || (r.FinishedAt.Sub(start)-period).Abs() > time.Second:
		return start, errors.New("dauer passt nicht zum zeitraum")
	case r.Circuits < 0:
		return start, errors.New("zahl der verbindungen unplausibel")
	}
	return start, nil
}

// countersignRelay vergleicht den Zeitraum mit der eigenen Beobachtung,
// zeichnet gegen und bucht. Die Sperre gilt für alles zusammen, sonst ließe
// sich derselbe Zeitraum gleichzeitig zweimal quittieren.
func (n *Node) countersignRelay(r receipt.Receipt, from peer.ID, start time.Time) (receipt.Receipt, error) {
	var none receipt.Receipt
	n.relayClientsMu.Lock()
	defer n.relayClientsMu.Unlock()
	c := n.relayClients[from]
	if c == nil {
		return none, errors.New("keine reservierung in diesem zeitraum")
	}
	if c.last != nil && len(r.CoordinatorSig) > 0 && bytes.Equal(c.last.CoordinatorSig, r.CoordinatorSig) {
		return *c.last, nil // schon gebucht, nur die Antwort ging verloren
	}
	end := n.relayTime()
	if end.After(c.until) {
		end = c.until
	}
	switch {
	case start.Before(c.since.Add(-relayReceiptSkew)) || r.FinishedAt.After(end.Add(relayReceiptSkew)):
		return none, errors.New("keine reservierung in diesem zeitraum")
	case start.Before(c.acked):
		return none, errors.New("zeitraum schon quittiert")
	case r.Circuits > c.circuits:
		return none, errors.New("mehr verbindungen als vermittelt")
	}
	if err := r.SignAsProvider(n.id); err != nil {
		return none, errors.New("gegenzeichnen fehlgeschlagen")
	}
	if err := n.opts.Receipts.Add(r); err != nil { // prüft beide Signaturen
		slog.Warn("relay-quittung nicht gespeichert", "client", from, "err", err)
		return none, errors.New("quittung nicht gespeichert")
	}
	c.acked, c.last = r.FinishedAt, &r
	c.circuits -= r.Circuits
	slog.Info("relay-quittung gegengezeichnet", "client", from, "sekunden", r.RelaySeconds, "verbindungen", r.Circuits)
	return r, nil
}
