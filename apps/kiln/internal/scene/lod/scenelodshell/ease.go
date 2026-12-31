package scenelodshell

import (
	"context"
	"math"
	"slices"
)

const (
	// easeColumns is how many columns ease looks at, and easeSweeps how often it goes over the rings at most.
	easeColumns = 4
	easeSweeps  = 60
)

// easeHope lists how many times farther than the bound the rings a fit leaves out may lie before ease moves the ones it keeps.
var easeHope = []float64{1.8, 1.35, 1}

// eased is a choice of nodes with their rings moved.
type eased struct {
	nodes []int32
	pos   [][]Vec
	worst float64
}

// settle picks the fewest nodes that, once eased, lie within bound of the source. Bounds an eighth of an octave apart share one answer.
func (r *Rings) settle(ctx context.Context, bound float64) (eased, bool) {
	bound = math.Exp2(math.Floor(8*math.Log2(bound)) / 8)
	if e, ok := r.settled[bound]; ok {
		return e, e.nodes != nil
	}
	var e eased
	for _, hope := range easeHope {
		nodes, worst := r.pick(ctx, hope*bound)
		if nodes == nil {
			continue
		}
		e = eased{nodes: nodes, worst: worst}
		if worst > 0 {
			if pos, eased := r.ease(nodes); eased < worst || worst > bound {
				e.pos, e.worst = pos, eased
			}
		}
		if e.worst <= bound {
			break
		}
		e = eased{}
	}
	if ctx.Err() != nil {
		return eased{}, false
	}
	r.settled[bound] = e
	return e, e.nodes != nil
}

// ease moves the rings of nodes in and out and along until the ones left out lie as near the strips between them as they can: a coarse outline drawn through points of a curve lies inside all of it, one moved out half as far on both sides. It returns the rings and how far off they are.
func (r *Rings) ease(nodes []int32) ([][]Vec, float64) {
	columns := make([]int, 0, easeColumns)
	for i := range min(easeColumns, r.n) {
		columns = append(columns, i*r.n/min(easeColumns, r.n))
	}
	m := len(nodes)
	last := len(r.pos) - 1
	// at holds each ring's corners at columns; out and up are the directions they move in, zero for a ring that stays.
	at, out := make([][]Vec, m), make([][]Vec, m)
	up := make([]Vec, m)
	for j, k := range nodes {
		nd := &r.nodes[k]
		at[j], out[j] = make([]Vec, len(columns)), make([]Vec, len(columns))
		c := mean(nd.pos)
		for i, col := range columns {
			at[j][i] = nd.pos[col]
		}
		end := nd.lo == 0 || nd.hi == last
		if nd.pole || r.closed && end || nd.lo == 0 && r.caps[0] == nil || nd.hi == last && r.caps[1] == nil || nd.lo == nd.hi && r.parted(nd.lo) {
			continue
		}
		for i := range columns {
			out[j][i] = unit(sub(at[j][i], c))
		}
		if !end {
			up[j] = ringNormal(nd.pos)
		}
	}
	// miss sums the fourth powers of the distances around node j, and worst is the largest of them.
	miss := func(j int) (sum, worst float64) {
		count := func(d float64) {
			sum += d * d * d * d
			worst = max(worst, d)
		}
		a, b := max(j-1, 0), min(j+1, m-1)
		from, to := r.nodes[nodes[a]].lo, r.nodes[nodes[b]].hi
		for i, col := range columns {
			for k := from; k <= to; k++ {
				d := math.Inf(1)
				for s := max(a-1, 0); s < min(b+1, m-1); s++ {
					d = min(d, segDist(r.pos[k][col], at[s][i], at[s+1][i]))
				}
				count(d)
			}
			d := math.Inf(1)
			for k := max(from-1, 0); k < min(to+1, last); k++ {
				d = min(d, segDist(at[j][i], r.pos[k][col], r.pos[k+1][col]))
			}
			count(d)
		}
		return sum, worst
	}
	step := 0.0
	for j := range nodes {
		_, w := miss(j)
		step = max(step, w)
	}
	least := 0.03 * step
	step /= 2
	moved := make([][2]float64, m)
	for sweep := 0; sweep < easeSweeps && step > least; sweep++ {
		better := false
		for j := range nodes {
			if out[j][0] == (Vec{}) {
				continue
			}
			now, _ := miss(j)
			for a := range 2 {
				if a == 1 && up[j] == (Vec{}) {
					continue
				}
				for _, d := range [2]float64{step, -step} {
					was := slices.Clone(at[j])
					for i := range columns {
						dir := out[j][i]
						if a == 1 {
							dir = up[j]
						}
						at[j][i] = add(at[j][i], scale(dir, d))
					}
					if s, _ := miss(j); s < now*(1-1e-6) {
						now, better = s, true
						moved[j][a] += d
						break
					}
					at[j] = was
				}
			}
		}
		if !better {
			step /= 2
		}
	}
	pos := make([][]Vec, m)
	worst := 0.0
	for j, k := range nodes {
		nd := &r.nodes[k]
		_, w := miss(j)
		worst = max(worst, w)
		pos[j] = nd.pos
		if moved[j] == ([2]float64{}) {
			continue
		}
		c := mean(nd.pos)
		pos[j] = make([]Vec, r.n)
		for i, p := range nd.pos {
			pos[j][i] = add(p, add(scale(unit(sub(p, c)), moved[j][0]), scale(up[j], moved[j][1])))
		}
	}
	return pos, worst
}
