package mediatexthatch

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

// Supported distortion modes for ApplyTexSwirl and ApplyTexSwirlFile.
const (
	TexSwirlModeSwirl  = "swirl"
	TexSwirlModeBulge  = "bulge"
	TexSwirlModeRipple = "ripple"
	TexSwirlModeBarrel = "barrel"
)

// Supported out-of-bounds edge sampling modes for ApplyTexSwirl.
const (
	TexSwirlEdgeClamp       = "clamp"
	TexSwirlEdgeWrap        = "wrap"
	TexSwirlEdgeTransparent = "transparent"
)

const (
	tswrDefaultAngle     = 180.0
	tswrMinAngle         = -1440.0
	tswrMaxAngle         = 1440.0
	tswrDefaultStrength  = 0.5
	tswrMinStrength      = -2.0
	tswrMaxStrength      = 2.0
	tswrDefaultRadius    = 0.5
	tswrMinRadius        = 0.05
	tswrMaxRadius        = 2.0
	tswrDefaultFrequency = 6.0
	tswrMinFrequency     = 0.5
	tswrMaxFrequency     = 64.0
	tswrDefaultPhase     = 0.0
	tswrDefaultCenter    = 0.5
	tswrDefaultMix       = 1.0
)

// TexSwirlOptions configures ApplyTexSwirl and ApplyTexSwirlFile.
// Use DefaultTexSwirlOptions when explicitly overriding non-zero defaults to
// zero (such as Angle=0, Strength=0, CenterX=0, CenterY=0, or Mix=0); a bare
// zero-value TexSwirlOptions{} applies all defaults.
type TexSwirlOptions struct {
	Mode         string
	Angle        float64
	AngleSet     bool
	Strength     float64
	StrengthSet  bool
	Radius       float64
	RadiusSet    bool
	Frequency    float64
	FrequencySet bool
	Phase        float64
	CenterX      float64
	CenterXSet   bool
	CenterY      float64
	CenterYSet   bool
	Edge         string
	Mix          float64
	MixSet       bool
}

// DefaultTexSwirlOptions returns warp options with all defaults explicitly set.
func DefaultTexSwirlOptions() TexSwirlOptions {
	return TexSwirlOptions{
		Mode:         TexSwirlModeSwirl,
		Angle:        tswrDefaultAngle,
		AngleSet:     true,
		Strength:     tswrDefaultStrength,
		StrengthSet:  true,
		Radius:       tswrDefaultRadius,
		RadiusSet:    true,
		Frequency:    tswrDefaultFrequency,
		FrequencySet: true,
		Phase:        tswrDefaultPhase,
		CenterX:      tswrDefaultCenter,
		CenterXSet:   true,
		CenterY:      tswrDefaultCenter,
		CenterYSet:   true,
		Edge:         TexSwirlEdgeClamp,
		Mix:          tswrDefaultMix,
		MixSet:       true,
	}
}

// TexSwirlReport summarizes a completed UV distortion pass.
type TexSwirlReport struct {
	Input             string  `json:"input,omitempty"`
	Output            string  `json:"output,omitempty"`
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	Mode              string  `json:"mode"`
	Angle             float64 `json:"angle"`
	Strength          float64 `json:"strength"`
	Radius            float64 `json:"radius"`
	MaxDisplacementPx float64 `json:"maxDisplacementPx"`
	MeanDelta         float64 `json:"meanDelta"`
}

type tswrResolved struct {
	mode      string
	angle     float64
	strength  float64
	radius    float64
	frequency float64
	phase     float64
	centerX   float64
	centerY   float64
	edge      string
	mix       float64
}

// ApplyTexSwirl applies a smooth bilinear-sampled UV distortion warp (swirl,
// bulge/pinch, ripple, or barrel/pincushion lens distortion) to src.
func ApplyTexSwirl(src image.Image, opts TexSwirlOptions) (*image.NRGBA, TexSwirlReport, error) {
	if src == nil {
		return nil, TexSwirlReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSwirlReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tswrResolveOptions(opts)
	if err != nil {
		return nil, TexSwirlReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	isIdentity := cfg.mix == 0 ||
		(cfg.mode == TexSwirlModeSwirl && cfg.angle == 0) ||
		(cfg.mode != TexSwirlModeSwirl && cfg.strength == 0)
	if isIdentity {
		copy(out.Pix, in.Pix)
		return out, TexSwirlReport{
			Width:             w,
			Height:            h,
			Mode:              cfg.mode,
			Angle:             cfg.angle,
			Strength:          cfg.strength,
			Radius:            cfg.radius,
			MaxDisplacementPx: 0,
			MeanDelta:         0,
		}, nil
	}

	cx := cfg.centerX * float64(w-1)
	cy := cfg.centerY * float64(h-1)
	minDim := float64(min(w, h))
	if minDim < 1 {
		minDim = 1
	}
	radPx := cfg.radius * minDim
	angleRad := cfg.angle * math.Pi / 180.0
	bulgeExp := math.Pow(2.0, cfg.strength)
	rippleAmp := cfg.strength * minDim * 0.05
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	barrelNorm := math.Max(float64(w-1), float64(h-1)) * 0.5
	if barrelNorm < 1 {
		barrelNorm = 1
	}
	invBarrelNorm := 1.0 / barrelNorm

	maxDisp := 0.0
	for y := range h {
		fy := float64(y)
		dy := fy - cy
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			fx := float64(x)
			dx := fx - cx

			sx, sy := fx, fy
			switch cfg.mode {
			case TexSwirlModeSwirl:
				dist := math.Hypot(dx, dy)
				if dist < radPx {
					u := 1.0 - dist/radPx
					theta := angleRad * u * u
					cosT, sinT := math.Cos(theta), math.Sin(theta)
					sx = cx + dx*cosT - dy*sinT
					sy = cy + dx*sinT + dy*cosT
				}
			case TexSwirlModeBulge:
				dist := math.Hypot(dx, dy)
				if dist > 0 && dist < radPx {
					r := dist / radPx
					scale := math.Pow(r, bulgeExp-1.0)
					sx = cx + dx*scale
					sy = cy + dy*scale
				}
			case TexSwirlModeRipple:
				u := fx * invW
				v := fy * invH
				sx = fx + rippleAmp*math.Sin(2.0*math.Pi*(v*cfg.frequency+cfg.phase))
				sy = fy + rippleAmp*math.Cos(2.0*math.Pi*(u*cfg.frequency+cfg.phase))
			case TexSwirlModeBarrel:
				nx := dx * invBarrelNorm
				ny := dy * invBarrelNorm
				r2 := nx*nx + ny*ny
				var scale float64
				if cfg.strength >= 0 {
					scale = 1.0 + cfg.strength*r2
				} else {
					scale = 1.0 / (1.0 - cfg.strength*r2)
				}
				sx = cx + dx*scale
				sy = cy + dy*scale
			}

			disp := math.Hypot(sx-fx, sy-fy)
			if disp > maxDisp {
				maxDisp = disp
			}

			sr, sg, sb, sa := tswrSampleBilinear(in, w, h, sx, sy, cfg.edge)
			tswrWriteMixedPixel(in, out, sRow+x*4, dRow+x*4, sr, sg, sb, sa, cfg.mix)
		}
	}

	meanDelta := tswrComputeMeanDelta(in, out, w, h)
	report := TexSwirlReport{
		Width:             w,
		Height:            h,
		Mode:              cfg.mode,
		Angle:             cfg.angle,
		Strength:          cfg.strength,
		Radius:            cfg.radius,
		MaxDisplacementPx: tswrRound6(maxDisp),
		MeanDelta:         tswrRound6(meanDelta),
	}
	return out, report, nil
}

// ApplyTexSwirlFile reads an input image from inPath, applies ApplyTexSwirl,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexSwirlFile(inPath, outPath string, opts TexSwirlOptions) (TexSwirlReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSwirlReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSwirlReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tswrResolveOptions(opts); err != nil {
		return TexSwirlReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexSwirlReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSwirlReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSwirlReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexSwirl(src, opts)
	if err != nil {
		return TexSwirlReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSwirlReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexSwirlReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tswrResolveOptions(opts TexSwirlOptions) (tswrResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexSwirlModeSwirl
	}
	switch mode {
	case TexSwirlModeSwirl, TexSwirlModeBulge, TexSwirlModeRipple, TexSwirlModeBarrel:
	default:
		return tswrResolved{}, fmt.Errorf("media: mode must be %q, %q, %q, or %q, got %q",
			TexSwirlModeSwirl, TexSwirlModeBulge, TexSwirlModeRipple, TexSwirlModeBarrel, opts.Mode)
	}

	angle := opts.Angle
	if !opts.AngleSet && angle == 0 {
		angle = tswrDefaultAngle
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < tswrMinAngle || angle > tswrMaxAngle {
		return tswrResolved{}, fmt.Errorf("media: angle must be between %g and %g, got %v",
			tswrMinAngle, tswrMaxAngle, angle)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tswrDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < tswrMinStrength || strength > tswrMaxStrength {
		return tswrResolved{}, fmt.Errorf("media: strength must be between %g and %g, got %v",
			tswrMinStrength, tswrMaxStrength, strength)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tswrDefaultRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < tswrMinRadius || radius > tswrMaxRadius {
		return tswrResolved{}, fmt.Errorf("media: radius must be between %g and %g, got %v",
			tswrMinRadius, tswrMaxRadius, radius)
	}

	frequency := opts.Frequency
	if !opts.FrequencySet && frequency == 0 {
		frequency = tswrDefaultFrequency
	}
	if math.IsNaN(frequency) || math.IsInf(frequency, 0) || frequency < tswrMinFrequency || frequency > tswrMaxFrequency {
		return tswrResolved{}, fmt.Errorf("media: frequency must be between %g and %g, got %v",
			tswrMinFrequency, tswrMaxFrequency, frequency)
	}

	phase := opts.Phase
	if math.IsNaN(phase) || math.IsInf(phase, 0) {
		return tswrResolved{}, fmt.Errorf("media: phase must be finite, got %v", phase)
	}
	phase = phase - math.Floor(phase)
	if phase >= 1.0 {
		phase = 0.0
	}

	centerX := opts.CenterX
	if !opts.CenterXSet && centerX == 0 {
		centerX = tswrDefaultCenter
	}
	if math.IsNaN(centerX) || math.IsInf(centerX, 0) {
		return tswrResolved{}, fmt.Errorf("media: centerX must be finite, got %v", centerX)
	}

	centerY := opts.CenterY
	if !opts.CenterYSet && centerY == 0 {
		centerY = tswrDefaultCenter
	}
	if math.IsNaN(centerY) || math.IsInf(centerY, 0) {
		return tswrResolved{}, fmt.Errorf("media: centerY must be finite, got %v", centerY)
	}

	edge := strings.ToLower(strings.TrimSpace(opts.Edge))
	if edge == "" {
		edge = TexSwirlEdgeClamp
	}
	switch edge {
	case TexSwirlEdgeClamp, TexSwirlEdgeWrap, TexSwirlEdgeTransparent:
	default:
		return tswrResolved{}, fmt.Errorf("media: edge must be %q, %q, or %q, got %q",
			TexSwirlEdgeClamp, TexSwirlEdgeWrap, TexSwirlEdgeTransparent, opts.Edge)
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = tswrDefaultMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return tswrResolved{}, fmt.Errorf("media: mix must be between 0 and 1, got %v", mix)
	}

	return tswrResolved{
		mode:      mode,
		angle:     angle,
		strength:  strength,
		radius:    radius,
		frequency: frequency,
		phase:     phase,
		centerX:   centerX,
		centerY:   centerY,
		edge:      edge,
		mix:       mix,
	}, nil
}

func tswrSampleBilinear(in *image.NRGBA, w, h int, x, y float64, edge string) (r, g, b, a float64) {
	switch edge {
	case TexSwirlEdgeWrap:
		x0 := int(math.Floor(x))
		y0 := int(math.Floor(y))
		fx := x - float64(x0)
		fy := y - float64(y0)
		ix0 := tswrMod(x0, w)
		iy0 := tswrMod(y0, h)
		ix1 := tswrMod(x0+1, w)
		iy1 := tswrMod(y0+1, h)
		return tswrLerpRGBA(in, ix0, iy0, ix1, iy1, fx, fy)

	case TexSwirlEdgeTransparent:
		x0 := int(math.Floor(x))
		y0 := int(math.Floor(y))
		fx := x - float64(x0)
		fy := y - float64(y0)
		w00 := (1.0 - fx) * (1.0 - fy)
		w10 := fx * (1.0 - fy)
		w01 := (1.0 - fx) * fy
		w11 := fx * fy
		r00, g00, b00, a00 := tswrFetchTransparent(in, w, h, x0, y0)
		r10, g10, b10, a10 := tswrFetchTransparent(in, w, h, x0+1, y0)
		r01, g01, b01, a01 := tswrFetchTransparent(in, w, h, x0, y0+1)
		r11, g11, b11, a11 := tswrFetchTransparent(in, w, h, x0+1, y0+1)
		return r00*w00 + r10*w10 + r01*w01 + r11*w11,
			g00*w00 + g10*w10 + g01*w01 + g11*w11,
			b00*w00 + b10*w10 + b01*w01 + b11*w11,
			a00*w00 + a10*w10 + a01*w01 + a11*w11

	default: // TexSwirlEdgeClamp
		if x < 0 {
			x = 0
		} else if x > float64(w-1) {
			x = float64(w - 1)
		}
		if y < 0 {
			y = 0
		} else if y > float64(h-1) {
			y = float64(h - 1)
		}
		x0 := int(math.Floor(x))
		y0 := int(math.Floor(y))
		x1 := min(w-1, x0+1)
		y1 := min(h-1, y0+1)
		fx := x - float64(x0)
		fy := y - float64(y0)
		return tswrLerpRGBA(in, x0, y0, x1, y1, fx, fy)
	}
}

func tswrLerpRGBA(in *image.NRGBA, x0, y0, x1, y1 int, fx, fy float64) (r, g, b, a float64) {
	w00 := (1.0 - fx) * (1.0 - fy)
	w10 := fx * (1.0 - fy)
	w01 := (1.0 - fx) * fy
	w11 := fx * fy

	o00 := y0*in.Stride + x0*4
	o10 := y0*in.Stride + x1*4
	o01 := y1*in.Stride + x0*4
	o11 := y1*in.Stride + x1*4

	const inv255 = 1.0 / 255.0
	r = (float64(in.Pix[o00+0])*w00 + float64(in.Pix[o10+0])*w10 + float64(in.Pix[o01+0])*w01 + float64(in.Pix[o11+0])*w11) * inv255
	g = (float64(in.Pix[o00+1])*w00 + float64(in.Pix[o10+1])*w10 + float64(in.Pix[o01+1])*w01 + float64(in.Pix[o11+1])*w11) * inv255
	b = (float64(in.Pix[o00+2])*w00 + float64(in.Pix[o10+2])*w10 + float64(in.Pix[o01+2])*w01 + float64(in.Pix[o11+2])*w11) * inv255
	a = (float64(in.Pix[o00+3])*w00 + float64(in.Pix[o10+3])*w10 + float64(in.Pix[o01+3])*w01 + float64(in.Pix[o11+3])*w11) * inv255
	return r, g, b, a
}

func tswrFetchTransparent(in *image.NRGBA, w, h, x, y int) (r, g, b, a float64) {
	if x < 0 || x >= w || y < 0 || y >= h {
		return 0, 0, 0, 0
	}
	const inv255 = 1.0 / 255.0
	o := y*in.Stride + x*4
	return float64(in.Pix[o+0]) * inv255,
		float64(in.Pix[o+1]) * inv255,
		float64(in.Pix[o+2]) * inv255,
		float64(in.Pix[o+3]) * inv255
}

func tswrMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tswrWriteMixedPixel(in, out *image.NRGBA, sOff, dOff int, fxR, fxG, fxB, fxA, mix float64) {
	const inv255 = 1.0 / 255.0
	origR := float64(in.Pix[sOff+0]) * inv255
	origG := float64(in.Pix[sOff+1]) * inv255
	origB := float64(in.Pix[sOff+2]) * inv255
	origA := float64(in.Pix[sOff+3]) * inv255

	invMix := 1.0 - mix
	out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(origR*invMix + mediatexpack.Clamp01(fxR)*mix))
	out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(origG*invMix + mediatexpack.Clamp01(fxG)*mix))
	out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(origB*invMix + mediatexpack.Clamp01(fxB)*mix))
	out.Pix[dOff+3] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(origA*invMix + mediatexpack.Clamp01(fxA)*mix))
}

func tswrComputeMeanDelta(in, out *image.NRGBA, w, h int) float64 {
	const inv255 = 1.0 / 255.0
	sum := 0.0
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			dr := math.Abs(float64(out.Pix[dOff+0])-float64(in.Pix[sOff+0])) * inv255
			dg := math.Abs(float64(out.Pix[dOff+1])-float64(in.Pix[sOff+1])) * inv255
			db := math.Abs(float64(out.Pix[dOff+2])-float64(in.Pix[sOff+2])) * inv255
			da := math.Abs(float64(out.Pix[dOff+3])-float64(in.Pix[sOff+3])) * inv255
			sum += (dr + dg + db + da) * 0.25
		}
	}
	return sum / float64(w*h)
}

func tswrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
