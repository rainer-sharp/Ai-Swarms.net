// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"encoding/binary"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	lp2pproto "github.com/libp2p/go-libp2p/core/protocol"
	pbv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/pb"
	circuitproto "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	"google.golang.org/protobuf/proto"
)

// Beobachtung des Relay-Dienstes für die Relay-Quittungen (spec/credit.md
// § 6.2): circuitv2 meldet nicht, wem es einen Platz gab. Eine Hülle um den
// Host fängt deshalb den Handler ab, den der Dienst einträgt, und liest auf
// jedem Stream die erste Anfrage und die erste Antwort mit. Der Dienst
// selbst liest und schreibt unverändert.

// newObservedRelay: ein Relay-Dienst, dessen erteilte Reservierungen und
// vermittelte Verbindungen für die Relay-Quittungen gezählt werden.
func newObservedRelay(h host.Host, n *Node, opts ...relay.Option) (*relay.Relay, error) {
	return relay.New(&hopObserver{Host: h, n: n}, opts...)
}

// hopObserver: Host, der den Handler des Hop-Protokolls umhüllt.
type hopObserver struct {
	host.Host
	n *Node
}

func (o *hopObserver) SetStreamHandler(pid lp2pproto.ID, serve network.StreamHandler) {
	if pid == circuitproto.ProtoIDv2Hop {
		inner := serve
		serve = func(s network.Stream) {
			t := &tappedStream{Stream: s}
			inner(t)
			// Beim Rücksprung ist die Antwort geschrieben. Gezählt wird nur,
			// was der Dienst erteilt hat.
			o.n.observeHop(s.Conn().RemotePeer(), t.in.message(), t.out.message())
		}
	}
	o.Host.SetStreamHandler(pid, serve)
}

// observeHop wertet Anfrage und Antwort eines Hop-Streams aus.
func (n *Node) observeHop(from peer.ID, req, resp *pbv2.HopMessage) {
	if req == nil || resp == nil || resp.GetStatus() != pbv2.Status_OK {
		return
	}
	switch req.GetType() {
	case pbv2.HopMessage_RESERVE:
		n.relayGranted(from, time.Unix(int64(resp.GetReservation().GetExpire()), 0))
	case pbv2.HopMessage_CONNECT:
		// Die Verbindung zählt dem Kunden, der den Platz hat: dem Ziel.
		if p, err := peer.IDFromBytes(req.GetPeer().GetId()); err == nil {
			n.relayCircuit(p)
		}
	}
}

// tappedStream merkt sich je Richtung nur die erste Nachricht. Danach laufen
// vermittelte Daten über denselben Stream; sie bleiben nicht im Speicher.
type tappedStream struct {
	network.Stream
	in, out firstMessage
}

func (t *tappedStream) Read(b []byte) (int, error) {
	n, err := t.Stream.Read(b)
	t.in.add(b[:n])
	return n, err
}

func (t *tappedStream) Write(b []byte) (int, error) {
	n, err := t.Stream.Write(b)
	t.out.add(b[:n])
	return n, err
}

// maxHopMessageSize: Grenze wie in circuitv2 (relay.maxMessageSize).
const maxHopMessageSize = 4096

// firstMessage sammelt die erste Nachricht <uvarint länge><protobuf>.
type firstMessage struct {
	mu   sync.Mutex // vermittelte Daten schreibt circuitv2 aus eigenen Goroutinen
	buf  []byte
	done bool
	msg  *pbv2.HopMessage
}

func (f *firstMessage) add(b []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return
	}
	f.buf = append(f.buf, b[:min(len(b), maxHopMessageSize+binary.MaxVarintLen64-len(f.buf))]...)
	size, k := binary.Uvarint(f.buf)
	switch {
	case k < 0 || size > maxHopMessageSize: // keine Hop-Nachricht
	case k == 0 || len(f.buf)-k < int(size):
		return // noch unvollständig
	default:
		var m pbv2.HopMessage
		if proto.Unmarshal(f.buf[k:k+int(size)], &m) == nil {
			f.msg = &m
		}
	}
	f.done, f.buf = true, nil
}

// message: die Nachricht; nil, wenn keine lesbare ankam.
func (f *firstMessage) message() *pbv2.HopMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.msg
}
