package texcr

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tcrsvDefaultSize   = 512
	tcrsvMinSize       = 16
	tcrsvMaxSize       = 4096
	tcrsvDefaultStyle  = "amethyst"
	tcrsvDefaultRepeat = 3
	tcrsvMinRepeat     = 1
	tcrsvMaxRepeat     = 16
	tcrsvDefaultWear   = 0.35
	tcrsvMinWear       = 0.0
	tcrsvMaxWear       = 1.0
	tcrsvDefaultSeed   = int64(1)
)

var tcrsvStyles = []string{"amethyst", "mana", "emerald"}

var TexcrystalveinCommand = &clikit.Command{
	Name:    "texcrystalvein",
	Summary: "Synthesize seamless procedural fantasy cave crystal ore vein PBR maps (amethyst geode seam, cyan mana-quartz matrix, emerald cavern pockets)",
	Define:  tcrsvDefine,
}

type tcrsvOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrsvReport struct {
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
	CrystalFraction  float64 `json:"crystalFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrsvResult struct {
	clikit.Result
	tcrsvReport
}

type tcrsvRGB struct {
	r, g, b float64
}

type tcrsvVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	dx     float64
	dy     float64
}

type tcrsvMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tcrsvReport
}

func tcrsvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for synthesized PBR PNG maps (albedo, normal, roughness, ao, height; required)")
	fs.StringVar(&styleStr, "style", tcrsvDefaultStyle, "crystal ore vein `style` ("+strings.Join(tcrsvStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcrsvDefaultSize, tcrsvMinSize, tcrsvMaxSize)
	fs.IntVar(&repeat, "repeat", tcrsvDefaultRepeat, fmt.Sprintf("periodic vein network `repeat` frequency per tile (%d..%d)", tcrsvMinRepeat, tcrsvMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional crystal `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tcrsvDefaultWear, fmt.Sprintf("cavern dust, crystal chipping, and rock erosion `wear` (%g..%g)", tcrsvMinWear, tcrsvMaxWear))
	fs.Int64Var(&seed, "seed", tcrsvDefaultSeed, "deterministic integer `seed` for fractures, veins, and crystal facets")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex crystalvein takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex crystalvein requires -o <directory>")
		}

		style, err := tcrsvParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcrsvCheckIntRange("repeat", repeat, tcrsvMinRepeat, tcrsvMaxRepeat); err != nil {
			return err
		}
		if err := tcrsvCheckFloatRange("wear", wear, tcrsvMinWear, tcrsvMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tcrsvParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tcrsvOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcrsvGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tcrsvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcrystalvein"},
			tcrsvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, crystal=%.3f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.CrystalFraction, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrsvParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tcrsvStyles {
		if v == valid {
			return v, nil
		}
	}
	return "", fmt.Errorf("expected %s, got %q", strings.Join(tcrsvStyles, ", "), s)
}

func tcrsvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrsvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcrsvParseHexColor(s string) (tcrsvRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tcrsvRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcrsvRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tcrsvRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tcrsvGenerateFiles(opts tcrsvOptions) (tcrsvReport, error) {
	maps, err := tcrsvSynthesize(opts)
	if err != nil {
		return tcrsvReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tcrsvReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughnessPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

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
		if err := tcrsvWritePNG(out.path, out.img); err != nil {
			return tcrsvReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tcrsvWritePNG(path string, img image.Image) error {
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

func tcrsvSynthesize(opts tcrsvOptions) (*tcrsvMaps, error) {
	width, height := opts.Width, opts.Height
	total := width * height

	hasTint := false
	var tintCol tcrsvRGB
	if opts.Tint != "" {
		c, err := tcrsvParseHexColor(opts.Tint)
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
	facetNXBuf := make([]float64, total)
	facetNYBuf := make([]float64, total)
	facetWtBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))

	var (
		sumLuma       float64
		sumLumaSq     float64
		sumHeight     float64
		sumRough      float64
		crystalPixels int
	)

	// Scale lattice periods proportionally with repeat so veins and facets tile cleanly.
	veinP1 := max(1, rep)
	veinP2 := max(2, rep*2)
	rockP := max(2, rep*2)
	facetP1 := max(4, rep*5)
	facetP2 := max(6, rep*9)

	for y := 0; y < height; y++ {
		v := float64(y) / float64(height)
		for x := 0; x < width; x++ {
			u := float64(x) / float64(width)
			idx := y*width + x

			// Periodic domain warp for organic branching fissures and metamorphic rock strata.
			warpU1 := (tcrsvTileFBM(u, v, veinP1*2, veinP1*2, 4, seedBase^0x101) - 0.5) * 0.14
			warpV1 := (tcrsvTileFBM(u, v, veinP1*2, veinP1*2, 4, seedBase^0x202) - 0.5) * 0.14
			wu := tcrsvWrap01(u + warpU1)
			wv := tcrsvWrap01(v + warpV1)

			// Secondary fine warp for jagged crystal seam walls.
			warpU2 := (tcrsvTileFBM(u, v, veinP2*2, veinP2*2, 3, seedBase^0x303) - 0.5) * 0.045
			warpV2 := (tcrsvTileFBM(u, v, veinP2*2, veinP2*2, 3, seedBase^0x404) - 0.5) * 0.045
			wu2 := tcrsvWrap01(u + warpU1*0.65 + warpU2)
			wv2 := tcrsvWrap01(v + warpV1*0.65 + warpV2)

			// Primary and tributary branching vein networks via warped Voronoi cell boundaries.
			vein1 := tcrsvTileVoronoi(wu, wv, veinP1, veinP1, seedBase^0x505)
			vein2 := tcrsvTileVoronoi(wu2, wv2, veinP2, veinP2, seedBase^0x606)

			// Multi-scale periodic rock noise fields.
			macroRock := tcrsvTileFBM(u, v, rockP, rockP, 4, seedBase^0x707)
			strataNoise := tcrsvTileRidged(wu, wv, rockP*2, rockP, 4, seedBase^0x808)
			detailRock := tcrsvTileFBM(u, v, rockP*4, rockP*4, 4, seedBase^0x909)
			microNoise := tcrsvTileFBM(u, v, rockP*8, rockP*8, 3, seedBase^0xA0A)
			dustNoise := tcrsvTileFBM(u, v, rockP*3, rockP*3, 4, seedBase^0xB0B)

			// Host rock fractured slabs.
			rockSlab := tcrsvTileVoronoi(wu2, wv2, rockP*2, rockP*2, seedBase^0xC0C)
			rockCrack := 1.0 - tcrsvSmoothstep(0.015, 0.085, rockSlab.edge)

			// Faceted prismatic crystal clusters inside veins and pockets.
			cryst1 := tcrsvTileVoronoi(wu2, wv2, facetP1, facetP1, seedBase^0xD0D)
			cryst2 := tcrsvTileVoronoi(u, v, facetP2, facetP2, seedBase^0xE0E)

			// Sharp prismatic crystal facet profile: peaked pyramid per Voronoi cell with crisp ridge edges.
			facetPeak1 := tcrsvClamp(1.0-cryst1.f1*1.35, 0, 1)
			facetRidge1 := 1.0 - tcrsvSmoothstep(0.01, 0.14, cryst1.edge)
			facetPeak2 := tcrsvClamp(1.0-cryst2.f1*1.45, 0, 1)
			facetRidge2 := 1.0 - tcrsvSmoothstep(0.01, 0.16, cryst2.edge)

			// Deterministic per-facet tilt vector for crisp mineral cleavage normal shading.
			facetAng := cryst1.cellID * 2.0 * math.Pi
			tiltMag := 0.45 + 0.55*tcrsvHash1D(uint64(cryst1.cellID*1000003)^seedBase^0xF0F)
			cleaveNX := math.Cos(facetAng)*tiltMag*0.65 - cryst1.dx*1.15
			cleaveNY := math.Sin(facetAng)*tiltMag*0.65 - cryst1.dy*1.15

			// Modulate vein width organically so seams pinch and swell into crystal pockets.
			pocketMod := tcrsvTileFBM(u, v, veinP1*2, veinP1*2, 3, seedBase^0x1111)

			var (
				col         tcrsvRGB
				hVal        float64
				rough       float64
				aoBias      float64
				crystalMask float64
				facetWeight float64
			)

			switch opts.Style {
			case "amethyst":
				// Branching geode seam with packed violet-purple prismatic clusters.
				mainWidth := 0.11 + 0.08*pocketMod
				branchWidth := 0.055 + 0.04*macroRock
				mainVein := 1.0 - tcrsvSmoothstep(mainWidth*0.42, mainWidth, vein1.edge)
				branchVein := (1.0 - tcrsvSmoothstep(branchWidth*0.35, branchWidth, vein2.edge)) * tcrsvSmoothstep(0.32, 0.72, pocketMod)
				veinMask := tcrsvClamp(math.Max(mainVein, branchVein*0.88), 0, 1)

				// Geode chalcedony rind framing the amethyst cavity.
				rimOuter := 1.0 - tcrsvSmoothstep(mainWidth*0.85, mainWidth*1.55, vein1.edge)
				rimMask := tcrsvClamp(rimOuter*(1.0-veinMask*0.85), 0, 1)

				// Crystal clusters fill the vein core.
				crystalMask = tcrsvSmoothstep(0.22, 0.62, veinMask*(0.72+0.45*facetPeak1))

				// Fractured dark volcanic basalt host rock.
				rockDark := tcrsvRGB{0.08, 0.08, 0.10}
				rockMid := tcrsvRGB{0.15, 0.14, 0.17}
				rockLight := tcrsvRGB{0.23, 0.21, 0.25}
				rockCol := tcrsvLerpRGB(rockDark, rockMid, tcrsvClamp(macroRock*0.6+strataNoise*0.4, 0, 1))
				rockCol = tcrsvLerpRGB(rockCol, rockLight, detailRock*0.35*(1.0-rockCrack))
				rockCol = tcrsvLerpRGB(rockCol, tcrsvRGB{0.04, 0.04, 0.05}, rockCrack*0.72)

				// Dusty lavender-grey quartz rind around the seam.
				rindCol := tcrsvLerpRGB(tcrsvRGB{0.27, 0.24, 0.31}, tcrsvRGB{0.44, 0.39, 0.49}, detailRock*0.7+microNoise*0.3)
				col = tcrsvLerpRGB(rockCol, rindCol, rimMask*0.78)

				// Faceted violet-purple amethyst clusters.
				deepAmethyst := tcrsvRGB{0.24, 0.06, 0.44}
				midAmethyst := tcrsvRGB{0.50, 0.18, 0.76}
				brightAmethyst := tcrsvRGB{0.78, 0.46, 0.98}
				glintAmethyst := tcrsvRGB{0.93, 0.80, 1.00}
				if hasTint {
					deepAmethyst, midAmethyst, brightAmethyst, glintAmethyst = tcrsvBuildCrystalPalette(tintCol)
				}

				facetTone := tcrsvClamp(0.25+0.45*facetPeak1+0.25*cryst1.cellID+0.15*facetPeak2-0.12*wear*dustNoise, 0, 1)
				crystCol := tcrsvLerpRGB(deepAmethyst, midAmethyst, tcrsvSmoothstep(0.0, 0.55, facetTone))
				crystCol = tcrsvLerpRGB(crystCol, brightAmethyst, tcrsvSmoothstep(0.45, 0.92, facetTone))
				crystCol = tcrsvLerpRGB(crystCol, glintAmethyst, tcrsvClamp(facetRidge1*0.65+facetRidge2*0.35, 0, 0.85))
				// Subtle dark shadow in deep crystal interstitial pockets.
				crystCol = tcrsvLerpRGB(crystCol, tcrsvRGB{0.10, 0.03, 0.18}, (1.0-facetPeak1)*0.42)

				col = tcrsvLerpRGB(col, crystCol, crystalMask)

				// Wear adds mineral dust in crevices and light edge frosting on crystal ridges.
				dust := tcrsvClamp((dustNoise*0.65+rockCrack*0.45)*wear*(1.0-crystalMask*0.7), 0, 0.75)
				col = tcrsvLerpRGB(col, tcrsvRGB{0.29, 0.27, 0.26}, dust*0.52)
				frost := facetRidge1 * wear * crystalMask * 0.45
				col = tcrsvLerpRGB(col, tcrsvRGB{0.82, 0.76, 0.88}, frost)

				// Heightfield: rugged volcanic rock split by sunken seam wall with protruding crystal prisms.
				rockH := 0.52 + 0.16*(macroRock-0.5) + 0.12*(strataNoise-0.5) + 0.06*(detailRock-0.5) - rockCrack*0.18 - wear*0.04*(1.0-microNoise)
				seamCut := -rimMask*0.06 - veinMask*0.16
				crystH := crystalMask * (0.20 + 0.28*facetPeak1 + 0.08*facetPeak2 - facetRidge1*0.04 - wear*0.03*microNoise)
				hVal = rockH + seamCut + crystH

				// Strong specular contrast: matte volcanic rock (0.80..0.96) vs ultra-glossy amethyst (0.08..0.22).
				rockRough := 0.84 + 0.09*(detailRock-0.5) + 0.06*rockCrack + 0.06*wear*dustNoise
				rimRough := 0.62 + 0.12*(detailRock-0.5) + 0.08*wear
				crystRough := 0.09 + 0.07*(1.0-facetPeak1) + 0.14*wear*(0.4+0.6*facetRidge1)
				rough = tcrsvLerp(rockRough, rimRough, rimMask*0.75)
				rough = tcrsvLerp(rough, crystRough, crystalMask)

				aoBias = rockCrack*0.48 + veinMask*(1.0-crystalMask*0.65)*0.55 + rimMask*0.18 + (1.0-facetPeak1)*crystalMask*0.26
				facetWeight = crystalMask * 0.85

			case "mana":
				// Ancient dungeon slate interlaced with luminous electric-cyan mana-quartz veins and glow halos.
				mainWidth := 0.095 + 0.065*pocketMod
				branchWidth := 0.065 + 0.04*strataNoise
				mainVein := 1.0 - tcrsvSmoothstep(mainWidth*0.35, mainWidth, vein1.edge)
				branchVein := (1.0 - tcrsvSmoothstep(branchWidth*0.30, branchWidth, vein2.edge)) * (0.55 + 0.45*pocketMod)
				veinMask := tcrsvClamp(math.Max(mainVein, branchVein*0.92), 0, 1)

				// Luminous glow halo bleeding outward along fissures.
				halo1 := 1.0 - tcrsvSmoothstep(mainWidth*0.60, mainWidth*2.35, vein1.edge)
				halo2 := (1.0 - tcrsvSmoothstep(branchWidth*0.50, branchWidth*2.10, vein2.edge)) * 0.72
				haloMask := tcrsvClamp(math.Max(halo1, halo2)*(1.0-veinMask*0.5), 0, 1)

				crystalMask = tcrsvSmoothstep(0.20, 0.58, veinMask*(0.78+0.40*facetPeak1))

				// Ancient dungeon blue-grey slate with layered cleavage.
				slateDark := tcrsvRGB{0.08, 0.10, 0.14}
				slateMid := tcrsvRGB{0.15, 0.18, 0.23}
				slateLight := tcrsvRGB{0.23, 0.27, 0.33}
				rockCol := tcrsvLerpRGB(slateDark, slateMid, tcrsvClamp(strataNoise*0.65+macroRock*0.35, 0, 1))
				rockCol = tcrsvLerpRGB(rockCol, slateLight, detailRock*0.32*(1.0-rockCrack))
				rockCol = tcrsvLerpRGB(rockCol, tcrsvRGB{0.04, 0.05, 0.08}, rockCrack*0.75)

				// Electric-cyan mana-quartz palette & glow halo.
				deepMana := tcrsvRGB{0.05, 0.42, 0.58}
				midMana := tcrsvRGB{0.12, 0.78, 0.94}
				brightMana := tcrsvRGB{0.52, 0.95, 1.00}
				coreMana := tcrsvRGB{0.88, 0.99, 1.00}
				haloCol := tcrsvRGB{0.09, 0.54, 0.68}
				if hasTint {
					deepMana, midMana, brightMana, coreMana = tcrsvBuildCrystalPalette(tintCol)
					haloCol = tcrsvRGB{tintCol.r * 0.65, tintCol.g * 0.65, tintCol.b * 0.65}
				}

				// Blend luminous cyan glow halo onto adjacent slate walls.
				glowAmt := haloMask * (0.52 + 0.30*microNoise) * (1.0 - wear*0.25)
				col = tcrsvLerpRGB(rockCol, haloCol, tcrsvClamp(glowAmt, 0, 0.78))

				// Sharp angular glowing mana-quartz ridges.
				ridgeCore := tcrsvSmoothstep(0.42, 0.95, veinMask)
				facetTone := tcrsvClamp(0.28+0.42*facetPeak1+0.20*cryst1.cellID+0.25*ridgeCore, 0, 1)
				crystCol := tcrsvLerpRGB(deepMana, midMana, tcrsvSmoothstep(0.0, 0.45, facetTone))
				crystCol = tcrsvLerpRGB(crystCol, brightMana, tcrsvSmoothstep(0.40, 0.85, facetTone))
				crystCol = tcrsvLerpRGB(crystCol, coreMana, tcrsvClamp(facetRidge1*0.60+ridgeCore*0.48, 0, 0.92))

				col = tcrsvLerpRGB(col, crystCol, crystalMask)

				// Ancient dungeon soot and chipped quartz frost from wear.
				soot := tcrsvClamp((dustNoise*0.6+rockCrack*0.5)*wear*(1.0-crystalMask*0.85), 0, 0.70)
				col = tcrsvLerpRGB(col, tcrsvRGB{0.11, 0.12, 0.13}, soot*0.55)

				// Heightfield: layered slate broken by sharp angular protruding mana ridges.
				rockH := 0.48 + 0.15*(strataNoise-0.5) + 0.12*(macroRock-0.5) + 0.05*(detailRock-0.5) - rockCrack*0.16
				fissureCut := -haloMask*0.04 - veinMask*0.12
				crystH := crystalMask * (0.24 + 0.30*facetPeak1 + 0.10*facetRidge1 + 0.06*facetPeak2 - wear*0.03*microNoise)
				hVal = rockH + fissureCut + crystH

				rockRough := 0.80 + 0.10*(detailRock-0.5) + 0.07*rockCrack + 0.07*wear*dustNoise
				crystRough := 0.07 + 0.06*(1.0-facetPeak1) + 0.13*wear*(0.35+0.65*facetRidge1)
				rough = tcrsvLerp(rockRough, rockRough*0.78, haloMask*0.45)
				rough = tcrsvLerp(rough, crystRough, crystalMask)

				aoBias = rockCrack*0.45 + veinMask*(1.0-crystalMask*0.75)*0.40 + (1.0-facetPeak1)*crystalMask*0.18
				facetWeight = crystalMask * 0.92

			case "emerald":
				// Rugged cavern schist laced with deep forest-emerald crystal pockets and pale white calcite rims.
				// Combine seam veins with rounded pocket nodes where emerald clusters form.
				pocketField := 1.0 - tcrsvSmoothstep(0.14, 0.38, vein1.f1)
				seamField := (1.0 - tcrsvSmoothstep(0.035, 0.105, vein1.edge)) * (0.55 + 0.45*pocketMod)
				subPocket := (1.0 - tcrsvSmoothstep(0.10, 0.28, vein2.f1)) * tcrsvSmoothstep(0.42, 0.78, macroRock)
				veinMask := tcrsvClamp(math.Max(math.Max(pocketField, seamField*0.85), subPocket*0.85), 0, 1)

				// Pale white/cream calcite rim collar bordering every emerald pocket and seam.
				calcitePocket := 1.0 - tcrsvSmoothstep(0.28, 0.49, vein1.f1)
				calciteSeam := 1.0 - tcrsvSmoothstep(0.08, 0.17, vein1.edge)
				calciteOuter := tcrsvClamp(math.Max(calcitePocket, calciteSeam*0.85), 0, 1)
				calciteMask := tcrsvClamp(calciteOuter*(1.0-tcrsvSmoothstep(0.25, 0.65, veinMask)), 0, 1)

				crystalMask = tcrsvSmoothstep(0.26, 0.64, veinMask*(0.74+0.42*facetPeak1))

				// Rugged cavern schist with olive-charcoal metamorphic banding.
				schistDark := tcrsvRGB{0.09, 0.11, 0.10}
				schistMid := tcrsvRGB{0.17, 0.19, 0.17}
				schistLight := tcrsvRGB{0.26, 0.28, 0.25}
				rockCol := tcrsvLerpRGB(schistDark, schistMid, tcrsvClamp(strataNoise*0.58+macroRock*0.42, 0, 1))
				rockCol = tcrsvLerpRGB(rockCol, schistLight, detailRock*0.38*(1.0-rockCrack))
				rockCol = tcrsvLerpRGB(rockCol, tcrsvRGB{0.05, 0.06, 0.05}, rockCrack*0.72)

				// Pale white-cream calcite mineral rim.
				calciteCol := tcrsvLerpRGB(tcrsvRGB{0.68, 0.71, 0.66}, tcrsvRGB{0.86, 0.88, 0.83}, detailRock*0.6+microNoise*0.4)
				calciteCol = tcrsvLerpRGB(calciteCol, tcrsvRGB{0.52, 0.54, 0.49}, wear*dustNoise*0.55)
				col = tcrsvLerpRGB(rockCol, calciteCol, calciteMask*0.88)

				// Deep forest-emerald faceted crystal pockets.
				deepEmerald := tcrsvRGB{0.03, 0.24, 0.12}
				midEmerald := tcrsvRGB{0.09, 0.54, 0.27}
				brightEmerald := tcrsvRGB{0.22, 0.78, 0.42}
				glintEmerald := tcrsvRGB{0.68, 0.96, 0.76}
				if hasTint {
					deepEmerald, midEmerald, brightEmerald, glintEmerald = tcrsvBuildCrystalPalette(tintCol)
				}

				facetTone := tcrsvClamp(0.22+0.46*facetPeak1+0.26*cryst1.cellID+0.14*facetPeak2-0.10*wear*dustNoise, 0, 1)
				crystCol := tcrsvLerpRGB(deepEmerald, midEmerald, tcrsvSmoothstep(0.0, 0.52, facetTone))
				crystCol = tcrsvLerpRGB(crystCol, brightEmerald, tcrsvSmoothstep(0.45, 0.90, facetTone))
				crystCol = tcrsvLerpRGB(crystCol, glintEmerald, tcrsvClamp(facetRidge1*0.62+facetRidge2*0.32, 0, 0.82))
				crystCol = tcrsvLerpRGB(crystCol, tcrsvRGB{0.02, 0.10, 0.05}, (1.0-facetPeak1)*0.40)

				col = tcrsvLerpRGB(col, crystCol, crystalMask)

				// Cavern clay/dust in rock crevices.
				dust := tcrsvClamp((dustNoise*0.62+rockCrack*0.45)*wear*(1.0-crystalMask*0.75), 0, 0.72)
				col = tcrsvLerpRGB(col, tcrsvRGB{0.27, 0.25, 0.21}, dust*0.48)

				// Heightfield: rough schist, raised calcite lip, recessed pocket with crisp faceted emeralds.
				rockH := 0.50 + 0.16*(strataNoise-0.5) + 0.14*(macroRock-0.5) + 0.06*(detailRock-0.5) - rockCrack*0.18
				calciteLip := calciteMask * (0.06 + 0.04*detailRock)
				pocketCut := -veinMask * 0.14
				crystH := crystalMask * (0.22 + 0.28*facetPeak1 + 0.09*facetPeak2 - facetRidge1*0.03 - wear*0.03*microNoise)
				hVal = rockH + calciteLip + pocketCut + crystH

				rockRough := 0.83 + 0.10*(detailRock-0.5) + 0.06*rockCrack + 0.07*wear*dustNoise
				calciteRough := 0.54 + 0.12*(detailRock-0.5) + 0.10*wear
				crystRough := 0.10 + 0.08*(1.0-facetPeak1) + 0.14*wear*(0.4+0.6*facetRidge1)
				rough = tcrsvLerp(rockRough, calciteRough, calciteMask*0.85)
				rough = tcrsvLerp(rough, crystRough, crystalMask)

				aoBias = rockCrack*0.46 + veinMask*(1.0-crystalMask*0.62)*0.52 + calciteMask*0.14 + (1.0-facetPeak1)*crystalMask*0.28
				facetWeight = crystalMask * 0.95
			}

			hVal = tcrsvClamp(hVal, 0, 1)
			rough = tcrsvClamp(rough, 0.05, 0.98)
			aoBias = tcrsvClamp(aoBias, 0, 0.85)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias
			facetNXBuf[idx] = cleaveNX
			facetNYBuf[idx] = cleaveNY
			facetWtBuf[idx] = facetWeight

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			if crystalMask >= 0.35 {
				crystalPixels++
			}

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tcrsvToByte(col.r)
			albedoImg.Pix[off+1] = tcrsvToByte(col.g)
			albedoImg.Pix[off+2] = tcrsvToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel + faceted mineral cleavage tilt.
	normalImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	normStrX := tcrsvClamp(3.6*(float64(width)/256.0), 1.4, 10.0)
	normStrY := tcrsvClamp(3.6*(float64(height)/256.0), 1.4, 10.0)

	for y := 0; y < height; y++ {
		ym := (y - 1 + height) % height
		yp := (y + 1) % height
		for x := 0; x < width; x++ {
			xm := (x - 1 + width) % width
			xp := (x + 1) % width
			idx := y*width + x

			tl := heightBuf[ym*width+xm]
			tc := heightBuf[ym*width+x]
			tr := heightBuf[ym*width+xp]
			ml := heightBuf[y*width+xm]
			mr := heightBuf[y*width+xp]
			bl := heightBuf[yp*width+xm]
			bc := heightBuf[yp*width+x]
			br := heightBuf[yp*width+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normStrX
			ny := -dy * normStrY
			if w := facetWtBuf[idx]; w > 0.001 {
				nx += facetNXBuf[idx] * w * 0.85
				ny += facetNYBuf[idx] * w * 0.85
			}
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = tcrsvToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tcrsvToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tcrsvToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion, roughness, and height PNGs.
	aoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	heightImg := image.NewNRGBA(image.Rect(0, 0, width, height))

	aoStep1 := max(1, min(width, height)/64)
	aoStep2 := max(2, min(width, height)/24)
	var sumAO float64

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := y*width + x
			hc := heightBuf[idx]

			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				xm := (x - step + width) % width
				xp := (x + step) % width
				ym := (y - step + height) % height
				yp := (y + step) % height

				ring := (heightBuf[y*width+xm] + heightBuf[y*width+xp] +
					heightBuf[ym*width+x] + heightBuf[yp*width+x] +
					heightBuf[ym*width+xm] + heightBuf[ym*width+xp] +
					heightBuf[yp*width+xm] + heightBuf[yp*width+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tcrsvClamp(1.0-occ*1.65-aoBiasBuf[idx]*0.48, 0.10, 1.0)
			sumAO += aoVal

			tcrsvSetGray(aoImg, x, y, aoVal)
			tcrsvSetGray(roughImg, x, y, roughBuf[idx])
			tcrsvSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tcrsvSeamlessEdgeDiff(albedoImg)

	report := tcrsvReport{
		Resolution:       [2]int{width, height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tcrsvRound4(meanLuma),
		ContrastStdDev:   tcrsvRound4(math.Sqrt(variance)),
		MeanHeight:       tcrsvRound4(sumHeight * invN),
		MeanRoughness:    tcrsvRound4(sumRough * invN),
		MeanAO:           tcrsvRound4(sumAO * invN),
		CrystalFraction:  tcrsvRound4(float64(crystalPixels) * invN),
		SeamlessEdgeDiff: tcrsvRound4(seamDiff),
	}
	if width == height {
		report.Size = width
	}

	return &tcrsvMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}, nil
}

// tcrsvBuildCrystalPalette derives a 4-stop shaded crystal ramp from a custom hex tint.
func tcrsvBuildCrystalPalette(base tcrsvRGB) (deep, mid, bright, glint tcrsvRGB) {
	deep = tcrsvRGB{
		r: tcrsvClamp(base.r*0.36, 0, 1),
		g: tcrsvClamp(base.g*0.36, 0, 1),
		b: tcrsvClamp(base.b*0.36, 0, 1),
	}
	mid = base
	bright = tcrsvRGB{
		r: tcrsvClamp(base.r*0.62+0.38, 0, 1),
		g: tcrsvClamp(base.g*0.62+0.38, 0, 1),
		b: tcrsvClamp(base.b*0.62+0.38, 0, 1),
	}
	glint = tcrsvRGB{
		r: tcrsvClamp(base.r*0.25+0.75, 0, 1),
		g: tcrsvClamp(base.g*0.25+0.75, 0, 1),
		b: tcrsvClamp(base.b*0.25+0.75, 0, 1),
	}
	return deep, mid, bright, glint
}

// tcrsvSeamlessEdgeDiff computes mean normalized RGB difference across opposite tile edges.
func tcrsvSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		sum += math.Abs(float64(img.Pix[o0]) - float64(img.Pix[o1]))
		sum += math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
		sum += math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		sum += math.Abs(float64(img.Pix[o0]) - float64(img.Pix[o1]))
		sum += math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
		sum += math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	}
	return sum / (float64(w+h) * 3.0 * 255.0)
}

// tcrsvTileFBM evaluates strictly periodic 2D fractional Brownian motion on [0, 1)^2.
func tcrsvTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for o := 0; o < octaves; o++ {
		sum += amp * tcrsvTileValueNoise(u, v, fx, fy, seed+uint64(o)*0x9E3779B97F4A7C15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

// tcrsvTileRidged evaluates periodic ridged multifractal noise for rock strata and fractures.
func tcrsvTileRidged(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for o := 0; o < octaves; o++ {
		n := tcrsvTileValueNoise(u, v, fx, fy, seed+uint64(o)*0xA5A5A5A5A5A5A5A5)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tcrsvTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tcrsvPosMod(x0, px)
	ix1 := tcrsvPosMod(x0+1, px)
	iy0 := tcrsvPosMod(y0, py)
	iy1 := tcrsvPosMod(y0+1, py)

	n00 := tcrsvHash2D(ix0, iy0, seed)
	n10 := tcrsvHash2D(ix1, iy0, seed)
	n01 := tcrsvHash2D(ix0, iy1, seed)
	n11 := tcrsvHash2D(ix1, iy1, seed)

	nx0 := n00 + sx*(n10-n00)
	nx1 := n01 + sx*(n11-n01)
	return nx0 + sy*(nx1-nx0)
}

// tcrsvTileVoronoi evaluates strictly periodic 2D Voronoi returning F1, F2, edge distance, cell ID, and offset vector.
func tcrsvTileVoronoi(u, v float64, px, py int, seed uint64) tcrsvVoronoiSample {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))

	d1 := 1e9
	d2 := 1e9
	var bestID, bestDX, bestDY float64

	for oy := -1; oy <= 1; oy++ {
		ny := cy + oy
		wy := tcrsvPosMod(ny, py)
		for ox := -1; ox <= 1; ox++ {
			nx := cx + ox
			wx := tcrsvPosMod(nx, px)

			jx := 0.12 + 0.76*tcrsvHash2D(wx, wy, seed^0x1111111111111111)
			jy := 0.12 + 0.76*tcrsvHash2D(wx, wy, seed^0x2222222222222222)
			dx := (float64(nx) + jx) - x
			dy := (float64(ny) + jy) - y
			dist := math.Hypot(dx, dy)

			if dist < d1 {
				d2 = d1
				d1 = dist
				bestID = tcrsvHash2D(wx, wy, seed^0x3333333333333333)
				bestDX = dx
				bestDY = dy
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	return tcrsvVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: bestID,
		dx:     bestDX,
		dy:     bestDY,
	}
}

func tcrsvHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	return tcrsvHash1D(h)
}

func tcrsvHash1D(h uint64) float64 {
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrsvPosMod(v, m int) int {
	r := v % m
	if r < 0 {
		r += m
	}
	return r
}

func tcrsvWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1.0
	}
	return x
}

func tcrsvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrsvLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrsvLerpRGB(a, b tcrsvRGB, t float64) tcrsvRGB {
	t = tcrsvClamp(t, 0, 1)
	return tcrsvRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrsvSmoothstep(e0, e1, x float64) float64 {
	if e1 == e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tcrsvClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tcrsvToByte(v float64) uint8 {
	v = tcrsvClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tcrsvSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tcrsvToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tcrsvRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
