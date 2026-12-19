package sceneplanetgen

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// seaLevelSamples is how many evenly spread directions fix the noise level the ocean fills to; enough that coverage lands within about half a percent of the requested ratio, and independent of the tile grid, so changing -level or -tile-res keeps the coastlines.
const seaLevelSamples = 16384

// Field is a planet's relief: a pure function of direction, so every face, tile and LOD that meets at a direction sees the same height there.
type Field struct {
	opts  Options
	seed  uint64
	seaH  float64 // sea level as a fraction of MaxElevation
	sea   float64 // noise value at the sea level
	lo    float64 // noise value mapped to the radius
	hi    float64 // noise value mapped to the radius plus MaxElevation
	eps   float64 // angular step of the normal and concavity stencil, in radians
	ocean bool
}

func newField(o Options) *Field {
	f := &Field{opts: o, seed: uint64(o.Seed)*0x9E3779B97F4A7C15 + 0x2545F4914F6CDD1D}
	f.eps = math.Pi / 4 / float64(o.faceCells())
	vals := make([]float64, seaLevelSamples)
	golden := math.Pi * (3 - math.Sqrt(5))
	for k := range vals {
		y := 1 - 2*(float64(k)+0.5)/seaLevelSamples
		r := math.Sqrt(1 - y*y)
		phi := golden * float64(k)
		vals[k] = f.noise([3]float64{r * math.Cos(phi), y, r * math.Sin(phi)})
	}
	slices.Sort(vals)
	span := vals[len(vals)-1] - vals[0]
	f.lo = vals[0] - 0.05*span
	f.hi = vals[len(vals)-1] + 0.05*span
	f.sea = f.lo
	if o.Ocean > 0 {
		f.ocean = true
		f.seaH = o.SeaLevel
		f.sea = vals[min(int(math.Round(o.Ocean*seaLevelSamples)), seaLevelSamples-1)]
	}
	return f
}

// noise is the raw relief at unit direction d: fBm, plus ridges on land with Noise ridged.
func (f *Field) noise(d [3]float64) float64 {
	o := f.opts
	p := scale(d, o.Frequency)
	n := fbm3(p, o.Octaves, o.Roughness, f.seed)
	if o.Noise == NoiseRidged {
		q := [3]float64{p[0]*2.1 + 17.3, p[1]*2.1 - 4.9, p[2]*2.1 + 8.2}
		n += 0.6 * ridged3(q, o.Octaves, o.Roughness, f.seed^0xA24BAED4963EE407) * sceneproctex.Smoothstep(-0.05, 0.3, n)
	}
	return n
}

// Height01 is the surface at unit direction d as a fraction of MaxElevation above Radius, in [0, 1]: the ocean floor below the sea level fraction and land above it.
func (f *Field) Height01(d [3]float64) float64 {
	n := f.noise(d)
	if f.ocean && n < f.sea {
		u := math.Max(0, (n-f.lo)/(f.sea-f.lo))
		return f.seaH * u
	}
	t := math.Min(1, (n-f.sea)/(f.hi-f.sea))
	return f.seaH + (1-f.seaH)*math.Pow(math.Max(t, 0), 1.25)
}

// SeaLevel01 is the sea level as a fraction of MaxElevation, 0 without an ocean.
func (f *Field) SeaLevel01() float64 { return f.seaH }

// Radius is the distance from the planet's centre to the surface at unit direction d.
func (f *Field) Radius(d [3]float64) float64 {
	return f.opts.Radius + f.opts.MaxElevation*f.Height01(d)
}

// surfaceSample is what a vertex needs from the field at one direction.
type surfaceSample struct {
	pos       [3]float64
	normal    [3]float64
	h01       float64
	slope     float64 // angle between the normal and the radial direction over 90 degrees
	concavity float64 // in [-1, 1]; positive in hollows
	latitude  float64 // 0 at the equator, 1 at the poles
}

// sample evaluates the field and its local shape at unit direction d. The normal and concavity come from a stencil in a tangent frame of d alone, never of the face grid, so neighbouring faces agree on them along their shared edges.
func (f *Field) sample(d [3]float64) surfaceSample {
	helper := [3]float64{0, 1, 0}
	if math.Abs(d[1]) > 0.9 {
		helper = [3]float64{1, 0, 0}
	}
	t1 := unit(cross(helper, d))
	t2 := cross(d, t1)
	at := func(t [3]float64, k float64) ([3]float64, float64) {
		dd := unit([3]float64{d[0] + k*t[0], d[1] + k*t[1], d[2] + k*t[2]})
		h := f.Height01(dd)
		return scale(dd, f.opts.Radius+f.opts.MaxElevation*h), h
	}
	h := f.Height01(d)
	r := f.opts.Radius + f.opts.MaxElevation*h
	pe, he := at(t1, f.eps)
	pw, hw := at(t1, -f.eps)
	pn, hn := at(t2, f.eps)
	ps, hs := at(t2, -f.eps)
	n := unit(cross(sub(pe, pw), sub(pn, ps)))
	if dot(n, d) <= 0 {
		n = d
	}
	slope := math.Acos(math.Min(1, math.Max(-1, dot(n, d)))) / (math.Pi / 2)
	lap := (he + hw + hn + hs - 4*h) * f.opts.MaxElevation
	conc := math.Tanh(2 * lap / (f.opts.Radius * f.eps))
	lat := math.Asin(math.Min(1, math.Max(-1, d[1]))) / (math.Pi / 2)
	return surfaceSample{
		pos:       scale(d, r),
		normal:    n,
		h01:       h,
		slope:     math.Min(1, slope),
		concavity: conc,
		latitude:  math.Abs(lat),
	}
}

// fbm3 is fractal Brownian motion of gradient noise over octaves, each at twice the frequency and gain times the amplitude of the last, normalized by the amplitudes' sum.
func fbm3(p [3]float64, octaves int, gain float64, seed uint64) float64 {
	sum, amp, norm, freq := 0.0, 1.0, 0.0, 1.0
	for o := range octaves {
		sum += amp * scenesculpt.InternalPerlin3(p[0]*freq, p[1]*freq, p[2]*freq, seed+uint64(o)*0xD1B54A32D192ED03)
		norm += amp
		amp *= gain
		freq *= 2
	}
	return sum / norm
}

// ridged3 is ridged multifractal noise in [0, 1]: sharp crests where the gradient noise crosses zero, each octave weighted by the one before so ridges branch from ridges.
func ridged3(p [3]float64, octaves int, gain float64, seed uint64) float64 {
	sum, amp, norm, freq, weight := 0.0, 1.0, 0.0, 1.0, 1.0
	for o := range octaves {
		v := 1 - math.Abs(scenesculpt.InternalPerlin3(p[0]*freq, p[1]*freq, p[2]*freq, seed+uint64(o)*0xD1B54A32D192ED03))
		v *= v * weight
		weight = math.Min(1, math.Max(0, 2*v))
		sum += amp * v
		norm += amp
		amp *= gain
		freq *= 2
	}
	return sum / norm
}
