package texco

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
	tcrtmDefaultSize   = 512
	tcrtmMinSize       = 16
	tcrtmMaxSize       = 4096
	tcrtmDefaultRepeat = 3
	tcrtmMinRepeat     = 1
	tcrtmMaxRepeat     = 32
	tcrtmDefaultStyle  = "pro"
	tcrtmDefaultWear   = 0.25
	tcrtmMinWear       = 0.0
	tcrtmMaxWear       = 1.0
	tcrtmDefaultSeed   = int64(42)
)

var tcrtmStyles = []string{"pro", "gym", "vintage"}

var TexcourtmapleCommand = &clikit.Command{
	Name:    "texcourtmaple",
	Summary: "Generate seamless procedural hardwood maple basketball court, multi-sport gym strip, and vintage scuffed school gym PBR texture sets",
	Define:  tcrtmDefine,
}

type tcrtmOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrtmReport struct {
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
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	PaintFraction    float64 `json:"paintFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrtmResult struct {
	clikit.Result
	tcrtmReport
}

type tcrtmRGB struct {
	r, g, b float64
}

type tcrtmMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tcrtmReport
}

type tcrtmStyleSpec struct {
	stripsPerRepeat int
	jointsPerRepeat int
	seamWidthV      float64
	bevelWidthV     float64
	seamWidthU      float64
	bevelWidthU     float64
	woodLight       tcrtmRGB
	woodMid         tcrtmRGB
	woodDark        tcrtmRGB
	grainDark       tcrtmRGB
	seamColor       tcrtmRGB
	baseRoughness   float64
	seamRoughness   float64
	normalStrength  float64
	aoStrength      float64
	toneSpread      float64
}

func tcrtmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tcrtmDefaultStyle, "maple court flooring `style` (pro, gym, vintage)")
	size := clikit.SizeVar(fs, tcrtmDefaultSize, tcrtmMinSize, tcrtmMaxSize)
	fs.IntVar(&repeat, "repeat", tcrtmDefaultRepeat, fmt.Sprintf("maple strip tile `repeat` factor (%d..%d)", tcrtmMinRepeat, tcrtmMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional wood base `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tcrtmDefaultWear, fmt.Sprintf("scuffing, varnish dulling, and traffic `wear` (%g..%g)", tcrtmMinWear, tcrtmMaxWear))
	fs.Int64Var(&seed, "seed", tcrtmDefaultSeed, "deterministic integer `seed` for board tone, grain, and scuffs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex courtmaple takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex courtmaple requires -o <directory>")
		}

		style, err := tcrtmParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcrtmCheckIntRange("repeat", repeat, tcrtmMinRepeat, tcrtmMaxRepeat); err != nil {
			return err
		}
		if err := tcrtmCheckFloatRange("wear", wear, tcrtmMinWear, tcrtmMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tcrtmParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tcrtmOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcrtmGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tcrtmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcourtmaple"},
			tcrtmReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, luma=%.4f, rough=%.4f, ao=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.MeanLuminance, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrtmParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "pro", "gym", "vintage":
		return v, nil
	default:
		return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tcrtmStyles, ", "), s)
	}
}

func tcrtmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrtmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcrtmParseHexColor(s string) (tcrtmRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tcrtmRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcrtmRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tcrtmRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tcrtmStyleConfig(style string) tcrtmStyleSpec {
	switch style {
	case "gym":
		return tcrtmStyleSpec{
			stripsPerRepeat: 7,
			jointsPerRepeat: 2,
			seamWidthV:      0.036,
			bevelWidthV:     0.055,
			seamWidthU:      0.012,
			bevelWidthU:     0.022,
			woodLight:       tcrtmRGB{0.87, 0.72, 0.49},
			woodMid:         tcrtmRGB{0.78, 0.60, 0.36},
			woodDark:        tcrtmRGB{0.66, 0.47, 0.26},
			grainDark:       tcrtmRGB{0.54, 0.36, 0.18},
			seamColor:       tcrtmRGB{0.26, 0.18, 0.10},
			baseRoughness:   0.23,
			seamRoughness:   0.68,
			normalStrength:  2.2,
			aoStrength:      0.42,
			toneSpread:      0.85,
		}
	case "vintage":
		return tcrtmStyleSpec{
			stripsPerRepeat: 5,
			jointsPerRepeat: 2,
			seamWidthV:      0.060,
			bevelWidthV:     0.090,
			seamWidthU:      0.020,
			bevelWidthU:     0.034,
			woodLight:       tcrtmRGB{0.76, 0.52, 0.25},
			woodMid:         tcrtmRGB{0.64, 0.40, 0.17},
			woodDark:        tcrtmRGB{0.49, 0.28, 0.11},
			grainDark:       tcrtmRGB{0.34, 0.18, 0.06},
			seamColor:       tcrtmRGB{0.16, 0.09, 0.04},
			baseRoughness:   0.36,
			seamRoughness:   0.85,
			normalStrength:  3.0,
			aoStrength:      0.62,
			toneSpread:      1.0,
		}
	default: // "pro"
		return tcrtmStyleSpec{
			stripsPerRepeat: 8,
			jointsPerRepeat: 2,
			seamWidthV:      0.028,
			bevelWidthV:     0.042,
			seamWidthU:      0.010,
			bevelWidthU:     0.018,
			woodLight:       tcrtmRGB{0.92, 0.80, 0.59},
			woodMid:         tcrtmRGB{0.85, 0.69, 0.45},
			woodDark:        tcrtmRGB{0.75, 0.57, 0.34},
			grainDark:       tcrtmRGB{0.63, 0.44, 0.24},
			seamColor:       tcrtmRGB{0.34, 0.24, 0.14},
			baseRoughness:   0.09,
			seamRoughness:   0.46,
			normalStrength:  1.6,
			aoStrength:      0.28,
			toneSpread:      0.72,
		}
	}
}

func tcrtmGenerateFiles(opts tcrtmOptions) (tcrtmReport, error) {
	maps, err := tcrtmSynthesize(opts)
	if err != nil {
		return tcrtmReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tcrtmReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	writes := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, w := range writes {
		if err := tcrtmWritePNG(w.path, w.img); err != nil {
			return tcrtmReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tcrtmWritePNG(path string, img image.Image) error {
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

func tcrtmSynthesize(opts tcrtmOptions) (*tcrtmMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h
	spec := tcrtmStyleConfig(opts.Style)

	hasTint := false
	var tintRGB tcrtmRGB
	if opts.Tint != "" {
		c, err := tcrtmParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintRGB = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95
	stripsY := opts.Repeat * spec.stripsPerRepeat
	jointsX := opts.Repeat * spec.jointsPerRepeat
	stripsYF := float64(stripsY)
	jointsXF := float64(jointsX)
	wear := opts.Wear

	// Precompute per-row stagger phases so board joints are strictly periodic across U.
	rowStagger := make([]float64, stripsY)
	for r := 0; r < stripsY; r++ {
		rowStagger[r] = tcrtmHash01(uint64(r), 0x4C11DB7, seedBase^0x11)
	}

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma     float64
		sumLumaSq   float64
		sumHeight   float64
		sumRough    float64
		paintPixels int
	)

	// Periodic integer frequencies for noise fields.
	macroP := tcrtmMaxInt(2, opts.Repeat)
	grainPX := tcrtmMaxInt(2, opts.Repeat*2)
	grainPY := tcrtmMaxInt(4, stripsY)
	microP := tcrtmMaxInt(8, opts.Repeat*12)
	scuffPX := tcrtmMaxInt(3, opts.Repeat*3)
	scuffPY := tcrtmMaxInt(3, opts.Repeat*3)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		vScaled := v*stripsYF + 0.5
		rowIdx := int(math.Floor(vScaled)) % stripsY
		if rowIdx < 0 {
			rowIdx += stripsY
		}
		localV := vScaled - math.Floor(vScaled)
		stagger := rowStagger[rowIdx]

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			uShifted := u*jointsXF + stagger
			colIdx := int(math.Floor(uShifted)) % jointsX
			if colIdx < 0 {
				colIdx += jointsX
			}
			localU := uShifted - math.Floor(uShifted)

			// Per-board deterministic attributes (consistent across wrapping joints).
			boardTone := tcrtmHash01(uint64(rowIdx), uint64(colIdx), seedBase^0xA1)
			boardWarmth := tcrtmHash01(uint64(rowIdx), uint64(colIdx), seedBase^0xB2)
			boardGrainFreq := 2.0 + 3.5*tcrtmHash01(uint64(rowIdx), uint64(colIdx), seedBase^0xC3)
			boardGrainPhase := tcrtmHash01(uint64(rowIdx), uint64(colIdx), seedBase^0xD4) * 2.0 * math.Pi
			boardHeightOff := (tcrtmHash01(uint64(rowIdx), uint64(colIdx), seedBase^0xE5) - 0.5) * 0.04

			// Seam & bevel masks (periodic in both U and V).
			distEdgeV := math.Min(localV, 1.0-localV)
			distEdgeU := math.Min(localU, 1.0-localU)

			seamV := 1.0 - tcrtmSmoothstep(spec.seamWidthV*0.5, spec.seamWidthV, distEdgeV)
			bevelV := 1.0 - tcrtmSmoothstep(spec.seamWidthV, spec.seamWidthV+spec.bevelWidthV, distEdgeV)
			seamU := 1.0 - tcrtmSmoothstep(spec.seamWidthU*0.5, spec.seamWidthU, distEdgeU)
			bevelU := 1.0 - tcrtmSmoothstep(spec.seamWidthU, spec.seamWidthU+spec.bevelWidthU, distEdgeU)

			seamMask := math.Max(seamV, seamU)
			bevelMask := math.Max(bevelV, bevelU)

			// Periodic noise fields for maple grain, micro-pores, scuffs, and vintage wear.
			warpNoise := tcrtmTileFBM(u, v, grainPX, grainPY, 3, seedBase^0x201)
			fineFiber := tcrtmTileFBM(u, v, grainPX*4, grainPY*2, 3, seedBase^0x202)
			microNoise := tcrtmTileFBM(u, v, microP, microP, 2, seedBase^0x203)
			macroWear := tcrtmTileFBM(u, v, macroP, macroP, 4, seedBase^0x204)

			// Maple wood growth rings and cathedral grain along strip length (U).
			// Uses periodic u-harmonics and tileable FBM warp so wrap at u=0/1 is seamless.
			cathedralWave := 0.35 * math.Sin(2.0*math.Pi*(u*jointsXF+stagger)+boardGrainPhase)
			ringCoord := localV*boardGrainFreq + (warpNoise-0.5)*1.4 + cathedralWave
			ringWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*ringCoord)
			// Hard maple has tight, delicate latewood lines rather than heavy oak rings.
			latewood := math.Pow(ringWave, 2.4)
			fiberStreak := (fineFiber - 0.5) * 0.32
			mapleGrain := tcrtmClamp(0.65*latewood+0.35*fineFiber+fiberStreak*0.25, 0, 1)

			// Subtle medullary ray fleck shimmer characteristic of northern hard maple.
			fleck := tcrtmSmoothstep(0.68, 0.92, tcrtmTileFBM(u, v, grainPX*6, grainPY*3, 2, seedBase^0x205))

			// Base wood color from blonde sapwood to honey/amber heartwood per board.
			toneT := tcrtmClamp(0.5+(boardTone-0.5)*spec.toneSpread, 0, 1)
			var baseWood tcrtmRGB
			if toneT < 0.5 {
				baseWood = tcrtmLerpRGB(spec.woodLight, spec.woodMid, toneT*2.0)
			} else {
				baseWood = tcrtmLerpRGB(spec.woodMid, spec.woodDark, (toneT-0.5)*2.0)
			}
			// Subtle warmth variation per board.
			warmShift := (boardWarmth - 0.5) * 0.05
			baseWood = tcrtmRGB{
				r: tcrtmClamp(baseWood.r+warmShift, 0, 1),
				g: tcrtmClamp(baseWood.g+warmShift*0.4, 0, 1),
				b: tcrtmClamp(baseWood.b-warmShift*0.5, 0, 1),
			}

			// Apply optional hex tint override while keeping per-board luminance & grain variation.
			if hasTint {
				baseWood = tcrtmApplyTint(baseWood, tintRGB)
			}

			// Blend maple grain lines and ray flecks.
			grainCol := spec.grainDark
			if hasTint {
				grainCol = tcrtmApplyTint(grainCol, tintRGB)
			}
			grainWeight := 0.22 + 0.14*mapleGrain
			if opts.Style == "vintage" {
				grainWeight += 0.12 * (0.4 + 0.6*wear)
			}
			col := tcrtmLerpRGB(baseWood, grainCol, mapleGrain*grainWeight)
			col = tcrtmLerpRGB(col, tcrtmRGB{
				r: tcrtmClamp(col.r+0.05, 0, 1),
				g: tcrtmClamp(col.g+0.04, 0, 1),
				b: tcrtmClamp(col.b+0.02, 0, 1),
			}, fleck*0.18)

			// Plank height: slight crown across strip width, bevel drop, seam groove, fine pores.
			crown := math.Sin(math.Pi*localV) * 0.03
			hVal := 0.72 + crown + boardHeightOff
			hVal -= bevelMask * 0.12
			hVal -= seamMask * 0.34
			hVal -= mapleGrain * 0.025
			hVal += (microNoise - 0.5) * 0.015

			rough := spec.baseRoughness + (mapleGrain-0.5)*0.03 + (microNoise-0.5)*0.02
			aoBias := 1.0 - seamMask*spec.aoStrength - bevelMask*spec.aoStrength*0.35

			// Style-specific painted court lines, scuffs, and varnish wear.
			paintMask := 0.0
			var paintCol tcrtmRGB
			paintRough := 0.14

			switch opts.Style {
			case "pro":
				// Crisp painted pro court boundary stripe along U (centered at v=0.22).
				// Includes a crisp white core stripe with deep arena-navy outer pinlines.
				dLine := math.Abs(v - 0.22)
				coreMask := 1.0 - tcrtmSmoothstep(0.018, 0.021, dLine)
				outerMask := 1.0 - tcrtmSmoothstep(0.024, 0.027, dLine)
				borderMask := tcrtmClamp(outerMask-coreMask, 0, 1)

				// Slight wear micro-chipping along stripe edges when wear is elevated.
				chipNoise := tcrtmTileFBM(u, v, microP, microP, 3, seedBase^0x301)
				chipCut := tcrtmSmoothstep(0.62-wear*0.25, 0.78-wear*0.18, chipNoise) * wear * 0.35
				coreMask = tcrtmClamp(coreMask*(1.0-chipCut), 0, 1)
				borderMask = tcrtmClamp(borderMask*(1.0-chipCut), 0, 1)

				if coreMask > 0.001 || borderMask > 0.001 {
					paintMask = tcrtmClamp(coreMask+borderMask, 0, 1)
					navy := tcrtmRGB{0.10, 0.18, 0.36}
					white := tcrtmRGB{0.93, 0.93, 0.91}
					paintCol = tcrtmLerpRGB(navy, white, coreMask/(paintMask+1e-6))
					paintRough = 0.13 + wear*0.07
				}

				// Mirror-glossy urethane clearcoat: micro-scratches & faint sneaker dulling with wear.
				// Periodic diagonal coordinates (u+v, v) ensure exact vertical and horizontal wrap.
				scuffField := tcrtmTileFBM(u+v, v, scuffPX*2, scuffPY*3, 3, seedBase^0x302)
				microScuff := tcrtmSmoothstep(0.64-wear*0.16, 0.86-wear*0.10, scuffField) * wear
				rough += microScuff * 0.14
				rough += wear * 0.045 * macroWear
				col = tcrtmLerpRGB(col, tcrtmRGB{col.r * 0.92, col.g * 0.92, col.b * 0.90}, microScuff*0.22)

			case "gym":
				// Multi-sport gymnasium: intersecting red (along U) and blue (along V) court lines.
				dRed := math.Abs(v - 0.30)
				redLine := 1.0 - tcrtmSmoothstep(0.017, 0.020, dRed)

				dBlue := math.Abs(u - 0.62)
				blueLine := 1.0 - tcrtmSmoothstep(0.017, 0.020, dBlue)

				// Wear chips paint slightly at plank seams and high-wear spots.
				paintWear := tcrtmSmoothstep(0.58-wear*0.20, 0.80-wear*0.15, tcrtmTileFBM(u, v, microP, microP, 3, seedBase^0x401)) * wear * 0.42
				redLine = tcrtmClamp(redLine*(1.0-paintWear-seamMask*0.35), 0, 1)
				blueLine = tcrtmClamp(blueLine*(1.0-paintWear-seamMask*0.35), 0, 1)

				redCol := tcrtmRGB{0.76, 0.15, 0.14}
				blueCol := tcrtmRGB{0.13, 0.31, 0.68}
				if redLine > 0.001 || blueLine > 0.001 {
					// Red court line sits cleanly over blue line at intersection.
					paintMask = math.Max(redLine, blueLine)
					if redLine >= blueLine {
						paintCol = redCol
					} else {
						paintCol = blueCol
					}
					if redLine > 0.001 && blueLine > 0.001 {
						paintCol = tcrtmLerpRGB(blueCol, redCol, redLine)
					}
					paintRough = 0.25 + wear*0.14
				}

				// Directional shoe-rubber scuff marks across satin athletic floor.
				// Use periodic diagonal coordinates (u+v, u-v) with integer periods for seamlessness.
				scuff1 := tcrtmTileFBM(u+v, u-v, scuffPX*2, scuffPY*4, 3, seedBase^0x402)
				scuff2 := tcrtmTileFBM(u-v, u+v, scuffPX*3, scuffPY*5, 2, seedBase^0x403)
				scuffRaw := math.Max(
					tcrtmSmoothstep(0.67-wear*0.16, 0.82-wear*0.10, scuff1),
					tcrtmSmoothstep(0.72-wear*0.14, 0.86-wear*0.08, scuff2)*0.75,
				)
				scuffAmt := scuffRaw * (0.18 + 0.82*wear)
				rubberCol := tcrtmRGB{0.18, 0.17, 0.16}
				col = tcrtmLerpRGB(col, rubberCol, scuffAmt*0.42)
				rough += scuffAmt * 0.36
				rough += wear * 0.08 * macroWear
				hVal += scuffAmt * 0.008

			case "vintage":
				// High-traffic varnish wear patches revealing duller, slightly darkened aged wood.
				trafficPatch := tcrtmSmoothstep(0.46-wear*0.22, 0.72-wear*0.16, macroWear)
				patchAmt := trafficPatch * (0.28 + 0.72*wear)

				// Darken wood grain and crevices inside worn patches where oil and dust accumulated.
				wornWood := tcrtmRGB{
					r: tcrtmClamp(col.r*0.82+0.04, 0, 1),
					g: tcrtmClamp(col.g*0.80+0.03, 0, 1),
					b: tcrtmClamp(col.b*0.76+0.02, 0, 1),
				}
				grainDarken := tcrtmLerpRGB(wornWood, grainCol, mapleGrain*0.45)
				col = tcrtmLerpRGB(col, grainDarken, patchAmt*0.62)

				// Scuffed vintage floor: fine scratches + heel marks.
				scuffV := tcrtmTileFBM(u+v, u-v, scuffPX*2, scuffPY*3, 3, seedBase^0x501)
				scuffAmt := tcrtmSmoothstep(0.62-wear*0.18, 0.80-wear*0.12, scuffV) * (0.25 + 0.75*wear)
				col = tcrtmLerpRGB(col, tcrtmRGB{0.22, 0.16, 0.11}, scuffAmt*0.32)

				// Faded vintage school gym boundary stripe (aged muted burgundy-cream).
				dLine := math.Abs(v - 0.76)
				lineBase := 1.0 - tcrtmSmoothstep(0.018, 0.022, dLine)
				flakeNoise := tcrtmTileFBM(u, v, microP, microP, 3, seedBase^0x502)
				flakeCut := tcrtmSmoothstep(0.42-wear*0.18, 0.68-wear*0.15, flakeNoise) * (0.30 + 0.55*wear)
				vintageLine := tcrtmClamp(lineBase*(1.0-flakeCut-patchAmt*0.45-seamMask*0.55), 0, 1)
				if vintageLine > 0.001 {
					paintMask = vintageLine
					paintCol = tcrtmRGB{0.58, 0.19, 0.14}
					paintRough = 0.44 + wear*0.22 + patchAmt*0.15
				}

				rough += patchAmt*0.30 + scuffAmt*0.22 + wear*0.10
				hVal -= patchAmt * 0.035
				aoBias -= patchAmt * 0.10
			}

			// Apply painted court line over wood (slightly raised paint thickness, seam-recessed).
			if paintMask > 0.001 {
				// Paint sits slightly recessed inside plank seams.
				effectivePaint := tcrtmClamp(paintMask*(1.0-seamMask*0.75), 0, 1)
				col = tcrtmLerpRGB(col, paintCol, effectivePaint)
				rough = tcrtmLerp(rough, paintRough, effectivePaint)
				hVal += effectivePaint * 0.016
				if effectivePaint > 0.35 {
					paintPixels++
				}
			}

			// Darken plank seams and raise roughness inside crevices.
			col = tcrtmLerpRGB(col, spec.seamColor, seamMask*0.85)
			col = tcrtmLerpRGB(col, spec.seamColor, bevelMask*0.18)
			rough = tcrtmLerp(rough, spec.seamRoughness, seamMask*0.90)

			hVal = tcrtmClamp(hVal, 0, 1)
			rough = tcrtmClamp(rough, 0.04, 0.98)
			aoBias = tcrtmClamp(aoBias, 0.20, 1.0)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			r8 := tcrtmFloatToU8(col.r)
			g8 := tcrtmFloatToU8(col.g)
			b8 := tcrtmFloatToU8(col.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
		}
	}

	// Build tangent-space normal map, grayscale roughness, height, and cavity AO maps.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var sumAO float64
	// Each axis spans one tile, so the slope along it scales with that side.
	stepScaleX := float64(w) / 256.0
	if stepScaleX < 0.5 {
		stepScaleX = 0.5
	}
	stepScaleY := float64(h) / 256.0
	if stepScaleY < 0.5 {
		stepScaleY = 0.5
	}
	normScaleX := spec.normalStrength * stepScaleX
	normScaleY := spec.normalStrength * stepScaleY

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w
			idx := y*w + x

			// Wrapped Sobel-like gradient for smooth, tileable tangent-space normals.
			hL := heightBuf[y*w+xm1]
			hR := heightBuf[y*w+xp1]
			hU := heightBuf[ym1*w+x]
			hD := heightBuf[yp1*w+x]

			dx := (hR - hL) * normScaleX
			dy := (hD - hU) * normScaleY
			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrtmFloatToU8(nx*0.5 + 0.5),
				G: tcrtmFloatToU8(ny*0.5 + 0.5),
				B: tcrtmFloatToU8(nz*0.5 + 0.5),
				A: 255,
			})

			r8 := tcrtmFloatToU8(roughBuf[idx])
			roughImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: r8, B: r8, A: 255})

			h8 := tcrtmFloatToU8(heightBuf[idx])
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			// Cavity ambient occlusion combining local neighborhood height delta and seam AO.
			hCenter := heightBuf[idx]
			hNeighbors := 0.25*(hL+hR+hU+hD)*0.6 +
				0.25*(heightBuf[y*w+xm2]+heightBuf[y*w+xp2]+heightBuf[ym2*w+x]+heightBuf[yp2*w+x])*0.4
			cavity := tcrtmClamp((hNeighbors-hCenter)*2.8, 0, 0.45)
			aoVal := tcrtmClamp(aoBiasBuf[idx]*(1.0-cavity), 0.15, 1.0)
			sumAO += aoVal
			ao8 := tcrtmFloatToU8(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
		}
	}

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := sumLumaSq*invTotal - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	edgeDiff := tcrtmSeamlessEdgeDiff(albedoImg)

	rep := tcrtmReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tcrtmRound4(meanLuma),
		ContrastStdDev:   tcrtmRound4(math.Sqrt(variance)),
		MeanRoughness:    tcrtmRound4(sumRough * invTotal),
		MeanAO:           tcrtmRound4(sumAO * invTotal),
		MeanHeight:       tcrtmRound4(sumHeight * invTotal),
		PaintFraction:    tcrtmRound4(float64(paintPixels) * invTotal),
		SeamlessEdgeDiff: tcrtmRound4(edgeDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &tcrtmMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

func tcrtmApplyTint(base, tint tcrtmRGB) tcrtmRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	// Scale tint by base luminance ratio so board-to-board contrast and grain remain crisp.
	scale := tcrtmClamp(luma/0.62, 0.25, 1.45)
	tinted := tcrtmRGB{
		r: tcrtmClamp(tint.r*scale, 0, 1),
		g: tcrtmClamp(tint.g*scale, 0, 1),
		b: tcrtmClamp(tint.b*scale, 0, 1),
	}
	return tcrtmLerpRGB(base, tinted, 0.78)
}

func tcrtmSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

// tcrtmTileFBM evaluates strictly periodic 2D fractional Brownian motion on [0, 1)^2
// with integer base periods (px, py).
func tcrtmTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var total, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for o := 0; o < octaves; o++ {
		total += amp * tcrtmTileValueNoise(u, v, fx, fy, seed+uint64(o)*0x9E3779B9)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return total / ampSum
}

func tcrtmTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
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

	// Quintic fade for C2 smoothness.
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	x0 := ((ix % px) + px) % px
	x1 := (x0 + 1) % px
	y0 := ((iy % py) + py) % py
	y1 := (y0 + 1) % py

	n00 := tcrtmHash01(uint64(x0), uint64(y0), seed)
	n10 := tcrtmHash01(uint64(x1), uint64(y0), seed)
	n01 := tcrtmHash01(uint64(x0), uint64(y1), seed)
	n11 := tcrtmHash01(uint64(x1), uint64(y1), seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcrtmHash01(x, y, seed uint64) float64 {
	h := x*0x9E3779B97F4A7C15 ^ y*0xBF58476D1CE4E5B9 ^ seed*0x94D049BB133111EB
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrtmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrtmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrtmLerpRGB(a, b tcrtmRGB, t float64) tcrtmRGB {
	t = tcrtmClamp(t, 0, 1)
	return tcrtmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrtmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrtmClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tcrtmFloatToU8(v float64) uint8 {
	v = tcrtmClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tcrtmRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tcrtmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
