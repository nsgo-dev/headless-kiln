package autorig

import (
	"math"
	"slices"
)

// A lobe is what stands out of the body on one side in a horizontal layer, such as an arm hanging beside the torso: its own voxels, told from the body's by the waist between the two.
type lobe struct {
	// cells are the lobe's voxels; peak is how deep the layer gets in it and valley how deep it is at the waist, in voxels, 0 where nothing joins the two.
	cells        []int
	peak, valley float64
	// blurred says the waist is no deeper than lobeBlur.
	blurred bool
}

const (
	// lobeWaist is the greatest share of the lobe's depth its waist may have: a body and an arm fused deeper than that are one shape, as they are above the armpit.
	lobeWaist = 0.7
	// lobeBlur is the same for a layer of an arm already followed from below: an arm pressed against a tunic keeps only a shallow waist there.
	lobeBlur = 0.92
	// lobeRun is the shortest run of layers, as a share of the body's height, that makes lobes an arm rather than a pouch or a fold of cloth, and lobeFused the longest run at its top that is only the armpit's own web.
	lobeRun   = 0.12
	lobeFused = 0.04
	// lobeGap is the longest stretch of layers without a clear waist an arm goes on through, as where the elbow presses into a belt or a pouch.
	lobeGap = 0.18
)

// separateArms cuts the arms that hang against the body, its skirt or its thighs loose from it in the solid, and reports the topmost layer of the arm it followed on each side, 0 for none, and whether it cut anything. Hands that hang near the hips touch what they hang beside in the voxels, and often in the mesh, so the fit took such an arm for part of the torso, or the skirt for an arm, and the hand shared the skirt's weights. In every layer, an arm beside the body is a lobe of its own with a narrower waist between the two; one followed over at least lobeRun of the height, from a hand that ends above the ground up to where it merges into the shoulder, is an arm, and the body's voxels touching it are emptied.
func (f *fitter) separateArms() (tops [2]int, cut bool) {
	g := f.g
	plane := g.planeDistance(f.body)
	h := f.j1 - f.j0 + 1
	for s := range 2 {
		var run, best []lobe
		start, bestStart := -1, -1
		miss := 0
		// thick is how deep the arm gets anywhere below.
		thick := 0.0
		clearOf := func(run []lobe) (n int) {
			for _, lb := range run {
				if lb.cells != nil && !lb.blurred {
					n++
				}
			}
			return n
		}
		flush := func() {
			if clearOf(run) > clearOf(best) {
				best, bestStart = run, start
			}
			run, miss, thick = nil, 0, 0
		}
		in := map[int]bool{}
		for j := f.j0 + f.frac(0.04); j <= f.j1; j++ {
			least := math.Max(2, 0.012*float64(h))
			lb, ok := f.lobeAt(plane, j, s, least, lobeWaist)
			if !ok && len(run) > 0 {
				lb, ok = f.lobeAt(plane, j, s, least, lobeBlur)
				ok = ok && f.over1(lb.cells, in)
				lb.blurred = true
			}
			if ok && miss > 0 && lb.peak < 0.6*thick {
				// Past the shoulder, a lock of hair or a collar over the arm is no more of it.
				lb, ok = lobe{}, false
			}
			if ok && len(run) > 0 && !f.over1(lb.cells, in) {
				flush()
			}
			if !ok || lb.blurred {
				miss++
			} else {
				miss = 0
			}
			if miss > f.frac(lobeGap) {
				flush()
				continue
			}
			if !ok {
				if len(run) > 0 {
					run = append(run, lobe{})
				}
				continue
			}
			if len(run) == 0 {
				start = j
			}
			run, thick = append(run, lb), max(thick, lb.peak)
			clear(in)
			for _, v := range lb.cells {
				in[v%(g.nx*g.nz)] = true
			}
		}
		flush()
		// Above the last layer that told the arm from the body lies the shoulder they share, which stays whole.
		for len(best) > 0 && (best[len(best)-1].cells == nil || best[len(best)-1].blurred) {
			best = best[:len(best)-1]
		}
		if float64(clearOf(best)) < lobeRun*float64(h) || bestStart <= f.j0+f.frac(0.04) {
			continue
		}
		// The fingers below the palm are too thin to start a run of their own.
		for j := bestStart - 1; j > f.j0; j-- {
			clear(in)
			for _, v := range best[0].cells {
				in[v%(g.nx*g.nz)] = true
			}
			lb, ok := f.lobeAt(plane, j, s, 1, lobeWaist)
			if !ok || !f.over1(lb.cells, in) || len(lb.cells) > 2*len(best[0].cells) {
				break
			}
			best, bestStart = append([]lobe{lb}, best...), j
		}
		// A layer without a waist is shared out as the nearest one that has it.
		var known []int
		for q, lb := range best {
			if lb.cells != nil {
				known = append(known, q)
			}
		}
		for q := range best {
			if best[q].cells != nil {
				continue
			}
			near := known[0]
			for _, k := range known {
				if max(k-q, q-k) < max(near-q, q-near) {
					near = k
				}
			}
			best[q].cells = f.lobeAs(best[near].cells, bestStart+near, bestStart+q)
		}
		arm := make([]bool, len(f.body))
		for _, lb := range best {
			for _, v := range lb.cells {
				arm[v] = true
			}
		}
		// touching lists, by layer of the run, the body's voxels against the arm's.
		touching := make([][]int, len(best))
		top := bestStart + len(best) - 1
		tops[s] = top
		for q, lb := range best {
			seen := map[int]bool{}
			for _, v := range lb.cells {
				g.neighbours26(v, func(u int, _ float64) {
					if _, j, _ := g.coords(u); j <= top && f.body[u] && !arm[u] && !seen[u] {
						seen[u] = true
						touching[q] = append(touching[q], u)
					}
				})
			}
		}
		web := 0
		for q := len(best) - 1; q >= 0 && len(touching[q]) > 0; q-- {
			web++
		}
		if float64(web) <= lobeFused*float64(h) {
			touching = touching[:len(touching)-web]
		}
		for _, t := range touching {
			for _, u := range t {
				if g.solid[u] {
					g.solid[u], cut = false, true
				}
			}
		}
	}
	return tops, cut
}

// over1 reports whether any of cells lies in a column marked in below.
func (f *fitter) over1(cells []int, below map[int]bool) bool {
	n := f.g.nx * f.g.nz
	for _, v := range cells {
		if below[v%n] {
			return true
		}
	}
	return false
}

// lobeAt returns the lobe on side s of layer j, given every voxel's distance to the outside within its layer: going in from the side, the first rise of the layer's depth of at least minPeak voxels that falls to a waist of share of it, or to nothing, and rises again before the body's middle. A leg, whose depth falls only to the gap between the legs, is none.
func (f *fitter) lobeAt(plane []float64, j, s int, minPeak, share float64) (lobe, bool) {
	g := f.g
	mid := int(math.Round(f.xb))
	step, i := 1, 0
	if s == 0 {
		step, i = -1, g.nx-1
	}
	depth := func(i int) (d float64, v int) {
		v = -1
		for k := range g.nz {
			if u := g.idx(i, j, k); f.body[u] && plane[u] > d {
				d, v = plane[u], u
			}
		}
		return d, v
	}
	peak, valley, top, at, waist := 0.0, math.Inf(1), 0.0, -1, -1
	for ; i != mid; i += step {
		d, v := depth(i)
		switch {
		case d > peak && !(peak >= minPeak && valley <= share*peak):
			// Still climbing, or a waist too shallow to be one.
			peak, at, valley, waist, top = d, v, d, -1, 0
			continue
		case d < valley:
			valley, waist, top = d, i, 0
		default:
			top = math.Max(top, d)
		}
		if peak >= minPeak && valley <= share*peak && top >= math.Max(valley+1, 0.5*peak) {
			break
		}
	}
	if i == mid || at < 0 || waist < 0 {
		return lobe{}, false
	}
	// Share the layer's voxels between the lobe and the body from the deepest down, so they part along the waist whatever its direction.
	label := map[int]int8{}
	var hp minHeap
	push := func(v int, l int8) {
		if _, ok := label[v]; !ok {
			label[v] = l
			hp.push(hitem{-plane[v], int32(v)})
		}
	}
	push(at, 1)
	for k := range g.nz {
		for q := waist; q >= 0 && q < g.nx; q += step {
			if u := g.idx(q, j, k); f.body[u] {
				push(u, 2)
			}
		}
	}
	var out lobe
	out.peak, out.valley = peak, valley
	for len(hp) > 0 {
		v := int(hp.pop().v)
		l := label[v]
		if l == 1 {
			out.cells = append(out.cells, v)
		}
		vi, _, vk := g.coords(v)
		for dk := -1; dk <= 1; dk++ {
			for di := -1; di <= 1; di++ {
				a, b := vi+di, vk+dk
				if a < 0 || b < 0 || a >= g.nx || b >= g.nz {
					continue
				}
				if u := g.idx(a, j, b); f.body[u] {
					push(u, l)
				}
			}
		}
	}
	// An arm is compact; the end of a wide fold of cloth is a sheet.
	if float64(len(out.cells)) > math.Pi*math.Pow(2.4*peak+1, 2) {
		return lobe{}, false
	}
	return out, true
}

// lobeAs returns the lobe of layer j whose arm and body stand as they do in layer from, where cells is the arm: each voxel goes with the one in its column there, and one with none there with those beside it.
func (f *fitter) lobeAs(cells []int, from, j int) []int {
	g := f.g
	arm := map[int]bool{}
	for _, v := range cells {
		arm[v] = true
	}
	label := map[int]int8{}
	var queue []int
	for k := range g.nz {
		for i := range g.nx {
			v, u := g.idx(i, j, k), g.idx(i, from, k)
			if !f.body[v] || !f.body[u] {
				continue
			}
			label[v] = 2
			if arm[u] {
				label[v] = 1
			}
			queue = append(queue, v)
		}
	}
	var out []int
	for n := 0; n < len(queue); n++ {
		v := queue[n]
		if label[v] == 1 {
			out = append(out, v)
		}
		vi, _, vk := g.coords(v)
		for dk := -1; dk <= 1; dk++ {
			for di := -1; di <= 1; di++ {
				a, b := vi+di, vk+dk
				if a < 0 || b < 0 || a >= g.nx || b >= g.nz {
					continue
				}
				if u := g.idx(a, j, b); f.body[u] && label[u] == 0 {
					label[u] = label[v]
					queue = append(queue, u)
				}
			}
		}
	}
	return out
}

// wraps returns the components of layer j that go all the way round component t: the hem of a coat or a robe hanging clear of the body inside it.
func (f *fitter) wraps(j, t int) []int {
	if t < 0 {
		return nil
	}
	in := f.comps[t]
	var out []int
	for _, c := range f.layerComps[j] {
		if o := f.comps[c]; c != t && o.minI < in.minI && o.maxI > in.maxI && o.minK < in.minK && o.maxK > in.maxK {
			out = append(out, c)
		}
	}
	return out
}

// middle is the column of the middle of the components cs of a layer.
func (f *fitter) middle(cs []int) float64 {
	var sum, n int
	for _, c := range cs {
		sum, n = sum+f.comps[c].sumI, n+f.comps[c].area
	}
	return float64(sum) / float64(n)
}

// union is the components of either list once, in ascending order.
func (f *fitter) union(l, r []int) []int {
	all := append(slices.Clone(l), r...)
	slices.Sort(all)
	return slices.Compact(all)
}

// partAgain looks above layer j, where the components l and r of two legs share one, for the first layer up to top in which what goes on from them is two legs again: a component that holds the column a of the one leg's middle below and another that holds the column b of the other's, with none between: where the arms of a robot hang beside its trunk, that is no pair of legs. They must go on apart for as long as they were joined, and for partLeast of the height: the gap over the axle of two treads is no pair of thighs. apart is that layer, or -1.
func (f *fitter) partAgain(j, top int, l, r []int, a, b float64) (apart int, left, right []int) {
	both := f.union(l, r)
	for apart = j + 1; apart <= top; apart++ {
		if both = f.overlapping(apart, apart-1, both); len(both) == 0 {
			break
		}
		left, right = nil, nil
		one := false
		for _, c := range both {
			p := &f.comps[c]
			one = one || float64(p.minI) <= (a+b)/2 && (a+b)/2 <= float64(p.maxI)
			if m := float64(p.sumI) / float64(p.area); math.Abs(m-a) < math.Abs(m-b) {
				left = append(left, c)
			} else {
				right = append(right, c)
			}
		}
		has := func(cs []int, x float64) bool {
			return slices.ContainsFunc(cs, func(c int) bool { return float64(f.comps[c].minI) <= x && x <= float64(f.comps[c].maxI) })
		}
		if !one && has(left, a) && has(right, b) && f.stayApart(apart, max(apart-j, f.frac(partLeast)), left, right) {
			return apart, left, right
		}
	}
	return -1, nil, nil
}

// stayApart reports whether what goes on up from the components l and r of layer j shares no component in the n layers from it on.
func (f *fitter) stayApart(j, n int, l, r []int) bool {
	for end := j + n - 1; j < end; j++ {
		l, r = f.overlapping(j+1, j, l), f.overlapping(j+1, j, r)
		if len(l) == 0 || len(r) == 0 || slices.ContainsFunc(l, func(c int) bool { return slices.Contains(r, c) }) {
			return false
		}
	}
	return true
}

// groove looks for the gap between two thighs that touch in layer j, whose components comps hold both, between the columns a and b of the two legs' middles below: the column where the layer is shallowest front to back, when it is at most grooveShare as deep there as the shallower thigh.
func (f *fitter) groove(j int, comps []int, a, b float64) (mid float64, ok bool) {
	g := f.g
	in := map[int32]bool{}
	for _, c := range comps {
		in[int32(c)] = true
	}
	depth := make([]int, g.nx)
	for k := range g.nz {
		for i := range g.nx {
			if v := g.idx(i, j, k); f.body[v] && in[f.lab[v]] {
				depth[i]++
			}
		}
	}
	lo, hi := int(math.Ceil(math.Min(a, b)+0.25*math.Abs(b-a))), int(math.Floor(math.Max(a, b)-0.25*math.Abs(b-a)))
	if lo > hi || lo < 0 || hi >= g.nx {
		return 0, false
	}
	// Of equally shallow columns, the middle one.
	least := depth[lo]
	for i := lo; i <= hi; i++ {
		least = min(least, depth[i])
	}
	first, last := -1, -1
	for i := lo; i <= hi; i++ {
		if depth[i] == least {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	mid = float64(first+last) / 2
	var left, right int
	for i, d := range depth {
		if float64(i) < mid {
			left = max(left, d)
		} else {
			right = max(right, d)
		}
	}
	return mid, float64(least) <= grooveShare*float64(min(left, right))
}

const (
	// grooveShare is how deep, as a share of a thigh, the body may be between two thighs that touch.
	grooveShare = 0.6
	// grooveReach is how far above where the thighs meet, as a share of the height, the crotch may lie.
	grooveReach = 0.1
	// grooveLeast is how high, as a share of the height, the thighs must meet to be thighs: under it are the wheels or feet of a body without legs.
	grooveLeast = 0.12
	// legsLeast is how high, as a share of the height, the crotch must be.
	legsLeast = 0.08
	// partLeast is the shortest stretch, as a share of the height, two legs that touch must go on apart above it to be two again.
	partLeast = 0.03
)
