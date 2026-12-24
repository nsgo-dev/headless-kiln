package blendmod

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// shrinkTargetNormal is the Target Normal Project wrap method.
const shrinkTargetNormal = 3

// The reports of a target normal projection kiln cannot place as Blender does.
var (
	errTargetNormalNone = errors.New("a target normal projection of a vertex no target normal passes through is not evaluated")
	errTargetNormalOpen = errors.New("a target normal projection of a vertex nearer the target's open edges than its target point is not evaluated")
)

// targetNormal returns the point of the surface a target normal projection moves p to and its triangle, as Blender's evaluated meshes show it: of the points of the triangles whose vertex normals, interpolated across the triangle by its barycentric weights, point straight at p or away from it, the one nearest p. Blender takes the vertex normals as they are whatever the faces' shading, so a flat-shaded target wraps as its smooth twin does.
//
// Sampling Blender with points around targets of many shapes, smooth and flat, its points agree with these to a few millionths wherever it picks a point inside a face. It also lands vertices on a target's open edges, whenever such a point is nearer than the nearest point inside a face or there is none, by a rule that no black-box sampling pinned down (it extends a flat target past each open edge along the normalized sums of the edges' outward directions at their vertices, but on a single quad never lands on one of its four edges, and the rule changes on curved targets), and where it finds nothing at all it takes the nearest surface point; so a vertex with no such point inside a face, or one nearer an open edge than the nearest such point, the only vertices Blender can move elsewhere, is reported.
func (s *triSurface) targetNormal(p [3]float64) ([3]float64, int, error) {
	best, at := math.Inf(1), -1
	var hit [3]float64
	s.tree.nearest(p, func(i int) float64 {
		s.normalPoints(i, p, func(h [3]float64) {
			if d := dist(p, h); d < best {
				best, at, hit = d, i, h
			}
		})
		return best
	})
	if at < 0 {
		return hit, -1, errTargetNormalNone
	}
	if s.openDistance(p, best) < best {
		return hit, -1, errTargetNormalOpen
	}
	return hit, at, nil
}

// normalPoints calls found with each point of triangle tri whose interpolated vertex normal lies along the line to q. Such a point is v0 + u·a + w·c, a = v1 - v0 and c = v2 - v0, with q = v0 + u·a + w·c + t·(n0 + u·b + w·d), b = n1 - n0 and d = n2 - n0, for some t: q lies in the triangle the vertices make moved t along their normals, which happens where det[a + t·b, c + t·d, q - v0 - t·n0] = 0, a cubic in t whose real roots give the points.
func (s *triSurface) normalPoints(tri int, q [3]float64, found func([3]float64)) {
	tr := s.tris[tri]
	v0, n0 := s.verts[tr[0]], s.vnorms[tr[0]]
	a, c := sub(s.verts[tr[1]], v0), sub(s.verts[tr[2]], v0)
	b, d := sub(s.vnorms[tr[1]], n0), sub(s.vnorms[tr[2]], n0)
	e := sub(q, v0)
	ce, de, cn, dn := cross(c, e), cross(d, e), cross(c, n0), cross(d, n0)
	mid := sub(de, cn)
	// The cubic in τ = t/l, so that its coefficients are of one size whatever the mesh's scale.
	l := max(sqrt3(a), sqrt3(c), sqrt3(e))
	if l == 0 {
		return
	}
	k := [4]float64{dot(a, ce) / (l * l * l), (dot(a, mid) + dot(b, ce)) / (l * l), (dot(b, mid) - dot(a, dn)) / l, -dot(b, dn)}
	for _, tau := range cubicRoots(k) {
		t := tau * l
		x, y := add(a, scale3(b, t)), add(c, scale3(d, t))
		z := sub(e, scale3(n0, t))
		xy := cross(x, y)
		den := dot(xy, xy)
		if den <= 1e-24*dot(x, x)*dot(y, y) || den == 0 {
			continue
		}
		u, w := dot(cross(z, y), xy)/den, dot(cross(x, z), xy)/den
		const eps = 1e-6
		if u < -eps || w < -eps || u+w > 1+eps {
			continue
		}
		if r := sub(add(scale3(x, u), scale3(y, w)), z); sqrt3(r) > 1e-6*(sqrt3(z)+sqrt3(x)+sqrt3(y)) {
			continue
		}
		found(add(v0, add(scale3(a, u), scale3(c, w))))
	}
}

// cubicRoots returns the real roots of k[0] + k[1]·x + k[2]·x² + k[3]·x³, dropping leading coefficients too small beside the others to matter.
func cubicRoots(k [4]float64) []float64 {
	big := max(math.Abs(k[0]), math.Abs(k[1]), math.Abs(k[2]), math.Abs(k[3]))
	if big == 0 {
		return nil
	}
	deg := 3
	for deg > 0 && math.Abs(k[deg]) <= 1e-12*big {
		deg--
	}
	var roots []float64
	switch deg {
	case 0:
		return nil
	case 1:
		roots = []float64{-k[0] / k[1]}
	case 2:
		roots = quadraticRoots(k[2], k[1], k[0])
	default:
		// Depressed by x = y - p/3 into y³ + P·y + Q = 0, solved by Cardano's formula or, with three real roots, trigonometrically.
		p, q, r := k[2]/k[3], k[1]/k[3], k[0]/k[3]
		P := q - p*p/3
		Q := 2*p*p*p/27 - p*q/3 + r
		disc := Q*Q/4 + P*P*P/27
		shift := -p / 3
		switch {
		case disc > 0:
			sq := math.Sqrt(disc)
			roots = []float64{math.Cbrt(-Q/2+sq) + math.Cbrt(-Q/2-sq) + shift}
		case P == 0:
			roots = []float64{shift}
		default:
			m := 2 * math.Sqrt(-P/3)
			th := math.Acos(max(-1, min(1, 3*Q/(P*m)))) / 3
			for j := range 3 {
				roots = append(roots, m*math.Cos(th-2*math.Pi*float64(j)/3)+shift)
			}
		}
	}
	// A few Newton steps on the polynomial itself sharpen what cancellation in the formulas blurred.
	for i, x := range roots {
		for range 3 {
			f := ((k[3]*x+k[2])*x+k[1])*x + k[0]
			df := (3*k[3]*x+2*k[2])*x + k[1]
			if df == 0 {
				break
			}
			x -= f / df
		}
		roots[i] = x
	}
	return roots
}

// quadraticRoots returns the real roots of a·x² + b·x + c, a ≠ 0, without the cancellation of the textbook formula.
func quadraticRoots(a, b, c float64) []float64 {
	disc := b*b - 4*a*c
	if disc < 0 {
		return nil
	}
	h := -(b + math.Copysign(math.Sqrt(disc), b)) / 2
	if h == 0 {
		return []float64{0}
	}
	return []float64{h / a, c / h}
}

// addOpen records m's open edges, those of one face or of more than two, moved by at, which a target normal projection must keep its distance from.
func (s *triSurface) addOpen(m *blend.Mesh, at blend.Mat4) {
	faces := map[[2]int32]int{}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		for c := lo; c < hi; c++ {
			next := c + 1
			if next == hi {
				next = lo
			}
			v, w := m.CornerVerts[c], m.CornerVerts[next]
			faces[[2]int32{min(v, w), max(v, w)}]++
		}
	}
	var boxes [][2][3]float64
	for e, n := range faces {
		if n == 2 {
			continue
		}
		a, b := at.Point(f64(m.Positions[e[0]])), at.Point(f64(m.Positions[e[1]]))
		s.open = append(s.open, [2][3]float64{a, b})
		boxes = append(boxes, [2][3]float64{{min(a[0], b[0]), min(a[1], b[1]), min(a[2], b[2])}, {max(a[0], b[0]), max(a[1], b[1]), max(a[2], b[2])}})
	}
	s.otree = newBVH(boxes)
}

// openDistance returns p's distance to the nearest open edge, or a distance of at least limit when none lies nearer.
func (s *triSurface) openDistance(p [3]float64, limit float64) float64 {
	if s.otree == nil {
		return math.Inf(1)
	}
	best := math.Inf(1)
	s.otree.nearest(p, func(i int) float64 {
		e := s.open[i]
		ab := sub(e[1], e[0])
		t := 0.0
		if l := dot(ab, ab); l > 0 {
			t = max(0, min(1, dot(sub(p, e[0]), ab)/l))
		}
		best = min(best, dist(p, add(e[0], scale3(ab, t))))
		if best < limit {
			return 0
		}
		return best
	})
	return best
}
