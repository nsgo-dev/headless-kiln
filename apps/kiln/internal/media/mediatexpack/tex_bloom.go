package mediatexpack

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Supported glare and bloom modes for ApplyTexBloom and ApplyTexBloomFile.
const (
	TexBloomModeFogGlow = "fog-glow"
	TexBloomModeStreaks = "streaks"
	TexBloomModeStar    = "star"
)

const (
	tblmDefaultThreshold = 0.75
	tblmDefaultSoftKnee  = 0.25
	tblmDefaultRadius    = 8.0
	tblmMinRadius        = 1.0
	tblmMaxRadius        = 128.0
	tblmDefaultIntensity = 0.85
	tblmMaxIntensity     = 5.0
	tblmDefaultTint      = "#FFFFFF"
	tblmDefaultAngle     = 0.0
	tblmDefaultStreaks   = 4
	tblmMinStreaks       = 1
	tblmMaxStreaks       = 8
)

// TexBloomOptions configures ApplyTexBloom and ApplyTexBloomFile.
// Use DefaultTexBloomOptions when overriding non-zero defaults to zero
// (such as Threshold: 0, SoftKnee: 0, or Intensity: 0); a bare zero-value
// TexBloomOptions{} applies all defaults (Mode="fog-glow", Threshold=0.75,
// SoftKnee=0.25, Radius=8.0, Intensity=0.85, Tint="#FFFFFF", Angle=0.0,
// Streaks=4, Wrap=false, BloomOnly=false).
type TexBloomOptions struct {
	Mode         string
	Threshold    float64
	ThresholdSet bool
	SoftKnee     float64
	SoftKneeSet  bool
	Radius       float64
	RadiusSet    bool
	Intensity    float64
	IntensitySet bool
	Tint         string
	Angle        float64
	Streaks      int
	StreaksSet   bool
	Wrap         bool
	BloomOnly    bool
}

// DefaultTexBloomOptions returns bloom options with all defaults explicitly set.
func DefaultTexBloomOptions() TexBloomOptions {
	return TexBloomOptions{
		Mode:         TexBloomModeFogGlow,
		Threshold:    tblmDefaultThreshold,
		ThresholdSet: true,
		SoftKnee:     tblmDefaultSoftKnee,
		SoftKneeSet:  true,
		Radius:       tblmDefaultRadius,
		RadiusSet:    true,
		Intensity:    tblmDefaultIntensity,
		IntensitySet: true,
		Tint:         tblmDefaultTint,
		Angle:        tblmDefaultAngle,
		Streaks:      tblmDefaultStreaks,
		StreaksSet:   true,
		Wrap:         false,
		BloomOnly:    false,
	}
}

// TexBloomReport summarizes a completed bloom and glare post-process pass.
type TexBloomReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	Width               int     `json:"width"`
	Height              int     `json:"height"`
	Mode                string  `json:"mode"`
	Threshold           float64 `json:"threshold"`
	SoftKnee            float64 `json:"softKnee"`
	Radius              float64 `json:"radius"`
	Intensity           float64 `json:"intensity"`
	Tint                string  `json:"tint"`
	Angle               float64 `json:"angle"`
	Streaks             int     `json:"streaks"`
	Wrap                bool    `json:"wrap"`
	BloomOnly           bool    `json:"bloomOnly"`
	BrightPixelFraction float64 `json:"brightPixelFraction"`
	PeakBloom           float64 `json:"peakBloom"`
}

type tblmResolved struct {
	mode      string
	threshold float64
	softKnee  float64
	radius    float64
	intensity float64
	tintHex   string
	tintR     float64
	tintG     float64
	tintB     float64
	angle     float64
	streaks   int
	wrap      bool
	bloomOnly bool
}

// ApplyTexBloom applies a deterministic Blender Compositor-style glare and bloom
// filter (fog-glow, anamorphic streaks, or starburst) to src.
func ApplyTexBloom(src image.Image, opts TexBloomOptions) (*image.NRGBA, TexBloomReport, error) {
	if src == nil {
		return nil, TexBloomReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBloomReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tblmResolveOptions(opts)
	if err != nil {
		return nil, TexBloomReport{}, err
	}

	n := w * h
	brightR := make([]float64, n)
	brightG := make([]float64, n)
	brightB := make([]float64, n)
	brightCount := 0

	knee := cfg.threshold * cfg.softKnee

	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			idx := row + x
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			a := float64(in.Pix[po+3]) / 255.0
			if a <= 0 {
				continue
			}

			luma := tblmLuma(r, g, b) * a
			var contrib float64
			if knee > 0 {
				soft := luma - cfg.threshold + knee
				if soft < 0 {
					soft = 0
				} else if soft > 2.0*knee {
					soft = 2.0 * knee
				}
				soft = (soft * soft) / (4.0*knee + 1e-12)
				contrib = math.Max(soft, luma-cfg.threshold)
			} else {
				contrib = math.Max(0, luma-cfg.threshold)
			}

			if contrib > 0 && luma > 1e-12 {
				scale := contrib / luma
				brightR[idx] = r * a * scale
				brightG[idx] = g * a * scale
				brightB[idx] = b * a * scale
				brightCount++
			}
		}
	}

	var bloomR, bloomG, bloomB []float64
	switch cfg.mode {
	case TexBloomModeFogGlow:
		bloomR, bloomG, bloomB = tblmFogGlow(brightR, brightG, brightB, w, h, cfg.radius, cfg.wrap)
	case TexBloomModeStreaks:
		bloomR, bloomG, bloomB = tblmStreaks(brightR, brightG, brightB, w, h, cfg.radius, cfg.angle, cfg.wrap)
	case TexBloomModeStar:
		bloomR, bloomG, bloomB = tblmStar(brightR, brightG, brightB, w, h, cfg.radius, cfg.angle, cfg.streaks, cfg.wrap)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	peakBloom := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			sOff := sRow + x*4
			dOff := dRow + x*4

			glowR := bloomR[idx] * cfg.intensity * cfg.tintR
			glowG := bloomG[idx] * cfg.intensity * cfg.tintG
			glowB := bloomB[idx] * cfg.intensity * cfg.tintB

			maxGlow := math.Max(glowR, math.Max(glowG, glowB))
			if maxGlow > peakBloom {
				peakBloom = maxGlow
			}

			if cfg.bloomOnly {
				out.Pix[dOff+0] = QuantizeU8(Clamp01(glowR))
				out.Pix[dOff+1] = QuantizeU8(Clamp01(glowG))
				out.Pix[dOff+2] = QuantizeU8(Clamp01(glowB))
				out.Pix[dOff+3] = 255
				continue
			}

			srcR := float64(in.Pix[sOff+0]) / 255.0
			srcG := float64(in.Pix[sOff+1]) / 255.0
			srcB := float64(in.Pix[sOff+2]) / 255.0
			srcA := float64(in.Pix[sOff+3]) / 255.0

			if srcA >= 1.0 {
				out.Pix[dOff+0] = QuantizeU8(Clamp01(srcR + glowR))
				out.Pix[dOff+1] = QuantizeU8(Clamp01(srcG + glowG))
				out.Pix[dOff+2] = QuantizeU8(Clamp01(srcB + glowB))
				out.Pix[dOff+3] = 255
				continue
			}

			glowA := Clamp01(maxGlow)
			outA := Clamp01(srcA + glowA*(1.0-srcA))
			if outA <= 1e-12 {
				out.Pix[dOff+0] = 0
				out.Pix[dOff+1] = 0
				out.Pix[dOff+2] = 0
				out.Pix[dOff+3] = 0
				continue
			}
			pmR := srcR*srcA + glowR
			pmG := srcG*srcA + glowG
			pmB := srcB*srcA + glowB
			out.Pix[dOff+0] = QuantizeU8(Clamp01(pmR / outA))
			out.Pix[dOff+1] = QuantizeU8(Clamp01(pmG / outA))
			out.Pix[dOff+2] = QuantizeU8(Clamp01(pmB / outA))
			out.Pix[dOff+3] = QuantizeU8(outA)
		}
	}

	report := TexBloomReport{
		Width:               w,
		Height:              h,
		Mode:                cfg.mode,
		Threshold:           cfg.threshold,
		SoftKnee:            cfg.softKnee,
		Radius:              cfg.radius,
		Intensity:           cfg.intensity,
		Tint:                cfg.tintHex,
		Angle:               cfg.angle,
		Streaks:             cfg.streaks,
		Wrap:                cfg.wrap,
		BloomOnly:           cfg.bloomOnly,
		BrightPixelFraction: tblmRound6(float64(brightCount) / float64(n)),
		PeakBloom:           tblmRound6(peakBloom),
	}
	return out, report, nil
}

// ApplyTexBloomFile reads an input image from inPath, applies ApplyTexBloom, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexBloomFile(inPath, outPath string, opts TexBloomOptions) (TexBloomReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBloomReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBloomReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tblmResolveOptions(opts); err != nil {
		return TexBloomReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexBloomReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBloomReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBloomReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexBloom(src, opts)
	if err != nil {
		return TexBloomReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBloomReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexBloomReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tblmResolveOptions(opts TexBloomOptions) (tblmResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexBloomModeFogGlow
	}
	switch mode {
	case TexBloomModeFogGlow, TexBloomModeStreaks, TexBloomModeStar:
	default:
		return tblmResolved{}, fmt.Errorf("media: unknown bloom mode %q (want fog-glow, streaks or star)", opts.Mode)
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = tblmDefaultThreshold
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return tblmResolved{}, fmt.Errorf("media: threshold must be in [0, 1], got %v", threshold)
	}

	softKnee := opts.SoftKnee
	if !opts.SoftKneeSet && softKnee == 0 {
		softKnee = tblmDefaultSoftKnee
	}
	if math.IsNaN(softKnee) || math.IsInf(softKnee, 0) || softKnee < 0 || softKnee > 1 {
		return tblmResolved{}, fmt.Errorf("media: soft-knee must be in [0, 1], got %v", softKnee)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tblmDefaultRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < tblmMinRadius || radius > tblmMaxRadius {
		return tblmResolved{}, fmt.Errorf("media: radius must be in [%g, %g], got %v", tblmMinRadius, tblmMaxRadius, radius)
	}

	intensity := opts.Intensity
	if !opts.IntensitySet && intensity == 0 {
		intensity = tblmDefaultIntensity
	}
	if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 || intensity > tblmMaxIntensity {
		return tblmResolved{}, fmt.Errorf("media: intensity must be in [0, %g], got %v", tblmMaxIntensity, intensity)
	}

	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) {
		return tblmResolved{}, fmt.Errorf("media: angle must be finite, got %v", opts.Angle)
	}

	streaks := opts.Streaks
	if !opts.StreaksSet && streaks == 0 {
		streaks = tblmDefaultStreaks
	}
	if streaks < tblmMinStreaks || streaks > tblmMaxStreaks {
		return tblmResolved{}, fmt.Errorf("media: streaks must be between %d and %d, got %d", tblmMinStreaks, tblmMaxStreaks, streaks)
	}

	tintHex, tr, tg, tb, err := tblmParseHexColor(opts.Tint)
	if err != nil {
		return tblmResolved{}, diag.Usagef("-tint: %v", err)
	}

	return tblmResolved{
		mode:      mode,
		threshold: threshold,
		softKnee:  softKnee,
		radius:    radius,
		intensity: intensity,
		tintHex:   tintHex,
		tintR:     float64(tr) / 255.0,
		tintG:     float64(tg) / 255.0,
		tintB:     float64(tb) / 255.0,
		angle:     opts.Angle,
		streaks:   streaks,
		wrap:      opts.Wrap,
		bloomOnly: opts.BloomOnly,
	}, nil
}

func tblmFogGlow(inR, inG, inB []float64, w, h int, radius float64, wrap bool) ([]float64, []float64, []float64) {
	kRad := int(math.Ceil(radius))
	sigma := math.Max(0.5, radius/2.2)
	kernel := tblmGaussianKernel1D(kRad, sigma)

	n := w * h
	tmpR := make([]float64, n)
	tmpG := make([]float64, n)
	tmpB := make([]float64, n)

	xTab := tblmCoordTable(w, kRad, wrap)
	for y := range h {
		row := y * w
		for x := range w {
			xBase := x + kRad
			sr, sg, sb := 0.0, 0.0, 0.0
			for dx := -kRad; dx <= kRad; dx++ {
				wt := kernel[dx+kRad]
				idx := row + xTab[xBase+dx]
				sr += wt * inR[idx]
				sg += wt * inG[idx]
				sb += wt * inB[idx]
			}
			outIdx := row + x
			tmpR[outIdx] = sr
			tmpG[outIdx] = sg
			tmpB[outIdx] = sb
		}
	}

	outR := make([]float64, n)
	outG := make([]float64, n)
	outB := make([]float64, n)

	yTab := tblmCoordTable(h, kRad, wrap)
	for y := range h {
		row := y * w
		yBase := y + kRad
		for x := range w {
			sr, sg, sb := 0.0, 0.0, 0.0
			for dy := -kRad; dy <= kRad; dy++ {
				wt := kernel[dy+kRad]
				idx := yTab[yBase+dy]*w + x
				sr += wt * tmpR[idx]
				sg += wt * tmpG[idx]
				sb += wt * tmpB[idx]
			}
			outIdx := row + x
			outR[outIdx] = sr
			outG[outIdx] = sg
			outB[outIdx] = sb
		}
	}

	return outR, outG, outB
}

func tblmStreaks(inR, inG, inB []float64, w, h int, radius, angleDeg float64, wrap bool) ([]float64, []float64, []float64) {
	steps := int(math.Ceil(radius))
	rad := angleDeg * math.Pi / 180.0
	dx := math.Cos(rad)
	dy := math.Sin(rad)

	decay := math.Max(0.5, radius*0.45)
	weights := make([]float64, 2*steps+1)
	sumW := 0.0
	for i := -steps; i <= steps; i++ {
		wt := math.Exp(-math.Abs(float64(i)) / decay)
		weights[i+steps] = wt
		sumW += wt
	}
	invW := 1.0 / sumW
	for i := range weights {
		weights[i] *= invW
	}

	n := w * h
	outR := make([]float64, n)
	outG := make([]float64, n)
	outB := make([]float64, n)

	for y := range h {
		row := y * w
		fy := float64(y)
		for x := range w {
			fx := float64(x)
			sr, sg, sb := 0.0, 0.0, 0.0
			for i := -steps; i <= steps; i++ {
				wt := weights[i+steps]
				sx := fx + float64(i)*dx
				sy := fy + float64(i)*dy
				r, g, b := tblmSampleBilinear(inR, inG, inB, w, h, sx, sy, wrap)
				sr += wt * r
				sg += wt * g
				sb += wt * b
			}
			idx := row + x
			outR[idx] = sr
			outG[idx] = sg
			outB[idx] = sb
		}
	}

	return outR, outG, outB
}

func tblmStar(inR, inG, inB []float64, w, h int, radius, angleDeg float64, streaks int, wrap bool) ([]float64, []float64, []float64) {
	steps := int(math.Ceil(radius))
	decay := math.Max(0.5, radius*0.40)

	rayWeights := make([]float64, steps+1)
	sumW := 0.0
	for t := 0; t <= steps; t++ {
		wt := math.Exp(-float64(t) / decay)
		rayWeights[t] = wt
		sumW += wt
	}
	invW := 1.0 / (sumW * float64(streaks))
	for t := range rayWeights {
		rayWeights[t] *= invW
	}

	dirsX := make([]float64, streaks)
	dirsY := make([]float64, streaks)
	baseRad := angleDeg * math.Pi / 180.0
	stepRad := 2.0 * math.Pi / float64(streaks)
	for k := range streaks {
		theta := baseRad + float64(k)*stepRad
		dirsX[k] = math.Cos(theta)
		dirsY[k] = math.Sin(theta)
	}

	n := w * h
	outR := make([]float64, n)
	outG := make([]float64, n)
	outB := make([]float64, n)

	for y := range h {
		row := y * w
		fy := float64(y)
		for x := range w {
			fx := float64(x)
			sr, sg, sb := 0.0, 0.0, 0.0
			for k := range streaks {
				dx := dirsX[k]
				dy := dirsY[k]
				for t := 0; t <= steps; t++ {
					wt := rayWeights[t]
					sx := fx + float64(t)*dx
					sy := fy + float64(t)*dy
					r, g, b := tblmSampleBilinear(inR, inG, inB, w, h, sx, sy, wrap)
					sr += wt * r
					sg += wt * g
					sb += wt * b
				}
			}
			idx := row + x
			outR[idx] = sr
			outG[idx] = sg
			outB[idx] = sb
		}
	}

	return outR, outG, outB
}

func tblmGaussianKernel1D(radius int, sigma float64) []float64 {
	size := 2*radius + 1
	k := make([]float64, size)
	invTwoSigmaSq := 1.0 / (2.0 * sigma * sigma)
	sum := 0.0
	for i := -radius; i <= radius; i++ {
		v := math.Exp(-float64(i*i) * invTwoSigmaSq)
		k[i+radius] = v
		sum += v
	}
	inv := 1.0 / sum
	for i := range k {
		k[i] *= inv
	}
	return k
}

func tblmCoordTable(n, radius int, wrap bool) []int {
	tab := make([]int, n+2*radius)
	for i := range tab {
		tab[i] = tblmCoord(i-radius, n, wrap)
	}
	return tab
}

func tblmCoord(i, n int, wrap bool) int {
	if wrap {
		r := i % n
		if r < 0 {
			r += n
		}
		return r
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tblmSampleBilinear(chR, chG, chB []float64, w, h int, fx, fy float64, wrap bool) (float64, float64, float64) {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tblmCoord(x0, w, wrap)
	ix1 := tblmCoord(x0+1, w, wrap)
	iy0 := tblmCoord(y0, h, wrap) * w
	iy1 := tblmCoord(y0+1, h, wrap) * w

	i00 := iy0 + ix0
	i10 := iy0 + ix1
	i01 := iy1 + ix0
	i11 := iy1 + ix1

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r := w00*chR[i00] + w10*chR[i10] + w01*chR[i01] + w11*chR[i11]
	g := w00*chG[i00] + w10*chG[i10] + w01*chG[i01] + w11*chG[i11]
	b := w00*chB[i00] + w10*chB[i10] + w01*chB[i01] + w11*chB[i11]
	return r, g, b
}

func tblmParseHexColor(raw string) (string, uint8, uint8, uint8, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return tblmDefaultTint, 255, 255, 255, nil
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return "", 0, 0, 0, fmt.Errorf("media: tint must be a #RGB or #RRGGBB hex string, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("media: tint must be a #RGB or #RRGGBB hex string, got %q", raw)
	}
	r := uint8((v >> 16) & 0xff)
	g := uint8((v >> 8) & 0xff)
	b := uint8(v & 0xff)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b), r, g, b, nil
}

func tblmLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tblmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
