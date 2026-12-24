package texbi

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

var TexbirchCommand = &clikit.Command{
	Name:    "texbirch",
	Summary: "Synthesize seamless procedural peeling paper birch, silver birch, and mossy boreal birch bark PBR textures",
	Define:  tbrchDefine,
}

const (
	tbrchDefaultStyle  = "paper"
	tbrchDefaultSize   = 512
	tbrchMinSize       = 32
	tbrchMaxSize       = 2048
	tbrchDefaultRepeat = 2
	tbrchMinRepeat     = 1
	tbrchMaxRepeat     = 8
	tbrchDefaultTint   = "natural"
	tbrchDefaultWear   = 0.45
	tbrchDefaultSeed   = int64(42)
)

var tbrchStyleList = []string{"paper", "silver", "mossy"}
var tbrchTintList = []string{"natural", "warm", "cool", "aged"}

type tbrchResult struct {
	clikit.Result
	tbrchReport
}

type tbrchReport struct {
	Output           string  `json:"output"`
	OutAlbedo        string  `json:"outAlbedo"`
	OutNormal        string  `json:"outNormal"`
	OutRoughness     string  `json:"outRoughness"`
	OutAO            string  `json:"outAO"`
	OutHeight        string  `json:"outHeight"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	PeelCoverage     float64 `json:"peelCoverage"`
	MossCoverage     float64 `json:"mossCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrchOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrchOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tbrchRGB struct {
	r, g, b float64
}

type tbrchMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
}

type tbrchStyleSpec struct {
	name            string
	defaultWear     float64
	barkLight       tbrchRGB
	barkMid         tbrchRGB
	barkBand        tbrchRGB
	innerLight      tbrchRGB
	innerDark       tbrchRGB
	lenticelCol     tbrchRGB
	fissureDark     tbrchRGB
	fissureEdge     tbrchRGB
	mossDark        tbrchRGB
	mossMid         tbrchRGB
	lichenCol       tbrchRGB
	barkRoughMin    float64
	barkRoughMax    float64
	innerRough      float64
	fissureRough    float64
	mossRough       float64
	peelStrength    float64
	fissureStrength float64
	mossStrength    float64
	lenticelDensity float64
	knotStrength    float64
	normalStrength  float64
	creviceDarken   float64
}

func tbrchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&style, "style", tbrchDefaultStyle, "birch bark `style` ("+strings.Join(tbrchStyleList, ", ")+")")
	size := clikit.SizeVar(fs, tbrchDefaultSize, tbrchMinSize, tbrchMaxSize)
	fs.IntVar(&repeat, "repeat", tbrchDefaultRepeat, fmt.Sprintf("periodic bark pattern `repeat` count per tile (%d..%d)", tbrchMinRepeat, tbrchMaxRepeat))
	fs.StringVar(&tint, "tint", tbrchDefaultTint, "bark color `tint` ("+strings.Join(tbrchTintList, ", ")+")")
	fs.Float64Var(&wear, "wear", tbrchDefaultWear, "peeling, fissure, and weathering `wear` intensity (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tbrchDefaultSeed, "deterministic integer `seed` for bark features and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex birch takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex birch requires -o <path>")
		}

		spec, err := tbrchLookupStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tintKey, err := tbrchValidateTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tbrchCheckIntRange("repeat", repeat, tbrchMinRepeat, tbrchMaxRepeat); err != nil {
			return err
		}
		if err := tbrchCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		effectiveWear := wear
		if !wearExplicit {
			effectiveWear = spec.defaultWear
		}

		opts := tbrchOptions{
			Style:  spec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintKey,
			Wear:   effectiveWear,
			Seed:   seed,
		}

		paths := tbrchResolveOutputPaths(out)
		maps, report := tbrchGenerate(opts, spec)
		report.Output = paths.Albedo
		report.OutAlbedo = paths.Albedo
		report.OutNormal = paths.Normal
		report.OutRoughness = paths.Roughness
		report.OutAO = paths.AO
		report.OutHeight = paths.Height

		if err := tbrchWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tbrchWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tbrchWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tbrchWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tbrchWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		doc := tbrchResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbirch"},
			tbrchReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, peel=%.3f, moss=%.3f, seam=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.PeelCoverage, report.MossCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrchCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbrchCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbrchLookupStyle(name string) (tbrchStyleSpec, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	switch key {
	case "paper":
		return tbrchStyleSpec{
			name:            "paper",
			defaultWear:     0.48,
			barkLight:       tbrchRGB{0.92, 0.90, 0.86}, // chalk-white paper birch
			barkMid:         tbrchRGB{0.82, 0.79, 0.74}, // warm ivory-cream strata
			barkBand:        tbrchRGB{0.73, 0.67, 0.60}, // subtle tan-gray papery band
			innerLight:      tbrchRGB{0.64, 0.36, 0.19}, // warm cinnamon-amber inner bark
			innerDark:       tbrchRGB{0.39, 0.19, 0.10}, // deep russet under-cortex
			lenticelCol:     tbrchRGB{0.15, 0.12, 0.11}, // dark charcoal horizontal dashes
			fissureDark:     tbrchRGB{0.12, 0.11, 0.10}, // basal dark cracks
			fissureEdge:     tbrchRGB{0.34, 0.29, 0.25}, // weathered crack rim
			mossDark:        tbrchRGB{0.19, 0.26, 0.11},
			mossMid:         tbrchRGB{0.31, 0.38, 0.16},
			lichenCol:       tbrchRGB{0.54, 0.58, 0.44},
			barkRoughMin:    0.58,
			barkRoughMax:    0.76,
			innerRough:      0.74,
			fissureRough:    0.92,
			mossRough:       0.94,
			peelStrength:    0.95,
			fissureStrength: 0.18,
			mossStrength:    0.04,
			lenticelDensity: 1.00,
			knotStrength:    0.45,
			normalStrength:  3.0,
			creviceDarken:   0.54,
		}, nil
	case "silver":
		return tbrchStyleSpec{
			name:            "silver",
			defaultWear:     0.58,
			barkLight:       tbrchRGB{0.89, 0.90, 0.91}, // luminous silver-white upper plates
			barkMid:         tbrchRGB{0.76, 0.77, 0.78}, // cool pewter-white plate body
			barkBand:        tbrchRGB{0.62, 0.63, 0.64}, // weathered ash-gray band
			innerLight:      tbrchRGB{0.44, 0.33, 0.25}, // muted tan-brown sub-bark
			innerDark:       tbrchRGB{0.25, 0.19, 0.15}, // shadowed umber bark
			lenticelCol:     tbrchRGB{0.16, 0.16, 0.17}, // charcoal lenticel marks
			fissureDark:     tbrchRGB{0.10, 0.10, 0.11}, // deep rugged dark-gray diamond fissures
			fissureEdge:     tbrchRGB{0.27, 0.27, 0.28}, // rough slate fissure walls
			mossDark:        tbrchRGB{0.20, 0.27, 0.14},
			mossMid:         tbrchRGB{0.34, 0.40, 0.22},
			lichenCol:       tbrchRGB{0.56, 0.61, 0.50},
			barkRoughMin:    0.54,
			barkRoughMax:    0.74,
			innerRough:      0.82,
			fissureRough:    0.95,
			mossRough:       0.93,
			peelStrength:    0.26,
			fissureStrength: 1.00,
			mossStrength:    0.08,
			lenticelDensity: 0.85,
			knotStrength:    0.72,
			normalStrength:  4.0,
			creviceDarken:   0.64,
		}, nil
	case "mossy":
		return tbrchStyleSpec{
			name:            "mossy",
			defaultWear:     0.55,
			barkLight:       tbrchRGB{0.84, 0.83, 0.77}, // damp ivory boreal birch bark
			barkMid:         tbrchRGB{0.71, 0.70, 0.63}, // muted lichen-stained ivory
			barkBand:        tbrchRGB{0.58, 0.56, 0.48}, // weathered woodland band
			innerLight:      tbrchRGB{0.52, 0.32, 0.18}, // damp cinnamon inner bark
			innerDark:       tbrchRGB{0.30, 0.17, 0.10}, // dark wet cortex
			lenticelCol:     tbrchRGB{0.12, 0.11, 0.09}, // dark damp lenticel slits
			fissureDark:     tbrchRGB{0.11, 0.11, 0.09}, // dark bark crevices
			fissureEdge:     tbrchRGB{0.27, 0.26, 0.20}, // damp crevice lip
			mossDark:        tbrchRGB{0.15, 0.24, 0.09}, // deep woodland moss base
			mossMid:         tbrchRGB{0.28, 0.39, 0.14}, // velvety olive-green moss
			lichenCol:       tbrchRGB{0.50, 0.57, 0.36}, // pale boreal foliose lichen
			barkRoughMin:    0.66,
			barkRoughMax:    0.84,
			innerRough:      0.80,
			fissureRough:    0.94,
			mossRough:       0.95,
			peelStrength:    0.64,
			fissureStrength: 0.42,
			mossStrength:    0.95,
			lenticelDensity: 0.90,
			knotStrength:    0.85,
			normalStrength:  3.5,
			creviceDarken:   0.58,
		}, nil
	default:
		return tbrchStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", name, strings.Join(tbrchStyleList, ", "))
	}
}

func tbrchValidateTint(name string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, valid := range tbrchTintList {
		if key == valid {
			return key, nil
		}
	}
	return "", fmt.Errorf("unknown tint %q (want one of: %s)", name, strings.Join(tbrchTintList, ", "))
}

func tbrchApplyTint(c tbrchRGB, tint string) tbrchRGB {
	switch tint {
	case "warm":
		return tbrchRGB{
			r: tbrchClamp01(c.r * 1.06),
			g: tbrchClamp01(c.g * 1.01),
			b: tbrchClamp01(c.b * 0.91),
		}
	case "cool":
		return tbrchRGB{
			r: tbrchClamp01(c.r * 0.94),
			g: tbrchClamp01(c.g * 0.98),
			b: tbrchClamp01(c.b * 1.07),
		}
	case "aged":
		return tbrchRGB{
			r: tbrchClamp01(c.r*0.95 + 0.03),
			g: tbrchClamp01(c.g*0.90 + 0.015),
			b: tbrchClamp01(c.b * 0.78),
		}
	default: // natural
		return c
	}
}

func tbrchResolveOutputPaths(out string) tbrchOutputPaths {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return tbrchOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}
	}
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, "\\") {
		return tbrchOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	if st, err := os.Stat(out); err == nil && st.IsDir() {
		return tbrchOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	return tbrchOutputPaths{
		Albedo:    out + "_albedo.png",
		Normal:    out + "_normal.png",
		Roughness: out + "_roughness.png",
		AO:        out + "_ao.png",
		Height:    out + "_height.png",
	}
}

func tbrchGenerate(opts tbrchOptions, spec tbrchStyleSpec) (tbrchMaps, tbrchReport) {
	w, h := opts.Width, opts.Height
	total := w * h
	rep := opts.Repeat
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	seedBase := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9
	sWarp := seedBase ^ 0x1337c0de55aa1122
	sBand := seedBase ^ 0x243f6a8885a308d3
	sGrain := seedBase ^ 0x3c6ef372fe94f82b
	sLent := seedBase ^ 0x517cc1b727220a95
	sPeel := seedBase ^ 0x6a09e667f3bcc908
	sFiss := seedBase ^ 0x94d049bb133111eb
	sKnot := seedBase ^ 0xa0761d6478bd642f
	sMoss := seedBase ^ 0xbb67ae8584caa73b

	albR := make([]float64, total)
	albG := make([]float64, total)
	albB := make([]float64, total)
	hBuf := make([]float64, total)
	rBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	var peelSum, mossSum float64

	// Periodic feature grid frequencies scaled by integer repeat so wrapping is exact.
	lentCellsU := 4 * rep
	lentCellsV := 12 * rep
	knotCellsU := 2 * rep
	knotCellsV := 3 * rep
	fissCellsU := 5 * rep
	fissCellsV := 3 * rep

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := row + x

			// 1. Domain warp for organic circumferential bark flow (periodic in [0,1)^2).
			warpU := (tbrchPeriodicFBM(u, v, 3*rep, 3*rep, 3, sWarp) - 0.5) * 0.055
			warpV := (tbrchPeriodicFBM(u, v, 2*rep, 4*rep, 3, sWarp^0x7777) - 0.5) * 0.032
			wu := tbrchWrap01(u + warpU)
			wv := tbrchWrap01(v + warpV)

			// 2. Base papery white birch bark: horizontal circumferential strata + micro-grain.
			bandNoise := tbrchPeriodicFBM(wu, wv, 2*rep, 8*rep, 4, sBand)
			broadTone := tbrchPeriodicFBM(u, v, 2*rep, 3*rep, 3, sBand^0x4444)
			fineGrain := tbrchPeriodicFBM(wu, wv, 6*rep, 18*rep, 3, sGrain)
			microPaper := tbrchPeriodicFBM(u, v, 12*rep, 28*rep, 2, sGrain^0x9999)

			col := tbrchMixRGB(spec.barkMid, spec.barkLight, tbrchSmoothstep(0.28, 0.76, bandNoise))
			bandStripe := tbrchSmoothstep(0.58, 0.85, tbrchPeriodicFBM(wu, wv, 1*rep, 16*rep, 3, sBand^0x2222))
			col = tbrchMixRGB(col, spec.barkBand, bandStripe*0.42)
			col = tbrchScaleRGB(col, 0.91+0.14*broadTone+0.07*(fineGrain-0.5))

			height := 0.62 + 0.06*(bandNoise-0.5) + 0.04*(fineGrain-0.5) + 0.02*(microPaper-0.5)
			rough := tbrchLerp(spec.barkRoughMin, spec.barkRoughMax, 0.55*fineGrain+0.45*(1.0-bandNoise))
			ao := 0.94 + 0.06*broadTone

			// 3. Characteristic horizontal lenticel dashes (dark breathing pores wrapped on periodic grid).
			lentMask, lentDepth := tbrchSampleLenticels(wu, wv, lentCellsU, lentCellsV, spec.lenticelDensity, sLent)
			if lentMask > 0.001 {
				lentTint := tbrchMixRGB(spec.lenticelCol, spec.barkBand, 0.18*(1.0-lentDepth))
				col = tbrchMixRGB(col, lentTint, lentMask*0.92)
				height -= lentMask * (0.045 + 0.035*lentDepth)
				rough = tbrchLerp(rough, 0.89, lentMask*0.75)
				ao *= 1.0 - lentMask*0.26
			}

			// 4. Dark branch knot / chevron eye scars.
			knotMask, knotRim, knotDepth := tbrchSampleKnots(u, v, knotCellsU, knotCellsV, spec.knotStrength*(0.55+0.60*opts.Wear), sKnot)
			if knotMask > 0.001 || knotRim > 0.001 {
				knotCol := tbrchMixRGB(spec.fissureDark, spec.fissureEdge, 0.30*(1.0-knotDepth))
				col = tbrchMixRGB(col, knotCol, tbrchClamp01(knotMask*0.92+knotRim*0.45))
				height += knotRim*0.075 - knotMask*0.14*knotDepth
				rough = tbrchLerp(rough, 0.93, tbrchClamp01(knotMask*0.85+knotRim*0.4))
				ao *= 1.0 - knotMask*0.44 - knotRim*0.10
			}

			// 5. Curled peeling outer strips revealing warm cinnamon-amber inner bark & crisp peel-edge AO.
			peelAmt := spec.peelStrength * (0.20 + 0.95*opts.Wear)
			peelExposed := 0.0
			if peelAmt > 0.01 {
				peelField := tbrchPeriodicFBM(wu, wv, 2*rep, 5*rep, 4, sPeel)
				peelDetail := tbrchPeriodicFBM(wu, wv, 4*rep, 14*rep, 3, sPeel^0x5555)
				peelSignal := peelField*0.76 + peelDetail*0.24
				// Higher peelAmt lowers the threshold so more horizontal strips peel open.
				thresh := 0.77 - 0.34*tbrchClamp01(peelAmt)
				peelExposed = tbrchSmoothstep(thresh-0.032, thresh+0.032, peelSignal)

				// Narrow curled lip right outside the peel boundary (bark curling outward).
				curlLip := tbrchBell(peelSignal, thresh-0.032, 0.032) * (1.0 - peelExposed) * tbrchClamp01(peelAmt)
				// Crisp shadow cast by the overhanging curled lip onto the recessed inner bark.
				edgeShadow := tbrchBell(peelSignal, thresh+0.030, 0.042) * peelExposed

				if curlLip > 0.001 {
					lipCol := tbrchMixRGB(spec.barkLight, spec.innerLight, 0.22)
					col = tbrchMixRGB(col, lipCol, curlLip*0.65)
					height += curlLip * 0.14
					rough = tbrchLerp(rough, 0.72, curlLip*0.5)
				}
				if peelExposed > 0.001 {
					innerFibers := tbrchPeriodicFBM(wu, wv, 4*rep, 32*rep, 3, sPeel^0xaaaa)
					innerCol := tbrchMixRGB(spec.innerDark, spec.innerLight, 0.25+0.75*innerFibers)
					// Inner bark also has fainter horizontal lenticel streaks.
					innerStreak := tbrchSmoothstep(0.65, 0.88, tbrchPeriodicFBM(wu, wv, 3*rep, 24*rep, 2, sPeel^0xcccc))
					innerCol = tbrchMixRGB(innerCol, spec.innerDark, innerStreak*0.45)
					// Darken immediately under the overhanging curled bark lip.
					innerCol = tbrchScaleRGB(innerCol, 1.0-edgeShadow*0.36)

					col = tbrchMixRGB(col, innerCol, peelExposed)
					height = tbrchLerp(height, 0.34+0.05*(innerFibers-0.5), peelExposed)
					rough = tbrchLerp(rough, spec.innerRough+0.08*(1.0-innerFibers), peelExposed)
					ao *= 1.0 - peelExposed*0.18 - edgeShadow*0.46
				}
			}

			// 6. Deep rugged dark-gray diamond fissures (signature of mature silver birch).
			fissAmt := spec.fissureStrength * (0.25 + 0.90*opts.Wear)
			fissureMask := 0.0
			if fissAmt > 0.01 {
				// Macro patch mask so fissures cluster realistically while leaving bright white upper plates.
				macroPatch := tbrchPeriodicFBM(u, v, 2*rep, 2*rep, 3, sFiss^0x1111)
				patchGate := tbrchSmoothstep(0.56-0.36*tbrchClamp01(fissAmt), 0.78-0.25*tbrchClamp01(fissAmt), macroPatch)

				// Vertically elongated Worley diamond cells + domain warp for craggy diamond bark plates.
				fwU := tbrchWrap01(u + (tbrchPeriodicFBM(u, v, 4*rep, 4*rep, 3, sFiss^0x2222)-0.5)*0.08)
				fwV := tbrchWrap01(v + (tbrchPeriodicFBM(u, v, 4*rep, 4*rep, 3, sFiss^0x3333)-0.5)*0.06)
				edgeDist := tbrchPeriodicWorleyEdge(fwU, fwV, fissCellsU, fissCellsV, sFiss)

				// Craggy internal rock-like roughness inside fissures.
				crag := 1.0 - math.Abs(2.0*tbrchPeriodicFBM(u, v, 10*rep, 14*rep, 4, sFiss^0x6666)-1.0)
				crackWidth := 0.14 + 0.16*tbrchClamp01(fissAmt)*patchGate
				crack := (1.0 - tbrchSmoothstep(0.02, crackWidth, edgeDist)) * (0.35 + 0.65*patchGate)
				// Also deepen whole rugged bark islands in heavy silver-birch wear zones.
				ruggedIsland := tbrchSmoothstep(0.55, 0.85, patchGate*fissAmt) * (0.55 + 0.45*(1.0-tbrchSmoothstep(0.0, 0.35, edgeDist)))
				fissureMask = tbrchClamp01(math.Max(crack, ruggedIsland*0.85))

				if fissureMask > 0.001 {
					fissCol := tbrchMixRGB(spec.fissureDark, spec.fissureEdge, crag*0.62)
					col = tbrchMixRGB(col, fissCol, fissureMask)
					fissHeight := 0.14 + 0.16*crag*(1.0-crack*0.65)
					height = tbrchLerp(height, fissHeight, fissureMask)
					rough = tbrchLerp(rough, spec.fissureRough-0.06*crag, fissureMask)
					ao *= 1.0 - fissureMask*(0.38+0.32*crack)
				}
			}

			// 7. Velvety olive-green lichen & woodland moss patches (signature of mossy boreal birch).
			mossAmt := spec.mossStrength * (0.35 + 0.80*opts.Wear)
			mossMask := 0.0
			if mossAmt > 0.02 {
				mossMacro := tbrchPeriodicFBM(u, v, 2*rep, 2*rep, 4, sMoss)
				mossTuft := tbrchPeriodicFBM(u, v, 14*rep, 14*rep, 3, sMoss^0x8888)
				mossFine := tbrchPeriodicFBM(u, v, 28*rep, 28*rep, 2, sMoss^0x4444)

				// Moss thrives in damp patches and crevices (peel edges, fissures, knots).
				creviceAffinity := (peelExposed*0.18 + fissureMask*0.24 + knotMask*0.20)
				mossField := mossMacro*0.68 + mossTuft*0.32 + creviceAffinity
				mThresh := 0.80 - 0.42*tbrchClamp01(mossAmt)
				mossMask = tbrchSmoothstep(mThresh-0.05, mThresh+0.07, mossField)

				if mossMask > 0.001 {
					// Blend deep moss base, velvety olive midtones, and pale lichen highlights.
					mossCol := tbrchMixRGB(spec.mossDark, spec.mossMid, tbrchSmoothstep(0.25, 0.78, mossTuft))
					lichenSpot := tbrchSmoothstep(0.62, 0.86, tbrchPeriodicFBM(u, v, 6*rep, 6*rep, 3, sMoss^0xdddd))
					mossCol = tbrchMixRGB(mossCol, spec.lichenCol, lichenSpot*0.58)
					mossCol = tbrchScaleRGB(mossCol, 0.86+0.26*mossFine)

					col = tbrchMixRGB(col, mossCol, mossMask*0.94)
					// Moss sits slightly raised and cushiony above the bark surface.
					height += mossMask * (0.065 + 0.075*mossTuft + 0.03*mossFine)
					rough = tbrchLerp(rough, spec.mossRough, mossMask*0.92)
					ao *= 1.0 - mossMask*0.14*(1.0-mossTuft)
				}
			}

			// Apply tint transform.
			col = tbrchApplyTint(col, opts.Tint)

			albR[idx] = tbrchClamp01(col.r)
			albG[idx] = tbrchClamp01(col.g)
			albB[idx] = tbrchClamp01(col.b)
			hBuf[idx] = height
			rBuf[idx] = tbrchClamp(rough, 0.15, 0.99)
			aoBuf[idx] = tbrchClamp(ao, 0.15, 1.0)

			if peelExposed > 0.5 {
				peelSum++
			}
			if mossMask > 0.5 {
				mossSum++
			}
		}
	}

	// Normalize height buffer into [0, 1].
	minH, maxH := hBuf[0], hBuf[0]
	for _, hv := range hBuf {
		if hv < minH {
			minH = hv
		}
		if hv > maxH {
			maxH = hv
		}
	}
	hSpan := maxH - minH
	if hSpan < 1e-6 {
		hSpan = 1
	}
	for i := range hBuf {
		hBuf[i] = tbrchClamp01((hBuf[i] - minH) / hSpan)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	// Resolution-normalized Sobel normal strength.
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	normScaleX := max(spec.normalStrength*(float64(w)/256.0), 1.4)
	normScaleY := max(spec.normalStrength*(float64(h)/256.0), 1.4)

	var sumLuma, sumRough float64
	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w
			idx := row + x

			// Periodic 3x3 Sobel gradient for strictly seamless tangent-space normals.
			tl := hBuf[ym1*w+xm1]
			tc := hBuf[ym1*w+x]
			tr := hBuf[ym1*w+xp1]
			ml := hBuf[row+xm1]
			mr := hBuf[row+xp1]
			bl := hBuf[yp1*w+xm1]
			bc := hBuf[yp1*w+x]
			br := hBuf[yp1*w+xp1]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * normScaleX * 0.25
			ny := -dy * normScaleY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Local height-cavity AO combined with analytical peel/fissure AO.
			avgNbr := (hBuf[ym1*w+x] + hBuf[yp1*w+x] + hBuf[row+xm1] + hBuf[row+xp1] +
				hBuf[ym2*w+x] + hBuf[yp2*w+x] + hBuf[row+xm2] + hBuf[row+xp2]) * 0.125
			cavity := tbrchClamp01(1.0 - math.Max(0, avgNbr-hBuf[idx])*3.4)
			finalAO := tbrchClamp01(aoBuf[idx] * (0.68 + 0.32*cavity))

			// Subtle crevice darkening on albedo for tactile depth.
			aoAlbedo := 1.0 - (1.0-finalAO)*spec.creviceDarken*0.32
			r := tbrchClamp01(albR[idx] * aoAlbedo)
			g := tbrchClamp01(albG[idx] * aoAlbedo)
			b := tbrchClamp01(albB[idx] * aoAlbedo)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrchFloatToByte(r),
				G: tbrchFloatToByte(g),
				B: tbrchFloatToByte(b),
				A: 255,
			})
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrchFloatToByte(nx*0.5 + 0.5),
				G: tbrchFloatToByte(ny*0.5 + 0.5),
				B: tbrchFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})
			rVal := tbrchClamp01(rBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tbrchFloatToByte(rVal)})
			aoImg.SetGray(x, y, color.Gray{Y: tbrchFloatToByte(finalAO)})
			heightImg.SetGray(x, y, color.Gray{Y: tbrchFloatToByte(hBuf[idx])})

			sumLuma += 0.2126*r + 0.7152*g + 0.0722*b
			sumRough += rVal
		}
	}

	invTotal := 1.0 / float64(total)
	report := tbrchReport{
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		PeelCoverage:     peelSum * invTotal,
		MossCoverage:     mossSum * invTotal,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tbrchMeasureSeamDiff(albedoImg),
	}
	if w == h {
		report.Size = w
	}

	return tbrchMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
	}, report
}

// tbrchSampleLenticels evaluates horizontal dark birch lenticel dashes on a periodic cell grid.
func tbrchSampleLenticels(u, v float64, cellsU, cellsV int, density float64, seed uint64) (mask, depth float64) {
	cuF := float64(cellsU)
	cvF := float64(cellsV)
	gx := u * cuF
	gy := v * cvF
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		py := tbrchMod(iy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			px := tbrchMod(ix, cellsU)

			h0 := tbrchHash2(px, py, seed)
			if h0 > 0.72*density {
				continue
			}
			h1 := tbrchHash2(px, py, seed^0x11111)
			h2 := tbrchHash2(px, py, seed^0x22222)
			h3 := tbrchHash2(px, py, seed^0x33333)
			h4 := tbrchHash2(px, py, seed^0x44444)
			h5 := tbrchHash2(px, py, seed^0x55555)

			// Center inside cell (ix, iy) in grid coordinates.
			cx := float64(ix) + 0.15 + 0.70*h1
			cy := float64(iy) + 0.18 + 0.64*h2

			ddx := gx - cx
			ddy := gy - cy

			// Slight natural arch/tilt along the dash.
			tilt := (h5 - 0.5) * 0.14
			ddy += ddx * tilt

			// Elongated horizontal dash with tapered ends.
			halfW := 0.22 + 0.46*h3
			halfH := 0.065 + 0.090*h4
			nx := ddx / halfW
			ny := ddy / halfH

			// Taper thickness smoothly toward the horizontal tips.
			taper := tbrchClamp01(1.0 - nx*nx)
			if taper <= 0 {
				continue
			}
			dist := math.Abs(ny) / math.Sqrt(taper+1e-4)
			m := (1.0 - tbrchSmoothstep(0.55, 1.05, dist)) * taper
			if m > mask {
				mask = m
				depth = 0.45 + 0.55*h4
			}
		}
	}
	return mask, depth
}

// tbrchSampleKnots evaluates periodic dark branch scars / chevron eyes on the birch trunk.
func tbrchSampleKnots(u, v float64, cellsU, cellsV int, strength float64, seed uint64) (mask, rim, depth float64) {
	if strength <= 0.01 {
		return 0, 0, 0
	}
	cuF := float64(cellsU)
	cvF := float64(cellsV)
	gx := u * cuF
	gy := v * cvF
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		py := tbrchMod(iy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			px := tbrchMod(ix, cellsU)

			h0 := tbrchHash2(px, py, seed)
			if h0 > 0.48*tbrchClamp01(strength) {
				continue
			}
			h1 := tbrchHash2(px, py, seed^0xabc1)
			h2 := tbrchHash2(px, py, seed^0xdef2)
			h3 := tbrchHash2(px, py, seed^0x1357)
			h4 := tbrchHash2(px, py, seed^0x2468)

			cx := float64(ix) + 0.22 + 0.56*h1
			cy := float64(iy) + 0.22 + 0.56*h2

			ddx := gx - cx
			ddy := gy - cy

			// Birch branch scar silhouette: horizontally elongated almond / chevron eye.
			rx := 0.16 + 0.14*h3
			ry := 0.09 + 0.08*h4
			// Downward chevron droop at the outer wings.
			wingDroop := 0.22 * (ddx * ddx) / (rx*rx + 1e-4)
			nx := ddx / rx
			ny := (ddy + wingDroop*ry) / ry

			r := math.Hypot(nx, ny)
			if r > 1.75 {
				continue
			}
			core := 1.0 - tbrchSmoothstep(0.45, 1.05, r)
			ring := tbrchBell(r, 1.12, 0.36)
			if core > mask {
				mask = core
				depth = 0.5 + 0.5*h3
			}
			if ring > rim {
				rim = ring
			}
		}
	}
	return mask, rim, depth
}

// tbrchPeriodicWorleyEdge returns the F2 - F1 Voronoi edge distance on a periodic grid.
func tbrchPeriodicWorleyEdge(u, v float64, cellsU, cellsV int, seed uint64) float64 {
	gx := u * float64(cellsU)
	gy := v * float64(cellsV)
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	d1 := 1e9
	d2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		py := tbrchMod(iy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			px := tbrchMod(ix, cellsU)

			jx := 0.12 + 0.76*tbrchHash2(px, py, seed)
			jy := 0.12 + 0.76*tbrchHash2(px, py, seed^0x9e3779b9)

			fx := float64(ix) + jx - gx
			fy := float64(iy) + jy - gy
			d := math.Hypot(fx, fy)
			if d < d1 {
				d2 = d1
				d1 = d
			} else if d < d2 {
				d2 = d
			}
		}
	}
	return d2 - d1
}

// tbrchPeriodicFBM evaluates an integer-periodic anisotropic value FBM in [0, 1].
func tbrchPeriodicFBM(u, v float64, freqU, freqV, octaves int, seed uint64) float64 {
	if freqU < 1 {
		freqU = 1
	}
	if freqV < 1 {
		freqV = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fu := freqU
	fv := freqV
	for o := 0; o < octaves; o++ {
		sum += amp * tbrchPeriodicValueNoise(u, v, fu, fv, seed+uint64(o)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		fu *= 2
		fv *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tbrchPeriodicValueNoise(u, v float64, periodU, periodV int, seed uint64) float64 {
	x := u * float64(periodU)
	y := v * float64(periodV)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	px0 := tbrchMod(x0, periodU)
	px1 := tbrchMod(x0+1, periodU)
	py0 := tbrchMod(y0, periodV)
	py1 := tbrchMod(y0+1, periodV)

	n00 := tbrchHash2(px0, py0, seed)
	n10 := tbrchHash2(px1, py0, seed)
	n01 := tbrchHash2(px0, py1, seed)
	n11 := tbrchHash2(px1, py1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tbrchHash2(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbrchMeasureSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var cnt float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		cnt += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		cnt += 3
	}
	return sum / (cnt * 255.0)
}

func tbrchWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode PNG %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tbrchMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbrchWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func tbrchClamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func tbrchClamp01(x float64) float64 {
	return tbrchClamp(x, 0, 1)
}

func tbrchLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrchSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tbrchClamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

func tbrchBell(x, center, halfWidth float64) float64 {
	if halfWidth <= 0 {
		return 0
	}
	d := math.Abs(x-center) / halfWidth
	if d >= 1 {
		return 0
	}
	t := 1 - d
	return t * t * (3 - 2*t)
}

func tbrchMixRGB(a, b tbrchRGB, t float64) tbrchRGB {
	t = tbrchClamp01(t)
	return tbrchRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrchScaleRGB(c tbrchRGB, s float64) tbrchRGB {
	return tbrchRGB{
		r: tbrchClamp01(c.r * s),
		g: tbrchClamp01(c.g * s),
		b: tbrchClamp01(c.b * s),
	}
}

func tbrchFloatToByte(v float64) uint8 {
	v = tbrchClamp01(v)
	return uint8(math.Round(v * 255.0))
}
