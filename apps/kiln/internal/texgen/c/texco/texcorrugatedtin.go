package texco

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
	tcrgtDefaultSize   = 512
	tcrgtMinSize       = 16
	tcrgtMaxSize       = 4096
	tcrgtDefaultRepeat = 4
	tcrgtMinRepeat     = 1
	tcrgtMaxRepeat     = 16
	tcrgtDefaultStyle  = "galvanized"
	tcrgtDefaultTint   = "zinc"
	tcrgtDefaultWear   = 0.35
	tcrgtDefaultSeed   = int64(42)
)

var tcrgtStyles = []string{"galvanized", "rusted", "painted"}
var tcrgtTints = []string{"zinc", "oxide", "slate", "olive", "ochre"}

var TexcorrugatedtinCommand = &clikit.Command{
	Name:    "texcorrugatedtin",
	Summary: "Synthesize seamless procedural corrugated tin, galvanized roofing, rust-streaked siding, and painted warehouse cladding PBR textures",
	Define:  tcrgtDefine,
}

type tcrgtRGB struct {
	r, g, b float64
}

type tcrgtPalette struct {
	metalBase   tcrgtRGB
	metalBright tcrgtRGB
	metalDark   tcrgtRGB
	paintBase   tcrgtRGB
	paintFade   tcrgtRGB
	rustDark    tcrgtRGB
	rustBright  tcrgtRGB
	chalk       tcrgtRGB
}

type tcrgtOptions struct {
	Size   int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrgtOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcrgtResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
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

type tcrgtMaps struct {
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

type tcrgtSample struct {
	albedo    tcrgtRGB
	height    float64
	roughness float64
	cavity    float64
}

func tcrgtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		size      int
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tcrgtDefaultStyle, "corrugated sheet metal `style` ("+strings.Join(tcrgtStyles, ", ")+")")
	fs.IntVar(&size, "size", tcrgtDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tcrgtMinSize, tcrgtMaxSize))
	fs.IntVar(&repeat, "repeat", tcrgtDefaultRepeat, fmt.Sprintf("corrugation tile `repeats` per edge (%d..%d)", tcrgtMinRepeat, tcrgtMaxRepeat))
	fs.StringVar(&tint, "tint", tcrgtDefaultTint, "sheet metal or enamel `tint` ("+strings.Join(tcrgtTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tcrgtDefaultWear, "oxidation, rust streaks, and paint-chipping `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tcrgtDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex corrugatedtin takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex corrugatedtin requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcrgtIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcrgtStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tcrgtIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tcrgtTints, ", "), tint)
		}

		if size < tcrgtMinSize || size > tcrgtMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tcrgtMinSize, tcrgtMaxSize, size)
		}
		if repeat < tcrgtMinRepeat || repeat > tcrgtMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrgtMinRepeat, tcrgtMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcrgtOptions{
			Size:   size,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tcrgtSynthesize(opts)
		paths := tcrgtResolvePaths(outPrefix)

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
			if err := tcrgtWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcrgtResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcorrugatedtin"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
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
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrgtIsValidStyle(s string) bool {
	for _, v := range tcrgtStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tcrgtIsValidTint(t string) bool {
	for _, v := range tcrgtTints {
		if t == v {
			return true
		}
	}
	return false
}

func tcrgtLookupPalette(tint string) tcrgtPalette {
	switch tint {
	case "oxide":
		return tcrgtPalette{
			metalBase:   tcrgtRGB{0.56, 0.54, 0.53},
			metalBright: tcrgtRGB{0.76, 0.74, 0.72},
			metalDark:   tcrgtRGB{0.31, 0.29, 0.28},
			paintBase:   tcrgtRGB{0.46, 0.17, 0.14},
			paintFade:   tcrgtRGB{0.57, 0.29, 0.24},
			rustDark:    tcrgtRGB{0.24, 0.10, 0.06},
			rustBright:  tcrgtRGB{0.58, 0.25, 0.10},
			chalk:       tcrgtRGB{0.74, 0.71, 0.68},
		}
	case "slate":
		return tcrgtPalette{
			metalBase:   tcrgtRGB{0.48, 0.52, 0.56},
			metalBright: tcrgtRGB{0.68, 0.72, 0.76},
			metalDark:   tcrgtRGB{0.24, 0.27, 0.31},
			paintBase:   tcrgtRGB{0.20, 0.25, 0.31},
			paintFade:   tcrgtRGB{0.32, 0.37, 0.43},
			rustDark:    tcrgtRGB{0.25, 0.11, 0.06},
			rustBright:  tcrgtRGB{0.55, 0.24, 0.10},
			chalk:       tcrgtRGB{0.68, 0.71, 0.74},
		}
	case "olive":
		return tcrgtPalette{
			metalBase:   tcrgtRGB{0.52, 0.54, 0.50},
			metalBright: tcrgtRGB{0.71, 0.73, 0.69},
			metalDark:   tcrgtRGB{0.28, 0.30, 0.27},
			paintBase:   tcrgtRGB{0.27, 0.32, 0.22},
			paintFade:   tcrgtRGB{0.40, 0.44, 0.34},
			rustDark:    tcrgtRGB{0.25, 0.12, 0.06},
			rustBright:  tcrgtRGB{0.56, 0.26, 0.10},
			chalk:       tcrgtRGB{0.70, 0.71, 0.66},
		}
	case "ochre":
		return tcrgtPalette{
			metalBase:   tcrgtRGB{0.58, 0.56, 0.51},
			metalBright: tcrgtRGB{0.78, 0.75, 0.69},
			metalDark:   tcrgtRGB{0.33, 0.31, 0.27},
			paintBase:   tcrgtRGB{0.58, 0.44, 0.22},
			paintFade:   tcrgtRGB{0.69, 0.57, 0.36},
			rustDark:    tcrgtRGB{0.28, 0.13, 0.06},
			rustBright:  tcrgtRGB{0.61, 0.29, 0.11},
			chalk:       tcrgtRGB{0.78, 0.75, 0.68},
		}
	default: // zinc
		return tcrgtPalette{
			metalBase:   tcrgtRGB{0.58, 0.61, 0.64},
			metalBright: tcrgtRGB{0.80, 0.83, 0.86},
			metalDark:   tcrgtRGB{0.33, 0.36, 0.39},
			paintBase:   tcrgtRGB{0.45, 0.50, 0.54},
			paintFade:   tcrgtRGB{0.59, 0.63, 0.66},
			rustDark:    tcrgtRGB{0.26, 0.11, 0.06},
			rustBright:  tcrgtRGB{0.58, 0.26, 0.10},
			chalk:       tcrgtRGB{0.76, 0.78, 0.79},
		}
	}
}

func tcrgtResolvePaths(outPrefix string) tcrgtOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcrgtOutputPaths{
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
	return tcrgtOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcrgtWritePNG(path string, img *image.NRGBA) error {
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

func tcrgtSynthesize(opts tcrgtOptions) tcrgtMaps {
	n := opts.Size
	total := n * n
	rect := image.Rect(0, 0, n, n)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := tcrgtLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x517cc1b727220a95
	invN := 1.0 / float64(n)

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			s := tcrgtEvalSurface(u, v, opts, pal, seed)

			idx := y*n + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tcrgtClamp01(s.albedo.r)
			gC := tcrgtClamp01(s.albedo.g)
			bC := tcrgtClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrgtToByte(rC),
				G: tcrgtToByte(gC),
				B: tcrgtToByte(bC),
				A: 255,
			})

			h8 := tcrgtToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tcrgtClamp01(s.roughness)
			ro8 := tcrgtToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 4.0
	aoStrength := 1.40
	switch opts.Style {
	case "rusted":
		normalStrength = 4.5
		aoStrength = 1.60
	case "painted":
		normalStrength = 4.8
		aoStrength = 1.50
	}

	gradScale := normalStrength * (float64(n) / 256.0)
	if gradScale < 1.2 {
		gradScale = 1.2
	}

	aoR1 := tcrgtMaxInt(1, n/64)
	aoR2 := tcrgtMaxInt(2, n/24)
	var sumAO float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrgtToByte(nx*0.5 + 0.5),
				G: tcrgtToByte(ny*0.5 + 0.5),
				B: tcrgtToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tcrgtSampleAO(heights, n, x, y, hC, aoR1)*0.6 +
				tcrgtSampleAO(heights, n, x, y, hC, aoR2)*0.4
			aoVal := tcrgtClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tcrgtToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < n; y++ {
		edgeDiff += math.Abs(albedoLuma[y*n] - albedoLuma[y*n+(n-1)])
	}
	for x := 0; x < n; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(n-1)*n+x])
	}
	edgeDiff /= float64(2 * n)

	invTotal := 1.0 / float64(total)
	return tcrgtMaps{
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

func tcrgtSampleAO(heights []float64, n, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%n + n) % n
		sy := ((y+off[1])%n + n) % n
		diff := heights[sy*n+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func tcrgtEvalSurface(u, v float64, opts tcrgtOptions, pal tcrgtPalette, seed uint64) tcrgtSample {
	u = tcrgtWrap01(u)
	v = tcrgtWrap01(v)
	switch opts.Style {
	case "rusted":
		return tcrgtEvalRusted(u, v, opts, pal, seed)
	case "painted":
		return tcrgtEvalPainted(u, v, opts, pal, seed)
	default:
		return tcrgtEvalGalvanized(u, v, opts, pal, seed)
	}
}

// tcrgtEvalGalvanized models clean sinusoidal galvanized tin roofing with
// crystalline hot-dip zinc spangle facets, overlapping lap seams, and seated
// hex washer-head roofing screws along purlin lines.
func tcrgtEvalGalvanized(u, v float64, opts tcrgtOptions, pal tcrgtPalette, seed uint64) tcrgtSample {
	waves := opts.Repeat * 2
	// Cosine profile places smooth zero-slope crests at u=0 and u=1 for clean tiling.
	phase := 2.0 * math.Pi * float64(waves) * u
	wave := 0.5 + 0.5*math.Cos(phase)
	valleyMask := 1.0 - wave

	// Horizontal overlapping sheet seams offset away from v=0 / v=1.
	sheetRows := 2
	vShifted := tcrgtWrap01(v + 0.25)
	rowPos := vShifted * float64(sheetRows)
	rowIdx := int(math.Floor(rowPos)) % sheetRows
	rowLocal := rowPos - math.Floor(rowPos)

	// Lap-joint step: upper sheet overlaps lower sheet at rowLocal ~ 0.0.
	lapLip := tcrgtSmoothstep(0.0, 0.022, rowLocal)
	lapCrevice := math.Exp(-math.Pow((rowLocal-0.012)/0.014, 2.0))
	lapStep := (1.0 - lapLip) * 0.055

	// Vertical sheet overlap seam every repeat-aligned panel.
	sheetCols := tcrgtMaxInt(1, opts.Repeat/2)
	uSheetPos := tcrgtWrap01(u+0.5/float64(sheetCols)) * float64(sheetCols)
	colIdx := int(math.Floor(uSheetPos)) % sheetCols
	uSheetLocal := uSheetPos - math.Floor(uSheetPos)
	vertCrevice := math.Exp(-math.Pow(uSheetLocal/0.012, 2.0))

	// Hot-dip zinc crystalline spangle via dual-scale periodic Voronoi cells.
	spangleScale := tcrgtMaxInt(16, opts.Repeat*10)
	f1, f2, cellA := tcrgtVoronoi(u, v, spangleScale, spangleScale, 0.85, seed^0x1a2b)
	_, _, cellB := tcrgtVoronoi(u, v, spangleScale*2, spangleScale*2, 0.90, seed^0x3c4d)
	spangleEdge := 1.0 - tcrgtSmoothstep(0.0, 0.14, f2-f1)
	spangleTone := cellA*0.72 + cellB*0.28

	// Fine mill-rolled vertical brush striations along the corrugated ribs.
	rollLines := tcrgtFBM(u, v, waves*8, 4, 3, seed^0x5e6f)
	microGrain := tcrgtFBM(u, v, opts.Repeat*12, opts.Repeat*12, 3, seed^0x7081)
	panelShift := (tcrgtHash2(uint64(colIdx), uint64(rowIdx), seed^0x92a3) - 0.5) * 0.07

	// Roofing fasteners seated on alternate rib crests just below lap seams.
	screwH, screwWasher, screwCollar := tcrgtEvalFastenerRow(u, rowLocal, waves, 0.085, 0.014, 2)

	height := 0.16 + wave*0.64 - lapStep - lapCrevice*0.08 - vertCrevice*0.045 +
		(spangleTone-0.5)*0.018 + (rollLines-0.5)*0.016 + screwH*0.14 + screwWasher*0.04
	height = tcrgtClamp01(height)

	// Zinc crystalline albedo modulated by spangle orientation and roll grain.
	col := tcrgtMixRGB(pal.metalDark, pal.metalBright, tcrgtClamp01(0.38+spangleTone*0.52+panelShift))
	col = tcrgtMixRGB(col, pal.metalBase, 0.22+spangleEdge*0.25)
	col = tcrgtMixRGB(col, pal.metalBright, (rollLines-0.5)*0.18)

	// Fastener metal cap and dark rubber washer ring.
	if screwWasher > 0.001 {
		col = tcrgtMixRGB(col, tcrgtRGB{0.10, 0.11, 0.12}, screwWasher*0.85)
	}
	if screwH > 0.001 {
		col = tcrgtMixRGB(col, pal.metalBright, screwH*0.75)
	}

	// Subtle white-rust zinc chalking and light seam oxidation controlled by wear.
	chalkNoise := tcrgtFBM(u, v, opts.Repeat*4, opts.Repeat*4, 4, seed^0xb4c5)
	dripNoise := tcrgtFBM(u, v, opts.Repeat*8, 2, 3, seed^0xd6e7)
	chalkField := valleyMask*0.35 + lapCrevice*0.55 + chalkNoise*0.48 + dripNoise*0.20
	chalkMask := tcrgtWearMask(chalkField, opts.Wear) * 0.65
	col = tcrgtMixRGB(col, pal.chalk, chalkMask)

	rustField := lapCrevice*0.70 + screwCollar*0.65 + vertCrevice*0.50 + dripNoise*0.30 - 0.18
	rustMask := tcrgtWearMask(rustField, opts.Wear*0.85)
	col = tcrgtMixRGB(col, pal.rustDark, rustMask*0.65)
	col = tcrgtMixRGB(col, pal.rustBright, rustMask*0.35*chalkNoise)

	// Darken recessed lap seams slightly in albedo for depth.
	seamShadow := tcrgtClamp01(lapCrevice*0.75 + vertCrevice*0.55 + screwCollar*0.50)
	col = tcrgtMixRGB(col, pal.metalDark, seamShadow*0.45)

	// Glossy crystalline zinc roughness with crystal-to-crystal specular breakup.
	rough := 0.24 + (1.0-spangleTone)*0.18 + spangleEdge*0.06 + (microGrain-0.5)*0.06 +
		chalkMask*0.36 + rustMask*0.42 + screwWasher*0.48 + seamShadow*0.14
	rough = tcrgtClamp01(rough)

	cavity := tcrgtClamp01(valleyMask*0.32 + lapCrevice*0.78 + vertCrevice*0.55 + screwCollar*0.55)
	return tcrgtSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tcrgtEvalRusted models weathered wasteland / shantytown corrugated scrap
// siding with dented sinusoidal ribs, salvaged panel mismatches, gravity-driven
// vertical rust streaks from lap joints and fasteners, and pitted oxide scale.
func tcrgtEvalRusted(u, v float64, opts tcrgtOptions, pal tcrgtPalette, seed uint64) tcrgtSample {
	waves := opts.Repeat * 2

	// Subtle periodic warp and localized sheet dents for battered scrap look.
	warpU := (tcrgtFBM(u, v, opts.Repeat, 2, 3, seed^0x2132) - 0.5) * (0.018 + 0.020*opts.Wear)
	dentF1, _, dentRand := tcrgtVoronoi(u, v, opts.Repeat, 2, 0.82, seed^0x4354)
	dentMask := (1.0 - tcrgtSmoothstep(0.08, 0.36, dentF1)) * tcrgtSmoothstep(0.45, 0.85, dentRand)

	phase := 2.0 * math.Pi * float64(waves) * (u + warpU)
	wave := 0.5 + 0.5*math.Cos(phase)
	valleyMask := 1.0 - wave

	// Staggered scrap sheet seams (offset from tile boundaries).
	sheetRows := 2
	vShifted := tcrgtWrap01(v + 0.28)
	rowPos := vShifted * float64(sheetRows)
	rowIdx := int(math.Floor(rowPos)) % sheetRows
	rowLocal := rowPos - math.Floor(rowPos)

	sheetCols := tcrgtMaxInt(1, opts.Repeat/2)
	uOffset := 0.5/float64(sheetCols) + float64(rowIdx)*0.33/float64(sheetCols)
	uSheetPos := tcrgtWrap01(u+uOffset) * float64(sheetCols)
	colIdx := int(math.Floor(uSheetPos)) % sheetCols
	uSheetLocal := uSheetPos - math.Floor(uSheetPos)

	lapLip := tcrgtSmoothstep(0.0, 0.026, rowLocal)
	lapCrevice := math.Exp(-math.Pow((rowLocal-0.014)/0.018, 2.0))
	vertCrevice := math.Exp(-math.Pow(uSheetLocal/0.016, 2.0))

	// Salvaged per-panel base variation.
	panelRand := tcrgtHash2(uint64(colIdx), uint64(rowIdx), seed^0x6576)
	panelTone := (panelRand - 0.5) * 0.14

	// Corroded nails/bolts along purlin rows.
	screwH, screwWasher, screwCollar := tcrgtEvalFastenerRow(u, rowLocal, waves, 0.095, 0.016, 2)

	// Gravity-driven vertical rust streaks flowing downward below seams and nails.
	streakNoise := tcrgtFBM(u, v, waves*4, 2, 4, seed^0x8798)
	fineStreak := tcrgtFBM(u, v, waves*9, 3, 3, seed^0xa9ba)
	pitNoise := tcrgtFBM(u, v, opts.Repeat*14, opts.Repeat*14, 4, seed^0xcbdc)
	blotchNoise := tcrgtFBM(u, v, opts.Repeat*3, opts.Repeat*3, 4, seed^0xedfe)

	// Downward drip decay from the lap seam at rowLocal = 0.
	seamDrip := math.Exp(-rowLocal * (3.2 - 1.4*streakNoise))
	nailDrip := 0.0
	if rowLocal >= 0.08 {
		nailDrip = math.Exp(-(rowLocal-0.08)*4.5) * (0.35 + 0.65*wave) * fineStreak
	}

	// Base rust coverage is always substantial in rusted style, amplified by wear.
	effWear := 0.42 + 0.58*opts.Wear
	rustField := blotchNoise*0.44 + streakNoise*0.32 + valleyMask*0.24 +
		seamDrip*0.46 + nailDrip*0.32 + lapCrevice*0.50 + vertCrevice*0.35 +
		screwCollar*0.55 + dentMask*0.22
	rustMask := tcrgtSmoothstep(0.88-effWear*0.56, 1.06-effWear*0.42, rustField)
	deepRust := tcrgtSmoothstep(0.45, 0.85, rustMask*0.75+pitNoise*0.35+lapCrevice*0.45)

	// Height combines battered corrugation, dents, seams, fasteners, and pitted oxide flakes.
	pitDepth := deepRust * (pitNoise - 0.45) * 0.075
	height := 0.15 + wave*0.60 - dentMask*0.14 - (1.0-lapLip)*0.065 -
		lapCrevice*0.09 - vertCrevice*0.055 + screwH*0.12 + screwWasher*0.03 + pitDepth
	height = tcrgtClamp01(height)

	// Surviving weathered zinc/tin metal under the rust.
	_, _, spangle := tcrgtVoronoi(u, v, tcrgtMaxInt(12, opts.Repeat*8), tcrgtMaxInt(12, opts.Repeat*8), 0.85, seed^0x1357)
	metalCol := tcrgtMixRGB(pal.metalDark, pal.metalBase, tcrgtClamp01(0.42+spangle*0.45+panelTone))
	metalCol = tcrgtMixRGB(metalCol, pal.chalk, (1.0-rustMask)*0.25*blotchNoise)

	// Layered iron-oxide rust: ochre-orange streaks + dark pitted scale.
	rustCol := tcrgtMixRGB(pal.rustBright, pal.rustDark, tcrgtClamp01(0.32+deepRust*0.58+(1.0-fineStreak)*0.20))
	col := tcrgtMixRGB(metalCol, rustCol, rustMask*0.92)

	// Oxidized fastener heads.
	if screwH > 0.001 || screwWasher > 0.001 {
		col = tcrgtMixRGB(col, pal.rustDark, tcrgtClamp01(screwWasher*0.80+screwH*0.45))
	}

	seamShadow := tcrgtClamp01(lapCrevice*0.82 + vertCrevice*0.65 + screwCollar*0.55)
	col = tcrgtMixRGB(col, pal.rustDark, seamShadow*0.55)

	// High roughness on powdery/pitted rust, moderate roughness on surviving weathered tin.
	rough := 0.44 + (1.0-spangle)*0.12 + rustMask*0.36 + deepRust*0.12 +
		(pitNoise-0.5)*0.08 + seamShadow*0.10
	rough = tcrgtClamp01(rough)

	cavity := tcrgtClamp01(valleyMask*0.38 + lapCrevice*0.85 + vertCrevice*0.65 + screwCollar*0.60 + dentMask*0.30)
	return tcrgtSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tcrgtEvalPainted models industrial warehouse trapezoidal box-rib cladding
// with crisp flat-topped ribs, wide stiffened valleys, baked enamel paint,
// purlin hex fasteners, and edge-chipped paint wear exposing galvanized metal.
func tcrgtEvalPainted(u, v float64, opts tcrgtOptions, pal tcrgtPalette, seed uint64) tcrgtSample {
	// Trapezoidal ribs repeat at opts.Repeat*2 across U.
	ribs := opts.Repeat * 2
	// Offset by 0.5 cycle so the flat pan center sits at u=0 and u=1 for seamless boundaries.
	ribLocal := tcrgtWrap01(u*float64(ribs) + 0.5)
	ribH, foldEdge, stiffener := tcrgtTrapezoidProfile(ribLocal)
	valleyMask := 1.0 - ribH

	// Horizontal warehouse sheet lap seams offset away from v=0 / v=1.
	sheetRows := 2
	vShifted := tcrgtWrap01(v + 0.25)
	rowPos := vShifted * float64(sheetRows)
	rowIdx := int(math.Floor(rowPos)) % sheetRows
	rowLocal := rowPos - math.Floor(rowPos)

	lapLip := tcrgtSmoothstep(0.0, 0.018, rowLocal)
	lapCrevice := math.Exp(-math.Pow((rowLocal-0.010)/0.012, 2.0))
	lapStep := (1.0 - lapLip) * 0.05

	// Neat purlin fasteners in the flat pan valleys along the lap line.
	screwH, screwWasher, screwCollar := tcrgtEvalFastenerRow(tcrgtWrap01(u+0.5/float64(ribs)), rowLocal, ribs, 0.075, 0.014, 1)

	// Baked enamel micro-texture, sun fade, and grime streaks.
	orangePeel := tcrgtFBM(u, v, opts.Repeat*18, opts.Repeat*18, 3, seed^0x3141)
	fadeNoise := tcrgtFBM(u, v, opts.Repeat*2, 2, 3, seed^0x5926)
	grimeStreak := tcrgtFBM(u, v, ribs*6, 2, 3, seed^0x5358)
	chipNoise := tcrgtFBM(u, v, opts.Repeat*10, opts.Repeat*10, 4, seed^0x9793)
	panelShift := (tcrgtHash2(uint64(rowIdx), 1, seed^0x2384) - 0.5) * 0.04

	// Paint chipping concentrates on sharp trapezoidal fold creases, lap edges, and screw collars.
	chipField := foldEdge*0.58 + lapCrevice*0.55 + screwCollar*0.50 + chipNoise*0.52 - 0.16
	chipMask := tcrgtWearMask(chipField, opts.Wear)
	chipMask = tcrgtSmoothstep(0.28, 0.58, chipMask)

	// Fine rust only inside the deepest chipped/crevice spots at higher wear.
	rustField := chipMask*0.55 + lapCrevice*0.65 + screwCollar*0.60 + grimeStreak*0.28 - 0.35
	rustMask := tcrgtWearMask(rustField, opts.Wear*0.9)

	// Paint film has a slight micro-step where chipped down to bare galvanized steel.
	height := 0.16 + ribH*0.64 + stiffener*0.045 - lapStep - lapCrevice*0.085 -
		chipMask*0.022 + (orangePeel-0.5)*0.008 + screwH*0.13 + screwWasher*0.035
	height = tcrgtClamp01(height)

	// Factory enamel color with subtle sun-bleaching on exposed crowns.
	fadeAmt := tcrgtClamp01(ribH*0.22 + fadeNoise*0.35*opts.Wear + panelShift)
	paintCol := tcrgtMixRGB(pal.paintBase, pal.paintFade, fadeAmt)

	// Subtle rainwater grime settling below lap seams and in pan corners.
	grimeDrip := math.Exp(-rowLocal*4.2) * (0.4 + 0.6*grimeStreak)
	grimeMask := tcrgtClamp01((grimeDrip*0.45 + valleyMask*0.22*grimeStreak + foldEdge*0.18) * (0.25 + 0.75*opts.Wear))
	paintCol = tcrgtMixRGB(paintCol, pal.metalDark, grimeMask*0.38)

	// Exposed galvanized primer/steel beneath chipped paint.
	bareSteel := tcrgtMixRGB(pal.metalBase, pal.metalBright, 0.45+0.40*(orangePeel-0.5))
	col := tcrgtMixRGB(paintCol, bareSteel, chipMask*0.92)
	col = tcrgtMixRGB(col, pal.rustDark, rustMask*0.70)
	col = tcrgtMixRGB(col, pal.rustBright, rustMask*0.30*chipNoise)

	// Painted or zinc-plated hex fastener with black EPDM washer.
	if screwWasher > 0.001 {
		col = tcrgtMixRGB(col, tcrgtRGB{0.09, 0.10, 0.11}, screwWasher*0.88)
	}
	if screwH > 0.001 {
		col = tcrgtMixRGB(col, pal.metalBright, screwH*0.72)
	}

	seamShadow := tcrgtClamp01(lapCrevice*0.80 + screwCollar*0.50)
	col = tcrgtMixRGB(col, pal.metalDark, seamShadow*0.42)

	// Satin enamel paint (moderate-low roughness), shinier exposed steel chips, rougher grime/rust.
	rough := 0.34 + fadeAmt*0.14 + (orangePeel-0.5)*0.05 + grimeMask*0.22 -
		chipMask*0.14 + rustMask*0.44 + screwWasher*0.46 + seamShadow*0.14
	rough = tcrgtClamp01(rough)

	cavity := tcrgtClamp01(valleyMask*0.30 + lapCrevice*0.82 + screwCollar*0.55 + foldEdge*0.15)
	return tcrgtSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tcrgtTrapezoidProfile evaluates one period of industrial trapezoidal warehouse
// box-rib cladding in t in [0, 1), returning rib height, fold-crease edge mask,
// and subtle secondary stiffener beads in the wide flat pan.
func tcrgtTrapezoidProfile(t float64) (height, foldEdge, stiffener float64) {
	// Symmetric distance from the rib center at t = 0.5.
	d := math.Abs(t - 0.5)
	// Crown flat half-width = 0.14, sloped wall from 0.14..0.24, wide pan from 0.24..0.50.
	const crownHalf = 0.14
	const baseHalf = 0.24
	if d <= crownHalf {
		height = 1.0
	} else if d < baseHalf {
		u := (d - crownHalf) / (baseHalf - crownHalf)
		// Slightly rounded brake-press bends at top and bottom of the rib slope.
		height = 1.0 - tcrgtSmoothstep(0.0, 1.0, u)
	} else {
		height = 0.0
	}

	// Highlight the four brake-press bend creases where paint chips first.
	topBend := math.Exp(-math.Pow((d-crownHalf)/0.022, 2.0))
	botBend := math.Exp(-math.Pow((d-baseHalf)/0.024, 2.0))
	foldEdge = tcrgtClamp01(topBend + botBend*0.85)

	// Subtle twin micro-stiffener beads in the wide pan (d around 0.37).
	bead := math.Exp(-math.Pow((d-0.37)/0.024, 2.0))
	stiffener = bead
	return height, foldEdge, stiffener
}

// tcrgtEvalFastenerRow places periodic hex washer-head fasteners along a horizontal
// purlin line at rowLocal == vCenter, spaced every `stride` corrugation ribs.
func tcrgtEvalFastenerRow(u, rowLocal float64, waves int, vCenter, radius float64, stride int) (head, washer, collar float64) {
	if stride < 1 {
		stride = 1
	}
	dv := math.Abs(rowLocal - vCenter)
	if dv > radius*2.8 {
		return 0, 0, 0
	}
	count := tcrgtMaxInt(1, waves/stride)
	uScaled := u * float64(count)
	du := math.Abs(uScaled-math.Round(uScaled)) / float64(count)
	// Match aspect ratio between rowLocal (in 0..1 of a half-tile) and u (in 0..1 of full tile).
	dist := math.Hypot(du, dv*0.5)
	if dist < radius*0.62 {
		t := dist / (radius * 0.62)
		head = 1.0 - 0.25*t*t
	} else if dist < radius {
		washer = 1.0 - tcrgtSmoothstep(radius*0.62, radius, dist)
	}
	if dist >= radius*0.85 && dist < radius*1.75 {
		collar = 1.0 - tcrgtSmoothstep(radius*0.85, radius*1.75, dist)
	}
	return head, washer, collar
}

func tcrgtWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tcrgtLerp(0.95, 0.25, wear)
	return tcrgtSmoothstep(threshold-0.14, threshold+0.14, field) * tcrgtClamp01(0.35+0.65*wear)
}

func tcrgtVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%px + px) % px
			cy := ((iy+dy)%py + py) % py
			jx := 0.5 + (tcrgtHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tcrgtHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tcrgtHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tcrgtFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tcrgtPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tcrgtPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := ((int(math.Floor(x)) % px) + px) % px
	y0 := ((int(math.Floor(y)) % py) + py) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tcrgtHash2(uint64(x0), uint64(y0), seed)
	n10 := tcrgtHash2(uint64(x1), uint64(y0), seed)
	n01 := tcrgtHash2(uint64(x0), uint64(y1), seed)
	n11 := tcrgtHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcrgtLerp(n00, n10, sx)
	nx1 := tcrgtLerp(n01, n11, sx)
	return tcrgtLerp(nx0, nx1, sy)
}

func tcrgtHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrgtMixRGB(a, b tcrgtRGB, t float64) tcrgtRGB {
	t = tcrgtClamp01(t)
	return tcrgtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrgtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrgtWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func tcrgtClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcrgtSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrgtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrgtToByte(v float64) uint8 {
	v = tcrgtClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcrgtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
