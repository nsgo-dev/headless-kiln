package texst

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
	tstnwDefaultStyle  = "walnut"
	tstnwDefaultSize   = 512
	tstnwMinSize       = 16
	tstnwMaxSize       = 4096
	tstnwDefaultRepeat = 4
	tstnwMinRepeat     = 1
	tstnwMaxRepeat     = 32
	tstnwDefaultTint   = "espresso"
	tstnwDefaultWear   = 0.35
	tstnwMinWear       = 0.0
	tstnwMaxWear       = 1.0
	tstnwDefaultSeed   = int64(42)
)

var tstnwValidStyles = []string{"walnut", "charred", "barnwood"}
var tstnwValidTints = []string{"espresso", "amber", "ash", "mahogany"}

var TexstainedwoodCommand = &clikit.Command{
	Name:    "texstainedwood",
	Summary: "Synthesize seamless procedural stained wood PBR textures (varnished walnut planks, charred Shou-Sugi-Ban cedar siding, and weathered barnwood boards)",
	Define:  tstnwDefine,
}

type tstnwRGB struct {
	r, g, b float64
}

type tstnwPalette struct {
	walnutLight   tstnwRGB
	walnutDark    tstnwRGB
	walnutPore    tstnwRGB
	walnutScuff   tstnwRGB
	charCrust     tstnwRGB
	charHighlight tstnwRGB
	charEmber     tstnwRGB
	charSoot      tstnwRGB
	barnSilver    tstnwRGB
	barnHeart     tstnwRGB
	barnDark      tstnwRGB
	barnRust      tstnwRGB
	seamDark      tstnwRGB
}

type tstnwOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tstnwOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tstnwReport struct {
	Out              string  `json:"out"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tstnwResult struct {
	clikit.Result
	tstnwReport
}

type tstnwMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type tstnwPlankSample struct {
	row        int
	col        int
	cellHash   uint64
	localAlong float64 // [0, 1) along plank length
	localCross float64 // [0, 1) across plank width
	seamMask   float64 // 0 on plank face, 1 deep in seam groove
	bevelMask  float64 // 0 on flat face, 1 along beveled edge
	buttDist   float64 // distance to nearest butt joint in [0, 0.5]
	edgeDist   float64 // distance to nearest long edge in [0, 0.5]
	toneShift  float64 // [-1, 1] per-plank stain absorption shift
	heightStep float64 // [-1, 1] subtle per-plank thickness offset
}

func tstnwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output directory or file `prefix` for 5-map PBR PNGs (required)")
	fs.StringVar(&style, "style", tstnwDefaultStyle, "stained wood `style` ("+strings.Join(tstnwValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tstnwDefaultSize, tstnwMinSize, tstnwMaxSize)
	fs.IntVar(&repeat, "repeat", tstnwDefaultRepeat, fmt.Sprintf("periodic plank courses or siding boards `repeats` per tile (%d..%d)", tstnwMinRepeat, tstnwMaxRepeat))
	fs.StringVar(&tint, "tint", tstnwDefaultTint, "wood stain and patina `tint` ("+strings.Join(tstnwValidTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tstnwDefaultWear, fmt.Sprintf("varnish scuff, char flaking, and weathering `wear` intensity (%g..%g)", tstnwMinWear, tstnwMaxWear))
	fs.Int64Var(&seed, "seed", tstnwDefaultSeed, "deterministic integer `seed` for grain, knots, char scales, and board variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex stainedwood takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex stainedwood requires -o <prefix-or-dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tstnwIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tstnwValidStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tstnwIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tstnwValidTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if err := tstnwCheckIntRange("repeat", repeat, tstnwMinRepeat, tstnwMaxRepeat); err != nil {
			return err
		}
		if err := tstnwCheckFloatRange("wear", wear, tstnwMinWear, tstnwMaxWear); err != nil {
			return err
		}

		opts := tstnwOptions{
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		paths, err := tstnwResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tstnwSynthesize(opts)
		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.Albedo, maps.albedo},
			{paths.Normal, maps.normal},
			{paths.Roughness, maps.roughness},
			{paths.AO, maps.ao},
			{paths.Height, maps.height},
		}
		for _, item := range toWrite {
			if err := tstnwWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tstnwReport{
			Out:              out,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tstnwRound4(maps.meanLuma),
			MeanRoughness:    tstnwRound4(maps.meanRough),
			MeanAO:           tstnwRound4(maps.meanAO),
			SeamlessEdgeDiff: tstnwRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}
		doc := tstnwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texstainedwood"},
			tstnwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstnwIsValidStyle(s string) bool {
	for _, v := range tstnwValidStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tstnwIsValidTint(t string) bool {
	for _, v := range tstnwValidTints {
		if t == v {
			return true
		}
	}
	return false
}

func tstnwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tstnwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tstnwResolvePaths(out string) (tstnwOutputPaths, error) {
	isDir := strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		if err := os.MkdirAll(out, 0o755); err != nil {
			return tstnwOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
		}
		return tstnwOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}, nil
	}

	dir := filepath.Dir(out)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return tstnwOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	stem := out
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tstnwOutputPaths{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}, nil
}

func tstnwPaletteForTint(tint string) tstnwPalette {
	switch tint {
	case "amber":
		return tstnwPalette{
			walnutLight:   tstnwRGB{0.48, 0.30, 0.14},
			walnutDark:    tstnwRGB{0.23, 0.12, 0.05},
			walnutPore:    tstnwRGB{0.12, 0.06, 0.03},
			walnutScuff:   tstnwRGB{0.58, 0.42, 0.25},
			charCrust:     tstnwRGB{0.11, 0.09, 0.08},
			charHighlight: tstnwRGB{0.23, 0.19, 0.16},
			charEmber:     tstnwRGB{0.39, 0.23, 0.11},
			charSoot:      tstnwRGB{0.05, 0.04, 0.04},
			barnSilver:    tstnwRGB{0.59, 0.54, 0.45},
			barnHeart:     tstnwRGB{0.44, 0.33, 0.21},
			barnDark:      tstnwRGB{0.21, 0.15, 0.10},
			barnRust:      tstnwRGB{0.34, 0.16, 0.08},
			seamDark:      tstnwRGB{0.06, 0.04, 0.03},
		}
	case "ash":
		return tstnwPalette{
			walnutLight:   tstnwRGB{0.39, 0.35, 0.31},
			walnutDark:    tstnwRGB{0.19, 0.17, 0.15},
			walnutPore:    tstnwRGB{0.10, 0.09, 0.09},
			walnutScuff:   tstnwRGB{0.52, 0.49, 0.45},
			charCrust:     tstnwRGB{0.12, 0.13, 0.14},
			charHighlight: tstnwRGB{0.28, 0.29, 0.31},
			charEmber:     tstnwRGB{0.34, 0.32, 0.29},
			charSoot:      tstnwRGB{0.05, 0.06, 0.07},
			barnSilver:    tstnwRGB{0.66, 0.67, 0.68},
			barnHeart:     tstnwRGB{0.43, 0.42, 0.40},
			barnDark:      tstnwRGB{0.20, 0.20, 0.21},
			barnRust:      tstnwRGB{0.31, 0.18, 0.12},
			seamDark:      tstnwRGB{0.06, 0.06, 0.07},
		}
	case "mahogany":
		return tstnwPalette{
			walnutLight:   tstnwRGB{0.42, 0.18, 0.12},
			walnutDark:    tstnwRGB{0.20, 0.07, 0.05},
			walnutPore:    tstnwRGB{0.10, 0.03, 0.02},
			walnutScuff:   tstnwRGB{0.52, 0.30, 0.21},
			charCrust:     tstnwRGB{0.11, 0.08, 0.08},
			charHighlight: tstnwRGB{0.22, 0.16, 0.15},
			charEmber:     tstnwRGB{0.38, 0.16, 0.10},
			charSoot:      tstnwRGB{0.05, 0.03, 0.03},
			barnSilver:    tstnwRGB{0.54, 0.47, 0.44},
			barnHeart:     tstnwRGB{0.39, 0.22, 0.16},
			barnDark:      tstnwRGB{0.19, 0.10, 0.08},
			barnRust:      tstnwRGB{0.36, 0.14, 0.08},
			seamDark:      tstnwRGB{0.06, 0.03, 0.03},
		}
	default: // espresso
		return tstnwPalette{
			walnutLight:   tstnwRGB{0.33, 0.21, 0.13},
			walnutDark:    tstnwRGB{0.15, 0.09, 0.05},
			walnutPore:    tstnwRGB{0.08, 0.05, 0.03},
			walnutScuff:   tstnwRGB{0.45, 0.34, 0.24},
			charCrust:     tstnwRGB{0.09, 0.08, 0.08},
			charHighlight: tstnwRGB{0.20, 0.19, 0.18},
			charEmber:     tstnwRGB{0.31, 0.19, 0.11},
			charSoot:      tstnwRGB{0.04, 0.04, 0.04},
			barnSilver:    tstnwRGB{0.56, 0.55, 0.52},
			barnHeart:     tstnwRGB{0.35, 0.29, 0.22},
			barnDark:      tstnwRGB{0.16, 0.13, 0.10},
			barnRust:      tstnwRGB{0.33, 0.15, 0.08},
			seamDark:      tstnwRGB{0.05, 0.04, 0.03},
		}
	}
}

func tstnwSynthesize(opts tstnwOptions) tstnwMaps {
	width, height := opts.Width, opts.Height
	total := width * height
	pal := tstnwPaletteForTint(opts.Tint)

	heightBuf := make([]float64, total)
	cavityBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewGray(image.Rect(0, 0, width, height))
	heightImg := image.NewGray(image.Rect(0, 0, width, height))

	var sumLuma, sumRough float64
	invW := 1.0 / float64(width)
	invH := 1.0 / float64(height)

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) * invW
			var col tstnwRGB
			var h, rough, cavity float64

			switch opts.Style {
			case "charred":
				col, h, rough, cavity = tstnwEvalCharred(u, v, opts, pal)
			case "barnwood":
				col, h, rough, cavity = tstnwEvalBarnwood(u, v, opts, pal)
			default: // walnut
				col, h, rough, cavity = tstnwEvalWalnut(u, v, opts, pal)
			}

			idx := y*width + x
			heightBuf[idx] = h
			cavityBuf[idx] = cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tstnwToByte(col.r),
				G: tstnwToByte(col.g),
				B: tstnwToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tstnwToByte(rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tstnwToByte(h)})

			sumLuma += tstnwLuma(col)
			sumRough += rough
		}
	}

	normalStrength := 3.4
	switch opts.Style {
	case "charred":
		normalStrength = 3.2
	case "barnwood":
		normalStrength = 3.8
	}

	normalImg := tstnwComputeNormals(heightBuf, width, height, normalStrength)
	aoImg, meanAO := tstnwComputeAO(heightBuf, cavityBuf, width, height)
	seamDiff := tstnwComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return tstnwMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma * invTotal,
		meanRough: sumRough * invTotal,
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

// tstnwEvalPlankGrid evaluates a seamless staggered plank layout along (along, cross) in [0, 1)^2.
func tstnwEvalPlankGrid(along, cross float64, rows, cols int, seamHalf, bevelWidth, buttHalf float64, seed uint64) tstnwPlankSample {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	// Offset by half a plank width so tile borders cross the smooth center of a board rather than a sharp seam groove.
	crossScaled := cross*float64(rows) + 0.5
	row := tstnwMod(int(math.Floor(crossScaled)), rows)
	localCross := crossScaled - math.Floor(crossScaled)

	rowHash := tstnwHash2D(row, 17, seed^0x31415926)
	// Quantized periodic stagger kept away from 0/1 so butt joints wrap cleanly without straddling tile borders.
	stagger := 0.25 + float64(row%2)*0.5 + (tstnwHashUnit(rowHash^0x7777)-0.5)*0.22
	alongScaled := tstnwWrap01(along+stagger/float64(cols)) * float64(cols)
	col := tstnwMod(int(math.Floor(alongScaled)), cols)
	localAlong := alongScaled - math.Floor(alongScaled)

	cellHash := tstnwHash2D(col, row, seed^0x517cc1b7)

	edgeDist := math.Min(localCross, 1.0-localCross)
	buttDist := math.Min(localAlong, 1.0-localAlong)

	longSeam := 1.0 - tstnwSmoothstep(seamHalf*0.45, seamHalf, edgeDist)
	buttSeam := 1.0 - tstnwSmoothstep(buttHalf*0.45, buttHalf, buttDist)
	seamMask := math.Max(longSeam, buttSeam)

	longBevel := 1.0 - tstnwSmoothstep(seamHalf, seamHalf+bevelWidth, edgeDist)
	buttBevel := 1.0 - tstnwSmoothstep(buttHalf, buttHalf+bevelWidth*0.65, buttDist)
	bevelMask := tstnwClamp(math.Max(longBevel, buttBevel), 0, 1)

	toneShift := (tstnwHashUnit(cellHash^0x1234) - 0.5) * 2.0
	heightStep := (tstnwHashUnit(cellHash^0x5678) - 0.5) * 2.0

	return tstnwPlankSample{
		row:        row,
		col:        col,
		cellHash:   cellHash,
		localAlong: localAlong,
		localCross: localCross,
		seamMask:   seamMask,
		bevelMask:  bevelMask,
		buttDist:   buttDist,
		edgeDist:   edgeDist,
		toneShift:  toneShift,
		heightStep: heightStep,
	}
}

// tstnwEvalWalnut evaluates rich espresso varnished walnut planks with cathedral grain, open wood pores, and satin-gloss varnish wear.
func tstnwEvalWalnut(u, v float64, opts tstnwOptions, pal tstnwPalette) (tstnwRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	cols := tstnwMaxInt(1, rep/2)

	plank := tstnwEvalPlankGrid(u, v, rep, cols, 0.018, 0.042, 0.008, seed^0x10101)

	// Per-plank grain offsets (using periodic integer frequencies so tile boundaries stay seamless).
	phase := tstnwHashUnit(plank.cellHash^0x9e37) * 2 * math.Pi
	ringFreq := 4.0 + math.Floor(tstnwHashUnit(plank.cellHash^0xbeef)*4.0)

	// Anisotropic domain warp for cathedral walnut grain.
	warpSlow := tstnwPeriodicFBM(u, v, tstnwMaxInt(1, rep/2), rep*2, 3, seed^0x22222)
	warpMed := tstnwPeriodicFBM(u, v, rep, rep*4, 3, seed^0x33333)
	fiber := tstnwPeriodicFBM(u, v, rep*2, rep*20, 3, seed^0x44444)
	pores := tstnwPeriodicNoise(u, v, rep*6, rep*48, seed^0x55555)

	// Subtle knot swirl inside plank interior (faded smoothly near plank edges).
	knotU := 0.22 + tstnwHashUnit(plank.cellHash^0xaa01)*0.56
	knotV := 0.25 + tstnwHashUnit(plank.cellHash^0xbb02)*0.50
	duK := (plank.localAlong - knotU) * 1.8
	dvK := (plank.localCross - knotV) * 0.9
	distK := math.Hypot(duK, dvK)
	knotInfluence := math.Exp(-distK * distK * 28.0)
	knotCore := tstnwSmoothstep(0.11, 0.015, distK)

	// Cathedral wood ring wave across plank width.
	ringCoord := (plank.localCross-0.5)*ringFreq +
		(warpSlow-0.5)*2.8 +
		(warpMed-0.5)*0.95 +
		knotInfluence*1.35 +
		phase/(2*math.Pi)
	ringWave := 0.5 + 0.5*math.Sin(2*math.Pi*ringCoord)
	latewood := math.Pow(ringWave, 1.85)

	// Open walnut pores along grain fibers.
	poreMask := tstnwSmoothstep(0.76, 0.94, pores) * (0.45 + 0.55*latewood)

	// Base walnut wood color with per-plank stain absorption and warm heartwood variation.
	baseCol := tstnwMixRGB(pal.walnutLight, pal.walnutDark, tstnwClamp(latewood*0.78+(1.0-fiber)*0.22, 0, 1))
	toneGain := 1.0 + plank.toneShift*0.14
	baseCol = tstnwRGB{
		r: baseCol.r * toneGain,
		g: baseCol.g * toneGain,
		b: baseCol.b * toneGain,
	}
	baseCol = tstnwMixRGB(baseCol, pal.walnutPore, tstnwClamp(poreMask*0.72+knotCore*0.65, 0, 1))

	// Wear: foot-traffic varnish scuffing, micro-scratches, and worn bevel edges.
	wearPatch := tstnwPeriodicFBM(u, v, tstnwMaxInt(1, rep), tstnwMaxInt(1, rep), 3, seed^0x66666)
	scratches := tstnwPeriodicNoise(u, v, rep*14, rep*3, seed^0x77777)
	scratchMask := tstnwSmoothstep(0.84, 0.96, scratches) * opts.Wear
	scuffMask := tstnwSmoothstep(0.58-opts.Wear*0.26, 0.84-opts.Wear*0.16, wearPatch) * opts.Wear
	edgeWear := plank.bevelMask * (1.0 - plank.seamMask) * opts.Wear * 0.65
	totalWear := tstnwClamp(scuffMask*0.65+scratchMask*0.75+edgeWear, 0, 1)

	col := tstnwMixRGB(baseCol, pal.walnutScuff, totalWear*0.42)
	// Slightly darker stain pooling in bevel and deep dark tongue-and-groove seam.
	col = tstnwMixRGB(col, pal.walnutDark, plank.bevelMask*0.24*(1.0-totalWear*0.5))
	col = tstnwMixRGB(col, pal.seamDark, plank.seamMask*0.92)

	// Height: flat milled planks with slight plank-to-plank step, subtle ring/fiber micro-relief, open pores, and crisp bevel groove.
	cupping := (1.0 - 4.0*(plank.localCross-0.5)*(plank.localCross-0.5)) * 0.025
	h := 0.78 +
		plank.heightStep*0.025 +
		cupping +
		(latewood-0.5)*0.032 +
		(fiber-0.5)*0.022 -
		poreMask*0.055 -
		scratchMask*0.045 -
		knotCore*0.03 -
		plank.bevelMask*0.14 -
		plank.seamMask*0.52
	h = tstnwClamp(h, 0.04, 0.98)

	// Roughness: glossy-satin varnish on clean face, rougher in pores, scuffs, scratches, and seams.
	rough := 0.22 +
		latewood*0.06 +
		(1.0-fiber)*0.05 +
		poreMask*0.24 +
		totalWear*0.44 +
		plank.bevelMask*0.12 +
		plank.seamMask*0.48
	rough = tstnwClamp(rough, 0.14, 0.94)

	cavity := tstnwClamp(plank.seamMask*0.92+plank.bevelMask*0.22+poreMask*0.25+knotCore*0.18, 0, 1)
	return tstnwClampRGB(col), h, rough, cavity
}

// tstnwEvalCharred evaluates charred Japanese Shou-Sugi-Ban alligator-skin cedar siding with vertical boards and deep crocodiling char fissures.
func tstnwEvalCharred(u, v float64, opts tstnwOptions, pal tstnwPalette) (tstnwRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	cols := tstnwMaxInt(1, rep/2)

	// Vertical siding boards: along = v, cross = u.
	plank := tstnwEvalPlankGrid(v, u, rep, cols, 0.026, 0.038, 0.009, seed^0x20202)

	// Periodic domain warp along vertical cedar grain so char cracks follow wood fibers.
	warpU := (tstnwPeriodicFBM(u, v, rep*3, rep*2, 3, seed^0x88811) - 0.5) * 0.028
	warpV := (tstnwPeriodicFBM(u, v, rep*2, rep*4, 3, seed^0x88822) - 0.5) * 0.042
	wu := tstnwWrap01(u + warpU)
	wv := tstnwWrap01(v + warpV)

	// Primary anisotropic alligator-skin Voronoi char plates (elongated vertically along the cedar grain).
	px1 := tstnwMaxInt(4, rep*2)
	py1 := tstnwMaxInt(2, rep*2)
	f1, f2, cellH := tstnwPeriodicVoronoi(wu, wv, px1, py1, 0.76, seed^0x99911)
	edgeDist1 := f2 - f1

	// Secondary finer char crackling inside plates.
	f1b, f2b, _ := tstnwPeriodicVoronoi(wu, wv, px1*2, py1*2, 0.80, seed^0x99922)
	edgeDist2 := f2b - f1b

	majorCrack := 1.0 - tstnwSmoothstep(0.05, 0.22, edgeDist1)
	minorCrack := (1.0 - tstnwSmoothstep(0.04, 0.16, edgeDist2)) * (1.0 - majorCrack)

	// Convex blistered carbon scale profile and fine vertical wood grain imprint.
	plateDome := tstnwSmoothstep(0.08, 0.48, edgeDist1)
	plateTilt := (tstnwHashUnit(cellH^0x3333) - 0.5) * 0.05
	blister := tstnwPeriodicFBM(u, v, rep*6, rep*5, 3, seed^0x99933)
	cedarGrain := tstnwPeriodicFBM(u, v, rep*8, rep*2, 3, seed^0x99944)

	// Wear: wire-brushing / weathered flaking exposing warm smoked-cedar underwood and dusty ash in fissures.
	flakeNoise := tstnwPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x99955)
	plateFlakeSeed := tstnwHashUnit(cellH ^ 0x4444)
	flakeMask := tstnwSmoothstep(0.68-opts.Wear*0.42, 0.86-opts.Wear*0.32, flakeNoise*0.6+plateFlakeSeed*0.4) * opts.Wear * plateDome
	brushWear := tstnwClamp((plateDome*0.65+plank.bevelMask*0.55)*opts.Wear*(0.45+0.55*cedarGrain), 0, 1)

	// Color synthesis: deep carbon-black crust with subtle graphite sheen on blistered domes, warm smoked cedar where flaked/brushed.
	plateCol := tstnwMixRGB(pal.charCrust, pal.charHighlight, tstnwClamp(plateDome*0.48+blister*0.32+plank.toneShift*0.08, 0, 1))
	// Flaked or brushed areas reveal smoked cedar ember/heartwood undertone.
	col := tstnwMixRGB(plateCol, pal.charEmber, tstnwClamp(flakeMask*0.72+brushWear*0.32, 0, 1))
	// Deep soot in alligator fissures and vertical siding seams.
	col = tstnwMixRGB(col, pal.charSoot, tstnwClamp(majorCrack*0.92+minorCrack*0.48, 0, 1))
	col = tstnwMixRGB(col, pal.seamDark, plank.seamMask*0.95)

	// Height: alligator-skin relief, recessed flaked plates, deep fissures and vertical siding shadow-gaps.
	h := 0.60 +
		plank.heightStep*0.025 +
		plateDome*0.15 +
		plateTilt*plateDome +
		(blister-0.5)*0.045 +
		(cedarGrain-0.5)*0.025 -
		flakeMask*0.12 -
		majorCrack*0.19 -
		minorCrack*0.05 -
		plank.bevelMask*0.10 -
		plank.seamMask*0.46
	h = tstnwClamp(h, 0.02, 0.98)

	// Roughness: charred carbon has silky-graphite sheen on raised blisters (~0.56-0.72), dead-matte soot in cracks (~0.92), satin-rough wood where brushed.
	rough := 0.72 -
		plateDome*0.16 +
		(1.0-blister)*0.08 +
		flakeMask*0.12 +
		majorCrack*0.24 +
		minorCrack*0.12 +
		plank.seamMask*0.24
	rough = tstnwClamp(rough, 0.42, 0.97)

	cavity := tstnwClamp(majorCrack*0.35+minorCrack*0.12+plank.seamMask*0.85+flakeMask*0.12, 0, 1)
	return tstnwClampRGB(col), h, rough, cavity
}

// tstnwEvalBarnwood evaluates sun-bleached silver-grey weathered barnwood boards with washboard grain erosion, checking splits, and nail holes.
func tstnwEvalBarnwood(u, v float64, opts tstnwOptions, pal tstnwPalette) (tstnwRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	cols := tstnwMaxInt(1, rep/2)

	// Irregular weathered plank gaps via periodic edge wobble.
	gapWobble := (tstnwPeriodicNoise(u, v, rep*6, rep*2, seed^0x30301) - 0.5) * 0.012
	plank := tstnwEvalPlankGrid(u, v, rep, cols, 0.024+gapWobble*0.5+opts.Wear*0.008, 0.032, 0.012, seed^0x30302)

	// Deeply eroded washboard wood grain along U.
	warp := tstnwPeriodicFBM(u, v, tstnwMaxInt(1, rep/2), rep*3, 3, seed^0x30311)
	fibers := tstnwPeriodicFBM(u, v, rep*2, rep*10, 3, seed^0x30312)
	splinters := tstnwPeriodicNoise(u, v, rep*3, rep*14, seed^0x30313)
	sawKerf := 0.5 + 0.5*math.Sin(2*math.Pi*u*float64(rep*8)+(warp-0.5)*1.4)

	phase := tstnwHashUnit(plank.cellHash^0x7111) * 2 * math.Pi
	ringFreq := 3.0 + math.Floor(tstnwHashUnit(plank.cellHash^0x7222)*4.0)
	ringCoord := (plank.localCross-0.5)*ringFreq + (warp-0.5)*2.1 + phase/(2*math.Pi)
	ringWave := 0.5 + 0.5*math.Sin(2*math.Pi*ringCoord)
	// Hard latewood ridges remain raised while soft earlywood erodes.
	latewoodRidge := math.Pow(ringWave, 2.2)

	// Longitudinal checking cracks / desiccation splits along grain.
	crackField := tstnwPeriodicFBM(u, v, rep*2, rep*6, 3, seed^0x30321)
	crackThresh := 0.14 + opts.Wear*0.09
	checkCrack := 1.0 - tstnwSmoothstep(crackThresh*0.35, crackThresh, math.Abs(crackField-0.5))
	checkCrack *= 0.45 + 0.55*opts.Wear

	// Sun-bleaching patina vs deeper warm heartwood preserved in sheltered streaks and splits.
	bleachField := tstnwPeriodicFBM(u, v, rep, rep*3, 3, seed^0x30331)
	bleachMask := tstnwClamp(0.42+opts.Wear*0.42+(bleachField-0.5)*0.45+latewoodRidge*0.18+plank.toneShift*0.12, 0.08, 0.96)

	// Recessed rusty nail heads near plank butt joints (two nails per end).
	nailDist := 1.0
	for _, nu := range []float64{0.055, 0.945} {
		for _, nv := range []float64{0.26, 0.74} {
			d := math.Hypot((plank.localAlong-nu)*2.2, plank.localCross-nv)
			if d < nailDist {
				nailDist = d
			}
		}
	}
	nailHead := 1.0 - tstnwSmoothstep(0.024, 0.044, nailDist)
	nailRustHalo := (1.0 - tstnwSmoothstep(0.03, 0.13, nailDist)) * (0.45 + 0.55*opts.Wear)

	// Color: aged heartwood blended into sun-bleached silver-grey patina, dark eroded earlywood, rust halos, and deep seams.
	woodCol := tstnwMixRGB(pal.barnHeart, pal.barnSilver, bleachMask)
	woodCol = tstnwMixRGB(woodCol, pal.barnDark, tstnwClamp((1.0-fibers)*0.26+(1.0-latewoodRidge)*0.16, 0, 0.55))
	woodCol = tstnwMixRGB(woodCol, pal.barnRust, tstnwClamp(nailRustHalo*0.58+nailHead*0.72, 0, 1))
	woodCol = tstnwMixRGB(woodCol, pal.barnDark, tstnwClamp(checkCrack*0.82, 0, 1))
	woodCol = tstnwMixRGB(woodCol, pal.seamDark, plank.seamMask*0.94)

	// Height: cupped rough-sawn boards with prominent washboard latewood ridges, splinters, checking splits, and nail dimples.
	cupping := 4.0 * (plank.localCross - 0.5) * (plank.localCross - 0.5) * 0.045 * (0.5 + 0.5*opts.Wear)
	h := 0.64 +
		plank.heightStep*0.055 +
		cupping +
		latewoodRidge*0.14*(0.55+0.45*opts.Wear) +
		(fibers-0.5)*0.075 +
		(splinters-0.5)*0.04 +
		(sawKerf-0.5)*0.014 -
		checkCrack*0.26 -
		nailHead*0.18 -
		plank.bevelMask*0.08 -
		plank.seamMask*0.56
	h = tstnwClamp(h, 0.02, 0.98)

	// Roughness: very dry matte weathered timber; slightly smoother only on oxidized nail heads.
	rough := 0.78 +
		opts.Wear*0.09 +
		(1.0-latewoodRidge)*0.06 +
		(1.0-fibers)*0.05 +
		checkCrack*0.10 +
		plank.seamMask*0.14 -
		nailHead*0.22
	rough = tstnwClamp(rough, 0.50, 0.98)

	cavity := tstnwClamp(plank.seamMask*0.94+checkCrack*0.76+nailHead*0.55+(1.0-latewoodRidge)*0.14, 0, 1)
	return tstnwClampRGB(woodCol), h, rough, cavity
}

func tstnwComputeNormals(heightBuf []float64, width, height int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	sample := func(x, y int) float64 {
		return heightBuf[tstnwMod(y, height)*width+tstnwMod(x, width)]
	}

	// Each axis spans one tile, so the slope along it scales with that axis's side.
	scaleX := max(strength*(float64(width)/512.0), strength*0.5)
	scaleY := max(strength*(float64(height)/512.0), strength*0.5)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			gx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			gy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -gx * scaleX
			ny := gy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tstnwToByte(nx*0.5 + 0.5),
				G: tstnwToByte(ny*0.5 + 0.5),
				B: tstnwToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tstnwComputeAO(heightBuf, cavityBuf []float64, width, height int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, width, height))
	sample := func(x, y int) float64 {
		return heightBuf[tstnwMod(y, height)*width+tstnwMod(x, width)]
	}

	// The AO reach on each axis scales with that axis's side, as the height field does.
	r1x, r1y := tstnwMaxInt(1, width/128), tstnwMaxInt(1, height/128)
	r2x, r2y := tstnwMaxInt(2, width/40), tstnwMaxInt(2, height/40)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := y*width + x
			h := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1x, y+off[1]*r1y) - h
				if dh1 > 0 {
					occ += dh1 * 1.45
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - h
				if dh2 > 0 {
					occ += dh2 * 0.95
				}
			}
			occ /= float64(len(offsets))

			ao := tstnwClamp(1.0-occ*1.75-cavityBuf[idx]*0.34, 0.14, 1.0)
			img.SetGray(x, y, color.Gray{Y: tstnwToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(width*height)
}

func tstnwComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tstnwPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, amp, norm float64
	amp = 0.5
	fx := tstnwMaxInt(1, px)
	fy := tstnwMaxInt(1, py)
	for o := 0; o < octaves; o++ {
		sum += amp * tstnwPeriodicNoise(u, v, fx, fy, seed^uint64(o*0x9e3779b9+1))
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tstnwPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := tstnwMod(int(math.Floor(x)), px)
	y0 := tstnwMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tstnwHashUnit(tstnwHash2D(x0, y0, seed))
	n10 := tstnwHashUnit(tstnwHash2D(x1, y0, seed))
	n01 := tstnwHashUnit(tstnwHash2D(x0, y1, seed))
	n11 := tstnwHashUnit(tstnwHash2D(x1, y1, seed))

	nx0 := tstnwLerp(n00, n10, sx)
	nx1 := tstnwLerp(n01, n11, sx)
	return tstnwLerp(nx0, nx1, sy)
}

func tstnwPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64) {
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
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		ny := tstnwMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			nx := tstnwMod(ix+dx, px)
			h := tstnwHash2D(nx, ny, seed)
			ox := float64(dx) + 0.5 + (tstnwHashUnit(h^0x1111)-0.5)*jitter - fx
			oy := float64(dy) + 0.5 + (tstnwHashUnit(h^0x2222)-0.5)*jitter - fy
			d := math.Hypot(ox, oy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash
}

func tstnwHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(x) * 0x9e3779b97f4a7c15) ^ (uint64(y) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tstnwHashUnit(h uint64) float64 {
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / float64(1<<53))
}

func tstnwWritePNG(path string, img image.Image) error {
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

func tstnwMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tstnwWrap01(v float64) float64 {
	r := v - math.Floor(v)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tstnwMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tstnwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tstnwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tstnwSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tstnwClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func tstnwMixRGB(a, b tstnwRGB, t float64) tstnwRGB {
	t = tstnwClamp(t, 0, 1)
	return tstnwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tstnwClampRGB(c tstnwRGB) tstnwRGB {
	return tstnwRGB{
		r: tstnwClamp(c.r, 0, 1),
		g: tstnwClamp(c.g, 0, 1),
		b: tstnwClamp(c.b, 0, 1),
	}
}

func tstnwLuma(c tstnwRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tstnwToByte(v float64) uint8 {
	v = tstnwClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tstnwRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
