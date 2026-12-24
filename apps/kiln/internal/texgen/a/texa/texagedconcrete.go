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

var TexagedconcreteCommand = &clikit.Command{
	Name:    "texagedconcrete",
	Summary: "Synthesize seamless procedural brutalist formwork, spalled bunker, and oil-stained warehouse concrete PBR textures",
	Define:  tagcnDefine,
}

const (
	tagcnDefaultStyle  = "formwork"
	tagcnDefaultSize   = 512
	tagcnMinSize       = 32
	tagcnMaxSize       = 2048
	tagcnDefaultRepeat = 4
	tagcnMinRepeat     = 1
	tagcnMaxRepeat     = 8
	tagcnDefaultTint   = "natural"
	tagcnDefaultWear   = 0.45
	tagcnDefaultSeed   = int64(42)
)

var tagcnStyleList = []string{"formwork", "bunker", "warehouse"}
var tagcnTintList = []string{"natural", "warm", "cool", "aged"}

type tagcnResult struct {
	clikit.Result
	tagcnReport
}

type tagcnReport struct {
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
	SpallCoverage    float64 `json:"spallCoverage"`
	StainCoverage    float64 `json:"stainCoverage"`
	CrackCoverage    float64 `json:"crackCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tagcnOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tagcnOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tagcnRGB struct {
	r, g, b float64
}

type tagcnMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
}

type tagcnStyleSpec struct {
	name            string
	defaultWear     float64
	baseLight       tagcnRGB
	baseMid         tagcnRGB
	baseDark        tagcnRGB
	aggregateLight  tagcnRGB
	aggregateDark   tagcnRGB
	seamDark        tagcnRGB
	crackDark       tagcnRGB
	stainDark       tagcnRGB
	efflorescence   tagcnRGB
	rustStain       tagcnRGB
	roughMin        float64
	roughMax        float64
	spallRough      float64
	crackRough      float64
	stainRough      float64
	formworkWeight  float64
	bunkerWeight    float64
	warehouseWeight float64
	spallStrength   float64
	crackStrength   float64
	stainStrength   float64
	streakStrength  float64
	bugholeDensity  float64
	normalStrength  float64
	creviceDarken   float64
}

func tagcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height), the directory with board, snap-tie and ribbed (required)")
	fs.StringVar(&style, "style", tagcnDefaultStyle, "aged concrete `style` ("+strings.Join(tagcnStyleList, ", ")+"), or formwork-cast concrete: board (board-formed timber plank imprints), snap-tie (smooth panels with snap-tie cone holes) or ribbed (fluted corduroy facade)")
	size := clikit.SizeVar(fs, tagcnDefaultSize, tagcnMinSize, tagcnMaxSize)
	fs.Lookup("size").Usage = fmt.Sprintf("output size `N|WxH` in pixels, each side %d..%d (%d..%d with board, snap-tie and ribbed)", tagcnMinSize, tagcnMaxSize, tcnfmMinSize, tcnfmMaxSize)
	fs.IntVar(&repeat, "repeat", tagcnDefaultRepeat, fmt.Sprintf("periodic concrete panel or slab `repeat` count per tile (%d..%d; %d..%d, %d by default, with board, snap-tie and ribbed)", tagcnMinRepeat, tagcnMaxRepeat, tcnfmMinRepeat, tcnfmMaxRepeat, tcnfmDefaultRepeat))
	fs.StringVar(&tint, "tint", tagcnDefaultTint, "concrete color `tint` ("+strings.Join(tagcnTintList, ", ")+"; with board, snap-tie and ribbed an optional #RRGGBB, unset by default)")
	fs.Float64Var(&wear, "wear", tagcnDefaultWear, fmt.Sprintf("spalling, cracking, and staining `wear` intensity (0..1; uses style default when omitted, %g with board, snap-tie and ribbed)", tcnfmDefaultWear))
	fs.Int64Var(&seed, "seed", tagcnDefaultSeed, "deterministic integer `seed` for concrete features and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex agedconcrete takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex agedconcrete requires -o <path>")
		}
		if key := strings.ToLower(strings.TrimSpace(style)); tagcnFormStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tcnfmRun(a, set, out, key, size, repeat, tint, wear, seed, asJSON)
		}

		spec, err := tagcnLookupStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tintKey, err := tagcnValidateTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tagcnCheckIntRange("repeat", repeat, tagcnMinRepeat, tagcnMaxRepeat); err != nil {
			return err
		}
		if err := tagcnCheckFloatRange("wear", wear, 0, 1); err != nil {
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

		opts := tagcnOptions{
			Style:  spec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintKey,
			Wear:   effectiveWear,
			Seed:   seed,
		}

		paths := tagcnResolveOutputPaths(out)
		maps, report := tagcnGenerate(opts, spec)
		report.Output = paths.Albedo
		report.OutAlbedo = paths.Albedo
		report.OutNormal = paths.Normal
		report.OutRoughness = paths.Roughness
		report.OutAO = paths.AO
		report.OutHeight = paths.Height

		if err := tagcnWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tagcnWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tagcnWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tagcnWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tagcnWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		doc := tagcnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texagedconcrete"},
			tagcnReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, spall=%.3f, stain=%.3f, crack=%.3f, seam=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.SpallCoverage, report.StainCoverage, report.CrackCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tagcnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tagcnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tagcnLookupStyle(name string) (tagcnStyleSpec, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	switch key {
	case "formwork":
		return tagcnStyleSpec{
			name:            "formwork",
			defaultWear:     0.42,
			baseLight:       tagcnRGB{0.66, 0.65, 0.62}, // pale architectural Portland concrete
			baseMid:         tagcnRGB{0.55, 0.54, 0.52}, // mid brutalist gray
			baseDark:        tagcnRGB{0.42, 0.41, 0.39}, // shadowed board-imprint concrete
			aggregateLight:  tagcnRGB{0.50, 0.48, 0.44}, // fine sand-gravel exposure
			aggregateDark:   tagcnRGB{0.31, 0.30, 0.28}, // recessed chipped mortar
			seamDark:        tagcnRGB{0.26, 0.25, 0.24}, // shuttering board fin & tie-hole recess
			crackDark:       tagcnRGB{0.18, 0.17, 0.16}, // hairline shrinkage crack
			stainDark:       tagcnRGB{0.29, 0.28, 0.25}, // damp rain runoff grime
			efflorescence:   tagcnRGB{0.78, 0.77, 0.73}, // chalky lime-salt haze
			rustStain:       tagcnRGB{0.46, 0.26, 0.14}, // tie-rod iron oxide drip
			roughMin:        0.64,
			roughMax:        0.84,
			spallRough:      0.92,
			crackRough:      0.95,
			stainRough:      0.78,
			formworkWeight:  1.0,
			bunkerWeight:    0.0,
			warehouseWeight: 0.0,
			spallStrength:   0.26,
			crackStrength:   0.22,
			stainStrength:   0.30,
			streakStrength:  0.48,
			bugholeDensity:  0.85,
			normalStrength:  3.2,
			creviceDarken:   0.52,
		}, nil
	case "bunker":
		return tagcnStyleSpec{
			name:            "bunker",
			defaultWear:     0.64,
			baseLight:       tagcnRGB{0.56, 0.55, 0.51}, // weathered raw cast concrete
			baseMid:         tagcnRGB{0.44, 0.43, 0.40}, // heavy monolithic bunker gray
			baseDark:        tagcnRGB{0.30, 0.30, 0.27}, // damp weathered pour strata
			aggregateLight:  tagcnRGB{0.43, 0.39, 0.34}, // exposed coarse ballast gravel
			aggregateDark:   tagcnRGB{0.22, 0.20, 0.18}, // deep spalled aggregate pocket
			seamDark:        tagcnRGB{0.18, 0.18, 0.16}, // horizontal cold-joint lift line
			crackDark:       tagcnRGB{0.11, 0.11, 0.10}, // deep structural fracture
			stainDark:       tagcnRGB{0.19, 0.20, 0.16}, // dark algae & soot rain streak
			efflorescence:   tagcnRGB{0.72, 0.71, 0.65}, // mineral leachate crust
			rustStain:       tagcnRGB{0.44, 0.22, 0.11}, // exposed rebar rust bleed
			roughMin:        0.74,
			roughMax:        0.92,
			spallRough:      0.96,
			crackRough:      0.97,
			stainRough:      0.86,
			formworkWeight:  0.0,
			bunkerWeight:    1.0,
			warehouseWeight: 0.0,
			spallStrength:   0.95,
			crackStrength:   0.95,
			stainStrength:   0.56,
			streakStrength:  0.96,
			bugholeDensity:  0.95,
			normalStrength:  4.2,
			creviceDarken:   0.66,
		}, nil
	case "warehouse":
		return tagcnStyleSpec{
			name:            "warehouse",
			defaultWear:     0.52,
			baseLight:       tagcnRGB{0.58, 0.58, 0.56}, // burnished power-troweled slab
			baseMid:         tagcnRGB{0.47, 0.47, 0.46}, // industrial floor concrete
			baseDark:        tagcnRGB{0.35, 0.35, 0.34}, // worn traffic-lane concrete
			aggregateLight:  tagcnRGB{0.46, 0.44, 0.41}, // chipped expansion-joint aggregate
			aggregateDark:   tagcnRGB{0.26, 0.25, 0.24}, // recessed spalled floor lip
			seamDark:        tagcnRGB{0.15, 0.15, 0.15}, // saw-cut expansion joint sealant
			crackDark:       tagcnRGB{0.16, 0.16, 0.15}, // slab shrinkage crack
			stainDark:       tagcnRGB{0.14, 0.12, 0.10}, // motor oil & hydraulic grease stain
			efflorescence:   tagcnRGB{0.68, 0.67, 0.64}, // dusty concrete bloom
			rustStain:       tagcnRGB{0.36, 0.23, 0.14}, // subtle pallet-iron floor stain
			roughMin:        0.42,
			roughMax:        0.64,
			spallRough:      0.88,
			crackRough:      0.92,
			stainRough:      0.18,
			formworkWeight:  0.0,
			bunkerWeight:    0.0,
			warehouseWeight: 1.0,
			spallStrength:   0.32,
			crackStrength:   0.34,
			stainStrength:   0.96,
			streakStrength:  0.12,
			bugholeDensity:  0.28,
			normalStrength:  2.7,
			creviceDarken:   0.50,
		}, nil
	default:
		return tagcnStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s, %s)", name, strings.Join(tagcnStyleList, ", "), strings.Join(tagcnFormNames, ", "))
	}
}

func tagcnValidateTint(name string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, valid := range tagcnTintList {
		if key == valid {
			return key, nil
		}
	}
	return "", fmt.Errorf("unknown tint %q (want one of: %s)", name, strings.Join(tagcnTintList, ", "))
}

func tagcnApplyTint(c tagcnRGB, tint string) tagcnRGB {
	switch tint {
	case "warm":
		return tagcnRGB{
			r: tagcnClamp01(c.r * 1.07),
			g: tagcnClamp01(c.g * 1.01),
			b: tagcnClamp01(c.b * 0.90),
		}
	case "cool":
		return tagcnRGB{
			r: tagcnClamp01(c.r * 0.93),
			g: tagcnClamp01(c.g * 0.98),
			b: tagcnClamp01(c.b * 1.08),
		}
	case "aged":
		return tagcnRGB{
			r: tagcnClamp01(c.r*0.96 + 0.025),
			g: tagcnClamp01(c.g*0.91 + 0.015),
			b: tagcnClamp01(c.b * 0.79),
		}
	default: // natural
		return c
	}
}

func tagcnResolveOutputPaths(out string) tagcnOutputPaths {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return tagcnOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}
	}
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, "\\") {
		return tagcnOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	if st, err := os.Stat(out); err == nil && st.IsDir() {
		return tagcnOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	return tagcnOutputPaths{
		Albedo:    out + "_albedo.png",
		Normal:    out + "_normal.png",
		Roughness: out + "_roughness.png",
		AO:        out + "_ao.png",
		Height:    out + "_height.png",
	}
}

func tagcnGenerate(opts tagcnOptions, spec tagcnStyleSpec) (tagcnMaps, tagcnReport) {
	w, h := opts.Width, opts.Height
	total := w * h
	rep := opts.Repeat
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	seedBase := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9
	sWarp := seedBase ^ 0x1337c0de55aa1122
	sBase := seedBase ^ 0x243f6a8885a308d3
	sGrain := seedBase ^ 0x3c6ef372fe94f82b
	sBoard := seedBase ^ 0x517cc1b727220a95
	sSpall := seedBase ^ 0x6a09e667f3bcc908
	sCrack := seedBase ^ 0x94d049bb133111eb
	sStain := seedBase ^ 0xa0761d6478bd642f
	sStreak := seedBase ^ 0xbb67ae8584caa73b
	sHole := seedBase ^ 0x7f4a7c159e3779b9

	albR := make([]float64, total)
	albG := make([]float64, total)
	albB := make([]float64, total)
	hBuf := make([]float64, total)
	rBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	var spallSum, stainSum, crackSum float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := row + x

			// 1. Periodic domain warp for organic mineral mottling and weathering.
			warpU := (tagcnPeriodicFBM(u, v, 2*rep, 2*rep, 3, sWarp) - 0.5) * 0.045
			warpV := (tagcnPeriodicFBM(u, v, 2*rep, 2*rep, 3, sWarp^0x7777) - 0.5) * 0.045
			wu := tagcnWrap01(u + warpU)
			wv := tagcnWrap01(v + warpV)

			// 2. Base Portland cement paste: macro batch variation + fine mineral micro-grain.
			macroMottle := tagcnPeriodicFBM(wu, wv, 2*rep, 2*rep, 4, sBase)
			midCloud := tagcnPeriodicFBM(u, v, 4*rep, 4*rep, 3, sBase^0x3333)
			fineSand := tagcnPeriodicFBM(u, v, 14*rep, 14*rep, 3, sGrain)
			microPore := tagcnPeriodicFBM(u, v, 28*rep, 28*rep, 2, sGrain^0x9999)

			col := tagcnMixRGB(spec.baseDark, spec.baseMid, tagcnSmoothstep(0.22, 0.58, macroMottle))
			col = tagcnMixRGB(col, spec.baseLight, tagcnSmoothstep(0.52, 0.85, macroMottle*0.65+midCloud*0.35))
			col = tagcnScaleRGB(col, 0.93+0.10*midCloud+0.08*(fineSand-0.5))

			height := 0.58 + 0.045*(macroMottle-0.5) + 0.030*(fineSand-0.5) + 0.016*(microPore-0.5)
			rough := tagcnLerp(spec.roughMin, spec.roughMax, 0.55*fineSand+0.45*(1.0-macroMottle))
			ao := 0.95 + 0.05*macroMottle

			spallMask := 0.0
			stainMask := 0.0
			crackMask := 0.0

			// 3. Style-specific architectural & structural surface formation.
			if spec.formworkWeight > 0 {
				fw := tagcnSampleFormwork(u, v, rep, opts.Wear, sBoard)
				// Per-board cement tone shift + subtle transferred timber grain imprint.
				boardTone := 0.88 + 0.22*fw.boardVar + 0.06*(fw.woodGrain-0.5)
				col = tagcnScaleRGB(col, boardTone)
				height += (fw.boardStep-0.5)*0.055 + (fw.woodGrain-0.5)*0.028
				rough = tagcnClamp01(rough + (fw.woodGrain-0.5)*0.07)

				// Raised mortar fin along shuttering board seams with subtle recess shadow.
				if fw.seamFin > 0.001 {
					col = tagcnMixRGB(col, spec.seamDark, fw.seamFin*0.48)
					height += fw.seamFin * 0.052
					rough = tagcnLerp(rough, 0.89, fw.seamFin*0.65)
					ao *= 1.0 - fw.seamFin*0.24
				}
				if fw.seamGroove > 0.001 {
					col = tagcnMixRGB(col, spec.seamDark, fw.seamGroove*0.72)
					height -= fw.seamGroove * 0.065
					rough = tagcnLerp(rough, 0.92, fw.seamGroove*0.80)
					ao *= 1.0 - fw.seamGroove*0.42
				}

				// Recessed snap-tie cone holes + plug center + iron-oxide drip trail.
				if fw.tieRim > 0.001 {
					col = tagcnMixRGB(col, spec.baseDark, fw.tieRim*0.45)
					height += fw.tieRim * 0.018
					ao *= 1.0 - fw.tieRim*0.16
				}
				if fw.tieCone > 0.001 {
					coneCol := tagcnMixRGB(spec.seamDark, spec.rustStain, fw.tieCore*0.35*opts.Wear)
					col = tagcnMixRGB(col, coneCol, fw.tieCone*0.86)
					height -= fw.tieCone * 0.16
					rough = tagcnLerp(rough, 0.93, fw.tieCone*0.82)
					ao *= 1.0 - fw.tieCone*0.58
				}
				if fw.tieDrip > 0.001 {
					dripCol := tagcnMixRGB(spec.stainDark, spec.rustStain, 0.48)
					col = tagcnMixRGB(col, dripCol, fw.tieDrip*0.62)
					rough = tagcnLerp(rough, spec.stainRough, fw.tieDrip*0.45)
					stainMask = math.Max(stainMask, fw.tieDrip*0.85)
				}
			}

			if spec.bunkerWeight > 0 {
				bk := tagcnSampleBunkerPour(u, v, wu, wv, rep, sBoard)
				// Cast-in-place horizontal lift layers with cold-joint seams.
				col = tagcnScaleRGB(col, 0.89+0.19*bk.liftTone)
				height += (bk.liftStep-0.5)*0.045 + (bk.coarseTex-0.5)*0.042
				rough = tagcnClamp01(rough + (bk.coarseTex-0.5)*0.09)
				if bk.coldJoint > 0.001 {
					col = tagcnMixRGB(col, spec.seamDark, bk.coldJoint*0.76)
					height -= bk.coldJoint * 0.095
					rough = tagcnLerp(rough, 0.95, bk.coldJoint*0.85)
					ao *= 1.0 - bk.coldJoint*0.48
				}
			}

			if spec.warehouseWeight > 0 {
				wh := tagcnSampleWarehouseSlab(u, v, rep, opts.Wear, sBoard)
				// Subtle per-slab tonal difference & circular power-trowel burnishing.
				col = tagcnScaleRGB(col, 0.93+0.13*wh.slabTone)
				col = tagcnMixRGB(col, spec.baseLight, wh.trowelSheen*0.20)
				height += (wh.trowelSwirl - 0.5) * 0.016
				rough = tagcnClamp01(rough - wh.trowelSheen*0.12)

				// Forklift tire scuff tracks across traffic lanes.
				if wh.scuff > 0.001 {
					scuffCol := tagcnMixRGB(spec.baseDark, spec.seamDark, 0.65)
					col = tagcnMixRGB(col, scuffCol, wh.scuff*0.44)
					rough = tagcnLerp(rough, 0.72, wh.scuff*0.45)
				}

				// Saw-cut expansion / control joints with beveled lip and sealant groove.
				if wh.jointLip > 0.001 {
					col = tagcnMixRGB(col, spec.aggregateLight, wh.jointLip*0.42)
					height -= wh.jointLip * 0.032
					rough = tagcnLerp(rough, 0.84, wh.jointLip*0.65)
					ao *= 1.0 - wh.jointLip*0.18
				}
				if wh.jointGroove > 0.001 {
					col = tagcnMixRGB(col, spec.seamDark, wh.jointGroove*0.92)
					height -= wh.jointGroove * 0.18
					rough = tagcnLerp(rough, 0.82, wh.jointGroove*0.75)
					ao *= 1.0 - wh.jointGroove*0.62
				}
			}

			// 4. Air-pocket bug-holes (entrapped air bubbles in cast concrete).
			if spec.bugholeDensity > 0.01 {
				bh := tagcnSampleBugholes(u, v, 6*rep, 6*rep, spec.bugholeDensity*(0.65+0.50*opts.Wear), sHole)
				if bh > 0.001 {
					col = tagcnMixRGB(col, spec.seamDark, bh*0.72)
					height -= bh * 0.085
					rough = tagcnLerp(rough, 0.94, bh*0.80)
					ao *= 1.0 - bh*0.46
				}
			}

			// 5. Spalled / flaked patches exposing rough coarse gravel aggregate.
			spallAmt := spec.spallStrength * (0.12 + 0.96*opts.Wear)
			if spallAmt > 0.02 {
				spField := tagcnPeriodicFBM(wu, wv, 2*rep, 2*rep, 4, sSpall)
				spDetail := tagcnPeriodicFBM(u, v, 7*rep, 7*rep, 3, sSpall^0x55aa)
				spSignal := spField*0.72 + spDetail*0.28
				thresh := 0.82 - 0.34*tagcnClamp01(spallAmt)
				spallMask = tagcnSmoothstep(thresh-0.028, thresh+0.028, spSignal)

				if spallMask > 0.001 {
					// Coarse gravel pebbles revealed inside the spalled cavity.
					aggCell, aggHash := tagcnPeriodicWorleyCell(u, v, 14*rep, 14*rep, sSpall^0x1234)
					pebble := 1.0 - tagcnSmoothstep(0.18, 0.56, aggCell)
					aggCol := tagcnMixRGB(spec.aggregateDark, spec.aggregateLight, 0.30+0.70*aggHash)
					aggCol = tagcnMixRGB(aggCol, spec.rustStain, tagcnSmoothstep(0.62, 0.90, spDetail)*0.24*spec.bunkerWeight)

					rimShadow := tagcnBell(spSignal, thresh+0.020, 0.036) * spallMask
					col = tagcnMixRGB(col, aggCol, spallMask*0.88)
					col = tagcnScaleRGB(col, 1.0-rimShadow*0.24)
					height -= spallMask * (0.14 - 0.048*pebble)
					rough = tagcnLerp(rough, spec.spallRough, spallMask*0.88)
					ao *= 1.0 - spallMask*0.32 - rimShadow*0.22
				}
			}

			// 6. Multi-scale branching structural cracks & crazing network.
			crackAmt := spec.crackStrength * (0.14 + 0.96*opts.Wear)
			if crackAmt > 0.02 {
				cwU := tagcnWrap01(u + (tagcnPeriodicFBM(u, v, 5*rep, 5*rep, 3, sCrack^0x1111)-0.5)*0.065)
				cwV := tagcnWrap01(v + (tagcnPeriodicFBM(u, v, 5*rep, 5*rep, 3, sCrack^0x2222)-0.5)*0.065)

				primaryEdge := tagcnPeriodicWorleyEdge(cwU, cwV, 2*rep, 2*rep, sCrack)
				secondaryEdge := tagcnPeriodicWorleyEdge(cwU, cwV, 5*rep, 5*rep, sCrack^0x4444)
				crackActivity := tagcnPeriodicFBM(u, v, 2*rep, 2*rep, 3, sCrack^0x8888)
				actMask := tagcnSmoothstep(0.58-0.38*tagcnClamp01(crackAmt), 0.78-0.25*tagcnClamp01(crackAmt), crackActivity)

				pWidth := 0.020 + 0.048*tagcnClamp01(crackAmt)
				sWidth := 0.014 + 0.030*tagcnClamp01(crackAmt)
				pCrack := (1.0 - tagcnSmoothstep(0.004, pWidth, primaryEdge)) * (0.35 + 0.65*actMask)
				sCrackM := (1.0 - tagcnSmoothstep(0.003, sWidth, secondaryEdge)) * actMask * 0.72
				crackMask = tagcnClamp01(math.Max(pCrack, sCrackM))

				if crackMask > 0.001 {
					chipLip := tagcnBell(primaryEdge, pWidth*1.15, pWidth*0.65) * actMask * 0.55
					col = tagcnMixRGB(col, spec.aggregateLight, chipLip*0.35)
					col = tagcnMixRGB(col, spec.crackDark, crackMask*0.92)
					height -= crackMask * (0.15 + 0.05*pCrack)
					rough = tagcnLerp(rough, spec.crackRough, crackMask*0.90)
					ao *= 1.0 - crackMask*0.58
				}
			}

			// 7. Rain-runoff vertical grime streaks, efflorescence, and oil/grease floor stains.
			if spec.streakStrength > 0.01 {
				stAmt := spec.streakStrength * (0.18 + 0.90*opts.Wear)
				streakHi := tagcnPeriodicFBM(u, v, 14*rep, 2*rep, 4, sStreak)
				streakLo := tagcnPeriodicFBM(wu, v, 5*rep, 1*rep, 3, sStreak^0x3333)
				streakSignal := streakHi*0.62 + streakLo*0.38
				streakMask := tagcnSmoothstep(0.68-0.30*tagcnClamp01(stAmt), 0.90-0.14*tagcnClamp01(stAmt), streakSignal) * tagcnClamp01(stAmt)

				if streakMask > 0.001 {
					col = tagcnMixRGB(col, spec.stainDark, streakMask*0.68)
					rough = tagcnLerp(rough, spec.stainRough, streakMask*0.55)
					stainMask = math.Max(stainMask, streakMask)
				}

				// Pale mineral efflorescence / lime leachate blooms alongside damp streaks.
				effNoise := tagcnPeriodicFBM(wu, wv, 6*rep, 3*rep, 3, sStreak^0x7777)
				effMask := tagcnSmoothstep(0.72-0.16*opts.Wear, 0.90, effNoise) * tagcnClamp01(stAmt) * 0.55
				if effMask > 0.001 {
					col = tagcnMixRGB(col, spec.efflorescence, effMask*0.52)
					rough = tagcnLerp(rough, 0.94, effMask*0.60)
				}
			}

			if spec.warehouseWeight > 0 {
				// Viscous industrial motor-oil spills with glossy core and diffuse soak halo.
				oilAmt := spec.stainStrength * (0.18 + 0.92*opts.Wear)
				oilField := tagcnPeriodicFBM(wu, wv, 2*rep, 2*rep, 4, sStain)
				oilBlob, _ := tagcnPeriodicWorleyCell(wu, wv, 2*rep, 2*rep, sStain^0x5555)
				oilSignal := oilField*0.64 + (1.0-tagcnSmoothstep(0.10, 0.58, oilBlob))*0.36

				haloThresh := 0.74 - 0.30*tagcnClamp01(oilAmt)
				coreThresh := haloThresh + 0.09
				oilHalo := tagcnSmoothstep(haloThresh-0.05, haloThresh+0.06, oilSignal)
				oilCore := tagcnSmoothstep(coreThresh-0.04, coreThresh+0.06, oilSignal)

				if oilHalo > 0.001 {
					col = tagcnMixRGB(col, spec.stainDark, oilHalo*0.56+oilCore*0.36)
					// Oil darkens concrete and lowers roughness dramatically into semi-gloss/glossy sheen.
					rough = tagcnLerp(rough, spec.stainRough+0.14, oilHalo*0.65)
					rough = tagcnLerp(rough, spec.stainRough, oilCore*0.88)
					stainMask = math.Max(stainMask, oilHalo)
				}
			}

			// 8. Apply global color tint preset.
			col = tagcnApplyTint(col, opts.Tint)

			albR[idx] = col.r
			albG[idx] = col.g
			albB[idx] = col.b
			hBuf[idx] = height
			rBuf[idx] = tagcnClamp01(rough)
			aoBuf[idx] = tagcnClamp01(ao)

			spallSum += spallMask
			stainSum += stainMask
			crackSum += crackMask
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
		hBuf[i] = tagcnClamp01((hBuf[i] - minH) / hSpan)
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

			// Local height-cavity AO combined with analytical crevice/joint AO.
			avgNbr := (hBuf[ym1*w+x] + hBuf[yp1*w+x] + hBuf[row+xm1] + hBuf[row+xp1] +
				hBuf[ym2*w+x] + hBuf[yp2*w+x] + hBuf[row+xm2] + hBuf[row+xp2]) * 0.125
			cavity := tagcnClamp01(1.0 - math.Max(0, avgNbr-hBuf[idx])*3.4)
			finalAO := tagcnClamp01(aoBuf[idx] * (0.68 + 0.32*cavity))

			// Subtle crevice darkening on albedo for tactile depth.
			aoAlbedo := 1.0 - (1.0-finalAO)*spec.creviceDarken*0.32
			r := tagcnClamp01(albR[idx] * aoAlbedo)
			g := tagcnClamp01(albG[idx] * aoAlbedo)
			b := tagcnClamp01(albB[idx] * aoAlbedo)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tagcnFloatToByte(r),
				G: tagcnFloatToByte(g),
				B: tagcnFloatToByte(b),
				A: 255,
			})
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tagcnFloatToByte(nx*0.5 + 0.5),
				G: tagcnFloatToByte(ny*0.5 + 0.5),
				B: tagcnFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})
			rVal := tagcnClamp01(rBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tagcnFloatToByte(rVal)})
			aoImg.SetGray(x, y, color.Gray{Y: tagcnFloatToByte(finalAO)})
			heightImg.SetGray(x, y, color.Gray{Y: tagcnFloatToByte(hBuf[idx])})

			sumLuma += 0.2126*r + 0.7152*g + 0.0722*b
			sumRough += rVal
		}
	}

	invTotal := 1.0 / float64(total)
	report := tagcnReport{
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		SpallCoverage:    spallSum * invTotal,
		StainCoverage:    stainSum * invTotal,
		CrackCoverage:    crackSum * invTotal,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tagcnMeasureSeamDiff(albedoImg),
	}
	if w == h {
		report.Size = w
	}

	return tagcnMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
	}, report
}

type tagcnFormworkSample struct {
	boardVar   float64
	boardStep  float64
	woodGrain  float64
	seamFin    float64
	seamGroove float64
	tieCone    float64
	tieCore    float64
	tieRim     float64
	tieDrip    float64
}

// tagcnSampleFormwork evaluates horizontal board-formed concrete impressions, mortar fins, and snap-tie cone holes.
func tagcnSampleFormwork(u, v float64, rep int, wear float64, seed uint64) tagcnFormworkSample {
	rows := 2 * rep
	cols := rep
	gy := v * float64(rows)
	ry := int(math.Floor(gy))
	fy := gy - float64(ry)
	py := tagcnMod(ry, rows)

	// Stagger vertical plank butt-joints by half a board on alternating courses.
	stagger := 0.5 * float64(py%2)
	gx := u*float64(cols) + stagger
	rx := int(math.Floor(gx))
	fx := gx - float64(rx)
	px := tagcnMod(rx, cols)

	boardVar := tagcnHash2(px, py, seed)
	boardStep := tagcnHash2(px, py, seed^0x1357)

	// Transferred timber wood grain running horizontally along each shuttering plank.
	grainPhase := tagcnPeriodicFBM(u, v, 2*rep, 18*rep, 3, seed^0x2468)
	woodGrain := 0.5 + 0.5*math.Sin((fy*6.28318530718*3.0)+grainPhase*5.2+boardVar*6.28318530718)
	woodGrain = 0.55*woodGrain + 0.45*tagcnPeriodicFBM(u, v, 4*rep, 28*rep, 2, seed^0x369c)

	// Horizontal & vertical board seam distances in normalized board coordinates.
	distH := math.Min(fy, 1.0-fy)
	distV := math.Min(fx, 1.0-fx) * 2.0

	// Raised mortar/grout fin squeezed between planks plus thin recessed gap.
	finH := tagcnBell(distH, 0.042, 0.030)
	finV := tagcnBell(distV, 0.036, 0.026)
	seamFin := tagcnClamp01(math.Max(finH, finV))

	grooveH := 1.0 - tagcnSmoothstep(0.008, 0.024, distH)
	grooveV := 1.0 - tagcnSmoothstep(0.006, 0.020, distV)
	seamGroove := tagcnClamp01(math.Max(grooveH, grooveV))

	// Periodic architectural snap-tie cone holes on a regular rep x rep grid.
	tieCols := rep
	tieRows := rep
	tu := u * float64(tieCols)
	tv := v * float64(tieRows)
	tuCell := tu - math.Floor(tu)
	tvCell := tv - math.Floor(tv)

	// Center each tie-rod hole cleanly inside its architectural panel cell.
	dx := tuCell - 0.5
	dy := tvCell - 0.5
	r := math.Hypot(dx, dy)
	holeRad := 0.088
	tieCone := 1.0 - tagcnSmoothstep(holeRad*0.58, holeRad, r)
	tieCore := 1.0 - tagcnSmoothstep(holeRad*0.18, holeRad*0.46, r)
	tieRim := tagcnBell(r, holeRad*1.08, holeRad*0.28)

	// Vertical rust/rain drip trailing downward below each tie-rod hole.
	tieDrip := 0.0
	if wear > 0.02 {
		// Wrap dy into [0, 1) downward from hole center (0.5).
		downY := tvCell - 0.5
		if downY < 0 {
			downY += 1.0
		}
		dripLen := 0.14 + 0.34*wear
		if downY > holeRad*0.5 && downY < dripLen {
			widthScale := 1.0 + 0.85*(downY/dripLen)
			lat := math.Abs(dx) / (holeRad * 0.55 * widthScale)
			if lat < 1.0 {
				fadeY := (1.0 - tagcnSmoothstep(dripLen*0.35, dripLen, downY)) * tagcnSmoothstep(holeRad*0.4, holeRad*0.95, downY)
				fadeX := 1.0 - tagcnSmoothstep(0.35, 1.0, lat)
				wiggle := tagcnPeriodicFBM(u, v, 10*rep, 4*rep, 2, seed^0x9abc)
				tieDrip = fadeY * fadeX * (0.45 + 0.55*wiggle) * tagcnClamp01(0.25+0.85*wear)
			}
		}
	}

	return tagcnFormworkSample{
		boardVar:   boardVar,
		boardStep:  boardStep,
		woodGrain:  woodGrain,
		seamFin:    seamFin,
		seamGroove: seamGroove,
		tieCone:    tieCone,
		tieCore:    tieCore,
		tieRim:     tieRim,
		tieDrip:    tieDrip,
	}
}

type tagcnBunkerSample struct {
	liftTone  float64
	liftStep  float64
	coarseTex float64
	coldJoint float64
}

// tagcnSampleBunkerPour evaluates monolithic cast-in-place horizontal lift layers and cold joints.
func tagcnSampleBunkerPour(u, v, wu, wv float64, rep int, seed uint64) tagcnBunkerSample {
	lifts := rep
	if lifts < 1 {
		lifts = 1
	}
	wobble := (tagcnPeriodicFBM(u, v, 3*rep, 2*rep, 3, seed^0x4321) - 0.5) * 0.06
	gy := tagcnWrap01(v+wobble) * float64(lifts)
	ry := int(math.Floor(gy))
	fy := gy - float64(ry)
	py := tagcnMod(ry, lifts)

	liftTone := tagcnHash2(0, py, seed)
	liftStep := tagcnHash2(1, py, seed^0x5678)
	coarseTex := tagcnPeriodicFBM(wu, wv, 8*rep, 8*rep, 4, seed^0x9999)

	distJoint := math.Min(fy, 1.0-fy)
	coldJoint := 1.0 - tagcnSmoothstep(0.008, 0.032, distJoint)

	return tagcnBunkerSample{
		liftTone:  liftTone,
		liftStep:  liftStep,
		coarseTex: coarseTex,
		coldJoint: coldJoint,
	}
}

type tagcnWarehouseSample struct {
	slabTone    float64
	trowelSwirl float64
	trowelSheen float64
	jointGroove float64
	jointLip    float64
	scuff       float64
}

// tagcnSampleWarehouseSlab evaluates saw-cut expansion joints, power-trowel swirls, and tire scuffs.
func tagcnSampleWarehouseSlab(u, v float64, rep int, wear float64, seed uint64) tagcnWarehouseSample {
	gx := u * float64(rep)
	gy := v * float64(rep)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)
	px := tagcnMod(ix, rep)
	py := tagcnMod(iy, rep)

	slabTone := tagcnHash2(px, py, seed)

	// Crisp saw-cut expansion / control joints on the periodic slab grid.
	distX := math.Min(fx, 1.0-fx)
	distY := math.Min(fy, 1.0-fy)
	distJoint := math.Min(distX, distY)

	// Edge chipping widens the beveled lip irregularly as wear increases.
	chipNoise := tagcnPeriodicFBM(u, v, 10*rep, 10*rep, 3, seed^0x77aa)
	chipExtra := (0.012 + 0.024*wear) * tagcnSmoothstep(0.48, 0.85, chipNoise)
	jointGroove := 1.0 - tagcnSmoothstep(0.007, 0.019, distJoint)
	jointLip := (1.0 - tagcnSmoothstep(0.015, 0.032+chipExtra, distJoint)) * (1.0 - jointGroove)

	// Circular power-trowel swirl marks on a 2*rep periodic grid.
	swirlCells := 2 * rep
	su := u * float64(swirlCells)
	sv := v * float64(swirlCells)
	suF := su - math.Floor(su) - 0.5
	svF := sv - math.Floor(sv) - 0.5
	sr := math.Hypot(suF, svF)
	ang := math.Atan2(svF, suF)
	trowelSwirl := 0.5 + 0.5*math.Sin(sr*28.0+ang*2.0)*(1.0-tagcnSmoothstep(0.18, 0.48, sr))
	trowelSheen := tagcnSmoothstep(0.32, 0.78, tagcnPeriodicFBM(u, v, 3*rep, 3*rep, 3, seed^0x3456)) * (1.0 - 0.35*wear)

	// Subtle forklift tire scuff bands along traffic lanes.
	laneMask := tagcnPeriodicFBM(u, v, 2*rep, 10*rep, 3, seed^0xabcd)
	scuff := tagcnSmoothstep(0.76-0.18*wear, 0.90-0.08*wear, laneMask) * (0.25 + 0.75*wear)

	return tagcnWarehouseSample{
		slabTone:    slabTone,
		trowelSwirl: trowelSwirl,
		trowelSheen: trowelSheen,
		jointGroove: jointGroove,
		jointLip:    jointLip,
		scuff:       scuff,
	}
}

// tagcnSampleBugholes evaluates entrapped air-pocket pinholes on a periodic cell grid.
func tagcnSampleBugholes(u, v float64, cellsU, cellsV int, density float64, seed uint64) float64 {
	gx := u * float64(cellsU)
	gy := v * float64(cellsV)
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	maxMask := 0.0
	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		py := tagcnMod(iy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			px := tagcnMod(ix, cellsU)

			h0 := tagcnHash2(px, py, seed)
			if h0 > 0.36*tagcnClamp01(density) {
				continue
			}
			cx := float64(ix) + 0.18 + 0.64*tagcnHash2(px, py, seed^0x1111)
			cy := float64(iy) + 0.18 + 0.64*tagcnHash2(px, py, seed^0x2222)
			rad := 0.045 + 0.075*tagcnHash2(px, py, seed^0x3333)
			d := math.Hypot(gx-cx, gy-cy)
			if d < rad {
				m := 1.0 - tagcnSmoothstep(rad*0.35, rad, d)
				if m > maxMask {
					maxMask = m
				}
			}
		}
	}
	return maxMask
}

// tagcnPeriodicWorleyEdge returns the F2 - F1 Voronoi edge distance on a periodic grid.
func tagcnPeriodicWorleyEdge(u, v float64, cellsU, cellsV int, seed uint64) float64 {
	gx := u * float64(cellsU)
	gy := v * float64(cellsV)
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	d1 := 1e9
	d2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		py := tagcnMod(iy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			px := tagcnMod(ix, cellsU)

			jx := 0.12 + 0.76*tagcnHash2(px, py, seed)
			jy := 0.12 + 0.76*tagcnHash2(px, py, seed^0x9e3779b9)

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

// tagcnPeriodicWorleyCell returns the F1 Voronoi center distance and owning cell hash on a periodic grid.
func tagcnPeriodicWorleyCell(u, v float64, cellsU, cellsV int, seed uint64) (dist, cellHash float64) {
	gx := u * float64(cellsU)
	gy := v * float64(cellsV)
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	d1 := 1e9
	bestHash := 0.5
	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		py := tagcnMod(iy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			px := tagcnMod(ix, cellsU)

			jx := 0.14 + 0.72*tagcnHash2(px, py, seed)
			jy := 0.14 + 0.72*tagcnHash2(px, py, seed^0x9e3779b9)

			fx := float64(ix) + jx - gx
			fy := float64(iy) + jy - gy
			d := math.Hypot(fx, fy)
			if d < d1 {
				d1 = d
				bestHash = tagcnHash2(px, py, seed^0x5a5a5a5a)
			}
		}
	}
	return d1, bestHash
}

// tagcnPeriodicFBM evaluates an integer-periodic anisotropic value FBM in [0, 1].
func tagcnPeriodicFBM(u, v float64, freqU, freqV, octaves int, seed uint64) float64 {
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
		sum += amp * tagcnPeriodicValueNoise(u, v, fu, fv, seed+uint64(o)*0x9e3779b97f4a7c15)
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

func tagcnPeriodicValueNoise(u, v float64, periodU, periodV int, seed uint64) float64 {
	x := u * float64(periodU)
	y := v * float64(periodV)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	px0 := tagcnMod(x0, periodU)
	px1 := tagcnMod(x0+1, periodU)
	py0 := tagcnMod(y0, periodV)
	py1 := tagcnMod(y0+1, periodV)

	n00 := tagcnHash2(px0, py0, seed)
	n10 := tagcnHash2(px1, py0, seed)
	n01 := tagcnHash2(px0, py1, seed)
	n11 := tagcnHash2(px1, py1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tagcnHash2(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tagcnMeasureSeamDiff(img *image.NRGBA) float64 {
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

func tagcnWritePNG(path string, img image.Image) error {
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

func tagcnMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tagcnWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func tagcnClamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func tagcnClamp01(x float64) float64 {
	return tagcnClamp(x, 0, 1)
}

func tagcnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tagcnSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tagcnClamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

func tagcnBell(x, center, halfWidth float64) float64 {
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

func tagcnMixRGB(a, b tagcnRGB, t float64) tagcnRGB {
	t = tagcnClamp01(t)
	return tagcnRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tagcnScaleRGB(c tagcnRGB, s float64) tagcnRGB {
	return tagcnRGB{
		r: tagcnClamp01(c.r * s),
		g: tagcnClamp01(c.g * s),
		b: tagcnClamp01(c.b * s),
	}
}

func tagcnFloatToByte(v float64) uint8 {
	v = tagcnClamp01(v)
	return uint8(math.Round(v * 255.0))
}
