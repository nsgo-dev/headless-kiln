package loottable

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/loot"
)

// Bounds of the exact pity solution: a table whose pity counters span more states, or need more work to settle, gets no expected rates.
const (
	maxPityStates     = 1 << 17
	maxPityTransition = 1 << 21
	maxPityWork       = 1 << 28
	softSurvival      = 1e-15
	settleTolerance   = 1e-14
)

// pickRates returns the long-run chance of each of t's entries on one pick under its pity rules, and the long-run share of picks each rule forces. Without pity they are the weights' shares. With pity they are the stationary distribution of the Markov chain whose state is the rules' miss counters, stepped exactly as loot.Roller picks: the first rule whose guaranteeAt is reached forces its target, otherwise every soft rule from its softFrom on adds its ramp to its target's weight, and each rule's counter resets when its target is picked and counts up otherwise. A soft rule without guaranteeAt has its counter capped where the chance of a longer run without its target drops below 1e-15. ok is false when the state space is too large to solve.
func pickRates(t *loot.Table) (rates, forced []float64, ok bool) {
	n := len(t.Entries)
	base := make([]float64, n)
	var total float64
	for i, e := range t.Entries {
		base[i] = e.Weight
		total += e.Weight
	}
	forced = make([]float64, len(t.Pity))
	if n == 0 {
		return nil, forced, true
	}
	if len(t.Pity) == 0 {
		rates = make([]float64, n)
		for i, w := range base {
			rates[i] = w / total
		}
		return rates, forced, true
	}
	if len(t.Pity) == 1 {
		return singlePity(t, base, total)
	}

	type rule struct {
		target, guaranteeAt, softFrom, cap int
		softStep                           float64
	}
	rules := make([]rule, len(t.Pity))
	states := 1
	for ri, p := range t.Pity {
		r := rule{target: -1, guaranteeAt: p.GuaranteeAt, softFrom: p.SoftFrom, softStep: p.SoftStep}
		for i, e := range t.Entries {
			if (p.Item != "" && e.Item == p.Item) || (p.Table != "" && e.Table == p.Table) {
				r.target = i
			}
		}
		if r.target < 0 {
			return nil, nil, false
		}
		if r.guaranteeAt > 0 {
			// Another rule forcing the same pick delays this one by a pick, so its counter can pass guaranteeAt-1 by one per other rule.
			r.cap = r.guaranteeAt - 1 + len(t.Pity) - 1
		} else {
			survival := 1.0
			for k := 1; ; k++ {
				ramp := float64(k-r.softFrom+1) * r.softStep
				if k < r.softFrom {
					ramp = 0
				}
				survival *= 1 - (base[r.target]+ramp)/(total+ramp)
				if survival < softSurvival {
					r.cap = k
					break
				}
				if k >= maxPityStates {
					return nil, nil, false
				}
			}
		}
		if states > maxPityStates/(r.cap+1) {
			return nil, nil, false
		}
		states *= r.cap + 1
		rules[ri] = r
	}
	if states*n > maxPityTransition {
		return nil, nil, false
	}

	// Each state's counters in mixed radix, the first rule's counter the lowest digit.
	counters := func(s int, out []int) {
		for ri := range rules {
			out[ri] = s % (rules[ri].cap + 1)
			s /= rules[ri].cap + 1
		}
	}
	index := func(cs []int) int {
		s, mul := 0, 1
		for ri := range rules {
			s += cs[ri] * mul
			mul *= rules[ri].cap + 1
		}
		return s
	}
	// next[s*n+j] is the state after picking entry j in state s; prob[s*n+j] is the chance of that pick; force[s] is the rule that forces the pick in s, or -1.
	next := make([]int32, states*n)
	prob := make([]float64, states*n)
	force := make([]int16, states)
	cs := make([]int, len(rules))
	ns := make([]int, len(rules))
	ws := make([]float64, n)
	for s := range states {
		counters(s, cs)
		force[s] = -1
		for ri, r := range rules {
			if r.guaranteeAt > 0 && cs[ri]+1 >= r.guaranteeAt {
				force[s] = int16(ri)
				break
			}
		}
		if f := force[s]; f >= 0 {
			prob[s*n+rules[f].target] = 1
		} else {
			copy(ws, base)
			for ri, r := range rules {
				if r.softFrom > 0 && cs[ri]+1 >= r.softFrom {
					ws[r.target] += float64(cs[ri]+1-r.softFrom+1) * r.softStep
				}
			}
			var sum float64
			for _, w := range ws {
				sum += w
			}
			for j, w := range ws {
				prob[s*n+j] = w / sum
			}
		}
		for j := range n {
			for ri, r := range rules {
				switch {
				case j == r.target:
					ns[ri] = 0
				case cs[ri] < r.cap:
					ns[ri] = cs[ri] + 1
				default:
					ns[ri] = cs[ri]
				}
			}
			next[s*n+j] = int32(index(ns))
		}
	}

	// Iterate the lazy chain, which has the same stationary distribution and is aperiodic, from the zero counters a new Roller starts with until it settles.
	pi := make([]float64, states)
	nx := make([]float64, states)
	pi[0] = 1
	settled := false
	for work := 0; work < maxPityWork; work += states * n {
		for s := range nx {
			nx[s] = pi[s] / 2
		}
		for s, p := range pi {
			if p == 0 {
				continue
			}
			for j := range n {
				if q := prob[s*n+j]; q > 0 {
					nx[next[s*n+j]] += p * q / 2
				}
			}
		}
		var diff float64
		for s := range pi {
			diff += math.Abs(nx[s] - pi[s])
		}
		pi, nx = nx, pi
		if diff < settleTolerance {
			settled = true
			break
		}
	}
	if !settled {
		return nil, nil, false
	}
	rates = make([]float64, n)
	for s, p := range pi {
		for j := range n {
			rates[j] += p * prob[s*n+j]
		}
		if f := force[s]; f >= 0 {
			forced[f] += p
		}
	}
	return rates, forced, true
}

// singlePity solves a table with one pity rule as a renewal process: with S(k) the chance that k picks in a row miss the target, the mean run up to and including a hit is the sum of S(k) from k = 0, the target's rate is its inverse, the forced share is S(guaranteeAt-1) over the same mean, and the other entries share the remaining picks in their weights' ratios, since a pick that misses the target picks among them by weight however much the ramp has grown.
func singlePity(t *loot.Table, base []float64, total float64) (rates, forced []float64, ok bool) {
	p := t.Pity[0]
	target := -1
	for i, e := range t.Entries {
		if (p.Item != "" && e.Item == p.Item) || (p.Table != "" && e.Table == p.Table) {
			target = i
		}
	}
	if target < 0 {
		return nil, nil, false
	}
	var mean, forcedRuns float64
	survival := 1.0
	for k := 1; ; k++ {
		mean += survival
		if p.GuaranteeAt > 0 && k >= p.GuaranteeAt {
			forcedRuns = survival
			break
		}
		ramp := 0.0
		if p.SoftFrom > 0 && k >= p.SoftFrom {
			ramp = float64(k-p.SoftFrom+1) * p.SoftStep
		}
		survival *= 1 - (base[target]+ramp)/(total+ramp)
		if survival < softSurvival*1e-2 {
			break
		}
		if k >= maxPityWork>>4 {
			return nil, nil, false
		}
	}
	rates = make([]float64, len(base))
	rates[target] = 1 / mean
	if rest := total - base[target]; rest > 0 {
		for i, w := range base {
			if i != target {
				rates[i] = (1 - rates[target]) * w / rest
			}
		}
	}
	return rates, []float64{forcedRuns / mean}, true
}

// tally is what one roll of a table drops on average: per item, how many drops (loot.Drop values) and what total quantity.
type tally struct {
	drops, qty map[string]float64
}

// rangeMean is the mean of a loot.Range, nil meaning exactly one, and rangeNonZero the chance a draw from it is above zero.
func rangeMean(r *loot.Range) float64 {
	if r == nil {
		return 1
	}
	return float64(r.Min+r.Max) / 2
}

func rangeNonZero(r *loot.Range) float64 {
	if r == nil || r.Min > 0 {
		return 1
	}
	return float64(r.Max) / float64(r.Max-r.Min+1)
}

// expectation computes each table's tally from its entries' long-run pick rates: a weighted pick adds its rate times the table's mean rolls, a guaranteed entry adds one, an item entry adds its mean count to the quantity and its chance of a non-zero count to the drops, and a table entry adds its mean count times that table's tally. Tables are acyclic, as loot.Validate requires. solved is false for a table whose pick rates, or a nested table's, could not be solved.
type expectation struct {
	doc    *loot.Document
	byName map[string]int
	rates  [][]float64
	forced [][]float64
	solved []bool
	memo   map[int]*tally
}

func newExpectation(doc *loot.Document) *expectation {
	x := &expectation{doc: doc, byName: map[string]int{}, rates: make([][]float64, len(doc.Tables)), forced: make([][]float64, len(doc.Tables)), solved: make([]bool, len(doc.Tables)), memo: map[int]*tally{}}
	for i := range doc.Tables {
		x.byName[doc.Tables[i].Name] = i
		x.rates[i], x.forced[i], x.solved[i] = pickRates(&doc.Tables[i])
	}
	return x
}

// tableTally returns the tally of one roll of table ti, nil when it is not solved.
func (x *expectation) tableTally(ti int) *tally {
	if t, ok := x.memo[ti]; ok {
		return t
	}
	t := &x.doc.Tables[ti]
	out := &tally{drops: map[string]float64{}, qty: map[string]float64{}}
	ok := x.solved[ti]
	addEntry := func(e *loot.Entry, k float64) {
		switch {
		case e.Item != "":
			out.drops[e.Item] += k * rangeNonZero(e.Count)
			out.qty[e.Item] += k * rangeMean(e.Count)
		case e.Table != "":
			sub := x.tableTally(x.byName[e.Table])
			if sub == nil {
				ok = false
				return
			}
			m := k * rangeMean(e.Count)
			for item, v := range sub.drops {
				out.drops[item] += m * v
			}
			for item, v := range sub.qty {
				out.qty[item] += m * v
			}
		}
	}
	for i := range t.Guaranteed {
		addEntry(&t.Guaranteed[i], 1)
	}
	if ok {
		rolls := rangeMean(t.Rolls)
		for i := range t.Entries {
			addEntry(&t.Entries[i], rolls*x.rates[ti][i])
		}
	}
	if !ok {
		out = nil
	}
	x.memo[ti] = out
	return out
}
