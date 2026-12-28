package scenewrinkle

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural underground catacomb, ossuary, and crypt prop presets for BuildCatacomb.
const (
	CatacombTypeSarcophagus       = "sarcophagus"
	CatacombTypeOssuaryAlcove     = "ossuary-alcove"
	CatacombTypeCryptGate         = "crypt-gate"
	CatacombTypeIronBrazier       = "iron-brazier"
	CatacombTypeRibbedVaultBay    = "ribbed-vault-bay"
	CatacombTypeReliquaryPedestal = "reliquary-pedestal"
	CatacombTypeCandleShrine      = "candle-shrine"
	CatacombTypeCatacombChamber   = "catacomb-chamber"
)

// Supported material and subterranean lighting styles for BuildCatacomb.
const (
	CatacombStyleParisLimestone = "paris-limestone"
	CatacombStyleGothicSlate    = "gothic-slate"
	CatacombStyleCursedObsidian = "cursed-obsidian"
	CatacombStyleDampMoss       = "damp-moss"
)

// Defaults for procedural underground catacomb asset generation.
const (
	DefaultCatacombType  = CatacombTypeSarcophagus
	DefaultCatacombStyle = CatacombStyleParisLimestone
	DefaultCatacombSeed  = int64(1)
)

// CatacombTypes returns all 8 supported catacomb prop presets in canonical order.
func CatacombTypes() []string {
	return []string{
		CatacombTypeSarcophagus,
		CatacombTypeOssuaryAlcove,
		CatacombTypeCryptGate,
		CatacombTypeIronBrazier,
		CatacombTypeRibbedVaultBay,
		CatacombTypeReliquaryPedestal,
		CatacombTypeCandleShrine,
		CatacombTypeCatacombChamber,
	}
}

// CatacombStyles returns all 4 supported catacomb styles in canonical order.
func CatacombStyles() []string {
	return []string{
		CatacombStyleParisLimestone,
		CatacombStyleGothicSlate,
		CatacombStyleCursedObsidian,
		CatacombStyleDampMoss,
	}
}

// CatacombOptions configures procedural underground catacomb and crypt dungeon
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type CatacombOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CatacombReport summarizes a generated procedural catacomb prop asset.
type CatacombReport struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type ctcbDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func ctcbDefaultDims(preset string) (ctcbDefaults, bool) {
	switch preset {
	case CatacombTypeSarcophagus:
		return ctcbDefaults{Width: 1.45, Depth: 2.55, Height: 1.35}, true
	case CatacombTypeOssuaryAlcove:
		return ctcbDefaults{Width: 2.40, Depth: 1.30, Height: 2.65}, true
	case CatacombTypeCryptGate:
		return ctcbDefaults{Width: 2.80, Depth: 0.90, Height: 3.20}, true
	case CatacombTypeIronBrazier:
		return ctcbDefaults{Width: 1.15, Depth: 1.15, Height: 1.65}, true
	case CatacombTypeRibbedVaultBay:
		return ctcbDefaults{Width: 4.20, Depth: 4.20, Height: 4.40}, true
	case CatacombTypeReliquaryPedestal:
		return ctcbDefaults{Width: 1.10, Depth: 1.10, Height: 1.95}, true
	case CatacombTypeCandleShrine:
		return ctcbDefaults{Width: 1.60, Depth: 0.95, Height: 1.85}, true
	case CatacombTypeCatacombChamber:
		return ctcbDefaults{Width: 8.80, Depth: 8.80, Height: 4.80}, true
	default:
		return ctcbDefaults{}, false
	}
}

type ctcbStyleSpec struct {
	limestoneRGB  [3]float32
	limestoneRgh  float32
	slateRGB      [3]float32
	slateRgh      float32
	boneRGB       [3]float32
	boneRgh       float32
	ironRGB       [3]float32
	ironRgh       float32
	ironMet       float32
	bronzeRGB     [3]float32
	bronzeRgh     float32
	bronzeMet     float32
	waxRGB        [3]float32
	waxRgh        float32
	mossRGB       [3]float32
	mossRgh       float32
	glassRGB      [3]float32
	flameRGB      [3]float32
	flameGain     float32
	wispRGB       [3]float32
	wispGain      float32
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

func ctcbResolveStyle(name string) (string, ctcbStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultCatacombStyle
	}
	switch s {
	case CatacombStyleParisLimestone:
		return s, ctcbStyleSpec{
			limestoneRGB:  [3]float32{0.62, 0.57, 0.48},
			limestoneRgh:  0.86,
			slateRGB:      [3]float32{0.25, 0.24, 0.23},
			slateRgh:      0.82,
			boneRGB:       [3]float32{0.82, 0.75, 0.61},
			boneRgh:       0.72,
			ironRGB:       [3]float32{0.24, 0.17, 0.14},
			ironRgh:       0.66,
			ironMet:       0.78,
			bronzeRGB:     [3]float32{0.58, 0.44, 0.24},
			bronzeRgh:     0.38,
			bronzeMet:     0.86,
			waxRGB:        [3]float32{0.91, 0.84, 0.68},
			waxRgh:        0.58,
			mossRGB:       [3]float32{0.22, 0.34, 0.17},
			mossRgh:       0.92,
			glassRGB:      [3]float32{0.76, 0.86, 0.88},
			flameRGB:      [3]float32{1.00, 0.62, 0.18},
			flameGain:     5.2,
			wispRGB:       [3]float32{0.46, 0.86, 0.92},
			wispGain:      2.8,
			skyZenith:     "#0d0b0a",
			skyHorizon:    "#211a14",
			skyGround:     "#100d0b",
			fogColor:      "#1d1712",
			keyHex:        "#ffb86c",
			fillHex:       "#5c788a",
			ambientHex:    "#2e251d",
			keyIntensity:  2.20,
			fillIntensity: 0.75,
			ambientInt:    0.28,
			iblInt:        0.30,
			fogDensity:    0.018,
		}, nil
	case CatacombStyleGothicSlate:
		return s, ctcbStyleSpec{
			limestoneRGB:  [3]float32{0.36, 0.39, 0.43},
			limestoneRgh:  0.80,
			slateRGB:      [3]float32{0.16, 0.18, 0.21},
			slateRgh:      0.74,
			boneRGB:       [3]float32{0.86, 0.84, 0.78},
			boneRgh:       0.68,
			ironRGB:       [3]float32{0.15, 0.16, 0.19},
			ironRgh:       0.54,
			ironMet:       0.86,
			bronzeRGB:     [3]float32{0.48, 0.44, 0.36},
			bronzeRgh:     0.34,
			bronzeMet:     0.88,
			waxRGB:        [3]float32{0.93, 0.91, 0.85},
			waxRgh:        0.54,
			mossRGB:       [3]float32{0.16, 0.26, 0.20},
			mossRgh:       0.90,
			glassRGB:      [3]float32{0.72, 0.82, 0.94},
			flameRGB:      [3]float32{1.00, 0.72, 0.30},
			flameGain:     4.8,
			wispRGB:       [3]float32{0.58, 0.80, 1.00},
			wispGain:      3.4,
			skyZenith:     "#080b12",
			skyHorizon:    "#192230",
			skyGround:     "#0b0e14",
			fogColor:      "#151c28",
			keyHex:        "#ffd494",
			fillHex:       "#4c6d94",
			ambientHex:    "#1e2836",
			keyIntensity:  2.05,
			fillIntensity: 0.92,
			ambientInt:    0.26,
			iblInt:        0.34,
			fogDensity:    0.020,
		}, nil
	case CatacombStyleCursedObsidian:
		return s, ctcbStyleSpec{
			limestoneRGB:  [3]float32{0.15, 0.14, 0.18},
			limestoneRgh:  0.48,
			slateRGB:      [3]float32{0.08, 0.08, 0.11},
			slateRgh:      0.42,
			boneRGB:       [3]float32{0.64, 0.62, 0.58},
			boneRgh:       0.78,
			ironRGB:       [3]float32{0.12, 0.11, 0.14},
			ironRgh:       0.50,
			ironMet:       0.90,
			bronzeRGB:     [3]float32{0.34, 0.42, 0.36},
			bronzeRgh:     0.42,
			bronzeMet:     0.82,
			waxRGB:        [3]float32{0.68, 0.66, 0.60},
			waxRgh:        0.62,
			mossRGB:       [3]float32{0.12, 0.24, 0.22},
			mossRgh:       0.88,
			glassRGB:      [3]float32{0.56, 0.92, 0.88},
			flameRGB:      [3]float32{0.24, 0.96, 0.78},
			flameGain:     5.6,
			wispRGB:       [3]float32{0.18, 0.92, 1.00},
			wispGain:      4.6,
			skyZenith:     "#04060a",
			skyHorizon:    "#0c1b22",
			skyGround:     "#05070b",
			fogColor:      "#0a181f",
			keyHex:        "#7ef5dc",
			fillHex:       "#385680",
			ambientHex:    "#101f26",
			keyIntensity:  2.10,
			fillIntensity: 0.85,
			ambientInt:    0.24,
			iblInt:        0.28,
			fogDensity:    0.024,
		}, nil
	case CatacombStyleDampMoss:
		return s, ctcbStyleSpec{
			limestoneRGB:  [3]float32{0.44, 0.47, 0.40},
			limestoneRgh:  0.88,
			slateRGB:      [3]float32{0.19, 0.22, 0.19},
			slateRgh:      0.84,
			boneRGB:       [3]float32{0.73, 0.70, 0.56},
			boneRgh:       0.76,
			ironRGB:       [3]float32{0.32, 0.19, 0.13},
			ironRgh:       0.74,
			ironMet:       0.68,
			bronzeRGB:     [3]float32{0.32, 0.50, 0.42},
			bronzeRgh:     0.48,
			bronzeMet:     0.74,
			waxRGB:        [3]float32{0.84, 0.79, 0.62},
			waxRgh:        0.64,
			mossRGB:       [3]float32{0.18, 0.42, 0.16},
			mossRgh:       0.94,
			glassRGB:      [3]float32{0.72, 0.84, 0.78},
			flameRGB:      [3]float32{1.00, 0.56, 0.16},
			flameGain:     5.0,
			wispRGB:       [3]float32{0.52, 0.92, 0.72},
			wispGain:      3.0,
			skyZenith:     "#070d09",
			skyHorizon:    "#18261c",
			skyGround:     "#0a100b",
			fogColor:      "#152218",
			keyHex:        "#ffc074",
			fillHex:       "#4a7058",
			ambientHex:    "#1e2e22",
			keyIntensity:  2.00,
			fillIntensity: 0.88,
			ambientInt:    0.30,
			iblInt:        0.32,
			fogDensity:    0.022,
		}, nil
	default:
		return "", ctcbStyleSpec{}, fmt.Errorf("scene: unsupported catacomb style %q (want one of: %s)", name, strings.Join(CatacombStyles(), ", "))
	}
}

type ctcbResolvedOpts struct {
	preset  string
	style   string
	palette ctcbStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims ctcbDefaults
	seed    int64
}

func ctcbIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func ctcbResolveOptions(opts CatacombOptions) (ctcbResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCatacombType
	}
	defs, ok := ctcbDefaultDims(preset)
	if !ok {
		return ctcbResolvedOpts{}, fmt.Errorf("scene: unsupported catacomb type %q (want one of: %s)", opts.Type, strings.Join(CatacombTypes(), ", "))
	}

	styleName, pal, err := ctcbResolveStyle(opts.Style)
	if err != nil {
		return ctcbResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !ctcbIsPosFinite(w) {
		return ctcbResolvedOpts{}, fmt.Errorf("scene: catacomb width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !ctcbIsPosFinite(d) {
		return ctcbResolvedOpts{}, fmt.Errorf("scene: catacomb depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !ctcbIsPosFinite(h) {
		return ctcbResolvedOpts{}, fmt.Errorf("scene: catacomb height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCatacombSeed
	}

	return ctcbResolvedOpts{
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

// ctcbRNG is a deterministic xorshift64* PRNG for catacomb prop generation.
type ctcbRNG struct {
	state uint64
}

func ctcbNewRNG(seed int64) *ctcbRNG {
	s := uint64(seed) ^ 0x4354434243525950
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &ctcbRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *ctcbRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *ctcbRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *ctcbRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// ctcbMeshBuilder accumulates geometry for one PBR material slot.
type ctcbMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type ctcbBuilderSet struct {
	limestone ctcbMeshBuilder
	slate     ctcbMeshBuilder
	bone      ctcbMeshBuilder
	iron      ctcbMeshBuilder
	bronze    ctcbMeshBuilder
	wax       ctcbMeshBuilder
	moss      ctcbMeshBuilder
	glass     ctcbMeshBuilder
	flame     ctcbMeshBuilder
	wisp      ctcbMeshBuilder
}

func (bs *ctcbBuilderSet) AllBuilders() []*ctcbMeshBuilder {
	return []*ctcbMeshBuilder{
		&bs.limestone,
		&bs.slate,
		&bs.bone,
		&bs.iron,
		&bs.bronze,
		&bs.wax,
		&bs.moss,
		&bs.glass,
		&bs.flame,
		&bs.wisp,
	}
}

func ctcbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ctcbVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func ctcbVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func ctcbVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func ctcbVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func ctcbVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func ctcbVecNorm(a [3]float64) [3]float64 {
	l := ctcbVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func ctcbToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func ctcbRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func ctcbPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *ctcbMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := ctcbVecSub(c, a)
	ac := ctcbVecSub(d, a)
	cr := ctcbVecCross(ab, ac)
	if ctcbVecLen(cr) < 1e-12 {
		return
	}
	n := ctcbVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := ctcbToVec3(n)
	b.Pos = append(b.Pos, ctcbToVec3(a), ctcbToVec3(c), ctcbToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, ctcbPlanarUV(a, n, uvScale), ctcbPlanarUV(c, n, uvScale), ctcbPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *ctcbMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := ctcbVecSub(c, a)
	ad := ctcbVecSub(e, a)
	cr := ctcbVecCross(ab, ad)
	if ctcbVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := ctcbVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := ctcbToVec3(n)
	b.Pos = append(b.Pos, ctcbToVec3(a), ctcbToVec3(c), ctcbToVec3(d), ctcbToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		ctcbPlanarUV(a, n, uvScale),
		ctcbPlanarUV(c, n, uvScale),
		ctcbPlanarUV(d, n, uvScale),
		ctcbPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *ctcbMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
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

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *ctcbMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return ctcbVecAdd(center, ctcbRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *ctcbMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := ctcbVecNorm([3]float64{nr * c0, ny, nr * s0})
		n1 := ctcbVecNorm([3]float64{nr * c1, ny, nr * s1})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rTop < 1e-6 {
			base := uint32(len(b.Pos))
			tip := [3]float64{cx, y1, cz}
			nMid := ctcbVecNorm(ctcbVecAdd(n0, n1))
			b.Pos = append(b.Pos, ctcbToVec3(p00), ctcbToVec3(tip), ctcbToVec3(p10))
			b.Nrm = append(b.Nrm, ctcbToVec3(n0), ctcbToVec3(nMid), ctcbToVec3(n1))
			b.Uv = append(b.Uv, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: 0.5 * (u0 + u1), Y: 1}, math3d.Vec2{X: u1, Y: 0})
			b.Idx = append(b.Idx, base, base+1, base+2)
		} else if rBot < 1e-6 {
			base := uint32(len(b.Pos))
			tip := [3]float64{cx, y0, cz}
			nMid := ctcbVecNorm(ctcbVecAdd(n0, n1))
			b.Pos = append(b.Pos, ctcbToVec3(tip), ctcbToVec3(p01), ctcbToVec3(p11))
			b.Nrm = append(b.Nrm, ctcbToVec3(nMid), ctcbToVec3(n0), ctcbToVec3(n1))
			b.Uv = append(b.Uv, math3d.Vec2{X: 0.5 * (u0 + u1), Y: 0}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
			b.Idx = append(b.Idx, base, base+1, base+2)
		} else {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ctcbToVec3(p00), ctcbToVec3(p01), ctcbToVec3(p11), ctcbToVec3(p10))
			b.Nrm = append(b.Nrm, ctcbToVec3(n0), ctcbToVec3(n0), ctcbToVec3(n1), ctcbToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}

		if capBot && rBot >= 1e-6 {
			center := [3]float64{cx, y0, cz}
			b.AddTri(center, p00, p10, 1.0)
		}
		if capTop && rTop >= 1e-6 {
			center := [3]float64{cx, y1, cz}
			b.AddTri(center, p11, p01, 1.0)
		}
	}
}

func (b *ctcbMeshBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	dir := ctcbVecSub(p1, p0)
	length := ctcbVecLen(dir)
	if segs < 3 || length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	w := ctcbVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := ctcbVecNorm(ctcbVecCross(ref, w))
	v := ctcbVecCross(w, u)

	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nw := dr / slopeLen
	nr := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := ctcbVecAdd(ctcbVecScale(u, c0), ctcbVecScale(v, s0))
		rad1 := ctcbVecAdd(ctcbVecScale(u, c1), ctcbVecScale(v, s1))

		q00 := ctcbVecAdd(p0, ctcbVecScale(rad0, r0))
		q10 := ctcbVecAdd(p0, ctcbVecScale(rad1, r0))
		q11 := ctcbVecAdd(p1, ctcbVecScale(rad1, r1))
		q01 := ctcbVecAdd(p1, ctcbVecScale(rad0, r1))

		n0 := ctcbVecNorm(ctcbVecAdd(ctcbVecScale(rad0, nr), ctcbVecScale(w, nw)))
		n1 := ctcbVecNorm(ctcbVecAdd(ctcbVecScale(rad1, nr), ctcbVecScale(w, nw)))

		tu0 := float32(float64(i) / float64(segs))
		tu1 := float32(float64(i+1) / float64(segs))

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, ctcbToVec3(q00), ctcbToVec3(q10), ctcbToVec3(q11), ctcbToVec3(q01))
		b.Nrm = append(b.Nrm, ctcbToVec3(n0), ctcbToVec3(n1), ctcbToVec3(n1), ctcbToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: tu0, Y: 0},
			math3d.Vec2{X: tu1, Y: 0},
			math3d.Vec2{X: tu1, Y: float32(length)},
			math3d.Vec2{X: tu0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)

		if capEnds {
			if r0 >= 1e-6 {
				b.AddTri(p0, q10, q00, 1.0)
			}
			if r1 >= 1e-6 {
				b.AddTri(p1, q01, q11, 1.0)
			}
		}
	}
}

func (b *ctcbMeshBuilder) AddEllipsoid(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
	}
	nrm := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return ctcbVecNorm([3]float64{
			(sp * ct) / rx,
			cp / ry,
			(sp * st) / rz,
		})
	}

	for i := range stacks {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float32(float64(i) / float64(stacks))
		v1 := float32(float64(i+1) / float64(stacks))
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))

			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)

			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, ctcbToVec3(p00), ctcbToVec3(p01), ctcbToVec3(p11), ctcbToVec3(p10))
				b.Nrm = append(b.Nrm,
					ctcbToVec3(nrm(phi0, th0)),
					ctcbToVec3(nrm(phi0, th1)),
					ctcbToVec3(nrm(phi1, th1)),
					ctcbToVec3(nrm(phi1, th0)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *ctcbMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := ctcbVecAdd(center, ctcbRotEuler(lp, rx, ry, rz))
		n := ctcbVecNorm(ctcbRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ctcbToVec3(p00), ctcbToVec3(p01), ctcbToVec3(p11), ctcbToVec3(p10))
			b.Nrm = append(b.Nrm, ctcbToVec3(n00), ctcbToVec3(n01), ctcbToVec3(n11), ctcbToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addPointedArchVoussoirs builds a Gothic pointed arch of carved stone voussoirs in the XY plane centered at (cx, springY, cz).
func (b *ctcbMeshBuilder) addPointedArchVoussoirs(cx, springY, cz, halfSpan, rise, thick, depth float64, segsPerSide int) {
	if segsPerSide < 3 || halfSpan < 1e-4 || rise < 1e-4 {
		return
	}
	// Each side follows a quadratic/circular arc from (±halfSpan, springY) to (0, springY+rise).
	for side := -1.0; side <= 1.0; side += 2.0 {
		for i := range segsPerSide {
			t0 := float64(i) / float64(segsPerSide)
			t1 := float64(i+1) / float64(segsPerSide)
			tm := 0.5 * (t0 + t1)

			// Smooth Gothic curve: x goes from side*halfSpan -> 0, y goes from 0 -> rise.
			x0 := side * halfSpan * math.Cos(t0*math.Pi*0.5)
			y0 := springY + rise*math.Sin(t0*math.Pi*0.5)
			x1 := side * halfSpan * math.Cos(t1*math.Pi*0.5)
			y1 := springY + rise*math.Sin(t1*math.Pi*0.5)

			xm := 0.5 * (x0 + x1)
			ym := 0.5 * (y0 + y1)
			dx := x1 - x0
			dy := y1 - y0
			segLen := math.Sqrt(dx*dx+dy*dy) * 1.06
			ang := math.Atan2(dy, dx)

			// Alternate slight depth relief for carved stone voussoirs.
			relief := 1.0
			if i%2 == 0 {
				relief = 1.08
			}
			// Outward offset by half thickness along normal.
			nx := -dy / math.Max(1e-6, math.Sqrt(dx*dx+dy*dy)) * side
			ny := dx / math.Max(1e-6, math.Sqrt(dx*dx+dy*dy)) * side
			if ny < 0 {
				nx, ny = -nx, -ny
			}
			_ = tm
			center := [3]float64{cx + xm + nx*thick*0.45, ym + ny*thick*0.45, cz}
			b.AddOrientedBox(center, segLen, thick, depth*relief, 0, 0, ang)
		}
	}
}

func (b *ctcbMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := ctcbVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = ctcbToVec3(n)
		}
	}
}

func (b *ctcbMeshBuilder) InternalAppendFrom(src *ctcbMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		pr := ctcbVecAdd(offset, ctcbRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := ctcbVecNorm(ctcbRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, ctcbToVec3(pr))
		b.Nrm = append(b.Nrm, ctcbToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func ctcbAppendSet(dst, src *ctcbBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func ctcbSetBoundsY(bs *ctcbBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.Pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// -----------------------------------------------------------------------------
// Reusable catacomb detail helpers (skulls, bones, candles, flames, moss)
// -----------------------------------------------------------------------------

// ctcbAddSkull builds a stylized human cranium facing +Z (rotated by yaw around Y).
func ctcbAddSkull(bs *ctcbBuilderSet, center [3]float64, scale, yaw float64) {
	var local ctcbBuilderSet
	// Cranium dome
	local.bone.AddEllipsoid([3]float64{0, 0.045 * scale, -0.01 * scale}, 0.082*scale, 0.095*scale, 0.098*scale, 7, 10)
	// Brow ridge
	local.bone.AddOrientedBox([3]float64{0, 0.055 * scale, 0.072 * scale}, 0.115*scale, 0.022*scale, 0.032*scale, 0.08, 0, 0)
	// Cheekbones / maxilla
	local.bone.AddEllipsoid([3]float64{-0.042 * scale, -0.005 * scale, 0.058 * scale}, 0.030*scale, 0.028*scale, 0.032*scale, 5, 8)
	local.bone.AddEllipsoid([3]float64{0.042 * scale, -0.005 * scale, 0.058 * scale}, 0.030*scale, 0.028*scale, 0.032*scale, 5, 8)
	// Upper jaw & teeth block
	local.bone.AddBox(-0.042*scale, -0.055*scale, 0.035*scale, 0.042*scale, -0.008*scale, 0.088*scale)
	// Dark recessed eye sockets and nasal cavity (using dark slate for shadow depth)
	local.slate.AddEllipsoid([3]float64{-0.030 * scale, 0.028 * scale, 0.078 * scale}, 0.020*scale, 0.018*scale, 0.014*scale, 5, 8)
	local.slate.AddEllipsoid([3]float64{0.030 * scale, 0.028 * scale, 0.078 * scale}, 0.020*scale, 0.018*scale, 0.014*scale, 5, 8)
	local.slate.AddOrientedBox([3]float64{0, 0.002 * scale, 0.084 * scale}, 0.018*scale, 0.024*scale, 0.014*scale, 0, 0, 0)

	ctcbAppendSet(bs, &local, center, 0, yaw, 0, 1.0)
}

// ctcbAddFemur builds a long bone shaft between p0 and p1 with rounded condyle knobs at both ends.
func ctcbAddFemur(bs *ctcbBuilderSet, p0, p1 [3]float64, radius float64) {
	bs.bone.AddTube(p0, p1, radius, radius, 7, true)
	dir := ctcbVecSub(p1, p0)
	l := ctcbVecLen(dir)
	if l < 1e-5 {
		return
	}
	w := ctcbVecScale(dir, 1.0/l)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := ctcbVecNorm(ctcbVecCross(ref, w))
	knob := radius * 1.45
	for _, end := range [][3]float64{p0, p1} {
		bs.bone.AddEllipsoid(ctcbVecAdd(end, ctcbVecScale(u, radius*0.7)), knob, knob*0.85, knob*0.85, 5, 6)
		bs.bone.AddEllipsoid(ctcbVecAdd(end, ctcbVecScale(u, -radius*0.7)), knob, knob*0.85, knob*0.85, 5, 6)
	}
}

// ctcbAddCandle places a melted beeswax candle with wick, wax drips, and emissive flame.
func ctcbAddCandle(bs *ctcbBuilderSet, x, y, z, radius, height float64, rng *ctcbRNG) {
	// Melted wax puddle at base
	bs.wax.AddCylinder(x, y, z, radius*1.55, radius*1.25, 0.014, 10, true, true)
	// Main candle body
	bs.wax.AddCylinder(x, y+0.012, z, radius, radius*0.92, height, 10, false, true)
	// Wax drips down the side
	for d := range 2 {
		ang := rng.RangeF(0, 2*math.Pi)
		dripH := height * rng.RangeF(0.32, 0.72)
		dx := x + math.Cos(ang)*radius*0.92
		dz := z + math.Sin(ang)*radius*0.92
		bs.wax.AddCylinder(dx, y+height-dripH, dz, radius*0.24, radius*0.18, dripH, 6, true, true)
		_ = d
	}
	// Charred wick
	topY := y + 0.012 + height
	bs.iron.AddCylinder(x, topY, z, radius*0.10, radius*0.07, 0.022, 6, false, true)
	// Emissive teardrop flame
	flameH := ctcbClamp(height*0.36, 0.045, 0.11)
	flameR := radius * 0.58
	bs.flame.AddEllipsoid([3]float64{x, topY + 0.018 + flameH*0.42, z}, flameR, flameH*0.58, flameR, 6, 8)
	bs.flame.AddCylinder(x, topY+0.018+flameH*0.45, z, flameR*0.62, 0.002, flameH*0.62, 6, false, false)
}

// ctcbAddFlamePlume builds a layered torch/brazier fire plume with subtle spectral wisp halo.
func ctcbAddFlamePlume(bs *ctcbBuilderSet, cx, y, cz, radius, height float64, rng *ctcbRNG) {
	// Glowing ember base
	bs.flame.AddEllipsoid([3]float64{cx, y + height*0.10, cz}, radius*0.95, height*0.16, radius*0.95, 6, 10)
	// Central flame tongue
	bs.flame.AddCylinder(cx, y+height*0.08, cz, radius*0.58, 0.008, height*0.92, 8, false, false)
	// 4 outer curling flame tongues
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + rng.RangeF(-0.25, 0.25)
		ox := cx + math.Cos(ang)*radius*0.42
		oz := cz + math.Sin(ang)*radius*0.42
		th := height * rng.RangeF(0.55, 0.82)
		bs.flame.AddTube([3]float64{ox, y + height*0.06, oz}, [3]float64{cx + math.Cos(ang)*radius*0.15, y + th, cz + math.Sin(ang)*radius*0.15}, radius*0.30, 0.006, 6, false)
	}
	// Faint translucent wisp rising above flame
	bs.wisp.AddEllipsoid([3]float64{cx, y + height*0.62, cz}, radius*0.52, height*0.48, radius*0.52, 6, 8)
}

// ctcbAddMossPatch adds a low organic cluster of damp moss mounds at (cx, y, cz).
func ctcbAddMossPatch(bs *ctcbBuilderSet, cx, y, cz, radius float64, rng *ctcbRNG) {
	bs.moss.AddEllipsoid([3]float64{cx, y + radius*0.14, cz}, radius, radius*0.24, radius*0.85, 5, 8)
	for range 3 {
		ang := rng.RangeF(0, 2*math.Pi)
		dist := radius * rng.RangeF(0.35, 0.78)
		subR := radius * rng.RangeF(0.35, 0.60)
		bs.moss.AddEllipsoid([3]float64{cx + math.Cos(ang)*dist, y + subR*0.14, cz + math.Sin(ang)*dist}, subR, subR*0.25, subR*0.9, 4, 7)
	}
}

// -----------------------------------------------------------------------------
// BuildCatacomb entry point
// -----------------------------------------------------------------------------

// BuildCatacomb generates a deterministic procedural underground catacomb,
// ossuary alcove, sarcophagus, or crypt dungeon prop asset aligned flush to y = 0
// with clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildCatacomb(opts CatacombOptions) (*scenemodel.Built, CatacombReport, error) {
	norm, err := ctcbResolveOptions(opts)
	if err != nil {
		return nil, CatacombReport{}, err
	}

	rng := ctcbNewRNG(norm.seed)
	var bs ctcbBuilderSet

	switch norm.preset {
	case CatacombTypeSarcophagus:
		ctcbBuildSarcophagus(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeOssuaryAlcove:
		ctcbBuildOssuaryAlcove(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeCryptGate:
		ctcbBuildCryptGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeIronBrazier:
		ctcbBuildIronBrazier(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeRibbedVaultBay:
		ctcbBuildRibbedVaultBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeReliquaryPedestal:
		ctcbBuildReliquaryPedestal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeCandleShrine:
		ctcbBuildCandleShrine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CatacombTypeCatacombChamber:
		ctcbBuildCatacombChamber(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := ctcbSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type ctcbSlot struct {
		name         string
		builder      *ctcbMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []ctcbSlot{
		{
			name:      "carved_limestone",
			builder:   &bs.limestone,
			color:     math3d.Vec4{X: pal.limestoneRGB[0], Y: pal.limestoneRGB[1], Z: pal.limestoneRGB[2], W: 1.0},
			roughness: pal.limestoneRgh,
			metallic:  0.02,
		},
		{
			name:      "dark_slate",
			builder:   &bs.slate,
			color:     math3d.Vec4{X: pal.slateRGB[0], Y: pal.slateRGB[1], Z: pal.slateRGB[2], W: 1.0},
			roughness: pal.slateRgh,
			metallic:  0.04,
		},
		{
			name:      "aged_bone",
			builder:   &bs.bone,
			color:     math3d.Vec4{X: pal.boneRGB[0], Y: pal.boneRGB[1], Z: pal.boneRGB[2], W: 1.0},
			roughness: pal.boneRgh,
			metallic:  0.00,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRgh,
			metallic:  pal.ironMet,
		},
		{
			name:      "tarnished_bronze",
			builder:   &bs.bronze,
			color:     math3d.Vec4{X: pal.bronzeRGB[0], Y: pal.bronzeRGB[1], Z: pal.bronzeRGB[2], W: 1.0},
			roughness: pal.bronzeRgh,
			metallic:  pal.bronzeMet,
		},
		{
			name:      "beeswax_candle",
			builder:   &bs.wax,
			color:     math3d.Vec4{X: pal.waxRGB[0], Y: pal.waxRGB[1], Z: pal.waxRGB[2], W: 1.0},
			roughness: pal.waxRgh,
			metallic:  0.00,
		},
		{
			name:      "damp_moss",
			builder:   &bs.moss,
			color:     math3d.Vec4{X: pal.mossRGB[0], Y: pal.mossRGB[1], Z: pal.mossRGB[2], W: 1.0},
			roughness: pal.mossRgh,
			metallic:  0.00,
		},
		{
			name:         "reliquary_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "torch_flame",
			builder:   &bs.flame,
			color:     math3d.Vec4{X: pal.flameRGB[0], Y: pal.flameRGB[1], Z: pal.flameRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.00,
			emissive: math3d.Vec3{
				X: pal.flameRGB[0] * pal.flameGain,
				Y: pal.flameRGB[1] * pal.flameGain,
				Z: pal.flameRGB[2] * pal.flameGain,
			},
		},
		{
			name:        "crypt_wisp",
			builder:     &bs.wisp,
			color:       math3d.Vec4{X: pal.wispRGB[0], Y: pal.wispRGB[1], Z: pal.wispRGB[2], W: 0.44},
			roughness:   0.10,
			metallic:    0.02,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			emissive: math3d.Vec3{
				X: pal.wispRGB[0] * pal.wispGain,
				Y: pal.wispRGB[1] * pal.wispGain,
				Z: pal.wispRGB[2] * pal.wispGain,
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
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CatacombReport{}, fmt.Errorf("scene: catacomb %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, CatacombReport{}, fmt.Errorf("scene: catacomb %q produced no geometry", norm.preset)
	}

	nodeName := "catacomb_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CatacombReport{}, err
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

	report := CatacombReport{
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
// Preset 1: sarcophagus
// -----------------------------------------------------------------------------

func ctcbBuildSarcophagus(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 1. Two-tier stepped dark slate plinth resting flush on y = 0.
	tier1H := h * 0.11
	tier2H := h * 0.09
	bs.slate.AddBox(-hw, 0, -hd, hw, tier1H, hd)
	bs.slate.AddBox(-hw*0.88, tier1H, -hd*0.92, hw*0.88, tier1H+tier2H, hd*0.92)

	// 2. Carved limestone sarcophagus chest with tapered cornice & corner pilasters.
	bodyY0 := tier1H + tier2H
	bodyH := h * 0.48
	bodyY1 := bodyY0 + bodyH
	bw := w * 0.72
	bd := d * 0.80
	bhw := bw * 0.5
	bhd := bd * 0.5

	// Lower molding & main casket core
	bs.limestone.AddBox(-bhw*1.06, bodyY0, -bhd*1.04, bhw*1.06, bodyY0+0.07, bhd*1.04)
	bs.limestone.AddBox(-bhw, bodyY0+0.07, -bhd, bhw, bodyY1-0.06, bhd)
	// Upper overhanging cornice
	bs.limestone.AddBox(-bhw*1.08, bodyY1-0.06, -bhd*1.05, bhw*1.08, bodyY1, bhd*1.05)

	// Four fluted corner pilasters with bronze corner bosses
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (bhw + 0.02)
			pz := sz * (bhd + 0.02)
			bs.limestone.AddBox(px-0.055, bodyY0+0.05, pz-0.055, px+0.055, bodyY1-0.04, pz+0.055)
			bs.bronze.AddEllipsoid([3]float64{px + sx*0.045, bodyY0 + bodyH*0.5, pz + sz*0.045}, 0.032, 0.032, 0.032, 5, 8)
		}
	}

	// Side Gothic blind-arcade pilasters and recessed slate panels with bronze ring handles
	for _, sx := range []float64{-1, 1} {
		for i := range 4 {
			zf := -bhd*0.72 + float64(i)*(bd*0.72/3.0)
			bs.limestone.AddBox(sx*(bhw-0.01), bodyY0+0.09, zf-0.035, sx*(bhw+0.045), bodyY1-0.08, zf+0.035)
		}
		for i := range 3 {
			zMid := -bhd*0.48 + float64(i)*bhd*0.48
			bs.slate.AddBox(sx*(bhw+0.002), bodyY0+0.13, zMid-0.18, sx*(bhw+0.018), bodyY1-0.13, zMid+0.18)
			// Bronze ring pull on center and outer panels
			bs.bronze.AddTorus([3]float64{sx * (bhw + 0.052), bodyY0 + bodyH*0.48, zMid}, 0.058, 0.011, 12, 6, 0, 0, math.Pi*0.5)
			bs.bronze.AddEllipsoid([3]float64{sx * (bhw + 0.030), bodyY0 + bodyH*0.56, zMid}, 0.026, 0.026, 0.026, 5, 8)
		}
	}

	// Front & back skull emblem reliefs
	for _, sz := range []float64{-1, 1} {
		yaw := 0.0
		if sz < 0 {
			yaw = math.Pi
		}
		bs.bronze.AddBox(-0.20, bodyY0+0.15, sz*(bhd+0.012), 0.20, bodyY1-0.15, sz*(bhd+0.028))
		ctcbAddSkull(bs, [3]float64{0, bodyY0 + bodyH*0.50, sz * (bhd + 0.055)}, 0.92, yaw)
	}

	// 3. Heavy gabled stone lid (slightly askew by seed, revealing ghostly wisp seam).
	lidYaw := rng.RangeF(-0.08, 0.08)
	lidSlideX := rng.RangeF(-0.06, 0.06)
	var lid ctcbBuilderSet
	lidBaseH := 0.09
	lidRidgeH := h * 0.24
	lidHW := bhw * 1.12
	lidHD := bhd * 1.08

	// Lid slab base
	lid.limestone.AddBox(-lidHW, 0, -lidHD, lidHW, lidBaseH, lidHD)
	// Pitched gabled roof slopes
	slopeW := math.Sqrt(lidHW*lidHW + lidRidgeH*lidRidgeH)
	slopeAng := math.Atan2(lidRidgeH, lidHW)
	lid.limestone.AddOrientedBox([3]float64{-lidHW * 0.48, lidBaseH + lidRidgeH*0.44, 0}, slopeW*0.96, 0.075, lidHD*1.92, 0, 0, slopeAng)
	lid.limestone.AddOrientedBox([3]float64{lidHW * 0.48, lidBaseH + lidRidgeH*0.44, 0}, slopeW*0.96, 0.075, lidHD*1.92, 0, 0, -slopeAng)
	// Central ridge beam & sculpted sword/cross relief in bronze
	lid.limestone.AddBox(-0.10, lidBaseH, -lidHD*0.96, 0.10, lidBaseH+lidRidgeH*0.92, lidHD*0.96)
	lid.bronze.AddBox(-0.045, lidBaseH+lidRidgeH*0.86, -lidHD*0.72, 0.045, lidBaseH+lidRidgeH*1.04, lidHD*0.72)
	lid.bronze.AddBox(-0.24, lidBaseH+lidRidgeH*0.82, -lidHD*0.30, 0.24, lidBaseH+lidRidgeH*0.98, -lidHD*0.21)
	// Four corner acroteria finials on the lid
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lid.limestone.AddCylinder(sx*lidHW*0.88, lidBaseH, sz*lidHD*0.88, 0.065, 0.025, 0.14, 8, false, true)
		}
	}
	ctcbAppendSet(bs, &lid, [3]float64{lidSlideX, bodyY1 + 0.008, 0}, 0, lidYaw, 0, 1.0)

	// Spectral crypt wisp seeping from the cracked lid seam
	bs.wisp.AddEllipsoid([3]float64{lidSlideX * 0.5, bodyY1 + 0.02, 0}, bhw*0.88, 0.032, bhd*0.86, 5, 10)
	bs.wisp.AddEllipsoid([3]float64{lidSlideX - 0.14, bodyY1 + 0.14, bhd * 0.32}, 0.09, 0.18, 0.09, 5, 8)

	// 4. Votive candles on the front plinth corner + damp moss tufts
	ctcbAddCandle(bs, -hw*0.76, tier1H, hd*0.80, 0.030, rng.RangeF(0.14, 0.22), rng)
	ctcbAddCandle(bs, -hw*0.64, tier1H, hd*0.84, 0.024, rng.RangeF(0.09, 0.15), rng)
	ctcbAddCandle(bs, hw*0.74, tier1H, -hd*0.78, 0.028, rng.RangeF(0.12, 0.19), rng)
	ctcbAddMossPatch(bs, hw*0.72, tier1H, hd*0.72, 0.18, rng)
	ctcbAddMossPatch(bs, -hw*0.70, 0, -hd*0.78, 0.22, rng)
}

// -----------------------------------------------------------------------------
// Preset 2: ossuary-alcove
// -----------------------------------------------------------------------------

func ctcbBuildOssuaryAlcove(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 1. Stone plinth base and recessed back wall
	plinthH := 0.24
	bs.slate.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	wallThick := d * 0.24
	bs.limestone.AddBox(-hw, plinthH, -hd, hw, h, -hd+wallThick)

	// Side cheek walls framing the recessed niche
	pierW := w * 0.18
	bs.limestone.AddBox(-hw, plinthH, -hd+wallThick, -hw+pierW, h*0.86, hd*0.82)
	bs.limestone.AddBox(hw-pierW, plinthH, -hd+wallThick, hw, h*0.86, hd*0.82)

	// Molded pilaster capitals & cornices
	springY := h * 0.64
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - pierW*0.5)
		bs.slate.AddBox(px-pierW*0.58, springY-0.07, -hd+wallThick, px+pierW*0.58, springY+0.04, hd*0.92)
		bs.limestone.AddBox(px-pierW*0.52, plinthH, hd*0.62, px+pierW*0.52, springY-0.07, hd*0.86)
	}

	// Pointed Gothic arch voussoirs spanning the niche
	nicheHW := hw - pierW
	archRise := h - springY - 0.14
	bs.limestone.addPointedArchVoussoirs(0, springY, hd*0.66, nicheHW, archRise, 0.18, d*0.36, 7)
	// Top cornice cap
	bs.slate.AddBox(-hw*1.04, h-0.12, -hd, hw*1.04, h, hd*0.94)

	// Bronze dedication plaque mounted above the arch keystone
	bs.bronze.AddBox(-0.34, h-0.36, hd*0.76, 0.34, h-0.16, hd*0.84)

	// 2. Stacked ossuary bone wall inside the alcove (courses of femurs + rows of skulls)
	nicheBackZ := -hd + wallThick + 0.04
	boneFrontZ := hd * 0.44
	shelfH := plinthH + 0.10
	bs.slate.AddBox(-nicheHW, plinthH, nicheBackZ, nicheHW, shelfH, boneFrontZ+0.12)

	// Lower stacked femur wall (6 rows)
	rowH := 0.115
	yCur := shelfH + 0.045
	for row := range 6 {
		cols := 11
		for c := range cols {
			t := (float64(c) + 0.5) / float64(cols)
			x := -nicheHW*0.92 + t*(nicheHW*1.84) + rng.RangeF(-0.015, 0.015)
			y := yCur + rng.RangeF(-0.008, 0.008)
			zFront := boneFrontZ - 0.04 + rng.RangeF(-0.03, 0.03)
			ctcbAddFemur(bs, [3]float64{x, y, nicheBackZ + 0.05}, [3]float64{x, y, zFront}, 0.026)
		}
		yCur += rowH
		_ = row
	}

	// Prominent horizontal band of human skulls across the midsection
	skullCount := 7
	skullY := yCur + 0.08
	for i := range skullCount {
		t := (float64(i) + 0.5) / float64(skullCount)
		x := -nicheHW*0.88 + t*(nicheHW*1.76)
		yaw := rng.RangeF(-0.24, 0.24)
		ctcbAddSkull(bs, [3]float64{x, skullY + rng.RangeF(-0.01, 0.01), boneFrontZ - 0.06}, rng.RangeF(0.92, 1.06), yaw)
	}

	// Upper bone courses tapering into the pointed arch
	yCur = skullY + 0.16
	for row := range 5 {
		frac := float64(row) / 5.0
		rowHW := nicheHW * (0.90 - frac*0.36)
		cols := max(4, int(math.Round(10*(1.0-frac*0.4))))
		for c := range cols {
			t := (float64(c) + 0.5) / float64(cols)
			x := -rowHW + t*(2*rowHW) + rng.RangeF(-0.012, 0.012)
			zFront := boneFrontZ - 0.08 + rng.RangeF(-0.025, 0.025)
			ctcbAddFemur(bs, [3]float64{x, yCur, nicheBackZ + 0.05}, [3]float64{x, yCur, zFront}, 0.024)
		}
		if row == 2 {
			// Second upper skull accent triad
			for _, sx := range []float64{-0.36, 0.0, 0.36} {
				ctcbAddSkull(bs, [3]float64{sx, yCur + 0.09, boneFrontZ - 0.05}, 0.90, rng.RangeF(-0.18, 0.18))
			}
			yCur += 0.14
		}
		yCur += rowH * 0.95
	}

	// 3. Wrought-iron retaining bars across the lower ossuary & flickering votive candles
	bs.iron.AddBox(-nicheHW, shelfH+0.02, boneFrontZ+0.06, nicheHW, shelfH+0.06, boneFrontZ+0.10)
	for _, sx := range []float64{-0.65, 0.0, 0.65} {
		bs.iron.AddCylinder(sx*nicheHW, plinthH, boneFrontZ+0.08, 0.016, 0.016, 0.52, 8, false, true)
	}
	ctcbAddCandle(bs, -nicheHW*0.62, shelfH, boneFrontZ+0.03, 0.026, rng.RangeF(0.12, 0.20), rng)
	ctcbAddCandle(bs, nicheHW*0.58, shelfH, boneFrontZ+0.04, 0.028, rng.RangeF(0.14, 0.22), rng)
	ctcbAddCandle(bs, nicheHW*0.44, shelfH, boneFrontZ+0.06, 0.022, rng.RangeF(0.08, 0.14), rng)
	ctcbAddMossPatch(bs, -hw*0.78, plinthH, hd*0.78, 0.16, rng)
	ctcbAddMossPatch(bs, hw*0.72, 0, hd*0.80, 0.18, rng)
}

// -----------------------------------------------------------------------------
// Preset 3: crypt-gate
// -----------------------------------------------------------------------------

func ctcbBuildCryptGate(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 1. Stepped stone threshold & quoined stone jamb piers
	threshH := 0.14
	bs.slate.AddBox(-hw, 0, -hd, hw, threshH, hd)

	jambW := w * 0.20
	openHW := hw - jambW
	springY := h * 0.62

	for _, sx := range []float64{-1, 1} {
		x0 := sx * openHW
		x1 := sx * hw
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Base block
		bs.slate.AddBox(x0-0.03, threshH, -hd*0.96, x1+0.03, threshH+0.22, hd*0.96)
		// Quoined ashlar courses up to arch springline
		courses := 7
		courseH := (springY - (threshH + 0.22)) / float64(courses)
		for i := range courses {
			y0 := threshH + 0.22 + float64(i)*courseH
			relief := 0.0
			if i%2 == 0 {
				relief = 0.035
			}
			bs.limestone.AddBox(x0-relief*0.4, y0, -hd*0.84-relief, x1+relief*0.4, y0+courseH-0.015, hd*0.84+relief)
		}
		// Capital impost
		bs.slate.AddBox(x0-0.05, springY-0.06, -hd*0.98, x1+0.05, springY+0.05, hd*0.98)
	}

	// Pointed stone arch & heavy keystone
	archRise := h - springY - 0.18
	bs.limestone.addPointedArchVoussoirs(0, springY, 0, openHW, archRise, 0.24, d*0.86, 8)
	// Keystone with bronze skull crest
	bs.slate.AddBox(-0.16, h-0.36, -hd*0.96, 0.16, h, hd*0.96)
	ctcbAddSkull(bs, [3]float64{0, h - 0.20, hd * 0.98}, 0.85, 0)

	// 2. Rusted wrought-iron portcullis / double crypt gate grille
	gateZ := 0.0
	barCount := 9
	for i := range barCount {
		t := (float64(i) + 0.5) / float64(barCount)
		x := -openHW*0.92 + t*(openHW*1.84)
		// Compute height under pointed arch
		nx := math.Abs(x) / openHW
		archY := springY + archRise*math.Sqrt(max(0.0, 1.0-nx*nx))
		barTop := min(archY-0.06, h-0.26)
		bs.iron.AddCylinder(x, threshH, gateZ, 0.020, 0.020, barTop-threshH, 8, true, false)
		// Spear finial tip
		bs.iron.AddCylinder(x, barTop, gateZ, 0.030, 0.003, 0.11, 6, false, false)
	}

	// Horizontal forged iron lock rails & rivet plates
	for _, frac := range []float64{0.18, 0.48, 0.78} {
		ry := threshH + (springY-threshH)*frac
		bs.iron.AddBox(-openHW, ry-0.032, gateZ-0.032, openHW, ry+0.032, gateZ+0.032)
		// Rivet studs along the rail
		for r := range 7 {
			rx := -openHW*0.85 + float64(r)*(openHW*1.70/6.0)
			bs.bronze.AddEllipsoid([3]float64{rx, ry, gateZ + 0.036}, 0.016, 0.016, 0.012, 4, 6)
			bs.bronze.AddEllipsoid([3]float64{rx, ry, gateZ - 0.036}, 0.016, 0.016, 0.012, 4, 6)
		}
	}

	// Central iron lock plate, heavy ring, and hanging chain loop
	lockY := threshH + (springY-threshH)*0.48
	bs.iron.AddBox(-0.14, lockY-0.14, gateZ-0.045, 0.14, lockY+0.14, gateZ+0.045)
	bs.bronze.AddTorus([3]float64{0, lockY - 0.02, gateZ + 0.065}, 0.075, 0.014, 12, 6, math.Pi*0.5, 0, 0)
	// Decorative trefoil rings in upper arch tympanum
	bs.iron.AddTorus([3]float64{0, springY + archRise*0.42, gateZ}, 0.22, 0.018, 16, 6, math.Pi*0.5, 0, 0)
	bs.iron.AddTorus([3]float64{-openHW * 0.42, springY + archRise*0.20, gateZ}, 0.13, 0.015, 12, 6, math.Pi*0.5, 0, 0)
	bs.iron.AddTorus([3]float64{openHW * 0.42, springY + archRise*0.20, gateZ}, 0.13, 0.015, 12, 6, math.Pi*0.5, 0, 0)

	// 3. Twin wall-mounted iron torch sconces on the front jamb faces
	sconceY := springY * 0.72
	for _, sx := range []float64{-1, 1} {
		tx := sx * (openHW + jambW*0.5)
		tz := hd * 0.88
		// Wall bracket & angled torch handle
		bs.iron.AddBox(tx-0.05, sconceY-0.12, tz-0.02, tx+0.05, sconceY+0.12, tz+0.04)
		p0 := [3]float64{tx, sconceY - 0.04, tz + 0.04}
		p1 := [3]float64{tx, sconceY + 0.26, tz + 0.24}
		bs.iron.AddTube(p0, p1, 0.022, 0.036, 8, true)
		bs.bronze.AddTorus(p1, 0.055, 0.012, 10, 6, 0, 0, 0)
		ctcbAddFlamePlume(bs, p1[0], p1[1]+0.02, p1[2], 0.085, rng.RangeF(0.24, 0.32), rng)
	}

	ctcbAddMossPatch(bs, -hw*0.84, threshH, hd*0.72, 0.18, rng)
	ctcbAddMossPatch(bs, hw*0.82, threshH, -hd*0.68, 0.16, rng)
}

// -----------------------------------------------------------------------------
// Preset 4: iron-brazier
// -----------------------------------------------------------------------------

func ctcbBuildIronBrazier(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	rad := min(w, d) * 0.5
	bowlY0 := h * 0.52
	bowlH := h * 0.24
	bowlR := rad * 0.88

	// 1. Octagonal dark slate base pad
	baseH := 0.09
	bs.slate.AddCylinder(0, 0, 0, rad*0.96, rad*0.88, baseH, 8, true, true)

	// 2. Four splayed wrought-iron tripod/quad legs with claw feet and ring braces
	legCount := 4
	legRot := rng.RangeF(0, math.Pi*0.25)
	for i := range legCount {
		ang := legRot + float64(i)*2.0*math.Pi/float64(legCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := [3]float64{ca * rad * 0.78, baseH + 0.02, sa * rad * 0.78}
		knee := [3]float64{ca * rad * 0.42, h * 0.34, sa * rad * 0.42}
		rim := [3]float64{ca * bowlR * 0.96, bowlY0 + bowlH*0.82, sa * bowlR * 0.96}

		bs.iron.AddTube(foot, knee, 0.036, 0.032, 8, true)
		bs.iron.AddTube(knee, rim, 0.032, 0.028, 8, true)
		// Claw foot pad & ornamental spike finial above bowl rim
		bs.iron.AddEllipsoid(foot, 0.062, 0.036, 0.062, 5, 8)
		bs.iron.AddCylinder(rim[0], rim[1], rim[2], 0.030, 0.004, 0.16, 6, false, false)
	}

	// Central fluted iron column and mid-height ring brace
	bs.iron.AddCylinder(0, baseH, 0, 0.075, 0.055, bowlY0-baseH+0.04, 10, true, true)
	bs.iron.AddTorus([3]float64{0, h * 0.34, 0}, rad*0.44, 0.024, 16, 8, 0, 0, 0)
	bs.bronze.AddTorus([3]float64{0, h * 0.34, 0}, rad*0.47, 0.012, 16, 6, 0, 0, 0)

	// 3. Riveted wrought-iron fire bowl with tarnished bronze collar bands & hanging rings
	bs.iron.AddCylinder(0, bowlY0, 0, bowlR*0.52, bowlR, bowlH, 14, true, true)
	bs.bronze.AddTorus([3]float64{0, bowlY0 + bowlH*0.92, 0}, bowlR*1.01, 0.026, 18, 8, 0, 0, 0)
	bs.bronze.AddTorus([3]float64{0, bowlY0 + bowlH*0.45, 0}, bowlR*0.79, 0.018, 18, 6, 0, 0, 0)

	// Hanging iron carry rings around the bowl
	for i := range 4 {
		ang := legRot + (float64(i)+0.5)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.iron.AddTorus([3]float64{ca * bowlR * 1.04, bowlY0 + bowlH*0.66, sa * bowlR * 1.04}, 0.072, 0.013, 12, 6, math.Pi*0.5, -ang, 0)
	}

	// 4. Charred coal/ash bed (dark slate) and roaring emissive fire plume
	coalY := bowlY0 + bowlH*0.94
	bs.slate.AddEllipsoid([3]float64{0, coalY, 0}, bowlR*0.84, 0.09, bowlR*0.84, 6, 12)
	ctcbAddFlamePlume(bs, 0, coalY+0.02, 0, bowlR*0.66, h-(coalY+0.02), rng)

	// Moss tuft at base
	ctcbAddMossPatch(bs, rad*0.56, baseH, -rad*0.42, 0.14, rng)
}

// -----------------------------------------------------------------------------
// Preset 5: ribbed-vault-bay
// -----------------------------------------------------------------------------

func ctcbBuildRibbedVaultBay(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 1. Flagstone floor grid with subtle seed-driven height jitter
	floorH := 0.14
	bs.slate.AddBox(-hw, 0, -hd, hw, floorH*0.6, hd)
	nx, nz := 6, 6
	tileW := w / float64(nx)
	tileD := d / float64(nz)
	for ix := range nx {
		for iz := range nz {
			x0 := -hw + float64(ix)*tileW + 0.015
			z0 := -hd + float64(iz)*tileD + 0.015
			x1 := x0 + tileW - 0.03
			z1 := z0 + tileD - 0.03
			th := floorH + rng.RangeF(-0.012, 0.014)
			if (ix+iz)%2 == 0 {
				bs.slate.AddBox(x0, floorH*0.55, z0, x1, th, z1)
			} else {
				bs.limestone.AddBox(x0, floorH*0.55, z0, x1, th, z1)
			}
		}
	}

	// 2. Four corner clustered Gothic piers with molded bases and capitals
	pierOffX := hw - 0.32
	pierOffZ := hd - 0.32
	springY := h * 0.62
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * pierOffX
			pz := sz * pierOffZ
			// Stepped plinth base
			bs.slate.AddBox(px-0.30, floorH, pz-0.30, px+0.30, floorH+0.24, pz+0.30)
			// Central pier core
			bs.limestone.AddBox(px-0.22, floorH+0.24, pz-0.22, px+0.22, springY-0.12, pz+0.22)
			// Engaged colonnette shafts on the 4 faces
			for _, ang := range []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5} {
				bs.limestone.AddCylinder(px+math.Cos(ang)*0.22, floorH+0.24, pz+math.Sin(ang)*0.22, 0.072, 0.068, springY-floorH-0.36, 8, false, false)
			}
			// Molded capital & bronze necking ring
			bs.slate.AddBox(px-0.31, springY-0.12, pz-0.31, px+0.31, springY+0.04, pz+0.31)
			bs.bronze.AddBox(px-0.26, springY-0.16, pz-0.26, px+0.26, springY-0.12, pz+0.26)
		}
	}

	// 3. Four perimeter transverse pointed arches
	archRise := h - springY - 0.22
	// Front & back arches (along X)
	for _, sz := range []float64{-1, 1} {
		bs.limestone.addPointedArchVoussoirs(0, springY, sz*pierOffZ, pierOffX, archRise, 0.22, 0.36, 8)
	}
	// Left & right arches (along Z, built via rotated local set)
	for _, sx := range []float64{-1, 1} {
		var sideArch ctcbBuilderSet
		sideArch.limestone.addPointedArchVoussoirs(0, springY, 0, pierOffZ, archRise, 0.22, 0.36, 8)
		ctcbAppendSet(bs, &sideArch, [3]float64{sx * pierOffX, 0, 0}, 0, math.Pi*0.5, 0, 1.0)
	}

	// 4. Two intersecting diagonal vault ribs meeting at a central carved boss
	bossY := h - 0.22
	ribSegs := 10
	for _, diag := range [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		startX := diag[0] * pierOffX
		startZ := diag[1] * pierOffZ
		for i := range ribSegs {
			t0 := float64(i) / float64(ribSegs)
			t1 := float64(i+1) / float64(ribSegs)
			p0 := [3]float64{startX * (1.0 - t0), springY + (bossY-springY)*math.Sin(t0*math.Pi*0.5), startZ * (1.0 - t0)}
			p1 := [3]float64{startX * (1.0 - t1), springY + (bossY-springY)*math.Sin(t1*math.Pi*0.5), startZ * (1.0 - t1)}
			bs.limestone.AddTube(p0, p1, 0.11, 0.10, 6, false)
		}
	}
	// Vault ceiling webbing cap above the ribs
	bs.slate.AddBox(-hw*0.96, h-0.16, -hd*0.96, hw*0.96, h, hd*0.96)
	// Central carved keystone boss with bronze medallion
	bs.limestone.AddCylinder(0, bossY-0.12, 0, 0.28, 0.34, 0.18, 8, true, true)
	bs.bronze.AddTorus([3]float64{0, bossY - 0.12, 0}, 0.22, 0.032, 14, 6, 0, 0, 0)

	// 5. Hanging iron chain lantern suspended from the central vault boss
	lanternY := h * 0.56
	bs.iron.AddCylinder(0, lanternY+0.34, 0, 0.018, 0.018, bossY-0.12-(lanternY+0.34), 8, false, false)
	bs.iron.AddCylinder(0, lanternY+0.26, 0, 0.24, 0.05, 0.12, 8, true, true)
	bs.iron.AddCylinder(0, lanternY, 0, 0.16, 0.22, 0.08, 8, true, true)
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		bs.iron.AddCylinder(math.Cos(ang)*0.19, lanternY+0.06, math.Sin(ang)*0.19, 0.014, 0.014, 0.22, 6, false, false)
	}
	bs.glass.AddCylinder(0, lanternY+0.07, 0, 0.16, 0.17, 0.19, 8, false, false)
	ctcbAddFlamePlume(bs, 0, lanternY+0.09, 0, 0.075, 0.17, rng)

	// Corner damp moss patches
	ctcbAddMossPatch(bs, -pierOffX+0.28, floorH, -pierOffZ+0.28, 0.28, rng)
	ctcbAddMossPatch(bs, pierOffX-0.30, floorH, pierOffZ-0.25, 0.25, rng)
}

// -----------------------------------------------------------------------------
// Preset 6: reliquary-pedestal
// -----------------------------------------------------------------------------

func ctcbBuildReliquaryPedestal(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	rad := min(w, d) * 0.5

	// 1. Octagonal stepped stone plinth
	step1H := h * 0.08
	step2H := h * 0.07
	bs.slate.AddCylinder(0, 0, 0, rad, rad*0.95, step1H, 8, true, true)
	bs.limestone.AddCylinder(0, step1H, 0, rad*0.82, rad*0.76, step2H, 8, true, true)

	// 2. Paneled Gothic pedestal shaft & molded capital
	shaftY0 := step1H + step2H
	shaftH := h * 0.44
	shaftY1 := shaftY0 + shaftH
	bs.limestone.AddCylinder(0, shaftY0, 0, rad*0.54, rad*0.48, shaftH, 8, true, true)
	// Four corner bronze trim colonnettes around the shaft
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bs.bronze.AddCylinder(math.Cos(ang)*rad*0.52, shaftY0+0.04, math.Sin(ang)*rad*0.52, 0.024, 0.024, shaftH-0.08, 6, true, true)
	}
	// Capital deck
	capH := h * 0.08
	bs.slate.AddCylinder(0, shaftY1, 0, rad*0.56, rad*0.74, capH, 8, true, true)
	deckY := shaftY1 + capH

	// 3. Tarnished bronze Gothic reliquary shrine atop the pedestal
	boxHW := rad * 0.52
	boxHD := rad * 0.40
	boxH := h * 0.22
	// Bronze base frame
	bs.bronze.AddBox(-boxHW, deckY, -boxHD, boxHW, deckY+0.05, boxHD)
	// Corner miniature buttress posts with spires
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (boxHW - 0.025)
			pz := sz * (boxHD - 0.025)
			bs.bronze.AddBox(px-0.028, deckY+0.05, pz-0.028, px+0.028, deckY+boxH, pz+0.028)
			bs.bronze.AddCylinder(px, deckY+boxH, pz, 0.036, 0.004, 0.14, 6, false, false)
		}
	}
	// Pitched bronze roof & central finial spire
	roofY := deckY + boxH
	bs.bronze.AddBox(-boxHW*1.04, roofY, -boxHD*1.04, boxHW*1.04, roofY+0.04, boxHD*1.04)
	bs.bronze.AddCylinder(0, roofY+0.04, 0, boxHW*0.62, 0.015, h-roofY-0.04, 4, false, true)

	// Translucent crystal viewing panes enclosing the relic
	bs.glass.AddBox(-boxHW*0.88, deckY+0.06, -boxHD*0.86, boxHW*0.88, roofY-0.01, boxHD*0.86)

	// Sacred bone relic (gilded skull & crossed femurs) resting inside the case
	relicY := deckY + 0.07
	bs.slate.AddBox(-boxHW*0.72, deckY+0.05, -boxHD*0.62, boxHW*0.72, relicY+0.02, boxHD*0.62)
	ctcbAddSkull(bs, [3]float64{0, relicY + 0.09, 0}, 0.88, rng.RangeF(-0.22, 0.22))
	ctcbAddFemur(bs, [3]float64{-boxHW * 0.62, relicY + 0.04, -boxHD * 0.28}, [3]float64{boxHW * 0.62, relicY + 0.04, boxHD * 0.28}, 0.018)
	ctcbAddFemur(bs, [3]float64{-boxHW * 0.62, relicY + 0.04, boxHD * 0.28}, [3]float64{boxHW * 0.62, relicY + 0.04, -boxHD * 0.28}, 0.018)

	// Ghostly cyan crypt wisp halo floating around the relic
	bs.wisp.AddEllipsoid([3]float64{0, relicY + 0.12, 0}, boxHW*0.58, boxH*0.42, boxHD*0.58, 6, 10)

	// Small moss tuft at plinth base
	ctcbAddMossPatch(bs, -rad*0.64, step1H, rad*0.48, 0.14, rng)
}

// -----------------------------------------------------------------------------
// Preset 7: candle-shrine
// -----------------------------------------------------------------------------

func ctcbBuildCandleShrine(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 1. Stepped altar base and carved stone altar table
	baseH := 0.14
	tableH := h * 0.44
	bs.slate.AddBox(-hw, 0, -hd, hw, baseH, hd)
	bs.limestone.AddBox(-hw*0.86, baseH, -hd*0.82, hw*0.86, tableH-0.08, hd*0.76)
	// Overhanging slate mensa (altar slab)
	bs.slate.AddBox(-hw*0.94, tableH-0.08, -hd*0.88, hw*0.94, tableH, hd*0.88)

	// Recessed Gothic trefoil front apron panels
	for i := range 3 {
		px := -hw*0.52 + float64(i)*hw*0.52
		bs.slate.AddBox(px-0.16, baseH+0.08, hd*0.76, px+0.16, tableH-0.16, hd*0.80)
		bs.bronze.AddTorus([3]float64{px, baseH + (tableH-baseH)*0.48, hd * 0.81}, 0.09, 0.014, 12, 6, math.Pi*0.5, 0, 0)
	}

	// 2. Arched stone reredos (backplate niche) rising behind the altar
	backZ0 := -hd * 0.84
	backZ1 := -hd * 0.46
	bs.limestone.AddBox(-hw*0.82, tableH, backZ0, hw*0.82, h*0.80, backZ1)
	bs.limestone.addPointedArchVoussoirs(0, h*0.64, -hd*0.54, hw*0.72, h*0.34, 0.14, 0.34, 7)

	// Central bronze incense bowl & bone memento skull on upper step
	stepY := tableH + 0.14
	bs.slate.AddBox(-hw*0.64, tableH, backZ1, hw*0.64, stepY, -hd*0.02)
	bs.bronze.AddCylinder(0, stepY, -hd*0.24, 0.09, 0.14, 0.08, 10, true, true)
	ctcbAddSkull(bs, [3]float64{0, stepY + 0.12, -hd * 0.24}, 0.85, rng.RangeF(-0.15, 0.15))

	// 3. Wrought-iron tiered pricket candelabra rack
	for _, sx := range []float64{-1, 1} {
		rx := sx * hw * 0.56
		bs.iron.AddCylinder(rx, tableH, hd*0.18, 0.022, 0.018, 0.54, 8, true, true)
		bs.iron.AddBox(rx-0.14, tableH+0.48, hd*0.14, rx+0.14, tableH+0.52, hd*0.22)
		ctcbAddCandle(bs, rx-0.10, tableH+0.52, hd*0.18, 0.022, rng.RangeF(0.14, 0.24), rng)
		ctcbAddCandle(bs, rx+0.10, tableH+0.52, hd*0.18, 0.022, rng.RangeF(0.12, 0.22), rng)
	}

	// 4. Dense cluster of melted beeswax candles across both tiers
	for i := range 6 {
		cx := -hw*0.72 + float64(i)*(w*0.72/5.0) + rng.RangeF(-0.04, 0.04)
		cz := hd*0.42 + rng.RangeF(-0.12, 0.14)
		ctcbAddCandle(bs, cx, tableH, cz, rng.RangeF(0.022, 0.034), rng.RangeF(0.10, 0.28), rng)
	}
	for i := range 4 {
		cx := -hw*0.48 + float64(i)*(w*0.48/3.0)
		if math.Abs(cx) < 0.14 {
			continue
		}
		ctcbAddCandle(bs, cx, stepY, -hd*0.18+rng.RangeF(-0.04, 0.04), rng.RangeF(0.020, 0.030), rng.RangeF(0.12, 0.24), rng)
	}

	// Subtle spectral wisp rising above the skull offering + moss at altar base
	bs.wisp.AddEllipsoid([3]float64{0, stepY + 0.34, -hd * 0.24}, 0.12, 0.18, 0.12, 5, 8)
	ctcbAddMossPatch(bs, -hw*0.80, baseH, hd*0.70, 0.16, rng)
	ctcbAddMossPatch(bs, hw*0.76, 0, hd*0.78, 0.18, rng)
}

// -----------------------------------------------------------------------------
// Preset 8: catacomb-chamber (assembled multi-prop underground crypt scene)
// -----------------------------------------------------------------------------

func ctcbBuildCatacombChamber(bs *ctcbBuilderSet, w, d, h float64, rng *ctcbRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 1. Flagstone chamber floor & stepped central dais
	floorH := 0.16
	bs.slate.AddBox(-hw, 0, -hd, hw, floorH, hd)
	// Perimeter curb & stone masonry foundation
	bs.limestone.AddBox(-hw, floorH, -hd, hw, floorH+0.36, -hd+0.42)
	bs.limestone.AddBox(-hw, floorH, -hd, -hw+0.42, floorH+0.36, hd)
	bs.limestone.AddBox(hw-0.42, floorH, -hd, hw, floorH+0.36, hd)

	// Stepped central dais for the hero sarcophagus
	daisH := 0.22
	bs.slate.AddBox(-1.65, floorH, -1.95, 1.65, floorH+daisH, 1.95)

	// 2. Ribbed vault bay superstructure framing the chamber
	var vault ctcbBuilderSet
	ctcbBuildRibbedVaultBay(&vault, 4.20, 4.20, 4.40, rng)
	ctcbAppendSet(bs, &vault, [3]float64{0, floorH, 0}, 0, 0, 0, 1.0)

	// 3. Hero sarcophagus centered on the dais
	var sarc ctcbBuilderSet
	ctcbBuildSarcophagus(&sarc, 1.45, 2.55, 1.35, rng)
	ctcbAppendSet(bs, &sarc, [3]float64{0, floorH + daisH, 0}, 0, 0, 0, 1.0)

	// 4. Rear crypt-gate portal along the back wall (-Z)
	var gate ctcbBuilderSet
	ctcbBuildCryptGate(&gate, 2.80, 0.90, 3.20, rng)
	ctcbAppendSet(bs, &gate, [3]float64{0, floorH, -hd + 0.55}, 0, 0, 0, 1.0)

	// 5. Flanking ossuary alcoves along the left (-X) and right (+X) walls
	var alcL ctcbBuilderSet
	ctcbBuildOssuaryAlcove(&alcL, 2.40, 1.30, 2.65, rng)
	ctcbAppendSet(bs, &alcL, [3]float64{-hw + 0.72, floorH, 0}, 0, math.Pi*0.5, 0, 1.0)

	var alcR ctcbBuilderSet
	ctcbBuildOssuaryAlcove(&alcR, 2.40, 1.30, 2.65, rng)
	ctcbAppendSet(bs, &alcR, [3]float64{hw - 0.72, floorH, 0}, 0, -math.Pi*0.5, 0, 1.0)

	// 6. Twin iron braziers guarding the front approach to the sarcophagus
	for _, sx := range []float64{-1, 1} {
		var braz ctcbBuilderSet
		ctcbBuildIronBrazier(&braz, 1.15, 1.15, 1.65, rng)
		ctcbAppendSet(bs, &braz, [3]float64{sx * 2.15, floorH, 2.45}, 0, rng.RangeF(0, math.Pi), 0, 0.92)
	}

	// 7. Rear-left reliquary pedestal and rear-right candle shrine
	var reliq ctcbBuilderSet
	ctcbBuildReliquaryPedestal(&reliq, 1.10, 1.10, 1.95, rng)
	ctcbAppendSet(bs, &reliq, [3]float64{-2.65, floorH, -2.65}, 0, 0.55, 0, 0.95)

	var shrine ctcbBuilderSet
	ctcbBuildCandleShrine(&shrine, 1.60, 0.95, 1.85, rng)
	ctcbAppendSet(bs, &shrine, [3]float64{2.65, floorH, -2.55}, 0, -0.55, 0, 0.95)

	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with subterranean crypt lighting
// -----------------------------------------------------------------------------

// BuildCatacombSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated catacomb prop GLB asset under style-matched subterranean lighting.
func BuildCatacombSceneDoc(glbRelPath string, report CatacombReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.45)

	az := 0.52
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.15, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := ctcbLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := ctcbResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = ctcbResolveStyle(DefaultCatacombStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.08)
	fogMaxOp := float32(0.55)

	modelID := "catacomb_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    ctcbRoundF32(camX),
			Y:    ctcbRoundF32(camY),
			PosZ: ctcbRoundF32(camZ),
			RotX: ctcbRoundF32(camPitch),
			RotY: ctcbRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "crypt_torch_key",
			Name: "Crypt Torch Key Light",
			X:    ctcbRoundF32(cx - dist*0.58),
			Y:    ctcbRoundF32(cy + dist*0.92),
			PosZ: ctcbRoundF32(cz + dist*0.66),
			RotX: -0.62,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "crypt_wisp_fill",
			Name: "Subterranean Wisp Fill Light",
			X:    ctcbRoundF32(cx + spanX*0.76),
			Y:    ctcbRoundF32(max(1.8, spanY*0.82)),
			PosZ: ctcbRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     ctcbRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Catacomb " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Catacomb - " + report.Type,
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
				HeightFalloff: 0.18,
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

// BuildCatacombSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated catacomb asset.
func BuildCatacombSceneYAML(glbRelPath string, report CatacombReport) ([]byte, error) {
	doc := BuildCatacombSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate catacomb scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode catacomb scene: %w", err)
	}
	return raw, nil
}

func ctcbLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(ctcbClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func ctcbRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
