package sceneclocktowergen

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

// Supported procedural steampunk clocktower belfry and horology prop presets for BuildClocktower.
const (
	ClocktowerTypeClockfaceDial    = "clockface-dial"
	ClocktowerTypeGearTrainFrame   = "gear-train-frame"
	ClocktowerTypeBelfryBellYoke   = "belfry-bell-yoke"
	ClocktowerTypePendulumShaft    = "pendulum-shaft"
	ClocktowerTypeEscapementWheel  = "escapement-wheel"
	ClocktowerTypeCatwalkBridge    = "catwalk-bridge"
	ClocktowerTypeChimeConsole     = "chime-console"
	ClocktowerTypeClocktowerBelfry = "clocktower-belfry"
)

// Supported material and lighting styles for BuildClocktower.
const (
	ClocktowerStyleWestminsterBrass   = "westminster-brass"
	ClocktowerStyleGothicIron         = "gothic-iron"
	ClocktowerStyleSteampunkCopper    = "steampunk-copper"
	ClocktowerStylePragueAstronomical = "prague-astronomical"
)

// Defaults for procedural clocktower belfry prop generation.
const (
	DefaultClocktowerType  = ClocktowerTypeClockfaceDial
	DefaultClocktowerStyle = ClocktowerStyleWestminsterBrass
	DefaultClocktowerSeed  = int64(1)
)

// ClocktowerTypes returns all 8 supported clocktower prop presets in canonical order.
func ClocktowerTypes() []string {
	return []string{
		ClocktowerTypeClockfaceDial,
		ClocktowerTypeGearTrainFrame,
		ClocktowerTypeBelfryBellYoke,
		ClocktowerTypePendulumShaft,
		ClocktowerTypeEscapementWheel,
		ClocktowerTypeCatwalkBridge,
		ClocktowerTypeChimeConsole,
		ClocktowerTypeClocktowerBelfry,
	}
}

// ClocktowerStyles returns all 4 supported clocktower material and lighting styles in canonical order.
func ClocktowerStyles() []string {
	return []string{
		ClocktowerStyleWestminsterBrass,
		ClocktowerStyleGothicIron,
		ClocktowerStyleSteampunkCopper,
		ClocktowerStylePragueAstronomical,
	}
}

// ClocktowerOptions configures procedural steampunk clocktower belfry and horology
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type ClocktowerOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ClocktowerReport summarizes a generated procedural clocktower prop asset.
type ClocktowerReport struct {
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

type clktDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func clktDefaultDims(preset string) (clktDefaults, bool) {
	switch preset {
	case ClocktowerTypeClockfaceDial:
		return clktDefaults{Width: 3.20, Depth: 0.68, Height: 3.40}, true
	case ClocktowerTypeGearTrainFrame:
		return clktDefaults{Width: 2.60, Depth: 1.40, Height: 2.85}, true
	case ClocktowerTypeBelfryBellYoke:
		return clktDefaults{Width: 2.80, Depth: 2.10, Height: 3.10}, true
	case ClocktowerTypePendulumShaft:
		return clktDefaults{Width: 1.45, Depth: 0.88, Height: 3.80}, true
	case ClocktowerTypeEscapementWheel:
		return clktDefaults{Width: 1.65, Depth: 1.05, Height: 2.30}, true
	case ClocktowerTypeCatwalkBridge:
		return clktDefaults{Width: 4.40, Depth: 1.45, Height: 2.15}, true
	case ClocktowerTypeChimeConsole:
		return clktDefaults{Width: 1.95, Depth: 1.15, Height: 1.95}, true
	case ClocktowerTypeClocktowerBelfry:
		return clktDefaults{Width: 8.60, Depth: 7.80, Height: 6.40}, true
	default:
		return clktDefaults{}, false
	}
}

type clktStyleSpec struct {
	brassRGB      [3]float32
	brassRough    float32
	bronzeRGB     [3]float32
	bronzeRough   float32
	ironRGB       [3]float32
	ironRough     float32
	copperRGB     [3]float32
	stoneRGB      [3]float32
	oakRGB        [3]float32
	steelRGB      [3]float32
	glassRGB      [3]float32
	enamelRGB     [3]float32
	glowRGB       [3]float32
	glowGain      float32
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

func clktResolveStyle(name string) (string, clktStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultClocktowerStyle
	}
	switch s {
	case ClocktowerStyleWestminsterBrass:
		return s, clktStyleSpec{
			brassRGB:      [3]float32{0.82, 0.65, 0.28},
			brassRough:    0.24,
			bronzeRGB:     [3]float32{0.56, 0.41, 0.24},
			bronzeRough:   0.34,
			ironRGB:       [3]float32{0.15, 0.16, 0.18},
			ironRough:     0.44,
			copperRGB:     [3]float32{0.78, 0.42, 0.26},
			stoneRGB:      [3]float32{0.66, 0.62, 0.54},
			oakRGB:        [3]float32{0.34, 0.22, 0.13},
			steelRGB:      [3]float32{0.46, 0.48, 0.52},
			glassRGB:      [3]float32{0.96, 0.92, 0.82},
			enamelRGB:     [3]float32{0.14, 0.15, 0.18},
			glowRGB:       [3]float32{1.00, 0.82, 0.48},
			glowGain:      2.4,
			skyZenith:     "#162133",
			skyHorizon:    "#5c4d3e",
			skyGround:     "#241f1a",
			fogColor:      "#3c352d",
			keyHex:        "#ffd79a",
			fillHex:       "#7fa3c7",
			ambientHex:    "#6e6150",
			keyIntensity:  2.4,
			fillIntensity: 1.5,
			ambientInt:    0.55,
			iblInt:        0.85,
			fogDensity:    0.012,
		}, nil
	case ClocktowerStyleGothicIron:
		return s, clktStyleSpec{
			brassRGB:      [3]float32{0.64, 0.54, 0.34},
			brassRough:    0.34,
			bronzeRGB:     [3]float32{0.34, 0.44, 0.38},
			bronzeRough:   0.46,
			ironRGB:       [3]float32{0.10, 0.11, 0.13},
			ironRough:     0.50,
			copperRGB:     [3]float32{0.50, 0.38, 0.30},
			stoneRGB:      [3]float32{0.46, 0.47, 0.50},
			oakRGB:        [3]float32{0.20, 0.15, 0.11},
			steelRGB:      [3]float32{0.34, 0.36, 0.40},
			glassRGB:      [3]float32{0.84, 0.89, 0.94},
			enamelRGB:     [3]float32{0.09, 0.10, 0.12},
			glowRGB:       [3]float32{0.94, 0.78, 0.54},
			glowGain:      2.1,
			skyZenith:     "#0d1421",
			skyHorizon:    "#2a3545",
			skyGround:     "#14161a",
			fogColor:      "#232933",
			keyHex:        "#c9d8ef",
			fillHex:       "#f0a85d",
			ambientHex:    "#4a5566",
			keyIntensity:  2.0,
			fillIntensity: 1.6,
			ambientInt:    0.48,
			iblInt:        0.75,
			fogDensity:    0.016,
		}, nil
	case ClocktowerStyleSteampunkCopper:
		return s, clktStyleSpec{
			brassRGB:      [3]float32{0.88, 0.62, 0.26},
			brassRough:    0.20,
			bronzeRGB:     [3]float32{0.66, 0.44, 0.24},
			bronzeRough:   0.30,
			ironRGB:       [3]float32{0.18, 0.17, 0.16},
			ironRough:     0.38,
			copperRGB:     [3]float32{0.88, 0.44, 0.24},
			stoneRGB:      [3]float32{0.60, 0.48, 0.38},
			oakRGB:        [3]float32{0.40, 0.24, 0.14},
			steelRGB:      [3]float32{0.50, 0.48, 0.46},
			glassRGB:      [3]float32{0.98, 0.88, 0.72},
			enamelRGB:     [3]float32{0.18, 0.12, 0.10},
			glowRGB:       [3]float32{1.00, 0.64, 0.26},
			glowGain:      2.8,
			skyZenith:     "#241814",
			skyHorizon:    "#6e472d",
			skyGround:     "#281c15",
			fogColor:      "#4a3426",
			keyHex:        "#ffbe78",
			fillHex:       "#6996ad",
			ambientHex:    "#735440",
			keyIntensity:  2.5,
			fillIntensity: 1.4,
			ambientInt:    0.58,
			iblInt:        0.90,
			fogDensity:    0.014,
		}, nil
	case ClocktowerStylePragueAstronomical:
		return s, clktStyleSpec{
			brassRGB:      [3]float32{0.90, 0.74, 0.30},
			brassRough:    0.18,
			bronzeRGB:     [3]float32{0.48, 0.36, 0.22},
			bronzeRough:   0.32,
			ironRGB:       [3]float32{0.11, 0.14, 0.22},
			ironRough:     0.36,
			copperRGB:     [3]float32{0.72, 0.46, 0.28},
			stoneRGB:      [3]float32{0.72, 0.66, 0.56},
			oakRGB:        [3]float32{0.28, 0.19, 0.12},
			steelRGB:      [3]float32{0.44, 0.48, 0.56},
			glassRGB:      [3]float32{0.88, 0.93, 0.88},
			enamelRGB:     [3]float32{0.12, 0.18, 0.34},
			glowRGB:       [3]float32{0.98, 0.90, 0.66},
			glowGain:      2.3,
			skyZenith:     "#111c36",
			skyHorizon:    "#4a5875",
			skyGround:     "#25221d",
			fogColor:      "#353c4d",
			keyHex:        "#ffe4b5",
			fillHex:       "#789ee0",
			ambientHex:    "#5c6478",
			keyIntensity:  2.3,
			fillIntensity: 1.5,
			ambientInt:    0.52,
			iblInt:        0.88,
			fogDensity:    0.011,
		}, nil
	default:
		return "", clktStyleSpec{}, fmt.Errorf("scene: unsupported clocktower style %q (want one of: %s)", name, strings.Join(ClocktowerStyles(), ", "))
	}
}

type clktResolvedOpts struct {
	preset  string
	style   string
	palette clktStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims clktDefaults
	seed    int64
}

func clktIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func clktResolveOptions(opts ClocktowerOptions) (clktResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultClocktowerType
	}
	defs, ok := clktDefaultDims(preset)
	if !ok {
		return clktResolvedOpts{}, fmt.Errorf("scene: unsupported clocktower type %q (want one of: %s)", opts.Type, strings.Join(ClocktowerTypes(), ", "))
	}

	styleName, pal, err := clktResolveStyle(opts.Style)
	if err != nil {
		return clktResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !clktIsPosFinite(w) {
		return clktResolvedOpts{}, fmt.Errorf("scene: clocktower width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !clktIsPosFinite(d) {
		return clktResolvedOpts{}, fmt.Errorf("scene: clocktower depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !clktIsPosFinite(h) {
		return clktResolvedOpts{}, fmt.Errorf("scene: clocktower height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultClocktowerSeed
	}

	return clktResolvedOpts{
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

// clktRNG is a deterministic xorshift64* PRNG for clocktower prop generation.
type clktRNG struct {
	state uint64
}

func clktNewRNG(seed int64) *clktRNG {
	s := uint64(seed) ^ 0x434c4b5457524745
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &clktRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *clktRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *clktRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *clktRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// clktMeshBuilder accumulates geometry for one PBR material slot.
type clktMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type clktBuilderSet struct {
	brass  clktMeshBuilder
	bronze clktMeshBuilder
	iron   clktMeshBuilder
	copper clktMeshBuilder
	stone  clktMeshBuilder
	oak    clktMeshBuilder
	steel  clktMeshBuilder
	glass  clktMeshBuilder
	enamel clktMeshBuilder
	glow   clktMeshBuilder
}

func (bs *clktBuilderSet) AllBuilders() []*clktMeshBuilder {
	return []*clktMeshBuilder{
		&bs.brass,
		&bs.bronze,
		&bs.iron,
		&bs.copper,
		&bs.stone,
		&bs.oak,
		&bs.steel,
		&bs.glass,
		&bs.enamel,
		&bs.glow,
	}
}

func clktClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clktVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func clktVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func clktVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func clktVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func clktVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func clktVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func clktVecNorm(a [3]float64) [3]float64 {
	l := clktVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func clktToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func clktRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *clktMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := clktVecNorm(n)
	base := uint32(len(b.Pos))
	nv := clktToVec3(nn)
	b.Pos = append(b.Pos, clktToVec3(p0), clktToVec3(p1), clktToVec3(p2), clktToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *clktMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, dx, dy)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, dx, dy)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, dz, dy)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, dx, dz)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, dx, dz)
}

func (b *clktMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return clktVecAdd(center, clktRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return clktVecNorm(clktRotEuler(n, rx, ry, rz))
	}
	dx, dy, dz := size[0], size[1], size[2]
	// +Z
	b.AddQuad(xf([3]float64{-hx, -hy, hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{-hx, hy, hz}), xn([3]float64{0, 0, 1}), dx, dy)
	// -Z
	b.AddQuad(xf([3]float64{hx, -hy, -hz}), xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, hy, -hz}), xf([3]float64{hx, hy, -hz}), xn([3]float64{0, 0, -1}), dx, dy)
	// +X
	b.AddQuad(xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{hx, hy, hz}), xn([3]float64{1, 0, 0}), dz, dy)
	// -X
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, -hy, hz}), xf([3]float64{-hx, hy, hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{-1, 0, 0}), dz, dy)
	// +Y
	b.AddQuad(xf([3]float64{-hx, hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{0, 1, 0}), dx, dz)
	// -Y
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{-hx, -hy, hz}), xn([3]float64{0, -1, 0}), dx, dz)
}

func (b *clktMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		n0 := clktVecNorm([3]float64{c0, slope, s0})
		n1 := clktVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, clktToVec3(p00), clktToVec3(p10), clktToVec3(p11), clktToVec3(p01))
		b.Nrm = append(b.Nrm, clktToVec3(n0), clktToVec3(n1), clktToVec3(n1), clktToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(h)},
			math3d.Vec2{X: u0, Y: float32(h)},
		)
		b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
	}
	if capTop && rTop > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rTop*c), Y: float32(y1), Z: float32(cz + rTop*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rBot*c), Y: float32(y0), Z: float32(cz + rBot*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *clktMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := clktVecSub(c, a)
	length := clktVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := clktVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(clktVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := clktVecNorm(clktVecCross(axis, ref))
	v := clktVecNorm(clktVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return clktVecAdd(origin, clktVecAdd(clktVecScale(u, rad*ca), clktVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := clktVecAdd(clktVecScale(u, ca), clktVecScale(v, sa))
		return clktVecNorm(clktVecAdd(radial, clktVecScale(axis, slope)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ptAt(a, rA, a0)
		p10 := ptAt(a, rA, a1)
		p11 := ptAt(c, rC, a1)
		p01 := ptAt(c, rC, a0)
		n0 := nrmAt(a0)
		n1 := nrmAt(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, clktToVec3(p00), clktToVec3(p10), clktToVec3(p11), clktToVec3(p01))
		b.Nrm = append(b.Nrm, clktToVec3(n0), clktToVec3(n1), clktToVec3(n1), clktToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		nv := clktToVec3(axis)
		b.Pos = append(b.Pos, clktToVec3(c))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, clktToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, nv)
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}

	if capA && rA > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		nv := clktToVec3(clktVecScale(axis, -1))
		b.Pos = append(b.Pos, clktToVec3(a))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, clktToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, nv)
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
}

func (b *clktMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(b.Pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{center[0] + rx*nx, center[1] + ry*ny, center[2] + rz*nz}
			n := clktVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, clktToVec3(p))
			b.Nrm = append(b.Nrm, clktToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				b.Idx = append(b.Idx, i0, i1, i2)
			}
			if r < rings-1 {
				b.Idx = append(b.Idx, i1, i3, i2)
			}
		}
	}
}

func (b *clktMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			p := clktVecAdd(center, clktRotEuler(lp, rx, ry, rz))
			n := clktVecNorm(clktRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, clktToVec3(p))
			b.Nrm = append(b.Nrm, clktToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
		}
	}
}

// addLathe revolves a vertical (radius, y) profile around the Y axis centered at (cx, y0, cz).
// Profile points are ordered from bottom to top with non-negative radii.
func (b *clktMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		dr := r1 - r0
		dy := py1 - py0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(k) / float32(len(profile)-1)
		v1 := float32(k+1) / float32(len(profile)-1)
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}
			n0 := clktVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := clktVecNorm([3]float64{nr * c1, ny, nr * s1})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, clktToVec3(p00), clktToVec3(p10), clktToVec3(p11), clktToVec3(p01))
			b.Nrm = append(b.Nrm, clktToVec3(n0), clktToVec3(n1), clktToVec3(n1), clktToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
		}
	}
}

func (b *clktMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	needNorm := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
		if needNorm {
			n := clktVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = clktToVec3(n)
		}
	}
}

func (b *clktMeshBuilder) InternalAppendFrom(src *clktMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := clktVecAdd(offset, clktRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := clktVecNorm(clktRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, clktToVec3(pr))
		b.Nrm = append(b.Nrm, clktToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func clktAppendSet(dst, src *clktBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func clktSetBoundsY(bs *clktBuilderSet) (float64, float64) {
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

// clktAddGearZ builds a spoked horology gearwheel lying in the XY plane (axis along Z)
// with outer rim, hub, radial spokes, and pitched teeth.
func clktAddGearZ(wheel, hub *clktMeshBuilder, center [3]float64, radius, thickness float64, teeth, spokes int, phase float64) {
	if radius < 0.04 || thickness < 0.005 {
		return
	}
	if teeth < 8 {
		teeth = 8
	}
	if spokes < 4 {
		spokes = 4
	}
	rimR := radius * 0.88
	rimTube := max(0.018, radius*0.09)
	hubR := max(0.032, radius*0.22)
	ht := thickness * 0.5

	// Outer gear rim ring (torus + inner band).
	wheel.AddTorus(center, rimR, rimTube*0.65, max(20, teeth), 8, math.Pi*0.5, 0, 0)
	// Center hub cylinder along Z.
	hub.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - ht*1.35},
		[3]float64{center[0], center[1], center[2] + ht*1.35},
		hubR, hubR, 16, true, true,
	)

	// Radial spokes.
	spokeW := max(0.018, radius*0.085)
	spokeLen := rimR - hubR*0.6
	for i := range spokes {
		ang := phase + 2.0*math.Pi*float64(i)/float64(spokes)
		midR := hubR*0.6 + spokeLen*0.5
		sc := [3]float64{
			center[0] + math.Cos(ang)*midR,
			center[1] + math.Sin(ang)*midR,
			center[2],
		}
		wheel.AddRotatedBox(sc, [3]float64{spokeLen, spokeW, thickness * 0.72}, 0, 0, ang)
	}

	// Gear teeth around circumference.
	toothH := max(0.022, radius*0.14)
	toothW := max(0.014, (2.0*math.Pi*radius/float64(teeth))*0.44)
	for i := range teeth {
		ang := phase + 2.0*math.Pi*float64(i)/float64(teeth)
		tr := rimR + rimTube*0.45 + toothH*0.35
		tc := [3]float64{
			center[0] + math.Cos(ang)*tr,
			center[1] + math.Sin(ang)*tr,
			center[2],
		}
		wheel.AddRotatedBox(tc, [3]float64{toothH, toothW, thickness * 0.88}, 0, 0, ang)
	}
}

// clktAddLantern adds a caged brass/copper steampunk lantern sconce with milk-glass lens and warm emissive core.
func clktAddLantern(bs *clktBuilderSet, baseCenter [3]float64, scale float64) {
	x, y, z := baseCenter[0], baseCenter[1], baseCenter[2]
	r := 0.085 * scale
	h := 0.24 * scale
	// Pedestal & hood.
	bs.iron.AddCylinder(x, y, z, r*1.12, r*0.95, 0.04*scale, 12, true, true)
	bs.copper.AddCylinder(x, y+h+0.04*scale, z, r*1.28, r*0.26, 0.09*scale, 12, true, true)
	bs.brass.AddSphere([3]float64{x, y + h + 0.14*scale, z}, 0.026*scale, 0.032*scale, 0.026*scale, 6, 8)
	// Translucent glass cylinder & inner glowing core.
	bs.glass.AddCylinder(x, y+0.04*scale, z, r*0.86, r*0.90, h, 12, false, false)
	bs.glow.AddCylinder(x, y+0.07*scale, z, r*0.44, r*0.44, h*0.72, 10, true, true)
	// Four vertical cage bars.
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		bx := x + math.Cos(a)*r*0.98
		bz := z + math.Sin(a)*r*0.98
		bs.brass.AddCylinder(bx, y+0.03*scale, bz, 0.008*scale, 0.008*scale, h+0.02*scale, 6, true, true)
	}
}

// clktAddRivetRow places a deterministic line of iron or brass dome rivets between a and b.
func clktAddRivetRow(dst *clktMeshBuilder, a, b [3]float64, count int, r float64) {
	if count < 2 {
		return
	}
	for i := range count {
		t := float64(i) / float64(count-1)
		p := [3]float64{
			a[0] + (b[0]-a[0])*t,
			a[1] + (b[1]-a[1])*t,
			a[2] + (b[2]-a[2])*t,
		}
		dst.AddSphere(p, r, r, r, 4, 6)
	}
}

// BuildClocktower generates a deterministic procedural steampunk clocktower belfry
// or horology prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildClocktower(opts ClocktowerOptions) (*scenemodel.Built, ClocktowerReport, error) {
	norm, err := clktResolveOptions(opts)
	if err != nil {
		return nil, ClocktowerReport{}, err
	}

	rng := clktNewRNG(norm.seed)
	var bs clktBuilderSet

	switch norm.preset {
	case ClocktowerTypeClockfaceDial:
		clktBuildClockfaceDial(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypeGearTrainFrame:
		clktBuildGearTrainFrame(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypeBelfryBellYoke:
		clktBuildBelfryBellYoke(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypePendulumShaft:
		clktBuildPendulumShaft(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypeEscapementWheel:
		clktBuildEscapementWheel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypeCatwalkBridge:
		clktBuildCatwalkBridge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypeChimeConsole:
		clktBuildChimeConsole(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClocktowerTypeClocktowerBelfry:
		clktBuildClocktowerBelfry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := clktSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type clktSlot struct {
		name         string
		builder      *clktMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []clktSlot{
		{
			name:      "horology_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.90,
		},
		{
			name:      "cast_bronze",
			builder:   &bs.bronze,
			color:     math3d.Vec4{X: pal.bronzeRGB[0], Y: pal.bronzeRGB[1], Z: pal.bronzeRGB[2], W: 1.0},
			roughness: pal.bronzeRough,
			metallic:  0.86,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRough,
			metallic:  0.82,
		},
		{
			name:      "burnished_copper",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.92,
		},
		{
			name:      "cathedral_limestone",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "oiled_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: 0.58,
			metallic:  0.02,
		},
		{
			name:      "tempered_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: 0.32,
			metallic:  0.88,
		},
		{
			name:         "milk_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.56},
			roughness:    0.22,
			metallic:     0.04,
			transmission: 0.62,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dial_enamel",
			builder:   &bs.enamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.08,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: pal.glowRGB[0], Y: pal.glowRGB[1], Z: pal.glowRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.glowRGB[0] * pal.glowGain,
				Y: pal.glowRGB[1] * pal.glowGain,
				Z: pal.glowRGB[2] * pal.glowGain,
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
			return nil, ClocktowerReport{}, fmt.Errorf("scene: clocktower %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ClocktowerReport{}, fmt.Errorf("scene: clocktower %q produced no geometry", norm.preset)
	}

	nodeName := "clocktower_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ClocktowerReport{}, err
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

	report := ClocktowerReport{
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
// 1. clockface-dial: Monumental backlit cathedral clockface dial in limestone
//    surround with frosted milk-glass pane, chapter ring, iron tracery & hands.
// -----------------------------------------------------------------------------

func clktBuildClockfaceDial(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.24
	dialR := min(w, h-plinthH) * 0.44
	cy := plinthH + dialR + 0.14

	// Limestone base plinth and flanking corner masonry buttresses.
	bs.stone.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.stone.AddBox(-hw+0.06, plinthH, -hd+0.06, -hw+0.34, h-0.14, hd-0.06)
	bs.stone.AddBox(hw-0.34, plinthH, -hd+0.06, hw-0.06, h-0.14, hd-0.06)
	bs.stone.AddBox(-hw+0.04, h-0.18, -hd+0.02, hw-0.04, h, hd-0.02)

	// Ornate riveted iron bezel rings and back drum housing.
	bs.iron.AddCylinderBetween(
		[3]float64{0, cy, -hd + 0.08},
		[3]float64{0, cy, hd - 0.14},
		dialR+0.12, dialR+0.12, 32, true, false,
	)
	bs.iron.AddTorus([3]float64{0, cy, hd - 0.12}, dialR+0.05, 0.09, 32, 10, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0, cy, hd - 0.06}, dialR-0.02, 0.045, 32, 8, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0, cy, hd - 0.04}, dialR*0.72, 0.028, 28, 8, math.Pi*0.5, 0, 0)

	// Warm backlit emissive diffuser behind translucent frosted milk-glass pane.
	bs.glow.AddCylinderBetween(
		[3]float64{0, cy, hd - 0.22},
		[3]float64{0, cy, hd - 0.17},
		dialR-0.04, dialR-0.04, 28, false, true,
	)
	bs.glass.AddCylinderBetween(
		[3]float64{0, cy, hd - 0.13},
		[3]float64{0, cy, hd - 0.09},
		dialR-0.02, dialR-0.02, 28, false, true,
	)

	// Iron tracery mullions across the glass dial.
	for i := range 12 {
		ang := float64(i) * math.Pi / 6.0
		// Radial spoke from inner ring to outer bezel.
		rMid := dialR * 0.84
		bs.iron.AddRotatedBox(
			[3]float64{math.Cos(ang) * rMid, cy + math.Sin(ang)*rMid, hd - 0.065},
			[3]float64{dialR * 0.26, 0.024, 0.024}, 0, 0, ang,
		)
		// Raised enamel & brass Roman hour numeral markers.
		hr := dialR * 0.84
		markerL := 0.17
		markerW := 0.042
		if i%3 == 0 {
			markerL = 0.22
			markerW = 0.058
		}
		bs.enamel.AddRotatedBox(
			[3]float64{math.Cos(ang) * hr, cy + math.Sin(ang)*hr, hd - 0.042},
			[3]float64{markerL, markerW, 0.026}, 0, 0, ang,
		)
		bs.brass.AddRotatedBox(
			[3]float64{math.Cos(ang) * hr, cy + math.Sin(ang)*hr, hd - 0.026},
			[3]float64{markerL * 0.78, markerW * 0.52, 0.014}, 0, 0, ang,
		)
		// Rivets on outer iron bezel.
		ra := ang + math.Pi/12.0
		bs.copper.AddSphere(
			[3]float64{math.Cos(ra) * (dialR + 0.05), cy + math.Sin(ra)*(dialR+0.05), hd - 0.03},
			0.024, 0.024, 0.024, 4, 6,
		)
	}

	// 24 minute tick marks around outer chapter ring.
	for i := range 24 {
		ang := float64(i) * math.Pi / 12.0
		if i%2 == 0 {
			continue
		}
		mr := dialR * 0.93
		bs.brass.AddRotatedBox(
			[3]float64{math.Cos(ang) * mr, cy + math.Sin(ang)*mr, hd - 0.045},
			[3]float64{0.075, 0.018, 0.016}, 0, 0, ang,
		)
	}

	// Central brass rosette boss and sculpted clock hands.
	bs.brass.AddCylinderBetween(
		[3]float64{0, cy, hd - 0.10},
		[3]float64{0, cy, hd + 0.06},
		0.14, 0.09, 16, true, true,
	)
	bs.copper.AddSphere([3]float64{0, cy, hd + 0.07}, 0.075, 0.075, 0.05, 6, 10)

	hourAng := math.Pi*0.5 - (10.0+rng.RangeF(-0.35, 0.35))*math.Pi/6.0
	minAng := math.Pi*0.5 - (10.0+rng.RangeF(-2.0, 2.0))*math.Pi/30.0

	// Hour hand with counter-poise tail and spade tip.
	hourLen := dialR * 0.54
	bs.iron.AddRotatedBox(
		[3]float64{math.Cos(hourAng) * (hourLen * 0.36), cy + math.Sin(hourAng)*(hourLen*0.36), hd + 0.005},
		[3]float64{hourLen * 1.18, 0.068, 0.022}, 0, 0, hourAng,
	)
	bs.brass.AddRotatedBox(
		[3]float64{math.Cos(hourAng) * (hourLen * 0.85), cy + math.Sin(hourAng)*(hourLen*0.85), hd + 0.012},
		[3]float64{0.18, 0.13, 0.024}, 0, 0, hourAng+math.Pi*0.25,
	)

	// Minute hand (longer, slender spear).
	minLen := dialR * 0.82
	bs.brass.AddRotatedBox(
		[3]float64{math.Cos(minAng) * (minLen * 0.40), cy + math.Sin(minAng)*(minLen*0.40), hd + 0.036},
		[3]float64{minLen * 1.16, 0.044, 0.020}, 0, 0, minAng,
	)
	bs.copper.AddRotatedBox(
		[3]float64{math.Cos(minAng) * (-0.22), cy + math.Sin(minAng)*(-0.22), hd + 0.036},
		[3]float64{0.11, 0.11, 0.022}, 0, 0, minAng+math.Pi*0.25,
	)

	// Rear drive gearbox stub & twin flanking inspection lanterns on the stone piers.
	bs.bronze.AddCylinderBetween(
		[3]float64{0, cy, -hd - 0.10},
		[3]float64{0, cy, -hd + 0.10},
		0.18, 0.22, 16, true, true,
	)
	clktAddLantern(bs, [3]float64{-hw + 0.20, h, 0.0}, 0.95)
	clktAddLantern(bs, [3]float64{hw - 0.20, h, 0.0}, 0.95)
}

// -----------------------------------------------------------------------------
// 2. gear-train-frame: Monumental multi-tier cast-iron A-frame truss housing
//    interlocking brass horology cogwheels, steel arbors & bronze bearings.
// -----------------------------------------------------------------------------

func clktBuildGearTrainFrame(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := 0.18

	// Heavy oak & limestone mounting plinth with riveted iron drip tray.
	bs.stone.AddBox(-hw, 0, -hd, hw, baseH*0.65, hd)
	bs.oak.AddBox(-hw+0.06, baseH*0.65, -hd+0.06, hw-0.06, baseH, hd-0.06)
	bs.iron.AddBox(-hw+0.16, baseH, -hd+0.14, hw-0.16, baseH+0.04, hd-0.14)

	// Front and rear arched cast-iron A-frame side trusses.
	frameZ := [2]float64{-hd + 0.24, hd - 0.24}
	topY := h - 0.20
	for _, fz := range frameZ {
		// Left & right tapered vertical pillars.
		bs.iron.AddBox(-hw+0.18, baseH, fz-0.06, -hw+0.34, topY, fz+0.06)
		bs.iron.AddBox(hw-0.34, baseH, fz-0.06, hw-0.18, topY, fz+0.06)
		// Top & mid horizontal bridge beams.
		bs.iron.AddBox(-hw+0.14, topY, fz-0.07, hw-0.14, topY+0.14, fz+0.07)
		bs.iron.AddBox(-hw+0.28, baseH+0.92, fz-0.055, hw-0.28, baseH+1.04, fz+0.055)
		// Diagonal A-frame gusset struts.
		bs.iron.AddCylinderBetween(
			[3]float64{-hw + 0.26, baseH + 0.10, fz},
			[3]float64{-hw + 0.72, topY, fz},
			0.036, 0.036, 8, true, true,
		)
		bs.iron.AddCylinderBetween(
			[3]float64{hw - 0.26, baseH + 0.10, fz},
			[3]float64{hw - 0.72, topY, fz},
			0.036, 0.036, 8, true, true,
		)
		clktAddRivetRow(&bs.brass, [3]float64{-hw + 0.22, topY + 0.07, fz + 0.072}, [3]float64{hw - 0.22, topY + 0.07, fz + 0.072}, 8, 0.018)
	}

	// Tie rods connecting front and rear iron frames.
	for _, pos := range [][2]float64{{-hw + 0.26, topY + 0.07}, {hw - 0.26, topY + 0.07}, {-hw + 0.26, baseH + 0.98}, {hw - 0.26, baseH + 0.98}} {
		bs.steel.AddCylinderBetween(
			[3]float64{pos[0], pos[1], frameZ[0] - 0.10},
			[3]float64{pos[0], pos[1], frameZ[1] + 0.10},
			0.028, 0.028, 10, true, true,
		)
	}

	phase := rng.RangeF(0, math.Pi*0.5)

	// Main great wheel (large brass spoked gear, lower left-center).
	gwCenter := [3]float64{-0.26, baseH + 0.98, 0.0}
	clktAddGearZ(&bs.brass, &bs.bronze, gwCenter, 0.68, 0.09, 24, 6, phase)
	// Coaxial steel winding drum & arbor spanning both frames.
	bs.steel.AddCylinderBetween(
		[3]float64{gwCenter[0], gwCenter[1], frameZ[0] - 0.12},
		[3]float64{gwCenter[0], gwCenter[1], frameZ[1] + 0.12},
		0.052, 0.052, 12, true, true,
	)
	bs.copper.AddCylinderBetween(
		[3]float64{gwCenter[0], gwCenter[1], -0.26},
		[3]float64{gwCenter[0], gwCenter[1], -0.08},
		0.24, 0.24, 18, true, true,
	)

	// Meshing secondary gear (right side, mid height).
	g2Center := [3]float64{0.62, baseH + 1.38, 0.14}
	clktAddGearZ(&bs.brass, &bs.iron, g2Center, 0.44, 0.075, 18, 5, -phase*1.33+0.12)
	bs.steel.AddCylinderBetween(
		[3]float64{g2Center[0], g2Center[1], frameZ[0] - 0.10},
		[3]float64{g2Center[0], g2Center[1], frameZ[1] + 0.10},
		0.040, 0.040, 12, true, true,
	)

	// Upper third-wheel pinion & crown gear.
	g3Center := [3]float64{-0.06, baseH + 1.94, -0.14}
	clktAddGearZ(&bs.bronze, &bs.brass, g3Center, 0.36, 0.07, 16, 5, phase*1.75)
	bs.steel.AddCylinderBetween(
		[3]float64{g3Center[0], g3Center[1], frameZ[0] - 0.10},
		[3]float64{g3Center[0], g3Center[1], frameZ[1] + 0.10},
		0.036, 0.036, 12, true, true,
	)

	// High-speed fly-governor wheel on upper right.
	g4Center := [3]float64{0.58, baseH + 2.12, -0.14}
	clktAddGearZ(&bs.copper, &bs.brass, g4Center, 0.24, 0.055, 12, 4, -phase*2.5)
	bs.steel.AddCylinderBetween(
		[3]float64{g4Center[0], g4Center[1], frameZ[0] - 0.08},
		[3]float64{g4Center[0], g4Center[1], frameZ[1] + 0.08},
		0.028, 0.028, 10, true, true,
	)

	// Pillow-block bronze bearing housings on front and rear beams.
	for _, fz := range frameZ {
		for _, c := range [][2]float64{{gwCenter[0], gwCenter[1]}, {g2Center[0], g2Center[1]}} {
			bs.bronze.AddBox(c[0]-0.11, c[1]-0.09, fz-0.08, c[0]+0.11, c[1]+0.09, fz+0.08)
		}
	}

	// Oil pressure gauge & warm work lantern mounted on the top crossbeam.
	bs.brass.AddCylinderBetween([3]float64{-0.70, topY + 0.28, frameZ[1]}, [3]float64{-0.70, topY + 0.28, frameZ[1] + 0.09}, 0.11, 0.11, 16, true, true)
	bs.enamel.AddCylinderBetween([3]float64{-0.70, topY + 0.28, frameZ[1] + 0.085}, [3]float64{-0.70, topY + 0.28, frameZ[1] + 0.095}, 0.088, 0.088, 14, false, true)
	clktAddLantern(bs, [3]float64{0.78, topY + 0.14, frameZ[1] - 0.02}, 0.90)
}

// -----------------------------------------------------------------------------
// 3. belfry-bell-yoke: Massive cast-bronze cathedral bell suspended from an
//    oiled-oak headstock yoke, iron straps, spoked ringing wheel & trestle.
// -----------------------------------------------------------------------------

func clktBuildBelfryBellYoke(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	sillH := 0.20
	trunnionY := h - 0.72

	// Heavy oak belfry A-frame trestle sitting on stone pier pads.
	bs.stone.AddBox(-hw, 0, -hd+0.12, -hw+0.42, sillH*0.5, hd-0.12)
	bs.stone.AddBox(hw-0.42, 0, -hd+0.12, hw, sillH*0.5, hd-0.12)
	bs.oak.AddBox(-hw+0.04, sillH*0.5, -hd+0.16, -hw+0.38, sillH+0.14, hd-0.16)
	bs.oak.AddBox(hw-0.38, sillH*0.5, -hd+0.16, hw-0.04, sillH+0.14, hd-0.16)

	// Angled oak A-frame legs rising to trunnion bearing blocks on left and right.
	for _, sx := range [2]float64{-hw + 0.21, hw - 0.21} {
		bs.oak.AddCylinderBetween([3]float64{sx, sillH + 0.08, -hd + 0.28}, [3]float64{sx, trunnionY, -0.14}, 0.11, 0.095, 8, true, true)
		bs.oak.AddCylinderBetween([3]float64{sx, sillH + 0.08, hd - 0.28}, [3]float64{sx, trunnionY, 0.14}, 0.11, 0.095, 8, true, true)
		bs.oak.AddBox(sx-0.14, trunnionY-0.12, -0.34, sx+0.14, trunnionY+0.16, 0.34)
		// Bronze pillow-block trunnion bearings.
		bs.bronze.AddBox(sx-0.12, trunnionY-0.04, -0.14, sx+0.12, trunnionY+0.24, 0.14)
	}
	// Lower front/rear oak cross-tie beams.
	bs.oak.AddBox(-hw+0.18, sillH+0.06, -hd+0.24, hw-0.18, sillH+0.24, -hd+0.42)
	bs.oak.AddBox(-hw+0.18, sillH+0.06, hd-0.42, hw-0.18, sillH+0.24, hd-0.24)

	// Main horizontal steel trunnion axle.
	bs.steel.AddCylinderBetween(
		[3]float64{-hw + 0.06, trunnionY + 0.10, 0},
		[3]float64{hw - 0.06, trunnionY + 0.10, 0},
		0.058, 0.058, 12, true, true,
	)

	// Massive carved oak headstock yoke gripping the bell crown.
	bs.oak.AddBox(-0.74, trunnionY-0.08, -0.22, 0.74, trunnionY+0.34, 0.22)
	bs.oak.AddBox(-0.48, trunnionY+0.34, -0.18, 0.48, trunnionY+0.54, 0.18)

	// Wrought-iron U-straps and bolts clamping yoke to bell.
	for _, bx := range [2]float64{-0.42, 0.42} {
		bs.iron.AddBox(bx-0.045, trunnionY-0.14, -0.25, bx+0.045, trunnionY+0.56, 0.25)
		bs.brass.AddSphere([3]float64{bx, trunnionY + 0.58, 0}, 0.036, 0.036, 0.036, 4, 8)
	}

	// Cast-bronze cathedral bell revolved profile (flared lip, sound bow, waist, shoulder, crown).
	bellLipY := 0.56
	bellH := trunnionY - 0.12 - bellLipY
	profile := [][2]float64{
		{0.74, 0.00},
		{0.70, bellH * 0.08},
		{0.58, bellH * 0.22},
		{0.46, bellH * 0.45},
		{0.42, bellH * 0.72},
		{0.34, bellH * 0.88},
		{0.18, bellH * 0.98},
		{0.08, bellH},
	}
	bs.bronze.AddLathe(0, bellLipY, 0, profile, 28)
	// Decorative brass inscription bands around waist and sound bow.
	bs.brass.AddTorus([3]float64{0, bellLipY + bellH*0.14, 0}, 0.64, 0.022, 28, 8, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, bellLipY + bellH*0.76, 0}, 0.41, 0.020, 24, 8, 0, 0, 0)

	// Internal forged-iron clapper & heavy spherical ball hanging slightly off-center.
	swing := rng.RangeF(-0.08, 0.08)
	bs.iron.AddCylinderBetween(
		[3]float64{0, trunnionY - 0.16, 0},
		[3]float64{swing * 0.6, bellLipY - 0.10, 0},
		0.032, 0.028, 10, true, true,
	)
	bs.iron.AddSphere([3]float64{swing * 0.5, bellLipY + 0.06, 0}, 0.13, 0.14, 0.13, 8, 12)
	bs.copper.AddCylinder(swing*0.5, bellLipY-0.16, 0, 0.04, 0.022, 0.12, 10, true, true)

	// Large spoked wooden/iron ringing wheel mounted on the right end of the axle.
	wheelX := hw - 0.52
	wheelR := 0.86
	bs.oak.AddTorus([3]float64{wheelX, trunnionY + 0.10, 0}, wheelR, 0.055, 28, 8, 0, 0, math.Pi*0.5)
	bs.iron.AddTorus([3]float64{wheelX, trunnionY + 0.10, 0}, wheelR+0.04, 0.022, 28, 6, 0, 0, math.Pi*0.5)
	for i := range 8 {
		ang := float64(i) * math.Pi * 0.25
		bs.oak.AddCylinderBetween(
			[3]float64{wheelX, trunnionY + 0.10, 0},
			[3]float64{wheelX, trunnionY + 0.10 + math.Cos(ang)*wheelR, math.Sin(ang) * wheelR},
			0.026, 0.024, 8, true, true,
		)
	}

	// Warm belfry lantern sconce mounted on the left trestle pier.
	clktAddLantern(bs, [3]float64{-hw + 0.21, trunnionY + 0.24, hd * 0.16}, 0.95)
}

// -----------------------------------------------------------------------------
// 4. pendulum-shaft: Tall gridiron compensated master pendulum with brass
//    lenticular bob, suspension bracket, beat-scale arc & masonry guides.
// -----------------------------------------------------------------------------

func clktBuildPendulumShaft(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.24
	pivotY := h - 0.34

	// Limestone plinth and flanking masonry-and-iron shaft columns.
	bs.stone.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.stone.AddBox(-hw+0.06, plinthH, -hd+0.08, -hw+0.26, h-0.18, hd-0.08)
	bs.stone.AddBox(hw-0.26, plinthH, -hd+0.08, hw-0.06, h-0.18, hd-0.08)
	bs.stone.AddBox(-hw+0.02, h-0.20, -hd+0.04, hw-0.02, h, hd-0.04)

	// Riveted wrought-iron suspension crosshead & knife-edge housing.
	bs.iron.AddBox(-hw+0.22, pivotY-0.08, -0.14, hw-0.22, pivotY+0.12, 0.14)
	bs.bronze.AddBox(-0.18, pivotY-0.12, -0.18, 0.18, pivotY+0.14, 0.18)
	bs.steel.AddBox(-0.08, pivotY-0.22, -0.02, 0.08, pivotY-0.08, 0.02)

	// Pendulum swing angle (deterministic small offset from vertical).
	swing := rng.RangeF(-0.11, 0.11)
	pendLen := pivotY - 0.72
	bobPos := [3]float64{
		math.Sin(swing) * pendLen,
		pivotY - math.Cos(swing)*pendLen,
		0,
	}

	// Gridiron compensated pendulum harp (5 parallel brass and steel rods + crossbars).
	rodOffsets := [5]float64{-0.12, -0.06, 0.0, 0.06, 0.12}
	for i, ro := range rodOffsets {
		topPt := [3]float64{
			ro * math.Cos(swing),
			pivotY - 0.16 - ro*math.Sin(swing),
			0,
		}
		botPt := [3]float64{
			bobPos[0] + ro*math.Cos(swing),
			bobPos[1] - ro*math.Sin(swing),
			0,
		}
		if i%2 == 0 {
			bs.steel.AddCylinderBetween(topPt, botPt, 0.014, 0.014, 8, true, true)
		} else {
			bs.brass.AddCylinderBetween(topPt, botPt, 0.016, 0.016, 8, true, true)
		}
	}
	// Horizontal brass compensator tie bridges along the harp.
	for _, frac := range [3]float64{0.22, 0.55, 0.84} {
		mid := [3]float64{
			math.Sin(swing) * pendLen * frac,
			pivotY - math.Cos(swing)*pendLen*frac,
			0,
		}
		bs.brass.AddRotatedBox(mid, [3]float64{0.32, 0.045, 0.055}, 0, 0, swing)
	}

	// Heavy spun-brass lenticular bob & bottom rating nut.
	bs.brass.AddSphere(bobPos, 0.28, 0.28, 0.11, 10, 20)
	bs.copper.AddTorus(bobPos, 0.27, 0.024, 24, 8, math.Pi*0.5, 0, swing)
	nutPos := [3]float64{
		math.Sin(swing) * (pendLen + 0.34),
		pivotY - math.Cos(swing)*(pendLen+0.34),
		0,
	}
	bs.steel.AddCylinderBetween(bobPos, nutPos, 0.020, 0.018, 8, true, true)
	bs.brass.AddCylinderBetween(
		[3]float64{math.Sin(swing) * (pendLen + 0.28), pivotY - math.Cos(swing)*(pendLen+0.28), 0},
		nutPos,
		0.055, 0.042, 10, true, true,
	)

	// Graduated brass beat-scale arc mounted on the stone plinth below the bob.
	bs.enamel.AddBox(-0.46, plinthH, -0.12, 0.46, plinthH+0.12, 0.12)
	bs.brass.AddBox(-0.42, plinthH+0.12, -0.06, 0.42, plinthH+0.15, 0.06)
	for i := -4; i <= 4; i++ {
		tx := float64(i) * 0.09
		bs.copper.AddBox(tx-0.008, plinthH+0.15, -0.05, tx+0.008, plinthH+0.20, 0.05)
	}

	// Backlit calibration lantern mounted at the lower right plinth.
	clktAddLantern(bs, [3]float64{hw - 0.18, plinthH, hd - 0.18}, 0.85)
}

// -----------------------------------------------------------------------------
// 5. escapement-wheel: Precision Graham deadbeat anchor escapement on an
//    oak-and-iron plinth with spoked brass escape wheel, pallet fork & weight.
// -----------------------------------------------------------------------------

func clktBuildEscapementWheel(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := 0.24
	wheelY := baseH + 0.92
	anchorY := wheelY + 0.64

	// Oak cabinet base with iron corner reinforcement plates.
	bs.stone.AddBox(-hw, 0, -hd, hw, baseH*0.5, hd)
	bs.oak.AddBox(-hw+0.04, baseH*0.5, -hd+0.04, hw-0.04, baseH, hd-0.04)

	// Twin wrought-iron clockmaker stanchion plates (front & back).
	plateZ := [2]float64{-0.26, 0.26}
	for _, pz := range plateZ {
		bs.iron.AddBox(-hw+0.16, baseH, pz-0.035, -hw+0.30, h-0.16, pz+0.035)
		bs.iron.AddBox(hw-0.30, baseH, pz-0.035, hw-0.16, h-0.16, pz+0.035)
		bs.iron.AddBox(-hw+0.14, h-0.20, pz-0.045, hw-0.14, h-0.08, pz+0.045)
		bs.iron.AddBox(-hw+0.24, wheelY-0.06, pz-0.03, hw-0.24, wheelY+0.06, pz+0.03)
	}

	// Spoked brass escape wheel with sharp ratcheted teeth.
	phase := rng.RangeF(0, 0.4)
	clktAddGearZ(&bs.brass, &bs.bronze, [3]float64{-0.08, wheelY, 0}, 0.46, 0.055, 22, 6, phase)
	bs.steel.AddCylinderBetween(
		[3]float64{-0.08, wheelY, plateZ[0] - 0.09},
		[3]float64{-0.08, wheelY, plateZ[1] + 0.09},
		0.034, 0.034, 12, true, true,
	)

	// Overhead pivoted anchor pallet fork engaging the top of the escape wheel.
	bs.bronze.AddCylinderBetween(
		[3]float64{-0.08, anchorY, plateZ[0] - 0.06},
		[3]float64{-0.08, anchorY, plateZ[1] + 0.06},
		0.048, 0.048, 12, true, true,
	)
	// Left & right curved pallet arms with burnished copper pallet nibs.
	bs.steel.AddCylinderBetween([3]float64{-0.08, anchorY, 0}, [3]float64{-0.40, wheelY + 0.34, 0}, 0.026, 0.022, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{-0.08, anchorY, 0}, [3]float64{0.24, wheelY + 0.34, 0}, 0.026, 0.022, 8, true, true)
	bs.copper.AddRotatedBox([3]float64{-0.39, wheelY + 0.30, 0}, [3]float64{0.09, 0.036, 0.058}, 0, 0, -0.55)
	bs.copper.AddRotatedBox([3]float64{0.23, wheelY + 0.30, 0}, [3]float64{0.09, 0.036, 0.058}, 0, 0, 0.55)
	// Vertical crutch arm rising above anchor pivot.
	bs.brass.AddCylinderBetween([3]float64{-0.08, anchorY, 0}, [3]float64{-0.08, h - 0.04, 0}, 0.018, 0.018, 8, true, true)

	// Weight-drive pulley, steel cable, and heavy cylindrical bronze counterweight on the right.
	pulleyX := 0.52
	bs.brass.AddCylinderBetween(
		[3]float64{pulleyX, anchorY - 0.10, -0.05},
		[3]float64{pulleyX, anchorY - 0.10, 0.05},
		0.11, 0.11, 16, true, true,
	)
	bs.steel.AddCylinderBetween(
		[3]float64{pulleyX + 0.09, anchorY - 0.10, 0},
		[3]float64{pulleyX + 0.09, baseH + 0.66, 0},
		0.010, 0.010, 8, true, true,
	)
	bs.bronze.AddCylinder(pulleyX+0.09, baseH+0.12, 0, 0.11, 0.11, 0.52, 16, true, true)
	bs.brass.AddTorus([3]float64{pulleyX + 0.09, baseH + 0.64, 0}, 0.042, 0.012, 12, 6, math.Pi*0.5, 0, 0)

	// Warm horologist's inspection lamp on top crossbeam.
	clktAddLantern(bs, [3]float64{-hw + 0.24, h - 0.08, 0}, 0.85)
}

// -----------------------------------------------------------------------------
// 6. catwalk-bridge: Riveted black wrought-iron clocktower maintenance catwalk
//    with steel grating, truss girders, handrails, stanchions & lantern sconces.
// -----------------------------------------------------------------------------

func clktBuildCatwalkBridge(bs *clktBuilderSet, w, d, h float64, _ *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deckY := h - 1.05
	railTopY := h - 0.04
	railMidY := deckY + 0.52

	// Four stone-and-iron support piers grounding the catwalk flush to y = 0.
	pierX := [2]float64{-hw + 0.24, hw - 0.24}
	pierZ := [2]float64{-hd + 0.14, hd - 0.14}
	for _, px := range pierX {
		bs.stone.AddBox(px-0.18, 0, -hd+0.02, px+0.18, 0.22, hd-0.02)
		for _, pz := range pierZ {
			bs.iron.AddBox(px-0.07, 0.22, pz-0.07, px+0.07, deckY, pz+0.07)
		}
		// Cross-brace X between front and rear legs.
		bs.iron.AddCylinderBetween([3]float64{px, 0.28, pierZ[0]}, [3]float64{px, deckY - 0.10, pierZ[1]}, 0.024, 0.024, 8, true, true)
		bs.iron.AddCylinderBetween([3]float64{px, 0.28, pierZ[1]}, [3]float64{px, deckY - 0.10, pierZ[0]}, 0.024, 0.024, 8, true, true)
	}

	// Longitudinal flanged iron I-beam stringers and diagonal underside truss.
	for _, sz := range [2]float64{-hd + 0.08, hd - 0.08} {
		bs.iron.AddBox(-hw, deckY-0.22, sz-0.05, hw, deckY+0.04, sz+0.05)
		bs.iron.AddBox(-hw, deckY+0.04, sz-0.03, hw, deckY+0.16, sz+0.03) // toe-kick plate
		clktAddRivetRow(&bs.brass, [3]float64{-hw + 0.16, deckY - 0.09, sz + 0.054}, [3]float64{hw - 0.16, deckY - 0.09, sz + 0.054}, 12, 0.016)
	}
	// Slatted steel grating deck planks.
	slats := 18
	for i := range slats {
		x0 := -hw + 0.08 + float64(i)*(w-0.16)/float64(slats)
		x1 := x0 + (w-0.16)/float64(slats)*0.72
		bs.steel.AddBox(x0, deckY-0.02, -hd+0.12, x1, deckY+0.03, hd-0.12)
	}
	// Underside steel cross-ribs.
	for i := range 6 {
		rx := -hw + 0.36 + float64(i)*(w-0.72)/5.0
		bs.iron.AddBox(rx-0.035, deckY-0.20, -hd+0.12, rx+0.035, deckY-0.02, hd-0.12)
	}

	// Vertical stanchion posts and double brass/iron tubular safety handrails.
	posts := 5
	for _, sz := range [2]float64{-hd + 0.08, hd - 0.08} {
		bs.brass.AddCylinderBetween([3]float64{-hw + 0.06, railTopY, sz}, [3]float64{hw - 0.06, railTopY, sz}, 0.024, 0.024, 10, true, true)
		bs.iron.AddCylinderBetween([3]float64{-hw + 0.06, railMidY, sz}, [3]float64{hw - 0.06, railMidY, sz}, 0.018, 0.018, 8, true, true)
		for i := range posts {
			px := -hw + 0.14 + float64(i)*(w-0.28)/float64(posts-1)
			bs.iron.AddBox(px-0.028, deckY+0.02, sz-0.028, px+0.028, railTopY, sz+0.028)
			bs.brass.AddSphere([3]float64{px, railTopY + 0.02, sz}, 0.034, 0.034, 0.034, 4, 8)
		}
	}

	// Twin caged brass lantern sconces at the front corners.
	clktAddLantern(bs, [3]float64{-hw + 0.14, railTopY + 0.04, hd - 0.08}, 0.85)
	clktAddLantern(bs, [3]float64{hw - 0.14, railTopY + 0.04, hd - 0.08}, 0.85)
}

// -----------------------------------------------------------------------------
// 7. chime-console: Clocktower carillon / Westminster chime control console
//    with oak cabinet, brass baton keyboard, pinned chime barrel & reading lamp.
// -----------------------------------------------------------------------------

func clktBuildChimeConsole(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deskY := 0.92
	drumY := 1.44

	// Oiled-oak cabinet carcass with iron corner strapping & foot pedal recess.
	bs.stone.AddBox(-hw, 0, -hd, hw, 0.08, hd)
	bs.oak.AddBox(-hw+0.04, 0.08, -hd+0.04, hw-0.04, deskY, -hd+0.56)
	bs.oak.AddBox(-hw+0.04, 0.08, -hd+0.56, -hw+0.24, deskY, hd-0.04)
	bs.oak.AddBox(hw-0.24, 0.08, -hd+0.56, hw-0.04, deskY, hd-0.04)
	bs.oak.AddBox(-hw+0.02, deskY, -hd+0.02, hw-0.02, deskY+0.08, hd-0.02)

	// Foot pedalboard in the lower knee-well.
	pedals := 8
	for i := range pedals {
		px := -hw + 0.34 + float64(i)*(w-0.68)/float64(pedals-1)
		bs.oak.AddBox(px-0.032, 0.10, -hd+0.58, px+0.032, 0.16, hd-0.08)
		bs.brass.AddBox(px-0.024, 0.16, hd-0.20, px+0.024, 0.18, hd-0.09)
	}

	// Two staggered rows of brass carillon baton levers on the console desk.
	batons := 10
	for i := range batons {
		bx := -hw + 0.24 + float64(i)*(w-0.48)/float64(batons-1)
		dip := rng.RangeF(-0.02, 0.02)
		bs.brass.AddCylinderBetween([3]float64{bx, deskY + 0.14, 0.02}, [3]float64{bx, deskY + 0.16 + dip, hd - 0.12}, 0.018, 0.016, 8, true, true)
		bs.oak.AddSphere([3]float64{bx, deskY + 0.16 + dip, hd - 0.10}, 0.024, 0.024, 0.032, 4, 6)
		if i%2 == 0 {
			bs.copper.AddCylinderBetween([3]float64{bx, deskY + 0.26, -0.10}, [3]float64{bx, deskY + 0.28, hd - 0.28}, 0.016, 0.014, 8, true, true)
		}
	}

	// Upper wrought-iron frame holding the pinned brass Westminster chime barrel.
	bs.iron.AddBox(-hw+0.12, deskY+0.08, -hd+0.10, -hw+0.24, h-0.12, -hd+0.44)
	bs.iron.AddBox(hw-0.24, deskY+0.08, -hd+0.10, hw-0.12, h-0.12, -hd+0.44)
	bs.iron.AddBox(-hw+0.10, h-0.16, -hd+0.08, hw-0.10, h-0.04, -hd+0.46)

	// Pinned brass music-barrel cylinder & striker hammers.
	bs.brass.AddCylinderBetween(
		[3]float64{-hw + 0.26, drumY, -hd + 0.28},
		[3]float64{hw - 0.26, drumY, -hd + 0.28},
		0.20, 0.20, 22, true, true,
	)
	bs.steel.AddCylinderBetween(
		[3]float64{-hw + 0.06, drumY, -hd + 0.28},
		[3]float64{hw - 0.06, drumY, -hd + 0.28},
		0.032, 0.032, 10, true, true,
	)
	// Drum pins & vertical brass bell-pull linkage rods.
	for i := range 8 {
		rx := -hw + 0.34 + float64(i)*(w-0.68)/7.0
		bs.copper.AddSphere([3]float64{rx, drumY + 0.21, -hd + 0.28}, 0.020, 0.020, 0.020, 4, 6)
		bs.steel.AddCylinder(rx, deskY+0.10, -hd+0.14, 0.010, 0.010, h-deskY-0.14, 6, true, true)
	}

	// Twin tempo/chime pressure dials and warm brass reading lamp.
	for _, gx := range [2]float64{-0.32, 0.32} {
		bs.brass.AddCylinderBetween([3]float64{gx, h - 0.10, -hd + 0.44}, [3]float64{gx, h - 0.10, -hd + 0.52}, 0.10, 0.10, 14, true, true)
		bs.enamel.AddCylinderBetween([3]float64{gx, h - 0.10, -hd + 0.515}, [3]float64{gx, h - 0.10, -hd + 0.525}, 0.08, 0.08, 12, false, true)
	}
	clktAddLantern(bs, [3]float64{0, h - 0.04, -hd + 0.28}, 0.88)
}

// -----------------------------------------------------------------------------
// 8. clocktower-belfry: Assembled multi-bay steampunk clocktower belfry chamber
//    combining masonry floor & corner piers with all major horology props.
// -----------------------------------------------------------------------------

func clktBuildClocktowerBelfry(bs *clktBuilderSet, w, d, h float64, rng *clktRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.22
	pierW := 0.58

	// Flagstone masonry belfry floor deck.
	bs.stone.AddBox(-hw, 0, -hd, hw, floorH, hd)

	// Four corner Gothic limestone piers & upper stone perimeter cornice.
	for _, sx := range [2]float64{-hw + pierW*0.5, hw - pierW*0.5} {
		for _, sz := range [2]float64{-hd + pierW*0.5, hd - pierW*0.5} {
			bs.stone.AddBox(sx-pierW*0.5, floorH, sz-pierW*0.5, sx+pierW*0.5, h-0.30, sz+pierW*0.5)
			bs.iron.AddBox(sx-pierW*0.52, floorH+1.80, sz-pierW*0.52, sx+pierW*0.52, floorH+1.94, sz+pierW*0.52)
		}
	}
	// Rear limestone wall framing the giant backlit clockface dial.
	bs.stone.AddBox(-hw+pierW, floorH, -hd, hw-pierW, floorH+1.20, -hd+0.36)
	bs.stone.AddBox(-hw, h-0.32, -hd, hw, h, -hd+0.54)
	bs.stone.AddBox(-hw, h-0.32, hd-0.54, hw, h, hd)
	bs.stone.AddBox(-hw, h-0.32, -hd+0.54, -hw+0.54, h, hd-0.54)
	bs.stone.AddBox(hw-0.54, h-0.32, -hd+0.54, hw, h, hd-0.54)

	// Heavy oak overhead belfry crossbeams supporting the bell yoke.
	bs.oak.AddBox(-hw+0.40, h-0.56, -0.58, hw-0.40, h-0.30, -0.26)
	bs.oak.AddBox(-hw+0.40, h-0.56, 0.26, hw-0.40, h-0.30, 0.58)

	// 1. Giant backlit clockface dial set into the rear masonry bay.
	var dial clktBuilderSet
	clktBuildClockfaceDial(&dial, 3.20, 0.68, 3.40, rng)
	clktAppendSet(bs, &dial, [3]float64{0, floorH + 1.15, -hd + 0.56}, 0, 0, 0, 1.0)

	// 2. Monumental gear train frame in the center of the belfry deck.
	var gears clktBuilderSet
	clktBuildGearTrainFrame(&gears, 2.60, 1.40, 2.85, rng)
	clktAppendSet(bs, &gears, [3]float64{-0.20, floorH, 0.15}, 0, 0, 0, 0.92)

	// 3. Overhead belfry bell & oak yoke mounted in the upper right bay.
	var bell clktBuilderSet
	clktBuildBelfryBellYoke(&bell, 2.80, 2.10, 3.10, rng)
	clktAppendSet(bs, &bell, [3]float64{2.15, floorH + 2.60, -0.10}, 0, 0, 0, 0.78)

	// 4. Tall gridiron pendulum shaft flanking the left side of the gear train.
	var pend clktBuilderSet
	clktBuildPendulumShaft(&pend, 1.45, 0.88, 3.80, rng)
	clktAppendSet(bs, &pend, [3]float64{-2.75, floorH, -0.40}, 0, math.Pi*0.22, 0, 0.92)

	// 5. Precision escapement wheel assembly on the right deck.
	var esc clktBuilderSet
	clktBuildEscapementWheel(&esc, 1.65, 1.05, 2.30, rng)
	clktAppendSet(bs, &esc, [3]float64{2.55, floorH, 1.15}, 0, -math.Pi*0.28, 0, 0.88)

	// 6. Elevated wrought-iron catwalk bridge along the front inspection gallery.
	var catwalk clktBuilderSet
	clktBuildCatwalkBridge(&catwalk, 4.40, 1.45, 2.15, rng)
	clktAppendSet(bs, &catwalk, [3]float64{0.0, floorH, hd - 1.25}, 0, 0, 0, 0.94)

	// 7. Carillon chime console at the left-front operator station.
	var console clktBuilderSet
	clktBuildChimeConsole(&console, 1.95, 1.15, 1.95, rng)
	clktAppendSet(bs, &console, [3]float64{-2.45, floorH, 1.85}, 0, 0.42, 0, 0.86)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with clocktower belfry lighting
// -----------------------------------------------------------------------------

// BuildClocktowerSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated clocktower prop GLB asset under style-matched atmospheric lighting.
func BuildClocktowerSceneDoc(glbRelPath string, report ClocktowerReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.50
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.20, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := clktLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := clktResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = clktResolveStyle(DefaultClocktowerStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.32)

	modelID := "clocktower_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    clktRoundF32(camX),
			Y:    clktRoundF32(camY),
			PosZ: clktRoundF32(camZ),
			RotX: clktRoundF32(camPitch),
			RotY: clktRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "belfry_key",
			Name: "Belfry Key Light",
			X:    clktRoundF32(cx - dist*0.58),
			Y:    clktRoundF32(cy + dist*1.12),
			PosZ: clktRoundF32(cz + dist*0.64),
			RotX: -0.64,
			RotY: -0.56,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "belfry_fill",
			Name: "Belfry Fill Light",
			X:    clktRoundF32(cx + spanX*0.72),
			Y:    clktRoundF32(max(2.0, spanY*0.86)),
			PosZ: clktRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     clktRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Clocktower " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Clocktower - " + report.Type,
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
				HeightFalloff: 0.12,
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

// BuildClocktowerSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated clocktower asset.
func BuildClocktowerSceneYAML(glbRelPath string, report ClocktowerReport) ([]byte, error) {
	doc := BuildClocktowerSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate clocktower scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode clocktower scene: %w", err)
	}
	return raw, nil
}

func clktLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(clktClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func clktRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
