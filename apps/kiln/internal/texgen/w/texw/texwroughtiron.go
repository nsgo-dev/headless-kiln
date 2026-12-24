package texw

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
	twrirDefaultSize   = 512
	twrirMinSize       = 16
	twrirMaxSize       = 4096
	twrirDefaultRepeat = 2
	twrirMinRepeat     = 1
	twrirMaxRepeat     = 16
	twrirDefaultStyle  = "hammered"
	twrirDefaultTint   = "charcoal"
	twrirDefaultWear   = 0.35
	twrirDefaultSeed   = int64(42)
)

var twrirStyles = []string{"hammered", "scrollwork", "lattice"}
var twrirTints = []string{"charcoal", "gunmetal", "bronze", "verdigris", "rust"}

var TexwroughtironCommand = &clikit.Command{
	Name:    "texwroughtiron",
	Summary: "Synthesize seamless procedural hammered wrought-iron, ornamental scrollwork grille, and riveted forged metal PBR textures",
	Define:  twrirDefine,
}

type twrirRGB struct {
	r, g, b float64
}

type twrirPalette struct {
	base    twrirRGB
	dark    twrirRGB
	burnish twrirRGB
	rust    twrirRGB
	scale   twrirRGB
}

type twrirOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type twrirOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type twrirResult struct {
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

type twrirMaps struct {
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

type twrirSample struct {
	albedo    twrirRGB
	height    float64
	roughness float64
	cavity    float64
}

func twrirDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", twrirDefaultStyle, "wrought-iron surface `style` ("+strings.Join(twrirStyles, ", ")+")")
	size := clikit.SizeVar(fs, twrirDefaultSize, twrirMinSize, twrirMaxSize)
	fs.IntVar(&repeat, "repeat", twrirDefaultRepeat, fmt.Sprintf("pattern tile `repeats` per edge (%d..%d)", twrirMinRepeat, twrirMaxRepeat))
	fs.StringVar(&tint, "tint", twrirDefaultTint, "forged iron finish `tint` ("+strings.Join(twrirTints, ", ")+")")
	fs.Float64Var(&wear, "wear", twrirDefaultWear, "forge-scale oxidation, rust, and edge burnish `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", twrirDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wroughtiron takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex wroughtiron requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !twrirIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(twrirStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !twrirIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(twrirTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < twrirMinRepeat || repeat > twrirMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", twrirMinRepeat, twrirMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := twrirOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := twrirSynthesize(opts)
		paths := twrirResolvePaths(outPrefix)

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
			if err := twrirWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := twrirResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwroughtiron"},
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

func twrirIsValidStyle(s string) bool {
	for _, v := range twrirStyles {
		if s == v {
			return true
		}
	}
	return false
}

func twrirIsValidTint(t string) bool {
	for _, v := range twrirTints {
		if t == v {
			return true
		}
	}
	return false
}

func twrirLookupPalette(tint string) twrirPalette {
	switch tint {
	case "gunmetal":
		return twrirPalette{
			base:    twrirRGB{0.19, 0.21, 0.24},
			dark:    twrirRGB{0.08, 0.09, 0.11},
			burnish: twrirRGB{0.52, 0.56, 0.62},
			rust:    twrirRGB{0.39, 0.19, 0.10},
			scale:   twrirRGB{0.12, 0.13, 0.15},
		}
	case "bronze":
		return twrirPalette{
			base:    twrirRGB{0.23, 0.18, 0.13},
			dark:    twrirRGB{0.09, 0.07, 0.05},
			burnish: twrirRGB{0.56, 0.45, 0.30},
			rust:    twrirRGB{0.42, 0.22, 0.10},
			scale:   twrirRGB{0.14, 0.11, 0.09},
		}
	case "verdigris":
		return twrirPalette{
			base:    twrirRGB{0.16, 0.19, 0.18},
			dark:    twrirRGB{0.07, 0.09, 0.08},
			burnish: twrirRGB{0.44, 0.50, 0.48},
			rust:    twrirRGB{0.22, 0.40, 0.34},
			scale:   twrirRGB{0.10, 0.13, 0.12},
		}
	case "rust":
		return twrirPalette{
			base:    twrirRGB{0.22, 0.14, 0.11},
			dark:    twrirRGB{0.09, 0.06, 0.05},
			burnish: twrirRGB{0.46, 0.34, 0.27},
			rust:    twrirRGB{0.48, 0.20, 0.09},
			scale:   twrirRGB{0.16, 0.10, 0.08},
		}
	default: // charcoal
		return twrirPalette{
			base:    twrirRGB{0.15, 0.155, 0.165},
			dark:    twrirRGB{0.055, 0.058, 0.065},
			burnish: twrirRGB{0.46, 0.48, 0.51},
			rust:    twrirRGB{0.42, 0.18, 0.09},
			scale:   twrirRGB{0.10, 0.10, 0.11},
		}
	}
}

func twrirResolvePaths(outPrefix string) twrirOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return twrirOutputPaths{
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
	return twrirOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func twrirWritePNG(path string, img *image.NRGBA) error {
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

func twrirSynthesize(opts twrirOptions) twrirMaps {
	nw, nh := opts.Width, opts.Height
	total := nw * nh
	rect := image.Rect(0, 0, nw, nh)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := twrirLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)

	var sumLuma, sumRough float64

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			s := twrirEvalSurface(u, v, opts, pal, seed)

			idx := y*nw + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := twrirClamp01(s.albedo.r)
			gC := twrirClamp01(s.albedo.g)
			bC := twrirClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twrirToByte(rC),
				G: twrirToByte(gC),
				B: twrirToByte(bC),
				A: 255,
			})

			h8 := twrirToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := twrirClamp01(s.roughness)
			ro8 := twrirToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.6
	aoStrength := 1.35
	switch opts.Style {
	case "scrollwork":
		normalStrength = 4.4
		aoStrength = 1.65
	case "lattice":
		normalStrength = 4.2
		aoStrength = 1.55
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(nh)/256.0), 1.1)

	aoR1 := twrirMaxInt(1, min(nw, nh)/64)
	aoR2 := twrirMaxInt(2, min(nw, nh)/24)
	var sumAO float64

	for y := 0; y < nh; y++ {
		ym := (y - 1 + nh) % nh
		yp := (y + 1) % nh
		for x := 0; x < nw; x++ {
			xm := (x - 1 + nw) % nw
			xp := (x + 1) % nw
			idx := y*nw + x

			hTL := heights[ym*nw+xm]
			hT := heights[ym*nw+x]
			hTR := heights[ym*nw+xp]
			hL := heights[y*nw+xm]
			hC := heights[idx]
			hR := heights[y*nw+xp]
			hBL := heights[yp*nw+xm]
			hB := heights[yp*nw+x]
			hBR := heights[yp*nw+xp]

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
				R: twrirToByte(nx*0.5 + 0.5),
				G: twrirToByte(ny*0.5 + 0.5),
				B: twrirToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := twrirSampleAO(heights, nw, nh, x, y, hC, aoR1)*0.6 +
				twrirSampleAO(heights, nw, nh, x, y, hC, aoR2)*0.4
			aoVal := twrirClamp01(1.0 - occ*aoStrength - cavities[idx]*0.58)
			ao8 := twrirToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < nh; y++ {
		edgeDiff += math.Abs(albedoLuma[y*nw] - albedoLuma[y*nw+(nw-1)])
	}
	for x := 0; x < nw; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(nh-1)*nw+x])
	}
	edgeDiff /= float64(nw + nh)

	invTotal := 1.0 / float64(total)
	return twrirMaps{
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

func twrirSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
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

func twrirEvalSurface(u, v float64, opts twrirOptions, pal twrirPalette, seed uint64) twrirSample {
	switch opts.Style {
	case "scrollwork":
		return twrirEvalScrollwork(u, v, opts, pal, seed)
	case "lattice":
		return twrirEvalLattice(u, v, opts, pal, seed)
	default:
		return twrirEvalHammered(u, v, opts, pal, seed)
	}
}

// twrirEvalHammered models hand-forged blacksmith dark wrought-iron sheet with
// overlapping concave hammer-peen dimples, forge-scale patina, rust-speckled
// recesses, and burnished metallic ridges.
func twrirEvalHammered(u, v float64, opts twrirOptions, pal twrirPalette, seed uint64) twrirSample {
	cellsA := opts.Repeat * 5
	cellsB := opts.Repeat * 9

	f1A, f2A, randA := twrirVoronoi(u, v, cellsA, cellsA, 0.88, seed+101)
	f1B, f2B, randB := twrirVoronoi(u, v, cellsB, cellsB, 0.82, seed+211)

	// Concave hammer-peen bowls with raised forged rims along Voronoi ridges.
	bowlA := twrirClamp01(f1A * 1.38)
	dimpleA := bowlA * bowlA
	rimA := 1.0 - twrirSmoothstep(0.0, 0.17, f2A-f1A)

	bowlB := twrirClamp01(f1B * 1.42)
	dimpleB := bowlB * bowlB
	rimB := 1.0 - twrirSmoothstep(0.0, 0.20, f2B-f1B)

	forgeScale := twrirFBM(u, v, cellsA*2, cellsA*2, 4, seed+307)
	rustNoise := twrirFBM(u, v, cellsA, cellsA, 4, seed+409)
	microGrain := twrirFBM(u, v, cellsB*2, cellsB*2, 3, seed+521)

	dimpleH := dimpleA*0.68 + dimpleB*0.32
	rim := twrirClamp01(rimA*0.75 + rimB*0.35)

	height := twrirClamp01(0.22 + dimpleH*0.50 + rim*0.18 + (randA-0.5)*0.05 + (randB-0.5)*0.03 + (forgeScale-0.5)*0.07)

	// Dark forge-scale accumulates in concave dimple pockets; raised ridges catch burnished sheen.
	recess := twrirClamp01((1.0-dimpleH)*0.78 + (1.0-forgeScale)*0.22)
	burnishMask := twrirClamp01(rim*(0.45+0.55*opts.Wear) + twrirSmoothstep(0.68, 0.92, dimpleH)*0.22)

	// Rust speckles concentrate in dimple recesses and micro-pits scaled by -wear.
	rustField := recess*0.56 + rustNoise*0.52 + (1.0-microGrain)*0.18 - rim*0.35
	rustMask := twrirWearMask(rustField, opts.Wear)

	col := twrirMixRGB(pal.dark, pal.base, twrirClamp01(0.28+dimpleH*0.52+(randA-0.5)*0.16))
	col = twrirMixRGB(col, pal.scale, twrirClamp01(recess*0.48*(0.5+0.5*forgeScale)))
	col = twrirMixRGB(col, pal.burnish, burnishMask*0.62)
	col = twrirMixRGB(col, pal.rust, rustMask*0.78)

	rough := 0.42 + recess*0.26 + (1.0-forgeScale)*0.10 - burnishMask*0.22 + rustMask*0.34 + (microGrain-0.5)*0.05
	rough = twrirClamp01(rough)

	cavity := twrirClamp01(recess*0.55 + (1.0-forgeScale)*0.15)
	return twrirSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// twrirEvalScrollwork models an ornamental Victorian/Gothic wrought-iron balcony
// and estate gate grille with symmetrical S-scrolls, forged collar bands,
// vertical pickets, horizontal rails, and deep void shadows.
func twrirEvalScrollwork(u, v float64, opts twrirOptions, pal twrirPalette, seed uint64) twrirSample {
	rep := float64(opts.Repeat)
	gx := u * rep
	gy := v * rep
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Periodic bar distances inside each tile cell.
	// Primary vertical picket along cell boundary (fx=0/1) and slender central picket (fx=0.5).
	dPicketOuter := math.Min(fx, 1.0-fx)
	dPicketMid := math.Abs(fx - 0.5)
	// Horizontal top/bottom rails along cell boundary (fy=0/1) and mid transom rail (fy=0.5).
	dRailOuter := math.Min(fy, 1.0-fy)
	dRailMid := math.Abs(fy - 0.5)

	const (
		outerBarR  = 0.042
		midBarR    = 0.026
		scrollBarR = 0.023
	)

	hOuterPicket := twrirBarProfile(dPicketOuter, outerBarR)
	hMidPicket := twrirBarProfile(dPicketMid, midBarR) * 0.90
	hOuterRail := twrirBarProfile(dRailOuter, outerBarR*0.95) * 0.95
	hMidRail := twrirBarProfile(dRailMid, midBarR*0.92) * 0.86

	// Symmetrical S-scrolls inside each quadrant of the cell.
	// Fold coordinates into [0, 0.5] x [0, 0.5] so every bay holds mirrored Victorian C/S scrollwork.
	qx := fx
	if qx > 0.5 {
		qx = 1.0 - qx
	}
	qy := fy
	if qy > 0.5 {
		qy = 1.0 - qy
	}
	// Normalize quadrant to [0, 1]^2.
	lx := qx * 2.0
	ly := qy * 2.0

	// Upper and lower opposing scroll curls forming an S-scroll inside the bay.
	dScroll1 := twrirScrollArcDist(lx, ly, 0.52, 0.72, 0.28, 0.16, 1.0)
	dScroll2 := twrirScrollArcDist(lx, ly, 0.48, 0.28, 0.28, 0.16, -1.0)
	// Connecting S-spine diagonal curve between the two scroll centers.
	dSpine := twrirSegDist(lx, ly, 0.26, 0.72, 0.74, 0.28)
	// Decorative Gothic cusp lobe near the outer picket.
	dCusp := math.Abs(math.Hypot(lx-0.16, ly-0.50) - 0.19)
	if lx > 0.36 {
		dCusp = 1.0
	}

	dScroll := math.Min(math.Min(dScroll1, dScroll2), math.Min(dSpine, dCusp))
	// Convert quadrant-space distance back to cell-space scale (*0.5).
	hScroll := twrirBarProfile(dScroll*0.5, scrollBarR) * 0.84

	// Forged collar bands clamping the scrollwork to the pickets and mid-rails.
	collar1 := twrirBoxProfile(math.Abs(lx-0.50), math.Abs(ly-0.50), 0.11, 0.055)
	collar2 := twrirBoxProfile(dPicketOuter, math.Abs(fy-0.25), 0.058, 0.028)
	collar3 := twrirBoxProfile(dPicketOuter, math.Abs(fy-0.75), 0.058, 0.028)
	collar4 := twrirBoxProfile(dPicketMid, math.Abs(fy-0.50), 0.050, 0.050)
	hCollar := math.Max(math.Max(collar1, collar2), math.Max(collar3, collar4))

	// Combine iron elements cleanly.
	barH := math.Max(math.Max(hOuterPicket, hMidPicket), math.Max(hOuterRail, hMidRail))
	ironShape := math.Max(barH, hScroll)
	isCollar := hCollar > 0.05
	if isCollar {
		ironShape = math.Max(ironShape, hCollar*1.08)
	}

	ironMask := twrirSmoothstep(0.02, 0.18, ironShape)

	// Hammered iron micro-detail on the wrought bars.
	pNoise := opts.Repeat * 8
	hammerMicro := twrirFBM(u, v, pNoise, pNoise, 4, seed+601)
	rustNoise := twrirFBM(u, v, opts.Repeat*4, opts.Repeat*4, 4, seed+653)

	// Deep void background between grille bars.
	if ironMask <= 0.001 {
		voidCol := twrirRGB{0.015, 0.016, 0.018}
		return twrirSample{
			albedo:    voidCol,
			height:    0.02,
			roughness: 0.94,
			cavity:    0.96,
		}
	}

	// Raised wrought-iron height with forged collar step and hammer texture.
	ironH := 0.22 + ironShape*0.64 + (hammerMicro-0.5)*0.06
	if isCollar {
		ironH += 0.08 * hCollar
	}
	height := twrirLerp(0.02, twrirClamp01(ironH), ironMask)

	// Edge burnish on curved bar crowns and collar chamfers; rust in bar junctions.
	crest := twrirSmoothstep(0.55, 0.95, ironShape)
	jointCrevice := twrirClamp01((1.0 - crest) * ironMask)
	burnish := twrirClamp01(crest*(0.35+0.55*opts.Wear) + hCollar*0.25)
	rustField := jointCrevice*0.52 + rustNoise*0.52 - crest*0.28
	rustMask := twrirWearMask(rustField, opts.Wear)

	ironCol := twrirMixRGB(pal.dark, pal.base, twrirClamp01(0.25+crest*0.55+(hammerMicro-0.5)*0.18))
	ironCol = twrirMixRGB(ironCol, pal.burnish, burnish*0.55)
	ironCol = twrirMixRGB(ironCol, pal.rust, rustMask*0.76)

	voidCol := twrirRGB{0.015, 0.016, 0.018}
	col := twrirMixRGB(voidCol, ironCol, ironMask)

	ironRough := twrirClamp01(0.46 + jointCrevice*0.22 - burnish*0.22 + rustMask*0.34 + (hammerMicro-0.5)*0.06)
	rough := twrirLerp(0.94, ironRough, ironMask)
	cavity := twrirLerp(0.96, jointCrevice*0.35, ironMask)

	return twrirSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// twrirEvalLattice models medieval dungeon riveted cross-strapped iron
// portcullis/door strapping with raised square-head forged rivets, overlapping
// flat bars, and weathered rust wear.
func twrirEvalLattice(u, v float64, opts twrirOptions, pal twrirPalette, seed uint64) twrirSample {
	rep := float64(opts.Repeat)
	gx := u * rep
	gy := v * rep
	ix := int(math.Floor(gx)) % opts.Repeat
	iy := int(math.Floor(gy)) % opts.Repeat
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Two crossing straps per cell (at 0.0/1.0 and 0.5) so intersections form a tight portcullis grid.
	dStrapX0 := math.Min(fx, 1.0-fx)
	dStrapX1 := math.Abs(fx - 0.5)
	dStrapY0 := math.Min(fy, 1.0-fy)
	dStrapY1 := math.Abs(fy - 0.5)

	dVert := math.Min(dStrapX0, dStrapX1)
	dHoriz := math.Min(dStrapY0, dStrapY1)

	const strapHalfW = 0.095
	vertMask := 1.0 - twrirSmoothstep(strapHalfW-0.018, strapHalfW+0.006, dVert)
	horizMask := 1.0 - twrirSmoothstep(strapHalfW-0.018, strapHalfW+0.006, dHoriz)
	vertBevel := 1.0 - twrirSmoothstep(strapHalfW-0.026, strapHalfW-0.002, dVert)
	horizBevel := 1.0 - twrirSmoothstep(strapHalfW-0.026, strapHalfW-0.002, dHoriz)

	// Overlapping strap heights: vertical strap rides slightly over horizontal strap.
	plateNoise := twrirFBM(u, v, opts.Repeat*6, opts.Repeat*6, 4, seed+701)
	f1Plate, _, _ := twrirVoronoi(u, v, opts.Repeat*8, opts.Repeat*8, 0.85, seed+743)
	plateDimple := twrirClamp01(f1Plate * 1.35)
	plateH := 0.16 + plateDimple*plateDimple*0.10 + (plateNoise-0.5)*0.05

	horizH := plateH + horizMask*(0.24+horizBevel*0.07)
	vertH := plateH + vertMask*(0.31+vertBevel*0.08)
	baseH := math.Max(horizH, vertH)

	// Crevice collar along strap edges where moisture and rust collect.
	edgeGrooveV := twrirSmoothstep(strapHalfW-0.010, strapHalfW+0.005, dVert) * (1.0 - twrirSmoothstep(strapHalfW+0.005, strapHalfW+0.042, dVert))
	edgeGrooveH := twrirSmoothstep(strapHalfW-0.010, strapHalfW+0.005, dHoriz) * (1.0 - twrirSmoothstep(strapHalfW+0.005, strapHalfW+0.042, dHoriz))
	strapEdgeCrevice := twrirClamp01(math.Max(edgeGrooveV, edgeGrooveH))

	// Raised square-head forged rivets centered at every strap intersection (4 per cell).
	rivetH, rivetCollar, rivetChamfer := twrirEvalSquareRivet(dVert, dHoriz, 0.044)
	// Secondary smaller rivets midway along each strap span.
	dMidX := math.Min(math.Abs(fx-0.25), math.Abs(fx-0.75))
	dMidY := math.Min(math.Abs(fy-0.25), math.Abs(fy-0.75))
	rH2, rC2, rCh2 := twrirEvalSquareRivet(dVert, dMidY, 0.028)
	rH3, rC3, rCh3 := twrirEvalSquareRivet(dMidX, dHoriz, 0.028)
	if rH2 > rivetH {
		rivetH = rH2
		rivetChamfer = rCh2
	}
	if rH3 > rivetH {
		rivetH = rH3
		rivetChamfer = rCh3
	}
	rivetCollar = math.Max(rivetCollar, math.Max(rC2, rC3))

	strapMask := math.Max(vertMask, horizMask)
	rustNoise := twrirFBM(u, v, opts.Repeat*4, opts.Repeat*4, 4, seed+811)
	streakNoise := twrirFBM(u, v, opts.Repeat*6, twrirMaxInt(1, opts.Repeat*2), 3, seed+857)
	cellTone := twrirHash2(uint64(ix+17), uint64(iy+31), seed+881)

	height := twrirClamp01(baseH + rivetH*0.36 - rivetCollar*0.04 + (plateNoise-0.5)*0.04)

	// Backing plate is darker and sootier; flat straps are forged iron; rivet heads catch bright burnish.
	plateCol := twrirMixRGB(pal.dark, pal.scale, twrirClamp01(0.35+plateDimple*0.40+(plateNoise-0.5)*0.20))
	strapCol := twrirMixRGB(pal.dark, pal.base, twrirClamp01(0.38+cellTone*0.18+plateNoise*0.32))
	col := twrirMixRGB(plateCol, strapCol, strapMask)

	// Edge burnish on strap bevels and raised square rivet chamfers.
	strapBevelEdge := twrirClamp01((vertMask*(1.0-vertBevel) + horizMask*(1.0-horizBevel)) * 1.4)
	burnish := twrirClamp01(rivetChamfer*0.75 + rivetH*0.30 + strapBevelEdge*(0.30+0.45*opts.Wear))
	col = twrirMixRGB(col, pal.burnish, burnish*0.58)

	// Weathered rust concentrates in strap-edge seams, rivet collars, and vertical drip streaks.
	crevice := twrirClamp01(strapEdgeCrevice*0.85 + rivetCollar*0.80 + (1.0-strapMask)*0.30)
	rustField := crevice*0.55 + rustNoise*0.42 + streakNoise*0.26 - rivetH*0.38
	rustMask := twrirWearMask(rustField, opts.Wear)
	col = twrirMixRGB(col, pal.rust, rustMask*0.82)

	rough := 0.56 - strapMask*0.12 - burnish*0.24 + crevice*0.18 + rustMask*0.34 + (plateNoise-0.5)*0.06
	rough = twrirClamp01(rough)

	cavity := twrirClamp01(strapEdgeCrevice*0.65 + rivetCollar*0.70 + (1.0-strapMask)*0.28)
	return twrirSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func twrirEvalSquareRivet(dx, dy, halfSize float64) (height, collar, chamfer float64) {
	cheb := math.Max(dx, dy)
	if cheb < halfSize {
		// Faceted square-head forged pyramid with flat hammered crown.
		t := cheb / halfSize
		if t < 0.45 {
			height = 1.0 - 0.12*(t/0.45)
		} else {
			u := (t - 0.45) / 0.55
			height = 0.88 * (1.0 - u*u)
			chamfer = 1.0 - math.Abs(u-0.35)*2.2
			if chamfer < 0 {
				chamfer = 0
			}
		}
	}
	if cheb >= halfSize*0.88 && cheb < halfSize*1.65 {
		collar = 1.0 - twrirSmoothstep(halfSize*0.88, halfSize*1.65, cheb)
	}
	return height, collar, chamfer
}

func twrirBarProfile(dist, radius float64) float64 {
	if dist >= radius {
		return 0
	}
	t := dist / radius
	return math.Sqrt(math.Max(0, 1.0-t*t))
}

func twrirBoxProfile(dx, dy, hx, hy float64) float64 {
	qx := dx - hx
	qy := dy - hy
	d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0)
	if d >= 0.015 {
		return 0
	}
	return 1.0 - twrirSmoothstep(-0.018, 0.015, d)
}

func twrirScrollArcDist(x, y, cx, cy, rOuter, rInner, dir float64) float64 {
	dx := x - cx
	dy := y - cy
	r := math.Hypot(dx, dy)
	ang := math.Atan2(dy, dx)
	if dir < 0 {
		ang = -ang
	}
	// Map angle into [0, 2*Pi) for a 1.35-turn logarithmic-like forged spiral curl.
	if ang < 0 {
		ang += 2 * math.Pi
	}
	best := 1.0
	for turn := 0; turn < 2; turn++ {
		theta := ang + float64(turn)*2*math.Pi
		t := theta / (2.7 * math.Pi)
		if t < 0 || t > 1.0 {
			continue
		}
		targetR := twrirLerp(rOuter, rInner, t)
		d := math.Abs(r - targetR)
		if d < best {
			best = d
		}
	}
	return best
}

func twrirSegDist(px, py, ax, ay, bx, by float64) float64 {
	vx := bx - ax
	vy := by - ay
	wx := px - ax
	wy := py - ay
	l2 := vx*vx + vy*vy
	if l2 <= 1e-12 {
		return math.Hypot(wx, wy)
	}
	t := twrirClamp01((wx*vx + wy*vy) / l2)
	cx := ax + t*vx
	cy := ay + t*vy
	return math.Hypot(px-cx, py-cy)
}

func twrirWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := twrirLerp(0.96, 0.24, wear)
	return twrirSmoothstep(threshold-0.14, threshold+0.14, field) * twrirClamp01(0.35+0.65*wear)
}

func twrirVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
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
			jx := 0.5 + (twrirHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (twrirHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = twrirHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func twrirFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * twrirPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func twrirPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := twrirHash2(uint64(x0), uint64(y0), seed)
	n10 := twrirHash2(uint64(x1), uint64(y0), seed)
	n01 := twrirHash2(uint64(x0), uint64(y1), seed)
	n11 := twrirHash2(uint64(x1), uint64(y1), seed)

	nx0 := twrirLerp(n00, n10, sx)
	nx1 := twrirLerp(n01, n11, sx)
	return twrirLerp(nx0, nx1, sy)
}

func twrirHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twrirMixRGB(a, b twrirRGB, t float64) twrirRGB {
	t = twrirClamp01(t)
	return twrirRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func twrirLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twrirClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func twrirSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twrirClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func twrirToByte(v float64) uint8 {
	v = twrirClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func twrirMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
