package gnfunc

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The rotation nodes: conversions between rotations, Euler angles, axis angles and quaternions, rotating rotations and vectors, aligning a rotation's axis to a vector and building one from two axes; and the shader Vector Rotate node.

func rotationNodes() gn.Registry {
	return gn.Registry{
		"FunctionNodeAlignEulerToVector":    {Exec: alignEulerToVector},
		"FunctionNodeAlignRotationToVector": {Exec: alignRotationToVector},
		"FunctionNodeAxesToRotation":        {Exec: axesToRotation},
		"FunctionNodeAxisAngleToRotation":   {Exec: axisAngleToRotation},
		"FunctionNodeEulerToRotation":       {Exec: eulerToRotation},
		"FunctionNodeInvertRotation":        {Exec: invertRotation},
		"FunctionNodeQuaternionToRotation":  {Exec: quaternionToRotation},
		"FunctionNodeRotateEuler":           {Exec: rotateEuler},
		"FunctionNodeRotateRotation":        {Exec: rotateRotation},
		"FunctionNodeRotateVector":          {Exec: rotateVector},
		"FunctionNodeRotationToAxisAngle":   {Exec: rotationToAxisAngle},
		"FunctionNodeRotationToEuler":       {Exec: rotationToEuler},
		"FunctionNodeRotationToQuaternion":  {Exec: rotationToQuaternion},
		"ShaderNodeVectorRotate":            {Exec: vectorRotate},
	}
}

// quat is a quaternion (w, x, y, z) in float64 for the arithmetic.
type quat [4]float64

func q64(q gn.Quat) quat { return quat{float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])} }

func (q quat) q32() gn.Quat {
	return gn.Quat{float32(q[0]), float32(q[1]), float32(q[2]), float32(q[3])}
}

// mul is the rotation q after p.
func (q quat) mul(p quat) quat {
	return quat{
		q[0]*p[0] - q[1]*p[1] - q[2]*p[2] - q[3]*p[3],
		q[0]*p[1] + q[1]*p[0] + q[2]*p[3] - q[3]*p[2],
		q[0]*p[2] - q[1]*p[3] + q[2]*p[0] + q[3]*p[1],
		q[0]*p[3] + q[1]*p[2] - q[2]*p[1] + q[3]*p[0],
	}
}

func (q quat) normalized() quat {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l == 0 {
		return quat{1, 0, 0, 0}
	}
	return quat{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
}

func (q quat) conj() quat { return quat{q[0], -q[1], -q[2], -q[3]} }

// axisAngle is the rotation by angle about axis, the identity for a zero axis.
func axisAngle(axis [3]float64, angle float64) quat {
	l := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if l == 0 {
		return quat{1, 0, 0, 0}
	}
	s, c := math.Sincos(angle / 2)
	return quat{c, axis[0] / l * s, axis[1] / l * s, axis[2] / l * s}
}

// apply rotates v by unit quaternion q.
func (q quat) apply(v [3]float64) [3]float64 {
	r := gn.QuatToMat3(q.q32())
	return mat3Apply(r, v)
}

func mat3Apply(r [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		r[0][0]*v[0] + r[0][1]*v[1] + r[0][2]*v[2],
		r[1][0]*v[0] + r[1][1]*v[1] + r[1][2]*v[2],
		r[2][0]*v[0] + r[2][1]*v[1] + r[2][2]*v[2],
	}
}

func v64(v vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func v32(v [3]float64) vec3 { return vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])} }

func dot64(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross64(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func norm64(a [3]float64) ([3]float64, float64) {
	l := math.Sqrt(dot64(a, a))
	if l == 0 {
		return a, 0
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}, l
}

// slerp is the spherical interpolation from a to b by t along the shorter arc.
func slerp(a, b gn.Quat, t float32) gn.Quat {
	p, q := q64(a).normalized(), q64(b).normalized()
	d := p[0]*q[0] + p[1]*q[1] + p[2]*q[2] + p[3]*q[3]
	if d < 0 {
		d, q = -d, quat{-q[0], -q[1], -q[2], -q[3]}
	}
	tt := float64(t)
	var wa, wb float64
	if d > 1-1e-4 {
		wa, wb = 1-tt, tt
	} else {
		th := math.Acos(d)
		s := math.Sin(th)
		wa, wb = math.Sin((1-tt)*th)/s, math.Sin(tt*th)/s
	}
	return quat{wa*p[0] + wb*q[0], wa*p[1] + wb*q[1], wa*p[2] + wb*q[2], wa*p[3] + wb*q[3]}.q32()
}

func eulerQuat(e vec3) quat { return q64(gn.EulerToQuat(e)) }

func quatEuler(q quat) vec3 { return gn.QuatToEuler(q.normalized().q32()) }

// align turns rotation r so that its axis (0 X, 1 Y, 2 Z) points along v, by factor of the way: about the shortest arc for pivot 0, else about the rotation's own pivot axis pivot-1.
func align(r quat, axis, pivot int64, factor float64, v [3]float64) quat {
	r = r.normalized()
	nv, l := norm64(v)
	if l == 0 {
		return r
	}
	var local [3]float64
	local[axis] = 1
	old := r.apply(local)
	if pivot == 0 {
		ax, al := norm64(cross64(old, nv))
		if al == 0 {
			// Parallel: any axis perpendicular to the old one serves.
			ax, _ = norm64(cross64(old, [3]float64{1, 0, 0}))
			if ax == ([3]float64{}) {
				ax, _ = norm64(cross64(old, [3]float64{0, 1, 0}))
			}
		}
		return axisAngle(ax, unitAngle(old, nv)*factor).mul(r)
	}
	if pivot-1 == axis {
		return r
	}
	var pl [3]float64
	pl[pivot-1] = 1
	p := r.apply(pl)
	// A vector along the pivot projects to zero, which still turns the axis: by the angle unitAngle gives a zero vector, 60 degrees, as Blender does.
	po, _ := norm64(sub64(old, scale64(p, dot64(old, p))))
	pn, _ := norm64(sub64(nv, scale64(p, dot64(nv, p))))
	ang := unitAngle(po, pn)
	if dot64(cross64(po, pn), p) < 0 {
		ang = -ang
	}
	return axisAngle(p, ang*factor).mul(r)
}

// unitAngle is the angle between unit vectors a and b by the half chord, accurate near zero and a half turn.
func unitAngle(a, b [3]float64) float64 {
	if dot64(a, b) >= 0 {
		_, l := norm64(sub64(a, b))
		return 2 * math.Asin(min(1, l/2))
	}
	_, l := norm64([3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]})
	return math.Pi - 2*math.Asin(min(1, l/2))
}

func sub64(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func scale64(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

// alignAxes returns the axis and the pivot of an Align Rotation to Vector node, 0 to 2 and 0 to 3.
func alignAxes(x *gn.Exec) (axis, pivot int64, err error) {
	axis, pivot = x.Prop("custom1"), x.Prop("custom2")
	if axis < 0 || axis > 2 || pivot < 0 || pivot > 3 {
		return 0, 0, fmt.Errorf("it has the axis %d and the pivot %d, which Blender does not have", axis, pivot)
	}
	return axis, pivot, nil
}

func alignEulerToVector(x *gn.Exec) error {
	axis, pivot, err := alignAxes(x)
	if err != nil {
		return err
	}
	rot, err := x.Field("Rotation", gn.TVector)
	if err != nil {
		return err
	}
	fac, err := x.Field("Factor", gn.TFloat)
	if err != nil {
		return err
	}
	v, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), []*gn.Field{rot, fac, v}, gn.TVector, func(c *gn.Call, i int) {
		c.Out(0).SetVec(i, quatEuler(align(eulerQuat(c.Vec(0, i)), axis, pivot, float64(c.Float(1, i)), v64(c.Vec(2, i)))))
	}))
	return nil
}

func alignRotationToVector(x *gn.Exec) error {
	axis, pivot, err := alignAxes(x)
	if err != nil {
		return err
	}
	rot, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	fac, err := x.Field("Factor", gn.TFloat)
	if err != nil {
		return err
	}
	v, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), []*gn.Field{rot, fac, v}, gn.TRotation, func(c *gn.Call, i int) {
		c.Out(0).SetQuat(i, align(q64(c.Quat(0, i)), axis, pivot, float64(c.Float(1, i)), v64(c.Vec(2, i))).q32())
	}))
	return nil
}

// axesToRotation builds the rotation whose primary axis points along Primary Axis and whose secondary axis points as near Secondary Axis as it can.
func axesToRotation(x *gn.Exec) error {
	pa, sa := x.Prop("custom1"), x.Prop("custom2")
	if pa < 0 || pa > 2 || sa < 0 || sa > 2 {
		return fmt.Errorf("it has the primary axis %d and the secondary axis %d, which Blender does not have", pa, sa)
	}
	vs, err := ins(x, gn.TVector, "Primary Axis", "Secondary Axis")
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), vs, gn.TRotation, func(c *gn.Call, i int) {
		c.Out(0).SetQuat(i, axes(pa, sa, v64(c.Vec(0, i)), v64(c.Vec(1, i))))
	}))
	return nil
}

// axes falls back, for a secondary axis along the primary, to minus Z made perpendicular to the primary, or to Y when the primary is along Z, as Blender does.
func axes(pa, sa int64, p, s [3]float64) gn.Quat {
	if pa == sa {
		return gn.QuatIdentity
	}
	a, la := norm64(p)
	if la == 0 {
		return gn.QuatIdentity
	}
	perp := func(v [3]float64) ([3]float64, bool) {
		b, l := norm64(sub64(v, scale64(a, dot64(v, a))))
		return b, l > 1e-6*max(1, math.Sqrt(dot64(v, v)))
	}
	b, ok := perp(s)
	if !ok {
		if b, ok = perp([3]float64{0, 0, -1}); !ok {
			b = [3]float64{0, 1, 0}
		}
	}
	var cols [3][3]float64
	cols[pa], cols[sa] = a, b
	t := 3 - pa - sa
	if sa == (pa+1)%3 {
		cols[t] = cross64(a, b)
	} else {
		cols[t] = cross64(b, a)
	}
	var r [3][3]float64
	for col := range 3 {
		for row := range 3 {
			r[row][col] = cols[col][row]
		}
	}
	return gn.Mat3ToQuat(r)
}

func axisAngleToRotation(x *gn.Exec) error {
	ax, err := x.Field("Axis", gn.TVector)
	if err != nil {
		return err
	}
	ang, err := x.Field("Angle", gn.TFloat)
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), []*gn.Field{ax, ang}, gn.TRotation, func(c *gn.Call, i int) {
		c.Out(0).SetQuat(i, axisAngle(v64(c.Vec(0, i)), float64(c.Float(1, i))).q32())
	}))
	return nil
}

func eulerToRotation(x *gn.Exec) error {
	e, err := x.Field("Euler", gn.TVector)
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), []*gn.Field{e}, gn.TRotation, func(c *gn.Call, i int) {
		c.Out(0).SetQuat(i, gn.EulerToQuat(c.Vec(0, i)))
	}))
	return nil
}

func invertRotation(x *gn.Exec) error {
	r, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), []*gn.Field{r}, gn.TRotation, func(c *gn.Call, i int) {
		c.Out(0).SetQuat(i, q64(c.Quat(0, i)).conj().q32())
	}))
	return nil
}

func quaternionToRotation(x *gn.Exec) error {
	fs, err := ins(x, gn.TFloat, "W", "X", "Y", "Z")
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), fs, gn.TRotation, func(c *gn.Call, i int) {
		q := quat{float64(c.Float(0, i)), float64(c.Float(1, i)), float64(c.Float(2, i)), float64(c.Float(3, i))}
		c.Out(0).SetQuat(i, q.normalized().q32())
	}))
	return nil
}

// rotateEuler is the legacy Rotate Euler node: by Euler angles or an axis and angle, in the object's space (applied after the rotation) or the rotation's own (before).
func rotateEuler(x *gn.Exec) error {
	byAxisAngle, local := x.Prop("custom1") == 1, x.Prop("custom2") == 1
	keys := []string{"Rotation", "Rotate By", "Axis", "Angle"}
	types := []gn.Type{gn.TVector, gn.TVector, gn.TVector, gn.TFloat}
	fs := make([]*gn.Field, len(keys))
	for k, key := range keys {
		f, err := opt(x, key, types[k], gn.Zero(types[k]))
		if err != nil {
			return err
		}
		fs[k] = f
	}
	set(x, "Rotation", gn.Map(name(x), fs, gn.TVector, func(c *gn.Call, i int) {
		r := eulerQuat(c.Vec(0, i))
		by := eulerQuat(c.Vec(1, i))
		if byAxisAngle {
			by = axisAngle(v64(c.Vec(2, i)), float64(c.Float(3, i)))
		}
		if local {
			r = r.mul(by)
		} else {
			r = by.mul(r)
		}
		c.Out(0).SetVec(i, quatEuler(r))
	}))
	return nil
}

func rotateRotation(x *gn.Exec) error {
	local := x.Prop("custom1") == 1
	qs, err := ins(x, gn.TRotation, "Rotation", "Rotate By")
	if err != nil {
		return err
	}
	set(x, "Rotation", gn.Map(name(x), qs, gn.TRotation, func(c *gn.Call, i int) {
		r, by := q64(c.Quat(0, i)), q64(c.Quat(1, i))
		if local {
			r = r.mul(by)
		} else {
			r = by.mul(r)
		}
		c.Out(0).SetQuat(i, r.q32())
	}))
	return nil
}

func rotateVector(x *gn.Exec) error {
	v, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return err
	}
	r, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	set(x, "Vector", gn.Map(name(x), []*gn.Field{v, r}, gn.TVector, func(c *gn.Call, i int) {
		c.Out(0).SetVec(i, v32(q64(c.Quat(1, i)).normalized().apply(v64(c.Vec(0, i)))))
	}))
	return nil
}

func rotationToAxisAngle(x *gn.Exec) error {
	r, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{r}, []gn.Type{gn.TVector, gn.TFloat}, func(c *gn.Call, i int) {
		q := q64(c.Quat(0, i)).normalized()
		ang := 2 * math.Acos(max(-1, min(1, q[0])))
		s := math.Sin(ang / 2)
		axis := [3]float64{0, 1, 0}
		if math.Abs(s) > 1e-6 {
			axis = [3]float64{q[1] / s, q[2] / s, q[3] / s}
		}
		c.Out(0).SetVec(i, v32(axis))
		c.Out(1).SetFloat(i, float32(ang))
	})
	setAll(x, out, "Axis", "Angle")
	return nil
}

func rotationToEuler(x *gn.Exec) error {
	r, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	set(x, "Euler", gn.Map(name(x), []*gn.Field{r}, gn.TVector, func(c *gn.Call, i int) {
		c.Out(0).SetVec(i, quatEuler(q64(c.Quat(0, i))))
	}))
	return nil
}

func rotationToQuaternion(x *gn.Exec) error {
	r, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{r}, []gn.Type{gn.TFloat, gn.TFloat, gn.TFloat, gn.TFloat}, func(c *gn.Call, i int) {
		q := c.Quat(0, i)
		for k := range 4 {
			c.Out(k).SetFloat(i, q[k])
		}
	})
	setAll(x, out, "W", "X", "Y", "Z")
	return nil
}

// Vector Rotate types (custom1).
const (
	vrotAxisAngle = iota
	vrotX
	vrotY
	vrotZ
	vrotEuler
)

// vectorRotate turns Vector about Center, by an angle about an axis or by Euler angles, the other way with Invert (custom2).
func vectorRotate(x *gn.Exec) error {
	typ, invert := x.Prop("custom1"), x.Prop("custom2") != 0
	vs, err := ins(x, gn.TVector, "Vector", "Center", "Axis", "Rotation")
	if err != nil {
		return err
	}
	ang, err := x.Field("Angle", gn.TFloat)
	if err != nil {
		return err
	}
	set(x, "Vector", gn.Map(name(x), append(vs, ang), gn.TVector, func(c *gn.Call, i int) {
		p, center := c.Vec(0, i), c.Vec(1, i)
		d := sub(p, center)
		if typ == vrotEuler {
			r := eulerRows(c.Vec(3, i))
			if invert {
				c.Out(0).SetVec(i, add(add(add(scale(r[0], d.X), scale(r[1], d.Y)), scale(r[2], d.Z)), center))
				return
			}
			c.Out(0).SetVec(i, add(vec3{X: dot(r[0], d), Y: dot(r[1], d), Z: dot(r[2], d)}, center))
			return
		}
		var ax vec3
		switch typ {
		case vrotX:
			ax = vec3{X: 1}
		case vrotY:
			ax = vec3{Y: 1}
		case vrotZ:
			ax = vec3{Z: 1}
		default:
			ax = c.Vec(2, i)
		}
		a := c.Float(4, i)
		if invert {
			a = -a
		}
		l := length(ax)
		if l == 0 {
			c.Out(0).SetVec(i, p)
			return
		}
		c.Out(0).SetVec(i, add(rotateAround(d, scale(ax, 1/l), a), center))
	}))
	return nil
}

// eulerRows is the rotation matrix of XYZ Euler angles e, by rows.
func eulerRows(e vec3) [3]vec3 {
	sx, cx := math.Sincos(float64(e.X))
	sy, cy := math.Sincos(float64(e.Y))
	sz, cz := math.Sincos(float64(e.Z))
	return [3]vec3{
		{X: float32(cy * cz), Y: float32(sy*sx*cz - cx*sz), Z: float32(sy*cx*cz + sx*sz)},
		{X: float32(cy * sz), Y: float32(sy*sx*sz + cx*cz), Z: float32(sy*cx*sz - sx*cz)},
		{X: float32(-sy), Y: float32(cy * sx), Z: float32(cy * cx)},
	}
}

// rotateAround turns p by angle radians about unit axis.
func rotateAround(p, axis vec3, angle float32) vec3 {
	s64, c64 := math.Sincos(float64(angle))
	s, c := float32(s64), float32(c64)
	t := 1 - c
	return vec3{
		X: (c+t*axis.X*axis.X)*p.X + (t*axis.X*axis.Y-axis.Z*s)*p.Y + (t*axis.X*axis.Z+axis.Y*s)*p.Z,
		Y: (t*axis.X*axis.Y+axis.Z*s)*p.X + (c+t*axis.Y*axis.Y)*p.Y + (t*axis.Y*axis.Z-axis.X*s)*p.Z,
		Z: (t*axis.X*axis.Z-axis.Y*s)*p.X + (t*axis.Y*axis.Z+axis.X*s)*p.Y + (c+t*axis.Z*axis.Z)*p.Z,
	}
}
