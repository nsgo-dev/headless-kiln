package autorig

import (
	"math"
	"slices"
)

// crossReach is how far along the surface, as a share of the mesh's height, a limb's bones reach into another limb across the place the two grow together, such as the crotch; from there to twice as far their share fades away.
const crossReach = 0.05

// limbOf gives each bone the limb it belongs to, numbered from 1 in bone order by the bone the limb hangs from, 0 for the bones of the body between them, collar bones, shoulder blades and those of the face among them.
func limbOf(bones []Bone) ([]int, int) {
	out := make([]int, len(bones))
	n := 0
	for b, bn := range bones {
		if !LimbBone(bn.Name) {
			continue
		}
		if bn.Parent >= 0 && out[bn.Parent] > 0 {
			out[b] = out[bn.Parent]
			continue
		}
		n++
		out[b] = n
	}
	return out, n
}

// limbShares is each limb's share of every welded vertex.
func limbShares(pm *pieceMesh, limb []int, limbs int, infl []Influence) [][]float32 {
	out := make([][]float32, limbs+1)
	for l := range out {
		out[l] = make([]float32, len(pm.pos))
	}
	at := make([]float32, limbs+1)
	for v, in := range infl {
		clear(at)
		for k := range 4 {
			at[limb[in.Joints[k]]] += in.Weights[k]
		}
		w := pm.weld[v]
		for l, x := range at {
			out[l][w] = max(out[l][w], x)
		}
	}
	return out
}

// neighbours is the welded surface's edge graph.
func (pm *pieceMesh) neighbours() [][]int32 {
	adj := make([][]int32, len(pm.pos))
	for i := range pm.pieces {
		for _, t := range pm.pieces[i].tris {
			for e := range 3 {
				a, b := t[e], t[(e+1)%3]
				if a != b {
					adj[a] = append(adj[a], b)
					adj[b] = append(adj[b], a)
				}
			}
		}
	}
	return adj
}

// strays marks the welded vertices of patches a limb holds in the middle of another limb, such as the sole of the right foot following the left one: a patch of the vertices a limb holds at least half of is astray when a larger patch of another limb surrounds most of it and the limb holds a larger patch elsewhere.
func strays(adj [][]int32, shares [][]float32) []bool {
	n := len(adj)
	owner := make([]int, n)
	for l := 1; l < len(shares); l++ {
		for w, x := range shares[l] {
			if x >= 0.5 && (owner[w] == 0 || x > shares[owner[w]][w]) {
				owner[w] = l
			}
		}
	}
	patch := make([]int, n)
	var members [][]int32
	largest := make([]int, len(shares))
	for w := range n {
		if owner[w] == 0 || patch[w] > 0 {
			continue
		}
		id := len(members) + 1
		patch[w] = id
		list := []int32{int32(w)}
		for i := 0; i < len(list); i++ {
			for _, b := range adj[list[i]] {
				if patch[b] == 0 && owner[b] == owner[w] {
					patch[b] = id
					list = append(list, b)
				}
			}
		}
		members = append(members, list)
		largest[owner[w]] = max(largest[owner[w]], len(list))
	}
	var out []bool
	border := map[int]int{}
	for _, list := range members {
		if len(list) == largest[owner[list[0]]] {
			continue
		}
		clear(border)
		edges := 0
		for _, w := range list {
			for _, b := range adj[w] {
				if owner[b] != owner[w] {
					border[patch[b]]++
					edges++
				}
			}
		}
		for p, k := range border {
			if p > 0 && 2*k > edges && len(members[p-1]) > len(list) {
				if out == nil {
					out = make([]bool, n)
				}
				for _, w := range list {
					out[w] = true
				}
			}
		}
	}
	return out
}

// crossing returns, for each limb and welded vertex, how much of the limb's share of the vertex may stay: 1 on the limb itself and near where another limb grows out of it, falling to 0 on a limb that only lies close to it. The distance runs along the surface to the nearest vertex the limb's bones hold at least half of, strays aside, so a gap between two thighs, however thin, parts them. Only a limb closer through the air than along the surface counts as one that lies close: the front of a skirt, which both thighs carry, keeps its blend however wide it is. A piece the limb leads no vertex of, such as a strap round the other thigh, follows the body it lies on (see lying). A limb that shares no vertex with another has none.
func crossing(pm *pieceMesh, adj [][]int32, height float64, shares [][]float32, stray []bool) [][]float64 {
	nw := len(pm.pos)
	limbs := len(shares) - 1
	reach := crossReach * height
	out := make([][]float64, limbs+1)
	for l := 1; l <= limbs; l++ {
		meets := false
		for w, x := range shares[l] {
			for o := 1; x > 0 && !meets && o <= limbs; o++ {
				meets = o != l && shares[o][w] > 0
			}
		}
		if !meets {
			continue
		}
		dist := make([]float64, nw)
		var h minHeap
		for w := range dist {
			dist[w] = math.Inf(1)
			if shares[l][w] >= 0.5 && (stray == nil || !stray[w]) {
				dist[w] = 0
				h.push(hitem{0, int32(w)})
			}
		}
		for len(h) > 0 {
			it := h.pop()
			if it.d > dist[it.v] || it.d > 2*reach {
				continue
			}
			for _, b := range adj[it.v] {
				step := length(sub(pm.pos[it.v], pm.pos[b]))
				if it.d == 0 {
					// A neighbour of the limb is next to it however long a low mesh's edges are.
					step = math.Min(step, reach)
				}
				if d := it.d + step; d < dist[b] {
					dist[b] = d
					h.push(hitem{d, b})
				}
			}
		}
		// near holds the limb's vertices by cell, thinned out to one per small cell, which is close enough to tell how far off through the air the limb lies.
		at := func(p [3]float64, cell float64) [3]int {
			return [3]int{int(math.Floor(p[0] / cell)), int(math.Floor(p[1] / cell)), int(math.Floor(p[2] / cell))}
		}
		near := map[[3]int][][3]float64{}
		seen := map[[3]int]bool{}
		for w, d := range dist {
			if k := at(pm.pos[w], reach/16); d == 0 && !seen[k] {
				seen[k] = true
				c := at(pm.pos[w], reach/2)
				near[c] = append(near[c], pm.pos[w])
			}
		}
		keep := make([]float64, nw)
		for w, d := range dist {
			keep[w] = 1 - smoothstep(reach, 2*reach, d)
			if keep[w] == 1 || shares[l][w] == 0 {
				continue
			}
			air := math.Inf(1)
			c := at(pm.pos[w], reach/2)
			for x := c[0] - 3; x <= c[0]+3; x++ {
				for y := c[1] - 3; y <= c[1]+3; y++ {
					for z := c[2] - 3; z <= c[2]+3; z++ {
						for _, q := range near[[3]int{x, y, z}] {
							air = math.Min(air, length(sub(q, pm.pos[w])))
						}
					}
				}
			}
			keep[w] = math.Max(keep[w], smoothstep(0.9*reach, 1.3*reach, air))
		}
		pm.lying(keep, dist, shares[l], reach)
		out[l] = keep
	}
	return out
}

// lying gives the pieces a limb leads no vertex of, which no way along the surface reaches from it, what keep has for the body they lie on, so a strap round one thigh bends with the skin under it: at the nearest vertex within reach that is on a piece the limb leads part of and that the limb does not lead. dist is the way from the limb to each welded vertex along the surface and share the limb's share of it. A shoe beside the other foot, with no such body near, keeps what it has.
func (pm *pieceMesh) lying(keep, dist []float64, share []float32, reach float64) {
	cell := func(p [3]float64, size float64) [3]int {
		return [3]int{int(math.Floor(p[0] / size)), int(math.Floor(p[1] / size)), int(math.Floor(p[2] / size))}
	}
	led := func(p *Piece) bool {
		return slices.ContainsFunc(p.verts, func(w int32) bool { return dist[w] == 0 })
	}
	// body holds the vertices to follow by cell, thinned out to one per small cell, over which keep hardly changes.
	body := map[[3]int][]int32{}
	seen := map[[3]int]bool{}
	var loose []int32
	for i := range pm.pieces {
		p := &pm.pieces[i]
		if !led(p) {
			for _, w := range p.verts {
				if share[w] > 0 && math.IsInf(dist[w], 1) {
					loose = append(loose, w)
				}
			}
			continue
		}
		for _, w := range p.verts {
			if k := cell(pm.pos[w], reach/16); share[w] < 0.5 && !seen[k] {
				seen[k] = true
				c := cell(pm.pos[w], reach/2)
				body[c] = append(body[c], w)
			}
		}
	}
	if len(body) == 0 {
		return
	}
	for _, v := range loose {
		best, bd := int32(-1), reach
		c := cell(pm.pos[v], reach/2)
		for x := c[0] - 2; x <= c[0]+2; x++ {
			for y := c[1] - 2; y <= c[1]+2; y++ {
				for z := c[2] - 2; z <= c[2]+2; z++ {
					for _, w := range body[[3]int{x, y, z}] {
						if d := length(sub(pm.pos[w], pm.pos[v])); d < bd {
							best, bd = w, d
						}
					}
				}
			}
		}
		if best >= 0 {
			keep[v] = keep[best]
		}
	}
}

// partLimbs takes away the share a limb's bones hold of another limb that only lies close to it, such as the inside of the other thigh, and gives it to the vertex's other bones; a patch a limb holds in the middle of another takes the weights round its rim. Where two limbs grow together, as at the crotch, the blend stays (see crossing). fixed, unless nil, marks vertices to leave alone. It returns how many vertices changed.
func partLimbs(pm *pieceMesh, height float64, bones []Bone, infl []Influence, fixed func(v int) bool) int {
	limb, limbs := limbOf(bones)
	if limbs < 2 {
		return 0
	}
	adj := pm.neighbours()
	shares := limbShares(pm, limb, limbs, infl)
	stray := strays(adj, shares)
	keep := crossing(pm, adj, height, shares, stray)
	changed := 0
	for v, in := range infl {
		own, share := mainLimb(limb, in)
		if share < 0.5 || stray != nil && stray[pm.weld[v]] || fixed != nil && fixed(v) {
			// The body or a skirt over both thighs, not a limb.
			continue
		}
		cut := false
		w := weights{}
		for k := range 4 {
			x := float64(in.Weights[k])
			if x == 0 {
				continue
			}
			if l := limb[in.Joints[k]]; l > 0 && l != own && keep[l] != nil {
				if f := keep[l][pm.weld[v]]; f < 1 {
					x, cut = x*f, true
				}
			}
			w[in.Joints[k]] += x
		}
		if cut {
			infl[v] = w.influence()
			changed++
		}
	}
	if stray == nil {
		return changed
	}
	// Every stray vertex takes the weights of the nearest vertex along the surface that is not one.
	from := make([]int32, len(pm.pos))
	of := make([]int32, len(pm.pos))
	for w := range from {
		from[w], of[w] = -1, -1
	}
	for v := len(infl) - 1; v >= 0; v-- {
		of[pm.weld[v]] = int32(v)
	}
	dist := make([]float64, len(pm.pos))
	var h minHeap
	for w := range dist {
		dist[w] = math.Inf(1)
		if !stray[w] && of[w] >= 0 {
			for _, b := range adj[w] {
				if stray[b] {
					dist[w], from[w] = 0, of[w]
					h.push(hitem{0, int32(w)})
					break
				}
			}
		}
	}
	for len(h) > 0 {
		it := h.pop()
		if it.d > dist[it.v] {
			continue
		}
		for _, b := range adj[it.v] {
			if d := it.d + length(sub(pm.pos[it.v], pm.pos[b])); stray[b] && d < dist[b] {
				dist[b], from[b] = d, from[it.v]
				h.push(hitem{d, b})
			}
		}
	}
	for v := range infl {
		if w := pm.weld[v]; stray[w] && from[w] >= 0 && (fixed == nil || !fixed(v)) {
			infl[v] = infl[from[w]]
			changed++
		}
	}
	return changed
}

// mainLimb is the limb whose bones hold most of the vertex, the lower-numbered of two that hold as much, 0 for none, and its share.
func mainLimb(limb []int, in Influence) (int, float32) {
	best, most := 0, float32(0)
	for k := range 4 {
		l := limb[in.Joints[k]]
		if l == 0 || in.Weights[k] == 0 {
			continue
		}
		var sum float32
		for i := range 4 {
			if limb[in.Joints[i]] == l {
				sum += in.Weights[i]
			}
		}
		if sum > most || sum == most && l < best {
			best, most = l, sum
		}
	}
	return best, most
}

// Crossed returns the vertices of m that mostly follow one limb and yet hold more than share of another that lies too far off along the surface to reach them, and those a limb holds in the middle of another: the weights infl has where it took two limbs that only lie close together for one.
func Crossed(m Mesh, bones []Bone, infl []Influence, share float64) []int32 {
	limb, limbs := limbOf(bones)
	if limbs < 2 {
		return nil
	}
	lo, hi := bounds(m)
	pm := splitPieces(m)
	adj := pm.neighbours()
	shares := limbShares(pm, limb, limbs, infl)
	stray := strays(adj, shares)
	keep := crossing(pm, adj, hi[1]-lo[1], shares, stray)
	var out []int32
	for v, in := range infl {
		if stray != nil && stray[pm.weld[v]] {
			out = append(out, int32(v))
			continue
		}
		own, most := mainLimb(limb, in)
		if most < 0.5 {
			continue
		}
		var far float64
		for k := range 4 {
			if l := limb[in.Joints[k]]; in.Weights[k] > 0 && l > 0 && l != own && keep[l] != nil && keep[l][pm.weld[v]] == 0 {
				far += float64(in.Weights[k])
			}
		}
		if far > share {
			out = append(out, int32(v))
		}
	}
	return out
}

// PartLimbs edits infl, the weights of m's vertices on bones, so that a limb's bones hold nothing of another limb that only lies close to it, and returns how many vertices changed; see partLimbs. The bones' names tell left limbs from right ones.
func PartLimbs(m Mesh, bones []Bone, infl []Influence) int {
	lo, hi := bounds(m)
	return partLimbs(splitPieces(m), hi[1]-lo[1], bones, infl, nil)
}
