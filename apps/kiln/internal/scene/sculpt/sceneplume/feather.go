package sceneplume

import (
	"math"
	"slices"
)

// feather is one vane. at is the point at the fraction s of its length, y metres from its shaft towards its trailing side and z metres off its own sheet.
type feather struct {
	at     func(s, y, z float64) Vec
	length float64
	// half is how wide the vane is on its leading and its trailing side, tip the share of the length its end rounds over and blunt how square that end is.
	half  [2]float64
	tip   float64
	blunt float64
	// camber is how far its edges hang under its shaft and thick how deep it is there.
	camber, thick float64
	kind          kind
	// lid is whether only its upper side is made, for a feather that lies on others or on the body.
	lid bool
	// soft is how far the maps melt it into what it lies on, 0 to 1.
	soft float64
	// metal is whether it is a plate, whose rib, bevel and rivets are in the maps.
	metal bool
	// arched is whether it bends so much across that it needs points halfway to its edges too.
	arched bool
	// broad is whether it is broader than it is long, as the plates of a belly are, and so ends almost straight.
	broad bool
	cuts  []cut
	// part is where it is among the parts the colours run over, and tone how much lighter it is than its neighbours.
	part, tone float64
	// behind is how far behind the bend of a folded wing its root lies, and strip how broad the part of it is that shows beside the one over it, 0 for all of it.
	behind, strip float64
	// patch is how much lighter the coat is where it grows.
	patch float64
	// root is what it moves with.
	root Vec
}

// kind is how large a feather is beside the others, which says how many triangles it is worth.
type kind uint8

const (
	covert kind = iota
	contour
	flightFeather
)

// levels are the levels of detail of a plumage, the finest first, each the step of its coverts, its contour feathers and its flight feathers. The maps draw the curve, the shaft and the barbs of a vane whatever the step, so that one of eight triangles looks like one of thirty. Contour feathers give theirs up first: they melt into each other, and no outline shows them.
var levels = [][3]int{{0, 0, 0}, {0, 1, 0}, {1, 1, 1}, {1, 2, 1}, {2, 2, 2}}

// cut is a split in the vane: at s of its length the barbs of one side part, leaving deep of its width.
type cut struct {
	s    float64
	side int
	deep float64
}

// barb is how far a barb runs towards the tip for each metre out from the shaft.
const barb = .9

// outline is the share of its width the vane has at s.
func (f *feather) outline(s float64) float64 {
	w := .25 + .75*smooth(-.02, .22, s)
	if f.broad {
		w = 1
	}
	if t := (s - 1 + f.tip) / f.tip; t > 0 {
		w *= math.Pow(max(0, 1-math.Pow(t, f.blunt)), 1/f.blunt)
	}
	return w
}

// leaves is where on the shaft the barb through (s, y) starts.
func (f *feather) leaves(s, y float64) float64 {
	k := barb * math.Abs(y) / f.length
	return (s - k) / max(1-k, .1)
}

// edge is how far out the vane's edge on the side of y is at s, without its splits.
func (f *feather) edge(s, y float64) float64 {
	half := f.half[0]
	if y > 0 {
		half = f.half[1]
	}
	return half * f.outline(s)
}

// stations are where the points of a vane lie along its length: those on its shaft, from its root to its tip, and those on its edges between the two.
func (f *feather) stations(level int) (shaft, edge []float64) {
	round := func(t float64) float64 { return 1 - f.tip + f.tip*t }
	if f.kind == flightFeather {
		switch level {
		case 0:
			// A folded wing bends these over the body with little room between its layers: with longer steps one cuts through the next.
			return []float64{0, .2, .4, .6, .8, 1}, []float64{.05, .25 * (1 - f.tip), .5 * (1 - f.tip), .75 * (1 - f.tip), round(.1), round(.55), round(.88)}
		case 1:
			return []float64{0, .5, 1}, []float64{.05, round(.1), round(.55), round(.88)}
		}
		return []float64{0, .55, 1}, []float64{.1, round(.2), round(.8)}
	}
	if f.broad {
		// It is as broad at its root as further on, so that no gap opens beside it.
		return []float64{0, .5, 1}, []float64{.01, .22, round(.05), round(.35), round(.62), round(.82), round(.95)}
	}
	if f.metal && level == 0 {
		return []float64{0, .5, 1}, []float64{.12, round(.05), round(.35), round(.62), round(.82), round(.95)}
	}
	if f.kind == contour {
		level++
	}
	switch level {
	case 0:
		return []float64{0, .35, .72, 1}, []float64{.15, round(.05), round(.4), round(.7), round(.92)}
	case 1:
		return []float64{0, .35, .72, 1}, []float64{.2, round(.1), round(.5), round(.85)}
	case 2:
		return []float64{0, .6, 1}, []float64{.3, round(.25), round(.8)}
	}
	return []float64{0, .6, 1}, []float64{.4, round(.65)}
}

// arch is how far the sheet of the vane stands off the straight line from its shaft to an edge, at most.
func (f *feather) arch() float64 {
	most := 0.0
	for _, s := range []float64{.2, .45, .7, .9} {
		a := f.at(s, 0, 0)
		for _, sign := range []float64{-1, 1} {
			y := sign * f.edge(s, sign)
			most = max(most, norm(sub(f.at(s, y/2, 0), mix(a, f.at(s, y, 0), .5))))
		}
	}
	return most
}

// high is how far the vane's own surface stands over its sheet at s, t of the way to an edge.
func (f *feather) high(s, t float64, top bool) float64 {
	side := 1.0
	if !top {
		side = -.45
	}
	return side*f.thick*(1-t*t)*min(1, 4*(1-s)+.15) - f.camber*t*t
}

// mesh collects the vanes of a layer as triangles, each point with its place on its feather.
type mesh struct {
	pos, nrm []Vec
	// uv is a point's place on its feather: s and y.
	uv  []vec2
	idx []uint32
	// owner is the feather each triangle is of, -1 for a wing's arm, and top whether it is its upper side.
	owner []int32
	top   []bool
}

// slope is the way up from the sheet of the vane at s, y, without its curve and its relief, which the maps add. What the corners of a mesh tell of them, a map of it cannot quite take back.
func (f *feather) slope(s, y float64) Vec {
	const h = .02
	lo, hi := max(s-h, 0), min(s+h, 1)
	w := h * f.length
	up := cross(sub(f.at(hi, y, 0), f.at(lo, y, 0)), sub(f.at(s, y+w, 0), f.at(s, y-w, 0)))
	if dot(up, sub(f.at(s, y, w), f.at(s, y, 0))) < 0 {
		up = mul(up, -1)
	}
	return up
}

// put adds the vane f as feather number id at a level of detail, its upper and, unless it is a lid, its lower side, with points of their own along the edge they share, so that the edge stays sharp.
func (m *mesh) put(f *feather, id int32, level int) {
	level = levels[level][f.kind]
	if f.broad {
		// There are few of these, and each is a part of the outline.
		level = 0
	}
	if f.kind == contour && f.arched {
		// One that bends over a wing shows the gaps long straight pieces would leave beside its neighbours.
		level = -1
	}
	shaft, edge := f.stations(level)
	up := sub(f.at(.5, 0, 1e-3*f.length), f.at(.5, 0, 0))
	for _, top := range []bool{true, false} {
		if !top && f.lid {
			break
		}
		first, from := len(m.pos), len(m.idx)
		// A chain is a row of points from the root to the tip, which all of them share.
		type chain struct {
			s  []float64
			at []int
		}
		// Both sides have the edge in the same place, a split's too, which lies inside the vane.
		place := func(s, y, t float64, edge bool) int {
			m.pos = append(m.pos, f.at(s, y, f.high(s, t, top || edge)))
			m.uv = append(m.uv, vec2{s, y})
			return len(m.pos) - 1 - first
		}
		// Both sides end in the same two points.
		end := func(s float64) int {
			m.pos, m.uv = append(m.pos, f.at(s, 0, f.high(s, 0, true))), append(m.uv, vec2{s, 0})
			return len(m.pos) - 1 - first
		}
		root, tip := end(0), end(1)
		row := func(between []float64, at func(s float64) int) chain {
			c := chain{[]float64{0}, []int{root}}
			for _, s := range between {
				c.s, c.at = append(c.s, s), append(c.at, at(s))
			}
			return chain{append(c.s, 1), append(c.at, tip)}
		}
		// strip fills the space between two chains, the first to the left of the second.
		strip := func(a, b chain) {
			for i, j := 0, 0; i+1 < len(a.s) || j+1 < len(b.s); {
				p, q := a.at[i], b.at[j]
				var r int
				if j+1 == len(b.s) || i+1 < len(a.s) && a.s[i+1] <= b.s[j+1] {
					i++
					r = a.at[i]
				} else {
					j++
					r = b.at[j]
				}
				if p == q || q == r || p == r {
					continue
				}
				m.idx = append(m.idx, uint32(first+p), uint32(first+q), uint32(first+r))
				m.owner, m.top = append(m.owner, id), append(m.top, top)
			}
		}
		// The chains of either side run from its edge to the last before the shaft.
		out := []float64{1}
		if f.broad {
			out = []float64{1, .75, .5, .25}
		} else if f.arched {
			out = []float64{1, .5}
		}
		var sides [2][]chain
		for k, sign := range []float64{-1, 1} {
			at, deep := slices.Clone(edge), map[float64]float64{}
			if level < 2 && (f.kind == flightFeather || level == 0) {
				gap := .3 * f.half[1] / f.length
				for _, c := range f.cuts {
					if c.side == k {
						at = slices.DeleteFunc(at, func(s float64) bool { return math.Abs(s-c.s) < 1.3*gap })
						at = append(at, c.s-gap, c.s, c.s+gap)
						deep[c.s] = c.deep
					}
				}
				slices.Sort(at)
			}
			side := func(out float64, edge bool) chain {
				return row(at, func(s float64) int {
					t := out * sign
					if c, ok := deep[s]; ok {
						t *= c
					}
					return place(s, t*f.edge(s, sign), t, edge)
				})
			}
			for _, t := range out {
				sides[k] = append(sides[k], side(t, t == 1))
			}
		}
		last := len(out) - 1
		for i := range last {
			strip(sides[0][i], sides[0][i+1])
			strip(sides[1][i+1], sides[1][i])
		}
		if !top {
			strip(sides[0][last], sides[1][last])
			m.face(f, first, from, up, top)
			continue
		}
		middle := row(shaft[1:len(shaft)-1], func(s float64) int { return place(s, 0, 0, false) })
		strip(sides[0][last], middle)
		strip(middle, sides[1][last])
		m.face(f, first, from, up, top)
	}
}

// face turns the triangles from the index from on, over the points from first on, to look along up, or away from it when they are the lower side, and gives the points their normals.
func (m *mesh) face(f *feather, first, from int, up Vec, top bool) {
	var sum Vec
	area := func(t int) Vec {
		a, b, c := m.pos[m.idx[t]], m.pos[m.idx[t+1]], m.pos[m.idx[t+2]]
		return cross(sub(b, a), sub(c, a))
	}
	for t := from; t < len(m.idx); t += 3 {
		sum = add(sum, area(t))
	}
	if (dot(sum, up) > 0) != top {
		for t := from; t < len(m.idx); t += 3 {
			m.idx[t+1], m.idx[t+2] = m.idx[t+2], m.idx[t+1]
		}
		sum = mul(sum, -1)
	}
	m.normals(first, from, sum)
	for i := first; i < len(m.pos); i++ {
		n := f.slope(m.uv[i][0], m.uv[i][1])
		if !top {
			n = mul(n, -1)
		}
		m.nrm[i] = unit(n, m.nrm[i])
	}
}

// normals gives the points from first on the normals of the triangles from the index from on that meet there.
func (m *mesh) normals(first, from int, fallback Vec) {
	for len(m.nrm) < len(m.pos) {
		m.nrm = append(m.nrm, Vec{})
	}
	for t := from; t < len(m.idx); t += 3 {
		a, b, c := m.pos[m.idx[t]], m.pos[m.idx[t+1]], m.pos[m.idx[t+2]]
		n := cross(sub(b, a), sub(c, a))
		for k := range 3 {
			m.nrm[m.idx[t+k]] = add(m.nrm[m.idx[t+k]], n)
		}
	}
	fallback = unit(fallback, Vec{0, 1, 0})
	for i := first; i < len(m.pos); i++ {
		m.nrm[i] = unit(m.nrm[i], fallback)
	}
}
