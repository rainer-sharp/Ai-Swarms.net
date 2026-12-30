// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

//go:build soak

package main

import (
	"log/slog"
	"net"
	"net/http"
	_ "net/http/pprof" // meldet sich am DefaultServeMux an, den sonst niemand bedient
	"os"
)

// Nur im Test-Build des Langzeittests (go build -tags soak,
// bench/scripts/soak_hw.py), nie im Release: pprof unter SWARMAINET_PPROF,
// nur auf einer Loopback-Adresse.
func init() {
	addr := os.Getenv("SWARMAINET_PPROF")
	if addr == "" {
		return
	}
	host, _, err := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		slog.Error("SWARMAINET_PPROF braucht eine loopback-adresse mit port", "wert", addr)
		os.Exit(2)
	}
	go func() {
		slog.Error("pprof beendet", "err", http.ListenAndServe(addr, nil))
	}()
}
