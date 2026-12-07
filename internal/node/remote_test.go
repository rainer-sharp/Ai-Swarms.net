// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"net"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// TestRemoteBackend: Nur Server auf anderen Rechnern sind von der
// RAM-Reserve ausgenommen; im Zweifel gilt ein Server als lokal.
func TestRemoteBackend(t *testing.T) {
	cases := map[string]bool{
		"http://127.0.0.1:11434/v1":       false,
		"http://localhost:8080/v1":        false,
		"http://[::1]:8000/v1":            false,
		"http://0.0.0.0:11434/v1":         false,
		"http://192.0.2.10:11434/v1":      true, // Dokumentationsnetz, nie eine eigene Adresse
		"http://[2001:db8::7]:11434/v1":   true,
		"http://nicht-da.invalid:1234/v1": false,
		"kein url":                        false,
	}
	if addrs, _ := net.InterfaceAddrs(); len(addrs) > 0 {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
				cases["http://"+n.IP.String()+":11434/v1"] = false // eigene Adresse
				break
			}
		}
	}
	for u, want := range cases {
		if got := remoteBackend(u); got != want {
			t.Errorf("remoteBackend(%q) = %v, erwartet %v", u, got, want)
		}
	}
}

// TestRemoteBackendSkipsRAMReserve: Ein entfernter Server gilt wie preloaded.
func TestRemoteBackendSkipsRAMReserve(t *testing.T) {
	l := NewLocal([]config.Backend{
		{Name: "hier", URL: "http://127.0.0.1:11434/v1", Models: []config.Model{{Name: "a"}}},
		{Name: "dort", URL: "http://192.0.2.10:11434/v1", Models: []config.Model{{Name: "b"}}},
		{Name: "vllm", URL: "http://127.0.0.1:8000/v1", Preloaded: true, Models: []config.Model{{Name: "c"}}},
	}, nil)
	for id, want := range map[string]bool{"hier/a": false, "dort/b": true, "vllm/c": true} {
		if got := l.agents[id].preloaded; got != want {
			t.Errorf("%s: preloaded %v, erwartet %v", id, got, want)
		}
	}
}
