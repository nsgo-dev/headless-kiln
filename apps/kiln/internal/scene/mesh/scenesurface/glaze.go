package scenesurface

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
)

// pot is one glazed thing: the glazed pieces that grow into one another, as a jug and its handle do.
type pot struct {
	look *scenelook.Look
	// lo and hi are its corners in the world, and reach how far from its rim the glaze lies thin.
	lo, hi   vec
	reach    float64
	strength float64
}

// grown is the share of the smaller of two pieces, along each axis, that lies within the other when they are one pot. A lid only rests on its jar.
const grown = 0.04

// porcelain is the clay of white ware.
var porcelain = scenelook.RGB{0.74, 0.71, 0.66}

// white reports whether k glazes porcelain, by its name or its colour, and not a brown clay.
func (k *skin) white() bool {
	return slices.Contains(nameWords(k.name), "porcelain") || min(k.base[0], k.base[1], k.base[2]) > 0.5
}

// pottery is every glazed thing of a bake.
type pottery struct {
	pots  []*pot
	bends *bends
}

// findPots sets the pot of every glazed facet of tris and returns them all, or nil without any.
func findPots(tris [][3]vec, facets []facet, o Options) *pottery {
	var pos []vec
	var of []int
	for t := range facets {
		if k := facets[t].skin; k.surface == Glaze && !k.own {
			pos = append(pos, tris[t][0], tris[t][1], tris[t][2])
			of = append(of, t)
		}
	}
	if len(of) == 0 {
		return nil
	}
	piece, n := pieces(pos)
	pots := make([]*pot, n)
	for i := range pots {
		pots[i] = &pot{lo: vec{math.Inf(1), math.Inf(1), math.Inf(1)}, hi: vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	}
	for c, p := range pos {
		pots[piece[c/3]].add(p, p)
	}
	for again := true; again; {
		again = false
		for i := range pots {
			for j := range i {
				if a, b := pots[i], pots[j]; a != b && a.grownInto(b) {
					b.add(a.lo, a.hi)
					for k := range pots {
						if pots[k] == a {
							pots[k] = b
						}
					}
					again = true
				}
			}
		}
	}
	all := &pottery{bends: newBends(pos)}
	kind := scenelook.Named(string(Glaze))
	for i, p := range pots {
		if p.look != nil {
			continue
		}
		all.pots = append(all.pots, p)
		span := p.span()
		// A pot of several glazes stands on one clay, that of the lowest.
		low := -1
		for c, q := range pos {
			if pots[piece[c/3]] == p && (low < 0 || q[1] < pos[low][1]) {
				low = c
			}
		}
		k := facets[of[low/3]].skin
		g, ok := o.Glazes[k.name]
		if !ok {
			g = Glazing{Runs: 1, Strength: o.Strength, Seed: o.Seed}
		}
		p.strength = g.Strength
		p.look = scenelook.NewLook(kind, g.Strength, 0, nil, g.Seed+int64(i)*7919)
		p.look.Clay, p.look.Times = g.Clay, g.Runs
		if g.Clay == (vec{}) && k.white() {
			p.look.Clay = porcelain
		}
		p.look.Fit(span, span)
		if o.Repeat > 0 {
			p.look.Scale = o.Repeat
		}
	}
	for i, t := range of {
		facets[t].pot = pots[piece[i]]
	}
	return all
}

// spans are the longest sides of the smallest and of the largest pot.
func (a *pottery) spans() (small, large float64) {
	small = math.Inf(1)
	for _, p := range a.pots {
		small, large = min(small, p.span()), max(large, p.span())
	}
	return small, large
}

// measure sets how far from its rim each pot's glaze lies thin, on maps whose texels are texel metres wide.
func (a *pottery) measure(texel float64) {
	if a == nil {
		return
	}
	for _, p := range a.pots {
		p.reach = max(wearReach(p.span()), 2*texel)
	}
}

func (p *pot) span() float64 { return max(p.hi[0]-p.lo[0], p.hi[1]-p.lo[1], p.hi[2]-p.lo[2]) }

func (p *pot) add(lo, hi vec) {
	for a := range 3 {
		p.lo[a], p.hi[a] = min(p.lo[a], lo[a]), max(p.hi[a], hi[a])
	}
}

func (p *pot) grownInto(o *pot) bool {
	for a := range 3 {
		if min(p.hi[a], o.hi[a])-max(p.lo[a], o.lo[a]) < grown*min(p.hi[a]-p.lo[a], o.hi[a]-o.lo[a]) {
			return false
		}
	}
	return true
}

// glazedAt is the glazed surface at the point p of the triangle t, whose smooth normal is n and vertex colour tint, and the normal its relief gives it.
func (w *wornAtlas) glazedAt(near *near, t int32, p, n, tint vec) (scenelook.Sample, vec) {
	f := &w.facets[t]
	k := f.skin
	var use form
	if w.worn {
		use = near.at(p)
	} else {
		use.crevice = near.creviceAt(p)
	}
	in := scenelook.Point{P: p, Side: n, Up: n[1], Open: 1 - use.crevice, Curv: w.pots.bends.at(p, n, f.pot.reach), Along: -1, Low: -1, Foot: f.pot.lo[1], Top: f.pot.hi[1], Rough: k.rough, Metal: k.metal, Texel: w.texel}
	for a := range 3 {
		in.Base[a] = k.base[a] * tint[a]
	}
	s, slope := f.pot.look.At(&in)
	if show := min(1, f.pot.strength); show < 1 {
		for a := range 3 {
			s.Color[a] = in.Base[a] + (s.Color[a]-in.Base[a])*show
		}
		s.Rough, s.Metal = in.Rough+(s.Rough-in.Rough)*show, in.Metal+(s.Metal-in.Metal)*show
	}
	if w.worn {
		in.Base, in.Rough, in.Metal = s.Color, s.Rough, s.Metal
		o, worn := k.bodies[f.tile].At(&in, scenelook.Use{Edge: use.edge, Crevice: use.crevice, Slope: use.slope})
		o.Shade = max(o.Shade, s.Shade)
		s = o
		for a := range 3 {
			slope[a] += worn[a]
		}
	}
	return s, unit(sub(n, slope))
}

// bends measures how a surface curves from the edges of its triangles, so that a rim of two sharp edges, one rounded in steps and one of many facets all read alike.
type bends struct {
	// edges holds each edge that bends as a triangle whose last two corners are one.
	edges *scenecore7.SurfaceBVH
	// turn is the angle between the two faces at each, positive where they form a ridge, and normal the way it faces.
	turn   []float64
	normal []vec
}

func newBends(pos []vec) *bends {
	b := &bends{}
	normal := make([]vec, len(pos)/3)
	for t := range normal {
		normal[t] = unit(cross(sub(pos[3*t+1], pos[3*t]), sub(pos[3*t+2], pos[3*t])))
	}
	var edges [][3]vec
	first := map[[2]vec]int{} // the corner opposite each edge in the triangle that had it first
	for c := range pos {
		t, k := c/3, c%3
		p, q := pos[3*t+(k+1)%3], pos[3*t+(k+2)%3]
		if slices.Compare(p[:], q[:]) > 0 {
			p, q = q, p
		}
		o, ok := first[[2]vec{p, q}]
		if !ok {
			first[[2]vec{p, q}] = c
			continue
		}
		turn := math.Acos(min(1, max(-1, dot(normal[t], normal[o/3]))))
		if turn < 1e-3 {
			continue
		}
		if dot(sub(pos[c], p), normal[o/3]) > 0 {
			turn = -turn
		}
		edges = append(edges, [3]vec{p, q, q})
		b.turn = append(b.turn, turn)
		a, n := normal[t], normal[o/3]
		b.normal = append(b.normal, unit(vec{a[0] + n[0], a[1] + n[1], a[2] + n[2]}))
	}
	b.edges = scenecore8.NewSurfaceBVH(edges)
	return b
}

// squareBend is what at's sum comes to right on a square edge.
const squareBend = 1.6

// at is the mean curvature of the surface around its point p, which faces n, within reach metres: 1 on a square edge or a rim as thick as reach, -1 in a square corner, and near 0 on what curves far more gently than reach.
func (b *bends) at(p, n vec, reach float64) float64 {
	r2 := reach * reach
	sum := 0.0
	b.edges.Within(p, reach, func(i int32) {
		if dot(b.normal[i], n) < -0.3 {
			// The other side of a thin wall.
			return
		}
		e := &b.edges.Tris[i]
		along := sub(e[1], e[0])
		l := length(along)
		if l == 0 {
			return
		}
		to := sub(e[0], p)
		s0 := dot(to, along) / l
		s1 := s0 + l
		// The share of the edge within reach, each piece by (1 - d²/reach²)² for its distance d.
		h2 := r2 - max(0, dot(to, to)-s0*s0)
		if h2 <= 0 {
			return
		}
		h := math.Sqrt(h2)
		s0, s1 = max(s0, -h), min(s1, h)
		if s0 >= s1 {
			return
		}
		a := h2 / r2
		part := func(s float64) float64 { return s * (a*a - 2*a*s*s/(3*r2) + s*s*s*s/(5*r2*r2)) }
		sum += b.turn[i] * (part(s1) - part(s0))
	})
	return min(1, max(-1, 3*sum/(math.Pi*reach*squareBend)))
}
