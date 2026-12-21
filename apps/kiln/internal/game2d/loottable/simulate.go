package loottable

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/loot"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// MaxRolls is the most rolls -simulate takes, and z95 the normal quantile of a two-sided 95% interval.
const (
	MaxRolls = 10_000_000
	z95      = 1.959963984540054
)

// Check is one observed rate beside its expected value and the 95% interval a correct table lands in; Expected, Low, High and Inside are absent when the table's pity rules could not be solved exactly.
type Check struct {
	Observed float64  `json:"observed"`
	Expected *float64 `json:"expected,omitempty"`
	Low      *float64 `json:"low,omitempty"`
	High     *float64 `json:"high,omitempty"`
	Inside   *bool    `json:"inside,omitempty"`
}

// Report is what kiln loottable -simulate found. Picks checks each table's entries pick by pick, Items and Rarities check what one roll of Table drops, Pity checks each rule, and FirstLegendary counts rolls of Table from fresh pity counters until the rarest tier drops.
type Report struct {
	Seed           uint64          `json:"seed"`
	Rolls          int             `json:"rolls"`
	Table          string          `json:"table"`
	Picks          []PickTable     `json:"picks"`
	Items          []ItemRate      `json:"items"`
	Rarities       []RarityRate    `json:"rarities"`
	Pity           []PityRate      `json:"pity"`
	FirstLegendary *FirstLegendary `json:"firstLegendary,omitempty"`
}

// PickTable is one table rolled Rolls times as a single pick with its pity rules: each entry's share of the picks. Solved is false when its pity rules have too many states to solve.
type PickTable struct {
	Table   string      `json:"table"`
	Solved  bool        `json:"solved"`
	Entries []EntryRate `json:"entries"`
}

// EntryRate is one entry's share of its table's picks: Base is its weight's share without pity, Rate the observed share against the pity-adjusted expectation.
type EntryRate struct {
	Entry  string  `json:"entry"`
	Rarity string  `json:"rarity,omitempty"`
	Base   float64 `json:"base"`
	Rate   Check   `json:"rate"`
}

// ItemRate is one item's mean drops (loot.Drop values) and mean quantity per roll of the simulated table.
type ItemRate struct {
	Item     string `json:"item"`
	Rarity   string `json:"rarity"`
	Drops    Check  `json:"drops"`
	Quantity Check  `json:"quantity"`
}

// RarityRate is one tier's mean drops per roll of the simulated table.
type RarityRate struct {
	Rarity string `json:"rarity"`
	Color  string `json:"color"`
	Drops  Check  `json:"drops"`
}

// PityRate is one pity rule: how often it forced a pick, its share of the table's picks, and the longest run of picks it took to reach its target, the hit included.
type PityRate struct {
	Table       string `json:"table"`
	Rule        string `json:"rule"`
	Target      string `json:"target"`
	GuaranteeAt int    `json:"guaranteeAt,omitempty"`
	Triggers    int    `json:"triggers"`
	Forced      Check  `json:"forced"`
	LongestWait int    `json:"longestWait"`
}

// FirstLegendary is how many rolls of the simulated table a player with fresh pity counters makes until an item of the rarest tier drops, over Episodes players sharing the Rolls budget; Censored is true when no player got one.
type FirstLegendary struct {
	Rarity   string  `json:"rarity"`
	Episodes int     `json:"episodes"`
	Mean     float64 `json:"mean"`
	Low      float64 `json:"low"`
	High     float64 `json:"high"`
	Max      int     `json:"max"`
	Censored bool    `json:"censored,omitempty"`
}

// Simulate rolls c's tables with NSGo Game's loot.Roller on streams of random.NewStreams(seed): every table with weighted entries rolls * once as a single pick, then table rolls times whole, then fresh players roll table until the rarest tier drops. Observed rates outside their 95% interval are loottable-rate-outside warnings, and a hard pity rule that waits longer than guaranteeAt is a loottable-pity-limit error.
func Simulate(c *Compiled, table string, rolls int, seed uint64, file string, data []byte) (*Report, []diag.Diagnostic, error) {
	lib, err := loot.New(c.Doc)
	if err != nil {
		return nil, nil, err
	}
	if !lib.Has(table) {
		return nil, nil, fmt.Errorf("%w %q", loot.ErrUnknownTable, table)
	}
	x := newExpectation(c.Doc)
	streams := random.NewStreams(seed)
	rep := &Report{Seed: seed, Rolls: rolls, Table: table, Picks: []PickTable{}, Items: []ItemRate{}, Rarities: []RarityRate{}, Pity: []PityRate{}}
	var ds []diag.Diagnostic
	outside := func(field, what string, ch Check) {
		if ch.Inside == nil || *ch.Inside {
			return
		}
		d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLoottableRateOutside, Stage: diag.StageInspect, File: file, Field: field,
			Message: fmt.Sprintf("%s: observed %s, expected %s, outside the 95%% interval [%s, %s] over %d rolls", what, trimFloat(ch.Observed), trimFloat(*ch.Expected), trimFloat(*ch.Low), trimFloat(*ch.High), rolls),
			Fix:     "rerun with another -seed or more -simulate rolls: about one check in twenty lands outside by chance, while a miss that persists means a weight conversion or a pity rule does not do what the table says"}
		d.Locate(data)
		ds = append(ds, d)
	}

	for ti := range c.Doc.Tables {
		t := &c.Doc.Tables[ti]
		if len(t.Entries) == 0 {
			continue
		}
		pt, pity, pds, err := simulatePicks(t, x.rates[ti], x.forced[ti], x.solved[ti], c, streams.Stream("picks:"+t.Name), rolls, ti, file, data)
		if err != nil {
			return nil, nil, err
		}
		for ei, e := range pt.Entries {
			outside(loaderr.Path("tables", ti, "entries", ei), fmt.Sprintf("table %q entry %s, share of picks", t.Name, e.Entry), e.Rate)
		}
		for _, p := range pity {
			outside(loaderr.Path("tables", ti, "pity"), fmt.Sprintf("table %q pity %s, share of picks forced", t.Name, p.Rule), p.Forced)
		}
		ds = append(ds, pds...)
		rep.Picks = append(rep.Picks, pt)
		rep.Pity = append(rep.Pity, pity...)
	}

	rolled, err := simulateRolls(c, lib, x, table, streams.Stream("rolls"), rolls)
	if err != nil {
		return nil, nil, err
	}
	rep.Items, rep.Rarities = rolled.items, rolled.rarities
	field := loaderr.Path("tables", x.byName[table])
	for _, it := range rep.Items {
		outside(field, fmt.Sprintf("table %q item %s, drops per roll", table, it.Item), it.Drops)
		outside(field, fmt.Sprintf("table %q item %s, quantity per roll", table, it.Item), it.Quantity)
	}
	top := c.Tiers[len(c.Tiers)-1].Name
	for _, it := range rep.Items {
		if it.Rarity == top {
			rep.FirstLegendary, err = firstOf(c, lib, table, top, streams.Stream("first:"+top), rolls)
			if err != nil {
				return nil, nil, err
			}
			break
		}
	}
	diag.Sort(ds)
	return rep, ds, nil
}

// check returns the observed rate beside expected with the interval expected ± z95·sd/√n, sd being the per-sample standard deviation, when expected is known.
func check(observed float64, expected *float64, sd float64, n int) Check {
	ch := Check{Observed: round10(observed)}
	if expected == nil {
		return ch
	}
	e := round10(*expected)
	half := z95 * sd / math.Sqrt(float64(n))
	lo, hi := round10(e-half), round10(e+half)
	if lo < 0 {
		lo = 0
	}
	// A deterministic rate has no spread; floating-point noise in the mean must not put it outside.
	tol := 1e-9 * max(1, math.Abs(e))
	in := ch.Observed >= lo-tol && ch.Observed <= hi+tol
	ch.Expected, ch.Low, ch.High, ch.Inside = &e, &lo, &hi, &in
	return ch
}

// proportion checks a share of n picks against expected, a probability, with the binomial standard deviation.
func proportion(hits, n int, expected *float64) Check {
	if expected == nil {
		return check(float64(hits)/float64(n), nil, 0, n)
	}
	p := *expected
	return check(float64(hits)/float64(n), expected, math.Sqrt(max(0, p*(1-p))), n)
}

// simulatePicks rolls a probe document holding only t, with one roll per pick, every entry turned into a marker item #<index> of count 1 and the pity rules pointed at the markers, so each roll's single drop, or none, says which entry the Roller picked. Before each roll the rules' miss counters say whether a hard rule forces the pick: the first whose guaranteeAt is reached, as loot.Roller decides. loot.Roller does not report its picks (nsgo-game#4254).
func simulatePicks(t *loot.Table, rates, forced []float64, solved bool, c *Compiled, stream *random.Stream, rolls, ti int, file string, data []byte) (PickTable, []PityRate, []diag.Diagnostic, error) {
	probe := loot.Table{Name: t.Name}
	marker := func(i int) string { return fmt.Sprintf("#%d", i) }
	targetOf := func(p loot.Pity) int {
		for i, e := range t.Entries {
			if (p.Item != "" && e.Item == p.Item) || (p.Table != "" && e.Table == p.Table) {
				return i
			}
		}
		return -1
	}
	for i, e := range t.Entries {
		probe.Entries = append(probe.Entries, loot.Entry{Item: marker(i), Weight: e.Weight})
	}
	targets := make([]int, len(t.Pity))
	for ri, p := range t.Pity {
		targets[ri] = targetOf(p)
		probe.Pity = append(probe.Pity, loot.Pity{Name: p.Name, Item: marker(targets[ri]), GuaranteeAt: p.GuaranteeAt, SoftFrom: p.SoftFrom, SoftStep: p.SoftStep})
	}
	lib, err := loot.New(&loot.Document{Version: loot.CurrentVersion, Tables: []loot.Table{probe}})
	if err != nil {
		return PickTable{}, nil, nil, fmt.Errorf("loottable: probe of table %q: %w", t.Name, err)
	}
	roller := loot.NewRoller(lib, stream)
	hits := make([]int, len(t.Entries))
	triggers := make([]int, len(t.Pity))
	longest := make([]int, len(t.Pity))
	misses := make([]int, len(t.Pity))
	index := map[string]int{}
	for i := range t.Entries {
		index[marker(i)] = i
	}
	var drops []loot.Drop
	for range rolls {
		force := -1
		for ri, p := range t.Pity {
			misses[ri], _ = roller.Misses(t.Name, p.Name)
			if force < 0 && p.GuaranteeAt > 0 && misses[ri]+1 >= p.GuaranteeAt {
				force = ri
			}
		}
		drops, _ = roller.AppendRoll(drops[:0], t.Name)
		if len(drops) != 1 {
			return PickTable{}, nil, nil, fmt.Errorf("loottable: probe of table %q dropped %d markers on one pick", t.Name, len(drops))
		}
		picked := index[drops[0].Item]
		hits[picked]++
		if force >= 0 {
			triggers[force]++
		}
		for ri := range t.Pity {
			if picked == targets[ri] {
				longest[ri] = max(longest[ri], misses[ri]+1)
			}
		}
	}

	pt := PickTable{Table: t.Name, Solved: solved, Entries: []EntryRate{}}
	var total float64
	for _, e := range t.Entries {
		total += e.Weight
	}
	for i, e := range t.Entries {
		var exp *float64
		if solved {
			exp = &rates[i]
		}
		er := EntryRate{Entry: entryLabel(e.Item, e.Table), Base: round10(e.Weight / total), Rate: proportion(hits[i], rolls, exp)}
		if e.Item != "" {
			er.Rarity = c.Rarity[e.Item]
		}
		pt.Entries = append(pt.Entries, er)
	}
	var pity []PityRate
	for ri, p := range t.Pity {
		var exp *float64
		if solved {
			exp = &forced[ri]
		}
		target := &t.Entries[targets[ri]]
		pity = append(pity, PityRate{Table: t.Name, Rule: p.Name, Target: entryLabel(target.Item, target.Table), GuaranteeAt: p.GuaranteeAt, Triggers: triggers[ri], Forced: proportion(triggers[ri], rolls, exp), LongestWait: longest[ri]})
	}
	return pt, pity, pityLimits(t, pity, ti, file, data), nil
}

// pityLimits reports each hard rule of t, table ti of the file, whose target took more picks than guaranteeAt allows. Rules forcing the same pick delay all but the first, by at most one pick per other hard rule.
func pityLimits(t *loot.Table, pity []PityRate, ti int, file string, data []byte) []diag.Diagnostic {
	hard := 0
	for _, p := range t.Pity {
		if p.GuaranteeAt > 0 {
			hard++
		}
	}
	var ds []diag.Diagnostic
	for ri, p := range pity {
		if limit := p.GuaranteeAt + hard - 1; p.GuaranteeAt > 0 && p.LongestWait > limit {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeLoottablePityLimit, Stage: diag.StageInspect, File: file, Field: loaderr.Path("tables", ti, "pity", ri), Object: p.Rule,
				Message: fmt.Sprintf("table %q pity %s: its target took %d picks to drop, past guaranteeAt %d", t.Name, p.Rule, p.LongestWait, p.GuaranteeAt),
				Fix:     "give each hard pity rule of the table its own target, or report the Roller's behaviour to NSGo Game"}
			d.Locate(data)
			ds = append(ds, d)
		}
	}
	return ds
}

type rolledRates struct {
	items    []ItemRate
	rarities []RarityRate
}

// simulateRolls rolls table rolls times whole and averages each item's drops and quantity per roll, and each tier's drops.
func simulateRolls(c *Compiled, lib *loot.Library, x *expectation, table string, stream *random.Stream, rolls int) (rolledRates, error) {
	exp := x.tableTally(x.byName[table])
	// The items the table can drop, in document order of first mention.
	var names []string
	seen := map[string]int{}
	var collect func(ti int)
	visited := map[int]bool{}
	collect = func(ti int) {
		if visited[ti] {
			return
		}
		visited[ti] = true
		t := &c.Doc.Tables[ti]
		for _, list := range [][]loot.Entry{t.Guaranteed, t.Entries} {
			for _, e := range list {
				switch {
				case e.Item != "":
					if _, ok := seen[e.Item]; !ok {
						seen[e.Item] = len(names)
						names = append(names, e.Item)
					}
				case e.Table != "":
					collect(x.byName[e.Table])
				}
			}
		}
	}
	collect(x.byName[table])
	tierIndex := map[string]int{}
	for i, r := range c.Tiers {
		tierIndex[r.Name] = i
	}

	n := len(names)
	sumD, sumD2, sumQ, sumQ2 := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	sumR, sumR2 := make([]float64, len(c.Tiers)), make([]float64, len(c.Tiers))
	d, q, r := make([]float64, n), make([]float64, n), make([]float64, len(c.Tiers))
	roller := loot.NewRoller(lib, stream)
	var drops []loot.Drop
	var err error
	for range rolls {
		clear(d)
		clear(q)
		clear(r)
		if drops, err = roller.AppendRoll(drops[:0], table); err != nil {
			return rolledRates{}, err
		}
		for _, dr := range drops {
			i := seen[dr.Item]
			d[i]++
			q[i] += float64(dr.Count)
			r[tierIndex[c.Rarity[dr.Item]]]++
		}
		for i := range n {
			sumD[i] += d[i]
			sumD2[i] += d[i] * d[i]
			sumQ[i] += q[i]
			sumQ2[i] += q[i] * q[i]
		}
		for i := range r {
			sumR[i] += r[i]
			sumR2[i] += r[i] * r[i]
		}
	}
	mean := func(s float64) float64 { return s / float64(rolls) }
	sd := func(s, s2 float64) float64 {
		m := s / float64(rolls)
		return math.Sqrt(max(0, s2/float64(rolls)-m*m))
	}
	var out rolledRates
	expRarity := make([]float64, len(c.Tiers))
	for i, name := range names {
		it := ItemRate{Item: name, Rarity: c.Rarity[name]}
		var ed, eq *float64
		if exp != nil {
			vd, vq := exp.drops[name], exp.qty[name]
			ed, eq = &vd, &vq
			expRarity[tierIndex[it.Rarity]] += vd
		}
		it.Drops = check(mean(sumD[i]), ed, sd(sumD[i], sumD2[i]), rolls)
		it.Quantity = check(mean(sumQ[i]), eq, sd(sumQ[i], sumQ2[i]), rolls)
		out.items = append(out.items, it)
	}
	present := map[string]bool{}
	for _, name := range names {
		present[c.Rarity[name]] = true
	}
	for i, tier := range c.Tiers {
		if !present[tier.Name] {
			continue
		}
		var e *float64
		if exp != nil {
			e = &expRarity[i]
		}
		out.rarities = append(out.rarities, RarityRate{Rarity: tier.Name, Color: tier.Color, Drops: check(mean(sumR[i]), e, sd(sumR[i], sumR2[i]), rolls)})
	}
	return out, nil
}

// firstOf rolls table for one player after another, each from zero pity counters, until an item of tier drops, while the players' rolls stay within budget; the last player is dropped when the budget runs out first, unless no player finished.
func firstOf(c *Compiled, lib *loot.Library, table, tier string, stream *random.Stream, budget int) (*FirstLegendary, error) {
	out := &FirstLegendary{Rarity: tier}
	var sum, sum2 float64
	used := 0
	var drops []loot.Drop
	var err error
	roller := loot.NewRoller(lib, stream)
	for used < budget {
		roller.ResetPity()
		k, hit := 0, false
		for !hit && used < budget {
			if drops, err = roller.AppendRoll(drops[:0], table); err != nil {
				return nil, err
			}
			used++
			k++
			for _, d := range drops {
				if c.Rarity[d.Item] == tier {
					hit = true
					break
				}
			}
		}
		if !hit {
			if out.Episodes == 0 {
				out.Censored, out.Max, out.Mean, out.Low, out.High = true, k, float64(k), float64(k), float64(k)
			}
			break
		}
		out.Episodes++
		sum += float64(k)
		sum2 += float64(k) * float64(k)
		out.Max = max(out.Max, k)
	}
	if out.Episodes > 0 {
		n := float64(out.Episodes)
		m := sum / n
		half := z95 * math.Sqrt(max(0, sum2/n-m*m)) / math.Sqrt(n)
		out.Mean, out.Low, out.High = round10(m), round10(max(1, m-half)), round10(m+half)
	}
	return out, nil
}
