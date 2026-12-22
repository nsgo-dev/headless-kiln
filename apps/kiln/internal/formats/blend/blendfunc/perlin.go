package blendfunc

// Improved Perlin noise as Blender evaluates it (ported from Cycles' svm/noise.h, which adapts Open Shading Language; BSD-3-Clause, see LICENSE).

// fade is Perlin's quintic fade curve, with its two multiply-adds fused as Blender's arm64 build computes them.
func fade(t float32) float32 { return float32(t * t * t * fmaf(t, fmaf(t, 6, -15), 10)) }

func negateIf(v float32, cond uint32) float32 {
	if cond != 0 {
		return -v
	}
	return v
}

func grad1(hash uint32, x float32) float32 {
	h := hash & 15
	g := float32(1 + (h & 7))
	return negateIf(g, h&8) * x
}

func grad2(hash uint32, x, y float32) float32 {
	h := hash & 7
	u, v := y, 2*x
	if h < 4 {
		u, v = x, 2*y
	}
	return negateIf(u, h&1) + negateIf(v, h&2)
}

func grad3(hash uint32, x, y, z float32) float32 {
	h := hash & 15
	u := y
	if h < 8 {
		u = x
	}
	vt := z
	if h == 12 || h == 14 {
		vt = x
	}
	v := vt
	if h < 4 {
		v = y
	}
	return negateIf(u, h&1) + negateIf(v, h&2)
}

func grad4(hash uint32, x, y, z, w float32) float32 {
	h := hash & 31
	u := y
	if h < 24 {
		u = x
	}
	v := z
	if h < 16 {
		v = y
	}
	s := w
	if h < 8 {
		s = z
	}
	return negateIf(u, h&1) + negateIf(v, h&2) + negateIf(s, h&4)
}

func biMix(v0, v1, v2, v3, x, y float32) float32 {
	x1 := 1 - x
	return float32((1-y)*(float32(v0*x1)+float32(v1*x))) + float32(y*(float32(v2*x1)+float32(v3*x)))
}

func triMix(v0, v1, v2, v3, v4, v5, v6, v7, x, y, z float32) float32 {
	x1, y1, z1 := 1-x, 1-y, 1-z
	return float32(z1*(float32(y1*(float32(v0*x1)+float32(v1*x)))+float32(y*(float32(v2*x1)+float32(v3*x))))) +
		float32(z*(float32(y1*(float32(v4*x1)+float32(v5*x)))+float32(y*(float32(v6*x1)+float32(v7*x)))))
}

func u32(i int32) uint32 { return uint32(i) }

func perlin1(x float32) float32 {
	fx, X := floorfrac(x)
	u := fade(fx)
	return float32((1-u)*grad1(HashUint(u32(X)), fx)) + float32(u*grad1(HashUint(u32(X+1)), fx-1))
}

func perlin2(x, y float32) float32 {
	fx, X := floorfrac(x)
	fy, Y := floorfrac(y)
	u, v := fade(fx), fade(fy)
	return biMix(
		grad2(HashUint2(u32(X), u32(Y)), fx, fy),
		grad2(HashUint2(u32(X+1), u32(Y)), fx-1, fy),
		grad2(HashUint2(u32(X), u32(Y+1)), fx, fy-1),
		grad2(HashUint2(u32(X+1), u32(Y+1)), fx-1, fy-1),
		u, v)
}

func perlin3(x, y, z float32) float32 {
	fx, X := floorfrac(x)
	fy, Y := floorfrac(y)
	fz, Z := floorfrac(z)
	u, v, w := fade(fx), fade(fy), fade(fz)
	h := func(dx, dy, dz int32) uint32 { return HashUint3(u32(X+dx), u32(Y+dy), u32(Z+dz)) }
	return triMix(
		grad3(h(0, 0, 0), fx, fy, fz),
		grad3(h(1, 0, 0), fx-1, fy, fz),
		grad3(h(0, 1, 0), fx, fy-1, fz),
		grad3(h(1, 1, 0), fx-1, fy-1, fz),
		grad3(h(0, 0, 1), fx, fy, fz-1),
		grad3(h(1, 0, 1), fx-1, fy, fz-1),
		grad3(h(0, 1, 1), fx, fy-1, fz-1),
		grad3(h(1, 1, 1), fx-1, fy-1, fz-1),
		u, v, w)
}

func perlin4(x, y, z, w float32) float32 {
	fx, X := floorfrac(x)
	fy, Y := floorfrac(y)
	fz, Z := floorfrac(z)
	fw, W := floorfrac(w)
	u, v, t, s := fade(fx), fade(fy), fade(fz), fade(fw)
	g := func(dx, dy, dz, dw int32) float32 {
		return grad4(HashUint4(u32(X+dx), u32(Y+dy), u32(Z+dz), u32(W+dw)),
			fx-float32(dx), fy-float32(dy), fz-float32(dz), fw-float32(dw))
	}
	return mixf(
		triMix(g(0, 0, 0, 0), g(1, 0, 0, 0), g(0, 1, 0, 0), g(1, 1, 0, 0), g(0, 0, 1, 0), g(1, 0, 1, 0), g(0, 1, 1, 0), g(1, 1, 1, 0), u, v, t),
		triMix(g(0, 0, 0, 1), g(1, 0, 0, 1), g(0, 1, 0, 1), g(1, 1, 0, 1), g(0, 0, 1, 1), g(1, 0, 1, 1), g(0, 1, 1, 1), g(1, 1, 1, 1), u, v, t),
		s)
}

// Output scales computed by the OSL developers to map Perlin noise to about [-1, 1].
var noiseScale = [5]float32{0, 0.2500, 0.6616, 0.9820, 0.8344}

// snoise is Blender's signed noise in [-1, 1] for 1 to 4 dimensions. It repeats every 100000 on each axis to keep float precision, offset by half a cell past 1e6.
func snoise(p pt) float32 {
	for i := 0; i < p.n; i++ {
		var corr float32
		if fabsf(p.v[i]) >= 1000000 {
			corr = 0.5
		}
		p.v[i] = fmodf(p.v[i], 100000) + corr
	}
	var r float32
	switch p.n {
	case 1:
		r = perlin1(p.v[0])
	case 2:
		r = perlin2(p.v[0], p.v[1])
	case 3:
		r = perlin3(p.v[0], p.v[1], p.v[2])
	default:
		r = perlin4(p.v[0], p.v[1], p.v[2], p.v[3])
	}
	return noiseScale[p.n] * r
}

// SignedNoise1 to SignedNoise4 are Blender's signed Perlin noise, in about [-1, 1].
func SignedNoise1(x float32) float32         { return snoise(pt1(x)) }
func SignedNoise2(p Vec2) float32            { return snoise(pt2(p.X, p.Y)) }
func SignedNoise3(p Vec3) float32            { return snoise(pt3(p)) }
func SignedNoise4(p Vec3, w float32) float32 { return snoise(pt4(p, w)) }

// Noise1 to Noise4 are Blender's unsigned Perlin noise, 0.5*SignedNoise+0.5.
func Noise1(x float32) float32         { return 0.5*SignedNoise1(x) + 0.5 }
func Noise2(p Vec2) float32            { return 0.5*SignedNoise2(p) + 0.5 }
func Noise3(p Vec3) float32            { return 0.5*SignedNoise3(p) + 0.5 }
func Noise4(p Vec3, w float32) float32 { return 0.5*SignedNoise4(p, w) + 0.5 }
