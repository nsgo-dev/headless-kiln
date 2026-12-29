package mediatrimsheet

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported presets for TexGradientMap and TexGradientMapFile.
const (
	TexGradientMapPresetCustom  = "custom"
	TexGradientMapPresetFire    = "fire"
	TexGradientMapPresetIce     = "ice"
	TexGradientMapPresetThermal = "thermal"
	TexGradientMapPresetTerrain = "terrain"
	TexGradientMapPresetGold    = "gold"
	TexGradientMapPresetToxic   = "toxic"
	TexGradientMapPresetSunset  = "sunset"
)

// Supported interpolation modes for TexGradientMap and TexGradientMapFile.
const (
	TexGradientMapInterpLinear   = "linear"
	TexGradientMapInterpSmooth   = "smooth"
	TexGradientMapInterpConstant = "constant"
)

// Supported scalar source channels for TexGradientMap and TexGradientMapFile.
const (
	TexGradientMapSourceLuma = "luma"
	TexGradientMapSourceR    = "r"
	TexGradientMapSourceG    = "g"
	TexGradientMapSourceB    = "b"
	TexGradientMapSourceA    = "a"
)

const (
	tgrmpDefaultMix = 1.0
)

// TexGradientStop defines one control point on a color ramp.
// Pos and RGB components are normalized to [0, 1].
type TexGradientStop struct {
	Pos float64
	R   float64
	G   float64
	B   float64
}

// TexGradientMapOptions configures TexGradientMap and TexGradientMapFile.
// Start from DefaultTexGradientMapOptions when overriding individual fields.
type TexGradientMapOptions struct {
	Preset      string
	Stops       string
	CustomStops []TexGradientStop
	Interp      string
	Source      string
	Mix         float64
	Invert      bool
	LinearLight bool
}

// DefaultTexGradientMapOptions returns gradient-map options with defaults set.
func DefaultTexGradientMapOptions() TexGradientMapOptions {
	return TexGradientMapOptions{
		Preset:      TexGradientMapPresetCustom,
		Stops:       "",
		Interp:      TexGradientMapInterpLinear,
		Source:      TexGradientMapSourceLuma,
		Mix:         tgrmpDefaultMix,
		Invert:      false,
		LinearLight: false,
	}
}

// TexGradientMapReport summarizes a completed gradient-map remapping pass.
type TexGradientMapReport struct {
	Input     string     `json:"input,omitempty"`
	Output    string     `json:"output,omitempty"`
	Width     int        `json:"width"`
	Height    int        `json:"height"`
	Preset    string     `json:"preset"`
	Interp    string     `json:"interp"`
	Source    string     `json:"source"`
	StopCount int        `json:"stopCount"`
	Mix       float64    `json:"mix"`
	Invert    bool       `json:"invert"`
	MeanRGB   [3]float64 `json:"meanRGB"`
}

type tgrmpStop struct {
	pos  float64
	r    float64
	g    float64
	b    float64
	linR float64
	linG float64
	linB float64
}

type tgrmpResolved struct {
	preset      string
	interp      string
	source      string
	mix         float64
	invert      bool
	linearLight bool
	stops       []tgrmpStop
}

// TexGradientMap remaps a grayscale, luminance, or single-channel texture
// through a multi-stop color ramp (Blender ColorRamp / Substance Gradient Map),
// preserving the input alpha channel untouched.
func TexGradientMap(img image.Image, opts TexGradientMapOptions) (*image.NRGBA, TexGradientMapReport, error) {
	if img == nil {
		return nil, TexGradientMapReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexGradientMapReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tgrmpResolveOptions(opts)
	if err != nil {
		return nil, TexGradientMapReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumR, sumG, sumB float64
	n := float64(w * h)

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			sr := float64(in.Pix[sOff+0]) / 255.0
			sg := float64(in.Pix[sOff+1]) / 255.0
			sb := float64(in.Pix[sOff+2]) / 255.0
			sa := in.Pix[sOff+3]

			t := TgrmpSampleSource(cfg.source, sr, sg, sb, float64(sa)/255.0)
			if cfg.invert {
				t = 1.0 - t
			}

			mr, mg, mb := tgrmpEvalRamp(cfg.stops, t, cfg.interp, cfg.linearLight)

			var fr, fg, fb float64
			if cfg.mix >= 1.0 {
				if cfg.linearLight {
					fr = LinearToSRGB(mr)
					fg = LinearToSRGB(mg)
					fb = LinearToSRGB(mb)
				} else {
					fr, fg, fb = mr, mg, mb
				}
			} else if cfg.mix <= 0.0 {
				fr, fg, fb = sr, sg, sb
			} else if cfg.linearLight {
				lr := SrgbToLinear(sr)*(1.0-cfg.mix) + mr*cfg.mix
				lg := SrgbToLinear(sg)*(1.0-cfg.mix) + mg*cfg.mix
				lb := SrgbToLinear(sb)*(1.0-cfg.mix) + mb*cfg.mix
				fr = LinearToSRGB(lr)
				fg = LinearToSRGB(lg)
				fb = LinearToSRGB(lb)
			} else {
				fr = sr*(1.0-cfg.mix) + mr*cfg.mix
				fg = sg*(1.0-cfg.mix) + mg*cfg.mix
				fb = sb*(1.0-cfg.mix) + mb*cfg.mix
			}

			qr := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fr))
			qg := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fg))
			qb := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fb))
			out.Pix[dOff+0] = qr
			out.Pix[dOff+1] = qg
			out.Pix[dOff+2] = qb
			out.Pix[dOff+3] = sa

			sumR += float64(qr) / 255.0
			sumG += float64(qg) / 255.0
			sumB += float64(qb) / 255.0
		}
	}

	report := TexGradientMapReport{
		Width:     w,
		Height:    h,
		Preset:    cfg.preset,
		Interp:    cfg.interp,
		Source:    cfg.source,
		StopCount: len(cfg.stops),
		Mix:       tgrmpRound6(cfg.mix),
		Invert:    cfg.invert,
		MeanRGB: [3]float64{
			tgrmpRound6(sumR / n),
			tgrmpRound6(sumG / n),
			tgrmpRound6(sumB / n),
		},
	}
	return out, report, nil
}

// TexGradientMapFile reads an input image from inPath, applies TexGradientMap,
// and writes the 8-bit RGBA PNG result to outPath.
func TexGradientMapFile(inPath, outPath string, opts TexGradientMapOptions) (TexGradientMapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexGradientMapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexGradientMapReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tgrmpResolveOptions(opts); err != nil {
		return TexGradientMapReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexGradientMapReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexGradientMapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexGradientMapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexGradientMap(src, opts)
	if err != nil {
		return TexGradientMapReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexGradientMapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexGradientMapReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tgrmpResolveOptions(opts TexGradientMapOptions) (tgrmpResolved, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = TexGradientMapPresetCustom
	}
	switch preset {
	case TexGradientMapPresetCustom,
		TexGradientMapPresetFire,
		TexGradientMapPresetIce,
		TexGradientMapPresetThermal,
		TexGradientMapPresetTerrain,
		TexGradientMapPresetGold,
		TexGradientMapPresetToxic,
		TexGradientMapPresetSunset:
	default:
		return tgrmpResolved{}, fmt.Errorf("media: preset must be custom, fire, ice, thermal, terrain, gold, toxic, or sunset, got %q", opts.Preset)
	}

	interp := strings.ToLower(strings.TrimSpace(opts.Interp))
	if interp == "" {
		interp = TexGradientMapInterpLinear
	}
	switch interp {
	case TexGradientMapInterpLinear, TexGradientMapInterpSmooth, TexGradientMapInterpConstant:
	default:
		return tgrmpResolved{}, fmt.Errorf("media: interp must be linear, smooth, or constant, got %q", opts.Interp)
	}

	source := strings.ToLower(strings.TrimSpace(opts.Source))
	if source == "" {
		source = TexGradientMapSourceLuma
	}
	switch source {
	case TexGradientMapSourceLuma, TexGradientMapSourceR, TexGradientMapSourceG, TexGradientMapSourceB, TexGradientMapSourceA:
	default:
		return tgrmpResolved{}, fmt.Errorf("media: source must be luma, r, g, b, or a, got %q", opts.Source)
	}

	if !tgrmpFiniteInRange(opts.Mix, 0, 1) {
		return tgrmpResolved{}, fmt.Errorf("media: mix must be in [0, 1], got %v", opts.Mix)
	}

	var rawStops []TexGradientStop
	var err error
	switch {
	case len(opts.CustomStops) > 0:
		rawStops, err = tgrmpValidateStops(opts.CustomStops)
		if err != nil {
			return tgrmpResolved{}, err
		}
	case strings.TrimSpace(opts.Stops) != "":
		rawStops, err = tgrmpParseStops(opts.Stops)
		if err != nil {
			return tgrmpResolved{}, diag.Usagef("-stops: %v", err)
		}
	case preset != TexGradientMapPresetCustom:
		rawStops, err = tgrmpPresetStops(preset)
		if err != nil {
			return tgrmpResolved{}, err
		}
	default:
		return tgrmpResolved{}, fmt.Errorf("media: custom preset requires stops (set -stops or choose a built-in -preset)")
	}

	stops := make([]tgrmpStop, len(rawStops))
	for i, s := range rawStops {
		stops[i] = tgrmpStop{
			pos:  s.Pos,
			r:    s.R,
			g:    s.G,
			b:    s.B,
			linR: SrgbToLinear(s.R),
			linG: SrgbToLinear(s.G),
			linB: SrgbToLinear(s.B),
		}
	}

	return tgrmpResolved{
		preset:      preset,
		interp:      interp,
		source:      source,
		mix:         opts.Mix,
		invert:      opts.Invert,
		linearLight: opts.LinearLight,
		stops:       stops,
	}, nil
}

func tgrmpValidateStops(in []TexGradientStop) ([]TexGradientStop, error) {
	if len(in) < 2 {
		return nil, fmt.Errorf("media: gradient ramp requires at least 2 stops, got %d", len(in))
	}
	out := make([]TexGradientStop, len(in))
	for i, s := range in {
		if !tgrmpFiniteInRange(s.Pos, 0, 1) {
			return nil, fmt.Errorf("media: stop %d position must be in [0, 1], got %v", i, s.Pos)
		}
		if !tgrmpFiniteInRange(s.R, 0, 1) || !tgrmpFiniteInRange(s.G, 0, 1) || !tgrmpFiniteInRange(s.B, 0, 1) {
			return nil, fmt.Errorf("media: stop %d RGB must be in [0, 1], got (%v, %v, %v)", i, s.R, s.G, s.B)
		}
		out[i] = s
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Pos < out[j].Pos
	})
	return out, nil
}

func tgrmpParseStops(spec string) ([]TexGradientStop, error) {
	parts := strings.Split(spec, ",")
	if len(parts) < 2 {
		return nil, fmt.Errorf("media: stops must contain at least 2 comma-separated entries, got %q", spec)
	}

	hasPos := false
	hasNoPos := false
	stops := make([]TexGradientStop, len(parts))

	for i, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return nil, fmt.Errorf("media: empty stop entry at index %d in %q", i, spec)
		}
		if idx := strings.IndexByte(tok, ':'); idx >= 0 {
			hasPos = true
			posStr := strings.TrimSpace(tok[:idx])
			hexStr := strings.TrimSpace(tok[idx+1:])
			pos, err := strconv.ParseFloat(posStr, 64)
			if err != nil || !tgrmpFiniteInRange(pos, 0, 1) {
				return nil, fmt.Errorf("media: stop %d position must be in [0, 1], got %q", i, posStr)
			}
			r, g, b, err := TgrmpParseHexRRGGBB(hexStr)
			if err != nil {
				return nil, fmt.Errorf("media: stop %d color %w", i, err)
			}
			stops[i] = TexGradientStop{Pos: pos, R: r, G: g, B: b}
		} else {
			hasNoPos = true
			r, g, b, err := TgrmpParseHexRRGGBB(tok)
			if err != nil {
				return nil, fmt.Errorf("media: stop %d color %w", i, err)
			}
			stops[i] = TexGradientStop{
				Pos: float64(i) / float64(len(parts)-1),
				R:   r,
				G:   g,
				B:   b,
			}
		}
	}

	if hasPos && hasNoPos {
		return nil, fmt.Errorf("media: stops cannot mix pos:#RRGGBB and #RRGGBB shorthand in %q", spec)
	}

	sort.SliceStable(stops, func(i, j int) bool {
		return stops[i].Pos < stops[j].Pos
	})
	return stops, nil
}

func tgrmpPresetStops(preset string) ([]TexGradientStop, error) {
	var spec string
	switch preset {
	case TexGradientMapPresetFire:
		spec = "0:#0a0204,0.25:#660800,0.5:#cc2e00,0.75:#ff9900,0.92:#ffee66,1:#fffff0"
	case TexGradientMapPresetIce:
		spec = "0:#040d1f,0.25:#0d3b66,0.55:#2ec4e6,0.8:#9be8ff,1:#f2fbff"
	case TexGradientMapPresetThermal:
		spec = "0:#000004,0.2:#2c115f,0.4:#721f81,0.6:#d9384a,0.8:#fc9d2b,1:#fcfdbf"
	case TexGradientMapPresetTerrain:
		spec = "0:#0b2447,0.22:#1b5c91,0.36:#d6c38d,0.55:#4a7c3a,0.78:#6e675f,0.92:#d8dee6,1:#ffffff"
	case TexGradientMapPresetGold:
		spec = "0:#1f1203,0.3:#6b440c,0.6:#c8921e,0.85:#f5cc4c,1:#fff6cc"
	case TexGradientMapPresetToxic:
		spec = "0:#070d06,0.28:#1a3b14,0.58:#3ea81e,0.84:#a6f024,1:#e8ff99"
	case TexGradientMapPresetSunset:
		spec = "0:#140f2d,0.25:#4b1d52,0.52:#b8334a,0.78:#f27a38,1:#ffe08a"
	default:
		return nil, fmt.Errorf("media: unknown gradient preset %q", preset)
	}
	return tgrmpParseStops(spec)
}

func TgrmpSampleSource(source string, r, g, b, a float64) float64 {
	switch source {
	case TexGradientMapSourceR:
		return r
	case TexGradientMapSourceG:
		return g
	case TexGradientMapSourceB:
		return b
	case TexGradientMapSourceA:
		return a
	default:
		return 0.2126*r + 0.7152*g + 0.0722*b
	}
}

func tgrmpEvalRamp(stops []tgrmpStop, t float64, interp string, linearLight bool) (float64, float64, float64) {
	t = mediatexpack.Clamp01(t)
	first := stops[0]
	if t <= first.pos {
		if linearLight {
			return first.linR, first.linG, first.linB
		}
		return first.r, first.g, first.b
	}
	last := stops[len(stops)-1]
	if t >= last.pos {
		if linearLight {
			return last.linR, last.linG, last.linB
		}
		return last.r, last.g, last.b
	}

	idx := 0
	for i := 0; i < len(stops)-1; i++ {
		if t >= stops[i].pos {
			idx = i
		} else {
			break
		}
	}

	a := stops[idx]
	b := stops[idx+1]

	if interp == TexGradientMapInterpConstant {
		if linearLight {
			return a.linR, a.linG, a.linB
		}
		return a.r, a.g, a.b
	}

	span := b.pos - a.pos
	u := 0.0
	if span > 1e-12 {
		u = (t - a.pos) / span
	} else {
		u = 1.0
	}
	if interp == TexGradientMapInterpSmooth {
		u = u * u * (3.0 - 2.0*u)
	}

	if linearLight {
		return a.linR + (b.linR-a.linR)*u,
			a.linG + (b.linG-a.linG)*u,
			a.linB + (b.linB-a.linB)*u
	}
	return a.r + (b.r-a.r)*u,
		a.g + (b.g-a.g)*u,
		a.b + (b.b-a.b)*u
}

func TgrmpParseHexRRGGBB(raw string) (float64, float64, float64, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, fmt.Errorf("must be a #RRGGBB hex string, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("must be a #RRGGBB hex string, got %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return r, g, b, nil
}

func tgrmpFiniteInRange(v, minV, maxV float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= minV && v <= maxV
}

func tgrmpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
