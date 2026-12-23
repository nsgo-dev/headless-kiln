package legacytex

// The legacy noise bases of Blender's Texture data-blocks and of mathutils.noise: Blender's original lattice noise, Ken Perlin's original and improved noise, Worley (Voronoi) features and cell noise, all over the tables in tables.go.

// Basis is a Texture data-block's noise basis, numbered as Blender stores it (Tex.noisebasis).
type Basis int

// The noise bases.
const (
	BlenderOriginal Basis = 0
	OriginalPerlin  Basis = 1
	ImprovedPerlin  Basis = 2
	VoronoiF1       Basis = 3
	VoronoiF2       Basis = 4
	VoronoiF3       Basis = 5
	VoronoiF4       Basis = 6
	VoronoiF2F1     Basis = 7
	VoronoiCrackle  Basis = 8
	CellNoise       Basis = 14
)

// Metric is a Voronoi distance metric, numbered as Blender stores it (Tex.vn_distm).
type Metric int

// The distance metrics.
const (
	Distance Metric = iota
	DistanceSquared
	Manhattan
	Chebychev
	MinkowskiHalf
	MinkowskiFour
	Minkowski
)

func hashAt(i int32) int32 { return int32(perm[i&255]) }

func gradientAt(i int32) (float32, float32, float32) {
	g := gradients[3*(i&255):]
	return g[0], g[1], g[2]
}

// blenderNoise is Blender's original lattice noise in [0, 1]: Hermite-weighted gradients around 0.5.
func blenderNoise(x, y, z float32) float32 {
	fx, fy, fz := floorf(x), floorf(y), floorf(z)
	ox, oy, oz := x-fx, y-fy, z-fz
	ix, iy, iz := int32(fx), int32(fy), int32(fz)
	jx, jy, jz := ox-1, oy-1, oz-1
	weight := func(o float32) float32 { c := float32(o * o); return 1 - float32(3*c) + float32(float32(2*c)*o) }
	weightJ := func(j float32) float32 { c := float32(j * j); return 1 - float32(3*c) - float32(float32(2*c)*j) }
	cn1, cn2, cn3 := weight(ox), weight(oy), weight(oz)
	cn4, cn5, cn6 := weightJ(jx), weightJ(jy), weightJ(jz)
	b00 := hashAt(hashAt(ix) + iy&255)
	b10 := hashAt(hashAt(ix+1) + iy&255)
	b01 := hashAt(hashAt(ix) + (iy+1)&255)
	b11 := hashAt(hashAt(ix+1) + (iy+1)&255)
	b20, b21 := iz&255, (iz+1)&255
	n := float32(0.5)
	corner := func(w float32, b int32, dx, dy, dz float32) {
		gx, gy, gz := gradientAt(hashAt(b))
		n += float32(w * (float32(gx*dx) + float32(gy*dy) + float32(gz*dz)))
	}
	corner(cn1*cn2*cn3, b20+b00, ox, oy, oz)
	corner(cn1*cn2*cn6, b21+b00, ox, oy, jz)
	corner(cn1*cn5*cn3, b20+b01, ox, jy, oz)
	corner(cn1*cn5*cn6, b21+b01, ox, jy, jz)
	corner(cn4*cn2*cn3, b20+b10, jx, oy, oz)
	corner(cn4*cn2*cn6, b21+b10, jx, oy, jz)
	corner(cn4*cn5*cn3, b20+b11, jx, jy, oz)
	corner(cn4*cn5*cn6, b21+b11, jx, jy, jz)
	return clamp01(n)
}

// perlinOriginal is Ken Perlin's 1985 gradient noise, signed, scaled by 1.5 as Blender does.
func perlinOriginal(x, y, z float32) float32 {
	setup := func(v float32) (int32, int32, float32, float32) {
		t := v + 10000
		b0 := int32(t) & 255
		r0 := t - floorf(t)
		return b0, (b0 + 1) & 255, r0, r0 - 1
	}
	bx0, bx1, rx0, rx1 := setup(x)
	by0, by1, ry0, ry1 := setup(y)
	bz0, bz1, rz0, rz1 := setup(z)
	i, j := hashAt(bx0), hashAt(bx1)
	b00, b10 := hashAt(i+by0), hashAt(j+by0)
	b01, b11 := hashAt(i+by1), hashAt(j+by1)
	scurve := func(t float32) float32 { return t * t * (3 - float32(2*t)) }
	sx, sy, sz := scurve(rx0), scurve(ry0), scurve(rz0)
	at := func(b int32, rx, ry, rz float32) float32 {
		gx, gy, gz := gradientAt(b)
		return float32(rx*gx) + float32(ry*gy) + float32(rz*gz)
	}
	a := lerp(sx, at(b00+bz0, rx0, ry0, rz0), at(b10+bz0, rx1, ry0, rz0))
	b := lerp(sx, at(b01+bz0, rx0, ry1, rz0), at(b11+bz0, rx1, ry1, rz0))
	c := lerp(sy, a, b)
	a = lerp(sx, at(b00+bz1, rx0, ry0, rz1), at(b10+bz1, rx1, ry0, rz1))
	b = lerp(sx, at(b01+bz1, rx0, ry1, rz1), at(b11+bz1, rx1, ry1, rz1))
	d := lerp(sy, a, b)
	return 1.5 * lerp(sz, c, d)
}

func improvedGrad(hash int32, x, y, z float32) float32 {
	h := hash & 15
	u := y
	if h < 8 {
		u = x
	}
	v := z
	if h < 4 {
		v = y
	} else if h == 12 || h == 14 {
		v = x
	}
	if h&1 != 0 {
		u = -u
	}
	if h&2 != 0 {
		v = -v
	}
	return u + v
}

// perlinImproved is Ken Perlin's 2002 improved noise, signed.
func perlinImproved(x, y, z float32) float32 {
	fu, fv, fw := floorf(x), floorf(y), floorf(z)
	X, Y, Z := int32(fu)&255, int32(fv)&255, int32(fw)&255
	x, y, z = x-fu, y-fv, z-fw
	fade := func(t float32) float32 { return t * t * t * (float32(t*(float32(t*6)-15)) + 10) }
	u, v, w := fade(x), fade(y), fade(z)
	A := hashAt(X) + Y
	AA, AB := hashAt(A)+Z, hashAt(A+1)+Z
	B := hashAt(X+1) + Y
	BA, BB := hashAt(B)+Z, hashAt(B+1)+Z
	return lerp(w,
		lerp(v, lerp(u, improvedGrad(hashAt(AA), x, y, z), improvedGrad(hashAt(BA), x-1, y, z)),
			lerp(u, improvedGrad(hashAt(AB), x, y-1, z), improvedGrad(hashAt(BB), x-1, y-1, z))),
		lerp(v, lerp(u, improvedGrad(hashAt(AA+1), x, y, z-1), improvedGrad(hashAt(BA+1), x-1, y, z-1)),
			lerp(u, improvedGrad(hashAt(AB+1), x, y-1, z-1), improvedGrad(hashAt(BB+1), x-1, y-1, z-1))))
}

func distance(m Metric, x, y, z, e float32) float32 {
	switch m {
	case DistanceSquared:
		return float32(x*x) + float32(y*y) + float32(z*z)
	case Manhattan:
		return fabsf(x) + fabsf(y) + fabsf(z)
	case Chebychev:
		x, y, z = fabsf(x), fabsf(y), fabsf(z)
		t := y
		if x > y {
			t = x
		}
		if z > t {
			return z
		}
		return t
	case MinkowskiHalf:
		d := sqrtf(fabsf(x)) + sqrtf(fabsf(y)) + sqrtf(fabsf(z))
		return d * d
	case MinkowskiFour:
		x, y, z = float32(x*x), float32(y*y), float32(z*z)
		return sqrtf(sqrtf(float32(x*x) + float32(y*y) + float32(z*z)))
	case Minkowski:
		return powf(powf(fabsf(x), e)+powf(fabsf(y), e)+powf(fabsf(z), e), 1/e)
	default:
		return sqrtf(float32(x*x) + float32(y*y) + float32(z*z))
	}
}

func hashPoint(x, y, z int32) (float32, float32, float32) {
	p := hashPoints[3*hashAt(hashAt(hashAt(z)+y)+x):]
	return p[0], p[1], p[2]
}

// Voronoi returns the distances to the four nearest feature points of Blender's legacy Worley noise and their positions, nearest first.
func Voronoi(x, y, z float32, m Metric, exponent float32) (da [4]float32, pa [4][3]float32) {
	xi, yi, zi := int32(floorf(x)), int32(floorf(y)), int32(floorf(z))
	da = [4]float32{1e10, 1e10, 1e10, 1e10}
	for xx := xi - 1; xx <= xi+1; xx++ {
		for yy := yi - 1; yy <= yi+1; yy++ {
			for zz := zi - 1; zz <= zi+1; zz++ {
				px, py, pz := hashPoint(xx, yy, zz)
				p := [3]float32{px + float32(xx), py + float32(yy), pz + float32(zz)}
				d := distance(m, x-p[0], y-p[1], z-p[2], exponent)
				for k := 0; k < 4; k++ {
					if d < da[k] {
						copy(da[k+1:], da[k:3])
						copy(pa[k+1:], pa[k:3])
						da[k], pa[k] = d, p
						break
					}
				}
			}
		}
	}
	return da, pa
}

// cellNoise is Blender's integer-hash cell noise in [0, 1].
func cellNoise(x, y, z float32) float32 {
	// Blender nudges the point off the lattice to avoid precision issues on unit coordinates.
	x = float32((x + 0.000001) * 1.00001)
	y = float32((y + 0.000001) * 1.00001)
	z = float32((z + 0.000001) * 1.00001)
	xi, yi, zi := int32(floorf(x)), int32(floorf(y)), int32(floorf(z))
	n := uint32(xi) + uint32(yi)*1301 + uint32(zi)*314159
	n ^= n << 13
	return float32(n*(n*n*15731+789221)+1376312589) / 4294967296.0
}

// CellVector is the per-cell random vector of mathutils.noise.cell_vector and the Voronoi texture's cell colours, in [0, 1] per axis.
func CellVector(x, y, z float32) [3]float32 {
	x = float32((x + 0.000001) * 1.00001)
	y = float32((y + 0.000001) * 1.00001)
	z = float32((z + 0.000001) * 1.00001)
	px, py, pz := hashPoint(int32(floorf(x)), int32(floorf(y)), int32(floorf(z)))
	return [3]float32{px, py, pz}
}

func voronoiFeature(b Basis, x, y, z float32) float32 {
	da, _ := Voronoi(x, y, z, Distance, 0)
	switch b {
	case VoronoiF1:
		return da[0]
	case VoronoiF2:
		return da[1]
	case VoronoiF3:
		return da[2]
	case VoronoiF4:
		return da[3]
	case VoronoiF2F1:
		return da[1] - da[0]
	default:
		t := 10 * (da[1] - da[0])
		if t > 1 {
			return 1
		}
		return t
	}
}

// Unsigned evaluates a basis in about [0, 1], as the Clouds, Wood, Marble and Stucci textures sample it. Blender Original is sampled one unit off, as Blender does to match its older hnoise.
func Unsigned(b Basis, x, y, z float32) float32 {
	switch b {
	case OriginalPerlin:
		return 0.5 + float32(0.5*perlinOriginal(x, y, z))
	case ImprovedPerlin:
		return 0.5 + float32(0.5*perlinImproved(x, y, z))
	case VoronoiF1, VoronoiF2, VoronoiF3, VoronoiF4, VoronoiF2F1, VoronoiCrackle:
		return voronoiFeature(b, x, y, z)
	case CellNoise:
		return cellNoise(x, y, z)
	default:
		return blenderNoise(x, y, z)
	}
}

// Signed evaluates a basis in about [-1, 1], as the Musgrave and Distorted Noise textures sample it.
func Signed(b Basis, x, y, z float32) float32 {
	switch b {
	case OriginalPerlin:
		return perlinOriginal(x, y, z)
	case ImprovedPerlin:
		return perlinImproved(x, y, z)
	default:
		return float32(2*Unsigned(b, x, y, z)) - 1
	}
}
