package texci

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
	tcndbDefaultSize   = 512
	tcndbMinSize       = 16
	tcndbMaxSize       = 4096
	tcndbDefaultRepeat = 4
	tcndbMinRepeat     = 1
	tcndbMaxRepeat     = 32
	tcndbDefaultStyle  = "raw"
	tcndbDefaultWear   = 0.35
	tcndbMinWear       = 0.0
	tcndbMaxWear       = 1.0
	tcndbDefaultSeed   = int64(1)
)

var tcndbStyles = []string{"raw", "painted", "weathered"}

var TexcinderblockCommand = &clikit.Command{
	Name:    "texcinderblock",
	Summary: "Synthesize seamless procedural concrete masonry CMU cinderblock wall PBR maps (raw, painted, weathered)",
	Define:  tcndbDefine,
	Out:     clikit.OutMaps,
}

type tcndbOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcndbReport struct {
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcndbResult struct {
	clikit.Result
	tcndbReport
}

type tcndbRGB struct {
	r, g, b float64
}

type tcndbMaps struct {
	width     int
	height    int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	heightImg *image.NRGBA
	report    tcndbReport
}

func tcndbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tcndbDefaultStyle, "cinderblock wall `style` ("+strings.Join(tcndbStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcndbDefaultSize, tcndbMinSize, tcndbMaxSize)
	fs.IntVar(&repeat, "repeat", tcndbDefaultRepeat, fmt.Sprintf("running-bond block column `repeats` per tile (%d..%d)", tcndbMinRepeat, tcndbMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base concrete or paint `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tcndbDefaultWear, fmt.Sprintf("weathering, scuffing, chipping, and grime `intensity` (%g..%g)", tcndbMinWear, tcndbMaxWear))
	fs.Int64Var(&seed, "seed", tcndbDefaultSeed, "deterministic integer `seed` for block, pore, and stain variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex cinderblock takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex cinderblock requires -o <folder or albedo.png>")
		}

		style, err := tcndbParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcndbCheckIntRange("repeat", repeat, tcndbMinRepeat, tcndbMaxRepeat); err != nil {
			return err
		}
		if err := tcndbCheckFloatRange("wear", wear, tcndbMinWear, tcndbMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tcndbParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tcndbOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcndbGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tcndbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcinderblock"},
			tcndbReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcndbParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, allowed := range tcndbStyles {
		if v == allowed {
			return v, nil
		}
	}
	return "", fmt.Errorf("expected %s, got %q", strings.Join(tcndbStyles, ", "), s)
}

func tcndbCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcndbCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcndbParseHexColor(s string) (tcndbRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tcndbRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcndbRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tcndbRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tcndbGenerateFiles(opts tcndbOptions) (tcndbReport, error) {
	maps, err := tcndbSynthesize(opts)
	if err != nil {
		return tcndbReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tcndbReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = clikit.MapPath(opts.OutDir, "albedo")
	rep.Normal = clikit.MapPath(opts.OutDir, "normal")
	rep.Roughness = clikit.MapPath(opts.OutDir, "roughness")
	rep.AO = clikit.MapPath(opts.OutDir, "ao")
	rep.Height = clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{rep.Albedo, maps.albedo},
		{rep.Normal, maps.normal},
		{rep.Roughness, maps.roughness},
		{rep.AO, maps.ao},
		{rep.Height, maps.heightImg},
	}
	for _, item := range files {
		if err := tcndbWritePNG(item.path, item.img); err != nil {
			return tcndbReport{}, err
		}
	}

	return rep, nil
}

func tcndbWritePNG(path string, img image.Image) error {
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

func tcndbSynthesize(opts tcndbOptions) (*tcndbMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tcndbRGB
	if opts.Tint != "" {
		c, err := tcndbParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	cols := opts.Repeat
	rows := opts.Repeat * 2
	colsF := float64(cols)
	rowsF := float64(rows)
	wear := opts.Wear

	// Base periodic frequencies scale with repeat count so block grain stays physically proportional.
	grainFreq := max(16, cols*10)
	poreFreq := max(24, cols*16)
	macroFreq := max(2, cols)

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Subtle periodic wobble for organic masonry joint lines.
			wobbleAmp := 0.0022
			if opts.Style == "weathered" {
				wobbleAmp = 0.0036 + 0.0020*wear
			} else if opts.Style == "painted" {
				wobbleAmp = 0.0016
			}
			wobbleU := (tcndbTileFBM(u, v, cols*2, rows*2, 3, seedBase^0x11) - 0.5) * wobbleAmp
			wobbleV := (tcndbTileFBM(u, v, cols*2, rows*2, 3, seedBase^0x22) - 0.5) * wobbleAmp

			uW := tcndbWrap01(u + wobbleU)
			vW := tcndbWrap01(v + wobbleV)

			// Running-bond CMU layout: 2:1 block aspect ratio with half-block stagger on odd courses.
			vScaled := vW * rowsF
			rowIdx := int(math.Floor(vScaled))
			bv := vScaled - float64(rowIdx)
			rowWrapped := ((rowIdx % rows) + rows) % rows

			stagger := 0.0
			if rowWrapped&1 == 1 {
				stagger = 0.5
			}
			uScaled := uW*colsF + stagger
			colIdx := int(math.Floor(uScaled))
			bu := uScaled - float64(colIdx)
			colWrapped := ((colIdx % cols) + cols) % cols

			// Per-block deterministic traits.
			bHash1 := tcndbHash2D(colWrapped, rowWrapped, seedBase^0x101)
			bHash2 := tcndbHash2D(colWrapped, rowWrapped, seedBase^0x202)
			bHash3 := tcndbHash2D(colWrapped, rowWrapped, seedBase^0x303)
			bHash4 := tcndbHash2D(colWrapped, rowWrapped, seedBase^0x404)

			// Physical distance to mortar edges in block-height units (horizontal stretched by 2x).
			dxEdge := math.Min(bu, 1.0-bu) * 2.0
			dyEdge := math.Min(bv, 1.0-bv)
			edgeDist := math.Min(dxEdge, dyEdge)

			// Mortar joint width and chamfered CMU face profile.
			mortarHalf := 0.052
			bevelWidth := 0.038
			if opts.Style == "weathered" {
				mortarHalf = 0.058 + 0.010*wear
				bevelWidth = 0.044
			}

			// Smooth chamfer from recessed mortar groove up to the block face.
			faceX := tcndbSmoothstep(mortarHalf, mortarHalf+bevelWidth, dxEdge)
			faceY := tcndbSmoothstep(mortarHalf, mortarHalf+bevelWidth, dyEdge)
			blockFace := faceX * faceY
			mortarMask := 1.0 - blockFace

			// Concave tooled mortar trough: deepest at the centerline.
			troughDepth := 1.0 - tcndbSmoothstep(0.0, mortarHalf*1.15, edgeDist)
			// Proximity to horizontal bed joints (for runoff, efflorescence, and ledge dust).
			horizJointProx := 1.0 - tcndbSmoothstep(mortarHalf*0.6, mortarHalf+0.12, dyEdge)
			// Proximity to block corners (for corner chips in weathered style).
			cornerProx := (1.0 - tcndbSmoothstep(mortarHalf, mortarHalf+0.26, dxEdge)) *
				(1.0 - tcndbSmoothstep(mortarHalf, mortarHalf+0.26, dyEdge))

			// Multi-scale strictly periodic surface textures.
			macroNoise := tcndbTileFBM(u, v, macroFreq, macroFreq, 4, seedBase^0x301)
			medNoise := tcndbTileFBM(u, v, cols*4, rows*2, 4, seedBase^0x302)
			fineGrain := tcndbTileFBM(u, v, grainFreq, grainFreq, 3, seedBase^0x303)
			aggID, aggF1, aggEdge := tcndbTileVoronoi(u, v, grainFreq, grainFreq, seedBase^0x304)
			poreID, poreF1, _ := tcndbTileVoronoi(u, v, poreFreq, poreFreq, seedBase^0x305)
			streakNoise := tcndbTileFBM(u, v, cols*6, max(2, cols), 4, seedBase^0x306)

			// Coarse concrete CMU air-void pitting (sharp small pits clustered on porous concrete).
			poreField := (1.0 - poreF1) * (0.55 + 0.45*poreID) * (0.65 + 0.35*medNoise)
			poreMask := tcndbSmoothstep(0.56, 0.78, poreField) * blockFace

			// Base heightfield: block proudness + mortar recess + aggregate texture.
			blockJitterH := (bHash2 - 0.5) * 0.045
			hBlock := 0.74 + blockJitterH + (medNoise-0.5)*0.04 + (fineGrain-0.5)*0.032 + (aggID-0.5)*0.018
			hMortar := 0.24 - troughDepth*0.10 + (fineGrain-0.5)*0.025 + (aggF1-0.5)*0.015
			hVal := tcndbLerp(hMortar, hBlock, blockFace)

			var col tcndbRGB
			var rough, aoBias float64

			switch opts.Style {
			case "raw":
				// Porous grey Portland-cement CMU blocks with coarse aggregate pitting.
				baseConcrete := tcndbRGB{0.51, 0.52, 0.50}
				if hasTint {
					baseConcrete = tintColor
				}

				// Subtle block-to-block tone and slight warm/cool batch shift.
				toneShift := (bHash1 - 0.5) * 0.11
				warmShift := (bHash3 - 0.5) * 0.024
				blockCol := tcndbRGB{
					r: tcndbClamp(baseConcrete.r+toneShift+warmShift, 0.06, 0.96),
					g: tcndbClamp(baseConcrete.g+toneShift, 0.06, 0.96),
					b: tcndbClamp(baseConcrete.b+toneShift-warmShift*0.8, 0.06, 0.96),
				}

				// Coarse aggregate mineral flecks (light quartz & dark slag grains).
				quartzFleck := tcndbSmoothstep(0.76, 0.94, aggID) * 0.10
				darkFleck := tcndbSmoothstep(0.24, 0.06, aggID) * 0.12
				mottle := (macroNoise-0.5)*0.08 + (fineGrain-0.5)*0.07
				blockCol.r = tcndbClamp(blockCol.r+mottle+quartzFleck-darkFleck, 0.04, 0.96)
				blockCol.g = tcndbClamp(blockCol.g+mottle+quartzFleck-darkFleck, 0.04, 0.96)
				blockCol.b = tcndbClamp(blockCol.b+mottle+quartzFleck-darkFleck*0.95, 0.04, 0.96)

				// Porous air-void pits darken albedo and carve height.
				blockCol = tcndbLerpRGB(blockCol, tcndbRGB{blockCol.r * 0.62, blockCol.g * 0.62, blockCol.b * 0.63}, poreMask*0.78)
				hVal -= poreMask * 0.11

				// Sandy recessed mortar joints.
				mortarBase := tcndbRGB{0.42, 0.41, 0.39}
				if hasTint {
					mortarBase = tcndbLerpRGB(mortarBase, tcndbScaleRGB(tintColor, 0.80), 0.35)
				}
				mortarMottle := (fineGrain - 0.5) * 0.06
				mortarCol := tcndbRGB{
					r: tcndbClamp(mortarBase.r+mortarMottle-troughDepth*0.07, 0.04, 0.92),
					g: tcndbClamp(mortarBase.g+mortarMottle-troughDepth*0.07, 0.04, 0.92),
					b: tcndbClamp(mortarBase.b+mortarMottle-troughDepth*0.07, 0.04, 0.92),
				}

				col = tcndbLerpRGB(mortarCol, blockCol, blockFace)

				// Wear adds subtle dust settling on horizontal ledges and light surface grime.
				if wear > 0 {
					grime := tcndbSmoothstep(0.44-0.22*wear, 0.84-0.14*wear, streakNoise*0.65+macroNoise*0.35) *
						(0.25 + 0.55*horizJointProx + 0.35*mortarMask) * wear
					col = tcndbLerpRGB(col, tcndbRGB{0.25, 0.25, 0.23}, tcndbClamp(grime*0.52, 0, 0.65))
					// Slight edge abrasion on exposed block bevels.
					edgeWear := (1.0 - blockFace) * blockFace * 4.0 * wear * aggEdge
					hVal -= edgeWear * 0.05
				}

				// High matte roughness characteristic of raw porous concrete.
				rough = tcndbClamp(0.84+(bHash4-0.5)*0.05+(fineGrain-0.5)*0.06+0.08*mortarMask+0.07*poreMask-0.04*quartzFleck, 0.74, 0.98)
				aoBias = mortarMask*0.42 + troughDepth*0.26 + poreMask*0.34

			case "painted":
				// Semi-gloss institutional off-white painted cinderblock wall.
				// Mortar grooves and porous CMU pores still telegraph through the paint coat.
				paintBase := tcndbRGB{0.84, 0.83, 0.79}
				if hasTint {
					paintBase = tintColor
				}

				// Paint evens out most block-to-block variation, leaving a faint institutional shift.
				subtleBlock := (bHash1 - 0.5) * 0.028
				rollerStipple := (fineGrain - 0.5) * 0.025
				mottle := (macroNoise - 0.5) * 0.032

				paintCol := tcndbRGB{
					r: tcndbClamp(paintBase.r+subtleBlock+rollerStipple+mottle, 0.05, 0.98),
					g: tcndbClamp(paintBase.g+subtleBlock+rollerStipple+mottle, 0.05, 0.98),
					b: tcndbClamp(paintBase.b+subtleBlock+rollerStipple+mottle*0.95, 0.05, 0.98),
				}

				// Painted mortar grooves stay painted but pick up groove shadow and settled dust.
				grooveShade := 1.0 - mortarMask*0.11 - troughDepth*0.10
				col = tcndbRGB{
					r: tcndbClamp(paintCol.r*grooveShade, 0.04, 0.98),
					g: tcndbClamp(paintCol.g*grooveShade, 0.04, 0.98),
					b: tcndbClamp(paintCol.b*grooveShade, 0.04, 0.98),
				}

				// Porous CMU pinholes still show through the paint film.
				softPore := poreMask * 0.72
				col = tcndbLerpRGB(col, tcndbScaleRGB(col, 0.74), softPore*0.65)
				hVal = tcndbLerp(hMortar+0.05, hBlock, blockFace)
				hVal -= softPore * 0.075
				hVal += (fineGrain - 0.5) * 0.012

				// Scuff marks concentrated along lower courses (smoothly zeroed at v=0 and v=1 for seamless vertical wrap).
				lowerBand := tcndbSmoothstep(0.36, 0.64, v) * (1.0 - tcndbSmoothstep(0.88, 1.0, v))
				scuffStreak := tcndbTileFBM(u, v, max(4, cols*2), rows*4, 4, seedBase^0x511)
				scuffNoise := scuffStreak*0.65 + medNoise*0.35
				scuffMask := tcndbSmoothstep(0.56-0.28*wear, 0.78-0.18*wear, scuffNoise) * lowerBand * blockFace * (0.25 + 0.85*wear)
				scuffMask = tcndbClamp(scuffMask, 0, 0.92)

				// Dark rubber/shoe/cart scuff streaks.
				scuffCol := tcndbRGB{0.31, 0.30, 0.29}
				col = tcndbLerpRGB(col, scuffCol, scuffMask*0.68)

				// Chipped/scraped paint exposing raw concrete underneath at intense scuff peaks.
				scrapeMask := tcndbSmoothstep(0.68-0.22*wear, 0.86-0.14*wear, scuffNoise*0.75+fineGrain*0.25) * lowerBand * blockFace * wear
				rawExposed := tcndbRGB{0.50, 0.51, 0.49}
				col = tcndbLerpRGB(col, rawExposed, scrapeMask*0.85)
				hVal -= scrapeMask * 0.028

				// Subtle upper-wall dust in mortar ledges.
				ledgeDust := horizJointProx * mortarMask * (0.3 + 0.7*macroNoise) * wear * 0.45
				col = tcndbLerpRGB(col, tcndbRGB{0.52, 0.51, 0.48}, ledgeDust)

				// Semi-gloss enamel paint (~0.36) rising on scuffs, exposed concrete, pores, and dusty mortar.
				rough = tcndbClamp(0.36+(fineGrain-0.5)*0.05+0.10*mortarMask+0.18*softPore+0.34*scuffMask+0.44*scrapeMask+0.18*ledgeDust, 0.24, 0.95)
				aoBias = mortarMask*0.36 + troughDepth*0.22 + softPore*0.26

			case "weathered":
				// Damp stained warehouse concrete blocks with chipped corners, efflorescence, grime runoff, and hairline mortar cracks.
				baseConcrete := tcndbRGB{0.42, 0.43, 0.40}
				if hasTint {
					baseConcrete = tintColor
				}

				toneShift := (bHash1 - 0.5) * 0.14
				warmShift := (bHash3 - 0.5) * 0.032
				blockCol := tcndbRGB{
					r: tcndbClamp(baseConcrete.r+toneShift+warmShift, 0.05, 0.94),
					g: tcndbClamp(baseConcrete.g+toneShift, 0.05, 0.94),
					b: tcndbClamp(baseConcrete.b+toneShift-warmShift*0.7, 0.05, 0.94),
				}

				mottle := (macroNoise-0.5)*0.11 + (fineGrain-0.5)*0.08
				blockCol.r = tcndbClamp(blockCol.r+mottle, 0.04, 0.94)
				blockCol.g = tcndbClamp(blockCol.g+mottle, 0.04, 0.94)
				blockCol.b = tcndbClamp(blockCol.b+mottle*0.95, 0.04, 0.94)

				// Deep weathered concrete pores.
				blockCol = tcndbLerpRGB(blockCol, tcndbScaleRGB(blockCol, 0.56), poreMask*0.85)
				hVal -= poreMask * 0.13

				// Eroded dark mortar joints.
				mortarBase := tcndbRGB{0.31, 0.30, 0.28}
				if hasTint {
					mortarBase = tcndbLerpRGB(mortarBase, tcndbScaleRGB(tintColor, 0.72), 0.30)
				}
				mortarCol := tcndbRGB{
					r: tcndbClamp(mortarBase.r+(fineGrain-0.5)*0.06-troughDepth*0.09, 0.03, 0.88),
					g: tcndbClamp(mortarBase.g+(fineGrain-0.5)*0.06-troughDepth*0.09, 0.03, 0.88),
					b: tcndbClamp(mortarBase.b+(fineGrain-0.5)*0.06-troughDepth*0.09, 0.03, 0.88),
				}
				col = tcndbLerpRGB(mortarCol, blockCol, blockFace)

				// Chipped block corners exposing fractured lighter interior aggregate.
				chipChance := tcndbSmoothstep(0.32-0.25*wear, 0.78-0.20*wear, bHash4)
				chipNoise := tcndbTileFBM(u, v, cols*8, rows*8, 3, seedBase^0x611)
				chipMask := tcndbSmoothstep(0.42-0.22*wear, 0.66-0.16*wear, cornerProx*0.85+chipNoise*0.55) *
					blockFace * (0.25 + 0.75*chipChance) * (0.25 + 0.75*wear)
				chipMask = tcndbClamp(chipMask, 0, 1)
				chipCol := tcndbRGB{0.55 + (aggID-0.5)*0.08, 0.54 + (aggID-0.5)*0.08, 0.51 + (aggID-0.5)*0.07}
				col = tcndbLerpRGB(col, chipCol, chipMask*0.82)
				hVal -= chipMask * (0.20 + 0.06*aggF1)

				// Efflorescence white mineral salt streaks leaching from horizontal joints.
				effField := streakNoise*0.62 + medNoise*0.38
				effMask := tcndbSmoothstep(0.56-0.24*wear, 0.80-0.14*wear, effField+horizJointProx*0.28) *
					(0.25 + 0.75*wear) * (1.0 - chipMask*0.6)
				effMask = tcndbClamp(effMask, 0, 0.88)
				effCol := tcndbRGB{0.81, 0.82, 0.79}
				col = tcndbLerpRGB(col, effCol, effMask*0.72)

				// Dark vertical damp grime runoff streaming down from mortar ledges.
				dampMacro := tcndbTileFBM(u, v, max(2, cols), max(2, cols), 4, seedBase^0x622)
				runoffField := streakNoise*0.70 + dampMacro*0.30
				grimeMask := tcndbSmoothstep(0.46-0.26*wear, 0.78-0.14*wear, runoffField+horizJointProx*0.22) *
					(0.30 + 0.70*wear)
				grimeMask = tcndbClamp(grimeMask, 0, 0.90)
				grimeCol := tcndbRGB{0.17, 0.18, 0.15}
				col = tcndbLerpRGB(col, grimeCol, grimeMask*0.66)

				// Hairline mortar cracks via periodic ridged FBM along mortar joints and adjacent block edges.
				crackRidge := tcndbTileRidgeFBM(u, v, cols*5, rows*5, 4, seedBase^0x633)
				crackZone := tcndbClamp(mortarMask*1.15+horizJointProx*0.45+cornerProx*0.55, 0, 1)
				crackMask := tcndbSmoothstep(0.84-0.10*wear, 0.96-0.06*wear, crackRidge) * crackZone * (0.35 + 0.65*wear)
				crackMask = tcndbClamp(crackMask, 0, 1)
				col = tcndbLerpRGB(col, tcndbRGB{0.08, 0.08, 0.07}, crackMask*0.88)
				hVal -= crackMask * 0.16

				// Wet/dry roughness contrast: damp grime is slightly slicker, chalky efflorescence and chips are rough.
				rough = tcndbClamp(0.82+(fineGrain-0.5)*0.07+0.09*mortarMask+0.10*effMask+0.08*chipMask-0.28*grimeMask*(0.4+0.6*dampMacro)+0.08*crackMask, 0.42, 0.98)
				aoBias = mortarMask*0.48 + troughDepth*0.28 + poreMask*0.34 + chipMask*0.35 + crackMask*0.55
			}

			hVal = tcndbClamp(hVal, 0, 1)
			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = tcndbClamp(aoBias, 0, 0.90)

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tcndbToByte(col.r)
			albedoImg.Pix[off+1] = tcndbToByte(col.g)
			albedoImg.Pix[off+2] = tcndbToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normal map via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normStrX := 2.8 * (float64(w) / 256.0)
	normStrY := 2.8 * (float64(h) / 256.0)
	if opts.Style == "weathered" {
		normStrX *= 1.15
		normStrY *= 1.15
	} else if opts.Style == "painted" {
		normStrX *= 0.88
		normStrY *= 0.88
	}
	normStrX = tcndbClamp(normStrX, 1.2, 10.0)
	normStrY = tcndbClamp(normStrY, 1.2, 10.0)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normStrX
			ny := -dy * normStrY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = tcndbToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tcndbToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tcndbToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion, roughness, and height maps.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	aoStep1 := max(1, min(w, h)/64)
	aoStep2 := max(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				xm := (x - step + w) % w
				xp := (x + step) % w
				ym := (y - step + h) % h
				yp := (y + step) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tcndbClamp(1.0-occ*1.45-aoBiasBuf[idx]*0.42, 0.12, 1.0)
			sumAO += aoVal

			tcndbSetGray(aoImg, x, y, aoVal)
			tcndbSetGray(roughImg, x, y, roughBuf[idx])
			tcndbSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tcndbComputeSeamlessDiff(albedoImg)

	rep := tcndbReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tcndbRound4(meanLuma),
		ContrastStdDev:   tcndbRound4(math.Sqrt(variance)),
		MeanHeight:       tcndbRound4(sumHeight * invN),
		MeanRoughness:    tcndbRound4(sumRough * invN),
		MeanAO:           tcndbRound4(sumAO * invN),
		SeamlessEdgeDiff: tcndbRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &tcndbMaps{
		width:     w,
		height:    h,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		heightImg: heightImg,
		report:    rep,
	}, nil
}

// tcndbComputeSeamlessDiff computes the average normalized RGB difference between opposite tile edges.
func tcndbComputeSeamlessDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	return sum / (float64(w+h) * 3.0 * 255.0)
}

func tcndbHashUint64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tcndbHash2D(ix, iy int, seed uint64) float64 {
	h := tcndbHashUint64(uint64(int64(ix))*0x9e3779b185ebca87 ^ uint64(int64(iy))*0xc2b2ae3d27d4eb4f ^ seed)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcndbTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	n00 := tcndbHash2D(ix0, iy0, seed)
	n10 := tcndbHash2D(ix1, iy0, seed)
	n01 := tcndbHash2D(ix0, iy1, seed)
	n11 := tcndbHash2D(ix1, iy1, seed)

	nx0 := tcndbLerp(n00, n10, sx)
	nx1 := tcndbLerp(n01, n11, sx)
	return tcndbLerp(nx0, nx1, sy)
}

func tcndbTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tcndbTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tcndbTileRidgeFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := tcndbTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x7F4A7C15)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tcndbTileVoronoi(u, v float64, px, py int, seed uint64) (cellID, f1, edgeMask float64) {
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	bestID := 0.0

	for dy := -1; dy <= 1; dy++ {
		ny := cy + dy
		wy := ((ny % py) + py) % py
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			wx := ((nx % px) + px) % px

			jx := tcndbHash2D(wx, wy, seed^0x1A2B3C4D)
			jy := tcndbHash2D(wx, wy, seed^0x5E6F7A8B)
			pxPos := float64(nx) + 0.15 + 0.70*jx
			pyPos := float64(ny) + 0.15 + 0.70*jy

			ddx := pxPos - fx
			ddy := pyPos - fy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)

			if dist < d1 {
				d2 = d1
				d1 = dist
				bestID = tcndbHash2D(wx, wy, seed^0x9C0D1E2F)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	edge := 1.0 - tcndbSmoothstep(0.0, 0.14, d2-d1)
	return bestID, tcndbClamp(d1, 0, 1), edge
}

func tcndbWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func tcndbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcndbLerpRGB(a, b tcndbRGB, t float64) tcndbRGB {
	return tcndbRGB{
		r: tcndbLerp(a.r, b.r, t),
		g: tcndbLerp(a.g, b.g, t),
		b: tcndbLerp(a.b, b.b, t),
	}
}

func tcndbScaleRGB(c tcndbRGB, s float64) tcndbRGB {
	return tcndbRGB{
		r: tcndbClamp(c.r*s, 0, 1),
		g: tcndbClamp(c.g*s, 0, 1),
		b: tcndbClamp(c.b*s, 0, 1),
	}
}

func tcndbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcndbSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tcndbClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tcndbToByte(v float64) uint8 {
	v = tcndbClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tcndbSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tcndbToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tcndbRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
