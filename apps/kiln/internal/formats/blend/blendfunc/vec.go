package blendfunc

// Products are rounded explicitly (float32(...)) so Go never fuses them into a following add; see the package comment.

// Vec2 is a float32 2D vector.
type Vec2 struct{ X, Y float32 }

// Vec3 is a float32 3D vector, also used for RGB colours.
type Vec3 struct{ X, Y, Z float32 }

// Vec4 is a float32 4D vector.
type Vec4 struct{ X, Y, Z, W float32 }

// Color is a float32 RGBA colour in Blender's scene linear space.
type Color struct{ R, G, B, A float32 }

// RGB returns the colour's first three channels.
func (c Color) RGB() Vec3 { return Vec3{c.R, c.G, c.B} }

func (a Vec3) Add(b Vec3) Vec3 { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3 { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Mul(b Vec3) Vec3 {
	return Vec3{float32(a.X * b.X), float32(a.Y * b.Y), float32(a.Z * b.Z)}
}
func (a Vec3) Scale(s float32) Vec3 {
	return Vec3{float32(a.X * s), float32(a.Y * s), float32(a.Z * s)}
}
func (a Vec3) Dot(b Vec3) float32   { return float32(a.X*b.X) + float32(a.Y*b.Y) + float32(a.Z*b.Z) }
func (a Vec3) Len() float32         { return sqrtf(a.Dot(a)) }
func (a Vec3) Neg() Vec3            { return Vec3{-a.X, -a.Y, -a.Z} }
func (a Vec3) Abs() Vec3            { return Vec3{fabsf(a.X), fabsf(a.Y), fabsf(a.Z)} }
func (a Vec3) Splat(s float32) Vec3 { return Vec3{s, s, s} }
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{float32(a.Y*b.Z) - float32(a.Z*b.Y), float32(a.Z*b.X) - float32(a.X*b.Z), float32(a.X*b.Y) - float32(a.Y*b.X)}
}
func (a Vec3) Map(f func(float32) float32) Vec3 { return Vec3{f(a.X), f(a.Y), f(a.Z)} }

// Normalize is Cycles' normalize: a / len(a), which is NaN for a zero vector.
func (a Vec3) Normalize() Vec3 {
	l := a.Len()
	return Vec3{a.X / l, a.Y / l, a.Z / l}
}

// SafeNormalize returns a unchanged when its length is zero.
func (a Vec3) SafeNormalize() Vec3 {
	t := a.Len()
	if t != 0 {
		return a.Scale(1 / t)
	}
	return a
}

func splat3(s float32) Vec3 { return Vec3{s, s, s} }

func mix3(a, b Vec3, t float32) Vec3 {
	return Vec3{mixf(a.X, b.X, t), mixf(a.Y, b.Y, t), mixf(a.Z, b.Z, t)}
}

// pt is a point of 1 to 4 dimensions, so the noise and fractal code is written once for every dimension; unused components stay zero.
type pt struct {
	v [4]float32
	n int
}

func pt1(x float32) pt         { return pt{v: [4]float32{x}, n: 1} }
func pt2(x, y float32) pt      { return pt{v: [4]float32{x, y}, n: 2} }
func pt3(v Vec3) pt            { return pt{v: [4]float32{v.X, v.Y, v.Z}, n: 3} }
func pt4(v Vec3, w float32) pt { return pt{v: [4]float32{v.X, v.Y, v.Z, w}, n: 4} }

func (p pt) scale(s float32) pt {
	for i := 0; i < p.n; i++ {
		p.v[i] = float32(p.v[i] * s)
	}
	return p
}

func (p pt) add(q pt) pt {
	for i := 0; i < p.n; i++ {
		p.v[i] += q.v[i]
	}
	return p
}
