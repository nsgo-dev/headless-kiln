package scenebroadcastgen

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

// Supported procedural retro radio and TV broadcast studio prop presets for BuildBroadcast.
const (
	BroadcastTypeMixingConsole  = "mixing-console"
	BroadcastTypeBoomMicDesk    = "boom-mic-desk"
	BroadcastTypeReelToReel     = "reel-to-reel"
	BroadcastTypeStudioCamera   = "studio-camera"
	BroadcastTypeOnAirSign      = "on-air-sign"
	BroadcastTypeAcousticPanel  = "acoustic-panel"
	BroadcastTypeMonitorWall    = "monitor-wall"
	BroadcastTypeBroadcastBooth = "broadcast-booth"
)

// Supported material and studio lighting styles for BuildBroadcast.
const (
	BroadcastStyleAnalogWalnut  = "analog-walnut"
	BroadcastStyleNewsroomSteel = "newsroom-steel"
	BroadcastStylePirateRadio   = "pirate-radio"
	BroadcastStyleNeonSynth     = "neon-synth"
)

// Defaults for procedural retro broadcast studio prop generation.
const (
	DefaultBroadcastType  = BroadcastTypeMixingConsole
	DefaultBroadcastStyle = BroadcastStyleAnalogWalnut
	DefaultBroadcastSeed  = int64(1)
)

// BroadcastTypes returns all 8 supported broadcast studio prop presets in canonical order.
func BroadcastTypes() []string {
	return []string{
		BroadcastTypeMixingConsole,
		BroadcastTypeBoomMicDesk,
		BroadcastTypeReelToReel,
		BroadcastTypeStudioCamera,
		BroadcastTypeOnAirSign,
		BroadcastTypeAcousticPanel,
		BroadcastTypeMonitorWall,
		BroadcastTypeBroadcastBooth,
	}
}

// BroadcastStyles returns all 4 supported broadcast studio styles in canonical order.
func BroadcastStyles() []string {
	return []string{
		BroadcastStyleAnalogWalnut,
		BroadcastStyleNewsroomSteel,
		BroadcastStylePirateRadio,
		BroadcastStyleNeonSynth,
	}
}

// BroadcastOptions configures procedural retro radio and TV broadcast studio
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type BroadcastOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BroadcastReport summarizes a generated procedural broadcast studio prop asset.
type BroadcastReport struct {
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

type brdcDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func brdcDefaultDims(preset string) (brdcDefaults, bool) {
	switch preset {
	case BroadcastTypeMixingConsole:
		return brdcDefaults{Width: 2.40, Depth: 1.25, Height: 1.22}, true
	case BroadcastTypeBoomMicDesk:
		return brdcDefaults{Width: 1.85, Depth: 0.98, Height: 1.62}, true
	case BroadcastTypeReelToReel:
		return brdcDefaults{Width: 0.92, Depth: 0.66, Height: 1.64}, true
	case BroadcastTypeStudioCamera:
		return brdcDefaults{Width: 1.12, Depth: 1.48, Height: 1.86}, true
	case BroadcastTypeOnAirSign:
		return brdcDefaults{Width: 1.08, Depth: 0.44, Height: 1.68}, true
	case BroadcastTypeAcousticPanel:
		return brdcDefaults{Width: 1.60, Depth: 0.44, Height: 2.16}, true
	case BroadcastTypeMonitorWall:
		return brdcDefaults{Width: 2.95, Depth: 0.80, Height: 2.18}, true
	case BroadcastTypeBroadcastBooth:
		return brdcDefaults{Width: 7.40, Depth: 6.60, Height: 3.15}, true
	default:
		return brdcDefaults{}, false
	}
}

type brdcStyleSpec struct {
	consoleRGB    [3]float32
	consoleRgh    float32
	consoleMet    float32
	aluminumRGB   [3]float32
	aluminumRgh   float32
	aluminumMet   float32
	walnutRGB     [3]float32
	walnutRgh     float32
	foamRGB       [3]float32
	foamRgh       float32
	chromeRGB     [3]float32
	chromeRgh     float32
	glassRGB      [3]float32
	tapeRGB       [3]float32
	onAirRGB      [3]float32
	onAirGain     float32
	vuRGB         [3]float32
	vuGain        float32
	crtRGB        [3]float32
	crtGain       float32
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

func brdcResolveStyle(name string) (string, brdcStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBroadcastStyle
	}
	switch s {
	case BroadcastStyleAnalogWalnut:
		return s, brdcStyleSpec{
			consoleRGB:    [3]float32{0.12, 0.12, 0.13},
			consoleRgh:    0.46,
			consoleMet:    0.56,
			aluminumRGB:   [3]float32{0.78, 0.79, 0.80},
			aluminumRgh:   0.26,
			aluminumMet:   0.88,
			walnutRGB:     [3]float32{0.38, 0.21, 0.11},
			walnutRgh:     0.42,
			foamRGB:       [3]float32{0.15, 0.14, 0.14},
			foamRgh:       0.92,
			chromeRGB:     [3]float32{0.86, 0.87, 0.88},
			chromeRgh:     0.15,
			glassRGB:      [3]float32{0.78, 0.88, 0.90},
			tapeRGB:       [3]float32{0.10, 0.08, 0.07},
			onAirRGB:      [3]float32{0.98, 0.14, 0.12},
			onAirGain:     5.2,
			vuRGB:         [3]float32{1.00, 0.74, 0.28},
			vuGain:        3.6,
			crtRGB:        [3]float32{0.92, 0.72, 0.36},
			crtGain:       2.8,
			skyZenith:     "#141012",
			skyHorizon:    "#362820",
			skyGround:     "#120e0c",
			fogColor:      "#261d18",
			keyHex:        "#ffe4bc",
			fillHex:       "#b07c52",
			ambientHex:    "#443328",
			keyIntensity:  2.20,
			fillIntensity: 0.95,
			ambientInt:    0.38,
			iblInt:        0.48,
			fogDensity:    0.0028,
		}, nil
	case BroadcastStyleNewsroomSteel:
		return s, brdcStyleSpec{
			consoleRGB:    [3]float32{0.16, 0.18, 0.22},
			consoleRgh:    0.40,
			consoleMet:    0.66,
			aluminumRGB:   [3]float32{0.84, 0.86, 0.89},
			aluminumRgh:   0.22,
			aluminumMet:   0.92,
			walnutRGB:     [3]float32{0.28, 0.32, 0.38},
			walnutRgh:     0.38,
			foamRGB:       [3]float32{0.14, 0.17, 0.22},
			foamRgh:       0.90,
			chromeRGB:     [3]float32{0.90, 0.92, 0.95},
			chromeRgh:     0.14,
			glassRGB:      [3]float32{0.76, 0.88, 0.96},
			tapeRGB:       [3]float32{0.09, 0.10, 0.12},
			onAirRGB:      [3]float32{1.00, 0.18, 0.18},
			onAirGain:     5.6,
			vuRGB:         [3]float32{0.96, 0.86, 0.56},
			vuGain:        3.2,
			crtRGB:        [3]float32{0.44, 0.82, 1.00},
			crtGain:       3.4,
			skyZenith:     "#0e1624",
			skyHorizon:    "#28384e",
			skyGround:     "#10141c",
			fogColor:      "#1e2a3a",
			keyHex:        "#e4f0ff",
			fillHex:       "#6c94c2",
			ambientHex:    "#2e3d52",
			keyIntensity:  2.40,
			fillIntensity: 1.05,
			ambientInt:    0.42,
			iblInt:        0.54,
			fogDensity:    0.0022,
		}, nil
	case BroadcastStylePirateRadio:
		return s, brdcStyleSpec{
			consoleRGB:    [3]float32{0.15, 0.16, 0.13},
			consoleRgh:    0.58,
			consoleMet:    0.48,
			aluminumRGB:   [3]float32{0.64, 0.58, 0.44},
			aluminumRgh:   0.38,
			aluminumMet:   0.82,
			walnutRGB:     [3]float32{0.26, 0.19, 0.12},
			walnutRgh:     0.64,
			foamRGB:       [3]float32{0.18, 0.15, 0.12},
			foamRgh:       0.95,
			chromeRGB:     [3]float32{0.72, 0.68, 0.58},
			chromeRgh:     0.26,
			glassRGB:      [3]float32{0.74, 0.80, 0.72},
			tapeRGB:       [3]float32{0.12, 0.10, 0.08},
			onAirRGB:      [3]float32{0.96, 0.28, 0.08},
			onAirGain:     4.8,
			vuRGB:         [3]float32{0.94, 0.68, 0.22},
			vuGain:        3.4,
			crtRGB:        [3]float32{0.34, 0.92, 0.48},
			crtGain:       3.2,
			skyZenith:     "#10120c",
			skyHorizon:    "#2b281c",
			skyGround:     "#0e0d0a",
			fogColor:      "#222016",
			keyHex:        "#f2d89c",
			fillHex:       "#6c8058",
			ambientHex:    "#363424",
			keyIntensity:  1.95,
			fillIntensity: 0.85,
			ambientInt:    0.34,
			iblInt:        0.42,
			fogDensity:    0.0038,
		}, nil
	case BroadcastStyleNeonSynth:
		return s, brdcStyleSpec{
			consoleRGB:    [3]float32{0.11, 0.09, 0.16},
			consoleRgh:    0.34,
			consoleMet:    0.68,
			aluminumRGB:   [3]float32{0.70, 0.72, 0.82},
			aluminumRgh:   0.20,
			aluminumMet:   0.92,
			walnutRGB:     [3]float32{0.22, 0.12, 0.26},
			walnutRgh:     0.36,
			foamRGB:       [3]float32{0.13, 0.10, 0.18},
			foamRgh:       0.88,
			chromeRGB:     [3]float32{0.84, 0.86, 0.96},
			chromeRgh:     0.12,
			glassRGB:      [3]float32{0.74, 0.78, 0.96},
			tapeRGB:       [3]float32{0.08, 0.06, 0.11},
			onAirRGB:      [3]float32{1.00, 0.12, 0.48},
			onAirGain:     6.2,
			vuRGB:         [3]float32{1.00, 0.62, 0.18},
			vuGain:        4.4,
			crtRGB:        [3]float32{0.22, 0.92, 0.96},
			crtGain:       4.6,
			skyZenith:     "#090616",
			skyHorizon:    "#2a1444",
			skyGround:     "#0a0712",
			fogColor:      "#1d1032",
			keyHex:        "#e0ccff",
			fillHex:       "#ff4898",
			ambientHex:    "#2c1c48",
			keyIntensity:  1.85,
			fillIntensity: 1.18,
			ambientInt:    0.32,
			iblInt:        0.44,
			fogDensity:    0.0036,
		}, nil
	default:
		return "", brdcStyleSpec{}, fmt.Errorf("scene: unsupported broadcast style %q (want one of: %s)", name, strings.Join(BroadcastStyles(), ", "))
	}
}

type brdcResolvedOpts struct {
	preset  string
	style   string
	palette brdcStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims brdcDefaults
	seed    int64
}

func brdcIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func brdcResolveOptions(opts BroadcastOptions) (brdcResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBroadcastType
	}
	defs, ok := brdcDefaultDims(preset)
	if !ok {
		return brdcResolvedOpts{}, fmt.Errorf("scene: unsupported broadcast type %q (want one of: %s)", opts.Type, strings.Join(BroadcastTypes(), ", "))
	}

	styleName, pal, err := brdcResolveStyle(opts.Style)
	if err != nil {
		return brdcResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !brdcIsPosFinite(w) {
		return brdcResolvedOpts{}, fmt.Errorf("scene: broadcast width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !brdcIsPosFinite(d) {
		return brdcResolvedOpts{}, fmt.Errorf("scene: broadcast depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !brdcIsPosFinite(h) {
		return brdcResolvedOpts{}, fmt.Errorf("scene: broadcast height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBroadcastSeed
	}

	return brdcResolvedOpts{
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

// brdcRNG is a deterministic xorshift64* PRNG for broadcast studio prop generation.
type brdcRNG struct {
	state uint64
}

func brdcNewRNG(seed int64) *brdcRNG {
	s := uint64(seed) ^ 0x4252444353545544
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &brdcRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *brdcRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *brdcRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *brdcRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// brdcMeshBuilder accumulates geometry for one PBR material slot.
type brdcMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type brdcBuilderSet struct {
	console  brdcMeshBuilder
	aluminum brdcMeshBuilder
	walnut   brdcMeshBuilder
	foam     brdcMeshBuilder
	chrome   brdcMeshBuilder
	glass    brdcMeshBuilder
	tape     brdcMeshBuilder
	onAir    brdcMeshBuilder
	vu       brdcMeshBuilder
	crt      brdcMeshBuilder
}

func (bs *brdcBuilderSet) AllBuilders() []*brdcMeshBuilder {
	return []*brdcMeshBuilder{
		&bs.console,
		&bs.aluminum,
		&bs.walnut,
		&bs.foam,
		&bs.chrome,
		&bs.glass,
		&bs.tape,
		&bs.onAir,
		&bs.vu,
		&bs.crt,
	}
}

func brdcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func brdcVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func brdcVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func brdcVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func brdcVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func brdcVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func brdcVecNorm(a [3]float64) [3]float64 {
	l := brdcVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func brdcToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func brdcRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func brdcPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *brdcMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := brdcVecSub(c, a)
	ac := brdcVecSub(d, a)
	cr := brdcVecCross(ab, ac)
	if brdcVecLen(cr) < 1e-12 {
		return
	}
	n := brdcVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := brdcToVec3(n)
	b.Pos = append(b.Pos, brdcToVec3(a), brdcToVec3(c), brdcToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, brdcPlanarUV(a, n, uvScale), brdcPlanarUV(c, n, uvScale), brdcPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *brdcMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := brdcVecSub(c, a)
	ad := brdcVecSub(e, a)
	cr := brdcVecCross(ab, ad)
	if brdcVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := brdcVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := brdcToVec3(n)
	b.Pos = append(b.Pos, brdcToVec3(a), brdcToVec3(c), brdcToVec3(d), brdcToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		brdcPlanarUV(a, n, uvScale),
		brdcPlanarUV(c, n, uvScale),
		brdcPlanarUV(d, n, uvScale),
		brdcPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *brdcMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *brdcMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return brdcVecAdd(center, brdcRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *brdcMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := brdcVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := brdcVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, brdcToVec3(p00), brdcToVec3(p01), brdcToVec3(p11), brdcToVec3(p10))
			b.Nrm = append(b.Nrm, brdcToVec3(n0), brdcToVec3(n0), brdcToVec3(n1), brdcToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *brdcMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := brdcVecSub(c, a)
	length := brdcVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := brdcVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := brdcVecNorm(brdcVecCross(ref, dir))
	vAxis := brdcVecNorm(brdcVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return brdcVecAdd(origin, brdcVecAdd(brdcVecScale(uAxis, r*ca), brdcVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := brdcVecAdd(brdcVecScale(uAxis, ca), brdcVecScale(vAxis, sa))
		return brdcVecNorm(brdcVecAdd(brdcVecScale(rad, nRadial), brdcVecScale(dir, nAxial)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		p00 := pt(a, rBot, a0)
		p10 := pt(a, rBot, a1)
		p11 := pt(c, rTop, a1)
		p01 := pt(c, rTop, a0)

		n0 := nrm(a0)
		n1 := nrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, brdcToVec3(p00), brdcToVec3(p10), brdcToVec3(p11), brdcToVec3(p01))
			b.Nrm = append(b.Nrm, brdcToVec3(n0), brdcToVec3(n1), brdcToVec3(n1), brdcToVec3(n0))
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

func (b *brdcMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return brdcVecNorm([3]float64{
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
				b.Pos = append(b.Pos, brdcToVec3(p00), brdcToVec3(p01), brdcToVec3(p11), brdcToVec3(p10))
				b.Nrm = append(b.Nrm,
					brdcToVec3(nrm(phi0, th0)),
					brdcToVec3(nrm(phi0, th1)),
					brdcToVec3(nrm(phi1, th1)),
					brdcToVec3(nrm(phi1, th0)),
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

func (b *brdcMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := brdcVecAdd(center, brdcRotEuler(lp, rx, ry, rz))
		n := brdcVecNorm(brdcRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, brdcToVec3(p00), brdcToVec3(p01), brdcToVec3(p11), brdcToVec3(p10))
			b.Nrm = append(b.Nrm, brdcToVec3(n00), brdcToVec3(n01), brdcToVec3(n11), brdcToVec3(n10))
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

func (b *brdcMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := brdcVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = brdcToVec3(n)
		}
	}
}

func (b *brdcMeshBuilder) InternalAppendFrom(src *brdcMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := brdcVecAdd(offset, brdcRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := brdcVecNorm(brdcRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, brdcToVec3(pr))
		b.Nrm = append(b.Nrm, brdcToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func brdcAppendSet(dst, src *brdcBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func brdcSetBoundsY(bs *brdcBuilderSet) (float64, float64) {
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

// BuildBroadcast generates a deterministic procedural retro radio and TV broadcast
// studio prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildBroadcast(opts BroadcastOptions) (*scenemodel.Built, BroadcastReport, error) {
	norm, err := brdcResolveOptions(opts)
	if err != nil {
		return nil, BroadcastReport{}, err
	}

	rng := brdcNewRNG(norm.seed)
	var bs brdcBuilderSet

	switch norm.preset {
	case BroadcastTypeMixingConsole:
		brdcBuildMixingConsole(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeBoomMicDesk:
		brdcBuildBoomMicDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeReelToReel:
		brdcBuildReelToReel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeStudioCamera:
		brdcBuildStudioCamera(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeOnAirSign:
		brdcBuildOnAirSign(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeAcousticPanel:
		brdcBuildAcousticPanel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeMonitorWall:
		brdcBuildMonitorWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BroadcastTypeBroadcastBooth:
		brdcBuildBroadcastBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := brdcSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type brdcSlot struct {
		name         string
		builder      *brdcMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []brdcSlot{
		{
			name:      "console_matte",
			builder:   &bs.console,
			color:     math3d.Vec4{X: pal.consoleRGB[0], Y: pal.consoleRGB[1], Z: pal.consoleRGB[2], W: 1.0},
			roughness: pal.consoleRgh,
			metallic:  pal.consoleMet,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: pal.aluminumRgh,
			metallic:  pal.aluminumMet,
		},
		{
			name:      "studio_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: pal.walnutRgh,
			metallic:  0.04,
		},
		{
			name:      "acoustic_foam",
			builder:   &bs.foam,
			color:     math3d.Vec4{X: pal.foamRGB[0], Y: pal.foamRGB[1], Z: pal.foamRGB[2], W: 1.0},
			roughness: pal.foamRgh,
			metallic:  0.00,
		},
		{
			name:      "mic_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: pal.chromeRgh,
			metallic:  0.95,
		},
		{
			name:         "lens_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.05,
			metallic:     0.06,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "tape_ribbon",
			builder:   &bs.tape,
			color:     math3d.Vec4{X: pal.tapeRGB[0], Y: pal.tapeRGB[1], Z: pal.tapeRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.14,
		},
		{
			name:      "on_air_crimson",
			builder:   &bs.onAir,
			color:     math3d.Vec4{X: pal.onAirRGB[0], Y: pal.onAirRGB[1], Z: pal.onAirRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.onAirRGB[0] * pal.onAirGain,
				Y: pal.onAirRGB[1] * pal.onAirGain,
				Z: pal.onAirRGB[2] * pal.onAirGain,
			},
		},
		{
			name:      "vu_amber",
			builder:   &bs.vu,
			color:     math3d.Vec4{X: pal.vuRGB[0], Y: pal.vuRGB[1], Z: pal.vuRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.vuRGB[0] * pal.vuGain,
				Y: pal.vuRGB[1] * pal.vuGain,
				Z: pal.vuRGB[2] * pal.vuGain,
			},
		},
		{
			name:      "crt_display",
			builder:   &bs.crt,
			color:     math3d.Vec4{X: pal.crtRGB[0], Y: pal.crtRGB[1], Z: pal.crtRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.06,
			emissive: math3d.Vec3{
				X: pal.crtRGB[0] * pal.crtGain,
				Y: pal.crtRGB[1] * pal.crtGain,
				Z: pal.crtRGB[2] * pal.crtGain,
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
			return nil, BroadcastReport{}, fmt.Errorf("scene: broadcast %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BroadcastReport{}, fmt.Errorf("scene: broadcast %q produced no geometry", norm.preset)
	}

	nodeName := "broadcast_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BroadcastReport{}, err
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

	report := BroadcastReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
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
// Shared sub-component helpers
// -----------------------------------------------------------------------------

// brdcAddVUMeter places a recessed brushed-aluminum VU meter housing with warm
// amber glowing dial, needle bar, and protective cover glass facing +Z.
func brdcAddVUMeter(bs *brdcBuilderSet, center [3]float64, width, height, depth, needleAngle float64) {
	hx, hy, hz := width*0.5, height*0.5, depth*0.5
	// Aluminum bezel surround (4 sides).
	frameT := min(width, height) * 0.11
	bs.aluminum.AddBox(center[0]-hx, center[1]-hy, center[2]-hz, center[0]+hx, center[1]-hy+frameT, center[2]+hz)
	bs.aluminum.AddBox(center[0]-hx, center[1]+hy-frameT, center[2]-hz, center[0]+hx, center[1]+hy, center[2]+hz)
	bs.aluminum.AddBox(center[0]-hx, center[1]-hy+frameT, center[2]-hz, center[0]-hx+frameT, center[1]+hy-frameT, center[2]+hz)
	bs.aluminum.AddBox(center[0]+hx-frameT, center[1]-hy+frameT, center[2]-hz, center[0]+hx, center[1]+hy-frameT, center[2]+hz)
	// Warm amber glowing meter face.
	bs.vu.AddBox(center[0]-hx+frameT, center[1]-hy+frameT, center[2]-hz, center[0]+hx-frameT, center[1]+hy-frameT, center[2]+hz*0.25)
	// Pivoting meter needle bar.
	needlePivot := [3]float64{center[0], center[1] - hy + frameT*1.3, center[2] + hz*0.48}
	needleLen := height * 0.62
	needleTip := [3]float64{
		needlePivot[0] + needleLen*math.Sin(needleAngle),
		needlePivot[1] + needleLen*math.Cos(needleAngle),
		needlePivot[2],
	}
	bs.console.AddCylinderBetween(needlePivot, needleTip, 0.0025, 0.0018, 5, true, true)
	// Protective glass pane.
	bs.glass.AddBox(center[0]-hx+frameT, center[1]-hy+frameT, center[2]+hz*0.72, center[0]+hx-frameT, center[1]+hy-frameT, center[2]+hz*0.92)
}

// brdcAddTapeReel places a spoked brushed-aluminum NAB tape reel with wound
// magnetic tape pack oriented perpendicular to the Z axis (facing +Z).
func brdcAddTapeReel(bs *brdcBuilderSet, center [3]float64, outerR, tapeFill float64, spinAngle float64) {
	flangeZ := 0.018
	// Rear and front brushed aluminum flanges (outer ring + hub + 3 wide spokes).
	for _, dz := range []float64{-flangeZ, flangeZ} {
		fc := [3]float64{center[0], center[1], center[2] + dz}
		bs.aluminum.AddTorus(fc, outerR, 0.007, 24, 6, math.Pi/2, 0, 0)
		bs.aluminum.AddCylinderBetween(
			[3]float64{fc[0], fc[1], fc[2] - 0.004},
			[3]float64{fc[0], fc[1], fc[2] + 0.004},
			outerR*0.28, outerR*0.28, 14, true, true,
		)
		for s := range 3 {
			ang := spinAngle + 2.0*math.Pi*float64(s)/3.0
			midR := outerR * 0.62
			sc := [3]float64{fc[0] + midR*math.Cos(ang), fc[1] + midR*math.Sin(ang), fc[2]}
			bs.aluminum.AddOrientedBox(sc, outerR*0.72, outerR*0.18, 0.005, 0, 0, ang)
		}
	}
	// Wound dark magnetic tape pack between the flanges.
	tapeR := outerR * brdcClamp(tapeFill, 0.36, 0.90)
	bs.tape.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - flangeZ*0.78},
		[3]float64{center[0], center[1], center[2] + flangeZ*0.78},
		tapeR, tapeR, 20, true, true,
	)
	// Center chrome NAB locking trident spindle.
	bs.chrome.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - flangeZ - 0.01},
		[3]float64{center[0], center[1], center[2] + flangeZ + 0.022},
		outerR*0.11, outerR*0.09, 10, true, true,
	)
}

// brdcAddHeadphones places a pair of studio monitor headphones resting flat at baseY.
func brdcAddHeadphones(bs *brdcBuilderSet, center [3]float64, yaw float64) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return brdcVecAdd(center, brdcRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0))
	}
	// Left & right ear cups with chrome yokes and foam earpads.
	for _, sx := range []float64{-1, 1} {
		cupC := pt(sx*0.075, 0.036, 0.035)
		bs.console.AddSphere(cupC, 0.044, 0.032, 0.048, 6, 10)
		bs.foam.AddTorus(pt(sx*0.062, 0.036, 0.035), 0.036, 0.012, 12, 5, 0, yaw, math.Pi/2)
		bs.chrome.AddCylinderBetween(cupC, pt(sx*0.088, 0.042, -0.025), 0.004, 0.004, 5, true, true)
	}
	// Arched padded headband resting on the desk behind the cups.
	segs := 10
	for i := range segs {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := -math.Pi*0.48 + t0*math.Pi*0.96
		a1 := -math.Pi*0.48 + t1*math.Pi*0.96
		p0 := pt(0.092*math.Sin(a0), 0.026+0.012*math.Cos(a0), -0.025-0.085*math.Cos(a0))
		p1 := pt(0.092*math.Sin(a1), 0.026+0.012*math.Cos(a1), -0.025-0.085*math.Cos(a1))
		bs.tape.AddCylinderBetween(p0, p1, 0.012, 0.012, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: mixing-console (Analog radio/TV broadcast mixing desk)
// -----------------------------------------------------------------------------

func brdcBuildMixingConsole(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.48
	deskY := 0.76
	frontZ := d * 0.46
	rearZ := -d * 0.46

	// 1. Slanted matte-black steel pedestal A-frame legs with rubber feet & crossbar.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (halfW - 0.16)
		// Weighted floor runners resting flush at y = 0.
		bs.tape.AddBox(lx-0.055, 0, rearZ+0.08, lx+0.055, 0.025, frontZ-0.08)
		bs.console.AddBox(lx-0.045, 0.025, rearZ+0.10, lx+0.045, 0.075, frontZ-0.10)
		// Angled front & rear steel leg struts.
		bs.console.AddCylinderBetween([3]float64{lx, 0.06, frontZ - 0.16}, [3]float64{lx, deskY, frontZ - 0.30}, 0.036, 0.032, 8, true, true)
		bs.console.AddCylinderBetween([3]float64{lx, 0.06, rearZ + 0.16}, [3]float64{lx, deskY + 0.08, rearZ + 0.22}, 0.038, 0.034, 8, true, true)
		// Side horizontal brace.
		bs.console.AddCylinderBetween([3]float64{lx, 0.36, rearZ + 0.18}, [3]float64{lx, 0.36, frontZ - 0.22}, 0.024, 0.024, 6, true, true)
	}
	// Structural rear modesty beam & chrome tubular footrest bar.
	bs.console.AddBox(-halfW+0.16, deskY-0.22, rearZ+0.18, halfW-0.16, deskY-0.04, rearZ+0.26)
	bs.chrome.AddCylinderBetween([3]float64{-halfW + 0.16, 0.20, frontZ - 0.24}, [3]float64{halfW - 0.16, 0.20, frontZ - 0.24}, 0.018, 0.018, 8, true, true)

	// 2. Main console chassis, sloped control deck, and warm walnut side cheeks.
	deckSlope := 0.20 // gentle tilt toward operator (+Z)
	deckH := 0.16
	bs.console.AddBox(-halfW+0.06, deskY-0.05, rearZ+0.04, halfW-0.06, deskY+0.06, frontZ-0.04)
	bs.console.AddOrientedBox([3]float64{0, deskY + 0.10, 0.04}, (halfW-0.06)*2, deckH, d*0.74, deckSlope, 0, 0)

	// Sculpted walnut cheek panels on left and right edges.
	for _, sx := range []float64{-1, 1} {
		cx := sx * (halfW - 0.03)
		bs.walnut.AddBox(cx-0.032, deskY-0.05, rearZ+0.02, cx+0.032, deskY+0.26, frontZ+0.02)
		// Raised cheek back for the meter bridge.
		bs.walnut.AddBox(cx-0.032, deskY+0.22, rearZ+0.02, cx+0.032, h-0.02, rearZ+0.34)
	}
	// Padded front wrist-rest bolster along +Z.
	bs.tape.AddCylinderBetween([3]float64{-halfW + 0.06, deskY + 0.06, frontZ - 0.02}, [3]float64{halfW - 0.06, deskY + 0.06, frontZ - 0.02}, 0.048, 0.048, 10, true, true)
	bs.walnut.AddBox(-halfW+0.06, deskY-0.02, frontZ-0.05, halfW-0.06, deskY+0.04, frontZ+0.02)

	// 3. Channel strips: 14 linear faders, recessed aluminum tracks, rotary EQ knobs, illuminated mute/solo buttons.
	channels := 14
	innerW := (halfW - 0.14) * 2
	for ch := range channels {
		t := (float64(ch) + 0.5) / float64(channels)
		cx := -innerW*0.5 + t*innerW

		// Brushed aluminum channel divider rail.
		bs.aluminum.AddBox(cx-0.004, deskY+0.13, frontZ-0.38, cx+0.004, deskY+0.15, frontZ-0.12)

		// Recessed fader slot & sliding fader cap (randomized position per seed).
		faderT := rng.RangeF(0.15, 0.85)
		fz := (frontZ - 0.14) - faderT*0.22
		fy := deskY + 0.13 + (frontZ-0.14-fz)*math.Tan(deckSlope)
		bs.console.AddBox(cx-0.018, fy-0.005, fz-0.012, cx+0.018, fy+0.024, fz+0.012)
		if ch >= channels-2 {
			// Master bus faders in crimson.
			bs.onAir.AddBox(cx-0.016, fy+0.022, fz-0.009, cx+0.016, fy+0.030, fz+0.009)
		} else {
			bs.aluminum.AddBox(cx-0.016, fy+0.022, fz-0.006, cx+0.016, fy+0.028, fz+0.006)
		}

		// Illuminated channel ON / PFL button above fader.
		btnZ := frontZ - 0.42
		btnY := deskY + 0.14 + (frontZ-0.14-btnZ)*math.Tan(deckSlope)
		if rng.Unit() > 0.38 {
			bs.vu.AddBox(cx-0.014, btnY, btnZ-0.012, cx+0.014, btnY+0.014, btnZ+0.012)
		} else {
			bs.onAir.AddBox(cx-0.014, btnY, btnZ-0.012, cx+0.014, btnY+0.014, btnZ+0.012)
		}

		// 3 rows of rotary EQ / Aux / Gain knobs ascending up the sloped console deck.
		for row := range 3 {
			kz := frontZ - 0.50 - float64(row)*0.11
			ky := deskY + 0.15 + (frontZ-0.14-kz)*math.Tan(deckSlope)
			bs.console.AddCylinder(cx, ky, kz, 0.017, 0.014, 0.024, 8, true, true)
			bs.aluminum.AddCylinder(cx, ky+0.022, kz, 0.013, 0.012, 0.005, 8, true, true)
		}
	}

	// 4. Raised upper meter bridge with walnut housing & 6 glowing warm amber VU meters.
	bridgeY0 := deskY + 0.24
	bridgeY1 := h - 0.02
	bridgeZ0 := rearZ + 0.04
	bridgeZ1 := rearZ + 0.34
	bs.console.AddBox(-halfW+0.06, bridgeY0, bridgeZ0, halfW-0.06, bridgeY1-0.03, bridgeZ1)
	bs.walnut.AddBox(-halfW+0.04, bridgeY1-0.03, bridgeZ0-0.01, halfW-0.04, bridgeY1, bridgeZ1+0.01)

	vuCount := 6
	vuSpan := (halfW - 0.18) * 2
	vuW := vuSpan/float64(vuCount) - 0.045
	vuH := (bridgeY1 - bridgeY0) * 0.62
	vuCY := 0.5 * (bridgeY0 + bridgeY1 - 0.03)
	for i := range vuCount {
		vx := -vuSpan*0.5 + (float64(i)+0.5)*vuSpan/float64(vuCount)
		needle := rng.RangeF(-0.55, 0.55)
		brdcAddVUMeter(bs, [3]float64{vx, vuCY, bridgeZ1 + 0.006}, vuW, vuH, 0.028, needle)
	}

	// 5. Talkback gooseneck microphone on left side of meter bridge & ON-AIR tally status strip.
	tbBase := [3]float64{-halfW + 0.14, bridgeY1, bridgeZ1 - 0.06}
	bs.chrome.AddCylinder(tbBase[0], tbBase[1], tbBase[2], 0.022, 0.018, 0.025, 8, true, true)
	tbMid := [3]float64{tbBase[0] + 0.04, tbBase[1] + 0.14, tbBase[2] + 0.08}
	tbTip := [3]float64{tbBase[0] + 0.08, tbBase[1] + 0.16, tbBase[2] + 0.22}
	bs.chrome.AddCylinderBetween(tbBase, tbMid, 0.007, 0.007, 6, true, true)
	bs.chrome.AddCylinderBetween(tbMid, tbTip, 0.007, 0.007, 6, true, true)
	bs.foam.AddSphere(tbTip, 0.018, 0.018, 0.026, 6, 8)
	// Center crimson ON-AIR status bar on meter bridge top.
	bs.onAir.AddBox(-0.18, bridgeY1-0.025, bridgeZ1-0.005, 0.18, bridgeY1-0.005, bridgeZ1+0.016)
}

// -----------------------------------------------------------------------------
// Preset 2: boom-mic-desk (Radio host desk with scissor boom arm & condenser mic)
// -----------------------------------------------------------------------------

func brdcBuildBoomMicDesk(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.48
	halfD := d * 0.46
	deskY := 0.76
	topT := 0.048

	// 1. Matte-black tubular steel frame legs with leveling feet and rear modesty panel.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (halfW - 0.10)
		// Floor runner bar & rubber pads at y = 0.
		bs.tape.AddBox(lx-0.035, 0, -halfD+0.08, lx+0.035, 0.02, halfD-0.08)
		bs.console.AddBox(lx-0.028, 0.02, -halfD+0.10, lx+0.028, 0.06, halfD-0.10)
		// Twin vertical steel posts per side.
		bs.console.AddCylinder(lx, 0.05, -halfD+0.16, 0.024, 0.024, deskY-topT-0.05, 8, true, true)
		bs.console.AddCylinder(lx, 0.05, halfD-0.16, 0.024, 0.024, deskY-topT-0.05, 8, true, true)
		// Upper steel frame support rail.
		bs.console.AddBox(lx-0.026, deskY-topT-0.04, -halfD+0.12, lx+0.026, deskY-topT, halfD-0.12)
	}
	// Perforated acoustic modesty panel across the back.
	bs.console.AddBox(-halfW+0.12, 0.34, -halfD+0.12, halfW-0.12, deskY-topT-0.02, -halfD+0.16)
	bs.foam.AddBox(-halfW+0.16, 0.38, -halfD+0.16, halfW-0.16, deskY-topT-0.06, -halfD+0.185)

	// 2. Warm walnut broadcast desktop with beveled front trim & brushed aluminum cable grommet.
	bs.walnut.AddBox(-halfW, deskY-topT, -halfD, halfW, deskY, halfD)
	bs.aluminum.AddCylinder(-halfW*0.42, deskY-0.002, -halfD*0.52, 0.042, 0.042, 0.008, 12, true, true)
	bs.console.AddCylinder(-halfW*0.42, deskY-0.001, -halfD*0.52, 0.028, 0.028, 0.010, 10, true, true)

	// 3. Articulated scissor-arm broadcast boom stand clamped to rear-left edge.
	clampX := -halfW * 0.28
	clampZ := -halfD + 0.08
	bs.console.AddBox(clampX-0.045, deskY-topT-0.04, clampZ-0.05, clampX+0.045, deskY+0.05, clampZ+0.05)
	bs.chrome.AddCylinder(clampX, deskY+0.05, clampZ, 0.018, 0.016, 0.09, 8, true, true)

	armYaw := rng.RangeF(-0.18, 0.18)
	pBase := [3]float64{clampX, deskY + 0.12, clampZ}
	pElbow := [3]float64{
		pBase[0] + 0.20*math.Sin(armYaw) + 0.08,
		min(h-0.14, deskY+0.68),
		pBase[2] + 0.24*math.Cos(armYaw),
	}
	pWrist := [3]float64{
		pElbow[0] + 0.24,
		deskY + 0.44,
		pElbow[2] + 0.32,
	}

	// Dual parallel scissor tubes for lower & upper arm segments.
	for _, dy := range []float64{-0.022, 0.022} {
		bs.console.AddCylinderBetween(
			[3]float64{pBase[0], pBase[1] + dy, pBase[2]},
			[3]float64{pElbow[0], pElbow[1] + dy, pElbow[2]},
			0.008, 0.008, 6, true, true,
		)
		bs.console.AddCylinderBetween(
			[3]float64{pElbow[0], pElbow[1] + dy, pElbow[2]},
			[3]float64{pWrist[0], pWrist[1] + dy, pWrist[2]},
			0.007, 0.007, 6, true, true,
		)
	}
	// Chrome elbow tension joint & coil springs.
	bs.chrome.AddCylinderBetween(
		[3]float64{pElbow[0] - 0.032, pElbow[1], pElbow[2]},
		[3]float64{pElbow[0] + 0.032, pElbow[1], pElbow[2]},
		0.020, 0.020, 10, true, true,
	)
	bs.chrome.AddCylinderBetween(
		[3]float64{pBase[0] + 0.02, pBase[1] + 0.04, pBase[2] + 0.03},
		[3]float64{pElbow[0] - 0.02, pElbow[1] - 0.06, pElbow[2] - 0.03},
		0.006, 0.006, 6, true, true,
	)

	// 4. Shock-mount cradle, large-diaphragm broadcast condenser mic, and circular pop filter.
	micC := [3]float64{pWrist[0] + 0.04, pWrist[1] - 0.08, pWrist[2] + 0.05}
	bs.chrome.AddCylinderBetween(pWrist, [3]float64{micC[0], micC[1] + 0.06, micC[2]}, 0.010, 0.010, 8, true, true)
	// Elastic shock-mount rings.
	bs.console.AddTorus([3]float64{micC[0], micC[1] - 0.01, micC[2]}, 0.052, 0.006, 14, 5, 0, 0, 0)
	bs.console.AddTorus([3]float64{micC[0], micC[1] + 0.04, micC[2]}, 0.052, 0.006, 14, 5, 0, 0, 0)
	// Matte-black mic barrel & braided chrome mesh grille capsule.
	bs.console.AddCylinder(micC[0], micC[1]-0.08, micC[2], 0.028, 0.028, 0.12, 12, true, true)
	bs.chrome.AddCylinder(micC[0], micC[1]+0.04, micC[2], 0.029, 0.028, 0.085, 14, true, true)
	bs.chrome.AddSphere([3]float64{micC[0], micC[1] + 0.125, micC[2]}, 0.028, 0.022, 0.028, 6, 12)
	// Glowing crimson mic-live ring around capsule base.
	bs.onAir.AddTorus([3]float64{micC[0], micC[1] + 0.038, micC[2]}, 0.030, 0.004, 14, 5, 0, 0, 0)

	// Circular mesh pop filter on gooseneck in front of the microphone (+Z).
	popC := [3]float64{micC[0], micC[1] + 0.075, micC[2] + 0.095}
	bs.chrome.AddCylinderBetween([3]float64{pWrist[0], pWrist[1] - 0.02, pWrist[2]}, [3]float64{popC[0], popC[1] - 0.068, popC[2]}, 0.004, 0.004, 6, true, true)
	bs.console.AddTorus(popC, 0.068, 0.006, 16, 5, math.Pi/2, 0, 0)
	bs.foam.AddCylinderBetween([3]float64{popC[0], popC[1], popC[2] - 0.002}, [3]float64{popC[0], popC[1], popC[2] + 0.002}, 0.064, 0.064, 14, true, true)

	// 5. Desktop cough/talkback control turret with glowing crimson & amber buttons.
	boxX, boxZ := halfW*0.36, 0.04
	bs.console.AddBox(boxX-0.14, deskY, boxZ-0.11, boxX+0.14, deskY+0.065, boxZ+0.11)
	bs.aluminum.AddBox(boxX-0.13, deskY+0.065, boxZ-0.10, boxX+0.13, deskY+0.072, boxZ+0.10)
	// Glowing ON-AIR talk button + amber cough/cue buttons + mini VU strip.
	bs.onAir.AddBox(boxX-0.09, deskY+0.072, boxZ+0.02, boxX-0.03, deskY+0.092, boxZ+0.07)
	bs.vu.AddBox(boxX+0.03, deskY+0.072, boxZ+0.02, boxX+0.09, deskY+0.092, boxZ+0.07)
	bs.vu.AddBox(boxX-0.09, deskY+0.072, boxZ-0.07, boxX+0.09, deskY+0.082, boxZ-0.03)

	// 6. Studio monitor headphones resting on right side of desk + compact script monitor.
	brdcAddHeadphones(bs, [3]float64{halfW * 0.62, deskY, halfD * 0.34}, rng.RangeF(-0.5, 0.5))
	// Compact tilted studio cue CRT monitor on rear-right.
	monX, monZ := halfW*0.44, -halfD*0.42
	bs.console.AddBox(monX-0.18, deskY, monZ-0.14, monX+0.18, deskY+0.28, monZ+0.12)
	bs.aluminum.AddBox(monX-0.165, deskY+0.025, monZ+0.11, monX+0.165, deskY+0.255, monZ+0.135)
	bs.crt.AddBox(monX-0.145, deskY+0.045, monZ+0.12, monX+0.145, deskY+0.235, monZ+0.140)
	bs.glass.AddBox(monX-0.15, deskY+0.04, monZ+0.140, monX+0.15, deskY+0.24, monZ+0.148)
}

// -----------------------------------------------------------------------------
// Preset 3: reel-to-reel (Console-mounted studio open-reel tape machine)
// -----------------------------------------------------------------------------

func brdcBuildReelToReel(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.46
	halfD := d * 0.44
	cartH := 0.72

	// 1. Heavy studio rolling steel cart with 4 caster wheels resting flush at y = 0.
	wheelR := 0.042
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			wx := sx * (halfW - 0.06)
			wz := sz * (halfD - 0.06)
			bs.tape.AddCylinderBetween([3]float64{wx - 0.016, wheelR, wz}, [3]float64{wx + 0.016, wheelR, wz}, wheelR, wheelR, 10, true, true)
			bs.chrome.AddCylinder(wx, wheelR, wz, 0.014, 0.014, 0.055, 6, true, true)
			// Vertical steel cart corner legs.
			bs.console.AddBox(wx-0.022, 0.09, wz-0.022, wx+0.022, cartH, wz+0.022)
		}
	}
	// Lower tape archive shelf with boxed 10.5-inch master tape reels.
	bs.console.AddBox(-halfW+0.02, 0.16, -halfD+0.02, halfW-0.02, 0.20, halfD-0.02)
	for i := range 6 {
		bx := -halfW + 0.12 + float64(i)*0.115
		if i%2 == 0 {
			bs.walnut.AddBox(bx-0.022, 0.20, -halfD+0.08, bx+0.022, 0.48, halfD-0.08)
		} else {
			bs.aluminum.AddBox(bx-0.020, 0.20, -halfD+0.08, bx+0.020, 0.47, halfD-0.08)
		}
	}
	// Upper cart cradle platform.
	bs.console.AddBox(-halfW, cartH-0.04, -halfD, halfW, cartH, halfD)

	// 2. Walnut cabinet surround & matte-black electronics bay.
	cabTop := h - 0.04
	bs.walnut.AddBox(-halfW, cartH, -halfD, -halfW+0.045, cabTop, halfD)
	bs.walnut.AddBox(halfW-0.045, cartH, -halfD, halfW, cabTop, halfD)
	bs.walnut.AddBox(-halfW, cabTop-0.04, -halfD, halfW, cabTop, halfD)
	bs.console.AddBox(-halfW+0.045, cartH, -halfD+0.02, halfW-0.045, cabTop-0.04, halfD-0.06)

	// 3. Brushed aluminum upper tape transport deck faceplate.
	faceZ := halfD - 0.04
	transY0 := cartH + 0.28
	transY1 := cabTop - 0.04
	bs.aluminum.AddBox(-halfW+0.05, transY0, faceZ-0.02, halfW-0.05, transY1, faceZ)

	// Dual 10.5-inch spoked aluminum NAB tape reels with asymmetric seed-driven tape packs.
	reelY := transY1 - 0.24
	reelR := min(0.185, halfW*0.44)
	leftFill := rng.RangeF(0.45, 0.85)
	rightFill := brdcClamp(1.28-leftFill, 0.40, 0.86)
	spinL := rng.RangeF(0, math.Pi*2)
	spinR := rng.RangeF(0, math.Pi*2)
	brdcAddTapeReel(bs, [3]float64{-halfW * 0.46, reelY, faceZ + 0.025}, reelR, leftFill, spinL)
	brdcAddTapeReel(bs, [3]float64{halfW * 0.46, reelY, faceZ + 0.025}, reelR, rightFill, spinR)

	// Chrome tape tension rollers, pinch roller, capstan, and central headblock shield.
	headY := transY0 + 0.11
	bs.chrome.AddBox(-0.12, headY-0.035, faceZ, 0.12, headY+0.055, faceZ+0.045)
	bs.console.AddBox(-0.10, headY-0.025, faceZ+0.042, 0.10, headY+0.045, faceZ+0.052)
	for _, rx := range []float64{-halfW * 0.62, -0.18, 0.18, halfW * 0.62} {
		bs.chrome.AddCylinderBetween([3]float64{rx, headY, faceZ}, [3]float64{rx, headY, faceZ + 0.042}, 0.020, 0.020, 10, true, true)
	}
	// Dark magnetic tape ribbon path threaded from left reel -> tension rollers -> headblock -> right reel.
	tapePts := [][3]float64{
		{-halfW * 0.46, reelY - reelR*leftFill*0.92, faceZ + 0.025},
		{-halfW * 0.62, headY - 0.015, faceZ + 0.025},
		{-0.18, headY - 0.018, faceZ + 0.025},
		{0.18, headY - 0.018, faceZ + 0.025},
		{halfW * 0.62, headY - 0.015, faceZ + 0.025},
		{halfW * 0.46, reelY - reelR*rightFill*0.92, faceZ + 0.025},
	}
	for i := 0; i < len(tapePts)-1; i++ {
		bs.tape.AddCylinderBetween(tapePts[i], tapePts[i+1], 0.0035, 0.0035, 5, true, true)
	}

	// 4. Lower preamp control panel: dual warm amber VU meters, transport buttons, record lamp, gain knobs.
	vuY := cartH + 0.17
	brdcAddVUMeter(bs, [3]float64{-halfW * 0.36, vuY, faceZ + 0.008}, 0.18, 0.11, 0.024, rng.RangeF(-0.5, 0.5))
	brdcAddVUMeter(bs, [3]float64{halfW * 0.36, vuY, faceZ + 0.008}, 0.18, 0.11, 0.024, rng.RangeF(-0.5, 0.5))

	// Transport pushbuttons row + glowing crimson REC button.
	btnY := cartH + 0.065
	for i := range 5 {
		bx := -0.14 + float64(i)*0.07
		if i == 4 {
			bs.onAir.AddBox(bx-0.022, btnY-0.016, faceZ-0.005, bx+0.022, btnY+0.016, faceZ+0.022)
		} else {
			bs.aluminum.AddBox(bx-0.022, btnY-0.016, faceZ-0.005, bx+0.022, btnY+0.016, faceZ+0.018)
		}
	}
	// Input/output rotary level knobs flanking the transport buttons.
	for _, kx := range []float64{-halfW * 0.68, halfW * 0.68} {
		bs.console.AddCylinderBetween([3]float64{kx, btnY, faceZ - 0.004}, [3]float64{kx, btnY, faceZ + 0.028}, 0.024, 0.020, 10, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{kx, btnY, faceZ + 0.026}, [3]float64{kx, btnY, faceZ + 0.032}, 0.017, 0.017, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: studio-camera (Rolling TV broadcast pedestal camera with zoom lens)
// -----------------------------------------------------------------------------

func brdcBuildStudioCamera(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	dollyR := min(w, d) * 0.44
	wheelR := 0.065
	baseY := 0.14

	// 1. Heavy 3-legged TV studio rolling pedestal dolly resting flush at y = 0.
	bs.console.AddCylinder(0, baseY-0.04, 0, 0.19, 0.17, 0.10, 14, true, true)
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		lx := dollyR * math.Cos(ang)
		lz := dollyR * math.Sin(ang)
		bs.console.AddCylinderBetween([3]float64{0, baseY, 0}, [3]float64{lx, baseY, lz}, 0.042, 0.032, 8, true, true)
		// Dual caster rubber wheels per dolly foot.
		bs.tape.AddCylinderBetween(
			[3]float64{lx - 0.026*math.Sin(ang), wheelR, lz + 0.026*math.Cos(ang)},
			[3]float64{lx + 0.026*math.Sin(ang), wheelR, lz - 0.026*math.Cos(ang)},
			wheelR, wheelR, 12, true, true,
		)
		bs.chrome.AddCylinder(lx, wheelR, lz, 0.018, 0.018, baseY-wheelR+0.02, 8, true, true)
	}

	// 2. Pneumatic telescopic pedestal column & chrome steering ring.
	colTopY := h - 0.56
	bs.console.AddCylinder(0, baseY+0.05, 0, 0.11, 0.095, colTopY*0.56, 14, true, true)
	bs.chrome.AddCylinder(0, baseY+0.05+colTopY*0.56, 0, 0.068, 0.064, colTopY*0.44, 14, true, true)
	bs.chrome.AddTorus([3]float64{0, colTopY - 0.12, 0}, 0.24, 0.014, 18, 6, 0, 0, 0)
	for s := range 3 {
		ang := 2.0 * math.Pi * float64(s) / 3.0
		bs.console.AddCylinderBetween([3]float64{0, colTopY - 0.12, 0}, [3]float64{0.24 * math.Cos(ang), colTopY - 0.12, 0.24 * math.Sin(ang)}, 0.012, 0.012, 6, true, true)
	}

	// 3. Fluid pan/tilt head & camera body with slight seed-driven yaw/pitch.
	headY := colTopY + 0.12
	bs.console.AddBox(-0.12, colTopY, -0.14, 0.12, headY+0.04, 0.14)
	bs.aluminum.AddCylinderBetween([3]float64{-0.14, headY - 0.02, 0}, [3]float64{0.14, headY - 0.02, 0}, 0.055, 0.055, 12, true, true)

	camYaw := rng.RangeF(-0.14, 0.14)
	camPitch := rng.RangeF(-0.08, 0.08)
	camOrigin := [3]float64{0, headY + 0.18, 0}
	pt := func(lx, ly, lz float64) [3]float64 {
		return brdcVecAdd(camOrigin, brdcRotEuler([3]float64{lx, ly, lz}, camPitch, camYaw, 0))
	}

	// Main broadcast studio camera box housing + brushed aluminum side plates + walnut/rubber grip trim.
	bs.console.AddOrientedBox(camOrigin, 0.30, 0.32, 0.56, camPitch, camYaw, 0)
	for _, sx := range []float64{-1, 1} {
		bs.aluminum.AddOrientedBox(pt(sx*0.155, 0.01, 0), 0.018, 0.24, 0.44, camPitch, camYaw, 0)
	}
	// Top carry handle & glowing crimson ON-AIR tally lamp.
	bs.chrome.AddCylinderBetween(pt(0, 0.16, -0.18), pt(0, 0.23, -0.18), 0.012, 0.012, 6, true, true)
	bs.chrome.AddCylinderBetween(pt(0, 0.16, 0.16), pt(0, 0.23, 0.16), 0.012, 0.012, 6, true, true)
	bs.chrome.AddCylinderBetween(pt(0, 0.23, -0.19), pt(0, 0.23, 0.17), 0.014, 0.014, 8, true, true)
	// Tally lamp dome on top front (+Z).
	bs.console.AddOrientedBox(pt(0, 0.185, 0.23), 0.085, 0.05, 0.075, camPitch, camYaw, 0)
	bs.onAir.AddSphere(pt(0, 0.225, 0.235), 0.036, 0.028, 0.032, 6, 10)

	// 4. Stepped telephoto zoom lens assembly, optical lens glass, and flared matte-box hood (+Z).
	bs.console.AddCylinderBetween(pt(0, 0, 0.28), pt(0, 0, 0.46), 0.088, 0.095, 16, true, true)
	bs.chrome.AddCylinderBetween(pt(0, 0, 0.34), pt(0, 0, 0.38), 0.096, 0.096, 16, true, true)
	bs.chrome.AddCylinderBetween(pt(0, 0, 0.44), pt(0, 0, 0.58), 0.098, 0.112, 16, true, true)
	bs.console.AddCylinderBetween(pt(0, 0, 0.54), pt(0, 0, 0.64), 0.116, 0.122, 16, true, true)
	// Optical front glass element.
	bs.glass.AddCylinderBetween(pt(0, 0, 0.625), pt(0, 0, 0.645), 0.104, 0.104, 16, true, true)
	// Rectangular matte-box lens hood (4 angled flaps).
	bs.console.AddOrientedBox(pt(0, 0.125, 0.69), 0.28, 0.016, 0.14, camPitch-0.14, camYaw, 0)
	bs.console.AddOrientedBox(pt(0, -0.125, 0.69), 0.28, 0.016, 0.14, camPitch+0.14, camYaw, 0)
	bs.console.AddOrientedBox(pt(-0.145, 0, 0.69), 0.016, 0.24, 0.14, camPitch, camYaw-0.12, 0)
	bs.console.AddOrientedBox(pt(0.145, 0, 0.69), 0.016, 0.24, 0.14, camPitch, camYaw+0.12, 0)

	// 5. Rear-mounted operator CRT viewfinder monitor & dual pan-bar handles (-Z).
	vfC := pt(0, 0.22, -0.26)
	bs.console.AddOrientedBox(vfC, 0.24, 0.18, 0.18, camPitch+0.16, camYaw, 0)
	bs.crt.AddOrientedBox(pt(0, 0.21, -0.352), 0.19, 0.135, 0.012, camPitch+0.16, camYaw, 0)
	bs.glass.AddOrientedBox(pt(0, 0.21, -0.360), 0.195, 0.14, 0.008, camPitch+0.16, camYaw, 0)
	// Dual operator pan bars with rubber grips and zoom/focus demand rockers.
	for _, sx := range []float64{-1, 1} {
		bs.chrome.AddCylinderBetween(pt(sx*0.14, -0.10, -0.14), pt(sx*0.24, -0.20, -0.58), 0.012, 0.012, 6, true, true)
		bs.tape.AddCylinderBetween(pt(sx*0.21, -0.17, -0.44), pt(sx*0.25, -0.21, -0.60), 0.020, 0.020, 8, true, true)
	}
	// Rear amber intercom/power indicator LEDs.
	bs.vu.AddOrientedBox(pt(-0.08, -0.06, -0.285), 0.04, 0.02, 0.014, camPitch, camYaw, 0)
	bs.onAir.AddOrientedBox(pt(0.08, -0.06, -0.285), 0.04, 0.02, 0.014, camPitch, camYaw, 0)
}

// -----------------------------------------------------------------------------
// Preset 5: on-air-sign (Illuminated studio ON-AIR lightbox on studio stanchion)
// -----------------------------------------------------------------------------

func brdcBuildOnAirSign(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.46
	signW := w * 0.86
	signH := 0.34
	signD := min(0.22, d*0.55)
	signCY := h - signH*0.5 - 0.12

	// 1. Weighted matte-black studio floor baseplate & rubber feet resting flush on y = 0.
	bs.tape.AddBox(-halfW*0.72, 0, -d*0.46, halfW*0.72, 0.022, d*0.46)
	bs.console.AddBox(-halfW*0.68, 0.022, -d*0.42, halfW*0.68, 0.08, d*0.42)
	bs.walnut.AddBox(-halfW*0.64, 0.08, -d*0.36, halfW*0.64, 0.115, d*0.36)

	// 2. Twin brushed-chrome studio conduit uprights & central power relay switchbox.
	postX := signW * 0.34
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		bs.aluminum.AddCylinder(px, 0.11, 0, 0.046, 0.036, 0.06, 10, true, true)
		bs.chrome.AddCylinder(px, 0.17, 0, 0.024, 0.022, signCY-signH*0.5-0.17, 10, true, true)
	}
	// Mid-height studio power relay & tally dimmer box with warm amber pilot lamp.
	boxY := 0.82
	bs.console.AddBox(-postX+0.02, boxY-0.12, -0.06, postX-0.02, boxY+0.12, 0.06)
	bs.aluminum.AddBox(-postX+0.04, boxY-0.10, 0.055, postX-0.04, boxY+0.10, 0.068)
	// Toggle switch & amber standby pilot jewel.
	bs.chrome.AddCylinderBetween([3]float64{-0.08, boxY, 0.065}, [3]float64{-0.08, boxY + 0.035, 0.105}, 0.008, 0.006, 6, true, true)
	bs.vu.AddSphere([3]float64{0.08, boxY, 0.072}, 0.018, 0.018, 0.014, 6, 8)
	// Coiled armored power conduit running down from lightbox to relay box.
	bs.tape.AddCylinderBetween([3]float64{0, boxY + 0.12, -0.02}, [3]float64{0, signCY - signH*0.5, -0.02}, 0.014, 0.014, 8, true, true)

	// 3. Classic rectangular ON-AIR lightbox housing with walnut end-caps & brushed aluminum bezel.
	sHW := signW * 0.5
	sHH := signH * 0.5
	sHD := signD * 0.5
	bs.console.AddBox(-sHW, signCY-sHH, -sHD, sHW, signCY+sHH, sHD*0.72)
	// Walnut end-caps.
	for _, sx := range []float64{-1, 1} {
		bs.walnut.AddBox(sx*sHW-0.025, signCY-sHH-0.01, -sHD-0.01, sx*sHW+0.025, signCY+sHH+0.01, sHD+0.01)
	}
	// Brushed aluminum front perimeter bezel.
	bez := 0.028
	bs.aluminum.AddBox(-sHW, signCY+sHH-bez, sHD*0.65, sHW, signCY+sHH, sHD+0.018)
	bs.aluminum.AddBox(-sHW, signCY-sHH, sHD*0.65, sHW, signCY-sHH+bez, sHD+0.018)
	bs.aluminum.AddBox(-sHW, signCY-sHH, sHD*0.65, -sHW+bez, signCY+sHH, sHD+0.018)
	bs.aluminum.AddBox(sHW-bez, signCY-sHH, sHD*0.65, sHW, signCY+sHH, sHD+0.018)

	// Glowing crimson ON-AIR illuminated panel (front and rear) + translucent glass diffuser.
	bs.onAir.AddBox(-sHW+bez, signCY-sHH+bez, sHD*0.68, sHW-bez, signCY+sHH-bez, sHD*0.92)
	bs.glass.AddBox(-sHW+bez, signCY-sHH+bez, sHD*0.92, sHW-bez, signCY+sHH-bez, sHD+0.008)

	// Stylized dark stencil letter-block reliefs ("O N   A I R") across the glowing crimson face.
	glyphY0 := signCY - sHH*0.44
	glyphY1 := signCY + sHH*0.44
	glyphZ0 := sHD * 0.90
	glyphZ1 := sHD + 0.016
	barT := 0.018
	// "O"
	ox := -sHW * 0.66
	bs.console.AddBox(ox-0.045, glyphY0, glyphZ0, ox-0.045+barT, glyphY1, glyphZ1)
	bs.console.AddBox(ox+0.045-barT, glyphY0, glyphZ0, ox+0.045, glyphY1, glyphZ1)
	bs.console.AddBox(ox-0.045, glyphY1-barT, glyphZ0, ox+0.045, glyphY1, glyphZ1)
	bs.console.AddBox(ox-0.045, glyphY0, glyphZ0, ox+0.045, glyphY0+barT, glyphZ1)
	// "N"
	nx := -sHW * 0.36
	bs.console.AddBox(nx-0.042, glyphY0, glyphZ0, nx-0.042+barT, glyphY1, glyphZ1)
	bs.console.AddBox(nx+0.042-barT, glyphY0, glyphZ0, nx+0.042, glyphY1, glyphZ1)
	bs.console.AddCylinderBetween([3]float64{nx - 0.032, glyphY1 - 0.01, glyphZ1 - 0.006}, [3]float64{nx + 0.032, glyphY0 + 0.01, glyphZ1 - 0.006}, 0.009, 0.009, 5, true, true)
	// "A"
	ax := sHW * 0.08
	bs.console.AddCylinderBetween([3]float64{ax - 0.044, glyphY0, glyphZ1 - 0.006}, [3]float64{ax, glyphY1, glyphZ1 - 0.006}, 0.010, 0.010, 5, true, true)
	bs.console.AddCylinderBetween([3]float64{ax + 0.044, glyphY0, glyphZ1 - 0.006}, [3]float64{ax, glyphY1, glyphZ1 - 0.006}, 0.010, 0.010, 5, true, true)
	bs.console.AddBox(ax-0.028, signCY-0.018, glyphZ0, ax+0.028, signCY, glyphZ1)
	// "I"
	ix := sHW * 0.34
	bs.console.AddBox(ix-barT*0.5, glyphY0, glyphZ0, ix+barT*0.5, glyphY1, glyphZ1)
	// "R"
	rx := sHW * 0.60
	bs.console.AddBox(rx-0.042, glyphY0, glyphZ0, rx-0.042+barT, glyphY1, glyphZ1)
	bs.console.AddBox(rx-0.042, glyphY1-barT, glyphZ0, rx+0.038, glyphY1, glyphZ1)
	bs.console.AddBox(rx-0.042, signCY-0.008, glyphZ0, rx+0.038, signCY+0.010, glyphZ1)
	bs.console.AddBox(rx+0.038-barT, signCY, glyphZ0, rx+0.038, glyphY1, glyphZ1)
	bs.console.AddCylinderBetween([3]float64{rx - 0.004, signCY, glyphZ1 - 0.006}, [3]float64{rx + 0.040, glyphY0, glyphZ1 - 0.006}, 0.010, 0.010, 5, true, true)

	// 4. Top revolving warning beacon dome (slight seed-based offset or dual beacon).
	beaconCount := 1
	if rng.Unit() > 0.5 {
		beaconCount = 2
	}
	for i := range beaconCount {
		bx := 0.0
		if beaconCount == 2 {
			bx = (float64(i)*2 - 1) * sHW * 0.56
		}
		by := signCY + sHH
		bs.chrome.AddCylinder(bx, by, 0, 0.042, 0.038, 0.028, 10, true, true)
		bs.onAir.AddSphere([3]float64{bx, by + 0.058, 0}, 0.036, 0.042, 0.036, 6, 10)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: acoustic-panel (Studio acoustic foam gobo & walnut slat diffuser)
// -----------------------------------------------------------------------------

func brdcBuildAcousticPanel(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.48
	frameT := 0.065
	panelD := 0.12
	footH := 0.07

	// 1. Weighted matte-black steel & walnut T-feet resting flush at y = 0.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (halfW - 0.18)
		bs.tape.AddBox(fx-0.055, 0, -d*0.48, fx+0.055, 0.02, d*0.48)
		bs.console.AddBox(fx-0.042, 0.02, -d*0.46, fx+0.042, footH, d*0.46)
		bs.chrome.AddCylinder(fx, footH, 0, 0.024, 0.024, 0.14, 8, true, true)
	}

	// 2. Warm walnut outer perimeter frame & solid matte-black acoustic backing board.
	pY0 := footH + 0.08
	pY1 := h - 0.04
	bs.walnut.AddBox(-halfW, pY0, -panelD*0.5, -halfW+frameT, pY1, panelD*0.5)
	bs.walnut.AddBox(halfW-frameT, pY0, -panelD*0.5, halfW, pY1, panelD*0.5)
	bs.walnut.AddBox(-halfW, pY0, -panelD*0.5, halfW, pY0+frameT, panelD*0.5)
	bs.walnut.AddBox(-halfW, pY1-frameT, -panelD*0.5, halfW, pY1, panelD*0.5)
	// Acoustic core backing.
	bs.console.AddBox(-halfW+frameT, pY0+frameT, -panelD*0.35, halfW-frameT, pY1-frameT, panelD*0.10)

	// 3. Lower 2/3: grid of alternating horizontal & vertical dark acoustic foam wedge tiles.
	midY := pY0 + (pY1-pY0)*0.66
	bs.walnut.AddBox(-halfW+frameT, midY-0.02, -panelD*0.46, halfW-frameT, midY+0.02, panelD*0.46)

	cols := 4
	rows := 3
	innerW := (halfW - frameT) * 2
	innerH := (midY - 0.02) - (pY0 + frameT)
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)
	parityOffset := 0
	if rng.Unit() > 0.5 {
		parityOffset = 1
	}

	for r := range rows {
		for c := range cols {
			x0 := -innerW*0.5 + float64(c)*cellW + 0.008
			x1 := x0 + cellW - 0.016
			y0 := pY0 + frameT + float64(r)*cellH + 0.008
			y1 := y0 + cellH - 0.016
			// Base foam tile pad.
			bs.foam.AddBox(x0, y0, panelD*0.10, x1, y1, panelD*0.24)
			// Alternating 4-ridge acoustic wedges.
			ribs := 4
			horizontal := (r+c+parityOffset)%2 == 0
			for k := range ribs {
				if horizontal {
					ry0 := y0 + float64(k)*(y1-y0)/float64(ribs)
					ry1 := y0 + float64(k+1)*(y1-y0)/float64(ribs)
					ryM := 0.5 * (ry0 + ry1)
					zBase, zPeak := panelD*0.24, panelD*0.58
					bs.foam.AddQuad([3]float64{x0, ry0, zBase}, [3]float64{x1, ry0, zBase}, [3]float64{x1, ryM, zPeak}, [3]float64{x0, ryM, zPeak}, 1.0)
					bs.foam.AddQuad([3]float64{x0, ryM, zPeak}, [3]float64{x1, ryM, zPeak}, [3]float64{x1, ry1, zBase}, [3]float64{x0, ry1, zBase}, 1.0)
				} else {
					rx0 := x0 + float64(k)*(x1-x0)/float64(ribs)
					rx1 := x0 + float64(k+1)*(x1-x0)/float64(ribs)
					rxM := 0.5 * (rx0 + rx1)
					zBase, zPeak := panelD*0.24, panelD*0.58
					bs.foam.AddQuad([3]float64{rx0, y0, zBase}, [3]float64{rxM, y0, zPeak}, [3]float64{rxM, y1, zPeak}, [3]float64{rx0, y1, zBase}, 1.0)
					bs.foam.AddQuad([3]float64{rxM, y0, zPeak}, [3]float64{rx1, y0, zBase}, [3]float64{rx1, y1, zBase}, [3]float64{rxM, y1, zPeak}, 1.0)
				}
			}
		}
	}

	// 4. Upper 1/3: quadratic-residue walnut vertical slat diffuser over dark acoustic felt.
	diffY0 := midY + 0.02
	diffY1 := pY1 - frameT
	bs.foam.AddBox(-innerW*0.5, diffY0, panelD*0.10, innerW*0.5, diffY1, panelD*0.20)
	slats := 14
	slatStep := innerW / float64(slats)
	for i := range slats {
		sx := -innerW*0.5 + (float64(i)+0.5)*slatStep
		depthVar := panelD*0.30 + rng.RangeF(0.01, 0.042)
		bs.walnut.AddBox(sx-slatStep*0.30, diffY0+0.01, panelD*0.20, sx+slatStep*0.30, diffY1-0.01, depthVar)
	}

	// 5. Brushed aluminum corner trim brackets & top warm amber studio bias sconce light bar.
	for _, sx := range []float64{-1, 1} {
		bs.aluminum.AddBox(sx*halfW-0.012, pY0+0.02, -panelD*0.52, sx*halfW+0.012, pY1-0.02, panelD*0.52)
	}
	bs.aluminum.AddBox(-halfW*0.55, pY1, -0.025, halfW*0.55, pY1+0.032, 0.045)
	bs.vu.AddBox(-halfW*0.50, pY1-0.008, 0.025, halfW*0.50, pY1+0.018, 0.052)
}

// -----------------------------------------------------------------------------
// Preset 7: monitor-wall (Multi-bay CRT broadcast control room monitor rack)
// -----------------------------------------------------------------------------

func brdcBuildMonitorWall(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.48
	halfD := d * 0.46

	// 1. Grounded matte-black steel plinth & walnut cabinet cheeks.
	plinthH := 0.14
	bs.tape.AddBox(-halfW, 0, -halfD, halfW, 0.025, halfD)
	bs.console.AddBox(-halfW+0.02, 0.025, -halfD+0.02, halfW-0.02, plinthH, halfD-0.02)

	// Main rack enclosure & walnut outer side panels.
	rackTop := h - 0.04
	bs.console.AddBox(-halfW+0.05, plinthH, -halfD+0.02, halfW-0.05, rackTop, halfD-0.10)
	for _, sx := range []float64{-1, 1} {
		cx := sx * (halfW - 0.028)
		bs.walnut.AddBox(cx-0.028, plinthH, -halfD, cx+0.028, rackTop+0.02, halfD)
	}
	bs.walnut.AddBox(-halfW, rackTop, -halfD, halfW, rackTop+0.04, halfD)

	faceZ := halfD - 0.09
	innerW := (halfW - 0.10) * 2

	// 2. Lower 19-inch rackmount bay: audio patchbay, waveform oscilloscope, and VU status rack.
	lowY0 := plinthH + 0.04
	lowY1 := 0.86
	bs.aluminum.AddBox(-innerW*0.5, lowY0, faceZ-0.01, innerW*0.5, lowY1, faceZ+0.012)
	// Horizontal rack unit divider strips.
	for _, ry := range []float64{lowY0 + 0.22, lowY0 + 0.46} {
		bs.console.AddBox(-innerW*0.5, ry-0.01, faceZ, innerW*0.5, ry+0.01, faceZ+0.022)
	}
	// Left rack bay: 2x12 patchbay jack sockets & rotary knobs.
	for row := range 2 {
		for col := range 10 {
			jx := -innerW*0.44 + float64(col)*0.072
			jy := lowY0 + 0.08 + float64(row)*0.07
			bs.chrome.AddCylinderBetween([3]float64{jx, jy, faceZ}, [3]float64{jx, jy, faceZ + 0.025}, 0.012, 0.012, 8, true, true)
		}
	}
	// Center rack bay: dual glowing waveform/vectorscope mini CRT displays.
	for _, sx := range []float64{-0.26, 0.26} {
		bs.console.AddBox(sx-0.20, lowY0+0.26, faceZ, sx+0.20, lowY0+0.44, faceZ+0.024)
		bs.crt.AddBox(sx-0.17, lowY0+0.28, faceZ+0.016, sx+0.17, lowY0+0.42, faceZ+0.030)
		bs.glass.AddBox(sx-0.18, lowY0+0.275, faceZ+0.030, sx+0.18, lowY0+0.425, faceZ+0.038)
	}
	// Right rack bay: quad warm amber VU meters.
	for i := range 4 {
		vx := innerW*0.18 + float64(i)*0.19
		brdcAddVUMeter(bs, [3]float64{vx, lowY0 + 0.58, faceZ + 0.018}, 0.15, 0.11, 0.024, rng.RangeF(-0.5, 0.5))
	}

	// 3. Middle hero CRT row: Twin large Program & Preview broadcast CRT monitors + flanking studio speakers.
	midY0 := lowY1 + 0.06
	midY1 := midY0 + 0.62
	monW := innerW * 0.32
	for idx, mx := range []float64{-monW * 0.54, monW * 0.54} {
		// Boxy matte-black CRT bezel.
		bs.console.AddBox(mx-monW*0.48, midY0, faceZ-0.02, mx+monW*0.48, midY1, faceZ+0.06)
		bs.aluminum.AddBox(mx-monW*0.44, midY0+0.04, faceZ+0.045, mx+monW*0.44, midY1-0.06, faceZ+0.068)
		// Glowing CRT phosphor display screen + curved glass overlay.
		bs.crt.AddBox(mx-monW*0.40, midY0+0.08, faceZ+0.055, mx+monW*0.40, midY1-0.09, faceZ+0.074)
		bs.glass.AddBox(mx-monW*0.41, midY0+0.075, faceZ+0.074, mx+monW*0.41, midY1-0.085, faceZ+0.084)
		// Glowing tally lamp bar above each monitor (crimson for Program, amber for Preview).
		if idx == 0 {
			bs.onAir.AddBox(mx-0.14, midY1-0.045, faceZ+0.052, mx+0.14, midY1-0.015, faceZ+0.078)
		} else {
			bs.vu.AddBox(mx-0.14, midY1-0.045, faceZ+0.052, mx+0.14, midY1-0.015, faceZ+0.078)
		}
		// Control knobs under screen.
		for k := range 4 {
			kx := mx - monW*0.30 + float64(k)*0.08
			bs.chrome.AddCylinderBetween([3]float64{kx, midY0 + 0.025, faceZ + 0.04}, [3]float64{kx, midY0 + 0.025, faceZ + 0.075}, 0.012, 0.010, 8, true, true)
		}
	}

	// Flanking left & right studio reference monitor speakers with acoustic woofer cones.
	spkW := innerW * 0.14
	for _, sx := range []float64{-1, 1} {
		scx := sx * (innerW*0.5 - spkW*0.54)
		bs.walnut.AddBox(scx-spkW*0.46, midY0+0.02, faceZ-0.02, scx+spkW*0.46, midY1-0.02, faceZ+0.055)
		bs.foam.AddBox(scx-spkW*0.40, midY0+0.05, faceZ+0.045, scx+spkW*0.40, midY1-0.05, faceZ+0.062)
		// Woofer ring & dust cap + tweeter dome.
		bs.aluminum.AddTorus([3]float64{scx, midY0 + 0.21, faceZ + 0.062}, spkW*0.30, 0.010, 14, 5, math.Pi/2, 0, 0)
		bs.console.AddSphere([3]float64{scx, midY0 + 0.21, faceZ + 0.062}, spkW*0.14, spkW*0.14, 0.024, 6, 10)
		bs.chrome.AddSphere([3]float64{scx, midY1 - 0.14, faceZ + 0.062}, spkW*0.11, spkW*0.11, 0.020, 6, 10)
	}

	// 4. Upper camera-feed row: 4 smaller broadcast CRT monitors with active camera tally lights.
	topY0 := midY1 + 0.06
	topY1 := rackTop - 0.06
	smallCount := 4
	smallSpan := innerW * 0.96
	smallW := smallSpan/float64(smallCount) - 0.04
	activeCam := int(rng.Unit() * float64(smallCount))
	for i := range smallCount {
		mx := -smallSpan*0.5 + (float64(i)+0.5)*smallSpan/float64(smallCount)
		bs.console.AddBox(mx-smallW*0.48, topY0, faceZ-0.02, mx+smallW*0.48, topY1, faceZ+0.055)
		bs.aluminum.AddBox(mx-smallW*0.44, topY0+0.03, faceZ+0.04, mx+smallW*0.44, topY1-0.05, faceZ+0.062)
		bs.crt.AddBox(mx-smallW*0.40, topY0+0.055, faceZ+0.05, mx+smallW*0.40, topY1-0.07, faceZ+0.068)
		bs.glass.AddBox(mx-smallW*0.41, topY0+0.05, faceZ+0.068, mx+smallW*0.41, topY1-0.065, faceZ+0.076)
		if i == activeCam {
			bs.onAir.AddBox(mx-0.09, topY1-0.038, faceZ+0.048, mx+0.09, topY1-0.014, faceZ+0.072)
		} else {
			bs.vu.AddBox(mx-0.05, topY1-0.036, faceZ+0.048, mx+0.05, topY1-0.018, faceZ+0.068)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 8: broadcast-booth (Assembled retro radio & TV broadcast studio booth)
// -----------------------------------------------------------------------------

func brdcBuildBroadcastBooth(bs *brdcBuilderSet, w, d, h float64, rng *brdcRNG) {
	halfW := w * 0.48
	halfD := d * 0.48
	floorH := 0.14

	// 1. Grounded studio acoustic raised floor deck with walnut perimeter trim & cable raceways.
	bs.console.AddBox(-halfW, 0, -halfD, halfW, floorH-0.02, halfD)
	bs.foam.AddBox(-halfW+0.12, floorH-0.02, -halfD+0.12, halfW-0.12, floorH, halfD-0.12)
	// Walnut floor perimeter border & aluminum cable raceway strips.
	bs.walnut.AddBox(-halfW, floorH-0.03, halfD-0.12, halfW, floorH+0.01, halfD)
	bs.walnut.AddBox(-halfW, floorH-0.03, -halfD, halfW, floorH+0.01, -halfD+0.12)
	bs.aluminum.AddBox(-0.18, floorH, -halfD+0.40, 0.18, floorH+0.012, halfD-0.40)

	// 2. Rear studio soundproof wall with double-glazed control-room observation window & overhead truss.
	wallT := 0.22
	wallTop := h - 0.16
	bs.console.AddBox(-halfW, floorH, -halfD, halfW, floorH+1.05, -halfD+wallT)
	bs.console.AddBox(-halfW, wallTop-0.36, -halfD, halfW, wallTop, -halfD+wallT)
	bs.console.AddBox(-halfW, floorH, -halfD, -halfW+1.20, wallTop, -halfD+wallT)
	bs.console.AddBox(halfW-1.20, floorH, -halfD, halfW, wallTop, -halfD+wallT)
	// Walnut window frame & slanted acoustic observation glass pane.
	bs.walnut.AddBox(-halfW+1.16, floorH+1.02, -halfD-0.02, halfW-1.16, floorH+1.10, -halfD+wallT+0.04)
	bs.walnut.AddBox(-halfW+1.16, wallTop-0.40, -halfD-0.02, halfW-1.16, wallTop-0.32, -halfD+wallT+0.04)
	bs.glass.AddBox(-halfW+1.20, floorH+1.10, -halfD+wallT*0.42, halfW-1.20, wallTop-0.40, -halfD+wallT*0.58)

	// Overhead brushed-aluminum studio lighting gantry truss & warm studio flood cans.
	trussY := h - 0.14
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - 0.16)
		bs.console.AddBox(px-0.06, floorH, halfD-0.30, px+0.06, trussY, halfD-0.18)
		bs.chrome.AddCylinderBetween([3]float64{px, trussY, -halfD + 0.12}, [3]float64{px, trussY, halfD - 0.20}, 0.024, 0.024, 8, true, true)
	}
	bs.chrome.AddCylinderBetween([3]float64{-halfW + 0.16, trussY, halfD - 0.24}, [3]float64{halfW - 0.16, trussY, halfD - 0.24}, 0.026, 0.026, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-halfW + 0.16, trussY, 0}, [3]float64{halfW - 0.16, trussY, 0}, 0.024, 0.024, 8, true, true)
	for _, lx := range []float64{-1.6, 0, 1.6} {
		bs.console.AddCylinder(lx, trussY-0.16, 0, 0.065, 0.09, 0.14, 10, true, true)
		bs.vu.AddCylinder(lx, trussY-0.175, 0, 0.058, 0.058, 0.02, 10, true, true)
	}

	// 3. Hero monitor wall centered along the rear studio wall.
	var monWall brdcBuilderSet
	brdcBuildMonitorWall(&monWall, 2.95, 0.80, 2.18, rng)
	brdcAppendSet(bs, &monWall, [3]float64{0, floorH, -halfD + 0.72}, 0, 0, 0, 0.96)

	// 4. Analog mixing console positioned centrally facing the monitor wall.
	var console brdcBuilderSet
	brdcBuildMixingConsole(&console, 2.40, 1.25, 1.22, rng)
	brdcAppendSet(bs, &console, [3]float64{-0.20, floorH, -0.45}, 0, 0, 0, 0.96)

	// 5. Open-reel tape deck angled to the left of the mixing console.
	var tapeDeck brdcBuilderSet
	brdcBuildReelToReel(&tapeDeck, 0.92, 0.66, 1.64, rng)
	brdcAppendSet(bs, &tapeDeck, [3]float64{-2.35, floorH, -1.15}, 0, 0.42, 0, 0.98)

	// 6. Radio host boom-mic desk on the right-front live side of the booth.
	var micDesk brdcBuilderSet
	brdcBuildBoomMicDesk(&micDesk, 1.85, 0.98, 1.62, rng)
	brdcAppendSet(bs, &micDesk, [3]float64{1.95, floorH, 1.30}, 0, -0.58, 0, 0.96)

	// 7. Rolling TV studio camera on pedestal aimed toward the host desk.
	var cam brdcBuilderSet
	brdcBuildStudioCamera(&cam, 1.12, 1.48, 1.86, rng)
	brdcAppendSet(bs, &cam, [3]float64{-1.65, floorH, 1.75}, 0, 1.25, 0, 0.94)

	// 8. Illuminated ON-AIR warning sign stanchion near the right control entrance.
	var onAir brdcBuilderSet
	brdcBuildOnAirSign(&onAir, 1.08, 0.44, 1.68, rng)
	brdcAppendSet(bs, &onAir, [3]float64{2.65, floorH, -1.85}, 0, -0.35, 0, 0.96)

	// 9. Twin acoustic foam absorption baffle panels framing the east & west studio walls.
	var panelL brdcBuilderSet
	brdcBuildAcousticPanel(&panelL, 1.60, 0.44, 2.16, rng)
	brdcAppendSet(bs, &panelL, [3]float64{-halfW + 0.36, floorH, 0.25}, 0, math.Pi*0.5, 0, 0.96)

	var panelR brdcBuilderSet
	brdcBuildAcousticPanel(&panelR, 1.60, 0.44, 2.16, rng)
	brdcAppendSet(bs, &panelR, [3]float64{halfW - 0.36, floorH, 0.15}, 0, -math.Pi*0.5, 0, 0.96)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with broadcast studio lighting
// -----------------------------------------------------------------------------

// BuildBroadcastSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated broadcast studio prop GLB asset under style-matched studio lighting.
func BuildBroadcastSceneDoc(glbRelPath string, report BroadcastReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.35)

	az := 0.52
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.10, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := brdcLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := brdcResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = brdcResolveStyle(DefaultBroadcastStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.36)

	modelID := "broadcast_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    brdcRoundF32(camX),
			Y:    brdcRoundF32(camY),
			PosZ: brdcRoundF32(camZ),
			RotX: brdcRoundF32(camPitch),
			RotY: brdcRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "studio_key_light",
			Name: "Studio Key Light",
			X:    brdcRoundF32(cx - dist*0.58),
			Y:    brdcRoundF32(cy + dist*1.08),
			PosZ: brdcRoundF32(cz + dist*0.64),
			RotX: -0.60,
			RotY: -0.56,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "studio_fill_light",
			Name: "Studio Fill Light",
			X:    brdcRoundF32(cx + spanX*0.72),
			Y:    brdcRoundF32(max(1.8, spanY*0.86)),
			PosZ: brdcRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     brdcRoundF32(max(14.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Broadcast " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Broadcast - " + report.Type,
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

// BuildBroadcastSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated broadcast studio asset.
func BuildBroadcastSceneYAML(glbRelPath string, report BroadcastReport) ([]byte, error) {
	doc := BuildBroadcastSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate broadcast scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode broadcast scene: %w", err)
	}
	return raw, nil
}

func brdcLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(brdcClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func brdcRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
