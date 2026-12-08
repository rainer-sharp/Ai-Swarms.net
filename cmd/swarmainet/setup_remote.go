// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/remote"
)

// remoteSetup: was der Schritt Fernzugriff für die Zusammenfassung liefert.
type remoteSetup struct {
	urls   []string
	client string
	key    string // leer: kein neuer Schlüssel
	caFile string // bei TLS auto: an Clients weitergeben
	caSHA  string
}

// setupRemote fragt nach dem Fernzugriff aus dem lokalen Netz
// (spec/remote-access.md § 9) und ändert in der Datei nur den Abschnitt
// remote:; Kommentare und alle anderen Einstellungen bleiben.
func setupRemote(e *setupEnv, path string, cfg *config.Config) (*remoteSetup, error) {
	fmt.Fprintln(e.out, "\n== Fernzugriff")
	if cfg.Remote.Enabled {
		addrs, _, err := remote.Resolve(cfg.Remote.Listen, e.ifaceAddrs)
		if err != nil {
			return nil, err
		}
		fmt.Fprintln(e.out, "Fernzugriff aus dem lokalen Netz ist eingeschaltet; Clients verwalten mit `swarmainet client`.")
		res := &remoteSetup{}
		// TLS nachträglich: vorhandene Clients müssen dann auf https umstellen.
		if cfg.Remote.TLSMode() == "off" {
			fmt.Fprintln(e.out, "Die Verbindungen sind nicht verschlüsselt. Mit TLS müssen vorhandene Clients auf https://")
			fmt.Fprintln(e.out, "umstellen und einmal der Zertifizierungsstelle dieses Hubs vertrauen.")
			if e.yes("TLS jetzt einschalten?", false) {
				if err := config.UpdateSection(path, "remote", map[string]any{"tls": "auto"}); err != nil {
					return nil, err
				}
				cfg.Remote.TLS = "auto"
			}
		}
		if err := caInfo(cfg, res); err != nil {
			return nil, err
		}
		res.urls = urlsFor(addrs, cfg.Remote.TLSMode() != "off")
		return res, nil
	}
	if len(cfg.Node.Networks) > 0 {
		fmt.Fprintln(e.out, "Fernzugriff gibt es nur für Instanzen mit genau einem Schwarmnetz; diese hat mehrere.")
		return nil, nil
	}
	own, _, err := remote.Resolve([]string{"private:1"}, e.ifaceAddrs)
	if err != nil || len(own) == 0 {
		fmt.Fprintln(e.out, "Dieser Rechner hat keine private Adresse im lokalen Netz; Fernzugriff nicht möglich.")
		return nil, nil
	}
	var ips []string
	for _, a := range own {
		h, _, _ := net.SplitHostPort(a)
		ips = append(ips, h)
	}
	fmt.Fprintln(e.out, "Andere Geräte, Container und Agenten im lokalen Netz können diesen Knoten mit einem")
	fmt.Fprintln(e.out, "eigenen API-Schlüssel nutzen; die Verwaltung bleibt auf diesem Rechner.")
	if !e.yes("Zugriff aus dem lokalen Netz mit Schlüssel erlauben?", false) {
		return nil, nil
	}
	fmt.Fprintf(e.out, "Private Adressen dieses Rechners: %s\n", strings.Join(ips, ", "))
	reserved := map[int]bool{}
	for _, p := range configPorts(*cfg) {
		reserved[p] = true
	}
	_, gw, _ := net.SplitHostPort(cfg.Node.Gateway)
	gwPort, _ := strconv.Atoi(gw)
	def := freePort(e, gwPort+1, reserved, false)
	var port int
	for {
		port, err = strconv.Atoi(e.ask("Port", strconv.Itoa(def)))
		if err == nil && port > 0 && port < 65536 && !reserved[port] {
			break
		}
		fmt.Fprintln(e.out, "  Bitte einen freien Port eingeben, nicht den der Verwaltung oder des Netzes.")
	}
	listen := []string{"private:" + strconv.Itoa(port)}
	fmt.Fprintln(e.out, "Verschlüsseln schützt Anfragen und Schlüssel im lokalen Netz; jeder Client muss dann")
	fmt.Fprintln(e.out, "einmal einer Datei dieses Hubs vertrauen (eigene Zertifizierungsstelle).")
	mode := "off"
	if e.yes("Verbindungen mit TLS verschlüsseln?", false) {
		mode = "auto"
	}
	if err := config.UpdateSection(path, "remote", map[string]any{"enabled": true, "listen": listen, "tls": mode}); err != nil {
		return nil, err
	}
	cfg.Remote = config.Remote{Enabled: true, Listen: listen, TLS: mode}

	res := &remoteSetup{}
	if err := caInfo(cfg, res); err != nil {
		return nil, err
	}
	for {
		name := e.ask("Name des ersten Clients (z. B. open-webui, laptop)", "standard")
		key, err := remote.AddClient(cfg.Node.DataDir, name, "", 0, time.Now())
		if err == nil {
			res.client, res.key = name, key
			break
		}
		fmt.Fprintf(e.out, "  %v\n", err)
	}
	addrs, _, err := remote.Resolve(listen, e.ifaceAddrs)
	if err != nil {
		return nil, err
	}
	res.urls = urlsFor(addrs, mode != "off")
	return res, nil
}

func urlsFor(addrs []string, https bool) []string {
	scheme := "http://"
	if https {
		scheme = "https://"
	}
	var out []string
	for _, a := range addrs {
		out = append(out, scheme+a+"/v1")
	}
	return out
}

// showRemote zeigt Endpunkte und den neuen Schlüssel – nur dieses eine Mal.
func showRemote(e *setupEnv, r *remoteSetup, exe, path string) {
	if r == nil {
		return
	}
	fmt.Fprintf(e.out, "\nFernzugriff:   %s\n", strings.Join(r.urls, "  "))
	if r.key != "" {
		fmt.Fprintf(e.out, "API-Schlüssel für %q (wird nur jetzt angezeigt):\n  %s\n", r.client, r.key)
		if e.yes("Schlüssel zusätzlich als QR-Code zeigen?", false) {
			_ = printQR(e.out, r.key)
		}
	}
	fmt.Fprintf(e.out, "Weitere Clients: %s\n", e.cmdLine(exe, "client", "add", "-config", path, "NAME"))
	if r.caFile != "" {
		fmt.Fprintf(e.out, "TLS: Clients vertrauen einmal der Zertifizierungsstelle dieses Hubs:\n  %s\n  SHA-256 %s\n", r.caFile, r.caSHA)
		fmt.Fprintln(e.out, "  Sie darf nur private Adressen und diesen Rechner beglaubigen (docs/usage.md, Fernzugriff).")
		return
	}
	if strings.HasPrefix(strings.Join(r.urls, ""), "http://") {
		fmt.Fprintln(e.out, "Hinweis: ohne TLS gehen Anfragen, Antworten und Schlüssel im Klartext durch das lokale Netz;")
		fmt.Fprintln(e.out, "         in Netzen, die andere mitnutzen (Gast-WLAN, Büro), den Fernzugriff aus lassen.")
	}
}

// caInfo legt bei tls: auto die Zertifizierungsstelle an, falls sie fehlt,
// und übernimmt Datei und Fingerabdruck für die Zusammenfassung.
func caInfo(cfg *config.Config, res *remoteSetup) error {
	if cfg.Remote.TLSMode() != "auto" {
		return nil
	}
	host, _ := os.Hostname()
	t, err := remote.NewTLS(cfg.Remote, cfg.Node.DataDir, host)
	if err != nil {
		return err
	}
	info := t.Info()
	res.caFile, _ = info["ca_file"].(string)
	res.caSHA, _ = info["ca_sha256"].(string)
	return nil
}
