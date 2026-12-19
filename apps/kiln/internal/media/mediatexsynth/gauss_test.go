package mediatexsynth

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// moments returns the mean, standard deviation, skewness and excess kurtosis of v.
func moments(v []float64) (mean, std, skew, kurt float64) {
	n := float64(len(v))
	for _, x := range v {
		mean += x
	}
	mean /= n
	var m2, m3, m4 float64
	for _, x := range v {
		d := x - mean
		m2 += d * d
		m3 += d * d * d
		m4 += d * d * d * d
	}
	m2, m3, m4 = m2/n, m3/n, m4/n
	return mean, math.Sqrt(m2), m3 / math.Pow(m2, 1.5), m4/(m2*m2) - 3
}

func channel(v []float64, k int) []float64 {
	out := make([]float64, 0, len(v)/3)
	for i := k; i < len(v); i += 3 {
		out = append(out, v[i])
	}
	return out
}

func variants() []StochasticOptions {
	return []StochasticOptions{
		{Decorrelate: true, LUTWidth: 256, Bits: 16},
		{Decorrelate: false, LUTWidth: 256, Bits: 16},
		{Decorrelate: true, LUTWidth: 128, Bits: 8},
	}
}

// TestGaussianizeMakesGaussian checks the first four moments of each channel of T for a skewed, correlated sample.
func TestGaussianizeMakesGaussian(t *testing.T) {
	src := skewedSample(96, 96, 2)
	for _, o := range variants() {
		t.Run(fmt.Sprintf("%+v", o), func(t *testing.T) {
			m, err := Gaussianize(src, o)
			if err != nil {
				t.Fatal(err)
			}
			for k := range 3 {
				_, _, inSkew, _ := moments(channel(toRGB(toPixels(src)), k))
				mean, std, skew, kurt := moments(channel(m.t, k))
				t.Logf("channel %d: mean %.4f std %.4f skew %.4f kurtosis %.4f (input skew %.3f)", k, mean, std, skew, kurt, inSkew)
				if math.Abs(mean-GaussMean) > 0.003 || math.Abs(std-GaussStd) > 0.004 || math.Abs(skew) > 0.03 || math.Abs(kurt) > 0.1 {
					t.Errorf("channel %d is not Gaussian: mean %v std %v skew %v kurtosis %v", k, mean, std, skew, kurt)
				}
			}
			mean, std := m.TMoments()
			for k := range 3 {
				if math.Abs(mean[k]-GaussMean) > 0.003 || math.Abs(std[k]-GaussStd) > 0.004 {
					t.Errorf("TMoments %v %v", mean, std)
				}
			}
		})
	}
}

func toRGB(p pixels) []float64 {
	out := make([]float64, 0, p.w*p.h*3)
	for y := range p.h {
		for x := range p.w {
			c := p.rgb(x, y)
			out = append(out, c[:]...)
		}
	}
	return out
}

// TestLUTReproducesHistogram maps every texel of T back through the LUT: the result's histogram must match the input's, channel by channel, and each pixel must come back close to itself.
func TestLUTReproducesHistogram(t *testing.T) {
	src := skewedSample(96, 96, 4)
	in := toRGB(toPixels(src))
	for _, o := range variants() {
		t.Run(fmt.Sprintf("%+v", o), func(t *testing.T) {
			m, err := Gaussianize(src, o)
			if err != nil {
				t.Fatal(err)
			}
			back := make([]float64, 0, len(in))
			var pixErr float64
			for i := 0; i < len(m.t); i += 3 {
				c := m.Lookup([3]float64{m.t[i], m.t[i+1], m.t[i+2]})
				back = append(back, c[:]...)
				for k := range 3 {
					pixErr += math.Abs(c[k] - in[i+k])
				}
			}
			pixErr /= float64(len(in))
			for k := range 3 {
				a, b := channel(in, k), channel(back, k)
				slices.Sort(a)
				slices.Sort(b)
				var mean, worst float64
				for i := range a {
					d := math.Abs(a[i] - b[i])
					mean += d
					worst = max(worst, d)
				}
				mean /= float64(len(a))
				t.Logf("channel %d: histogram error mean %.5f, worst quantile %.4f", k, mean, worst)
				if mean > 0.006 || worst > 0.15 {
					t.Errorf("channel %d histogram: mean error %v, worst %v", k, mean, worst)
				}
			}
			t.Logf("per-pixel round trip error %.5f", pixErr)
			if pixErr > 0.01 {
				t.Errorf("per-pixel round trip error %v", pixErr)
			}
		})
	}
}

// TestStochasticTilingPreservesHistogram samples the reference over many repetitions of a smooth sample, which bilinear filtering of T barely narrows: the variance-preserving blend keeps the input's mean and spread, which a plain weighted average of the three samples would lose between the grid's vertices.
func TestStochasticTilingPreservesHistogram(t *testing.T) {
	src := smoothSample(64, 64, 6)
	in := toRGB(toPixels(src))
	m, err := Gaussianize(src, StochasticOptions{Decorrelate: true})
	if err != nil {
		t.Fatal(err)
	}
	var out, naive []float64
	for y := range 200 {
		for x := range 200 {
			u, v := float64(x)*0.0371+0.013, float64(y)*0.0293+0.007
			c := m.Sample(u, v)
			out = append(out, c[:]...)
			w, verts := TriangleGrid(u, v)
			var g [3]float64
			for i, vert := range verts {
				ox, oy := VertexOffset(vert)
				s := m.sampleT(u+ox, v+oy)
				for k := range 3 {
					g[k] += w[i] * s[k]
				}
			}
			c = m.Lookup(g)
			naive = append(naive, c[:]...)
		}
	}
	for k := range 3 {
		inMean, inStd, _, _ := moments(channel(in, k))
		mean, std, _, _ := moments(channel(out, k))
		_, naiveStd, _, _ := moments(channel(naive, k))
		t.Logf("channel %d: input mean %.4f std %.4f; stochastic mean %.4f std %.4f; plain average std %.4f", k, inMean, inStd, mean, std, naiveStd)
		if math.Abs(mean-inMean) > 0.015 || std < 0.9*inStd || std > 1.1*inStd {
			t.Errorf("channel %d: tiled mean %v std %v, input %v %v", k, mean, std, inMean, inStd)
		}
		if naiveStd >= std {
			t.Errorf("channel %d: the plain average kept the spread (%v >= %v), so the test does not tell the blends apart", k, naiveStd, std)
		}
	}
}

func TestTriangleGridIsBarycentric(t *testing.T) {
	for i := range 2000 {
		u, v := hash01(i, 1, 9)*20-10, hash01(i, 2, 9)*20-10
		w, verts := TriangleGrid(u, v)
		su, sv := u*GridScale, v*GridScale
		kx, ky := su, 1.15470054*sv-0.57735027*su
		var px, py, sum float64
		for j := range 3 {
			if w[j] < -1e-12 {
				t.Fatalf("(%v, %v): negative weight %v", u, v, w)
			}
			sum += w[j]
			px += w[j] * float64(verts[j][0])
			py += w[j] * float64(verts[j][1])
		}
		if math.Abs(sum-1) > 1e-9 || math.Abs(px-kx) > 1e-9 || math.Abs(py-ky) > 1e-9 {
			t.Fatalf("(%v, %v): weights %v of %v rebuild (%v, %v), want (%v, %v)", u, v, w, verts, px, py, kx, ky)
		}
	}
}

func TestPrincipalAxes(t *testing.T) {
	var col [][3]float64
	for i := range 4000 {
		a, b := hash01(i, 1, 1)-0.5, (hash01(i, 2, 1)-0.5)*0.2
		col = append(col, [3]float64{0.5 + a + b, 0.4 + a - b, 0.3 + a})
	}
	mean, axes := principalAxes(col)
	if math.Abs(mean[0]-0.5) > 0.02 {
		t.Fatalf("mean %v", mean)
	}
	for i := range 3 {
		for j := range 3 {
			want := 0.0
			if i == j {
				want = 1
			}
			if d := dot3(axes[i], axes[j]); math.Abs(d-want) > 1e-9 {
				t.Fatalf("axes %v are not orthonormal", axes)
			}
		}
	}
	diag := 1 / math.Sqrt(3)
	if math.Abs(axes[0][0]-diag) > 0.02 || math.Abs(axes[0][1]-diag) > 0.02 || math.Abs(axes[0][2]-diag) > 0.02 {
		t.Fatalf("first axis %v, want the grey diagonal", axes[0])
	}
}

func TestGaussianizeRejects(t *testing.T) {
	src := skewedSample(8, 8, 1)
	for _, o := range []StochasticOptions{{LUTWidth: 8}, {LUTWidth: 9000}, {Bits: 12}} {
		if _, err := Gaussianize(src, o); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
}
