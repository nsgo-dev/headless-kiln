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
	"strconv"
	"strings"
)

const (
	tchlkDefaultSize   = 512
	tchlkMinSize       = 16
	tchlkMaxSize       = 4096
	tchlkDefaultRepeat = 8
	tchlkMinRepeat     = 2
	tchlkMaxRepeat     = 32
	tchlkDefaultStyle  = "diamond"
	tchlkDefaultTint   = "galvanized"
	tchlkDefaultWear   = 0.30
	tchlkDefaultSeed   = int64(42)
)

var tchlkStyles = []string{"diamond", "welded", "chicken"}
var tchlkTints = []string{"galvanized", "black", "green", "rust", "brass"}

var TexchainlinkCommand = &clikit.Command{
	Name:    "texchainlink",
	Summary: "Synthesize seamless procedural galvanized diamond chain-link fence, welded wire cage grid, and hexagonal chicken-wire PBR maps",
	Define:  tchlkDefine,
}

type tchlkOptions struct {
	Size   int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tchlkPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tchlkResult struct {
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
	WireCoverage     float64 `json:"wireCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tchlkRGB struct {
	r, g, b float64
}

type tchlkVec3 struct {
	x, y, z float64
}

type tchlkMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	WireCoverage     float64
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tchlkWireHit struct {
	hit        bool
	coverage   float64 // 0..1 anti-aliased wire mask
	height     float64 // 0..1 wire relief height
	normal     tchlkVec3
	joint      float64 // 0..1 proximity to knuckle/weld/twist joint
	crevice    float64 // 0..1 crevice darkening (under-crossing / twist valley)
	along      float64 // 0..1 coordinate along wire for longitudinal micro-streaks
	heatTint   float64 // 0..1 weld heat discoloration (welded style)
	strandSign float64 // -1..1 wire identity for subtle tonal variation
}

func tchlkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&style, "style", tchlkDefaultStyle, "wire-mesh fencing `style` ("+strings.Join(tchlkStyles, ", ")+"), or a diamond chain-link fence: galvanized (zinc-spangled wire), rusted (corroded perimeter mesh) or vinyl (polymer-coated wire)")
	fs.IntVar(&size, "size", tchlkDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tchlkMinSize, tchlkMaxSize))
	fs.IntVar(&repeat, "repeat", tchlkDefaultRepeat, fmt.Sprintf("mesh cell `repeats` per tile (%d..%d; with galvanized, rusted or vinyl %d by default and %d..%d)", tchlkMinRepeat, tchlkMaxRepeat, tchlfDefaultRepeat, tchlfMinRepeat, tchlfMaxRepeat))
	fs.StringVar(&tint, "tint", tchlkDefaultTint, "wire finish `tint` ("+strings.Join(tchlkTints, ", ")+", or #RRGGBB hex; with galvanized, rusted or vinyl "+strings.Join(tchlfTints, ", ")+", default "+tchlfDefaultTint+")")
	fs.Float64Var(&wear, "wear", tchlkDefaultWear, "rust, oxidation, zinc flaking, and grime `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tchlkDefaultSeed, "deterministic integer `seed` for zinc spangle, rust, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex chainlink takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex chainlink requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if tchlfIsValidStyle(style) {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tchlfRun(a, set, outPrefix, style, size, repeat, tint, wear, seed, asJSON)
		}
		if !tchlkIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(append(append([]string{}, tchlkStyles...), tchlfStyles...), ", "), style)
		}

		tint = strings.TrimSpace(tint)
		normTint, _, err := tchlkParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		if size < tchlkMinSize || size > tchlkMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tchlkMinSize, tchlkMaxSize, size)
		}
		if repeat < tchlkMinRepeat || repeat > tchlkMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tchlkMinRepeat, tchlkMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tchlkOptions{
			Size:   size,
			Style:  style,
			Repeat: repeat,
			Tint:   normTint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tchlkSynthesize(opts)
		paths := tchlkResolvePaths(outPrefix)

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
			if err := tchlkWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tchlkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texchainlink"},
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
			WireCoverage:     maps.WireCoverage,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, wire=%.3f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.WireCoverage, maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tchlkIsValidStyle(s string) bool {
	for _, v := range tchlkStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tchlkParseTint(s string) (string, tchlkRGB, error) {
	lower := strings.ToLower(strings.TrimSpace(s))
	switch lower {
	case "galvanized":
		return lower, tchlkRGB{0.64, 0.67, 0.70}, nil
	case "black":
		return lower, tchlkRGB{0.14, 0.15, 0.16}, nil
	case "green":
		return lower, tchlkRGB{0.14, 0.30, 0.19}, nil
	case "rust":
		return lower, tchlkRGB{0.46, 0.23, 0.12}, nil
	case "brass":
		return lower, tchlkRGB{0.66, 0.54, 0.27}, nil
	}
	if strings.HasPrefix(lower, "#") && len(lower) == 7 {
		rv, errR := strconv.ParseUint(lower[1:3], 16, 8)
		gv, errG := strconv.ParseUint(lower[3:5], 16, 8)
		bv, errB := strconv.ParseUint(lower[5:7], 16, 8)
		if errR == nil && errG == nil && errB == nil {
			return strings.ToUpper(lower), tchlkRGB{
				r: float64(rv) / 255.0,
				g: float64(gv) / 255.0,
				b: float64(bv) / 255.0,
			}, nil
		}
	}
	return "", tchlkRGB{}, fmt.Errorf("expected one of %s or #RRGGBB hex, got %q", strings.Join(tchlkTints, ", "), s)
}

func tchlkResolvePaths(outPrefix string) tchlkPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tchlkPaths{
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
	return tchlkPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tchlkSynthesize(opts tchlkOptions) tchlkMaps {
	size := opts.Size
	nPixels := size * size

	albedoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	normalImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	roughImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	aoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	heightImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	heightBuf := make([]float64, nPixels)
	normBuf := make([]tchlkVec3, nPixels)
	covBuf := make([]float64, nPixels)

	_, baseTint, _ := tchlkParseTint(opts.Tint)
	voidColor := tchlkRGB{0.025, 0.028, 0.033}
	rustDark := tchlkRGB{0.26, 0.11, 0.05}
	rustLight := tchlkRGB{0.56, 0.25, 0.10}
	grimeCol := tchlkRGB{0.11, 0.11, 0.10}
	heatBlue := tchlkRGB{0.28, 0.34, 0.48}
	heatStraw := tchlkRGB{0.54, 0.42, 0.24}

	// Pixel footprint in cell space for crisp anti-aliased wire edges.
	pxCell := float64(opts.Repeat) / float64(size)
	aaWidth := math.Max(pxCell*1.15, 0.004)

	var sumLuma, sumRough, sumAO, sumCov float64

	for y := 0; y < size; y++ {
		v := (float64(y) + 0.5) / float64(size)
		for x := 0; x < size; x++ {
			u := (float64(x) + 0.5) / float64(size)
			idx := y*size + x

			var hit tchlkWireHit
			switch opts.Style {
			case "welded":
				hit = tchlkEvalWelded(u, v, opts.Repeat, aaWidth)
			case "chicken":
				hit = tchlkEvalChicken(u, v, opts.Repeat, aaWidth)
			default:
				hit = tchlkEvalDiamond(u, v, opts.Repeat, aaWidth)
			}

			// Seamless periodic surface micro-fields.
			spanglePeriod := opts.Repeat * 6
			if spanglePeriod < 16 {
				spanglePeriod = 16
			}
			spangleCell, spangleEdge := tchlkTileVoronoi(u, v, spanglePeriod, opts.Seed+101)
			macroRust := tchlkTileFBM(u, v, opts.Repeat*2, 4, opts.Seed+211)
			microNoise := tchlkTileFBM(u, v, opts.Repeat*8, 3, opts.Seed+307)
			streakNoise := tchlkTileNoise(u*float64(opts.Repeat*4)+hit.along*3.0, v*float64(opts.Repeat*4), opts.Repeat*4, opts.Seed+419)

			// Base wire metal color & finish.
			wireCol := baseTint
			baseRough := 0.30
			microBump := 0.0

			switch opts.Style {
			case "diamond":
				// Galvanized zinc crystal spangle shimmer.
				crystalGain := 0.86 + 0.28*spangleCell
				wireCol = tchlkScaleRGB(wireCol, crystalGain)
				wireCol = tchlkLerpRGB(wireCol, tchlkScaleRGB(wireCol, 0.90), (1.0-spangleEdge)*0.25)
				// Subtle strand-to-strand tonal offset.
				wireCol = tchlkScaleRGB(wireCol, 1.0+hit.strandSign*0.04)
				baseRough = 0.26 + 0.14*(1.0-spangleCell) + 0.06*(microNoise-0.5)
				microBump = (spangleCell-0.5)*0.035 + (microNoise-0.5)*0.025

			case "welded":
				// Crisp industrial drawn wire with weld heat tint near intersections.
				drawGain := 0.93 + 0.14*streakNoise
				wireCol = tchlkScaleRGB(wireCol, drawGain)
				if opts.Tint == "black" || opts.Tint == "green" {
					// Powder-coated industrial cage: slightly satin finish.
					baseRough = 0.34 + 0.08*(microNoise-0.5)
				} else {
					baseRough = 0.24 + 0.10*(1.0-spangleCell) + 0.05*(microNoise-0.5)
				}
				if hit.heatTint > 0.01 {
					htCol := tchlkLerpRGB(heatStraw, heatBlue, tchlkClamp01(hit.heatTint*1.4))
					wireCol = tchlkLerpRGB(wireCol, htCol, hit.heatTint*0.42)
					baseRough += hit.heatTint * 0.12
				}
				microBump = (streakNoise-0.5)*0.022 + (microNoise-0.5)*0.020

			case "chicken":
				// Thin zinc poultry wire: brighter metallic sheen with weathered patina.
				zincGain := 0.90 + 0.22*spangleCell + 0.08*(streakNoise-0.5)
				wireCol = tchlkScaleRGB(wireCol, zincGain)
				wireCol = tchlkScaleRGB(wireCol, 1.0+hit.strandSign*0.035)
				baseRough = 0.28 + 0.12*(1.0-spangleCell) + 0.07*(microNoise-0.5)
				microBump = (microNoise-0.5)*0.030 + (spangleCell-0.5)*0.020
			}

			// Rust, flaking, and grime driven by -wear and concentrated at joints/crevices.
			jointBias := hit.joint*0.58 + hit.crevice*0.28
			rustSignal := macroRust*0.65 + microNoise*0.35 + jointBias
			rustThresh := 1.08 - opts.Wear*0.88
			rustMask := tchlkSmoothstep(rustThresh-0.14, rustThresh+0.18, rustSignal)
			if opts.Wear <= 0.001 {
				rustMask = 0.0
			}
			// Extra rust intensity if user chose the "rust" tint explicitly.
			if opts.Tint == "rust" {
				rustMask = tchlkClamp01(rustMask + 0.35*macroRust)
			}

			rustCol := tchlkLerpRGB(rustDark, rustLight, tchlkClamp01(microNoise*0.8+0.2))
			// Coated welded mesh shows metallic edge chips before rusting.
			if opts.Style == "welded" && (opts.Tint == "black" || opts.Tint == "green") && opts.Wear > 0.05 {
				chipMask := tchlkSmoothstep(0.76-opts.Wear*0.32, 0.88-opts.Wear*0.25, microNoise+hit.joint*0.35)
				steelCol := tchlkRGB{0.62, 0.65, 0.69}
				wireCol = tchlkLerpRGB(wireCol, steelCol, chipMask*0.65)
				baseRough = tchlkLerp(baseRough, 0.22, chipMask*0.55)
			}

			wireCol = tchlkLerpRGB(wireCol, rustCol, rustMask*0.88)
			grimeMask := tchlkClamp01((hit.crevice*0.65 + hit.joint*0.35) * (0.25 + 0.75*opts.Wear))
			wireCol = tchlkLerpRGB(wireCol, grimeCol, grimeMask*0.42)

			wireRough := tchlkClamp01(baseRough + rustMask*0.52 + grimeMask*0.22)
			wireAO := tchlkClamp01(0.96 - hit.crevice*0.46 - hit.joint*0.18 - rustMask*0.08)
			wireHeight := tchlkClamp01(hit.height + microBump - rustMask*0.035)

			// Blend wire with deep void background using anti-aliased coverage.
			cov := tchlkClamp01(hit.coverage)
			voidAO := tchlkClamp01(0.12 + 0.08*hit.joint)
			voidRough := 0.94

			finalCol := tchlkLerpRGB(voidColor, wireCol, cov)
			finalRough := tchlkLerp(voidRough, wireRough, cov)
			finalAO := tchlkLerp(voidAO, wireAO, cov)
			finalHeight := wireHeight * cov

			heightBuf[idx] = finalHeight
			normBuf[idx] = hit.normal
			covBuf[idx] = cov

			// Write albedo, roughness, ao, height maps.
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tchlkToByte(finalCol.r),
				G: tchlkToByte(finalCol.g),
				B: tchlkToByte(finalCol.b),
				A: 255,
			})
			rb := tchlkToByte(finalRough)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			ab := tchlkToByte(finalAO)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			hb := tchlkToByte(finalHeight)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			sumLuma += 0.2126*finalCol.r + 0.7152*finalCol.g + 0.0722*finalCol.b
			sumRough += finalRough
			sumAO += finalAO
			sumCov += cov
		}
	}

	// Build seamless tangent-space normal map combining analytical cylindrical wire normals
	// with periodic Sobel derivatives of the height field.
	sobelStrength := 2.4
	for y := 0; y < size; y++ {
		ym := (y - 1 + size) % size
		yp := (y + 1) % size
		for x := 0; x < size; x++ {
			xm := (x - 1 + size) % size
			xp := (x + 1) % size
			idx := y*size + x

			hTL := heightBuf[ym*size+xm]
			hTC := heightBuf[ym*size+x]
			hTR := heightBuf[ym*size+xp]
			hML := heightBuf[y*size+xm]
			hMR := heightBuf[y*size+xp]
			hBL := heightBuf[yp*size+xm]
			hBC := heightBuf[yp*size+x]
			hBR := heightBuf[yp*size+xp]

			dx := (hTR + 2*hMR + hBR) - (hTL + 2*hML + hBL)
			dy := (hBL + 2*hBC + hBR) - (hTL + 2*hTC + hTR)

			nSobel := tchlkNormalize(tchlkVec3{
				x: -dx * sobelStrength,
				y: -dy * sobelStrength,
				z: 1.0,
			})

			cov := covBuf[idx]
			nAna := normBuf[idx]
			// Blend analytical cylindrical cross-section normal on wire body with Sobel detail.
			nBlend := tchlkNormalize(tchlkVec3{
				x: tchlkLerp(nSobel.x, nAna.x*0.72+nSobel.x*0.42, cov),
				y: tchlkLerp(nSobel.y, nAna.y*0.72+nSobel.y*0.42, cov),
				z: math.Max(0.15, tchlkLerp(nSobel.z, nAna.z*0.72+nSobel.z*0.42, cov)),
			})

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tchlkToByte(nBlend.x*0.5 + 0.5),
				G: tchlkToByte(nBlend.y*0.5 + 0.5),
				B: tchlkToByte(nBlend.z*0.5 + 0.5),
				A: 255,
			})
		}
	}

	invN := 1.0 / float64(nPixels)
	return tchlkMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		WireCoverage:     sumCov * invN,
		MeanLuminance:    sumLuma * invN,
		MeanRoughness:    sumRough * invN,
		MeanAO:           sumAO * invN,
		SeamlessEdgeDiff: tchlkComputeSeamlessEdgeDiff(albedoImg),
	}
}

// tchlkEvalDiamond evaluates a periodic 1x1 diamond chain-link fence unit with
// interlocking helical zig-zag wires looping over/under at the four diamond vertices.
func tchlkEvalDiamond(u, v float64, repeat int, aa float64) tchlkWireHit {
	su := tchlkFrac(u * float64(repeat))
	sv := tchlkFrac(v * float64(repeat))

	wireR := 0.082

	type segSpec struct {
		ax, ay, bx, by float64
		overStart      float64 // +1 arches over at start, -1 dips under
		overEnd        float64 // +1 arches over at end, -1 dips under
		strandSign     float64
	}
	// Four diagonal links forming the periodic diamond cell, with alternating
	// over/under helical interlocking at (0.5,0), (1,0.5), (0.5,1), (0,0.5).
	segs := [4]segSpec{
		{0.5, 0.0, 1.0, 0.5, +1.0, -1.0, +1.0},
		{1.0, 0.5, 0.5, 1.0, +1.0, -1.0, +1.0},
		{0.5, 0.0, 0.0, 0.5, -1.0, +1.0, -1.0},
		{0.0, 0.5, 0.5, 1.0, -1.0, +1.0, -1.0},
	}

	best := tchlkWireHit{normal: tchlkVec3{0, 0, 1}}
	bestScore := -1.0

	// Evaluate periodic offsets so wire thickness crossing cell edges stays exact.
	for _, ox := range [3]float64{-1, 0, 1} {
		for _, oy := range [3]float64{-1, 0, 1} {
			px := su + ox
			py := sv + oy
			for _, s := range segs {
				dist, signedD, t, nx, ny := tchlkSegDist(px, py, s.ax, s.ay, s.bx, s.by)
				if dist > wireR+aa*2.0 {
					continue
				}

				// Helical knuckle bulge & over/under Z-weaving near the diamond vertices.
				endProx := math.Max(1.0-t*3.2, (t-0.6875)*3.2)
				endProx = tchlkClamp01(endProx)
				rLocal := wireR * (1.0 + 0.14*endProx*endProx)

				cov := 1.0 - tchlkSmoothstep(rLocal-aa, rLocal+aa, dist)
				if cov <= 0.001 {
					continue
				}

				uRad := tchlkClamp(signedD/rLocal, -0.99, 0.99)
				cyl := math.Sqrt(math.Max(0.0, 1.0-uRad*uRad))

				// Smoothly interpolate helical Z height from start knuckle to end knuckle.
				zWave := math.Cos(t*math.Pi)*0.5*(s.overStart-s.overEnd) + 0.5*(s.overStart+s.overEnd)
				// Emphasize crossing depth near vertices.
				zHelix := 0.17 * zWave * (0.35 + 0.65*endProx)
				h := tchlkClamp01(0.42 + 0.42*cyl + zHelix)

				// Cylindrical normal tilted slightly along the helical slope.
				dzdt := -math.Sin(t*math.Pi) * 0.5 * (s.overStart - s.overEnd) * 0.30
				tx := s.bx - s.ax
				ty := s.by - s.ay
				tLen := math.Hypot(tx, ty)
				tx /= tLen
				ty /= tLen

				n := tchlkNormalize(tchlkVec3{
					x: nx*uRad - tx*dzdt,
					y: ny*uRad - ty*dzdt,
					z: math.Max(0.18, cyl),
				})

				// Under-passing wire receives crevice darkening near the knuckle.
				crevice := 0.0
				if zWave < 0 {
					crevice = (-zWave) * endProx * 0.85
				}
				crevice = tchlkClamp01(crevice + (1.0-cyl)*0.32)

				score := h*cov + cov*0.15
				if score > bestScore {
					bestScore = score
					best = tchlkWireHit{
						hit:        true,
						coverage:   math.Max(best.coverage, cov),
						height:     h,
						normal:     n,
						joint:      endProx,
						crevice:    crevice,
						along:      t,
						strandSign: s.strandSign,
					}
				} else if cov > best.coverage {
					best.coverage = cov
				}
			}
		}
	}

	return best
}

// tchlkEvalWelded evaluates a periodic 1x1 industrial welded square wire cage mesh
// with horizontal/vertical cylindrical rods and raised spot-welded intersection beads.
func tchlkEvalWelded(u, v float64, repeat int, aa float64) tchlkWireHit {
	su := tchlkFrac(u * float64(repeat))
	sv := tchlkFrac(v * float64(repeat))

	wireR := 0.088
	// Signed wrapped distance to the wire centerlines at 0.5.
	du := su - 0.5
	dv := sv - 0.5
	distV := math.Abs(du)
	distH := math.Abs(dv)
	distNode := math.Hypot(du, dv)

	// Vertical wire (sits slightly behind horizontal wire).
	covV := 1.0 - tchlkSmoothstep(wireR-aa, wireR+aa, distV)
	var hV float64
	nV := tchlkVec3{0, 0, 1}
	if covV > 0.001 {
		uRad := tchlkClamp(du/wireR, -0.99, 0.99)
		cyl := math.Sqrt(math.Max(0.0, 1.0-uRad*uRad))
		hV = 0.28 + 0.44*cyl
		nV = tchlkNormalize(tchlkVec3{x: uRad, y: 0, z: math.Max(0.18, cyl)})
	}

	// Horizontal wire (sits in front of vertical wire).
	covH := 1.0 - tchlkSmoothstep(wireR-aa, wireR+aa, distH)
	var hH float64
	nH := tchlkVec3{0, 0, 1}
	if covH > 0.001 {
		vRad := tchlkClamp(dv/wireR, -0.99, 0.99)
		cyl := math.Sqrt(math.Max(0.0, 1.0-vRad*vRad))
		hH = 0.42 + 0.46*cyl
		nH = tchlkNormalize(tchlkVec3{x: 0, y: vRad, z: math.Max(0.18, cyl)})
	}

	// Spot-weld bead / fillet collar at the intersection (0.5, 0.5).
	beadR := wireR * 1.48
	covBead := 1.0 - tchlkSmoothstep(beadR-aa, beadR+aa, distNode)
	jointProx := 1.0 - tchlkSmoothstep(wireR*0.6, wireR*2.4, distNode)
	heatTint := tchlkSmoothstep(wireR*2.6, wireR*1.0, distNode) * (1.0 - tchlkSmoothstep(wireR*0.9, wireR*0.3, distNode)*0.4)

	cov := math.Max(math.Max(covH, covV), covBead*0.92)
	if cov <= 0.001 {
		return tchlkWireHit{
			normal: tchlkVec3{0, 0, 1},
			joint:  jointProx * 0.3,
		}
	}

	var h float64
	var n tchlkVec3
	var along float64
	var strandSign float64
	crevice := 0.0

	if hH >= hV {
		h = hH
		n = nH
		along = su
		strandSign = 1.0
		crevice = (1.0 - math.Sqrt(math.Max(0.0, 1.0-math.Pow(tchlkClamp(dv/wireR, -1, 1), 2)))) * 0.35
	} else {
		h = hV
		n = nV
		along = sv
		strandSign = -1.0
		// Vertical rod shadowed near the overhanging horizontal rod.
		crevice = (1.0-tchlkSmoothstep(wireR*0.8, wireR*2.2, distH))*0.55 + 0.15
	}

	// Add spot-weld molten dome and corner fillet.
	if covBead > 0.001 {
		rNorm := tchlkClamp01(distNode / beadR)
		dome := math.Sqrt(math.Max(0.0, 1.0-rNorm*rNorm))
		beadH := 0.48 + 0.50*dome
		if beadH > h {
			blend := tchlkSmoothstep(0.0, 0.65, covBead)
			h = tchlkLerp(h, beadH, blend)
			var bx, by float64
			if distNode > 1e-5 {
				bx = (du / distNode) * rNorm
				by = (dv / distNode) * rNorm
			}
			nBead := tchlkNormalize(tchlkVec3{x: bx, y: by, z: math.Max(0.22, dome)})
			n = tchlkNormalize(tchlkVec3{
				x: tchlkLerp(n.x, nBead.x, blend*0.75),
				y: tchlkLerp(n.y, nBead.y, blend*0.75),
				z: tchlkLerp(n.z, nBead.z, blend*0.75),
			})
		}
	}

	return tchlkWireHit{
		hit:        true,
		coverage:   cov,
		height:     tchlkClamp01(h),
		normal:     n,
		joint:      jointProx,
		crevice:    tchlkClamp01(crevice),
		along:      along,
		heatTint:   tchlkClamp01(heatTint),
		strandSign: strandSign,
	}
}

// tchlkEvalChicken evaluates a periodic 1x1 hexagonal twisted poultry-wire netting unit
// with double-twisted vertical joints and single-wire diagonal honeycomb arms.
func tchlkEvalChicken(u, v float64, repeat int, aa float64) tchlkWireHit {
	su := tchlkFrac(u * float64(repeat))
	sv := tchlkFrac(v * float64(repeat))

	armR := 0.046
	twistWireR := 0.042
	twistAmp := 0.032
	twistTurns := 2.5

	type diagSeg struct {
		ax, ay, bx, by float64
		sign           float64
	}
	diags := [4]diagSeg{
		{0.0, 0.25, 0.5, 0.50, +1.0},
		{1.0, 0.25, 0.5, 0.50, -1.0},
		{0.5, 0.75, 0.0, 1.00, +1.0},
		{0.5, 0.75, 1.0, 1.00, -1.0},
	}

	type twistJoint struct {
		x, y0, y1 float64
	}
	joints := [2]twistJoint{
		{0.0, 0.00, 0.25},
		{0.5, 0.50, 0.75},
	}

	best := tchlkWireHit{normal: tchlkVec3{0, 0, 1}}
	bestScore := -1.0

	for _, ox := range [3]float64{-1, 0, 1} {
		for _, oy := range [3]float64{-1, 0, 1} {
			px := su + ox
			py := sv + oy

			// 1. Diagonal single-wire hexagonal arms.
			for _, s := range diags {
				dist, signedD, t, nx, ny := tchlkSegDist(px, py, s.ax, s.ay, s.bx, s.by)
				if dist > armR+aa*2.0 {
					continue
				}
				cov := 1.0 - tchlkSmoothstep(armR-aa, armR+aa, dist)
				if cov <= 0.001 {
					continue
				}
				uRad := tchlkClamp(signedD/armR, -0.99, 0.99)
				cyl := math.Sqrt(math.Max(0.0, 1.0-uRad*uRad))
				endProx := tchlkClamp01(math.Max(1.0-t*4.5, (t-0.78)*4.5))
				h := tchlkClamp01(0.32 + 0.44*cyl)
				n := tchlkNormalize(tchlkVec3{x: nx * uRad, y: ny * uRad, z: math.Max(0.20, cyl)})
				crevice := tchlkClamp01((1.0-cyl)*0.30 + endProx*0.25)

				score := h*cov + cov*0.10
				if score > bestScore {
					bestScore = score
					best = tchlkWireHit{
						hit:        true,
						coverage:   math.Max(best.coverage, cov),
						height:     h,
						normal:     n,
						joint:      endProx * 0.65,
						crevice:    crevice,
						along:      t,
						strandSign: s.sign,
					}
				} else if cov > best.coverage {
					best.coverage = cov
				}
			}

			// 2. Double-twisted vertical poultry-wire joints (two intertwined helical strands).
			for _, jt := range joints {
				if math.Abs(px-jt.x) > twistAmp+twistWireR+aa*2.5 {
					continue
				}
				if py < jt.y0-twistWireR-aa*2.0 || py > jt.y1+twistWireR+aa*2.0 {
					continue
				}
				t := tchlkClamp01((py - jt.y0) / (jt.y1 - jt.y0))
				yClamp := jt.y0 + t*(jt.y1-jt.y0)
				dy := py - yClamp

				// Taper twist amplitude smoothly to zero at top and bottom endpoints.
				env := math.Sin(t * math.Pi)
				env = math.Pow(math.Max(0.0, env), 0.35)
				phase := t * twistTurns * 2.0 * math.Pi

				for _, strand := range [2]float64{-1.0, 1.0} {
					p := phase
					if strand < 0 {
						p += math.Pi
					}
					cx := jt.x + twistAmp*env*math.Sin(p)
					dx := px - cx
					dist := math.Hypot(dx, dy)
					if dist > twistWireR+aa*2.0 {
						continue
					}
					cov := 1.0 - tchlkSmoothstep(twistWireR-aa, twistWireR+aa, dist)
					if cov <= 0.001 {
						continue
					}
					uRad := tchlkClamp(dx/twistWireR, -0.99, 0.99)
					vRad := tchlkClamp(dy/twistWireR, -0.99, 0.99)
					rad2 := tchlkClamp01(uRad*uRad + vRad*vRad)
					cyl := math.Sqrt(math.Max(0.0, 1.0-rad2))

					zTwist := math.Cos(p) * 0.16 * env
					h := tchlkClamp01(0.46 + 0.40*cyl + zTwist)

					// Tilt normal slightly along helical twist direction.
					slopeX := math.Cos(p) * 0.35 * env
					n := tchlkNormalize(tchlkVec3{
						x: uRad - slopeX*0.25,
						y: vRad + math.Sin(p)*0.22*env,
						z: math.Max(0.18, cyl),
					})

					crevice := tchlkClamp01(0.25 + (1.0-cyl)*0.35 + math.Max(0.0, -math.Cos(p))*0.45)
					score := h*cov + cov*0.18
					if score > bestScore {
						bestScore = score
						best = tchlkWireHit{
							hit:        true,
							coverage:   math.Max(best.coverage, cov),
							height:     h,
							normal:     n,
							joint:      0.92,
							crevice:    crevice,
							along:      t,
							strandSign: strand,
						}
					} else if cov > best.coverage {
						best.coverage = cov
					}
				}
			}
		}
	}

	return best
}

// tchlkSegDist computes distance, signed perpendicular offset, segment parameter t in [0,1],
// and unit perpendicular normal (nx, ny) from point (px, py) to segment (ax,ay)-(bx,by).
func tchlkSegDist(px, py, ax, ay, bx, by float64) (dist, signedD, t, nx, ny float64) {
	vx := bx - ax
	vy := by - ay
	len2 := vx*vx + vy*vy
	if len2 < 1e-12 {
		dx := px - ax
		dy := py - ay
		d := math.Hypot(dx, dy)
		return d, d, 0, 1, 0
	}
	t = tchlkClamp01(((px-ax)*vx + (py-ay)*vy) / len2)
	cx := ax + vx*t
	cy := ay + vy*t
	dx := px - cx
	dy := py - cy
	dist = math.Hypot(dx, dy)

	invLen := 1.0 / math.Sqrt(len2)
	nx = -vy * invLen
	ny = vx * invLen
	signedD = dx*nx + dy*ny
	return dist, signedD, t, nx, ny
}

// tchlkTileVoronoi evaluates a 100% periodic 2D cellular Voronoi field for galvanized zinc spangle.
func tchlkTileVoronoi(u, v float64, period int, seed int64) (cellVal, edgeDist float64) {
	if period < 1 {
		period = 1
	}
	fu := tchlkFrac(u) * float64(period)
	fv := tchlkFrac(v) * float64(period)
	iu := int(math.Floor(fu))
	iv := int(math.Floor(fv))

	d1 := 1e9
	d2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tchlkMod(iu+dx, period)
			cy := tchlkMod(iv+dy, period)
			jx := tchlkHash2D(cx, cy, seed+17)
			jy := tchlkHash2D(cx, cy, seed+53)
			px := float64(iu+dx) + jx
			py := float64(iv+dy) + jy
			dd := math.Hypot(fu-px, fv-py)
			if dd < d1 {
				d2 = d1
				d1 = dd
				bestID = tchlkHash2D(cx, cy, seed+97)
			} else if dd < d2 {
				d2 = dd
			}
		}
	}
	edge := tchlkSmoothstep(0.02, 0.14, d2-d1)
	return bestID, edge
}

// tchlkTileFBM evaluates a 100% periodic multi-octave value noise field.
func tchlkTileFBM(u, v float64, basePeriod, octaves int, seed int64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	p := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tchlkTileNoise(u*float64(p), v*float64(p), p, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tchlkTileNoise(x, y float64, period int, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := tchlkMod(ix, period)
	x1 := tchlkMod(ix+1, period)
	y0 := tchlkMod(iy, period)
	y1 := tchlkMod(iy+1, period)

	n00 := tchlkHash2D(x0, y0, seed)
	n10 := tchlkHash2D(x1, y0, seed)
	n01 := tchlkHash2D(x0, y1, seed)
	n11 := tchlkHash2D(x1, y1, seed)

	nx0 := tchlkLerp(n00, n10, ux)
	nx1 := tchlkLerp(n01, n11, ux)
	return tchlkLerp(nx0, nx1, uy)
}

func tchlkHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h&0xffffff) / float64(0x1000000)
}

func tchlkComputeSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	sum := 0.0
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += tchlkRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tchlkRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tchlkRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tchlkWritePNG(path string, img image.Image) error {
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
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode png %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tchlkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tchlkFrac(v float64) float64 {
	return v - math.Floor(v)
}

func tchlkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchlkLerpRGB(a, b tchlkRGB, t float64) tchlkRGB {
	return tchlkRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tchlkScaleRGB(c tchlkRGB, s float64) tchlkRGB {
	return tchlkRGB{
		r: tchlkClamp01(c.r * s),
		g: tchlkClamp01(c.g * s),
		b: tchlkClamp01(c.b * s),
	}
}

func tchlkNormalize(v tchlkVec3) tchlkVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return tchlkVec3{0, 0, 1}
	}
	return tchlkVec3{v.x / l, v.y / l, v.z / l}
}

func tchlkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tchlkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tchlkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tchlkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tchlkToByte(v float64) uint8 {
	v = tchlkClamp01(v)
	return uint8(math.Round(v * 255.0))
}
