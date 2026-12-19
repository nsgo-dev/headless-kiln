package mediatexsynth

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
)

// Stochastic tiling constants. T's values are Gaussian with mean GaussMean and standard deviation GaussStd, so 99.7% of them fall in [0, 1] and the rest are clamped.
const (
	GaussMean = 0.5
	GaussStd  = 1.0 / 6
	// GridScale is how many triangle-grid cells span one repetition of the texture, the 2*sqrt(3) of Heitz and Neyret's reference implementation.
	GridScale = 3.4641016151377544

	StochasticMinLUT     = 16
	StochasticMaxLUT     = 4096
	StochasticDefaultLUT = 256
)

// StochasticOptions configures Gaussianize.
type StochasticOptions struct {
	// Decorrelate transforms colours into their principal axes before Gaussianizing each channel, so the three channels blend independently as the paper assumes.
	Decorrelate bool
	// LUTWidth is the number of texels of the inverse histogram lookup table.
	LUTWidth int
	// Bits is 8 or 16, the depth of the T and LUT PNGs.
	Bits int
}

// StochasticMap is one map Gaussianized for stochastic tiling: T, whose channels hold the rank of each pixel's decorrelated value mapped onto a Gaussian, and the LUT that maps a blended Gaussian value back onto the input's histogram. The value a shader returns is Origin + sum over k of Axes[k] * LUT_k(G_k).
type StochasticMap struct {
	Gauss image.Image
	LUT   image.Image
	// Origin and Axes undo the decorrelation and the range normalization; without decorrelation Axes are the unit vectors and Origin is zero.
	Origin       [3]float64
	Axes         [3][3]float64
	Decorrelated bool
	LUTWidth     int
	Bits         int

	w, h int
	t    []float64 // T as stored, three per pixel
	lut  []float64 // the LUT as stored, three per texel
}

// Gaussianize builds the stochastic tiling data of img, whose alpha is ignored.
func Gaussianize(img image.Image, o StochasticOptions) (*StochasticMap, error) {
	if o.LUTWidth == 0 {
		o.LUTWidth = StochasticDefaultLUT
	}
	if o.Bits == 0 {
		o.Bits = 16
	}
	if o.LUTWidth < StochasticMinLUT || o.LUTWidth > StochasticMaxLUT {
		return nil, fmt.Errorf("media: texsynth LUT width must be %d to %d, got %d", StochasticMinLUT, StochasticMaxLUT, o.LUTWidth)
	}
	if o.Bits != 8 && o.Bits != 16 {
		return nil, fmt.Errorf("media: texsynth bits must be 8 or 16, got %d", o.Bits)
	}
	p := toPixels(img)
	n := p.w * p.h
	if n < 2 {
		return nil, fmt.Errorf("media: texsynth input must have at least 2 pixels")
	}
	col := make([][3]float64, n)
	for i := range n {
		col[i] = p.rgb(i%p.w, i/p.w)
	}

	m := &StochasticMap{Decorrelated: o.Decorrelate, LUTWidth: o.LUTWidth, Bits: o.Bits, w: p.w, h: p.h}
	axes := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	var mean [3]float64
	if o.Decorrelate {
		mean, axes = principalAxes(col)
	}
	// d holds each pixel's coordinates along the axes, normalized to [0, 1] per channel.
	d := make([][3]float64, n)
	for k := range 3 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, c := range col {
			v := dot3(axes[k], sub3(c, mean))
			d[i][k] = v
			lo, hi = min(lo, v), max(hi, v)
		}
		span := hi - lo
		if span < 1e-9 {
			span = 1
		}
		for i := range d {
			d[i][k] = (d[i][k] - lo) / span
		}
		for c := range 3 {
			m.Origin[c] += axes[k][c] * lo
			m.Axes[k][c] = axes[k][c] * span
		}
	}
	for c := range 3 {
		m.Origin[c] += mean[c]
	}

	maxV := float64(uint(1)<<o.Bits - 1)
	quant := func(v float64) float64 { return math.Round(min(max(v, 0), 1)*maxV) / maxV }
	m.t = make([]float64, n*3)
	m.lut = make([]float64, o.LUTWidth*3)
	order := make([]int, n)
	sorted := make([]float64, n)
	for k := range 3 {
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int {
			if c := cmp.Compare(d[a][k], d[b][k]); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		for r, i := range order {
			u := (float64(r) + 0.5) / float64(n)
			m.t[3*i+k] = quant(GaussMean + GaussStd*math.Sqrt2*math.Erfinv(2*u-1))
			sorted[r] = d[i][k]
		}
		for i := range o.LUTWidth {
			g := (float64(i) + 0.5) / float64(o.LUTWidth)
			u := 0.5 * math.Erfc(-(g-GaussMean)/(GaussStd*math.Sqrt2))
			r := min(max(int(u*float64(n)), 0), n-1)
			m.lut[3*i+k] = quant(sorted[r])
		}
	}
	m.Gauss = rgbImage(m.t, p.w, p.h, o.Bits)
	m.LUT = rgbImage(m.lut, o.LUTWidth, 1, o.Bits)
	return m, nil
}

// rgbImage stores three values in [0, 1] per pixel as an opaque image of the given depth.
func rgbImage(v []float64, w, h, bits int) image.Image {
	out := newPixels(w, h, bits == 16)
	for i := range w * h {
		for c := range 3 {
			out.pix[4*i+c] = uint16(math.Round(v[3*i+c] * 65535))
		}
		out.pix[4*i+3] = 65535
	}
	return out.image()
}

// principalAxes returns the mean of col and its covariance's eigenvectors, largest eigenvalue first, each signed so its largest component is positive.
func principalAxes(col [][3]float64) ([3]float64, [3][3]float64) {
	var mean [3]float64
	for _, c := range col {
		mean = add3(mean, c)
	}
	for k := range mean {
		mean[k] /= float64(len(col))
	}
	var cov [3][3]float64
	for _, c := range col {
		d := sub3(c, mean)
		for a := range 3 {
			for b := range 3 {
				cov[a][b] += d[a] * d[b]
			}
		}
	}
	vals, vecs := jacobiEigen(cov)
	idx := []int{0, 1, 2}
	slices.SortStableFunc(idx, func(a, b int) int { return cmp.Compare(vals[b], vals[a]) })
	var axes [3][3]float64
	for k, i := range idx {
		v := [3]float64{vecs[0][i], vecs[1][i], vecs[2][i]}
		big := 0
		for c := 1; c < 3; c++ {
			if math.Abs(v[c]) > math.Abs(v[big])+1e-12 {
				big = c
			}
		}
		if v[big] < 0 {
			v = [3]float64{-v[0], -v[1], -v[2]}
		}
		axes[k] = v
	}
	return mean, axes
}

// jacobiEigen diagonalizes the symmetric matrix a by cyclic Jacobi rotations, returning its eigenvalues and the eigenvectors as the columns of the second result.
func jacobiEigen(a [3][3]float64) ([3]float64, [3][3]float64) {
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 64 {
		off := a[0][1]*a[0][1] + a[0][2]*a[0][2] + a[1][2]*a[1][2]
		if off < 1e-30 {
			break
		}
		for p := range 2 {
			for q := p + 1; q < 3; q++ {
				if math.Abs(a[p][q]) < 1e-300 {
					continue
				}
				theta := (a[q][q] - a[p][p]) / (2 * a[p][q])
				t := math.Copysign(1, theta) / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range 3 {
					akp, akq := a[k][p], a[k][q]
					a[k][p], a[k][q] = c*akp-s*akq, s*akp+c*akq
				}
				for k := range 3 {
					apk, aqk := a[p][k], a[q][k]
					a[p][k], a[q][k] = c*apk-s*aqk, s*apk+c*aqk
				}
				for k := range 3 {
					vkp, vkq := v[k][p], v[k][q]
					v[k][p], v[k][q] = c*vkp-s*vkq, s*vkp+c*vkq
				}
			}
		}
	}
	return [3]float64{a[0][0], a[1][1], a[2][2]}, v
}

func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func sub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}
func add3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}
