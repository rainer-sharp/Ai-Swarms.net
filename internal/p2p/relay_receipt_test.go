// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/client"
	pbv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/pb"
	circuitproto "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/util"
	ma "github.com/multiformats/go-multiaddr"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// Die Tests laufen über echte Reservierungen. Vergangene Zeit stellen sie nur
// über die Uhr nach (passTime); was das Relay beobachtet hat, tragen sie nie
// selbst ein, sonst fiele eine blinde Beobachtung nicht auf.

func relayCtx(t *testing.T) context.Context {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return ctx
}

func relayNode(t *testing.T, ctx context.Context) *Node {
	return newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOn })
}

// passTime stellt die Uhren aller Knoten um d vor.
func passTime(d time.Duration, nodes ...*Node) {
	for _, n := range nodes {
		n.relayClock.Add(int64(d))
	}
}

func (n *Node) testAccount(p peer.ID) *relayAccount {
	n.relayAccountsMu.Lock()
	defer n.relayAccountsMu.Unlock()
	return n.relayAccounts[p]
}

func (n *Node) testClient(p peer.ID) *relayClient {
	n.relayClientsMu.Lock()
	defer n.relayClientsMu.Unlock()
	if c := n.relayClients[p]; c != nil {
		cp := *c
		return &cp
	}
	return nil
}

// reserve verbindet c mit rel und wartet, bis beide den Platz kennen.
func reserve(t *testing.T, ctx context.Context, c, rel *Node) {
	t.Helper()
	connect(t, ctx, c, rel)
	waitReserved(t, c, rel)
}

func waitReserved(t *testing.T, c, rel *Node) {
	t.Helper()
	waitFor(t, func() bool {
		rc := rel.testClient(c.ID())
		return len(c.Reservations()) == 1 && c.testAccount(rel.ID()) != nil && rc != nil && rc.until.After(rel.relayTime())
	})
}

func relayPair(t *testing.T, ctx context.Context) (rel, c *Node) {
	t.Helper()
	rel, c = relayNode(t, ctx), newTestNode(t, ctx, nil)
	reserve(t, ctx, c, rel)
	return rel, c
}

// renew lässt den Platz planmäßig verlängern.
func renew(t *testing.T, ctx context.Context, c, rel *Node) {
	t.Helper()
	c.resvMu.Lock()
	r := *c.resv[rel.ID()]
	r.Expiration = time.Now().Add(reserveRenew - time.Second)
	c.resv[rel.ID()] = &r
	c.resvMu.Unlock()
	c.refreshReservations(ctx)
	if len(c.Reservations()) != 1 {
		t.Fatal("platz nicht verlängert")
	}
	waitFor(t, func() bool { return rel.testClient(c.ID()).until.Sub(rel.relayTime()) > 59*time.Minute })
}

// seconds: quittierte Zeit im Speicher von n.
func seconds(n *Node) (sum int64) {
	for _, r := range n.opts.Receipts.All() {
		sum += r.RelaySeconds
	}
	return sum
}

func wantSeconds(t *testing.T, want int64, nodes ...*Node) {
	t.Helper()
	for i, n := range nodes {
		if got := seconds(n); got < want-10 || got > want+10 {
			t.Errorf("knoten %d: %d s quittiert, erwartet %d", i, got, want)
		}
	}
}

// claim: eine gültige Quittung von c an rel über [start, start+d].
func claim(c, rel *Node, start time.Time, d time.Duration) receipt.Receipt {
	start = relayStamp(start)
	return receipt.Receipt{TaskID: receipt.KindRelay, Kind: receipt.KindRelay, SubtaskID: "test/" + start.Format(time.RFC3339Nano),
		Coordinator: c.ID().String(), Provider: rel.ID().String(), Status: protocol.StatusOK,
		FinishedAt: start.Add(d), RelaySeconds: int64(d / time.Second), DurationMs: d.Milliseconds()}
}

// submit schickt r von c an rel und liefert den Grund einer Ablehnung.
func submit(t *testing.T, ctx context.Context, c, rel *Node, r receipt.Receipt) string {
	t.Helper()
	if r.Coordinator == c.ID().String() {
		if err := r.SignAsCoordinator(c.id); err != nil {
			t.Fatal(err)
		}
	}
	resp, err := c.exchangeRelayReceipt(ctx, rel.ID(), r)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Error == "" && (resp.Receipt == nil || resp.Receipt.Verify() != nil) {
		t.Fatalf("weder gegengezeichnet noch abgelehnt: %+v", resp)
	}
	return resp.Error
}

func TestRelayReceiptHours(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	// Fünf Stunden Betrieb: Verlängerungen und Quittungen liegen versetzt.
	for range 6 {
		passTime(50*time.Minute, rel, c)
		renew(t, ctx, c, rel)
		c.sendRelayReceipts(ctx)
	}
	wantSeconds(t, 5*3600, rel, c)
	p := credit.Params{HalfLifeD: 0, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}
	given := credit.Accounts(rel.opts.Receipts.All(), rel.ID().String(), time.Now(), p, nil)
	received := credit.Accounts(c.opts.Receipts.All(), c.ID().String(), time.Now(), p, nil)
	if len(given) != 1 || len(received) != 1 || given[0].Given < 0.207 || given[0].Given != received[0].Received {
		t.Errorf("konten: relay %+v, client %+v", given, received)
	}
}

func TestRelayReceiptOnClose(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	passTime(30*time.Minute, rel, c)
	_ = c.Close()
	wantSeconds(t, 1800, rel, c)
}

// Nur die Zeit eines bestehenden Platzes zählt, ohne die Lücke, und nach einer
// langen Pause bekommt der Client wieder einen Platz.
func TestRelayReceiptGap(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	passTime(30*time.Minute, rel, c)
	c.sendRelayReceipts(ctx)
	if err := c.host.Network().ClosePeer(rel.ID()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		rc := rel.testClient(c.ID())
		return len(c.Reservations()) == 0 && c.testAccount(rel.ID()) == nil && !rc.until.After(rel.relayTime())
	})
	start := rel.relayTime()
	passTime(24*time.Hour, rel, c)
	if why := submit(t, ctx, c, rel, claim(c, rel, start.Add(time.Hour), time.Hour)); why == "" {
		t.Error("zeit ohne platz gegengezeichnet")
	}
	reserve(t, ctx, c, rel)
	passTime(30*time.Minute, rel, c)
	c.sendRelayReceipts(ctx)
	wantSeconds(t, 3600, rel, c)
}

// Ohne Antwort bleibt die Quittung offen und wird unverändert wiederholt.
// Hat das Relay sie schon gebucht, bucht es sie nicht noch einmal.
func TestRelayReceiptRetry(t *testing.T) {
	for _, booked := range []bool{false, true} {
		t.Run(fmt.Sprintf("gebucht=%v", booked), func(t *testing.T) {
			ctx := relayCtx(t)
			rel, c := relayPair(t, ctx)
			passTime(50*time.Minute, rel, c)
			renew(t, ctx, c, rel)
			serve := rel.handleRelayReceipt
			rel.host.SetStreamHandler(lp2pproto.ID(protocol.ProtoRelayReceipt), func(s network.Stream) {
				if booked {
					env, err := readMsg(bufio.NewReader(s))
					var p relayReceiptPayload
					if err != nil || env.Decode(&p) != nil {
						t.Error("quittung nicht lesbar")
					}
					start, err := rel.checkRelayReceipt(p.Receipt, c.ID())
					if err == nil {
						_, err = rel.countersignRelay(p.Receipt, c.ID(), start)
					}
					if err != nil {
						t.Error(err)
					}
				}
				_ = s.Reset() // die Antwort geht verloren
			})
			c.sendRelayReceipts(ctx)
			if c.opts.Receipts.Count() != 0 {
				t.Fatal("ohne antwort gebucht")
			}
			rel.host.SetStreamHandler(lp2pproto.ID(protocol.ProtoRelayReceipt), serve)
			passTime(50*time.Minute, rel, c)
			c.sendRelayReceipts(ctx) // Wiederholung und der Rest
			wantSeconds(t, 6000, rel, c)
		})
	}
}

// Eine Antwort ohne gültige Gegenzeichnung bestätigt nichts.
func TestRelayReceiptBadAnswer(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	passTime(50*time.Minute, rel, c)
	for name, answer := range map[string]relayReceiptResponse{
		"leer":           {},
		"ohne signatur":  {Receipt: &receipt.Receipt{}},
		"fremd signiert": {Receipt: &receipt.Receipt{ProviderSig: []byte("x")}},
	} {
		rel.host.SetStreamHandler(lp2pproto.ID(protocol.ProtoRelayReceipt), func(s network.Stream) {
			defer s.Close()
			_, _ = readMsg(bufio.NewReader(s))
			env, _ := protocol.Seal(rel.id, protocol.TaskReceipt, receipt.KindRelay, time.Minute, answer)
			_ = writeMsg(s, env)
		})
		if err := c.sendRelayReceipt(ctx, c.testAccount(rel.ID())); err == nil {
			t.Errorf("%s: gilt als bestätigt", name)
		}
	}
	rel.host.SetStreamHandler(lp2pproto.ID(protocol.ProtoRelayReceipt), rel.handleRelayReceipt)
	c.sendRelayReceipts(ctx)
	wantSeconds(t, 3000, rel, c)
}

// Kennt das Relay den Platz nicht mehr (Neustart), verfällt der Zeitraum,
// statt dass der Client ihn endlos wiederholt.
func TestRelayReceiptRelayForgot(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	passTime(50*time.Minute, rel, c)
	rel.relayClientsMu.Lock()
	clear(rel.relayClients)
	rel.relayClientsMu.Unlock()
	c.sendRelayReceipts(ctx)
	renew(t, ctx, c, rel)
	passTime(40*time.Minute, rel, c)
	c.sendRelayReceipts(ctx)
	wantSeconds(t, 2400, rel, c)
}

func TestRelayReceiptRejects(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	d := newTestNode(t, ctx, nil)
	connect(t, ctx, d, rel) // hat einen eigenen Platz oder keinen, aber nie den von c
	rel.relayReceiptLimit = newRateLimiter(1000, 0)
	from := rel.relayTime()
	passTime(55*time.Minute, rel, c, d)
	for name, mod := range map[string]func(*receipt.Receipt){
		"ohne kind":              func(r *receipt.Receipt) { r.Kind = "" },
		"andere task_id":         func(r *receipt.Receipt) { r.TaskID = "auftrag" },
		"anderes relay":          func(r *receipt.Receipt) { r.Provider = d.ID().String() },
		"anderer koordinator":    func(r *receipt.Receipt) { r.Coordinator = d.ID().String() },
		"status failed":          func(r *receipt.Receipt) { r.Status = protocol.StatusFailed },
		"tokens":                 func(r *receipt.Receipt) { r.CompletionTokens = 1 },
		"digest":                 func(r *receipt.Receipt) { r.ResultDigest = "x" },
		"anderes netz":           func(r *receipt.Receipt) { r.SubtaskID = "x" + r.SubtaskID },
		"ohne beginn":            func(r *receipt.Receipt) { r.SubtaskID = "test" },
		"dauer 0":                func(r *receipt.Receipt) { *r = claim(c, rel, from, 0) },
		"negative dauer":         func(r *receipt.Receipt) { *r = claim(c, rel, from, -time.Hour) },
		"über zwei stunden":      func(r *receipt.Receipt) { *r = claim(c, rel, from, 3*time.Hour) },
		"dauer ohne zeitraum":    func(r *receipt.Receipt) { r.RelaySeconds, r.DurationMs = 7200, 7200_000 },
		"duration_ms abweichend": func(r *receipt.Receipt) { r.DurationMs++ },
		"überlauf":               func(r *receipt.Receipt) { r.RelaySeconds = 1 << 62 },
		"vor dem platz":          func(r *receipt.Receipt) { *r = claim(c, rel, from.Add(-time.Hour), time.Hour) },
		"in der zukunft":         func(r *receipt.Receipt) { *r = claim(c, rel, from.Add(30*time.Minute), time.Hour) },
		"negative verbindungen":  func(r *receipt.Receipt) { r.Circuits = -1 },
		"erfundene verbindungen": func(r *receipt.Receipt) { r.Circuits = 1 },
	} {
		r := claim(c, rel, from, 50*time.Minute)
		mod(&r)
		if why := submit(t, ctx, c, rel, r); why == "" {
			t.Errorf("%s: gegengezeichnet", name)
		}
	}
	if n := rel.opts.Receipts.Count(); n != 0 {
		t.Fatalf("%d abgelehnte quittungen gespeichert", n)
	}
	// Dieselbe Quittung unverändert geht durch, ein überlappender Zeitraum nicht.
	if why := submit(t, ctx, c, rel, claim(c, rel, from, 50*time.Minute)); why != "" {
		t.Fatalf("gültige quittung abgelehnt: %s", why)
	}
	if why := submit(t, ctx, c, rel, claim(c, rel, from.Add(time.Minute), 50*time.Minute)); why == "" {
		t.Error("überlappender zeitraum gegengezeichnet")
	}
	wantSeconds(t, 3000, rel)
}

// Wer keinen Platz bekam, bekommt auch nichts quittiert; ein Knoten ohne
// Relay-Dienst zeichnet nie gegen.
func TestRelayReceiptWithoutReservation(t *testing.T) {
	ctx := relayCtx(t)
	full := newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOn; o.RelayLimits.Reservations = 1 })
	off := newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayOff })
	c, d := newTestNode(t, ctx, nil), newTestNode(t, ctx, nil)
	reserve(t, ctx, c, full)
	connect(t, ctx, d, full)
	connect(t, ctx, d, off)
	if _, err := client.Reserve(ctx, d.host, peer.AddrInfo{ID: full.ID()}); err == nil {
		t.Fatal("zweiter platz trotz grenze")
	}
	for _, rel := range []*Node{full, off} {
		if why := submit(t, ctx, d, rel, claim(d, rel, time.Now().Add(-2*time.Minute), 2*time.Minute)); why == "" {
			t.Error("ohne platz gegengezeichnet")
		}
	}
	// Erfundene Ziele hinterlassen keine Einträge.
	for range 20 {
		s, err := d.host.NewStream(ctx, full.ID(), circuitproto.ProtoIDv2Hop)
		if err != nil {
			t.Fatal(err)
		}
		_ = s.SetDeadline(time.Now().Add(5 * time.Second))
		_ = util.NewDelimitedWriter(s).WriteMsg(&pbv2.HopMessage{Type: pbv2.HopMessage_CONNECT.Enum(), Peer: &pbv2.Peer{Id: []byte(newPeerID(t))}})
		_ = util.NewDelimitedReader(s, maxHopMessageSize).ReadMsg(&pbv2.HopMessage{})
		_ = s.Close()
	}
	full.relayClientsMu.Lock()
	defer full.relayClientsMu.Unlock()
	if len(full.relayClients) != 1 {
		t.Errorf("%d kunden vermerkt, erwartet 1", len(full.relayClients))
	}
}

func TestRelayClientsBounded(t *testing.T) {
	n := &Node{relayClients: map[peer.ID]*relayClient{}}
	first := newPeerID(t)
	n.relayGranted(first, time.Now().Add(time.Minute))
	for i := range maxRelayClients + 10 {
		n.relayGranted(peer.ID(fmt.Sprint("p", i)), time.Now().Add(time.Hour))
	}
	if len(n.relayClients) != maxRelayClients || n.relayClients[first] != nil {
		t.Errorf("%d kunden vermerkt, der älteste noch da: %v", len(n.relayClients), n.relayClients[first] != nil)
	}
}

// Zwei Clients dürfen zur selben Zeit beginnen.
func TestRelayReceiptTwoClients(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	d := newTestNode(t, ctx, nil)
	reserve(t, ctx, d, rel)
	start := rel.relayTime()
	passTime(30*time.Minute, rel)
	for _, n := range []*Node{c, d} {
		if why := submit(t, ctx, n, rel, claim(n, rel, start, 30*time.Minute)); why != "" {
			t.Fatal(why)
		}
	}
	wantSeconds(t, 3600, rel)
}

func TestRelayReceiptRateLimit(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	limited := 0
	for range 30 {
		if submit(t, ctx, c, rel, claim(c, rel, time.Now(), 0)) == "ratenlimit überschritten" {
			limited++
		}
	}
	if limited < 20 {
		t.Errorf("nur %d von 30 begrenzt", limited)
	}
	waitFor(t, func() bool { // keine offenen Streams
		for _, cn := range rel.host.Network().ConnsToPeer(c.ID()) {
			for _, s := range cn.GetStreams() {
				if s.Protocol() == protocol.ProtoRelayReceipt {
					return false
				}
			}
		}
		return true
	})
}

// Das Relay zählt eine vermittelte Verbindung und behält deren Daten nicht.
func TestRelayCircuitObserved(t *testing.T) {
	ctx := relayCtx(t)
	rel, c := relayPair(t, ctx)
	d := newTestNode(t, ctx, nil)
	connect(t, ctx, d, rel)
	const size = 1 << 20
	c.host.SetStreamHandler("/test/data", func(s network.Stream) {
		_, _ = s.Write(make([]byte, size))
		_ = s.Close()
	})
	addr := ma.StringCast(rel.Addrs()[0]).Encapsulate(ma.StringCast("/p2p-circuit"))
	if err := d.host.Connect(ctx, peer.AddrInfo{ID: c.ID(), Addrs: []ma.Multiaddr{addr}}); err != nil {
		t.Fatal(err)
	}
	s, err := d.host.NewStream(network.WithAllowLimitedConn(ctx, "test"), c.ID(), "/test/data")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := io.Copy(io.Discard, s); n != size || err != nil {
		t.Fatalf("%d bytes vermittelt: %v", n, err)
	}
	waitFor(t, func() bool { return rel.testClient(c.ID()).circuits >= 1 })
}

func TestFirstMessage(t *testing.T) {
	for _, voucher := range []int{0, 60, 200, 900} {
		m := &pbv2.HopMessage{Type: pbv2.HopMessage_STATUS.Enum(), Status: pbv2.Status_OK.Enum(),
			Reservation: &pbv2.Reservation{Expire: new(uint64), Voucher: make([]byte, voucher)}}
		var b bytes.Buffer
		if err := util.NewDelimitedWriter(&b).WriteMsg(m); err != nil {
			t.Fatal(err)
		}
		whole, split := &firstMessage{}, &firstMessage{}
		whole.add(append(b.Bytes(), "daten"...))
		for _, c := range b.Bytes() {
			split.add([]byte{c})
		}
		for _, f := range []*firstMessage{whole, split} {
			f.add(make([]byte, 1<<20)) // vermittelte Daten
			if f.message().GetStatus() != pbv2.Status_OK || f.buf != nil {
				t.Errorf("gutschein %d bytes: %v, %d bytes behalten", voucher, f.message(), len(f.buf))
			}
		}
	}
	for _, junk := range [][]byte{bytes.Repeat([]byte{0xff}, 20), make([]byte, 1<<20), {0xff, 0xff, 0x7f}} {
		f := &firstMessage{}
		f.add(junk)
		if !f.done || f.buf != nil || f.message().GetStatus() == pbv2.Status_OK {
			t.Errorf("müll nicht verworfen: %d bytes behalten", len(f.buf))
		}
	}
}

// Auch ein Relay im Modus auto beobachtet seine Kunden; Start und Ende
// vertragen sich mit gleichzeitigen Abfragen (go test -race).
func TestAutoRelayObserved(t *testing.T) {
	ctx := relayCtx(t)
	rel := newTestNode(t, ctx, func(o *Options) { o.RelayService = RelayAuto })
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			_ = rel.RelayService()
		}
	}()
	rel.reach.Store(int32(network.ReachabilityPublic))
	rel.ensureAutoRelay()
	<-done
	c := newTestNode(t, ctx, nil)
	reserve(t, ctx, c, rel)
	passTime(30*time.Minute, rel, c)
	c.sendRelayReceipts(ctx)
	wantSeconds(t, 1800, rel, c)
	rel.reach.Store(int32(network.ReachabilityPrivate))
	rel.ensureAutoRelay()
	if rel.RelayService() {
		t.Error("relay-dienst läuft ohne erreichbarkeit weiter")
	}
}
