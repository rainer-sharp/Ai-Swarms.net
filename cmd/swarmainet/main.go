// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// swarmainet ist der AI-Swarms.net-Knoten.
//
//	swarmainet setup     Knoten im Dialog einrichten und als Dienst starten
//	swarmainet init      Konfiguration und Schlüssel anlegen
//	swarmainet run       Knoten starten
//	swarmainet status    Diagnose des laufenden Knotens
//	swarmainet ping      Weg zu einem Peer prüfen
//	swarmainet pause | resume | stop
//	swarmainet psk       Schlüssel für einen privaten Schwarm erzeugen
//	swarmainet invite    Einladungslink erzeugen
//	swarmainet join      Netz aus einer Einladung beitreten
//	swarmainet network   Mitgliedsnetz anlegen
//	swarmainet member    Zertifikate eines Mitgliedsnetzes verwalten
//	swarmainet client    Clients des Fernzugriffs verwalten
//	swarmainet tracker   HTTPS-Adressbriefkasten betreiben
//	swarmainet bench     Benchmark ausführen und auswerten
//	swarmainet version   Version anzeigen
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/gateway"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/node"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/tracker"
)

func usage() {
	fmt.Fprintln(os.Stderr, `AI-Swarms.net Knoten

Befehle:
  setup     Knoten im Dialog einrichten: Netz, Modelle, Anbieten, Dienst, Start
              mit -config PFAD eine weitere Instanz neben einem vorhandenen Knoten
  init      Konfiguration und Schlüssel anlegen, standardmäßig mit eigenem privatem Netz
              -open      stattdessen dem offenen Netz beitreten (für andere sichtbar)
  run       Knoten starten
  status    Status des laufenden Knotens anzeigen
  ping      Weg zu einem Peer prüfen: ping [-net ID] <peer-id | /ip4/…/p2p/<peer-id>>
  pause     Annahme fremder Aufträge pausieren
  resume    fortsetzen
  stop      Sofort-Stopp: Fremdjobs abbrechen, keine Annahmen mehr
  psk       Schlüsseldatei für einen privaten Schwarm erzeugen
  invite    Einladungslink erzeugen (Knoten muss laufen)
              -net ID    Netz, in das eingeladen wird (Standard: erstes Netz)
              -with-key  Netzschlüssel einbetten (nur privat; vertraulich weitergeben!)
              -lan       im offenen Netz auch lokale Adressen aufnehmen
              -peer ADR  zusätzliche Adresse, z. B. eines Brückenknotens (mehrfach)
              -qr        Link zusätzlich als QR-Code im Terminal anzeigen
              -qr-png DATEI  Link zusätzlich als QR-Code in eine neue PNG-Datei schreiben
  join      Netz aus einer Einladung beitreten, auch Mitgliedsnetze: join [-key DATEI] <link>;
            gehört der Knoten schon zu einem Netz, kommt es unter node.networks dazu
  network   network create: Mitgliedsnetz mit Wurzelschlüssel anlegen (spec/membership.md)
  member    Zertifikate eines Mitgliedsnetzes verwalten:
              invite -net ID [-role R] [-name N] [-ttl D] [-peer ADR] [-qr] [-qr-png DATEI]
                                             Einladung, einmalig, höchstens 24h
              request -net ID                Peer-ID dieses Knotens im Netz nennen
              issue -net ID [-role R] [-name N] [-ttl D] [-out DATEI] <peer-id>
              install -root SCHLÜSSEL DATEI  Zertifikat prüfen und übernehmen
              revoke -net ID [-reason T] <peer-id|name>
              import-crl -root SCHLÜSSEL DATEI   Sperrliste einspielen, etwa die der Wurzel
              list -net ID
              -root-key DATEI  Wurzelschlüssel, etwa vom Wechseldatenträger
              -dir VERZ.       statt node.data_dir
  client    Clients des Fernzugriffs aus dem lokalen Netz (spec/remote-access.md):
              add [-privacy KLASSE] [-parallel N] [-qr] NAME   Schlüssel anlegen, einmal angezeigt
              list                                            Clients und Nutzung
              revoke NAME                                     Schlüssel widerrufen
  tracker   Adressbriefkasten für Knoten betreiben (spec/p2p-layer.md § 2.3)
              -listen ADR      Standard 127.0.0.1:7720 (hinter einem TLS-Reverse-Proxy)
              -tls-cert DATEI, -tls-key DATEI   selbst per HTTPS lauschen
              -trust-proxy     Absender-IP aus X-Forwarded-For
  bench     Benchmark ausführen und auswerten (spec/benchmark.md)
  version   Version anzeigen

Optionen:
  -config PFAD   (Standard ~/.swarmainet/config.yaml)
  -v             ausführliche Protokollierung
  -log DATEI     Protokoll an DATEI anhängen statt auf die Konsole; ab 10 MiB
                 beim Start nach DATEI.1 verschoben
Optionen stehen vor den übrigen Argumenten, z. B. swarmainet ping -net p-home <peer-id>.`)
}

func main() {
	home, _ := os.UserHomeDir()
	fs := flag.NewFlagSet("swarmainet", flag.ExitOnError)
	cfgPath := fs.String("config", filepath.Join(home, ".swarmainet", "config.yaml"), "Konfigurationsdatei")
	verbose := fs.Bool("v", false, "ausführliche Protokollierung")
	logFile := fs.String("log", "", "Protokoll an diese Datei anhängen statt auf die Konsole (für Dienste ohne Konsole)")
	withKey := fs.Bool("with-key", false, "invite: Netzschlüssel einbetten")
	lan := fs.Bool("lan", false, "invite: lokale Adressen aufnehmen")
	openNet := fs.Bool("open", false, "init: offenes Netz statt eines eigenen privaten Netzes")
	showQR := fs.Bool("qr", false, "invite: Link zusätzlich als QR-Code anzeigen")
	qrPNG := fs.String("qr-png", "", "invite: Link zusätzlich als QR-Code in eine neue PNG-Datei schreiben")
	keyFile := fs.String("key", "", "join: Schlüsseldatei des privaten Netzes")
	netID := fs.String("net", "", "ping, invite: Netz-Kennung (Standard: erstes Netz)")
	listen := fs.String("listen", "127.0.0.1:7720", "tracker: Adresse")
	tlsCert := fs.String("tls-cert", "", "tracker: TLS-Zertifikat")
	tlsKey := fs.String("tls-key", "", "tracker: TLS-Schlüssel")
	trustProxy := fs.Bool("trust-proxy", false, "tracker: Absender-IP aus X-Forwarded-For")
	var extraPeers multiFlag
	fs.Var(&extraPeers, "peer", "invite: zusätzliche Adresse (mehrfach)")
	fs.Usage = usage
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	if cmd == "client" { // eigene Unterbefehle und Optionen
		if err := cmdClient(os.Args[2:], *cfgPath, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "fehler:", err)
			os.Exit(1)
		}
		return
	}
	if cmd == "network" || cmd == "member" { // eigene Unterbefehle und Optionen
		run := cmdNetwork
		if cmd == "member" {
			run = func(args []string, home string, out io.Writer) error { return cmdMember(args, home, time.Now(), out) }
		}
		if err := run(os.Args[2:], home, os.Stdout); err != nil {
			if !errors.Is(err, flag.ErrHelp) {
				fmt.Fprintln(os.Stderr, "fehler:", err)
			}
			os.Exit(1)
		}
		return
	}
	_ = fs.Parse(os.Args[2:])
	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	var logOut io.Writer = os.Stderr
	if *logFile != "" {
		f, err := openLog(*logFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "fehler:", err)
			os.Exit(1)
		}
		defer f.Close()
		logOut = f
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level})))

	var err error
	switch cmd {
	case "setup":
		err = cmdSetup(*cfgPath, newSetupEnv())
	case "init":
		err = cmdInit(*cfgPath, *openNet, os.Stdout)
	case "run":
		err = cmdRun(*cfgPath)
	case "status":
		err = cmdAPI(*cfgPath, http.MethodGet, "/api/status")
	case "ping":
		err = cmdPing(*cfgPath, fs.Arg(0), *netID)
	case "pause", "resume", "stop":
		err = cmdAPI(*cfgPath, http.MethodPost, "/api/"+cmd)
	case "psk":
		err = cmdPSK(fs.Arg(0))
	case "invite":
		err = cmdInvite(*cfgPath, *netID, *withKey, *lan, *showQR, *qrPNG, extraPeers)
	case "join":
		err = cmdJoin(*cfgPath, fs.Arg(0), *keyFile)
	case "tracker":
		err = cmdTracker(*listen, *tlsCert, *tlsKey, *trustProxy)
	case "bench":
		err = cmdBench(fs.Args())
	case "version", "-version", "--version":
		fmt.Println("swarmainet", versionString())
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		if *logFile != "" { // ohne Konsole (geplante Aufgabe) sonst unsichtbar
			slog.Error("beendet mit fehler", "err", err)
		}
		fmt.Fprintln(os.Stderr, "fehler:", err)
		os.Exit(1)
	}
}

// maxLogBytes: Ab dieser Größe beginnt ein Start eine neue Protokolldatei;
// die alte bleibt als .1 erhalten.
const maxLogBytes = 10 << 20

func openLog(path string) (*os.File, error) {
	if st, err := os.Stat(path); err == nil && st.Size() > maxLogBytes {
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
}

func cmdRun(path string) error {
	cfg, err := config.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s fehlt – zuerst `swarmainet init` ausführen", path)
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	n, err := node.New(ctx, cfg, node.Options{Version: versionString()})
	if err != nil {
		return err
	}
	defer n.Close()
	n.ProbeBackends(ctx)

	var _ gateway.JobBackend = n // asynchrone Aufträge (/v1/jobs)
	// Fernzugriff aus dem lokalen Netz, falls eingeschaltet; die Verwaltung
	// bleibt auf node.gateway (spec/remote-access.md).
	backend, err := startRemote(ctx, cfg, n)
	if err != nil {
		return err
	}
	// Token dieses Starts für ändernde Verwaltungsanfragen (spec/settings.md § 6).
	token, err := gateway.NewToken()
	if err != nil {
		return err
	}
	if err := gateway.WriteToken(cfg.Node.DataDir, token); err != nil {
		return fmt.Errorf("token der verwaltung nicht geschrieben: %w", err)
	}
	srv := &http.Server{Addr: cfg.Node.Gateway, Handler: gateway.Handler(backend, token), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	slog.Info("knoten gestartet", "version", versionString(), "peer", n.ID.ID.String(), "gateway", "http://"+cfg.Node.Gateway, "provide", cfg.Node.Provide)
	for _, pn := range n.Nets {
		for _, a := range pn.Addrs() {
			slog.Info("p2p-adresse", "netz", pn.NetworkID(), "addr", a)
		}
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func cmdAPI(path, method, endpoint string) error {
	cfg, err := config.Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	req, _ := http.NewRequest(method, "http://"+cfg.Node.Gateway+endpoint, nil)
	if method != http.MethodGet {
		setManagementHeaders(req, cfg.Node.DataDir)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("knoten nicht erreichbar (%s): %w", cfg.Node.Gateway, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var pretty any
	if json.Unmarshal(body, &pretty) == nil {
		out, _ := json.MarshalIndent(pretty, "", "  ")
		body = out
	}
	fmt.Println(string(body))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s", resp.Status)
	}
	return nil
}

// setManagementHeaders: ändernde Verwaltungsanfragen brauchen JSON und das
// Token des laufenden Knotens aus seinem Datenverzeichnis (spec/settings.md § 6).
func setManagementHeaders(req *http.Request, dataDir string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(gateway.TokenHeader, gateway.ReadToken(dataDir))
}

// cmdPSK schreibt einen libp2p-PSK (Format /key/swarm/psk/1.0.0/).
func cmdPSK(path string) error {
	if path == "" {
		return errors.New("aufruf: swarmainet psk DATEI")
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s existiert bereits", path)
	}
	if err := writeNewPSK(path); err != nil {
		return err
	}
	fmt.Printf("Schlüssel geschrieben: %s\nAuf alle Geräte des privaten Schwarms kopieren und unter node.network_key_file eintragen.\n", path)
	return nil
}

// cmdPing lässt den laufenden Knoten den Weg zu einem Peer prüfen und gibt
// den Bericht als Text aus.
func cmdPing(path, target, network string) error {
	if target == "" {
		return errors.New("aufruf: swarmainet ping <peer-id | /ip4/…/tcp/4711/p2p/<peer-id>>")
	}
	cfg, err := config.Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	body, _ := json.Marshal(map[string]string{"peer": target, "network": network})
	req, _ := http.NewRequest(http.MethodPost, "http://"+cfg.Node.Gateway+"/api/ping", bytes.NewReader(body))
	setManagementHeaders(req, cfg.Node.DataDir)
	resp, err := (&http.Client{Timeout: 70 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("knoten nicht erreichbar (%s): %w", cfg.Node.Gateway, err)
	}
	defer resp.Body.Close()
	var rep struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		OK    bool     `json:"ok"`
		Via   string   `json:"via"`
		Steps []string `json:"steps"`
		Hints []string `json:"hints"`
		Addrs []string `json:"addrs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rep); err != nil {
		return err
	}
	if rep.Error != nil {
		return errors.New(rep.Error.Message)
	}
	for _, s := range rep.Steps {
		fmt.Println("  " + s)
	}
	for _, a := range rep.Addrs {
		fmt.Println("  Adresse: " + a)
	}
	for _, h := range rep.Hints {
		fmt.Println("Hinweis: " + h)
	}
	if !rep.OK {
		return errors.New("peer nicht erreichbar")
	}
	fmt.Printf("Erreichbar (%s).\n", map[string]string{"direct": "direkt", "relay": "über Relay"}[rep.Via])
	return nil
}

// cmdTracker betreibt einen Tracker. Ohne TLS-Angaben lauscht er nur für
// einen Reverse-Proxy; Knoten akzeptieren Tracker nur per HTTPS.
func cmdTracker(addr, cert, key string, trustProxy bool) error {
	if (cert == "") != (key == "") {
		return errors.New("-tls-cert und -tls-key nur zusammen")
	}
	t := tracker.NewServer()
	t.TrustProxy = trustProxy
	srv := &http.Server{Addr: addr, Handler: t, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	slog.Info("tracker gestartet", "adresse", addr, "tls", cert != "", "trust_proxy", trustProxy)
	var err error
	if cert != "" {
		err = srv.ListenAndServeTLS(cert, key)
	} else {
		err = srv.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
