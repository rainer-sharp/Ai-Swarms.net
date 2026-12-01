// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

// Messung Verfügbarkeit (spec/measurement-plan.md, „Availability: failover
// between providers“), Stufe Simulation: k Anbieter desselben Modells fallen
// nach einem festen Plan aus, ein Koordinator ohne eigenes Modell stellt in
// festem Takt Anfragen. Läuft nur mit SWARMAINET_FAILOVER_OUT=<verzeichnis>:
//
//	SWARMAINET_FAILOVER_OUT=/tmp/failover go test -run TestFailoverMeasurement -timeout 30m ./internal/node
//
// Weitere Variablen: SWARMAINET_FAILOVER_SECONDS (Dauer je Aufbau, Standard
// 120), SWARMAINET_FAILOVER_SEED (Startwert, Standard 1).

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

const (
	foLatency  = 300 * time.Millisecond // Antwortzeit des Test-Backends
	foMeanUp   = 6 * time.Second        // mittlere Zeit zwischen Ausfällen
	foMeanDown = 1500 * time.Millisecond
	foInterval = 150 * time.Millisecond // Takt der Anfragen
	foDeadline = 5 * time.Second        // Frist je Anfrage
)

// Ausfallarten in der Simulation.
const (
	outageDown    = "knoten weg"     // Close, danach Neustart mit gleicher Identität und gleichem Port
	outageRefuse  = "absage"         // Ressourcenmanager pausiert
	outageBackend = "backend-fehler" // Backend antwortet mit 500
)

var outageKinds = []string{outageDown, outageRefuse, outageBackend}

type outage struct {
	Start, End time.Duration
	Kind       string
}

// outagePlan: abwechselnd Betrieb (exponentiell, Mittel foMeanUp) und
// Ausfall (Mittel foMeanDown), Ausfallarten reihum.
func outagePlan(r *rand.Rand, d time.Duration, first int) []outage {
	var out []outage
	t := time.Duration(r.ExpFloat64() * float64(foMeanUp))
	for i := first; t < d; i++ {
		down := max(200*time.Millisecond, time.Duration(r.ExpFloat64()*float64(foMeanDown)))
		out = append(out, outage{Start: t, End: min(t+down, d), Kind: outageKinds[i%len(outageKinds)]})
		t += down + time.Duration(r.ExpFloat64()*float64(foMeanUp))
	}
	return out
}

// foBackend: Test-Backend mit fester Latenz, das auf Wunsch mit 500 antwortet.
type foBackend struct {
	srv  *httptest.Server
	fail atomic.Bool
	last atomic.Int64 // Zeitpunkt der letzten Chat-Anfrage (UnixNano)
}

func newFOBackend(t *testing.T) *foBackend {
	b := &foBackend{}
	b.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "m"}}})
			return
		}
		b.last.Store(time.Now().UnixNano())
		select {
		case <-time.After(foLatency):
		case <-r.Context().Done():
			return
		}
		if b.fail.Load() {
			http.Error(w, "backend gestört", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "ok"}}},
			"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 1},
		})
	}))
	t.Cleanup(b.srv.Close)
	return b
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

type foProvider struct {
	id   *identity.Identity
	port int
	be   *foBackend
	mu   sync.Mutex
	node *Node
}

type foRequest struct {
	K         int     `json:"k"`
	At        float64 `json:"at_s"`
	OK        bool    `json:"ok"`
	LatencyMs int64   `json:"latency_ms"`
	Failed    int     `json:"failed_attempts"`
	DuringOut bool    `json:"during_outage"`
	DownAt    int     `json:"providers_down"` // Anbieter im Ausfall bei Beginn der Anfrage
	Error     string  `json:"error,omitempty"`
}

type foSummary struct {
	K              int            `json:"k"`
	Requests       int            `json:"requests"`
	Answered       int            `json:"answered"`
	Share          float64        `json:"share"`
	Low, High      float64        `json:"-"`
	Target         float64        `json:"target"`
	P50, P95       int64          `json:"-"`
	P50Out, P95Out int64          `json:"-"`
	Rejoin         []float64      `json:"rejoin_s"`
	Outages        map[string]int `json:"outages"`
	DownShare      float64        `json:"down_share"`
}

func TestFailoverMeasurement(t *testing.T) {
	outDir := os.Getenv("SWARMAINET_FAILOVER_OUT")
	if outDir == "" {
		t.Skip("nur mit SWARMAINET_FAILOVER_OUT=<verzeichnis> (Messung, dauert Minuten)")
	}
	secs, _ := strconv.Atoi(os.Getenv("SWARMAINET_FAILOVER_SECONDS"))
	if secs <= 0 {
		secs = 120
	}
	seed, _ := strconv.ParseUint(os.Getenv("SWARMAINET_FAILOVER_SEED"), 10, 64)
	if seed == 0 {
		seed = 1
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(outDir, "requests.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	var sums []foSummary
	ks := []int{1, 2, 3}
	if v := os.Getenv("SWARMAINET_FAILOVER_K"); v != "" {
		ks = nil
		for _, f := range strings.Split(v, ",") {
			if k, err := strconv.Atoi(f); err == nil {
				ks = append(ks, k)
			}
		}
	}
	for _, k := range ks {
		s, reqs := runFailover(t, k, time.Duration(secs)*time.Second, seed)
		for _, r := range reqs {
			_ = enc.Encode(r)
		}
		sums = append(sums, s)
	}
	report := failoverReport(sums, secs, seed)
	if err := os.WriteFile(filepath.Join(outDir, "report.md"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + report)
}

func runFailover(t *testing.T, k int, d time.Duration, seed uint64) (foSummary, []foRequest) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	provs := make([]*foProvider, k)
	ids := make([]*identity.Identity, k)
	for i := range provs {
		id, _ := identity.New()
		provs[i] = &foProvider{id: id, port: freePort(t), be: newFOBackend(t)}
		ids[i] = id
	}
	portA := freePort(t)
	a := newTestNodeWith(t, ctx, idA, "eigen", "mistral", []string{"code.go"}, 32000, false, func(c *config.Config) {
		c.Node.Listen = []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", portA)}
	}, ids...)
	addrA := fmt.Sprintf("/ip4/127.0.0.1/tcp/%d/p2p/%s", portA, idA.ID)

	start := func(p *foProvider) {
		n := newTestNodeWith(t, ctx, p.id, "m", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
			c.Node.Listen = []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", p.port)}
			c.Node.StaticPeers = []string{addrA}
			c.Backends[0].URL = p.be.srv.URL + "/v1"
			c.Resources.Hardware.MaxParallelJobs = 8
		}, idA)
		p.mu.Lock()
		p.node = n.Node
		p.mu.Unlock()
	}
	for _, p := range provs {
		start(p)
	}
	seen := func(p *foProvider) bool {
		return slices.ContainsFunc(a.Agents(), func(x orchestrator.Agent) bool { return x.PeerID == p.id.ID.String() })
	}
	waitFor(t, func() bool {
		for _, p := range provs {
			if !seen(p) {
				return false
			}
		}
		return true
	})

	// Ausfallplan je Anbieter, unabhängig voneinander.
	plans := make([][]outage, k)
	counts := map[string]int{}
	var downTotal time.Duration
	for i := range provs {
		plans[i] = outagePlan(rand.New(rand.NewPCG(seed, uint64(i+1))), d, i)
		for _, o := range plans[i] {
			counts[o.Kind]++
			downTotal += o.End - o.Start
		}
	}
	t0 := time.Now()
	var rejoinMu sync.Mutex
	var rejoin []float64
	var wg sync.WaitGroup
	for i, p := range provs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, o := range plans[i] {
				time.Sleep(time.Until(t0.Add(o.Start)))
				switch o.Kind {
				case outageDown:
					p.mu.Lock()
					_ = p.node.Close()
					p.mu.Unlock()
				case outageRefuse:
					p.mu.Lock()
					_ = p.node.REM.Pause()
					p.mu.Unlock()
				case outageBackend:
					p.be.fail.Store(true)
				}
				time.Sleep(time.Until(t0.Add(o.End)))
				switch o.Kind {
				case outageDown:
					// Wiederaufnahme: bis der neue Knoten wieder eine Anfrage
					// an sein Backend weitergibt, nicht nur bis zur Anzeige.
					back := time.Now()
					start(p)
					// Endet der Ausfall erst kurz vor Schluss, kommt keine
					// Anfrage mehr; dann zählt die Wiederaufnahme nicht.
					if back.Sub(t0) > d-2*time.Second {
						continue
					}
					for p.be.last.Load() < back.UnixNano() && time.Since(back) < time.Minute {
						time.Sleep(20 * time.Millisecond)
					}
					rejoinMu.Lock()
					rejoin = append(rejoin, time.Since(back).Seconds())
					rejoinMu.Unlock()
				case outageRefuse:
					p.mu.Lock()
					_ = p.node.REM.Resume()
					p.mu.Unlock()
				case outageBackend:
					p.be.fail.Store(false)
				}
			}
		}()
	}

	// Anfragen in festem Takt, unabhängig davon, wie lange die vorigen dauern.
	downAt := func(at time.Duration) int {
		n := 0
		for _, pl := range plans {
			for _, o := range pl {
				if at >= o.Start && at < o.End {
					n++
				}
			}
		}
		return n
	}
	var reqMu sync.Mutex
	var reqs []foRequest
	var rwg sync.WaitGroup
	for at := time.Duration(0); at < d; at += foInterval {
		time.Sleep(time.Until(t0.Add(at)))
		rwg.Add(1)
		go func(at time.Duration) {
			defer rwg.Done()
			begin := time.Now()
			ans, err := a.Ask(ctx, orchestrator.Request{
				Messages: []protocol.ChatMessage{{Role: "user", Content: "ping"}},
				Pattern:  orchestrator.PatternSingle, Skill: "general", Agents: []string{"fake/m"},
				Limits: protocol.Limits{Deadline: begin.Add(foDeadline)},
			})
			r := foRequest{K: k, At: at.Seconds(), LatencyMs: time.Since(begin).Milliseconds(), DuringOut: downAt(at) > 0, DownAt: downAt(at)}
			if err == nil && ans != nil && strings.TrimSpace(ans.Content) != "" {
				r.OK = true
			} else if err != nil {
				r.Error = err.Error()
			}
			if ans != nil {
				for _, s := range ans.Steps {
					if s.Status == protocol.StatusFailed {
						r.Failed++
					}
				}
			}
			reqMu.Lock()
			reqs = append(reqs, r)
			reqMu.Unlock()
		}(at)
	}
	rwg.Wait()
	wg.Wait()

	s := foSummary{K: k, Requests: len(reqs), Outages: counts, Rejoin: rejoin,
		DownShare: downTotal.Seconds() / (float64(k) * d.Seconds())}
	var lat, latOut []int64
	for _, r := range reqs {
		if r.OK {
			s.Answered++
			if r.DuringOut {
				latOut = append(latOut, r.LatencyMs)
			} else {
				lat = append(lat, r.LatencyMs)
			}
		}
	}
	s.Share = float64(s.Answered) / float64(s.Requests)
	s.Low, s.High = wilson(s.Answered, s.Requests)
	s.Target = 1 - math.Pow(0.2, float64(k))
	s.P50, s.P95 = pct(lat, 50), pct(lat, 95)
	s.P50Out, s.P95Out = pct(latOut, 50), pct(latOut, 95)
	return s, reqs
}

func wilson(x, n int) (float64, float64) {
	if n == 0 {
		return 0, 0
	}
	const z = 1.959964
	p, nf := float64(x)/float64(n), float64(n)
	c := (p + z*z/(2*nf)) / (1 + z*z/nf)
	h := z / (1 + z*z/nf) * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf))
	return c - h, c + h
}

func pct(v []int64, p int) int64 {
	if len(v) == 0 {
		return 0
	}
	v = slices.Clone(v)
	slices.Sort(v)
	return v[min(len(v)-1, len(v)*p/100)]
}

func failoverReport(sums []foSummary, secs int, seed uint64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Simulation: %d s je Aufbau, Startwert %d, Anfrage alle %v, Frist %v, Backend-Latenz %v, u = %.2f (Plan)\n\n",
		secs, seed, foInterval, foDeadline, foLatency, foMeanDown.Seconds()/(foMeanUp+foMeanDown).Seconds())
	b.WriteString("| k | Anfragen | beantwortet | 95 % | Ziel 1 − u^k | Latenz Median/P95 ms (ohne Ausfall) | mit Ausfall | Wiederaufnahme s (Median/max) | Ausfälle | tatsächlicher Ausfallanteil |\n|---|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range sums {
		rj := "–"
		if len(s.Rejoin) > 0 {
			r := slices.Clone(s.Rejoin)
			slices.Sort(r)
			rj = fmt.Sprintf("%.1f / %.1f", r[len(r)/2], r[len(r)-1])
		}
		var out []string
		for _, kind := range outageKinds {
			out = append(out, fmt.Sprintf("%s %d", kind, s.Outages[kind]))
		}
		fmt.Fprintf(&b, "| %d | %d | %.1f %% | [%.1f; %.1f] | %.1f %% | %d / %d | %d / %d | %s | %s | %.1f %% |\n",
			s.K, s.Requests, 100*s.Share, 100*s.Low, 100*s.High, 100*s.Target, s.P50, s.P95, s.P50Out, s.P95Out, rj,
			strings.Join(out, ", "), 100*s.DownShare)
	}
	return b.String()
}
