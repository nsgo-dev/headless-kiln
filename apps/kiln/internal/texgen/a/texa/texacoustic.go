package texa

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
	tacstDefaultSize   = 512
	tacstMinSize       = 16
	tacstMaxSize       = 4096
	tacstDefaultRepeat = 2
	tacstMinRepeat     = 1
	tacstMaxRepeat     = 32
	tacstDefaultWear   = 0.15
	tacstDefaultSeed   = int64(42)
)

var tacstStyles = []string{"wedge", "pyramid", "diffuser"}
var tacstTints = []string{"charcoal", "slate", "crimson", "cobalt", "ochre", "walnut", "natural"}

var TexacousticCommand = &clikit.Command{
	Name:    "texacoustic",
	Summary: "Synthesize seamless procedural recording studio acoustic foam, timber diffuser, mineral ceiling tile and slatted panel PBR textures (wedge, pyramid, diffuser, foam-wedge, foam-pyramid, eggcrate, foam-tile, ceiling, slat)",
	Define:  tacstDefine,
}

type tacstResult struct {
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

type tacstOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tacstMaps struct {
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

type tacstRGB struct {
	r, g, b float64
}

type tacstOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tacstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&style, "style", "wedge", "acoustic panel `style` ("+strings.Join(tacstStyles, ", ")+"), the oxidizing polyurethane foam profiles "+strings.Join(tacfmStyleNames, ", ")+", or the tiles "+strings.Join(tacstxStyleNames, ", "))
	size := clikit.SizeVar(fs, tacstDefaultSize, tacstMinSize, tacstMaxSize)
	fs.IntVar(&repeat, "repeat", tacstDefaultRepeat, fmt.Sprintf("panel tile `repeats` per axis (%d..%d; default %d with the foam profiles and %d, up to %d, with the tiles)", tacstMinRepeat, tacstMaxRepeat, tacfmDefaultRepeat, tacstxDefaultRepeat, tacstxMaxRepeat))
	fs.StringVar(&tint, "tint", "charcoal", "surface color `tint` ("+strings.Join(tacstTints, ", ")+"; defaults to natural for diffuser; "+strings.Join(tacfmTints, ", ")+" for the foam profiles; an optional #RRGGBB color for the tiles)")
	fs.Float64Var(&wear, "wear", tacstDefaultWear, fmt.Sprintf("dust, ridge scuffing, and aging `wear` factor (0..1; default %g with the foam profiles and %g with the tiles)", tacfmDefaultWear, tacstxDefaultWear))
	fs.Int64Var(&seed, "seed", tacstDefaultSeed, "deterministic integer `seed` for micro-grain and block variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex acoustic takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex acoustic requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		merged := tacstArgs{style: style, outPrefix: outPrefix, size: size, repeat: repeat, tint: tint, wear: wear, seed: seed, asJSON: asJSON}
		if r, ok := tacfmStyleValues[style]; ok {
			return tacfmRun(a, set, r, merged)
		}
		if r, ok := tacstxStyleValues[style]; ok {
			return tacstxRun(a, set, r, merged)
		}
		if !tacstInList(style, tacstStyles) {
			all := append(append(append([]string{}, tacstStyles...), tacfmStyleNames...), tacstxStyleNames...)
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(all, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tacstInList(tint, tacstTints) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tacstTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tacstMinRepeat || repeat > tacstMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tacstMinRepeat, tacstMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tintExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "tint" {
				tintExplicit = true
			}
		})
		if !tintExplicit && style == "diffuser" {
			tint = "natural"
		}

		opts := tacstOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tacstSynthesize(opts)
		paths := tacstResolvePaths(outPrefix)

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
			if err := tacstWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tacstResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texacoustic"},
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
			MeanLuminance:    tacstRound4(maps.MeanLuminance),
			MeanRoughness:    tacstRound4(maps.MeanRoughness),
			MeanAO:           tacstRound4(maps.MeanAO),
			SeamlessEdgeDiff: tacstRound4(maps.SeamlessEdgeDiff),
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				doc.MeanLuminance, doc.MeanRoughness, doc.MeanAO, doc.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tacstArgs are the acoustic flags the merged foam and tile styles read.
type tacstArgs struct {
	style, outPrefix, tint string
	size                   *clikit.Size
	repeat                 int
	wear                   float64
	seed                   int64
	asJSON                 bool
}

func tacstPick(set map[string]bool, name, flagValue, rDefault string) string {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tacstPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tacstPickInt64(set map[string]bool, name string, flagValue, rDefault int64) int64 {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tacstPickFloat(set map[string]bool, name string, flagValue, rDefault float64) float64 {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tacstInList(val string, list []string) bool {
	for _, v := range list {
		if val == v {
			return true
		}
	}
	return false
}

func tacstResolvePaths(outPrefix string) tacstOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tacstOutputPaths{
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
	return tacstOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tacstFoamPalette(tint string) (base, ridge, valley, dust tacstRGB) {
	dust = tacstRGB{0.34, 0.34, 0.36}
	switch tint {
	case "slate":
		return tacstRGB{0.19, 0.21, 0.25}, tacstRGB{0.27, 0.30, 0.35}, tacstRGB{0.07, 0.08, 0.10}, dust
	case "crimson":
		return tacstRGB{0.34, 0.08, 0.09}, tacstRGB{0.46, 0.13, 0.14}, tacstRGB{0.12, 0.03, 0.035}, tacstRGB{0.44, 0.28, 0.28}
	case "cobalt":
		return tacstRGB{0.08, 0.16, 0.34}, tacstRGB{0.13, 0.24, 0.47}, tacstRGB{0.03, 0.06, 0.14}, tacstRGB{0.28, 0.34, 0.46}
	case "ochre":
		return tacstRGB{0.46, 0.33, 0.11}, tacstRGB{0.60, 0.45, 0.17}, tacstRGB{0.17, 0.11, 0.035}, tacstRGB{0.52, 0.44, 0.30}
	case "walnut":
		return tacstRGB{0.24, 0.17, 0.12}, tacstRGB{0.33, 0.24, 0.18}, tacstRGB{0.08, 0.055, 0.04}, tacstRGB{0.38, 0.33, 0.28}
	case "natural":
		return tacstRGB{0.44, 0.39, 0.31}, tacstRGB{0.55, 0.49, 0.40}, tacstRGB{0.17, 0.15, 0.11}, tacstRGB{0.54, 0.50, 0.44}
	default: // charcoal
		return tacstRGB{0.11, 0.115, 0.125}, tacstRGB{0.17, 0.18, 0.195}, tacstRGB{0.04, 0.042, 0.048}, dust
	}
}

func tacstTimberPalette(tint string) (early, late, kerf, worn tacstRGB) {
	switch tint {
	case "walnut":
		return tacstRGB{0.36, 0.23, 0.14}, tacstRGB{0.18, 0.10, 0.06}, tacstRGB{0.06, 0.04, 0.03}, tacstRGB{0.48, 0.35, 0.24}
	case "charcoal":
		return tacstRGB{0.18, 0.18, 0.19}, tacstRGB{0.09, 0.09, 0.10}, tacstRGB{0.035, 0.035, 0.04}, tacstRGB{0.30, 0.30, 0.31}
	case "slate":
		return tacstRGB{0.28, 0.31, 0.35}, tacstRGB{0.15, 0.17, 0.20}, tacstRGB{0.05, 0.06, 0.07}, tacstRGB{0.42, 0.44, 0.48}
	case "crimson":
		return tacstRGB{0.48, 0.17, 0.12}, tacstRGB{0.26, 0.08, 0.06}, tacstRGB{0.08, 0.03, 0.025}, tacstRGB{0.60, 0.30, 0.23}
	case "cobalt":
		return tacstRGB{0.20, 0.31, 0.48}, tacstRGB{0.10, 0.16, 0.27}, tacstRGB{0.04, 0.06, 0.10}, tacstRGB{0.35, 0.45, 0.58}
	case "ochre":
		return tacstRGB{0.72, 0.53, 0.24}, tacstRGB{0.46, 0.30, 0.11}, tacstRGB{0.12, 0.08, 0.03}, tacstRGB{0.82, 0.67, 0.40}
	default: // natural studio oak/cedar
		return tacstRGB{0.68, 0.49, 0.30}, tacstRGB{0.43, 0.27, 0.14}, tacstRGB{0.10, 0.065, 0.035}, tacstRGB{0.78, 0.63, 0.44}
	}
}

func tacstSynthesize(opts tacstOptions) tacstMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	facetX := make([]float64, total)
	facetY := make([]float64, total)
	albedoBuf := make([]tacstRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "pyramid":
		tacstSynthesizePyramid(opts, heights, facetX, facetY, albedoBuf, roughBuf, cavityBuf)
	case "diffuser":
		tacstSynthesizeDiffuser(opts, heights, facetX, facetY, albedoBuf, roughBuf, cavityBuf)
	default:
		tacstSynthesizeWedge(opts, heights, facetX, facetY, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 3.6
	facetBlend := 0.35
	switch opts.Style {
	case "pyramid":
		normalStrength = 3.8
		facetBlend = 0.55
	case "diffuser":
		normalStrength = 4.2
		facetBlend = 0.25
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 1.0)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 1.0)

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic Sobel finite differences for strictly seamless tangent-space normals.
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

			nx := -dx + facetX[idx]*facetBlend
			ny := -dy + facetY[idx]*facetBlend
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tacstToByte(nx*0.5 + 0.5),
				G: tacstToByte(ny*0.5 + 0.5),
				B: tacstToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion combines geometric valley/well cavity with local wrapped height depression.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tacstClamp01((localMean - hC) * 3.0)
			ao := tacstClamp01(1.0 - cavityBuf[idx]*0.78 - crevice*0.22)
			aoByte := tacstToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hByte := tacstToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tacstClamp01(roughBuf[idx])
			rByte := tacstToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tacstClamp01(c.r)
			gC := tacstClamp01(c.g)
			bC := tacstClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tacstToByte(rC),
				G: tacstToByte(gC),
				B: tacstToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tacstSeamlessEdgeDiff(albedoImg)

	return tacstMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tacstSynthesizeWedge generates classic alternating 90-degree checkerboard tiles
// of parallel triangular studio acoustic foam wedges with open-cell polyurethane grain.
func tacstSynthesizeWedge(
	opts tacstOptions,
	heights, facetX, facetY []float64,
	albedoBuf []tacstRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	tiles := opts.Repeat * 2
	tilesF := float64(tiles)
	const wedgesPerTile = 4.0

	baseCol, ridgeCol, valleyCol, dustCol := tacstFoamPalette(opts.Tint)
	seedU := uint64(opts.Seed)
	poreCells := tiles * 16
	if poreCells > 192 {
		poreCells = 192
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * tilesF
		ty := int(math.Floor(gy)) % tiles
		fy := gy - math.Floor(gy)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * tilesF
			tx := int(math.Floor(gx)) % tiles
			fx := gx - math.Floor(gx)

			horiz := (tx+ty)%2 == 0

			// Tile perimeter mounting seam.
			edgeDist := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
			tileMask := tacstSmoothstep(0.008, 0.038, edgeDist)

			// Parallel triangular wedges across tile axis.
			var across float64
			if horiz {
				across = fy * wedgesPerTile
			} else {
				across = fx * wedgesPerTile
			}
			wf := across - math.Floor(across)
			// Triangular tent profile: 0 in V-valley, 1 at wedge crest.
			tri := 1.0 - math.Abs(2.0*wf-1.0)
			// Slightly bevel crest tip and sharpen V-valley floor for realistic cut foam.
			wedgeH := math.Min(tri, 0.96) / 0.96
			wedgeH = math.Pow(wedgeH, 0.92)

			// Analytical slope direction perpendicular to wedge ridges.
			slopeSign := 1.0
			if wf > 0.5 {
				slopeSign = -1.0
			}
			crestDamp := tacstSmoothstep(0.0, 0.07, math.Abs(wf-0.5)) * tacstSmoothstep(0.0, 0.06, math.Min(wf, 1.0-wf))
			var fxSlope, fySlope float64
			if horiz {
				fySlope = slopeSign * 0.72 * crestDamp * tileMask
			} else {
				fxSlope = slopeSign * 0.72 * crestDamp * tileMask
			}

			// Per-tile batch tint & height tolerance variation.
			tileVar := (tacstHash2(tx, ty, seedU^0x13a9) - 0.5) * 0.08
			tileHeightJitter := (tacstHash2(tx, ty, seedU^0x7c11) - 0.5) * 0.03

			// Open-cell polyurethane foam micro-grain (periodic Voronoi + fBM).
			f1, f2, _ := tacstPeriodicVoronoi(u, v, poreCells, seedU^0x4f23)
			poreRim := tacstClamp01((f2 - f1) * 3.0)
			porePit := tacstSmoothstep(0.28, 0.05, f1)
			foamFBM := tacstPeriodicFBM(u, v, tiles*8, 3, seedU^0x9e37)
			microGrain := (foamFBM-0.5)*0.055 - porePit*0.035 + poreRim*0.015

			baseElevation := 0.10 + 0.80*wedgeH + tileHeightJitter
			hVal := tacstLerp(0.03, baseElevation, tileMask) + microGrain
			hVal = tacstClamp01(hVal)

			// Color: dark shadow-absorbing V-valleys, open-cell matte foam body, subtle ridge highlight.
			col := tacstLerpRGB(valleyCol, baseCol, tacstSmoothstep(0.0, 0.55, wedgeH))
			col = tacstLerpRGB(col, ridgeCol, tacstSmoothstep(0.60, 1.0, wedgeH)*0.65)
			// Per-tile shade variation and micro-pore darkening.
			col = tacstScaleRGB(col, 1.0+tileVar-porePit*0.18+(foamFBM-0.5)*0.12)
			// Tile seam recess darkening.
			col = tacstLerpRGB(tacstScaleRGB(valleyCol, 0.65), col, tileMask)

			// Wear: dust settling in valleys and subtle scuffing/oxidation along sharp ridge crests.
			if opts.Wear > 0 {
				dustNoise := tacstPeriodicFBM(u, v, tiles*4, 3, seedU^0x51d7)
				valleyDust := (1.0 - wedgeH) * (1.0 - wedgeH) * opts.Wear * (0.45 + 0.55*dustNoise)
				ridgeScuff := tacstSmoothstep(0.84, 1.0, wedgeH) * opts.Wear * (0.35 + 0.65*foamFBM)
				col = tacstLerpRGB(col, dustCol, tacstClamp01(valleyDust*0.42+ridgeScuff*0.30))
			}

			// Ultra-matte open-cell foam roughness (0.86..0.98).
			rough := 0.90 + (1.0-wedgeH)*0.05 + porePit*0.04 + (foamFBM-0.5)*0.05
			if opts.Wear > 0 {
				// Slight burnishing on heavily rubbed ridge tips, extra matte dust in valleys.
				rough -= tacstSmoothstep(0.88, 1.0, wedgeH) * opts.Wear * 0.06
				rough += (1.0 - wedgeH) * opts.Wear * 0.03
			}
			rough = tacstClamp(rough, 0.78, 0.99)

			// Deep V-valley ambient occlusion + tile seam occlusion.
			valleyCavity := math.Pow(1.0-wedgeH, 1.65) * 0.88
			seamCavity := (1.0 - tileMask) * 0.95
			cavity := tacstClamp01(math.Max(valleyCavity, seamCavity) + porePit*0.14)

			idx := y*w + x
			heights[idx] = hVal
			facetX[idx] = fxSlope
			facetY[idx] = fySlope
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tacstSynthesizePyramid generates an anechoic chamber grid of sharp 4-sided
// acoustic foam pyramids with recessed tile seams, crisp faceted normals, and fine foam pores.
func tacstSynthesizePyramid(
	opts tacstOptions,
	heights, facetX, facetY []float64,
	albedoBuf []tacstRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	pyramids := opts.Repeat * 4
	pyrF := float64(pyramids)

	baseCol, ridgeCol, valleyCol, dustCol := tacstFoamPalette(opts.Tint)
	seedU := uint64(opts.Seed)
	poreCells := pyramids * 10
	if poreCells > 192 {
		poreCells = 192
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * pyrF
		py := int(math.Floor(gy)) % pyramids
		fy := gy - math.Floor(gy)

		// Group into 2x2 pyramid tiles for authentic panel mounting seams.
		tileY := py / 2
		tileLocalY := (float64(py%2) + fy) * 0.5

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * pyrF
			px := int(math.Floor(gx)) % pyramids
			fx := gx - math.Floor(gx)

			tileX := px / 2
			tileLocalX := (float64(px%2) + fx) * 0.5

			// Tile-level recessed mounting seam around each 2x2 pyramid tile.
			tileEdge := math.Min(math.Min(tileLocalX, 1.0-tileLocalX), math.Min(tileLocalY, 1.0-tileLocalY))
			tileMask := tacstSmoothstep(0.008, 0.032, tileEdge)

			// 4-sided pyramid geometry: centered at (0.5, 0.5).
			dx := 2.0*fx - 1.0 // -1..1
			dy := 2.0*fy - 1.0 // -1..1
			ax := math.Abs(dx)
			ay := math.Abs(dy)
			pyrRaw := 1.0 - math.Max(ax, ay)

			// Tiny realistic foam cut flat at apex and recessed base skirt between pyramids.
			pyrH := tacstClamp01(math.Min(pyrRaw, 0.94) / 0.94)
			baseSkirt := tacstSmoothstep(0.0, 0.08, pyrRaw)

			// Crisp 4-sided faceted analytical slope, damped softly at hip diagonals and apex.
			diagBlend := tacstSmoothstep(0.0, 0.06, math.Abs(ax-ay))
			apexDamp := tacstSmoothstep(0.02, 0.12, math.Max(ax, ay))
			var fxSlope, fySlope float64
			if ax >= ay {
				if dx > 0 {
					fxSlope = -0.82 * diagBlend * apexDamp * baseSkirt * tileMask
				} else {
					fxSlope = 0.82 * diagBlend * apexDamp * baseSkirt * tileMask
				}
			} else {
				if dy > 0 {
					fySlope = -0.82 * diagBlend * apexDamp * baseSkirt * tileMask
				} else {
					fySlope = 0.82 * diagBlend * apexDamp * baseSkirt * tileMask
				}
			}

			// Subtle directional facet tint so the 4 faces read clearly even in diffuse albedo.
			facetTone := 0.0
			if ax >= ay {
				if dx > 0 {
					facetTone = 0.04
				} else {
					facetTone = -0.04
				}
			} else {
				if dy > 0 {
					facetTone = -0.025
				} else {
					facetTone = 0.025
				}
			}

			tileVar := (tacstHash2(tileX, tileY, seedU^0x2b19) - 0.5) * 0.07
			pyrJitter := (tacstHash2(px, py, seedU^0x88e3) - 0.5) * 0.025

			// Fine cellular polyurethane foam speckles.
			f1, f2, _ := tacstPeriodicVoronoi(u, v, poreCells, seedU^0x61a5)
			porePit := tacstSmoothstep(0.26, 0.04, f1)
			poreSpeck := tacstClamp01((f2 - f1) * 2.8)
			foamFBM := tacstPeriodicFBM(u, v, pyramids*6, 3, seedU^0xa31f)
			microGrain := (foamFBM-0.5)*0.048 - porePit*0.032 + poreSpeck*0.012

			hVal := tacstLerp(0.02, 0.09+0.84*pyrH+pyrJitter, tileMask) + microGrain
			hVal = tacstClamp01(hVal)

			col := tacstLerpRGB(valleyCol, baseCol, tacstSmoothstep(0.0, 0.50, pyrH))
			col = tacstLerpRGB(col, ridgeCol, tacstSmoothstep(0.58, 1.0, pyrH)*0.72)
			col = tacstScaleRGB(col, 1.0+tileVar+facetTone*baseSkirt-porePit*0.16+(foamFBM-0.5)*0.11)
			col = tacstLerpRGB(tacstScaleRGB(valleyCol, 0.60), col, tileMask)

			if opts.Wear > 0 {
				dustNoise := tacstPeriodicFBM(u, v, pyramids*3, 3, seedU^0xc941)
				valleyDust := math.Pow(1.0-pyrH, 2.0) * opts.Wear * (0.4 + 0.6*dustNoise)
				apexWear := tacstSmoothstep(0.80, 1.0, pyrH) * opts.Wear * (0.45 + 0.55*foamFBM)
				hipWear := (1.0 - diagBlend) * pyrH * opts.Wear * 0.35
				col = tacstLerpRGB(col, dustCol, tacstClamp01(valleyDust*0.44+apexWear*0.36+hipWear*0.20))
			}

			rough := 0.88 + (1.0-pyrH)*0.06 + porePit*0.04 + (foamFBM-0.5)*0.05
			if opts.Wear > 0 {
				rough -= tacstSmoothstep(0.84, 1.0, pyrH) * opts.Wear * 0.07
				rough += (1.0 - pyrH) * opts.Wear * 0.03
			}
			rough = tacstClamp(rough, 0.76, 0.99)

			valleyCavity := math.Pow(1.0-pyrH, 1.75) * 0.90
			seamCavity := (1.0 - tileMask) * 0.96
			cavity := tacstClamp01(math.Max(valleyCavity, seamCavity) + porePit*0.12)

			idx := y*w + x
			heights[idx] = hVal
			facetX[idx] = fxSlope
			facetY[idx] = fySlope
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tacstSynthesizeDiffuser generates a modern recording studio skyline / quadratic-residue
// stepped timber acoustic diffuser with varied well heights, warm wood grain, and deep shadow wells.
func tacstSynthesizeDiffuser(
	opts tacstOptions,
	heights, facetX, facetY []float64,
	albedoBuf []tacstRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	const qrdPrime = 7
	blocks := opts.Repeat * qrdPrime
	blocksF := float64(blocks)

	earlyCol, lateCol, kerfCol, wornCol := tacstTimberPalette(opts.Tint)
	seedU := uint64(opts.Seed)
	shiftX := int(tacstHash2(1, 0, seedU^0x5a17) * float64(qrdPrime))
	shiftY := int(tacstHash2(0, 1, seedU^0x3c91) * float64(qrdPrime))

	// Precompute periodic skyline block elevation table so neighbor-occlusion AO is fast and exact.
	blockElev := make([]float64, blocks*blocks)
	for by := 0; by < blocks; by++ {
		for bx := 0; bx < blocks; bx++ {
			qi := (bx + shiftX) % qrdPrime
			qj := (by + shiftY) % qrdPrime
			// 2D Quadratic Residue Diffuser sequence (N=7): (i^2 + j^2) mod 7.
			qVal := (qi*qi + qj*qj) % qrdPrime
			// Add deterministic per-block micro-variation while keeping exact QRD step structure.
			jitter := (tacstHash2(bx, by, seedU^0x71e3) - 0.5) * 0.055
			elev := 0.14 + (float64(qVal)/float64(qrdPrime-1))*0.80 + jitter
			blockElev[by*blocks+bx] = tacstClamp(elev, 0.08, 0.96)
		}
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * blocksF
		by := int(math.Floor(gy)) % blocks
		fy := gy - math.Floor(gy)

		byM := (by - 1 + blocks) % blocks
		byP := (by + 1) % blocks

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * blocksF
			bx := int(math.Floor(gx)) % blocks
			fx := gx - math.Floor(gx)

			bxM := (bx - 1 + blocks) % blocks
			bxP := (bx + 1) % blocks

			bElev := blockElev[by*blocks+bx]

			// Crisp square block perimeter kerf and chamfered edge bevel.
			distL := fx
			distR := 1.0 - fx
			distT := fy
			distB := 1.0 - fy
			edgeDist := math.Min(math.Min(distL, distR), math.Min(distT, distB))

			const kerfHalf = 0.065
			const bevelEnd = 0.155
			kerfMask := tacstSmoothstep(0.055, 0.095, edgeDist)
			bevelMask := tacstSmoothstep(kerfHalf, bevelEnd, edgeDist)

			// Analytical bevel slope around the block perimeter for crisp chamfer highlights.
			var fxSlope, fySlope float64
			if edgeDist >= 0.055 && edgeDist < bevelEnd {
				bevelStr := (1.0 - (edgeDist-kerfHalf)/(bevelEnd-kerfHalf)) * 0.55 * kerfMask
				if distL <= distR && distL <= distT && distL <= distB {
					fxSlope = 1.0 * bevelStr
				} else if distR <= distL && distR <= distT && distR <= distB {
					fxSlope = -1.0 * bevelStr
				} else if distT <= distB {
					fySlope = 1.0 * bevelStr
				} else {
					fySlope = -1.0 * bevelStr
				}
			}

			// Warm wood grain on each timber block (alternating grain axis per block for authentic milled stock).
			grainHoriz := (bx+by)%2 == 0
			blockPhase := tacstHash2(bx, by, seedU^0x9b2d) * 6.0
			blockTone := (tacstHash2(bx, by, seedU^0x44f1) - 0.5) * 0.18

			var gAcross, gAlong float64
			if grainHoriz {
				gAcross = fy
				gAlong = fx
			} else {
				gAcross = fx
				gAlong = fy
			}
			warp := tacstPeriodicFBM(u, v, blocks*2, 3, seedU^0x2e85) * 0.45
			ringCoord := (gAcross*5.5 + blockPhase + warp*1.8 + math.Sin(gAlong*math.Pi*2.0)*0.12)
			ringWave := 0.5 + 0.5*math.Sin(ringCoord*math.Pi*2.0)
			ringSharp := math.Pow(ringWave, 1.55)

			fineFiber := tacstPeriodicFBM(u, v, blocks*8, 2, seedU^0x81a3)
			poreNoise := tacstPeriodicFBM(u, v, blocks*12, 2, seedU^0x39c7)
			grainRelief := (ringSharp-0.5)*0.022 + (fineFiber-0.5)*0.015

			// Block height drops smoothly across bevel into dark saw-kerf channel.
			blockTop := bElev * (0.86 + 0.14*bevelMask)
			hVal := tacstLerp(0.03, blockTop+grainRelief, kerfMask)
			hVal = tacstClamp01(hVal)

			// Wood albedo with per-block natural timber tone shift and darker recessed kerfs.
			woodCol := tacstLerpRGB(earlyCol, lateCol, ringSharp*0.72+(1.0-fineFiber)*0.18)
			woodCol = tacstScaleRGB(woodCol, 1.0+blockTone+(poreNoise-0.5)*0.08)
			// Slightly lighten chamfered bevel catch-light.
			bevelRim := (1.0 - bevelMask) * kerfMask
			woodCol = tacstLerpRGB(woodCol, wornCol, bevelRim*0.18)

			// Wear: burnished/scuffed edges on protruding tall blocks and dust in deep wells.
			if opts.Wear > 0 {
				wearNoise := tacstPeriodicFBM(u, v, blocks*3, 3, seedU^0x6d53)
				edgeWear := bevelRim * tacstSmoothstep(0.45, 0.95, bElev) * opts.Wear * (0.45 + 0.55*wearNoise)
				wellDust := (1.0 - bElev) * opts.Wear * (0.35 + 0.65*wearNoise)
				woodCol = tacstLerpRGB(woodCol, wornCol, tacstClamp01(edgeWear*0.55))
				woodCol = tacstLerpRGB(woodCol, tacstRGB{0.34, 0.32, 0.29}, tacstClamp01(wellDust*0.28))
			}

			col := tacstLerpRGB(kerfCol, woodCol, kerfMask)

			// Satin-lacquered wood roughness (0.38..0.64), rougher in saw kerfs & wood pores.
			rough := 0.44 + ringSharp*0.10 + (1.0-fineFiber)*0.06 + (1.0-bevelMask)*0.08
			if opts.Wear > 0 {
				rough += (1.0-bElev)*opts.Wear*0.10 - bevelRim*bElev*opts.Wear*0.06
			}
			rough = tacstLerp(0.84, rough, kerfMask)
			rough = tacstClamp(rough, 0.28, 0.94)

			// Deep shadow-well AO from taller neighboring blocks in the periodic skyline grid.
			eL := blockElev[by*blocks+bxM]
			eR := blockElev[by*blocks+bxP]
			eT := blockElev[byM*blocks+bx]
			eB := blockElev[byP*blocks+bx]

			occL := math.Max(0, eL-bElev) * math.Exp(-distL*3.2)
			occR := math.Max(0, eR-bElev) * math.Exp(-distR*3.2)
			occT := math.Max(0, eT-bElev) * math.Exp(-distT*3.2)
			occB := math.Max(0, eB-bElev) * math.Exp(-distB*3.2)
			wellOcc := tacstClamp01((occL+occR+occT+occB)*1.15 + (1.0-bElev)*0.42)
			kerfOcc := (1.0 - kerfMask) * 0.95
			cavity := tacstClamp01(math.Max(wellOcc, kerfOcc))

			idx := y*w + x
			heights[idx] = hVal
			facetX[idx] = fxSlope
			facetY[idx] = fySlope
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

func tacstPeriodicValueNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := ((x0 % period) + period) % period
	iy0 := ((y0 % period) + period) % period
	ix1 := (ix0 + 1) % period
	iy1 := (iy0 + 1) % period

	v00 := tacstHash2(ix0, iy0, seed)
	v10 := tacstHash2(ix1, iy0, seed)
	v01 := tacstHash2(ix0, iy1, seed)
	v11 := tacstHash2(ix1, iy1, seed)

	a := tacstLerp(v00, v10, sx)
	b := tacstLerp(v01, v11, sx)
	return tacstLerp(a, b, sy)
}

func tacstPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, norm float64
	amp := 0.5
	period := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * tacstPeriodicValueNoise(u, v, period, seed+uint64(o)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tacstPeriodicVoronoi(u, v float64, cells int, seed uint64) (f1, f2 float64, cellID uint64) {
	if cells < 1 {
		cells = 1
	}
	cf := float64(cells)
	gx := u * cf
	gy := v * cf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		ny := ((iy+dy)%cells + cells) % cells
		for dx := -1; dx <= 1; dx++ {
			nx := ((ix+dx)%cells + cells) % cells
			rx := tacstHash2(nx, ny, seed^0x1f35)
			ry := tacstHash2(nx, ny, seed^0x7b9d)
			px := float64(dx) + rx - fx
			py := float64(dy) + ry - fy
			d := math.Hypot(px, py)
			if d < f1 {
				f2 = f1
				f1 = d
				cellID = uint64(ny*cells + nx)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellID
}

func tacstHash2(ix, iy int, seed uint64) float64 {
	z := uint64(int64(ix))*0x9e3779b97f4a7c15 ^ uint64(int64(iy))*0xbf58476d1ce4e5b9 ^ seed
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) * (1.0 / (1 << 53))
}

func tacstSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))
		count += 3
	}
	return (sum / float64(count)) / 255.0
}

func tacstWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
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

func tacstClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tacstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tacstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tacstLerpRGB(a, b tacstRGB, t float64) tacstRGB {
	return tacstRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tacstScaleRGB(c tacstRGB, s float64) tacstRGB {
	return tacstRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tacstSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tacstClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tacstToByte(v float64) uint8 {
	v = tacstClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tacstRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
