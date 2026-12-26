package mediatexheight2normal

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

// Supported glitch modes for ApplyTexGlitch and ApplyTexGlitchFile.
const (
	TexGlitchModeCyber    = "cyber"
	TexGlitchModeVHS      = "vhs"
	TexGlitchModeDatamosh = "datamosh"
	TexGlitchModeCRT      = "crt"
)

const (
	tgltDefaultIntensity = 0.5
	tgltDefaultSlices    = 12
	tgltMaxSlices        = 128
	tgltDefaultShiftPx   = 12.0
	tgltMaxShiftPx       = 256.0
	tgltDefaultRGBSplit  = 4.0
	tgltMaxRGBSplit      = 64.0
	tgltDefaultScanlines = 0.25
	tgltDefaultNoise     = 0.1
	tgltDefaultSeed      = int64(1)
	tgltDefaultMix       = 1.0
)

// TexGlitchOptions configures ApplyTexGlitch and ApplyTexGlitchFile.
// Use DefaultTexGlitchOptions when explicitly overriding non-zero defaults to
// zero (such as Intensity=0, Slices=0, ShiftPx=0, RGBSplit=0, Scanlines=0,
// Noise=0, Seed=0, or Mix=0); a bare zero-value TexGlitchOptions{} applies all
// defaults.
type TexGlitchOptions struct {
	Mode         string
	Intensity    float64
	IntensitySet bool
	Slices       int
	SlicesSet    bool
	ShiftPx      float64
	ShiftPxSet   bool
	RGBSplit     float64
	RGBSplitSet  bool
	Scanlines    float64
	ScanlinesSet bool
	Noise        float64
	NoiseSet     bool
	Seed         int64
	SeedSet      bool
	Mix          float64
	MixSet       bool
}

// DefaultTexGlitchOptions returns glitch options with all defaults explicitly set.
func DefaultTexGlitchOptions() TexGlitchOptions {
	return TexGlitchOptions{
		Mode:         TexGlitchModeCyber,
		Intensity:    tgltDefaultIntensity,
		IntensitySet: true,
		Slices:       tgltDefaultSlices,
		SlicesSet:    true,
		ShiftPx:      tgltDefaultShiftPx,
		ShiftPxSet:   true,
		RGBSplit:     tgltDefaultRGBSplit,
		RGBSplitSet:  true,
		Scanlines:    tgltDefaultScanlines,
		ScanlinesSet: true,
		Noise:        tgltDefaultNoise,
		NoiseSet:     true,
		Seed:         tgltDefaultSeed,
		SeedSet:      true,
		Mix:          tgltDefaultMix,
		MixSet:       true,
	}
}

// TexGlitchReport summarizes a completed glitch post-process pass.
type TexGlitchReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Mode          string  `json:"mode"`
	Intensity     float64 `json:"intensity"`
	SlicesApplied int     `json:"slicesApplied"`
	MeanDelta     float64 `json:"meanDelta"`
	MaxDelta      float64 `json:"maxDelta"`
}

type tgltResolved struct {
	mode      string
	intensity float64
	slices    int
	shiftPx   float64
	rgbSplit  float64
	scanlines float64
	noise     float64
	seed      int64
	mix       float64
}

type tgltRNG struct {
	state uint64
}

func tgltNewRNG(seed int64) *tgltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &tgltRNG{state: s}
}

func (r *tgltRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tgltRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *tgltRNG) signed() float64 {
	return r.Float64()*2.0 - 1.0
}

func (r *tgltRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

type tgltBlock struct {
	x0, y0 int
	x1, y1 int
	dx, dy float64
	swap   int // 0=none, 1=RBG, 2=GBR, 3=BRG
}

// ApplyTexGlitch applies a deterministic seeded cyberpunk, VHS, datamosh, or
// CRT glitch post-process filter to src, preserving source alpha.
func ApplyTexGlitch(src image.Image, opts TexGlitchOptions) (*image.NRGBA, TexGlitchReport, error) {
	if src == nil {
		return nil, TexGlitchReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexGlitchReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tgltResolveOptions(opts)
	if err != nil {
		return nil, TexGlitchReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if cfg.intensity == 0 || cfg.mix == 0 {
		copy(out.Pix, in.Pix)
		return out, TexGlitchReport{
			Width:         w,
			Height:        h,
			Mode:          cfg.mode,
			Intensity:     cfg.intensity,
			SlicesApplied: 0,
			MeanDelta:     0,
			MaxDelta:      0,
		}, nil
	}

	rng := tgltNewRNG(cfg.seed)
	slicesApplied := 0

	switch cfg.mode {
	case TexGlitchModeCyber:
		slicesApplied = tgltApplyCyber(in, out, w, h, cfg, rng)
	case TexGlitchModeVHS:
		slicesApplied = tgltApplyVHS(in, out, w, h, cfg, rng)
	case TexGlitchModeDatamosh:
		slicesApplied = tgltApplyDatamosh(in, out, w, h, cfg, rng)
	case TexGlitchModeCRT:
		slicesApplied = tgltApplyCRT(in, out, w, h, cfg, rng)
	}

	meanDelta, maxDelta := tgltComputeDelta(in, out, w, h)
	report := TexGlitchReport{
		Width:         w,
		Height:        h,
		Mode:          cfg.mode,
		Intensity:     cfg.intensity,
		SlicesApplied: slicesApplied,
		MeanDelta:     tgltRound6(meanDelta),
		MaxDelta:      tgltRound6(maxDelta),
	}
	return out, report, nil
}

// ApplyTexGlitchFile reads an input image from inPath, applies ApplyTexGlitch,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexGlitchFile(inPath, outPath string, opts TexGlitchOptions) (TexGlitchReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexGlitchReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexGlitchReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tgltResolveOptions(opts); err != nil {
		return TexGlitchReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexGlitchReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexGlitchReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexGlitchReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexGlitch(src, opts)
	if err != nil {
		return TexGlitchReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexGlitchReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexGlitchReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tgltResolveOptions(opts TexGlitchOptions) (tgltResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexGlitchModeCyber
	}
	switch mode {
	case TexGlitchModeCyber, TexGlitchModeVHS, TexGlitchModeDatamosh, TexGlitchModeCRT:
	default:
		return tgltResolved{}, fmt.Errorf("media: mode must be %q, %q, %q, or %q, got %q",
			TexGlitchModeCyber, TexGlitchModeVHS, TexGlitchModeDatamosh, TexGlitchModeCRT, opts.Mode)
	}

	intensity := opts.Intensity
	if !opts.IntensitySet && intensity == 0 {
		intensity = tgltDefaultIntensity
	}
	if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 || intensity > 1 {
		return tgltResolved{}, fmt.Errorf("media: intensity must be between 0 and 1, got %v", intensity)
	}

	slices := opts.Slices
	if !opts.SlicesSet && slices == 0 {
		slices = tgltDefaultSlices
	}
	if slices < 0 || slices > tgltMaxSlices {
		return tgltResolved{}, fmt.Errorf("media: slices must be between 0 and %d, got %d", tgltMaxSlices, slices)
	}

	shiftPx := opts.ShiftPx
	if !opts.ShiftPxSet && shiftPx == 0 {
		shiftPx = tgltDefaultShiftPx
	}
	if math.IsNaN(shiftPx) || math.IsInf(shiftPx, 0) || shiftPx < 0 || shiftPx > tgltMaxShiftPx {
		return tgltResolved{}, fmt.Errorf("media: shiftPx must be between 0 and %g, got %v", tgltMaxShiftPx, shiftPx)
	}

	rgbSplit := opts.RGBSplit
	if !opts.RGBSplitSet && rgbSplit == 0 {
		rgbSplit = tgltDefaultRGBSplit
	}
	if math.IsNaN(rgbSplit) || math.IsInf(rgbSplit, 0) || rgbSplit < 0 || rgbSplit > tgltMaxRGBSplit {
		return tgltResolved{}, fmt.Errorf("media: rgbSplit must be between 0 and %g, got %v", tgltMaxRGBSplit, rgbSplit)
	}

	scanlines := opts.Scanlines
	if !opts.ScanlinesSet && scanlines == 0 {
		scanlines = tgltDefaultScanlines
	}
	if math.IsNaN(scanlines) || math.IsInf(scanlines, 0) || scanlines < 0 || scanlines > 1 {
		return tgltResolved{}, fmt.Errorf("media: scanlines must be between 0 and 1, got %v", scanlines)
	}

	noise := opts.Noise
	if !opts.NoiseSet && noise == 0 {
		noise = tgltDefaultNoise
	}
	if math.IsNaN(noise) || math.IsInf(noise, 0) || noise < 0 || noise > 1 {
		return tgltResolved{}, fmt.Errorf("media: noise must be between 0 and 1, got %v", noise)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = tgltDefaultSeed
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = tgltDefaultMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return tgltResolved{}, fmt.Errorf("media: mix must be between 0 and 1, got %v", mix)
	}

	return tgltResolved{
		mode:      mode,
		intensity: intensity,
		slices:    slices,
		shiftPx:   shiftPx,
		rgbSplit:  rgbSplit,
		scanlines: scanlines,
		noise:     noise,
		seed:      seed,
		mix:       mix,
	}, nil
}

func tgltApplyCyber(in, out *image.NRGBA, w, h int, cfg tgltResolved, rng *tgltRNG) int {
	rowShift := make([]float64, h)
	rowSplitMul := make([]float64, h)
	for y := range h {
		rowSplitMul[y] = 1.0
	}

	slicesApplied := 0
	if cfg.slices > 0 && cfg.shiftPx > 0 {
		maxBandH := max(1, h/8)
		for range cfg.slices {
			y0 := rng.Intn(h)
			bandH := 1 + rng.Intn(maxBandH)
			y1 := min(h, y0+bandH)
			shift := rng.signed() * cfg.shiftPx * cfg.intensity
			splitBoost := 1.0 + rng.Float64()*1.25*cfg.intensity
			for y := y0; y < y1; y++ {
				rowShift[y] += shift
				if splitBoost > rowSplitMul[y] {
					rowSplitMul[y] = splitBoost
				}
			}
			slicesApplied++
		}
	}

	baseSplit := cfg.rgbSplit * cfg.intensity
	scanDepth := cfg.scanlines * cfg.intensity
	noiseAmp := cfg.noise * cfg.intensity
	seedU := uint64(cfg.seed)

	for y := range h {
		shift := rowShift[y]
		split := baseSplit * rowSplitMul[y]
		scanMul := 1.0
		if y&1 == 1 {
			scanMul = 1.0 - scanDepth
		}
		fy := float64(y)
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			fx := float64(x) + shift
			r, _, _ := tgltSampleBilinear(in, w, h, fx+split, fy)
			_, g, _ := tgltSampleBilinear(in, w, h, fx, fy)
			_, _, b := tgltSampleBilinear(in, w, h, fx-split, fy)

			r *= scanMul
			g *= scanMul
			b *= scanMul

			if noiseAmp > 0 {
				n := tgltHash01(seedU, x, y)
				if n > 1.0-0.12*noiseAmp {
					boost := 0.55 + 0.45*tgltHash01(seedU^0x55aa55aa, x, y)
					r = r*(1.0-noiseAmp) + boost*noiseAmp
					g = g*(1.0-noiseAmp) + boost*noiseAmp
					b = b*(1.0-noiseAmp) + boost*noiseAmp
				} else {
					grain := (n*2.0 - 1.0) * 0.25 * noiseAmp
					r += grain
					g += grain
					b += grain
				}
			}

			tgltWriteMixedPixel(in, out, sRow+x*4, dRow+x*4, r, g, b, cfg.mix)
		}
	}
	return slicesApplied
}

func tgltApplyVHS(in, out *image.NRGBA, w, h int, cfg tgltResolved, rng *tgltRNG) int {
	rowShift := make([]float64, h)
	phase1 := rng.Float64() * 2.0 * math.Pi
	phase2 := rng.Float64() * 2.0 * math.Pi
	period1 := math.Max(8.0, float64(h)*0.22)
	period2 := math.Max(3.0, float64(h)*0.045)
	wobbleAmp := cfg.shiftPx * 0.30 * cfg.intensity

	for y := range h {
		w1 := math.Sin(2.0*math.Pi*float64(y)/period1 + phase1)
		w2 := math.Sin(2.0*math.Pi*float64(y)/period2 + phase2)
		jitter := (tgltHash01(uint64(cfg.seed)^0x12345, 0, y)*2.0 - 1.0) * 0.35
		rowShift[y] = (w1*0.65 + w2*0.35 + jitter) * wobbleAmp
	}

	slicesApplied := 0
	if cfg.slices > 0 && cfg.shiftPx > 0 {
		maxBandH := max(1, h/12)
		for range cfg.slices {
			y0 := rng.Intn(h)
			bandH := 1 + rng.Intn(maxBandH)
			y1 := min(h, y0+bandH)
			shift := rng.signed() * cfg.shiftPx * 0.75 * cfg.intensity
			for y := y0; y < y1; y++ {
				rowShift[y] += shift
			}
			slicesApplied++
		}
	}

	// Head-switching noise bar near the bottom edge of the frame.
	headBarH := max(2, int(math.Round(float64(h)*0.08)))
	if headBarH > h {
		headBarH = h
	}
	headBarStart := h - headBarH
	for y := headBarStart; y < h; y++ {
		t := float64(y-headBarStart+1) / float64(headBarH)
		rowShift[y] += (0.5 + t) * cfg.shiftPx * cfg.intensity * (0.6 + 0.8*rng.Float64())
	}

	chromaSplit := cfg.rgbSplit * cfg.intensity
	bleedSpan := math.Max(1.0, cfg.rgbSplit*0.75*cfg.intensity)
	scanDepth := cfg.scanlines * cfg.intensity
	noiseAmp := cfg.noise * cfg.intensity
	seedU := uint64(cfg.seed) ^ 0x77777777

	for y := range h {
		shift := rowShift[y]
		fy := float64(y)
		inHeadBar := y >= headBarStart
		scanMul := 1.0
		if y&1 == 1 {
			scanMul = 1.0 - scanDepth
		}
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			fx := float64(x) + shift
			r0, g0, b0 := tgltSampleBilinear(in, w, h, fx, fy)
			// Horizontal chroma bleed: smear R/B horizontally while keeping luma crisp.
			rL, gL, bL := tgltSampleBilinear(in, w, h, fx-bleedSpan+chromaSplit, fy)
			rR, gR, bR := tgltSampleBilinear(in, w, h, fx+bleedSpan-chromaSplit, fy)
			yLuma := 0.299*r0 + 0.587*g0 + 0.114*b0
			cr0 := r0 - yLuma
			cb0 := b0 - yLuma
			crBleed := ((rL - (0.299*rL + 0.587*gL + 0.114*bL)) + (rR - (0.299*rR + 0.587*gR + 0.114*bR))) * 0.5
			cbBleed := ((bL - (0.299*rL + 0.587*gL + 0.114*bL)) + (bR - (0.299*rR + 0.587*gR + 0.114*bR))) * 0.5

			blendChroma := 0.65 * cfg.intensity
			cr := cr0*(1.0-blendChroma) + crBleed*blendChroma
			cb := cb0*(1.0-blendChroma) + cbBleed*blendChroma

			r := yLuma + cr
			b := yLuma + cb
			g := yLuma - 0.509*cr - 0.194*cb

			r *= scanMul
			g *= scanMul
			b *= scanMul

			if inHeadBar {
				snow := tgltHash01(seedU^0xfeedface, x, y)
				barMix := 0.45 * cfg.intensity
				r = r*(1.0-barMix) + snow*barMix
				g = g*(1.0-barMix) + snow*barMix
				b = b*(1.0-barMix) + snow*barMix
			} else if noiseAmp > 0 {
				grain := (tgltHash01(seedU, x, y)*2.0 - 1.0) * 0.35 * noiseAmp
				r += grain
				g += grain
				b += grain
			}

			tgltWriteMixedPixel(in, out, sRow+x*4, dRow+x*4, r, g, b, cfg.mix)
		}
	}
	return slicesApplied
}

func tgltApplyDatamosh(in, out *image.NRGBA, w, h int, cfg tgltResolved, rng *tgltRNG) int {
	tileW := max(4, min(32, w/8))
	tileH := max(4, min(32, h/8))
	if tileW > w {
		tileW = w
	}
	if tileH > h {
		tileH = h
	}

	blocks := make([]tgltBlock, 0, cfg.slices)
	if cfg.slices > 0 {
		for range cfg.slices {
			bx := rng.Intn(max(1, (w+tileW-1)/tileW)) * tileW
			by := rng.Intn(max(1, (h+tileH-1)/tileH)) * tileH
			bw := tileW * (1 + rng.Intn(3))
			bh := tileH * (1 + rng.Intn(2))
			dx := rng.signed() * cfg.shiftPx * cfg.intensity
			dy := rng.signed() * math.Min(cfg.shiftPx*0.25, float64(tileH)) * cfg.intensity
			swap := 0
			if rng.Float64() < 0.45*cfg.intensity {
				swap = 1 + rng.Intn(3)
			}
			blocks = append(blocks, tgltBlock{
				x0:   bx,
				y0:   by,
				x1:   min(w, bx+bw),
				y1:   min(h, by+bh),
				dx:   dx,
				dy:   dy,
				swap: swap,
			})
		}
	}

	split := cfg.rgbSplit * cfg.intensity
	scanDepth := cfg.scanlines * cfg.intensity
	noiseAmp := cfg.noise * cfg.intensity
	seedU := uint64(cfg.seed) ^ 0xdeadbeef

	for y := range h {
		scanMul := 1.0
		if y&1 == 1 {
			scanMul = 1.0 - scanDepth
		}
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			dx := 0.0
			dy := 0.0
			swap := 0
			for i := range blocks {
				bk := &blocks[i]
				if x >= bk.x0 && x < bk.x1 && y >= bk.y0 && y < bk.y1 {
					dx = bk.dx
					dy = bk.dy
					swap = bk.swap
				}
			}

			fx := float64(x) + dx
			fy := float64(y) + dy
			r, _, _ := tgltSampleBilinear(in, w, h, fx+split, fy)
			_, g, _ := tgltSampleBilinear(in, w, h, fx, fy)
			_, _, b := tgltSampleBilinear(in, w, h, fx-split, fy)

			switch swap {
			case 1:
				g, b = b, g
			case 2:
				r, g, b = g, b, r
			case 3:
				r, g, b = b, r, g
			}

			r *= scanMul
			g *= scanMul
			b *= scanMul

			if noiseAmp > 0 {
				grain := (tgltHash01(seedU, x/2, y/2)*2.0 - 1.0) * 0.3 * noiseAmp
				r += grain
				g += grain
				b += grain
			}

			tgltWriteMixedPixel(in, out, sRow+x*4, dRow+x*4, r, g, b, cfg.mix)
		}
	}
	return len(blocks)
}

func tgltApplyCRT(in, out *image.NRGBA, w, h int, cfg tgltResolved, _ *tgltRNG) int {
	subSplit := cfg.rgbSplit * 0.5 * cfg.intensity
	scanDepth := cfg.scanlines * cfg.intensity
	phosphorAmp := 0.16 * cfg.intensity
	vignetteAmp := 0.35 * cfg.intensity
	noiseAmp := cfg.noise * cfg.intensity
	seedU := uint64(cfg.seed) ^ 0x31415926

	invHalfW := 2.0 / float64(max(1, w))
	invHalfH := 2.0 / float64(max(1, h))

	for y := range h {
		fy := float64(y)
		ny := (fy+0.5)*invHalfH - 1.0
		ny2 := ny * ny

		scanMul := 1.0
		if y&1 == 1 {
			scanMul = 1.0 - scanDepth
		}

		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			fx := float64(x)
			nx := (fx+0.5)*invHalfW - 1.0
			r2 := nx*nx + ny2
			vignette := mediatexpack.Clamp01(1.0 - vignetteAmp*r2*0.5)

			r, _, _ := tgltSampleBilinear(in, w, h, fx+subSplit, fy)
			_, g, _ := tgltSampleBilinear(in, w, h, fx, fy)
			_, _, b := tgltSampleBilinear(in, w, h, fx-subSplit, fy)

			// Aperture-grille phosphor triad modulation.
			switch x % 3 {
			case 0:
				r *= 1.0 + phosphorAmp
				g *= 1.0 - phosphorAmp*0.5
				b *= 1.0 - phosphorAmp*0.5
			case 1:
				r *= 1.0 - phosphorAmp*0.5
				g *= 1.0 + phosphorAmp
				b *= 1.0 - phosphorAmp*0.5
			case 2:
				r *= 1.0 - phosphorAmp*0.5
				g *= 1.0 - phosphorAmp*0.5
				b *= 1.0 + phosphorAmp
			}

			mul := scanMul * vignette
			r *= mul
			g *= mul
			b *= mul

			if noiseAmp > 0 {
				grain := (tgltHash01(seedU, x, y)*2.0 - 1.0) * 0.2 * noiseAmp
				r += grain
				g += grain
				b += grain
			}

			tgltWriteMixedPixel(in, out, sRow+x*4, dRow+x*4, r, g, b, cfg.mix)
		}
	}
	return 0
}

func tgltWriteMixedPixel(in, out *image.NRGBA, sOff, dOff int, fxR, fxG, fxB, mix float64) {
	const inv255 = 1.0 / 255.0
	origR := float64(in.Pix[sOff+0]) * inv255
	origG := float64(in.Pix[sOff+1]) * inv255
	origB := float64(in.Pix[sOff+2]) * inv255
	origA := in.Pix[sOff+3]

	outR := origR*(1.0-mix) + mediatexpack.Clamp01(fxR)*mix
	outG := origG*(1.0-mix) + mediatexpack.Clamp01(fxG)*mix
	outB := origB*(1.0-mix) + mediatexpack.Clamp01(fxB)*mix

	out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outR))
	out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outG))
	out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outB))
	out.Pix[dOff+3] = origA
}

func tgltSampleBilinear(in *image.NRGBA, w, h int, x, y float64) (r, g, b float64) {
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
	x1 := x0 + 1
	y1 := y0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	if y1 >= h {
		y1 = h - 1
	}

	fx := x - float64(x0)
	fy := y - float64(y0)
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
	return r, g, b
}

func tgltHash01(seed uint64, x, y int) float64 {
	z := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) * (1.0 / (1 << 53))
}

func tgltComputeDelta(in, out *image.NRGBA, w, h int) (meanDelta, maxDelta float64) {
	const inv255 = 1.0 / 255.0
	sum := 0.0
	maxD := 0.0
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			dr := math.Abs(float64(out.Pix[dOff+0])-float64(in.Pix[sOff+0])) * inv255
			dg := math.Abs(float64(out.Pix[dOff+1])-float64(in.Pix[sOff+1])) * inv255
			db := math.Abs(float64(out.Pix[dOff+2])-float64(in.Pix[sOff+2])) * inv255
			sum += (dr + dg + db) / 3.0
			if dr > maxD {
				maxD = dr
			}
			if dg > maxD {
				maxD = dg
			}
			if db > maxD {
				maxD = db
			}
		}
	}
	return sum / float64(w*h), maxD
}

func tgltRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
