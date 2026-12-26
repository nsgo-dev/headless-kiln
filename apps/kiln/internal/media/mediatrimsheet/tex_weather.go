package mediatrimsheet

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

// TexWeatherMode names a procedural texture weathering effect.
type TexWeatherMode string

const (
	TexWeatherRust      TexWeatherMode = "rust"
	TexWeatherMoss      TexWeatherMode = "moss"
	TexWeatherGrime     TexWeatherMode = "grime"
	TexWeatherDust      TexWeatherMode = "dust"
	TexWeatherScratches TexWeatherMode = "scratches"
)

// TexWeatherModes returns all supported weathering modes in deterministic order.
func TexWeatherModes() []TexWeatherMode {
	return []TexWeatherMode{
		TexWeatherRust,
		TexWeatherMoss,
		TexWeatherGrime,
		TexWeatherDust,
		TexWeatherScratches,
	}
}

// ParseTexWeatherMode parses a weathering mode name.
func ParseTexWeatherMode(s string) (TexWeatherMode, error) {
	m := TexWeatherMode(strings.ToLower(strings.TrimSpace(s)))
	switch m {
	case TexWeatherRust,
		TexWeatherMoss,
		TexWeatherGrime,
		TexWeatherDust,
		TexWeatherScratches:
		return m, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want rust, moss, grime, dust or scratches)", s)
	}
}

// TexWeatherOptions configures ApplyTexWeather and ApplyTexWeatherFile.
// Use DefaultTexWeatherOptions when overriding fields to zero/false (such as
// Amount: 0, Seed: 0 or Tileable: false); a bare zero-value TexWeatherOptions{}
// applies all defaults (rust, amount 0.5, scale 1.0, seed 1, tileable true).
type TexWeatherOptions struct {
	Mode        TexWeatherMode
	Amount      float64
	AmountSet   bool
	Scale       float64
	ScaleSet    bool
	Seed        int64
	SeedSet     bool
	Tileable    bool
	TileableSet bool
}

// DefaultTexWeatherOptions returns weathering options with all defaults explicitly set.
func DefaultTexWeatherOptions() TexWeatherOptions {
	return TexWeatherOptions{
		Mode:        TexWeatherRust,
		Amount:      0.5,
		AmountSet:   true,
		Scale:       1.0,
		ScaleSet:    true,
		Seed:        1,
		SeedSet:     true,
		Tileable:    true,
		TileableSet: true,
	}
}

// TexWeatherReport summarizes a completed procedural weathering pass.
type TexWeatherReport struct {
	Input    string  `json:"input,omitempty"`
	Output   string  `json:"output,omitempty"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Mode     string  `json:"mode"`
	Amount   float64 `json:"amount"`
	Scale    float64 `json:"scale"`
	Seed     int64   `json:"seed"`
	Tileable bool    `json:"tileable"`
	Coverage float64 `json:"coverage"`
}

type twthResolved struct {
	mode     TexWeatherMode
	amount   float64
	scale    float64
	seed     int64
	tileable bool
}

// ApplyTexWeather composites deterministic procedural weathering onto img while
// preserving its alpha channel.
func ApplyTexWeather(img image.Image, opts TexWeatherOptions) (*image.NRGBA, TexWeatherReport, error) {
	if img == nil {
		return nil, TexWeatherReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexWeatherReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := twthResolveOptions(opts)
	if err != nil {
		return nil, TexWeatherReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if cfg.amount == 0 {
		copy(out.Pix, in.Pix)
		return out, TexWeatherReport{
			Width:    w,
			Height:   h,
			Mode:     string(cfg.mode),
			Amount:   cfg.amount,
			Scale:    cfg.scale,
			Seed:     cfg.seed,
			Tileable: cfg.tileable,
			Coverage: 0,
		}, nil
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

	edge, gy, crevice := twthAnalyzeSurface(luma, w, h, cfg.tileable)

	var scratchMask []float64
	if cfg.mode == TexWeatherScratches {
		scratchMask = twthRasterScratches(w, h, cfg)
	}

	seedU := uint64(cfg.seed) ^ 0x9e3779b97f4a7c15
	opaqueCount := 0
	weatheredCount := 0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		v := float64(y) / float64(h)

		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			a := in.Pix[sOff+3]
			if a == 0 {
				out.Pix[dOff+0] = in.Pix[sOff+0]
				out.Pix[dOff+1] = in.Pix[sOff+1]
				out.Pix[dOff+2] = in.Pix[sOff+2]
				out.Pix[dOff+3] = 0
				continue
			}
			opaqueCount++

			idx := row + x
			u := float64(x) / float64(w)
			br := float64(in.Pix[sOff+0]) / 255.0
			bg := float64(in.Pix[sOff+1]) / 255.0
			bb := float64(in.Pix[sOff+2]) / 255.0

			var nr, ng, nb float64
			switch cfg.mode {
			case TexWeatherRust:
				nr, ng, nb = twthApplyRust(br, bg, bb, u, v, luma[idx], edge[idx], crevice[idx], cfg, seedU)
			case TexWeatherMoss:
				nr, ng, nb = twthApplyMoss(br, bg, bb, u, v, luma[idx], edge[idx], crevice[idx], cfg, seedU)
			case TexWeatherGrime:
				nr, ng, nb = twthApplyGrime(br, bg, bb, u, v, luma[idx], edge[idx], crevice[idx], cfg, seedU)
			case TexWeatherDust:
				nr, ng, nb = twthApplyDust(br, bg, bb, u, v, luma[idx], gy[idx], crevice[idx], cfg, seedU)
			case TexWeatherScratches:
				nr, ng, nb = twthApplyScratches(br, bg, bb, u, v, edge[idx], scratchMask[idx], cfg, seedU)
			}

			r8 := twthToU8(nr)
			g8 := twthToU8(ng)
			b8 := twthToU8(nb)
			out.Pix[dOff+0] = r8
			out.Pix[dOff+1] = g8
			out.Pix[dOff+2] = b8
			out.Pix[dOff+3] = a

			dr := twthAbsDiffU8(r8, in.Pix[sOff+0])
			dg := twthAbsDiffU8(g8, in.Pix[sOff+1])
			db := twthAbsDiffU8(b8, in.Pix[sOff+2])
			if dr >= 4 || dg >= 4 || db >= 4 {
				weatheredCount++
			}
		}
	}

	coverage := 0.0
	if opaqueCount > 0 {
		coverage = twthRound6(float64(weatheredCount) / float64(opaqueCount))
	}

	report := TexWeatherReport{
		Width:    w,
		Height:   h,
		Mode:     string(cfg.mode),
		Amount:   cfg.amount,
		Scale:    cfg.scale,
		Seed:     cfg.seed,
		Tileable: cfg.tileable,
		Coverage: coverage,
	}
	return out, report, nil
}

// ApplyTexWeatherFile reads a PNG or JPEG image from inPath, applies
// ApplyTexWeather, and atomically writes the weathered result to outPath.
func ApplyTexWeatherFile(inPath, outPath string, opts TexWeatherOptions) (TexWeatherReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexWeatherReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexWeatherReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := twthResolveOptions(opts); err != nil {
		return TexWeatherReport{}, err
	}
	if err := twthCheckOutputExt(outPath); err != nil {
		return TexWeatherReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexWeatherReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexWeatherReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := ApplyTexWeather(src, opts)
	if err != nil {
		return TexWeatherReport{}, err
	}

	if err := twthWriteImage(outPath, out); err != nil {
		return TexWeatherReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func twthResolveOptions(opts TexWeatherOptions) (twthResolved, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = TexWeatherRust
	} else {
		var err error
		mode, err = ParseTexWeatherMode(string(mode))
		if err != nil {
			return twthResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	amount := opts.Amount
	if !opts.AmountSet && amount == 0 {
		amount = 0.5
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0.0 || amount > 1.0 {
		return twthResolved{}, fmt.Errorf("media: amount must be between 0 and 1, got %v", amount)
	}

	scale := opts.Scale
	if !opts.ScaleSet && scale == 0 {
		scale = 1.0
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
		return twthResolved{}, fmt.Errorf("media: scale must be greater than 0, got %v", scale)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = 1
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	return twthResolved{
		mode:     mode,
		amount:   amount,
		scale:    scale,
		seed:     seed,
		tileable: tileable,
	}, nil
}

func twthCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func twthWriteImage(path string, img *image.NRGBA) error {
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

// twthAnalyzeSurface computes Sobel edge magnitude, vertical Sobel gradient gy,
// and local crevice darkness (how much darker each pixel is than its 3x3 mean).
func twthAnalyzeSurface(luma []float64, w, h int, tileable bool) (edge, gy, crevice []float64) {
	n := w * h
	edge = make([]float64, n)
	gy = make([]float64, n)
	crevice = make([]float64, n)

	for y := range h {
		ym := twthCoord(y-1, h, tileable) * w
		y0 := y * w
		yp := twthCoord(y+1, h, tileable) * w
		for x := range w {
			xm := twthCoord(x-1, w, tileable)
			xp := twthCoord(x+1, w, tileable)

			l00 := luma[ym+xm]
			l10 := luma[ym+x]
			l20 := luma[ym+xp]
			l01 := luma[y0+xm]
			l11 := luma[y0+x]
			l21 := luma[y0+xp]
			l02 := luma[yp+xm]
			l12 := luma[yp+x]
			l22 := luma[yp+xp]

			gx := (l20 + 2*l21 + l22) - (l00 + 2*l01 + l02)
			sy := (l02 + 2*l12 + l22) - (l00 + 2*l10 + l20)
			mag := math.Sqrt(gx*gx + sy*sy)

			idx := y0 + x
			edge[idx] = mediatexpack.Clamp01(mag * 1.25)
			gy[idx] = sy * 0.25
			mean := (l00 + l10 + l20 + l01 + l11 + l21 + l02 + l12 + l22) / 9.0
			crevice[idx] = mediatexpack.Clamp01((mean - l11) * 4.0)
		}
	}
	return edge, gy, crevice
}

func twthApplyRust(br, bg, bb, u, v, lum, edge, crevice float64, cfg twthResolved, seed uint64) (float64, float64, float64) {
	pPatch := twthPeriod(6.0, cfg.scale)
	patch := twthFBM(u, v, pPatch, pPatch, 4, cfg.tileable, seed^0x11)
	pPit := twthPeriod(14.0, cfg.scale)
	pit := 1.0 - twthWorley(u, v, pPit, pPit, cfg.tileable, seed^0x22)

	// Vertical oxidized runoff streaks sampled with vertical anisotropy.
	pDripX := twthPeriod(18.0, cfg.scale)
	pDripY := twthPeriod(3.0, cfg.scale)
	dripNoise := twthFBM(u, v, pDripX, pDripY, 3, cfg.tileable, seed^0x33)
	// Sample patch slightly upward to anchor streaks below corroded areas.
	vUp := v - 0.06/math.Max(cfg.scale, 0.5)
	if cfg.tileable {
		vUp = vUp - math.Floor(vUp)
	} else {
		vUp = mediatexpack.Clamp01(vUp)
	}
	upperPatch := twthFBM(u, vUp, pPatch, pPatch, 3, cfg.tileable, seed^0x11)
	drips := mediatexpack.Clamp01((dripNoise-0.38)*2.0) * mediatexpack.Clamp01((upperPatch-0.35)*2.0) * 0.65

	bias := edge*0.30 + crevice*0.24 + (1.0-lum)*0.12
	field := patch*0.62 + pit*0.22 + bias + drips*0.45

	thresh := 0.88 - 0.68*cfg.amount
	mask := twthSmoothstep(thresh-0.16, thresh+0.14, field) * (0.35 + 0.65*cfg.amount)
	mask = mediatexpack.Clamp01(mask)
	if mask <= 1e-4 {
		return br, bg, bb
	}

	// Oxidized orange-brown palette with pitted variation.
	tone := twthFBM(u, v, twthPeriod(12.0, cfg.scale), twthPeriod(12.0, cfg.scale), 3, cfg.tileable, seed^0x44)
	// Dark iron oxide (#451B0C), mid rust (#8B3A14), bright ochre (#CA6822)
	var rr, rg, rb float64
	if tone < 0.5 {
		t := tone * 2.0
		rr = twthLerp(0.271, 0.545, t)
		rg = twthLerp(0.106, 0.227, t)
		rb = twthLerp(0.047, 0.078, t)
	} else {
		t := (tone - 0.5) * 2.0
		rr = twthLerp(0.545, 0.792, t)
		rg = twthLerp(0.227, 0.408, t)
		rb = twthLerp(0.078, 0.133, t)
	}
	// Deepen corrosion pits slightly.
	pitDark := 1.0 - 0.28*mediatexpack.Clamp01(pit-0.45)
	rr *= pitDark
	rg *= pitDark
	rb *= pitDark

	return twthLerp(br, rr, mask), twthLerp(bg, rg, mask), twthLerp(bb, rb, mask)
}

func twthApplyMoss(br, bg, bb, u, v, lum, edge, crevice float64, cfg twthResolved, seed uint64) (float64, float64, float64) {
	pBase := twthPeriod(5.0, cfg.scale)
	patch := twthFBM(u, v, pBase, pBase, 4, cfg.tileable, seed^0x55)
	pCell := twthPeriod(12.0, cfg.scale)
	clump := 1.0 - twthWorley(u, v, pCell, pCell, cfg.tileable, seed^0x66)

	// Moss creeps into crevices, darker areas, and (when non-tileable) near top/bottom borders.
	edgeCreep := 0.0
	if !cfg.tileable {
		bottom := twthSmoothstep(0.60, 1.0, v)
		top := twthSmoothstep(0.30, 0.0, v) * 0.55
		edgeCreep = math.Max(bottom, top) * 0.28
	}
	field := patch*0.52 + clump*0.28 + (1.0-lum)*0.22 + crevice*0.26 + edge*0.14 + edgeCreep

	thresh := 0.90 - 0.68*cfg.amount
	mask := twthSmoothstep(thresh-0.14, thresh+0.14, field) * (0.40 + 0.60*cfg.amount)
	mask = mediatexpack.Clamp01(mask)
	if mask <= 1e-4 {
		return br, bg, bb
	}

	// Velvety olive-green variation (#1E3314 -> #3D5E22 -> #6B8030).
	velvet := twthFBM(u, v, twthPeriod(16.0, cfg.scale), twthPeriod(16.0, cfg.scale), 3, cfg.tileable, seed^0x77)
	t := mediatexpack.Clamp01(velvet*0.65 + clump*0.35)
	var mr, mg, mb float64
	if t < 0.5 {
		k := t * 2.0
		mr = twthLerp(0.118, 0.239, k)
		mg = twthLerp(0.200, 0.369, k)
		mb = twthLerp(0.078, 0.133, k)
	} else {
		k := (t - 0.5) * 2.0
		mr = twthLerp(0.239, 0.420, k)
		mg = twthLerp(0.369, 0.502, k)
		mb = twthLerp(0.133, 0.188, k)
	}

	return twthLerp(br, mr, mask), twthLerp(bg, mg, mask), twthLerp(bb, mb, mask)
}

func twthApplyGrime(br, bg, bb, u, v, lum, edge, crevice float64, cfg twthResolved, seed uint64) (float64, float64, float64) {
	pStreakX := twthPeriod(20.0, cfg.scale)
	pStreakY := twthPeriod(2.0, cfg.scale)
	streaks := twthFBM(u, v, pStreakX, pStreakY, 4, cfg.tileable, seed^0x88)

	pFineX := twthPeriod(44.0, cfg.scale)
	pFineY := twthPeriod(4.0, cfg.scale)
	fine := twthFBM(u, v, pFineX, pFineY, 2, cfg.tileable, seed^0x99)

	pBlot := twthPeriod(6.0, cfg.scale)
	blot := twthFBM(u, v, pBlot, pBlot, 3, cfg.tileable, seed^0xAA)

	topBias := 0.0
	if !cfg.tileable {
		topBias = (1.0 - v) * 0.28
	}

	field := streaks*0.48 + fine*0.22 + blot*0.20 + crevice*0.28 + edge*0.14 + (1.0-lum)*0.08 + topBias
	thresh := 0.84 - 0.64*cfg.amount
	mask := twthSmoothstep(thresh-0.18, thresh+0.16, field) * (0.35 + 0.65*cfg.amount)
	mask = mediatexpack.Clamp01(mask)
	if mask <= 1e-4 {
		return br, bg, bb
	}

	// Darken via multiplicative soot tint plus subtle warm-brown dirt deposit.
	dirtR, dirtG, dirtB := 0.14, 0.12, 0.095
	mulR := br * twthLerp(1.0, 0.28, mask)
	mulG := bg * twthLerp(1.0, 0.25, mask)
	mulB := bb * twthLerp(1.0, 0.21, mask)

	deposit := mask * 0.35
	return twthLerp(mulR, dirtR, deposit), twthLerp(mulG, dirtG, deposit), twthLerp(mulB, dirtB, deposit)
}

func twthApplyDust(br, bg, bb, u, v, lum, gy, crevice float64, cfg twthResolved, seed uint64) (float64, float64, float64) {
	pSoft := twthPeriod(5.0, cfg.scale)
	soft := twthFBM(u, v, pSoft, pSoft, 4, cfg.tileable, seed^0xBB)
	pGrain := twthPeriod(24.0, cfg.scale)
	grain := twthFBM(u, v, pGrain, pGrain, 2, cfg.tileable, seed^0xCC)

	// Upward-facing ledges have negative vertical gradient (brighter above or slope facing -Y).
	upSlope := mediatexpack.Clamp01(-gy * 2.4)
	topBias := 0.0
	if !cfg.tileable {
		topBias = (1.0 - v) * 0.26
	}
	field := soft*0.52 + grain*0.18 + upSlope*0.28 + crevice*0.16 + lum*0.12 + topBias

	thresh := 0.84 - 0.64*cfg.amount
	mask := twthSmoothstep(thresh-0.18, thresh+0.16, field) * (0.30 + 0.60*cfg.amount)
	mask = mediatexpack.Clamp01(mask)
	if mask <= 1e-4 {
		return br, bg, bb
	}

	// Pale chalky/sandy dust (#D6CFC0 -> #EAE5D8), desaturating and lightening.
	dr := twthLerp(0.839, 0.918, grain)
	dg := twthLerp(0.812, 0.898, grain)
	db := twthLerp(0.753, 0.847, grain)

	desat := mask * 0.45
	curR := twthLerp(br, lum, desat)
	curG := twthLerp(bg, lum, desat)
	curB := twthLerp(bb, lum, desat)

	return twthLerp(curR, dr, mask), twthLerp(curG, dg, mask), twthLerp(curB, db, mask)
}

func twthApplyScratches(br, bg, bb, u, v, edge, scratch float64, cfg twthResolved, seed uint64) (float64, float64, float64) {
	pWear := twthPeriod(10.0, cfg.scale)
	wearNoise := twthFBM(u, v, pWear, pWear, 3, cfg.tileable, seed^0xDD)

	// Edge-wear chipping along Sobel edges, broken up organically by fBM.
	edgeWear := mediatexpack.Clamp01((edge-0.15)*2.0) * twthSmoothstep(0.68-0.45*cfg.amount, 0.88-0.45*cfg.amount, wearNoise) * (0.45 + 0.55*cfg.amount)
	mask := mediatexpack.Clamp01(math.Max(scratch, edgeWear))
	if mask <= 1e-4 {
		return br, bg, bb
	}

	// Reveal lighter bare metallic/substrate tones (#C6CCD2 -> #E8ECEF).
	shine := twthFBM(u, v, twthPeriod(18.0, cfg.scale), twthPeriod(18.0, cfg.scale), 2, cfg.tileable, seed^0xEE)
	sr := twthLerp(0.776, 0.910, shine)
	sg := twthLerp(0.800, 0.925, shine)
	sb := twthLerp(0.824, 0.937, shine)

	return twthLerp(br, sr, mask), twthLerp(bg, sg, mask), twthLerp(bb, sb, mask)
}

// twthRasterScratches draws deterministic multi-directional micro-scratches into a
// w*h intensity buffer using bounding-box rasterization and optional toroidal wrapping.
func twthRasterScratches(w, h int, cfg twthResolved) []float64 {
	buf := make([]float64, w*h)
	scaleClamped := cfg.scale
	if scaleClamped < 0.25 {
		scaleClamped = 0.25
	}
	if scaleClamped > 8.0 {
		scaleClamped = 8.0
	}
	count := int(math.Round((20.0 + 100.0*cfg.amount) * math.Sqrt(scaleClamped)))
	if count < 1 {
		count = 1
	}

	rng := twthRNG{state: uint64(cfg.seed) ^ 0xa0761d6478bd642f}
	if rng.state == 0 {
		rng.state = 0x517cc1b727220a95
	}

	wf := float64(w)
	hf := float64(h)
	minDim := math.Min(wf, hf)

	for range count {
		x0 := rng.Float64() * wf
		y0 := rng.Float64() * hf
		angle := rng.Float64() * 2.0 * math.Pi
		length := (0.04 + 0.16*rng.Float64()) * minDim / math.Sqrt(scaleClamped)
		if length < 3.0 {
			length = 3.0
		}
		halfWidth := 0.55 + 0.95*rng.Float64()
		intensity := (0.45 + 0.55*rng.Float64()) * (0.40 + 0.60*cfg.amount)

		dx := math.Cos(angle) * length
		dy := math.Sin(angle) * length
		x1 := x0 + dx
		y1 := y0 + dy

		pad := math.Ceil(halfWidth) + 1.0
		minX := int(math.Floor(math.Min(x0, x1) - pad))
		maxX := int(math.Ceil(math.Max(x0, x1) + pad))
		minY := int(math.Floor(math.Min(y0, y1) - pad))
		maxY := int(math.Ceil(math.Max(y0, y1) + pad))

		segLen2 := dx*dx + dy*dy
		if segLen2 < 1e-6 {
			continue
		}

		for py := minY; py <= maxY; py++ {
			if !cfg.tileable && (py < 0 || py >= h) {
				continue
			}
			wy := twthMod(py, h)
			row := wy * w
			fy := float64(py) + 0.5
			for px := minX; px <= maxX; px++ {
				if !cfg.tileable && (px < 0 || px >= w) {
					continue
				}
				wx := twthMod(px, w)
				fx := float64(px) + 0.5

				t := ((fx-x0)*dx + (fy-y0)*dy) / segLen2
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				cx := x0 + t*dx
				cy := y0 + t*dy
				dist := math.Hypot(fx-cx, fy-cy)
				if dist >= halfWidth+1.0 {
					continue
				}
				// Taper scratch ends smoothly for crisp realistic strokes.
				endTaper := twthSmoothstep(0.0, 0.18, t) * twthSmoothstep(1.0, 0.82, t)
				aa := 1.0 - twthSmoothstep(halfWidth*0.4, halfWidth+0.8, dist)
				val := intensity * aa * (0.35 + 0.65*endTaper)
				idx := row + wx
				if val > buf[idx] {
					buf[idx] = val
				}
			}
		}
	}
	return buf
}

// twthPeriod converts a base frequency and user scale into an integer lattice
// period >= 1 so periodic noise wraps seamlessly at u=0/1 and v=0/1.
func twthPeriod(base, scale float64) int {
	p := int(math.Round(base * scale))
	if p < 1 {
		return 1
	}
	return p
}

// twthFBM evaluates deterministic 2D fractal Brownian motion with optional
// seamless periodic wrapping.
func twthFBM(u, v float64, periodX, periodY, octaves int, tileable bool, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := periodX
	py := periodY
	for o := range octaves {
		n := twthValueNoise2D(u*float64(px), v*float64(py), px, py, tileable, seed+uint64(o)*0x9e3779b97f4a7c15)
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

func twthValueNoise2D(x, y float64, periodX, periodY int, tileable bool, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	// Quintic fade curve for C2-continuous interpolation.
	ux := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	uy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0, x1 := ix, ix+1
	y0, y1 := iy, iy+1
	if tileable {
		x0 = twthMod(x0, periodX)
		x1 = twthMod(x1, periodX)
		y0 = twthMod(y0, periodY)
		y1 = twthMod(y1, periodY)
	}

	v00 := twthHashFloat(x0, y0, seed)
	v10 := twthHashFloat(x1, y0, seed)
	v01 := twthHashFloat(x0, y1, seed)
	v11 := twthHashFloat(x1, y1, seed)

	a := twthLerp(v00, v10, ux)
	b := twthLerp(v01, v11, ux)
	return twthLerp(a, b, uy)
}

// twthWorley evaluates 2D cellular distance (0..1) with optional periodic wrapping.
func twthWorley(u, v float64, periodX, periodY int, tileable bool, seed uint64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	minDist2 := 9.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			hx, hy := cx, cy
			if tileable {
				hx = twthMod(cx, periodX)
				hy = twthMod(cy, periodY)
			}
			jx := twthHashFloat(hx, hy, seed)
			jy := twthHashFloat(hx, hy, seed^0xd6e8feb86659fd93)
			px := float64(cx) + jx
			py := float64(cy) + jy
			ddx := x - px
			ddy := y - py
			d2 := ddx*ddx + ddy*ddy
			if d2 < minDist2 {
				minDist2 = d2
			}
		}
	}
	return mediatexpack.Clamp01(math.Sqrt(minDist2))
}

func twthHashFloat(x, y int, seed uint64) float64 {
	h := uint64(int64(x))*0x9e3779b185ebca87 ^ uint64(int64(y))*0xc2b2ae3d27d4eb4f ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

type twthRNG struct {
	state uint64
}

func (r *twthRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *twthRNG) Float64() float64 {
	return float64(r.next()>>11) * (1.0 / float64(uint64(1)<<53))
}

func twthCoord(i, n int, tileable bool) int {
	if tileable {
		return twthMod(i, n)
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func twthMod(i, n int) int {
	r := i % n
	if r < 0 {
		r += n
	}
	return r
}

func twthLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twthSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twthToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func twthAbsDiffU8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

func twthRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
