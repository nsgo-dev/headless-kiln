package texpe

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
	tprfsDefaultSize   = 512
	tprfsMinSize       = 16
	tprfsMaxSize       = 4096
	tprfsDefaultRepeat = 4
	tprfsMinRepeat     = 1
	tprfsMaxRepeat     = 16
	tprfsDefaultStyle  = "round"
	tprfsDefaultTint   = "galvanized"
	tprfsDefaultWear   = 0.30
	tprfsDefaultSeed   = int64(42)
)

var tprfsStyles = []string{"round", "slotted", "hex"}
var tprfsTints = []string{"galvanized", "gunmetal", "stainless", "anodized", "rust"}

var TexperforatedsteelCommand = &clikit.Command{
	Name:    "texperforatedsteel",
	Summary: "Synthesize seamless procedural perforated sheet-metal PBR textures (staggered round-hole grate, slotted louver vent, hex acoustic grille)",
	Define:  tprfsDefine,
}

type tprfsRGB struct {
	r, g, b float64
}

type tprfsPalette struct {
	base    tprfsRGB
	dark    tprfsRGB
	burnish tprfsRGB
	rust    tprfsRGB
	grime   tprfsRGB
}

type tprfsOptions struct {
	Size   int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tprfsOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tprfsResult struct {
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

type tprfsMaps struct {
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

type tprfsSample struct {
	albedo    tprfsRGB
	height    float64
	roughness float64
	cavity    float64
}

func tprfsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tprfsDefaultStyle, "perforated sheet `style` ("+strings.Join(tprfsStyles, ", ")+")")
	fs.IntVar(&size, "size", tprfsDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tprfsMinSize, tprfsMaxSize))
	fs.IntVar(&repeat, "repeat", tprfsDefaultRepeat, fmt.Sprintf("pattern tile `repeats` per edge (%d..%d)", tprfsMinRepeat, tprfsMaxRepeat))
	fs.StringVar(&tint, "tint", tprfsDefaultTint, "sheet-metal finish `tint` ("+strings.Join(tprfsTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tprfsDefaultWear, "punch-edge burr burnish, oxidation, rust, and grime `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tprfsDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex perforatedsteel takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex perforatedsteel requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tprfsIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tprfsStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tprfsIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tprfsTints, ", "), tint)
		}

		if size < tprfsMinSize || size > tprfsMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tprfsMinSize, tprfsMaxSize, size)
		}
		if repeat < tprfsMinRepeat || repeat > tprfsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tprfsMinRepeat, tprfsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tprfsOptions{
			Size:   size,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tprfsSynthesize(opts)
		paths := tprfsResolvePaths(outPrefix)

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
			if err := tprfsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tprfsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texperforatedsteel"},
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

func tprfsIsValidStyle(s string) bool {
	for _, v := range tprfsStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tprfsIsValidTint(t string) bool {
	for _, v := range tprfsTints {
		if t == v {
			return true
		}
	}
	return false
}

func tprfsLookupPalette(tint string) tprfsPalette {
	switch tint {
	case "gunmetal":
		return tprfsPalette{
			base:    tprfsRGB{0.25, 0.27, 0.30},
			dark:    tprfsRGB{0.045, 0.050, 0.060},
			burnish: tprfsRGB{0.56, 0.60, 0.65},
			rust:    tprfsRGB{0.42, 0.20, 0.10},
			grime:   tprfsRGB{0.12, 0.13, 0.15},
		}
	case "stainless":
		return tprfsPalette{
			base:    tprfsRGB{0.66, 0.68, 0.70},
			dark:    tprfsRGB{0.07, 0.075, 0.085},
			burnish: tprfsRGB{0.86, 0.88, 0.90},
			rust:    tprfsRGB{0.45, 0.26, 0.15},
			grime:   tprfsRGB{0.26, 0.28, 0.30},
		}
	case "anodized":
		return tprfsPalette{
			base:    tprfsRGB{0.17, 0.19, 0.22},
			dark:    tprfsRGB{0.035, 0.040, 0.048},
			burnish: tprfsRGB{0.48, 0.52, 0.57},
			rust:    tprfsRGB{0.35, 0.23, 0.15},
			grime:   tprfsRGB{0.09, 0.10, 0.12},
		}
	case "rust":
		return tprfsPalette{
			base:    tprfsRGB{0.36, 0.22, 0.15},
			dark:    tprfsRGB{0.06, 0.04, 0.035},
			burnish: tprfsRGB{0.58, 0.45, 0.35},
			rust:    tprfsRGB{0.52, 0.23, 0.10},
			grime:   tprfsRGB{0.18, 0.11, 0.08},
		}
	default: // galvanized
		return tprfsPalette{
			base:    tprfsRGB{0.56, 0.58, 0.61},
			dark:    tprfsRGB{0.06, 0.065, 0.075},
			burnish: tprfsRGB{0.78, 0.80, 0.84},
			rust:    tprfsRGB{0.46, 0.24, 0.12},
			grime:   tprfsRGB{0.21, 0.22, 0.24},
		}
	}
}

func tprfsResolvePaths(outPrefix string) tprfsOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tprfsOutputPaths{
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
	return tprfsOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tprfsWritePNG(path string, img *image.NRGBA) error {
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

func tprfsSynthesize(opts tprfsOptions) tprfsMaps {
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

	pal := tprfsLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invN := 1.0 / float64(n)

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			s := tprfsEvalSurface(u, v, opts, pal, seed)

			idx := y*n + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tprfsClamp01(s.albedo.r)
			gC := tprfsClamp01(s.albedo.g)
			bC := tprfsClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tprfsToByte(rC),
				G: tprfsToByte(gC),
				B: tprfsToByte(bC),
				A: 255,
			})

			h8 := tprfsToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tprfsClamp01(s.roughness)
			ro8 := tprfsToByte(ro)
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
	case "slotted":
		normalStrength = 4.2
		aoStrength = 1.50
	case "hex":
		normalStrength = 4.4
		aoStrength = 1.65
	}

	gradScale := normalStrength * (float64(n) / 256.0)
	if gradScale < 1.1 {
		gradScale = 1.1
	}

	aoR1 := tprfsMaxInt(1, n/64)
	aoR2 := tprfsMaxInt(2, n/24)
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
				R: tprfsToByte(nx*0.5 + 0.5),
				G: tprfsToByte(ny*0.5 + 0.5),
				B: tprfsToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tprfsSampleAO(heights, n, x, y, hC, aoR1)*0.6 +
				tprfsSampleAO(heights, n, x, y, hC, aoR2)*0.4
			aoVal := tprfsClamp01(1.0 - occ*aoStrength - cavities[idx]*0.62)
			ao8 := tprfsToByte(aoVal)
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
	return tprfsMaps{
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

func tprfsSampleAO(heights []float64, n, x, y int, centerH float64, r int) float64 {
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

func tprfsEvalSurface(u, v float64, opts tprfsOptions, pal tprfsPalette, seed uint64) tprfsSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch opts.Style {
	case "slotted":
		return tprfsEvalSlotted(u, v, opts, pal, seed)
	case "hex":
		return tprfsEvalHex(u, v, opts, pal, seed)
	default:
		return tprfsEvalRound(u, v, opts, pal, seed)
	}
}

// tprfsEvalSheetMetal evaluates shared rolled/brushed industrial sheet metal micro-details,
// galvanized spangle variation, wear oxidation, and punch-edge burnish.
func tprfsEvalSheetMetal(u, v float64, opts tprfsOptions, pal tprfsPalette, seed uint64, rimMask, edgeCrevice, cellRand float64) (albedo tprfsRGB, microH, roughness float64) {
	rep := opts.Repeat
	// Anisotropic mill-brushed grain along X.
	brush := tprfsFBM(u, v, rep*2, rep*16, 3, seed^0x1101)
	// Macro rolled-sheet mottling.
	mottle := tprfsFBM(u, v, rep*2, rep*2, 4, seed^0x2202)
	// Crystalline galvanized zinc spangle via periodic Voronoi.
	_, _, spangleRand := tprfsVoronoi(u, v, rep*4, rep*4, 0.85, seed^0x3303)
	// Fine micro-scratches.
	scratch1 := tprfsFBM(u, v, rep*3, rep*20, 2, seed^0x4404)
	scratch2 := tprfsFBM(u, v, rep*18, rep*3, 2, seed^0x5505)
	scratches := tprfsSmoothstep(0.68, 0.86, math.Max(scratch1, scratch2)) * (0.25 + 0.75*opts.Wear)

	spangleWeight := 0.07
	if opts.Tint == "galvanized" {
		spangleWeight = 0.16
	}
	baseShift := (mottle-0.5)*0.12 + (brush-0.5)*0.07 + (spangleRand-0.5)*spangleWeight + (cellRand-0.5)*0.04

	col := tprfsRGB{
		r: tprfsClamp01(pal.base.r + baseShift),
		g: tprfsClamp01(pal.base.g + baseShift),
		b: tprfsClamp01(pal.base.b + baseShift),
	}

	// Punch-die burr / rim edge burnish exposes brighter bare metal.
	burnish := tprfsClamp01(rimMask*(0.38+0.42*opts.Wear) + scratches*0.45)
	col = tprfsMixRGB(col, pal.burnish, burnish*0.62)

	// Oil grime and rust oxidation gather near punched rims and sheet pits.
	rustNoise := tprfsFBM(u, v, rep*3, rep*3, 4, seed^0x6606)
	grimeNoise := tprfsFBM(u, v, rep*4, rep*4, 3, seed^0x7707)

	grimeField := edgeCrevice*0.58 + grimeNoise*0.48
	grimeMask := tprfsWearMask(grimeField, opts.Wear*0.95)
	col = tprfsMixRGB(col, pal.grime, grimeMask*0.55)

	rustField := edgeCrevice*0.52 + rustNoise*0.50 + (1.0-mottle)*0.22 - rimMask*0.18
	rustMask := tprfsWearMask(rustField, opts.Wear)
	col = tprfsMixRGB(col, pal.rust, rustMask*0.78)

	baseRough := 0.34
	switch opts.Tint {
	case "stainless":
		baseRough = 0.24
	case "galvanized":
		baseRough = 0.36
	case "gunmetal":
		baseRough = 0.38
	case "anodized":
		baseRough = 0.44
	case "rust":
		baseRough = 0.56
	}

	rough := baseRough + (brush-0.5)*0.07 + (spangleRand-0.5)*spangleWeight*0.5 -
		burnish*0.14 + grimeMask*0.22 + rustMask*0.36
	rough = tprfsClamp01(rough)

	microH = (brush-0.5)*0.018 + (mottle-0.5)*0.014 - scratches*0.012 + rustMask*0.022
	return col, microH, rough
}

// tprfsEvalRound synthesizes a staggered round-hole punched steel grate.
func tprfsEvalRound(u, v float64, opts tprfsOptions, pal tprfsPalette, seed uint64) tprfsSample {
	nx := opts.Repeat * 2
	ny := opts.Repeat * 2 // even so half-cell row stagger wraps seamlessly
	gx := u * float64(nx)
	gy := v * float64(ny)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	minDist := 1e9
	var holeRand float64
	for dy := -1; dy <= 1; dy++ {
		ry := iy + dy
		cy := ((ry % ny) + ny) % ny
		rowShift := 0.0
		if cy%2 == 1 {
			rowShift = 0.5
		}
		for dx := -2; dx <= 1; dx++ {
			rx := ix + dx
			cx := ((rx % nx) + nx) % nx
			hx := float64(dx) + 0.5 + rowShift - fx
			hy := float64(dy) + 0.5 - fy
			d := math.Hypot(hx, hy)
			if d < minDist {
				minDist = d
				holeRand = tprfsHash2(uint64(cx), uint64(cy), seed^0x811c9dc5)
			}
		}
	}

	// Slightly vary punch radius per hole for subtle stamped tool realism.
	radius := 0.345 + (holeRand-0.5)*0.012
	bevelW := 0.055
	rimW := 0.065

	// Metal mask: 0 inside punched void, 1 on top sheet.
	sheetMask := tprfsSmoothstep(radius-bevelW, radius+0.015, minDist)
	// Stamped die-coining rim right outside the punched edge.
	rimDist := math.Abs(minDist - (radius + 0.032))
	rimMask := 1.0 - tprfsSmoothstep(0.0, rimW, rimDist)
	edgeCrevice := (1.0 - tprfsSmoothstep(radius-0.01, radius+0.13, minDist)) * sheetMask

	sheetCol, microH, sheetRough := tprfsEvalSheetMetal(u, v, opts, pal, seed, rimMask, edgeCrevice, holeRand)

	// Interior dark shadow void with faint backing depth gradient.
	voidDepth := tprfsClamp01(minDist / radius)
	voidCol := tprfsMixRGB(pal.dark, pal.grime, voidDepth*0.18)
	voidRough := 0.88 - voidDepth*0.06

	albedo := tprfsMixRGB(voidCol, sheetCol, sheetMask)
	roughness := tprfsLerp(voidRough, sheetRough, sheetMask)

	// Height: deep void (0.04) -> sheared bevel wall -> raised stamped lip -> flat sheet (0.80).
	baseH := 0.04 + 0.02*voidDepth
	topH := 0.80 + rimMask*0.055 + microH
	height := tprfsClamp01(tprfsLerp(baseH, topH, sheetMask))

	cavity := tprfsClamp01((1.0-sheetMask)*0.92 + edgeCrevice*0.32)
	return tprfsSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

// tprfsEvalSlotted synthesizes a slotted louvered rack ventilation sheet with staggered
// obround openings and stamped directional louver hoods.
func tprfsEvalSlotted(u, v float64, opts tprfsOptions, pal tprfsPalette, seed uint64) tprfsSample {
	nx := opts.Repeat
	ny := opts.Repeat * 2 // even for seamless half-width stagger
	aspect := float64(ny) / float64(nx)

	gx := u * float64(nx)
	gy := v * float64(ny)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	bestSlotDist := 1e9
	bestHood := 0.0
	bestHoodCrevice := 0.0
	var cellRand float64

	// Evaluate staggered obround slots and pressed louver hoods over 3x3 wrapped cells.
	halfLen := 0.56
	slotRadius := 0.165

	for dy := -1; dy <= 1; dy++ {
		ry := iy + dy
		cy := ((ry % ny) + ny) % ny
		rowShift := 0.0
		if cy%2 == 1 {
			rowShift = 0.5
		}
		for dx := -2; dx <= 1; dx++ {
			rx := ix + dx
			cx := ((rx % nx) + nx) % nx

			// Offset from sample to cell center in isotropic metric units (cell width = aspect, height = 1.0).
			relX := fx - (float64(dx) + 0.5 + rowShift)
			mx := relX * aspect
			my := fy - (float64(dy) + 0.5)

			// Slot opening sits slightly below cell center so louver hood sits above it.
			dSlot := tprfsCapsuleDist(mx, my-0.14, halfLen, slotRadius)
			if dSlot < bestSlotDist {
				bestSlotDist = dSlot
				cellRand = tprfsHash2(uint64(cx), uint64(cy), seed^0x517cc1b7)
			}

			// Stamped louver hood ramp above the slot: rises smoothly from top (-0.38) down to lip (+0.02).
			hoodX := math.Max(0, math.Abs(mx)-(halfLen+0.06))
			hoodSide := 1.0 - tprfsSmoothstep(0.0, 0.14, hoodX)
			if my > -0.40 && my < 0.04 && hoodSide > 0 {
				tRamp := (my - (-0.40)) / 0.44
				ramp := tprfsSmoothstep(0.0, 0.85, tRamp) * (1.0 - tprfsSmoothstep(0.85, 1.0, tRamp))
				hVal := ramp * hoodSide
				if hVal > bestHood {
					bestHood = hVal
				}
				// Crevice along the pressed louver side flanges.
				flange := tprfsSmoothstep(0.02, 0.11, hoodX) * (1.0 - tprfsSmoothstep(0.11, 0.20, hoodX)) * ramp
				if flange > bestHoodCrevice {
					bestHoodCrevice = flange
				}
			}
		}
	}

	bevelW := 0.045
	sheetMask := tprfsSmoothstep(-bevelW, 0.015, bestSlotDist)
	rimDist := math.Abs(bestSlotDist - 0.028)
	rimMask := tprfsClamp01((1.0 - tprfsSmoothstep(0.0, 0.055, rimDist)) + bestHood*0.55)
	edgeCrevice := tprfsClamp01((1.0-tprfsSmoothstep(-0.01, 0.11, bestSlotDist))*sheetMask + bestHoodCrevice*0.85)

	sheetCol, microH, sheetRough := tprfsEvalSheetMetal(u, v, opts, pal, seed, rimMask, edgeCrevice, cellRand)

	// Deep vent interior behind louver.
	voidDepth := tprfsClamp01((bestSlotDist + slotRadius) / slotRadius)
	voidCol := tprfsMixRGB(pal.dark, pal.grime, voidDepth*0.16)
	voidRough := 0.90 - voidDepth*0.05

	albedo := tprfsMixRGB(voidCol, sheetCol, sheetMask)
	roughness := tprfsLerp(voidRough, sheetRough, sheetMask)

	baseH := 0.04 + 0.02*voidDepth
	topH := 0.72 + bestHood*0.21 + (1.0-tprfsSmoothstep(0.0, 0.05, rimDist))*0.035 + microH
	height := tprfsClamp01(tprfsLerp(baseH, topH, sheetMask))

	cavity := tprfsClamp01((1.0-sheetMask)*0.94 + edgeCrevice*0.36)
	return tprfsSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

// tprfsEvalHex synthesizes a hex-punched speaker/armor acoustic grille using exact
// periodic Voronoi bisector distances on a staggered lattice for uniform hexagonal ribs.
func tprfsEvalHex(u, v float64, opts tprfsOptions, pal tprfsPalette, seed uint64) tprfsSample {
	nx := opts.Repeat * 2
	ny := opts.Repeat * 2 // even for seamless half-cell row stagger

	gx := u * float64(nx)
	gy := v * float64(ny)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	type site struct {
		x, y float64
		rand float64
	}
	var sites [12]site
	count := 0
	bestIdx := 0
	bestD2 := 1e18

	for dy := -1; dy <= 1; dy++ {
		ry := iy + dy
		cy := ((ry % ny) + ny) % ny
		rowShift := 0.0
		if cy%2 == 1 {
			rowShift = 0.5
		}
		for dx := -2; dx <= 1; dx++ {
			rx := ix + dx
			cx := ((rx % nx) + nx) % nx
			sx := float64(dx) + 0.5 + rowShift
			sy := float64(dy) + 0.5
			ddx := sx - fx
			ddy := sy - fy
			d2 := ddx*ddx + ddy*ddy
			sites[count] = site{
				x:    sx,
				y:    sy,
				rand: tprfsHash2(uint64(cx), uint64(cy), seed^0x2545f491),
			}
			if d2 < bestD2 {
				bestD2 = d2
				bestIdx = count
			}
			count++
		}
	}

	p0 := sites[bestIdx]
	// Exact perpendicular distance from sample (fx, fy) to the nearest hexagonal Voronoi rib center.
	minBisect := 1e9
	for i := 0; i < count; i++ {
		if i == bestIdx {
			continue
		}
		vx := sites[i].x - p0.x
		vy := sites[i].y - p0.y
		lenV := math.Hypot(vx, vy)
		if lenV <= 1e-9 {
			continue
		}
		midX := 0.5 * (p0.x + sites[i].x)
		midY := 0.5 * (p0.y + sites[i].y)
		d := ((midX-fx)*vx + (midY-fy)*vy) / lenV
		if d < minBisect {
			minBisect = d
		}
	}

	// Rib half-width defines open-area ratio (~55% open acoustic grille).
	ribHalf := 0.135
	bevelW := 0.042

	// Metal rib mask: 1 on hexagonal steel rib, 0 inside punched hex aperture.
	ribMask := 1.0 - tprfsSmoothstep(ribHalf-0.012, ribHalf+bevelW, minBisect)
	// Subtle crown at the center of each hexagonal rib and burnished punched edge.
	ribCrown := (1.0 - tprfsSmoothstep(0.0, ribHalf, minBisect)) * ribMask
	rimDist := math.Abs(minBisect - (ribHalf - 0.015))
	rimMask := tprfsClamp01((1.0-tprfsSmoothstep(0.0, 0.045, rimDist))*0.8 + ribCrown*0.35)
	edgeCrevice := (1.0 - tprfsSmoothstep(0.0, 0.075, math.Abs(minBisect-ribHalf))) * ribMask

	sheetCol, microH, sheetRough := tprfsEvalSheetMetal(u, v, opts, pal, seed, rimMask, edgeCrevice, p0.rand)

	// Acoustic backing cavity inside each hex aperture.
	voidFade := tprfsClamp01(1.0 - (minBisect-ribHalf)/0.38)
	voidCol := tprfsMixRGB(pal.dark, pal.grime, voidFade*0.14)
	voidRough := 0.90 - voidFade*0.05

	albedo := tprfsMixRGB(voidCol, sheetCol, ribMask)
	roughness := tprfsLerp(voidRough, sheetRough, ribMask)

	baseH := 0.03 + 0.02*voidFade
	topH := 0.80 + ribCrown*0.07 + microH
	height := tprfsClamp01(tprfsLerp(baseH, topH, ribMask))

	cavity := tprfsClamp01((1.0-ribMask)*0.94 + edgeCrevice*0.30)
	return tprfsSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

// tprfsCapsuleDist returns the signed distance to a horizontal stadium/capsule centered at the origin.
func tprfsCapsuleDist(px, py, halfLen, radius float64) float64 {
	qx := math.Max(0, math.Abs(px)-halfLen)
	return math.Hypot(qx, py) - radius
}

func tprfsWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tprfsLerp(0.95, 0.25, wear)
	return tprfsSmoothstep(threshold-0.14, threshold+0.14, field) * tprfsClamp01(0.35+0.65*wear)
}

func tprfsVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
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
			jx := 0.5 + (tprfsHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tprfsHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tprfsHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tprfsFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tprfsPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tprfsPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := tprfsHash2(uint64(x0), uint64(y0), seed)
	n10 := tprfsHash2(uint64(x1), uint64(y0), seed)
	n01 := tprfsHash2(uint64(x0), uint64(y1), seed)
	n11 := tprfsHash2(uint64(x1), uint64(y1), seed)

	nx0 := tprfsLerp(n00, n10, sx)
	nx1 := tprfsLerp(n01, n11, sx)
	return tprfsLerp(nx0, nx1, sy)
}

func tprfsHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tprfsMixRGB(a, b tprfsRGB, t float64) tprfsRGB {
	t = tprfsClamp01(t)
	return tprfsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tprfsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tprfsClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tprfsSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tprfsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tprfsToByte(v float64) uint8 {
	v = tprfsClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tprfsMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
