// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/rem"
)

// Ablehnungsfälle des Anbieters über echte Streams (spec/protocol-v0.1.md
// § 4, spec/p2p-layer.md § 8, spec/credit.md § 4): Ein roher Koordinator
// schickt gezielt gebaute Nachrichten, der Anbieter muss ablehnen oder die
// Verbindung verwerfen, ohne das Modell aufzurufen.

const testAgent = "fake/general"

type noHW struct{}

func (noHW) Sample(context.Context) rem.HWSample {
	return rem.HWSample{At: time.Now(), GPUUtil: -1, GPUTempC: -1, GPUPowerW: -1, RAMAvailGiB: -1}
}

// testProvider bietet einen Chat-Agenten an und zählt, wie oft er rechnet.
type testProvider struct {
	rem      *rem.Manager
	admitErr error
	runs     atomic.Int32
}

func (p *testProvider) Offer() []protocol.AgentInfo {
	return []protocol.AgentInfo{{AgentID: testAgent, ModelFamily: "fake", Skills: []string{"general"}, Modalities: []string{"text"}, ContextMax: 8000}}
}
func (p *testProvider) Loaded(context.Context) map[string]bool {
	return map[string]bool{testAgent: true}
}
func (p *testProvider) SlotsNow() int { return p.rem.SlotsNow() }
func (p *testProvider) Admit(public bool, _ string) (*rem.Slot, error) {
	if p.admitErr != nil {
		return nil, p.admitErr
	}
	return p.rem.Admit(rem.AdmitRequest{Public: public})
}
func (p *testProvider) RunLocal(_ context.Context, id string, t orchestrator.Task) (protocol.Result, error) {
	p.runs.Add(1)
	return protocol.Result{TaskID: t.TaskID, SubtaskID: t.SubtaskID, AgentID: id,
		Result: protocol.ResultBody{Status: protocol.StatusOK, Content: "antwort"},
		Usage:  protocol.Usage{PromptTokens: 10, CompletionTokens: 5}}, nil
}

// newTestNode: Knoten im offenen Netz auf Loopback, ohne Seeds und DHT-Server.
func newTestNode(t *testing.T, ctx context.Context, mod func(*Options)) *Node {
	t.Helper()
	id, _ := identity.New()
	store, _ := receipt.OpenStore("")
	o := Options{Identity: id, Listen: []string{"/ip4/127.0.0.1/tcp/0"}, NetworkID: "test", DHTServer: "false",
		AnnouncePrivate: true, Receipts: store}
	if mod != nil {
		mod(&o)
	}
	n, err := New(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close() })
	return n
}

// newProvider: Anbieter, der öffentliche Aufträge annimmt; trusted sind
// die vertrauten Koordinatoren.
func newProvider(t *testing.T, ctx context.Context, mod func(*Options), trusted ...*Node) (*Node, *testProvider) {
	t.Helper()
	res := config.Default().Resources
	res.Schedule.Windows = nil
	res.Energy.Mode = "off"
	res.Hardware.RAMReserveGiB = 0
	res.Hardware.MaxParallelJobs = 2
	res.AcceptPublicTasks = true
	m, err := rem.New(res, noHW{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	go m.Run(ctx)
	waitFor(t, func() bool { return m.SlotsNow() > 0 }) // erste Messung abwarten
	tp := &testProvider{rem: m}
	n := newTestNode(t, ctx, func(o *Options) {
		o.Provide, o.AcceptsPublic, o.Provider = true, true, tp
		for _, c := range trusted {
			o.TrustedPeers = append(o.TrustedPeers, c.ID().String())
		}
		if mod != nil {
			mod(o)
		}
	})
	return n, tp
}

func connect(t *testing.T, ctx context.Context, c, prov *Node) {
	t.Helper()
	if err := c.Connect(ctx, prov.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
}

// chat: ein gültiger öffentlicher Chat-Teilauftrag; change passt ihn an.
func chat(change func(*protocol.ProposePayload)) protocol.ProposePayload {
	p := protocol.ProposePayload{SubtaskID: "s1", Role: "creator", AgentID: testAgent,
		Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
		Limits:   protocol.Limits{PrivacyClass: protocol.PrivacyPublic, MaxDepth: 1, Depth: 1, Deadline: time.Now().Add(time.Minute)}}
	if change != nil {
		change(&p)
	}
	return p
}

// propose schickt p als TASK_PROPOSE und liefert die erste Antwort des
// Anbieters; nil, wenn er die Verbindung ohne Antwort beendet.
func propose(t *testing.T, ctx context.Context, c, prov *Node, p protocol.ProposePayload) *protocol.Envelope {
	t.Helper()
	s, err := c.newTaskStream(ctx, prov.ID())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := c.send(s, protocol.TaskPropose, "t-"+p.SubtaskID, p); err != nil {
		t.Fatal(err)
	}
	return first(t, c.incoming(s, prov.ID()))
}

func first(t *testing.T, in <-chan *protocol.Envelope) *protocol.Envelope {
	t.Helper()
	select {
	case env := <-in:
		return env
	case <-time.After(10 * time.Second):
		t.Fatal("keine antwort und keine beendete verbindung")
		return nil
	}
}

// reason: Grund und Detail einer Ablehnung; "" bei einer anderen Antwort.
func reason(t *testing.T, env *protocol.Envelope) (string, string) {
	t.Helper()
	if env == nil || env.Type != protocol.TaskReject {
		return "", ""
	}
	var r protocol.RejectPayload
	if err := env.Decode(&r); err != nil {
		t.Fatal(err)
	}
	return r.Reason, r.Detail
}

func TestProviderRejects(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stranger := newTestNode(t, ctx, nil)
	friend := newTestNode(t, ctx, nil)
	prov, tp := newProvider(t, ctx, nil, friend)
	closed, _ := newProvider(t, ctx, func(o *Options) { o.AcceptsPublic = false })
	// Viele Fälle vom selben Fremden: Das Ratenlimit hat einen eigenen Test.
	prov.taskLimit = newRateLimiter(1000, 0)
	connect(t, ctx, stranger, prov)
	connect(t, ctx, friend, prov)
	connect(t, ctx, stranger, closed)

	img := []protocol.Image{{MIME: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")}}
	for i, c := range []struct {
		name   string
		from   *Node
		to     *Node
		change func(*protocol.ProposePayload)
		want   string
	}{
		{"freigabeklasse local", friend, prov, func(p *protocol.ProposePayload) { p.Limits.PrivacyClass = protocol.PrivacyLocal }, "freigabeklasse erlaubt keine fremdverarbeitung"},
		{"freigabeklasse unbekannt", stranger, prov, func(p *protocol.ProposePayload) { p.Limits.PrivacyClass = "geheim" }, "freigabeklasse erlaubt keine fremdverarbeitung"},
		{"trusted von fremdem", stranger, prov, func(p *protocol.ProposePayload) { p.Limits.PrivacyClass = protocol.PrivacyTrusted }, "nur für vertrauten kreis bestimmt"},
		{"netz ohne öffentliche aufträge", stranger, closed, nil, "keine öffentlichen aufträge in diesem netz"},
		{"frist abgelaufen", stranger, prov, func(p *protocol.ProposePayload) { p.Limits.Deadline = time.Now().Add(-time.Second) }, "deadline überschritten"},
		{"zu tief", stranger, prov, func(p *protocol.ProposePayload) { p.Limits.Depth = 2 }, "maximale delegationstiefe erreicht"},
		{"zu tief ohne max_depth", stranger, prov, func(p *protocol.ProposePayload) { p.Limits.MaxDepth, p.Limits.Depth = 0, 2 }, "maximale delegationstiefe erreicht"},
		{"agent nicht angeboten", stranger, prov, func(p *protocol.ProposePayload) { p.AgentID = "fake/anderer" }, "agent nicht angeboten"},
		{"werkzeuge ohne werkzeug-agent", stranger, prov, func(p *protocol.ProposePayload) { p.Tools = json.RawMessage(`[{"type":"function"}]`) }, "agent beherrscht keine werkzeuge"},
		{"audio von fremdem", stranger, prov, func(p *protocol.ProposePayload) { p.Audio = &protocol.Audio{Data: []byte("x")} }, "audio nur im vertrauten kreis"},
		{"audio an agent ohne audio", friend, prov, func(p *protocol.ProposePayload) {
			p.Limits.PrivacyClass, p.Audio = protocol.PrivacyTrusted, &protocol.Audio{Data: []byte("x")}
		}, "agent verarbeitet kein audio"},
		{"embeddings von fremdem", stranger, prov, func(p *protocol.ProposePayload) { p.Embed = &protocol.EmbedRequest{Model: "e", Inputs: []string{"x"}} }, "embeddings nur im vertrauten kreis"},
		{"bilder bei reduced von fremdem", stranger, prov, func(p *protocol.ProposePayload) {
			p.Limits.PrivacyClass, p.Messages[0].Images = protocol.PrivacyReduced, img
		}, "bilder bei reduced nur im vertrauten kreis"},
		{"bilder an agent ohne bilder", stranger, prov, func(p *protocol.ProposePayload) { p.Messages[0].Images = img }, "agent verarbeitet keine bilder"},
	} {
		p := chat(c.change)
		p.SubtaskID = fmt.Sprintf("s%d", i)
		got, _ := reason(t, propose(t, ctx, c.from, c.to, p))
		if got != c.want {
			t.Errorf("%s: %q, erwartet %q", c.name, got, c.want)
		}
	}
	if n := tp.runs.Load(); n != 0 {
		t.Fatalf("modell %d mal aufgerufen", n)
	}

	// Gegenprobe: derselbe Auftrag ohne Änderung wird angenommen.
	if env := propose(t, ctx, stranger, prov, chat(nil)); env == nil || env.Type != protocol.TaskAccept {
		t.Fatalf("gültiger auftrag nicht angenommen: %+v", env)
	}
}

// Den Grund einer Ablehnung durch den Ressourcenmanager erfahren nur
// vertraute Peers.
func TestProviderRejectCapacityDetail(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stranger := newTestNode(t, ctx, nil)
	friend := newTestNode(t, ctx, nil)
	prov, tp := newProvider(t, ctx, nil, friend)
	tp.admitErr = errors.New("abgelehnt: ram-reserve unterschritten")
	connect(t, ctx, stranger, prov)
	connect(t, ctx, friend, prov)

	if r, d := reason(t, propose(t, ctx, stranger, prov, chat(nil))); r != rejectNoCapacity || d != "" {
		t.Fatalf("fremder: %q %q", r, d)
	}
	if r, d := reason(t, propose(t, ctx, friend, prov, chat(nil))); r != rejectNoCapacity || d != "ram-reserve unterschritten" {
		t.Fatalf("vertrauter: %q %q", r, d)
	}
}

// Ohne Kredit lehnt der Anbieter Fremde ab, vertraute nicht (spec/credit.md § 4).
func TestProviderRejectCredit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stranger := newTestNode(t, ctx, nil)
	friend := newTestNode(t, ctx, nil)
	gate := &credit.Gate{L: credit.NewLedger(credit.Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}, nil), Share: 0, Slots: 2}
	prov, tp := newProvider(t, ctx, func(o *Options) { o.Credit = gate }, friend)
	connect(t, ctx, stranger, prov)
	connect(t, ctx, friend, prov)

	if r, _ := reason(t, propose(t, ctx, stranger, prov, chat(nil))); r != rejectCredit {
		t.Fatalf("fremder ohne kredit: %q", r)
	}
	if tp.runs.Load() != 0 {
		t.Fatal("modell trotz fehlendem kredit aufgerufen")
	}
	if env := propose(t, ctx, friend, prov, chat(nil)); env == nil || env.Type != protocol.TaskAccept {
		t.Fatalf("vertrauter abgelehnt: %+v", env)
	}
}

// Fremde dürfen höchstens taskLimitPeer Teilaufträge je Minute anbieten,
// vertraute unbegrenzt (spec/p2p-layer.md § 8).
func TestProviderRateLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stranger := newTestNode(t, ctx, nil)
	friend := newTestNode(t, ctx, nil)
	prov, _ := newProvider(t, ctx, nil, friend)
	connect(t, ctx, stranger, prov)
	connect(t, ctx, friend, prov)

	// Ein Auftrag, den der Anbieter ohnehin ablehnt: so rechnet er nicht.
	unknown := func(i int) protocol.ProposePayload {
		return chat(func(p *protocol.ProposePayload) { p.AgentID, p.SubtaskID = "fake/anderer", fmt.Sprintf("r%d", i) })
	}
	for i := range taskLimitPeer {
		if r, _ := reason(t, propose(t, ctx, stranger, prov, unknown(i))); r != "agent nicht angeboten" {
			t.Fatalf("auftrag %d: %q", i, r)
		}
	}
	if r, _ := reason(t, propose(t, ctx, stranger, prov, unknown(99))); r != rejectBusy {
		t.Fatalf("über dem ratenlimit: %q, erwartet %q", r, rejectBusy)
	}
	for i := range taskLimitPeer + 5 {
		if r, _ := reason(t, propose(t, ctx, friend, prov, unknown(100+i))); r != "agent nicht angeboten" {
			t.Fatalf("vertrauter, auftrag %d: %q", i, r)
		}
	}
}

// Ungültige Rahmen und Nachrichten: Der Anbieter beendet die Verbindung
// ohne Antwort und ohne das Modell aufzurufen.
func TestProviderDropsInvalidMessages(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := newTestNode(t, ctx, nil)
	prov, tp := newProvider(t, ctx, nil)
	connect(t, ctx, c, prov)
	other, _ := identity.New()

	seal := func(id *identity.Identity, typ protocol.MsgType, ttl time.Duration, p any) []byte {
		env, err := protocol.Seal(id, typ, "t-roh", ttl, p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(env)
		return append(b, '\n')
	}
	replayed := seal(c.id, protocol.TaskPropose, time.Minute, chat(func(p *protocol.ProposePayload) { p.SubtaskID = "replay" }))
	tampered := seal(c.id, protocol.TaskPropose, time.Minute, chat(nil))
	tampered = []byte(strings.Replace(string(tampered), `"task_id":"t-roh"`, `"task_id":"t-anders"`, 1))

	// raw schreibt data auf einen neuen Stream und liefert die erste Antwort.
	raw := func(data []byte) *protocol.Envelope {
		s, err := c.newTaskStream(ctx, prov.ID())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		go func() { _, _ = s.Write(data) }()
		return first(t, c.incoming(s, prov.ID()))
	}
	// Ein gültiger Auftrag wird angenommen, derselbe noch einmal nicht.
	if env := raw(replayed); env == nil || env.Type != protocol.TaskAccept {
		t.Fatalf("gültige nachricht nicht angenommen: %+v", env)
	}
	runs := tp.runs.Load()
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"wiederholt (replay)", replayed},
		{"fremder absender", seal(other, protocol.TaskPropose, time.Minute, chat(nil))},
		{"abgelaufen", seal(c.id, protocol.TaskPropose, -time.Second, chat(nil))},
		{"nach der signatur verändert", tampered},
		{"kein json", []byte("kein json\n")},
		// Gültig signiert, nur zu groß: Ohne Größengrenze würde er angenommen.
		{"zu groß", seal(c.id, protocol.TaskPropose, time.Minute, chat(func(p *protocol.ProposePayload) {
			p.SubtaskID, p.Messages[0].Content = "gross", strings.Repeat("a", maxMsgBytes)
		}))},
		{"falsche erste nachricht", seal(c.id, protocol.TaskAccept, time.Minute, protocol.AcceptPayload{SubtaskID: "s1"})},
	} {
		if env := raw(c.data); env != nil {
			t.Errorf("%s: antwort %s", c.name, env.Type)
		}
	}
	// Der Replay-Fall könnte noch rechnen; danach darf nichts mehr dazukommen.
	time.Sleep(200 * time.Millisecond)
	if n := tp.runs.Load(); n != runs {
		t.Fatalf("modell nach ungültigen nachrichten %d mal aufgerufen", n-runs)
	}
}

// Mehr als maxStreamsPeer gleichzeitige Streams eines Peers verwirft der
// Anbieter sofort (spec/p2p-layer.md § 8).
func TestProviderStreamLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := newTestNode(t, ctx, nil)
	prov, _ := newProvider(t, ctx, nil)
	connect(t, ctx, c, prov)

	// Offene Streams ohne Nachricht: Der Anbieter wartet auf TASK_PROPOSE.
	for range maxStreamsPeer {
		s, err := c.newTaskStream(ctx, prov.ID())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Reset()
		// Eine angefangene Zeile öffnet den Stream beim Anbieter, der dann
		// auf ihr Ende wartet.
		if _, err := s.Write([]byte("{")); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool {
		prov.mu.Lock()
		defer prov.mu.Unlock()
		return prov.streams[c.ID()] == maxStreamsPeer
	})
	s, err := c.newTaskStream(ctx, prov.ID())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_ = c.send(s, protocol.TaskPropose, "t-zuviel", chat(nil))
	_ = s.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := bufio.NewReader(s).ReadByte(); err == nil {
		t.Fatal("stream über der grenze nicht verworfen")
	} else if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "deadline") {
		t.Fatal("stream über der grenze hängt, statt verworfen zu werden")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("bedingung nicht erreicht")
}
