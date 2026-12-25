package blendconstraint

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Matrices are blend.Mat4: column-major, element (row i, column c) at c*4+i, columns the X, Y and Z axes and the location, in Blender's Z-up frame. Rotations follow Blender's conventions as its Python API (mathutils) gives them: an Euler order names the axes in the order they turn, so XYZ is Rz·Ry·Rx.

type mat3 [9]float64 // column-major like Mat4

type vec3 [3]float64

func (a vec3) add(b vec3) vec3             { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3             { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) scale(s float64) vec3        { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func (a vec3) dot(b vec3) float64          { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) length() float64             { return math.Sqrt(a.dot(a)) }
func (a vec3) absSum() float64             { return math.Abs(a[0]) + math.Abs(a[1]) + math.Abs(a[2]) }
func (a vec3) lerp(b vec3, t float64) vec3 { return a.add(b.sub(a).scale(t)) }
func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a vec3) normalized() vec3 {
	if l := a.length(); l > 0 {
		return a.scale(1 / l)
	}
	return a
}

func identity() blend.Mat4 { return blend.Identity() }

func translation(m blend.Mat4) vec3 { return vec3{m[12], m[13], m[14]} }

func setTranslation(m *blend.Mat4, v vec3) { m[12], m[13], m[14] = v[0], v[1], v[2] }

func column(m blend.Mat4, c int) vec3 { return vec3{m[c*4], m[c*4+1], m[c*4+2]} }

func setColumn(m *blend.Mat4, c int, v vec3) { m[c*4], m[c*4+1], m[c*4+2] = v[0], v[1], v[2] }

func translate(v vec3) blend.Mat4 {
	m := identity()
	setTranslation(&m, v)
	return m
}

func mul(a, b blend.Mat4) blend.Mat4 { return a.Mul(b) }

// transformPoint is m times the point p.
func transformPoint(m blend.Mat4, p vec3) vec3 {
	return vec3{m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12], m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13], m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14]}
}

// transformDir is m's 3x3 part times v.
func transformDir(m blend.Mat4, v vec3) vec3 {
	return vec3{m[0]*v[0] + m[4]*v[1] + m[8]*v[2], m[1]*v[0] + m[5]*v[1] + m[9]*v[2], m[2]*v[0] + m[6]*v[1] + m[10]*v[2]}
}

// invert returns m's inverse, or the identity when m is singular.
func invert(m blend.Mat4) blend.Mat4 {
	if inv, ok := m.Inverse(); ok {
		return inv
	}
	return identity()
}

func to3(m blend.Mat4) mat3 {
	return mat3{m[0], m[1], m[2], m[4], m[5], m[6], m[8], m[9], m[10]}
}

func (r mat3) col(c int) vec3 { return vec3{r[c*3], r[c*3+1], r[c*3+2]} }

func (r *mat3) setCol(c int, v vec3) { r[c*3], r[c*3+1], r[c*3+2] = v[0], v[1], v[2] }

func (a mat3) mul(b mat3) mat3 {
	var out mat3
	for c := range 3 {
		for i := range 3 {
			out[c*3+i] = a[i]*b[c*3] + a[3+i]*b[c*3+1] + a[6+i]*b[c*3+2]
		}
	}
	return out
}

func (r mat3) apply(v vec3) vec3 {
	return vec3{r[0]*v[0] + r[3]*v[1] + r[6]*v[2], r[1]*v[0] + r[4]*v[1] + r[7]*v[2], r[2]*v[0] + r[5]*v[1] + r[8]*v[2]}
}

func (r mat3) transpose() mat3 {
	return mat3{r[0], r[3], r[6], r[1], r[4], r[7], r[2], r[5], r[8]}
}

func (r mat3) det() float64 {
	return r[0]*(r[4]*r[8]-r[5]*r[7]) - r[3]*(r[1]*r[8]-r[2]*r[7]) + r[6]*(r[1]*r[5]-r[2]*r[4])
}

func ident3() mat3 { return mat3{0: 1, 4: 1, 8: 1} }

// compose makes the matrix of location loc, rotation r and per-axis scale s.
func compose(loc vec3, r mat3, s vec3) blend.Mat4 {
	var m blend.Mat4
	for c := range 3 {
		setColumn(&m, c, r.col(c).scale(s[c]))
	}
	setTranslation(&m, loc)
	m[15] = 1
	return m
}

// fromMat3 is the matrix of r with location loc.
func fromMat3(r mat3, loc vec3) blend.Mat4 { return compose(loc, r, vec3{1, 1, 1}) }

// size is the length of each of m's axes, all negated when m mirrors, as Blender's matrix decomposition gives the scale.
func size(m blend.Mat4) vec3 {
	s := vec3{column(m, 0).length(), column(m, 1).length(), column(m, 2).length()}
	if to3(m).det() < 0 {
		s = s.scale(-1)
	}
	return s
}

// axisLengths is the length of each of m's axes, unsigned.
func axisLengths(m blend.Mat4) vec3 {
	return vec3{column(m, 0).length(), column(m, 1).length(), column(m, 2).length()}
}

// normalized3 is m's 3x3 part with each axis made unit length, mirrored back when m mirrors, its rotation as Blender reads it from a matrix that may also scale and shear.
func normalized3(m blend.Mat4) mat3 {
	r := to3(m)
	neg := r.det() < 0
	for c := range 3 {
		v := r.col(c).normalized()
		if neg {
			v = v.scale(-1)
		}
		r.setCol(c, v)
	}
	return r
}

// decompose splits m into location, rotation (orthonormalized as a quaternion would give it) and scale.
func decompose(m blend.Mat4) (vec3, mat3, vec3) {
	return translation(m), quatMat(matQuat(normalized3(m))), size(m)
}

// ---- quaternions (w, x, y, z) ----

type quat [4]float64

func (q quat) normalized() quat {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l == 0 {
		return quat{1}
	}
	return quat{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
}

func (a quat) mul(b quat) quat {
	return quat{
		a[0]*b[0] - a[1]*b[1] - a[2]*b[2] - a[3]*b[3],
		a[0]*b[1] + a[1]*b[0] + a[2]*b[3] - a[3]*b[2],
		a[0]*b[2] - a[1]*b[3] + a[2]*b[0] + a[3]*b[1],
		a[0]*b[3] + a[1]*b[2] - a[2]*b[1] + a[3]*b[0],
	}
}

func (q quat) dot(b quat) float64 { return q[0]*b[0] + q[1]*b[1] + q[2]*b[2] + q[3]*b[3] }

// matQuat is the quaternion of the orthonormal rotation r.
func matQuat(r mat3) quat {
	m := func(i, c int) float64 { return r[c*3+i] }
	tr := m(0, 0) + m(1, 1) + m(2, 2)
	var q quat
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = quat{0.25 * s, (m(2, 1) - m(1, 2)) / s, (m(0, 2) - m(2, 0)) / s, (m(1, 0) - m(0, 1)) / s}
	case m(0, 0) > m(1, 1) && m(0, 0) > m(2, 2):
		s := 2 * math.Sqrt(1+m(0, 0)-m(1, 1)-m(2, 2))
		q = quat{(m(2, 1) - m(1, 2)) / s, 0.25 * s, (m(0, 1) + m(1, 0)) / s, (m(0, 2) + m(2, 0)) / s}
	case m(1, 1) > m(2, 2):
		s := 2 * math.Sqrt(1+m(1, 1)-m(0, 0)-m(2, 2))
		q = quat{(m(0, 2) - m(2, 0)) / s, (m(0, 1) + m(1, 0)) / s, 0.25 * s, (m(1, 2) + m(2, 1)) / s}
	default:
		s := 2 * math.Sqrt(1+m(2, 2)-m(0, 0)-m(1, 1))
		q = quat{(m(1, 0) - m(0, 1)) / s, (m(0, 2) + m(2, 0)) / s, (m(1, 2) + m(2, 1)) / s, 0.25 * s}
	}
	if q[0] < 0 {
		q = quat{-q[0], -q[1], -q[2], -q[3]}
	}
	return q.normalized()
}

// quatMat is the rotation matrix of the unit quaternion q.
func quatMat(q quat) mat3 {
	w, x, y, z := q[0], q[1], q[2], q[3]
	return mat3{
		1 - 2*(y*y+z*z), 2 * (x*y + w*z), 2 * (x*z - w*y),
		2 * (x*y - w*z), 1 - 2*(x*x+z*z), 2 * (y*z + w*x),
		2 * (x*z + w*y), 2 * (y*z - w*x), 1 - 2*(x*x+y*y),
	}
}

// slerp interpolates unit quaternions a to b by t along the shorter arc.
func slerp(a, b quat, t float64) quat {
	d := a.dot(b)
	if d < 0 {
		b, d = quat{-b[0], -b[1], -b[2], -b[3]}, -d
	}
	if d > 0.9995 {
		return quat{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t, a[3] + (b[3]-a[3])*t}.normalized()
	}
	th := math.Acos(d)
	sa, sb := math.Sin((1-t)*th)/math.Sin(th), math.Sin(t*th)/math.Sin(th)
	return quat{a[0]*sa + b[0]*sb, a[1]*sa + b[1]*sb, a[2]*sa + b[2]*sb, a[3]*sa + b[3]*sb}
}

// axisAngle is the rotation by angle about the unit axis.
func axisAngle(axis vec3, angle float64) mat3 {
	s, c := math.Sincos(angle / 2)
	return quatMat(quat{c, axis[0] * s, axis[1] * s, axis[2] * s})
}

// rotationBetween is the shortest rotation taking unit vector a to unit vector b.
func rotationBetween(a, b vec3) mat3 {
	d := a.dot(b)
	axis := a.cross(b)
	l := axis.length()
	if l < 1e-12 {
		if d > 0 {
			return ident3()
		}
		// Opposite: turn half way about any axis normal to a.
		p := vec3{1, 0, 0}
		if math.Abs(a[0]) > 0.9 {
			p = vec3{0, 1, 0}
		}
		return axisAngle(a.cross(p).normalized(), math.Pi)
	}
	return axisAngle(axis.scale(1/l), math.Atan2(l, d))
}

// ---- Euler angles ----

// eulerAxes gives, for Blender's Euler orders 1 to 6 (XYZ, XZY, YXZ, YZX, ZXY, ZYX), the axes in the order they turn.
var eulerAxes = [7][3]int{1: {0, 1, 2}, 2: {0, 2, 1}, 3: {1, 0, 2}, 4: {1, 2, 0}, 5: {2, 0, 1}, 6: {2, 1, 0}}

func axisRot(axis int, a float64) mat3 {
	s, c := math.Sincos(a)
	switch axis {
	case 0:
		return mat3{1, 0, 0, 0, c, s, 0, -s, c}
	case 1:
		return mat3{c, 0, -s, 0, 1, 0, s, 0, c}
	}
	return mat3{c, s, 0, -s, c, 0, 0, 0, 1}
}

// eulerMat is the rotation of Euler angles e (indexed by axis, X Y Z) turning in order.
func eulerMat(e vec3, order int) mat3 {
	if order < 1 || order > 6 {
		order = 1
	}
	ax := eulerAxes[order]
	r := ident3()
	for _, a := range ax {
		r = axisRot(a, e[a]).mul(r)
	}
	return r
}

// matEuler returns the Euler angles (indexed by axis) of the rotation r in order, of the two sets that make it the one whose angles are smaller in sum.
func matEuler(r mat3, order int) vec3 {
	e1, e2 := matEulers(r, order)
	if e1.absSum() > e2.absSum() {
		return e2
	}
	return e1
}

// matEulerNear returns the Euler angles of the rotation r in order nearest old: both sets that make it moved by whole turns to old's angles (compatibleEuler), of which it takes the one whose angles differ from old's less in sum, as mathutils' to_euler does given a compatible Euler.
func matEulerNear(r mat3, order int, old vec3) vec3 {
	e1, e2 := matEulers(r, order)
	e1, e2 = compatibleEuler(e1, old), compatibleEuler(e2, old)
	if e1.sub(old).absSum() > e2.sub(old).absSum() {
		return e2
	}
	return e1
}

// matEulers returns the two sets of Euler angles (indexed by axis) within a turn that make the rotation r in order, the same one twice where the middle angle leaves only their sum or difference fixed.
func matEulers(r mat3, order int) (e1, e2 vec3) {
	if order < 1 || order > 6 {
		order = 1
	}
	ax := eulerAxes[order]
	i, j, k := ax[0], ax[1], ax[2]
	// parity: whether (i, j, k) is an odd permutation of (0, 1, 2).
	odd := (j-i+3)%3 != 1
	m := func(row, col int) float64 { return r[col*3+row] }
	sgn := 1.0
	if odd {
		sgn = -1
	}
	cy := math.Hypot(m(i, i), m(j, i))
	if cy > 1e-12 {
		e1[i] = math.Atan2(sgn*m(k, j), m(k, k))
		e1[j] = math.Atan2(-sgn*m(k, i), cy)
		e1[k] = math.Atan2(sgn*m(j, i), m(i, i))
		e2[i] = math.Atan2(-sgn*m(k, j), -m(k, k))
		e2[j] = math.Atan2(-sgn*m(k, i), -cy)
		e2[k] = math.Atan2(-sgn*m(j, i), -m(i, i))
	} else {
		e1[i] = math.Atan2(-sgn*m(j, k), m(j, j))
		e1[j] = math.Atan2(-sgn*m(k, i), cy)
		e2 = e1
	}
	return e1, e2
}

// compatibleEuler moves each angle of e by whole turns to lie within half a turn of old's, as Blender keeps Euler angles continuous.
func compatibleEuler(e, old vec3) vec3 {
	for a := range 3 {
		d := e[a] - old[a]
		if d > math.Pi || d < -math.Pi {
			e[a] -= math.Round(d/(2*math.Pi)) * 2 * math.Pi
		}
	}
	return e
}

// interpolate blends a toward b by t: locations linearly, and each 3x3 part split by polar decomposition into a rotation, blended along the shorter arc, and a symmetric stretch, blended linearly, so shear blends as well.
func interpolate(a, b blend.Mat4, t float64) blend.Mat4 {
	if t >= 1 {
		return b
	}
	if t <= 0 {
		return a
	}
	return blendMat(a, b, t)
}

// blendMat is interpolate without its clamp, so a t outside 0 to 1 carries the blend on past a or b.
func blendMat(a, b blend.Mat4, t float64) blend.Mat4 {
	ra, pa := polar(to3(a))
	rb, pb := polar(to3(b))
	qa, qb := matQuat(ra), matQuat(rb)
	q := slerp(qa, qb, t)
	if t < 0 || t > 1 {
		// Carried past a or b, the near-linear blend slerp takes for close rotations would drift, so the arc is followed exactly.
		if qa.dot(qb) < 0 {
			qb = quat{-qb[0], -qb[1], -qb[2], -qb[3]}
		}
		if th := math.Acos(min(qa.dot(qb), 1)); th > 1e-12 {
			sa, sb := math.Sin((1-t)*th)/math.Sin(th), math.Sin(t*th)/math.Sin(th)
			q = quat{qa[0]*sa + qb[0]*sb, qa[1]*sa + qb[1]*sb, qa[2]*sa + qb[2]*sb, qa[3]*sa + qb[3]*sb}
		}
	}
	r := quatMat(q)
	var p mat3
	for i := range p {
		p[i] = pa[i] + (pb[i]-pa[i])*t
	}
	return fromMat3(r.mul(p), translation(a).lerp(translation(b), t))
}

// polar splits m into a rotation r and a symmetric stretch p with m = r·p; a mirroring m gives r its mirror.
func polar(m mat3) (mat3, mat3) {
	r := m
	for range 100 {
		it := inverse3(r).transpose()
		var n mat3
		d := 0.0
		for i := range n {
			n[i] = 0.5 * (r[i] + it[i])
			d = max(d, math.Abs(n[i]-r[i]))
		}
		r = n
		if d < 1e-14 {
			break
		}
	}
	if r.det() < 0 {
		for i := range r {
			r[i] = -r[i]
		}
	}
	return r, r.transpose().mul(m)
}

func inverse3(m mat3) mat3 {
	d := m.det()
	if d == 0 {
		return ident3()
	}
	a := func(row, col int) float64 { return m[col*3+row] }
	var out mat3
	for row := range 3 {
		for col := range 3 {
			r0, r1 := (col+1)%3, (col+2)%3
			c0, c1 := (row+1)%3, (row+2)%3
			// Inverse element (row, col) is the cofactor of (col, row) over the determinant.
			out[col*3+row] = (a(r0, c0)*a(r1, c1) - a(r0, c1)*a(r1, c0)) / d
		}
	}
	return out
}
