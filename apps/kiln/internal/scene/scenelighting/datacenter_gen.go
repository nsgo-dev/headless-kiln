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

// Supported procedural high-tech server farm, quantum core, and cyber-vault prop presets for BuildDatacenter.
const (
	DatacenterTypeServerAisle    = "server-aisle"
	DatacenterTypeQuantumCore    = "quantum-core"
	DatacenterTypeCoolingChiller = "cooling-chiller"
	DatacenterTypeCableBridge    = "cable-bridge"
	DatacenterTypeBiometricGate  = "biometric-gate"
	DatacenterTypeHoloTerminal   = "holo-terminal"
	DatacenterTypeBatteryBank    = "battery-bank"
	DatacenterTypeDatacenterHall = "datacenter-hall"
)

// Supported material and lighting styles for BuildDatacenter.
const (
	DatacenterStyleCyberCyan       = "cyber-cyan"
	DatacenterStyleEnterpriseDark  = "enterprise-dark"
	DatacenterStyleCleanroomSilver = "cleanroom-silver"
	DatacenterStyleBreachCrimson   = "breach-crimson"
)

// Defaults for procedural datacenter and cyber-vault asset generation.
const (
	DefaultDatacenterType  = DatacenterTypeServerAisle
	DefaultDatacenterStyle = DatacenterStyleCyberCyan
	DefaultDatacenterSeed  = int64(1)
)

// DatacenterTypes returns all 8 supported datacenter prop presets in canonical order.
func DatacenterTypes() []string {
	return []string{
		DatacenterTypeServerAisle,
		DatacenterTypeQuantumCore,
		DatacenterTypeCoolingChiller,
		DatacenterTypeCableBridge,
		DatacenterTypeBiometricGate,
		DatacenterTypeHoloTerminal,
		DatacenterTypeBatteryBank,
		DatacenterTypeDatacenterHall,
	}
}

// DatacenterStyles returns all 4 supported datacenter styles in canonical order.
func DatacenterStyles() []string {
	return []string{
		DatacenterStyleCyberCyan,
		DatacenterStyleEnterpriseDark,
		DatacenterStyleCleanroomSilver,
		DatacenterStyleBreachCrimson,
	}
}

// DatacenterOptions configures procedural server farm, quantum core, and cyber-vault
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type DatacenterOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DatacenterReport summarizes a generated procedural datacenter or cyber-vault asset.
type DatacenterReport struct {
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

type dtctDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func dtctDefaultDims(preset string) (dtctDefaults, bool) {
	switch preset {
	case DatacenterTypeServerAisle:
		return dtctDefaults{Width: 3.4, Depth: 2.2, Height: 2.65}, true
	case DatacenterTypeQuantumCore:
		return dtctDefaults{Width: 2.8, Depth: 2.8, Height: 3.8}, true
	case DatacenterTypeCoolingChiller:
		return dtctDefaults{Width: 3.2, Depth: 1.6, Height: 2.4}, true
	case DatacenterTypeCableBridge:
		return dtctDefaults{Width: 5.2, Depth: 1.4, Height: 3.2}, true
	case DatacenterTypeBiometricGate:
		return dtctDefaults{Width: 2.6, Depth: 1.8, Height: 2.75}, true
	case DatacenterTypeHoloTerminal:
		return dtctDefaults{Width: 2.0, Depth: 1.5, Height: 2.25}, true
	case DatacenterTypeBatteryBank:
		return dtctDefaults{Width: 2.4, Depth: 1.2, Height: 2.25}, true
	case DatacenterTypeDatacenterHall:
		return dtctDefaults{Width: 12.0, Depth: 10.0, Height: 4.2}, true
	default:
		return dtctDefaults{}, false
	}
}

type dtctStyleSpec struct {
	rackSteelRGB   [3]float32
	rackSteelRough float32
	rackSteelMetal float32
	aluminumRGB    [3]float32
	cryoBrassRGB   [3]float32
	copperRGB      [3]float32
	floorTileRGB   [3]float32
	cableJacketRGB [3]float32
	accentPanelRGB [3]float32
	glassRGB       [3]float32
	ledPrimaryRGB  [3]float32
	ledPrimaryGain float32
	ledSecondRGB   [3]float32
	ledSecondGain  float32
	ledAlertRGB    [3]float32
	ledAlertGain   float32
	holoRGB        [3]float32
	holoGain       float32
	skyZenith      string
	skyHorizon     string
	skyGround      string
	fogColor       string
	keyHex         string
	fillHex        string
	ambientHex     string
	keyIntensity   float32
	fillInt        float32
	ambientInt     float32
	iblInt         float32
	fogDensity     float32
}

func dtctResolveStyle(name string) (string, dtctStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultDatacenterStyle
	}
	switch s {
	case DatacenterStyleCyberCyan:
		return s, dtctStyleSpec{
			rackSteelRGB:   [3]float32{0.10, 0.12, 0.15},
			rackSteelRough: 0.46,
			rackSteelMetal: 0.74,
			aluminumRGB:    [3]float32{0.64, 0.70, 0.76},
			cryoBrassRGB:   [3]float32{0.88, 0.70, 0.28},
			copperRGB:      [3]float32{0.78, 0.42, 0.24},
			floorTileRGB:   [3]float32{0.20, 0.23, 0.27},
			cableJacketRGB: [3]float32{0.14, 0.28, 0.42},
			accentPanelRGB: [3]float32{0.12, 0.56, 0.68},
			glassRGB:       [3]float32{0.14, 0.48, 0.62},
			ledPrimaryRGB:  [3]float32{0.14, 0.92, 1.00},
			ledPrimaryGain: 4.2,
			ledSecondRGB:   [3]float32{0.16, 0.96, 0.54},
			ledSecondGain:  3.6,
			ledAlertRGB:    [3]float32{1.00, 0.58, 0.14},
			ledAlertGain:   3.4,
			holoRGB:        [3]float32{0.22, 0.86, 1.00},
			holoGain:       4.8,
			skyZenith:      "#050a14",
			skyHorizon:     "#0f2238",
			skyGround:      "#080e18",
			fogColor:       "#0c1b2e",
			keyHex:         "#d4eeff",
			fillHex:        "#22a8d8",
			ambientHex:     "#243a52",
			keyIntensity:   1.90,
			fillInt:        0.95,
			ambientInt:     0.32,
			iblInt:         0.44,
			fogDensity:     0.0038,
		}, nil
	case DatacenterStyleEnterpriseDark:
		return s, dtctStyleSpec{
			rackSteelRGB:   [3]float32{0.08, 0.09, 0.11},
			rackSteelRough: 0.52,
			rackSteelMetal: 0.68,
			aluminumRGB:    [3]float32{0.52, 0.56, 0.60},
			cryoBrassRGB:   [3]float32{0.82, 0.64, 0.26},
			copperRGB:      [3]float32{0.72, 0.38, 0.22},
			floorTileRGB:   [3]float32{0.16, 0.17, 0.19},
			cableJacketRGB: [3]float32{0.16, 0.20, 0.26},
			accentPanelRGB: [3]float32{0.24, 0.38, 0.56},
			glassRGB:       [3]float32{0.10, 0.16, 0.24},
			ledPrimaryRGB:  [3]float32{0.28, 0.68, 1.00},
			ledPrimaryGain: 3.4,
			ledSecondRGB:   [3]float32{0.24, 0.88, 0.44},
			ledSecondGain:  3.0,
			ledAlertRGB:    [3]float32{0.96, 0.72, 0.18},
			ledAlertGain:   3.0,
			holoRGB:        [3]float32{0.34, 0.74, 1.00},
			holoGain:       3.8,
			skyZenith:      "#06080d",
			skyHorizon:     "#161c28",
			skyGround:      "#0a0c10",
			fogColor:       "#111620",
			keyHex:         "#e6eef8",
			fillHex:        "#5678a8",
			ambientHex:     "#2a3240",
			keyIntensity:   1.75,
			fillInt:        0.80,
			ambientInt:     0.28,
			iblInt:         0.38,
			fogDensity:     0.0032,
		}, nil
	case DatacenterStyleCleanroomSilver:
		return s, dtctStyleSpec{
			rackSteelRGB:   [3]float32{0.72, 0.75, 0.78},
			rackSteelRough: 0.32,
			rackSteelMetal: 0.76,
			aluminumRGB:    [3]float32{0.86, 0.88, 0.90},
			cryoBrassRGB:   [3]float32{0.92, 0.76, 0.34},
			copperRGB:      [3]float32{0.82, 0.48, 0.28},
			floorTileRGB:   [3]float32{0.82, 0.84, 0.86},
			cableJacketRGB: [3]float32{0.26, 0.46, 0.68},
			accentPanelRGB: [3]float32{0.18, 0.50, 0.80},
			glassRGB:       [3]float32{0.34, 0.56, 0.68},
			ledPrimaryRGB:  [3]float32{0.36, 0.86, 1.00},
			ledPrimaryGain: 3.2,
			ledSecondRGB:   [3]float32{0.20, 0.92, 0.68},
			ledSecondGain:  2.8,
			ledAlertRGB:    [3]float32{0.98, 0.68, 0.16},
			ledAlertGain:   2.8,
			holoRGB:        [3]float32{0.42, 0.88, 1.00},
			holoGain:       3.6,
			skyZenith:      "#263448",
			skyHorizon:     "#768ca2",
			skyGround:      "#36404a",
			fogColor:       "#64788c",
			keyHex:         "#ffffff",
			fillHex:        "#b4d6f4",
			ambientHex:     "#728496",
			keyIntensity:   2.40,
			fillInt:        0.95,
			ambientInt:     0.48,
			iblInt:         0.60,
			fogDensity:     0.0018,
		}, nil
	case DatacenterStyleBreachCrimson:
		return s, dtctStyleSpec{
			rackSteelRGB:   [3]float32{0.11, 0.08, 0.09},
			rackSteelRough: 0.48,
			rackSteelMetal: 0.72,
			aluminumRGB:    [3]float32{0.48, 0.46, 0.48},
			cryoBrassRGB:   [3]float32{0.84, 0.58, 0.22},
			copperRGB:      [3]float32{0.76, 0.34, 0.20},
			floorTileRGB:   [3]float32{0.16, 0.13, 0.14},
			cableJacketRGB: [3]float32{0.38, 0.12, 0.14},
			accentPanelRGB: [3]float32{0.74, 0.14, 0.16},
			glassRGB:       [3]float32{0.38, 0.10, 0.14},
			ledPrimaryRGB:  [3]float32{1.00, 0.14, 0.22},
			ledPrimaryGain: 4.8,
			ledSecondRGB:   [3]float32{1.00, 0.48, 0.12},
			ledSecondGain:  4.0,
			ledAlertRGB:    [3]float32{1.00, 0.08, 0.12},
			ledAlertGain:   5.2,
			holoRGB:        [3]float32{1.00, 0.22, 0.28},
			holoGain:       5.0,
			skyZenith:      "#120408",
			skyHorizon:     "#341018",
			skyGround:      "#140608",
			fogColor:       "#260c12",
			keyHex:         "#ffd4d8",
			fillHex:        "#d82838",
			ambientHex:     "#4c1c22",
			keyIntensity:   1.70,
			fillInt:        1.05,
			ambientInt:     0.30,
			iblInt:         0.36,
			fogDensity:     0.0046,
		}, nil
	default:
		return "", dtctStyleSpec{}, fmt.Errorf("scene: unsupported datacenter style %q (want one of: %s)", name, strings.Join(DatacenterStyles(), ", "))
	}
}

type dtctResolvedOpts struct {
	preset  string
	style   string
	palette dtctStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims dtctDefaults
	seed    int64
}

func dtctIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func dtctResolveOptions(opts DatacenterOptions) (dtctResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultDatacenterType
	}
	defs, ok := dtctDefaultDims(preset)
	if !ok {
		return dtctResolvedOpts{}, fmt.Errorf("scene: unsupported datacenter type %q (want one of: %s)", opts.Type, strings.Join(DatacenterTypes(), ", "))
	}

	styleName, pal, err := dtctResolveStyle(opts.Style)
	if err != nil {
		return dtctResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !dtctIsPosFinite(w) {
		return dtctResolvedOpts{}, fmt.Errorf("scene: datacenter width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !dtctIsPosFinite(d) {
		return dtctResolvedOpts{}, fmt.Errorf("scene: datacenter depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !dtctIsPosFinite(h) {
		return dtctResolvedOpts{}, fmt.Errorf("scene: datacenter height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultDatacenterSeed
	}

	return dtctResolvedOpts{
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

// dtctRNG is a deterministic xorshift64* PRNG for datacenter prop generation.
type dtctRNG struct {
	state uint64
}

func dtctNewRNG(seed int64) *dtctRNG {
	s := uint64(seed) ^ 0x4441544143454e54
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &dtctRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *dtctRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *dtctRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *dtctRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// dtctMeshBuilder accumulates geometry for one PBR material slot.
type dtctMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type dtctBuilderSet struct {
	rackSteel   dtctMeshBuilder
	aluminum    dtctMeshBuilder
	cryoBrass   dtctMeshBuilder
	copper      dtctMeshBuilder
	floorTile   dtctMeshBuilder
	cableJacket dtctMeshBuilder
	accentPanel dtctMeshBuilder
	glass       dtctMeshBuilder
	ledPrimary  dtctMeshBuilder
	ledSecond   dtctMeshBuilder
	ledAlert    dtctMeshBuilder
	holo        dtctMeshBuilder
}

func (bs *dtctBuilderSet) AllBuilders() []*dtctMeshBuilder {
	return []*dtctMeshBuilder{
		&bs.rackSteel,
		&bs.aluminum,
		&bs.cryoBrass,
		&bs.copper,
		&bs.floorTile,
		&bs.cableJacket,
		&bs.accentPanel,
		&bs.glass,
		&bs.ledPrimary,
		&bs.ledSecond,
		&bs.ledAlert,
		&bs.holo,
	}
}

func dtctClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func dtctVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func dtctVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dtctVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func dtctVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func dtctVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dtctVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func dtctVecNorm(a [3]float64) [3]float64 {
	l := dtctVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func dtctToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func dtctRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func dtctPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *dtctMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := dtctVecSub(c, a)
	ac := dtctVecSub(d, a)
	cr := dtctVecCross(ab, ac)
	if dtctVecLen(cr) < 1e-12 {
		return
	}
	n := dtctVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := dtctToVec3(n)
	b.Pos = append(b.Pos, dtctToVec3(a), dtctToVec3(c), dtctToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		dtctPlanarUV(a, n, uvScale),
		dtctPlanarUV(c, n, uvScale),
		dtctPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *dtctMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := dtctVecSub(c, a)
	ad := dtctVecSub(e, a)
	cr := dtctVecCross(ab, ad)
	if dtctVecLen(cr) < 1e-12 {
		cr = dtctVecCross(dtctVecSub(d, c), dtctVecSub(e, c))
		if dtctVecLen(cr) < 1e-12 {
			return
		}
	}
	n := dtctVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := dtctToVec3(n)
	b.Pos = append(b.Pos, dtctToVec3(a), dtctToVec3(c), dtctToVec3(d), dtctToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		dtctPlanarUV(a, n, uvScale),
		dtctPlanarUV(c, n, uvScale),
		dtctPlanarUV(d, n, uvScale),
		dtctPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *dtctMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *dtctMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return dtctVecAdd(center, dtctRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *dtctMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := dtctVecSub(c, a)
	length := dtctVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := dtctVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dtctVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := dtctVecNorm(dtctVecCross(fwd, up))
	orthoUp := dtctVecNorm(dtctVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return dtctVecAdd(base, dtctVecAdd(dtctVecScale(right, sx), dtctVecScale(orthoUp, sy)))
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

func (b *dtctMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := dtctVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := dtctVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, dtctToVec3(p00), dtctToVec3(p01), dtctToVec3(p11), dtctToVec3(p10))
			b.Nrm = append(b.Nrm, dtctToVec3(n0), dtctToVec3(n0), dtctToVec3(n1), dtctToVec3(n1))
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

func (b *dtctMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := dtctVecSub(c, a)
	length := dtctVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := dtctVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dtctVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := dtctVecNorm(dtctVecCross(ref, axis))
	vAxis := dtctVecNorm(dtctVecCross(axis, uAxis))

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
		return dtctVecAdd(base, dtctVecAdd(dtctVecScale(uAxis, r*ca), dtctVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := dtctVecAdd(dtctVecScale(uAxis, ca*nr), dtctVecScale(vAxis, sa*nr))
		return dtctVecNorm(dtctVecAdd(radial, dtctVecScale(axis, na)))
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
			b.Pos = append(b.Pos, dtctToVec3(p00), dtctToVec3(p10), dtctToVec3(p11), dtctToVec3(p01))
			b.Nrm = append(b.Nrm, dtctToVec3(n0), dtctToVec3(n1), dtctToVec3(n1), dtctToVec3(n0))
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

func (b *dtctMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return dtctVecNorm([3]float64{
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
				b.Pos = append(b.Pos, dtctToVec3(p00), dtctToVec3(p01), dtctToVec3(p11), dtctToVec3(p10))
				b.Nrm = append(b.Nrm,
					dtctToVec3(nrm(phi0, th0)),
					dtctToVec3(nrm(phi0, th1)),
					dtctToVec3(nrm(phi1, th1)),
					dtctToVec3(nrm(phi1, th0)),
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

func (b *dtctMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := dtctVecAdd(center, dtctRotEuler(lp, rx, ry, rz))
		n := dtctVecNorm(dtctRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, dtctToVec3(p00), dtctToVec3(p01), dtctToVec3(p11), dtctToVec3(p10))
			b.Nrm = append(b.Nrm, dtctToVec3(n00), dtctToVec3(n01), dtctToVec3(n11), dtctToVec3(n10))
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

func (b *dtctMeshBuilder) addOctahedron(center [3]float64, rx, ry, rz, rotX, rotY, rotZ float64) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return dtctVecAdd(center, dtctRotEuler([3]float64{lx, ly, lz}, rotX, rotY, rotZ))
	}
	top := pt(0, ry, 0)
	bot := pt(0, -ry, 0)
	px := pt(rx, 0, 0)
	nx := pt(-rx, 0, 0)
	pz := pt(0, 0, rz)
	nz := pt(0, 0, -rz)

	b.AddTri(top, pz, px, 1.0)
	b.AddTri(top, px, nz, 1.0)
	b.AddTri(top, nz, nx, 1.0)
	b.AddTri(top, nx, pz, 1.0)
	b.AddTri(bot, px, pz, 1.0)
	b.AddTri(bot, nz, px, 1.0)
	b.AddTri(bot, nx, nz, 1.0)
	b.AddTri(bot, pz, nx, 1.0)
}

func (b *dtctMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := dtctVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = dtctToVec3(n)
		}
	}
}

func (b *dtctMeshBuilder) InternalAppendFrom(src *dtctMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := dtctVecAdd(offset, dtctRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := dtctVecNorm(dtctRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, dtctToVec3(pr))
		b.Nrm = append(b.Nrm, dtctToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func dtctAppendSet(dst, src *dtctBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func dtctSetBoundsY(bs *dtctBuilderSet) (float64, float64) {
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

// BuildDatacenter generates a deterministic procedural high-tech server farm,
// quantum core, or cyber-vault prop asset aligned flush to y = 0 with clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
func BuildDatacenter(opts DatacenterOptions) (*scenemodel.Built, DatacenterReport, error) {
	norm, err := dtctResolveOptions(opts)
	if err != nil {
		return nil, DatacenterReport{}, err
	}

	rng := dtctNewRNG(norm.seed)
	var bs dtctBuilderSet

	switch norm.preset {
	case DatacenterTypeServerAisle:
		dtctBuildServerAisle(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeQuantumCore:
		dtctBuildQuantumCore(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeCoolingChiller:
		dtctBuildCoolingChiller(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeCableBridge:
		dtctBuildCableBridge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeBiometricGate:
		dtctBuildBiometricGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeHoloTerminal:
		dtctBuildHoloTerminal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeBatteryBank:
		dtctBuildBatteryBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DatacenterTypeDatacenterHall:
		dtctBuildDatacenterHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := dtctSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type dtctSlot struct {
		name         string
		builder      *dtctMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []dtctSlot{
		{
			name:      "rack_steel",
			builder:   &bs.rackSteel,
			color:     math3d.Vec4{X: pal.rackSteelRGB[0], Y: pal.rackSteelRGB[1], Z: pal.rackSteelRGB[2], W: 1.0},
			roughness: pal.rackSteelRough,
			metallic:  pal.rackSteelMetal,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.90,
		},
		{
			name:      "cryo_brass",
			builder:   &bs.cryoBrass,
			color:     math3d.Vec4{X: pal.cryoBrassRGB[0], Y: pal.cryoBrassRGB[1], Z: pal.cryoBrassRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.94,
		},
		{
			name:      "coolant_copper",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: 0.28,
			metallic:  0.92,
		},
		{
			name:      "raised_floor",
			builder:   &bs.floorTile,
			color:     math3d.Vec4{X: pal.floorTileRGB[0], Y: pal.floorTileRGB[1], Z: pal.floorTileRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.10,
		},
		{
			name:      "cable_jacket",
			builder:   &bs.cableJacket,
			color:     math3d.Vec4{X: pal.cableJacketRGB[0], Y: pal.cableJacketRGB[1], Z: pal.cableJacketRGB[2], W: 1.0},
			roughness: 0.58,
			metallic:  0.04,
		},
		{
			name:      "accent_panel",
			builder:   &bs.accentPanel,
			color:     math3d.Vec4{X: pal.accentPanelRGB[0], Y: pal.accentPanelRGB[1], Z: pal.accentPanelRGB[2], W: 1.0},
			roughness: 0.38,
			metallic:  0.18,
		},
		{
			name:         "containment_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.06,
			metallic:     0.12,
			transmission: 0.72,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "led_primary",
			builder:   &bs.ledPrimary,
			color:     math3d.Vec4{X: pal.ledPrimaryRGB[0], Y: pal.ledPrimaryRGB[1], Z: pal.ledPrimaryRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledPrimaryRGB[0] * pal.ledPrimaryGain,
				Y: pal.ledPrimaryRGB[1] * pal.ledPrimaryGain,
				Z: pal.ledPrimaryRGB[2] * pal.ledPrimaryGain,
			},
		},
		{
			name:      "led_secondary",
			builder:   &bs.ledSecond,
			color:     math3d.Vec4{X: pal.ledSecondRGB[0], Y: pal.ledSecondRGB[1], Z: pal.ledSecondRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledSecondRGB[0] * pal.ledSecondGain,
				Y: pal.ledSecondRGB[1] * pal.ledSecondGain,
				Z: pal.ledSecondRGB[2] * pal.ledSecondGain,
			},
		},
		{
			name:      "led_alert",
			builder:   &bs.ledAlert,
			color:     math3d.Vec4{X: pal.ledAlertRGB[0], Y: pal.ledAlertRGB[1], Z: pal.ledAlertRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledAlertRGB[0] * pal.ledAlertGain,
				Y: pal.ledAlertRGB[1] * pal.ledAlertGain,
				Z: pal.ledAlertRGB[2] * pal.ledAlertGain,
			},
		},
		{
			name:        "holo_emissive",
			builder:     &bs.holo,
			color:       math3d.Vec4{X: pal.holoRGB[0], Y: pal.holoRGB[1], Z: pal.holoRGB[2], W: 0.78},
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
			return nil, DatacenterReport{}, fmt.Errorf("scene: datacenter %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, DatacenterReport{}, fmt.Errorf("scene: datacenter %q produced no geometry", norm.preset)
	}

	nodeName := "datacenter_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DatacenterReport{}, err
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

	report := DatacenterReport{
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
// 1. server-aisle: row of 3 matte-black 42U perforated server racks with
//    glowing cyan/green blade LED strips, overhead fiber tray, raised vented floor
// -----------------------------------------------------------------------------

func dtctBuildServerAisle(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14

	// Raised vented datacenter floor plinth with tile seams and cold-aisle airflow grates.
	bs.floorTile.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.aluminum.AddBox(-hw, floorH-0.02, hd-0.04, hw, floorH+0.005, hd+0.01)
	bs.aluminum.AddBox(-hw, floorH-0.02, -hd-0.01, hw, floorH+0.005, -hd+0.04)

	// Tile grid seam strips and recessed perforated floor vent grates in front aisle.
	tilesX := 5
	for i := range tilesX {
		tx0 := -hw + (w/float64(tilesX))*float64(i)
		tx1 := tx0 + w/float64(tilesX)
		bs.rackSteel.AddBox(tx0-0.008, floorH, -hd+0.02, tx0+0.008, floorH+0.008, hd-0.02)
		// Perforated vent louver slats in front cold aisle zone.
		ventZ0 := hd * 0.24
		ventZ1 := hd * 0.80
		bs.aluminum.AddBox(tx0+0.06, floorH, ventZ0, tx1-0.06, floorH+0.012, ventZ0+0.03)
		bs.aluminum.AddBox(tx0+0.06, floorH, ventZ1-0.03, tx1-0.06, floorH+0.012, ventZ1)
		for s := range 5 {
			sz := ventZ0 + 0.06 + float64(s)*(ventZ1-ventZ0-0.12)/4.0
			bs.rackSteel.AddBox(tx0+0.08, floorH+0.004, sz-0.012, tx1-0.08, floorH+0.014, sz+0.012)
		}
	}
	// Recessed glowing floor aisle guide strip.
	bs.ledPrimary.AddBox(-hw+0.10, floorH+0.004, hd-0.14, hw-0.10, floorH+0.014, hd-0.10)

	// Row of 3 matte-black 42U server racks positioned toward rear of plinth.
	rackCount := 3
	rackW := 0.88
	rackD := 1.06
	rackGap := 0.08
	rackH := h - floorH - 0.34
	rackZ0 := -hd + 0.18
	rackZ1 := rackZ0 + rackD
	totalRackW := float64(rackCount)*rackW + float64(rackCount-1)*rackGap
	startX := -totalRackW * 0.5

	for r := range rackCount {
		rx0 := startX + float64(r)*(rackW+rackGap)
		rx1 := rx0 + rackW
		rcx := 0.5 * (rx0 + rx1)

		// Outer matte-black 42U cabinet shell, corner posts, top & base plinths.
		bs.rackSteel.AddBox(rx0, floorH, rackZ0, rx1, floorH+0.08, rackZ1)
		bs.rackSteel.AddBox(rx0, floorH+rackH-0.07, rackZ0, rx1, floorH+rackH, rackZ1)
		// Side panels and rear perforated housing.
		bs.rackSteel.AddBox(rx0, floorH+0.08, rackZ0, rx0+0.045, floorH+rackH-0.07, rackZ1)
		bs.rackSteel.AddBox(rx1-0.045, floorH+0.08, rackZ0, rx1, floorH+rackH-0.07, rackZ1)
		bs.rackSteel.AddBox(rx0+0.045, floorH+0.08, rackZ0, rx1-0.045, floorH+rackH-0.07, rackZ0+0.06)

		// Brushed aluminum vertical front bezel rails & handle trim.
		bs.aluminum.AddBox(rx0+0.01, floorH+0.04, rackZ1-0.03, rx0+0.055, floorH+rackH-0.04, rackZ1+0.015)
		bs.aluminum.AddBox(rx1-0.055, floorH+0.04, rackZ1-0.03, rx1-0.01, floorH+rackH-0.04, rackZ1+0.015)
		// Accent top rack identifier header bar.
		bs.accentPanel.AddBox(rx0+0.06, floorH+rackH-0.06, rackZ1-0.02, rx1-0.06, floorH+rackH-0.015, rackZ1+0.018)
		bs.ledPrimary.AddBox(rx0+0.14, floorH+rackH-0.045, rackZ1+0.014, rx1-0.14, floorH+rackH-0.028, rackZ1+0.024)

		// Stacked 42U server blade chassis units with perforated louvers and glowing LED strips.
		bladeCount := 11
		innerY0 := floorH + 0.11
		innerY1 := floorH + rackH - 0.11
		slotH := (innerY1 - innerY0) / float64(bladeCount)

		for u := range bladeCount {
			by0 := innerY0 + float64(u)*slotH + 0.012
			by1 := innerY0 + float64(u+1)*slotH - 0.012
			bmy := 0.5 * (by0 + by1)

			// Blade chassis body recessed behind front rails.
			bs.rackSteel.AddBox(rx0+0.055, by0, rackZ0+0.08, rx1-0.055, by1, rackZ1-0.025)
			// Perforated mesh front faceplate louvers (3 horizontal vent ribs).
			for lv := range 3 {
				ly := by0 + 0.018 + float64(lv)*(by1-by0-0.036)/2.0
				bs.aluminum.AddBox(rx0+0.08, ly-0.006, rackZ1-0.028, rx1-0.18, ly+0.006, rackZ1-0.004)
			}
			// Right-side blade handle tab.
			bs.aluminum.AddBox(rx1-0.14, by0+0.015, rackZ1-0.025, rx1-0.07, by1-0.015, rackZ1+0.005)

			// Seed-varied glowing blade LED activity strips (cyan primary, emerald secondary, occasional alert).
			ledRoll := rng.Unit()
			stripLen := rng.RangeF(0.16, 0.34)
			if ledRoll < 0.52 {
				bs.ledPrimary.AddBox(rx0+0.09, bmy-0.009, rackZ1-0.006, rx0+0.09+stripLen, bmy+0.009, rackZ1+0.012)
				bs.ledSecond.AddBox(rx1-0.165, bmy-0.008, rackZ1-0.006, rx1-0.142, bmy+0.008, rackZ1+0.014)
			} else if ledRoll < 0.88 {
				bs.ledSecond.AddBox(rx0+0.09, bmy-0.009, rackZ1-0.006, rx0+0.09+stripLen, bmy+0.009, rackZ1+0.012)
				bs.ledPrimary.AddBox(rx1-0.165, bmy-0.008, rackZ1-0.006, rx1-0.142, bmy+0.008, rackZ1+0.014)
			} else {
				bs.ledAlert.AddBox(rx0+0.09, bmy-0.009, rackZ1-0.006, rx0+0.09+stripLen*0.65, bmy+0.009, rackZ1+0.012)
				bs.ledPrimary.AddBox(rx1-0.165, bmy-0.008, rackZ1-0.006, rx1-0.142, bmy+0.008, rackZ1+0.014)
			}
		}

		// Top fiber entry gland and riser stanchions supporting overhead fiber tray.
		topY := floorH + rackH
		bs.aluminum.AddBox(rcx-0.12, topY, rackZ0+0.28, rcx+0.12, topY+0.06, rackZ0+0.52)
		for _, sx := range []float64{rx0 + 0.10, rx1 - 0.10} {
			bs.aluminum.AddBox(sx-0.025, topY, rackZ0+0.18, sx+0.025, h-0.10, rackZ0+0.24)
			bs.aluminum.AddBox(sx-0.025, topY, rackZ0+0.62, sx+0.025, h-0.10, rackZ0+0.68)
		}
		// Fiber drop bundle descending from overhead tray into rack top gland.
		bs.cableJacket.AddCylinder(rcx-0.04, topY+0.04, rackZ0+0.40, 0.028, 0.028, h-0.12-(topY+0.04), 8, true, true)
		bs.copper.AddCylinder(rcx+0.04, topY+0.04, rackZ0+0.40, 0.022, 0.022, h-0.12-(topY+0.04), 8, true, true)
	}

	// Overhead perforated steel ladder fiber tray spanning all 3 racks.
	trayY := h - 0.12
	trayZ0 := rackZ0 + 0.16
	trayZ1 := rackZ0 + 0.70
	bs.aluminum.AddBox(-hw+0.08, trayY, trayZ0, hw-0.08, trayY+0.08, trayZ0+0.04)
	bs.aluminum.AddBox(-hw+0.08, trayY, trayZ1-0.04, hw-0.08, trayY+0.08, trayZ1)
	rungs := 14
	for i := range rungs {
		rx := -hw + 0.14 + (w-0.28)*float64(i)/float64(rungs-1)
		bs.rackSteel.AddBox(rx-0.018, trayY+0.01, trayZ0+0.04, rx+0.018, trayY+0.032, trayZ1-0.04)
	}
	// Bundled fiber conduits running along the overhead tray.
	bs.cableJacket.AddCylinderBetween([3]float64{-hw + 0.08, trayY + 0.06, trayZ0 + 0.14}, [3]float64{hw - 0.08, trayY + 0.06, trayZ0 + 0.14}, 0.032, 0.032, 8, true, true)
	bs.accentPanel.AddCylinderBetween([3]float64{-hw + 0.08, trayY + 0.06, trayZ0 + 0.27}, [3]float64{hw - 0.08, trayY + 0.06, trayZ0 + 0.27}, 0.028, 0.028, 8, true, true)
	bs.copper.AddCylinderBetween([3]float64{-hw + 0.08, trayY + 0.06, trayZ0 + 0.40}, [3]float64{hw - 0.08, trayY + 0.06, trayZ0 + 0.40}, 0.025, 0.025, 8, true, true)
}

// -----------------------------------------------------------------------------
// 2. quantum-core: suspended gilded-brass-and-cryo-steel dilution refrigerator
//    chandelier encased in a cylindrical glass containment column with glowing
//    blue qubit core
// -----------------------------------------------------------------------------

func dtctBuildQuantumCore(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	baseR := min(w, d) * 0.47
	pedH := 0.34

	// Cryo-isolation stepped cylindrical floor pedestal with glowing containment ring.
	bs.floorTile.AddCylinder(0, 0, 0, baseR, baseR*0.97, 0.14, 20, true, true)
	bs.rackSteel.AddCylinder(0, 0.14, 0, baseR*0.86, baseR*0.82, pedH-0.14, 20, true, true)
	bs.aluminum.AddTorus([3]float64{0, 0.145, 0}, baseR*0.91, 0.026, 24, 6, 0, 0, 0)
	bs.ledPrimary.AddTorus([3]float64{0, pedH + 0.008, 0}, baseR*0.79, 0.018, 24, 6, 0, 0, 0)

	// 4 shock-isolation floor feet around pedestal perimeter.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		fx, fz := math.Cos(ang)*baseR*0.88, math.Sin(ang)*baseR*0.88
		bs.aluminum.AddCylinder(fx, 0, fz, 0.10, 0.08, 0.22, 10, true, true)
		bs.accentPanel.AddCylinder(fx, 0.22, fz, 0.06, 0.06, 0.04, 10, true, true)
	}

	// Upper cryo-head vacuum canopy suspended on 4 brushed aluminum containment columns.
	colR := baseR * 0.72
	glassR := baseR * 0.65
	canopyY := h - 0.56
	bs.aluminum.AddCylinder(0, pedH, 0, glassR+0.05, glassR+0.05, 0.08, 24, true, true)
	bs.aluminum.AddCylinder(0, canopyY, 0, glassR+0.07, glassR+0.07, 0.12, 24, true, true)
	bs.rackSteel.AddCylinder(0, canopyY+0.12, 0, glassR*0.92, glassR*0.82, 0.26, 20, true, true)
	bs.cryoBrass.AddCylinder(0, canopyY+0.38, 0, glassR*0.52, glassR*0.46, 0.18, 16, true, true)
	bs.ledPrimary.AddTorus([3]float64{0, canopyY + 0.06, 0}, glassR+0.08, 0.016, 24, 6, 0, 0, 0)

	// 4 vertical structural mullions framing the cylindrical containment glass.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		mx, mz := math.Cos(ang)*colR, math.Sin(ang)*colR
		bs.aluminum.AddCylinder(mx, pedH, mz, 0.048, 0.048, canopyY-pedH+0.10, 10, true, true)
		// Mid-height reinforcement collar clamps.
		bs.rackSteel.AddCylinder(mx, pedH+(canopyY-pedH)*0.5-0.04, mz, 0.068, 0.068, 0.08, 10, true, true)
		// Top pulse-tube cryocooler cylinders and copper helium feed lines.
		px, pz := math.Cos(ang+0.35)*glassR*0.58, math.Sin(ang+0.35)*glassR*0.58
		bs.aluminum.AddCylinder(px, canopyY+0.12, pz, 0.07, 0.065, 0.36, 10, true, true)
		bs.copper.AddCylinderBetween([3]float64{px, canopyY + 0.44, pz}, [3]float64{0, canopyY + 0.48, 0}, 0.022, 0.022, 8, true, true)
	}

	// Cylindrical translucent containment glass column.
	bs.glass.AddCylinder(0, pedH+0.08, 0, glassR, glassR, canopyY-(pedH+0.08), 28, false, false)

	// Suspended multi-stage gilded-brass dilution refrigerator chandelier inside glass column.
	stages := []struct {
		yFrac float64
		rFrac float64
		thick float64
	}{
		{0.92, 0.54, 0.055}, // 50K stage
		{0.78, 0.48, 0.050}, // 4K stage
		{0.64, 0.42, 0.045}, // Still stage
		{0.50, 0.36, 0.042}, // Cold plate
		{0.37, 0.30, 0.045}, // Mixing chamber plate
	}
	stageYs := make([]float64, len(stages))
	stageRs := make([]float64, len(stages))
	interiorH := canopyY - pedH
	for i, st := range stages {
		sy := pedH + interiorH*st.yFrac
		sr := glassR * st.rFrac
		stageYs[i] = sy
		stageRs[i] = sr
		bs.cryoBrass.AddCylinder(0, sy, 0, sr, sr, st.thick, 24, true, true)
		bs.aluminum.AddTorus([3]float64{0, sy + st.thick*0.5, 0}, sr*1.02, 0.012, 20, 6, 0, 0, 0)
	}

	// Cryo-steel suspension rods descending from top flange through all thermal stages.
	rodCount := 6
	phaseOffset := rng.RangeF(0, math.Pi/3.0)
	for i := range rodCount {
		ang := phaseOffset + 2.0*math.Pi*float64(i)/float64(rodCount)
		// Upper rod from canopy to 50K plate.
		r0 := stageRs[0] * 0.80
		bs.aluminum.AddCylinderBetween(
			[3]float64{math.Cos(ang) * r0, canopyY, math.Sin(ang) * r0},
			[3]float64{math.Cos(ang) * r0, stageYs[0] + 0.04, math.Sin(ang) * r0},
			0.016, 0.016, 8, true, true,
		)
		// Stepped inter-stage support rods & braided coaxial microwave feedlines.
		for s := range len(stages) - 1 {
			rA := stageRs[s] * 0.78
			rB := stageRs[s+1] * 0.78
			pA := [3]float64{math.Cos(ang) * rA, stageYs[s], math.Sin(ang) * rA}
			pB := [3]float64{math.Cos(ang) * rB, stageYs[s+1] + 0.04, math.Sin(ang) * rB}
			bs.aluminum.AddCylinderBetween(pA, pB, 0.013, 0.013, 6, true, true)

			// Spiraling copper/brass coaxial attenuator lines offset by angular twist.
			angCoax0 := ang + 0.28
			angCoax1 := ang + 0.56
			cA := [3]float64{math.Cos(angCoax0) * stageRs[s] * 0.62, stageYs[s], math.Sin(angCoax0) * stageRs[s] * 0.62}
			cB := [3]float64{math.Cos(angCoax1) * stageRs[s+1] * 0.62, stageYs[s+1] + 0.04, math.Sin(angCoax1) * stageRs[s+1] * 0.62}
			bs.copper.AddCylinderBetween(cA, cB, 0.010, 0.010, 6, true, true)
		}
	}

	// Central mixing-chamber column and glowing blue qubit core suspended beneath the lowest plate.
	mixY := stageYs[len(stages)-1]
	coreY := pedH + interiorH*0.21
	bs.cryoBrass.AddCylinder(0, coreY+0.20, 0, 0.11, 0.14, mixY-(coreY+0.20), 16, true, true)
	bs.cryoBrass.AddTorus([3]float64{0, coreY, 0}, 0.24, 0.018, 22, 6, 0.45, phaseOffset, 0.25)
	bs.cryoBrass.AddTorus([3]float64{0, coreY, 0}, 0.24, 0.018, 22, 6, -0.45, -phaseOffset, 0.65)
	bs.holo.addOctahedron([3]float64{0, coreY, 0}, 0.17, 0.22, 0.17, 0, phaseOffset, 0)
	bs.ledPrimary.AddSphere([3]float64{0, coreY, 0}, 0.10, 0.10, 0.10, 8, 12)

	// Floor-mounted diagnostic telemetry beacon & cryo-collector cup directly under core.
	bs.aluminum.AddCylinder(0, pedH+0.08, 0, 0.26, 0.18, 0.14, 16, true, true)
	bs.ledSecond.AddTorus([3]float64{0, pedH + 0.22, 0}, 0.17, 0.014, 18, 6, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// 3. cooling-chiller: industrial liquid-cooling CRAC manifold unit with
//    insulated copper/chrome coolant pipes, pressure gauges, louvered exhaust fans
// -----------------------------------------------------------------------------

func dtctBuildCoolingChiller(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	skidH := 0.14

	// Heavy vibration-isolated industrial skid base.
	bs.floorTile.AddBox(-hw, 0, -hd, hw, skidH, hd)
	bs.rackSteel.AddBox(-hw+0.06, skidH, -hd+0.06, hw-0.06, skidH+0.08, hd-0.06)

	// Main CRAC chiller cabinet occupying rear/center of skid.
	cabY0 := skidH + 0.08
	cabY1 := h - 0.34
	cabZ0 := -hd + 0.10
	cabZ1 := hd * 0.32
	cabX0 := -hw + 0.12
	cabX1 := hw - 0.62
	bs.rackSteel.AddBox(cabX0, cabY0, cabZ0, cabX1, cabY1, cabZ1)

	// Brushed aluminum service access doors with recessed handles & vertical trim.
	doorCount := 3
	doorW := (cabX1 - cabX0 - 0.16) / float64(doorCount)
	for i := range doorCount {
		dx0 := cabX0 + 0.08 + float64(i)*doorW + 0.02
		dx1 := cabX0 + 0.08 + float64(i+1)*doorW - 0.02
		bs.aluminum.AddBox(dx0, cabY0+0.12, cabZ1-0.02, dx1, cabY1-0.12, cabZ1+0.03)
		// Door latch handle.
		bs.rackSteel.AddBox(dx1-0.08, cabY0+0.55, cabZ1+0.03, dx1-0.04, cabY0+0.78, cabZ1+0.065)
		// Louvered intake grille slats at bottom of each door.
		for lv := range 5 {
			ly := cabY0 + 0.18 + float64(lv)*0.055
			bs.rackSteel.AddBox(dx0+0.06, ly, cabZ1+0.02, dx1-0.10, ly+0.022, cabZ1+0.048)
		}
	}

	// Top louvered exhaust fan housings (3 circular exhaust shrouds with angled blades).
	fanY := cabY1
	for i := range 3 {
		fx := cabX0 + (cabX1-cabX0)*(float64(i)+0.5)/3.0
		fz := 0.5 * (cabZ0 + cabZ1)
		fanR := min(0.32, (cabX1-cabX0)/7.2)
		bs.rackSteel.AddCylinder(fx, fanY, fz, fanR+0.04, fanR+0.02, 0.28, 16, true, true)
		bs.aluminum.AddTorus([3]float64{fx, fanY + 0.28, fz}, fanR+0.01, 0.022, 18, 6, 0, 0, 0)
		// Fan hub and 5 angled blades.
		bs.aluminum.AddCylinder(fx, fanY+0.10, fz, 0.06, 0.05, 0.16, 10, true, true)
		bladePhase := rng.RangeF(0, math.Pi*2.0)
		for b := range 5 {
			ba := bladePhase + 2.0*math.Pi*float64(b)/5.0
			bx := fx + math.Cos(ba)*fanR*0.52
			bz := fz + math.Sin(ba)*fanR*0.52
			bs.accentPanel.AddOrientedBox([3]float64{bx, fanY + 0.18, bz}, [3]float64{fanR * 0.72, 0.018, 0.08}, 0.34, ba, 0)
		}
	}

	// Right-side twin vertical insulated accumulator / heat-exchanger cylinders.
	tankX := hw - 0.34
	for _, tz := range []float64{-0.26, 0.24} {
		bs.aluminum.AddCylinder(tankX, cabY0, tz, 0.20, 0.20, cabY1-cabY0-0.10, 16, true, true)
		bs.cryoBrass.AddCylinder(tankX, cabY1-0.10, tz, 0.18, 0.10, 0.14, 16, true, true)
		bs.rackSteel.AddTorus([3]float64{tankX, cabY0 + 0.40, tz}, 0.21, 0.022, 16, 6, 0, 0, 0)
		bs.rackSteel.AddTorus([3]float64{tankX, cabY1 - 0.45, tz}, 0.21, 0.022, 16, 6, 0, 0, 0)
	}

	// Front liquid-cooling manifold assembly: copper supply & chrome/aluminum return headers.
	manZ := cabZ1 + 0.22
	supplyY := cabY0 + 0.48
	returnY := cabY0 + 1.18
	bs.copper.AddCylinderBetween([3]float64{cabX0 + 0.08, supplyY, manZ}, [3]float64{tankX, supplyY, manZ}, 0.062, 0.062, 12, true, true)
	bs.aluminum.AddCylinderBetween([3]float64{cabX0 + 0.08, returnY, manZ}, [3]float64{tankX, returnY, manZ}, 0.062, 0.062, 12, true, true)
	// Connect headers back into accumulator tanks.
	bs.copper.AddCylinderBetween([3]float64{tankX, supplyY, manZ}, [3]float64{tankX, supplyY, 0.24}, 0.055, 0.055, 10, true, true)
	bs.aluminum.AddCylinderBetween([3]float64{tankX, returnY, manZ}, [3]float64{tankX, returnY, -0.26}, 0.055, 0.055, 10, true, true)

	// Vertical riser branches, flanged collars, handwheel valves, and pressure gauges.
	for i := range 3 {
		px := cabX0 + 0.36 + float64(i)*0.72
		bs.copper.AddCylinderBetween([3]float64{px, supplyY, manZ}, [3]float64{px, supplyY, cabZ1}, 0.042, 0.042, 10, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{px, returnY, manZ}, [3]float64{px, returnY, cabZ1}, 0.042, 0.042, 10, true, true)
		// Flanged brass couplings.
		bs.cryoBrass.AddCylinder(px, supplyY-0.06, manZ, 0.076, 0.076, 0.12, 12, true, true)
		bs.cryoBrass.AddCylinder(px, returnY-0.06, manZ, 0.076, 0.076, 0.12, 12, true, true)
		// Red/accent isolation valve handwheel on front of supply pipe.
		bs.aluminum.AddCylinderBetween([3]float64{px, supplyY, manZ + 0.05}, [3]float64{px, supplyY, manZ + 0.15}, 0.016, 0.016, 8, true, true)
		bs.accentPanel.AddTorus([3]float64{px, supplyY, manZ + 0.15}, 0.085, 0.016, 14, 6, math.Pi*0.5, 0, 0)
		// Pressure gauge dial mounted atop return header.
		bs.cryoBrass.AddCylinder(px, returnY+0.05, manZ, 0.018, 0.018, 0.12, 8, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{px, returnY + 0.22, manZ - 0.02}, [3]float64{px, returnY + 0.22, manZ + 0.04}, 0.072, 0.072, 14, true, true)
		bs.ledPrimary.AddCylinderBetween([3]float64{px, returnY + 0.22, manZ + 0.036}, [3]float64{px, returnY + 0.22, manZ + 0.05}, 0.054, 0.054, 12, true, true)
	}

	// Digital thermal-control telemetry panel mounted on left end of cabinet.
	bs.rackSteel.AddBox(cabX0-0.06, cabY0+0.92, cabZ1-0.38, cabX0+0.02, cabY0+1.52, cabZ1+0.04)
	bs.ledPrimary.AddBox(cabX0-0.072, cabY0+1.16, cabZ1-0.32, cabX0-0.056, cabY0+1.44, cabZ1-0.02)
	bs.ledSecond.AddBox(cabX0-0.072, cabY0+1.00, cabZ1-0.30, cabX0-0.056, cabY0+1.08, cabZ1-0.14)
	bs.ledAlert.AddBox(cabX0-0.072, cabY0+1.00, cabZ1-0.10, cabX0-0.056, cabY0+1.08, cabZ1-0.02)
}

// -----------------------------------------------------------------------------
// 4. cable-bridge: overhead perforated steel ladder cable tray spanning two
//    floor stanchions bundled with color-coded fiber conduits
// -----------------------------------------------------------------------------

func dtctBuildCableBridge(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	stanchionX := hw - 0.34
	trayY := h - 0.32
	trayW := d * 0.62

	// Two heavy floor-anchored stanchion towers with H-columns and cross-bracing.
	for _, side := range []float64{-1, 1} {
		sx := side * stanchionX
		// Anchor baseplate.
		bs.floorTile.AddBox(sx-0.28, 0, -hd*0.82, sx+0.28, 0.06, hd*0.82)
		bs.rackSteel.AddBox(sx-0.22, 0.06, -hd*0.72, sx+0.22, 0.14, hd*0.72)

		// Dual vertical aluminum stanchion columns.
		for _, cz := range []float64{-trayW * 0.48, trayW * 0.48} {
			bs.aluminum.AddBox(sx-0.065, 0.14, cz-0.065, sx+0.065, trayY+0.12, cz+0.065)
			bs.rackSteel.AddBox(sx-0.085, 0.14, cz-0.03, sx+0.085, trayY+0.08, cz+0.03)
		}
		// Horizontal tie beams and diagonal X-bracing between stanchion legs.
		tiers := 4
		tierH := (trayY - 0.24) / float64(tiers)
		for t := range tiers {
			y0 := 0.24 + float64(t)*tierH
			y1 := y0 + tierH
			bs.rackSteel.AddBox(sx-0.04, y1-0.03, -trayW*0.48, sx+0.04, y1+0.03, trayW*0.48)
			bs.aluminum.AddBeamBetween([3]float64{sx, y0, -trayW * 0.46}, [3]float64{sx, y1, trayW * 0.46}, 0.032, 0.032)
			bs.aluminum.AddBeamBetween([3]float64{sx, y0, trayW * 0.46}, [3]float64{sx, y1, -trayW * 0.46}, 0.032, 0.032)
		}
		// Top cantilevered tray support saddle + gusset brackets.
		bs.rackSteel.AddBox(sx-0.14, trayY-0.08, -trayW*0.58, sx+0.14, trayY, trayW*0.58)
		bs.aluminum.AddBeamBetween([3]float64{sx, trayY - 0.42, -trayW * 0.46}, [3]float64{sx - side*0.44, trayY - 0.04, -trayW * 0.46}, 0.045, 0.045)
		bs.aluminum.AddBeamBetween([3]float64{sx, trayY - 0.42, trayW * 0.46}, [3]float64{sx - side*0.44, trayY - 0.04, trayW * 0.46}, 0.045, 0.045)

		// Vertical waterfall cable bundle descending down outer side of stanchion.
		dropX := sx + side*0.14
		bs.cableJacket.AddCylinder(dropX, 0.14, -0.14, 0.036, 0.036, trayY-0.08, 8, true, true)
		bs.accentPanel.AddCylinder(dropX, 0.14, 0.0, 0.032, 0.032, trayY-0.08, 8, true, true)
		bs.copper.AddCylinder(dropX, 0.14, 0.14, 0.028, 0.028, trayY-0.08, 8, true, true)

		// End-cap status beacon strip on stanchion header.
		bs.ledSecond.AddBox(sx+side*0.07, trayY-0.04, -trayW*0.32, sx+side*0.10, trayY+0.04, trayW*0.32)
	}

	// Overhead perforated steel ladder cable tray spanning between stanchions.
	spanX0 := -hw + 0.12
	spanX1 := hw - 0.12
	bs.aluminum.AddBox(spanX0, trayY, -trayW*0.54, spanX1, trayY+0.14, -trayW*0.48)
	bs.aluminum.AddBox(spanX0, trayY, trayW*0.48, spanX1, trayY+0.14, trayW*0.54)

	rungCount := 18
	for i := range rungCount {
		rx := spanX0 + 0.10 + (spanX1-spanX0-0.20)*float64(i)/float64(rungCount-1)
		bs.rackSteel.AddBox(rx-0.022, trayY+0.015, -trayW*0.48, rx+0.022, trayY+0.045, trayW*0.48)
		// Overhead tie-down clamp bars every 4th rung.
		if i%4 == 2 {
			bs.aluminum.AddBox(rx-0.018, trayY+0.13, -trayW*0.50, rx+0.018, trayY+0.155, trayW*0.50)
		}
	}

	// Color-coded horizontal fiber and power conduit bundles running across the tray.
	conduits := []struct {
		zOff float64
		r    float64
		mat  *dtctMeshBuilder
	}{
		{-trayW * 0.32, 0.042, &bs.cableJacket},
		{-trayW * 0.16, 0.036, &bs.accentPanel},
		{0.0, 0.038, &bs.copper},
		{trayW * 0.16, 0.034, &bs.cryoBrass},
		{trayW * 0.32, 0.040, &bs.cableJacket},
	}
	for _, c := range conduits {
		jitterY := rng.RangeF(0.0, 0.018)
		cy := trayY + 0.08 + jitterY
		c.mat.AddCylinderBetween([3]float64{spanX0, cy, c.zOff}, [3]float64{spanX1, cy, c.zOff}, c.r, c.r, 8, true, true)
	}

	// Underside linear aisle LED light bar illuminating the walkway below.
	bs.rackSteel.AddBox(-stanchionX+0.25, trayY-0.045, -0.06, stanchionX-0.25, trayY, 0.06)
	bs.ledPrimary.AddBox(-stanchionX+0.30, trayY-0.06, -0.035, stanchionX-0.30, trayY-0.04, 0.035)
}

// -----------------------------------------------------------------------------
// 5. biometric-gate: sleek mantrap security portal with tinted sliding glass
//    doors, palm-scanner pedestal, glowing status ring
// -----------------------------------------------------------------------------

func dtctBuildBiometricGate(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.10

	// Raised mantrap security threshold deck with illuminated walkway rails.
	bs.floorTile.AddBox(-hw, 0, -hd, hw, deckH, hd)
	bs.aluminum.AddBox(-hw+0.12, deckH, -hd+0.04, -hw+0.20, deckH+0.016, hd-0.04)
	bs.aluminum.AddBox(hw-0.20, deckH, -hd+0.04, hw-0.12, deckH+0.016, hd-0.04)
	bs.ledPrimary.AddBox(-hw+0.24, deckH+0.004, -hd+0.08, -hw+0.29, deckH+0.016, hd-0.08)
	bs.ledPrimary.AddBox(hw-0.29, deckH+0.004, -hd+0.08, hw-0.24, deckH+0.016, hd-0.08)

	// Sleek reinforced mantrap portal archway.
	jambW := 0.28
	portalD := d * 0.56
	pz0, pz1 := -portalD*0.5, portalD*0.5
	archTopY := h - 0.28

	// Left and right armored steel portal jambs with brushed aluminum bevels.
	for _, side := range []float64{-1, 1} {
		jx0 := side*(hw-jambW-0.10) - jambW*0.5
		jx1 := jx0 + jambW
		bs.rackSteel.AddBox(jx0, deckH, pz0, jx1, archTopY, pz1)
		bs.aluminum.AddBox(jx0-0.02, deckH, pz1-0.04, jx1+0.02, archTopY, pz1+0.03)
		bs.aluminum.AddBox(jx0-0.02, deckH, pz0-0.03, jx1+0.02, archTopY, pz0+0.04)
		// Vertical biometric light bar inset on inner jamb face.
		innerX := jx1
		if side > 0 {
			innerX = jx0
		}
		bs.ledPrimary.AddBox(innerX-0.014, deckH+0.24, -0.04, innerX+0.014, archTopY-0.24, 0.04)
	}

	// Overhead lintel header housing door motors, optical sensors, and glowing status ring.
	bs.rackSteel.AddBox(-hw+0.06, archTopY, pz0-0.06, hw-0.06, h, pz1+0.06)
	bs.aluminum.AddBox(-hw+0.04, archTopY-0.04, pz0-0.08, hw-0.04, archTopY+0.04, pz1+0.08)
	bs.accentPanel.AddBox(-hw*0.55, archTopY+0.06, pz1+0.04, hw*0.55, h-0.06, pz1+0.09)

	// Glowing circular status ring emblem centered on the front lintel header.
	ringY := 0.5 * (archTopY + h)
	bs.rackSteel.AddCylinderBetween([3]float64{0, ringY, pz1 + 0.05}, [3]float64{0, ringY, pz1 + 0.11}, 0.14, 0.14, 18, true, true)
	bs.ledPrimary.AddTorus([3]float64{0, ringY, pz1 + 0.115}, 0.105, 0.018, 22, 6, math.Pi*0.5, 0, 0)
	bs.ledAlert.AddSphere([3]float64{0, ringY, pz1 + 0.115}, 0.034, 0.034, 0.024, 6, 10)

	// Twin bi-parting tinted sliding glass doors with aluminum stiles and lock indicator bars.
	innerSpan := hw - jambW - 0.10 - jambW*0.5
	gapHalf := 0.04 + rng.RangeF(0.0, 0.06)
	doorH := archTopY - deckH - 0.06
	for _, side := range []float64{-1, 1} {
		var dx0, dx1 float64
		if side < 0 {
			dx0 = -innerSpan
			dx1 = -gapHalf
		} else {
			dx0 = gapHalf
			dx1 = innerSpan
		}
		// Tinted containment glass door leaf.
		bs.glass.AddBox(dx0+0.03, deckH+0.04, -0.022, dx1-0.03, deckH+doorH, 0.022)
		// Aluminum top, bottom, and meeting stile rails.
		bs.aluminum.AddBox(dx0, deckH+0.02, -0.032, dx1, deckH+0.09, 0.032)
		bs.aluminum.AddBox(dx0, deckH+doorH-0.05, -0.032, dx1, deckH+doorH+0.01, 0.032)
		meetX := dx1
		if side > 0 {
			meetX = dx0
		}
		bs.aluminum.AddBox(meetX-0.028, deckH+0.04, -0.034, meetX+0.028, deckH+doorH, 0.034)
		// Horizontal glowing access-status lock bar across mid-door.
		bs.ledSecond.AddBox(dx0+0.08, deckH+doorH*0.52, -0.034, dx1-0.08, deckH+doorH*0.52+0.034, 0.034)
	}

	// Biometric palm-scanner pedestal standing in front-right entry approach.
	pedX := hw - 0.24
	pedZ := hd - 0.24
	bs.rackSteel.AddCylinder(pedX, deckH, pedZ, 0.16, 0.13, 0.08, 12, true, true)
	bs.aluminum.AddCylinder(pedX, deckH+0.08, pedZ, 0.075, 0.065, 0.92, 12, true, true)
	// Angled palm-scanner head housing with glowing holographic scan pad.
	scanCenter := [3]float64{pedX, deckH + 1.06, pedZ}
	bs.rackSteel.AddOrientedBox(scanCenter, [3]float64{0.28, 0.10, 0.34}, 0.52, 0, 0)
	bs.glass.AddOrientedBox(dtctVecAdd(scanCenter, [3]float64{0, 0.045, 0.025}), [3]float64{0.22, 0.02, 0.26}, 0.52, 0, 0)
	bs.holo.AddOrientedBox(dtctVecAdd(scanCenter, [3]float64{0, 0.032, 0.018}), [3]float64{0.16, 0.016, 0.20}, 0.52, 0, 0)
	bs.ledSecond.AddTorus(dtctVecAdd(scanCenter, [3]float64{0, 0.055, 0.03}), 0.095, 0.012, 18, 6, 0.52, 0, 0)
}

// -----------------------------------------------------------------------------
// 6. holo-terminal: angled glass-and-aluminum sysadmin diagnostic console
//    projecting a layered glowing holographic data prism
// -----------------------------------------------------------------------------

func dtctBuildHoloTerminal(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	matH := 0.04

	// Anti-static deck mat with bevelled aluminum perimeter trim.
	bs.floorTile.AddBox(-hw*0.86, 0, -hd*0.82, hw*0.86, matH, hd*0.82)
	bs.ledPrimary.AddBox(-hw*0.82, matH, hd*0.74, hw*0.82, matH+0.01, hd*0.78)

	// Sculpted cantilevered aluminum & matte-black console pedestal.
	bs.rackSteel.AddBox(-0.36, matH, -0.30, 0.36, matH+0.14, 0.24)
	bs.aluminum.AddBeamBetween([3]float64{-0.22, matH + 0.12, -0.14}, [3]float64{-0.26, 0.94, 0.06}, 0.12, 0.16)
	bs.aluminum.AddBeamBetween([3]float64{0.22, matH + 0.12, -0.14}, [3]float64{0.26, 0.94, 0.06}, 0.12, 0.16)
	bs.rackSteel.AddBox(-0.18, matH+0.12, -0.18, 0.18, 0.90, 0.02)
	// Rear braided power & fiber umbilical curving down into deck mat.
	bs.cableJacket.AddCylinderBetween([3]float64{-0.06, 0.84, -0.18}, [3]float64{-0.10, matH + 0.02, -0.44}, 0.032, 0.032, 8, true, true)
	bs.copper.AddCylinderBetween([3]float64{0.06, 0.84, -0.18}, [3]float64{0.10, matH + 0.02, -0.44}, 0.024, 0.024, 8, true, true)

	// Main angled glass-and-aluminum sysadmin diagnostic console deck.
	deskY := 0.98
	deskTilt := 0.36
	deskCenter := [3]float64{0, deskY, 0.08}
	bs.rackSteel.AddOrientedBox(deskCenter, [3]float64{w * 0.78, 0.11, 0.72}, deskTilt, 0, 0)
	bs.aluminum.AddOrientedBox(dtctVecAdd(deskCenter, [3]float64{0, 0.045, 0.01}), [3]float64{w * 0.82, 0.04, 0.76}, deskTilt, 0, 0)
	// Translucent glass capacitive touch surface.
	bs.glass.AddOrientedBox(dtctVecAdd(deskCenter, [3]float64{0, 0.072, 0.02}), [3]float64{w * 0.72, 0.022, 0.64}, deskTilt, 0, 0)
	// Recessed glowing keyboard & diagnostic touch telemetry panels.
	bs.ledPrimary.AddOrientedBox(dtctVecAdd(deskCenter, [3]float64{-0.30, 0.056, 0.14}), [3]float64{0.44, 0.014, 0.22}, deskTilt, 0, 0)
	bs.ledSecond.AddOrientedBox(dtctVecAdd(deskCenter, [3]float64{0.34, 0.056, 0.14}), [3]float64{0.34, 0.014, 0.18}, deskTilt, 0, 0)
	// Rotary precision brass encoder dials along right console edge.
	bs.cryoBrass.AddCylinder(0.56, deskY+0.02, 0.22, 0.042, 0.038, 0.05, 12, true, true)
	bs.accentPanel.AddCylinder(0.44, deskY+0.04, 0.24, 0.032, 0.028, 0.04, 12, true, true)

	// Dual articulated side wing diagnostic displays.
	for _, side := range []float64{-1, 1} {
		armStart := [3]float64{side * 0.68, deskY + 0.04, -0.14}
		armEnd := [3]float64{side * 0.84, deskY + 0.42, -0.22}
		bs.aluminum.AddCylinderBetween(armStart, armEnd, 0.024, 0.022, 8, true, true)
		yaw := -side * 0.44
		bs.rackSteel.AddOrientedBox(armEnd, [3]float64{0.46, 0.34, 0.036}, -0.10, yaw, 0)
		bs.ledPrimary.AddOrientedBox(dtctVecAdd(armEnd, [3]float64{-side * 0.01, 0, 0.022}), [3]float64{0.40, 0.28, 0.012}, -0.10, yaw, 0)
	}

	// Central circular holographic emitter lens well on upper console deck.
	emitCenter := [3]float64{0, deskY + 0.14, -0.10}
	bs.cryoBrass.AddCylinder(emitCenter[0], emitCenter[1]-0.04, emitCenter[2], 0.20, 0.18, 0.07, 18, true, true)
	bs.ledPrimary.AddTorus([3]float64{emitCenter[0], emitCenter[1] + 0.032, emitCenter[2]}, 0.16, 0.015, 20, 6, 0, 0, 0)

	// Layered glowing holographic data prism & orbital telemetry rings hovering above emitter.
	prismY := min(h-0.46, deskY+0.78)
	yawBase := rng.RangeF(0, math.Pi*0.5)
	// Translucent upward projection beam cone.
	bs.holo.AddCylinder(emitCenter[0], emitCenter[1]+0.03, emitCenter[2], 0.12, 0.34, prismY-emitCenter[1]-0.18, 16, false, false)
	// Outer translucent holographic data prism (octahedron) + inner bright core prism.
	bs.holo.addOctahedron([3]float64{0, prismY, emitCenter[2]}, 0.34, 0.44, 0.34, 0.10, yawBase, 0.06)
	bs.ledPrimary.addOctahedron([3]float64{0, prismY, emitCenter[2]}, 0.16, 0.22, 0.16, -0.08, yawBase+0.78, 0)
	// Floating tilted holographic data rings and diagnostic readout cards.
	bs.holo.AddTorus([3]float64{0, prismY, emitCenter[2]}, 0.46, 0.016, 24, 6, 0.34, yawBase, 0.18)
	bs.ledSecond.AddTorus([3]float64{0, prismY + 0.06, emitCenter[2]}, 0.38, 0.011, 22, 6, -0.28, -yawBase, 0.40)
	for i := range 3 {
		ang := yawBase + float64(i)*2.0*math.Pi/3.0
		cx := math.Cos(ang) * 0.50
		cz := emitCenter[2] + math.Sin(ang)*0.42
		bs.holo.AddOrientedBox([3]float64{cx, prismY + 0.10*math.Sin(float64(i)*1.7), cz}, [3]float64{0.20, 0.13, 0.012}, 0, -ang+math.Pi*0.5, 0)
	}
}

// -----------------------------------------------------------------------------
// 7. battery-bank: heavy industrial UPS backup rack with busbar rails,
//    breaker handles, glowing charge level indicators
// -----------------------------------------------------------------------------

func dtctBuildBatteryBank(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	skidH := 0.12

	// Seismic-anchored floor skid base.
	bs.floorTile.AddBox(-hw, 0, -hd, hw, skidH, hd)
	bs.rackSteel.AddBox(-hw+0.04, skidH, -hd+0.06, hw-0.04, skidH+0.08, hd-0.06)

	// Main heavy industrial UPS battery cabinet frame.
	cabY0 := skidH + 0.08
	cabY1 := h - 0.26
	cabX0 := -hw + 0.08
	cabX1 := hw - 0.46
	cabZ0 := -hd + 0.10
	cabZ1 := hd - 0.14
	bs.rackSteel.AddBox(cabX0, cabY0, cabZ0, cabX1, cabY1, cabZ0+0.08)
	bs.rackSteel.AddBox(cabX0, cabY0, cabZ0, cabX0+0.07, cabY1, cabZ1)
	bs.rackSteel.AddBox(cabX1-0.07, cabY0, cabZ0, cabX1, cabY1, cabZ1)
	bs.rackSteel.AddBox(cabX0, cabY1-0.08, cabZ0, cabX1, cabY1, cabZ1)

	// 4 tiers x 3 columns of hot-swappable lithium-ion battery modules.
	tiers := 4
	cols := 3
	innerX0, innerX1 := cabX0+0.09, cabX1-0.09
	innerY0, innerY1 := cabY0+0.06, cabY1-0.10
	modW := (innerX1 - innerX0) / float64(cols)
	modH := (innerY1 - innerY0) / float64(tiers)

	for t := range tiers {
		my0 := innerY0 + float64(t)*modH + 0.02
		my1 := innerY0 + float64(t+1)*modH - 0.02
		// Shelf rail.
		bs.aluminum.AddBox(innerX0, my0-0.02, cabZ0+0.08, innerX1, my0, cabZ1+0.01)

		for c := range cols {
			mx0 := innerX0 + float64(c)*modW + 0.018
			mx1 := innerX0 + float64(c+1)*modW - 0.018
			// Battery module casing & brushed aluminum faceplate.
			bs.rackSteel.AddBox(mx0, my0, cabZ0+0.10, mx1, my1, cabZ1-0.02)
			bs.aluminum.AddBox(mx0+0.015, my0+0.02, cabZ1-0.02, mx1-0.015, my1-0.02, cabZ1+0.018)
			// Pull-out grab handle.
			bs.rackSteel.AddBox(mx0+0.04, my0+0.05, cabZ1+0.018, mx0+0.07, my1-0.05, cabZ1+0.06)

			// Stacked glowing charge-level indicator bars (3 to 5 lit segments based on seed).
			litBars := 3 + int(rng.Unit()*3.0)
			if litBars > 5 {
				litBars = 5
			}
			for seg := range 5 {
				sy0 := my0 + 0.04 + float64(seg)*(my1-my0-0.08)/5.0
				sy1 := sy0 + (my1-my0-0.14)/5.0
				if seg < litBars {
					bs.ledSecond.AddBox(mx1-0.13, sy0, cabZ1+0.016, mx1-0.045, sy1, cabZ1+0.028)
				} else {
					bs.rackSteel.AddBox(mx1-0.13, sy0, cabZ1+0.016, mx1-0.045, sy1, cabZ1+0.026)
				}
			}
		}
	}

	// Top DC busbar gallery hood with heavy copper & brass busbar rails on ceramic standoffs.
	busY := cabY1 + 0.06
	bs.rackSteel.AddBox(cabX0, cabY1, cabZ0+0.06, hw-0.08, cabY1+0.05, cabZ1-0.04)
	bs.copper.AddBox(cabX0+0.08, busY+0.04, -0.14, hw-0.14, busY+0.10, -0.06)
	bs.cryoBrass.AddBox(cabX0+0.08, busY+0.04, 0.06, hw-0.14, busY+0.10, 0.14)
	for i := range 4 {
		ix := cabX0 + 0.16 + float64(i)*(hw-0.28-cabX0)/3.0
		bs.cableJacket.AddCylinder(ix, cabY1+0.05, -0.10, 0.032, 0.032, 0.05, 8, true, true)
		bs.cableJacket.AddCylinder(ix, cabY1+0.05, 0.10, 0.032, 0.032, 0.05, 8, true, true)
	}

	// Right-side main DC disconnect breaker cabinet with throw handles and status indicators.
	brkX0 := cabX1 + 0.04
	brkX1 := hw - 0.08
	bs.rackSteel.AddBox(brkX0, cabY0, cabZ0+0.04, brkX1, cabY1, cabZ1)
	bs.accentPanel.AddBox(brkX0+0.04, cabY0+0.78, cabZ1-0.01, brkX1-0.04, cabY1-0.36, cabZ1+0.035)
	// Twin heavy industrial DC breaker throw handles.
	for i, by := range []float64{cabY0 + 1.02, cabY0 + 1.32} {
		bs.aluminum.AddBox(brkX0+0.08, by-0.03, cabZ1+0.03, brkX1-0.08, by+0.03, cabZ1+0.07)
		tilt := 0.35
		if i == 1 {
			tilt = -0.30
		}
		bs.rackSteel.AddOrientedBox([3]float64{0.5 * (brkX0 + brkX1), by + 0.02, cabZ1 + 0.11}, [3]float64{0.18, 0.04, 0.12}, tilt, 0, 0)
	}
	// Digital voltage/load screen & armed beacon above breakers.
	bs.ledPrimary.AddBox(brkX0+0.05, cabY1-0.30, cabZ1-0.01, brkX1-0.05, cabY1-0.12, cabZ1+0.024)
	bs.ledAlert.AddCylinderBetween([3]float64{0.5 * (brkX0 + brkX1), cabY1 - 0.06, cabZ1}, [3]float64{0.5 * (brkX0 + brkX1), cabY1 - 0.06, cabZ1 + 0.04}, 0.035, 0.035, 10, true, true)

	// Exposed vertical side DC busbar drop connecting top busway into breaker cabinet.
	bs.copper.AddBox(brkX1, cabY0+0.40, -0.12, brkX1+0.045, busY+0.08, -0.05)
	bs.cryoBrass.AddBox(brkX1, cabY0+0.40, 0.05, brkX1+0.045, busY+0.08, 0.12)
}

// -----------------------------------------------------------------------------
// 8. datacenter-hall: complete curated high-tech server vault vignette
//    combining server aisles, central quantum core, holo terminal, biometric
//    gate, and overhead cable bridge
// -----------------------------------------------------------------------------

func dtctBuildDatacenterHall(bs *dtctBuilderSet, w, d, h float64, rng *dtctRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.18

	// Raised anti-static datacenter vault floor deck with glowing aisle guide lanes.
	bs.floorTile.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.aluminum.AddTorus([3]float64{0, floorH + 0.012, -0.4}, 1.95, 0.03, 32, 6, 0, 0, 0)
	bs.ledPrimary.AddTorus([3]float64{0, floorH + 0.014, -0.4}, 1.72, 0.018, 32, 6, 0, 0, 0)
	// Illuminated central walkway strips from biometric entrance to quantum core.
	bs.ledPrimary.AddBox(-0.88, floorH+0.005, 1.35, -0.82, floorH+0.016, hd-0.25)
	bs.ledPrimary.AddBox(0.82, floorH+0.005, 1.35, 0.88, floorH+0.016, hd-0.25)

	// Armored rear vault bulkhead wall with vertical aluminum ribs and overhead light cove.
	backZ := -hd + 0.24
	bs.rackSteel.AddBox(-hw+0.12, floorH, backZ-0.14, hw-0.12, h-0.18, backZ+0.10)
	ribs := 9
	for i := range ribs {
		rx := -hw + 0.30 + (w-0.60)*float64(i)/float64(ribs-1)
		bs.aluminum.AddBox(rx-0.06, floorH, backZ+0.06, rx+0.06, h-0.18, backZ+0.20)
	}
	// Rear wall overhead ceiling header & glowing light cove.
	bs.rackSteel.AddBox(-hw+0.10, h-0.22, backZ-0.14, hw-0.10, h, backZ+0.95)
	bs.ledPrimary.AddBox(-hw+0.60, h-0.25, backZ+0.55, hw-0.60, h-0.20, backZ+0.68)
	// Rear wall horizontal copper & aluminum coolant distribution headers.
	bs.copper.AddCylinderBetween([3]float64{-hw + 0.25, h - 0.56, backZ + 0.24}, [3]float64{hw - 0.25, h - 0.56, backZ + 0.24}, 0.06, 0.06, 10, true, true)
	bs.aluminum.AddCylinderBetween([3]float64{-hw + 0.25, h - 0.78, backZ + 0.24}, [3]float64{hw - 0.25, h - 0.78, backZ + 0.24}, 0.06, 0.06, 10, true, true)

	// 1. Centerpiece quantum core dilution refrigerator.
	var core dtctBuilderSet
	dtctBuildQuantumCore(&core, 2.8, 2.8, 3.8, rng)
	dtctAppendSet(bs, &core, [3]float64{0, floorH, -0.40}, 0, 0, 0, 0.92)

	// 2. Flanking left and right server aisles facing inward toward the core.
	var aisleL dtctBuilderSet
	dtctBuildServerAisle(&aisleL, 3.4, 2.2, 2.65, rng)
	dtctAppendSet(bs, &aisleL, [3]float64{-hw * 0.64, floorH, -0.20}, 0, math.Pi*0.5, 0, 0.92)

	var aisleR dtctBuilderSet
	dtctBuildServerAisle(&aisleR, 3.4, 2.2, 2.65, rng)
	dtctAppendSet(bs, &aisleR, [3]float64{hw * 0.64, floorH, -0.20}, 0, -math.Pi*0.5, 0, 0.92)

	// 3. Overhead cable bridge spanning across the central vault behind the quantum core.
	var bridge dtctBuilderSet
	dtctBuildCableBridge(&bridge, 5.2, 1.4, 3.2, rng)
	dtctAppendSet(bs, &bridge, [3]float64{0, floorH, -hd * 0.50}, 0, 0, 0, 1.12)

	// 4. Sysadmin holographic diagnostic terminal in front-left operations zone.
	var term dtctBuilderSet
	dtctBuildHoloTerminal(&term, 2.0, 1.5, 2.25, rng)
	dtctAppendSet(bs, &term, [3]float64{-hw * 0.42, floorH, hd * 0.50}, 0, 0.48, 0, 0.95)

	// 5. Biometric mantrap security gate at front-right/center entrance.
	var gate dtctBuilderSet
	dtctBuildBiometricGate(&gate, 2.6, 1.8, 2.75, rng)
	dtctAppendSet(bs, &gate, [3]float64{hw * 0.34, floorH, hd * 0.62}, 0, -0.20, 0, 0.90)

	// 6. Rear-left cooling chiller and rear-right UPS battery bank along bulkhead.
	var chiller dtctBuilderSet
	dtctBuildCoolingChiller(&chiller, 3.2, 1.6, 2.4, rng)
	dtctAppendSet(bs, &chiller, [3]float64{-hw * 0.56, floorH, -hd * 0.70}, 0, 0, 0, 0.82)

	var battery dtctBuilderSet
	dtctBuildBatteryBank(&battery, 2.4, 1.2, 2.25, rng)
	dtctAppendSet(bs, &battery, [3]float64{hw * 0.58, floorH, -hd * 0.72}, 0, 0, 0, 0.86)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with cyber-vault lighting
// -----------------------------------------------------------------------------

// BuildDatacenterSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// datacenter or cyber-vault GLB asset under style-matched server-vault lighting.
func BuildDatacenterSceneDoc(glbRelPath string, report DatacenterReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.4, radius*2.40)

	az := 0.50
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.25, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := dtctLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := dtctResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = dtctResolveStyle(DefaultDatacenterStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.05)
	fogMaxOp := float32(0.42)

	modelID := "datacenter_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    dtctRoundF32(camX),
			Y:    dtctRoundF32(camY),
			PosZ: dtctRoundF32(camZ),
			RotX: dtctRoundF32(camPitch),
			RotY: dtctRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "vault_key",
			Name: "Vault Key Light",
			X:    dtctRoundF32(cx - dist*0.68),
			Y:    dtctRoundF32(cy + dist*1.10),
			PosZ: dtctRoundF32(cz + dist*0.60),
			RotX: -0.62,
			RotY: -0.68,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "aisle_fill",
			Name: "Aisle Accent Fill",
			X:    dtctRoundF32(cx + spanX*0.76),
			Y:    dtctRoundF32(max(2.1, spanY*0.86)),
			PosZ: dtctRoundF32(cz - spanZ*0.58),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     dtctRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Datacenter " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Datacenter - " + report.Type,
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

// BuildDatacenterSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated datacenter asset.
func BuildDatacenterSceneYAML(glbRelPath string, report DatacenterReport) ([]byte, error) {
	doc := BuildDatacenterSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate datacenter scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode datacenter scene: %w", err)
	}
	return raw, nil
}

func dtctLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(dtctClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func dtctRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
