package blendfunc

import "math"

// The White Noise, Wave, Magic, Gradient, Checker and Brick texture nodes, ported from Cycles' svm/white_noise.h, wave.h, magic.h, gradient.h, checker.h and brick.h.

// WhiteNoiseTexture returns the White Noise node's Value and Color for 1 to 4 dimensions; 1 reads w only, 4 reads vector and w.
func WhiteNoiseTexture(dimensions int, vector Vec3, w float32) (float32, Vec3) {
	switch dimensions {
	case 1:
		return HashFloatToFloat(w), HashFloatToFloat3(w)
	case 2:
		return HashFloat2ToFloat(vector.X, vector.Y), HashFloat2ToFloat3(Vec2{vector.X, vector.Y})
	case 4:
		k := Vec4{vector.X, vector.Y, vector.Z, w}
		return HashFloat4ToFloat(k), HashFloat4ToFloat3(k)
	default:
		return HashFloat3ToFloat(vector), HashFloat3ToFloat3(vector)
	}
}

// WaveType is the Wave Texture's wave_type.
type WaveType int

// Wave types in Blender's order.
const (
	WaveBands WaveType = iota
	WaveRings
)

// WaveDirection is the Wave Texture's bands_direction (X, Y, Z, Diagonal) or rings_direction (X, Y, Z, Spherical).
type WaveDirection int

// Wave directions in Blender's order; the fourth is Diagonal for bands and Spherical for rings.
const (
	WaveX WaveDirection = iota
	WaveY
	WaveZ
	WaveDiagonal
	WaveSpherical = WaveDiagonal
)

// WaveProfile is the Wave Texture's wave_profile.
type WaveProfile int

// Wave profiles in Blender's order.
const (
	WaveSine WaveProfile = iota
	WaveSaw
	WaveTriangle
)

// WaveParams are the Wave Texture node's settings and unlinked inputs.
type WaveParams struct {
	Type            WaveType
	BandsDirection  WaveDirection
	RingsDirection  WaveDirection
	Profile         WaveProfile
	Scale           float32
	Distortion      float32
	Detail          float32
	DetailScale     float32
	DetailRoughness float32
	PhaseOffset     float32
}

// WaveTexture returns the Wave node's Factor; its Color is that value in every channel.
func WaveTexture(w WaveParams, vector Vec3) float32 {
	p := vector.Scale(w.Scale)
	// Prevent precision issues on unit coordinates.
	p = p.Add(splat3(0.000001)).Scale(0.999999)
	var n float32
	if w.Type == WaveBands {
		switch w.BandsDirection {
		case WaveX:
			n = p.X * 20
		case WaveY:
			n = p.Y * 20
		case WaveZ:
			n = p.Z * 20
		default:
			n = (p.X + p.Y + p.Z) * 10
		}
	} else {
		rp := p
		switch w.RingsDirection {
		case WaveX:
			rp = rp.Mul(Vec3{0, 1, 1})
		case WaveY:
			rp = rp.Mul(Vec3{1, 0, 1})
		case WaveZ:
			rp = rp.Mul(Vec3{1, 1, 0})
		}
		n = rp.Len() * 20
	}
	n += w.PhaseOffset
	if w.Distortion != 0 {
		n += float32(w.Distortion * (float32(fbm(pt3(p.Scale(w.DetailScale)), w.Detail, w.DetailRoughness, 2, true)*2) - 1))
	}
	// Blender divides by and subtracts the double constants 2pi and pi/2, rounding once to float.
	switch w.Profile {
	case WaveSine:
		return 0.5 + float32(0.5*sinf(float32(float64(n)-math.Pi/2)))
	case WaveSaw:
		n = float32(float64(n) / (2 * math.Pi))
		return n - floorf(n)
	default:
		n = float32(float64(n) / (2 * math.Pi))
		return fabsf(n-floorf(n+0.5)) * 2
	}
}

// MagicTexture returns the Magic node's Factor and Color; depth is the node's turbulence_depth.
func MagicTexture(vector Vec3, scale float32, depth int, distortion float32) (float32, Vec3) {
	// Geometry nodes take sin and cos of the unwrapped sums; Cycles wraps each axis to [0, 2pi) first, which only differs in the last bits.
	px := float32(vector.X * scale)
	py := float32(vector.Y * scale)
	pz := float32(vector.Z * scale)
	x := sinf((px + py + pz) * 5)
	y := cosf((-px + py - pz) * 5)
	z := -cosf((-px - py + pz) * 5)
	// md rounds each product so Go cannot fuse it into the next level's sums.
	md := func(v float32) float32 { return float32(v * distortion) }
	if depth > 0 {
		x, y, z = md(x), md(y), md(z)
		y = md(-cosf(x - y + z))
		if depth > 1 {
			x = md(cosf(x - y - z))
		}
		if depth > 2 {
			z = md(sinf(-x - y - z))
		}
		if depth > 3 {
			x = md(-cosf(-x + y - z))
		}
		if depth > 4 {
			y = md(-sinf(-x + y + z))
		}
		if depth > 5 {
			y = md(-cosf(-x + y + z))
		}
		if depth > 6 {
			x = md(cosf(x + y + z))
		}
		if depth > 7 {
			z = md(sinf(x + y - z))
		}
		if depth > 8 {
			x = md(-cosf(-x - y + z))
		}
		if depth > 9 {
			y = md(-sinf(x - y + z))
		}
	}
	if distortion != 0 {
		d := distortion * 2
		x /= d
		y /= d
		z /= d
	}
	c := Vec3{0.5 - x, 0.5 - y, 0.5 - z}
	return (c.X + c.Y + c.Z) * (1.0 / 3.0), c
}

// GradientType is the Gradient Texture's gradient_type.
type GradientType int

// Gradient types as Blender stores them (SHD_BLEND_*), which is also Cycles' order.
const (
	GradientLinear GradientType = iota
	GradientQuadratic
	GradientEasing
	GradientDiagonal
	GradientRadial
	GradientQuadraticSphere
	GradientSpherical
)

// GradientTexture returns the Gradient node's Factor, clamped to [0, 1]; its Color is that value in every channel.
func GradientTexture(t GradientType, vector Vec3) float32 {
	return saturatef(gradient(t, vector))
}

func gradient(t GradientType, p Vec3) float32 {
	x, y, z := p.X, p.Y, p.Z
	switch t {
	case GradientLinear:
		return x
	case GradientQuadratic:
		r := fmaxf(x, 0)
		return r * r
	case GradientEasing:
		r := fminf(fmaxf(x, 0), 1)
		t := float32(r * r)
		return float32(3*t) - float32(2*t*r)
	case GradientDiagonal:
		return (x + y) * 0.5
	case GradientRadial:
		return atan2f(y, x)/twoPiF + 0.5
	}
	// The bias gives exactly zero for unit-length vectors instead of float noise.
	r := fmaxf(0.999999-sqrtf(float32(x*x)+float32(y*y)+float32(z*z)), 0)
	switch t {
	case GradientQuadraticSphere:
		return r * r
	case GradientSpherical:
		return r
	}
	return 0
}

// CheckerTexture returns the Checker node's Factor and Color.
func CheckerTexture(vector Vec3, scale float32, color1, color2 Color) (float32, Color) {
	p := vector.Scale(scale)
	// Avoid precision issues on unit coordinates.
	p = p.Add(splat3(0.000001)).Scale(0.999999)
	xi := absi(int32(floorf(p.X)))
	yi := absi(int32(floorf(p.Y)))
	zi := absi(int32(floorf(p.Z)))
	if (xi%2 == yi%2) == (zi%2 != 0) {
		return 1, color1
	}
	return 0, color2
}

func absi(i int32) int32 {
	if i < 0 {
		return -i
	}
	return i
}

// BrickParams are the Brick Texture node's settings and unlinked inputs.
type BrickParams struct {
	Scale           float32
	MortarSize      float32
	MortarSmooth    float32
	Bias            float32
	BrickWidth      float32
	RowHeight       float32
	Offset          float32
	OffsetFrequency int
	Squash          float32
	SquashFrequency int
	Color1, Color2  Color
	Mortar          Color
}

// brickNoise is Blender's fast integer noise for brick tints.
func brickNoise(n uint32) float32 {
	n = (n + 1013) & 0x7fffffff
	n = (n >> 13) ^ n
	nn := (n*(n*n*60493+19990303) + 1376312589) & 0x7fffffff
	return float32(0.5 * (float32(nn) / 1073741824))
}

// BrickTexture returns the Brick node's Factor (the mortar amount) and Color.
func BrickTexture(b BrickParams, vector Vec3) (float32, Color) {
	p := vector.Scale(b.Scale)
	brickWidth := b.BrickWidth
	var offset float32
	rownum := int32(floorf(p.Y / b.RowHeight))
	if b.OffsetFrequency != 0 && b.SquashFrequency != 0 {
		if rownum%int32(b.SquashFrequency) == 0 {
			brickWidth *= b.Squash
		}
		if rownum%int32(b.OffsetFrequency) == 0 {
			offset = brickWidth * b.Offset
		}
	}
	bricknum := int32(floorf((p.X + offset) / brickWidth))
	x := (p.X + offset) - float32(brickWidth*float32(bricknum))
	y := p.Y - float32(b.RowHeight*float32(rownum))
	tint := saturatef(brickNoise(uint32(rownum<<16)+uint32(bricknum&0xFFFF)) + b.Bias)
	minDist := minf(minf(x, y), minf(brickWidth-x, b.RowHeight-y))
	var f float32
	switch {
	case minDist >= b.MortarSize:
		f = 0
	case b.MortarSmooth == 0:
		f = 1
	default:
		minDist = 1 - minDist/b.MortarSize
		f = smoothstepf(minDist / b.MortarSmooth)
	}
	c1 := b.Color1
	if f != 1 {
		facm := 1 - tint
		c1 = Color{
			float32(facm*c1.R) + float32(tint*b.Color2.R),
			float32(facm*c1.G) + float32(tint*b.Color2.G),
			float32(facm*c1.B) + float32(tint*b.Color2.B),
			float32(facm*c1.A) + float32(tint*b.Color2.A),
		}
	}
	m := 1 - f
	return f, Color{
		float32(c1.R*m) + float32(b.Mortar.R*f),
		float32(c1.G*m) + float32(b.Mortar.G*f),
		float32(c1.B*m) + float32(b.Mortar.B*f),
		float32(c1.A*m) + float32(b.Mortar.A*f),
	}
}

func smoothstepf(f float32) float32 {
	if f <= 0 {
		return 0
	}
	if f >= 1 {
		return 1
	}
	ff := float32(f * f)
	return float32(3*ff) - float32(2*ff*f)
}
