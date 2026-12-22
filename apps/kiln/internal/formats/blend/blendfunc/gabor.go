package blendfunc

// The Gabor Texture node, ported from Cycles' svm/gabor.h: sparse Gabor convolution with 8 impulses per cell (Tavernier et al., "Gabor noise revisited").

// GaborType is the Gabor Texture node's dimensionality.
type GaborType int

// The types, in Blender's NODE_GABOR_TYPE_* order.
const (
	Gabor2D GaborType = iota
	Gabor3D
)

// GaborParams are the Gabor Texture node's settings and unlinked inputs.
type GaborParams struct {
	Type          GaborType
	Scale         float32
	Frequency     float32
	Anisotropy    float32
	Orientation2D float32 // radians, 2D only
	Orientation3D Vec3    // 3D only; normalized by the node
}

// GaborResult holds the node's outputs.
type GaborResult struct {
	Value     float32
	Phase     float32
	Intensity float32
}

const gaborImpulses = 8

func gaborPolar(r, phi float32) Vec2 { return Vec2{r * cosf(phi), r * sinf(phi)} }

// gaborEnvelope is the Hann-windowed Gaussian at squared distance d2 from the kernel centre.
func gaborEnvelope(d2 float32) float32 {
	hann := 0.5 + float32(0.5*cosf(piF*d2))
	return expf(-piF*d2) * hann
}

func gaborNoise2(coord Vec2, frequency, isotropy, baseOrientation float32) Vec2 {
	cellX, cellY := floorf(coord.X), floorf(coord.Y)
	lx, ly := coord.X-cellX, coord.Y-cellY
	var sum Vec2
	for j := -1; j <= 1; j++ {
		for i := -1; i <= 1; i++ {
			cx, cy := cellX+float32(i), cellY+float32(j)
			px, py := lx-float32(i), ly-float32(j)
			var noise Vec2
			for k := 0; k < gaborImpulses; k++ {
				randomOrientation := (HashFloat3ToFloat(Vec3{cx, cy, float32(k * 3)}) - 0.5) * piF
				orientation := baseOrientation + float32(randomOrientation*isotropy)
				center := HashFloat3ToFloat2(Vec3{cx, cy, float32(k*3 + 1)})
				qx, qy := px-center.X, py-center.Y
				d2 := float32(qx*qx) + float32(qy*qy)
				if d2 >= 1 {
					continue
				}
				weight := float32(1)
				if HashFloat3ToFloat(Vec3{cx, cy, float32(k*3 + 2)}) < 0.5 {
					weight = -1
				}
				dir := gaborPolar(frequency, orientation)
				angle := 2 * piF * (float32(qx*dir.X) + float32(qy*dir.Y))
				kern := gaborPolar(gaborEnvelope(d2), angle)
				noise.X += float32(weight * kern.X)
				noise.Y += float32(weight * kern.Y)
			}
			sum.X += noise.X
			sum.Y += noise.Y
		}
	}
	return sum
}

func gaborOrientation3(orientation Vec3, isotropy float32, seed Vec4) Vec3 {
	if isotropy == 0 {
		return orientation
	}
	inclination := acosf(orientation.Z)
	sign := float32(1)
	if orientation.Y < 0 {
		sign = -1
	}
	azimuth := float32(sign * acosf(orientation.X/sqrtf(float32(orientation.X*orientation.X)+float32(orientation.Y*orientation.Y))))
	r := HashFloat4ToFloat2(seed)
	inclination += float32(float32(r.X*piF) * isotropy)
	azimuth += float32(float32(r.Y*piF) * isotropy)
	return Vec3{sinf(inclination) * cosf(azimuth), sinf(inclination) * sinf(azimuth), cosf(inclination)}
}

func gaborNoise3(coord Vec3, frequency, isotropy float32, baseOrientation Vec3) Vec2 {
	cell := Vec3{floorf(coord.X), floorf(coord.Y), floorf(coord.Z)}
	local := coord.Sub(cell)
	var sum Vec2
	for l := -1; l <= 1; l++ {
		for j := -1; j <= 1; j++ {
			for i := -1; i <= 1; i++ {
				off := Vec3{float32(i), float32(j), float32(l)}
				c := cell.Add(off)
				pos := local.Sub(off)
				var noise Vec2
				for k := 0; k < gaborImpulses; k++ {
					orientation := gaborOrientation3(baseOrientation, isotropy, Vec4{c.X, c.Y, c.Z, float32(k * 3)})
					q := pos.Sub(HashFloat4ToFloat3(Vec4{c.X, c.Y, c.Z, float32(k*3 + 1)}))
					d2 := q.Dot(q)
					if d2 >= 1 {
						continue
					}
					weight := float32(1)
					if HashFloat4ToFloat(Vec4{c.X, c.Y, c.Z, float32(k*3 + 2)}) < 0.5 {
						weight = -1
					}
					angle := 2 * piF * q.Dot(orientation.Scale(frequency))
					kern := gaborPolar(gaborEnvelope(d2), angle)
					noise.X += float32(weight * kern.X)
					noise.Y += float32(weight * kern.Y)
				}
				sum.X += noise.X
				sum.Y += noise.Y
			}
		}
	}
	return sum
}

// GaborTexture evaluates the node at vector.
func GaborTexture(p GaborParams, vector Vec3) GaborResult {
	coord := vector.Scale(p.Scale)
	isotropy := 1 - clampf(p.Anisotropy, 0, 1)
	frequency := maxf(0.001, p.Frequency)
	var phasor Vec2
	var stdDev float32
	if p.Type == Gabor3D {
		phasor = gaborNoise3(coord, frequency, isotropy, p.Orientation3D.Normalize())
		stdDev = sqrtf(gaborImpulses * 0.5 * (1 / (4 * float32(1.41421356))))
	} else {
		phasor = gaborNoise2(Vec2{coord.X, coord.Y}, frequency, isotropy, p.Orientation2D)
		stdDev = sqrtf(gaborImpulses * 0.5 * 0.25)
	}
	norm := 6 * stdDev
	return GaborResult{
		Value:     float32((phasor.Y/norm)*0.5) + 0.5,
		Phase:     (atan2f(phasor.Y, phasor.X) + piF) / (2 * piF),
		Intensity: sqrtf(float32(phasor.X*phasor.X)+float32(phasor.Y*phasor.Y)) / norm,
	}
}
