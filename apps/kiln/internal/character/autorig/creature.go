package autorig

import (
	"math"
	"slices"
)

// creatureFitter finds the landmarks of a bird, a serpent, a hexapod or a spider. Their bodies are told apart from their limbs not by horizontal cross-sections, as a humanoid's and a quadruped's are, since wings spread, legs sprawl and a serpent lies flat, but by the body's core: the solid a ball of a share of the body's depth fits through (see splitCore), off which every wing, leg, neck and tail is an appendage of its own.
type creatureFitter struct {
	*fitter
	// region is each voxel's body region, regionTorso unless a limb claims it; nil leaves the whole body the torso's.
	region []int8
	// owners gives the bones of the limbs found their limb's region.
	owners map[string]int8
	// coreRadius is the radius in metres of the ball splitCore carved the core with; an appendage reaching no farther than it off the body is a bump of the body, not a limb.
	coreRadius float64
}

// limbPart is one appendage off a creature's core: a leg, a wing, a neck with its head, or a tail.
type limbPart struct {
	// vox are the part's voxels in ascending order, mask the same as a set.
	vox  []int
	mask []bool
	// contact is the centroid, in metres, of the part's voxels touching the body off it, where it leaves the body; from is the one of them nearest that centroid.
	contact [3]float64
	from    int
	// far is each voxel's geodesic distance through the part from where it leaves the body, tip the farthest voxel.
	far []float64
	tip int
	// minJ is the part's lowest layer.
	minJ int
	// path is the medial path from the contact to the voxel trace was given, with the body's depth in voxels and the arc length in metres along it.
	path  [][3]float64
	depth []float64
	arc   []float64
}

// coreShare is the share of the body's deepest depth a ball must be to carve out a creature's core: a bird's wings and legs, a spider's legs and the neck that carries a head are thinner than it, the trunk is not.
const (
	birdCoreShare = 0.5
	legsCoreShare = 0.45
)

// splitCore carves the body into its core and the appendages off it. The core is the body opened by a ball of share of its deepest depth, at least two voxels: the largest part of what that leaves and every other part at least keep of its size. Every body voxel farther from the core than half the ball's radius, at least two voxels, is an appendage's, which leaves limbs that leave the body side by side, as a spider's legs do, apart, and each 26-connected part of those, at least a five-hundredth of the body and touching the rest of the body, is one appendage, or, standing on the ground on more than one foot, one per foot (see splitFeet). The parts come in the order of their lowest voxel.
func (c *creatureFitter) splitCore(share, keep float64, groundJ int) (core []bool, parts []*limbPart) {
	g := c.g
	deepest, bodyN := 0.0, 0
	for v, on := range c.body {
		if on {
			deepest = math.Max(deepest, c.dt[v])
			bodyN++
		}
	}
	r := math.Max(2, share*deepest)
	c.coreRadius = r * g.h
	lab, sizes := g.components(g.opening(c.body, c.dt, r))
	big := 0
	for id := 1; id < len(sizes); id++ {
		if big == 0 || sizes[id] > sizes[big] {
			big = id
		}
	}
	core = make([]bool, len(c.body))
	notCore := make([]bool, len(c.body))
	for v, l := range lab {
		core[v] = l > 0 && float64(sizes[l]) >= keep*float64(sizes[big])
		notCore[v] = !core[v]
	}
	near := g.distanceTransform(notCore)
	rest := make([]bool, len(c.body))
	for v, on := range c.body {
		rest[v] = on && !core[v] && near[v] > math.Max(2, r/2)
	}
	c.region = make([]int8, len(c.body))
	plab, psizes := g.components(rest)
	byLabel := make([][]int, len(psizes))
	for v, l := range plab {
		if l > 0 {
			byLabel[l] = append(byLabel[l], v)
		}
	}
	minSize := max(8, bodyN/500)
	torso := func(u int) bool { return c.body[u] && !rest[u] }
	for id := 1; id < len(psizes); id++ {
		if psizes[id] < minSize {
			continue
		}
		inPart := func(u int) bool { return plab[u] == int32(id) }
		for _, vox := range c.splitFeet(byLabel[id], groundJ) {
			p := c.newPart(vox, torso)
			if p == nil {
				p = c.newPart(vox, inPart)
			}
			if p != nil {
				parts = append(parts, p)
			}
		}
	}
	return core, parts
}

// newPart makes the appendage of the voxels vox, sorted, where it leaves the body at the voxels beside one that touches says touches. It returns nil for one that touches nothing or has no length.
func (c *creatureFitter) newPart(vox []int, touches func(u int) bool) *limbPart {
	g := c.g
	p := &limbPart{vox: vox, mask: make([]bool, len(c.body)), minJ: g.ny}
	for _, v := range p.vox {
		p.mask[v] = true
	}
	var seeds []seed
	var sum [3]float64
	for _, v := range p.vox {
		_, j, _ := g.coords(v)
		p.minJ = min(p.minJ, j)
		at := false
		g.neighbours26(v, func(u int, _ float64) {
			at = at || (!p.mask[u] && touches(u))
		})
		if at {
			seeds = append(seeds, seed{v, 0})
			sum = add(sum, g.center(v))
		}
	}
	if len(seeds) == 0 {
		return nil
	}
	p.contact = scale(sum, 1/float64(len(seeds)))
	p.from = seeds[0].v
	for _, s := range seeds {
		if length(sub(g.center(s.v), p.contact)) < length(sub(g.center(p.from), p.contact)) {
			p.from = s.v
		}
	}
	p.far = g.geodesic(p.mask, seeds, nil, nil)
	p.tip = p.from
	for _, v := range p.vox {
		if !math.IsInf(p.far[v], 1) && p.far[v] > p.far[p.tip] {
			p.tip = v
		}
	}
	if p.tip == p.from {
		return nil
	}
	return p
}

// splitFeet splits the appendage of the voxels vox, sorted, when it stands on the ground (reaches layer groundJ; a negative groundJ never does) on more than one foot, as legs that leave the body side by side and touch there do: each foot is a 26-connected group of at least four of its voxels at or below groundJ, and every voxel goes to the foot nearest it through the appendage. Each leg then leaves the body where it touches it, or, for one forked off another, where it touches that one.
func (c *creatureFitter) splitFeet(vox []int, groundJ int) [][]int {
	g := c.g
	low := make([]bool, len(c.body))
	any := false
	for _, v := range vox {
		if _, j, _ := g.coords(v); j <= groundJ {
			low[v], any = true, true
		}
	}
	if !any {
		return [][]int{vox}
	}
	lab, sizes := g.components(low)
	var feet [][]seed
	index := map[int32]int{}
	for _, v := range vox {
		if l := lab[v]; l > 0 && sizes[l] >= 4 {
			f, ok := index[l]
			if !ok {
				f = len(feet)
				index[l] = f
				feet = append(feet, nil)
			}
			feet[f] = append(feet[f], seed{v, 0})
		}
	}
	if len(feet) < 2 {
		return [][]int{vox}
	}
	mask := make([]bool, len(c.body))
	for _, v := range vox {
		mask[v] = true
	}
	dist := make([][]float64, len(feet))
	for f, seeds := range feet {
		dist[f] = g.geodesic(mask, seeds, nil, nil)
	}
	out := make([][]int, len(feet))
	for _, v := range vox {
		best := 0
		for f := 1; f < len(feet); f++ {
			if dist[f][v] < dist[best][v] {
				best = f
			}
		}
		out[best] = append(out[best], v)
	}
	return out
}

// trace sets p's medial path from where it leaves the body to voxel to, which keeps to the deepest voxels of the part.
func (c *creatureFitter) trace(p *limbPart, to int) {
	deep := 0.0
	for _, v := range p.vox {
		deep = math.Max(deep, c.dt[v])
	}
	p.path, p.depth = c.medialPathIn(p.mask, p.from, to, cubeCost(deep))
	p.arc = arcLengths(p.path)
}

// cubeCost is a medial path's step cost: the cube of how many times shallower a voxel is than deep, which keeps the path in the middle of a thick body as quadFitter.fitSpine's does.
func cubeCost(deep float64) func(float64) float64 {
	return func(d float64) float64 { r := deep / d; return float64(r*r) * r }
}

// arcLengths returns the arc length in metres from the start of path to each of its points.
func arcLengths(path [][3]float64) []float64 {
	arc := make([]float64, len(path))
	for i := 1; i < len(path); i++ {
		arc[i] = arc[i-1] + length(sub(path[i], path[i-1]))
	}
	return arc
}

// pointAt is the point of path at arc length s, clamped to its ends.
func pointAt(path [][3]float64, arc []float64, s float64) [3]float64 {
	for i := 1; i < len(arc); i++ {
		if arc[i] >= s {
			if seg := arc[i] - arc[i-1]; seg > 0 {
				return lerp(path[i-1], path[i], math.Max(0, (s-arc[i-1])/seg))
			}
			return path[i]
		}
	}
	return path[len(path)-1]
}

// indexAt is the first point of the path at or past arc length s, clamped to its ends.
func indexAt(arc []float64, s float64) int {
	for i, a := range arc {
		if a >= s {
			return i
		}
	}
	return len(arc) - 1
}

// bendAt returns the point of path strictly between arc lengths s0 and s1 farthest from the chord between the path's points there, and that distance in metres, or -1 when no point lies between them.
func bendAt(path [][3]float64, arc []float64, s0, s1 float64) (int, float64) {
	a, b := pointAt(path, arc, s0), pointAt(path, arc, s1)
	best, bd := -1, 0.0
	for i, s := range arc {
		if s <= s0 || s >= s1 {
			continue
		}
		if d := segmentDist(path[i], a, b); best < 0 || d > bd {
			best, bd = i, d
		}
	}
	return best, bd
}

// placeChain places the joints of a limb along its traced path: names[0] where it leaves the body, then one joint at each of shares of the path's length, the last name at its end. A joint at a bend is found by the caller instead.
func (c *creatureFitter) placeChain(p *limbPart, names []string, shares []float64) {
	total := p.arc[len(p.arc)-1]
	c.set(names[0], p.contact, Detected)
	for i, s := range shares {
		c.set(names[1+i], pointAt(p.path, p.arc, s*total), Detected)
	}
	c.set(names[len(names)-1], p.path[len(p.path)-1], Detected)
}

// claim gives every voxel of p the region r, and each bone named the same region as its owner.
func (c *creatureFitter) claim(p *limbPart, r int8, bones ...string) {
	if c.owners == nil {
		c.owners = map[string]int8{}
	}
	for _, v := range p.vox {
		c.region[v] = r
	}
	for _, b := range bones {
		c.owners[b] = r
	}
}

// nearestIn returns the voxel of mask whose centre is nearest p, the lowest index among equals, or -1 when mask is empty.
func (c *creatureFitter) nearestIn(mask []bool, p [3]float64) int {
	best, bd := -1, math.Inf(1)
	for v, on := range mask {
		if !on {
			continue
		}
		if d := length(sub(c.g.center(v), p)); d < bd {
			best, bd = v, d
		}
	}
	return best
}

// extreme returns the voxel of mask farthest along axis (0 x, 1 y, 2 z) in direction dir (+1 or -1), the deepest among equals, then the lowest index, or -1 when mask is empty.
func (c *creatureFitter) extreme(mask []bool, axis int, dir float64) int {
	best := -1
	var bk float64
	for v, on := range mask {
		if !on {
			continue
		}
		k := dir * c.g.center(v)[axis]
		if best < 0 || k > bk || (k == bk && c.dt[v] > c.dt[best]) {
			best, bk = v, k
		}
	}
	return best
}

// missingLimb reports whether every one of names was set by an override, which lets a fit go on without finding the limb they belong to; it then places them all.
func (c *creatureFitter) missingLimb(names []string) bool {
	for _, n := range names {
		if _, ok := c.over[n]; !ok {
			return false
		}
	}
	for _, n := range names {
		c.set(n, [3]float64{}, Override)
	}
	return true
}

// regions returns the body region of every voxel: a limb's where one claimed it, the torso's for the rest of the body and regionNone for solid off it.
func (c *creatureFitter) regions() []int8 {
	out := make([]int8, len(c.body))
	for v := range out {
		switch {
		case !c.body[v]:
			out[v] = regionNone
		case c.region != nil:
			out[v] = c.region[v]
		default:
			out[v] = regionTorso
		}
	}
	return out
}

// span is the body's longest extent in metres, which sets how far the weights blend (see bindWeights) as the height does for a standing body.
func (c *creatureFitter) span() float64 {
	lo, hi := [3]int{c.g.nx, c.g.ny, c.g.nz}, [3]int{-1, -1, -1}
	for v, on := range c.body {
		if !on {
			continue
		}
		i, j, k := c.g.coords(v)
		for a, x := range [3]int{i, j, k} {
			lo[a], hi[a] = min(lo[a], x), max(hi[a], x)
		}
	}
	return float64(slices.Max([]int{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]})+1) * c.g.h
}
