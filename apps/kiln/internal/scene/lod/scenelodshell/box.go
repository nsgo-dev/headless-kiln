package scenelodshell

import "math"

// Box is the plain box a shell comes down to, such as the one a bevelled box was before its edges were cut.
type Box struct {
	axis   [3]Vec
	lo, hi [3]float64
	src    *Source
	tris   []int32
	// Error is the farthest it lies from the shell.
	Error float64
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
	type side struct {
		n    Vec
		area float64
	}
	var sides []side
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
		for i := range sides {
			if math.Abs(dot(sides[i].n, c)) > 0.9999 {
				sides[i].area += area
				found = true
				break
			}
		}
		if !found {
			sides = append(sides, side{c, area})
		}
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
	for _, t := range tris {
		v := s.Tris[t]
		p, q, r := s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]
		for _, at := range [7]Vec{p, q, r, lerp(p, q, 0.5), lerp(q, r, 0.5), lerp(r, p, 0.5), scale(add(p, add(q, r)), 1.0/3)} {
			inside := math.Inf(1)
			for a, x := range b.axis {
				d := dot(at, x)
				inside = min(inside, d-b.lo[a], b.hi[a]-d)
			}
			b.Error = max(b.Error, inside)
		}
	}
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

// Faces returns the triangles of b, each corner with the attributes of the vertex of the shell nearest to it on a face that looks the same way.
func (b *Box) Faces() []Face {
	part := b.src.Parts[b.tris[0]]
	var out []Face
	for a := range 3 {
		for end := range 2 {
			n := scale(b.axis[a], float64(2*end-1))
			var c [4]Vertex
			for k, at := range [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				p := b.at(a, end, at[0], at[1])
				c[k] = Vertex{Pos: p, Normal: n, Src: [4]int32{b.nearest(p, n)}, Weight: [4]float64{1}}
			}
			if end == 0 {
				c[1], c[3] = c[3], c[1]
			}
			out = append(out, Face{V: [3]Vertex{c[0], c[1], c[2]}, Part: part}, Face{V: [3]Vertex{c[0], c[2], c[3]}, Part: part})
		}
	}
	return out
}

func (b *Box) nearest(p, n Vec) int32 {
	best, bestDist := b.src.Tris[b.tris[0]][0], math.Inf(1)
	for _, t := range b.tris {
		v := b.src.Tris[t]
		f := unit(cross(sub(b.src.Pos[v[1]], b.src.Pos[v[0]]), sub(b.src.Pos[v[2]], b.src.Pos[v[0]])))
		for _, i := range v {
			d := dist(p, b.src.Pos[i])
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
