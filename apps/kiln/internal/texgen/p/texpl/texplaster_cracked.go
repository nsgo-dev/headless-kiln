package texpl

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
	tplscDefaultSize   = 512
	tplscMinSize       = 16
	tplscMaxSize       = 4096
	tplscDefaultStyle  = "cracked"
	tplscDefaultRepeat = 3
	tplscMinRepeat     = 1
	tplscMaxRepeat     = 16
	tplscDefaultWear   = 0.45
	tplscMinWear       = 0.0
	tplscMaxWear       = 1.0
	tplscDefaultSeed   = int64(1)
)

var tplscStyles = []string{"cracked", "exposed-lath", "damp"}

// tplscVariant is the generator kiln gen tex plastercrack ran before it was merged into plaster: these values draw what it drew, with the defaults and ranges it had.
var tplscVariant = clikit.Variant{Command: &clikit.Command{Define: tplscDefine, Out: clikit.OutMaps}, Values: tplscStyles}

type tplscOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tplscReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"mode"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	DamageFraction   float64 `json:"damageFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tplscResult struct {
	clikit.Result
	tplscReport
}

type tplscRGB struct {
	r, g, b float64
}

type tplscMaps struct {
	size      int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	heightImg *image.NRGBA
	report    tplscReport
}

func tplscDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "mode", tplscDefaultStyle, "plaster degradation `style` ("+strings.Join(tplscStyles, ", ")+")")
	size := clikit.SizeVar(fs, tplscDefaultSize, tplscMinSize, tplscMaxSize)
	fs.IntVar(&repeat, "repeat", tplscDefaultRepeat, fmt.Sprintf("base seamless tile pattern `repeat` frequency (%d..%d)", tplscMinRepeat, tplscMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base plaster `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tplscDefaultWear, fmt.Sprintf("cracking, spalling, lath exposure, and mold/damp `intensity` (%g..%g)", tplscMinWear, tplscMaxWear))
	fs.Int64Var(&seed, "seed", tplscDefaultSeed, "deterministic integer `seed` for cracks, spalling, wood grain, and stains")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex plaster takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex plaster requires -o <folder or albedo.png>")
		}

		style, err := tplscParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tplscCheckIntRange("repeat", repeat, tplscMinRepeat, tplscMaxRepeat); err != nil {
			return err
		}
		if err := tplscCheckFloatRange("wear", wear, tplscMinWear, tplscMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tplscParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tplscOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tplscGenerateDir(opts)
		if err != nil {
			return err
		}

		doc := tplscResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texplaster"},
			tplscReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, repeat=%d, wear=%.2f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tplscParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "cracked", "exposed-lath", "damp":
		return v, nil
	default:
		return "", fmt.Errorf("expected cracked, exposed-lath, or damp, got %q", s)
	}
}

func tplscCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tplscCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tplscParseHexColor(s string) (tplscRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tplscRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tplscRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tplscRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tplscGenerateDir(opts tplscOptions) (tplscReport, error) {
	maps, err := tplscSynthesize(opts)
	if err != nil {
		return tplscReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tplscReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.heightImg},
	}
	for _, f := range files {
		if err := tplscWritePNG(f.path, f.img); err != nil {
			return tplscReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tplscWritePNG(path string, img image.Image) error {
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

func tplscSynthesize(opts tplscOptions) (*tplscMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tplscRGB
	if opts.Tint != "" {
		c, err := tplscParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9
	rep := opts.Repeat
	wear := opts.Wear

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma      float64
		sumLumaSq    float64
		sumHeight    float64
		sumRough     float64
		damagePixels int
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			var (
				col     tplscRGB
				hVal    float64
				rough   float64
				aoBias  float64
				damaged bool
			)

			switch opts.Style {
			case "cracked":
				col, hVal, rough, aoBias, damaged = tplscEvalAged(u, v, rep, wear, hasTint, tintColor, seedBase)
			case "exposed-lath":
				col, hVal, rough, aoBias, damaged = tplscEvalLath(u, v, rep, wear, hasTint, tintColor, seedBase)
			case "damp":
				col, hVal, rough, aoBias, damaged = tplscEvalDamp(u, v, rep, wear, hasTint, tintColor, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = tplscClamp(hVal, 0, 1)
			rough = tplscClamp(rough, 0.04, 1.0)
			aoBias = tplscClamp(aoBias, 0, 1)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			r8 := tplscToByte(col.r)
			g8 := tplscToByte(col.g)
			b8 := tplscToByte(col.b)
			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = r8
			albedoImg.Pix[off+1] = g8
			albedoImg.Pix[off+2] = b8
			albedoImg.Pix[off+3] = 255

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			if damaged {
				damagePixels++
			}
		}
	}

	normalStrength := 5.5
	if opts.Style == "exposed-lath" {
		normalStrength = 8.0
	} else if opts.Style == "damp" {
		normalStrength = 4.5
	}
	normalImg := tplscBuildNormalMap(heightBuf, w, h, normalStrength)

	aoImg, meanAO := tplscBuildAOMap(heightBuf, aoBiasBuf, w, h)
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			tplscSetGray(roughImg, x, y, roughBuf[idx])
			tplscSetGray(heightImg, x, y, heightBuf[idx])
		}
	}

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := sumLumaSq*invTotal - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	seamDiff := tplscSeamlessEdgeDiff(albedoImg, heightImg)

	maps := &tplscMaps{
		size:      w,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		heightImg: heightImg,
		report: tplscReport{
			Resolution:       [2]int{w, h},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tplscRound4(meanLuma),
			ContrastStdDev:   tplscRound4(math.Sqrt(variance)),
			MeanHeight:       tplscRound4(sumHeight * invTotal),
			MeanRoughness:    tplscRound4(sumRough * invTotal),
			MeanAO:           tplscRound4(meanAO),
			DamageFraction:   tplscRound4(float64(damagePixels) * invTotal),
			SeamlessEdgeDiff: tplscRound4(seamDiff),
		},
	}
	if w == h {
		maps.report.Size = w
	}
	return maps, nil
}

// tplscEvalAged evaluates warm antique ivory-beige lime plaster with branching spiderweb stress
// fissures, subtle blistering paint pockets, and chalky matte surface micro-grain.
func tplscEvalAged(u, v float64, rep int, wear float64, hasTint bool, tint tplscRGB, seed uint64) (tplscRGB, float64, float64, float64, bool) {
	// Domain warp for organic stress-crack meandering (strictly periodic in u, v).
	warpX := (tplscTileFBM(u, v, rep*2, rep*2, 4, seed^0x111) - 0.5) * 0.085
	warpY := (tplscTileFBM(u, v, rep*2, rep*2, 4, seed^0x222) - 0.5) * 0.085
	wu := tplscWrap01(u + warpX)
	wv := tplscWrap01(v + warpY)

	// Fine secondary warp for jagged fissure edges.
	fineWarpX := (tplscTileFBM(u, v, rep*6, rep*6, 3, seed^0x333) - 0.5) * 0.022
	fineWarpY := (tplscTileFBM(u, v, rep*6, rep*6, 3, seed^0x444) - 0.5) * 0.022
	fwu := tplscWrap01(wu + fineWarpX)
	fwv := tplscWrap01(wv + fineWarpY)

	// Primary branching spiderweb stress fissures via periodic Voronoi cell boundaries.
	cellID1, edgeDist1 := tplscTileVoronoiEdge(fwu, fwv, rep*2, rep*2, seed^0xA01)
	// Secondary finer crazing network intersecting primary cracks.
	_, edgeDist2 := tplscTileVoronoiEdge(fwu, fwv, rep*5, rep*5, seed^0xA02)
	// Stress-field density mask so cracks branch and taper naturally.
	stressField := tplscTileFBM(u, v, rep, rep, 3, seed^0xA03)

	primaryWidth := 0.018 + 0.038*wear
	primaryCrack := 1.0 - tplscSmoothstep(primaryWidth*0.28, primaryWidth, edgeDist1)
	primaryCrack *= tplscSmoothstep(0.18-0.14*wear, 0.55, stressField)

	secondaryWidth := 0.012 + 0.024*wear
	secondaryCrack := 1.0 - tplscSmoothstep(secondaryWidth*0.25, secondaryWidth, edgeDist2)
	// Concentrate secondary crazing near primary fissures and high-stress patches.
	nearPrimary := 1.0 - tplscSmoothstep(0.0, 0.24, edgeDist1)
	secondaryCrack *= tplscClamp(0.25+0.75*nearPrimary, 0, 1) * tplscSmoothstep(0.25-0.18*wear, 0.65, stressField)

	crackMask := math.Max(primaryCrack, secondaryCrack*0.72)

	// Subtle blistering paint pockets: localized raised domes with hairline undercut rims.
	blisterNoise := tplscTileFBM(u, v, rep*3, rep*3, 3, seed^0xB01)
	blisterThreshold := 0.72 - 0.16*wear
	blisterDome := tplscSmoothstep(blisterThreshold, blisterThreshold+0.14, blisterNoise) * (1.0 - crackMask)
	blisterRim := tplscSmoothstep(blisterThreshold-0.03, blisterThreshold, blisterNoise) *
		(1.0 - tplscSmoothstep(blisterThreshold, blisterThreshold+0.04, blisterNoise)) * (1.0 - crackMask)

	// Trowel undulation, lime patina, and chalky micro-grain.
	trowel := tplscTileFBM(u, v, rep*2, rep*2, 3, seed^0xC01)
	patina := tplscTileFBM(u, v, rep*4, rep*4, 4, seed^0xC02)
	microGrain := tplscTileFBM(u, v, rep*16, rep*16, 3, seed^0xC03)
	grit := tplscTileValueNoise(u, v, rep*32, rep*32, seed^0xC04)

	// Base antique ivory-beige lime plaster palette.
	baseLight := tplscRGB{0.855, 0.812, 0.725}
	baseWarm := tplscRGB{0.745, 0.682, 0.585}
	if hasTint {
		baseLight = tplscRGB{
			r: tplscClamp(tint.r*1.06, 0, 1),
			g: tplscClamp(tint.g*1.06, 0, 1),
			b: tplscClamp(tint.b*1.06, 0, 1),
		}
		baseWarm = tplscRGB{
			r: tint.r * 0.84,
			g: tint.g * 0.83,
			b: tint.b * 0.80,
		}
	}

	col := tplscLerpRGB(baseWarm, baseLight, 0.35+0.55*trowel+(cellID1-0.5)*0.08)
	// Subtle aged ochre/dust mottling.
	dustColor := tplscRGB{baseWarm.r * 0.82, baseWarm.g * 0.79, baseWarm.b * 0.72}
	col = tplscLerpRGB(col, dustColor, patina*0.28*(0.4+0.6*wear))
	// Chalky lime highlight on blistering paint domes.
	chalkHighlight := tplscRGB{
		r: tplscClamp(baseLight.r+0.06, 0, 1),
		g: tplscClamp(baseLight.g+0.055, 0, 1),
		b: tplscClamp(baseLight.b+0.045, 0, 1),
	}
	col = tplscLerpRGB(col, chalkHighlight, blisterDome*0.35)
	// Micro-grain luminance variation.
	grainDelta := (microGrain-0.5)*0.055 + (grit-0.5)*0.025
	col = tplscRGB{
		r: tplscClamp(col.r+grainDelta, 0, 1),
		g: tplscClamp(col.g+grainDelta*0.98, 0, 1),
		b: tplscClamp(col.b+grainDelta*0.92, 0, 1),
	}

	// Darken crack lip slightly and fill fissure interior with dark dusty umber-charcoal.
	lipZone := (1.0 - tplscSmoothstep(primaryWidth*0.9, primaryWidth*2.6, edgeDist1)) * tplscSmoothstep(0.2, 0.6, stressField)
	col = tplscLerpRGB(col, tplscRGB{col.r * 0.82, col.g * 0.80, col.b * 0.76}, lipZone*0.35)
	crackInterior := tplscRGB{0.19, 0.16, 0.13}
	col = tplscLerpRGB(col, crackInterior, tplscClamp(crackMask*1.08, 0, 1))
	col = tplscLerpRGB(col, tplscRGB{col.r * 0.86, col.g * 0.84, col.b * 0.81}, blisterRim*0.45)

	// Heightfield: flat-troweled lime wall, raised blisters, sharp recessed spiderweb fissures.
	hVal := 0.76 + (trowel-0.5)*0.05 + (microGrain-0.5)*0.028 + (grit-0.5)*0.014
	hVal += blisterDome * (0.045 + 0.035*wear)
	hVal -= blisterRim * 0.04
	hVal -= primaryCrack * (0.34 + 0.14*wear)
	hVal -= secondaryCrack * (0.14 + 0.06*wear)

	// Roughness: chalky matte plaster, slightly smoother taut blister paint, dusty fissures.
	rough := 0.82 + (microGrain-0.5)*0.08 + patina*0.05
	rough = tplscLerp(rough, 0.66, blisterDome*0.55)
	rough = tplscLerp(rough, 0.96, crackMask)

	// Analytic AO bias for deep fissures and blister undercut rims.
	aoBias := 1.0 - primaryCrack*0.72 - secondaryCrack*0.38 - blisterRim*0.22
	damaged := crackMask > 0.25 || blisterDome > 0.45

	return col, hVal, rough, aoBias, damaged
}

// tplscEvalLath evaluates a crumbling abandoned lath-and-plaster ruin wall where spalled patches
// reveal recessed horizontal rough-sawn wooden lath strips and dark inter-lath cavities beneath
// sharp broken plaster rims.
func tplscEvalLath(u, v float64, rep int, wear float64, hasTint bool, tint tplscRGB, seed uint64) (tplscRGB, float64, float64, float64, bool) {
	// Spall contour field: large irregular broken plaster patches.
	warpX := (tplscTileFBM(u, v, rep*2, rep*2, 4, seed^0x501) - 0.5) * 0.12
	warpY := (tplscTileFBM(u, v, rep*2, rep*2, 4, seed^0x502) - 0.5) * 0.12
	su := tplscWrap01(u + warpX)
	sv := tplscWrap01(v + warpY)

	spallMacro := tplscTileFBM(su, sv, rep, rep, 4, seed^0x503)
	spallChip := tplscTileFBM(u, v, rep*5, rep*5, 3, seed^0x504)
	spallField := 0.78*spallMacro + 0.22*spallChip

	// Wear controls how much plaster has fallen away (threshold in [0.22..0.72]).
	spallCut := 0.26 + 0.44*wear
	// Smooth signed distance from broken plaster rim: >0 is intact plaster, <0 is exposed cavity.
	rimDist := spallField - spallCut

	plasterMask := tplscSmoothstep(-0.014, 0.016, rimDist)
	// Intermediate brown/scratch-coat plaster ledge along the broken rim.
	scratchLedge := tplscSmoothstep(-0.055, -0.015, rimDist) * (1.0 - plasterMask)
	// Shadow overhang right inside the cavity under the broken plaster cliff.
	rimOverhang := tplscSmoothstep(-0.095, -0.010, rimDist) * (1.0 - plasterMask)

	// Horizontal rough-sawn wooden lath strips (strictly periodic in v).
	lathRows := rep * 6
	rowPos := v * float64(lathRows)
	rowIdx := int(math.Floor(rowPos)) % lathRows
	rowFrac := rowPos - math.Floor(rowPos)

	// Slight organic edge wobble along each rough-sawn wood lath strip.
	edgeWobble := (tplscTileValueNoise(u, float64(rowIdx)/float64(lathRows), rep*8, lathRows, seed^0x601) - 0.5) * 0.06
	gapHalf := 0.135
	slatMask := tplscSmoothstep(gapHalf-0.03+edgeWobble, gapHalf+0.03+edgeWobble, rowFrac) *
		(1.0 - tplscSmoothstep(1.0-gapHalf-0.03-edgeWobble, 1.0-gapHalf+0.03-edgeWobble, rowFrac))

	// Per-slat wood variation and horizontal rough-sawn fiber grain.
	slatHash := tplscHash01(rowIdx, 17, seed^0x602)
	slatTone := tplscHash01(rowIdx, 41, seed^0x603)
	woodGrain := tplscTileFBM(u, v, rep*2, lathRows*6, 4, seed^0x604+uint64(rowIdx)*0x9E37)
	woodFibers := tplscTileFBM(u, v, rep*4, lathRows*14, 3, seed^0x605)
	sawMarks := tplscTileValueNoise(u, v, rep*28, lathRows*2, seed^0x606)

	woodBase := tplscRGB{
		r: 0.42 + (slatTone-0.5)*0.12,
		g: 0.31 + (slatTone-0.5)*0.09,
		b: 0.21 + (slatTone-0.5)*0.07,
	}
	woodDark := tplscRGB{woodBase.r * 0.62, woodBase.g * 0.59, woodBase.b * 0.55}
	woodCol := tplscLerpRGB(woodDark, woodBase, 0.35+0.55*woodGrain)
	woodCol = tplscLerpRGB(woodCol, tplscRGB{woodCol.r * 0.85, woodCol.g * 0.84, woodCol.b * 0.82}, (1.0-woodFibers)*0.30)
	// Dusty lime residue clinging to exposed lath strips.
	lathDust := tplscTileFBM(u, v, rep*4, rep*4, 3, seed^0x607)
	woodCol = tplscLerpRGB(woodCol, tplscRGB{0.64, 0.60, 0.53}, lathDust*0.28)

	// Occasional squeezed lime plaster "keys" lodged in the dark inter-lath gaps.
	keyNoise := tplscTileFBM(u, v, rep*5, lathRows, 3, seed^0x608)
	keyMask := tplscSmoothstep(0.62, 0.78, keyNoise) * (1.0 - slatMask)
	cavityCol := tplscRGB{0.07, 0.06, 0.055}
	keyCol := tplscRGB{0.46, 0.42, 0.36}
	gapCol := tplscLerpRGB(cavityCol, keyCol, keyMask*0.65)

	exposedCol := tplscLerpRGB(gapCol, woodCol, slatMask)
	exposedH := tplscLerp(0.06+keyMask*0.12, 0.29+(slatHash-0.5)*0.04+(woodGrain-0.5)*0.035+(sawMarks-0.5)*0.018, slatMask)
	exposedRough := tplscLerp(0.96, 0.80+(1.0-woodFibers)*0.12, slatMask)
	exposedAO := tplscLerp(0.18+keyMask*0.18, 0.76+(woodGrain-0.5)*0.08, slatMask)

	// Apply overhang shadow under the broken plaster cliff.
	exposedCol = tplscLerpRGB(exposedCol, tplscRGB{exposedCol.r * 0.45, exposedCol.g * 0.43, exposedCol.b * 0.40}, rimOverhang*0.65)
	exposedAO *= 1.0 - rimOverhang*0.52

	// Intact lime plaster with stress cracks radiating near broken rims.
	_, edgeDist := tplscTileVoronoiEdge(su, sv, rep*3, rep*3, seed^0x701)
	rimProx := 1.0 - tplscSmoothstep(0.0, 0.16, rimDist)
	crackW := 0.014 + 0.022*wear + 0.018*rimProx
	plasterCrack := (1.0 - tplscSmoothstep(crackW*0.25, crackW, edgeDist)) * tplscClamp(0.35+0.65*rimProx, 0, 1)

	trowel := tplscTileFBM(u, v, rep*2, rep*2, 3, seed^0x702)
	microGrain := tplscTileFBM(u, v, rep*14, rep*14, 3, seed^0x703)

	plasterLight := tplscRGB{0.81, 0.77, 0.69}
	plasterWarm := tplscRGB{0.69, 0.64, 0.56}
	if hasTint {
		plasterLight = tplscRGB{
			r: tplscClamp(tint.r*1.04, 0, 1),
			g: tplscClamp(tint.g*1.04, 0, 1),
			b: tplscClamp(tint.b*1.04, 0, 1),
		}
		plasterWarm = tplscRGB{tint.r * 0.83, tint.g * 0.81, tint.b * 0.78}
	}
	plasterCol := tplscLerpRGB(plasterWarm, plasterLight, 0.35+0.55*trowel)
	gDelta := (microGrain - 0.5) * 0.055
	plasterCol = tplscRGB{
		r: tplscClamp(plasterCol.r+gDelta, 0, 1),
		g: tplscClamp(plasterCol.g+gDelta*0.97, 0, 1),
		b: tplscClamp(plasterCol.b+gDelta*0.92, 0, 1),
	}
	// Dusty crumbling edge discoloration right along the spall rim.
	scratchCol := tplscRGB{0.56, 0.50, 0.42}
	plasterCol = tplscLerpRGB(plasterCol, scratchCol, rimProx*0.32)
	plasterCol = tplscLerpRGB(plasterCol, tplscRGB{0.18, 0.15, 0.12}, plasterCrack*0.92)

	plasterH := 0.84 + (trowel-0.5)*0.045 + (microGrain-0.5)*0.024 - plasterCrack*0.26
	plasterRough := 0.84 + (microGrain-0.5)*0.07 + plasterCrack*0.10
	plasterAO := 1.0 - plasterCrack*0.62

	// Blend exposed lath cavity -> intermediate scratch-coat ledge -> intact plaster.
	col := tplscLerpRGB(exposedCol, scratchCol, scratchLedge*0.85)
	hVal := tplscLerp(exposedH, 0.56+(microGrain-0.5)*0.04, scratchLedge*0.88)
	rough := tplscLerp(exposedRough, 0.93, scratchLedge)
	aoBias := tplscLerp(exposedAO, 0.62, scratchLedge)

	col = tplscLerpRGB(col, plasterCol, plasterMask)
	hVal = tplscLerp(hVal, plasterH, plasterMask)
	rough = tplscLerp(rough, plasterRough, plasterMask)
	aoBias = tplscLerp(aoBias, plasterAO, plasterMask)

	damaged := plasterMask < 0.5 || plasterCrack > 0.3
	return col, hVal, rough, aoBias, damaged
}

// tplscEvalDamp evaluates a neglected cellar/asylum plaster wall with dark water-seepage rings,
// creeping olive-charcoal mildew/mold blooms, flaking lime efflorescence, and damp low-roughness
// seepage streaks.
func tplscEvalDamp(u, v float64, rep int, wear float64, hasTint bool, tint tplscRGB, seed uint64) (tplscRGB, float64, float64, float64, bool) {
	// Vertically stretched domain warp for gravity-driven water seepage streaks.
	warpX := (tplscTileFBM(u, v, rep*3, rep, 4, seed^0x801) - 0.5) * 0.08
	warpY := (tplscTileFBM(u, v, rep*2, rep*2, 4, seed^0x802) - 0.5) * 0.11
	wu := tplscWrap01(u + warpX)
	wv := tplscWrap01(v + warpY)

	// Seepage pool + vertical trickle field.
	seepPool := tplscTileFBM(wu, wv, rep, rep, 4, seed^0x803)
	seepStreak := tplscTileFBM(wu, wv, rep*5, rep, 4, seed^0x804)
	wetField := 0.62*seepPool + 0.38*seepStreak

	// Wear shifts how far dampness and mold spread across the wall.
	dampCut := 0.56 - 0.26*wear
	dampMask := tplscSmoothstep(dampCut-0.06, dampCut+0.16, wetField)

	// Dark water-seepage tide ring right at the outer margin of damp patches.
	tideRing := tplscSmoothstep(dampCut-0.09, dampCut-0.01, wetField) *
		(1.0 - tplscSmoothstep(dampCut+0.01, dampCut+0.10, wetField))

	// Active wet seepage streaks (smooth low-roughness glossy runoff paths).
	streakCut := 0.62 - 0.18*wear
	wetStreak := tplscSmoothstep(streakCut, streakCut+0.14, seepStreak*0.7+seepPool*0.3) * dampMask

	// Creeping olive-charcoal mildew/mold blooms inside damp cores.
	moldDetail := tplscTileFBM(u, v, rep*6, rep*6, 4, seed^0x805)
	moldSpore := tplscTileFBM(u, v, rep*16, rep*16, 3, seed^0x806)
	moldRaw := wetField*0.58 + moldDetail*0.30 + moldSpore*0.12
	moldCut := 0.62 - 0.22*wear
	moldMask := tplscSmoothstep(moldCut, moldCut+0.14, moldRaw) * tplscClamp(0.25+0.75*dampMask, 0, 1)

	// Flaking white crystalline lime efflorescence along the drying perimeter of seepage rings.
	efflNoise := tplscTileFBM(u, v, rep*10, rep*10, 4, seed^0x807)
	efflMask := tideRing * tplscSmoothstep(0.44, 0.72, efflNoise) * (0.45 + 0.55*wear)

	// Hairline damp cracks and small flaking chips.
	_, crackEdge := tplscTileVoronoiEdge(wu, wv, rep*3, rep*3, seed^0x808)
	crackW := 0.012 + 0.020*wear
	crackMask := (1.0 - tplscSmoothstep(crackW*0.25, crackW, crackEdge)) * (0.35 + 0.65*dampMask)

	flakeNoise := tplscTileFBM(u, v, rep*4, rep*4, 3, seed^0x809)
	flakeMask := tplscSmoothstep(0.68-0.14*wear, 0.72-0.14*wear, flakeNoise) * dampMask * (1.0 - moldMask*0.5)

	trowel := tplscTileFBM(u, v, rep*2, rep*2, 3, seed^0x80A)
	microGrain := tplscTileFBM(u, v, rep*16, rep*16, 3, seed^0x80B)

	// Cold neglected cellar plaster base palette (muted greenish-gray lime).
	baseDryLight := tplscRGB{0.71, 0.70, 0.64}
	baseDryDark := tplscRGB{0.58, 0.57, 0.51}
	if hasTint {
		baseDryLight = tplscRGB{
			r: tplscClamp(tint.r*1.03, 0, 1),
			g: tplscClamp(tint.g*1.03, 0, 1),
			b: tplscClamp(tint.b*1.03, 0, 1),
		}
		baseDryDark = tplscRGB{tint.r * 0.80, tint.g * 0.80, tint.b * 0.78}
	}

	col := tplscLerpRGB(baseDryDark, baseDryLight, 0.35+0.55*trowel)
	gDelta := (microGrain - 0.5) * 0.05
	col = tplscRGB{
		r: tplscClamp(col.r+gDelta, 0, 1),
		g: tplscClamp(col.g+gDelta, 0, 1),
		b: tplscClamp(col.b+gDelta*0.95, 0, 1),
	}

	// Darken water-soaked plaster and emphasize brown-gray seepage tide rings.
	dampCol := tplscRGB{col.r * 0.56, col.g * 0.57, col.b * 0.51}
	col = tplscLerpRGB(col, dampCol, dampMask*0.78)
	ringCol := tplscRGB{0.31, 0.27, 0.21}
	col = tplscLerpRGB(col, ringCol, tideRing*0.55)

	// Exposed undercoat inside flaked patches.
	undercoatCol := tplscRGB{0.44, 0.42, 0.37}
	col = tplscLerpRGB(col, undercoatCol, flakeMask*0.65)

	// Creeping olive-charcoal mildew/mold blooms.
	moldOlive := tplscRGB{0.20, 0.24, 0.16}
	moldCharcoal := tplscRGB{0.11, 0.13, 0.10}
	moldCol := tplscLerpRGB(moldOlive, moldCharcoal, moldSpore)
	col = tplscLerpRGB(col, moldCol, tplscClamp(moldMask*0.92, 0, 1))

	// Crusty white lime efflorescence crystals.
	efflCol := tplscRGB{0.89, 0.88, 0.84}
	col = tplscLerpRGB(col, efflCol, tplscClamp(efflMask*0.88, 0, 1))

	// Darken crack interiors.
	col = tplscLerpRGB(col, tplscRGB{0.13, 0.13, 0.11}, crackMask*0.90)

	// Heightfield: plaster base, recessed flakes and cracks, raised mineral efflorescence crust.
	hVal := 0.74 + (trowel-0.5)*0.05 + (microGrain-0.5)*0.03
	hVal -= flakeMask * 0.14
	hVal -= crackMask * 0.24
	hVal += efflMask * 0.065
	hVal += moldMask * (moldSpore - 0.4) * 0.025

	// Roughness: dry chalky plaster (~0.86), crusty efflorescence (~0.95), velvety mold (~0.88),
	// and wet low-roughness seepage streaks (~0.24..0.38).
	rough := 0.85 + (microGrain-0.5)*0.07
	rough = tplscLerp(rough, 0.58, dampMask*0.65)
	rough = tplscLerp(rough, 0.26, wetStreak*0.88)
	rough = tplscLerp(rough, 0.89, moldMask*0.80)
	rough = tplscLerp(rough, 0.96, efflMask*0.85)
	rough = tplscLerp(rough, 0.95, crackMask*0.85)

	aoBias := 1.0 - crackMask*0.60 - flakeMask*0.28 - moldMask*0.18
	damaged := dampMask > 0.4 || moldMask > 0.3 || crackMask > 0.25

	return col, hVal, rough, aoBias, damaged
}

// tplscBuildNormalMap computes a seamless tangent-space normal map from a periodic heightfield.
func tplscBuildNormalMap(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*(float64(w)/512.0), 1.5)
	scaleY := max(strength*(float64(h)/512.0), 1.5)
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[y*w+xm]
			hR := heightBuf[y*w+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			// Sobel horizontal and vertical derivatives with toroidal wrap.
			dx := (hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)
			dy := (hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)

			nx := -dx * scaleX
			ny := -dy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := img.PixOffset(x, y)
			img.Pix[off] = tplscToByte(nx*0.5 + 0.5)
			img.Pix[off+1] = tplscToByte(ny*0.5 + 0.5)
			img.Pix[off+2] = tplscToByte(nz*0.5 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

// tplscBuildAOMap computes a seamless ambient occlusion map combining multi-radius height cavity
// occlusion with analytic crevice/cavity bias.
func tplscBuildAOMap(heightBuf, aoBiasBuf []float64, w, h int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r1 := 1
	r2 := min(w, h) / 64
	if r2 < 2 {
		r2 = 2
	}
	r3 := min(w, h) / 24
	if r3 < 4 {
		r3 = 4
	}
	radii := [3]int{r1, r2, r3}
	weights := [3]float64{0.45, 0.35, 0.20}
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]
			occ := 0.0
			for ri, rad := range radii {
				localOcc := 0.0
				for _, d := range offsets {
					sx := ((x+d[0]*rad)%w + w) % w
					sy := ((y+d[1]*rad)%h + h) % h
					diff := heightBuf[sy*w+sx] - hc
					if diff > 0 {
						localOcc += tplscClamp(diff*2.4, 0, 1)
					}
				}
				occ += weights[ri] * (localOcc / float64(len(offsets)))
			}
			ao := tplscClamp((1.0-occ*0.72)*aoBiasBuf[idx], 0.08, 1.0)
			sumAO += ao
			tplscSetGray(img, x, y, ao)
		}
	}
	return img, sumAO / float64(w*h)
}

// tplscSeamlessEdgeDiff computes mean normalized edge-to-edge difference across left/right and
// top/bottom tile boundaries for albedo and height maps.
func tplscSeamlessEdgeDiff(albedo, height *image.NRGBA) float64 {
	w, h := albedo.Bounds().Dx(), albedo.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0.0
	for y := 0; y < h; y++ {
		oL := albedo.PixOffset(0, y)
		oR := albedo.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(albedo.Pix[oL+c])-float64(albedo.Pix[oR+c])) / 255.0
			count++
		}
		hL := height.Pix[height.PixOffset(0, y)]
		hR := height.Pix[height.PixOffset(w-1, y)]
		sum += math.Abs(float64(hL)-float64(hR)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		oT := albedo.PixOffset(x, 0)
		oB := albedo.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(albedo.Pix[oT+c])-float64(albedo.Pix[oB+c])) / 255.0
			count++
		}
		hT := height.Pix[height.PixOffset(x, 0)]
		hB := height.Pix[height.PixOffset(x, h-1)]
		sum += math.Abs(float64(hT)-float64(hB)) / 255.0
		count++
	}
	return sum / count
}

// tplscTileFBM evaluates strictly periodic 2D value-noise FBM over [0, 1)^2.
func tplscTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	amp := 0.5
	norm := 0.0
	sum := 0.0
	curX, curY := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tplscTileValueNoise(u, v, curX, curY, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tplscTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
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

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	v00 := tplscHash01(ix0, iy0, seed)
	v10 := tplscHash01(ix1, iy0, seed)
	v01 := tplscHash01(ix0, iy1, seed)
	v11 := tplscHash01(ix1, iy1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

// tplscTileVoronoiEdge evaluates strictly periodic 2D Voronoi returning cell ID in [0, 1] and
// normalized distance to the nearest Voronoi cell boundary (F2 - F1).
func tplscTileVoronoiEdge(u, v float64, gx, gy int, seed uint64) (cellID, edgeDist float64) {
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
			wx := ((nx % gx) + gx) % gx
			wy := ((ny % gy) + gy) % gy

			jx := 0.14 + 0.72*tplscHash01(wx, wy, seed^0x1111)
			jy := 0.14 + 0.72*tplscHash01(wx, wy, seed^0x2222)

			px := float64(nx) + jx
			py := float64(ny) + jy
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < minD1 {
				minD2 = minD1
				minD1 = d
				bestID = tplscHash01(wx, wy, seed^0x3333)
			} else if d < minD2 {
				minD2 = d
			}
		}
	}

	return bestID, minD2 - minD1
}

func tplscHash01(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tplscWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v >= 1.0 {
		return 0
	}
	return v
}

func tplscSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tplscToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tplscLerp(a, b, t float64) float64 {
	t = tplscClamp(t, 0, 1)
	return a + (b-a)*t
}

func tplscLerpRGB(a, b tplscRGB, t float64) tplscRGB {
	t = tplscClamp(t, 0, 1)
	return tplscRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tplscSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tplscClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tplscClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tplscToByte(v float64) uint8 {
	v = tplscClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tplscRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
