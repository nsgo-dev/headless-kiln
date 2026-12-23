package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexConcreteMode names the procedural urban concrete or asphalt surface mode
// synthesized by GenerateTexConcrete.
type TexConcreteMode string

const (
	TexConcreteFormwork  TexConcreteMode = "formwork"
	TexConcreteAsphalt   TexConcreteMode = "asphalt"
	TexConcreteSidewalk  TexConcreteMode = "sidewalk"
	TexConcreteAggregate TexConcreteMode = "aggregate"
)

// TexConcretePreset names a curated urban concrete or asphalt color palette.
type TexConcretePreset string

const (
	TexConcretePresetRawGray           TexConcretePreset = "raw-gray"
	TexConcretePresetWeatheredBunker   TexConcretePreset = "weathered-bunker"
	TexConcretePresetWetAsphalt        TexConcretePreset = "wet-asphalt"
	TexConcretePresetWarmLimestone     TexConcretePreset = "warm-limestone"
	TexConcretePresetPaintedIndustrial TexConcretePreset = "painted-industrial"
)

const (
	DefaultTexConcreteWidth  = 512
	DefaultTexConcreteHeight = 512
	MinTexConcreteDim        = 16
	MaxTexConcreteDim        = 4096
	DefaultTexConcreteMode   = TexConcreteFormwork
	DefaultTexConcretePreset = TexConcretePresetRawGray
	DefaultTexConcreteScale  = 4
	MinTexConcreteScale      = 1
	MaxTexConcreteScale      = 32
	DefaultTexConcreteCracks = 0.2
	MinTexConcreteCracks     = 0.0
	MaxTexConcreteCracks     = 1.0
	DefaultTexConcreteGrime  = 0.3
	MinTexConcreteGrime      = 0.0
	MaxTexConcreteGrime      = 1.0
	DefaultTexConcreteSeed   = int64(1)
)

const tcncTwoPi = 2.0 * math.Pi

// ListTexConcreteModes returns all supported concrete synthesis modes in canonical order.
func ListTexConcreteModes() []string {
	return []string{
		string(TexConcreteFormwork),
		string(TexConcreteAsphalt),
		string(TexConcreteSidewalk),
		string(TexConcreteAggregate),
	}
}

// ParseTexConcreteMode validates and normalizes a concrete mode name.
func ParseTexConcreteMode(raw string) (TexConcreteMode, error) {
	m := TexConcreteMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexConcreteFormwork, TexConcreteAsphalt, TexConcreteSidewalk, TexConcreteAggregate:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex concrete mode %q (want %s)", raw, strings.Join(ListTexConcreteModes(), ", "))
	}
}

// ListTexConcretePresets returns all supported concrete color presets in canonical order.
func ListTexConcretePresets() []string {
	return []string{
		string(TexConcretePresetRawGray),
		string(TexConcretePresetWeatheredBunker),
		string(TexConcretePresetWetAsphalt),
		string(TexConcretePresetWarmLimestone),
		string(TexConcretePresetPaintedIndustrial),
	}
}

// ParseTexConcretePreset validates and normalizes a concrete preset name.
func ParseTexConcretePreset(raw string) (TexConcretePreset, error) {
	p := TexConcretePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexConcretePresetRawGray,
		TexConcretePresetWeatheredBunker,
		TexConcretePresetWetAsphalt,
		TexConcretePresetWarmLimestone,
		TexConcretePresetPaintedIndustrial:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex concrete preset %q (want %s)", raw, strings.Join(ListTexConcretePresets(), ", "))
	}
}

// TexConcreteOptions configures GenerateTexConcrete and GenerateTexConcreteFile.
// Zero-value fields use defaults; set CracksSet or GrimeSet to explicitly pass 0.
type TexConcreteOptions struct {
	Width     int
	Height    int
	Mode      TexConcreteMode
	Preset    TexConcretePreset
	Scale     int
	Cracks    float64
	CracksSet bool
	Grime     float64
	GrimeSet  bool
	HeightMap bool
	Seed      int64
}

// DefaultTexConcreteOptions returns TexConcreteOptions populated with defaults.
func DefaultTexConcreteOptions() TexConcreteOptions {
	return TexConcreteOptions{
		Width:     DefaultTexConcreteWidth,
		Height:    DefaultTexConcreteHeight,
		Mode:      DefaultTexConcreteMode,
		Preset:    DefaultTexConcretePreset,
		Scale:     DefaultTexConcreteScale,
		Cracks:    DefaultTexConcreteCracks,
		CracksSet: true,
		Grime:     DefaultTexConcreteGrime,
		GrimeSet:  true,
		HeightMap: false,
		Seed:      DefaultTexConcreteSeed,
	}
}

// TexConcreteReport summarizes a generated procedural concrete or asphalt texture.
type TexConcreteReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcncRGB [3]float64

type tcncPalette struct {
	base   tcncRGB
	light  tcncRGB
	dark   tcncRGB
	grime  tcncRGB
	accent tcncRGB
}

type tcncParams struct {
	width     int
	height    int
	mode      TexConcreteMode
	preset    TexConcretePreset
	scale     int
	cracks    float64
	grime     float64
	palette   tcncPalette
	heightMap bool
	seed      int64
}

// GenerateTexConcrete synthesizes a strictly 2D-periodic seamless tileable urban
// concrete, asphalt, sidewalk, or exposed-aggregate PBR texture (albedo or grayscale heightmap).
func GenerateTexConcrete(opts TexConcreteOptions) (*image.NRGBA, TexConcreteReport, error) {
	p, err := tcncResolve(opts)
	if err != nil {
		return nil, TexConcreteReport{}, err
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
			col, hVal := tcncEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				q := tcncQuantizeU8(hVal)
				r8, g8, b8 = q, q, q
			} else {
				r8 = tcncQuantizeU8(col[0])
				g8 = tcncQuantizeU8(col[1])
				b8 = tcncQuantizeU8(col[2])
			}

			off := rowOff + x*4
			img.Pix[off+0] = r8
			img.Pix[off+1] = g8
			img.Pix[off+2] = b8
			img.Pix[off+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := tcncSeamMAE(img)
	report := TexConcreteReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tcncRound6(lumaSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tcncRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexConcreteFile synthesizes a seamless concrete/asphalt texture and writes it atomically to outPath.
func GenerateTexConcreteFile(outPath string, opts TexConcreteOptions) (TexConcreteReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexConcreteReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexConcrete(opts)
	if err != nil {
		return TexConcreteReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexConcreteReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexConcreteReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcncResolve(opts TexConcreteOptions) (tcncParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexConcreteWidth
	}
	if w < MinTexConcreteDim || w > MaxTexConcreteDim {
		return tcncParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexConcreteDim, MaxTexConcreteDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexConcreteHeight
	}
	if h < MinTexConcreteDim || h > MaxTexConcreteDim {
		return tcncParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexConcreteDim, MaxTexConcreteDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexConcreteMode
	}
	mode, err := ParseTexConcreteMode(string(mode))
	if err != nil {
		return tcncParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexConcretePreset
	}
	preset, err = ParseTexConcretePreset(string(preset))
	if err != nil {
		return tcncParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexConcreteScale
	}
	if scale < MinTexConcreteScale || scale > MaxTexConcreteScale {
		return tcncParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexConcreteScale, MaxTexConcreteScale, scale)
	}

	cracks := opts.Cracks
	if !opts.CracksSet && cracks == 0 {
		cracks = DefaultTexConcreteCracks
	}
	if math.IsNaN(cracks) || math.IsInf(cracks, 0) || cracks < MinTexConcreteCracks || cracks > MaxTexConcreteCracks {
		return tcncParams{}, fmt.Errorf("media: cracks must be between %g and %g, got %v", MinTexConcreteCracks, MaxTexConcreteCracks, cracks)
	}

	grime := opts.Grime
	if !opts.GrimeSet && grime == 0 {
		grime = DefaultTexConcreteGrime
	}
	if math.IsNaN(grime) || math.IsInf(grime, 0) || grime < MinTexConcreteGrime || grime > MaxTexConcreteGrime {
		return tcncParams{}, fmt.Errorf("media: grime must be between %g and %g, got %v", MinTexConcreteGrime, MaxTexConcreteGrime, grime)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexConcreteSeed
	}

	return tcncParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		scale:     scale,
		cracks:    cracks,
		grime:     grime,
		palette:   tcncPresetPalette(preset),
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

func tcncPresetPalette(preset TexConcretePreset) tcncPalette {
	switch preset {
	case TexConcretePresetWeatheredBunker:
		return tcncPalette{
			base:   tcncHexConst(0x76, 0x79, 0x72),
			light:  tcncHexConst(0x9A, 0x9C, 0x92),
			dark:   tcncHexConst(0x38, 0x3C, 0x36),
			grime:  tcncHexConst(0x41, 0x46, 0x34),
			accent: tcncHexConst(0x61, 0x65, 0x5B),
		}
	case TexConcretePresetWetAsphalt:
		return tcncPalette{
			base:   tcncHexConst(0x2D, 0x30, 0x36),
			light:  tcncHexConst(0x55, 0x5A, 0x64),
			dark:   tcncHexConst(0x14, 0x16, 0x1A),
			grime:  tcncHexConst(0x1B, 0x1E, 0x22),
			accent: tcncHexConst(0x3E, 0x43, 0x4C),
		}
	case TexConcretePresetWarmLimestone:
		return tcncPalette{
			base:   tcncHexConst(0xC7, 0xBC, 0xA8),
			light:  tcncHexConst(0xE1, 0xD8, 0xC6),
			dark:   tcncHexConst(0x7D, 0x73, 0x63),
			grime:  tcncHexConst(0x88, 0x79, 0x60),
			accent: tcncHexConst(0xB3, 0xA5, 0x8F),
		}
	case TexConcretePresetPaintedIndustrial:
		return tcncPalette{
			base:   tcncHexConst(0x5E, 0x73, 0x77),
			light:  tcncHexConst(0x97, 0xA3, 0xA2),
			dark:   tcncHexConst(0x34, 0x41, 0x45),
			grime:  tcncHexConst(0x4A, 0x48, 0x40),
			accent: tcncHexConst(0x7E, 0x86, 0x85),
		}
	default: // TexConcretePresetRawGray
		return tcncPalette{
			base:   tcncHexConst(0x8E, 0x91, 0x94),
			light:  tcncHexConst(0xB4, 0xB7, 0xBA),
			dark:   tcncHexConst(0x4E, 0x51, 0x55),
			grime:  tcncHexConst(0x5C, 0x59, 0x50),
			accent: tcncHexConst(0x76, 0x7A, 0x7E),
		}
	}
}

func tcncEval(p tcncParams, u, v float64) (tcncRGB, float64) {
	switch p.mode {
	case TexConcreteAsphalt:
		return tcncEvalAsphalt(p, u, v)
	case TexConcreteSidewalk:
		return tcncEvalSidewalk(p, u, v)
	case TexConcreteAggregate:
		return tcncEvalAggregate(p, u, v)
	default:
		return tcncEvalFormwork(p, u, v)
	}
}

// tcncEvalFormwork evaluates architectural brutalist poured-concrete wall panels
// with crisp seam joints, recessed circular tie-rod holes, plywood shuttering grain,
// mottled cement blotches, and air-void bugholes.
func tcncEvalFormwork(p tcncParams, u, v float64) (tcncRGB, float64) {
	cols := p.scale
	rows := p.scale * 2

	gx := u * float64(cols)
	gy := v * float64(rows)
	ix := tcncMod(int(math.Floor(gx)), cols)
	iy := tcncMod(int(math.Floor(gy)), rows)
	lx := gx - math.Floor(gx)
	ly := gy - math.Floor(gy)

	// Per-panel subtle concrete batch tint and vertical pour gradient.
	panelTone := tcncHash2F(ix, iy, p.seed+101)
	col := tcncMixRGB(p.palette.accent, p.palette.base, 0.35+0.65*panelTone)
	col = tcncMixRGB(col, p.palette.light, (1.0-ly)*0.07)

	// Subtle plywood shuttering board grain along horizontal panel length.
	woodGrain := tcncAnisoNoise2D(u, v, cols*2, rows*14, p.seed+211)
	col = tcncMixRGB(col, p.palette.accent, (woodGrain-0.5)*0.16+0.08)

	// Broad cement hydration mottling and fine sand grain.
	mottle := tcncFBM2D(u, v, p.scale*2, 4, 0.55, p.seed+307)
	fineGrit := tcncValueNoise2D(u, v, p.scale*16, p.seed+409)
	col = tcncMixRGB(col, p.palette.light, tcncSmoothstep(0.55, 0.88, mottle)*0.30)
	col = tcncMixRGB(col, p.palette.dark, tcncSmoothstep(0.42, 0.12, mottle)*0.22)
	col = tcncOffsetRGB(col, (fineGrit-0.5)*0.06)

	hVal := 0.76 + (mottle-0.5)*0.08 + (woodGrain-0.5)*0.04 + (fineGrit-0.5)*0.05

	// Pitted air-bubble bugholes scattered across the poured surface.
	poreNoise := tcncValueNoise2D(u, v, p.scale*18, p.seed+521)
	poreDetail := tcncValueNoise2D(u, v, p.scale*28, p.seed+613)
	poreMask := tcncSmoothstep(0.84, 0.94, 0.6*poreNoise+0.4*poreDetail)
	col = tcncMixRGB(col, p.palette.dark, poreMask*0.65)
	hVal -= poreMask * 0.34

	// Crisp horizontal and vertical formwork panel seam joints.
	distEdgeX := math.Min(lx, 1.0-lx)
	distEdgeY := math.Min(ly, 1.0-ly)
	// Compensate aspect ratio (rows = 2*cols) so vertical and horizontal seams have matched width.
	edgeDist := math.Min(distEdgeX*2.0, distEdgeY)
	seamCore := 1.0 - tcncSmoothstep(0.012, 0.032, edgeDist)
	seamBevel := (1.0 - tcncSmoothstep(0.032, 0.065, edgeDist)) * (1.0 - seamCore)
	col = tcncMixRGB(col, p.palette.light, seamBevel*0.16)
	col = tcncMixRGB(col, p.palette.dark, seamCore*0.82)
	hVal = tcncLerp(hVal, 0.16, seamCore)
	hVal -= seamBevel * 0.08

	// Recessed circular tie-rod holes (2 per 2:1 panel, aspect-corrected to circles).
	holeMask, holeCone, holeDrip := tcncFormworkTieHoles(lx, ly)
	col = tcncMixRGB(col, p.palette.dark, holeCone*0.42)
	col = tcncMixRGB(col, p.palette.dark, holeMask*0.88)
	hVal = tcncLerp(hVal, 0.42, holeCone*0.65)
	hVal = tcncLerp(hVal, 0.06, holeMask)

	// Grime, water runoff streaks, tie-hole drips, and chalky efflorescence.
	if p.grime > 0 {
		stain, efflor := tcncEvalGrime(u, v, p.scale, p.grime, p.seed+701)
		drip := holeDrip * p.grime * 0.65
		totalStain := tcncClamp01(stain + drip + seamBevel*p.grime*0.28)
		col = tcncMixRGB(col, p.palette.grime, totalStain*0.72)
		col = tcncMixRGB(col, p.palette.light, efflor*0.36)
		hVal -= totalStain * 0.05
	}

	// Surface hairline cracks and spalling.
	if p.cracks > 0 {
		crackMask, spallMask := tcncEvalCracks(u, v, p.scale, p.cracks, p.seed+809)
		col = tcncMixRGB(col, p.palette.light, spallMask*0.25)
		col = tcncMixRGB(col, p.palette.dark, crackMask*0.85)
		hVal -= spallMask * 0.10
		hVal = tcncLerp(hVal, 0.08, crackMask)
	}

	return col, tcncClamp01(hVal)
}

func tcncFormworkTieHoles(lx, ly float64) (holeCore, holeCone, dripMask float64) {
	centers := [2]float64{0.25, 0.75}
	for _, cx := range centers {
		// Scale dx by 2 because panel width is 2x panel height.
		dx := (lx - cx) * 2.0
		dy := ly - 0.50
		d := math.Hypot(dx, dy)
		core := 1.0 - tcncSmoothstep(0.055, 0.085, d)
		cone := (1.0 - tcncSmoothstep(0.085, 0.145, d)) * (1.0 - core)
		if core > holeCore {
			holeCore = core
		}
		if cone > holeCone {
			holeCone = cone
		}
		// Subtle vertical water/rust streak directly beneath the tie-rod hole.
		if ly > 0.50 {
			horiz := 1.0 - tcncSmoothstep(0.03, 0.11, math.Abs(dx))
			vert := 1.0 - tcncSmoothstep(0.0, 0.48, ly-0.50)
			drip := horiz * vert
			if drip > dripMask {
				dripMask = drip
			}
		}
	}
	return holeCore, holeCone, dripMask
}

// tcncEvalAsphalt evaluates coarse dark bituminous road asphalt with fine mineral
// aggregate grit, tire-wear polish bands, and spiderweb hairline cracks.
func tcncEvalAsphalt(p tcncParams, u, v float64) (tcncRGB, float64) {
	// Asphalt naturally leans darker and bituminous while preserving preset character.
	bitumen := tcncMixRGB(p.palette.dark, p.palette.base, 0.52)
	stoneLight := tcncMixRGB(p.palette.light, p.palette.base, 0.30)
	stoneMid := p.palette.accent

	// Multi-scale crushed mineral aggregate grit.
	d1C, d2C, idC := tcncVoronoi2D(u, v, p.scale*10, p.seed+907)
	d1F, _, idF := tcncVoronoi2D(u, v, p.scale*20, p.seed+1013)
	microGrit := tcncValueNoise2D(u, v, p.scale*32, p.seed+1109)
	macroMottle := tcncFBM2D(u, v, p.scale*2, 4, 0.55, p.seed+1217)

	// Base tarmac body with subtle macro patchiness.
	col := tcncMixRGB(bitumen, p.palette.dark, tcncSmoothstep(0.35, 0.78, macroMottle)*0.32)
	hVal := 0.46 + (macroMottle-0.5)*0.08

	// Coarse crushed mineral pebbles embedded in bitumen.
	coarseEdge := tcncSmoothstep(0.02, 0.18, d2C-d1C)
	var pebbleCol tcncRGB
	switch {
	case idC < 0.24:
		pebbleCol = stoneLight
	case idC < 0.62:
		pebbleCol = stoneMid
	default:
		pebbleCol = p.palette.dark
	}
	col = tcncMixRGB(col, pebbleCol, coarseEdge*0.58)
	hVal += coarseEdge * (0.14 + 0.10*idC)

	// Fine quartz and gravel mineral flecks.
	fleckMask := tcncSmoothstep(0.36, 0.08, d1F)
	if idF > 0.72 {
		col = tcncMixRGB(col, stoneLight, fleckMask*0.55)
		hVal += fleckMask * 0.12
	} else if idF < 0.22 {
		col = tcncMixRGB(col, p.palette.dark, fleckMask*0.45)
		hVal -= fleckMask * 0.14
	}
	col = tcncOffsetRGB(col, (microGrit-0.5)*0.09)
	hVal += (microGrit - 0.5) * 0.14

	// Tire-wear polish bands along the vertical travel axis (periodic in u).
	bandFreq := p.scale / 2
	if bandFreq < 1 {
		bandFreq = 1
	}
	bandWave := 0.5 + 0.5*math.Sin(u*float64(bandFreq)*tcncTwoPi+0.6)
	tireBand := math.Pow(bandWave, 3.0) * (0.65 + 0.35*tcncAnisoNoise2D(u, v, p.scale*2, p.scale, p.seed+1301))
	col = tcncMixRGB(col, stoneLight, tireBand*0.18)
	hVal = tcncLerp(hVal, 0.62, tireBand*0.22)

	// Oil and road grime blotches.
	if p.grime > 0 {
		stain, efflor := tcncEvalGrime(u, v, p.scale, p.grime, p.seed+1409)
		col = tcncMixRGB(col, p.palette.grime, stain*0.65)
		col = tcncMixRGB(col, stoneLight, efflor*0.16)
		hVal -= stain * 0.05
	}

	// Spiderweb alligator/hairline asphalt cracks.
	if p.cracks > 0 {
		crackMask, spallMask := tcncEvalCracks(u, v, p.scale, p.cracks, p.seed+1511)
		col = tcncMixRGB(col, stoneLight, spallMask*0.18)
		col = tcncMixRGB(col, p.palette.dark, crackMask*0.92)
		hVal -= spallMask * 0.08
		hVal = tcncLerp(hVal, 0.05, crackMask)
	}

	return col, tcncClamp01(hVal)
}

// tcncEvalSidewalk evaluates gridded concrete sidewalk expansion slabs with
// smooth troweled borders, recessed broom-finish streaks, and per-slab weathering tint.
func tcncEvalSidewalk(p tcncParams, u, v float64) (tcncRGB, float64) {
	cells := p.scale
	gx := u * float64(cells)
	gy := v * float64(cells)
	ix := tcncMod(int(math.Floor(gx)), cells)
	iy := tcncMod(int(math.Floor(gy)), cells)
	lx := gx - math.Floor(gx)
	ly := gy - math.Floor(gy)

	// Per-slab weathering tint and subtle elevation offset.
	slabHash := tcncHash2F(ix, iy, p.seed+1607)
	slabWarm := tcncHash2F(ix, iy, p.seed+1709)
	col := tcncMixRGB(p.palette.accent, p.palette.base, 0.30+0.70*slabHash)
	col = tcncMixRGB(col, p.palette.light, slabWarm*0.14)

	// Broad cement mottling and fine sand aggregate.
	mottle := tcncFBM2D(u, v, cells*2, 4, 0.55, p.seed+1811)
	sand := tcncValueNoise2D(u, v, cells*18, p.seed+1907)
	col = tcncMixRGB(col, p.palette.light, tcncSmoothstep(0.55, 0.88, mottle)*0.24)
	col = tcncMixRGB(col, p.palette.dark, tcncSmoothstep(0.40, 0.10, mottle)*0.18)
	col = tcncOffsetRGB(col, (sand-0.5)*0.06)

	hVal := 0.74 + (slabHash-0.5)*0.06 + (mottle-0.5)*0.06 + (sand-0.5)*0.05

	// Distance to slab expansion joint border.
	edgeDist := math.Min(math.Min(lx, 1.0-lx), math.Min(ly, 1.0-ly))
	jointCore := 1.0 - tcncSmoothstep(0.015, 0.036, edgeDist)
	trowelBand := (1.0 - tcncSmoothstep(0.036, 0.105, edgeDist)) * (1.0 - jointCore)
	interiorMask := tcncSmoothstep(0.085, 0.125, edgeDist)

	// Recessed broom-finish streaks across the slab interior.
	broom := tcncAnisoNoise2D(u, v, cells*3, cells*26, p.seed+2011)
	broomFine := tcncAnisoNoise2D(u, v, cells*6, cells*44, p.seed+2113)
	broomVal := (0.65*broom + 0.35*broomFine) - 0.5
	col = tcncOffsetRGB(col, broomVal*0.10*interiorMask)
	hVal += broomVal * 0.12 * interiorMask

	// Smooth troweled frame around each slab edge + deep dark expansion joint.
	col = tcncMixRGB(col, p.palette.light, trowelBand*0.12)
	col = tcncMixRGB(col, p.palette.dark, jointCore*0.86)
	hVal = tcncLerp(hVal, 0.78, trowelBand*0.35)
	hVal = tcncLerp(hVal, 0.10, jointCore)

	// Grime settles preferentially near expansion joints and in mottled patches.
	if p.grime > 0 {
		stain, efflor := tcncEvalGrime(u, v, cells, p.grime, p.seed+2207)
		jointDirt := (1.0 - tcncSmoothstep(0.02, 0.16, edgeDist)) * p.grime * 0.45
		totalStain := tcncClamp01(stain + jointDirt)
		col = tcncMixRGB(col, p.palette.grime, totalStain*0.70)
		col = tcncMixRGB(col, p.palette.light, efflor*0.32)
		hVal -= totalStain * 0.05
	}

	// Stress cracks across slabs.
	if p.cracks > 0 {
		crackMask, spallMask := tcncEvalCracks(u, v, cells, p.cracks, p.seed+2311)
		col = tcncMixRGB(col, p.palette.light, spallMask*0.24)
		col = tcncMixRGB(col, p.palette.dark, crackMask*0.86)
		hVal -= spallMask * 0.10
		hVal = tcncLerp(hVal, 0.06, crackMask)
	}

	return col, tcncClamp01(hVal)
}

// tcncEvalAggregate evaluates rough exposed-pebble concrete/terrazzo pavement
// with protruding rounded gravel flecks and pitted mortar pores.
func tcncEvalAggregate(p tcncParams, u, v float64) (tcncRGB, float64) {
	// Recessed sandy cement mortar bed.
	mortarMottle := tcncFBM2D(u, v, p.scale*3, 4, 0.55, p.seed+2411)
	mortarGrit := tcncValueNoise2D(u, v, p.scale*24, p.seed+2503)
	col := tcncMixRGB(p.palette.accent, p.palette.base, 0.35+0.55*mortarMottle)
	col = tcncOffsetRGB(col, (mortarGrit-0.5)*0.08)
	hVal := 0.42 + (mortarMottle-0.5)*0.08 + (mortarGrit-0.5)*0.08

	// Pitted air-void pores in the recessed mortar bed.
	poreField := tcncValueNoise2D(u, v, p.scale*20, p.seed+2609)
	poreMask := tcncSmoothstep(0.80, 0.92, poreField)
	col = tcncMixRGB(col, p.palette.dark, poreMask*0.70)
	hVal -= poreMask * 0.24

	// Subtle periodic domain warp so pebble outlines feel organically tumbled.
	wx := tcncFBM2D(u, v, p.scale*4, 3, 0.5, p.seed+2707)
	wy := tcncFBM2D(u, v, p.scale*4, 3, 0.5, p.seed+2801)
	wu := tcncWrap01(u + (wx*2.0-1.0)*0.008)
	wv := tcncWrap01(v + (wy*2.0-1.0)*0.008)

	// Layer 1: medium gravel flecks.
	d1M, d2M, idM := tcncVoronoi2D(wu, wv, p.scale*9, p.seed+2903)
	if idM < 0.72 {
		edgeM := d2M - d1M
		maskM := tcncSmoothstep(0.08, 0.22, edgeM) * tcncSmoothstep(0.46, 0.16, d1M)
		if maskM > 0 {
			pebCol := tcncAggregatePebbleColor(p.palette, idM/0.72, mortarGrit)
			dome := math.Sqrt(math.Max(0.0, 1.0-tcncClamp01(d1M/0.46)*tcncClamp01(d1M/0.46)))
			col = tcncMixRGB(col, pebCol, maskM)
			hVal = tcncLerp(hVal, 0.58+0.24*dome, maskM)
		}
	}

	// Layer 2: coarser exposed pebbles proud of the mortar bed.
	d1L, d2L, idL := tcncVoronoi2D(wu, wv, p.scale*5, p.seed+3011)
	if idL < 0.68 {
		edgeL := d2L - d1L
		maskL := tcncSmoothstep(0.10, 0.24, edgeL) * tcncSmoothstep(0.44, 0.14, d1L)
		if maskL > 0 {
			pebCol := tcncAggregatePebbleColor(p.palette, idL/0.68, mortarMottle)
			dome := math.Sqrt(math.Max(0.0, 1.0-tcncClamp01(d1L/0.44)*tcncClamp01(d1L/0.44)))
			// Slight pebble crown highlight.
			pebCol = tcncMixRGB(pebCol, p.palette.light, dome*0.18)
			col = tcncMixRGB(col, pebCol, maskL)
			hVal = tcncLerp(hVal, 0.66+0.28*dome, maskL)
		}
	}

	// Grime settles into the recessed mortar pockets around pebbles.
	if p.grime > 0 {
		stain, efflor := tcncEvalGrime(u, v, p.scale, p.grime, p.seed+3109)
		pocketWeight := 1.0 - tcncSmoothstep(0.45, 0.80, hVal)
		totalStain := tcncClamp01(stain*(0.55+0.75*pocketWeight) + pocketWeight*p.grime*0.25)
		col = tcncMixRGB(col, p.palette.grime, totalStain*0.72)
		col = tcncMixRGB(col, p.palette.light, efflor*0.25)
		hVal -= totalStain * 0.05
	}

	// Hairline cracks cutting through mortar and aggregate.
	if p.cracks > 0 {
		crackMask, spallMask := tcncEvalCracks(u, v, p.scale, p.cracks, p.seed+3203)
		col = tcncMixRGB(col, p.palette.light, spallMask*0.20)
		col = tcncMixRGB(col, p.palette.dark, crackMask*0.88)
		hVal -= spallMask * 0.08
		hVal = tcncLerp(hVal, 0.06, crackMask)
	}

	return col, tcncClamp01(hVal)
}

func tcncAggregatePebbleColor(pal tcncPalette, selector, variation float64) tcncRGB {
	var c tcncRGB
	switch {
	case selector < 0.30:
		c = pal.light
	case selector < 0.60:
		c = pal.base
	case selector < 0.84:
		c = pal.accent
	default:
		c = pal.dark
	}
	return tcncOffsetRGB(c, (variation-0.5)*0.10)
}

// tcncEvalCracks synthesizes strictly periodic domain-warped hairline stress cracks
// and adjacent chipped spalling halos.
func tcncEvalCracks(u, v float64, scale int, intensity float64, seed int64) (crackMask, spallMask float64) {
	if intensity <= 0 {
		return 0, 0
	}
	wx := tcncFBM2D(u, v, scale*2, 4, 0.55, seed+19)
	wy := tcncFBM2D(u, v, scale*2, 4, 0.55, seed+43)
	warpAmt := 0.045 / math.Sqrt(float64(scale))
	wu := tcncWrap01(u + (wx*2.0-1.0)*warpAmt)
	wv := tcncWrap01(v + (wy*2.0-1.0)*warpAmt)

	// Primary fracture network from Voronoi cell edges.
	d1A, d2A, _ := tcncVoronoi2D(wu, wv, scale, seed+71)
	edgeA := d2A - d1A

	// Secondary finer branching fractures.
	d1B, d2B, _ := tcncVoronoi2D(wu, wv, scale*2, seed+113)
	edgeB := d2B - d1B

	// Cluster gate controls how much of the fracture network opens at lower intensities.
	cluster := tcncFBM2D(u, v, scale, 3, 0.5, seed+157)
	gateThreshold := 1.0 - intensity*0.92
	gate := tcncSmoothstep(gateThreshold-0.18, gateThreshold+0.12, cluster)

	widthA := 0.014 + 0.022*intensity
	widthB := 0.010 + 0.015*intensity
	cA := (1.0 - tcncSmoothstep(widthA*0.35, widthA, edgeA)) * gate
	cB := (1.0 - tcncSmoothstep(widthB*0.35, widthB, edgeB)) * gate * 0.72 * tcncSmoothstep(0.20, 0.85, intensity)

	crackMask = tcncClamp01(math.Max(cA, cB))

	spallA := (1.0 - tcncSmoothstep(widthA, widthA*2.8, edgeA)) * (1.0 - cA) * gate
	spallMask = tcncClamp01(spallA * intensity)
	return crackMask, spallMask
}

// tcncEvalGrime synthesizes strictly periodic water-runoff streaks, damp mottling,
// and subtle chalky mineral efflorescence.
func tcncEvalGrime(u, v float64, scale int, intensity float64, seed int64) (stainMask, efflorMask float64) {
	if intensity <= 0 {
		return 0, 0
	}
	broad := tcncFBM2D(u, v, scale, 4, 0.55, seed+23)
	streaks := tcncAnisoNoise2D(u, v, scale*4, scale, seed+67)
	streakDetail := tcncAnisoNoise2D(u, v, scale*8, scale*2, seed+109)

	stainRaw := 0.52*broad + 0.30*streaks + 0.18*streakDetail
	stainMask = tcncSmoothstep(0.44-0.18*intensity, 0.82, stainRaw) * intensity

	effRaw := tcncFBM2D(u, v, scale*2, 3, 0.5, seed+191)
	efflorMask = tcncSmoothstep(0.68-0.12*intensity, 0.90, effRaw) * intensity * 0.65
	return tcncClamp01(stainMask), tcncClamp01(efflorMask)
}

// tcncFBM2D evaluates strictly 2D-periodic fractional Brownian motion in [0, 1].
func tcncFBM2D(u, v float64, basePeriod, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	period := basePeriod
	if period < 1 {
		period = 1
	}
	for oct := range octaves {
		n := tcncValueNoise2D(u, v, period, seed+int64(oct)*7919)
		sum += amp * n
		norm += amp
		amp *= persistence
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tcncValueNoise2D evaluates strictly 2D-periodic quintic-interpolated value noise in [0, 1].
func tcncValueNoise2D(u, v float64, period int, seed int64) float64 {
	return tcncAnisoNoise2D(u, v, period, period, seed)
}

// tcncAnisoNoise2D evaluates strictly 2D-periodic anisotropic value noise with independent X/Y integer periods.
func tcncAnisoNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := tcncFade(fx)
	sy := tcncFade(fy)

	x0 := tcncMod(ix, periodX)
	x1 := tcncMod(ix+1, periodX)
	y0 := tcncMod(iy, periodY)
	y1 := tcncMod(iy+1, periodY)

	n00 := tcncHash2F(x0, y0, seed)
	n10 := tcncHash2F(x1, y0, seed)
	n01 := tcncHash2F(x0, y1, seed)
	n11 := tcncHash2F(x1, y1, seed)

	nx0 := tcncLerp(n00, n10, sx)
	nx1 := tcncLerp(n01, n11, sx)
	return tcncLerp(nx0, nx1, sy)
}

// tcncVoronoi2D evaluates strictly 2D-periodic Voronoi F1, F2 distances and nearest cell hash in [0, 1).
func tcncVoronoi2D(u, v float64, period int, seed int64) (d1, d2, cellID float64) {
	if period < 1 {
		period = 1
	}
	x := u * float64(period)
	y := v * float64(period)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := tcncMod(iy+dy, period)
		for dx := -1; dx <= 1; dx++ {
			cx := tcncMod(ix+dx, period)
			ox := tcncHash2F(cx, cy, seed+17)
			oy := tcncHash2F(cx, cy, seed+53)
			px := float64(dx) + ox - fx
			py := float64(dy) + oy - fy
			dist := math.Hypot(px, py)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tcncHash2F(cx, cy, seed+97)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, cellID
}

func tcncSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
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

func tcncHexConst(r, g, b uint8) tcncRGB {
	return tcncRGB{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}
}

func tcncMixRGB(a, b tcncRGB, t float64) tcncRGB {
	t = tcncClamp01(t)
	return tcncRGB{
		tcncLerp(a[0], b[0], t),
		tcncLerp(a[1], b[1], t),
		tcncLerp(a[2], b[2], t),
	}
}

func tcncOffsetRGB(c tcncRGB, delta float64) tcncRGB {
	return tcncRGB{
		tcncClamp01(c[0] + delta),
		tcncClamp01(c[1] + delta),
		tcncClamp01(c[2] + delta),
	}
}

func tcncHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcncFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tcncSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcncClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcncMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcncWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tcncClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcncLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcncQuantizeU8(v float64) uint8 {
	c := tcncClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tcncRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
