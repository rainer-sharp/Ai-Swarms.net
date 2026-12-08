// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/remote"
)

// fakeOllama antwortet wie Ollama auf /v1/models und /api/show.
func fakeOllama(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"qwen3:8b"},{"id":"nomic-embed-text:latest"},{"id":"llama3.1:8b"}]}`))
	})
	mux.HandleFunc("POST /api/show", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model == "qwen3:8b" {
			_, _ = w.Write([]byte(`{"capabilities":["completion","tools"],"model_info":{"general.architecture":"qwen3","qwen3.context_length":40960}}`))
			return
		}
		_, _ = w.Write([]byte(`{"capabilities":["completion"],"model_info":{"llama.context_length":131072}}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type setupRun struct {
	env   setupEnv
	out   *bytes.Buffer
	calls []string
	dir   string
}

// newSetupRun: Umgebung ohne Eingriffe ins System; busy sind belegte Ports.
func newSetupRun(t *testing.T, input string, busy ...int) *setupRun {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "download", "swarmainet")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("programm"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &setupRun{out: &bytes.Buffer{}, dir: dir}
	r.env = setupEnv{
		in: bufio.NewReader(strings.NewReader(input)), out: r.out, home: dir,
		defaultPath: filepath.Join(dir, ".swarmainet", "config.yaml"),
		exe:         exe,
		binDir:      filepath.Join(dir, "bin"),
		unitDir:     filepath.Join(dir, "units"),
		portFree:    func(p int, udp bool) bool { return !slices.Contains(busy, p) },
		ifaceAddrs:  func() ([]net.Addr, error) { return nil, nil }, // ohne private Adresse: keine Frage
		memTotalGiB: func() float64 { return 31.3 },
		run: func(name string, args ...string) error {
			r.calls = append(r.calls, name+" "+strings.Join(args, " "))
			return nil
		},
		status: func(string) (*setupStatus, error) {
			return &setupStatus{Version: "v0.13.0", PeerID: "12D3KooWTest", Peers: []any{map[string]any{}}}, nil
		},
	}
	return r
}

// TestSetupOpenProvider: offenes Netz, Modelle von Ollama, Anbieten für
// Fremde, immer; Standardports belegt, Programm kopiert, Dienst eingerichtet.
func TestSetupOpenProvider(t *testing.T) {
	srv := fakeOllama(t)
	r := newSetupRun(t, "1\n\n\nj\n2\n\n\n\n", 4711, 7711)
	r.env.servers = []modelServer{{"ollama", srv.URL + "/v1"}}
	path := filepath.Join(r.dir, ".swarmainet", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	cfg := loadCfg(t, path)
	n := cfg.Node
	if n.NetworkID != "swarmainet" || n.NetworkKeyFile != "" {
		t.Fatalf("netz %q schlüssel %q", n.NetworkID, n.NetworkKeyFile)
	}
	if n.Gateway != "127.0.0.1:7712" {
		t.Fatalf("gateway %s", n.Gateway)
	}
	for _, a := range n.Listen {
		if !strings.HasSuffix(a, "/4712") && !strings.HasSuffix(a, "/4712/quic-v1") {
			t.Fatalf("listen %v", n.Listen)
		}
	}
	if !n.Provide || !cfg.Resources.AcceptPublicTasks || len(cfg.Resources.Schedule.Windows) != 0 {
		t.Fatalf("anbieten: provide %v public %v fenster %v", n.Provide, cfg.Resources.AcceptPublicTasks, cfg.Resources.Schedule.Windows)
	}
	if cfg.Tasks.PrivacyClass != "reduced" {
		t.Fatalf("offenes netz mit modell: freigabeklasse %q, erwartet reduced", cfg.Tasks.PrivacyClass)
	}
	if r := cfg.Resources.Hardware.RAMReserveGiB; r != 8 {
		t.Fatalf("ram-reserve %v, erwartet 8 (ein Viertel von 31,3 GiB)", r)
	}
	if len(cfg.Backends) != 1 || cfg.Backends[0].URL != srv.URL+"/v1" || cfg.Backends[0].Preloaded {
		t.Fatalf("backends %+v", cfg.Backends)
	}
	ms := cfg.Backends[0].Models
	if len(ms) != 2 || ms[0].Name != "qwen3:8b" || ms[1].Name != "llama3.1:8b" {
		t.Fatalf("modelle %+v (embedding-modell nicht standardmäßig)", ms)
	}
	if !ms[0].Tools || ms[0].Context != 40960 || !ms[0].Offer || ms[1].Tools || ms[1].Context != 131072 {
		t.Fatalf("modelldetails %+v", ms)
	}
	if b, err := os.ReadFile(filepath.Join(r.dir, "bin", "swarmainet")); err != nil || string(b) != "programm" {
		t.Fatalf("programmkopie: %q %v", b, err)
	}
	unit, err := os.ReadFile(filepath.Join(r.dir, "units", "swarmainet.service"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "ExecStart=" + filepath.Join(r.dir, "bin", "swarmainet") + " run -config " + path + "\n"; !strings.Contains(string(unit), want) {
		t.Fatalf("dienst:\n%s\nerwartet %q", unit, want)
	}
	want := []string{"systemctl --user daemon-reload", "systemctl --user enable swarmainet", "systemctl --user restart swarmainet", "loginctl enable-linger"}
	if !slices.Equal(r.calls, want) {
		t.Fatalf("aufrufe %q", r.calls)
	}
	if !strings.Contains(r.out.String(), "Peer-ID:   12D3KooWTest") || !strings.Contains(r.out.String(), "http://127.0.0.1:7712/v1") {
		t.Fatalf("ausgabe:\n%s", r.out)
	}
}

// TestSetupSecondInstance: eine weitere Instanz meidet die Ports des
// vorhandenen Knotens, auch wenn er nicht läuft; ohne Modelle wird nichts
// angeboten, und ohne Zustimmung entsteht weder Kopie noch Dienst.
func TestSetupSecondInstance(t *testing.T) {
	r := newSetupRun(t, "1\n\n\nn\nn\n")
	if _, _, err := createConfig(r.env.defaultPath, true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.dir, "kredit-test", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	cfg := loadCfg(t, path)
	if cfg.Node.Gateway != "127.0.0.1:7712" || !strings.HasSuffix(cfg.Node.Listen[0], "/4712/quic-v1") {
		t.Fatalf("ports: %s %v", cfg.Node.Gateway, cfg.Node.Listen)
	}
	if cfg.Node.DataDir != filepath.Dir(path) {
		t.Fatalf("datenverzeichnis %s", cfg.Node.DataDir)
	}
	if cfg.Tasks.PrivacyClass != "public" {
		t.Fatalf("offenes netz ohne modell: freigabeklasse %q, erwartet public", cfg.Tasks.PrivacyClass)
	}
	if cfg.Node.Provide || len(cfg.Backends) != 1 || len(cfg.Backends[0].Models) != 0 {
		t.Fatalf("ohne modelle: provide %v backends %v", cfg.Node.Provide, cfg.Backends)
	}
	if len(r.calls) != 0 {
		t.Fatalf("aufrufe ohne zustimmung: %q", r.calls)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "bin")); !os.IsNotExist(err) {
		t.Fatalf("programm ohne zustimmung kopiert: %v", err)
	}
	if !strings.Contains(r.out.String(), "run -config "+path) {
		t.Fatalf("startbefehl fehlt:\n%s", r.out)
	}
	if got := unitName(path, r.env.defaultPath); got != "swarmainet-kredit-test" {
		t.Fatalf("dienstname %s", got)
	}
}

// TestSetupJoinPrivate: Beitritt per Link in ein privates Netz; es lauscht
// nur über TCP, die Modelle bietet es den eigenen Geräten an.
func TestSetupJoinPrivate(t *testing.T) {
	srv := fakeOllama(t)
	link := inviteLink(t, "p-home", true)
	r := newSetupRun(t, "3\nkein-link\n"+link+"\n1\n\n\n1\nn\nn\n")
	// Ein Server auf dem vLLM-Port hält seine Modelle dauerhaft geladen.
	r.env.servers = []modelServer{{"vllm", srv.URL + "/v1"}}
	path := filepath.Join(r.dir, ".swarmainet", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	cfg := loadCfg(t, path)
	n := cfg.Node
	if n.NetworkID != "p-home" || n.NetworkKeyFile == "" || len(n.Bootstrap) != 1 {
		t.Fatalf("netz %+v", n)
	}
	for _, a := range n.Listen {
		if !strings.Contains(a, "/tcp/4711") {
			t.Fatalf("privates netz lauscht auf %v", n.Listen)
		}
	}
	if !n.Provide || cfg.Resources.AcceptPublicTasks || len(cfg.Resources.Schedule.Windows) == 0 {
		t.Fatalf("anbieten: provide %v public %v fenster %v", n.Provide, cfg.Resources.AcceptPublicTasks, cfg.Resources.Schedule.Windows)
	}
	if !cfg.Backends[0].Preloaded {
		t.Fatal("vllm nicht als preloaded markiert")
	}
	if ms := cfg.Backends[0].Models; len(ms) != 1 || ms[0].Name != "qwen3:8b" {
		t.Fatalf("modelle %+v", ms)
	}
	if !strings.Contains(r.out.String(), "Ungültiger Link") {
		t.Fatalf("ungültiger link nicht gemeldet:\n%s", r.out)
	}
}

// TestSetupKeepsConfig: Eine vorhandene Konfiguration bleibt unverändert.
func TestSetupKeepsConfig(t *testing.T) {
	r := newSetupRun(t, "n\n")
	path := initAt(t, true)
	before, _ := os.ReadFile(path)
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) || len(r.calls) != 0 {
		t.Fatalf("konfiguration geändert oder dienst angefasst: %q", r.calls)
	}
}

// TestJoinPrivateAfterOpenInit: Wer mit init -open begann und dann einem
// privaten Netz beitritt, lauscht nur noch über TCP (sonst startet der
// Knoten nicht).
func TestJoinPrivateAfterOpenInit(t *testing.T) {
	path := initAt(t, true)
	if err := cmdJoin(path, inviteLink(t, "p-home", true), ""); err != nil {
		t.Fatal(err)
	}
	cfg := loadCfg(t, path)
	if len(cfg.Node.Listen) != 2 {
		t.Fatalf("listen %v", cfg.Node.Listen)
	}
	for _, a := range cfg.Node.Listen {
		if !strings.Contains(a, "/tcp/") {
			t.Fatalf("listen %v", cfg.Node.Listen)
		}
	}
}

// TestRAMReserve: ein Viertel des Arbeitsspeichers, 2 bis 16 GiB.
func TestRAMReserve(t *testing.T) {
	for total, want := range map[float64]float64{4: 2, 7.6: 2, 15.5: 4, 31.3: 8, 62.7: 16, 119.6: 16} {
		if got := ramReserve(total); got != want {
			t.Errorf("ramReserve(%v) = %v, erwartet %v", total, got, want)
		}
	}
	if memTotalGiB() < 0 {
		t.Fatal("negativer arbeitsspeicher")
	}
}

// decodePS kehrt encodePS um (für die Tests).
func decodePS(t *testing.T, enc string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(b)%2 != 0 {
		t.Fatalf("kodierung: %v", err)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

// TestTaskScript: Aufgabe beim Hochfahren als Benutzer ohne Kennwort,
// Pfade mit Leerzeichen und Apostroph richtig zitiert, Firewall nur privat.
func TestTaskScript(t *testing.T) {
	s := taskScript("swarmainet-test", `C:\Users\Max O'Neil\AppData\Local\Programs\AI-Swarms.net\swarmainet.exe`,
		`C:\Users\Max O'Neil\swarmainet-test\config.yaml`, `C:\Users\Max O'Neil\swarmainet-test\swarmainet.log`, `PC\Max O'Neil`, `C:\Temp\e.txt`)
	for _, want := range []string{
		`$exe = 'C:\Users\Max O''Neil\AppData\Local\Programs\AI-Swarms.net\swarmainet.exe'`,
		`$arg = 'run -config "C:\Users\Max O''Neil\swarmainet-test\config.yaml" -log "C:\Users\Max O''Neil\swarmainet-test\swarmainet.log"'`,
		`-UserId 'PC\Max O''Neil' -LogonType S4U`,
		`New-ScheduledTaskTrigger -AtStartup`,
		`$folder = '\AI-Swarms.net\'`,
		`-Profile Private,Domain`,
		`Start-ScheduledTask -TaskPath $folder -TaskName $name`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("fehlt: %s\n%s", want, s)
		}
	}
	if got := decodePS(t, encodePS(s)); got != s {
		t.Fatal("encodePS verliert zeichen")
	}
}

// TestSetupWindowsTask: Unter Windows richtet setup eine geplante Aufgabe
// ein; lehnt die Benutzerkontensteuerung ab, nennt es den Startbefehl.
func TestSetupWindowsTask(t *testing.T) {
	for _, fail := range []bool{false, true} {
		r := newSetupRun(t, "1\n\n\nn\n\n")
		r.env.unitDir, r.env.windowsTask, r.env.user = "", true, `PC\max`
		var script string
		r.env.run = func(name string, args ...string) error {
			r.calls = append(r.calls, name)
			cmd := args[len(args)-1]
			i := strings.Index(cmd, "'-EncodedCommand','")
			if name != "powershell" || i < 0 {
				t.Fatalf("aufruf %s %q", name, args)
			}
			enc := cmd[i+len("'-EncodedCommand','"):]
			script = decodePS(t, enc[:strings.Index(enc, "'")])
			if fail {
				return errors.New("Der Vorgang wurde durch den Benutzer abgebrochen.")
			}
			return nil
		}
		path := filepath.Join(r.dir, "w", "config.yaml")
		if err := cmdSetup(path, r.env); err != nil {
			t.Fatalf("%v\n%s", err, r.out)
		}
		if !strings.Contains(script, "-TaskName $name") || !strings.Contains(script, "$name = 'swarmainet-w'") ||
			!strings.Contains(script, `-log "`+filepath.Join(r.dir, "w", "swarmainet.log")+`"`) {
			t.Fatalf("skript:\n%s", script)
		}
		out := r.out.String()
		if fail != strings.Contains(out, "Geplante Aufgabe nicht eingerichtet") || fail == strings.Contains(out, "Peer-ID:") {
			t.Fatalf("fail=%v, ausgabe:\n%s", fail, out)
		}
		if !fail && !strings.Contains(out, "Get-Content -Encoding UTF8 -Wait") {
			t.Fatalf("protokollhinweis fehlt:\n%s", out)
		}
	}
}

// TestOpenLog: Eine große Protokolldatei wird beim Start beiseitegelegt.
func TestOpenLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "swarmainet.log")
	if err := os.WriteFile(p, make([]byte, maxLogBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openLog(p)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("neu\n")
	f.Close()
	if b, _ := os.ReadFile(p); string(b) != "neu\n" {
		t.Fatalf("neue datei: %q", b)
	}
	if st, err := os.Stat(p + ".1"); err != nil || st.Size() != maxLogBytes+1 {
		t.Fatalf("alte datei: %v", err)
	}
}

// TestCmdLine: angezeigte Befehle lassen sich kopieren, auch mit Leerzeichen.
func TestCmdLine(t *testing.T) {
	win := &setupEnv{windows: true}
	if got, want := win.cmdLine(`C:\Users\Max Muster\AppData\Local\Programs\AI-Swarms.net\swarmainet.exe`, "status", "-config", `C:\Users\Max Muster\.swarmainet\config.yaml`),
		`& "C:\Users\Max Muster\AppData\Local\Programs\AI-Swarms.net\swarmainet.exe" status -config "C:\Users\Max Muster\.swarmainet\config.yaml"`; got != want {
		t.Errorf("windows:\n%s\n%s", got, want)
	}
	if got, want := win.cmdLine(`C:\sw\swarmainet.exe`, "run"), `C:\sw\swarmainet.exe run`; got != want {
		t.Errorf("windows ohne leerzeichen: %s", got)
	}
	unix := &setupEnv{}
	if got, want := unix.cmdLine("/home/max/.local/bin/swarmainet", "run", "-config", "/home/max/mein test/config.yaml"),
		"/home/max/.local/bin/swarmainet run -config '/home/max/mein test/config.yaml'"; got != want {
		t.Errorf("unix:\n%s\n%s", got, want)
	}
	if !strings.Contains(addUserPath(`C:\Users\O'Neil\Programs`), `'C:\Users\O''Neil\Programs'`) {
		t.Error("addUserPath zitiert nicht")
	}
}

// lanAddrs: ein Rechner mit LAN, Docker-Brücke und Loopback.
func lanAddrs() ([]net.Addr, error) {
	var out []net.Addr
	for _, c := range []string{"127.0.0.1/8", "192.168.1.5/24", "172.17.0.1/16"} {
		ip, n, _ := net.ParseCIDR(c)
		n.IP = ip
		out = append(out, n)
	}
	return out, nil
}

// TestSetupRemoteNew: setup schaltet den Fernzugriff ein, legt den ersten
// Client an und zeigt Endpunkte und Schlüssel einmal (spec/remote-access.md § 9).
func TestSetupRemoteNew(t *testing.T) {
	r := newSetupRun(t, "1\n\n\nj\n7711\n\n\nopen-webui\nn\nn\n\n")
	r.env.ifaceAddrs = lanAddrs
	path := filepath.Join(r.dir, ".swarmainet", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	cfg := loadCfg(t, path)
	if !cfg.Remote.Enabled || !slices.Equal(cfg.Remote.Listen, []string{"private:7712"}) {
		t.Fatalf("remote %+v", cfg.Remote)
	}
	cs, err := remote.LoadClients(cfg.Node.DataDir)
	if err != nil || len(cs) != 1 || cs[0].Name != "open-webui" {
		t.Fatalf("clients %+v %v", cs, err)
	}
	out := r.out.String()
	key := regexp.MustCompile(`sk-swarm-[A-Za-z0-9_-]{43}`).FindString(out)
	if key == "" || remote.HashKey(key) != cs[0].KeyHash {
		t.Fatalf("schlüssel fehlt oder falsch:\n%s", out)
	}
	for _, want := range []string{"192.168.1.5, 172.17.0.1", "http://192.168.1.5:7712/v1", "http://172.17.0.1:7712/v1", "Bitte einen freien Port", "im Klartext", "client add -config"} {
		if !strings.Contains(out, want) {
			t.Errorf("fehlt %q:\n%s", want, out)
		}
	}
}

// TestSetupRemoteExisting: bei einer vorhandenen Konfiguration ändert setup
// nur den Abschnitt remote:, Kommentare bleiben; ein vergebener Name wird
// erneut erfragt.
func TestSetupRemoteExisting(t *testing.T) {
	path := initAt(t, true)
	cfg := loadCfg(t, path)
	if _, err := remote.AddClient(cfg.Node.DataDir, "standard", "", 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	r := newSetupRun(t, "\nj\n7800\n\n\nzwei\nn\nn\n\n")
	r.env.ifaceAddrs = lanAddrs
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	after, _ := os.ReadFile(path)
	if !strings.Contains(string(after), "# Je Modell ein Eintrag") || !strings.Contains(string(before), "# Je Modell ein Eintrag") {
		t.Fatal("kommentare verloren")
	}
	cfg = loadCfg(t, path)
	if !cfg.Remote.Enabled || !slices.Equal(cfg.Remote.Listen, []string{"private:7800"}) {
		t.Fatalf("remote %+v", cfg.Remote)
	}
	if cs, _ := remote.LoadClients(cfg.Node.DataDir); len(cs) != 2 || cs[1].Name != "zwei" {
		t.Fatalf("clients %+v", cs)
	}
	if !strings.Contains(r.out.String(), `client "standard" gibt es schon`) {
		t.Fatalf("doppelter name nicht gemeldet:\n%s", r.out)
	}

	// Ein zweiter Aufruf fragt nicht erneut und legt keinen Schlüssel an;
	// TLS bleibt aus, wenn man es nicht einschaltet.
	r = newSetupRun(t, "\n\nn\nn\n")
	r.env.ifaceAddrs = lanAddrs
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatal(err)
	}
	if out := r.out.String(); !strings.Contains(out, "ist eingeschaltet") || strings.Contains(out, "sk-swarm-") || !strings.Contains(out, "http://192.168.1.5:7800/v1") {
		t.Fatalf("zweiter aufruf:\n%s", out)
	}
}

// TestSetupRemoteSeveralNetworks: Instanzen mit mehreren Schwarmnetzen
// bekommen keinen Fernzugriff (§ 2).
func TestSetupRemoteSeveralNetworks(t *testing.T) {
	path := initAt(t, true)
	second := []config.Network{{NetworkID: "zweites", Listen: []string{"/ip4/0.0.0.0/tcp/4712"}}}
	if err := config.UpdateNode(path, map[string]any{"networks": second}); err != nil {
		t.Fatal(err)
	}
	r := newSetupRun(t, "\nn\nn\n")
	r.env.ifaceAddrs = lanAddrs
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.out.String(), "genau einem Schwarmnetz") {
		t.Fatalf("ausgabe:\n%s", r.out)
	}
}

// TestSetupRemoteTLS: mit TLS legt setup die eigene Zertifizierungsstelle an
// und nennt Datei, Fingerabdruck und https-Adressen.
func TestSetupRemoteTLS(t *testing.T) {
	r := newSetupRun(t, "1\n\n\nj\n\nj\nhub-client\nn\nn\n\n")
	r.env.ifaceAddrs = lanAddrs
	path := filepath.Join(r.dir, ".swarmainet", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	cfg := loadCfg(t, path)
	if cfg.Remote.TLSMode() != "auto" {
		t.Fatalf("tls %q", cfg.Remote.TLS)
	}
	ca := filepath.Join(cfg.Node.DataDir, remote.CAFile)
	if _, err := os.Stat(ca); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(cfg.Node.DataDir, remote.CAKeyFile)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("ca-schlüssel: %v", err)
	}
	out := r.out.String()
	for _, want := range []string{"https://192.168.1.5:7712/v1", ca, "SHA-256 "} {
		if !strings.Contains(out, want) {
			t.Errorf("fehlt %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "im Klartext") {
		t.Error("klartext-hinweis trotz tls")
	}
}

// TestSetupRemoteTLSLater: TLS lässt sich bei eingeschaltetem Fernzugriff
// nachträglich einschalten; Clients und Port bleiben.
func TestSetupRemoteTLSLater(t *testing.T) {
	path := initAt(t, true)
	if err := config.UpdateSection(path, "remote", map[string]any{"enabled": true, "listen": []string{"private:7800"}}); err != nil {
		t.Fatal(err)
	}
	cfg := loadCfg(t, path)
	if _, err := remote.AddClient(cfg.Node.DataDir, "open-webui", "", 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	r := newSetupRun(t, "\nj\nn\nn\n")
	r.env.ifaceAddrs = lanAddrs
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	cfg = loadCfg(t, path)
	if cfg.Remote.TLSMode() != "auto" || !slices.Equal(cfg.Remote.Listen, []string{"private:7800"}) {
		t.Fatalf("remote %+v", cfg.Remote)
	}
	if cs, _ := remote.LoadClients(cfg.Node.DataDir); len(cs) != 1 {
		t.Fatalf("clients %+v", cs)
	}
	out := r.out.String()
	for _, want := range []string{"https://192.168.1.5:7800/v1", remote.CAFile, "SHA-256 ", "auf https://"} {
		if !strings.Contains(out, want) {
			t.Errorf("fehlt %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "sk-swarm-") {
		t.Error("neuer schlüssel angezeigt")
	}
}

// TestSetupPrivacyDeclined: Wer im offenen Netz ohne Modell nein sagt,
// behält trusted; im privaten Netz fragt setup nicht.
func TestSetupPrivacyDeclined(t *testing.T) {
	r := newSetupRun(t, "1\n\nn\nn\nn\n")
	path := filepath.Join(r.dir, "x", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatalf("%v\n%s", err, r.out)
	}
	if c := loadCfg(t, path); c.Tasks.PrivacyClass != "trusted" || !strings.Contains(r.out.String(), "bleibt trusted") {
		t.Fatalf("freigabeklasse %q:\n%s", c.Tasks.PrivacyClass, r.out)
	}
	r = newSetupRun(t, "2\n\nn\nn\n")
	path = filepath.Join(r.dir, "y", "config.yaml")
	if err := cmdSetup(path, r.env); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.out.String(), "Eigene Anfragen") || loadCfg(t, path).Tasks.PrivacyClass != "trusted" {
		t.Fatalf("privates netz:\n%s", r.out)
	}
}
