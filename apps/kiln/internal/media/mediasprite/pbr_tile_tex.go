package mediasprite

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

// PBRTilePreset names a built-in strictly 2D-seamless procedural PBR texture preset.
type PBRTilePreset string

const (
	PBRTileBrick       PBRTilePreset = "brick"
	PBRTileCobblestone PBRTilePreset = "cobblestone"
	PBRTileWoodPlanks  PBRTilePreset = "wood-planks"
	PBRTileMetalPlate  PBRTilePreset = "metal-plate"
	PBRTileTiles       PBRTilePreset = "tiles"
	PBRTileConcrete    PBRTilePreset = "concrete"
	PBRTileBark        PBRTilePreset = "bark"
	PBRTileSandRipples PBRTilePreset = "sand-ripples"
	PBRTileFabricWeave PBRTilePreset = "fabric-weave"
	PBRTileHexScifi    PBRTilePreset = "hex-scifi"
)

const (
	DefaultPBRTilePreset = PBRTileBrick
	DefaultPBRTileSize   = 512
	MinPBRTileSize       = 64
	MaxPBRTileSize       = 2048
	DefaultPBRTileScale  = 4
	MinPBRTileScale      = 1
	MaxPBRTileScale      = 16
	DefaultPBRTileWear   = 0.3
	DefaultPBRTileSeed   = int64(1)
)

// AllPBRTilePresets returns the 10 supported procedural PBR texture presets in canonical order.
func AllPBRTilePresets() []PBRTilePreset {
	return []PBRTilePreset{
		PBRTileBrick,
		PBRTileCobblestone,
		PBRTileWoodPlanks,
		PBRTileMetalPlate,
		PBRTileTiles,
		PBRTileConcrete,
		PBRTileBark,
		PBRTileSandRipples,
		PBRTileFabricWeave,
		PBRTileHexScifi,
	}
}

// ParsePBRTilePreset parses a preset name for GeneratePBRTileTex.
func ParsePBRTilePreset(s string) (PBRTilePreset, error) {
	p := PBRTilePreset(strings.ToLower(strings.TrimSpace(s)))
	switch p {
	case PBRTileBrick,
		PBRTileCobblestone,
		PBRTileWoodPlanks,
		PBRTileMetalPlate,
		PBRTileTiles,
		PBRTileConcrete,
		PBRTileBark,
		PBRTileSandRipples,
		PBRTileFabricWeave,
		PBRTileHexScifi:
		return p, nil
	default:
		return "", fmt.Errorf("unknown preset %q (want brick, cobblestone, wood-planks, metal-plate, tiles, concrete, bark, sand-ripples, fabric-weave or hex-scifi)", s)
	}
}

// ParsePBRTileHexRGB parses an optional RGB hex color (#RRGGBB, RRGGBB, #RGB, or RGB)
// into normalized [0, 1] channels and canonical #rrggbb form.
func ParsePBRTileHexRGB(s string) ([3]float64, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{1, 1, 1}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{1, 1, 1}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{r, g, b}, fmt.Sprintf("#%06x", v), nil
}

// PBRTileTexOptions configures GeneratePBRTileTex.
type PBRTileTexOptions struct {
	Preset  PBRTilePreset
	Size    int
	Scale   int
	Wear    float64
	WearSet bool
	Tint    string
	DirectX bool
	Seed    int64
	SeedSet bool
}

// PBRTileTexSet holds all 7 synthesized seamless PBR texture maps.
type PBRTileTexSet struct {
	Preset    PBRTilePreset
	Size      int
	Scale     int
	Wear      float64
	Tint      string
	DirectX   bool
	Seed      int64
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Metallic  *image.NRGBA
	AO        *image.NRGBA
	Height    *image.NRGBA
	ORM       *image.NRGBA
}

// PBRTileTexReport is the JSON-friendly summary of a generated PBR texture set.
type PBRTileTexReport struct {
	Preset  string            `json:"preset"`
	Size    int               `json:"size"`
	Scale   int               `json:"scale"`
	Wear    float64           `json:"wear"`
	Tint    string            `json:"tint,omitempty"`
	DirectX bool              `json:"directx"`
	Seed    int64             `json:"seed"`
	OutDir  string            `json:"outDir"`
	Files   map[string]string `json:"files"`
}

// GeneratePBRTileTex synthesizes a strictly 2D-periodic PBR texture set
// (albedo, normal, roughness, metallic, ao, height, orm) deterministically.
func GeneratePBRTileTex(opts PBRTileTexOptions) (*PBRTileTexSet, error) {
	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultPBRTilePreset
	}
	preset, err := ParsePBRTilePreset(string(preset))
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	size := opts.Size
	if size == 0 {
		size = DefaultPBRTileSize
	}
	size = pbrtClampInt(size, MinPBRTileSize, MaxPBRTileSize)

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultPBRTileScale
	}
	scale = pbrtClampInt(scale, MinPBRTileScale, MaxPBRTileScale)

	wear := opts.Wear
	if !opts.WearSet && wear == 0 {
		wear = DefaultPBRTileWear
	}
	if math.IsNaN(wear) || math.IsInf(wear, 0) {
		return nil, fmt.Errorf("media: wear must be finite, got %v", wear)
	}
	wear = pbrtClamp01(wear)

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = DefaultPBRTileSeed
	}

	tint := [3]float64{1, 1, 1}
	tintCanonical := ""
	if strings.TrimSpace(opts.Tint) != "" {
		tint, tintCanonical, err = ParsePBRTileHexRGB(opts.Tint)
		if err != nil {
			return nil, fmt.Errorf("media: %w", err)
		}
	}

	n := size * size
	heights := make([]float64, n)
	aoBase := make([]float64, n)

	albedoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	roughImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	metalImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	heightImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	invSize := 1.0 / float64(size)
	for y := range size {
		v := float64(y) * invSize
		rowOff := y * albedoImg.Stride
		hRow := y * size
		for x := range size {
			u := float64(x) * invSize
			s := pbrtEvalPreset(preset, u, v, scale, wear, seed)

			r := pbrtClamp01(s.albedo[0] * tint[0])
			g := pbrtClamp01(s.albedo[1] * tint[1])
			b := pbrtClamp01(s.albedo[2] * tint[2])
			rough := pbrtClamp01(s.roughness)
			metal := pbrtClamp01(s.metallic)
			hVal := pbrtClamp01(s.height)
			aoVal := pbrtClamp01(s.ao)

			heights[hRow+x] = hVal
			aoBase[hRow+x] = aoVal

			o := rowOff + x*4
			albedoImg.Pix[o+0] = pbrtQuantizeU8(r)
			albedoImg.Pix[o+1] = pbrtQuantizeU8(g)
			albedoImg.Pix[o+2] = pbrtQuantizeU8(b)
			albedoImg.Pix[o+3] = 255

			rv := pbrtQuantizeU8(rough)
			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255

			mv := pbrtQuantizeU8(metal)
			metalImg.Pix[o+0] = mv
			metalImg.Pix[o+1] = mv
			metalImg.Pix[o+2] = mv
			metalImg.Pix[o+3] = 255

			hv := pbrtQuantizeU8(hVal)
			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255
		}
	}

	normalStrength := pbrtNormalStrength(preset, size, scale)
	normalImg := pbrtHeightToNormal(heights, size, normalStrength, opts.DirectX)
	aoImg := pbrtComputeAO(heights, aoBase, size)

	ormImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		rowOff := y * ormImg.Stride
		for x := range size {
			o := rowOff + x*4
			ormImg.Pix[o+0] = aoImg.Pix[o+0]
			ormImg.Pix[o+1] = roughImg.Pix[o+0]
			ormImg.Pix[o+2] = metalImg.Pix[o+0]
			ormImg.Pix[o+3] = 255
		}
	}

	return &PBRTileTexSet{
		Preset:    preset,
		Size:      size,
		Scale:     scale,
		Wear:      wear,
		Tint:      tintCanonical,
		DirectX:   opts.DirectX,
		Seed:      seed,
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Metallic:  metalImg,
		AO:        aoImg,
		Height:    heightImg,
		ORM:       ormImg,
	}, nil
}

// WritePBRTileTex writes all 7 maps of set into outDir atomically as PNG files
// and returns a map from logical channel name to output path.
func WritePBRTileTex(outDir string, set *PBRTileTexSet) (map[string]string, error) {
	if set == nil {
		return nil, fmt.Errorf("media: pbr texture set is nil")
	}
	if strings.TrimSpace(outDir) == "" {
		return nil, fmt.Errorf("media: output directory is required")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("media: create output directory %s: %w", outDir, err)
	}

	entries := []struct {
		key  string
		name string
		img  *image.NRGBA
	}{
		{"albedo", "albedo.png", set.Albedo},
		{"normal", "normal.png", set.Normal},
		{"roughness", "roughness.png", set.Roughness},
		{"metallic", "metallic.png", set.Metallic},
		{"ao", "ao.png", set.AO},
		{"height", "height.png", set.Height},
		{"orm", "orm.png", set.ORM},
	}

	files := make(map[string]string, len(entries))
	for _, e := range entries {
		dst := filepath.Join(outDir, e.name)
		if err := mediaexr.WritePNG(dst, e.img); err != nil {
			return nil, err
		}
		files[e.key] = dst
	}
	return files, nil
}

type pbrtSample struct {
	albedo    [3]float64
	roughness float64
	metallic  float64
	height    float64
	ao        float64
}

func pbrtNormalStrength(preset PBRTilePreset, size, scale int) float64 {
	// Keep normal slope visually consistent across resolutions.
	resScale := float64(size) / 256.0
	if resScale < 0.75 {
		resScale = 0.75
	}
	base := 3.5
	switch preset {
	case PBRTileBrick:
		base = 4.2
	case PBRTileCobblestone:
		base = 4.8
	case PBRTileWoodPlanks:
		base = 3.2
	case PBRTileMetalPlate:
		base = 3.6
	case PBRTileTiles:
		base = 3.8
	case PBRTileConcrete:
		base = 2.6
	case PBRTileBark:
		base = 5.0
	case PBRTileSandRipples:
		base = 3.0
	case PBRTileFabricWeave:
		base = 4.0
	case PBRTileHexScifi:
		base = 4.2
	}
	_ = scale
	return base * resScale
}

func pbrtEvalPreset(preset PBRTilePreset, u, v float64, scale int, wear float64, seed int64) pbrtSample {
	switch preset {
	case PBRTileBrick:
		return pbrtEvalBrick(u, v, scale, wear, seed)
	case PBRTileCobblestone:
		return pbrtEvalCobblestone(u, v, scale, wear, seed)
	case PBRTileWoodPlanks:
		return pbrtEvalWoodPlanks(u, v, scale, wear, seed)
	case PBRTileMetalPlate:
		return pbrtEvalMetalPlate(u, v, scale, wear, seed)
	case PBRTileTiles:
		return pbrtEvalTiles(u, v, scale, wear, seed)
	case PBRTileConcrete:
		return pbrtEvalConcrete(u, v, scale, wear, seed)
	case PBRTileBark:
		return pbrtEvalBark(u, v, scale, wear, seed)
	case PBRTileSandRipples:
		return pbrtEvalSandRipples(u, v, scale, wear, seed)
	case PBRTileFabricWeave:
		return pbrtEvalFabricWeave(u, v, scale, wear, seed)
	case PBRTileHexScifi:
		return pbrtEvalHexScifi(u, v, scale, wear, seed)
	default:
		return pbrtEvalBrick(u, v, scale, wear, seed)
	}
}

// pbrtEvalBrick synthesizes running-bond masonry bricks with beveled edges,
// per-brick color/roughness variation, recessed mortar grooves, and micro-grain.
func pbrtEvalBrick(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	rows := scale * 2 // Always even so alternating stagger wraps seamlessly across v=0/1.
	cols := scale

	// Slight periodic edge wobble for handmade clay bricks.
	wobbleU := (pbrtFBM(u, v, cols*4, rows*4, 2, seed+17) - 0.5) * 0.015
	wobbleV := (pbrtFBM(u, v, cols*4, rows*4, 2, seed+31) - 0.5) * 0.015

	vy := (v + wobbleV) * float64(rows)
	rowIdx := int(math.Floor(vy))
	fy := vy - float64(rowIdx)
	rowMod := pbrtMod(rowIdx, rows)

	stagger := 0.0
	if rowMod%2 == 1 {
		stagger = 0.5
	}
	ux := (u+wobbleU)*float64(cols) + stagger
	colIdx := int(math.Floor(ux))
	fx := ux - float64(colIdx)
	colMod := pbrtMod(colIdx, cols)

	// Distance to nearest brick border (aspect-corrected for 2:1 brick proportions).
	dx := math.Min(fx, 1.0-fx)
	dy := math.Min(fy, 1.0-fy)
	mortarX := 0.045
	mortarY := 0.09
	bevelX := 0.045
	bevelY := 0.09

	mx := pbrtSmoothstep(mortarX, mortarX+bevelX, dx)
	my := pbrtSmoothstep(mortarY, mortarY+bevelY, dy)
	brickMask := mx * my

	// Per-brick deterministic variation.
	h1 := pbrtHash2F(colMod, rowMod, seed+101)
	h2 := pbrtHash2F(colMod, rowMod, seed+211)
	h3 := pbrtHash2F(colMod, rowMod, seed+307)

	grain := pbrtFBM(u, v, cols*8, rows*8, 4, seed+409)
	grime := pbrtFBM(u, v, cols*2, rows*2, 3, seed+521)

	// Clay brick palette: warm terracotta / burnt sienna / muted ochre.
	brickCol := [3]float64{
		0.48 + 0.18*h1 - 0.07*h2,
		0.20 + 0.09*h1 + 0.04*h2,
		0.14 + 0.05*h3,
	}
	brickCol = pbrtScaleRGB(brickCol, 0.88+0.22*grain)

	// Sandy cement mortar.
	mortarCol := [3]float64{
		0.56 + 0.08*grain,
		0.54 + 0.08*grain,
		0.50 + 0.07*grain,
	}

	// Edge wear / grime darkening.
	edgeFactor := (1.0 - brickMask) + (1.0-mx*my)*0.5
	wearMask := pbrtClamp01(wear * (0.45*grime + 0.55*pbrtClamp01(edgeFactor)))
	albedo := pbrtLerpRGB(mortarCol, brickCol, brickMask)
	albedo = pbrtLerpRGB(albedo, [3]float64{0.18, 0.17, 0.15}, wearMask*0.45)

	// Height: mortar recessed, brick face slightly domed + micro-pitting.
	brickH := 0.62 + 0.16*h3 + 0.16*grain - 0.08*wear*grime
	mortarH := 0.15 + 0.12*grain
	height := pbrtLerp(mortarH, brickH, brickMask)

	rough := pbrtLerp(0.92, 0.72+0.14*h2+0.08*(1.0-grain)+0.10*wearMask, brickMask)
	ao := pbrtLerp(0.45, 1.0-0.12*wearMask, pbrtSmoothstep(0.0, 0.7, brickMask))

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalCobblestone synthesizes periodic Voronoi stone pavers with rounded
// dome height profiles, varied slate/granite hues, and mossy/dirt crevices.
func pbrtEvalCobblestone(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	cells := scale * 2
	// Subtle periodic warp for organic stone edges.
	wu := u + (pbrtFBM(u, v, cells*2, cells*2, 2, seed+13)-0.5)*0.025
	wv := v + (pbrtFBM(u, v, cells*2, cells*2, 2, seed+29)-0.5)*0.025

	vr := pbrtVoronoi(wu, wv, cells, cells, 0.72, seed+53)
	stoneGrain := pbrtFBM(u, v, cells*4, cells*4, 4, seed+97)
	mossNoise := pbrtFBM(u, v, cells*2, cells*2, 3, seed+149)

	creviceW := 0.065
	bevelW := 0.18
	stoneMask := pbrtSmoothstep(creviceW, creviceW+bevelW, vr.edgeDist)
	dome := math.Pow(stoneMask, 0.6)

	h1 := pbrtHash2F(vr.cx, vr.cy, seed+223)
	h2 := pbrtHash2F(vr.cx, vr.cy, seed+317)
	h3 := pbrtHash2F(vr.cx, vr.cy, seed+431)

	// Slate, warm granite, and cool basalt stone variation.
	baseVal := 0.30 + 0.24*h1
	stoneCol := [3]float64{
		baseVal * (0.94 + 0.14*h2),
		baseVal * (0.93 + 0.08*h3),
		baseVal * (0.95 + 0.14*(1.0-h2)),
	}
	stoneCol = pbrtScaleRGB(stoneCol, 0.84+0.30*stoneGrain)

	// Dark dirt and moss crevices.
	dirtCol := [3]float64{0.16, 0.14, 0.11}
	mossCol := [3]float64{0.18, 0.27, 0.12}
	mossMix := pbrtClamp01(wear * (0.4 + 0.8*mossNoise))
	creviceCol := pbrtLerpRGB(dirtCol, mossCol, mossMix)

	albedo := pbrtLerpRGB(creviceCol, stoneCol, stoneMask)
	// Wear adds subtle dirt/moss creeping onto stone edges.
	edgeMoss := pbrtClamp01((1.0 - dome) * wear * mossNoise * 1.4)
	albedo = pbrtLerpRGB(albedo, mossCol, edgeMoss*0.55)

	stoneH := 0.45 + 0.30*dome + 0.15*h3 + 0.10*stoneGrain
	creviceH := 0.08 + 0.10*stoneGrain
	height := pbrtLerp(creviceH, stoneH, stoneMask)

	// Worn cobble tops are slightly polished by foot traffic; crevices are rough.
	rough := pbrtLerp(0.95, 0.58+0.20*(1.0-dome)+0.12*stoneGrain-0.12*wear*dome, stoneMask)
	ao := pbrtLerp(0.32, 0.88+0.12*dome, stoneMask)

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalWoodPlanks synthesizes staggered hardwood floorboards with
// longitudinal wood-grain fibers, plank joints, nail heads, and stain variation.
func pbrtEvalWoodPlanks(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	rows := scale * 2
	cols := scale

	vy := v*float64(rows) + 0.5
	rowIdx := int(math.Floor(vy))
	fy := vy - float64(rowIdx)
	rowMod := pbrtMod(rowIdx, rows)

	// Deterministic per-row stagger in [0, 1) so end joints do not align.
	rowOffset := pbrtHash2F(rowMod, 0, seed+19)
	ux := u*float64(cols) + rowOffset + 0.5
	colIdx := int(math.Floor(ux))
	fx := ux - float64(colIdx)
	colMod := pbrtMod(colIdx, cols)

	// Plank seam grooves.
	dx := math.Min(fx, 1.0-fx)
	dy := math.Min(fy, 1.0-fy)
	seamX := pbrtSmoothstep(0.008, 0.025, dx)
	seamY := pbrtSmoothstep(0.025, 0.065, dy)
	plankMask := seamX * seamY

	h1 := pbrtHash2F(colMod, rowMod, seed+107)
	h2 := pbrtHash2F(colMod, rowMod, seed+227)
	h3 := pbrtHash2F(colMod, rowMod, seed+347)

	// Anisotropic longitudinal wood grain + periodic growth rings.
	grainFine := pbrtFBM(u, v, cols*2, rows*16, 4, seed+401)
	grainWarp := pbrtFBM(u, v, cols*2, rows*4, 3, seed+503)
	ringArg := (v*float64(rows)*2.0 + 0.55*grainWarp + h2) * 2.0 * math.Pi
	rings := 0.5 + 0.5*math.Sin(ringArg)
	grain := 0.55*grainFine + 0.45*rings

	// Warm oak / walnut stain variation per plank.
	lightWood := [3]float64{0.52 + 0.12*h1, 0.34 + 0.08*h1, 0.19 + 0.05*h3}
	darkWood := [3]float64{0.28 + 0.08*h2, 0.16 + 0.05*h2, 0.09 + 0.03*h3}
	woodCol := pbrtLerpRGB(darkWood, lightWood, grain)

	// Nail heads near both ends of each plank (2 nails per end).
	nailMask := 0.0
	nailCoords := [4][2]float64{
		{0.06, 0.25}, {0.06, 0.75},
		{0.94, 0.25}, {0.94, 0.75},
	}
	for _, nc := range nailCoords {
		ndx := (fx - nc[0]) * 2.0
		ndy := fy - nc[1]
		d := math.Sqrt(ndx*ndx + ndy*ndy)
		nm := 1.0 - pbrtSmoothstep(0.032, 0.052, d)
		if nm > nailMask {
			nailMask = nm
		}
	}

	grooveCol := [3]float64{0.08, 0.05, 0.03}
	albedo := pbrtLerpRGB(grooveCol, woodCol, plankMask)

	// Wear scuffs plank edges and slightly bleaches/dulls worn areas.
	wearNoise := pbrtFBM(u, v, cols*4, rows*4, 3, seed+613)
	edgeWear := pbrtClamp01(wear * ((1.0-plankMask)*0.6 + wearNoise*0.5))
	albedo = pbrtLerpRGB(albedo, [3]float64{0.44, 0.36, 0.26}, edgeWear*0.30)

	// Apply dark iron nail heads.
	nailCol := [3]float64{0.24, 0.25, 0.27}
	albedo = pbrtLerpRGB(albedo, nailCol, nailMask)

	woodH := 0.60 + 0.14*h3 + 0.18*grain
	height := pbrtLerp(0.12, woodH, plankMask)
	height = pbrtLerp(height, 0.54, nailMask) // Slightly countersunk nail heads.

	rough := pbrtLerp(0.92, 0.46+0.24*(1.0-grain)+0.18*edgeWear, plankMask)
	rough = pbrtLerp(rough, 0.42+0.20*wear, nailMask)
	metallic := nailMask * 0.78
	ao := pbrtLerp(0.35, 0.96-0.10*nailMask, plankMask)

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  metallic,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalMetalPlate synthesizes industrial bolted/riveted steel deck plating
// with seam grooves, corner rivets, brushed metal streaks, and wear rust.
func pbrtEvalMetalPlate(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	gx := u * float64(scale)
	gy := v * float64(scale)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)
	cx := pbrtMod(ix, scale)
	cy := pbrtMod(iy, scale)

	dx := math.Min(fx, 1.0-fx)
	dy := math.Min(fy, 1.0-fy)
	dEdge := math.Min(dx, dy)
	plateMask := pbrtSmoothstep(0.015, 0.045, dEdge)

	// Corner rivets (4 per panel).
	rivetMask := 0.0
	rivetHeight := 0.0
	rivets := [4][2]float64{
		{0.10, 0.10}, {0.90, 0.10},
		{0.10, 0.90}, {0.90, 0.90},
	}
	for _, rv := range rivets {
		rdx := fx - rv[0]
		rdy := fy - rv[1]
		d := math.Sqrt(rdx*rdx + rdy*rdy)
		if d < 0.055 {
			t := 1.0 - d/0.055
			dome := math.Sqrt(pbrtClamp01(1.0 - (1.0-t)*(1.0-t)))
			if dome > rivetHeight {
				rivetHeight = dome
			}
			m := 1.0 - pbrtSmoothstep(0.040, 0.055, d)
			if m > rivetMask {
				rivetMask = m
			}
		}
	}

	// Anisotropic brushed metal streaks (alternate direction per panel).
	hPanel := pbrtHash2F(cx, cy, seed+71)
	var brushed float64
	if (cx+cy)%2 == 0 {
		brushed = pbrtFBM(u, v, scale*2, scale*20, 3, seed+131)
	} else {
		brushed = pbrtFBM(u, v, scale*20, scale*2, 3, seed+191)
	}
	rustNoise := pbrtFBM(u, v, scale*4, scale*4, 4, seed+257)

	steelVal := 0.56 + 0.10*hPanel + 0.12*(brushed-0.5)
	steelCol := [3]float64{steelVal * 0.96, steelVal * 0.99, steelVal * 1.04}
	seamCol := [3]float64{0.14, 0.15, 0.17}
	baseCol := pbrtLerpRGB(seamCol, steelCol, plateMask)

	// Rust concentrates along seams, around rivets, and in weathered patches.
	edgeProximity := 1.0 - pbrtSmoothstep(0.02, 0.22, dEdge)
	rustSignal := rustNoise*0.75 + edgeProximity*0.40 + rivetMask*0.18
	rustThreshold := 1.05 - wear*0.85
	rustMask := pbrtSmoothstep(rustThreshold, rustThreshold+0.22, rustSignal)
	if wear <= 0.001 {
		rustMask = 0
	}
	rustCol := pbrtLerpRGB(
		[3]float64{0.34, 0.14, 0.06},
		[3]float64{0.54, 0.24, 0.09},
		rustNoise,
	)

	albedo := pbrtLerpRGB(baseCol, rustCol, rustMask)

	height := pbrtLerp(0.15, 0.62+0.06*brushed, plateMask)
	height = pbrtClamp01(height + 0.28*rivetHeight - 0.06*rustMask)

	steelRough := 0.26 + 0.16*(1.0-brushed) + 0.12*wear
	rough := pbrtLerp(0.75, steelRough, plateMask)
	rough = pbrtLerp(rough, 0.86+0.10*rustNoise, rustMask)

	metallic := pbrtLerp(0.35, 0.92, plateMask)
	metallic = pbrtLerp(metallic, 0.08, rustMask)

	ao := pbrtLerp(0.38, 0.98-0.15*edgeProximity*wear, plateMask)
	ao = pbrtClamp01(ao - 0.12*(1.0-rivetMask)*pbrtSmoothstep(0.0, 0.3, rivetHeight))

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  metallic,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalTiles synthesizes ceramic/marble architectural square grid tiles
// with glossy glaze, subtle veined variation, and matte grout lines.
func pbrtEvalTiles(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	grid := scale * 2
	gx := u * float64(grid)
	gy := v * float64(grid)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)
	cx := pbrtMod(ix, grid)
	cy := pbrtMod(iy, grid)

	dEdge := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
	tileMask := pbrtSmoothstep(0.030, 0.065, dEdge)

	h1 := pbrtHash2F(cx, cy, seed+83)
	h2 := pbrtHash2F(cx, cy, seed+163)

	// Periodic marble veining.
	warp := pbrtFBM(u, v, grid*2, grid*2, 4, seed+241)
	veinArg := (u*float64(scale) + v*float64(scale) + 0.85*warp + h1) * 2.0 * math.Pi
	vein := math.Pow(1.0-math.Abs(math.Sin(veinArg)), 5.0)
	micro := pbrtFBM(u, v, grid*4, grid*4, 3, seed+331)

	baseTone := 0.80 + 0.09*h1
	tileCol := [3]float64{
		baseTone,
		baseTone * (0.99 + 0.02*h2),
		baseTone * (0.96 + 0.04*(1.0-h2)),
	}
	veinCol := [3]float64{0.46, 0.48, 0.52}
	tileCol = pbrtLerpRGB(tileCol, veinCol, vein*0.45)

	groutCol := [3]float64{0.42 - 0.16*wear, 0.41 - 0.16*wear, 0.39 - 0.15*wear}
	albedo := pbrtLerpRGB(groutCol, tileCol, tileMask)

	height := pbrtLerp(0.18+0.06*micro, 0.78+0.04*micro, tileMask)
	rough := pbrtLerp(0.90, 0.12+0.10*vein+0.20*wear*micro, tileMask)
	ao := pbrtLerp(0.48, 1.0, pbrtSmoothstep(0.0, 0.8, tileMask))

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalConcrete synthesizes poured architectural concrete with formwork
// seam lines, aggregate speckle, and weathered mottling.
func pbrtEvalConcrete(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	gx := u * float64(scale)
	gy := v * float64(scale)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	dEdge := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
	seam := 1.0 - pbrtSmoothstep(0.005, 0.018, dEdge)

	// Formwork tie-rod holes.
	tieHole := 0.0
	holes := [2][2]float64{{0.25, 0.50}, {0.75, 0.50}}
	for _, hPos := range holes {
		d := math.Hypot(fx-hPos[0], fy-hPos[1])
		m := 1.0 - pbrtSmoothstep(0.018, 0.032, d)
		if m > tieHole {
			tieHole = m
		}
	}

	macro := pbrtFBM(u, v, scale*2, scale*2, 4, seed+41)
	med := pbrtFBM(u, v, scale*6, scale*6, 3, seed+127)
	speckle := pbrtFBM(u, v, scale*16, scale*16, 2, seed+233)
	mottle := pbrtFBM(u, v, scale, scale*2, 3, seed+353)

	base := 0.50 + 0.14*(macro-0.5) + 0.10*(med-0.5) + 0.06*(speckle-0.5)
	albedo := [3]float64{base * 1.01, base, base * 0.97}
	// Weathering stains and subtle darkening.
	stain := pbrtClamp01(wear * (0.45 + 0.75*(1.0-mottle)))
	albedo = pbrtLerpRGB(albedo, [3]float64{0.28, 0.27, 0.25}, stain*0.42)
	albedo = pbrtScaleRGB(albedo, 1.0-0.28*seam-0.35*tieHole)

	height := 0.54 + 0.18*(macro-0.5) + 0.14*(med-0.5) + 0.12*(speckle-0.5)
	height -= 0.18*seam + 0.26*tieHole

	rough := 0.72 + 0.16*(1.0-macro) + 0.10*wear*stain
	ao := pbrtClamp01(0.92 - 0.35*seam - 0.40*tieHole - 0.12*(1.0-macro))

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalBark synthesizes deeply furrowed organic tree bark with vertical
// fibrous ridges and dark crevices.
func pbrtEvalBark(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	// Periodic domain warp for meandering vertical bark furrows.
	warpU := (pbrtFBM(u, v, scale*2, scale*2, 3, seed+37) - 0.5) * 0.08
	warpV := (pbrtFBM(u, v, scale*2, scale*2, 2, seed+73) - 0.5) * 0.04

	wu := u + warpU
	wv := v + warpV

	furrowNoise := pbrtFBM(wu, wv, scale*4, scale, 4, seed+157)
	// Ridge transform creates deep narrow cracks and chunky bark plates.
	ridge := 1.0 - math.Abs(2.0*furrowNoise-1.0)
	ridge = math.Pow(pbrtClamp01(ridge), 1.45)

	fibers := pbrtFBM(wu, wv, scale*12, scale*3, 3, seed+277)
	moss := pbrtFBM(u, v, scale*3, scale*3, 3, seed+389)

	height := pbrtClamp01(0.10 + 0.72*ridge + 0.16*fibers)

	creviceCol := [3]float64{0.10, 0.07, 0.05}
	ridgeCol := [3]float64{0.34, 0.25, 0.18}
	albedo := pbrtLerpRGB(creviceCol, ridgeCol, pbrtSmoothstep(0.18, 0.75, height))
	albedo = pbrtScaleRGB(albedo, 0.85+0.28*fibers)

	// Lichen / moss weathering in crevices and upper ridges.
	lichenMask := pbrtClamp01(wear * pbrtSmoothstep(0.55, 0.82, moss))
	albedo = pbrtLerpRGB(albedo, [3]float64{0.30, 0.36, 0.24}, lichenMask*0.55)

	rough := 0.78 + 0.18*(1.0-ridge) + 0.06*wear
	ao := pbrtLerp(0.28, 1.0, pbrtSmoothstep(0.15, 0.70, ridge))

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalSandRipples synthesizes wind-sculpted desert/beach sand dunes with
// sinusoidal wave ripples and fine granular sparkle.
func pbrtEvalSandRipples(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	rippleFreq := scale * 3
	// Periodic wave undulation along the wind direction.
	drift := 0.28*math.Sin(2.0*math.Pi*u*float64(scale)+0.7) +
		0.35*(pbrtFBM(u, v, scale*2, scale*2, 3, seed+61)-0.5)

	phase := 2.0 * math.Pi * (v*float64(rippleFreq) + drift)
	// Asymmetric dune profile (gentle windward slope, steeper leeward crest).
	wave := 0.5 + 0.42*math.Sin(phase) + 0.12*math.Sin(2.0*phase+0.6)
	wave = pbrtClamp01(wave)

	macro := pbrtFBM(u, v, scale*2, scale*2, 3, seed+179)
	grains := pbrtFBM(u, v, scale*16, scale*16, 2, seed+293)
	sparkle := pbrtSmoothstep(0.78, 0.95, grains)

	troughCol := [3]float64{0.66 - 0.10*wear, 0.54 - 0.09*wear, 0.36 - 0.07*wear}
	crestCol := [3]float64{0.84, 0.74, 0.54}
	albedo := pbrtLerpRGB(troughCol, crestCol, wave)
	albedo = pbrtScaleRGB(albedo, 0.92+0.14*macro+0.08*sparkle)

	height := pbrtClamp01(0.18 + 0.68*wave + 0.08*(macro-0.5) + 0.06*grains)
	rough := pbrtClamp01(0.76 + 0.12*(1.0-wave) - 0.35*sparkle + 0.08*wear)
	ao := pbrtLerp(0.70, 1.0, wave)

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalFabricWeave synthesizes woven burlap/linen/cloth crisscross warp-and-weft
// threads with high-frequency weave normal detail.
func pbrtEvalFabricWeave(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	threads := scale * 4 // Always even so plain-weave alternation wraps seamlessly.
	gx := u * float64(threads)
	gy := v * float64(threads)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	// Cylindrical cross-section for warp (vertical) and weft (horizontal) threads.
	warpProfile := math.Sin(math.Pi * fx)
	weftProfile := math.Sin(math.Pi * fy)
	warpProfile = math.Pow(pbrtClamp01(warpProfile), 0.7)
	weftProfile = math.Pow(pbrtClamp01(weftProfile), 0.7)

	// Over-under alternation: (ix+iy)%2 determines which thread passes on top.
	parity := pbrtMod(ix+iy, 2)
	var warpOver, weftOver float64
	if parity == 0 {
		warpOver = 0.5 + 0.5*math.Sin(math.Pi*fy)
		weftOver = 0.5 - 0.5*math.Sin(math.Pi*fx)
	} else {
		warpOver = 0.5 - 0.5*math.Sin(math.Pi*fy)
		weftOver = 0.5 + 0.5*math.Sin(math.Pi*fx)
	}

	warpH := warpProfile * (0.35 + 0.65*warpOver)
	weftH := weftProfile * (0.35 + 0.65*weftOver)

	fuzz := pbrtFBM(u, v, threads*2, threads*2, 3, seed+109)
	fade := pbrtFBM(u, v, scale*2, scale*2, 3, seed+229)

	isWarp := warpH >= weftH
	threadH := math.Max(warpH, weftH)

	warpCol := [3]float64{0.64, 0.58, 0.48}
	weftCol := [3]float64{0.56, 0.50, 0.41}
	var col [3]float64
	if isWarp {
		col = warpCol
	} else {
		col = weftCol
	}
	col = pbrtScaleRGB(col, 0.85+0.24*fuzz)
	// Wear adds subtle fading and frayed mottling.
	col = pbrtLerpRGB(col, [3]float64{0.68, 0.65, 0.58}, wear*fade*0.35)
	// Darken tiny interstitial pinholes between threads.
	holeMask := pbrtSmoothstep(0.10, 0.35, threadH)
	albedo := pbrtLerpRGB([3]float64{0.16, 0.14, 0.11}, col, holeMask)

	height := pbrtClamp01(0.10 + 0.78*threadH + 0.10*(fuzz-0.5))
	rough := pbrtClamp01(0.82 + 0.12*(1.0-threadH) + 0.05*wear)
	ao := pbrtLerp(0.42, 1.0, holeMask)

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  0.0,
		height:    height,
		ao:        ao,
	}
}

// pbrtEvalHexScifi synthesizes futuristic hexagonal composite armor/floor tiles
// with recessed metallic/glowing micro-seams and beveled hex facets.
func pbrtEvalHexScifi(u, v float64, scale int, wear float64, seed int64) pbrtSample {
	// Staggered periodic hexagonal lattice: ny = scale, nx ≈ round(scale * sqrt(3)).
	// With aspect H/W = nx/ny ≈ sqrt(3), the two-point periodic lattice generates
	// nearly exact regular hexagons that tile seamlessly on [0, 1)^2.
	ny := scale
	nx := int(math.Round(float64(scale) * 1.7320508075688772))
	if nx < 2 {
		nx = 2
	}

	hx := pbrtHexVoronoi(u, v, nx, ny)
	edgeDist := hx.edgeDist

	seamMask := pbrtSmoothstep(0.032, 0.052, edgeDist)
	bevelMask := pbrtSmoothstep(0.052, 0.125, edgeDist)
	bevelEdge := seamMask * (1.0 - bevelMask)

	h1 := pbrtHash2F(hx.idX, hx.idY, seed+137)
	h2 := pbrtHash2F(hx.idX, hx.idY, seed+251)
	micro := pbrtFBM(u, v, nx*4, ny*4, 3, seed+367)
	wearNoise := pbrtFBM(u, v, nx*2, ny*2, 3, seed+479)

	// Dark gunmetal / titanium hex armor tiles.
	panelTone := 0.22 + 0.10*h1 + 0.04*(micro-0.5)
	panelCol := [3]float64{panelTone * 0.92, panelTone * 0.98, panelTone * 1.10}

	// Recessed cyan-teal micro-seam accent.
	seamGlow := 1.0 - pbrtSmoothstep(0.0, 0.030, edgeDist)
	seamCol := pbrtLerpRGB([3]float64{0.08, 0.11, 0.14}, [3]float64{0.18, 0.68, 0.78}, seamGlow*0.75)

	albedo := pbrtLerpRGB(seamCol, panelCol, seamMask)

	// Edge wear exposes bright brushed alloy along hex bevels.
	edgeScratch := pbrtClamp01(bevelEdge * wear * (0.45 + 0.85*wearNoise))
	albedo = pbrtLerpRGB(albedo, [3]float64{0.68, 0.72, 0.78}, edgeScratch*0.70)

	// Subtle inner recessed ring inside select hexes.
	innerRing := math.Abs(edgeDist - 0.22)
	ringGroove := 1.0 - pbrtSmoothstep(0.008, 0.022, innerRing)
	if h2 < 0.45 {
		ringGroove = 0
	}

	height := pbrtLerp(0.12, 0.68+0.14*bevelMask+0.06*h1+0.03*micro, seamMask)
	height -= 0.09 * ringGroove

	rough := pbrtLerp(0.35, 0.28+0.12*h2+0.10*(1.0-micro)+0.12*wear*wearNoise, seamMask)
	rough = pbrtLerp(rough, 0.18, edgeScratch)

	metallic := pbrtLerp(0.40, 0.78+0.12*h1, seamMask)
	metallic = pbrtLerp(metallic, 0.95, edgeScratch)

	ao := pbrtLerp(0.32, 0.92+0.08*bevelMask, seamMask)
	ao = pbrtClamp01(ao - 0.18*ringGroove)

	return pbrtSample{
		albedo:    albedo,
		roughness: rough,
		metallic:  metallic,
		height:    height,
		ao:        ao,
	}
}

// pbrtHeightToNormal computes a 2D-toroidal 3x3 Scharr tangent-space normal map
// from a float64 height field. OpenGL (+Y up) is default; directX flips Y.
func pbrtHeightToNormal(heights []float64, size int, strength float64, directX bool) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	at := func(x, y int) float64 {
		return heights[pbrtMod(y, size)*size+pbrtMod(x, size)]
	}
	for y := range size {
		rowOff := y * out.Stride
		for x := range size {
			tl := at(x-1, y-1)
			tc := at(x, y-1)
			tr := at(x+1, y-1)
			ml := at(x-1, y)
			mr := at(x+1, y)
			bl := at(x-1, y+1)
			bc := at(x, y+1)
			br := at(x+1, y+1)

			dx := (3*tr + 10*mr + 3*br - (3*tl + 10*ml + 3*bl)) / 32.0
			dyImg := (3*bl + 10*bc + 3*br - (3*tl + 10*tc + 3*tr)) / 32.0

			nx := -dx * strength
			ny := dyImg * strength
			if directX {
				ny = -ny
			}
			nz := 1.0

			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			out.Pix[o+0] = pbrtQuantizeU8(nx*0.5 + 0.5)
			out.Pix[o+1] = pbrtQuantizeU8(ny*0.5 + 0.5)
			out.Pix[o+2] = pbrtQuantizeU8(nz*0.5 + 0.5)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// pbrtComputeAO combines preset cavity AO with a 2D-toroidal height-cavity term.
func pbrtComputeAO(heights, aoBase []float64, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	r1 := max(1, size/64)
	r2 := max(2, size/24)
	at := func(x, y int) float64 {
		return heights[pbrtMod(y, size)*size+pbrtMod(x, size)]
	}

	for y := range size {
		rowOff := y * out.Stride
		hRow := y * size
		for x := range size {
			h0 := heights[hRow+x]
			// 8-direction local neighbor average at two radii for periodic cavity AO.
			sum := 0.0
			for _, r := range [2]int{r1, r2} {
				sum += at(x+r, y) + at(x-r, y) + at(x, y+r) + at(x, y-r)
				sum += at(x+r, y+r) + at(x-r, y+r) + at(x+r, y-r) + at(x-r, y-r)
			}
			avg := sum / 16.0
			cavity := 0.0
			if avg > h0 {
				cavity = (avg - h0) * 1.4
			}
			ao := pbrtClamp01(aoBase[hRow+x] * (1.0 - pbrtClamp01(cavity)*0.55))
			v := pbrtQuantizeU8(ao)
			o := rowOff + x*4
			out.Pix[o+0] = v
			out.Pix[o+1] = v
			out.Pix[o+2] = v
			out.Pix[o+3] = 255
		}
	}
	return out
}

// Periodic Voronoi noise on [0, 1)^2 with exact bisector edge distance.
type pbrtVoronoiResult struct {
	d1       float64
	edgeDist float64
	cx, cy   int
}

func pbrtVoronoi(u, v float64, px, py int, jitter float64, seed int64) pbrtVoronoiResult {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	bestD2 := 1e9
	bestRx, bestRy := 0.0, 0.0
	bestCx, bestCy := 0, 0

	var pts [9][2]float64
	idx := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := pbrtMod(ix+dx, px)
			cy := pbrtMod(iy+dy, py)
			ox := 0.5 + (pbrtHash2F(cx, cy, seed)-0.5)*jitter
			oy := 0.5 + (pbrtHash2F(cx, cy, seed+7919)-0.5)*jitter
			rx := float64(ix+dx) + ox - fx
			ry := float64(iy+dy) + oy - fy
			pts[idx] = [2]float64{rx, ry}
			idx++
			d2 := rx*rx + ry*ry
			if d2 < bestD2 {
				bestD2 = d2
				bestRx, bestRy = rx, ry
				bestCx, bestCy = cx, cy
			}
		}
	}

	edgeDist := 1e9
	for _, p := range pts {
		ddx := p[0] - bestRx
		ddy := p[1] - bestRy
		l2 := ddx*ddx + ddy*ddy
		if l2 < 1e-12 {
			continue
		}
		mx := 0.5 * (bestRx + p[0])
		my := 0.5 * (bestRy + p[1])
		invL := 1.0 / math.Sqrt(l2)
		d := mx*ddx*invL + my*ddy*invL
		if d < edgeDist {
			edgeDist = d
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	return pbrtVoronoiResult{
		d1:       math.Sqrt(bestD2),
		edgeDist: edgeDist,
		cx:       bestCx,
		cy:       bestCy,
	}
}

// Periodic staggered hexagonal Voronoi lattice on [0, 1)^2.
type pbrtHexResult struct {
	edgeDist float64
	idX, idY int
}

func pbrtHexVoronoi(u, v float64, nx, ny int) pbrtHexResult {
	// Work in isotropic-scaled coordinates where 1 unit = 1 hex width along X.
	aspect := float64(nx) / float64(ny) // ≈ sqrt(3)
	px := u * float64(nx)
	py := v * float64(ny) * aspect

	baseIx := int(math.Floor(px))
	baseIy := int(math.Floor(v * float64(ny)))

	type hexPt struct {
		rx, ry   float64
		idX, idY int
	}
	var pts [18]hexPt
	count := 0

	bestD2 := 1e9
	bestIdx := 0

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cellX := baseIx + dx
			cellY := baseIy + dy
			mx := pbrtMod(cellX, nx)
			my := pbrtMod(cellY, ny)

			// Center A at (cellX, cellY * aspect)
			rxA := float64(cellX) - px
			ryA := float64(cellY)*aspect - py
			pts[count] = hexPt{rx: rxA, ry: ryA, idX: mx * 2, idY: my * 2}
			if d2 := rxA*rxA + ryA*ryA; d2 < bestD2 {
				bestD2 = d2
				bestIdx = count
			}
			count++

			// Center B at (cellX + 0.5, (cellY + 0.5) * aspect)
			rxB := (float64(cellX) + 0.5) - px
			ryB := (float64(cellY)+0.5)*aspect - py
			pts[count] = hexPt{rx: rxB, ry: ryB, idX: mx*2 + 1, idY: my*2 + 1}
			if d2 := rxB*rxB + ryB*ryB; d2 < bestD2 {
				bestD2 = d2
				bestIdx = count
			}
			count++
		}
	}

	best := pts[bestIdx]
	edgeDist := 1e9
	for i := range count {
		if i == bestIdx {
			continue
		}
		ddx := pts[i].rx - best.rx
		ddy := pts[i].ry - best.ry
		l2 := ddx*ddx + ddy*ddy
		if l2 < 1e-12 {
			continue
		}
		mx := 0.5 * (best.rx + pts[i].rx)
		my := 0.5 * (best.ry + pts[i].ry)
		invL := 1.0 / math.Sqrt(l2)
		d := mx*ddx*invL + my*ddy*invL
		if d < edgeDist {
			edgeDist = d
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}
	return pbrtHexResult{
		edgeDist: edgeDist,
		idX:      best.idX,
		idY:      best.idY,
	}
}

// pbrtFBM computes strictly 2D-periodic fractional Brownian motion on [0, 1)^2.
func pbrtFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	for o := range octaves {
		sum += amp * pbrtValueNoise(u, v, px<<o, py<<o, seed+int64(o)*1009)
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// pbrtValueNoise computes strictly 2D-periodic quintic value noise with integer periods (px, py).
func pbrtValueNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := pbrtMod(ix, px)
	x1 := pbrtMod(ix+1, px)
	y0 := pbrtMod(iy, py)
	y1 := pbrtMod(iy+1, py)

	n00 := pbrtHash2F(x0, y0, seed)
	n10 := pbrtHash2F(x1, y0, seed)
	n01 := pbrtHash2F(x0, y1, seed)
	n11 := pbrtHash2F(x1, y1, seed)

	top := n00 + (n10-n00)*sx
	bot := n01 + (n11-n01)*sx
	return top + (bot-top)*sy
}

// pbrtHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func pbrtHash2F(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func pbrtMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func pbrtClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func pbrtClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func pbrtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func pbrtLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func pbrtScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func pbrtSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := pbrtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func pbrtQuantizeU8(v float64) uint8 {
	return uint8(math.Round(pbrtClamp01(v) * 255.0))
}
