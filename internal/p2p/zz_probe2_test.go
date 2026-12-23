package p2p

import (
	"fmt"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// Echter Auftrag mit task_id "relay", vorab passende Relay-Quittung mit Dauer 0.
func TestProbe20_UmgehungMitTaskIDRelay(t *testing.T) {
	ctx := pctx(t)
	for _, attack := range []bool{false, true} {
		prov, tp := newProvider(t, ctx, nil)
		c := newTestNode(t, ctx, nil)
		connect(t, ctx, c, prov)
		if attack {
			t.Log("vorab gegengezeichnet:", signed(raw(t, ctx, c, prov, func(r *receipt.Receipt) { r.SubtaskID, r.DurationMs = "s1", 0 })))
		}
		s, err := c.newTaskStream(ctx, prov.ID())
		if err != nil {
			t.Fatal(err)
		}
		if err := c.send(s, protocol.TaskPropose, "relay", chat(nil)); err != nil {
			t.Fatal(err)
		}
		if e := first(t, c.incoming(s, prov.ID())); e == nil || e.Type != protocol.TaskAccept {
			t.Fatalf("nicht angenommen: %+v", e)
		}
		waitFor(t, func() bool { return tp.runs.Load() == 1 })
		_ = s.Close()
		_ = s.Reset()
		time.Sleep(2 * time.Second)
		var given float64
		for _, a := range credit.Accounts(prov.opts.Receipts.All(), prov.ID().String(), time.Now(), cp, nil) {
			given += a.Given
		}
		t.Logf("angriff=%v: läufe=%d gebucht=%.5f", attack, tp.runs.Load(), given)
		if given == 0 {
			t.Errorf("angriff=%v: arbeit nicht gebucht", attack)
		}
	}
}
func TestProbe21_StreamsNachRatenlimit(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	for i := range 60 {
		raw(t, ctx, c, rel, func(r *receipt.Receipt) { r.SubtaskID = fmt.Sprint("test/", i) })
	}
	time.Sleep(time.Second)
	n := 0
	for _, cn := range rel.host.Network().ConnsToPeer(c.ID()) {
		for _, s := range cn.GetStreams() {
			if string(s.Protocol()) == protocol.ProtoRelayReceipt {
				n++
			}
		}
	}
	t.Logf("offene streams beim relay: %d", n)
	if n > 0 {
		t.Error("streams bleiben nach ratenlimit offen")
	}
}
func TestProbe22_KontenBeiderSeiten(t *testing.T) {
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
	b := credit.Accounts(c.opts.Receipts.All(), c.ID().String(), time.Now(), cp, nil)
	t.Logf("relay über client: %+v", a)
	t.Logf("client über relay: %+v", b)
	if len(b) != 1 || b[0].Received <= 0 {
		t.Error("relay bekommt beim client keinen kredit")
	}
}
func TestProbe23_Rest(t *testing.T) {
	ctx := pctx(t)
	rel, c := relayN(t, ctx), newTestNode(t, ctx, nil)
	connect(t, ctx, c, rel)
	for n, f := range map[string]func(*receipt.Receipt){
		"status failed": func(r *receipt.Receipt) { r.Status = "failed" },
		"6 tage":        func(r *receipt.Receipt) { r.DurationMs = 6 * 86400000 },
		"dauer 0":       func(r *receipt.Receipt) { r.DurationMs = 0 },
		"überlappend":   func(r *receipt.Receipt) { r.SubtaskID = "test/ueberlappend" },
	} {
		if signed(raw(t, ctx, c, rel, func(r *receipt.Receipt) { r.SubtaskID = "test/" + n; f(r) })) {
			t.Errorf("%s: gegengezeichnet", n)
		}
	}
}
