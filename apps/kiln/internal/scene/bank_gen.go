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

// Supported procedural grand bank & vault prop presets for BuildBank.
const (
	BankTypeVaultDoor       = "vault-door"
	BankTypeTellerCage      = "teller-cage"
	BankTypeDepositBoxWall  = "deposit-box-wall"
	BankTypeBullionCart     = "bullion-cart"
	BankTypeCheckDesk       = "check-desk"
	BankTypeStanchionRope   = "stanchion-rope"
	BankTypeSecurityConsole = "security-console"
	BankTypeGrandBankVault  = "grand-bank-vault"
)

// Supported material and lighting styles for BuildBank.
const (
	BankStyleGildedMarble   = "gilded-marble"
	BankStyleFederalSteel   = "federal-steel"
	BankStyleArtDecoBrass   = "art-deco-brass"
	BankStyleModernObsidian = "modern-obsidian"
)

// Defaults for procedural grand bank asset generation.
const (
	DefaultBankType  = BankTypeVaultDoor
	DefaultBankStyle = BankStyleGildedMarble
	DefaultBankSeed  = int64(1)
)

// BankTypes returns all 8 supported bank prop presets in canonical order.
func BankTypes() []string {
	return []string{
		BankTypeVaultDoor,
		BankTypeTellerCage,
		BankTypeDepositBoxWall,
		BankTypeBullionCart,
		BankTypeCheckDesk,
		BankTypeStanchionRope,
		BankTypeSecurityConsole,
		BankTypeGrandBankVault,
	}
}

// BankStyles returns all 4 supported bank styles in canonical order.
func BankStyles() []string {
	return []string{
		BankStyleGildedMarble,
		BankStyleFederalSteel,
		BankStyleArtDecoBrass,
		BankStyleModernObsidian,
	}
}

// BankOptions configures procedural grand bank & vault prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type BankOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BankReport summarizes a generated procedural bank prop asset.
type BankReport struct {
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

type bnkvDefaults struct {
	width  float64
	depth  float64
	height float64
}

func bnkvDefaultDims(preset string) (bnkvDefaults, bool) {
	switch preset {
	case BankTypeVaultDoor:
		return bnkvDefaults{width: 2.80, depth: 0.96, height: 2.95}, true
	case BankTypeTellerCage:
		return bnkvDefaults{width: 2.60, depth: 1.12, height: 2.38}, true
	case BankTypeDepositBoxWall:
		return bnkvDefaults{width: 2.40, depth: 0.62, height: 2.46}, true
	case BankTypeBullionCart:
		return bnkvDefaults{width: 1.24, depth: 0.78, height: 1.12}, true
	case BankTypeCheckDesk:
		return bnkvDefaults{width: 1.90, depth: 0.88, height: 1.28}, true
	case BankTypeStanchionRope:
		return bnkvDefaults{width: 2.20, depth: 0.42, height: 1.14}, true
	case BankTypeSecurityConsole:
		return bnkvDefaults{width: 2.10, depth: 1.04, height: 1.54}, true
	case BankTypeGrandBankVault:
		return bnkvDefaults{width: 8.40, depth: 6.80, height: 3.60}, true
	default:
		return bnkvDefaults{}, false
	}
}

type bnkvStyleSpec struct {
	steelRGB      [3]float32
	steelRough    float32
	chromeRGB     [3]float32
	goldRGB       [3]float32
	brassRGB      [3]float32
	brassRough    float32
	marbleRGB     [3]float32
	marbleRough   float32
	mahoganyRGB   [3]float32
	velvetRGB     [3]float32
	glassRGB      [3]float32
	rubberRGB     [3]float32
	concreteRGB   [3]float32
	secGreenRGB   [3]float32
	secGreenGain  float32
	secRedRGB     [3]float32
	secRedGain    float32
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

func bnkvResolveStyle(name string) (string, bnkvStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBankStyle
	}
	switch s {
	case BankStyleGildedMarble:
		return s, bnkvStyleSpec{
			steelRGB:      [3]float32{0.58, 0.61, 0.65},
			steelRough:    0.26,
			chromeRGB:     [3]float32{0.93, 0.95, 0.97},
			goldRGB:       [3]float32{0.96, 0.77, 0.24},
			brassRGB:      [3]float32{0.84, 0.67, 0.30},
			brassRough:    0.24,
			marbleRGB:     [3]float32{0.91, 0.89, 0.85},
			marbleRough:   0.18,
			mahoganyRGB:   [3]float32{0.28, 0.13, 0.08},
			velvetRGB:     [3]float32{0.58, 0.07, 0.11},
			glassRGB:      [3]float32{0.78, 0.90, 0.88},
			rubberRGB:     [3]float32{0.12, 0.13, 0.14},
			concreteRGB:   [3]float32{0.34, 0.35, 0.37},
			secGreenRGB:   [3]float32{0.18, 0.95, 0.42},
			secGreenGain:  3.6,
			secRedRGB:     [3]float32{1.00, 0.16, 0.14},
			secRedGain:    4.4,
			skyZenith:     "#1a1d24",
			skyHorizon:    "#3f3c36",
			skyGround:     "#191614",
			fogColor:      "#2c2924",
			keyHex:        "#fff4de",
			fillHex:       "#ffd28a",
			ambientHex:    "#5c5448",
			keyIntensity:  2.45,
			fillIntensity: 1.10,
			ambientInt:    0.46,
			iblInt:        0.62,
			fogDensity:    0.0018,
		}, nil
	case BankStyleFederalSteel:
		return s, bnkvStyleSpec{
			steelRGB:      [3]float32{0.68, 0.72, 0.76},
			steelRough:    0.22,
			chromeRGB:     [3]float32{0.95, 0.96, 0.98},
			goldRGB:       [3]float32{0.98, 0.80, 0.28},
			brassRGB:      [3]float32{0.76, 0.71, 0.56},
			brassRough:    0.28,
			marbleRGB:     [3]float32{0.64, 0.67, 0.70},
			marbleRough:   0.24,
			mahoganyRGB:   [3]float32{0.20, 0.15, 0.12},
			velvetRGB:     [3]float32{0.14, 0.22, 0.42},
			glassRGB:      [3]float32{0.74, 0.86, 0.94},
			rubberRGB:     [3]float32{0.10, 0.11, 0.13},
			concreteRGB:   [3]float32{0.42, 0.44, 0.47},
			secGreenRGB:   [3]float32{0.14, 0.92, 0.72},
			secGreenGain:  3.8,
			secRedRGB:     [3]float32{0.98, 0.20, 0.22},
			secRedGain:    4.6,
			skyZenith:     "#141d26",
			skyHorizon:    "#324252",
			skyGround:     "#121820",
			fogColor:      "#24303c",
			keyHex:        "#ebf4ff",
			fillHex:       "#9cc8ff",
			ambientHex:    "#4a5868",
			keyIntensity:  2.55,
			fillIntensity: 1.00,
			ambientInt:    0.44,
			iblInt:        0.66,
			fogDensity:    0.0020,
		}, nil
	case BankStyleArtDecoBrass:
		return s, bnkvStyleSpec{
			steelRGB:      [3]float32{0.44, 0.43, 0.41},
			steelRough:    0.28,
			chromeRGB:     [3]float32{0.90, 0.88, 0.82},
			goldRGB:       [3]float32{0.94, 0.72, 0.22},
			brassRGB:      [3]float32{0.88, 0.62, 0.24},
			brassRough:    0.20,
			marbleRGB:     [3]float32{0.13, 0.34, 0.26},
			marbleRough:   0.16,
			mahoganyRGB:   [3]float32{0.22, 0.09, 0.06},
			velvetRGB:     [3]float32{0.66, 0.10, 0.14},
			glassRGB:      [3]float32{0.70, 0.88, 0.76},
			rubberRGB:     [3]float32{0.13, 0.12, 0.11},
			concreteRGB:   [3]float32{0.26, 0.28, 0.26},
			secGreenRGB:   [3]float32{0.26, 0.96, 0.48},
			secGreenGain:  4.0,
			secRedRGB:     [3]float32{1.00, 0.24, 0.12},
			secRedGain:    4.5,
			skyZenith:     "#101c18",
			skyHorizon:    "#2a4236",
			skyGround:     "#141814",
			fogColor:      "#1d2c25",
			keyHex:        "#ffe8c2",
			fillHex:       "#ffb454",
			ambientHex:    "#3d5246",
			keyIntensity:  2.35,
			fillIntensity: 1.25,
			ambientInt:    0.42,
			iblInt:        0.58,
			fogDensity:    0.0022,
		}, nil
	case BankStyleModernObsidian:
		return s, bnkvStyleSpec{
			steelRGB:      [3]float32{0.24, 0.26, 0.30},
			steelRough:    0.24,
			chromeRGB:     [3]float32{0.86, 0.88, 0.92},
			goldRGB:       [3]float32{0.98, 0.79, 0.26},
			brassRGB:      [3]float32{0.78, 0.70, 0.52},
			brassRough:    0.22,
			marbleRGB:     [3]float32{0.12, 0.13, 0.15},
			marbleRough:   0.14,
			mahoganyRGB:   [3]float32{0.14, 0.11, 0.10},
			velvetRGB:     [3]float32{0.46, 0.05, 0.09},
			glassRGB:      [3]float32{0.66, 0.82, 0.88},
			rubberRGB:     [3]float32{0.08, 0.09, 0.10},
			concreteRGB:   [3]float32{0.18, 0.19, 0.22},
			secGreenRGB:   [3]float32{0.10, 1.00, 0.56},
			secGreenGain:  4.6,
			secRedRGB:     [3]float32{1.00, 0.10, 0.18},
			secRedGain:    5.4,
			skyZenith:     "#0a0c12",
			skyHorizon:    "#1e2330",
			skyGround:     "#090a0e",
			fogColor:      "#141822",
			keyHex:        "#dceaff",
			fillHex:       "#ff4e64",
			ambientHex:    "#2a3040",
			keyIntensity:  2.20,
			fillIntensity: 1.35,
			ambientInt:    0.34,
			iblInt:        0.52,
			fogDensity:    0.0026,
		}, nil
	default:
		return "", bnkvStyleSpec{}, fmt.Errorf("scene: unsupported bank style %q (want one of: %s)", name, strings.Join(BankStyles(), ", "))
	}
}

type bnkvResolvedOpts struct {
	preset  string
	style   string
	palette bnkvStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims bnkvDefaults
	seed    int64
}

func bnkvIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func bnkvResolveOptions(opts BankOptions) (bnkvResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBankType
	}
	defs, ok := bnkvDefaultDims(preset)
	if !ok {
		return bnkvResolvedOpts{}, fmt.Errorf("scene: unsupported bank type %q (want one of: %s)", opts.Type, strings.Join(BankTypes(), ", "))
	}

	styleName, pal, err := bnkvResolveStyle(opts.Style)
	if err != nil {
		return bnkvResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !bnkvIsPosFinite(w) {
		return bnkvResolvedOpts{}, fmt.Errorf("scene: bank width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !bnkvIsPosFinite(d) {
		return bnkvResolvedOpts{}, fmt.Errorf("scene: bank depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !bnkvIsPosFinite(h) {
		return bnkvResolvedOpts{}, fmt.Errorf("scene: bank height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBankSeed
	}

	return bnkvResolvedOpts{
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

// bnkvRNG is a deterministic xorshift64* PRNG for bank prop generation.
type bnkvRNG struct {
	state uint64
}

func bnkvNewRNG(seed int64) *bnkvRNG {
	s := uint64(seed) ^ 0x424e4b5641554c54
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &bnkvRNG{state: s}
	r.nextU64()
	r.nextU64()
	return r
}

func (r *bnkvRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bnkvRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bnkvRNG) rangeF(lo, hi float64) float64 {
	return lo + r.unit()*(hi-lo)
}

func (r *bnkvRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// bnkvMeshBuilder accumulates geometry for one PBR material slot.
type bnkvMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type bnkvBuilderSet struct {
	steel    bnkvMeshBuilder
	chrome   bnkvMeshBuilder
	gold     bnkvMeshBuilder
	brass    bnkvMeshBuilder
	marble   bnkvMeshBuilder
	mahogany bnkvMeshBuilder
	velvet   bnkvMeshBuilder
	glass    bnkvMeshBuilder
	rubber   bnkvMeshBuilder
	concrete bnkvMeshBuilder
	secGreen bnkvMeshBuilder
	secRed   bnkvMeshBuilder
}

func (bs *bnkvBuilderSet) allBuilders() []*bnkvMeshBuilder {
	return []*bnkvMeshBuilder{
		&bs.steel,
		&bs.chrome,
		&bs.gold,
		&bs.brass,
		&bs.marble,
		&bs.mahogany,
		&bs.velvet,
		&bs.glass,
		&bs.rubber,
		&bs.concrete,
		&bs.secGreen,
		&bs.secRed,
	}
}

func bnkvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bnkvVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func bnkvVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bnkvVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func bnkvVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func bnkvVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bnkvVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func bnkvVecNorm(a [3]float64) [3]float64 {
	l := bnkvVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func bnkvToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func bnkvRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func bnkvPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *bnkvMeshBuilder) addTri(a, c, d [3]float64, uvScale float64) {
	ab := bnkvVecSub(c, a)
	ac := bnkvVecSub(d, a)
	cr := bnkvVecCross(ab, ac)
	if bnkvVecLen(cr) < 1e-12 {
		return
	}
	n := bnkvVecNorm(cr)
	base := uint32(len(b.pos))
	nv := bnkvToVec3(n)
	b.pos = append(b.pos, bnkvToVec3(a), bnkvToVec3(c), bnkvToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		bnkvPlanarUV(a, n, uvScale),
		bnkvPlanarUV(c, n, uvScale),
		bnkvPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *bnkvMeshBuilder) addQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := bnkvVecSub(c, a)
	ad := bnkvVecSub(e, a)
	cr := bnkvVecCross(ab, ad)
	if bnkvVecLen(cr) < 1e-12 {
		cr = bnkvVecCross(bnkvVecSub(d, c), bnkvVecSub(e, c))
		if bnkvVecLen(cr) < 1e-12 {
			return
		}
	}
	n := bnkvVecNorm(cr)
	base := uint32(len(b.pos))
	nv := bnkvToVec3(n)
	b.pos = append(b.pos, bnkvToVec3(a), bnkvToVec3(c), bnkvToVec3(d), bnkvToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		bnkvPlanarUV(a, n, uvScale),
		bnkvPlanarUV(c, n, uvScale),
		bnkvPlanarUV(d, n, uvScale),
		bnkvPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *bnkvMeshBuilder) addBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *bnkvMeshBuilder) addOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return bnkvVecAdd(center, bnkvRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

// addTrapezoidIngot builds a beveled trapezoidal gold bullion bar resting on y0.
func (b *bnkvMeshBuilder) addTrapezoidIngot(cx, y0, cz, botW, botD, topW, topD, h, yaw float64) {
	if botW < 1e-6 || botD < 1e-6 || h < 1e-6 {
		return
	}
	hbw, hbd := botW*0.5, botD*0.5
	htw, htd := topW*0.5, topD*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		r := bnkvRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0)
		return [3]float64{cx + r[0], y0 + r[1], cz + r[2]}
	}
	b00 := pt(-hbw, 0, -hbd)
	b10 := pt(hbw, 0, -hbd)
	b11 := pt(hbw, 0, hbd)
	b01 := pt(-hbw, 0, hbd)

	t00 := pt(-htw, h, -htd)
	t10 := pt(htw, h, -htd)
	t11 := pt(htw, h, htd)
	t01 := pt(-htw, h, htd)

	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom
	b.addQuad(b01, b11, t11, t01, 2.0)
	b.addQuad(b10, b00, t00, t10, 2.0)
	b.addQuad(b11, b10, t10, t11, 2.0)
	b.addQuad(b00, b01, t01, t00, 2.0)
	b.addQuad(t01, t11, t10, t00, 2.0)
	b.addQuad(b00, b10, b11, b01, 2.0)
}

func (b *bnkvMeshBuilder) addBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := bnkvVecSub(c, a)
	length := bnkvVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := bnkvVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(bnkvVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := bnkvVecNorm(bnkvVecCross(ref, axis))
	vAxis := bnkvVecNorm(bnkvVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return bnkvVecAdd(base, bnkvVecAdd(bnkvVecScale(uAxis, su*hu), bnkvVecScale(vAxis, sv*hv)))
	}
	a00 := pt(a, -1, -1)
	a10 := pt(a, 1, -1)
	a11 := pt(a, 1, 1)
	a01 := pt(a, -1, 1)
	c00 := pt(c, -1, -1)
	c10 := pt(c, 1, -1)
	c11 := pt(c, 1, 1)
	c01 := pt(c, -1, 1)

	b.addQuad(a00, a10, c10, c00, 1.0)
	b.addQuad(a10, a11, c11, c10, 1.0)
	b.addQuad(a11, a01, c01, c11, 1.0)
	b.addQuad(a01, a00, c00, c01, 1.0)
	b.addQuad(a00, a01, a11, a10, 1.0)
	b.addQuad(c00, c10, c11, c01, 1.0)
}

func (b *bnkvMeshBuilder) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height < 1e-6 || segs < 3 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = height / slopeLen
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := bnkvVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := bnkvVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, bnkvToVec3(p00), bnkvToVec3(p01), bnkvToVec3(p11), bnkvToVec3(p10))
			b.nrm = append(b.nrm, bnkvToVec3(n0), bnkvToVec3(n0), bnkvToVec3(n1), bnkvToVec3(n1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.addTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.addTri(p00, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			centerTop := [3]float64{cx, y1, cz}
			b.addTri(centerTop, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			centerBot := [3]float64{cx, y0, cz}
			b.addTri(centerBot, p00, p10, 1.0)
		}
	}
}

func (b *bnkvMeshBuilder) addCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := bnkvVecSub(c, a)
	length := bnkvVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := bnkvVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(bnkvVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := bnkvVecNorm(bnkvVecCross(ref, axis))
	vAxis := bnkvVecNorm(bnkvVecCross(axis, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		na = dr / slopeLen
		nr = length / slopeLen
	}

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return bnkvVecAdd(base, bnkvVecAdd(bnkvVecScale(uAxis, r*ca), bnkvVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := bnkvVecAdd(bnkvVecScale(uAxis, ca*nr), bnkvVecScale(vAxis, sa*nr))
		return bnkvVecNorm(bnkvVecAdd(radial, bnkvVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rBot, a0)
		p10 := ringPt(a, rBot, a1)
		p11 := ringPt(c, rTop, a1)
		p01 := ringPt(c, rTop, a0)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := ringNrm(a0)
			n1 := ringNrm(a1)
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			base := uint32(len(b.pos))
			b.pos = append(b.pos, bnkvToVec3(p00), bnkvToVec3(p10), bnkvToVec3(p11), bnkvToVec3(p01))
			b.nrm = append(b.nrm, bnkvToVec3(n0), bnkvToVec3(n1), bnkvToVec3(n1), bnkvToVec3(n0))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.addTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.addTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.addTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.addTri(a, p10, p00, 1.0)
		}
	}
}

func (b *bnkvMeshBuilder) addSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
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
		return bnkvVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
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
				b.addTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.addTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.pos))
				b.pos = append(b.pos, bnkvToVec3(p00), bnkvToVec3(p01), bnkvToVec3(p11), bnkvToVec3(p10))
				b.nrm = append(b.nrm,
					bnkvToVec3(nrm(phi0, th0)),
					bnkvToVec3(nrm(phi0, th1)),
					bnkvToVec3(nrm(phi1, th1)),
					bnkvToVec3(nrm(phi1, th0)),
				)
				b.uv = append(b.uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *bnkvMeshBuilder) addTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := bnkvVecAdd(center, bnkvRotEuler(lp, rx, ry, rz))
		n := bnkvVecNorm(bnkvRotEuler(ln, rx, ry, rz))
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

			base := uint32(len(b.pos))
			b.pos = append(b.pos, bnkvToVec3(p00), bnkvToVec3(p01), bnkvToVec3(p11), bnkvToVec3(p10))
			b.nrm = append(b.nrm, bnkvToVec3(n00), bnkvToVec3(n01), bnkvToVec3(n11), bnkvToVec3(n10))
			b.uv = append(b.uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *bnkvMeshBuilder) addLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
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

			n0 := bnkvVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := bnkvVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(h0)
			v1 := float32(h1)

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.pos))
				b.pos = append(b.pos, bnkvToVec3(p00), bnkvToVec3(p01), bnkvToVec3(p11), bnkvToVec3(p10))
				b.nrm = append(b.nrm, bnkvToVec3(n0), bnkvToVec3(n0), bnkvToVec3(n1), bnkvToVec3(n1))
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

// addCatenaryTube builds a sagging velvet rope tube between a and c.
func (b *bnkvMeshBuilder) addCatenaryTube(a, c [3]float64, sag, radius float64, segs, radialSegs int) {
	if segs < 3 || radialSegs < 4 || radius <= 1e-6 {
		return
	}
	pt := func(t float64) [3]float64 {
		drop := 4.0 * sag * t * (1.0 - t)
		return [3]float64{
			a[0] + (c[0]-a[0])*t,
			a[1] + (c[1]-a[1])*t - drop,
			a[2] + (c[2]-a[2])*t,
		}
	}
	for i := range segs {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		p0 := pt(t0)
		p1 := pt(t1)
		b.addCylinderBetween(p0, p1, radius, radius, radialSegs, i == 0, i == segs-1)
	}
}

func (b *bnkvMeshBuilder) scaleShift(sx, sy, sz, dy float64) {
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
		nn := bnkvVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.nrm[i] = bnkvToVec3(nn)
	}
}

func bnkvSetBoundsY(bs *bnkvBuilderSet) (float64, float64) {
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

func bnkvAppendBuilder(dst, src *bnkvMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 || len(src.idx) == 0 {
		return
	}
	base := uint32(len(dst.pos))
	for i := range src.pos {
		p := [3]float64{float64(src.pos[i].X) * scale, float64(src.pos[i].Y) * scale, float64(src.pos[i].Z) * scale}
		rp := bnkvVecAdd(offset, bnkvRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.nrm[i].X), float64(src.nrm[i].Y), float64(src.nrm[i].Z)}
		rn := bnkvVecNorm(bnkvRotEuler(n, rx, ry, rz))
		dst.pos = append(dst.pos, bnkvToVec3(rp))
		dst.nrm = append(dst.nrm, bnkvToVec3(rn))
		dst.uv = append(dst.uv, src.uv[i])
	}
	for _, ix := range src.idx {
		dst.idx = append(dst.idx, base+ix)
	}
}

func bnkvAppendSet(dst, src *bnkvBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.allBuilders()
	sAll := src.allBuilders()
	for i := range dAll {
		bnkvAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable bank sub-props (gold bars, caster wheels, banker's lamp, keypad)
// -----------------------------------------------------------------------------

// bnkvAddGoldIngotStack builds a staggered pyramid of 24k gold bullion bars resting on y0.
func bnkvAddGoldIngotStack(bs *bnkvBuilderSet, cx, y0, cz float64, cols, rows, tiers int, rng *bnkvRNG) {
	barW, barD, barH := 0.19, 0.088, 0.048
	gapX, gapZ := 0.012, 0.010
	for tier := range tiers {
		c := max(1, cols-tier)
		r := max(1, rows)
		spanX := float64(c)*barW + float64(c-1)*gapX
		spanZ := float64(r)*barD + float64(r-1)*gapZ
		ty := y0 + float64(tier)*barH
		for ix := range c {
			for iz := range r {
				bx := cx - spanX*0.5 + barW*0.5 + float64(ix)*(barW+gapX) + rng.rangeF(-0.003, 0.003)
				bz := cz - spanZ*0.5 + barD*0.5 + float64(iz)*(barD+gapZ) + rng.rangeF(-0.003, 0.003)
				yaw := rng.rangeF(-0.025, 0.025)
				bs.gold.addTrapezoidIngot(bx, ty, bz, barW, barD, barW*0.82, barD*0.76, barH*0.97, yaw)
			}
		}
	}
}

// bnkvAddCasterWheel builds a heavy-duty armored swivel caster resting flush on y = 0.
func bnkvAddCasterWheel(bs *bnkvBuilderSet, cx, cz, wheelR, forkTopY, swivelYaw float64) {
	axleY := wheelR
	wHalf := wheelR * 0.36
	a := bnkvVecAdd([3]float64{cx, axleY, cz}, bnkvRotEuler([3]float64{-wHalf, 0, 0}, 0, swivelYaw, 0))
	c := bnkvVecAdd([3]float64{cx, axleY, cz}, bnkvRotEuler([3]float64{wHalf, 0, 0}, 0, swivelYaw, 0))
	bs.rubber.addCylinderBetween(a, c, wheelR, wheelR, 14, true, true)
	aHub := bnkvVecAdd([3]float64{cx, axleY, cz}, bnkvRotEuler([3]float64{-wHalf - 0.008, 0, 0}, 0, swivelYaw, 0))
	cHub := bnkvVecAdd([3]float64{cx, axleY, cz}, bnkvRotEuler([3]float64{wHalf + 0.008, 0, 0}, 0, swivelYaw, 0))
	bs.chrome.addCylinderBetween(aHub, cHub, wheelR*0.42, wheelR*0.42, 10, true, true)
	for _, s := range []float64{-1, 1} {
		armBot := bnkvVecAdd([3]float64{cx, axleY, cz}, bnkvRotEuler([3]float64{s * (wHalf + 0.010), 0, 0}, 0, swivelYaw, 0))
		armTop := bnkvVecAdd([3]float64{cx, forkTopY - 0.020, cz}, bnkvRotEuler([3]float64{s * (wHalf + 0.010), 0, 0}, 0, swivelYaw, 0))
		bs.steel.addBeamBetween(armBot, armTop, 0.016, 0.020)
	}
	bs.steel.addBox(cx-0.044, forkTopY-0.024, cz-0.044, cx+0.044, forkTopY, cz+0.044)
}

// bnkvAddSecurityKeypad builds a wall- or console-mounted biometric security keypad facing +Z.
func bnkvAddSecurityKeypad(bs *bnkvBuilderSet, cx, cy, faceZ float64, armed bool) {
	bs.steel.addBox(cx-0.095, cy-0.145, faceZ, cx+0.095, cy+0.145, faceZ+0.044)
	bs.brass.addBox(cx-0.088, cy-0.138, faceZ+0.040, cx+0.088, cy+0.138, faceZ+0.048)
	// LCD status screen.
	bs.concrete.addBox(cx-0.068, cy+0.050, faceZ+0.046, cx+0.068, cy+0.112, faceZ+0.052)
	if armed {
		bs.secRed.addBox(cx-0.058, cy+0.060, faceZ+0.051, cx+0.058, cy+0.102, faceZ+0.056)
		bs.secGreen.addSphere([3]float64{cx - 0.044, cy + 0.125, faceZ + 0.052}, 0.008, 0.008, 0.008, 5, 8)
		bs.secRed.addSphere([3]float64{cx + 0.044, cy + 0.125, faceZ + 0.052}, 0.010, 0.010, 0.010, 5, 8)
	} else {
		bs.secGreen.addBox(cx-0.058, cy+0.060, faceZ+0.051, cx+0.058, cy+0.102, faceZ+0.056)
		bs.secGreen.addSphere([3]float64{cx - 0.044, cy + 0.125, faceZ + 0.052}, 0.010, 0.010, 0.010, 5, 8)
		bs.secRed.addSphere([3]float64{cx + 0.044, cy + 0.125, faceZ + 0.052}, 0.008, 0.008, 0.008, 5, 8)
	}
	// 3x4 stainless keypad buttons.
	for row := range 4 {
		for col := range 3 {
			kx := cx - 0.044 + float64(col)*0.044
			ky := cy + 0.018 - float64(row)*0.036
			bs.chrome.addBox(kx-0.014, ky-0.012, faceZ+0.046, kx+0.014, ky+0.012, faceZ+0.058)
		}
	}
}

// bnkvAddBankerLamp builds a classic brass banker's table lamp with glowing emerald shade resting on y0.
func bnkvAddBankerLamp(bs *bnkvBuilderSet, cx, y0, cz, scale float64) {
	bs.brass.addLathe(cx, y0, cz, [][2]float64{
		{0.088 * scale, 0},
		{0.082 * scale, 0.018 * scale},
		{0.042 * scale, 0.038 * scale},
		{0.016 * scale, 0.065 * scale},
		{0.014 * scale, 0.250 * scale},
		{0.026 * scale, 0.275 * scale},
	}, 14, true, true)
	// Pivoting brass arms holding the horizontal glass shade.
	bs.brass.addBox(cx-0.11*scale, y0+0.265*scale, cz-0.012*scale, cx+0.11*scale, y0+0.285*scale, cz+0.012*scale)
	// Iconic glowing emerald banker's glass shade.
	bs.secGreen.addOrientedBox([3]float64{cx, y0 + 0.305*scale, cz}, [3]float64{0.23 * scale, 0.072 * scale, 0.12 * scale}, 0.14, 0, 0)
	// Brass shade top ridge cap.
	bs.brass.addOrientedBox([3]float64{cx, y0 + 0.344*scale, cz - 0.005*scale}, [3]float64{0.235 * scale, 0.012 * scale, 0.045 * scale}, 0.14, 0, 0)
}

// -----------------------------------------------------------------------------
// BuildBank: Public entry point
// -----------------------------------------------------------------------------

// BuildBank generates a deterministic procedural grand bank & vault prop asset
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildBank(opts BankOptions) (*scenemodel.Built, BankReport, error) {
	norm, err := bnkvResolveOptions(opts)
	if err != nil {
		return nil, BankReport{}, err
	}

	rng := bnkvNewRNG(norm.seed)
	var bs bnkvBuilderSet

	switch norm.preset {
	case BankTypeVaultDoor:
		bnkvBuildVaultDoor(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeTellerCage:
		bnkvBuildTellerCage(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeDepositBoxWall:
		bnkvBuildDepositBoxWall(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeBullionCart:
		bnkvBuildBullionCart(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeCheckDesk:
		bnkvBuildCheckDesk(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeStanchionRope:
		bnkvBuildStanchionRope(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeSecurityConsole:
		bnkvBuildSecurityConsole(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case BankTypeGrandBankVault:
		bnkvBuildGrandBankVault(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := bnkvSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.allBuilders() {
		b.scaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bnkvSlot struct {
		name         string
		builder      *bnkvMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []bnkvSlot{
		{
			name:      "vault_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.90,
		},
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.98,
		},
		{
			name:      "bullion_gold",
			builder:   &bs.gold,
			color:     math3d.Vec4{X: pal.goldRGB[0], Y: pal.goldRGB[1], Z: pal.goldRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.98,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.92,
		},
		{
			name:      "veined_marble",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: pal.marbleRough,
			metallic:  0.04,
		},
		{
			name:      "dark_mahogany",
			builder:   &bs.mahogany,
			color:     math3d.Vec4{X: pal.mahoganyRGB[0], Y: pal.mahoganyRGB[1], Z: pal.mahoganyRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "velvet_rope",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:         "armored_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.36},
			roughness:    0.06,
			metallic:     0.06,
			transmission: 0.82,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dark_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "vault_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.08,
		},
		{
			name:      "security_green",
			builder:   &bs.secGreen,
			color:     math3d.Vec4{X: pal.secGreenRGB[0], Y: pal.secGreenRGB[1], Z: pal.secGreenRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.secGreenRGB[0] * pal.secGreenGain,
				Y: pal.secGreenRGB[1] * pal.secGreenGain,
				Z: pal.secGreenRGB[2] * pal.secGreenGain,
			},
		},
		{
			name:      "security_red",
			builder:   &bs.secRed,
			color:     math3d.Vec4{X: pal.secRedRGB[0], Y: pal.secRedRGB[1], Z: pal.secRedRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.secRedRGB[0] * pal.secRedGain,
				Y: pal.secRedRGB[1] * pal.secRedGain,
				Z: pal.secRedRGB[2] * pal.secRedGain,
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
			return nil, BankReport{}, fmt.Errorf("scene: bank %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BankReport{}, fmt.Errorf("scene: bank %q produced no geometry", norm.preset)
	}

	nodeName := "bank_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BankReport{}, err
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

	report := BankReport{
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
// 1. vault-door: Monumental circular steel bank vault door & crane hinge
// -----------------------------------------------------------------------------

func bnkvBuildVaultDoor(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	frameBackZ := -halfD * 0.52
	frameFrontZ := halfD * 0.16

	// Heavy reinforced marble & concrete bulkhead surround resting flush on y = 0.
	bs.marble.addBox(-halfW, 0, frameBackZ-0.06, halfW, 0.18, frameFrontZ+0.12)
	bs.concrete.addBox(-halfW+0.04, 0.18, frameBackZ, halfW-0.04, h-0.16, frameFrontZ)
	// Classical stepped marble entablature crown.
	bs.marble.addBox(-halfW-0.06, h-0.18, frameBackZ-0.04, halfW+0.06, h, frameFrontZ+0.14)
	bs.brass.addBox(-halfW+0.02, h-0.21, frameFrontZ+0.02, halfW-0.02, h-0.18, frameFrontZ+0.12)

	// Bolted steel surround collar plate facing +Z.
	bs.steel.addBox(-halfW+0.18, 0.18, frameFrontZ, halfW-0.18, h-0.22, frameFrontZ+0.08)
	// Corner brass architectural pilasters.
	for _, s := range []float64{-1, 1} {
		px := s * (halfW - 0.14)
		bs.marble.addBox(px-0.12, 0.18, frameFrontZ-0.04, px+0.12, h-0.20, frameFrontZ+0.10)
		bs.brass.addBox(px-0.13, 0.18, frameFrontZ+0.08, px+0.13, 0.28, frameFrontZ+0.12)
		bs.brass.addBox(px-0.13, h-0.30, frameFrontZ+0.08, px+0.13, h-0.20, frameFrontZ+0.12)
	}

	// Monumental circular armored door slab centered in bulkhead.
	doorCX := 0.0
	doorCY := 0.18 + (h-0.40)*0.5
	doorR := min(w*0.36, (h-0.52)*0.46)
	doorBackZ := frameFrontZ + 0.04
	doorFrontZ := frameFrontZ + 0.30

	// Deep circular recessed vault vestibule rim ring.
	bs.concrete.addCylinderBetween(
		[3]float64{doorCX, doorCY, frameBackZ - 0.02},
		[3]float64{doorCX, doorCY, doorBackZ + 0.02},
		doorR*1.08, doorR*1.08, 32, true, true,
	)
	bs.steel.addTorus([3]float64{doorCX, doorCY, doorBackZ + 0.04}, doorR*1.06, 0.075, 32, 10, math.Pi*0.5, 0, 0)
	bs.brass.addTorus([3]float64{doorCX, doorCY, doorBackZ + 0.06}, doorR*1.12, 0.026, 32, 8, math.Pi*0.5, 0, 0)

	// Stepped circular machined steel vault door slab.
	bs.steel.addCylinderBetween(
		[3]float64{doorCX, doorCY, doorBackZ},
		[3]float64{doorCX, doorCY, doorFrontZ},
		doorR, doorR*0.96, 32, true, true,
	)
	bs.chrome.addTorus([3]float64{doorCX, doorCY, doorFrontZ - 0.01}, doorR*0.95, 0.032, 32, 8, math.Pi*0.5, 0, 0)
	bs.brass.addTorus([3]float64{doorCX, doorCY, doorFrontZ + 0.01}, doorR*0.78, 0.022, 28, 8, math.Pi*0.5, 0, 0)

	// 16 radial solid-chrome locking bolts protruding around the door perimeter.
	boltCount := 16
	boltAngleOff := rng.rangeF(-0.08, 0.08)
	for i := range boltCount {
		ang := boltAngleOff + 2.0*math.Pi*float64(i)/float64(boltCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := [3]float64{doorCX + ca*(doorR*0.76), doorCY + sa*(doorR*0.76), doorFrontZ - 0.11}
		pOut := [3]float64{doorCX + ca*(doorR*1.05), doorCY + sa*(doorR*1.05), doorFrontZ - 0.11}
		bs.chrome.addCylinderBetween(pIn, pOut, 0.036, 0.034, 10, true, true)
		// Perimeter face rivet stud.
		rx := doorCX + ca*(doorR*0.86)
		ry := doorCY + sa*(doorR*0.86)
		bs.chrome.addCylinderBetween(
			[3]float64{rx, ry, doorFrontZ - 0.01},
			[3]float64{rx, ry, doorFrontZ + 0.022},
			0.020, 0.016, 8, false, true,
		)
	}

	// Central stainless steel 6-spoke spinning vault handwheel.
	wheelZ := doorFrontZ + 0.14
	wheelR := doorR * 0.44
	bs.chrome.addCylinderBetween(
		[3]float64{doorCX, doorCY, doorFrontZ - 0.01},
		[3]float64{doorCX, doorCY, wheelZ + 0.03},
		0.11, 0.085, 16, false, true,
	)
	bs.gold.addCylinderBetween(
		[3]float64{doorCX, doorCY, wheelZ + 0.028},
		[3]float64{doorCX, doorCY, wheelZ + 0.052},
		0.058, 0.048, 14, false, true,
	)
	bs.chrome.addTorus([3]float64{doorCX, doorCY, wheelZ}, wheelR, 0.028, 28, 10, math.Pi*0.5, 0, 0)
	spokeRot := rng.rangeF(0, math.Pi/3.0)
	for i := range 6 {
		ang := spokeRot + 2.0*math.Pi*float64(i)/6.0
		pA := [3]float64{doorCX + math.Cos(ang)*0.07, doorCY + math.Sin(ang)*0.07, wheelZ}
		pB := [3]float64{doorCX + math.Cos(ang)*wheelR, doorCY + math.Sin(ang)*wheelR, wheelZ}
		bs.chrome.addCylinderBetween(pA, pB, 0.022, 0.018, 10, true, true)
		// Knurled handle grip extending forward on every other spoke.
		if i%2 == 0 {
			gx := doorCX + math.Cos(ang)*(wheelR*0.92)
			gy := doorCY + math.Sin(ang)*(wheelR*0.92)
			bs.rubber.addCylinderBetween(
				[3]float64{gx, gy, wheelZ},
				[3]float64{gx, gy, wheelZ + 0.095},
				0.020, 0.022, 10, true, true,
			)
		}
	}

	// Dual combination lock dials flanking the wheel.
	for _, s := range []float64{-1, 1} {
		dx := doorCX + s*(doorR*0.56)
		dy := doorCY + doorR*0.24
		bs.brass.addCylinderBetween(
			[3]float64{dx, dy, doorFrontZ},
			[3]float64{dx, dy, doorFrontZ + 0.045},
			0.088, 0.080, 16, false, true,
		)
		bs.chrome.addCylinderBetween(
			[3]float64{dx, dy, doorFrontZ + 0.045},
			[3]float64{dx, dy, doorFrontZ + 0.082},
			0.042, 0.036, 14, false, true,
		)
	}

	// Glass-fronted timelock inspection window below the handwheel.
	tlY := doorCY - doorR*0.56
	bs.brass.addBox(doorCX-0.19, tlY-0.11, doorFrontZ, doorCX+0.19, tlY+0.11, doorFrontZ+0.036)
	bs.concrete.addBox(doorCX-0.16, tlY-0.08, doorFrontZ+0.01, doorCX+0.16, tlY+0.08, doorFrontZ+0.024)
	for _, gx := range []float64{-0.08, 0.0, 0.08} {
		bs.gold.addCylinderBetween(
			[3]float64{doorCX + gx, tlY, doorFrontZ + 0.022},
			[3]float64{doorCX + gx, tlY, doorFrontZ + 0.034},
			0.032, 0.032, 12, false, true,
		)
	}
	bs.glass.addBox(doorCX-0.16, tlY-0.08, doorFrontZ+0.035, doorCX+0.16, tlY+0.08, doorFrontZ+0.044)

	// Heavy right-side articulated crane hinge assembly.
	hingeX := doorCX + doorR + 0.14
	bs.steel.addCylinder(hingeX, 0.24, doorFrontZ-0.04, 0.085, 0.085, h-0.52, 16, true, true)
	bs.brass.addCylinder(hingeX, 0.22, doorFrontZ-0.04, 0.105, 0.105, 0.09, 16, true, true)
	bs.brass.addCylinder(hingeX, h-0.36, doorFrontZ-0.04, 0.105, 0.105, 0.09, 16, true, true)
	for _, hy := range []float64{doorCY - doorR*0.52, doorCY + doorR*0.52} {
		bs.steel.addBox(doorCX+doorR*0.62, hy-0.085, doorFrontZ-0.07, hingeX+0.08, hy+0.085, doorFrontZ+0.04)
		bs.chrome.addCylinder(hingeX, hy-0.11, doorFrontZ-0.04, 0.052, 0.052, 0.22, 12, true, true)
	}

	// Left-side biometric security keypad & top vault armed beacon.
	bnkvAddSecurityKeypad(bs, -halfW+0.36, doorCY-0.10, frameFrontZ+0.08, true)
	// Overhead vault status bar (green ready + red armed beacon).
	bs.steel.addBox(-0.34, h-0.36, frameFrontZ+0.08, 0.34, h-0.24, frameFrontZ+0.15)
	bs.secRed.addBox(-0.28, h-0.33, frameFrontZ+0.145, 0.04, h-0.27, frameFrontZ+0.165)
	bs.secGreen.addBox(0.08, h-0.33, frameFrontZ+0.145, 0.28, h-0.27, frameFrontZ+0.165)
}

// -----------------------------------------------------------------------------
// 2. teller-cage: Veined marble counter, mahogany trim, brass grille & glass
// -----------------------------------------------------------------------------

func bnkvBuildTellerCage(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	counterH := 1.06

	// Stepped marble plinth & heavy lower counter body.
	bs.marble.addBox(-halfW, 0, -halfD*0.55, halfW, 0.14, halfD*0.55)
	bs.mahogany.addBox(-halfW+0.04, 0.14, -halfD*0.48, halfW-0.04, counterH-0.08, halfD*0.48)
	// Recessed mahogany wainscoting panels & brass inlay borders on public (+Z) face.
	panelCount := 3
	pw := (w - 0.32) / float64(panelCount)
	for i := range panelCount {
		px0 := -halfW + 0.16 + float64(i)*pw
		px1 := px0 + pw - 0.08
		bs.brass.addBox(px0, 0.24, halfD*0.47, px1, counterH-0.18, halfD*0.50)
		bs.marble.addBox(px0+0.03, 0.27, halfD*0.48, px1-0.03, counterH-0.21, halfD*0.515)
	}
	// Thick overhanging veined marble teller counter slab.
	bs.marble.addBox(-halfW-0.05, counterH-0.08, -halfD*0.58, halfW+0.05, counterH, halfD*0.64)
	bs.brass.addBox(-halfW-0.06, counterH-0.095, halfD*0.56, halfW+0.06, counterH-0.075, halfD*0.65)

	// Recessed stainless deal tray centered on counter.
	bs.chrome.addBox(-0.26, counterH-0.005, halfD*0.24, 0.26, counterH+0.016, halfD*0.56)
	bs.steel.addBox(-0.22, counterH+0.004, halfD*0.28, 0.22, counterH+0.018, halfD*0.52)

	// Tall armored brass teller cage superstructure rising from counterH to h.
	cageZ := halfD * 0.22
	for _, px := range []float64{-halfW + 0.06, -halfW * 0.32, halfW * 0.32, halfW - 0.06} {
		bs.brass.addBox(px-0.045, counterH, cageZ-0.045, px+0.045, h-0.10, cageZ+0.045)
		bs.gold.addBox(px-0.055, counterH, cageZ-0.055, px+0.055, counterH+0.06, cageZ+0.055)
		bs.gold.addBox(px-0.055, h-0.14, cageZ-0.055, px+0.055, h-0.08, cageZ+0.055)
	}
	// Top cornice beam with brass crest rail.
	bs.mahogany.addBox(-halfW-0.02, h-0.10, cageZ-0.08, halfW+0.02, h, cageZ+0.08)
	bs.brass.addBox(-halfW-0.04, h-0.12, cageZ-0.09, halfW+0.04, h-0.09, cageZ+0.09)

	// Armored bulletproof translucent glass panes across all 3 bays.
	bs.glass.addBox(-halfW+0.10, counterH+0.06, cageZ-0.012, halfW-0.10, h-0.14, cageZ+0.012)
	// Circular brass voice-port speaker ring centered in middle window.
	bs.brass.addTorus([3]float64{0, counterH + 0.56, cageZ + 0.018}, 0.095, 0.014, 20, 8, math.Pi*0.5, 0, 0)
	bs.chrome.addCylinderBetween([3]float64{0, counterH + 0.56, cageZ - 0.016}, [3]float64{0, counterH + 0.56, cageZ + 0.022}, 0.075, 0.075, 16, true, true)

	// Vertical brushed brass security grille bars in side bays and transom.
	for _, bay := range [][2]float64{{-halfW + 0.14, -halfW*0.32 - 0.08}, {halfW*0.32 + 0.08, halfW - 0.14}} {
		bars := 6
		for i := range bars {
			bx := bay[0] + (bay[1]-bay[0])*float64(i)/float64(bars-1)
			bs.brass.addCylinder(bx, counterH+0.04, cageZ+0.032, 0.010, 0.010, h-counterH-0.16, 8, true, true)
		}
		// Horizontal mid-transom bar.
		bs.brass.addBox(bay[0]-0.04, counterH+0.78, cageZ+0.020, bay[1]+0.04, counterH+0.81, cageZ+0.046)
	}
	// Center bay upper transom bars above the transaction window.
	for i := range 7 {
		bx := -halfW*0.28 + (halfW*0.56)*float64(i)/6.0
		bs.brass.addCylinder(bx, counterH+0.82, cageZ+0.032, 0.009, 0.009, h-counterH-0.94, 8, true, true)
	}
	bs.brass.addBox(-halfW*0.32, counterH+0.79, cageZ+0.020, halfW*0.32, counterH+0.82, cageZ+0.046)

	// Teller workstation behind the glass: banker's lamp, POS terminal, cash drawer & status sign.
	bnkvAddBankerLamp(bs, -halfW*0.58, counterH, -halfD*0.18, 0.92)
	// Teller computer monitor facing -Z (toward teller).
	monX := halfW*0.52 + rng.rangeF(-0.04, 0.04)
	bs.concrete.addBox(monX-0.18, counterH, -halfD*0.24, monX+0.18, counterH+0.03, -halfD*0.04)
	bs.steel.addCylinder(monX, counterH+0.03, -halfD*0.16, 0.022, 0.022, 0.16, 10, true, true)
	bs.concrete.addOrientedBox([3]float64{monX, counterH + 0.28, -halfD * 0.14}, [3]float64{0.42, 0.26, 0.032}, -0.10, -0.18, 0)
	bs.secGreen.addOrientedBox([3]float64{monX - 0.004, counterH + 0.28, -halfD*0.14 - 0.018}, [3]float64{0.37, 0.21, 0.008}, -0.10, -0.18, 0)
	// Illuminated "OPEN / TELLER" status plaque on the public transom.
	bs.concrete.addBox(-0.28, h-0.28, cageZ+0.04, 0.28, h-0.16, cageZ+0.08)
	bs.secGreen.addBox(-0.24, h-0.25, cageZ+0.075, 0.12, h-0.19, cageZ+0.088)
	bs.secRed.addBox(0.16, h-0.25, cageZ+0.075, 0.24, h-0.19, cageZ+0.088)

	// Under-counter steel cash drawer unit on teller (-Z) side.
	bs.steel.addBox(-0.46, 0.14, -halfD*0.54, 0.46, 0.88, -halfD*0.18)
	for i := range 3 {
		dy := 0.24 + float64(i)*0.22
		bs.chrome.addBox(-0.12, dy, -halfD*0.56, 0.12, dy+0.024, -halfD*0.53)
	}
}

// -----------------------------------------------------------------------------
// 3. deposit-box-wall: Modular safety-deposit locker bank with pulled-out tray
// -----------------------------------------------------------------------------

func bnkvBuildDepositBoxWall(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Heavy veined marble plinth base & reinforced steel cabinet carcass.
	bs.marble.addBox(-halfW, 0, -halfD, halfW, 0.14, halfD)
	bs.steel.addBox(-halfW+0.02, 0.14, -halfD+0.02, halfW-0.02, h-0.14, halfD-0.04)
	// Brushed brass architectural crown & vertical side stiles.
	bs.brass.addBox(-halfW-0.03, h-0.14, -halfD-0.02, halfW+0.03, h, halfD+0.04)
	for _, s := range []float64{-1, 1} {
		bs.brass.addBox(s*(halfW-0.04)-0.04, 0.14, halfD-0.06, s*(halfW-0.04)+0.04, h-0.14, halfD+0.02)
	}

	// Modular grid of safety-deposit box doors facing +Z.
	innerW := w - 0.22
	faceZ := halfD - 0.03
	pulledCol := 1 + rng.intN(3)
	pulledRow := 2

	type bnkvBoxBand struct {
		y0, y1 float64
		cols   int
		rows   int
	}
	bands := []bnkvBoxBand{
		{y0: 0.18, y1: 0.92, cols: 4, rows: 2}, // Large bottom bullion boxes
		{y0: 0.96, y1: 1.66, cols: 5, rows: 4}, // Medium center deposit boxes
		{y0: 1.70, y1: h - 0.22, cols: 6, rows: 5},
	}

	for bIdx, band := range bands {
		cw := innerW / float64(band.cols)
		rh := (band.y1 - band.y0) / float64(band.rows)
		// Horizontal brass divider bar between bands.
		bs.brass.addBox(-halfW+0.08, band.y0-0.025, faceZ-0.01, halfW-0.08, band.y0, faceZ+0.03)
		for r := range band.rows {
			for c := range band.cols {
				x0 := -innerW*0.5 + float64(c)*cw + 0.008
				x1 := x0 + cw - 0.016
				y0 := band.y0 + float64(r)*rh + 0.008
				y1 := y0 + rh - 0.016
				cx := 0.5 * (x0 + x1)
				cy := 0.5 * (y0 + y1)

				// Pull one medium locker open to reveal a velvet-lined tray with gold bars.
				if bIdx == 1 && c == pulledCol && r == pulledRow {
					// Dark recessed open cubby.
					bs.concrete.addBox(x0, y0, faceZ-0.18, x1, y1, faceZ+0.004)
					// Open hinged door swung 80 degrees to the left.
					bs.chrome.addOrientedBox([3]float64{x0 - 0.01, cy, faceZ + (x1-x0)*0.45}, [3]float64{0.014, y1 - y0, x1 - x0}, 0, -0.18, 0)
					// Pulled-out steel bond box tray with crimson velvet liner & 2 gold ingots.
					trayZ1 := faceZ + 0.34
					bs.steel.addBox(x0+0.012, y0+0.008, faceZ-0.06, x1-0.012, y0+0.065, trayZ1)
					bs.velvet.addBox(x0+0.020, y0+0.020, faceZ-0.04, x1-0.020, y0+0.032, trayZ1-0.012)
					bs.gold.addTrapezoidIngot(cx-0.055, y0+0.032, faceZ+0.16, 0.08, 0.16, 0.065, 0.14, 0.032, 0.05)
					bs.gold.addTrapezoidIngot(cx+0.055, y0+0.032, faceZ+0.18, 0.08, 0.16, 0.065, 0.14, 0.032, -0.04)
					bs.brass.addBox(cx-0.036, y0+0.028, trayZ1, cx+0.036, y0+0.048, trayZ1+0.016)
					continue
				}

				// Closed brushed steel locker door with recessed seam & dual brass keyholes.
				doorSlot := &bs.chrome
				if (c+r+bIdx)%3 == 0 {
					doorSlot = &bs.steel
				}
				doorSlot.addBox(x0, y0, faceZ, x1, y1, faceZ+0.020)
				// Brass number plate at top-left.
				bs.brass.addBox(x0+0.016, y1-0.036, faceZ+0.020, x0+0.072, y1-0.014, faceZ+0.026)
				// Dual-custody guard + customer keyhole cylinders.
				bs.brass.addCylinderBetween([3]float64{x1 - 0.055, cy, faceZ + 0.018}, [3]float64{x1 - 0.055, cy, faceZ + 0.030}, 0.010, 0.010, 8, false, true)
				bs.brass.addCylinderBetween([3]float64{x1 - 0.028, cy, faceZ + 0.018}, [3]float64{x1 - 0.028, cy, faceZ + 0.030}, 0.010, 0.010, 8, false, true)
			}
		}
	}

	// Integrated electronic access-control status header strip along top crown.
	bs.concrete.addBox(-0.42, h-0.11, halfD+0.03, 0.42, h-0.03, halfD+0.06)
	bs.secGreen.addBox(-0.36, h-0.09, halfD+0.055, 0.18, h-0.05, halfD+0.068)
	bs.secRed.addBox(0.24, h-0.09, halfD+0.055, 0.36, h-0.05, halfD+0.068)
}

// -----------------------------------------------------------------------------
// 4. bullion-cart: Armored rolling trolley stacked with 24k gold bullion bars
// -----------------------------------------------------------------------------

func bnkvBuildBullionCart(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	wheelR := 0.095
	deckY := wheelR*2.0 + 0.055

	// 4 heavy-duty armored swivel caster wheels resting flush on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			swivel := rng.rangeF(-0.32, 0.32)
			bnkvAddCasterWheel(bs, sx*(halfW-0.14), sz*(halfD-0.12), wheelR, deckY, swivel)
		}
	}

	// Reinforced riveted steel flatbed deck & protective dark rubber wrap-around bumper.
	bs.steel.addBox(-halfW+0.03, deckY, -halfD+0.03, halfW-0.03, deckY+0.075, halfD-0.03)
	bs.rubber.addBox(-halfW, deckY+0.012, -halfD, halfW, deckY+0.064, halfD)
	// Crimson velvet/felt load pad recessed on top of deck.
	bs.velvet.addBox(-halfW+0.08, deckY+0.074, -halfD+0.08, halfW-0.08, deckY+0.088, halfD-0.08)

	// Corner brass/chrome stanchion posts & protective containment rails.
	railH := deckY + 0.34
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*(halfW-0.07), sz*(halfD-0.07)
			bs.brass.addCylinder(px, deckY+0.075, pz, 0.018, 0.018, railH-deckY-0.075, 10, true, true)
			bs.gold.addSphere([3]float64{px, railH + 0.012, pz}, 0.024, 0.024, 0.024, 6, 10)
		}
	}
	// Longitudinal containment rails on both sides.
	for _, sz := range []float64{-1, 1} {
		rz := sz * (halfD - 0.07)
		bs.chrome.addCylinderBetween([3]float64{-halfW + 0.07, railH - 0.06, rz}, [3]float64{halfW - 0.07, railH - 0.06, rz}, 0.012, 0.012, 10, true, true)
		bs.chrome.addCylinderBetween([3]float64{-halfW + 0.07, railH - 0.18, rz}, [3]float64{halfW - 0.07, railH - 0.18, rz}, 0.012, 0.012, 10, true, true)
	}

	// Tall ergonomic push-handle bar on the +X end rising to h.
	hx := halfW - 0.06
	for _, sz := range []float64{-1, 1} {
		pz := sz * (halfD - 0.10)
		bs.steel.addCylinderBetween([3]float64{hx, deckY + 0.07, pz}, [3]float64{hx + 0.08, h - 0.04, pz}, 0.018, 0.018, 10, true, true)
	}
	bs.chrome.addCylinderBetween([3]float64{hx + 0.08, h - 0.04, -halfD + 0.10}, [3]float64{hx + 0.08, h - 0.04, halfD - 0.10}, 0.020, 0.020, 12, true, true)
	bs.rubber.addCylinderBetween([3]float64{hx + 0.08, h - 0.04, -halfD + 0.18}, [3]float64{hx + 0.08, h - 0.04, halfD - 0.18}, 0.025, 0.025, 12, true, true)

	// Stacked pyramids of 24k gold bullion ingots!
	bnkvAddGoldIngotStack(bs, -0.04, deckY+0.088, 0.0, 4, 4, 4, rng)

	// Electronic RFID weight-sensor transponder mounted on push handle crossbar.
	bs.concrete.addBox(hx+0.03, h-0.28, -0.14, hx+0.11, h-0.14, 0.14)
	bs.secGreen.addBox(hx+0.105, h-0.24, -0.09, hx+0.120, h-0.18, 0.05)
	bs.secRed.addSphere([3]float64{hx + 0.112, h - 0.21, 0.095}, 0.012, 0.012, 0.012, 6, 8)
}

// -----------------------------------------------------------------------------
// 5. check-desk: Grand lobby marble & mahogany writing island with twin lamps
// -----------------------------------------------------------------------------

func bnkvBuildCheckDesk(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	deskH := 0.96

	// Stepped veined marble twin-pedestal base resting flush on y = 0.
	bs.marble.addBox(-halfW+0.06, 0, -halfD*0.66, halfW-0.06, 0.10, halfD*0.66)
	for _, s := range []float64{-1, 1} {
		px := s * (halfW - 0.34)
		bs.mahogany.addBox(px-0.18, 0.10, -halfD*0.52, px+0.18, deskH-0.08, halfD*0.52)
		// Fluted brass accent ribs on each pedestal.
		for _, rz := range []float64{-halfD * 0.53, halfD * 0.53} {
			for i := -1; i <= 1; i++ {
				bs.brass.addCylinder(px+float64(i)*0.09, 0.14, rz, 0.012, 0.012, deskH-0.26, 8, true, true)
			}
		}
	}
	// Central mahogany stretcher cabinet & brass kickplate.
	bs.mahogany.addBox(-halfW+0.52, 0.18, -halfD*0.24, halfW-0.52, deskH-0.08, halfD*0.24)
	bs.brass.addBox(-halfW+0.50, 0.10, -halfD*0.26, halfW-0.50, 0.18, halfD*0.26)

	// Thick polished veined marble writing tabletop with brass edge molding.
	bs.marble.addBox(-halfW, deskH-0.075, -halfD, halfW, deskH, halfD)
	bs.brass.addBox(-halfW-0.015, deskH-0.085, -halfD-0.015, halfW+0.015, deskH-0.065, halfD+0.015)

	// Central raised mahogany & brass deposit-slip organizer rack.
	rackH := deskH + 0.22
	bs.mahogany.addBox(-halfW*0.72, deskH, -0.10, halfW*0.72, rackH, 0.10)
	bs.brass.addBox(-halfW*0.74, rackH, -0.11, halfW*0.74, rackH+0.022, 0.11)
	// Deposit slip compartments with crisp marble-white paper stacks.
	for i := -2; i <= 2; i++ {
		sx := float64(i) * (w * 0.24)
		bs.brass.addBox(sx-0.010, deskH, -0.12, sx+0.010, rackH, 0.12)
		if i < 2 {
			px := sx + w*0.12
			bs.marble.addBox(px-0.08, deskH+0.005, 0.11, px+0.08, deskH+0.032, 0.24)
			bs.marble.addBox(px-0.08, deskH+0.005, -0.24, px+0.08, deskH+0.032, -0.11)
		}
	}

	// Twin chained brass desk pens & inkwell sockets.
	for _, s := range []float64{-1, 1} {
		px := s * (halfW*0.44 + rng.rangeF(-0.04, 0.04))
		for _, sideZ := range []float64{-0.26, 0.26} {
			bs.brass.addCylinder(px, deskH, sideZ, 0.026, 0.020, 0.024, 10, true, true)
			bs.gold.addCylinderBetween(
				[3]float64{px, deskH + 0.020, sideZ},
				[3]float64{px + s*0.04, deskH + 0.145, sideZ * 0.88},
				0.006, 0.004, 8, true, true,
			)
		}
	}

	// Twin glowing Art Deco banker's lamps mounted on the central divider rack.
	lampScale := min(1.0, (h-rackH)/0.34)
	bnkvAddBankerLamp(bs, -halfW*0.42, rackH+0.02, 0, lampScale)
	bnkvAddBankerLamp(bs, halfW*0.42, rackH+0.02, 0, lampScale)

	// Small glowing exchange-rate / queue indicator strip centered on the divider.
	bs.concrete.addBox(-0.18, deskH+0.06, 0.10, 0.18, deskH+0.16, 0.13)
	bs.secGreen.addBox(-0.15, deskH+0.08, 0.126, 0.09, deskH+0.14, 0.136)
	bs.secRed.addBox(0.11, deskH+0.08, 0.126, 0.15, deskH+0.14, 0.136)
}

// -----------------------------------------------------------------------------
// 6. stanchion-rope: Heavy brass queue stanchions & draped crimson velvet rope
// -----------------------------------------------------------------------------

func bnkvBuildStanchionRope(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	postH := min(h-0.12, 0.98)
	baseR := min(0.17, d*0.42)
	postXs := []float64{-halfW + baseR + 0.04, halfW - baseR - 0.04}

	for _, px := range postXs {
		// Non-slip dark rubber floor pad ring resting flush on y = 0.
		bs.rubber.addCylinder(px, 0, 0, baseR, baseR, 0.016, 20, true, true)
		// Weighted domed brushed-brass stanchion base.
		bs.brass.addLathe(px, 0.014, 0, [][2]float64{
			{baseR * 0.96, 0},
			{baseR * 0.94, 0.028},
			{baseR * 0.72, 0.068},
			{baseR * 0.34, 0.105},
			{0.028, 0.125},
		}, 20, true, true)
		// Fluted vertical brass column.
		bs.brass.addCylinder(px, 0.12, 0, 0.026, 0.024, postH-0.22, 16, true, true)
		// Collar clip ring near top.
		bs.gold.addTorus([3]float64{px, postH - 0.12, 0}, 0.036, 0.008, 16, 6, 0, 0, 0)
		// Crown finial sphere on top.
		bs.brass.addCylinder(px, postH-0.10, 0, 0.030, 0.018, 0.05, 14, true, true)
		bs.gold.addSphere([3]float64{px, postH - 0.01, 0}, 0.046, 0.046, 0.046, 10, 16)
	}

	// Braided crimson velvet barrier rope draped in a smooth catenary curve.
	ropeY := postH - 0.12
	sag := 0.24 + rng.rangeF(-0.025, 0.025)
	leftHook := [3]float64{postXs[0] + 0.045, ropeY, 0}
	rightHook := [3]float64{postXs[1] - 0.045, ropeY, 0}
	bs.velvet.addCatenaryTube(leftHook, rightHook, sag, 0.022, 18, 10)
	// Polished chrome/gold snap-hook end ferrules.
	bs.chrome.addCylinderBetween([3]float64{postXs[0] + 0.028, ropeY, 0}, [3]float64{postXs[0] + 0.095, ropeY - 0.02, 0}, 0.014, 0.025, 10, true, true)
	bs.chrome.addCylinderBetween([3]float64{postXs[1] - 0.028, ropeY, 0}, [3]float64{postXs[1] - 0.095, ropeY - 0.02, 0}, 0.014, 0.025, 10, true, true)

	// Compact VIP directional lobby sign frame mounted atop the left post.
	signX := postXs[0]
	signY0 := postH + 0.03
	bs.brass.addCylinder(signX, postH-0.02, 0, 0.012, 0.012, 0.06, 10, true, true)
	bs.brass.addBox(signX-0.16, signY0, -0.018, signX+0.16, h, 0.018)
	bs.marble.addBox(signX-0.14, signY0+0.015, -0.022, signX+0.14, h-0.015, 0.022)
	bs.secGreen.addBox(signX-0.10, signY0+0.032, 0.020, signX+0.04, h-0.032, 0.028)
	bs.secRed.addBox(signX+0.06, signY0+0.032, 0.020, signX+0.11, h-0.032, 0.028)
}

// -----------------------------------------------------------------------------
// 7. security-console: High-security bank guard desk with triple CCTV monitors
// -----------------------------------------------------------------------------

func bnkvBuildSecurityConsole(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	deskH := 0.84

	// Armored concrete & steel wrap-around console pedestal resting flush on y = 0.
	bs.rubber.addBox(-halfW+0.04, 0, -halfD*0.62, halfW-0.04, 0.04, halfD*0.62)
	bs.steel.addBox(-halfW+0.02, 0.04, -halfD*0.58, halfW-0.02, deskH-0.06, halfD*0.58)
	// Front (+Z) veined marble & mahogany architectural modesty panel.
	bs.marble.addBox(-halfW+0.08, 0.12, halfD*0.56, halfW-0.08, deskH-0.12, halfD*0.63)
	bs.brass.addBox(-halfW+0.06, 0.10, halfD*0.58, halfW-0.06, 0.13, halfD*0.64)
	bs.brass.addBox(-halfW+0.06, deskH-0.13, halfD*0.58, halfW-0.06, deskH-0.10, halfD*0.64)

	// Thick dark mahogany & steel workstation desktop.
	bs.mahogany.addBox(-halfW, deskH-0.06, -halfD*0.72, halfW, deskH, halfD*0.68)

	// Sloped tactile control deck with illuminated keypad matrix & emergency alarm button.
	bs.concrete.addOrientedBox([3]float64{0, deskH + 0.065, -halfD * 0.14}, [3]float64{w * 0.78, 0.10, 0.34}, 0.24, 0, 0)
	// Key matrix buttons.
	for row := range 3 {
		for col := range 8 {
			bx := -0.44 + float64(col)*0.075
			bz := -halfD*0.24 + float64(row)*0.065
			by := deskH + 0.105 + float64(row)*0.015
			slot := &bs.chrome
			if (row+col)%5 == 0 {
				slot = &bs.secGreen
			}
			slot.addBox(bx-0.022, by, bz-0.018, bx+0.022, by+0.018, bz+0.018)
		}
	}
	// Vault-lock override lever & bright red emergency lockdown mushroom button.
	bs.steel.addBox(0.32, deskH+0.08, -halfD*0.22, 0.44, deskH+0.14, -halfD*0.04)
	bs.chrome.addCylinderBetween([3]float64{0.38, deskH + 0.12, -halfD * 0.13}, [3]float64{0.38, deskH + 0.26, -halfD*0.13 + 0.05}, 0.010, 0.010, 8, true, true)
	bs.brass.addSphere([3]float64{0.38, deskH + 0.265, -halfD*0.13 + 0.05}, 0.024, 0.024, 0.024, 6, 10)
	bs.steel.addCylinder(0.58, deskH+0.08, -halfD*0.14, 0.046, 0.042, 0.04, 12, true, true)
	bs.secRed.addCylinder(0.58, deskH+0.12, -halfD*0.14, 0.036, 0.038, 0.028, 12, true, true)

	// Triple angled widescreen CCTV security monitors mounted on chrome arms.
	monY := deskH + 0.38
	monBaseZ := halfD * 0.18
	monConfigs := []struct {
		x   float64
		z   float64
		yaw float64
		red bool
	}{
		{x: -halfW * 0.56, z: monBaseZ - 0.09, yaw: 0.34, red: false},
		{x: 0.0, z: monBaseZ, yaw: 0.0, red: true},
		{x: halfW * 0.56, z: monBaseZ - 0.09, yaw: -0.34, red: false},
	}
	for _, mc := range monConfigs {
		bs.chrome.addCylinder(mc.x, deskH, mc.z+0.05, 0.024, 0.024, 0.36, 10, true, true)
		bs.concrete.addOrientedBox([3]float64{mc.x, monY, mc.z}, [3]float64{0.58, 0.36, 0.042}, -0.06, mc.yaw, 0)
		// Glowing CCTV camera feed on -Z (guard side) and telemetry strip on +Z.
		screenOff := bnkvRotEuler([3]float64{0, 0, -0.024}, -0.06, mc.yaw, 0)
		if mc.red {
			bs.secRed.addOrientedBox(bnkvVecAdd([3]float64{mc.x, monY, mc.z}, screenOff), [3]float64{0.52, 0.29, 0.008}, -0.06, mc.yaw, 0)
		} else {
			bs.secGreen.addOrientedBox(bnkvVecAdd([3]float64{mc.x, monY, mc.z}, screenOff), [3]float64{0.52, 0.29, 0.008}, -0.06, mc.yaw, 0)
		}
		// Subtle front status LED strip.
		frontOff := bnkvRotEuler([3]float64{0, 0.14, 0.024}, -0.06, mc.yaw, 0)
		bs.secGreen.addOrientedBox(bnkvVecAdd([3]float64{mc.x, monY, mc.z}, frontOff), [3]float64{0.22, 0.018, 0.008}, -0.06, mc.yaw, 0)
	}

	// Armored glass security sneeze/blast shield along the front edge.
	bs.brass.addCylinder(-halfW+0.08, deskH, halfD*0.54, 0.016, 0.016, h-deskH-0.14, 10, true, true)
	bs.brass.addCylinder(halfW-0.08, deskH, halfD*0.54, 0.016, 0.016, h-deskH-0.14, 10, true, true)
	bs.glass.addBox(-halfW+0.09, deskH+0.04, halfD*0.53, halfW-0.09, h-0.16, halfD*0.55)

	// Dual-tone laser-grid security status beacon tower on the right corner.
	beaconX := halfW - 0.16 + rng.rangeF(-0.02, 0.02)
	bs.steel.addCylinder(beaconX, deskH, halfD*0.30, 0.032, 0.028, h-deskH-0.18, 12, true, true)
	bs.secGreen.addCylinder(beaconX, h-0.18, halfD*0.30, 0.034, 0.034, 0.08, 12, true, true)
	bs.secRed.addCylinder(beaconX, h-0.10, halfD*0.30, 0.034, 0.030, 0.10, 12, true, true)
}

// -----------------------------------------------------------------------------
// 8. grand-bank-vault: Assembled heist-ready grand bank vault & vestibule scene
// -----------------------------------------------------------------------------

func bnkvBuildGrandBankVault(bs *bnkvBuilderSet, w, d, h float64, rng *bnkvRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.14
	wallZ := -halfD + 0.42

	// Polished veined marble vault floor slab with inlaid brass border strips.
	bs.marble.addBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	bs.brass.addBox(-halfW+0.48, floorH-0.004, -halfD+0.48, halfW-0.48, floorH+0.008, -halfD+0.56)
	bs.brass.addBox(-halfW+0.48, floorH-0.004, halfD-0.56, halfW-0.48, floorH+0.008, halfD-0.48)
	bs.brass.addBox(-halfW+0.48, floorH-0.004, -halfD+0.48, -halfW+0.56, floorH+0.008, halfD-0.48)
	bs.brass.addBox(halfW-0.56, floorH-0.004, -halfD+0.48, halfW-0.48, floorH+0.008, halfD-0.48)

	// Rear reinforced concrete & marble vault bulkhead wall + left wing wall.
	bs.concrete.addBox(-halfW, floorH, -halfD, halfW, h, wallZ)
	bs.marble.addBox(-halfW, floorH, -halfD, -halfW+0.32, h, halfD*0.42)
	// Classical marble cornice and coffered ceiling header beam across rear.
	bs.marble.addBox(-halfW, h-0.28, -halfD, halfW, h, wallZ+0.34)
	bs.brass.addBox(-halfW, h-0.31, wallZ+0.26, halfW, h-0.27, wallZ+0.36)

	// 1. Centerpiece monumental circular steel vault door embedded in rear bulkhead.
	var vdoor bnkvBuilderSet
	bnkvBuildVaultDoor(&vdoor, 2.80, 0.96, 2.95, rng)
	bnkvAppendSet(bs, &vdoor, [3]float64{0.0, floorH, wallZ + 0.34}, 0, 0, 0, 1.0)

	// 2. Left-wall modular safety-deposit box bank.
	var depositWall bnkvBuilderSet
	bnkvBuildDepositBoxWall(&depositWall, 2.40, 0.62, 2.46, rng)
	bnkvAppendSet(bs, &depositWall, [3]float64{-halfW + 0.66, floorH, -0.55}, 0, math.Pi*0.5, 0, 1.0)

	// 3. Right-rear armored teller cage & verification window.
	var teller bnkvBuilderSet
	bnkvBuildTellerCage(&teller, 2.50, 1.10, 2.38, rng)
	bnkvAppendSet(bs, &teller, [3]float64{2.78, floorH, wallZ + 1.12}, 0, -math.Pi*0.26, 0, 1.0)

	// 4. Heavy bullion cart loaded with 24k gold bars rolled out in front of the vault.
	var cart bnkvBuilderSet
	bnkvBuildBullionCart(&cart, 1.24, 0.78, 1.12, rng)
	bnkvAppendSet(bs, &cart, [3]float64{-0.72, floorH, 0.45}, 0, 0.32+rng.rangeF(-0.08, 0.08), 0, 1.0)

	// 5. High-security guard console on the right foreground.
	var console bnkvBuilderSet
	bnkvBuildSecurityConsole(&console, 2.00, 1.00, 1.52, rng)
	bnkvAppendSet(bs, &console, [3]float64{2.45, floorH, 1.55}, 0, -math.Pi*0.36, 0, 1.0)

	// 6. Grand lobby check-writing desk on the left foreground.
	var desk bnkvBuilderSet
	bnkvBuildCheckDesk(&desk, 1.85, 0.86, 1.26, rng)
	bnkvAppendSet(bs, &desk, [3]float64{-2.35, floorH, 1.75}, 0, math.Pi*0.14, 0, 1.0)

	// 7. Brass stanchions & crimson velvet barrier rope cordoning the VIP vault approach.
	var stanchion bnkvBuilderSet
	bnkvBuildStanchionRope(&stanchion, 2.15, 0.42, 1.12, rng)
	bnkvAppendSet(bs, &stanchion, [3]float64{0.10, floorH, 2.30}, 0, 0, 0, 1.0)

	// Overhead brass-framed vault light coves & crisscrossing red laser security grid across the vault threshold!
	for _, lx := range []float64{-1.65, 1.65} {
		bs.brass.addBox(lx-0.55, h-0.22, -0.35, lx+0.55, h-0.14, 0.35)
		bs.secGreen.addBox(lx-0.48, h-0.23, -0.28, lx+0.48, h-0.21, 0.28)
	}
	// Twin steel laser emitter pylons flanking the vault door threshold with glowing red laser trip-beams.
	pylonZ := wallZ + 1.15
	for _, s := range []float64{-1, 1} {
		px := s * 1.68
		bs.steel.addBox(px-0.06, floorH, pylonZ-0.06, px+0.06, floorH+2.10, pylonZ+0.06)
		bs.brass.addBox(px-0.07, floorH, pylonZ-0.07, px+0.07, floorH+0.12, pylonZ+0.07)
	}
	for _, ly := range []float64{0.48, 0.96, 1.44, 1.88} {
		bs.secRed.addCylinderBetween(
			[3]float64{-1.62, floorH + ly, pylonZ},
			[3]float64{1.62, floorH + ly, pylonZ},
			0.008, 0.008, 8, true, true,
		)
	}
	// Diagonal laser beam for classic heist security framing.
	bs.secRed.addCylinderBetween(
		[3]float64{-1.62, floorH + 0.55, pylonZ},
		[3]float64{1.62, floorH + 1.80, pylonZ},
		0.008, 0.008, 8, true, true,
	)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with bank vault lighting
// -----------------------------------------------------------------------------

// BuildBankSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// bank prop GLB asset under style-matched architectural vault lighting.
func BuildBankSceneDoc(glbRelPath string, report BankReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.45)

	az := 0.42
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bnkvLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := bnkvResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = bnkvResolveStyle(DefaultBankStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.28)

	modelID := "bank_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bnkvRoundF32(camX),
			Y:    bnkvRoundF32(camY),
			PosZ: bnkvRoundF32(camZ),
			RotX: bnkvRoundF32(camPitch),
			RotY: bnkvRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "bank_vault_key",
			Name: "Grand Bank Overhead Key Light",
			X:    bnkvRoundF32(cx - dist*0.48),
			Y:    bnkvRoundF32(cy + dist*1.15),
			PosZ: bnkvRoundF32(cz + dist*0.62),
			RotX: -0.68,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bank_vault_accent",
			Name: "Vault Brass & Security Accent Light",
			X:    bnkvRoundF32(cx + spanX*0.64),
			Y:    bnkvRoundF32(max(1.5, spanY*0.86)),
			PosZ: bnkvRoundF32(cz + spanZ*0.58),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     bnkvRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bank " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Bank - " + report.Type,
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
				HeightFalloff: 0.16,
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

// BuildBankSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated bank asset.
func BuildBankSceneYAML(glbRelPath string, report BankReport) ([]byte, error) {
	doc := BuildBankSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bank scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bank scene: %w", err)
	}
	return raw, nil
}

func bnkvLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bnkvClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bnkvRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
