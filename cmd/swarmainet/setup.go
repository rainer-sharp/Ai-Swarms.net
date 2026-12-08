// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	ma "github.com/multiformats/go-multiaddr"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/backend"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/invite"
)

// setupEnv bündelt, was `swarmainet setup` von außen braucht; Tests ersetzen
// die Teile, die das System verändern (Dienst, Ports, Programmkopie).
type setupEnv struct {
	in   *bufio.Reader
	out  io.Writer
	home string
	// defaultPath: ~/.swarmainet/config.yaml; dessen Ports meidet eine
	// zweite Instanz, auch wenn ihr Knoten gerade nicht läuft.
	defaultPath string
	exe         string // laufendes Programm
	binDir      string // Ziel der Programmkopie, ~/.local/bin
	unitDir     string // ~/.config/systemd/user; leer: kein Dienst möglich
	// windowsTask: Unter Windows startet eine geplante Aufgabe den Knoten.
	windowsTask bool
	windows     bool   // Befehle für die PowerShell zeigen, PATH des Benutzers ergänzen
	user        string // Windows: Konto der geplanten Aufgabe (DOMÄNE\name)
	servers     []modelServer
	portFree    func(port int, udp bool) bool
	ifaceAddrs  func() ([]net.Addr, error) // Adressen der Schnittstellen (Fernzugriff)
	memTotalGiB func() float64             // Arbeitsspeicher des Rechners; 0: unbekannt
	run         func(name string, args ...string) error
	status      func(gateway string) (*setupStatus, error)
	wait        time.Duration // höchstens so lange auf den Knoten warten
}

// modelServer: ein OpenAI-kompatibler Server, den setup auf diesem Rechner
// sucht.
type modelServer struct{ name, url string }

// localServers: übliche Ports der verbreiteten Inferenz-Server.
var localServers = []modelServer{
	{"ollama", "http://127.0.0.1:11434/v1"},
	{"llamacpp", "http://127.0.0.1:8080/v1"},
	{"lmstudio", "http://127.0.0.1:1234/v1"},
	{"vllm", "http://127.0.0.1:8000/v1"},
}

// setupStatus: der Teil von /api/status, den setup anzeigt.
type setupStatus struct {
	Version  string   `json:"version"`
	PeerID   string   `json:"peer_id"`
	Peers    []any    `json:"peers"`
	Hints    []string `json:"hints"`
	Local    []any    `json:"local_agents"`
	Networks []struct {
		NetworkID string   `json:"network_id"`
		Relays    []string `json:"relay_reservations"`
	} `json:"networks"`
}

func newSetupEnv() setupEnv {
	home, _ := os.UserHomeDir()
	exe, _ := os.Executable()
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	env := setupEnv{
		in: bufio.NewReader(os.Stdin), out: os.Stdout, home: home,
		defaultPath: filepath.Join(home, ".swarmainet", "config.yaml"),
		exe:         exe,
		binDir:      filepath.Join(home, ".local", "bin"),
		servers:     localServers,
		portFree:    portFree,
		ifaceAddrs:  net.InterfaceAddrs,
		run: func(name string, args ...string) error {
			out, err := exec.Command(name, args...).CombinedOutput()
			if err != nil {
				return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
			}
			return nil
		},
		status:      fetchStatus,
		memTotalGiB: memTotalGiB,
		wait:        30 * time.Second,
	}
	switch runtime.GOOS {
	case "linux":
		if _, err := exec.LookPath("systemctl"); err == nil {
			env.unitDir = filepath.Join(home, ".config", "systemd", "user")
		}
	case "windows":
		env.windows = true
		env.binDir = windowsBinDir()
		if u, err := user.Current(); err == nil {
			env.windowsTask, env.user = true, u.Username
		}
	}
	return env
}

// ask stellt eine Frage; Enter oder Eingabeende übernehmen def.
func (e *setupEnv) ask(q, def string) string {
	if def != "" {
		fmt.Fprintf(e.out, "%s [%s]: ", q, def)
	} else {
		fmt.Fprintf(e.out, "%s: ", q)
	}
	line, err := e.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if err != nil && line == "" {
		fmt.Fprintln(e.out)
	}
	if line == "" {
		return def
	}
	return line
}

// yes fragt ja/nein.
func (e *setupEnv) yes(q string, def bool) bool {
	d := "j/N"
	if def {
		d = "J/n"
	}
	for {
		a := strings.ToLower(e.ask(q, d))
		switch {
		case a == strings.ToLower(d):
			return def
		case a == "j" || a == "ja" || a == "y" || a == "yes":
			return true
		case a == "n" || a == "nein" || a == "no":
			return false
		}
		fmt.Fprintln(e.out, "  Bitte j oder n eingeben.")
	}
}

// choose fragt nach einer Nummer von 1 bis n.
func (e *setupEnv) choose(q string, n, def int) int {
	for {
		a := e.ask(q, strconv.Itoa(def))
		if v, err := strconv.Atoi(a); err == nil && v >= 1 && v <= n {
			return v
		}
		fmt.Fprintf(e.out, "  Bitte eine Zahl von 1 bis %d eingeben.\n", n)
	}
}

// cmdSetup richtet einen Knoten im Dialog ein: Netz, Ports, Modelle,
// Anbieten, Programm, Dienst und Start (docs/installation.md).
func cmdSetup(path string, e setupEnv) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(e.out, "AI-Swarms.net einrichten\nKonfiguration: %s\n", path)
	var cfg config.Config
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintln(e.out, "\nDie Konfiguration gibt es schon; sie bleibt unverändert, außer du schaltest den Fernzugriff ein.")
		if !e.yes("Programm und Dienst einrichten und den Knoten (neu) starten?", true) {
			return nil
		}
		if cfg, err = config.Load(path); err != nil {
			return err
		}
	} else if cfg, err = setupConfig(path, &e); err != nil {
		return err
	}
	rs, err := setupRemote(&e, path, &cfg)
	if err != nil {
		return err
	}

	exe := e.exe
	target := filepath.Join(e.binDir, "swarmainet"+exeSuffix())
	if e.binDir != "" && exe != target {
		fmt.Fprintf(e.out, "\n== Programm\nDas Programm liegt in %s.\n", filepath.Dir(exe))
		if e.yes(fmt.Sprintf("Nach %s kopieren (empfohlen, damit der Dienst eine feste Fassung startet)?", target), true) {
			if err := copyExecutable(exe, target); err != nil {
				return err
			}
			exe = target
			fmt.Fprintf(e.out, "Kopiert nach %s.\n", target)
			switch {
			case slices.Contains(filepath.SplitList(os.Getenv("PATH")), e.binDir):
			case e.windows && e.run("powershell", "-NoProfile", "-Command", addUserPath(e.binDir)) == nil:
				fmt.Fprintf(e.out, "%s in den PATH eingetragen; neue Fenster finden swarmainet direkt.\n", e.binDir)
			default:
				fmt.Fprintf(e.out, "Hinweis: %s steht nicht im PATH; Befehle dann mit vollem Pfad aufrufen.\n", e.binDir)
			}
		}
	}

	unit := unitName(path, e.defaultPath)
	started := false
	fmt.Fprintln(e.out, "\n== Start")
	switch {
	case e.unitDir != "" && e.yes(fmt.Sprintf("Als Dienst %s einrichten, der mit dem Rechner startet?", unit), true):
		if err := installUnit(&e, unit, exe, path); err != nil {
			return err
		}
		started = true
	case e.windowsTask && e.yes(fmt.Sprintf("Als geplante Aufgabe %s einrichten, die mit dem Rechner startet (eine Rückfrage der Benutzerkontensteuerung)?", unit), true):
		// Ohne Zustimmung der Benutzerkontensteuerung geht es von Hand weiter.
		if err := installTask(&e, unit, exe, path); err != nil {
			fmt.Fprintf(e.out, "Geplante Aufgabe nicht eingerichtet: %v\nKnoten starten mit:\n  %s\n", err, e.cmdLine(exe, "run", "-config", path))
		} else {
			started = true
		}
	default:
		fmt.Fprintf(e.out, "Knoten starten mit:\n  %s\n", e.cmdLine(exe, "run", "-config", path))
	}

	if started {
		showStarted(&e, cfg.Node.Gateway)
	}
	fmt.Fprintf(e.out, "\n== Fertig\nOpenAI-Endpunkt für Open WebUI, IDE oder Agent: http://%s/v1 (ohne Schlüssel)\n", cfg.Node.Gateway)
	fmt.Fprintf(e.out, "Status-Seite:  http://%s\n", cfg.Node.Gateway)
	fmt.Fprintf(e.out, "Status:        %s\n", e.cmdLine(exe, "status", "-config", path))
	switch {
	case started && e.windowsTask:
		fmt.Fprintf(e.out, "Protokoll:     Get-Content -Encoding UTF8 -Wait -Tail 20 \"%s\"\n", taskLog(path))
		fmt.Fprintf(e.out, "Neu starten:   %s (nach Änderungen an der Konfiguration)\n", e.cmdLine(exe, "setup", "-config", path))
	case started:
		fmt.Fprintf(e.out, "Protokoll:     journalctl --user -u %s -f\n", unit)
		fmt.Fprintf(e.out, "Neu starten:   systemctl --user restart %s (nach Änderungen an der Konfiguration)\n", unit)
	}
	showRemote(&e, rs, exe, path)
	fmt.Fprintln(e.out, "Alle Einstellungen: docs/configuration.md; erneut einrichten: diese Datei löschen und setup aufrufen.")
	return nil
}

// setupConfig legt die Konfiguration im Dialog an.
func setupConfig(path string, e *setupEnv) (config.Config, error) {
	fmt.Fprintln(e.out, "\n== Netz")
	fmt.Fprintln(e.out, "  1  offenes Netz: alle Teilnehmer; andere sehen Peer-ID und öffentliche Adresse dieses Knotens")
	fmt.Fprintln(e.out, "  2  eigenes privates Netz: nur eigene Geräte, weitere per `swarmainet invite -with-key`")
	fmt.Fprintln(e.out, "  3  Einladungslink: privates Netz, Gruppennetz oder offenes Netz mit Einstieg")
	kind := e.choose("Auswahl", 3, 1)
	var link string
	if kind == 3 {
		for {
			link = e.ask("Einladungslink (swarmainet://join?…)", "")
			if link == "" {
				return config.Config{}, errors.New("kein einladungslink angegeben")
			}
			if _, err := invite.Parse(link); err == nil {
				break
			} else {
				fmt.Fprintf(e.out, "  Ungültiger Link: %v\n", err)
			}
		}
	}

	// Ports: eine zweite Instanz neben einem vorhandenen Knoten bekommt eigene.
	reserved := map[int]bool{}
	if path != e.defaultPath {
		if other, err := config.Load(e.defaultPath); err == nil {
			for _, p := range configPorts(other) {
				reserved[p] = true
			}
		}
	}
	p2pPort := freePort(e, 4711, reserved, true)
	gwPort := freePort(e, 7711, reserved, false)
	fmt.Fprintf(e.out, "\n== Ports\nNetz: %d (TCP und UDP), Gateway: 127.0.0.1:%d\n", p2pPort, gwPort)
	if p2pPort != 4711 || gwPort != 7711 {
		fmt.Fprintln(e.out, "(Die Standardports sind belegt oder gehören zu einem anderen Knoten auf diesem Rechner.)")
	}

	cfg, _, err := createConfig(path, kind != 2)
	if err != nil {
		return cfg, err
	}
	cfg.Node.Gateway = "127.0.0.1:" + strconv.Itoa(gwPort)
	cfg.Node.Listen = withPort(cfg.Node.Listen, p2pPort)
	if err := config.Save(path, cfg); err != nil {
		return cfg, err
	}
	if kind == 3 {
		if err := cmdJoin(path, link, ""); err != nil {
			return cfg, err
		}
	}
	if cfg, err = config.Load(path); err != nil {
		return cfg, err
	}
	n := cfg.AllNetworks()[0]
	open := n.NetworkKeyFile == "" && n.Membership == nil

	// Ohne gefundene Modelle bleibt der Standardeintrag mit der Vorlage in der Datei.
	if b := setupModels(e); len(b) > 0 {
		cfg.Backends = b
	}
	var models int
	for _, b := range cfg.Backends {
		models += len(b.Models)
	}

	fmt.Fprintln(e.out, "\n== Anbieten")
	switch {
	case models == 0:
		fmt.Fprintln(e.out, "Ohne Modelle stellt der Knoten nur Anfragen und trägt das Netz mit.")
	case open && e.yes("Modelle fremden Knoten im offenen Netz anbieten (accept_public_tasks)?", false):
		cfg.Node.Provide, cfg.Resources.AcceptPublicTasks = true, true
	case !open && e.yes("Modelle den anderen Knoten dieses Netzes anbieten?", true):
		cfg.Node.Provide = true
	}
	if cfg.Node.Provide {
		for i := range cfg.Backends {
			for j := range cfg.Backends[i].Models {
				cfg.Backends[i].Models[j].Offer = true
			}
		}
		fmt.Fprintln(e.out, "Wann darf der Knoten für andere rechnen? Eigene Anfragen haben immer Vorrang.")
		fmt.Fprintln(e.out, "  1  werktags 22 bis 7 Uhr und am Wochenende")
		fmt.Fprintln(e.out, "  2  immer")
		if e.choose("Auswahl", 2, 1) == 2 {
			cfg.Resources.Schedule.Windows = []config.TimeWindow{}
		}
		// Die Reserve schützt die eigene Nutzung, wenn ein fremder Auftrag ein
		// Modell auf diesem Rechner nachlädt; 16 GiB sperrten kleine Rechner aus.
		if gib := e.memTotalGiB(); gib > 0 {
			cfg.Resources.Hardware.RAMReserveGiB = ramReserve(gib)
		}
		fmt.Fprintf(e.out, "RAM-Reserve: %g GiB müssen frei sein, bevor ein fremder Auftrag ein Modell auf diesem Rechner lädt\n", cfg.Resources.Hardware.RAMReserveGiB)
		fmt.Fprintln(e.out, "  (ein Viertel des Arbeitsspeichers, 2 bis 16 GiB; gilt nicht für vLLM und Server auf anderen Rechnern).")
	}
	if open {
		cfg.Tasks.PrivacyClass = setupPrivacy(e, models)
	}
	if err := config.Save(path, cfg); err != nil {
		return cfg, err
	}
	fmt.Fprintf(e.out, "Konfiguration geschrieben: %s\n", path)
	return config.Load(path)
}

// setupPrivacy fragt im offenen Netz, wohin eigene Anfragen gehen dürfen
// (tasks.privacy_class, spec/privacy-classes.md). Ohne Freigabe bleibt es bei
// trusted, und ohne eigene oder vertraute Geräte beantwortet dann niemand
// eine Anfrage.
func setupPrivacy(e *setupEnv, models int) string {
	fmt.Fprintln(e.out, "\n== Eigene Anfragen")
	if models == 0 {
		fmt.Fprintln(e.out, "Ohne eigenes Modell beantworten fremde Knoten im offenen Netz Ihre Anfragen; sie sehen dabei den Inhalt.")
		fmt.Fprintln(e.out, "Vertrauliches deshalb nicht so stellen; je Anfrage geht das mit dem Header X-SwarmAiNet-Privacy.")
		if e.yes("Anfragen an fremde Knoten schicken (Freigabeklasse public)?", true) {
			return "public"
		}
		fmt.Fprintln(e.out, "Freigabeklasse bleibt trusted: Anfragen gehen nur an eigene und vertraute Knoten.")
		return "trusted"
	}
	fmt.Fprintln(e.out, "Wohin dürfen Ihre Anfragen gehen?")
	fmt.Fprintln(e.out, "  1  reduced: auch an fremde Knoten, aber vorher gekürzt und pseudonymisiert von Ihrem eigenen Modell")
	fmt.Fprintln(e.out, "  2  public: an fremde Knoten im Klartext")
	fmt.Fprintln(e.out, "  3  trusted: nur an eigene und vertraute Knoten")
	return []string{"reduced", "public", "trusted"}[e.choose("Auswahl", 3, 1)-1]
}

// setupModels sucht Inferenz-Server und fragt, welche Modelle der Knoten
// nutzt.
func setupModels(e *setupEnv) []config.Backend {
	fmt.Fprintln(e.out, "\n== Modelle")
	var out []config.Backend
	add := func(s modelServer) bool {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		names, err := backend.NewWithTimeout(s.url, "", 3*time.Second).Models(ctx)
		if err != nil {
			return false
		}
		// vLLM hält seine Modelle dauerhaft geladen: keine RAM-Reserve nötig.
		b := config.Backend{Name: uniqueName(out, s.name), URL: s.url, Preloaded: s.name == "vllm"}
		fmt.Fprintf(e.out, "%s (%s): %d Modelle\n", b.Name, s.url, len(names))
		if len(names) == 0 {
			return true
		}
		var def []string
		for i, n := range names {
			fmt.Fprintf(e.out, "  %2d  %s\n", i+1, n)
			if !strings.Contains(strings.ToLower(n), "embed") {
				def = append(def, strconv.Itoa(i+1))
			}
		}
		pick := pickNumbers(e, len(names), strings.Join(def, " "))
		for _, i := range pick {
			m := config.Model{Name: names[i]}
			ollamaDetails(s.url, &m)
			b.Models = append(b.Models, m)
		}
		if len(b.Models) > 0 {
			out = append(out, b)
		}
		return true
	}
	found := false
	for _, s := range e.servers {
		found = add(s) || found
	}
	if !found {
		fmt.Fprintln(e.out, "Auf diesem Rechner antwortet kein Inferenz-Server (Ollama, llama.cpp, LM Studio, vLLM).")
	}
	for {
		u := e.ask("Weiterer Server im Netz (URL, z. B. http://192.168.1.10:11434/v1; Enter: keiner)", "")
		if u == "" {
			break
		}
		u = strings.TrimRight(u, "/")
		if !strings.HasSuffix(u, "/v1") {
			u += "/v1"
		}
		name := "openai"
		if strings.Contains(u, ":11434") {
			name = "ollama"
		}
		if !add(modelServer{name, u}) {
			fmt.Fprintf(e.out, "  %s antwortet nicht.\n", u)
		}
	}
	return out
}

// pickNumbers liest eine Auswahl wie „1 3“; „-“ wählt nichts.
func pickNumbers(e *setupEnv, n int, def string) []int {
	if def == "" {
		def = "-"
	}
	for {
		a := e.ask("Welche einbinden? Nummern mit Leerzeichen, - für keine", def)
		if a == "-" {
			return nil
		}
		var out []int
		ok := true
		for _, f := range strings.FieldsFunc(a, func(r rune) bool { return r == ' ' || r == ',' }) {
			v, err := strconv.Atoi(f)
			if err != nil || v < 1 || v > n {
				ok = false
				break
			}
			if !slices.Contains(out, v-1) {
				out = append(out, v-1)
			}
		}
		if ok && len(out) > 0 {
			return out
		}
		fmt.Fprintf(e.out, "  Bitte Nummern von 1 bis %d eingeben.\n", n)
	}
}

// ollamaDetails übernimmt von Ollama Kontextlänge, Werkzeuge und Bilder;
// andere Server kennen /api/show nicht, dann bleibt alles unbekannt.
func ollamaDetails(url string, m *config.Model) {
	base := strings.TrimSuffix(url, "/v1")
	body, _ := json.Marshal(map[string]string{"model": m.Name})
	c := http.Client{Timeout: 5 * time.Second}
	resp, err := c.Post(base+"/api/show", "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var show struct {
		Capabilities []string       `json:"capabilities"`
		ModelInfo    map[string]any `json:"model_info"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&show) != nil {
		return
	}
	m.Tools = slices.Contains(show.Capabilities, "tools")
	m.Vision = slices.Contains(show.Capabilities, "vision")
	for k, v := range show.ModelInfo {
		if f, ok := v.(float64); ok && strings.HasSuffix(k, ".context_length") {
			m.Context = int(f)
		}
	}
}

func uniqueName(have []config.Backend, name string) string {
	for i := 1; ; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s-%d", name, i)
		}
		if !slices.ContainsFunc(have, func(b config.Backend) bool { return b.Name == n }) {
			return n
		}
	}
}

// configPorts: Netz- und Gateway-Ports einer Konfiguration.
func configPorts(c config.Config) []int {
	var out []int
	for _, n := range c.AllNetworks() {
		for _, a := range n.Listen {
			if m, err := ma.NewMultiaddr(a); err == nil {
				for _, code := range []int{ma.P_TCP, ma.P_UDP} {
					if v, err := m.ValueForProtocol(code); err == nil {
						if p, _ := strconv.Atoi(v); p > 0 {
							out = append(out, p)
						}
					}
				}
			}
		}
	}
	if _, p, err := net.SplitHostPort(c.Node.Gateway); err == nil {
		if v, _ := strconv.Atoi(p); v > 0 {
			out = append(out, v)
		}
	}
	return out
}

// freePort sucht ab start einen freien Port; p2p prüft TCP und UDP auf allen
// Adressen, sonst nur TCP auf localhost (Gateway).
func freePort(e *setupEnv, start int, reserved map[int]bool, p2p bool) int {
	for p := start; p < start+100; p++ {
		if reserved[p] {
			continue
		}
		if e.portFree(p, false) && (!p2p || e.portFree(p, true)) {
			return p
		}
	}
	return start
}

// ramReserve: ein Viertel des Arbeitsspeichers, auf ganze GiB gerundet,
// mindestens 2 und höchstens 16 GiB (der bisherige Standard).
func ramReserve(totalGiB float64) float64 {
	return min(max(math.Round(totalGiB/4), 2), 16)
}

// memTotalGiB liest den Arbeitsspeicher; 0, wenn das System ihn nicht nennt.
func memTotalGiB() float64 {
	switch runtime.GOOS {
	case "linux":
		data, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return 0
		}
		for l := range strings.SplitSeq(string(data), "\n") {
			if rest, ok := strings.CutPrefix(l, "MemTotal:"); ok {
				if f := strings.Fields(rest); len(f) > 0 {
					if kb, err := strconv.ParseFloat(f[0], 64); err == nil {
						return kb / (1 << 20)
					}
				}
			}
		}
	case "windows":
		out, err := exec.Command("powershell", "-NoProfile", "-Command", "(Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory").Output()
		if err != nil {
			return 0
		}
		if b, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil {
			return b / (1 << 30)
		}
	case "darwin":
		out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
		if err != nil {
			return 0
		}
		if b, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil {
			return b / (1 << 30)
		}
	}
	return 0
}

func portFree(port int, udp bool) bool {
	if udp {
		c, err := net.ListenPacket("udp", ":"+strconv.Itoa(port))
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	l, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

var portRe = regexp.MustCompile(`/(tcp|udp)/\d+`)

// withPort setzt den Port aller Listen-Adressen.
func withPort(listen []string, port int) []string {
	out := make([]string, len(listen))
	for i, a := range listen {
		out[i] = portRe.ReplaceAllString(a, "/$1/"+strconv.Itoa(port))
	}
	return out
}

// cmdLine schreibt einen Befehl so, dass er sich kopieren lässt: Pfade mit
// Leerzeichen in Anführungszeichen, in der PowerShell mit & davor.
func (e *setupEnv) cmdLine(exe string, args ...string) string {
	q := func(s string) string {
		if !strings.ContainsAny(s, " \t'\"&;()$") {
			return s
		}
		if e.windows {
			return `"` + s + `"`
		}
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	parts := []string{q(exe)}
	if e.windows && parts[0] != exe {
		parts[0] = "& " + parts[0]
	}
	for _, a := range args {
		parts = append(parts, q(a))
	}
	return strings.Join(parts, " ")
}

// unitName: „swarmainet“ für die Standardkonfiguration, sonst nach dem
// Verzeichnis, z. B. ~/kredit-test/config.yaml → swarmainet-kredit-test.
func unitName(path, defaultPath string) string {
	if path == defaultPath {
		return "swarmainet"
	}
	dir := strings.ToLower(strings.TrimPrefix(filepath.Base(filepath.Dir(path)), "."))
	dir = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(dir, "-")
	dir = strings.Trim(dir, "-")
	if dir == "" || dir == "swarmainet" {
		return "swarmainet-2"
	}
	return "swarmainet-" + dir
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// copyExecutable ersetzt target atomar, damit ein laufender Dienst beim
// nächsten Start die neue Fassung bekommt.
func copyExecutable(src, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), ".swarmainet-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// Ein laufendes Programm lässt sich unter Windows nicht ersetzen,
		// wohl aber umbenennen; die alte Fassung läuft bis zum Neustart weiter.
		old := target + ".old"
		_ = os.Remove(old)
		if err := os.Rename(target, old); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(tmp.Name(), target)
}

const unitTemplate = `# systemd-Benutzerdienst für einen AI-Swarms.net-Knoten, angelegt von
# swarmainet setup (deploy/linux/README.md).
[Unit]
Description=AI-Swarms.net-Knoten (%s)
After=network-online.target

[Service]
ExecStart=%s run -config %s
Restart=on-failure
RestartSec=10
NoNewPrivileges=yes

[Install]
WantedBy=default.target
`

// installUnit schreibt den systemd-Benutzerdienst und startet ihn (neu).
func installUnit(e *setupEnv, unit, exe, cfgPath string) error {
	if strings.ContainsAny(exe+cfgPath, " \t\n%\"'\\") {
		return fmt.Errorf("pfad mit leer- oder sonderzeichen (%s, %s): bitte den dienst von hand einrichten, siehe deploy/linux/README.md", exe, cfgPath)
	}
	if err := os.MkdirAll(e.unitDir, 0o755); err != nil {
		return err
	}
	file := filepath.Join(e.unitDir, unit+".service")
	if err := os.WriteFile(file, fmt.Appendf(nil, unitTemplate, cfgPath, exe, cfgPath), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "Dienst geschrieben: %s\n", file)
	for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", "enable", unit}, {"--user", "restart", unit}} {
		if err := e.run("systemctl", args...); err != nil {
			return err
		}
	}
	// Ohne Linger startet der Dienst erst mit der Anmeldung und endet mit ihr.
	if err := e.run("loginctl", "enable-linger"); err != nil {
		fmt.Fprintf(e.out, "Hinweis: Start ohne Anmeldung nicht eingerichtet (%v);\n  dafür einmal `sudo loginctl enable-linger %s`.\n", err, os.Getenv("USER"))
	}
	fmt.Fprintf(e.out, "Dienst %s gestartet.\n", unit)
	return nil
}

// showStarted wartet, bis der Knoten antwortet und Peers hat, und zeigt das
// Wichtigste aus seinem Status.
func showStarted(e *setupEnv, gateway string) {
	fmt.Fprint(e.out, "Warte auf den Knoten …")
	deadline := time.Now().Add(e.wait)
	var st *setupStatus
	for {
		s, err := e.status(gateway)
		if err == nil {
			st = s
			if len(s.Peers) > 0 {
				break
			}
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Second)
		fmt.Fprint(e.out, ".")
	}
	fmt.Fprintln(e.out)
	if st == nil {
		fmt.Fprintln(e.out, "Der Knoten antwortet nicht. Protokoll ansehen (siehe unten).")
		return
	}
	fmt.Fprintf(e.out, "Version:   %s\nPeer-ID:   %s\n", st.Version, st.PeerID)
	for _, n := range st.Networks {
		relay := "noch keiner"
		if len(n.Relays) > 0 {
			relay = "ja"
		}
		fmt.Fprintf(e.out, "Netz:      %s (Relay-Platz: %s)\n", n.NetworkID, relay)
	}
	fmt.Fprintf(e.out, "Modelle:   %d eigene\nVerbunden: %d Peers\n", len(st.Local), len(st.Peers))
	for _, h := range st.Hints {
		fmt.Fprintln(e.out, "Hinweis:  ", h)
	}
	if len(st.Peers) == 0 {
		fmt.Fprintln(e.out, "Noch keine Verbindung; das kann dauern. Später mit `status` nachsehen.")
	}
}

func fetchStatus(gateway string) (*setupStatus, error) {
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + gateway + "/api/status")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %s", resp.Status)
	}
	var st setupStatus
	return &st, json.NewDecoder(resp.Body).Decode(&st)
}
