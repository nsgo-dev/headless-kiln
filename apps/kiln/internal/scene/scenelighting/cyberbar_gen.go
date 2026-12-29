package scenelighting

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural cyberpunk noodle stall, neon-synth bar, and rain-alley kiosk prop presets for BuildCyberbar.
const (
	CyberbarTypeNoodleKiosk     = "noodle-kiosk"
	CyberbarTypeSynthBarCounter = "synth-bar-counter"
	CyberbarTypeNeonSignRig     = "neon-sign-rig"
	CyberbarTypeHoloVending     = "holo-vending"
	CyberbarTypeChromeBarstool  = "chrome-barstool"
	CyberbarTypeSteamVentUnit   = "steam-vent-unit"
	CyberbarTypeAlleyBooth      = "alley-booth"
	CyberbarTypeCyberAlleyBar   = "cyber-alley-bar"
)

// Supported material and lighting styles for BuildCyberbar.
const (
	CyberbarStyleNeoTokyo    = "neo-tokyo"
	CyberbarStyleMagentaRain = "magenta-rain"
	CyberbarStyleAcidChrome  = "acid-chrome"
	CyberbarStyleAmberNoir   = "amber-noir"
)

// Defaults for procedural cyberpunk bar and rain-alley kiosk asset generation.
const (
	DefaultCyberbarType  = CyberbarTypeNoodleKiosk
	DefaultCyberbarStyle = CyberbarStyleNeoTokyo
	DefaultCyberbarSeed  = int64(1)
)

// CyberbarTypes returns all 8 supported cyberbar prop presets in canonical order.
func CyberbarTypes() []string {
	return []string{
		CyberbarTypeNoodleKiosk,
		CyberbarTypeSynthBarCounter,
		CyberbarTypeNeonSignRig,
		CyberbarTypeHoloVending,
		CyberbarTypeChromeBarstool,
		CyberbarTypeSteamVentUnit,
		CyberbarTypeAlleyBooth,
		CyberbarTypeCyberAlleyBar,
	}
}

// CyberbarStyles returns all 4 supported cyberbar styles in canonical order.
func CyberbarStyles() []string {
	return []string{
		CyberbarStyleNeoTokyo,
		CyberbarStyleMagentaRain,
		CyberbarStyleAcidChrome,
		CyberbarStyleAmberNoir,
	}
}

// CyberbarOptions configures procedural cyberpunk noodle stall, neon-synth bar,
// and rain-alley kiosk prop generation. Generated assets rest flush on y = 0
// with deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type CyberbarOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CyberbarReport summarizes a generated procedural cyberbar asset.
type CyberbarReport struct {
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

type cybrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func cybrDefaultDims(preset string) (cybrDefaults, bool) {
	switch preset {
	case CyberbarTypeNoodleKiosk:
		return cybrDefaults{Width: 3.6, Depth: 2.4, Height: 3.1}, true
	case CyberbarTypeSynthBarCounter:
		return cybrDefaults{Width: 4.2, Depth: 1.8, Height: 2.65}, true
	case CyberbarTypeNeonSignRig:
		return cybrDefaults{Width: 2.4, Depth: 0.9, Height: 3.8}, true
	case CyberbarTypeHoloVending:
		return cybrDefaults{Width: 1.5, Depth: 1.0, Height: 2.35}, true
	case CyberbarTypeChromeBarstool:
		return cybrDefaults{Width: 0.62, Depth: 0.62, Height: 0.94}, true
	case CyberbarTypeSteamVentUnit:
		return cybrDefaults{Width: 1.8, Depth: 1.2, Height: 2.6}, true
	case CyberbarTypeAlleyBooth:
		return cybrDefaults{Width: 2.6, Depth: 2.1, Height: 2.35}, true
	case CyberbarTypeCyberAlleyBar:
		return cybrDefaults{Width: 11.5, Depth: 9.0, Height: 4.4}, true
	default:
		return cybrDefaults{}, false
	}
}

type cybrStyleSpec struct {
	gunmetalRGB     [3]float32
	gunmetalRough   float32
	gunmetalMetal   float32
	steelRGB        [3]float32
	chromeRGB       [3]float32
	asphaltRGB      [3]float32
	asphaltRough    float32
	vinylRGB        [3]float32
	ceramicRGB      [3]float32
	acrylicRGB      [3]float32
	cableRGB        [3]float32
	neonPrimaryRGB  [3]float32
	neonPrimaryGain float32
	neonSecondRGB   [3]float32
	neonSecondGain  float32
	neonWarmRGB     [3]float32
	neonWarmGain    float32
	holoRGB         [3]float32
	holoGain        float32
	skyZenith       string
	skyHorizon      string
	skyGround       string
	fogColor        string
	keyHex          string
	fillHex         string
	ambientHex      string
	keyIntensity    float32
	fillInt         float32
	ambientInt      float32
	iblInt          float32
	fogDensity      float32
}

func cybrResolveStyle(name string) (string, cybrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultCyberbarStyle
	}
	switch s {
	case CyberbarStyleNeoTokyo:
		return s, cybrStyleSpec{
			gunmetalRGB:     [3]float32{0.11, 0.13, 0.16},
			gunmetalRough:   0.42,
			gunmetalMetal:   0.80,
			steelRGB:        [3]float32{0.68, 0.72, 0.76},
			chromeRGB:       [3]float32{0.88, 0.91, 0.94},
			asphaltRGB:      [3]float32{0.09, 0.10, 0.12},
			asphaltRough:    0.22,
			vinylRGB:        [3]float32{0.46, 0.08, 0.14},
			ceramicRGB:      [3]float32{0.86, 0.84, 0.78},
			acrylicRGB:      [3]float32{0.26, 0.62, 0.74},
			cableRGB:        [3]float32{0.07, 0.08, 0.09},
			neonPrimaryRGB:  [3]float32{0.10, 0.94, 1.00},
			neonPrimaryGain: 4.8,
			neonSecondRGB:   [3]float32{1.00, 0.16, 0.64},
			neonSecondGain:  4.6,
			neonWarmRGB:     [3]float32{1.00, 0.66, 0.20},
			neonWarmGain:    3.8,
			holoRGB:         [3]float32{0.18, 0.88, 1.00},
			holoGain:        4.4,
			skyZenith:       "#060916",
			skyHorizon:      "#1a1432",
			skyGround:       "#080a12",
			fogColor:        "#14162b",
			keyHex:          "#c8e8ff",
			fillHex:         "#ff2a9d",
			ambientHex:      "#262446",
			keyIntensity:    1.65,
			fillInt:         1.15,
			ambientInt:      0.30,
			iblInt:          0.42,
			fogDensity:      0.0052,
		}, nil
	case CyberbarStyleMagentaRain:
		return s, cybrStyleSpec{
			gunmetalRGB:     [3]float32{0.12, 0.10, 0.16},
			gunmetalRough:   0.38,
			gunmetalMetal:   0.82,
			steelRGB:        [3]float32{0.64, 0.62, 0.72},
			chromeRGB:       [3]float32{0.86, 0.84, 0.94},
			asphaltRGB:      [3]float32{0.08, 0.07, 0.12},
			asphaltRough:    0.18,
			vinylRGB:        [3]float32{0.34, 0.10, 0.36},
			ceramicRGB:      [3]float32{0.88, 0.82, 0.86},
			acrylicRGB:      [3]float32{0.58, 0.24, 0.68},
			cableRGB:        [3]float32{0.08, 0.06, 0.10},
			neonPrimaryRGB:  [3]float32{1.00, 0.14, 0.72},
			neonPrimaryGain: 5.0,
			neonSecondRGB:   [3]float32{0.56, 0.26, 1.00},
			neonSecondGain:  4.6,
			neonWarmRGB:     [3]float32{1.00, 0.44, 0.34},
			neonWarmGain:    3.9,
			holoRGB:         [3]float32{0.96, 0.32, 0.88},
			holoGain:        4.6,
			skyZenith:       "#0d0518",
			skyHorizon:      "#2d123c",
			skyGround:       "#0d0614",
			fogColor:        "#220e30",
			keyHex:          "#f2c8ff",
			fillHex:         "#ff22a8",
			ambientHex:      "#361844",
			keyIntensity:    1.55,
			fillInt:         1.25,
			ambientInt:      0.32,
			iblInt:          0.40,
			fogDensity:      0.0058,
		}, nil
	case CyberbarStyleAcidChrome:
		return s, cybrStyleSpec{
			gunmetalRGB:     [3]float32{0.15, 0.17, 0.18},
			gunmetalRough:   0.32,
			gunmetalMetal:   0.88,
			steelRGB:        [3]float32{0.76, 0.80, 0.82},
			chromeRGB:       [3]float32{0.92, 0.95, 0.96},
			asphaltRGB:      [3]float32{0.10, 0.12, 0.11},
			asphaltRough:    0.20,
			vinylRGB:        [3]float32{0.12, 0.24, 0.18},
			ceramicRGB:      [3]float32{0.84, 0.88, 0.84},
			acrylicRGB:      [3]float32{0.34, 0.76, 0.44},
			cableRGB:        [3]float32{0.08, 0.10, 0.09},
			neonPrimaryRGB:  [3]float32{0.42, 1.00, 0.18},
			neonPrimaryGain: 4.8,
			neonSecondRGB:   [3]float32{0.10, 0.94, 0.88},
			neonSecondGain:  4.4,
			neonWarmRGB:     [3]float32{0.94, 0.96, 0.22},
			neonWarmGain:    3.8,
			holoRGB:         [3]float32{0.36, 1.00, 0.56},
			holoGain:        4.5,
			skyZenith:       "#05100c",
			skyHorizon:      "#122c22",
			skyGround:       "#07100c",
			fogColor:        "#0f221c",
			keyHex:          "#dcffea",
			fillHex:         "#58ff2e",
			ambientHex:      "#1c382c",
			keyIntensity:    1.75,
			fillInt:         1.10,
			ambientInt:      0.30,
			iblInt:          0.48,
			fogDensity:      0.0046,
		}, nil
	case CyberbarStyleAmberNoir:
		return s, cybrStyleSpec{
			gunmetalRGB:     [3]float32{0.13, 0.11, 0.10},
			gunmetalRough:   0.48,
			gunmetalMetal:   0.76,
			steelRGB:        [3]float32{0.62, 0.58, 0.54},
			chromeRGB:       [3]float32{0.84, 0.78, 0.70},
			asphaltRGB:      [3]float32{0.09, 0.08, 0.08},
			asphaltRough:    0.24,
			vinylRGB:        [3]float32{0.38, 0.12, 0.08},
			ceramicRGB:      [3]float32{0.88, 0.82, 0.72},
			acrylicRGB:      [3]float32{0.76, 0.48, 0.20},
			cableRGB:        [3]float32{0.08, 0.07, 0.06},
			neonPrimaryRGB:  [3]float32{1.00, 0.62, 0.12},
			neonPrimaryGain: 4.8,
			neonSecondRGB:   [3]float32{1.00, 0.26, 0.12},
			neonSecondGain:  4.4,
			neonWarmRGB:     [3]float32{1.00, 0.82, 0.36},
			neonWarmGain:    4.0,
			holoRGB:         [3]float32{1.00, 0.70, 0.26},
			holoGain:        4.4,
			skyZenith:       "#100804",
			skyHorizon:      "#301a0c",
			skyGround:       "#0e0805",
			fogColor:        "#24140a",
			keyHex:          "#ffe0b8",
			fillHex:         "#ff8c24",
			ambientHex:      "#3c2414",
			keyIntensity:    1.70,
			fillInt:         1.12,
			ambientInt:      0.32,
			iblInt:          0.38,
			fogDensity:      0.0054,
		}, nil
	default:
		return "", cybrStyleSpec{}, fmt.Errorf("scene: unsupported cyberbar style %q (want one of: %s)", name, strings.Join(CyberbarStyles(), ", "))
	}
}

type cybrResolvedOpts struct {
	preset  string
	style   string
	palette cybrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims cybrDefaults
	seed    int64
}

func cybrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func cybrResolveOptions(opts CyberbarOptions) (cybrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCyberbarType
	}
	defs, ok := cybrDefaultDims(preset)
	if !ok {
		return cybrResolvedOpts{}, fmt.Errorf("scene: unsupported cyberbar type %q (want one of: %s)", opts.Type, strings.Join(CyberbarTypes(), ", "))
	}

	styleName, pal, err := cybrResolveStyle(opts.Style)
	if err != nil {
		return cybrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !cybrIsPosFinite(w) {
		return cybrResolvedOpts{}, fmt.Errorf("scene: cyberbar width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !cybrIsPosFinite(d) {
		return cybrResolvedOpts{}, fmt.Errorf("scene: cyberbar depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !cybrIsPosFinite(h) {
		return cybrResolvedOpts{}, fmt.Errorf("scene: cyberbar height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCyberbarSeed
	}

	return cybrResolvedOpts{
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

// cybrRNG is a deterministic xorshift64* PRNG for cyberbar prop generation.
type cybrRNG struct {
	state uint64
}

func cybrNewRNG(seed int64) *cybrRNG {
	s := uint64(seed) ^ 0x4359424552424152
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &cybrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *cybrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *cybrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *cybrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// cybrMeshBuilder accumulates geometry for one PBR material slot.
type cybrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type cybrBuilderSet struct {
	gunmetal    cybrMeshBuilder
	steel       cybrMeshBuilder
	chrome      cybrMeshBuilder
	asphalt     cybrMeshBuilder
	vinyl       cybrMeshBuilder
	ceramic     cybrMeshBuilder
	acrylic     cybrMeshBuilder
	cable       cybrMeshBuilder
	neonPrimary cybrMeshBuilder
	neonSecond  cybrMeshBuilder
	neonWarm    cybrMeshBuilder
	holo        cybrMeshBuilder
}

func (bs *cybrBuilderSet) AllBuilders() []*cybrMeshBuilder {
	return []*cybrMeshBuilder{
		&bs.gunmetal,
		&bs.steel,
		&bs.chrome,
		&bs.asphalt,
		&bs.vinyl,
		&bs.ceramic,
		&bs.acrylic,
		&bs.cable,
		&bs.neonPrimary,
		&bs.neonSecond,
		&bs.neonWarm,
		&bs.holo,
	}
}

func cybrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func cybrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func cybrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cybrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func cybrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cybrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func cybrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func cybrVecNorm(a [3]float64) [3]float64 {
	l := cybrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func cybrToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func cybrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		cx, sx := math.Cos(rx), math.Sin(rx)
		y, z = y*cx-z*sx, y*sx+z*cx
	}
	if ry != 0 {
		cy, sy := math.Cos(ry), math.Sin(ry)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	if rz != 0 {
		cz, sz := math.Cos(rz), math.Sin(rz)
		x, y = x*cz-y*sz, x*sz+y*cz
	}
	return [3]float64{x, y, z}
}

func (b *cybrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := cybrVecSub(c, a)
	ac := cybrVecSub(d, a)
	n := cybrVecCross(ab, ac)
	if cybrVecLen(n) < 1e-12 {
		return
	}
	n = cybrVecNorm(n)

	uAxis := cybrVecNorm(ab)
	vAxis := cybrVecCross(n, uAxis)
	if uvScale <= 0 {
		uvScale = 1.0
	}

	base := uint32(len(b.Pos))
	nv := cybrToVec3(n)
	for _, pt := range [3][3]float64{a, c, d} {
		rel := cybrVecSub(pt, a)
		b.Pos = append(b.Pos, cybrToVec3(pt))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{
			X: float32(cybrVecDot(rel, uAxis) * uvScale),
			Y: float32(cybrVecDot(rel, vAxis) * uvScale),
		})
	}
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *cybrMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := cybrVecSub(p1, p0)
	e2 := cybrVecSub(p3, p0)
	n := cybrVecCross(e1, e2)
	if cybrVecLen(n) < 1e-12 {
		return
	}
	n = cybrVecNorm(n)
	if uvScale <= 0 {
		uvScale = 1.0
	}
	uLen := cybrVecLen(e1) * uvScale
	vLen := cybrVecLen(e2) * uvScale
	base := uint32(len(b.Pos))
	nv := cybrToVec3(n)
	b.Pos = append(b.Pos, cybrToVec3(p0), cybrToVec3(p1), cybrToVec3(p2), cybrToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *cybrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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
	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 1.0)
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 1.0)
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1.0)
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 1.0)
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 1.0)
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 1.0)
}

func (b *cybrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return cybrVecAdd(center, cybrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	// +Z
	b.AddQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 1.0)
	// -Z
	b.AddQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 1.0)
	// +X
	b.AddQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 1.0)
	// -X
	b.AddQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 1.0)
	// +Y
	b.AddQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 1.0)
	// -Y
	b.AddQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 1.0)
}

func (b *cybrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	b.AddCylinderBetween([3]float64{cx, y0, cz}, [3]float64{cx, y0 + height, cz}, rBot, rTop, segs, capBot, capTop)
}

func (b *cybrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 6
	}
	axis := cybrVecSub(c, a)
	length := cybrVecLen(axis)
	if length < 1e-6 || (rBot <= 0 && rTop <= 0) {
		return
	}
	u := cybrVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(cybrVecDot(u, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	t1 := cybrVecNorm(cybrVecCross(ref, u))
	t2 := cybrVecCross(u, t1)

	slope := (rBot - rTop) / length
	ringPt := func(orig [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return cybrVecAdd(orig, cybrVecAdd(cybrVecScale(t1, r*ca), cybrVecScale(t2, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := cybrVecAdd(cybrVecScale(t1, ca), cybrVecScale(t2, sa))
		return cybrVecNorm(cybrVecAdd(radial, cybrVecScale(u, slope)))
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
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, cybrToVec3(p00), cybrToVec3(p10), cybrToVec3(p11), cybrToVec3(p01))
			b.Nrm = append(b.Nrm, cybrToVec3(n0), cybrToVec3(n1), cybrToVec3(n1), cybrToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
	}
}

func (b *cybrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return cybrVecNorm([3]float64{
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
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, cybrToVec3(p00), cybrToVec3(p01), cybrToVec3(p11), cybrToVec3(p10))
				b.Nrm = append(b.Nrm,
					cybrToVec3(nrm(phi0, th0)),
					cybrToVec3(nrm(phi0, th1)),
					cybrToVec3(nrm(phi1, th1)),
					cybrToVec3(nrm(phi1, th0)),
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

func (b *cybrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := cybrVecAdd(center, cybrRotEuler(lp, rx, ry, rz))
		n := cybrVecNorm(cybrRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, cybrToVec3(p00), cybrToVec3(p01), cybrToVec3(p11), cybrToVec3(p10))
			b.Nrm = append(b.Nrm, cybrToVec3(n00), cybrToVec3(n01), cybrToVec3(n11), cybrToVec3(n10))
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

func (b *cybrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := cybrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = cybrToVec3(n)
		}
	}
}

func (b *cybrMeshBuilder) InternalAppendFrom(src *cybrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := cybrVecAdd(offset, cybrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := cybrVecNorm(cybrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, cybrToVec3(pr))
		b.Nrm = append(b.Nrm, cybrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func cybrAppendSet(dst, src *cybrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func cybrSetBoundsY(bs *cybrBuilderSet) (float64, float64) {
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

// cybrAddRamenBowl places a detailed ceramic ramen bowl with broth rim and resting chopsticks.
func cybrAddRamenBowl(bs *cybrBuilderSet, cx, y0, cz, scale, yaw float64) {
	// Foot ring + flared ceramic bowl body.
	bs.ceramic.AddCylinder(cx, y0, cz, 0.048*scale, 0.056*scale, 0.016*scale, 12, true, false)
	bs.ceramic.AddCylinder(cx, y0+0.016*scale, cz, 0.056*scale, 0.105*scale, 0.072*scale, 14, false, true)
	// Warm glowing broth surface disc inside rim.
	bs.neonWarm.AddCylinder(cx, y0+0.078*scale, cz, 0.088*scale, 0.088*scale, 0.008*scale, 12, false, true)
	// Pair of resting chopsticks across the rim.
	for _, off := range []float64{-0.014 * scale, 0.014 * scale} {
		dir := cybrRotEuler([3]float64{0.13 * scale, 0, off}, 0, yaw, 0)
		p0 := [3]float64{cx - dir[0], y0 + 0.094*scale, cz - dir[2]}
		p1 := [3]float64{cx + dir[0], y0 + 0.094*scale, cz + dir[2]}
		bs.chrome.AddCylinderBetween(p0, p1, 0.004*scale, 0.0025*scale, 6, true, true)
	}
}

// BuildCyberbar generates a deterministic procedural cyberpunk noodle stall,
// neon-synth bar, or rain-alley kiosk prop asset aligned flush to y = 0 with
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildCyberbar(opts CyberbarOptions) (*scenemodel.Built, CyberbarReport, error) {
	norm, err := cybrResolveOptions(opts)
	if err != nil {
		return nil, CyberbarReport{}, err
	}

	rng := cybrNewRNG(norm.seed)
	var bs cybrBuilderSet

	switch norm.preset {
	case CyberbarTypeNoodleKiosk:
		cybrBuildNoodleKiosk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeSynthBarCounter:
		cybrBuildSynthBarCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeNeonSignRig:
		cybrBuildNeonSignRig(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeHoloVending:
		cybrBuildHoloVending(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeChromeBarstool:
		cybrBuildChromeBarstool(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeSteamVentUnit:
		cybrBuildSteamVentUnit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeAlleyBooth:
		cybrBuildAlleyBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberbarTypeCyberAlleyBar:
		cybrBuildCyberAlleyBar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := cybrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type cybrSlot struct {
		name         string
		builder      *cybrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []cybrSlot{
		{
			name:      "gunmetal_frame",
			builder:   &bs.gunmetal,
			color:     math3d.Vec4{X: pal.gunmetalRGB[0], Y: pal.gunmetalRGB[1], Z: pal.gunmetalRGB[2], W: 1.0},
			roughness: pal.gunmetalRough,
			metallic:  pal.gunmetalMetal,
		},
		{
			name:      "brushed_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.92,
		},
		{
			name:      "chrome_trim",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.98,
		},
		{
			name:      "wet_asphalt",
			builder:   &bs.asphalt,
			color:     math3d.Vec4{X: pal.asphaltRGB[0], Y: pal.asphaltRGB[1], Z: pal.asphaltRGB[2], W: 1.0},
			roughness: pal.asphaltRough,
			metallic:  0.04,
		},
		{
			name:      "vinyl_upholstery",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.02,
		},
		{
			name:      "ceramic_ware",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
		},
		{
			name:         "frosted_acrylic",
			builder:      &bs.acrylic,
			color:        math3d.Vec4{X: pal.acrylicRGB[0], Y: pal.acrylicRGB[1], Z: pal.acrylicRGB[2], W: 0.44},
			roughness:    0.24,
			metallic:     0.06,
			transmission: 0.58,
			ior:          1.49,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dark_cable",
			builder:   &bs.cable,
			color:     math3d.Vec4{X: pal.cableRGB[0], Y: pal.cableRGB[1], Z: pal.cableRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.05,
		},
		{
			name:      "neon_primary",
			builder:   &bs.neonPrimary,
			color:     math3d.Vec4{X: pal.neonPrimaryRGB[0], Y: pal.neonPrimaryRGB[1], Z: pal.neonPrimaryRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonPrimaryRGB[0] * pal.neonPrimaryGain,
				Y: pal.neonPrimaryRGB[1] * pal.neonPrimaryGain,
				Z: pal.neonPrimaryRGB[2] * pal.neonPrimaryGain,
			},
		},
		{
			name:      "neon_secondary",
			builder:   &bs.neonSecond,
			color:     math3d.Vec4{X: pal.neonSecondRGB[0], Y: pal.neonSecondRGB[1], Z: pal.neonSecondRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonSecondRGB[0] * pal.neonSecondGain,
				Y: pal.neonSecondRGB[1] * pal.neonSecondGain,
				Z: pal.neonSecondRGB[2] * pal.neonSecondGain,
			},
		},
		{
			name:      "neon_warm",
			builder:   &bs.neonWarm,
			color:     math3d.Vec4{X: pal.neonWarmRGB[0], Y: pal.neonWarmRGB[1], Z: pal.neonWarmRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonWarmRGB[0] * pal.neonWarmGain,
				Y: pal.neonWarmRGB[1] * pal.neonWarmGain,
				Z: pal.neonWarmRGB[2] * pal.neonWarmGain,
			},
		},
		{
			name:        "holo_menu",
			builder:     &bs.holo,
			color:       math3d.Vec4{X: pal.holoRGB[0], Y: pal.holoRGB[1], Z: pal.holoRGB[2], W: 0.76},
			roughness:   0.08,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			emissive: math3d.Vec3{
				X: pal.holoRGB[0] * pal.holoGain,
				Y: pal.holoRGB[1] * pal.holoGain,
				Z: pal.holoRGB[2] * pal.holoGain,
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CyberbarReport{}, fmt.Errorf("scene: cyberbar %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, CyberbarReport{}, fmt.Errorf("scene: cyberbar %q produced no geometry", norm.preset)
	}

	nodeName := "cyberbar_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CyberbarReport{}, err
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

	report := CyberbarReport{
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
// 1. noodle-kiosk: cyberpunk street ramen stall with brushed stainless serving
//    counter, noodle boiler vats, sloped frosted acrylic awning, glowing neon
//    trim, hanging lanterns, holo-menu board, and ceramic ramen bowls
// -----------------------------------------------------------------------------

func cybrBuildNoodleKiosk(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.14
	counterH := 1.04
	roofY := h - 0.34

	// Rain-slick asphalt/concrete curb plinth with front drain grates.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	for i := range 3 {
		gx := -hw*0.6 + float64(i)*hw*0.6
		bs.gunmetal.AddBox(gx-0.22, plinthH, hd-0.26, gx+0.22, plinthH+0.015, hd-0.08)
	}

	// Four heavy gunmetal corner columns and overhead perimeter roof frame.
	colW := 0.12
	backZ := -hd + 0.18
	frontZ := hd - 0.56
	for _, cx := range []float64{-hw + 0.18, hw - 0.18} {
		for _, cz := range []float64{backZ, frontZ} {
			bs.gunmetal.AddBox(cx-colW*0.5, plinthH, cz-colW*0.5, cx+colW*0.5, roofY, cz+colW*0.5)
		}
	}
	// Rear service wall with horizontal corrugated steel slats and utility conduit.
	bs.gunmetal.AddBox(-hw+0.12, plinthH, backZ-0.08, hw-0.12, roofY, backZ+0.04)
	for i := range 10 {
		sy := plinthH + 0.24 + float64(i)*(roofY-plinthH-0.38)/10.0
		bs.steel.AddBox(-hw+0.24, sy, backZ+0.04, hw-0.24, sy+0.04, backZ+0.075)
	}
	// Side half-walls enclosing the kitchen bay.
	bs.gunmetal.AddBox(-hw+0.12, plinthH, backZ, -hw+0.24, counterH, frontZ)
	bs.gunmetal.AddBox(hw-0.24, plinthH, backZ, hw-0.12, counterH, frontZ)

	// Brushed stainless serving counter body with kick-plate, chrome footrail, and under-glow.
	bs.gunmetal.AddBox(-hw+0.18, plinthH, frontZ-0.54, hw-0.18, counterH-0.06, frontZ+0.04)
	bs.cable.AddBox(-hw+0.22, plinthH, frontZ+0.04, hw-0.22, plinthH+0.12, frontZ+0.08)
	bs.steel.AddBox(-hw+0.10, counterH-0.06, frontZ-0.58, hw-0.10, counterH, frontZ+0.28)
	// Chrome front footrail on standoffs.
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.22, plinthH + 0.22, frontZ + 0.24}, [3]float64{hw - 0.22, plinthH + 0.22, frontZ + 0.24}, 0.022, 0.022, 10, true, true)
	for i := range 4 {
		bx := -hw + 0.34 + float64(i)*(w-0.68)/3.0
		bs.chrome.AddCylinderBetween([3]float64{bx, plinthH + 0.22, frontZ + 0.04}, [3]float64{bx, plinthH + 0.22, frontZ + 0.24}, 0.016, 0.016, 8, true, true)
	}
	// Warm under-counter neon strip lighting the front fascia.
	bs.neonWarm.AddBox(-hw+0.26, counterH-0.10, frontZ+0.04, hw-0.26, counterH-0.065, frontZ+0.085)

	// Interior cooking station: recessed stainless noodle boiler vats + exhaust range hood.
	vatY := counterH + 0.01
	bs.steel.AddBox(-hw+0.44, plinthH, backZ+0.12, hw-0.44, counterH-0.04, backZ+0.78)
	for i := range 3 {
		vx := -0.78 + float64(i)*0.78
		bs.chrome.AddCylinder(vx, vatY-0.04, backZ+0.44, 0.22, 0.24, 0.14, 14, false, true)
		bs.neonWarm.AddCylinder(vx, vatY+0.08, backZ+0.44, 0.19, 0.19, 0.02, 12, false, true)
	}
	// Stainless steel fume exhaust hood above boilers with chimney riser.
	bs.steel.AddBox(-hw+0.36, roofY-0.56, backZ+0.08, hw-0.36, roofY-0.16, backZ+0.88)
	bs.steel.AddBox(-0.34, roofY-0.16, backZ+0.24, 0.34, h+0.02, backZ+0.68)

	// Rear ceramic bowl shelf with stacked bowls and condiment jars.
	shelfY := counterH + 0.54
	bs.steel.AddBox(-hw+0.36, shelfY, backZ+0.08, hw-0.36, shelfY+0.035, backZ+0.36)
	for i := range 5 {
		bx := -hw + 0.62 + float64(i)*(w-1.24)/4.0
		bs.ceramic.AddCylinder(bx, shelfY+0.035, backZ+0.22, 0.065, 0.09, 0.10, 10, true, true)
		bs.ceramic.AddCylinder(bx, shelfY+0.135, backZ+0.22, 0.065, 0.09, 0.08, 10, true, true)
	}

	// Ramen bowls served on the counter with slight seeded variation.
	bowlCount := 3
	for i := range bowlCount {
		bx := -0.95 + float64(i)*0.95 + rng.RangeF(-0.08, 0.08)
		bz := frontZ + 0.02 + rng.RangeF(-0.05, 0.05)
		cybrAddRamenBowl(bs, bx, counterH, bz, 1.0, rng.RangeF(-0.6, 0.6))
	}

	// Roof fascia box + sloped frosted acrylic rain awning on angled gunmetal struts.
	bs.gunmetal.AddBox(-hw+0.08, roofY, backZ-0.12, hw-0.08, roofY+0.32, frontZ+0.14)
	bs.acrylic.AddOrientedBox([3]float64{0, roofY + 0.06, frontZ + 0.42}, [3]float64{w - 0.16, 0.05, 0.88}, 0.24, 0, 0)
	for i := range 5 {
		rx := -hw + 0.24 + float64(i)*(w-0.48)/4.0
		bs.gunmetal.AddOrientedBox([3]float64{rx, roofY + 0.02, frontZ + 0.42}, [3]float64{0.045, 0.055, 0.90}, 0.24, 0, 0)
	}

	// Dual glowing neon edge tubes along the roof marquee and awning lip.
	bs.neonPrimary.AddCylinderBetween([3]float64{-hw + 0.16, roofY + 0.26, frontZ + 0.18}, [3]float64{hw - 0.16, roofY + 0.26, frontZ + 0.18}, 0.022, 0.022, 8, true, true)
	bs.neonSecond.AddCylinderBetween([3]float64{-hw + 0.16, roofY + 0.14, frontZ + 0.18}, [3]float64{hw - 0.16, roofY + 0.14, frontZ + 0.18}, 0.020, 0.020, 8, true, true)
	bs.neonPrimary.AddCylinderBetween([3]float64{-hw + 0.12, roofY - 0.06, frontZ + 0.84}, [3]float64{hw - 0.12, roofY - 0.06, frontZ + 0.84}, 0.018, 0.018, 8, true, true)

	// Hanging warm chochin-style lanterns beneath the awning eaves.
	for i := range 4 {
		lx := -hw + 0.54 + float64(i)*(w-1.08)/3.0
		ly := roofY - 0.30 + rng.RangeF(-0.03, 0.03)
		lz := frontZ + 0.44
		bs.cable.AddCylinderBetween([3]float64{lx, roofY - 0.02, lz}, [3]float64{lx, ly + 0.14, lz}, 0.008, 0.008, 6, true, true)
		bs.gunmetal.AddCylinder(lx, ly+0.12, lz, 0.055, 0.055, 0.025, 10, true, true)
		bs.neonWarm.AddSphere([3]float64{lx, ly, lz}, 0.10, 0.13, 0.10, 8, 12)
		bs.gunmetal.AddCylinder(lx, ly-0.145, lz, 0.05, 0.05, 0.025, 10, true, true)
	}

	// Overhead projecting holographic noodle menu board on chrome brackets.
	bs.holo.AddBox(-0.82, roofY+0.36, frontZ+0.10, 0.82, roofY+0.88, frontZ+0.15)
	bs.chrome.AddCylinderBetween([3]float64{-0.64, roofY + 0.30, frontZ + 0.12}, [3]float64{-0.64, roofY + 0.38, frontZ + 0.12}, 0.02, 0.02, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0.64, roofY + 0.30, frontZ + 0.12}, [3]float64{0.64, roofY + 0.38, frontZ + 0.12}, 0.02, 0.02, 8, true, true)

	// Side-mounted power junction box and coiled gas/power cables.
	bs.gunmetal.AddBox(hw-0.12, plinthH+0.42, backZ+0.20, hw+0.06, plinthH+0.92, backZ+0.56)
	bs.cable.AddCylinderBetween([3]float64{hw - 0.02, plinthH + 0.42, backZ + 0.34}, [3]float64{hw - 0.02, plinthH, backZ + 0.34}, 0.022, 0.022, 8, true, true)
	bs.cable.AddCylinderBetween([3]float64{hw - 0.02, plinthH + 0.92, backZ + 0.42}, [3]float64{hw - 0.02, roofY, backZ + 0.42}, 0.020, 0.020, 8, true, true)
}

// -----------------------------------------------------------------------------
// 2. synth-bar-counter: multi-tiered neon-synth bar with chrome tap tower,
//    glowing bottle-display niches, suspended overhead holo-menu gantry,
//    stainless bartop, and glassware
// -----------------------------------------------------------------------------

func cybrBuildSynthBarCounter(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.10
	barH := 1.08
	gantryY := h - 0.32

	// Wet dark floor strip base.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, plinthH, hd)

	// Main sculpted gunmetal bar cabinet with recessed kick-plate and front ribbed panels.
	frontZ := hd - 0.34
	backZ := -hd + 0.24
	bs.cable.AddBox(-hw+0.14, plinthH, frontZ-0.14, hw-0.14, plinthH+0.12, frontZ-0.02)
	bs.gunmetal.AddBox(-hw+0.10, plinthH+0.12, backZ+0.42, hw-0.10, barH-0.07, frontZ)

	// Front vertical chrome ribs and glowing horizontal synth-neon channels.
	ribs := 7
	for i := range ribs {
		rx := -hw + 0.26 + float64(i)*(w-0.52)/float64(ribs-1)
		bs.chrome.AddBox(rx-0.025, plinthH+0.16, frontZ, rx+0.025, barH-0.10, frontZ+0.045)
	}
	bs.neonPrimary.AddBox(-hw+0.18, plinthH+0.14, frontZ-0.01, hw-0.18, plinthH+0.18, frontZ+0.03)
	bs.neonSecond.AddBox(-hw+0.18, barH-0.16, frontZ-0.01, hw-0.18, barH-0.11, frontZ+0.03)

	// Overhanging brushed stainless steel bartop with chrome bullnose edge.
	bs.steel.AddBox(-hw+0.04, barH-0.07, backZ+0.36, hw-0.04, barH, frontZ+0.24)
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.06, barH - 0.035, frontZ + 0.24}, [3]float64{hw - 0.06, barH - 0.035, frontZ + 0.24}, 0.032, 0.032, 10, true, true)
	// Lower chrome footrail along customer front.
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.16, plinthH + 0.20, frontZ + 0.22}, [3]float64{hw - 0.16, plinthH + 0.20, frontZ + 0.22}, 0.022, 0.022, 10, true, true)
	for i := range 4 {
		bx := -hw + 0.30 + float64(i)*(w-0.60)/3.0
		bs.chrome.AddCylinderBetween([3]float64{bx, plinthH + 0.20, frontZ}, [3]float64{bx, plinthH + 0.20, frontZ + 0.22}, 0.016, 0.016, 8, true, true)
	}

	// Central chrome synth-tap tower with 4 angled tap handles and stainless drip tray.
	bs.steel.AddBox(-0.34, barH, frontZ-0.18, 0.34, barH+0.025, frontZ+0.08)
	bs.chrome.AddCylinder(0, barH+0.02, frontZ-0.22, 0.055, 0.048, 0.38, 12, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-0.28, barH + 0.38, frontZ - 0.22}, [3]float64{0.28, barH + 0.38, frontZ - 0.22}, 0.038, 0.038, 10, true, true)
	for i := range 4 {
		tx := -0.21 + float64(i)*0.14
		bs.chrome.AddCylinderBetween([3]float64{tx, barH + 0.38, frontZ - 0.18}, [3]float64{tx, barH + 0.34, frontZ - 0.10}, 0.014, 0.012, 8, true, true)
		bs.neonPrimary.AddCylinderBetween([3]float64{tx, barH + 0.40, frontZ - 0.16}, [3]float64{tx, barH + 0.54, frontZ - 0.12}, 0.012, 0.018, 8, true, true)
	}

	// Bartop props: POS holographic order pad, cocktail shakers, ceramic sake cups.
	bs.gunmetal.AddBox(-hw+0.44, barH, frontZ-0.24, -hw+0.78, barH+0.05, frontZ-0.02)
	bs.holo.AddOrientedBox([3]float64{-hw + 0.61, barH + 0.18, frontZ - 0.14}, [3]float64{0.30, 0.20, 0.02}, -0.35, 0, 0)
	for i := range 3 {
		cx := 0.72 + float64(i)*0.34 + rng.RangeF(-0.04, 0.04)
		bs.ceramic.AddCylinder(cx, barH, frontZ+0.02+rng.RangeF(-0.04, 0.04), 0.034, 0.042, 0.085, 10, true, true)
	}
	bs.chrome.AddCylinder(hw-0.54, barH, frontZ-0.14, 0.042, 0.032, 0.22, 10, true, true)

	// Rear backlit bottle-display riser along backZ.
	bs.gunmetal.AddBox(-hw+0.24, plinthH, backZ-0.08, hw-0.24, barH+0.54, backZ+0.22)
	for tier := range 2 {
		ty := barH + 0.08 + float64(tier)*0.24
		bs.acrylic.AddBox(-hw+0.32, ty, backZ+0.02, hw-0.32, ty+0.03, backZ+0.20)
		bs.neonWarm.AddBox(-hw+0.34, ty-0.015, backZ+0.02, hw-0.34, ty, backZ+0.08)
		bottles := 8
		for i := range bottles {
			bx := -hw + 0.46 + float64(i)*(w-0.92)/float64(bottles-1)
			bh := 0.16 + rng.RangeF(0, 0.06)
			if i%3 == 0 {
				bs.neonPrimary.AddCylinder(bx, ty+0.03, backZ+0.11, 0.028, 0.022, bh, 8, true, true)
			} else if i%3 == 1 {
				bs.neonSecond.AddCylinder(bx, ty+0.03, backZ+0.11, 0.026, 0.020, bh, 8, true, true)
			} else {
				bs.ceramic.AddCylinder(bx, ty+0.03, backZ+0.11, 0.030, 0.022, bh, 8, true, true)
			}
		}
	}

	// Twin side stanchions supporting overhead suspended gantry + holo drink menus.
	for _, sx := range []float64{-hw + 0.18, hw - 0.18} {
		bs.gunmetal.AddBox(sx-0.06, barH, frontZ-0.12, sx+0.06, gantryY+0.24, frontZ)
		bs.chrome.AddCylinderBetween([3]float64{sx, gantryY, frontZ - 0.06}, [3]float64{sx, gantryY, backZ + 0.08}, 0.024, 0.024, 8, true, true)
	}
	bs.gunmetal.AddBox(-hw+0.12, gantryY, frontZ-0.28, hw-0.12, gantryY+0.18, frontZ+0.12)
	bs.neonPrimary.AddBox(-hw+0.22, gantryY-0.02, frontZ-0.18, hw-0.22, gantryY, frontZ-0.06)
	// Twin angled holographic drink-menu screens mounted on the overhead gantry.
	bs.holo.AddOrientedBox([3]float64{-0.92, gantryY + 0.08, frontZ + 0.18}, [3]float64{1.28, 0.42, 0.025}, 0.14, 0, 0)
	bs.holo.AddOrientedBox([3]float64{0.92, gantryY + 0.08, frontZ + 0.18}, [3]float64{1.28, 0.42, 0.025}, 0.14, 0, 0)
}

// -----------------------------------------------------------------------------
// 3. neon-sign-rig: towering rain-alley lattice truss mast with layered
//    vertical & horizontal neon tubes, frosted acrylic lightbox, and holo banner
// -----------------------------------------------------------------------------

func cybrBuildNeonSignRig(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.24

	// Bolted wet-concrete curb base and heavy gunmetal pedestal flange.
	bs.asphalt.AddBox(-0.48, 0, -hd, 0.48, baseH, hd)
	bs.gunmetal.AddBox(-0.34, baseH, -0.32, 0.34, baseH+0.14, 0.32)
	for _, bx := range []float64{-0.26, 0.26} {
		for _, bz := range []float64{-0.24, 0.24} {
			bs.chrome.AddCylinder(bx, baseH+0.14, bz, 0.024, 0.024, 0.04, 8, true, true)
		}
	}

	// 4-chord vertical lattice truss mast rising to h - 0.14.
	mastX := -0.18
	mastTop := h - 0.14
	chordOff := 0.14
	for _, dx := range []float64{-chordOff, chordOff} {
		for _, dz := range []float64{-chordOff, chordOff} {
			bs.gunmetal.AddCylinderBetween(
				[3]float64{mastX + dx, baseH + 0.14, dz},
				[3]float64{mastX + dx, mastTop, dz},
				0.024, 0.020, 8, true, true,
			)
		}
	}
	// Horizontal and diagonal lattice cross-bracing.
	bays := 7
	bayH := (mastTop - baseH - 0.20) / float64(bays)
	for i := range bays {
		y0 := baseH + 0.18 + float64(i)*bayH
		y1 := y0 + bayH
		bs.gunmetal.AddCylinderBetween([3]float64{mastX - chordOff, y0, chordOff}, [3]float64{mastX + chordOff, y1, chordOff}, 0.012, 0.012, 6, true, true)
		bs.gunmetal.AddCylinderBetween([3]float64{mastX + chordOff, y0, -chordOff}, [3]float64{mastX - chordOff, y1, -chordOff}, 0.012, 0.012, 6, true, true)
		bs.gunmetal.AddBox(mastX-chordOff, y1-0.015, -chordOff, mastX+chordOff, y1+0.015, chordOff)
	}

	// Side electrical transformer box and vertical conduit cable bundle.
	bs.gunmetal.AddBox(mastX-0.36, baseH+0.34, -0.14, mastX-0.14, baseH+0.96, 0.14)
	bs.cable.AddCylinderBetween([3]float64{mastX - 0.24, baseH + 0.96, 0}, [3]float64{mastX - 0.24, mastTop - 0.30, 0}, 0.024, 0.024, 8, true, true)

	// Primary tall vertical neon blade signboard cantilevered to +X.
	signX0 := mastX + 0.24
	signX1 := hw - 0.08
	signY0 := baseH + 0.96
	signY1 := mastTop - 0.22
	// Mounting brackets.
	for _, by := range []float64{signY0 + 0.24, 0.5 * (signY0 + signY1), signY1 - 0.24} {
		bs.chrome.AddBox(mastX+chordOff, by-0.03, -0.05, signX0+0.06, by+0.03, 0.05)
	}
	// Signboard gunmetal chassis + frosted acrylic diffuser faces.
	bs.gunmetal.AddBox(signX0, signY0, -0.10, signX1, signY1, 0.10)
	bs.acrylic.AddBox(signX0+0.06, signY0+0.06, 0.10, signX1-0.06, signY1-0.06, 0.13)
	bs.acrylic.AddBox(signX0+0.06, signY0+0.06, -0.13, signX1-0.06, signY1-0.06, -0.10)

	// Glowing perimeter neon tubes on both faces + stylized vertical glyph bars.
	for _, zFace := range []float64{0.15, -0.15} {
		bs.neonPrimary.AddCylinderBetween([3]float64{signX0 + 0.05, signY0 + 0.05, zFace}, [3]float64{signX0 + 0.05, signY1 - 0.05, zFace}, 0.018, 0.018, 8, true, true)
		bs.neonPrimary.AddCylinderBetween([3]float64{signX1 - 0.05, signY0 + 0.05, zFace}, [3]float64{signX1 - 0.05, signY1 - 0.05, zFace}, 0.018, 0.018, 8, true, true)
		bs.neonPrimary.AddCylinderBetween([3]float64{signX0 + 0.05, signY1 - 0.05, zFace}, [3]float64{signX1 - 0.05, signY1 - 0.05, zFace}, 0.018, 0.018, 8, true, true)
		bs.neonPrimary.AddCylinderBetween([3]float64{signX0 + 0.05, signY0 + 0.05, zFace}, [3]float64{signX1 - 0.05, signY0 + 0.05, zFace}, 0.018, 0.018, 8, true, true)

		glyphs := 5
		midX := 0.5 * (signX0 + signX1)
		gSpan := (signY1 - signY0 - 0.36) / float64(glyphs)
		for g := range glyphs {
			gy := signY0 + 0.24 + float64(g)*gSpan
			wFrac := 0.24 + rng.RangeF(0.02, 0.12)
			bs.neonSecond.AddBox(midX-wFrac, gy, zFace-0.015, midX+wFrac, gy+0.045, zFace+0.015)
			bs.neonSecond.AddBox(midX-0.025, gy-0.06, zFace-0.015, midX+0.025, gy+0.12, zFace+0.015)
		}
	}

	// Upper horizontal holographic banner projecting to -X.
	holoX0 := -hw + 0.06
	holoX1 := mastX - 0.20
	holoY0 := mastTop - 0.96
	holoY1 := mastTop - 0.32
	bs.chrome.AddBox(holoX1-0.04, holoY0+0.10, -0.04, mastX-chordOff, holoY0+0.16, 0.04)
	bs.chrome.AddBox(holoX1-0.04, holoY1-0.16, -0.04, mastX-chordOff, holoY1-0.10, 0.04)
	bs.holo.AddBox(holoX0, holoY0, -0.025, holoX1, holoY1, 0.025)
	bs.neonWarm.AddCylinderBetween([3]float64{holoX0, holoY1 + 0.04, 0}, [3]float64{holoX1, holoY1 + 0.04, 0}, 0.018, 0.018, 8, true, true)

	// Mast crown warning beacon & lightning rod.
	bs.steel.AddBox(mastX-0.16, mastTop, -0.16, mastX+0.16, mastTop+0.06, 0.16)
	bs.neonWarm.AddSphere([3]float64{mastX, mastTop + 0.12, 0}, 0.06, 0.07, 0.06, 6, 10)
}

// -----------------------------------------------------------------------------
// 4. holo-vending: armored cyberpunk drink & instant-ramen vending machine with
//    backlit product shelves, translucent acrylic display window, holo-touchpad,
//    neon crown marquee, and stainless pickup chute
// -----------------------------------------------------------------------------

func cybrBuildHoloVending(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.08
	footH := 0.06

	// Concrete curb pad + 4 heavy leveling feet.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, padH, hd)
	for _, fx := range []float64{-hw + 0.16, hw - 0.16} {
		for _, fz := range []float64{-hd + 0.16, hd - 0.16} {
			bs.chrome.AddCylinder(fx, padH, fz, 0.045, 0.038, footH, 8, true, true)
		}
	}

	// Main armored gunmetal cabinet shell.
	cabY0 := padH + footH
	cabY1 := h - 0.24
	cabX0, cabX1 := -hw+0.06, hw-0.06
	cabZ0, cabZ1 := -hd+0.08, hd-0.10
	// Rear, side, top, and bottom chassis walls leaving front display bay recessed.
	bs.gunmetal.AddBox(cabX0, cabY0, cabZ0, cabX1, cabY1, cabZ1-0.26)
	bs.gunmetal.AddBox(cabX0, cabY0, cabZ1-0.26, cabX0+0.10, cabY1, cabZ1)
	bs.gunmetal.AddBox(cabX1-0.44, cabY0, cabZ1-0.26, cabX1, cabY1, cabZ1)
	bs.gunmetal.AddBox(cabX0, cabY0, cabZ1-0.26, cabX1, cabY0+0.48, cabZ1)
	bs.gunmetal.AddBox(cabX0, cabY1-0.12, cabZ1-0.26, cabX1, cabY1, cabZ1)

	// Brushed stainless steel corner armor strips.
	bs.steel.AddBox(cabX0-0.02, cabY0+0.04, cabZ1-0.06, cabX0+0.04, cabY1-0.04, cabZ1+0.02)
	bs.steel.AddBox(cabX1-0.04, cabY0+0.04, cabZ1-0.06, cabX1+0.02, cabY1-0.04, cabZ1+0.02)

	// Backlit product display bay (4 shelves of glowing synth-cans & ramen cups).
	bayX0, bayX1 := cabX0+0.12, cabX1-0.46
	bayY0, bayY1 := cabY0+0.52, cabY1-0.16
	shelves := 4
	shelfStep := (bayY1 - bayY0) / float64(shelves)
	for s := range shelves {
		sy := bayY0 + float64(s)*shelfStep
		bs.steel.AddBox(bayX0, sy, cabZ1-0.25, bayX1, sy+0.025, cabZ1-0.06)
		bs.neonWarm.AddBox(bayX0+0.02, sy+shelfStep-0.04, cabZ1-0.24, bayX1-0.02, sy+shelfStep-0.02, cabZ1-0.21)
		items := 5
		for k := range items {
			ix := bayX0 + 0.08 + float64(k)*(bayX1-bayX0-0.16)/float64(items-1)
			r := 0.032 + rng.RangeF(-0.003, 0.004)
			ih := 0.11 + rng.RangeF(0, 0.04)
			switch (s + k) % 3 {
			case 0:
				bs.neonPrimary.AddCylinder(ix, sy+0.025, cabZ1-0.15, r, r, ih, 8, true, true)
			case 1:
				bs.ceramic.AddCylinder(ix, sy+0.025, cabZ1-0.15, r*0.85, r*1.15, ih, 8, true, true)
			default:
				bs.chrome.AddCylinder(ix, sy+0.025, cabZ1-0.15, r, r, ih, 8, true, true)
			}
		}
	}
	// Translucent frosted acrylic window over display bay.
	bs.acrylic.AddBox(bayX0-0.01, bayY0, cabZ1-0.04, bayX1+0.01, bayY1, cabZ1-0.01)

	// Right-side interface panel: holographic touchpad, chip reader, keypad, and status bar.
	panX0, panX1 := cabX1-0.40, cabX1-0.06
	bs.holo.AddBox(panX0, cabY0+1.16, cabZ1, panX1, cabY0+1.62, cabZ1+0.028)
	bs.chrome.AddBox(panX0+0.02, cabY0+0.98, cabZ1, panX1-0.02, cabY0+1.10, cabZ1+0.035)
	bs.neonSecond.AddBox(panX0+0.05, cabY0+1.02, cabZ1+0.03, panX1-0.05, cabY0+1.06, cabZ1+0.045)
	bs.steel.AddBox(panX0+0.04, cabY0+0.68, cabZ1, panX1-0.04, cabY0+0.92, cabZ1+0.025)

	// Bottom stainless pickup chute with recessed flap.
	bs.steel.AddBox(bayX0+0.04, cabY0+0.10, cabZ1-0.10, bayX1-0.04, cabY0+0.38, cabZ1+0.02)
	bs.cable.AddBox(bayX0+0.08, cabY0+0.14, cabZ1-0.08, bayX1-0.08, cabY0+0.34, cabZ1+0.03)

	// Top illuminated neon marquee crown.
	bs.gunmetal.AddBox(cabX0, cabY1, cabZ0+0.04, cabX1, h, cabZ1)
	bs.neonPrimary.AddBox(cabX0+0.08, cabY1+0.05, cabZ1-0.01, cabX1-0.08, h-0.05, cabZ1+0.035)
	bs.neonSecond.AddCylinderBetween([3]float64{cabX0 + 0.04, h - 0.02, cabZ1 + 0.04}, [3]float64{cabX1 - 0.04, h - 0.02, cabZ1 + 0.04}, 0.016, 0.016, 8, true, true)
	// Rear power cable & cooling louvers.
	bs.cable.AddCylinderBetween([3]float64{0, cabY0 + 0.24, cabZ0}, [3]float64{0, padH, cabZ0 - 0.04}, 0.022, 0.022, 8, true, true)
}

// -----------------------------------------------------------------------------
// 5. chrome-barstool: hydraulic mirror-chrome cyber-diner stool with weighted
//    floor base, radial footrest ring, ribbed vinyl cushion, low backrest, and
//    under-seat neon accent ring
// -----------------------------------------------------------------------------

func cybrBuildChromeBarstool(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	baseR := min(w, d) * 0.42
	seatY := h * 0.78
	seatR := min(w, d) * 0.34

	// Anti-slip dark rubber floor ring + weighted flared chrome base.
	bs.cable.AddCylinder(0, 0, 0, baseR, baseR*0.98, 0.018, 20, true, true)
	bs.chrome.AddCylinder(0, 0.018, 0, baseR*0.96, baseR*0.36, 0.065, 20, false, true)

	// Hydraulic chrome pedestal column with lower sleeve & height-adjust lever.
	bs.chrome.AddCylinder(0, 0.08, 0, 0.038, 0.038, seatY*0.56, 14, false, true)
	bs.steel.AddCylinder(0, seatY*0.52, 0, 0.026, 0.026, seatY*0.44, 14, false, true)
	// Height-adjust handle under seat.
	bs.chrome.AddCylinderBetween([3]float64{0, seatY - 0.09, 0}, [3]float64{seatR * 0.72, seatY - 0.11, 0}, 0.008, 0.008, 6, true, true)
	bs.cable.AddBox(seatR*0.64, seatY-0.125, -0.022, seatR*0.80, seatY-0.095, 0.022)

	// Circular chrome footrest ring with 4 radial spokes.
	footY := seatY * 0.36
	footR := baseR * 0.84
	bs.chrome.AddTorus([3]float64{0, footY, 0}, footR, 0.014, 24, 8, 0, 0, 0)
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bs.chrome.AddCylinderBetween(
			[3]float64{0, footY, 0},
			[3]float64{math.Cos(ang) * footR, footY, math.Sin(ang) * footR},
			0.012, 0.012, 8, true, true,
		)
	}

	// Swivel spider plate + glowing under-seat neon accent ring.
	bs.gunmetal.AddCylinder(0, seatY-0.06, 0, seatR*0.76, seatR*0.86, 0.04, 16, true, true)
	bs.neonPrimary.AddTorus([3]float64{0, seatY - 0.022, 0}, seatR*0.92, 0.012, 24, 6, 0, 0, 0)

	// Thick cushioned vinyl seat drum with chrome trim collar.
	bs.vinyl.AddCylinder(0, seatY-0.01, 0, seatR, seatR*0.98, 0.095, 20, true, true)
	bs.chrome.AddTorus([3]float64{0, seatY + 0.035, 0}, seatR*1.005, 0.010, 24, 6, 0, 0, 0)

	// Low curved wrap-around vinyl backrest supported by twin chrome struts.
	yawJitter := rng.RangeF(-0.08, 0.08)
	backY0 := seatY + 0.08
	backY1 := h
	for _, sx := range []float64{-seatR * 0.48, seatR * 0.48} {
		p0 := cybrRotEuler([3]float64{sx, seatY - 0.03, -seatR * 0.72}, 0, yawJitter, 0)
		p1 := cybrRotEuler([3]float64{sx, backY0 + 0.06, -seatR * 0.94}, 0, yawJitter, 0)
		bs.chrome.AddCylinderBetween(p0, p1, 0.014, 0.014, 8, true, true)
	}
	// Curved segmented backrest cushion.
	segs := 5
	for i := range segs {
		a := -0.78 + float64(i)*1.56/float64(segs-1) + yawJitter
		bx := math.Sin(a) * seatR * 0.92
		bz := -math.Cos(a) * seatR * 0.92
		bs.vinyl.AddOrientedBox([3]float64{bx, 0.5 * (backY0 + backY1), bz}, [3]float64{0.10, backY1 - backY0, 0.055}, 0, -a, 0)
	}
}

// -----------------------------------------------------------------------------
// 6. steam-vent-unit: industrial rain-alley exhaust & steam condenser unit with
//    twin turbine fan shrouds, stainless exhaust chimneys, pressure valves, and
//    illuminated load gauge panel
// -----------------------------------------------------------------------------

func cybrBuildSteamVentUnit(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.14
	skidH := 0.10

	// Wet concrete mounting plinth and twin gunmetal I-beam skids.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.gunmetal.AddBox(-hw+0.08, plinthH, -hd+0.12, hw-0.08, plinthH+skidH, -hd+0.28)
	bs.gunmetal.AddBox(-hw+0.08, plinthH, hd-0.28, hw-0.08, plinthH+skidH, hd-0.12)

	// Main brushed stainless steel blower cabinet with gunmetal corner frames.
	cabY0 := plinthH + skidH
	cabY1 := h * 0.64
	cabX0, cabX1 := -hw+0.10, hw-0.10
	cabZ0, cabZ1 := -hd+0.12, hd-0.14
	bs.steel.AddBox(cabX0, cabY0, cabZ0, cabX1, cabY1, cabZ1)
	// Heavy gunmetal vertical corner bumpers & top rim.
	for _, cx := range []float64{cabX0, cabX1} {
		for _, cz := range []float64{cabZ0, cabZ1} {
			bs.gunmetal.AddBox(cx-0.045, cabY0, cz-0.045, cx+0.045, cabY1+0.04, cz+0.045)
		}
	}
	bs.gunmetal.AddBox(cabX0-0.03, cabY1, cabZ0-0.03, cabX1+0.03, cabY1+0.07, cabZ1+0.03)

	// Twin front circular turbine fan shrouds with radial chrome blades.
	fanY := 0.5 * (cabY0 + cabY1)
	fanR := min((cabX1-cabX0)*0.22, (cabY1-cabY0)*0.38)
	for _, fx := range []float64{-hw * 0.38, hw * 0.38} {
		from := len(bs.gunmetal.Idx)
		bs.gunmetal.AddCylinderBetween([3]float64{fx, fanY, cabZ1 - 0.02}, [3]float64{fx, fanY, cabZ1 + 0.12}, fanR*1.08, fanR*1.04, 18, false, false)
		authorwinding.Thicken(&bs.gunmetal.Pos, &bs.gunmetal.Nrm, &bs.gunmetal.Uv, &bs.gunmetal.Idx, from, float32(fanR*0.05))
		bs.chrome.AddTorus([3]float64{fx, fanY, cabZ1 + 0.12}, fanR*1.02, 0.022, 20, 8, math.Pi*0.5, 0, 0)
		// Hub + 6 angled turbine blades.
		bs.chrome.AddCylinderBetween([3]float64{fx, fanY, cabZ1}, [3]float64{fx, fanY, cabZ1 + 0.10}, fanR*0.24, fanR*0.18, 10, true, true)
		bladePhase := rng.RangeF(0, math.Pi)
		for bIdx := range 6 {
			ang := bladePhase + float64(bIdx)*math.Pi/3.0
			bx := fx + math.Cos(ang)*fanR*0.56
			by := fanY + math.Sin(ang)*fanR*0.56
			bs.steel.AddOrientedBox([3]float64{bx, by, cabZ1 + 0.05}, [3]float64{fanR * 0.72, 0.09, 0.02}, 0.35, 0, ang)
		}
		// Warm backlit glow behind fan grille.
		bs.neonWarm.AddCylinderBetween([3]float64{fx, fanY, cabZ1 - 0.01}, [3]float64{fx, fanY, cabZ1 + 0.015}, fanR*0.86, fanR*0.86, 14, false, true)
	}

	// Twin rising cylindrical exhaust chimneys with flanged chrome collars & angled rain cowls.
	for i, cx := range []float64{-hw * 0.34, hw * 0.34} {
		topH := h - 0.08 - float64(i)*0.18
		bs.steel.AddCylinder(cx, cabY1+0.07, -0.04, 0.18, 0.16, topH-cabY1-0.07, 14, false, true)
		bs.chrome.AddTorus([3]float64{cx, cabY1 + 0.24, -0.04}, 0.19, 0.022, 16, 6, 0, 0, 0)
		bs.chrome.AddTorus([3]float64{cx, topH - 0.12, -0.04}, 0.17, 0.020, 16, 6, 0, 0, 0)
		// Angled exhaust deflector hood.
		bs.gunmetal.AddOrientedBox([3]float64{cx, topH + 0.06, 0.04}, [3]float64{0.42, 0.04, 0.44}, 0.28, 0, 0)
	}

	// Side electrical control box, conduit pipes, pressure gauge, and glowing status strip.
	bs.gunmetal.AddBox(cabX1, cabY0+0.26, -0.24, cabX1+0.18, cabY1-0.14, 0.24)
	bs.neonPrimary.AddBox(cabX1+0.16, cabY0+0.64, -0.14, cabX1+0.20, cabY0+0.88, 0.14)
	bs.neonSecond.AddSphere([3]float64{cabX1 + 0.09, cabY1 - 0.08, 0}, 0.045, 0.055, 0.045, 6, 10)
	bs.cable.AddCylinderBetween([3]float64{cabX1 + 0.09, cabY0 + 0.26, 0}, [3]float64{cabX1 + 0.09, plinthH, 0}, 0.025, 0.025, 8, true, true)
}

// -----------------------------------------------------------------------------
// 7. alley-booth: rain-alley diner booth with facing ribbed vinyl benches,
//    glowing synth-circuit pedestal table, frosted acrylic divider screen,
//    overhead canopy lamp, holo-order screen, and ramen bowls
// -----------------------------------------------------------------------------

func cybrBuildAlleyBooth(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.12

	// Wet dark diner deck platform with glowing neon edge trim.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, deckH, hd)
	bs.neonPrimary.AddBox(-hw+0.04, deckH-0.03, hd-0.01, hw-0.04, deckH, hd+0.02)

	// Rear structural wall & frosted acrylic privacy divider screen.
	backZ := -hd + 0.12
	bs.gunmetal.AddBox(-hw+0.06, deckH, backZ-0.08, hw-0.06, h-0.18, backZ+0.04)
	bs.acrylic.AddBox(-hw+0.20, deckH+0.96, backZ+0.04, hw-0.20, h-0.36, backZ+0.08)
	bs.neonPrimary.AddBox(-hw+0.18, h-0.36, backZ+0.04, hw-0.18, h-0.31, backZ+0.09)

	// Facing left and right ribbed vinyl diner benches.
	seatH := deckH + 0.46
	benchD := 0.56
	for _, side := range []float64{-1.0, 1.0} {
		xOut := side * (hw - 0.08)
		xIn := side * (hw - 0.08 - benchD)
		// Gunmetal bench plinth.
		bs.gunmetal.AddBox(min(xOut, xIn), deckH, backZ+0.08, max(xOut, xIn), seatH-0.12, hd-0.14)
		// Ribbed vinyl seat cushion (4 ribs along Z).
		ribs := 4
		zSpan := (hd - 0.16) - (backZ + 0.10)
		for r := range ribs {
			rz0 := backZ + 0.10 + float64(r)*zSpan/float64(ribs) + 0.015
			rz1 := backZ + 0.10 + float64(r+1)*zSpan/float64(ribs) - 0.015
			bs.vinyl.AddBox(min(xOut, xIn), seatH-0.12, rz0, max(xOut, xIn), seatH, rz1)
			// Tall vinyl backrest cushion.
			backX0 := side * (hw - 0.08)
			backX1 := side * (hw - 0.24)
			bs.vinyl.AddBox(min(backX0, backX1), seatH, rz0, max(backX0, backX1), seatH+0.62, rz1)
		}
		// Chrome end-cap rail.
		bs.chrome.AddBox(min(xOut, xIn), seatH-0.12, hd-0.15, max(xOut, xIn), seatH+0.02, hd-0.11)
	}

	// Central chrome pedestal table with brushed stainless top & inlaid glowing synth strip.
	tableH := deckH + 0.78
	tableW := w - 2.0*(benchD+0.26)
	if tableW < 0.72 {
		tableW = 0.72
	}
	bs.chrome.AddCylinder(0, deckH, 0.06, 0.26, 0.09, 0.06, 16, true, true)
	bs.chrome.AddCylinder(0, deckH+0.06, 0.06, 0.055, 0.055, tableH-deckH-0.10, 12, false, true)
	bs.steel.AddBox(-tableW*0.5, tableH-0.05, backZ+0.18, tableW*0.5, tableH, hd-0.20)
	bs.neonSecond.AddBox(-0.025, tableH-0.01, backZ+0.24, 0.025, tableH+0.008, hd-0.26)

	// Two ceramic ramen bowls & chopsticks on the booth table.
	cybrAddRamenBowl(bs, -tableW*0.22, tableH, 0.12+rng.RangeF(-0.08, 0.08), 0.95, rng.RangeF(-0.5, 0.5))
	cybrAddRamenBowl(bs, tableW*0.22, tableH, -0.14+rng.RangeF(-0.08, 0.08), 0.95, rng.RangeF(-0.5, 0.5))

	// Wall-mounted holographic table-order screen.
	bs.holo.AddBox(-0.24, tableH+0.22, backZ+0.08, 0.24, tableH+0.54, backZ+0.11)

	// Overhead cantilevered rain canopy with warm recessed diner downlight strip.
	bs.gunmetal.AddBox(-hw+0.06, h-0.18, backZ-0.08, hw-0.06, h, hd-0.04)
	bs.acrylic.AddBox(-hw+0.14, h-0.21, backZ+0.18, hw-0.14, h-0.18, hd-0.14)
	bs.neonWarm.AddBox(-0.56, h-0.22, -0.10, 0.56, h-0.18, 0.24)
}

// -----------------------------------------------------------------------------
// 8. cyber-alley-bar: assembled rain-alley cyberpunk street-bar vignette
//    combining noodle kiosk, synth-bar counter, chrome barstools, towering neon
//    sign rig, holo-vending machine, steam vent unit, and alley booth
// -----------------------------------------------------------------------------

func cybrBuildCyberAlleyBar(bs *cybrBuilderSet, w, d, h float64, rng *cybrRNG) {
	hw, hd := w*0.5, d*0.5
	streetH := 0.16

	// Wide rain-slick asphalt alley deck with raised sidewalk curb & glowing puddle strips.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, streetH, hd)
	bs.asphalt.AddBox(-hw, streetH, -hd, hw, streetH+0.10, -hd+3.4)
	// Storm drain grates along the curb gutter.
	for i := range 4 {
		gx := -hw + 1.4 + float64(i)*(w-2.8)/3.0
		bs.gunmetal.AddBox(gx-0.36, streetH, -hd+3.42, gx+0.36, streetH+0.02, -hd+3.72)
	}
	// Subtle glowing neon puddle reflection strips on the wet alley asphalt.
	bs.neonPrimary.AddBox(-2.2, streetH+0.004, 1.8, 0.6, streetH+0.012, 1.92)
	bs.neonSecond.AddBox(1.2, streetH+0.004, 2.4, 3.4, streetH+0.012, 2.52)

	// Rear rain-alley building bulkhead wall with horizontal conduit pipes and overhead gantry.
	backZ := -hd + 0.26
	bs.gunmetal.AddBox(-hw+0.12, streetH+0.10, backZ-0.16, hw-0.12, h-0.24, backZ+0.08)
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.24, h - 0.62, backZ + 0.18}, [3]float64{hw - 0.24, h - 0.62, backZ + 0.18}, 0.075, 0.075, 10, true, true)
	bs.cable.AddCylinderBetween([3]float64{-hw + 0.24, h - 0.88, backZ + 0.16}, [3]float64{hw - 0.24, h - 0.88, backZ + 0.16}, 0.055, 0.055, 8, true, true)
	// Overhead steel alley gantry beam spanning the front-mid alley with slung cables.
	bs.gunmetal.AddBox(-hw+0.20, h-0.26, 0.40, hw-0.20, h-0.08, 0.64)
	bs.neonPrimary.AddBox(-hw+0.80, h-0.30, 0.48, hw-0.80, h-0.25, 0.56)

	sidewalkY := streetH + 0.10

	// 1. Center-back hero noodle kiosk.
	var kiosk cybrBuilderSet
	cybrBuildNoodleKiosk(&kiosk, 3.6, 2.4, 3.1, rng)
	cybrAppendSet(bs, &kiosk, [3]float64{-0.6, sidewalkY, -hd + 1.65}, 0, 0, 0, 1.0)

	// 2. Right-side angled synth-bar counter facing into the alley.
	var bar cybrBuilderSet
	cybrBuildSynthBarCounter(&bar, 4.2, 1.8, 2.65, rng)
	cybrAppendSet(bs, &bar, [3]float64{hw - 1.55, streetH, 0.85}, 0, -math.Pi*0.5, 0, 0.96)

	// 3. Three chrome barstools along the noodle kiosk and synth-bar counters.
	stoolCoords := [][3]float64{
		{-1.45, sidewalkY, -hd + 3.10},
		{-0.45, sidewalkY, -hd + 3.10},
		{hw - 2.90, streetH, 0.40},
		{hw - 2.90, streetH, 1.35},
	}
	for _, sc := range stoolCoords {
		var stool cybrBuilderSet
		cybrBuildChromeBarstool(&stool, 0.62, 0.62, 0.94, rng)
		cybrAppendSet(bs, &stool, sc, 0, rng.RangeF(-0.3, 0.3), 0, 1.0)
	}

	// 4. Towering neon sign rig anchoring the left alley corner.
	var signRig cybrBuilderSet
	cybrBuildNeonSignRig(&signRig, 2.4, 0.9, 3.8, rng)
	cybrAppendSet(bs, &signRig, [3]float64{-hw + 1.25, sidewalkY, -hd + 2.60}, 0, 0.24, 0, 1.04)

	// 5. Holo-vending machine tucked along the rear-left alley wall.
	var vend cybrBuilderSet
	cybrBuildHoloVending(&vend, 1.5, 1.0, 2.35, rng)
	cybrAppendSet(bs, &vend, [3]float64{-hw + 1.15, sidewalkY, -hd + 1.05}, 0, 0, 0, 1.0)

	// 6. Industrial steam-vent unit in the rear-right utility alcove.
	var vent cybrBuilderSet
	cybrBuildSteamVentUnit(&vent, 1.8, 1.2, 2.6, rng)
	cybrAppendSet(bs, &vent, [3]float64{hw - 1.55, sidewalkY, -hd + 1.18}, 0, 0, 0, 0.96)

	// 7. Rain-alley dining booth in the front-left seating zone.
	var booth cybrBuilderSet
	cybrBuildAlleyBooth(&booth, 2.6, 2.1, 2.35, rng)
	cybrAppendSet(bs, &booth, [3]float64{-hw + 2.10, streetH, hd - 1.75}, 0, 0.42, 0, 0.96)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with rain-alley neon lighting
// -----------------------------------------------------------------------------

// BuildCyberbarSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// cyberbar GLB asset under style-matched rain-alley neon lighting.
func BuildCyberbarSceneDoc(glbRelPath string, report CyberbarReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.35)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.20, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := cybrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := cybrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = cybrResolveStyle(DefaultCyberbarStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.08)
	fogMaxOp := float32(0.46)

	modelID := "cyberbar_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    cybrRoundF32(camX),
			Y:    cybrRoundF32(camY),
			PosZ: cybrRoundF32(camZ),
			RotX: cybrRoundF32(camPitch),
			RotY: cybrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "alley_key",
			Name: "Alley Streetlamp Key",
			X:    cybrRoundF32(cx - dist*0.64),
			Y:    cybrRoundF32(cy + dist*1.08),
			PosZ: cybrRoundF32(cz + dist*0.58),
			RotX: -0.60,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "neon_bounce",
			Name: "Neon Sign Bounce Fill",
			X:    cybrRoundF32(cx + spanX*0.72),
			Y:    cybrRoundF32(max(2.0, spanY*0.85)),
			PosZ: cybrRoundF32(cz - spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     cybrRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Cyberbar " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Cyberbar - " + report.Type,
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

// BuildCyberbarSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated cyberbar asset.
func BuildCyberbarSceneYAML(glbRelPath string, report CyberbarReport) ([]byte, error) {
	doc := BuildCyberbarSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate cyberbar scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode cyberbar scene: %w", err)
	}
	return raw, nil
}

func cybrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(cybrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func cybrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
