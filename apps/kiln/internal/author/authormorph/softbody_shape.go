package authormorph

import "math"

// softBodyShapeGive is how far the shape a solid pulls back to follows the way it is stretched and sheared now, from 0, only turned with it, to 1, so that it squashes as a whole rather than at the skin alone.
const softBodyShapeGive = 0.5

// softBodyShape pulls one closed piece of a mesh toward its own shape at rest, turned and stretched as the piece is now, which is what the inside of a solid does for its skin (Müller et al., "Meshless Deformations Based on Shape Matching", 2005). Springs across the inside hold the volume of a body too, but each pulls at one point and crumples the skin.
//
// What is left of the difference to that shape spreads along the skin, as the inside passes it on: contact with the ground would otherwise run up the skin as ridges.
//
// Each step keeps the momentum and the angular momentum, or a body would spin up by itself in the air.
type softBodyShape struct {
	parts []int
	edges []softBodyEdge
	// off is how far each part is from the shape, and pass what it takes over from its neighbours.
	off, pass [][3]float64
	at        [][3]float64 // where each part is before the differences spread, from the centre
	rest      [][3]float64 // from the centre at rest, by part
	inv       [3][3]float64
	scale     float64 // makes the products of positions that rotation takes free of the unit of length
	// share is how far each solver step moves the piece to the shape.
	share float64
	turn  [4]float64 // the last rotation as a quaternion w, x, y, z, which the next starts from
}

// softBodyEdge joins two parts, of which each takes over share of the difference between them.
type softBodyEdge struct {
	a, b  int
	share float64
}

// softBodySpread is how many times per solver step the differences to the shape spread to the next particle.
const softBodySpread = 4

func newSoftBodyShape(rest [][3]float64, parts []int, tris [][3]int) *softBodyShape {
	n := len(parts)
	s := &softBodyShape{parts: parts, rest: make([][3]float64, n), off: make([][3]float64, n), pass: make([][3]float64, n), at: make([][3]float64, n), turn: [4]float64{1}}
	at := make(map[int]int, n)
	for k, i := range parts {
		at[i] = k
	}
	degree := make([]float64, n)
	seen := make(map[[2]int]bool, len(tris)*3/2)
	for _, t := range tris {
		for k := range 3 {
			a, b := at[t[k]], at[t[(k+1)%3]]
			if e := [2]int{min(a, b), max(a, b)}; !seen[e] {
				seen[e] = true
				s.edges = append(s.edges, softBodyEdge{a: a, b: b})
				degree[a]++
				degree[b]++
			}
		}
	}
	for i := range s.edges {
		e := &s.edges[i]
		e.share = 0.5 / max(degree[e.a], degree[e.b])
	}
	c := centreOf(rest, parts)
	var m [3][3]float64
	for k, i := range parts {
		for a := range 3 {
			s.rest[k][a] = rest[i][a] - c[a]
		}
		for a := range 3 {
			for b := range 3 {
				m[a][b] += s.rest[k][a] * s.rest[k][b]
			}
		}
	}
	s.inv, _ = inverse3(m)
	s.scale = 3 / (m[0][0] + m[1][1] + m[2][2])
	return s
}

// inverse3 returns the inverse of the symmetric matrix m, and false when it has next to none.
func inverse3(m [3][3]float64) (inv [3][3]float64, ok bool) {
	det := dot3(m[0], cross3(m[1], m[2]))
	for a := range 3 {
		n := cross3(m[(a+1)%3], m[(a+2)%3])
		for b := range 3 {
			inv[b][a] = n[b] / det
		}
	}
	size := m[0][0] + m[1][1] + m[2][2]
	return inv, det > 1e-12*size*size*size
}

func centreOf(pos [][3]float64, parts []int) [3]float64 {
	var c [3]float64
	for _, i := range parts {
		for a := range 3 {
			c[a] += pos[i][a]
		}
	}
	for a := range 3 {
		c[a] /= float64(len(parts))
	}
	return c
}

func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// rotation returns the rotation nearest to the matrix m, whose entries are about 1, turning the last one toward it (Müller et al., "A Robust Method to Extract the Rotational Part of Deformations", 2016). Unlike a polar decomposition it stays a rotation when the body is crushed flat or turned inside out.
func (s *softBodyShape) rotation(m [3][3]float64) [3][3]float64 {
	q := s.turn
	var r [3][3]float64
	for range 32 {
		w, x, y, z := q[0], q[1], q[2], q[3]
		r = [3][3]float64{
			{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
			{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
			{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
		}
		var axis [3]float64
		den := 1e-9
		for k := range 3 {
			rc, mc := [3]float64{r[0][k], r[1][k], r[2][k]}, [3]float64{m[0][k], m[1][k], m[2][k]}
			n := cross3(rc, mc)
			for a := range 3 {
				axis[a] += n[a]
			}
			den += math.Abs(dot3(rc, mc))
		}
		angle := math.Sqrt(dot3(axis, axis)) / den
		if angle < 1e-9 {
			break
		}
		sin, cos := math.Sincos(angle / 2)
		k := sin / (angle * den)
		a, b, c, d := cos, axis[0]*k, axis[1]*k, axis[2]*k
		q = [4]float64{a*w - b*x - c*y - d*z, a*x + b*w + c*z - d*y, a*y - b*z + c*w + d*x, a*z + b*y - c*x + d*w}
		l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
		for i := range q {
			q[i] /= l
		}
	}
	s.turn = q
	return r
}

// project moves each particle the piece's share of the way to where the shape has it, and spreads what is left. Particles of no invMass stay.
func (s *softBodyShape) project(pos [][3]float64, invMass []float64) {
	c := centreOf(pos, s.parts)
	var m [3][3]float64
	for k, i := range s.parts {
		for a := range 3 {
			d := pos[i][a] - c[a]
			for b := range 3 {
				m[a][b] += d * s.rest[k][b]
			}
		}
	}
	var lin [3][3]float64
	for a := range 3 {
		for b := range 3 {
			lin[a][b] = m[a][0]*s.inv[0][b] + m[a][1]*s.inv[1][b] + m[a][2]*s.inv[2][b]
		}
	}
	// The rotation that fits the particles best, rather than the one nearest to lin, leaves a pull without a turning moment.
	for a := range 3 {
		for b := range 3 {
			m[a][b] *= s.scale
		}
	}
	r := s.rotation(m)
	for a := range 3 {
		for b := range 3 {
			r[a][b] += (lin[a][b] - r[a][b]) * softBodyShapeGive
		}
	}
	for k, i := range s.parts {
		for a := range 3 {
			target := dot3(r[a], s.rest[k])
			s.off[k][a] = (pos[i][a] - c[a] - target) * (1 - s.share)
			s.at[k][a] = target + s.off[k][a]
		}
	}
	for range softBodySpread {
		clear(s.pass)
		for _, e := range s.edges {
			for a := range 3 {
				d := (s.off[e.b][a] - s.off[e.a][a]) * e.share
				s.pass[e.a][a] += d
				s.pass[e.b][a] -= d
			}
		}
		for k := range s.off {
			for a := range 3 {
				s.off[k][a] += s.pass[k][a]
			}
		}
	}
	w := s.spreadTurn(r)
	for k, i := range s.parts {
		if invMass[i] == 0 {
			continue
		}
		back := cross3(w, s.at[k])
		for a := range 3 {
			pos[i][a] = c[a] + dot3(r[a], s.rest[k]) + s.off[k][a] - back[a]
		}
	}
}

// spreadTurn returns the small rotation that spreading the differences to the shape r gave the piece, as an axis times an angle.
func (s *softBodyShape) spreadTurn(r [3][3]float64) [3]float64 {
	var moment [3]float64
	var inertia [3][3]float64
	for k, p := range s.at {
		var d [3]float64
		for a := range 3 {
			d[a] = dot3(r[a], s.rest[k]) + s.off[k][a] - p[a]
		}
		n, l := cross3(p, d), dot3(p, p)
		for a := range 3 {
			moment[a] += n[a]
			inertia[a][a] += l
			for b := range 3 {
				inertia[a][b] -= p[a] * p[b]
			}
		}
	}
	inv, ok := inverse3(inertia)
	if !ok {
		return [3]float64{}
	}
	return [3]float64{dot3(inv[0], moment), dot3(inv[1], moment), dot3(inv[2], moment)}
}
