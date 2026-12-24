package texf

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tfrflDefaultStyle  = "autumn"
	tfrflDefaultSize   = 512
	tfrflMinSize       = 32
	tfrflMaxSize       = 4096
	tfrflDefaultRepeat = 4
	tfrflMinRepeat     = 1
	tfrflMaxRepeat     = 32
	tfrflDefaultWear   = 0.35
	tfrflMinWear       = 0.0
	tfrflMaxWear       = 1.0
	tfrflDefaultSeed   = int64(42)
)

var tfrflStyleNames = []string{
	"autumn",
	"needles",
	"humus",
}

var TexforestfloorCommand = &clikit.Command{
	Name:    "texforestfloor",
	Summary: "Synthesize seamless procedural woodland fallen autumn leaf litter, conifer pine-needle duff, and damp root-laced forest humus PBR texture sets",
	Define:  tfrflDefine,
}

type tfrflConfig struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tfrflRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tfrflOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tfrflReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tfrflOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tfrflResult struct {
	clikit.Result
	tfrflReport
}

type tfrflRGB struct {
	r, g, b float64
}

type tfrflMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tfrflReport
}

type tfrflCanvas struct {
	w, h   int
	r      []float64
	g      []float64
	b      []float64
	height []float64
	rough  []float64
	ao     []float64
}

type tfrflRNG struct {
	state uint64
}

func tfrflDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output `directory`, prefix, or .png path for seamless 5-map PBR PNGs (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&style, "style", tfrflDefaultStyle, "woodland terrain `style` ("+strings.Join(tfrflStyleNames, ", ")+")")
	size := clikit.SizeVar(fs, tfrflDefaultSize, tfrflMinSize, tfrflMaxSize)
	fs.IntVar(&repeat, "repeat", tfrflDefaultRepeat, fmt.Sprintf("base pattern tiling `repeat` density (%d..%d)", tfrflMinRepeat, tfrflMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex albedo color tint")
	fs.Float64Var(&wear, "wear", tfrflDefaultWear, fmt.Sprintf("decay, moisture, and weathering `intensity` (%g..%g)", tfrflMinWear, tfrflMaxWear))
	fs.Int64Var(&seed, "seed", tfrflDefaultSeed, "deterministic integer `seed` for organic scatter and noise")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex forestfloor takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex forestfloor requires -o <dir-or-prefix>")
		}

		styleKey := strings.ToLower(strings.TrimSpace(style))
		if !tfrflIsValidStyle(styleKey) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tfrflStyleNames, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tfrflCheckIntRange("repeat", repeat, tfrflMinRepeat, tfrflMaxRepeat); err != nil {
			return err
		}
		if err := tfrflCheckFloatRange("wear", wear, tfrflMinWear, tfrflMaxWear); err != nil {
			return err
		}

		var tintRGB tfrflRGB
		var hasTint bool
		normTint := ""
		if strings.TrimSpace(tint) != "" {
			parsed, formatted, err := tfrflParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			normTint = formatted
			hasTint = true
		}

		cfg := tfrflConfig{
			Style:   styleKey,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normTint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tfrflGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := tfrflResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texforestfloor"},
			tfrflReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Maps.Albedo, cfg.Width, cfg.Height, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfrflIsValidStyle(s string) bool {
	for _, name := range tfrflStyleNames {
		if s == name {
			return true
		}
	}
	return false
}

func tfrflCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfrflCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tfrflParseHexColor(raw string) (tfrflRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tfrflRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tfrflRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((val>>16)&0xff) / 255.0
	g := float64((val>>8)&0xff) / 255.0
	b := float64(val&0xff) / 255.0
	return tfrflRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tfrflResolvePaths(out string) tfrflOutputs {
	isDir := strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tfrflOutputs{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	stem := out
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tfrflOutputs{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func tfrflWritePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory for %s: %w", path, err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tfrflGenerateFiles(out string, cfg tfrflConfig) (tfrflReport, error) {
	maps, err := tfrflSynthesize(cfg)
	if err != nil {
		return tfrflReport{}, err
	}
	paths := tfrflResolvePaths(out)
	items := []struct {
		path string
		img  image.Image
	}{
		{paths.Albedo, maps.albedo},
		{paths.Normal, maps.normal},
		{paths.Roughness, maps.roughness},
		{paths.AO, maps.ao},
		{paths.Height, maps.height},
	}
	for _, item := range items {
		if err := tfrflWritePNG(item.path, item.img); err != nil {
			return tfrflReport{}, err
		}
	}
	report := maps.report
	report.Out = out
	report.Maps = paths
	return report, nil
}

func tfrflNewCanvas(w, h int) *tfrflCanvas {
	n := w * h
	c := &tfrflCanvas{
		w:      w,
		h:      h,
		r:      make([]float64, n),
		g:      make([]float64, n),
		b:      make([]float64, n),
		height: make([]float64, n),
		rough:  make([]float64, n),
		ao:     make([]float64, n),
	}
	for i := range c.ao {
		c.ao[i] = 1.0
	}
	return c
}

func tfrflSynthesize(cfg tfrflConfig) (*tfrflMaps, error) {
	if !tfrflIsValidStyle(cfg.Style) {
		return nil, fmt.Errorf("unknown style %q", cfg.Style)
	}
	if cfg.Width < tfrflMinSize || cfg.Width > tfrflMaxSize || cfg.Height < tfrflMinSize || cfg.Height > tfrflMaxSize {
		return nil, fmt.Errorf("size %dx%d out of range [%d, %d]", cfg.Width, cfg.Height, tfrflMinSize, tfrflMaxSize)
	}
	if cfg.Repeat < tfrflMinRepeat || cfg.Repeat > tfrflMaxRepeat {
		return nil, fmt.Errorf("repeat %d out of range [%d, %d]", cfg.Repeat, tfrflMinRepeat, tfrflMaxRepeat)
	}

	w, h := cfg.Width, cfg.Height
	c := tfrflNewCanvas(w, h)
	rng := tfrflNewRNG(uint64(cfg.Seed) ^ tfrflStyleSalt(cfg.Style))

	var normalStrength float64
	switch cfg.Style {
	case "autumn":
		tfrflBuildAutumn(c, cfg, rng)
		normalStrength = 3.2
	case "needles":
		tfrflBuildNeedles(c, cfg, rng)
		normalStrength = 3.6
	case "humus":
		tfrflBuildHumus(c, cfg, rng)
		normalStrength = 2.8
	}

	if cfg.HasTint {
		tfrflApplyTint(c, cfg.TintRGB, 0.32)
	}

	tfrflNormalizeHeight(c)
	tfrflBakeCavityAO(c)

	albedo := image.NewNRGBA(image.Rect(0, 0, w, h))
	normal := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughness := image.NewNRGBA(image.Rect(0, 0, w, h))
	ao := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var sumLuma, sumRough, sumAO float64
	total := float64(w * h)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x

			cr := tfrflClamp01(c.r[idx])
			cg := tfrflClamp01(c.g[idx])
			cb := tfrflClamp01(c.b[idx])
			rg := tfrflClamp01(c.rough[idx])
			av := tfrflClamp01(c.ao[idx])
			hv := tfrflClamp01(c.height[idx])

			sumLuma += 0.2126*cr + 0.7152*cg + 0.0722*cb
			sumRough += rg
			sumAO += av

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: tfrflToU8(cr),
				G: tfrflToU8(cg),
				B: tfrflToU8(cb),
				A: 255,
			})
			ru8 := tfrflToU8(rg)
			roughness.SetNRGBA(x, y, color.NRGBA{R: ru8, G: ru8, B: ru8, A: 255})

			au8 := tfrflToU8(av)
			ao.SetNRGBA(x, y, color.NRGBA{R: au8, G: au8, B: au8, A: 255})

			hu8 := tfrflToU8(hv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hu8, G: hu8, B: hu8, A: 255})

			// Periodic Sobel gradient for tangent-space normal map.
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			ym := (y - 1 + h) % h
			yp := (y + 1) % h

			tl := c.height[ym*w+xm]
			tc := c.height[ym*w+x]
			tr := c.height[ym*w+xp]
			ml := c.height[y*w+xm]
			mr := c.height[y*w+xp]
			bl := c.height[yp*w+xm]
			bc := c.height[yp*w+x]
			br := c.height[yp*w+xp]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25 * normalStrength
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25 * normalStrength
			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normal.SetNRGBA(x, y, color.NRGBA{
				R: tfrflToU8(nx*0.5 + 0.5),
				G: tfrflToU8(ny*0.5 + 0.5),
				B: tfrflToU8(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}

	seamDiff := tfrflSeamlessEdgeDiff(albedo)

	maps := &tfrflMaps{
		albedo:    albedo,
		normal:    normal,
		roughness: roughness,
		ao:        ao,
		height:    heightImg,
		report: tfrflReport{
			Style:            cfg.Style,
			Resolution:       [2]int{w, h},
			Repeat:           cfg.Repeat,
			Tint:             cfg.Tint,
			Wear:             cfg.Wear,
			Seed:             cfg.Seed,
			MeanLuminance:    sumLuma / total,
			MeanRoughness:    sumRough / total,
			MeanAO:           sumAO / total,
			SeamlessEdgeDiff: seamDiff,
		},
	}
	if w == h {
		maps.report.Size = w
	}
	return maps, nil
}

// --- Style 1: Autumn Fallen Leaf Litter ---

func tfrflBuildAutumn(c *tfrflCanvas, cfg tfrflConfig, rng *tfrflRNG) {
	cw, ch := c.w, c.h
	basePeriod := cfg.Repeat * 2
	seedSoil := uint64(cfg.Seed)*1315423911 + 17

	soilDark := tfrflRGB{0.11, 0.075, 0.05}
	soilMid := tfrflRGB{0.19, 0.135, 0.09}
	soilLight := tfrflRGB{0.27, 0.195, 0.13}

	for y := 0; y < ch; y++ {
		v := float64(y) / float64(ch)
		for x := 0; x < cw; x++ {
			u := float64(x) / float64(cw)
			idx := y*cw + x

			macro := tfrflPeriodicFBM(u, v, basePeriod, 4, seedSoil)
			clod := tfrflPeriodicWorley(u, v, basePeriod*2, seedSoil+91)
			grain := tfrflPeriodicFBM(u, v, basePeriod*6, 2, seedSoil+211)

			h := 0.08 + 0.12*macro + 0.06*(1.0-clod) + 0.03*grain
			col := tfrflMixRGB(soilDark, soilMid, tfrflSmoothstep(0.2, 0.75, macro))
			col = tfrflMixRGB(col, soilLight, tfrflSmoothstep(0.55, 0.9, grain)*0.45)

			// Damp soil darkening from wear.
			damp := tfrflSmoothstep(0.55-cfg.Wear*0.35, 0.15, macro) * cfg.Wear
			col = tfrflScaleRGB(col, 1.0-0.38*damp)
			rough := 0.84 + 0.08*(1.0-grain) - 0.34*damp

			c.r[idx] = col.r
			c.g[idx] = col.g
			c.b[idx] = col.b
			c.height[idx] = h
			c.rough[idx] = rough
			c.ao[idx] = 0.72 + 0.22*(1.0-clod)
		}
	}

	// Scattered twigs on the humus layer.
	scaleFactor := 4.0 / float64(cfg.Repeat)
	radiusScale := math.Pow(scaleFactor, 0.6)
	twigCount := tfrflClampInt(int(math.Round(18.0*float64(cfg.Repeat)/4.0)), 8, 96)
	for i := 0; i < twigCount; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		length := (0.08 + 0.10*rng.nextFloat()) * radiusScale
		width := (0.0045 + 0.0045*rng.nextFloat()) * radiusScale
		bend := (rng.nextFloat() - 0.5) * 0.22
		col := tfrflMixRGB(tfrflRGB{0.20, 0.13, 0.08}, tfrflRGB{0.34, 0.24, 0.16}, rng.nextFloat())
		tfrflSplatTwig(c, cx, cy, angle, length, width, bend, 0.22+0.08*rng.nextFloat(), col, 0.82-0.15*cfg.Wear)
	}

	// Layered autumn leaves: bottom decayed -> mid amber/ochre -> top crisp russet/maple/oak.
	paletteDecayed := []tfrflRGB{
		{0.25, 0.16, 0.09},
		{0.32, 0.20, 0.11},
		{0.22, 0.14, 0.08},
		{0.38, 0.24, 0.12},
	}
	paletteAutumn := []tfrflRGB{
		{0.64, 0.22, 0.10}, // russet crimson
		{0.76, 0.36, 0.12}, // burnt orange
		{0.82, 0.54, 0.17}, // golden amber
		{0.72, 0.48, 0.16}, // warm ochre
		{0.52, 0.21, 0.11}, // deep sienna
		{0.62, 0.34, 0.14}, // copper brown
	}

	leafCount := tfrflClampInt(int(math.Round(135.0*float64(cfg.Repeat)/4.0)), 45, 520)
	for i := 0; i < leafCount; i++ {
		t := float64(i) / float64(leafCount)
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		leafLen := (0.055 + 0.055*rng.nextFloat()) * radiusScale
		leafWid := leafLen * (0.58 + 0.28*rng.nextFloat())
		isMaple := rng.nextFloat() < 0.48
		baseElev := 0.25 + 0.58*t

		var col tfrflRGB
		decayProb := (1.0 - t) * (0.45 + 0.45*cfg.Wear)
		if rng.nextFloat() < decayProb {
			col = paletteDecayed[rng.nextInt(len(paletteDecayed))]
		} else {
			col = paletteAutumn[rng.nextInt(len(paletteAutumn))]
			if cfg.Wear > 0.01 {
				col = tfrflMixRGB(col, paletteDecayed[0], cfg.Wear*(0.15+0.30*(1.0-t)))
			}
		}
		// Subtle per-leaf brightness jitter.
		jitter := 0.86 + 0.28*rng.nextFloat()
		col = tfrflScaleRGB(col, jitter)

		rough := 0.62 + 0.20*rng.nextFloat() - cfg.Wear*0.18*(1.0-t*0.5)
		curl := 0.05 + 0.08*rng.nextFloat()
		tfrflSplatLeaf(c, cx, cy, angle, leafLen, leafWid, baseElev, curl, isMaple, col, rough, cfg.Wear, rng.nextUint64())
	}

	// A few surface twigs resting on top of the leaf carpet.
	topTwigs := tfrflClampInt(twigCount/4, 2, 18)
	for i := 0; i < topTwigs; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		length := (0.07 + 0.09*rng.nextFloat()) * radiusScale
		width := (0.004 + 0.004*rng.nextFloat()) * radiusScale
		bend := (rng.nextFloat() - 0.5) * 0.20
		col := tfrflMixRGB(tfrflRGB{0.26, 0.18, 0.11}, tfrflRGB{0.40, 0.29, 0.19}, rng.nextFloat())
		tfrflSplatTwig(c, cx, cy, angle, length, width, bend, 0.82+0.08*rng.nextFloat(), col, 0.78-0.12*cfg.Wear)
	}
}

// --- Style 2: Boreal Conifer Pine-Needle Duff ---

func tfrflBuildNeedles(c *tfrflCanvas, cfg tfrflConfig, rng *tfrflRNG) {
	cw, ch := c.w, c.h
	basePeriod := cfg.Repeat * 2
	seedDuff := uint64(cfg.Seed)*2654435761 + 53

	duffDark := tfrflRGB{0.12, 0.085, 0.055}
	duffMid := tfrflRGB{0.22, 0.15, 0.095}
	duffWarm := tfrflRGB{0.31, 0.21, 0.12}

	for y := 0; y < ch; y++ {
		v := float64(y) / float64(ch)
		for x := 0; x < cw; x++ {
			u := float64(x) / float64(cw)
			idx := y*cw + x

			macro := tfrflPeriodicFBM(u, v, basePeriod, 4, seedDuff)
			fibers := tfrflPeriodicFBM(u, v, basePeriod*5, 3, seedDuff+137)
			clod := tfrflPeriodicWorley(u, v, basePeriod*3, seedDuff+271)

			h := 0.08 + 0.10*macro + 0.06*fibers + 0.04*(1.0-clod)
			col := tfrflMixRGB(duffDark, duffMid, tfrflSmoothstep(0.2, 0.75, macro))
			col = tfrflMixRGB(col, duffWarm, fibers*0.38)
			damp := tfrflSmoothstep(0.50-cfg.Wear*0.30, 0.12, macro) * cfg.Wear
			col = tfrflScaleRGB(col, 1.0-0.32*damp)

			c.r[idx] = col.r
			c.g[idx] = col.g
			c.b[idx] = col.b
			c.height[idx] = h
			c.rough[idx] = 0.86 + 0.08*(1.0-fibers) - 0.25*damp
			c.ao[idx] = 0.70 + 0.24*fibers
		}
	}

	scaleFactor := 4.0 / float64(cfg.Repeat)
	radiusScale := math.Pow(scaleFactor, 0.58)

	// Scattered conifer bark chips.
	barkCount := tfrflClampInt(int(math.Round(30.0*float64(cfg.Repeat)/4.0)), 12, 140)
	for i := 0; i < barkCount; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		rx := (0.022 + 0.026*rng.nextFloat()) * radiusScale
		ry := rx * (0.42 + 0.32*rng.nextFloat())
		col := tfrflMixRGB(tfrflRGB{0.28, 0.17, 0.10}, tfrflRGB{0.44, 0.27, 0.16}, rng.nextFloat())
		col = tfrflScaleRGB(col, 1.0-0.25*cfg.Wear)
		tfrflSplatBarkChip(c, cx, cy, angle, rx, ry, 0.24+0.14*rng.nextFloat(), col, 0.82-0.14*cfg.Wear, rng.nextUint64())
	}

	// Scattered pine-cone scales.
	scaleCount := tfrflClampInt(int(math.Round(26.0*float64(cfg.Repeat)/4.0)), 10, 120)
	for i := 0; i < scaleCount; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		rx := (0.016 + 0.014*rng.nextFloat()) * radiusScale
		ry := rx * (0.62 + 0.20*rng.nextFloat())
		colBase := tfrflMixRGB(tfrflRGB{0.31, 0.20, 0.12}, tfrflRGB{0.46, 0.30, 0.18}, rng.nextFloat())
		colTip := tfrflRGB{0.62, 0.47, 0.31}
		tfrflSplatConeScale(c, cx, cy, angle, rx, ry, 0.28+0.16*rng.nextFloat(), colBase, colTip, 0.76-0.12*cfg.Wear)
	}

	// Dense criss-crossed conifer needles across 3 depth strata.
	needleColors := []tfrflRGB{
		{0.58, 0.39, 0.19}, // golden-brown pine
		{0.50, 0.32, 0.16}, // cinnamon needle
		{0.65, 0.46, 0.23}, // tawny straw
		{0.42, 0.26, 0.13}, // weathered brown
		{0.34, 0.22, 0.12}, // dark duff needle
		{0.33, 0.39, 0.18}, // occasional fresh olive needle
	}

	needleCount := tfrflClampInt(int(math.Round(620.0*float64(cfg.Repeat)/4.0)), 200, 1800)
	for i := 0; i < needleCount; i++ {
		t := float64(i) / float64(needleCount)
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		length := (0.045 + 0.055*rng.nextFloat()) * radiusScale
		width := (0.0032 + 0.0022*rng.nextFloat()) * radiusScale
		bend := (rng.nextFloat() - 0.5) * 0.18
		elev := 0.28 + 0.36*t

		var col tfrflRGB
		if t < 0.35 {
			col = needleColors[3+rng.nextInt(2)]
		} else if rng.nextFloat() < 0.09*(1.0-cfg.Wear*0.7) {
			col = needleColors[5]
		} else {
			col = needleColors[rng.nextInt(4)]
		}
		col = tfrflScaleRGB(col, (0.85+0.30*rng.nextFloat())*(1.0-0.25*cfg.Wear*(1.0-t)))
		rough := 0.74 + 0.16*rng.nextFloat() - 0.12*cfg.Wear*(1.0-t*0.5)
		tfrflSplatNeedle(c, cx, cy, angle, length, width, bend, elev, col, rough)
	}
}

// --- Style 3: Damp Root-Laced Forest Humus ---

func tfrflBuildHumus(c *tfrflCanvas, cfg tfrflConfig, rng *tfrflRNG) {
	cw, ch := c.w, c.h
	basePeriod := cfg.Repeat * 2
	seedHumus := uint64(cfg.Seed)*2246822519 + 101

	earthDark := tfrflRGB{0.09, 0.068, 0.048}
	earthMid := tfrflRGB{0.16, 0.12, 0.082}
	earthWarm := tfrflRGB{0.24, 0.175, 0.115}
	mossDark := tfrflRGB{0.15, 0.25, 0.09}
	mossBright := tfrflRGB{0.28, 0.42, 0.15}

	// Wetness threshold increases with wear.
	wetThresh := 0.42 + 0.16*cfg.Wear

	for y := 0; y < ch; y++ {
		v := float64(y) / float64(ch)
		for x := 0; x < cw; x++ {
			u := float64(x) / float64(cw)
			idx := y*cw + x

			macro := tfrflPeriodicFBM(u, v, basePeriod, 4, seedHumus)
			clods := tfrflPeriodicWorley(u, v, basePeriod*3, seedHumus+47)
			micro := tfrflPeriodicFBM(u, v, basePeriod*6, 3, seedHumus+163)
			mossMaskNoise := tfrflPeriodicFBM(u+0.17, v+0.31, basePeriod, 3, seedHumus+311)

			// Base soil height with lumpy clods.
			h := 0.16 + 0.34*macro + 0.14*(1.0-clods) + 0.07*micro
			col := tfrflMixRGB(earthDark, earthMid, tfrflSmoothstep(0.22, 0.72, macro))
			col = tfrflMixRGB(col, earthWarm, tfrflSmoothstep(0.55, 0.90, micro)*0.45)
			rough := 0.74 + 0.08*(1.0-micro) - 0.08*cfg.Wear
			aoVal := 0.74 + 0.24*(1.0-clods)

			// Damp glossy wet soil pockets in low basins.
			if macro < wetThresh {
				wetFactor := tfrflSmoothstep(wetThresh, wetThresh-0.12, macro)
				wetCol := tfrflScaleRGB(earthDark, 0.62)
				col = tfrflMixRGB(col, wetCol, wetFactor*0.85)
				rough = tfrflLerp(rough, 0.16+0.08*micro, wetFactor)
				h = tfrflLerp(h, 0.14+0.02*micro, wetFactor*0.75)
			}

			// Velvety moss patches on elevated humps.
			mossBias := 0.56 - 0.10*cfg.Wear
			mossAmount := tfrflSmoothstep(mossBias, mossBias+0.18, mossMaskNoise) * tfrflSmoothstep(wetThresh+0.02, wetThresh+0.18, macro)
			if mossAmount > 0.001 {
				mossGrain := tfrflPeriodicFBM(u, v, basePeriod*8, 2, seedHumus+509)
				mossCol := tfrflMixRGB(mossDark, mossBright, tfrflSmoothstep(0.25, 0.80, mossGrain))
				col = tfrflMixRGB(col, mossCol, mossAmount*0.88)
				rough = tfrflLerp(rough, 0.92, mossAmount)
				h += mossAmount * (0.07 + 0.05*mossGrain)
				aoVal = tfrflLerp(aoVal, 0.80+0.18*mossGrain, mossAmount)
			}

			c.r[idx] = col.r
			c.g[idx] = col.g
			c.b[idx] = col.b
			c.height[idx] = h
			c.rough[idx] = rough
			c.ao[idx] = aoVal
		}
	}

	scaleFactor := 4.0 / float64(cfg.Repeat)
	radiusScale := math.Pow(scaleFactor, 0.58)

	// Tiny exposed sinuous roots weaving through the humus.
	rootCount := tfrflClampInt(int(math.Round(16.0*float64(cfg.Repeat)/4.0)), 6, 64)
	for i := 0; i < rootCount; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		length := (0.14 + 0.16*rng.nextFloat()) * radiusScale
		width := (0.0065 + 0.0065*rng.nextFloat()) * radiusScale
		waveAmp := (0.08 + 0.14*rng.nextFloat()) * (2.0*float64(rng.nextInt(2)) - 1.0)
		waveFreq := 1.2 + 1.4*rng.nextFloat()
		col := tfrflMixRGB(tfrflRGB{0.26, 0.18, 0.11}, tfrflRGB{0.39, 0.28, 0.18}, rng.nextFloat())
		tfrflSplatRoot(c, cx, cy, angle, length, width, waveAmp, waveFreq, 0.56+0.16*rng.nextFloat(), col, 0.74-0.16*cfg.Wear)
	}

	// Small rounded woodland pebbles embedded in the soil.
	pebbleCount := tfrflClampInt(int(math.Round(38.0*float64(cfg.Repeat)/4.0)), 14, 160)
	for i := 0; i < pebbleCount; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		rx := (0.011 + 0.014*rng.nextFloat()) * radiusScale
		ry := rx * (0.65 + 0.30*rng.nextFloat())
		tone := 0.28 + 0.24*rng.nextFloat()
		warm := (rng.nextFloat() - 0.5) * 0.05
		col := tfrflRGB{tone + warm, tone, tone - warm*0.7}
		rough := 0.44 + 0.22*rng.nextFloat() - 0.14*cfg.Wear
		tfrflSplatPebble(c, cx, cy, angle, rx, ry, 0.48+0.20*rng.nextFloat(), col, rough)
	}

	// Decayed leaf fragments pressed into the humus.
	fragCount := tfrflClampInt(int(math.Round(36.0*float64(cfg.Repeat)/4.0)), 14, 150)
	fragPalette := []tfrflRGB{
		{0.32, 0.20, 0.11},
		{0.42, 0.26, 0.13},
		{0.26, 0.17, 0.10},
		{0.48, 0.34, 0.16},
	}
	for i := 0; i < fragCount; i++ {
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.nextFloat() * 2.0 * math.Pi
		leafLen := (0.032 + 0.030*rng.nextFloat()) * radiusScale
		leafWid := leafLen * (0.55 + 0.30*rng.nextFloat())
		col := fragPalette[rng.nextInt(len(fragPalette))]
		col = tfrflScaleRGB(col, 0.85+0.25*rng.nextFloat())
		tfrflSplatLeaf(c, cx, cy, angle, leafLen, leafWid, 0.44+0.24*rng.nextFloat(), 0.03, rng.nextFloat() < 0.35, col, 0.68-0.18*cfg.Wear, 0.65+0.30*cfg.Wear, rng.nextUint64())
	}
}

// --- Toroidally Wrapped Organic Geometry Splatters ---

func tfrflSplatLeaf(c *tfrflCanvas, cx, cy, angle, length, width, baseElev, curl float64, isMaple bool, baseCol tfrflRGB, baseRough, wear float64, salt uint64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	// Bounding radius with margin for contact AO shadow halo.
	maxR := math.Max(length, width) * 0.72
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	veinCol := tfrflScaleRGB(baseCol, 0.72)
	edgeCol := tfrflScaleRGB(baseCol, 0.76-0.12*wear)

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			// Local leaf coordinates: lx along midrib [-1, 1], ly across width [-1, 1].
			lx := (du*cosA + dv*sinA) / (length * 0.5)
			ly := (-du*sinA + dv*cosA) / (width * 0.5)

			var dist float64
			if isMaple {
				// 5-lobed palmate maple leaf approximation.
				r := math.Hypot(lx, ly)
				theta := math.Atan2(ly, lx)
				lobe := 0.62 + 0.32*math.Pow(math.Max(0, math.Cos(2.5*theta)), 1.6) + 0.14*math.Cos(theta)
				if lx < -0.15 {
					lobe *= 0.80
				}
				dist = r - lobe
			} else {
				// Lobed oak leaf silhouette.
				if lx < -1.05 || lx > 1.05 {
					continue
				}
				t := (lx + 1.0) * 0.5
				envelope := math.Sin(t * math.Pi)
				if envelope < 0 {
					envelope = 0
				}
				lobes := 0.74 + 0.26*math.Sin(t*math.Pi*5.0)
				halfW := envelope * lobes
				dist = math.Abs(ly) - halfW
				endDist := math.Abs(lx) - 1.0
				if endDist > dist {
					dist = endDist
				}
			}

			idx := py*cw + px

			// Soft contact AO shadow halo just outside the leaf edge.
			if dist > 0 {
				if dist < 0.22 {
					shadow := (1.0 - dist/0.22)
					shadow *= shadow
					c.ao[idx] *= (1.0 - 0.34*shadow)
				}
				continue
			}

			// Inside leaf silhouette.
			edgeProx := tfrflClamp01(-dist / 0.20)
			alpha := tfrflSmoothstep(0.0, 0.14, -dist)

			// Midrib and angled lateral veins.
			midrib := math.Exp(-math.Abs(ly)*18.0) * tfrflClamp01(1.0-math.Abs(lx))
			lateralPhase := (lx + 0.45*math.Abs(ly)) * 18.0
			lateral := math.Pow(math.Max(0, math.Cos(lateralPhase)), 10.0) * (1.0 - midrib) * edgeProx * 0.55
			vein := tfrflClamp01(midrib + lateral)

			// Subtle leaf curl lifts edges and domes center slightly.
			radial := tfrflClamp01(math.Hypot(lx, ly))
			leafHeight := baseElev + 0.05*edgeProx + curl*radial*radial + 0.028*vein
			if leafHeight < c.height[idx]-0.08 {
				continue
			}

			// Leaf surface spotting and edge decay.
			spotHash := tfrflValueNoise2D(lx*3.2+float64(salt%97), ly*3.2+float64((salt/97)%97), salt)
			col := tfrflMixRGB(edgeCol, baseCol, edgeProx)
			col = tfrflMixRGB(col, veinCol, vein*0.42)
			if wear > 0.05 {
				spot := tfrflSmoothstep(0.68-wear*0.28, 0.88, spotHash) * wear
				col = tfrflMixRGB(col, tfrflRGB{0.14, 0.09, 0.05}, spot*0.65)
			}

			rough := baseRough + 0.08*(1.0-vein) - 0.06*wear

			c.r[idx] = tfrflLerp(c.r[idx], col.r, alpha)
			c.g[idx] = tfrflLerp(c.g[idx], col.g, alpha)
			c.b[idx] = tfrflLerp(c.b[idx], col.b, alpha)
			c.height[idx] = tfrflLerp(c.height[idx], leafHeight, alpha)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, alpha)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.84+0.16*edgeProx-0.08*vein, alpha)
		}
	}
}

func tfrflSplatNeedle(c *tfrflCanvas, cx, cy, angle, length, width, bend, baseElev float64, col tfrflRGB, rough float64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	maxR := length*0.6 + width*2.0
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	halfLen := length * 0.5
	halfWid := math.Max(width*0.5, 0.65/float64(min(cw, ch)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			lx := du*cosA + dv*sinA
			ly := -du*sinA + dv*cosA

			t := lx / halfLen
			if t < -1.08 || t > 1.08 {
				continue
			}
			// Slight curve along needle length.
			curveY := ly - bend*length*(t*t-0.35)
			taper := 1.0 - 0.65*t*t
			if taper < 0.25 {
				taper = 0.25
			}
			localW := halfWid * taper
			normD := math.Abs(curveY) / localW

			idx := py*cw + px
			if normD > 1.0 || math.Abs(t) > 1.0 {
				// Fine contact AO crevice beside needle.
				if normD < 2.2 && math.Abs(t) < 1.02 {
					s := 1.0 - (normD-1.0)/1.2
					if s > 0 {
						c.ao[idx] *= (1.0 - 0.22*s*s)
					}
				}
				continue
			}

			profile := math.Sqrt(math.Max(0, 1.0-normD*normD))
			endFade := tfrflSmoothstep(1.0, 0.85, math.Abs(t))
			alpha := tfrflClamp01(profile * endFade * 1.45)

			nh := baseElev + 0.045*profile
			shade := 0.80 + 0.26*profile
			nr := col.r * shade
			ng := col.g * shade
			nb := col.b * shade

			c.r[idx] = tfrflLerp(c.r[idx], nr, alpha)
			c.g[idx] = tfrflLerp(c.g[idx], ng, alpha)
			c.b[idx] = tfrflLerp(c.b[idx], nb, alpha)
			c.height[idx] = tfrflLerp(c.height[idx], nh, alpha)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, alpha)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.86+0.14*profile, alpha)
		}
	}
}

func tfrflSplatTwig(c *tfrflCanvas, cx, cy, angle, length, width, bend, baseElev float64, col tfrflRGB, rough float64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	maxR := length*0.62 + width*2.0
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	halfLen := length * 0.5
	halfWid := math.Max(width*0.5, 0.9/float64(min(cw, ch)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			lx := du*cosA + dv*sinA
			ly := -du*sinA + dv*cosA

			t := lx / halfLen
			if t < -1.06 || t > 1.06 {
				continue
			}
			curveY := ly - bend*length*(t*t-0.3)
			taper := 1.0 - 0.35*math.Abs(t)
			localW := halfWid * taper
			normD := math.Abs(curveY) / localW

			idx := py*cw + px
			if normD > 1.0 || math.Abs(t) > 1.0 {
				if normD < 2.4 && math.Abs(t) < 1.03 {
					s := 1.0 - (normD-1.0)/1.4
					if s > 0 {
						c.ao[idx] *= (1.0 - 0.32*s*s)
					}
				}
				continue
			}

			profile := math.Sqrt(math.Max(0, 1.0-normD*normD))
			bark := 0.85 + 0.15*math.Sin(t*28.0+normD*6.0)
			nh := baseElev + 0.08*profile + 0.012*bark
			alpha := tfrflSmoothstep(1.0, 0.78, normD) * tfrflSmoothstep(1.0, 0.92, math.Abs(t))

			c.r[idx] = tfrflLerp(c.r[idx], col.r*bark*(0.78+0.25*profile), alpha)
			c.g[idx] = tfrflLerp(c.g[idx], col.g*bark*(0.78+0.25*profile), alpha)
			c.b[idx] = tfrflLerp(c.b[idx], col.b*bark*(0.78+0.25*profile), alpha)
			c.height[idx] = tfrflLerp(c.height[idx], nh, alpha)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, alpha)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.82+0.18*profile, alpha)
		}
	}
}

func tfrflSplatBarkChip(c *tfrflCanvas, cx, cy, angle, rx, ry, baseElev float64, col tfrflRGB, rough float64, salt uint64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	maxR := math.Max(rx, ry) * 1.35
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			lx := (du*cosA + dv*sinA) / rx
			ly := (-du*sinA + dv*cosA) / ry

			theta := math.Atan2(ly, lx)
			jagged := 0.86 + 0.16*math.Sin(theta*3.0+float64(salt%13)) + 0.08*math.Cos(theta*5.0)
			dist := math.Hypot(lx, ly) - jagged

			idx := py*cw + px
			if dist > 0 {
				if dist < 0.25 {
					s := 1.0 - dist/0.25
					c.ao[idx] *= (1.0 - 0.28*s*s)
				}
				continue
			}

			bevel := tfrflSmoothstep(0.0, 0.28, -dist)
			striation := 0.86 + 0.24*math.Sin(ly*16.0+lx*2.5)
			nh := baseElev + 0.07*bevel + 0.015*striation

			c.r[idx] = tfrflLerp(c.r[idx], col.r*striation, bevel)
			c.g[idx] = tfrflLerp(c.g[idx], col.g*striation, bevel)
			c.b[idx] = tfrflLerp(c.b[idx], col.b*striation, bevel)
			c.height[idx] = tfrflLerp(c.height[idx], nh, bevel)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, bevel)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.84+0.16*bevel, bevel)
		}
	}
}

func tfrflSplatConeScale(c *tfrflCanvas, cx, cy, angle, rx, ry, baseElev float64, colBase, colTip tfrflRGB, rough float64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	maxR := math.Max(rx, ry) * 1.3
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			lx := (du*cosA + dv*sinA) / rx
			ly := (-du*sinA + dv*cosA) / ry

			// Rounded diamond/teardrop cone scale shape.
			taper := 0.55 + 0.45*tfrflClamp01((lx+1.0)*0.5)
			dist := math.Hypot(lx, ly/taper) - 1.0
			idx := py*cw + px
			if dist > 0 {
				if dist < 0.24 {
					s := 1.0 - dist/0.24
					c.ao[idx] *= (1.0 - 0.30*s*s)
				}
				continue
			}

			alpha := tfrflSmoothstep(0.0, 0.22, -dist)
			tipMix := tfrflSmoothstep(0.15, 0.85, lx)
			keel := math.Exp(-math.Abs(ly) * 6.0)
			col := tfrflMixRGB(colBase, colTip, tipMix)
			nh := baseElev + 0.075*alpha + 0.03*keel

			c.r[idx] = tfrflLerp(c.r[idx], col.r, alpha)
			c.g[idx] = tfrflLerp(c.g[idx], col.g, alpha)
			c.b[idx] = tfrflLerp(c.b[idx], col.b, alpha)
			c.height[idx] = tfrflLerp(c.height[idx], nh, alpha)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, alpha)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.82+0.18*alpha, alpha)
		}
	}
}

func tfrflSplatRoot(c *tfrflCanvas, cx, cy, angle, length, width, waveAmp, waveFreq, baseElev float64, col tfrflRGB, rough float64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	maxR := length*0.65 + math.Abs(waveAmp)*length + width*2.0
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	halfLen := length * 0.5
	halfWid := math.Max(width*0.5, 1.0/float64(min(cw, ch)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			lx := du*cosA + dv*sinA
			ly := -du*sinA + dv*cosA

			t := lx / halfLen
			if t < -1.04 || t > 1.04 {
				continue
			}
			// Sinuous curve emerging in the middle and diving into soil at ends.
			centerYCurve := waveAmp * length * math.Sin(t*math.Pi*waveFreq)
			arch := math.Cos(t * math.Pi * 0.5)
			if arch <= 0 {
				continue
			}
			localW := halfWid * (0.55 + 0.55*arch)
			normD := math.Abs(ly-centerYCurve) / localW

			idx := py*cw + px
			if normD > 1.0 {
				if normD < 2.2 {
					s := (1.0 - (normD-1.0)/1.2) * arch
					c.ao[idx] *= (1.0 - 0.30*s*s)
				}
				continue
			}

			profile := math.Sqrt(math.Max(0, 1.0-normD*normD))
			nh := baseElev*arch + 0.14*profile*arch + c.height[idx]*(1.0-arch)
			if nh < c.height[idx] {
				continue
			}
			alpha := tfrflSmoothstep(1.0, 0.72, normD) * tfrflSmoothstep(0.0, 0.25, arch)
			barkRing := 0.88 + 0.14*math.Sin(t*36.0+normD*3.0)

			c.r[idx] = tfrflLerp(c.r[idx], col.r*barkRing*(0.80+0.22*profile), alpha)
			c.g[idx] = tfrflLerp(c.g[idx], col.g*barkRing*(0.80+0.22*profile), alpha)
			c.b[idx] = tfrflLerp(c.b[idx], col.b*barkRing*(0.80+0.22*profile), alpha)
			c.height[idx] = tfrflLerp(c.height[idx], nh, alpha)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, alpha)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.82+0.18*profile, alpha)
		}
	}
}

func tfrflSplatPebble(c *tfrflCanvas, cx, cy, angle, rx, ry, baseElev float64, col tfrflRGB, rough float64) {
	cw, ch := c.w, c.h
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)

	maxR := math.Max(rx, ry) * 1.35
	radPxX := int(math.Ceil(maxR*float64(cw))) + 2
	if radPxX > cw/2 {
		radPxX = cw / 2
	}
	radPxY := int(math.Ceil(maxR*float64(ch))) + 2
	if radPxY > ch/2 {
		radPxY = ch / 2
	}
	centerX := int(math.Round(cx * float64(cw)))
	centerY := int(math.Round(cy * float64(ch)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((centerY+dy)%ch + ch) % ch
		v := float64(py) / float64(ch)
		dv := tfrflWrapDelta(v - cy)
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((centerX+dx)%cw + cw) % cw
			u := float64(px) / float64(cw)
			du := tfrflWrapDelta(u - cx)

			lx := (du*cosA + dv*sinA) / rx
			ly := (-du*sinA + dv*cosA) / ry
			d2 := lx*lx + ly*ly

			idx := py*cw + px
			if d2 > 1.0 {
				d := math.Sqrt(d2)
				if d < 1.32 {
					s := 1.0 - (d-1.0)/0.32
					c.ao[idx] *= (1.0 - 0.34*s*s)
				}
				continue
			}

			dome := math.Sqrt(1.0 - d2)
			alpha := tfrflSmoothstep(1.0, 0.80, math.Sqrt(d2))
			nh := baseElev + 0.14*dome

			c.r[idx] = tfrflLerp(c.r[idx], col.r*(0.85+0.18*dome), alpha)
			c.g[idx] = tfrflLerp(c.g[idx], col.g*(0.85+0.18*dome), alpha)
			c.b[idx] = tfrflLerp(c.b[idx], col.b*(0.85+0.18*dome), alpha)
			c.height[idx] = tfrflLerp(c.height[idx], nh, alpha)
			c.rough[idx] = tfrflLerp(c.rough[idx], rough, alpha)
			c.ao[idx] = tfrflLerp(c.ao[idx], 0.86+0.14*dome, alpha)
		}
	}
}

// --- Post-Processing (Tint, Height Normalization, Periodic Cavity AO) ---

func tfrflApplyTint(c *tfrflCanvas, tint tfrflRGB, strength float64) {
	for i := range c.r {
		mr := c.r[i] * (0.4 + 0.85*tint.r)
		mg := c.g[i] * (0.4 + 0.85*tint.g)
		mb := c.b[i] * (0.4 + 0.85*tint.b)
		c.r[i] = tfrflLerp(c.r[i], tfrflMixFloat(mr, tint.r, 0.25), strength)
		c.g[i] = tfrflLerp(c.g[i], tfrflMixFloat(mg, tint.g, 0.25), strength)
		c.b[i] = tfrflLerp(c.b[i], tfrflMixFloat(mb, tint.b, 0.25), strength)
	}
}

func tfrflNormalizeHeight(c *tfrflCanvas) {
	minH := math.Inf(1)
	maxH := math.Inf(-1)
	for _, h := range c.height {
		if h < minH {
			minH = h
		}
		if h > maxH {
			maxH = h
		}
	}
	span := maxH - minH
	if span < 1e-6 {
		for i := range c.height {
			c.height[i] = 0.5
		}
		return
	}
	inv := 1.0 / span
	for i, h := range c.height {
		c.height[i] = (h - minH) * inv
	}
}

func tfrflBakeCavityAO(c *tfrflCanvas) {
	cw, ch := c.w, c.h
	out := make([]float64, cw*ch)
	// The horizon radii are isotropic in pixels, so they follow the shorter side.
	r1 := tfrflClampInt(min(cw, ch)/64, 1, 6)
	r2 := tfrflClampInt(min(cw, ch)/24, 2, 14)

	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			idx := y*cw + x
			h0 := c.height[idx]
			var occ float64

			// 8-direction periodic horizon samples at two radii.
			for _, rad := range [2]int{r1, r2} {
				xm := (x - rad + cw) % cw
				xp := (x + rad) % cw
				ym := (y - rad + ch) % ch
				yp := (y + rad) % ch

				avg := (c.height[ym*cw+x] +
					c.height[yp*cw+x] +
					c.height[y*cw+xm] +
					c.height[y*cw+xp] +
					c.height[ym*cw+xm] +
					c.height[ym*cw+xp] +
					c.height[yp*cw+xm] +
					c.height[yp*cw+xp]) * 0.125

				if avg > h0 {
					occ += (avg - h0) * 1.45
				}
			}

			cavity := tfrflClamp01(1.0 - occ)
			out[idx] = tfrflClamp01(c.ao[idx] * (0.45 + 0.55*cavity))
		}
	}
	copy(c.ao, out)
}

func tfrflSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count float64
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))
		count += 3.0 * 255.0
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))
		count += 3.0 * 255.0
	}
	return sum / count
}

// --- Periodic Noise & Math Utilities ---

func tfrflPeriodicFBM(u, v float64, period, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	p := period
	if p < 1 {
		p = 1
	}
	for o := 0; o < octaves; o++ {
		sum += amp * tfrflPeriodicValueNoise(u, v, p, seed+uint64(o)*9973)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tfrflPeriodicValueNoise(u, v float64, period int, seed uint64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := ((ix % period) + period) % period
	y0 := ((iy % period) + period) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	n00 := tfrflHash2D(x0, y0, seed)
	n10 := tfrflHash2D(x1, y0, seed)
	n01 := tfrflHash2D(x0, y1, seed)
	n11 := tfrflHash2D(x1, y1, seed)

	nx0 := tfrflLerp(n00, n10, sx)
	nx1 := tfrflLerp(n01, n11, sx)
	return tfrflLerp(nx0, nx1, sy)
}

func tfrflPeriodicWorley(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	minD2 := 4.0
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := ((ix+ox)%period + period) % period
			cy := ((iy+oy)%period + period) % period
			px := float64(ix+ox) + tfrflHash2D(cx, cy, seed)
			py := float64(iy+oy) + tfrflHash2D(cx, cy, seed^0x9e3779b97f4a7c15)
			dx := fx - px
			dy := fy - py
			d2 := dx*dx + dy*dy
			if d2 < minD2 {
				minD2 = d2
			}
		}
	}
	return tfrflClamp01(math.Sqrt(minD2))
}

func tfrflValueNoise2D(x, y float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	tx := x - float64(ix)
	ty := y - float64(iy)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	n00 := tfrflHash2D(ix, iy, seed)
	n10 := tfrflHash2D(ix+1, iy, seed)
	n01 := tfrflHash2D(ix, iy+1, seed)
	n11 := tfrflHash2D(ix+1, iy+1, seed)
	return tfrflLerp(tfrflLerp(n00, n10, sx), tfrflLerp(n01, n11, sx), sy)
}

func tfrflHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfrflNewRNG(seed uint64) *tfrflRNG {
	if seed == 0 {
		seed = 0x2545f4914f6cdd1d
	}
	return &tfrflRNG{state: seed}
}

func (r *tfrflRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *tfrflRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *tfrflRNG) nextInt(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

func tfrflStyleSalt(style string) uint64 {
	switch style {
	case "autumn":
		return 0x51a7f3c92b1d84e1
	case "needles":
		return 0x7c2e91b40d5a63f7
	case "humus":
		return 0x3f84c2a19e6b7053
	default:
		return 0x123456789abcdef1
	}
}

func tfrflWrapDelta(d float64) float64 {
	if d > 0.5 {
		return d - 1.0
	}
	if d < -0.5 {
		return d + 1.0
	}
	return d
}

func tfrflLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfrflMixFloat(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfrflMixRGB(a, b tfrflRGB, t float64) tfrflRGB {
	return tfrflRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tfrflScaleRGB(c tfrflRGB, s float64) tfrflRGB {
	return tfrflRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tfrflSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfrflClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tfrflClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfrflClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tfrflToU8(v float64) uint8 {
	v = tfrflClamp01(v)
	return uint8(math.Round(v * 255.0))
}
