package texce

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tcrmcDefaultStyle  = "zellige"
	tcrmcDefaultSize   = 512
	tcrmcMinSize       = 16
	tcrmcMaxSize       = 4096
	tcrmcDefaultRepeat = 3
	tcrmcMinRepeat     = 1
	tcrmcMaxRepeat     = 32
	tcrmcDefaultWear   = 0.25
	tcrmcMinWear       = 0.0
	tcrmcMaxWear       = 1.0
	tcrmcDefaultSeed   = int64(1)
)

var tcrmcStyles = []string{"zellige", "roman", "pool"}

var TexceramicmosaicCommand = &clikit.Command{
	Name:    "texceramicmosaic",
	Summary: "Synthesize seamless procedural Moroccan zellige star-and-cross ceramic, Roman stone tesserae, and glossy pool glass mosaic PBR texture sets",
	Define:  tcrmcDefine,
	Out:     clikit.OutMaps,
}

type tcrmcOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrmcReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	GroutFraction    float64 `json:"groutFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrmcResult struct {
	clikit.Result
	tcrmcReport
}

type tcrmcRGB struct {
	r, g, b float64
}

type tcrmcSample struct {
	albedo    tcrmcRGB
	height    float64
	roughness float64
	grout     float64
	tiltX     float64
	tiltY     float64
}

type tcrmcMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	groutFraction    float64
	seamlessEdgeDiff float64
}

func tcrmcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "style", tcrmcDefaultStyle, "ceramic or tesserae mosaic `style` ("+strings.Join(tcrmcStyles, ", ")+"); kiln gen tex ceramic makes more tiled walls, with rows, grout and colors to set")
	size := clikit.SizeVar(fs, tcrmcDefaultSize, tcrmcMinSize, tcrmcMaxSize)
	fs.IntVar(&repeat, "repeat", tcrmcDefaultRepeat, fmt.Sprintf("mosaic pattern `repeat` count per tile axis (%d..%d)", tcrmcMinRepeat, tcrmcMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color tint override for mosaic glaze or stone")
	fs.Float64Var(&wear, "wear", tcrmcDefaultWear, fmt.Sprintf("aging, crazing, chipping, and grime `wear` (%g..%g)", tcrmcMinWear, tcrmcMaxWear))
	fs.Int64Var(&seed, "seed", tcrmcDefaultSeed, "deterministic integer `seed` for tile variation and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ceramicmosaic takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex ceramicmosaic requires -o <folder or albedo.png>")
		}

		style, err := tcrmcParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcrmcCheckIntRange("repeat", repeat, tcrmcMinRepeat, tcrmcMaxRepeat); err != nil {
			return err
		}
		if err := tcrmcCheckFloatRange("wear", wear, tcrmcMinWear, tcrmcMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tcrmcParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tcrmcOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcrmcGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tcrmcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texceramicmosaic"},
			tcrmcReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, grout=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.GroutFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrmcParseStyle(raw string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	for _, s := range tcrmcStyles {
		if key == s {
			return key, nil
		}
	}
	return "", fmt.Errorf("expected %s, got %q", strings.Join(tcrmcStyles, ", "), raw)
}

func tcrmcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrmcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcrmcParseHexColor(raw string) (tcrmcRGB, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tcrmcRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tcrmcRGB{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return tcrmcRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func tcrmcGenerateFiles(opts tcrmcOptions) (tcrmcReport, error) {
	maps, err := tcrmcSynthesize(opts)
	if err != nil {
		return tcrmcReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tcrmcReport{}, fmt.Errorf("create output directory %q: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughnessPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tcrmcWritePNG(f.path, f.img); err != nil {
			return tcrmcReport{}, err
		}
	}

	report := tcrmcReport{
		OutDir:           clikit.MapDir(opts.OutDir),
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughnessPath,
		AO:               aoPath,
		Height:           heightPath,
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tcrmcRound4(maps.meanLuminance),
		MeanRoughness:    tcrmcRound4(maps.meanRoughness),
		MeanAO:           tcrmcRound4(maps.meanAO),
		MeanHeight:       tcrmcRound4(maps.meanHeight),
		GroutFraction:    tcrmcRound4(maps.groutFraction),
		SeamlessEdgeDiff: tcrmcRound4(maps.seamlessEdgeDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tcrmcWritePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %q: %w", path, err)
	}
	return nil
}

func tcrmcSynthesize(opts tcrmcOptions) (*tcrmcMaps, error) {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedo := image.NewNRGBA(rect)
	normal := image.NewNRGBA(rect)
	roughness := image.NewNRGBA(rect)
	ao := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	hasTint := false
	var tintColor tcrmcRGB
	if opts.Tint != "" {
		c, err := tcrmcParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		hasTint = true
		tintColor = c
	}

	seedU := tcrmcMixSeed(opts.Seed)
	heights := make([]float64, w*h)
	grouts := make([]float64, w*h)
	tiltXs := make([]float64, w*h)
	tiltYs := make([]float64, w*h)

	var sumLuma, sumRough, sumHeight, sumGrout float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			var s tcrmcSample
			switch opts.Style {
			case "zellige":
				s = tcrmcEvalZellige(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedU)
			case "roman":
				s = tcrmcEvalRoman(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedU)
			case "pool":
				s = tcrmcEvalPool(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedU)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			idx := y*w + x
			heights[idx] = tcrmcClamp(s.height, 0, 1)
			grouts[idx] = tcrmcClamp(s.grout, 0, 1)
			tiltXs[idx] = s.tiltX
			tiltYs[idx] = s.tiltY

			c := tcrmcRGB{
				r: tcrmcClamp(s.albedo.r, 0, 1),
				g: tcrmcClamp(s.albedo.g, 0, 1),
				b: tcrmcClamp(s.albedo.b, 0, 1),
			}
			off := albedo.PixOffset(x, y)
			albedo.Pix[off] = tcrmcToByte(c.r)
			albedo.Pix[off+1] = tcrmcToByte(c.g)
			albedo.Pix[off+2] = tcrmcToByte(c.b)
			albedo.Pix[off+3] = 255

			rVal := tcrmcClamp(s.roughness, 0.02, 1.0)
			tcrmcSetGray(roughness, x, y, rVal)
			tcrmcSetGray(heightImg, x, y, heights[idx])

			sumLuma += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumRough += rVal
			sumHeight += heights[idx]
			sumGrout += grouts[idx]
		}
	}

	// Normal strength scales slightly by style and resolution for consistent relief across sizes.
	normalScale := 3.6
	aoStrength := 1.4
	switch opts.Style {
	case "zellige":
		normalScale = 4.2
		aoStrength = 1.45
	case "roman":
		normalScale = 4.8
		aoStrength = 1.65
	case "pool":
		normalScale = 3.8
		aoStrength = 1.35
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	resScaleX := max(float64(w)/512.0, 0.35)
	resScaleY := max(float64(h)/512.0, 0.35)
	gradStrengthX := normalScale * resScaleX
	gradStrengthY := normalScale * resScaleY

	aoRadius := max(1, min(w, h)/64)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w

			// Periodic Sobel height gradient for crisp, seamless tangent-space normals.
			tl := heights[ym1*w+xm1]
			tc := heights[ym1*w+x]
			tr := heights[ym1*w+xp1]
			ml := heights[y*w+xm1]
			mr := heights[y*w+xp1]
			bl := heights[yp1*w+xm1]
			bc := heights[yp1*w+x]
			br := heights[yp1*w+xp1]

			dhdx := (tr + 2.0*mr + br - tl - 2.0*ml - bl) * 0.125
			dhdy := (bl + 2.0*bc + br - tl - 2.0*tc - tr) * 0.125

			idx := y*w + x
			nx := -dhdx*gradStrengthX + tiltXs[idx]
			ny := -dhdy*gradStrengthY + tiltYs[idx]
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := normal.PixOffset(x, y)
			normal.Pix[off] = tcrmcToByte(nx*0.5 + 0.5)
			normal.Pix[off+1] = tcrmcToByte(ny*0.5 + 0.5)
			normal.Pix[off+2] = tcrmcToByte(nz*0.5 + 0.5)
			normal.Pix[off+3] = 255

			// Periodic 8-tap cavity AO combined with explicit recessed grout occlusion.
			hCenter := heights[idx]
			var hRing float64
			for _, d := range tcrmcAOKernel {
				sx := (x + d[0]*aoRadius + w*4) % w
				sy := (y + d[1]*aoRadius + h*4) % h
				hRing += heights[sy*w+sx]
			}
			hRing /= float64(len(tcrmcAOKernel))
			cavity := math.Max(0, hRing-hCenter)
			aoVal := 1.0 - cavity*aoStrength - grouts[idx]*0.34
			aoVal = tcrmcClamp(aoVal, 0.25, 1.0)
			tcrmcSetGray(ao, x, y, aoVal)
			sumAO += aoVal
		}
	}

	totalPx := float64(w * h)
	seamDiff := tcrmcComputeSeamlessEdgeDiff(heightImg, albedo)

	return &tcrmcMaps{
		albedo:           albedo,
		normal:           normal,
		roughness:        roughness,
		ao:               ao,
		height:           heightImg,
		meanLuminance:    sumLuma / totalPx,
		meanRoughness:    sumRough / totalPx,
		meanAO:           sumAO / totalPx,
		meanHeight:       sumHeight / totalPx,
		groutFraction:    sumGrout / totalPx,
		seamlessEdgeDiff: seamDiff,
	}, nil
}

var tcrmcAOKernel = [8][2]int{
	{-1, 0}, {1, 0}, {0, -1}, {0, 1},
	{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
}

// tcrmcEvalZellige synthesizes hand-glazed Moroccan 8-point star-and-cross ceramic tiles.
func tcrmcEvalZellige(u, v float64, repeat int, wear float64, hasTint bool, tint tcrmcRGB, seed uint64) tcrmcSample {
	const invSqrt2 = 0.7071067811865476
	const rStar = 0.5 * invSqrt2 // 0.35355339: tips of adjacent 8-point stars meet cleanly

	gx := u * float64(repeat)
	gy := v * float64(repeat)

	// Slight hand-cut organic wobble in periodic UV space so grout lines feel artisan-cut.
	wobbleX := (tcrmcTileFBM(u, v, repeat*6, repeat*6, 2, seed^0x101) - 0.5) * 0.012
	wobbleY := (tcrmcTileFBM(u, v, repeat*6, repeat*6, 2, seed^0x202) - 0.5) * 0.012
	wx := gx + wobbleX
	wy := gy + wobbleY

	baseCX := int(math.Floor(wx))
	baseCY := int(math.Floor(wy))

	// Evaluate minimum signed distance to all 8-point stars in the 3x3 neighborhood.
	minStarD := 1e9
	starCellX, starCellY := 0, 0
	var starLX, starLY float64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := baseCX + dx
			cy := baseCY + dy
			lx := wx - (float64(cx) + 0.5)
			ly := wy - (float64(cy) + 0.5)

			dAxis := math.Max(math.Abs(lx), math.Abs(ly)) - rStar
			dDiag := (math.Abs(lx)+math.Abs(ly))*invSqrt2 - rStar
			dStar := math.Min(dAxis, dDiag)
			if dStar < minStarD {
				minStarD = dStar
				starCellX = tcrmcWrapInt(cx, repeat)
				starCellY = tcrmcWrapInt(cy, repeat)
				starLX = lx
				starLY = ly
			}
		}
	}

	// Complement outside stars forms exact Moroccan 4-point crosses centered on integer grid vertices.
	crossCX := tcrmcWrapInt(int(math.Floor(wx+0.5)), repeat)
	crossCY := tcrmcWrapInt(int(math.Floor(wy+0.5)), repeat)
	crossLX := wx - math.Floor(wx+0.5)
	crossLY := wy - math.Floor(wy+0.5)

	isStar := minStarD < 0
	edgeDist := math.Abs(minStarD)
	halfGrout := 0.019

	var tileIDx, tileIDy, tileKind int
	var localX, localY float64
	if isStar {
		tileIDx, tileIDy, tileKind = starCellX, starCellY, 0
		localX, localY = starLX, starLY
	} else {
		tileIDx, tileIDy, tileKind = crossCX, crossCY, 1
		localX, localY = crossLX, crossLY
	}

	h0 := tcrmcHash01(tileIDx*3+tileKind, tileIDy*5+tileKind*11, seed^0x31415)
	h1 := tcrmcHash01(tileIDx*7+tileKind*13, tileIDy*3+19, seed^0x27182)
	h2 := tcrmcHash01(tileIDx*11+29, tileIDy*13+tileKind*17, seed^0x16180)
	h3 := tcrmcHash01(tileIDx*17+3, tileIDy*19+tileKind*23, seed^0x42424)

	// Grout mask: 1 in mortar seam, 0 on glazed tile face.
	groutMask := 1.0 - tcrmcSmoothstep(halfGrout*0.72, halfGrout*1.22, edgeDist)
	bevel := tcrmcSmoothstep(halfGrout*0.9, halfGrout+0.048, edgeDist)

	// Hand-glazed Moroccan palette: cobalt blue, turquoise, saffron gold, warm ivory.
	cobalt := tcrmcRGB{0.08, 0.24, 0.58}
	turquoise := tcrmcRGB{0.08, 0.54, 0.56}
	saffron := tcrmcRGB{0.82, 0.62, 0.16}
	ivory := tcrmcRGB{0.91, 0.88, 0.80}

	var baseCol tcrmcRGB
	if isStar {
		// Alternate cobalt and turquoise stars with saffron-gold accent stars.
		parity := (tileIDx + tileIDy) & 1
		if h0 > 0.82 {
			baseCol = saffron
		} else if parity == 0 {
			baseCol = cobalt
		} else {
			baseCol = turquoise
		}
	} else {
		// Crosses are predominantly warm glazed ivory with occasional pale turquoise glaze.
		if h0 > 0.88 {
			baseCol = tcrmcLerpRGB(ivory, turquoise, 0.35)
		} else {
			baseCol = ivory
		}
	}

	if hasTint {
		if isStar {
			baseCol = tcrmcApplyTint(baseCol, tint, 0.72)
		} else {
			// Keep crosses lighter for classic star-and-cross contrast even when tinted.
			baseCol = tcrmcApplyTint(baseCol, tcrmcLerpRGB(tint, tcrmcRGB{0.96, 0.94, 0.90}, 0.62), 0.45)
		}
	}

	// Kiln-fired glaze tonal pooling: slightly darker/richer glaze near bevel edges and organic mottling.
	glazeMottle := tcrmcTileFBM(u, v, repeat*5, repeat*5, 3, seed^0x55AA)
	edgePool := (1.0 - bevel) * 0.22
	tileTone := 0.88 + 0.24*h1 + (glazeMottle-0.5)*0.14 - edgePool
	tileCol := tcrmcScaleRGB(baseCol, tileTone)

	// Subtle kiln glaze ripple and hand-cut tile tilt.
	ripple := (tcrmcTileFBM(u, v, repeat*8, repeat*8, 3, seed^0x7711) - 0.5) * 0.055
	tileTiltX := (h2 - 0.5) * 0.22
	tileTiltY := (h3 - 0.5) * 0.22
	tiltHeight := localX*tileTiltX*0.25 + localY*tileTiltY*0.25

	// Wear: glaze crazing (fine crackle), chipped edges revealing terracotta clay, mortar grime.
	terracottaClay := tcrmcRGB{0.64, 0.37, 0.24}
	chipNoise := tcrmcTileFBM(u, v, repeat*12, repeat*12, 3, seed^0x9933)
	chipZone := (1.0 - tcrmcSmoothstep(halfGrout, halfGrout+0.075, edgeDist)) * (1.0 - groutMask)
	chipMask := tcrmcSmoothstep(0.68-wear*0.26, 0.82-wear*0.22, chipNoise) * chipZone * tcrmcSmoothstep(0.05, 0.45, wear)

	_, crazeEdge := tcrmcTileVoronoi(u, v, repeat*7, repeat*7, seed^0xC0DE)
	crazeMask := tcrmcSmoothstep(0.74, 0.96, crazeEdge) * wear * 0.65 * (1.0 - groutMask)

	tileCol = tcrmcLerpRGB(tileCol, terracottaClay, chipMask*0.9)
	tileCol = tcrmcLerpRGB(tileCol, tcrmcRGB{0.26, 0.24, 0.21}, crazeMask*0.35)

	// Mortar color with sandy grain and wear grime.
	mortarGrain := tcrmcTileFBM(u, v, repeat*16, repeat*16, 2, seed^0xBEEF)
	mortarCol := tcrmcRGB{0.73, 0.69, 0.62}
	mortarCol = tcrmcScaleRGB(mortarCol, 0.88+0.22*mortarGrain)
	mortarCol = tcrmcLerpRGB(mortarCol, tcrmcRGB{0.34, 0.31, 0.27}, wear*0.55)

	finalAlbedo := tcrmcLerpRGB(tileCol, mortarCol, groutMask)

	// Height: proud glazed ceramic face with subtle hand-cut tilt, recessed matte mortar seam.
	mortarHeight := 0.22 + (mortarGrain-0.5)*0.05
	tileHeight := 0.64 + 0.22*bevel + (h0-0.5)*0.06 + ripple + tiltHeight - chipMask*0.14 - crazeMask*0.025
	finalHeight := tcrmcLerp(tileHeight, mortarHeight, groutMask)

	// Roughness: glossy hand-glazed ceramic faces vs matte recessed mortar seams.
	glazeRough := 0.14 + (h1-0.5)*0.05 + (glazeMottle-0.5)*0.04 + wear*0.14 + chipMask*0.58 + crazeMask*0.24
	mortarRough := 0.88 + (mortarGrain-0.5)*0.08
	finalRough := tcrmcLerp(glazeRough, mortarRough, groutMask)

	// Apply hand-cut glaze tilt only on tile faces.
	faceWeight := (1.0 - groutMask) * bevel
	return tcrmcSample{
		albedo:    finalAlbedo,
		height:    finalHeight,
		roughness: finalRough,
		grout:     groutMask,
		tiltX:     tileTiltX * faceWeight,
		tiltY:     tileTiltY * faceWeight,
	}
}

// tcrmcEvalRoman synthesizes classical Roman bathhouse floor mosaic stone tesserae.
func tcrmcEvalRoman(u, v float64, repeat int, wear float64, hasTint bool, tint tcrmcRGB, seed uint64) tcrmcSample {
	const motifCells = 16
	grid := repeat * motifCells

	gx := u * float64(grid)
	gy := v * float64(grid)

	tx := int(math.Floor(gx))
	ty := int(math.Floor(gy))
	wtx := tcrmcWrapInt(tx, grid)
	wty := tcrmcWrapInt(ty, grid)

	// Local coordinates inside the tessera cell in [-0.5, 0.5).
	lx := gx - float64(tx) - 0.5
	ly := gy - float64(ty) - 0.5

	h0 := tcrmcHash01(wtx, wty, seed^0x11111)
	h1 := tcrmcHash01(wtx, wty, seed^0x22222)
	h2 := tcrmcHash01(wtx, wty, seed^0x33333)
	h3 := tcrmcHash01(wtx, wty, seed^0x44444)

	// Hand-chiseled slight shift, micro-rotation, and stone edge irregularity.
	jx := (h0 - 0.5) * 0.09
	jy := (h1 - 0.5) * 0.09
	ang := (h2 - 0.5) * 0.14
	ca, sa := math.Cos(ang), math.Sin(ang)
	rx := (lx-jx)*ca - (ly-jy)*sa
	ry := (lx-jx)*sa + (ly-jy)*ca

	// Periodic stone-chip edge perturbation.
	edgeNoise := (tcrmcTileFBM(u, v, grid*2, grid*2, 2, seed^0x55555) - 0.5) * 0.075
	halfStone := 0.395 - (h3-0.5)*0.035 - wear*0.02
	dBox := tcrmcRoundedBoxSDF(rx, ry, halfStone, halfStone, 0.06) + edgeNoise

	groutMask := tcrmcSmoothstep(-0.025, 0.045, dBox)
	bevel := 1.0 - tcrmcSmoothstep(-0.14, 0.01, dBox)

	// Repeating 16x16 Roman geometric guilloche / diamond fret pattern.
	mx := wtx % motifCells
	my := wty % motifCells
	ax := math.Abs(float64(mx) - 7.5)
	ay := math.Abs(float64(my) - 7.5)
	maxA := math.Max(ax, ay)
	md := ax + ay

	// Stone palette: travertine cream, Pompeian terracotta, charcoal basalt, ochre gold.
	travertine := tcrmcRGB{0.83, 0.78, 0.68}
	terracotta := tcrmcRGB{0.65, 0.31, 0.22}
	charcoal := tcrmcRGB{0.21, 0.20, 0.19}
	ochre := tcrmcRGB{0.74, 0.56, 0.31}

	var stoneCol tcrmcRGB
	switch {
	case maxA >= 7.0:
		// Outer charcoal fret border with alternating travertine dentils.
		if (mx+my)%2 == 0 {
			stoneCol = charcoal
		} else {
			stoneCol = tcrmcLerpRGB(charcoal, travertine, 0.32)
		}
	case maxA >= 6.0 && maxA < 7.0:
		// Inner travertine framing fillet.
		stoneCol = travertine
	case md >= 6.5 && md <= 8.5:
		// Interlocking guilloche diamond band alternating terracotta and ochre.
		if (mx+my)%2 == 0 {
			stoneCol = terracotta
		} else {
			stoneCol = ochre
		}
	case md >= 4.5 && md < 6.5:
		// Charcoal outline framing the central diamond.
		stoneCol = charcoal
	case md <= 2.5:
		// Central terracotta & ochre medallion rosette.
		if maxA <= 1.0 {
			stoneCol = ochre
		} else {
			stoneCol = terracotta
		}
	case ax >= 4.0 && ay >= 4.0 && maxA < 6.0:
		// Corner diamond accents.
		stoneCol = terracotta
	default:
		// Travertine stone field.
		stoneCol = travertine
	}

	if hasTint {
		stoneCol = tcrmcApplyTint(stoneCol, tint, 0.55)
	}

	// Sedimentary mineral grain and per-tessera hue/value variation.
	stoneGrain := tcrmcTileFBM(u, v, grid*3, grid*3, 3, seed^0x66666)
	macroAge := tcrmcTileFBM(u, v, repeat*3, repeat*3, 3, seed^0x77777)
	stoneCol = tcrmcScaleRGB(stoneCol, 0.84+0.24*h0+(stoneGrain-0.5)*0.18)

	// Aged dust/patina accumulation in low wear areas and foot-traffic fading.
	dustCol := tcrmcRGB{0.58, 0.54, 0.47}
	stoneCol = tcrmcLerpRGB(stoneCol, dustCol, wear*(0.22+0.28*macroAge))

	// Lime mortar bed between stone tesserae.
	mortarGrain := tcrmcTileFBM(u, v, grid*4, grid*4, 2, seed^0x88888)
	mortarCol := tcrmcRGB{0.54, 0.50, 0.43}
	mortarCol = tcrmcScaleRGB(mortarCol, 0.85+0.25*mortarGrain)
	mortarCol = tcrmcLerpRGB(mortarCol, tcrmcRGB{0.31, 0.28, 0.24}, wear*0.5)

	finalAlbedo := tcrmcLerpRGB(stoneCol, mortarCol, groutMask)

	// Height: chiseled matte stone tops with slight per-stone elevation and tilt.
	sunken := 0.0
	if h3 > 0.94-wear*0.08 {
		sunken = 0.12 * wear
	}
	stoneHeight := 0.58 + 0.24*bevel + (h1-0.5)*0.09 + (stoneGrain-0.5)*0.08 - sunken
	mortarHeight := 0.24 + (mortarGrain-0.5)*0.06
	finalHeight := tcrmcLerp(stoneHeight, mortarHeight, groutMask)

	// Roughness: aged matte stone finish (higher than glazed ceramic/glass).
	stoneRough := 0.62 + (h2-0.5)*0.10 + (stoneGrain-0.5)*0.12 + wear*0.14
	mortarRough := 0.90 + (mortarGrain-0.5)*0.06
	finalRough := tcrmcLerp(stoneRough, mortarRough, groutMask)

	faceWeight := (1.0 - groutMask) * bevel
	return tcrmcSample{
		albedo:    finalAlbedo,
		height:    finalHeight,
		roughness: finalRough,
		grout:     groutMask,
		tiltX:     (h0 - 0.5) * 0.16 * faceWeight,
		tiltY:     (h1 - 0.5) * 0.16 * faceWeight,
	}
}

// tcrmcEvalPool synthesizes shimmering swimming-pool square glass mosaic tiles.
func tcrmcEvalPool(u, v float64, repeat int, wear float64, hasTint bool, tint tcrmcRGB, seed uint64) tcrmcSample {
	const subTiles = 4
	grid := repeat * subTiles

	gx := u * float64(grid)
	gy := v * float64(grid)

	tx := int(math.Floor(gx))
	ty := int(math.Floor(gy))
	wtx := tcrmcWrapInt(tx, grid)
	wty := tcrmcWrapInt(ty, grid)

	lx := gx - float64(tx) - 0.5
	ly := gy - float64(ty) - 0.5

	h0 := tcrmcHash01(wtx, wty, seed^0xA1A1A)
	h1 := tcrmcHash01(wtx, wty, seed^0xB2B2B)
	h2 := tcrmcHash01(wtx, wty, seed^0xC3C3C)

	// Crisp rounded square glass tile SDF with bright white waterproof grout lines.
	halfTile := 0.455
	cornerR := 0.05
	dTile := tcrmcRoundedBoxSDF(lx, ly, halfTile, halfTile, cornerR)

	groutMask := tcrmcSmoothstep(-0.008, 0.014, dTile)

	// Pillowed beveled glass profile: smooth rise from grout rim + gentle convex glass pillow dome.
	bevel := 1.0 - tcrmcSmoothstep(-0.135, 0.005, dTile)
	r2 := lx*lx + ly*ly
	pillow := math.Max(0, 1.0-r2*2.6)
	pillow = math.Sqrt(pillow)

	// Shimmering aqua, cerulean, sky-turquoise, and deep-sea teal glass palette.
	aqua := tcrmcRGB{0.18, 0.76, 0.80}
	cerulean := tcrmcRGB{0.10, 0.52, 0.78}
	deepTeal := tcrmcRGB{0.05, 0.34, 0.47}
	iceAqua := tcrmcRGB{0.46, 0.87, 0.90}

	var glassCol tcrmcRGB
	switch {
	case h0 < 0.28:
		glassCol = tcrmcLerpRGB(deepTeal, cerulean, h1)
	case h0 < 0.65:
		glassCol = tcrmcLerpRGB(cerulean, aqua, h1)
	case h0 < 0.88:
		glassCol = tcrmcLerpRGB(aqua, iceAqua, h1*0.65)
	default:
		glassCol = iceAqua
	}

	if hasTint {
		// Preserve multi-tile tonal shimmer while shifting palette to user tint.
		darkTint := tcrmcScaleRGB(tint, 0.62)
		brightTint := tcrmcLerpRGB(tint, tcrmcRGB{0.92, 0.98, 1.0}, 0.38)
		glassCol = tcrmcLerpRGB(darkTint, brightTint, 0.2+0.8*h0)
	}

	// Internal translucent glass depth: brighter center pillow, richer saturated rim, subtle iridescent swirl.
	swirl := tcrmcTileFBM(u, v, grid*2, grid*2, 2, seed^0xD4D4D)
	rimDepth := 0.80 + 0.22*pillow + (swirl-0.5)*0.08
	glassCol = tcrmcScaleRGB(glassCol, rimDepth)

	// Bright white waterproof grout with optional calcium/wear toning.
	groutNoise := tcrmcTileFBM(u, v, grid*4, grid*4, 2, seed^0xE5E5E)
	groutCol := tcrmcRGB{0.93, 0.96, 0.97}
	groutCol = tcrmcScaleRGB(groutCol, 0.94+0.08*groutNoise)
	groutCol = tcrmcLerpRGB(groutCol, tcrmcRGB{0.68, 0.72, 0.68}, wear*0.55)

	// Wear: subtle mineral limescale along beveled edges and micro-scratches on glass.
	scaleNoise := tcrmcTileFBM(u, v, grid*3, grid*3, 3, seed^0xF6F6F)
	rimZone := (1.0 - bevel) * (1.0 - groutMask)
	limescale := tcrmcSmoothstep(0.55, 0.82, scaleNoise) * wear * (0.25 + 0.75*rimZone)
	glassCol = tcrmcLerpRGB(glassCol, tcrmcRGB{0.82, 0.85, 0.84}, limescale*0.55)

	finalAlbedo := tcrmcLerpRGB(glassCol, groutCol, groutMask)

	// Height: pillowed beveled glass tops standing proud above recessed waterproof grout.
	tileHeight := 0.56 + 0.24*bevel + 0.14*pillow + (h2-0.5)*0.025
	groutHeight := 0.26 + (groutNoise-0.5)*0.03
	finalHeight := tcrmcLerp(tileHeight, groutHeight, groutMask)

	// Roughness: ultra-low glossy glass tops vs matte waterproof grout.
	glassRough := 0.035 + (h1-0.5)*0.018 + wear*0.10 + limescale*0.38
	groutRough := 0.72 + (groutNoise-0.5)*0.08 + wear*0.08
	finalRough := tcrmcLerp(glassRough, groutRough, groutMask)

	// Analytical pillow dome slope enhances smooth glass reflections.
	faceWeight := (1.0 - groutMask) * bevel
	domeTiltX := lx * 0.22 * faceWeight
	domeTiltY := ly * 0.22 * faceWeight

	return tcrmcSample{
		albedo:    finalAlbedo,
		height:    finalHeight,
		roughness: finalRough,
		grout:     groutMask,
		tiltX:     domeTiltX + (h1-0.5)*0.04*faceWeight,
		tiltY:     domeTiltY + (h2-0.5)*0.04*faceWeight,
	}
}

func tcrmcRoundedBoxSDF(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - (bx - r)
	qy := math.Abs(py) - (by - r)
	outX := math.Max(qx, 0)
	outY := math.Max(qy, 0)
	return math.Sqrt(outX*outX+outY*outY) + math.Min(math.Max(qx, qy), 0) - r
}

func tcrmcApplyTint(base, tint tcrmcRGB, strength float64) tcrmcRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tinted := tcrmcRGB{
		r: tint.r * (0.45 + 0.85*luma),
		g: tint.g * (0.45 + 0.85*luma),
		b: tint.b * (0.45 + 0.85*luma),
	}
	return tcrmcLerpRGB(base, tinted, strength)
}

func tcrmcComputeSeamlessEdgeDiff(heightImg, albedoImg *image.NRGBA) float64 {
	b := heightImg.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	// Rows pair the left and right edges, columns the top and bottom ones; a square image keeps the original interleaved summation order.
	var sum float64
	for i := 0; i < max(w, h); i++ {
		if i < h {
			// Left vs right edge height & albedo difference.
			hl := float64(heightImg.Pix[heightImg.PixOffset(0, i)]) / 255.0
			hr := float64(heightImg.Pix[heightImg.PixOffset(w-1, i)]) / 255.0
			sum += math.Abs(hl - hr)
		}

		if i < w {
			// Top vs bottom edge height difference.
			ht := float64(heightImg.Pix[heightImg.PixOffset(i, 0)]) / 255.0
			hb := float64(heightImg.Pix[heightImg.PixOffset(i, h-1)]) / 255.0
			sum += math.Abs(ht - hb)
		}

		if i < h {
			// Albedo luminance wrap difference.
			alOff := albedoImg.PixOffset(0, i)
			arOff := albedoImg.PixOffset(w-1, i)
			al := (float64(albedoImg.Pix[alOff]) + float64(albedoImg.Pix[alOff+1]) + float64(albedoImg.Pix[alOff+2])) / (3.0 * 255.0)
			ar := (float64(albedoImg.Pix[arOff]) + float64(albedoImg.Pix[arOff+1]) + float64(albedoImg.Pix[arOff+2])) / (3.0 * 255.0)
			sum += math.Abs(al - ar)
		}

		if i < w {
			atOff := albedoImg.PixOffset(i, 0)
			abOff := albedoImg.PixOffset(i, h-1)
			at := (float64(albedoImg.Pix[atOff]) + float64(albedoImg.Pix[atOff+1]) + float64(albedoImg.Pix[atOff+2])) / (3.0 * 255.0)
			ab := (float64(albedoImg.Pix[abOff]) + float64(albedoImg.Pix[abOff+1]) + float64(albedoImg.Pix[abOff+2])) / (3.0 * 255.0)
			sum += math.Abs(at - ab)
		}
	}
	return sum / float64(2*(w+h))
}

func tcrmcTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	freqX, freqY := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tcrmcTileValueNoise(u, v, freqX, freqY, seed+uint64(i)*0x9E3779B97F4A7C15)
		norm += amp
		amp *= 0.5
		freqX *= 2
		freqY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrmcTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx := tx * tx * tx * (tx*(tx*6-15) + 10)
	sy := ty * ty * ty * (ty*(ty*6-15) + 10)

	ix0 := tcrmcWrapInt(x0, px)
	iy0 := tcrmcWrapInt(y0, py)
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	v00 := tcrmcHash01(ix0, iy0, seed)
	v10 := tcrmcHash01(ix1, iy0, seed)
	v01 := tcrmcHash01(ix0, iy1, seed)
	v11 := tcrmcHash01(ix1, iy1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcrmcTileVoronoi(u, v float64, gx, gy int, seed uint64) (cellID, edgeMask float64) {
	if gx < 1 {
		gx = 1
	}
	if gy < 1 {
		gy = 1
	}
	fx := u * float64(gx)
	fy := v * float64(gy)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	minD1 := 1e9
	minD2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := tcrmcWrapInt(nx, gx)
			wy := tcrmcWrapInt(ny, gy)

			jx := 0.14 + 0.72*tcrmcHash01(wx, wy, seed^0x1111)
			jy := 0.14 + 0.72*tcrmcHash01(wx, wy, seed^0x2222)

			ddx := float64(nx) + jx - fx
			ddy := float64(ny) + jy - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < minD1 {
				minD2 = minD1
				minD1 = d
				bestID = tcrmcHash01(wx, wy, seed^0x3333)
			} else if d < minD2 {
				minD2 = d
			}
		}
	}

	edgeDist := minD2 - minD1
	edgeMask = 1.0 - tcrmcSmoothstep(0.015, 0.085, edgeDist)
	return bestID, edgeMask
}

func tcrmcMixSeed(seed int64) uint64 {
	h := uint64(seed) ^ 0x9E3779B97F4A7C15
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tcrmcHash01(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrmcWrapInt(v, period int) int {
	if period <= 0 {
		return 0
	}
	r := v % period
	if r < 0 {
		r += period
	}
	return r
}

func tcrmcSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tcrmcToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tcrmcLerp(a, b, t float64) float64 {
	t = tcrmcClamp(t, 0, 1)
	return a + (b-a)*t
}

func tcrmcLerpRGB(a, b tcrmcRGB, t float64) tcrmcRGB {
	t = tcrmcClamp(t, 0, 1)
	return tcrmcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrmcScaleRGB(c tcrmcRGB, s float64) tcrmcRGB {
	return tcrmcRGB{
		r: tcrmcClamp(c.r*s, 0, 1),
		g: tcrmcClamp(c.g*s, 0, 1),
		b: tcrmcClamp(c.b*s, 0, 1),
	}
}

func tcrmcSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrmcClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tcrmcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrmcToByte(v float64) uint8 {
	v = tcrmcClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tcrmcRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
