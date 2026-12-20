// Package physprop gives `kiln physprop` its runtime physics properties: each body's mass, centre of mass and inertia tensor integrated over its closed triangles (or the convex hull of open ones), the hinge, slider and fixed joints that hold doors, lids, drawbridges and signs to their frames, and the KHR_physics_rigid_bodies glTF extension and Unity, Unreal, Godot and NSGo Game files that carry them into an engine.
package physprop

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
)

// moments are the mass integrals of a solid about the world origin: mass, the first moments and the second moments xx, yy, zz, xy, yz and zx, each weighted by density. Parts add by adding their moments.
type moments struct {
	m      float64
	first  [3]float64
	second [6]float64
}

func (a *moments) add(b moments) {
	a.m += b.m
	for i := range a.first {
		a.first[i] += b.first[i]
	}
	for i := range a.second {
		a.second[i] += b.second[i]
	}
}

// solidMoments integrates a closed, outward-wound triangle mesh of uniform density by the divergence theorem, as Eberly's "Polyhedral Mass Properties (Revisited)" does. It works about ref, a point near the mesh, so far-off models keep their precision, and returns the moments about the origin and the signed volume, negative when the triangles wind inward.
func solidMoments(tris [][3]cadcore.Vec3, density float64, ref cadcore.Vec3) (moments, float64) {
	var in [10]float64
	sub := func(w0, w1, w2 float64) (f1, f2, f3, g0, g1, g2 float64) {
		t0 := w0 + w1
		f1 = t0 + w2
		t1 := w0 * w0
		t2 := t1 + w1*t0
		f2 = t2 + w2*f1
		f3 = w0*t1 + w1*t2 + w2*f2
		g0 = f2 + w0*(f1+w0)
		g1 = f2 + w1*(f1+w1)
		g2 = f2 + w2*(f1+w2)
		return
	}
	for _, t := range tris {
		p0, p1, p2 := t[0].Sub(ref), t[1].Sub(ref), t[2].Sub(ref)
		a1, b1, c1 := p1.X-p0.X, p1.Y-p0.Y, p1.Z-p0.Z
		a2, b2, c2 := p2.X-p0.X, p2.Y-p0.Y, p2.Z-p0.Z
		d0, d1, d2 := b1*c2-b2*c1, a2*c1-a1*c2, a1*b2-a2*b1
		f1x, f2x, f3x, g0x, g1x, g2x := sub(p0.X, p1.X, p2.X)
		_, f2y, f3y, g0y, g1y, g2y := sub(p0.Y, p1.Y, p2.Y)
		_, f2z, f3z, g0z, g1z, g2z := sub(p0.Z, p1.Z, p2.Z)
		in[0] += d0 * f1x
		in[1] += d0 * f2x
		in[2] += d1 * f2y
		in[3] += d2 * f2z
		in[4] += d0 * f3x
		in[5] += d1 * f3y
		in[6] += d2 * f3z
		in[7] += d0 * (p0.Y*g0x + p1.Y*g1x + p2.Y*g2x)
		in[8] += d1 * (p0.Z*g0y + p1.Z*g1y + p2.Z*g2y)
		in[9] += d2 * (p0.X*g0z + p1.X*g1z + p2.X*g2z)
	}
	for i, k := range [10]float64{6, 24, 24, 24, 60, 60, 60, 120, 120, 120} {
		in[i] /= k
	}
	vol := in[0]
	// About ref: V, ∫x, ∫y, ∫z, ∫x², ∫y², ∫z², ∫xy, ∫yz, ∫zx. Shift each to the origin, x = x' + r.
	r := [3]float64{ref.X, ref.Y, ref.Z}
	f := [3]float64{in[1], in[2], in[3]}
	sq := [3]float64{in[4], in[5], in[6]}
	mixed := [3]float64{in[7], in[8], in[9]} // xy, yz, zx
	var mo moments
	mo.m = density * vol
	for i := range 3 {
		mo.first[i] = density * (f[i] + r[i]*vol)
		mo.second[i] = density * (sq[i] + 2*r[i]*f[i] + r[i]*r[i]*vol)
	}
	for k, ij := range [3][2]int{{0, 1}, {1, 2}, {2, 0}} {
		i, j := ij[0], ij[1]
		mo.second[3+k] = density * (mixed[k] + r[i]*f[j] + r[j]*f[i] + r[i]*r[j]*vol)
	}
	return mo, vol
}

// central returns the centre of mass and the inertia tensor about it from the moments, in kg·m².
func (mo moments) central() (com cadcore.Vec3, inertia [3][3]float64) {
	if mo.m == 0 {
		return com, inertia
	}
	c := [3]float64{mo.first[0] / mo.m, mo.first[1] / mo.m, mo.first[2] / mo.m}
	// Second moments about the centre: ∫x² - m cx², ∫xy - m cx cy.
	xx := mo.second[0] - mo.m*c[0]*c[0]
	yy := mo.second[1] - mo.m*c[1]*c[1]
	zz := mo.second[2] - mo.m*c[2]*c[2]
	xy := mo.second[3] - mo.m*c[0]*c[1]
	yz := mo.second[4] - mo.m*c[1]*c[2]
	zx := mo.second[5] - mo.m*c[2]*c[0]
	inertia = [3][3]float64{
		{yy + zz, -xy, -zx},
		{-xy, xx + zz, -yz},
		{-zx, -yz, xx + yy},
	}
	return cadcore.Vec3{X: c[0], Y: c[1], Z: c[2]}, inertia
}

// isClosed reports whether every edge of tris, its corners welded where their coordinates are equal, joins exactly two triangles running it in opposite directions: a watertight, consistently wound surface the divergence theorem integrates exactly. Triangles of zero area are left out.
func isClosed(tris [][3]cadcore.Vec3) bool {
	if len(tris) < 4 {
		return false
	}
	ids := map[cadcore.Vec3]int{}
	id := func(v cadcore.Vec3) int {
		if i, ok := ids[v]; ok {
			return i
		}
		ids[v] = len(ids)
		return len(ids) - 1
	}
	edges := map[[2]int]int{}
	for _, t := range tris {
		if t[1].Sub(t[0]).Cross(t[2].Sub(t[0])).LenSq() == 0 {
			continue
		}
		c := [3]int{id(t[0]), id(t[1]), id(t[2])}
		for k := range 3 {
			edges[[2]int{c[k], c[(k+1)%3]}]++
		}
	}
	if len(edges) == 0 {
		return false
	}
	for e, n := range edges {
		if n != 1 || edges[[2]int{e[1], e[0]}] != 1 {
			return false
		}
	}
	return true
}

// principal diagonalises the symmetric tensor t by cyclic Jacobi rotations: t = R diag(d) Rᵀ with R a right-handed rotation whose columns are the principal axes. Off-diagonal terms below 1e-12 of the trace count as zero, so an axis-aligned tensor keeps the identity and its own order.
func principal(t [3][3]float64) (d [3]float64, r [3][3]float64) {
	a := t
	r = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	eps := 1e-12 * (math.Abs(a[0][0]) + math.Abs(a[1][1]) + math.Abs(a[2][2]))
	for range 64 {
		off := math.Abs(a[0][1]) + math.Abs(a[0][2]) + math.Abs(a[1][2])
		if off <= eps {
			break
		}
		for _, pq := range [3][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if math.Abs(a[p][q]) <= eps/3 {
				continue
			}
			theta := (a[q][q] - a[p][p]) / (2 * a[p][q])
			tn := math.Copysign(1, theta) / (math.Abs(theta) + math.Sqrt(theta*theta+1))
			c := 1 / math.Sqrt(tn*tn+1)
			s := tn * c
			for k := range 3 {
				akp, akq := a[k][p], a[k][q]
				a[k][p], a[k][q] = c*akp-s*akq, s*akp+c*akq
			}
			for k := range 3 {
				apk, aqk := a[p][k], a[q][k]
				a[p][k], a[q][k] = c*apk-s*aqk, s*apk+c*aqk
			}
			for k := range 3 {
				rkp, rkq := r[k][p], r[k][q]
				r[k][p], r[k][q] = c*rkp-s*rkq, s*rkp+c*rkq
			}
		}
	}
	d = [3]float64{a[0][0], a[1][1], a[2][2]}
	if det3(r) < 0 {
		for k := range 3 {
			r[k][2] = -r[k][2]
		}
	}
	return d, r
}

func det3(m [3][3]float64) float64 {
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
}

// matQuat returns the unit quaternion x, y, z, w of the rotation matrix m, with w >= 0.
func matQuat(m [3][3]float64) [4]float64 {
	var q [4]float64
	tr := m[0][0] + m[1][1] + m[2][2]
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = [4]float64{(m[2][1] - m[1][2]) / s, (m[0][2] - m[2][0]) / s, (m[1][0] - m[0][1]) / s, s / 4}
	case m[0][0] > m[1][1] && m[0][0] > m[2][2]:
		s := 2 * math.Sqrt(1+m[0][0]-m[1][1]-m[2][2])
		q = [4]float64{s / 4, (m[0][1] + m[1][0]) / s, (m[0][2] + m[2][0]) / s, (m[2][1] - m[1][2]) / s}
	case m[1][1] > m[2][2]:
		s := 2 * math.Sqrt(1+m[1][1]-m[0][0]-m[2][2])
		q = [4]float64{(m[0][1] + m[1][0]) / s, s / 4, (m[1][2] + m[2][1]) / s, (m[0][2] - m[2][0]) / s}
	default:
		s := 2 * math.Sqrt(1+m[2][2]-m[0][0]-m[1][1])
		q = [4]float64{(m[0][2] + m[2][0]) / s, (m[1][2] + m[2][1]) / s, s / 4, (m[1][0] - m[0][1]) / s}
	}
	if q[3] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// quatMat returns the rotation matrix of the unit quaternion x, y, z, w.
func quatMat(q [4]float64) [3][3]float64 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w)},
		{2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w)},
		{2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y)},
	}
}

func mulMat(a, b [3][3]float64) [3][3]float64 {
	var c [3][3]float64
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				c[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return c
}

func transpose(a [3][3]float64) [3][3]float64 {
	var t [3][3]float64
	for i := range 3 {
		for j := range 3 {
			t[i][j] = a[j][i]
		}
	}
	return t
}

func mulVec(m [3][3]float64, v cadcore.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{
		X: m[0][0]*v.X + m[0][1]*v.Y + m[0][2]*v.Z,
		Y: m[1][0]*v.X + m[1][1]*v.Y + m[1][2]*v.Z,
		Z: m[2][0]*v.X + m[2][1]*v.Y + m[2][2]*v.Z,
	}
}
