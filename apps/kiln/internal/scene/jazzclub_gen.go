package scene

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported procedural underground jazz club & speakeasy lounge prop presets for BuildJazzclub.
const (
	JazzclubTypeGrandPiano       = "grand-piano"
	JazzclubTypeUprightBassStand = "upright-bass-stand"
	JazzclubTypeDrumKitRiser     = "drum-kit-riser"
	JazzclubTypeVintageMicStand  = "vintage-mic-stand"
	JazzclubTypeVelvetBooth      = "velvet-booth"
	JazzclubTypeCocktailTable    = "cocktail-table"
	JazzclubTypeSpeakeasyBar     = "speakeasy-bar"
	JazzclubTypeJazzClubStage    = "jazz-club-stage"
)

// Supported material and lighting styles for BuildJazzclub.
const (
	JazzclubStyleBlueNoteIndigo = "blue-note-indigo"
	JazzclubStyleHarlemAmber    = "harlem-amber"
	JazzclubStyleVelvetCrimson  = "velvet-crimson"
	JazzclubStyleNoirBrass      = "noir-brass"
)

// Defaults for procedural jazz club asset generation.
const (
	DefaultJazzclubType  = JazzclubTypeGrandPiano
	DefaultJazzclubStyle = JazzclubStyleBlueNoteIndigo
	DefaultJazzclubSeed  = int64(1)
)

// JazzclubTypes returns all 8 supported jazz club prop presets in canonical order.
func JazzclubTypes() []string {
	return []string{
		JazzclubTypeGrandPiano,
		JazzclubTypeUprightBassStand,
		JazzclubTypeDrumKitRiser,
		JazzclubTypeVintageMicStand,
		JazzclubTypeVelvetBooth,
		JazzclubTypeCocktailTable,
		JazzclubTypeSpeakeasyBar,
		JazzclubTypeJazzClubStage,
	}
}

// JazzclubStyles returns all 4 supported jazz club styles in canonical order.
func JazzclubStyles() []string {
	return []string{
		JazzclubStyleBlueNoteIndigo,
		JazzclubStyleHarlemAmber,
		JazzclubStyleVelvetCrimson,
		JazzclubStyleNoirBrass,
	}
}

// JazzclubOptions configures procedural underground jazz club prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type JazzclubOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// JazzclubReport summarizes a generated procedural jazz club prop asset.
type JazzclubReport struct {
	Type        string   `json:"type"`
	Style       string   `json:"style"`
	Width       float64  `json:"width"`
	Depth       float64  `json:"depth"`
	Height      float64  `json:"height"`
	Seed        int64    `json:"seed"`
	Vertices    int      `json:"vertices"`
	Triangles   int      `json:"triangles"`
	Materials   []string `json:"materials"`
	Bounds      Box      `json:"bounds"`
	HasUVs      bool     `json:"hasUVs"`
	HasTangents bool     `json:"hasTangents"`
}

type jzzcDefaults struct {
	width  float64
	depth  float64
	height float64
}

func jzzcDefaultDims(preset string) (jzzcDefaults, bool) {
	switch preset {
	case JazzclubTypeGrandPiano:
		return jzzcDefaults{width: 1.56, depth: 2.15, height: 1.72}, true
	case JazzclubTypeUprightBassStand:
		return jzzcDefaults{width: 0.92, depth: 0.78, height: 1.98}, true
	case JazzclubTypeDrumKitRiser:
		return jzzcDefaults{width: 2.35, depth: 1.75, height: 1.52}, true
	case JazzclubTypeVintageMicStand:
		return jzzcDefaults{width: 0.48, depth: 0.48, height: 1.68}, true
	case JazzclubTypeVelvetBooth:
		return jzzcDefaults{width: 2.15, depth: 1.48, height: 1.38}, true
	case JazzclubTypeCocktailTable:
		return jzzcDefaults{width: 0.96, depth: 0.96, height: 1.06}, true
	case JazzclubTypeSpeakeasyBar:
		return jzzcDefaults{width: 3.10, depth: 1.45, height: 2.42}, true
	case JazzclubTypeJazzClubStage:
		return jzzcDefaults{width: 8.60, depth: 6.40, height: 3.35}, true
	default:
		return jzzcDefaults{}, false
	}
}

type jzzcStyleSpec struct {
	ebonyRGB      [3]float32
	ebonyRough    float32
	spruceRGB     [3]float32
	spruceRough   float32
	walnutRGB     [3]float32
	walnutRough   float32
	brassRGB      [3]float32
	brassRough    float32
	chromeRGB     [3]float32
	chromeRough   float32
	velvetRGB     [3]float32
	velvetRough   float32
	ivoryRGB      [3]float32
	glassRGB      [3]float32
	liquorRGB     [3]float32
	slateRGB      [3]float32
	candleRGB     [3]float32
	candleGain    float32
	neonRGB       [3]float32
	neonGain      float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	fillHex       string
	ambientHex    string
	keyIntensity  float32
	fillIntensity float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func jzzcResolveStyle(name string) (string, jzzcStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultJazzclubStyle
	}
	switch s {
	case JazzclubStyleBlueNoteIndigo:
		return s, jzzcStyleSpec{
			ebonyRGB:      [3]float32{0.05, 0.05, 0.07},
			ebonyRough:    0.09,
			spruceRGB:     [3]float32{0.76, 0.50, 0.24},
			spruceRough:   0.32,
			walnutRGB:     [3]float32{0.23, 0.14, 0.09},
			walnutRough:   0.42,
			brassRGB:      [3]float32{0.89, 0.71, 0.30},
			brassRough:    0.19,
			chromeRGB:     [3]float32{0.82, 0.85, 0.90},
			chromeRough:   0.16,
			velvetRGB:     [3]float32{0.13, 0.17, 0.42},
			velvetRough:   0.86,
			ivoryRGB:      [3]float32{0.93, 0.91, 0.85},
			glassRGB:      [3]float32{0.82, 0.90, 0.96},
			liquorRGB:     [3]float32{0.68, 0.28, 0.08},
			slateRGB:      [3]float32{0.11, 0.12, 0.16},
			candleRGB:     [3]float32{1.00, 0.78, 0.38},
			candleGain:    4.4,
			neonRGB:       [3]float32{0.24, 0.62, 1.00},
			neonGain:      5.6,
			skyZenith:     "#090d1f",
			skyHorizon:    "#1b2448",
			skyGround:     "#0a0c14",
			fogColor:      "#121830",
			keyHex:        "#ffdba8",
			fillHex:       "#4c8bff",
			ambientHex:    "#263159",
			keyIntensity:  2.25,
			fillIntensity: 1.45,
			ambientInt:    0.34,
			iblInt:        0.52,
			fogDensity:    0.0024,
		}, nil
	case JazzclubStyleHarlemAmber:
		return s, jzzcStyleSpec{
			ebonyRGB:      [3]float32{0.07, 0.05, 0.04},
			ebonyRough:    0.11,
			spruceRGB:     [3]float32{0.82, 0.54, 0.22},
			spruceRough:   0.30,
			walnutRGB:     [3]float32{0.31, 0.17, 0.09},
			walnutRough:   0.38,
			brassRGB:      [3]float32{0.94, 0.73, 0.28},
			brassRough:    0.17,
			chromeRGB:     [3]float32{0.86, 0.83, 0.78},
			chromeRough:   0.20,
			velvetRGB:     [3]float32{0.54, 0.27, 0.10},
			velvetRough:   0.84,
			ivoryRGB:      [3]float32{0.95, 0.90, 0.79},
			glassRGB:      [3]float32{0.92, 0.88, 0.78},
			liquorRGB:     [3]float32{0.76, 0.34, 0.09},
			slateRGB:      [3]float32{0.15, 0.12, 0.10},
			candleRGB:     [3]float32{1.00, 0.72, 0.28},
			candleGain:    4.8,
			neonRGB:       [3]float32{1.00, 0.62, 0.18},
			neonGain:      5.2,
			skyZenith:     "#1a1008",
			skyHorizon:    "#3d2412",
			skyGround:     "#120b06",
			fogColor:      "#26170c",
			keyHex:        "#ffcf8a",
			fillHex:       "#ff9a44",
			ambientHex:    "#4a301c",
			keyIntensity:  2.40,
			fillIntensity: 1.35,
			ambientInt:    0.38,
			iblInt:        0.56,
			fogDensity:    0.0022,
		}, nil
	case JazzclubStyleVelvetCrimson:
		return s, jzzcStyleSpec{
			ebonyRGB:      [3]float32{0.06, 0.04, 0.05},
			ebonyRough:    0.08,
			spruceRGB:     [3]float32{0.72, 0.44, 0.21},
			spruceRough:   0.33,
			walnutRGB:     [3]float32{0.25, 0.11, 0.09},
			walnutRough:   0.40,
			brassRGB:      [3]float32{0.91, 0.69, 0.32},
			brassRough:    0.18,
			chromeRGB:     [3]float32{0.84, 0.82, 0.85},
			chromeRough:   0.18,
			velvetRGB:     [3]float32{0.48, 0.07, 0.14},
			velvetRough:   0.88,
			ivoryRGB:      [3]float32{0.94, 0.90, 0.86},
			glassRGB:      [3]float32{0.90, 0.85, 0.88},
			liquorRGB:     [3]float32{0.58, 0.10, 0.12},
			slateRGB:      [3]float32{0.13, 0.09, 0.11},
			candleRGB:     [3]float32{1.00, 0.74, 0.34},
			candleGain:    4.5,
			neonRGB:       [3]float32{1.00, 0.22, 0.42},
			neonGain:      5.4,
			skyZenith:     "#19080e",
			skyHorizon:    "#3d1422",
			skyGround:     "#12070b",
			fogColor:      "#260d16",
			keyHex:        "#ffe0bc",
			fillHex:       "#ff5478",
			ambientHex:    "#4a1e2c",
			keyIntensity:  2.30,
			fillIntensity: 1.40,
			ambientInt:    0.35,
			iblInt:        0.50,
			fogDensity:    0.0025,
		}, nil
	case JazzclubStyleNoirBrass:
		return s, jzzcStyleSpec{
			ebonyRGB:      [3]float32{0.04, 0.04, 0.04},
			ebonyRough:    0.07,
			spruceRGB:     [3]float32{0.64, 0.46, 0.28},
			spruceRough:   0.36,
			walnutRGB:     [3]float32{0.16, 0.13, 0.11},
			walnutRough:   0.46,
			brassRGB:      [3]float32{0.86, 0.72, 0.38},
			brassRough:    0.22,
			chromeRGB:     [3]float32{0.78, 0.80, 0.82},
			chromeRough:   0.15,
			velvetRGB:     [3]float32{0.16, 0.17, 0.19},
			velvetRough:   0.85,
			ivoryRGB:      [3]float32{0.90, 0.89, 0.86},
			glassRGB:      [3]float32{0.84, 0.87, 0.89},
			liquorRGB:     [3]float32{0.62, 0.36, 0.14},
			slateRGB:      [3]float32{0.09, 0.09, 0.10},
			candleRGB:     [3]float32{1.00, 0.85, 0.56},
			candleGain:    4.2,
			neonRGB:       [3]float32{0.96, 0.82, 0.42},
			neonGain:      4.9,
			skyZenith:     "#0b0c0e",
			skyHorizon:    "#22252a",
			skyGround:     "#08090a",
			fogColor:      "#15171a",
			keyHex:        "#fff0d2",
			fillHex:       "#b8c4d4",
			ambientHex:    "#2c3038",
			keyIntensity:  2.20,
			fillIntensity: 1.25,
			ambientInt:    0.30,
			iblInt:        0.48,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", jzzcStyleSpec{}, fmt.Errorf("scene: unsupported jazzclub style %q (want one of: %s)", name, strings.Join(JazzclubStyles(), ", "))
	}
}

type jzzcResolvedOpts struct {
	preset  string
	style   string
	palette jzzcStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims jzzcDefaults
	seed    int64
}

func jzzcIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func jzzcResolveOptions(opts JazzclubOptions) (jzzcResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultJazzclubType
	}
	defs, ok := jzzcDefaultDims(preset)
	if !ok {
		return jzzcResolvedOpts{}, fmt.Errorf("scene: unsupported jazzclub type %q (want one of: %s)", opts.Type, strings.Join(JazzclubTypes(), ", "))
	}

	styleName, pal, err := jzzcResolveStyle(opts.Style)
	if err != nil {
		return jzzcResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !jzzcIsPosFinite(w) {
		return jzzcResolvedOpts{}, fmt.Errorf("scene: jazzclub width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !jzzcIsPosFinite(d) {
		return jzzcResolvedOpts{}, fmt.Errorf("scene: jazzclub depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !jzzcIsPosFinite(h) {
		return jzzcResolvedOpts{}, fmt.Errorf("scene: jazzclub height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultJazzclubSeed
	}

	return jzzcResolvedOpts{
		preset:  preset,
		style:   styleName,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// jzzcRNG is a deterministic xorshift64* PRNG for jazz club prop generation.
type jzzcRNG struct {
	state uint64
}

func jzzcNewRNG(seed int64) *jzzcRNG {
	s := uint64(seed) ^ 0x4a5a5a434c554231
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &jzzcRNG{state: s}
	r.nextU64()
	r.nextU64()
	return r
}

func (r *jzzcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *jzzcRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *jzzcRNG) rangeF(lo, hi float64) float64 {
	return lo + r.unit()*(hi-lo)
}

// jzzcMeshBuilder accumulates geometry for one PBR material slot.
type jzzcMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type jzzcBuilderSet struct {
	ebony  jzzcMeshBuilder
	spruce jzzcMeshBuilder
	walnut jzzcMeshBuilder
	brass  jzzcMeshBuilder
	chrome jzzcMeshBuilder
	velvet jzzcMeshBuilder
	ivory  jzzcMeshBuilder
	glass  jzzcMeshBuilder
	liquor jzzcMeshBuilder
	slate  jzzcMeshBuilder
	candle jzzcMeshBuilder
	neon   jzzcMeshBuilder
}

func (bs *jzzcBuilderSet) allBuilders() []*jzzcMeshBuilder {
	return []*jzzcMeshBuilder{
		&bs.ebony,
		&bs.spruce,
		&bs.walnut,
		&bs.brass,
		&bs.chrome,
		&bs.velvet,
		&bs.ivory,
		&bs.glass,
		&bs.liquor,
		&bs.slate,
		&bs.candle,
		&bs.neon,
	}
}

func jzzcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func jzzcVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func jzzcVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func jzzcVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func jzzcVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func jzzcVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func jzzcVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func jzzcVecNorm(a [3]float64) [3]float64 {
	l := jzzcVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func jzzcToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func jzzcRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func jzzcPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *jzzcMeshBuilder) addTri(a, c, d [3]float64, uvScale float64) {
	ab := jzzcVecSub(c, a)
	ac := jzzcVecSub(d, a)
	cr := jzzcVecCross(ab, ac)
	if jzzcVecLen(cr) < 1e-12 {
		return
	}
	n := jzzcVecNorm(cr)
	base := uint32(len(b.pos))
	nv := jzzcToVec3(n)
	b.pos = append(b.pos, jzzcToVec3(a), jzzcToVec3(c), jzzcToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		jzzcPlanarUV(a, n, uvScale),
		jzzcPlanarUV(c, n, uvScale),
		jzzcPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *jzzcMeshBuilder) addQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := jzzcVecSub(c, a)
	ad := jzzcVecSub(e, a)
	cr := jzzcVecCross(ab, ad)
	if jzzcVecLen(cr) < 1e-12 {
		cr = jzzcVecCross(jzzcVecSub(d, c), jzzcVecSub(e, c))
		if jzzcVecLen(cr) < 1e-12 {
			return
		}
	}
	n := jzzcVecNorm(cr)
	base := uint32(len(b.pos))
	nv := jzzcToVec3(n)
	b.pos = append(b.pos, jzzcToVec3(a), jzzcToVec3(c), jzzcToVec3(d), jzzcToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		jzzcPlanarUV(a, n, uvScale),
		jzzcPlanarUV(c, n, uvScale),
		jzzcPlanarUV(d, n, uvScale),
		jzzcPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *jzzcMeshBuilder) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.addQuad(p001, p101, p111, p011, 1.0)
	b.addQuad(p100, p000, p010, p110, 1.0)
	b.addQuad(p101, p100, p110, p111, 1.0)
	b.addQuad(p000, p001, p011, p010, 1.0)
	b.addQuad(p011, p111, p110, p010, 1.0)
	b.addQuad(p000, p100, p101, p001, 1.0)
}

func (b *jzzcMeshBuilder) addOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return jzzcVecAdd(center, jzzcRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.addQuad(p001, p101, p111, p011, 1.0)
	b.addQuad(p100, p000, p010, p110, 1.0)
	b.addQuad(p101, p100, p110, p111, 1.0)
	b.addQuad(p000, p001, p011, p010, 1.0)
	b.addQuad(p011, p111, p110, p010, 1.0)
	b.addQuad(p000, p100, p101, p001, 1.0)
}

func (b *jzzcMeshBuilder) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 4 || h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := jzzcVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := jzzcVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, jzzcToVec3(p00), jzzcToVec3(p01), jzzcToVec3(p11), jzzcToVec3(p10))
			b.nrm = append(b.nrm, jzzcToVec3(n0), jzzcToVec3(n0), jzzcToVec3(n1), jzzcToVec3(n1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(h)},
				math3d.Vec2{X: u1, Y: float32(h)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.addTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.addTri(p00, p01, p11, 1.0)
		}
	}

	if capBot && rBot > 1e-6 {
		center := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rBot*math.Cos(a0), y0, cz + rBot*math.Sin(a0)}
			p1 := [3]float64{cx + rBot*math.Cos(a1), y0, cz + rBot*math.Sin(a1)}
			b.addTri(center, p0, p1, 1.0)
		}
	}
	if capTop && rTop > 1e-6 {
		center := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rTop*math.Cos(a0), y1, cz + rTop*math.Sin(a0)}
			p1 := [3]float64{cx + rTop*math.Cos(a1), y1, cz + rTop*math.Sin(a1)}
			b.addTri(center, p1, p0, 1.0)
		}
	}
}

func (b *jzzcMeshBuilder) addCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := jzzcVecSub(c, a)
	length := jzzcVecLen(dir)
	if segs < 4 || length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	axis := jzzcVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(jzzcVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := jzzcVecNorm(jzzcVecCross(ref, axis))
	vAxis := jzzcVecNorm(jzzcVecCross(axis, uAxis))

	dr := rA - rC
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := dr / slopeLen
	nr := length / slopeLen

	ringPt := func(center [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return jzzcVecAdd(center, jzzcVecAdd(jzzcVecScale(uAxis, r*ca), jzzcVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := jzzcVecAdd(jzzcVecScale(uAxis, ca), jzzcVecScale(vAxis, sa))
		return jzzcVecNorm(jzzcVecAdd(jzzcVecScale(radial, nr), jzzcVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rA, a0)
		p10 := ringPt(a, rA, a1)
		p11 := ringPt(c, rC, a1)
		p01 := ringPt(c, rC, a0)
		n0 := ringNrm(a0)
		n1 := ringNrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rA > 1e-6 && rC > 1e-6 {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, jzzcToVec3(p00), jzzcToVec3(p10), jzzcToVec3(p11), jzzcToVec3(p01))
			b.nrm = append(b.nrm, jzzcToVec3(n0), jzzcToVec3(n1), jzzcToVec3(n1), jzzcToVec3(n0))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		} else if rA > 1e-6 {
			b.addTri(p00, p10, p01, 1.0)
		} else if rC > 1e-6 {
			b.addTri(p00, p11, p01, 1.0)
		}
	}

	if capA && rA > 1e-6 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.addTri(a, ringPt(a, rA, a1), ringPt(a, rA, a0), 1.0)
		}
	}
	if capC && rC > 1e-6 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.addTri(c, ringPt(c, rC, a0), ringPt(c, rC, a1), 1.0)
		}
	}
}

func (b *jzzcMeshBuilder) addSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 || rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	for i := range stacks {
		phi0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		phi1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(stacks)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) ([3]float64, [3]float64) {
				p := [3]float64{center[0] + rx*cp*ct, center[1] + ry*sp, center[2] + rz*cp*st}
				n := jzzcVecNorm([3]float64{cp * ct / rx, sp / ry, cp * st / rz})
				return p, n
			}
			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))
			v0 := float32(float64(i) / float64(stacks))
			v1 := float32(float64(i+1) / float64(stacks))

			base := uint32(len(b.pos))
			b.pos = append(b.pos, jzzcToVec3(p00), jzzcToVec3(p01), jzzcToVec3(p11), jzzcToVec3(p10))
			b.nrm = append(b.nrm, jzzcToVec3(n00), jzzcToVec3(n01), jzzcToVec3(n11), jzzcToVec3(n10))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *jzzcMeshBuilder) addTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 6 || minSegs < 4 || majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		wp := jzzcVecAdd(center, jzzcRotEuler(lp, rx, ry, rz))
		wn := jzzcVecNorm(jzzcRotEuler(ln, rx, ry, rz))
		return wp, wn
	}
	for i := range majSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		for j := range minSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			p00, n00 := pt(u0, v0)
			p10, n10 := pt(u1, v0)
			p11, n11 := pt(u1, v1)
			p01, n01 := pt(u0, v1)

			base := uint32(len(b.pos))
			b.pos = append(b.pos, jzzcToVec3(p00), jzzcToVec3(p01), jzzcToVec3(p11), jzzcToVec3(p10))
			b.nrm = append(b.nrm, jzzcToVec3(n00), jzzcToVec3(n01), jzzcToVec3(n11), jzzcToVec3(n10))
			b.uv = append(b.uv,
				math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j) / float32(minSegs)},
				math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j+1) / float32(minSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j+1) / float32(minSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j) / float32(minSegs)},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *jzzcMeshBuilder) addLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, h0 := profile[k][0], profile[k][1]
		r1, h1 := profile[k+1][0], profile[k+1][1]
		dh := h1 - h0
		dr := r0 - r1
		slopeLen := math.Sqrt(dh*dh + dr*dr)
		if slopeLen < 1e-7 {
			continue
		}
		ny := dr / slopeLen
		nr := dh / slopeLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0 + h0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0 + h0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y0 + h1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y0 + h1, cz + r1*s0}

			n0 := jzzcVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := jzzcVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(h0)
			v1 := float32(h1)

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.pos))
				b.pos = append(b.pos, jzzcToVec3(p00), jzzcToVec3(p01), jzzcToVec3(p11), jzzcToVec3(p10))
				b.nrm = append(b.nrm, jzzcToVec3(n0), jzzcToVec3(n0), jzzcToVec3(n1), jzzcToVec3(n1))
				b.uv = append(b.uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.addTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.addTri(p00, p01, p11, 1.0)
			}
		}
	}
	first := profile[0]
	if capBot && first[0] > 1e-6 {
		r0, h0 := first[0], first[1]
		center := [3]float64{cx, y0 + h0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0 + h0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0 + h0, cz + r0*math.Sin(a1)}
			b.addTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, h1 := last[0], last[1]
		center := [3]float64{cx, y0 + h1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y0 + h1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y0 + h1, cz + r1*math.Sin(a1)}
			b.addTri(center, p1, p0, 1.0)
		}
	}
}

func (b *jzzcMeshBuilder) addPrismXZ(poly [][2]float64, y0, y1 float64) {
	if len(poly) < 3 || y1-y0 < 1e-6 {
		return
	}
	var cx, cz float64
	for _, p := range poly {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(len(poly))
	cz /= float64(len(poly))

	botC := [3]float64{cx, y0, cz}
	topC := [3]float64{cx, y1, cz}
	n := len(poly)
	for i := range n {
		p0 := poly[i]
		p1 := poly[(i+1)%n]
		a0 := [3]float64{p0[0], y0, p0[1]}
		a1 := [3]float64{p1[0], y0, p1[1]}
		b1 := [3]float64{p1[0], y1, p1[1]}
		b0 := [3]float64{p0[0], y1, p0[1]}
		// Side quad with outward normal assuming CCW order in XZ when viewed from +Y.
		b.addQuad(a0, a1, b1, b0, 1.0)
		b.addTri(topC, b0, b1, 1.0)
		b.addTri(botC, a1, a0, 1.0)
	}
}

func (b *jzzcMeshBuilder) scaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / max(1e-9, sx)
	invSY := 1.0 / max(1e-9, sy)
	invSZ := 1.0 / max(1e-9, sz)
	for i := range b.pos {
		p := b.pos[i]
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.nrm[i]
		nn := jzzcVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.nrm[i] = jzzcToVec3(nn)
	}
}

func jzzcSetBoundsY(bs *jzzcBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.allBuilders() {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			if float64(p.Y) > maxY {
				maxY = float64(p.Y)
			}
		}
	}
	return minY, maxY
}

func jzzcAppendBuilder(dst, src *jzzcMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 || len(src.idx) == 0 {
		return
	}
	base := uint32(len(dst.pos))
	for i := range src.pos {
		p := [3]float64{float64(src.pos[i].X) * scale, float64(src.pos[i].Y) * scale, float64(src.pos[i].Z) * scale}
		rp := jzzcVecAdd(offset, jzzcRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.nrm[i].X), float64(src.nrm[i].Y), float64(src.nrm[i].Z)}
		rn := jzzcVecNorm(jzzcRotEuler(n, rx, ry, rz))
		dst.pos = append(dst.pos, jzzcToVec3(rp))
		dst.nrm = append(dst.nrm, jzzcToVec3(rn))
		dst.uv = append(dst.uv, src.uv[i])
	}
	for _, ix := range src.idx {
		dst.idx = append(dst.idx, base+ix)
	}
}

func jzzcAppendSet(dst, src *jzzcBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.allBuilders()
	sAll := src.allBuilders()
	for i := range dAll {
		jzzcAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable jazz club sub-props (candle holders, cocktail glasses, liquor
// bottles, brass trumpets, stage footlights, neon marquee lettering)
// -----------------------------------------------------------------------------

func jzzcAddTableCandle(bs *jzzcBuilderSet, cx, y0, cz, scale float64, rng *jzzcRNG) {
	baseR := 0.042 * scale
	glassH := rng.rangeF(0.088, 0.112) * scale
	// Brass saucer rim.
	bs.brass.addCylinder(cx, y0, cz, baseR*1.08, baseR*0.96, 0.012*scale, 14, true, true)
	// Crystal votive glass cylinder.
	bs.glass.addLathe(cx, y0+0.010*scale, cz, [][2]float64{
		{baseR * 0.88, 0},
		{baseR * 0.94, glassH * 0.55},
		{baseR * 1.00, glassH},
	}, 14, true, false)
	// Ivory wax pillar inside.
	waxH := glassH * 0.62
	bs.ivory.addCylinder(cx, y0+0.014*scale, cz, baseR*0.66, baseR*0.64, waxH, 12, false, true)
	// Glowing teardrop flame.
	bs.candle.addSphere([3]float64{cx, y0 + 0.014*scale + waxH + 0.022*scale, cz}, 0.014*scale, 0.026*scale, 0.014*scale, 5, 8)
}

func jzzcAddCocktailGlass(bs *jzzcBuilderSet, cx, y0, cz, scale float64, martini bool) {
	if martini {
		bs.glass.addLathe(cx, y0, cz, [][2]float64{
			{0.038 * scale, 0},
			{0.036 * scale, 0.006 * scale},
			{0.006 * scale, 0.014 * scale},
			{0.005 * scale, 0.095 * scale},
			{0.056 * scale, 0.158 * scale},
			{0.053 * scale, 0.160 * scale},
		}, 14, true, false)
		// Liquid cone inside martini glass.
		bs.liquor.addCylinder(cx, y0+0.104*scale, cz, 0.008*scale, 0.044*scale, 0.042*scale, 12, false, true)
		// Brass cocktail pick + olive garnish.
		bs.brass.addCylinderBetween(
			[3]float64{cx - 0.014*scale, y0 + 0.125*scale, cz},
			[3]float64{cx + 0.038*scale, y0 + 0.174*scale, cz + 0.012*scale},
			0.002*scale, 0.002*scale, 5, true, true,
		)
	} else {
		// Lowball rocks glass with amber bourbon.
		bs.glass.addLathe(cx, y0, cz, [][2]float64{
			{0.036 * scale, 0},
			{0.038 * scale, 0.020 * scale},
			{0.042 * scale, 0.092 * scale},
		}, 14, true, false)
		bs.liquor.addCylinder(cx, y0+0.016*scale, cz, 0.033*scale, 0.036*scale, 0.046*scale, 12, false, true)
	}
}

func jzzcAddLiquorBottle(bs *jzzcBuilderSet, cx, y0, cz, scale float64, rng *jzzcRNG) {
	bodyH := rng.rangeF(0.16, 0.21) * scale
	r := rng.rangeF(0.036, 0.045) * scale
	neckH := 0.075 * scale
	bs.glass.addLathe(cx, y0, cz, [][2]float64{
		{r * 0.94, 0},
		{r, 0.015 * scale},
		{r, bodyH},
		{r * 0.36, bodyH + 0.038*scale},
		{r * 0.34, bodyH + neckH},
		{r * 0.42, bodyH + neckH + 0.008*scale},
	}, 14, true, true)
	// Inner liquor fill.
	bs.liquor.addCylinder(cx, y0+0.012*scale, cz, r*0.84, r*0.84, bodyH*rng.rangeF(0.55, 0.88), 12, false, true)
	// Ivory vintage paper label.
	bs.ivory.addCylinder(cx, y0+bodyH*0.26, cz, r*1.02, r*1.02, bodyH*0.42, 14, false, false)
	// Brass foil cap.
	bs.brass.addCylinder(cx, y0+bodyH+neckH-0.012*scale, cz, r*0.40, r*0.40, 0.028*scale, 10, false, true)
}

func jzzcAddStageFootlight(bs *jzzcBuilderSet, cx, y0, cz, yaw float64) {
	// Hooded brass footlight housing resting on stage front lip.
	var tmp jzzcBuilderSet
	tmp.slate.addBox(-0.075, 0, -0.055, 0.075, 0.020, 0.055)
	tmp.brass.addOrientedBox([3]float64{0, 0.055, 0.015}, [3]float64{0.14, 0.075, 0.085}, -0.35, 0, 0)
	tmp.candle.addSphere([3]float64{0, 0.048, -0.022}, 0.042, 0.022, 0.018, 5, 8)
	jzzcAppendSet(bs, &tmp, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

func jzzcAddNeonTubeSegment(bs *jzzcBuilderSet, a, c [3]float64, r float64) {
	bs.neon.addCylinderBetween(a, c, r, r, 8, true, true)
}

// jzzcAddJazzNeonSign builds a framed Art Deco neon "JAZZ" marquee sign centered at (cx, cy, cz).
func jzzcAddJazzNeonSign(bs *jzzcBuilderSet, cx, cy, cz, width, height float64) {
	hw := width * 0.5
	hh := height * 0.5
	// Dark slate backing board + brass Art Deco frame.
	bs.slate.addBox(cx-hw, cy-hh, cz-0.035, cx+hw, cy+hh, cz+0.010)
	frameT := 0.032
	bs.brass.addBox(cx-hw-frameT, cy+hh, cz-0.040, cx+hw+frameT, cy+hh+frameT, cz+0.028)
	bs.brass.addBox(cx-hw-frameT, cy-hh-frameT, cz-0.040, cx+hw+frameT, cy-hh, cz+0.028)
	bs.brass.addBox(cx-hw-frameT, cy-hh, cz-0.040, cx-hw, cy+hh, cz+0.028)
	bs.brass.addBox(cx+hw, cy-hh, cz-0.040, cx+hw+frameT, cy+hh, cz+0.028)

	// Outer glowing neon border tube.
	zTube := cz + 0.034
	rBorder := 0.012
	bx0, bx1 := cx-hw+0.06, cx+hw-0.06
	by0, by1 := cy-hh+0.06, cy+hh-0.06
	jzzcAddNeonTubeSegment(bs, [3]float64{bx0, by1, zTube}, [3]float64{bx1, by1, zTube}, rBorder)
	jzzcAddNeonTubeSegment(bs, [3]float64{bx0, by0, zTube}, [3]float64{bx1, by0, zTube}, rBorder)
	jzzcAddNeonTubeSegment(bs, [3]float64{bx0, by0, zTube}, [3]float64{bx0, by1, zTube}, rBorder)
	jzzcAddNeonTubeSegment(bs, [3]float64{bx1, by0, zTube}, [3]float64{bx1, by1, zTube}, rBorder)

	// Stylized neon stroke letters "J A Z Z".
	rLet := 0.015
	lh := (by1 - by0) * 0.58
	lw := (bx1 - bx0) * 0.16
	yBot := cy - lh*0.5
	yTop := cy + lh*0.5
	yMid := cy
	centers := []float64{
		cx - hw*0.56,
		cx - hw*0.18,
		cx + hw*0.18,
		cx + hw*0.56,
	}
	// Letter J
	jx := centers[0]
	jzzcAddNeonTubeSegment(bs, [3]float64{jx - lw*0.35, yTop, zTube}, [3]float64{jx + lw*0.45, yTop, zTube}, rLet)
	jzzcAddNeonTubeSegment(bs, [3]float64{jx + lw*0.18, yTop, zTube}, [3]float64{jx + lw*0.18, yBot + lh*0.18, zTube}, rLet)
	jzzcAddNeonTubeSegment(bs, [3]float64{jx + lw*0.18, yBot + lh*0.18, zTube}, [3]float64{jx - lw*0.12, yBot, zTube}, rLet)
	jzzcAddNeonTubeSegment(bs, [3]float64{jx - lw*0.12, yBot, zTube}, [3]float64{jx - lw*0.42, yBot + lh*0.20, zTube}, rLet)

	// Letter A
	ax := centers[1]
	jzzcAddNeonTubeSegment(bs, [3]float64{ax - lw*0.48, yBot, zTube}, [3]float64{ax, yTop, zTube}, rLet)
	jzzcAddNeonTubeSegment(bs, [3]float64{ax, yTop, zTube}, [3]float64{ax + lw*0.48, yBot, zTube}, rLet)
	jzzcAddNeonTubeSegment(bs, [3]float64{ax - lw*0.26, yMid - lh*0.08, zTube}, [3]float64{ax + lw*0.26, yMid - lh*0.08, zTube}, rLet)

	// Letters Z and Z
	for _, zx := range centers[2:] {
		jzzcAddNeonTubeSegment(bs, [3]float64{zx - lw*0.44, yTop, zTube}, [3]float64{zx + lw*0.44, yTop, zTube}, rLet)
		jzzcAddNeonTubeSegment(bs, [3]float64{zx + lw*0.44, yTop, zTube}, [3]float64{zx - lw*0.44, yBot, zTube}, rLet)
		jzzcAddNeonTubeSegment(bs, [3]float64{zx - lw*0.44, yBot, zTube}, [3]float64{zx + lw*0.44, yBot, zTube}, rLet)
	}
}

// -----------------------------------------------------------------------------
// BuildJazzclub entry point
// -----------------------------------------------------------------------------

// BuildJazzclub generates a deterministic procedural underground jazz club prop
// asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildJazzclub(opts JazzclubOptions) (*scenemodel.Built, JazzclubReport, error) {
	norm, err := jzzcResolveOptions(opts)
	if err != nil {
		return nil, JazzclubReport{}, err
	}

	rng := jzzcNewRNG(norm.seed)
	var bs jzzcBuilderSet

	switch norm.preset {
	case JazzclubTypeGrandPiano:
		jzzcBuildGrandPiano(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeUprightBassStand:
		jzzcBuildUprightBassStand(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeDrumKitRiser:
		jzzcBuildDrumKitRiser(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeVintageMicStand:
		jzzcBuildVintageMicStand(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeVelvetBooth:
		jzzcBuildVelvetBooth(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeCocktailTable:
		jzzcBuildCocktailTable(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeSpeakeasyBar:
		jzzcBuildSpeakeasyBar(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case JazzclubTypeJazzClubStage:
		jzzcBuildJazzClubStage(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := jzzcSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.allBuilders() {
		b.scaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type jzzcSlot struct {
		name         string
		builder      *jzzcMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []jzzcSlot{
		{
			name:      "ebony_lacquer",
			builder:   &bs.ebony,
			color:     math3d.Vec4{X: pal.ebonyRGB[0], Y: pal.ebonyRGB[1], Z: pal.ebonyRGB[2], W: 1.0},
			roughness: pal.ebonyRough,
			metallic:  0.06,
		},
		{
			name:      "spruce_soundboard",
			builder:   &bs.spruce,
			color:     math3d.Vec4{X: pal.spruceRGB[0], Y: pal.spruceRGB[1], Z: pal.spruceRGB[2], W: 1.0},
			roughness: pal.spruceRough,
			metallic:  0.03,
		},
		{
			name:      "dark_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: pal.walnutRough,
			metallic:  0.02,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.95,
		},
		{
			name:      "brushed_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: pal.chromeRough,
			metallic:  0.94,
		},
		{
			name:      "velvet_upholstery",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: pal.velvetRough,
			metallic:  0.01,
		},
		{
			name:      "ivory_keys",
			builder:   &bs.ivory,
			color:     math3d.Vec4{X: pal.ivoryRGB[0], Y: pal.ivoryRGB[1], Z: pal.ivoryRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.01,
		},
		{
			name:         "crystal_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.86,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "amber_liquor",
			builder:   &bs.liquor,
			color:     math3d.Vec4{X: pal.liquorRGB[0], Y: pal.liquorRGB[1], Z: pal.liquorRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.02,
		},
		{
			name:      "stage_slate",
			builder:   &bs.slate,
			color:     math3d.Vec4{X: pal.slateRGB[0], Y: pal.slateRGB[1], Z: pal.slateRGB[2], W: 1.0},
			roughness: 0.80,
			metallic:  0.06,
		},
		{
			name:      "candle_glow",
			builder:   &bs.candle,
			color:     math3d.Vec4{X: pal.candleRGB[0], Y: pal.candleRGB[1], Z: pal.candleRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.candleRGB[0] * pal.candleGain,
				Y: pal.candleRGB[1] * pal.candleGain,
				Z: pal.candleRGB[2] * pal.candleGain,
			},
		},
		{
			name:      "neon_jazz_sign",
			builder:   &bs.neon,
			color:     math3d.Vec4{X: pal.neonRGB[0], Y: pal.neonRGB[1], Z: pal.neonRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonRGB[0] * pal.neonGain,
				Y: pal.neonRGB[1] * pal.neonGain,
				Z: pal.neonRGB[2] * pal.neonGain,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		bounds      = Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := regeneratePartTangents(&mesh); err != nil {
			return nil, JazzclubReport{}, fmt.Errorf("scene: jazzclub %s %s tangents: %w", norm.preset, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:         sl.name,
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			AlphaMode:    sl.alphaMode,
			DoubleSided:  sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, JazzclubReport{}, fmt.Errorf("scene: jazzclub %q produced no geometry", norm.preset)
	}

	nodeName := "jazzclub_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, JazzclubReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := JazzclubReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// -----------------------------------------------------------------------------
// Preset 1: grand-piano (Concert Grand Piano with Propped Lid, Harp, Keys & Bench)
// -----------------------------------------------------------------------------

func jzzcBuildGrandPiano(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	rimBot := 0.70
	rimTop := 0.99

	// Curved grand piano rim polygon in XZ (front keyboard at +Z, rounded tail at -Z, bentside on +X).
	rimPoly := [][2]float64{
		{-hw * 0.96, hd * 0.72},
		{hw * 0.96, hd * 0.72},
		{hw * 0.94, hd * 0.25},
		{hw * 0.72, -hd * 0.05},
		{hw * 0.52, -hd * 0.42},
		{hw * 0.44, -hd * 0.80},
		{hw * 0.16, -hd * 0.98},
		{-hw * 0.22, -hd * 0.98},
		{-hw * 0.58, -hd * 0.84},
		{-hw * 0.86, -hd * 0.55},
		{-hw * 0.96, -hd * 0.10},
	}
	bs.ebony.addPrismXZ(rimPoly, rimBot, rimTop)

	// Warm spruce soundboard recessed inside the rim.
	sbPoly := make([][2]float64, len(rimPoly))
	for i, p := range rimPoly {
		sbPoly[i] = [2]float64{p[0] * 0.86, p[1]*0.86 - 0.04}
	}
	bs.spruce.addPrismXZ(sbPoly, rimTop-0.02, rimTop+0.012)

	// Cast-gold brass harp frame and fanned piano strings.
	bs.brass.addBox(-hw*0.76, rimTop+0.012, hd*0.24, hw*0.76, rimTop+0.042, hd*0.34)
	bs.brass.addCylinderBetween([3]float64{-hw * 0.68, rimTop + 0.032, hd * 0.28}, [3]float64{-hw * 0.50, rimTop + 0.032, -hd * 0.76}, 0.022, 0.020, 8, true, true)
	bs.brass.addCylinderBetween([3]float64{0.0, rimTop + 0.032, hd * 0.28}, [3]float64{-hw * 0.06, rimTop + 0.032, -hd * 0.82}, 0.022, 0.020, 8, true, true)
	bs.brass.addCylinderBetween([3]float64{hw * 0.56, rimTop + 0.032, hd * 0.28}, [3]float64{hw * 0.28, rimTop + 0.032, -hd * 0.68}, 0.020, 0.018, 8, true, true)
	for i := range 12 {
		t := float64(i) / 11.0
		sx := -hw*0.66 + t*(hw*1.26)
		ex := -hw*0.48 + t*(hw*0.76)
		ez := -hd*0.78 + t*(hd*0.24)
		bs.chrome.addCylinderBetween([3]float64{sx, rimTop + 0.026, hd * 0.26}, [3]float64{ex, rimTop + 0.026, ez}, 0.004, 0.004, 5, false, false)
	}

	// Propped grand piano lid hinged along the -X spine.
	lidAng := rng.rangeF(0.46, 0.54)
	var lidSet jzzcBuilderSet
	lidPoly := make([][2]float64, len(rimPoly))
	for i, p := range rimPoly {
		lidPoly[i] = [2]float64{p[0] + hw*0.96, p[1]}
	}
	lidSet.ebony.addPrismXZ(lidPoly, 0, 0.030)
	jzzcAppendSet(bs, &lidSet, [3]float64{-hw * 0.96, rimTop + 0.01, 0}, 0, 0, lidAng, 1.0)

	// Brass lid prop stick supporting the bentside edge.
	propTopX := -hw*0.96 + (hw*1.65)*math.Cos(lidAng)
	propTopY := rimTop + 0.01 + (hw*1.65)*math.Sin(lidAng)
	bs.brass.addCylinderBetween(
		[3]float64{hw * 0.64, rimTop + 0.01, hd * 0.02},
		[3]float64{propTopX, propTopY, hd * 0.02},
		0.011, 0.009, 8, true, true,
	)

	// Keybed cheek blocks, fallboard, and 88-key keyboard (white ivory + black ebony sharps).
	kbY := rimBot + 0.03
	kbZ0, kbZ1 := hd*0.68, hd*0.96
	bs.ebony.addBox(-hw*0.98, kbY-0.06, kbZ0-0.04, hw*0.98, kbY, kbZ1+0.02)
	bs.ebony.addBox(-hw*0.98, kbY, kbZ0-0.04, -hw*0.84, kbY+0.11, kbZ1+0.02)
	bs.ebony.addBox(hw*0.84, kbY, kbZ0-0.04, hw*0.98, kbY+0.11, kbZ1+0.02)
	bs.ebony.addBox(-hw*0.84, kbY+0.02, kbZ0-0.06, hw*0.84, kbY+0.16, kbZ0+0.03)
	// Red/velvet felt keystrip behind the keys.
	bs.velvet.addBox(-hw*0.82, kbY+0.018, kbZ0+0.02, hw*0.82, kbY+0.034, kbZ0+0.042)

	whiteCount := 32
	keySpan := hw * 1.62
	keyW := keySpan / float64(whiteCount)
	for i := range whiteCount {
		x0 := -keySpan*0.5 + float64(i)*keyW + 0.002
		x1 := x0 + keyW - 0.004
		bs.ivory.addBox(x0, kbY, kbZ0+0.04, x1, kbY+0.024, kbZ1)
		mod := i % 7
		if mod != 2 && mod != 6 && i < whiteCount-1 {
			bs.ebony.addBox(x1-keyW*0.28, kbY+0.022, kbZ0+0.04, x1+keyW*0.28, kbY+0.042, kbZ0+0.17)
		}
	}

	// Music rack with open sheet music and warm brass pianist desk lamp.
	bs.ebony.addOrientedBox([3]float64{0, rimTop + 0.14, hd * 0.56}, [3]float64{hw * 1.05, 0.24, 0.020}, -0.24, 0, 0)
	sheetTilt := rng.rangeF(-0.04, 0.04)
	bs.ivory.addOrientedBox([3]float64{-0.15, rimTop + 0.15, hd * 0.58}, [3]float64{0.24, 0.28, 0.008}, -0.24, sheetTilt, 0)
	bs.ivory.addOrientedBox([3]float64{0.15, rimTop + 0.15, hd * 0.58}, [3]float64{0.24, 0.28, 0.008}, -0.24, -sheetTilt, 0)
	// Brass piano lamp clamped above music desk with warm glowing bulb.
	bs.brass.addCylinder(0, rimTop+0.22, hd*0.50, 0.048, 0.040, 0.022, 12, true, true)
	bs.brass.addCylinderBetween([3]float64{0, rimTop + 0.24, hd * 0.50}, [3]float64{0, rimTop + 0.36, hd * 0.56}, 0.009, 0.008, 8, true, true)
	bs.brass.addOrientedBox([3]float64{0, rimTop + 0.36, hd * 0.58}, [3]float64{0.34, 0.042, 0.068}, 0.18, 0, 0)
	bs.candle.addBox(-0.14, rimTop+0.330, hd*0.555, 0.14, rimTop+0.348, hd*0.605)

	// Three tapered concert legs with brass caster cups.
	legs := [][2]float64{
		{-hw * 0.72, hd * 0.62},
		{hw * 0.72, hd * 0.62},
		{-hw * 0.12, -hd * 0.76},
	}
	for _, lg := range legs {
		bs.ebony.addLathe(lg[0], 0.06, lg[1], [][2]float64{
			{0.036, 0},
			{0.056, rimBot - 0.14},
			{0.072, rimBot - 0.06},
		}, 10, true, true)
		bs.brass.addCylinder(lg[0], 0.028, lg[1], 0.038, 0.038, 0.036, 10, true, true)
		bs.brass.addCylinder(lg[0], 0, lg[1], 0.022, 0.022, 0.032, 10, true, true)
	}

	// Pedal lyre with 3 polished brass pedals and diagonal stay rods.
	lyreZ := hd * 0.42
	bs.ebony.addBox(-0.18, 0.06, lyreZ-0.05, 0.18, 0.16, lyreZ+0.05)
	for _, s := range []float64{-0.12, 0.12} {
		bs.ebony.addCylinder(s, 0.15, lyreZ, 0.022, 0.026, rimBot-0.14, 10, true, true)
		bs.brass.addCylinderBetween([3]float64{s, 0.16, lyreZ - 0.02}, [3]float64{s * 1.15, rimBot, lyreZ - 0.36}, 0.008, 0.008, 6, true, true)
	}
	for _, px := range []float64{-0.09, 0, 0.09} {
		bs.brass.addBox(px-0.020, 0.085, lyreZ+0.04, px+0.020, 0.105, lyreZ+0.17)
	}

	// Tufted velvet piano bench positioned in front of keyboard.
	benchZ := hd*0.96 + 0.34
	benchH := 0.48
	bs.ebony.addBox(-0.42, benchH-0.07, benchZ-0.19, 0.42, benchH, benchZ+0.19)
	bs.velvet.addBox(-0.41, benchH, benchZ-0.18, 0.41, benchH+0.065, benchZ+0.18)
	for _, bx := range []float64{-0.36, 0.36} {
		for _, bz := range []float64{benchZ - 0.14, benchZ + 0.14} {
			bs.ebony.addCylinder(bx, 0, bz, 0.022, 0.032, benchH-0.06, 8, true, true)
			bs.brass.addCylinder(bx, 0, bz, 0.024, 0.024, 0.035, 8, true, true)
		}
	}
	_ = h
}

// -----------------------------------------------------------------------------
// Preset 2: upright-bass-stand (Double Bass on Wood Stand + Brass Sheet Stand)
// -----------------------------------------------------------------------------

func jzzcBuildUprightBassStand(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	// Dark walnut A-frame floor cradle resting on y = 0.
	bs.walnut.addBox(-0.24, 0, -0.22, 0.24, 0.035, 0.24)
	bs.walnut.addBox(-0.26, 0.03, -0.18, -0.21, 0.44, -0.12)
	bs.walnut.addBox(0.21, 0.03, -0.18, 0.26, 0.44, -0.12)
	bs.walnut.addBox(-0.26, 0.38, -0.18, 0.26, 0.44, -0.11)
	// Velvet padded neck yoke and lower bouts rest pads.
	bs.velvet.addBox(-0.20, 0.035, -0.10, 0.20, 0.065, 0.18)
	bs.velvet.addBox(-0.18, 0.41, -0.15, 0.18, 0.46, -0.09)

	// Build double bass in local coordinates, then lean it slightly back onto the stand.
	var bass jzzcBuilderSet
	// Endpin + rubber tip.
	bass.slate.addCylinder(0, 0, 0, 0.016, 0.014, 0.028, 10, true, true)
	bass.chrome.addCylinder(0, 0.026, 0, 0.007, 0.007, 0.18, 10, true, true)

	// Carved spruce figure-8 body (lower bout, C-waist, upper bout).
	bodyY := 0.20
	bass.spruce.addSphere([3]float64{0, bodyY + 0.27, 0}, 0.33, 0.29, 0.115, 10, 16)
	bass.spruce.addSphere([3]float64{0, bodyY + 0.56, 0}, 0.21, 0.15, 0.105, 8, 14)
	bass.spruce.addSphere([3]float64{0, bodyY + 0.80, 0}, 0.26, 0.24, 0.108, 10, 16)
	// Dark walnut ribs/edge binding and soundholes (f-holes).
	bass.walnut.addTorus([3]float64{0, bodyY + 0.27, 0}, 0.325, 0.016, 20, 6, 0, 0, 0)
	for _, s := range []float64{-1, 1} {
		bass.ebony.addOrientedBox([3]float64{s * 0.13, bodyY + 0.48, 0.108}, [3]float64{0.022, 0.17, 0.012}, 0, 0, s*0.18)
	}

	// Tailpiece, carved maple bridge, ebony fingerboard, neck, scroll, and brass tuners.
	bass.ebony.addBox(-0.048, bodyY+0.04, 0.108, 0.048, bodyY+0.30, 0.132)
	bass.spruce.addBox(-0.075, bodyY+0.38, 0.105, 0.075, bodyY+0.47, 0.158)
	bass.walnut.addCylinder(0, bodyY+0.96, -0.02, 0.028, 0.024, 0.52, 10, true, true)
	bass.ebony.addBox(-0.038, bodyY+0.62, 0.108, 0.038, bodyY+1.46, 0.145)
	// Pegbox and carved scroll at top.
	bass.walnut.addBox(-0.034, bodyY+1.45, -0.03, 0.034, bodyY+1.64, 0.055)
	bass.walnut.addTorus([3]float64{0, bodyY + 1.67, 0.015}, 0.038, 0.018, 14, 6, 0, math.Pi*0.5, 0)
	for _, s := range []float64{-1, 1} {
		for k := range 2 {
			py := bodyY + 1.50 + float64(k)*0.075
			bass.brass.addCylinderBetween([3]float64{s * 0.03, py, 0.01}, [3]float64{s * 0.085, py, 0.01}, 0.006, 0.006, 6, true, true)
			bass.brass.addSphere([3]float64{s * 0.090, py, 0.01}, 0.016, 0.014, 0.008, 5, 8)
		}
	}
	// Four taut steel strings running from tailpiece over bridge to pegbox.
	for i := range 4 {
		sx := -0.024 + float64(i)*0.016
		bass.chrome.addCylinderBetween([3]float64{sx, bodyY + 0.28, 0.132}, [3]float64{sx, bodyY + 0.47, 0.158}, 0.003, 0.003, 5, false, false)
		bass.chrome.addCylinderBetween([3]float64{sx, bodyY + 0.47, 0.158}, [3]float64{sx * 0.72, bodyY + 1.48, 0.135}, 0.003, 0.003, 5, false, false)
	}
	// Horsehair bow tucked diagonally across stand.
	bowTilt := rng.rangeF(-0.06, 0.06)
	bass.walnut.addCylinderBetween([3]float64{0.24, 0.08, 0.12}, [3]float64{0.34 + bowTilt, 0.80, 0.08}, 0.007, 0.005, 6, true, true)
	bass.ivory.addCylinderBetween([3]float64{0.225, 0.10, 0.12}, [3]float64{0.325 + bowTilt, 0.78, 0.08}, 0.004, 0.004, 5, false, false)

	jzzcAppendSet(bs, &bass, [3]float64{-0.10, 0.03, 0.02}, -0.14, 0.16, 0, 1.0)

	// Companion brass orchestral music stand with glowing clip-on lamp beside the bass.
	msX, msZ := 0.34, 0.14
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + 0.4
		bs.slate.addCylinderBetween(
			[3]float64{msX, 0.08, msZ},
			[3]float64{msX + math.Cos(ang)*0.19, 0.012, msZ + math.Sin(ang)*0.19},
			0.011, 0.010, 6, true, true,
		)
	}
	bs.chrome.addCylinder(msX, 0.06, msZ, 0.014, 0.011, 1.08, 10, true, true)
	bs.brass.addOrientedBox([3]float64{msX, 1.18, msZ}, [3]float64{0.44, 0.30, 0.016}, -0.42, -0.25, 0)
	bs.ivory.addOrientedBox([3]float64{msX - 0.02, 1.19, msZ + 0.016}, [3]float64{0.36, 0.25, 0.008}, -0.42, -0.25, 0)
	// Clip-on warm brass stand lamp.
	bs.brass.addOrientedBox([3]float64{msX, 1.33, msZ - 0.03}, [3]float64{0.22, 0.034, 0.048}, 0.20, -0.25, 0)
	bs.candle.addSphere([3]float64{msX, 1.312, msZ - 0.01}, 0.068, 0.014, 0.016, 5, 8)
	_ = w
	_ = d
	_ = h
}

// -----------------------------------------------------------------------------
// Preset 3: drum-kit-riser (Bebop Jazz Drum Kit on Carpeted Wood Riser)
// -----------------------------------------------------------------------------

func jzzcBuildDrumKitRiser(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	riserH := 0.22

	// Walnut riser platform with velvet/slate acoustic drum rug and glowing neon front edge strip.
	bs.walnut.addBox(-hw, 0, -hd, hw, riserH, hd)
	bs.brass.addBox(-hw-0.01, riserH-0.025, -hd-0.01, hw+0.01, riserH+0.005, hd+0.01)
	bs.slate.addBox(-hw*0.92, riserH, -hd*0.90, hw*0.92, riserH+0.016, hd*0.90)
	bs.neon.addBox(-hw*0.86, 0.055, hd-0.005, hw*0.86, 0.085, hd+0.018)

	yFloor := riserH + 0.016

	// Helper to build a chrome-rimmed jazz drum shell.
	addDrum := func(center [3]float64, r, depth, rx, ry, rz float64, useVelvet bool) {
		var tmp jzzcBuilderSet
		if useVelvet {
			tmp.velvet.addCylinder(0, -depth*0.5, 0, r, r, depth, 18, false, false)
		} else {
			tmp.spruce.addCylinder(0, -depth*0.5, 0, r, r, depth, 18, false, false)
		}
		tmp.ivory.addCylinder(0, depth*0.5-0.01, 0, r*0.97, r*0.97, 0.014, 16, false, true)
		tmp.ivory.addCylinder(0, -depth*0.5-0.004, 0, r*0.97, r*0.97, 0.014, 16, true, false)
		tmp.chrome.addTorus([3]float64{0, depth * 0.5, 0}, r*1.01, 0.011, 18, 6, 0, 0, 0)
		tmp.chrome.addTorus([3]float64{0, -depth * 0.5, 0}, r*1.01, 0.011, 18, 6, 0, 0, 0)
		for i := range 6 {
			a := 2.0 * math.Pi * float64(i) / 6.0
			cx, cz := math.Cos(a)*(r+0.012), math.Sin(a)*(r+0.012)
			tmp.chrome.addCylinder(cx, -depth*0.48, cz, 0.005, 0.005, depth*0.96, 6, true, true)
		}
		jzzcAppendSet(bs, &tmp, center, rx, ry, rz, 1.0)
	}

	// 20-inch bebop bass drum oriented along Z.
	kickR := 0.28
	addDrum([3]float64{0, yFloor + kickR + 0.02, 0.08}, kickR, 0.42, math.Pi*0.5, 0, 0, true)
	// Kick drum spurs and front vintage logo ring.
	for _, s := range []float64{-1, 1} {
		bs.chrome.addCylinderBetween(
			[3]float64{s * kickR * 0.85, yFloor + kickR*0.65, 0.14},
			[3]float64{s * (kickR + 0.14), yFloor, 0.28},
			0.008, 0.006, 6, true, true,
		)
	}
	bs.brass.addTorus([3]float64{0, yFloor + kickR + 0.02, 0.30}, kickR*0.68, 0.007, 18, 6, math.Pi*0.5, 0, 0)

	// Snare drum on chrome tripod stand (player's left / +X facing audience).
	snareX, snareZ := 0.42, -0.18
	bs.chrome.addCylinder(snareX, yFloor+0.08, snareZ, 0.014, 0.012, 0.48, 8, true, true)
	for i := range 3 {
		a := 2.0*math.Pi*float64(i)/3.0 + 0.2
		bs.chrome.addCylinderBetween([3]float64{snareX, yFloor + 0.14, snareZ}, [3]float64{snareX + math.Cos(a)*0.18, yFloor, snareZ + math.Sin(a)*0.18}, 0.008, 0.007, 6, true, true)
	}
	addDrum([3]float64{snareX, yFloor + 0.62, snareZ}, 0.18, 0.13, 0.14, 0, -0.10, false)

	// Mounted rack tom over bass drum.
	bs.chrome.addCylinder(0.08, yFloor+kickR*2.0, 0.06, 0.013, 0.011, 0.24, 8, true, true)
	addDrum([3]float64{0.18, yFloor + kickR*2.0 + 0.22, 0.02}, 0.15, 0.19, -0.26, 0, -0.18, true)

	// Floor tom on three chrome legs (player's right / -X).
	ftX, ftZ := -0.46, -0.16
	addDrum([3]float64{ftX, yFloor + 0.46, ftZ}, 0.21, 0.36, 0.04, 0, 0.05, true)
	for i := range 3 {
		a := 2.0*math.Pi*float64(i)/3.0 + 0.5
		bs.chrome.addCylinder(ftX+math.Cos(a)*0.22, yFloor, ftZ+math.Sin(a)*0.22, 0.007, 0.007, 0.52, 6, true, true)
	}

	// Hi-hat stand + paired brass cymbals (+X).
	hhX, hhZ := 0.72, -0.04
	bs.chrome.addCylinder(hhX, yFloor+0.06, hhZ, 0.013, 0.009, 0.94, 8, true, true)
	for i := range 3 {
		a := 2.0 * math.Pi * float64(i) / 3.0
		bs.chrome.addCylinderBetween([3]float64{hhX, yFloor + 0.16, hhZ}, [3]float64{hhX + math.Cos(a)*0.20, yFloor, hhZ + math.Sin(a)*0.20}, 0.008, 0.007, 6, true, true)
	}
	bs.brass.addCylinder(hhX, yFloor+0.88, hhZ, 0.17, 0.04, 0.022, 16, true, true)
	bs.brass.addCylinder(hhX, yFloor+0.91, hhZ, 0.17, 0.04, 0.024, 16, true, true)

	// Two tall boom cymbal stands (ride cymbal & crash cymbal) with seed-varied tilts.
	cymbals := []struct {
		x, z, ch, r, tiltX, tiltZ float64
	}{
		{-0.64, 0.20, 1.04, 0.26, rng.rangeF(-0.24, -0.14), rng.rangeF(0.10, 0.22)},
		{0.58, 0.30, 1.18, 0.22, rng.rangeF(-0.28, -0.16), rng.rangeF(-0.22, -0.10)},
	}
	for _, c := range cymbals {
		bs.chrome.addCylinder(c.x, yFloor+0.08, c.z, 0.013, 0.009, c.ch, 8, true, true)
		for i := range 3 {
			a := 2.0*math.Pi*float64(i)/3.0 + 0.3
			bs.chrome.addCylinderBetween([3]float64{c.x, yFloor + 0.18, c.z}, [3]float64{c.x + math.Cos(a)*0.22, yFloor, c.z + math.Sin(a)*0.22}, 0.008, 0.007, 6, true, true)
		}
		var cym jzzcBuilderSet
		cym.brass.addLathe(0, 0, 0, [][2]float64{
			{c.r, 0},
			{c.r * 0.45, 0.022},
			{c.r * 0.22, 0.042},
			{0.012, 0.048},
		}, 18, true, true)
		jzzcAppendSet(bs, &cym, [3]float64{c.x, yFloor + c.ch, c.z}, c.tiltX, 0, c.tiltZ, 1.0)
	}

	// Round velvet-topped drummer throne behind the kit (-Z).
	thX, thZ := 0.06, -0.54
	bs.chrome.addCylinder(thX, yFloor+0.08, thZ, 0.018, 0.016, 0.44, 10, true, true)
	for i := range 3 {
		a := 2.0 * math.Pi * float64(i) / 3.0
		bs.chrome.addCylinderBetween([3]float64{thX, yFloor + 0.16, thZ}, [3]float64{thX + math.Cos(a)*0.20, yFloor, thZ + math.Sin(a)*0.20}, 0.010, 0.008, 6, true, true)
	}
	bs.velvet.addCylinder(thX, yFloor+0.48, thZ, 0.17, 0.17, 0.085, 16, true, true)
	_ = h
}

// -----------------------------------------------------------------------------
// Preset 4: vintage-mic-stand (1950s Ribbon/Condenser Brass & Chrome Mic Stand)
// -----------------------------------------------------------------------------

func jzzcBuildVintageMicStand(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	// Weighted cast-iron Art Deco stepped dome base with brass accent ring.
	bs.slate.addLathe(0, 0, 0, [][2]float64{
		{0.19, 0},
		{0.185, 0.022},
		{0.145, 0.052},
		{0.072, 0.085},
		{0.036, 0.105},
	}, 18, true, true)
	bs.brass.addTorus([3]float64{0, 0.048, 0}, 0.152, 0.009, 18, 6, 0, 0, 0)

	// Telescoping chrome stand pole with knurled brass height-adjustment clutch.
	lowerH := 0.86
	upperH := h - 0.24 - lowerH
	bs.chrome.addCylinder(0, 0.09, 0, 0.017, 0.016, lowerH, 12, true, true)
	bs.brass.addCylinder(0, 0.09+lowerH-0.03, 0, 0.028, 0.026, 0.075, 14, true, true)
	bs.chrome.addCylinder(0, 0.09+lowerH+0.03, 0, 0.012, 0.011, upperH, 12, true, true)

	// Iconic 1950s chrome-ribbed vocal microphone head with brass yoke & velvet acoustic screen.
	micY := 0.09 + lowerH + upperH + 0.03
	micTilt := rng.rangeF(-0.18, 0.08)
	var head jzzcBuilderSet
	// Swivel yoke mount.
	head.brass.addCylinder(0, -0.02, 0, 0.024, 0.018, 0.035, 12, true, true)
	head.brass.addBox(-0.056, 0.01, -0.012, 0.056, 0.026, 0.012)
	for _, s := range []float64{-0.050, 0.050} {
		head.brass.addBox(s-0.008, 0.02, -0.012, s+0.008, 0.105, 0.012)
		head.brass.addCylinder(s, 0.092, 0, 0.014, 0.014, 0.018, 10, true, true)
	}
	// Inner velvet pop foam core + ribbed chrome vintage capsule grille.
	head.velvet.addSphere([3]float64{0, 0.105, 0}, 0.038, 0.068, 0.044, 8, 12)
	for i := range 6 {
		ry := 0.055 + float64(i)*0.020
		rad := 0.044 * math.Sin(math.Pi*float64(i+1)/7.0)
		head.chrome.addTorus([3]float64{0, ry, 0}, max(0.020, rad), 0.0055, 16, 6, 0, 0, 0)
	}
	// Vertical chrome center spine rib and brass "ON AIR" pilot indicator ring.
	head.chrome.addTorus([3]float64{0, 0.105, 0}, 0.050, 0.006, 16, 6, 0, math.Pi*0.5, 0)
	head.neon.addTorus([3]float64{0, 0.036, 0}, 0.025, 0.005, 14, 6, 0, 0, 0)

	jzzcAppendSet(bs, &head, [3]float64{0, micY, 0}, micTilt, 0, 0, 1.0)

	// Coiled vintage microphone cable looped cleanly at the base.
	bs.ebony.addTorus([3]float64{0.10, 0.010, -0.08}, 0.11, 0.009, 18, 6, 0, 0, 0)
	bs.ebony.addCylinderBetween([3]float64{0.012, micY - 0.04, -0.015}, [3]float64{0.025, 0.02, -0.025}, 0.005, 0.005, 6, false, false)
	_ = w
	_ = d
}

// -----------------------------------------------------------------------------
// Preset 5: velvet-booth (Curved Plush Velvet Jazz Club Booth + Brass Sconce)
// -----------------------------------------------------------------------------

func jzzcBuildVelvetBooth(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	seatH := 0.46
	backH := h - 0.08

	// Dark walnut kick plinth & outer wraparound shell.
	bs.walnut.addBox(-hw, 0, -hd, hw, 0.14, hd)
	bs.walnut.addBox(-hw, 0.12, -hd, hw, backH, -hd+0.12)
	bs.walnut.addBox(-hw, 0.12, -hd, -hw+0.14, backH*0.86, hd)
	bs.walnut.addBox(hw-0.14, 0.12, -hd, hw, backH*0.86, hd)
	// Brass top cap rail along booth back and armrests.
	bs.brass.addBox(-hw-0.01, backH, -hd-0.01, hw+0.01, backH+0.036, -hd+0.14)
	bs.brass.addBox(-hw-0.01, backH*0.86, -hd, -hw+0.15, backH*0.86+0.032, hd+0.01)
	bs.brass.addBox(hw-0.15, backH*0.86, -hd, hw+0.01, backH*0.86+0.032, hd+0.01)

	// Plush velvet U-shaped seat cushions.
	bs.velvet.addBox(-hw+0.14, 0.14, -hd+0.12, hw-0.14, seatH, -hd+0.72)
	bs.velvet.addBox(-hw+0.14, 0.14, -hd+0.70, -hw+0.64, seatH, hd-0.04)
	bs.velvet.addBox(hw-0.64, 0.14, -hd+0.70, hw-0.14, seatH, hd-0.04)

	// Channel-tufted vertical velvet backrest bolsters with brass stud trim.
	channels := 9
	innerW := (hw - 0.16) * 2.0
	chW := innerW / float64(channels)
	for i := range channels {
		cx := -(hw - 0.16) + (float64(i)+0.5)*chW
		bs.velvet.addCylinder(cx, seatH-0.02, -hd+0.18, chW*0.48, chW*0.46, backH-seatH, 10, true, true)
		bs.brass.addSphere([3]float64{cx, backH - 0.08, -hd + 0.24}, 0.012, 0.012, 0.010, 4, 6)
	}
	// Side wing padded backrests.
	for _, s := range []float64{-1, 1} {
		bx := s * (hw - 0.20)
		for k := range 4 {
			bz := -hd + 0.34 + float64(k)*((hd*2.0-0.46)/3.0)
			bs.velvet.addCylinder(bx, seatH-0.02, bz, 0.085, 0.082, backH*0.84-seatH, 10, true, true)
		}
	}

	// Companion walnut booth table + glowing candle + two cocktail glasses in center.
	tblH := 0.74
	bs.slate.addCylinder(0, 0, 0.26, 0.24, 0.18, 0.04, 14, true, true)
	bs.brass.addCylinder(0, 0.04, 0.26, 0.042, 0.036, tblH-0.06, 12, true, true)
	bs.walnut.addBox(-0.46, tblH-0.04, -0.06, 0.46, tblH, 0.58)
	bs.brass.addBox(-0.47, tblH-0.032, -0.07, 0.47, tblH-0.008, 0.59)
	jzzcAddTableCandle(bs, rng.rangeF(-0.04, 0.04), tblH, 0.24, 1.0, rng)
	jzzcAddCocktailGlass(bs, -0.24, tblH, 0.34, 1.0, true)
	jzzcAddCocktailGlass(bs, 0.26, tblH, 0.18, 1.0, false)

	// Twin Art Deco frosted brass sconces mounted on rear booth corners.
	for _, s := range []float64{-1, 1} {
		sx := s * (hw - 0.18)
		bs.brass.addBox(sx-0.04, backH-0.18, -hd+0.12, sx+0.04, backH-0.04, -hd+0.16)
		bs.candle.addCylinder(sx, backH-0.14, -hd+0.19, 0.026, 0.036, 0.12, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: cocktail-table (Round Cabaret Cocktail Table, Candle, Glasses & Stools)
// -----------------------------------------------------------------------------

func jzzcBuildCocktailTable(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	tblH := h - 0.18
	topR := min(w, d) * 0.36

	// Heavy cast-iron Art Deco fluted base + brass pedestal column + foot ring.
	bs.slate.addLathe(0, 0, 0, [][2]float64{
		{0.26, 0},
		{0.25, 0.025},
		{0.18, 0.065},
		{0.075, 0.11},
	}, 18, true, true)
	bs.brass.addCylinder(0, 0.10, 0, 0.040, 0.034, tblH-0.14, 14, true, true)
	bs.brass.addTorus([3]float64{0, 0.24, 0}, 0.22, 0.011, 18, 6, 0, 0, 0)
	for i := range 3 {
		a := 2.0 * math.Pi * float64(i) / 3.0
		bs.brass.addCylinderBetween([3]float64{0, 0.24, 0}, [3]float64{math.Cos(a) * 0.22, 0.24, math.Sin(a) * 0.22}, 0.008, 0.008, 6, true, true)
	}

	// Glossy ebony & walnut tabletop with polished brass gallery rim.
	bs.ebony.addCylinder(0, tblH-0.038, 0, topR, topR, 0.038, 22, true, true)
	bs.brass.addTorus([3]float64{0, tblH - 0.018, 0}, topR+0.004, 0.014, 22, 6, 0, 0, 0)

	// Central glowing votive candle, martini glass, rocks glass, and brass coaster.
	jzzcAddTableCandle(bs, 0, tblH, 0, 1.05, rng)
	a1 := rng.rangeF(0.2, 1.1)
	a2 := a1 + math.Pi*0.85
	jzzcAddCocktailGlass(bs, math.Cos(a1)*topR*0.56, tblH, math.Sin(a1)*topR*0.56, 1.05, true)
	jzzcAddCocktailGlass(bs, math.Cos(a2)*topR*0.52, tblH, math.Sin(a2)*topR*0.52, 1.05, false)
	bs.ivory.addBox(-0.14, tblH, 0.12, -0.04, tblH+0.006, 0.22)

	// Two velvet-cushioned brass cabaret barstools tucked beside the table.
	for idx, ang := range []float64{0.35, math.Pi + 0.45} {
		sx := math.Cos(ang) * (topR + 0.24)
		sz := math.Sin(ang) * (topR + 0.24)
		seatH := tblH - 0.26
		bs.slate.addCylinder(sx, 0, sz, 0.16, 0.12, 0.03, 14, true, true)
		bs.chrome.addCylinder(sx, 0.03, sz, 0.022, 0.020, seatH-0.06, 10, true, true)
		bs.brass.addTorus([3]float64{sx, 0.22, sz}, 0.15, 0.009, 14, 6, 0, 0, 0)
		bs.velvet.addCylinder(sx, seatH-0.04, sz, 0.165, 0.160, 0.085, 16, true, true)
		bs.brass.addTorus([3]float64{sx, seatH - 0.03, sz}, 0.166, 0.008, 16, 6, 0, 0, 0)
		_ = idx
	}
}

// -----------------------------------------------------------------------------
// Preset 7: speakeasy-bar (Art Deco Walnut & Brass Speakeasy Bar + Backbar)
// -----------------------------------------------------------------------------

func jzzcBuildSpeakeasyBar(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	barH := 1.08

	// Front walnut bar counter with vertical brass Art Deco fluting and ebony top.
	frontZ0, frontZ1 := hd*0.18, hd*0.76
	bs.walnut.addBox(-hw, 0, frontZ0, hw, barH-0.05, frontZ1)
	bs.ebony.addBox(-hw-0.05, barH-0.05, frontZ0-0.06, hw+0.05, barH, frontZ1+0.08)
	// Brass foot rail along the guest side (+Z).
	railZ := frontZ1 + 0.14
	bs.brass.addCylinderBetween([3]float64{-hw * 0.94, 0.16, railZ}, [3]float64{hw * 0.94, 0.16, railZ}, 0.020, 0.020, 10, true, true)
	for i := range 5 {
		bx := -hw*0.86 + float64(i)*(hw*1.72/4.0)
		bs.brass.addCylinderBetween([3]float64{bx, 0.16, frontZ1}, [3]float64{bx, 0.16, railZ}, 0.012, 0.012, 8, true, true)
		bs.brass.addCylinder(bx, 0, railZ, 0.014, 0.012, 0.16, 8, true, true)
	}
	// Decorative brass Art Deco pilasters on front face + under-counter neon glow strip.
	for i := range 7 {
		px := -hw*0.88 + float64(i)*(hw*1.76/6.0)
		bs.brass.addBox(px-0.018, 0.08, frontZ1, px+0.018, barH-0.08, frontZ1+0.024)
	}
	bs.neon.addBox(-hw*0.92, barH-0.075, frontZ1+0.01, hw*0.92, barH-0.055, frontZ1+0.032)

	// Chrome draft beer / cocktail tap tower + bartender shaker & cocktails on counter.
	tapX := -hw * 0.42
	bs.brass.addCylinder(tapX, barH, frontZ0+0.18, 0.048, 0.042, 0.34, 12, true, true)
	bs.brass.addBox(tapX-0.14, barH+0.28, frontZ0+0.14, tapX+0.14, barH+0.34, frontZ0+0.22)
	for _, s := range []float64{-0.09, 0, 0.09} {
		bs.chrome.addCylinder(tapX+s, barH+0.34, frontZ0+0.19, 0.010, 0.016, 0.12, 8, true, true)
	}
	jzzcAddTableCandle(bs, hw*0.62, barH, frontZ1-0.08, 1.0, rng)
	jzzcAddCocktailGlass(bs, 0.18, barH, frontZ1-0.04, 1.0, true)
	jzzcAddCocktailGlass(bs, 0.42, barH, frontZ1-0.06, 1.0, false)

	// Tall mirrored Art Deco backbar shelving unit (-Z) with tiered liquor bottles & warm uplighting.
	backZ0, backZ1 := -hd, -hd+0.44
	bs.walnut.addBox(-hw, 0, backZ0, hw, barH-0.10, backZ1)
	bs.walnut.addBox(-hw, barH-0.10, backZ0, hw, h, backZ0+0.10)
	// Side columns + arched Art Deco crown.
	bs.walnut.addBox(-hw, barH-0.10, backZ0, -hw+0.16, h, backZ1)
	bs.walnut.addBox(hw-0.16, barH-0.10, backZ0, hw, h, backZ1)
	bs.brass.addBox(-hw-0.02, h-0.08, backZ0-0.02, hw+0.02, h, backZ1+0.02)

	// Three illuminated bottle shelves packed with procedural liquor bottles.
	shelfYs := []float64{barH + 0.06, barH + 0.46, barH + 0.86}
	for row, sy := range shelfYs {
		bs.walnut.addBox(-hw+0.16, sy-0.03, backZ0+0.08, hw-0.16, sy, backZ1-0.04)
		bs.candle.addBox(-hw+0.20, sy-0.004, backZ0+0.14, hw-0.20, sy+0.010, backZ0+0.19)
		count := 8 - row
		for i := range count {
			t := (float64(i) + 0.5) / float64(count)
			bx := -hw*0.80 + t*(hw*1.60) + rng.rangeF(-0.02, 0.02)
			bz := backZ0 + 0.26 + rng.rangeF(-0.02, 0.02)
			jzzcAddLiquorBottle(bs, bx, sy, bz, rng.rangeF(0.92, 1.08), rng)
		}
	}
	// Backbar neon marquee accent tube under the crown.
	bs.neon.addCylinderBetween([3]float64{-hw * 0.82, h - 0.16, backZ1 - 0.04}, [3]float64{hw * 0.82, h - 0.16, backZ1 - 0.04}, 0.014, 0.014, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 8: jazz-club-stage (Assembled Underground Jazz Club Stage & Lounge)
// -----------------------------------------------------------------------------

func jzzcBuildJazzClubStage(bs *jzzcBuilderSet, w, d, h float64, rng *jzzcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.10
	stageH := 0.46

	// Underground club dark slate floor slab.
	bs.slate.addBox(-hw, 0, -hd, hw, floorH, hd)

	// Raised walnut jazz stage platform at rear (-Z) with brass nosing and front steps.
	stageZ0, stageZ1 := -hd+0.12, -hd*0.02
	stageW := hw * 0.92
	bs.walnut.addBox(-stageW, floorH, stageZ0, stageW, stageH, stageZ1)
	bs.brass.addBox(-stageW-0.02, stageH-0.025, stageZ1-0.02, stageW+0.02, stageH+0.008, stageZ1+0.02)
	// Center stage steps.
	bs.walnut.addBox(-0.68, floorH, stageZ1, 0.68, floorH+(stageH-floorH)*0.52, stageZ1+0.34)
	bs.brass.addBox(-0.69, floorH+(stageH-floorH)*0.52-0.015, stageZ1+0.32, 0.69, floorH+(stageH-floorH)*0.52+0.008, stageZ1+0.35)

	// Pleated plush velvet stage backdrop curtain along the rear wall.
	pleats := 26
	pleatW := (stageW * 2.0) / float64(pleats)
	for i := range pleats {
		px := -stageW + (float64(i)+0.5)*pleatW
		zOff := rng.rangeF(-0.015, 0.015)
		bs.velvet.addCylinder(px, stageH, stageZ0+0.08+zOff, pleatW*0.56, pleatW*0.54, h-stageH-0.14, 8, true, true)
	}
	// Brass curtain valance rail & glowing neon "JAZZ" marquee sign centered on the backdrop.
	bs.brass.addBox(-stageW-0.06, h-0.16, stageZ0+0.02, stageW+0.06, h-0.04, stageZ0+0.20)
	jzzcAddJazzNeonSign(bs, 0, h-0.86, stageZ0+0.24, 2.50, 0.86)

	// Row of warm brass stage footlights along the front lip.
	for _, fx := range []float64{-2.8, -1.5, 1.5, 2.8} {
		jzzcAddStageFootlight(bs, fx, stageH, stageZ1-0.06, 0)
	}

	// Assemble grand piano on stage left (-X).
	var piano jzzcBuilderSet
	jzzcBuildGrandPiano(&piano, 1.56, 2.15, 1.72, rng)
	jzzcAppendSet(bs, &piano, [3]float64{-2.25, stageH, stageZ0 + 1.48}, 0, 0.62, 0, 0.88)

	// Assemble drum kit riser upstage center-right.
	var drums jzzcBuilderSet
	jzzcBuildDrumKitRiser(&drums, 2.35, 1.75, 1.52, rng)
	jzzcAppendSet(bs, &drums, [3]float64{0.85, stageH, stageZ0 + 1.18}, 0, -0.14, 0, 0.86)

	// Assemble upright bass stand on stage right (+X).
	var bass jzzcBuilderSet
	jzzcBuildUprightBassStand(&bass, 0.92, 0.78, 1.98, rng)
	jzzcAppendSet(bs, &bass, [3]float64{2.72, stageH, stageZ0 + 1.65}, 0, -0.42, 0, 0.95)

	// Assemble vintage brass mic stand front-center on stage.
	var mic jzzcBuilderSet
	jzzcBuildVintageMicStand(&mic, 0.48, 0.48, 1.68, rng)
	jzzcAppendSet(bs, &mic, [3]float64{-0.18, stageH, stageZ1 - 0.44}, 0, 0.08, 0, 1.0)

	// Front-of-house lounge seating: two velvet booths flanking two candlelit cocktail tables.
	var boothL jzzcBuilderSet
	jzzcBuildVelvetBooth(&boothL, 2.15, 1.48, 1.38, rng)
	jzzcAppendSet(bs, &boothL, [3]float64{-2.85, floorH, hd - 1.15}, 0, 0.28, 0, 0.92)

	var boothR jzzcBuilderSet
	jzzcBuildVelvetBooth(&boothR, 2.15, 1.48, 1.38, rng)
	jzzcAppendSet(bs, &boothR, [3]float64{2.85, floorH, hd - 1.15}, 0, -0.28, 0, 0.92)

	for _, tx := range []float64{-0.88, 0.96} {
		var tbl jzzcBuilderSet
		jzzcBuildCocktailTable(&tbl, 0.96, 0.96, 1.06, rng)
		jzzcAppendSet(bs, &tbl, [3]float64{tx, floorH, hd - 1.45}, 0, rng.rangeF(-0.3, 0.3), 0, 0.94)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with moody jazz club lighting
// -----------------------------------------------------------------------------

// BuildJazzclubSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated jazz club prop GLB asset under style-matched moody stage lighting.
func BuildJazzclubSceneDoc(glbRelPath string, report JazzclubReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.42
	el := 0.20
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := jzzcLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := jzzcResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = jzzcResolveStyle(DefaultJazzclubStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.08)
	fogMaxOp := float32(0.32)

	modelID := "jazzclub_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    jzzcRoundF32(camX),
			Y:    jzzcRoundF32(camY),
			PosZ: jzzcRoundF32(camZ),
			RotX: jzzcRoundF32(camPitch),
			RotY: jzzcRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "jazzclub_stage_key",
			Name: "Jazz Stage Warm Key Light",
			X:    jzzcRoundF32(cx - dist*0.42),
			Y:    jzzcRoundF32(cy + dist*1.08),
			PosZ: jzzcRoundF32(cz + dist*0.58),
			RotX: -0.68,
			RotY: -0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "jazzclub_neon_fill",
			Name: "Jazz Club Neon Accent Fill",
			X:    jzzcRoundF32(cx + spanX*0.64),
			Y:    jzzcRoundF32(max(1.4, spanY*0.92)),
			PosZ: jzzcRoundF32(cz + spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     jzzcRoundF32(max(12.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Jazzclub " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Jazzclub - " + report.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.skyZenith,
				Horizon: pal.skyHorizon,
				Ground:  pal.skyGround,
			},
			AmbientColor:     pal.ambientHex,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         pal.fogColor,
				Density:       pal.fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.14,
				HeightDensity: pal.fogDensity,
			},
			Tonemapping: "aces",
			Exposure:    &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildJazzclubSceneYAML builds, validates, and encodes the companion NSGo Game
// v4 `.scene.yaml` for a generated jazz club asset.
func BuildJazzclubSceneYAML(glbRelPath string, report JazzclubReport) ([]byte, error) {
	doc := BuildJazzclubSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate jazzclub scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode jazzclub scene: %w", err)
	}
	return raw, nil
}

func jzzcLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(jzzcClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func jzzcRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
