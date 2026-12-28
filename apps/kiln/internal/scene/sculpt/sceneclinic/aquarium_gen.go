package sceneclinic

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

// Supported procedural aquarium, marine-lab, and underwater exhibit presets for BuildAquarium.
const (
	AquariumTypeGlassTunnel     = "glass-tunnel"
	AquariumTypeCoralTank       = "coral-tank"
	AquariumTypeTouchPool       = "touch-pool"
	AquariumTypeJellyfishTank   = "jellyfish-tank"
	AquariumTypeDiveBell        = "dive-bell"
	AquariumTypeObservationDeck = "observation-deck"
	AquariumTypeFiltrationUnit  = "filtration-unit"
	AquariumTypeAquariumHall    = "aquarium-hall"
)

// Supported visual styles for procedural aquarium and marine-lab assets.
const (
	AquariumStyleDeepOcean      = "deep-ocean"
	AquariumStyleTropicalReef   = "tropical-reef"
	AquariumStyleBioluminescent = "bioluminescent"
	AquariumStyleBrassNautilus  = "brass-nautilus"
)

// Defaults for procedural aquarium and marine-lab prop generation.
const (
	DefaultAquariumType  = AquariumTypeGlassTunnel
	DefaultAquariumStyle = AquariumStyleDeepOcean
	DefaultAquariumSeed  = int64(1)
)

// AquariumTypes returns all 8 supported aquarium and marine-lab presets in canonical order.
func AquariumTypes() []string {
	return []string{
		AquariumTypeGlassTunnel,
		AquariumTypeCoralTank,
		AquariumTypeTouchPool,
		AquariumTypeJellyfishTank,
		AquariumTypeDiveBell,
		AquariumTypeObservationDeck,
		AquariumTypeFiltrationUnit,
		AquariumTypeAquariumHall,
	}
}

// AquariumStyles returns all 4 supported aquarium styles in canonical order.
func AquariumStyles() []string {
	return []string{
		AquariumStyleDeepOcean,
		AquariumStyleTropicalReef,
		AquariumStyleBioluminescent,
		AquariumStyleBrassNautilus,
	}
}

// AquariumOptions configures procedural aquarium, marine-lab, and underwater exhibit generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR material slots.
type AquariumOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// AquariumReport summarizes a generated procedural aquarium or marine-lab asset.
type AquariumReport struct {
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
	HasEmissive bool           `json:"hasEmissive"`
}

type aqrmDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func aqrmDefaultDims(preset string) (aqrmDefaults, bool) {
	switch preset {
	case AquariumTypeGlassTunnel:
		return aqrmDefaults{Width: 3.60, Depth: 5.40, Height: 3.10}, true
	case AquariumTypeCoralTank:
		return aqrmDefaults{Width: 3.40, Depth: 1.65, Height: 2.85}, true
	case AquariumTypeTouchPool:
		return aqrmDefaults{Width: 3.20, Depth: 2.30, Height: 1.25}, true
	case AquariumTypeJellyfishTank:
		return aqrmDefaults{Width: 1.80, Depth: 1.80, Height: 3.40}, true
	case AquariumTypeDiveBell:
		return aqrmDefaults{Width: 2.60, Depth: 2.40, Height: 3.10}, true
	case AquariumTypeObservationDeck:
		return aqrmDefaults{Width: 4.00, Depth: 2.20, Height: 1.45}, true
	case AquariumTypeFiltrationUnit:
		return aqrmDefaults{Width: 2.80, Depth: 1.70, Height: 2.35}, true
	case AquariumTypeAquariumHall:
		return aqrmDefaults{Width: 9.20, Depth: 8.40, Height: 3.80}, true
	default:
		return aqrmDefaults{}, false
	}
}

type aqrmStylePalette struct {
	acrylicGlass math3d.Vec4
	waterVolume  math3d.Vec4
	brushedSteel math3d.Vec4
	darkHull     math3d.Vec4
	accentMetal  math3d.Vec4
	reefSand     math3d.Vec4
	coralPrimary math3d.Vec4
	coralAccent  math3d.Vec4
	basaltRock   math3d.Vec4
	pvcPipe      math3d.Vec4
	deckWood     math3d.Vec4
	reefLampBase math3d.Vec4
	reefLampEmit math3d.Vec3
	biolumBase   math3d.Vec4
	biolumEmit   math3d.Vec3
	skyZenith    string
	skyHorizon   string
	skyGround    string
	ambientHex   string
	fogHex       string
	keyHex       string
	rimHex       string
	pointHex     string
	ambInt       float32
	iblInt       float32
	keyInt       float32
	rimInt       float32
	pointInt     float32
	fogDensity   float32
	exposure     float32
}

func aqrmResolveStyle(style string) (string, aqrmStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultAquariumStyle
	}
	switch s {
	case AquariumStyleDeepOcean:
		return s, aqrmStylePalette{
			acrylicGlass: math3d.Vec4{X: 0.42, Y: 0.78, Z: 0.92, W: 0.30},
			waterVolume:  math3d.Vec4{X: 0.06, Y: 0.34, Z: 0.56, W: 0.46},
			brushedSteel: math3d.Vec4{X: 0.58, Y: 0.64, Z: 0.70, W: 1.0},
			darkHull:     math3d.Vec4{X: 0.13, Y: 0.17, Z: 0.22, W: 1.0},
			accentMetal:  math3d.Vec4{X: 0.74, Y: 0.79, Z: 0.84, W: 1.0},
			reefSand:     math3d.Vec4{X: 0.66, Y: 0.64, Z: 0.54, W: 1.0},
			coralPrimary: math3d.Vec4{X: 0.86, Y: 0.34, Z: 0.42, W: 1.0},
			coralAccent:  math3d.Vec4{X: 0.90, Y: 0.58, Z: 0.24, W: 1.0},
			basaltRock:   math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.25, W: 1.0},
			pvcPipe:      math3d.Vec4{X: 0.28, Y: 0.35, Z: 0.42, W: 1.0},
			deckWood:     math3d.Vec4{X: 0.30, Y: 0.24, Z: 0.19, W: 1.0},
			reefLampBase: math3d.Vec4{X: 0.72, Y: 0.94, Z: 1.00, W: 1.0},
			reefLampEmit: math3d.Vec3{X: 1.25, Y: 2.35, Z: 3.10},
			biolumBase:   math3d.Vec4{X: 0.38, Y: 0.95, Z: 0.92, W: 1.0},
			biolumEmit:   math3d.Vec3{X: 0.45, Y: 2.85, Z: 2.75},
			skyZenith:    "#071526",
			skyHorizon:   "#103a59",
			skyGround:    "#06101b",
			ambientHex:   "#38749c",
			fogHex:       "#0c2c44",
			keyHex:       "#9ee4ff",
			rimHex:       "#38b8e0",
			pointHex:     "#46f0e8",
			ambInt:       0.42,
			iblInt:       0.46,
			keyInt:       2.15,
			rimInt:       0.78,
			pointInt:     2.65,
			fogDensity:   0.014,
			exposure:     1.06,
		}, nil
	case AquariumStyleTropicalReef:
		return s, aqrmStylePalette{
			acrylicGlass: math3d.Vec4{X: 0.56, Y: 0.90, Z: 0.95, W: 0.26},
			waterVolume:  math3d.Vec4{X: 0.10, Y: 0.66, Z: 0.74, W: 0.42},
			brushedSteel: math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.78, W: 1.0},
			darkHull:     math3d.Vec4{X: 0.18, Y: 0.26, Z: 0.31, W: 1.0},
			accentMetal:  math3d.Vec4{X: 0.84, Y: 0.84, Z: 0.80, W: 1.0},
			reefSand:     math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.64, W: 1.0},
			coralPrimary: math3d.Vec4{X: 0.96, Y: 0.38, Z: 0.52, W: 1.0},
			coralAccent:  math3d.Vec4{X: 0.98, Y: 0.64, Z: 0.18, W: 1.0},
			basaltRock:   math3d.Vec4{X: 0.42, Y: 0.40, Z: 0.36, W: 1.0},
			pvcPipe:      math3d.Vec4{X: 0.34, Y: 0.52, Z: 0.58, W: 1.0},
			deckWood:     math3d.Vec4{X: 0.58, Y: 0.42, Z: 0.26, W: 1.0},
			reefLampBase: math3d.Vec4{X: 0.94, Y: 0.99, Z: 1.00, W: 1.0},
			reefLampEmit: math3d.Vec3{X: 2.40, Y: 2.85, Z: 3.05},
			biolumBase:   math3d.Vec4{X: 0.35, Y: 0.98, Z: 0.82, W: 1.0},
			biolumEmit:   math3d.Vec3{X: 0.55, Y: 2.65, Z: 2.15},
			skyZenith:    "#124c6b",
			skyHorizon:   "#42a8b8",
			skyGround:    "#143642",
			ambientHex:   "#7cc8d6",
			fogHex:       "#256878",
			keyHex:       "#fff4dc",
			rimHex:       "#66e0f0",
			pointHex:     "#52ffd8",
			ambInt:       0.48,
			iblInt:       0.52,
			keyInt:       2.35,
			rimInt:       0.72,
			pointInt:     2.20,
			fogDensity:   0.010,
			exposure:     1.04,
		}, nil
	case AquariumStyleBioluminescent:
		return s, aqrmStylePalette{
			acrylicGlass: math3d.Vec4{X: 0.36, Y: 0.72, Z: 0.98, W: 0.28},
			waterVolume:  math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.48, W: 0.48},
			brushedSteel: math3d.Vec4{X: 0.34, Y: 0.40, Z: 0.50, W: 1.0},
			darkHull:     math3d.Vec4{X: 0.07, Y: 0.09, Z: 0.14, W: 1.0},
			accentMetal:  math3d.Vec4{X: 0.48, Y: 0.62, Z: 0.78, W: 1.0},
			reefSand:     math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.38, W: 1.0},
			coralPrimary: math3d.Vec4{X: 0.68, Y: 0.24, Z: 0.92, W: 1.0},
			coralAccent:  math3d.Vec4{X: 0.16, Y: 0.86, Z: 0.78, W: 1.0},
			basaltRock:   math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.18, W: 1.0},
			pvcPipe:      math3d.Vec4{X: 0.18, Y: 0.22, Z: 0.34, W: 1.0},
			deckWood:     math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.26, W: 1.0},
			reefLampBase: math3d.Vec4{X: 0.58, Y: 0.72, Z: 1.00, W: 1.0},
			reefLampEmit: math3d.Vec3{X: 1.15, Y: 1.65, Z: 3.45},
			biolumBase:   math3d.Vec4{X: 0.54, Y: 0.96, Z: 1.00, W: 1.0},
			biolumEmit:   math3d.Vec3{X: 1.35, Y: 3.30, Z: 3.60},
			skyZenith:    "#040614",
			skyHorizon:   "#12183c",
			skyGround:    "#05060f",
			ambientHex:   "#2e4884",
			fogHex:       "#0a1028",
			keyHex:       "#84b8ff",
			rimHex:       "#8a5cff",
			pointHex:     "#28ffe8",
			ambInt:       0.32,
			iblInt:       0.34,
			keyInt:       1.65,
			rimInt:       0.92,
			pointInt:     3.35,
			fogDensity:   0.017,
			exposure:     1.10,
		}, nil
	case AquariumStyleBrassNautilus:
		return s, aqrmStylePalette{
			acrylicGlass: math3d.Vec4{X: 0.56, Y: 0.80, Z: 0.74, W: 0.32},
			waterVolume:  math3d.Vec4{X: 0.08, Y: 0.36, Z: 0.38, W: 0.48},
			brushedSteel: math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.44, W: 1.0},
			darkHull:     math3d.Vec4{X: 0.15, Y: 0.14, Z: 0.13, W: 1.0},
			accentMetal:  math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.28, W: 1.0},
			reefSand:     math3d.Vec4{X: 0.68, Y: 0.60, Z: 0.44, W: 1.0},
			coralPrimary: math3d.Vec4{X: 0.82, Y: 0.36, Z: 0.30, W: 1.0},
			coralAccent:  math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.26, W: 1.0},
			basaltRock:   math3d.Vec4{X: 0.24, Y: 0.24, Z: 0.22, W: 1.0},
			pvcPipe:      math3d.Vec4{X: 0.68, Y: 0.42, Z: 0.24, W: 1.0},
			deckWood:     math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.13, W: 1.0},
			reefLampBase: math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.60, W: 1.0},
			reefLampEmit: math3d.Vec3{X: 2.85, Y: 2.15, Z: 0.92},
			biolumBase:   math3d.Vec4{X: 0.52, Y: 0.94, Z: 0.76, W: 1.0},
			biolumEmit:   math3d.Vec3{X: 0.85, Y: 2.55, Z: 1.85},
			skyZenith:    "#0c1e22",
			skyHorizon:   "#264642",
			skyGround:    "#121814",
			ambientHex:   "#587c74",
			fogHex:       "#162c2a",
			keyHex:       "#ffe2b0",
			rimHex:       "#5ec8b8",
			pointHex:     "#ffbe5c",
			ambInt:       0.38,
			iblInt:       0.42,
			keyInt:       2.10,
			rimInt:       0.74,
			pointInt:     2.85,
			fogDensity:   0.015,
			exposure:     1.06,
		}, nil
	default:
		return "", aqrmStylePalette{}, fmt.Errorf("scene: unsupported aquarium style %q (want one of: %s)", style, strings.Join(AquariumStyles(), ", "))
	}
}

type aqrmResolvedOpts struct {
	preset  string
	style   string
	palette aqrmStylePalette
	width   float64
	depth   float64
	height  float64
	defDims aqrmDefaults
	seed    int64
}

func aqrmResolveOpts(opts AquariumOptions) (aqrmResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultAquariumType
	}
	defs, ok := aqrmDefaultDims(preset)
	if !ok {
		return aqrmResolvedOpts{}, fmt.Errorf("scene: unsupported aquarium type %q (want one of: %s)", opts.Type, strings.Join(AquariumTypes(), ", "))
	}

	style, pal, err := aqrmResolveStyle(opts.Style)
	if err != nil {
		return aqrmResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !aqrmIsPosFinite(w) {
		return aqrmResolvedOpts{}, fmt.Errorf("scene: aquarium width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !aqrmIsPosFinite(d) {
		return aqrmResolvedOpts{}, fmt.Errorf("scene: aquarium depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !aqrmIsPosFinite(h) {
		return aqrmResolvedOpts{}, fmt.Errorf("scene: aquarium height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultAquariumSeed
	}

	return aqrmResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func aqrmIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// aqrmRNG is a deterministic xorshift64* PRNG for aquarium asset generation.
type aqrmRNG struct {
	state uint64
}

func aqrmNewRNG(seed int64) *aqrmRNG {
	s := uint64(seed) ^ 0x415155415249554d
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &aqrmRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *aqrmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *aqrmRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *aqrmRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// aqrmMeshBuilder accumulates vertices, normals, UVs, and triangle indices for one material slot.
type aqrmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type aqrmBuilderSet struct {
	acrylicGlass aqrmMeshBuilder
	waterVolume  aqrmMeshBuilder
	brushedSteel aqrmMeshBuilder
	darkHull     aqrmMeshBuilder
	accentMetal  aqrmMeshBuilder
	reefSand     aqrmMeshBuilder
	coralPrimary aqrmMeshBuilder
	coralAccent  aqrmMeshBuilder
	basaltRock   aqrmMeshBuilder
	pvcPipe      aqrmMeshBuilder
	deckWood     aqrmMeshBuilder
	reefLampGlow aqrmMeshBuilder
	biolumGlow   aqrmMeshBuilder
}

func aqrmAllBuilders(bs *aqrmBuilderSet) []*aqrmMeshBuilder {
	return []*aqrmMeshBuilder{
		&bs.acrylicGlass,
		&bs.waterVolume,
		&bs.brushedSteel,
		&bs.darkHull,
		&bs.accentMetal,
		&bs.reefSand,
		&bs.coralPrimary,
		&bs.coralAccent,
		&bs.basaltRock,
		&bs.pvcPipe,
		&bs.deckWood,
		&bs.reefLampGlow,
		&bs.biolumGlow,
	}
}

func aqrmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func aqrmVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func aqrmVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func aqrmVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func aqrmVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func aqrmVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func aqrmToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func (b *aqrmMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	id := uint32(len(b.Pos))
	nn := aqrmVecNorm(n)
	b.Pos = append(b.Pos, aqrmToVec3(p))
	b.Nrm = append(b.Nrm, aqrmToVec3(nn))
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *aqrmMeshBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := aqrmVecSub(p1, p0)
	e2 := aqrmVecSub(p2, p0)
	c := aqrmVecCross(e1, e2)
	if c[0]*c[0]+c[1]*c[1]+c[2]*c[2] < 1e-20 {
		return
	}
	n := aqrmVecNorm(c)
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *aqrmMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	e1 := aqrmVecSub(p1, p0)
	e2 := aqrmVecSub(p2, p0)
	c := aqrmVecCross(e1, e2)
	if c[0]*c[0]+c[1]*c[1]+c[2]*c[2] < 1e-20 {
		return
	}
	n := aqrmVecNorm(c)
	i0 := b.AddVertex(p0, n, 0, 0)
	i1 := b.AddVertex(p1, n, uScale, 0)
	i2 := b.AddVertex(p2, n, uScale, vScale)
	i3 := b.AddVertex(p3, n, 0, vScale)
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *aqrmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := aqrmVecNorm([3]float64{
			float64(n.X) * invX,
			float64(n.Y) * invY,
			float64(n.Z) * invZ,
		})
		b.Nrm[i] = aqrmToVec3(nn)
	}
}

func aqrmSetBoundsY(bs *aqrmBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range aqrmAllBuilders(bs) {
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

// aqrmAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func aqrmAddBox(b *aqrmMeshBuilder, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, sx, sy)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, sx, sy)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, sz, sy)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, sz, sy)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, sx, sz)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, sx, sz)
}

// aqrmRotPoint rotates local point p by Euler X (pitch), then Y (yaw), then Z (roll).
func aqrmRotPoint(p [3]float64, rx, ry, rz float64) [3]float64 {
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

// aqrmAddRotBox adds a rotated box centered at (cx, cy, cz) with Euler rotation (rx, ry, rz).
func aqrmAddRotBox(b *aqrmMeshBuilder, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		r := aqrmRotPoint([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), sx, sy)
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), sx, sy)
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), sz, sy)
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), sz, sy)
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), sx, sz)
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), sx, sz)
}

// aqrmAddCylinder adds a vertical cylinder or frustum from y0 to y0+h.
func aqrmAddCylinder(b *aqrmMeshBuilder, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) {
		return
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := aqrmVecNorm([3]float64{c0, slope, s0})
		n1 := aqrmVecNorm([3]float64{c1, slope, s1})

		i00 := b.AddVertex(p00, n0, u0, 0)
		i10 := b.AddVertex(p10, n1, u1, 0)
		i11 := b.AddVertex(p11, n1, u1, h)
		i01 := b.AddVertex(p01, n0, u0, h)
		// Outward winding when cos/sin sweep +X -> +Z (clockwise seen from +Y): p00 -> p01 -> p11 -> p10.
		b.Idx = append(b.Idx, i00, i01, i11, i00, i11, i10)

		if capTop && rTop > 1e-7 {
			tc := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
			t0 := b.AddVertex(p01, [3]float64{0, 1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			t1 := b.AddVertex(p11, [3]float64{0, 1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.Idx = append(b.Idx, tc, t1, t0)
		}
		if capBot && rBot > 1e-7 {
			bc := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
			b0 := b.AddVertex(p00, [3]float64{0, -1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			b1 := b.AddVertex(p10, [3]float64{0, -1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.Idx = append(b.Idx, bc, b0, b1)
		}
	}
}

// aqrmAddCylinderBetween adds a tapered cylinder segment between arbitrary 3D points p0 and p1.
func aqrmAddCylinderBetween(b *aqrmMeshBuilder, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	diff := aqrmVecSub(p1, p0)
	length := math.Sqrt(diff[0]*diff[0] + diff[1]*diff[1] + diff[2]*diff[2])
	if length < 1e-7 {
		return
	}
	axis := aqrmVecScale(diff, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := aqrmVecNorm(aqrmVecCross(ref, axis))
	vAxis := aqrmVecNorm(aqrmVecCross(axis, uAxis))

	ringPt := func(center [3]float64, r, ang float64) ([3]float64, [3]float64) {
		c, s := math.Cos(ang), math.Sin(ang)
		dir := aqrmVecAdd(aqrmVecScale(uAxis, c), aqrmVecScale(vAxis, s))
		return aqrmVecAdd(center, aqrmVecScale(dir, r)), dir
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		q00, d0 := ringPt(p0, r0, a0)
		q10, d1 := ringPt(p0, r0, a1)
		q11, _ := ringPt(p1, r1, a1)
		q01, _ := ringPt(p1, r1, a0)

		i00 := b.AddVertex(q00, d0, u0, 0)
		i10 := b.AddVertex(q10, d1, u1, 0)
		i11 := b.AddVertex(q11, d1, u1, length)
		i01 := b.AddVertex(q01, d0, u0, length)
		b.Idx = append(b.Idx, i00, i10, i11, i00, i11, i01)

		if cap0 && r0 > 1e-7 {
			nBot := aqrmVecScale(axis, -1)
			cIdx := b.AddVertex(p0, nBot, 0.5, 0.5)
			v0 := b.AddVertex(q00, nBot, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := b.AddVertex(q10, nBot, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			b.Idx = append(b.Idx, cIdx, v1, v0)
		}
		if cap1 && r1 > 1e-7 {
			cIdx := b.AddVertex(p1, axis, 0.5, 0.5)
			v0 := b.AddVertex(q01, axis, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := b.AddVertex(q11, axis, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			b.Idx = append(b.Idx, cIdx, v0, v1)
		}
	}
}

// aqrmAddSphere adds a UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func aqrmAddSphere(b *aqrmMeshBuilder, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || uSegs < 4 || vSegs < 3 {
		return
	}
	base := uint32(len(b.Pos))
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2.0 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sinP*cosT, cosP, sinP*sinT
			p := [3]float64{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := aqrmVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.AddVertex(p, n, u, v)
		}
	}
	stride := uint32(uSegs + 1)
	for j := range vSegs {
		for i := range uSegs {
			r0 := base + uint32(j)*stride + uint32(i)
			r1 := r0 + stride
			if j > 0 {
				b.Idx = append(b.Idx, r0, r0+1, r1)
			}
			if j < vSegs-1 {
				b.Idx = append(b.Idx, r0+1, r1+1, r1)
			}
		}
	}
}

// aqrmAddTorus adds a torus centered at (cx, cy, cz). Axis is 'x', 'y', or 'z'.
func aqrmAddTorus(b *aqrmMeshBuilder, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			var p, n [3]float64
			switch axis {
			case 'x':
				p = [3]float64{cx + minorR*sp, cy + r*ct, cz + r*st}
				n = [3]float64{sp, cp * ct, cp * st}
			case 'z':
				p = [3]float64{cx + r*ct, cy + r*st, cz + minorR*sp}
				n = [3]float64{cp * ct, cp * st, sp}
			default: // 'y'
				p = [3]float64{cx + r*ct, cy + minorR*sp, cz + r*st}
				n = [3]float64{cp * ct, sp, cp * st}
			}
			b.AddVertex(p, n, u*4.0, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := range majorSegs {
		for j := range minorSegs {
			r0 := base + uint32(i)*stride + uint32(j)
			r1 := r0 + stride
			if axis == 'y' {
				b.Idx = append(b.Idx, r0, r0+1, r1+1, r0, r1+1, r1)
			} else {
				b.Idx = append(b.Idx, r0, r1+1, r0+1, r0, r1, r1+1)
			}
		}
	}
}

// aqrmAddArchShell extrudes an arched rib or tunnel vault along Z from z0 to z1.
// Angles are measured from +X toward +Y (0 = right springline, pi/2 = crown, pi = left springline).
func aqrmAddArchShell(b *aqrmMeshBuilder, cx, baseY, z0, z1, rInner, rOuter, startAng, endAng float64, segs int) {
	if segs < 3 || rOuter <= rInner+1e-7 || z1 <= z0+1e-7 {
		return
	}
	dz := z1 - z0
	for i := range segs {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := [3]float64{cx + rOuter*c0, baseY + rOuter*s0, z0}
		o10 := [3]float64{cx + rOuter*c1, baseY + rOuter*s1, z0}
		o11 := [3]float64{cx + rOuter*c1, baseY + rOuter*s1, z1}
		o01 := [3]float64{cx + rOuter*c0, baseY + rOuter*s0, z1}

		in00 := [3]float64{cx + rInner*c0, baseY + rInner*s0, z0}
		in10 := [3]float64{cx + rInner*c1, baseY + rInner*s1, z0}
		in11 := [3]float64{cx + rInner*c1, baseY + rInner*s1, z1}
		in01 := [3]float64{cx + rInner*c0, baseY + rInner*s0, z1}

		// Outer curved face.
		b.AddQuad(o00, o10, o11, o01, 1.0, dz)
		// Inner curved face.
		b.AddQuad(in10, in00, in01, in11, 1.0, dz)
		// Front cap (+Z = z1).
		b.AddQuad(o01, o11, in11, in01, 1.0, rOuter-rInner)
		// Back cap (-Z = z0).
		b.AddQuad(in00, in10, o10, o00, 1.0, rOuter-rInner)

		if i == 0 {
			b.AddQuad(in00, o00, o01, in01, rOuter-rInner, dz)
		}
		if i == segs-1 {
			b.AddQuad(o10, in10, in11, o11, rOuter-rInner, dz)
		}
	}
}

// aqrmAddOvalWall builds an elliptical ring wall from y0 to y0+h.
func aqrmAddOvalWall(b *aqrmMeshBuilder, cx, y0, cz, rxOut, rzOut, rxIn, rzIn, h float64, segs int) {
	if segs < 8 || h <= 1e-7 {
		return
	}
	y1 := y0 + h
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := [3]float64{cx + rxOut*c0, y0, cz + rzOut*s0}
		o10 := [3]float64{cx + rxOut*c1, y0, cz + rzOut*s1}
		o11 := [3]float64{cx + rxOut*c1, y1, cz + rzOut*s1}
		o01 := [3]float64{cx + rxOut*c0, y1, cz + rzOut*s0}

		i00 := [3]float64{cx + rxIn*c0, y0, cz + rzIn*s0}
		i10 := [3]float64{cx + rxIn*c1, y0, cz + rzIn*s1}
		i11 := [3]float64{cx + rxIn*c1, y1, cz + rzIn*s1}
		i01 := [3]float64{cx + rxIn*c0, y1, cz + rzIn*s0}

		// Outer wall.
		b.AddQuad(o00, o01, o11, o10, 0.5, h)
		// Inner wall.
		b.AddQuad(i10, i11, i01, i00, 0.5, h)
		// Top rim.
		b.AddQuad(o01, i01, i11, o11, 0.5, 0.5)
		// Bottom rim.
		b.AddQuad(i00, o00, o10, i10, 0.5, 0.5)
	}
}

// aqrmAddOvalDisc adds a flat elliptical disc at y facing +Y (or -Y if flipDown).
func aqrmAddOvalDisc(b *aqrmMeshBuilder, cx, y, cz, rx, rz float64, segs int, flipDown bool) {
	if segs < 6 || rx <= 1e-7 || rz <= 1e-7 {
		return
	}
	n := [3]float64{0, 1, 0}
	if flipDown {
		n = [3]float64{0, -1, 0}
	}
	cIdx := b.AddVertex([3]float64{cx, y, cz}, n, 0.5, 0.5)
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		v0 := b.AddVertex([3]float64{cx + rx*c0, y, cz + rz*s0}, n, 0.5+0.5*c0, 0.5+0.5*s0)
		v1 := b.AddVertex([3]float64{cx + rx*c1, y, cz + rz*s1}, n, 0.5+0.5*c1, 0.5+0.5*s1)
		if flipDown {
			b.Idx = append(b.Idx, cIdx, v0, v1)
		} else {
			b.Idx = append(b.Idx, cIdx, v1, v0)
		}
	}
}

// aqrmAddBranchingCoral creates a procedural branching staghorn coral cluster.
func aqrmAddBranchingCoral(b *aqrmMeshBuilder, cx, baseY, cz, height, spread float64, rng *aqrmRNG) {
	base := [3]float64{cx, baseY, cz}
	stems := 4 + int(rng.Unit()*3)
	for i := range stems {
		ang := 2.0*math.Pi*float64(i)/float64(stems) + rng.RangeF(-0.28, 0.28)
		tilt := rng.RangeF(0.28, 0.62)
		h1 := height * rng.RangeF(0.42, 0.62)
		mid := [3]float64{
			cx + math.Cos(ang)*spread*tilt,
			baseY + h1,
			cz + math.Sin(ang)*spread*tilt,
		}
		aqrmAddCylinderBetween(b, base, mid, 0.042, 0.026, 7, true, true)

		subCount := 2 + int(rng.Unit()*2)
		for j := range subCount {
			subAng := ang + rng.RangeF(-0.85, 0.85) + float64(j)*0.45
			tip := [3]float64{
				mid[0] + math.Cos(subAng)*spread*rng.RangeF(0.28, 0.52),
				mid[1] + height*rng.RangeF(0.28, 0.48),
				mid[2] + math.Sin(subAng)*spread*rng.RangeF(0.28, 0.52),
			}
			aqrmAddCylinderBetween(b, mid, tip, 0.024, 0.011, 6, false, true)
			aqrmAddSphere(b, tip[0], tip[1], tip[2], 0.016, 0.016, 0.016, 6, 4)
		}
	}
}

// aqrmAddJellyfish builds a glowing jellyfish silhouette with dome bell and trailing tentacles.
func aqrmAddJellyfish(b *aqrmMeshBuilder, cx, cy, cz, bellR float64, rng *aqrmRNG) {
	// Translucent glowing bell dome (flattened upper ellipsoid + rim torus).
	aqrmAddSphere(b, cx, cy+bellR*0.24, cz, bellR, bellR*0.64, bellR, 14, 8)
	aqrmAddTorus(b, cx, cy+bellR*0.02, cz, bellR*0.86, bellR*0.14, 14, 6, 'y')
	// Inner oral-arm cluster.
	aqrmAddCylinder(b, cx, cy-bellR*0.75, cz, bellR*0.16, bellR*0.30, bellR*0.80, 8, true, false)

	// 6 undulating trailing tentacles.
	for i := range 6 {
		ang := 2.0*math.Pi*float64(i)/6.0 + rng.RangeF(-0.18, 0.18)
		rStart := bellR * rng.RangeF(0.42, 0.72)
		p0 := [3]float64{cx + rStart*math.Cos(ang), cy, cz + rStart*math.Sin(ang)}
		segLen := bellR * rng.RangeF(0.55, 0.85)
		for s := range 3 {
			wobble := rng.RangeF(-0.14, 0.14) * bellR
			p1 := [3]float64{
				p0[0] + wobble*math.Cos(ang+float64(s)*1.1),
				p0[1] - segLen,
				p0[2] + wobble*math.Sin(ang+float64(s)*1.1),
			}
			rad0 := bellR * (0.055 - 0.012*float64(s))
			rad1 := bellR * (0.042 - 0.012*float64(s))
			aqrmAddCylinderBetween(b, p0, p1, rad0, max(0.008, rad1), 5, false, s == 2)
			p0 = p1
		}
	}
}

// aqrmAddStarfish builds a 5-armed sea star resting on a surface at y.
func aqrmAddStarfish(b *aqrmMeshBuilder, cx, y, cz, radius, yaw float64) {
	aqrmAddSphere(b, cx, y+radius*0.14, cz, radius*0.28, radius*0.14, radius*0.28, 10, 6)
	for i := range 5 {
		a := yaw + 2.0*math.Pi*float64(i)/5.0
		p0 := [3]float64{cx + radius*0.14*math.Cos(a), y + radius*0.12, cz + radius*0.14*math.Sin(a)}
		p1 := [3]float64{cx + radius*math.Cos(a), y + radius*0.04, cz + radius*math.Sin(a)}
		aqrmAddCylinderBetween(b, p0, p1, radius*0.15, radius*0.035, 6, true, true)
	}
}

// ---------------------------------------------------------------------------
// Preset 1: glass-tunnel
// Arched acrylic underwater walkway tunnel with ribbed steel arch rings,
// floor grating, and glowing handrail strips.
// ---------------------------------------------------------------------------

func aqrmBuildGlassTunnel(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	baseH := 0.22
	walkW := w * 0.64
	springY := baseH + 0.72
	archR := w * 0.48
	maxArchR := h - springY - 0.08
	if archR > maxArchR {
		archR = maxArchR
	}

	// Concrete/dark-hull floor foundation slab.
	aqrmAddBox(&bs.darkHull, 0, baseH*0.5, 0, w, baseH, d)

	// Side curb plinths supporting the acrylic vault.
	curbW := (w - walkW) * 0.5
	for _, sign := range []float64{-1, 1} {
		cx := sign * (walkW*0.5 + curbW*0.5)
		aqrmAddBox(&bs.darkHull, cx, baseH+0.36, 0, curbW, 0.72, d)
		// Brushed steel cap rail atop each curb.
		aqrmAddBox(&bs.brushedSteel, cx, springY+0.03, 0, curbW+0.04, 0.06, d)
	}

	// Floor grating deck slats along walkway.
	slatCount := 18
	slatStep := d / float64(slatCount)
	for i := range slatCount {
		z := -d*0.5 + (float64(i)+0.5)*slatStep
		aqrmAddBox(&bs.brushedSteel, 0, baseH+0.025, z, walkW-0.08, 0.04, slatStep*0.62)
	}
	// Longitudinal walkway stringers.
	for _, xOff := range []float64{-walkW * 0.34, 0, walkW * 0.34} {
		aqrmAddBox(&bs.darkHull, xOff, baseH+0.015, 0, 0.08, 0.03, d)
	}

	// Glowing floor guide strips & handrail posts + illuminated handrails.
	for _, sign := range []float64{-1, 1} {
		stripX := sign * (walkW*0.5 - 0.08)
		aqrmAddBox(&bs.reefLampGlow, stripX, baseH+0.05, 0, 0.05, 0.02, d-0.12)

		railX := sign * (walkW*0.5 - 0.14)
		railY := baseH + 0.96
		// Top brushed steel handrail tube.
		aqrmAddCylinderBetween(&bs.brushedSteel, [3]float64{railX, railY, -d * 0.48}, [3]float64{railX, railY, d * 0.48}, 0.028, 0.028, 10, true, true)
		// Glowing LED strip tucked directly under handrail.
		aqrmAddBox(&bs.biolumGlow, railX, railY-0.035, 0, 0.022, 0.018, d*0.94)
		// Mid guard bar.
		aqrmAddCylinderBetween(&bs.accentMetal, [3]float64{railX, baseH + 0.56, -d * 0.48}, [3]float64{railX, baseH + 0.56, d * 0.48}, 0.016, 0.016, 8, true, true)
		// Stanchion posts.
		for p := range 5 {
			pz := -d*0.44 + float64(p)*(d*0.88/4.0)
			aqrmAddCylinder(&bs.brushedSteel, railX, baseH, pz, 0.024, 0.024, 0.96, 8, true, true)
			aqrmAddCylinder(&bs.accentMetal, railX, baseH, pz, 0.055, 0.045, 0.04, 10, true, true)
		}
	}

	// Curved translucent acrylic tunnel canopy shell.
	aqrmAddArchShell(&bs.acrylicGlass, 0, springY, -d*0.49, d*0.49, archR-0.06, archR, 0.02, math.Pi-0.02, 24)

	// Exterior translucent water shroud arching slightly over the acrylic.
	aqrmAddArchShell(&bs.waterVolume, 0, springY, -d*0.48, d*0.48, archR+0.05, archR+0.11, 0.08, math.Pi-0.08, 20)

	// Ribbed steel structural arch rings spaced along the tunnel depth.
	ribCount := 5
	for i := range ribCount {
		rz := -d*0.47 + float64(i)*(d*0.94/float64(ribCount-1))
		aqrmAddArchShell(&bs.brushedSteel, 0, springY, rz-0.065, rz+0.065, archR-0.12, archR+0.07, 0.0, math.Pi, 22)
		// Accent flange ring at the crown.
		aqrmAddArchShell(&bs.accentMetal, 0, springY, rz-0.03, rz+0.03, archR+0.07, archR+0.11, 0.15, math.Pi-0.15, 16)
	}

	// Decorative submerged rock/coral ledges flanking the exterior curb bases.
	for _, sign := range []float64{-1, 1} {
		for k := range 3 {
			rz := -d*0.34 + float64(k)*d*0.34 + rng.RangeF(-0.12, 0.12)
			rx := sign * (w*0.46 + rng.RangeF(-0.04, 0.04))
			aqrmAddSphere(&bs.basaltRock, rx, baseH+0.10, rz, 0.24, 0.16, 0.28, 8, 6)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 2: coral-tank
// Tall recessed exhibit display tank with sand bed, branching coral clusters,
// rocks, translucent acrylic viewing pane, and overhead reef light bar.
// ---------------------------------------------------------------------------

func aqrmBuildCoralTank(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	plinthH := h * 0.24
	hoodH := h * 0.14
	tankH := h - plinthH - hoodH
	wallT := 0.14

	// Lower exhibit cabinet plinth with recessed toe-kick.
	aqrmAddBox(&bs.darkHull, 0, plinthH*0.5, 0, w, plinthH, d)
	aqrmAddBox(&bs.brushedSteel, 0, plinthH-0.03, d*0.5+0.015, w+0.04, 0.06, 0.04)

	// Side and back recessed enclosure walls.
	aqrmAddBox(&bs.darkHull, -w*0.5+wallT*0.5, plinthH+tankH*0.5, 0, wallT, tankH, d)
	aqrmAddBox(&bs.darkHull, w*0.5-wallT*0.5, plinthH+tankH*0.5, 0, wallT, tankH, d)
	aqrmAddBox(&bs.darkHull, 0, plinthH+tankH*0.5, -d*0.5+wallT*0.5, w-wallT*2, tankH, wallT)

	// Brushed steel viewing window bezel framing the front acrylic pane.
	frameW := 0.09
	frontZ := d*0.5 - 0.03
	aqrmAddBox(&bs.brushedSteel, -w*0.5+wallT+frameW*0.5, plinthH+tankH*0.5, frontZ, frameW, tankH, 0.07)
	aqrmAddBox(&bs.brushedSteel, w*0.5-wallT-frameW*0.5, plinthH+tankH*0.5, frontZ, frameW, tankH, 0.07)
	aqrmAddBox(&bs.brushedSteel, 0, plinthH+frameW*0.5, frontZ, w-wallT*2, frameW, 0.07)
	aqrmAddBox(&bs.brushedSteel, 0, plinthH+tankH-frameW*0.5, frontZ, w-wallT*2, frameW, 0.07)

	// Overhead light canopy hood.
	aqrmAddBox(&bs.darkHull, 0, plinthH+tankH+hoodH*0.5, 0, w+0.06, hoodH, d+0.04)
	aqrmAddBox(&bs.accentMetal, 0, plinthH+tankH+0.03, d*0.5+0.03, w+0.08, 0.05, 0.04)

	// Overhead suspended reef LED light bar inside top of tank.
	barY := plinthH + tankH - 0.14
	aqrmAddBox(&bs.brushedSteel, 0, barY+0.04, 0, w*0.72, 0.05, 0.24)
	aqrmAddBox(&bs.reefLampGlow, 0, barY, 0, w*0.66, 0.035, 0.18)

	// Contoured reef sand bed inside the tank.
	innerW := w - wallT*2 - 0.06
	innerD := d - wallT - 0.14
	sandBaseY := plinthH + 0.02
	sandH := 0.20
	aqrmAddBox(&bs.reefSand, 0, sandBaseY+sandH*0.5, -0.02, innerW, sandH, innerD)
	// Gentle undulating sand dunes.
	for i := range 5 {
		dx := -innerW*0.36 + float64(i)*(innerW*0.72/4.0)
		dz := rng.RangeF(-innerD*0.22, innerD*0.18)
		aqrmAddSphere(&bs.reefSand, dx, sandBaseY+sandH*0.75, dz, innerW*0.20, 0.11, innerD*0.32, 10, 6)
	}

	// Layered basalt rock reef formation.
	rockY := sandBaseY + sandH
	aqrmAddSphere(&bs.basaltRock, -innerW*0.24, rockY+0.26, -innerD*0.16, 0.46, 0.34, 0.34, 10, 7)
	aqrmAddSphere(&bs.basaltRock, innerW*0.22, rockY+0.22, -innerD*0.12, 0.42, 0.30, 0.32, 10, 7)
	aqrmAddSphere(&bs.basaltRock, 0.0, rockY+0.18, -innerD*0.22, 0.50, 0.26, 0.28, 10, 6)
	aqrmAddSphere(&bs.basaltRock, -innerW*0.08, rockY+0.44, -innerD*0.18, 0.30, 0.22, 0.24, 9, 6)

	// Branching coral clusters (primary pink/red and accent orange/amber).
	aqrmAddBranchingCoral(&bs.coralPrimary, -innerW*0.26, rockY+0.36, -innerD*0.10, tankH*0.38, 0.34, rng)
	aqrmAddBranchingCoral(&bs.coralAccent, innerW*0.20, rockY+0.32, -innerD*0.06, tankH*0.34, 0.30, rng)
	aqrmAddBranchingCoral(&bs.coralPrimary, 0.04, rockY+0.28, -innerD*0.16, tankH*0.42, 0.36, rng)
	aqrmAddBranchingCoral(&bs.coralAccent, -innerW*0.04, rockY+0.12, innerD*0.12, tankH*0.24, 0.22, rng)

	// Glowing bioluminescent anemone polyps nestled on the reef rocks.
	for i := range 4 {
		ax := -innerW*0.30 + float64(i)*(innerW*0.20) + rng.RangeF(-0.04, 0.04)
		az := rng.RangeF(-innerD*0.08, innerD*0.18)
		aqrmAddSphere(&bs.biolumGlow, ax, rockY+0.06, az, 0.09, 0.06, 0.09, 8, 6)
	}

	// Translucent water volume plane near the top of the tank.
	aqrmAddBox(&bs.waterVolume, 0, plinthH+tankH*0.48, -0.02, innerW-0.02, tankH*0.86, innerD-0.06)

	// Translucent front acrylic viewing pane.
	aqrmAddBox(&bs.acrylicGlass, 0, plinthH+tankH*0.5, frontZ-0.01, innerW-0.08, tankH-frameW*1.6, 0.035)
}

// ---------------------------------------------------------------------------
// Preset 3: touch-pool
// Low oval tidepool basin with rocky rim, shallow translucent water,
// starfish/anemone mounds, and info sign.
// ---------------------------------------------------------------------------

func aqrmBuildTouchPool(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	basinH := h * 0.62
	rxOut := w * 0.46
	rzOut := d * 0.44
	wallT := 0.24
	rxIn := rxOut - wallT
	rzIn := rzOut - wallT

	// Dark hull plinth + oval basin outer/inner wall.
	aqrmAddOvalWall(&bs.darkHull, 0, 0, 0, rxOut+0.04, rzOut+0.04, rxIn, rzIn, basinH*0.22, 28)
	aqrmAddOvalWall(&bs.brushedSteel, 0, basinH*0.22, 0, rxOut, rzOut, rxIn, rzIn, basinH*0.78, 28)

	// Floor & sand seabed inside the tidepool.
	sandY := basinH * 0.42
	aqrmAddOvalDisc(&bs.reefSand, 0, sandY, 0, rxIn+0.02, rzIn+0.02, 28, false)
	aqrmAddOvalDisc(&bs.darkHull, 0, 0.02, 0, rxOut, rzOut, 28, true)

	// Natural rocky basalt boulders lining the oval rim and forming tidepool ledges.
	rockCount := 18
	for i := range rockCount {
		ang := 2.0 * math.Pi * float64(i) / float64(rockCount)
		radScale := rng.RangeF(0.92, 1.04)
		bx := rxOut * radScale * math.Cos(ang)
		bz := rzOut * radScale * math.Sin(ang)
		rx := rng.RangeF(0.18, 0.30)
		ry := rng.RangeF(0.10, 0.18)
		rz := rng.RangeF(0.18, 0.28)
		aqrmAddSphere(&bs.basaltRock, bx, basinH+ry*0.35, bz, rx, ry, rz, 8, 6)
	}

	// Submerged interior tidepool rocks.
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + 0.3
		bx := rxIn * 0.46 * math.Cos(ang)
		bz := rzIn * 0.44 * math.Sin(ang)
		aqrmAddSphere(&bs.basaltRock, bx, sandY+0.08, bz, 0.22, 0.12, 0.20, 8, 6)
	}

	// Starfish and anemone mounds on the sand bed and ledges.
	aqrmAddStarfish(&bs.coralAccent, -rxIn*0.32, sandY+0.01, rzIn*0.18, 0.22, 0.4)
	aqrmAddStarfish(&bs.coralPrimary, rxIn*0.26, sandY+0.01, -rzIn*0.22, 0.19, 1.8)
	aqrmAddStarfish(&bs.coralAccent, 0.05, sandY+0.01, rzIn*0.30, 0.17, 2.7)

	// Sea anemone mounds (fleshy base + glowing tentacle crown).
	anemPos := [][2]float64{
		{-rxIn * 0.18, -rzIn * 0.24},
		{rxIn * 0.34, rzIn * 0.16},
		{-rxIn * 0.44, -rzIn * 0.05},
	}
	for _, ap := range anemPos {
		aqrmAddSphere(&bs.coralPrimary, ap[0], sandY+0.07, ap[1], 0.16, 0.09, 0.16, 10, 6)
		for t := range 7 {
			ta := 2.0 * math.Pi * float64(t) / 7.0
			p0 := [3]float64{ap[0] + 0.08*math.Cos(ta), sandY + 0.12, ap[1] + 0.08*math.Sin(ta)}
			p1 := [3]float64{ap[0] + 0.14*math.Cos(ta), sandY + 0.22, ap[1] + 0.14*math.Sin(ta)}
			aqrmAddCylinderBetween(&bs.biolumGlow, p0, p1, 0.022, 0.012, 5, false, true)
		}
	}

	// Shallow translucent water surface inside the basin.
	waterY := basinH * 0.84
	aqrmAddOvalDisc(&bs.waterVolume, 0, waterY, 0, rxIn+0.01, rzIn+0.01, 28, false)

	// Angled info sign pedestal standing at the front-right edge (+X, +Z).
	signX := rxOut * 0.78
	signZ := rzOut * 0.78
	postH := h * 0.86
	aqrmAddCylinder(&bs.darkHull, signX, 0, signZ, 0.14, 0.11, 0.06, 12, true, true)
	aqrmAddCylinder(&bs.brushedSteel, signX, 0.06, signZ, 0.036, 0.032, postH-0.06, 10, true, true)
	aqrmAddRotBox(&bs.darkHull, signX, postH, signZ, 0.56, 0.38, 0.045, -0.52, 0.42, 0)
	aqrmAddRotBox(&bs.reefLampGlow, signX, postH+0.014, signZ+0.022, 0.48, 0.30, 0.015, -0.52, 0.42, 0)
}

// ---------------------------------------------------------------------------
// Preset 4: jellyfish-tank
// Cylindrical floor-to-ceiling backlit kreisel aquarium column with floating
// bioluminescent jellyfish silhouettes.
// ---------------------------------------------------------------------------

func aqrmBuildJellyfishTank(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	colR := min(w, d) * 0.42
	baseH := h * 0.18
	capH := h * 0.12
	glassH := h - baseH - capH

	// Stepped circular floor pedestal with glowing accent ring.
	aqrmAddCylinder(&bs.darkHull, 0, 0, 0, colR*1.16, colR*1.12, baseH*0.32, 28, true, true)
	aqrmAddCylinder(&bs.brushedSteel, 0, baseH*0.32, 0, colR*1.06, colR*1.02, baseH*0.68, 28, true, true)
	aqrmAddTorus(&bs.biolumGlow, 0, baseH-0.03, 0, colR*1.03, 0.024, 28, 8, 'y')

	// Bottom circular LED diffuser plate inside tank.
	aqrmAddCylinder(&bs.reefLampGlow, 0, baseH, 0, colR*0.92, colR*0.92, 0.03, 24, true, true)

	// Top ceiling crown cap & backlit halo ring.
	topY := baseH + glassH
	aqrmAddCylinder(&bs.brushedSteel, 0, topY, 0, colR*1.06, colR*1.14, capH*0.65, 28, true, true)
	aqrmAddCylinder(&bs.darkHull, 0, topY+capH*0.65, 0, colR*1.16, colR*1.16, capH*0.35, 28, true, true)
	aqrmAddTorus(&bs.reefLampGlow, 0, topY+0.02, 0, colR*1.04, 0.026, 28, 8, 'y')

	// Four slender external vertical structural tension rods with brass/accent collars.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := colR * 1.07 * math.Cos(ang)
		rz := colR * 1.07 * math.Sin(ang)
		aqrmAddCylinder(&bs.accentMetal, rx, baseH, rz, 0.022, 0.022, glassH, 8, true, true)
	}

	// Floating bioluminescent jellyfish silhouettes at staggered heights & angles.
	jCount := 7
	for i := range jCount {
		frac := (float64(i) + 0.5) / float64(jCount)
		jy := baseH + 0.28 + frac*(glassH-0.56)
		ang := float64(i)*2.39996 + rng.RangeF(-0.25, 0.25)
		rad := colR * rng.RangeF(0.18, 0.56)
		jx := rad * math.Cos(ang)
		jz := rad * math.Sin(ang)
		bellR := colR * rng.RangeF(0.16, 0.24)
		aqrmAddJellyfish(&bs.biolumGlow, jx, jy, jz, bellR, rng)
	}

	// Inner translucent water cylinder.
	aqrmAddCylinder(&bs.waterVolume, 0, baseH+0.04, 0, colR*0.91, colR*0.91, glassH-0.08, 28, false, false)

	// Outer translucent acrylic cylinder wall.
	aqrmAddCylinder(&bs.acrylicGlass, 0, baseH, 0, colR, colR, glassH, 32, false, false)
}

// ---------------------------------------------------------------------------
// Preset 5: dive-bell
// Vintage-or-modern spherical steel diving bell on transport cradle with
// bolted viewport portholes and umbilical winch.
// ---------------------------------------------------------------------------

func aqrmBuildDiveBell(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	cradleH := 0.34
	bellR := min(w, d) * 0.37
	bellCY := cradleH + bellR + 0.18

	// Heavy steel transport cradle skid rails & crossbeams resting on y = 0.
	skidL := d * 0.88
	skidW := w * 0.78
	for _, sign := range []float64{-1, 1} {
		aqrmAddBox(&bs.darkHull, sign*skidW*0.44, 0.08, 0, 0.18, 0.16, skidL)
		// Angled saddle chocks cradling the spherical hull.
		aqrmAddRotBox(&bs.darkHull, sign*bellR*0.64, cradleH+0.12, 0, 0.26, 0.32, skidL*0.68, 0, 0, -sign*0.42)
	}
	for _, zOff := range []float64{-skidL * 0.38, 0, skidL * 0.38} {
		aqrmAddBox(&bs.brushedSteel, 0, 0.12, zOff, skidW, 0.12, 0.16)
	}

	// Lower ballast skirt cylinder beneath the bell sphere.
	aqrmAddCylinder(&bs.darkHull, 0, cradleH+0.02, 0, bellR*0.58, bellR*0.64, 0.36, 20, true, true)

	// Main spherical pressure hull.
	aqrmAddSphere(&bs.brushedSteel, 0, bellCY, 0, bellR, bellR, bellR, 24, 16)

	// Equatorial welded pressure seam band & protective bumper ring.
	aqrmAddTorus(&bs.accentMetal, 0, bellCY, 0, bellR*1.01, 0.045, 28, 8, 'y')
	aqrmAddTorus(&bs.darkHull, 0, bellCY-bellR*0.48, 0, bellR*0.90, 0.042, 24, 8, 'y')

	// Four bolted circular viewport portholes around the equator (+Z, -Z, +X, -X).
	portR := bellR * 0.28
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		cx := math.Sin(ang) * bellR * 0.96
		cz := math.Cos(ang) * bellR * 0.96
		axis := byte('z')
		if i%2 == 1 {
			axis = 'x'
		}
		aqrmAddTorus(&bs.accentMetal, cx, bellCY, cz, portR, 0.055, 18, 8, axis)
		// Translucent viewport glass lens.
		if axis == 'z' {
			aqrmAddSphere(&bs.acrylicGlass, cx, bellCY, cz, portR*0.88, portR*0.88, 0.06, 12, 8)
		} else {
			aqrmAddSphere(&bs.acrylicGlass, cx, bellCY, cz, 0.06, portR*0.88, portR*0.88, 12, 8)
		}
		// Ring of 8 perimeter bolts around the porthole bezel.
		for bIdx := range 8 {
			ba := 2.0 * math.Pi * float64(bIdx) / 8.0
			br := portR + 0.02
			var bx, by, bz float64
			by = bellCY + br*math.Sin(ba)
			if axis == 'z' {
				bx = cx + br*math.Cos(ba)
				bz = cz + math.Copysign(0.055, cz)
			} else {
				bx = cx + math.Copysign(0.055, cx)
				bz = cz + br*math.Cos(ba)
			}
			aqrmAddSphere(&bs.brushedSteel, bx, by, bz, 0.022, 0.022, 0.022, 6, 4)
		}
	}

	// Interior warm/cyan cabin glow visible through viewports + exterior floodlights.
	aqrmAddSphere(&bs.reefLampGlow, 0, bellCY, 0, bellR*0.44, bellR*0.44, bellR*0.44, 12, 8)
	for _, sign := range []float64{-1, 1} {
		lx := sign * bellR * 0.54
		ly := bellCY + bellR*0.58
		lz := bellR * 0.64
		aqrmAddCylinderBetween(&bs.darkHull, [3]float64{lx, ly, lz - 0.10}, [3]float64{lx, ly, lz + 0.06}, 0.075, 0.09, 10, true, true)
		aqrmAddSphere(&bs.reefLampGlow, lx, ly, lz+0.06, 0.068, 0.068, 0.03, 10, 6)
	}

	// Top hatch turret & lifting eye.
	topY := bellCY + bellR*0.92
	aqrmAddCylinder(&bs.darkHull, 0, topY, 0, bellR*0.36, bellR*0.34, 0.24, 18, true, true)
	aqrmAddTorus(&bs.accentMetal, 0, topY+0.24, 0, bellR*0.34, 0.032, 18, 8, 'y')
	aqrmAddTorus(&bs.accentMetal, 0, topY+0.36, 0, 0.14, 0.032, 14, 8, 'z')

	// Side-mounted umbilical winch drum & coiled hose on the cradle (-X rear corner).
	winchX := -skidW * 0.36
	winchZ := -skidL * 0.34
	winchY := 0.38
	aqrmAddBox(&bs.darkHull, winchX-0.18, winchY*0.5+0.08, winchZ, 0.06, winchY, 0.34)
	aqrmAddBox(&bs.darkHull, winchX+0.18, winchY*0.5+0.08, winchZ, 0.06, winchY, 0.34)
	aqrmAddCylinderBetween(&bs.pvcPipe, [3]float64{winchX - 0.15, winchY + 0.06, winchZ}, [3]float64{winchX + 0.15, winchY + 0.06, winchZ}, 0.15, 0.15, 14, true, true)
	aqrmAddCylinderBetween(&bs.accentMetal, [3]float64{winchX - 0.17, winchY + 0.06, winchZ}, [3]float64{winchX - 0.14, winchY + 0.06, winchZ}, 0.21, 0.21, 14, true, true)
	aqrmAddCylinderBetween(&bs.accentMetal, [3]float64{winchX + 0.14, winchY + 0.06, winchZ}, [3]float64{winchX + 0.17, winchY + 0.06, winchZ}, 0.21, 0.21, 14, true, true)

	// Umbilical cable looping from winch up to top turret.
	cablePts := [][3]float64{
		{winchX, winchY + 0.18, winchZ},
		{winchX - 0.10, bellCY + 0.10 + rng.RangeF(-0.04, 0.04), winchZ * 0.72},
		{winchX * 0.45, topY + 0.10, winchZ * 0.30},
		{0, topY + 0.14, -bellR * 0.22},
	}
	for i := 0; i < len(cablePts)-1; i++ {
		aqrmAddCylinderBetween(&bs.pvcPipe, cablePts[i], cablePts[i+1], 0.034, 0.034, 8, true, true)
	}
}

// ---------------------------------------------------------------------------
// Preset 6: observation-deck
// Curved gallery railing with angled backlit species-guide touchscreens
// and viewing bench.
// ---------------------------------------------------------------------------

func aqrmBuildObservationDeck(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	deckH := 0.14
	railH := h * 0.78

	// Tiered dark-hull gallery floor platform with wood inlay strip.
	aqrmAddBox(&bs.darkHull, 0, deckH*0.5, 0, w, deckH, d)
	aqrmAddBox(&bs.deckWood, 0, deckH+0.012, d*0.08, w*0.92, 0.024, d*0.64)
	aqrmAddBox(&bs.reefLampGlow, 0, deckH+0.015, -d*0.42, w*0.88, 0.018, 0.04)

	// Curved railing along the front viewing arc (-Z side curves gently outward).
	postCount := 7
	arcSpan := w * 0.90
	curveDepth := d * 0.24
	railPts := make([][3]float64, postCount)
	for i := range postCount {
		t := float64(i) / float64(postCount-1)
		u := t*2.0 - 1.0 // -1 .. +1
		px := u * arcSpan * 0.5
		pz := -d*0.36 - (1.0-u*u)*curveDepth*0.55
		railPts[i] = [3]float64{px, deckH + railH, pz}

		// Vertical stanchion post + base flange.
		aqrmAddCylinder(&bs.brushedSteel, px, deckH, pz, 0.028, 0.026, railH, 10, true, true)
		aqrmAddCylinder(&bs.accentMetal, px, deckH, pz, 0.06, 0.05, 0.035, 10, true, true)
	}

	// Continuous curved top handrail, mid-bar, and translucent safety glass balustrade.
	for i := 0; i < postCount-1; i++ {
		p0 := railPts[i]
		p1 := railPts[i+1]
		aqrmAddCylinderBetween(&bs.brushedSteel, p0, p1, 0.032, 0.032, 10, true, true)
		aqrmAddCylinderBetween(&bs.accentMetal,
			[3]float64{p0[0], deckH + railH*0.48, p0[2]},
			[3]float64{p1[0], deckH + railH*0.48, p1[2]},
			0.016, 0.016, 8, true, true)
		// Translucent glass balustrade panel between stanchions.
		midX := 0.5 * (p0[0] + p1[0])
		midZ := 0.5 * (p0[2] + p1[2])
		dx, dz := p1[0]-p0[0], p1[2]-p0[2]
		segLen := math.Sqrt(dx*dx + dz*dz)
		yaw := math.Atan2(-dz, dx)
		aqrmAddRotBox(&bs.acrylicGlass, midX, deckH+railH*0.52, midZ, segLen-0.06, railH*0.76, 0.022, 0, yaw, 0)
	}

	// Three angled backlit species-guide touchscreens mounted along the curved railing.
	screenIndices := []int{1, 3, 5}
	for _, idx := range screenIndices {
		p := railPts[idx]
		yaw := -p[0] * 0.14
		sy := deckH + railH + 0.04
		sz := p[2] + 0.10
		aqrmAddRotBox(&bs.darkHull, p[0], sy, sz, 0.54, 0.34, 0.042, -0.62, yaw, 0)
		aqrmAddRotBox(&bs.biolumGlow, p[0], sy+0.014, sz+0.018, 0.46, 0.26, 0.014, -0.62, yaw, 0)
		// Support bracket arm connecting screen to railing.
		aqrmAddCylinderBetween(&bs.accentMetal, [3]float64{p[0], deckH + railH*0.86, p[2]}, [3]float64{p[0], sy - 0.04, sz}, 0.022, 0.022, 8, true, true)
	}

	// Gallery viewing bench set back on the +Z side of the deck.
	benchW := w * 0.58
	benchD := 0.56
	benchY := deckH + 0.46
	benchZ := d * 0.22
	// Wood seat slats.
	for s := range 4 {
		sz := benchZ - benchD*0.36 + float64(s)*(benchD*0.72/3.0)
		aqrmAddBox(&bs.deckWood, 0, benchY, sz, benchW, 0.045, 0.11)
	}
	// Brushed steel bench legs & cross stretcher.
	for _, sign := range []float64{-1, 1} {
		lx := sign * benchW * 0.40
		aqrmAddBox(&bs.brushedSteel, lx, deckH+0.22, benchZ, 0.06, 0.44, benchD*0.84)
		aqrmAddBox(&bs.accentMetal, lx, deckH+0.02, benchZ, 0.12, 0.04, benchD*0.92)
	}
	aqrmAddBox(&bs.darkHull, 0, deckH+0.18, benchZ, benchW*0.78, 0.05, 0.08)

	// Small deterministic floor sensor beacon detail.
	_ = rng.Unit()
}

// ---------------------------------------------------------------------------
// Preset 7: filtration-unit
// Industrial life-support pump skid with cylindrical sand filters,
// PVC pipe manifolds, and pressure gauges.
// ---------------------------------------------------------------------------

func aqrmBuildFiltrationUnit(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	skidH := 0.16

	// Heavy steel I-beam equipment skid base.
	aqrmAddBox(&bs.darkHull, 0, skidH*0.5, 0, w, skidH, d)
	aqrmAddBox(&bs.brushedSteel, 0, skidH+0.02, 0, w-0.12, 0.04, d-0.12)

	// Twin cylindrical pressurized sand-filter vessels on the left/center (-X side).
	tankR := min(w*0.16, d*0.30)
	tankH := h * 0.68
	tankX := [2]float64{-w * 0.27, w * 0.04}
	for i, tx := range tankX {
		// Tripod feet.
		for f := range 3 {
			fa := 2.0*math.Pi*float64(f)/3.0 + float64(i)*0.5
			fx := tx + tankR*0.72*math.Cos(fa)
			fz := -d*0.08 + tankR*0.72*math.Sin(fa)
			aqrmAddCylinder(&bs.darkHull, fx, skidH+0.04, fz, 0.042, 0.036, 0.20, 8, true, true)
		}
		// Main fiberglass/PVC cylindrical pressure vessel + domed top & bottom.
		vBase := skidH + 0.22
		aqrmAddCylinder(&bs.pvcPipe, tx, vBase, -d*0.08, tankR, tankR, tankH*0.74, 20, true, true)
		aqrmAddSphere(&bs.pvcPipe, tx, vBase+tankH*0.74, -d*0.08, tankR, tankR*0.48, tankR, 18, 10)
		aqrmAddSphere(&bs.pvcPipe, tx, vBase, -d*0.08, tankR, tankR*0.30, tankR, 16, 8)
		// Steel reinforcement bands.
		aqrmAddTorus(&bs.brushedSteel, tx, vBase+tankH*0.20, -d*0.08, tankR+0.015, 0.024, 20, 6, 'y')
		aqrmAddTorus(&bs.brushedSteel, tx, vBase+tankH*0.56, -d*0.08, tankR+0.015, 0.024, 20, 6, 'y')
		// Top multiport valve head.
		topY := vBase + tankH*0.74 + tankR*0.46
		aqrmAddCylinder(&bs.accentMetal, tx, topY, -d*0.08, tankR*0.32, tankR*0.28, 0.16, 12, true, true)
	}

	// Horizontal recirculation pump motor + impeller volute on the right (+X side).
	pumpX := w * 0.34
	pumpZ := d * 0.14
	pumpY := skidH + 0.34
	aqrmAddBox(&bs.darkHull, pumpX, skidH+0.14, pumpZ, 0.44, 0.20, 0.36)
	aqrmAddCylinderBetween(&bs.brushedSteel, [3]float64{pumpX - 0.18, pumpY, pumpZ}, [3]float64{pumpX + 0.20, pumpY, pumpZ}, 0.16, 0.16, 16, true, true)
	// Motor cooling fins.
	for f := range 5 {
		fx := pumpX - 0.12 + float64(f)*0.06
		aqrmAddCylinderBetween(&bs.darkHull, [3]float64{fx, pumpY, pumpZ}, [3]float64{fx + 0.018, pumpY, pumpZ}, 0.185, 0.185, 14, true, true)
	}
	// Volute housing.
	aqrmAddCylinder(&bs.accentMetal, pumpX-0.22, pumpY-0.14, pumpZ, 0.14, 0.14, 0.28, 14, true, true)

	// PVC pipe manifold header connecting both sand filters and the pump.
	headerZ := d * 0.30
	headerY := skidH + 0.78
	aqrmAddCylinderBetween(&bs.pvcPipe, [3]float64{-w * 0.40, headerY, headerZ}, [3]float64{w * 0.38, headerY, headerZ}, 0.052, 0.052, 12, true, true)
	aqrmAddCylinderBetween(&bs.pvcPipe, [3]float64{-w * 0.40, headerY - 0.34, headerZ}, [3]float64{w * 0.38, headerY - 0.34, headerZ}, 0.048, 0.048, 12, true, true)

	// Vertical risers from sand filters to manifold + red/accent valve handwheels.
	for _, tx := range tankX {
		aqrmAddCylinderBetween(&bs.pvcPipe, [3]float64{tx, headerY, headerZ}, [3]float64{tx, headerY, -d * 0.08}, 0.044, 0.044, 10, true, true)
		aqrmAddCylinderBetween(&bs.pvcPipe, [3]float64{tx, headerY - 0.34, headerZ}, [3]float64{tx, headerY - 0.34, -d * 0.08}, 0.042, 0.042, 10, true, true)
		// Ball-valve collar & handwheel.
		aqrmAddTorus(&bs.coralPrimary, tx, headerY, headerZ+0.09, 0.085, 0.018, 12, 6, 'z')
		aqrmAddCylinderBetween(&bs.accentMetal, [3]float64{tx, headerY, headerZ}, [3]float64{tx, headerY, headerZ + 0.09}, 0.022, 0.022, 8, true, true)
	}
	// Pump discharge riser into manifold.
	aqrmAddCylinderBetween(&bs.pvcPipe, [3]float64{pumpX - 0.22, pumpY + 0.12, pumpZ}, [3]float64{pumpX - 0.22, headerY, headerZ}, 0.046, 0.046, 10, true, true)

	// Three pressure gauges mounted along the upper manifold + backlit control panel.
	for i := range 3 {
		gx := -w*0.30 + float64(i)*w*0.26 + rng.RangeF(-0.01, 0.01)
		gy := headerY + 0.16
		aqrmAddCylinder(&bs.accentMetal, gx, headerY+0.04, headerZ, 0.014, 0.014, 0.10, 8, true, true)
		aqrmAddTorus(&bs.accentMetal, gx, gy, headerZ, 0.068, 0.018, 14, 6, 'z')
		aqrmAddCylinderBetween(&bs.reefLampGlow, [3]float64{gx, gy, headerZ - 0.012}, [3]float64{gx, gy, headerZ + 0.015}, 0.056, 0.056, 12, true, true)
	}

	// Upright life-support control cabinet on rear-right corner (+X, -Z).
	cabX := w * 0.35
	cabZ := -d * 0.24
	cabH := h * 0.56
	aqrmAddBox(&bs.darkHull, cabX, skidH+cabH*0.5, cabZ, 0.50, cabH, 0.34)
	aqrmAddBox(&bs.biolumGlow, cabX, skidH+cabH*0.72, cabZ+0.175, 0.34, 0.22, 0.018)
	aqrmAddBox(&bs.reefLampGlow, cabX-0.10, skidH+cabH*0.44, cabZ+0.175, 0.06, 0.06, 0.02)
	aqrmAddBox(&bs.coralAccent, cabX+0.08, skidH+cabH*0.44, cabZ+0.175, 0.06, 0.06, 0.02)
}

// ---------------------------------------------------------------------------
// Preset 8: aquarium-hall
// Complete curated aquarium gallery vignette combining glass tunnel, coral tank,
// jellyfish cylinder, touch pool, and observation deck.
// ---------------------------------------------------------------------------

func aqrmBuildAquariumHall(bs *aqrmBuilderSet, w, d, h float64, rng *aqrmRNG) {
	floorH := 0.18

	// Grand gallery floor slab with subtle perimeter trim and recessed walkway lighting.
	aqrmAddBox(&bs.darkHull, 0, floorH*0.5, 0, w, floorH, d)
	aqrmAddBox(&bs.deckWood, 0, floorH+0.01, 0, w*0.88, 0.02, d*0.84)
	aqrmAddBox(&bs.reefLampGlow, -w*0.45, floorH+0.015, 0, 0.05, 0.02, d*0.88)
	aqrmAddBox(&bs.reefLampGlow, w*0.45, floorH+0.015, 0, 0.05, 0.02, d*0.88)

	// Helper to stamp a sub-preset translated to (ox, oy, oz) and rotated around Y.
	stampSub := func(buildFn func(*aqrmBuilderSet, float64, float64, float64, *aqrmRNG), subW, subD, subH, ox, oy, oz, yaw float64) {
		var sub aqrmBuilderSet
		buildFn(&sub, subW, subD, subH, rng)
		srcList := aqrmAllBuilders(&sub)
		dstList := aqrmAllBuilders(bs)
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		for k, src := range srcList {
			if len(src.Pos) == 0 {
				continue
			}
			dst := dstList[k]
			base := uint32(len(dst.Pos))
			for i := range src.Pos {
				p := src.Pos[i]
				n := src.Nrm[i]
				px := float64(p.X)*cy + float64(p.Z)*sy + ox
				py := float64(p.Y) + oy
				pz := -float64(p.X)*sy + float64(p.Z)*cy + oz
				nx := float64(n.X)*cy + float64(n.Z)*sy
				ny := float64(n.Y)
				nz := -float64(n.X)*sy + float64(n.Z)*cy
				dst.Pos = append(dst.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				dst.Nrm = append(dst.Nrm, aqrmToVec3(aqrmVecNorm([3]float64{nx, ny, nz})))
				dst.Uv = append(dst.Uv, src.Uv[i])
			}
			for _, id := range src.Idx {
				dst.Idx = append(dst.Idx, base+id)
			}
		}
	}

	// 1. Center-back hero glass tunnel archway.
	stampSub(aqrmBuildGlassTunnel, 3.10, 4.10, h*0.84, 0, floorH, -d*0.18, 0)

	// 2. Left-flank tall recessed coral exhibit tank facing inward (+X).
	stampSub(aqrmBuildCoralTank, 3.00, 1.45, h*0.76, -w*0.36, floorH, -d*0.04, math.Pi*0.5)

	// 3. Right-flank floor-to-ceiling backlit jellyfish cylinder.
	stampSub(aqrmBuildJellyfishTank, 1.55, 1.55, h*0.92, w*0.33, floorH, -d*0.16, 0)

	// 4. Front-right low oval touch pool with tidepool rim and info sign.
	stampSub(aqrmBuildTouchPool, 2.40, 1.75, 1.12, w*0.24, floorH, d*0.26, -0.25)

	// 5. Front-left curved observation deck with touchscreens & viewing bench.
	stampSub(aqrmBuildObservationDeck, 3.10, 1.85, 1.32, -w*0.22, floorH, d*0.26, 0.18)

	// Gallery ceiling structural beams framing the hall vignette.
	beamY := h - 0.14
	for _, zOff := range []float64{-d * 0.42, d * 0.42} {
		aqrmAddBox(&bs.brushedSteel, 0, beamY, zOff, w*0.96, 0.18, 0.22)
		for _, sign := range []float64{-1, 1} {
			aqrmAddBox(&bs.darkHull, sign*w*0.46, floorH+(beamY-floorH)*0.5, zOff, 0.22, beamY-floorH, 0.22)
		}
	}
}

// BuildAquarium generates a deterministic procedural aquarium, marine-lab, or underwater
// exhibit prop aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and distinct PBR material slots.
func BuildAquarium(opts AquariumOptions) (*scenemodel.Built, AquariumReport, error) {
	norm, err := aqrmResolveOpts(opts)
	if err != nil {
		return nil, AquariumReport{}, err
	}

	rng := aqrmNewRNG(norm.seed)
	var bs aqrmBuilderSet

	switch norm.preset {
	case AquariumTypeGlassTunnel:
		aqrmBuildGlassTunnel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeCoralTank:
		aqrmBuildCoralTank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeTouchPool:
		aqrmBuildTouchPool(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeJellyfishTank:
		aqrmBuildJellyfishTank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeDiveBell:
		aqrmBuildDiveBell(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeObservationDeck:
		aqrmBuildObservationDeck(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeFiltrationUnit:
		aqrmBuildFiltrationUnit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AquariumTypeAquariumHall:
		aqrmBuildAquariumHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := aqrmSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range aqrmAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type aqrmSlot struct {
		name         string
		builder      *aqrmMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []aqrmSlot{
		{
			name:         "acrylic_glass",
			builder:      &bs.acrylicGlass,
			color:        pal.acrylicGlass,
			roughness:    0.06,
			metallic:     0.02,
			transmission: 0.78,
			ior:          1.49,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "water_volume",
			builder:      &bs.waterVolume,
			color:        pal.waterVolume,
			roughness:    0.08,
			metallic:     0.0,
			transmission: 0.68,
			ior:          1.333,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "brushed_steel",
			builder:   &bs.brushedSteel,
			color:     pal.brushedSteel,
			roughness: 0.32,
			metallic:  0.88,
		},
		{
			name:      "dark_hull",
			builder:   &bs.darkHull,
			color:     pal.darkHull,
			roughness: 0.52,
			metallic:  0.35,
		},
		{
			name:      "accent_metal",
			builder:   &bs.accentMetal,
			color:     pal.accentMetal,
			roughness: 0.26,
			metallic:  0.90,
		},
		{
			name:      "reef_sand",
			builder:   &bs.reefSand,
			color:     pal.reefSand,
			roughness: 0.92,
			metallic:  0.0,
		},
		{
			name:      "coral_primary",
			builder:   &bs.coralPrimary,
			color:     pal.coralPrimary,
			roughness: 0.60,
			metallic:  0.0,
		},
		{
			name:      "coral_accent",
			builder:   &bs.coralAccent,
			color:     pal.coralAccent,
			roughness: 0.58,
			metallic:  0.0,
		},
		{
			name:      "basalt_rock",
			builder:   &bs.basaltRock,
			color:     pal.basaltRock,
			roughness: 0.88,
			metallic:  0.04,
		},
		{
			name:      "pvc_pipe",
			builder:   &bs.pvcPipe,
			color:     pal.pvcPipe,
			roughness: 0.42,
			metallic:  0.04,
		},
		{
			name:      "deck_wood",
			builder:   &bs.deckWood,
			color:     pal.deckWood,
			roughness: 0.56,
			metallic:  0.02,
		},
		{
			name:      "reef_lamp_glow",
			builder:   &bs.reefLampGlow,
			color:     pal.reefLampBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.reefLampEmit,
		},
		{
			name:      "biolum_glow",
			builder:   &bs.biolumGlow,
			color:     pal.biolumBase,
			roughness: 0.20,
			metallic:  0.0,
			emissive:  pal.biolumEmit,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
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
			return nil, AquariumReport{}, fmt.Errorf("scene: aquarium %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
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
		return nil, AquariumReport{}, fmt.Errorf("scene: aquarium %q produced no geometry", norm.preset)
	}

	nodeName := "aquarium_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, AquariumReport{}, err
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

	report := AquariumReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       aqrmRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       aqrmRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      aqrmRound6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildAquariumSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// aquarium or marine-lab GLB asset under oceanic gallery lighting with hero framing.
func BuildAquariumSceneDoc(glbRelPath string, report AquariumReport) *sceneformat.SceneDoc {
	_, pal, err := aqrmResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = aqrmResolveStyle(DefaultAquariumStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.42
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := aqrmLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.72)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "aquarium_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    aqrmRoundF32(camX),
			Y:    aqrmRoundF32(camY),
			PosZ: aqrmRoundF32(camZ),
			RotX: aqrmRoundF32(camPitch),
			RotY: aqrmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "aquarium_key",
			Name: "Aquarium Overhead Key Light",
			X:    aqrmRoundF32(cx - dist*0.55),
			Y:    aqrmRoundF32(cy + dist*1.10),
			PosZ: aqrmRoundF32(cz + dist*0.60),
			RotX: -0.74,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "aquarium_rim",
			Name: "Oceanic Caustic Rim Light",
			X:    aqrmRoundF32(cx + dist*0.80),
			Y:    aqrmRoundF32(cy + dist*0.50),
			PosZ: aqrmRoundF32(cz - dist*0.80),
			RotX: -0.32,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "tank_accent",
			Name: "Bioluminescent Tank Accent",
			X:    aqrmRoundF32(cx + spanX*0.18),
			Y:    aqrmRoundF32(max(0.85, spanY*0.55)),
			PosZ: aqrmRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     aqrmRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Aquarium " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Aquarium & Marine Lab - " + report.Type,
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
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.24,
				HeightDensity: fogDensity,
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

// BuildAquariumSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated aquarium or marine-lab asset.
func BuildAquariumSceneYAML(glbRelPath string, report AquariumReport) ([]byte, error) {
	doc := BuildAquariumSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate aquarium scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode aquarium scene: %w", err)
	}
	return raw, nil
}

func aqrmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(aqrmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func aqrmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func aqrmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
