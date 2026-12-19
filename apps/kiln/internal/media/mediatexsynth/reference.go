package mediatexsynth

import (
	"image"
	"math"
)

// The Go reference of the runtime shaders' sampling, which the tests hold the stochastic data to and the preview draws with. Each template spells the same steps.

// TriangleGrid returns the three vertices of the cell of Heitz and Neyret's triangle grid that holds uv, and their barycentric weights.
func TriangleGrid(u, v float64) (w [3]float64, verts [3][2]int32) {
	su, sv := u*GridScale, v*GridScale
	// Skew the plane so the equilateral grid becomes the unit square grid split along its anti-diagonals.
	kx, ky := su, 1.15470054*sv-0.57735027*su
	bx, by := math.Floor(kx), math.Floor(ky)
	fx, fy := kx-bx, ky-by
	b := [2]int32{int32(bx), int32(by)}
	if z := 1 - fx - fy; z > 0 {
		return [3]float64{z, fy, fx}, [3][2]int32{b, {b[0], b[1] + 1}, {b[0] + 1, b[1]}}
	}
	return [3]float64{fx + fy - 1, 1 - fy, 1 - fx}, [3][2]int32{{b[0] + 1, b[1] + 1}, {b[0] + 1, b[1]}, {b[0], b[1] + 1}}
}

// pcg2d is Jarzynski and Olano's 2D PCG hash.
func pcg2d(x, y uint32) (uint32, uint32) {
	const m, a = 1664525, 1013904223
	x, y = x*m+a, y*m+a
	x += y * m
	y += x * m
	x ^= x >> 16
	y ^= y >> 16
	x += y * m
	y += x * m
	x ^= x >> 16
	y ^= y >> 16
	return x, y
}

// VertexOffset is the random texture offset in [0, 1)^2 a grid vertex samples T at.
func VertexOffset(v [2]int32) (float64, float64) {
	x, y := pcg2d(uint32(v[0]), uint32(v[1]))
	return float64(x) / 4294967296, float64(y) / 4294967296
}

// Blend returns the variance-preserving blend of T's three samples around uv: the weighted sum of their deviations from the mean, divided by the weights' Euclidean norm, which keeps the Gaussian's spread where a plain weighted average would shrink it between vertices.
func (m *StochasticMap) Blend(u, v float64) [3]float64 {
	w, verts := TriangleGrid(u, v)
	var acc [3]float64
	for i, vert := range verts {
		ox, oy := VertexOffset(vert)
		s := m.sampleT(u+ox, v+oy)
		for c := range 3 {
			acc[c] += w[i] * (s[c] - GaussMean)
		}
	}
	norm := math.Sqrt(w[0]*w[0] + w[1]*w[1] + w[2]*w[2])
	for c := range acc {
		acc[c] = acc[c]/norm + GaussMean
	}
	return acc
}

// Lookup maps a blended Gaussian value through the LUT and back into the input's colour space.
func (m *StochasticMap) Lookup(g [3]float64) [3]float64 {
	L := float64(m.LUTWidth)
	var d [3]float64
	for k := range 3 {
		x := min(max(g[k], 0.5/L), 1-0.5/L)*L - 0.5
		i := int(math.Floor(x))
		f := x - float64(i)
		j := min(i+1, m.LUTWidth-1)
		d[k] = m.lut[3*i+k]*(1-f) + m.lut[3*j+k]*f
	}
	out := m.Origin
	for k := range 3 {
		for c := range 3 {
			out[c] += m.Axes[k][c] * d[k]
		}
	}
	return out
}

// Sample is what the shaders return at uv, in the input's encoding.
func (m *StochasticMap) Sample(u, v float64) [3]float64 { return m.Lookup(m.Blend(u, v)) }

// sampleT reads T with bilinear filtering and repeat wrapping at uv, v growing down the image.
func (m *StochasticMap) sampleT(u, v float64) [3]float64 {
	x, y := u*float64(m.w)-0.5, v*float64(m.h)-0.5
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	ix, iy := int(x0), int(y0)
	at := func(px, py int) [3]float64 {
		px, py = ((px%m.w)+m.w)%m.w, ((py%m.h)+m.h)%m.h
		i := 3 * (py*m.w + px)
		return [3]float64{m.t[i], m.t[i+1], m.t[i+2]}
	}
	a, b, c, d := at(ix, iy), at(ix+1, iy), at(ix, iy+1), at(ix+1, iy+1)
	var out [3]float64
	for k := range 3 {
		top := a[k]*(1-fx) + b[k]*fx
		bot := c[k]*(1-fx) + d[k]*fx
		out[k] = top*(1-fy) + bot*fy
	}
	return out
}

// Preview draws the stochastic tiling of m over repeat x repeat repetitions of the texture, one pixel per texel, as the shaders would at mip level 0.
func (m *StochasticMap) Preview(repeat int) image.Image {
	w, h := m.w*repeat, m.h*repeat
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := m.Sample((float64(x)+0.5)/float64(m.w), (float64(y)+0.5)/float64(m.h))
			i := img.PixOffset(x, y)
			for k := range 3 {
				img.Pix[i+k] = uint8(math.Round(min(max(c[k], 0), 1) * 255))
			}
			img.Pix[i+3] = 255
		}
	}
	return img
}
