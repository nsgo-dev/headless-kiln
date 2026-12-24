package texg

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
	tgldlDefaultSize   = 512
	tgldlMinSize       = 16
	tgldlMaxSize       = 4096
	tgldlDefaultRepeat = 3
	tgldlMinRepeat     = 1
	tgldlMaxRepeat     = 32
	tgldlDefaultStyle  = "baroque"
	tgldlDefaultWear   = 0.30
	tgldlMinWear       = 0.0
	tgldlMaxWear       = 1.0
	tgldlDefaultSeed   = int64(42)
)

var tgldlStyles = []string{"baroque", "hammered", "antique"}

var TexgoldleafCommand = &clikit.Command{
	Name:    "texgoldleaf",
	Summary: "Synthesize seamless procedural gold-leaf gilding PBR textures (baroque, hammered, antique)",
	Define:  tgldlDefine,
}

type tgldlOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tgldlResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgldlMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

type tgldlRGB struct {
	r, g, b float64
}

func tgldlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required)")
	fs.StringVar(&style, "style", tgldlDefaultStyle, "gold-leaf gilding `style` ("+strings.Join(tgldlStyles, ", ")+")")
	size := clikit.SizeVar(fs, tgldlDefaultSize, tgldlMinSize, tgldlMaxSize)
	fs.IntVar(&repeat, "repeat", tgldlDefaultRepeat, fmt.Sprintf("tileable pattern `repeats` across each axis (%d..%d)", tgldlMinRepeat, tgldlMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional hex `#RRGGBB` color tint override for the gold foil")
	fs.Float64Var(&wear, "wear", tgldlDefaultWear, fmt.Sprintf("rubbing, tarnish, and bole exposure `intensity` (%g..%g)", tgldlMinWear, tgldlMaxWear))
	fs.Int64Var(&seed, "seed", tgldlDefaultSeed, "deterministic integer `seed` for leaf variation, hammer dimples, and craquelure")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex goldleaf takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex goldleaf requires -o <directory>")
		}

		styleNorm, err := tgldlParseStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tgldlMinRepeat || repeat > tgldlMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tgldlMinRepeat, tgldlMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tgldlMinWear || wear > tgldlMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tgldlMinWear, tgldlMaxWear, wear)
		}

		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := tgldlParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tgldlOptions{
			OutDir: outDir,
			Style:  styleNorm,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps, err := tgldlSynthesize(opts)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

		outputs := []struct {
			path string
			img  *image.NRGBA
		}{
			{albedoPath, maps.Albedo},
			{normalPath, maps.Normal},
			{roughPath, maps.Roughness},
			{aoPath, maps.AO},
			{heightPath, maps.Height},
		}
		for _, item := range outputs {
			if err := tgldlWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tgldlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texgoldleaf"},
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			MeanHeight:       maps.MeanHeight,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				outDir, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgldlParseStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tgldlStyles {
		if norm == valid {
			return valid, nil
		}
	}
	return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tgldlStyles, ", "), s)
}

func tgldlParseHexColor(s string) (tgldlRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tgldlRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tgldlRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tgldlRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tgldlWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tgldlSynthesize(opts tgldlOptions) (*tgldlMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintCol tgldlRGB
	if opts.Tint != "" {
		c, err := tgldlParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9
	rep := opts.Repeat
	wear := opts.Wear

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var sumLuma, sumRough, sumHeight float64

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			var col tgldlRGB
			var hVal, rough, aoBias float64

			switch opts.Style {
			case "baroque":
				col, hVal, rough, aoBias = tgldlSampleBaroque(u, v, rep, wear, hasTint, tintCol, seedBase)
			case "hammered":
				col, hVal, rough, aoBias = tgldlSampleHammered(u, v, rep, wear, hasTint, tintCol, seedBase)
			case "antique":
				col, hVal, rough, aoBias = tgldlSampleAntique(u, v, rep, wear, hasTint, tintCol, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = tgldlClamp(hVal, 0, 1)
			rough = tgldlClamp(rough, 0.04, 0.98)
			aoBias = tgldlClamp(aoBias, 0.15, 1.0)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			r8 := tgldlToByte(col.r)
			g8 := tgldlToByte(col.g)
			b8 := tgldlToByte(col.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += rough
			sumHeight += hVal
		}
	}

	normalStrength := 3.2
	switch opts.Style {
	case "baroque":
		normalStrength = 2.6
	case "hammered":
		normalStrength = 4.2
	case "antique":
		normalStrength = 3.8
	}

	normalImg := tgldlHeightToNormal(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tgldlComputeAO(heightBuf, aoBiasBuf, w, h)
	roughImg := tgldlScalarToGray(roughBuf, w, h)
	heightImg := tgldlScalarToGray(heightBuf, w, h)

	invTotal := 1.0 / float64(total)
	return &tgldlMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           meanAO,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: tgldlSeamlessEdgeDiff(albedoImg),
	}, nil
}

// tgldlSampleBaroque generates overlapping square 24k gold-leaf sheets laid over subtle
// gesso plaster with delicate foil-lap seam ridges, ultra-glossy burnished highlights,
// and micro-wrinkled leaf grain.
func tgldlSampleBaroque(u, v float64, rep int, wear float64, hasTint bool, tintCol tgldlRGB, seed uint64) (tgldlRGB, float64, float64, float64) {
	// Subtle organic warp of sheet boundaries (strictly periodic).
	warpU := (tgldlTileFBM(u, v, rep*2, rep*2, 3, seed^0x11) - 0.5) * 0.018
	warpV := (tgldlTileFBM(u, v, rep*2, rep*2, 3, seed^0x22) - 0.5) * 0.018

	su := math.Mod(u*float64(rep)+0.5+warpU+float64(rep), float64(rep))
	sv := math.Mod(v*float64(rep)+0.5+warpV+float64(rep), float64(rep))
	cellX := int(math.Floor(su)) % rep
	cellY := int(math.Floor(sv)) % rep
	fu := su - math.Floor(su)
	fv := sv - math.Floor(sv)

	// Per-sheet deterministic variation for individual 24k leaves.
	sheetH := tgldlHashFloat(cellX, cellY, rep, rep, seed^0x101)
	sheetHue := tgldlHashFloat(cellX, cellY, rep, rep, seed^0x102)
	sheetBurnish := tgldlHashFloat(cellX, cellY, rep, rep, seed^0x103)

	// Foil-lap seam ridges along overlapping sheet borders.
	lapWidth := 0.055
	distU := math.Min(fu, 1.0-fu)
	distV := math.Min(fv, 1.0-fv)

	lapRidgeU := tgldlSmoothstep(lapWidth, 0.0, distU)
	lapRidgeV := tgldlSmoothstep(lapWidth, 0.0, distV)
	lapCreaseU := tgldlSmoothstep(lapWidth*0.28, 0.0, distU)
	lapCreaseV := tgldlSmoothstep(lapWidth*0.28, 0.0, distV)

	lapRidge := math.Max(lapRidgeU, lapRidgeV)
	lapDouble := lapRidgeU * lapRidgeV
	lapCrease := math.Max(lapCreaseU, lapCreaseV)

	// Underlying subtle gesso plaster waves and micro-wrinkled leaf grain.
	plaster := tgldlTileFBM(u, v, rep*2, rep*2, 3, seed^0x201)
	wrinkle := tgldlTileRidgedFBM(u, v, rep*6, rep*6, 4, seed^0x202)
	microGrain := tgldlTileFBM(u, v, rep*14, rep*14, 3, seed^0x203)
	// Directional agate-stone burnishing streaks.
	burnishStreak := tgldlTileFBM(u, v, rep*10, rep*2, 3, seed^0x204)

	// Heightfield: plaster base + sheet elevation + foil-lap overlap ridge + micro-wrinkles.
	hVal := 0.44 +
		(plaster-0.5)*0.16 +
		(sheetH-0.5)*0.04 +
		lapRidge*0.14 +
		lapDouble*0.05 -
		lapCrease*0.09 +
		(wrinkle-0.5)*0.07 +
		(microGrain-0.5)*0.03

	// Rich 24k Baroque gold palette.
	goldDeep := tgldlRGB{0.78, 0.56, 0.16}
	goldMid := tgldlRGB{0.92, 0.74, 0.28}
	goldBright := tgldlRGB{0.99, 0.87, 0.46}
	if hasTint {
		goldDeep = tgldlApplyTint(goldDeep, tintCol)
		goldMid = tgldlApplyTint(goldMid, tintCol)
		goldBright = tgldlApplyTint(goldBright, tintCol)
	}

	// Combine sheet tone, burnished highlights, and micro-wrinkle sheen.
	tone := tgldlClamp(0.45+(sheetHue-0.5)*0.24+(burnishStreak-0.5)*0.22+lapRidge*0.14, 0, 1)
	col := tgldlLerpRGB(goldDeep, goldMid, tone)
	burnishAmt := tgldlSmoothstep(0.42, 0.85, burnishStreak*0.65+sheetBurnish*0.35)
	col = tgldlLerpRGB(col, goldBright, burnishAmt*0.48)

	// Subtle dark hair-line along the immediate overlap crease.
	col = tgldlLerpRGB(col, tgldlRGB{col.r * 0.72, col.g * 0.68, col.b * 0.60}, lapCrease*0.45)

	// Ultra-glossy burnished low-roughness highlights; slightly rougher in wrinkles & seams.
	rough := 0.10 + (1.0-burnishAmt)*0.11 + wrinkle*0.07 + lapCrease*0.14 + (microGrain-0.5)*0.04

	// Subtle rubbing wear along seams and high plaster spots.
	aoBias := 1.0 - lapCrease*0.26 - (1.0-wrinkle)*0.06
	if wear > 0 {
		wearField := tgldlTileFBM(u, v, rep*4, rep*4, 4, seed^0x305)
		rubMask := tgldlSmoothstep(1.0-wear*0.72, 1.0-wear*0.22, wearField*0.68+lapRidge*0.32)
		dullGold := tgldlRGB{col.r * 0.74, col.g * 0.65, col.b * 0.52}
		boleHint := tgldlRGB{0.58, 0.24, 0.16}
		wornCol := tgldlLerpRGB(dullGold, boleHint, rubMask*wear*0.45)
		col = tgldlLerpRGB(col, wornCol, rubMask*wear*0.65)
		rough += rubMask * wear * 0.34
		hVal -= rubMask * wear * 0.05
		aoBias -= rubMask * wear * 0.12
	}

	return col, hVal, rough, aoBias
}

// tgldlSampleHammered generates hand-beaten ancient temple gold sheet covered in
// overlapping concave planishing hammer dimples with crisp faceted reflections and
// warm burnished ridges.
func tgldlSampleHammered(u, v float64, rep int, wear float64, hasTint bool, tintCol tgldlRGB, seed uint64) (tgldlRGB, float64, float64, float64) {
	p1 := rep * 3
	p2 := rep * 5

	f1a, _, edgeA, hashA, dxA, dyA := tgldlTileVoronoi(u, v, p1, p1, 0.82, seed^0x401)
	f1b, _, edgeB, hashB, dxB, dyB := tgldlTileVoronoi(u, v, p2, p2, 0.86, seed^0x402)

	// Concave parabolic planishing hammer bowls.
	bowlA := tgldlClamp(f1a*f1a*1.45, 0, 1)
	bowlB := tgldlClamp(f1b*f1b*1.35, 0, 1)
	dimpleH := bowlA*0.68 + bowlB*0.32

	// Crisp raised ridges where overlapping hammer blows meet.
	ridgeA := tgldlSmoothstep(0.18, 0.0, edgeA)
	ridgeB := tgldlSmoothstep(0.16, 0.0, edgeB)
	ridge := math.Max(ridgeA, ridgeB*0.65)

	// Subtle per-dimple directional facet tilt catching light.
	facetAngleA := hashA * 2.0 * math.Pi
	facetLightA := 0.5 + 0.5*(dxA*math.Cos(facetAngleA)+dyA*math.Sin(facetAngleA))*1.6
	facetAngleB := hashB * 2.0 * math.Pi
	facetLightB := 0.5 + 0.5*(dxB*math.Cos(facetAngleB)+dyB*math.Sin(facetAngleB))*1.4
	facetLight := tgldlClamp(facetLightA*0.65+facetLightB*0.35, 0, 1)

	micro := tgldlTileFBM(u, v, rep*12, rep*12, 3, seed^0x403)
	broad := tgldlTileFBM(u, v, rep*2, rep*2, 3, seed^0x404)

	hVal := 0.22 + dimpleH*0.52 + ridge*0.18 + (broad-0.5)*0.08 + (micro-0.5)*0.03

	// Ancient temple gold palette.
	goldRecess := tgldlRGB{0.66, 0.45, 0.13}
	goldBody := tgldlRGB{0.89, 0.69, 0.24}
	goldRidge := tgldlRGB{0.99, 0.86, 0.44}
	if hasTint {
		goldRecess = tgldlApplyTint(goldRecess, tintCol)
		goldBody = tgldlApplyTint(goldBody, tintCol)
		goldRidge = tgldlApplyTint(goldRidge, tintCol)
	}

	col := tgldlLerpRGB(goldRecess, goldBody, tgldlClamp(0.32+dimpleH*0.52+(hashA-0.5)*0.22, 0, 1))
	col = tgldlLerpRGB(col, goldRidge, tgldlClamp(ridge*0.62+facetLight*0.26, 0, 1))

	// Burnished ridges are glossy; concave bowl centers hold slightly higher roughness.
	rough := 0.25 - ridge*0.13 + (1.0-dimpleH)*0.09 + (micro-0.5)*0.04
	aoBias := 0.78 + dimpleH*0.16 + ridge*0.06

	if wear > 0 {
		patinaNoise := tgldlTileFBM(u, v, rep*4, rep*4, 4, seed^0x405)
		// Patina settles inside concave hammer dimple centers.
		patinaMask := tgldlSmoothstep(0.58-wear*0.38, 0.92-wear*0.20, (1.0-dimpleH)*0.62+patinaNoise*0.38)
		tarnish := tgldlRGB{0.34, 0.23, 0.11}
		col = tgldlLerpRGB(col, tarnish, patinaMask*wear*0.72)
		rough += patinaMask * wear * 0.42
		aoBias -= patinaMask * wear * 0.22
	}

	return col, hVal, rough, aoBias
}

// tgldlSampleAntique generates aged Renaissance gilt wood/plaster where worn rubbing
// exposes warm terracotta-red Armenian bole clay primer underneath flaking gold foil,
// with dark tarnished oxidation in fine craquelure cracks.
func tgldlSampleAntique(u, v float64, rep int, wear float64, hasTint bool, tintCol tgldlRGB, seed uint64) (tgldlRGB, float64, float64, float64) {
	// Laid gold-leaf grid seams underneath the aging.
	su := math.Mod(u*float64(rep)+0.5, float64(rep))
	sv := math.Mod(v*float64(rep)+0.5, float64(rep))
	cellX := int(math.Floor(su)) % rep
	cellY := int(math.Floor(sv)) % rep
	fu := su - math.Floor(su)
	fv := sv - math.Floor(sv)
	sheetTone := tgldlHashFloat(cellX, cellY, rep, rep, seed^0x501)
	seamDist := math.Min(math.Min(fu, 1.0-fu), math.Min(fv, 1.0-fv))
	seamLine := tgldlSmoothstep(0.045, 0.0, seamDist)

	// Domain-warped periodic craquelure crack network (primary + fine secondary).
	wu := u + (tgldlTileFBM(u, v, rep*3, rep*3, 3, seed^0x502)-0.5)*0.045
	wv := v + (tgldlTileFBM(u, v, rep*3, rep*3, 3, seed^0x503)-0.5)*0.045
	_, _, crackEdge1, _, _, _ := tgldlTileVoronoi(wu, wv, rep*4, rep*4, 0.88, seed^0x504)
	_, _, crackEdge2, _, _, _ := tgldlTileVoronoi(wu, wv, rep*9, rep*9, 0.90, seed^0x505)

	crack1 := tgldlSmoothstep(0.065, 0.008, crackEdge1)
	crack2 := tgldlSmoothstep(0.055, 0.006, crackEdge2) * 0.72
	crackMask := tgldlClamp(math.Max(crack1, crack2), 0, 1)

	// Rubbing & flaking mask exposing terracotta Armenian bole clay underneath.
	rubBroad := tgldlTileFBM(u, v, rep*2, rep*2, 4, seed^0x506)
	rubDetail := tgldlTileFBM(u, v, rep*6, rep*6, 4, seed^0x507)
	rubSignal := rubBroad*0.62 + rubDetail*0.26 + seamLine*0.12
	// Even at low wear, antique style shows subtle bole edges; higher wear flakes broadly.
	effectiveWear := tgldlClamp(0.18+wear*0.78, 0.12, 0.96)
	boleThresh := 0.82 - effectiveWear*0.50
	boleMask := tgldlSmoothstep(boleThresh-0.06, boleThresh+0.07, rubSignal)
	flakeEdge := tgldlSmoothstep(boleThresh-0.09, boleThresh-0.01, rubSignal) * (1.0 - boleMask)

	// Wood/plaster substrate grain and subtle gesso pitting.
	plaster := tgldlTileFBM(u, v, rep*3, rep*3, 3, seed^0x508)
	woodGrain := tgldlTileFBM(u, v, rep*2, rep*12, 3, seed^0x509)
	micro := tgldlTileFBM(u, v, rep*14, rep*14, 3, seed^0x50A)

	// Aged gold foil sits above the exposed bole clay; craquelure carves sharp trenches.
	foilStep := (1.0 - boleMask) * 0.18
	hVal := 0.36 +
		foilStep +
		(plaster-0.5)*0.12 +
		(woodGrain-0.5)*0.06*boleMask +
		seamLine*0.05*(1.0-boleMask) +
		flakeEdge*0.04 -
		crackMask*0.24 +
		(micro-0.5)*0.03

	// Aged antique gold palette.
	goldAgedDark := tgldlRGB{0.64, 0.47, 0.17}
	goldAgedMid := tgldlRGB{0.82, 0.65, 0.27}
	goldAgedBright := tgldlRGB{0.93, 0.78, 0.39}
	if hasTint {
		goldAgedDark = tgldlApplyTint(goldAgedDark, tintCol)
		goldAgedMid = tgldlApplyTint(goldAgedMid, tintCol)
		goldAgedBright = tgldlApplyTint(goldAgedBright, tintCol)
	}

	goldCol := tgldlLerpRGB(goldAgedDark, goldAgedMid, tgldlClamp(0.45+(sheetTone-0.5)*0.30+(plaster-0.5)*0.20, 0, 1))
	goldCol = tgldlLerpRGB(goldCol, goldAgedBright, tgldlSmoothstep(0.55, 0.88, plaster)*0.35)

	// Warm terracotta-red Armenian bole clay primer.
	boleDark := tgldlRGB{0.44, 0.14, 0.10}
	boleBright := tgldlRGB{0.66, 0.24, 0.16}
	boleCol := tgldlLerpRGB(boleDark, boleBright, tgldlClamp(0.35+woodGrain*0.45+(micro-0.5)*0.20, 0, 1))

	// Blend surviving gold foil with exposed bole clay.
	col := tgldlLerpRGB(goldCol, boleCol, boleMask)

	// Dark tarnished oxidation in craquelure cracks and flaking foil edges.
	tarnishCol := tgldlRGB{0.17, 0.12, 0.08}
	tarnishHalo := tgldlClamp(crackMask*0.88+flakeEdge*(0.35+0.30*wear), 0, 1)
	col = tgldlLerpRGB(col, tarnishCol, tarnishHalo)

	// Strong roughness contrast: burnished gold (low) vs matte bole clay & oxidized cracks (high).
	goldRough := 0.20 + (1.0-plaster)*0.10 + seamLine*0.08 + wear*0.08
	boleRough := 0.72 + (micro-0.5)*0.10 + (1.0-woodGrain)*0.08
	rough := tgldlLerp(goldRough, boleRough, boleMask)
	rough = tgldlLerp(rough, 0.90, crackMask*0.85)
	rough = tgldlClamp(rough+flakeEdge*0.14, 0.08, 0.96)

	aoBias := 1.0 - crackMask*0.58 - flakeEdge*0.24 - seamLine*0.10*(1.0-boleMask)
	return col, hVal, rough, aoBias
}

func tgldlApplyTint(base, tint tgldlRGB) tgldlRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := math.Max(0.08, 0.2126*tint.r+0.7152*tint.g+0.0722*tint.b)
	scale := luma / tintLuma
	tinted := tgldlRGB{
		r: tgldlClamp(tint.r*scale, 0, 1),
		g: tgldlClamp(tint.g*scale, 0, 1),
		b: tgldlClamp(tint.b*scale, 0, 1),
	}
	return tgldlLerpRGB(base, tinted, 0.85)
}

func tgldlHeightToNormal(hb []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// 3x3 periodic Sobel gradient for smooth, tileable tangent-space normals.
			tl := hb[ym*w+xm]
			tc := hb[ym*w+x]
			tr := hb[ym*w+xp]
			ml := hb[y*w+xm]
			mr := hb[y*w+xp]
			bl := hb[yp*w+xm]
			bc := hb[yp*w+x]
			br := hb[yp*w+xp]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tgldlToByte(nx*0.5 + 0.5),
				G: tgldlToByte(ny*0.5 + 0.5),
				B: tgldlToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tgldlComputeAO(hb, bias []float64, w, h int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	offsets := [][2]int{
		{-1, 0}, {1, 0}, {0, -1}, {0, 1},
		{-2, -2}, {2, -2}, {-2, 2}, {2, 2},
		{-4, 0}, {4, 0}, {0, -4}, {0, 4},
	}
	var sum float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := hb[idx]
			var occ float64
			for _, off := range offsets {
				sx := (x + off[0]%w + w) % w
				sy := (y + off[1]%h + h) % h
				diff := hb[sy*w+sx] - hc
				if diff > 0 {
					occ += diff
				}
			}
			cavity := 1.0 - tgldlClamp(occ*0.42, 0, 0.55)
			ao := tgldlClamp(cavity*bias[idx], 0.12, 1.0)
			sum += ao
			v8 := tgldlToByte(ao)
			img.SetNRGBA(x, y, color.NRGBA{R: v8, G: v8, B: v8, A: 255})
		}
	}
	return img, sum / float64(w*h)
}

func tgldlScalarToGray(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v8 := tgldlToByte(buf[y*w+x])
			img.SetNRGBA(x, y, color.NRGBA{R: v8, G: v8, B: v8, A: 255})
		}
	}
	return img
}

func tgldlSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		i0 := img.PixOffset(0, y)
		i1 := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
		}
	}
	for x := 0; x < w; x++ {
		i0 := img.PixOffset(x, 0)
		i1 := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
		}
	}
	return sum / float64(3*(w+h))
}

func tgldlMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tgldlHash2D(ix, iy, px, py int, seed uint64) uint64 {
	wx := uint64(tgldlMod(ix, px))
	wy := uint64(tgldlMod(iy, py))
	h := seed ^ (wx * 0x9E3779B97F4A7C15) ^ (wy * 0xBF58476D1CE4E5B9)
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tgldlHashFloat(ix, iy, px, py int, seed uint64) float64 {
	return float64(tgldlHash2D(ix, iy, px, py, seed)>>11) * (1.0 / float64(uint64(1)<<53))
}

func tgldlTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	v00 := tgldlHashFloat(ix, iy, px, py, seed)
	v10 := tgldlHashFloat(ix+1, iy, px, py, seed)
	v01 := tgldlHashFloat(ix, iy+1, px, py, seed)
	v11 := tgldlHashFloat(ix+1, iy+1, px, py, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tgldlTileFBM(u, v float64, basePX, basePY, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	px, py := basePX, basePY
	for i := 0; i < octaves; i++ {
		sum += amp * tgldlTileValueNoise(u, v, px, py, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	return sum / norm
}

func tgldlTileRidgedFBM(u, v float64, basePX, basePY, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	px, py := basePX, basePY
	for i := 0; i < octaves; i++ {
		n := tgldlTileValueNoise(u, v, px, py, seed+uint64(i)*0x517CC1B7)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	return sum / norm
}

func tgldlTileVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, edgeDist, cellHash, dx, dy float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			cy := iy + oy
			rx := 0.5 + (tgldlHashFloat(cx, cy, px, py, seed^0xA1)-0.5)*jitter
			ry := 0.5 + (tgldlHashFloat(cx, cy, px, py, seed^0xB2)-0.5)*jitter
			ddx := x - (float64(cx) + rx)
			ddy := y - (float64(cy) + ry)
			d := math.Hypot(ddx, ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = tgldlHashFloat(cx, cy, px, py, seed^0xC3)
				dx = ddx
				dy = ddy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	edgeDist = f2 - f1
	return f1, f2, edgeDist, cellHash, dx, dy
}

func tgldlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tgldlLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgldlLerpRGB(a, b tgldlRGB, t float64) tgldlRGB {
	t = tgldlClamp(t, 0, 1)
	return tgldlRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tgldlSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgldlClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tgldlToByte(v float64) uint8 {
	return uint8(math.Round(tgldlClamp(v, 0, 1) * 255.0))
}
