package mediatexpack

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
)

// Supported chroma-key presets and color distance spaces for KeyTexChroma.
const (
	TexChromaKeyAuto    = "auto"
	TexChromaKeyGreen   = "green"
	TexChromaKeyBlue    = "blue"
	TexChromaKeyMagenta = "magenta"
	TexChromaKeyBlack   = "black"
	TexChromaKeyWhite   = "white"

	TexChromaSpaceYCbCr = "ycbcr"
	TexChromaSpaceRGB   = "rgb"
)

// TexChromaOptions configures KeyTexChroma and KeyTexChromaFile.
// Use DefaultTexChromaOptions when overriding non-zero defaults to 0 (such as
// Tolerance: 0, Softness: 0, or Despill: 0); a bare zero-value
// TexChromaOptions{} applies all defaults (Key="auto", Space="ycbcr",
// Tolerance=0.15, Softness=0.10, Despill=0.75, Erode=0, Invert=false).
type TexChromaOptions struct {
	Key          string
	Space        string
	Tolerance    float64
	ToleranceSet bool
	Softness     float64
	SoftnessSet  bool
	Despill      float64
	DespillSet   bool
	Erode        int
	Invert       bool
}

// DefaultTexChromaOptions returns chroma-key options with all defaults explicitly set.
func DefaultTexChromaOptions() TexChromaOptions {
	return TexChromaOptions{
		Key:          TexChromaKeyAuto,
		Space:        TexChromaSpaceYCbCr,
		Tolerance:    0.15,
		ToleranceSet: true,
		Softness:     0.10,
		SoftnessSet:  true,
		Despill:      0.75,
		DespillSet:   true,
		Erode:        0,
		Invert:       false,
	}
}

// TexChromaReport summarizes a completed chroma-key background removal pass.
type TexChromaReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	Width               int     `json:"width"`
	Height              int     `json:"height"`
	Key                 string  `json:"key"`
	Space               string  `json:"space"`
	Tolerance           float64 `json:"tolerance"`
	Softness            float64 `json:"softness"`
	Despill             float64 `json:"despill"`
	Erode               int     `json:"erode"`
	Invert              bool    `json:"invert"`
	TransparentFraction float64 `json:"transparentFraction"`
	OpaqueFraction      float64 `json:"opaqueFraction"`
	SemiFraction        float64 `json:"semiFraction"`
}

type tchrRGB struct {
	r, g, b uint8
}

type tchrResolved struct {
	autoKey   bool
	keyRGB    tchrRGB
	space     string
	tolerance float64
	softness  float64
	despill   float64
	erode     int
	invert    bool
}

// KeyTexChroma removes a chroma-key or solid-color backdrop from src with
// smoothstep alpha feathering, optional edge spill decontamination, and
// optional alpha matte erosion.
func KeyTexChroma(src image.Image, opts TexChromaOptions) (*image.NRGBA, TexChromaReport, error) {
	if src == nil {
		return nil, TexChromaReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexChromaReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tchrResolveOptions(opts)
	if err != nil {
		return nil, TexChromaReport{}, err
	}

	keyRGB := cfg.keyRGB
	if cfg.autoKey {
		keyRGB = tchrSampleCorners(in, w, h)
	}
	keyHex := fmt.Sprintf("#%02x%02x%02x", keyRGB.r, keyRGB.g, keyRGB.b)

	kr := float64(keyRGB.r) / 255.0
	kg := float64(keyRGB.g) / 255.0
	kb := float64(keyRGB.b) / 255.0
	ky, kcb, kcr := tchrRGBToYCbCr(kr, kg, kb)
	kChroma := math.Hypot(kcb, kcr)
	// Give luma full weight for achromatic keys (black/white/gray) and low weight
	// for chromatic screens (green/blue/magenta) so shaded backdrops key cleanly.
	lumaWeight := 0.15
	if kChroma < 0.15 {
		t := kChroma / 0.15
		lumaWeight = 1.0 - 0.85*t
	}

	n := w * h
	dists := make([]float64, n)
	mattes := make([]float64, n)
	alphas := make([]float64, n)

	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			inA := float64(in.Pix[po+3]) / 255.0

			var dist float64
			if cfg.space == TexChromaSpaceRGB {
				dr := r - kr
				dg := g - kg
				db := b - kb
				dist = math.Sqrt((dr*dr + dg*dg + db*db) / 3.0)
			} else {
				py, pcb, pcr := tchrRGBToYCbCr(r, g, b)
				dy := (py - ky) * lumaWeight
				dcb := pcb - kcb
				dcr := pcr - kcr
				dist = math.Sqrt(dcb*dcb + dcr*dcr + dy*dy)
			}

			matte := tchrSmoothstep(cfg.tolerance, cfg.tolerance+cfg.softness, dist)
			if cfg.invert {
				matte = 1.0 - matte
			}

			idx := row + x
			dists[idx] = dist
			mattes[idx] = matte
			alphas[idx] = inA * matte
		}
	}

	if cfg.erode > 0 {
		alphas = tchrErodeAlpha(alphas, w, h, cfg.erode)
	}

	despillRange := math.Max(cfg.softness*2.0, 0.15)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	transCount := 0
	opaqueCount := 0
	semiCount := 0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0

			if cfg.despill > 0 && !cfg.invert {
				prox := 1.0 - tchrSmoothstep(cfg.tolerance, cfg.tolerance+despillRange, dists[idx])
				if mProx := 1.0 - mattes[idx]; mProx > prox {
					prox = mProx
				}
				if prox > 0 {
					r, g, b = tchrDespillPixel(r, g, b, kr, kg, kb, cfg.despill*prox)
				}
			}

			qa := QuantizeU8(alphas[idx])
			af := float64(qa) / 255.0
			switch {
			case af < 0.05:
				transCount++
			case af > 0.95:
				opaqueCount++
			default:
				semiCount++
			}

			do := dRow + x*4
			out.Pix[do+0] = QuantizeU8(r)
			out.Pix[do+1] = QuantizeU8(g)
			out.Pix[do+2] = QuantizeU8(b)
			out.Pix[do+3] = qa
		}
	}

	invN := 1.0 / float64(n)
	report := TexChromaReport{
		Width:               w,
		Height:              h,
		Key:                 keyHex,
		Space:               cfg.space,
		Tolerance:           cfg.tolerance,
		Softness:            cfg.softness,
		Despill:             cfg.despill,
		Erode:               cfg.erode,
		Invert:              cfg.invert,
		TransparentFraction: tchrRound6(float64(transCount) * invN),
		OpaqueFraction:      tchrRound6(float64(opaqueCount) * invN),
		SemiFraction:        tchrRound6(float64(semiCount) * invN),
	}
	return out, report, nil
}

// KeyTexChromaFile reads a PNG or JPEG image from inPath, applies KeyTexChroma,
// and atomically writes the resulting transparent PNG to outPath.
func KeyTexChromaFile(inPath, outPath string, opts TexChromaOptions) (TexChromaReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexChromaReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexChromaReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tchrResolveOptions(opts); err != nil {
		return TexChromaReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexChromaReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexChromaReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexChromaReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := KeyTexChroma(src, opts)
	if err != nil {
		return TexChromaReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexChromaReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexChromaReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// ParseTexChromaKey validates a -key value (auto, named preset, or #RRGGBB).
func ParseTexChromaKey(raw string) (string, error) {
	autoKey, rgb, err := tchrParseKey(raw)
	if err != nil {
		return "", err
	}
	if autoKey {
		return TexChromaKeyAuto, nil
	}
	return fmt.Sprintf("#%02x%02x%02x", rgb.r, rgb.g, rgb.b), nil
}

func tchrResolveOptions(opts TexChromaOptions) (tchrResolved, error) {
	autoKey, keyRGB, err := tchrParseKey(opts.Key)
	if err != nil {
		return tchrResolved{}, err
	}

	space := strings.ToLower(strings.TrimSpace(opts.Space))
	if space == "" {
		space = TexChromaSpaceYCbCr
	}
	switch space {
	case TexChromaSpaceYCbCr, TexChromaSpaceRGB:
	default:
		return tchrResolved{}, fmt.Errorf("media: space must be %q or %q, got %q", TexChromaSpaceYCbCr, TexChromaSpaceRGB, opts.Space)
	}

	tolerance := opts.Tolerance
	if !opts.ToleranceSet && tolerance == 0 {
		tolerance = 0.15
	}
	if err := tchrCheckRange("tolerance", tolerance, 0.0, 1.0); err != nil {
		return tchrResolved{}, err
	}

	softness := opts.Softness
	if !opts.SoftnessSet && softness == 0 {
		softness = 0.10
	}
	if err := tchrCheckRange("softness", softness, 0.0, 1.0); err != nil {
		return tchrResolved{}, err
	}

	despill := opts.Despill
	if !opts.DespillSet && despill == 0 {
		despill = 0.75
	}
	if err := tchrCheckRange("despill", despill, 0.0, 1.0); err != nil {
		return tchrResolved{}, err
	}

	if opts.Erode < 0 || opts.Erode > 4 {
		return tchrResolved{}, fmt.Errorf("media: erode must be between 0 and 4, got %d", opts.Erode)
	}

	return tchrResolved{
		autoKey:   autoKey,
		keyRGB:    keyRGB,
		space:     space,
		tolerance: tolerance,
		softness:  softness,
		despill:   despill,
		erode:     opts.Erode,
		invert:    opts.Invert,
	}, nil
}

func tchrParseKey(raw string) (bool, tchrRGB, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == TexChromaKeyAuto {
		return true, tchrRGB{}, nil
	}
	switch s {
	case TexChromaKeyGreen:
		return false, tchrRGB{r: 0, g: 255, b: 0}, nil
	case TexChromaKeyBlue:
		return false, tchrRGB{r: 0, g: 0, b: 255}, nil
	case TexChromaKeyMagenta:
		return false, tchrRGB{r: 255, g: 0, b: 255}, nil
	case TexChromaKeyBlack:
		return false, tchrRGB{r: 0, g: 0, b: 0}, nil
	case TexChromaKeyWhite:
		return false, tchrRGB{r: 255, g: 255, b: 255}, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err == nil {
			return false, tchrRGB{
				r: uint8((v >> 16) & 0xff),
				g: uint8((v >> 8) & 0xff),
				b: uint8(v & 0xff),
			}, nil
		}
	}
	return false, tchrRGB{}, fmt.Errorf("media: key must be %q, %q, %q, %q, %q, %q, or #RRGGBB, got %q",
		TexChromaKeyAuto, TexChromaKeyGreen, TexChromaKeyBlue, TexChromaKeyMagenta, TexChromaKeyBlack, TexChromaKeyWhite, raw)
}

func tchrSampleCorners(img *image.NRGBA, w, h int) tchrRGB {
	coords := [4][2]int{
		{0, 0},
		{w - 1, 0},
		{0, h - 1},
		{w - 1, h - 1},
	}
	var rs, gs, bs [4]int
	for i, c := range coords {
		off := c[1]*img.Stride + c[0]*4
		rs[i] = int(img.Pix[off+0])
		gs[i] = int(img.Pix[off+1])
		bs[i] = int(img.Pix[off+2])
	}
	return tchrRGB{
		r: tchrMedian4(rs),
		g: tchrMedian4(gs),
		b: tchrMedian4(bs),
	}
}

func tchrMedian4(vals [4]int) uint8 {
	s := vals[:]
	sort.Ints(s)
	return uint8((s[1] + s[2] + 1) / 2)
}

func tchrRGBToYCbCr(r, g, b float64) (y, cb, cr float64) {
	y = 0.299*r + 0.587*g + 0.114*b
	cb = -0.168736*r - 0.331264*g + 0.5*b
	cr = 0.5*r - 0.418688*g - 0.081312*b
	return y, cb, cr
}

func tchrSmoothstep(edge0, edge1, x float64) float64 {
	if x <= edge0 {
		return 0.0
	}
	if edge1 <= edge0 || x >= edge1 {
		return 1.0
	}
	t := (x - edge0) / (edge1 - edge0)
	return t * t * (3.0 - 2.0*t)
}

// tchrDespillPixel suppresses key-color fringe proportionally to strength in [0..1].
// For primary-dominant keys (green/blue/red), it clamps excess in the dominant
// channel above max(other two). For secondary-dominant keys (magenta/cyan/yellow),
// it clamps the shared excess of the two dominant channels above the third.
// Achromatic keys (black/white/gray) are left unchanged.
func tchrDespillPixel(r, g, b, kr, kg, kb, strength float64) (float64, float64, float64) {
	strength = Clamp01(strength)
	if strength <= 0 {
		return r, g, b
	}
	kMax := math.Max(kr, math.Max(kg, kb))
	kMin := math.Min(kr, math.Min(kg, kb))
	if kMax-kMin < 0.05 {
		return r, g, b
	}

	const primaryMargin = 0.05
	switch {
	case kg > kr+primaryMargin && kg > kb+primaryMargin:
		limit := math.Max(r, b)
		if g > limit {
			g -= (g - limit) * strength
		}
	case kb > kr+primaryMargin && kb > kg+primaryMargin:
		limit := math.Max(r, g)
		if b > limit {
			b -= (b - limit) * strength
		}
	case kr > kg+primaryMargin && kr > kb+primaryMargin:
		limit := math.Max(g, b)
		if r > limit {
			r -= (r - limit) * strength
		}
	case kr > kg+primaryMargin && kb > kg+primaryMargin:
		// Magenta-family key: suppress shared R/B excess above G.
		shared := math.Min(r, b)
		if shared > g {
			excess := (shared - g) * strength
			r -= excess
			b -= excess
		}
	case kg > kr+primaryMargin && kb > kr+primaryMargin:
		// Cyan-family key: suppress shared G/B excess above R.
		shared := math.Min(g, b)
		if shared > r {
			excess := (shared - r) * strength
			g -= excess
			b -= excess
		}
	case kr > kb+primaryMargin && kg > kb+primaryMargin:
		// Yellow-family key: suppress shared R/G excess above B.
		shared := math.Min(r, g)
		if shared > b {
			excess := (shared - b) * strength
			r -= excess
			g -= excess
		}
	}
	return Clamp01(r), Clamp01(g), Clamp01(b)
}

// tchrErodeAlpha applies a separable 2D minimum filter of radius pixels to
// shrink the alpha matte and remove stubborn backdrop halos.
func tchrErodeAlpha(alpha []float64, w, h, radius int) []float64 {
	n := w * h
	tmp := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			m := alpha[row+x]
			x0 := max(0, x-radius)
			x1 := min(w-1, x+radius)
			for nx := x0; nx <= x1; nx++ {
				if v := alpha[row+nx]; v < m {
					m = v
				}
			}
			tmp[row+x] = m
		}
	}

	out := make([]float64, n)
	for y := range h {
		y0 := max(0, y-radius)
		y1 := min(h-1, y+radius)
		row := y * w
		for x := range w {
			m := tmp[row+x]
			for ny := y0; ny <= y1; ny++ {
				if v := tmp[ny*w+x]; v < m {
					m = v
				}
			}
			out[row+x] = m
		}
	}
	return out
}

func tchrCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tchrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
