// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/gateway"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/node"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/remote"
)

// hubBackend ergänzt den Status des Knotens um den Fernzugriff (§ 7.4 von
// spec/remote-access.md); alle anderen Methoden sind die des Knotens.
type hubBackend struct {
	*node.Node
	remote *remote.Server
	tls    *remote.TLS // nil: HTTP
	mu     sync.Mutex
	listen []string // Adressen, auf denen der Hub lauscht (host:port)
}

func (h *hubBackend) urls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return urlsFor(h.listen, h.tls != nil)
}

func (h *hubBackend) StatusJSON() any {
	raw, err := json.Marshal(h.Node.Status())
	if err != nil {
		return h.Node.Status()
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return h.Node.Status()
	}
	clients, failed := h.remote.Status()
	m["remote"] = map[string]any{"listen": h.urls(), "tls": h.tls.Info(), "clients": clients, "failed_attempts": failed}
	return m
}

// rescanEvery: so oft sucht der Hub nach privaten Adressen, die nach seinem
// Start dazugekommen sind, etwa die Docker-Brücke, wenn Docker später startet.
const rescanEvery = 30 * time.Second

// startRemote öffnet die Fernadressen (spec/remote-access.md § 3) und liefert
// das Backend für die Verwaltungsadresse, dessen Status sie nennt.
func startRemote(ctx context.Context, cfg config.Config, n *node.Node) (gateway.Backend, error) {
	if !cfg.Remote.Enabled {
		return n, nil
	}
	rs, err := remote.New(cfg.Node.DataDir)
	if err != nil {
		return nil, err
	}
	addrs, warnings, err := remote.Resolve(cfg.Remote.Listen, net.InterfaceAddrs)
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		slog.Warn("fernzugriff: " + w)
	}
	host, _ := os.Hostname()
	tlsCfg, err := remote.NewTLS(cfg.Remote, cfg.Node.DataDir, host)
	if err != nil {
		return nil, err
	}
	hub := &hubBackend{Node: n, remote: rs, tls: tlsCfg}
	api := rs.Handler(gateway.APIHandler(hub))
	failed := map[string]bool{}
	open := func(a string) {
		hub.mu.Lock()
		done := slices.Contains(hub.listen, a)
		hub.mu.Unlock()
		if done {
			return
		}
		ln, err := net.Listen("tcp", a)
		if err != nil {
			if !failed[a] { // nur einmal melden, nicht bei jeder Suche
				slog.Warn("fernzugriff: adresse nicht verfügbar", "adresse", a, "err", err)
				failed[a] = true
			}
			return
		}
		if tlsCfg != nil {
			// Bei auto braucht das Zertifikat auch die neue Adresse.
			hub.mu.Lock()
			all := append(slices.Clone(hub.listen), a)
			hub.mu.Unlock()
			if err := tlsCfg.SetAddrs(all); err != nil {
				ln.Close()
				slog.Error("fernzugriff: kein zertifikat für die adresse", "adresse", a, "err", err)
				return
			}
			ln = tls.NewListener(ln, tlsCfg.Config())
		}
		srv := &http.Server{Handler: api, ReadHeaderTimeout: 10 * time.Second}
		go func() {
			<-ctx.Done()
			sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(sctx)
		}()
		go func() {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("fernzugriff beendet", "adresse", a, "err", err)
			}
		}()
		hub.mu.Lock()
		hub.listen = append(hub.listen, a)
		hub.mu.Unlock()
		slog.Info("fernzugriff auf die OpenAI-API", "adresse", urlsFor([]string{a}, tlsCfg != nil)[0])
	}
	for _, a := range addrs {
		open(a)
	}
	// Später erscheinende Adressen nachholen (§ 3.4); feste Adressen ebenso.
	go func() {
		t := time.NewTicker(rescanEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if addrs, _, err := remote.Resolve(cfg.Remote.Listen, net.InterfaceAddrs); err == nil {
					for _, a := range addrs {
						open(a)
					}
				}
			}
		}
	}()
	if len(hub.urls()) == 0 {
		slog.Warn("fernzugriff eingeschaltet, aber noch keine adresse verfügbar; neue adressen werden alle 30 s gesucht")
	}
	if tlsCfg == nil {
		slog.Warn("fernzugriff ohne TLS: anfragen, antworten und schlüssel gehen im klartext durch das lokale netz")
	} else if info := tlsCfg.Info(); info["ca_file"] != nil {
		slog.Info("fernzugriff mit TLS; clients vertrauen der eigenen zertifizierungsstelle", "datei", info["ca_file"], "sha256", info["ca_sha256"])
	}
	if clients, _ := rs.Status(); len(clients) == 0 {
		slog.Warn("fernzugriff: noch keine clients; anlegen mit `swarmainet client add NAME`")
	}
	return hub, nil
}

const clientUsage = `aufruf:
  swarmainet client add [-config PFAD] [-privacy KLASSE] [-parallel N] [-qr] NAME
                         legt einen client an und zeigt seinen schlüssel einmal
  swarmainet client list [-config PFAD]
  swarmainet client revoke [-config PFAD] NAME
KLASSE: local, trusted (standard), reduced, public – die offenste, die der client nutzen darf`

// cmdClient verwaltet die Clients des Fernzugriffs (spec/remote-access.md § 4).
func cmdClient(args []string, defaultCfg string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(clientUsage)
	}
	fs := flag.NewFlagSet("client", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cfgPath := fs.String("config", defaultCfg, "Konfigurationsdatei")
	privacy := fs.String("privacy", "trusted", "offenste erlaubte Freigabeklasse")
	parallel := fs.Int("parallel", remote.DefaultParallel, "gleichzeitige Anfragen")
	showQR := fs.Bool("qr", false, "Schlüssel zusätzlich als QR-Code")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("%w\n%s", err, clientUsage)
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	dir := cfg.Node.DataDir
	switch args[0] {
	case "add":
		if fs.NArg() != 1 {
			return errors.New(clientUsage)
		}
		key, err := remote.AddClient(dir, fs.Arg(0), protocol.PrivacyClass(*privacy), *parallel, time.Now())
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Client %q angelegt (Freigabeklasse %s, höchstens %d Anfragen zugleich).\n\n", fs.Arg(0), *privacy, *parallel)
		fmt.Fprintf(out, "API-Schlüssel (wird nur jetzt angezeigt):\n  %s\n\n", key)
		if *showQR {
			if err := printQR(out, key); err != nil {
				return err
			}
		}
		urls := remoteURLs(cfg)
		if len(urls) > 0 {
			fmt.Fprintf(out, "In der Anwendung als OpenAI-Endpunkt eintragen: %s\n", strings.Join(urls, " oder "))
		}
		if !cfg.Remote.Enabled {
			fmt.Fprintln(out, "Hinweis: remote.enabled ist aus; der Schlüssel gilt erst, wenn der Fernzugriff eingeschaltet ist.")
		}
		if cfg.Remote.TLSMode() == "auto" {
			fmt.Fprintf(out, "TLS mit eigener Zertifizierungsstelle: der Client muss %s vertrauen.\n", filepath.Join(dir, remote.CAFile))
		}
		return nil
	case "revoke":
		if fs.NArg() != 1 {
			return errors.New(clientUsage)
		}
		if err := remote.RevokeClient(dir, fs.Arg(0)); err != nil {
			return err
		}
		fmt.Fprintf(out, "Client %q widerrufen; ein laufender Knoten lehnt den Schlüssel ab sofort ab.\n", fs.Arg(0))
		return nil
	case "list":
		cs, err := remote.LoadClients(dir)
		if err != nil {
			return err
		}
		if len(cs) == 0 {
			fmt.Fprintln(out, "Keine Clients. Anlegen mit: swarmainet client add NAME")
			return nil
		}
		usage := runningClients(cfg)
		tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tKLASSE\tPARALLEL\tANGELEGT\tANFRAGEN\tZULETZT")
		for _, c := range cs {
			req, last := "-", "-"
			if u, ok := usage[c.Name]; ok {
				req = fmt.Sprint(u.Requests)
				if u.LastUsed != nil {
					last = u.LastUsed.Local().Format("2006-01-02 15:04")
				}
			}
			fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\t%s\n", c.Name, c.Privacy, c.MaxParallel, c.Created.Local().Format("2006-01-02"), req, last)
		}
		return tw.Flush()
	}
	return errors.New(clientUsage)
}

// remoteURLs: Endpunkte, die die Konfiguration erwarten lässt.
func remoteURLs(cfg config.Config) []string {
	addrs, _, err := remote.Resolve(cfg.Remote.Listen, net.InterfaceAddrs)
	if err != nil {
		return nil
	}
	return urlsFor(addrs, cfg.Remote.TLSMode() != "off")
}

// runningClients holt die Nutzung je Client vom laufenden Knoten; läuft er
// nicht, bleibt die Spalte leer.
func runningClients(cfg config.Config) map[string]remote.ClientStatus {
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + cfg.Node.Gateway + "/api/status")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var st struct {
		Remote struct {
			Clients []remote.ClientStatus `json:"clients"`
		} `json:"remote"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&st) != nil {
		return nil
	}
	m := map[string]remote.ClientStatus{}
	for _, c := range st.Remote.Clients {
		m[c.Name] = c
	}
	return m
}
