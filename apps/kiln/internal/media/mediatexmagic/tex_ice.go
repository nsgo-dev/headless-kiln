package mediatexmagic

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexIceMode names a procedural glacial ice, frost, frozen lake, or snow crust synthesis mode.
type TexIceMode string

const (
	TexIceGlacier    TexIceMode = "glacier"
	TexIceFrost      TexIceMode = "frost"
	TexIceFrozenLake TexIceMode = "frozen-lake"
	TexIceSnowCrust  TexIceMode = "snow-crust"
)

const (
	DefaultTexIceMode   = TexIceGlacier
	DefaultTexIceWidth  = 512
	DefaultTexIceHeight = 512
	MinTexIceDim        = 16
	MaxTexIceDim        = 4096
	DefaultTexIceScale  = 6
	MinTexIceScale      = 2
	MaxTexIceScale      = 32
	DefaultTexIceCracks = 0.55
	MinTexIceCracks     = 0.0
	MaxTexIceCracks     = 1.0
	DefaultTexIceFrost  = 0.4
	MinTexIceFrost      = 0.0
	MaxTexIceFrost      = 1.0
	DefaultTexIceSeed   = int64(1)
)

const ticeTwoPi = 2.0 * math.Pi

// ListTexIceModes returns all supported texice mode names in canonical order.
func ListTexIceModes() []string {
	return []string{
		string(TexIceGlacier),
		string(TexIceFrost),
		string(TexIceFrozenLake),
		string(TexIceSnowCrust),
	}
}

// ParseTexIceMode validates and normalizes a texice mode name.
func ParseTexIceMode(raw string) (TexIceMode, error) {
	m := TexIceMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexIceGlacier, TexIceFrost, TexIceFrozenLake, TexIceSnowCrust:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex ice mode %q (want %s)", raw, strings.Join(ListTexIceModes(), ", "))
	}
}

// TexIceOptions configures GenerateTexIce and GenerateTexIceFile.
// Zero-value fields use defaults; set CracksSet or FrostSet to explicitly pass 0.
type TexIceOptions struct {
	Width        int
	Height       int
	Mode         TexIceMode
	Scale        int
	Cracks       float64
	CracksSet    bool
	Frost        float64
	FrostSet     bool
	DepthColor   string
	SurfaceColor string
	HeightMap    bool
	Seed         int64
}

// DefaultTexIceOptions returns TexIceOptions populated with defaults.
func DefaultTexIceOptions() TexIceOptions {
	return TexIceOptions{
		Width:     DefaultTexIceWidth,
		Height:    DefaultTexIceHeight,
		Mode:      DefaultTexIceMode,
		Scale:     DefaultTexIceScale,
		Cracks:    DefaultTexIceCracks,
		CracksSet: true,
		Frost:     DefaultTexIceFrost,
		FrostSet:  true,
		Seed:      DefaultTexIceSeed,
	}
}

// TexIceReport summarizes a generated seamless tileable ice, frost, or snow texture.
type TexIceReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Scale            int     `json:"scale"`
	Cracks           float64 `json:"cracks"`
	Frost            float64 `json:"frost"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type ticeParams struct {
	width        int
	height       int
	mode         TexIceMode
	scale        int
	cracks       float64
	frost        float64
	depthColor   [3]float64
	surfaceColor [3]float64
	heightMap    bool
	seed         int64
}

type ticeVoronoiSample struct {
	f1       float64
	f2       float64
	edge     float64
	edgeDist float64
	cellID   float64
}

// GenerateTexIce synthesizes a strictly 2D-periodic seamless tileable glacial ice, frost, frozen-lake, or snow-crust texture.
func GenerateTexIce(opts TexIceOptions) (*image.NRGBA, TexIceReport, error) {
	p, err := ticeResolve(opts)
	if err != nil {
		return nil, TexIceReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var heightVal float64

			switch p.mode {
			case TexIceFrost:
				rgb, heightVal = ticeEvalFrost(u, v, p)
			case TexIceFrozenLake:
				rgb, heightVal = ticeEvalFrozenLake(u, v, p)
			case TexIceSnowCrust:
				rgb, heightVal = ticeEvalSnowCrust(u, v, p)
			default: // TexIceGlacier
				rgb, heightVal = ticeEvalGlacier(u, v, p)
			}

			o := rowOff + x*4
			if p.heightMap {
				g := ticeQuantizeU8(heightVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := ticeQuantizeU8(rgb[0])
				g := ticeQuantizeU8(rgb[1])
				b := ticeQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := ticeSeamMAE(img)
	report := TexIceReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Scale:            p.scale,
		Cracks:           ticeRound6(p.cracks),
		Frost:            ticeRound6(p.frost),
		HeightMap:        p.heightMap,
		MeanLuminance:    ticeRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: ticeRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexIceFile generates a seamless ice/frost/snow texture and writes it atomically as PNG.
func GenerateTexIceFile(outPath string, opts TexIceOptions) (TexIceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexIceReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexIce(opts)
	if err != nil {
		return TexIceReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexIceReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexIceReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func ticeDefaultPalette(mode TexIceMode) (depthHex, surfaceHex string) {
	switch mode {
	case TexIceFrost:
		return "#1C3F5E", "#F2FAFF"
	case TexIceFrozenLake:
		return "#071B30", "#DCEEF7"
	case TexIceSnowCrust:
		return "#7A9EB8", "#F4F9FC"
	default: // TexIceGlacier
		return "#0B3C5D", "#E8F7FF"
	}
}

func ticeResolve(opts TexIceOptions) (ticeParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexIceMode
	}
	mode, err := ParseTexIceMode(string(mode))
	if err != nil {
		return ticeParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexIceWidth
	}
	if w < MinTexIceDim || w > MaxTexIceDim {
		return ticeParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexIceDim, MaxTexIceDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexIceHeight
	}
	if h < MinTexIceDim || h > MaxTexIceDim {
		return ticeParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexIceDim, MaxTexIceDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexIceScale
	}
	if scale < MinTexIceScale || scale > MaxTexIceScale {
		return ticeParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexIceScale, MaxTexIceScale, scale)
	}

	cracks := opts.Cracks
	if !opts.CracksSet && cracks == 0 {
		cracks = DefaultTexIceCracks
	}
	if math.IsNaN(cracks) || math.IsInf(cracks, 0) || cracks < MinTexIceCracks || cracks > MaxTexIceCracks {
		return ticeParams{}, fmt.Errorf("media: cracks must be between %g and %g, got %v", MinTexIceCracks, MaxTexIceCracks, cracks)
	}

	frost := opts.Frost
	if !opts.FrostSet && frost == 0 {
		frost = DefaultTexIceFrost
	}
	if math.IsNaN(frost) || math.IsInf(frost, 0) || frost < MinTexIceFrost || frost > MaxTexIceFrost {
		return ticeParams{}, fmt.Errorf("media: frost must be between %g and %g, got %v", MinTexIceFrost, MaxTexIceFrost, frost)
	}

	defDepth, defSurface := ticeDefaultPalette(mode)

	depthStr := strings.TrimSpace(opts.DepthColor)
	if depthStr == "" {
		depthStr = defDepth
	}
	depthCol, err := ticeParseHexRGB(depthStr)
	if err != nil {
		return ticeParams{}, diag.Usagef("-depth-color: %v", err)
	}

	surfaceStr := strings.TrimSpace(opts.SurfaceColor)
	if surfaceStr == "" {
		surfaceStr = defSurface
	}
	surfaceCol, err := ticeParseHexRGB(surfaceStr)
	if err != nil {
		return ticeParams{}, diag.Usagef("-surface-color: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexIceSeed
	}

	return ticeParams{
		width:        w,
		height:       h,
		mode:         mode,
		scale:        scale,
		cracks:       cracks,
		frost:        frost,
		depthColor:   depthCol,
		surfaceColor: surfaceCol,
		heightMap:    opts.HeightMap,
		seed:         seed,
	}, nil
}

// ticeEvalGlacier synthesizes translucent deep cyan/cobalt glacial ice with multi-layer periodic
// Voronoi stress fractures, milky trapped air-bubble clouds, and sharp bright fracture ridges.
func ticeEvalGlacier(u, v float64, p ticeParams) ([3]float64, float64) {
	wu, wv := ticeDomainWarp(u, v, p.scale, p.scale, 0.22, p.seed+101)

	// Subsurface parallax-shifted Voronoi fractures simulate depth inside translucent ice.
	deepVor := ticeVoronoi(wu+0.024, wv+0.017, p.scale, p.scale, p.seed+211)
	deepCrack := (1.0 - ticeSmoothstep(0.01, 0.14+0.10*p.cracks, deepVor.edgeDist)) * p.cracks

	// Primary surface stress fractures with sharp bright ridges.
	surfVor := ticeVoronoi(wu, wv, p.scale, p.scale, p.seed+307)
	crackWidth := 0.025 + 0.065*p.cracks
	primaryCrack := (1.0 - ticeSmoothstep(0.004, crackWidth, surfVor.edgeDist)) * p.cracks
	crackRidge := (1.0 - ticeSmoothstep(0.008, crackWidth*2.1, surfVor.edgeDist)) * p.cracks

	// Secondary fine internal stress web.
	fineVor := ticeVoronoi(wu+0.13, wv+0.29, p.scale*2, p.scale*2, p.seed+409)
	fineCrack := (1.0 - ticeSmoothstep(0.006, 0.055+0.04*p.cracks, fineVor.edgeDist)) * p.cracks * 0.65

	// Translucent glacier depth variation and trapped milky air-bubble clouds.
	depthBody := ticeFBM(wu, wv, p.scale, p.scale, 4, p.seed+503)
	cloudMacro := ticeFBM(u+0.31, v+0.17, p.scale*2, p.scale*2, 4, p.seed+617)
	bubbleVor := ticeVoronoi(u+0.07, v+0.41, p.scale*4, p.scale*4, p.seed+733)
	bubbleSpots := 1.0 - ticeSmoothstep(0.08, 0.34, bubbleVor.f1)
	milkyCloud := ticeClamp01(ticeSmoothstep(0.38, 0.80, cloudMacro)*0.55 + bubbleSpots*ticeSmoothstep(0.32, 0.72, cloudMacro)*0.65)

	// Surface frost dusting collects along fracture ridges and micro-relief.
	frostNoise := ticeFBM(wu+0.53, wv+0.19, p.scale*3, p.scale*3, 3, p.seed+821)
	frostMask := ticeClamp01(p.frost * (0.45 + 0.55*ticeSmoothstep(0.28, 0.78, frostNoise) + 0.35*crackRidge))

	// Color ramp: deep cobalt/cyan core -> glowing mid-cyan -> milky bubbles -> crisp fracture ridges -> frost.
	deepRGB := ticeScaleRGB(p.depthColor, 0.68)
	midCyan := ticeLerpRGB(p.depthColor, p.surfaceColor, 0.38)
	brightCyan := ticeLerpRGB(p.depthColor, p.surfaceColor, 0.68)

	rgb := ticeLerpRGB(deepRGB, midCyan, ticeSmoothstep(0.18, 0.82, depthBody))
	rgb = ticeLerpRGB(rgb, brightCyan, deepCrack*0.48)
	rgb = ticeLerpRGB(rgb, ticeLerpRGB(brightCyan, p.surfaceColor, 0.55), milkyCloud*0.52)
	rgb = ticeLerpRGB(rgb, p.surfaceColor, ticeClamp01(primaryCrack*0.88+fineCrack*0.52))
	rgb = ticeLerpRGB(rgb, p.surfaceColor, frostMask*0.72)

	// Height/roughness map: glacier relief with carved fracture grooves, bright ridge lips, and frosted micro-roughness.
	hBase := 0.42 + 0.24*depthBody + 0.10*milkyCloud
	hCrackGroove := primaryCrack*0.46 + fineCrack*0.24
	hRidgeLip := (crackRidge - primaryCrack) * 0.32
	heightVal := ticeClamp01(hBase - hCrackGroove + hRidgeLip + frostMask*0.30)

	return rgb, heightVal
}

// ticeEvalFrost synthesizes delicate dendritic crystalline window-frost / hoarfrost fern patterns
// using high-frequency ridged domain-warped fBm and fine crystal sparkles.
func ticeEvalFrost(u, v float64, p ticeParams) ([3]float64, float64) {
	// Two-stage periodic domain warp produces feathery branching frost fronds.
	wu1, wv1 := ticeDomainWarp(u, v, p.scale, p.scale, 0.28, p.seed+1009)
	wu2, wv2 := ticeDomainWarp(wu1, wv1, p.scale*2, p.scale*2, 0.22, p.seed+1103)

	// Multi-scale ridged fBm forms crystalline fern ribs and fine needles.
	fernMacro := ticeRidgedFBM(wu1, wv1, p.scale, p.scale, 4, p.seed+1201)
	fernDetail := ticeRidgedFBM(wu2+0.19, wv2+0.37, p.scale*2, p.scale*2, 5, p.seed+1307)
	needleCross := ticeRidgedFBM(wu2+0.43, wv2-0.23, p.scale*3, p.scale*3, 4, p.seed+1409)

	dendrite := ticeClamp01(0.42*fernMacro + 0.38*fernDetail + 0.20*needleCross)

	// Fine crystal facet sparkles from high-frequency periodic Voronoi peaks.
	sparkVor := ticeVoronoi(u+0.11, v+0.29, p.scale*5, p.scale*5, p.seed+1511)
	sparkle := ticeSmoothstep(0.76, 0.98, 1.0-sparkVor.f1) * ticeSmoothstep(0.25, 0.72, dendrite)

	// Subtle crystalline stress fractures cutting through thicker frost sheets.
	crackVor := ticeVoronoi(wu1+0.07, wv1+0.13, p.scale*2, p.scale*2, p.seed+1607)
	crackLine := (1.0 - ticeSmoothstep(0.005, 0.045+0.045*p.cracks, crackVor.edgeDist)) * p.cracks

	// Frost parameter controls crystal frond density and bright hoarfrost coverage.
	frostDensity := ticeClamp01(ticeSmoothstep(0.48-0.38*p.frost, 0.88-0.24*p.frost, dendrite)*(0.35+0.65*p.frost) + p.frost*0.26)
	crystalMask := ticeClamp01(frostDensity + sparkle*0.45 + crackLine*0.35)

	// Cold translucent window glass base transitioning through pale ice-blue fronds to bright white frost.
	glassVar := ticeFBM(u, v, p.scale, p.scale, 3, p.seed+1709)
	glassRGB := ticeLerpRGB(ticeScaleRGB(p.depthColor, 0.75), ticeScaleRGB(p.depthColor, 1.15), glassVar)
	paleFrost := ticeLerpRGB(p.depthColor, p.surfaceColor, 0.58)

	rgb := ticeLerpRGB(glassRGB, paleFrost, ticeSmoothstep(0.08, 0.55, crystalMask))
	rgb = ticeLerpRGB(rgb, p.surfaceColor, ticeSmoothstep(0.42, 0.92, crystalMask))
	rgb = ticeLerpRGB(rgb, [3]float64{1.0, 1.0, 1.0}, sparkle*(0.35+0.45*p.frost))

	// Height/roughness map: raised dendritic ridges + sparkle peaks + subtle fracture seams.
	heightVal := ticeClamp01(0.14 + 0.54*dendrite*(0.45+0.55*p.frost) + 0.20*p.frost + 0.22*sparkle - 0.24*crackLine)

	return rgb, heightVal
}

// ticeEvalFrozenLake synthesizes dark deep-water blue beneath thick cracked lake ice with
// long angular pressure-crack lines and snow-dusted fissures.
func ticeEvalFrozenLake(u, v float64, p ticeParams) ([3]float64, float64) {
	// Subtle low-strength domain warp keeps pressure cracks long and angular.
	wu, wv := ticeDomainWarp(u, v, p.scale, p.scale, 0.09, p.seed+2003)

	// Long primary angular pressure cracks at coarser integer frequency.
	coarseScale := max(2, p.scale/2)
	mainVor := ticeVoronoi(wu, wv, coarseScale, coarseScale, p.seed+2111)
	mainWidth := 0.012 + 0.048*p.cracks
	mainCrack := (1.0 - ticeSmoothstep(0.003, mainWidth, mainVor.edgeDist)) * p.cracks

	// Secondary angular fracture plates.
	secVor := ticeVoronoi(wu+0.17, wv+0.23, p.scale, p.scale, p.seed+2207)
	secCrack := (1.0 - ticeSmoothstep(0.004, 0.020+0.040*p.cracks, secVor.edgeDist)) * p.cracks * 0.78

	// Subsurface parallax echo of primary cracks showing ice thickness.
	echoVor := ticeVoronoi(wu+0.016, wv+0.012, coarseScale, coarseScale, p.seed+2111)
	echoCrack := (1.0 - ticeSmoothstep(0.005, mainWidth*1.4, echoVor.edgeDist)) * p.cracks * 0.45

	allCracks := ticeClamp01(max(mainCrack, secCrack))

	// Deep dark water beneath thick clear ice + trapped frozen gas bubble discs.
	waterDepth := ticeFBM(u, v, coarseScale, coarseScale, 4, p.seed+2309)
	bubbleVor := ticeVoronoi(u+0.31, v+0.19, p.scale*3, p.scale*3, p.seed+2411)
	bubbleDisc := (1.0 - ticeSmoothstep(0.04, 0.16, bubbleVor.f1)) * ticeSmoothstep(0.45, 0.85, bubbleVor.cellID)

	// Wind-dusted snow along pressure-crack fissures and drifted surface patches.
	fissureHalo := (1.0 - ticeSmoothstep(0.01, mainWidth*3.2, mainVor.edgeDist)) * p.cracks
	driftNoise := ticeFBM(wu+0.41, wv+0.67, p.scale*2, p.scale*2, 4, p.seed+2503)
	snowDrift := ticeSmoothstep(0.68-0.46*p.frost, 0.94-0.24*p.frost, driftNoise) * p.frost
	snowDust := ticeClamp01(snowDrift + fissureHalo*p.frost*0.85 + p.frost*0.14)

	// Color ramp: deep dark lake water -> cool mid-ice sheen -> subsurface crack echo -> bright cracked fissures -> snow dust.
	deepWater := ticeScaleRGB(p.depthColor, 0.72)
	iceTint := ticeLerpRGB(p.depthColor, p.surfaceColor, 0.26)
	crackGlow := ticeLerpRGB(p.depthColor, p.surfaceColor, 0.78)

	rgb := ticeLerpRGB(deepWater, iceTint, ticeSmoothstep(0.15, 0.85, waterDepth)*0.75)
	rgb = ticeLerpRGB(rgb, crackGlow, echoCrack*0.48)
	rgb = ticeLerpRGB(rgb, p.surfaceColor, bubbleDisc*0.45)
	rgb = ticeLerpRGB(rgb, p.surfaceColor, allCracks*0.92)
	rgb = ticeLerpRGB(rgb, p.surfaceColor, snowDust*0.88)

	// Height/roughness map: smooth dark ice slab, deep sharp pressure-crack incisions, raised snow-dusted banks.
	heightVal := ticeClamp01(0.32 + 0.10*waterDepth - 0.30*allCracks + 0.42*snowDust + 0.16*fissureHalo*p.frost)

	return rgb, heightVal
}

// ticeEvalSnowCrust synthesizes wind-sculpted sastrugi snow ripples with subtle icy specular glints.
func ticeEvalSnowCrust(u, v float64, p ticeParams) ([3]float64, float64) {
	// Anisotropic wind-carved frequencies create elongated sastrugi ridges.
	px := max(2, p.scale/2)
	py := p.scale * 2
	wu, wv := ticeDomainWarp(u, v, px, py, 0.24, p.seed+3001)

	// Sculpted wind ripples and sharp windward sastrugi lips.
	macroDrift := ticeFBM(wu, wv, px, py, 4, p.seed+3109)
	sastrugiRidge := ticeRidgedFBM(wu+0.13, wv+0.07, px, py, 4, p.seed+3203)
	microGrain := ticeFBM(u+0.29, v+0.47, p.scale*4, p.scale*4, 3, p.seed+3301)

	ripple := ticeClamp01(0.55*macroDrift + 0.35*sastrugiRidge + 0.10*microGrain)

	// Compressed wind-crust micro-cracks controlled by p.cracks.
	crustVor := ticeVoronoi(wu+0.19, wv+0.31, p.scale*2, p.scale*2, p.seed+3407)
	crustCrack := (1.0 - ticeSmoothstep(0.005, 0.035+0.045*p.cracks, crustVor.edgeDist)) * p.cracks

	// Subtle icy specular glints on sunlit sastrugi crests.
	glintVor := ticeVoronoi(u+0.05, v+0.17, p.scale*6, p.scale*6, p.seed+3511)
	glint := ticeSmoothstep(0.80, 0.985, 1.0-glintVor.f1) * ticeSmoothstep(0.42, 0.80, ripple)

	// Color ramp: cool shadow blue in sastrugi troughs -> crisp packed snow -> frost glazing -> specular glints.
	troughRGB := ticeScaleRGB(p.depthColor, 0.82)
	midSnow := ticeLerpRGB(p.depthColor, p.surfaceColor, 0.56)
	rgb := ticeLerpRGB(troughRGB, midSnow, ticeSmoothstep(0.18, 0.58, ripple))
	rgb = ticeLerpRGB(rgb, p.surfaceColor, ticeSmoothstep(0.48, 0.88, ripple))

	// Frost adds bright fresh powder glazing across troughs and crests.
	frostGlaze := ticeClamp01(p.frost * (0.42 + 0.58*sastrugiRidge))
	rgb = ticeLerpRGB(rgb, p.surfaceColor, frostGlaze*0.65)

	// Subtle cool-blue shadow inside crust fractures.
	rgb = ticeLerpRGB(rgb, ticeScaleRGB(p.depthColor, 0.65), crustCrack*0.42)

	// Crisp icy specular sparkle glints.
	rgb = ticeLerpRGB(rgb, [3]float64{1.0, 1.0, 1.0}, glint*0.75)

	// Height/roughness map: sculpted sastrugi elevation + wind-lip crests + crust incisions + frost lift.
	heightVal := ticeClamp01(0.18 + 0.54*ripple + 0.18*p.frost - 0.24*crustCrack + 0.16*glint)

	return rgb, heightVal
}

// ticeDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func ticeDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (ticeFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (ticeFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// ticeFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func ticeFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := ticePerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return ticeClamp01(sum / ampSum)
}

// ticeRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|)^2 normalized to [0, 1].
func ticeRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := ticePerlin(u, v, fx, fy, seed+int64(i)*1299709)
		r := 1.0 - math.Abs(2.0*n-1.0)
		r = r * r
		sum += r * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return ticeClamp01(sum / ampSum)
}

// ticePerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func ticePerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := ticeMod(x0, px)
	iy0 := ticeMod(y0, py)
	ix1 := ticeMod(x0+1, px)
	iy1 := ticeMod(y0+1, py)

	n00 := ticeGradDot(ix0, iy0, tx, ty, seed)
	n10 := ticeGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := ticeGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := ticeGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := ticeFade(tx)
	sy := ticeFade(ty)

	nx0 := ticeLerp(n00, n10, sx)
	nx1 := ticeLerp(n01, n11, sx)
	n := ticeLerp(nx0, nx1, sy)

	return ticeClamp01(0.5 + 0.5*n*1.35)
}

func ticeGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := ticeHash2F(ix, iy, seed) * ticeTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// ticeVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge (F2-F1), exact bisector edge distance, and winning cell ID.
func ticeVoronoi(u, v float64, px, py int, seed int64) ticeVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	var pts [9][2]float64
	d1 := math.Inf(1)
	d2 := math.Inf(1)
	bestIdx := 0
	cellID := 0.0

	idx := 0
	for dy := -1; dy <= 1; dy++ {
		cy := ticeMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := ticeMod(ix+dx, px)
			ox := 0.12 + 0.76*ticeHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*ticeHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			pts[idx] = [2]float64{rx, ry}
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestIdx = idx
				cellID = ticeHash2F(cx, cy, seed+89)
			} else if dist < d2 {
				d2 = dist
			}
			idx++
		}
	}

	p1 := pts[bestIdx]
	minEdgeDist := math.Inf(1)
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		p2 := pts[i]
		dx := p2[0] - p1[0]
		dy := p2[1] - p1[1]
		lenD := math.Hypot(dx, dy)
		if lenD < 1e-9 {
			continue
		}
		mx := 0.5 * (p1[0] + p2[0])
		my := 0.5 * (p1[1] + p2[1])
		eDist := (mx*dx + my*dy) / lenD
		if eDist < minEdgeDist {
			minEdgeDist = eDist
		}
	}
	if math.IsInf(minEdgeDist, 1) {
		minEdgeDist = d2 - d1
	}

	return ticeVoronoiSample{
		f1:       d1,
		f2:       d2,
		edge:     d2 - d1,
		edgeDist: max(0.0, minEdgeDist),
		cellID:   cellID,
	}
}

// ticeSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func ticeSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// ticeParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func ticeParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

// ticeHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func ticeHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ticeFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func ticeSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ticeClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ticeMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ticeClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ticeLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ticeLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		ticeClamp01(a[0] + (b[0]-a[0])*t),
		ticeClamp01(a[1] + (b[1]-a[1])*t),
		ticeClamp01(a[2] + (b[2]-a[2])*t),
	}
}

func ticeScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		ticeClamp01(c[0] * s),
		ticeClamp01(c[1] * s),
		ticeClamp01(c[2] * s),
	}
}

func ticeQuantizeU8(v float64) uint8 {
	return uint8(math.Round(ticeClamp01(v) * 255.0))
}

func ticeRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
