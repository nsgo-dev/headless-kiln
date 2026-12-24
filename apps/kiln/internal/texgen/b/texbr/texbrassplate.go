package texbr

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
	"strings"
)

const (
	tbrspDefaultSize   = 512
	tbrspMinSize       = 16
	tbrspMaxSize       = 4096
	tbrspDefaultRepeat = 4
	tbrspMinRepeat     = 1
	tbrspMaxRepeat     = 16
	tbrspDefaultStyle  = "riveted"
	tbrspDefaultTint   = "antique"
	tbrspDefaultWear   = 0.35
	tbrspDefaultSeed   = int64(42)
)

var tbrspStyles = []string{"riveted", "perlage", "naval"}
var tbrspTints = []string{"antique", "polished", "naval", "bronze", "verdigris"}

var TexbrassplateCommand = &clikit.Command{
	Name:    "texbrassplate",
	Summary: "Synthesize seamless procedural riveted steampunk brass hull plate, engine-turned perlage guilloche, and aged naval beveled brass panel PBR textures",
	Define:  tbrspDefine,
}

type tbrspRGB struct {
	r, g, b float64
}

type tbrspPalette struct {
	base      tbrspRGB
	bright    tbrspRGB
	dark      tbrspRGB
	tarnish   tbrspRGB
	verdigris tbrspRGB
}

type tbrspOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrspOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tbrspResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrspMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tbrspSample struct {
	albedo    tbrspRGB
	height    float64
	roughness float64
	cavity    float64
}

func tbrspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tbrspDefaultStyle, "brass plate surface `style` ("+strings.Join(tbrspStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbrspDefaultSize, tbrspMinSize, tbrspMaxSize)
	fs.IntVar(&repeat, "repeat", tbrspDefaultRepeat, fmt.Sprintf("pattern tile `repeats` per edge (%d..%d)", tbrspMinRepeat, tbrspMaxRepeat))
	fs.StringVar(&tint, "tint", tbrspDefaultTint, "brass finish `tint` ("+strings.Join(tbrspTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tbrspDefaultWear, "tarnish, verdigris patina, and surface scratch `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tbrspDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex brassplate takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex brassplate requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tbrspIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tbrspStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tbrspIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tbrspTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbrspMinRepeat || repeat > tbrspMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbrspMinRepeat, tbrspMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tbrspOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tbrspSynthesize(opts)
		paths := tbrspResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tbrspWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tbrspResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texbrassplate"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrspIsValidStyle(s string) bool {
	for _, v := range tbrspStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tbrspIsValidTint(t string) bool {
	for _, v := range tbrspTints {
		if t == v {
			return true
		}
	}
	return false
}

func tbrspLookupPalette(tint string) tbrspPalette {
	switch tint {
	case "polished":
		return tbrspPalette{
			base:      tbrspRGB{0.78, 0.62, 0.28},
			bright:    tbrspRGB{0.94, 0.82, 0.48},
			dark:      tbrspRGB{0.34, 0.25, 0.10},
			tarnish:   tbrspRGB{0.30, 0.22, 0.11},
			verdigris: tbrspRGB{0.26, 0.48, 0.40},
		}
	case "naval":
		return tbrspPalette{
			base:      tbrspRGB{0.62, 0.49, 0.23},
			bright:    tbrspRGB{0.82, 0.70, 0.38},
			dark:      tbrspRGB{0.20, 0.16, 0.08},
			tarnish:   tbrspRGB{0.23, 0.18, 0.10},
			verdigris: tbrspRGB{0.20, 0.44, 0.36},
		}
	case "bronze":
		return tbrspPalette{
			base:      tbrspRGB{0.56, 0.37, 0.20},
			bright:    tbrspRGB{0.78, 0.56, 0.34},
			dark:      tbrspRGB{0.18, 0.11, 0.06},
			tarnish:   tbrspRGB{0.22, 0.13, 0.08},
			verdigris: tbrspRGB{0.22, 0.42, 0.35},
		}
	case "verdigris":
		return tbrspPalette{
			base:      tbrspRGB{0.52, 0.46, 0.27},
			bright:    tbrspRGB{0.74, 0.66, 0.40},
			dark:      tbrspRGB{0.16, 0.18, 0.13},
			tarnish:   tbrspRGB{0.20, 0.24, 0.18},
			verdigris: tbrspRGB{0.24, 0.54, 0.44},
		}
	default: // antique
		return tbrspPalette{
			base:      tbrspRGB{0.68, 0.52, 0.24},
			bright:    tbrspRGB{0.88, 0.74, 0.40},
			dark:      tbrspRGB{0.24, 0.17, 0.08},
			tarnish:   tbrspRGB{0.26, 0.19, 0.10},
			verdigris: tbrspRGB{0.24, 0.46, 0.38},
		}
	}
}

func tbrspResolvePaths(outPrefix string) tbrspOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tbrspOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tbrspOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tbrspWritePNG(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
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

func tbrspSynthesize(opts tbrspOptions) tbrspMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := tbrspLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tbrspEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tbrspClamp01(s.albedo.r)
			gC := tbrspClamp01(s.albedo.g)
			bC := tbrspClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrspToByte(rC),
				G: tbrspToByte(gC),
				B: tbrspToByte(bC),
				A: 255,
			})

			h8 := tbrspToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tbrspClamp01(s.roughness)
			ro8 := tbrspToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.8
	aoStrength := 1.45
	switch opts.Style {
	case "perlage":
		normalStrength = 2.4
		aoStrength = 0.85
	case "naval":
		normalStrength = 4.2
		aoStrength = 1.65
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.1)

	// The AO ring radii are fractions of the tile, so each axis takes its own from its side.
	aoR1X, aoR1Y := tbrspMaxInt(1, w/64), tbrspMaxInt(1, h/64)
	aoR2X, aoR2Y := tbrspMaxInt(2, w/24), tbrspMaxInt(2, h/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrspToByte(nx*0.5 + 0.5),
				G: tbrspToByte(ny*0.5 + 0.5),
				B: tbrspToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tbrspSampleAO(heights, w, h, x, y, hC, aoR1X, aoR1Y)*0.6 +
				tbrspSampleAO(heights, w, h, x, y, hC, aoR2X, aoR2Y)*0.4
			aoVal := tbrspClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tbrspToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < h; y++ {
		edgeDiff += math.Abs(albedoLuma[y*w] - albedoLuma[y*w+(w-1)])
	}
	for x := 0; x < w; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(h-1)*w+x])
	}
	edgeDiff /= float64(w + h)

	invTotal := 1.0 / float64(total)
	return tbrspMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: edgeDiff,
	}
}

func tbrspSampleAO(heights []float64, w, h, x, y int, centerH float64, rx, ry int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-rx, 0}, {rx, 0}, {0, -ry}, {0, ry},
		{-rx, -ry}, {rx, -ry}, {-rx, ry}, {rx, ry},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func tbrspEvalSurface(u, v float64, opts tbrspOptions, pal tbrspPalette, seed uint64) tbrspSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	switch opts.Style {
	case "perlage":
		return tbrspEvalPerlage(u, v, opts, pal, seed)
	case "naval":
		return tbrspEvalNaval(u, v, opts, pal, seed)
	default:
		return tbrspEvalRiveted(u, v, opts, pal, seed)
	}
}

// tbrspEvalRiveted models overlapping steampunk riveted brass hull plates with
// staggered 2:1 plate courses, lap-seam bevels, dome-headed perimeter rivets,
// rolled-sheet brushing, and crevice tarnish/verdigris oxidation.
func tbrspEvalRiveted(u, v float64, opts tbrspOptions, pal tbrspPalette, seed uint64) tbrspSample {
	cols := opts.Repeat
	rows := opts.Repeat * 2

	gy := v * float64(rows)
	iy := tbrspModInt(int(math.Floor(gy)), rows)
	fy := gy - math.Floor(gy)

	// Half-plate stagger on odd rows; rows is always even so vertical wrap is seamless.
	stagger := 0.0
	if iy&1 == 1 {
		stagger = 0.5
	}
	gx := u*float64(cols) + stagger
	ix := tbrspModInt(int(math.Floor(gx)), cols)
	fx := gx - math.Floor(gx)

	plateTone := tbrspHash2(uint64(ix+11), uint64(iy+23), seed+101)
	plateLift := tbrspHash2(uint64(ix+37), uint64(iy+53), seed+131)

	// Distance to horizontal (top/bottom) and vertical (left/right) plate seams.
	// Aspect ratio is 2:1 (width = 2 * height in UV space), so scale horizontal
	// edge distances by 2 to match vertical seam/bevel width in world pixels.
	dxEdge := math.Min(fx, 1.0-fx) * 2.0
	dyEdge := math.Min(fy, 1.0-fy)
	dEdge := math.Min(dxEdge, dyEdge)

	const (
		seamHalfW  = 0.022
		bevelWidth = 0.070
	)
	seamMask := 1.0 - tbrspSmoothstep(seamHalfW*0.65, seamHalfW*1.45, dEdge)
	bevelRamp := tbrspSmoothstep(seamHalfW, seamHalfW+bevelWidth, dEdge)
	bevelEdge := (1.0 - seamMask) * (1.0 - bevelRamp)

	// Subtle lap-joint tilt so each upper course overlaps the lower course slightly.
	lapSlope := (1.0 - fy) * 0.055

	// Perimeter dome-headed rivets placed inset from plate edges.
	rivetH, rivetCollar, rivetCrown := tbrspEvalPlateRivets(fx, fy)

	// Rolled-sheet anisotropic brushing + micro-hammered surface undulation.
	brushGrain := tbrspFBM(u, v, cols*3, rows*18, 3, seed+211)
	patinaNoise := tbrspFBM(u, v, cols*4, rows*4, 4, seed+307)
	microPit := tbrspFBM(u, v, cols*12, rows*12, 3, seed+409)
	scratchNoise := tbrspFBM(u+v, v-u, cols*8, rows*2, 2, seed+521)
	scratch := tbrspSmoothstep(0.76, 0.90, scratchNoise) * opts.Wear

	basePlateH := 0.34 + (plateLift-0.5)*0.07 + lapSlope + bevelRamp*0.18
	basePlateH = tbrspLerp(basePlateH, 0.08, seamMask)
	height := tbrspClamp01(basePlateH + rivetH*0.34 - rivetCollar*0.04 + (brushGrain-0.5)*0.025 + (microPit-0.5)*0.02 - scratch*0.03)

	// Base brass color varies slightly per hull plate.
	col := tbrspMixRGB(pal.dark, pal.base, tbrspClamp01(0.45+plateTone*0.32+(brushGrain-0.5)*0.16))
	// Burnished highlights along bevel ridges, dome rivet crowns, and fresh scratches.
	burnish := tbrspClamp01(rivetCrown*0.75 + bevelEdge*0.42 + scratch*0.55)
	col = tbrspMixRGB(col, pal.bright, burnish*0.58)

	// Tarnish and marine verdigris accumulate in lap seams and rivet collars.
	crevice := tbrspClamp01(seamMask*0.92 + rivetCollar*0.85 + bevelEdge*0.22)
	tarnishField := crevice*0.58 + patinaNoise*0.48 + (1.0-microPit)*0.16 - rivetCrown*0.45
	tarnishMask := tbrspWearMask(tarnishField, opts.Wear)
	verdigrisField := crevice*0.72 + patinaNoise*0.42 - 0.14
	verdigrisMask := tbrspWearMask(verdigrisField, opts.Wear*0.85) * 0.72

	col = tbrspMixRGB(col, pal.tarnish, tarnishMask*0.78)
	col = tbrspMixRGB(col, pal.verdigris, verdigrisMask*0.65)
	col = tbrspMixRGB(col, pal.dark, seamMask*0.72)

	rough := 0.28 + (1.0-plateTone)*0.06 + (brushGrain-0.5)*0.06 - burnish*0.14 + tarnishMask*0.34 + verdigrisMask*0.30 + seamMask*0.38
	rough = tbrspClamp01(rough)

	cavity := tbrspClamp01(seamMask*0.90 + rivetCollar*0.72 + bevelEdge*0.18)
	return tbrspSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tbrspEvalPlateRivets(fx, fy float64) (height, collar, crown float64) {
	// Aspect-corrected coordinates inside a 2:1 plate: x in [0, 2], y in [0, 1].
	px := fx * 2.0
	py := fy

	const (
		margin  = 0.13
		rivetR  = 0.056
		collarR = 0.092
	)

	// Top and bottom rows of 5 evenly spaced rivets along the 2.0-wide plate.
	// Left and right edge mid-rivets complete the riveted frame.
	rivets := [12][2]float64{
		{margin, margin},
		{0.56, margin},
		{1.00, margin},
		{1.44, margin},
		{2.0 - margin, margin},
		{margin, 1.0 - margin},
		{0.56, 1.0 - margin},
		{1.00, 1.0 - margin},
		{1.44, 1.0 - margin},
		{2.0 - margin, 1.0 - margin},
		{margin, 0.50},
		{2.0 - margin, 0.50},
	}

	for _, rv := range rivets {
		d := math.Hypot(px-rv[0], py-rv[1])
		if d < rivetR {
			t := d / rivetR
			h := math.Sqrt(math.Max(0, 1.0-t*t))
			if h > height {
				height = h
				crown = tbrspSmoothstep(0.45, 1.0, h)
			}
		}
		if d >= rivetR*0.86 && d < collarR {
			c := 1.0 - tbrspSmoothstep(rivetR*0.86, collarR, d)
			if c > collar {
				collar = c
			}
		}
	}
	return height, collar, crown
}

// tbrspEvalPerlage models circular engine-turned perlage / guilloche dashboard
// brass using 4-tier periodic overlapping abrasive-spun circular swirls with
// fine concentric lathe grooves and anisotropic metallic sheen.
func tbrspEvalPerlage(u, v float64, opts tbrspOptions, pal tbrspPalette, seed uint64) tbrspSample {
	cols := opts.Repeat * 2
	rows := opts.Repeat * 2

	gx := u * float64(cols)
	gy := v * float64(rows)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	const swirlR = 0.68

	bestTier := -1
	bestD := 1e9
	var bestDx, bestDy float64
	var bestRand float64

	// Evaluate 3x3 periodic neighborhood of staggered swirl centers.
	// Both cols and rows are even, so the 4-tier priority (cy&1)*2 + (cx&1)
	// is strictly periodic across tile boundaries and never collides within a tier.
	for dy := -1; dy <= 1; dy++ {
		ny := iy + dy
		cy := tbrspModInt(ny, rows)
		rowOff := 0.0
		if cy&1 == 1 {
			rowOff = 0.5
		}
		for dx := -1; dx <= 1; dx++ {
			nx := ix + dx
			cx := tbrspModInt(nx, cols)

			centerX := float64(nx) + 0.5 + rowOff
			centerY := float64(ny) + 0.5
			relX := gx - centerX
			relY := gy - centerY
			d := math.Hypot(relX, relY)
			if d > swirlR {
				continue
			}

			tier := (cy&1)*2 + (cx & 1)
			if tier > bestTier || (tier == bestTier && d < bestD) {
				bestTier = tier
				bestD = d
				bestDx = relX
				bestDy = relY
				bestRand = tbrspHash2(uint64(cx+17), uint64(cy+41), seed+601)
			}
		}
	}

	rNorm := tbrspClamp01(bestD / swirlR)
	theta := math.Atan2(bestDy, bestDx)

	// Concentric fine lathe-spun abrasive rings inside each perlage swirl.
	phase := bestRand * 2.0 * math.Pi
	concentric := 0.5 + 0.5*math.Sin(rNorm*34.0+phase)
	fineRings := 0.5 + 0.5*math.Sin(rNorm*78.0-phase*0.5)
	// Anisotropic directional brush sheen (butterfly specular highlight across each disc).
	aniso := 0.5 + 0.5*math.Cos(2.0*(theta-0.65)+bestRand*0.4)
	// Subtle circular abrasive tool rim at the perimeter of the overlapping swirl.
	rimGroove := tbrspSmoothstep(0.84, 0.96, rNorm) * (1.0 - tbrspSmoothstep(0.96, 1.0, rNorm))
	centerPin := 1.0 - tbrspSmoothstep(0.0, 0.14, rNorm)

	tarnishNoise := tbrspFBM(u, v, cols, rows, 4, seed+653)
	microNoise := tbrspFBM(u, v, cols*4, rows*4, 3, seed+701)
	scratchNoise := tbrspFBM(u+v, v-u, cols*4, opts.Repeat, 2, seed+743)
	scratch := tbrspSmoothstep(0.78, 0.92, scratchNoise) * opts.Wear

	// Shallow precision-machined relief: concentric tool rings + faint outer swirl lip.
	height := 0.52 + (concentric-0.5)*0.11 + (fineRings-0.5)*0.04 - rimGroove*0.14 - centerPin*0.04 + (bestRand-0.5)*0.03 - scratch*0.04
	height = tbrspClamp01(height)

	// Warm dashboard brass with animated butterfly metallic sheen across each swirl.
	sheen := tbrspClamp01(aniso*0.65 + concentric*0.25 + (1.0-rNorm)*0.15)
	col := tbrspMixRGB(pal.dark, pal.base, tbrspClamp01(0.42+bestRand*0.16+sheen*0.36))
	col = tbrspMixRGB(col, pal.bright, tbrspClamp01(sheen*0.58+scratch*0.45))

	// Finger-oil tarnish and subtle patina in swirl rims and low-wear smudges.
	tarnishField := tarnishNoise*0.62 + rimGroove*0.38 + (1.0-microNoise)*0.18
	tarnishMask := tbrspWearMask(tarnishField, opts.Wear)
	verdigrisMask := tbrspWearMask(rimGroove*0.55+tarnishNoise*0.48-0.24, opts.Wear*0.7) * 0.45

	col = tbrspMixRGB(col, pal.tarnish, tarnishMask*0.68)
	col = tbrspMixRGB(col, pal.verdigris, verdigrisMask*0.55)

	// Engine-turned brass is crisp and reflective except where tarnished or grooved.
	rough := 0.18 + (1.0-aniso)*0.08 + (1.0-concentric)*0.05 + rimGroove*0.18 + tarnishMask*0.36 + verdigrisMask*0.28 + scratch*0.10
	rough = tbrspClamp01(rough)

	cavity := tbrspClamp01(rimGroove*0.52 + centerPin*0.22 + (1.0-concentric)*0.08)
	return tbrspSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tbrspEvalNaval models tarnished naval instrument beveled brass panels with
// deep perimeter framing seams, 45-degree chamfered bevels, inner milled
// border channels, corner countersunk slotted brass screws, and salt-air
// verdigris oxidation.
func tbrspEvalNaval(u, v float64, opts tbrspOptions, pal tbrspPalette, seed uint64) tbrspSample {
	rep := opts.Repeat
	gx := u * float64(rep)
	gy := v * float64(rep)
	ix := tbrspModInt(int(math.Floor(gx)), rep)
	iy := tbrspModInt(int(math.Floor(gy)), rep)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	panelTone := tbrspHash2(uint64(ix+19), uint64(iy+29), seed+809)

	// Distance to nearest cell boundary (outer panel seam).
	dEdge := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))

	const (
		seamHalfW  = 0.024
		bevelEnd   = 0.095
		groovePos  = 0.145
		grooveHalf = 0.013
	)

	seamMask := 1.0 - tbrspSmoothstep(seamHalfW*0.65, seamHalfW*1.35, dEdge)
	bevelRamp := tbrspSmoothstep(seamHalfW, bevelEnd, dEdge)
	bevelSlope := (1.0 - seamMask) * (1.0 - bevelRamp)
	// Crisp highlight right on the bevel shoulder where chamfer meets flat face.
	bevelRidge := tbrspSmoothstep(bevelEnd-0.018, bevelEnd, dEdge) * (1.0 - tbrspSmoothstep(bevelEnd, bevelEnd+0.022, dEdge))

	// Decorative milled inner channel framing the instrument panel face.
	dGroove := math.Abs(dEdge - groovePos)
	innerGroove := 1.0 - tbrspSmoothstep(grooveHalf*0.4, grooveHalf*1.4, dGroove)

	// Four corner countersunk slotted brass machine screws.
	screwH, screwSlot, screwRim, screwHead := tbrspEvalNavalScrews(fx, fy, ix, iy, seed)

	// Fine horizontal satin-brushed brass + marine salt-drip streaks & patina.
	satinGrain := tbrspFBM(u, v, rep*16, rep*3, 3, seed+857)
	saltStreak := tbrspFBM(u, v, rep*8, tbrspMaxInt(1, rep*2), 4, seed+881)
	patinaNoise := tbrspFBM(u, v, rep*4, rep*4, 4, seed+919)
	microPit := tbrspFBM(u, v, rep*14, rep*14, 3, seed+967)

	panelH := 0.24 + bevelRamp*0.46 - innerGroove*0.14 + (panelTone-0.5)*0.04
	panelH = tbrspLerp(panelH, 0.05, seamMask)
	// Apply countersunk screw head profile and recessed screw slot.
	height := panelH*(1.0-screwHead*0.18) + screwH*0.20 - screwSlot*0.24 - screwRim*0.09 + (satinGrain-0.5)*0.022 + (microPit-0.5)*0.02
	height = tbrspClamp01(height)

	// Aged naval brass base color with brushed satin sheen.
	col := tbrspMixRGB(pal.dark, pal.base, tbrspClamp01(0.42+panelTone*0.28+(satinGrain-0.5)*0.18))
	burnish := tbrspClamp01(bevelRidge*0.75 + bevelSlope*0.28 + screwHead*(1.0-screwSlot)*0.45)
	col = tbrspMixRGB(col, pal.bright, burnish*0.56)

	// Salt-air tarnish and green-teal verdigris pooling in seams, milled groove,
	// screw slots, and vertical drip streaks.
	crevice := tbrspClamp01(seamMask*0.95 + innerGroove*0.85 + screwSlot*0.92 + screwRim*0.78 + bevelSlope*0.25)
	tarnishField := crevice*0.55 + patinaNoise*0.42 + saltStreak*0.28 - bevelRidge*0.35
	tarnishMask := tbrspWearMask(tarnishField, opts.Wear)

	verdigrisField := crevice*0.75 + patinaNoise*0.38 + saltStreak*0.22 - 0.10
	verdigrisMask := tbrspWearMask(verdigrisField, opts.Wear) * 0.85

	col = tbrspMixRGB(col, pal.tarnish, tarnishMask*0.80)
	col = tbrspMixRGB(col, pal.verdigris, verdigrisMask*0.78)
	col = tbrspMixRGB(col, pal.dark, tbrspClamp01(seamMask*0.78+screwSlot*0.72+innerGroove*0.42))

	rough := 0.30 + (1.0-panelTone)*0.06 + (satinGrain-0.5)*0.06 - burnish*0.16 + tarnishMask*0.34 + verdigrisMask*0.34 + crevice*0.24
	rough = tbrspClamp01(rough)

	cavity := tbrspClamp01(seamMask*0.92 + innerGroove*0.72 + screwSlot*0.88 + screwRim*0.65)
	return tbrspSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tbrspEvalNavalScrews(fx, fy float64, ix, iy int, seed uint64) (height, slot, rim, head float64) {
	const (
		inset   = 0.215
		screwR  = 0.044
		rimR    = 0.058
		slotW   = 0.0085
		slotLen = 0.036
	)
	corners := [4][2]float64{
		{inset, inset},
		{1.0 - inset, inset},
		{inset, 1.0 - inset},
		{1.0 - inset, 1.0 - inset},
	}

	for ci, pos := range corners {
		dx := fx - pos[0]
		dy := fy - pos[1]
		d := math.Hypot(dx, dy)
		if d > rimR {
			continue
		}
		if d < screwR {
			t := d / screwR
			h := 0.65 + 0.35*math.Sqrt(math.Max(0, 1.0-t*t))
			head = 1.0 - tbrspSmoothstep(screwR*0.86, screwR, d)
			height = h * head

			// Per-screw deterministic slot rotation angle.
			ang := tbrspHash2(uint64(ix*7+ci+3), uint64(iy*13+ci+5), seed+1009) * math.Pi
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			rx := dx*ca + dy*sa
			ry := -dx*sa + dy*ca
			if math.Abs(rx) < slotLen {
				s := 1.0 - tbrspSmoothstep(slotW*0.55, slotW*1.35, math.Abs(ry))
				s *= 1.0 - tbrspSmoothstep(slotLen*0.75, slotLen, math.Abs(rx))
				if s > slot {
					slot = s
				}
			}
		}
		if d >= screwR*0.88 && d < rimR {
			r := 1.0 - tbrspSmoothstep(screwR*0.88, rimR, d)
			if r > rim {
				rim = r
			}
		}
	}
	return height, slot, rim, head
}

func tbrspWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tbrspLerp(0.95, 0.22, wear)
	return tbrspSmoothstep(threshold-0.14, threshold+0.14, field) * tbrspClamp01(0.35+0.65*wear)
}

func tbrspFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tbrspPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		px *= 2
		py *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tbrspPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := tbrspModInt(int(math.Floor(x)), px)
	y0 := tbrspModInt(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tbrspHash2(uint64(x0), uint64(y0), seed)
	n10 := tbrspHash2(uint64(x1), uint64(y0), seed)
	n01 := tbrspHash2(uint64(x0), uint64(y1), seed)
	n11 := tbrspHash2(uint64(x1), uint64(y1), seed)

	nx0 := tbrspLerp(n00, n10, sx)
	nx1 := tbrspLerp(n01, n11, sx)
	return tbrspLerp(nx0, nx1, sy)
}

func tbrspHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbrspMixRGB(a, b tbrspRGB, t float64) tbrspRGB {
	t = tbrspClamp01(t)
	return tbrspRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrspLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrspClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tbrspSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrspClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tbrspToByte(v float64) uint8 {
	v = tbrspClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tbrspModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbrspMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
