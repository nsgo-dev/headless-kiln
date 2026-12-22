package blendshader

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
)

// vec is one socket value: a float in X, a vector, or a colour's RGB (Cycles carries no alpha on colour links).
type vec = blendfunc.Vec3

// sockType is a socket's data type, numbered as Blender stores it (eNodeSocketDatatype).
type sockType int8

const (
	sockFloat    sockType = 0
	sockVector   sockType = 1
	sockColor    sockType = 2
	sockShader   sockType = 3
	sockBool     sockType = 4
	sockInt      sockType = 6
	sockRotation sockType = 14
	sockMenu     sockType = 15
)

// scalar reports whether t carries one number.
func (t sockType) scalar() bool {
	return t == sockFloat || t == sockBool || t == sockInt || t == sockMenu
}

// data reports whether t is a value Cycles evaluates (not a shader, and of a type a shader node has).
func (t sockType) data() bool {
	return t.scalar() || t == sockVector || t == sockColor || t == sockRotation
}

// Luminance coefficients of Blender's default scene linear space (Linear Rec.709), which Cycles' linear_rgb_to_gray uses to turn a colour into a float.
const lumR, lumG, lumB = 0.2126729, 0.7151522, 0.0721750

func gray(c vec) float32 {
	return float32(c.X*lumR) + float32(c.Y*lumG) + float32(c.Z*lumB)
}

// convert turns v of type from into type to as Cycles converts a value across a link (svm/convert.h): a float spreads to every component, a colour becomes its luminance, a vector its average, and a float an int by truncation.
func convert(v vec, from, to sockType) vec {
	switch {
	case from == to:
		return v
	case from.scalar() && to.scalar():
		switch to {
		case sockInt, sockMenu:
			return vec{X: float32(int32(v.X))}
		case sockBool:
			if v.X != 0 {
				return vec{X: 1}
			}
			return vec{}
		}
		return vec{X: v.X}
	case from.scalar():
		return vec{X: v.X, Y: v.X, Z: v.X}
	case to.scalar():
		f := (v.X + v.Y + v.Z) / 3
		if from == sockColor {
			f = gray(v)
		}
		return convert(vec{X: f}, sockFloat, to)
	}
	return v
}

func srgbToLinear(c float32) float32 {
	if c < 0.04045 {
		if c < 0 {
			return 0
		}
		return c * (1.0 / 12.92)
	}
	return float32(math.Pow(float64((c+0.055)*(1.0/1.055)), 2.4))
}

func clamp01(x float32) float32 { return min(max(x, 0), 1) }

func lerp(a, b, t float32) float32 { return a*(1-t) + b*t }

func lerp3(a, b vec, t float32) vec {
	return vec{X: lerp(a.X, b.X, t), Y: lerp(a.Y, b.Y, t), Z: lerp(a.Z, b.Z, t)}
}

func safeNormalize(a vec) vec {
	l := a.Len()
	if l == 0 || math.IsNaN(float64(l)) || math.IsInf(float64(l), 0) {
		return a
	}
	return a.Scale(1 / l)
}

func isZero(a vec) bool { return a.X == 0 && a.Y == 0 && a.Z == 0 }

// makeOrthonormals is Cycles' make_orthonormals: two unit vectors perpendicular to unit n and to each other.
func makeOrthonormals(n vec) (vec, vec) {
	var a vec
	if n.X != n.Y || n.X != n.Z {
		a = vec{X: n.Z - n.Y, Y: n.X - n.Z, Z: n.Y - n.X}
	} else {
		a = vec{X: n.Z - n.Y, Y: n.X + n.Z, Z: -n.Y - n.X}
	}
	a = safeNormalize(a)
	return a, n.Cross(a)
}

// eulerRows returns the rows of Cycles' euler_to_transform: the rotation about X, then Y, then Z.
func eulerRows(e vec) [3]vec {
	sx, cx := math.Sincos(float64(e.X))
	sy, cy := math.Sincos(float64(e.Y))
	sz, cz := math.Sincos(float64(e.Z))
	return [3]vec{
		{X: float32(cy * cz), Y: float32(sy*sx*cz - cx*sz), Z: float32(sy*cx*cz + sx*sz)},
		{X: float32(cy * sz), Y: float32(sy*sx*sz + cx*cz), Z: float32(sy*cx*sz - sx*cz)},
		{X: float32(-sy), Y: float32(cy * sx), Z: float32(cy * cx)},
	}
}

func rotate(r [3]vec, v vec) vec { return vec{X: r[0].Dot(v), Y: r[1].Dot(v), Z: r[2].Dot(v)} }

func rotateTransposed(r [3]vec, v vec) vec {
	return r[0].Scale(v.X).Add(r[1].Scale(v.Y)).Add(r[2].Scale(v.Z))
}

// rotateAround is Cycles' rotate_around_axis: p turned by angle radians about unit axis.
func rotateAround(p, axis vec, angle float32) vec {
	s64, c64 := math.Sincos(float64(angle))
	s, c := float32(s64), float32(c64)
	t := 1 - c
	return vec{
		X: (c+t*axis.X*axis.X)*p.X + (t*axis.X*axis.Y-axis.Z*s)*p.Y + (t*axis.X*axis.Z+axis.Y*s)*p.Z,
		Y: (t*axis.X*axis.Y+axis.Z*s)*p.X + (c+t*axis.Y*axis.Y)*p.Y + (t*axis.Y*axis.Z-axis.X*s)*p.Z,
		Z: (t*axis.X*axis.Z-axis.Y*s)*p.X + (t*axis.Y*axis.Z+axis.X*s)*p.Y + (c+t*axis.Z*axis.Z)*p.Z,
	}
}

func safeDiv(a, b float32) float32 {
	if b == 0 {
		return 0
	}
	return a / b
}
