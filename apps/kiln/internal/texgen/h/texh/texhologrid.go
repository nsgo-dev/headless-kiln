package texh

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
	thlgrDefaultSize   = 512
	thlgrMinSize       = 16
	thlgrMaxSize       = 4096
	thlgrDefaultStyle  = "tactical"
	thlgrDefaultRepeat = 4
	thlgrMinRepeat     = 1
	thlgrMaxRepeat     = 32
	thlgrDefaultWear   = 0.25
	thlgrMinWear       = 0.0
	thlgrMaxWear       = 1.0
	thlgrDefaultSeed   = int64(42)
)

var thlgrStyles = []string{"tactical", "cyber", "alien"}

var TexhologridCommand = &clikit.Command{
	Name:    "texhologrid",
	Summary: "Synthesize seamless procedural sci-fi tactical holographic floor grid, cyberpunk neon circuit deck, and alien hexagonal energy-field matrix PBR textures",
	Define:  thlgrDefine,
}

type thlgrOptions struct {
	OutDir string
	Style  string
	Size   int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type thlgrPaths struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type thlgrReport struct {
	OutDir           string     `json:"outDir"`
	Style            string     `json:"style"`
	Size             int        `json:"size"`
	Repeat           int        `json:"repeat"`
	Tint             string     `json:"tint,omitempty"`
	Wear             float64    `json:"wear"`
	Seed             int64      `json:"seed"`
	Maps             thlgrPaths `json:"maps"`
	MeanLuminance    float64    `json:"meanLuminance"`
	ContrastStdDev   float64    `json:"contrastStdDev"`
	MeanRoughness    float64    `json:"meanRoughness"`
	MeanHeight       float64    `json:"meanHeight"`
	MeanAO           float64    `json:"meanAO"`
	SeamlessEdgeDiff float64    `json:"seamlessEdgeDiff"`
}

type thlgrResult struct {
	clikit.Result
	thlgrReport
}

type thlgrRGB struct {
	r, g, b float64
}

type thlgrMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    thlgrReport
}

type thlgrSample struct {
	albedo thlgrRGB
	height float64
	rough  float64
	cavity float64
}

func thlgrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		size     int
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for synthesized PBR PNG maps (required)")
	fs.StringVar(&styleStr, "style", thlgrDefaultStyle, "holographic grid `style` (tactical, cyber, alien)")
	fs.IntVar(&size, "size", thlgrDefaultSize, fmt.Sprintf("square output texture `size` in pixels (%d..%d)", thlgrMinSize, thlgrMaxSize))
	fs.IntVar(&repeat, "repeat", thlgrDefaultRepeat, fmt.Sprintf("grid pattern `repeat` count per tile (%d..%d)", thlgrMinRepeat, thlgrMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for energy grid and glow")
	fs.Float64Var(&wear, "wear", thlgrDefaultWear, fmt.Sprintf("surface scuffing, micro-scratch, and wear `intensity` (%g..%g)", thlgrMinWear, thlgrMaxWear))
	fs.Int64Var(&seed, "seed", thlgrDefaultSeed, "deterministic integer `seed` for circuit routing, noise, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex hologrid takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex hologrid requires -o <directory>")
		}
		style, err := thlgrParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := thlgrCheckIntRange("size", size, thlgrMinSize, thlgrMaxSize); err != nil {
			return err
		}
		if err := thlgrCheckIntRange("repeat", repeat, thlgrMinRepeat, thlgrMaxRepeat); err != nil {
			return err
		}
		if err := thlgrCheckFloatRange("wear", wear, thlgrMinWear, thlgrMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := thlgrParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := thlgrOptions{
			OutDir: outDir,
			Style:  style,
			Size:   size,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := thlgrGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := thlgrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texhologrid"},
			thlgrReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Size, report.Size, report.Style, report.Repeat, report.Wear,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thlgrParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "tactical", "cyber", "alien":
		return s, nil
	default:
		return "", fmt.Errorf("expected tactical, cyber, or alien, got %q", raw)
	}
}

func thlgrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func thlgrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func thlgrParseHexColor(s string) (thlgrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return thlgrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return thlgrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return thlgrRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func thlgrGenerateFiles(opts thlgrOptions) (thlgrReport, error) {
	maps, err := thlgrSynthesize(opts)
	if err != nil {
		return thlgrReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return thlgrReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	paths := thlgrPaths{
		Albedo:    filepath.Join(opts.OutDir, "albedo.png"),
		Normal:    filepath.Join(opts.OutDir, "normal.png"),
		Roughness: filepath.Join(opts.OutDir, "roughness.png"),
		AO:        filepath.Join(opts.OutDir, "ao.png"),
		Height:    filepath.Join(opts.OutDir, "height.png"),
	}

	items := []struct {
		path string
		img  *image.NRGBA
	}{
		{paths.Albedo, maps.albedo},
		{paths.Normal, maps.normal},
		{paths.Roughness, maps.roughness},
		{paths.AO, maps.ao},
		{paths.Height, maps.height},
	}
	for _, item := range items {
		if err := thlgrWritePNG(item.path, item.img); err != nil {
			return thlgrReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Maps = paths
	return rep, nil
}

func thlgrWritePNG(path string, img image.Image) error {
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

func thlgrSynthesize(opts thlgrOptions) (*thlgrMaps, error) {
	size := opts.Size
	total := size * size

	hasTint := false
	var tintCol thlgrRGB
	if opts.Tint != "" {
		c, err := thlgrParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	albedoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	roughImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	heightImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	heightBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	var (
		sumLuma   float64
		sumLumaSq float64
		sumRough  float64
		sumHeight float64
	)

	for y := 0; y < size; y++ {
		v := (float64(y) + 0.5) / float64(size)
		for x := 0; x < size; x++ {
			u := (float64(x) + 0.5) / float64(size)
			idx := y*size + x

			var smp thlgrSample
			switch opts.Style {
			case "tactical":
				smp = thlgrEvalTactical(u, v, opts.Repeat, opts.Wear, hasTint, tintCol, seedBase)
			case "cyber":
				smp = thlgrEvalCyber(u, v, opts.Repeat, opts.Wear, hasTint, tintCol, seedBase)
			case "alien":
				smp = thlgrEvalAlien(u, v, opts.Repeat, opts.Wear, hasTint, tintCol, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			smp.height = thlgrClamp(smp.height, 0, 1)
			smp.rough = thlgrClamp(smp.rough, 0.04, 0.98)
			smp.cavity = thlgrClamp(smp.cavity, 0, 1)
			smp.albedo = thlgrClampRGB(smp.albedo)

			heightBuf[idx] = smp.height
			cavityBuf[idx] = smp.cavity

			off := idx * 4
			albedoImg.Pix[off+0] = thlgrToU8(smp.albedo.r)
			albedoImg.Pix[off+1] = thlgrToU8(smp.albedo.g)
			albedoImg.Pix[off+2] = thlgrToU8(smp.albedo.b)
			albedoImg.Pix[off+3] = 255

			rU8 := thlgrToU8(smp.rough)
			roughImg.Pix[off+0] = rU8
			roughImg.Pix[off+1] = rU8
			roughImg.Pix[off+2] = rU8
			roughImg.Pix[off+3] = 255

			hU8 := thlgrToU8(smp.height)
			heightImg.Pix[off+0] = hU8
			heightImg.Pix[off+1] = hU8
			heightImg.Pix[off+2] = hU8
			heightImg.Pix[off+3] = 255

			luma := thlgrLuma(smp.albedo)
			sumLuma += luma
			sumLumaSq += luma * luma
			sumRough += smp.rough
			sumHeight += smp.height
		}
	}

	normalStrength := 4.5
	switch opts.Style {
	case "cyber":
		normalStrength = 5.0
	case "alien":
		normalStrength = 5.5
	}
	normalImg := thlgrBuildNormalMap(heightBuf, size, normalStrength)
	aoImg, meanAO := thlgrBuildAOMap(heightBuf, cavityBuf, size)

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := sumLumaSq*invTotal - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}
	seamDiff := thlgrSeamlessEdgeDiff(albedoImg)

	rep := thlgrReport{
		OutDir:           opts.OutDir,
		Style:            opts.Style,
		Size:             opts.Size,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    meanLuma,
		ContrastStdDev:   math.Sqrt(variance),
		MeanRoughness:    sumRough * invTotal,
		MeanHeight:       sumHeight * invTotal,
		MeanAO:           meanAO,
		SeamlessEdgeDiff: seamDiff,
	}

	return &thlgrMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// thlgrEvalTactical evaluates dark carbon-slate command-deck tiles inlaid with
// electric-cyan coordinate gridlines, crosshair reticles, recessed micro-bevels,
// and glossy glass-like grid channels.
func thlgrEvalTactical(u, v float64, repeat int, wear float64, hasTint bool, tintCol thlgrRGB, seed uint64) thlgrSample {
	repF := float64(repeat)
	gx := u * repF
	gy := v * repF
	cx := int(math.Floor(gx)) % repeat
	cy := int(math.Floor(gy)) % repeat
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	dx := math.Min(fx, 1.0-fx)
	dy := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dx, dy)
	cornerR := math.Hypot(dx, dy)

	// Per-tile deterministic tonal shift and micro-surface grain.
	tileTone := (thlgrHash2D(cx, cy, repeat, repeat, seed^0x11) - 0.5) * 0.055
	grain := thlgrFBM(u, v, repeat*8, repeat*8, 4, seed^0x22)
	brushed := thlgrFBM(u, v, repeat*24, repeat*4, 3, seed^0x33)
	scuffNoise := thlgrFBM(u, v, repeat*6, repeat*12, 4, seed^0x44)
	microScratch := thlgrFBM(u, v, repeat*32, repeat*6, 3, seed^0x55)

	// Recessed micro-bevel and glossy glass-like grid channel along tile perimeter.
	channelHalf := 0.026
	bevelOuter := 0.056
	inChannel := 1.0 - thlgrSmoothstep(channelHalf-0.004, channelHalf+0.004, edgeDist)
	bevelRamp := thlgrSmoothstep(channelHalf, bevelOuter, edgeDist)

	// Primary electric-cyan coordinate gridline inside channel.
	primaryLine := 1.0 - thlgrSmoothstep(0.004, 0.013, edgeDist)
	primaryHalo := 1.0 - thlgrSmoothstep(0.008, 0.036, edgeDist)

	// Secondary 4x4 interior coordinate sub-grid.
	subX := fx * 4.0
	subY := fy * 4.0
	sfx := subX - math.Floor(subX)
	sfy := subY - math.Floor(subY)
	subEdge := math.Min(math.Min(sfx, 1.0-sfx), math.Min(sfy, 1.0-sfy))
	subGroove := (1.0 - thlgrSmoothstep(0.014, 0.032, subEdge)) * thlgrSmoothstep(bevelOuter, bevelOuter+0.02, edgeDist)
	subLine := (1.0 - thlgrSmoothstep(0.005, 0.018, subEdge)) * thlgrSmoothstep(bevelOuter, bevelOuter+0.02, edgeDist)

	// Crosshair reticles at primary tile intersections.
	ringBand := 1.0 - thlgrSmoothstep(0.004, 0.013, math.Abs(cornerR-0.095))
	tickAxis := math.Max(1.0-thlgrSmoothstep(0.003, 0.009, dx), 1.0-thlgrSmoothstep(0.003, 0.009, dy))
	tickSpan := thlgrSmoothstep(0.048, 0.056, cornerR) * (1.0 - thlgrSmoothstep(0.140, 0.152, cornerR))
	reticleTicks := tickAxis * tickSpan
	centerDot := 1.0 - thlgrSmoothstep(0.012, 0.024, cornerR)

	// Subtle L-shaped tactical corner brackets inside each tile.
	inBracketBox := thlgrSmoothstep(0.070, 0.075, dx) * (1.0 - thlgrSmoothstep(0.135, 0.142, dx)) *
		thlgrSmoothstep(0.070, 0.075, dy) * (1.0 - thlgrSmoothstep(0.135, 0.142, dy))
	bracketEdge := math.Max(
		1.0-thlgrSmoothstep(0.004, 0.010, math.Abs(dx-0.076)),
		1.0-thlgrSmoothstep(0.004, 0.010, math.Abs(dy-0.076)),
	)
	cornerBracket := inBracketBox * bracketEdge

	reticleGlow := thlgrClamp(ringBand*0.85+reticleTicks*0.90+centerDot*1.0+cornerBracket*0.55, 0, 1)

	// Energy color palette (electric cyan by default, overridden by -tint).
	energyCore := thlgrRGB{0.10, 0.92, 1.00}
	energyHalo := thlgrRGB{0.02, 0.42, 0.58}
	if hasTint {
		energyCore = tintCol
		energyHalo = thlgrScaleRGB(tintCol, 0.48)
	}

	// Dark carbon-slate deck plate color.
	baseSlate := thlgrRGB{0.095, 0.112, 0.142}
	slateShift := tileTone + (grain-0.5)*0.035 + (brushed-0.5)*0.022
	deckCol := thlgrRGB{
		r: baseSlate.r + slateShift*0.85,
		g: baseSlate.g + slateShift*0.95,
		b: baseSlate.b + slateShift*1.12,
	}

	// Glassy recessed channel substrate is darker cool slate beneath the cyan glow.
	channelCol := thlgrRGB{0.035, 0.055, 0.082}
	col := thlgrLerpRGB(channelCol, deckCol, bevelRamp)

	// Subtle metallic edge highlight along bevel lip.
	bevelLip := thlgrSmoothstep(channelHalf+0.002, bevelOuter-0.006, edgeDist) * (1.0 - thlgrSmoothstep(bevelOuter-0.006, bevelOuter+0.010, edgeDist))
	col = thlgrAddRGB(col, thlgrScaleRGB(thlgrRGB{0.14, 0.17, 0.22}, bevelLip*0.65))

	// Wear: light scuffs and micro-scratches on the carbon-slate deck.
	scuffMask := thlgrSmoothstep(0.62-wear*0.26, 0.86-wear*0.18, scuffNoise*0.65+microScratch*0.35) * wear * bevelRamp
	col = thlgrLerpRGB(col, thlgrRGB{0.24, 0.27, 0.31}, scuffMask*0.42)

	// Composite holographic gridlines and crosshair reticles.
	glowTotal := thlgrClamp(primaryLine*1.0+subLine*0.45+reticleGlow*0.92, 0, 1)
	haloTotal := thlgrClamp(primaryHalo*0.55+subGroove*0.20+reticleGlow*0.35, 0, 1)
	col = thlgrAddRGB(col, thlgrScaleRGB(energyHalo, haloTotal*0.75))
	col = thlgrLerpRGB(col, energyCore, glowTotal*0.88)

	// Heightfield: flat tile plateau, recessed bevel & channel, micro sub-grooves, subtle wear.
	h := 0.72*bevelRamp + 0.22*(1.0-bevelRamp)
	h -= subGroove * 0.08
	h -= reticleGlow * 0.04
	h += (grain-0.5)*0.025 + (brushed-0.5)*0.015
	h -= scuffMask * 0.035

	// Roughness: glossy glass-like grid channels (~0.10) vs satin-matte carbon-slate (~0.50).
	rough := thlgrLerp(0.10, 0.48+(grain-0.5)*0.10+(brushed-0.5)*0.06, bevelRamp)
	rough = thlgrLerp(rough, 0.13, thlgrClamp(subGroove*0.85+reticleGlow*0.80, 0, 1))
	rough += scuffMask * 0.24
	rough += (1.0 - bevelRamp) * wear * 0.04

	// Analytical cavity in channels and sub-grooves.
	cavity := inChannel*0.55 + subGroove*0.25 + (1.0-bevelRamp)*0.25

	return thlgrSample{
		albedo: col,
		height: h,
		rough:  rough,
		cavity: cavity,
	}
}

// thlgrEvalCyber evaluates matte-charcoal synth-deck plating traced with glowing
// magenta-and-amber orthogonal PCB circuit buses, solder node vias, and scuffed
// industrial floor wear.
func thlgrEvalCyber(u, v float64, repeat int, wear float64, hasTint bool, tintCol thlgrRGB, seed uint64) thlgrSample {
	repF := float64(repeat)
	px := u * repF
	py := v * repF
	pfx := px - math.Floor(px)
	pfy := py - math.Floor(py)
	panelEdge := math.Min(math.Min(pfx, 1.0-pfx), math.Min(pfy, 1.0-pfy))
	panelSeam := 1.0 - thlgrSmoothstep(0.008, 0.024, panelEdge)

	// Seamless edge-connected PCB routing grid (4x4 sub-cells per deck panel).
	gridN := repeat * 4
	gridF := float64(gridN)
	gx := u * gridF
	gy := v * gridF
	ix := int(math.Floor(gx)) % gridN
	iy := int(math.Floor(gy)) % gridN
	lx := (gx - math.Floor(gx)) - 0.5 // [-0.5, 0.5]
	ly := (gy - math.Floor(gy)) - 0.5 // [-0.5, 0.5]

	// Edge connectivity bits shared across adjacent cells (toroidally wrapped).
	nConn, nAmber := thlgrCyberEdge(ix, iy, gridN, true, seed)
	sConn, sAmber := thlgrCyberEdge(ix, (iy+1)%gridN, gridN, true, seed)
	wConn, wAmber := thlgrCyberEdge(ix, iy, gridN, false, seed)
	eConn, eAmber := thlgrCyberEdge((ix+1)%gridN, iy, gridN, false, seed)

	portCount := 0
	if nConn {
		portCount++
	}
	if sConn {
		portCount++
	}
	if wConn {
		portCount++
	}
	if eConn {
		portCount++
	}

	// Evaluate distance to active orthogonal bus segments and parallel sub-lanes.
	distMagenta := 10.0
	distAmber := 10.0
	updateBus := func(d float64, isAmber bool) {
		if isAmber {
			if d < distAmber {
				distAmber = d
			}
		} else {
			if d < distMagenta {
				distMagenta = d
			}
		}
	}

	// Dual parallel lanes offset by +-0.075 for dense industrial PCB bus look.
	laneOffsets := [2]float64{-0.065, 0.065}
	if nConn {
		for _, lo := range laneOffsets {
			d := thlgrSegDist(lx, ly, lo, -0.5, lo, 0.0)
			updateBus(d, nAmber)
		}
	}
	if sConn {
		for _, lo := range laneOffsets {
			d := thlgrSegDist(lx, ly, lo, 0.0, lo, 0.5)
			updateBus(d, sAmber)
		}
	}
	if wConn {
		for _, lo := range laneOffsets {
			d := thlgrSegDist(lx, ly, -0.5, lo, 0.0, lo)
			updateBus(d, wAmber)
		}
	}
	if eConn {
		for _, lo := range laneOffsets {
			d := thlgrSegDist(lx, ly, 0.0, lo, 0.5, lo)
			updateBus(d, eAmber)
		}
	}

	// Chamfered diagonal bridge at cell center when perpendicular ports meet.
	if (nConn && eConn) || (sConn && wConn) || (nConn && wConn) || (sConn && eConn) {
		diagAmber := (nConn && nAmber) || (sConn && sAmber) || (wConn && wAmber) || (eConn && eAmber)
		dCenter := math.Hypot(lx, ly)
		updateBus(math.Abs(dCenter-0.065), diagAmber)
	}

	// Solder node vias at trace endpoints, junctions, or selected isolated cells.
	cellHash := thlgrHash2D(ix, iy, gridN, gridN, seed^0x777)
	hasVia := portCount == 1 || portCount >= 3 || (portCount == 0 && cellHash > 0.62)
	rCenter := math.Hypot(lx, ly)
	viaHole := 0.0
	viaRing := 0.0
	if hasVia {
		viaHole = 1.0 - thlgrSmoothstep(0.062, 0.082, rCenter)
		viaRing = thlgrSmoothstep(0.074, 0.095, rCenter) * (1.0 - thlgrSmoothstep(0.165, 0.195, rCenter))
	}

	// Trace masks (core + soft neon halo).
	traceWidth := 0.024
	magCore := 1.0 - thlgrSmoothstep(traceWidth*0.55, traceWidth*1.25, distMagenta)
	magHalo := 1.0 - thlgrSmoothstep(traceWidth, traceWidth*4.2, distMagenta)
	ambCore := 1.0 - thlgrSmoothstep(traceWidth*0.55, traceWidth*1.25, distAmber)
	ambHalo := 1.0 - thlgrSmoothstep(traceWidth, traceWidth*4.2, distAmber)
	// Suppress traces slightly inside via hole.
	holeCut := 1.0 - viaHole
	magCore *= holeCut
	ambCore *= holeCut

	// Matte-charcoal synth-deck noise and scuffed industrial floor wear.
	deckGrain := thlgrFBM(u, v, repeat*8, repeat*8, 4, seed^0x301)
	scuffStreak := thlgrFBM(u, v, repeat*16, repeat*4, 4, seed^0x302)
	grimePatch := thlgrFBM(u, v, repeat*4, repeat*4, 4, seed^0x303)
	edgeChip := thlgrFBM(u, v, repeat*24, repeat*24, 3, seed^0x304)

	scuffMask := thlgrSmoothstep(0.58-wear*0.28, 0.85-wear*0.20, scuffStreak*0.65+edgeChip*0.35) * wear
	seamChip := (1.0 - thlgrSmoothstep(0.016, 0.055, panelEdge)) * thlgrSmoothstep(0.45, 0.78, edgeChip) * wear

	// Palette: matte charcoal deck + magenta & amber buses.
	magentaCol := thlgrRGB{1.00, 0.14, 0.62}
	amberCol := thlgrRGB{1.00, 0.68, 0.10}
	if hasTint {
		magentaCol = tintCol
		// Derive complementary warm/shifted secondary accent from tint.
		amberCol = thlgrRGB{
			r: thlgrClamp(tintCol.g*0.85+0.20, 0, 1),
			g: thlgrClamp(tintCol.b*0.75+0.25, 0, 1),
			b: thlgrClamp(tintCol.r*0.60+0.08, 0, 1),
		}
	}

	deckTone := 0.115 + (deckGrain-0.5)*0.032 + (grimePatch-0.5)*0.025
	col := thlgrRGB{deckTone * 0.96, deckTone * 1.00, deckTone * 1.10}

	// Darken recessed panel seams.
	col = thlgrLerpRGB(col, thlgrRGB{0.04, 0.045, 0.055}, panelSeam*0.82)

	// Industrial scuffs & exposed metallic edge chipping along seams.
	col = thlgrLerpRGB(col, thlgrRGB{0.26, 0.27, 0.30}, scuffMask*0.45)
	col = thlgrLerpRGB(col, thlgrRGB{0.44, 0.46, 0.50}, seamChip*0.55)

	// Solder node via ring (warm metallic solder alloy) and dark recessed bore.
	solderCol := thlgrRGB{0.68, 0.64, 0.54}
	col = thlgrLerpRGB(col, solderCol, viaRing*0.85)
	col = thlgrLerpRGB(col, thlgrRGB{0.025, 0.028, 0.036}, viaHole*0.95)

	// Composite glowing magenta & amber PCB buses.
	col = thlgrAddRGB(col, thlgrScaleRGB(magentaCol, magHalo*0.24))
	col = thlgrAddRGB(col, thlgrScaleRGB(amberCol, ambHalo*0.24))
	col = thlgrLerpRGB(col, magentaCol, magCore*0.92)
	col = thlgrLerpRGB(col, amberCol, ambCore*0.92)

	// Heightfield: synth-deck base, recessed seams, raised PCB buses & solder rings, recessed via holes.
	traceMask := math.Max(magCore, ambCore)
	h := 0.54 + (deckGrain-0.5)*0.035
	h -= panelSeam * 0.22
	h += traceMask * 0.12
	h += viaRing * 0.16
	h -= viaHole * 0.34
	h -= scuffMask * 0.03

	// Roughness: matte charcoal plating (~0.66), smoother semi-gloss traces (~0.24) & solder rings (~0.28).
	rough := 0.66 + (deckGrain-0.5)*0.10 + (grimePatch-0.5)*0.08
	rough = thlgrLerp(rough, 0.24, traceMask*0.90)
	rough = thlgrLerp(rough, 0.28, viaRing*0.85)
	rough = thlgrLerp(rough, 0.85, viaHole*0.90)
	rough += scuffMask * 0.16
	rough -= seamChip * 0.22

	cavity := panelSeam*0.65 + viaHole*0.85

	return thlgrSample{
		albedo: col,
		height: h,
		rough:  rough,
		cavity: cavity,
	}
}

func thlgrCyberEdge(ix, iy, gridN int, horizontal bool, seed uint64) (active bool, isAmber bool) {
	salt := uint64(0x5511)
	if !horizontal {
		salt = uint64(0x9933)
	}
	h := thlgrHash2D(ix, iy, gridN, gridN, seed^salt)
	if h < 0.44 {
		return false, false
	}
	hCol := thlgrHash2D(ix, iy, gridN, gridN, seed^(salt^0x3C3C))
	return true, hCol > 0.52
}

// thlgrEvalAlien evaluates deep iridescent indigo-black bio-alloy plates laced
// with pulsing emerald-teal hexagonal energy conduits, concentric harmonic rings,
// and smooth low-roughness crystal nodes.
func thlgrEvalAlien(u, v float64, repeat int, wear float64, hasTint bool, tintCol thlgrRGB, seed uint64) thlgrSample {
	nx := repeat * 2
	nyPairs := repeat
	sqrt3 := math.Sqrt(3.0)

	px := u * float64(nx)
	py := v * float64(nyPairs)

	baseIX := int(math.Floor(px))
	baseIY := int(math.Floor(py))

	d1 := 1e9
	d2 := 1e9
	bestCellX := 0
	bestCellY := 0
	bestSub := 0

	// Search nearest and second-nearest hex centers on the torus across both sub-lattices.
	for sub := 0; sub < 2; sub++ {
		off := 0.0
		if sub == 1 {
			off = 0.5
		}
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				cx := float64(baseIX+dx) + off
				cy := float64(baseIY+dy) + off
				ddx := px - cx
				ddy := (py - cy) * sqrt3
				dist := math.Hypot(ddx, ddy)
				if dist < d1 {
					d2 = d1
					d1 = dist
					bestCellX = thlgrMod(baseIX+dx, nx)
					bestCellY = thlgrMod(baseIY+dy, nyPairs)
					bestSub = sub
				} else if dist < d2 {
					d2 = dist
				}
			}
		}
	}

	// Exact perpendicular distance to hex conduit boundary.
	edgeDist := (d2 - d1) * 0.5
	rDist := d1

	cellHash := thlgrHash2D(bestCellX*2+bestSub, bestCellY, nx*2, nyPairs, seed^0xA11E)
	pulsePhase := thlgrHash2D(bestCellX*2+bestSub, bestCellY, nx*2, nyPairs, seed^0xB22F) * math.Pi * 2.0

	// Domain-warped periodic bio-alloy micro-flow and iridescence field.
	warpX := thlgrFBM(u, v, repeat*4, repeat*4, 3, seed^0x601)
	warpY := thlgrFBM(u, v, repeat*4, repeat*4, 3, seed^0x602)
	bioGrain := thlgrFBM(u+0.03*(warpX-0.5), v+0.03*(warpY-0.5), repeat*8, repeat*8, 4, seed^0x603)
	patinaNoise := thlgrFBM(u, v, repeat*12, repeat*12, 4, seed^0x604)

	// Hexagonal energy conduits along cell boundaries.
	conduitGroove := 1.0 - thlgrSmoothstep(0.032, 0.072, edgeDist)
	conduitCore := 1.0 - thlgrSmoothstep(0.010, 0.030, edgeDist)
	conduitHalo := 1.0 - thlgrSmoothstep(0.018, 0.095, edgeDist)
	pulseMod := 0.72 + 0.28*math.Sin(pulsePhase+bioGrain*4.5)

	// Concentric harmonic rings inside each bio-alloy hex plate.
	ringBand := thlgrSmoothstep(0.145, 0.175, rDist) * (1.0 - thlgrSmoothstep(0.39, 0.44, rDist)) * (1.0 - conduitGroove)
	harmonicWave := 0.5 + 0.5*math.Sin(rDist*46.0+pulsePhase*0.5)
	harmonicRing := thlgrSmoothstep(0.76, 0.94, harmonicWave) * ringBand

	// Smooth low-roughness crystal node at hex center.
	nodeOuter := 1.0 - thlgrSmoothstep(0.105, 0.142, rDist)
	nodeCore := 1.0 - thlgrSmoothstep(0.035, 0.078, rDist)
	nodeRim := thlgrSmoothstep(0.088, 0.112, rDist) * (1.0 - thlgrSmoothstep(0.112, 0.142, rDist))

	// Palette: deep iridescent indigo-black bio-alloy + emerald-teal energy.
	energyCore := thlgrRGB{0.05, 0.96, 0.74}
	energyDeep := thlgrRGB{0.02, 0.44, 0.42}
	if hasTint {
		energyCore = tintCol
		energyDeep = thlgrScaleRGB(tintCol, 0.45)
	}

	// Iridescent indigo-violet-teal bio-alloy sheen.
	iridPhase := bioGrain*2.6 + rDist*2.2 + cellHash*1.4
	bioBase := thlgrRGB{
		r: 0.058 + 0.035*(0.5+0.5*math.Cos(iridPhase*2.4+0.6)),
		g: 0.062 + 0.042*(0.5+0.5*math.Cos(iridPhase*2.4+2.4)),
		b: 0.135 + 0.075*(0.5+0.5*math.Cos(iridPhase*2.4+4.1)),
	}
	if hasTint {
		bioBase = thlgrLerpRGB(bioBase, thlgrScaleRGB(tintCol, 0.22), 0.25)
	}

	// Wear adds subtle bio-alloy pitting and matte oxidation patina.
	wearMask := thlgrSmoothstep(0.60-wear*0.26, 0.85-wear*0.18, patinaNoise) * wear * (1.0 - conduitGroove) * (1.0 - nodeOuter)
	col := thlgrLerpRGB(bioBase, thlgrRGB{0.14, 0.16, 0.21}, wearMask*0.42)

	// Darken recessed conduit channel floor before adding energy glow.
	col = thlgrLerpRGB(col, thlgrRGB{0.015, 0.035, 0.048}, conduitGroove*0.78)

	// Composite emerald-teal conduits, harmonic rings, and crystal nodes.
	col = thlgrAddRGB(col, thlgrScaleRGB(energyDeep, conduitHalo*pulseMod*0.65))
	col = thlgrLerpRGB(col, energyCore, conduitCore*pulseMod*0.92)
	col = thlgrAddRGB(col, thlgrScaleRGB(energyDeep, harmonicRing*0.55))
	col = thlgrLerpRGB(col, energyCore, harmonicRing*0.48)

	// Crystal node: dark glossy jewel shell with luminous core & crisp rim.
	crystalShell := thlgrLerpRGB(thlgrRGB{0.04, 0.16, 0.22}, energyCore, 0.35)
	col = thlgrLerpRGB(col, crystalShell, nodeOuter*0.85)
	col = thlgrAddRGB(col, thlgrScaleRGB(energyCore, nodeRim*0.42))
	col = thlgrLerpRGB(col, thlgrLerpRGB(energyCore, thlgrRGB{0.82, 1.0, 0.96}, 0.35), nodeCore*0.92)

	// Heightfield: gently domed hex plate, recessed conduit grooves, harmonic micro-grooves, raised crystal node.
	dome := 1.0 - thlgrClamp(rDist/0.55, 0, 1)*0.16
	h := 0.56*dome*(1.0-conduitGroove) + 0.16*conduitGroove
	h -= harmonicRing * 0.065
	h += nodeOuter * (0.28 * (1.0 - thlgrClamp(rDist/0.145, 0, 1)*0.45))
	h += (bioGrain - 0.5) * 0.03
	h -= wearMask * 0.04

	// Roughness: brushed bio-alloy (~0.36), glassy conduits (~0.16), smooth crystal nodes (~0.08).
	rough := 0.36 + (bioGrain-0.5)*0.08
	rough = thlgrLerp(rough, 0.16, conduitGroove*0.85)
	rough = thlgrLerp(rough, 0.20, harmonicRing*0.70)
	rough = thlgrLerp(rough, 0.08, nodeOuter*0.95)
	rough += wearMask * 0.28

	cavity := conduitGroove*0.72 + harmonicRing*0.24

	return thlgrSample{
		albedo: col,
		height: h,
		rough:  rough,
		cavity: cavity,
	}
}

func thlgrBuildNormalMap(height []float64, size int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	sampleH := func(x, y int) float64 {
		return height[thlgrMod(y, size)*size+thlgrMod(x, size)]
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			tl := sampleH(x-1, y-1)
			t := sampleH(x, y-1)
			tr := sampleH(x+1, y-1)
			l := sampleH(x-1, y)
			r := sampleH(x+1, y)
			bl := sampleH(x-1, y+1)
			b := sampleH(x, y+1)
			br := sampleH(x+1, y+1)

			gx := (tr + 2.0*r + br) - (tl + 2.0*l + bl)
			gy := (bl + 2.0*b + br) - (tl + 2.0*t + tr)

			nx := -gx * strength * 0.25
			ny := -gy * strength * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := (y*size + x) * 4
			img.Pix[off+0] = thlgrToU8(nx*0.5 + 0.5)
			img.Pix[off+1] = thlgrToU8(ny*0.5 + 0.5)
			img.Pix[off+2] = thlgrToU8(nz*0.5 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func thlgrBuildAOMap(height, cavity []float64, size int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	sampleH := func(x, y int) float64 {
		return height[thlgrMod(y, size)*size+thlgrMod(x, size)]
	}

	r1 := 1
	r2 := 3
	if size >= 256 {
		r2 = 4
	}
	offsets := [8][2]int{
		{r1, 0}, {-r1, 0}, {0, r1}, {0, -r1},
		{r2, r2}, {-r2, r2}, {r2, -r2}, {-r2, -r2},
	}

	var sumAO float64
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			idx := y*size + x
			hc := height[idx]
			var occ float64
			for _, d := range offsets {
				diff := sampleH(x+d[0], y+d[1]) - hc
				if diff > 0 {
					occ += diff
				}
			}
			occ = (occ / float64(len(offsets))) * 2.2
			ao := 1.0 - thlgrClamp(occ+cavity[idx]*0.42, 0, 0.85)
			sumAO += ao

			v := thlgrToU8(ao)
			off := idx * 4
			img.Pix[off+0] = v
			img.Pix[off+1] = v
			img.Pix[off+2] = v
			img.Pix[off+3] = 255
		}
	}
	return img, sumAO / float64(size*size)
}

func thlgrSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		oL := (y*w + 0) * 4
		oR := (y*w + (w - 1)) * 4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[oL+c])-float64(img.Pix[oR+c])) / 255.0
		}
	}
	for x := 0; x < w; x++ {
		oT := (0*w + x) * 4
		oB := ((h-1)*w + x) * 4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[oT+c])-float64(img.Pix[oB+c])) / 255.0
		}
	}
	return sum / float64((h+w)*3)
}

func thlgrSegDist(px, py, ax, ay, bx, by float64) float64 {
	vx, vy := bx-ax, by-ay
	wx, wy := px-ax, py-ay
	den := vx*vx + vy*vy
	if den <= 1e-12 {
		return math.Hypot(wx, wy)
	}
	t := thlgrClamp((wx*vx+wy*vy)/den, 0, 1)
	return math.Hypot(wx-t*vx, wy-t*vy)
}

func thlgrFBM(u, v float64, baseX, baseY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := baseX, baseY
	for i := 0; i < octaves; i++ {
		sum += amp * thlgrValueNoise(u, v, px, py, seed+uint64(i)*0x9E3779B9)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func thlgrValueNoise(u, v float64, px, py int, seed uint64) float64 {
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
	tx = tx * tx * (3.0 - 2.0*tx)
	ty = ty * ty * (3.0 - 2.0*ty)

	v00 := thlgrHash2D(x0, y0, px, py, seed)
	v10 := thlgrHash2D(x0+1, y0, px, py, seed)
	v01 := thlgrHash2D(x0, y0+1, px, py, seed)
	v11 := thlgrHash2D(x0+1, y0+1, px, py, seed)

	a := v00 + (v10-v00)*tx
	b := v01 + (v11-v01)*tx
	return a + (b-a)*ty
}

func thlgrHash2D(ix, iy, px, py int, seed uint64) float64 {
	wx := uint64(thlgrMod(ix, px))
	wy := uint64(thlgrMod(iy, py))
	z := seed ^ (wx * 0x9E3779B97F4A7C15) ^ (wy * 0xBF58476D1CE4E5B9)
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z ^= z >> 31
	return float64(z&0xFFFFFFFF) / float64(0x100000000)
}

func thlgrMod(a, n int) int {
	if n <= 0 {
		return 0
	}
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func thlgrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thlgrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func thlgrSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := thlgrClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func thlgrLerpRGB(a, b thlgrRGB, t float64) thlgrRGB {
	return thlgrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func thlgrAddRGB(a, b thlgrRGB) thlgrRGB {
	return thlgrRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func thlgrScaleRGB(c thlgrRGB, s float64) thlgrRGB {
	return thlgrRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func thlgrClampRGB(c thlgrRGB) thlgrRGB {
	return thlgrRGB{
		r: thlgrClamp(c.r, 0, 1),
		g: thlgrClamp(c.g, 0, 1),
		b: thlgrClamp(c.b, 0, 1),
	}
}

func thlgrLuma(c thlgrRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func thlgrToU8(v float64) uint8 {
	return uint8(math.Round(thlgrClamp(v, 0, 1) * 255.0))
}
