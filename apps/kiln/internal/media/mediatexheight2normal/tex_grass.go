package mediatexheight2normal

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexGrassMode names a procedural ground foliage or turf synthesis mode.
type TexGrassMode string

const (
	TexGrassMeadow TexGrassMode = "meadow"
	TexGrassMoss   TexGrassMode = "moss"
	TexGrassAutumn TexGrassMode = "autumn"
	TexGrassTurf   TexGrassMode = "turf"
)

// TexGrassPreset names a color palette preset for procedural ground foliage synthesis.
type TexGrassPreset string

const (
	TexGrassSpring     TexGrassPreset = "spring"
	TexGrassDrySavanna TexGrassPreset = "dry-savanna"
	TexGrassForestDeep TexGrassPreset = "forest-deep"
	TexGrassAutumnGold TexGrassPreset = "autumn-gold"
	TexGrassAlienTeal  TexGrassPreset = "alien-teal"
)

const (
	DefaultTexGrassMode    = TexGrassMeadow
	DefaultTexGrassPreset  = TexGrassSpring
	DefaultTexGrassWidth   = 512
	DefaultTexGrassHeight  = 512
	MinTexGrassDim         = 16
	MaxTexGrassDim         = 4096
	DefaultTexGrassDensity = 0.75
	MinTexGrassDensity     = 0.1
	MaxTexGrassDensity     = 1.0
	DefaultTexGrassScale   = 8
	MinTexGrassScale       = 2
	MaxTexGrassScale       = 32
	DefaultTexGrassFlowers = 0.0
	MinTexGrassFlowers     = 0.0
	MaxTexGrassFlowers     = 1.0
	DefaultTexGrassSeed    = int64(1)
)

const tgrsTwoPi = 2.0 * math.Pi

// ListTexGrassModes returns all supported texgrass mode names in canonical order.
func ListTexGrassModes() []string {
	return []string{
		string(TexGrassMeadow),
		string(TexGrassMoss),
		string(TexGrassAutumn),
		string(TexGrassTurf),
	}
}

// ParseTexGrassMode validates and normalizes a texgrass mode name.
func ParseTexGrassMode(raw string) (TexGrassMode, error) {
	m := TexGrassMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGrassMeadow, TexGrassMoss, TexGrassAutumn, TexGrassTurf:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex grass mode %q (want %s)", raw, strings.Join(ListTexGrassModes(), ", "))
	}
}

// ListTexGrassPresets returns all supported texgrass preset names in canonical order.
func ListTexGrassPresets() []string {
	return []string{
		string(TexGrassSpring),
		string(TexGrassDrySavanna),
		string(TexGrassForestDeep),
		string(TexGrassAutumnGold),
		string(TexGrassAlienTeal),
	}
}

// ParseTexGrassPreset validates and normalizes a texgrass preset name.
func ParseTexGrassPreset(raw string) (TexGrassPreset, error) {
	p := TexGrassPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexGrassSpring, TexGrassDrySavanna, TexGrassForestDeep, TexGrassAutumnGold, TexGrassAlienTeal:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex grass preset %q (want %s)", raw, strings.Join(ListTexGrassPresets(), ", "))
	}
}

// TexGrassOptions configures GenerateTexGrass and GenerateTexGrassFile.
// Zero-value fields use defaults.
type TexGrassOptions struct {
	Width     int
	Height    int
	Mode      TexGrassMode
	Preset    TexGrassPreset
	Density   float64
	Scale     int
	Flowers   float64
	HeightMap bool
	Seed      int64
}

// DefaultTexGrassOptions returns TexGrassOptions populated with defaults.
func DefaultTexGrassOptions() TexGrassOptions {
	return TexGrassOptions{
		Width:     DefaultTexGrassWidth,
		Height:    DefaultTexGrassHeight,
		Mode:      DefaultTexGrassMode,
		Preset:    DefaultTexGrassPreset,
		Density:   DefaultTexGrassDensity,
		Scale:     DefaultTexGrassScale,
		Flowers:   DefaultTexGrassFlowers,
		HeightMap: false,
		Seed:      DefaultTexGrassSeed,
	}
}

// TexGrassReport summarizes a generated seamless tileable ground foliage or turf texture.
type TexGrassReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Density          float64 `json:"density"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgrsPalette struct {
	soilDark  [3]float64
	soilLight [3]float64
	bladeDark [3]float64
	bladeMid  [3]float64
	bladeTip  [3]float64
	accentA   [3]float64
	accentB   [3]float64
	accentC   [3]float64
	flowerA   [3]float64
	flowerB   [3]float64
	flowerC   [3]float64
}

type tgrsParams struct {
	width     int
	height    int
	mode      TexGrassMode
	preset    TexGrassPreset
	density   float64
	scale     int
	flowers   float64
	heightMap bool
	seed      int64
	pal       tgrsPalette
}

type tgrsBlade struct {
	active bool
	ox     float64
	oy     float64
	cosA   float64
	sinA   float64
	length float64
	width  float64
	curve  float64
	tint   float64
	tipMix float64
}

type tgrsBladeLayer struct {
	nx       int
	ny       int
	perCell  int
	baseH    float64
	spanH    float64
	shadeMul float64
	blades   []tgrsBlade
}

type tgrsLeaf struct {
	active  bool
	ox      float64
	oy      float64
	cosA    float64
	sinA    float64
	length  float64
	width   float64
	lobeAmp float64
	colorT  float64
	shade   float64
}

type tgrsLeafLayer struct {
	nx      int
	ny      int
	perCell int
	baseH   float64
	spanH   float64
	leaves  []tgrsLeaf
}

type tgrsFlower struct {
	active bool
	ox     float64
	oy     float64
	radius float64
	phase  float64
	petals float64
	kind   int
}

type tgrsFlowerGrid struct {
	nx      int
	ny      int
	flowers []tgrsFlower
}

type tgrsVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

// GenerateTexGrass synthesizes a strictly 2D-periodic seamless tileable grass, moss, fallen leaves, or mowed turf texture.
func GenerateTexGrass(opts TexGrassOptions) (*image.NRGBA, TexGrassReport, error) {
	p, err := tgrsResolve(opts)
	if err != nil {
		return nil, TexGrassReport{}, err
	}

	var meadowLayers []tgrsBladeLayer
	var autumnLayers []tgrsLeafLayer
	var turfLayers []tgrsBladeLayer
	var flowerGrid *tgrsFlowerGrid

	switch p.mode {
	case TexGrassMeadow:
		meadowLayers = tgrsBuildMeadowLayers(p)
	case TexGrassAutumn:
		autumnLayers = tgrsBuildAutumnLayers(p)
	case TexGrassTurf:
		turfLayers = tgrsBuildTurfLayers(p)
	}
	if p.flowers > 0 {
		fg := tgrsBuildFlowerGrid(p)
		flowerGrid = &fg
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	pxScale := 1.0 / float64(min(p.width, p.height))

	lumSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var hVal float64

			switch p.mode {
			case TexGrassMoss:
				rgb, hVal = tgrsEvalMoss(u, v, p)
			case TexGrassAutumn:
				rgb, hVal = tgrsEvalAutumn(u, v, p, autumnLayers, pxScale)
			case TexGrassTurf:
				rgb, hVal = tgrsEvalTurf(u, v, p, turfLayers, pxScale)
			default: // TexGrassMeadow
				rgb, hVal = tgrsEvalMeadow(u, v, p, meadowLayers, pxScale)
			}

			if flowerGrid != nil {
				rgb, hVal = tgrsCompositeFlowers(u, v, p, flowerGrid, rgb, hVal, pxScale)
			}

			hVal = tgrsClamp01(hVal)
			o := rowOff + x*4
			if p.heightMap {
				g := tgrsQuantizeU8(hVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tgrsQuantizeU8(rgb[0])
				g := tgrsQuantizeU8(rgb[1])
				b := tgrsQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tgrsSeamMAE(img)
	report := TexGrassReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Density:          tgrsRound6(p.density),
		HeightMap:        p.heightMap,
		MeanLuminance:    tgrsRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tgrsRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexGrassFile generates a seamless grass/foliage texture and writes it atomically as PNG.
func GenerateTexGrassFile(outPath string, opts TexGrassOptions) (TexGrassReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGrassReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexGrass(opts)
	if err != nil {
		return TexGrassReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGrassReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexGrassReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tgrsResolve(opts TexGrassOptions) (tgrsParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexGrassMode
	}
	mode, err := ParseTexGrassMode(string(mode))
	if err != nil {
		return tgrsParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexGrassPreset
	}
	preset, err = ParseTexGrassPreset(string(preset))
	if err != nil {
		return tgrsParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexGrassWidth
	}
	if w < MinTexGrassDim || w > MaxTexGrassDim {
		return tgrsParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGrassDim, MaxTexGrassDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGrassHeight
	}
	if h < MinTexGrassDim || h > MaxTexGrassDim {
		return tgrsParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGrassDim, MaxTexGrassDim, h)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexGrassDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexGrassDensity || density > MaxTexGrassDensity {
		return tgrsParams{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexGrassDensity, MaxTexGrassDensity, density)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexGrassScale
	}
	if scale < MinTexGrassScale || scale > MaxTexGrassScale {
		return tgrsParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexGrassScale, MaxTexGrassScale, scale)
	}

	flowers := opts.Flowers
	if math.IsNaN(flowers) || math.IsInf(flowers, 0) || flowers < MinTexGrassFlowers || flowers > MaxTexGrassFlowers {
		return tgrsParams{}, fmt.Errorf("media: flowers must be between %g and %g, got %v", MinTexGrassFlowers, MaxTexGrassFlowers, flowers)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexGrassSeed
	}

	return tgrsParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		density:   density,
		scale:     scale,
		flowers:   flowers,
		heightMap: opts.HeightMap,
		seed:      seed,
		pal:       tgrsPresetPalette(preset),
	}, nil
}

func tgrsPresetPalette(preset TexGrassPreset) tgrsPalette {
	switch preset {
	case TexGrassDrySavanna:
		return tgrsPalette{
			soilDark:  [3]float64{0.22, 0.16, 0.10},
			soilLight: [3]float64{0.36, 0.27, 0.17},
			bladeDark: [3]float64{0.36, 0.31, 0.14},
			bladeMid:  [3]float64{0.70, 0.59, 0.26},
			bladeTip:  [3]float64{0.91, 0.82, 0.52},
			accentA:   [3]float64{0.58, 0.48, 0.20},
			accentB:   [3]float64{0.82, 0.70, 0.36},
			accentC:   [3]float64{0.48, 0.39, 0.17},
			flowerA:   [3]float64{0.92, 0.62, 0.20},
			flowerB:   [3]float64{0.95, 0.92, 0.84},
			flowerC:   [3]float64{0.80, 0.48, 0.48},
		}
	case TexGrassForestDeep:
		return tgrsPalette{
			soilDark:  [3]float64{0.09, 0.07, 0.05},
			soilLight: [3]float64{0.17, 0.13, 0.09},
			bladeDark: [3]float64{0.06, 0.17, 0.09},
			bladeMid:  [3]float64{0.13, 0.35, 0.18},
			bladeTip:  [3]float64{0.31, 0.57, 0.27},
			accentA:   [3]float64{0.18, 0.43, 0.23},
			accentB:   [3]float64{0.39, 0.63, 0.32},
			accentC:   [3]float64{0.09, 0.25, 0.13},
			flowerA:   [3]float64{0.92, 0.94, 0.90},
			flowerB:   [3]float64{0.58, 0.51, 0.78},
			flowerC:   [3]float64{0.88, 0.77, 0.28},
		}
	case TexGrassAutumnGold:
		return tgrsPalette{
			soilDark:  [3]float64{0.13, 0.08, 0.05},
			soilLight: [3]float64{0.23, 0.15, 0.10},
			bladeDark: [3]float64{0.42, 0.17, 0.08},
			bladeMid:  [3]float64{0.79, 0.41, 0.12},
			bladeTip:  [3]float64{0.93, 0.71, 0.20},
			accentA:   [3]float64{0.68, 0.16, 0.11},
			accentB:   [3]float64{0.85, 0.52, 0.16},
			accentC:   [3]float64{0.90, 0.66, 0.18},
			flowerA:   [3]float64{0.95, 0.78, 0.22},
			flowerB:   [3]float64{0.94, 0.90, 0.82},
			flowerC:   [3]float64{0.76, 0.60, 0.88},
		}
	case TexGrassAlienTeal:
		return tgrsPalette{
			soilDark:  [3]float64{0.06, 0.07, 0.13},
			soilLight: [3]float64{0.12, 0.14, 0.24},
			bladeDark: [3]float64{0.05, 0.25, 0.29},
			bladeMid:  [3]float64{0.11, 0.66, 0.62},
			bladeTip:  [3]float64{0.44, 0.95, 0.85},
			accentA:   [3]float64{0.56, 0.30, 0.91},
			accentB:   [3]float64{0.18, 0.78, 0.72},
			accentC:   [3]float64{0.84, 0.29, 0.69},
			flowerA:   [3]float64{0.49, 0.98, 1.00},
			flowerB:   [3]float64{1.00, 0.40, 0.85},
			flowerC:   [3]float64{1.00, 0.90, 0.42},
		}
	default: // TexGrassSpring
		return tgrsPalette{
			soilDark:  [3]float64{0.14, 0.11, 0.08},
			soilLight: [3]float64{0.24, 0.18, 0.12},
			bladeDark: [3]float64{0.12, 0.27, 0.09},
			bladeMid:  [3]float64{0.29, 0.56, 0.16},
			bladeTip:  [3]float64{0.59, 0.80, 0.29},
			accentA:   [3]float64{0.42, 0.66, 0.20},
			accentB:   [3]float64{0.66, 0.84, 0.34},
			accentC:   [3]float64{0.21, 0.42, 0.13},
			flowerA:   [3]float64{0.97, 0.82, 0.23},
			flowerB:   [3]float64{0.98, 0.97, 0.94},
			flowerC:   [3]float64{0.72, 0.55, 0.90},
		}
	}
}

// tgrsBuildMeadowLayers precomputes 3 periodic toroidal grass blade layers from understory to sun-catching tips.
func tgrsBuildMeadowLayers(p tgrsParams) []tgrsBladeLayer {
	type layerSpec struct {
		mult     int
		perCell  int
		baseH    float64
		spanH    float64
		shadeMul float64
		lenMin   float64
		lenMax   float64
		wMin     float64
		wMax     float64
		seedOff  int64
	}
	specs := []layerSpec{
		{mult: 2, perCell: 2, baseH: 0.20, spanH: 0.28, shadeMul: 0.68, lenMin: 0.80, lenMax: 1.35, wMin: 0.11, wMax: 0.17, seedOff: 101},
		{mult: 2, perCell: 2, baseH: 0.40, spanH: 0.34, shadeMul: 0.88, lenMin: 0.90, lenMax: 1.50, wMin: 0.095, wMax: 0.15, seedOff: 307},
		{mult: 2, perCell: 2, baseH: 0.62, spanH: 0.36, shadeMul: 1.06, lenMin: 0.95, lenMax: 1.60, wMin: 0.08, wMax: 0.13, seedOff: 613},
	}

	layers := make([]tgrsBladeLayer, len(specs))
	for li, sp := range specs {
		nx := p.scale * sp.mult
		ny := p.scale * sp.mult
		blades := make([]tgrsBlade, nx*ny*sp.perCell)
		lSeed := p.seed + sp.seedOff

		for cy := range ny {
			cv := (float64(cy) + 0.5) / float64(ny)
			for cx := range nx {
				cu := (float64(cx) + 0.5) / float64(nx)
				// Smooth periodic wind-flow direction field so nearby blades sway coherently.
				wind := (tgrsFBM(cu, cv, p.scale, p.scale, 2, p.seed+43) - 0.5) * 1.4
				for k := range sp.perCell {
					s := lSeed + int64(k)*9973
					prob := tgrsHash2F(cx, cy, s+11)
					// Density controls how many blades spawn in each cell.
					spawnChance := tgrsClamp01(0.18 + 0.92*p.density)
					idx := (cy*nx+cx)*sp.perCell + k
					if prob > spawnChance {
						continue
					}
					ox := tgrsHash2F(cx, cy, s+23)
					oy := tgrsHash2F(cx, cy, s+37)
					angle := wind + (tgrsHash2F(cx, cy, s+53)-0.5)*tgrsTwoPi*0.85
					length := tgrsLerp(sp.lenMin, sp.lenMax, tgrsHash2F(cx, cy, s+71)) * (0.85 + 0.25*p.density)
					width := tgrsLerp(sp.wMin, sp.wMax, tgrsHash2F(cx, cy, s+89)) * (0.82 + 0.28*p.density)
					curve := (tgrsHash2F(cx, cy, s+107) - 0.5) * 0.65
					tint := tgrsHash2F(cx, cy, s+131)
					tipMix := tgrsHash2F(cx, cy, s+157)

					blades[idx] = tgrsBlade{
						active: true,
						ox:     ox,
						oy:     oy,
						cosA:   math.Cos(angle),
						sinA:   math.Sin(angle),
						length: length,
						width:  width,
						curve:  curve,
						tint:   tint,
						tipMix: tipMix,
					}
				}
			}
		}

		layers[li] = tgrsBladeLayer{
			nx:       nx,
			ny:       ny,
			perCell:  sp.perCell,
			baseH:    sp.baseH,
			spanH:    sp.spanH,
			shadeMul: sp.shadeMul,
			blades:   blades,
		}
	}
	return layers
}

func tgrsEvalMeadow(u, v float64, p tgrsParams, layers []tgrsBladeLayer, pxScale float64) ([3]float64, float64) {
	// Rich dark soil bed underneath the blades.
	soilN := tgrsFBM(u, v, p.scale*2, p.scale*2, 4, p.seed+17)
	soilGrain := tgrsFBM(u+0.31, v+0.19, p.scale*4, p.scale*4, 2, p.seed+29)
	rgb := tgrsLerpRGB(p.pal.soilDark, p.pal.soilLight, tgrsSmoothstep(0.20, 0.85, 0.65*soilN+0.35*soilGrain))
	hVal := 0.04 + 0.12*soilN

	// Macro meadow patch variation (clumps of warmer/cooler lushness).
	macroPatch := tgrsFBM(u+0.13, v+0.47, p.scale, p.scale, 3, p.seed+59)

	for li := range layers {
		layer := &layers[li]
		fx := u * float64(layer.nx)
		fy := v * float64(layer.ny)
		ix := int(math.Floor(fx))
		iy := int(math.Floor(fy))
		lx := fx - float64(ix)
		ly := fy - float64(iy)
		aa := max(0.025, pxScale*float64(layer.nx)*1.1)

		for dy := -1; dy <= 1; dy++ {
			cy := tgrsMod(iy+dy, layer.ny)
			for dx := -1; dx <= 1; dx++ {
				cx := tgrsMod(ix+dx, layer.nx)
				baseIdx := (cy*layer.nx + cx) * layer.perCell
				for k := range layer.perCell {
					b := &layer.blades[baseIdx+k]
					if !b.active {
						continue
					}
					rx := lx - (float64(dx) + b.ox)
					ry := ly - (float64(dy) + b.oy)

					// Rotate into blade-local frame: along blade = by, across blade = bx.
					bx := rx*b.cosA + ry*b.sinA
					by := -rx*b.sinA + ry*b.cosA
					if by < -aa || by > b.length+aa {
						continue
					}

					t := tgrsClamp01(by / b.length)
					centerX := b.curve * t * t * b.length
					halfW := b.width * (1.0 - t*t) * (0.35 + 0.65*(1.0-t))
					distX := math.Abs(bx - centerX)
					if distX > halfW+aa {
						continue
					}

					covX := 1.0 - tgrsSmoothstep(halfW-aa, halfW+aa, distX)
					covY := tgrsSmoothstep(-aa, aa, by) * (1.0 - tgrsSmoothstep(b.length-aa, b.length+aa, by))
					cov := covX * covY
					if cov <= 0.001 {
						continue
					}

					// Blade color: shadowed root -> vibrant mid -> sun-bleached tip + subtle center midrib.
					midCol := tgrsLerpRGB(p.pal.bladeMid, p.pal.accentA, 0.35*b.tint+0.25*macroPatch)
					bCol := tgrsLerpRGB(p.pal.bladeDark, midCol, tgrsSmoothstep(0.0, 0.55, t))
					tipCol := tgrsLerpRGB(p.pal.bladeTip, p.pal.accentB, b.tipMix*0.45)
					bCol = tgrsLerpRGB(bCol, tipCol, tgrsSmoothstep(0.50, 0.98, t)*(0.55+0.45*b.tipMix))

					// Subtle spine ridge shading along the blade center.
					rib := 1.0 - tgrsClamp01(distX/max(halfW, 1e-4))
					bCol = tgrsScaleRGB(bCol, layer.shadeMul*(0.88+0.18*rib))

					bHeight := layer.baseH + t*layer.spanH*(0.82+0.18*rib)
					rgb = tgrsLerpRGB(rgb, bCol, cov)
					if bHeight > hVal {
						hVal = tgrsLerp(hVal, bHeight, cov)
					}
				}
			}
		}
	}

	return rgb, hVal
}

// tgrsEvalMoss synthesizes velvety cushion-moss clusters with emerald/lime clumps and damp crevices.
func tgrsEvalMoss(u, v float64, p tgrsParams) ([3]float64, float64) {
	wu, wv := tgrsDomainWarp(u, v, p.scale, p.scale, 0.24, p.seed+2003)

	// Primary pillowy cushion domes and secondary sub-clusters.
	vorBig := tgrsVoronoi(wu, wv, p.scale, p.scale, p.seed+2111)
	vorSub := tgrsVoronoi(wu+0.19, wv+0.37, p.scale*2, p.scale*2, p.seed+2207)

	// Density controls cushion fullness vs exposed damp crevices.
	creviceWidth := tgrsLerp(0.38, 0.14, p.density)
	cushionMask := tgrsSmoothstep(0.02, creviceWidth, vorBig.edge)
	domeBig := math.Pow(tgrsClamp01(1.0-vorBig.f1*1.12), 0.72)
	domeSub := math.Pow(tgrsClamp01(1.0-vorSub.f1*1.15), 0.75)

	// Velvety micro-tuft fiber texture over the cushions.
	velvet := tgrsRidgedFBM(u+0.11, v+0.23, p.scale*4, p.scale*4, 3, p.seed+2309)
	micro := tgrsFBM(u+0.43, v+0.07, p.scale*6, p.scale*6, 3, p.seed+2411)
	macroVar := tgrsFBM(u, v, p.scale, p.scale, 3, p.seed+2503)

	cushionH := cushionMask * (0.58*domeBig + 0.28*domeSub + 0.14*velvet)
	tuftBump := cushionMask * (0.14*velvet + 0.08*micro)
	hVal := tgrsClamp01(0.06 + 0.78*cushionH + tuftBump)

	// Damp dark crevice base.
	creviceRGB := tgrsLerpRGB(p.pal.soilDark, p.pal.soilLight, 0.45*micro)
	creviceRGB = tgrsLerpRGB(creviceRGB, p.pal.bladeDark, 0.35*cushionMask)

	// Lush moss cushion tones with per-clump hue variation and bright velvety crowns.
	clumpMid := tgrsLerpRGB(p.pal.bladeMid, p.pal.accentA, 0.55*vorBig.cellID)
	clumpMid = tgrsLerpRGB(clumpMid, p.pal.accentC, 0.25*(1.0-macroVar))
	mossRGB := tgrsLerpRGB(p.pal.bladeDark, clumpMid, tgrsSmoothstep(0.10, 0.62, cushionH))
	crown := tgrsSmoothstep(0.45, 0.92, cushionH) * (0.55 + 0.45*velvet)
	crownCol := tgrsLerpRGB(p.pal.bladeTip, p.pal.accentB, 0.5*vorSub.cellID)
	mossRGB = tgrsLerpRGB(mossRGB, crownCol, crown*0.82)

	// Subtle fuzzy micro-speckle highlights on raised tufts.
	mossRGB = tgrsScaleRGB(mossRGB, 0.88+0.22*micro)

	// Blend damp crevices into swollen moss cushions.
	mossCover := tgrsSmoothstep(0.05, 0.32, cushionH+(p.density-0.5)*0.18)
	rgb := tgrsLerpRGB(creviceRGB, mossRGB, mossCover)
	return rgb, hVal
}

// tgrsBuildAutumnLayers precomputes 3 periodic toroidal layers of overlapping fallen leaf silhouettes.
func tgrsBuildAutumnLayers(p tgrsParams) []tgrsLeafLayer {
	type layerSpec struct {
		mult    int
		perCell int
		baseH   float64
		spanH   float64
		lenMin  float64
		lenMax  float64
		wMin    float64
		wMax    float64
		shadeLo float64
		shadeHi float64
		seedOff int64
	}
	specs := []layerSpec{
		{mult: 1, perCell: 2, baseH: 0.22, spanH: 0.22, lenMin: 0.68, lenMax: 1.05, wMin: 0.26, wMax: 0.42, shadeLo: 0.58, shadeHi: 0.78, seedOff: 3001},
		{mult: 1, perCell: 2, baseH: 0.44, spanH: 0.26, lenMin: 0.62, lenMax: 0.98, wMin: 0.24, wMax: 0.39, shadeLo: 0.78, shadeHi: 0.96, seedOff: 3307},
		{mult: 1, perCell: 2, baseH: 0.68, spanH: 0.28, lenMin: 0.56, lenMax: 0.92, wMin: 0.22, wMax: 0.36, shadeLo: 0.92, shadeHi: 1.12, seedOff: 3613},
	}

	layers := make([]tgrsLeafLayer, len(specs))
	for li, sp := range specs {
		nx := p.scale * sp.mult
		ny := p.scale * sp.mult
		leaves := make([]tgrsLeaf, nx*ny*sp.perCell)
		lSeed := p.seed + sp.seedOff

		for cy := range ny {
			for cx := range nx {
				for k := range sp.perCell {
					s := lSeed + int64(k)*8191
					prob := tgrsHash2F(cx, cy, s+13)
					spawnChance := tgrsClamp01(0.14 + 0.88*p.density)
					idx := (cy*nx+cx)*sp.perCell + k
					if prob > spawnChance {
						continue
					}
					ox := tgrsHash2F(cx, cy, s+29)
					oy := tgrsHash2F(cx, cy, s+47)
					angle := tgrsHash2F(cx, cy, s+61) * tgrsTwoPi
					sizeMul := 0.82 + 0.26*p.density
					length := tgrsLerp(sp.lenMin, sp.lenMax, tgrsHash2F(cx, cy, s+79)) * sizeMul
					width := tgrsLerp(sp.wMin, sp.wMax, tgrsHash2F(cx, cy, s+97)) * sizeMul
					lobeAmp := tgrsLerp(0.06, 0.22, tgrsHash2F(cx, cy, s+113))
					colorT := tgrsHash2F(cx, cy, s+137)
					shade := tgrsLerp(sp.shadeLo, sp.shadeHi, tgrsHash2F(cx, cy, s+163))

					leaves[idx] = tgrsLeaf{
						active:  true,
						ox:      ox,
						oy:      oy,
						cosA:    math.Cos(angle),
						sinA:    math.Sin(angle),
						length:  length,
						width:   width,
						lobeAmp: lobeAmp,
						colorT:  colorT,
						shade:   shade,
					}
				}
			}
		}

		layers[li] = tgrsLeafLayer{
			nx:      nx,
			ny:      ny,
			perCell: sp.perCell,
			baseH:   sp.baseH,
			spanH:   sp.spanH,
			leaves:  leaves,
		}
	}
	return layers
}

func tgrsAutumnLeafColor(t float64, p tgrsParams) [3]float64 {
	// Blend preset foliage/accent tones with warm autumn amber/crimson/gold highlights when using spring.
	c0 := p.pal.bladeDark
	c1 := p.pal.accentA
	c2 := p.pal.bladeMid
	c3 := p.pal.accentB
	c4 := p.pal.bladeTip
	if p.preset == TexGrassSpring {
		c0 = [3]float64{0.48, 0.20, 0.09}
		c1 = [3]float64{0.72, 0.19, 0.12}
		c2 = [3]float64{0.84, 0.45, 0.13}
		c3 = [3]float64{0.92, 0.68, 0.18}
		c4 = [3]float64{0.78, 0.56, 0.16}
	}
	switch {
	case t < 0.25:
		return tgrsLerpRGB(c0, c1, t*4.0)
	case t < 0.50:
		return tgrsLerpRGB(c1, c2, (t-0.25)*4.0)
	case t < 0.75:
		return tgrsLerpRGB(c2, c3, (t-0.50)*4.0)
	default:
		return tgrsLerpRGB(c3, c4, (t-0.75)*4.0)
	}
}

func tgrsEvalAutumn(u, v float64, p tgrsParams, layers []tgrsLeafLayer, pxScale float64) ([3]float64, float64) {
	// Dark damp leaf-litter humus underneath.
	humus := tgrsFBM(u, v, p.scale*2, p.scale*2, 4, p.seed+3907)
	crumble := tgrsFBM(u+0.27, v+0.41, p.scale*5, p.scale*5, 2, p.seed+3989)
	rgb := tgrsLerpRGB(p.pal.soilDark, p.pal.soilLight, tgrsSmoothstep(0.18, 0.85, 0.62*humus+0.38*crumble))
	hVal := 0.04 + 0.13*humus

	for li := range layers {
		layer := &layers[li]
		fx := u * float64(layer.nx)
		fy := v * float64(layer.ny)
		ix := int(math.Floor(fx))
		iy := int(math.Floor(fy))
		lx := fx - float64(ix)
		ly := fy - float64(iy)
		aa := max(0.02, pxScale*float64(layer.nx)*1.1)

		for dy := -1; dy <= 1; dy++ {
			cy := tgrsMod(iy+dy, layer.ny)
			for dx := -1; dx <= 1; dx++ {
				cx := tgrsMod(ix+dx, layer.nx)
				baseIdx := (cy*layer.nx + cx) * layer.perCell
				for k := range layer.perCell {
					lf := &layer.leaves[baseIdx+k]
					if !lf.active {
						continue
					}
					rx := lx - (float64(dx) + lf.ox)
					ry := ly - (float64(dy) + lf.oy)

					// Quick bounding radius reject before rotation.
					maxR := lf.length*0.72 + aa*3.0
					if rx*rx+ry*ry > maxR*maxR {
						continue
					}

					bx := rx*lf.cosA + ry*lf.sinA
					by := -rx*lf.sinA + ry*lf.cosA

					uLeaf := by/lf.length + 0.5 // 0 at stem base, 1 at pointed tip
					// Subtle drop-shadow halo under upper leaves.
					if uLeaf >= -0.15 && uLeaf <= 1.05 {
						sU := tgrsClamp01(uLeaf)
						sProfile := math.Sin(math.Pi * sU)
						sHalfW := lf.width * math.Pow(max(0, sProfile), 0.72) * (1.0 + lf.lobeAmp*math.Sin(3.0*math.Pi*sU))
						shadowDist := math.Abs(bx-0.04) - (sHalfW + 0.05)
						if shadowDist < 0 && uLeaf > 0.0 && uLeaf < 1.0 {
							sh := (1.0 - tgrsSmoothstep(-0.08, 0.0, shadowDist)) * 0.24
							rgb = tgrsScaleRGB(rgb, 1.0-sh)
						}
					}

					// Short petiole stem at base of leaf.
					var cov float64
					isStem := false
					if uLeaf >= -0.14 && uLeaf <= 0.04 {
						stemW := lf.width * 0.085
						dStem := math.Abs(bx) - stemW
						if dStem < aa {
							covStem := (1.0 - tgrsSmoothstep(-aa, aa, dStem)) *
								tgrsSmoothstep(-0.14-aa, -0.14+aa, uLeaf) *
								(1.0 - tgrsSmoothstep(0.02, 0.04+aa, uLeaf))
							if covStem > cov {
								cov = covStem
								isStem = true
							}
						}
					}

					// Main lobed leaf silhouette.
					var vein float64
					var edgeFactor float64
					if uLeaf >= -aa && uLeaf <= 1.0+aa {
						cu := tgrsClamp01(uLeaf)
						profile := math.Sin(math.Pi * cu)
						halfW := lf.width * math.Pow(max(0, profile), 0.72) * (1.0 + lf.lobeAmp*math.Sin(3.0*math.Pi*cu))
						distX := math.Abs(bx) - halfW
						if distX < aa {
							covX := 1.0 - tgrsSmoothstep(-aa, aa, distX)
							covY := tgrsSmoothstep(-aa, aa, uLeaf) * (1.0 - tgrsSmoothstep(1.0-aa, 1.0+aa, uLeaf))
							covLeaf := covX * covY
							if covLeaf > cov {
								cov = covLeaf
								isStem = false
								normX := math.Abs(bx) / max(halfW, 1e-4)
								edgeFactor = tgrsClamp01(normX)
								midrib := 1.0 - tgrsSmoothstep(0.0, 0.14, normX)
								sideVeins := 0.5 + 0.5*math.Sin((cu*14.0-normX*5.5)*math.Pi)
								vein = max(midrib*0.85, sideVeins*0.35*(1.0-normX))
							}
						}
					}

					if cov <= 0.001 {
						continue
					}

					baseCol := tgrsAutumnLeafColor(lf.colorT, p)
					if isStem {
						baseCol = tgrsScaleRGB(baseCol, 0.55)
					} else {
						// Darken leaf edges slightly and highlight central veins.
						baseCol = tgrsScaleRGB(baseCol, lf.shade*(0.92+0.16*vein-0.14*edgeFactor*edgeFactor))
					}

					leafH := layer.baseH + layer.spanH*(0.65+0.25*(1.0-edgeFactor)+0.10*vein)
					rgb = tgrsLerpRGB(rgb, baseCol, cov)
					if leafH > hVal {
						hVal = tgrsLerp(hVal, leafH, cov)
					}
				}
			}
		}
	}

	return rgb, hVal
}

// tgrsBuildTurfLayers precomputes 2 dense short manicured blade layers for mowed sports-field turf.
func tgrsBuildTurfLayers(p tgrsParams) []tgrsBladeLayer {
	stripeFreq := max(1, p.scale/2)
	type layerSpec struct {
		mult     int
		perCell  int
		baseH    float64
		spanH    float64
		shadeMul float64
		seedOff  int64
	}
	specs := []layerSpec{
		{mult: 3, perCell: 2, baseH: 0.32, spanH: 0.28, shadeMul: 0.84, seedOff: 4001},
		{mult: 3, perCell: 2, baseH: 0.56, spanH: 0.34, shadeMul: 1.04, seedOff: 4409},
	}

	layers := make([]tgrsBladeLayer, len(specs))
	for li, sp := range specs {
		nx := p.scale * sp.mult
		ny := p.scale * sp.mult
		blades := make([]tgrsBlade, nx*ny*sp.perCell)
		lSeed := p.seed + sp.seedOff

		for cy := range ny {
			for cx := range nx {
				cu := (float64(cx) + 0.5) / float64(nx)
				// Alternating stripe mowing bend direction: +lean in even stripes, -lean in odd stripes.
				stripeSign := 1.0
				if math.Sin(tgrsTwoPi*float64(stripeFreq)*cu) < 0 {
					stripeSign = -1.0
				}
				baseAngle := stripeSign * 0.45

				for k := range sp.perCell {
					s := lSeed + int64(k)*6151
					prob := tgrsHash2F(cx, cy, s+11)
					spawnChance := tgrsClamp01(0.28 + 0.78*p.density)
					idx := (cy*nx+cx)*sp.perCell + k
					if prob > spawnChance {
						continue
					}
					ox := tgrsHash2F(cx, cy, s+23)
					oy := tgrsHash2F(cx, cy, s+37)
					angle := baseAngle + (tgrsHash2F(cx, cy, s+53)-0.5)*0.65
					length := tgrsLerp(0.65, 1.05, tgrsHash2F(cx, cy, s+71))
					width := tgrsLerp(0.12, 0.19, tgrsHash2F(cx, cy, s+89))
					curve := stripeSign * tgrsLerp(0.08, 0.24, tgrsHash2F(cx, cy, s+107))
					tint := tgrsHash2F(cx, cy, s+131)
					tipMix := tgrsHash2F(cx, cy, s+157)

					blades[idx] = tgrsBlade{
						active: true,
						ox:     ox,
						oy:     oy,
						cosA:   math.Cos(angle),
						sinA:   math.Sin(angle),
						length: length,
						width:  width,
						curve:  curve,
						tint:   tint,
						tipMix: tipMix,
					}
				}
			}
		}

		layers[li] = tgrsBladeLayer{
			nx:       nx,
			ny:       ny,
			perCell:  sp.perCell,
			baseH:    sp.baseH,
			spanH:    sp.spanH,
			shadeMul: sp.shadeMul,
			blades:   blades,
		}
	}
	return layers
}

func tgrsEvalTurf(u, v float64, p tgrsParams, layers []tgrsBladeLayer, pxScale float64) ([3]float64, float64) {
	// Strictly periodic alternating mowing bands along u.
	stripeFreq := max(1, p.scale/2)
	stripeWave := math.Sin(tgrsTwoPi * float64(stripeFreq) * u)
	stripeBand := tgrsSmoothstep(-0.16, 0.16, stripeWave) // 0 = darker mowed-away band, 1 = brighter sheen band

	// Fine thatch base modulated by density.
	thatchN := tgrsFBM(u, v, p.scale*4, p.scale*4, 3, p.seed+4801)
	macroVar := tgrsFBM(u+0.19, v+0.31, p.scale, p.scale, 3, p.seed+4903)
	baseDark := tgrsLerpRGB(p.pal.soilDark, p.pal.bladeDark, 0.45+0.45*p.density)
	rgb := tgrsLerpRGB(baseDark, p.pal.bladeDark, thatchN)
	hVal := 0.14 + 0.14*thatchN

	for li := range layers {
		layer := &layers[li]
		fx := u * float64(layer.nx)
		fy := v * float64(layer.ny)
		ix := int(math.Floor(fx))
		iy := int(math.Floor(fy))
		lx := fx - float64(ix)
		ly := fy - float64(iy)
		aa := max(0.03, pxScale*float64(layer.nx)*1.1)

		for dy := -1; dy <= 1; dy++ {
			cy := tgrsMod(iy+dy, layer.ny)
			for dx := -1; dx <= 1; dx++ {
				cx := tgrsMod(ix+dx, layer.nx)
				baseIdx := (cy*layer.nx + cx) * layer.perCell
				for k := range layer.perCell {
					b := &layer.blades[baseIdx+k]
					if !b.active {
						continue
					}
					rx := lx - (float64(dx) + b.ox)
					ry := ly - (float64(dy) + b.oy)

					bx := rx*b.cosA + ry*b.sinA
					by := -rx*b.sinA + ry*b.cosA
					if by < -aa || by > b.length+aa {
						continue
					}

					t := tgrsClamp01(by / b.length)
					centerX := b.curve * t * t * b.length
					halfW := b.width * (1.0 - 0.65*t*t)
					distX := math.Abs(bx - centerX)
					if distX > halfW+aa {
						continue
					}

					covX := 1.0 - tgrsSmoothstep(halfW-aa, halfW+aa, distX)
					covY := tgrsSmoothstep(-aa, aa, by) * (1.0 - tgrsSmoothstep(b.length-aa, b.length+aa, by))
					cov := covX * covY
					if cov <= 0.001 {
						continue
					}

					bCol := tgrsLerpRGB(p.pal.bladeDark, p.pal.bladeMid, 0.30+0.70*t)
					bCol = tgrsLerpRGB(bCol, p.pal.bladeTip, t*t*(0.28+0.32*b.tipMix))
					bCol = tgrsScaleRGB(bCol, layer.shadeMul*(0.92+0.14*b.tint))

					bHeight := layer.baseH + t*layer.spanH
					rgb = tgrsLerpRGB(rgb, bCol, cov)
					if bHeight > hVal {
						hVal = tgrsLerp(hVal, bHeight, cov)
					}
				}
			}
		}
	}

	// Apply alternating directional mower-sheen lighting across the turf stripes.
	sheenMul := tgrsLerp(0.82, 1.16, stripeBand) * (0.94 + 0.12*macroVar)
	rgb = tgrsScaleRGB(rgb, sheenMul)
	rgb = tgrsLerpRGB(rgb, p.pal.bladeTip, stripeBand*0.14)
	hVal = tgrsClamp01(hVal + (stripeBand-0.5)*0.06)
	return rgb, hVal
}

// tgrsBuildFlowerGrid precomputes periodic scattered wildflower/clover blossoms.
func tgrsBuildFlowerGrid(p tgrsParams) tgrsFlowerGrid {
	nx := p.scale * 2
	ny := p.scale * 2
	flowers := make([]tgrsFlower, nx*ny)
	fSeed := p.seed + 7919

	for cy := range ny {
		for cx := range nx {
			idx := cy*nx + cx
			prob := tgrsHash2F(cx, cy, fSeed+11)
			// Probability scales smoothly with p.flowers (0..1).
			if prob > p.flowers*0.62 {
				continue
			}
			ox := 0.18 + 0.64*tgrsHash2F(cx, cy, fSeed+29)
			oy := 0.18 + 0.64*tgrsHash2F(cx, cy, fSeed+47)
			radius := tgrsLerp(0.14, 0.26, tgrsHash2F(cx, cy, fSeed+67))
			phase := tgrsHash2F(cx, cy, fSeed+83) * tgrsTwoPi
			petals := 5.0
			if tgrsHash2F(cx, cy, fSeed+101) > 0.65 {
				petals = 6.0
			}
			kind := int(math.Floor(tgrsHash2F(cx, cy, fSeed+127) * 3.0))
			if kind > 2 {
				kind = 2
			}
			flowers[idx] = tgrsFlower{
				active: true,
				ox:     ox,
				oy:     oy,
				radius: radius,
				phase:  phase,
				petals: petals,
				kind:   kind,
			}
		}
	}
	return tgrsFlowerGrid{nx: nx, ny: ny, flowers: flowers}
}

func tgrsCompositeFlowers(u, v float64, p tgrsParams, fg *tgrsFlowerGrid, rgb [3]float64, hVal float64, pxScale float64) ([3]float64, float64) {
	fx := u * float64(fg.nx)
	fy := v * float64(fg.ny)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)
	aa := max(0.025, pxScale*float64(fg.nx)*1.1)

	for dy := -1; dy <= 1; dy++ {
		cy := tgrsMod(iy+dy, fg.ny)
		for dx := -1; dx <= 1; dx++ {
			cx := tgrsMod(ix+dx, fg.nx)
			fl := &fg.flowers[cy*fg.nx+cx]
			if !fl.active {
				continue
			}
			rx := lx - (float64(dx) + fl.ox)
			ry := ly - (float64(dy) + fl.oy)
			dist2 := rx*rx + ry*ry
			maxR := fl.radius + aa
			if dist2 > maxR*maxR {
				continue
			}
			dist := math.Sqrt(dist2)
			theta := math.Atan2(ry, rx)
			petalR := fl.radius * (0.72 + 0.28*math.Cos(fl.petals*theta+fl.phase))
			cov := 1.0 - tgrsSmoothstep(petalR-aa, petalR+aa, dist)
			if cov <= 0.001 {
				continue
			}

			var petalCol [3]float64
			switch fl.kind {
			case 0:
				petalCol = p.pal.flowerA
			case 1:
				petalCol = p.pal.flowerB
			default:
				petalCol = p.pal.flowerC
			}

			// Warm golden pollen center dot.
			centerR := fl.radius * 0.30
			centerMask := 1.0 - tgrsSmoothstep(centerR-aa*0.6, centerR+aa*0.6, dist)
			centerCol := [3]float64{0.95, 0.72, 0.16}
			if p.preset == TexGrassAlienTeal {
				centerCol = [3]float64{1.00, 0.96, 0.65}
			}
			flCol := tgrsLerpRGB(petalCol, centerCol, centerMask)
			rgb = tgrsLerpRGB(rgb, flCol, cov)
			flH := 0.88 + 0.10*centerMask
			if flH > hVal {
				hVal = tgrsLerp(hVal, flH, cov)
			}
		}
	}
	return rgb, hVal
}

// tgrsDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tgrsDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tgrsFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tgrsFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tgrsFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tgrsFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tgrsPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tgrsClamp01(sum / ampSum)
}

// tgrsRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|)^2 normalized to [0, 1].
func tgrsRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tgrsPerlin(u, v, fx, fy, seed+int64(i)*1299709)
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
	return tgrsClamp01(sum / ampSum)
}

// tgrsPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tgrsPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tgrsMod(x0, px)
	iy0 := tgrsMod(y0, py)
	ix1 := tgrsMod(x0+1, px)
	iy1 := tgrsMod(y0+1, py)

	n00 := tgrsGradDot(ix0, iy0, tx, ty, seed)
	n10 := tgrsGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tgrsGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tgrsGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tgrsFade(tx)
	sy := tgrsFade(ty)

	nx0 := tgrsLerp(n00, n10, sx)
	nx1 := tgrsLerp(n01, n11, sx)
	n := tgrsLerp(nx0, nx1, sy)

	return tgrsClamp01(0.5 + 0.5*n*1.35)
}

func tgrsGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tgrsHash2F(ix, iy, seed) * tgrsTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tgrsVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1), and winning cell ID.
func tgrsVoronoi(u, v float64, px, py int, seed int64) tgrsVoronoiSample {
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
		cy := tgrsMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tgrsMod(ix+dx, px)
			ox := 0.12 + 0.76*tgrsHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tgrsHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tgrsHash2F(cx, cy, seed+89)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tgrsVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
	}
}

// tgrsSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tgrsSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tgrsHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tgrsHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tgrsFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tgrsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgrsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgrsMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tgrsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tgrsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgrsLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tgrsScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tgrsClamp01(c[0] * s),
		tgrsClamp01(c[1] * s),
		tgrsClamp01(c[2] * s),
	}
}

func tgrsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tgrsClamp01(v) * 255.0))
}

func tgrsRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
