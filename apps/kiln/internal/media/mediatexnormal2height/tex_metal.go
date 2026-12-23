package mediatexnormal2height

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexMetalPattern names a procedural industrial metal surface pattern.
type TexMetalPattern string

const (
	TexMetalBrushed      TexMetalPattern = "brushed"
	TexMetalDiamondPlate TexMetalPattern = "diamond-plate"
	TexMetalCorrugated   TexMetalPattern = "corrugated"
	TexMetalRiveted      TexMetalPattern = "riveted"
	TexMetalHexMesh      TexMetalPattern = "hex-mesh"
)

// TexMetalPreset names a built-in metallic alloy and patina color palette.
type TexMetalPreset string

const (
	TexMetalSteel      TexMetalPreset = "steel"
	TexMetalAluminum   TexMetalPreset = "aluminum"
	TexMetalCopper     TexMetalPreset = "copper"
	TexMetalBrass      TexMetalPreset = "brass"
	TexMetalGunmetal   TexMetalPreset = "gunmetal"
	TexMetalRustedIron TexMetalPreset = "rusted-iron"
)

const (
	DefaultTexMetalWidth   = 512
	DefaultTexMetalHeight  = 512
	MinTexMetalDim         = 16
	MaxTexMetalDim         = 4096
	DefaultTexMetalPattern = TexMetalBrushed
	DefaultTexMetalPreset  = TexMetalSteel
	DefaultTexMetalScale   = 8
	MinTexMetalScale       = 2
	MaxTexMetalScale       = 64
	DefaultTexMetalWear    = 0.25
	MinTexMetalWear        = 0.0
	MaxTexMetalWear        = 1.0
	DefaultTexMetalSeed    = int64(1)
)

// ListTexMetalPatterns returns all supported metal patterns in canonical order.
func ListTexMetalPatterns() []string {
	return []string{
		string(TexMetalBrushed),
		string(TexMetalDiamondPlate),
		string(TexMetalCorrugated),
		string(TexMetalRiveted),
		string(TexMetalHexMesh),
	}
}

// ParseTexMetalPattern validates and normalizes a metal pattern name.
func ParseTexMetalPattern(raw string) (TexMetalPattern, error) {
	p := TexMetalPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMetalBrushed, TexMetalDiamondPlate, TexMetalCorrugated, TexMetalRiveted, TexMetalHexMesh:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex metal pattern %q (want %s)", raw, strings.Join(ListTexMetalPatterns(), ", "))
	}
}

// ListTexMetalPresets returns all supported metal alloy presets in canonical order.
func ListTexMetalPresets() []string {
	return []string{
		string(TexMetalSteel),
		string(TexMetalAluminum),
		string(TexMetalCopper),
		string(TexMetalBrass),
		string(TexMetalGunmetal),
		string(TexMetalRustedIron),
	}
}

// ParseTexMetalPreset validates and normalizes a metal preset name.
func ParseTexMetalPreset(raw string) (TexMetalPreset, error) {
	p := TexMetalPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMetalSteel, TexMetalAluminum, TexMetalCopper, TexMetalBrass, TexMetalGunmetal, TexMetalRustedIron:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex metal preset %q (want %s)", raw, strings.Join(ListTexMetalPresets(), ", "))
	}
}

// TexMetalOptions configures GenerateTexMetal and GenerateTexMetalFile.
type TexMetalOptions struct {
	Width     int
	Height    int
	Pattern   TexMetalPattern
	Preset    TexMetalPreset
	Scale     int
	Wear      float64
	HeightMap bool
	Seed      int64
}

// DefaultTexMetalOptions returns TexMetalOptions populated with defaults.
func DefaultTexMetalOptions() TexMetalOptions {
	return TexMetalOptions{
		Width:     DefaultTexMetalWidth,
		Height:    DefaultTexMetalHeight,
		Pattern:   DefaultTexMetalPattern,
		Preset:    DefaultTexMetalPreset,
		Scale:     DefaultTexMetalScale,
		Wear:      DefaultTexMetalWear,
		HeightMap: false,
		Seed:      DefaultTexMetalSeed,
	}
}

// TexMetalReport summarizes a generated procedural metal texture.
type TexMetalReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Pattern        string  `json:"pattern"`
	Preset         string  `json:"preset"`
	Scale          int     `json:"scale"`
	HeightMap      bool    `json:"heightMap"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
}

type tmtlPalette struct {
	base      [3]float64
	highlight [3]float64
	crevice   [3]float64
	patina    [3]float64
}

type tmtlParams struct {
	width     int
	height    int
	pattern   TexMetalPattern
	preset    TexMetalPreset
	scale     int
	wear      float64
	heightMap bool
	seed      int64
	palette   tmtlPalette
}

// GenerateTexMetal synthesizes a strictly seamless procedural industrial metal
// texture (or grayscale height/bump map when HeightMap is true).
func GenerateTexMetal(opts TexMetalOptions) (*image.NRGBA, TexMetalReport, error) {
	p, err := tmtlResolveParams(opts)
	if err != nil {
		return nil, TexMetalReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			rgb := tmtlEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := tmtlQuantizeU8(rgb[0])
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = tmtlQuantizeU8(rgb[0])
				g8 = tmtlQuantizeU8(rgb[1])
				b8 = tmtlQuantizeU8(rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := TexMetalReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Preset:         string(p.preset),
		Scale:          p.scale,
		HeightMap:      p.heightMap,
		MeanLuminance:  tmtlRound6(meanLuma),
		ContrastStdDev: tmtlRound6(math.Sqrt(variance)),
	}
	return img, report, nil
}

// GenerateTexMetalFile generates a procedural metal texture and writes it atomically as PNG.
func GenerateTexMetalFile(outPath string, opts TexMetalOptions) (TexMetalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMetalReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexMetal(opts)
	if err != nil {
		return TexMetalReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexMetalReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexMetalReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tmtlResolveParams(opts TexMetalOptions) (tmtlParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexMetalWidth
	}
	if w < MinTexMetalDim || w > MaxTexMetalDim {
		return tmtlParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMetalDim, MaxTexMetalDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMetalHeight
	}
	if h < MinTexMetalDim || h > MaxTexMetalDim {
		return tmtlParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMetalDim, MaxTexMetalDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexMetalPattern
	}
	pattern, err := ParseTexMetalPattern(string(pattern))
	if err != nil {
		return tmtlParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexMetalPreset
	}
	preset, err = ParseTexMetalPreset(string(preset))
	if err != nil {
		return tmtlParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexMetalScale
	}
	if scale < MinTexMetalScale || scale > MaxTexMetalScale {
		return tmtlParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexMetalScale, MaxTexMetalScale, scale)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexMetalWear || wear > MaxTexMetalWear {
		return tmtlParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexMetalWear, MaxTexMetalWear, wear)
	}

	pal := tmtlPresetPalette(preset)

	return tmtlParams{
		width:     w,
		height:    h,
		pattern:   pattern,
		preset:    preset,
		scale:     scale,
		wear:      wear,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
		palette:   pal,
	}, nil
}

func tmtlPresetPalette(preset TexMetalPreset) tmtlPalette {
	var baseHex, hiHex, crevHex, patHex string
	switch preset {
	case TexMetalAluminum:
		baseHex, hiHex, crevHex, patHex = "#c8ced4", "#eef2f6", "#6b727a", "#8d928e"
	case TexMetalCopper:
		baseHex, hiHex, crevHex, patHex = "#b86b43", "#e6a47a", "#4d2716", "#428b77"
	case TexMetalBrass:
		baseHex, hiHex, crevHex, patHex = "#bfa04b", "#ead48a", "#4e3e18", "#556c4b"
	case TexMetalGunmetal:
		baseHex, hiHex, crevHex, patHex = "#464d55", "#76808d", "#1b1f25", "#5e4635"
	case TexMetalRustedIron:
		baseHex, hiHex, crevHex, patHex = "#5b4b42", "#857063", "#241b16", "#a84c23"
	default: // TexMetalSteel
		baseHex, hiHex, crevHex, patHex = "#8e969e", "#c7cfd7", "#394047", "#7c5235"
	}
	return tmtlPalette{
		base:      tmtlMustHexRGB(baseHex),
		highlight: tmtlMustHexRGB(hiHex),
		crevice:   tmtlMustHexRGB(crevHex),
		patina:    tmtlMustHexRGB(patHex),
	}
}

func tmtlEval(p tmtlParams, u, v float64) [3]float64 {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.pattern {
	case TexMetalDiamondPlate:
		return tmtlEvalDiamondPlate(p, u, v)
	case TexMetalCorrugated:
		return tmtlEvalCorrugated(p, u, v)
	case TexMetalRiveted:
		return tmtlEvalRiveted(p, u, v)
	case TexMetalHexMesh:
		return tmtlEvalHexMesh(p, u, v)
	default: // TexMetalBrushed
		return tmtlEvalBrushed(p, u, v)
	}
}

// tmtlEvalBrushed synthesizes anisotropic linear brushed metal streaks with fine micro-scratches.
func tmtlEvalBrushed(p tmtlParams, u, v float64) [3]float64 {
	grain := tmtlBrushedGrain(u, v, p.scale, p.seed+101)
	fine := tmtlPeriodicFBM(u, v, p.scale, p.scale*48, 2, p.seed+211)
	sheen := tmtlPeriodicFBM(u, v, 2, tmtlMaxInt(4, p.scale), 3, p.seed+307)
	scratch := tmtlMicroScratches(u, v, p.scale, p.seed+401)
	patina := tmtlPatinaField(u, v, p.scale, p.seed+509)

	if p.heightMap {
		h := 0.56 + 0.18*grain + 0.08*fine + 0.06*sheen - 0.14*scratch*p.wear - 0.08*patina*p.wear
		h = tmtlClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tmtlClamp01(0.45 + 0.35*sheen + 0.25*grain)
	crevMask := tmtlClamp01(0.18*(1.0-tmtlClamp01(0.5+0.5*grain)) + 0.12*scratch)
	return tmtlShadeMetal(p.palette, hiMask, crevMask, grain+0.4*fine, scratch, patina, p.wear, 0.0)
}

// tmtlEvalDiamondPlate synthesizes alternating 90-degree raised diamond tread bars on rolled metal plate.
func tmtlEvalDiamondPlate(p tmtlParams, u, v float64) [3]float64 {
	n := p.scale
	fx := u * float64(n)
	fy := v * float64(n)
	ixRaw := int(math.Floor(fx))
	iyRaw := int(math.Floor(fy))
	ix := tmtlMod(ixRaw, n)
	iy := tmtlMod(iyRaw, n)
	lx := fx - float64(ixRaw) - 0.5
	ly := fy - float64(iyRaw) - 0.5

	// Alternate 45-degree / 135-degree orientation across checkerboard cells.
	const invSqrt2 = 0.7071067811865476
	var rx, ry float64
	if (ix+iy)%2 == 0 {
		rx = (lx + ly) * invSqrt2
		ry = (-lx + ly) * invSqrt2
	} else {
		rx = (lx - ly) * invSqrt2
		ry = (lx + ly) * invSqrt2
	}

	// Pinched lozenge / diamond tread bar profile centered in the cell.
	const barLen = 0.35
	const barHalfW = 0.105
	ax := math.Abs(rx)
	ay := math.Abs(ry)
	tLen := tmtlClamp01(ax / barLen)
	localW := barHalfW * math.Pow(1.0-tLen*tLen, 0.72)

	var tread float64
	if ax < barLen && localW > 1e-6 {
		across := 1.0 - tmtlSmoothstep(0.0, localW, ay)
		along := 1.0 - tmtlSmoothstep(barLen*0.78, barLen, ax)
		tread = math.Pow(tmtlClamp01(across*along), 0.58)
	}

	// Collar grime halo around the base of the raised tread bar.
	collarW := barHalfW*(1.0-tLen*tLen*0.85) + 0.065
	collarDist := ay - localW
	collar := 0.0
	if ax < barLen+0.05 && collarDist > -0.01 && ay < collarW {
		collar = (1.0 - tmtlSmoothstep(0.0, 0.065, math.Abs(collarDist))) * (1.0 - tmtlSmoothstep(barLen*0.85, barLen+0.05, ax))
	}

	grain := tmtlBrushedGrain(u, v, p.scale, p.seed+613)
	scratch := tmtlMicroScratches(u, v, p.scale, p.seed+701)
	patina := tmtlPatinaField(u, v, p.scale, p.seed+809)

	if p.heightMap {
		baseH := 0.30 + 0.05*grain - 0.06*collar - 0.05*scratch*p.wear
		treadH := 0.34 + 0.60*tread
		h := tmtlClamp01(tmtlLerp(baseH, treadH, tmtlSmoothstep(0.02, 0.25, tread)))
		return [3]float64{h, h, h}
	}

	hiMask := tmtlClamp01(0.18 + 0.78*tread)
	crevMask := tmtlClamp01(0.32*(1.0-tread) + 0.55*collar)
	return tmtlShadeMetal(p.palette, hiMask, crevMask, grain*0.7, scratch, patina, p.wear, 0.0)
}

// tmtlEvalCorrugated synthesizes galvanized corrugated steel ribs with valley grime and zinc spangle.
func tmtlEvalCorrugated(p tmtlParams, u, v float64) [3]float64 {
	phase := u * float64(p.scale)
	fx := phase - math.Floor(phase)

	// Blend cosine wave with soft-clamped trapezoid for authentic stamped roofing ribs.
	wave := 0.5 + 0.5*math.Cos(2.0*math.Pi*fx)
	rib := tmtlSmoothstep(0.08, 0.92, wave)

	// Directional slope shading cue (subtle catch-light on one flank).
	slope := -math.Sin(2.0 * math.Pi * fx)
	flankHighlight := tmtlClamp01(0.5 + 0.5*slope)

	// Galvanized zinc spangle crystal facets + vertical water-streak grime in valleys.
	spangle := tmtlPeriodicNoise(u, v, p.scale*4, p.scale*4, p.seed+907)*2.0 - 1.0
	streaks := tmtlPeriodicFBM(u, v, p.scale*2, tmtlMaxInt(2, p.scale/2), 3, p.seed+1009)
	scratch := tmtlMicroScratches(u, v, p.scale, p.seed+1103)
	patina := tmtlClamp01(0.5 + 0.5*streaks)

	if p.heightMap {
		h := 0.16 + 0.72*rib + 0.03*spangle - 0.06*scratch*p.wear
		h = tmtlClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tmtlClamp01(0.15 + 0.65*rib + 0.20*flankHighlight*rib)
	crevMask := tmtlClamp01((1.0-rib)*0.78 + 0.15*patina*(1.0-rib))
	return tmtlShadeMetal(p.palette, hiMask, crevMask, spangle*0.55, scratch, patina, p.wear, 0.0)
}

// tmtlEvalRiveted synthesizes beveled rectangular hull armor panels with recessed weld seams and corner rivets.
func tmtlEvalRiveted(p tmtlParams, u, v float64) [3]float64 {
	cols := tmtlMaxInt(1, p.scale/2)
	rows := p.scale

	fy := v * float64(rows)
	rowRaw := int(math.Floor(fy))
	row := tmtlMod(rowRaw, rows)
	ly := fy - float64(rowRaw)

	// Stagger alternate rows by half a panel width; strictly periodic modulo cols.
	stagger := 0.5 * float64(row%2)
	fx := u*float64(cols) + stagger
	colRaw := int(math.Floor(fx))
	col := tmtlMod(colRaw, cols)
	lx := fx - float64(colRaw)

	// Per-panel subtle tone shift and independent grain phase.
	toneShift := (tmtlHash2F(col, row, p.seed+1201) - 0.5) * 0.14
	heightBias := (tmtlHash2F(col, row, p.seed+1301) - 0.5) * 0.04

	// Uniform isotropic UV distances to panel edges.
	pw := 1.0 / float64(cols)
	ph := 1.0 / float64(rows)
	cellScale := math.Min(pw, ph)
	distX := math.Min(lx, 1.0-lx) * pw
	distY := math.Min(ly, 1.0-ly) * ph
	minDist := math.Min(distX, distY)

	seamW := cellScale * 0.055
	bevelW := cellScale * 0.16
	seamFac := 1.0 - tmtlSmoothstep(seamW*0.35, seamW, minDist)
	bevelFac := (1.0 - tmtlSmoothstep(seamW*0.6, bevelW, minDist)) * (1.0 - seamFac)

	// Circular domed rivets placed near panel corners and horizontal midpoints.
	rivetCap, rivetCollar := tmtlPanelRivet(lx, ly, pw, ph, cellScale)

	grain := tmtlBrushedGrain(u, v, p.scale, p.seed+1409)
	scratch := tmtlMicroScratches(u, v, p.scale, p.seed+1511)
	patina := tmtlPatinaField(u, v, p.scale, p.seed+1601)

	if p.heightMap {
		panelH := 0.64 + heightBias + 0.05*grain - 0.16*bevelFac
		h := tmtlLerp(panelH, 0.09, seamFac)
		h = tmtlLerp(h, 0.42, rivetCollar*0.7)
		h = tmtlLerp(h, 0.95, rivetCap)
		h -= 0.05 * scratch * p.wear
		h = tmtlClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tmtlClamp01(0.32 + 0.16*bevelFac + 0.62*rivetCap)
	crevMask := tmtlClamp01(0.92*seamFac + 0.55*rivetCollar + 0.18*bevelFac)
	return tmtlShadeMetal(p.palette, hiMask, crevMask, grain*0.65, scratch, patina, p.wear, toneShift)
}

// tmtlEvalHexMesh synthesizes a strictly 2D-periodic perforated hexagonal metal vent/grating plate.
func tmtlEvalHexMesh(p tmtlParams, u, v float64) [3]float64 {
	nx := p.scale
	// Even row count guarantees the 0.5-column hex stagger wraps seamlessly across v=0/1.
	nyPairs := int(math.Round(float64(nx) / math.Sqrt(3.0)))
	if nyPairs < 1 {
		nyPairs = 1
	}
	ny := 2 * nyPairs
	aspect := float64(nx) / float64(ny)

	gx := u * float64(nx)
	gy := v * float64(ny)
	baseIx := int(math.Floor(gx))
	baseIy := int(math.Floor(gy))

	minHexD := 1e9
	for dy := -1; dy <= 1; dy++ {
		iy := baseIy + dy
		rowMod := tmtlMod(iy, ny)
		rowOffset := 0.5 * float64(rowMod&1)
		for dx := -1; dx <= 1; dx++ {
			ix := baseIx + dx
			cx := float64(ix) + rowOffset
			cy := float64(iy)
			ddx := gx - cx
			ddy := (gy - cy) * aspect
			d := tmtlHexDist(ddx, ddy)
			if d < minHexD {
				minHexD = d
			}
		}
	}

	// Hole interior, chamfered rim bevel, and solid metal web strut.
	const holeR = 0.33
	const rimR = 0.40
	holeMask := 1.0 - tmtlSmoothstep(holeR-0.02, holeR+0.015, minHexD)
	rimMask := tmtlSmoothstep(holeR-0.01, holeR+0.025, minHexD) * (1.0 - tmtlSmoothstep(rimR-0.02, rimR+0.02, minHexD))
	webMask := tmtlSmoothstep(holeR, rimR, minHexD)

	grain := tmtlBrushedGrain(u, v, p.scale, p.seed+1709)
	scratch := tmtlMicroScratches(u, v, p.scale, p.seed+1801)
	patina := tmtlPatinaField(u, v, p.scale, p.seed+1907)

	if p.heightMap {
		webH := 0.78 + 0.06*grain - 0.06*scratch*p.wear
		rimH := 0.48
		holeH := 0.04
		h := tmtlLerp(rimH, webH, webMask)
		h = tmtlLerp(h, holeH, holeMask)
		h = tmtlClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tmtlClamp01(0.45*webMask + 0.35*rimMask)
	crevMask := tmtlClamp01(0.95*holeMask + 0.30*rimMask)
	col := tmtlShadeMetal(p.palette, hiMask, crevMask, grain*0.55, scratch, patina, p.wear, 0.0)
	// Darken perforated vent cavities deeply to convey depth.
	cavityDark := 1.0 - 0.82*holeMask
	col[0] = tmtlClamp01(col[0] * cavityDark)
	col[1] = tmtlClamp01(col[1] * cavityDark)
	col[2] = tmtlClamp01(col[2] * cavityDark)
	return col
}

func tmtlPanelRivet(lx, ly, pw, ph, cellScale float64) (capFac, collarFac float64) {
	insetX := math.Min(0.14, cellScale*0.22/pw)
	insetY := math.Min(0.24, cellScale*0.22/ph)

	// Check closest X rivet column (left, center if wide plate, right).
	dxL := math.Abs(lx-insetX) * pw
	dxR := math.Abs(lx-(1.0-insetX)) * pw
	dx := math.Min(dxL, dxR)
	if pw >= ph*1.4 {
		dxM := math.Abs(lx-0.5) * pw
		if dxM < dx {
			dx = dxM
		}
	}

	dyB := math.Abs(ly-insetY) * ph
	dyT := math.Abs(ly-(1.0-insetY)) * ph
	dy := math.Min(dyB, dyT)

	dist := math.Hypot(dx, dy)
	radius := cellScale * 0.055
	if radius <= 1e-6 || dist >= radius*2.1 {
		return 0, 0
	}
	if dist < radius {
		t := dist / radius
		capFac = math.Sqrt(math.Max(0.0, 1.0-t*t))
	}
	collarFac = tmtlSmoothstep(radius*0.75, radius*1.15, dist) * (1.0 - tmtlSmoothstep(radius*1.2, radius*1.95, dist))
	return capFac, collarFac
}

func tmtlBrushedGrain(u, v float64, scale int, seed int64) float64 {
	fx1 := tmtlMaxInt(2, scale/2)
	fy1 := tmtlMaxInt(16, scale*16)
	n1 := tmtlPeriodicFBM(u, v, fx1, fy1, 3, seed)
	n2 := tmtlPeriodicNoise(u, v, scale, tmtlMaxInt(32, scale*32), seed+73)*2.0 - 1.0
	return 0.65*n1 + 0.35*n2
}

func tmtlMicroScratches(u, v float64, scale int, seed int64) float64 {
	// Two strictly periodic diagonal/anisotropic scratch fields wrapped on [0, 1)^2.
	u1 := u + v
	u1 -= math.Floor(u1)
	v1 := u - v
	v1 -= math.Floor(v1)

	fLong := tmtlMaxInt(2, scale/2)
	fShort := tmtlMaxInt(16, scale*12)
	s1 := 1.0 - math.Abs(tmtlPeriodicNoise(u1, v1, fLong, fShort, seed)*2.0-1.0)
	s2 := 1.0 - math.Abs(tmtlPeriodicNoise(v1, u1, fLong, fShort, seed+193)*2.0-1.0)

	// Gate scratches with low-frequency periodic mask so they appear in natural clusters.
	cluster := tmtlClamp01(tmtlPeriodicNoise(u, v, tmtlMaxInt(2, scale/2), tmtlMaxInt(2, scale/2), seed+317)*1.4 - 0.35)
	sc := math.Max(math.Pow(tmtlClamp01(s1), 14.0), math.Pow(tmtlClamp01(s2), 14.0))
	return tmtlClamp01(sc * cluster * 1.8)
}

func tmtlPatinaField(u, v float64, scale int, seed int64) float64 {
	f := tmtlMaxInt(2, scale/2)
	n := tmtlPeriodicFBM(u, v, f, f, 4, seed)
	return tmtlClamp01(0.5 + 0.55*n)
}

func tmtlShadeMetal(pal tmtlPalette, hiMask, crevMask, grain, scratch, patina, wear, toneShift float64) [3]float64 {
	// Blend base and highlight metal tones.
	r := tmtlLerp(pal.base[0], pal.highlight[0], hiMask*0.78)
	g := tmtlLerp(pal.base[1], pal.highlight[1], hiMask*0.78)
	b := tmtlLerp(pal.base[2], pal.highlight[2], hiMask*0.78)

	// Apply anisotropic brushed grain and per-panel tone shift.
	mod := 1.0 + toneShift + grain*0.11
	r *= mod
	g *= mod
	b *= mod

	// Darken recessed crevices, seams, and valleys.
	r = tmtlLerp(r, pal.crevice[0], crevMask*0.85)
	g = tmtlLerp(g, pal.crevice[1], crevMask*0.85)
	b = tmtlLerp(b, pal.crevice[2], crevMask*0.85)

	// Accumulate patina / rust / grime driven by wear in crevices and mottled patches.
	if wear > 0 {
		crevPat := tmtlClamp01(wear * (0.35 + 0.90*patina) * (0.20 + 0.95*crevMask))
		surfPat := tmtlClamp01((patina-(1.0-wear*0.82))*2.4) * wear * 0.72
		patMix := tmtlClamp01(math.Max(crevPat, surfPat))
		r = tmtlLerp(r, pal.patina[0], patMix)
		g = tmtlLerp(g, pal.patina[1], patMix)
		b = tmtlLerp(b, pal.patina[2], patMix)

		// Bright exposed raw-metal micro-scratches.
		scMix := tmtlClamp01(scratch * wear * 0.65)
		r = tmtlLerp(r, pal.highlight[0], scMix)
		g = tmtlLerp(g, pal.highlight[1], scMix)
		b = tmtlLerp(b, pal.highlight[2], scMix)
	}

	return [3]float64{
		tmtlClamp01(r),
		tmtlClamp01(g),
		tmtlClamp01(b),
	}
}

func tmtlHexDist(dx, dy float64) float64 {
	ax := math.Abs(dx)
	ay := math.Abs(dy)
	return math.Max(ax, 0.5*ax+0.8660254037844386*ay)
}

func tmtlPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := tmtlPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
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

func tmtlPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tmtlMod(ix0, freqX)
	x1 := tmtlMod(ix0+1, freqX)
	y0 := tmtlMod(iy0, freqY)
	y1 := tmtlMod(iy0+1, freqY)

	v00 := tmtlHash2F(x0, y0, seed)
	v10 := tmtlHash2F(x1, y0, seed)
	v01 := tmtlHash2F(x0, y1, seed)
	v11 := tmtlHash2F(x1, y1, seed)

	nx0 := tmtlLerp(v00, v10, sx)
	nx1 := tmtlLerp(v01, v11, sx)
	return tmtlLerp(nx0, nx1, sy)
}

func tmtlHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmtlMustHexRGB(s string) [3]float64 {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, _ := strconv.ParseUint(raw, 16, 32)
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}
}

func tmtlSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmtlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmtlMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmtlMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tmtlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmtlLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmtlQuantizeU8(v float64) uint8 {
	q := math.Round(tmtlClamp01(v) * 255.0)
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tmtlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
