// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/jobs"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/membership"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/p2p"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/rem"
)

type Node struct {
	Cfg   config.Config
	ID    *identity.Identity
	REM   *rem.Manager
	Local *Local
	// P2P ist das erste Netz, Nets alle Netze (Nets[0] == P2P), je mit
	// eigenem Host (spec/p2p-layer.md § 9).
	P2P      *p2p.Node
	Nets     []*p2p.Node
	Receipts *receipt.Store
	// credit: Konten je Peer aus den Quittungen, creditGate die Zulassung
	// danach (nil ohne credit.enforce); spec/credit.md.
	credit     *credit.Ledger
	creditGate *credit.Gate
	// bonuses: Boni auf Quittungen eigener Aufträge (spec/credit.md § 6.1).
	bonuses *credit.Bonuses
	// Profile: Kompetenzprofil aus eigenen Beobachtungen (spec/cooperation.md § 2).
	Profile *profile.Profile
	Orch    *orchestrator.Orchestrator
	version string
	started time.Time
	// NetErrors: Netze, die wegen ihres Zertifikats nicht gestartet sind.
	NetErrors []string

	// Asynchrone Aufträge (jobs.go); jobCtx endet mit dem Knoten.
	jobs    *jobs.Store
	jobCtx  context.Context
	jobStop context.CancelFunc
	// Prüfpunkte, die dieser Knoten als Ersatzkoordinator hält (lease.go).
	heldMu sync.Mutex
	held   map[string]*heldLease
	// Kanarienaufgaben (canary.go).
	canaryOnce sync.Once
	canaries   *canaryState
	// Bezug der Embedding- und Reranking-Modelle (refs.go).
	embeds  *modelRefs[protocol.EmbedInfo]
	reranks *modelRefs[protocol.RerankInfo]
	// regen: zuletzt beantwortete Unterhaltungen („Neu generieren“, feedback.go).
	regen regenMemory
}

// Options erlaubt Tests, Sensoren und Energiequelle zu ersetzen.
type Options struct {
	Identity *identity.Identity // nur für das erste Netz
	HW       rem.HWSensor
	Energy   rem.EnergySource
	// Version des Programms, nur für die Statusanzeige.
	Version string
}

func New(ctx context.Context, cfg config.Config, o Options) (*Node, error) {
	dir := cfg.Node.DataDir
	nets := cfg.AllNetworks()
	id := o.Identity
	if id == nil {
		var err error
		if id, err = identity.LoadOrCreate(nets[0].IdentityFile); err != nil {
			return nil, err
		}
	}
	hw := o.HW
	if hw == nil {
		hw = rem.SystemSensor{}
	}
	energy := o.Energy
	if energy == nil && cfg.Resources.Energy.Source == "home_assistant" {
		energy = &rem.HomeAssistantSource{Cfg: cfg.Resources.Energy.HomeAssistant, Mode: cfg.Resources.Energy.Mode, Client: &http.Client{Timeout: 10 * time.Second}}
	}
	// accept_public_tasks gilt je Netz und wird in der P2P-Schicht geprüft;
	// der Ressourcenmanager lässt öffentliche Aufträge zu, wenn ein Netz sie annimmt.
	res := cfg.Resources
	res.AcceptPublicTasks = slices.ContainsFunc(nets, func(s config.NetworkSettings) bool { return s.AcceptPublic })
	m, err := rem.New(res, hw, energy, rem.LoadUsage(filepath.Join(dir, "gpu-usage.json")))
	if err != nil {
		return nil, err
	}
	if dir != "" {
		// Pause und Sofort-Stopp überstehen einen Neustart.
		if err := m.Persist(filepath.Join(dir, "control.json")); err != nil {
			slog.Warn("bedienzustand", "err", err)
		}
		switch st := m.Status(); {
		case st.Stopped:
			slog.Warn("sofort-stopp aus voriger sitzung aktiv: keine fremden aufträge; aufheben mit swarmainet resume")
		case st.Paused:
			slog.Info("pause aus voriger sitzung aktiv: keine fremden aufträge; fortsetzen mit swarmainet resume")
		}
	}
	go m.Run(ctx)

	store, err := receipt.OpenStoreWith(filepath.Join(dir, "receipts.jsonl"), receiptRetention(cfg.Credit))
	if err != nil {
		return nil, err
	}
	backends := cfg.Backends
	if cfg.Node.Helper {
		backends = nil // Helferknoten rechnen nicht
	}
	local := NewLocal(backends, m)
	n := &Node{Cfg: cfg, ID: id, REM: m, Local: local, Receipts: store, started: time.Now(), version: o.Version,
		Profile: profile.Open(filepath.Join(dir, "profile.json")), jobs: jobs.Open(filepath.Join(dir, "jobs.json"))}
	n.credit = credit.NewLedger(creditParams(cfg.Credit), nil)
	store.Subscribe(n.credit.Add)
	if cfg.Credit.Enforce {
		// Ein Gate für alle Netze: sie teilen sich die Slots.
		n.creditGate = &credit.Gate{L: n.credit, Share: cfg.Credit.UnchokeShare, Slots: cfg.Resources.Hardware.MaxParallelJobs}
	}
	n.jobCtx, n.jobStop = context.WithCancel(context.Background())
	n.held = map[string]*heldLease{}
	go n.watchLeases(n.jobCtx)
	n.startOpenWebUIFeedback(n.jobCtx)
	// Ressourcenmanager, Backends und Quittungen teilen sich alle Netze;
	// fremde Aufträge aus allen Netzen konkurrieren um dieselben Slots.
	for i, s := range nets {
		nid := id
		if i > 0 && s.IdentityFile != nets[0].IdentityFile {
			if nid, err = identity.LoadOrCreate(s.IdentityFile); err != nil {
				n.Close()
				return nil, err
			}
		}
		mem, err := loadMembership(s, nid, dir)
		if err != nil {
			err = fmt.Errorf("netz %s: %w", s.NetworkID, err)
			if i == 0 {
				n.Close()
				return nil, err
			}
			// Ein Mitgliedsnetz ohne gültiges Zertifikat läuft nicht, die anderen schon.
			slog.Error("netz nicht gestartet", "err", err)
			n.NetErrors = append(n.NetErrors, err.Error())
			continue
		}
		pn, err := p2p.New(ctx, p2p.Options{
			Membership: mem, AllowedTools: s.AllowedTools,
			Identity: nid, Listen: s.Listen, NetworkID: s.NetworkID,
			PSKFile: s.NetworkKeyFile, MDNS: s.MDNS,
			StaticPeers: s.StaticPeers, Bootstrap: s.Bootstrap, Trackers: s.Trackers, TrustedPeers: s.TrustedPeers,
			Provide: s.Provide && !cfg.Node.Helper, AcceptsPublic: s.AcceptPublic,
			RelayService: relayMode(cfg.Node.Helper, s.RelayService), PEX: s.PEX,
			RelayLimits: p2p.RelayLimits(s.RelayLimits), DNSSeeds: s.DNSSeeds,
			PeerCache: filepath.Join(dir, "peers-"+s.NetworkID+".json"),
			DHTServer: dhtServer(cfg.Node.Helper, s.DHTServer), AnnouncePrivate: s.AnnouncePrivate, Announce: s.Announce, PortMapping: s.PortMapping,
			Provider: local, Receipts: store, Coordinator: jobCoordinator{n}, Leases: leaseHolder{n},
			Credit: n.creditGate, CreditMembers: cfg.Credit.Members,
		})
		if err != nil {
			n.Close()
			return nil, fmt.Errorf("netz %s: %w", s.NetworkID, err)
		}
		n.Nets = append(n.Nets, pn)
	}
	n.P2P = n.Nets[0]
	// Boni gibt es nur auf eigene Aufträge; das Journal liest die Quittungen
	// erst, wenn alle eigenen Identitäten bekannt sind.
	own := map[string]bool{}
	for _, pn := range n.Nets {
		own[pn.ID().String()] = true
	}
	if n.bonuses, err = credit.OpenBonuses(dir, n.credit, func(c string) bool { return own[c] }); err != nil {
		n.Close()
		return nil, err
	}
	store.Subscribe(n.bonuses.Receipt)
	if err := n.bonuses.Compact(); err != nil {
		slog.Warn("kredit: journal der boni nicht gekürzt", "err", err)
	}
	store.SubscribeDropped(n.bonuses.Forget)
	store.SubscribeDropped(n.credit.Forget)
	if n.Profile != nil {
		n.Profile.OnSignal = n.bonusSignal
	}
	n.Orch = &orchestrator.Orchestrator{Dir: n, Exec: n, Parallel: 3,
		Default: orchestrator.Pattern(cfg.Tasks.Pattern), Rate: n.rate, Check: n.checkCode,
		RouterAgent: cfg.Cooperation.RouterAgent, Discover: n.discover, ImageOCR: cfg.Tasks.ImageOCR,
		SpeechVoices: cfg.Tasks.SpeechVoices,
		FirstToken:   time.Duration(cfg.Tasks.FirstTokenTimeoutS) * time.Second}
	n.embeds = openEmbedRefs(cfg.Node.DataDir)
	n.Orch.EmbedRef = n.embeds.accept
	n.reranks = openRerankRefs(cfg.Node.DataDir)
	n.Orch.RerankRef = n.reranks.accept
	if n.Profile != nil {
		n.Profile.SetSelection(n.selection())
		n.Orch.FirstTokens = &n.Profile.FirstTokens
	}
	if cfg.Cooperation.Selection == "bandit" {
		// Regler wirken nur mit dem Bandit (spec/cooperation.md § 4).
		n.Orch.Choose, n.Orch.Theta = n.choose, n.Profile.Theta
		// Tempostufe des Latenz-Reglers (spec/cooperation.md § 4.3).
		n.Orch.Speed = n.Profile.Speed
		// Rollen nach Kompetenzprofil besetzen (spec/cooperation.md § 3.1).
		n.Orch.Cast = n.cast
		// Messwerte bei Planung und Besetzung (spec/cooperation.md § 6.3).
		n.Orch.Measure = n.measure
	}
	return n, nil
}

func (n *Node) Close() error {
	if n.jobStop != nil {
		n.jobStop()
	}
	var errs []error
	for _, pn := range n.Nets {
		errs = append(errs, pn.Close())
	}
	return errors.Join(errs...)
}

// relayMode: Helferknoten bieten immer Relay an (spec/p2p-layer.md § 6.1).
func relayMode(helper bool, mode string) string {
	if helper {
		return p2p.RelayOn
	}
	return mode
}

// dhtServer: Helferknoten sind immer DHT-Server (spec/p2p-layer.md § 6.1).
func dhtServer(helper bool, mode string) string {
	if helper && mode == "auto" {
		return "true"
	}
	return mode
}

// net liefert den Knoten eines Netzes; unbekannt: das erste.
func (n *Node) net(id string) *p2p.Node {
	for _, pn := range n.Nets {
		if pn.NetworkID() == id {
			return pn
		}
	}
	return n.P2P
}

// Agents implementiert orchestrator.Directory: eigene und entfernte Agenten
// aller Netze. Welche davon ein Auftrag nutzen darf, entscheidet die
// Freigabeklasse über Trusted (vertraut nur im privaten Netz oder als
// trusted_peer).
func (n *Node) Agents() []orchestrator.Agent {
	out := n.Local.Agents()
	for _, pn := range n.Nets {
		out = append(out, pn.RemoteAgents()...)
	}
	return out
}

// Execute implementiert orchestrator.Executor. Eigene Inferenz zählt als
// eigene Nutzung und hat Vorrang vor fremden Aufträgen.
func (n *Node) Execute(ctx context.Context, a orchestrator.Agent, t orchestrator.Task) (protocol.Result, error) {
	if a.Local {
		done := n.REM.BeginOwnUse()
		defer done()
		return n.Local.RunLocal(ctx, a.ID, t)
	}
	// Teilaufträge gehen nur über das Netz, in dem der Agent angeboten wird.
	return n.net(a.Network).Execute(ctx, a, t)
}

// discover sucht im offenen Netz fehlende Anbieter über die DHT.
func (n *Node) discover(ctx context.Context, skill string) {
	for _, pn := range n.Nets {
		pn.Discover(ctx, skill) // nur offene Netze suchen
	}
}

// taskDeadline: Frist eines eigenen Auftrags. decompose (angefordert oder als
// Standardmuster) bekommt decompose_deadline_s, weil Planer, Teilaufgaben in
// Wellen und Synthese nacheinander laufen; 0 heißt jeweils ohne eigene Frist
// bzw. wie deadline_s.
func taskDeadline(t config.Tasks, p orchestrator.Pattern) time.Duration {
	s := t.DeadlineS
	if p == "" {
		p = orchestrator.Pattern(t.Pattern)
	}
	if p == orchestrator.PatternDecompose && t.DecomposeDeadlineS > 0 {
		s = t.DecomposeDeadlineS
	}
	return time.Duration(s) * time.Second
}

// Ask bearbeitet einen eigenen Auftrag mit den Standardgrenzen aus der Konfiguration.
func (n *Node) Ask(ctx context.Context, req orchestrator.Request) (*orchestrator.Answer, error) {
	a := n.Cfg.Tasks // ohne Muster wählt der Orchestrator (Regel oder Bandit)
	if req.Privacy == "" {
		req.Privacy = protocol.PrivacyClass(a.PrivacyClass)
	}
	if req.Limits.MaxTokens == 0 {
		req.Limits.MaxTokens = a.MaxTokens
	}
	if req.Limits.Deadline.IsZero() {
		if d := taskDeadline(a, req.Pattern); d > 0 {
			req.Limits.Deadline = time.Now().Add(d)
		}
	}
	if req.Limits.MaxSubtasks == 0 {
		req.Limits.MaxSubtasks = a.MaxSubtasks
	}
	req.Limits.MaxDepth = 1 // Phase 1: keine Weiterdelegation
	if req.PseudonymizeTerms == nil {
		req.PseudonymizeTerms = a.PseudonymizeTerms
	}
	// Dieselbe Unterhaltung noch einmal: die vorige Antwort war wohl nicht gut
	// (spec/cooperation.md § 2.6).
	convKey := conversationKey(req)
	n.regenerated(convKey)
	n.Local.refreshLoaded(ctx)
	start := time.Now()
	ans, err := n.Orch.Run(ctx, req)
	if errors.Is(err, orchestrator.ErrNoAgent) || errors.Is(err, orchestrator.ErrToolsNotAllowed) {
		slog.Warn("kein agent wählbar", "bekannt", len(n.Agents()), "freigabe", req.Privacy, "werkzeuge", len(req.Tools) > 0, "beschränkt_auf", req.Agents)
	}
	if err == nil {
		// Für den Latenz-Regler zählen nur Aufträge, deren Dauer das Muster
		// bestimmt: nicht mit Werkzeugen, asynchron, Audio oder Bilderzeugung.
		latency := len(req.Tools) == 0 && req.Job == nil && req.Audio == nil && req.ImageGen == nil
		n.recordProfile(ans, time.Since(start), latency)
		n.recordChecks(ans)
		n.canaryAfter(ans)
		if convKey != "" {
			n.regen.remember(convKey, ans.TaskID, time.Now())
		}
	}
	if ans != nil {
		slog.Info("auftrag", "task", ans.TaskID, "muster", ans.Pattern, "skill", ans.Skill, "urteil", ans.Verdict, "schritte", len(ans.Steps),
			"rollen", roles(req.Messages), "werkzeuge", len(req.Tools) > 0, "antwortete", answeredBy(ans.Steps), "err", err)
	}
	return ans, err
}

type Status struct {
	NetErrors []string             `json:"network_errors,omitempty"`
	Version   string               `json:"version,omitempty"`
	PeerID    string               `json:"peer_id"`
	Addrs     []string             `json:"addrs"`
	Private   bool                 `json:"private_network"`
	Relay     bool                 `json:"relay_service"`
	Relays    []string             `json:"relay_reservations"`
	Hints     []string             `json:"hints,omitempty"`
	DHT       *p2p.DHTInfo         `json:"dht,omitempty"`
	Uptime    string               `json:"uptime"`
	Provide   bool                 `json:"provide"`
	Local     []orchestrator.Agent `json:"local_agents"`
	Offered   []protocol.AgentInfo `json:"offered_agents"`
	Peers     []p2p.PeerInfo       `json:"peers"` // aller Netze
	Networks  []NetStatus          `json:"networks"`
	REM       rem.Status           `json:"resources"`
	Receipts  int                  `json:"receipts"`
	// ReceiptsOwn: davon eigene Aufzeichnungen ohne Quittung des
	// Koordinators (spec/credit.md § 8).
	ReceiptsOwn int                        `json:"receipts_own"`
	Ledger      map[string]receipt.Summary `json:"ledger"`
	// Embeddings: Embedding-Modelle eigener und vertrauter Knoten.
	Embeddings []EmbedModel `json:"embedding_models,omitempty"`
	// Rerankers: Reranking-Modelle eigener und vertrauter Knoten.
	Rerankers []RerankModel `json:"rerank_models,omitempty"`
	// OCRModels: OCR-Modelle eigener und vertrauter Knoten (spec/ocr.md § 6).
	OCRModels []OCRModel `json:"ocr_models,omitempty"`
	// SpeechModels: Sprachmodelle eigener und vertrauter Knoten mit Stimmen
	// (spec/speech.md § 6).
	SpeechModels []orchestrator.SpeechModel `json:"speech_models,omitempty"`
}

// NetStatus beschreibt ein Netz; die Felder oben in Status sind die des
// ersten Netzes.
type NetStatus struct {
	NetworkID string   `json:"network_id"`
	PeerID    string   `json:"peer_id"`
	Addrs     []string `json:"addrs"`
	Private   bool     `json:"private_network"`
	Reach     string   `json:"reachability,omitempty"` // offenes Netz: public | private | unknown
	// ReachFam: je Adressfamilie (ip4, ip6), z. B. hinter DS-Lite ip4 private, ip6 public
	ReachFam map[string]string `json:"reachability_by_family,omitempty"`
	Relay    bool              `json:"relay_service"`
	Relays   []string          `json:"relay_reservations"`
	Hints    []string          `json:"hints,omitempty"`
	DHT      *p2p.DHTInfo      `json:"dht,omitempty"`
	Mapping  *p2p.MappingInfo  `json:"port_mapping,omitempty"`
	Peers    int               `json:"peers"`
	Member   *p2p.MemberInfo   `json:"membership,omitempty"`
}

func netStatus(pn *p2p.Node) NetStatus {
	return NetStatus{
		NetworkID: pn.NetworkID(), PeerID: pn.ID().String(), Addrs: pn.Addrs(),
		Private: pn.Private(), Reach: pn.Reachability(), ReachFam: pn.FamilyReachability(), Relay: pn.RelayService(), Relays: pn.Reservations(),
		Hints: pn.Hints(), DHT: pn.DHTInfo(), Mapping: pn.MappingInfo(), Peers: len(pn.Peers()), Member: pn.MemberInfo(),
	}
}

func (n *Node) Status() Status {
	n.Local.refreshLoaded(context.Background())
	first := netStatus(n.P2P)
	st := Status{
		NetErrors: n.NetErrors,
		PeerID:    first.PeerID, Addrs: first.Addrs,
		Private: first.Private, Relay: first.Relay, Relays: first.Relays,
		Hints: first.Hints, DHT: first.DHT,
		Uptime:  time.Since(n.started).Truncate(time.Second).String(),
		Version: n.version,
		Provide: n.Cfg.Node.Provide,
		Local:   n.Local.Agents(), Offered: n.Local.Offer(),
		REM:      n.REM.Status(),
		Receipts: n.Receipts.Count(), ReceiptsOwn: n.Receipts.CountOwn(), Ledger: map[string]receipt.Summary{},
		Embeddings:   n.embedStatus(),
		Rerankers:    n.rerankStatus(),
		OCRModels:    n.ocrStatus(),
		SpeechModels: n.speechStatus(),
	}
	if h := controlHint(st.REM); h != "" {
		st.Hints = append([]string{h}, st.Hints...)
	}
	for _, pn := range n.Nets {
		st.Networks = append(st.Networks, netStatus(pn))
		st.Peers = append(st.Peers, pn.Peers()...)
		maps.Copy(st.Ledger, n.Receipts.Summary(pn.ID().String()))
	}
	return st
}

// controlHint: Hinweis, solange Pause oder Sofort-Stopp gilt; sie überstehen
// einen Neustart, deshalb soll niemand rätseln, warum keine Aufträge kommen.
func controlHint(s rem.Status) string {
	since := ""
	if s.Since != nil && !s.Since.IsZero() {
		since = " seit " + s.Since.Local().Format("02.01.2006 15:04")
	}
	switch {
	case s.Stopped:
		return "Sofort-Stopp aktiv" + since + ": keine fremden Aufträge, auch nach einem Neustart. Aufheben mit swarmainet resume."
	case s.Paused:
		return "Pausiert" + since + ": keine fremden Aufträge, auch nach einem Neustart. Fortsetzen mit swarmainet resume."
	}
	return ""
}

// checkSkills weist beim Start auf unbekannte Namen unter skills und strengths
// hin: Ein Tippfehler macht ein Modell sonst stillschweigend ungeeignet.
func checkSkills(backends []config.Backend) {
	for _, b := range backends {
		for _, md := range b.Models {
			for _, f := range []struct {
				field string
				names []string
			}{{"skills", md.Skills}, {"strengths", slices.Sorted(maps.Keys(md.Strengths))}} {
				for _, s := range f.names {
					hint, warn := orchestrator.CheckSkill(s)
					if hint == "" {
						continue
					}
					level := slog.LevelInfo
					if warn {
						level = slog.LevelWarn
					}
					slog.Log(context.Background(), level, "fähigkeit in der konfiguration: "+hint,
						"agent", agentID(b.Name, md.Name), "feld", f.field, "name", s)
				}
			}
		}
	}
}

// ProbeBackends protokolliert, welche Modelle erreichbar sind.
func (n *Node) ProbeBackends(ctx context.Context) {
	if !n.Cfg.Node.Helper {
		checkSkills(n.Cfg.Backends)
	}
	for id, err := range n.Local.Probe(ctx) {
		if err != nil {
			slog.Warn("lokaler agent nicht verfügbar", "agent", id, "err", err)
		} else {
			slog.Info("lokaler agent bereit", "agent", id)
		}
	}
	go probeLoop(n.jobCtx, "embedding", n.Local.ProbeEmbed)
	go probeLoop(n.jobCtx, "reranking", n.Local.ProbeRerank)
	if len(n.Local.order) == 0 && !n.Cfg.Node.Helper {
		slog.Warn(fmt.Sprintf("keine modelle konfiguriert; bitte backends[].models in der konfiguration ergänzen"))
	}
}

// Bedienfunktionen für das lokale Gateway.

func (n *Node) StatusJSON() any { return n.Status() }
func (n *Node) Pause() error    { return n.REM.Pause() }
func (n *Node) Resume() error   { return n.REM.Resume() }

// Stop ist der Sofort-Stopp: laufende Fremdjobs abbrechen, keine Annahmen
// mehr, auch nach einem Neustart (bis Resume).
func (n *Node) Stop() error { return n.REM.EmergencyStop() }

func (n *Node) Connect(ctx context.Context, addr string) error { return n.P2P.Connect(ctx, addr) }

// Ping prüft den Weg zu einem Peer (Peer-ID oder Multiadresse) im Netz
// network; leer: im Netz, das den Peer kennt, sonst im ersten.
func (n *Node) Ping(ctx context.Context, target, network string) (any, error) {
	pn := n.P2P
	if network != "" {
		if pn = n.net(network); pn.NetworkID() != network {
			return nil, fmt.Errorf("netz %q nicht konfiguriert", network)
		}
	} else {
		for _, x := range n.Nets {
			if x.Knows(target) {
				pn = x
				break
			}
		}
	}
	return pn.Ping(ctx, target)
}

// roles: Reihenfolge der Rollen eines Auftrags fürs Protokoll, nie Inhalte.
func roles(msgs []protocol.ChatMessage) string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		out[i] = m.Role
	}
	return strings.Join(out, ",")
}

// answeredBy: Familie des Agenten im letzten Schritt.
func answeredBy(steps []orchestrator.Step) string {
	if len(steps) == 0 {
		return ""
	}
	return steps[len(steps)-1].Family
}

// loadMembership liest das Zertifikat eines Mitgliedsnetzes. Vertraut wird dem
// Wurzelschlüssel aus der Konfiguration, nicht dem in der Datei.
func loadMembership(s config.NetworkSettings, id *identity.Identity, dataDir string) (*p2p.Membership, error) {
	if s.Membership == nil {
		return nil, nil
	}
	b, err := membership.ReadBundle(s.Membership.CertFile)
	if err != nil {
		return nil, fmt.Errorf("zertifikat: %w", err)
	}
	if b.Root != s.Membership.Root {
		return nil, fmt.Errorf("zertifikat %s gehört zu einem anderen wurzelschlüssel", s.Membership.CertFile)
	}
	root, err := membership.DecodeRoot(s.Membership.Root)
	if err != nil {
		return nil, err
	}
	net, err := membership.NewNetwork(s.NetworkID, root)
	if err != nil {
		return nil, err
	}
	store := membership.CRLStoreFile(dataDir, s.NetworkID)
	if err := net.LoadCRLs(store, time.Now()); err != nil {
		return nil, fmt.Errorf("sperrlisten: %w", err)
	}
	if _, err := net.Admit(b.Chain, id.ID.String(), time.Now()); err != nil {
		return nil, fmt.Errorf("eigenes zertifikat: %w", err)
	}
	mem := &p2p.Membership{Network: net, Chain: b.Chain, Root: s.Membership.Root, CertFile: s.Membership.CertFile,
		CRLStore: store, CRLInbox: membership.CRLInbox(dataDir, s.NetworkID)}
	var redeem sync.Mutex
	mem.Redeem = func(token, subject string) ([]membership.Cert, error) {
		redeem.Lock()
		defer redeem.Unlock()
		// Das Buch wird je Vorgang neu gelesen, weil `member invite` es schreibt.
		admin, err := membership.OpenAdmin(dataDir, s.NetworkID, "", time.Now())
		if err != nil {
			return nil, err
		}
		return admin.Redeem(token, subject, time.Now())
	}
	mem.Renew = func(subject, role, name string) ([]membership.Cert, error) {
		redeem.Lock()
		defer redeem.Unlock()
		admin, err := membership.OpenAdmin(dataDir, s.NetworkID, "", time.Now())
		if err != nil {
			return nil, err
		}
		return admin.Renew(subject, role, name, time.Now())
	}
	return mem, nil
}
