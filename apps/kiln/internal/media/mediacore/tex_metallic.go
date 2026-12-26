package mediacore

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexMetallicMode names a procedural PBR metallic mask synthesis mode.
type TexMetallicMode string

const (
	TexMetallicLumaSat   TexMetallicMode = "luma-sat"
	TexMetallicEdgeWear  TexMetallicMode = "edge-wear"
	TexMetallicPainted   TexMetallicMode = "painted"
	TexMetallicThreshold TexMetallicMode = "threshold"
)

// TexMetallicModes returns all supported metallic mask modes in deterministic order.
func TexMetallicModes() []TexMetallicMode {
	return []TexMetallicMode{
		TexMetallicLumaSat,
		TexMetallicEdgeWear,
		TexMetallicPainted,
		TexMetallicThreshold,
	}
}

// ParseTexMetallicMode parses a metallic mask synthesis mode name.
func ParseTexMetallicMode(s string) (TexMetallicMode, error) {
	m := TexMetallicMode(strings.ToLower(strings.TrimSpace(s)))
	switch m {
	case TexMetallicLumaSat,
		TexMetallicEdgeWear,
		TexMetallicPainted,
		TexMetallicThreshold:
		return m, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want luma-sat, edge-wear, painted or threshold)", s)
	}
}

// TexMetallicOptions configures SynthesizeTexMetallic and SynthesizeTexMetallicFile.
// Use DefaultTexMetallicOptions when overriding fields to zero/false (such as
// Softness: 0, RustCut: 0, Seed: 0 or Tileable: false); a bare zero-value
// TexMetallicOptions{} applies all defaults.
type TexMetallicOptions struct {
	Mode         TexMetallicMode
	Threshold    float64
	ThresholdSet bool
	Softness     float64
	SoftnessSet  bool
	LumaMin      float64
	LumaMinSet   bool
	SatMax       float64
	SatMaxSet    bool
	EdgeWear     float64
	EdgeWearSet  bool
	RustCut      float64
	RustCutSet   bool
	Scale        float64
	ScaleSet     bool
	Binary       bool
	Invert       bool
	Tileable     bool
	TileableSet  bool
	Seed         int64
	SeedSet      bool
}

// DefaultTexMetallicOptions returns metallic mask synthesis options with all defaults explicitly set.
func DefaultTexMetallicOptions() TexMetallicOptions {
	return TexMetallicOptions{
		Mode:         TexMetallicLumaSat,
		Threshold:    0.5,
		ThresholdSet: true,
		Softness:     0.1,
		SoftnessSet:  true,
		LumaMin:      0.35,
		LumaMinSet:   true,
		SatMax:       0.35,
		SatMaxSet:    true,
		EdgeWear:     0.6,
		EdgeWearSet:  true,
		RustCut:      0.5,
		RustCutSet:   true,
		Scale:        1.0,
		ScaleSet:     true,
		Binary:       false,
		Invert:       false,
		Tileable:     true,
		TileableSet:  true,
		Seed:         1,
		SeedSet:      true,
	}
}

// TexMetallicReport summarizes a completed PBR metallic mask synthesis.
type TexMetallicReport struct {
	Input            string  `json:"input,omitempty"`
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	MetallicFraction float64 `json:"metallicFraction"`
	MeanMetallic     float64 `json:"meanMetallic"`
	Binary           bool    `json:"binary"`
	Invert           bool    `json:"invert"`
	Tileable         bool    `json:"tileable"`
	Seed             int64   `json:"seed"`
}

type tmetResolved struct {
	mode      TexMetallicMode
	threshold float64
	softness  float64
	lumaMin   float64
	satMax    float64
	edgeWear  float64
	rustCut   float64
	scale     float64
	binary    bool
	invert    bool
	tileable  bool
	seed      int64
}

// SynthesizeTexMetallic generates an 8-bit grayscale RGBA PBR metallic mask
// (R=G=B=metallic) from src while preserving its alpha channel.
func SynthesizeTexMetallic(src image.Image, opts TexMetallicOptions) (*image.NRGBA, TexMetallicReport, error) {
	if src == nil {
		return nil, TexMetallicReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexMetallicReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tmetResolveOptions(opts)
	if err != nil {
		return nil, TexMetallicReport{}, err
	}

	n := w * h
	luma := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			luma[row+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}

	var edge []float64
	if cfg.mode == TexMetallicEdgeWear || cfg.mode == TexMetallicPainted {
		edge = tmetSobelEdge(luma, w, h, cfg.tileable)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	seedU := uint64(cfg.seed) ^ 0x9e3779b97f4a7c15
	pWear := tmetPeriod(8.0, cfg.scale)
	pChip := tmetPeriod(20.0, cfg.scale)

	sumMetallic := 0.0
	metallicCount := 0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		v := float64(y) / float64(h)

		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			idx := row + x

			r := float64(in.Pix[sOff+0]) / 255.0
			g := float64(in.Pix[sOff+1]) / 255.0
			b := float64(in.Pix[sOff+2]) / 255.0
			lum := luma[idx]

			var m float64
			switch cfg.mode {
			case TexMetallicLumaSat:
				_, sat, _ := tmetRGBToHSV(r, g, b)
				m = tmetLumaSatMask(lum, sat, cfg)

			case TexMetallicEdgeWear:
				u := float64(x) / float64(w)
				m = tmetEdgeWearMask(u, v, edge[idx], pWear, pChip, cfg, seedU)

			case TexMetallicPainted:
				hue, sat, val := tmetRGBToHSV(r, g, b)
				base := tmetLumaSatMask(lum, sat, cfg)
				u := float64(x) / float64(w)
				wear := tmetEdgeWearMask(u, v, edge[idx], pWear, pChip, cfg, seedU)
				m = math.Max(base, wear)
				if cfg.rustCut > 0 {
					rust := tmetRustLikelihood(hue, sat, val, lum)
					m *= mediatexpack.Clamp01(1.0 - rust*cfg.rustCut)
				}

			case TexMetallicThreshold:
				m = tmetStep(cfg.threshold, cfg.softness, lum)
			}

			m = mediatexpack.Clamp01(m)
			if cfg.invert {
				m = 1.0 - m
			}
			if cfg.binary {
				if m >= 0.5 {
					m = 1.0
				} else {
					m = 0.0
				}
			}

			u8 := tmetToU8(m)
			out.Pix[dOff+0] = u8
			out.Pix[dOff+1] = u8
			out.Pix[dOff+2] = u8
			out.Pix[dOff+3] = in.Pix[sOff+3]

			mf := float64(u8) / 255.0
			sumMetallic += mf
			if u8 >= 128 {
				metallicCount++
			}
		}
	}

	report := TexMetallicReport{
		Width:            w,
		Height:           h,
		Mode:             string(cfg.mode),
		MetallicFraction: tmetRound6(float64(metallicCount) / float64(n)),
		MeanMetallic:     tmetRound6(sumMetallic / float64(n)),
		Binary:           cfg.binary,
		Invert:           cfg.invert,
		Tileable:         cfg.tileable,
		Seed:             cfg.seed,
	}
	return out, report, nil
}

// SynthesizeTexMetallicFile reads an input PNG or JPEG image from inPath,
// synthesizes a PBR metallic mask with SynthesizeTexMetallic, and atomically
// writes the grayscale RGBA result to outPath.
func SynthesizeTexMetallicFile(inPath, outPath string, opts TexMetallicOptions) (TexMetallicReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexMetallicReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexMetallicReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tmetResolveOptions(opts); err != nil {
		return TexMetallicReport{}, err
	}
	if err := tmetCheckOutputExt(outPath); err != nil {
		return TexMetallicReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexMetallicReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexMetallicReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := SynthesizeTexMetallic(src, opts)
	if err != nil {
		return TexMetallicReport{}, err
	}

	if err := tmetWriteImage(outPath, out); err != nil {
		return TexMetallicReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tmetResolveOptions(opts TexMetallicOptions) (tmetResolved, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = TexMetallicLumaSat
	} else {
		var err error
		mode, err = ParseTexMetallicMode(string(mode))
		if err != nil {
			return tmetResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = 0.5
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0.0 || threshold > 1.0 {
		return tmetResolved{}, fmt.Errorf("media: threshold must be between 0 and 1, got %v", threshold)
	}

	softness := opts.Softness
	if !opts.SoftnessSet && softness == 0 {
		softness = 0.1
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0.0 || softness > 1.0 {
		return tmetResolved{}, fmt.Errorf("media: softness must be between 0 and 1, got %v", softness)
	}

	lumaMin := opts.LumaMin
	if !opts.LumaMinSet && lumaMin == 0 {
		lumaMin = 0.35
	}
	if math.IsNaN(lumaMin) || math.IsInf(lumaMin, 0) || lumaMin < 0.0 || lumaMin > 1.0 {
		return tmetResolved{}, fmt.Errorf("media: luma-min must be between 0 and 1, got %v", lumaMin)
	}

	satMax := opts.SatMax
	if !opts.SatMaxSet && satMax == 0 {
		satMax = 0.35
	}
	if math.IsNaN(satMax) || math.IsInf(satMax, 0) || satMax < 0.0 || satMax > 1.0 {
		return tmetResolved{}, fmt.Errorf("media: sat-max must be between 0 and 1, got %v", satMax)
	}

	edgeWear := opts.EdgeWear
	if !opts.EdgeWearSet && edgeWear == 0 {
		edgeWear = 0.6
	}
	if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0.0 || edgeWear > 1.0 {
		return tmetResolved{}, fmt.Errorf("media: edge-wear must be between 0 and 1, got %v", edgeWear)
	}

	rustCut := opts.RustCut
	if !opts.RustCutSet && rustCut == 0 {
		rustCut = 0.5
	}
	if math.IsNaN(rustCut) || math.IsInf(rustCut, 0) || rustCut < 0.0 || rustCut > 1.0 {
		return tmetResolved{}, fmt.Errorf("media: rust-cut must be between 0 and 1, got %v", rustCut)
	}

	scale := opts.Scale
	if !opts.ScaleSet && scale == 0 {
		scale = 1.0
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
		return tmetResolved{}, fmt.Errorf("media: scale must be greater than 0, got %v", scale)
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = 1
	}

	return tmetResolved{
		mode:      mode,
		threshold: threshold,
		softness:  softness,
		lumaMin:   lumaMin,
		satMax:    satMax,
		edgeWear:  edgeWear,
		rustCut:   rustCut,
		scale:     scale,
		binary:    opts.Binary,
		invert:    opts.Invert,
		tileable:  tileable,
		seed:      seed,
	}, nil
}

func tmetLumaSatMask(luma, sat float64, cfg tmetResolved) float64 {
	lumaGate := tmetStep(cfg.lumaMin, cfg.softness, luma)
	satGate := 1.0 - tmetStep(cfg.satMax, cfg.softness, sat)
	return mediatexpack.Clamp01(lumaGate * satGate)
}

func tmetEdgeWearMask(u, v, edgeVal float64, pWear, pChip int, cfg tmetResolved, seed uint64) float64 {
	if cfg.edgeWear <= 0 || edgeVal <= 0.06 {
		return 0
	}
	wearNoise := tmetFBM(u, v, pWear, pWear, 4, cfg.tileable, seed^0x11)
	chipNoise := tmetFBM(u, v, pChip, pChip, 3, cfg.tileable, seed^0x22)
	combined := wearNoise*0.7 + chipNoise*0.3

	edgeSignal := mediatexpack.Clamp01((edgeVal - 0.06) * 1.85)
	low := 0.72 - 0.55*cfg.edgeWear
	high := 0.92 - 0.55*cfg.edgeWear
	noiseGate := tmetSmoothstep(low, high, combined)
	return mediatexpack.Clamp01(edgeSignal * noiseGate * (0.45 + 0.85*cfg.edgeWear))
}

// tmetRustLikelihood returns 0..1 indicating how strongly a pixel matches warm
// orange/brown iron-oxide rust hues so painted-mode -rust-cut marks it dielectric.
func tmetRustLikelihood(hue, sat, val, luma float64) float64 {
	dh := math.Abs(hue - 22.0)
	if dh > 180.0 {
		dh = 360.0 - dh
	}
	hueMatch := 1.0 - tmetSmoothstep(18.0, 38.0, dh)
	satMatch := tmetSmoothstep(0.12, 0.30, sat)
	valMatch := tmetSmoothstep(0.05, 0.15, val) * (1.0 - tmetSmoothstep(0.82, 0.96, luma))
	return mediatexpack.Clamp01(hueMatch * satMatch * valMatch)
}

func tmetRGBToHSV(r, g, b float64) (h, s, v float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	delta := maxC - minC
	v = maxC
	if maxC > 1e-6 {
		s = delta / maxC
	}
	if delta > 1e-6 {
		switch {
		case maxC == r:
			h = 60.0 * math.Mod((g-b)/delta, 6.0)
		case maxC == g:
			h = 60.0 * ((b-r)/delta + 2.0)
		default:
			h = 60.0 * ((r-g)/delta + 4.0)
		}
		if h < 0 {
			h += 360.0
		}
	}
	return h, s, v
}

func tmetSobelEdge(luma []float64, w, h int, tileable bool) []float64 {
	edge := make([]float64, w*h)
	for y := range h {
		ym := tmetCoord(y-1, h, tileable) * w
		y0 := y * w
		yp := tmetCoord(y+1, h, tileable) * w
		for x := range w {
			xm := tmetCoord(x-1, w, tileable)
			xp := tmetCoord(x+1, w, tileable)

			l00 := luma[ym+xm]
			l10 := luma[ym+x]
			l20 := luma[ym+xp]
			l01 := luma[y0+xm]
			l21 := luma[y0+xp]
			l02 := luma[yp+xm]
			l12 := luma[yp+x]
			l22 := luma[yp+xp]

			gx := (l20 + 2*l21 + l22) - (l00 + 2*l01 + l02)
			gy := (l02 + 2*l12 + l22) - (l00 + 2*l10 + l20)
			edge[y0+x] = mediatexpack.Clamp01(math.Hypot(gx, gy) * 1.25)
		}
	}
	return edge
}

func tmetPeriod(base, scale float64) int {
	p := int(math.Round(base * scale))
	if p < 1 {
		return 1
	}
	return p
}

func tmetFBM(u, v float64, periodX, periodY, octaves int, tileable bool, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := periodX
	py := periodY
	for o := range octaves {
		n := tmetValueNoise2D(u*float64(px), v*float64(py), px, py, tileable, seed+uint64(o)*0x9e3779b97f4a7c15)
		sum += n * amp
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tmetValueNoise2D(x, y float64, periodX, periodY int, tileable bool, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	uy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0, x1 := ix, ix+1
	y0, y1 := iy, iy+1
	if tileable {
		x0 = tmetMod(x0, periodX)
		x1 = tmetMod(x1, periodX)
		y0 = tmetMod(y0, periodY)
		y1 = tmetMod(y1, periodY)
	}

	v00 := tmetHashFloat(x0, y0, seed)
	v10 := tmetHashFloat(x1, y0, seed)
	v01 := tmetHashFloat(x0, y1, seed)
	v11 := tmetHashFloat(x1, y1, seed)

	a := tmetLerp(v00, v10, ux)
	b := tmetLerp(v01, v11, ux)
	return tmetLerp(a, b, uy)
}

func tmetHashFloat(x, y int, seed uint64) float64 {
	h := uint64(int64(x))*0x9e3779b185ebca87 ^ uint64(int64(y))*0xc2b2ae3d27d4eb4f ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tmetStep(edge, softness, x float64) float64 {
	if softness <= 1e-9 {
		if x >= edge {
			return 1.0
		}
		return 0.0
	}
	return tmetSmoothstep(edge-softness, edge+softness, x)
}

func tmetSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x >= edge1 {
			return 1.0
		}
		return 0.0
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmetLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmetCoord(i, n int, tileable bool) int {
	if tileable {
		return tmetMod(i, n)
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tmetMod(i, n int) int {
	r := i % n
	if r < 0 {
		r += n
	}
	return r
}

func tmetCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func tmetWriteImage(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	default:
		return mediaexr.WritePNG(path, img)
	}
}

func tmetToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func tmetRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
