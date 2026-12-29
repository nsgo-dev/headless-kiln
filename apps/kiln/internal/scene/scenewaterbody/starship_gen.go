package scenewaterbody

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural sci-fi spacecraft and spaceport presets for BuildStarship.
const (
	StarshipTypeStarfighter = "starfighter"
	StarshipTypeDropship    = "dropship"
	StarshipTypeFreighter   = "freighter"
	StarshipTypeReconDrone  = "recon-drone"
	StarshipTypeEscapePod   = "escape-pod"
	StarshipTypeLandingPad  = "landing-pad"
	StarshipTypeFuelTug     = "fuel-tug"
	StarshipTypeHangarBay   = "hangar-bay"
)

// Supported faction hull/emissive liveries for BuildStarship.
const (
	StarshipFactionVanguard   = "vanguard"
	StarshipFactionCrimson    = "crimson"
	StarshipFactionIndustrial = "industrial"
	StarshipFactionStealth    = "stealth"
	StarshipFactionWhiteOps   = "white-ops"
)

// Default parameters for procedural starship and spaceport asset generation.
const (
	DefaultStarshipType    = StarshipTypeStarfighter
	DefaultStarshipFaction = StarshipFactionVanguard
	DefaultStarshipLanded  = true
	DefaultStarshipSeed    = int64(1)
)

// StarshipTypes returns all 8 procedural sci-fi spacecraft and spaceport presets in canonical order.
func StarshipTypes() []string {
	return []string{
		StarshipTypeStarfighter,
		StarshipTypeDropship,
		StarshipTypeFreighter,
		StarshipTypeReconDrone,
		StarshipTypeEscapePod,
		StarshipTypeLandingPad,
		StarshipTypeFuelTug,
		StarshipTypeHangarBay,
	}
}

// StarshipFactions returns all 5 faction paint and emissive schemes in canonical order.
func StarshipFactions() []string {
	return []string{
		StarshipFactionVanguard,
		StarshipFactionCrimson,
		StarshipFactionIndustrial,
		StarshipFactionStealth,
		StarshipFactionWhiteOps,
	}
}

// DefaultStarshipLength returns the default overall length in metres for a starship or spaceport preset.
func DefaultStarshipLength(preset string) float64 {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case StarshipTypeStarfighter:
		return 12.0
	case StarshipTypeDropship:
		return 16.0
	case StarshipTypeFreighter:
		return 28.0
	case StarshipTypeReconDrone:
		return 2.2
	case StarshipTypeEscapePod:
		return 4.2
	case StarshipTypeLandingPad:
		return 22.0
	case StarshipTypeFuelTug:
		return 5.6
	case StarshipTypeHangarBay:
		return 26.0
	default:
		return 12.0
	}
}

// StarshipSpec configures procedural sci-fi starship, dropship, drone, and spaceport generation.
// Generated assets face +Z, rest flush on y = 0, and export clean UVs, unit normals, tangents,
// and distinct PBR materials.
type StarshipSpec struct {
	Type    string  `json:"type,omitempty"`
	Faction string  `json:"faction,omitempty"`
	Length  float64 `json:"length,omitempty"`
	Landed  *bool   `json:"landed,omitempty"`
	Seed    int64   `json:"seed,omitempty"`
}

// StarshipStats summarizes a generated procedural starship or spaceport asset.
type StarshipStats struct {
	Type        string         `json:"type"`
	Faction     string         `json:"faction"`
	Length      float64        `json:"length"`
	Landed      bool           `json:"landed"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type sshipFactionPalette struct {
	hullColor   math3d.Vec4
	hullRough   float32
	hullMetal   float32
	trimColor   math3d.Vec4
	trimRough   float32
	trimMetal   float32
	frameColor  math3d.Vec4
	frameRough  float32
	frameMetal  float32
	glassColor  math3d.Vec4
	glassRough  float32
	glassMetal  float32
	ionBase     math3d.Vec4
	ionEmit     math3d.Vec3
	beaconBase  math3d.Vec4
	beaconEmit  math3d.Vec3
	hazardColor math3d.Vec4
	skyZenith   string
	skyHorizon  string
	skyGround   string
	ambientHex  string
	keyHex      string
	rimHex      string
	pointHex    string
}

func sshipResolveFaction(name string) (string, sshipFactionPalette, error) {
	f := strings.ToLower(strings.TrimSpace(name))
	if f == "" {
		f = DefaultStarshipFaction
	}
	switch f {
	case StarshipFactionVanguard:
		return f, sshipFactionPalette{
			hullColor:   math3d.Vec4{X: 0.72, Y: 0.78, Z: 0.85, W: 1.0},
			hullRough:   0.34,
			hullMetal:   0.38,
			trimColor:   math3d.Vec4{X: 0.14, Y: 0.40, Z: 0.72, W: 1.0},
			trimRough:   0.38,
			trimMetal:   0.32,
			frameColor:  math3d.Vec4{X: 0.17, Y: 0.20, Z: 0.24, W: 1.0},
			frameRough:  0.32,
			frameMetal:  0.86,
			glassColor:  math3d.Vec4{X: 0.14, Y: 0.38, Z: 0.56, W: 0.92},
			glassRough:  0.08,
			glassMetal:  0.22,
			ionBase:     math3d.Vec4{X: 0.20, Y: 0.90, Z: 1.00, W: 1.0},
			ionEmit:     math3d.Vec3{X: 0.65, Y: 3.20, Z: 4.40},
			beaconBase:  math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.16, W: 1.0},
			beaconEmit:  math3d.Vec3{X: 3.40, Y: 2.00, Z: 0.35},
			hazardColor: math3d.Vec4{X: 0.90, Y: 0.72, Z: 0.14, W: 1.0},
			skyZenith:   "#08101c",
			skyHorizon:  "#1a2c44",
			skyGround:   "#0d141e",
			ambientHex:  "#4c6888",
			keyHex:      "#e4f0ff",
			rimHex:      "#3cb8ff",
			pointHex:    "#44d8ff",
		}, nil
	case StarshipFactionCrimson:
		return f, sshipFactionPalette{
			hullColor:   math3d.Vec4{X: 0.56, Y: 0.14, Z: 0.17, W: 1.0},
			hullRough:   0.36,
			hullMetal:   0.42,
			trimColor:   math3d.Vec4{X: 0.80, Y: 0.60, Z: 0.20, W: 1.0},
			trimRough:   0.34,
			trimMetal:   0.56,
			frameColor:  math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.19, W: 1.0},
			frameRough:  0.30,
			frameMetal:  0.88,
			glassColor:  math3d.Vec4{X: 0.30, Y: 0.14, Z: 0.18, W: 0.92},
			glassRough:  0.08,
			glassMetal:  0.24,
			ionBase:     math3d.Vec4{X: 1.00, Y: 0.34, Z: 0.14, W: 1.0},
			ionEmit:     math3d.Vec3{X: 4.20, Y: 1.35, Z: 0.45},
			beaconBase:  math3d.Vec4{X: 1.00, Y: 0.22, Z: 0.22, W: 1.0},
			beaconEmit:  math3d.Vec3{X: 3.60, Y: 0.65, Z: 0.55},
			hazardColor: math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.12, W: 1.0},
			skyZenith:   "#12080d",
			skyHorizon:  "#341820",
			skyGround:   "#140b0e",
			ambientHex:  "#6e4048",
			keyHex:      "#ffe4d4",
			rimHex:      "#ff5638",
			pointHex:    "#ff6a32",
		}, nil
	case StarshipFactionIndustrial:
		return f, sshipFactionPalette{
			hullColor:   math3d.Vec4{X: 0.76, Y: 0.56, Z: 0.18, W: 1.0},
			hullRough:   0.52,
			hullMetal:   0.28,
			trimColor:   math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.30, W: 1.0},
			trimRough:   0.54,
			trimMetal:   0.38,
			frameColor:  math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			frameRough:  0.40,
			frameMetal:  0.84,
			glassColor:  math3d.Vec4{X: 0.28, Y: 0.36, Z: 0.40, W: 0.90},
			glassRough:  0.12,
			glassMetal:  0.18,
			ionBase:     math3d.Vec4{X: 1.00, Y: 0.62, Z: 0.18, W: 1.0},
			ionEmit:     math3d.Vec3{X: 4.00, Y: 2.30, Z: 0.50},
			beaconBase:  math3d.Vec4{X: 1.00, Y: 0.72, Z: 0.12, W: 1.0},
			beaconEmit:  math3d.Vec3{X: 3.60, Y: 2.35, Z: 0.30},
			hazardColor: math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.12, W: 1.0},
			skyZenith:   "#121316",
			skyHorizon:  "#2f2b26",
			skyGround:   "#171614",
			ambientHex:  "#685e4e",
			keyHex:      "#fff0d2",
			rimHex:      "#ffaa44",
			pointHex:    "#ff9e2c",
		}, nil
	case StarshipFactionStealth:
		return f, sshipFactionPalette{
			hullColor:   math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.17, W: 1.0},
			hullRough:   0.38,
			hullMetal:   0.48,
			trimColor:   math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.36, W: 1.0},
			trimRough:   0.34,
			trimMetal:   0.52,
			frameColor:  math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.12, W: 1.0},
			frameRough:  0.26,
			frameMetal:  0.92,
			glassColor:  math3d.Vec4{X: 0.10, Y: 0.14, Z: 0.22, W: 0.94},
			glassRough:  0.06,
			glassMetal:  0.28,
			ionBase:     math3d.Vec4{X: 0.34, Y: 0.78, Z: 1.00, W: 1.0},
			ionEmit:     math3d.Vec3{X: 1.15, Y: 2.80, Z: 4.40},
			beaconBase:  math3d.Vec4{X: 1.00, Y: 0.18, Z: 0.34, W: 1.0},
			beaconEmit:  math3d.Vec3{X: 3.40, Y: 0.45, Z: 0.95},
			hazardColor: math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.16, W: 1.0},
			skyZenith:   "#05070c",
			skyHorizon:  "#121826",
			skyGround:   "#07090e",
			ambientHex:  "#34445c",
			keyHex:      "#cad8f0",
			rimHex:      "#5088ff",
			pointHex:    "#44b4ff",
		}, nil
	case StarshipFactionWhiteOps:
		return f, sshipFactionPalette{
			hullColor:   math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			hullRough:   0.26,
			hullMetal:   0.22,
			trimColor:   math3d.Vec4{X: 0.88, Y: 0.34, Z: 0.12, W: 1.0},
			trimRough:   0.36,
			trimMetal:   0.24,
			frameColor:  math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.30, W: 1.0},
			frameRough:  0.30,
			frameMetal:  0.86,
			glassColor:  math3d.Vec4{X: 0.16, Y: 0.30, Z: 0.44, W: 0.92},
			glassRough:  0.07,
			glassMetal:  0.24,
			ionBase:     math3d.Vec4{X: 0.32, Y: 0.94, Z: 1.00, W: 1.0},
			ionEmit:     math3d.Vec3{X: 0.90, Y: 3.40, Z: 4.40},
			beaconBase:  math3d.Vec4{X: 1.00, Y: 0.60, Z: 0.12, W: 1.0},
			beaconEmit:  math3d.Vec3{X: 3.50, Y: 1.85, Z: 0.30},
			hazardColor: math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.12, W: 1.0},
			skyZenith:   "#0a1320",
			skyHorizon:  "#243852",
			skyGround:   "#121a24",
			ambientHex:  "#5c7490",
			keyHex:      "#f2f7ff",
			rimHex:      "#68c8ff",
			pointHex:    "#ff8c38",
		}, nil
	default:
		return "", sshipFactionPalette{}, fmt.Errorf("scene: unsupported starship faction %q (want one of: %s)", name, strings.Join(StarshipFactions(), ", "))
	}
}

type sshipResolvedSpec struct {
	preset  string
	faction string
	palette sshipFactionPalette
	length  float64
	landed  bool
	seed    int64
}

func sshipResolveSpec(spec StarshipSpec) (sshipResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultStarshipType
	}
	validType := false
	for _, t := range StarshipTypes() {
		if preset == t {
			validType = true
			break
		}
	}
	if !validType {
		return sshipResolvedSpec{}, fmt.Errorf("scene: unsupported starship type %q (want one of: %s)", spec.Type, strings.Join(StarshipTypes(), ", "))
	}

	facName, pal, err := sshipResolveFaction(spec.Faction)
	if err != nil {
		return sshipResolvedSpec{}, err
	}

	length := spec.Length
	if length == 0 {
		length = DefaultStarshipLength(preset)
	}
	if !sshipIsPosFinite(length) || length < 0.5 || length > 250.0 {
		return sshipResolvedSpec{}, fmt.Errorf("scene: starship length must be in [0.5, 250] metres, got %v", spec.Length)
	}

	landed := DefaultStarshipLanded
	if spec.Landed != nil {
		landed = *spec.Landed
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultStarshipSeed
	}

	return sshipResolvedSpec{
		preset:  preset,
		faction: facName,
		palette: pal,
		length:  length,
		landed:  landed,
		seed:    seed,
	}, nil
}

func sshipIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// sshipRNG is a deterministic xorshift64* PRNG for starship generation.
type sshipRNG struct {
	state uint64
}

func sshipNewRNG(seed int64) *sshipRNG {
	s := uint64(seed) ^ 0x5354415253484950
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &sshipRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *sshipRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *sshipRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *sshipRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *sshipRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// sshipMeshBuilder accumulates geometry for a single PBR material slot.
type sshipMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type sshipBuilderSet struct {
	hull   sshipMeshBuilder
	trim   sshipMeshBuilder
	frame  sshipMeshBuilder
	glass  sshipMeshBuilder
	ion    sshipMeshBuilder
	beacon sshipMeshBuilder
	hazard sshipMeshBuilder
}

func (s *sshipBuilderSet) slots() []*sshipMeshBuilder {
	return []*sshipMeshBuilder{
		&s.hull,
		&s.trim,
		&s.frame,
		&s.glass,
		&s.ion,
		&s.beacon,
		&s.hazard,
	}
}

func sshipVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func sshipVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func sshipVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func sshipVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func sshipVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func sshipVecNorm(a [3]float64) [3]float64 {
	l := sshipVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func sshipRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func sshipClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sshipToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func sshipPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := sshipVecNorm(sshipVecCross(up, dir))
	v := sshipVecNorm(sshipVecCross(dir, u))
	return u, v
}

func (b *sshipMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := sshipVecCross(sshipVecSub(c, a), sshipVecSub(d, a))
	if sshipVecLen(cr) < 1e-12 {
		return
	}
	nv := sshipToVec3(sshipVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, sshipToVec3(a), sshipToVec3(c), sshipToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *sshipMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *sshipMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	b.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{x1 - x0, y1 - y0, z1 - z0}, 0, 0, 0)
}

func (b *sshipMeshBuilder) AddMirroredBox(x0, x1, y0, y1, z0, z1 float64) {
	b.AddBox(x0, x1, y0, y1, z0, z1)
	b.AddBox(-x1, -x0, y0, y1, z0, z1)
}

func (b *sshipMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = sshipVecAdd(sshipRotEuler(corners[i], rx, ry, rz), center)
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *sshipMeshBuilder) AddMirroredOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	b.AddOrientedBox(center, size, rx, ry, rz)
	b.AddOrientedBox([3]float64{-center[0], center[1], center[2]}, size, rx, -ry, -rz)
}

// addTaperedZ adds a 6-sided frustum/tapered fuselage segment spanning z0..z1
// with independent rectangular cross-sections (half-widths and y-bounds) at z0 and z1.
func (b *sshipMeshBuilder) addTaperedZ(z0, hw0, y0Lo, y0Hi, z1, hw1, y1Lo, y1Hi float64) {
	c := [8][3]float64{
		{-hw0, y0Lo, z0}, {hw0, y0Lo, z0}, {hw0, y0Hi, z0}, {-hw0, y0Hi, z0},
		{-hw1, y1Lo, z1}, {hw1, y1Lo, z1}, {hw1, y1Hi, z1}, {-hw1, y1Hi, z1},
	}
	dz := math.Abs(z1 - z0)
	if dz < 1e-6 {
		return
	}
	wAvg := hw0 + hw1
	hAvg := 0.5 * ((y0Hi - y0Lo) + (y1Hi - y1Lo))
	if z1 > z0 {
		// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
		b.AddQuad(c[4], c[5], c[6], c[7], hw1*2, y1Hi-y1Lo)
		b.AddQuad(c[1], c[0], c[3], c[2], hw0*2, y0Hi-y0Lo)
		b.AddQuad(c[5], c[1], c[2], c[6], dz, hAvg)
		b.AddQuad(c[0], c[4], c[7], c[3], dz, hAvg)
		b.AddQuad(c[7], c[6], c[2], c[3], wAvg, dz)
		b.AddQuad(c[0], c[1], c[5], c[4], wAvg, dz)
	} else {
		b.AddQuad(c[5], c[4], c[7], c[6], hw1*2, y1Hi-y1Lo)
		b.AddQuad(c[0], c[1], c[2], c[3], hw0*2, y0Hi-y0Lo)
		b.AddQuad(c[1], c[5], c[6], c[2], dz, hAvg)
		b.AddQuad(c[4], c[0], c[3], c[7], dz, hAvg)
		b.AddQuad(c[6], c[7], c[3], c[2], wAvg, dz)
		b.AddQuad(c[1], c[0], c[4], c[5], wAvg, dz)
	}
}

// addSweptWing adds a single swept, tapered aerodynamic wing extending from root to tip.
// side = +1 for starboard (+X), -1 for port (-X).
func (b *sshipMeshBuilder) addSweptWing(side float64, rootX, rootY, rootZ0, rootZ1, rootThick, tipX, tipY, tipZ0, tipZ1, tipThick float64) {
	rx := side * rootX
	tx := side * tipX
	rht := rootThick * 0.5
	tht := tipThick * 0.5
	// 0..3 at root, 4..7 at tip
	// Back-bottom, Front-bottom, Front-top, Back-top
	r0 := [3]float64{rx, rootY - rht, rootZ0}
	r1 := [3]float64{rx, rootY - rht, rootZ1}
	r2 := [3]float64{rx, rootY + rht, rootZ1}
	r3 := [3]float64{rx, rootY + rht, rootZ0}

	t0 := [3]float64{tx, tipY - tht, tipZ0}
	t1 := [3]float64{tx, tipY - tht, tipZ1}
	t2 := [3]float64{tx, tipY + tht, tipZ1}
	t3 := [3]float64{tx, tipY + tht, tipZ0}

	span := math.Abs(tipX - rootX)
	chord := 0.5 * (math.Abs(rootZ1-rootZ0) + math.Abs(tipZ1-tipZ0))

	if side > 0 {
		// Top (+Y)
		b.AddQuad(r3, r2, t2, t3, chord, span)
		// Bottom (-Y)
		b.AddQuad(r0, t0, t1, r1, span, chord)
		// Leading edge (+Z)
		b.AddQuad(r1, t1, t2, r2, span, rootThick)
		// Trailing edge (-Z)
		b.AddQuad(t0, r0, r3, t3, span, rootThick)
		// Tip (+X)
		b.AddQuad(t1, t0, t3, t2, math.Abs(tipZ1-tipZ0), tipThick)
		// Root (-X)
		b.AddQuad(r0, r1, r2, r3, math.Abs(rootZ1-rootZ0), rootThick)
	} else {
		// Top (+Y)
		b.AddQuad(t3, t2, r2, r3, chord, span)
		// Bottom (-Y)
		b.AddQuad(t0, r0, r1, t1, span, chord)
		// Leading edge (+Z)
		b.AddQuad(t1, r1, r2, t2, span, rootThick)
		// Trailing edge (-Z)
		b.AddQuad(r0, t0, t3, r3, span, rootThick)
		// Tip (-X)
		b.AddQuad(t0, t1, t2, t3, math.Abs(tipZ1-tipZ0), tipThick)
		// Root (+X)
		b.AddQuad(r1, r0, r3, r2, math.Abs(rootZ1-rootZ0), rootThick)
	}
}

func (b *sshipMeshBuilder) addMirroredWing(rootX, rootY, rootZ0, rootZ1, rootThick, tipX, tipY, tipZ0, tipZ1, tipThick float64) {
	b.addSweptWing(1, rootX, rootY, rootZ0, rootZ1, rootThick, tipX, tipY, tipZ0, tipZ1, tipThick)
	b.addSweptWing(-1, rootX, rootY, rootZ0, rootZ1, rootThick, tipX, tipY, tipZ0, tipZ1, tipThick)
}

func (b *sshipMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := sshipVecSub(p1, p0)
	length := sshipVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := sshipVecScale(axis, 1.0/length)
	u, v := sshipPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := sshipVecAdd(sshipVecScale(u, ca), sshipVecScale(v, sa))
		ring0[i] = sshipVecAdd(p0, sshipVecScale(radial, r0))
		ring1[i] = sshipVecAdd(p1, sshipVecScale(radial, r1))
	}

	circ := math.Pi * (r0 + r1)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		if r0 > 1e-6 && r1 > 1e-6 {
			b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
			b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		} else if r0 > 1e-6 {
			b.AddTri(ring0[i], ring0[j], p1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), length})
		} else if r1 > 1e-6 {
			b.AddTri(p0, ring1[j], ring1[i], [2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, length}, [2]float64{u0, length})
		}
	}

	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			b.AddTri(p0, ring0[j], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[j],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (b *sshipMeshBuilder) addMirroredCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	b.AddCylinderBetween(p0, p1, r0, r1, segs, cap0, cap1)
	b.AddCylinderBetween(
		[3]float64{-p0[0], p0[1], p0[2]},
		[3]float64{-p1[0], p1[1], p1[2]},
		r0, r1, segs, cap0, cap1,
	)
}

func (b *sshipMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	b.AddCylinderBetween([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r0, r1, segs, true, true)
}

func (b *sshipMeshBuilder) AddUVSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	pt := func(st, sl int) [3]float64 {
		phi := math.Pi * float64(st) / float64(stacks)
		theta := 2.0 * math.Pi * float64(sl) / float64(slices)
		sp, cp := math.Sin(phi), math.Cos(phi)
		return [3]float64{
			center[0] + rx*sp*math.Cos(theta),
			center[1] + ry*cp,
			center[2] + rz*sp*math.Sin(theta),
		}
	}
	for st := 0; st < stacks; st++ {
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)
		for sl := 0; sl < slices; sl++ {
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)
			p00 := pt(st, sl)
			p10 := pt(st+1, sl)
			p11 := pt(st+1, sl+1)
			p01 := pt(st, sl+1)
			if st > 0 {
				b.AddTri(p00, p01, p11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if st < stacks-1 {
				b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *sshipMeshBuilder) AddTorus(center, axU, axV, axN [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	pt := func(i, j int) [3]float64 {
		a := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		bAng := 2.0 * math.Pi * float64(j) / float64(minorSegs)
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(bAng), math.Sin(bAng)
		radial := sshipVecAdd(sshipVecScale(axU, ca), sshipVecScale(axV, sa))
		ringCenter := sshipVecAdd(center, sshipVecScale(radial, majorR))
		off := sshipVecAdd(sshipVecScale(radial, minorR*cb), sshipVecScale(axN, minorR*sb))
		return sshipVecAdd(ringCenter, off)
	}
	for i := 0; i < majorSegs; i++ {
		i1 := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			j1 := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			p00 := pt(i, j)
			p10 := pt(i1, j)
			p11 := pt(i1, j1)
			p01 := pt(i, j1)
			b.AddTri(p00, p10, p11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			b.AddTri(p00, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

// sshipTransformSet scales and translates all geometry in src and appends it into dst.
func sshipAppendTransformed(dst, src *sshipBuilderSet, scale float64, offset [3]float64, yaw float64) {
	dstSlots := dst.slots()
	srcSlots := src.slots()
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	for si := range srcSlots {
		sb := srcSlots[si]
		db := dstSlots[si]
		if len(sb.Pos) == 0 {
			continue
		}
		base := uint32(len(db.Pos))
		for i := range sb.Pos {
			px := float64(sb.Pos[i].X) * scale
			py := float64(sb.Pos[i].Y) * scale
			pz := float64(sb.Pos[i].Z) * scale
			rx := px*cy + pz*sy + offset[0]
			ry := py + offset[1]
			rz := -px*sy + pz*cy + offset[2]
			db.Pos = append(db.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})

			nx := float64(sb.Nrm[i].X)
			ny := float64(sb.Nrm[i].Y)
			nz := float64(sb.Nrm[i].Z)
			rnx := nx*cy + nz*sy
			rnz := -nx*sy + nz*cy
			nv := sshipVecNorm([3]float64{rnx, ny, rnz})
			db.Nrm = append(db.Nrm, sshipToVec3(nv))
			db.Uv = append(db.Uv, sb.Uv[i])
		}
		for _, id := range sb.Idx {
			db.Idx = append(db.Idx, base+id)
		}
	}
}

// sshipBounds computes the world bounding box across all slots.
func sshipBounds(b *sshipBuilderSet) scenecore4.Box {
	box := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	for _, slot := range b.slots() {
		for _, p := range slot.Pos {
			box.Min[0] = min(box.Min[0], float64(p.X))
			box.Min[1] = min(box.Min[1], float64(p.Y))
			box.Min[2] = min(box.Min[2], float64(p.Z))
			box.Max[0] = max(box.Max[0], float64(p.X))
			box.Max[1] = max(box.Max[1], float64(p.Y))
			box.Max[2] = max(box.Max[2], float64(p.Z))
		}
	}
	return box
}

// sshipNormalizeAndGround scales uniformly so the primary horizontal length equals targetLength,
// centers X and Z, and shifts Y so minY == 0.
func sshipNormalizeAndGround(b *sshipBuilderSet, targetLength float64, symmetricPad bool) {
	box := sshipBounds(b)
	spanX := box.Max[0] - box.Min[0]
	spanZ := box.Max[2] - box.Min[2]
	rawLen := spanZ
	if symmetricPad {
		rawLen = max(spanX, spanZ)
	}
	if !sshipIsPosFinite(rawLen) || rawLen < 1e-5 {
		return
	}
	scale := targetLength / rawLen
	cx := 0.5 * (box.Min[0] + box.Max[0])
	cz := 0.5 * (box.Min[2] + box.Max[2])
	minY := box.Min[1]

	for _, slot := range b.slots() {
		for i := range slot.Pos {
			slot.Pos[i].X = float32((float64(slot.Pos[i].X) - cx) * scale)
			slot.Pos[i].Y = float32((float64(slot.Pos[i].Y) - minY) * scale)
			slot.Pos[i].Z = float32((float64(slot.Pos[i].Z) - cz) * scale)
		}
	}
}

// sshipAddThrusterBell adds an armored thruster housing with a titanium nozzle and recessed glowing ion core.
func sshipAddThrusterBell(b *sshipBuilderSet, center [3]float64, radius, depth float64, segs int) {
	// Outer armored cowl
	b.hull.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] + depth*0.35},
		[3]float64{center[0], center[1], center[2] - depth*0.25},
		radius*1.08, radius*1.02, segs, true, true,
	)
	// Flared titanium exhaust bell
	b.frame.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - depth*0.20},
		[3]float64{center[0], center[1], center[2] - depth},
		radius*0.92, radius*1.06, segs, true, true,
	)
	// Recessed glowing ion plasma core
	b.ion.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - depth*0.35},
		[3]float64{center[0], center[1], center[2] - depth*0.94},
		radius*0.72, radius*0.78, segs, true, true,
	)
}

// ============================================================================
//  1. STARFIGHTER: swept-wing interceptor with nosecone, canopy, laser cannons,
//     dorsal fin, twin ion thrusters, and retractable tricycle landing gear
//
// ============================================================================
func sshipBuildStarfighter(b *sshipBuilderSet, landed bool, rng *sshipRNG) {
	wingSweep := rng.RangeF(-0.18, 0.18)
	baseY := 1.15
	if !landed {
		baseY = 0.72
	}

	// Main fuselage: pointed nosecone -> forward cockpit section -> mid fuselage -> engine bay
	b.hull.addTaperedZ(3.20, 0.42, baseY-0.22, baseY+0.34, 6.00, 0.08, baseY-0.05, baseY+0.08)
	b.frame.AddCylinderBetween([3]float64{0, baseY + 0.01, 5.95}, [3]float64{0, baseY + 0.01, 6.35}, 0.055, 0.018, 8, true, true)
	b.hull.addTaperedZ(0.20, 0.78, baseY-0.36, baseY+0.52, 3.20, 0.42, baseY-0.22, baseY+0.34)
	b.hull.addTaperedZ(-3.80, 0.96, baseY-0.38, baseY+0.56, 0.20, 0.78, baseY-0.36, baseY+0.52)
	b.hull.addTaperedZ(-5.25, 0.86, baseY-0.34, baseY+0.48, -3.80, 0.96, baseY-0.38, baseY+0.56)

	// Nose and dorsal secondary trim racing stripes
	b.trim.addTaperedZ(3.25, 0.22, baseY+0.33, baseY+0.38, 5.45, 0.07, baseY+0.10, baseY+0.14)
	b.trim.AddBox(-0.32, 0.32, baseY+0.54, baseY+0.60, -3.60, -0.35)
	// Side air-intake scoops flanking cockpit
	b.frame.AddMirroredBox(0.68, 1.02, baseY-0.24, baseY+0.18, -0.60, 1.40)
	b.hull.AddMirroredBox(0.76, 1.08, baseY-0.20, baseY+0.24, -2.40, 1.25)
	b.trim.AddMirroredBox(0.84, 1.11, baseY+0.02, baseY+0.16, -2.20, 1.05)

	// Angled tinted cockpit canopy + titanium canopy frame ribs
	b.glass.addTaperedZ(1.45, 0.46, baseY+0.36, baseY+0.88, 3.15, 0.24, baseY+0.24, baseY+0.46)
	b.glass.addTaperedZ(-0.45, 0.50, baseY+0.46, baseY+0.96, 1.45, 0.46, baseY+0.36, baseY+0.88)
	b.hull.addTaperedZ(-1.65, 0.44, baseY+0.48, baseY+0.78, -0.45, 0.50, baseY+0.46, baseY+0.96)
	// Canopy frame arches
	b.frame.AddOrientedBox([3]float64{0, baseY + 0.68, 2.28}, [3]float64{0.74, 0.07, 0.09}, 0.22, 0, 0)
	b.frame.AddOrientedBox([3]float64{0, baseY + 0.93, 0.55}, [3]float64{0.94, 0.07, 0.10}, 0, 0, 0)
	// Subtle cockpit HUD glow inside canopy
	b.beacon.AddBox(-0.22, 0.22, baseY+0.44, baseY+0.52, 1.85, 2.18)

	// Swept-back main interceptor wings
	b.hull.addMirroredWing(0.92, baseY-0.04, -3.95, 0.15, 0.24, 4.95, baseY-0.22, -4.55+wingSweep, -2.45+wingSweep, 0.10)
	// Wing secondary trim bands & hazard warning tabs
	b.trim.addMirroredWing(1.65, baseY+0.09, -3.70, -0.85, 0.05, 3.75, baseY-0.06, -4.15+wingSweep, -2.20+wingSweep, 0.04)
	b.hazard.AddMirroredBox(1.10, 1.55, baseY+0.07, baseY+0.12, -3.50, -3.15)
	// Forward canard winglets
	b.hull.addMirroredWing(0.42, baseY+0.04, 2.20, 3.25, 0.10, 1.38, baseY+0.08, 1.65, 2.45, 0.05)

	// Wing-tip laser cannons (port & starboard)
	for _, sgn := range []float64{-1, 1} {
		wx := sgn * 4.95
		wy := baseY - 0.22
		wz := -3.40 + wingSweep
		b.hull.AddBox(wx-0.14, wx+0.14, wy-0.14, wy+0.16, wz-0.95, wz+0.85)
		b.frame.AddCylinderBetween([3]float64{wx, wy + 0.01, wz + 0.80}, [3]float64{wx, wy + 0.01, wz + 2.55}, 0.075, 0.052, 10, true, true)
		b.trim.AddCylinderBetween([3]float64{wx, wy + 0.01, wz + 1.45}, [3]float64{wx, wy + 0.01, wz + 1.85}, 0.092, 0.085, 10, true, true)
		b.ion.AddCylinderBetween([3]float64{wx, wy + 0.01, wz + 2.50}, [3]float64{wx, wy + 0.01, wz + 2.66}, 0.046, 0.036, 8, true, true)
		b.beacon.AddUVSphere([3]float64{wx + sgn*0.16, wy + 0.02, wz - 0.15}, 0.06, 0.06, 0.06, 6, 8)
	}

	// Dorsal vertical stabilizer fin + navigation beacon
	b.hull.AddOrientedBox([3]float64{0, baseY + 1.15, -3.65}, [3]float64{0.14, 1.35, 2.10}, -0.26, 0, 0)
	b.trim.AddOrientedBox([3]float64{0, baseY + 1.42, -3.95}, [3]float64{0.16, 0.42, 1.25}, -0.26, 0, 0)
	b.beacon.AddUVSphere([3]float64{0, baseY + 1.84, -4.35}, 0.08, 0.08, 0.08, 6, 10)

	// Twin rear glowing ion thruster bells
	sshipAddThrusterBell(b, [3]float64{-0.52, baseY + 0.06, -5.05}, 0.42, 0.85, 14)
	sshipAddThrusterBell(b, [3]float64{0.52, baseY + 0.06, -5.05}, 0.42, 0.85, 14)

	if landed {
		// Nose landing gear strut + footpad + open bay door
		b.frame.AddCylinderBetween([3]float64{0, baseY - 0.20, 3.15}, [3]float64{0, 0.12, 3.35}, 0.08, 0.07, 8, true, true)
		b.frame.AddCylinderBetween([3]float64{0, baseY - 0.22, 2.65}, [3]float64{0, 0.35, 3.28}, 0.045, 0.045, 6, true, true)
		b.frame.AddBox(-0.22, 0.22, 0.0, 0.12, 3.05, 3.65)
		b.hazard.AddBox(-0.24, 0.24, 0.04, 0.09, 3.12, 3.58)
		// Twin main rear landing gear struts + skids
		for _, sgn := range []float64{-1, 1} {
			gx := sgn * 1.45
			b.frame.AddCylinderBetween([3]float64{sgn * 1.15, baseY - 0.18, -2.15}, [3]float64{gx, 0.12, -2.35}, 0.095, 0.08, 8, true, true)
			b.frame.AddCylinderBetween([3]float64{sgn * 0.72, baseY - 0.32, -2.15}, [3]float64{gx, 0.32, -2.30}, 0.05, 0.05, 6, true, true)
			b.frame.AddBox(gx-0.28, gx+0.28, 0.0, 0.13, -2.85, -1.85)
			b.hazard.AddBox(gx-0.30, gx+0.30, 0.04, 0.09, -2.75, -1.95)
		}
	} else {
		// Flush closed ventral landing-gear bay doors for in-flight spawns
		b.frame.AddBox(-0.24, 0.24, baseY-0.28, baseY-0.22, 2.55, 3.45)
		b.frame.AddMirroredBox(0.85, 1.42, baseY-0.28, baseY-0.20, -2.65, -1.65)
	}
}

// ============================================================================
//  2. DROPSHIP: armored VTOL troop transport with chin turret, swiveling
//     vector-thrust nacelles, rear loading ramp, and landing skids
//
// ============================================================================
func sshipBuildDropship(b *sshipBuilderSet, landed bool, rng *sshipRNG) {
	_ = rng.RangeF(0.98, 1.02)
	baseY := 1.05
	if !landed {
		baseY = 0.55
	}

	// Boxy reinforced armored troop-transport fuselage
	b.hull.AddBox(-1.95, 1.95, baseY, baseY+2.55, -5.20, 2.80)
	// Sloped armored nose & cockpit module
	b.hull.addTaperedZ(2.80, 1.92, baseY+0.12, baseY+2.45, 5.65, 1.22, baseY+0.36, baseY+1.55)
	b.hull.addTaperedZ(5.65, 1.22, baseY+0.36, baseY+1.55, 6.75, 0.72, baseY+0.48, baseY+1.12)
	// Armored cockpit windshield visor
	b.glass.addTaperedZ(3.15, 1.38, baseY+1.52, baseY+2.28, 5.15, 1.02, baseY+1.26, baseY+1.66)
	b.frame.AddOrientedBox([3]float64{0, baseY + 1.84, 4.18}, [3]float64{0.12, 0.85, 0.14}, 0.42, 0, 0)
	// Side armored troop-bay sponsons + trim + hazard stripes
	b.hull.AddMirroredBox(1.90, 2.38, baseY+0.25, baseY+1.55, -4.40, 1.90)
	b.trim.AddMirroredBox(2.34, 2.46, baseY+1.10, baseY+1.42, -4.20, 1.75)
	b.hazard.AddMirroredBox(1.94, 2.42, baseY+0.28, baseY+0.48, -4.25, -3.55)
	b.hazard.AddMirroredBox(1.94, 2.42, baseY+0.28, baseY+0.48, 1.15, 1.80)
	// Dorsal armor spine, sensor dome & dual comms antennae
	b.trim.AddBox(-1.35, 1.35, baseY+2.55, baseY+2.92, -4.60, 2.15)
	b.frame.AddCylinderY(0, 1.25, baseY+2.90, baseY+3.35, 0.46, 0.36, 10)
	b.beacon.AddUVSphere([3]float64{0, baseY + 3.42, 1.25}, 0.12, 0.10, 0.12, 6, 10)
	b.frame.addMirroredCylinderBetween([3]float64{0.95, baseY + 2.88, -3.80}, [3]float64{1.25, baseY + 4.15, -4.45}, 0.045, 0.025, 6, true, true)

	// Chin-mounted twin-barrel autocannon turret
	b.frame.AddCylinderY(0, 5.15, baseY-0.18, baseY+0.36, 0.42, 0.46, 10)
	b.hull.AddBox(-0.34, 0.34, baseY-0.26, baseY+0.12, 4.75, 5.65)
	b.frame.addMirroredCylinderBetween([3]float64{0.14, baseY - 0.08, 5.55}, [3]float64{0.14, baseY - 0.08, 7.10}, 0.068, 0.055, 8, true, true)
	b.beacon.AddUVSphere([3]float64{0, baseY + 0.02, 5.68}, 0.08, 0.08, 0.06, 6, 8)

	// Stub high-mounted wings carrying twin swiveling VTOL vector-thrust nacelles
	b.hull.addMirroredWing(1.88, baseY+2.10, -2.10, 0.85, 0.42, 4.25, baseY+1.92, -1.65, 0.45, 0.34)
	b.trim.addMirroredWing(2.15, baseY+2.32, -1.85, 0.55, 0.06, 3.85, baseY+2.12, -1.45, 0.25, 0.05)

	nacellePitch := 0.0
	if landed {
		// Swiveled downward for VTOL landing/hover
		nacellePitch = 0.52
	}
	for _, sgn := range []float64{-1, 1} {
		nx := sgn * 4.75
		ny := baseY + 1.88
		nz := -0.55
		// Wing-to-nacelle heavy pivot axle
		b.frame.AddCylinderBetween([3]float64{sgn * 4.05, ny, nz}, [3]float64{nx - sgn*0.35, ny, nz}, 0.26, 0.26, 10, true, true)
		// Armored nacelle body
		b.hull.AddOrientedBox([3]float64{nx, ny, nz}, [3]float64{1.35, 1.30, 3.45}, nacellePitch, 0, 0)
		b.trim.AddOrientedBox([3]float64{nx + sgn*0.68, ny + 0.15, nz}, [3]float64{0.10, 0.52, 2.85}, nacellePitch, 0, 0)
		// Forward intake cowl ring
		cP, sP := math.Cos(nacellePitch), math.Sin(nacellePitch)
		fwd := [3]float64{0, -sP, cP}
		inCenter := sshipVecAdd([3]float64{nx, ny, nz}, sshipVecScale(fwd, 1.78))
		inEnd := sshipVecAdd(inCenter, sshipVecScale(fwd, 0.38))
		b.frame.AddCylinderBetween(inCenter, inEnd, 0.56, 0.52, 12, true, true)
		// Rear vectoring ion exhaust nozzle
		exStart := sshipVecAdd([3]float64{nx, ny, nz}, sshipVecScale(fwd, -1.68))
		exEnd := sshipVecAdd([3]float64{nx, ny, nz}, sshipVecScale(fwd, -2.42))
		b.frame.AddCylinderBetween(exStart, exEnd, 0.54, 0.62, 12, true, true)
		b.ion.AddCylinderBetween(
			sshipVecAdd([3]float64{nx, ny, nz}, sshipVecScale(fwd, -1.85)),
			sshipVecAdd([3]float64{nx, ny, nz}, sshipVecScale(fwd, -2.35)),
			0.42, 0.48, 12, true, true,
		)
		// Nacelle navigation beacon
		b.beacon.AddUVSphere([3]float64{nx + sgn*0.72, ny + 0.45, nz + 0.65}, 0.10, 0.10, 0.10, 6, 8)
	}

	// Twin rear tail booms & twin vertical stabilizer fins
	b.hull.AddMirroredBox(1.45, 1.92, baseY+1.55, baseY+2.45, -7.25, -5.05)
	b.hull.AddMirroredOrientedBox([3]float64{1.68, baseY + 3.05, -6.55}, [3]float64{0.20, 1.45, 1.65}, -0.22, 0, 0)
	b.trim.AddMirroredOrientedBox([3]float64{1.68, baseY + 3.45, -6.78}, [3]float64{0.24, 0.38, 1.15}, -0.22, 0, 0)
	b.hull.AddBox(-1.82, 1.82, baseY+2.18, baseY+2.42, -7.15, -6.25)

	// Rear troop loading ramp
	if landed {
		// Deployed loading ramp angled down to deck y=0
		b.frame.AddOrientedBox([3]float64{0, baseY * 0.54, -6.38}, [3]float64{2.65, 0.16, 2.55}, 0.42, 0, 0)
		b.hazard.AddMirroredOrientedBox([3]float64{1.22, baseY*0.54 + 0.08, -6.38}, [3]float64{0.18, 0.08, 2.40}, 0.42, 0, 0)
		// Rear cargo bay interior beacon strip
		b.beacon.AddBox(-1.15, 1.15, baseY+2.15, baseY+2.30, -5.26, -5.18)
	} else {
		// Sealed upright rear loading door
		b.frame.AddBox(-1.45, 1.45, baseY+0.12, baseY+2.25, -5.36, -5.18)
		b.hazard.AddBox(-1.32, 1.32, baseY+0.18, baseY+0.36, -5.40, -5.32)
	}

	// Heavy twin landing skids (deployed vs retracted)
	if landed {
		for _, sgn := range []float64{-1, 1} {
			sx := sgn * 2.15
			// Skid rail flush at y = 0..0.18
			b.frame.AddBox(sx-0.22, sx+0.22, 0.0, 0.18, -4.25, 3.65)
			b.hazard.AddBox(sx-0.24, sx+0.24, 0.05, 0.14, 2.85, 3.55)
			b.hazard.AddBox(sx-0.24, sx+0.24, 0.05, 0.14, -4.15, -3.45)
			// Forward and aft hydraulic shock struts
			b.frame.AddCylinderBetween([3]float64{sgn * 1.75, baseY + 0.10, 2.40}, [3]float64{sx, 0.16, 2.65}, 0.12, 0.10, 8, true, true)
			b.frame.AddCylinderBetween([3]float64{sgn * 1.75, baseY + 0.10, -3.10}, [3]float64{sx, 0.16, -3.30}, 0.12, 0.10, 8, true, true)
		}
	} else {
		// Retracted skid housings tucked flush against lower hull
		b.frame.AddMirroredBox(1.55, 1.98, baseY-0.16, baseY+0.04, -3.65, 2.85)
	}
}

// ============================================================================
//  3. FREIGHTER: heavy industrial orbital cargo hauler with forward offset
//     bridge, exposed spine truss, modular cargo containers, and quad thrusters
//
// ============================================================================
func sshipBuildFreighter(b *sshipBuilderSet, landed bool, rng *sshipRNG) {
	baseY := 1.65
	if !landed {
		baseY = 0.80
	}

	// Forward armored prow hull
	b.hull.AddBox(-3.10, 3.10, baseY+0.40, baseY+3.40, 7.60, 12.60)
	b.hull.addTaperedZ(12.60, 3.05, baseY+0.60, baseY+3.20, 14.30, 2.15, baseY+1.05, baseY+2.65)
	b.hazard.AddBox(-2.95, 2.95, baseY+0.55, baseY+0.92, 12.55, 12.75)

	// Forward offset command bridge tower (starboard side)
	b.hull.AddBox(0.35, 2.95, baseY+3.35, baseY+5.95, 8.20, 11.85)
	b.trim.AddBox(0.25, 3.05, baseY+5.55, baseY+5.98, 8.10, 11.95)
	// Multi-pane tinted bridge viewport
	b.glass.AddBox(0.55, 2.75, baseY+4.45, baseY+5.35, 11.80, 11.98)
	b.glass.AddBox(2.90, 3.02, baseY+4.45, baseY+5.35, 9.20, 11.65)
	// Bridge roof comms mast & warning beacon
	b.frame.AddCylinderY(1.65, 9.60, baseY+5.95, baseY+7.65, 0.14, 0.08, 8)
	b.frame.AddBox(0.85, 2.45, baseY+6.85, baseY+7.00, 9.52, 9.68)
	b.beacon.AddUVSphere([3]float64{1.65, baseY + 7.75, 9.60}, 0.16, 0.16, 0.16, 6, 10)
	// Port forward docking collar
	b.frame.AddCylinderBetween([3]float64{-3.10, baseY + 1.90, 10.20}, [3]float64{-3.75, baseY + 1.90, 10.20}, 0.85, 0.78, 12, true, true)
	b.hazard.AddTorus([3]float64{-3.72, baseY + 1.90, 10.20}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{-1, 0, 0}, 0.80, 0.09, 14, 6)

	// Exposed central titanium spine truss spanning Z = -7.80 .. +7.80
	spineY0 := baseY + 1.25
	spineY1 := baseY + 3.05
	// 4 longitudinal spine longerons
	b.frame.AddMirroredBox(0.75, 1.05, spineY0, spineY0+0.30, -7.80, 7.80)
	b.frame.AddMirroredBox(0.75, 1.05, spineY1-0.30, spineY1, -7.80, 7.80)
	// Dorsal armored fuel conduit & walkway
	b.hull.AddBox(-0.62, 0.62, spineY1-0.10, spineY1+0.42, -7.60, 7.60)
	b.trim.AddBox(-0.32, 0.32, spineY1+0.40, spineY1+0.52, -7.20, 7.20)
	// Cross-bracing truss ribs along the spine
	for i := 0; i <= 5; i++ {
		z := -7.20 + float64(i)*2.88
		b.frame.AddBox(-1.12, 1.12, spineY0, spineY1, z-0.14, z+0.14)
		if i < 5 {
			zNext := z + 2.88
			b.frame.addMirroredCylinderBetween([3]float64{0.92, spineY0 + 0.15, z}, [3]float64{0.92, spineY1 - 0.15, zNext}, 0.09, 0.09, 6, true, true)
		}
	}

	// Modular clamped cargo containers (4 bays x 2 sides = 8 containers)
	for bay := 0; bay < 4; bay++ {
		z0 := -6.60 + float64(bay)*3.55
		z1 := z0 + 3.05
		zc := 0.5 * (z0 + z1)
		for _, sgn := range []float64{-1, 1} {
			cx0 := sgn * 1.25
			cx1 := sgn * 3.85
			if cx0 > cx1 {
				cx0, cx1 = cx1, cx0
			}
			// Alternate container armor/trim styling deterministically with seed
			if (bay+rng.Intn(2))%2 == 0 {
				b.hull.AddBox(cx0, cx1, baseY+0.45, baseY+2.95, z0, z1)
				b.trim.AddBox(cx0-0.04, cx1+0.04, baseY+1.45, baseY+1.95, z0+0.20, z1-0.20)
			} else {
				b.trim.AddBox(cx0, cx1, baseY+0.45, baseY+2.95, z0, z1)
				b.hull.AddBox(cx0-0.04, cx1+0.04, baseY+1.45, baseY+1.95, z0+0.20, z1-0.20)
			}
			// Heavy titanium clamping collars
			b.frame.AddBox(cx0-0.08, cx1+0.08, baseY+0.36, baseY+3.04, z0+0.22, z0+0.46)
			b.frame.AddBox(cx0-0.08, cx1+0.08, baseY+0.36, baseY+3.04, z1-0.46, z1-0.22)
			// Spine-to-container lock arm
			b.frame.AddBox(min(sgn*0.95, sgn*1.32), max(sgn*0.95, sgn*1.32), baseY+1.45, baseY+2.15, zc-0.35, zc+0.35)
			// Corner hazard strip
			b.hazard.AddBox(cx0-0.06, cx1+0.06, baseY+0.48, baseY+0.68, z0+0.50, z1-0.50)
		}
	}

	// Massive rear engineering hull & radiator fins
	b.hull.AddBox(-3.55, 3.55, baseY+0.25, baseY+3.95, -12.60, -7.65)
	b.trim.AddBox(-3.65, 3.65, baseY+2.85, baseY+3.45, -12.20, -8.05)
	b.frame.AddMirroredBox(3.50, 4.45, baseY+1.25, baseY+2.85, -11.90, -8.50)
	b.beacon.AddMirroredBox(3.55, 3.68, baseY+3.60, baseY+3.85, -12.40, -11.90)

	// Quad heavy rear thruster nozzles (2x2 cluster)
	for _, tx := range []float64{-1.85, 1.85} {
		for _, ty := range []float64{baseY + 1.15, baseY + 2.95} {
			sshipAddThrusterBell(b, [3]float64{tx, ty, -12.55}, 0.88, 1.65, 14)
		}
	}

	// Quad heavy hydraulic landing legs (deployed vs retracted)
	if landed {
		for _, lz := range []float64{10.40, -10.20} {
			for _, sgn := range []float64{-1, 1} {
				lx := sgn * 3.15
				b.frame.AddCylinderBetween([3]float64{sgn * 2.45, baseY + 0.55, lz}, [3]float64{lx, 0.24, lz}, 0.28, 0.22, 8, true, true)
				b.frame.AddCylinderBetween([3]float64{sgn * 1.80, baseY + 0.45, lz}, [3]float64{lx, 0.55, lz}, 0.14, 0.14, 6, true, true)
				b.frame.AddBox(lx-0.75, lx+0.75, 0.0, 0.28, lz-0.85, lz+0.85)
				b.hazard.AddBox(lx-0.78, lx+0.78, 0.08, 0.20, lz-0.78, lz+0.78)
			}
		}
	} else {
		// Stowed ventral landing pad plates
		for _, lz := range []float64{10.40, -10.20} {
			b.frame.AddMirroredBox(1.85, 2.95, baseY+0.12, baseY+0.36, lz-0.75, lz+0.75)
		}
	}
}

// ============================================================================
//  4. RECON-DRONE: hovering autonomous scout/combat drone with armored pod,
//     glowing sensor optic eye, angled stabilizer vanes, and twin thruster rings
//
// ============================================================================
func sshipBuildReconDrone(b *sshipBuilderSet, landed bool, rng *sshipRNG) {
	_ = rng.RangeF(0.98, 1.02)
	cy := 0.85
	if !landed {
		cy = 0.65
	}

	// Armored central hexagonal/faceted sensor pod
	b.hull.AddUVSphere([3]float64{0, cy, 0}, 0.58, 0.46, 0.72, 10, 14)
	b.hull.AddBox(-0.46, 0.46, cy-0.32, cy+0.34, -0.58, 0.42)
	b.trim.AddBox(-0.50, 0.50, cy+0.24, cy+0.38, -0.48, 0.36)
	b.hazard.AddMirroredBox(0.45, 0.52, cy-0.14, cy-0.02, -0.40, 0.18)

	// Prominent forward glowing sensor optic eye
	b.frame.AddCylinderBetween([3]float64{0, cy, 0.56}, [3]float64{0, cy, 0.84}, 0.26, 0.22, 14, true, true)
	b.glass.AddUVSphere([3]float64{0, cy, 0.80}, 0.19, 0.19, 0.10, 8, 12)
	b.ion.AddUVSphere([3]float64{0, cy, 0.84}, 0.11, 0.11, 0.06, 6, 10)
	// Secondary under-chin micro-sensor
	b.frame.AddCylinderBetween([3]float64{0, cy - 0.32, 0.22}, [3]float64{0, cy - 0.42, 0.52}, 0.09, 0.07, 8, true, true)
	b.beacon.AddUVSphere([3]float64{0, cy - 0.42, 0.54}, 0.05, 0.05, 0.05, 6, 8)

	// Dorsal comms whip antenna & status beacon
	b.frame.AddCylinderY(0, -0.22, cy+0.36, cy+0.92, 0.028, 0.014, 8)
	b.beacon.AddUVSphere([3]float64{0, cy + 0.95, -0.22}, 0.05, 0.05, 0.05, 6, 8)

	// Four angled X-configuration stabilizer vanes
	vaneAngles := []float64{0.62, -0.62, math.Pi - 0.62, -math.Pi + 0.62}
	for _, ang := range vaneAngles {
		dx, dy := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{dx * 0.42, cy + dy*0.36, -0.32}
		p1 := [3]float64{dx * 0.96, cy + dy*0.72, -0.78}
		b.hull.AddCylinderBetween(p0, p1, 0.085, 0.038, 6, true, true)
		b.trim.AddCylinderBetween(
			[3]float64{dx * 0.65, cy + dy*0.52, -0.52},
			[3]float64{dx * 0.90, cy + dy*0.68, -0.74},
			0.072, 0.048, 6, true, true,
		)
	}

	// Twin side-mounted vectored ducted thruster rings
	for _, sgn := range []float64{-1, 1} {
		tx := sgn * 0.88
		// Outrigger pylon strut
		b.frame.AddCylinderBetween([3]float64{sgn * 0.48, cy, -0.05}, [3]float64{sgn * 0.72, cy, -0.05}, 0.075, 0.065, 8, true, true)
		// Ducted titanium thruster shroud ring (horizontal for hover/VTOL)
		b.frame.AddTorus([3]float64{tx, cy, -0.05}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.28, 0.065, 16, 8)
		// Glowing inner ion propulsion ring
		b.ion.AddTorus([3]float64{tx, cy - 0.02, -0.05}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.21, 0.032, 16, 6)
		// Central rotor/emitter hub
		b.hull.AddCylinderY(tx, -0.05, cy-0.08, cy+0.08, 0.09, 0.09, 10)
	}

	// Rear impulse thruster nozzle
	sshipAddThrusterBell(b, [3]float64{0, cy, -0.70}, 0.20, 0.32, 12)

	// Retractable tripod landing struts
	if landed {
		for i := 0; i < 3; i++ {
			ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
			cx, cz := math.Cos(ang), math.Sin(ang)
			b.frame.AddCylinderBetween([3]float64{cx * 0.26, cy - 0.34, cz * 0.26}, [3]float64{cx * 0.56, 0.04, cz * 0.56}, 0.036, 0.026, 6, true, true)
			b.frame.AddCylinderY(cx*0.56, cz*0.56, 0.0, 0.05, 0.09, 0.07, 8)
		}
	}
}

// ============================================================================
//  5. ESCAPE-POD: faceted aerodynamic orbital reentry capsule / lifeboat with
//     heatshield base, hatch window, retro-thrusters, and distress beacon
//
// ============================================================================
func sshipBuildEscapePod(b *sshipBuilderSet, landed bool, rng *sshipRNG) {
	_ = rng.RangeF(0.98, 1.02)
	baseY := 0.52
	if !landed {
		baseY = 0.0
	}

	// Flared ablative dark-titanium heatshield base (octagonal dome)
	b.frame.AddCylinderY(0, 0, baseY+0.0, baseY+0.26, 1.18, 1.48, 8)
	b.frame.AddCylinderY(0, 0, baseY+0.26, baseY+0.46, 1.48, 1.42, 8)

	// Main faceted conical-octagonal reentry capsule hull
	b.hull.AddCylinderY(0, 0, baseY+0.46, baseY+1.65, 1.40, 1.12, 8)
	b.hull.AddCylinderY(0, 0, baseY+1.65, baseY+2.58, 1.12, 0.68, 8)
	// Secondary trim shoulder collar & hazard reentry band
	b.trim.AddCylinderY(0, 0, baseY+1.52, baseY+1.78, 1.16, 1.10, 8)
	b.hazard.AddCylinderY(0, 0, baseY+0.48, baseY+0.66, 1.42, 1.38, 8)

	// Top docking/parachute collar & blinking distress beacon
	b.frame.AddCylinderY(0, 0, baseY+2.58, baseY+2.92, 0.64, 0.52, 8)
	b.hull.AddCylinderY(0, 0, baseY+2.92, baseY+3.12, 0.44, 0.36, 10)
	b.beacon.AddUVSphere([3]float64{0, baseY + 3.24, 0}, 0.22, 0.18, 0.22, 8, 12)
	b.frame.AddTorus([3]float64{0, baseY + 3.16, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.25, 0.035, 14, 6)
	b.frame.AddCylinderBetween([3]float64{0.34, baseY + 2.86, -0.22}, [3]float64{0.58, baseY + 3.72, -0.35}, 0.028, 0.014, 6, true, true)

	// Reinforced front hatch + recessed tinted viewport window (+Z face)
	b.frame.AddOrientedBox([3]float64{0, baseY + 1.16, 1.24}, [3]float64{0.84, 1.10, 0.16}, -0.22, 0, 0)
	b.hull.AddOrientedBox([3]float64{0, baseY + 1.16, 1.28}, [3]float64{0.72, 0.96, 0.12}, -0.22, 0, 0)
	b.glass.AddOrientedBox([3]float64{0, baseY + 1.38, 1.32}, [3]float64{0.46, 0.34, 0.08}, -0.22, 0, 0)
	b.hazard.AddOrientedBox([3]float64{0, baseY + 0.78, 1.36}, [3]float64{0.62, 0.12, 0.06}, -0.22, 0, 0)

	// Four radial retro-thruster pods around the upper shoulder
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx, cz := math.Cos(ang), math.Sin(ang)
		px, pz := cx*1.12, cz*1.12
		b.hull.AddOrientedBox([3]float64{px, baseY + 1.82, pz}, [3]float64{0.34, 0.62, 0.34}, 0, -ang, 0)
		// Downward-angled retro nozzle
		pTop := [3]float64{cx * 1.18, baseY + 1.54, cz * 1.18}
		pBot := [3]float64{cx * 1.28, baseY + 1.24, cz * 1.28}
		b.frame.AddCylinderBetween(pTop, pBot, 0.14, 0.18, 10, true, true)
		b.ion.AddCylinderBetween(
			[3]float64{cx * 1.22, baseY + 1.44, cz * 1.22},
			[3]float64{cx * 1.27, baseY + 1.26, cz * 1.27},
			0.10, 0.13, 10, true, true,
		)
	}

	// Four radial shock-absorbing landing legs (deployed vs retracted)
	if landed {
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			cx, cz := math.Cos(ang), math.Sin(ang)
			b.frame.AddCylinderBetween([3]float64{cx * 1.26, baseY + 0.46, cz * 1.26}, [3]float64{cx * 1.72, 0.08, cz * 1.72}, 0.085, 0.065, 8, true, true)
			b.frame.AddCylinderBetween([3]float64{cx * 1.12, baseY + 0.16, cz * 1.12}, [3]float64{cx * 1.55, 0.24, cz * 1.55}, 0.048, 0.048, 6, true, true)
			b.frame.AddCylinderY(cx*1.72, cz*1.72, 0.0, 0.10, 0.24, 0.20, 8)
		}
	}
}

// ============================================================================
//  6. LANDING-PAD: heavy octagonal starport landing deck with beveled apron,
//     hazard perimeter markings, glowing approach lights, and fueling tower
//
// ============================================================================
func sshipBuildLandingPad(b *sshipBuilderSet, rng *sshipRNG) {
	_ = rng.RangeF(0.98, 1.02)
	padR := 9.80
	deckY := 0.85

	// Heavy beveled octagonal concrete/steel landing apron grounded at y=0
	b.hull.AddCylinderY(0, 0, 0.0, deckY*0.65, padR*1.08, padR*1.04, 8)
	b.hull.AddCylinderY(0, 0, deckY*0.65, deckY, padR*1.04, padR*0.98, 8)

	// Recessed dark titanium central landing deck & blast grate
	b.frame.AddCylinderY(0, 0, deckY-0.02, deckY+0.06, padR*0.74, padR*0.74, 8)
	b.trim.AddTorus([3]float64{0, deckY + 0.06, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, padR*0.75, 0.14, 16, 6)

	// Hazard yellow landing pad "H" alignment markings & octagonal perimeter strips
	b.hazard.AddMirroredBox(1.85, 2.35, deckY+0.05, deckY+0.09, -2.90, 2.90)
	b.hazard.AddBox(-2.15, 2.15, deckY+0.05, deckY+0.09, -0.32, 0.32)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi*0.25 + math.Pi*0.125
		r := padR * 0.86
		cx, cz := math.Cos(ang)*r, math.Sin(ang)*r
		b.hazard.AddOrientedBox([3]float64{cx, deckY + 0.04, cz}, [3]float64{0.34, 0.06, 3.60}, 0, -ang, 0)
	}

	// Four beveled entry access ramps (N, S, E, W)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		cx, cz := math.Cos(ang)*(padR+0.85), math.Sin(ang)*(padR+0.85)
		b.frame.AddOrientedBox([3]float64{cx, deckY * 0.42, cz}, [3]float64{2.30, 0.24, 3.80}, 0, -ang, -0.32)
	}

	// Eight glowing approach guide light stanchions around the octagonal corners
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		r := padR * 0.94
		lx, lz := math.Cos(ang)*r, math.Sin(ang)*r
		b.frame.AddCylinderY(lx, lz, deckY, deckY+0.42, 0.30, 0.22, 8)
		b.ion.AddCylinderY(lx, lz, deckY+0.42, deckY+0.64, 0.18, 0.16, 10)
		b.frame.AddCylinderY(lx, lz, deckY+0.64, deckY+0.72, 0.20, 0.14, 8)
	}

	// Deck-edge blast deflector shields (3 sides, leaving approach open)
	for _, ang := range []float64{math.Pi * 0.75, math.Pi, -math.Pi * 0.75} {
		r := padR * 0.88
		sx, sz := math.Cos(ang)*r, math.Sin(ang)*r
		b.hull.AddOrientedBox([3]float64{sx, deckY + 0.72, sz}, [3]float64{0.26, 1.35, 3.20}, 0, -ang, 0.26)
		b.trim.AddOrientedBox([3]float64{sx, deckY + 1.18, sz}, [3]float64{0.30, 0.26, 2.95}, 0, -ang, 0.26)
	}

	// Fueling & flight-control tower pylon on the rear-port edge (-X, -Z)
	tx, tz := -6.80, -6.20
	// Armored foundation plinth
	b.hull.AddBox(tx-1.45, tx+1.45, 0.0, deckY+0.55, tz-1.45, tz+1.45)
	// Main structural pylon shaft
	b.frame.AddBox(tx-0.95, tx+0.95, deckY+0.50, deckY+6.60, tz-0.95, tz+0.95)
	b.hull.AddBox(tx-1.10, tx+1.10, deckY+1.80, deckY+3.60, tz-1.08, tz+1.08)
	b.hazard.AddBox(tx-1.14, tx+1.14, deckY+1.55, deckY+1.82, tz-1.12, tz+1.12)
	// Cantilevered flight-control observation cab facing the landing pad
	b.hull.AddBox(tx-1.35, tx+1.75, deckY+6.45, deckY+8.35, tz-1.35, tz+1.65)
	b.trim.AddBox(tx-1.42, tx+1.82, deckY+8.10, deckY+8.45, tz-1.42, tz+1.72)
	// Wrap-around tinted control tower windows
	b.glass.AddBox(tx+1.68, tx+1.82, deckY+6.95, deckY+7.92, tz-1.05, tz+1.45)
	b.glass.AddBox(tx-1.05, tx+1.55, deckY+6.95, deckY+7.92, tz+1.58, tz+1.72)
	// Roof comms spire + warning beacon
	b.frame.AddCylinderY(tx, tz, deckY+8.45, deckY+10.65, 0.14, 0.06, 8)
	b.beacon.AddUVSphere([3]float64{tx, deckY + 10.78, tz}, 0.22, 0.22, 0.22, 8, 10)
	// Cantilevered fueling umbilical boom extending toward the pad center
	b.frame.AddCylinderBetween([3]float64{tx + 0.90, deckY + 4.40, tz + 0.70}, [3]float64{tx + 3.45, deckY + 4.05, tz + 2.85}, 0.22, 0.16, 8, true, true)
	b.trim.AddCylinderBetween([3]float64{tx + 3.45, deckY + 4.05, tz + 2.85}, [3]float64{tx + 3.45, deckY + 2.35, tz + 2.85}, 0.14, 0.12, 8, true, true)
	b.beacon.AddUVSphere([3]float64{tx + 3.45, deckY + 2.28, tz + 2.85}, 0.12, 0.12, 0.12, 6, 8)
}

// ============================================================================
//  7. FUEL-TUG: low-slung spaceport apron utility tractor / fuel tanker cart
//     with armored cab, twin cryo-fuel tanks, and flashing amber roof beacon
//
// ============================================================================
func sshipBuildFuelTug(b *sshipBuilderSet, rng *sshipRNG) {
	_ = rng.RangeF(0.98, 1.02)
	wheelR := 0.44
	deckY := 0.56

	// Heavy low-slung steel chassis & armored bumpers
	b.frame.AddBox(-1.05, 1.05, deckY-0.18, deckY+0.26, -2.55, 2.55)
	b.hull.AddBox(-1.18, 1.18, deckY-0.06, deckY+0.34, -2.65, 2.70)
	// Front heavy push-bar bumper with hazard stripes
	b.hazard.AddBox(-1.24, 1.24, deckY-0.08, deckY+0.32, 2.66, 2.86)
	b.frame.AddBox(-0.65, 0.65, deckY-0.04, deckY+0.22, -2.85, -2.62)

	// Compact low-profile forward armored cab (+Z)
	b.hull.AddBox(-1.08, 1.08, deckY+0.32, deckY+1.42, 0.72, 2.48)
	b.hull.addTaperedZ(2.48, 1.06, deckY+0.34, deckY+1.36, 2.72, 0.96, deckY+0.38, deckY+0.92)
	b.trim.AddBox(-1.12, 1.12, deckY+1.26, deckY+1.46, 0.68, 2.42)
	// Tinted cab windshield & side windows
	b.glass.addTaperedZ(2.34, 0.90, deckY+0.78, deckY+1.24, 2.62, 0.84, deckY+0.78, deckY+0.96)
	b.glass.AddMirroredBox(1.04, 1.12, deckY+0.78, deckY+1.22, 1.05, 2.15)
	// Twin forward headlights
	b.ion.AddMirroredBox(0.68, 0.96, deckY+0.42, deckY+0.60, 2.66, 2.76)

	// Flashing amber roof beacon bar
	b.frame.AddBox(-0.56, 0.56, deckY+1.46, deckY+1.56, 1.38, 1.72)
	b.beacon.AddBox(-0.48, 0.48, deckY+1.56, deckY+1.76, 1.44, 1.66)

	// Pressurized twin cryo-fuel tanks cradled on rear bed (-Z)
	for _, sgn := range []float64{-1, 1} {
		tx := sgn * 0.54
		ty := deckY + 0.86
		b.hull.AddCylinderBetween([3]float64{tx, ty, -2.25}, [3]float64{tx, ty, 0.25}, 0.44, 0.44, 14, true, true)
		b.trim.AddUVSphere([3]float64{tx, ty, 0.25}, 0.43, 0.43, 0.24, 8, 12)
		b.trim.AddUVSphere([3]float64{tx, ty, -2.25}, 0.43, 0.43, 0.24, 8, 12)
		// Titanium saddle straps
		b.frame.AddTorus([3]float64{tx, ty, -1.75}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.45, 0.045, 14, 6)
		b.frame.AddTorus([3]float64{tx, ty, -0.35}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.45, 0.045, 14, 6)
		// Hazard cryo-fuel warning band
		b.hazard.AddCylinderBetween([3]float64{tx, ty, -1.25}, [3]float64{tx, ty, -0.85}, 0.452, 0.452, 14, false, false)
	}
	// Rear fueling valve manifold & hose reel
	b.frame.AddBox(-0.82, 0.82, deckY+0.30, deckY+0.68, -2.58, -2.30)
	b.beacon.AddBox(-0.18, 0.18, deckY+0.68, deckY+0.78, -2.54, -2.42)

	// Six chunky industrial apron wheels (3 axles x 2 sides) grounded flush at y=0
	for _, wz := range []float64{1.75, -0.25, -1.75} {
		// Axle bar
		b.frame.AddCylinderBetween([3]float64{-1.12, wheelR, wz}, [3]float64{1.12, wheelR, wz}, 0.10, 0.10, 8, true, true)
		for _, sgn := range []float64{-1, 1} {
			wx0 := sgn * 0.96
			wx1 := sgn * 1.32
			b.frame.AddCylinderBetween([3]float64{wx0, wheelR, wz}, [3]float64{wx1, wheelR, wz}, wheelR, wheelR, 14, true, true)
			b.trim.AddCylinderBetween([3]float64{wx1, wheelR, wz}, [3]float64{wx1 + sgn*0.04, wheelR, wz}, wheelR*0.56, wheelR*0.50, 10, true, true)
		}
	}
}

// ============================================================================
//  8. HANGAR-BAY: complete miniature sci-fi spaceport diorama combining landing
//     pad, parked starfighter, fuel tug, cargo crates, and guidance beacons
//
// ============================================================================
func sshipBuildHangarBay(b *sshipBuilderSet, rng *sshipRNG) {
	// 1. Base octagonal landing pad with fueling tower (deck surface at y = 0.85)
	sshipBuildLandingPad(b, rng)
	deckY := 0.85

	// 2. Parked starfighter (landed gear deployed) centered on the landing deck
	var fighter sshipBuilderSet
	sshipBuildStarfighter(&fighter, true, rng)
	sshipNormalizeAndGround(&fighter, 10.6, false)
	sshipAppendTransformed(b, &fighter, 1.0, [3]float64{0.2, deckY + 0.05, 0.1}, 0.24)

	// 3. Spaceport fuel tug parked on the starboard apron angled toward the fighter
	var tug sshipBuilderSet
	sshipBuildFuelTug(&tug, rng)
	sshipNormalizeAndGround(&tug, 4.4, false)
	sshipAppendTransformed(b, &tug, 1.0, [3]float64{5.25, deckY + 0.05, -2.45}, -0.92)

	// 4. Stacked modular sci-fi cargo crates on the port-forward apron
	crateSpecs := []struct {
		x, y, z float64
		w, h, d float64
		yaw     float64
	}{
		{-5.35, deckY + 0.05, 2.80, 1.65, 1.15, 1.20, 0.18},
		{-3.60, deckY + 0.05, 4.30, 1.45, 0.95, 1.15, -0.25},
		{-5.25, deckY + 1.20, 2.85, 1.15, 0.82, 0.92, 0.42},
		{4.85, deckY + 0.05, 4.25, 1.55, 1.05, 1.15, 0.12},
	}
	for i, c := range crateSpecs {
		cy := c.y + c.h*0.5
		if i%2 == 0 {
			b.hull.AddOrientedBox([3]float64{c.x, cy, c.z}, [3]float64{c.w, c.h, c.d}, 0, c.yaw, 0)
		} else {
			b.trim.AddOrientedBox([3]float64{c.x, cy, c.z}, [3]float64{c.w, c.h, c.d}, 0, c.yaw, 0)
		}
		b.frame.AddOrientedBox([3]float64{c.x, c.y + c.h - 0.06, c.z}, [3]float64{c.w * 1.04, 0.12, c.d * 1.04}, 0, c.yaw, 0)
		b.hazard.AddOrientedBox([3]float64{c.x, c.y + 0.14, c.z}, [3]float64{c.w * 1.03, 0.16, c.d * 1.03}, 0, c.yaw, 0)
	}

	// 5. Elevated hangar guidance beacon pylons framing the forward approach
	for _, sgn := range []float64{-1, 1} {
		bx := sgn * 4.45
		bz := 7.65
		b.frame.AddCylinderY(bx, bz, deckY, deckY+2.35, 0.22, 0.14, 8)
		b.hazard.AddCylinderY(bx, bz, deckY+0.15, deckY+0.55, 0.25, 0.23, 8)
		b.ion.AddCylinderY(bx, bz, deckY+2.35, deckY+2.85, 0.18, 0.16, 10)
		b.beacon.AddUVSphere([3]float64{bx, deckY + 3.00, bz}, 0.16, 0.16, 0.16, 8, 10)
	}
}

// BuildStarship generates a deterministic procedural sci-fi spacecraft, dropship, drone,
// or spaceport asset resting flush on y = 0 with clean UVs, outward unit normals, tangents,
// and distinct PBR materials.
func BuildStarship(spec StarshipSpec) (*sceneclothedit1.Scene, StarshipStats, error) {
	norm, err := sshipResolveSpec(spec)
	if err != nil {
		return nil, StarshipStats{}, err
	}

	rng := sshipNewRNG(norm.seed)
	var builders sshipBuilderSet
	symmetricPad := false

	switch norm.preset {
	case StarshipTypeStarfighter:
		sshipBuildStarfighter(&builders, norm.landed, rng)
	case StarshipTypeDropship:
		sshipBuildDropship(&builders, norm.landed, rng)
	case StarshipTypeFreighter:
		sshipBuildFreighter(&builders, norm.landed, rng)
	case StarshipTypeReconDrone:
		sshipBuildReconDrone(&builders, norm.landed, rng)
	case StarshipTypeEscapePod:
		sshipBuildEscapePod(&builders, norm.landed, rng)
	case StarshipTypeLandingPad:
		symmetricPad = true
		sshipBuildLandingPad(&builders, rng)
	case StarshipTypeFuelTug:
		sshipBuildFuelTug(&builders, rng)
	case StarshipTypeHangarBay:
		symmetricPad = true
		sshipBuildHangarBay(&builders, rng)
	}

	sshipNormalizeAndGround(&builders, norm.length, symmetricPad)

	pal := norm.palette
	type sshipMatDef struct {
		id   uint32
		name string
		mat  scenemodel.Material
	}
	matDefs := []sshipMatDef{
		{
			id: 1, name: "hull_armor",
			mat: scenemodel.Material{
				Name:      "hull_armor",
				BaseColor: pal.hullColor,
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			id: 2, name: "secondary_trim",
			mat: scenemodel.Material{
				Name:      "secondary_trim",
				BaseColor: pal.trimColor,
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			id: 3, name: "titanium_frame",
			mat: scenemodel.Material{
				Name:      "titanium_frame",
				BaseColor: pal.frameColor,
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			id: 4, name: "cockpit_glass",
			mat: scenemodel.Material{
				Name:      "cockpit_glass",
				BaseColor: pal.glassColor,
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			id: 5, name: "ion_thruster",
			mat: scenemodel.Material{
				Name:      "ion_thruster",
				BaseColor: pal.ionBase,
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive:  pal.ionEmit,
			},
		},
		{
			id: 6, name: "beacon_light",
			mat: scenemodel.Material{
				Name:      "beacon_light",
				BaseColor: pal.beaconBase,
				Roughness: 0.16,
				Metallic:  0.05,
				Emissive:  pal.beaconEmit,
			},
		},
		{
			id: 7, name: "hazard_yellow",
			mat: scenemodel.Material{
				Name:      "hazard_yellow",
				BaseColor: pal.hazardColor,
				Roughness: 0.44,
				Metallic:  0.16,
			},
		},
	}

	layerRoot := scene3d.NewNode("main")
	objName := "starship_" + strings.ReplaceAll(norm.preset, "-", "_")
	rootNode := scene3d.NewNode(objName)
	if err := layerRoot.AddChild(rootNode); err != nil {
		return nil, StarshipStats{}, err
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    = make([]string, 0, len(matDefs))
		nextMeshID  = uint32(1)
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

	for si, slot := range builders.slots() {
		if len(slot.Pos) == 0 || len(slot.Idx) == 0 {
			continue
		}
		md := matDefs[si]
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: slot.Pos,
			Normals:   slot.Nrm,
			UVs:       slot.Uv,
			Indices:   authorwinding.FaceOutward(slot.Pos, slot.Nrm, slot.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, StarshipStats{}, fmt.Errorf("scene: starship %s/%s tangents: %w", norm.preset, md.name, err)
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
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextMeshID,
			MaterialID: md.id,
			Material:   md.mat,
		})
		nextMeshID++
		matNames[md.id] = md.name
		usedMats = append(usedMats, md.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	if len(parts) == 0 {
		return nil, StarshipStats{}, fmt.Errorf("scene: starship %s produced no geometry", norm.preset)
	}

	drawable := &scenemodel.Drawable{
		Node:   rootNode,
		Object: objName,
		Parts:  parts,
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layerRoot},
		Objects:   map[string]*scene3d.Node{objName: rootNode},
		Drawables: []*scenemodel.Drawable{drawable},
		Meshes:    int(nextMeshID - 1),
		Materials: len(usedMats),
	}

	sc := &sceneclothedit1.Scene{
		Path:          objName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := StarshipStats{
		Type:        norm.preset,
		Faction:     norm.faction,
		Length:      norm.length,
		Landed:      norm.landed,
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

// ExportStarshipGLB exports a generated starship Scene to binary glTF 2.0 (.glb).
func ExportStarshipGLB(sc *sceneclothedit1.Scene, stats StarshipStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil starship scene")
	}
	return sceneexportglb.ExportGLB(sc.Built, nil)
}

// BuildStarshipSceneDoc builds a companion NSGo Game v4 SceneDoc with dramatic orbital/hangar
// lighting and hero 3/4 framing for a generated starship or spaceport asset.
func BuildStarshipSceneDoc(glbRelPath string, stats StarshipStats) *sceneformat.SceneDoc {
	_, pal, err := sshipResolveFaction(stats.Faction)
	if err != nil {
		_, pal, _ = sshipResolveFaction(DefaultStarshipFaction)
	}

	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.55)

	az := 0.58
	el := 0.24
	if stats.Type == StarshipTypeLandingPad || stats.Type == StarshipTypeHangarBay {
		el = 0.42
	}
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.0, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := sshipLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := float32(0.28)
	iblInt := float32(0.45)
	expVal := float32(1.08)

	keyInt := float32(2.15)
	rimInt := float32(0.95)
	pointInt := float32(3.20)

	modelID := "starship_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    sshipRoundF32(camX),
			Y:    sshipRoundF32(camY),
			PosZ: sshipRoundF32(camZ),
			RotX: sshipRoundF32(camPitch),
			RotY: sshipRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "orbital_key",
			Name: "Orbital Sun Key",
			X:    sshipRoundF32(cx - dist*0.80),
			Y:    sshipRoundF32(cy + dist*1.10),
			PosZ: sshipRoundF32(cz + dist*0.65),
			RotX: -0.72,
			RotY: -0.68,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "hangar_rim",
			Name: "Hangar Rim Light",
			X:    sshipRoundF32(cx + dist*0.90),
			Y:    sshipRoundF32(cy + dist*0.48),
			PosZ: sshipRoundF32(cz - dist*0.85),
			RotX: -0.32,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "thruster_bounce",
			Name: "Engine Bounce Accent",
			X:    sshipRoundF32(cx),
			Y:    sshipRoundF32(max(0.8, cy)),
			PosZ: sshipRoundF32(stats.Bounds.Min[2] - max(0.8, spanZ*0.18)),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     sshipRoundF32(max(8.0, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Starship " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Starship Hangar - " + stats.Type,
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

// BuildStarshipSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated starship or spaceport asset.
func BuildStarshipSceneYAML(glbRelPath string, stats StarshipStats) ([]byte, error) {
	doc := BuildStarshipSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate starship scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode starship scene: %w", err)
	}
	return raw, nil
}

func sshipLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(sshipClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func sshipRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
