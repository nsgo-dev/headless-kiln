package scenelodshell

import (
	"math"
	"math/bits"
)

// Box is the plain box a shell comes down to, such as the one a bevelled box was before its edges were cut.
type Box struct {
	axis   [3]Vec
	lo, hi [3]float64
	src    *Source
	tris   []int32
	// Error is the farthest it lies from the shell, and Full the share of it the shell fills.
	Error, Full float64
}

const (
	// BoxTriangles is how many triangles a box has.
	BoxTriangles = 12
	// maxBox is how many triangles the shells FindBox looks at may have.
	maxBox = 2048
	// boxGrid is how many steps apart along each edge the spots of a box measured against its shell lie.
	boxGrid = 4
)

// FindBox returns the box around the shell made of tris that stands square to its largest faces, or nil when it has more than one part or texture coordinates, or no two large faces square to each other.
func FindBox(s *Source, tris []int32) *Box {
	if len(tris) <= BoxTriangles || len(tris) > maxBox || len(s.UVs) > 0 {
		return nil
	}
	sides := s.sides(tris)
	if sides == nil {
		return nil
	}
	largest := func(ok func(n Vec) bool) (Vec, bool) {
		best := -1
		for i, f := range sides {
			if ok(f.n) && (best < 0 || f.area > sides[best].area*(1+1e-9)) {
				best = i
			}
		}
		if best < 0 {
			return Vec{}, false
		}
		return sides[best].n, true
	}
	b := &Box{src: s, tris: tris}
	var ok bool
	if b.axis[0], ok = largest(func(Vec) bool { return true }); !ok {
		return nil
	}
	if b.axis[1], ok = largest(func(n Vec) bool { return math.Abs(dot(n, b.axis[0])) < 0.02 }); !ok {
		return nil
	}
	b.axis[2] = unit(cross(b.axis[0], b.axis[1]))
	b.axis[1] = cross(b.axis[2], b.axis[0])
	for a := range 3 {
		b.lo[a], b.hi[a] = math.Inf(1), math.Inf(-1)
	}
	for _, t := range tris {
		for _, v := range s.Tris[t] {
			for a, x := range b.axis {
				d := dot(s.Pos[v], x)
				b.lo[a], b.hi[a] = min(b.lo[a], d), max(b.hi[a], d)
			}
		}
	}
	middle := b.at(0, 0, 0.5, 0.5)
	for _, t := range tris {
		v := s.Tris[t]
		p, q, r := s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]
		b.Full += dot(cross(sub(p, middle), sub(q, middle)), sub(r, middle)) / 6
		for _, at := range spots(p, q, r) {
			inside := math.Inf(1)
			for a, x := range b.axis {
				d := dot(at, x)
				inside = min(inside, d-b.lo[a], b.hi[a]-d)
			}
			b.Error = max(b.Error, inside)
		}
	}
	b.Full = math.Abs(b.Full) / max((b.hi[0]-b.lo[0])*(b.hi[1]-b.lo[1])*(b.hi[2]-b.lo[2]), 1e-300)
	for a := range 3 {
		for end := range 2 {
			for i := range boxGrid + 1 {
				for j := range boxGrid + 1 {
					p := b.at(a, end, float64(i)/boxGrid, float64(j)/boxGrid)
					near := math.Inf(1)
					for _, t := range tris {
						v := s.Tris[t]
						near = min(near, triDist(p, s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]))
					}
					b.Error = max(b.Error, near)
				}
			}
		}
	}
	return b
}

// at returns the spot u and v, from 0 to 1, along the face at end of axis a.
func (b *Box) at(a, end int, u, v float64) Vec {
	c, d := (a+1)%3, (a+2)%3
	h := b.lo[a]
	if end == 1 {
		h = b.hi[a]
	}
	return add(scale(b.axis[a], h), add(scale(b.axis[c], b.lo[c]+u*(b.hi[c]-b.lo[c])), scale(b.axis[d], b.lo[d]+v*(b.hi[d]-b.lo[d]))))
}

// Side returns which side of b a face of the shell that looks along n makes, or -1 for one between two, such as a bevel.
func (b *Box) Side(_, n Vec) int {
	for a, x := range b.axis {
		if d := dot(n, x); math.Abs(d) > 0.95 {
			return 2*a + b2i(d > 0)
		}
	}
	return -1
}

// Faces returns the triangles of b but for those of the sides bare holds, each corner with the attributes of the vertex of the shell nearest to it on a face that looks the same way.
func (b *Box) Faces(bare Sides) []Face {
	part := b.src.Parts[b.tris[0]]
	var out []Face
	for a := range 3 {
		for end := range 2 {
			if bare.Has(2*a + end) {
				continue
			}
			n := scale(b.axis[a], float64(2*end-1))
			var c [4]Vertex
			for k, at := range [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				p := b.at(a, end, at[0], at[1])
				c[k] = Vertex{Pos: p, Normal: n, Src: [4]int32{b.src.nearest(b.tris, p, n)}, Weight: [4]float64{1}}
			}
			if end == 0 {
				c[1], c[3] = c[3], c[1]
			}
			out = append(out, Face{V: [3]Vertex{c[0], c[1], c[2]}, Part: part}, Face{V: [3]Vertex{c[0], c[2], c[3]}, Part: part})
		}
	}
	return out
}

// nearest returns the vertex of tris nearest to p on a face that looks along n, or the nearest of all when none does.
func (s *Source) nearest(tris []int32, p, n Vec) int32 {
	best, bestDist := s.Tris[tris[0]][0], math.Inf(1)
	for _, t := range tris {
		v := s.Tris[t]
		f := unit(cross(sub(s.Pos[v[1]], s.Pos[v[0]]), sub(s.Pos[v[2]], s.Pos[v[0]])))
		for _, i := range v {
			d := dist(p, s.Pos[i])
			if dot(f, n) < 0.9 {
				d = 1e6 * (d + 1)
			}
			if d < bestDist {
				best, bestDist = i, d
			}
		}
	}
	return best
}

// Sides is a set of the sides of a box or a band, one bit each.
type Sides uint8

// Has reports whether side i is in s.
func (s Sides) Has(i int) bool { return s>>i&1 == 1 }

// Len returns how many sides s holds.
func (s Sides) Len() int { return bits.OnesCount8(uint8(s)) }

// side is a direction faces of a shell look in, or the opposite one, and twice their area.
type side struct {
	n    Vec
	area float64
}

// sides returns the directions the faces of tris look in, or nil when they are of more than one part.
func (s *Source) sides(tris []int32) []side {
	var out []side
	for _, t := range tris {
		if s.Parts[t] != s.Parts[tris[0]] {
			return nil
		}
		v := s.Tris[t]
		c := cross(sub(s.Pos[v[1]], s.Pos[v[0]]), sub(s.Pos[v[2]], s.Pos[v[0]]))
		area := length(c)
		if area == 0 {
			continue
		}
		c = scale(c, 1/area)
		found := false
		for i := range out {
			if math.Abs(dot(out[i].n, c)) > 0.9999 {
				out[i].area += area
				found = true
				break
			}
		}
		if !found {
			out = append(out, side{c, area})
		}
	}
	return out
}

// spots returns where a triangle is measured.
func spots(p, q, r Vec) [7]Vec {
	return [7]Vec{p, q, r, lerp(p, q, 0.5), lerp(q, r, 0.5), lerp(r, p, 0.5), scale(add(p, add(q, r)), 1.0/3)}
}

// triDist returns how far p lies from the triangle a b c.
func triDist(p, a, b, c Vec) float64 {
	n := cross(sub(b, a), sub(c, a))
	if l := dot(n, n); l > 0 {
		in := true
		for _, e := range [3][2]Vec{{a, b}, {b, c}, {c, a}} {
			in = in && dot(cross(sub(e[1], e[0]), sub(p, e[0])), n) >= 0
		}
		if in {
			return math.Abs(dot(sub(p, a), n)) / math.Sqrt(l)
		}
	}
	return min(segDist(p, a, b), segDist(p, b, c), segDist(p, c, a))
}
