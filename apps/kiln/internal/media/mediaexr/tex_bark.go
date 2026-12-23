package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexBarkSpecies names a built-in procedural tree bark species synthesizer.
type TexBarkSpecies string

const (
	TexBarkOak     TexBarkSpecies = "oak"
	TexBarkBirch   TexBarkSpecies = "birch"
	TexBarkPine    TexBarkSpecies = "pine"
	TexBarkRedwood TexBarkSpecies = "redwood"
	TexBarkCharred TexBarkSpecies = "charred"
)

const (
	DefaultTexBarkWidth   = 512
	DefaultTexBarkHeight  = 512
	MinTexBarkDim         = 16
	MaxTexBarkDim         = 4096
	DefaultTexBarkSpecies = TexBarkOak
	DefaultTexBarkScale   = 6
	MinTexBarkScale       = 2
	MaxTexBarkScale       = 32
	DefaultTexBarkDepth   = 0.7
	MinTexBarkDepth       = 0.1
	MaxTexBarkDepth       = 1.0
	DefaultTexBarkMoss    = 0.0
	MinTexBarkMoss        = 0.0
	MaxTexBarkMoss        = 1.0
	DefaultTexBarkSeed    = int64(1)
)

// ListTexBarkSpecies returns all supported tree bark species in canonical order.
func ListTexBarkSpecies() []string {
	return []string{
		string(TexBarkOak),
		string(TexBarkBirch),
		string(TexBarkPine),
		string(TexBarkRedwood),
		string(TexBarkCharred),
	}
}

// ParseTexBarkSpecies validates and normalizes a tree bark species name.
func ParseTexBarkSpecies(raw string) (TexBarkSpecies, error) {
	s := TexBarkSpecies(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexBarkOak, TexBarkBirch, TexBarkPine, TexBarkRedwood, TexBarkCharred:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex bark species %q (want %s)", raw, strings.Join(ListTexBarkSpecies(), ", "))
	}
}

// TexBarkOptions configures GenerateTexBark and GenerateTexBarkFile.
type TexBarkOptions struct {
	Width     int
	Height    int
	Species   TexBarkSpecies
	Scale     int
	Depth     float64
	Moss      float64
	HeightMap bool
	Seed      int64
}

// DefaultTexBarkOptions returns TexBarkOptions populated with defaults.
func DefaultTexBarkOptions() TexBarkOptions {
	return TexBarkOptions{
		Width:     DefaultTexBarkWidth,
		Height:    DefaultTexBarkHeight,
		Species:   DefaultTexBarkSpecies,
		Scale:     DefaultTexBarkScale,
		Depth:     DefaultTexBarkDepth,
		Moss:      DefaultTexBarkMoss,
		HeightMap: false,
		Seed:      DefaultTexBarkSeed,
	}
}

// TexBarkReport summarizes a generated procedural tree bark texture.
type TexBarkReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Species          string  `json:"species"`
	Scale            int     `json:"scale"`
	Moss             float64 `json:"moss"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbarkParams struct {
	width     int
	height    int
	species   TexBarkSpecies
	scale     int
	depth     float64
	moss      float64
	heightMap bool
	seed      int64
}

type tbarkVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

// GenerateTexBark synthesizes a strictly 2D-periodic seamless tree bark PBR albedo
// or grayscale height/bump map for oak, birch, pine, redwood, or charred bark.
func GenerateTexBark(opts TexBarkOptions) (*image.NRGBA, TexBarkReport, error) {
	p, err := tbarkResolveParams(opts)
	if err != nil {
		return nil, TexBarkReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			rgb, hVal, crevice := tbarkEvalSpecies(p, u, v)
			if p.moss > 0 {
				rgb, hVal = tbarkApplyMoss(p, u, v, rgb, hVal, crevice)
			}

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := tbarkQuantizeU8(hVal)
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = tbarkQuantizeU8(rgb[0])
				g8 = tbarkQuantizeU8(rgb[1])
				b8 = tbarkQuantizeU8(rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
		}
	}

	hDiff, vDiff := tbarkSeamMAE(img)
	meanLuma := lumaSum / float64(p.width*p.height)

	report := TexBarkReport{
		Width:            p.width,
		Height:           p.height,
		Species:          string(p.species),
		Scale:            p.scale,
		Moss:             tbarkRound6(p.moss),
		HeightMap:        p.heightMap,
		MeanLuminance:    tbarkRound6(meanLuma),
		SeamlessEdgeDiff: tbarkRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexBarkFile generates a seamless tree bark texture and writes it atomically as PNG.
func GenerateTexBarkFile(outPath string, opts TexBarkOptions) (TexBarkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexBarkReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexBark(opts)
	if err != nil {
		return TexBarkReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexBarkReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexBarkReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tbarkResolveParams(opts TexBarkOptions) (tbarkParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexBarkWidth
	}
	if w < MinTexBarkDim || w > MaxTexBarkDim {
		return tbarkParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexBarkDim, MaxTexBarkDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexBarkHeight
	}
	if h < MinTexBarkDim || h > MaxTexBarkDim {
		return tbarkParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexBarkDim, MaxTexBarkDim, h)
	}

	species := opts.Species
	if strings.TrimSpace(string(species)) == "" {
		species = DefaultTexBarkSpecies
	}
	species, err := ParseTexBarkSpecies(string(species))
	if err != nil {
		return tbarkParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexBarkScale
	}
	if scale < MinTexBarkScale || scale > MaxTexBarkScale {
		return tbarkParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexBarkScale, MaxTexBarkScale, scale)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = DefaultTexBarkDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < MinTexBarkDepth || depth > MaxTexBarkDepth {
		return tbarkParams{}, fmt.Errorf("media: depth must be between %g and %g, got %v", MinTexBarkDepth, MaxTexBarkDepth, depth)
	}

	moss := opts.Moss
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < MinTexBarkMoss || moss > MaxTexBarkMoss {
		return tbarkParams{}, fmt.Errorf("media: moss must be between %g and %g, got %v", MinTexBarkMoss, MaxTexBarkMoss, moss)
	}

	return tbarkParams{
		width:     w,
		height:    h,
		species:   species,
		scale:     scale,
		depth:     depth,
		moss:      moss,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
	}, nil
}

func tbarkEvalSpecies(p tbarkParams, u, v float64) (rgb [3]float64, height, crevice float64) {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.species {
	case TexBarkBirch:
		return tbarkEvalBirch(p, u, v)
	case TexBarkPine:
		return tbarkEvalPine(p, u, v)
	case TexBarkRedwood:
		return tbarkEvalRedwood(p, u, v)
	case TexBarkCharred:
		return tbarkEvalCharred(p, u, v)
	default: // TexBarkOak
		return tbarkEvalOak(p, u, v)
	}
}

// tbarkEvalOak synthesizes deep vertically-interlocking ridged oak bark furrows
// with weathered gray-brown plates and dark crevices.
func tbarkEvalOak(p tbarkParams, u, v float64) ([3]float64, float64, float64) {
	px := p.scale
	py := tbarkMaxInt(1, p.scale/2)

	// Gentle periodic domain warp for organic meandering vertical ridges.
	warpU := tbarkPeriodicFBM(u, v, px, py, 3, p.seed+101) * 0.042
	warpV := tbarkPeriodicFBM(u, v, px, px, 2, p.seed+211) * 0.020
	wu := tbarkWrap01(u + warpU)
	wv := tbarkWrap01(v + warpV)

	// Elongated vertical Voronoi cells create interlocking diamond bark plates.
	vor := tbarkPeriodicVoronoi(wu, wv, px*2, tbarkMaxInt(2, py), p.seed+307)
	ridgeProfile := tbarkSmoothstep(0.03, 0.34, vor.edge)

	// Layered vertical ridged fBm for secondary bark splits and fibrous texture.
	ridgedFBM := 1.0 - math.Abs(tbarkPeriodicFBM(wu, wv, px*2, py, 4, p.seed+409))
	ridgedFBM = math.Pow(tbarkClamp01(ridgedFBM), 1.35)

	// Occasional horizontal cross-fissures across raised plates.
	crossCrackNoise := tbarkPeriodicFBM(u, v, px, px*3, 2, p.seed+521)
	crossCrack := tbarkSmoothstep(0.56, 0.78, crossCrackNoise) * ridgeProfile

	// Fine rough bark grain.
	grain := tbarkPeriodicFBM(u, v, px*4, px*4, 3, p.seed+613)

	baseHeight := 0.62*ridgeProfile + 0.28*ridgedFBM + 0.10*(0.5+0.5*grain) - 0.16*crossCrack
	baseHeight = tbarkClamp01(baseHeight)

	// Depth controls furrow contrast between raised plates and dark crevices.
	furrowFloor := tbarkLerp(0.46, 0.04, p.depth)
	height := tbarkClamp01(tbarkLerp(furrowFloor, 0.94, baseHeight))
	crevice := tbarkClamp01(1.0 - tbarkSmoothstep(0.14, 0.56, baseHeight))

	// Oak palette: dark umber crevice -> weathered brown-gray mid -> warm ash ridge top.
	colCrevice := [3]float64{0.11, 0.09, 0.07}
	colMid := [3]float64{0.34, 0.28, 0.23}
	colRidge := [3]float64{0.53, 0.47, 0.40}

	plateTone := (vor.cellID - 0.5) * 0.14
	var col [3]float64
	if height < 0.52 {
		t := tbarkSmoothstep(furrowFloor, 0.52, height)
		col = tbarkLerpRGB(colCrevice, colMid, t)
	} else {
		t := tbarkSmoothstep(0.52, 0.92, height)
		col = tbarkLerpRGB(colMid, colRidge, t)
	}

	col = tbarkOffsetRGB(col, plateTone+grain*0.04)
	return col, height, crevice
}

// tbarkEvalBirch synthesizes papery white/cream silver-birch bark with horizontal
// dark lenticel dashes and peeling charcoal knots.
func tbarkEvalBirch(p tbarkParams, u, v float64) ([3]float64, float64, float64) {
	px := p.scale
	py := p.scale

	// Subtle horizontal papery banding and delicate vertical paper fiber.
	bandNoise := tbarkPeriodicFBM(u, v, tbarkMaxInt(1, px/2), py*3, 3, p.seed+103)
	paperGrain := tbarkPeriodicFBM(u, v, px*4, py*2, 3, p.seed+223)

	// Warm inner-bark peel patches where thin outer cream skin flakes slightly.
	peelPatch := tbarkPeriodicFBM(u, v, tbarkMaxInt(1, px/2), py*2, 3, p.seed+317)
	peelMask := tbarkSmoothstep(0.32, 0.58, peelPatch)

	// Horizontal dark lenticel dashes: high vertical frequency, stretched horizontally.
	lentWarpV := tbarkPeriodicFBM(u, v, px, py*2, 2, p.seed+419) * 0.012
	lv := tbarkWrap01(v + lentWarpV)
	lentNoise := tbarkPeriodicFBM(u, lv, px, py*7, 3, p.seed+523)
	lentCluster := tbarkPeriodicFBM(u, v, px, py*2, 2, p.seed+617)
	lentField := lentNoise + 0.28*lentCluster
	lentMask := tbarkSmoothstep(0.34, 0.54, lentField)

	// Peeling charcoal knots / diamond branch scars from low-frequency Voronoi.
	knotPx := tbarkMaxInt(2, px/2)
	knotPy := tbarkMaxInt(2, py/2)
	knotWarpU := tbarkPeriodicFBM(u, v, px*2, py*2, 2, p.seed+709) * 0.035
	knotWarpV := tbarkPeriodicFBM(u, v, px*2, py*2, 2, p.seed+809) * 0.025
	knotVor := tbarkPeriodicVoronoi(tbarkWrap01(u+knotWarpU), tbarkWrap01(v+knotWarpV), knotPx, knotPy, p.seed+907)
	knotMask := 0.0
	knotRim := 0.0
	if knotVor.cellID < 0.26 {
		knotRadius := 0.20 + 0.12*(knotVor.cellID/0.26)
		knotMask = 1.0 - tbarkSmoothstep(knotRadius*0.48, knotRadius, knotVor.f1)
		knotRim = (1.0 - tbarkSmoothstep(knotRadius*0.85, knotRadius*1.32, knotVor.f1)) * (1.0 - knotMask)
	}

	knotRough := tbarkPeriodicFBM(u, v, px*5, py*5, 3, p.seed+1013)

	// Height: smooth papery surface with recessed lenticels and deeply cracked dark knots.
	rawHeight := 0.84 + 0.05*bandNoise + 0.03*paperGrain - 0.06*peelMask
	rawHeight -= lentMask * (0.28 * (0.4 + 0.6*p.depth))
	rawHeight -= knotMask * (0.64*(0.35+0.65*p.depth) - 0.08*knotRough)
	height := tbarkClamp01(rawHeight)

	crevice := tbarkClamp01(0.75*knotMask + 0.35*lentMask + 0.15*peelMask)

	// Birch palette: cream-white papery base, warm tan inner peel, dark brown lenticels, charcoal knots.
	colWhite := [3]float64{0.91, 0.89, 0.84}
	colSilver := [3]float64{0.80, 0.78, 0.74}
	colPeel := [3]float64{0.73, 0.59, 0.44}
	colLenticel := [3]float64{0.17, 0.14, 0.12}
	colKnot := [3]float64{0.11, 0.10, 0.10}

	col := tbarkLerpRGB(colSilver, colWhite, tbarkClamp01(0.55+0.45*bandNoise))
	col = tbarkLerpRGB(col, colPeel, peelMask*0.55)
	col = tbarkLerpRGB(col, colPeel, knotRim*0.70)
	col = tbarkLerpRGB(col, colLenticel, lentMask*0.92)
	col = tbarkLerpRGB(col, tbarkOffsetRGB(colKnot, knotRough*0.04), knotMask*0.96)
	col = tbarkOffsetRGB(col, paperGrain*0.025)

	return col, height, crevice
}

// tbarkEvalPine synthesizes warm reddish-brown flaky puzzle-plate conifer bark scales
// separated by deep dark fissures.
func tbarkEvalPine(p tbarkParams, u, v float64) ([3]float64, float64, float64) {
	px := p.scale
	py := tbarkMaxInt(2, (p.scale*2)/3)

	// Irregular organic warp for interlocking puzzle-piece bark plates.
	warpU := tbarkPeriodicFBM(u, v, px, py, 3, p.seed+109) * 0.055
	warpV := tbarkPeriodicFBM(u, v, px, py, 3, p.seed+227) * 0.045
	wu := tbarkWrap01(u + warpU)
	wv := tbarkWrap01(v + warpV)

	vor := tbarkPeriodicVoronoi(wu, wv, px, py, p.seed+331)

	// Sharp deep fissures around flat-topped layered plates.
	fissureWidth := tbarkLerp(0.06, 0.16, p.depth)
	plateMask := tbarkSmoothstep(fissureWidth*0.35, fissureWidth*1.45, vor.edge)

	// Layered flaking steps near plate edges.
	flakeStep := tbarkSmoothstep(fissureWidth*1.2, fissureWidth*2.8, vor.edge)
	flakeNoise := tbarkPeriodicFBM(u, v, px*3, py*4, 3, p.seed+433)
	fineGrain := tbarkPeriodicFBM(u, v, px*5, py*5, 2, p.seed+541)

	plateHeight := 0.68 + 0.16*flakeStep + 0.08*(vor.cellID-0.5) + 0.06*flakeNoise + 0.03*fineGrain
	fissureHeight := tbarkLerp(0.36, 0.05, p.depth)
	height := tbarkClamp01(tbarkLerp(fissureHeight, plateHeight, plateMask))

	crevice := tbarkClamp01(1.0 - plateMask)

	// Pine palette: dark mahogany-black fissures, warm cinnamon-red plates, flaky russet highlights.
	colFissure := [3]float64{0.11, 0.07, 0.05}
	colCinnamon := [3]float64{0.56, 0.29, 0.17}
	colRusset := [3]float64{0.67, 0.39, 0.23}
	colCrust := [3]float64{0.44, 0.31, 0.23}

	// Each puzzle plate varies in warmth/weathering.
	plateCol := tbarkLerpRGB(colCinnamon, colRusset, vor.cellID)
	plateCol = tbarkLerpRGB(plateCol, colCrust, tbarkSmoothstep(0.25, 0.72, flakeNoise)*0.55)
	plateCol = tbarkLerpRGB(colCrust, plateCol, 0.35+0.65*flakeStep)

	col := tbarkLerpRGB(colFissure, plateCol, plateMask)
	col = tbarkOffsetRGB(col, fineGrain*0.035)

	return col, height, crevice
}

// tbarkEvalRedwood synthesizes thick fibrous vertical fluted bark strands in deep
// cinnamon-mahogany tones.
func tbarkEvalRedwood(p tbarkParams, u, v float64) ([3]float64, float64, float64) {
	px := p.scale
	py := tbarkMaxInt(1, p.scale/3)

	// Gentle horizontal meander along tall vertical trunk flutes.
	warpU := tbarkPeriodicFBM(u, v, px, py, 3, p.seed+113) * 0.038
	wu := tbarkWrap01(u + warpU)

	// Macro fluted channels.
	flute := 0.5 + 0.5*tbarkPeriodicFBM(wu, v, px, py, 3, p.seed+229)

	// Thick ropy vertical fibrous strands (ridged fBm stretched strongly vertically).
	strands := 1.0 - math.Abs(tbarkPeriodicFBM(wu, v, px*3, tbarkMaxInt(1, py), 4, p.seed+337))
	strands = math.Pow(tbarkClamp01(strands), 1.4)

	// Fine shredded bark fibers running vertically.
	fibers := tbarkPeriodicFBM(wu, v, px*6, tbarkMaxInt(2, p.scale/2), 3, p.seed+439)

	rawHeight := 0.44*flute + 0.42*strands + 0.14*(0.5+0.5*fibers)
	rawHeight = tbarkClamp01(rawHeight)

	troughFloor := tbarkLerp(0.42, 0.06, p.depth)
	height := tbarkClamp01(tbarkLerp(troughFloor, 0.94, rawHeight))
	crevice := tbarkClamp01(1.0 - tbarkSmoothstep(0.18, 0.58, rawHeight))

	// Redwood palette: deep mahogany shadow -> rich cinnamon midtone -> warm sienna strand crest.
	colShadow := [3]float64{0.15, 0.06, 0.04}
	colMid := [3]float64{0.46, 0.20, 0.12}
	colCrest := [3]float64{0.64, 0.31, 0.19}

	var col [3]float64
	if height < 0.50 {
		t := tbarkSmoothstep(troughFloor, 0.50, height)
		col = tbarkLerpRGB(colShadow, colMid, t)
	} else {
		t := tbarkSmoothstep(0.50, 0.92, height)
		col = tbarkLerpRGB(colMid, colCrest, t)
	}

	col = tbarkOffsetRGB(col, fibers*0.045)
	return col, height, crevice
}

// tbarkEvalCharred synthesizes burned forest-fire charcoal bark with cracked blackened
// alligator-skin crust and subtle ember/ash highlights.
func tbarkEvalCharred(p tbarkParams, u, v float64) ([3]float64, float64, float64) {
	px := p.scale
	py := p.scale

	// Mild organic warp so polygonal char blocks follow underlying wood grain slightly.
	warpU := tbarkPeriodicFBM(u, v, px, py, 2, p.seed+127) * 0.025
	warpV := tbarkPeriodicFBM(u, v, px, py, 2, p.seed+233) * 0.020
	wu := tbarkWrap01(u + warpU)
	wv := tbarkWrap01(v + warpV)

	// Dual-scale Voronoi for alligator-skin thermal shrinkage cracks.
	vorMajor := tbarkPeriodicVoronoi(wu, wv, px*2, py*2, p.seed+347)
	vorMinor := tbarkPeriodicVoronoi(wu, wv, px*4, py*3, p.seed+443)

	crackW := tbarkLerp(0.05, 0.15, p.depth)
	majorPlate := tbarkSmoothstep(crackW*0.30, crackW*1.15, vorMajor.edge)
	minorCrack := tbarkSmoothstep(crackW*0.20, crackW*0.85, vorMinor.edge)
	plateMask := majorPlate * (0.30 + 0.70*minorCrack)

	charRough := tbarkPeriodicFBM(u, v, px*5, py*5, 3, p.seed+547)
	ashNoise := tbarkPeriodicFBM(u, v, px*2, py*2, 3, p.seed+641)
	emberNoise := tbarkPeriodicFBM(u, v, px*2, py*2, 2, p.seed+733)

	plateHeight := 0.70 + 0.12*(vorMajor.cellID-0.5) + 0.08*charRough
	crackFloor := tbarkLerp(0.32, 0.03, p.depth)
	height := tbarkClamp01(tbarkLerp(crackFloor, plateHeight, plateMask))

	crevice := tbarkClamp01(1.0 - majorPlate)

	// Charred palette: pitch-black cracks, matte charcoal blocks, subtle wood-ash edge dust,
	// and sparse warm ember glow deep inside major cracks.
	colCrack := [3]float64{0.04, 0.035, 0.035}
	colCharDark := [3]float64{0.10, 0.095, 0.10}
	colCharLight := [3]float64{0.19, 0.185, 0.19}
	colAsh := [3]float64{0.40, 0.39, 0.38}
	colEmber := [3]float64{0.68, 0.21, 0.05}

	plateCol := tbarkLerpRGB(colCharDark, colCharLight, vorMajor.cellID)
	ashMask := tbarkSmoothstep(0.30, 0.72, ashNoise) * tbarkSmoothstep(0.65, 0.90, height)
	plateCol = tbarkLerpRGB(plateCol, colAsh, ashMask*0.55)

	// Sparse subtle ember tint strictly inside the deepest major cracks.
	emberMask := (1.0 - majorPlate) * tbarkSmoothstep(0.48, 0.78, emberNoise)
	crackCol := tbarkLerpRGB(colCrack, colEmber, emberMask*0.55)

	col := tbarkLerpRGB(crackCol, plateCol, plateMask)
	col = tbarkOffsetRGB(col, charRough*0.025)

	return col, height, crevice
}

// tbarkApplyMoss blends organic green forest moss/lichen preferentially into bark crevices.
func tbarkApplyMoss(p tbarkParams, u, v float64, baseRGB [3]float64, baseH, crevice float64) ([3]float64, float64) {
	px := p.scale
	py := p.scale

	patch := 0.5 + 0.5*tbarkPeriodicFBM(u, v, px, py, 4, p.seed+1511)
	velvet := 0.5 + 0.5*tbarkPeriodicFBM(u, v, px*6, py*6, 3, p.seed+1607)

	// Crevices collect moisture first; higher moss spreads outward onto adjacent bark plates.
	potential := 0.56*crevice + 0.44*patch
	threshold := tbarkLerp(0.92, 0.18, p.moss)
	mossMask := tbarkSmoothstep(threshold-0.16, threshold+0.12, potential) * tbarkSmoothstep(0.0, 0.15, p.moss)

	if mossMask <= 1e-6 {
		return baseRGB, baseH
	}

	colDeepMoss := [3]float64{0.15, 0.33, 0.10}
	colMidMoss := [3]float64{0.26, 0.48, 0.14}
	colLichenTip := [3]float64{0.44, 0.62, 0.21}

	mossCol := tbarkLerpRGB(colDeepMoss, colMidMoss, velvet)
	mossCol = tbarkLerpRGB(mossCol, colLichenTip, tbarkSmoothstep(0.55, 0.92, patch*velvet))

	outRGB := tbarkLerpRGB(baseRGB, mossCol, mossMask)
	// Moss cushions deep crevices slightly in the height map.
	mossH := tbarkClamp01(baseH + 0.16 + 0.08*velvet)
	outH := tbarkLerp(baseH, mossH, mossMask*0.65)
	return outRGB, outH
}

// tbarkPeriodicFBM evaluates multi-octave strictly 2D-periodic value noise in [-1, 1].
func tbarkPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := tbarkPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
		sum += (n*2.0 - 1.0) * amp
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

// tbarkPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2.
func tbarkPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tbarkFade(tx)
	sy := tbarkFade(ty)

	x0 := tbarkMod(ix0, freqX)
	x1 := tbarkMod(ix0+1, freqX)
	y0 := tbarkMod(iy0, freqY)
	y1 := tbarkMod(iy0+1, freqY)

	v00 := tbarkHash2F(x0, y0, seed)
	v10 := tbarkHash2F(x1, y0, seed)
	v01 := tbarkHash2F(x0, y1, seed)
	v11 := tbarkHash2F(x1, y1, seed)

	nx0 := tbarkLerp(v00, v10, sx)
	nx1 := tbarkLerp(v01, v11, sx)
	return tbarkLerp(nx0, nx1, sy)
}

// tbarkPeriodicVoronoi evaluates strictly 2D-periodic Voronoi F1, F2, edge distance (F2-F1), and cell ID.
func tbarkPeriodicVoronoi(u, v float64, px, py int, seed int64) tbarkVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	cellID := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := tbarkMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tbarkMod(ix+dx, px)
			ox := 0.12 + 0.76*tbarkHash2F(cx, cy, seed+17)
			oy := 0.12 + 0.76*tbarkHash2F(cx, cy, seed+43)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tbarkHash2F(cx, cy, seed+89)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	return tbarkVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
	}
}

// tbarkSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tbarkSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

func tbarkHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbarkFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tbarkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbarkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbarkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbarkWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func tbarkMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tbarkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbarkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbarkLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tbarkOffsetRGB(c [3]float64, d float64) [3]float64 {
	return [3]float64{
		tbarkClamp01(c[0] + d),
		tbarkClamp01(c[1] + d),
		tbarkClamp01(c[2] + d),
	}
}

func tbarkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tbarkClamp01(v) * 255.0))
}

func tbarkRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
