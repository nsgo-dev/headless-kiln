package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// TexCarpetPattern names a procedural seamless carpet, rug, or tatami mat pattern.
type TexCarpetPattern string

const (
	TexCarpetHotel   TexCarpetPattern = "hotel"
	TexCarpetPersian TexCarpetPattern = "persian"
	TexCarpetTatami  TexCarpetPattern = "tatami"
	TexCarpetShag    TexCarpetPattern = "shag"
	TexCarpetRunner  TexCarpetPattern = "runner"
)

// TexCarpetPreset names a built-in carpet, rug, or tatami color palette preset.
type TexCarpetPreset string

const (
	TexCarpetCrimsonGold    TexCarpetPreset = "crimson-gold"
	TexCarpetOverlookOrange TexCarpetPreset = "overlook-orange"
	TexCarpetRoyalNavy      TexCarpetPreset = "royal-navy"
	TexCarpetTatamiStraw    TexCarpetPreset = "tatami-straw"
	TexCarpetEmeraldVelvet  TexCarpetPreset = "emerald-velvet"
	TexCarpetCharcoalOffice TexCarpetPreset = "charcoal-office"
)

const (
	DefaultTexCarpetWidth   = 512
	DefaultTexCarpetHeight  = 512
	MinTexCarpetDim         = 16
	MaxTexCarpetDim         = 4096
	DefaultTexCarpetPattern = TexCarpetHotel
	DefaultTexCarpetPreset  = TexCarpetCrimsonGold
	DefaultTexCarpetScale   = 4
	MinTexCarpetScale       = 1
	MaxTexCarpetScale       = 32
	DefaultTexCarpetPile    = 0.35
	MinTexCarpetPile        = 0.0
	MaxTexCarpetPile        = 1.0
	DefaultTexCarpetWear    = 0.1
	MinTexCarpetWear        = 0.0
	MaxTexCarpetWear        = 1.0
	DefaultTexCarpetSeed    = int64(1)
)

// ListTexCarpetPatterns returns all supported carpet patterns in canonical order.
func ListTexCarpetPatterns() []string {
	return []string{
		string(TexCarpetHotel),
		string(TexCarpetPersian),
		string(TexCarpetTatami),
		string(TexCarpetShag),
		string(TexCarpetRunner),
	}
}

// ParseTexCarpetPattern validates and normalizes a carpet pattern name.
func ParseTexCarpetPattern(raw string) (TexCarpetPattern, error) {
	p := TexCarpetPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCarpetHotel, TexCarpetPersian, TexCarpetTatami, TexCarpetShag, TexCarpetRunner:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex carpet pattern %q (want %s)", raw, strings.Join(ListTexCarpetPatterns(), ", "))
	}
}

// ListTexCarpetPresets returns all supported carpet color presets in canonical order.
func ListTexCarpetPresets() []string {
	return []string{
		string(TexCarpetCrimsonGold),
		string(TexCarpetOverlookOrange),
		string(TexCarpetRoyalNavy),
		string(TexCarpetTatamiStraw),
		string(TexCarpetEmeraldVelvet),
		string(TexCarpetCharcoalOffice),
	}
}

// ParseTexCarpetPreset validates and normalizes a carpet preset name.
func ParseTexCarpetPreset(raw string) (TexCarpetPreset, error) {
	p := TexCarpetPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCarpetCrimsonGold, TexCarpetOverlookOrange, TexCarpetRoyalNavy,
		TexCarpetTatamiStraw, TexCarpetEmeraldVelvet, TexCarpetCharcoalOffice:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex carpet preset %q (want %s)", raw, strings.Join(ListTexCarpetPresets(), ", "))
	}
}

// TexCarpetOptions configures GenerateTexCarpet and GenerateTexCarpetFile.
type TexCarpetOptions struct {
	Width     int
	Height    int
	Pattern   TexCarpetPattern
	Preset    TexCarpetPreset
	Scale     int
	Pile      float64
	Wear      float64
	HeightMap bool
	Seed      int64
}

// DefaultTexCarpetOptions returns TexCarpetOptions populated with defaults.
func DefaultTexCarpetOptions() TexCarpetOptions {
	return TexCarpetOptions{
		Width:     DefaultTexCarpetWidth,
		Height:    DefaultTexCarpetHeight,
		Pattern:   DefaultTexCarpetPattern,
		Preset:    DefaultTexCarpetPreset,
		Scale:     DefaultTexCarpetScale,
		Pile:      DefaultTexCarpetPile,
		Wear:      DefaultTexCarpetWear,
		HeightMap: false,
		Seed:      DefaultTexCarpetSeed,
	}
}

// TexCarpetReport summarizes a generated seamless procedural carpet texture.
type TexCarpetReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrpPalette struct {
	field     [3]float64
	primary   [3]float64
	secondary [3]float64
	accent    [3]float64
	dark      [3]float64
	wearTint  [3]float64
}

type tcrpParams struct {
	width     int
	height    int
	pattern   TexCarpetPattern
	preset    TexCarpetPreset
	scale     int
	pile      float64
	wear      float64
	heightMap bool
	seed      int64
	palette   tcrpPalette
}

type tcrpSample struct {
	rgb    [3]float64
	height float64
}

// GenerateTexCarpet synthesizes a strictly 2D-periodic seamless carpet, rug, or
// tatami mat PBR albedo texture or grayscale pile-height map.
func GenerateTexCarpet(opts TexCarpetOptions) (*image.NRGBA, TexCarpetReport, error) {
	p, err := tcrpResolveParams(opts)
	if err != nil {
		return nil, TexCarpetReport{}, err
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
			s := tcrpEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := tcrpQuantizeU8(s.height)
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = tcrpQuantizeU8(s.rgb[0])
				g8 = tcrpQuantizeU8(s.rgb[1])
				b8 = tcrpQuantizeU8(s.rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	totalPx := float64(p.width * p.height)
	hDiff, vDiff := tcrpSeamMAE(img)

	report := TexCarpetReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tcrpCarpetRound6(lumaSum / totalPx),
		SeamlessEdgeDiff: tcrpCarpetRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexCarpetFile synthesizes a seamless carpet texture and writes it atomically as PNG.
func GenerateTexCarpetFile(outPath string, opts TexCarpetOptions) (TexCarpetReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCarpetReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexCarpet(opts)
	if err != nil {
		return TexCarpetReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCarpetReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCarpetReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcrpResolveParams(opts TexCarpetOptions) (tcrpParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexCarpetWidth
	}
	if w < MinTexCarpetDim || w > MaxTexCarpetDim {
		return tcrpParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCarpetDim, MaxTexCarpetDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCarpetHeight
	}
	if h < MinTexCarpetDim || h > MaxTexCarpetDim {
		return tcrpParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCarpetDim, MaxTexCarpetDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexCarpetPattern
	}
	pattern, err := ParseTexCarpetPattern(string(pattern))
	if err != nil {
		return tcrpParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexCarpetPreset
	}
	preset, err = ParseTexCarpetPreset(string(preset))
	if err != nil {
		return tcrpParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCarpetScale
	}
	if scale < MinTexCarpetScale || scale > MaxTexCarpetScale {
		return tcrpParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexCarpetScale, MaxTexCarpetScale, scale)
	}

	pile := opts.Pile
	if math.IsNaN(pile) || math.IsInf(pile, 0) || pile < MinTexCarpetPile || pile > MaxTexCarpetPile {
		return tcrpParams{}, fmt.Errorf("media: pile must be between %g and %g, got %v", MinTexCarpetPile, MaxTexCarpetPile, pile)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexCarpetWear || wear > MaxTexCarpetWear {
		return tcrpParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexCarpetWear, MaxTexCarpetWear, wear)
	}

	return tcrpParams{
		width:     w,
		height:    h,
		pattern:   pattern,
		preset:    preset,
		scale:     scale,
		pile:      pile,
		wear:      wear,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
		palette:   tcrpPresetPalette(preset),
	}, nil
}

func tcrpPresetPalette(preset TexCarpetPreset) tcrpPalette {
	switch preset {
	case TexCarpetOverlookOrange:
		return tcrpPalette{
			field:     tcrpMustHexRGB("#c85216"),
			primary:   tcrpMustHexRGB("#4a1c10"),
			secondary: tcrpMustHexRGB("#8f1f14"),
			accent:    tcrpMustHexRGB("#df8b2c"),
			dark:      tcrpMustHexRGB("#230f0a"),
			wearTint:  tcrpMustHexRGB("#b57952"),
		}
	case TexCarpetRoyalNavy:
		return tcrpPalette{
			field:     tcrpMustHexRGB("#162647"),
			primary:   tcrpMustHexRGB("#274173"),
			secondary: tcrpMustHexRGB("#c5a14e"),
			accent:    tcrpMustHexRGB("#d8d5c8"),
			dark:      tcrpMustHexRGB("#0b1224"),
			wearTint:  tcrpMustHexRGB("#4c5b75"),
		}
	case TexCarpetTatamiStraw:
		return tcrpPalette{
			field:     tcrpMustHexRGB("#b9ad6e"),
			primary:   tcrpMustHexRGB("#cbbd7d"),
			secondary: tcrpMustHexRGB("#96995a"),
			accent:    tcrpMustHexRGB("#d9cfa0"),
			dark:      tcrpMustHexRGB("#242c38"),
			wearTint:  tcrpMustHexRGB("#cfc89b"),
		}
	case TexCarpetEmeraldVelvet:
		return tcrpPalette{
			field:     tcrpMustHexRGB("#124835"),
			primary:   tcrpMustHexRGB("#1d654b"),
			secondary: tcrpMustHexRGB("#bfa054"),
			accent:    tcrpMustHexRGB("#7aa68d"),
			dark:      tcrpMustHexRGB("#08241a"),
			wearTint:  tcrpMustHexRGB("#4d6e5e"),
		}
	case TexCarpetCharcoalOffice:
		return tcrpPalette{
			field:     tcrpMustHexRGB("#32363c"),
			primary:   tcrpMustHexRGB("#464c54"),
			secondary: tcrpMustHexRGB("#5d6875"),
			accent:    tcrpMustHexRGB("#868f99"),
			dark:      tcrpMustHexRGB("#1c1f24"),
			wearTint:  tcrpMustHexRGB("#6c7076"),
		}
	default: // TexCarpetCrimsonGold
		return tcrpPalette{
			field:     tcrpMustHexRGB("#6f141b"),
			primary:   tcrpMustHexRGB("#9b1c26"),
			secondary: tcrpMustHexRGB("#c89b3c"),
			accent:    tcrpMustHexRGB("#e6d3a3"),
			dark:      tcrpMustHexRGB("#2a0b0e"),
			wearTint:  tcrpMustHexRGB("#8a5b50"),
		}
	}
}

func tcrpEval(p tcrpParams, u, v float64) tcrpSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	var s tcrpSample
	switch p.pattern {
	case TexCarpetPersian:
		s = tcrpEvalPersian(p, u, v)
	case TexCarpetTatami:
		s = tcrpEvalTatami(p, u, v)
	case TexCarpetShag:
		s = tcrpEvalShag(p, u, v)
	case TexCarpetRunner:
		s = tcrpEvalRunner(p, u, v)
	default:
		s = tcrpEvalHotel(p, u, v)
	}

	return tcrpApplyWear(p, u, v, s)
}

// tcrpEvalHotel synthesizes a retro interlocking hexagonal/diamond hotel-corridor carpet
// with tufted wool pile grain.
func tcrpEvalHotel(p tcrpParams, u, v float64) tcrpSample {
	sx := u * float64(p.scale)
	sy := v * float64(p.scale)
	fx := sx - math.Floor(sx)
	fy := sy - math.Floor(sy)

	// Staggered hexagonal lattice with 2 periodic centers per unit cell: (0.25, 0.25) and (0.75, 0.75).
	minD := 1e9
	bestDx := 0.0
	bestDy := 0.0
	centers := [2][2]float64{{0.25, 0.25}, {0.75, 0.75}}
	for _, c := range centers {
		dx := fx - c[0]
		if dx > 0.5 {
			dx -= 1.0
		} else if dx < -0.5 {
			dx += 1.0
		}
		dy := fy - c[1]
		if dy > 0.5 {
			dy -= 1.0
		} else if dy < -0.5 {
			dy += 1.0
		}
		// Hexagonal metric in cell space.
		adx := math.Abs(dx)
		ady := math.Abs(dy)
		d := math.Max(adx, 0.5*adx+0.8660254*ady)
		if d < minD {
			minD = d
			bestDx = adx
			bestDy = ady
		}
	}

	// Interlocking connecting corridors between neighboring hexes.
	diagDist := math.Abs(bestDx - bestDy)
	bridgeMask := (1.0 - tcrpSmoothstep(0.055, 0.085, diagDist)) * tcrpSmoothstep(0.24, 0.30, minD)

	// Concentric hexagonal bands: core diamond, inner accent ring, primary hex, dark outline.
	col := p.palette.field
	baseH := 0.52

	// Subtle outer shadow ring and connecting lattice bars.
	if bridgeMask > 0 {
		col = tcrpLerpRGB(col, p.palette.dark, bridgeMask*0.85)
		baseH = tcrpLerp(baseH, 0.44, bridgeMask)
	}

	// Outer dark frame of each hexagon.
	outerOutline := (1.0 - tcrpSmoothstep(0.32, 0.355, minD)) * tcrpSmoothstep(0.26, 0.295, minD)
	col = tcrpLerpRGB(col, p.palette.dark, outerOutline)
	baseH = tcrpLerp(baseH, 0.45, outerOutline)

	// Bold geometric primary hex ring.
	hexRing := (1.0 - tcrpSmoothstep(0.265, 0.29, minD)) * tcrpSmoothstep(0.165, 0.19, minD)
	col = tcrpLerpRGB(col, p.palette.primary, hexRing)
	baseH = tcrpLerp(baseH, 0.64, hexRing)

	// Inner dark contour separating primary ring and inner diamond.
	innerOutline := (1.0 - tcrpSmoothstep(0.165, 0.19, minD)) * tcrpSmoothstep(0.13, 0.155, minD)
	col = tcrpLerpRGB(col, p.palette.dark, innerOutline)
	baseH = tcrpLerp(baseH, 0.46, innerOutline)

	// Inner diamond core in secondary color.
	diamondD := bestDx + bestDy
	innerDiamond := 1.0 - tcrpSmoothstep(0.155, 0.185, diamondD)
	col = tcrpLerpRGB(col, p.palette.secondary, innerDiamond)
	baseH = tcrpLerp(baseH, 0.68, innerDiamond)

	// Central accent jewel.
	centerDot := 1.0 - tcrpSmoothstep(0.055, 0.08, diamondD)
	col = tcrpLerpRGB(col, p.palette.accent, centerDot)
	baseH = tcrpLerp(baseH, 0.74, centerDot)

	return tcrpApplyTuftedPile(p, u, v, col, baseH, 0.75)
}

// tcrpEvalPersian synthesizes an ornate symmetric medallion and diamond-lattice woven
// oriental rug pattern with fine knotted warp/weft texture.
func tcrpEvalPersian(p tcrpParams, u, v float64) tcrpSample {
	sx := u * float64(p.scale)
	sy := v * float64(p.scale)
	lx := sx - math.Floor(sx)
	ly := sy - math.Floor(sy)

	// Mirror to [0, 1] quadrant around cell center for guaranteed periodicity and 4-way symmetry.
	ax := math.Abs(lx-0.5) * 2.0
	ay := math.Abs(ly-0.5) * 2.0

	col := p.palette.field
	baseH := 0.50

	// Fine background diamond-trellis lattice in the field.
	trellisWave := math.Abs(math.Sin(math.Pi*(ax+ay)*3.0)) * math.Abs(math.Sin(math.Pi*(ax-ay)*3.0))
	trellisMask := 1.0 - tcrpSmoothstep(0.0, 0.16, trellisWave)
	col = tcrpLerpRGB(col, p.palette.primary, trellisMask*0.42)
	baseH += trellisMask * 0.04

	// Central lobed floral medallion.
	r := math.Hypot(ax, ay)
	ang := math.Atan2(ay, ax)
	lobe8 := 0.055 * math.Cos(8.0*ang)
	lobe16 := 0.022 * math.Cos(16.0*ang)
	rLobed := r - lobe8 - lobe16

	medOuter := 1.0 - tcrpSmoothstep(0.56, 0.59, rLobed)
	medOutline := (1.0 - tcrpSmoothstep(0.54, 0.58, rLobed)) * tcrpSmoothstep(0.49, 0.52, rLobed)
	medGoldRing := (1.0 - tcrpSmoothstep(0.49, 0.52, rLobed)) * tcrpSmoothstep(0.37, 0.40, rLobed)
	medInner := 1.0 - tcrpSmoothstep(0.37, 0.40, rLobed)
	medStar := 1.0 - tcrpSmoothstep(0.17, 0.21, r-0.055*math.Cos(8.0*ang+math.Pi/8.0))

	col = tcrpLerpRGB(col, p.palette.primary, medOuter)
	col = tcrpLerpRGB(col, p.palette.dark, medOutline)
	col = tcrpLerpRGB(col, p.palette.secondary, medGoldRing)
	col = tcrpLerpRGB(col, p.palette.primary, medInner)
	col = tcrpLerpRGB(col, p.palette.accent, medStar)
	baseH += medOuter*0.08 + medGoldRing*0.06 + medStar*0.08

	// Corner spandrels (forming a secondary medallion across tile corners).
	rc := math.Hypot(1.0-ax, 1.0-ay)
	angC := math.Atan2(1.0-ay, 1.0-ax)
	rcLobed := rc - 0.04*math.Cos(8.0*angC)
	spandrel := 1.0 - tcrpSmoothstep(0.34, 0.37, rcLobed)
	spandrelTrim := (1.0 - tcrpSmoothstep(0.32, 0.36, rcLobed)) * tcrpSmoothstep(0.26, 0.29, rcLobed)
	col = tcrpLerpRGB(col, p.palette.secondary, spandrel*0.85)
	col = tcrpLerpRGB(col, p.palette.dark, spandrelTrim)
	baseH += spandrel * 0.06

	// Ornate geometric frame border near cell edges.
	edgeMax := math.Max(ax, ay)
	borderBand := tcrpSmoothstep(0.81, 0.83, edgeMax) * (1.0 - tcrpSmoothstep(0.95, 0.97, edgeMax))
	guardLine := (tcrpSmoothstep(0.79, 0.81, edgeMax) * (1.0 - tcrpSmoothstep(0.82, 0.84, edgeMax))) +
		(tcrpSmoothstep(0.94, 0.96, edgeMax) * (1.0 - tcrpSmoothstep(0.97, 0.99, edgeMax)))
	along := ax
	if ax > ay {
		along = ay
	}
	vine := 0.5 + 0.5*math.Cos(2.0*math.Pi*along*6.0)
	borderCol := tcrpLerpRGB(p.palette.dark, p.palette.secondary, tcrpSmoothstep(0.35, 0.72, vine))
	col = tcrpLerpRGB(col, borderCol, borderBand*0.92)
	col = tcrpLerpRGB(col, p.palette.accent, tcrpClamp01(guardLine)*0.75)
	baseH += borderBand * 0.05

	// Fine knotted warp/weft rug structure (integer periodic frequency).
	knotFreq := tcrpClampInt(p.scale*24, 24, 256)
	warpWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*float64(knotFreq))
	weftWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(knotFreq))
	knotRidge := (warpWave*0.55 + weftWave*0.45 - 0.5) * (0.12 + 0.26*p.pile)

	col = tcrpAddRGB(col, knotRidge*0.24)
	baseH = tcrpClamp01(baseH + knotRidge*0.35)

	return tcrpApplyTuftedPile(p, u, v, col, baseH, 0.55)
}

// tcrpEvalTatami synthesizes traditional woven rush-straw tatami mat panels with dark
// brocade cloth border trim (heri).
func tcrpEvalTatami(p tcrpParams, u, v float64) tcrpSample {
	cols := p.scale
	rows := p.scale * 2 // Always even so half-cell staggered rows wrap seamlessly.

	gy := v * float64(rows)
	rowIdx := tcrpMod(int(math.Floor(gy)), rows)
	ly := gy - math.Floor(gy)

	rowShift := 0.0
	if rowIdx&1 == 1 {
		rowShift = 0.5
	}
	gx := u*float64(cols) + rowShift
	colIdx := tcrpMod(int(math.Floor(gx)), cols)
	lx := gx - math.Floor(gx)

	// Per-mat subtle tone variation so neighboring tatami panels read distinctly.
	matTone := (tcrpHash2F(colIdx, rowIdx, p.seed+101) - 0.5) * 0.08

	// Recessed seam at mat panel boundaries.
	dEdgeX := math.Min(lx, 1.0-lx)
	dEdgeY := math.Min(ly, 1.0-ly)
	seamX := 1.0 - tcrpSmoothstep(0.0, 0.014, dEdgeX)
	seamY := 1.0 - tcrpSmoothstep(0.0, 0.022, dEdgeY)
	seam := math.Max(seamX, seamY)

	// Dark woven brocade border (heri) along top and bottom long edges of each panel.
	heriWidth := 0.115
	heriMask := 1.0 - tcrpSmoothstep(heriWidth-0.012, heriWidth+0.012, dEdgeY)

	// Rush-straw reeds running along the panel's long horizontal axis (ribbed across ly).
	reedFreq := tcrpClampInt(rows*14, 28, 256)
	reedPhase := v * float64(reedFreq)
	reedIdx := tcrpMod(int(math.Floor(reedPhase)), reedFreq)
	reedFrac := reedPhase - math.Floor(reedPhase)
	reedProfile := math.Sin(math.Pi * reedFrac)

	// Per-reed straw tint variation and periodic cross-stitch binding threads (tate-ito).
	reedVar := (tcrpHash2F(reedIdx, rowIdx, p.seed+313) - 0.5) * (0.08 + 0.14*p.pile)
	stitchFreq := tcrpClampInt(cols*18, 18, 256)
	stitchWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*u*float64(stitchFreq))
	stitchDip := tcrpSmoothstep(0.84, 0.98, stitchWave)

	strawBase := tcrpLerpRGB(p.palette.secondary, p.palette.field, 0.55+0.45*reedProfile)
	strawBase = tcrpLerpRGB(strawBase, p.palette.primary, 0.25*tcrpPeriodicNoise(u, v, tcrpClampInt(cols*6, 8, 128), tcrpClampInt(rows*4, 8, 128), p.seed+521))
	strawCol := tcrpAddRGB(strawBase, matTone+reedVar-stitchDip*0.05)
	strawH := 0.44 + 0.34*reedProfile - stitchDip*0.09

	// Heri cloth brocade: dark fabric with subtle woven geometric diamond thread.
	brocadeU := u * float64(tcrpClampInt(cols*16, 16, 256))
	brocadeV := v * float64(tcrpClampInt(rows*8, 16, 256))
	bDiamond := math.Abs((brocadeU-math.Floor(brocadeU))-0.5) + math.Abs((brocadeV-math.Floor(brocadeV))-0.5)
	brocadeMotif := 1.0 - tcrpSmoothstep(0.18, 0.26, math.Abs(bDiamond-0.32))
	heriCol := tcrpLerpRGB(p.palette.dark, p.palette.accent, brocadeMotif*0.26)
	heriH := 0.56 + brocadeMotif*0.05

	col := tcrpLerpRGB(strawCol, heriCol, heriMask)
	h := tcrpLerp(strawH, heriH, heriMask)

	// Apply crisp recessed seam shadow between tatami mats.
	col = tcrpLerpRGB(col, tcrpScaleRGB(p.palette.dark, 0.45), seam*0.88)
	h = tcrpLerp(h, 0.08, seam)

	// Fine woven fiber grain controlled by pile.
	if p.pile > 0 {
		grainFreq := tcrpClampInt(cols*32, 32, 256)
		grain := (tcrpPeriodicNoise(u, v, grainFreq, grainFreq, p.seed+809) - 0.5) * p.pile
		col = tcrpAddRGB(col, grain*0.12)
		h = tcrpClamp01(h + grain*0.14)
	}

	return tcrpSample{rgb: tcrpClampRGB(col), height: tcrpClamp01(h)}
}

// tcrpEvalShag synthesizes a dense plush tufted cut-pile residential carpet with soft
// directional vacuum/footstep nap mottling.
func tcrpEvalShag(p tcrpParams, u, v float64) tcrpSample {
	// Soft low-frequency directional nap mottling (vacuum/footstep brushed sheen).
	napFreq := tcrpClampInt(p.scale, 1, 32)
	napA := tcrpPeriodicFBM(u, v, napFreq, napFreq, 3, p.seed+131)
	napB := tcrpPeriodicFBM(u, v, napFreq*2, napFreq, 2, p.seed+439)
	nap := 0.65*napA + 0.35*napB // [-1, 1]

	// Multi-scale dense cut-pile yarn tuft clusters.
	tuftFreq1 := tcrpClampInt(p.scale*12, 16, 192)
	tuftFreq2 := tcrpClampInt(p.scale*24, 32, 256)
	tuftFreq3 := tcrpClampInt(p.scale*40, 48, 320)

	t1 := tcrpPeriodicNoise(u, v, tuftFreq1, tuftFreq1, p.seed+1009)
	t2 := tcrpPeriodicNoise(u, v, tuftFreq2, tuftFreq2, p.seed+2027)
	t3 := tcrpPeriodicNoise(u, v, tuftFreq3, tuftFreq3, p.seed+3067)

	// Clumped tuft tips rise sharply; roots fall into shadowed crevices.
	tuftCluster := 0.50*t1 + 0.32*t2 + 0.18*t3
	tuftTip := tcrpSmoothstep(0.28, 0.82, tuftCluster)

	pileAmp := 0.25 + 0.75*p.pile
	h := 0.24 + 0.62*tuftTip*pileAmp + 0.08*nap

	// Blend deep tuft root -> main plush field -> nap-brushed highlight.
	col := tcrpLerpRGB(p.palette.dark, p.palette.field, 0.35+0.65*tuftTip)
	col = tcrpLerpRGB(col, p.palette.primary, tcrpClamp01(0.45+0.45*nap)*0.55)
	sheen := tcrpSmoothstep(0.15, 0.85, nap*0.5+0.5) * tuftTip * (0.18 + 0.25*p.pile)
	col = tcrpLerpRGB(col, p.palette.accent, sheen)

	// Fine stray yarn micro-stipple.
	if p.pile > 0 {
		micro := (t3 - 0.5) * 0.22 * p.pile
		col = tcrpAddRGB(col, micro)
		h += micro * 0.45
	}

	return tcrpSample{rgb: tcrpClampRGB(col), height: tcrpClamp01(h)}
}

// tcrpEvalRunner synthesizes a striped ceremonial palace/theater corridor runner with
// ornate gold side borders.
func tcrpEvalRunner(p tcrpParams, u, v float64) tcrpSample {
	sx := u * float64(p.scale)
	lx := sx - math.Floor(sx)
	// Fold across each runner bay so left and right borders are mirror-symmetric.
	ax := math.Abs(lx-0.5) * 2.0 // 0 at runner center, 1 at outer edge

	col := p.palette.field
	baseH := 0.54

	// Subtle plush longitudinal stripes in the central ceremonial field.
	stripeWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*ax*6.0)
	col = tcrpLerpRGB(col, p.palette.primary, stripeWave*0.35)
	baseH += stripeWave * 0.03

	// Repeating small central rosette/diamond medallions running along the corridor length.
	vy := v * float64(p.scale*2)
	ly := vy - math.Floor(vy)
	ay := math.Abs(ly-0.5) * 2.0
	rosetteD := math.Abs(ax)*1.6 + math.Abs(ay)*0.95
	rosette := 1.0 - tcrpSmoothstep(0.24, 0.30, rosetteD)
	rosetteCore := 1.0 - tcrpSmoothstep(0.10, 0.15, rosetteD)
	col = tcrpLerpRGB(col, p.palette.secondary, rosette*0.75)
	col = tcrpLerpRGB(col, p.palette.accent, rosetteCore*0.85)
	baseH += rosette*0.06 + rosetteCore*0.04

	// Inner dark guard pinstripe.
	innerStripe := tcrpSmoothstep(0.62, 0.64, ax) * (1.0 - tcrpSmoothstep(0.67, 0.69, ax))
	col = tcrpLerpRGB(col, p.palette.dark, innerStripe*0.92)
	baseH = tcrpLerp(baseH, 0.48, innerStripe)

	// Ornate gold side border band with repeating geometric fretwork along v.
	borderBand := tcrpSmoothstep(0.68, 0.70, ax) * (1.0 - tcrpSmoothstep(0.89, 0.91, ax))
	if borderBand > 0 {
		bx := tcrpClamp01((ax - 0.69) / 0.21) // [0, 1] across border width
		by := v * float64(p.scale*4)
		byFrac := by - math.Floor(by)
		byFold := math.Abs(byFrac-0.5) * 2.0
		bxFold := math.Abs(bx-0.5) * 2.0

		fretD := math.Abs(bxFold + byFold - 0.72)
		fretMotif := 1.0 - tcrpSmoothstep(0.11, 0.18, fretD)
		innerDot := 1.0 - tcrpSmoothstep(0.20, 0.28, math.Hypot(bxFold, byFold))
		motif := math.Max(fretMotif, innerDot)

		borderCol := tcrpLerpRGB(p.palette.dark, p.palette.secondary, 0.28+0.72*motif)
		borderCol = tcrpLerpRGB(borderCol, p.palette.accent, innerDot*0.55)
		col = tcrpLerpRGB(col, borderCol, borderBand)
		baseH = tcrpLerp(baseH, 0.60+0.12*motif, borderBand)
	}

	// Outer dark edge piping.
	outerPiping := tcrpSmoothstep(0.90, 0.92, ax)
	col = tcrpLerpRGB(col, p.palette.dark, outerPiping*0.92)
	baseH = tcrpLerp(baseH, 0.42, outerPiping)

	return tcrpApplyTuftedPile(p, u, v, col, baseH, 0.68)
}

// tcrpApplyTuftedPile overlays high-frequency strictly periodic wool pile grain and micro-relief.
func tcrpApplyTuftedPile(p tcrpParams, u, v float64, col [3]float64, baseH, strength float64) tcrpSample {
	if p.pile <= 0 {
		return tcrpSample{rgb: tcrpClampRGB(col), height: tcrpClamp01(baseH)}
	}
	f1 := tcrpClampInt(p.scale*16, 32, 256)
	f2 := tcrpClampInt(p.scale*32, 64, 384)
	n1 := tcrpPeriodicNoise(u, v, f1, f1, p.seed+617)
	n2 := tcrpPeriodicNoise(u, v, f2, f2, p.seed+1489)
	tuft := (0.58*n1 + 0.42*n2 - 0.5) * p.pile * strength

	// Subtle directional yarn sheen across the carpet.
	napFreq := tcrpClampInt(p.scale*2, 2, 32)
	nap := tcrpPeriodicFBM(u, v, napFreq, napFreq, 2, p.seed+2111) * 0.08 * p.pile

	outCol := tcrpAddRGB(col, tuft*0.36+nap)
	outH := tcrpClamp01(baseH + tuft*0.48 + nap*0.35)
	return tcrpSample{rgb: tcrpClampRGB(outCol), height: outH}
}

// tcrpApplyWear adds periodic traffic-path fading, mottling, and crushed-pile flattening.
func tcrpApplyWear(p tcrpParams, u, v float64, s tcrpSample) tcrpSample {
	if p.wear <= 0 {
		return s
	}
	wearFreq := tcrpClampInt(p.scale, 1, 16)
	mottle := 0.5 + 0.5*tcrpPeriodicFBM(u, v, wearFreq, wearFreq, 3, p.seed+4099)
	fineScuff := tcrpPeriodicNoise(u, v, tcrpClampInt(wearFreq*4, 8, 128), tcrpClampInt(wearFreq*4, 8, 128), p.seed+5237)

	// Center traffic bias for corridor runners and hotel carpets.
	pathBias := 0.0
	if p.pattern == TexCarpetRunner || p.pattern == TexCarpetHotel {
		sx := u * float64(p.scale)
		ax := math.Abs((sx-math.Floor(sx))-0.5) * 2.0
		pathBias = (1.0 - tcrpSmoothstep(0.0, 0.72, ax)) * 0.35
	}

	wearFac := tcrpClamp01((0.65*mottle + 0.35*fineScuff + pathBias) * p.wear)
	// Fade slightly toward worn tint and desaturate mildly.
	luma := 0.2126*s.rgb[0] + 0.7152*s.rgb[1] + 0.0722*s.rgb[2]
	desat := [3]float64{luma, luma, luma}
	faded := tcrpLerpRGB(s.rgb, desat, wearFac*0.32)
	faded = tcrpLerpRGB(faded, p.palette.wearTint, wearFac*0.42)

	// Crush pile relief toward a flatter worn plane.
	crushedH := tcrpLerp(s.height, 0.36, wearFac*0.55)
	return tcrpSample{rgb: tcrpClampRGB(faded), height: tcrpClamp01(crushedH)}
}

func tcrpSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		row := y * img.Stride
		oL := row
		oR := row + (w-1)*4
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

func tcrpPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := tcrpPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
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

func tcrpPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tcrpMod(ix0, freqX)
	x1 := tcrpMod(ix0+1, freqX)
	y0 := tcrpMod(iy0, freqY)
	y1 := tcrpMod(iy0+1, freqY)

	v00 := tcrpHash2F(x0, y0, seed)
	v10 := tcrpHash2F(x1, y0, seed)
	v01 := tcrpHash2F(x0, y1, seed)
	v11 := tcrpHash2F(x1, y1, seed)

	nx0 := tcrpLerp(v00, v10, sx)
	nx1 := tcrpLerp(v01, v11, sx)
	return tcrpLerp(nx0, nx1, sy)
}

func tcrpHash2F(x, y int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrpMustHexRGB(s string) [3]float64 {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		panic(err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}
}

func tcrpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrpMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcrpClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrpLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcrpScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tcrpAddRGB(c [3]float64, d float64) [3]float64 {
	return [3]float64{c[0] + d, c[1] + d, c[2] + d}
}

func tcrpClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tcrpClamp01(c[0]), tcrpClamp01(c[1]), tcrpClamp01(c[2])}
}

func tcrpQuantizeU8(v float64) uint8 {
	q := math.Round(tcrpClamp01(v) * 255.0)
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tcrpCarpetRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
