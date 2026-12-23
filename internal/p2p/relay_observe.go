// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"io"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"
	pbv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/pb"
	circuitproto "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/util"
	"google.golang.org/protobuf/proto"
)

// Beobachtung des Relay-Dienstes für die Relay-Quittungen (spec/credit.md
// § 6.2): circuitv2 bietet keinen Hook für Reservierungen und vermittelte
// Verbindungen. Also sitzt ein eigener Handler auf dem Hop-Protokoll und
// liest die erste Nachricht der Anfrage mit – die Adresse des Kunden steht im
// Klartext darin. Die Bytes der Nachricht werden zu einem zweiten, gleichen
// Reader gelegt, damit die Anfrage den Dienst unverändert erreicht, wie es
// ohne die Zählung der Fall wäre.

// newObservedRelay: ein Relay-Dienst, dessen Reservierungen und vermittelte
// Verbindungen für die Relay-Quittungen mitgezählt werden.
func newObservedRelay(h host.Host, n *Node, opts ...relay.Option) (*relay.Relay, error) {
	r, err := relay.New(h, opts...)
	if err != nil {
		return nil, err
	}
	// Der eigentliche Handler des Dienstes, bevor der Beobachter ihn verdeckt.
	var serve network.StreamHandler
	if hasHopHandler(h) {
		serve = hopHandler(h)
	}
	m := h.Mux()
	m.RemoveHandler(lp2pproto.ID(circuitproto.ProtoIDv2Hop))
	m.AddHandler(lp2pproto.ID(circuitproto.ProtoIDv2Hop), func(_ lp2pproto.ID, rwc io.ReadWriteCloser) error {
		s, ok := rwc.(network.Stream)
		if !ok {
			return nil
		}
		if serve == nil {
			// Ohne Dienst-Handler ist die Anfrage verloren; schließen statt hängen.
			_ = s.Reset()
			return nil
		}
		// Der Muxer schließt den Stream erst, wenn wir zurückkehren; also
		//warten wir die Bearbeitung ab.
		observeHop(n, s, serve)
		return nil
	})
	return r, nil
}

// hasHopHandler: meldet der Muxer einen Handler für das Hop-Protokoll?
func hasHopHandler(h host.Host) bool {
	for _, p := range h.Mux().Protocols() {
		if p == lp2pproto.ID(circuitproto.ProtoIDv2Hop) {
			return true
		}
	}
	return false
}

// hopHandler: der Handler, der auf dem Hop-Protokoll eingetragen ist, ohne
// ihn abzumelden. Negotiate liefert ihn an einer Attrappe, die die Verhandlung
// wie ein Gegenüber führt.
func hopHandler(h host.Host) network.StreamHandler {
	probe := &hopProbe{}
	probe.cond = sync.NewCond(&probe.mu)
	_, hf, err := h.Mux().Negotiate(probe)
	if err != nil || hf == nil {
		return nil
	}
	return func(s network.Stream) { _ = hf(lp2pproto.ID(circuitproto.ProtoIDv2Hop), s) }
}

// hopProbe: Stream-Attrappe für Negotiate. Sie wartet, bis der Verhandler
// schreibt, spiegelt die Begrüßung und fragt dann das Hop-Protokoll an; die
// Antwort des Verhandlers lässt ihn den eingetragenen Handler zurückgeben.
type hopProbe struct {
	mu    sync.Mutex
	cond  *sync.Cond
	read  []byte
	sawMS bool
	done  bool
}

func (p *hopProbe) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.read) == 0 && !p.done {
		p.cond.Wait()
	}
	if len(p.read) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.read)
	p.read = p.read[n:]
	return n, nil
}

func (p *hopProbe) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.sawMS {
		// Der Verhandler hat seine Begrüßung geschrieben; wir spiegeln sie
		// und fragen das Hop-Protokoll an.
		p.sawMS = true
		p.read = append(p.read, msLine(multistreamProtocolID)...)
		p.read = append(p.read, msLine(string(circuitproto.ProtoIDv2Hop))...)
	} else {
		// Der Verhandler hat unsere Anfrage bestätigt; damit ist die
		// Verhandlung beendet.
		p.done = true
	}
	p.cond.Broadcast()
	return len(b), nil
}

func (p *hopProbe) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done = true
	p.cond.Broadcast()
	return nil
}

const multistreamProtocolID = "/multistream/1.0.0"

// msLine: eine Verhandlerzeile <varint(länge incl. \n)><text>\n.
func msLine(text string) []byte {
	return append(varintBytes(uint64(len(text)+1)), []byte(text+"\n")...)
}

// multistreamLine: eine Verhandlungszeile \n<laenge><text>\n.
func multistreamLine(s string) []byte {
	return multistreamACK([]byte(s))
}

// multistreamACK: die Antwort auf eine Protokollanfrage: \n<laenge><protokoll>\n.
func multistreamACK(line []byte) []byte {
	out := []byte("\n")
	n := len(line)
	for n >= 0x80 {
		out = append(out, byte(n)|0x80)
		n >>= 7
	}
	out = append(out, byte(n))
	out = append(out, line...)
	return append(out, '\n')
}

// trimMultistreamLine: \n<laenge><protokoll>\n zu protokoll.
func trimMultistreamLine(b []byte) []byte {
	s := b
	if len(s) > 0 && s[0] == '\n' {
		s = s[1:]
	}
	// Längen-Varint überspringen
	i := 0
	for i < len(s) && s[i]&0x80 != 0 {
		i++
	}
	if i < len(s) {
		i++
	}
	s = s[i:]
	if len(s) > 0 && s[len(s)-1] == '\n' {
		s = s[:len(s)-1]
	}
	return s
}

// observeHop: liest die Hop-Anfrage mit, zählt den Kunden und lässt sie dann
// vom eigentlichen Relay-Dienst beantworten, als wäre nichts gelesen worden.
func observeHop(n *Node, s network.Stream, serve network.StreamHandler) {
	// Erste Bytes dürfen etwas brauchen. Beim Lesen setzt circuitv2 die Frist
	// selbst; danach gilt eine lange Frist, damit eine ruhende Vermittlung
	// nicht beim Nachlesen abbricht.
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	msg, raw, err := readHopMessage(s)
	if err != nil {
		writeHopStatus(s, pbv2.Status_MALFORMED_MESSAGE)
		return
	}
	n.observeHopMessage(msg, s.Conn().RemotePeer())
	// circuitv2 setzt die Lesefrist erst, wenn es die Nachricht selbst liest;
	// bis dahin darf nichts abbrechen.
	_ = s.SetDeadline(time.Time{})
	// Die Anfrage muss den Dienst unverändert erreichen: Der Dienst liest sie
	// aus einem zweiten Reader, der die Bytes von vorn bringt.
	ps := &replayedStream{Stream: s, prefix: append(varintBytes(uint64(len(raw))), raw...)}
	serve(ps)
}

// readHopMessage: liest eine delimierte Hop-Nachricht und gibt die rohen
// Bytes zurück, damit sie vorgespielt werden können.
func readHopMessage(r io.Reader) (*pbv2.HopMessage, []byte, error) {
	rd := util.NewDelimitedReader(r, maxHopMessageSize)
	defer rd.Close()
	var msg pbv2.HopMessage
	if err := rd.ReadMsg(&msg); err != nil {
		return nil, nil, err
	}
	raw, err := proto.Marshal(&msg)
	if err != nil {
		return nil, nil, err
	}
	return &msg, raw, nil
}

// writeHopStatus: eine Statusantwort, wie circuitv2 sie bei einer unlesbaren
// Nachricht schreibt.
func writeHopStatus(s network.Stream, status pbv2.Status) {
	w := util.NewDelimitedWriter(s)
	_ = w.WriteMsg(&pbv2.HopMessage{Type: pbv2.HopMessage_STATUS.Enum(), Status: status.Enum()})
	_ = w.Close()
}

// replayedStream: ein Stream, dessen erste Nachricht erneut gelesen werden
// kann. Solange der Vorrat reicht, liest der Empfänger daraus; circuitv2
// liest die Nachricht damit ein zweites Mal und weiß von nichts.
type replayedStream struct {
	network.Stream
	prefix []byte
	pos    int
}

func (p *replayedStream) Read(b []byte) (int, error) {
	if p.pos < len(p.prefix) {
		n := copy(b, p.prefix[p.pos:])
		p.pos += n
		return n, nil
	}
	return p.Stream.Read(b)
}

// varintBytes: das Längen-Präfix, das util.DelimitedReader erwartet.
func varintBytes(n uint64) []byte {
	var out []byte
	for n >= 0x80 {
		out = append(out, byte(n)|0x80)
		n >>= 7
	}
	return append(out, byte(n))
}

// maxHopMessageSize: Grenze wie in circuitv2 (relay.maxMessageSize).
const maxHopMessageSize = 4096

// observeHopMessage: wertet eine gelesene Hop-Anfrage aus und zählt sie dem
// Kunden zu (spec/credit.md § 6.2).
func (n *Node) observeHopMessage(msg *pbv2.HopMessage, remote peer.ID) {
	switch msg.GetType() {
	case pbv2.HopMessage_RESERVE:
		// Die Zählung der Reservierungszeit beginnt mit dem Platz des Kunden
		// (spec/credit.md § 6.2), genau wie die eigene Zählung beim Kunden.
		n.observeReserve(remote)
	case pbv2.HopMessage_CONNECT:
		p := msg.GetPeer()
		if p == nil || len(p.GetId()) == 0 {
			return
		}
		pid, err := peer.IDFromBytes(p.GetId())
		if err != nil {
			return
		}
		n.markRelayServed(pid)
		// Die vermittelte Verbindung zählt dem Kunden, der den Platz hatte.
		if a := n.servedAccountOf(pid); a != nil {
			a.addCircuit()
		} else if a := n.servedAccountOf(remote); a != nil {
			a.addCircuit()
		}
	}
}
