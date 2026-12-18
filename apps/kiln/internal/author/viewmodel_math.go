package author

import "math"

// vmV is a point or direction in float64, and vmQ a unit quaternion (x, y, z, w), the viewmodel builder's working types.
type (
	vmV = [3]float64
	vmQ = [4]float64
)

// vmXf is a rigid transform: rotate by q, then translate by t.
type vmXf struct {
	t vmV
	q vmQ
}

var vmIdentity = vmXf{q: vmQ{0, 0, 0, 1}}

func vmAdd(a, b vmV) vmV             { return vmV{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func vmSub(a, b vmV) vmV             { return vmV{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func vmScale(a vmV, s float64) vmV   { return vmV{a[0] * s, a[1] * s, a[2] * s} }
func vmDot(a, b vmV) float64         { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func vmLen(a vmV) float64            { return math.Sqrt(vmDot(a, a)) }
func vmLerp(a, b vmV, t float64) vmV { return vmAdd(a, vmScale(vmSub(b, a), t)) }

func vmCross(a, b vmV) vmV {
	return vmV{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// vmNorm returns a scaled to unit length, or the zero vector when a has none.
func vmNorm(a vmV) vmV {
	l := vmLen(a)
	if l < 1e-12 {
		return vmV{}
	}
	return vmScale(a, 1/l)
}

// vmOrtho returns the part of p perpendicular to the unit vector d, normalized, or fallback when p lies along d.
func vmOrtho(p, d, fallback vmV) vmV {
	o := vmNorm(vmSub(p, vmScale(d, vmDot(p, d))))
	if o == (vmV{}) {
		return vmNorm(vmSub(fallback, vmScale(d, vmDot(fallback, d))))
	}
	return o
}

func vmQMul(a, b vmQ) vmQ {
	return vmQ{
		a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1],
		a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3],
		a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2],
	}
}

func vmQConj(q vmQ) vmQ { return vmQ{-q[0], -q[1], -q[2], q[3]} }

func vmQRot(q vmQ, v vmV) vmV {
	u := vmV{q[0], q[1], q[2]}
	t := vmScale(vmCross(u, v), 2)
	return vmAdd(vmAdd(v, vmScale(t, q[3])), vmCross(u, t))
}

func vmQAxis(axis vmV, rad float64) vmQ {
	a := vmNorm(axis)
	s := math.Sin(rad / 2)
	return vmQ{a[0] * s, a[1] * s, a[2] * s, math.Cos(rad / 2)}
}

// vmQFromTo is the shortest rotation taking direction a to direction b.
func vmQFromTo(a, b vmV) vmQ {
	a, b = vmNorm(a), vmNorm(b)
	d := vmDot(a, b)
	if d > 1-1e-12 {
		return vmIdentity.q
	}
	if d < -1+1e-12 {
		axis := vmCross(a, vmV{1, 0, 0})
		if vmLen(axis) < 1e-6 {
			axis = vmCross(a, vmV{0, 1, 0})
		}
		return vmQAxis(axis, math.Pi)
	}
	c := vmCross(a, b)
	return quatNormalize(vmQ{c[0], c[1], c[2], 1 + d})
}

// vmQBasis is the rotation whose +X, +Y and +Z axes are the orthonormal columns x, y and z.
func vmQBasis(x, y, z vmV) vmQ {
	return mat4ToQuat([16]float64{x[0], x[1], x[2], 0, y[0], y[1], y[2], 0, z[0], z[1], z[2], 0, 0, 0, 0, 1})
}

// vmQFrame is the rotation taking +X to the unit direction d and +Y to p made perpendicular to it.
func vmQFrame(d, p vmV) vmQ {
	y := vmOrtho(p, d, vmV{0, 1, 0})
	return vmQBasis(d, y, vmCross(d, y))
}

// vmEuler is the rotation by pitch about +X, then yaw about +Y, then roll about +Z, in radians, applied in that local order.
func vmEuler(pitch, yaw, roll float64) vmQ {
	return vmQMul(vmQMul(vmQAxis(vmV{1, 0, 0}, pitch), vmQAxis(vmV{0, 1, 0}, yaw)), vmQAxis(vmV{0, 0, 1}, roll))
}

func (a vmXf) mul(b vmXf) vmXf {
	return vmXf{t: vmAdd(a.t, vmQRot(a.q, b.t)), q: quatNormalize(vmQMul(a.q, b.q))}
}

func (a vmXf) inv() vmXf {
	qi := vmQConj(a.q)
	return vmXf{t: vmScale(vmQRot(qi, a.t), -1), q: qi}
}

func (a vmXf) point(p vmV) vmV { return vmAdd(a.t, vmQRot(a.q, p)) }

// vmXfFromMat drops the scale of the affine matrix m, keeping its translation and rotation.
func vmXfFromMat(m [16]float64) vmXf {
	return vmXf{t: vmV{m[12], m[13], m[14]}, q: mat4ToQuat(m)}
}

func (a vmXf) mat() [16]float64 { return mat4FromTRS(a.t, a.q, vmV{1, 1, 1}) }

func vmSmoothstep(x float64) float64 {
	x = math.Max(0, math.Min(1, x))
	return x * x * (3 - 2*x)
}
