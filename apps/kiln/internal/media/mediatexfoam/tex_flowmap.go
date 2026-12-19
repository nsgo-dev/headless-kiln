package mediatexfoam

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	tflwmDefaultWidth      = 256
	tflwmDefaultHeight     = 256
	tflwmMinDim            = 16
	tflwmMaxDim            = 4096
	tflwmDefaultMode       = "curl"
	tflwmDefaultScale      = 4.0
	tflwmDefaultOctaves    = 3
	tflwmMinOctaves        = 1
	tflwmMaxOctaves        = 8
	tflwmDefaultStrength   = 1.0
	tflwmMinStrength       = -4.0
	tflwmMaxStrength       = 4.0
	tflwmDefaultAngle      = 0.0
	tflwmDefaultTurbulence = 0.35
	tflwmDefaultSeed       = int64(1)
	tflwmTwoPi             = 2.0 * math.Pi
)

// TexFlowmapOptions configures procedural 2D UV flowmap synthesis.
type TexFlowmapOptions struct {
	Width       int
	Height      int
	Mode        string
	Scale       float64
	Octaves     int
	Strength    float64
	Angle       float64
	Turbulence  float64
	FlipY       bool
	EncodeSpeed bool
	Seed        int64
}

// DefaultTexFlowmapOptions returns TexFlowmapOptions populated with defaults.
func DefaultTexFlowmapOptions() TexFlowmapOptions {
	return TexFlowmapOptions{
		Width:       tflwmDefaultWidth,
		Height:      tflwmDefaultHeight,
		Mode:        tflwmDefaultMode,
		Scale:       tflwmDefaultScale,
		Octaves:     tflwmDefaultOctaves,
		Strength:    tflwmDefaultStrength,
		Angle:       tflwmDefaultAngle,
		Turbulence:  tflwmDefaultTurbulence,
		FlipY:       false,
		EncodeSpeed: true,
		Seed:        tflwmDefaultSeed,
	}
}

// TexFlowmapReport summarizes a synthesized 2D UV flowmap texture.
type TexFlowmapReport struct {
	Output   string  `json:"output,omitempty"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Mode     string  `json:"mode"`
	Seed     int64   `json:"seed"`
	FlipY    bool    `json:"flipY"`
	AvgSpeed float64 `json:"avgSpeed"`
	MaxSpeed float64 `json:"maxSpeed"`
	MeanVX   float64 `json:"meanVX"`
	MeanVY   float64 `json:"meanVY"`
}

type tflwmParams struct {
	width       int
	height      int
	mode        string
	period      int
	octaves     int
	strength    float64
	angleRad    float64
	turbulence  float64
	flipY       bool
	encodeSpeed bool
	seed        int64
}

// TexFlowmap synthesizes an RG-encoded 2D UV flowmap image and its statistics.
// Velocity components (vx, vy) clamped to [-1, 1] are encoded into R and G
// via round((v*0.5 + 0.5) * 255), flow speed magnitude into B (or 128 when
// EncodeSpeed is false), and 255 into A.
func TexFlowmap(opts TexFlowmapOptions) (*image.NRGBA, TexFlowmapReport, error) {
	p, err := tflwmResolveParams(opts)
	if err != nil {
		return nil, TexFlowmapReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var sumSpeed, maxSpeed, sumVX, sumVY float64
	total := float64(p.width * p.height)

	for y := 0; y < p.height; y++ {
		v := float64(y) * invH
		rowOff := y * img.Stride
		for x := 0; x < p.width; x++ {
			u := float64(x) * invW
			vx, vy := tflwmEval(p, u, v)
			if p.flipY {
				vy = -vy
			}

			vx = tflwmClamp(vx, -1.0, 1.0)
			vy = tflwmClamp(vy, -1.0, 1.0)
			speed := math.Hypot(vx, vy)
			if speed > 1.0 {
				speed = 1.0
			}

			sumSpeed += speed
			if speed > maxSpeed {
				maxSpeed = speed
			}
			sumVX += vx
			sumVY += vy

			r := tflwmQuantizeU8(vx*0.5 + 0.5)
			g := tflwmQuantizeU8(vy*0.5 + 0.5)
			var b uint8 = 128
			if p.encodeSpeed {
				b = tflwmQuantizeU8(speed)
			}

			off := rowOff + x*4
			img.Pix[off+0] = r
			img.Pix[off+1] = g
			img.Pix[off+2] = b
			img.Pix[off+3] = 255
		}
	}

	report := TexFlowmapReport{
		Width:    p.width,
		Height:   p.height,
		Mode:     p.mode,
		Seed:     p.seed,
		FlipY:    p.flipY,
		AvgSpeed: tflwmRound6(sumSpeed / total),
		MaxSpeed: tflwmRound6(maxSpeed),
		MeanVX:   tflwmRound6(sumVX / total),
		MeanVY:   tflwmRound6(sumVY / total),
	}
	return img, report, nil
}

// TexFlowmapFile synthesizes a 2D UV flowmap and writes it atomically as PNG.
func TexFlowmapFile(outPath string, opts TexFlowmapOptions) (TexFlowmapReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFlowmapReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := TexFlowmap(opts)
	if err != nil {
		return TexFlowmapReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFlowmapReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFlowmapReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tflwmResolveParams(opts TexFlowmapOptions) (tflwmParams, error) {
	if opts.Width < tflwmMinDim || opts.Width > tflwmMaxDim {
		return tflwmParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", tflwmMinDim, tflwmMaxDim, opts.Width)
	}
	if opts.Height < tflwmMinDim || opts.Height > tflwmMaxDim {
		return tflwmParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", tflwmMinDim, tflwmMaxDim, opts.Height)
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = tflwmDefaultMode
	}
	switch mode {
	case "curl", "swirl", "radial", "river", "waves":
	default:
		return tflwmParams{}, fmt.Errorf("media: unknown texflowmap mode %q (want curl, swirl, radial, river, waves)", opts.Mode)
	}

	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return tflwmParams{}, fmt.Errorf("media: scale must be finite and > 0, got %v", opts.Scale)
	}
	period := int(math.Round(opts.Scale))
	if period < 1 {
		period = 1
	}

	if opts.Octaves < tflwmMinOctaves || opts.Octaves > tflwmMaxOctaves {
		return tflwmParams{}, fmt.Errorf("media: octaves must be between %d and %d, got %d", tflwmMinOctaves, tflwmMaxOctaves, opts.Octaves)
	}

	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) ||
		opts.Strength < tflwmMinStrength || opts.Strength > tflwmMaxStrength || opts.Strength == 0 {
		return tflwmParams{}, fmt.Errorf("media: strength must be non-zero in [%g, %g], got %v", tflwmMinStrength, tflwmMaxStrength, opts.Strength)
	}

	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) {
		return tflwmParams{}, fmt.Errorf("media: angle must be finite, got %v", opts.Angle)
	}

	if math.IsNaN(opts.Turbulence) || math.IsInf(opts.Turbulence, 0) || opts.Turbulence < 0 || opts.Turbulence > 1 {
		return tflwmParams{}, fmt.Errorf("media: turbulence must be in [0, 1], got %v", opts.Turbulence)
	}

	return tflwmParams{
		width:       opts.Width,
		height:      opts.Height,
		mode:        mode,
		period:      period,
		octaves:     opts.Octaves,
		strength:    opts.Strength,
		angleRad:    opts.Angle * math.Pi / 180.0,
		turbulence:  opts.Turbulence,
		flipY:       opts.FlipY,
		encodeSpeed: opts.EncodeSpeed,
		seed:        opts.Seed,
	}, nil
}

func tflwmEval(p tflwmParams, u, v float64) (float64, float64) {
	switch p.mode {
	case "curl":
		cx, cy := tflwmCurlFBM(u, v, p.period, p.octaves, p.seed)
		return cx * p.strength, cy * p.strength

	case "swirl":
		dx := u - 0.5
		dy := v - 0.5
		r := math.Hypot(dx, dy)
		if r < 1e-9 || r >= 0.5 {
			return 0, 0
		}
		rNorm := r * 2.0
		ramp := tflwmSmoothstep(0.0, 0.12, rNorm)
		fade := 1.0 - tflwmSmoothstep(0.35, 1.0, rNorm)
		env := ramp * fade
		rx := dx / r
		ry := dy / r
		tx := -ry
		ty := rx
		// Predominantly tangential vortex with gentle inward radial pull.
		vx := (0.94*tx - 0.22*rx) * env * p.strength
		vy := (0.94*ty - 0.22*ry) * env * p.strength
		return vx, vy

	case "radial":
		dx := u - 0.5
		dy := v - 0.5
		r := math.Hypot(dx, dy)
		if r < 1e-9 || r >= 0.5 {
			return 0, 0
		}
		rNorm := r * 2.0
		ramp := tflwmSmoothstep(0.0, 0.10, rNorm)
		fade := 1.0 - tflwmSmoothstep(0.50, 1.0, rNorm)
		env := ramp * fade
		vx := (dx / r) * env * p.strength
		vy := (dy / r) * env * p.strength
		return vx, vy

	case "river":
		bx := math.Cos(p.angleRad)
		by := math.Sin(p.angleRad)
		if p.turbulence == 0 {
			return bx * p.strength, by * p.strength
		}
		cx, cy := tflwmCurlFBM(u, v, p.period, p.octaves, p.seed)
		baseWeight := 1.0 - 0.45*p.turbulence
		vx := (bx*baseWeight + cx*p.turbulence) * p.strength
		vy := (by*baseWeight + cy*p.turbulence) * p.strength
		return vx, vy

	case "waves":
		ph1 := tflwmHash1(11, p.seed) * tflwmTwoPi
		ph2 := tflwmHash1(23, p.seed) * tflwmTwoPi
		ph3 := tflwmHash1(37, p.seed) * tflwmTwoPi
		ph4 := tflwmHash1(53, p.seed) * tflwmTwoPi
		freq := tflwmTwoPi * float64(p.period)
		a1 := freq*u + ph1
		a2 := freq*v + ph2
		a3 := freq*(u+v) + ph3
		a4 := freq*(u-v) + ph4
		vx := (0.55*math.Sin(a2) + 0.30*math.Cos(a3) + 0.20*math.Sin(a4)) * p.strength
		vy := (0.55*math.Cos(a1) - 0.30*math.Cos(a3) + 0.20*math.Sin(a4)) * p.strength
		return vx, vy

	default:
		return 0, 0
	}
}

// tflwmCurlFBM evaluates a strictly periodic, divergence-free 2D curl noise field
// on [0, 1)^2 by summing analytic curls of multi-octave periodic Perlin potentials.
func tflwmCurlFBM(u, v float64, basePeriod, octaves int, seed int64) (float64, float64) {
	var vx, vy float64
	amp := 1.0
	ampSum := 0.0
	period := basePeriod

	for oct := 0; oct < octaves; oct++ {
		octSeed := int64(uint64(seed) + uint64(oct)*0x9e3779b97f4a7c15)
		dx, dy := tflwmPerlin2DPeriodicGrad(u, v, period, octSeed)
		// Curl of scalar potential psi = (amp/period)*N(u*period, v*period):
		// vx = d(psi)/dv = amp * dy, vy = -d(psi)/du = -amp * dx.
		vx += amp * dy
		vy -= amp * dx
		ampSum += amp
		amp *= 0.5
		if period <= 1<<14 {
			period *= 2
		}
	}

	if ampSum > 0 {
		scale := 1.15 / ampSum
		vx *= scale
		vy *= scale
	}
	return vx, vy
}

// tflwmPerlin2DPeriodicGrad returns analytic partial derivatives (dN/dx, dN/dy)
// of a 2D periodic Perlin gradient noise field with integer period p.
func tflwmPerlin2DPeriodicGrad(u, v float64, p int, seed int64) (dx, dy float64) {
	pf := float64(p)
	x := u * pf
	y := v * pf
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	x0 := tflwmMod(ix, p)
	x1 := tflwmMod(ix+1, p)
	y0 := tflwmMod(iy, p)
	y1 := tflwmMod(iy+1, p)

	gx00, gy00 := tflwmGrad2(x0, y0, seed)
	gx10, gy10 := tflwmGrad2(x1, y0, seed)
	gx01, gy01 := tflwmGrad2(x0, y1, seed)
	gx11, gy11 := tflwmGrad2(x1, y1, seed)

	n00 := gx00*fx + gy00*fy
	n10 := gx10*(fx-1.0) + gy10*fy
	n01 := gx01*fx + gy01*(fy-1.0)
	n11 := gx11*(fx-1.0) + gy11*(fy-1.0)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)
	dsx := 30.0 * fx * fx * (fx - 1.0) * (fx - 1.0)
	dsy := 30.0 * fy * fy * (fy - 1.0) * (fy - 1.0)

	nx0 := n00 + sx*(n10-n00)
	nx1 := n01 + sx*(n11-n01)

	dnx0dx := gx00 + sx*(gx10-gx00) + dsx*(n10-n00)
	dnx1dx := gx01 + sx*(gx11-gx01) + dsx*(n11-n01)
	dx = dnx0dx + sy*(dnx1dx-dnx0dx)

	dnx0dy := gy00 + sx*(gy10-gy00)
	dnx1dy := gy01 + sx*(gy11-gy01)
	dy = dnx0dy + sy*(dnx1dy-dnx0dy) + dsy*(nx1-nx0)
	return dx, dy
}

func tflwmGrad2(cx, cy int, seed int64) (float64, float64) {
	angle := tflwmHash2(cx, cy, seed) * tflwmTwoPi
	return math.Cos(angle), math.Sin(angle)
}

func tflwmHash1(x int, seed int64) float64 {
	return tflwmHash2(x, 0, seed)
}

func tflwmHash2(x, y int, seed int64) float64 {
	h := uint64(seed) ^ (uint64(int64(x)) * 0x9e3779b97f4a7c15) ^ (uint64(int64(y)) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(1<<53)
}

func tflwmMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tflwmSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tflwmClamp((x-edge0)/(edge1-edge0), 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

func tflwmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tflwmQuantizeU8(v float64) uint8 {
	q := math.Round(tflwmClamp(v, 0.0, 1.0) * 255.0)
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tflwmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
