package texd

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
	tdryeDefaultSize   = 512
	tdryeMinSize       = 16
	tdryeMaxSize       = 4096
	tdryeDefaultRepeat = 4
	tdryeMinRepeat     = 1
	tdryeMaxRepeat     = 16
	tdryeDefaultWear   = 0.45
	tdryeMinWear       = 0.0
	tdryeMaxWear       = 1.0
	tdryeDefaultSeed   = int64(42)
	tdryeDefaultStyle  = "steppe"
)

var tdryeStyles = []string{"steppe", "trail", "hardpan"}

var TexdryearthCommand = &clikit.Command{
	Name:    "texdryearth",
	Summary: "Synthesize seamless procedural sun-parched arid steppe dirt, packed hiking trail earth, and pebbled desert hardpan PBR texture sets",
	Define:  tdryeDefine,
}

type tdryeOptions struct {
	Width   int
	Height  int
	Repeat  int
	Style   string
	Tint    string
	HasTint bool
	TintRGB tdryeRGB
	Wear    float64
	Seed    int64
}

type tdryePaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tdryeReport struct {
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Style            string  `json:"style"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	StoneFraction    float64 `json:"stoneFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tdryeResult struct {
	clikit.Result
	tdryeReport
}

type tdryeRGB struct {
	r, g, b float64
}

type tdryeSample struct {
	albedo    tdryeRGB
	height    float64
	roughness float64
	creviceAO float64
	stoneMask float64
}

type tdryeMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	contrastStdDev   float64
	meanHeight       float64
	meanRoughness    float64
	meanAO           float64
	stoneFraction    float64
	seamlessEdgeDiff float64
}

type tdryeVoronoiHit struct {
	f1       float64
	f2       float64
	edgeDist float64
	cellID   uint64
	dx       float64
	dy       float64
}

type tdryeStoneHit struct {
	mask       float64
	rimAO      float64
	rimDip     float64
	height     float64
	cellID     uint64
	edgeFactor float64
}

func tdryeDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tintHex   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&styleStr, "style", tdryeDefaultStyle, "dry earth terrain `style` ("+strings.Join(tdryeStyles, ", ")+")")
	size := clikit.SizeVar(fs, tdryeDefaultSize, tdryeMinSize, tdryeMaxSize)
	fs.IntVar(&repeat, "repeat", tdryeDefaultRepeat, fmt.Sprintf("periodic pattern `repeat` multiplier per tile (%d..%d)", tdryeMinRepeat, tdryeMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base soil `#RRGGBB` hex tint override")
	fs.Float64Var(&wear, "wear", tdryeDefaultWear, fmt.Sprintf("fracture, erosion, and weathering `intensity` (%g..%g)", tdryeMinWear, tdryeMaxWear))
	fs.Int64Var(&seed, "seed", tdryeDefaultSeed, "deterministic integer `seed` for terrain micro-detail and stone scatter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex dryearth takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex dryearth requires -o <prefix>")
		}

		style, err := tdryeParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tdryeCheckIntRange("repeat", repeat, tdryeMinRepeat, tdryeMaxRepeat); err != nil {
			return err
		}
		if err := tdryeCheckFloatRange("wear", wear, tdryeMinWear, tdryeMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		var tintRGB tdryeRGB
		hasTint := false
		if tintHex != "" {
			parsed, err := tdryeParseHexColor(tintHex)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			hasTint = true
		}

		opts := tdryeOptions{
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Style:   style,
			Tint:    tintHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tdryeSynthesize(opts)
		paths := tdryeResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.albedo},
			{paths.normal, maps.normal},
			{paths.roughness, maps.roughness},
			{paths.ao, maps.ao},
			{paths.height, maps.height},
		}
		for _, item := range toWrite {
			if err := tdryeWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tdryeReport{
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Style:            opts.Style,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.meanLuminance,
			ContrastStdDev:   maps.contrastStdDev,
			MeanHeight:       maps.meanHeight,
			MeanRoughness:    maps.meanRoughness,
			MeanAO:           maps.meanAO,
			StoneFraction:    maps.stoneFraction,
			SeamlessEdgeDiff: maps.seamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}
		doc := tdryeResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texdryearth"},
			tdryeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdryeParseStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tdryeStyles {
		if norm == valid {
			return norm, nil
		}
	}
	return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tdryeStyles, ", "), s)
}

func tdryeCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdryeCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tdryeParseHexColor(s string) (tdryeRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tdryeRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tdryeRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tdryeRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tdryeResolvePaths(outPrefix string) tdryePaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tdryePaths{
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
	return tdryePaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tdryeWritePNG(path string, img *image.NRGBA) error {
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

func tdryeSynthesize(opts tdryeOptions) tdryeMaps {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	total := w * h
	heightBuf := make([]float64, total)
	creviceBuf := make([]float64, total)
	lumaBuf := make([]float64, total)

	seed := uint64(opts.Seed)*0x9E3779B97F4A7C15 + 0xBF58476D1CE4E5B9

	var sumLuma, sumHeight, sumRough, sumStone float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tdryeEvalPixel(u, v, opts, seed)
			if opts.HasTint {
				s.albedo = tdryeApplyTint(s.albedo, opts.TintRGB, s.stoneMask)
			}
			s.albedo = tdryeRGBClamp(s.albedo)
			s.height = tdryeClamp01(s.height)
			s.roughness = tdryeClamp01(s.roughness)
			s.creviceAO = tdryeClamp01(s.creviceAO)

			idx := rowOff + x
			heightBuf[idx] = s.height
			creviceBuf[idx] = s.creviceAO

			luma := tdryeLuminance(s.albedo)
			lumaBuf[idx] = luma
			sumLuma += luma
			sumHeight += s.height
			sumRough += s.roughness
			sumStone += s.stoneMask

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tdryeToByte(s.albedo.r),
				G: tdryeToByte(s.albedo.g),
				B: tdryeToByte(s.albedo.b),
				A: 255,
			})
			rb := tdryeToByte(s.roughness)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			hb := tdryeToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
		}
	}

	normalImg, aoImg, meanAO := tdryeBuildNormalAndAO(heightBuf, creviceBuf, w, h, opts.Style)

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	var sumVar float64
	for _, l := range lumaBuf {
		d := l - meanLuma
		sumVar += d * d
	}
	stdDev := math.Sqrt(sumVar * invTotal)
	seamMAE := tdryeComputeSeamMAE(albedoImg, heightImg)

	return tdryeMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    meanLuma,
		contrastStdDev:   stdDev,
		meanHeight:       sumHeight * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           meanAO,
		stoneFraction:    sumStone * invTotal,
		seamlessEdgeDiff: seamMAE,
	}
}

func tdryeEvalPixel(u, v float64, opts tdryeOptions, seed uint64) tdryeSample {
	switch opts.Style {
	case "trail":
		return tdryeEvalTrail(u, v, opts.Repeat, opts.Wear, seed)
	case "hardpan":
		return tdryeEvalHardpan(u, v, opts.Repeat, opts.Wear, seed)
	default:
		return tdryeEvalSteppe(u, v, opts.Repeat, opts.Wear, seed)
	}
}

// tdryeEvalSteppe synthesizes sun-parched dusty ochre steppe earth with fine silt
// clods, hairline shrinkage fractures, sparse dried grass roots, and ultra-matte dust.
func tdryeEvalSteppe(u, v float64, repeat int, wear float64, seed uint64) tdryeSample {
	// Macro dry-loam undulations.
	macro := tdryePerFBM(u, v, repeat, repeat, 4, 0.52, seed^0x101)
	mid := tdryePerFBM(u, v, repeat*3, repeat*3, 3, 0.55, seed^0x202)
	silt := tdryePerFBM(u, v, repeat*12, repeat*12, 3, 0.58, seed^0x303)

	// Domain warp for natural organic shrinkage fractures and silt clods.
	warpAmp := 0.032 / float64(repeat) * (0.65 + 0.7*wear)
	wu := tdryeWrap01(u + (tdryePerFBM(u, v, repeat*2, repeat*2, 3, 0.5, seed^0x404)-0.5)*warpAmp*2.0)
	wv := tdryeWrap01(v + (tdryePerFBM(u, v, repeat*2, repeat*2, 3, 0.5, seed^0x505)-0.5)*warpAmp*2.0)

	// Hairline shrinkage fractures on polygonal soil peds.
	crackCells := tdryePerVoronoi(wu, wv, repeat*2, repeat*2, 0.85, seed^0x606)
	crackWidth := 0.022 + 0.048*wear
	crackMask := 1.0 - tdryeSmoothstep(0.0, crackWidth, crackCells.edgeDist)
	// Modulate crack continuity so hairline fractures taper naturally.
	crackBreak := tdryeSmoothstep(0.28-0.18*wear, 0.72, tdryePerFBM(u, v, repeat*2, repeat*2, 2, 0.5, seed^0x707))
	crack := crackMask * (0.35 + 0.65*crackBreak)

	// Secondary fine desiccation micro-cracks.
	microCells := tdryePerVoronoi(wu, wv, repeat*6, repeat*6, 0.82, seed^0x808)
	microCrack := (1.0 - tdryeSmoothstep(0.0, 0.018+0.028*wear, microCells.edgeDist)) * 0.45 * (0.3 + 0.7*wear)
	totalCrack := tdryeClamp01(crack + microCrack*(1.0-crack*0.6))

	// Fine silt clods (rounded dirt aggregates sitting on the dry crust).
	clods := tdryePerStoneField(u, v, repeat*5, repeat*5, 0.36, 0.52, 0.18, 0.58+0.2*wear, seed^0x909)
	microClods := tdryePerStoneField(u, v, repeat*11, repeat*11, 0.34, 0.48, 0.15, 0.52, seed^0xA0A)

	// Sparse dried grass roots / straw filaments (periodic directional ridged veins).
	rootWarp := (tdryePerFBM(u, v, repeat*3, repeat*3, 2, 0.5, seed^0xB0B) - 0.5) * 0.18 / float64(repeat)
	ru := tdryeWrap01(u + rootWarp)
	rv := tdryeWrap01(v - rootWarp*0.7)
	rootRidgeA := tdryePerRidgedFBM(ru, rv, repeat*4, repeat*2, 2, 0.5, seed^0xC0C)
	rootRidgeB := tdryePerRidgedFBM(rv, ru, repeat*5, repeat*3, 2, 0.5, seed^0xD0D)
	rootPatch := tdryeSmoothstep(0.54-0.14*wear, 0.78, tdryePerFBM(u, v, repeat*2, repeat*2, 2, 0.5, seed^0xE0E))
	rootMask := math.Max(
		tdryeSmoothstep(0.84, 0.965, rootRidgeA),
		tdryeSmoothstep(0.87, 0.975, rootRidgeB)*0.8,
	) * rootPatch * (1.0 - totalCrack*0.85)

	// Compose height field.
	h := 0.46 + (macro-0.5)*0.22 + (mid-0.5)*0.11 + (silt-0.5)*0.055
	h += clods.height*0.16 - clods.rimDip*0.04
	h += microClods.height * 0.06
	h += rootMask * 0.045
	h -= totalCrack * (0.26 + 0.14*wear)
	h = tdryeClamp01(h)

	// Sun-parched dusty ochre palette.
	dustLight := tdryeRGB{0.77, 0.64, 0.46}
	ochreMid := tdryeRGB{0.65, 0.51, 0.35}
	loamDark := tdryeRGB{0.47, 0.35, 0.23}
	crackDark := tdryeRGB{0.25, 0.18, 0.11}
	rootColor := tdryeRGB{0.62, 0.52, 0.33}
	rootShadow := tdryeRGB{0.44, 0.35, 0.21}

	tone := tdryeClamp01(macro*0.55 + mid*0.30 + silt*0.15)
	base := tdryeRGBLerp(loamDark, ochreMid, tdryeSmoothstep(0.18, 0.65, tone))
	base = tdryeRGBLerp(base, dustLight, tdryeSmoothstep(0.55, 0.92, tone+0.12*(1.0-wear)))

	// Per-clod slight tonal variation.
	if clods.mask > 0 {
		clodTone := tdryeHash2(int64(clods.cellID&0xFFFF), int64((clods.cellID>>16)&0xFFFF), seed^0xF0F)
		clodCol := tdryeRGBLerp(loamDark, dustLight, 0.35+0.48*clodTone)
		base = tdryeRGBLerp(base, clodCol, clods.mask*0.65)
	}
	if microClods.mask > 0 {
		base = tdryeRGBLerp(base, dustLight, microClods.mask*0.18)
	}

	// Dried grass roots.
	if rootMask > 0 {
		rCol := tdryeRGBLerp(rootShadow, rootColor, tdryeClamp01(silt*0.7+0.3))
		base = tdryeRGBLerp(base, rCol, rootMask*0.78)
	}

	// Hairline fracture darkening.
	base = tdryeRGBLerp(base, crackDark, totalCrack*0.82)

	// Ultra-matte dusty roughness (0.86..0.98).
	rough := 0.89 + (silt-0.5)*0.07 + totalCrack*0.07 + (1.0-clods.mask)*0.02 - rootMask*0.06
	rough = tdryeClamp01(math.Max(0.80, math.Min(0.99, rough)))

	creviceAO := 1.0 - totalCrack*0.68 - clods.rimAO*0.28 - microClods.rimAO*0.14 - rootMask*0.08
	return tdryeSample{
		albedo:    base,
		height:    h,
		roughness: rough,
		creviceAO: tdryeClamp01(creviceAO),
		stoneMask: clods.mask * 0.25,
	}
}

// tdryeEvalTrail synthesizes compacted backcountry dirt footpath packed with
// embedded angular grit, scattered small rounded pebbles, subtle erosion rills,
// and pebble-rim AO.
func tdryeEvalTrail(u, v float64, repeat int, wear float64, seed uint64) tdryeSample {
	// Subtle erosion rills / compacted footpath channels running along V with gentle U meander.
	meander := (tdryePerFBM(u, v, repeat, repeat, 2, 0.5, seed^0x111) - 0.5) * 0.24
	rillPhase := 2.0 * math.Pi * (u*float64(repeat)*2.0 + meander)
	rillWave := 0.5 + 0.5*math.Sin(rillPhase)
	rillNoise := tdryePerFBM(u, v, repeat*2, repeat, 3, 0.52, seed^0x222)
	rill := tdryeClamp01(rillWave*0.55+rillNoise*0.45) * (0.35 + 0.65*wear)

	// Compacted earth micro-relief.
	macro := tdryePerFBM(u, v, repeat, repeat, 4, 0.50, seed^0x333)
	gritNoise := tdryePerFBM(u, v, repeat*10, repeat*10, 3, 0.62, seed^0x444)

	// Embedded angular fine grit (Voronoi micro-grains).
	gritVor := tdryePerVoronoi(u, v, repeat*14, repeat*14, 0.90, seed^0x555)
	gritVal := tdryeHash2(int64(gritVor.cellID&0xFFFF), int64((gritVor.cellID>>16)&0xFFFF), seed^0x556)
	gritMask := tdryeSmoothstep(0.62, 0.85, gritVal) * (1.0 - tdryeSmoothstep(0.18, 0.42, gritVor.f1))

	// Scattered small rounded pebbles (two size tiers, low angularity = rounded).
	pebLarge := tdryePerStoneField(u, v, repeat*3, repeat*3, 0.26, 0.42, 0.10, 0.34+0.34*wear, seed^0x666)
	pebSmall := tdryePerStoneField(u, v, repeat*7, repeat*7, 0.28, 0.44, 0.14, 0.42+0.28*wear, seed^0x777)

	// Combine pebble layers cleanly.
	stoneMask := math.Max(pebLarge.mask, pebSmall.mask*0.88)
	stoneRimAO := tdryeClamp01(pebLarge.rimAO*0.95 + pebSmall.rimAO*0.55)
	stoneRimDip := pebLarge.rimDip*0.10 + pebSmall.rimDip*0.045

	// Subtle wheel/foot compaction crust micro-fissures in drier ridges.
	compCrackVor := tdryePerVoronoi(u, v, repeat*4, repeat*4, 0.80, seed^0x888)
	compCrack := (1.0 - tdryeSmoothstep(0.0, 0.016+0.02*wear, compCrackVor.edgeDist)) * (1.0 - rill*0.7) * 0.35 * (1.0 - stoneMask)

	// Compose height field.
	h := 0.44 + (macro-0.5)*0.16 - rill*0.14 + (gritNoise-0.5)*0.065
	h += gritMask * 0.04
	h -= stoneRimDip
	h = math.Max(h, h*(1.0-pebSmall.mask*0.5)+0.42+pebSmall.height*0.24)
	if pebSmall.mask > 0 {
		h = tdryeLerp(h, 0.46+pebSmall.height*0.22, pebSmall.mask)
	}
	if pebLarge.mask > 0 {
		h = tdryeLerp(h, 0.48+pebLarge.height*0.34, pebLarge.mask)
	}
	h -= compCrack * 0.14
	h = tdryeClamp01(h)

	// Backcountry trail dirt palette.
	packedDirt := tdryeRGB{0.56, 0.45, 0.34}
	rutDark := tdryeRGB{0.42, 0.33, 0.24}
	looseDust := tdryeRGB{0.70, 0.60, 0.47}
	gritLight := tdryeRGB{0.73, 0.67, 0.58}

	soil := tdryeRGBLerp(rutDark, packedDirt, tdryeSmoothstep(0.20, 0.78, macro*0.65+(1.0-rill)*0.35))
	soil = tdryeRGBLerp(soil, looseDust, tdryeSmoothstep(0.52, 0.90, rill*0.7+gritNoise*0.3)*0.65)
	soil = tdryeRGBLerp(soil, gritLight, gritMask*0.42)
	soil = tdryeRGBLerp(soil, tdryeRGB{0.26, 0.20, 0.14}, compCrack*0.75)

	// Rounded pebble mineral coloring (warm grey, tan sandstone, iron-stained quartz).
	albedo := soil
	if pebSmall.mask > 0 {
		stTone := tdryeHash2(int64(pebSmall.cellID&0xFFFF), int64((pebSmall.cellID>>16)&0xFFFF), seed^0x999)
		pebCol := tdryeTrailPebbleColor(stTone, gritNoise)
		albedo = tdryeRGBLerp(albedo, pebCol, pebSmall.mask)
	}
	if pebLarge.mask > 0 {
		stTone := tdryeHash2(int64(pebLarge.cellID&0xFFFF), int64((pebLarge.cellID>>16)&0xFFFF), seed^0xAAA)
		pebCol := tdryeTrailPebbleColor(stTone, gritNoise)
		// Dust settled around pebble perimeter.
		pebCol = tdryeRGBLerp(looseDust, pebCol, tdryeSmoothstep(0.05, 0.45, pebLarge.edgeFactor))
		albedo = tdryeRGBLerp(albedo, pebCol, pebLarge.mask)
	}

	// Soil is compacted matte (0.80..0.94), pebbles are slightly smoother (0.60..0.74).
	soilRough := 0.84 + (gritNoise-0.5)*0.08 + rill*0.05 - (1.0-rill)*0.04
	pebRough := 0.64 + (gritNoise-0.5)*0.08
	rough := tdryeLerp(soilRough, pebRough, stoneMask)
	rough = tdryeClamp01(math.Max(0.52, math.Min(0.97, rough)))

	creviceAO := 1.0 - stoneRimAO*0.58 - compCrack*0.45 - rill*0.14
	return tdryeSample{
		albedo:    albedo,
		height:    h,
		roughness: rough,
		creviceAO: tdryeClamp01(creviceAO),
		stoneMask: stoneMask,
	}
}

func tdryeTrailPebbleColor(tone, grain float64) tdryeRGB {
	grey := tdryeRGB{0.55, 0.53, 0.50}
	tan := tdryeRGB{0.64, 0.57, 0.47}
	rust := tdryeRGB{0.56, 0.44, 0.34}
	slate := tdryeRGB{0.44, 0.42, 0.40}

	var base tdryeRGB
	switch {
	case tone < 0.35:
		base = tdryeRGBLerp(slate, grey, tone/0.35)
	case tone < 0.72:
		base = tdryeRGBLerp(grey, tan, (tone-0.35)/0.37)
	default:
		base = tdryeRGBLerp(tan, rust, (tone-0.72)/0.28)
	}
	return tdryeRGBMul(base, 0.88+0.24*grain)
}

// tdryeEvalHardpan synthesizes arid desert alluvial hardpan pavement studded with
// wind-scoured angular desert varnish stones embedded in pale baked clay crust.
func tdryeEvalHardpan(u, v float64, repeat int, wear float64, seed uint64) tdryeSample {
	// Flat baked clay crust plates with desiccation joints.
	warpAmp := 0.024 / float64(repeat) * (0.5 + 0.8*wear)
	wu := tdryeWrap01(u + (tdryePerFBM(u, v, repeat*2, repeat*2, 2, 0.5, seed^0x123)-0.5)*warpAmp*2.0)
	wv := tdryeWrap01(v + (tdryePerFBM(u, v, repeat*2, repeat*2, 2, 0.5, seed^0x234)-0.5)*warpAmp*2.0)

	plates := tdryePerVoronoi(wu, wv, repeat*2, repeat*2, 0.86, seed^0x345)
	jointWidth := 0.028 + 0.052*wear
	jointMask := 1.0 - tdryeSmoothstep(0.0, jointWidth, plates.edgeDist)
	plateIDVal := tdryeHash2(int64(plates.cellID&0xFFFF), int64((plates.cellID>>16)&0xFFFF), seed^0x346)

	// Fine alkali silt & wind-swept crust ripple.
	macro := tdryePerFBM(u, v, repeat, repeat, 3, 0.48, seed^0x456)
	crustFine := tdryePerFBM(u, v, repeat*10, repeat*10, 3, 0.55, seed^0x567)

	// Wind-scoured angular desert varnish stones (higher angularity = faceted polygons).
	varnishLarge := tdryePerStoneField(u, v, repeat*3, repeat*3, 0.28, 0.45, 0.38, 0.44+0.32*wear, seed^0x678)
	varnishMed := tdryePerStoneField(u, v, repeat*6, repeat*6, 0.27, 0.43, 0.34, 0.48+0.26*wear, seed^0x789)
	varnishSmall := tdryePerStoneField(u, v, repeat*11, repeat*11, 0.24, 0.40, 0.28, 0.40+0.22*wear, seed^0x89A)

	stoneMask := math.Max(varnishLarge.mask, math.Max(varnishMed.mask*0.92, varnishSmall.mask*0.80))
	stoneRimAO := tdryeClamp01(varnishLarge.rimAO*0.95 + varnishMed.rimAO*0.65 + varnishSmall.rimAO*0.35)
	stoneRimDip := varnishLarge.rimDip*0.11 + varnishMed.rimDip*0.06 + varnishSmall.rimDip*0.03

	// Flat baked crust height with recessed desiccation joints and proud angular stones.
	crustH := 0.48 + (plateIDVal-0.5)*0.05 + (macro-0.5)*0.07 + (crustFine-0.5)*0.035
	crustH -= jointMask * (0.20 + 0.12*wear)
	crustH -= stoneRimDip

	h := crustH
	if varnishSmall.mask > 0 {
		h = tdryeLerp(h, 0.50+varnishSmall.height*0.18, varnishSmall.mask)
	}
	if varnishMed.mask > 0 {
		h = tdryeLerp(h, 0.52+varnishMed.height*0.28, varnishMed.mask)
	}
	if varnishLarge.mask > 0 {
		h = tdryeLerp(h, 0.54+varnishLarge.height*0.38, varnishLarge.mask)
	}
	h = tdryeClamp01(h)

	// Pale baked clay crust palette + dark manganese/iron desert varnish stones.
	clayPale := tdryeRGB{0.82, 0.74, 0.61}
	clayWarm := tdryeRGB{0.73, 0.63, 0.49}
	alkaliDust := tdryeRGB{0.87, 0.81, 0.70}
	jointDark := tdryeRGB{0.42, 0.34, 0.25}

	crustCol := tdryeRGBLerp(clayWarm, clayPale, tdryeClamp01(0.35+0.45*macro+0.2*plateIDVal))
	crustCol = tdryeRGBLerp(crustCol, alkaliDust, tdryeSmoothstep(0.55, 0.90, crustFine)*0.35)
	crustCol = tdryeRGBLerp(crustCol, jointDark, jointMask*0.78)

	albedo := crustCol
	if varnishSmall.mask > 0 {
		t := tdryeHash2(int64(varnishSmall.cellID&0xFFFF), int64((varnishSmall.cellID>>16)&0xFFFF), seed^0x9AB)
		albedo = tdryeRGBLerp(albedo, tdryeVarnishStoneColor(t, crustFine), varnishSmall.mask)
	}
	if varnishMed.mask > 0 {
		t := tdryeHash2(int64(varnishMed.cellID&0xFFFF), int64((varnishMed.cellID>>16)&0xFFFF), seed^0xABC)
		sc := tdryeVarnishStoneColor(t, crustFine)
		sc = tdryeRGBLerp(clayPale, sc, tdryeSmoothstep(0.05, 0.35, varnishMed.edgeFactor))
		albedo = tdryeRGBLerp(albedo, sc, varnishMed.mask)
	}
	if varnishLarge.mask > 0 {
		t := tdryeHash2(int64(varnishLarge.cellID&0xFFFF), int64((varnishLarge.cellID>>16)&0xFFFF), seed^0xBCD)
		sc := tdryeVarnishStoneColor(t, crustFine)
		sc = tdryeRGBLerp(clayPale, sc, tdryeSmoothstep(0.04, 0.32, varnishLarge.edgeFactor))
		albedo = tdryeRGBLerp(albedo, sc, varnishLarge.mask)
	}

	// Baked clay is matte (0.85..0.95); wind-scoured desert varnish stones have glossy patina (0.42..0.58).
	crustRough := 0.88 + (crustFine-0.5)*0.07 + jointMask*0.06
	stoneRough := 0.46 + (crustFine-0.5)*0.10 + (1.0-tdryeSmoothstep(0.1, 0.55, math.Max(varnishLarge.edgeFactor, varnishMed.edgeFactor)))*0.14
	rough := tdryeLerp(crustRough, stoneRough, stoneMask)
	rough = tdryeClamp01(math.Max(0.38, math.Min(0.97, rough)))

	creviceAO := 1.0 - jointMask*0.58*(1.0-stoneMask*0.5) - stoneRimAO*0.56
	return tdryeSample{
		albedo:    albedo,
		height:    h,
		roughness: rough,
		creviceAO: tdryeClamp01(creviceAO),
		stoneMask: stoneMask,
	}
}

func tdryeVarnishStoneColor(tone, micro float64) tdryeRGB {
	varnishDark := tdryeRGB{0.23, 0.19, 0.16}
	varnishBrown := tdryeRGB{0.34, 0.27, 0.21}
	desertRed := tdryeRGB{0.43, 0.30, 0.23}
	basaltGrey := tdryeRGB{0.31, 0.29, 0.28}

	var base tdryeRGB
	switch {
	case tone < 0.35:
		base = tdryeRGBLerp(varnishDark, basaltGrey, tone/0.35)
	case tone < 0.72:
		base = tdryeRGBLerp(varnishDark, varnishBrown, (tone-0.35)/0.37)
	default:
		base = tdryeRGBLerp(varnishBrown, desertRed, (tone-0.72)/0.28)
	}
	return tdryeRGBMul(base, 0.84+0.32*micro)
}

func tdryeApplyTint(base, tint tdryeRGB, stoneMask float64) tdryeRGB {
	// Shift base soil toward tint while preserving relative luminance contrast and keeping stones partially natural.
	luma := tdryeLuminance(base)
	tintLuma := math.Max(0.08, tdryeLuminance(tint))
	scale := luma / tintLuma
	tinted := tdryeRGB{
		r: tint.r * scale,
		g: tint.g * scale,
		b: tint.b * scale,
	}
	strength := 0.65 * (1.0 - 0.55*stoneMask)
	return tdryeRGBLerp(base, tdryeRGBClamp(tinted), strength)
}

func tdryeBuildNormalAndAO(heightBuf, creviceBuf []float64, w, h int, style string) (*image.NRGBA, *image.NRGBA, float64) {
	rect := image.Rect(0, 0, w, h)
	normalImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	strength := 3.2
	switch style {
	case "trail":
		strength = 3.6
	case "hardpan":
		strength = 4.0
	}
	// Keep tangent-space normal steepness resolution-consistent across sizes; each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := strength * (float64(w) / 256.0)
	if gradScaleX < 1.2 {
		gradScaleX = 1.2
	}
	gradScaleY := strength * (float64(h) / 256.0)
	if gradScaleY < 1.2 {
		gradScaleY = 1.2
	}

	var sumAO float64
	radius2 := 2
	if min(w, h) < 32 {
		radius2 = 1
	}

	for y := 0; y < h; y++ {
		ym := tdryeModInt(y-1, h)
		yp := tdryeModInt(y+1, h)
		ym2 := tdryeModInt(y-radius2, h)
		yp2 := tdryeModInt(y+radius2, h)
		for x := 0; x < w; x++ {
			xm := tdryeModInt(x-1, w)
			xp := tdryeModInt(x+1, w)
			xm2 := tdryeModInt(x-radius2, w)
			xp2 := tdryeModInt(x+radius2, w)

			// Periodic 3x3 Sobel gradients.
			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mc := heightBuf[y*w+x]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.125 * gradScaleX
			dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.125 * gradScaleY

			// OpenGL tangent-space normal: +X right, +Y up, +Z out of surface.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tdryeToByte(nx*0.5 + 0.5),
				G: tdryeToByte(ny*0.5 + 0.5),
				B: tdryeToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-scale periodic cavity AO combined with analytical crevice/pebble-rim AO.
			avg1 := (tl + tc + tr + ml + mr + bl + bc + br) * 0.125
			avg2 := (heightBuf[ym2*w+x] + heightBuf[yp2*w+x] + heightBuf[y*w+xm2] + heightBuf[y*w+xp2]) * 0.25
			cavity := math.Max(0.0, avg1-mc)*1.6 + math.Max(0.0, avg2-mc)*1.1
			ao := tdryeClamp01(creviceBuf[y*w+x] * (1.0 - tdryeClamp01(cavity*1.4)*0.45))
			sumAO += ao

			ab := tdryeToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
		}
	}

	return normalImg, aoImg, sumAO / float64(w*h)
}

func tdryeComputeSeamMAE(albedo, height *image.NRGBA) float64 {
	w := albedo.Bounds().Dx()
	h := albedo.Bounds().Dy()
	var sum float64
	var count float64

	for y := 0; y < h; y++ {
		o0 := albedo.PixOffset(0, y)
		o1 := albedo.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(albedo.Pix[o0+c])-float64(albedo.Pix[o1+c])) / 255.0
			count++
		}
		h0 := height.Pix[height.PixOffset(0, y)]
		h1 := height.Pix[height.PixOffset(w-1, y)]
		sum += math.Abs(float64(h0)-float64(h1)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		o0 := albedo.PixOffset(x, 0)
		o1 := albedo.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(albedo.Pix[o0+c])-float64(albedo.Pix[o1+c])) / 255.0
			count++
		}
		h0 := height.Pix[height.PixOffset(x, 0)]
		h1 := height.Pix[height.PixOffset(x, h-1)]
		sum += math.Abs(float64(h0)-float64(h1)) / 255.0
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / count
}

// --- Periodic procedural noise, Voronoi, and stone scatter primitives ---

func tdryePerNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := tdryeModInt(ix, px)
	x1 := tdryeModInt(ix+1, px)
	y0 := tdryeModInt(iy, py)
	y1 := tdryeModInt(iy+1, py)

	v00 := tdryeHash2(int64(x0), int64(y0), seed)
	v10 := tdryeHash2(int64(x1), int64(y0), seed)
	v01 := tdryeHash2(int64(x0), int64(y1), seed)
	v11 := tdryeHash2(int64(x1), int64(y1), seed)

	nx0 := tdryeLerp(v00, v10, sx)
	nx1 := tdryeLerp(v01, v11, sx)
	return tdryeLerp(nx0, nx1, sy)
}

func tdryePerFBM(u, v float64, px, py, octaves int, gain float64, seed uint64) float64 {
	var sum, ampSum float64
	amp := 1.0
	curX, curY := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tdryePerNoise(u, v, curX, curY, seed+uint64(i)*0x9E3779B97F4A7C15)
		ampSum += amp
		amp *= gain
		curX *= 2
		curY *= 2
	}
	return sum / ampSum
}

func tdryePerRidgedFBM(u, v float64, px, py, octaves int, gain float64, seed uint64) float64 {
	var sum, ampSum float64
	amp := 1.0
	curX, curY := px, py
	for i := 0; i < octaves; i++ {
		n := tdryePerNoise(u, v, curX, curY, seed+uint64(i)*0x517CC1B727220A95)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		ampSum += amp
		amp *= gain
		curX *= 2
		curY *= 2
	}
	return sum / ampSum
}

func tdryePerVoronoi(u, v float64, px, py int, jitter float64, seed uint64) tdryeVoronoiHit {
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	best1 := 1e9
	best2 := 1e9
	var bestID uint64
	var bestDX, bestDY float64

	for oy := -1; oy <= 1; oy++ {
		cy := iy + oy
		wy := tdryeModInt(cy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			wx := tdryeModInt(cx, px)

			jx := 0.5 + (tdryeHash3(int64(wx), int64(wy), 1, seed)-0.5)*jitter
			jy := 0.5 + (tdryeHash3(int64(wx), int64(wy), 2, seed)-0.5)*jitter

			dx := (float64(cx) + jx) - x
			dy := (float64(cy) + jy) - y
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist < best1 {
				best2 = best1
				best1 = dist
				bestID = tdryeSplitMix64(uint64(wx)*0x9E3779B185EBCA87 ^ uint64(wy)*0xC2B2AE3D27D4EB4F ^ seed)
				bestDX = dx
				bestDY = dy
			} else if dist < best2 {
				best2 = dist
			}
		}
	}

	return tdryeVoronoiHit{
		f1:       best1,
		f2:       best2,
		edgeDist: best2 - best1,
		cellID:   bestID,
		dx:       bestDX,
		dy:       bestDY,
	}
}

// tdryePerStoneField evaluates a periodic scatter of pebbles, clods, or angular
// desert varnish stones with embedded collar depressions and rim AO.
func tdryePerStoneField(u, v float64, px, py int, minRad, maxRad, angularity, occupancy float64, seed uint64) tdryeStoneHit {
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	var out tdryeStoneHit

	for oy := -1; oy <= 1; oy++ {
		cy := iy + oy
		wy := tdryeModInt(cy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			wx := tdryeModInt(cx, px)

			occ := tdryeHash3(int64(wx), int64(wy), 0, seed)
			if occ > occupancy {
				continue
			}

			jx := 0.16 + 0.68*tdryeHash3(int64(wx), int64(wy), 1, seed)
			jy := 0.16 + 0.68*tdryeHash3(int64(wx), int64(wy), 2, seed)
			rad := tdryeLerp(minRad, maxRad, tdryeHash3(int64(wx), int64(wy), 3, seed))
			angle := tdryeHash3(int64(wx), int64(wy), 4, seed) * 2.0 * math.Pi
			aspect := tdryeLerp(0.62, 1.38, tdryeHash3(int64(wx), int64(wy), 5, seed))
			facets := 3.0 + math.Floor(tdryeHash3(int64(wx), int64(wy), 6, seed)*4.0) // 3..6 facets

			dx := x - (float64(cx) + jx)
			dy := y - (float64(cy) + jy)

			ca := math.Cos(angle)
			sa := math.Sin(angle)
			lx := (dx*ca + dy*sa) / aspect
			ly := (-dx*sa + dy*ca) * aspect

			theta := math.Atan2(ly, lx)
			// Faceted angular modulation for wind-scoured stones vs smooth pebbles.
			angMod := 1.0 + angularity*(0.24*math.Cos(facets*theta)+0.12*math.Sin((facets+2.0)*theta+1.1))
			dist := math.Sqrt(lx*lx+ly*ly) / (rad * angMod)

			// Embedded collar rim AO and soil depression just outside the stone edge.
			if dist > 0.78 && dist < 1.52 {
				rim := math.Sin(tdryeClamp01((dist-0.78)/0.74) * math.Pi)
				if rim > out.rimAO {
					out.rimAO = rim
				}
				dip := math.Exp(-math.Pow((dist-1.08)/0.22, 2.0))
				if dip > out.rimDip {
					out.rimDip = dip
				}
			}

			if dist < 1.06 {
				mask := 1.0 - tdryeSmoothstep(0.84, 1.06, dist)
				// Beveled dome profile: flatter top for angular stones, rounder for pebbles.
				edgeFactor := tdryeClamp01(1.0 - dist)
				var dome float64
				if angularity > 0.25 {
					// Flat-topped wind-scoured facet profile.
					dome = math.Pow(tdryeSmoothstep(0.0, 0.55, edgeFactor), 0.7) * (0.75 + 0.25*math.Cos(theta*facets)*angularity)
				} else {
					// Smooth rounded pebble dome.
					dome = math.Sqrt(math.Max(0.0, 1.0-math.Min(1.0, dist*dist)))
				}
				if mask > out.mask {
					out.mask = mask
					out.height = tdryeClamp01(dome)
					out.edgeFactor = edgeFactor
					out.cellID = tdryeSplitMix64(uint64(wx)*0x9E3779B185EBCA87 ^ uint64(wy)*0xC2B2AE3D27D4EB4F ^ seed)
				}
			}
		}
	}

	return out
}

func tdryeSplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func tdryeHash2(x, y int64, seed uint64) float64 {
	h := tdryeSplitMix64(uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tdryeHash3(x, y, z int64, seed uint64) float64 {
	h := tdryeSplitMix64(uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(z)*0x165667B19E3779F9 ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tdryeModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tdryeWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tdryeClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tdryeLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdryeSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tdryeClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tdryeRGBLerp(a, b tdryeRGB, t float64) tdryeRGB {
	return tdryeRGB{
		r: tdryeLerp(a.r, b.r, t),
		g: tdryeLerp(a.g, b.g, t),
		b: tdryeLerp(a.b, b.b, t),
	}
}

func tdryeRGBMul(a tdryeRGB, s float64) tdryeRGB {
	return tdryeRGB{r: a.r * s, g: a.g * s, b: a.b * s}
}

func tdryeRGBClamp(c tdryeRGB) tdryeRGB {
	return tdryeRGB{
		r: tdryeClamp01(c.r),
		g: tdryeClamp01(c.g),
		b: tdryeClamp01(c.b),
	}
}

func tdryeLuminance(c tdryeRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tdryeToByte(v float64) uint8 {
	v = tdryeClamp01(v)
	return uint8(math.Round(v * 255.0))
}
