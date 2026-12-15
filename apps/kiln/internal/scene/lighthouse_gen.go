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

// Supported procedural coastal lighthouse, Fresnel lantern, and maritime beacon prop presets for BuildLighthouse.
const (
	LighthouseTypeBeaconTower    = "beacon-tower"
	LighthouseTypeFresnelLantern = "fresnel-lantern"
	LighthouseTypeFoghornShed    = "foghorn-shed"
	LighthouseTypeKeeperDesk     = "keeper-desk"
	LighthouseTypeLifeboatDavit  = "lifeboat-davit"
	LighthouseTypeMooringBollard = "mooring-bollard"
	LighthouseTypeChannelBuoy    = "channel-buoy"
	LighthouseTypeCoastalStation = "coastal-station"
)

// Supported material and coastal lighting styles for BuildLighthouse.
const (
	LighthouseStyleMaineStriped   = "maine-striped"
	LighthouseStyleAtlanticStone  = "atlantic-stone"
	LighthouseStyleNordicRed      = "nordic-red"
	LighthouseStyleStormWeathered = "storm-weathered"
)

// Defaults for procedural coastal lighthouse asset generation.
const (
	DefaultLighthouseType  = LighthouseTypeBeaconTower
	DefaultLighthouseStyle = LighthouseStyleMaineStriped
	DefaultLighthouseSeed  = int64(1)
)

// LighthouseTypes returns all 8 supported lighthouse prop presets in canonical order.
func LighthouseTypes() []string {
	return []string{
		LighthouseTypeBeaconTower,
		LighthouseTypeFresnelLantern,
		LighthouseTypeFoghornShed,
		LighthouseTypeKeeperDesk,
		LighthouseTypeLifeboatDavit,
		LighthouseTypeMooringBollard,
		LighthouseTypeChannelBuoy,
		LighthouseTypeCoastalStation,
	}
}

// LighthouseStyles returns all 4 supported lighthouse styles in canonical order.
func LighthouseStyles() []string {
	return []string{
		LighthouseStyleMaineStriped,
		LighthouseStyleAtlanticStone,
		LighthouseStyleNordicRed,
		LighthouseStyleStormWeathered,
	}
}

// LighthouseOptions configures procedural coastal lighthouse and maritime beacon
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type LighthouseOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// LighthouseReport summarizes a generated procedural lighthouse prop asset.
type LighthouseReport struct {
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

type lghtDefaults struct {
	width  float64
	depth  float64
	height float64
}

func lghtDefaultDims(preset string) (lghtDefaults, bool) {
	switch preset {
	case LighthouseTypeBeaconTower:
		return lghtDefaults{width: 5.40, depth: 5.40, height: 15.50}, true
	case LighthouseTypeFresnelLantern:
		return lghtDefaults{width: 1.85, depth: 1.85, height: 3.10}, true
	case LighthouseTypeFoghornShed:
		return lghtDefaults{width: 4.40, depth: 5.60, height: 4.10}, true
	case LighthouseTypeKeeperDesk:
		return lghtDefaults{width: 1.95, depth: 1.15, height: 1.50}, true
	case LighthouseTypeLifeboatDavit:
		return lghtDefaults{width: 4.60, depth: 2.80, height: 4.30}, true
	case LighthouseTypeMooringBollard:
		return lghtDefaults{width: 1.40, depth: 1.40, height: 1.15}, true
	case LighthouseTypeChannelBuoy:
		return lghtDefaults{width: 2.40, depth: 2.40, height: 4.80}, true
	case LighthouseTypeCoastalStation:
		return lghtDefaults{width: 16.50, depth: 15.00, height: 16.40}, true
	default:
		return lghtDefaults{}, false
	}
}

type lghtStyleSpec struct {
	whitewashRGB  [3]float32
	whitewashRgh  float32
	signalRedRGB  [3]float32
	signalRedRgh  float32
	graniteRGB    [3]float32
	graniteRgh    float32
	copperRGB     [3]float32
	copperRgh     float32
	copperMet     float32
	brassRGB      [3]float32
	brassRgh      float32
	brassMet      float32
	glassRGB      [3]float32
	cedarRGB      [3]float32
	cedarRgh      float32
	ironRGB       [3]float32
	ironRgh       float32
	ironMet       float32
	chartRGB      [3]float32
	lampRGB       [3]float32
	lampGain      float32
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

func lghtResolveStyle(name string) (string, lghtStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultLighthouseStyle
	}
	switch s {
	case LighthouseStyleMaineStriped:
		return s, lghtStyleSpec{
			whitewashRGB:  [3]float32{0.91, 0.89, 0.84},
			whitewashRgh:  0.76,
			signalRedRGB:  [3]float32{0.76, 0.14, 0.12},
			signalRedRgh:  0.46,
			graniteRGB:    [3]float32{0.54, 0.53, 0.50},
			graniteRgh:    0.84,
			copperRGB:     [3]float32{0.31, 0.56, 0.48},
			copperRgh:     0.44,
			copperMet:     0.74,
			brassRGB:      [3]float32{0.86, 0.68, 0.28},
			brassRgh:      0.20,
			brassMet:      0.95,
			glassRGB:      [3]float32{0.78, 0.90, 0.96},
			cedarRGB:      [3]float32{0.44, 0.34, 0.25},
			cedarRgh:      0.78,
			ironRGB:       [3]float32{0.22, 0.19, 0.18},
			ironRgh:       0.62,
			ironMet:       0.78,
			chartRGB:      [3]float32{0.84, 0.78, 0.64},
			lampRGB:       [3]float32{1.00, 0.84, 0.44},
			lampGain:      5.4,
			glowRGB:       [3]float32{1.00, 0.90, 0.62},
			glowGain:      2.8,
			skyZenith:     "#142c4c",
			skyHorizon:    "#7c9db8",
			skyGround:     "#1c2c38",
			fogColor:      "#688298",
			keyHex:        "#ffe8c6",
			fillHex:       "#78a6cc",
			ambientHex:    "#4a5e70",
			keyIntensity:  2.35,
			fillIntensity: 0.90,
			ambientInt:    0.42,
			iblInt:        0.54,
			fogDensity:    0.0032,
		}, nil
	case LighthouseStyleAtlanticStone:
		return s, lghtStyleSpec{
			whitewashRGB:  [3]float32{0.64, 0.63, 0.59},
			whitewashRgh:  0.84,
			signalRedRGB:  [3]float32{0.20, 0.23, 0.26},
			signalRedRgh:  0.54,
			graniteRGB:    [3]float32{0.44, 0.45, 0.46},
			graniteRgh:    0.86,
			copperRGB:     [3]float32{0.24, 0.46, 0.40},
			copperRgh:     0.48,
			copperMet:     0.70,
			brassRGB:      [3]float32{0.78, 0.60, 0.26},
			brassRgh:      0.26,
			brassMet:      0.92,
			glassRGB:      [3]float32{0.72, 0.84, 0.92},
			cedarRGB:      [3]float32{0.34, 0.29, 0.24},
			cedarRgh:      0.82,
			ironRGB:       [3]float32{0.16, 0.17, 0.19},
			ironRgh:       0.56,
			ironMet:       0.84,
			chartRGB:      [3]float32{0.80, 0.76, 0.66},
			lampRGB:       [3]float32{0.98, 0.94, 0.78},
			lampGain:      5.8,
			glowRGB:       [3]float32{0.92, 0.96, 1.00},
			glowGain:      3.0,
			skyZenith:     "#101e30",
			skyHorizon:    "#587086",
			skyGround:     "#182028",
			fogColor:      "#4c6072",
			keyHex:        "#e4eef8",
			fillHex:       "#6488a8",
			ambientHex:    "#3e4d5c",
			keyIntensity:  2.15,
			fillIntensity: 0.95,
			ambientInt:    0.40,
			iblInt:        0.50,
			fogDensity:    0.0044,
		}, nil
	case LighthouseStyleNordicRed:
		return s, lghtStyleSpec{
			whitewashRGB:  [3]float32{0.94, 0.94, 0.93},
			whitewashRgh:  0.70,
			signalRedRGB:  [3]float32{0.64, 0.16, 0.12},
			signalRedRgh:  0.58,
			graniteRGB:    [3]float32{0.62, 0.63, 0.65},
			graniteRgh:    0.80,
			copperRGB:     [3]float32{0.20, 0.30, 0.34},
			copperRgh:     0.40,
			copperMet:     0.78,
			brassRGB:      [3]float32{0.88, 0.72, 0.34},
			brassRgh:      0.22,
			brassMet:      0.94,
			glassRGB:      [3]float32{0.82, 0.93, 0.98},
			cedarRGB:      [3]float32{0.56, 0.22, 0.16},
			cedarRgh:      0.72,
			ironRGB:       [3]float32{0.18, 0.20, 0.24},
			ironRgh:       0.52,
			ironMet:       0.84,
			chartRGB:      [3]float32{0.88, 0.84, 0.72},
			lampRGB:       [3]float32{1.00, 0.78, 0.36},
			lampGain:      5.2,
			glowRGB:       [3]float32{1.00, 0.86, 0.56},
			glowGain:      2.7,
			skyZenith:     "#0e2440",
			skyHorizon:    "#86acc8",
			skyGround:     "#20303e",
			fogColor:      "#7294b0",
			keyHex:        "#fff2dc",
			fillHex:       "#82b0dc",
			ambientHex:    "#4c6278",
			keyIntensity:  2.30,
			fillIntensity: 0.92,
			ambientInt:    0.44,
			iblInt:        0.56,
			fogDensity:    0.0028,
		}, nil
	case LighthouseStyleStormWeathered:
		return s, lghtStyleSpec{
			whitewashRGB:  [3]float32{0.72, 0.70, 0.64},
			whitewashRgh:  0.88,
			signalRedRGB:  [3]float32{0.52, 0.18, 0.15},
			signalRedRgh:  0.68,
			graniteRGB:    [3]float32{0.30, 0.32, 0.34},
			graniteRgh:    0.72,
			copperRGB:     [3]float32{0.26, 0.44, 0.36},
			copperRgh:     0.58,
			copperMet:     0.62,
			brassRGB:      [3]float32{0.68, 0.52, 0.26},
			brassRgh:      0.34,
			brassMet:      0.88,
			glassRGB:      [3]float32{0.64, 0.76, 0.82},
			cedarRGB:      [3]float32{0.28, 0.26, 0.24},
			cedarRgh:      0.86,
			ironRGB:       [3]float32{0.28, 0.18, 0.14},
			ironRgh:       0.74,
			ironMet:       0.68,
			chartRGB:      [3]float32{0.74, 0.68, 0.54},
			lampRGB:       [3]float32{1.00, 0.68, 0.24},
			lampGain:      6.2,
			glowRGB:       [3]float32{1.00, 0.76, 0.38},
			glowGain:      3.4,
			skyZenith:     "#08101c",
			skyHorizon:    "#324250",
			skyGround:     "#10161c",
			fogColor:      "#2c3a46",
			keyHex:        "#c8d8e4",
			fillHex:       "#4c6a84",
			ambientHex:    "#2c3844",
			keyIntensity:  1.80,
			fillIntensity: 1.05,
			ambientInt:    0.34,
			iblInt:        0.42,
			fogDensity:    0.0062,
		}, nil
	default:
		return "", lghtStyleSpec{}, fmt.Errorf("scene: unsupported lighthouse style %q (want one of: %s)", name, strings.Join(LighthouseStyles(), ", "))
	}
}

type lghtResolvedOpts struct {
	preset  string
	style   string
	palette lghtStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims lghtDefaults
	seed    int64
}

func lghtIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func lghtResolveOptions(opts LighthouseOptions) (lghtResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultLighthouseType
	}
	defs, ok := lghtDefaultDims(preset)
	if !ok {
		return lghtResolvedOpts{}, fmt.Errorf("scene: unsupported lighthouse type %q (want one of: %s)", opts.Type, strings.Join(LighthouseTypes(), ", "))
	}

	styleName, pal, err := lghtResolveStyle(opts.Style)
	if err != nil {
		return lghtResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !lghtIsPosFinite(w) {
		return lghtResolvedOpts{}, fmt.Errorf("scene: lighthouse width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !lghtIsPosFinite(d) {
		return lghtResolvedOpts{}, fmt.Errorf("scene: lighthouse depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !lghtIsPosFinite(h) {
		return lghtResolvedOpts{}, fmt.Errorf("scene: lighthouse height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultLighthouseSeed
	}

	return lghtResolvedOpts{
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

// lghtRNG is a deterministic xorshift64* PRNG for lighthouse prop generation.
type lghtRNG struct {
	state uint64
}

func lghtNewRNG(seed int64) *lghtRNG {
	s := uint64(seed) ^ 0x4c47485442434e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &lghtRNG{state: s}
	r.nextU64()
	r.nextU64()
	return r
}

func (r *lghtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *lghtRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *lghtRNG) rangeF(lo, hi float64) float64 {
	return lo + r.unit()*(hi-lo)
}

// lghtMeshBuilder accumulates geometry for one PBR material slot.
type lghtMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type lghtBuilderSet struct {
	whitewash  lghtMeshBuilder
	signalRed  lghtMeshBuilder
	granite    lghtMeshBuilder
	copper     lghtMeshBuilder
	brass      lghtMeshBuilder
	prismGlass lghtMeshBuilder
	beaconLamp lghtMeshBuilder
	cedar      lghtMeshBuilder
	iron       lghtMeshBuilder
	chart      lghtMeshBuilder
	beaconGlow lghtMeshBuilder
}

func (bs *lghtBuilderSet) allBuilders() []*lghtMeshBuilder {
	return []*lghtMeshBuilder{
		&bs.whitewash,
		&bs.signalRed,
		&bs.granite,
		&bs.copper,
		&bs.brass,
		&bs.prismGlass,
		&bs.beaconLamp,
		&bs.cedar,
		&bs.iron,
		&bs.chart,
		&bs.beaconGlow,
	}
}

func lghtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lghtVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func lghtVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func lghtVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func lghtVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func lghtVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func lghtVecNorm(a [3]float64) [3]float64 {
	l := lghtVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func lghtToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func lghtRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func lghtPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *lghtMeshBuilder) addTri(a, c, d [3]float64, uvScale float64) {
	ab := lghtVecSub(c, a)
	ac := lghtVecSub(d, a)
	cr := lghtVecCross(ab, ac)
	if lghtVecLen(cr) < 1e-12 {
		return
	}
	n := lghtVecNorm(cr)
	base := uint32(len(b.pos))
	nv := lghtToVec3(n)
	b.pos = append(b.pos, lghtToVec3(a), lghtToVec3(c), lghtToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv, lghtPlanarUV(a, n, uvScale), lghtPlanarUV(c, n, uvScale), lghtPlanarUV(d, n, uvScale))
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *lghtMeshBuilder) addQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := lghtVecSub(c, a)
	ad := lghtVecSub(e, a)
	cr := lghtVecCross(ab, ad)
	if lghtVecLen(cr) < 1e-12 {
		b.addTri(a, c, d, uvScale)
		b.addTri(a, d, e, uvScale)
		return
	}
	n := lghtVecNorm(cr)
	base := uint32(len(b.pos))
	nv := lghtToVec3(n)
	b.pos = append(b.pos, lghtToVec3(a), lghtToVec3(c), lghtToVec3(d), lghtToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		lghtPlanarUV(a, n, uvScale),
		lghtPlanarUV(c, n, uvScale),
		lghtPlanarUV(d, n, uvScale),
		lghtPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *lghtMeshBuilder) addBox(x0, y0, z0, x1, y1, z1 float64) {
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

	b.addQuad(p001, p101, p111, p011, 1.0) // +Z
	b.addQuad(p100, p000, p010, p110, 1.0) // -Z
	b.addQuad(p101, p100, p110, p111, 1.0) // +X
	b.addQuad(p000, p001, p011, p010, 1.0) // -X
	b.addQuad(p011, p111, p110, p010, 1.0) // +Y
	b.addQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *lghtMeshBuilder) addOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return lghtVecAdd(center, lghtRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.addQuad(p001, p101, p111, p011, 1.0)
	b.addQuad(p100, p000, p010, p110, 1.0)
	b.addQuad(p101, p100, p110, p111, 1.0)
	b.addQuad(p000, p001, p011, p010, 1.0)
	b.addQuad(p011, p111, p110, p010, 1.0)
	b.addQuad(p000, p100, p101, p001, 1.0)
}

func (b *lghtMeshBuilder) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := lghtVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := lghtVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, lghtToVec3(p00), lghtToVec3(p01), lghtToVec3(p11), lghtToVec3(p10))
			b.nrm = append(b.nrm, lghtToVec3(n0), lghtToVec3(n0), lghtToVec3(n1), lghtToVec3(n1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.addTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
		} else if rTop > 1e-6 {
			b.addTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.addTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.addTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *lghtMeshBuilder) addCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := lghtVecSub(c, a)
	length := lghtVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := lghtVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := lghtVecNorm(lghtVecCross(ref, dir))
	vAxis := lghtVecNorm(lghtVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return lghtVecAdd(origin, lghtVecAdd(lghtVecScale(uAxis, r*ca), lghtVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := lghtVecAdd(lghtVecScale(uAxis, ca), lghtVecScale(vAxis, sa))
		return lghtVecNorm(lghtVecAdd(lghtVecScale(rad, nRadial), lghtVecScale(dir, nAxial)))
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
			base := uint32(len(b.pos))
			b.pos = append(b.pos, lghtToVec3(p00), lghtToVec3(p10), lghtToVec3(p11), lghtToVec3(p01))
			b.nrm = append(b.nrm, lghtToVec3(n0), lghtToVec3(n1), lghtToVec3(n1), lghtToVec3(n0))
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

func (b *lghtMeshBuilder) addSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return lghtVecNorm([3]float64{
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
				b.pos = append(b.pos, lghtToVec3(p00), lghtToVec3(p01), lghtToVec3(p11), lghtToVec3(p10))
				b.nrm = append(b.nrm,
					lghtToVec3(nrm(phi0, th0)),
					lghtToVec3(nrm(phi0, th1)),
					lghtToVec3(nrm(phi1, th1)),
					lghtToVec3(nrm(phi1, th0)),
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

func (b *lghtMeshBuilder) addDome(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 4 {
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
		return lghtVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := 0.5 * math.Pi * float64(i) / float64(stacks)
		phi1 := 0.5 * math.Pi * float64(i+1) / float64(stacks)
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
			} else {
				base := uint32(len(b.pos))
				b.pos = append(b.pos, lghtToVec3(p00), lghtToVec3(p01), lghtToVec3(p11), lghtToVec3(p10))
				b.nrm = append(b.nrm,
					lghtToVec3(nrm(phi0, th0)),
					lghtToVec3(nrm(phi0, th1)),
					lghtToVec3(nrm(phi1, th1)),
					lghtToVec3(nrm(phi1, th0)),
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

func (b *lghtMeshBuilder) addTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := lghtVecAdd(center, lghtRotEuler(lp, rx, ry, rz))
		n := lghtVecNorm(lghtRotEuler(ln, rx, ry, rz))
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
			b.pos = append(b.pos, lghtToVec3(p00), lghtToVec3(p01), lghtToVec3(p11), lghtToVec3(p10))
			b.nrm = append(b.nrm, lghtToVec3(n00), lghtToVec3(n01), lghtToVec3(n11), lghtToVec3(n10))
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

func (b *lghtMeshBuilder) addFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return lghtVecAdd(center, lghtRotEuler(lp, rx, ry, rz))
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		inBot0 := pt(innerR, -hh, a0)
		inBot1 := pt(innerR, -hh, a1)
		inTop0 := pt(innerR, hh, a0)
		inTop1 := pt(innerR, hh, a1)

		outBot0 := pt(outerR, -hh, a0)
		outBot1 := pt(outerR, -hh, a1)
		outTop0 := pt(outerR, hh, a0)
		outTop1 := pt(outerR, hh, a1)

		b.addQuad(inTop0, outTop0, outTop1, inTop1, 1.0)
		b.addQuad(outBot0, inBot0, inBot1, outBot1, 1.0)
		b.addQuad(outBot0, outBot1, outTop1, outTop0, 1.0)
		b.addQuad(inBot1, inBot0, inTop0, inTop1, 1.0)
	}
}

func (b *lghtMeshBuilder) scaleShift(sx, sy, sz, dy float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * sx)
		b.pos[i].Y = float32(float64(b.pos[i].Y)*sy + dy)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.nrm {
			n := lghtVecNorm([3]float64{
				float64(b.nrm[i].X) * invX,
				float64(b.nrm[i].Y) * invY,
				float64(b.nrm[i].Z) * invZ,
			})
			b.nrm[i] = lghtToVec3(n)
		}
	}
}

func (b *lghtMeshBuilder) appendFrom(src *lghtMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 || len(src.idx) == 0 {
		return
	}
	base := uint32(len(b.pos))
	for i := range src.pos {
		p := [3]float64{
			float64(src.pos[i].X) * scale,
			float64(src.pos[i].Y) * scale,
			float64(src.pos[i].Z) * scale,
		}
		pr := lghtVecAdd(offset, lghtRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.nrm[i].X),
			float64(src.nrm[i].Y),
			float64(src.nrm[i].Z),
		}
		nr := lghtVecNorm(lghtRotEuler(n, rx, ry, rz))
		b.pos = append(b.pos, lghtToVec3(pr))
		b.nrm = append(b.nrm, lghtToVec3(nr))
		b.uv = append(b.uv, src.uv[i])
	}
	for _, idx := range src.idx {
		b.idx = append(b.idx, base+idx)
	}
}

func lghtAppendSet(dst, src *lghtBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.allBuilders()
	srcAll := src.allBuilders()
	for i := range dstAll {
		dstAll[i].appendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func lghtSetBoundsY(bs *lghtBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.allBuilders() {
		for _, p := range b.pos {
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

// BuildLighthouse generates a deterministic procedural coastal lighthouse,
// Fresnel lens lantern room, or foghorn station prop asset aligned flush to y = 0
// with clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildLighthouse(opts LighthouseOptions) (*scenemodel.Built, LighthouseReport, error) {
	norm, err := lghtResolveOptions(opts)
	if err != nil {
		return nil, LighthouseReport{}, err
	}

	rng := lghtNewRNG(norm.seed)
	var bs lghtBuilderSet

	switch norm.preset {
	case LighthouseTypeBeaconTower:
		lghtBuildBeaconTower(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeFresnelLantern:
		lghtBuildFresnelLantern(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeFoghornShed:
		lghtBuildFoghornShed(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeKeeperDesk:
		lghtBuildKeeperDesk(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeLifeboatDavit:
		lghtBuildLifeboatDavit(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeMooringBollard:
		lghtBuildMooringBollard(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeChannelBuoy:
		lghtBuildChannelBuoy(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case LighthouseTypeCoastalStation:
		lghtBuildCoastalStation(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := lghtSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.allBuilders() {
		b.scaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type lghtSlot struct {
		name         string
		builder      *lghtMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []lghtSlot{
		{
			name:      "whitewash_masonry",
			builder:   &bs.whitewash,
			color:     math3d.Vec4{X: pal.whitewashRGB[0], Y: pal.whitewashRGB[1], Z: pal.whitewashRGB[2], W: 1.0},
			roughness: pal.whitewashRgh,
			metallic:  0.02,
		},
		{
			name:      "signal_red",
			builder:   &bs.signalRed,
			color:     math3d.Vec4{X: pal.signalRedRGB[0], Y: pal.signalRedRGB[1], Z: pal.signalRedRGB[2], W: 1.0},
			roughness: pal.signalRedRgh,
			metallic:  0.06,
		},
		{
			name:      "coastal_granite",
			builder:   &bs.granite,
			color:     math3d.Vec4{X: pal.graniteRGB[0], Y: pal.graniteRGB[1], Z: pal.graniteRGB[2], W: 1.0},
			roughness: pal.graniteRgh,
			metallic:  0.03,
		},
		{
			name:      "verdigris_copper",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: pal.copperRgh,
			metallic:  pal.copperMet,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRgh,
			metallic:  pal.brassMet,
		},
		{
			name:         "prism_glass",
			builder:      &bs.prismGlass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.36},
			roughness:    0.05,
			metallic:     0.06,
			transmission: 0.80,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "beacon_lamp",
			builder:   &bs.beaconLamp,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
			},
		},
		{
			name:      "cedar_shingle",
			builder:   &bs.cedar,
			color:     math3d.Vec4{X: pal.cedarRGB[0], Y: pal.cedarRGB[1], Z: pal.cedarRGB[2], W: 1.0},
			roughness: pal.cedarRgh,
			metallic:  0.02,
		},
		{
			name:      "rusted_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRgh,
			metallic:  pal.ironMet,
		},
		{
			name:      "nautical_chart",
			builder:   &bs.chart,
			color:     math3d.Vec4{X: pal.chartRGB[0], Y: pal.chartRGB[1], Z: pal.chartRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:        "beacon_glow",
			builder:     &bs.beaconGlow,
			color:       math3d.Vec4{X: pal.glowRGB[0], Y: pal.glowRGB[1], Z: pal.glowRGB[2], W: 0.42},
			roughness:   0.08,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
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
			return nil, LighthouseReport{}, fmt.Errorf("scene: lighthouse %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, LighthouseReport{}, fmt.Errorf("scene: lighthouse %q produced no geometry", norm.preset)
	}

	nodeName := "lighthouse_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, LighthouseReport{}, err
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

	report := LighthouseReport{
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
// Shared sub-component helpers (prefixed lght)
// -----------------------------------------------------------------------------

// lghtAddFresnelCore builds a detailed catadioptric Fresnel lens drum with brass
// prism frames, translucent stepped prism rings, bullseye flash panels, and a
// glowing incandescent beacon mantle at center yBase..yBase+drumH.
func lghtAddFresnelCore(bs *lghtBuilderSet, cx, yBase, cz, radius, drumH, yaw float64) {
	// Brass lower and upper collector rings.
	bs.brass.addFlatRing([3]float64{cx, yBase + 0.04, cz}, radius*0.62, radius*1.04, 0.06, 20, 0, yaw, 0)
	bs.brass.addFlatRing([3]float64{cx, yBase + drumH - 0.04, cz}, radius*0.62, radius*1.02, 0.055, 20, 0, yaw, 0)

	// Central incandescent mantle lamp and glowing optical aura.
	lampH := drumH * 0.44
	lampY := yBase + drumH*0.28
	bs.brass.addCylinder(cx, yBase+0.06, cz, radius*0.22, radius*0.18, drumH*0.22, 14, true, true)
	bs.beaconLamp.addCylinder(cx, lampY, cz, radius*0.17, radius*0.15, lampH, 16, true, true)
	bs.beaconLamp.addSphere([3]float64{cx, lampY + lampH, cz}, radius*0.15, radius*0.16, radius*0.15, 8, 14)
	bs.beaconGlow.addSphere([3]float64{cx, lampY + lampH*0.55, cz}, radius*0.44, lampH*0.72, radius*0.44, 8, 14)

	// Brass lamp chimney hood above the mantle.
	bs.brass.addCylinder(cx, lampY+lampH+0.04, cz, radius*0.20, radius*0.10, drumH*0.24, 12, false, true)

	// Translucent dioptric/catadioptric prism drum shell.
	bs.prismGlass.addCylinder(cx, yBase+0.06, cz, radius*0.95, radius*0.95, drumH-0.12, 24, false, false)

	// Concentric stepped catadioptric prism rings (upper and lower).
	ringCount := 5
	for i := range ringCount {
		t := float64(i) / float64(ringCount-1)
		ry := yBase + 0.10 + t*(drumH-0.20)
		// Slightly convex profile toward equator.
		bulge := 1.0 + 0.05*math.Sin(t*math.Pi)
		rRing := radius * 0.98 * bulge
		bs.prismGlass.addTorus([3]float64{cx, ry, cz}, rRing, radius*0.038, 22, 6, 0, yaw, 0)
		if i == 1 || i == 3 {
			bs.brass.addTorus([3]float64{cx, ry, cz}, rRing*1.02, radius*0.022, 22, 6, 0, yaw, 0)
		}
	}

	// 6 vertical brass structural ribs and bullseye flash lenses around the drum.
	panelCount := 6
	midY := yBase + drumH*0.50
	for i := range panelCount {
		ang := yaw + 2.0*math.Pi*float64(i)/float64(panelCount)
		px := cx + radius*1.02*math.Cos(ang)
		pz := cz + radius*1.02*math.Sin(ang)
		bs.brass.addCylinderBetween([3]float64{px, yBase + 0.04, pz}, [3]float64{px, yBase + drumH - 0.04, pz}, radius*0.028, radius*0.028, 6, true, true)

		// Bullseye flash lens centered between ribs.
		bAng := ang + math.Pi/float64(panelCount)
		bx := cx + radius*0.99*math.Cos(bAng)
		bz := cz + radius*0.99*math.Sin(bAng)
		bs.brass.addTorus([3]float64{bx, midY, bz}, radius*0.26, radius*0.026, 14, 6, math.Pi*0.5, -bAng+math.Pi*0.5, 0)
		bs.prismGlass.addSphere([3]float64{bx, midY, bz}, radius*0.18, radius*0.18, radius*0.18, 6, 10)
	}
}

// lghtAddWallLantern builds a small maritime brass bulkhead lantern with a glowing lamp.
func lghtAddWallLantern(bs *lghtBuilderSet, pos [3]float64, dir [3]float64, scale float64) {
	p := lghtVecAdd(pos, lghtVecScale(dir, 0.14*scale))
	bs.iron.addCylinderBetween(pos, p, 0.028*scale, 0.024*scale, 6, true, true)
	bs.brass.addCylinder(p[0], p[1]-0.16*scale, p[2], 0.09*scale, 0.11*scale, 0.04*scale, 10, true, true)
	bs.brass.addCylinder(p[0], p[1]+0.08*scale, p[2], 0.12*scale, 0.04*scale, 0.08*scale, 10, true, true)
	bs.beaconLamp.addCylinder(p[0], p[1]-0.12*scale, p[2], 0.065*scale, 0.065*scale, 0.20*scale, 10, true, true)
	bs.prismGlass.addCylinder(p[0], p[1]-0.12*scale, p[2], 0.085*scale, 0.085*scale, 0.20*scale, 10, false, false)
}

// -----------------------------------------------------------------------------
// 1. beacon-tower: Tapered coastal lighthouse tower with gallery & lantern room
// -----------------------------------------------------------------------------

func lghtBuildBeaconTower(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	baseR := min(w, d) * 0.44
	topR := baseR * 0.58
	plinthH := h * 0.09
	shaftH := h * 0.64
	galleryY := plinthH + shaftH
	lanternH := h * 0.15
	domeH := h * 0.12

	// 1. Stepped battered coastal granite foundation plinth.
	bs.granite.addCylinder(0, 0, 0, baseR*1.12, baseR*1.04, plinthH*0.55, 24, true, true)
	bs.granite.addCylinder(0, plinthH*0.55, 0, baseR*1.04, baseR*0.98, plinthH*0.45, 24, true, true)
	bs.granite.addTorus([3]float64{0, plinthH, 0}, baseR*0.99, 0.065, 24, 6, 0, 0, 0)

	// 2. Tapered cylindrical tower shaft with alternating daymark bands.
	bandCount := 5
	bandH := shaftH / float64(bandCount)
	for i := range bandCount {
		t0 := float64(i) / float64(bandCount)
		t1 := float64(i+1) / float64(bandCount)
		r0 := baseR*0.96*(1-t0) + topR*t0
		r1 := baseR*0.96*(1-t1) + topR*t1
		y0 := plinthH + float64(i)*bandH
		if i%2 == 1 {
			bs.signalRed.addCylinder(0, y0, 0, r0, r1, bandH, 28, false, false)
		} else {
			bs.whitewash.addCylinder(0, y0, 0, r0, r1, bandH, 28, false, false)
		}
	}

	// 3. Entrance doorway on +Z face with granite portal, steps, recessed cedar door & lintel.
	doorW := baseR * 0.50
	doorH := plinthH + shaftH*0.21
	doorZ := baseR * 0.92
	// Granite entrance steps.
	for step := range 3 {
		stH := plinthH * 0.34
		stD := 0.34 * float64(3-step)
		bs.granite.addBox(-doorW*0.72, float64(step)*stH, doorZ+0.02, doorW*0.72, float64(step+1)*stH, doorZ+0.12+stD)
	}
	// Portal jambs, threshold, and triangular pediment lintel.
	bs.granite.addBox(-doorW*0.64, plinthH, doorZ-0.16, -doorW*0.48, doorH, doorZ+0.24)
	bs.granite.addBox(doorW*0.48, plinthH, doorZ-0.16, doorW*0.64, doorH, doorZ+0.24)
	bs.granite.addBox(-doorW*0.72, doorH, doorZ-0.18, doorW*0.72, doorH+0.24, doorZ+0.30)
	bs.granite.addBox(-doorW*0.58, doorH+0.24, doorZ-0.14, doorW*0.58, doorH+0.40, doorZ+0.24)
	// Recessed weathered cedar door with brass handle and iron strap hinges.
	bs.cedar.addBox(-doorW*0.48, plinthH, doorZ-0.06, doorW*0.48, doorH, doorZ+0.10)
	bs.iron.addBox(-doorW*0.46, plinthH+0.35, doorZ+0.10, doorW*0.08, plinthH+0.44, doorZ+0.13)
	bs.iron.addBox(-doorW*0.46, doorH-0.46, doorZ+0.10, doorW*0.08, doorH-0.37, doorZ+0.13)
	bs.brass.addSphere([3]float64{doorW * 0.32, plinthH + (doorH-plinthH)*0.48, doorZ + 0.15}, 0.05, 0.05, 0.05, 6, 8)
	// Entrance bulkhead lamp.
	lghtAddWallLantern(bs, [3]float64{0, doorH + 0.56, doorZ + 0.14}, [3]float64{0, 0, 1}, 1.0)

	// 4. Spiral-staggered recessed slit windows climbing the tower shaft.
	winPhase := rng.rangeF(0, 0.35)
	for i := range 4 {
		ft := 0.28 + float64(i)*0.18
		wy := plinthH + shaftH*ft
		wr := baseR*0.96*(1-ft) + topR*ft
		ang := winPhase + float64(i)*1.38 + 0.75
		wx := (wr + 0.02) * math.Cos(ang)
		wz := (wr + 0.02) * math.Sin(ang)
		rotY := -ang + math.Pi*0.5
		// Granite window surround & sill.
		bs.granite.addOrientedBox([3]float64{wx, wy, wz}, 0.54, 0.92, 0.22, 0, rotY, 0)
		bs.granite.addOrientedBox([3]float64{wx, wy - 0.48, wz}, 0.64, 0.10, 0.30, 0, rotY, 0)
		// Glazed window pane and iron mullion cross.
		gx := (wr + 0.09) * math.Cos(ang)
		gz := (wr + 0.09) * math.Sin(ang)
		bs.prismGlass.addOrientedBox([3]float64{gx, wy, gz}, 0.36, 0.72, 0.06, 0, rotY, 0)
		bs.iron.addOrientedBox([3]float64{gx, wy, gz}, 0.04, 0.72, 0.09, 0, rotY, 0)
		bs.iron.addOrientedBox([3]float64{gx, wy, gz}, 0.36, 0.04, 0.09, 0, rotY, 0)
	}

	// 5. Corbeled granite gallery deck with stone brackets and iron safety railing.
	galleryR := topR * 1.44
	corbelH := h * 0.045
	bs.granite.addCylinder(0, galleryY-corbelH, 0, topR*1.02, galleryR*0.96, corbelH, 24, true, true)
	bs.granite.addCylinder(0, galleryY, 0, galleryR, galleryR, 0.24, 24, true, true)

	// Decorative granite corbel brackets under the gallery overhang.
	corbelCount := 16
	for i := range corbelCount {
		ang := 2.0 * math.Pi * float64(i) / float64(corbelCount)
		bx := (topR + galleryR) * 0.49 * math.Cos(ang)
		bz := (topR + galleryR) * 0.49 * math.Sin(ang)
		bs.granite.addOrientedBox([3]float64{bx, galleryY - corbelH*0.52, bz}, 0.14, corbelH*0.90, (galleryR-topR)*0.95, 0, -ang+math.Pi*0.5, 0)
	}

	// Iron gallery railing stanchions and top/mid handrails.
	railH := 1.05
	railY := galleryY + 0.24
	railR := galleryR - 0.10
	bs.iron.addTorus([3]float64{0, railY + railH, 0}, railR, 0.036, 28, 6, 0, 0, 0)
	bs.iron.addTorus([3]float64{0, railY + railH*0.52, 0}, railR, 0.024, 28, 6, 0, 0, 0)
	stanchions := 16
	for i := range stanchions {
		ang := 2.0 * math.Pi * float64(i) / float64(stanchions)
		sx := railR * math.Cos(ang)
		sz := railR * math.Sin(ang)
		bs.iron.addCylinder(sx, railY, sz, 0.030, 0.026, railH, 6, true, true)
	}

	// 6. Lantern room: red-painted iron parapet wall, glazed octagonal drum with diagonal astragals.
	parapetH := lanternH * 0.30
	lanternR := topR * 0.86
	bs.signalRed.addCylinder(0, railY, 0, lanternR*1.04, lanternR*1.02, parapetH, 16, true, true)
	bs.iron.addTorus([3]float64{0, railY + parapetH, 0}, lanternR*1.03, 0.045, 16, 6, 0, 0, 0)

	glassY := railY + parapetH
	glassH := lanternH * 0.70
	bs.prismGlass.addCylinder(0, glassY, 0, lanternR*0.94, lanternR*0.94, glassH, 16, false, false)

	// Diagonal helical iron astragal mullions around the lantern glazing.
	mullionCount := 12
	for i := range mullionCount {
		a0 := 2.0 * math.Pi * float64(i) / float64(mullionCount)
		a1 := a0 + 2.0*math.Pi/float64(mullionCount)
		p0 := [3]float64{lanternR * 0.98 * math.Cos(a0), glassY, lanternR * 0.98 * math.Sin(a0)}
		p1 := [3]float64{lanternR * 0.98 * math.Cos(a1), glassY + glassH, lanternR * 0.98 * math.Sin(a1)}
		p2 := [3]float64{lanternR * 0.98 * math.Cos(a1), glassY, lanternR * 0.98 * math.Sin(a1)}
		p3 := [3]float64{lanternR * 0.98 * math.Cos(a0), glassY + glassH, lanternR * 0.98 * math.Sin(a0)}
		bs.iron.addCylinderBetween(p0, p1, 0.026, 0.026, 6, true, true)
		bs.iron.addCylinderBetween(p2, p3, 0.020, 0.020, 6, true, true)
	}

	// Rotating Fresnel lens assembly inside the lantern room.
	lensYaw := rng.rangeF(0, 2.0*math.Pi)
	lghtAddFresnelCore(bs, 0, glassY+0.08, 0, lanternR*0.58, glassH-0.16, lensYaw)

	// 7. Verdigris copper cupola dome, cornice eaves, ventilator ball & lightning rod finial.
	domeY := glassY + glassH
	bs.iron.addCylinder(0, domeY, 0, lanternR*1.12, lanternR*1.04, 0.16, 16, true, true)
	bs.copper.addDome([3]float64{0, domeY + 0.14, 0}, lanternR*1.02, domeH*0.58, lanternR*1.02, 8, 20)
	// Raised copper dome ribs.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		pBot := [3]float64{lanternR * 1.01 * math.Cos(ang), domeY + 0.14, lanternR * 1.01 * math.Sin(ang)}
		pMid := [3]float64{lanternR * 0.72 * math.Cos(ang), domeY + 0.14 + domeH*0.42, lanternR * 0.72 * math.Sin(ang)}
		pTop := [3]float64{0, domeY + 0.14 + domeH*0.58, 0}
		bs.copper.addCylinderBetween(pBot, pMid, 0.028, 0.024, 6, true, true)
		bs.copper.addCylinderBetween(pMid, pTop, 0.024, 0.020, 6, true, true)
	}
	// Brass ventilator neck, copper ball, weathervane crossbar, and lightning spike.
	ventY := domeY + 0.14 + domeH*0.56
	bs.brass.addCylinder(0, ventY, 0, 0.18, 0.14, 0.26, 12, true, true)
	bs.copper.addSphere([3]float64{0, ventY + 0.42, 0}, 0.24, 0.22, 0.24, 8, 14)
	bs.brass.addCylinder(0, ventY+0.62, 0, 0.032, 0.012, domeH*0.44, 8, true, true)
	bs.brass.addCylinderBetween([3]float64{-0.42, ventY + 0.86, 0}, [3]float64{0.42, ventY + 0.86, 0}, 0.018, 0.018, 6, true, true)
}

// -----------------------------------------------------------------------------
// 2. fresnel-lantern: Standalone first-order Fresnel lens on watchroom pedestal
// -----------------------------------------------------------------------------

func lghtBuildFresnelLantern(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	baseR := min(w, d) * 0.46
	pedH := h * 0.40
	drumH := h * 0.46

	// 1. Octagonal granite watchroom floor plinth & cast-iron pedestal column.
	bs.granite.addCylinder(0, 0, 0, baseR, baseR*0.94, 0.18, 8, true, true)
	bs.iron.addCylinder(0, 0.18, 0, baseR*0.74, baseR*0.52, 0.22, 16, true, true)
	bs.iron.addCylinder(0, 0.40, 0, baseR*0.42, baseR*0.38, pedH-0.40, 16, true, true)

	// Cast-iron clockwork access door with brass latch on +Z face.
	bs.iron.addBox(-0.18, 0.48, baseR*0.34, 0.18, pedH-0.12, baseR*0.44)
	bs.brass.addBox(-0.14, 0.52, baseR*0.44, 0.14, pedH-0.16, baseR*0.46)
	bs.brass.addSphere([3]float64{0.09, 0.50 + (pedH-0.62)*0.5, baseR * 0.49}, 0.03, 0.03, 0.03, 6, 8)

	// Brass clockwork drive gear & governor wheel protruding at pedestal waist.
	bs.brass.addCylinderBetween([3]float64{0, pedH - 0.22, 0}, [3]float64{baseR * 0.56, pedH - 0.22, 0}, 0.04, 0.04, 8, true, true)
	bs.brass.addTorus([3]float64{baseR * 0.56, pedH - 0.22, 0}, 0.16, 0.022, 16, 6, 0, 0, math.Pi*0.5)

	// 2. Mercury float bath trough and brass rotating chariot turntable.
	bathY := pedH
	bs.iron.addCylinder(0, bathY, 0, baseR*0.82, baseR*0.88, 0.22, 24, true, true)
	bs.brass.addFlatRing([3]float64{0, bathY + 0.24, 0}, baseR*0.52, baseR*0.90, 0.07, 24, 0, 0, 0)
	// 8 brass guide rollers around the chariot rim.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		rx := baseR * 0.78 * math.Cos(ang)
		rz := baseR * 0.78 * math.Sin(ang)
		bs.brass.addCylinder(rx, bathY+0.26, rz, 0.055, 0.055, 0.08, 10, true, true)
	}

	// 3. First-order catadioptric Fresnel lens drum with seed-varied rotation.
	lensYaw := rng.rangeF(0, 2.0*math.Pi)
	lensY := bathY + 0.30
	lghtAddFresnelCore(bs, 0, lensY, 0, baseR*0.76, drumH, lensYaw)

	// 4. Upper brass spider crown, exhaust hood, and verdigris copper vent cap.
	topY := lensY + drumH
	for i := range 6 {
		ang := lensYaw + 2.0*math.Pi*float64(i)/6.0
		p0 := [3]float64{baseR * 0.74 * math.Cos(ang), topY - 0.02, baseR * 0.74 * math.Sin(ang)}
		p1 := [3]float64{0.16 * math.Cos(ang), topY + 0.24, 0.16 * math.Sin(ang)}
		bs.brass.addCylinderBetween(p0, p1, 0.024, 0.020, 6, true, true)
	}
	bs.copper.addCylinder(0, topY+0.18, 0, 0.22, 0.14, 0.22, 14, true, true)
	bs.copper.addDome([3]float64{0, topY + 0.38, 0}, 0.24, 0.14, 0.24, 6, 14)
	bs.brass.addSphere([3]float64{0, topY + 0.55, 0}, 0.05, 0.05, 0.05, 6, 8)
}

// -----------------------------------------------------------------------------
// 3. foghorn-shed: Coastal fog signal house with twin brass diaphone trumpets
// -----------------------------------------------------------------------------

func lghtBuildFoghornShed(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.36
	wallH := h * 0.54
	eaveY := plinthH + wallH
	ridgeY := h * 0.94

	// 1. Dressed coastal granite foundation slab.
	bs.granite.addBox(-hw*1.04, 0, -hd*1.04, hw*1.04, plinthH, hd*1.04)

	// 2. Weathered cedar-shingle walls with whitewash corner boards & cornice trim.
	bs.cedar.addBox(-hw*0.96, plinthH, -hd*0.96, hw*0.96, eaveY, hd*0.96)
	cornerW := 0.14
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw*0.96 - cornerW*0.3)
			cz := sz * (hd*0.96 - cornerW*0.3)
			bs.whitewash.addBox(cx-cornerW, plinthH, cz-cornerW, cx+cornerW, eaveY+0.04, cz+cornerW)
		}
	}
	// Horizontal eave trim fascia.
	bs.whitewash.addBox(-hw*1.02, eaveY-0.10, -hd*1.02, hw*1.02, eaveY+0.06, hd*1.02)

	// 3. Gable end walls (front +Z and rear -Z) and pitched shingle roof.
	gableSteps := 7
	for i := range gableSteps {
		t0 := float64(i) / float64(gableSteps)
		t1 := float64(i+1) / float64(gableSteps)
		y0 := eaveY + t0*(ridgeY-eaveY)
		y1 := eaveY + t1*(ridgeY-eaveY)
		spanX := hw * 0.96 * (1.0 - t0*0.94)
		bs.cedar.addBox(-spanX, y0, -hd*0.96, spanX, y1, hd*0.96)
	}
	// Pitched roof slopes with overhang.
	roofRise := ridgeY - eaveY
	roofRun := hw * 1.12
	roofAngle := math.Atan2(roofRise, roofRun)
	slopeLen := math.Sqrt(roofRise*roofRise+roofRun*roofRun) + 0.14
	midRoofY := eaveY + roofRise*0.52
	midRoofX := roofRun * 0.50
	bs.signalRed.addOrientedBox([3]float64{-midRoofX, midRoofY, 0}, slopeLen, 0.14, d*1.12, 0, 0, roofAngle)
	bs.signalRed.addOrientedBox([3]float64{midRoofX, midRoofY, 0}, slopeLen, 0.14, d*1.12, 0, 0, -roofAngle)
	// Verdigris copper ridge cap and compressor exhaust flue stack.
	bs.copper.addBox(-0.10, ridgeY-0.02, -hd*1.12, 0.10, ridgeY+0.14, hd*1.12)
	stackZ := -hd * 0.42
	bs.iron.addCylinder(hw*0.32, eaveY+0.30, stackZ, 0.14, 0.12, h*0.36, 12, true, true)
	bs.copper.addCylinder(hw*0.32, eaveY+0.30+h*0.34, stackZ, 0.22, 0.04, 0.14, 12, true, true)

	// 4. Twin massive brass diaphone foghorn trumpets projecting from seaward (+Z) gable.
	hornY := eaveY + (ridgeY-eaveY)*0.42
	hornSpread := hw * 0.34
	hornTilt := rng.rangeF(-0.04, 0.04)
	for _, side := range []float64{-1, 1} {
		hx := side * hornSpread
		pBack := [3]float64{hx, hornY, hd*0.94 - 0.15}
		pMid := [3]float64{hx, hornY + hornTilt, hd*0.94 + 0.55}
		pMouth := [3]float64{hx, hornY + hornTilt*1.6, hd*0.94 + 1.15}
		// Iron mounting collar plate on gable.
		bs.iron.addBox(hx-0.22, hornY-0.22, hd*0.94, hx+0.22, hornY+0.22, hd*1.02)
		// Brass resonator throat & flared exponential bell.
		bs.brass.addCylinderBetween(pBack, pMid, 0.12, 0.20, 14, true, false)
		bs.brass.addCylinderBetween(pMid, pMouth, 0.20, 0.44, 16, false, false)
		bs.brass.addTorus(pMouth, 0.44, 0.036, 18, 6, math.Pi*0.5, 0, 0)
		// Diagonal iron brace strut supporting horn bell.
		bs.iron.addCylinderBetween([3]float64{hx, hornY - 0.52, hd * 0.96}, [3]float64{hx, hornY - 0.14, hd*0.94 + 0.62}, 0.028, 0.024, 6, true, true)
	}

	// 5. Heavy double entry doors on +Z wall beneath the foghorns & glowing bulkhead lamp.
	doorW := w * 0.36
	doorH := wallH * 0.78
	bs.whitewash.addBox(-doorW*0.58, plinthH, hd*0.94, doorW*0.58, plinthH+doorH+0.12, hd*1.01)
	bs.signalRed.addBox(-doorW*0.48, plinthH, hd*0.96, -0.02, plinthH+doorH, hd*1.03)
	bs.signalRed.addBox(0.02, plinthH, hd*0.96, doorW*0.48, plinthH+doorH, hd*1.03)
	bs.iron.addBox(-doorW*0.46, plinthH+0.32, hd*1.03, -doorW*0.14, plinthH+0.39, hd*1.05)
	bs.iron.addBox(doorW*0.14, plinthH+0.32, hd*1.03, doorW*0.46, plinthH+0.39, hd*1.05)
	bs.brass.addSphere([3]float64{-0.08, plinthH + doorH*0.48, hd * 1.06}, 0.036, 0.036, 0.036, 6, 8)
	bs.brass.addSphere([3]float64{0.08, plinthH + doorH*0.48, hd * 1.06}, 0.036, 0.036, 0.036, 6, 8)
	lghtAddWallLantern(bs, [3]float64{doorW*0.58 + 0.24, plinthH + doorH*0.82, hd * 0.96}, [3]float64{0, 0, 1}, 0.95)

	// 6. Side casement windows on -X wall and exterior compressed-air tank on +X wall.
	for _, wz := range []float64{-hd * 0.42, hd * 0.38} {
		bs.whitewash.addBox(-hw*1.02, plinthH+0.78, wz-0.44, -hw*0.94, plinthH+1.66, wz+0.44)
		bs.prismGlass.addBox(-hw*1.01, plinthH+0.88, wz-0.34, -hw*0.97, plinthH+1.56, wz+0.34)
		bs.whitewash.addBox(-hw*1.03, plinthH+1.20, wz-0.36, -hw*0.99, plinthH+1.24, wz+0.36)
		bs.whitewash.addBox(-hw*1.03, plinthH+0.88, wz-0.02, -hw*0.99, plinthH+1.56, wz+0.02)
	}
	// Exterior horizontal iron compressed-air receiver tank on +X cradles.
	tankX := hw + 0.42
	tankY := plinthH + 0.56
	bs.granite.addBox(tankX-0.32, 0, -0.78, tankX+0.32, plinthH+0.26, -0.58)
	bs.granite.addBox(tankX-0.32, 0, 0.58, tankX+0.32, plinthH+0.26, 0.78)
	bs.iron.addCylinderBetween([3]float64{tankX, tankY, -1.05}, [3]float64{tankX, tankY, 1.05}, 0.34, 0.34, 16, true, true)
	bs.iron.addSphere([3]float64{tankX, tankY, -1.05}, 0.34, 0.34, 0.22, 8, 14)
	bs.iron.addSphere([3]float64{tankX, tankY, 1.05}, 0.34, 0.34, 0.22, 8, 14)
	// Brass manifold pipe & pressure gauge connecting tank into the foghorn house.
	bs.brass.addCylinderBetween([3]float64{tankX, tankY + 0.32, 0}, [3]float64{tankX, tankY + 0.72, 0}, 0.045, 0.045, 8, true, true)
	bs.brass.addCylinderBetween([3]float64{tankX, tankY + 0.72, 0}, [3]float64{hw * 0.96, tankY + 0.72, 0}, 0.045, 0.045, 8, true, true)
	bs.brass.addCylinder(tankX, tankY+0.72, 0, 0.09, 0.09, 0.05, 12, true, true)
}

// -----------------------------------------------------------------------------
// 4. keeper-desk: Maritime keeper's watch-room chart desk, chronometer & oil lamp
// -----------------------------------------------------------------------------

func lghtBuildKeeperDesk(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	hw, hd := w*0.5, d*0.5
	deskH := h * 0.54

	// 1. Twin pedestal drawer cabinets & knee-well back modesty panel.
	pedW := w * 0.26
	for _, side := range []float64{-1, 1} {
		x0 := side*(hw-pedW) - pedW*0.0
		x1 := side * hw
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Base plinth & cabinet carcass.
		bs.cedar.addBox(x0-0.02, 0, -hd*0.86, x1+0.02, 0.08, hd*0.86)
		bs.cedar.addBox(x0, 0.08, -hd*0.82, x1, deskH-0.06, hd*0.82)
		// 3 recessed drawer fronts with brass cup pulls.
		drawerSpan := (deskH - 0.18) / 3.0
		for di := range 3 {
			dy0 := 0.11 + float64(di)*drawerSpan
			dy1 := dy0 + drawerSpan - 0.03
			bs.cedar.addBox(x0+0.03, dy0, hd*0.82, x1-0.03, dy1, hd*0.85)
			cx := 0.5 * (x0 + x1)
			cy := 0.5 * (dy0 + dy1)
			bs.brass.addBox(cx-0.06, cy-0.015, hd*0.85, cx+0.06, cy+0.015, hd*0.88)
		}
	}
	// Rear modesty panel.
	bs.cedar.addBox(-hw+pedW, 0.12, -hd*0.78, hw-pedW, deskH-0.06, -hd*0.72)

	// 2. Desktop slab with brass corner guards.
	bs.cedar.addBox(-hw*1.04, deskH-0.06, -hd*0.92, hw*1.04, deskH, hd*0.92)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.addBox(sx*hw*1.04-0.04, deskH-0.065, sz*hd*0.92-0.04, sx*hw*1.04+0.04, deskH+0.006, sz*hd*0.92+0.04)
		}
	}

	// 3. Rear pigeonhole organizer hutch & brass ship's barometer.
	hutchH := h * 0.34
	hutchD := d * 0.28
	hutchZ0 := -hd * 0.88
	hutchZ1 := hutchZ0 + hutchD
	bs.cedar.addBox(-hw*0.98, deskH, hutchZ0, hw*0.98, deskH+hutchH, hutchZ0+0.04)
	bs.cedar.addBox(-hw*0.98, deskH+hutchH-0.04, hutchZ0, hw*0.98, deskH+hutchH+0.02, hutchZ1+0.03)
	for _, sx := range []float64{-1, 1} {
		bs.cedar.addBox(sx*hw*0.96-0.025, deskH, hutchZ0, sx*hw*0.96+0.025, deskH+hutchH, hutchZ1)
	}
	// Vertical cubby dividers and rolled parchment charts tucked inside.
	cubbies := 5
	cubbyW := (w * 0.92) / float64(cubbies)
	for i := 1; i < cubbies; i++ {
		dx := -hw*0.92 + float64(i)*cubbyW
		bs.cedar.addBox(dx-0.015, deskH, hutchZ0+0.04, dx+0.015, deskH+hutchH-0.04, hutchZ1-0.02)
	}
	// Rolled nautical charts & signal log binders in cubbies.
	for i := range 3 {
		rx := -hw*0.72 + float64(i)*0.11
		bs.chart.addCylinderBetween([3]float64{rx, deskH + 0.05, hutchZ0 + 0.06}, [3]float64{rx, deskH + 0.05, hutchZ1 + 0.06}, 0.032, 0.032, 10, true, true)
	}
	bs.signalRed.addBox(hw*0.42, deskH+0.01, hutchZ0+0.05, hw*0.50, deskH+0.26, hutchZ1-0.02)
	bs.signalRed.addBox(hw*0.52, deskH+0.01, hutchZ0+0.05, hw*0.59, deskH+0.24, hutchZ1-0.02)
	// Brass barometer mounted on center hutch backboard.
	bs.brass.addCylinderBetween([3]float64{0, deskH + hutchH*0.55, hutchZ0 + 0.04}, [3]float64{0, deskH + hutchH*0.55, hutchZ0 + 0.11}, 0.11, 0.10, 14, true, true)
	bs.chart.addCylinderBetween([3]float64{0, deskH + hutchH*0.55, hutchZ0 + 0.11}, [3]float64{0, deskH + hutchH*0.55, hutchZ0 + 0.12}, 0.085, 0.085, 14, true, true)

	// 4. Unrolled nautical chart, brass chart weights, parallel ruler & open keeper's logbook.
	chartYaw := rng.rangeF(-0.14, 0.14)
	bs.chart.addOrientedBox([3]float64{-0.10, deskH + 0.008, 0.12}, 0.84, 0.012, 0.52, 0, chartYaw, 0)
	// Rolled chart ends.
	bs.chart.addCylinderBetween(
		lghtVecAdd([3]float64{-0.10, deskH + 0.028, 0.12}, lghtRotEuler([3]float64{-0.42, 0, -0.25}, 0, chartYaw, 0)),
		lghtVecAdd([3]float64{-0.10, deskH + 0.028, 0.12}, lghtRotEuler([3]float64{-0.42, 0, 0.25}, 0, chartYaw, 0)),
		0.026, 0.026, 10, true, true,
	)
	// Brass divider / chronometer box on left corner.
	bs.brass.addCylinder(-hw*0.72, deskH, 0.18, 0.085, 0.085, 0.075, 14, true, true)
	bs.prismGlass.addCylinder(-hw*0.72, deskH+0.075, 0.18, 0.072, 0.072, 0.015, 14, true, true)
	// Open red-bound keeper's logbook on right side.
	bs.signalRed.addOrientedBox([3]float64{0.46, deskH + 0.018, 0.16}, 0.34, 0.024, 0.24, 0, -0.18, 0)
	bs.chart.addOrientedBox([3]float64{0.46, deskH + 0.032, 0.16}, 0.31, 0.012, 0.21, 0, -0.18, 0)

	// 5. Tall brass kerosene watch lamp with warm emissive flame & glass chimney.
	lampX, lampZ := hw*0.68, -0.10
	bs.brass.addCylinder(lampX, deskH, lampZ, 0.11, 0.07, 0.06, 14, true, true)
	bs.brass.addCylinder(lampX, deskH+0.06, lampZ, 0.095, 0.085, 0.12, 14, true, true)
	bs.brass.addCylinder(lampX, deskH+0.18, lampZ, 0.055, 0.045, 0.05, 12, true, true)
	bs.beaconLamp.addSphere([3]float64{lampX, deskH + 0.28, lampZ}, 0.042, 0.068, 0.042, 8, 12)
	bs.beaconGlow.addSphere([3]float64{lampX, deskH + 0.29, lampZ}, 0.09, 0.11, 0.09, 6, 10)
	bs.prismGlass.addCylinder(lampX, deskH+0.22, lampZ, 0.068, 0.052, 0.22, 14, false, false)

	// 6. Tucked wooden captain's watch stool in front of the knee-well.
	stoolZ := hd * 0.56
	stoolH := deskH * 0.58
	bs.cedar.addCylinder(0, stoolH-0.04, stoolZ, 0.21, 0.21, 0.045, 16, true, true)
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		pTop := [3]float64{0.13 * math.Cos(ang), stoolH - 0.04, stoolZ + 0.13*math.Sin(ang)}
		pBot := [3]float64{0.20 * math.Cos(ang), 0, stoolZ + 0.20*math.Sin(ang)}
		bs.cedar.addCylinderBetween(pBot, pTop, 0.022, 0.025, 8, true, true)
	}
	bs.iron.addTorus([3]float64{0, stoolH * 0.34, stoolZ}, 0.17, 0.014, 16, 6, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// 5. lifeboat-davit: Coastal rescue lifeboat davit crane with suspended boat
// -----------------------------------------------------------------------------

func lghtBuildLifeboatDavit(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	spanX := w * 0.36
	pierH := 0.32
	armZBack := -d * 0.34
	armZTip := d * 0.24
	armTopY := h * 0.94

	// 1. Coastal granite quay footing block with iron anchor plates.
	bs.granite.addBox(-w*0.50, 0, -d*0.50, w*0.50, pierH, armZBack+0.44)

	// 2. Twin curved swan-neck cast-iron davit arms.
	for _, side := range []float64{-1, 1} {
		ax := side * spanX
		// Bolted iron base flange.
		bs.iron.addCylinder(ax, pierH, armZBack, 0.26, 0.22, 0.10, 12, true, true)
		// Multi-segment curved swan-neck boom rising and curving seaward (+Z).
		pts := [][3]float64{
			{ax, pierH + 0.08, armZBack},
			{ax, pierH + h*0.36, armZBack + 0.04},
			{ax, pierH + h*0.64, armZBack + 0.24},
			{ax, armTopY, armZBack + 0.68},
			{ax, armTopY - 0.06, armZTip},
		}
		for i := 0; i < len(pts)-1; i++ {
			r0 := 0.11 - float64(i)*0.012
			r1 := 0.11 - float64(i+1)*0.012
			bs.iron.addCylinderBetween(pts[i], pts[i+1], r0, r1, 10, true, true)
			bs.iron.addSphere(pts[i+1], r1*1.04, r1*1.04, r1*1.04, 6, 8)
		}
		// Diagonal gusset knee brace.
		bs.iron.addCylinderBetween([3]float64{ax, pierH + 0.14, armZBack + 0.26}, [3]float64{ax, pierH + h*0.34, armZBack + 0.04}, 0.045, 0.040, 8, true, true)

		// Hand-cranked winch drum & brass gear on the inner side of each davit post.
		winchY := pierH + 0.95
		bs.iron.addCylinderBetween([3]float64{ax - side*0.24, winchY, armZBack + 0.12}, [3]float64{ax + side*0.06, winchY, armZBack + 0.12}, 0.12, 0.12, 12, true, true)
		bs.brass.addCylinderBetween([3]float64{ax - side*0.26, winchY, armZBack + 0.12}, [3]float64{ax - side*0.22, winchY, armZBack + 0.12}, 0.17, 0.17, 14, true, true)
		// Hanging block-and-tackle falls down to the lifeboat hooks.
		bs.iron.addCylinderBetween([3]float64{ax, armTopY - 0.08, armZTip}, [3]float64{ax, pierH + 1.55, armZTip}, 0.022, 0.022, 6, true, true)
		bs.brass.addBox(ax-0.06, pierH+1.44, armZTip-0.06, ax+0.06, pierH+1.62, armZTip+0.06)
	}

	// Horizontal steel tie-beam joining the two davit arms.
	bs.iron.addCylinderBetween([3]float64{-spanX, armTopY - 0.16, armZBack + 0.56}, [3]float64{spanX, armTopY - 0.16, armZBack + 0.56}, 0.055, 0.055, 8, true, true)

	// Glowing rescue-station bulkhead beacon lantern on the +X davit post.
	lghtAddWallLantern(bs, [3]float64{spanX, pierH + h*0.54, armZBack + 0.14}, [3]float64{0, 0, 1}, 1.10)

	// 3. Suspended clinker-built coastal rescue lifeboat hanging from the tackle falls.
	boatY := pierH + 0.72
	boatZ := armZTip
	boatHalfL := spanX * 1.18
	boatHalfW := 0.58
	boatH := 0.64
	sway := rng.rangeF(-0.04, 0.04)

	// Tapered double-ended hull built from longitudinal station slices.
	stations := 8
	for i := range stations {
		t0 := float64(i) / float64(stations)
		t1 := float64(i+1) / float64(stations)
		x0 := -boatHalfL + t0*2.0*boatHalfL
		x1 := -boatHalfL + t1*2.0*boatHalfL
		w0 := boatHalfW * math.Sin(t0*math.Pi)
		w1 := boatHalfW * math.Sin(t1*math.Pi)
		kw0 := w0 * 0.42
		kw1 := w1 * 0.42
		sheer0 := 0.12 * math.Pow(2*t0-1, 2)
		sheer1 := 0.12 * math.Pow(2*t1-1, 2)

		// Whitewashed lower hull planking & signal-red upper sheer strake.
		for _, side := range []float64{-1, 1} {
			pK0 := [3]float64{x0, boatY, boatZ + side*kw0*0.2}
			pK1 := [3]float64{x1, boatY, boatZ + side*kw1*0.2}
			pC0 := [3]float64{x0, boatY + boatH*0.54 + sheer0*0.4, boatZ + side*w0*0.92}
			pC1 := [3]float64{x1, boatY + boatH*0.54 + sheer1*0.4, boatZ + side*w1*0.92}
			pG0 := [3]float64{x0, boatY + boatH + sheer0, boatZ + side*w0}
			pG1 := [3]float64{x1, boatY + boatH + sheer1, boatZ + side*w1}
			if side > 0 {
				bs.whitewash.addQuad(pK0, pK1, pC1, pC0, 1.0)
				bs.signalRed.addQuad(pC0, pC1, pG1, pG0, 1.0)
			} else {
				bs.whitewash.addQuad(pK1, pK0, pC0, pC1, 1.0)
				bs.signalRed.addQuad(pC1, pC0, pG0, pG1, 1.0)
			}
		}
		// Hull bottom keel floor.
		bs.whitewash.addQuad(
			[3]float64{x0, boatY, boatZ - kw0*0.2},
			[3]float64{x1, boatY, boatZ - kw1*0.2},
			[3]float64{x1, boatY, boatZ + kw1*0.2},
			[3]float64{x0, boatY, boatZ + kw0*0.2},
			1.0,
		)
	}
	// Timber keel bar, interior rowing thwarts, and stowed oars.
	bs.cedar.addBox(-boatHalfL*0.88, boatY-0.06, boatZ-0.04, boatHalfL*0.88, boatY+0.02, boatZ+0.04)
	for _, tx := range []float64{-boatHalfL * 0.45, 0, boatHalfL * 0.45} {
		bs.cedar.addBox(tx-0.12, boatY+boatH*0.64, boatZ-boatHalfW*0.78, tx+0.12, boatY+boatH*0.70, boatZ+boatHalfW*0.78)
	}
	bs.cedar.addCylinderBetween([3]float64{-boatHalfL * 0.72, boatY + boatH*0.76, boatZ - 0.16}, [3]float64{boatHalfL * 0.68, boatY + boatH*0.76, boatZ - 0.10 + sway}, 0.024, 0.020, 6, true, true)
	bs.cedar.addCylinderBetween([3]float64{-boatHalfL * 0.68, boatY + boatH*0.76, boatZ + 0.14}, [3]float64{boatHalfL * 0.72, boatY + boatH*0.76, boatZ + 0.18 - sway}, 0.024, 0.020, 6, true, true)

	// Signal-red rescue lifebuoy ring hung on the bow side.
	bs.signalRed.addTorus([3]float64{0, boatY + boatH*0.58, boatZ + boatHalfW + 0.05}, 0.20, 0.052, 16, 6, math.Pi*0.5, 0, 0)
	bs.whitewash.addBox(-0.25, boatY+boatH*0.55, boatZ+boatHalfW+0.02, -0.15, boatY+boatH*0.61, boatZ+boatHalfW+0.09)
	bs.whitewash.addBox(0.15, boatY+boatH*0.55, boatZ+boatHalfW+0.02, 0.25, boatY+boatH*0.61, boatZ+boatHalfW+0.09)
}

// -----------------------------------------------------------------------------
// 6. mooring-bollard: Salt-rusted cast-iron quay bollard, coiled rope & dock lamp
// -----------------------------------------------------------------------------

func lghtBuildMooringBollard(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.22

	// 1. Chamfered coastal granite pier coping slab with iron edge band.
	bs.granite.addBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.iron.addBox(-hw*1.01, plinthH-0.06, hd*0.95, hw*1.01, plinthH+0.01, hd*1.01)

	// 2. Heavy salt-rusted cast-iron mooring bollard with bolted baseplate & flared mushroom cap.
	bolH := h * 0.68
	bs.iron.addCylinder(-0.08, plinthH, -0.04, 0.30, 0.28, 0.06, 16, true, true)
	// 6 hex anchor bolts around baseplate.
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		bx := -0.08 + 0.23*math.Cos(ang)
		bz := -0.04 + 0.23*math.Sin(ang)
		bs.iron.addCylinder(bx, plinthH+0.06, bz, 0.028, 0.028, 0.03, 6, true, true)
	}
	// Slightly waisted bollard trunk, flared cap, and retaining horn cleat.
	bs.iron.addCylinder(-0.08, plinthH+0.06, -0.04, 0.20, 0.17, bolH*0.35, 18, true, true)
	bs.iron.addCylinder(-0.08, plinthH+0.06+bolH*0.35, -0.04, 0.17, 0.22, bolH*0.42, 18, true, true)
	bs.iron.addCylinder(-0.08, plinthH+0.06+bolH*0.77, -0.04, 0.26, 0.24, bolH*0.18, 18, true, true)
	bs.iron.addDome([3]float64{-0.08, plinthH + 0.06 + bolH*0.95, -0.04}, 0.24, 0.08, 0.24, 5, 16)
	// Side mooring cleat horn.
	bs.iron.addCylinderBetween([3]float64{-0.08, plinthH + bolH*0.66, -0.04}, [3]float64{-0.36, plinthH + bolH*0.72, -0.04}, 0.055, 0.042, 10, true, true)

	// 3. Coiled hemp mooring hawser wrapped around bollard waist & coiled on granite slab.
	ropePhase := rng.rangeF(0, 2.0*math.Pi)
	for i := range 3 {
		ry := plinthH + 0.16 + float64(i)*0.075
		bs.chart.addTorus([3]float64{-0.08, ry, -0.04}, 0.215, 0.036, 20, 6, 0, ropePhase, 0)
	}
	// Secondary flat coil of rope resting beside the bollard.
	coilX, coilZ := 0.34, 0.24
	for i := range 3 {
		rCoil := 0.11 + float64(i)*0.065
		bs.chart.addTorus([3]float64{coilX, plinthH + 0.032, coilZ}, rCoil, 0.030, 18, 6, 0, ropePhase, 0)
	}
	// Heavy rusted iron mooring chain links draped toward the quay edge.
	for i := range 5 {
		t := float64(i) / 4.0
		lx := -0.08 - 0.18 - t*0.34
		lz := -0.04 + t*0.54
		rx := 0.0
		if i%2 == 1 {
			rx = math.Pi * 0.5
		}
		bs.iron.addTorus([3]float64{lx, plinthH + 0.038, lz}, 0.052, 0.016, 10, 5, rx, 0.4, 0)
	}

	// 4. Low brass & iron dockside guide lantern beside the bollard.
	lampX, lampZ := 0.38, -0.32
	lampH := h * 0.58
	bs.iron.addCylinder(lampX, plinthH, lampZ, 0.11, 0.08, lampH*0.62, 10, true, true)
	bs.brass.addCylinder(lampX, plinthH+lampH*0.62, lampZ, 0.10, 0.10, 0.04, 10, true, true)
	bs.beaconLamp.addCylinder(lampX, plinthH+lampH*0.66, lampZ, 0.065, 0.065, 0.16, 10, true, true)
	bs.prismGlass.addCylinder(lampX, plinthH+lampH*0.66, lampZ, 0.088, 0.088, 0.16, 10, false, false)
	bs.copper.addDome([3]float64{lampX, plinthH + lampH*0.82, lampZ}, 0.11, 0.08, 0.11, 5, 10)
}

// -----------------------------------------------------------------------------
// 7. channel-buoy: Floating maritime bell & lighted channel navigation buoy
// -----------------------------------------------------------------------------

func lghtBuildChannelBuoy(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	hullR := min(w, d) * 0.46
	skirtH := h * 0.14
	hullH := h * 0.24
	towerBaseY := skirtH + hullH
	towerH := h * 0.46
	lanternY := towerBaseY + towerH

	// 1. Submerged counterweight ring & riveted steel lower ballast cone.
	bs.iron.addTorus([3]float64{0, 0.06, 0}, hullR*0.42, 0.06, 20, 6, 0, 0, 0)
	bs.iron.addCylinder(0, 0.08, 0, hullR*0.46, hullR*0.92, skirtH, 22, true, true)

	// 2. Wide painted steel float drum with waterline fender & riveted deck ring.
	bs.signalRed.addCylinder(0, skirtH+0.08, 0, hullR, hullR*0.96, hullH*0.65, 24, true, true)
	bs.whitewash.addCylinder(0, skirtH+0.08+hullH*0.65, 0, hullR*0.96, hullR*0.86, hullH*0.35, 24, true, true)
	bs.iron.addTorus([3]float64{0, skirtH + 0.08 + hullH*0.18, 0}, hullR*1.02, 0.06, 24, 6, 0, 0, 0)
	// Mooring pad-eyes around deck edge.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		px := hullR * 0.88 * math.Cos(ang)
		pz := hullR * 0.88 * math.Sin(ang)
		bs.iron.addTorus([3]float64{px, towerBaseY + 0.08, pz}, 0.08, 0.022, 10, 5, math.Pi*0.5, -ang, 0)
	}

	// 3. Tapered 4-leg open lattice steel superstructure tower with X-bracing.
	yaw := rng.rangeF(0, 0.6)
	botR := hullR * 0.64
	topR := hullR * 0.26
	tiers := 3
	for i := range 4 {
		ang := yaw + math.Pi*0.25 + float64(i)*math.Pi*0.5
		p0 := [3]float64{botR * math.Cos(ang), towerBaseY + 0.04, botR * math.Sin(ang)}
		p1 := [3]float64{topR * math.Cos(ang), lanternY, topR * math.Sin(ang)}
		bs.signalRed.addCylinderBetween(p0, p1, 0.048, 0.036, 8, true, true)
	}
	for tier := range tiers {
		t0 := float64(tier) / float64(tiers)
		t1 := float64(tier+1) / float64(tiers)
		y0 := towerBaseY + 0.04 + t0*(towerH-0.04)
		y1 := towerBaseY + 0.04 + t1*(towerH-0.04)
		r0 := botR*(1-t0) + topR*t0
		r1 := botR*(1-t1) + topR*t1
		for i := range 4 {
			a0 := yaw + math.Pi*0.25 + float64(i)*math.Pi*0.5
			a1 := yaw + math.Pi*0.25 + float64((i+1)%4)*math.Pi*0.5
			c00 := [3]float64{r0 * math.Cos(a0), y0, r0 * math.Sin(a0)}
			c10 := [3]float64{r0 * math.Cos(a1), y0, r0 * math.Sin(a1)}
			c11 := [3]float64{r1 * math.Cos(a1), y1, r1 * math.Sin(a1)}
			c01 := [3]float64{r1 * math.Cos(a0), y1, r1 * math.Sin(a0)}
			bs.iron.addCylinderBetween(c00, c10, 0.026, 0.026, 6, true, true)
			bs.iron.addCylinderBetween(c00, c11, 0.020, 0.020, 6, true, true)
			bs.iron.addCylinderBetween(c10, c01, 0.020, 0.020, 6, true, true)
		}
	}

	// 4. Suspended bronze fog bell with 4 exterior striker hammers inside the lower cage.
	bellY := towerBaseY + towerH*0.22
	bs.brass.addCylinder(0, bellY, 0, 0.28, 0.16, 0.34, 16, false, true)
	bs.brass.addDome([3]float64{0, bellY + 0.34, 0}, 0.16, 0.10, 0.16, 5, 14)
	bs.iron.addCylinder(0, bellY+0.44, 0, 0.03, 0.03, 0.24, 6, true, true)
	for i := range 4 {
		ang := yaw + float64(i)*math.Pi*0.5
		pArm := [3]float64{0.34 * math.Cos(ang), bellY + 0.10, 0.34 * math.Sin(ang)}
		bs.iron.addSphere(pArm, 0.055, 0.055, 0.055, 6, 8)
	}

	// 5. Octagonal radar reflector daymark vanes near the upper lattice.
	refY := towerBaseY + towerH*0.74
	bs.whitewash.addOrientedBox([3]float64{0, refY, 0}, 0.52, 0.42, 0.03, 0, yaw, 0)
	bs.whitewash.addOrientedBox([3]float64{0, refY, 0}, 0.03, 0.42, 0.52, 0, yaw, 0)

	// 6. Top lantern deck, protective brass bird-cage, Fresnel lens & glowing beacon lamp.
	bs.iron.addCylinder(0, lanternY, 0, topR*1.24, topR*1.18, 0.10, 14, true, true)
	bs.brass.addCylinder(0, lanternY+0.10, 0, 0.22, 0.20, 0.08, 14, true, true)
	bs.beaconLamp.addCylinder(0, lanternY+0.18, 0, 0.12, 0.11, 0.28, 12, true, true)
	bs.beaconGlow.addSphere([3]float64{0, lanternY + 0.32, 0}, 0.22, 0.22, 0.22, 6, 10)
	bs.prismGlass.addCylinder(0, lanternY+0.18, 0, 0.19, 0.19, 0.30, 16, false, false)
	bs.copper.addDome([3]float64{0, lanternY + 0.48, 0}, 0.23, 0.14, 0.23, 6, 14)
	bs.brass.addCylinder(0, lanternY+0.62, 0, 0.020, 0.008, 0.22, 6, true, true)
	// Protective guard hoops around the top beacon.
	for i := range 4 {
		ang := yaw + float64(i)*math.Pi*0.5
		p0 := [3]float64{0.24 * math.Cos(ang), lanternY + 0.10, 0.24 * math.Sin(ang)}
		p1 := [3]float64{0.24 * math.Cos(ang), lanternY + 0.54, 0.24 * math.Sin(ang)}
		bs.iron.addCylinderBetween(p0, p1, 0.016, 0.016, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// 8. coastal-station: Assembled headland lighthouse station combining all props
// -----------------------------------------------------------------------------

func lghtBuildCoastalStation(bs *lghtBuilderSet, w, d, h float64, rng *lghtRNG) {
	baseH := 0.90
	quayR := min(w, d) * 0.48

	// 1. Stepped coastal granite headland plinth and seawall apron.
	bs.granite.addCylinder(0, 0, 0, quayR*1.04, quayR*0.98, baseH*0.55, 24, true, true)
	bs.granite.addCylinder(0, baseH*0.55, 0, quayR*0.98, quayR*0.94, baseH*0.45, 24, true, true)
	// Rectangular stone quay landing projecting forward (+Z).
	bs.granite.addBox(-4.80, 0, 2.20, 4.80, baseH, quayR*0.96)
	// Stone walkway flagstone curb connecting tower to foghorn house and quay.
	bs.whitewash.addBox(-0.85, baseH, -0.40, 0.85, baseH+0.06, quayR*0.86)
	bs.whitewash.addBox(-4.20, baseH, -1.60, 1.40, baseH+0.06, -0.20)

	// 2. Centerpiece coastal beacon tower on the rear headland crest.
	var tower lghtBuilderSet
	lghtBuildBeaconTower(&tower, 5.40, 5.40, 15.50, rng)
	lghtAppendSet(bs, &tower, [3]float64{1.40, baseH, -2.10}, 0, -0.18, 0, 1.0)

	// 3. Foghorn compressor shed positioned seaward-left of the tower.
	var shed lghtBuilderSet
	lghtBuildFoghornShed(&shed, 4.40, 5.60, 4.10, rng)
	lghtAppendSet(bs, &shed, [3]float64{-3.65, baseH, -1.20}, 0, 0.24, 0, 0.96)

	// 4. Rescue lifeboat davit crane mounted along the right seaward quay edge.
	var davit lghtBuilderSet
	lghtBuildLifeboatDavit(&davit, 4.60, 2.80, 4.30, rng)
	lghtAppendSet(bs, &davit, [3]float64{2.30, baseH, 4.45}, 0, 0.0, 0, 0.92)

	// 5. Twin mooring bollards flanking the quay landing.
	var bollardA lghtBuilderSet
	lghtBuildMooringBollard(&bollardA, 1.40, 1.40, 1.15, rng)
	lghtAppendSet(bs, &bollardA, [3]float64{-3.85, baseH, 5.45}, 0, 0.35, 0, 0.95)

	var bollardB lghtBuilderSet
	lghtBuildMooringBollard(&bollardB, 1.40, 1.40, 1.15, rng)
	lghtAppendSet(bs, &bollardB, [3]float64{-0.65, baseH, 5.65}, 0, -0.42, 0, 0.95)

	// 6. Spare channel buoy resting on timber maintenance chocks on the west quay.
	var buoy lghtBuilderSet
	lghtBuildChannelBuoy(&buoy, 2.40, 2.40, 4.80, rng)
	lghtAppendSet(bs, &buoy, [3]float64{-2.35, baseH, 3.35}, 0, 0.50, 0, 0.82)

	// 7. Keeper's watch desk staged in the sheltered courtyard annex between tower and shed.
	var desk lghtBuilderSet
	lghtBuildKeeperDesk(&desk, 1.95, 1.15, 1.50, rng)
	lghtAppendSet(bs, &desk, [3]float64{-0.95, baseH, 1.45}, 0, 0.15, 0, 0.95)

	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with coastal maritime lighting
// -----------------------------------------------------------------------------

// BuildLighthouseSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated lighthouse prop GLB asset under style-matched coastal twilight lighting.
func BuildLighthouseSceneDoc(glbRelPath string, report LighthouseReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.54
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.30, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := lghtLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := lghtResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = lghtResolveStyle(DefaultLighthouseStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(240.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.42)

	modelID := "lighthouse_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    lghtRoundF32(camX),
			Y:    lghtRoundF32(camY),
			PosZ: lghtRoundF32(camZ),
			RotX: lghtRoundF32(camPitch),
			RotY: lghtRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "coastal_sun_key",
			Name: "Coastal Key Light",
			X:    lghtRoundF32(cx - dist*0.68),
			Y:    lghtRoundF32(cy + dist*1.08),
			PosZ: lghtRoundF32(cz + dist*0.64),
			RotX: -0.60,
			RotY: -0.68,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "sea_sky_fill",
			Name: "Maritime Fill Light",
			X:    lghtRoundF32(cx + spanX*0.72),
			Y:    lghtRoundF32(max(2.2, spanY*0.86)),
			PosZ: lghtRoundF32(cz - spanZ*0.58),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     lghtRoundF32(max(18.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Lighthouse " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Lighthouse - " + report.Type,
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

// BuildLighthouseSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated lighthouse asset.
func BuildLighthouseSceneYAML(glbRelPath string, report LighthouseReport) ([]byte, error) {
	doc := BuildLighthouseSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate lighthouse scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode lighthouse scene: %w", err)
	}
	return raw, nil
}

func lghtLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(lghtClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func lghtRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
