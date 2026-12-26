package texi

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
	ticrkDefaultSize   = 512
	ticrkMinSize       = 16
	ticrkMaxSize       = 4096
	ticrkDefaultRepeat = 3
	ticrkMinRepeat     = 1
	ticrkMaxRepeat     = 32
	ticrkDefaultStyle  = "cracked-glacier"
	ticrkDefaultWear   = 0.35
	ticrkMinWear       = 0.0
	ticrkMaxWear       = 1.0
	ticrkDefaultSeed   = int64(1)
)

var ticrkStyles = []string{"cracked-glacier", "pressure-lake", "permafrost"}

// ticrkVariant is the generator kiln gen tex icecrack ran before it was merged into ice: these values draw what it drew, with the defaults and ranges it had.
var ticrkVariant = clikit.Variant{Command: &clikit.Command{Define: ticrkDefine, Out: clikit.OutMaps}, Values: ticrkStyles}

type ticrkOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type ticrkReport struct {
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

type ticrkResult struct {
	clikit.Result
	ticrkReport
}

type ticrkRGB struct {
	r, g, b float64
}

type ticrkMaps struct {
	w, h      int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    ticrkReport
}

type ticrkVoronoiSample struct {
	f1   float64
	f2   float64
	edge float64
	id   float64
}

func ticrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", ticrkDefaultStyle, "cracked ice `style` ("+strings.Join(ticrkStyles, ", ")+")")
	size := clikit.SizeVar(fs, ticrkDefaultSize, ticrkMinSize, ticrkMaxSize)
	fs.IntVar(&repeat, "repeat", ticrkDefaultRepeat, fmt.Sprintf("periodic fracture cell `repeat` count per tile (%d..%d)", ticrkMinRepeat, ticrkMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex ice tint color override")
	fs.Float64Var(&wear, "wear", ticrkDefaultWear, fmt.Sprintf("fracture weathering, frost, and scratch `intensity` (%g..%g)", ticrkMinWear, ticrkMaxWear))
	fs.Int64Var(&seed, "seed", ticrkDefaultSeed, "deterministic integer `seed` for fracture and crystal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ice takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex ice requires -o <folder or albedo.png>")
		}

		style, err := ticrkParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := ticrkCheckIntRange("repeat", repeat, ticrkMinRepeat, ticrkMaxRepeat); err != nil {
			return err
		}
		if err := ticrkCheckFloatRange("wear", wear, ticrkMinWear, ticrkMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := ticrkParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := ticrkOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := ticrkGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := ticrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texice"},
			ticrkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, crack=%.4f, seam=%.4f)\n",
				report.OutDir, opts.Width, opts.Height, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.CrackFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ticrkParseStyle(s string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	switch key {
	case "cracked-glacier", "pressure-lake", "permafrost":
		return key, nil
	default:
		return "", fmt.Errorf("expected glacier, lake, or frosted, got %q", s)
	}
}

func ticrkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ticrkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ticrkParseHexColor(s string) (ticrkRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return ticrkRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ticrkRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return ticrkRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func ticrkGenerateFiles(opts ticrkOptions) (ticrkReport, error) {
	maps, err := ticrkSynthesize(opts)
	if err != nil {
		return ticrkReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return ticrkReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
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
		if err := ticrkWritePNG(f.path, f.img); err != nil {
			return ticrkReport{}, err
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

func ticrkWritePNG(path string, img image.Image) error {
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

func ticrkSynthesize(opts ticrkOptions) (*ticrkMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	var customTint ticrkRGB
	hasTint := false
	if opts.Tint != "" {
		c, err := ticrkParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		customTint = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xA5A5F00D1337C0DE
	rep := opts.Repeat
	wear := opts.Wear

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoCrackBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma    float64
		sumLumaSq  float64
		sumHeight  float64
		sumRough   float64
		crackCount int
	)

	// Periodic integer frequencies scaled by repeat so all fields wrap seamlessly at [0, 1).
	freqPrimary := rep
	freqSecondary := rep * 2
	freqFine := rep * 4
	freqWarp := rep * 2
	freqBubbleA := rep * 5
	freqBubbleB := rep * 10
	freqMicro := rep * 8

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Domain warp for organic jagged ice fracture lines.
			wx := (ticrkTileFBM(u, v, freqWarp, 4, seedBase^0x111) - 0.5) * 0.085
			wy := (ticrkTileFBM(u, v, freqWarp, 4, seedBase^0x222) - 0.5) * 0.085
			wu := ticrkWrap01(u + wx)
			wv := ticrkWrap01(v + wy)

			// Multi-scale periodic noise.
			macroNoise := ticrkTileFBM(u, v, rep, 4, seedBase^0x333)
			midNoise := ticrkTileFBM(u, v, freqSecondary, 4, seedBase^0x444)
			fineNoise := ticrkTileFBM(u, v, freqFine, 3, seedBase^0x555)
			microNoise := ticrkTileFBM(u, v, freqMicro, 3, seedBase^0x666)

			// Primary and secondary fracture Voronoi fields.
			vorMain := ticrkTileVoronoi(wu, wv, freqPrimary, seedBase^0x777)
			vorSub := ticrkTileVoronoi(wu, wv, freqSecondary, seedBase^0x888)

			// Parallax-shifted internal fracture plane for subsurface ice depth.
			pu := ticrkWrap01(wu + 0.032)
			pv := ticrkWrap01(wv + 0.024)
			vorDeep := ticrkTileVoronoi(pu, pv, freqPrimary, seedBase^0x999)
			vorDeepSub := ticrkTileVoronoi(ticrkWrap01(wu-0.022), ticrkWrap01(wv+0.018), freqSecondary, seedBase^0xAAA)

			var col ticrkRGB
			var hVal, rough, crackAO, crackMask float64

			switch opts.Style {
			case "cracked-glacier":
				// Primary fracture crevices and stepped glacial cleavage facets.
				crackWidth := 0.040 + 0.032*wear
				mainCrack := 1.0 - ticrkSmoothstep(0.0, crackWidth, vorMain.edge)
				subCrack := (1.0 - ticrkSmoothstep(0.0, crackWidth*0.72, vorSub.edge)) * (0.45 + 0.40*wear)
				surfaceCrack := ticrkClamp(mainCrack+subCrack*0.75, 0, 1)

				// Deep internal fracture planes seen through translucent cyan-blue ice.
				deepPlane1 := 1.0 - ticrkSmoothstep(0.0, 0.085+0.03*wear, vorDeep.edge)
				deepPlane2 := 1.0 - ticrkSmoothstep(0.0, 0.065, vorDeepSub.edge)
				internalFracture := ticrkClamp(deepPlane1*0.75+deepPlane2*0.45, 0, 1)

				// Trapped air-bubble pockets suspended in clusters.
				bubbleCluster := ticrkSmoothstep(0.42, 0.78, midNoise)
				vorBubA := ticrkTileVoronoi(u, v, freqBubbleA, seedBase^0xB11)
				vorBubB := ticrkTileVoronoi(u, v, freqBubbleB, seedBase^0xB22)
				bubA := 1.0 - ticrkSmoothstep(0.04, 0.19, vorBubA.f1)
				bubB := 1.0 - ticrkSmoothstep(0.03, 0.14, vorBubB.f1)
				bubbles := ticrkClamp((bubA*0.75+bubB*0.55)*bubbleCluster*(0.70+0.30*wear), 0, 1)

				// Subtle glacial flow banding and facet elevation.
				facetElev := 0.5 + (vorMain.id-0.5)*0.22 + (macroNoise-0.5)*0.16 + (fineNoise-0.5)*0.06
				chippedRim := ticrkSmoothstep(crackWidth*0.6, crackWidth*2.4, vorMain.edge) * (1.0 - ticrkSmoothstep(crackWidth*2.4, crackWidth*4.5, vorMain.edge))

				// Height: smooth glassy facets cut by sharp V-shaped crevices.
				hVal = 0.62 + (facetElev-0.5)*0.30 + chippedRim*0.04*wear
				hVal -= mainCrack * (0.34 + 0.10*wear)
				hVal -= subCrack * 0.14
				hVal += (microNoise - 0.5) * (0.02 + 0.03*wear)

				// Color: deep cyan-blue glacial core -> bright translucent cyan -> white fractures & bubbles.
				deepBlue := ticrkRGB{0.07, 0.28, 0.48}
				midCyan := ticrkRGB{0.24, 0.60, 0.78}
				brightCyan := ticrkRGB{0.58, 0.84, 0.94}
				crackWhite := ticrkRGB{0.90, 0.96, 1.00}

				if hasTint {
					deepBlue = ticrkLerpRGB(deepBlue, ticrkScaleRGB(customTint, 0.45), 0.72)
					midCyan = ticrkLerpRGB(midCyan, customTint, 0.75)
					brightCyan = ticrkLerpRGB(brightCyan, ticrkLerpRGB(customTint, ticrkRGB{1, 1, 1}, 0.45), 0.65)
				}

				depthMix := ticrkClamp(0.30+0.50*macroNoise+(vorMain.id-0.5)*0.26, 0, 1)
				col = ticrkLerpRGB(deepBlue, midCyan, depthMix)
				// Internal fracture planes scatter pale cyan light from within the ice.
				col = ticrkLerpRGB(col, brightCyan, internalFracture*0.58)
				// Suspended air bubbles brighten locally.
				col = ticrkLerpRGB(col, crackWhite, bubbles*0.72)
				// Surface fractures catch bright white refracted light along rims, slightly deeper cyan in core.
				crackHighlight := ticrkSmoothstep(0.15, 0.85, surfaceCrack)
				col = ticrkLerpRGB(col, crackWhite, crackHighlight*(0.68+0.20*wear))
				// Subtle frost dusting on worn facets.
				frostDust := ticrkSmoothstep(0.58, 0.92, fineNoise) * wear * 0.35
				col = ticrkLerpRGB(col, crackWhite, frostDust)

				// Glossy facets with rougher fracture grooves and frost dusting.
				rough = 0.09 + 0.09*fineNoise + 0.12*wear
				rough += surfaceCrack * (0.32 + 0.18*wear)
				rough += bubbles * 0.06
				rough += frostDust * 0.45

				crackAO = mainCrack*0.52 + subCrack*0.24
				crackMask = surfaceCrack

			case "pressure-lake":
				// Dark black-ice sheet crisscrossed by razor-sharp spiderwebbing tension/pressure cracks.
				// Use higher frequency for spiderweb pressure network.
				vorWeb := ticrkTileVoronoi(wu, wv, freqFine, seedBase^0xC11)

				primaryW := 0.022 + 0.020*wear
				secondaryW := 0.016 + 0.014*wear
				webW := 0.012 + 0.012*wear

				cMain := 1.0 - ticrkSmoothstep(0.0, primaryW, vorMain.edge)
				cSub := (1.0 - ticrkSmoothstep(0.0, secondaryW, vorSub.edge)) * (0.65 + 0.30*wear)
				cWeb := (1.0 - ticrkSmoothstep(0.0, webW, vorWeb.edge)) * ticrkSmoothstep(0.30, 0.78, midNoise) * (0.40 + 0.55*wear)
				// Soft internal white tension halo just beneath the primary crack plane.
				cHalo := (1.0 - ticrkSmoothstep(0.0, primaryW*2.8, vorDeep.edge)) * 0.42
				surfaceCrack := ticrkClamp(math.Max(cMain, math.Max(cSub*0.85, cWeb*0.75)), 0, 1)

				// Periodic directional micro-skate scratches (strictly 1-periodic integer wave vectors).
				scratches := ticrkPeriodicScratches(u, v, rep, seedBase^0xC22) * (0.35 + 0.65*wear)

				// Mirror-flat ice surface with narrow incised tension seams and shallow skate marks.
				hVal = 0.78 + (macroNoise-0.5)*0.04 + (vorMain.id-0.5)*0.025
				hVal -= cMain * (0.28 + 0.08*wear)
				hVal -= cSub * 0.15
				hVal -= cWeb * 0.08
				hVal -= scratches * 0.045

				// Color: very dark translucent black-ice abyssal blue-black -> sharp white tension cracks.
				abyssDark := ticrkRGB{0.025, 0.065, 0.115}
				lakeMid := ticrkRGB{0.08, 0.18, 0.27}
				tensionWhite := ticrkRGB{0.84, 0.92, 0.99}
				scratchCol := ticrkRGB{0.62, 0.74, 0.84}

				if hasTint {
					abyssDark = ticrkLerpRGB(abyssDark, ticrkScaleRGB(customTint, 0.28), 0.70)
					lakeMid = ticrkLerpRGB(lakeMid, ticrkScaleRGB(customTint, 0.65), 0.75)
				}

				col = ticrkLerpRGB(abyssDark, lakeMid, ticrkClamp(0.25+0.55*macroNoise+(midNoise-0.5)*0.22, 0, 1))
				// Subtle subsurface pressure fracture glow.
				col = ticrkLerpRGB(col, ticrkLerpRGB(lakeMid, tensionWhite, 0.55), cHalo)
				// Sharp white spiderwebbing tension cracks.
				col = ticrkLerpRGB(col, tensionWhite, ticrkClamp(cMain*0.92+cSub*0.72+cWeb*0.58, 0, 1))
				// Fine skate scratches.
				col = ticrkLerpRGB(col, scratchCol, scratches*0.52)

				// Mirror-smooth low roughness on clear black ice; higher along cracks and skate scratches.
				rough = 0.04 + 0.04*fineNoise + 0.06*wear
				rough += surfaceCrack * (0.42 + 0.18*wear)
				rough += scratches * 0.34

				crackAO = cMain*0.42 + cSub*0.22 + cWeb*0.12
				crackMask = surfaceCrack

			default: // "permafrost"
				// Hoarfrost-dusted rough permafrost ice sheet with crystalline snow-packed fracture seams.
				seamW := 0.055 + 0.045*wear
				mainSeam := 1.0 - ticrkSmoothstep(0.0, seamW, vorMain.edge)
				subSeam := (1.0 - ticrkSmoothstep(0.0, seamW*0.70, vorSub.edge)) * (0.55 + 0.35*wear)
				seamMask := ticrkClamp(mainSeam+subSeam*0.70, 0, 1)

				// Broad matte frosted patches contrasting with slick exposed blue-grey ice.
				frostField := macroNoise*0.55 + midNoise*0.30 + fineNoise*0.15
				frostThreshold := 0.56 - 0.30*wear
				frostPatch := ticrkSmoothstep(frostThreshold-0.12, frostThreshold+0.16, frostField)

				// Crystalline hoarfrost micro-glint via high-frequency periodic Voronoi facets.
				vorCrystal := ticrkTileVoronoi(u, v, freqBubbleB, seedBase^0xD11)
				crystalSparkle := ticrkSmoothstep(0.72, 0.98, vorCrystal.id) * (0.5 + 0.5*frostPatch)

				// Snow packed inside fracture seams and piled around seam rims.
				snowPack := ticrkClamp(seamMask*(0.75+0.25*fineNoise)+frostPatch*0.35, 0, 1)

				// Height: exposed ice plates, slightly recessed snow-packed crevices, and crusty frost bumps.
				hVal = 0.54 + (vorMain.id-0.5)*0.16 + (macroNoise-0.5)*0.12
				hVal -= mainSeam * (0.24 + 0.08*wear)
				hVal -= subSeam * 0.12
				// Snow/hoarfrost crust adds granular relief on top of plates and softens seam bottoms.
				hVal += frostPatch * (0.08 + 0.07*fineNoise + 0.04*microNoise)
				hVal += mainSeam * fineNoise * 0.06

				// Color: slick exposed blue-grey ice vs matte crystalline hoarfrost & snow-packed seams.
				iceDark := ticrkRGB{0.24, 0.36, 0.48}
				iceExposed := ticrkRGB{0.40, 0.54, 0.66}
				frostWhite := ticrkRGB{0.82, 0.88, 0.94}
				snowBright := ticrkRGB{0.93, 0.96, 0.99}

				if hasTint {
					iceDark = ticrkLerpRGB(iceDark, ticrkScaleRGB(customTint, 0.55), 0.72)
					iceExposed = ticrkLerpRGB(iceExposed, customTint, 0.75)
				}

				col = ticrkLerpRGB(iceDark, iceExposed, ticrkClamp(0.30+0.55*midNoise+(vorMain.id-0.5)*0.22, 0, 1))
				// Subtle internal fracture tint in exposed ice.
				deepHint := (1.0 - ticrkSmoothstep(0.0, 0.07, vorDeep.edge)) * (1.0 - frostPatch)
				col = ticrkLerpRGB(col, frostWhite, deepHint*0.30)
				// Matte frosted patches.
				col = ticrkLerpRGB(col, frostWhite, frostPatch*(0.74+0.16*fineNoise))
				// Snow-packed fracture seams.
				col = ticrkLerpRGB(col, snowBright, ticrkClamp(seamMask*0.85+crystalSparkle*0.18, 0, 1))

				// Strong roughness contrast: slick exposed blue-grey ice (~0.20-0.30) vs matte frost/snow (~0.74-0.94).
				exposedRough := 0.19 + 0.10*fineNoise + 0.08*wear
				frostRough := 0.76 + 0.14*microNoise + 0.06*wear
				rough = ticrkLerp(exposedRough, frostRough, ticrkClamp(math.Max(frostPatch, snowPack*0.92), 0, 1))

				crackAO = mainSeam*0.44 + subSeam*0.20 + frostPatch*0.08*(1.0-fineNoise)
				crackMask = seamMask
			}

			hVal = ticrkClamp(hVal, 0, 1)
			rough = ticrkClamp(rough, 0.02, 0.98)
			col = ticrkRGB{
				r: ticrkClamp(col.r, 0, 1),
				g: ticrkClamp(col.g, 0, 1),
				b: ticrkClamp(col.b, 0, 1),
			}

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoCrackBuf[idx] = ticrkClamp(crackAO, 0, 1)

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off+0] = ticrkFloatToByte(col.r)
			albedoImg.Pix[off+1] = ticrkFloatToByte(col.g)
			albedoImg.Pix[off+2] = ticrkFloatToByte(col.b)
			albedoImg.Pix[off+3] = 255

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			if crackMask >= 0.35 {
				crackCount++
			}
		}
	}

	normalStrength := 3.2
	if opts.Style == "pressure-lake" {
		normalStrength = 2.4
	} else if opts.Style == "permafrost" {
		normalStrength = 3.8
	}

	normalImg := ticrkBuildNormalMap(heightBuf, w, h, normalStrength)
	aoImg, meanAO := ticrkBuildAOMap(heightBuf, aoCrackBuf, w, h)
	roughImg := ticrkBuildGrayscaleMap(roughBuf, w, h)
	heightImg := ticrkBuildGrayscaleMap(heightBuf, w, h)

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := sumLumaSq*invTotal - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	seamDiff := ticrkComputeSeamlessEdgeDiff(heightImg, albedoImg)

	report := ticrkReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    meanLuma,
		ContrastStdDev:   math.Sqrt(variance),
		MeanHeight:       sumHeight * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           meanAO,
		CrackFraction:    float64(crackCount) * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		report.Size = w
	}

	return &ticrkMaps{
		w:         w,
		h:         h,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}, nil
}

// ticrkPeriodicScratches generates strictly 1-periodic directional micro-skate scratches using integer wave vectors.
func ticrkPeriodicScratches(u, v float64, repeat int, seed uint64) float64 {
	type dirSpec struct {
		kx, ky int
		freq   int
		salt   uint64
	}
	r := repeat
	if r < 1 {
		r = 1
	}
	specs := []dirSpec{
		{kx: 2 * r, ky: 1 * r, freq: 10 * r, salt: 0x101},
		{kx: -1 * r, ky: 3 * r, freq: 12 * r, salt: 0x202},
		{kx: 3 * r, ky: -2 * r, freq: 14 * r, salt: 0x303},
	}

	var acc float64
	for _, s := range specs {
		// Projected coordinate along scratch normal is strictly periodic when kx, ky are integers.
		along := ticrkWrap01(float64(s.kx)*u + float64(s.ky)*v)
		// Slight periodic waviness along the scratch length.
		wobble := (ticrkTileValueNoise(u, v, 2*r, seed^s.salt) - 0.5) * 0.08
		band := ticrkWrap01(along + wobble)

		// Sharp thin scratch lines.
		cellF := band * float64(s.freq)
		cellIdx := int(math.Floor(cellF))
		frac := cellF - float64(cellIdx)
		cellIdx = ticrkMod(cellIdx, s.freq)

		rndPos := ticrkHash01(cellIdx, 0, seed^(s.salt*7))
		rndMask := ticrkHash01(cellIdx, 1, seed^(s.salt*13))
		if rndMask < 0.52 {
			continue
		}
		dist := math.Abs(frac - (0.2 + 0.6*rndPos))
		line := 1.0 - ticrkSmoothstep(0.0, 0.09, dist)
		// Modulate continuity along the scratch with periodic noise so scratches start/stop naturally.
		segMask := ticrkSmoothstep(0.38, 0.72, ticrkTileValueNoise(u, v, 3*r, seed^(s.salt*19)))
		acc = math.Max(acc, line*segMask)
	}
	return ticrkClamp(acc, 0, 1)
}

func ticrkBuildNormalMap(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// Periodic 3x3 Sobel filter for crisp, artifact-free tangent-space normals.
			tl := heightBuf[ym*w+xm]
			t := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			l := heightBuf[y*w+xm]
			r := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			b := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := (tr + 2.0*r + br) - (tl + 2.0*l + bl)
			dy := (bl + 2.0*b + br) - (tl + 2.0*t + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := img.PixOffset(x, y)
			img.Pix[off+0] = ticrkFloatToByte(nx*0.5 + 0.5)
			img.Pix[off+1] = ticrkFloatToByte(ny*0.5 + 0.5)
			img.Pix[off+2] = ticrkFloatToByte(nz*0.5 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func ticrkBuildAOMap(heightBuf, aoCrackBuf []float64, w, h int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sum float64
	rad1 := 1
	rad2 := 3
	if min(w, h) < 32 {
		rad2 = 2
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			// Periodic local neighborhood height average for cavity occlusion.
			var neigh float64
			for _, rad := range []int{rad1, rad2} {
				xm := (x - rad + w) % w
				xp := (x + rad) % w
				ym := (y - rad + h) % h
				yp := (y + rad) % h
				neigh += heightBuf[ym*w+x] + heightBuf[yp*w+x] + heightBuf[y*w+xm] + heightBuf[y*w+xp]
			}
			avgNeigh := neigh / 8.0
			cavity := ticrkClamp((avgNeigh-hc)*2.4, 0, 0.55)
			ao := ticrkClamp(1.0-cavity-aoCrackBuf[idx]*0.55, 0.15, 1.0)
			sum += ao

			bVal := ticrkFloatToByte(ao)
			off := img.PixOffset(x, y)
			img.Pix[off+0] = bVal
			img.Pix[off+1] = bVal
			img.Pix[off+2] = bVal
			img.Pix[off+3] = 255
		}
	}
	return img, sum / float64(w*h)
}

func ticrkBuildGrayscaleMap(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bVal := ticrkFloatToByte(buf[y*w+x])
			off := img.PixOffset(x, y)
			img.Pix[off+0] = bVal
			img.Pix[off+1] = bVal
			img.Pix[off+2] = bVal
			img.Pix[off+3] = 255
		}
	}
	return img
}

func ticrkComputeSeamlessEdgeDiff(heightImg, albedoImg *image.NRGBA) float64 {
	w, h := heightImg.Bounds().Dx(), heightImg.Bounds().Dy()
	if w <= 1 || h <= 1 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		o0 := heightImg.PixOffset(0, y)
		o1 := heightImg.PixOffset(w-1, y)
		sum += math.Abs(float64(heightImg.Pix[o0])-float64(heightImg.Pix[o1])) / 255.0

		a0 := albedoImg.PixOffset(0, y)
		a1 := albedoImg.PixOffset(w-1, y)
		sum += (math.Abs(float64(albedoImg.Pix[a0])-float64(albedoImg.Pix[a1])) +
			math.Abs(float64(albedoImg.Pix[a0+1])-float64(albedoImg.Pix[a1+1])) +
			math.Abs(float64(albedoImg.Pix[a0+2])-float64(albedoImg.Pix[a1+2]))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		o0 := heightImg.PixOffset(x, 0)
		o1 := heightImg.PixOffset(x, h-1)
		sum += math.Abs(float64(heightImg.Pix[o0])-float64(heightImg.Pix[o1])) / 255.0

		a0 := albedoImg.PixOffset(x, 0)
		a1 := albedoImg.PixOffset(x, h-1)
		sum += (math.Abs(float64(albedoImg.Pix[a0])-float64(albedoImg.Pix[a1])) +
			math.Abs(float64(albedoImg.Pix[a0+1])-float64(albedoImg.Pix[a1+1])) +
			math.Abs(float64(albedoImg.Pix[a0+2])-float64(albedoImg.Pix[a1+2]))) / (3.0 * 255.0)
	}
	return sum / float64(2*w+2*h)
}

func ticrkTileVoronoi(u, v float64, period int, seed uint64) ticrkVoronoiSample {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	gx := u * pf
	gy := v * pf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestID float64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ticrkMod(ix+dx, period)
			cy := ticrkMod(iy+dy, period)
			jx := ticrkHash01(cx, cy, seed^0x51A7)
			jy := ticrkHash01(cx, cy, seed^0x9E37)
			px := float64(dx) + 0.12 + 0.76*jx
			py := float64(dy) + 0.12 + 0.76*jy
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = ticrkHash01(cx, cy, seed^0xD4B9)
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return ticrkVoronoiSample{
		f1:   f1,
		f2:   f2,
		edge: f2 - f1,
		id:   bestID,
	}
}

func ticrkTileFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, ampSum float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * ticrkTileValueNoise(u, v, period, seed+uint64(i)*0x9E3779B97F4A7C15)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func ticrkTileValueNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	gx := u * pf
	gy := v * pf
	x0 := int(math.Floor(gx))
	y0 := int(math.Floor(gy))
	fx := gx - float64(x0)
	fy := gy - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := ticrkMod(x0, period)
	iy0 := ticrkMod(y0, period)
	ix1 := ticrkMod(x0+1, period)
	iy1 := ticrkMod(y0+1, period)

	v00 := ticrkHash01(ix0, iy0, seed)
	v10 := ticrkHash01(ix1, iy0, seed)
	v01 := ticrkHash01(ix0, iy1, seed)
	v11 := ticrkHash01(ix1, iy1, seed)

	nx0 := ticrkLerp(v00, v10, sx)
	nx1 := ticrkLerp(v01, v11, sx)
	return ticrkLerp(nx0, nx1, sy)
}

func ticrkHash01(x, y int, seed uint64) float64 {
	h := seed
	h ^= uint64(int64(x)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 30)) * 0x94D049BB133111EB
	h ^= uint64(int64(y)) * 0x2545F4914F6CDD1D
	h = (h ^ (h >> 27)) * 0x9E3779B97F4A7C15
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func ticrkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ticrkWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func ticrkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ticrkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ticrkSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := ticrkClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func ticrkLerpRGB(a, b ticrkRGB, t float64) ticrkRGB {
	t = ticrkClamp(t, 0, 1)
	return ticrkRGB{
		r: ticrkLerp(a.r, b.r, t),
		g: ticrkLerp(a.g, b.g, t),
		b: ticrkLerp(a.b, b.b, t),
	}
}

func ticrkScaleRGB(c ticrkRGB, s float64) ticrkRGB {
	return ticrkRGB{
		r: ticrkClamp(c.r*s, 0, 1),
		g: ticrkClamp(c.g*s, 0, 1),
		b: ticrkClamp(c.b*s, 0, 1),
	}
}

func ticrkFloatToByte(v float64) uint8 {
	v = ticrkClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}
