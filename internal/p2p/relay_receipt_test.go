// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"bufio"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// rpctx: Kontext für einen Relay-Quittungs-Test.
func rpctx(t *testing.T) context.Context {
	t.Helper()
	ctx, c := context.WithCancel(context.Background())
	t.Cleanup(c)
	return ctx
}

// relayTestNode: Knoten, der das Relay ausdrücklich anbietet.
func relayTestNode(t *testing.T, ctx context.Context) *Node {
	return newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOn })
}

// rawRelayReceipt: schickt eine beliebige Quittung an das Relay; nil bei
// Verbindungsabbruch.
func rawRelayReceipt(t *testing.T, ctx context.Context, c, rel *Node, mod func(*receipt.Receipt)) *relayReceiptResponse {
	t.Helper()
	r := receipt.Receipt{
		TaskID:       receipt.KindRelay,
		SubtaskID:    "test/x",
		Coordinator:  c.ID().String(),
		Provider:     rel.ID().String(),
		Status:       protocol.StatusOK,
		FinishedAt:   time.Now().UTC(),
		Kind:         receipt.KindRelay,
		RelaySeconds: 3600,
		DurationMs:   3600 * 1000,
	}
	if mod != nil {
		mod(&r)
	}
	if r.Kind == receipt.KindRelay && r.RelaySeconds > 0 && r.SubtaskID != "test/x" {
		// Der Abschluss folgt dem Beginn: Die Quittung zählt den Zeitraum
		// zwischen beiden, also muss er zur Dauer passen.
		if _, startStr, ok := splitRelaySubtask(r.SubtaskID); ok {
			if st, err := time.Parse(time.RFC3339Nano, startStr); err == nil {
				r.FinishedAt = st.Add(time.Duration(r.RelaySeconds) * time.Second).UTC()
			}
		}
	}
	if r.Coordinator == c.ID().String() {
		if err := r.SignAsCoordinator(c.id); err != nil {
			t.Fatal(err)
		}
	}
	// Bei geändertem Koordinator stammt die Quittung nicht vom Absender; die
	// Signatur fehlt und die Prüfung auf der Relay-Sei lehnt sie ab.
	s, err := c.host.NewStream(ctx, rel.ID(), lp2pproto.ID(protocol.ProtoRelayReceipt))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_ = s.SetDeadline(time.Now().Add(5 * time.Second))
	env, err := protocol.Seal(c.id, protocol.TaskReceipt, r.TaskID, time.Minute, relayReceiptPayload{Receipt: r})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMsg(s, env); err != nil {
		t.Fatal(err)
	}
	e, err := readMsg(bufio.NewReader(s))
	if err != nil {
		t.Logf("raw: antwort nicht gelesen: %v", err)
		return nil
	}
	var resp relayReceiptResponse
	if err := e.Decode(&resp); err != nil {
		return nil
	}
	return &resp
}

// signedResp: enthält die Antwort eine beidseitig gültige Quittung?
func signedResp(r *relayReceiptResponse) bool {
	return r != nil && r.Receipt != nil && r.Receipt.Verify() == nil && r.Receipt.Relay()
}

// reserveVia: Client holt sich einen Platz beim Relay und wartet darauf.
func reserveVia(t *testing.T, ctx context.Context, c, rel *Node) {
	t.Helper()
	connect(t, ctx, c, rel)
	waitFor(t, func() bool { return len(c.Reservations()) == 1 })
}

// TestRelayReceipt: Der Client schickt eine Quittung über die Reservierungs-
// zeit; beide Seiten speichern sie, und der Kredit wirkt in beide Richtungen.
func TestRelayReceipt(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	a := c.relayAccountOf(rel.ID())
	if a == nil {
		t.Fatal("kein konto für das relay")
	}
	a.mu.Lock()
	a.start = time.Now().Add(-2 * time.Hour)
	a.mu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err != nil {
		t.Fatal(err)
	}
	if rel.opts.Receipts.Count() != 1 {
		t.Errorf("relay speichert %d quittungen, erwartet 1", rel.opts.Receipts.Count())
	}
	if c.opts.Receipts.Count() != 1 {
		t.Errorf("client speichert %d quittungen, erwartet 1", c.opts.Receipts.Count())
	}
	// Beide Seiten speichern dieselbe beidseitig signierte Quittung.
	saved := rel.opts.Receipts.All()[0]
	if !saved.Relay() || saved.RelaySeconds < 7100 || saved.Coordinator != c.ID().String() || saved.Provider != rel.ID().String() {
		t.Errorf("gespeicherte quittung: %+v", saved)
	}
	if c.opts.Receipts.All()[0].ProviderSig == nil || rel.opts.Receipts.All()[0].CoordinatorSig == nil {
		t.Error("fehlende gegenzeichnung")
	}
}

// TestRelayReceiptKredit: Die gegengezeichnete Quittung bringt dem Relay beim
// Client Kredit und dem Client beim Relay Kredit (spec/credit.md § 6.2).
func TestRelayReceiptKredit(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	a := c.relayAccountOf(rel.ID())
	a.mu.Lock()
	a.start = time.Now().Add(-2 * time.Hour)
	a.mu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err != nil {
		t.Fatal(err)
	}
	params := credit.Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}
	given := credit.Accounts(rel.opts.Receipts.All(), rel.ID().String(), time.Now(), params, nil)
	received := credit.Accounts(c.opts.Receipts.All(), c.ID().String(), time.Now(), params, nil)
	if len(given) != 1 || given[0].Given < 0.08 {
		t.Errorf("relay-buchung: %+v, erwartetGiven ≈ 2/24", given)
	}
	if len(received) != 1 || received[0].Received <= 0 {
		t.Errorf("client-buchung: %+v, erwartet Received > 0", received)
	}
}

// TestRelayReceiptUnits: credit.Units erkennt Relay-Quittungen am Feld kind.
func TestRelayReceiptUnits(t *testing.T) {
	tests := []struct {
		seconds  int64
		circuits int
		want     float64
	}{
		{86400, 0, 1.0},     // ein Tag
		{43200, 0, 0.5},     // halber Tag
		{3600, 0, 1.0 / 24}, // eine Stunde
		{60, 0, 1.0 / 1440}, // eine Minute
		{3600, 5, 1.0/24 + 0.05},
	}
	for _, tt := range tests {
		got := credit.Units(receipt.Receipt{Kind: receipt.KindRelay, Status: protocol.StatusOK, RelaySeconds: tt.seconds, Circuits: tt.circuits})
		if got < tt.want-1e-12 || got > tt.want+1e-12 {
			t.Errorf("units(%d sekunden, %d verbindungen) = %v, erwartet %v", tt.seconds, tt.circuits, got, tt.want)
		}
	}
	// Eine Aufgabequittung mit task_id "relay" zählt als Arbeit, nicht als Zeit.
	if u := credit.Units(receipt.Receipt{TaskID: "relay", Status: protocol.StatusOK, DurationMs: 7200 * 1000, CompletionTokens: 1000}); u != 1.0 {
		t.Errorf("aufgabequittung mit task_id relay: %v statt 1", u)
	}
	// Ohne kind zählt die Zeit nicht, auch nicht mit relay als task_id.
	if u := credit.Units(receipt.Receipt{TaskID: "relay", Status: protocol.StatusOK, DurationMs: 7200 * 1000}); u != 0 {
		t.Errorf("quittung ohne kind: %v statt 0", u)
	}
}

// TestRelayReceiptValidation: Das Relay lehnt alles ab, was nicht zu einem
// eigenen Dienst passt – auch die Vorab-Quittung eines Dritten.
func TestRelayReceiptValidation(t *testing.T) {
	ctx := rpctx(t)
	rel, c, d := relayTestNode(t, ctx), newTestNode(t, ctx, nil), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	// Der Kunde ist dem Relay bekannt.
	rel.markRelayServed(c.ID())

	future := func(r *receipt.Receipt) { r.FinishedAt = time.Now().AddDate(5, 0, 0).UTC() }
	negative := func(r *receipt.Receipt) { r.DurationMs, r.RelaySeconds = -1, -1 }
	tenYears := func(r *receipt.Receipt) { r.DurationMs, r.RelaySeconds = 10*365*86400*1000, 10*365*86400 }
	sixDays := func(r *receipt.Receipt) { r.DurationMs, r.RelaySeconds = 6*86400*1000, 6*86400 }
	tokens := func(r *receipt.Receipt) { r.CompletionTokens = 1e9 }
	kindMissing := func(r *receipt.Receipt) { r.Kind = "" }
	otherNet := func(r *receipt.Receipt) { r.SubtaskID = "anderes/x" }
	failed := func(r *receipt.Receipt) { r.Status = protocol.StatusFailed }

	for name, mod := range map[string]func(*receipt.Receipt){
		"zukunft":            future,
		"negative dauer":     negative,
		"10 jahre":           tenYears,
		"6 tage":             sixDays,
		"dauer 0":            func(r *receipt.Receipt) { r.DurationMs, r.RelaySeconds = 0, 0 },
		"tokens":             tokens,
		"digest":             func(r *receipt.Receipt) { r.ResultDigest = "x" },
		"ohne kind":          kindMissing,
		"fremdes netz":       otherNet,
		"status failed":      failed,
		"fremder absender":   func(r *receipt.Receipt) { r.Coordinator = d.ID().String() },
		"fremdes relay":      func(r *receipt.Receipt) { r.Provider = d.ID().String() },
		"keine reservierung": func(r *receipt.Receipt) { r.Coordinator = d.ID().String() },
	} {
		name, mod := name, mod
		resp := rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) { r.SubtaskID = "test/" + name; mod(r) })
		if resp == nil {
			t.Errorf("%s: keine antwort", name)
			continue
		}
		if signedResp(resp) {
			t.Errorf("%s: gegengezeichnet", name)
		}
		if resp.Error == "" {
			t.Errorf("%s: ablehnung ohne grund", name)
		}
	}
	// Die gültige Quittung des Kunden dagegen wird angenommen.
	rel.relayReceiptLimit = newRateLimiter(1000, 0)
	start := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	resp := rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) {
		r.SubtaskID = "test/" + start
		r.FinishedAt = time.Now().UTC()
		r.RelaySeconds = 3600
		r.DurationMs = 3600 * 1000
	})
	if resp != nil && resp.Error != "" {
		t.Logf("gueltige quittung: %s", resp.Error)
	}
	if !signedResp(resp) {
		t.Error("gueltige quittung abgelehnt")
	}
	if rel.opts.Receipts.Count() != 1 {
		t.Errorf("gespeichert %d, erwartet 1", rel.opts.Receipts.Count())
	}
}

// TestRelayReceiptUmgehung: Ein Auftraggeber darf seine Arbeit nicht dadurch
// entwerten, dass er vorab eine Relay-Quittung mit der task_id seines Auftrags
// gegenzeichnen lässt (Review-Punkt 1).
func TestRelayReceiptUmgehung(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	// Vorab: Quittung mit der task_id eines echten Auftrags, Dauer 0.
	if signedResp(rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) {
		r.TaskID, r.SubtaskID, r.RelaySeconds, r.DurationMs = "t-s1", "s1", 0, 0
	})) {
		t.Error("vorab-quittung mit task_id des auftrags gegengezeichnet")
	}
	// Und mit kind="relay", aber ohne je einen Platz gehabt zu haben.
	if signedResp(rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) {
		r.SubtaskID = "test/ohneplatz"
		r.Coordinator = c.ID().String()
		r.Provider = c.ID().String()
	})) {
		t.Error("quittung ohne eigene reservierung gegengezeichnet")
	}
}

// TestRelayReceiptOhneReservierung: Ein Fremder ohne je dagewesen zu sein,
// bekommt keine Gegenzeichnung, auch von einem Knoten ohne Relay-Dienst.
func TestRelayReceiptOhneReservierung(t *testing.T) {
	ctx := rpctx(t)
	noRelay, c := newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOff }), newTestNode(t, ctx, nil)
	connect(t, ctx, c, noRelay)
	if signedResp(rawRelayReceipt(t, ctx, c, noRelay, nil)) {
		t.Error("knoten ohne relay-dienst zeichnet gegen")
	}
	rel := relayTestNode(t, ctx)
	connect(t, ctx, c, rel)
	if signedResp(rawRelayReceipt(t, ctx, c, rel, nil)) {
		t.Error("fremder ohne reservierung bekommt gegenzeichnung")
	}
}

// TestRelayReceiptZweiClients: Zwei Kunden in derselben Sekunde collide nicht
// im Speicher (der Client steht im Schlüssel über den Koordinaten).
func TestRelayReceiptZweiClients(t *testing.T) {
	ctx := rpctx(t)
	rel, c, d := relayTestNode(t, ctx), newTestNode(t, ctx, nil), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	reserveVia(t, ctx, d, rel)
	start := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	a := rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) { r.SubtaskID = "test/" + start })
	b := rawRelayReceipt(t, ctx, d, rel, func(r *receipt.Receipt) { r.SubtaskID = "test/" + start })
	if !signedResp(a) || !signedResp(b) {
		t.Fatalf("quittungen nicht bestätigt: %v %v", a, b)
	}
	if rel.opts.Receipts.Count() != 2 {
		t.Errorf("gespeichert %d, erwartet 2", rel.opts.Receipts.Count())
	}
}

// TestRelayReceiptZeiten: Die Zählung beginnt mit der Reservierung, eine
// Lücke zählt nicht mit, und nach einer Ablehnung folgt eine Pause statt
// einer Dauerschleife.
func TestRelayReceiptZeiten(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	a := c.relayAccountOf(rel.ID())
	if s := a.elapsed(); s > 60 {
		t.Errorf("konto beginnt mit %.0f s alter zeit", s)
	}
	// Der Platz geht verloren und kommt wieder: die Lücke zählt nicht.
	a.mu.Lock()
	a.start = time.Now().Add(-10 * time.Hour)
	a.mu.Unlock()
	c.resvMu.Lock()
	delete(c.resv, rel.ID())
	c.resvMu.Unlock()
	c.refreshReservations(ctx)
	waitFor(t, func() bool { return len(c.Reservations()) == 1 })
	if s := c.relayAccountOf(rel.ID()).elapsed(); s > 60 {
		t.Errorf("neue reservierung beginnt mit %.0f s alter zeit", s)
	}
}

// TestRelayReceiptFehlschlag: Scheitert der Versand, bleibt die gezählte
// Zeit für den nächsten Versuch erhalten.
func TestRelayReceiptFehlschlag(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil) // nicht verbunden
	a := newRelayAccount(rel.ID())
	a.mu.Lock()
	a.start = time.Now().Add(-time.Hour)
	a.mu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err == nil {
		t.Fatal("fehler erwartet")
	}
	if s := a.elapsed(); s < 3599 {
		t.Errorf("nach fehlgeschlagenem versand nur noch %.0f s statt 3600", s)
	}
}

// TestRelayReceiptAntwortGeprüft: Eine leere Antwort gilt nicht als
// Bestätigung; die Zählung bleibt stehen.
func TestRelayReceiptAntwortGeprüft(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	rel.host.SetStreamHandler(lp2pproto.ID(protocol.ProtoRelayReceipt), func(s network.Stream) {
		defer s.Close()
		_, _ = readMsg(bufio.NewReader(s))
		e, _ := protocol.Seal(rel.id, protocol.TaskReceipt, receipt.KindRelay, time.Minute, relayReceiptResponse{})
		_ = writeMsg(s, e)
	})
	reserveVia(t, ctx, c, rel)
	a := c.relayAccountOf(rel.ID())
	a.mu.Lock()
	a.start = time.Now().Add(-time.Hour)
	a.mu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err == nil {
		t.Error("leere antwort ohne quittung gilt als bestätigt")
	}
	if s := a.elapsed(); s < 3599 {
		t.Errorf("zeit nach fehlender bestätigung verloren: %.0f s", s)
	}
}

// TestRelayReceiptZeitraumBeginn: Die subtask_id nennt den Beginn des
// Zeitraums in UTC.
func TestRelayReceiptZeitraumBeginn(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	a := c.relayAccountOf(rel.ID())
	a.mu.Lock()
	a.start = time.Now().Add(-time.Hour)
	want := a.start.UTC().Format(time.RFC3339Nano)
	a.mu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err != nil {
		t.Fatal(err)
	}
	if got := rel.opts.Receipts.All()[0].SubtaskID; got != "test/"+want {
		t.Errorf("subtask %q, erwartet test/%s", got, want)
	}
}

// TestRelayReceiptMaxZweiStunden: Eine Quittung deckt höchstens zwei Stunden ab.
func TestRelayReceiptMaxZweiStunden(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	a := c.relayAccountOf(rel.ID())
	a.mu.Lock()
	start := time.Now().Add(-3 * time.Hour)
	a.start = start
	a.mu.Unlock()
	rel.markRelayServed(c.ID()) // Kunde: der Beginn liegt in der Dienstzeit
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err != nil {
		t.Fatal(err)
	}
	// Die Quittung deckt höchstens zwei Stunden ab; der Rest bleibt für die
	// nächste gezählt.
	if h := float64(rel.opts.Receipts.All()[0].RelaySeconds) / 3600; h > 2.01 {
		t.Errorf("quittung deckt %.1f h ab", h)
	}
	if s := a.elapsed(); s < 3500 {
		t.Errorf("restzeit nach teilkquittung %.0f s, erwartet ≈ 3600", s)
	}
}

// TestRelayReceiptRatenlimit: Nach dem Limit antwortet das Relay mit einem
// Fehler und lässt keine Streams offen.
func TestRelayReceiptRatenlimit(t *testing.T) {
	ctx := rpctx(t)
	rel, c := relayTestNode(t, ctx), newTestNode(t, ctx, nil)
	reserveVia(t, ctx, c, rel)
	rel.markRelayServed(c.ID())
	ok := 0
	for i := range 15 {
		start := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
		i := i
		resp := rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) {
			r.SubtaskID = "test/" + start
			r.FinishedAt = time.Now().UTC()
			r.RelaySeconds = 3600
			r.DurationMs = 3600 * 1000
			_ = i
		})
		if resp == nil {
			t.Logf("fall %d: keine antwort", i)
		} else if resp.Error != "" {
			t.Logf("fall %d: abgelehnt: %s", i, resp.Error)
		}
		if signedResp(resp) {
			ok++
		}
	}
	if ok != 10 {
		t.Errorf("angenommen %d, erwartet 10", ok)
	}
	// Ein Fremder bindet keine Streams: Ablehnungen schließen sofort.
	rel.relayReceiptLimit = newRateLimiter(1, 0)
	before := countHopStreams(rel, c)
	for i := range 60 {
		rawRelayReceipt(t, ctx, c, rel, func(r *receipt.Receipt) { r.SubtaskID = fmt.Sprintf("test/limit/%d", i) })
	}
	time.Sleep(time.Second)
	if n := countHopStreams(rel, c); n > before {
		t.Errorf("offene quittungs-streams: %d (vorher %d)", n, before)
	}
}

// countHopStreams: offene Streams des Quittungsprotokolls beim Relay.
func countHopStreams(rel, c *Node) int {
	n := 0
	for _, cn := range rel.host.Network().ConnsToPeer(c.ID()) {
		for _, s := range cn.GetStreams() {
			if string(s.Protocol()) == protocol.ProtoRelayReceipt {
				n++
			}
		}
	}
	return n
}
