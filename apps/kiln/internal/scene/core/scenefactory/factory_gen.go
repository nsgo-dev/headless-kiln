package scenefactory

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural assembly-line factory, conveyor, and industrial robotics presets for BuildFactory.
const (
	FactoryTypeConveyorBelt   = "conveyor-belt"
	FactoryTypeRobotArm       = "robot-arm"
	FactoryTypeStampingPress  = "stamping-press"
	FactoryTypePalletJack     = "pallet-jack"
	FactoryTypeOverheadGantry = "overhead-gantry"
	FactoryTypeSafetyBarrier  = "safety-barrier"
	FactoryTypeControlBooth   = "control-booth"
	FactoryTypeAssemblyLine   = "assembly-line"
)

// Supported visual styles for procedural factory and industrial robotics props.
const (
	FactoryStyleSafetyYellow   = "safety-yellow"
	FactoryStyleRoboticsOrange = "robotics-orange"
	FactoryStyleCleanroomWhite = "cleanroom-white"
	FactoryStyleRustFoundry    = "rust-foundry"
)

// Defaults for procedural factory prop generation.
const (
	DefaultFactoryType  = FactoryTypeConveyorBelt
	DefaultFactoryStyle = FactoryStyleSafetyYellow
	DefaultFactorySeed  = int64(1)
)

// FactoryTypes returns all 8 supported industrial factory presets in canonical order.
func FactoryTypes() []string {
	return []string{
		FactoryTypeConveyorBelt,
		FactoryTypeRobotArm,
		FactoryTypeStampingPress,
		FactoryTypePalletJack,
		FactoryTypeOverheadGantry,
		FactoryTypeSafetyBarrier,
		FactoryTypeControlBooth,
		FactoryTypeAssemblyLine,
	}
}

// FactoryStyles returns all 4 supported factory visual styles in canonical order.
func FactoryStyles() []string {
	return []string{
		FactoryStyleSafetyYellow,
		FactoryStyleRoboticsOrange,
		FactoryStyleCleanroomWhite,
		FactoryStyleRustFoundry,
	}
}

// FactoryOptions configures procedural assembly-line factory, conveyor, and industrial
// robotics prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, UVs, outward unit normals, tangents, and distinct PBR materials.
type FactoryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// FactoryReport summarizes a generated procedural factory asset.
type FactoryReport struct {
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

type fctrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func fctrDefaultDims(preset string) (fctrDefaults, bool) {
	switch preset {
	case FactoryTypeConveyorBelt:
		return fctrDefaults{Width: 5.60, Depth: 1.80, Height: 1.55}, true
	case FactoryTypeRobotArm:
		return fctrDefaults{Width: 2.20, Depth: 2.40, Height: 3.10}, true
	case FactoryTypeStampingPress:
		return fctrDefaults{Width: 3.40, Depth: 2.60, Height: 4.40}, true
	case FactoryTypePalletJack:
		return fctrDefaults{Width: 2.60, Depth: 2.20, Height: 1.85}, true
	case FactoryTypeOverheadGantry:
		return fctrDefaults{Width: 8.60, Depth: 3.80, Height: 6.20}, true
	case FactoryTypeSafetyBarrier:
		return fctrDefaults{Width: 3.60, Depth: 0.65, Height: 1.45}, true
	case FactoryTypeControlBooth:
		return fctrDefaults{Width: 4.20, Depth: 3.40, Height: 4.85}, true
	case FactoryTypeAssemblyLine:
		return fctrDefaults{Width: 13.60, Depth: 9.60, Height: 5.40}, true
	default:
		return fctrDefaults{}, false
	}
}

type fctrStylePalette struct {
	machinerySteel  math3d.Vec4
	safetyAccent    math3d.Vec4
	darkSteel       math3d.Vec4
	rubberBelt      math3d.Vec4
	brushedAluminum math3d.Vec4
	palletWood      math3d.Vec4
	boothGlass      math3d.Vec4
	scadaBase       math3d.Vec4
	scadaEmit       math3d.Vec3
	beaconBase      math3d.Vec4
	beaconEmit      math3d.Vec3
	steelRough      float32
	accentRough     float32
	skyZenith       string
	skyHorizon      string
	skyGround       string
	ambientHex      string
	fogHex          string
	keyHex          string
	rimHex          string
	pointHex        string
	ambInt          float32
	iblInt          float32
	keyInt          float32
	rimInt          float32
	pointInt        float32
	fogDensity      float32
	exposure        float32
}

func fctrResolveStyle(style string) (string, fctrStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultFactoryStyle
	}
	switch s {
	case FactoryStyleSafetyYellow:
		return s, fctrStylePalette{
			machinerySteel:  math3d.Vec4{X: 0.28, Y: 0.33, Z: 0.37, W: 1.0},
			safetyAccent:    math3d.Vec4{X: 0.95, Y: 0.74, Z: 0.08, W: 1.0},
			darkSteel:       math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
			rubberBelt:      math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
			brushedAluminum: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
			palletWood:      math3d.Vec4{X: 0.62, Y: 0.46, Z: 0.28, W: 1.0},
			boothGlass:      math3d.Vec4{X: 0.22, Y: 0.42, Z: 0.52, W: 1.0},
			scadaBase:       math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.96, W: 1.0},
			scadaEmit:       math3d.Vec3{X: 0.45, Y: 2.35, Z: 2.85},
			beaconBase:      math3d.Vec4{X: 1.00, Y: 0.62, Z: 0.10, W: 1.0},
			beaconEmit:      math3d.Vec3{X: 3.40, Y: 1.85, Z: 0.25},
			steelRough:      0.42,
			accentRough:     0.36,
			skyZenith:       "#1b2430",
			skyHorizon:      "#5a6774",
			skyGround:       "#25292e",
			ambientHex:      "#9fb0bf",
			fogHex:          "#3d4752",
			keyHex:          "#eef5ff",
			rimHex:          "#ffca78",
			pointHex:        "#ff9e2c",
			ambInt:          0.42,
			iblInt:          0.52,
			keyInt:          2.35,
			rimInt:          0.85,
			pointInt:        2.40,
			fogDensity:      0.010,
			exposure:        1.02,
		}, nil
	case FactoryStyleRoboticsOrange:
		return s, fctrStylePalette{
			machinerySteel:  math3d.Vec4{X: 0.21, Y: 0.23, Z: 0.27, W: 1.0},
			safetyAccent:    math3d.Vec4{X: 0.94, Y: 0.36, Z: 0.06, W: 1.0},
			darkSteel:       math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0},
			rubberBelt:      math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
			brushedAluminum: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.85, W: 1.0},
			palletWood:      math3d.Vec4{X: 0.56, Y: 0.40, Z: 0.24, W: 1.0},
			boothGlass:      math3d.Vec4{X: 0.18, Y: 0.34, Z: 0.46, W: 1.0},
			scadaBase:       math3d.Vec4{X: 0.24, Y: 0.95, Z: 0.64, W: 1.0},
			scadaEmit:       math3d.Vec3{X: 0.55, Y: 2.70, Z: 1.75},
			beaconBase:      math3d.Vec4{X: 1.00, Y: 0.34, Z: 0.14, W: 1.0},
			beaconEmit:      math3d.Vec3{X: 3.60, Y: 1.10, Z: 0.30},
			steelRough:      0.38,
			accentRough:     0.30,
			skyZenith:       "#121824",
			skyHorizon:      "#3c485a",
			skyGround:       "#1c1f24",
			ambientHex:      "#8ca2b8",
			fogHex:          "#2c3644",
			keyHex:          "#e8f1ff",
			rimHex:          "#ff8b4a",
			pointHex:        "#ff6e26",
			ambInt:          0.36,
			iblInt:          0.48,
			keyInt:          2.25,
			rimInt:          0.95,
			pointInt:        2.75,
			fogDensity:      0.012,
			exposure:        1.04,
		}, nil
	case FactoryStyleCleanroomWhite:
		return s, fctrStylePalette{
			machinerySteel:  math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.92, W: 1.0},
			safetyAccent:    math3d.Vec4{X: 0.14, Y: 0.62, Z: 0.78, W: 1.0},
			darkSteel:       math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.31, W: 1.0},
			rubberBelt:      math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0},
			brushedAluminum: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
			palletWood:      math3d.Vec4{X: 0.74, Y: 0.66, Z: 0.52, W: 1.0},
			boothGlass:      math3d.Vec4{X: 0.42, Y: 0.68, Z: 0.80, W: 1.0},
			scadaBase:       math3d.Vec4{X: 0.34, Y: 0.84, Z: 1.00, W: 1.0},
			scadaEmit:       math3d.Vec3{X: 0.85, Y: 2.25, Z: 3.10},
			beaconBase:      math3d.Vec4{X: 0.26, Y: 0.96, Z: 0.84, W: 1.0},
			beaconEmit:      math3d.Vec3{X: 0.60, Y: 2.95, Z: 2.55},
			steelRough:      0.26,
			accentRough:     0.24,
			skyZenith:       "#b8d0e4",
			skyHorizon:      "#eef4f8",
			skyGround:       "#cfd8e0",
			ambientHex:      "#dce6f0",
			fogHex:          "#dce6ee",
			keyHex:          "#ffffff",
			rimHex:          "#b6e6ff",
			pointHex:        "#7ce4ff",
			ambInt:          0.56,
			iblInt:          0.64,
			keyInt:          2.45,
			rimInt:          0.74,
			pointInt:        2.10,
			fogDensity:      0.005,
			exposure:        0.98,
		}, nil
	case FactoryStyleRustFoundry:
		return s, fctrStylePalette{
			machinerySteel:  math3d.Vec4{X: 0.36, Y: 0.24, Z: 0.19, W: 1.0},
			safetyAccent:    math3d.Vec4{X: 0.72, Y: 0.44, Z: 0.14, W: 1.0},
			darkSteel:       math3d.Vec4{X: 0.16, Y: 0.12, Z: 0.11, W: 1.0},
			rubberBelt:      math3d.Vec4{X: 0.11, Y: 0.09, Z: 0.08, W: 1.0},
			brushedAluminum: math3d.Vec4{X: 0.56, Y: 0.52, Z: 0.47, W: 1.0},
			palletWood:      math3d.Vec4{X: 0.44, Y: 0.30, Z: 0.18, W: 1.0},
			boothGlass:      math3d.Vec4{X: 0.28, Y: 0.34, Z: 0.30, W: 1.0},
			scadaBase:       math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.22, W: 1.0},
			scadaEmit:       math3d.Vec3{X: 2.80, Y: 1.75, Z: 0.40},
			beaconBase:      math3d.Vec4{X: 1.00, Y: 0.30, Z: 0.08, W: 1.0},
			beaconEmit:      math3d.Vec3{X: 3.80, Y: 0.95, Z: 0.20},
			steelRough:      0.66,
			accentRough:     0.58,
			skyZenith:       "#1a120f",
			skyHorizon:      "#5a3a26",
			skyGround:       "#241914",
			ambientHex:      "#94725a",
			fogHex:          "#463022",
			keyHex:          "#ffd8b2",
			rimHex:          "#ff7a36",
			pointHex:        "#ff5c1a",
			ambInt:          0.32,
			iblInt:          0.38,
			keyInt:          2.10,
			rimInt:          0.98,
			pointInt:        3.05,
			fogDensity:      0.016,
			exposure:        1.06,
		}, nil
	default:
		return "", fctrStylePalette{}, fmt.Errorf("scene: unsupported factory style %q (want one of: %s)", style, strings.Join(FactoryStyles(), ", "))
	}
}

type fctrResolvedOpts struct {
	preset  string
	style   string
	palette fctrStylePalette
	width   float64
	depth   float64
	height  float64
	defDims fctrDefaults
	seed    int64
}

func fctrResolveOptions(opts FactoryOptions) (fctrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultFactoryType
	}
	defs, ok := fctrDefaultDims(preset)
	if !ok {
		return fctrResolvedOpts{}, fmt.Errorf("scene: unsupported factory type %q (want one of: %s)", opts.Type, strings.Join(FactoryTypes(), ", "))
	}

	style, pal, err := fctrResolveStyle(opts.Style)
	if err != nil {
		return fctrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !fctrIsPosFinite(w) {
		return fctrResolvedOpts{}, fmt.Errorf("scene: factory width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !fctrIsPosFinite(d) {
		return fctrResolvedOpts{}, fmt.Errorf("scene: factory depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !fctrIsPosFinite(h) {
		return fctrResolvedOpts{}, fmt.Errorf("scene: factory height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultFactorySeed
	}

	return fctrResolvedOpts{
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

func fctrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// fctrRNG is a deterministic xorshift64* PRNG for industrial prop variations.
type fctrRNG struct {
	state uint64
}

func fctrNewRNG(seed int64) *fctrRNG {
	s := uint64(seed) ^ 0x464143544f525938
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &fctrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *fctrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *fctrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *fctrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// fctrMeshBuilder accumulates geometry for one PBR material slot.
type fctrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type fctrBuilderSet struct {
	machinerySteel  fctrMeshBuilder
	safetyAccent    fctrMeshBuilder
	darkSteel       fctrMeshBuilder
	rubberBelt      fctrMeshBuilder
	brushedAluminum fctrMeshBuilder
	palletWood      fctrMeshBuilder
	boothGlass      fctrMeshBuilder
	scadaGlow       fctrMeshBuilder
	beaconGlow      fctrMeshBuilder
}

func fctrAllBuilders(bs *fctrBuilderSet) []*fctrMeshBuilder {
	return []*fctrMeshBuilder{
		&bs.machinerySteel,
		&bs.safetyAccent,
		&bs.darkSteel,
		&bs.rubberBelt,
		&bs.brushedAluminum,
		&bs.palletWood,
		&bs.boothGlass,
		&bs.scadaGlow,
		&bs.beaconGlow,
	}
}

func fctrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func fctrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func fctrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func fctrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func fctrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func fctrVecNorm(a [3]float64) [3]float64 {
	l := fctrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func fctrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func fctrRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func fctrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fctrToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func fctrPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := fctrVecNorm(fctrVecCross(up, dir))
	v := fctrVecNorm(fctrVecCross(dir, u))
	return u, v
}

func fctrXform(ox, oz, yaw float64, local [3]float64) [3]float64 {
	r := fctrRotY(local, yaw)
	return [3]float64{ox + r[0], r[1], oz + r[2]}
}

func (b *fctrMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := fctrVecCross(fctrVecSub(c, a), fctrVecSub(d, a))
	if fctrVecLen(cr) < 1e-12 {
		return
	}
	nv := fctrToVec3(fctrVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, fctrToVec3(a), fctrToVec3(c), fctrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *fctrMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	if uScale < 1e-4 {
		uScale = 1
	}
	if vScale < 1e-4 {
		vScale = 1
	}
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *fctrMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = fctrVecAdd(fctrRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

// addLocalBox places an axis-aligned box in the local frame of (ox, oz, yaw).
func (b *fctrMeshBuilder) AddLocalBox(ox, oz, yaw float64, localCenter, size [3]float64) {
	c := fctrXform(ox, oz, yaw, localCenter)
	b.AddBox(c, size, 0, yaw, 0)
}

func (b *fctrMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := fctrVecSub(p1, p0)
	length := fctrVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := fctrVecScale(axis, 1.0/length)
	u, v := fctrPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := fctrVecAdd(fctrVecScale(u, ca), fctrVecScale(v, sa))
		ring0[i] = fctrVecAdd(p0, fctrVecScale(radial, r0))
		ring1[i] = fctrVecAdd(p1, fctrVecScale(radial, r1))
	}

	circ := math.Pi * (r0 + r1)
	if circ < 0.05 {
		circ = 0.05
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		b.AddTri(ring0[i], ring0[ni], ring1[ni], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[ni], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
	if cap1 && r1 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (b *fctrMeshBuilder) AddSphere(center [3]float64, r float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	if r <= 1e-6 {
		return
	}
	grid := make([][][3]float64, stacks+1)
	for st := 0; st <= stacks; st++ {
		phi := math.Pi * float64(st) / float64(stacks)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[st] = make([][3]float64, slices+1)
		for sl := 0; sl <= slices; sl++ {
			th := 2.0 * math.Pi * float64(sl) / float64(slices)
			ct, stSin := math.Cos(th), math.Sin(th)
			grid[st][sl] = [3]float64{
				center[0] + r*sp*ct,
				center[1] + r*cp,
				center[2] + r*sp*stSin,
			}
		}
	}
	for st := 0; st < stacks; st++ {
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)
		for sl := 0; sl < slices; sl++ {
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)
			p00 := grid[st][sl]
			p10 := grid[st+1][sl]
			p11 := grid[st+1][sl+1]
			p01 := grid[st][sl+1]
			if st > 0 {
				b.AddTri(p00, p01, p11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if st < stacks-1 {
				b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *fctrMeshBuilder) AddTorusArc(center [3]float64, majorR, minorR, startAng, endAng float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 4 {
		majSegs = 4
	}
	if minSegs < 4 {
		minSegs = 4
	}
	fullLoop := math.Abs(endAng-startAng-2*math.Pi) < 1e-4
	steps := majSegs + 1
	if fullLoop {
		steps = majSegs
	}
	grid := make([][][3]float64, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(majSegs)
		u := startAng + (endAng-startAng)*t
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			local := [3]float64{rr * cu, minorR * sv, rr * su}
			grid[i][j] = fctrVecAdd(fctrRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := i + 1
		if fullLoop {
			ni = (i + 1) % majSegs
		}
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			a := grid[i][j]
			c := grid[i][nj]
			d := grid[ni][nj]
			e := grid[ni][j]
			b.AddTri(a, c, d, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(a, d, e, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// addPolylineTube builds a segmented hydraulic hose or cable along pts.
func (b *fctrMeshBuilder) AddPolylineTube(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinderBetween(pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			b.AddSphere(pts[i], radius*1.04, segs, 4)
		}
	}
}

func (b *fctrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-9 {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func fctrSetBoundsY(bs *fctrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range fctrAllBuilders(bs) {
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

// fctrAddBeacon adds a compact industrial rotating warning beacon light at world pos.
func fctrAddBeacon(bs *fctrBuilderSet, base [3]float64, scale float64) {
	topBase := [3]float64{base[0], base[1] + 0.08*scale, base[2]}
	bs.darkSteel.AddCylinderBetween(base, topBase, 0.095*scale, 0.085*scale, 10, true, true)
	topLens := [3]float64{base[0], base[1] + 0.22*scale, base[2]}
	bs.beaconGlow.AddCylinderBetween(topBase, topLens, 0.072*scale, 0.068*scale, 10, true, true)
	bs.beaconGlow.AddSphere(topLens, 0.068*scale, 10, 6)
	bs.darkSteel.AddCylinderBetween(
		[3]float64{base[0], base[1] + 0.27*scale, base[2]},
		[3]float64{base[0], base[1] + 0.30*scale, base[2]},
		0.052*scale, 0.045*scale, 8, true, true,
	)
}

// fctrAddHazardStripeBar adds a horizontal bar segmented into alternating safetyAccent and darkSteel blocks.
func fctrAddHazardStripeBar(bs *fctrBuilderSet, ox, oz, yaw, cx, cy, cz, length, height, depth float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	segLen := length / float64(stripes)
	startX := cx - length*0.5 + segLen*0.5
	for i := 0; i < stripes; i++ {
		bx := startX + float64(i)*segLen
		if i%2 == 0 {
			bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{bx, cy, cz}, [3]float64{segLen, height, depth})
		} else {
			bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{bx, cy, cz}, [3]float64{segLen, height, depth})
		}
	}
}

// fctrAddBandedCrate adds a wooden or metal industrial cargo crate with corner guards and strapping bands.
func fctrAddBandedCrate(bs *fctrBuilderSet, ox, oz, yaw, cx, yBase, cz, w, h, d float64, wood bool) {
	center := [3]float64{cx, yBase + h*0.5, cz}
	if wood {
		bs.palletWood.AddLocalBox(ox, oz, yaw, center, [3]float64{w, h, d})
	} else {
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, center, [3]float64{w, h, d})
	}
	// Recessed top/bottom trim battens
	bs.palletWood.AddLocalBox(ox, oz, yaw, [3]float64{cx, yBase + 0.03, cz}, [3]float64{w + 0.02, 0.06, d + 0.02})
	bs.palletWood.AddLocalBox(ox, oz, yaw, [3]float64{cx, yBase + h - 0.03, cz}, [3]float64{w + 0.02, 0.06, d + 0.02})
	// Twin steel strapping bands
	for _, sx := range []float64{-w * 0.28, w * 0.28} {
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{cx + sx, yBase + h*0.5, cz}, [3]float64{0.035, h + 0.025, d + 0.025})
	}
	// Safety corner edge protectors
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.safetyAccent.AddLocalBox(ox, oz, yaw,
				[3]float64{cx + sx*(w*0.5), yBase + h*0.5, cz + sz*(d*0.5)},
				[3]float64{0.045, h * 0.86, 0.045},
			)
		}
	}
}

// fctrBuildConveyorBelt builds preset 1: modular heavy steel roller-and-belt assembly conveyor section.
func fctrBuildConveyorBelt(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, rng *fctrRNG) {
	deckY := height * 0.58
	beltW := depth * 0.56
	frameW := beltW + 0.16
	frameH := 0.22
	legCount := 4
	if width < 3.6 {
		legCount = 3
	}

	// 1. Heavy steel A-frame support legs with floor anchor pads & cross-bracing
	for i := 0; i < legCount; i++ {
		t := float64(i) / float64(legCount-1)
		lx := -width*0.44 + t*(width*0.88)
		for _, side := range []float64{-1, 1} {
			lz := side * (frameW * 0.44)
			// Bolted floor footpad flush at y = 0
			bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{lx, 0.025, lz}, [3]float64{0.20, 0.05, 0.20})
			// Vertical steel leg post
			bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{lx, deckY * 0.5, lz}, [3]float64{0.10, deckY - 0.06, 0.10})
		}
		// Horizontal leg crossbeam
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{lx, deckY * 0.34, 0}, [3]float64{0.08, 0.08, frameW * 0.86})
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{lx, deckY * 0.78, 0}, [3]float64{0.09, 0.09, frameW * 0.90})
	}
	// Longitudinal lower tie stringers
	for _, side := range []float64{-1, 1} {
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{0, deckY * 0.34, side * frameW * 0.44}, [3]float64{width * 0.88, 0.06, 0.06})
	}

	// 2. Side chassis C-channels and safety accent trim
	for _, side := range []float64{-1, 1} {
		sz := side * (frameW * 0.5)
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{0, deckY, sz}, [3]float64{width, frameH, 0.09})
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, deckY + frameH*0.26, sz + side*0.048}, [3]float64{width * 0.96, 0.055, 0.02})
		// Elevated brushed aluminum product guide rails on brackets
		railY := deckY + frameH*0.5 + 0.16
		bs.brushedAluminum.AddLocalBox(ox, oz, yaw, [3]float64{0, railY, side * (beltW*0.5 + 0.03)}, [3]float64{width * 0.94, 0.045, 0.035})
		for bIdx := 0; bIdx < 5; bIdx++ {
			bx := -width*0.42 + float64(bIdx)*(width*0.84/4.0)
			bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{bx, deckY + frameH*0.5 + 0.08, side * (beltW*0.5 + 0.05)}, [3]float64{0.04, 0.16, 0.05})
		}
	}

	// 3. Head and tail drive drums + intermediate brushed aluminum rollers
	drumR := 0.115
	for _, endX := range []float64{-width * 0.48, width * 0.48} {
		p0 := fctrXform(ox, oz, yaw, [3]float64{endX, deckY, -beltW * 0.52})
		p1 := fctrXform(ox, oz, yaw, [3]float64{endX, deckY, beltW * 0.52})
		bs.brushedAluminum.AddCylinderBetween(p0, p1, drumR, drumR, 14, true, true)
		// Bearing pillow blocks
		for _, side := range []float64{-1, 1} {
			bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{endX, deckY, side * (frameW*0.5 + 0.05)}, [3]float64{0.16, 0.16, 0.08})
		}
	}
	rollerCount := 14
	for i := 0; i < rollerCount; i++ {
		rx := -width*0.43 + float64(i)*(width*0.86/float64(rollerCount-1))
		p0 := fctrXform(ox, oz, yaw, [3]float64{rx, deckY + 0.06, -beltW * 0.49})
		p1 := fctrXform(ox, oz, yaw, [3]float64{rx, deckY + 0.06, beltW * 0.49})
		bs.brushedAluminum.AddCylinderBetween(p0, p1, 0.036, 0.036, 8, true, true)
	}

	// 4. Continuous dark rubber conveyor belt with transverse grip cleats
	beltTopY := deckY + 0.108
	bs.rubberBelt.AddLocalBox(ox, oz, yaw, [3]float64{0, beltTopY, 0}, [3]float64{width * 0.96, 0.032, beltW * 0.94})
	bs.rubberBelt.AddLocalBox(ox, oz, yaw, [3]float64{0, deckY - 0.105, 0}, [3]float64{width * 0.94, 0.028, beltW * 0.90})
	cleatCount := 16
	for i := 0; i < cleatCount; i++ {
		cx := -width*0.45 + float64(i)*(width*0.90/float64(cleatCount-1))
		bs.rubberBelt.AddLocalBox(ox, oz, yaw, [3]float64{cx, beltTopY + 0.020, 0}, [3]float64{0.025, 0.014, beltW * 0.90})
	}

	// 5. Side-mounted electric drive motor housing, gearbox, and control switch box
	motorX := width * 0.34
	motorZ := frameW*0.5 + 0.24
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{motorX, deckY - 0.04, frameW*0.5 + 0.11}, [3]float64{0.26, 0.24, 0.18})
	m0 := fctrXform(ox, oz, yaw, [3]float64{motorX - 0.22, deckY - 0.04, motorZ + 0.10})
	m1 := fctrXform(ox, oz, yaw, [3]float64{motorX + 0.24, deckY - 0.04, motorZ + 0.10})
	bs.machinerySteel.AddCylinderBetween(m0, m1, 0.15, 0.15, 12, true, true)
	// Cooling fins around motor
	for f := -2; f <= 2; f++ {
		fx := motorX + float64(f)*0.075
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{fx, deckY - 0.04, motorZ + 0.10}, [3]float64{0.022, 0.33, 0.33})
	}
	// Control switch box & glowing run status indicator
	ctrlX := -width * 0.24
	ctrlZ := frameW*0.5 + 0.12
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{ctrlX, deckY + 0.02, ctrlZ}, [3]float64{0.28, 0.34, 0.14})
	bs.scadaGlow.AddLocalBox(ox, oz, yaw, [3]float64{ctrlX, deckY + 0.08, ctrlZ + 0.075}, [3]float64{0.18, 0.10, 0.015})
	bs.beaconGlow.AddLocalBox(ox, oz, yaw, [3]float64{ctrlX + 0.07, deckY - 0.06, ctrlZ + 0.075}, [3]float64{0.045, 0.045, 0.02})

	// 6. Industrial cargo crates riding on the belt
	crateY := beltTopY + 0.018
	crateXs := []float64{-width * 0.28, width * 0.02, width * 0.30}
	for i, cx := range crateXs {
		jitterX := rng.RangeF(-0.08, 0.08)
		jitterZ := rng.RangeF(-0.05, 0.05)
		cw := 0.62 + rng.RangeF(-0.06, 0.08)
		ch := 0.42 + rng.RangeF(-0.05, 0.10)
		cd := beltW * (0.64 + rng.RangeF(-0.06, 0.08))
		fctrAddBandedCrate(bs, ox, oz, yaw, cx+jitterX, crateY, jitterZ, cw, ch, cd, i%2 == 0)
	}
}

// fctrBuildRobotArm builds preset 2: 6-axis articulated industrial robotic welding arm on bolted floor pedestal.
func fctrBuildRobotArm(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, rng *fctrRNG) {
	// 1. Bolted floor baseplate & heavy riser pedestal
	baseR := min(width, depth) * 0.28
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, 0.04, 0}, [3]float64{baseR * 2.1, 0.08, baseR * 2.1})
	// Anchor bolts at 4 corners
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := fctrXform(ox, oz, yaw, [3]float64{sx * baseR * 0.86, 0.08, sz * baseR * 0.86})
			p1 := fctrXform(ox, oz, yaw, [3]float64{sx * baseR * 0.86, 0.14, sz * baseR * 0.86})
			bs.brushedAluminum.AddCylinderBetween(p0, p1, 0.032, 0.032, 6, true, true)
		}
	}
	pedH := height * 0.20
	bs.machinerySteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{0, 0.08, 0}),
		fctrXform(ox, oz, yaw, [3]float64{0, pedH, 0}),
		baseR*0.85, baseR*0.72, 12, true, true,
	)
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{0, pedH, 0}),
		fctrXform(ox, oz, yaw, [3]float64{0, pedH + 0.12, 0}),
		baseR*0.78, baseR*0.78, 14, true, true,
	)

	// 2. Axis 1 rotating waist turret
	turretY0 := pedH + 0.12
	turretY1 := turretY0 + height*0.14
	bs.safetyAccent.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{0, turretY0, 0}),
		fctrXform(ox, oz, yaw, [3]float64{0, turretY1, 0}),
		baseR*0.64, baseR*0.56, 12, true, true,
	)
	// Rear counterweight housing & shoulder clevis
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, turretY1 + 0.10, -0.14}, [3]float64{0.46, 0.34, 0.56})
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, turretY1 + 0.08, -0.44}, [3]float64{0.38, 0.26, 0.14})

	// 3. Axis 2 shoulder joint & articulated lower boom
	shoulder := [3]float64{0, turretY1 + 0.16, 0.08}
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{-0.28, shoulder[1], shoulder[2]}),
		fctrXform(ox, oz, yaw, [3]float64{0.28, shoulder[1], shoulder[2]}),
		0.17, 0.17, 14, true, true,
	)
	bs.brushedAluminum.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{-0.31, shoulder[1], shoulder[2]}),
		fctrXform(ox, oz, yaw, [3]float64{0.31, shoulder[1], shoulder[2]}),
		0.09, 0.09, 12, true, true,
	)

	// Lower arm boom rising forward and upward
	armLean := 0.28 + rng.RangeF(-0.06, 0.06)
	lowerLen := height * 0.36
	elbow := [3]float64{
		0,
		shoulder[1] + lowerLen*math.Cos(armLean),
		shoulder[2] - lowerLen*math.Sin(armLean)*0.35,
	}
	// Dual side cheeks for lower boom
	for _, side := range []float64{-0.13, 0.13} {
		p0 := fctrXform(ox, oz, yaw, [3]float64{side, shoulder[1], shoulder[2]})
		p1 := fctrXform(ox, oz, yaw, [3]float64{side, elbow[1], elbow[2]})
		bs.safetyAccent.AddCylinderBetween(p0, p1, 0.095, 0.078, 10, true, true)
	}
	// Central hydraulic assist actuator
	hydBase := fctrXform(ox, oz, yaw, [3]float64{0, shoulder[1] - 0.10, shoulder[2] - 0.34})
	hydMid := fctrXform(ox, oz, yaw, [3]float64{0, 0.5*(shoulder[1]+elbow[1]) - 0.04, 0.5*(shoulder[2]+elbow[2]) - 0.16})
	hydTop := fctrXform(ox, oz, yaw, [3]float64{0, elbow[1] - 0.12, elbow[2] - 0.08})
	bs.darkSteel.AddCylinderBetween(hydBase, hydMid, 0.058, 0.058, 10, true, true)
	bs.brushedAluminum.AddCylinderBetween(hydMid, hydTop, 0.032, 0.032, 10, true, true)

	// 4. Axis 3 elbow joint & servo motor housing
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{-0.24, elbow[1], elbow[2]}),
		fctrXform(ox, oz, yaw, [3]float64{0.24, elbow[1], elbow[2]}),
		0.145, 0.145, 14, true, true,
	)
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, elbow[1] + 0.06, elbow[2] - 0.22}, [3]float64{0.28, 0.24, 0.34})

	// 5. Axis 4/5 forearm extending forward toward work zone
	foreLen := height * 0.33
	wrist := [3]float64{
		0,
		elbow[1] + foreLen*0.18,
		elbow[2] + foreLen*0.95,
	}
	bs.safetyAccent.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{0, elbow[1] + 0.04, elbow[2] + 0.04}),
		fctrXform(ox, oz, yaw, wrist),
		0.098, 0.072, 12, true, true,
	)
	// Wrist gimbal collar (Axis 5/6)
	bs.darkSteel.AddSphere(fctrXform(ox, oz, yaw, wrist), 0.095, 10, 8)
	toolTip := [3]float64{wrist[0], wrist[1] - 0.34, wrist[2] + 0.24}
	bs.brushedAluminum.AddCylinderBetween(
		fctrXform(ox, oz, yaw, wrist),
		fctrXform(ox, oz, yaw, toolTip),
		0.056, 0.042, 10, true, true,
	)

	// 6. Welding spark-head & dual articulated gripper jaws
	for _, side := range []float64{-0.065, 0.065} {
		jaw0 := fctrXform(ox, oz, yaw, [3]float64{side, toolTip[1] + 0.04, toolTip[2] - 0.02})
		jaw1 := fctrXform(ox, oz, yaw, [3]float64{side * 1.15, toolTip[1] - 0.14, toolTip[2] + 0.10})
		jaw2 := fctrXform(ox, oz, yaw, [3]float64{side * 0.55, toolTip[1] - 0.24, toolTip[2] + 0.16})
		bs.darkSteel.AddCylinderBetween(jaw0, jaw1, 0.024, 0.020, 6, true, true)
		bs.brushedAluminum.AddCylinderBetween(jaw1, jaw2, 0.018, 0.014, 6, true, true)
	}
	// Glowing welding torch nozzle & arc tip
	arcPos := fctrXform(ox, oz, yaw, [3]float64{0, toolTip[1] - 0.18, toolTip[2] + 0.12})
	bs.beaconGlow.AddSphere(arcPos, 0.045, 8, 6)

	// 7. Curved hydraulic & power dress-pack hoses arching over shoulder and elbow
	hosePts := [][3]float64{
		fctrXform(ox, oz, yaw, [3]float64{0.26, turretY0 + 0.08, -0.18}),
		fctrXform(ox, oz, yaw, [3]float64{0.34, shoulder[1] + 0.18, shoulder[2] - 0.26}),
		fctrXform(ox, oz, yaw, [3]float64{0.28, elbow[1] + 0.24, elbow[2] - 0.14}),
		fctrXform(ox, oz, yaw, [3]float64{0.18, elbow[1] + 0.20, elbow[2] + 0.36}),
		fctrXform(ox, oz, yaw, [3]float64{0.10, wrist[1] + 0.06, wrist[2] - 0.04}),
	}
	bs.rubberBelt.AddPolylineTube(hosePts, 0.028, 7)

	// 8. Companion floor servo control cabinet with SCADA readout & beacon
	cabX := -baseR * 1.45
	cabZ := -baseR * 0.72
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{cabX, 0.56, cabZ}, [3]float64{0.58, 1.12, 0.44})
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{cabX, 0.04, cabZ}, [3]float64{0.62, 0.08, 0.48})
	bs.scadaGlow.AddLocalBox(ox, oz, yaw, [3]float64{cabX, 0.84, cabZ + 0.228}, [3]float64{0.34, 0.22, 0.015})
	fctrAddBeacon(bs, fctrXform(ox, oz, yaw, [3]float64{cabX + 0.16, 1.12, cabZ}), 0.85)
}

// fctrBuildStampingPress builds preset 3: massive vertical hydraulic metal-stamping press with control pedestal.
func fctrBuildStampingPress(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, rng *fctrRNG) {
	pressW := width * 0.72
	pressD := depth * 0.78
	baseH := height * 0.24
	crownH := height * 0.22
	crownY0 := height*0.86 - crownH

	// 1. Massive cast-iron bolster bed on floor anchor pads
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, 0.06, 0}, [3]float64{pressW + 0.24, 0.12, pressD + 0.22})
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, baseH*0.5 + 0.06, 0}, [3]float64{pressW, baseH, pressD})
	// Lower die bolster table & precision die anvil
	tableY := baseH + 0.12
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, tableY + 0.08, 0}, [3]float64{pressW * 0.76, 0.16, pressD * 0.72})
	bs.brushedAluminum.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, tableY + 0.22, 0}, [3]float64{pressW * 0.54, 0.12, pressD * 0.54})
	// Sheet metal blank resting on die
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, tableY + 0.295, 0}, [3]float64{pressW * 0.42, 0.025, pressD * 0.38})

	// 2. Heavy twin side frame uprights and 4 precision cylindrical guide columns
	for _, side := range []float64{-1, 1} {
		ux := -0.22 + side*(pressW*0.42)
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{ux, 0.5 * (tableY + crownY0), 0}, [3]float64{0.34, crownY0 - tableY + 0.20, pressD * 0.80})
		// Precision chrome guide shafts
		for _, sz := range []float64{-pressD * 0.28, pressD * 0.28} {
			p0 := fctrXform(ox, oz, yaw, [3]float64{ux - side*0.24, tableY, sz})
			p1 := fctrXform(ox, oz, yaw, [3]float64{ux - side*0.24, crownY0, sz})
			bs.brushedAluminum.AddCylinderBetween(p0, p1, 0.068, 0.068, 12, true, true)
		}
	}

	// 3. Upper crown head & top hydraulic main cylinder
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, crownY0 + crownH*0.5, 0}, [3]float64{pressW + 0.16, crownH, pressD + 0.10})
	// Front & back hazard striping fascia on crown
	fctrAddHazardStripeBar(bs, ox, oz, yaw, -0.22, crownY0+crownH*0.16, pressD*0.5+0.06, pressW*0.92, 0.16, 0.03, 10)
	fctrAddHazardStripeBar(bs, ox, oz, yaw, -0.22, crownY0+crownH*0.16, -pressD*0.5-0.06, pressW*0.92, 0.16, 0.03, 10)

	// Top central hydraulic cylinder & twin auxiliary cylinders
	crownTop := crownY0 + crownH
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{-0.22, crownTop, 0}),
		fctrXform(ox, oz, yaw, [3]float64{-0.22, height, 0}),
		0.36, 0.34, 14, true, true,
	)
	for _, side := range []float64{-0.68, 0.68} {
		bs.safetyAccent.AddCylinderBetween(
			fctrXform(ox, oz, yaw, [3]float64{-0.22 + side, crownTop, 0}),
			fctrXform(ox, oz, yaw, [3]float64{-0.22 + side, height - 0.16, 0}),
			0.14, 0.14, 10, true, true,
		)
	}
	fctrAddBeacon(bs, fctrXform(ox, oz, yaw, [3]float64{-0.22 + pressW*0.42, crownTop, pressD * 0.34}), 1.0)

	// 4. Moving hydraulic ram platen, piston rod, and upper punch die
	ramGap := rng.RangeF(0.32, 0.56)
	ramY := tableY + 0.32 + ramGap
	ramH := 0.34
	// Main piston rod connecting crown to ram
	bs.brushedAluminum.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{-0.22, ramY + ramH, 0}),
		fctrXform(ox, oz, yaw, [3]float64{-0.22, crownY0, 0}),
		0.18, 0.18, 14, true, true,
	)
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, ramY + ramH*0.5, 0}, [3]float64{pressW * 0.72, ramH, pressD * 0.66})
	fctrAddHazardStripeBar(bs, ox, oz, yaw, -0.22, ramY+0.09, pressD*0.33+0.02, pressW*0.68, 0.12, 0.025, 8)
	// Upper die punch
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{-0.22, ramY - 0.07, 0}, [3]float64{pressW * 0.46, 0.14, pressD * 0.46})

	// 5. Side operator control pedestal with angled SCADA console & dual palm switches
	pedX := pressW*0.5 + 0.32
	pedZ := pressD * 0.28
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{pedX, 0.03, pedZ}, [3]float64{0.44, 0.06, 0.44})
	bs.machinerySteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{pedX, 0.06, pedZ}),
		fctrXform(ox, oz, yaw, [3]float64{pedX, 1.04, pedZ}),
		0.07, 0.07, 10, true, true,
	)
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{pedX, 1.18, pedZ}, [3]float64{0.52, 0.26, 0.40})
	bs.scadaGlow.AddLocalBox(ox, oz, yaw, [3]float64{pedX, 1.32, pedZ - 0.04}, [3]float64{0.34, 0.02, 0.20})
	// Dual palm start buttons & E-stop
	bs.safetyAccent.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{pedX - 0.16, 1.31, pedZ + 0.12}),
		fctrXform(ox, oz, yaw, [3]float64{pedX - 0.16, 1.35, pedZ + 0.12}),
		0.035, 0.035, 8, true, true,
	)
	bs.safetyAccent.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{pedX + 0.16, 1.31, pedZ + 0.12}),
		fctrXform(ox, oz, yaw, [3]float64{pedX + 0.16, 1.35, pedZ + 0.12}),
		0.035, 0.035, 8, true, true,
	)
	bs.beaconGlow.AddSphere(fctrXform(ox, oz, yaw, [3]float64{pedX, 1.35, pedZ + 0.12}), 0.032, 8, 6)
}

// fctrBuildPalletJack builds preset 4: stacked wooden shipping pallet loaded with banded cargo crates beside a hydraulic pallet jack.
func fctrBuildPalletJack(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, rng *fctrRNG) {
	// 1. Standard wooden shipping pallet on the left (-X)
	palX := -width * 0.22
	palW := 1.22
	palD := 1.04
	palH := 0.15
	// 3 longitudinal wooden stringers
	for _, sz := range []float64{-palD * 0.44, 0, palD * 0.44} {
		bs.palletWood.AddLocalBox(ox, oz, yaw, [3]float64{palX, palH * 0.5, sz}, [3]float64{palW, palH - 0.05, 0.09})
	}
	// Top and bottom deck slats
	for i := 0; i < 6; i++ {
		sx := palX - palW*0.44 + float64(i)*(palW*0.88/5.0)
		bs.palletWood.AddLocalBox(ox, oz, yaw, [3]float64{sx, palH - 0.015, 0}, [3]float64{0.13, 0.03, palD})
		if i == 0 || i == 2 || i == 5 {
			bs.palletWood.AddLocalBox(ox, oz, yaw, [3]float64{sx, 0.015, 0}, [3]float64{0.13, 0.03, palD})
		}
	}

	// 2. Stacked banded industrial cargo crates on the pallet
	yTier1 := palH
	h1 := height * 0.38
	fctrAddBandedCrate(bs, ox, oz, yaw, palX-0.27, yTier1, -0.22, 0.54, h1, 0.48, true)
	fctrAddBandedCrate(bs, ox, oz, yaw, palX+0.28, yTier1, -0.20, 0.52, h1, 0.50, false)
	fctrAddBandedCrate(bs, ox, oz, yaw, palX, yTier1, 0.26, 1.06, h1*0.92, 0.42, true)
	// Second tier crate slightly offset by seed
	h2 := height * 0.34
	offX := rng.RangeF(-0.08, 0.08)
	offZ := rng.RangeF(-0.06, 0.06)
	fctrAddBandedCrate(bs, ox, oz, yaw, palX+offX, yTier1+h1, offZ-0.06, 0.78, h2, 0.66, false)

	// 3. Hydraulic pallet jack positioned beside the pallet (+X)
	jackX := width * 0.26
	forkLen := 1.16
	forkY := 0.09
	for _, side := range []float64{-0.20, 0.20} {
		// Twin safety-painted steel forks
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{jackX + side, forkY, 0.14}, [3]float64{0.15, 0.06, forkLen})
		// Front load roller wheels resting flush at y = 0
		r0 := fctrXform(ox, oz, yaw, [3]float64{jackX + side - 0.06, 0.042, 0.14 + forkLen*0.42})
		r1 := fctrXform(ox, oz, yaw, [3]float64{jackX + side + 0.06, 0.042, 0.14 + forkLen*0.42})
		bs.rubberBelt.AddCylinderBetween(r0, r1, 0.042, 0.042, 10, true, true)
	}
	// Backrest carriage & hydraulic pump housing
	pumpZ := 0.14 - forkLen*0.5 - 0.10
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{jackX, 0.26, pumpZ + 0.06}, [3]float64{0.58, 0.38, 0.08})
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{jackX, 0.14, pumpZ - 0.06}),
		fctrXform(ox, oz, yaw, [3]float64{jackX, 0.48, pumpZ - 0.06}),
		0.085, 0.075, 10, true, true,
	)
	bs.brushedAluminum.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{jackX, 0.48, pumpZ - 0.06}),
		fctrXform(ox, oz, yaw, [3]float64{jackX, 0.62, pumpZ - 0.06}),
		0.036, 0.036, 8, true, true,
	)
	// Rear steerable dual wheels flush at y = 0
	for _, side := range []float64{-0.11, 0.11} {
		w0 := fctrXform(ox, oz, yaw, [3]float64{jackX + side - 0.03, 0.09, pumpZ - 0.06})
		w1 := fctrXform(ox, oz, yaw, [3]float64{jackX + side + 0.03, 0.09, pumpZ - 0.06})
		bs.rubberBelt.AddCylinderBetween(w0, w1, 0.09, 0.09, 12, true, true)
	}
	// Angled steering tiller shaft & looped ergonomic grip handle
	handleBase := [3]float64{jackX, 0.36, pumpZ - 0.10}
	handleTop := [3]float64{jackX, 1.24, pumpZ - 0.34}
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, handleBase),
		fctrXform(ox, oz, yaw, handleTop),
		0.026, 0.022, 8, true, true,
	)
	bs.rubberBelt.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{jackX - 0.16, handleTop[1] + 0.08, handleTop[2] - 0.02}),
		fctrXform(ox, oz, yaw, [3]float64{jackX + 0.16, handleTop[1] + 0.08, handleTop[2] - 0.02}),
		0.022, 0.022, 8, true, true,
	)
	for _, side := range []float64{-0.15, 0.15} {
		bs.darkSteel.AddCylinderBetween(
			fctrXform(ox, oz, yaw, handleTop),
			fctrXform(ox, oz, yaw, [3]float64{jackX + side, handleTop[1] + 0.08, handleTop[2] - 0.02}),
			0.018, 0.018, 6, true, true,
		)
	}
}

// fctrBuildOverheadGantry builds preset 5: tall yellow-painted steel bridge crane frame with I-beam trolley, hoist drum, and hanging hook block.
func fctrBuildOverheadGantry(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, rng *fctrRNG) {
	spanX := width * 0.90
	beamY := height - 0.52
	beamH := 0.56
	legSpreadZ := depth * 0.44

	// 1. Left & right A-frame portal end-trucks with wheeled bogies flush at y = 0
	for _, sideX := range []float64{-1, 1} {
		ex := sideX * (spanX * 0.5)
		// End-truck sill beam
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{ex, 0.28, 0}, [3]float64{0.38, 0.24, depth * 0.96})
		// Four heavy rail wheels per end-truck resting at y = 0
		for _, wz := range []float64{-depth * 0.40, depth * 0.40} {
			w0 := fctrXform(ox, oz, yaw, [3]float64{ex - 0.12, 0.16, wz})
			w1 := fctrXform(ox, oz, yaw, [3]float64{ex + 0.12, 0.16, wz})
			bs.brushedAluminum.AddCylinderBetween(w0, w1, 0.16, 0.16, 12, true, true)
		}
		// Splayed A-frame steel legs rising to bridge saddle
		for _, sideZ := range []float64{-1, 1} {
			p0 := fctrXform(ox, oz, yaw, [3]float64{ex, 0.36, sideZ * legSpreadZ})
			p1 := fctrXform(ox, oz, yaw, [3]float64{ex, beamY - 0.10, sideZ * 0.24})
			bs.safetyAccent.AddCylinderBetween(p0, p1, 0.13, 0.11, 8, true, true)
		}
		// Horizontal mid-brace & top saddle gusset
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{ex, beamY * 0.48, 0}, [3]float64{0.16, 0.16, depth * 0.54})
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{ex, beamY - 0.14, 0}, [3]float64{0.44, 0.32, 0.92})
		// Corner knee braces under the bridge girder
		kb0 := fctrXform(ox, oz, yaw, [3]float64{ex, beamY - 1.15, 0})
		kb1 := fctrXform(ox, oz, yaw, [3]float64{ex - sideX*1.05, beamY - 0.24, 0})
		bs.darkSteel.AddCylinderBetween(kb0, kb1, 0.085, 0.085, 8, true, true)
	}

	// 2. Twin parallel bridge I-beam girders with web stiffeners
	for _, gz := range []float64{-0.30, 0.30} {
		// Top & bottom flanges
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, beamY + beamH*0.5 - 0.04, gz}, [3]float64{width, 0.08, 0.28})
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, beamY - beamH*0.5 + 0.04, gz}, [3]float64{width, 0.08, 0.28})
		// Web
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, beamY, gz}, [3]float64{width * 0.98, beamH - 0.16, 0.10})
		// Top trolley rail
		bs.brushedAluminum.AddLocalBox(ox, oz, yaw, [3]float64{0, beamY + beamH*0.5 + 0.03, gz}, [3]float64{width * 0.96, 0.06, 0.07})
	}
	// Transverse web stiffeners & bridge cross-ties
	for i := -4; i <= 4; i++ {
		sx := float64(i) * (spanX * 0.11)
		bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{sx, beamY, 0}, [3]float64{0.07, beamH * 0.78, 0.56})
	}
	fctrAddBeacon(bs, fctrXform(ox, oz, yaw, [3]float64{spanX * 0.46, beamY + beamH*0.5 + 0.06, 0.30}), 1.1)

	// 3. Rolling hoist trolley & grooved cable drum
	trolleyX := rng.RangeF(-spanX*0.22, spanX*0.22)
	trolleyY := beamY + beamH*0.5 + 0.22
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{trolleyX, trolleyY, 0}, [3]float64{1.15, 0.28, 0.88})
	// Trolley wheels
	for _, wx := range []float64{-0.42, 0.42} {
		for _, wz := range []float64{-0.30, 0.30} {
			p0 := fctrXform(ox, oz, yaw, [3]float64{trolleyX + wx, beamY + beamH*0.5 + 0.11, wz - 0.05})
			p1 := fctrXform(ox, oz, yaw, [3]float64{trolleyX + wx, beamY + beamH*0.5 + 0.11, wz + 0.05})
			bs.darkSteel.AddCylinderBetween(p0, p1, 0.09, 0.09, 10, true, true)
		}
	}
	// Hoist drum & drive motor
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{trolleyX - 0.34, trolleyY + 0.14, 0}),
		fctrXform(ox, oz, yaw, [3]float64{trolleyX + 0.22, trolleyY + 0.14, 0}),
		0.20, 0.20, 14, true, true,
	)
	bs.brushedAluminum.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{trolleyX - 0.28, trolleyY + 0.14, 0}),
		fctrXform(ox, oz, yaw, [3]float64{trolleyX + 0.16, trolleyY + 0.14, 0}),
		0.215, 0.215, 14, false, false,
	)
	bs.safetyAccent.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{trolleyX + 0.24, trolleyY + 0.14, 0}),
		fctrXform(ox, oz, yaw, [3]float64{trolleyX + 0.56, trolleyY + 0.14, 0}),
		0.14, 0.14, 12, true, true,
	)

	// 4. Hanging steel hoist cables, sheave block with hazard stripes, and forged crane hook
	hookY := height * 0.42
	for _, cx := range []float64{-0.10, 0.10} {
		bs.brushedAluminum.AddCylinderBetween(
			fctrXform(ox, oz, yaw, [3]float64{trolleyX + cx, trolleyY, 0}),
			fctrXform(ox, oz, yaw, [3]float64{trolleyX + cx, hookY + 0.24, 0}),
			0.018, 0.018, 8, true, true,
		)
	}
	// Sheave hook block
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{trolleyX, hookY + 0.08, 0}, [3]float64{0.36, 0.34, 0.24})
	fctrAddHazardStripeBar(bs, ox, oz, yaw, trolleyX, hookY+0.08, 0.13, 0.34, 0.12, 0.02, 5)
	fctrAddHazardStripeBar(bs, ox, oz, yaw, trolleyX, hookY+0.08, -0.13, 0.34, 0.12, 0.02, 5)
	// Forged crane hook (shank + partial torus arc)
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{trolleyX, hookY - 0.09, 0}),
		fctrXform(ox, oz, yaw, [3]float64{trolleyX, hookY - 0.22, 0}),
		0.042, 0.038, 10, true, true,
	)
	hookCenter := fctrXform(ox, oz, yaw, [3]float64{trolleyX + 0.04, hookY - 0.34, 0})
	bs.darkSteel.AddTorusArc(hookCenter, 0.13, 0.036, -0.25*math.Pi, 1.25*math.Pi, 12, 8, math.Pi*0.5, yaw, 0)
}

// fctrBuildSafetyBarrier builds preset 6: modular yellow-and-black steel warehouse floor guardrail with stanchion posts and warning sign.
func fctrBuildSafetyBarrier(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, _ *fctrRNG) {
	railH := height * 0.78
	postCount := 3
	if width > 4.5 {
		postCount = 4
	}

	// 1. Bolted steel stanchion posts
	for i := 0; i < postCount; i++ {
		t := float64(i) / float64(postCount-1)
		px := -width*0.46 + t*(width*0.92)
		// Heavy floor anchor plate flush at y = 0
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{px, 0.02, 0}, [3]float64{0.22, 0.04, 0.22})
		for _, sx := range []float64{-0.075, 0.075} {
			for _, sz := range []float64{-0.075, 0.075} {
				bs.brushedAluminum.AddLocalBox(ox, oz, yaw, [3]float64{px + sx, 0.05, sz}, [3]float64{0.025, 0.02, 0.025})
			}
		}
		// Square safety stanchion post & black cap
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{px, railH*0.5 + 0.02, 0}, [3]float64{0.10, railH, 0.10})
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{px, railH + 0.04, 0}, [3]float64{0.115, 0.04, 0.115})
	}

	// 2. Dual horizontal corrugated steel guardrails with alternating hazard stripes
	fctrAddHazardStripeBar(bs, ox, oz, yaw, 0, railH*0.84, 0.06, width*0.96, 0.15, 0.05, 10)
	fctrAddHazardStripeBar(bs, ox, oz, yaw, 0, railH*0.44, 0.06, width*0.96, 0.15, 0.05, 10)
	// Rear structural backing rail & floor toe kickplate
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{0, railH * 0.84, 0.02}, [3]float64{width * 0.94, 0.12, 0.04})
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{0, railH * 0.44, 0.02}, [3]float64{width * 0.94, 0.12, 0.04})
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, 0.09, 0.04}, [3]float64{width * 0.94, 0.14, 0.035})

	// 3. Elevated warning sign placard on center stanchion
	signH := height - railH
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, railH + signH*0.5, 0}, [3]float64{0.05, signH, 0.05})
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, height - 0.18, 0.04}, [3]float64{0.58, 0.34, 0.03})
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, height - 0.18, 0.06}, [3]float64{0.50, 0.26, 0.015})
	bs.beaconGlow.AddLocalBox(ox, oz, yaw, [3]float64{0, height - 0.18, 0.072}, [3]float64{0.26, 0.08, 0.012})
}

// fctrBuildControlBooth builds preset 7: elevated glazed factory foreman cabin on steel stilts with ladder, SCADA desk, and roof beacon.
func fctrBuildControlBooth(bs *fctrBuilderSet, ox, oz, yaw, width, depth, height float64, _ *fctrRNG) {
	deckY := height * 0.40
	cabinH := height * 0.50
	cabinW := width * 0.78
	cabinD := depth * 0.72
	stiltX := cabinW * 0.45
	stiltZ := cabinD * 0.44

	// 1. Four braced steel stilt columns on floor anchor plates flush at y = 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*stiltX, sz*stiltZ
			bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{cx, 0.03, cz}, [3]float64{0.30, 0.06, 0.30})
			bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{cx, deckY * 0.5, cz}, [3]float64{0.16, deckY, 0.16})
		}
	}
	// Cross X-bracing on back and sides
	for _, sx := range []float64{-1, 1} {
		p0 := fctrXform(ox, oz, yaw, [3]float64{sx * stiltX, 0.18, -stiltZ})
		p1 := fctrXform(ox, oz, yaw, [3]float64{sx * stiltX, deckY - 0.12, stiltZ})
		bs.darkSteel.AddCylinderBetween(p0, p1, 0.035, 0.035, 6, true, true)
		p2 := fctrXform(ox, oz, yaw, [3]float64{sx * stiltX, 0.18, stiltZ})
		p3 := fctrXform(ox, oz, yaw, [3]float64{sx * stiltX, deckY - 0.12, -stiltZ})
		bs.darkSteel.AddCylinderBetween(p2, p3, 0.035, 0.035, 6, true, true)
	}

	// 2. Steel platform deck & cantilevered front landing with safety handrails
	deckW := width * 0.94
	deckD := depth * 0.94
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, deckY, 0.12}, [3]float64{deckW, 0.14, deckD})
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, deckY, deckD*0.5 + 0.13}, [3]float64{deckW, 0.10, 0.03})

	// Perimeter safety railings on the front walkway (leaving a ladder entry gap on right)
	railTop := deckY + 1.02
	railZ := deckD*0.5 + 0.06
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{-deckW * 0.14, railTop, railZ}, [3]float64{deckW * 0.68, 0.045, 0.045})
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{-deckW * 0.14, deckY + 0.54, railZ}, [3]float64{deckW * 0.68, 0.035, 0.035})
	for _, rx := range []float64{-deckW * 0.48, -deckW * 0.14, deckW * 0.20} {
		bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{rx, deckY + 0.52, railZ}, [3]float64{0.045, 1.02, 0.045})
	}

	// 3. Vertical steel access ladder descending flush to y = 0
	ladX := deckW * 0.34
	ladZ := railZ + 0.08
	for _, side := range []float64{-0.22, 0.22} {
		bs.brushedAluminum.AddLocalBox(ox, oz, yaw, [3]float64{ladX + side, (deckY + 0.65) * 0.5, ladZ}, [3]float64{0.04, deckY + 0.65, 0.04})
	}
	rungs := 8
	for i := 0; i < rungs; i++ {
		ry := 0.24 + float64(i)*((deckY-0.18)/float64(rungs-1))
		p0 := fctrXform(ox, oz, yaw, [3]float64{ladX - 0.22, ry, ladZ})
		p1 := fctrXform(ox, oz, yaw, [3]float64{ladX + 0.22, ry, ladZ})
		bs.brushedAluminum.AddCylinderBetween(p0, p1, 0.018, 0.018, 8, true, true)
	}

	// 4. Glazed foreman cabin body
	cabZ := -0.22
	kickH := cabinH * 0.38
	glassH := cabinH * 0.50
	wallY := deckY + 0.07
	// Lower solid steel kickwall & safety accent trim stripe
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{0, wallY + kickH*0.5, cabZ}, [3]float64{cabinW, kickH, cabinD})
	bs.safetyAccent.AddLocalBox(ox, oz, yaw, [3]float64{0, wallY + kickH - 0.06, cabZ + cabinD*0.5 + 0.015}, [3]float64{cabinW + 0.04, 0.10, 0.02})
	// Corner structural mullions
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.darkSteel.AddLocalBox(ox, oz, yaw,
				[3]float64{sx * (cabinW*0.5 - 0.05), wallY + kickH + glassH*0.5, cabZ + sz*(cabinD*0.5-0.05)},
				[3]float64{0.10, glassH, 0.10},
			)
		}
	}
	// Glazed observation windows on front, sides, and back
	winY := wallY + kickH + glassH*0.5
	bs.boothGlass.AddLocalBox(ox, oz, yaw, [3]float64{0, winY, cabZ + cabinD*0.5 - 0.03}, [3]float64{cabinW - 0.20, glassH - 0.06, 0.04})
	bs.boothGlass.AddLocalBox(ox, oz, yaw, [3]float64{0, winY, cabZ - cabinD*0.5 + 0.03}, [3]float64{cabinW - 0.20, glassH - 0.06, 0.04})
	for _, side := range []float64{-1, 1} {
		bs.boothGlass.AddLocalBox(ox, oz, yaw, [3]float64{side * (cabinW*0.5 - 0.03), winY, cabZ}, [3]float64{0.04, glassH - 0.06, cabinD - 0.20})
	}
	// Overhanging roof slab & HVAC unit
	roofY := wallY + kickH + glassH + 0.09
	bs.machinerySteel.AddLocalBox(ox, oz, yaw, [3]float64{0, roofY, cabZ + 0.08}, [3]float64{cabinW + 0.44, 0.18, cabinD + 0.56})
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{-cabinW * 0.22, roofY + 0.22, cabZ - 0.12}, [3]float64{0.78, 0.28, 0.62})

	// 5. Interior glowing SCADA monitor desk
	deskY := wallY + kickH - 0.08
	bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{0, deskY, cabZ + cabinD*0.26}, [3]float64{cabinW * 0.72, 0.10, 0.56})
	for _, mx := range []float64{-0.62, 0, 0.62} {
		bs.darkSteel.AddLocalBox(ox, oz, yaw, [3]float64{mx, deskY + 0.30, cabZ + cabinD*0.34}, [3]float64{0.52, 0.34, 0.05})
		bs.scadaGlow.AddLocalBox(ox, oz, yaw, [3]float64{mx, deskY + 0.30, cabZ + cabinD*0.372}, [3]float64{0.46, 0.28, 0.015})
		bs.scadaGlow.AddLocalBox(ox, oz, yaw, [3]float64{mx, deskY + 0.30, cabZ + cabinD*0.308}, [3]float64{0.46, 0.28, 0.015})
	}

	// 6. Roof warning beacon on mast
	mastTop := roofY + 0.34
	bs.darkSteel.AddCylinderBetween(
		fctrXform(ox, oz, yaw, [3]float64{cabinW * 0.32, roofY + 0.09, cabZ + cabinD*0.28}),
		fctrXform(ox, oz, yaw, [3]float64{cabinW * 0.32, mastTop, cabZ + cabinD*0.28}),
		0.032, 0.028, 8, true, true,
	)
	fctrAddBeacon(bs, fctrXform(ox, oz, yaw, [3]float64{cabinW * 0.32, mastTop, cabZ + cabinD*0.28}), 1.15)
}

// fctrBuildAssemblyLine builds preset 8: complete curated factory floor vignette combining conveyor belt,
// twin robot arms, stamping press, safety barrier, pallet cargo, and overhead workcell light bridge.
func fctrBuildAssemblyLine(bs *fctrBuilderSet, width, depth, height float64, rng *fctrRNG) {
	// 1. Industrial factory floor slab with safety yellow workcell lane markings
	slabH := 0.10
	bs.darkSteel.AddBox([3]float64{0, slabH * 0.5, 0}, [3]float64{width, slabH, depth}, 0, 0, 0)
	// Safety yellow perimeter floor stripes
	bs.safetyAccent.AddBox([3]float64{0, slabH + 0.006, depth * 0.44}, [3]float64{width * 0.92, 0.012, 0.14}, 0, 0, 0)
	bs.safetyAccent.AddBox([3]float64{0, slabH + 0.006, -depth * 0.44}, [3]float64{width * 0.92, 0.012, 0.14}, 0, 0, 0)

	// 2. Central modular conveyor belt running along X
	fctrBuildConveyorBelt(bs, 0.40, -0.40, 0, 6.20, 1.80, 1.55, rng)

	// 3. Heavy hydraulic stamping press at the feed end (-X)
	fctrBuildStampingPress(bs, -4.40, -0.40, math.Pi*0.5, 3.20, 2.50, 4.30, rng)

	// 4. Twin 6-axis robotic welding arms flanking the conveyor
	fctrBuildRobotArm(bs, -0.80, -2.55, 0.12, 2.10, 2.20, 3.05, rng)
	fctrBuildRobotArm(bs, 1.75, 1.75, math.Pi-0.18, 2.10, 2.20, 3.05, rng)

	// 5. Modular warehouse safety barriers framing the front walkway (+Z)
	fctrBuildSafetyBarrier(bs, -3.40, 3.65, 0, 3.40, 0.60, 1.40, rng)
	fctrBuildSafetyBarrier(bs, 0.40, 3.65, 0, 3.40, 0.60, 1.40, rng)

	// 6. Stacked wooden shipping pallet & hydraulic pallet jack in the shipping bay (+X)
	fctrBuildPalletJack(bs, 4.95, 1.65, -0.22, 2.50, 2.10, 1.80, rng)

	// 7. Overhead steel workcell light bridge & status beacons
	bridgeY := height - 0.36
	for _, bx := range []float64{-2.20, 3.20} {
		for _, bz := range []float64{-3.85, 3.05} {
			bs.machinerySteel.AddBox([3]float64{bx, bridgeY * 0.5, bz}, [3]float64{0.22, bridgeY, 0.22}, 0, 0, 0)
			bs.darkSteel.AddBox([3]float64{bx, slabH + 0.04, bz}, [3]float64{0.38, 0.08, 0.38}, 0, 0, 0)
		}
		// Transverse steel overhead truss beam
		bs.safetyAccent.AddBox([3]float64{bx, bridgeY, -0.40}, [3]float64{0.24, 0.30, 7.10}, 0, 0, 0)
		// Suspended industrial high-bay work lights
		for _, lz := range []float64{-2.00, 1.20} {
			bs.darkSteel.AddBox([3]float64{bx, bridgeY - 0.22, lz}, [3]float64{0.42, 0.10, 0.90}, 0, 0, 0)
			bs.scadaGlow.AddBox([3]float64{bx, bridgeY - 0.28, lz}, [3]float64{0.34, 0.03, 0.80}, 0, 0, 0)
		}
		fctrAddBeacon(bs, [3]float64{bx, bridgeY + 0.15, 3.05}, 1.0)
	}
	// Longitudinal tie rails connecting the two bridge portals
	for _, bz := range []float64{-3.85, 3.05} {
		bs.machinerySteel.AddBox([3]float64{0.50, bridgeY, bz}, [3]float64{5.60, 0.20, 0.18}, 0, 0, 0)
	}
}

// BuildFactory generates a procedural assembly-line factory, conveyor, or industrial robotics prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildFactory(opts FactoryOptions) (*scenemodel.Built, FactoryReport, error) {
	norm, err := fctrResolveOptions(opts)
	if err != nil {
		return nil, FactoryReport{}, err
	}

	rng := fctrNewRNG(norm.seed)
	var bs fctrBuilderSet

	switch norm.preset {
	case FactoryTypeConveyorBelt:
		fctrBuildConveyorBelt(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypeRobotArm:
		fctrBuildRobotArm(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypeStampingPress:
		fctrBuildStampingPress(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypePalletJack:
		fctrBuildPalletJack(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypeOverheadGantry:
		fctrBuildOverheadGantry(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypeSafetyBarrier:
		fctrBuildSafetyBarrier(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypeControlBooth:
		fctrBuildControlBooth(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FactoryTypeAssemblyLine:
		fctrBuildAssemblyLine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := fctrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range fctrAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type fctrSlot struct {
		name      string
		builder   *fctrMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []fctrSlot{
		{
			name:      "machinery_steel",
			builder:   &bs.machinerySteel,
			color:     pal.machinerySteel,
			roughness: pal.steelRough,
			metallic:  0.72,
		},
		{
			name:      "safety_accent",
			builder:   &bs.safetyAccent,
			color:     pal.safetyAccent,
			roughness: pal.accentRough,
			metallic:  0.18,
		},
		{
			name:      "dark_steel",
			builder:   &bs.darkSteel,
			color:     pal.darkSteel,
			roughness: 0.46,
			metallic:  0.78,
		},
		{
			name:      "rubber_belt",
			builder:   &bs.rubberBelt,
			color:     pal.rubberBelt,
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.brushedAluminum,
			color:     pal.brushedAluminum,
			roughness: 0.24,
			metallic:  0.92,
		},
		{
			name:      "pallet_wood",
			builder:   &bs.palletWood,
			color:     pal.palletWood,
			roughness: 0.82,
			metallic:  0.0,
		},
		{
			name:      "booth_glass",
			builder:   &bs.boothGlass,
			color:     pal.boothGlass,
			roughness: 0.12,
			metallic:  0.15,
		},
		{
			name:      "scada_glow",
			builder:   &bs.scadaGlow,
			color:     pal.scadaBase,
			roughness: 0.14,
			metallic:  0.04,
			emissive:  pal.scadaEmit,
		},
		{
			name:      "beacon_glow",
			builder:   &bs.beaconGlow,
			color:     pal.beaconBase,
			roughness: 0.12,
			metallic:  0.02,
			emissive:  pal.beaconEmit,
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
			return nil, FactoryReport{}, fmt.Errorf("scene: factory %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, FactoryReport{}, fmt.Errorf("scene: factory %q produced no geometry", norm.preset)
	}

	nodeName := "factory_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, FactoryReport{}, err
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

	report := FactoryReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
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

// BuildFactorySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated industrial
// factory GLB asset under overhead high-bay lighting and rim accents with hero framing.
func BuildFactorySceneDoc(glbRelPath string, report FactoryReport) *sceneformat.SceneDoc {
	_, pal, err := fctrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = fctrResolveStyle(DefaultFactoryStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.60)

	az := 0.52
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.90, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := fctrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.74)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "factory_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    fctrRoundF32(camX),
			Y:    fctrRoundF32(camY),
			PosZ: fctrRoundF32(camZ),
			RotX: fctrRoundF32(camPitch),
			RotY: fctrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "highbay_key",
			Name: "High-Bay Overhead Key Light",
			X:    fctrRoundF32(cx - dist*0.52),
			Y:    fctrRoundF32(cy + dist*1.12),
			PosZ: fctrRoundF32(cz + dist*0.56),
			RotX: -0.78,
			RotY: -0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "workcell_rim",
			Name: "Workcell Rim Light",
			X:    fctrRoundF32(cx + dist*0.82),
			Y:    fctrRoundF32(cy + dist*0.48),
			PosZ: fctrRoundF32(cz - dist*0.72),
			RotX: -0.32,
			RotY: 2.36,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "beacon_accent",
			Name: "Beacon & Welding Accent Light",
			X:    fctrRoundF32(cx + spanX*0.16),
			Y:    fctrRoundF32(max(1.25, spanY*0.64)),
			PosZ: fctrRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     fctrRoundF32(max(7.0, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Factory " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Industrial Factory - " + report.Type,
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
				HeightFalloff: 0.20,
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

// BuildFactorySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated industrial factory asset.
func BuildFactorySceneYAML(glbRelPath string, report FactoryReport) ([]byte, error) {
	doc := BuildFactorySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate factory scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode factory scene: %w", err)
	}
	return raw, nil
}

func fctrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(fctrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func fctrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
