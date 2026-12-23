package texch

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
	tchlfDefaultSize   = 512
	tchlfMinSize       = 16
	tchlfMaxSize       = 4096
	tchlfDefaultRepeat = 4
	tchlfMinRepeat     = 1
	tchlfMaxRepeat     = 16
	tchlfDefaultStyle  = "galvanized"
	tchlfDefaultTint   = "zinc"
	tchlfDefaultWear   = 0.30
	tchlfDefaultSeed   = int64(42)
	tchlfInvSqrt2      = 0.7071067811865475
)

var tchlfStyles = []string{"galvanized", "rusted", "vinyl"}
var tchlfTints = []string{"zinc", "steel", "green", "black", "rust"}

var TexchainlinkfenceCommand = &clikit.Command{
	Name:    "texchainlinkfence",
	Summary: "Synthesize seamless procedural galvanized diamond chain-link fence, rust-weathered perimeter mesh, and vinyl-coated security fence PBR textures",
	Define:  tchlfDefine,
}

type tchlfRGB struct {
	r, g, b float64
}

type tchlfPalette struct {
	metal    tchlfRGB
	dark     tchlfRGB
	specular tchlfRGB
	rust     tchlfRGB
	vinyl    tchlfRGB
	patina   tchlfRGB
}

type tchlfOptions struct {
	Size   int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tchlfOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tchlfResult struct {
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

type tchlfMaps struct {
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

type tchlfSample struct {
	albedo    tchlfRGB
	height    float64
	roughness float64
	cavity    float64
}

type tchlfWireGeom struct {
	wireMask   float64
	height     float64
	crown      float64
	knuckle    float64
	underShade float64
	axisCoord  float64
	strandID   float64
}

func tchlfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tchlfDefaultStyle, "chain-link wire mesh `style` ("+strings.Join(tchlfStyles, ", ")+")")
	fs.IntVar(&size, "size", tchlfDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tchlfMinSize, tchlfMaxSize))
	fs.IntVar(&repeat, "repeat", tchlfDefaultRepeat, fmt.Sprintf("diamond mesh tile `repeats` per edge (%d..%d)", tchlfMinRepeat, tchlfMaxRepeat))
	fs.StringVar(&tint, "tint", tchlfDefaultTint, "wire coating or metal finish `tint` ("+strings.Join(tchlfTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tchlfDefaultWear, "oxidation, rust, and vinyl chipping `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tchlfDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex chainlinkfence takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex chainlinkfence requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tchlfIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tchlfStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tchlfIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tchlfTints, ", "), tint)
		}

		if size < tchlfMinSize || size > tchlfMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tchlfMinSize, tchlfMaxSize, size)
		}
		if repeat < tchlfMinRepeat || repeat > tchlfMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tchlfMinRepeat, tchlfMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tchlfOptions{
			Size:   size,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tchlfSynthesize(opts)
		paths := tchlfResolvePaths(outPrefix)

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
			if err := tchlfWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tchlfResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texchainlinkfence"},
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

func tchlfIsValidStyle(s string) bool {
	for _, v := range tchlfStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tchlfIsValidTint(t string) bool {
	for _, v := range tchlfTints {
		if t == v {
			return true
		}
	}
	return false
}

func tchlfLookupPalette(tint string) tchlfPalette {
	switch tint {
	case "steel":
		return tchlfPalette{
			metal:    tchlfRGB{0.48, 0.51, 0.55},
			dark:     tchlfRGB{0.21, 0.23, 0.26},
			specular: tchlfRGB{0.76, 0.79, 0.84},
			rust:     tchlfRGB{0.46, 0.20, 0.09},
			vinyl:    tchlfRGB{0.16, 0.21, 0.24},
			patina:   tchlfRGB{0.58, 0.60, 0.62},
		}
	case "green":
		return tchlfPalette{
			metal:    tchlfRGB{0.52, 0.56, 0.54},
			dark:     tchlfRGB{0.18, 0.22, 0.19},
			specular: tchlfRGB{0.74, 0.78, 0.76},
			rust:     tchlfRGB{0.45, 0.21, 0.09},
			vinyl:    tchlfRGB{0.08, 0.24, 0.14},
			patina:   tchlfRGB{0.48, 0.54, 0.50},
		}
	case "black":
		return tchlfPalette{
			metal:    tchlfRGB{0.28, 0.30, 0.33},
			dark:     tchlfRGB{0.09, 0.10, 0.11},
			specular: tchlfRGB{0.58, 0.60, 0.64},
			rust:     tchlfRGB{0.44, 0.19, 0.09},
			vinyl:    tchlfRGB{0.08, 0.09, 0.10},
			patina:   tchlfRGB{0.34, 0.36, 0.38},
		}
	case "rust":
		return tchlfPalette{
			metal:    tchlfRGB{0.40, 0.33, 0.28},
			dark:     tchlfRGB{0.17, 0.12, 0.09},
			specular: tchlfRGB{0.64, 0.54, 0.45},
			rust:     tchlfRGB{0.52, 0.21, 0.08},
			vinyl:    tchlfRGB{0.24, 0.17, 0.12},
			patina:   tchlfRGB{0.42, 0.29, 0.19},
		}
	default: // zinc
		return tchlfPalette{
			metal:    tchlfRGB{0.60, 0.63, 0.66},
			dark:     tchlfRGB{0.28, 0.30, 0.33},
			specular: tchlfRGB{0.84, 0.87, 0.90},
			rust:     tchlfRGB{0.47, 0.21, 0.09},
			vinyl:    tchlfRGB{0.09, 0.25, 0.15},
			patina:   tchlfRGB{0.71, 0.73, 0.74},
		}
	}
}

func tchlfResolvePaths(outPrefix string) tchlfOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tchlfOutputPaths{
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
	return tchlfOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tchlfWritePNG(path string, img *image.NRGBA) error {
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

func tchlfSynthesize(opts tchlfOptions) tchlfMaps {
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

	pal := tchlfLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invN := 1.0 / float64(n)

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			s := tchlfEvalSurface(u, v, opts, pal, seed)

			idx := y*n + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tchlfClamp01(s.albedo.r)
			gC := tchlfClamp01(s.albedo.g)
			bC := tchlfClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tchlfToByte(rC),
				G: tchlfToByte(gC),
				B: tchlfToByte(bC),
				A: 255,
			})

			h8 := tchlfToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tchlfClamp01(s.roughness)
			ro8 := tchlfToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 4.0
	aoStrength := 1.55
	switch opts.Style {
	case "rusted":
		normalStrength = 4.5
		aoStrength = 1.65
	case "vinyl":
		normalStrength = 3.7
		aoStrength = 1.50
	}

	gradScale := normalStrength * (float64(n) / 256.0)
	if gradScale < 1.1 {
		gradScale = 1.1
	}

	aoR1 := tchlfMaxInt(1, n/64)
	aoR2 := tchlfMaxInt(2, n/24)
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
				R: tchlfToByte(nx*0.5 + 0.5),
				G: tchlfToByte(ny*0.5 + 0.5),
				B: tchlfToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tchlfSampleAO(heights, n, x, y, hC, aoR1)*0.6 +
				tchlfSampleAO(heights, n, x, y, hC, aoR2)*0.4
			aoVal := tchlfClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tchlfToByte(aoVal)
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
	return tchlfMaps{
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

func tchlfSampleAO(heights []float64, n, x, y int, centerH float64, r int) float64 {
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

func tchlfEvalSurface(u, v float64, opts tchlfOptions, pal tchlfPalette, seed uint64) tchlfSample {
	switch opts.Style {
	case "rusted":
		return tchlfEvalRusted(u, v, opts, pal, seed)
	case "vinyl":
		return tchlfEvalVinyl(u, v, opts, pal, seed)
	default:
		return tchlfEvalGalvanized(u, v, opts, pal, seed)
	}
}

// tchlfEvalMeshGeom evaluates the seamless interlocking diamond chain-link wire
// lattice at (u, v). Two diagonal wire families cross at (0,0) and (0.5,0.5)
// per tile cell with alternating over/under helical elevation and knuckle thickening.
func tchlfEvalMeshGeom(u, v float64, repeat int, wireR, knuckleBoost float64) tchlfWireGeom {
	rep := float64(repeat)
	gx := u * rep
	gy := v * rep
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Orthogonal distances to the +45 deg (A) and -45 deg (B) diagonal wire families.
	sA := tchlfWrapSigned(fx - fy)
	sB := tchlfWrapSigned(fx + fy)
	dA := math.Abs(sA) * tchlfInvSqrt2
	dB := math.Abs(sB) * tchlfInvSqrt2

	// Distance to the two interlocking diamond vertices at (0,0) and (0.5,0.5).
	dv0 := math.Hypot(tchlfWrapSigned(fx), tchlfWrapSigned(fy))
	dv1 := math.Hypot(tchlfWrapSigned(fx-0.5), tchlfWrapSigned(fy-0.5))
	dVertex := math.Min(dv0, dv1)
	knuckle := 1.0 - tchlfSmoothstep(wireR*0.65, wireR*2.4, dVertex)

	rEff := wireR * (1.0 + knuckleBoost*knuckle)
	profA := tchlfWireProfile(dA, rEff)
	profB := tchlfWireProfile(dB, rEff)

	// Periodic over/under weave: +1 at (0,0) where A passes over B, -1 at (0.5,0.5) where B passes over A.
	weave := math.Cos(2.0 * math.Pi * fx)

	var hA, hB float64
	if profA > 0 {
		hA = 0.36 + profA*0.38 + weave*0.14 + knuckle*0.05
	}
	if profB > 0 {
		hB = 0.36 + profB*0.38 - weave*0.14 + knuckle*0.05
	}

	var topH, crown, axisCoord, strandID, underShade float64
	if hA >= hB {
		topH = hA
		crown = profA
		axisCoord = fx + fy
		strandID = 0.0
		if profB > 0 {
			// Contact crevice where strand B passes beneath strand A.
			underShade = tchlfClamp01((1.0 - profA) * profB * 1.4)
		}
	} else {
		topH = hB
		crown = profB
		axisCoord = fx - fy
		strandID = 1.0
		if profA > 0 {
			underShade = tchlfClamp01((1.0 - profB) * profA * 1.4)
		}
	}

	wireMask := tchlfSmoothstep(0.02, 0.20, math.Max(profA, profB))
	// Also darken the underside when the winning strand dips underneath at a vertex.
	dipShade := 0.0
	if strandID == 0.0 && weave < 0 {
		dipShade = -weave * knuckle * 0.45
	} else if strandID == 1.0 && weave > 0 {
		dipShade = weave * knuckle * 0.45
	}

	return tchlfWireGeom{
		wireMask:   wireMask,
		height:     tchlfClamp01(topH),
		crown:      crown,
		knuckle:    knuckle,
		underShade: tchlfClamp01(underShade + dipShade),
		axisCoord:  axisCoord,
		strandID:   strandID,
	}
}

// tchlfEvalGalvanized models hot-dip galvanized zinc diamond chain-link fence wire
// with crystalline zinc spangle facets, bright drawn-steel specular crowns, chalky
// zinc-oxide patina in interlock knuckles, and wear-driven surface oxidation.
func tchlfEvalGalvanized(u, v float64, opts tchlfOptions, pal tchlfPalette, seed uint64) tchlfSample {
	g := tchlfEvalMeshGeom(u, v, opts.Repeat, 0.080, 0.16)
	voidCol := tchlfRGB{0.016, 0.018, 0.020}

	if g.wireMask <= 0.001 {
		return tchlfSample{
			albedo:    voidCol,
			height:    0.01,
			roughness: 0.94,
			cavity:    0.96,
		}
	}

	// Crystalline hot-dip zinc spangle via periodic Voronoi cells.
	spangleFreq := opts.Repeat * 7
	_, _, spangleID := tchlfVoronoi(u, v, spangleFreq, spangleFreq, 0.85, seed+101)
	microGrain := tchlfFBM(u, v, opts.Repeat*10, opts.Repeat*10, 3, seed+211)
	weatherNoise := tchlfFBM(u, v, opts.Repeat*3, opts.Repeat*3, 4, seed+307)

	// Longitudinal wire-drawing striations along each helical strand.
	drawLine := 0.5 + 0.5*math.Sin(g.axisCoord*2.0*math.Pi*12.0+microGrain*2.5)

	// Zinc spangle gives faceted crystalline reflectance differences across the wire.
	spangleTint := (spangleID - 0.5) * 0.24
	crest := tchlfSmoothstep(0.45, 0.96, g.crown)

	wireCol := tchlfMixRGB(pal.dark, pal.metal, tchlfClamp01(0.32+g.crown*0.52+spangleTint+(microGrain-0.5)*0.10))
	wireCol = tchlfMixRGB(wireCol, pal.specular, tchlfClamp01(crest*(0.42+0.20*spangleID)+drawLine*0.08))

	// Chalky white zinc-oxide patina collects around interlock knuckles.
	patinaField := g.knuckle*0.55 + g.underShade*0.35 + weatherNoise*0.35
	patinaMask := tchlfWearMask(patinaField, tchlfClamp01(0.20+opts.Wear*0.75))
	wireCol = tchlfMixRGB(wireCol, pal.patina, patinaMask*0.48)

	// Light rust breakthrough at high wear inside knuckles and pitted spots.
	rustField := g.underShade*0.58 + g.knuckle*0.30 + weatherNoise*0.45 - crest*0.35
	rustMask := tchlfWearMask(rustField, opts.Wear*0.82)
	wireCol = tchlfMixRGB(wireCol, pal.rust, rustMask*0.74)

	wireH := tchlfClamp01(g.height + (microGrain-0.5)*0.03 + (spangleID-0.5)*0.015 + rustMask*0.025)
	height := tchlfLerp(0.01, wireH, g.wireMask)
	col := tchlfMixRGB(voidCol, wireCol, g.wireMask)

	wireRough := tchlfClamp01(0.28 + (1.0-crest)*0.18 + (spangleID-0.5)*0.12 + patinaMask*0.24 + rustMask*0.38 + (microGrain-0.5)*0.06)
	rough := tchlfLerp(0.94, wireRough, g.wireMask)
	cavity := tchlfLerp(0.96, tchlfClamp01(g.underShade*0.65+(1.0-g.crown)*0.25), g.wireMask)

	return tchlfSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tchlfEvalRusted models rust-weathered industrial perimeter wire mesh with
// blistered iron-oxide corrosion, pitted gauge variation, vertical drip staining,
// and rough oxidized scale concentrated at wire interlocks.
func tchlfEvalRusted(u, v float64, opts tchlfOptions, pal tchlfPalette, seed uint64) tchlfSample {
	crustNoise := tchlfFBM(u, v, opts.Repeat*6, opts.Repeat*6, 4, seed+409)
	pitF1, _, _ := tchlfVoronoi(u, v, opts.Repeat*9, opts.Repeat*9, 0.85, seed+521)
	dripNoise := tchlfFBM(u, v, opts.Repeat*6, tchlfMaxInt(1, opts.Repeat*2), 3, seed+601)

	// Corrosion thickens rust blisters and slightly pits bare metal segments.
	radiusMod := 0.084 + (crustNoise-0.5)*0.016*(0.45+0.55*opts.Wear)
	g := tchlfEvalMeshGeom(u, v, opts.Repeat, radiusMod, 0.22)
	voidCol := tchlfRGB{0.018, 0.015, 0.014}

	if g.wireMask <= 0.001 {
		return tchlfSample{
			albedo:    voidCol,
			height:    0.01,
			roughness: 0.95,
			cavity:    0.96,
		}
	}

	crest := tchlfSmoothstep(0.42, 0.94, g.crown)
	pitDepth := tchlfClamp01(1.0 - pitF1*1.45)

	// Even at low wear, rusted style has substantial oxidation; high wear blankets the mesh.
	effWear := tchlfClamp01(0.42 + opts.Wear*0.58)
	rustField := 0.26 + g.knuckle*0.36 + g.underShade*0.34 + crustNoise*0.42 + dripNoise*0.24 - crest*0.22
	rustMask := tchlfWearMask(rustField, effWear)

	// Two-tone iron oxide: deep dark brown scale + bright orange-ochre flaky rust.
	darkRust := tchlfRGB{pal.rust.r * 0.48, pal.rust.g * 0.45, pal.rust.b * 0.42}
	brightRust := tchlfRGB{tchlfClamp01(pal.rust.r * 1.28), tchlfClamp01(pal.rust.g * 1.25), tchlfClamp01(pal.rust.b * 1.05)}
	rustTone := tchlfMixRGB(darkRust, brightRust, tchlfClamp01(crustNoise*0.65+dripNoise*0.35-g.underShade*0.30))

	steelCol := tchlfMixRGB(pal.dark, pal.metal, tchlfClamp01(0.24+crest*0.52+(crustNoise-0.5)*0.16))
	steelCol = tchlfMixRGB(steelCol, pal.specular, crest*(1.0-rustMask)*0.36)

	wireCol := tchlfMixRGB(steelCol, rustTone, tchlfClamp01(rustMask*0.92))
	// Dark corrosion pits along flaking scale edges.
	wireCol = tchlfMixRGB(wireCol, darkRust, pitDepth*rustMask*0.35)

	wireH := tchlfClamp01(g.height + rustMask*(crustNoise-0.35)*0.08 - pitDepth*0.045)
	height := tchlfLerp(0.01, wireH, g.wireMask)
	col := tchlfMixRGB(voidCol, wireCol, g.wireMask)

	wireRough := tchlfClamp01(0.46 + (1.0-crest)*0.16 + rustMask*0.36 + pitDepth*0.10 + (crustNoise-0.5)*0.06)
	rough := tchlfLerp(0.95, wireRough, g.wireMask)
	cavity := tchlfLerp(0.96, tchlfClamp01(g.underShade*0.68+pitDepth*0.28+(1.0-g.crown)*0.24), g.wireMask)

	return tchlfSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tchlfEvalVinyl models vinyl/PVC-coated tactical dark-green security fence wire
// with a thicker extruded polymer sleeve, satin dielectric sheen, and wear-driven
// chipped/peeling coating exposing the underlying galvanized steel wire core.
func tchlfEvalVinyl(u, v float64, opts tchlfOptions, pal tchlfPalette, seed uint64) tchlfSample {
	g := tchlfEvalMeshGeom(u, v, opts.Repeat, 0.092, 0.14)
	voidCol := tchlfRGB{0.014, 0.017, 0.015}

	if g.wireMask <= 0.001 {
		return tchlfSample{
			albedo:    voidCol,
			height:    0.01,
			roughness: 0.94,
			cavity:    0.96,
		}
	}

	polymerNoise := tchlfFBM(u, v, opts.Repeat*6, opts.Repeat*6, 3, seed+701)
	chipNoise := tchlfFBM(u, v, opts.Repeat*5, opts.Repeat*5, 4, seed+811)
	scuffNoise := tchlfFBM(u, v, opts.Repeat*10, opts.Repeat*10, 3, seed+907)

	// Smooth extrusion sheen along the PVC sleeve.
	extrudeLine := 0.5 + 0.5*math.Sin(g.axisCoord*2.0*math.Pi*8.0+polymerNoise*1.5)
	crest := tchlfSmoothstep(0.40, 0.96, g.crown)

	// Vinyl sleeve color: deep tactical dark-green by default, modulated by tint.
	vinylDark := tchlfRGB{pal.vinyl.r * 0.45, pal.vinyl.g * 0.48, pal.vinyl.b * 0.46}
	vinylHi := tchlfRGB{
		tchlfClamp01(pal.vinyl.r*1.45 + 0.06),
		tchlfClamp01(pal.vinyl.g*1.45 + 0.08),
		tchlfClamp01(pal.vinyl.b*1.45 + 0.06),
	}
	vinylCol := tchlfMixRGB(vinylDark, pal.vinyl, tchlfClamp01(0.32+g.crown*0.56+(polymerNoise-0.5)*0.12))
	vinylCol = tchlfMixRGB(vinylCol, vinylHi, crest*0.32+extrudeLine*0.05)

	// Wear chips and peels the PVC sleeve at high-friction knuckles and crowns, exposing the steel core.
	chipField := g.knuckle*0.48 + crest*0.26 + chipNoise*0.50 + (scuffNoise-0.5)*0.16
	chipMask := tchlfWearMask(chipField, opts.Wear)
	// Crisp peeling edge step where vinyl breaks away down to the slightly recessed steel core.
	exposedCore := tchlfSmoothstep(0.32, 0.62, chipMask)
	peelRim := tchlfClamp01(chipMask * (1.0 - exposedCore) * 2.2)

	coreCol := tchlfMixRGB(pal.metal, pal.specular, crest*0.45)
	// Exposed steel core can also pick up slight rust at higher wear.
	coreRust := tchlfWearMask(g.knuckle*0.40+chipNoise*0.55, opts.Wear*0.75)
	coreCol = tchlfMixRGB(coreCol, pal.rust, coreRust*0.65)

	wireCol := tchlfMixRGB(vinylCol, coreCol, exposedCore)
	// Pale stress-whitened PVC along the chipped edge.
	stressWhite := tchlfRGB{
		tchlfClamp01(pal.vinyl.r + 0.16),
		tchlfClamp01(pal.vinyl.g + 0.18),
		tchlfClamp01(pal.vinyl.b + 0.16),
	}
	wireCol = tchlfMixRGB(wireCol, stressWhite, peelRim*0.45)

	// Exposed steel core sits slightly recessed beneath the PVC jacket thickness.
	wireH := tchlfClamp01(g.height - exposedCore*0.065 + peelRim*0.02 + (polymerNoise-0.5)*0.018)
	height := tchlfLerp(0.01, wireH, g.wireMask)
	col := tchlfMixRGB(voidCol, wireCol, g.wireMask)

	vinylRough := 0.34 + (1.0-crest)*0.14 + (scuffNoise-0.5)*0.08 + opts.Wear*0.10
	coreRough := 0.28 + coreRust*0.42
	wireRough := tchlfClamp01(tchlfLerp(vinylRough, coreRough, exposedCore) + peelRim*0.14)
	rough := tchlfLerp(0.94, wireRough, g.wireMask)
	cavity := tchlfLerp(0.96, tchlfClamp01(g.underShade*0.60+exposedCore*0.14+(1.0-g.crown)*0.22), g.wireMask)

	return tchlfSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tchlfWireProfile(dist, radius float64) float64 {
	if dist >= radius || radius <= 1e-9 {
		return 0
	}
	t := dist / radius
	return math.Sqrt(math.Max(0, 1.0-t*t))
}

func tchlfWrapSigned(x float64) float64 {
	return x - math.Round(x)
}

func tchlfWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tchlfLerp(0.96, 0.24, wear)
	return tchlfSmoothstep(threshold-0.14, threshold+0.14, field) * tchlfClamp01(0.35+0.65*wear)
}

func tchlfVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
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
			jx := 0.5 + (tchlfHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tchlfHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tchlfHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tchlfFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tchlfPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tchlfPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := tchlfHash2(uint64(x0), uint64(y0), seed)
	n10 := tchlfHash2(uint64(x1), uint64(y0), seed)
	n01 := tchlfHash2(uint64(x0), uint64(y1), seed)
	n11 := tchlfHash2(uint64(x1), uint64(y1), seed)

	nx0 := tchlfLerp(n00, n10, sx)
	nx1 := tchlfLerp(n01, n11, sx)
	return tchlfLerp(nx0, nx1, sy)
}

func tchlfHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tchlfMixRGB(a, b tchlfRGB, t float64) tchlfRGB {
	t = tchlfClamp01(t)
	return tchlfRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tchlfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchlfClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tchlfSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tchlfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tchlfToByte(v float64) uint8 {
	v = tchlfClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tchlfMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
