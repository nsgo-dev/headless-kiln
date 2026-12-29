package scenestable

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

// Supported procedural sci-fi spaceport terminal, landing pad, cryo-cargo, and customs prop presets for BuildSpaceport.
const (
	SpaceportTypeLandingBeacon  = "landing-beacon"
	SpaceportTypeCryoContainer  = "cryo-container"
	SpaceportTypeCustomsGate    = "customs-gate"
	SpaceportTypeBoardingGantry = "boarding-gantry"
	SpaceportTypeFuelPylon      = "fuel-pylon"
	SpaceportTypeFlightKiosk    = "flight-kiosk"
	SpaceportTypeCargoHoverbed  = "cargo-hoverbed"
	SpaceportTypeSpaceportPad   = "spaceport-pad"
)

// Supported material and lighting styles for BuildSpaceport.
const (
	SpaceportStyleOrbitalWhite  = "orbital-white"
	SpaceportStyleFrontierRust  = "frontier-rust"
	SpaceportStyleSyndicateNoir = "syndicate-noir"
	SpaceportStyleSolarisGold   = "solaris-gold"
)

// Defaults for procedural spaceport prop generation.
const (
	DefaultSpaceportType  = SpaceportTypeLandingBeacon
	DefaultSpaceportStyle = SpaceportStyleOrbitalWhite
	DefaultSpaceportSeed  = int64(1)
)

// SpaceportTypes returns all 8 supported spaceport prop presets in canonical order.
func SpaceportTypes() []string {
	return []string{
		SpaceportTypeLandingBeacon,
		SpaceportTypeCryoContainer,
		SpaceportTypeCustomsGate,
		SpaceportTypeBoardingGantry,
		SpaceportTypeFuelPylon,
		SpaceportTypeFlightKiosk,
		SpaceportTypeCargoHoverbed,
		SpaceportTypeSpaceportPad,
	}
}

// SpaceportStyles returns all 4 supported spaceport styles in canonical order.
func SpaceportStyles() []string {
	return []string{
		SpaceportStyleOrbitalWhite,
		SpaceportStyleFrontierRust,
		SpaceportStyleSyndicateNoir,
		SpaceportStyleSolarisGold,
	}
}

// SpaceportOptions configures procedural sci-fi spaceport terminal, landing pad,
// cryo-cargo, and customs prop generation. Generated assets rest flush on y = 0
// with deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type SpaceportOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SpaceportReport summarizes a generated procedural spaceport prop asset.
type SpaceportReport struct {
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

type spptDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func spptDefaultDims(preset string) (spptDefaults, bool) {
	switch preset {
	case SpaceportTypeLandingBeacon:
		return spptDefaults{Width: 2.2, Depth: 2.2, Height: 4.4}, true
	case SpaceportTypeCryoContainer:
		return spptDefaults{Width: 3.2, Depth: 1.8, Height: 2.1}, true
	case SpaceportTypeCustomsGate:
		return spptDefaults{Width: 3.4, Depth: 1.8, Height: 3.0}, true
	case SpaceportTypeBoardingGantry:
		return spptDefaults{Width: 5.6, Depth: 2.4, Height: 3.1}, true
	case SpaceportTypeFuelPylon:
		return spptDefaults{Width: 2.4, Depth: 2.2, Height: 4.2}, true
	case SpaceportTypeFlightKiosk:
		return spptDefaults{Width: 2.4, Depth: 1.6, Height: 2.7}, true
	case SpaceportTypeCargoHoverbed:
		return spptDefaults{Width: 3.6, Depth: 2.0, Height: 1.65}, true
	case SpaceportTypeSpaceportPad:
		return spptDefaults{Width: 14.0, Depth: 12.0, Height: 5.2}, true
	default:
		return spptDefaults{}, false
	}
}

type spptStyleSpec struct {
	ceramicHullRGB   [3]float32
	ceramicHullRough float32
	ceramicHullMetal float32
	titaniumRGB      [3]float32
	titaniumRough    float32
	titaniumMetal    float32
	blastDeckRGB     [3]float32
	hazardRGB        [3]float32
	rubberRGB        [3]float32
	copperRGB        [3]float32
	accentRGB        [3]float32
	cryoGlassRGB     [3]float32
	beaconCyanRGB    [3]float32
	beaconCyanGain   float32
	strobeAmberRGB   [3]float32
	strobeAmberGain  float32
	holoRGB          [3]float32
	holoGain         float32
	statusGreenRGB   [3]float32
	statusGreenGain  float32
	skyZenith        string
	skyHorizon       string
	skyGround        string
	fogColor         string
	keyHex           string
	fillHex          string
	ambientHex       string
	keyIntensity     float32
	fillInt          float32
	ambientInt       float32
	iblInt           float32
	fogDensity       float32
}

func spptResolveStyle(name string) (string, spptStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultSpaceportStyle
	}
	switch s {
	case SpaceportStyleOrbitalWhite:
		return s, spptStyleSpec{
			ceramicHullRGB:   [3]float32{0.84, 0.87, 0.90},
			ceramicHullRough: 0.30,
			ceramicHullMetal: 0.10,
			titaniumRGB:      [3]float32{0.58, 0.63, 0.69},
			titaniumRough:    0.28,
			titaniumMetal:    0.88,
			blastDeckRGB:     [3]float32{0.20, 0.23, 0.27},
			hazardRGB:        [3]float32{0.92, 0.68, 0.10},
			rubberRGB:        [3]float32{0.10, 0.11, 0.13},
			copperRGB:        [3]float32{0.80, 0.44, 0.24},
			accentRGB:        [3]float32{0.14, 0.44, 0.72},
			cryoGlassRGB:     [3]float32{0.56, 0.80, 0.90},
			beaconCyanRGB:    [3]float32{0.16, 0.92, 1.00},
			beaconCyanGain:   4.4,
			strobeAmberRGB:   [3]float32{1.00, 0.60, 0.12},
			strobeAmberGain:  4.2,
			holoRGB:          [3]float32{0.24, 0.88, 1.00},
			holoGain:         4.6,
			statusGreenRGB:   [3]float32{0.18, 0.96, 0.56},
			statusGreenGain:  3.6,
			skyZenith:        "#0a192f",
			skyHorizon:       "#4c7ca8",
			skyGround:        "#182230",
			fogColor:         "#325474",
			keyHex:           "#f4f9ff",
			fillHex:          "#46b8e8",
			ambientHex:       "#4c6882",
			keyIntensity:     2.25,
			fillInt:          0.95,
			ambientInt:       0.42,
			iblInt:           0.54,
			fogDensity:       0.0022,
		}, nil
	case SpaceportStyleFrontierRust:
		return s, spptStyleSpec{
			ceramicHullRGB:   [3]float32{0.62, 0.40, 0.28},
			ceramicHullRough: 0.62,
			ceramicHullMetal: 0.20,
			titaniumRGB:      [3]float32{0.34, 0.33, 0.31},
			titaniumRough:    0.50,
			titaniumMetal:    0.78,
			blastDeckRGB:     [3]float32{0.22, 0.18, 0.16},
			hazardRGB:        [3]float32{0.86, 0.54, 0.12},
			rubberRGB:        [3]float32{0.13, 0.11, 0.10},
			copperRGB:        [3]float32{0.72, 0.38, 0.20},
			accentRGB:        [3]float32{0.48, 0.22, 0.14},
			cryoGlassRGB:     [3]float32{0.48, 0.66, 0.64},
			beaconCyanRGB:    [3]float32{0.18, 0.84, 0.78},
			beaconCyanGain:   4.0,
			strobeAmberRGB:   [3]float32{1.00, 0.44, 0.08},
			strobeAmberGain:  4.6,
			holoRGB:          [3]float32{0.26, 0.82, 0.72},
			holoGain:         4.2,
			statusGreenRGB:   [3]float32{0.46, 0.90, 0.34},
			statusGreenGain:  3.2,
			skyZenith:        "#2a1610",
			skyHorizon:       "#965634",
			skyGround:        "#2e1c14",
			fogColor:         "#724028",
			keyHex:           "#ffd6b0",
			fillHex:          "#d8743c",
			ambientHex:       "#664232",
			keyIntensity:     2.10,
			fillInt:          0.88,
			ambientInt:       0.38,
			iblInt:           0.46,
			fogDensity:       0.0036,
		}, nil
	case SpaceportStyleSyndicateNoir:
		return s, spptStyleSpec{
			ceramicHullRGB:   [3]float32{0.11, 0.13, 0.17},
			ceramicHullRough: 0.36,
			ceramicHullMetal: 0.32,
			titaniumRGB:      [3]float32{0.38, 0.42, 0.48},
			titaniumRough:    0.26,
			titaniumMetal:    0.90,
			blastDeckRGB:     [3]float32{0.10, 0.11, 0.14},
			hazardRGB:        [3]float32{0.88, 0.24, 0.16},
			rubberRGB:        [3]float32{0.07, 0.07, 0.09},
			copperRGB:        [3]float32{0.76, 0.40, 0.24},
			accentRGB:        [3]float32{0.58, 0.12, 0.28},
			cryoGlassRGB:     [3]float32{0.18, 0.36, 0.50},
			beaconCyanRGB:    [3]float32{0.12, 0.86, 1.00},
			beaconCyanGain:   5.0,
			strobeAmberRGB:   [3]float32{1.00, 0.28, 0.18},
			strobeAmberGain:  4.8,
			holoRGB:          [3]float32{0.22, 0.78, 1.00},
			holoGain:         5.2,
			statusGreenRGB:   [3]float32{0.14, 0.96, 0.76},
			statusGreenGain:  3.8,
			skyZenith:        "#04060c",
			skyHorizon:       "#121c30",
			skyGround:        "#06080e",
			fogColor:         "#0c1424",
			keyHex:           "#c8dcff",
			fillHex:          "#1e90d8",
			ambientHex:       "#202c40",
			keyIntensity:     1.70,
			fillInt:          1.05,
			ambientInt:       0.28,
			iblInt:           0.38,
			fogDensity:       0.0040,
		}, nil
	case SpaceportStyleSolarisGold:
		return s, spptStyleSpec{
			ceramicHullRGB:   [3]float32{0.90, 0.87, 0.80},
			ceramicHullRough: 0.26,
			ceramicHullMetal: 0.14,
			titaniumRGB:      [3]float32{0.84, 0.68, 0.32},
			titaniumRough:    0.22,
			titaniumMetal:    0.94,
			blastDeckRGB:     [3]float32{0.24, 0.22, 0.20},
			hazardRGB:        [3]float32{0.94, 0.72, 0.18},
			rubberRGB:        [3]float32{0.12, 0.11, 0.11},
			copperRGB:        [3]float32{0.86, 0.50, 0.26},
			accentRGB:        [3]float32{0.16, 0.42, 0.54},
			cryoGlassRGB:     [3]float32{0.58, 0.84, 0.86},
			beaconCyanRGB:    [3]float32{0.20, 0.94, 0.92},
			beaconCyanGain:   4.2,
			strobeAmberRGB:   [3]float32{1.00, 0.74, 0.18},
			strobeAmberGain:  4.5,
			holoRGB:          [3]float32{0.32, 0.92, 0.96},
			holoGain:         4.4,
			statusGreenRGB:   [3]float32{0.24, 0.94, 0.58},
			statusGreenGain:  3.4,
			skyZenith:        "#1c2844",
			skyHorizon:       "#d49e5c",
			skyGround:        "#342a22",
			fogColor:         "#a88052",
			keyHex:           "#fff2d6",
			fillHex:          "#f0b868",
			ambientHex:       "#786452",
			keyIntensity:     2.35,
			fillInt:          0.95,
			ambientInt:       0.44,
			iblInt:           0.58,
			fogDensity:       0.0020,
		}, nil
	default:
		return "", spptStyleSpec{}, fmt.Errorf("scene: unsupported spaceport style %q (want one of: %s)", name, strings.Join(SpaceportStyles(), ", "))
	}
}

type spptResolvedOpts struct {
	preset  string
	style   string
	palette spptStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims spptDefaults
	seed    int64
}

func spptIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func spptResolveOptions(opts SpaceportOptions) (spptResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSpaceportType
	}
	defs, ok := spptDefaultDims(preset)
	if !ok {
		return spptResolvedOpts{}, fmt.Errorf("scene: unsupported spaceport type %q (want one of: %s)", opts.Type, strings.Join(SpaceportTypes(), ", "))
	}

	styleName, pal, err := spptResolveStyle(opts.Style)
	if err != nil {
		return spptResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !spptIsPosFinite(w) {
		return spptResolvedOpts{}, fmt.Errorf("scene: spaceport width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !spptIsPosFinite(d) {
		return spptResolvedOpts{}, fmt.Errorf("scene: spaceport depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !spptIsPosFinite(h) {
		return spptResolvedOpts{}, fmt.Errorf("scene: spaceport height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSpaceportSeed
	}

	return spptResolvedOpts{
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

// spptRNG is a deterministic xorshift64* PRNG for spaceport prop generation.
type spptRNG struct {
	state uint64
}

func spptNewRNG(seed int64) *spptRNG {
	s := uint64(seed) ^ 0x5350414345505254
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &spptRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *spptRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *spptRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *spptRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// spptMeshBuilder accumulates geometry for one PBR material slot.
type spptMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type spptBuilderSet struct {
	ceramicHull spptMeshBuilder
	titanium    spptMeshBuilder
	blastDeck   spptMeshBuilder
	hazard      spptMeshBuilder
	rubber      spptMeshBuilder
	copper      spptMeshBuilder
	accent      spptMeshBuilder
	cryoGlass   spptMeshBuilder
	beaconCyan  spptMeshBuilder
	strobeAmber spptMeshBuilder
	holo        spptMeshBuilder
	statusGreen spptMeshBuilder
}

func (bs *spptBuilderSet) AllBuilders() []*spptMeshBuilder {
	return []*spptMeshBuilder{
		&bs.ceramicHull,
		&bs.titanium,
		&bs.blastDeck,
		&bs.hazard,
		&bs.rubber,
		&bs.copper,
		&bs.accent,
		&bs.cryoGlass,
		&bs.beaconCyan,
		&bs.strobeAmber,
		&bs.holo,
		&bs.statusGreen,
	}
}

func spptClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func spptVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func spptVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func spptVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func spptVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func spptVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func spptVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func spptVecNorm(a [3]float64) [3]float64 {
	l := spptVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func spptToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func spptRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func spptPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *spptMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := spptVecSub(c, a)
	ac := spptVecSub(d, a)
	cr := spptVecCross(ab, ac)
	if spptVecLen(cr) < 1e-12 {
		return
	}
	n := spptVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := spptToVec3(n)
	b.Pos = append(b.Pos, spptToVec3(a), spptToVec3(c), spptToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		spptPlanarUV(a, n, uvScale),
		spptPlanarUV(c, n, uvScale),
		spptPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *spptMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := spptVecSub(c, a)
	ad := spptVecSub(e, a)
	cr := spptVecCross(ab, ad)
	if spptVecLen(cr) < 1e-12 {
		cr = spptVecCross(spptVecSub(d, c), spptVecSub(e, c))
		if spptVecLen(cr) < 1e-12 {
			return
		}
	}
	n := spptVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := spptToVec3(n)
	b.Pos = append(b.Pos, spptToVec3(a), spptToVec3(c), spptToVec3(d), spptToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		spptPlanarUV(a, n, uvScale),
		spptPlanarUV(c, n, uvScale),
		spptPlanarUV(d, n, uvScale),
		spptPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *spptMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *spptMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return spptVecAdd(center, spptRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *spptMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := spptVecSub(c, a)
	length := spptVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := spptVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(spptVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := spptVecNorm(spptVecCross(fwd, up))
	orthoUp := spptVecNorm(spptVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return spptVecAdd(base, spptVecAdd(spptVecScale(right, sx), spptVecScale(orthoUp, sy)))
	}
	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)
	b0 := pt(c, -hw, -hh)
	b1 := pt(c, hw, -hh)
	b2 := pt(c, hw, hh)
	b3 := pt(c, -hw, hh)

	b.AddQuad(a0, a1, b1, b0, 1.0)
	b.AddQuad(a1, a2, b2, b1, 1.0)
	b.AddQuad(a2, a3, b3, b2, 1.0)
	b.AddQuad(a3, a0, b0, b3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(b0, b1, b2, b3, 1.0)
}

func (b *spptMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 {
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

		n0 := spptVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := spptVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, spptToVec3(p00), spptToVec3(p01), spptToVec3(p11), spptToVec3(p10))
			b.Nrm = append(b.Nrm, spptToVec3(n0), spptToVec3(n0), spptToVec3(n1), spptToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(p00, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			centerTop := [3]float64{cx, y1, cz}
			b.AddTri(centerTop, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			centerBot := [3]float64{cx, y0, cz}
			b.AddTri(centerBot, p00, p10, 1.0)
		}
	}
}

func (b *spptMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := spptVecSub(c, a)
	length := spptVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := spptVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(spptVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := spptVecNorm(spptVecCross(ref, axis))
	vAxis := spptVecNorm(spptVecCross(axis, uAxis))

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
		return spptVecAdd(base, spptVecAdd(spptVecScale(uAxis, r*ca), spptVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := spptVecAdd(spptVecScale(uAxis, ca*nr), spptVecScale(vAxis, sa*nr))
		return spptVecNorm(spptVecAdd(radial, spptVecScale(axis, na)))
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
			b.Pos = append(b.Pos, spptToVec3(p00), spptToVec3(p10), spptToVec3(p11), spptToVec3(p01))
			b.Nrm = append(b.Nrm, spptToVec3(n0), spptToVec3(n1), spptToVec3(n1), spptToVec3(n0))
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

func (b *spptMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return spptVecNorm([3]float64{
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
				b.Pos = append(b.Pos, spptToVec3(p00), spptToVec3(p01), spptToVec3(p11), spptToVec3(p10))
				b.Nrm = append(b.Nrm,
					spptToVec3(nrm(phi0, th0)),
					spptToVec3(nrm(phi0, th1)),
					spptToVec3(nrm(phi1, th1)),
					spptToVec3(nrm(phi1, th0)),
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

func (b *spptMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := spptVecAdd(center, spptRotEuler(lp, rx, ry, rz))
		n := spptVecNorm(spptRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, spptToVec3(p00), spptToVec3(p01), spptToVec3(p11), spptToVec3(p10))
			b.Nrm = append(b.Nrm, spptToVec3(n00), spptToVec3(n01), spptToVec3(n11), spptToVec3(n10))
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

func (b *spptMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := spptVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = spptToVec3(n)
		}
	}
}

func (b *spptMeshBuilder) InternalAppendFrom(src *spptMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := spptVecAdd(offset, spptRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := spptVecNorm(spptRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, spptToVec3(pr))
		b.Nrm = append(b.Nrm, spptToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func spptAppendSet(dst, src *spptBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func spptSetBoundsY(bs *spptBuilderSet) (float64, float64) {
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

// spptAddHazardStrips adds alternating hazard and blast-deck segments along a horizontal edge.
func spptAddHazardStrips(bs *spptBuilderSet, x0, x1, y0, y1, z0, z1 float64, alongX bool, count int) {
	if count < 2 {
		count = 2
	}
	if alongX {
		step := (x1 - x0) / float64(count)
		for i := range count {
			sx0 := x0 + float64(i)*step
			sx1 := sx0 + step
			if i%2 == 0 {
				bs.hazard.AddBox(sx0, y0, z0, sx1, y1, z1)
			} else {
				bs.blastDeck.AddBox(sx0, y0, z0, sx1, y1, z1)
			}
		}
	} else {
		step := (z1 - z0) / float64(count)
		for i := range count {
			sz0 := z0 + float64(i)*step
			sz1 := sz0 + step
			if i%2 == 0 {
				bs.hazard.AddBox(x0, y0, sz0, x1, y1, sz1)
			} else {
				bs.blastDeck.AddBox(x0, y0, sz0, x1, y1, sz1)
			}
		}
	}
}

// BuildSpaceport generates a deterministic procedural sci-fi spaceport terminal,
// landing pad, cryo-cargo, or customs prop asset aligned flush to y = 0 with clean
// UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildSpaceport(opts SpaceportOptions) (*scenemodel.Built, SpaceportReport, error) {
	norm, err := spptResolveOptions(opts)
	if err != nil {
		return nil, SpaceportReport{}, err
	}

	rng := spptNewRNG(norm.seed)
	var bs spptBuilderSet

	switch norm.preset {
	case SpaceportTypeLandingBeacon:
		spptBuildLandingBeacon(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeCryoContainer:
		spptBuildCryoContainer(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeCustomsGate:
		spptBuildCustomsGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeBoardingGantry:
		spptBuildBoardingGantry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeFuelPylon:
		spptBuildFuelPylon(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeFlightKiosk:
		spptBuildFlightKiosk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeCargoHoverbed:
		spptBuildCargoHoverbed(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SpaceportTypeSpaceportPad:
		spptBuildSpaceportPad(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := spptSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type spptSlot struct {
		name         string
		builder      *spptMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []spptSlot{
		{
			name:      "ceramic_hull",
			builder:   &bs.ceramicHull,
			color:     math3d.Vec4{X: pal.ceramicHullRGB[0], Y: pal.ceramicHullRGB[1], Z: pal.ceramicHullRGB[2], W: 1.0},
			roughness: pal.ceramicHullRough,
			metallic:  pal.ceramicHullMetal,
		},
		{
			name:      "titanium_frame",
			builder:   &bs.titanium,
			color:     math3d.Vec4{X: pal.titaniumRGB[0], Y: pal.titaniumRGB[1], Z: pal.titaniumRGB[2], W: 1.0},
			roughness: pal.titaniumRough,
			metallic:  pal.titaniumMetal,
		},
		{
			name:      "blast_deck",
			builder:   &bs.blastDeck,
			color:     math3d.Vec4{X: pal.blastDeckRGB[0], Y: pal.blastDeckRGB[1], Z: pal.blastDeckRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.22,
		},
		{
			name:      "hazard_stripe",
			builder:   &bs.hazard,
			color:     math3d.Vec4{X: pal.hazardRGB[0], Y: pal.hazardRGB[1], Z: pal.hazardRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.10,
		},
		{
			name:      "docking_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "copper_conduit",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.92,
		},
		{
			name:      "accent_trim",
			builder:   &bs.accent,
			color:     math3d.Vec4{X: pal.accentRGB[0], Y: pal.accentRGB[1], Z: pal.accentRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.24,
		},
		{
			name:         "cryo_glass",
			builder:      &bs.cryoGlass,
			color:        math3d.Vec4{X: pal.cryoGlassRGB[0], Y: pal.cryoGlassRGB[1], Z: pal.cryoGlassRGB[2], W: 0.40},
			roughness:    0.14,
			metallic:     0.08,
			transmission: 0.68,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "beacon_cyan",
			builder:   &bs.beaconCyan,
			color:     math3d.Vec4{X: pal.beaconCyanRGB[0], Y: pal.beaconCyanRGB[1], Z: pal.beaconCyanRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconCyanRGB[0] * pal.beaconCyanGain,
				Y: pal.beaconCyanRGB[1] * pal.beaconCyanGain,
				Z: pal.beaconCyanRGB[2] * pal.beaconCyanGain,
			},
		},
		{
			name:      "strobe_amber",
			builder:   &bs.strobeAmber,
			color:     math3d.Vec4{X: pal.strobeAmberRGB[0], Y: pal.strobeAmberRGB[1], Z: pal.strobeAmberRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.strobeAmberRGB[0] * pal.strobeAmberGain,
				Y: pal.strobeAmberRGB[1] * pal.strobeAmberGain,
				Z: pal.strobeAmberRGB[2] * pal.strobeAmberGain,
			},
		},
		{
			name:        "holo_display",
			builder:     &bs.holo,
			color:       math3d.Vec4{X: pal.holoRGB[0], Y: pal.holoRGB[1], Z: pal.holoRGB[2], W: 0.76},
			roughness:   0.10,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			emissive: math3d.Vec3{
				X: pal.holoRGB[0] * pal.holoGain,
				Y: pal.holoRGB[1] * pal.holoGain,
				Z: pal.holoRGB[2] * pal.holoGain,
			},
		},
		{
			name:      "status_green",
			builder:   &bs.statusGreen,
			color:     math3d.Vec4{X: pal.statusGreenRGB[0], Y: pal.statusGreenRGB[1], Z: pal.statusGreenRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.statusGreenRGB[0] * pal.statusGreenGain,
				Y: pal.statusGreenRGB[1] * pal.statusGreenGain,
				Z: pal.statusGreenRGB[2] * pal.statusGreenGain,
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
			return nil, SpaceportReport{}, fmt.Errorf("scene: spaceport %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, SpaceportReport{}, fmt.Errorf("scene: spaceport %q produced no geometry", norm.preset)
	}

	nodeName := "spaceport_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SpaceportReport{}, err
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

	report := SpaceportReport{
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
// 1. landing-beacon: armored octagonal plinth, stabilizing buttresses,
//    telescoping titanium mast, glowing cyan emitter ring, radar dishes,
//    and amber warning strobe crown
// -----------------------------------------------------------------------------

func spptBuildLandingBeacon(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	baseR := min(w, d) * 0.48
	plinthH := 0.34

	// Heavy octagonal blast-deck plinth and rubber shock skirt.
	bs.blastDeck.AddCylinder(0, 0, 0, baseR, baseR*0.92, plinthH, 8, true, true)
	bs.rubber.AddTorus([3]float64{0, 0.06, 0}, baseR*0.98, 0.045, 16, 6, 0, 0, 0)
	bs.hazard.AddCylinder(0, plinthH, 0, baseR*0.86, baseR*0.82, 0.08, 8, false, true)
	bs.ceramicHull.AddCylinder(0, plinthH+0.08, 0, baseR*0.76, baseR*0.58, 0.56, 8, false, true)
	bs.titanium.AddTorus([3]float64{0, plinthH + 0.64, 0}, baseR*0.56, 0.04, 16, 6, 0, 0, 0)

	// Four angled structural buttress legs anchoring the mast collar to the plinth.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := [3]float64{ca * baseR * 0.84, plinthH + 0.02, sa * baseR * 0.84}
		knee := [3]float64{ca * baseR * 0.34, plinthH + 1.05, sa * baseR * 0.34}
		bs.titanium.AddBeamBetween(foot, knee, 0.14, 0.18)
		bs.ceramicHull.AddOrientedBox(
			[3]float64{ca * baseR * 0.66, plinthH + 0.36, sa * baseR * 0.66},
			[3]float64{0.26, 0.42, 0.22},
			0, -ang, 0,
		)
		// Base perimeter guide lights on each buttress foot.
		bs.beaconCyan.AddOrientedBox(
			[3]float64{ca * baseR * 0.90, plinthH * 0.55, sa * baseR * 0.90},
			[3]float64{0.08, 0.12, 0.22},
			0, -ang, 0,
		)
	}

	// Central armored telescoping titanium mast with ceramic cladding cuffs.
	mastY0 := plinthH + 0.64
	mastTop := h - 0.55
	bs.titanium.AddCylinder(0, mastY0, 0, 0.24, 0.16, mastTop-mastY0, 12, false, true)
	bs.ceramicHull.AddCylinder(0, mastY0+0.12, 0, 0.28, 0.25, 0.58, 8, true, true)
	bs.accent.AddCylinder(0, mastY0+0.72, 0, 0.24, 0.23, 0.26, 8, true, true)

	// Three external copper power conduits rising along the mast into the emitter head.
	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.2
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.copper.AddCylinderBetween(
			[3]float64{ca * 0.34, plinthH + 0.50, sa * 0.34},
			[3]float64{ca * 0.22, mastTop - 0.24, sa * 0.22},
			0.028, 0.024, 8, true, true,
		)
	}

	// Multi-tiered glowing cyan landing guidance emitter ring with protective cage fins.
	headY := mastTop - 0.12
	bs.titanium.AddCylinder(0, headY-0.18, 0, 0.42, 0.46, 0.14, 12, true, true)
	bs.beaconCyan.AddCylinder(0, headY-0.04, 0, 0.36, 0.36, 0.34, 16, false, false)
	bs.cryoGlass.AddCylinder(0, headY-0.06, 0, 0.43, 0.43, 0.38, 16, false, false)
	bs.titanium.AddCylinder(0, headY+0.30, 0, 0.46, 0.34, 0.14, 12, true, true)
	bs.beaconCyan.AddTorus([3]float64{0, headY + 0.13, 0}, 0.52, 0.032, 20, 6, 0, 0, 0)

	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.titanium.AddBeamBetween(
			[3]float64{ca * 0.46, headY - 0.14, sa * 0.46},
			[3]float64{ca * 0.46, headY + 0.38, sa * 0.46},
			0.05, 0.06,
		)
	}

	// Top amber warning strobe dome and twin telemetry antennas (azimuth varied by seed).
	crownY := headY + 0.44
	bs.ceramicHull.AddCylinder(0, crownY, 0, 0.22, 0.14, 0.14, 10, true, true)
	bs.strobeAmber.AddSphere([3]float64{0, crownY + 0.22, 0}, 0.13, 0.16, 0.13, 8, 12)

	dishYaw := rng.RangeF(0, 2.0*math.Pi)
	for i := range 2 {
		ang := dishYaw + float64(i)*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		armEnd := [3]float64{ca * 0.52, headY - 0.48, sa * 0.52}
		bs.titanium.AddBeamBetween([3]float64{ca * 0.18, headY - 0.54, sa * 0.18}, armEnd, 0.06, 0.06)
		bs.ceramicHull.AddCylinderBetween(
			armEnd,
			[3]float64{ca * 0.64, headY - 0.40, sa * 0.64},
			0.08, 0.24, 12, true, true,
		)
		bs.copper.AddCylinderBetween(
			armEnd,
			[3]float64{ca * 0.72, headY - 0.34, sa * 0.72},
			0.02, 0.012, 8, true, true,
		)
	}

	// Lower service junction box with seed-varied green/amber telemetry LEDs.
	bs.ceramicHull.AddBox(-0.22, plinthH+0.16, baseR*0.58, 0.22, plinthH+0.58, baseR*0.78)
	bs.titanium.AddBox(-0.18, plinthH+0.22, baseR*0.77, 0.18, plinthH+0.52, baseR*0.80)
	for i := range 3 {
		lx := -0.10 + float64(i)*0.10
		if rng.Unit() > 0.3 {
			bs.statusGreen.AddBox(lx-0.025, plinthH+0.40, baseR*0.79, lx+0.025, plinthH+0.45, baseR*0.82)
		} else {
			bs.strobeAmber.AddBox(lx-0.025, plinthH+0.40, baseR*0.79, lx+0.025, plinthH+0.45, baseR*0.82)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. cryo-container: intermodal orbital cryo-cargo pod on skid rails with
//    rubber bumpers, titanium roll cage, frosted cryo-glass specimen bay,
//    copper coolant manifolds, and digital cryo-temp telemetry panel
// -----------------------------------------------------------------------------

func spptBuildCryoContainer(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	skidH := 0.18

	// Heavy blast-deck forklift skid rails & rubberized corner docking bumpers.
	bs.blastDeck.AddBox(-hw+0.08, 0, -hd+0.10, hw-0.08, skidH, -hd+0.34)
	bs.blastDeck.AddBox(-hw+0.08, 0, hd-0.34, hw-0.08, skidH, hd-0.10)
	bs.titanium.AddBox(-hw+0.04, skidH-0.04, -hd+0.04, hw-0.04, skidH+0.06, hd-0.04)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (hw - 0.08)
			bz := sz * (hd - 0.08)
			bs.rubber.AddBox(bx-0.10, 0.04, bz-0.10, bx+0.10, skidH+0.16, bz+0.10)
			bs.rubber.AddBox(bx-0.10, h-0.22, bz-0.10, bx+0.10, h-0.02, bz+0.10)
			// Vertical titanium exo-frame corner stanchions.
			bs.titanium.AddBox(bx-0.07, skidH+0.06, bz-0.07, bx+0.07, h-0.06, bz+0.07)
		}
	}

	// Top & bottom perimeter titanium roll cage beams.
	bs.titanium.AddBox(-hw+0.06, h-0.12, -hd+0.04, hw-0.06, h-0.02, -hd+0.14)
	bs.titanium.AddBox(-hw+0.06, h-0.12, hd-0.14, hw-0.06, h-0.02, hd-0.04)
	bs.titanium.AddBox(-hw+0.04, h-0.12, -hd+0.06, -hw+0.14, h-0.02, hd-0.06)
	bs.titanium.AddBox(hw-0.14, h-0.12, -hd+0.06, hw-0.04, h-0.02, hd-0.06)

	// Main insulated ceramic cryo hull shell with recessed central viewport alcove.
	bodyY0 := skidH + 0.08
	bodyY1 := h - 0.14
	bodyX0, bodyX1 := -hw+0.14, hw-0.14
	bodyZ0, bodyZ1 := -hd+0.14, hd-0.14
	bs.ceramicHull.AddBox(bodyX0, bodyY0, bodyZ0, -hw*0.26, bodyY1, bodyZ1)
	bs.ceramicHull.AddBox(hw*0.26, bodyY0, bodyZ0, bodyX1, bodyY1, bodyZ1)
	bs.ceramicHull.AddBox(-hw*0.26, bodyY0, bodyZ0, hw*0.26, bodyY0+0.34, bodyZ1)
	bs.ceramicHull.AddBox(-hw*0.26, bodyY1-0.26, bodyZ0, hw*0.26, bodyY1, bodyZ1)
	bs.ceramicHull.AddBox(-hw*0.26, bodyY0+0.34, bodyZ0, hw*0.26, bodyY1-0.26, -0.05)

	// Ribbed armor strakes & accent livery bands along the ceramic shell.
	for i := range 5 {
		rx := bodyX0 + 0.22 + float64(i)*(bodyX1-bodyX0-0.44)/4.0
		bs.titanium.AddBox(rx-0.035, bodyY1-0.02, bodyZ0-0.02, rx+0.035, bodyY1+0.05, bodyZ1+0.02)
	}
	bs.accent.AddBox(bodyX0-0.01, bodyY0+0.12, bodyZ1-0.02, -hw*0.28, bodyY0+0.30, bodyZ1+0.02)
	bs.accent.AddBox(hw*0.28, bodyY0+0.12, bodyZ1-0.02, bodyX1+0.01, bodyY0+0.30, bodyZ1+0.02)
	spptAddHazardStrips(bs, bodyX0, bodyX1, bodyY0, bodyY0+0.10, bodyZ1-0.01, bodyZ1+0.03, true, 10)

	// Frosted cryo-glass specimen bay revealing chilled internal cryo-cells and glowing core.
	bayY0 := bodyY0 + 0.34
	bayY1 := bodyY1 - 0.26
	bs.cryoGlass.AddBox(-hw*0.25, bayY0, bodyZ1-0.06, hw*0.25, bayY1, bodyZ1-0.01)
	bs.titanium.AddBox(-hw*0.27, bayY0-0.03, bodyZ1-0.04, hw*0.27, bayY0+0.02, bodyZ1+0.03)
	bs.titanium.AddBox(-hw*0.27, bayY1-0.02, bodyZ1-0.04, hw*0.27, bayY1+0.03, bodyZ1+0.03)

	canisters := 3
	for i := range canisters {
		cx := -hw*0.16 + float64(i)*(hw*0.32)/float64(canisters-1)
		fillFrac := rng.RangeF(0.45, 0.92)
		bs.titanium.AddCylinder(cx, bayY0+0.04, 0.22, 0.11, 0.11, bayY1-bayY0-0.08, 10, true, true)
		bs.beaconCyan.AddCylinder(cx, bayY0+0.12, 0.22, 0.122, 0.122, (bayY1-bayY0-0.24)*fillFrac, 10, false, false)
	}

	// Left-end copper cryo-coolant manifold, spherical pressure accumulator & valve wheel.
	bs.titanium.AddBox(bodyX0-0.10, bodyY0+0.20, -0.42, bodyX0+0.02, bodyY1-0.20, 0.42)
	bs.copper.AddCylinderBetween([3]float64{bodyX0 - 0.12, bodyY0 + 0.32, -0.26}, [3]float64{bodyX0 - 0.12, bodyY1 - 0.30, -0.26}, 0.036, 0.036, 8, true, true)
	bs.copper.AddCylinderBetween([3]float64{bodyX0 - 0.12, bodyY0 + 0.32, 0.08}, [3]float64{bodyX0 - 0.12, bodyY1 - 0.30, 0.08}, 0.036, 0.036, 8, true, true)
	bs.titanium.AddSphere([3]float64{bodyX0 - 0.12, bodyY0 + 0.56, 0.28}, 0.14, 0.14, 0.14, 8, 10)
	bs.hazard.AddTorus([3]float64{bodyX0 - 0.18, bodyY0 + 0.86, -0.09}, 0.11, 0.02, 12, 6, 0, 0, math.Pi*0.5)

	// Right-end digital cryo-telemetry console & status beacon.
	bs.titanium.AddBox(bodyX1-0.02, bodyY0+0.55, -0.32, bodyX1+0.08, bodyY1-0.32, 0.32)
	bs.holo.AddBox(bodyX1+0.07, bodyY0+0.64, -0.24, bodyX1+0.10, bodyY1-0.46, 0.24)
	bs.statusGreen.AddBox(bodyX1+0.07, bodyY1-0.42, -0.22, bodyX1+0.10, bodyY1-0.36, -0.08)
	bs.strobeAmber.AddCylinder(bodyX1-0.16, bodyY1, 0, 0.06, 0.05, 0.12, 10, true, true)
}

// -----------------------------------------------------------------------------
// 3. customs-gate: sci-fi orbital terminal security & biometric portal with
//    armored scanner pylons, frosted glass dividers, overhead holo signboard,
//    glowing cyan scanner curtain, and biometric check kiosk
// -----------------------------------------------------------------------------

func spptBuildCustomsGate(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.10

	// Raised anti-slip customs threshold deck with hazard approach edges.
	bs.blastDeck.AddBox(-hw, 0, -hd, hw, deckH, hd)
	spptAddHazardStrips(bs, -hw+0.12, hw-0.12, deckH-0.01, deckH+0.02, hd-0.14, hd-0.02, true, 12)
	spptAddHazardStrips(bs, -hw+0.12, hw-0.12, deckH-0.01, deckH+0.02, -hd+0.02, -hd+0.14, true, 12)

	// Twin sculpted armored scanner pylons framing the central clearance lane.
	laneHW := w * 0.26
	pylonTop := h - 0.52
	for _, sx := range []float64{-1, 1} {
		px0 := sx * laneHW
		px1 := sx * (hw - 0.16)
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		cx := 0.5 * (px0 + px1)
		// Lower armored ceramic base & titanium inner frame.
		bs.ceramicHull.AddBox(px0, deckH, -hd*0.58, px1, deckH+0.88, hd*0.58)
		bs.titanium.AddBox(px0+0.05, deckH+0.88, -hd*0.50, px1-0.05, pylonTop, hd*0.50)
		bs.ceramicHull.AddBox(cx-0.16, deckH+0.88, -hd*0.56, cx+0.16, pylonTop, -hd*0.32)
		bs.ceramicHull.AddBox(cx-0.16, deckH+0.88, hd*0.32, cx+0.16, pylonTop, hd*0.56)
		// Side frosted glass inspection panel.
		bs.cryoGlass.AddBox(cx-0.03, deckH+0.96, -hd*0.32, cx+0.03, pylonTop-0.14, hd*0.32)
		// Rubberized bumper guards facing the walkway.
		innerX := sx * laneHW
		bs.rubber.AddBox(innerX-0.04, deckH+0.10, -hd*0.60, innerX+0.04, deckH+0.84, -hd*0.50)
		bs.rubber.AddBox(innerX-0.04, deckH+0.10, hd*0.50, innerX+0.04, deckH+0.84, hd*0.60)
		// Vertical cyan scanner emitter strips facing inward.
		bs.beaconCyan.AddBox(innerX-0.02, deckH+0.30, -0.10, innerX+0.02, pylonTop-0.16, 0.10)
		// Top pylon clearance strobe.
		bs.strobeAmber.AddCylinder(cx, pylonTop, 0, 0.08, 0.06, 0.14, 10, true, true)
	}

	// Overhead chamfered arch header with accent livery and holo-clearance banner.
	bs.ceramicHull.AddBox(-hw+0.12, pylonTop, -hd*0.54, hw-0.12, h-0.12, hd*0.54)
	bs.titanium.AddBox(-hw+0.20, h-0.12, -hd*0.44, hw-0.20, h, hd*0.44)
	bs.accent.AddBox(-laneHW, pylonTop+0.08, hd*0.52, laneHW, h-0.20, hd*0.58)
	bs.holo.AddBox(-laneHW*0.86, pylonTop+0.14, hd*0.58, laneHW*0.86, h-0.26, hd*0.62)
	// Downward overhead scanner light bar.
	bs.beaconCyan.AddBox(-laneHW+0.06, pylonTop-0.04, -0.10, laneHW-0.06, pylonTop+0.01, 0.10)

	// Translucent holographic vertical scan curtain across the portal.
	bs.holo.AddBox(-laneHW+0.04, deckH+0.14, -0.015, laneHW-0.04, pylonTop-0.06, 0.015)

	// Biometric passport/retinal verification lectern on the front-right approach.
	kx := laneHW + (hw-laneHW)*0.45
	kz := hd * 0.72
	bs.titanium.AddCylinder(kx, deckH, kz, 0.10, 0.08, 0.96, 10, true, true)
	bs.ceramicHull.AddOrientedBox([3]float64{kx, deckH + 1.04, kz}, [3]float64{0.38, 0.10, 0.30}, 0.36, 0, 0)
	bs.holo.AddOrientedBox([3]float64{kx, deckH + 1.11, kz + 0.02}, [3]float64{0.30, 0.03, 0.22}, 0.36, 0, 0)

	// Retractable security bollards and seed-varied lane clearance status LEDs.
	for _, bx := range []float64{-laneHW * 0.55, laneHW * 0.55} {
		bs.titanium.AddCylinder(bx, deckH, -hd*0.68, 0.065, 0.065, 0.52, 10, true, true)
		bs.rubber.AddTorus([3]float64{bx, deckH + 0.44, -hd * 0.68}, 0.07, 0.018, 12, 6, 0, 0, 0)
		if rng.Unit() > 0.35 {
			bs.statusGreen.AddCylinder(bx, deckH+0.52, -hd*0.68, 0.055, 0.045, 0.06, 10, false, true)
		} else {
			bs.strobeAmber.AddCylinder(bx, deckH+0.52, -hd*0.68, 0.055, 0.045, 0.06, 10, false, true)
		}
	}

	// Rear copper power/data conduit bridge feeding the overhead arch.
	bs.copper.AddCylinderBetween([3]float64{-hw + 0.32, deckH + 0.20, -hd * 0.58}, [3]float64{-hw + 0.32, pylonTop + 0.16, -hd * 0.58}, 0.03, 0.03, 8, true, true)
	bs.copper.AddCylinderBetween([3]float64{hw - 0.32, deckH + 0.20, -hd * 0.58}, [3]float64{hw - 0.32, pylonTop + 0.16, -hd * 0.58}, 0.03, 0.03, 8, true, true)
}

// -----------------------------------------------------------------------------
// 4. boarding-gantry: modular airlock boarding bridge / jetway tunnel with
//    ribbed ceramic walls, panoramic frosted viewports, titanium structural
//    arch ribs, rubberized accordion docking collar, and hydraulic support legs
// -----------------------------------------------------------------------------

func spptBuildBoardingGantry(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := 0.88
	roofY := h - 0.18
	deckThick := 0.18

	// Twin hydraulic support leg piers anchored on blast-deck footpads.
	for _, lx := range []float64{-hw * 0.56, hw * 0.56} {
		bs.blastDeck.AddBox(lx-0.36, 0, -hd*0.86, lx+0.36, 0.14, hd*0.86)
		spptAddHazardStrips(bs, lx-0.36, lx+0.36, 0.14, 0.20, hd*0.76, hd*0.86, true, 4)
		for _, sz := range []float64{-1, 1} {
			lz := sz * (hd * 0.62)
			bs.titanium.AddCylinder(lx, 0.14, lz, 0.15, 0.13, deckY-0.14, 10, true, true)
			bs.copper.AddCylinder(lx+0.18, 0.18, lz, 0.04, 0.04, deckY-0.22, 8, true, true)
		}
		// Cross-brace tie beam between paired hydraulic legs.
		bs.titanium.AddBeamBetween([3]float64{lx, 0.32, -hd * 0.62}, [3]float64{lx, deckY - 0.14, hd * 0.62}, 0.08, 0.08)
		bs.titanium.AddBeamBetween([3]float64{lx, 0.32, hd * 0.62}, [3]float64{lx, deckY - 0.14, -hd * 0.62}, 0.08, 0.08)
	}

	// Main elevated boarding tunnel deck and recessed glowing walkway guide strips.
	bs.blastDeck.AddBox(-hw+0.26, deckY-deckThick, -hd*0.88, hw-0.26, deckY, hd*0.88)
	bs.beaconCyan.AddBox(-hw+0.38, deckY-0.01, -hd*0.54, hw-0.38, deckY+0.02, -hd*0.48)
	bs.beaconCyan.AddBox(-hw+0.38, deckY-0.01, hd*0.48, hw-0.38, deckY+0.02, hd*0.54)

	// Terminal-side boarding ramp sloped flush to y = 0.
	rampSteps := 6
	rampX0 := -hw - 0.02
	rampX1 := -hw + 0.26
	bs.blastDeck.AddBox(-hw, 0, -hd*0.78, rampX1, 0.12, hd*0.78)
	for i := range rampSteps {
		t0 := float64(i) / float64(rampSteps)
		t1 := float64(i+1) / float64(rampSteps)
		sy := 0.12 + t1*(deckY-0.12)
		sx0 := rampX0 + t0*(rampX1-rampX0+0.68)
		sx1 := rampX0 + t1*(rampX1-rampX0+0.68)
		bs.blastDeck.AddBox(sx0-0.68, 0, -hd*0.72, sx1-0.68, sy, hd*0.72)
	}

	// Lower ceramic side walls, frosted panoramic viewport strips, and curved roof shell.
	wallX0, wallX1 := -hw+0.28, hw-0.34
	for _, sz := range []float64{-1, 1} {
		wz0 := sz * (hd * 0.78)
		wz1 := sz * (hd * 0.90)
		if wz0 > wz1 {
			wz0, wz1 = wz1, wz0
		}
		bs.ceramicHull.AddBox(wallX0, deckY, wz0, wallX1, deckY+0.86, wz1)
		bs.accent.AddBox(wallX0, deckY+0.32, wz0-sz*0.01, wallX1, deckY+0.48, wz1+sz*0.01)
		bs.cryoGlass.AddBox(wallX0+0.08, deckY+0.86, wz0+0.03, wallX1-0.08, roofY-0.28, wz1-0.03)
		bs.ceramicHull.AddBox(wallX0, roofY-0.28, wz0, wallX1, roofY, wz1)
	}
	bs.ceramicHull.AddBox(wallX0, roofY-0.14, -hd*0.84, wallX1, roofY+0.08, hd*0.84)
	// Interior overhead illumination strip.
	bs.beaconCyan.AddBox(wallX0+0.20, roofY-0.18, -0.14, wallX1-0.20, roofY-0.13, 0.14)

	// External titanium structural arch ribs wrapping the boarding tunnel.
	ribs := 5
	for i := range ribs {
		rx := wallX0 + 0.14 + float64(i)*(wallX1-wallX0-0.28)/float64(ribs-1)
		bs.titanium.AddBox(rx-0.06, deckY-0.12, -hd*0.95, rx+0.06, roofY+0.14, -hd*0.86)
		bs.titanium.AddBox(rx-0.06, deckY-0.12, hd*0.86, rx+0.06, roofY+0.14, hd*0.95)
		bs.titanium.AddBox(rx-0.06, roofY+0.04, -hd*0.95, rx+0.06, roofY+0.16, hd*0.95)
	}

	// Ship-side flexible rubberized accordion docking collar & alignment strobes.
	for i := range 3 {
		ax0 := wallX1 + float64(i)*0.11
		ax1 := ax0 + 0.085
		expand := 0.05 * float64(i%2)
		bs.rubber.AddBox(ax0, deckY-0.10-expand, -hd*0.92-expand, ax1, roofY+0.08+expand, -hd*0.76)
		bs.rubber.AddBox(ax0, deckY-0.10-expand, hd*0.76, ax1, roofY+0.08+expand, hd*0.92+expand)
		bs.rubber.AddBox(ax0, roofY-0.12, -hd*0.92-expand, ax1, roofY+0.10+expand, hd*0.92+expand)
		bs.rubber.AddBox(ax0, deckY-0.18-expand, -hd*0.92-expand, ax1, deckY+0.02, hd*0.92+expand)
	}
	bs.strobeAmber.AddBox(hw-0.04, roofY+0.02, -hd*0.78, hw+0.04, roofY+0.16, -hd*0.64)
	bs.strobeAmber.AddBox(hw-0.04, roofY+0.02, hd*0.64, hw+0.04, roofY+0.16, hd*0.78)

	// Underslung copper umbilical conduit pipes & seed-varied roof comm fin.
	bs.copper.AddCylinderBetween([3]float64{wallX0, deckY - 0.24, -0.22}, [3]float64{wallX1, deckY - 0.24, -0.22}, 0.04, 0.04, 8, true, true)
	bs.copper.AddCylinderBetween([3]float64{wallX0, deckY - 0.24, 0.22}, [3]float64{wallX1, deckY - 0.24, 0.22}, 0.04, 0.04, 8, true, true)
	finX := rng.RangeF(-hw*0.25, hw*0.25)
	bs.titanium.AddBox(finX-0.24, roofY+0.08, -0.05, finX+0.24, roofY+0.28, 0.05)
	bs.statusGreen.AddBox(finX-0.12, roofY+0.26, -0.04, finX+0.12, roofY+0.31, 0.04)
}

// -----------------------------------------------------------------------------
// 5. fuel-pylon: orbital propellant & plasma refueling tower with blast base,
//    twin vertical cryo-fuel tanks, copper manifold piping, articulated
//    overhead refueling boom arm, and operator pressure console
// -----------------------------------------------------------------------------

func spptBuildFuelPylon(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.26

	// Blast-shielded anchor plinth with perimeter hazard striping.
	bs.blastDeck.AddBox(-hw*0.86, 0, -hd*0.86, hw*0.86, baseH, hd*0.86)
	spptAddHazardStrips(bs, -hw*0.86, hw*0.86, baseH-0.02, baseH+0.04, hd*0.74, hd*0.86, true, 8)
	spptAddHazardStrips(bs, -hw*0.86, hw*0.86, baseH-0.02, baseH+0.04, -hd*0.86, -hd*0.74, true, 8)

	// Central titanium structural spine tower.
	spineTop := h - 0.65
	bs.titanium.AddBox(-0.24, baseH, -0.24, 0.24, spineTop, 0.24)
	for _, sy := range []float64{baseH + 0.70, baseH + 1.55, baseH + 2.40} {
		if sy < spineTop-0.20 {
			bs.ceramicHull.AddBox(-0.34, sy, -0.34, 0.34, sy+0.16, 0.34)
		}
	}

	// Twin vertical pressurized propellant tanks with dome caps, titanium straps & glowing sight gauges.
	tankH := min(2.35, spineTop-baseH-0.38)
	for _, sx := range []float64{-1, 1} {
		tx := sx * 0.56
		tz := -0.10
		bs.ceramicHull.AddCylinder(tx, baseH+0.22, tz, 0.30, 0.30, tankH, 14, true, true)
		bs.ceramicHull.AddSphere([3]float64{tx, baseH + 0.22 + tankH, tz}, 0.30, 0.22, 0.30, 8, 12)
		bs.ceramicHull.AddSphere([3]float64{tx, baseH + 0.22, tz}, 0.30, 0.16, 0.30, 6, 12)
		// Strapping bands & accent stripe.
		for _, frac := range []float64{0.22, 0.52, 0.82} {
			ry := baseH + 0.22 + tankH*frac
			bs.titanium.AddTorus([3]float64{tx, ry, tz}, 0.315, 0.028, 16, 6, 0, 0, 0)
			bs.titanium.AddBeamBetween([3]float64{0, ry, tz}, [3]float64{tx, ry, tz}, 0.10, 0.08)
		}
		bs.accent.AddCylinder(tx, baseH+0.22+tankH*0.58, tz, 0.308, 0.308, 0.22, 14, false, false)
		// Vertical illuminated fuel level sight gauge.
		lvl := rng.RangeF(0.45, 0.90)
		bs.beaconCyan.AddBox(tx-0.04, baseH+0.42, tz+0.29, tx+0.04, baseH+0.42+(tankH-0.44)*lvl, tz+0.33)
		// Copper feed riser from tank crown into spine manifold.
		bs.copper.AddCylinderBetween([3]float64{tx, baseH + 0.42 + tankH, tz}, [3]float64{tx * 0.32, spineTop - 0.18, tz}, 0.042, 0.042, 8, true, true)
	}

	// Articulated overhead refueling boom arm extending forward with counterweight & docking nozzle.
	boomYaw := rng.RangeF(-0.35, 0.35)
	pivot := [3]float64{0, spineTop - 0.10, 0}
	boomDir := spptRotEuler([3]float64{0, 0.28, 1.05}, 0, boomYaw, 0)
	elbow := spptVecAdd(pivot, boomDir)
	dropDir := spptRotEuler([3]float64{0, -0.82, 0.28}, 0, boomYaw, 0)
	nozzle := spptVecAdd(elbow, dropDir)
	counter := spptVecAdd(pivot, spptRotEuler([3]float64{0, -0.06, -0.58}, 0, boomYaw, 0))

	bs.titanium.AddSphere(pivot, 0.22, 0.20, 0.22, 8, 12)
	bs.titanium.AddBeamBetween(counter, elbow, 0.14, 0.16)
	bs.hazard.AddOrientedBox(counter, [3]float64{0.32, 0.24, 0.28}, 0, boomYaw, 0)
	bs.copper.AddCylinderBetween(pivot, elbow, 0.055, 0.050, 10, true, true)
	bs.rubber.AddCylinderBetween(elbow, nozzle, 0.062, 0.052, 10, true, true)
	bs.titanium.AddCylinderBetween(nozzle, spptVecAdd(nozzle, [3]float64{0, -0.22, 0}), 0.09, 0.06, 10, true, true)
	bs.beaconCyan.AddTorus(spptVecAdd(nozzle, [3]float64{0, -0.14, 0}), 0.085, 0.018, 12, 6, 0, 0, 0)

	// Front operator valve & pressure readout console.
	bs.ceramicHull.AddBox(-0.38, baseH, hd*0.36, 0.38, baseH+1.02, hd*0.72)
	bs.titanium.AddOrientedBox([3]float64{0, baseH + 1.08, hd * 0.56}, [3]float64{0.70, 0.10, 0.34}, 0.38, 0, 0)
	bs.holo.AddOrientedBox([3]float64{0, baseH + 1.14, hd * 0.58}, [3]float64{0.58, 0.03, 0.22}, 0.38, 0, 0)
	bs.statusGreen.AddBox(-0.24, baseH+0.78, hd*0.71, -0.10, baseH+0.86, hd*0.75)
	bs.strobeAmber.AddBox(0.10, baseH+0.78, hd*0.71, 0.24, baseH+0.86, hd*0.75)

	// Top mast amber warning beacon crown.
	bs.titanium.AddCylinder(0, spineTop, 0, 0.12, 0.08, 0.34, 10, true, true)
	bs.strobeAmber.AddSphere([3]float64{0, spineTop + 0.44, 0}, 0.11, 0.14, 0.11, 8, 12)
}

// -----------------------------------------------------------------------------
// 6. flight-kiosk: orbital departure/arrival holo-kiosk and baggage check-in
//    console with beveled plinth, touchscreen pedestal, arched holographic
//    departure board, and luggage scanner belt
// -----------------------------------------------------------------------------

func spptBuildFlightKiosk(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.14

	// Beveled ceramic terminal plinth with glowing perimeter base accent.
	bs.blastDeck.AddBox(-hw, 0, -hd, hw, baseH, hd)
	bs.beaconCyan.AddBox(-hw+0.08, baseH-0.02, hd-0.04, hw-0.08, baseH+0.02, hd+0.01)

	// Left-side passenger touchscreen check-in pedestal.
	pedX := -hw * 0.32
	bs.ceramicHull.AddBox(pedX-0.46, baseH, -hd*0.42, pedX+0.46, baseH+1.04, hd*0.46)
	bs.accent.AddBox(pedX-0.48, baseH+0.30, -hd*0.36, pedX+0.48, baseH+0.52, hd*0.48)
	bs.titanium.AddOrientedBox([3]float64{pedX, baseH + 1.12, 0.08}, [3]float64{0.84, 0.10, 0.56}, 0.40, 0, 0)
	bs.holo.AddOrientedBox([3]float64{pedX, baseH + 1.18, 0.11}, [3]float64{0.72, 0.03, 0.42}, 0.40, 0, 0)

	// Right-side integrated luggage scanner conveyor belt & frosted hood.
	bagX0, bagX1 := hw*0.10, hw-0.12
	bs.titanium.AddBox(bagX0, baseH, -hd*0.58, bagX1, baseH+0.58, hd*0.58)
	bs.rubber.AddBox(bagX0+0.06, baseH+0.58, -hd*0.54, bagX1-0.06, baseH+0.64, hd*0.54)
	// Frosted cryo-glass scanner tunnel arch over the belt.
	bs.ceramicHull.AddBox(bagX0+0.02, baseH+0.64, -hd*0.26, bagX0+0.12, baseH+1.26, hd*0.26)
	bs.ceramicHull.AddBox(bagX1-0.12, baseH+0.64, -hd*0.26, bagX1-0.02, baseH+1.26, hd*0.26)
	bs.ceramicHull.AddBox(bagX0+0.02, baseH+1.16, -hd*0.26, bagX1-0.02, baseH+1.28, hd*0.26)
	bs.cryoGlass.AddBox(bagX0+0.12, baseH+0.66, -hd*0.22, bagX1-0.12, baseH+1.16, hd*0.22)
	bs.statusGreen.AddBox(bagX0+0.14, baseH+1.20, hd*0.24, bagX1-0.14, baseH+1.25, hd*0.28)

	// Tall rear titanium arch frame supporting the holographic departure/arrival board.
	archY1 := h - 0.12
	bs.titanium.AddBox(-hw+0.14, baseH, -hd*0.64, -hw+0.30, archY1, -hd*0.44)
	bs.titanium.AddBox(hw-0.30, baseH, -hd*0.64, hw-0.14, archY1, -hd*0.44)
	bs.ceramicHull.AddBox(-hw+0.10, archY1-0.22, -hd*0.68, hw-0.10, archY1, -hd*0.36)
	bs.copper.AddCylinderBetween([3]float64{-hw + 0.22, baseH + 0.14, -hd * 0.66}, [3]float64{-hw + 0.22, archY1 - 0.22, -hd * 0.66}, 0.028, 0.028, 8, true, true)

	// Main translucent holographic flight schedule board + seed-varied glowing route rows.
	boardY0 := baseH + 1.38
	boardY1 := archY1 - 0.28
	bs.holo.AddBox(-hw+0.36, boardY0, -hd*0.52, hw-0.36, boardY1, -hd*0.48)
	rows := 4
	for r := range rows {
		ry := boardY1 - 0.12 - float64(r)*(boardY1-boardY0-0.20)/float64(rows-1)
		barW := (w - 1.10) * rng.RangeF(0.45, 0.92)
		bs.beaconCyan.AddBox(-hw+0.44, ry-0.028, -hd*0.48, -hw+0.44+barW, ry+0.028, -hd*0.44)
		if rng.Unit() > 0.28 {
			bs.statusGreen.AddBox(hw-0.56, ry-0.028, -hd*0.48, hw-0.44, ry+0.028, -hd*0.44)
		} else {
			bs.strobeAmber.AddBox(hw-0.56, ry-0.028, -hd*0.48, hw-0.44, ry+0.028, -hd*0.44)
		}
	}

	// Overhead gate status strobe crown.
	bs.strobeAmber.AddBox(-0.26, archY1, -hd*0.58, 0.26, h, -hd*0.46)
}

// -----------------------------------------------------------------------------
// 7. cargo-hoverbed: anti-gravity orbital freight sled with beveled ceramic
//    chassis, rubber bumpers, four underslung glowing cyan repulsor thrusters,
//    operator stanchion, and seed-varied secured cryo-cargo crates
// -----------------------------------------------------------------------------

func spptBuildCargoHoverbed(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	hoverClear := 0.24
	deckTop := 0.62

	// Four underslung repulsor thruster pods resting on deployable landing skids (grounded at y = 0).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tx := sx * (hw - 0.48)
			tz := sz * (hd - 0.36)
			// Grounded landing footpad beneath each repulsor pod.
			bs.blastDeck.AddCylinder(tx, 0, tz, 0.24, 0.20, 0.08, 10, true, true)
			bs.titanium.AddCylinder(tx, 0.08, tz, 0.10, 0.14, hoverClear-0.04, 10, false, true)
			// Glowing cyan repulsor emitter ring.
			bs.titanium.AddTorus([3]float64{tx, hoverClear + 0.04, tz}, 0.26, 0.045, 16, 6, 0, 0, 0)
			bs.beaconCyan.AddTorus([3]float64{tx, hoverClear, tz}, 0.22, 0.032, 16, 6, 0, 0, 0)
			bs.beaconCyan.AddCylinder(tx, hoverClear-0.02, tz, 0.16, 0.18, 0.05, 12, true, true)
		}
	}

	// Main beveled ceramic hoverbed chassis and titanium cargo deck.
	bs.ceramicHull.AddBox(-hw+0.14, hoverClear+0.04, -hd+0.12, hw-0.14, deckTop-0.06, hd-0.12)
	bs.blastDeck.AddBox(-hw+0.20, deckTop-0.06, -hd+0.18, hw-0.46, deckTop, hd-0.18)

	// Perimeter rubberized docking bumpers & corner hazard fenders.
	bs.rubber.AddBox(-hw, hoverClear+0.08, -hd+0.20, -hw+0.14, deckTop-0.04, hd-0.20)
	bs.rubber.AddBox(hw-0.14, hoverClear+0.08, -hd+0.20, hw, deckTop-0.04, hd-0.20)
	bs.rubber.AddBox(-hw+0.20, hoverClear+0.08, -hd, hw-0.20, deckTop-0.04, -hd+0.12)
	bs.rubber.AddBox(-hw+0.20, hoverClear+0.08, hd-0.12, hw-0.20, deckTop-0.04, hd)
	spptAddHazardStrips(bs, -hw+0.24, hw-0.24, deckTop-0.12, deckTop-0.04, hd-0.14, hd-0.08, true, 10)
	spptAddHazardStrips(bs, -hw+0.24, hw-0.24, deckTop-0.12, deckTop-0.04, -hd+0.08, -hd+0.14, true, 10)

	// Recessed titanium cargo tie-down rails along deck.
	for _, rz := range []float64{-hd * 0.54, 0, hd * 0.54} {
		bs.titanium.AddBox(-hw+0.26, deckTop, rz-0.04, hw-0.52, deckTop+0.03, rz+0.04)
	}

	// Rear operator control stanchion, holo-manifest display, copper power pack & warning strobe.
	cabX0, cabX1 := hw-0.46, hw-0.16
	bs.ceramicHull.AddBox(cabX0, deckTop-0.06, -hd+0.20, cabX1, h-0.30, hd-0.20)
	bs.titanium.AddOrientedBox([3]float64{cabX0 - 0.04, h - 0.36, 0}, [3]float64{0.18, 0.08, 0.72}, 0, 0, -0.45)
	bs.holo.AddOrientedBox([3]float64{cabX0 - 0.08, h - 0.31, 0}, [3]float64{0.04, 0.16, 0.60}, 0, 0, -0.45)
	bs.copper.AddCylinder(cabX1-0.08, deckTop+0.04, -hd*0.44, 0.09, 0.09, 0.58, 10, true, true)
	bs.copper.AddCylinder(cabX1-0.08, deckTop+0.04, hd*0.44, 0.09, 0.09, 0.58, 10, true, true)
	bs.strobeAmber.AddCylinder(0.5*(cabX0+cabX1), h-0.30, 0, 0.08, 0.06, 0.24, 10, true, true)

	// Front dual headlights.
	bs.beaconCyan.AddBox(-hw-0.01, hoverClear+0.16, -hd*0.56, -hw+0.04, hoverClear+0.28, -hd*0.30)
	bs.beaconCyan.AddBox(-hw-0.01, hoverClear+0.16, hd*0.30, -hw+0.04, hoverClear+0.28, hd*0.56)

	// Secured cargo crates on the flatbed (heights & accents varied by seed).
	crateX := []float64{-hw + 0.76, -0.06}
	for i, cx := range crateX {
		ch := rng.RangeF(0.58, h-deckTop-0.14)
		cw := 0.86
		cd := d * 0.62
		bs.ceramicHull.AddBox(cx-cw*0.5, deckTop+0.03, -cd*0.5, cx+cw*0.5, deckTop+0.03+ch, cd*0.5)
		bs.titanium.AddBox(cx-cw*0.52, deckTop+0.03+ch-0.08, -cd*0.52, cx+cw*0.52, deckTop+0.05+ch, cd*0.52)
		bs.accent.AddBox(cx-cw*0.46, deckTop+0.14, cd*0.50, cx+cw*0.46, deckTop+0.30, cd*0.52)
		if i == 0 {
			bs.cryoGlass.AddBox(cx-0.22, deckTop+0.34, cd*0.48, cx+0.22, deckTop+0.34+ch*0.38, cd*0.52)
			bs.statusGreen.AddBox(cx+0.28, deckTop+0.38, cd*0.49, cx+0.38, deckTop+0.46, cd*0.53)
		} else {
			bs.hazard.AddBox(cx-0.36, deckTop+0.03+ch, -0.08, cx+0.36, deckTop+0.07+ch, 0.08)
		}
	}
}

// -----------------------------------------------------------------------------
// 8. spaceport-pad: assembled sci-fi spaceport landing bay & terminal vignette
//    combining an octagonal blast landing deck with illuminated touchdown ring,
//    armored terminal bulkhead wall, landing beacons, fuel pylon, boarding
//    gantry, customs gate, flight kiosk, cryo-container, and cargo hoverbed
// -----------------------------------------------------------------------------

func spptBuildSpaceportPad(bs *spptBuilderSet, w, d, h float64, rng *spptRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.24

	// Main armored blast deck apron with perimeter hazard curbs.
	bs.blastDeck.AddBox(-hw, 0, -hd, hw, deckH, hd)
	spptAddHazardStrips(bs, -hw+0.20, hw-0.20, deckH-0.02, deckH+0.03, hd-0.28, hd-0.06, true, 24)
	spptAddHazardStrips(bs, -hw+0.20, hw-0.20, deckH-0.02, deckH+0.03, -hd+0.06, -hd+0.28, true, 24)

	// Central octagonal landing touchdown pad with recessed glowing cyan guidance rings & H-markings.
	padCX, padCZ := -0.40, 0.40
	bs.titanium.AddCylinder(padCX, deckH, padCZ, 3.65, 3.45, 0.08, 8, false, true)
	bs.blastDeck.AddCylinder(padCX, deckH+0.08, padCZ, 3.32, 3.32, 0.03, 8, false, true)
	bs.beaconCyan.AddTorus([3]float64{padCX, deckH + 0.11, padCZ}, 3.12, 0.045, 32, 6, 0, 0, 0)
	bs.strobeAmber.AddTorus([3]float64{padCX, deckH + 0.11, padCZ}, 2.35, 0.028, 32, 6, 0, 0, 0)
	// Pad touchdown alignment bars.
	bs.hazard.AddBox(padCX-1.25, deckH+0.10, padCZ-1.15, padCX-0.95, deckH+0.12, padCZ+1.15)
	bs.hazard.AddBox(padCX+0.95, deckH+0.10, padCZ-1.15, padCX+1.25, deckH+0.12, padCZ+1.15)
	bs.hazard.AddBox(padCX-0.95, deckH+0.10, padCZ-0.16, padCX+0.95, deckH+0.12, padCZ+0.16)

	// Rear armored orbital terminal bulkhead wall with observation window & overhang canopy.
	backZ := -hd + 0.42
	wallH := h - 0.35
	bs.ceramicHull.AddBox(-hw+0.18, deckH, backZ-0.24, hw-0.18, wallH, backZ+0.12)
	bs.titanium.AddBox(-hw+0.14, wallH-0.26, backZ-0.26, hw-0.14, wallH+0.12, backZ+1.15)
	bs.beaconCyan.AddBox(-hw+0.80, wallH-0.30, backZ+0.70, hw-0.80, wallH-0.24, backZ+0.86)
	bs.cryoGlass.AddBox(-hw*0.48, deckH+1.60, backZ+0.08, hw*0.48, wallH-0.56, backZ+0.18)
	for i := range 7 {
		rx := -hw + 0.50 + (w-1.0)*float64(i)/6.0
		bs.titanium.AddBox(rx-0.08, deckH, backZ+0.10, rx+0.08, wallH-0.26, backZ+0.28)
	}
	bs.copper.AddCylinderBetween([3]float64{-hw + 0.35, wallH - 0.44, backZ + 0.32}, [3]float64{hw - 0.35, wallH - 0.44, backZ + 0.32}, 0.06, 0.06, 10, true, true)

	// 1. Two corner landing beacons framing the front touchdown zone.
	var beaconL spptBuilderSet
	spptBuildLandingBeacon(&beaconL, 2.2, 2.2, 4.4, rng)
	spptAppendSet(bs, &beaconL, [3]float64{-hw * 0.72, deckH, hd * 0.64}, 0, 0.35, 0, 0.88)

	var beaconR spptBuilderSet
	spptBuildLandingBeacon(&beaconR, 2.2, 2.2, 4.4, rng)
	spptAppendSet(bs, &beaconR, [3]float64{hw * 0.70, deckH, hd * 0.64}, 0, -0.35, 0, 0.88)

	// 2. Fuel pylon positioned at rear-left of the landing pad.
	var fuel spptBuilderSet
	spptBuildFuelPylon(&fuel, 2.4, 2.2, 4.2, rng)
	spptAppendSet(bs, &fuel, [3]float64{-hw * 0.68, deckH, -hd * 0.46}, 0, 0.52, 0, 0.92)

	// 3. Boarding gantry extending from the right terminal apron toward the pad.
	var gantry spptBuilderSet
	spptBuildBoardingGantry(&gantry, 5.6, 2.4, 3.1, rng)
	spptAppendSet(bs, &gantry, [3]float64{hw * 0.50, deckH, -0.45}, 0, math.Pi, 0, 0.82)

	// 4. Customs gate and flight kiosk along the rear-right passenger concourse.
	var gate spptBuilderSet
	spptBuildCustomsGate(&gate, 3.4, 1.8, 3.0, rng)
	spptAppendSet(bs, &gate, [3]float64{hw * 0.22, deckH, -hd * 0.62}, 0, 0, 0, 0.86)

	var kiosk spptBuilderSet
	spptBuildFlightKiosk(&kiosk, 2.4, 1.6, 2.7, rng)
	spptAppendSet(bs, &kiosk, [3]float64{-hw * 0.22, deckH, -hd * 0.64}, 0, 0.14, 0, 0.86)

	// 5. Cryo-container and cargo hoverbed staged on the front-left freight apron.
	var cryo spptBuilderSet
	spptBuildCryoContainer(&cryo, 3.2, 1.8, 2.1, rng)
	spptAppendSet(bs, &cryo, [3]float64{-hw * 0.66, deckH, 0.60}, 0, math.Pi*0.46, 0, 0.84)

	var sled spptBuilderSet
	spptBuildCargoHoverbed(&sled, 3.6, 2.0, 1.65, rng)
	spptAppendSet(bs, &sled, [3]float64{hw * 0.44, deckH, hd * 0.52}, 0, -0.42, 0, 0.86)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with orbital port lighting
// -----------------------------------------------------------------------------

// BuildSpaceportSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// spaceport GLB asset under style-matched orbital terminal lighting.
func BuildSpaceportSceneDoc(glbRelPath string, report SpaceportReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.6, radius*2.42)

	az := 0.54
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.30, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := spptLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := spptResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = spptResolveStyle(DefaultSpaceportStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.05)
	fogMaxOp := float32(0.40)

	modelID := "spaceport_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    spptRoundF32(camX),
			Y:    spptRoundF32(camY),
			PosZ: spptRoundF32(camZ),
			RotX: spptRoundF32(camPitch),
			RotY: spptRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "orbital_key",
			Name: "Orbital Key Light",
			X:    spptRoundF32(cx - dist*0.66),
			Y:    spptRoundF32(cy + dist*1.12),
			PosZ: spptRoundF32(cz + dist*0.62),
			RotX: -0.60,
			RotY: -0.66,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "apron_fill",
			Name: "Apron Beacon Fill",
			X:    spptRoundF32(cx + spanX*0.74),
			Y:    spptRoundF32(max(2.2, spanY*0.88)),
			PosZ: spptRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     spptRoundF32(max(18.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Spaceport " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Spaceport - " + report.Type,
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

// BuildSpaceportSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated spaceport asset.
func BuildSpaceportSceneYAML(glbRelPath string, report SpaceportReport) ([]byte, error) {
	doc := BuildSpaceportSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate spaceport scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode spaceport scene: %w", err)
	}
	return raw, nil
}

func spptLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(spptClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func spptRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
