package mediasprite

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// PBRMaterial names a built-in seamless tileable procedural PBR material preset.
type PBRMaterial string

const (
	PBRMaterialBrick       PBRMaterial = "brick"
	PBRMaterialCobblestone PBRMaterial = "cobblestone"
	PBRMaterialWoodPlanks  PBRMaterial = "wood-planks"
	PBRMaterialBark        PBRMaterial = "bark"
	PBRMaterialConcrete    PBRMaterial = "concrete"
	PBRMaterialAsphalt     PBRMaterial = "asphalt"
	PBRMaterialMetalPlate  PBRMaterial = "metal-plate"
	PBRMaterialRust        PBRMaterial = "rust"
	PBRMaterialFabric      PBRMaterial = "fabric"
	PBRMaterialSand        PBRMaterial = "sand"
	PBRMaterialSnow        PBRMaterial = "snow"
	PBRMaterialMud         PBRMaterial = "mud"
	PBRMaterialMarble      PBRMaterial = "marble"
	PBRMaterialCeramicTile PBRMaterial = "ceramic-tile"
	PBRMaterialSciFiHull   PBRMaterial = "scifi-hull"
	PBRMaterialGrassGround PBRMaterial = "grass-ground"
)

const (
	DefaultPBRMaterial       = PBRMaterialBrick
	DefaultPBRSize           = 512
	DefaultPBRScale          = 1
	DefaultPBRWear           = 0.0
	DefaultPBRNormalStrength = 2.5
	DefaultPBRSeed           = int64(1)
	MinPBRSize               = 16
	MaxPBRSize               = 4096
	MinPBRScale              = 1
	MaxPBRScale              = 16
)

// PBRMaterialInfo describes one built-in procedural PBR material preset.
type PBRMaterialInfo struct {
	Name        PBRMaterial `json:"name"`
	Category    string      `json:"category"`
	Description string      `json:"description"`
}

var pbrMaterialCatalog = []PBRMaterialInfo{
	{Name: PBRMaterialBrick, Category: "masonry", Description: "Running-bond clay bricks with recessed sandy mortar and micro-pitting"},
	{Name: PBRMaterialCobblestone, Category: "stone", Description: "Voronoi rounded cobblestones with dark soil crevices and height variation"},
	{Name: PBRMaterialWoodPlanks, Category: "wood", Description: "Staggered hardwood planks with anisotropic wood grain, nail heads and seam grooves"},
	{Name: PBRMaterialBark, Category: "organic", Description: "Deep vertical furrowed tree bark ridges with moss flecks"},
	{Name: PBRMaterialConcrete, Category: "masonry", Description: "Poured architectural concrete with subtle form seams and aggregate speckles"},
	{Name: PBRMaterialAsphalt, Category: "stone", Description: "Coarse dark bitumen aggregate with subtle cracks and tire-wear sheen"},
	{Name: PBRMaterialMetalPlate, Category: "metal", Description: "Brushed industrial steel panels with beveled seams and corner rivets"},
	{Name: PBRMaterialRust, Category: "metal", Description: "Oxidized flaking iron rust patches over bare steel with metallic mask separation"},
	{Name: PBRMaterialFabric, Category: "cloth", Description: "Crisscross woven linen and canvas warp-and-weft threads"},
	{Name: PBRMaterialSand, Category: "terrain", Description: "Wind-blown desert sand ripples with fine granular sparkle"},
	{Name: PBRMaterialSnow, Category: "terrain", Description: "Drifted crisp snow mounds with subtle icy specular crust"},
	{Name: PBRMaterialMud, Category: "terrain", Description: "Wet dark soil with low-roughness puddle sheen and pebble inclusions"},
	{Name: PBRMaterialMarble, Category: "stone", Description: "Veined polished stone with low roughness and swirling mineral veins"},
	{Name: PBRMaterialCeramicTile, Category: "ceramic", Description: "Glossy square tiles with recessed matte grout lines"},
	{Name: PBRMaterialSciFiHull, Category: "metal", Description: "Modular sci-fi hull paneling with micro-circuit grooves and metallic/matte contrast"},
	{Name: PBRMaterialGrassGround, Category: "terrain", Description: "Layered soil with dense clover and grass-blade micro-texture"},
}

// PBRMaterials returns all 16 supported procedural PBR material preset names in stable order.
func PBRMaterials() []string {
	out := make([]string, len(pbrMaterialCatalog))
	for i, info := range pbrMaterialCatalog {
		out[i] = string(info.Name)
	}
	return out
}

// PBRMaterialCatalog returns metadata for all 16 built-in procedural PBR materials in stable order.
func PBRMaterialCatalog() []PBRMaterialInfo {
	out := make([]PBRMaterialInfo, len(pbrMaterialCatalog))
	copy(out, pbrMaterialCatalog)
	return out
}

// ParsePBRMaterial validates and normalizes a procedural PBR material preset name.
func ParsePBRMaterial(raw string) (PBRMaterial, error) {
	m := PBRMaterial(strings.ToLower(strings.TrimSpace(raw)))
	for _, info := range pbrMaterialCatalog {
		if info.Name == m {
			return m, nil
		}
	}
	return "", fmt.Errorf("unknown material %q (want %s)", raw, strings.Join(PBRMaterials(), ", "))
}

func pbrMaterialDescription(m PBRMaterial) string {
	for _, info := range pbrMaterialCatalog {
		if info.Name == m {
			return info.Description
		}
	}
	return ""
}

// PBRBakeOptions configures seamless tileable procedural PBR material synthesis.
type PBRBakeOptions struct {
	Material       PBRMaterial // material preset (empty defaults to DefaultPBRMaterial)
	Width          int         // output width in pixels (0 defaults to DefaultPBRSize)
	Height         int         // output height in pixels (0 defaults to DefaultPBRSize)
	Scale          int         // integer tiling repeat count >= 1 (0 defaults to DefaultPBRScale)
	Wear           float64     // weathering/grime/roughness boost in [0, 1]
	NormalStrength float64     // tangent-space normal slope multiplier (0 defaults to DefaultPBRNormalStrength)
	Seed           int64       // deterministic integer seed
}

// PBRChannelStats summarizes mean, min and max values of one PBR scalar channel in [0, 1].
type PBRChannelStats struct {
	Mean float64 `json:"mean"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
}

// PBRMaterialManifest is written to material.json alongside the baked PBR maps.
type PBRMaterialManifest struct {
	Material         PBRMaterial     `json:"material"`
	Description      string          `json:"description"`
	Size             int             `json:"size,omitempty"`       // side of a square bake
	Resolution       []int           `json:"resolution,omitempty"` // width and height of a non-square bake
	Scale            int             `json:"scale"`
	Wear             float64         `json:"wear"`
	NormalStrength   float64         `json:"normalStrength"`
	Seed             int64           `json:"seed"`
	Albedo           string          `json:"albedo"`
	Normal           string          `json:"normal"`
	ORM              string          `json:"orm"`
	Height           string          `json:"height"`
	TileabilityError float64         `json:"tileabilityError"`
	AO               PBRChannelStats `json:"ao"`
	Roughness        PBRChannelStats `json:"roughness"`
	Metallic         PBRChannelStats `json:"metallic"`
}

// PBRBakeResult holds the synthesized seamless tileable PBR maps and computed statistics.
type PBRBakeResult struct {
	Material         PBRMaterial
	Description      string
	Resolution       [2]int // width and height in pixels
	Scale            int
	Wear             float64
	NormalStrength   float64
	Seed             int64
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	ORM              *image.NRGBA
	Height           *image.Gray
	TileabilityError float64
	AO               PBRChannelStats
	Roughness        PBRChannelStats
	Metallic         PBRChannelStats
}

type pbrSample struct {
	r, g, b float64
	h       float64
	ao      float64
	rough   float64
	metal   float64
}

// BakePBRMaterial synthesizes a deterministic, 100% X/Y seamless tileable PBR material set:
// Albedo (RGB), OpenGL (+Y-up) tangent-space Normal, ORM (R=AO, G=Roughness, B=Metallic),
// and grayscale Height displacement map, along with tileability and channel statistics.
func BakePBRMaterial(opts PBRBakeOptions) (*PBRBakeResult, error) {
	mat := opts.Material
	if strings.TrimSpace(string(mat)) == "" {
		mat = DefaultPBRMaterial
	} else {
		var err error
		mat, err = ParsePBRMaterial(string(mat))
		if err != nil {
			return nil, err
		}
	}

	w, h := opts.Width, opts.Height
	if w == 0 {
		w = DefaultPBRSize
	}
	if h == 0 {
		h = DefaultPBRSize
	}
	if w < MinPBRSize || w > MaxPBRSize || h < MinPBRSize || h > MaxPBRSize {
		return nil, fmt.Errorf("size must be between %d and %d per side, got %dx%d", MinPBRSize, MaxPBRSize, w, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultPBRScale
	}
	if scale < MinPBRScale || scale > MaxPBRScale {
		return nil, fmt.Errorf("scale must be between %d and %d, got %d", MinPBRScale, MaxPBRScale, scale)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
		return nil, fmt.Errorf("wear must be between 0 and 1, got %v", opts.Wear)
	}

	normalStrength := opts.NormalStrength
	if normalStrength == 0 {
		normalStrength = DefaultPBRNormalStrength
	}
	if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
		return nil, fmt.Errorf("normal-strength must be > 0, got %v", opts.NormalStrength)
	}

	albedo := image.NewNRGBA(image.Rect(0, 0, w, h))
	normal := image.NewNRGBA(image.Rect(0, 0, w, h))
	orm := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))
	heights := make([]float64, w*h)

	baseSeed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	aoMin, aoMax, aoSum := 1.0, 0.0, 0.0
	rMin, rMax, rSum := 1.0, 0.0, 0.0
	mMin, mMax, mSum := 1.0, 0.0, 0.0

	for y := range h {
		v := (float64(y) + 0.5) * invH
		aRow := y * albedo.Stride
		oRow := y * orm.Stride
		hRow := y * heightImg.Stride
		fRow := y * w
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := evalPBRMaterial(mat, u, v, scale, baseSeed)
			if wear > 0 {
				s = applyPBRWear(s, u, v, scale, wear, baseSeed)
			}

			s.r = mediatexpack.Clamp01(s.r)
			s.g = mediatexpack.Clamp01(s.g)
			s.b = mediatexpack.Clamp01(s.b)
			s.h = mediatexpack.Clamp01(s.h)
			s.ao = mediatexpack.Clamp01(s.ao)
			s.rough = mediatexpack.Clamp01(s.rough)
			s.metal = mediatexpack.Clamp01(s.metal)

			off := x * 4
			albedo.Pix[aRow+off+0] = mediatexpack.QuantizeU8(s.r)
			albedo.Pix[aRow+off+1] = mediatexpack.QuantizeU8(s.g)
			albedo.Pix[aRow+off+2] = mediatexpack.QuantizeU8(s.b)
			albedo.Pix[aRow+off+3] = 255

			orm.Pix[oRow+off+0] = mediatexpack.QuantizeU8(s.ao)
			orm.Pix[oRow+off+1] = mediatexpack.QuantizeU8(s.rough)
			orm.Pix[oRow+off+2] = mediatexpack.QuantizeU8(s.metal)
			orm.Pix[oRow+off+3] = 255

			heightImg.Pix[hRow+x] = mediatexpack.QuantizeU8(s.h)
			heights[fRow+x] = s.h

			if s.ao < aoMin {
				aoMin = s.ao
			}
			if s.ao > aoMax {
				aoMax = s.ao
			}
			aoSum += s.ao

			if s.rough < rMin {
				rMin = s.rough
			}
			if s.rough > rMax {
				rMax = s.rough
			}
			rSum += s.rough

			if s.metal < mMin {
				mMin = s.metal
			}
			if s.metal > mMax {
				mMax = s.metal
			}
			mSum += s.metal
		}
	}

	writePeriodicNormals(normal, w, h, heights, normalStrength)
	tileErr := computeTileabilityError(albedo, orm, heights, w, h)

	invN := 1.0 / float64(w*h)
	return &PBRBakeResult{
		Material:         mat,
		Description:      pbrMaterialDescription(mat),
		Resolution:       [2]int{w, h},
		Scale:            scale,
		Wear:             wear,
		NormalStrength:   normalStrength,
		Seed:             opts.Seed,
		Albedo:           albedo,
		Normal:           normal,
		ORM:              orm,
		Height:           heightImg,
		TileabilityError: round4(tileErr),
		AO: PBRChannelStats{
			Mean: round4(aoSum * invN),
			Min:  round4(aoMin),
			Max:  round4(aoMax),
		},
		Roughness: PBRChannelStats{
			Mean: round4(rSum * invN),
			Min:  round4(rMin),
			Max:  round4(rMax),
		},
		Metallic: PBRChannelStats{
			Mean: round4(mSum * invN),
			Min:  round4(mMin),
			Max:  round4(mMax),
		},
	}, nil
}

// writePeriodicNormals computes OpenGL (+Y-up) tangent-space unit normals from heights
// using a 3x3 Sobel kernel that wraps periodically in both X and Y.
func writePeriodicNormals(dst *image.NRGBA, w, h int, heights []float64, strength float64) {
	// Each axis spans one tile, so the slope along it scales with that side.
	slopeScaleX := strength * float64(w) / 256.0
	slopeScaleY := strength * float64(h) / 256.0
	for y := range h {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		rowM := ym * w
		rowC := y * w
		rowP := yp * w
		dstRow := y * dst.Stride
		for x := range w {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heights[rowM+xm]
			tc := heights[rowM+x]
			tr := heights[rowM+xp]
			ml := heights[rowC+xm]
			mr := heights[rowC+xp]
			bl := heights[rowP+xm]
			bc := heights[rowP+x]
			br := heights[rowP+xp]

			gx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.25
			gy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.25

			nx := -gx * slopeScaleX
			ny := gy * slopeScaleY // OpenGL +Y up (image y increases downward)
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := dstRow + x*4
			dst.Pix[off+0] = mediatexpack.QuantizeU8(nx*0.5 + 0.5)
			dst.Pix[off+1] = mediatexpack.QuantizeU8(ny*0.5 + 0.5)
			dst.Pix[off+2] = mediatexpack.QuantizeU8(nz*0.5 + 0.5)
			dst.Pix[off+3] = 255
		}
	}
}

// computeTileabilityError measures excess discontinuity across the X and Y wrap seams
// compared to the mean interior 1-pixel gradient across albedo, ORM and height channels.
// A perfectly seamless texture yields a value close to 0.
func computeTileabilityError(albedo, orm *image.NRGBA, heights []float64, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	pixelDiff := func(x0, y0, x1, y1 int) float64 {
		o0 := y0*albedo.Stride + x0*4
		o1 := y1*albedo.Stride + x1*4
		d := math.Abs(float64(albedo.Pix[o0+0])-float64(albedo.Pix[o1+0])) / 255.0
		d += math.Abs(float64(albedo.Pix[o0+1])-float64(albedo.Pix[o1+1])) / 255.0
		d += math.Abs(float64(albedo.Pix[o0+2])-float64(albedo.Pix[o1+2])) / 255.0
		d += math.Abs(float64(orm.Pix[o0+0])-float64(orm.Pix[o1+0])) / 255.0
		d += math.Abs(float64(orm.Pix[o0+1])-float64(orm.Pix[o1+1])) / 255.0
		d += math.Abs(float64(orm.Pix[o0+2])-float64(orm.Pix[o1+2])) / 255.0
		d += math.Abs(heights[y0*w+x0] - heights[y1*w+x1])
		return d / 7.0
	}

	var seamX, interiorX float64
	for y := range h {
		seamX += pixelDiff(0, y, w-1, y)
		for x := range w - 1 {
			interiorX += pixelDiff(x, y, x+1, y)
		}
	}
	seamX /= float64(h)
	interiorX /= float64(h * (w - 1))

	var seamY, interiorY float64
	for x := range w {
		seamY += pixelDiff(x, 0, x, h-1)
		for y := range h - 1 {
			interiorY += pixelDiff(x, y, x, y+1)
		}
	}
	seamY /= float64(w)
	interiorY /= float64(w * (h - 1))

	excessX := math.Max(0, seamX-interiorX)
	excessY := math.Max(0, seamY-interiorY)
	return math.Max(excessX, excessY)
}

// applyPBRWear layers periodic grime, crevice darkening, micro-pitting and roughness boost.
func applyPBRWear(s pbrSample, u, v float64, scale int, wear float64, seed uint64) pbrSample {
	grimePatch := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 4, seed^0x5a17d9c3)
	microPit := mediatrimsheet.EvalRidged2D(u, v, 12*scale, 3, seed^0x7b31e2a9)
	crevice := 1.0 - mediatrimsheet.Smoothstep(0.25, 0.78, s.h)
	grime := mediatexpack.Clamp01(grimePatch*0.65 + crevice*0.55)
	wMask := mediatexpack.Clamp01(wear * (0.45 + 0.55*grime))

	// Dusty dark-umber grime tint; slightly rusty on metallic surfaces.
	dirtR, dirtG, dirtB := 0.22, 0.19, 0.16
	if s.metal > 0.4 {
		dirtR, dirtG, dirtB = 0.34, 0.18, 0.10
	}
	s.r = mediatrimsheet.Lerp(s.r, dirtR, wMask*0.48)
	s.g = mediatrimsheet.Lerp(s.g, dirtG, wMask*0.48)
	s.b = mediatrimsheet.Lerp(s.b, dirtB, wMask*0.48)

	pit := mediatrimsheet.Smoothstep(0.62, 0.92, microPit) * wear
	s.h = mediatexpack.Clamp01(s.h - 0.06*pit - 0.02*wMask)
	s.ao = mediatexpack.Clamp01(s.ao * (1.0 - 0.22*wMask))
	s.rough = mediatexpack.Clamp01(s.rough + wear*(0.16+0.28*grime))
	s.metal = mediatexpack.Clamp01(s.metal * (1.0 - wear*0.45*grime))
	return s
}

// evalVoronoiCell2D evaluates a periodic 2D Voronoi partition on [0,1)^2 with integer period,
// returning exact Euclidean distance to nearest cell border (edgeDist), distance to site (centerDist),
// and deterministic wrapped cell coordinates (cellX, cellY).
func evalVoronoiCell2D(u, v float64, period int, seed uint64) (edgeDist, centerDist float64, cellX, cellY int) {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	var pts [9][2]float64
	var coords [9][2]int
	bestIdx := 0
	minDistSq := math.MaxFloat64
	k := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := mediatrimsheet.ModPos(cx, period)
			wy := mediatrimsheet.ModPos(cy, period)
			px := float64(cx) + 0.10 + 0.80*mediatrimsheet.HashFloat(uint64(wx), uint64(wy)*31+1, seed) - fx
			py := float64(cy) + 0.10 + 0.80*mediatrimsheet.HashFloat(uint64(wx), uint64(wy)*31+2, seed) - fy
			pts[k] = [2]float64{px, py}
			coords[k] = [2]int{wx, wy}
			dSq := px*px + py*py
			if dSq < minDistSq {
				minDistSq = dSq
				bestIdx = k
			}
			k++
		}
	}

	v1 := pts[bestIdx]
	minEdge := math.MaxFloat64
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		vj := pts[i]
		diffX := vj[0] - v1[0]
		diffY := vj[1] - v1[1]
		lenDiff := math.Hypot(diffX, diffY)
		if lenDiff <= 1e-12 {
			continue
		}
		midX := 0.5 * (v1[0] + vj[0])
		midY := 0.5 * (v1[1] + vj[1])
		d := (midX*diffX + midY*diffY) / lenDiff
		if d < minEdge {
			minEdge = d
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}
	return mediatexpack.Clamp01(minEdge * 2.0), mediatexpack.Clamp01(math.Sqrt(minDistSq)), coords[bestIdx][0], coords[bestIdx][1]
}

func evalPBRMaterial(mat PBRMaterial, u, v float64, scale int, seed uint64) pbrSample {
	switch mat {
	case PBRMaterialBrick:
		return evalPBRBrick(u, v, scale, seed)
	case PBRMaterialCobblestone:
		return evalPBRCobblestone(u, v, scale, seed)
	case PBRMaterialWoodPlanks:
		return evalPBRWoodPlanks(u, v, scale, seed)
	case PBRMaterialBark:
		return evalPBRBark(u, v, scale, seed)
	case PBRMaterialConcrete:
		return evalPBRConcrete(u, v, scale, seed)
	case PBRMaterialAsphalt:
		return evalPBRAsphalt(u, v, scale, seed)
	case PBRMaterialMetalPlate:
		return evalPBRMetalPlate(u, v, scale, seed)
	case PBRMaterialRust:
		return evalPBRRust(u, v, scale, seed)
	case PBRMaterialFabric:
		return evalPBRFabric(u, v, scale, seed)
	case PBRMaterialSand:
		return evalPBRSand(u, v, scale, seed)
	case PBRMaterialSnow:
		return evalPBRSnow(u, v, scale, seed)
	case PBRMaterialMud:
		return evalPBRMud(u, v, scale, seed)
	case PBRMaterialMarble:
		return evalPBRMarble(u, v, scale, seed)
	case PBRMaterialCeramicTile:
		return evalPBRCeramicTile(u, v, scale, seed)
	case PBRMaterialSciFiHull:
		return evalPBRSciFiHull(u, v, scale, seed)
	case PBRMaterialGrassGround:
		return evalPBRGrassGround(u, v, scale, seed)
	default:
		return pbrSample{r: 0.5, g: 0.5, b: 0.5, h: 0.5, ao: 1.0, rough: 0.5, metal: 0.0}
	}
}

// ============================================================================
// 1. BRICK: running-bond clay bricks + recessed sandy mortar + micro-pitting
// ============================================================================
func evalPBRBrick(u, v float64, scale int, seed uint64) pbrSample {
	rows := 8 * scale // even row count ensures exact Y wrap of running-bond stagger
	cols := 4 * scale

	// Subtle periodic edge wobble so brick edges feel hand-laid.
	wobbleU := (mediatrimsheet.EvalFBM2D(u, v, 8*scale, 3, seed^0x1101) - 0.5) * 0.012
	wobbleV := (mediatrimsheet.EvalFBM2D(u, v, 8*scale, 3, seed^0x1102) - 0.5) * 0.012

	vy := (v + wobbleV) * float64(rows)
	rowIdx := mediatrimsheet.ModPos(int(math.Floor(vy)), rows)
	fv := vy - math.Floor(vy)

	stagger := 0.0
	if rowIdx&1 == 1 {
		stagger = 0.5
	}
	ux := (u+wobbleU)*float64(cols) + stagger
	colIdx := mediatrimsheet.ModPos(int(math.Floor(ux)), cols)
	fu := ux - math.Floor(ux)

	// Mortar joint bevel profile.
	mortarU := 0.045
	mortarV := 0.085
	bevelU := mediatrimsheet.Smoothstep(mortarU, mortarU+0.05, fu) * mediatrimsheet.Smoothstep(1.0-mortarU, 1.0-mortarU-0.05, fu)
	bevelV := mediatrimsheet.Smoothstep(mortarV, mortarV+0.08, fv) * mediatrimsheet.Smoothstep(1.0-mortarV, 1.0-mortarV-0.08, fv)
	brickMask := bevelU * bevelV

	grain := mediatrimsheet.EvalFBM2D(u, v, 16*scale, 4, seed^0x1103)
	pits := mediatrimsheet.EvalRidged2D(u, v, 24*scale, 3, seed^0x1104)
	pitMask := mediatrimsheet.Smoothstep(0.72, 0.94, pits)

	h1 := mediatrimsheet.HashFloat(uint64(colIdx), uint64(rowIdx)*17+1, seed)
	h2 := mediatrimsheet.HashFloat(uint64(colIdx), uint64(rowIdx)*17+2, seed)
	h3 := mediatrimsheet.HashFloat(uint64(colIdx), uint64(rowIdx)*17+3, seed)

	// Per-brick clay hue variation (terracotta, burnt red, warm brown).
	brickR := (0.48 + 0.16*h1) * (0.86 + 0.22*grain) * (1.0 - 0.18*pitMask)
	brickG := (0.21 + 0.08*h2) * (0.86 + 0.22*grain) * (1.0 - 0.18*pitMask)
	brickB := (0.14 + 0.05*h3) * (0.86 + 0.22*grain) * (1.0 - 0.18*pitMask)

	// Sandy recessed mortar.
	mortarGrain := mediatrimsheet.EvalFBM2D(u, v, 24*scale, 3, seed^0x1105)
	mortarR := 0.56 + 0.12*mortarGrain
	mortarG := 0.53 + 0.11*mortarGrain
	mortarB := 0.46 + 0.10*mortarGrain

	brickH := 0.68 + 0.12*h3 + (grain-0.5)*0.07 - 0.10*pitMask
	mortarH := 0.18 + 0.08*mortarGrain

	h := mediatrimsheet.Lerp(mortarH, brickH, brickMask)
	ao := mediatrimsheet.Lerp(0.46+0.12*mortarGrain, 0.96-0.14*pitMask, mediatrimsheet.Smoothstep(0.05, 0.75, brickMask))
	rough := mediatrimsheet.Lerp(0.92-0.05*mortarGrain, 0.74+0.12*(1.0-grain)+0.08*pitMask, brickMask)

	return pbrSample{
		r:     mediatrimsheet.Lerp(mortarR, brickR, brickMask),
		g:     mediatrimsheet.Lerp(mortarG, brickG, brickMask),
		b:     mediatrimsheet.Lerp(mortarB, brickB, brickMask),
		h:     h,
		ao:    ao,
		rough: rough,
		metal: 0.0,
	}
}

// ============================================================================
// 2. COBBLESTONE: Voronoi rounded cobblestones + dark soil crevices
// ============================================================================
func evalPBRCobblestone(u, v float64, scale int, seed uint64) pbrSample {
	period := 6 * scale
	warpU := (mediatrimsheet.EvalFBM2D(u, v, 6*scale, 3, seed^0x2201) - 0.5) * 0.025
	warpV := (mediatrimsheet.EvalFBM2D(u, v, 6*scale, 3, seed^0x2202) - 0.5) * 0.025

	edgeDist, centerDist, cx, cy := evalVoronoiCell2D(u+warpU, v+warpV, period, seed^0x2203)

	stoneMask := mediatrimsheet.Smoothstep(0.07, 0.24, edgeDist)
	dome := math.Sqrt(mediatexpack.Clamp01(1.0 - centerDist*centerDist*0.65))

	rockNoise := mediatrimsheet.EvalFBM2D(u, v, 14*scale, 4, seed^0x2204)
	soilNoise := mediatrimsheet.EvalFBM2D(u, v, 20*scale, 3, seed^0x2205)

	tone := mediatrimsheet.HashFloat(uint64(cx), uint64(cy)*23+1, seed)
	warmth := mediatrimsheet.HashFloat(uint64(cx), uint64(cy)*23+2, seed)
	elev := mediatrimsheet.HashFloat(uint64(cx), uint64(cy)*23+3, seed)

	// Varied granite / slate / warm-gray cobblestones.
	baseL := 0.30 + 0.26*tone
	stoneR := (baseL + 0.05*(warmth-0.5)) * (0.85 + 0.25*rockNoise)
	stoneG := baseL * (0.85 + 0.25*rockNoise)
	stoneB := (baseL - 0.04*(warmth-0.5)) * (0.85 + 0.25*rockNoise)

	soilR := 0.14 + 0.08*soilNoise
	soilG := 0.12 + 0.07*soilNoise
	soilB := 0.09 + 0.05*soilNoise

	stoneH := 0.42 + 0.26*dome + 0.16*elev + (rockNoise-0.5)*0.08
	soilH := 0.10 + 0.08*soilNoise

	h := mediatrimsheet.Lerp(soilH, stoneH, stoneMask)
	ao := mediatrimsheet.Lerp(0.32+0.12*soilNoise, 0.84+0.16*dome, stoneMask)
	rough := mediatrimsheet.Lerp(0.92-0.06*soilNoise, 0.56+0.18*(1.0-rockNoise), stoneMask)

	return pbrSample{
		r:     mediatrimsheet.Lerp(soilR, stoneR, stoneMask),
		g:     mediatrimsheet.Lerp(soilG, stoneG, stoneMask),
		b:     mediatrimsheet.Lerp(soilB, stoneB, stoneMask),
		h:     h,
		ao:    ao,
		rough: rough,
		metal: 0.0,
	}
}

// ============================================================================
// 3. WOOD-PLANKS: staggered hardwood planks + anisotropic grain + nails + seams
// ============================================================================
func evalPBRWoodPlanks(u, v float64, scale int, seed uint64) pbrSample {
	rows := 6 * scale // even row count for exact Y periodicity
	cols := 2 * scale

	vy := v * float64(rows)
	rowIdx := mediatrimsheet.ModPos(int(math.Floor(vy)), rows)
	fv := vy - math.Floor(vy)

	stagger := 0.0
	if rowIdx&1 == 1 {
		stagger = 0.5
	}
	ux := u*float64(cols) + stagger
	colIdx := mediatrimsheet.ModPos(int(math.Floor(ux)), cols)
	fu := ux - math.Floor(ux)

	// Chamfered plank seams.
	seamU := mediatrimsheet.Smoothstep(0.008, 0.025, fu) * mediatrimsheet.Smoothstep(0.992, 0.975, fu)
	seamV := mediatrimsheet.Smoothstep(0.025, 0.075, fv) * mediatrimsheet.Smoothstep(0.975, 0.925, fv)
	plankMask := seamU * seamV

	// Anisotropic hardwood grain along U.
	plankSeed := seed ^ mediatrimsheet.HashUint64(uint64(colIdx), uint64(rowIdx), 0x3301)
	warp := mediatrimsheet.EvalFBMAniso(u, v, 2*scale, 8*scale, 4, plankSeed^0x3302)
	fineGrain := mediatrimsheet.EvalFBMAniso(u, v, 4*scale, 36*scale, 3, plankSeed^0x3303)
	ringPhase := 2.0*math.Pi*(v*float64(rows)*2.0) + (warp-0.5)*5.5
	rings := 0.5 + 0.5*math.Sin(ringPhase)
	grain := mediatexpack.Clamp01(rings*0.58 + fineGrain*0.42)

	tone := mediatrimsheet.HashFloat(uint64(colIdx), uint64(rowIdx)*19+1, seed)
	warm := mediatrimsheet.HashFloat(uint64(colIdx), uint64(rowIdx)*19+2, seed)

	// Rich oak/walnut hardwood palette.
	darkR, darkG, darkB := 0.24+0.06*warm, 0.14+0.04*tone, 0.07+0.02*tone
	lightR, lightG, lightB := 0.50+0.10*warm, 0.33+0.07*tone, 0.17+0.04*tone
	woodR := mediatrimsheet.Lerp(darkR, lightR, grain)
	woodG := mediatrimsheet.Lerp(darkG, lightG, grain)
	woodB := mediatrimsheet.Lerp(darkB, lightB, grain)

	seamR, seamG, seamB := 0.08, 0.05, 0.03

	r := mediatrimsheet.Lerp(seamR, woodR, plankMask)
	g := mediatrimsheet.Lerp(seamG, woodG, plankMask)
	b := mediatrimsheet.Lerp(seamB, woodB, plankMask)
	h := mediatrimsheet.Lerp(0.14, 0.64+0.12*grain+0.05*tone, plankMask)
	ao := mediatrimsheet.Lerp(0.30, 0.88+0.12*grain, plankMask)
	rough := mediatrimsheet.Lerp(0.92, 0.58+0.16*(1.0-grain), plankMask)
	metal := 0.0

	// Nail heads near both ends of each plank (aspect-corrected circular heads).
	aspect := float64(rows) / float64(cols) // ~3.0
	for _, nx := range []float64{0.055, 0.945} {
		for _, ny := range []float64{0.26, 0.74} {
			dx := (fu - nx) * aspect
			dy := fv - ny
			d := math.Hypot(dx, dy)
			if d < 0.065 {
				nailMask := mediatrimsheet.Smoothstep(0.065, 0.042, d)
				dome := math.Sqrt(mediatexpack.Clamp01(1.0 - (d/0.055)*(d/0.055)))
				r = mediatrimsheet.Lerp(r, 0.20+0.08*dome, nailMask)
				g = mediatrimsheet.Lerp(g, 0.20+0.08*dome, nailMask)
				b = mediatrimsheet.Lerp(b, 0.22+0.08*dome, nailMask)
				h = mediatrimsheet.Lerp(h, 0.58+0.14*dome, nailMask)
				ao = mediatrimsheet.Lerp(ao, 0.62+0.25*dome, nailMask)
				rough = mediatrimsheet.Lerp(rough, 0.48, nailMask)
				metal = mediatrimsheet.Lerp(metal, 0.72, nailMask)
			}
		}
	}

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: metal}
}

// ============================================================================
// 4. BARK: deep vertical furrowed tree bark ridges + moss flecks
// ============================================================================
func evalPBRBark(u, v float64, scale int, seed uint64) pbrSample {
	warpU := (mediatrimsheet.EvalFBMAniso(u, v, 4*scale, 2*scale, 3, seed^0x4401) - 0.5) * 0.06
	warpV := (mediatrimsheet.EvalFBMAniso(u, v, 4*scale, 2*scale, 3, seed^0x4402) - 0.5) * 0.03

	furrows := mediatrimsheet.EvalRidgedAniso(u+warpU, v+warpV, 10*scale, 3*scale, 4, seed^0x4403)
	scales := mediatrimsheet.EvalFBMAniso(u+warpU*0.5, v+warpV, 16*scale, 6*scale, 4, seed^0x4404)
	micro := mediatrimsheet.EvalFBM2D(u, v, 24*scale, 3, seed^0x4405)

	ridgeH := mediatexpack.Clamp01(furrows*0.68 + scales*0.24 + micro*0.08)
	creviceMask := 1.0 - mediatrimsheet.Smoothstep(0.22, 0.58, ridgeH)

	// Deep brown-gray bark crevices to warmer weathered bark ridges.
	crevR, crevG, crevB := 0.11, 0.08, 0.06
	barkR := (0.28 + 0.14*scales) * (0.85 + 0.25*micro)
	barkG := (0.21 + 0.11*scales) * (0.85 + 0.25*micro)
	barkB := (0.15 + 0.08*scales) * (0.85 + 0.25*micro)

	r := mediatrimsheet.Lerp(barkR, crevR, creviceMask)
	g := mediatrimsheet.Lerp(barkG, crevG, creviceMask)
	b := mediatrimsheet.Lerp(barkB, crevB, creviceMask)

	// Moss flecks clinging to sheltered mid-crevices.
	mossNoise := mediatrimsheet.EvalFBM2D(u, v, 6*scale, 4, seed^0x4406)
	mossMask := mediatrimsheet.Smoothstep(0.62, 0.78, mossNoise) * mediatrimsheet.Smoothstep(0.12, 0.42, ridgeH) * (1.0 - mediatrimsheet.Smoothstep(0.55, 0.78, ridgeH))
	mossR := 0.16 + 0.08*micro
	mossG := 0.30 + 0.14*micro
	mossB := 0.10 + 0.05*micro

	r = mediatrimsheet.Lerp(r, mossR, mossMask*0.85)
	g = mediatrimsheet.Lerp(g, mossG, mossMask*0.85)
	b = mediatrimsheet.Lerp(b, mossB, mossMask*0.85)

	h := mediatexpack.Clamp01(0.12 + 0.80*ridgeH + 0.04*mossMask)
	ao := mediatexpack.Clamp01(0.32 + 0.66*mediatrimsheet.Smoothstep(0.18, 0.72, ridgeH))
	rough := mediatexpack.Clamp01(0.84 + 0.12*(1.0-micro) + 0.04*mossMask)

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}

// ============================================================================
// 5. CONCRETE: poured architectural concrete + form seams + aggregate speckles
// ============================================================================
func evalPBRConcrete(u, v float64, scale int, seed uint64) pbrSample {
	panels := 2 * scale
	pu := u * float64(panels)
	pv := v * float64(panels)
	fu := pu - math.Floor(pu)
	fv := pv - math.Floor(pv)

	macro := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 4, seed^0x5501)
	mid := mediatrimsheet.EvalFBM2D(u, v, 12*scale, 4, seed^0x5502)
	speckle := mediatrimsheet.EvalFBM2D(u, v, 32*scale, 3, seed^0x5503)
	pores := mediatrimsheet.EvalRidged2D(u, v, 28*scale, 3, seed^0x5504)
	poreMask := mediatrimsheet.Smoothstep(0.80, 0.95, pores)

	// Subtle formwork panel seams.
	seamU := mediatrimsheet.Smoothstep(0.004, 0.014, fu) * mediatrimsheet.Smoothstep(0.996, 0.986, fu)
	seamV := mediatrimsheet.Smoothstep(0.004, 0.014, fv) * mediatrimsheet.Smoothstep(0.996, 0.986, fv)
	panelMask := seamU * seamV

	// Formwork tie-rod recessed dimples near corners of each poured panel.
	tieRecess := 0.0
	for _, tx := range []float64{0.18, 0.82} {
		for _, ty := range []float64{0.25, 0.75} {
			d := math.Hypot(fu-tx, fv-ty)
			if d < 0.032 {
				tieRecess = math.Max(tieRecess, mediatrimsheet.Smoothstep(0.032, 0.012, d))
			}
		}
	}

	base := 0.48 + 0.14*macro + 0.07*(mid-0.5) + 0.05*(speckle-0.5)
	base *= mediatrimsheet.Lerp(0.72, 1.0, panelMask) * (1.0 - 0.24*tieRecess) * (1.0 - 0.16*poreMask)

	h := 0.56 + 0.08*(macro-0.5) + 0.05*(mid-0.5) - 0.16*(1.0-panelMask) - 0.18*tieRecess - 0.08*poreMask
	ao := mediatrimsheet.Lerp(0.58, 0.96, panelMask) * (1.0 - 0.30*tieRecess) * (1.0 - 0.15*poreMask)
	rough := 0.76 + 0.14*(1.0-macro) + 0.06*poreMask + 0.05*(1.0-panelMask)

	return pbrSample{
		r:     base * 1.01,
		g:     base * 1.00,
		b:     base * 0.97,
		h:     h,
		ao:    ao,
		rough: rough,
		metal: 0.0,
	}
}

// ============================================================================
// 6. ASPHALT: coarse dark bitumen aggregate + subtle cracks + wear sheen
// ============================================================================
func evalPBRAsphalt(u, v float64, scale int, seed uint64) pbrSample {
	coarse := mediatrimsheet.EvalVoronoi2D(u, v, 24*scale, seed^0x6601)
	fine := mediatrimsheet.EvalFBM2D(u, v, 32*scale, 3, seed^0x6602)
	macro := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 4, seed^0x6603)

	// Subtle meandering cracks via domain-warped ridged noise.
	warpU := (mediatrimsheet.EvalFBM2D(u, v, 4*scale, 3, seed^0x6604) - 0.5) * 0.08
	warpV := (mediatrimsheet.EvalFBM2D(u, v, 4*scale, 3, seed^0x6605) - 0.5) * 0.08
	crackField := mediatrimsheet.EvalRidged2D(u+warpU, v+warpV, 3*scale, 3, seed^0x6606)
	crackMask := mediatrimsheet.Smoothstep(0.86, 0.95, crackField)

	// Aggregate mineral flecks (lighter tiny stone chips embedded in dark bitumen).
	chipMask := mediatrimsheet.Smoothstep(0.68, 0.88, fine*0.65+(1.0-coarse)*0.35)

	// Tire-wear sheen bands (anisotropic low-frequency smoother patches).
	wearSheen := mediatrimsheet.Smoothstep(0.45, 0.78, mediatrimsheet.EvalFBMAniso(u, v, 2*scale, 4*scale, 3, seed^0x6607))

	bitumen := 0.11 + 0.06*macro + 0.04*fine
	r := mediatrimsheet.Lerp(bitumen, 0.30+0.08*fine, chipMask*0.55)
	g := mediatrimsheet.Lerp(bitumen, 0.30+0.07*fine, chipMask*0.55)
	b := mediatrimsheet.Lerp(bitumen*1.06, 0.29+0.06*fine, chipMask*0.55)

	r *= 1.0 - 0.70*crackMask
	g *= 1.0 - 0.70*crackMask
	b *= 1.0 - 0.70*crackMask

	h := 0.46 + 0.14*(1.0-coarse) + 0.06*(fine-0.5) - 0.32*crackMask
	ao := (0.78 + 0.20*(1.0-coarse)) * (1.0 - 0.62*crackMask)
	rough := mediatrimsheet.Lerp(0.84+0.10*(1.0-fine), 0.58+0.10*(1.0-fine), wearSheen*0.7)
	rough = mediatrimsheet.Lerp(rough, 0.95, crackMask)

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}

// ============================================================================
// 7. METAL-PLATE: brushed industrial steel panels + beveled seams + corner rivets
// ============================================================================
func evalPBRMetalPlate(u, v float64, scale int, seed uint64) pbrSample {
	panels := 2 * scale
	pu := u * float64(panels)
	pv := v * float64(panels)
	px := mediatrimsheet.ModPos(int(math.Floor(pu)), panels)
	py := mediatrimsheet.ModPos(int(math.Floor(pv)), panels)
	fu := pu - math.Floor(pu)
	fv := pv - math.Floor(pv)

	// Brushed steel directional micro-grain.
	brush := mediatrimsheet.EvalFBMAniso(u, v, 4*scale, 32*scale, 3, seed^0x7701)
	smudge := mediatrimsheet.EvalFBM2D(u, v, 6*scale, 3, seed^0x7702)
	panelTone := 0.92 + 0.14*mediatrimsheet.HashFloat(uint64(px), uint64(py)*13+1, seed)

	bevelU := mediatrimsheet.Smoothstep(0.012, 0.048, fu) * mediatrimsheet.Smoothstep(0.988, 0.952, fu)
	bevelV := mediatrimsheet.Smoothstep(0.012, 0.048, fv) * mediatrimsheet.Smoothstep(0.988, 0.952, fv)
	plate := bevelU * bevelV

	h := 0.20 + 0.52*plate + (brush-0.5)*0.018
	ao := 0.38 + 0.62*plate
	rough := 0.30 + 0.12*(1.0-brush) + 0.08*(1.0-smudge) + 0.18*(1.0-plate)
	metal := mediatrimsheet.Lerp(0.55, 0.90, plate)
	shade := panelTone * (0.88 + 0.18*brush) * (0.90 + 0.14*smudge) * mediatrimsheet.Lerp(0.35, 1.0, plate)

	// 4 corner hemispherical rivets per panel.
	for _, rx := range []float64{0.10, 0.90} {
		for _, ry := range []float64{0.10, 0.90} {
			d := math.Hypot(fu-rx, fv-ry)
			if d < 0.048 {
				if d < 0.032 {
					rn := d / 0.032
					dome := math.Sqrt(mediatexpack.Clamp01(1.0 - rn*rn))
					h = 0.68 + 0.24*dome
					ao = mediatrimsheet.Lerp(0.60, 1.0, dome)
					shade = 0.98 + 0.16*dome
					rough = 0.24 + 0.10*(1.0-dome)
					metal = 0.94
				} else {
					seat := mediatrimsheet.Smoothstep(0.048, 0.032, d)
					h = mediatrimsheet.Lerp(h, 0.50, seat*0.65)
					ao = mediatrimsheet.Lerp(ao, 0.45, seat*0.75)
					shade = mediatrimsheet.Lerp(shade, 0.52, seat*0.6)
				}
			}
		}
	}

	return pbrSample{
		r:     0.54 * shade,
		g:     0.57 * shade,
		b:     0.62 * shade,
		h:     h,
		ao:    ao,
		rough: rough,
		metal: metal,
	}
}

// ============================================================================
// 8. RUST: oxidized flaking iron rust patches over bare steel (metallic separation)
// ============================================================================
func evalPBRRust(u, v float64, scale int, seed uint64) pbrSample {
	warpU := (mediatrimsheet.EvalFBM2D(u, v, 4*scale, 3, seed^0x8801) - 0.5) * 0.10
	warpV := (mediatrimsheet.EvalFBM2D(u, v, 4*scale, 3, seed^0x8802) - 0.5) * 0.10

	rustField := mediatrimsheet.EvalFBM2D(u+warpU, v+warpV, 3*scale, 5, seed^0x8803)
	flakes := mediatrimsheet.EvalRidged2D(u, v, 14*scale, 4, seed^0x8804)
	detail := mediatrimsheet.EvalFBM2D(u, v, 24*scale, 3, seed^0x8805)
	brush := mediatrimsheet.EvalFBMAniso(u, v, 4*scale, 28*scale, 3, seed^0x8806)

	// Sharp transition between bare steel and oxidized flaking rust.
	rustMask := mediatrimsheet.Smoothstep(0.42, 0.56, rustField+(flakes-0.5)*0.12)

	// Bare steel substrate.
	steelShade := 0.86 + 0.22*brush
	steelR := 0.48 * steelShade
	steelG := 0.51 * steelShade
	steelB := 0.55 * steelShade
	steelH := 0.46 + 0.04*brush
	steelRough := 0.30 + 0.14*(1.0-brush)
	steelMetal := 0.90

	// Oxidized iron rust (dark umber crusts to bright burnt-orange flakes).
	oxideMix := mediatexpack.Clamp01(detail*0.65 + flakes*0.35)
	rustR := mediatrimsheet.Lerp(0.24, 0.58, oxideMix)
	rustG := mediatrimsheet.Lerp(0.09, 0.24, oxideMix)
	rustB := mediatrimsheet.Lerp(0.04, 0.08, oxideMix)
	rustH := 0.52 + 0.26*flakes + 0.08*(detail-0.5)
	rustRough := 0.80 + 0.15*(1.0-detail)
	rustMetal := 0.02

	return pbrSample{
		r:     mediatrimsheet.Lerp(steelR, rustR, rustMask),
		g:     mediatrimsheet.Lerp(steelG, rustG, rustMask),
		b:     mediatrimsheet.Lerp(steelB, rustB, rustMask),
		h:     mediatrimsheet.Lerp(steelH, rustH, rustMask),
		ao:    mediatrimsheet.Lerp(0.92, 0.62+0.30*flakes, rustMask),
		rough: mediatrimsheet.Lerp(steelRough, rustRough, rustMask),
		metal: mediatrimsheet.Lerp(steelMetal, rustMetal, rustMask),
	}
}

// ============================================================================
// 9. FABRIC: crisscross woven linen/canvas warp-and-weft threads
// ============================================================================
func evalPBRFabric(u, v float64, scale int, seed uint64) pbrSample {
	threads := 16 * scale // even count for exact plain-weave periodicity

	tu := u * float64(threads)
	tv := v * float64(threads)
	ix := mediatrimsheet.ModPos(int(math.Floor(tu)), threads)
	iy := mediatrimsheet.ModPos(int(math.Floor(tv)), threads)
	fu := tu - math.Floor(tu)
	fv := tv - math.Floor(tv)

	// Smooth cylindrical thread cross-sections.
	warpCross := math.Sin(math.Pi * fu) // vertical thread along V
	weftCross := math.Sin(math.Pi * fv) // horizontal thread along U

	// Plain-weave over/under alternation.
	warpOver := (ix+iy)&1 == 0
	var warpArch, weftArch float64
	if warpOver {
		warpArch = 0.55 + 0.45*math.Sin(math.Pi*fv)
		weftArch = 0.25 + 0.30*math.Cos(math.Pi*(fu-0.5))
	} else {
		weftArch = 0.55 + 0.45*math.Sin(math.Pi*fu)
		warpArch = 0.25 + 0.30*math.Cos(math.Pi*(fv-0.5))
	}

	warpH := warpCross * warpArch
	weftH := weftCross * weftArch

	isWarp := warpH >= weftH
	threadH := math.Max(warpH, weftH)

	// Fine fiber variation along thread axis + subtle slubbing.
	fiber := mediatrimsheet.EvalFBM2D(u, v, 32*scale, 3, seed^0x9901)
	macro := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 3, seed^0x9902)

	// Natural woven linen/canvas tones (slight warp vs weft tonal shift).
	var tr, tg, tb float64
	if isWarp {
		tVar := 0.94 + 0.12*mediatrimsheet.HashFloat(uint64(ix), 1, seed)
		tr, tg, tb = 0.68*tVar, 0.62*tVar, 0.52*tVar
	} else {
		tVar := 0.94 + 0.12*mediatrimsheet.HashFloat(uint64(iy), 2, seed)
		tr, tg, tb = 0.63*tVar, 0.57*tVar, 0.48*tVar
	}
	shade := (0.88 + 0.18*fiber) * (0.92 + 0.14*macro) * (0.55 + 0.45*threadH)

	h := mediatexpack.Clamp01(0.14 + 0.76*threadH + (fiber-0.5)*0.05)
	ao := mediatexpack.Clamp01(0.42 + 0.58*mediatrimsheet.Smoothstep(0.15, 0.80, threadH))
	rough := mediatexpack.Clamp01(0.84 + 0.12*(1.0-fiber))

	return pbrSample{
		r:     tr * shade,
		g:     tg * shade,
		b:     tb * shade,
		h:     h,
		ao:    ao,
		rough: rough,
		metal: 0.0,
	}
}

// ============================================================================
// 10. SAND: wind-blown desert sand ripples + fine granular sparkle
// ============================================================================
func evalPBRSand(u, v float64, scale int, seed uint64) pbrSample {
	warp := mediatrimsheet.EvalFBM2D(u, v, 3*scale, 4, seed^0xaa01)
	grain := mediatrimsheet.EvalFBM2D(u, v, 48*scale, 3, seed^0xaa02)
	sparkleNoise := mediatrimsheet.EvalRidged2D(u, v, 64*scale, 2, seed^0xaa03)

	// Exact integer-periodic wind ripples across [0,1)^2.
	phase := 2.0*math.Pi*(u*float64(6*scale)+v*float64(2*scale)) + (warp-0.5)*3.4
	// Asymmetric dune ripple profile (sharper crest, gentler trough).
	s := math.Sin(phase) + 0.22*math.Sin(2.0*phase-0.6)
	ripple := mediatexpack.Clamp01(0.5 + 0.42*s)

	sparkle := mediatrimsheet.Smoothstep(0.86, 0.97, sparkleNoise)

	// Warm golden desert sand.
	r := mediatrimsheet.Lerp(0.70, 0.86, ripple)*(0.92+0.14*grain) + 0.08*sparkle
	g := mediatrimsheet.Lerp(0.57, 0.74, ripple)*(0.92+0.14*grain) + 0.08*sparkle
	b := mediatrimsheet.Lerp(0.38, 0.52, ripple)*(0.92+0.14*grain) + 0.07*sparkle

	h := mediatexpack.Clamp01(0.20 + 0.68*ripple + (grain-0.5)*0.06)
	ao := mediatexpack.Clamp01(0.74 + 0.26*ripple)
	rough := mediatrimsheet.Lerp(0.84-0.08*ripple+(0.5-grain)*0.08, 0.40, sparkle)

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}

// ============================================================================
// 11. SNOW: drifted crisp snow mounds + subtle icy specular crust
// ============================================================================
func evalPBRSnow(u, v float64, scale int, seed uint64) pbrSample {
	drifts := mediatrimsheet.EvalFBMAniso(u, v, 3*scale, 6*scale, 4, seed^0xbb01)
	fine := mediatrimsheet.EvalFBM2D(u, v, 24*scale, 3, seed^0xbb02)
	crust := mediatrimsheet.EvalFBM2D(u, v, 8*scale, 3, seed^0xbb03)
	glint := mediatrimsheet.Smoothstep(0.88, 0.98, mediatrimsheet.EvalRidged2D(u, v, 56*scale, 2, seed^0xbb04))

	// Icy wind-crusted sheen on higher drift crests.
	iceMask := mediatrimsheet.Smoothstep(0.52, 0.78, drifts*0.6+crust*0.4)

	// Cool white snow with subtle pale-blue tint in hollows.
	r := mediatrimsheet.Lerp(0.82, 0.96, drifts)*(0.96+0.06*fine) + 0.04*glint
	g := mediatrimsheet.Lerp(0.87, 0.98, drifts)*(0.96+0.06*fine) + 0.04*glint
	b := mediatrimsheet.Lerp(0.94, 1.00, drifts)*(0.96+0.06*fine) + 0.04*glint

	h := mediatexpack.Clamp01(0.24 + 0.64*drifts + (fine-0.5)*0.05)
	ao := mediatexpack.Clamp01(0.80 + 0.20*drifts)
	rough := mediatrimsheet.Lerp(0.72-0.08*fine, 0.30+0.10*(1.0-crust), iceMask)
	rough = mediatrimsheet.Lerp(rough, 0.12, glint)

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}

// ============================================================================
// 12. MUD: wet dark soil + puddle low-roughness sheen + pebble inclusions
// ============================================================================
func evalPBRMud(u, v float64, scale int, seed uint64) pbrSample {
	soil := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 5, seed^0xcc01)
	lumps := mediatrimsheet.EvalFBM2D(u, v, 14*scale, 4, seed^0xcc02)

	// Scattered small rounded pebbles via periodic Voronoi.
	edgeDist, centerDist, px, py := evalVoronoiCell2D(u, v, 10*scale, seed^0xcc03)
	hasPebble := mediatrimsheet.HashFloat(uint64(px), uint64(py)*29+1, seed) > 0.74
	pebbleMask := 0.0
	pebbleDome := 0.0
	if hasPebble {
		pebbleMask = mediatrimsheet.Smoothstep(0.22, 0.38, edgeDist) * mediatrimsheet.Smoothstep(0.45, 0.18, centerDist)
		pebbleDome = math.Sqrt(mediatexpack.Clamp01(1.0 - (centerDist/0.45)*(centerDist/0.45)))
	}

	rawH := mediatexpack.Clamp01(0.16 + 0.62*soil + 0.16*(lumps-0.5))
	const waterLevel = 0.38
	puddleMask := 1.0 - mediatrimsheet.Smoothstep(waterLevel-0.03, waterLevel+0.03, rawH)

	// Dark wet loam soil.
	soilR := (0.19 + 0.10*lumps) * (0.72 + 0.34*soil)
	soilG := (0.14 + 0.07*lumps) * (0.72 + 0.34*soil)
	soilB := (0.09 + 0.05*lumps) * (0.72 + 0.34*soil)

	// Darker reflective water puddles.
	pudR, pudG, pudB := 0.08, 0.07, 0.05

	r := mediatrimsheet.Lerp(soilR, pudR, puddleMask)
	g := mediatrimsheet.Lerp(soilG, pudG, puddleMask)
	b := mediatrimsheet.Lerp(soilB, pudB, puddleMask)
	h := math.Max(rawH, waterLevel*puddleMask+rawH*(1.0-puddleMask))
	ao := mediatrimsheet.Lerp(0.68+0.30*soil, 0.85, puddleMask)
	rough := mediatrimsheet.Lerp(0.46+0.20*mediatrimsheet.Smoothstep(waterLevel, 0.85, rawH), 0.10, puddleMask)

	if pebbleMask > 0.01 && puddleMask < 0.7 {
		pm := pebbleMask * (1.0 - puddleMask)
		pt := 0.30 + 0.18*mediatrimsheet.HashFloat(uint64(px), uint64(py)*29+2, seed)
		r = mediatrimsheet.Lerp(r, pt*1.02, pm)
		g = mediatrimsheet.Lerp(g, pt*0.98, pm)
		b = mediatrimsheet.Lerp(b, pt*0.90, pm)
		h = mediatrimsheet.Lerp(h, mediatexpack.Clamp01(h+0.18*pebbleDome), pm)
		rough = mediatrimsheet.Lerp(rough, 0.60, pm)
	}

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}

// ============================================================================
// 13. MARBLE: veined polished stone with low roughness & swirling mineral veins
// ============================================================================
func evalPBRMarble(u, v float64, scale int, seed uint64) pbrSample {
	warp1 := mediatrimsheet.EvalFBM2D(u, v, 3*scale, 5, seed^0xdd01)
	warp2 := mediatrimsheet.EvalFBM2D(u+0.27, v+0.41, 6*scale, 4, seed^0xdd02)

	// Primary swirling mineral veins (exact integer periods in U and V).
	phase := 2.0*math.Pi*(u*float64(2*scale)+v*float64(2*scale)) + (warp1-0.5)*7.5 + (warp2-0.5)*2.2
	vein := 1.0 - math.Abs(math.Sin(phase))
	primaryVein := math.Pow(mediatexpack.Clamp01(vein), 6.0)

	// Secondary fine capillary veins.
	phase2 := 2.0*math.Pi*(u*float64(4*scale)-v*float64(2*scale)) + (warp2-0.5)*6.0
	fineVein := math.Pow(mediatexpack.Clamp01(1.0-math.Abs(math.Sin(phase2))), 10.0) * 0.55

	veinMask := mediatexpack.Clamp01(primaryVein + fineVein)

	// Creamy Carrara marble base with cool slate-gray mineral veins.
	baseR := 0.87 + 0.06*warp1
	baseG := 0.86 + 0.06*warp1
	baseB := 0.84 + 0.06*warp1

	veinR := 0.34 + 0.08*warp2
	veinG := 0.36 + 0.08*warp2
	veinB := 0.40 + 0.08*warp2

	r := mediatrimsheet.Lerp(baseR, veinR, veinMask)
	g := mediatrimsheet.Lerp(baseG, veinG, veinMask)
	b := mediatrimsheet.Lerp(baseB, veinB, veinMask)

	// Polished stone: subtle micro-relief along mineral veins and very low roughness.
	h := mediatexpack.Clamp01(0.56 - 0.05*veinMask + 0.02*(warp2-0.5))
	ao := mediatexpack.Clamp01(0.95 - 0.08*veinMask)
	rough := mediatexpack.Clamp01(0.12 + 0.10*veinMask + 0.04*(1.0-warp2))

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}

// ============================================================================
// 14. CERAMIC-TILE: glossy square tiles + recessed matte grout lines
// ============================================================================
func evalPBRCeramicTile(u, v float64, scale int, seed uint64) pbrSample {
	tiles := 4 * scale
	tu := u * float64(tiles)
	tv := v * float64(tiles)
	tx := mediatrimsheet.ModPos(int(math.Floor(tu)), tiles)
	ty := mediatrimsheet.ModPos(int(math.Floor(tv)), tiles)
	fu := tu - math.Floor(tu)
	fv := tv - math.Floor(tv)

	const groutW = 0.032
	bevelU := mediatrimsheet.Smoothstep(groutW, groutW+0.035, fu) * mediatrimsheet.Smoothstep(1.0-groutW, 1.0-groutW-0.035, fu)
	bevelV := mediatrimsheet.Smoothstep(groutW, groutW+0.035, fv) * mediatrimsheet.Smoothstep(1.0-groutW, 1.0-groutW-0.035, fv)
	tileMask := bevelU * bevelV

	glaze := mediatrimsheet.EvalFBM2D(u, v, 8*scale, 3, seed^0xee01)
	groutGrain := mediatrimsheet.EvalFBM2D(u, v, 32*scale, 3, seed^0xee02)
	tileVar := 0.96 + 0.08*mediatrimsheet.HashFloat(uint64(tx), uint64(ty)*17+1, seed)

	// Clean off-white / pale-celadon glazed ceramic.
	tileR := 0.85 * tileVar * (0.98 + 0.04*glaze)
	tileG := 0.88 * tileVar * (0.98 + 0.04*glaze)
	tileB := 0.89 * tileVar * (0.98 + 0.04*glaze)

	groutR := 0.44 + 0.08*groutGrain
	groutG := 0.44 + 0.08*groutGrain
	groutB := 0.42 + 0.07*groutGrain

	h := mediatrimsheet.Lerp(0.20+0.05*groutGrain, 0.76+0.03*(glaze-0.5), tileMask)
	ao := mediatrimsheet.Lerp(0.50+0.10*groutGrain, 0.98, mediatrimsheet.Smoothstep(0.05, 0.75, tileMask))
	rough := mediatrimsheet.Lerp(0.88-0.05*groutGrain, 0.14+0.06*(1.0-glaze), tileMask)

	return pbrSample{
		r:     mediatrimsheet.Lerp(groutR, tileR, tileMask),
		g:     mediatrimsheet.Lerp(groutG, tileG, tileMask),
		b:     mediatrimsheet.Lerp(groutB, tileB, tileMask),
		h:     h,
		ao:    ao,
		rough: rough,
		metal: 0.0,
	}
}

// ============================================================================
// 15. SCIFI-HULL: modular paneling + micro-circuit grooves + metallic/matte contrast
// ============================================================================
func evalPBRSciFiHull(u, v float64, scale int, seed uint64) pbrSample {
	panels := 2 * scale
	pu := u * float64(panels)
	pv := v * float64(panels)
	px := mediatrimsheet.ModPos(int(math.Floor(pu)), panels)
	py := mediatrimsheet.ModPos(int(math.Floor(pv)), panels)
	fu := pu - math.Floor(pu)
	fv := pv - math.Floor(pv)

	brush := mediatrimsheet.EvalFBMAniso(u, v, 4*scale, 28*scale, 3, seed^0xff01)
	panelTone := 0.92 + 0.14*mediatrimsheet.HashFloat(uint64(px), uint64(py)*31+1, seed)

	// Primary beveled hull panel border.
	bevelU := mediatrimsheet.Smoothstep(0.018, 0.052, fu) * mediatrimsheet.Smoothstep(0.982, 0.948, fu)
	bevelV := mediatrimsheet.Smoothstep(0.018, 0.052, fv) * mediatrimsheet.Smoothstep(0.982, 0.948, fv)
	panelMask := bevelU * bevelV

	// Octagonal/chamfered inner tech inset groove.
	du := math.Abs(fu - 0.5)
	dv := math.Abs(fv - 0.5)
	octDist := math.Max(math.Max(du, dv), (du+dv)*0.72) - 0.30
	insetGroove := math.Exp(-math.Pow(octDist/0.014, 2.0))

	// Micro-circuit trace grooves on a fine 8*scale grid.
	cu := u * float64(8*scale)
	cv := v * float64(8*scale)
	cix := mediatrimsheet.ModPos(int(math.Floor(cu)), 8*scale)
	ciy := mediatrimsheet.ModPos(int(math.Floor(cv)), 8*scale)
	cfu := cu - math.Floor(cu)
	cfv := cv - math.Floor(cv)
	circuitMask := 0.0
	if mediatrimsheet.HashFloat(uint64(cix), uint64(ciy)*13+7, seed) > 0.58 {
		dLine := math.Min(math.Abs(cfu-0.5), math.Abs(cfv-0.5))
		circuitMask = mediatrimsheet.Smoothstep(0.06, 0.02, dLine) * mediatrimsheet.Smoothstep(0.5, 0.9, panelMask)
	}

	// Matte polymer seam vs metallic titanium hull plate.
	hullR := 0.36 * panelTone * (0.88 + 0.20*brush)
	hullG := 0.41 * panelTone * (0.88 + 0.20*brush)
	hullB := 0.48 * panelTone * (0.88 + 0.20*brush)

	matteR, matteG, matteB := 0.13, 0.14, 0.16

	r := mediatrimsheet.Lerp(matteR, hullR, panelMask)
	g := mediatrimsheet.Lerp(matteG, hullG, panelMask)
	b := mediatrimsheet.Lerp(matteB, hullB, panelMask)

	// Darken inset groove and tint micro-circuit traces with subtle cyan-steel contrast.
	r = mediatrimsheet.Lerp(r, matteR*0.9, insetGroove*0.85)
	g = mediatrimsheet.Lerp(g, matteG*0.9, insetGroove*0.85)
	b = mediatrimsheet.Lerp(b, matteB*0.9, insetGroove*0.85)

	r = mediatrimsheet.Lerp(r, 0.14, circuitMask*0.7)
	g = mediatrimsheet.Lerp(g, 0.46, circuitMask*0.7)
	b = mediatrimsheet.Lerp(b, 0.56, circuitMask*0.7)

	h := 0.20 + 0.58*panelMask - 0.22*insetGroove - 0.10*circuitMask + (brush-0.5)*0.015
	ao := (0.36 + 0.64*panelMask) * (1.0 - 0.48*insetGroove) * (1.0 - 0.25*circuitMask)
	rough := mediatrimsheet.Lerp(0.78, 0.30+0.12*(1.0-brush), panelMask)
	rough = mediatrimsheet.Lerp(rough, 0.72, insetGroove)
	rough = mediatrimsheet.Lerp(rough, 0.25, circuitMask)
	metal := mediatrimsheet.Lerp(0.18, 0.88, panelMask) * (1.0 - 0.55*insetGroove)

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: metal}
}

// ============================================================================
// 16. GRASS-GROUND: layered soil + clover/blade micro-texture for terrain base
// ============================================================================
func evalPBRGrassGround(u, v float64, scale int, seed uint64) pbrSample {
	patch := mediatrimsheet.EvalFBM2D(u, v, 3*scale, 4, seed^0x1601)
	soilNoise := mediatrimsheet.EvalFBM2D(u, v, 14*scale, 4, seed^0x1602)

	// Overlapping anisotropic grass blade layers at two complementary frequencies.
	bladesA := mediatrimsheet.EvalRidgedAniso(u, v, 24*scale, 8*scale, 3, seed^0x1603)
	bladesB := mediatrimsheet.EvalRidgedAniso(u+0.31, v+0.17, 10*scale, 28*scale, 3, seed^0x1604)
	bladeDensity := mediatexpack.Clamp01(bladesA*0.55 + bladesB*0.45)

	// Clover/leaf micro-clusters via periodic Voronoi.
	cloverEdge := mediatrimsheet.EvalVoronoiEdge2D(u, v, 16*scale, seed^0x1605)
	clover := mediatrimsheet.Smoothstep(0.18, 0.52, cloverEdge)

	// Coverage mask: rich meadow grass with occasional dark soil peeking through.
	grassMask := mediatrimsheet.Smoothstep(0.24, 0.52, patch*0.65+bladeDensity*0.45)

	// Soil layer.
	soilR := 0.22 + 0.08*soilNoise
	soilG := 0.16 + 0.06*soilNoise
	soilB := 0.10 + 0.04*soilNoise

	// Layered healthy meadow greens (yellow-green tips to deeper clover greens).
	lush := mediatexpack.Clamp01(bladeDensity*0.65 + clover*0.35)
	grassR := mediatrimsheet.Lerp(0.14, 0.32, lush) * (0.85 + 0.25*patch)
	grassG := mediatrimsheet.Lerp(0.26, 0.48, lush) * (0.85 + 0.25*patch)
	grassB := mediatrimsheet.Lerp(0.08, 0.17, lush) * (0.85 + 0.25*patch)

	r := mediatrimsheet.Lerp(soilR, grassR, grassMask)
	g := mediatrimsheet.Lerp(soilG, grassG, grassMask)
	b := mediatrimsheet.Lerp(soilB, grassB, grassMask)

	h := mediatrimsheet.Lerp(0.22+0.14*soilNoise, 0.46+0.38*bladeDensity+0.08*clover, grassMask)
	ao := mediatrimsheet.Lerp(0.56+0.18*soilNoise, 0.64+0.34*bladeDensity, grassMask)
	rough := mediatrimsheet.Lerp(0.90-0.06*soilNoise, 0.78+0.12*(1.0-lush), grassMask)

	return pbrSample{r: r, g: g, b: b, h: h, ao: ao, rough: rough, metal: 0.0}
}
