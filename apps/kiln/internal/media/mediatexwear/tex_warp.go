package mediatexwear

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported warp modes for TexWarp and TexWarpFile.
const (
	TexWarpModeWave       = "wave"
	TexWarpModeRipple     = "ripple"
	TexWarpModeBulge      = "bulge"
	TexWarpModeSwirl      = "swirl"
	TexWarpModeBarrel     = "barrel"
	TexWarpModeTurbulence = "turbulence"
	TexWarpModePolar      = "polar"
	TexWarpModeCartesian  = "cartesian"
)

// Supported border sampling modes for TexWarp and TexWarpFile.
const (
	TexWarpBorderWrap        = "wrap"
	TexWarpBorderClamp       = "clamp"
	TexWarpBorderTransparent = "transparent"
)

const (
	twarpDefaultStrength  = 0.05
	twarpDefaultFrequency = 4.0
	twarpDefaultRadius    = 0.5
	twarpDefaultCenter    = 0.5
	twarpDefaultAngle     = 180.0
	twarpMaxAngle         = 1440.0
	// TexWarpMaxStrength is how far a strength may be from 0.
	TexWarpMaxStrength = 3.0
	twarpDefaultSeed   = int64(1)
)

// TexWarpOptions configures TexWarp and TexWarpFile.
// Use DefaultTexWarpOptions when explicitly overriding numeric defaults to zero
// (such as Strength=0, CenterX=0, CenterY=0, Seed=0, Angle=0 or Mix=0); a bare zero-value
// TexWarpOptions{} applies all defaults (Mode="wave", Strength=0.05,
// Frequency=4.0, Phase=0, Radius=0.5, CenterX=0.5, CenterY=0.5, Border="wrap",
// Seed=1, Angle=180, Mix=1).
type TexWarpOptions struct {
	Mode         string
	Strength     float64
	StrengthSet  bool
	Frequency    float64
	FrequencySet bool
	Phase        float64
	Radius       float64
	RadiusSet    bool
	CenterX      float64
	CenterXSet   bool
	CenterY      float64
	CenterYSet   bool
	Border       string
	Seed         int64
	SeedSet      bool
	// Angle is the twist at the centre of swirl in degrees, 180 when 0 unless AngleSet is true.
	Angle    float64
	AngleSet bool
	// Circular measures the radius and the strength by the shorter side on both axes, so a non-square image keeps round shapes. Swirl and barrel always do.
	Circular bool
	// Mix is how much of the warped image to blend over the original, 1 when 0 unless MixSet is true.
	Mix    float64
	MixSet bool
}

// DefaultTexWarpOptions returns warp options with all defaults explicitly set.
func DefaultTexWarpOptions() TexWarpOptions {
	return TexWarpOptions{
		Mode:         TexWarpModeWave,
		Strength:     twarpDefaultStrength,
		StrengthSet:  true,
		Frequency:    twarpDefaultFrequency,
		FrequencySet: true,
		Phase:        0,
		Radius:       twarpDefaultRadius,
		RadiusSet:    true,
		CenterX:      twarpDefaultCenter,
		CenterXSet:   true,
		CenterY:      twarpDefaultCenter,
		CenterYSet:   true,
		Border:       TexWarpBorderWrap,
		Seed:         twarpDefaultSeed,
		SeedSet:      true,
		Angle:        twarpDefaultAngle,
		AngleSet:     true,
		Mix:          1,
		MixSet:       true,
	}
}

// TexWarpReport summarizes a completed procedural UV warp pass.
type TexWarpReport struct {
	Input            string  `json:"input,omitempty"`
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Strength         float64 `json:"strength"`
	Angle            float64 `json:"angle,omitempty"`
	Frequency        float64 `json:"frequency"`
	Border           string  `json:"border"`
	MeanDisplacement float64 `json:"meanDisplacement"`
	MaxDisplacement  float64 `json:"maxDisplacement"`
}

type twarpResolved struct {
	mode      string
	strength  float64
	frequency float64
	phase     float64
	radius    float64
	centerX   float64
	centerY   float64
	border    string
	seed      int64
	angle     float64
	circular  bool
	mix       float64
}

// ParseTexWarpMode validates and normalizes a warp mode name.
func ParseTexWarpMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexWarpModeWave, nil
	}
	switch m {
	case TexWarpModeWave, TexWarpModeRipple, TexWarpModeBulge, TexWarpModeSwirl, TexWarpModeBarrel,
		TexWarpModeTurbulence, TexWarpModePolar, TexWarpModeCartesian:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q, %q, %q, %q, %q, %q, %q, or %q, got %q",
			TexWarpModeWave, TexWarpModeRipple, TexWarpModeBulge, TexWarpModeSwirl, TexWarpModeBarrel,
			TexWarpModeTurbulence, TexWarpModePolar, TexWarpModeCartesian, raw)
	}
}

// ParseTexWarpBorder validates and normalizes a warp border mode name.
func ParseTexWarpBorder(raw string) (string, error) {
	b := strings.ToLower(strings.TrimSpace(raw))
	if b == "" {
		return TexWarpBorderWrap, nil
	}
	switch b {
	case TexWarpBorderWrap, TexWarpBorderClamp, TexWarpBorderTransparent:
		return b, nil
	default:
		return "", fmt.Errorf("media: border must be %q, %q, or %q, got %q",
			TexWarpBorderWrap, TexWarpBorderClamp, TexWarpBorderTransparent, raw)
	}
}

// TexWarp applies a deterministic procedural UV distortion or polar/cartesian
// remapping to img using premultiplied bilinear sampling.
func TexWarp(img image.Image, opts TexWarpOptions) (*image.NRGBA, TexWarpReport, error) {
	if img == nil {
		return nil, TexWarpReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexWarpReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := twarpResolveOptions(opts)
	if err != nil {
		return nil, TexWarpReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	fw := float64(w)
	fh := float64(h)
	invW := 1.0 / fw
	invH := 1.0 / fh
	twoPi := 2.0 * math.Pi

	// The image is kx by ky of the unit the radius and the strength are measured in.
	kx, ky := 1.0, 1.0
	side := math.Min(fw, fh)
	if cfg.circular {
		kx, ky = fw/side, fh/side
	}
	centerPx, centerPy := cfg.centerX*fw-0.5, cfg.centerY*fh-0.5
	angle := cfg.angle * math.Pi / 180
	barrelNorm := math.Max(1, math.Max(fw-1, fh-1)*0.5)

	var sumDisp, maxDisp float64
	turbPeriod := max(1, int(math.Round(cfg.frequency)))
	turbPhaseShift := cfg.phase / twoPi

	for y := range h {
		v := (float64(y) + 0.5) * invH
		dRow := y * out.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW

			var sx, sy float64
			var du, dv float64

			switch cfg.mode {
			case TexWarpModeWave:
				if cfg.strength != 0 {
					du = cfg.strength * math.Sin(twoPi*cfg.frequency*v+cfg.phase) / kx
					dv = cfg.strength * math.Cos(twoPi*cfg.frequency*u+cfg.phase) / ky
				}
				sx = float64(x) + du*fw
				sy = float64(y) + dv*fh

			case TexWarpModeRipple:
				if cfg.strength != 0 {
					dx := (u - cfg.centerX) * kx
					dy := (v - cfg.centerY) * ky
					r := math.Hypot(dx, dy)
					if r > 1e-9 {
						wave := cfg.strength * math.Sin(twoPi*cfg.frequency*r+cfg.phase)
						du = (dx / r) * wave / kx
						dv = (dy / r) * wave / ky
					}
				}
				sx = float64(x) + du*fw
				sy = float64(y) + dv*fh

			case TexWarpModeBulge:
				if cfg.strength != 0 {
					dx := (u - cfg.centerX) * kx
					dy := (v - cfg.centerY) * ky
					r := math.Hypot(dx, dy)
					if r > 1e-9 && r < cfg.radius {
						rn := r / cfg.radius
						var rnSrc float64
						if cfg.strength > 0 {
							rnSrc = math.Pow(rn, 1.0+cfg.strength)
						} else {
							rnSrc = math.Pow(rn, 1.0/(1.0-cfg.strength))
						}
						scale := (rnSrc * cfg.radius) / r
						du = dx * (scale - 1.0) / kx
						dv = dy * (scale - 1.0) / ky
					}
				}
				sx = float64(x) + du*fw
				sy = float64(y) + dv*fh

			case TexWarpModeSwirl:
				// The twist falls off with the square of the distance to the edge of the circle.
				dx, dy := float64(x)-centerPx, float64(y)-centerPy
				sx, sy = float64(x), float64(y)
				if dist, rad := math.Hypot(dx, dy), cfg.radius*side; dist < rad {
					t := 1 - dist/rad
					sin, cos := math.Sincos(angle * t * t)
					sx = centerPx + dx*cos - dy*sin
					sy = centerPy + dx*sin + dy*cos
				}
				du, dv = (sx-float64(x))*invW, (sy-float64(y))*invH

			case TexWarpModeBarrel:
				dx, dy := float64(x)-centerPx, float64(y)-centerPy
				nx, ny := dx/barrelNorm, dy/barrelNorm
				scale := 1 + cfg.strength*(nx*nx+ny*ny)
				if cfg.strength < 0 {
					scale = 1 / (1 - cfg.strength*(nx*nx+ny*ny))
				}
				sx = centerPx + dx*scale
				sy = centerPy + dy*scale
				du, dv = (sx-float64(x))*invW, (sy-float64(y))*invH

			case TexWarpModeTurbulence:
				if cfg.strength != 0 {
					nx := twarpFBM(u*cfg.frequency+turbPhaseShift, v*cfg.frequency, turbPeriod, cfg.seed, 0)
					ny := twarpFBM(u*cfg.frequency+17.3, v*cfg.frequency+turbPhaseShift+31.7, turbPeriod, cfg.seed, 1)
					du = cfg.strength * nx / kx
					dv = cfg.strength * ny / ky
				}
				sx = float64(x) + du*fw
				sy = float64(y) + dv*fh

			case TexWarpModePolar:
				dx := (u - cfg.centerX) * kx
				dy := (v - cfg.centerY) * ky
				r := math.Hypot(dx, dy)
				theta := math.Atan2(dy, dx)
				ang := (theta + cfg.phase) / twoPi
				su := ang - math.Floor(ang)
				sv := r / cfg.radius
				du = su - u
				dv = sv - v
				sx = su*fw - 0.5
				sy = sv*fh - 0.5

			case TexWarpModeCartesian:
				theta := u*twoPi - cfg.phase
				r := v * cfg.radius
				su := cfg.centerX + r*math.Cos(theta)/kx
				sv := cfg.centerY + r*math.Sin(theta)/ky
				du = su - u
				dv = sv - v
				sx = su*fw - 0.5
				sy = sv*fh - 0.5
			}

			disp := math.Hypot(du, dv)
			sumDisp += disp
			if disp > maxDisp {
				maxDisp = disp
			}

			r, g, b, a := twarpSampleBilinear(in, w, h, sx, sy, cfg.border, cfg.mode == TexWarpModePolar)
			if cfg.mix < 1 {
				r, g, b, a = twarpMix(in, x, y, r, g, b, a, cfg.mix)
			}
			dOff := dRow + x*4
			out.Pix[dOff+0] = mediatexpack.QuantizeU8(r)
			out.Pix[dOff+1] = mediatexpack.QuantizeU8(g)
			out.Pix[dOff+2] = mediatexpack.QuantizeU8(b)
			out.Pix[dOff+3] = mediatexpack.QuantizeU8(a)
		}
	}

	report := TexWarpReport{
		Width:            w,
		Height:           h,
		Mode:             cfg.mode,
		Strength:         cfg.strength,
		Frequency:        cfg.frequency,
		Border:           cfg.border,
		MeanDisplacement: twarpRound6(sumDisp / float64(w*h)),
		MaxDisplacement:  twarpRound6(maxDisp),
	}
	if cfg.mode == TexWarpModeSwirl {
		report.Strength, report.Angle = 0, cfg.angle
	}
	return out, report, nil
}

// TexWarpFile reads an input image from inPath, applies TexWarp, and atomically
// writes the 8-bit RGBA PNG result to outPath.
func TexWarpFile(inPath, outPath string, opts TexWarpOptions) (TexWarpReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexWarpReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexWarpReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := twarpResolveOptions(opts); err != nil {
		return TexWarpReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexWarpReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexWarpReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexWarpReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexWarp(src, opts)
	if err != nil {
		return TexWarpReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexWarpReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexWarpReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func twarpResolveOptions(opts TexWarpOptions) (twarpResolved, error) {
	mode, err := ParseTexWarpMode(opts.Mode)
	if err != nil {
		return twarpResolved{}, err
	}
	border, err := ParseTexWarpBorder(opts.Border)
	if err != nil {
		return twarpResolved{}, err
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = twarpDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || math.Abs(strength) > TexWarpMaxStrength {
		return twarpResolved{}, fmt.Errorf("media: strength must be in [-%g, %g], got %v", TexWarpMaxStrength, TexWarpMaxStrength, strength)
	}

	frequency := opts.Frequency
	if !opts.FrequencySet && frequency == 0 {
		frequency = twarpDefaultFrequency
	}
	if math.IsNaN(frequency) || math.IsInf(frequency, 0) || frequency <= 0 {
		return twarpResolved{}, fmt.Errorf("media: frequency must be greater than 0, got %v", frequency)
	}

	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return twarpResolved{}, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = twarpDefaultRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 || radius > 2 {
		return twarpResolved{}, fmt.Errorf("media: radius must be in (0, 2], got %v", radius)
	}

	centerX := opts.CenterX
	if !opts.CenterXSet && centerX == 0 {
		centerX = twarpDefaultCenter
	}
	if math.IsNaN(centerX) || math.IsInf(centerX, 0) {
		return twarpResolved{}, fmt.Errorf("media: center-x must be finite, got %v", centerX)
	}

	centerY := opts.CenterY
	if !opts.CenterYSet && centerY == 0 {
		centerY = twarpDefaultCenter
	}
	if math.IsNaN(centerY) || math.IsInf(centerY, 0) {
		return twarpResolved{}, fmt.Errorf("media: center-y must be finite, got %v", centerY)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = twarpDefaultSeed
	}

	angle := opts.Angle
	if !opts.AngleSet && angle == 0 {
		angle = twarpDefaultAngle
	}
	if math.IsNaN(angle) || math.Abs(angle) > twarpMaxAngle {
		return twarpResolved{}, fmt.Errorf("media: angle must be in [-%g, %g], got %v", twarpMaxAngle, twarpMaxAngle, angle)
	}
	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = 1
	}
	if math.IsNaN(mix) || mix < 0 || mix > 1 {
		return twarpResolved{}, fmt.Errorf("media: mix must be in [0, 1], got %v", mix)
	}

	return twarpResolved{
		mode:      mode,
		strength:  strength,
		frequency: frequency,
		phase:     opts.Phase,
		radius:    radius,
		centerX:   centerX,
		centerY:   centerY,
		border:    border,
		seed:      seed,
		angle:     angle,
		circular:  opts.Circular,
		mix:       mix,
	}, nil
}

// twarpMix blends the warped color r, g, b, a over the pixel of src at x, y in premultiplied alpha.
func twarpMix(src *image.NRGBA, x, y int, r, g, b, a, mix float64) (float64, float64, float64, float64) {
	p := src.Pix[src.PixOffset(x, y):]
	a0 := float64(p[3]) / 255.0 * (1 - mix)
	a1 := a * mix
	sum := a0 + a1
	if sum <= 1e-6 {
		return 0, 0, 0, 0
	}
	blend := func(c uint8, v float64) float64 {
		return mediatexpack.Clamp01((float64(c)/255.0*a0 + v*a1) / sum)
	}
	return blend(p[0], r), blend(p[1], g), blend(p[2], b), mediatexpack.Clamp01(sum)
}

func twarpMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func twarpFetch(src *image.NRGBA, w, h, x, y int, border string, wrapX bool) (r, g, b, a float64) {
	if wrapX {
		x = twarpMod(x, w)
	}
	switch border {
	case TexWarpBorderWrap:
		if !wrapX {
			x = twarpMod(x, w)
		}
		y = twarpMod(y, h)
	case TexWarpBorderClamp:
		if !wrapX {
			if x < 0 {
				x = 0
			} else if x >= w {
				x = w - 1
			}
		}
		if y < 0 {
			y = 0
		} else if y >= h {
			y = h - 1
		}
	default: // transparent
		if (!wrapX && (x < 0 || x >= w)) || y < 0 || y >= h {
			return 0, 0, 0, 0
		}
	}
	off := y*src.Stride + x*4
	const inv255 = 1.0 / 255.0
	return float64(src.Pix[off+0]) * inv255,
		float64(src.Pix[off+1]) * inv255,
		float64(src.Pix[off+2]) * inv255,
		float64(src.Pix[off+3]) * inv255
}

// twarpSampleBilinear samples src in premultiplied alpha space so semi-transparent
// VFX textures warp cleanly without dark halo fringes.
func twarpSampleBilinear(src *image.NRGBA, w, h int, sx, sy float64, border string, wrapX bool) (r, g, b, a float64) {
	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	fx := sx - float64(x0)
	fy := sy - float64(y0)

	w00 := (1 - fx) * (1 - fy)
	w10 := fx * (1 - fy)
	w01 := (1 - fx) * fy
	w11 := fx * fy

	r00, g00, b00, a00 := twarpFetch(src, w, h, x0, y0, border, wrapX)
	r10, g10, b10, a10 := twarpFetch(src, w, h, x0+1, y0, border, wrapX)
	r01, g01, b01, a01 := twarpFetch(src, w, h, x0, y0+1, border, wrapX)
	r11, g11, b11, a11 := twarpFetch(src, w, h, x0+1, y0+1, border, wrapX)

	aSum := w00*a00 + w10*a10 + w01*a01 + w11*a11
	if aSum <= 1e-6 {
		return 0, 0, 0, 0
	}
	rSum := w00*r00*a00 + w10*r10*a10 + w01*r01*a01 + w11*r11*a11
	gSum := w00*g00*a00 + w10*g10*a10 + w01*g01*a01 + w11*g11*a11
	bSum := w00*b00*a00 + w10*b10*a10 + w01*b01*a01 + w11*b11*a11

	invA := 1.0 / aSum
	return mediatexpack.Clamp01(rSum * invA), mediatexpack.Clamp01(gSum * invA), mediatexpack.Clamp01(bSum * invA), mediatexpack.Clamp01(aSum)
}

// twarpFBM evaluates a 4-octave periodic 2D value FBM in [-1, 1].
func twarpFBM(x, y float64, basePeriod int, seed int64, channel uint64) float64 {
	const octaves = 4
	var sum, norm float64
	amp := 0.5
	scale := 1.0
	period := basePeriod
	for oct := range octaves {
		n := twarpPeriodicNoise(x*scale, y*scale, period, seed, channel*16+uint64(oct))
		sum += amp * (n*2.0 - 1.0)
		norm += amp
		amp *= 0.5
		scale *= 2.0
		period *= 2
	}
	return sum / norm
}

func twarpPeriodicNoise(x, y float64, period int, seed int64, salt uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * fx * (fx*(fx*6-15) + 10)
	uy := fy * fy * fy * (fy*(fy*6-15) + 10)

	x0 := twarpMod(ix, period)
	y0 := twarpMod(iy, period)
	x1 := twarpMod(ix+1, period)
	y1 := twarpMod(iy+1, period)

	v00 := twarpHash01(x0, y0, seed, salt)
	v10 := twarpHash01(x1, y0, seed, salt)
	v01 := twarpHash01(x0, y1, seed, salt)
	v11 := twarpHash01(x1, y1, seed, salt)

	nx0 := v00 + (v10-v00)*ux
	nx1 := v01 + (v11-v01)*ux
	return nx0 + (nx1-nx0)*uy
}

func twarpHash01(x, y int, seed int64, salt uint64) float64 {
	z := uint64(seed) ^ (salt * 0x9e3779b97f4a7c15)
	z ^= uint64(x) * 0xbf58476d1ce4e5b9
	z ^= uint64(y) * 0x94d049bb133111eb
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) * (1.0 / (1 << 53))
}

func twarpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
