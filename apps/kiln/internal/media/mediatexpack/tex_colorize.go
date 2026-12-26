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

const (
	TexColorizeModeHSV      = "hsv"
	TexColorizeModeColorize = "colorize"
	TexColorizeModeDuotone  = "duotone"
	TexColorizeModeTritone  = "tritone"
)

const (
	tclrDefaultMode       = TexColorizeModeHSV
	tclrDefaultHueShift   = 0.0
	tclrDefaultTargetHue  = 0.0
	tclrDefaultHueRange   = 0.0
	tclrDefaultMinSat     = 0.15
	tclrDefaultSatScale   = 1.0
	tclrDefaultValScale   = 1.0
	tclrDefaultSaturation = 0.7
	tclrDefaultShadow     = "#1a1033"
	tclrDefaultMidtone    = "#cc4466"
	tclrDefaultHighlight  = "#ffdd88"
	tclrDefaultMix        = 1.0
)

// TexColorizeOptions configures TexColorize and TexColorizeFile.
// Use DefaultTexColorizeOptions to start from standard defaults before
// overriding individual fields.
type TexColorizeOptions struct {
	Mode           string
	HueShift       float64
	TargetHue      float64
	HueRange       float64
	MinSat         float64
	SatScale       float64
	ValScale       float64
	Saturation     float64
	ShadowColor    string
	MidtoneColor   string
	HighlightColor string
	Mix            float64
}

// DefaultTexColorizeOptions returns TexColorizeOptions populated with default parameters.
func DefaultTexColorizeOptions() TexColorizeOptions {
	return TexColorizeOptions{
		Mode:           tclrDefaultMode,
		HueShift:       tclrDefaultHueShift,
		TargetHue:      tclrDefaultTargetHue,
		HueRange:       tclrDefaultHueRange,
		MinSat:         tclrDefaultMinSat,
		SatScale:       tclrDefaultSatScale,
		ValScale:       tclrDefaultValScale,
		Saturation:     tclrDefaultSaturation,
		ShadowColor:    tclrDefaultShadow,
		MidtoneColor:   tclrDefaultMidtone,
		HighlightColor: tclrDefaultHighlight,
		Mix:            tclrDefaultMix,
	}
}

// TexColorizeReport summarizes a completed texture recoloring pass.
type TexColorizeReport struct {
	Input          string     `json:"input,omitempty"`
	Output         string     `json:"output,omitempty"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	Mode           string     `json:"mode"`
	ModifiedPixels int        `json:"modifiedPixels"`
	MeanRGBBefore  [3]float64 `json:"meanRgbBefore"`
	MeanRGBAfter   [3]float64 `json:"meanRgbAfter"`
}

type tclrResolved struct {
	mode       string
	hueShift   float64
	targetHue  float64
	hueRange   float64
	minSat     float64
	satScale   float64
	valScale   float64
	saturation float64
	shadow     [3]float64
	midtone    [3]float64
	highlight  [3]float64
	mix        float64
}

// TexColorize recolors img in HSV/HSL space or via duotone/tritone luminance
// remapping while preserving the input alpha channel.
func TexColorize(img image.Image, opts TexColorizeOptions) (*image.NRGBA, TexColorizeReport, error) {
	if img == nil {
		return nil, TexColorizeReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexColorizeReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tclrResolveOptions(opts)
	if err != nil {
		return nil, TexColorizeReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	total := float64(w * h)
	var sumBefore, sumAfter [3]float64
	modified := 0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			origR8 := in.Pix[sOff+0]
			origG8 := in.Pix[sOff+1]
			origB8 := in.Pix[sOff+2]
			origA8 := in.Pix[sOff+3]

			r := float64(origR8) / 255.0
			g := float64(origG8) / 255.0
			b := float64(origB8) / 255.0

			sumBefore[0] += r
			sumBefore[1] += g
			sumBefore[2] += b

			if origA8 == 0 || cfg.mix == 0 {
				out.Pix[dOff+0] = origR8
				out.Pix[dOff+1] = origG8
				out.Pix[dOff+2] = origB8
				out.Pix[dOff+3] = origA8
				sumAfter[0] += r
				sumAfter[1] += g
				sumAfter[2] += b
				continue
			}

			nr, ng, nb, effMix := tclrProcessPixel(r, g, b, cfg)
			if effMix == 0 {
				out.Pix[dOff+0] = origR8
				out.Pix[dOff+1] = origG8
				out.Pix[dOff+2] = origB8
				out.Pix[dOff+3] = origA8
				sumAfter[0] += r
				sumAfter[1] += g
				sumAfter[2] += b
				continue
			}

			fr := r + (nr-r)*effMix
			fg := g + (ng-g)*effMix
			fb := b + (nb-b)*effMix

			r8 := tclrToU8(fr)
			g8 := tclrToU8(fg)
			b8 := tclrToU8(fb)

			out.Pix[dOff+0] = r8
			out.Pix[dOff+1] = g8
			out.Pix[dOff+2] = b8
			out.Pix[dOff+3] = origA8

			if r8 != origR8 || g8 != origG8 || b8 != origB8 {
				modified++
			}

			sumAfter[0] += float64(r8) / 255.0
			sumAfter[1] += float64(g8) / 255.0
			sumAfter[2] += float64(b8) / 255.0
		}
	}

	report := TexColorizeReport{
		Width:          w,
		Height:         h,
		Mode:           cfg.mode,
		ModifiedPixels: modified,
		MeanRGBBefore: [3]float64{
			tclrRound6(sumBefore[0] / total),
			tclrRound6(sumBefore[1] / total),
			tclrRound6(sumBefore[2] / total),
		},
		MeanRGBAfter: [3]float64{
			tclrRound6(sumAfter[0] / total),
			tclrRound6(sumAfter[1] / total),
			tclrRound6(sumAfter[2] / total),
		},
	}
	return out, report, nil
}

// TexColorizeFile reads a PNG or JPEG image from inPath, applies TexColorize,
// and writes the resulting 8-bit RGBA PNG to outPath.
func TexColorizeFile(inPath, outPath string, opts TexColorizeOptions) (TexColorizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexColorizeReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexColorizeReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tclrResolveOptions(opts); err != nil {
		return TexColorizeReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexColorizeReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexColorizeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexColorizeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexColorize(src, opts)
	if err != nil {
		return TexColorizeReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexColorizeReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexColorizeReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tclrResolveOptions(opts TexColorizeOptions) (tclrResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = tclrDefaultMode
	}
	switch mode {
	case TexColorizeModeHSV, TexColorizeModeColorize, TexColorizeModeDuotone, TexColorizeModeTritone:
	default:
		return tclrResolved{}, fmt.Errorf("media: unknown texcolorize mode %q (want hsv, colorize, duotone, or tritone)", opts.Mode)
	}

	if err := tclrCheckRange("hue-shift", opts.HueShift, -360, 360); err != nil {
		return tclrResolved{}, err
	}
	if math.IsNaN(opts.TargetHue) || math.IsInf(opts.TargetHue, 0) || opts.TargetHue < 0 || opts.TargetHue >= 360 {
		return tclrResolved{}, fmt.Errorf("media: target-hue must be in [0, 360), got %v", opts.TargetHue)
	}
	if err := tclrCheckRange("hue-range", opts.HueRange, 0, 180); err != nil {
		return tclrResolved{}, err
	}
	if err := tclrCheckRange("min-sat", opts.MinSat, 0, 1); err != nil {
		return tclrResolved{}, err
	}
	if err := tclrCheckRange("sat-scale", opts.SatScale, 0, 4); err != nil {
		return tclrResolved{}, err
	}
	if err := tclrCheckRange("val-scale", opts.ValScale, 0, 4); err != nil {
		return tclrResolved{}, err
	}
	if err := tclrCheckRange("saturation", opts.Saturation, 0, 1); err != nil {
		return tclrResolved{}, err
	}
	if err := tclrCheckRange("mix", opts.Mix, 0, 1); err != nil {
		return tclrResolved{}, err
	}

	shadowRaw := strings.TrimSpace(opts.ShadowColor)
	if shadowRaw == "" {
		shadowRaw = tclrDefaultShadow
	}
	shadow, err := tclrParseHexRGB("shadow", shadowRaw)
	if err != nil {
		return tclrResolved{}, err
	}

	midtoneRaw := strings.TrimSpace(opts.MidtoneColor)
	if midtoneRaw == "" {
		midtoneRaw = tclrDefaultMidtone
	}
	midtone, err := tclrParseHexRGB("midtone", midtoneRaw)
	if err != nil {
		return tclrResolved{}, err
	}

	highlightRaw := strings.TrimSpace(opts.HighlightColor)
	if highlightRaw == "" {
		highlightRaw = tclrDefaultHighlight
	}
	highlight, err := tclrParseHexRGB("highlight", highlightRaw)
	if err != nil {
		return tclrResolved{}, err
	}

	return tclrResolved{
		mode:       mode,
		hueShift:   opts.HueShift,
		targetHue:  opts.TargetHue,
		hueRange:   opts.HueRange,
		minSat:     opts.MinSat,
		satScale:   opts.SatScale,
		valScale:   opts.ValScale,
		saturation: opts.Saturation,
		shadow:     shadow,
		midtone:    midtone,
		highlight:  highlight,
		mix:        opts.Mix,
	}, nil
}

func tclrCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be in [%g, %g], got %v", name, lo, hi, v)
	}
	return nil
}

func tclrParseHexRGB(name, raw string) ([3]float64, error) {
	if len(raw) != 7 || raw[0] != '#' {
		return [3]float64{}, fmt.Errorf("media: %s must be #RRGGBB, got %q", name, raw)
	}
	v, err := strconv.ParseUint(raw[1:], 16, 24)
	if err != nil {
		return [3]float64{}, fmt.Errorf("media: %s must be #RRGGBB, got %q", name, raw)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tclrProcessPixel(r, g, b float64, cfg tclrResolved) (nr, ng, nb, effMix float64) {
	switch cfg.mode {
	case TexColorizeModeHSV:
		h, s, v := tclrRGBToHSV(r, g, b)
		weight := 1.0
		if cfg.hueRange > 0 {
			if s < cfg.minSat {
				return r, g, b, 0
			}
			diff := math.Abs(h - cfg.targetHue)
			if diff > 180.0 {
				diff = 360.0 - diff
			}
			if diff >= cfg.hueRange {
				return r, g, b, 0
			}
			t := 1.0 - diff/cfg.hueRange
			hueW := t * t * (3.0 - 2.0*t)
			satW := 1.0
			if cfg.minSat > 0 {
				rampTop := cfg.minSat + 0.05
				if rampTop > 1.0 {
					rampTop = 1.0
				}
				if s < rampTop && rampTop > cfg.minSat {
					st := (s - cfg.minSat) / (rampTop - cfg.minSat)
					satW = st * st * (3.0 - 2.0*st)
				}
			}
			weight = hueW * satW
			if weight <= 0 {
				return r, g, b, 0
			}
		}
		nh := tclrWrapHue(h + cfg.hueShift)
		ns := tclrClamp01(s * cfg.satScale)
		nv := tclrClamp01(v * cfg.valScale)
		nr, ng, nb = tclrHSVToRGB(nh, ns, nv)
		return nr, ng, nb, cfg.mix * weight

	case TexColorizeModeColorize:
		maxC := math.Max(r, math.Max(g, b))
		minC := math.Min(r, math.Min(g, b))
		l := 0.5 * (maxC + minC)
		nr, ng, nb = tclrHSLToRGB(cfg.targetHue, cfg.saturation, l)
		return nr, ng, nb, cfg.mix

	case TexColorizeModeDuotone:
		l := tclrClamp01(0.2126*r + 0.7152*g + 0.0722*b)
		nr = cfg.shadow[0] + (cfg.highlight[0]-cfg.shadow[0])*l
		ng = cfg.shadow[1] + (cfg.highlight[1]-cfg.shadow[1])*l
		nb = cfg.shadow[2] + (cfg.highlight[2]-cfg.shadow[2])*l
		return nr, ng, nb, cfg.mix

	case TexColorizeModeTritone:
		l := tclrClamp01(0.2126*r + 0.7152*g + 0.0722*b)
		if l <= 0.5 {
			t := l * 2.0
			nr = cfg.shadow[0] + (cfg.midtone[0]-cfg.shadow[0])*t
			ng = cfg.shadow[1] + (cfg.midtone[1]-cfg.shadow[1])*t
			nb = cfg.shadow[2] + (cfg.midtone[2]-cfg.shadow[2])*t
		} else {
			t := (l - 0.5) * 2.0
			nr = cfg.midtone[0] + (cfg.highlight[0]-cfg.midtone[0])*t
			ng = cfg.midtone[1] + (cfg.highlight[1]-cfg.midtone[1])*t
			nb = cfg.midtone[2] + (cfg.highlight[2]-cfg.midtone[2])*t
		}
		return nr, ng, nb, cfg.mix
	}
	return r, g, b, 0
}

func tclrRGBToHSV(r, g, b float64) (h, s, v float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	delta := maxC - minC
	v = maxC
	if maxC > 0 {
		s = delta / maxC
	}
	if delta == 0 {
		return 0, s, v
	}
	switch maxC {
	case r:
		h = 60.0 * math.Mod((g-b)/delta, 6.0)
	case g:
		h = 60.0 * ((b-r)/delta + 2.0)
	default:
		h = 60.0 * ((r-g)/delta + 4.0)
	}
	return tclrWrapHue(h), s, v
}

func tclrHSVToRGB(h, s, v float64) (r, g, b float64) {
	h = tclrWrapHue(h)
	s = tclrClamp01(s)
	v = tclrClamp01(v)
	c := v * s
	x := c * (1.0 - math.Abs(math.Mod(h/60.0, 2.0)-1.0))
	m := v - c
	var r1, g1, b1 float64
	switch int(h/60.0) % 6 {
	case 0:
		r1, g1, b1 = c, x, 0
	case 1:
		r1, g1, b1 = x, c, 0
	case 2:
		r1, g1, b1 = 0, c, x
	case 3:
		r1, g1, b1 = 0, x, c
	case 4:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return tclrClamp01(r1 + m), tclrClamp01(g1 + m), tclrClamp01(b1 + m)
}

func tclrHSLToRGB(h, s, l float64) (r, g, b float64) {
	h = tclrWrapHue(h)
	s = tclrClamp01(s)
	l = tclrClamp01(l)
	c := (1.0 - math.Abs(2.0*l-1.0)) * s
	x := c * (1.0 - math.Abs(math.Mod(h/60.0, 2.0)-1.0))
	m := l - c*0.5
	var r1, g1, b1 float64
	switch int(h/60.0) % 6 {
	case 0:
		r1, g1, b1 = c, x, 0
	case 1:
		r1, g1, b1 = x, c, 0
	case 2:
		r1, g1, b1 = 0, c, x
	case 3:
		r1, g1, b1 = 0, x, c
	case 4:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return tclrClamp01(r1 + m), tclrClamp01(g1 + m), tclrClamp01(b1 + m)
}

func tclrWrapHue(h float64) float64 {
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	if h >= 360.0 {
		h = 0
	}
	return h
}

func tclrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tclrToU8(v float64) uint8 {
	return uint8(math.Round(tclrClamp01(v) * 255.0))
}

func tclrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
