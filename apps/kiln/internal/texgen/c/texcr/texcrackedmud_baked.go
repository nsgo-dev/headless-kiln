package texcr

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
	tmdckDefaultSize   = 512
	tmdckMinSize       = 16
	tmdckMaxSize       = 4096
	tmdckDefaultStyle  = "baked"
	tmdckDefaultRepeat = 4
	tmdckMinRepeat     = 1
	tmdckMaxRepeat     = 32
	tmdckDefaultWear   = 0.35
	tmdckMinWear       = 0.0
	tmdckMaxWear       = 1.0
	tmdckDefaultSeed   = int64(42)
)

var tmdckStyles = []string{"baked", "saltflat", "damp"}

// tmdckVariant is the generator kiln gen tex mudcrack ran before it was merged into crackedmud: these values draw what it drew, with the defaults and ranges it had.
var tmdckVariant = clikit.Variant{Command: &clikit.Command{Define: tmdckDefine, Out: clikit.OutMaps}, Values: tmdckStyles}

type tmdckOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tmdckReport struct {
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
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	CrackFraction    float64 `json:"crackFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmdckResult struct {
	clikit.Result
	tmdckReport
}

type tmdckRGB struct {
	r, g, b float64
}

type tmdckMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tmdckReport
}

type tmdckVoronoiSample struct {
	edgeDist float64
	f1       float64
	cellHash float64
	cellID   uint64
}

func tmdckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tmdckDefaultStyle, "mud-crack material `style` (baked, saltflat, damp)")
	size := clikit.SizeVar(fs, tmdckDefaultSize, tmdckMinSize, tmdckMaxSize)
	fs.IntVar(&repeat, "repeat", tmdckDefaultRepeat, fmt.Sprintf("periodic polygon plate `repeat` count per tile (%d..%d)", tmdckMinRepeat, tmdckMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", tmdckDefaultWear, fmt.Sprintf("desiccation, dust, erosion, and sub-crack `wear` intensity (%g..%g)", tmdckMinWear, tmdckMaxWear))
	fs.Int64Var(&seed, "seed", tmdckDefaultSeed, "deterministic integer `seed` for polygon layout and surface detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex crackedmud takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex crackedmud requires -o <folder or albedo.png>")
		}

		style, err := tmdckParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tmdckCheckIntRange("repeat", repeat, tmdckMinRepeat, tmdckMaxRepeat); err != nil {
			return err
		}
		if err := tmdckCheckFloatRange("wear", wear, tmdckMinWear, tmdckMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tmdckParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tmdckOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tmdckGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tmdckResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcrackedmud"},
			tmdckReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmdckParseStyle(s string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	switch key {
	case "baked", "saltflat", "damp":
		return key, nil
	default:
		return "", fmt.Errorf("expected baked, saltflat, or damp, got %q", s)
	}
}

func tmdckCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmdckCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tmdckParseHexColor(s string) (tmdckRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tmdckRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tmdckRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tmdckRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tmdckGenerateFiles(opts tmdckOptions) (tmdckReport, error) {
	maps, err := tmdckSynthesize(opts)
	if err != nil {
		return tmdckReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tmdckReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughnessPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	outputs := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, out := range outputs {
		if err := tmdckWritePNG(out.path, out.img); err != nil {
			return tmdckReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tmdckWritePNG(path string, img image.Image) error {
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

func tmdckSynthesize(opts tmdckOptions) (*tmdckMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tmdckRGB
	if opts.Tint != "" {
		c, err := tmdckParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	rep := opts.Repeat
	subRep := rep * 2
	warpPeriod := rep * 2
	grainPeriod := rep * 8
	if grainPeriod < 16 {
		grainPeriod = 16
	}
	wear := opts.Wear

	var (
		sumLuma    float64
		sumLumaSq  float64
		sumHeight  float64
		sumRough   float64
		crackCount int
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Periodic domain warp for organic jagged desiccation fractures.
			wx := tmdckFBM(u, v, warpPeriod, 4, seedBase^0x11) - 0.5
			wy := tmdckFBM(u, v, warpPeriod, 4, seedBase^0x22) - 0.5
			fineWx := tmdckFBM(u, v, warpPeriod*3, 3, seedBase^0x33) - 0.5
			fineWy := tmdckFBM(u, v, warpPeriod*3, 3, seedBase^0x44) - 0.5

			var warpAmp, fineAmp float64
			switch opts.Style {
			case "baked":
				warpAmp = (0.24 + 0.14*wear) / float64(rep)
				fineAmp = (0.07 + 0.06*wear) / float64(rep)
			case "saltflat":
				warpAmp = (0.16 + 0.08*wear) / float64(rep)
				fineAmp = (0.04 + 0.04*wear) / float64(rep)
			case "damp":
				warpAmp = (0.20 + 0.10*wear) / float64(rep)
				fineAmp = (0.05 + 0.04*wear) / float64(rep)
			}

			wu := tmdckWrap01(u + wx*warpAmp + fineWx*fineAmp)
			wv := tmdckWrap01(v + wy*warpAmp + fineWy*fineAmp)

			primary := tmdckVoronoiEdge(wu, wv, rep, seedBase^0x101)
			secondary := tmdckVoronoiEdge(wu, wv, subRep, seedBase^0x202)

			macroNoise := tmdckFBM(u, v, rep*2, 4, seedBase^0x303)
			midNoise := tmdckFBM(u, v, rep*4, 4, seedBase^0x404)
			microGrit := tmdckFBM(u, v, grainPeriod, 3, seedBase^0x505)
			plateTone := primary.cellHash

			var (
				col       tmdckRGB
				hVal      float64
				roughVal  float64
				aoBias    float64
				isCracked bool
			)

			switch opts.Style {
			case "baked":
				// Deep jagged desiccation fissures with upward-curling plate edges.
				crackWidth := 0.055 + 0.055*wear + 0.018*(midNoise-0.5)
				if crackWidth < 0.025 {
					crackWidth = 0.025
				}
				crackMask := 1.0 - tmdckSmoothstep(crackWidth*0.28, crackWidth, primary.edgeDist)

				// Secondary fine spiderweb fractures inside plates, stronger with wear.
				subWidth := (0.020 + 0.032*wear) * (0.65 + 0.7*macroNoise)
				subCrack := (1.0 - tmdckSmoothstep(subWidth*0.25, subWidth, secondary.edgeDist)) * (0.25 + 0.65*wear) * (1.0 - crackMask)

				// Upward-curling plate rim right outside the primary fissure.
				curlWidth := 0.17 + 0.08*wear
				curlProfile := math.Exp(-primary.edgeDist / curlWidth)
				curl := curlProfile * (1.0 - crackMask) * (0.75 + 0.25*plateTone)

				// Concave plate dish + per-plate slight elevation shift + clay grit.
				plateBase := 0.56 + 0.08*(plateTone-0.5) + 0.16*curl + 0.06*(macroNoise-0.5) + 0.04*(microGrit-0.5)
				hVal = plateBase*(1.0-crackMask) + (0.05+0.06*midNoise)*crackMask - 0.18*subCrack
				hVal = tmdckClamp(hVal, 0.0, 1.0)

				// Sun-baked clay palette: warm ochre/terracotta plates, bleached dusty curled rims, dark shadowed cracks.
				clayDark := tmdckRGB{0.48, 0.36, 0.25}
				clayMid := tmdckRGB{0.67, 0.53, 0.39}
				clayDust := tmdckRGB{0.79, 0.68, 0.54}
				crackDark := tmdckRGB{0.16, 0.11, 0.08}

				col = tmdckLerpRGB(clayDark, clayMid, tmdckClamp(0.35+0.55*plateTone+0.22*(macroNoise-0.5), 0, 1))
				dustAmt := tmdckClamp(curl*0.48+wear*0.32*midNoise+0.12*(microGrit-0.5), 0, 0.75)
				col = tmdckLerpRGB(col, clayDust, dustAmt)
				col = tmdckLerpRGB(col, crackDark, tmdckClamp(crackMask*0.92+subCrack*0.58, 0, 1))

				roughVal = 0.80 + 0.08*microGrit + 0.06*wear*midNoise + 0.07*crackMask + 0.04*subCrack
				aoBias = 1.0 - 0.72*crackMask - 0.32*subCrack - 0.08*(1.0-curl)*midNoise*wear
				isCracked = crackMask > 0.45 || subCrack > 0.45

			case "saltflat":
				// Raised crystalline alkali salt-pan pressure ridges with powdery crust and ochre crevices.
				ridgeWidth := 0.085 + 0.045*wear
				ridgeGauss := math.Exp(-math.Pow(primary.edgeDist/ridgeWidth, 2.0))
				// Narrow cleft down the very center of the pressure ridge.
				cleftWidth := 0.018 + 0.014*wear
				cleftMask := 1.0 - tmdckSmoothstep(cleftWidth*0.2, cleftWidth, primary.edgeDist)

				// Subtle secondary crust fractures.
				subRidge := math.Exp(-math.Pow(secondary.edgeDist/(0.055+0.025*wear), 2.0)) * (0.25 + 0.35*wear)

				// Flat evaporite polygon interior with raised pressure ridges.
				evapCrust := 0.44 + 0.05*(plateTone-0.5) + 0.05*(macroNoise-0.5) + 0.045*(microGrit-0.5)
				hVal = evapCrust + 0.34*ridgeGauss + 0.09*subRidge - 0.16*cleftMask
				hVal = tmdckClamp(hVal, 0.0, 1.0)

				// Bright alkali white/ivory crust and ridges, warm dusty ochre in clefts and worn hollows.
				saltBright := tmdckRGB{0.93, 0.91, 0.86}
				saltPan := tmdckRGB{0.83, 0.79, 0.72}
				ochreDust := tmdckRGB{0.64, 0.52, 0.37}
				creviceOchre := tmdckRGB{0.47, 0.37, 0.26}

				col = tmdckLerpRGB(saltPan, saltBright, tmdckClamp(0.28+0.68*ridgeGauss+0.20*subRidge+0.12*(plateTone-0.5), 0, 1))
				dustPatch := tmdckClamp((1.0-ridgeGauss)*wear*(0.35+0.55*macroNoise), 0, 0.65)
				col = tmdckLerpRGB(col, ochreDust, dustPatch)
				col = tmdckLerpRGB(col, creviceOchre, tmdckClamp(cleftMask*0.85, 0, 1))

				// Powdery crystalline micro-roughness: slight crystalline facet sheen on fresh salt, dusty matte in ochre crevices.
				crystalSparkle := tmdckHash01(x, y, seedBase^0x777)
				roughVal = 0.64 + 0.16*microGrit - 0.14*ridgeGauss*(0.5+0.5*crystalSparkle) + 0.18*cleftMask + 0.10*dustPatch
				aoBias = 1.0 - 0.42*cleftMask - 0.10*(1.0-ridgeGauss)*wear*midNoise
				isCracked = cleftMask > 0.40 || ridgeGauss > 0.55

			case "damp":
				// Dark drying riverbank silt: shallower moist cracks, glossy wet fissure bottoms, matte drying plate centers.
				crackWidth := 0.070 + 0.050*wear + 0.015*(midNoise-0.5)
				if crackWidth < 0.035 {
					crackWidth = 0.035
				}
				crackMask := 1.0 - tmdckSmoothstep(crackWidth*0.22, crackWidth, primary.edgeDist)
				wetMargin := 1.0 - tmdckSmoothstep(crackWidth*0.65, crackWidth*2.1, primary.edgeDist)

				subWidth := 0.022 + 0.024*wear
				subCrack := (1.0 - tmdckSmoothstep(subWidth*0.25, subWidth, secondary.edgeDist)) * (0.20 + 0.45*wear) * (1.0 - crackMask)

				// Rounded slumped plate edges (soft convex bevel into shallower cracks).
				bevel := tmdckSmoothstep(0.0, crackWidth*1.75, primary.edgeDist)
				plateH := 0.64 + 0.06*(plateTone-0.5) + 0.06*(macroNoise-0.5) + 0.03*(microGrit-0.5)
				crackBottom := 0.28 + 0.05*midNoise
				hVal = crackBottom + (plateH-crackBottom)*bevel - 0.10*subCrack
				hVal = tmdckClamp(hVal, 0.0, 1.0)

				// Dark brown drying riverbank silt with wet dark mud in fissures.
				siltDry := tmdckRGB{0.34, 0.26, 0.19}
				siltMid := tmdckRGB{0.25, 0.19, 0.14}
				siltWet := tmdckRGB{0.11, 0.08, 0.06}

				col = tmdckLerpRGB(siltMid, siltDry, tmdckClamp(0.35+0.45*plateTone+0.25*wear*macroNoise+0.12*(microGrit-0.5), 0, 1))
				col = tmdckLerpRGB(col, siltWet, tmdckClamp(wetMargin*0.55+crackMask*0.80+subCrack*0.45, 0, 1))

				// Matte drying plate centers (~0.70..0.85), glossy low-roughness wet fissure bottoms (~0.12..0.24).
				dryRough := 0.72 + 0.09*microGrit + 0.07*wear*macroNoise
				wetRough := 0.13 + 0.07*midNoise
				wetness := tmdckClamp(crackMask*0.92+wetMargin*0.42+subCrack*0.50, 0, 1)
				roughVal = tmdckLerp(dryRough, wetRough, wetness)

				aoBias = 1.0 - 0.48*crackMask - 0.18*subCrack - 0.06*wetMargin
				isCracked = crackMask > 0.45 || subCrack > 0.45
			}

			if hasTint {
				col = tmdckApplyTint(col, tintColor, opts.Style)
			}

			roughVal = tmdckClamp(roughVal, 0.04, 0.99)
			aoBias = tmdckClamp(aoBias, 0.10, 1.0)

			heightBuf[idx] = hVal
			roughBuf[idx] = roughVal
			aoBiasBuf[idx] = aoBias

			r8 := tmdckToByte(col.r)
			g8 := tmdckToByte(col.g)
			b8 := tmdckToByte(col.b)
			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off+0] = r8
			albedoImg.Pix[off+1] = g8
			albedoImg.Pix[off+2] = b8
			albedoImg.Pix[off+3] = 255

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += roughVal
			if isCracked {
				crackCount++
			}
		}
	}

	normalStrength := 5.2
	aoStrength := 1.8
	switch opts.Style {
	case "saltflat":
		normalStrength = 4.2
		aoStrength = 1.3
	case "damp":
		normalStrength = 3.8
		aoStrength = 1.4
	}

	normalImg := tmdckHeightToNormal(heightBuf, w, h, normalStrength)
	roughImg := tmdckScalarToGray(roughBuf, w, h)
	heightImg := tmdckScalarToGray(heightBuf, w, h)
	aoImg, meanAO := tmdckBuildAO(heightBuf, aoBiasBuf, w, h, aoStrength)

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := sumLumaSq*invN - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}
	seamDiff := tmdckSeamlessEdgeDiff(heightBuf, w, h)

	repStats := tmdckReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tmdckRound4(meanLuma),
		ContrastStdDev:   tmdckRound4(math.Sqrt(variance)),
		MeanHeight:       tmdckRound4(sumHeight * invN),
		MeanRoughness:    tmdckRound4(sumRough * invN),
		MeanAO:           tmdckRound4(meanAO),
		CrackFraction:    tmdckRound4(float64(crackCount) * invN),
		SeamlessEdgeDiff: tmdckRound4(seamDiff),
	}

	if w == h {
		repStats.Size = w
	}

	return &tmdckMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    repStats,
	}, nil
}

// tmdckApplyTint blends the synthesized albedo toward the user-supplied tint
// while preserving relative luminance contrast across plates and fissures.
func tmdckApplyTint(base, tint tmdckRGB, style string) tmdckRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	if tintLuma < 0.04 {
		tintLuma = 0.04
	}
	scale := baseLuma / tintLuma
	tinted := tmdckRGB{
		r: tmdckClamp(tint.r*scale, 0, 1),
		g: tmdckClamp(tint.g*scale, 0, 1),
		b: tmdckClamp(tint.b*scale, 0, 1),
	}
	weight := 0.72
	if style == "saltflat" {
		weight = 0.65
	}
	return tmdckLerpRGB(base, tinted, weight)
}

// tmdckVoronoiEdge computes exact periodic Voronoi Distance-to-Edge on an N x N tile.
func tmdckVoronoiEdge(u, v float64, period int, seed uint64) tmdckVoronoiSample {
	pf := float64(period)
	px := u * pf
	py := v * pf
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	minDistSq := math.MaxFloat64
	var bestDX, bestDY float64
	var bestCX, bestCY int
	var bestCellID uint64

	// Pass 1: locate closest periodic Voronoi feature point.
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tmdckMod(ix+dx, period)
			cy := tmdckMod(iy+dy, period)
			h1, h2, cid := tmdckCellJitter(cx, cy, seed)
			rx := float64(dx) + 0.12 + 0.76*h1 - fx
			ry := float64(dy) + 0.12 + 0.76*h2 - fy
			d2 := rx*rx + ry*ry
			if d2 < minDistSq {
				minDistSq = d2
				bestDX = rx
				bestDY = ry
				bestCX = dx
				bestCY = dy
				bestCellID = cid
			}
		}
	}

	// Pass 2: perpendicular distance to the nearest Voronoi bisector plane.
	minEdge := math.MaxFloat64
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == bestCX && dy == bestCY {
				continue
			}
			cx := tmdckMod(ix+dx, period)
			cy := tmdckMod(iy+dy, period)
			h1, h2, _ := tmdckCellJitter(cx, cy, seed)
			rx := float64(dx) + 0.12 + 0.76*h1 - fx
			ry := float64(dy) + 0.12 + 0.76*h2 - fy

			diffX := rx - bestDX
			diffY := ry - bestDY
			diffLen := math.Hypot(diffX, diffY)
			if diffLen < 1e-9 {
				continue
			}
			midX := 0.5 * (bestDX + rx)
			midY := 0.5 * (bestDY + ry)
			edgeDist := (midX*diffX + midY*diffY) / diffLen
			if edgeDist < minEdge {
				minEdge = edgeDist
			}
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}

	cellHash := float64(tmdckMix64(bestCellID^0xA5A5A5A5)&0xFFFFFF) / float64(0x1000000)
	return tmdckVoronoiSample{
		edgeDist: minEdge,
		f1:       math.Sqrt(minDistSq),
		cellHash: cellHash,
		cellID:   bestCellID,
	}
}

func tmdckCellJitter(cx, cy int, seed uint64) (float64, float64, uint64) {
	cid := tmdckMix64(uint64(cx)*0x9E3779B97F4A7C15 ^ uint64(cy)*0xBF58476D1CE4E5B9 ^ seed)
	h1 := float64(cid&0xFFFFFF) / float64(0x1000000)
	h2 := float64((cid>>24)&0xFFFFFF) / float64(0x1000000)
	return h1, h2, cid
}

func tmdckFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	p := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * tmdckValueNoise(u, v, p, seed+uint64(o)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tmdckValueNoise(u, v float64, period int, seed uint64) float64 {
	pf := float64(period)
	px := u * pf
	py := v * pf
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	fx := px - float64(x0)
	fy := py - float64(y0)
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	ix0 := tmdckMod(x0, period)
	iy0 := tmdckMod(y0, period)
	ix1 := tmdckMod(x0+1, period)
	iy1 := tmdckMod(y0+1, period)

	v00 := tmdckHash01(ix0, iy0, seed)
	v10 := tmdckHash01(ix1, iy0, seed)
	v01 := tmdckHash01(ix0, iy1, seed)
	v11 := tmdckHash01(ix1, iy1, seed)

	nx0 := tmdckLerp(v00, v10, sx)
	nx1 := tmdckLerp(v01, v11, sx)
	return tmdckLerp(nx0, nx1, sy)
}

func tmdckHeightToNormal(h []float64, width, height int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*float64(width)/256.0, 0.5)
	scaleY := max(strength*float64(height)/256.0, 0.5)

	at := func(x, y int) float64 {
		wx := tmdckMod(x, width)
		wy := tmdckMod(y, height)
		return h[wy*width+wx]
	}

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			tl := at(x-1, y-1)
			t := at(x, y-1)
			tr := at(x+1, y-1)
			l := at(x-1, y)
			r := at(x+1, y)
			bl := at(x-1, y+1)
			b := at(x, y+1)
			br := at(x+1, y+1)

			dx := (tr + 2*r + br) - (tl + 2*l + bl)
			dy := (bl + 2*b + br) - (tl + 2*t + tr)

			nx := -dx * scaleX * 0.25
			ny := -dy * scaleY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := img.PixOffset(x, y)
			img.Pix[off+0] = tmdckToByte(nx*0.5 + 0.5)
			img.Pix[off+1] = tmdckToByte(ny*0.5 + 0.5)
			img.Pix[off+2] = tmdckToByte(nz*0.5 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func tmdckBuildAO(h, bias []float64, width, height int, strength float64) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	radii := []int{1, 2, 4}
	var sumAO float64

	at := func(x, y int) float64 {
		wx := tmdckMod(x, width)
		wy := tmdckMod(y, height)
		return h[wy*width+wx]
	}

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := y*width + x
			center := h[idx]
			var occ float64
			for _, rad := range radii {
				avg := 0.25 * (at(x-rad, y) + at(x+rad, y) + at(x, y-rad) + at(x, y+rad))
				if avg > center {
					occ += (avg - center)
				}
			}
			geomAO := tmdckClamp(1.0-occ*strength, 0.25, 1.0)
			ao := tmdckClamp(geomAO*bias[idx], 0.05, 1.0)
			sumAO += ao
			b := tmdckToByte(ao)
			off := img.PixOffset(x, y)
			img.Pix[off+0] = b
			img.Pix[off+1] = b
			img.Pix[off+2] = b
			img.Pix[off+3] = 255
		}
	}
	return img, sumAO / float64(width*height)
}

func tmdckScalarToGray(buf []float64, width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			b := tmdckToByte(buf[y*width+x])
			off := img.PixOffset(x, y)
			img.Pix[off+0] = b
			img.Pix[off+1] = b
			img.Pix[off+2] = b
			img.Pix[off+3] = 255
		}
	}
	return img
}

func tmdckSeamlessEdgeDiff(h []float64, width, height int) float64 {
	var sum float64
	for y := 0; y < height; y++ {
		sum += math.Abs(h[y*width] - h[y*width+(width-1)])
	}
	for x := 0; x < width; x++ {
		sum += math.Abs(h[x] - h[(height-1)*width+x])
	}
	return sum / float64(width+height)
}

func tmdckMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func tmdckHash01(x, y int, seed uint64) float64 {
	h := tmdckMix64(uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed)
	return float64(h&0xFFFFFF) / float64(0x1000000)
}

func tmdckMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmdckWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1
	}
	return v
}

func tmdckLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmdckLerpRGB(a, b tmdckRGB, t float64) tmdckRGB {
	return tmdckRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmdckSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmdckClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func tmdckClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmdckToByte(v float64) uint8 {
	v = tmdckClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tmdckRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
