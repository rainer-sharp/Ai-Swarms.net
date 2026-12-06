// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"time"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
)

// CreditJSON zeigt die Konten je Peer (GET /api/credit, spec/credit.md
// Stufe 1). Jede Identität dieses Knotens (eine je Netz) führt eigene
// Konten; ausgenommen sind Peers, denen das Netz vertraut (eigene, vertraute,
// privates Netz, Mitglieder).
func (n *Node) CreditJSON() any {
	c := n.Cfg.Credit
	p := credit.Params{HalfLifeD: c.HalfLifeD, NewcomerUnits: c.NewcomerUnits, Growth: c.Growth, MaxUnits: c.MaxUnits}
	all := n.Receipts.All()
	now := time.Now()
	accounts := []credit.Account{}
	for _, pn := range n.Nets {
		exempt := func(s string) bool {
			id, err := peer.Decode(s)
			return err == nil && pn.Trusted(id)
		}
		for _, a := range credit.Accounts(all, pn.ID().String(), now, p, exempt) {
			a.Network = pn.NetworkID()
			accounts = append(accounts, a)
		}
	}
	return map[string]any{"stage": 1, "enforced": false, "params": p, "accounts": accounts}
}
