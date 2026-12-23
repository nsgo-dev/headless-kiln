package mediatexheight2normal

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

// TexGoldMode names a procedural precious-metal and forged-steel synthesis mode.
type TexGoldMode string

const (
	TexGoldHammered TexGoldMode = "hammered"
	TexGoldFiligree TexGoldMode = "filigree"
	TexGoldCoins    TexGoldMode = "coins"
	TexGoldDamascus TexGoldMode = "damascus"
)

// TexGoldPreset names a built-in precious-metal and forged-alloy color palette.
type TexGoldPreset string

const (
	TexGoldPresetRoyalGold      TexGoldPreset = "royal-gold"
	TexGoldPresetAntiqueBronze  TexGoldPreset = "antique-bronze"
	TexGoldPresetRoseGold       TexGoldPreset = "rose-gold"
	TexGoldPresetSterlingSilver TexGoldPreset = "sterling-silver"
	TexGoldPresetDamascusSteel  TexGoldPreset = "damascus-steel"
	TexGoldPresetEldoradoJade   TexGoldPreset = "eldorado-jade"
)

const (
	DefaultTexGoldWidth   = 512
	DefaultTexGoldHeight  = 512
	MinTexGoldDim         = 32
	MaxTexGoldDim         = 4096
	DefaultTexGoldMode    = TexGoldHammered
	DefaultTexGoldPreset  = TexGoldPresetRoyalGold
	DefaultTexGoldScale   = 8
	MinTexGoldScale       = 2
	MaxTexGoldScale       = 32
	DefaultTexGoldTarnish = 0.2
	MinTexGoldTarnish     = 0.0
	MaxTexGoldTarnish     = 1.0
	DefaultTexGoldSeed    = int64(1)
)

const tgldTwoPi = 2.0 * math.Pi

// ListTexGoldModes returns all supported texgold mode names in canonical order.
func ListTexGoldModes() []string {
	return []string{
		string(TexGoldHammered),
		string(TexGoldFiligree),
		string(TexGoldCoins),
		string(TexGoldDamascus),
	}
}

// ParseTexGoldMode validates and normalizes a texgold mode name.
func ParseTexGoldMode(raw string) (TexGoldMode, error) {
	m := TexGoldMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGoldHammered, TexGoldFiligree, TexGoldCoins, TexGoldDamascus:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex gold mode %q (want %s)", raw, strings.Join(ListTexGoldModes(), ", "))
	}
}

// ListTexGoldPresets returns all supported texgold preset names in canonical order.
func ListTexGoldPresets() []string {
	return []string{
		string(TexGoldPresetRoyalGold),
		string(TexGoldPresetAntiqueBronze),
		string(TexGoldPresetRoseGold),
		string(TexGoldPresetSterlingSilver),
		string(TexGoldPresetDamascusSteel),
		string(TexGoldPresetEldoradoJade),
	}
}

// ParseTexGoldPreset validates and normalizes a texgold preset name.
func ParseTexGoldPreset(raw string) (TexGoldPreset, error) {
	p := TexGoldPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexGoldPresetRoyalGold, TexGoldPresetAntiqueBronze, TexGoldPresetRoseGold,
		TexGoldPresetSterlingSilver, TexGoldPresetDamascusSteel, TexGoldPresetEldoradoJade:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex gold preset %q (want %s)", raw, strings.Join(ListTexGoldPresets(), ", "))
	}
}

// TexGoldOptions configures GenerateTexGold and GenerateTexGoldFile.
type TexGoldOptions struct {
	Width     int
	Height    int
	Mode      TexGoldMode
	Preset    TexGoldPreset
	Scale     int
	Tarnish   float64
	HeightMap bool
	Seed      int64
}

// DefaultTexGoldOptions returns TexGoldOptions populated with defaults.
func DefaultTexGoldOptions() TexGoldOptions {
	return TexGoldOptions{
		Width:     DefaultTexGoldWidth,
		Height:    DefaultTexGoldHeight,
		Mode:      DefaultTexGoldMode,
		Preset:    DefaultTexGoldPreset,
		Scale:     DefaultTexGoldScale,
		Tarnish:   DefaultTexGoldTarnish,
		HeightMap: false,
		Seed:      DefaultTexGoldSeed,
	}
}

// TexGoldReport summarizes a generated seamless procedural gold/forged-metal texture.
type TexGoldReport struct {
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

type tgldPalette struct {
	base      [3]float64
	highlight [3]float64
	specular  [3]float64
	shadow    [3]float64
	tarnish   [3]float64
	accent    [3]float64
}

type tgldParams struct {
	width     int
	height    int
	mode      TexGoldMode
	preset    TexGoldPreset
	palette   tgldPalette
	scale     int
	tarnish   float64
	heightMap bool
	seed      int64
}

type tgldSample struct {
	height     float64
	recess     float64
	specular   float64
	layerTint  float64
	microGrain float64
}

// GenerateTexGold synthesizes a strictly 2D-periodic seamless tileable ornate gold,
// hammered treasure metal, dragon coin hoard, or Damascus forged steel texture
// (or grayscale relief heightmap when HeightMap is true).
func GenerateTexGold(opts TexGoldOptions) (*image.NRGBA, TexGoldReport, error) {
	p, err := tgldResolveParams(opts)
	if err != nil {
		return nil, TexGoldReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	total := p.width * p.height
	heights := make([]float64, total)
	samples := make([]tgldSample, total)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tgldEvalSurface(p, u, v)
			samples[rowIdx+x] = s
			heights[rowIdx+x] = s.height
		}
	}

	// Directional key light from upper-left to accentuate rims, scrollwork, and coin bevels.
	const lightX = -0.7071067811865476
	const lightY = -0.7071067811865476
	gradScale := float64(p.width+p.height) * 0.04 / float64(p.scale)
	if gradScale < 1.8 {
		gradScale = 1.8
	}
	if gradScale > 10.0 {
		gradScale = 10.0
	}

	lumSum := 0.0
	for y := range p.height {
		ym := tgldMod(y-1, p.height)
		yp := tgldMod(y+1, p.height)
		rowIdx := y * p.width
		rowOff := y * img.Stride
		for x := range p.width {
			xm := tgldMod(x-1, p.width)
			xp := tgldMod(x+1, p.width)

			s := samples[rowIdx+x]
			o := rowOff + x*4

			if p.heightMap {
				g := tgldQuantizeU8(s.height)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
				continue
			}

			dhdx := (heights[rowIdx+xp] - heights[rowIdx+xm]) * 0.5 * gradScale
			dhdy := (heights[yp*p.width+x] - heights[ym*p.width+x]) * 0.5 * gradScale
			slopeLit := tgldClamp(dhdx*lightX+dhdy*lightY, -1.0, 1.0)
			slopeMag := math.Hypot(dhdx, dhdy)

			rgb := tgldShadePixel(p, s, slopeLit, slopeMag)
			r8 := tgldQuantizeU8(rgb[0])
			g8 := tgldQuantizeU8(rgb[1])
			b8 := tgldQuantizeU8(rgb[2])

			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumSum += luma
		}
	}

	hDiff, vDiff := tgldSeamMAE(img)
	edgeDiff := 0.5 * (hDiff + vDiff)

	report := TexGoldReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tgldRound6(lumSum / float64(total)),
		SeamlessEdgeDiff: tgldRound6(edgeDiff),
	}
	return img, report, nil
}

// GenerateTexGoldFile generates a procedural gold/forged-metal texture and writes it atomically as PNG.
func GenerateTexGoldFile(outPath string, opts TexGoldOptions) (TexGoldReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGoldReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexGold(opts)
	if err != nil {
		return TexGoldReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGoldReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexGoldReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tgldResolveParams(opts TexGoldOptions) (tgldParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexGoldWidth
	}
	if w < MinTexGoldDim || w > MaxTexGoldDim {
		return tgldParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGoldDim, MaxTexGoldDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGoldHeight
	}
	if h < MinTexGoldDim || h > MaxTexGoldDim {
		return tgldParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGoldDim, MaxTexGoldDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexGoldMode
	}
	mode, err := ParseTexGoldMode(string(mode))
	if err != nil {
		return tgldParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexGoldPreset
	}
	preset, err = ParseTexGoldPreset(string(preset))
	if err != nil {
		return tgldParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexGoldScale
	}
	if scale < MinTexGoldScale || scale > MaxTexGoldScale {
		return tgldParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexGoldScale, MaxTexGoldScale, scale)
	}

	tarnish := opts.Tarnish
	if math.IsNaN(tarnish) || math.IsInf(tarnish, 0) || tarnish < MinTexGoldTarnish || tarnish > MaxTexGoldTarnish {
		return tgldParams{}, fmt.Errorf("media: tarnish must be between %g and %g, got %v", MinTexGoldTarnish, MaxTexGoldTarnish, tarnish)
	}

	return tgldParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		palette:   tgldPresetPalette(preset),
		scale:     scale,
		tarnish:   tarnish,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
	}, nil
}

func tgldPresetPalette(preset TexGoldPreset) tgldPalette {
	var baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex string
	switch preset {
	case TexGoldPresetAntiqueBronze:
		baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex = "#9a6c3c", "#d6a468", "#f4d8a8", "#442b14", "#1d332a", "#7c5027"
	case TexGoldPresetRoseGold:
		baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex = "#c98374", "#f2bcb0", "#ffe7e0", "#63322a", "#2b1617", "#ae6658"
	case TexGoldPresetSterlingSilver:
		baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex = "#b8c1ca", "#e8eef5", "#ffffff", "#525b65", "#1c2026", "#939ea9"
	case TexGoldPresetDamascusSteel:
		baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex = "#74808e", "#cfd9e3", "#f1f6fb", "#232a33", "#11151b", "#45505e"
	case TexGoldPresetEldoradoJade:
		baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex = "#cfa438", "#fae07c", "#fff6cc", "#174b3d", "#0c2921", "#2c7b62"
	default: // TexGoldPresetRoyalGold
		baseHex, hiHex, specHex, shadowHex, tarnHex, accentHex = "#d4a63a", "#ffe388", "#fff7d0", "#6d4912", "#2a1c0b", "#b87f1e"
	}
	return tgldPalette{
		base:      tgldMustHexRGB(baseHex),
		highlight: tgldMustHexRGB(hiHex),
		specular:  tgldMustHexRGB(specHex),
		shadow:    tgldMustHexRGB(shadowHex),
		tarnish:   tgldMustHexRGB(tarnHex),
		accent:    tgldMustHexRGB(accentHex),
	}
}

func tgldEvalSurface(p tgldParams, u, v float64) tgldSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	switch p.mode {
	case TexGoldFiligree:
		return tgldEvalFiligree(p, u, v)
	case TexGoldCoins:
		return tgldEvalCoins(p, u, v)
	case TexGoldDamascus:
		return tgldEvalDamascus(p, u, v)
	default: // TexGoldHammered
		return tgldEvalHammered(p, u, v)
	}
}

// tgldEvalHammered synthesizes hand-forged dimpled hammered sheet metal using
// periodic scalloped Voronoi hammer dents with crisp bright specular rims.
func tgldEvalHammered(p tgldParams, u, v float64) tgldSample {
	primary := tgldPeriodicVoronoi(u, v, p.scale, p.seed+101)
	secondary := tgldPeriodicVoronoi(u, v, p.scale*2, p.seed+307)

	// Concave peen cup rising toward bright scalloped Voronoi ridges.
	cup := tgldSmoothstep(0.0, 0.62, primary.f1)
	rim := 1.0 - tgldSmoothstep(0.0, 0.17, primary.edge)
	fineCup := tgldSmoothstep(0.0, 0.58, secondary.f1)
	fineRim := 1.0 - tgldSmoothstep(0.0, 0.16, secondary.edge)

	cellDepth := (primary.cellID - 0.5) * 0.10
	micro := tgldPeriodicFBM(u, v, p.scale*2, p.scale*2, 3, p.seed+509)

	h := 0.16 + 0.50*cup + 0.24*rim + 0.06*fineCup + 0.04*fineRim + cellDepth + 0.025*micro
	h = tgldClamp01(h)

	recess := tgldClamp01((1.0-cup)*0.72 + (1.0-rim)*0.18 + (1.0-fineCup)*0.12)
	spec := tgldClamp01(0.72*rim + 0.20*fineRim + 0.18*cup)
	tint := (primary.cellID-0.5)*1.2 + 0.35*(secondary.cellID-0.5)

	return tgldSample{
		height:     h,
		recess:     recess,
		specular:   spec,
		layerTint:  tgldClamp(tint, -1.0, 1.0),
		microGrain: micro,
	}
}

// tgldEvalFiligree synthesizes ornate symmetric Baroque/royal scrollwork relief
// raised above dark recessed oxidized metal cavities.
func tgldEvalFiligree(p tgldParams, u, v float64) tgldSample {
	n := p.scale
	fx := u * float64(n)
	fy := v * float64(n)
	ixRaw := int(math.Floor(fx))
	iyRaw := int(math.Floor(fy))
	lx := fx - float64(ixRaw) - 0.5
	ly := fy - float64(iyRaw) - 0.5

	// Four-fold mirror symmetry ensures continuous scrollwork across all tile edges.
	ax := math.Abs(lx)
	ay := math.Abs(ly)

	// Subtle periodic warp keyed by seed so each seed shifts organic engraving hand-work
	// while preserving strict tile periodicity.
	warpFreq := tgldMaxInt(2, n)
	wx := tgldPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+613) * 0.012
	wy := tgldPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+701) * 0.012
	qx := tgldClamp(ax+wx, 0.0, 0.5)
	qy := tgldClamp(ay+wy, 0.0, 0.5)

	// 1. Central scalloped royal rosette medallion.
	rCenter := math.Hypot(qx, qy)
	angCenter := math.Atan2(qy, qx)
	rosetteR := 0.16 + 0.032*math.Cos(8.0*angCenter)
	dRosetteRing := math.Abs(rCenter - rosetteR)
	dRosetteBoss := math.Max(0.0, rCenter-0.068)

	// 2. Corner acanthus volute arches and inner curls.
	rCorner := math.Hypot(qx-0.5, qy-0.5)
	angCorner := math.Atan2(0.5-qy, 0.5-qx)
	archR := 0.30 + 0.022*math.Cos(6.0*angCorner)
	dCornerArch := math.Abs(rCorner - archR)
	dCornerCurl := math.Abs(math.Hypot(qx-0.33, qy-0.33) - 0.105)

	// 3. Edge-bridging scrollwork rings linking neighboring tiles seamlessly.
	dEdgeX := math.Abs(math.Hypot(qx-0.5, qy) - 0.155)
	dEdgeY := math.Abs(math.Hypot(qx, qy-0.5) - 0.155)

	// 4. Diagonal S-scroll tendrils connecting center rosette to corner volutes.
	dDiag := math.Abs((qx - qy) + 0.055*math.Sin(tgldTwoPi*(qx+qy)*1.5))
	diagMask := tgldSmoothstep(0.11, 0.18, rCenter) * (1.0 - tgldSmoothstep(0.36, 0.44, rCenter))
	dTendril := dDiag + (1.0-diagMask)*0.35

	// 5. Fine beaded outer frame line near tile edges.
	frameDist := math.Abs(math.Max(qx, qy) - 0.468)
	beadPhase := 0.5 + 0.5*math.Cos(tgldTwoPi*math.Min(qx, qy)*8.0)
	dFrame := frameDist + 0.010*(1.0-beadPhase)

	minD := dRosetteRing
	minD = math.Min(minD, dRosetteBoss*0.85)
	minD = math.Min(minD, dCornerArch)
	minD = math.Min(minD, dCornerCurl)
	minD = math.Min(minD, dEdgeX)
	minD = math.Min(minD, dEdgeY)
	minD = math.Min(minD, dTendril)
	minD = math.Min(minD, dFrame)

	// Raised beveled engraving profile.
	const barW = 0.044
	relief := 1.0 - tgldSmoothstep(barW*0.28, barW, minD)
	crest := 1.0 - tgldSmoothstep(0.0, barW*0.58, minD)
	bevel := math.Pow(relief, 0.65)

	// Fine stippled recessed background cavity texture.
	stipple := tgldPeriodicFBM(u, v, n*4, n*4, 3, p.seed+809)
	bgH := 0.10 + 0.05*(0.5+0.5*stipple)
	fgH := 0.62 + 0.30*bevel + 0.06*crest

	h := tgldClamp01(tgldLerp(bgH, fgH, relief))
	recess := tgldClamp01(1.0 - relief*0.95)
	spec := tgldClamp01(0.75*crest + 0.25*bevel)
	tint := 0.45*crest - 0.35*recess

	return tgldSample{
		height:     h,
		recess:     recess,
		specular:   spec,
		layerTint:  tgldClamp(tint, -1.0, 1.0),
		microGrain: stipple,
	}
}

// tgldEvalCoins synthesizes a strictly periodic overlapping hoard of stamped
// circular treasure coins with raised rims and central embossed rings.
func tgldEvalCoins(p tgldParams, u, v float64) tgldSample {
	n := p.scale
	gx := u * float64(n)
	gy := v * float64(n)
	baseIx := int(math.Floor(gx))
	baseIy := int(math.Floor(gy))

	bestZ := -1.0
	bestHeight := 0.07
	bestSpec := 0.0
	bestTint := -0.4
	bestRecess := 1.0
	shadowAO := 0.0

	const layers = 3
	for layer := range layers {
		lSeed := p.seed + int64(layer+1)*1009
		layerBase := 0.16 + float64(layer)*0.24

		for dy := -1; dy <= 1; dy++ {
			iy := baseIy + dy
			cyMod := tgldMod(iy, n)
			for dx := -1; dx <= 1; dx++ {
				ix := baseIx + dx
				cxMod := tgldMod(ix, n)

				// Deterministic per-coin center, radius, resting tilt, and stamp variant.
				jx := (tgldHash2F(cxMod, cyMod, lSeed+17) - 0.5) * 0.84
				jy := (tgldHash2F(cxMod, cyMod, lSeed+53) - 0.5) * 0.84
				cx := float64(ix) + 0.5 + jx
				cy := float64(iy) + 0.5 + jy

				radius := 0.35 + 0.10*tgldHash2F(cxMod, cyMod, lSeed+97)
				ddx := gx - cx
				ddy := gy - cy
				dist := math.Hypot(ddx, ddy)

				if dist > radius*1.16 {
					continue
				}

				// Soft contact shadow cast onto lower coins near the coin perimeter.
				if dist >= radius*0.98 {
					ao := 1.0 - tgldSmoothstep(radius*0.98, radius*1.16, dist)
					if ao > shadowAO {
						shadowAO = ao
					}
					continue
				}

				rn := dist / radius // normalized radius in [0, 0.95]
				ang := math.Atan2(ddy, ddx)

				// Coin resting tilt gives realistic overlapping depth sorting.
				tiltAng := tgldHash2F(cxMod, cyMod, lSeed+149) * tgldTwoPi
				tilt := (ddx*math.Cos(tiltAng) + ddy*math.Sin(tiltAng)) * 0.06
				zBias := tgldHash2F(cxMod, cyMod, lSeed+193) * 0.08
				coinZ := layerBase + zBias + tilt

				if coinZ <= bestZ {
					continue
				}

				// Outer chamfer, raised milled rim, inner recessed field, central embossed ring & emblem.
				outerEdge := 1.0 - tgldSmoothstep(0.84, 0.98, rn)
				rimBand := tgldSmoothstep(0.70, 0.80, rn) * outerEdge
				reeding := 0.5 + 0.5*math.Cos(ang*20.0)
				rimProfile := rimBand * (0.88 + 0.12*reeding)

				embossRing := tgldSmoothstep(0.36, 0.42, rn) * (1.0 - tgldSmoothstep(0.46, 0.52, rn))

				// Stamped central motif (royal star/crown/sunburst depending on coin hash).
				petals := 4.0 + math.Floor(tgldHash2F(cxMod, cyMod, lSeed+241)*4.0)*2.0
				emblemR := 0.24 + 0.06*math.Cos(ang*petals+tiltAng)
				emblem := 1.0 - tgldSmoothstep(emblemR-0.06, emblemR+0.03, rn)

				// Relief height inside the coin with smooth beveled outer shoulder.
				profile := 0.44 + 0.34*rimProfile + 0.24*embossRing + 0.22*emblem
				coinH := tgldClamp01((layerBase+0.12)*0.45 + profile*0.55 + tilt*0.5)
				coinH = tgldLerp(bestHeight, coinH, outerEdge)

				// Crevice grooves right inside the rim and around the embossed emblem collect tarnish.
				rimGroove := tgldSmoothstep(0.64, 0.72, rn) * (1.0 - tgldSmoothstep(0.72, 0.79, rn))
				emblemGroove := tgldSmoothstep(0.26, 0.34, rn) * (1.0 - tgldSmoothstep(0.34, 0.40, rn))
				coinRecess := tgldClamp01(0.14 + 0.55*rimGroove + 0.45*emblemGroove + (1.0-float64(layer)/float64(layers))*0.18)

				coinSpec := tgldClamp01(0.78*rimProfile + 0.55*embossRing + 0.45*emblem + 0.15)
				coinTint := (tgldHash2F(cxMod, cyMod, lSeed+311) - 0.5) * 1.1

				bestZ = coinZ
				bestHeight = coinH
				bestSpec = coinSpec
				bestTint = coinTint
				bestRecess = coinRecess
			}
		}
	}

	micro := tgldPeriodicFBM(u, v, n*4, n*4, 2, p.seed+907)
	// Apply subtle contact shadow to underlying coins.
	bestHeight = tgldClamp01(bestHeight*(1.0-0.28*shadowAO) + 0.015*micro)
	bestRecess = tgldClamp01(bestRecess + 0.45*shadowAO)

	return tgldSample{
		height:     bestHeight,
		recess:     bestRecess,
		specular:   tgldClamp01(bestSpec * (1.0 - 0.5*shadowAO)),
		layerTint:  tgldClamp(bestTint, -1.0, 1.0),
		microGrain: micro,
	}
}

// tgldEvalDamascus synthesizes folded wavy Damascus / Valyrian forged steel ripples
// using multi-stage strictly periodic domain-warped metallurgical strata.
func tgldEvalDamascus(p tgldParams, u, v float64) tgldSample {
	n := p.scale
	wf := tgldMaxInt(2, n/2)

	// Two-stage periodic domain warp for organic folded billet flow.
	wx := tgldPeriodicFBM(u, v, wf, wf, 4, p.seed+1103)
	wy := tgldPeriodicFBM(u, v, wf, wf, 4, p.seed+1201)

	u1 := u + 0.13*wx
	v1 := v + 0.13*wy
	u1 -= math.Floor(u1)
	v1 -= math.Floor(v1)
	w2 := tgldPeriodicFBM(u1, v1, n, n, 4, p.seed+1307)

	// Integer directional frequencies guarantee exact wrap across u=0/1 and v=0/1.
	freqU := tgldMaxInt(2, n/2)
	freqV := tgldMaxInt(1, n/4)
	basePhase := tgldTwoPi * (float64(freqU)*u + float64(freqV)*v)
	phase := basePhase + tgldTwoPi*(0.85*wx+1.15*w2)

	// High-contrast folded nickel-steel and acid-etched carbon-steel bands.
	primaryWave := 0.5 + 0.5*math.Sin(phase)
	sharpBand := tgldSmoothstep(0.14, 0.86, primaryWave)
	fineStrata := 0.5 + 0.5*math.Sin(phase*2.0+0.9*wy)
	etched := tgldClamp01(0.78*sharpBand + 0.22*fineStrata)

	micro := tgldPeriodicFBM(u, v, n*4, n*4, 3, p.seed+1409)
	h := tgldClamp01(0.18 + 0.72*etched + 0.04*micro)
	recess := tgldClamp01(1.0 - etched)
	spec := tgldClamp01(math.Pow(etched, 1.6) * 0.85)
	tint := etched*2.0 - 1.0

	return tgldSample{
		height:     h,
		recess:     recess,
		specular:   spec,
		layerTint:  tgldClamp(tint, -1.0, 1.0),
		microGrain: micro,
	}
}

func tgldShadePixel(p tgldParams, s tgldSample, slopeLit, slopeMag float64) [3]float64 {
	pal := p.palette

	// Base metallic tone modulated by forged layer/cell tint.
	var col [3]float64
	if s.layerTint >= 0 {
		col = tgldLerpRGB(pal.base, pal.highlight, s.layerTint*0.42)
	} else {
		col = tgldLerpRGB(pal.base, pal.accent, -s.layerTint*0.48)
	}

	// Height-driven ambient occlusion into recessed metal valleys.
	valleyMask := tgldClamp01(s.recess*0.78 + (1.0-s.height)*0.22)
	col = tgldLerpRGB(col, pal.shadow, valleyMask*0.72)

	// Directional slope shading and metallic rim specular sheen.
	litBoost := tgldClamp01(0.5 + 0.5*slopeLit)
	col = tgldLerpRGB(col, pal.highlight, litBoost*0.40*(1.0-valleyMask*0.5))

	// Crisp specular catchlight on raised rims, bevels, and hammered ridges.
	edgeGlint := tgldClamp01(slopeLit*0.65+0.35) * tgldClamp01(slopeMag*0.75)
	specMix := tgldClamp01(s.specular*0.42*litBoost + edgeGlint*0.36*(1.0-valleyMask*0.6))
	col = tgldLerpRGB(col, pal.specular, specMix)

	// Subtle micro-forged grain modulation.
	grainMod := 1.0 + s.microGrain*0.055
	col[0] *= grainMod
	col[1] *= grainMod
	col[2] *= grainMod

	// Antique oxidation / tarnish pooling inside engraved recesses and darkening aged metal.
	if p.tarnish > 0 {
		recessPool := tgldClamp01(p.tarnish * (0.25 + 0.95*s.recess))
		overallAge := p.tarnish * 0.22
		tarnMix := tgldClamp01(math.Max(recessPool, overallAge))
		col = tgldLerpRGB(col, pal.tarnish, tarnMix)
	}

	return [3]float64{
		tgldClamp01(col[0]),
		tgldClamp01(col[1]),
		tgldClamp01(col[2]),
	}
}

type tgldVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

func tgldPeriodicVoronoi(u, v float64, freq int, seed int64) tgldVoronoiSample {
	gx := u * float64(freq)
	gy := v * float64(freq)
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))

	f1 := 1e9
	f2 := 1e9
	cellID := 0.0

	for dy := -1; dy <= 1; dy++ {
		iy := iy0 + dy
		my := tgldMod(iy, freq)
		for dx := -1; dx <= 1; dx++ {
			ix := ix0 + dx
			mx := tgldMod(ix, freq)

			px := float64(ix) + 0.14 + 0.72*tgldHash2F(mx, my, seed+13)
			py := float64(iy) + 0.14 + 0.72*tgldHash2F(mx, my, seed+47)
			d := math.Hypot(gx-px, gy-py)
			if d < f1 {
				f2 = f1
				f1 = d
				cellID = tgldHash2F(mx, my, seed+89)
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tgldVoronoiSample{
		f1:     f1,
		f2:     f2,
		edge:   f2 - f1,
		cellID: cellID,
	}
}

func tgldPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := tgldPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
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

func tgldPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tgldMod(ix0, freqX)
	x1 := tgldMod(ix0+1, freqX)
	y0 := tgldMod(iy0, freqY)
	y1 := tgldMod(iy0+1, freqY)

	v00 := tgldHash2F(x0, y0, seed)
	v10 := tgldHash2F(x1, y0, seed)
	v01 := tgldHash2F(x0, y1, seed)
	v11 := tgldHash2F(x1, y1, seed)

	nx0 := tgldLerp(v00, v10, sx)
	nx1 := tgldLerp(v01, v11, sx)
	return tgldLerp(nx0, nx1, sy)
}

func tgldSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

func tgldHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tgldMustHexRGB(s string) [3]float64 {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, _ := strconv.ParseUint(raw, 16, 32)
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}
}

func tgldSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgldClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgldMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tgldMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tgldClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tgldClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tgldLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgldLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tgldQuantizeU8(v float64) uint8 {
	q := math.Round(tgldClamp01(v) * 255.0)
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tgldRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
