package blendfunc

import "math"

// The Voronoi Texture node, ported from Cycles' svm/voronoi.h. 1D uses Blender's float hashes; 2D to 4D hash integer cells with the PCG hashes.

// VoronoiFeature is the Voronoi Texture node's feature output.
type VoronoiFeature int

// The features, in Blender's NODE_VORONOI_* order.
const (
	VoronoiF1 VoronoiFeature = iota
	VoronoiF2
	VoronoiSmoothF1
	VoronoiDistanceToEdge
	VoronoiNSphereRadius
)

// VoronoiMetric is the distance metric of F1, F2 and Smooth F1 in 2D to 4D; 1D always measures |a-b|.
type VoronoiMetric int

// The metrics, in Blender's NODE_VORONOI_* order.
const (
	VoronoiEuclidean VoronoiMetric = iota
	VoronoiManhattan
	VoronoiChebychev
	VoronoiMinkowski
)

// VoronoiParams are the Voronoi Texture node's settings and unlinked inputs.
type VoronoiParams struct {
	Dimensions int // 1 to 4; 1 reads W only, 4 reads Vector and W
	Feature    VoronoiFeature
	Metric     VoronoiMetric
	Normalize  bool
	Scale      float32
	Detail     float32
	Roughness  float32
	Lacunarity float32
	Smoothness float32
	Exponent   float32 // Minkowski exponent
	Randomness float32
}

// VoronoiResult holds the node's outputs; the ones the feature does not produce are zero.
type VoronoiResult struct {
	Distance float32
	Color    Vec3
	Position Vec3
	W        float32
	Radius   float32
}

type vorParams struct {
	VoronoiParams
	n           int
	maxDistance float32
}

type vorOctave struct {
	distance float32
	color    Vec3
	position [4]float32
}

// PCG hashes of integer cells ("Hash Functions for GPU Rendering", JCGT 2020), on signed ints like Cycles so OSL can share them.

func vorPCG2(x, y int32) (int32, int32) {
	x = x*1664525 + 1013904223
	y = y*1664525 + 1013904223
	x += y * 1664525
	y += x * 1664525
	x ^= x >> 16
	y ^= y >> 16
	x += y * 1664525
	y += x * 1664525
	return x & 0x7FFFFFFF, y & 0x7FFFFFFF
}

func vorPCG3(x, y, z int32) (int32, int32, int32) {
	x = x*1664525 + 1013904223
	y = y*1664525 + 1013904223
	z = z*1664525 + 1013904223
	x += y * z
	y += z * x
	z += x * y
	x ^= x >> 16
	y ^= y >> 16
	z ^= z >> 16
	x += y * z
	y += z * x
	z += x * y
	return x & 0x7FFFFFFF, y & 0x7FFFFFFF, z & 0x7FFFFFFF
}

func vorPCG4(x, y, z, w int32) (int32, int32, int32, int32) {
	x = x*1664525 + 1013904223
	y = y*1664525 + 1013904223
	z = z*1664525 + 1013904223
	w = w*1664525 + 1013904223
	x += y * w
	y += z * x
	z += x * y
	w += y * z
	x ^= x >> 16
	y ^= y >> 16
	z ^= z >> 16
	w ^= w >> 16
	x += y * w
	y += z * x
	z += x * y
	w += y * z
	return x & 0x7FFFFFFF, y & 0x7FFFFFFF, z & 0x7FFFFFFF, w & 0x7FFFFFFF
}

// vorIntUnit maps a 31-bit hash to [0, 1].
func vorIntUnit(h int32) float32 { return float32(h) * (1 / float32(0x7FFFFFFF)) }

// vorHashCell is hash_int{2,3,4}_to_float{2,3,4}: the cell's point offset in [0, 1]^n.
func vorHashCell(n int, c [4]int32) [4]float32 {
	switch n {
	case 2:
		x, y := vorPCG2(c[0], c[1])
		return [4]float32{vorIntUnit(x), vorIntUnit(y)}
	case 3:
		x, y, z := vorPCG3(c[0], c[1], c[2])
		return [4]float32{vorIntUnit(x), vorIntUnit(y), vorIntUnit(z)}
	default:
		x, y, z, w := vorPCG4(c[0], c[1], c[2], c[3])
		return [4]float32{vorIntUnit(x), vorIntUnit(y), vorIntUnit(z), vorIntUnit(w)}
	}
}

// vorHashColor is the cell's colour: hash_int3_to_float3 of (x, y, 0) in 2D, of the cell in 3D, and the first three of hash_int4_to_float4 in 4D.
func vorHashColor(n int, c [4]int32) Vec3 {
	var h [4]float32
	if n == 2 {
		h = vorHashCell(3, [4]int32{c[0], c[1], 0})
	} else {
		h = vorHashCell(n, c)
	}
	return Vec3{h[0], h[1], h[2]}
}

func (p *vorParams) diff(a, b [4]float32) [4]float32 {
	var d [4]float32
	for i := 0; i < p.n; i++ {
		d[i] = a[i] - b[i]
	}
	return d
}

func vorSum(v [4]float32, n int) float32 {
	s := v[0]
	for i := 1; i < n; i++ {
		s += v[i]
	}
	return s
}

func vorDot(a, b [4]float32, n int) float32 {
	s := float32(a[0] * b[0])
	for i := 1; i < n; i++ {
		s += float32(a[i] * b[i])
	}
	return s
}

// distance is voronoi_distance between two points of p.n dimensions.
func (p *vorParams) distance(a, b [4]float32) float32 {
	d := p.diff(a, b)
	switch p.Metric {
	case VoronoiEuclidean:
		return sqrtf(vorDot(d, d, p.n))
	case VoronoiManhattan, VoronoiChebychev, VoronoiMinkowski:
		var acc float32
		for i := 0; i < p.n; i++ {
			v := fabsf(d[i])
			switch p.Metric {
			case VoronoiManhattan:
				if i == 0 {
					acc = v
				} else {
					acc += v
				}
			case VoronoiChebychev:
				if i == 0 {
					acc = v
				} else {
					acc = maxf(acc, v)
				}
			default:
				v = powf(v, p.Exponent)
				if i == 0 {
					acc = v
				} else {
					acc += v
				}
			}
		}
		if p.Metric == VoronoiMinkowski {
			return powf(acc, 1/p.Exponent)
		}
		return acc
	}
	return 0
}

// distanceBound orders points like distance without its final root.
func (p *vorParams) distanceBound(a, b [4]float32) float32 {
	switch p.Metric {
	case VoronoiEuclidean:
		d := p.diff(a, b)
		return vorDot(d, d, p.n)
	case VoronoiMinkowski:
		d := p.diff(a, b)
		var acc float32
		for i := 0; i < p.n; i++ {
			v := powf(fabsf(d[i]), p.Exponent)
			if i == 0 {
				acc = v
			} else {
				acc += v
			}
		}
		return acc
	}
	return p.distance(a, b)
}

// vorCells calls f for every cell offset in [-r, r]^n, the first axis varying fastest like Cycles' nested loops.
func vorCells(n, r int, f func(off [4]int32)) {
	m := 2*r + 1
	total := 1
	for i := 0; i < n; i++ {
		total *= m
	}
	for idx := 0; idx < total; idx++ {
		var off [4]int32
		k := idx
		for i := 0; i < n; i++ {
			off[i] = int32(k%m - r)
			k /= m
		}
		f(off)
	}
}

// vorSplit returns coord's cell as floats and ints and its position inside the cell.
func (p *vorParams) split(coord [4]float32) (cellF, local [4]float32, cell [4]int32) {
	for i := 0; i < p.n; i++ {
		cellF[i] = floorf(coord[i])
		local[i] = coord[i] - cellF[i]
		cell[i] = int32(cellF[i])
	}
	return
}

// point returns the feature point of the cell at off from cell, relative to cell.
func (p *vorParams) point(cell, off [4]int32) [4]float32 {
	var c [4]int32
	for i := 0; i < p.n; i++ {
		c[i] = cell[i] + off[i]
	}
	h := vorHashCell(p.n, c)
	var pp [4]float32
	for i := 0; i < p.n; i++ {
		pp[i] = float32(off[i]) + float32(h[i]*p.Randomness)
	}
	return pp
}

func vorAddCell(n int, cell [4]int32, off [4]int32) [4]int32 {
	for i := 0; i < n; i++ {
		cell[i] += off[i]
	}
	return cell
}

func (p *vorParams) positionOf(local, cellF [4]float32) [4]float32 {
	var r [4]float32
	for i := 0; i < p.n; i++ {
		r[i] = local[i] + cellF[i]
	}
	return r
}

func (p *vorParams) f1(coord [4]float32) vorOctave {
	cellF, local, cell := p.split(coord)
	minDistance := float32(math.MaxFloat32)
	var targetOffset [4]int32
	var targetPosition [4]float32
	vorCells(p.n, 1, func(off [4]int32) {
		pp := p.point(cell, off)
		if d := p.distanceBound(pp, local); d < minDistance {
			targetOffset, minDistance, targetPosition = off, d, pp
		}
	})
	return vorOctave{
		distance: p.distance(targetPosition, local),
		color:    vorHashColor(p.n, vorAddCell(p.n, cell, targetOffset)),
		position: p.positionOf(targetPosition, cellF),
	}
}

func (p *vorParams) smoothF1(coord [4]float32) vorOctave {
	cellF, local, cell := p.split(coord)
	var smoothDistance float32
	var smoothColor Vec3
	var smoothPosition [4]float32
	h := float32(-1)
	vorCells(p.n, 2, func(off [4]int32) {
		pp := p.point(cell, off)
		d := p.distance(pp, local)
		h = vorSmoothH(h, smoothDistance, d, p.Smoothness)
		cf := float32(float32(p.Smoothness*h) * (1 - h))
		smoothDistance = mixf(smoothDistance, d, h) - cf
		cf /= 1 + float32(3*p.Smoothness)
		cc := vorHashColor(p.n, vorAddCell(p.n, cell, off))
		smoothColor = Vec3{mixf(smoothColor.X, cc.X, h) - cf, mixf(smoothColor.Y, cc.Y, h) - cf, mixf(smoothColor.Z, cc.Z, h) - cf}
		for i := 0; i < p.n; i++ {
			smoothPosition[i] = mixf(smoothPosition[i], pp[i], h) - cf
		}
	})
	return vorOctave{distance: smoothDistance, color: smoothColor, position: p.positionOf(cellF, smoothPosition)}
}

func vorSmoothH(h, smoothDistance, d, smoothness float32) float32 {
	if h == -1 {
		return 1
	}
	return smoothstep(0, 1, 0.5+float32(0.5*(smoothDistance-d))/smoothness)
}

func (p *vorParams) f2(coord [4]float32) vorOctave {
	cellF, local, cell := p.split(coord)
	d1, d2 := float32(math.MaxFloat32), float32(math.MaxFloat32)
	var off1, off2 [4]int32
	var pos1, pos2 [4]float32
	vorCells(p.n, 1, func(off [4]int32) {
		pp := p.point(cell, off)
		d := p.distance(pp, local)
		if d < d1 {
			d2, d1 = d1, d
			off2, off1 = off1, off
			pos2, pos1 = pos1, pp
		} else if d < d2 {
			d2, off2, pos2 = d, off, pp
		}
	})
	return vorOctave{distance: d2, color: vorHashColor(p.n, vorAddCell(p.n, cell, off2)), position: p.positionOf(pos2, cellF)}
}

func (p *vorParams) distanceToEdge(coord [4]float32) float32 {
	_, local, cell := p.split(coord)
	var toClosest [4]float32
	minDistance := float32(math.MaxFloat32)
	vorCells(p.n, 1, func(off [4]int32) {
		v := p.diff(p.point(cell, off), local)
		if d := vorDot(v, v, p.n); d < minDistance {
			minDistance, toClosest = d, v
		}
	})
	minDistance = math.MaxFloat32
	vorCells(p.n, 1, func(off [4]int32) {
		v := p.diff(p.point(cell, off), local)
		perp := p.diff(v, toClosest)
		if vorDot(perp, perp, p.n) > 0.0001 {
			l := sqrtf(vorDot(perp, perp, p.n))
			var mid, dir [4]float32
			for i := 0; i < p.n; i++ {
				mid[i] = (toClosest[i] + v[i]) / 2
				dir[i] = perp[i] / l
			}
			minDistance = minf(minDistance, vorDot(mid, dir, p.n))
		}
	})
	return minDistance
}

func (p *vorParams) nSphereRadius(coord [4]float32) float32 {
	_, local, cell := p.split(coord)
	var closest [4]float32
	var closestOff [4]int32
	minSq := float32(math.MaxFloat32)
	vorCells(p.n, 1, func(off [4]int32) {
		pp := p.point(cell, off)
		d := p.diff(pp, local)
		if s := vorDot(d, d, p.n); s < minSq {
			minSq, closest, closestOff = s, pp, off
		}
	})
	minSq = math.MaxFloat32
	var other [4]float32
	vorCells(p.n, 1, func(off [4]int32) {
		if off == ([4]int32{}) {
			return
		}
		pp := p.point(cell, vorAddCell(p.n, off, closestOff))
		d := p.diff(closest, pp)
		if s := vorDot(d, d, p.n); s < minSq {
			minSq, other = s, pp
		}
	})
	d := p.diff(other, closest)
	return sqrtf(vorDot(d, d, p.n)) / 2
}

// 1D Voronoi hashes the cell's float position.

func (p *vorParams) point1(cell, off float32) float32 {
	return off + float32(HashFloatToFloat(cell+off)*p.Randomness)
}

func (p *vorParams) f1D(coord float32) vorOctave {
	cell := floorf(coord)
	local := coord - cell
	minDistance := float32(math.MaxFloat32)
	var targetOffset, targetPosition float32
	for i := -1; i <= 1; i++ {
		off := float32(i)
		pp := p.point1(cell, off)
		if d := fabsf(local - pp); d < minDistance {
			targetOffset, minDistance, targetPosition = off, d, pp
		}
	}
	return vorOctave{distance: minDistance, color: HashFloatToFloat3(cell + targetOffset), position: [4]float32{3: targetPosition + cell}}
}

func (p *vorParams) smoothF1D(coord float32) vorOctave {
	cell := floorf(coord)
	local := coord - cell
	var smoothDistance, smoothPosition float32
	var smoothColor Vec3
	h := float32(-1)
	for i := -2; i <= 2; i++ {
		off := float32(i)
		pp := p.point1(cell, off)
		d := fabsf(local - pp)
		h = vorSmoothH(h, smoothDistance, d, p.Smoothness)
		cf := float32(float32(p.Smoothness*h) * (1 - h))
		smoothDistance = mixf(smoothDistance, d, h) - cf
		cf /= 1 + float32(3*p.Smoothness)
		cc := HashFloatToFloat3(cell + off)
		smoothColor = Vec3{mixf(smoothColor.X, cc.X, h) - cf, mixf(smoothColor.Y, cc.Y, h) - cf, mixf(smoothColor.Z, cc.Z, h) - cf}
		smoothPosition = mixf(smoothPosition, pp, h) - cf
	}
	return vorOctave{distance: smoothDistance, color: smoothColor, position: [4]float32{3: cell + smoothPosition}}
}

func (p *vorParams) f2D(coord float32) vorOctave {
	cell := floorf(coord)
	local := coord - cell
	d1, d2 := float32(math.MaxFloat32), float32(math.MaxFloat32)
	var off1, off2, pos1, pos2 float32
	for i := -1; i <= 1; i++ {
		off := float32(i)
		pp := p.point1(cell, off)
		d := fabsf(local - pp)
		if d < d1 {
			d2, d1 = d1, d
			off2, off1 = off1, off
			pos2, pos1 = pos1, pp
		} else if d < d2 {
			d2, off2, pos2 = d, off, pp
		}
	}
	return vorOctave{distance: d2, color: HashFloatToFloat3(cell + off2), position: [4]float32{3: pos2 + cell}}
}

func (p *vorParams) distanceToEdge1D(coord float32) float32 {
	cell := floorf(coord)
	local := coord - cell
	mid := float32(HashFloatToFloat(cell) * p.Randomness)
	left := -1 + float32(HashFloatToFloat(cell-1)*p.Randomness)
	right := 1 + float32(HashFloatToFloat(cell+1)*p.Randomness)
	return minf(fabsf(float32((mid+left)/2)-local), fabsf(float32((mid+right)/2)-local))
}

func (p *vorParams) nSphereRadius1D(coord float32) float32 {
	cell := floorf(coord)
	local := coord - cell
	var closest, closestOff float32
	minDistance := float32(math.MaxFloat32)
	for i := -1; i <= 1; i++ {
		off := float32(i)
		pp := p.point1(cell, off)
		if d := fabsf(pp - local); d < minDistance {
			minDistance, closest, closestOff = d, pp, off
		}
	}
	minDistance = math.MaxFloat32
	var other float32
	for i := -1; i <= 1; i++ {
		if i == 0 {
			continue
		}
		off := float32(i) + closestOff
		pp := p.point1(cell, off)
		if d := fabsf(closest - pp); d < minDistance {
			minDistance, other = d, pp
		}
	}
	return fabsf(other-closest) / 2
}

func (p *vorParams) octave(coord [4]float32) vorOctave {
	smooth := p.Feature == VoronoiSmoothF1 && p.Smoothness != 0
	if p.n == 1 {
		switch {
		case p.Feature == VoronoiF2:
			return p.f2D(coord[3])
		case smooth:
			return p.smoothF1D(coord[3])
		default:
			return p.f1D(coord[3])
		}
	}
	switch {
	case p.Feature == VoronoiF2:
		return p.f2(coord)
	case smooth:
		return p.smoothF1(coord)
	default:
		return p.f1(coord)
	}
}

func (p *vorParams) scaled(coord [4]float32, s float32) [4]float32 {
	for i := range coord {
		coord[i] *= s
	}
	return coord
}

// fractal layers octaves of F1, F2 or Smooth F1 like fBM, lerping the positions.
func (p *vorParams) fractal(coord [4]float32) vorOctave {
	amplitude, maxAmplitude, scale := float32(1), float32(0), float32(1)
	var out vorOctave
	zeroInput := p.Detail == 0 || p.Roughness == 0
	for i := 0; float32(i) <= ceilf(p.Detail); i++ {
		oct := p.octave(p.scaled(coord, scale))
		if zeroInput {
			maxAmplitude = 1
			out = oct
			break
		}
		if float32(i) <= p.Detail {
			maxAmplitude += amplitude
			out.distance += float32(oct.distance * amplitude)
			out.color = vorAddScaled(out.color, oct.color, amplitude)
			for k := range out.position {
				out.position[k] = mixf(out.position[k], oct.position[k]/scale, amplitude)
			}
			scale *= p.Lacunarity
			amplitude *= p.Roughness
		} else if rem := p.Detail - floorf(p.Detail); rem != 0 {
			maxAmplitude = mixf(maxAmplitude, maxAmplitude+amplitude, rem)
			out.distance = mixf(out.distance, out.distance+float32(oct.distance*amplitude), rem)
			c := vorAddScaled(out.color, oct.color, amplitude)
			out.color = Vec3{mixf(out.color.X, c.X, rem), mixf(out.color.Y, c.Y, rem), mixf(out.color.Z, c.Z, rem)}
			for k := range out.position {
				out.position[k] = mixf(out.position[k], mixf(out.position[k], oct.position[k]/scale, amplitude), rem)
			}
		}
	}
	if p.Normalize {
		out.distance /= maxAmplitude * p.maxDistance
		out.color = Vec3{out.color.X / maxAmplitude, out.color.Y / maxAmplitude, out.color.Z / maxAmplitude}
	}
	for k := range out.position {
		out.position[k] = safeDivide(out.position[k], p.Scale)
	}
	return out
}

// vorAddScaled is a + b*s with each product rounded.
func vorAddScaled(a, b Vec3, s float32) Vec3 {
	return Vec3{a.X + float32(b.X*s), a.Y + float32(b.Y*s), a.Z + float32(b.Z*s)}
}

func (p *vorParams) fractalDistanceToEdge(coord [4]float32) float32 {
	amplitude, maxAmplitude, scale, distance := float32(1), p.maxDistance, float32(1), float32(8)
	zeroInput := p.Detail == 0 || p.Roughness == 0
	for i := 0; float32(i) <= ceilf(p.Detail); i++ {
		c := p.scaled(coord, scale)
		var d float32
		if p.n == 1 {
			d = p.distanceToEdge1D(c[3])
		} else {
			d = p.distanceToEdge(c)
		}
		if zeroInput {
			distance = d
			break
		}
		if float32(i) <= p.Detail {
			maxAmplitude = mixf(maxAmplitude, p.maxDistance/scale, amplitude)
			distance = mixf(distance, minf(distance, d/scale), amplitude)
			scale *= p.Lacunarity
			amplitude *= p.Roughness
		} else if rem := p.Detail - floorf(p.Detail); rem != 0 {
			lerpAmplitude := mixf(maxAmplitude, p.maxDistance/scale, amplitude)
			maxAmplitude = mixf(maxAmplitude, lerpAmplitude, rem)
			lerpDistance := mixf(distance, minf(distance, d/scale), amplitude)
			distance = mixf(distance, minf(distance, lerpDistance), rem)
		}
	}
	if p.Normalize {
		distance /= maxAmplitude
	}
	return distance
}

// VoronoiTexture evaluates the node at vector and w.
func VoronoiTexture(params VoronoiParams, vector Vec3, w float32) VoronoiResult {
	p := vorParams{VoronoiParams: params, n: params.Dimensions}
	if p.n < 1 || p.n > 4 {
		p.n = 3
	}
	p.Detail = clampf(p.Detail, 0, 15)
	p.Roughness = clampf(p.Roughness, 0, 1)
	p.Randomness = clampf(p.Randomness, 0, 1)
	p.Smoothness = clampf(p.Smoothness/2, 0, 0.5)
	vector = vector.Scale(p.Scale)
	w *= p.Scale
	var coord [4]float32
	switch p.n {
	case 1:
		coord[3] = w
	case 4:
		coord = [4]float32{vector.X, vector.Y, vector.Z, w}
	default:
		coord = [4]float32{vector.X, vector.Y, vector.Z}
	}
	half := 0.5 + float32(0.5*p.Randomness)
	switch p.Feature {
	case VoronoiDistanceToEdge:
		p.maxDistance = half
		return VoronoiResult{Distance: p.fractalDistanceToEdge(coord)}
	case VoronoiNSphereRadius:
		if p.n == 1 {
			return VoronoiResult{Radius: p.nSphereRadius1D(coord[3])}
		}
		return VoronoiResult{Radius: p.nSphereRadius(coord)}
	}
	f2 := float32(1)
	if p.Feature == VoronoiF2 {
		f2 = 2
	}
	if p.n == 1 {
		p.maxDistance = half * f2
	} else {
		p.maxDistance = p.distance([4]float32{}, [4]float32{half, half, half, half}) * f2
	}
	out := p.fractal(coord)
	return VoronoiResult{Distance: out.distance, Color: out.color, Position: Vec3{out.position[0], out.position[1], out.position[2]}, W: out.position[3]}
}
