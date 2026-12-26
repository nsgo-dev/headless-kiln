package scenevertex

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FFT ocean after Tessendorf's "Simulating Ocean Water" (2001), with the options of Blender's Ocean modifier as its manual describes them: a seeded wave spectrum on a periodic grid of wavenumbers, advanced in time by the depth-aware dispersion relation and turned into height, choppy horizontal displacement, slopes and the displacement Jacobian by inverse FFTs. Unlike kiln gen mesh water's handful of Gerstner waves, every grid wavenumber carries energy, and the grid's period makes every output tile exactly.

// OceanSpectrum names the wave spectrum the ocean is seeded from.
type OceanSpectrum string

const (
	OceanSpectrumPhillips         OceanSpectrum = "phillips"
	OceanSpectrumPiersonMoskowitz OceanSpectrum = "pierson-moskowitz"
	OceanSpectrumJONSWAP          OceanSpectrum = "jonswap"
)

// OceanSpectra lists the accepted spectrum names.
func OceanSpectra() []string {
	return []string{string(OceanSpectrumPhillips), string(OceanSpectrumPiersonMoskowitz), string(OceanSpectrumJONSWAP)}
}

// Defaults follow Blender's Ocean modifier where it has the parameter.
const (
	DefaultOceanResolution    = 64
	MinOceanResolution        = 8
	MaxOceanResolution        = 1024
	DefaultOceanSpatialSize   = 50.0
	DefaultOceanSize          = 1.0
	DefaultOceanWindVelocity  = 30.0
	DefaultOceanChoppiness    = 1.0
	DefaultOceanDepth         = 200.0
	DefaultOceanDamping       = 0.5
	DefaultOceanWaveScale     = 1.0
	DefaultOceanSmallestWave  = 0.01
	DefaultOceanFetch         = 120.0
	DefaultOceanSharpenPeak   = 3.3
	DefaultOceanFoamCoverage  = 0.75
	oceanGravity              = 9.81
	oceanPhillipsConstant     = 0.0081
	oceanJONSWAPMaxSharpening = 7.0
)

// OceanOptions configures an ocean simulation. Lengths are metres, the wave direction radians, the fetch kilometres.
type OceanOptions struct {
	Resolution    int
	SpatialSize   float64
	Size          float64
	WindVelocity  float64
	WaveAlignment float64
	WaveDirection float64
	Choppiness    float64
	Depth         float64
	Damping       float64
	WaveScale     float64
	SmallestWave  float64
	Fetch         float64
	SharpenPeak   float64
	Spectrum      OceanSpectrum
	Seed          int64
	// LoopPeriod, when > 0, rounds every wave's angular frequency to a nonzero multiple of 2*pi/LoopPeriod, so the surface at time t+LoopPeriod equals the surface at t.
	LoopPeriod float64
}

// DefaultOceanOptions returns Blender's Ocean modifier defaults on a 64x64 grid.
func DefaultOceanOptions() OceanOptions {
	return OceanOptions{
		Resolution:   DefaultOceanResolution,
		SpatialSize:  DefaultOceanSpatialSize,
		Size:         DefaultOceanSize,
		WindVelocity: DefaultOceanWindVelocity,
		Choppiness:   DefaultOceanChoppiness,
		Depth:        DefaultOceanDepth,
		Damping:      DefaultOceanDamping,
		WaveScale:    DefaultOceanWaveScale,
		SmallestWave: DefaultOceanSmallestWave,
		Fetch:        DefaultOceanFetch,
		SharpenPeak:  DefaultOceanSharpenPeak,
		Spectrum:     OceanSpectrumPhillips,
	}
}

func (o OceanOptions) Validate() error {
	finite := func(name string, v float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s must be finite, got %v", name, v)
		}
		return nil
	}
	if o.Resolution < MinOceanResolution || o.Resolution > MaxOceanResolution || o.Resolution&(o.Resolution-1) != 0 {
		return fmt.Errorf("resolution must be a power of two in [%d, %d], got %d", MinOceanResolution, MaxOceanResolution, o.Resolution)
	}
	for _, c := range []struct {
		name string
		v    float64
	}{{"spatial size", o.SpatialSize}, {"size", o.Size}, {"wind velocity", o.WindVelocity}, {"wave alignment", o.WaveAlignment}, {"wave direction", o.WaveDirection}, {"choppiness", o.Choppiness}, {"depth", o.Depth}, {"damping", o.Damping}, {"wave scale", o.WaveScale}, {"smallest wave", o.SmallestWave}, {"fetch", o.Fetch}, {"sharpen peak", o.SharpenPeak}, {"loop period", o.LoopPeriod}} {
		if err := finite(c.name, c.v); err != nil {
			return err
		}
	}
	switch {
	case o.SpatialSize <= 0:
		return fmt.Errorf("spatial size must be > 0, got %v", o.SpatialSize)
	case o.Size <= 0:
		return fmt.Errorf("size must be > 0, got %v", o.Size)
	case o.WindVelocity < 0:
		return fmt.Errorf("wind velocity must be >= 0, got %v", o.WindVelocity)
	case o.WaveAlignment < 0:
		return fmt.Errorf("wave alignment must be >= 0, got %v", o.WaveAlignment)
	case o.Choppiness < 0:
		return fmt.Errorf("choppiness must be >= 0, got %v", o.Choppiness)
	case o.Depth <= 0:
		return fmt.Errorf("depth must be > 0, got %v", o.Depth)
	case o.Damping < 0 || o.Damping > 1:
		return fmt.Errorf("damping must be in [0, 1], got %v", o.Damping)
	case o.WaveScale < 0:
		return fmt.Errorf("wave scale must be >= 0, got %v", o.WaveScale)
	case o.SmallestWave < 0:
		return fmt.Errorf("smallest wave must be >= 0, got %v", o.SmallestWave)
	case o.Fetch <= 0:
		return fmt.Errorf("fetch must be > 0, got %v", o.Fetch)
	case o.SharpenPeak < 1 || o.SharpenPeak > oceanJONSWAPMaxSharpening:
		return fmt.Errorf("sharpen peak must be in [1, %v], got %v", oceanJONSWAPMaxSharpening, o.SharpenPeak)
	case o.LoopPeriod < 0:
		return fmt.Errorf("loop period must be >= 0, got %v", o.LoopPeriod)
	}
	switch o.Spectrum {
	case OceanSpectrumPhillips, OceanSpectrumPiersonMoskowitz, OceanSpectrumJONSWAP:
	default:
		return fmt.Errorf("unknown spectrum %q (want phillips, pierson-moskowitz or jonswap)", o.Spectrum)
	}
	return nil
}

// Ocean holds the seeded initial spectrum and per-wavenumber constants; Evaluate is a pure function of time.
type Ocean struct {
	opts       OceanOptions
	n          int
	fft        *oceanFFT
	h0         []complex128
	neg        []int // grid index of -k
	omega      []float64
	kx, kz, kk []float64
	bufs       [4][]complex128
}

// NewOcean seeds an ocean from opts. Each wavenumber k = 2*pi*(mx, mz)/SpatialSize of the grid gets a complex Gaussian amplitude whose expected power is the directional spectrum F(k) * D(theta) / k over the grid cell's area, halved because h(k) and the conjugate of h(-k) both carry it, so the height variance equals the integral of the spectrum the grid resolves; D spreads the omnidirectional spectrum over directions with oceanDirection, normalized to integrate to one. Angular frequencies follow the finite-depth dispersion relation w^2 = g k tanh(k depth) (as Blender's ocean also does, see TestOceanDispersionMatchesBlender). The constant and Nyquist wavenumbers stay at rest, so every field is real and mean-free.
func NewOcean(opts OceanOptions) (*Ocean, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("ocean: %w", err)
	}
	n := opts.Resolution
	fft, err := newOceanFFT(n)
	if err != nil {
		return nil, fmt.Errorf("ocean: %w", err)
	}
	o := &Ocean{
		opts: opts, n: n, fft: fft,
		h0: make([]complex128, n*n), neg: make([]int, n*n), omega: make([]float64, n*n),
		kx: make([]float64, n*n), kz: make([]float64, n*n), kk: make([]float64, n*n),
	}
	for b := range o.bufs {
		o.bufs[b] = make([]complex128, n*n)
	}
	dk := 2 * math.Pi / opts.SpatialSize
	windX, windZ := math.Cos(opts.WaveDirection), math.Sin(opts.WaveDirection)
	dirNorm := oceanDirectionNorm(opts.WaveAlignment, opts.Damping)
	loopStep := 0.0
	if opts.LoopPeriod > 0 {
		loopStep = 2 * math.Pi / opts.LoopPeriod
	}
	for j := range n {
		mz := oceanCycles(j, n)
		for i := range n {
			mx := oceanCycles(i, n)
			idx := j*n + i
			o.neg[idx] = ((n-j)%n)*n + (n-i)%n
			kx, kz := dk*float64(mx), dk*float64(mz)
			k := math.Hypot(kx, kz)
			o.kx[idx], o.kz[idx], o.kk[idx] = kx, kz, k
			if k == 0 {
				continue
			}
			w := math.Sqrt(oceanGravity * k * math.Tanh(k*opts.Depth))
			if loopStep > 0 {
				w = max(1, math.Round(w/loopStep)) * loopStep
			}
			o.omega[idx] = w
			if mx == -n/2 || mz == -n/2 {
				continue
			}
			// Evaluate pairs h0(k) with exp(i(k.x + wt)), a wave travelling along -k.
			cosTravel := -(kx*windX + kz*windZ) / k
			psi := o.spectrum(k) * oceanDirection(cosTravel, opts.WaveAlignment, opts.Damping) / (dirNorm * 2 * math.Pi * k)
			amp := opts.WaveScale * math.Sqrt(psi*dk*dk/4)
			if amp == 0 || math.IsNaN(amp) {
				continue
			}
			g1, g2 := oceanGaussPair(opts.Seed, mx, mz)
			o.h0[idx] = complex(g1*amp, g2*amp)
		}
	}
	return o, nil
}

// oceanCycles maps FFT index m to its signed cycles per tile in [-n/2, n/2).
func oceanCycles(m, n int) int {
	if m < n/2 {
		return m
	}
	return m - n
}

// spectrum returns the omnidirectional wavenumber spectrum F(k) (m^3), with variance = integral of F dk.
func (o *Ocean) spectrum(k float64) float64 {
	v := o.opts.WindVelocity
	if v <= 0 {
		return 0
	}
	g := oceanGravity
	var f float64
	switch o.opts.Spectrum {
	case OceanSpectrumPhillips:
		l := v * v / g
		f = oceanPhillipsConstant / 2 * math.Pow(k, -3) * math.Exp(-1/(k*l*k*l))
	default:
		th := math.Tanh(k * o.opts.Depth)
		w := math.Sqrt(g * k * th)
		dwdk := g * (th + k*o.opts.Depth*(1-th*th)) / (2 * w)
		var alpha, wp, gamma float64
		if o.opts.Spectrum == OceanSpectrumJONSWAP {
			fetch := o.opts.Fetch * 1000
			alpha = 0.076 * math.Pow(v*v/(fetch*g), 0.22)
			wp = 22 * math.Cbrt(g*g/(v*fetch))
			gamma = o.opts.SharpenPeak
		} else {
			alpha = oceanPhillipsConstant
			wp = 0.87 * g / v
			gamma = 1
		}
		s := alpha * g * g * math.Pow(w, -5) * math.Exp(-1.25*math.Pow(wp/w, 4))
		if gamma > 1 {
			sigma := 0.07
			if w > wp {
				sigma = 0.09
			}
			d := (w - wp) / (sigma * wp)
			s *= math.Pow(gamma, math.Exp(-d*d/2))
		}
		f = s * dwdk
	}
	if l := o.opts.SmallestWave; l > 0 {
		f *= math.Exp(-k * k * l * l)
	}
	return f
}

// oceanDirection is the share of spectral energy kept by a wave travelling at angle theta to the wind, given cos(theta): |cos(theta)|^alignment, so alignment 0 spreads waves evenly over all directions and larger values gather them along the wind's axis, times 1 - damping for waves travelling against the wind, which the Blender manual describes as damping out the inter-reflected waves.
func oceanDirection(cosTheta, alignment, damping float64) float64 {
	d := math.Pow(math.Abs(cosTheta), alignment)
	if cosTheta < 0 {
		d *= 1 - damping
	}
	return d
}

// OceanDirectionNorm is the mean share of a wave's energy the alignment and damping keep over all directions, which NewOcean divides the spread by.
func OceanDirectionNorm(alignment, damping float64) float64 {
	return oceanDirectionNorm(alignment, damping)
}

// oceanDirectionNorm is the mean of oceanDirection over all angles, so alignment and damping shape the waves without draining their energy.
func oceanDirectionNorm(alignment, damping float64) float64 {
	meanAbsCos := math.Gamma((alignment+1)/2) / (math.Sqrt(math.Pi) * math.Gamma(alignment/2+1))
	norm := meanAbsCos * (2 - damping) / 2
	if norm <= 0 {
		return 1
	}
	return norm
}

// oceanGaussPair draws two standard normal values keyed by seed and wavenumber with splitmix64 and Box-Muller.
func oceanGaussPair(seed int64, nx, nz int) (float64, float64) {
	mix := func(z uint64) uint64 {
		z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
		z = (z ^ (z >> 27)) * 0x94D049BB133111EB
		return z ^ (z >> 31)
	}
	// Hashing the key before stepping keeps related keys (such as -1 against the golden-ratio increment) from landing on degenerate states.
	state := mix(uint64(seed) + mix(uint64(uint32(int32(nx)))<<32|uint64(uint32(int32(nz)))))
	next := func() float64 {
		state += 0x9E3779B97F4A7C15
		return (float64(mix(state)>>11) + 1) / (1 << 53) // (0, 1]
	}
	u1, u2 := next(), next()
	r := math.Sqrt(-2 * math.Log(u1))
	s, c := math.Sincos(2 * math.Pi * u2)
	return r * c, r * s
}

// OceanField is the ocean sampled on its n x n grid at one time, row-major with rows along +z. Horizontal quantities are in world metres (scaled by Size); heights are not scaled by Size.
type OceanField struct {
	N int
	// Length is the world period of the tile, SpatialSize * Size.
	Length         float64
	Height         []float64
	DispX, DispZ   []float64
	SlopeX, SlopeZ []float64
	// JacobianMinus is the smaller eigenvalue of the horizontal displacement Jacobian: 1 on flat water, <= 0 where the surface folds over.
	JacobianMinus []float64
}

// Evaluate samples the ocean at time t in seconds.
func (o *Ocean) Evaluate(t float64) *OceanField {
	n := o.n
	b0, b1, b2, b3 := o.bufs[0], o.bufs[1], o.bufs[2], o.bufs[3]
	for idx := range o.h0 {
		k := o.kk[idx]
		if k == 0 {
			b0[idx], b1[idx], b2[idx], b3[idx] = 0, 0, 0, 0
			continue
		}
		s, c := math.Sincos(o.omega[idx] * t)
		hm := o.h0[o.neg[idx]]
		// h(k,t) = h0(k) e^{iwt} + conj(h0(-k)) e^{-iwt} is Hermitian, so each field below is real and two share one complex transform.
		h := o.h0[idx]*complex(c, s) + complex(real(hm), -imag(hm))*complex(c, -s)
		kx, kz := o.kx[idx], o.kz[idx]
		ih := complex(-imag(h), real(h)) // i*h
		dx := ih * complex(kx/k, 0)
		dz := ih * complex(kz/k, 0)
		sx := ih * complex(kx, 0)
		sz := ih * complex(kz, 0)
		dxx := h * complex(-kx*kx/k, 0)
		dzz := h * complex(-kz*kz/k, 0)
		dxz := h * complex(-kx*kz/k, 0)
		b0[idx] = h + complex(-imag(dx), real(dx))
		b1[idx] = dz + complex(-imag(sx), real(sx))
		b2[idx] = sz + complex(-imag(dxx), real(dxx))
		b3[idx] = dzz + complex(-imag(dxz), real(dxz))
	}
	for _, b := range o.bufs {
		o.fft.transform2D(b, true)
	}
	lambda := o.opts.Choppiness
	size := o.opts.Size
	f := &OceanField{
		N: n, Length: o.opts.SpatialSize * size,
		Height: make([]float64, n*n), DispX: make([]float64, n*n), DispZ: make([]float64, n*n),
		SlopeX: make([]float64, n*n), SlopeZ: make([]float64, n*n),
		JacobianMinus: make([]float64, n*n),
	}
	for idx := range f.Height {
		f.Height[idx] = real(b0[idx])
		f.DispX[idx] = lambda * size * imag(b0[idx])
		f.DispZ[idx] = lambda * size * real(b1[idx])
		f.SlopeX[idx] = imag(b1[idx]) / size
		f.SlopeZ[idx] = real(b2[idx]) / size
		jxx := 1 + lambda*imag(b2[idx])
		jzz := 1 + lambda*real(b3[idx])
		jxz := lambda * imag(b3[idx])
		f.JacobianMinus[idx] = 0.5*(jxx+jzz) - math.Sqrt(0.25*(jxx-jzz)*(jxx-jzz)+jxz*jxz)
	}
	return f
}

// OceanFoam maps the smaller Jacobian eigenvalue to foam: none where the surface is not compressed below coverage, full where it folds over (eigenvalue <= 0).
func OceanFoam(jminus, coverage float64) float64 {
	if coverage <= 0 {
		if jminus < 0 {
			return 1
		}
		return 0
	}
	return scenesculpt.ClampF64((coverage-jminus)/coverage, 0, 1)
}

// MaxDisplacement returns the largest absolute height, or with xyz also horizontal displacement, in the field.
func (f *OceanField) MaxDisplacement(xyz bool) float64 {
	m := 0.0
	for i := range f.Height {
		m = math.Max(m, math.Abs(f.Height[i]))
		if xyz {
			m = math.Max(m, math.Max(math.Abs(f.DispX[i]), math.Abs(f.DispZ[i])))
		}
	}
	return m
}

func oceanUnit16(v, rng float64) uint16 {
	if rng <= 0 {
		return 32768
	}
	return uint16(math.Round(scenesculpt.ClampF64(v/rng*0.5+0.5, 0, 1) * 65535))
}

// DisplacementMap encodes displacement in 16 bits as v/rng*0.5+0.5: with xyz RGB = (x, height, z) offsets, otherwise a grayscale height map.
func (f *OceanField) DisplacementMap(xyz bool, rng float64) image.Image {
	n := f.N
	if !xyz {
		img := image.NewGray16(image.Rect(0, 0, n, n))
		for i, h := range f.Height {
			img.SetGray16(i%n, i/n, color.Gray16{Y: oceanUnit16(h, rng)})
		}
		return img
	}
	img := image.NewNRGBA64(image.Rect(0, 0, n, n))
	for i := range f.Height {
		img.SetNRGBA64(i%n, i/n, color.NRGBA64{R: oceanUnit16(f.DispX[i], rng), G: oceanUnit16(f.Height[i], rng), B: oceanUnit16(f.DispZ[i], rng), A: 0xffff})
	}
	return img
}

// NormalMap encodes the tangent-space normal for UVs with u along +x and v along +z (glTF), green up in the image (OpenGL). Like Blender's ocean normals it comes from the height gradient alone.
func (f *OceanField) NormalMap() *image.NRGBA {
	n := f.N
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i := range f.Height {
		nx, ny, nz := -f.SlopeX[i], f.SlopeZ[i], 1.0
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		img.SetNRGBA(i%n, i/n, color.NRGBA{R: oceanUnit8(nx / l), G: oceanUnit8(ny / l), B: oceanUnit8(nz / l), A: 255})
	}
	return img
}

func oceanUnit8(v float64) uint8 {
	return uint8(math.Round(scenesculpt.ClampF64(v*0.5+0.5, 0, 1) * 255))
}

// FoamMap encodes OceanFoam as an 8-bit grayscale mask.
func (f *OceanField) FoamMap(coverage float64) *image.Gray {
	n := f.N
	img := image.NewGray(image.Rect(0, 0, n, n))
	for i, j := range f.JacobianMinus {
		img.SetGray(i%n, i/n, color.Gray{Y: uint8(math.Round(OceanFoam(j, coverage) * 255))})
	}
	return img
}

// OceanMeshStats summarises a displaced ocean grid.
type OceanMeshStats struct {
	Resolution int     `json:"resolution"`
	Length     float64 `json:"length"`
	MinHeight  float64 `json:"minHeight"`
	MaxHeight  float64 `json:"maxHeight"`
	MeanFoam   float64 `json:"meanFoam"`
	Vertices   int     `json:"vertices"`
	Triangles  int     `json:"triangles"`
}

// BuildOceanMesh displaces an (N+1) x (N+1) grid centred on the origin by the field, repeating the first row and column on the far edges so copies of the tile weld. UV0 spans [0, 1] once so the baked maps line up, and COLOR_0 blends sea colour to white foam.
func BuildOceanMesh(name string, f *OceanField, foamCoverage float64) (*sceneclothedit1.Scene, OceanMeshStats, error) {
	n := f.N
	side := n + 1
	cell := f.Length / float64(n)
	pos := func(i, j int) [3]float64 {
		// Wrapped neighbours shift by whole tiles so differences across the seam stay local.
		wi, wj := ((i%n)+n)%n, ((j%n)+n)%n
		ox := float64(i-wi) * cell
		oz := float64(j-wj) * cell
		idx := wj*n + wi
		return [3]float64{float64(wi)*cell + ox - f.Length/2 + f.DispX[idx], f.Height[idx], float64(wj)*cell + oz - f.Length/2 + f.DispZ[idx]}
	}
	positions := make([]math3d.Vec3, side*side)
	normals := make([]math3d.Vec3, side*side)
	uvs := make([]math3d.Vec2, side*side)
	colors := make([]math3d.Vec4, side*side)
	sea := [3]float64{0.02, 0.16, 0.24}
	stats := OceanMeshStats{Resolution: n, Length: scenescatter.Round6(f.Length), MinHeight: math.Inf(1), MaxHeight: math.Inf(-1)}
	foamSum := 0.0
	for j := range side {
		for i := range side {
			v := j*side + i
			p := pos(i, j)
			tu := scenecore3.Sub3(pos(i+1, j), pos(i-1, j))
			tv := scenecore3.Sub3(pos(i, j+1), pos(i, j-1))
			nrm := scenecore3.Cross3(tv, tu)
			if l := math.Sqrt(nrm[0]*nrm[0] + nrm[1]*nrm[1] + nrm[2]*nrm[2]); l > 0 {
				nrm = [3]float64{nrm[0] / l, nrm[1] / l, nrm[2] / l}
			}
			foam := OceanFoam(f.JacobianMinus[(j%n)*n+i%n], foamCoverage)
			positions[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
			normals[v] = math3d.Vec3{X: float32(nrm[0]), Y: float32(nrm[1]), Z: float32(nrm[2])}
			uvs[v] = math3d.Vec2{X: float32(float64(i) / float64(n)), Y: float32(float64(j) / float64(n))}
			colors[v] = math3d.Vec4{
				X: float32(sea[0] + (1-sea[0])*foam),
				Y: float32(sea[1] + (1-sea[1])*foam),
				Z: float32(sea[2] + (1-sea[2])*foam),
				W: 1,
			}
			if i < n && j < n {
				stats.MinHeight = math.Min(stats.MinHeight, p[1])
				stats.MaxHeight = math.Max(stats.MaxHeight, p[1])
				foamSum += foam
			}
		}
	}
	indices := make([]uint32, 0, n*n*6)
	for j := range n {
		for i := range n {
			v00 := uint32(j*side + i)
			v10 := v00 + 1
			v01 := v00 + uint32(side)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}
	mesh := render3d.Mesh{Positions: positions, Normals: normals, UVs: uvs, Indices: indices, LinearColors: colors}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, stats, fmt.Errorf("ocean: tangents: %w", err)
	}
	sc, err := buildSinglePartRoadScene(name, scenemodel.Part{
		Mesh:         mesh,
		Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.05},
		VertexColors: colors,
	})
	if err != nil {
		return nil, stats, err
	}
	sc.Path = name + ".ocean.glb"
	stats.MinHeight = scenescatter.Round6(stats.MinHeight)
	stats.MaxHeight = scenescatter.Round6(stats.MaxHeight)
	stats.MeanFoam = scenescatter.Round6(foamSum / float64(n*n))
	stats.Vertices = len(positions)
	stats.Triangles = len(indices) / 3
	return sc, stats, nil
}
