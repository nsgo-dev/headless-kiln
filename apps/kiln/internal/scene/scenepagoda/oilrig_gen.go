package scenepagoda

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

// Supported procedural offshore oil rig prop presets for BuildOilrig.
const (
	OilrigTypeDerrickTower  = "derrick-tower"
	OilrigTypePipeManifold  = "pipe-manifold"
	OilrigTypeMudPumpSkid   = "mud-pump-skid"
	OilrigTypeOffshoreCrane = "offshore-crane"
	OilrigTypeFlareStack    = "flare-stack"
	OilrigTypeLifeboatDavit = "lifeboat-davit"
	OilrigTypeSteelCatwalk  = "steel-catwalk"
	OilrigTypeOilrigDeck    = "oilrig-deck"
)

// Supported offshore industrial material styles for BuildOilrig.
const (
	OilrigStyleNorthSeaRust  = "north-sea-rust"
	OilrigStyleGulfYellow    = "gulf-yellow"
	OilrigStyleArcticSlate   = "arctic-slate"
	OilrigStyleCyberOffshore = "cyber-offshore"
)

// Default parameters for procedural offshore oil rig prop generation.
const (
	DefaultOilrigType  = OilrigTypeDerrickTower
	DefaultOilrigStyle = OilrigStyleNorthSeaRust
	DefaultOilrigSeed  = int64(1)
)

// OilrigTypes returns all 8 supported oil rig prop preset names in canonical order.
func OilrigTypes() []string {
	return []string{
		OilrigTypeDerrickTower,
		OilrigTypePipeManifold,
		OilrigTypeMudPumpSkid,
		OilrigTypeOffshoreCrane,
		OilrigTypeFlareStack,
		OilrigTypeLifeboatDavit,
		OilrigTypeSteelCatwalk,
		OilrigTypeOilrigDeck,
	}
}

// OilrigStyles returns all 4 supported oil rig material style names in canonical order.
func OilrigStyles() []string {
	return []string{
		OilrigStyleNorthSeaRust,
		OilrigStyleGulfYellow,
		OilrigStyleArcticSlate,
		OilrigStyleCyberOffshore,
	}
}

// OilrigOptions configures procedural offshore oil rig and drilling platform prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// world-scale UVs, tangents, and multi-material PBR slots.
type OilrigOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// OilrigReport summarizes a generated procedural offshore oil rig prop asset.
type OilrigReport struct {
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

type olrgMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type olrgPalette struct {
	structuralSteel olrgMatDef
	safetyYellow    olrgMatDef
	rustIron        olrgMatDef
	deckGrating     olrgMatDef
	valveRed        olrgMatDef
	marineOrange    olrgMatDef
	crudePipe       olrgMatDef
	flareFlame      olrgMatDef
	warningBeacon   olrgMatDef

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	keyHex     string
	rimHex     string
	pointHex   string
	fogHex     string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	exposure   float32
	fogDensity float32
}

type olrgResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   olrgPalette
}

func olrgDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case OilrigTypeDerrickTower:
		return 4.8, 4.8, 12.2, true
	case OilrigTypePipeManifold:
		return 4.2, 2.2, 2.3, true
	case OilrigTypeMudPumpSkid:
		return 3.8, 2.1, 2.2, true
	case OilrigTypeOffshoreCrane:
		return 3.6, 9.2, 8.4, true
	case OilrigTypeFlareStack:
		return 3.4, 3.4, 11.0, true
	case OilrigTypeLifeboatDavit:
		return 3.2, 5.2, 4.1, true
	case OilrigTypeSteelCatwalk:
		return 6.0, 1.8, 2.6, true
	case OilrigTypeOilrigDeck:
		return 13.0, 10.4, 12.6, true
	default:
		return 0, 0, 0, false
	}
}

func olrgHexColor(hex string, alpha float32) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: alpha}
	}
	parseByte := func(s string) float32 {
		var v uint8
		for i := range 2 {
			v <<= 4
			c := s[i]
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		f := float64(v) / 255.0
		if f <= 0.04045 {
			return float32(f / 12.92)
		}
		return float32(math.Pow((f+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{
		X: parseByte(hex[0:2]),
		Y: parseByte(hex[2:4]),
		Z: parseByte(hex[4:6]),
		W: alpha,
	}
}

func olrgResolvePalette(style string) (olrgPalette, bool) {
	switch style {
	case OilrigStyleNorthSeaRust:
		return olrgPalette{
			structuralSteel: olrgMatDef{color: olrgHexColor("#445460", 1), roughness: 0.58, metallic: 0.72},
			safetyYellow:    olrgMatDef{color: olrgHexColor("#d9a224", 1), roughness: 0.48, metallic: 0.22},
			rustIron:        olrgMatDef{color: olrgHexColor("#7d3f26", 1), roughness: 0.84, metallic: 0.45},
			deckGrating:     olrgMatDef{color: olrgHexColor("#6f777c", 1), roughness: 0.52, metallic: 0.82},
			valveRed:        olrgMatDef{color: olrgHexColor("#b82924", 1), roughness: 0.36, metallic: 0.32},
			marineOrange:    olrgMatDef{color: olrgHexColor("#e3531a", 1), roughness: 0.34, metallic: 0.14},
			crudePipe:       olrgMatDef{color: olrgHexColor("#22262b", 1), roughness: 0.40, metallic: 0.78},
			flareFlame:      olrgMatDef{color: olrgHexColor("#ff9c2a", 1), roughness: 0.25, metallic: 0.0, emissive: math3d.Vec3{X: 3.4, Y: 1.75, Z: 0.35}},
			warningBeacon:   olrgMatDef{color: olrgHexColor("#ff2d20", 1), roughness: 0.20, metallic: 0.0, emissive: math3d.Vec3{X: 3.1, Y: 0.28, Z: 0.18}},
			skyZenith:       "#34485c",
			skyHorizon:      "#9caab5",
			skyGround:       "#1c2c38",
			ambientHex:      "#9daab4",
			keyHex:          "#f2e2cb",
			rimHex:          "#7ea4bf",
			pointHex:        "#ff8833",
			fogHex:          "#8d9ca8",
			ambInt:          0.42,
			iblInt:          0.54,
			keyInt:          2.25,
			rimInt:          0.85,
			pointInt:        2.60,
			exposure:        1.04,
			fogDensity:      0.010,
		}, true
	case OilrigStyleGulfYellow:
		return olrgPalette{
			structuralSteel: olrgMatDef{color: olrgHexColor("#3a5970", 1), roughness: 0.46, metallic: 0.68},
			safetyYellow:    olrgMatDef{color: olrgHexColor("#f2bc1b", 1), roughness: 0.38, metallic: 0.24},
			rustIron:        olrgMatDef{color: olrgHexColor("#6b4432", 1), roughness: 0.78, metallic: 0.50},
			deckGrating:     olrgMatDef{color: olrgHexColor("#7f8991", 1), roughness: 0.46, metallic: 0.85},
			valveRed:        olrgMatDef{color: olrgHexColor("#cc2c26", 1), roughness: 0.32, metallic: 0.30},
			marineOrange:    olrgMatDef{color: olrgHexColor("#f25c19", 1), roughness: 0.30, metallic: 0.12},
			crudePipe:       olrgMatDef{color: olrgHexColor("#262b30", 1), roughness: 0.36, metallic: 0.80},
			flareFlame:      olrgMatDef{color: olrgHexColor("#ffaa32", 1), roughness: 0.24, metallic: 0.0, emissive: math3d.Vec3{X: 3.6, Y: 1.95, Z: 0.42}},
			warningBeacon:   olrgMatDef{color: olrgHexColor("#ff3526", 1), roughness: 0.18, metallic: 0.0, emissive: math3d.Vec3{X: 3.2, Y: 0.32, Z: 0.20}},
			skyZenith:       "#2e72b8",
			skyHorizon:      "#c8dce8",
			skyGround:       "#1c4866",
			ambientHex:      "#c8dae6",
			keyHex:          "#fff0d4",
			rimHex:          "#94c8eb",
			pointHex:        "#ffa040",
			fogHex:          "#bdd4e3",
			ambInt:          0.48,
			iblInt:          0.62,
			keyInt:          2.65,
			rimInt:          0.80,
			pointInt:        2.40,
			exposure:        1.06,
			fogDensity:      0.006,
		}, true
	case OilrigStyleArcticSlate:
		return olrgPalette{
			structuralSteel: olrgMatDef{color: olrgHexColor("#6f818f", 1), roughness: 0.50, metallic: 0.74},
			safetyYellow:    olrgMatDef{color: olrgHexColor("#d9b53b", 1), roughness: 0.44, metallic: 0.20},
			rustIron:        olrgMatDef{color: olrgHexColor("#5e4d47", 1), roughness: 0.80, metallic: 0.52},
			deckGrating:     olrgMatDef{color: olrgHexColor("#8e9aa3", 1), roughness: 0.48, metallic: 0.84},
			valveRed:        olrgMatDef{color: olrgHexColor("#b52d30", 1), roughness: 0.34, metallic: 0.34},
			marineOrange:    olrgMatDef{color: olrgHexColor("#de5826", 1), roughness: 0.32, metallic: 0.15},
			crudePipe:       olrgMatDef{color: olrgHexColor("#2c343d", 1), roughness: 0.38, metallic: 0.78},
			flareFlame:      olrgMatDef{color: olrgHexColor("#ff9628", 1), roughness: 0.24, metallic: 0.0, emissive: math3d.Vec3{X: 3.5, Y: 1.70, Z: 0.38}},
			warningBeacon:   olrgMatDef{color: olrgHexColor("#ff2a2a", 1), roughness: 0.18, metallic: 0.0, emissive: math3d.Vec3{X: 3.2, Y: 0.25, Z: 0.22}},
			skyZenith:       "#466482",
			skyHorizon:      "#d4e0e8",
			skyGround:       "#2c4152",
			ambientHex:      "#cad8e3",
			keyHex:          "#eef5ff",
			rimHex:          "#a5c7e6",
			pointHex:        "#ff9442",
			fogHex:          "#c4d4e0",
			ambInt:          0.46,
			iblInt:          0.60,
			keyInt:          2.35,
			rimInt:          0.88,
			pointInt:        2.50,
			exposure:        1.05,
			fogDensity:      0.009,
		}, true
	case OilrigStyleCyberOffshore:
		return olrgPalette{
			structuralSteel: olrgMatDef{color: olrgHexColor("#262d38", 1), roughness: 0.38, metallic: 0.86},
			safetyYellow:    olrgMatDef{color: olrgHexColor("#e8c01c", 1), roughness: 0.32, metallic: 0.34},
			rustIron:        olrgMatDef{color: olrgHexColor("#473636", 1), roughness: 0.68, metallic: 0.62},
			deckGrating:     olrgMatDef{color: olrgHexColor("#3e4854", 1), roughness: 0.36, metallic: 0.90},
			valveRed:        olrgMatDef{color: olrgHexColor("#d92338", 1), roughness: 0.28, metallic: 0.42},
			marineOrange:    olrgMatDef{color: olrgHexColor("#ff521c", 1), roughness: 0.26, metallic: 0.24},
			crudePipe:       olrgMatDef{color: olrgHexColor("#171b22", 1), roughness: 0.30, metallic: 0.88},
			flareFlame:      olrgMatDef{color: olrgHexColor("#ff7b24", 1), roughness: 0.20, metallic: 0.0, emissive: math3d.Vec3{X: 3.8, Y: 1.60, Z: 0.45}},
			warningBeacon:   olrgMatDef{color: olrgHexColor("#ff1f40", 1), roughness: 0.16, metallic: 0.0, emissive: math3d.Vec3{X: 3.6, Y: 0.22, Z: 0.55}},
			skyZenith:       "#101a2b",
			skyHorizon:      "#273e57",
			skyGround:       "#0c1521",
			ambientHex:      "#455c78",
			keyHex:          "#b8d4f2",
			rimHex:          "#38b8e0",
			pointHex:        "#ff6e2e",
			fogHex:          "#1d3045",
			ambInt:          0.34,
			iblInt:          0.46,
			keyInt:          1.95,
			rimInt:          1.15,
			pointInt:        2.90,
			exposure:        1.08,
			fogDensity:      0.011,
		}, true
	default:
		return olrgPalette{}, false
	}
}

func olrgIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func olrgResolveOptions(opts OilrigOptions) (olrgResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultOilrigType
	}
	defW, defD, defH, ok := olrgDefaultDims(assetType)
	if !ok {
		return olrgResolvedOpts{}, fmt.Errorf("scene: unsupported oilrig type %q (want one of: %s)", opts.Type, strings.Join(OilrigTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultOilrigStyle
	}
	pal, ok := olrgResolvePalette(style)
	if !ok {
		return olrgResolvedOpts{}, fmt.Errorf("scene: unsupported oilrig style %q (want one of: %s)", opts.Style, strings.Join(OilrigStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defW
	} else if !olrgIsPositiveFinite(w) {
		return olrgResolvedOpts{}, fmt.Errorf("scene: oilrig width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !olrgIsPositiveFinite(d) {
		return olrgResolvedOpts{}, fmt.Errorf("scene: oilrig depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !olrgIsPositiveFinite(h) {
		return olrgResolvedOpts{}, fmt.Errorf("scene: oilrig height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultOilrigSeed
	}

	return olrgResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// olrgRNG is a deterministic xorshift64* PRNG for oil rig prop variations.
type olrgRNG struct {
	state uint64
}

func olrgNewRNG(seed int64) *olrgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &olrgRNG{state: s}
}

func (r *olrgRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *olrgRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *olrgRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *olrgRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// olrgMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type olrgMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func olrgNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func olrgCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func olrgSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func olrgAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func olrgScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func olrgDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func olrgTriplanarUV(p, n [3]float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[2])}
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: float32(p[2]), Y: float32(p[1])}
	default:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[1])}
	}
}

func (b *olrgMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *olrgMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := olrgNormalize3(n)
	i0 := b.AddVertex(p0, nn, olrgTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, olrgTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, olrgTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *olrgMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := olrgNormalize3(n)
	i0 := b.AddVertex(p0, nn, olrgTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, olrgTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, olrgTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, olrgTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *olrgMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

// addBeam emits a rectangular steel beam along segment a->c with cross-section thickness w x h.
func (b *olrgMeshBuilder) AddBeam(a, c [3]float64, w, h float64) {
	axis := olrgSub3(c, a)
	length := math.Sqrt(olrgDot3(axis, axis))
	if length < 1e-6 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := olrgScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := olrgNormalize3(olrgCross3(dir, ref))
	up := olrgNormalize3(olrgCross3(right, dir))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, rx, uy float64) [3]float64 {
		return olrgAdd3(base, olrgAdd3(olrgScale3(right, rx), olrgScale3(up, uy)))
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	c0 := pt(c, -hw, -hh)
	c1 := pt(c, hw, -hh)
	c2 := pt(c, hw, hh)
	c3 := pt(c, -hw, hh)

	negDir := olrgScale3(dir, -1)
	negRight := olrgScale3(right, -1)
	negUp := olrgScale3(up, -1)

	b.AddQuad(a0, a3, a2, a1, negDir)
	b.AddQuad(c0, c1, c2, c3, dir)
	b.AddQuad(a0, a1, c1, c0, negUp)
	b.AddQuad(a1, a2, c2, c1, right)
	b.AddQuad(a2, a3, c3, c2, up)
	b.AddQuad(a3, a0, c0, c3, negRight)
}

// addPipe emits a closed cylindrical tube along segment a->c with radius r.
func (b *olrgMeshBuilder) addPipe(a, c [3]float64, r float64, segs int) {
	axis := olrgSub3(c, a)
	length := math.Sqrt(olrgDot3(axis, axis))
	if length < 1e-6 || r <= 1e-7 || segs < 3 {
		return
	}
	dir := olrgScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := olrgNormalize3(olrgCross3(dir, ref))
	up := olrgNormalize3(olrgCross3(right, dir))
	negDir := olrgScale3(dir, -1)

	pt := func(base [3]float64, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return olrgAdd3(base, olrgAdd3(olrgScale3(right, r*ca), olrgScale3(up, r*sa)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		cm, sm := math.Cos(am), math.Sin(am)
		nSide := olrgNormalize3(olrgAdd3(olrgScale3(right, cm), olrgScale3(up, sm)))

		p00 := pt(a, a0)
		p10 := pt(a, a1)
		p11 := pt(c, a1)
		p01 := pt(c, a0)

		b.AddQuad(p00, p10, p11, p01, nSide)
		b.AddTri(a, p10, p00, negDir)
		b.AddTri(c, p01, p11, dir)
	}
}

// addCylinderY emits a closed vertical frustum/cylinder centered at (cx, cz) from y0 (r0) to y1 (r1).
func (b *olrgMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 <= y0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		nSide := olrgNormalize3([3]float64{nr * cm, ny, nr * sm})
		if r1 <= 1e-7 {
			b.AddTri(p10, p00, [3]float64{cx, y1, cz}, nSide)
		} else if r0 <= 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, nSide)
		} else {
			b.AddQuad(p10, p00, p01, p11, nSide)
		}

		if r1 > 1e-7 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, [3]float64{0, 1, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, [3]float64{0, -1, 0})
		}
	}
}

// addCylinderX emits a closed horizontal cylinder/frustum along X from x0 (r0) to x1 (r1) at (cy, cz).
func (b *olrgMeshBuilder) AddCylinderX(cy, cz, x0, x1, r0, r1 float64, segs int) {
	if x1 <= x0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dx := x1 - x0
	dr := r0 - r1
	slopeLen := math.Hypot(dx, dr)
	nx := dr / slopeLen
	nr := dx / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		p00 := [3]float64{x0, cy + r0*c0, cz + r0*s0}
		p10 := [3]float64{x0, cy + r0*c1, cz + r0*s1}
		p11 := [3]float64{x1, cy + r1*c1, cz + r1*s1}
		p01 := [3]float64{x1, cy + r1*c0, cz + r1*s0}

		nSide := olrgNormalize3([3]float64{nx, nr * cm, nr * sm})
		b.AddQuad(p00, p10, p11, p01, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{x1, cy, cz}, p01, p11, [3]float64{1, 0, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{x0, cy, cz}, p10, p00, [3]float64{-1, 0, 0})
		}
	}
}

// addCylinderZ emits a closed horizontal cylinder/frustum along Z from z0 (r0) to z1 (r1) at (cx, cy).
func (b *olrgMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if z1 <= z0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dz := z1 - z0
	dr := r0 - r1
	slopeLen := math.Hypot(dz, dr)
	nz := dr / slopeLen
	nr := dz / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		p00 := [3]float64{cx + r0*c0, cy + r0*s0, z0}
		p10 := [3]float64{cx + r0*c1, cy + r0*s1, z0}
		p11 := [3]float64{cx + r1*c1, cy + r1*s1, z1}
		p01 := [3]float64{cx + r1*c0, cy + r1*s0, z1}

		nSide := olrgNormalize3([3]float64{nr * cm, nr * sm, nz})
		b.AddQuad(p10, p00, p01, p11, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z1}, p01, p11, [3]float64{0, 0, 1})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z0}, p10, p00, [3]float64{0, 0, -1})
		}
	}
}

// addRingY emits a closed hollow cylindrical ring around Y from y0 to y1 with radii rIn..rOut.
func (b *olrgMeshBuilder) AddRingY(cx, cz, y0, y1, rIn, rOut float64, segs int) {
	if y1 <= y0+1e-7 || rOut <= rIn+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		o00 := [3]float64{cx + rOut*c0, y0, cz + rOut*s0}
		o10 := [3]float64{cx + rOut*c1, y0, cz + rOut*s1}
		o11 := [3]float64{cx + rOut*c1, y1, cz + rOut*s1}
		o01 := [3]float64{cx + rOut*c0, y1, cz + rOut*s0}

		i00 := [3]float64{cx + rIn*c0, y0, cz + rIn*s0}
		i10 := [3]float64{cx + rIn*c1, y0, cz + rIn*s1}
		i11 := [3]float64{cx + rIn*c1, y1, cz + rIn*s1}
		i01 := [3]float64{cx + rIn*c0, y1, cz + rIn*s0}

		b.AddQuad(o10, o00, o01, o11, [3]float64{cm, 0, sm})
		b.AddQuad(i00, i10, i11, i01, [3]float64{-cm, 0, -sm})
		b.AddQuad(o01, i01, i11, o11, [3]float64{0, 1, 0})
		b.AddQuad(o10, i10, i00, o00, [3]float64{0, -1, 0})
	}
}

// addEllipsoid emits a smooth UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *olrgMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := olrgNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
		return p, n
	}
	for r := range rings {
		p0 := math.Pi * float64(r) / float64(rings)
		p1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			a, na := pt(p0, t0)
			bPt, nb := pt(p0, t1)
			c, nc := pt(p1, t1)
			d, nd := pt(p1, t0)
			nAvg := olrgNormalize3([3]float64{
				na[0] + nb[0] + nc[0] + nd[0],
				na[1] + nb[1] + nc[1] + nd[1],
				na[2] + nb[2] + nc[2] + nd[2],
			})
			if r == 0 {
				b.AddTri(a, c, d, nAvg)
			} else if r == rings-1 {
				b.AddTri(a, bPt, d, nAvg)
			} else {
				b.AddQuad(a, bPt, c, d, nAvg)
			}
		}
	}
}

type olrgBuilders struct {
	structuralSteel olrgMeshBuilder
	safetyYellow    olrgMeshBuilder
	rustIron        olrgMeshBuilder
	deckGrating     olrgMeshBuilder
	valveRed        olrgMeshBuilder
	marineOrange    olrgMeshBuilder
	crudePipe       olrgMeshBuilder
	flareFlame      olrgMeshBuilder
	warningBeacon   olrgMeshBuilder
}

// BuildOilrig generates a deterministic, y=0 grounded procedural offshore oil rig prop
// with multi-material PBR slots, clean outward unit normals, UVs, and glTF tangents.
func BuildOilrig(opts OilrigOptions) (*scenemodel.Built, OilrigReport, error) {
	norm, err := olrgResolveOptions(opts)
	if err != nil {
		return nil, OilrigReport{}, err
	}

	rng := olrgNewRNG(norm.seed)
	var ob olrgBuilders

	switch norm.assetType {
	case OilrigTypeDerrickTower:
		olrgBuildDerrickTower(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypePipeManifold:
		olrgBuildPipeManifold(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypeMudPumpSkid:
		olrgBuildMudPumpSkid(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypeOffshoreCrane:
		olrgBuildOffshoreCrane(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypeFlareStack:
		olrgBuildFlareStack(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypeLifeboatDavit:
		olrgBuildLifeboatDavit(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypeSteelCatwalk:
		olrgBuildSteelCatwalk(&ob, norm.width, norm.depth, norm.height, rng)
	case OilrigTypeOilrigDeck:
		olrgBuildOilrigDeck(&ob, norm.width, norm.depth, norm.height, rng)
	}

	type olrgSlot struct {
		name    string
		builder *olrgMeshBuilder
		mat     olrgMatDef
	}
	pal := norm.palette
	slots := []olrgSlot{
		{name: "structural_steel", builder: &ob.structuralSteel, mat: pal.structuralSteel},
		{name: "safety_yellow", builder: &ob.safetyYellow, mat: pal.safetyYellow},
		{name: "rust_iron", builder: &ob.rustIron, mat: pal.rustIron},
		{name: "deck_grating", builder: &ob.deckGrating, mat: pal.deckGrating},
		{name: "valve_red", builder: &ob.valveRed, mat: pal.valveRed},
		{name: "marine_orange", builder: &ob.marineOrange, mat: pal.marineOrange},
		{name: "crude_pipe", builder: &ob.crudePipe, mat: pal.crudePipe},
		{name: "flare_flame", builder: &ob.flareFlame, mat: pal.flareFlame},
		{name: "warning_beacon", builder: &ob.warningBeacon, mat: pal.warningBeacon},
	}

	// Enforce exact Y=0 ground alignment across all material builders.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shiftY
			}
		}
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, OilrigReport{}, fmt.Errorf("scene: oilrig %s %s tangents: %w", norm.assetType, sl.name, err)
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
		if sl.mat.emissive.X > 0 || sl.mat.emissive.Y > 0 || sl.mat.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.mat.color,
			Roughness:   sl.mat.roughness,
			Metallic:    sl.mat.metallic,
			Emissive:    sl.mat.emissive,
			AlphaMode:   sl.mat.alphaMode,
			DoubleSided: sl.mat.doubleSided,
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
		return nil, OilrigReport{}, fmt.Errorf("scene: oilrig %q produced no geometry", norm.assetType)
	}

	nodeName := "oilrig_" + strings.ReplaceAll(norm.assetType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, OilrigReport{}, err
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

	report := OilrigReport{
		Type:        norm.assetType,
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

func olrgRoundF32(v float64) float32 {
	return float32(math.Round(v*1000) / 1000)
}

func olrgLookAtEuler(fromX, fromY, fromZ, toX, toY, toZ float64) (pitch, yaw float64) {
	dx := toX - fromX
	dy := toY - fromY
	dz := toZ - fromZ
	horiz := math.Hypot(dx, dz)
	if horiz < 1e-6 {
		return 0, 0
	}
	yaw = math.Atan2(-dx, -dz)
	pitch = math.Atan2(dy, horiz)
	return pitch, yaw
}

// BuildOilrigSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated offshore
// oil rig GLB asset with marine atmospheric lighting and hero camera framing.
func BuildOilrigSceneDoc(glbRelPath string, report OilrigReport) *sceneformat.SceneDoc {
	pal, ok := olrgResolvePalette(report.Style)
	if !ok {
		pal, _ = olrgResolvePalette(DefaultOilrigStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.75)

	az := 0.56
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.9, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := olrgLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.78)
	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "oilrig_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    olrgRoundF32(camX),
			Y:    olrgRoundF32(camY),
			PosZ: olrgRoundF32(camZ),
			RotX: olrgRoundF32(camPitch),
			RotY: olrgRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "offshore_sun",
			Name: "Offshore Sun Key",
			X:    olrgRoundF32(cx - dist*0.72),
			Y:    olrgRoundF32(cy + dist*1.12),
			PosZ: olrgRoundF32(cz + dist*0.58),
			RotX: -0.72,
			RotY: -0.66,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "ocean_rim",
			Name: "Ocean Horizon Rim",
			X:    olrgRoundF32(cx + dist*0.80),
			Y:    olrgRoundF32(cy + dist*0.48),
			PosZ: olrgRoundF32(cz - dist*0.78),
			RotX: -0.28,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "flare_beacon_glow",
			Name: "Flare & Beacon Glow",
			X:    olrgRoundF32(cx + spanX*0.26),
			Y:    olrgRoundF32(max(1.2, spanY*0.62)),
			PosZ: olrgRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     olrgRoundF32(max(8.0, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Oilrig " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Offshore Oil Rig - " + report.Type,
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
				HeightFalloff: 0.18,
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

// BuildOilrigSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated offshore oil rig asset.
func BuildOilrigSceneYAML(glbRelPath string, report OilrigReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: oilrig scene model path cannot be empty")
	}
	doc := BuildOilrigSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate oilrig scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode oilrig scene: %w", err)
	}
	return raw, nil
}

// ============================================================================
// Shared offshore industrial component helpers
// ============================================================================

// olrgAddBeacon emits a red aviation/deck obstruction beacon lamp atop a steel mount at (cx, baseY, cz).
func olrgAddBeacon(ob *olrgBuilders, cx, baseY, cz, scale float64) {
	r := 0.085 * scale
	h := 0.22 * scale
	ob.structuralSteel.AddCylinderY(cx, cz, baseY, baseY+0.08*scale, r*1.25, r*1.1, 10)
	ob.warningBeacon.AddCylinderY(cx, cz, baseY+0.08*scale, baseY+0.08*scale+h*0.72, r*0.86, r*0.78, 12)
	ob.warningBeacon.AddEllipsoid(cx, baseY+0.08*scale+h*0.72, cz, r*0.78, r*0.65, r*0.78, 5, 10)
	ob.rustIron.AddRingY(cx, cz, baseY+0.08*scale+h*0.30, baseY+0.08*scale+h*0.38, r*0.92, r*1.04, 10)
}

// olrgAddHandwheelValve emits a pressurized red gate valve with flanged neck and spoked handwheel.
func olrgAddHandwheelValve(ob *olrgBuilders, cx, cy, cz, stemH, wheelR, rotOffset float64) {
	// Flanged bonnet + stem.
	ob.valveRed.AddCylinderY(cx, cz, cy, cy+stemH*0.48, wheelR*0.42, wheelR*0.30, 10)
	ob.structuralSteel.AddCylinderY(cx, cz, cy+stemH*0.48, cy+stemH, wheelR*0.14, wheelR*0.14, 8)
	// Handwheel rim and 4 spokes.
	wy := cy + stemH
	ob.valveRed.AddRingY(cx, cz, wy-0.028, wy+0.028, wheelR*0.78, wheelR, 14)
	ob.valveRed.AddCylinderY(cx, cz, wy-0.036, wy+0.036, wheelR*0.24, wheelR*0.24, 10)
	for i := range 4 {
		ang := rotOffset + float64(i)*math.Pi*0.5
		px := cx + wheelR*0.86*math.Cos(ang)
		pz := cz + wheelR*0.86*math.Sin(ang)
		ob.valveRed.AddBeam([3]float64{cx, wy, cz}, [3]float64{px, wy, pz}, 0.032, 0.032)
	}
}

// olrgAddHandrailSpan emits a tubular safety yellow handrail with top rail, mid rail, toeboard, and posts.
func olrgAddHandrailSpan(ob *olrgBuilders, x0, z0, x1, z1, deckY, railH float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	p0Top := [3]float64{x0, deckY + railH, z0}
	p1Top := [3]float64{x1, deckY + railH, z1}
	p0Mid := [3]float64{x0, deckY + railH*0.52, z0}
	p1Mid := [3]float64{x1, deckY + railH*0.52, z1}
	p0Toe := [3]float64{x0, deckY + 0.06, z0}
	p1Toe := [3]float64{x1, deckY + 0.06, z1}

	ob.safetyYellow.addPipe(p0Top, p1Top, 0.026, 8)
	ob.safetyYellow.addPipe(p0Mid, p1Mid, 0.022, 8)
	ob.safetyYellow.AddBeam(p0Toe, p1Toe, 0.03, 0.11)

	for i := range posts {
		t := float64(i) / float64(posts-1)
		px := x0 + (x1-x0)*t
		pz := z0 + (z1-z0)*t
		ob.safetyYellow.addPipe([3]float64{px, deckY, pz}, [3]float64{px, deckY + railH, pz}, 0.024, 8)
	}
}

func olrgMergeSub(dst, src *olrgBuilders, ox, oy, oz float64) {
	mergeOne := func(d, s *olrgMeshBuilder) {
		base := uint32(len(d.Pos))
		for i := range s.Pos {
			p := s.Pos[i]
			d.Pos = append(d.Pos, math3d.Vec3{
				X: p.X + float32(ox),
				Y: p.Y + float32(oy),
				Z: p.Z + float32(oz),
			})
			d.Nrm = append(d.Nrm, s.Nrm[i])
			d.Uv = append(d.Uv, s.Uv[i])
		}
		for _, idx := range s.Idx {
			d.Idx = append(d.Idx, base+idx)
		}
	}
	mergeOne(&dst.structuralSteel, &src.structuralSteel)
	mergeOne(&dst.safetyYellow, &src.safetyYellow)
	mergeOne(&dst.rustIron, &src.rustIron)
	mergeOne(&dst.deckGrating, &src.deckGrating)
	mergeOne(&dst.valveRed, &src.valveRed)
	mergeOne(&dst.marineOrange, &src.marineOrange)
	mergeOne(&dst.crudePipe, &src.crudePipe)
	mergeOne(&dst.flareFlame, &src.flareFlame)
	mergeOne(&dst.warningBeacon, &src.warningBeacon)
}

// ============================================================================
// Preset 1: derrick-tower
// Tapered lattice drilling derrick with bolted substructure, rotary table,
// drill string, travelling block, cantilevered monkey board, caged ladder,
// crown block sheaves, and aviation obstruction beacons.
// ============================================================================

func olrgBuildDerrickTower(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := min(0.72, h*0.07)

	// Substructure steel plinth with heavy perimeter I-beams and galvanized drill floor.
	ob.structuralSteel.AddBox(-hw, hw, 0, baseH*0.42, -hd, hd)
	ob.deckGrating.AddBox(-hw+0.12, hw-0.12, baseH*0.42, baseH, -hd+0.12, hd-0.12)
	// Safety yellow perimeter curb + corner gusset pads.
	ob.safetyYellow.AddBox(-hw-0.03, hw+0.03, baseH-0.10, baseH+0.05, hd-0.08, hd+0.03)
	ob.safetyYellow.AddBox(-hw-0.03, hw+0.03, baseH-0.10, baseH+0.05, -hd-0.03, -hd+0.08)

	// Rotary table housing centered on the drill floor.
	rtR := min(hw, hd) * 0.30
	ob.rustIron.AddCylinderY(0, 0, baseH, baseH+0.26, rtR*1.12, rtR, 14)
	ob.crudePipe.AddRingY(0, 0, baseH+0.24, baseH+0.34, rtR*0.48, rtR*0.86, 14)

	// Tapered 4-leg steel lattice tower.
	crownY := h * 0.90
	topHW := hw * 0.34
	topHD := hd * 0.34
	legT := max(0.11, min(w, d)*0.032)

	cornerAt := func(t float64, sx, sz float64) [3]float64 {
		x := sx * (hw*0.86*(1-t) + topHW*t)
		z := sz * (hd*0.86*(1-t) + topHD*t)
		y := baseH + (crownY-baseH)*t
		return [3]float64{x, y, z}
	}

	signs := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, s := range signs {
		p0 := cornerAt(0, s[0], s[1])
		p1 := cornerAt(1, s[0], s[1])
		ob.structuralSteel.AddBeam(p0, p1, legT, legT)
		// Bolted base shoe.
		ob.rustIron.AddBox(p0[0]-legT*1.3, p0[0]+legT*1.3, baseH, baseH+0.18, p0[2]-legT*1.3, p0[2]+legT*1.3)
	}

	tiers := 5 + rng.IntN(2)
	braceT := legT * 0.52
	for tier := range tiers {
		t0 := float64(tier) / float64(tiers)
		t1 := float64(tier+1) / float64(tiers)
		for f := range 4 {
			sA := signs[f]
			sB := signs[(f+1)%4]
			a0 := cornerAt(t0, sA[0], sA[1])
			b0 := cornerAt(t0, sB[0], sB[1])
			a1 := cornerAt(t1, sA[0], sA[1])
			b1 := cornerAt(t1, sB[0], sB[1])

			// Horizontal girt at tier top.
			ob.structuralSteel.AddBeam(a1, b1, braceT*1.15, braceT*1.15)
			// X-bracing diagonals on all faces (leave lower +Z face open for pipe entry).
			if tier == 0 && f == 2 {
				continue
			}
			ob.structuralSteel.AddBeam(a0, b1, braceT, braceT)
			ob.structuralSteel.AddBeam(b0, a1, braceT, braceT)
		}
	}

	// Cantilevered monkey board (racking platform) at ~62% height on +X side.
	mbT := 0.62
	mbY := baseH + (crownY-baseH)*mbT
	mbX0 := cornerAt(mbT, 1, 0)[0] - 0.12
	mbX1 := mbX0 + w*0.24
	mbHD := hd * 0.44
	ob.deckGrating.AddBox(mbX0, mbX1, mbY-0.06, mbY+0.04, -mbHD, mbHD)
	olrgAddHandrailSpan(ob, mbX1, -mbHD, mbX1, mbHD, mbY+0.04, 0.96, 3)
	olrgAddHandrailSpan(ob, mbX0, mbHD, mbX1, mbHD, mbY+0.04, 0.96, 2)
	olrgAddHandrailSpan(ob, mbX0, -mbHD, mbX1, -mbHD, mbY+0.04, 0.96, 2)
	// Underslung diagonal brackets supporting the monkey board.
	ob.rustIron.AddBeam([3]float64{mbX0, mbY - 0.95, -mbHD * 0.72}, [3]float64{mbX1 - 0.08, mbY - 0.06, -mbHD * 0.72}, 0.08, 0.08)
	ob.rustIron.AddBeam([3]float64{mbX0, mbY - 0.95, mbHD * 0.72}, [3]float64{mbX1 - 0.08, mbY - 0.06, mbHD * 0.72}, 0.08, 0.08)

	// Racked drill pipe stands leaning inside the derrick corner.
	rackCount := 3 + rng.IntN(2)
	for i := range rackCount {
		rz := -mbHD*0.55 + float64(i)*0.22
		ob.crudePipe.addPipe([3]float64{hw * 0.42, baseH + 0.05, rz}, [3]float64{mbX0 - 0.16, mbY + 0.85, rz}, 0.055, 8)
	}

	// Vertical safety yellow climbing ladder along the -X side up to the crown platform.
	ladBot := cornerAt(0, -1, 0)
	ladTop := cornerAt(1, -1, 0)
	ladBot[0] -= 0.14
	ladTop[0] -= 0.14
	ob.safetyYellow.AddBeam([3]float64{ladBot[0], ladBot[1], -0.22}, [3]float64{ladTop[0], ladTop[1], -0.22}, 0.04, 0.04)
	ob.safetyYellow.AddBeam([3]float64{ladBot[0], ladBot[1], 0.22}, [3]float64{ladTop[0], ladTop[1], 0.22}, 0.04, 0.04)
	rungs := max(10, int(h*2.0))
	for i := 1; i < rungs; i++ {
		rt := float64(i) / float64(rungs)
		rx := ladBot[0] + (ladTop[0]-ladBot[0])*rt
		ry := ladBot[1] + (ladTop[1]-ladBot[1])*rt
		ob.safetyYellow.addPipe([3]float64{rx, ry, -0.22}, [3]float64{rx, ry, 0.22}, 0.018, 6)
	}

	// Crown block platform, sheave cluster, travelling block, and central drill string.
	ob.deckGrating.AddBox(-topHW-0.24, topHW+0.24, crownY, crownY+0.12, -topHD-0.24, topHD+0.24)
	olrgAddHandrailSpan(ob, -topHW-0.22, topHD+0.22, topHW+0.22, topHD+0.22, crownY+0.12, 0.92, 3)
	olrgAddHandrailSpan(ob, -topHW-0.22, -topHD-0.22, topHW+0.22, -topHD-0.22, crownY+0.12, 0.92, 3)

	// Crown sheave housing + dual red aviation obstruction beacons.
	crownTopY := h * 0.98
	ob.safetyYellow.AddBox(-topHW*0.62, topHW*0.62, crownY+0.12, crownTopY, -topHD*0.52, topHD*0.52)
	ob.rustIron.AddCylinderX(crownY+0.55, 0, -topHW*0.68, topHW*0.68, 0.34, 0.34, 14)
	olrgAddBeacon(ob, -topHW*0.48, crownTopY, -topHD*0.38, 1.15)
	olrgAddBeacon(ob, topHW*0.48, crownTopY, topHD*0.38, 1.15)

	// Travelling block suspended at seeded mid-height + central kelly drill string.
	tbY := baseH + (crownY-baseH)*rng.RangeF(0.42, 0.56)
	ob.safetyYellow.AddBox(-0.34, 0.34, tbY-0.55, tbY+0.55, -0.26, 0.26)
	ob.valveRed.AddCylinderY(0, 0, tbY-0.92, tbY-0.55, 0.16, 0.22, 10)
	// Hoist cables from crown to travelling block.
	for _, cx := range []float64{-0.20, -0.07, 0.07, 0.20} {
		ob.rustIron.addPipe([3]float64{cx, tbY + 0.55, 0}, [3]float64{cx, crownY + 0.35, 0}, 0.018, 6)
	}
	// Central drill pipe string descending into the rotary table.
	ob.crudePipe.AddCylinderY(0, 0, baseH+0.15, tbY-0.90, 0.085, 0.085, 10)
}

// ============================================================================
// Preset 2: pipe-manifold
// High-pressure oilfield choke & kill manifold on a welded steel skid with
// parallel flanged crude headers, vertical riser branches, red gate valves,
// safety yellow crash rails, and pressure monitoring beacon.
// ============================================================================

func olrgBuildPipeManifold(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	skidH := 0.22

	// Welded H-beam steel skid base + galvanized grating deck.
	ob.structuralSteel.AddBox(-hw, hw, 0, skidH, -hd, -hd+0.18)
	ob.structuralSteel.AddBox(-hw, hw, 0, skidH, hd-0.18, hd)
	for i := range 4 {
		bx := -hw + 0.18 + (w-0.36)*float64(i)/3.0
		ob.structuralSteel.AddBox(bx-0.08, bx+0.08, 0, skidH, -hd+0.18, hd-0.18)
	}
	ob.deckGrating.AddBox(-hw+0.06, hw-0.06, skidH, skidH+0.05, -hd+0.06, hd-0.06)

	// Protective safety yellow crash frame at both ends.
	frameH := h * 0.72
	for _, sx := range []float64{-hw + 0.12, hw - 0.12} {
		ob.safetyYellow.addPipe([3]float64{sx, skidH + 0.05, -hd + 0.12}, [3]float64{sx, skidH + frameH, -hd + 0.12}, 0.045, 8)
		ob.safetyYellow.addPipe([3]float64{sx, skidH + 0.05, hd - 0.12}, [3]float64{sx, skidH + frameH, hd - 0.12}, 0.045, 8)
		ob.safetyYellow.addPipe([3]float64{sx, skidH + frameH, -hd + 0.12}, [3]float64{sx, skidH + frameH, hd - 0.12}, 0.045, 8)
	}
	ob.safetyYellow.addPipe([3]float64{-hw + 0.12, skidH + frameH, -hd + 0.12}, [3]float64{hw - 0.12, skidH + frameH, -hd + 0.12}, 0.04, 8)

	// Two parallel main crude-oil header pipes along X on saddle supports.
	pipeR := min(0.16, d*0.08)
	headerY := skidH + 0.52
	headerZs := []float64{-hd * 0.36, hd * 0.34}
	for _, hz := range headerZs {
		ob.crudePipe.AddCylinderX(headerY, hz, -hw+0.04, hw-0.04, pipeR, pipeR, 14)
		// End bolted flanges + intermediate flanges.
		for _, fx := range []float64{-hw + 0.12, -hw * 0.35, hw * 0.35, hw - 0.12} {
			ob.rustIron.AddCylinderX(headerY, hz, fx-0.05, fx+0.05, pipeR*1.42, pipeR*1.42, 12)
		}
		// Steel saddle cradles.
		for _, sx := range []float64{-hw * 0.62, 0, hw * 0.62} {
			ob.structuralSteel.AddBox(sx-0.09, sx+0.09, skidH+0.05, headerY-pipeR*0.6, hz-pipeR*1.1, hz+pipeR*1.1)
		}
	}

	// Cross-over riser loops with red pressurized gate valves.
	branches := 3 + rng.IntN(2)
	topPipeY := skidH + h*0.64
	for i := range branches {
		t := (float64(i) + 0.5) / float64(branches)
		bx := -hw*0.76 + (w*0.76)*t
		rBranch := pipeR * 0.68
		// Vertical risers from front and back headers up to crossover bridge.
		ob.crudePipe.AddCylinderY(bx, headerZs[0], headerY, topPipeY, rBranch, rBranch, 10)
		ob.crudePipe.AddCylinderY(bx, headerZs[1], headerY, topPipeY, rBranch, rBranch, 10)
		ob.crudePipe.AddCylinderZ(bx, topPipeY, headerZs[0], headerZs[1], rBranch, rBranch, 10)
		// Flanged elbow collars.
		ob.rustIron.AddCylinderY(bx, headerZs[0], headerY+pipeR, headerY+pipeR+0.07, rBranch*1.45, rBranch*1.45, 10)
		ob.rustIron.AddCylinderY(bx, headerZs[1], headerY+pipeR, headerY+pipeR+0.07, rBranch*1.45, rBranch*1.45, 10)
		// Red handwheel valve centered atop the crossover pipe.
		olrgAddHandwheelValve(ob, bx, topPipeY+rBranch*0.85, 0, 0.34, 0.24, rng.RangeF(0, math.Pi))
	}

	// Side pressure gauge stanchion + warning beacon.
	stX := hw - 0.26
	stZ := -hd + 0.24
	ob.structuralSteel.AddBox(stX-0.14, stX+0.14, skidH+0.05, skidH+h*0.74, stZ-0.12, stZ+0.12)
	ob.safetyYellow.AddBox(stX-0.16, stX+0.16, skidH+h*0.48, skidH+h*0.72, stZ+0.10, stZ+0.16)
	olrgAddBeacon(ob, stX, skidH+h*0.74, stZ, 0.95)
}

// ============================================================================
// Preset 3: mud-pump-skid
// Triplex drilling mud pump assembly on a heavy sled skid with electric drive
// motor, yellow belt shroud, three cylindrical pulsation dampeners, intake/
// discharge crude piping, red shutoff valves, and status beacon.
// ============================================================================

func olrgBuildMudPumpSkid(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	skidH := 0.24

	// Heavy oilfield sled runners along X with chamfered ends.
	for _, sz := range []float64{-hd + 0.16, hd - 0.16} {
		ob.structuralSteel.AddBox(-hw+0.12, hw-0.12, 0, skidH, sz-0.12, sz+0.12)
		ob.rustIron.AddBeam([3]float64{-hw + 0.12, 0.04, sz}, [3]float64{-hw, skidH, sz}, 0.22, 0.09)
		ob.rustIron.AddBeam([3]float64{hw - 0.12, 0.04, sz}, [3]float64{hw, skidH, sz}, 0.22, 0.09)
	}
	ob.deckGrating.AddBox(-hw+0.10, hw-0.10, skidH-0.06, skidH+0.04, -hd+0.12, hd-0.12)

	deckY := skidH + 0.04

	// Electric drive motor (-X half) with ribbed cooling casing.
	motX0 := -hw * 0.78
	motX1 := -hw * 0.08
	motR := min(hd*0.56, (h-deckY)*0.34)
	motCY := deckY + motR + 0.14
	ob.structuralSteel.AddBox(motX0+0.10, motX1-0.10, deckY, motCY-motR*0.55, -motR*0.8, motR*0.8)
	ob.structuralSteel.AddCylinderX(motCY, 0, motX0, motX1, motR, motR, 16)
	fins := 6 + rng.IntN(3)
	for i := range fins {
		fx := motX0 + 0.12 + (motX1-motX0-0.24)*float64(i)/float64(fins-1)
		ob.rustIron.AddCylinderX(motCY, 0, fx-0.025, fx+0.025, motR*1.08, motR*1.08, 16)
	}

	// Safety yellow V-belt guard shroud connecting motor to pump power end.
	ob.safetyYellow.AddBox(motX1-0.04, motX1+0.34, deckY+0.08, motCY+motR*0.95, -hd*0.58, hd*0.58)

	// Triplex mud pump power-end & cast-iron fluid-end block (+X half).
	pumpX0 := motX1 + 0.32
	pumpX1 := hw * 0.76
	pumpTopY := deckY + (h-deckY)*0.62
	ob.structuralSteel.AddBox(pumpX0, pumpX0+(pumpX1-pumpX0)*0.58, deckY, pumpTopY, -hd*0.62, hd*0.62)
	ob.rustIron.AddBox(pumpX0+(pumpX1-pumpX0)*0.56, pumpX1, deckY+0.06, pumpTopY*0.94, -hd*0.66, hd*0.66)

	// Three cylindrical triplex fluid chambers + central high-pressure pulsation dampener sphere.
	cylX := pumpX0 + (pumpX1-pumpX0)*0.78
	for i := range 3 {
		cz := -hd*0.42 + float64(i)*hd*0.42
		ob.crudePipe.AddCylinderY(cylX, cz, pumpTopY*0.88, pumpTopY+0.26, 0.15, 0.15, 12)
		ob.rustIron.AddCylinderY(cylX, cz, pumpTopY+0.24, pumpTopY+0.31, 0.19, 0.19, 12)
	}
	dampY := pumpTopY + 0.42
	ob.valveRed.AddCylinderY(pumpX0+(pumpX1-pumpX0)*0.36, 0, pumpTopY, dampY, 0.12, 0.12, 10)
	ob.valveRed.AddEllipsoid(pumpX0+(pumpX1-pumpX0)*0.36, dampY+0.24, 0, 0.28, 0.30, 0.28, 6, 12)

	// Intake & discharge crude-oil piping with red shutoff handwheel valve.
	ob.crudePipe.AddCylinderZ(pumpX1+0.12, deckY+0.42, -hd*0.68, hd*0.68, 0.11, 0.11, 12)
	olrgAddHandwheelValve(ob, pumpX1+0.12, deckY+0.50, hd*0.44, 0.30, 0.20, rng.RangeF(0, math.Pi))

	// Control junction box + warning beacon on the -X/-Z corner.
	ctrlX := -hw + 0.34
	ctrlZ := -hd + 0.30
	ob.structuralSteel.AddBox(ctrlX-0.18, ctrlX+0.18, deckY, deckY+h*0.58, ctrlZ-0.14, ctrlZ+0.14)
	ob.safetyYellow.AddBox(ctrlX-0.20, ctrlX+0.20, deckY+h*0.36, deckY+h*0.56, ctrlZ+0.12, ctrlZ+0.16)
	olrgAddBeacon(ob, ctrlX, deckY+h*0.58, ctrlZ, 0.90)
}

// ============================================================================
// Preset 4: offshore-crane
// Pedestal-mounted marine lattice boom crane with slewing ring, operator cab,
// A-frame gantry, angled 4-chord lattice boom, luffing cables, hook block,
// and roof-mounted aviation obstruction beacon.
// ============================================================================

func olrgBuildOffshoreCrane(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	pedZ := -d * 0.26
	pedR := min(w*0.26, 0.85)
	pedH := h * 0.28

	// Bolted pedestal base flange & cylindrical column.
	ob.rustIron.AddCylinderY(0, pedZ, 0, 0.18, pedR*1.38, pedR*1.34, 14)
	ob.structuralSteel.AddCylinderY(0, pedZ, 0.18, pedH, pedR, pedR*0.96, 16)
	ob.rustIron.AddRingY(0, pedZ, pedH-0.14, pedH+0.10, pedR*0.82, pedR*1.12, 16)

	// Rotating machinery house & operator cab.
	houseY0 := pedH + 0.10
	houseY1 := houseY0 + h*0.20
	houseHW := min(w*0.44, 1.45)
	houseZ0 := pedZ - d*0.18
	houseZ1 := pedZ + d*0.14
	ob.safetyYellow.AddBox(-houseHW, houseHW, houseY0, houseY1, houseZ0, houseZ1)
	// Rear counterweight block.
	ob.rustIron.AddBox(-houseHW*0.92, houseHW*0.92, houseY0+0.06, houseY1-0.08, houseZ0-0.55, houseZ0)
	// Side operator cab pod (+X side) with dark tinted viewport band.
	cabX0 := houseHW - 0.08
	cabX1 := houseHW + 0.72
	ob.structuralSteel.AddBox(cabX0, cabX1, houseY0+0.06, houseY1+0.12, pedZ-0.42, houseZ1+0.26)
	ob.crudePipe.AddBox(cabX0+0.06, cabX1+0.03, houseY0+0.55, houseY1-0.06, pedZ-0.10, houseZ1+0.28)
	// Roof warning beacon.
	olrgAddBeacon(ob, 0, houseY1, pedZ-0.24, 1.1)

	// Tall A-frame gantry mast rising behind the machinery house.
	gantryTopY := houseY1 + h*0.18
	gantryTopZ := houseZ0 + 0.28
	ob.structuralSteel.AddBeam([3]float64{-houseHW * 0.72, houseY1, houseZ0 + 0.18}, [3]float64{-houseHW * 0.45, gantryTopY, gantryTopZ}, 0.14, 0.14)
	ob.structuralSteel.AddBeam([3]float64{houseHW * 0.72, houseY1, houseZ0 + 0.18}, [3]float64{houseHW * 0.45, gantryTopY, gantryTopZ}, 0.14, 0.14)
	ob.structuralSteel.AddBeam([3]float64{-houseHW * 0.72, houseY1, houseZ1 - 0.18}, [3]float64{-houseHW * 0.45, gantryTopY, gantryTopZ}, 0.12, 0.12)
	ob.structuralSteel.AddBeam([3]float64{houseHW * 0.72, houseY1, houseZ1 - 0.18}, [3]float64{houseHW * 0.45, gantryTopY, gantryTopZ}, 0.12, 0.12)
	ob.safetyYellow.AddBeam([3]float64{-houseHW * 0.50, gantryTopY, gantryTopZ}, [3]float64{houseHW * 0.50, gantryTopY, gantryTopZ}, 0.16, 0.16)

	// Long 4-chord tapered lattice boom extending toward +Z and +Y.
	boomBase := [3]float64{0, houseY0 + 0.38, houseZ1 - 0.08}
	boomTip := [3]float64{0, h * rng.RangeF(0.88, 0.96), d * 0.48}
	boomHW0, boomHH0 := houseHW*0.42, 0.42
	boomHW1, boomHH1 := houseHW*0.20, 0.22

	boomAxis := olrgSub3(boomTip, boomBase)
	boomDir := olrgNormalize3(boomAxis)
	boomRight := [3]float64{1, 0, 0}
	boomUp := olrgNormalize3(olrgCross3(boomDir, boomRight))

	boomPt := func(t, sx, sy float64) [3]float64 {
		c := olrgAdd3(boomBase, olrgScale3(boomAxis, t))
		hwT := boomHW0*(1-t) + boomHW1*t
		hhT := boomHH0*(1-t) + boomHH1*t
		return olrgAdd3(c, olrgAdd3(olrgScale3(boomRight, sx*hwT), olrgScale3(boomUp, sy*hhT)))
	}

	bSigns := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, s := range bSigns {
		ob.safetyYellow.AddBeam(boomPt(0, s[0], s[1]), boomPt(1, s[0], s[1]), 0.095, 0.095)
	}
	bays := 7 + rng.IntN(2)
	for i := range bays {
		t0 := float64(i) / float64(bays)
		t1 := float64(i+1) / float64(bays)
		for f := range 4 {
			sA := bSigns[f]
			sB := bSigns[(f+1)%4]
			a0 := boomPt(t0, sA[0], sA[1])
			b0 := boomPt(t0, sB[0], sB[1])
			a1 := boomPt(t1, sA[0], sA[1])
			b1 := boomPt(t1, sB[0], sB[1])
			ob.structuralSteel.AddBeam(a1, b1, 0.055, 0.055)
			if (i+f)%2 == 0 {
				ob.structuralSteel.AddBeam(a0, b1, 0.05, 0.05)
			} else {
				ob.structuralSteel.AddBeam(b0, a1, 0.05, 0.05)
			}
		}
	}

	// Boom tip sheave head, luffing stay cables from gantry, hoist cable, and heavy hook block.
	ob.rustIron.AddCylinderX(boomTip[1], boomTip[2], -boomHW1*1.3, boomHW1*1.3, 0.24, 0.24, 12)
	ob.crudePipe.addPipe([3]float64{-houseHW * 0.42, gantryTopY, gantryTopZ}, boomPt(0.96, -1, 1), 0.025, 6)
	ob.crudePipe.addPipe([3]float64{houseHW * 0.42, gantryTopY, gantryTopZ}, boomPt(0.96, 1, 1), 0.025, 6)

	hookY := max(1.1, boomTip[1]-h*0.44)
	ob.crudePipe.addPipe([3]float64{0, boomTip[1] - 0.15, boomTip[2]}, [3]float64{0, hookY + 0.36, boomTip[2]}, 0.024, 6)
	ob.valveRed.AddBox(-0.18, 0.18, hookY, hookY+0.42, boomTip[2]-0.14, boomTip[2]+0.14)
	ob.safetyYellow.AddCylinderY(0, boomTip[2], hookY-0.22, hookY, 0.09, 0.12, 8)
}

// ============================================================================
// Preset 5: flare-stack
// Tall offshore gas flare stack with knock-out drum, tapered lattice tower,
// central flare riser pipe, upper service ring, wind-shield burner tip,
// warm emissive flare flame plume, and aviation warning beacons.
// ============================================================================

func olrgBuildFlareStack(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.34

	// Bolted base plinth with grating surround.
	ob.structuralSteel.AddBox(-hw, hw, 0, plinthH*0.65, -hd, hd)
	ob.deckGrating.AddBox(-hw+0.12, hw-0.12, plinthH*0.65, plinthH, -hd+0.12, hd-0.12)

	// Horizontal knock-out drum vessel on the +Z side of the base with crude feed pipe & red valve.
	drumR := min(0.42, d*0.14)
	drumY := plinthH + drumR + 0.16
	drumZ := hd * 0.56
	ob.structuralSteel.AddCylinderX(drumY, drumZ, -hw*0.58, hw*0.58, drumR, drumR, 14)
	ob.rustIron.AddEllipsoid(-hw*0.58, drumY, drumZ, drumR*0.45, drumR, drumR, 5, 12)
	ob.rustIron.AddEllipsoid(hw*0.58, drumY, drumZ, drumR*0.45, drumR, drumR, 5, 12)
	ob.structuralSteel.AddBox(-hw*0.36, -hw*0.24, plinthH, drumY-drumR*0.6, drumZ-drumR*0.8, drumZ+drumR*0.8)
	ob.structuralSteel.AddBox(hw*0.24, hw*0.36, plinthH, drumY-drumR*0.6, drumZ-drumR*0.8, drumZ+drumR*0.8)
	ob.crudePipe.addPipe([3]float64{0, drumY + drumR*0.5, drumZ}, [3]float64{0, drumY + drumR*0.5, 0}, 0.13, 10)
	olrgAddHandwheelValve(ob, 0, drumY+drumR*0.62, drumZ*0.52, 0.28, 0.18, rng.RangeF(0, math.Pi))

	// Central vertical flare gas riser pipe rising to 84% of total height.
	burnerY := h * 0.84
	pipeR := min(0.22, min(w, d)*0.075)
	ob.crudePipe.AddCylinderY(0, 0, plinthH, burnerY, pipeR, pipeR*0.82, 14)
	for i := 1; i <= 4; i++ {
		fy := plinthH + (burnerY-plinthH)*float64(i)/5.0
		ob.rustIron.AddCylinderY(0, 0, fy-0.04, fy+0.04, pipeR*1.32, pipeR*1.32, 12)
	}

	// Tapered 4-leg lattice support frame surrounding the riser pipe.
	baseSpan := min(hw, hd) * 0.56
	topSpan := pipeR * 2.4
	legT := max(0.085, min(w, d)*0.026)

	flareCorner := func(t, sx, sz float64) [3]float64 {
		sp := baseSpan*(1-t) + topSpan*t
		y := plinthH + (burnerY-0.6-plinthH)*t
		return [3]float64{sx * sp, y, sz * sp}
	}
	signs := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, s := range signs {
		ob.structuralSteel.AddBeam(flareCorner(0, s[0], s[1]), flareCorner(1, s[0], s[1]), legT, legT)
	}
	tiers := 6 + rng.IntN(2)
	for tier := range tiers {
		t0 := float64(tier) / float64(tiers)
		t1 := float64(tier+1) / float64(tiers)
		for f := range 4 {
			sA := signs[f]
			sB := signs[(f+1)%4]
			a0 := flareCorner(t0, sA[0], sA[1])
			b0 := flareCorner(t0, sB[0], sB[1])
			a1 := flareCorner(t1, sA[0], sA[1])
			b1 := flareCorner(t1, sB[0], sB[1])
			ob.structuralSteel.AddBeam(a1, b1, legT*0.58, legT*0.58)
			ob.structuralSteel.AddBeam(a0, b1, legT*0.50, legT*0.50)
			ob.structuralSteel.AddBeam(b0, a1, legT*0.50, legT*0.50)
		}
	}

	// Upper maintenance service ring platform + dual aviation beacons.
	platY := burnerY - 0.85
	platR := topSpan * 1.48
	ob.deckGrating.AddRingY(0, 0, platY-0.06, platY+0.04, pipeR*1.05, platR, 14)
	ob.safetyYellow.AddRingY(0, 0, platY+0.78, platY+0.84, platR-0.05, platR, 14)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		px, pz := platR*0.96*math.Cos(ang), platR*0.96*math.Sin(ang)
		ob.safetyYellow.addPipe([3]float64{px, platY + 0.04, pz}, [3]float64{px, platY + 0.82, pz}, 0.024, 6)
	}
	olrgAddBeacon(ob, -platR*0.86, platY+0.84, 0, 1.05)
	olrgAddBeacon(ob, platR*0.86, platY+0.84, 0, 1.05)

	// Flared wind-shield burner tip + bright warm emissive flare flame plume.
	ob.rustIron.AddCylinderY(0, 0, burnerY-0.18, burnerY+0.36, pipeR*0.88, pipeR*1.52, 14)
	flameH := h - (burnerY + 0.22)
	windTiltX := rng.RangeF(0.14, 0.34)
	ob.flareFlame.AddEllipsoid(windTiltX*0.25, burnerY+0.26+flameH*0.30, 0, pipeR*1.45, flameH*0.38, pipeR*1.35, 6, 12)
	ob.flareFlame.AddEllipsoid(windTiltX*0.72, burnerY+0.26+flameH*0.66, 0.05, pipeR*0.96, flameH*0.32, pipeR*0.90, 5, 10)
	ob.flareFlame.AddEllipsoid(windTiltX*1.15, burnerY+0.26+flameH*0.90, 0.08, pipeR*0.48, flameH*0.18, pipeR*0.46, 4, 8)
}

// ============================================================================
// Preset 6: lifeboat-davit
// Totally enclosed marine-orange offshore free-fall / gravity lifeboat slung
// between twin inclined steel A-frame davit arms with winch drums, wire falls,
// embarkation grating platform, and emergency muster beacon.
// ============================================================================

func olrgBuildLifeboatDavit(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.24

	// Galvanized embarkation deck baseplate with safety yellow edge curb.
	ob.structuralSteel.AddBox(-hw, hw, 0, deckH*0.65, -hd, hd)
	ob.deckGrating.AddBox(-hw+0.10, hw-0.10, deckH*0.65, deckH, -hd+0.10, hd-0.10)
	ob.safetyYellow.AddBox(-hw, -hw+0.12, deckH, deckH+0.08, -hd, hd)

	// Twin inclined steel A-frame davit arms at front (+Z) and rear (-Z).
	davitZs := []float64{-hd * 0.68, hd * 0.68}
	armTopX := hw * 0.38
	armTopY := h * 0.94
	armBaseX0 := -hw * 0.72
	armBaseX1 := hw * 0.16

	for _, dz := range davitZs {
		ob.structuralSteel.AddBeam([3]float64{armBaseX0, deckH, dz}, [3]float64{armTopX, armTopY, dz}, 0.20, 0.22)
		ob.structuralSteel.AddBeam([3]float64{armBaseX1, deckH, dz}, [3]float64{armTopX, armTopY, dz}, 0.18, 0.20)
		// Mid horizontal tie beam on each A-frame.
		midY := deckH + (armTopY-deckH)*0.45
		ob.safetyYellow.AddBeam([3]float64{armBaseX0 + 0.45, midY, dz}, [3]float64{armBaseX1 + 0.10, midY, dz}, 0.12, 0.12)
		// Overhead wire fall sheave & vertical hoist cable.
		ob.rustIron.AddCylinderZ(armTopX, armTopY-0.12, dz-0.14, dz+0.14, 0.16, 0.16, 10)
		ob.crudePipe.addPipe([3]float64{armTopX, armTopY - 0.18, dz}, [3]float64{armTopX, h * 0.56, dz}, 0.022, 6)
	}
	// Longitudinal overhead tie beam connecting the two davit heads + winch housing on -X deck.
	ob.structuralSteel.AddBeam([3]float64{armTopX, armTopY, davitZs[0]}, [3]float64{armTopX, armTopY, davitZs[1]}, 0.16, 0.18)
	ob.rustIron.AddCylinderZ(-hw*0.58, deckH+0.42, -0.58, 0.58, 0.28, 0.28, 12)
	ob.structuralSteel.AddBox(-hw*0.76, -hw*0.40, deckH, deckH+0.46, -0.74, -0.58)
	ob.structuralSteel.AddBox(-hw*0.76, -hw*0.40, deckH, deckH+0.46, 0.58, 0.74)

	// Embarkation handrail & emergency muster beacon on the -X boarding side.
	olrgAddHandrailSpan(ob, -hw+0.14, -hd*0.52, -hw+0.14, hd*0.52, deckH, 1.02, 4)
	olrgAddBeacon(ob, -hw+0.16, deckH+1.06, -hd*0.52, 1.05)

	// Totally enclosed marine-orange lifeboat hull slung in the davits.
	boatX := armTopX - 0.04
	boatY := h*0.42 + rng.RangeF(-0.08, 0.08)
	boatRX := min(w*0.30, 0.88)
	boatRY := min(h*0.18, 0.72)
	boatRZ := hd * 0.86

	ob.marineOrange.AddEllipsoid(boatX, boatY, 0, boatRX, boatRY, boatRZ, 7, 14)
	// Raised enclosed helmsman canopy dome + dark viewport strip.
	ob.marineOrange.AddEllipsoid(boatX, boatY+boatRY*0.62, boatRZ*0.18, boatRX*0.66, boatRY*0.46, boatRZ*0.42, 5, 12)
	ob.crudePipe.AddBox(boatX-boatRX*0.58, boatX+boatRX*0.58, boatY+boatRY*0.58, boatY+boatRY*0.86, boatRZ*0.36, boatRZ*0.58)
	// Black rubber fender strake around the hull waist.
	ob.crudePipe.AddEllipsoid(boatX, boatY-0.02, 0, boatRX*1.04, 0.09, boatRZ*1.01, 3, 14)
	// Safety yellow keel skeg & lifting hooks at bow/stern.
	ob.safetyYellow.AddBox(boatX-0.08, boatX+0.08, boatY-boatRY-0.12, boatY-boatRY*0.6, -boatRZ*0.58, boatRZ*0.58)
	ob.valveRed.AddBox(boatX-0.08, boatX+0.08, boatY+boatRY*0.5, h*0.58, davitZs[0]-0.08, davitZs[0]+0.08)
	ob.valveRed.AddBox(boatX-0.08, boatX+0.08, boatY+boatRY*0.5, h*0.58, davitZs[1]-0.08, davitZs[1]+0.08)
}

// ============================================================================
// Preset 7: steel-catwalk
// Elevated industrial offshore steel grating catwalk on braced trestle legs
// with safety yellow handrails, toeboards, underslung crude-oil utility pipes,
// cable tray, red inline valve, and end warning beacon.
// ============================================================================

func olrgBuildSteelCatwalk(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	railH := min(1.06, h*0.42)
	deckY := max(0.65, h-railH-0.12)

	// Two braced steel trestle support bents near the ends of the span.
	legXs := []float64{-hw * 0.76, hw * 0.76}
	legZ := hd - 0.14
	for _, lx := range legXs {
		ob.structuralSteel.AddBeam([3]float64{lx, 0, -legZ}, [3]float64{lx, deckY, -legZ}, 0.14, 0.14)
		ob.structuralSteel.AddBeam([3]float64{lx, 0, legZ}, [3]float64{lx, deckY, legZ}, 0.14, 0.14)
		// Bolted baseplates.
		ob.rustIron.AddBox(lx-0.16, lx+0.16, 0, 0.08, -legZ-0.16, -legZ+0.16)
		ob.rustIron.AddBox(lx-0.16, lx+0.16, 0, 0.08, legZ-0.16, legZ+0.16)
		// Cross-bracing on each trestle bent.
		ob.structuralSteel.AddBeam([3]float64{lx, 0.16, -legZ}, [3]float64{lx, deckY - 0.16, legZ}, 0.07, 0.07)
		ob.structuralSteel.AddBeam([3]float64{lx, 0.16, legZ}, [3]float64{lx, deckY - 0.16, -legZ}, 0.07, 0.07)
		// Diagonal knee braces along X supporting the deck stringers.
		kx := lx * 0.62
		ob.structuralSteel.AddBeam([3]float64{lx, deckY * 0.45, -legZ}, [3]float64{kx, deckY - 0.08, -legZ}, 0.08, 0.08)
		ob.structuralSteel.AddBeam([3]float64{lx, deckY * 0.45, legZ}, [3]float64{kx, deckY - 0.08, legZ}, 0.08, 0.08)
	}

	// Longitudinal steel stringer beams & galvanized grating walkway deck.
	ob.structuralSteel.AddBox(-hw, hw, deckY-0.18, deckY, -hd, -hd+0.12)
	ob.structuralSteel.AddBox(-hw, hw, deckY-0.18, deckY, hd-0.12, hd)
	ob.deckGrating.AddBox(-hw, hw, deckY-0.06, deckY+0.02, -hd+0.10, hd-0.10)
	// Transverse deck ribbing bars for industrial grating readability.
	ribs := max(6, int(w*1.6))
	for i := range ribs {
		rx := -hw + 0.18 + (w-0.36)*float64(i)/float64(ribs-1)
		ob.rustIron.AddBox(rx-0.025, rx+0.025, deckY-0.16, deckY-0.05, -hd+0.12, hd-0.12)
	}

	// Safety yellow handrails on both sides of the catwalk.
	posts := max(4, int(w*0.85)+1)
	olrgAddHandrailSpan(ob, -hw+0.08, -hd+0.06, hw-0.08, -hd+0.06, deckY+0.02, railH, posts)
	olrgAddHandrailSpan(ob, -hw+0.08, hd-0.06, hw-0.08, hd-0.06, deckY+0.02, railH, posts)

	// Underslung twin crude-oil utility pipes + inline red handwheel valve.
	pipeY := deckY - 0.36
	for _, pz := range []float64{-hd * 0.38, hd * 0.22} {
		ob.crudePipe.AddCylinderX(pipeY, pz, -hw, hw, 0.085, 0.085, 10)
		for _, hx := range []float64{-hw * 0.55, 0, hw * 0.55} {
			ob.rustIron.AddBox(hx-0.04, hx+0.04, pipeY-0.10, deckY-0.06, pz-0.11, pz+0.11)
		}
	}
	valveX := rng.RangeF(-hw*0.25, hw*0.25)
	olrgAddHandwheelValve(ob, valveX, pipeY+0.06, hd*0.22, 0.24, 0.16, rng.RangeF(0, math.Pi))

	// End stanchion warning beacon.
	olrgAddBeacon(ob, hw-0.10, deckY+0.02+railH, hd-0.06, 0.90)
}

// ============================================================================
// Preset 8: oilrig-deck
// Complete composed offshore drilling platform deck bay: braced jacket legs,
// main galvanized grating deck, derrick tower, pipe manifold, mud pump skid,
// elevated steel catwalk, lifeboat davit station, auxiliary vent flare, and
// perimeter safety rails & warning beacons.
// ============================================================================

func olrgBuildOilrigDeck(ob *olrgBuilders, w, d, h float64, rng *olrgRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := min(2.4, h*0.19)

	// 1. Heavy tubular offshore jacket legs at the 4 corners with K-bracing beneath the deck.
	legR := min(w, d) * 0.052
	legX := hw * 0.84
	legZ := hd * 0.82
	legCoords := [4][2]float64{{-legX, -legZ}, {legX, -legZ}, {legX, legZ}, {-legX, legZ}}
	for _, c := range legCoords {
		ob.structuralSteel.AddCylinderY(c[0], c[1], 0, deckY, legR*1.08, legR, 14)
		ob.rustIron.AddCylinderY(c[0], c[1], 0, 0.38, legR*1.26, legR*1.22, 14)
	}
	// Submerged/splash-zone diagonal cross-braces between jacket legs.
	for i := range 4 {
		a := legCoords[i]
		b := legCoords[(i+1)%4]
		ob.structuralSteel.addPipe([3]float64{a[0], 0.32, a[1]}, [3]float64{b[0], deckY - 0.32, b[1]}, legR*0.36, 8)
		ob.structuralSteel.addPipe([3]float64{b[0], 0.32, b[1]}, [3]float64{a[0], deckY - 0.32, a[1]}, legR*0.36, 8)
	}

	// 2. Main structural steel girder frame & galvanized grating platform deck.
	ob.structuralSteel.AddBox(-hw, hw, deckY-0.46, deckY-0.06, -hd, hd)
	ob.deckGrating.AddBox(-hw+0.16, hw-0.16, deckY-0.06, deckY, -hd+0.16, hd-0.16)
	// Safety yellow perimeter hazard curb & handrails along deck edges.
	ob.safetyYellow.AddBox(-hw-0.04, hw+0.04, deckY-0.12, deckY+0.06, hd-0.12, hd+0.04)
	ob.safetyYellow.AddBox(-hw-0.04, hw+0.04, deckY-0.12, deckY+0.06, -hd-0.04, -hd+0.12)
	olrgAddHandrailSpan(ob, -hw+0.18, hd-0.12, hw*0.18, hd-0.12, deckY, 1.05, 5)
	olrgAddHandrailSpan(ob, -hw+0.18, -hd+0.12, hw-0.18, -hd+0.12, deckY, 1.05, 6)
	olrgAddHandrailSpan(ob, -hw+0.12, -hd+0.18, -hw+0.12, hd-0.18, deckY, 1.05, 5)

	place := func(ox, oy, oz float64, build func(sub *olrgBuilders)) {
		var sub olrgBuilders
		build(&sub)
		olrgMergeSub(ob, &sub, ox, oy, oz)
	}

	// 3. Central-rear drilling derrick tower rising above the main deck.
	derrickH := max(6.2, h-deckY)
	place(-hw*0.04, deckY, -hd*0.24, func(sub *olrgBuilders) {
		olrgBuildDerrickTower(sub, min(4.4, w*0.34), min(4.2, d*0.40), derrickH, rng)
	})

	// 4. Port-side (-X) high-pressure pipe manifold bay.
	place(-hw*0.58, deckY, hd*0.18, func(sub *olrgBuilders) {
		olrgBuildPipeManifold(sub, min(3.6, w*0.29), min(2.0, d*0.22), 2.1, rng)
	})

	// 5. Starboard-side (+X) triplex mud pump skid.
	place(hw*0.56, deckY, -hd*0.08, func(sub *olrgBuilders) {
		olrgBuildMudPumpSkid(sub, min(3.4, w*0.28), min(1.9, d*0.21), 2.0, rng)
	})

	// 6. Front-right (+X, +Z) lifeboat davit muster station.
	place(hw*0.62, deckY, hd*0.52, func(sub *olrgBuilders) {
		olrgBuildLifeboatDavit(sub, min(2.6, w*0.22), min(3.6, d*0.36), 3.4, rng)
	})

	// 7. Rear-right (+X, -Z) auxiliary flare vent stack with live emissive flame.
	place(hw*0.72, deckY, -hd*0.68, func(sub *olrgBuilders) {
		olrgBuildFlareStack(sub, min(2.0, w*0.16), min(2.0, d*0.19), min(6.4, derrickH*0.66), rng)
	})

	// 8. Corner warning beacons on the front-left and rear-left deck stanchions.
	olrgAddBeacon(ob, -hw+0.20, deckY+1.08, hd-0.16, 1.15)
	olrgAddBeacon(ob, -hw+0.20, deckY+1.08, -hd+0.16, 1.15)
}
