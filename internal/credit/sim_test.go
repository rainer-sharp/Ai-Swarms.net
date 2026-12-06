// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

// Simulation für das Gate des gegenseitigen Kredits (spec/credit.md § 9):
// ehrliche Knoten, die anfragen und anbieten, Trittbrettfahrer, die nur
// anfragen, und ein Sybil-Angreifer mit neuer Identität je Anfrage. Die
// Konten und das Gate sind die echten (Ledger, Gate), die Uhr ist simuliert.
//
// Der normale Testlauf prüft eine kurze Fassung. Mit
// SWARMAINET_CREDIT_SIM_OUT=<datei> läuft die volle Fassung und schreibt
// eine JSON-Zeile je Aufbau:
//
//	SWARMAINET_CREDIT_SIM_OUT=/tmp/credit-sim.jsonl go test -run TestCreditSimulation -v ./internal/credit

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// simConfig: ein Aufbau der Simulation. Zeit in Sekunden, ein Schritt je Sekunde.
type simConfig struct {
	Name string `json:"name"`
	// Policy: off (keine Grenze); slots (erste Fassung von Stufe 2:
	// Neulingskredit je Identität, Unchoking über aufgerundete Slots);
	// budget_over (Unchoking als Zeitbudget, Neulingskredit je Identität);
	// gate (Gate wie umgesetzt: Fremde und Peers jenseits der Grenze teilen
	// sich das Zeitbudget).
	Policy     string  `json:"policy"`
	Honest     int     `json:"honest"`
	Slots      int     `json:"slots"`       // fremde Slots je ehrlichem Knoten
	JobS       int     `json:"job_s"`       // Dauer eines Teilauftrags
	JobUnits   float64 `json:"job_units"`   // Einheiten je Teilauftrag
	HonestLoad float64 `json:"honest_load"` // Anfragen aller ehrlichen Knoten als Anteil der Kapazität
	FreeRiders int     `json:"free_riders"` // Trittbrettfahrer mit fester Identität
	FreeLoad   float64 `json:"free_load"`   // Anfragen je Trittbrettfahrer als Anteil der Kapazität
	SybilLoad  float64 `json:"sybil_load"`  // Anfragen des Sybil-Angreifers als Anteil der Kapazität
	DeadlineS  int     `json:"deadline_s"`  // so lange versucht ein Auftraggeber es erneut
	DurationS  int     `json:"duration_s"`  // simulierte Zeit
	Unchoke    float64 `json:"unchoke"`     // credit.unchoke_share
	Newcomer   float64 `json:"newcomer"`    // credit.newcomer_units
	Seed       uint64  `json:"seed"`
}

// simClass: Ergebnis je Art von Auftraggeber.
type simClass struct {
	Issued   int     `json:"issued"`
	Served   int     `json:"served"`
	Expired  int     `json:"expired"`
	WaitP50  float64 `json:"wait_p50_s"`
	WaitP95  float64 `json:"wait_p95_s"`
	Capacity float64 `json:"capacity_share"` // Anteil der gesamten Slot-Zeit
	waits    []float64
}

type simResult struct {
	Config        simConfig            `json:"config"`
	Classes       map[string]*simClass `json:"classes"`
	Refused       map[string]int       `json:"refused"` // Ablehnungen nach Grund
	Unchoked      int                  `json:"unchoked"`
	SybilIdentity int                  `json:"sybil_identities"`
}

const (
	classHonest = "honest"
	classFree   = "free_rider"
	classSybil  = "sybil"
)

type simProvider struct {
	id      string
	ledger  *Ledger
	gate    *Gate
	running int
	// Vergleichsvarianten slots und budget_over, nur in der Simulation:
	// Teilaufträge über Unchoking je Peer, Zeitbudget in Slot-Sekunden.
	inUnchoke map[string]bool
	budget    float64
	clock     func() int
}

// admitOld: Zulassung der Vergleichsvarianten. Neulingskredit gilt je
// Identität; nur Peers jenseits ihrer Grenze brauchen Unchoking, bei slots
// über ceil(share · slots) Teilaufträge zugleich, bei budget_over über ein
// Zeitbudget wie im Gate.
func (pr *simProvider) admitOld(c simConfig, peer string) (release func(), unchoked, ok bool) {
	if !pr.ledger.Account(pr.id, peer).OverLimit {
		return func() {}, false, true
	}
	if pr.inUnchoke[peer] {
		return nil, false, false
	}
	switch c.Policy {
	case "slots":
		if len(pr.inUnchoke) >= int(math.Ceil(c.Unchoke*float64(c.Slots))) {
			return nil, false, false
		}
	case "budget_over":
		if pr.budget <= 0 {
			return nil, false, false
		}
	}
	pr.inUnchoke[peer] = true
	start := pr.clock()
	return func() {
		delete(pr.inUnchoke, peer)
		if c.Policy == "budget_over" {
			// Laufzeit wie im Gate; ohne freien Slot lief der Teilauftrag nie.
			pr.budget -= float64(pr.clock() - start)
		}
	}, true, true
}

type simJob struct {
	end      int
	provider *simProvider
	coord    string
	honest   *simProvider // Auftraggeber, wenn ehrlich
	class    string
	release  func()
}

type simRequest struct {
	coord   string
	honest  *simProvider
	class   string
	created int
}

func runCreditSim(c simConfig) simResult {
	rng := rand.New(rand.NewPCG(c.Seed, 0))
	start := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	now := 0
	clock := func() time.Time { return start.Add(time.Duration(now) * time.Second) }
	p := Params{HalfLifeD: 90, NewcomerUnits: c.Newcomer, Growth: 2, MaxUnits: 2000}

	providers := make([]*simProvider, c.Honest)
	for i := range providers {
		l := NewLedger(p, clock)
		providers[i] = &simProvider{id: fmt.Sprintf("honest-%d", i), ledger: l,
			gate:      &Gate{L: l, Share: c.Unchoke, Slots: c.Slots},
			inUnchoke: map[string]bool{}, budget: c.Unchoke * float64(c.Slots) * budgetWindow.Seconds(),
			clock: func() int { return now }}
	}
	res := simResult{Config: c, Refused: map[string]int{},
		Classes: map[string]*simClass{classHonest: {}, classFree: {}, classSybil: {}}}

	// Anfragen je Sekunde aus dem Anteil an der Kapazität.
	capacity := float64(c.Honest*c.Slots) / float64(c.JobS)
	honestRate := c.HonestLoad * capacity / float64(c.Honest)
	freeRate := c.FreeLoad * capacity
	sybilRate := c.SybilLoad * capacity

	var pending []*simRequest
	var jobs []*simJob
	busySlotS := map[string]float64{}

	issue := func(r *simRequest) {
		res.Classes[r.class].Issued++
		pending = append(pending, r)
	}
	for now = 0; now < c.DurationS; now++ {
		// 1. Fertige Teilaufträge: Slot frei, Quittung bei beiden.
		jobs = slices.DeleteFunc(jobs, func(j *simJob) bool {
			if j.end > now {
				return false
			}
			j.provider.running--
			j.release()
			rc := receipt.Receipt{Coordinator: j.coord, Provider: j.provider.id, Status: protocol.StatusOK,
				CompletionTokens: int(c.JobUnits * 1000), FinishedAt: clock()}
			j.provider.ledger.Add(rc)
			if j.honest != nil {
				j.honest.ledger.Add(rc)
			}
			return true
		})
		for _, pr := range providers {
			pr.budget = min(c.Unchoke*float64(c.Slots)*budgetWindow.Seconds(), pr.budget+c.Unchoke*float64(c.Slots))
		}
		// 2. Neue Anfragen, Poisson-verteilt je Quelle und Sekunde.
		for _, h := range providers {
			for range poisson(rng, honestRate) {
				issue(&simRequest{coord: h.id, honest: h, class: classHonest, created: now})
			}
		}
		for f := range c.FreeRiders {
			for range poisson(rng, freeRate) {
				issue(&simRequest{coord: fmt.Sprintf("free-%d", f), class: classFree, created: now})
			}
		}
		for range poisson(rng, sybilRate) {
			res.SybilIdentity++
			issue(&simRequest{coord: fmt.Sprintf("sybil-%d", res.SybilIdentity), class: classSybil, created: now})
		}
		// 3. Offene Anfragen in zufälliger Reihenfolge versuchen; jede probiert
		// die Anbieter in zufälliger Reihenfolge, wie der Koordinator.
		rng.Shuffle(len(pending), func(i, j int) { pending[i], pending[j] = pending[j], pending[i] })
		pending = slices.DeleteFunc(pending, func(r *simRequest) bool {
			cls := res.Classes[r.class]
			if now-r.created > c.DeadlineS {
				cls.Expired++
				return true
			}
			order := rng.Perm(len(providers))
			for _, i := range order {
				pr := providers[i]
				if pr == r.honest {
					continue // eigene Arbeit zählt nicht als fremde
				}
				release := func() {}
				unchoked := false
				switch c.Policy {
				case "gate":
					rel, u, ok := pr.gate.Admit(pr.id, r.coord)
					if !ok {
						res.Refused["credit"]++
						continue
					}
					release, unchoked = rel, u
				case "slots", "budget_over":
					rel, u, ok := pr.admitOld(c, r.coord)
					if !ok {
						res.Refused["credit"]++
						continue
					}
					release, unchoked = rel, u
				}
				if pr.running >= c.Slots {
					release()
					res.Refused["slots"]++
					continue
				}
				if unchoked {
					res.Unchoked++
				}
				pr.running++
				busySlotS[r.class] += float64(c.JobS)
				jobs = append(jobs, &simJob{end: now + c.JobS, provider: pr, coord: r.coord, honest: r.honest,
					class: r.class, release: release})
				cls.Served++
				cls.waits = append(cls.waits, float64(now-r.created))
				return true
			}
			return false
		})
	}
	total := float64(c.Honest*c.Slots) * float64(c.DurationS)
	for name, cls := range res.Classes {
		cls.Capacity = busySlotS[name] / total
		slices.Sort(cls.waits)
		cls.WaitP50, cls.WaitP95 = quantile(cls.waits, 0.5), quantile(cls.waits, 0.95)
	}
	return res
}

func poisson(rng *rand.Rand, mean float64) int {
	// Knuth; die Mittelwerte hier sind klein.
	l, k, prob := math.Exp(-mean), 0, 1.0
	for {
		prob *= rng.Float64()
		if prob <= l {
			return k
		}
		k++
	}
}

func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[min(len(sorted)-1, int(q*float64(len(sorted))))]
}

// simSetups: die Aufbauten des Gates; duration in Sekunden.
func simSetups(duration int, seed uint64) []simConfig {
	base := simConfig{Honest: 8, Slots: 2, JobS: 10, JobUnits: 1, HonestLoad: 0.6, DeadlineS: 120,
		DurationS: duration, Unchoke: 0.1, Newcomer: 20, Seed: seed}
	with := func(name, policy string, f func(*simConfig)) simConfig {
		c := base
		c.Name, c.Policy = name, policy
		if f != nil {
			f(&c)
		}
		return c
	}
	free := func(c *simConfig) { c.FreeRiders, c.FreeLoad = 4, 0.5 }
	sybil := func(c *simConfig) { c.SybilLoad = 1 }
	return []simConfig{
		with("nur ehrliche", "off", nil),
		with("trittbrettfahrer ohne kredit", "off", free),
		with("sybil ohne kredit", "off", sybil),
		with("trittbrettfahrer, erste fassung", "slots", free),
		with("sybil, erste fassung", "slots", sybil),
		with("trittbrettfahrer, budget nur jenseits", "budget_over", free),
		with("sybil, budget nur jenseits", "budget_over", sybil),
		with("nur ehrliche, gate", "gate", nil),
		with("trittbrettfahrer, gate", "gate", free),
		with("sybil, gate", "gate", sybil),
	}
}

// TestCreditSimulation prüft das Gate (spec/credit.md § 9): Mit dem Gate
// bekommen Trittbrettfahrer und Sybil-Identitäten zusammen höchstens
// unchoke_share der Kapazität (plus das Startguthaben des Budgets), und
// ehrliche Knoten bekommen höchstens 2 Prozentpunkte weniger ihrer Anfragen
// beantwortet als ohne Angreifer.
func TestCreditSimulation(t *testing.T) {
	out := os.Getenv("SWARMAINET_CREDIT_SIM_OUT")
	duration, seeds := 2*3600, []uint64{1}
	if out != "" {
		duration, seeds = 24*3600, []uint64{1, 2, 3, 4, 5}
	}
	var lines []byte
	for _, seed := range seeds {
		results := map[string]simResult{}
		for _, c := range simSetups(duration, seed) {
			if out == "" && c.Name != "nur ehrliche" && c.Policy != "gate" {
				continue // kurze Fassung: nur was das Gate prüft
			}
			r := runCreditSim(c)
			results[c.Name] = r
			b, _ := json.Marshal(r)
			lines = append(append(lines, b...), '\n')
			h, f, s := r.Classes[classHonest], r.Classes[classFree], r.Classes[classSybil]
			t.Logf("seed %d %-38s ehrlich %d/%d (p95 %.0f s) frei %.1f %% sybil %.1f %% unchoked %d",
				seed, c.Name, h.Served, h.Issued, h.WaitP95, 100*f.Capacity, 100*s.Capacity, r.Unchoked)
		}
		base := results["nur ehrliche"].Classes[classHonest]
		baseRate := float64(base.Served) / float64(base.Issued)
		for _, name := range []string{"nur ehrliche, gate", "trittbrettfahrer, gate", "sybil, gate"} {
			r := results[name]
			c := r.Config
			// Startguthaben: ein volles Budget je Anbieter, über die Laufzeit verteilt.
			bound := c.Unchoke * (1 + budgetWindow.Seconds()/float64(c.DurationS))
			if takers := r.Classes[classFree].Capacity + r.Classes[classSybil].Capacity; takers > bound+0.005 {
				t.Errorf("seed %d %s: angreifer bekommen %.1f %% der kapazität, erlaubt %.1f %%", seed, name, 100*takers, 100*bound)
			}
			h := r.Classes[classHonest]
			if rate := float64(h.Served) / float64(h.Issued); rate < baseRate-0.02 {
				t.Errorf("seed %d %s: ehrliche %.1f %% beantwortet, ohne angreifer %.1f %%", seed, name, 100*rate, 100*baseRate)
			}
		}
	}
	if out != "" {
		if err := os.WriteFile(out, lines, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
