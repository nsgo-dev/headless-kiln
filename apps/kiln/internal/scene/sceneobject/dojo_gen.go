package sceneobject

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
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

// Supported procedural East Asian dojo and zen garden preset types for BuildDojo.
const (
	DojoTypeDojoHall      = "dojo-hall"
	DojoTypeArchedBridge  = "arched-bridge"
	DojoTypeStoneLantern  = "stone-lantern"
	DojoTypeBambooFence   = "bamboo-fence"
	DojoTypeZenGarden     = "zen-garden"
	DojoTypeKatanaStand   = "katana-stand"
	DojoTypeCherryTree    = "cherry-tree"
	DojoTypeDojoCourtyard = "dojo-courtyard"
)

// Supported seasons for procedural East Asian dojo and zen garden assets.
const (
	DojoSeasonSpring = "spring"
	DojoSeasonAutumn = "autumn"
	DojoSeasonWinter = "winter"
	DojoSeasonNight  = "night"
)

// Defaults for procedural East Asian dojo and zen garden generation.
const (
	DefaultDojoType   = DojoTypeDojoHall
	DefaultDojoSeason = DojoSeasonSpring
	DefaultDojoSeed   = int64(1)
)

// DojoTypes returns all 8 supported East Asian dojo and zen garden presets in canonical order.
func DojoTypes() []string {
	return []string{
		DojoTypeDojoHall,
		DojoTypeArchedBridge,
		DojoTypeStoneLantern,
		DojoTypeBambooFence,
		DojoTypeZenGarden,
		DojoTypeKatanaStand,
		DojoTypeCherryTree,
		DojoTypeDojoCourtyard,
	}
}

// DojoSeasons returns all 4 supported seasons in canonical order.
func DojoSeasons() []string {
	return []string{
		DojoSeasonSpring,
		DojoSeasonAutumn,
		DojoSeasonWinter,
		DojoSeasonNight,
	}
}

// DojoSpec configures procedural East Asian dojo, curved-roof pavilion, zen garden,
// and samurai prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, UVs, outward unit normals, tangents, and distinct PBR materials.
type DojoSpec struct {
	Type   string  `json:"type,omitempty"`
	Season string  `json:"season,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DojoStats summarizes a generated procedural East Asian dojo or zen garden asset.
type DojoStats struct {
	Type        string         `json:"type"`
	Season      string         `json:"season"`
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

type dojoDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func dojoDefaultDims(preset string) (dojoDefaults, bool) {
	switch preset {
	case DojoTypeDojoHall:
		return dojoDefaults{Width: 7.60, Depth: 6.20, Height: 5.40}, true
	case DojoTypeArchedBridge:
		return dojoDefaults{Width: 2.20, Depth: 5.60, Height: 2.10}, true
	case DojoTypeStoneLantern:
		return dojoDefaults{Width: 1.20, Depth: 1.20, Height: 2.20}, true
	case DojoTypeBambooFence:
		return dojoDefaults{Width: 3.60, Depth: 0.40, Height: 1.85}, true
	case DojoTypeZenGarden:
		return dojoDefaults{Width: 5.40, Depth: 4.00, Height: 1.15}, true
	case DojoTypeKatanaStand:
		return dojoDefaults{Width: 1.15, Depth: 0.38, Height: 0.85}, true
	case DojoTypeCherryTree:
		return dojoDefaults{Width: 4.60, Depth: 4.60, Height: 4.80}, true
	case DojoTypeDojoCourtyard:
		return dojoDefaults{Width: 12.00, Depth: 12.00, Height: 5.80}, true
	default:
		return dojoDefaults{}, false
	}
}

type dojoSeasonPalette struct {
	cedar      math3d.Vec4
	lacquer    math3d.Vec4
	roofTile   math3d.Vec4
	shojiBase  math3d.Vec4
	shojiEmit  math3d.Vec3
	granite    math3d.Vec4
	bamboo     math3d.Vec4
	gravel     math3d.Vec4
	steel      math3d.Vec4
	blossom    math3d.Vec4
	brass      math3d.Vec4
	rope       math3d.Vec4
	moss       math3d.Vec4
	snow       math3d.Vec4
	hasSnow    bool
	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	fogHex     string
	keyHex     string
	rimHex     string
	pointHex   string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	fogDensity float32
	exposure   float32
}

func dojoResolveSeason(season string) (string, dojoSeasonPalette, error) {
	s := strings.ToLower(strings.TrimSpace(season))
	if s == "" {
		s = DefaultDojoSeason
	}
	switch s {
	case DojoSeasonSpring:
		return s, dojoSeasonPalette{
			cedar:      math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.11, W: 1.0},
			lacquer:    math3d.Vec4{X: 0.66, Y: 0.11, Z: 0.09, W: 1.0},
			roofTile:   math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
			shojiBase:  math3d.Vec4{X: 0.96, Y: 0.92, Z: 0.82, W: 1.0},
			shojiEmit:  math3d.Vec3{X: 0.55, Y: 0.42, Z: 0.22},
			granite:    math3d.Vec4{X: 0.50, Y: 0.51, Z: 0.49, W: 1.0},
			bamboo:     math3d.Vec4{X: 0.34, Y: 0.48, Z: 0.22, W: 1.0},
			gravel:     math3d.Vec4{X: 0.78, Y: 0.76, Z: 0.72, W: 1.0},
			steel:      math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0},
			blossom:    math3d.Vec4{X: 0.97, Y: 0.72, Z: 0.80, W: 1.0},
			brass:      math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.28, W: 1.0},
			rope:       math3d.Vec4{X: 0.15, Y: 0.13, Z: 0.11, W: 1.0},
			moss:       math3d.Vec4{X: 0.24, Y: 0.40, Z: 0.20, W: 1.0},
			snow:       math3d.Vec4{X: 0.95, Y: 0.97, Z: 0.99, W: 1.0},
			hasSnow:    false,
			skyZenith:  "#4a7ab5",
			skyHorizon: "#e8d6dc",
			skyGround:  "#596152",
			ambientHex: "#b8c4d0",
			fogHex:     "#dfd4d8",
			keyHex:     "#fff0d8",
			rimHex:     "#f2c4d4",
			pointHex:   "#ffbe6b",
			ambInt:     0.46,
			iblInt:     0.52,
			keyInt:     2.25,
			rimInt:     0.65,
			pointInt:   1.35,
			fogDensity: 0.012,
			exposure:   1.02,
		}, nil
	case DojoSeasonAutumn:
		return s, dojoSeasonPalette{
			cedar:      math3d.Vec4{X: 0.26, Y: 0.15, Z: 0.09, W: 1.0},
			lacquer:    math3d.Vec4{X: 0.62, Y: 0.10, Z: 0.07, W: 1.0},
			roofTile:   math3d.Vec4{X: 0.19, Y: 0.18, Z: 0.20, W: 1.0},
			shojiBase:  math3d.Vec4{X: 0.98, Y: 0.90, Z: 0.74, W: 1.0},
			shojiEmit:  math3d.Vec3{X: 0.92, Y: 0.58, Z: 0.22},
			granite:    math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.43, W: 1.0},
			bamboo:     math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.20, W: 1.0},
			gravel:     math3d.Vec4{X: 0.75, Y: 0.71, Z: 0.65, W: 1.0},
			steel:      math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.84, W: 1.0},
			blossom:    math3d.Vec4{X: 0.78, Y: 0.20, Z: 0.10, W: 1.0},
			brass:      math3d.Vec4{X: 0.85, Y: 0.64, Z: 0.24, W: 1.0},
			rope:       math3d.Vec4{X: 0.16, Y: 0.12, Z: 0.09, W: 1.0},
			moss:       math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.17, W: 1.0},
			snow:       math3d.Vec4{X: 0.95, Y: 0.97, Z: 0.99, W: 1.0},
			hasSnow:    false,
			skyZenith:  "#3b5278",
			skyHorizon: "#e49d68",
			skyGround:  "#4c3c2e",
			ambientHex: "#c9a684",
			fogHex:     "#d9a478",
			keyHex:     "#ffbe78",
			rimHex:     "#d86842",
			pointHex:   "#ff9e42",
			ambInt:     0.40,
			iblInt:     0.46,
			keyInt:     2.35,
			rimInt:     0.72,
			pointInt:   1.85,
			fogDensity: 0.016,
			exposure:   1.04,
		}, nil
	case DojoSeasonWinter:
		return s, dojoSeasonPalette{
			cedar:      math3d.Vec4{X: 0.21, Y: 0.16, Z: 0.13, W: 1.0},
			lacquer:    math3d.Vec4{X: 0.64, Y: 0.12, Z: 0.11, W: 1.0},
			roofTile:   math3d.Vec4{X: 0.26, Y: 0.30, Z: 0.35, W: 1.0},
			shojiBase:  math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.78, W: 1.0},
			shojiEmit:  math3d.Vec3{X: 1.35, Y: 0.88, Z: 0.38},
			granite:    math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
			bamboo:     math3d.Vec4{X: 0.28, Y: 0.40, Z: 0.24, W: 1.0},
			gravel:     math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.92, W: 1.0},
			steel:      math3d.Vec4{X: 0.80, Y: 0.84, Z: 0.88, W: 1.0},
			blossom:    math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.97, W: 1.0},
			brass:      math3d.Vec4{X: 0.82, Y: 0.66, Z: 0.30, W: 1.0},
			rope:       math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.15, W: 1.0},
			moss:       math3d.Vec4{X: 0.26, Y: 0.34, Z: 0.26, W: 1.0},
			snow:       math3d.Vec4{X: 0.94, Y: 0.96, Z: 0.99, W: 1.0},
			hasSnow:    true,
			skyZenith:  "#5d7894",
			skyHorizon: "#d6e2ec",
			skyGround:  "#a5b3bf",
			ambientHex: "#c2d4e6",
			fogHex:     "#d8e2eb",
			keyHex:     "#e6f0ff",
			rimHex:     "#9bb8d4",
			pointHex:   "#ffb964",
			ambInt:     0.52,
			iblInt:     0.58,
			keyInt:     2.05,
			rimInt:     0.62,
			pointInt:   2.10,
			fogDensity: 0.022,
			exposure:   1.00,
		}, nil
	case DojoSeasonNight:
		return s, dojoSeasonPalette{
			cedar:      math3d.Vec4{X: 0.17, Y: 0.13, Z: 0.12, W: 1.0},
			lacquer:    math3d.Vec4{X: 0.56, Y: 0.10, Z: 0.10, W: 1.0},
			roofTile:   math3d.Vec4{X: 0.13, Y: 0.16, Z: 0.22, W: 1.0},
			shojiBase:  math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.62, W: 1.0},
			shojiEmit:  math3d.Vec3{X: 3.40, Y: 2.15, Z: 0.78},
			granite:    math3d.Vec4{X: 0.38, Y: 0.41, Z: 0.46, W: 1.0},
			bamboo:     math3d.Vec4{X: 0.22, Y: 0.34, Z: 0.20, W: 1.0},
			gravel:     math3d.Vec4{X: 0.55, Y: 0.58, Z: 0.64, W: 1.0},
			steel:      math3d.Vec4{X: 0.76, Y: 0.82, Z: 0.90, W: 1.0},
			blossom:    math3d.Vec4{X: 0.74, Y: 0.60, Z: 0.74, W: 1.0},
			brass:      math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.28, W: 1.0},
			rope:       math3d.Vec4{X: 0.12, Y: 0.11, Z: 0.12, W: 1.0},
			moss:       math3d.Vec4{X: 0.17, Y: 0.28, Z: 0.20, W: 1.0},
			snow:       math3d.Vec4{X: 0.78, Y: 0.84, Z: 0.92, W: 1.0},
			hasSnow:    false,
			skyZenith:  "#070b18",
			skyHorizon: "#16223a",
			skyGround:  "#0a101b",
			ambientHex: "#364b70",
			fogHex:     "#141f35",
			keyHex:     "#8eb4e6",
			rimHex:     "#4c6ea8",
			pointHex:   "#ffad48",
			ambInt:     0.26,
			iblInt:     0.30,
			keyInt:     1.15,
			rimInt:     0.55,
			pointInt:   3.40,
			fogDensity: 0.020,
			exposure:   1.08,
		}, nil
	default:
		return "", dojoSeasonPalette{}, fmt.Errorf("scene: unsupported dojo season %q (want one of: %s)", season, strings.Join(DojoSeasons(), ", "))
	}
}

type dojoResolvedSpec struct {
	preset  string
	season  string
	palette dojoSeasonPalette
	width   float64
	depth   float64
	height  float64
	defDims dojoDefaults
	seed    int64
}

func dojoResolveSpec(spec DojoSpec) (dojoResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultDojoType
	}
	defs, ok := dojoDefaultDims(preset)
	if !ok {
		return dojoResolvedSpec{}, fmt.Errorf("scene: unsupported dojo type %q (want one of: %s)", spec.Type, strings.Join(DojoTypes(), ", "))
	}

	season, pal, err := dojoResolveSeason(spec.Season)
	if err != nil {
		return dojoResolvedSpec{}, err
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	}
	if !dojoIsPosFinite(w) {
		return dojoResolvedSpec{}, fmt.Errorf("scene: dojo width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !dojoIsPosFinite(d) {
		return dojoResolvedSpec{}, fmt.Errorf("scene: dojo depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defs.Height
	}
	if !dojoIsPosFinite(h) {
		return dojoResolvedSpec{}, fmt.Errorf("scene: dojo height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultDojoSeed
	}

	return dojoResolvedSpec{
		preset:  preset,
		season:  season,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func dojoIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// dojoRNG is a deterministic xorshift64* PRNG for dojo asset generation.
type dojoRNG struct {
	state uint64
}

func dojoNewRNG(seed int64) *dojoRNG {
	s := uint64(seed) ^ 0x444f4a4f5a454e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &dojoRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *dojoRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *dojoRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *dojoRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *dojoRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

// dojoMeshBuilder accumulates geometry for one PBR material slot.
type dojoMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type dojoBuilderSet struct {
	cedar   dojoMeshBuilder
	lacquer dojoMeshBuilder
	roof    dojoMeshBuilder
	shoji   dojoMeshBuilder
	granite dojoMeshBuilder
	bamboo  dojoMeshBuilder
	gravel  dojoMeshBuilder
	steel   dojoMeshBuilder
	blossom dojoMeshBuilder
	brass   dojoMeshBuilder
	rope    dojoMeshBuilder
	moss    dojoMeshBuilder
	snow    dojoMeshBuilder
}

func dojoAllBuilders(bs *dojoBuilderSet) []*dojoMeshBuilder {
	return []*dojoMeshBuilder{
		&bs.cedar,
		&bs.lacquer,
		&bs.roof,
		&bs.shoji,
		&bs.granite,
		&bs.bamboo,
		&bs.gravel,
		&bs.steel,
		&bs.blossom,
		&bs.brass,
		&bs.rope,
		&bs.moss,
		&bs.snow,
	}
}

func dojoVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func dojoVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dojoVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func dojoVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dojoVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func dojoVecNorm(a [3]float64) [3]float64 {
	l := dojoVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func dojoRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func dojoClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func dojoLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func dojoToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func dojoPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := dojoVecNorm(dojoVecCross(up, dir))
	v := dojoVecNorm(dojoVecCross(dir, u))
	return u, v
}

func (b *dojoMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := dojoVecCross(dojoVecSub(c, a), dojoVecSub(d, a))
	if dojoVecLen(cr) < 1e-12 {
		return
	}
	nv := dojoToVec3(dojoVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, dojoToVec3(a), dojoToVec3(c), dojoToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *dojoMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *dojoMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = dojoVecAdd(dojoRotEuler(corners[i], rx, ry, rz), center)
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *dojoMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := dojoVecSub(p1, p0)
	length := dojoVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := dojoVecScale(axis, 1.0/length)
	u, v := dojoPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := dojoVecAdd(dojoVecScale(u, ca), dojoVecScale(v, sa))
		ring0[i] = dojoVecAdd(p0, dojoVecScale(radial, r0))
		ring1[i] = dojoVecAdd(p1, dojoVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func (b *dojoMeshBuilder) AddPrismRing(cx, cz, y0, y1, r0, r1 float64, sides int, rotY float64, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	ring0 := make([][3]float64, sides)
	ring1 := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + r0*ca, y0, cz + r0*sa}
		ring1[i] = [3]float64{cx + r1*ca, y1, cz + r1*sa}
	}
	h := math.Abs(y1 - y0)
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Ensure outward normal (+radial): when going from i to j in +ang around Y,
		// (ring0[j]-ring0[i]) x (ring1[i]-ring0[i]) points INWARD, so wind i -> ring1[i] -> ring1[j] -> j.
		b.AddQuad(ring0[i], ring1[i], ring1[j], ring0[j], 1.0/float64(sides), h)
	}
	if cap0 && r0 > 1e-6 {
		center0 := [3]float64{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.AddTri(center0, ring0[i], ring0[j], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		center1 := [3]float64{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.AddTri(center1, ring1[j], ring1[i], [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
		}
	}
}

func (b *dojoMeshBuilder) addSphereBlob(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int, jitter float64, rng *dojoRNG) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 5 {
		lonSegs = 5
	}
	p1, p2, p3 := 0.0, 0.0, 0.0
	if rng != nil {
		p1 = rng.RangeF(0, 2*math.Pi)
		p2 = rng.RangeF(0, 2*math.Pi)
		p3 = rng.RangeF(0, 2*math.Pi)
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		phi := math.Pi * float64(lat) / float64(latSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[lat] = make([][3]float64, lonSegs)
		for lon := 0; lon < lonSegs; lon++ {
			theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			disp := 1.0
			// The displacement depends on theta, so it leaves out the poles, where all of theta is one point.
			if jitter > 0 && lat > 0 && lat < latSegs {
				w1 := math.Sin(3.0*theta+p1) * math.Sin(2.0*phi+p2)
				w2 := math.Cos(5.0*theta-p2) * math.Cos(3.0*phi+p3)
				disp = 1.0 + jitter*(0.62*w1+0.38*w2)
			}
			grid[lat][lon] = [3]float64{
				center[0] + rx*disp*nx,
				center[1] + ry*disp*ny,
				center[2] + rz*disp*nz,
			}
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			nlon := (lon + 1) % lonSegs
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][nlon]
			e := grid[lat][nlon]
			// Outward winding for theta increasing around +Y from +X toward +Z:
			// a -> e -> d and a -> d -> c
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *dojoMeshBuilder) addSweptTube(pts [][3]float64, radii []float64, segs int, cap0, cap1 bool) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	rings := make([][][3]float64, len(pts))
	var prevU [3]float64
	for k := range pts {
		var dir [3]float64
		switch {
		case k == 0:
			dir = dojoVecNorm(dojoVecSub(pts[1], pts[0]))
		case k == len(pts)-1:
			dir = dojoVecNorm(dojoVecSub(pts[k], pts[k-1]))
		default:
			dir = dojoVecNorm(dojoVecSub(pts[k+1], pts[k-1]))
		}
		var u, v [3]float64
		if k == 0 {
			u, v = dojoPerpBasis(dir)
		} else {
			// Parallel transport prevU onto plane orthogonal to dir
			dot := prevU[0]*dir[0] + prevU[1]*dir[1] + prevU[2]*dir[2]
			proj := dojoVecSub(prevU, dojoVecScale(dir, dot))
			if dojoVecLen(proj) < 1e-6 {
				u, v = dojoPerpBasis(dir)
			} else {
				u = dojoVecNorm(proj)
				v = dojoVecNorm(dojoVecCross(dir, u))
			}
		}
		prevU = u
		ring := make([][3]float64, segs)
		r := radii[k]
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := dojoVecAdd(dojoVecScale(u, ca), dojoVecScale(v, sa))
			ring[i] = dojoVecAdd(pts[k], dojoVecScale(rad, r))
		}
		rings[k] = ring
	}

	vAccum := 0.0
	for k := 0; k < len(pts)-1; k++ {
		segLen := dojoVecLen(dojoVecSub(pts[k+1], pts[k]))
		vNext := vAccum + segLen
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			b.AddTri(rings[k][i], rings[k][j], rings[k+1][j], [2]float64{u0, vAccum}, [2]float64{u1, vAccum}, [2]float64{u1, vNext})
			b.AddTri(rings[k][i], rings[k+1][j], rings[k+1][i], [2]float64{u0, vAccum}, [2]float64{u1, vNext}, [2]float64{u0, vNext})
		}
		vAccum = vNext
	}
	if cap0 && radii[0] > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(pts[0], rings[0][j], rings[0][i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && radii[len(pts)-1] > 1e-6 {
		last := len(pts) - 1
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(pts[last], rings[last][i], rings[last][j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func (b *dojoMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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

func dojoSetBoundsY(bs *dojoBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range dojoAllBuilders(bs) {
		for _, p := range b.Pos {
			py := float64(p.Y)
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	return minY, maxY
}

func dojoAppendBuilder(dst, src *dojoMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		p = dojoVecAdd(dojoRotEuler(p, rx, ry, rz), offset)
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = dojoVecNorm(dojoRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, dojoToVec3(p))
		dst.Nrm = append(dst.Nrm, dojoToVec3(n))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func dojoAppendSet(dst, src *dojoBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	db := dojoAllBuilders(dst)
	sb := dojoAllBuilders(src)
	for i := range db {
		dojoAppendBuilder(db[i], sb[i], offset, rx, ry, rz, scale)
	}
}

// ============================================================================
// Preset 1: dojo-hall (Traditional Japanese wooden martial-arts pavilion)
// ============================================================================

func dojoBuildDojoHall(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	foundH := h * 0.12
	engawaW := w * 0.86
	engawaD := d * 0.82
	wallW := w * 0.68
	wallD := d * 0.62
	wallH := h * 0.42
	wallBaseY := foundH + 0.14
	eaveY := wallBaseY + wallH

	// 1. Raised granite stone foundation (ishigaki) with corner masonry accents
	bs.granite.AddBox([3]float64{0, foundH * 0.5, 0}, [3]float64{engawaW * 0.94, foundH, engawaD * 0.92}, 0, 0, 0)
	bs.granite.AddBox([3]float64{0, foundH * 0.92, 0}, [3]float64{engawaW * 0.98, foundH * 0.20, engawaD * 0.96}, 0, 0, 0)

	// Front entry stone steps (3 tiers)
	stepW := wallW * 0.34
	for i := 0; i < 3; i++ {
		stH := foundH * (1.0 - float64(i)*0.28)
		stZ := engawaD*0.5 + 0.18 + float64(i)*0.26
		bs.granite.AddBox([3]float64{0, stH * 0.5, stZ}, [3]float64{stepW + float64(i)*0.12, stH, 0.28}, 0, 0, 0)
	}

	// 2. Wooden veranda (engawa) deck planks & perimeter support posts
	plankCount := 14
	plankD := engawaD / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -engawaD*0.5 + (float64(i)+0.5)*plankD
		bs.cedar.AddBox([3]float64{0, foundH + 0.07, pz}, [3]float64{engawaW, 0.12, plankD * 0.92}, 0, 0, 0)
	}
	// Veranda fascia trim
	bs.cedar.AddBox([3]float64{0, foundH + 0.05, engawaD * 0.5}, [3]float64{engawaW + 0.08, 0.14, 0.08}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{0, foundH + 0.05, -engawaD * 0.5}, [3]float64{engawaW + 0.08, 0.14, 0.08}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{engawaW * 0.5, foundH + 0.05, 0}, [3]float64{0.08, 0.14, engawaD}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{-engawaW * 0.5, foundH + 0.05, 0}, [3]float64{0.08, 0.14, engawaD}, 0, 0, 0)

	// Veranda railing posts & crimson top rails on sides and front flanks
	railH := 0.62
	railY := wallBaseY + railH
	for _, sx := range []float64{-1, 1} {
		px := sx * (engawaW*0.5 - 0.10)
		bs.cedar.AddBox([3]float64{px, wallBaseY + railH*0.5, engawaD*0.5 - 0.10}, [3]float64{0.10, railH, 0.10}, 0, 0, 0)
		bs.cedar.AddBox([3]float64{px, wallBaseY + railH*0.5, -engawaD*0.5 + 0.10}, [3]float64{0.10, railH, 0.10}, 0, 0, 0)
		bs.cedar.AddBox([3]float64{px, wallBaseY + railH*0.5, 0}, [3]float64{0.09, railH, 0.09}, 0, 0, 0)
		bs.lacquer.AddBox([3]float64{px, railY, 0}, [3]float64{0.09, 0.07, engawaD - 0.10}, 0, 0, 0)
		bs.cedar.AddBox([3]float64{px, wallBaseY + railH*0.55, 0}, [3]float64{0.06, 0.05, engawaD - 0.14}, 0, 0, 0)
		// Front flanking rails leaving central entrance open
		flankW := (engawaW - stepW) * 0.5
		fx := sx * (stepW*0.5 + flankW*0.5)
		bs.lacquer.AddBox([3]float64{fx, railY, engawaD*0.5 - 0.10}, [3]float64{flankW, 0.07, 0.09}, 0, 0, 0)
		bs.cedar.AddBox([3]float64{sx * (stepW*0.5 + 0.06), wallBaseY + railH*0.5, engawaD*0.5 - 0.10}, [3]float64{0.10, railH, 0.10}, 0, 0, 0)
		bs.brass.addSphereBlob([3]float64{sx * (stepW*0.5 + 0.06), railY + 0.09, engawaD*0.5 - 0.10}, 0.065, 0.085, 0.065, 6, 8, 0, nil)
	}

	// 3. Structural cedar columns, beams, and sliding shoji lattice walls
	colSize := 0.18
	for ix := 0; ix <= 4; ix++ {
		cx := -wallW*0.5 + wallW*float64(ix)/4.0
		bs.cedar.AddBox([3]float64{cx, wallBaseY + wallH*0.5, wallD * 0.5}, [3]float64{colSize, wallH, colSize}, 0, 0, 0)
		bs.cedar.AddBox([3]float64{cx, wallBaseY + wallH*0.5, -wallD * 0.5}, [3]float64{colSize, wallH, colSize}, 0, 0, 0)
	}
	for iz := 1; iz <= 2; iz++ {
		cz := -wallD*0.5 + wallD*float64(iz)/3.0
		bs.cedar.AddBox([3]float64{-wallW * 0.5, wallBaseY + wallH*0.5, cz}, [3]float64{colSize, wallH, colSize}, 0, 0, 0)
		bs.cedar.AddBox([3]float64{wallW * 0.5, wallBaseY + wallH*0.5, cz}, [3]float64{colSize, wallH, colSize}, 0, 0, 0)
	}
	// Top tie beams (nageshi) and lower wainscot sill
	bs.cedar.AddBox([3]float64{0, eaveY - 0.10, wallD * 0.5}, [3]float64{wallW + 0.24, 0.20, 0.22}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{0, eaveY - 0.10, -wallD * 0.5}, [3]float64{wallW + 0.24, 0.20, 0.22}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{-wallW * 0.5, eaveY - 0.10, 0}, [3]float64{0.22, 0.20, wallD + 0.24}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{wallW * 0.5, eaveY - 0.10, 0}, [3]float64{0.22, 0.20, wallD + 0.24}, 0, 0, 0)

	// Helper to add a shoji lattice bay along X or Z
	addShojiBayX := func(x0, x1, z, y0, y1 float64) {
		bw := x1 - x0
		bh := y1 - y0
		cx := 0.5 * (x0 + x1)
		cy := 0.5 * (y0 + y1)
		// Lower solid cedar kick panel
		kickH := bh * 0.24
		bs.cedar.AddBox([3]float64{cx, y0 + kickH*0.5, z}, [3]float64{bw, kickH, 0.08}, 0, 0, 0)
		// Glowing shoji paper panel above kick panel
		paperH := bh - kickH
		paperY := y0 + kickH + paperH*0.5
		bs.shoji.AddBox([3]float64{cx, paperY, z}, [3]float64{bw - 0.06, paperH - 0.06, 0.04}, 0, 0, 0)
		// Kumiko lattice muntins
		for v := 1; v <= 3; v++ {
			mx := x0 + bw*float64(v)/4.0
			bs.cedar.AddBox([3]float64{mx, paperY, z}, [3]float64{0.032, paperH, 0.065}, 0, 0, 0)
		}
		for hIdx := 1; hIdx <= 4; hIdx++ {
			my := y0 + kickH + paperH*float64(hIdx)/5.0
			bs.cedar.AddBox([3]float64{cx, my, z}, [3]float64{bw, 0.030, 0.065}, 0, 0, 0)
		}
		bs.cedar.AddBox([3]float64{cx, cy + bh*0.5 - 0.03, z}, [3]float64{bw, 0.06, 0.08}, 0, 0, 0)
	}
	addShojiBayZ := func(z0, z1, x, y0, y1 float64) {
		bd := z1 - z0
		bh := y1 - y0
		cz := 0.5 * (z0 + z1)
		kickH := bh * 0.24
		bs.cedar.AddBox([3]float64{x, y0 + kickH*0.5, cz}, [3]float64{0.08, kickH, bd}, 0, 0, 0)
		paperH := bh - kickH
		paperY := y0 + kickH + paperH*0.5
		bs.shoji.AddBox([3]float64{x, paperY, cz}, [3]float64{0.04, paperH - 0.06, bd - 0.06}, 0, 0, 0)
		for v := 1; v <= 3; v++ {
			mz := z0 + bd*float64(v)/4.0
			bs.cedar.AddBox([3]float64{x, paperY, mz}, [3]float64{0.065, paperH, 0.032}, 0, 0, 0)
		}
		for hIdx := 1; hIdx <= 4; hIdx++ {
			my := y0 + kickH + paperH*float64(hIdx)/5.0
			bs.cedar.AddBox([3]float64{x, my, cz}, [3]float64{0.065, 0.030, bd}, 0, 0, 0)
		}
	}

	// Front & back 4 bays
	bayW := wallW / 4.0
	for i := 0; i < 4; i++ {
		x0 := -wallW*0.5 + float64(i)*bayW + 0.08
		x1 := -wallW*0.5 + float64(i+1)*bayW - 0.08
		addShojiBayX(x0, x1, wallD*0.5, wallBaseY, eaveY-0.18)
		addShojiBayX(x0, x1, -wallD*0.5, wallBaseY, eaveY-0.18)
	}
	// Left & right 3 bays
	bayD := wallD / 3.0
	for i := 0; i < 3; i++ {
		z0 := -wallD*0.5 + float64(i)*bayD + 0.08
		z1 := -wallD*0.5 + float64(i+1)*bayD - 0.08
		addShojiBayZ(z0, z1, -wallW*0.5, wallBaseY, eaveY-0.18)
		addShojiBayZ(z0, z1, wallW*0.5, wallBaseY, eaveY-0.18)
	}

	// Crimson lacquered dojo nameplate plaque (hengaku) above front entrance
	bs.lacquer.AddBox([3]float64{0, eaveY - 0.34, wallD*0.5 + 0.14}, [3]float64{0.92, 0.42, 0.07}, -0.14, 0, 0)
	bs.brass.AddBox([3]float64{0, eaveY - 0.34, wallD*0.5 + 0.18}, [3]float64{0.76, 0.28, 0.025}, -0.14, 0, 0)

	// 4. Exposed eaves rafters (taruki)
	rafterCount := 13
	for i := 0; i < rafterCount; i++ {
		t := float64(i)/float64(rafterCount-1)*2.0 - 1.0
		rx := t * (w * 0.44)
		bs.cedar.AddBox([3]float64{rx, eaveY + 0.05, wallD*0.5 + 0.48}, [3]float64{0.07, 0.08, 1.05}, 0.26, 0, 0)
		bs.cedar.AddBox([3]float64{rx, eaveY + 0.05, -wallD*0.5 - 0.48}, [3]float64{0.07, 0.08, 1.05}, -0.26, 0, 0)
	}

	// 5. Swept upturned tiled hip-and-gable roof (irimoya)
	roofBaseY := eaveY - 0.06
	roofH := h - roofBaseY - 0.14
	ridgeHalfX := w * 0.24
	eaveHalfX := w * 0.50
	eaveHalfZ := d * 0.50

	// Helper evaluating the swept concave irimoya roof surface height at normalized (u, v) in [-1, 1]
	roofHeight := func(nx, nz float64) float64 {
		ax := math.Abs(nx)
		az := math.Abs(nz)
		// Hip-and-gable transition: upper ridge extends along X up to ridgeRatio
		ridgeRatio := ridgeHalfX / eaveHalfX
		dx := math.Max(0, (ax-ridgeRatio)/(1.0-ridgeRatio))
		s := math.Max(az, dx)
		if s > 1.0 {
			s = 1.0
		}
		// Concave Japanese curve: steep near ridge, sweeps gently flat near eaves
		slope := math.Pow(1.0-s, 1.55)
		// Classic corner upturn (sori) near corners where both ax and az are large
		corner := math.Pow(ax*az, 2.2)
		upturn := 0.26 * corner * roofH
		return roofBaseY + roofH*slope + upturn
	}

	nxSegs, nzSegs := 20, 16
	gridTop := make([][][3]float64, nxSegs+1)
	gridBot := make([][][3]float64, nxSegs+1)
	roofThick := 0.14
	for ix := 0; ix <= nxSegs; ix++ {
		u := float64(ix)/float64(nxSegs)*2.0 - 1.0
		gridTop[ix] = make([][3]float64, nzSegs+1)
		gridBot[ix] = make([][3]float64, nzSegs+1)
		for iz := 0; iz <= nzSegs; iz++ {
			v := float64(iz)/float64(nzSegs)*2.0 - 1.0
			px := u * eaveHalfX
			pz := v * eaveHalfZ
			py := roofHeight(u, v)
			// Slight subtle kawara tile ripple along X
			ripple := 0.015 * math.Sin(float64(ix)*math.Pi)
			gridTop[ix][iz] = [3]float64{px, py + ripple, pz}
			gridBot[ix][iz] = [3]float64{px, py - roofThick, pz}
		}
	}
	for ix := 0; ix < nxSegs; ix++ {
		for iz := 0; iz < nzSegs; iz++ {
			// Top surface (+Y outward: (ix,iz) -> (ix,iz+1) -> (ix+1,iz+1) -> (ix+1,iz))
			bs.roof.AddQuad(gridTop[ix][iz], gridTop[ix][iz+1], gridTop[ix+1][iz+1], gridTop[ix+1][iz], 0.4, 0.4)
			// Underside (-Y outward)
			bs.cedar.AddQuad(gridBot[ix][iz], gridBot[ix+1][iz], gridBot[ix+1][iz+1], gridBot[ix][iz+1], 0.4, 0.4)
			if hasSnow && (iz > 1 && iz < nzSegs-1 && ix > 1 && ix < nxSegs-1) {
				s00 := dojoVecAdd(gridTop[ix][iz], [3]float64{0, 0.045, 0})
				s01 := dojoVecAdd(gridTop[ix][iz+1], [3]float64{0, 0.045, 0})
				s11 := dojoVecAdd(gridTop[ix+1][iz+1], [3]float64{0, 0.045, 0})
				s10 := dojoVecAdd(gridTop[ix+1][iz], [3]float64{0, 0.045, 0})
				bs.snow.AddQuad(s00, s01, s11, s10, 0.4, 0.4)
			}
		}
	}
	// Close roof eaves fascia perimeter
	for ix := 0; ix < nxSegs; ix++ {
		// +Z eave
		bs.roof.AddQuad(gridBot[ix][nzSegs], gridBot[ix+1][nzSegs], gridTop[ix+1][nzSegs], gridTop[ix][nzSegs], 0.4, 0.15)
		// -Z eave
		bs.roof.AddQuad(gridBot[ix+1][0], gridBot[ix][0], gridTop[ix][0], gridTop[ix+1][0], 0.4, 0.15)
	}
	for iz := 0; iz < nzSegs; iz++ {
		// +X eave
		bs.roof.AddQuad(gridBot[nxSegs][iz+1], gridBot[nxSegs][iz], gridTop[nxSegs][iz], gridTop[nxSegs][iz+1], 0.4, 0.15)
		// -X eave
		bs.roof.AddQuad(gridBot[0][iz], gridBot[0][iz+1], gridTop[0][iz+1], gridTop[0][iz], 0.4, 0.15)
	}

	// Main roof ridge beam (mune) & brass ornamental ridge end finials (onigawara)
	ridgeY := roofBaseY + roofH + 0.10
	bs.roof.AddBox([3]float64{0, ridgeY, 0}, [3]float64{ridgeHalfX*2.0 + 0.36, 0.24, 0.28}, 0, 0, 0)
	if hasSnow {
		bs.snow.AddBox([3]float64{0, ridgeY + 0.15, 0}, [3]float64{ridgeHalfX*2.0 + 0.28, 0.08, 0.24}, 0, 0, 0)
	}
	for _, sx := range []float64{-1, 1} {
		fx := sx * (ridgeHalfX + 0.20)
		bs.brass.AddBox([3]float64{fx, ridgeY + 0.12, 0}, [3]float64{0.16, 0.34, 0.22}, 0, 0, -sx*0.20)
		bs.brass.addSphereBlob([3]float64{fx + sx*0.04, ridgeY + 0.32, 0}, 0.08, 0.11, 0.08, 6, 8, 0, nil)
		// Irimoya gable timber accents
		bs.cedar.AddBox([3]float64{sx * (ridgeHalfX + 0.02), ridgeY - 0.32, 0}, [3]float64{0.14, 0.46, 0.62}, 0, 0, 0)
		bs.lacquer.AddBox([3]float64{sx * (ridgeHalfX + 0.09), ridgeY - 0.28, 0}, [3]float64{0.05, 0.32, 0.40}, 0, 0, 0)
	}
	_ = rng
}

// ============================================================================
// Preset 2: arched-bridge (Curved crimson-lacquered Japanese taikobashi)
// ============================================================================

func dojoBuildArchedBridge(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	archRise := h * 0.48
	railH := h * 0.44
	deckW := w * 0.88
	halfD := d * 0.5

	archY := func(t float64) float64 {
		// t in [0, 1] -> smooth circular-like parabolic arch
		return 0.18 + archRise*math.Sin(math.Pi*t)
	}
	archSlope := func(t float64) float64 {
		dyDt := archRise * math.Pi * math.Cos(math.Pi*t)
		dzDt := d
		return math.Atan2(dyDt, dzDt)
	}

	// 1. Carved granite abutments at both ends
	for _, sz := range []float64{-1, 1} {
		bs.granite.AddBox([3]float64{0, 0.16, sz * (halfD - 0.18)}, [3]float64{w * 0.96, 0.32, 0.44}, 0, 0, 0)
		bs.granite.AddBox([3]float64{0, 0.06, sz * (halfD + 0.04)}, [3]float64{w * 1.02, 0.12, 0.24}, 0, 0, 0)
	}

	// 2. Twin curved dark-cedar structural arch stringers
	strPts := 18
	for _, sx := range []float64{-1, 1} {
		bx := sx * (deckW * 0.40)
		pts := make([][3]float64, strPts)
		rads := make([]float64, strPts)
		for i := 0; i < strPts; i++ {
			t := float64(i) / float64(strPts-1)
			pz := -halfD + t*d
			py := archY(t) - 0.10
			pts[i] = [3]float64{bx, py, pz}
			rads[i] = 0.095
		}
		bs.cedar.addSweptTube(pts, rads, 6, true, true)
	}

	// 3. Arched wooden plank deck
	plankCount := 26
	plankStep := d / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		t := (float64(i) + 0.5) / float64(plankCount)
		pz := -halfD + t*d
		py := archY(t)
		pitch := -archSlope(t)
		jitter := rng.Signed(0.006)
		bs.cedar.AddBox([3]float64{0, py + jitter, pz}, [3]float64{deckW, 0.065, plankStep * 0.88}, pitch, 0, 0)
		if hasSnow && (i%2 == 0) {
			bs.snow.AddBox([3]float64{0, py + 0.045, pz}, [3]float64{deckW * 0.84, 0.025, plankStep * 0.72}, pitch, 0, 0)
		}
	}

	// 4. Crimson-lacquered side rails (kouran), vertical posts & brass giboshi finials
	postTs := []float64{0.04, 0.27, 0.50, 0.73, 0.96}
	for _, sx := range []float64{-1, 1} {
		rx := sx * (deckW*0.5 + 0.04)
		topRailPts := make([][3]float64, strPts)
		midRailPts := make([][3]float64, strPts)
		topRads := make([]float64, strPts)
		midRads := make([]float64, strPts)
		for i := 0; i < strPts; i++ {
			t := float64(i) / float64(strPts-1)
			pz := -halfD + t*d
			py := archY(t)
			topRailPts[i] = [3]float64{rx, py + railH, pz}
			midRailPts[i] = [3]float64{rx, py + railH*0.52, pz}
			topRads[i] = 0.052
			midRads[i] = 0.036
		}
		bs.lacquer.addSweptTube(topRailPts, topRads, 8, true, true)
		bs.lacquer.addSweptTube(midRailPts, midRads, 6, true, true)
		if hasSnow {
			snowPts := make([][3]float64, strPts)
			snowRads := make([]float64, strPts)
			for i := range topRailPts {
				snowPts[i] = dojoVecAdd(topRailPts[i], [3]float64{0, 0.045, 0})
				snowRads[i] = 0.036
			}
			bs.snow.addSweptTube(snowPts, snowRads, 6, true, true)
		}

		for pi, t := range postTs {
			pz := -halfD + t*d
			py := archY(t)
			isHero := (pi == 0 || pi == 2 || pi == len(postTs)-1)
			postW := 0.085
			extraH := 0.05
			if isHero {
				postW = 0.115
				extraH = 0.14
			}
			postH := railH + extraH
			bs.lacquer.AddBox([3]float64{rx, py + postH*0.5 - 0.06, pz}, [3]float64{postW, postH + 0.12, postW}, 0, 0, 0)
			if isHero {
				// Decorative brass giboshi finial (collar + lotus bulb + pointed tip)
				baseY := py + postH
				bs.brass.AddPrismRing(rx, pz, baseY, baseY+0.05, 0.068, 0.058, 10, 0, true, true)
				bs.brass.addSphereBlob([3]float64{rx, baseY + 0.11, pz}, 0.072, 0.078, 0.072, 7, 10, 0, nil)
				bs.brass.AddPrismRing(rx, pz, baseY+0.17, baseY+0.25, 0.042, 0.006, 10, 0, false, true)
			}
		}
	}
}

// ============================================================================
// Preset 3: stone-lantern (Carved granite Japanese toro garden lantern)
// ============================================================================

func dojoBuildStoneLantern(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	rScale := math.Min(w, d) * 0.5
	rotHex := math.Pi / 6.0

	// 1. Hexagonal stepped granite base (kiso)
	y := 0.0
	baseH1 := h * 0.08
	bs.granite.AddPrismRing(0, 0, y, y+baseH1, rScale*0.82, rScale*0.76, 6, rotHex, true, true)
	y += baseH1
	baseH2 := h * 0.07
	bs.granite.AddPrismRing(0, 0, y, y+baseH2, rScale*0.64, rScale*0.50, 6, rotHex, true, true)
	y += baseH2

	// 2. Sculpted pillar (sao) with decorative center collar (fushi)
	pillarH := h * 0.32
	bs.granite.AddPrismRing(0, 0, y, y+pillarH, rScale*0.26, rScale*0.22, 8, 0, true, true)
	bs.granite.AddPrismRing(0, 0, y+pillarH*0.44, y+pillarH*0.56, rScale*0.30, rScale*0.30, 8, 0, true, true)
	y += pillarH

	// 3. Flared lotus-petal middle platform (chudai)
	platH := h * 0.11
	bs.granite.AddPrismRing(0, 0, y, y+platH*0.65, rScale*0.24, rScale*0.58, 6, rotHex, true, true)
	bs.granite.AddPrismRing(0, 0, y+platH*0.65, y+platH, rScale*0.60, rScale*0.56, 6, rotHex, true, true)
	y += platH

	// 4. Latticed firebox (hibukuro) with glowing warm core
	boxH := h * 0.19
	coreR := rScale * 0.36
	bs.shoji.AddPrismRing(0, 0, y+0.02, y+boxH-0.02, coreR, coreR, 6, rotHex, true, true)
	// 6 carved stone corner mullions + top/bottom window frames
	for i := 0; i < 6; i++ {
		ang := rotHex + 2.0*math.Pi*float64(i)/6.0
		mx := math.Cos(ang) * rScale * 0.44
		mz := math.Sin(ang) * rScale * 0.44
		bs.granite.AddBox([3]float64{mx, y + boxH*0.5, mz}, [3]float64{0.075, boxH, 0.075}, 0, -ang, 0)
	}
	bs.granite.AddPrismRing(0, 0, y, y+0.05, rScale*0.48, rScale*0.48, 6, rotHex, true, true)
	bs.granite.AddPrismRing(0, 0, y+boxH-0.05, y+boxH, rScale*0.48, rScale*0.48, 6, rotHex, true, true)
	y += boxH

	// 5. Flared pagoda-style stone roof cap (kasa) with upturned eaves corners
	roofH := h * 0.14
	bs.granite.AddPrismRing(0, 0, y, y+roofH*0.38, rScale*0.96, rScale*0.76, 6, rotHex, true, true)
	bs.granite.AddPrismRing(0, 0, y+roofH*0.38, y+roofH, rScale*0.76, rScale*0.24, 6, rotHex, true, true)
	// Corner upturned scroll tips (warabite)
	for i := 0; i < 6; i++ {
		ang := rotHex + 2.0*math.Pi*float64(i)/6.0
		tx := math.Cos(ang) * rScale * 0.96
		tz := math.Sin(ang) * rScale * 0.96
		bs.granite.addSphereBlob([3]float64{tx, y + 0.04, tz}, 0.055, 0.055, 0.055, 5, 6, 0, nil)
	}
	if hasSnow {
		bs.snow.AddPrismRing(0, 0, y+roofH*0.42, y+roofH+0.04, rScale*0.78, rScale*0.26, 6, rotHex, false, true)
	}
	y += roofH

	// 6. Lotus finial (hoju) with brass accent ring
	finH := h * 0.09
	bs.brass.AddPrismRing(0, 0, y, y+finH*0.25, rScale*0.22, rScale*0.18, 8, 0, true, true)
	bs.granite.addSphereBlob([3]float64{0, y + finH*0.58, 0}, rScale*0.15, finH*0.36, rScale*0.15, 6, 8, 0, nil)
	bs.granite.AddPrismRing(0, 0, y+finH*0.75, y+finH*1.15, rScale*0.09, 0.008, 8, 0, false, true)
	_ = rng
}

// ============================================================================
// Preset 4: bamboo-fence (Modular tied bamboo garden fence - takegaki)
// ============================================================================

func dojoBuildBambooFence(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	postR := 0.068
	postX := w*0.5 - postR - 0.02

	// 1. Timber end posts & granite base footings
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		bs.granite.AddPrismRing(px, 0, 0, 0.14, postR*1.45, postR*1.25, 8, 0, true, true)
		bs.cedar.AddCylinderBetween([3]float64{px, 0.12, 0}, [3]float64{px, h - 0.08, 0}, postR, postR*0.95, 10, true, true)
		// Pitched cedar rain cap atop each post
		bs.cedar.AddBox([3]float64{px, h - 0.05, 0}, [3]float64{postR * 2.8, 0.07, postR * 2.8}, 0, 0, 0)
		bs.roof.AddPrismRing(px, 0, h-0.02, h+0.06, postR*1.9, 0.02, 4, math.Pi/4.0, true, true)
	}

	// 2. Vertical segmented bamboo stalks (takegaki)
	innerW := (postX - postR) * 2.0
	stalkR := 0.036
	stalkCount := int(math.Max(12, math.Round(innerW/(stalkR*2.05))))
	for i := 0; i < stalkCount; i++ {
		t := (float64(i) + 0.5) / float64(stalkCount)
		sx := -innerW*0.5 + t*innerW
		r := stalkR * (0.92 + 0.16*rng.Unit())
		stalkH := h*0.91 + rng.Signed(0.015)
		zOff := rng.Signed(0.008)
		bs.bamboo.AddCylinderBetween([3]float64{sx, 0.06, zOff}, [3]float64{sx, stalkH, zOff}, r, r*0.96, 8, true, true)
		// Raised bamboo node rings (fushi)
		nodeStart := 0.28 + rng.Unit()*0.20
		for ny := nodeStart; ny < stalkH-0.14; ny += 0.34 {
			bs.bamboo.AddPrismRing(sx, zOff, ny-0.014, ny+0.014, r*1.16, r*1.16, 8, 0, true, true)
		}
	}

	// 3. Horizontal split-bamboo cross-rails (osabuchi) on front and back + top coping rail
	railYs := []float64{h * 0.18, h * 0.52, h * 0.84}
	for _, ry := range railYs {
		for _, sz := range []float64{-1, 1} {
			rz := sz * (stalkR + 0.024)
			bs.bamboo.AddCylinderBetween([3]float64{-postX, ry, rz}, [3]float64{postX, ry, rz}, 0.030, 0.030, 8, true, true)
		}
	}
	// Thick top bamboo coping rail (tamabuchi)
	topY := h * 0.93
	bs.bamboo.AddCylinderBetween([3]float64{-postX, topY, 0}, [3]float64{postX, topY, 0}, 0.056, 0.056, 10, true, true)
	if hasSnow {
		bs.snow.AddBox([3]float64{0, topY + 0.055, 0}, [3]float64{innerW + 0.06, 0.035, 0.09}, 0, 0, 0)
	}

	// 4. Dark hemp rope lashings (shuro-nawa) at regular tie intervals
	tieCount := 7
	for i := 0; i < tieCount; i++ {
		t := float64(i) / float64(tieCount-1)
		tx := dojoLerp(-innerW*0.44, innerW*0.44, t)
		for _, ry := range railYs {
			// Crossed X-wrap rope bands around front & back cross-rails
			bs.rope.AddBox([3]float64{tx, ry, 0}, [3]float64{0.055, 0.095, stalkR*2.0 + 0.09}, 0, 0, 0.42)
			bs.rope.AddBox([3]float64{tx, ry, 0}, [3]float64{0.055, 0.095, stalkR*2.0 + 0.09}, 0, 0, -0.42)
		}
		// Top coping lashings
		bs.rope.AddBox([3]float64{tx, topY, 0}, [3]float64{0.048, 0.13, 0.13}, 0, 0, 0)
	}
}

// ============================================================================
// Preset 5: zen-garden (Framed raked-gravel karesansui dry landscape)
// ============================================================================

func dojoBuildZenGarden(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	frameH := 0.18
	curbT := 0.20
	innerW := w - curbT*2.0
	innerD := d - curbT*2.0

	// 1. Rectangular granite curb & dark cedar inner border frame
	bs.granite.AddBox([3]float64{0, frameH * 0.5, d*0.5 - curbT*0.5}, [3]float64{w, frameH, curbT}, 0, 0, 0)
	bs.granite.AddBox([3]float64{0, frameH * 0.5, -d*0.5 + curbT*0.5}, [3]float64{w, frameH, curbT}, 0, 0, 0)
	bs.granite.AddBox([3]float64{-w*0.5 + curbT*0.5, frameH * 0.5, 0}, [3]float64{curbT, frameH, innerD}, 0, 0, 0)
	bs.granite.AddBox([3]float64{w*0.5 - curbT*0.5, frameH * 0.5, 0}, [3]float64{curbT, frameH, innerD}, 0, 0, 0)

	bs.cedar.AddBox([3]float64{0, frameH + 0.025, d*0.5 - curbT*0.5}, [3]float64{w + 0.04, 0.05, curbT * 0.82}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{0, frameH + 0.025, -d*0.5 + curbT*0.5}, [3]float64{w + 0.04, 0.05, curbT * 0.82}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{-w*0.5 + curbT*0.5, frameH + 0.025, 0}, [3]float64{curbT * 0.82, 0.05, innerD + 0.04}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{w*0.5 - curbT*0.5, frameH + 0.025, 0}, [3]float64{curbT * 0.82, 0.05, innerD + 0.04}, 0, 0, 0)

	// Boulder island centers (classic asymmetric sanzon-seki composition)
	island1 := [2]float64{-innerW * 0.16, -innerD * 0.08}
	island2 := [2]float64{innerW * 0.24, innerD * 0.14}

	// 2. Raked gravel heightfield with parallel & concentric circular ripple ridges
	nx, nz := 36, 28
	baseY := 0.12
	grid := make([][][3]float64, nx+1)
	for ix := 0; ix <= nx; ix++ {
		u := float64(ix) / float64(nx)
		px := -innerW*0.5 + u*innerW
		grid[ix] = make([][3]float64, nz+1)
		for iz := 0; iz <= nz; iz++ {
			v := float64(iz) / float64(nz)
			pz := -innerD*0.5 + v*innerD

			// Parallel raked lines along X
			linWave := 0.018 * math.Sin(pz*24.0)
			// Concentric ripples around island 1 & island 2
			d1 := math.Hypot(px-island1[0], pz-island1[1])
			d2 := math.Hypot(px-island2[0], pz-island2[1])
			w1 := math.Exp(-d1 * d1 / 1.45)
			w2 := math.Exp(-d2 * d2 / 0.85)
			ring1 := 0.024 * math.Sin(d1*26.0)
			ring2 := 0.022 * math.Sin(d2*26.0)

			blend := dojoClamp(w1+w2, 0, 1)
			ripple := dojoLerp(linWave, (w1*ring1+w2*ring2)/(w1+w2+1e-6), blend)
			grid[ix][iz] = [3]float64{px, baseY + ripple, pz}
		}
	}
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			bs.gravel.AddQuad(grid[ix][iz], grid[ix][iz+1], grid[ix+1][iz+1], grid[ix+1][iz], 0.3, 0.3)
		}
	}
	// Solid bottom plate under gravel
	bs.gravel.AddBox([3]float64{0, baseY * 0.45, 0}, [3]float64{innerW, baseY * 0.9, innerD}, 0, 0, 0)

	// 3. Sculptural mossy garden boulders (iwakura triad + secondary stone)
	boulders := []struct {
		x, z       float64
		rx, ry, rz float64
		mossR      float64
	}{
		{island1[0], island1[1], 0.46, h * 0.78, 0.38, 0.62},
		{island1[0] - 0.44, island1[1] + 0.24, 0.30, h * 0.38, 0.26, 0.42},
		{island1[0] + 0.36, island1[1] - 0.22, 0.26, h * 0.32, 0.24, 0.36},
		{island2[0], island2[1], 0.36, h * 0.50, 0.32, 0.50},
		{island2[0] + 0.34, island2[1] - 0.16, 0.22, h * 0.26, 0.20, 0.30},
	}
	for _, bl := range boulders {
		// Moss cushion collar around boulder base
		bs.moss.addSphereBlob([3]float64{bl.x, baseY + 0.02, bl.z}, bl.mossR, 0.09, bl.mossR*0.88, 6, 10, 0.14, rng)
		// Sculpted granite boulder
		bs.granite.addSphereBlob([3]float64{bl.x, baseY + bl.ry*0.48, bl.z}, bl.rx, bl.ry*0.56, bl.rz, 7, 10, 0.22, rng)
		if hasSnow {
			bs.snow.addSphereBlob([3]float64{bl.x, baseY + bl.ry*0.92, bl.z}, bl.rx*0.66, bl.ry*0.14, bl.rz*0.64, 5, 8, 0.10, rng)
		}
	}

	// 4. Flat stepping stones (tobi-ishi) curving across front edge
	stepCount := 5
	for i := 0; i < stepCount; i++ {
		t := float64(i) / float64(stepCount-1)
		sx := dojoLerp(-innerW*0.38, innerW*0.38, t)
		sz := innerD*0.34 + 0.12*math.Sin(t*math.Pi*1.5)
		sr := 0.19 + 0.04*rng.Unit()
		bs.granite.AddPrismRing(sx, sz, baseY-0.01, baseY+0.065, sr, sr*0.92, 9, rng.RangeF(0, math.Pi), true, true)
	}
}

// ============================================================================
// Preset 6: katana-stand (Lacquered wooden samurai sword rack - katana-kake)
// ============================================================================

func dojoBuildKatanaStand(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	_ = hasSnow
	_ = rng
	rackW := w * 0.50
	standH := h * 0.88

	// 1. Lacquered wooden stand base feet & upright notched pillars
	for _, sx := range []float64{-1, 1} {
		px := sx * (rackW * 0.5)
		// Base foot
		bs.lacquer.AddBox([3]float64{px, 0.032, 0}, [3]float64{0.085, 0.064, d}, 0, 0, 0)
		// Decorative flared foot tips with brass end caps
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddBox([3]float64{px, 0.036, sz * (d*0.5 - 0.018)}, [3]float64{0.092, 0.070, 0.038}, 0, 0, 0)
		}
		// Upright side standard
		bs.lacquer.AddBox([3]float64{px, 0.06 + standH*0.48, 0}, [3]float64{0.048, standH * 0.96, 0.082}, 0, 0, 0)
		// Upper & lower sword cradle horns
		for _, cy := range []float64{standH * 0.48, standH * 0.88} {
			bs.lacquer.AddBox([3]float64{px, cy, -0.052}, [3]float64{0.046, 0.075, 0.026}, 0.25, 0, 0)
			bs.lacquer.AddBox([3]float64{px, cy, 0.052}, [3]float64{0.046, 0.075, 0.026}, -0.25, 0, 0)
		}
	}
	// Horizontal stretchers & central brass samurai crest medallion (mon)
	bs.lacquer.AddBox([3]float64{0, standH * 0.22, 0}, [3]float64{rackW, 0.09, 0.036}, 0, 0, 0)
	bs.cedar.AddBox([3]float64{0, standH * 0.65, 0}, [3]float64{rackW, 0.055, 0.030}, 0, 0, 0)
	bs.brass.addSphereBlob([3]float64{0, standH * 0.22, 0.022}, 0.048, 0.048, 0.012, 6, 12, 0, nil)
	bs.brass.addSphereBlob([3]float64{0, standH * 0.22, -0.022}, 0.048, 0.048, 0.012, 6, 12, 0, nil)

	// 2. Helper to build a curved samurai katana (blade, brass tsuba, wrapped tsuka hilt)
	addKatana := func(yBase, totalLen, curveAmp float64) {
		hiltLen := totalLen * 0.27
		bladeLen := totalLen * 0.73
		xStart := -totalLen * 0.5
		xTsuba := xStart + hiltLen

		// Curved forged steel blade (sori)
		segs := 14
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			x0 := xTsuba + t0*bladeLen
			x1 := xTsuba + t1*bladeLen
			// Subtle upward sori curve
			y0 := yBase + curveAmp*(t0*t0)
			y1 := yBase + curveAmp*(t1*t1)
			// Blade height tapers cleanly at kissaki tip
			h0 := 0.032 * (1.0 - 0.15*t0)
			h1 := 0.032 * (1.0 - 0.15*t1)
			if i == segs-1 {
				h1 = 0.004
			}
			thick0 := 0.008 * (1.0 - 0.35*t0)
			thick1 := 0.008 * (1.0 - 0.35*t1)
			if i == segs-1 {
				thick1 = 0.002
			}
			// Diamond-like 4-face blade cross section (spine top, cutting edge bottom, left/right cheeks)
			sp0 := [3]float64{x0, y0 + h0*0.5, 0}
			sp1 := [3]float64{x1, y1 + h1*0.5, 0}
			eg0 := [3]float64{x0, y0 - h0*0.5, 0}
			eg1 := [3]float64{x1, y1 - h1*0.5, 0}
			l0 := [3]float64{x0, y0 + h0*0.08, thick0}
			l1 := [3]float64{x1, y1 + h1*0.08, thick1}
			r0 := [3]float64{x0, y0 + h0*0.08, -thick0}
			r1 := [3]float64{x1, y1 + h1*0.08, -thick1}
			bs.steel.AddQuad(sp0, l0, l1, sp1, 0.1, 0.1)
			bs.steel.AddQuad(l0, eg0, eg1, l1, 0.1, 0.1)
			bs.steel.AddQuad(sp1, r1, r0, sp0, 0.1, 0.1)
			bs.steel.AddQuad(r1, eg1, eg0, r0, 0.1, 0.1)
		}

		// Brass habaki blade collar & oval ornamental guard (tsuba)
		bs.brass.AddBox([3]float64{xTsuba + 0.018, yBase, 0}, [3]float64{0.032, 0.036, 0.016}, 0, 0, 0)
		bs.brass.AddCylinderBetween([3]float64{xTsuba - 0.006, yBase, 0}, [3]float64{xTsuba + 0.006, yBase, 0}, 0.048, 0.048, 12, true, true)

		// Wrapped hilt (tsuka) with ito cord diamond bands & brass kashira pommel
		hiltSegs := 8
		for i := 0; i < hiltSegs; i++ {
			t0 := float64(i) / float64(hiltSegs)
			t1 := float64(i+1) / float64(hiltSegs)
			xm := xStart + (t0+t1)*0.5*hiltLen
			ym := yBase + curveAmp*0.18*(1.0-t0)*(1.0-t0)
			bs.rope.AddBox([3]float64{xm, ym, 0}, [3]float64{hiltLen / float64(hiltSegs) * 0.92, 0.036, 0.024}, 0, 0, 0)
			if i%2 == 0 {
				bs.brass.AddBox([3]float64{xm, ym, 0}, [3]float64{0.010, 0.039, 0.027}, 0, 0, 0)
			}
		}
		bs.brass.AddBox([3]float64{xStart - 0.008, yBase + curveAmp*0.18, 0}, [3]float64{0.022, 0.038, 0.026}, 0, 0, 0)
	}

	// Upper katana (full length) and lower wakizashi (companion blade)
	addKatana(standH*0.88, w*0.98, 0.055)
	addKatana(standH*0.48, w*0.76, 0.040)
}

// ============================================================================
// Preset 7: cherry-tree (Twisted dark-bark sakura cherry blossom tree)
// ============================================================================

func dojoBuildCherryTree(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	spread := math.Min(w, d) * 0.45

	// 1. Subtle mossy root mound & fallen sakura petal accents
	bs.moss.addSphereBlob([3]float64{0, 0.04, 0}, spread*0.36, 0.12, spread*0.34, 6, 10, 0.14, rng)
	for i := 0; i < 6; i++ {
		ang := 2.0*math.Pi*float64(i)/6.0 + rng.Signed(0.35)
		pr := spread * (0.28 + 0.34*rng.Unit())
		bs.blossom.addSphereBlob([3]float64{math.Cos(ang) * pr, 0.03, math.Sin(ang) * pr}, 0.18, 0.035, 0.14, 4, 6, 0.15, rng)
	}

	// 2. Gnarled surface roots flaring into the ground
	rootCount := 5
	for i := 0; i < rootCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(rootCount) + rng.Signed(0.28)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rLen := spread * (0.28 + 0.14*rng.Unit())
		pts := [][3]float64{
			{ca * 0.10, 0.42, sa * 0.10},
			{ca * rLen * 0.48, 0.18, sa * rLen * 0.48},
			{ca * rLen, 0.03, sa * rLen},
		}
		rads := []float64{0.14, 0.09, 0.035}
		bs.cedar.addSweptTube(pts, rads, 7, false, true)
	}

	// 3. Twisted leaning main trunk
	leanX := rng.Signed(spread * 0.18)
	leanZ := rng.Signed(spread * 0.14)
	trunkTopY := h * 0.46
	trunkPts := [][3]float64{
		{0, 0.02, 0},
		{leanX * 0.25, trunkTopY * 0.32, leanZ * 0.30},
		{leanX * 0.72, trunkTopY * 0.68, leanZ * 0.65},
		{leanX, trunkTopY, leanZ},
	}
	trunkRads := []float64{0.28, 0.22, 0.18, 0.15}
	bs.cedar.addSweptTube(trunkPts, trunkRads, 9, true, true)

	// 4. Spreading primary boughs, secondary limbs, and lush blossom clouds
	boughCount := 5
	for i := 0; i < boughCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(boughCount) + rng.Signed(0.25)
		ca, sa := math.Cos(ang), math.Sin(ang)
		reach := spread * (0.68 + 0.28*rng.Unit())
		boughH := h * (0.68 + 0.20*rng.Unit())

		p0 := trunkPts[len(trunkPts)-1]
		p1 := [3]float64{p0[0] + ca*reach*0.42, dojoLerp(p0[1], boughH, 0.52), p0[2] + sa*reach*0.42}
		p2 := [3]float64{p0[0] + ca*reach, boughH, p0[2] + sa*reach}
		bs.cedar.addSweptTube([][3]float64{p0, p1, p2}, []float64{0.12, 0.08, 0.042}, 7, false, true)

		// Blossom cloud at primary bough tip
		cloudRx := spread * (0.34 + 0.10*rng.Unit())
		cloudRy := h * (0.14 + 0.05*rng.Unit())
		cloudRz := spread * (0.32 + 0.10*rng.Unit())
		bs.blossom.addSphereBlob([3]float64{p2[0], p2[1] + cloudRy*0.35, p2[2]}, cloudRx, cloudRy, cloudRz, 7, 10, 0.20, rng)
		if hasSnow {
			bs.snow.addSphereBlob([3]float64{p2[0], p2[1] + cloudRy*0.95, p2[2]}, cloudRx*0.72, cloudRy*0.26, cloudRz*0.72, 5, 8, 0.14, rng)
		}

		// Two secondary forked twigs per bough with additional blossom puffs
		for _, side := range []float64{-1, 1} {
			sAng := ang + side*(0.45+0.20*rng.Unit())
			sca, ssa := math.Cos(sAng), math.Sin(sAng)
			sReach := reach * (0.48 + 0.18*rng.Unit())
			sTip := [3]float64{
				p1[0] + sca*sReach,
				p1[1] + h*(0.16+0.12*rng.Unit()),
				p1[2] + ssa*sReach,
			}
			bs.cedar.AddCylinderBetween(p1, sTip, 0.055, 0.022, 6, false, true)
			bs.blossom.addSphereBlob([3]float64{sTip[0], sTip[1] + 0.14, sTip[2]}, cloudRx*0.72, cloudRy*0.78, cloudRz*0.72, 6, 9, 0.18, rng)
		}
	}

	// Crown summit blossom cloud
	bs.blossom.addSphereBlob([3]float64{leanX * 0.6, h * 0.86, leanZ * 0.6}, spread*0.46, h*0.16, spread*0.44, 7, 10, 0.18, rng)
	if hasSnow {
		bs.snow.addSphereBlob([3]float64{leanX * 0.6, h * 0.96, leanZ * 0.6}, spread*0.32, h*0.06, spread*0.30, 5, 8, 0.12, rng)
	}
}

// ============================================================================
// Preset 8: dojo-courtyard (Complete miniature samurai dojo sanctuary diorama)
// ============================================================================

func dojoBuildDojoCourtyard(bs *dojoBuilderSet, w, d, h float64, hasSnow bool, rng *dojoRNG) {
	// 1. Courtyard stone plinth and raked gravel sanctuary ground
	baseH := 0.22
	bs.granite.AddBox([3]float64{0, baseH * 0.45, 0}, [3]float64{w, baseH * 0.9, d}, 0, 0, 0)
	bs.gravel.AddBox([3]float64{0, baseH, 0}, [3]float64{w - 0.36, 0.06, d - 0.36}, 0, 0, 0)

	// Raked courtyard gravel ribs
	for i := -12; i <= 12; i++ {
		rz := float64(i) * (d * 0.036)
		bs.gravel.AddBox([3]float64{0, dojoCourtyardBaseY(baseH) + 0.015, rz}, [3]float64{w - 0.60, 0.025, 0.08}, 0, 0, 0)
	}

	// 2. Hero Dojo Hall positioned at rear-center facing +Z
	var hallSet dojoBuilderSet
	dojoBuildDojoHall(&hallSet, 6.2, 4.8, h*0.86, hasSnow, dojoNewRNG(int64(rng.state^101)))
	dojoAppendSet(bs, &hallSet, [3]float64{0, dojoCourtyardBaseY(baseH), -d * 0.18}, 0, 0, 0, 1.0)

	// 3. Arched crimson bridge on the front approach axis
	var bridgeSet dojoBuilderSet
	dojoBuildArchedBridge(&bridgeSet, 1.85, 3.8, 1.65, hasSnow, dojoNewRNG(int64(rng.state^202)))
	dojoAppendSet(bs, &bridgeSet, [3]float64{0, dojoCourtyardBaseY(baseH), d * 0.27}, 0, 0, 0, 1.0)

	// 4. Pair of glowing stone lanterns flanking the front approach
	for idx, sx := range []float64{-1, 1} {
		var lanternSet dojoBuilderSet
		dojoBuildStoneLantern(&lanternSet, 1.05, 1.05, 1.95, hasSnow, dojoNewRNG(int64(rng.state^uint64(303+idx))))
		dojoAppendSet(bs, &lanternSet, [3]float64{sx * 2.15, dojoCourtyardBaseY(baseH), d * 0.24}, 0, sx*0.3, 0, 0.92)
	}

	// 5. Bamboo fence enclosing left, right, and rear sanctuary perimeter
	var fenceSet dojoBuilderSet
	dojoBuildBambooFence(&fenceSet, 3.5, 0.36, 1.65, hasSnow, dojoNewRNG(int64(rng.state^404)))
	// Left & right side fences
	for _, sx := range []float64{-1, 1} {
		dojoAppendSet(bs, &fenceSet, [3]float64{sx * (w*0.5 - 0.32), dojoCourtyardBaseY(baseH), -d * 0.18}, 0, math.Pi*0.5, 0, 1.0)
		dojoAppendSet(bs, &fenceSet, [3]float64{sx * (w*0.5 - 0.32), dojoCourtyardBaseY(baseH), d * 0.18}, 0, math.Pi*0.5, 0, 1.0)
	}
	// Rear flanking fences
	dojoAppendSet(bs, &fenceSet, [3]float64{-w * 0.28, dojoCourtyardBaseY(baseH), -d*0.5 + 0.32}, 0, 0, 0, 1.0)
	dojoAppendSet(bs, &fenceSet, [3]float64{w * 0.28, dojoCourtyardBaseY(baseH), -d*0.5 + 0.32}, 0, 0, 0, 1.0)

	// 6. Overhanging cherry blossom tree framing the right side of the dojo
	var treeSet dojoBuilderSet
	dojoBuildCherryTree(&treeSet, 4.2, 4.2, h*0.82, hasSnow, dojoNewRNG(int64(rng.state^505)))
	dojoAppendSet(bs, &treeSet, [3]float64{w * 0.28, dojoCourtyardBaseY(baseH), d * 0.10}, 0, -0.45, 0, 0.95)

	// 7. Zen boulder garden cluster on the left side balancing the cherry tree
	var zenSet dojoBuilderSet
	dojoBuildZenGarden(&zenSet, 3.0, 2.6, 1.05, hasSnow, dojoNewRNG(int64(rng.state^606)))
	dojoAppendSet(bs, &zenSet, [3]float64{-w * 0.28, dojoCourtyardBaseY(baseH), d * 0.14}, 0, 0.12, 0, 0.90)
}

func dojoCourtyardBaseY(baseH float64) float64 {
	return baseH + 0.03
}

// BuildDojo generates a deterministic procedural East Asian dojo, zen garden, or
// samurai prop aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and distinct PBR materials.
func BuildDojo(spec DojoSpec) (*sceneclothedit1.Scene, DojoStats, error) {
	norm, err := dojoResolveSpec(spec)
	if err != nil {
		return nil, DojoStats{}, err
	}

	rng := dojoNewRNG(norm.seed)
	var bs dojoBuilderSet

	switch norm.preset {
	case DojoTypeDojoHall:
		dojoBuildDojoHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeArchedBridge:
		dojoBuildArchedBridge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeStoneLantern:
		dojoBuildStoneLantern(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeBambooFence:
		dojoBuildBambooFence(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeZenGarden:
		dojoBuildZenGarden(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeKatanaStand:
		dojoBuildKatanaStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeCherryTree:
		dojoBuildCherryTree(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	case DojoTypeDojoCourtyard:
		dojoBuildDojoCourtyard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.palette.hasSnow, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := dojoSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range dojoAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type dojoSlot struct {
		name      string
		builder   *dojoMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []dojoSlot{
		{
			name:      "dark_cedar",
			builder:   &bs.cedar,
			color:     pal.cedar,
			roughness: 0.74,
			metallic:  0.02,
		},
		{
			name:      "crimson_lacquer",
			builder:   &bs.lacquer,
			color:     pal.lacquer,
			roughness: 0.24,
			metallic:  0.06,
		},
		{
			name:      "roof_tiles",
			builder:   &bs.roof,
			color:     pal.roofTile,
			roughness: 0.62,
			metallic:  0.05,
		},
		{
			name:      "shoji_paper",
			builder:   &bs.shoji,
			color:     pal.shojiBase,
			roughness: 0.48,
			metallic:  0.0,
			emissive:  pal.shojiEmit,
		},
		{
			name:      "carved_granite",
			builder:   &bs.granite,
			color:     pal.granite,
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "green_bamboo",
			builder:   &bs.bamboo,
			color:     pal.bamboo,
			roughness: 0.46,
			metallic:  0.02,
		},
		{
			name:      "raked_gravel",
			builder:   &bs.gravel,
			color:     pal.gravel,
			roughness: 0.92,
			metallic:  0.0,
		},
		{
			name:      "forged_steel",
			builder:   &bs.steel,
			color:     pal.steel,
			roughness: 0.18,
			metallic:  0.94,
		},
		{
			name:      "sakura_blossoms",
			builder:   &bs.blossom,
			color:     pal.blossom,
			roughness: 0.72,
			metallic:  0.0,
		},
		{
			name:      "brass_finial",
			builder:   &bs.brass,
			color:     pal.brass,
			roughness: 0.26,
			metallic:  0.88,
		},
		{
			name:      "rope_cord",
			builder:   &bs.rope,
			color:     pal.rope,
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "garden_moss",
			builder:   &bs.moss,
			color:     pal.moss,
			roughness: 0.92,
			metallic:  0.0,
		},
		{
			name:      "snow_cap",
			builder:   &bs.snow,
			color:     pal.snow,
			roughness: 0.76,
			metallic:  0.0,
		},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, DojoStats{}, fmt.Errorf("scene: dojo %s %s tangents: %w", norm.preset, sl.name, err)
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
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, DojoStats{}, fmt.Errorf("scene: dojo %q produced no geometry", norm.preset)
	}

	nodeName := "dojo_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DojoStats{}, err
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

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := DojoStats{
		Type:        norm.preset,
		Season:      norm.season,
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
	return sc, stats, nil
}

// BuildDojoSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated East Asian
// dojo or zen garden GLB asset under serene seasonal lighting with hero camera framing.
func BuildDojoSceneDoc(glbRelPath string, stats DojoStats) *sceneformat.SceneDoc {
	_, pal, err := dojoResolveSeason(stats.Season)
	if err != nil {
		_, pal, _ = dojoResolveSeason(DefaultDojoSeason)
	}

	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.44
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.6, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := dojoLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.82)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "dojo_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    dojoRoundF32(camX),
			Y:    dojoRoundF32(camY),
			PosZ: dojoRoundF32(camZ),
			RotX: dojoRoundF32(camPitch),
			RotY: dojoRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "dojo_key",
			Name: "Sanctuary Key Light",
			X:    dojoRoundF32(cx - dist*0.70),
			Y:    dojoRoundF32(cy + dist*1.10),
			PosZ: dojoRoundF32(cz + dist*0.60),
			RotX: -0.72,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "dojo_rim",
			Name: "Zen Horizon Rim",
			X:    dojoRoundF32(cx + dist*0.82),
			Y:    dojoRoundF32(cy + dist*0.50),
			PosZ: dojoRoundF32(cz - dist*0.82),
			RotX: -0.32,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_warmth",
			Name: "Lantern Warmth Accent",
			X:    dojoRoundF32(cx + spanX*0.24),
			Y:    dojoRoundF32(max(0.8, spanY*0.42)),
			PosZ: dojoRoundF32(cz + spanZ*0.34),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     dojoRoundF32(max(5.5, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Dojo " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "East Asian Dojo - " + stats.Type,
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

// BuildDojoSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated East Asian dojo or zen garden asset.
func BuildDojoSceneYAML(glbRelPath string, stats DojoStats) ([]byte, error) {
	doc := BuildDojoSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate dojo scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode dojo scene: %w", err)
	}
	return raw, nil
}

func dojoLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(dojoClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func dojoRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
