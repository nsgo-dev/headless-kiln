package furcoat

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// thickShare is how long fur may be for the thickness of the part under it, so a muzzle keeps its shape, and thinShare the same for a part as thin as an ear, whose outline longer fur would turn into lumps.
	thickShare = 0.28
	thinShare  = 0.14
	// clearSlope is how fast fur grows with the distance from bare skin, an eye or a garment.
	clearSlope = 0.5
	// clearGap is how wide a strip round bare skin stays bare, as a share of the length.
	clearGap = 0.1
	// growSlope is how fast its length may change along the surface.
	growSlope = 0.5
	// flatGrow is how many times as gently it grows against the way flat fur lies.
	flatGrow = 2.5
	// lineGap is how far from a painted line the fur starts to grow, and lineSlope how fast it grows from there, so that no hair leans over the line.
	lineGap   = 0.08
	lineSlope = 0.45
	// liftMost is how far the lowest shell may stand off the skin to cover what the coarse mesh cuts off, as a share of the length, and liftThin the same as a share of the thickness of a thin part, which the shells would swell.
	liftMost = 0.36
	liftThin = 0.25
	// laidAhead is the sine of how far over the surface of a layer a thing has to rise to stand in the way of its fur.
	laidAhead = 0.2
	// laidSlope is clearSlope and growSlope on a layer, whose blades stand up to its edge, and laidCalm how often their ways are evened out, so that blades rooted in the dents of a cushion do not cross.
	laidSlope = 1.5
	laidCalm  = 6
)

// lengths turns the wanted shares in c.len into metres of fur: no longer than the part under it bears, than the room to whatever lies near, and than the way down to the floor, changing gently from place to place. near is c.neighbours().
func (s *source) lengths(c *coarse, near [][]uint32, o Options) {
	full := o.Length
	thick := make([]float64, len(c.pos))
	scenesculpt.Parallel(len(c.pos), func(i int) {
		switch {
		case c.laid[i]:
			thick[i] = full / thinShare
		case c.len[i] > 0:
			thick[i] = s.thickness(c.pos[i], c.nrm[i], full/thickShare)
		}
	})
	// At its rim an ear is as thick as it is wide, seen along the normal; it is thin all the same, as the places beside it say.
	for changed := true; changed; {
		changed = false
		for i := range thick {
			for _, j := range near[i] {
				if most := thick[j] + norm(sub(c.pos[i], c.pos[j])); c.len[j] > 0 && !c.laid[i] && thick[i] > most+1e-9 {
					thick[i], changed = most, true
				}
			}
		}
	}
	scenesculpt.Parallel(len(c.pos), func(i int) {
		p := c.pos[i]
		l := full * c.len[i]
		n := c.nrm[i]
		if l > 0 {
			l = min(l, thick[i]*(thinShare+(thickShare-thinShare)*min(thick[i]/(thinPart*full), 1)))
			gap := clearGap * full
			slope := c.slope(i, clearSlope)
			if ti, d := s.bare.ClosestWithin(p, s.ahead(c, i), l/slope+gap); ti >= 0 && d < l/slope+gap {
				l = slope * max(d-gap, 0)
				// Skin inside an eye or under a garment grows nothing into it.
				if covers(s.bare.Tris[ti], p, n) {
					l = 0
				}
			}
			if s.face != nil {
				if ti, d := s.face.ClosestWithin(p, nil, faceReach*full); ti >= 0 && d < faceReach*full {
					l = min(l, full*(faceShort+(1-faceShort)*d/(faceReach*full)))
				}
			}
			if c.line[i] > 0 {
				l = min(l, lineSlope*full*max(1-c.line[i]-lineGap, 0))
			}
			if n[1] < 0 {
				l = min(l, max(p[1]-s.floor, 0)/-n[1])
			}
		}
		c.len[i] = l
	})
	// Thickness jumps from ray to ray; the average round a vertex evens it out without lengthening anything.
	for range 3 {
		next := make([]float64, len(c.len))
		for i, l := range c.len {
			if c.laid[i] {
				next[i] = l
				continue
			}
			sum := l
			for _, j := range near[i] {
				sum += c.len[j]
			}
			next[i] = min(l, sum/float64(len(near[i])+1))
		}
		c.len = next
	}
	slope := c.slopes(near, o)
	for changed := true; changed; {
		changed = false
		for i := range c.len {
			for k, j := range near[i] {
				if most := c.len[j] + slope(i, k)*norm(sub(c.pos[i], c.pos[j])); c.len[i] > most+1e-9 {
					c.len[i], changed = most, true
				}
			}
		}
	}
	most := make([]float64, len(thick))
	for i, t := range thick {
		most[i] = liftMost * full
		if t > 0 {
			most[i] = min(most[i], liftThin*t)
		}
	}
	s.raise(c, liftMost*full, most)
	for i := range c.lift {
		c.lift[i] += 0.01 * full
	}
	s.tuck(c, o)
}

// slopes is how fast the fur may grow from the neighbour k of vertex i to i. Flat fur reaches so far over what it leans to that it would end in a cuff there, as above a paw, if that were much shorter.
func (c *coarse) slopes(near [][]uint32, o Options) func(i, k int) float64 {
	if o.Flat == 0 {
		return func(i, _ int) float64 { return c.slope(i, growSlope) }
	}
	out := make([][]float64, len(near))
	for i := range near {
		lie := unit(c.lie(i, o))
		for _, j := range near[i] {
			out[i] = append(out[i], c.slope(i, growSlope)/(1+flatGrow*o.Flat*max(dot(unit(sub(c.pos[j], c.pos[i])), lie), 0)))
		}
	}
	return func(i, k int) float64 { return out[i][k] }
}

// covers reports whether p, where the surface faces along n, lies under the triangle t of bare skin, as inside an eye. The wall of an opening beside p faces away from it too, and covers nothing.
func covers(t [3][3]float64, p, n [3]float64) bool {
	q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	way := sub(q, p)
	d := norm(way)
	return dot(unit(cross(sub(t[1], t[0]), sub(t[2], t[0]))), way) > 0.5*d && dot(way, n) > 0.3*d
}

// sink lets fur of length full dive into the skin where it ends, which cuts it along a clean line rather than at the edges of its triangles.
func (c *coarse) sink(full float64) {
	for i, l := range c.len {
		if l < 0.03*full && c.bare[i] > 0.1 {
			c.lift[i] = -0.15 * full
		}
	}
}

// keepColours gives the vertices at the edge of the fur, whose own colour is half an eye's or a collar's, that of the furry ones beside them.
func (c *coarse) keepColours(near [][]uint32) {
	known := make([]bool, len(c.pos))
	for i, b := range c.bare {
		known[i] = b < 0.1
	}
	for range 3 {
		next := slices.Clone(known)
		for i := range c.pos {
			if known[i] {
				continue
			}
			var root, tip [3]float64
			n := 0.0
			for _, j := range near[i] {
				if known[j] {
					root, tip, n = add(root, c.root[j]), add(tip, c.tip[j]), n+1
				}
			}
			if n > 0 {
				c.root[i], c.tip[i], next[i] = scale(root, 1/n), scale(tip, 1/n), true
			}
		}
		known = next
	}
}

// thickness is how far it is through the model from p against its normal n, at most limit.
func (s *source) thickness(p, n [3]float64, limit float64) float64 {
	in := scale(n, -1)
	best := limit
	s.all.Walk(p, in, 1e-5, limit, func(ti int32) bool {
		tri := &s.all.Tris[ti]
		t, ok := scenecore6.RayTri(p, in, tri)
		// Only the far wall counts, which faces away.
		if ok && t > 1e-5 && t < best && dot(cross(sub(tri[1], tri[0]), sub(tri[2], tri[0])), in) > 0 {
			best = t
		}
		return true
	})
	return best
}

// ahead picks the bare skin the fur at vertex i of c may run into. What lies behind the fur, such as the hollow of an ear seen from its back, is out of its way, and on a laid surface so is all that it lies on.
func (s *source) ahead(c *coarse, i int) func(ti int32) bool {
	p, n := c.pos[i], c.nrm[i]
	if !c.laid[i] {
		return func(ti int32) bool {
			t := &s.bare.Tris[ti]
			return dot(cross(sub(t[1], t[0]), sub(t[2], t[0])), n) > 0 || dot(sub(t[0], p), n) > 0
		}
	}
	return func(ti int32) bool {
		t := &s.bare.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
		to := sub(q, p)
		return dot(to, n) > laidAhead*norm(to)
	}
}

// slope is how fast the fur at vertex i may grow along the surface, other on one that is no layer.
func (c *coarse) slope(i int, other float64) float64 {
	if c.laid[i] {
		return laidSlope
	}
	return other
}

// calm evens out the ways the fur of layers stands, near being c.neighbours().
func (c *coarse) calm(near [][]uint32) {
	if !slices.Contains(c.laid, true) {
		return
	}
	for range laidCalm {
		next := slices.Clone(c.nrm)
		for i, n := range c.nrm {
			if !c.laid[i] {
				continue
			}
			for _, j := range near[i] {
				if c.laid[j] {
					n = add(n, c.nrm[j])
				}
			}
			next[i] = unit(n)
		}
		c.nrm = next
	}
}

// neighbours are the vertices each vertex shares an edge with.
func (c *coarse) neighbours() [][]uint32 {
	out := make([][]uint32, len(c.pos))
	link := func(a, b uint32) {
		for _, x := range out[a] {
			if x == b {
				return
			}
		}
		out[a] = append(out[a], b)
	}
	for t := 0; t < len(c.idx); t += 3 {
		for k := range 3 {
			a, b := c.idx[t+k], c.idx[t+(k+1)%3]
			link(a, b)
			link(b, a)
		}
	}
	return out
}

// dropBare drops the triangles at the edge of the fur that carry none to speak of, and the vertices left over: with cut those that are bare altogether, as a colour map cuts the rest along the edge itself, and otherwise those with any bare corner. Among the fur a place too tight for any keeps its shells, which lie on the skin in the colour of the fur round it.
func (c *coarse) dropBare(cut bool) {
	longest := 0.0
	for _, l := range c.len {
		longest = max(longest, l)
	}
	var idx []uint32
	for t := 0; t < len(c.idx); t += 3 {
		i, j, k := c.idx[t], c.idx[t+1], c.idx[t+2]
		furry := max(c.bare[i], c.bare[j], c.bare[k]) < edgeBare
		if cut {
			furry = min(c.bare[i], c.bare[j], c.bare[k]) < bareFade
		}
		if furry || max(c.len[i], c.len[j], c.len[k]) > 0.03*longest {
			idx = append(idx, c.idx[t:t+3]...)
		}
	}
	remap := map[uint32]uint32{}
	var from []uint32
	for i, v := range idx {
		to, ok := remap[v]
		if !ok {
			to = uint32(len(from))
			remap[v], from = to, append(from, v)
		}
		idx[i] = to
	}
	c.idx = idx
	c.pick(from)
}

// pick makes the vertices from, in order, the vertices of c.
func (c *coarse) pick(from []uint32) {
	c.pos, c.local, c.toLocal, c.nrm, c.root, c.tip = taken(c.pos, from), taken(c.local, from), taken(c.toLocal, from), taken(c.nrm, from), taken(c.root, from), taken(c.tip, from)
	c.len, c.bare, c.line, c.lift, c.uv, c.joints, c.weights = taken(c.len, from), taken(c.bare, from), taken(c.line, from), taken(c.lift, from), taken(c.uv, from), taken(c.joints, from), taken(c.weights, from)
	c.way, c.axis, c.stride = taken(c.way, from), taken(c.axis, from), taken(c.stride, from)
	for t := range c.morphPos {
		c.morphPos[t], c.morphNrm[t] = taken(c.morphPos[t], from), taken(c.morphNrm[t], from)
	}
}

func taken[T any](s []T, from []uint32) []T {
	if s == nil {
		return nil
	}
	out := make([]T, len(from))
	for i, f := range from {
		out[i] = s[f]
	}
	return out
}

// unfold gives c the coordinates, in metres, that lay the strand pattern on it, those facing opposite ways apart when sided: each triangle is seen along the world axis it faces most, so the strands are as dense everywhere whatever UVs the model has. A triangle whose neighbours agree on another axis joins them, which keeps the seams short.
func (c *coarse) unfold(sided bool) {
	tris := len(c.idx) / 3
	axis := make([]int, tris)
	facing := make([][3]float64, tris)
	edges := map[[2]uint32][]int{}
	for t := range tris {
		v := c.idx[3*t : 3*t+3]
		n := unit(add(add(c.nrm[v[0]], c.nrm[v[1]]), c.nrm[v[2]]))
		for k := range 3 {
			facing[t][k] = math.Abs(n[k])
			if facing[t][k] > facing[t][axis[t]]+1e-9 {
				axis[t] = k
			}
			a, b := v[k], v[(k+1)%3]
			e := [2]uint32{min(a, b), max(a, b)}
			edges[e] = append(edges[e], t)
		}
	}
	for range 3 {
		next := make([]int, tris)
		for t := range tris {
			var votes [3]int
			for k := range 3 {
				a, b := c.idx[3*t+k], c.idx[3*t+(k+1)%3]
				for _, o := range edges[[2]uint32{min(a, b), max(a, b)}] {
					if o != t {
						votes[axis[o]]++
					}
				}
			}
			next[t] = axis[t]
			for k := range 3 {
				if votes[k] >= 2 && facing[t][k] > 0.4 {
					next[t] = k
				}
			}
		}
		axis = next
	}
	type corner struct {
		v    uint32
		axis int
		back bool
	}
	at := map[corner]uint32{}
	var from []uint32
	var uv [][2]float64
	var axes []int
	for t := range tris {
		back := false
		if sided {
			v := c.idx[3*t : 3*t+3]
			back = c.nrm[v[0]][axis[t]]+c.nrm[v[1]][axis[t]]+c.nrm[v[2]][axis[t]] < 0
		}
		for k := range 3 {
			key := corner{c.idx[3*t+k], axis[t], back}
			to, ok := at[key]
			if !ok {
				to = uint32(len(from))
				p := c.pos[key.v]
				at[key], from = to, append(from, key.v)
				uv, axes = append(uv, [2]float64{p[(key.axis+1)%3], p[(key.axis+2)%3]}), append(axes, key.axis)
			}
			c.idx[3*t+k] = to
		}
	}
	c.pick(from)
	c.uv, c.axis = uv, axes
}
