// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
)

// TestJobKeepsDomain: Das genannte Fachgebiet geht mit an den Koordinator.
func TestJobKeepsDomain(t *testing.T) {
	n := &Node{Cfg: config.Config{}}
	jr := n.jobRequest(orchestrator.Request{Domain: "domain.law"})
	if got := n.requestFromJob(jr).Domain; got != "domain.law" {
		t.Fatalf("gebiet %q", got)
	}
}
