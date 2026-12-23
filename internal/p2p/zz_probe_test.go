package p2p

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

var cp = credit.Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}

func pctx(t *testing.T) context.Context {
	t.Parallel()
	ctx, c := context.WithCancel(context.Background())
	t.Cleanup(c)
	return ctx
}
func relayN(t *testing.T, ctx context.Context) *Node {
	return newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOn })
}
func acct(r *Node, ago time.Duration) *relayAccount {
	a := newRelayAccount(r.ID())
	a.start = time.Now().Add(-ago)
	return a
}

// raw schickt eine beliebige Quittung; nil = keine Antwort.
func raw(t *testing.T, ctx context.Context, c, rel *Node, mod func(*receipt.Receipt)) *relayReceiptResponse {
	t.Helper()
	r := receipt.Receipt{TaskID: "relay", SubtaskID: "test/" + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), Coordinator: c.ID().String(), Provider: rel.ID().String(),
		Status: "ok", FinishedAt: time.Now().UTC(), DurationMs: 3600000, Kind: "relay", RelaySeconds: 3600}
	_ = r.TaskID
	if mod != nil {
		mod(&r)
	}
	if err := r.SignAsCoordinator(c.id); err != nil {
		t.Log("signieren:", err)
	}
	s, err := c.host.NewStream(ctx, rel.ID(), lp2pproto.ID(protocol.ProtoRelayReceipt))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_ = s.SetDeadline(time.Now().Add(5 * time.Second))
	env, _ := protocol.Seal(c.id, protocol.TaskReceipt, r.TaskID, time.Minute, relayReceiptPayload{Receipt: r})
	if err := writeMsg(s, env); err != nil {
		t.Fatal(err)
	}
	e, err := readMsg(bufio.NewReader(s))
	if err != nil {
		t.Logf("antwort nicht gelesen: %v", err)
		return nil
	}
	var resp relayReceiptResponse
	if err := e.Decode(&resp); err != nil {
		t.Logf("antwort decode: %v", err)
	}
	return &resp
}
func signed(r *relayReceiptResponse) bool {
	return r != nil && r.Receipt != nil && r.Receipt.Verify() == nil
}

func TestProbe01_BeideSpeichern(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	if err := c.sendRelayReceipt(ctx, rel.ID(), acct(rel, time.Hour)); err != nil {
		t.Fatal(err)
	}
	t.Logf("relay=%d client=%d", rel.opts.Receipts.Count(), c.opts.Receipts.Count())
	if rel.opts.Receipts.Count() != 1 {
		t.Error("relay speichert nicht")
	}
	if c.opts.Receipts.Count() != 1 {
		t.Error("client speichert die gegengezeichnete quittung nicht")
	}
}
func TestProbe02_EinheitenImKonto(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	rel.relayServedMu.Lock()
	rel.relayServed[c.ID()] = time.Now().Add(-3 * time.Hour)
	rel.relayServedMu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), acct(rel, 2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	a := credit.Accounts(rel.opts.Receipts.All(), rel.ID().String(), time.Now(), cp, nil)
	t.Logf("konto beim relay: %+v", a)
	if len(a) != 1 || a[0].Given < 0.08 {
		t.Error("relay-quittung bringt 0 einheiten statt 2/24")
	}
}
func TestProbe03_FelderKindRelaySeconds(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	_ = c.sendRelayReceipt(ctx, rel.ID(), acct(rel, time.Hour))
	b, _ := json.Marshal(rel.opts.Receipts.All()[0])
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"kind", "relay_seconds"} {
		if m[k] == nil {
			t.Errorf("feld %s fehlt", k)
		}
	}
}
func TestProbe04_OhneReservierung(t *testing.T) {
	ctx := pctx(t)
	noRelay, c := newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOff }), newTestNode(t, ctx, nil)
	connect(t, ctx, c, noRelay)
	if signed(raw(t, ctx, c, noRelay, nil)) {
		t.Error("knoten ohne relay-dienst zeichnet gegen, obwohl nie eine reservierung bestand")
	}
}
func TestProbe05_Unplausibel(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	for n, f := range map[string]func(*receipt.Receipt){
		"10 jahre":       func(r *receipt.Receipt) { r.DurationMs = 10 * 365 * 86400000 },
		"negativ":        func(r *receipt.Receipt) { r.DurationMs = -1 },
		"zukunft":        func(r *receipt.Receipt) { r.FinishedAt = time.Now().AddDate(5, 0, 0).UTC() },
		"tokens":         func(r *receipt.Receipt) { r.CompletionTokens = 1e9 },
		"fremde task_id": func(r *receipt.Receipt) { r.TaskID = "auftrag" },
		"anderes netz":   func(r *receipt.Receipt) { r.SubtaskID = "anderes/x" },
	} {
		if signed(raw(t, ctx, c, rel, func(r *receipt.Receipt) { r.SubtaskID = "test/" + n; f(r) })) {
			t.Errorf("%s: gegengezeichnet", n)
		}
	}
}
func TestProbe06_FalscheSignaturenAbgelehnt(t *testing.T) {
	ctx := pctx(t)
	rel, c, d := relayN(t, ctx), newTestNode(t, ctx, nil), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	r1 := raw(t, ctx, c, rel, func(r *receipt.Receipt) { r.Coordinator = d.ID().String() })
	r2 := raw(t, ctx, c, rel, func(r *receipt.Receipt) { r.Provider = d.ID().String() })
	if signed(r1) || signed(r2) || rel.opts.Receipts.Count() != 0 {
		t.Error("falsche beteiligte angenommen")
	}
	if r1 == nil || r1.Error == "" || r2 == nil || r2.Error == "" {
		t.Error("ablehnung ohne {error}-antwort")
	}
}
func TestProbe07_Ratenlimit(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	ok := 0
	rel.relayServedMu.Lock()
	rel.relayServed[c.ID()] = time.Now().Add(-2 * time.Hour)
	rel.relayServedMu.Unlock()
	for i := range 15 {
		i := i
		start := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
		resp := raw(t, ctx, c, rel, func(r *receipt.Receipt) {
			r.SubtaskID = "test/" + start
			r.SetRelaySeq(uint64(i + 1))
			r.FinishedAt = time.Now().UTC()
		})
		if resp != nil && resp.Error != "" {
			t.Logf("fall %d: %s", i, resp.Error)
		}
		if signed(resp) {
			ok++
		}
	}
	if ok != 10 {
		t.Errorf("angenommen %d, erwartet 10", ok)
	}
}
func TestProbe08_ZeitraumBeginn(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	a := acct(rel, time.Hour)
	want := a.start.UTC().Format("2006-01-02T15:04:05")
	_ = c.sendRelayReceipt(ctx, rel.ID(), a)
	r := rel.opts.Receipts.All()[0]
	t.Logf("subtask=%s finished=%s", r.SubtaskID, r.FinishedAt.Format(time.RFC3339))
	if !strings.HasPrefix(r.SubtaskID, "test/"+want) {
		t.Errorf("subtask %q, erwartet test/%s…", r.SubtaskID, want)
	}
}
func TestProbe09_ZweiClientsGleicheSekunde(t *testing.T) {
	ctx := pctx(t)
	rel, c, d := relayN(t, ctx), newTestNode(t, ctx, nil), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	connect(t, ctx, d, rel)
	a, b := raw(t, ctx, c, rel, nil), raw(t, ctx, d, rel, nil)
	if signed(a) && signed(b) && rel.opts.Receipts.Count() != 2 {
		t.Errorf("beide bestätigt, gespeichert %d", rel.opts.Receipts.Count())
	}
}
func TestProbe10_MaxZweiStunden(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	a := acct(rel, 10*time.Hour)
	rel.markRelayServed(c.ID())
	rel.relayServedMu.Lock()
	rel.relayServed[c.ID()] = time.Now().Add(-11 * time.Hour)
	rel.relayServedMu.Unlock()
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err != nil {
		t.Fatal(err)
	}
	if h := float64(rel.opts.Receipts.All()[0].DurationMs) / 3.6e6; h > 2.01 {
		t.Errorf("quittung deckt %.1f h", h)
	}
}
func TestProbe11_FehlschlagBehaeltZeit(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil) // nicht verbunden
	a := acct(rel, time.Hour)
	if err := c.sendRelayReceipt(ctx, rel.ID(), a); err == nil {
		t.Fatal("fehler erwartet")
	}
	if a.elapsed() < 3599 {
		t.Errorf("nach fehlgeschlagenem versand nur noch %.0f s statt 3600", a.elapsed())
	}
}
func TestProbe12_LueckeZaehltNicht(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	waitFor(t, func() bool { return len(c.Reservations()) == 1 })
	c.relayReceiptMu.Lock()
	a := c.relayAccounts[rel.ID()]
	c.relayReceiptMu.Unlock()
	if a == nil {
		t.Fatal("kein konto")
	}
	// vor 10 h begonnen, danach Platz verloren
	a.mu.Lock()
	a.start = time.Now().Add(-10 * time.Hour)
	a.mu.Unlock()
	c.resvMu.Lock()
	delete(c.resv, rel.ID())
	c.resvMu.Unlock()
	c.refreshReservations(ctx) // neuer Platz
	waitFor(t, func() bool { return len(c.Reservations()) == 1 })
	c.relayReceiptMu.Lock()
	s := c.relayAccounts[rel.ID()].elapsed()
	c.relayReceiptMu.Unlock()
	if s > 60 {
		t.Errorf("neue reservierung beginnt mit %.0f s alter zeit", s)
	}
}
func TestProbe13_ClientPrueftAntwort(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	rel.host.SetStreamHandler(lp2pproto.ID(protocol.ProtoRelayReceipt), func(s network.Stream) {
		defer s.Close()
		_, _ = readMsg(bufio.NewReader(s))
		e, _ := protocol.Seal(rel.id, protocol.TaskReceipt, "relay", time.Minute, relayReceiptResponse{})
		_ = writeMsg(s, e)
	})
	connect(t, ctx, c, rel)
	if err := c.sendRelayReceipt(ctx, rel.ID(), acct(rel, time.Hour)); err == nil {
		t.Error("leere antwort ohne quittung gilt als bestätigt")
	}
}

// Vorab eingereichte Quittung mit den IDs eines echten Auftrags: Wird die Arbeit noch gebucht?
func TestProbe14_KreditUmgehung(t *testing.T) {
	ctx := pctx(t)
	for _, attack := range []bool{false, true} {
		prov, tp := newProvider(t, ctx, nil)
		c := newTestNode(t, ctx, nil)
		connect(t, ctx, c, prov)
		if attack && !signed(raw(t, ctx, c, prov, func(r *receipt.Receipt) { r.TaskID, r.SubtaskID = "t-s1", "s1" })) {
			t.Log("vorab-quittung abgelehnt")
		}
		if e := propose(t, ctx, c, prov, chat(nil)); e == nil || e.Type != protocol.TaskAccept {
			t.Fatalf("nicht angenommen: %+v", e)
		}
		waitFor(t, func() bool { return tp.runs.Load() == 1 })
		time.Sleep(2 * time.Second)
		var given float64
		for _, a := range credit.Accounts(prov.opts.Receipts.All(), prov.ID().String(), time.Now(), cp, nil) {
			given += a.Given
		}
		t.Logf("angriff=%v: modellläufe=%d gebucht=%.5f", attack, tp.runs.Load(), given)
		if given == 0 {
			t.Errorf("angriff=%v: arbeit geleistet, aber nicht gebucht", attack)
		}
	}
}
func TestProbe15_Aufgabe(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	waitFor(t, func() bool { return len(c.Reservations()) == 1 })
	c.relayReceiptMu.Lock()
	a := c.relayAccounts[rel.ID()]
	c.relayReceiptMu.Unlock()
	a.mu.Lock()
	a.start = time.Now().Add(-30 * time.Minute)
	a.mu.Unlock()
	rel.relayServedMu.Lock()
	rel.relayServed[c.ID()] = time.Now().Add(-time.Hour)
	rel.relayServedMu.Unlock()
	_ = c.Close()
	time.Sleep(time.Second)
	if rel.opts.Receipts.Count() == 0 {
		t.Error("beim beenden keine quittung über die restzeit")
	}
}
