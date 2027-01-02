package autorig

import (
	"math"
	"slices"
)

// neckCut is a neck found as the narrowest place on the way from the middle of the head to the middle of the chest.
type neckCut struct {
	// at is where the neck is narrowest and radius how deep the body is there, in metres.
	at     [3]float64
	radius float64
	// joint is where the neck widens into the head, which the head turns about, and dir the neck's direction there, toward the head.
	joint, dir [3]float64
	// head marks the voxels on the head's side of a cut across the neck at joint: the skull, the jaw however far it hangs over the neck, and what grows on them. disc marks the cut's own voxels.
	head, disc []bool
	// over marks, where hair, a beard or the chin joins the head to the chest beside the neck, what of the body lies under the head around the neck, down to the foot of its narrow part; nil where the cut parts the two.
	over []bool
}

const (
	// neckNarrow is the greatest share of the head's and the chest's depth a neck may have; a thicker one is not told from them.
	neckNarrow = 0.8
	// neckUnderBig is the share of the chest's depth it may have under a head more than neckBig times as deep: a chibi's neck is nearly as thick as its small chest.
	neckUnderBig, neckBig = 0.95, 1.5
	// neckEnd is how many times its narrowest depth the neck has reached where it ends and the head turns about it: just past the narrow part, since a thick neck widens into the jaw over half the face.
	neckEnd = 1.025
	// chinOut is how many of the neck's radii from its middle what stands out in front of it is the chin.
	chinOut = 1.25
)

// findNeck finds the neck on the medial path between the deepest voxel of the head and that of the chest, or nil when the way is nowhere much narrower than both. Horizontal cross-sections, by which fitTorso finds the armpits, mislead on a big head whose chin hangs as low as the neck's root and whose hair hangs to the shoulders: the narrowest layer then lies above the chin, and the chin is not seen to jut out over it.
func (f *fitter) findNeck() *neckCut {
	g := f.g
	in := func(j int) map[int32]bool {
		out := map[int32]bool{}
		for _, c := range f.torso[j] {
			out[int32(c)] = true
		}
		return out
	}
	deepest := func(j0, j1 int, half float64) int {
		best := -1
		for j := max(j0, f.crotchJ); j <= min(j1, f.topJ); j++ {
			cs := in(j)
			for k := range g.nz {
				for i := range g.nx {
					v := g.idx(i, j, k)
					if f.body[v] && cs[f.lab[v]] && math.Abs(float64(i)-f.cx) <= half && (best < 0 || f.dt[v] > f.dt[best]) {
						best = v
					}
				}
			}
		}
		return best
	}
	head := deepest(f.neckJ, f.topJ, math.Inf(1))
	jc := f.layerOf(f.y(float64(f.crotchJ)) + 0.8*(f.y(float64(f.neckJ))-f.y(float64(f.crotchJ))))
	chest := deepest(jc-f.frac(0.03), jc, 0.5*math.Min(f.hw[0], f.hw[1]))
	if head < 0 || chest < 0 {
		return nil
	}
	deep := f.dt[head]
	path, depth := f.medialPath(chest, head, func(d float64) float64 { r := deep / d; return float64(r*r) * float64(r*r) })
	if len(path) < 6 {
		return nil
	}
	low := -1
	for i := range path {
		if low < 0 || depth[i] < depth[low] {
			low = i
		}
	}
	most := func(from, to int) float64 {
		d := 0.0
		for i := from; i < to; i++ {
			d = math.Max(d, depth[i])
		}
		return d
	}
	if low == 0 || low == len(path)-1 {
		return nil
	}
	below, above := neckNarrow*most(0, low), most(low, len(path))
	if above > neckBig*depth[low] {
		below = neckUnderBig / neckNarrow * below
	}
	if depth[low] > math.Min(below, neckNarrow*above) {
		return nil
	}
	end := low
	for end < len(path)-1 && depth[end] < neckEnd*depth[low] {
		end++
	}
	start := low
	for start > 0 && depth[start-1] < neckEnd*depth[low] {
		start--
	}
	n := &neckCut{at: path[low], radius: depth[low] * g.h, joint: path[end]}
	dir := sub(path[min(end+2, len(path)-1)], path[max(end-3, 0)])
	if l := length(dir); l > 0 && dir[1]/l > 0.5 {
		n.dir = scale(dir, 1/l)
	} else {
		n.dir = [3]float64{0, 1, 0}
	}
	// Cut the body across the neck and keep what still hangs together with the head.
	n.disc = make([]bool, len(f.body))
	rest := make([]bool, len(f.body))
	for v, on := range f.body {
		if !on {
			continue
		}
		d := sub(g.center(v), n.joint)
		along := dot(d, n.dir)
		if math.Abs(along) <= 0.9*g.h && length(sub(d, scale(n.dir, along))) <= 1.7*n.radius+g.h {
			n.disc[v] = true
			continue
		}
		rest[v] = true
	}
	if n.disc[head] || n.disc[chest] {
		return nil
	}
	lab, _ := g.components(rest)
	n.head = make([]bool, len(f.body))
	if lab[head] != lab[chest] {
		for v, l := range lab {
			// A jaw the cut goes through hangs in a part of its own below it.
			_, j, _ := g.coords(v)
			n.head[v] = l == lab[head] || n.disc[v] || f.body[v] && l != lab[chest] && j >= f.layerOf(n.at[1]-2*n.radius)
		}
		return n
	}
	// A chin, hair or a beard that lies on the shoulders joins the two around the neck: then the head is what lies above the joint and what of it hangs down in front of the neck beside its narrow part, which is the chin. The shoulders stand out there as far, but nothing of the head is over them.
	joint, neckJ := f.layerOf(n.joint[1]), f.layerOf(path[start][1])
	for v, on := range f.body {
		_, j, _ := g.coords(v)
		n.head[v] = on && j >= joint
	}
	n.over = slices.Clone(n.head)
	for j := joint - 1; j >= neckJ; j-- {
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, j, k)
				p := g.center(v)
				if !f.body[v] || math.Hypot(p[0]-n.at[0], p[2]-n.at[2]) <= chinOut*n.radius {
					continue
				}
				over := func(i, k int) bool { return i >= 0 && i < g.nx && k >= 0 && k < g.nz && n.over[g.idx(i, j+1, k)] }
				n.over[v] = over(i, k) || over(i-1, k) || over(i+1, k) || over(i, k-1) || over(i, k+1)
				n.head[v] = n.over[v] && p[2] > n.at[2]
			}
		}
	}
	return n
}

// headShare gives the head whole what is the head's: on every vertex above the neck's cut the weight of the bones below fades out over 0.6 of the neck's radius from it, so the jaw and the mouth turn with the head and only the skin round the top of the neck bends, and every loose piece that hangs from the head, such as a lock of hair, a beard, a hat or an eye, goes to the head from end to end, since a piece that shares the chest's weights at its tip stretches whenever the head turns.
func headShare(g *grid, m Mesh, bones []Bone, region []int8, n *neckCut, infl []Influence) {
	head := -1
	for i, b := range bones {
		if b.Name == "Head" {
			head = i
		}
	}
	if head < 0 {
		return
	}
	inHead := make([]bool, len(region))
	for v, r := range region {
		inHead[v] = r == regionHead
	}
	var seeds []seed
	for v, on := range n.disc {
		if p := g.center(v); on && inHead[v] && math.Hypot(p[0]-n.at[0], p[2]-n.at[2]) <= chinOut*n.radius {
			seeds = append(seeds, seed{v, 0})
		}
	}
	far := g.geodesic(inHead, seeds, nil)
	at := make([]int, len(m.Positions))
	for v, p := range m.Positions {
		at[v] = nearestVoxel(g, g.solid, p)
		if at[v] < 0 || !inHead[at[v]] {
			continue
		}
		s := smoothstep(0, math.Max(0.6*n.radius, 3*g.h), far[at[v]])
		w := weights{}
		w.addInfluence(infl[v], 1-s)
		w[uint16(head)] += s
		infl[v] = w.influence()
	}
	for _, piece := range headPieces(g, m, at, region, n) {
		for _, v := range piece {
			infl[v] = Influence{Joints: [4]uint16{uint16(head)}, Weights: [4]float32{1}}
		}
	}
}

// headPieces returns the vertices of each loose piece of m that hangs from the head: one whose top lies in the head's region, holding next to nothing of the limbs, and that does not close round the neck below the head, as a hood sewn to a robe does. at is every vertex's voxel.
func headPieces(g *grid, m Mesh, at []int, region []int8, n *neckCut) [][]int32 {
	weld, nw := weldVertices(m, g.h*1e-3)
	parts := newUnionFind(nw)
	for _, t := range m.Triangles {
		parts.join(weld[t[0]], weld[t[1]])
		parts.join(weld[t[0]], weld[t[2]])
	}
	var order []int32
	byPart := map[int32][]int32{}
	for v, w := range weld {
		p := parts.find(w)
		if byPart[p] == nil {
			order = append(order, p)
		}
		byPart[p] = append(byPart[p], int32(v))
	}
	if len(order) < 2 {
		return nil
	}
	var out [][]int32
	for _, p := range order {
		vs := byPart[p]
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, v := range vs {
			lo, hi = math.Min(lo, m.Positions[v][1]), math.Max(hi, m.Positions[v][1])
		}
		top, topIn, limb := 0, 0, 0
		// around says on which sides of the neck the piece reaches below it.
		var around [4]bool
		for _, v := range vs {
			pos := m.Positions[v]
			r := regionNone
			if at[v] >= 0 {
				r = region[at[v]]
			}
			head := r == regionHead
			if r == regionNone {
				// Off the body, as a floating hat: by height alone.
				head = pos[1] >= n.joint[1]
			}
			if pos[1] >= hi-0.15*(hi-lo) {
				top++
				if head {
					topIn++
				}
			}
			switch r {
			case regionArmL, regionArmR, regionLegL, regionLegR:
				limb++
			}
			if pos[1] < n.at[1] {
				x, z := pos[0]-n.at[0], pos[2]-n.at[2]
				around[0], around[1] = around[0] || x > n.radius, around[1] || x < -n.radius
				around[2], around[3] = around[2] || z > n.radius, around[3] || z < -n.radius
			}
		}
		if 5*topIn < 4*top || 20*limb > len(vs) || around == [4]bool{true, true, true, true} {
			continue
		}
		out = append(out, vs)
	}
	return out
}
