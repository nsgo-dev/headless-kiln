package autorig

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// surfaces finds the nearest point on the pieces of a mesh, over cells of space that list the triangles crossing them.
type surfaces struct {
	pm    *pieceMesh
	size  float64
	lo    [3]float64
	n     [3]int
	cells map[int][]faceOf
}

// faceOf is triangle tri of a piece.
type faceOf struct{ piece, tri int32 }

// onFace is a point of a surface: where it lies on which triangle, by the share of each corner, and how far it is.
type onFace struct {
	faceOf
	share [3]float64
	dist  float64
}

func newSurfaces(pm *pieceMesh, size float64) *surfaces {
	lo, hi := bounds(Mesh{Positions: pm.pos})
	s := &surfaces{pm: pm, size: size, lo: lo, cells: map[int][]faceOf{}}
	for a := range 3 {
		s.n[a] = int((hi[a]-lo[a])/size) + 1
	}
	for i := range pm.pieces {
		for t, tri := range pm.pieces[i].tris {
			a, b, c := pm.pos[tri[0]], pm.pos[tri[1]], pm.pos[tri[2]]
			var from, to [3]int
			for x := range 3 {
				from[x], to[x] = s.at(min(a[x], b[x], c[x]), x), s.at(max(a[x], b[x], c[x]), x)
			}
			for k := from[2]; k <= to[2]; k++ {
				for j := from[1]; j <= to[1]; j++ {
					for i0 := from[0]; i0 <= to[0]; i0++ {
						id := s.id(i0, j, k)
						s.cells[id] = append(s.cells[id], faceOf{int32(i), int32(t)})
					}
				}
			}
		}
	}
	return s
}

func (s *surfaces) at(x float64, a int) int {
	return min(max(int(math.Floor((x-s.lo[a])/s.size)), 0), s.n[a]-1)
}

func (s *surfaces) id(i, j, k int) int { return (k*s.n[1]+j)*s.n[0] + i }

// nearest is the point nearest p, within most of it, on the pieces of takes; ok is false when there is none.
func (s *surfaces) nearest(p [3]float64, most float64, of func(piece int) bool) (best onFace, ok bool) {
	return s.search(p, most, of, false)
}

// touches reports whether p lies within most of a piece, for less than it takes to find the point of it nearest p.
func (s *surfaces) touches(p [3]float64, most float64, piece int) bool {
	_, ok := s.search(p, most, func(q int) bool { return q == piece }, true)
	return ok
}

// search is nearest, or with any the first point it comes by that lies within most.
func (s *surfaces) search(p [3]float64, most float64, of func(piece int) bool, any bool) (best onFace, ok bool) {
	best.dist = most
	var c [3]int
	for a := range 3 {
		c[a] = s.at(p[a], a)
	}
	for r := 0; r <= max(s.n[0], s.n[1], s.n[2]); r++ {
		// What lies in the ring r cells out is at least r-1 cells away.
		if float64(r-1)*s.size > best.dist {
			break
		}
		for k := max(c[2]-r, 0); k <= min(c[2]+r, s.n[2]-1); k++ {
			for j := max(c[1]-r, 0); j <= min(c[1]+r, s.n[1]-1); j++ {
				step := 1
				if k != c[2]-r && k != c[2]+r && j != c[1]-r && j != c[1]+r {
					step = max(2*r, 1)
				}
				for i := c[0] - r; i <= c[0]+r; i += step {
					if i < 0 || i >= s.n[0] {
						continue
					}
					for _, f := range s.cells[s.id(i, j, k)] {
						if !of(int(f.piece)) {
							continue
						}
						t := s.pm.pieces[f.piece].tris[f.tri]
						a, b, c := &s.pm.pos[t[0]], &s.pm.pos[t[1]], &s.pm.pos[t[2]]
						if boxGap(p, a, b, c) >= best.dist*best.dist {
							continue
						}
						share, e := nearestOnTriangle(p, *a, *b, *c)
						if e < best.dist {
							best, ok = onFace{f, share, e}, true
							if any {
								return best, ok
							}
						}
					}
				}
			}
		}
	}
	return best, ok
}

// boxGap is the square of how far p is from the box round the triangle abc, which is no farther than the triangle.
func boxGap(p [3]float64, a, b, c *[3]float64) float64 {
	sum := 0.0
	for x := range 3 {
		if d := max(min(a[x], b[x], c[x])-p[x], p[x]-max(a[x], b[x], c[x])); d > 0 {
			sum += d * d
		}
	}
	return sum
}

// inside is pieceMesh.inside for piece i, looking only at the cells along the rays.
func (s *surfaces) inside(i int, q [3]float64) bool {
	p := &s.pm.pieces[i]
	for a := range 3 {
		if q[a] < p.Min[a] || q[a] > p.Max[a] {
			return false
		}
	}
	e := length(sub(p.Max, p.Min))
	q = [3]float64{q[0] + e*1.2345e-5, q[1] + e*2.7183e-5, q[2] - e*1.6181e-5}
	at := [3]int{s.at(q[0], 0), s.at(q[1], 1), s.at(q[2], 2)}
	var net crossings
	for x := range 3 {
		c := at
		for c[x] = s.at(p.Min[x], x); c[x] <= s.at(p.Max[x], x); c[x]++ {
			for _, f := range s.cells[s.id(c[0], c[1], c[2])] {
				if int(f.piece) != i {
					continue
				}
				t := p.tris[f.tri]
				on, turn := s.pm.crossing(t, q, x)
				if turn == 0 {
					continue
				}
				// A triangle is in every cell its box touches: count it in the one the ray crosses it in.
				lo, hi := min(s.pm.pos[t[0]][x], s.pm.pos[t[1]][x], s.pm.pos[t[2]][x]), max(s.pm.pos[t[0]][x], s.pm.pos[t[1]][x], s.pm.pos[t[2]][x])
				if s.at(min(max(on, lo), hi), x) == c[x] {
					net.add(x, on > q[x], turn)
				}
			}
		}
	}
	return net.inside()
}

// nearestOnTriangle is the point of the triangle abc nearest p, as the share of each corner, and its distance.
func nearestOnTriangle(p, a, b, c [3]float64) ([3]float64, float64) {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	n := cross(ab, ac)
	best, share := math.Inf(1), [3]float64{1, 0, 0}
	if area := dot(n, n); area > 0 {
		v := dot(cross(ap, ac), n) / area
		w := dot(cross(ab, ap), n) / area
		if v >= 0 && w >= 0 && v+w <= 1 {
			return [3]float64{1 - v - w, v, w}, math.Abs(dot(ap, n)) / math.Sqrt(area)
		}
	}
	corner := [3][3]float64{a, b, c}
	for e := range 3 {
		q, r := corner[e], corner[(e+1)%3]
		d := sub(r, q)
		t := 0.0
		if l := dot(d, d); l > 0 {
			t = math.Min(math.Max(dot(sub(p, q), d)/l, 0), 1)
		}
		if at := length(sub(p, lerp(q, r, t))); at < best {
			best, share = at, [3]float64{}
			share[e], share[(e+1)%3] = 1-t, t
		}
	}
	return share, best
}

// eachPiece runs work for every i below n on every core.
func eachPiece(n int, work func(i int)) {
	var wg sync.WaitGroup
	var next atomic.Int64
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				work(i)
			}
		})
	}
	wg.Wait()
}
