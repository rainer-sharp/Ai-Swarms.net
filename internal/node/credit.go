// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"time"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

func creditParams(c config.Credit) credit.Params {
	return credit.Params{HalfLifeD: c.HalfLifeD, NewcomerUnits: c.NewcomerUnits, Growth: c.Growth, MaxUnits: c.MaxUnits}
}

// receiptRetention: was der Quittungsspeicher behält (spec/credit.md § 3).
// Ohne Angabe acht Halbwertszeiten: danach zählt eine Quittung im Kredit
// weniger als 0,4 %; ohne Verblassen ohne Altersgrenze.
func receiptRetention(c config.Credit) receipt.Retention {
	d := c.ReceiptRetentionD
	if d == 0 {
		d = 8 * c.HalfLifeD
	}
	return receipt.Retention{MaxAge: time.Duration(d * float64(24*time.Hour)), MaxCount: c.MaxReceipts}
}

// CreditJSON zeigt die Konten je Peer (GET /api/credit, spec/credit.md).
// Jede Identität dieses Knotens (eine je Netz) führt eigene Konten;
// ausgenommen sind Peers, die die Grenze in diesem Netz nicht trifft
// (vertraute, privates Netz, Mitglieder außer bei credit.members).
func (n *Node) CreditJSON() any {
	now := time.Now()
	accounts := []credit.Account{}
	for _, pn := range n.Nets {
		exempt := func(s string) bool {
			id, err := peer.Decode(s)
			return err == nil && pn.CreditExempt(id)
		}
		for _, a := range n.credit.Accounts(pn.ID().String(), now, exempt) {
			a.Network = pn.NetworkID()
			accounts = append(accounts, a)
		}
	}
	out := map[string]any{"stage": 3, "enforced": n.Cfg.Credit.Enforce, "params": n.credit.Params(),
		"unchoke_share": n.Cfg.Credit.UnchokeShare, "accounts": accounts}
	if n.bonuses != nil {
		// Gebuchte Boni je Anlass (spec/credit.md § 6.1).
		out["bonuses"] = n.bonuses.Totals()
	}
	if n.creditGate != nil {
		// Zeitbudget für Fremde und Peers jenseits ihrer Grenze, in Slot-Sekunden.
		b, c := n.creditGate.Budget()
		out["unchoke_budget_s"], out["unchoke_budget_max_s"] = b, c
	}
	return out
}
