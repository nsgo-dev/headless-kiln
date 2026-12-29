package sceneclinic

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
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

// Supported procedural hospital, clinic, and med-bay interior prop presets for BuildClinic.
const (
	ClinicTypeHospitalBed   = "hospital-bed"
	ClinicTypeIVStand       = "iv-stand"
	ClinicTypeVitalMonitor  = "vital-monitor"
	ClinicTypeMedCabinet    = "med-cabinet"
	ClinicTypeOperatingLamp = "operating-lamp"
	ClinicTypeExamTable     = "exam-table"
	ClinicTypeWheelchair    = "wheelchair"
	ClinicTypeMedBay        = "med-bay"
)

// Supported visual material styles for BuildClinic.
const (
	ClinicStyleSterileWhite    = "sterile-white"
	ClinicStyleVintageWard     = "vintage-ward"
	ClinicStyleSciFiMedbay     = "scifi-medbay"
	ClinicStyleAbandonedClinic = "abandoned-clinic"
)

// Defaults for procedural hospital, clinic, and med-bay prop generation.
const (
	DefaultClinicType  = ClinicTypeHospitalBed
	DefaultClinicStyle = ClinicStyleSterileWhite
	DefaultClinicSeed  = int64(1)
)

// ClinicTypes returns all 8 supported hospital and clinic prop presets in canonical order.
func ClinicTypes() []string {
	return []string{
		ClinicTypeHospitalBed,
		ClinicTypeIVStand,
		ClinicTypeVitalMonitor,
		ClinicTypeMedCabinet,
		ClinicTypeOperatingLamp,
		ClinicTypeExamTable,
		ClinicTypeWheelchair,
		ClinicTypeMedBay,
	}
}

// ClinicStyles returns all 4 supported hospital and clinic material styles in canonical order.
func ClinicStyles() []string {
	return []string{
		ClinicStyleSterileWhite,
		ClinicStyleVintageWard,
		ClinicStyleSciFiMedbay,
		ClinicStyleAbandonedClinic,
	}
}

// ClinicOptions configures procedural hospital, clinic, and med-bay interior prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type ClinicOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ClinicReport summarizes a generated procedural hospital, clinic, or med-bay asset.
type ClinicReport struct {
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

type clncDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func clncDefaultDims(preset string) (clncDefaults, bool) {
	switch preset {
	case ClinicTypeHospitalBed:
		return clncDefaults{Width: 1.06, Depth: 2.18, Height: 1.18}, true
	case ClinicTypeIVStand:
		return clncDefaults{Width: 0.62, Depth: 0.62, Height: 2.08}, true
	case ClinicTypeVitalMonitor:
		return clncDefaults{Width: 0.64, Depth: 0.62, Height: 1.52}, true
	case ClinicTypeMedCabinet:
		return clncDefaults{Width: 1.04, Depth: 0.48, Height: 1.88}, true
	case ClinicTypeOperatingLamp:
		return clncDefaults{Width: 1.35, Depth: 1.25, Height: 2.18}, true
	case ClinicTypeExamTable:
		return clncDefaults{Width: 0.88, Depth: 1.92, Height: 1.12}, true
	case ClinicTypeWheelchair:
		return clncDefaults{Width: 0.72, Depth: 1.06, Height: 0.96}, true
	case ClinicTypeMedBay:
		return clncDefaults{Width: 4.80, Depth: 4.20, Height: 2.75}, true
	default:
		return clncDefaults{}, false
	}
}

type clncPalette struct {
	enamelRGB    [3]float32
	enamelRough  float32
	steelRGB     [3]float32
	steelRough   float32
	darkMetalRGB [3]float32
	vinylRGB     [3]float32
	vinylRough   float32
	linenRGB     [3]float32
	rubberRGB    [3]float32
	glassRGBA    [4]float32
	salineRGBA   [4]float32
	redCrossRGB  [3]float32
	ecgRGB       [3]float32
	ecgEmissive  float32
	lampRGB      [3]float32
	lampEmissive float32
	alarmRGB     [3]float32
	alarmEmit    float32
	skyZenith    string
	skyHorizon   string
	skyGround    string
	ambientHex   string
	keyHex       string
	fillHex      string
	ambientInt   float32
	keyInt       float32
	fillInt      float32
	exposure     float32
}

func clncResolveStyle(style string) (string, clncPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultClinicStyle
	}
	switch s {
	case ClinicStyleSterileWhite:
		return s, clncPalette{
			enamelRGB:    [3]float32{0.84, 0.87, 0.89},
			enamelRough:  0.26,
			steelRGB:     [3]float32{0.78, 0.81, 0.84},
			steelRough:   0.22,
			darkMetalRGB: [3]float32{0.20, 0.23, 0.26},
			vinylRGB:     [3]float32{0.14, 0.44, 0.56},
			vinylRough:   0.46,
			linenRGB:     [3]float32{0.91, 0.93, 0.95},
			rubberRGB:    [3]float32{0.08, 0.09, 0.10},
			glassRGBA:    [4]float32{0.82, 0.92, 0.96, 0.30},
			salineRGBA:   [4]float32{0.68, 0.90, 0.98, 0.44},
			redCrossRGB:  [3]float32{0.78, 0.10, 0.12},
			ecgRGB:       [3]float32{0.14, 0.92, 0.56},
			ecgEmissive:  1.65,
			lampRGB:      [3]float32{0.94, 0.98, 1.00},
			lampEmissive: 2.35,
			alarmRGB:     [3]float32{0.98, 0.52, 0.10},
			alarmEmit:    1.40,
			skyZenith:    "#dce8f2",
			skyHorizon:   "#eef4f8",
			skyGround:    "#b8c4cc",
			ambientHex:   "#e6f0f8",
			keyHex:       "#f6fbff",
			fillHex:      "#bfe0f2",
			ambientInt:   0.62,
			keyInt:       2.15,
			fillInt:      0.85,
			exposure:     1.04,
		}, nil
	case ClinicStyleVintageWard:
		return s, clncPalette{
			enamelRGB:    [3]float32{0.62, 0.72, 0.65},
			enamelRough:  0.38,
			steelRGB:     [3]float32{0.66, 0.65, 0.60},
			steelRough:   0.32,
			darkMetalRGB: [3]float32{0.24, 0.22, 0.19},
			vinylRGB:     [3]float32{0.24, 0.38, 0.30},
			vinylRough:   0.54,
			linenRGB:     [3]float32{0.84, 0.80, 0.70},
			rubberRGB:    [3]float32{0.11, 0.10, 0.09},
			glassRGBA:    [4]float32{0.76, 0.82, 0.74, 0.34},
			salineRGBA:   [4]float32{0.76, 0.84, 0.68, 0.46},
			redCrossRGB:  [3]float32{0.62, 0.12, 0.11},
			ecgRGB:       [3]float32{0.34, 0.82, 0.32},
			ecgEmissive:  1.30,
			lampRGB:      [3]float32{1.00, 0.91, 0.72},
			lampEmissive: 1.95,
			alarmRGB:     [3]float32{0.92, 0.38, 0.08},
			alarmEmit:    1.25,
			skyZenith:    "#c8cab8",
			skyHorizon:   "#dcd8c4",
			skyGround:    "#8e8b7a",
			ambientHex:   "#e4dec8",
			keyHex:       "#fff0d2",
			fillHex:      "#c6d4be",
			ambientInt:   0.54,
			keyInt:       1.95,
			fillInt:      0.75,
			exposure:     1.02,
		}, nil
	case ClinicStyleSciFiMedbay:
		return s, clncPalette{
			enamelRGB:    [3]float32{0.36, 0.42, 0.48},
			enamelRough:  0.22,
			steelRGB:     [3]float32{0.64, 0.72, 0.80},
			steelRough:   0.18,
			darkMetalRGB: [3]float32{0.12, 0.15, 0.20},
			vinylRGB:     [3]float32{0.10, 0.24, 0.34},
			vinylRough:   0.34,
			linenRGB:     [3]float32{0.72, 0.80, 0.86},
			rubberRGB:    [3]float32{0.07, 0.08, 0.11},
			glassRGBA:    [4]float32{0.48, 0.84, 0.98, 0.28},
			salineRGBA:   [4]float32{0.24, 0.86, 0.98, 0.48},
			redCrossRGB:  [3]float32{0.92, 0.16, 0.24},
			ecgRGB:       [3]float32{0.12, 0.86, 1.00},
			ecgEmissive:  2.40,
			lampRGB:      [3]float32{0.76, 0.94, 1.00},
			lampEmissive: 2.80,
			alarmRGB:     [3]float32{1.00, 0.26, 0.32},
			alarmEmit:    2.10,
			skyZenith:    "#101b2a",
			skyHorizon:   "#1a2e42",
			skyGround:    "#0c141e",
			ambientHex:   "#66a8cc",
			keyHex:       "#c8ecff",
			fillHex:      "#2ea8d6",
			ambientInt:   0.38,
			keyInt:       1.85,
			fillInt:      1.35,
			exposure:     1.12,
		}, nil
	case ClinicStyleAbandonedClinic:
		return s, clncPalette{
			enamelRGB:    [3]float32{0.56, 0.54, 0.46},
			enamelRough:  0.72,
			steelRGB:     [3]float32{0.46, 0.44, 0.40},
			steelRough:   0.58,
			darkMetalRGB: [3]float32{0.19, 0.15, 0.12},
			vinylRGB:     [3]float32{0.22, 0.30, 0.29},
			vinylRough:   0.74,
			linenRGB:     [3]float32{0.62, 0.58, 0.48},
			rubberRGB:    [3]float32{0.10, 0.09, 0.08},
			glassRGBA:    [4]float32{0.56, 0.60, 0.54, 0.40},
			salineRGBA:   [4]float32{0.54, 0.62, 0.48, 0.50},
			redCrossRGB:  [3]float32{0.48, 0.10, 0.09},
			ecgRGB:       [3]float32{0.72, 0.46, 0.14},
			ecgEmissive:  0.65,
			lampRGB:      [3]float32{0.78, 0.74, 0.58},
			lampEmissive: 0.75,
			alarmRGB:     [3]float32{0.82, 0.14, 0.08},
			alarmEmit:    1.15,
			skyZenith:    "#1a1f1c",
			skyHorizon:   "#2c322c",
			skyGround:    "#141612",
			ambientHex:   "#6a7062",
			keyHex:       "#c8c4a8",
			fillHex:      "#78846a",
			ambientInt:   0.32,
			keyInt:       1.25,
			fillInt:      0.55,
			exposure:     0.98,
		}, nil
	default:
		return "", clncPalette{}, fmt.Errorf("scene: unsupported clinic style %q (want one of: %s)", style, strings.Join(ClinicStyles(), ", "))
	}
}

type clncResolvedOpts struct {
	preset  string
	style   string
	palette clncPalette
	width   float64
	depth   float64
	height  float64
	defDims clncDefaults
	seed    int64
}

func clncIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func clncResolveOpts(opts ClinicOptions) (clncResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultClinicType
	}
	defs, ok := clncDefaultDims(preset)
	if !ok {
		return clncResolvedOpts{}, fmt.Errorf("scene: unsupported clinic type %q (want one of: %s)", opts.Type, strings.Join(ClinicTypes(), ", "))
	}

	style, palette, err := clncResolveStyle(opts.Style)
	if err != nil {
		return clncResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !clncIsPosFinite(w) {
		return clncResolvedOpts{}, fmt.Errorf("scene: clinic width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !clncIsPosFinite(d) {
		return clncResolvedOpts{}, fmt.Errorf("scene: clinic depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !clncIsPosFinite(h) {
		return clncResolvedOpts{}, fmt.Errorf("scene: clinic height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultClinicSeed
	}

	return clncResolvedOpts{
		preset:  preset,
		style:   style,
		palette: palette,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// clncRNG is a deterministic xorshift64* PRNG for repeatable geometry variations.
type clncRNG struct {
	state uint64
}

func clncNewRNG(seed int64) *clncRNG {
	s := uint64(seed) ^ 0x434c494e49433031
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &clncRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *clncRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *clncRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *clncRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *clncRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

// clncMeshBuilder accumulates positions, normals, UVs, and triangle indices for one PBR material slot.
type clncMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type clncBuilderSet struct {
	enamel      clncMeshBuilder
	steel       clncMeshBuilder
	darkMetal   clncMeshBuilder
	vinyl       clncMeshBuilder
	linen       clncMeshBuilder
	rubber      clncMeshBuilder
	glass       clncMeshBuilder
	saline      clncMeshBuilder
	redCross    clncMeshBuilder
	ecgScreen   clncMeshBuilder
	lampEmit    clncMeshBuilder
	alarmBeacon clncMeshBuilder
}

func (bs *clncBuilderSet) All() []*clncMeshBuilder {
	return []*clncMeshBuilder{
		&bs.enamel, &bs.steel, &bs.darkMetal, &bs.vinyl,
		&bs.linen, &bs.rubber, &bs.glass, &bs.saline,
		&bs.redCross, &bs.ecgScreen, &bs.lampEmit, &bs.alarmBeacon,
	}
}

func clncVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func clncVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func clncVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func clncVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func clncVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func clncVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func clncVecNorm(a [3]float64) [3]float64 {
	l := clncVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func clncToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func clncClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clncRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func clncOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(clncVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := clncVecNorm(clncVecCross(up, axis))
	v := clncVecNorm(clncVecCross(axis, u))
	return u, v
}

func (b *clncMeshBuilder) AddQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := clncVecSub(bPt, a)
	e2 := clncVecSub(d, a)
	n := clncVecNorm(clncVecCross(e1, e2))
	uLen := clncVecLen(e1) * uvScale
	vLen := clncVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}

	base := uint32(len(b.Pos))
	nv := clncToVec3(n)
	b.Pos = append(b.Pos, clncToVec3(a), clncToVec3(bPt), clncToVec3(c), clncToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *clncMeshBuilder) AddTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := clncVecSub(bPt, a)
	e2 := clncVecSub(c, a)
	n := clncVecNorm(clncVecCross(e1, e2))
	uLen := clncVecLen(e1) * uvScale
	vLen := clncVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := clncToVec3(n)
	b.Pos = append(b.Pos, clncToVec3(a), clncToVec3(bPt), clncToVec3(c))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *clncMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-5 || y1-y0 < 1e-5 || z1-z0 < 1e-5 {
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

func (b *clncMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return clncVecAdd(center, clncRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *clncMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := clncVecSub(p1, p0)
	length := clncVecLen(diff)
	if length < 1e-5 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := clncVecScale(diff, 1.0/length)
	u, v := clncOrthoBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := clncVecAdd(clncVecScale(u, ca), clncVecScale(v, sa))
		ring0[i] = clncVecAdd(p0, clncVecScale(dir, r0))
		ring1[i] = clncVecAdd(p1, clncVecScale(dir, r1))
	}

	for i := range segs {
		j := (i + 1) % segs
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], 1.0)
	}
	if r0 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring0[0], ring0[i+1], ring0[i], 1.0)
		}
	}
	if r1 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring1[0], ring1[i], ring1[i+1], 1.0)
		}
	}
}

func (b *clncMeshBuilder) AddDome(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][][3]float64, rings+1)
	for ri := 0; ri <= rings; ri++ {
		phi := 0.5 * math.Pi * float64(ri) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([][3]float64, segs)
		for si := range segs {
			th := 2.0 * math.Pi * float64(si) / float64(segs)
			row[si] = [3]float64{
				center[0] + rx*cp*math.Cos(th),
				center[1] + ry*sp,
				center[2] + rz*cp*math.Sin(th),
			}
		}
		grid[ri] = row
	}
	for ri := range rings {
		for si := range segs {
			sn := (si + 1) % segs
			a := grid[ri][si]
			bPt := grid[ri][sn]
			c := grid[ri+1][sn]
			d := grid[ri+1][si]
			if ri == rings-1 {
				b.AddTri(a, bPt, c, 1.0)
			} else {
				b.AddQuad(a, bPt, c, d, 1.0)
			}
		}
	}
	// Close bottom disk.
	for si := 1; si < segs-1; si++ {
		b.AddTri(grid[0][0], grid[0][si+1], grid[0][si], 1.0)
	}
}

func (b *clncMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := clncVecNorm([3]float64{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
		b.Nrm[i] = clncToVec3(nn)
	}
}

func clncAppendBuilder(dst, src *clncMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		pr := clncVecAdd(offset, clncRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		nr := clncVecNorm(clncRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, clncToVec3(pr))
		dst.Nrm = append(dst.Nrm, clncToVec3(nr))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		dst.Idx = append(dst.Idx, base+id)
	}
}

func clncAppendSet(dst, src *clncBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.All()
	sAll := src.All()
	for i := range dAll {
		clncAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

func clncSetBoundsY(bs *clncBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.All() {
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
// BuildClinic entry point
// -----------------------------------------------------------------------------

// BuildClinic generates a deterministic procedural hospital, clinic, or med-bay
// interior prop/vignette aligned flush to y = 0 with clean UVs, outward unit
// normals, tangents, and distinct PBR materials.
func BuildClinic(opts ClinicOptions) (*scenemodel.Built, ClinicReport, error) {
	norm, err := clncResolveOpts(opts)
	if err != nil {
		return nil, ClinicReport{}, err
	}

	rng := clncNewRNG(norm.seed)
	var bs clncBuilderSet

	switch norm.preset {
	case ClinicTypeHospitalBed:
		clncBuildHospitalBed(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeIVStand:
		clncBuildIVStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeVitalMonitor:
		clncBuildVitalMonitor(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeMedCabinet:
		clncBuildMedCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeOperatingLamp:
		clncBuildOperatingLamp(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeExamTable:
		clncBuildExamTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeWheelchair:
		clncBuildWheelchair(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ClinicTypeMedBay:
		clncBuildMedBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := clncSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	for _, b := range bs.All() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette

	type clncSlot struct {
		name         string
		builder      *clncMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
	}

	slots := []clncSlot{
		{
			name:      "clinical_enamel",
			builder:   &bs.enamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: pal.enamelRough,
			metallic:  0.14,
		},
		{
			name:      "brushed_stainless",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.92,
		},
		{
			name:      "anodized_metal",
			builder:   &bs.darkMetal,
			color:     math3d.Vec4{X: pal.darkMetalRGB[0], Y: pal.darkMetalRGB[1], Z: pal.darkMetalRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.68,
		},
		{
			name:      "clinical_vinyl",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: pal.vinylRough,
			metallic:  0.02,
		},
		{
			name:      "sterile_linen",
			builder:   &bs.linen,
			color:     math3d.Vec4{X: pal.linenRGB[0], Y: pal.linenRGB[1], Z: pal.linenRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "caster_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:         "cabinet_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGBA[0], Y: pal.glassRGBA[1], Z: pal.glassRGBA[2], W: pal.glassRGBA[3]},
			roughness:    0.06,
			metallic:     0.04,
			transmission: 0.72,
			ior:          1.50,
		},
		{
			name:         "saline_fluid",
			builder:      &bs.saline,
			color:        math3d.Vec4{X: pal.salineRGBA[0], Y: pal.salineRGBA[1], Z: pal.salineRGBA[2], W: pal.salineRGBA[3]},
			roughness:    0.08,
			metallic:     0.02,
			transmission: 0.66,
			ior:          1.34,
		},
		{
			name:      "medical_cross",
			builder:   &bs.redCross,
			color:     math3d.Vec4{X: pal.redCrossRGB[0], Y: pal.redCrossRGB[1], Z: pal.redCrossRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.05,
		},
		{
			name:      "ecg_monitor_emissive",
			builder:   &bs.ecgScreen,
			color:     math3d.Vec4{X: pal.ecgRGB[0], Y: pal.ecgRGB[1], Z: pal.ecgRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ecgRGB[0] * pal.ecgEmissive,
				Y: pal.ecgRGB[1] * pal.ecgEmissive,
				Z: pal.ecgRGB[2] * pal.ecgEmissive,
			},
		},
		{
			name:      "surgical_led_emissive",
			builder:   &bs.lampEmit,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampEmissive,
				Y: pal.lampRGB[1] * pal.lampEmissive,
				Z: pal.lampRGB[2] * pal.lampEmissive,
			},
		},
		{
			name:      "alarm_beacon_emissive",
			builder:   &bs.alarmBeacon,
			color:     math3d.Vec4{X: pal.alarmRGB[0], Y: pal.alarmRGB[1], Z: pal.alarmRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.alarmRGB[0] * pal.alarmEmit,
				Y: pal.alarmRGB[1] * pal.alarmEmit,
				Z: pal.alarmRGB[2] * pal.alarmEmit,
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
			return nil, ClinicReport{}, fmt.Errorf("scene: clinic %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ClinicReport{}, fmt.Errorf("scene: clinic %q produced no geometry", norm.preset)
	}

	nodeName := "clinic_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ClinicReport{}, err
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

	report := ClinicReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(norm.width),
		Depth:       scenescatter.Round6(norm.depth),
		Height:      scenescatter.Round6(norm.height),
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
// Shared medical hardware sub-components
// -----------------------------------------------------------------------------

// clncAddCaster builds a swiveling medical locking caster wheel grounded at y = 0.
func clncAddCaster(bs *clncBuilderSet, cx, cz, wheelR, forkTopY float64) {
	// Rubber wheel tire (horizontal cylinder along X).
	bs.rubber.AddCylinderBetween(
		[3]float64{cx - wheelR*0.36, wheelR, cz},
		[3]float64{cx + wheelR*0.36, wheelR, cz},
		wheelR, wheelR, 12,
	)
	// Stainless axle hub.
	bs.steel.AddCylinderBetween(
		[3]float64{cx - wheelR*0.44, wheelR, cz},
		[3]float64{cx + wheelR*0.44, wheelR, cz},
		wheelR*0.34, wheelR*0.34, 8,
	)
	// Caster fork housing & swivel stem.
	bs.darkMetal.AddBox(cx-wheelR*0.48, wheelR*0.85, cz-wheelR*0.48, cx+wheelR*0.48, wheelR*1.95, cz+wheelR*0.48)
	if forkTopY > wheelR*1.95 {
		bs.steel.AddCylinderBetween(
			[3]float64{cx, wheelR * 1.90, cz},
			[3]float64{cx, forkTopY, cz},
			wheelR*0.26, wheelR*0.26, 8,
		)
	}
	// Locking foot pedal tab.
	bs.redCross.AddBox(cx-wheelR*0.24, wheelR*1.45, cz+wheelR*0.45, cx+wheelR*0.24, wheelR*1.75, cz+wheelR*0.86)
}

// clncAddRedCross places a raised crimson medical cross emblem facing +Z at center (cx, cy, cz).
func clncAddRedCross(bs *clncBuilderSet, cx, cy, cz, armLen, armThick, depth float64) {
	hL := armLen * 0.5
	hT := armThick * 0.5
	// Horizontal bar.
	bs.redCross.AddBox(cx-hL, cy-hT, cz, cx+hL, cy+hT, cz+depth)
	// Vertical bar.
	bs.redCross.AddBox(cx-hT, cy-hL, cz, cx+hT, cy+hL, cz+depth)
}

// clncAddSpokedWheel builds a large spoked wheelchair rear wheel with rubber tire and push-rim.
func clncAddSpokedWheel(bs *clncBuilderSet, cx, cy, cz, radius float64, side float64) {
	segs := 20
	tireR := 0.018
	rimR := radius - tireR
	pushR := radius * 0.82
	pushOff := side * 0.028

	// Tire and inner stainless rim ring segments.
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64((i+1)%segs) / float64(segs)
		p0 := [3]float64{cx, cy + math.Sin(a0)*radius, cz + math.Cos(a0)*radius}
		p1 := [3]float64{cx, cy + math.Sin(a1)*radius, cz + math.Cos(a1)*radius}
		bs.rubber.AddCylinderBetween(p0, p1, tireR, tireR, 6)

		r0 := [3]float64{cx, cy + math.Sin(a0)*rimR, cz + math.Cos(a0)*rimR}
		r1 := [3]float64{cx, cy + math.Sin(a1)*rimR, cz + math.Cos(a1)*rimR}
		bs.steel.AddCylinderBetween(r0, r1, 0.009, 0.009, 6)

		// Outer chrome hand push-rim.
		h0 := [3]float64{cx + pushOff, cy + math.Sin(a0)*pushR, cz + math.Cos(a0)*pushR}
		h1 := [3]float64{cx + pushOff, cy + math.Sin(a1)*pushR, cz + math.Cos(a1)*pushR}
		bs.steel.AddCylinderBetween(h0, h1, 0.007, 0.007, 6)
	}

	// Central axle hub.
	bs.darkMetal.AddCylinderBetween(
		[3]float64{cx - 0.032, cy, cz},
		[3]float64{cx + 0.032, cy, cz},
		0.032, 0.032, 10,
	)

	// 12 radial stainless spokes + 4 push-rim standoffs.
	spokes := 12
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		end := [3]float64{cx, cy + math.Sin(ang)*rimR, cz + math.Cos(ang)*rimR}
		bs.steel.AddCylinderBetween([3]float64{cx, cy, cz}, end, 0.0035, 0.0035, 5)
		if i%3 == 0 {
			rimPt := [3]float64{cx, cy + math.Sin(ang)*pushR, cz + math.Cos(ang)*pushR}
			pushPt := [3]float64{cx + pushOff, cy + math.Sin(ang)*pushR, cz + math.Cos(ang)*pushR}
			bs.darkMetal.AddCylinderBetween(rimPt, pushPt, 0.005, 0.005, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 1: hospital-bed
// -----------------------------------------------------------------------------

func clncBuildHospitalBed(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	hw, hd := w*0.5, d*0.5
	casterR := 0.062
	chassisY := 0.16
	deckY := 0.56
	mattH := 0.15

	// 4 locking clinical casters at undercarriage corners.
	cxOff := hw - 0.14
	czOff := hd - 0.22
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			clncAddCaster(bs, sx*cxOff, sz*czOff, casterR, chassisY+0.02)
		}
	}

	// Lower H-frame undercarriage & central hydraulic scissor lift column.
	bs.darkMetal.AddBox(-cxOff-0.03, chassisY, -czOff-0.03, cxOff+0.03, chassisY+0.055, -czOff+0.04)
	bs.darkMetal.AddBox(-cxOff-0.03, chassisY, czOff-0.04, cxOff+0.03, chassisY+0.055, czOff+0.03)
	bs.darkMetal.AddBox(-cxOff+0.02, chassisY, -czOff, -cxOff+0.08, chassisY+0.055, czOff)
	bs.darkMetal.AddBox(cxOff-0.08, chassisY, -czOff, cxOff-0.02, chassisY+0.055, czOff)
	// Central lift enclosure + twin diagonal hydraulic lift rams.
	bs.enamel.AddBox(-0.24, chassisY+0.04, -0.44, 0.24, chassisY+0.14, 0.44)
	for _, sx := range []float64{-0.16, 0.16} {
		bs.steel.AddCylinderBetween([3]float64{sx, chassisY + 0.10, -0.34}, [3]float64{sx, deckY, 0.22}, 0.024, 0.020, 8)
		bs.darkMetal.AddCylinderBetween([3]float64{sx, chassisY + 0.10, 0.34}, [3]float64{sx, deckY, -0.22}, 0.022, 0.022, 8)
	}

	// Main steel mattress deck frame & corner rubber bumpers.
	bs.enamel.AddBox(-hw+0.04, deckY-0.05, -hd+0.06, hw-0.04, deckY, hd-0.06)
	bs.darkMetal.AddBox(-hw+0.07, deckY-0.02, -hd+0.10, hw-0.07, deckY+0.015, hd-0.10)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.rubber.AddCylinderBetween(
				[3]float64{sx * (hw - 0.03), deckY - 0.04, sz * (hd - 0.05)},
				[3]float64{sx * (hw - 0.03), deckY + 0.01, sz * (hd - 0.05)},
				0.042, 0.042, 10,
			)
		}
	}

	// Segmented clinical vinyl mattress (slightly raised backrest at -Z head end).
	tilt := 0.22 + rng.RangeF(-0.04, 0.06)
	mW := w - 0.14
	// Lower/mid flat mattress section.
	bs.vinyl.AddBox(-mW*0.5, deckY+0.015, -0.26, mW*0.5, deckY+0.015+mattH, hd-0.12)
	// Articulated head backrest section.
	backLen := hd - 0.38
	backCenterZ := -0.26 - backLen*0.5*math.Cos(tilt)
	backCenterY := deckY + 0.015 + mattH*0.5 + backLen*0.5*math.Sin(tilt)
	bs.vinyl.AddOrientedBox([3]float64{0, backCenterY, backCenterZ}, mW, mattH, backLen, tilt, 0, 0)

	// Crisp folded hospital blanket over foot half + plump linen pillow at head.
	bs.linen.AddBox(-mW*0.5-0.012, deckY+0.02, 0.12, mW*0.5+0.012, deckY+0.015+mattH+0.028, hd-0.10)
	pillowY := deckY + 0.015 + mattH + backLen*0.64*math.Sin(tilt) + 0.04
	pillowZ := -0.26 - backLen*0.64*math.Cos(tilt)
	bs.linen.AddOrientedBox([3]float64{rng.Signed(0.02), pillowY, pillowZ}, mW*0.68, 0.11, 0.34, tilt, rng.Signed(0.05), 0)

	// Headboard (-Z) and lower footboard (+Z) with stainless posts and enamel infill panels.
	headTopY := h
	footTopY := h * 0.84
	for _, sx := range []float64{-hw + 0.05, hw - 0.05} {
		bs.steel.AddCylinderBetween([3]float64{sx, deckY - 0.04, -hd + 0.04}, [3]float64{sx, headTopY, -hd + 0.04}, 0.022, 0.022, 8)
		bs.steel.AddCylinderBetween([3]float64{sx, deckY - 0.04, hd - 0.04}, [3]float64{sx, footTopY, hd - 0.04}, 0.022, 0.022, 8)
	}
	bs.enamel.AddBox(-hw+0.06, deckY+0.02, -hd+0.02, hw-0.06, headTopY-0.03, -hd+0.065)
	bs.enamel.AddBox(-hw+0.06, deckY+0.02, hd-0.065, hw-0.06, footTopY-0.03, hd-0.02)
	// Top stainless grip rails on headboard and footboard.
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.05, headTopY, -hd + 0.04}, [3]float64{hw - 0.05, headTopY, -hd + 0.04}, 0.022, 0.022, 8)
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.05, footTopY, hd - 0.04}, [3]float64{hw - 0.05, footTopY, hd - 0.04}, 0.022, 0.022, 8)
	// Nurse control panel & patient chart clip on footboard +Z exterior.
	bs.darkMetal.AddBox(-0.18, deckY+0.12, hd-0.02, 0.18, footTopY-0.10, hd-0.004)
	bs.ecgScreen.AddBox(-0.11, deckY+0.18, hd-0.004, 0.11, footTopY-0.16, hd+0.003)

	// Collapsible side guardrails on left and right sides with vertical spindles & release latches.
	railTopY := deckY + mattH + 0.24
	railBotY := deckY + 0.04
	for _, sx := range []float64{-1, 1} {
		rx := sx * (hw - 0.02)
		for _, seg := range [][2]float64{{-hd + 0.24, -0.06}, {0.10, hd - 0.34}} {
			z0, z1 := seg[0], seg[1]
			bs.steel.AddCylinderBetween([3]float64{rx, railTopY, z0}, [3]float64{rx, railTopY, z1}, 0.014, 0.014, 8)
			bs.steel.AddCylinderBetween([3]float64{rx, railBotY, z0}, [3]float64{rx, railBotY, z1}, 0.012, 0.012, 8)
			steps := 4
			for i := 0; i <= steps; i++ {
				tz := z0 + (z1-z0)*float64(i)/float64(steps)
				bs.steel.AddCylinderBetween([3]float64{rx, railBotY, tz}, [3]float64{rx, railTopY, tz}, 0.010, 0.010, 6)
			}
			// Release latch button.
			midZ := 0.5 * (z0 + z1)
			bs.redCross.AddBox(rx-0.016, railTopY-0.03, midZ-0.025, rx+0.016, railTopY+0.01, midZ+0.025)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: iv-stand
// -----------------------------------------------------------------------------

func clncBuildIVStand(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	baseR := min(w, d) * 0.48
	casterR := 0.032
	hubY := 0.095

	// 5-star rolling stainless base with locking casters.
	bs.darkMetal.AddCylinderBetween([3]float64{0, 0.06, 0}, [3]float64{0, 0.14, 0}, 0.046, 0.038, 12)
	for i := range 5 {
		ang := float64(i)*2.0*math.Pi/5.0 + 0.18
		ex := math.Cos(ang) * baseR
		ez := math.Sin(ang) * baseR
		bs.steel.AddCylinderBetween([3]float64{0, hubY, 0}, [3]float64{ex, 0.068, ez}, 0.016, 0.013, 8)
		clncAddCaster(bs, ex, ez, casterR, 0.072)
	}

	// Lower outer pole + ergonomic adjustment collar + upper telescoping stainless pole.
	midY := h * 0.54
	bs.steel.AddCylinderBetween([3]float64{0, 0.13, 0}, [3]float64{0, midY, 0}, 0.019, 0.019, 12)
	bs.darkMetal.AddCylinderBetween([3]float64{0, midY - 0.035, 0}, [3]float64{0, midY + 0.045, 0}, 0.028, 0.026, 12)
	bs.steel.AddCylinderBetween([3]float64{0, midY + 0.04, 0}, [3]float64{0, h - 0.04, 0}, 0.013, 0.013, 10)
	bs.darkMetal.AddCylinderBetween([3]float64{0, h - 0.05, 0}, [3]float64{0, h, 0}, 0.022, 0.018, 10)

	// Digital infusion pump module clamped mid-pole.
	pumpY := h * 0.58
	bs.enamel.AddBox(-0.11, pumpY-0.08, 0.02, 0.11, pumpY+0.09, 0.13)
	bs.darkMetal.AddBox(-0.04, pumpY-0.04, -0.025, 0.04, pumpY+0.04, 0.03)
	bs.ecgScreen.AddBox(-0.085, pumpY-0.01, 0.13, 0.025, pumpY+0.06, 0.137)
	bs.alarmBeacon.AddBox(0.045, pumpY+0.035, 0.13, 0.082, pumpY+0.062, 0.138)
	// Pump keypad buttons.
	for row := range 2 {
		for col := range 3 {
			bx := -0.075 + float64(col)*0.035
			by := pumpY - 0.062 + float64(row)*0.024
			bs.darkMetal.AddBox(bx, by, 0.13, bx+0.022, by+0.015, 0.137)
		}
	}

	// Twin S-curved stainless hook arms at top + translucent saline drip bags.
	armSpan := min(w*0.44, 0.24)
	hookY := h - 0.07
	for idx, side := range []float64{-1, 1} {
		hx := side * armSpan
		bs.steel.AddCylinderBetween([3]float64{0, h - 0.03, 0}, [3]float64{hx * 0.65, h - 0.02, 0}, 0.007, 0.007, 6)
		bs.steel.AddCylinderBetween([3]float64{hx * 0.65, h - 0.02, 0}, [3]float64{hx, hookY, 0}, 0.007, 0.006, 6)
		bs.steel.AddCylinderBetween([3]float64{hx, hookY, 0}, [3]float64{hx * 0.92, hookY - 0.035, 0}, 0.006, 0.005, 6)

		// Hanging translucent saline drip bag + white dosage label + drip chamber.
		bagTop := hookY - 0.04
		bagH := 0.24 - float64(idx)*0.04 + rng.RangeF(-0.01, 0.01)
		bagW := 0.115 - float64(idx)*0.015
		bs.steel.AddCylinderBetween([3]float64{hx, hookY - 0.02, 0}, [3]float64{hx, bagTop, 0}, 0.003, 0.003, 5)
		bs.saline.AddBox(hx-bagW*0.5, bagTop-bagH, -0.026, hx+bagW*0.5, bagTop, 0.026)
		bs.linen.AddBox(hx-bagW*0.36, bagTop-bagH*0.62, 0.025, hx+bagW*0.36, bagTop-bagH*0.22, 0.029)
		// Drip chamber & flexible infusion line leading to pump.
		chBot := bagTop - bagH - 0.075
		bs.glass.AddCylinderBetween([3]float64{hx, bagTop - bagH, 0}, [3]float64{hx, chBot, 0}, 0.011, 0.009, 8)
		bs.saline.AddCylinderBetween([3]float64{hx, chBot, 0}, [3]float64{side * 0.055, pumpY + 0.08, 0.07}, 0.004, 0.004, 6)
	}
	// Outgoing IV line coiled below pump.
	bs.saline.AddCylinderBetween([3]float64{0.02, pumpY - 0.08, 0.075}, [3]float64{0.08, pumpY - 0.34, 0.06}, 0.004, 0.004, 6)
}

// -----------------------------------------------------------------------------
// Preset 3: vital-monitor
// -----------------------------------------------------------------------------

func clncBuildVitalMonitor(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	hw, hd := w*0.5, d*0.5
	casterR := 0.044
	baseY := 0.11
	shelfY := 0.56
	topY := 0.94

	// 4-caster rolling clinical cart base.
	cxOff := hw - 0.07
	czOff := hd - 0.07
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			clncAddCaster(bs, sx*cxOff, sz*czOff, casterR, baseY+0.02)
		}
	}
	bs.enamel.AddBox(-hw+0.03, baseY, -hd+0.03, hw-0.03, baseY+0.045, hd-0.03)

	// Twin vertical stainless uprights + mid probe shelf + top work deck.
	for _, sx := range []float64{-hw + 0.06, hw - 0.06} {
		bs.steel.AddCylinderBetween([3]float64{sx, baseY + 0.04, -hd + 0.10}, [3]float64{sx, topY, -hd + 0.10}, 0.018, 0.018, 10)
		bs.steel.AddCylinderBetween([3]float64{sx, baseY + 0.04, hd - 0.12}, [3]float64{sx, topY, hd - 0.12}, 0.016, 0.016, 10)
	}
	// Mid probe shelf with raised lip & coiled BP cuff / SpO2 probes.
	bs.enamel.AddBox(-hw+0.04, shelfY, -hd+0.05, hw-0.04, shelfY+0.032, hd-0.05)
	bs.steel.AddBox(-hw+0.04, shelfY+0.032, hd-0.065, hw-0.04, shelfY+0.062, hd-0.048)
	// BP cuff cylinder & coiled sensor lead on mid shelf.
	bs.vinyl.AddCylinderBetween([3]float64{-0.12, shelfY + 0.07, 0.0}, [3]float64{0.02, shelfY + 0.07, 0.02}, 0.042, 0.042, 10)
	bs.darkMetal.AddBox(0.08, shelfY+0.032, -0.06, 0.21, shelfY+0.085, 0.07)

	// Top instrument cart deck + under-deck drawer + rear push handle.
	bs.enamel.AddBox(-hw+0.02, topY-0.14, -hd+0.04, hw-0.02, topY, hd-0.04)
	bs.steel.AddBox(-0.10, topY-0.09, hd-0.04, 0.10, topY-0.065, hd-0.01)
	// Ergonomic rear stainless push handle.
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.06, topY, -hd + 0.06}, [3]float64{-hw + 0.06, topY + 0.08, -hd - 0.03}, 0.014, 0.014, 8)
	bs.steel.AddCylinderBetween([3]float64{hw - 0.06, topY, -hd + 0.06}, [3]float64{hw - 0.06, topY + 0.08, -hd - 0.03}, 0.014, 0.014, 8)
	bs.rubber.AddCylinderBetween([3]float64{-hw + 0.06, topY + 0.08, -hd - 0.03}, [3]float64{hw - 0.06, topY + 0.08, -hd - 0.03}, 0.017, 0.017, 8)

	// Articulated monitor mast & vital-signs ECG display head.
	monBaseY := topY + 0.08
	monTopY := h - 0.09
	bs.darkMetal.AddCylinderBetween([3]float64{0, topY, -0.05}, [3]float64{0, monBaseY + 0.05, -0.05}, 0.032, 0.028, 10)
	monW := w * 0.84
	monH := monTopY - monBaseY
	bs.enamel.AddBox(-monW*0.5, monBaseY, -0.14, monW*0.5, monTopY, 0.08)
	// Dark monitor bezel frame.
	bs.darkMetal.AddBox(-monW*0.46, monBaseY+0.035, 0.075, monW*0.46, monTopY-0.03, 0.092)
	// Glowing ECG display screen + stylized ECG waveform bars.
	bs.ecgScreen.AddBox(-monW*0.42, monBaseY+0.075, 0.092, monW*0.42, monTopY-0.05, 0.099)
	// Subtle dark grid dividers to suggest multi-channel vital traces (HR, SpO2, NIBP).
	bs.darkMetal.AddBox(-monW*0.42, monBaseY+monH*0.50, 0.098, monW*0.42, monBaseY+monH*0.52, 0.102)
	bs.darkMetal.AddBox(monW*0.14, monBaseY+0.075, 0.098, monW*0.16, monTopY-0.05, 0.102)
	// Control dial & row of soft-keys along bottom bezel.
	dialX := monW*0.32 + rng.Signed(0.01)
	bs.steel.AddCylinderBetween([3]float64{dialX, monBaseY + 0.052, 0.085}, [3]float64{dialX, monBaseY + 0.052, 0.112}, 0.016, 0.014, 10)
	for i := range 5 {
		kx := -monW*0.36 + float64(i)*0.055
		bs.steel.AddBox(kx, monBaseY+0.044, 0.092, kx+0.032, monBaseY+0.060, 0.100)
	}

	// Top glowing clinical alarm beacon dome.
	bs.darkMetal.AddCylinderBetween([3]float64{0, monTopY, -0.02}, [3]float64{0, monTopY + 0.022, -0.02}, 0.042, 0.038, 12)
	bs.alarmBeacon.AddDome([3]float64{0, monTopY + 0.020, -0.02}, 0.036, h-monTopY-0.020, 0.036, 4, 12)
}

// -----------------------------------------------------------------------------
// Preset 4: med-cabinet
// -----------------------------------------------------------------------------

func clncBuildMedCabinet(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	hw, hd := w*0.5, d*0.5
	legH := 0.10
	lowerTopY := h * 0.38
	wallT := 0.035

	// 4 stainless leveling feet grounded at y = 0.
	for _, sx := range []float64{-hw + 0.06, hw - 0.06} {
		for _, sz := range []float64{-hd + 0.06, hd - 0.06} {
			bs.rubber.AddCylinderBetween([3]float64{sx, 0, sz}, [3]float64{sx, 0.02, sz}, 0.026, 0.026, 8)
			bs.steel.AddCylinderBetween([3]float64{sx, 0.02, sz}, [3]float64{sx, legH, sz}, 0.020, 0.020, 8)
		}
	}

	// Lower lockable steel pharmacy storage cabinet with twin drawers.
	bs.enamel.AddBox(-hw, legH, -hd, hw, lowerTopY, hd)
	drawerGap := 0.014
	drawerMid := 0.5 * (legH + lowerTopY)
	for _, dy := range [][2]float64{{legH + 0.02, drawerMid - drawerGap*0.5}, {drawerMid + drawerGap*0.5, lowerTopY - 0.02}} {
		bs.enamel.AddBox(-hw+0.03, dy[0], hd, hw-0.03, dy[1], hd+0.018)
		cy := 0.5 * (dy[0] + dy[1])
		bs.steel.AddBox(-0.11, cy-0.010, hd+0.018, 0.11, cy+0.010, hd+0.042)
		// Key lock cylinder.
		bs.darkMetal.AddCylinderBetween([3]float64{hw - 0.08, cy, hd + 0.016}, [3]float64{hw - 0.08, cy, hd + 0.026}, 0.011, 0.011, 8)
	}

	// Upper glass-front pharmacy display case (back, left, right, top walls).
	bs.enamel.AddBox(-hw, lowerTopY, -hd, hw, h, -hd+wallT)
	bs.enamel.AddBox(-hw, lowerTopY, -hd, -hw+wallT, h, hd)
	bs.enamel.AddBox(hw-wallT, lowerTopY, -hd, hw, h, hd)
	bs.enamel.AddBox(-hw, h-wallT*1.6, -hd, hw, h, hd)

	// Prominent red-cross medical badge on the top header fascia.
	badgeY := h - wallT*0.8
	bs.linen.AddBox(-0.075, badgeY-0.055, hd-0.002, 0.075, badgeY+0.055, hd+0.010)
	clncAddRedCross(bs, 0, badgeY, hd+0.010, 0.084, 0.026, 0.008)

	// 3 internal stainless shelves stocked with medicine vials and surgical trays.
	upperH := (h - wallT*1.6) - lowerTopY
	for sIdx := range 3 {
		sy := lowerTopY + upperH*float64(sIdx+1)/4.0
		bs.steel.AddBox(-hw+wallT, sy-0.012, -hd+wallT, hw-wallT, sy, hd-0.04)

		// Medicine vials & bottles across the shelf.
		vialCount := 6
		for v := range vialCount {
			vx := (-hw + 0.11) + (w-0.22)*float64(v)/float64(vialCount-1) + rng.Signed(0.012)
			vz := -0.05 + rng.Signed(0.04)
			vh := 0.085 + rng.RangeF(0.0, 0.055)
			vr := 0.020 + rng.RangeF(0.0, 0.010)
			if (sIdx+v)%3 == 0 {
				// Translucent glass/saline medicine bottle.
				bs.saline.AddCylinderBetween([3]float64{vx, sy, vz}, [3]float64{vx, sy + vh, vz}, vr, vr*0.92, 8)
				bs.redCross.AddCylinderBetween([3]float64{vx, sy + vh, vz}, [3]float64{vx, sy + vh + 0.020, vz}, vr*0.65, vr*0.65, 8)
			} else if (sIdx+v)%3 == 1 {
				// Clinical white pill bottle with colored cap.
				bs.linen.AddCylinderBetween([3]float64{vx, sy, vz}, [3]float64{vx, sy + vh*0.85, vz}, vr*1.05, vr*1.05, 8)
				bs.vinyl.AddCylinderBetween([3]float64{vx, sy + vh*0.85, vz}, [3]float64{vx, sy + vh*0.85 + 0.018, vz}, vr*0.90, vr*0.90, 8)
			} else {
				// Rectangular sterile supply box.
				bs.linen.AddBox(vx-0.042, sy, vz-0.038, vx+0.042, sy+0.055, vz+0.038)
				bs.redCross.AddBox(vx-0.015, sy+0.018, vz+0.037, vx+0.015, sy+0.036, vz+0.041)
			}
		}

		// Stainless kidney/instrument tray on the lower shelf.
		if sIdx == 0 {
			bs.steel.AddBox(-0.22, sy, 0.04, 0.14, sy+0.024, 0.16)
			bs.darkMetal.AddBox(-0.18, sy+0.024, 0.08, 0.08, sy+0.034, 0.11)
		}
	}

	// Twin glass-front doors with enameled stiles, rails, and vertical stainless handles.
	doorY0 := lowerTopY + 0.01
	doorY1 := h - wallT*1.6 - 0.01
	frameW := 0.042
	for _, side := range []float64{-1, 1} {
		x0 := 0.004
		x1 := hw - 0.008
		if side < 0 {
			x0, x1 = -hw+0.008, -0.004
		}
		// Outer perimeter door frame.
		bs.enamel.AddBox(x0, doorY0, hd-0.022, x0+frameW, doorY1, hd+0.004)
		bs.enamel.AddBox(x1-frameW, doorY0, hd-0.022, x1, doorY1, hd+0.004)
		bs.enamel.AddBox(x0, doorY0, hd-0.022, x1, doorY0+frameW, hd+0.004)
		bs.enamel.AddBox(x0, doorY1-frameW, hd-0.022, x1, doorY1, hd+0.004)
		// Translucent glass pane.
		bs.glass.AddBox(x0+frameW, doorY0+frameW, hd-0.012, x1-frameW, doorY1-frameW, hd-0.004)
		// Vertical stainless pull handle near center stile.
		hx := side * 0.034
		bs.steel.AddCylinderBetween([3]float64{hx, lowerTopY + upperH*0.36, hd + 0.026}, [3]float64{hx, lowerTopY + upperH*0.58, hd + 0.026}, 0.009, 0.009, 8)
		bs.steel.AddCylinderBetween([3]float64{hx, lowerTopY + upperH*0.38, hd}, [3]float64{hx, lowerTopY + upperH*0.38, hd + 0.026}, 0.007, 0.007, 6)
		bs.steel.AddCylinderBetween([3]float64{hx, lowerTopY + upperH*0.56, hd}, [3]float64{hx, lowerTopY + upperH*0.56, hd + 0.026}, 0.007, 0.007, 6)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: operating-lamp
// -----------------------------------------------------------------------------

func clncBuildOperatingLamp(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	// Mobile floor-standing surgical boom base (grounded at y = 0) with articulated overhead arm
	// and multi-petal LED surgical dome cluster so it stands flush on y = 0 standalone or in med-bay.
	baseZ := -d * 0.34
	baseR := min(w*0.26, 0.34)
	casterR := 0.038

	// Heavy weighted 5-leg caster base.
	bs.enamel.AddCylinderBetween([3]float64{0, 0.055, baseZ}, [3]float64{0, 0.14, baseZ}, 0.13, 0.11, 14)
	for i := range 5 {
		ang := float64(i)*2.0*math.Pi/5.0 + 0.30
		ex := math.Cos(ang) * baseR
		ez := baseZ + math.Sin(ang)*baseR
		bs.steel.AddCylinderBetween([3]float64{0, 0.09, baseZ}, [3]float64{ex, 0.072, ez}, 0.020, 0.016, 8)
		clncAddCaster(bs, ex, ez, casterR, 0.076)
	}

	// Main vertical surgical column + power ballast housing.
	colTopY := h * 0.80
	bs.enamel.AddCylinderBetween([3]float64{0, 0.14, baseZ}, [3]float64{0, h * 0.36, baseZ}, 0.055, 0.048, 12)
	bs.steel.AddCylinderBetween([3]float64{0, h * 0.36, baseZ}, [3]float64{0, colTopY, baseZ}, 0.032, 0.028, 12)
	// Dimmer control box with glowing indicator.
	bs.darkMetal.AddBox(-0.075, h*0.44, baseZ+0.03, 0.075, h*0.56, baseZ+0.11)
	bs.ecgScreen.AddBox(-0.045, h*0.48, baseZ+0.11, 0.045, h*0.53, baseZ+0.116)

	// Articulated overhead boom arm (primary cantilever + spring-balanced secondary arm + yoke).
	elbow := [3]float64{rng.Signed(0.06), h * 0.96, baseZ + d*0.30}
	wrist := [3]float64{0, h * 0.92, d * 0.22}
	bs.darkMetal.AddCylinderBetween([3]float64{0, colTopY - 0.03, baseZ}, [3]float64{0, colTopY + 0.05, baseZ}, 0.042, 0.042, 10)
	bs.enamel.AddCylinderBetween([3]float64{0, colTopY + 0.02, baseZ}, elbow, 0.032, 0.028, 10)
	bs.darkMetal.AddCylinderBetween([3]float64{elbow[0], elbow[1] - 0.04, elbow[2]}, [3]float64{elbow[0], elbow[1] + 0.04, elbow[2]}, 0.040, 0.040, 10)
	bs.steel.AddCylinderBetween(elbow, wrist, 0.026, 0.022, 10)
	bs.darkMetal.AddCylinderBetween([3]float64{wrist[0], wrist[1] - 0.09, wrist[2]}, [3]float64{wrist[0], wrist[1] + 0.03, wrist[2]}, 0.032, 0.032, 10)

	// Curved U-yoke suspending the primary surgical dome cluster.
	domeY := h * 0.78
	domeZ := wrist[2] + 0.05
	domeR := min(w*0.26, 0.32)
	bs.steel.AddCylinderBetween([3]float64{0, wrist[1] - 0.08, wrist[2]}, [3]float64{-domeR - 0.04, domeY + 0.05, domeZ}, 0.016, 0.014, 8)
	bs.steel.AddCylinderBetween([3]float64{0, wrist[1] - 0.08, wrist[2]}, [3]float64{domeR + 0.04, domeY + 0.05, domeZ}, 0.016, 0.014, 8)

	// Main surgical dome housing + 6 radial glowing LED emitter pads + center sterile handle.
	bs.enamel.AddDome([3]float64{0, domeY + 0.02, domeZ}, domeR, 0.14, domeR, 5, 16)
	bs.darkMetal.AddCylinderBetween([3]float64{0, domeY, domeZ}, [3]float64{0, domeY + 0.026, domeZ}, domeR*0.98, domeR*1.01, 16)
	// Outer ring perimeter positioning rail.
	for i := range 12 {
		a0 := 2.0 * math.Pi * float64(i) / 12.0
		a1 := 2.0 * math.Pi * float64((i+1)%12) / 12.0
		p0 := [3]float64{math.Cos(a0) * (domeR + 0.035), domeY + 0.02, domeZ + math.Sin(a0)*(domeR+0.035)}
		p1 := [3]float64{math.Cos(a1) * (domeR + 0.035), domeY + 0.02, domeZ + math.Sin(a1)*(domeR+0.035)}
		bs.steel.AddCylinderBetween(p0, p1, 0.008, 0.008, 6)
	}
	// 6 radial LED emitter lens pads + central emitter ring.
	for i := range 6 {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		px := math.Cos(ang) * domeR * 0.54
		pz := domeZ + math.Sin(ang)*domeR*0.54
		bs.lampEmit.AddCylinderBetween([3]float64{px, domeY - 0.008, pz}, [3]float64{px, domeY + 0.008, pz}, domeR*0.23, domeR*0.23, 10)
	}
	bs.lampEmit.AddCylinderBetween([3]float64{0, domeY - 0.006, domeZ}, [3]float64{0, domeY + 0.008, domeZ}, domeR*0.18, domeR*0.18, 10)
	// Central removable sterile positioning handle.
	bs.vinyl.AddCylinderBetween([3]float64{0, domeY - 0.13, domeZ}, [3]float64{0, domeY - 0.005, domeZ}, 0.018, 0.022, 10)
}

// -----------------------------------------------------------------------------
// Preset 6: exam-table
// -----------------------------------------------------------------------------

func clncBuildExamTable(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.66
	padH := 0.12

	// Grounded enamel storage pedestal base with recessed toe-kick & rubber feet.
	bs.darkMetal.AddBox(-hw+0.08, 0, -hd+0.18, hw-0.08, 0.06, hd-0.22)
	bs.enamel.AddBox(-hw+0.05, 0.06, -hd+0.14, hw-0.05, baseH, hd-0.18)

	// Side storage drawers with brushed stainless bar pulls on +X side.
	for row := range 3 {
		y0 := 0.10 + float64(row)*0.175
		y1 := y0 + 0.15
		bs.enamel.AddBox(hw-0.05, y0, -hd+0.24, hw-0.032, y1, hd-0.28)
		cy := 0.5 * (y0 + y1)
		bs.steel.AddBox(hw-0.032, cy-0.012, -0.14, hw-0.010, cy+0.012, 0.14)
	}

	// Padded clinical vinyl table cushion (flat seat/leg section + reclined backrest).
	seatY0 := baseH + 0.01
	seatY1 := seatY0 + padH
	bs.vinyl.AddBox(-hw+0.02, seatY0, -0.16, hw-0.02, seatY1, hd-0.04)

	// Reclined articulated backrest section at -Z head end.
	backTilt := 0.34 + rng.RangeF(-0.04, 0.05)
	backLen := hd - 0.22
	backCZ := -0.16 - backLen*0.5*math.Cos(backTilt)
	backCY := seatY0 + padH*0.5 + backLen*0.5*math.Sin(backTilt)
	bs.vinyl.AddOrientedBox([3]float64{0, backCY, backCZ}, w-0.04, padH, backLen, backTilt, 0, 0)
	// Backrest support struts.
	for _, sx := range []float64{-hw + 0.14, hw - 0.14} {
		bs.steel.AddCylinderBetween([3]float64{sx, baseH, -hd + 0.24}, [3]float64{sx, backCY - 0.03, backCZ}, 0.016, 0.016, 8)
	}

	// Sanitary white paper roll dispenser mounted behind head end + paper strip draped across table.
	rollY := seatY0 + backLen*math.Sin(backTilt) + 0.04
	rollZ := -0.16 - backLen*math.Cos(backTilt) - 0.06
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.04, rollY, rollZ}, [3]float64{hw - 0.04, rollY, rollZ}, 0.012, 0.012, 8)
	bs.linen.AddCylinderBetween([3]float64{-hw + 0.09, rollY, rollZ}, [3]float64{hw - 0.09, rollY, rollZ}, 0.048, 0.048, 12)
	// Draped sanitary paper sheet along seat & backrest.
	bs.linen.AddBox(-hw+0.11, seatY1, -0.12, hw-0.11, seatY1+0.008, hd-0.18)
	bs.linen.AddOrientedBox([3]float64{0, backCY + padH*0.5 + 0.006, backCZ}, w-0.22, 0.008, backLen*0.92, backTilt, 0, 0)
	// Stainless paper hold-down strap.
	bs.steel.AddBox(-hw+0.08, seatY1+0.008, 0.44, hw-0.08, seatY1+0.016, 0.465)

	// Retractable / tucked stainless & rubber-tread clinical step stool at foot (+Z) end.
	stoolZ0 := hd - 0.14
	stoolZ1 := hd + 0.22
	stoolH := 0.22
	for _, sx := range []float64{-0.22, 0.22} {
		for _, sz := range []float64{stoolZ0 + 0.04, stoolZ1 - 0.04} {
			bs.rubber.AddCylinderBetween([3]float64{sx, 0, sz}, [3]float64{sx, 0.025, sz}, 0.018, 0.018, 8)
			bs.steel.AddCylinderBetween([3]float64{sx, 0.025, sz}, [3]float64{sx, stoolH - 0.02, sz}, 0.014, 0.014, 8)
		}
	}
	bs.steel.AddBox(-0.25, stoolH-0.025, stoolZ0, 0.25, stoolH, stoolZ1)
	bs.rubber.AddBox(-0.23, stoolH, stoolZ0+0.02, 0.23, stoolH+0.014, stoolZ1-0.02)
}

// -----------------------------------------------------------------------------
// Preset 7: wheelchair
// -----------------------------------------------------------------------------

func clncBuildWheelchair(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	seatW := w * 0.66
	hsW := seatW * 0.5
	rearR := 0.305
	frontR := 0.092
	rearZ := -d * 0.18
	frontZ := d * 0.28
	seatY := 0.49
	armY := 0.72
	backTopY := h

	// Large spoked rear wheels with push-rims (left & right).
	wheelX := hsW + 0.065
	clncAddSpokedWheel(bs, -wheelX, rearR, rearZ, rearR, -1)
	clncAddSpokedWheel(bs, wheelX, rearR, rearZ, rearR, 1)

	// Front swiveling caster wheels & vertical forks.
	for _, side := range []float64{-1, 1} {
		fx := side * hsW
		bs.rubber.AddCylinderBetween([3]float64{fx - 0.018, frontR, frontZ}, [3]float64{fx + 0.018, frontR, frontZ}, frontR, frontR, 12)
		bs.steel.AddCylinderBetween([3]float64{fx - 0.024, frontR, frontZ}, [3]float64{fx + 0.024, frontR, frontZ}, frontR*0.36, frontR*0.36, 8)
		bs.darkMetal.AddBox(fx-0.026, frontR, frontZ-0.022, fx+0.026, frontR*2.15, frontZ+0.022)
		bs.steel.AddCylinderBetween([3]float64{fx, frontR * 2.1, frontZ}, [3]float64{fx, seatY, frontZ}, 0.015, 0.015, 8)
	}

	// Tubular steel side frames + folding X-brace cross-frame beneath seat.
	for _, side := range []float64{-1, 1} {
		fx := side * hsW
		// Upper horizontal seat rail & lower frame rail.
		bs.steel.AddCylinderBetween([3]float64{fx, seatY, rearZ - 0.05}, [3]float64{fx, seatY, frontZ + 0.02}, 0.014, 0.014, 8)
		bs.steel.AddCylinderBetween([3]float64{fx, 0.24, rearZ}, [3]float64{fx, 0.24, frontZ}, 0.014, 0.014, 8)
		// Rear vertical backrest post + curved push handle with rubber grip.
		bs.steel.AddCylinderBetween([3]float64{fx, rearR, rearZ - 0.04}, [3]float64{fx, backTopY, rearZ - 0.08}, 0.014, 0.014, 8)
		bs.steel.AddCylinderBetween([3]float64{fx, backTopY, rearZ - 0.08}, [3]float64{fx, backTopY - 0.01, rearZ - 0.22}, 0.014, 0.014, 8)
		bs.rubber.AddCylinderBetween([3]float64{fx, backTopY - 0.01, rearZ - 0.14}, [3]float64{fx, backTopY - 0.01, rearZ - 0.25}, 0.019, 0.019, 8)
		// Armrest tubular frame + padded vinyl armrest pad.
		bs.steel.AddCylinderBetween([3]float64{fx, seatY, frontZ - 0.04}, [3]float64{fx, armY, frontZ - 0.04}, 0.012, 0.012, 8)
		bs.steel.AddCylinderBetween([3]float64{fx, armY, rearZ - 0.06}, [3]float64{fx, armY, frontZ - 0.04}, 0.012, 0.012, 8)
		bs.vinyl.AddBox(fx-0.028, armY+0.005, rearZ-0.02, fx+0.028, armY+0.042, frontZ-0.05)
		// Wheel brake lever.
		bs.darkMetal.AddCylinderBetween([3]float64{fx + side*0.03, rearR + 0.12, rearZ + 0.16}, [3]float64{fx + side*0.03, seatY + 0.05, rearZ + 0.20}, 0.008, 0.008, 6)

		// Swing-away footrest tube & textured flip-up footplate.
		footZ := frontZ + 0.20
		bs.steel.AddCylinderBetween([3]float64{fx, seatY - 0.02, frontZ}, [3]float64{fx, 0.12, footZ}, 0.012, 0.012, 8)
		plateInner := side * 0.03
		bs.darkMetal.AddBox(min(fx, plateInner), 0.10, footZ-0.02, max(fx, plateInner), 0.125, footZ+0.12)
	}

	// Folding X-brace cross-tubes under seat.
	bs.steel.AddCylinderBetween([3]float64{-hsW, 0.25, 0.02}, [3]float64{hsW, seatY - 0.02, 0.02}, 0.012, 0.012, 8)
	bs.steel.AddCylinderBetween([3]float64{hsW, 0.25, 0.02}, [3]float64{-hsW, seatY - 0.02, 0.02}, 0.012, 0.012, 8)
	bs.steel.AddCylinderBetween([3]float64{-hsW, 0.25, rearZ + 0.06}, [3]float64{hsW, seatY - 0.02, rearZ + 0.06}, 0.012, 0.012, 8)
	bs.steel.AddCylinderBetween([3]float64{hsW, 0.25, rearZ + 0.06}, [3]float64{-hsW, seatY - 0.02, rearZ + 0.06}, 0.012, 0.012, 8)

	// Clinical vinyl sling seat & backrest upholstery.
	bs.vinyl.AddBox(-hsW+0.01, seatY-0.012, rearZ-0.02, hsW-0.01, seatY+0.024, frontZ-0.01)
	backTilt := -0.09 + rng.Signed(0.02)
	bs.vinyl.AddOrientedBox([3]float64{0, 0.5 * (seatY + backTopY - 0.02), rearZ - 0.055}, seatW-0.02, backTopY-seatY-0.06, 0.036, backTilt, 0, 0)
}

// -----------------------------------------------------------------------------
// Preset 8: med-bay (complete curated clinic / med-bay vignette)
// -----------------------------------------------------------------------------

func clncBuildMedBay(bs *clncBuilderSet, w, d, h float64, rng *clncRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.08
	wallT := 0.14

	// Clinical tiled floor plinth grounded at y = 0.
	bs.darkMetal.AddBox(-hw, 0, -hd, hw, floorH-0.018, hd)
	cols := 6
	rows := 5
	tileW := w / float64(cols)
	tileD := d / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + float64(c)*tileW + 0.008
			x1 := -hw + float64(c+1)*tileW - 0.008
			z0 := -hd + float64(r)*tileD + 0.008
			z1 := -hd + float64(r+1)*tileD - 0.008
			if (r+c)%2 == 0 {
				bs.linen.AddBox(x0, floorH-0.018, z0, x1, floorH, z1)
			} else {
				bs.enamel.AddBox(x0, floorH-0.018, z0, x1, floorH, z1)
			}
		}
	}

	// Cutaway L-shaped sanitary clinic walls (-Z back wall and -X left wall) with bumper wainscot rail.
	bs.enamel.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.enamel.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd)
	// Sanitary wall crash rail & medical gas headwall console behind bed.
	bs.vinyl.AddBox(-hw+wallT, floorH+0.88, -hd+wallT, hw, floorH+0.98, -hd+wallT+0.03)
	bs.vinyl.AddBox(-hw+wallT, floorH+0.88, -hd+wallT, -hw+wallT+0.03, floorH+0.98, hd)
	// Headwall medical gas & power console with glowing status strip.
	bs.darkMetal.AddBox(-1.10, floorH+1.24, -hd+wallT, 0.70, floorH+1.52, -hd+wallT+0.08)
	bs.lampEmit.AddBox(-1.02, floorH+1.46, -hd+wallT+0.08, 0.62, floorH+1.49, -hd+wallT+0.09)
	clncAddRedCross(bs, -0.20, floorH+1.98, -hd+wallT, 0.28, 0.08, 0.02)

	// Overhead stainless privacy curtain track rail.
	bs.steel.AddCylinderBetween([3]float64{-hw + wallT, h - 0.14, hd - 0.40}, [3]float64{hw - 0.25, h - 0.14, hd - 0.40}, 0.014, 0.014, 8)
	bs.steel.AddCylinderBetween([3]float64{hw - 0.25, h - 0.14, -hd + wallT}, [3]float64{hw - 0.25, h - 0.14, hd - 0.40}, 0.014, 0.014, 8)

	placeSub := func(ox, oz, yaw float64, build func(sub *clncBuilderSet)) {
		var sub clncBuilderSet
		build(&sub)
		minY, _ := clncSetBoundsY(&sub)
		dy := floorH
		if !math.IsInf(minY, 0) {
			dy = floorH - minY
		}
		clncAppendSet(bs, &sub, [3]float64{ox, dy, oz}, 0, yaw, 0, 1.0)
	}

	// 1. Hospital bed centered against the back (-Z) headwall.
	placeSub(-0.20, -hd+wallT+1.18, 0, func(sub *clncBuilderSet) {
		clncBuildHospitalBed(sub, 1.04, 2.12, 1.16, rng)
	})

	// 2. IV infusion stand beside the head-left of the hospital bed.
	placeSub(-1.12, -hd+wallT+0.88, 0.35, func(sub *clncBuilderSet) {
		clncBuildIVStand(sub, 0.58, 0.58, 2.02, rng)
	})

	// 3. Vital-signs ECG monitor cart angled toward the clinician on the right side of the bed.
	placeSub(0.86, -hd+wallT+0.96, -0.42, func(sub *clncBuilderSet) {
		clncBuildVitalMonitor(sub, 0.62, 0.60, 1.48, rng)
	})

	// 4. Glass-front pharmacy medicine cabinet flush against the left (-X) wall.
	placeSub(-hw+wallT+0.30, 0.58, math.Pi*0.5, func(sub *clncBuilderSet) {
		clncBuildMedCabinet(sub, 1.00, 0.46, 1.84, rng)
	})

	// 5. Articulated surgical operating lamp booming over the patient bed from the front-right.
	placeSub(1.18, 0.64, -2.25, func(sub *clncBuilderSet) {
		clncBuildOperatingLamp(sub, 1.28, 1.18, 2.14, rng)
	})
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder
// -----------------------------------------------------------------------------

// BuildClinicSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// hospital/clinic GLB asset with style-appropriate clinical lighting and hero framing.
func BuildClinicSceneDoc(glbRelPath string, report ClinicReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.0, radius*2.75)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := clncLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := clncResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = clncResolveStyle(DefaultClinicStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := pal.ambientInt
	iblInt := float32(0.45)
	expVal := pal.exposure
	keyInt := pal.keyInt
	fillInt := pal.fillInt

	modelID := "clinic_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    clncRoundF32(camX),
			Y:    clncRoundF32(camY),
			PosZ: clncRoundF32(camZ),
			RotX: clncRoundF32(camPitch),
			RotY: clncRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "clinic_overhead_key",
			Name: "Clinic Overhead Key",
			X:    clncRoundF32(cx - dist*0.45),
			Y:    clncRoundF32(cy + dist*1.35),
			PosZ: clncRoundF32(cz + dist*0.50),
			RotX: -0.86,
			RotY: -0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "clinic_surgical_fill",
			Name: "Clinic Practical Fill",
			X:    clncRoundF32(cx + spanX*0.65),
			Y:    clncRoundF32(max(1.5, spanY*0.95)),
			PosZ: clncRoundF32(cz + spanZ*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     clncRoundF32(max(7.0, radius*4.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Clinic " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Hospital & Clinic - " + report.Type,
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
			Tonemapping:      "aces",
			Exposure:         &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildClinicSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated hospital, clinic, or med-bay asset.
func BuildClinicSceneYAML(glbRelPath string, report ClinicReport) ([]byte, error) {
	doc := BuildClinicSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate clinic scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode clinic scene: %w", err)
	}
	return raw, nil
}

func clncLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(clncClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func clncRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
