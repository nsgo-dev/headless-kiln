package scenedistillery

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

// Supported procedural craft distillery prop presets for BuildDistillery.
const (
	DistilleryTypeCopperStill    = "copper-still"
	DistilleryTypeMashTun        = "mash-tun"
	DistilleryTypeBarrelRick     = "barrel-rick"
	DistilleryTypeWormCondenser  = "worm-condenser"
	DistilleryTypeSpiritSafe     = "spirit-safe"
	DistilleryTypeBottlingLine   = "bottling-line"
	DistilleryTypeTastingBar     = "tasting-bar"
	DistilleryTypeStillhouseHall = "stillhouse-hall"
)

// Supported regional material styles for BuildDistillery.
const (
	DistilleryStyleHighlandCopper  = "highland-copper"
	DistilleryStyleKentuckyBourbon = "kentucky-bourbon"
	DistilleryStyleVictorianGin    = "victorian-gin"
	DistilleryStyleBackwoodsTin    = "backwoods-tin"
)

// Default parameters for procedural distillery prop generation.
const (
	DefaultDistilleryType  = DistilleryTypeCopperStill
	DefaultDistilleryStyle = DistilleryStyleHighlandCopper
	DefaultDistillerySeed  = int64(1)
)

// DistilleryTypes returns all 8 supported distillery prop preset names in canonical order.
func DistilleryTypes() []string {
	return []string{
		DistilleryTypeCopperStill,
		DistilleryTypeMashTun,
		DistilleryTypeBarrelRick,
		DistilleryTypeWormCondenser,
		DistilleryTypeSpiritSafe,
		DistilleryTypeBottlingLine,
		DistilleryTypeTastingBar,
		DistilleryTypeStillhouseHall,
	}
}

// DistilleryStyles returns all 4 supported distillery material style names in canonical order.
func DistilleryStyles() []string {
	return []string{
		DistilleryStyleHighlandCopper,
		DistilleryStyleKentuckyBourbon,
		DistilleryStyleVictorianGin,
		DistilleryStyleBackwoodsTin,
	}
}

// DistilleryOptions configures procedural craft whisky and moonshine distillery prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// world-scale UVs, tangents, and multi-material PBR slots.
type DistilleryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DistilleryReport summarizes a generated procedural distillery prop asset.
type DistilleryReport struct {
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

type dstrMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type dstrPalette struct {
	burnishedCopper dstrMatDef
	patinatedBrass  dstrMatDef
	charredOak      dstrMatDef
	forgedIron      dstrMatDef
	agedFirebrick   dstrMatDef
	spiritGlass     dstrMatDef
	amberGlass      dstrMatDef
	castGrate       dstrMatDef
	emberLamp       dstrMatDef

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

type dstrResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   dstrPalette
}

func dstrDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case DistilleryTypeCopperStill:
		return 2.6, 2.4, 4.4, true
	case DistilleryTypeMashTun:
		return 2.8, 2.6, 2.5, true
	case DistilleryTypeBarrelRick:
		return 3.4, 1.8, 2.9, true
	case DistilleryTypeWormCondenser:
		return 2.2, 2.2, 3.2, true
	case DistilleryTypeSpiritSafe:
		return 1.8, 1.1, 2.1, true
	case DistilleryTypeBottlingLine:
		return 4.4, 1.5, 1.9, true
	case DistilleryTypeTastingBar:
		return 3.2, 1.6, 2.3, true
	case DistilleryTypeStillhouseHall:
		return 12.0, 9.6, 6.8, true
	default:
		return 0, 0, 0, false
	}
}

func dstrHexColor(hex string, alpha float32) math3d.Vec4 {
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

func dstrResolvePalette(style string) (dstrPalette, bool) {
	switch style {
	case DistilleryStyleHighlandCopper:
		return dstrPalette{
			burnishedCopper: dstrMatDef{color: dstrHexColor("#c97340", 1), roughness: 0.28, metallic: 0.92},
			patinatedBrass:  dstrMatDef{color: dstrHexColor("#b89242", 1), roughness: 0.34, metallic: 0.88},
			charredOak:      dstrMatDef{color: dstrHexColor("#5e3f28", 1), roughness: 0.82, metallic: 0.0},
			forgedIron:      dstrMatDef{color: dstrHexColor("#2c3035", 1), roughness: 0.44, metallic: 0.88},
			agedFirebrick:   dstrMatDef{color: dstrHexColor("#8e4232", 1), roughness: 0.90, metallic: 0.0},
			spiritGlass:     dstrMatDef{color: dstrHexColor("#d8ece8", 0.36), roughness: 0.08, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			amberGlass:      dstrMatDef{color: dstrHexColor("#b55c14", 0.72), roughness: 0.12, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			castGrate:       dstrMatDef{color: dstrHexColor("#1e2024", 1), roughness: 0.62, metallic: 0.76},
			emberLamp:       dstrMatDef{color: dstrHexColor("#ffae44", 1), roughness: 0.24, metallic: 0.0, emissive: math3d.Vec3{X: 2.60, Y: 1.42, Z: 0.44}},
			skyZenith:       "#384d66",
			skyHorizon:      "#c8baa4",
			skyGround:       "#3a332a",
			ambientHex:      "#cabda9",
			keyHex:          "#ffdfb4",
			rimHex:          "#8fb4d4",
			pointHex:        "#ff9e42",
			fogHex:          "#b8aa95",
			ambInt:          0.38,
			iblInt:          0.54,
			keyInt:          2.25,
			rimInt:          0.74,
			pointInt:        2.55,
			exposure:        1.05,
			fogDensity:      0.009,
		}, true
	case DistilleryStyleKentuckyBourbon:
		return dstrPalette{
			burnishedCopper: dstrMatDef{color: dstrHexColor("#b45b30", 1), roughness: 0.32, metallic: 0.90},
			patinatedBrass:  dstrMatDef{color: dstrHexColor("#a88339", 1), roughness: 0.36, metallic: 0.86},
			charredOak:      dstrMatDef{color: dstrHexColor("#442918", 1), roughness: 0.85, metallic: 0.0},
			forgedIron:      dstrMatDef{color: dstrHexColor("#25272b", 1), roughness: 0.46, metallic: 0.86},
			agedFirebrick:   dstrMatDef{color: dstrHexColor("#7d3528", 1), roughness: 0.91, metallic: 0.0},
			spiritGlass:     dstrMatDef{color: dstrHexColor("#e4e9df", 0.38), roughness: 0.09, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			amberGlass:      dstrMatDef{color: dstrHexColor("#9e430c", 0.76), roughness: 0.13, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			castGrate:       dstrMatDef{color: dstrHexColor("#191a1e", 1), roughness: 0.64, metallic: 0.74},
			emberLamp:       dstrMatDef{color: dstrHexColor("#ff9d36", 1), roughness: 0.25, metallic: 0.0, emissive: math3d.Vec3{X: 2.75, Y: 1.32, Z: 0.38}},
			skyZenith:       "#465d78",
			skyHorizon:      "#d9c09d",
			skyGround:       "#453626",
			ambientHex:      "#d1bfa3",
			keyHex:          "#ffd49b",
			rimHex:          "#9cb6cc",
			pointHex:        "#ff8e32",
			fogHex:          "#c7b398",
			ambInt:          0.36,
			iblInt:          0.52,
			keyInt:          2.35,
			rimInt:          0.70,
			pointInt:        2.65,
			exposure:        1.04,
			fogDensity:      0.008,
		}, true
	case DistilleryStyleVictorianGin:
		return dstrPalette{
			burnishedCopper: dstrMatDef{color: dstrHexColor("#de8958", 1), roughness: 0.22, metallic: 0.95},
			patinatedBrass:  dstrMatDef{color: dstrHexColor("#d1ae54", 1), roughness: 0.26, metallic: 0.92},
			charredOak:      dstrMatDef{color: dstrHexColor("#6d462e", 1), roughness: 0.76, metallic: 0.0},
			forgedIron:      dstrMatDef{color: dstrHexColor("#223230", 1), roughness: 0.40, metallic: 0.84},
			agedFirebrick:   dstrMatDef{color: dstrHexColor("#9a5644", 1), roughness: 0.87, metallic: 0.0},
			spiritGlass:     dstrMatDef{color: dstrHexColor("#ccefe9", 0.34), roughness: 0.06, metallic: 0.05, alphaMode: render3d.AlphaBlend, doubleSided: true},
			amberGlass:      dstrMatDef{color: dstrHexColor("#2d7a64", 0.68), roughness: 0.10, metallic: 0.05, alphaMode: render3d.AlphaBlend, doubleSided: true},
			castGrate:       dstrMatDef{color: dstrHexColor("#1b2524", 1), roughness: 0.56, metallic: 0.80},
			emberLamp:       dstrMatDef{color: dstrHexColor("#ffcf6e", 1), roughness: 0.20, metallic: 0.0, emissive: math3d.Vec3{X: 2.50, Y: 1.72, Z: 0.64}},
			skyZenith:       "#344b5e",
			skyHorizon:      "#c9d3cf",
			skyGround:       "#36403c",
			ambientHex:      "#cad4d0",
			keyHex:          "#ffebd0",
			rimHex:          "#8ec2c4",
			pointHex:        "#ffc15e",
			fogHex:          "#b8c4c0",
			ambInt:          0.42,
			iblInt:          0.60,
			keyInt:          2.30,
			rimInt:          0.80,
			pointInt:        2.40,
			exposure:        1.06,
			fogDensity:      0.007,
		}, true
	case DistilleryStyleBackwoodsTin:
		return dstrPalette{
			burnishedCopper: dstrMatDef{color: dstrHexColor("#9ea3a6", 1), roughness: 0.38, metallic: 0.86},
			patinatedBrass:  dstrMatDef{color: dstrHexColor("#947c48", 1), roughness: 0.44, metallic: 0.82},
			charredOak:      dstrMatDef{color: dstrHexColor("#735a40", 1), roughness: 0.88, metallic: 0.0},
			forgedIron:      dstrMatDef{color: dstrHexColor("#3c3530", 1), roughness: 0.54, metallic: 0.80},
			agedFirebrick:   dstrMatDef{color: dstrHexColor("#6c665d", 1), roughness: 0.93, metallic: 0.0},
			spiritGlass:     dstrMatDef{color: dstrHexColor("#dce6de", 0.40), roughness: 0.12, metallic: 0.03, alphaMode: render3d.AlphaBlend, doubleSided: true},
			amberGlass:      dstrMatDef{color: dstrHexColor("#c49a48", 0.66), roughness: 0.15, metallic: 0.03, alphaMode: render3d.AlphaBlend, doubleSided: true},
			castGrate:       dstrMatDef{color: dstrHexColor("#262422", 1), roughness: 0.68, metallic: 0.72},
			emberLamp:       dstrMatDef{color: dstrHexColor("#ff9634", 1), roughness: 0.28, metallic: 0.0, emissive: math3d.Vec3{X: 2.65, Y: 1.28, Z: 0.34}},
			skyZenith:       "#2e4552",
			skyHorizon:      "#a8b5a6",
			skyGround:       "#36402e",
			ambientHex:      "#b2bda8",
			keyHex:          "#f7ddb2",
			rimHex:          "#82a6a8",
			pointHex:        "#ff9438",
			fogHex:          "#9ca998",
			ambInt:          0.37,
			iblInt:          0.48,
			keyInt:          2.10,
			rimInt:          0.68,
			pointInt:        2.70,
			exposure:        1.03,
			fogDensity:      0.011,
		}, true
	default:
		return dstrPalette{}, false
	}
}

func dstrIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func dstrResolveOptions(opts DistilleryOptions) (dstrResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultDistilleryType
	}
	defW, defD, defH, ok := dstrDefaultDims(assetType)
	if !ok {
		return dstrResolvedOpts{}, fmt.Errorf("scene: unsupported distillery type %q (want one of: %s)", opts.Type, strings.Join(DistilleryTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultDistilleryStyle
	}
	pal, ok := dstrResolvePalette(style)
	if !ok {
		return dstrResolvedOpts{}, fmt.Errorf("scene: unsupported distillery style %q (want one of: %s)", opts.Style, strings.Join(DistilleryStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defW
	} else if !dstrIsPositiveFinite(w) {
		return dstrResolvedOpts{}, fmt.Errorf("scene: distillery width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !dstrIsPositiveFinite(d) {
		return dstrResolvedOpts{}, fmt.Errorf("scene: distillery depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !dstrIsPositiveFinite(h) {
		return dstrResolvedOpts{}, fmt.Errorf("scene: distillery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultDistillerySeed
	}

	return dstrResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// dstrRNG is a deterministic xorshift64* PRNG for distillery prop variations.
type dstrRNG struct {
	state uint64
}

func dstrNewRNG(seed int64) *dstrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &dstrRNG{state: s}
}

func (r *dstrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *dstrRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *dstrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// dstrMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type dstrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func dstrNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func dstrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dstrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dstrAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func dstrScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func dstrDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func dstrTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *dstrMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *dstrMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := dstrNormalize3(n)
	i0 := b.AddVertex(p0, nn, dstrTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, dstrTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, dstrTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *dstrMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := dstrNormalize3(n)
	i0 := b.AddVertex(p0, nn, dstrTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, dstrTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, dstrTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, dstrTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *dstrMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

// addBeam emits a rectangular beam along segment a->c with cross-section thickness w x h.
func (b *dstrMeshBuilder) AddBeam(a, c [3]float64, w, h float64) {
	axis := dstrSub3(c, a)
	length := math.Sqrt(dstrDot3(axis, axis))
	if length < 1e-6 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := dstrScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := dstrNormalize3(dstrCross3(dir, ref))
	up := dstrNormalize3(dstrCross3(right, dir))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, rx, uy float64) [3]float64 {
		return dstrAdd3(base, dstrAdd3(dstrScale3(right, rx), dstrScale3(up, uy)))
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	c0 := pt(c, -hw, -hh)
	c1 := pt(c, hw, -hh)
	c2 := pt(c, hw, hh)
	c3 := pt(c, -hw, hh)

	negDir := dstrScale3(dir, -1)
	negRight := dstrScale3(right, -1)
	negUp := dstrScale3(up, -1)

	b.AddQuad(a0, a3, a2, a1, negDir)
	b.AddQuad(c0, c1, c2, c3, dir)
	b.AddQuad(a0, a1, c1, c0, negUp)
	b.AddQuad(a1, a2, c2, c1, right)
	b.AddQuad(a2, a3, c3, c2, up)
	b.AddQuad(a3, a0, c0, c3, negRight)
}

// addCylinderY emits a closed vertical frustum/cylinder centered at (cx, cz) from y0 (r0) to y1 (r1).
func (b *dstrMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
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

		nSide := dstrNormalize3([3]float64{nr * cm, ny, nr * sm})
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
func (b *dstrMeshBuilder) AddCylinderX(cy, cz, x0, x1, r0, r1 float64, segs int) {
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

		nSide := dstrNormalize3([3]float64{nx, nr * cm, nr * sm})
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
func (b *dstrMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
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

		nSide := dstrNormalize3([3]float64{nr * cm, nr * sm, nz})
		b.AddQuad(p10, p00, p01, p11, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z1}, p11, p01, [3]float64{0, 0, 1})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z0}, p00, p10, [3]float64{0, 0, -1})
		}
	}
}

// addRingY emits a closed hollow cylindrical ring around Y from y0 to y1 with radii rIn..rOut.
func (b *dstrMeshBuilder) AddRingY(cx, cz, y0, y1, rIn, rOut float64, segs int) {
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

// addRingZ emits a closed hollow cylindrical ring around Z from z0 to z1 with radii rIn..rOut.
func (b *dstrMeshBuilder) AddRingZ(cx, cy, z0, z1, rIn, rOut float64, segs int) {
	if z1 <= z0+1e-7 || rOut <= rIn+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		o00 := [3]float64{cx + rOut*c0, cy + rOut*s0, z0}
		o10 := [3]float64{cx + rOut*c1, cy + rOut*s1, z0}
		o11 := [3]float64{cx + rOut*c1, cy + rOut*s1, z1}
		o01 := [3]float64{cx + rOut*c0, cy + rOut*s0, z1}

		i00 := [3]float64{cx + rIn*c0, cy + rIn*s0, z0}
		i10 := [3]float64{cx + rIn*c1, cy + rIn*s1, z0}
		i11 := [3]float64{cx + rIn*c1, cy + rIn*s1, z1}
		i01 := [3]float64{cx + rIn*c0, cy + rIn*s0, z1}

		b.AddQuad(o10, o00, o01, o11, [3]float64{cm, sm, 0})
		b.AddQuad(i00, i10, i11, i01, [3]float64{-cm, -sm, 0})
		b.AddQuad(o01, i01, i11, o11, [3]float64{0, 0, 1})
		b.AddQuad(o10, i10, i00, o00, [3]float64{0, 0, -1})
	}
}

// addLatheY emits a closed surface of revolution around Y centered at (cx, cz).
// Each profile point is [radius, y] ordered from bottom to top.
func (b *dstrMeshBuilder) AddLatheY(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dy := y1 - y0
		dr := r0 - r1
		slopeLen := math.Hypot(dy, dr)
		if slopeLen < 1e-7 {
			continue
		}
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

			nSide := dstrNormalize3([3]float64{nr * cm, ny, nr * sm})
			if r1 <= 1e-7 && r0 > 1e-7 {
				b.AddTri(p10, p00, [3]float64{cx, y1, cz}, nSide)
			} else if r0 <= 1e-7 && r1 > 1e-7 {
				b.AddTri([3]float64{cx, y0, cz}, p01, p11, nSide)
			} else if r0 > 1e-7 && r1 > 1e-7 {
				b.AddQuad(p10, p00, p01, p11, nSide)
			}
		}
	}
	// Close bottom and top caps if open.
	first := profile[0]
	if first[0] > 1e-7 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + first[0]*math.Cos(a0), first[1], cz + first[0]*math.Sin(a0)}
			p1 := [3]float64{cx + first[0]*math.Cos(a1), first[1], cz + first[0]*math.Sin(a1)}
			b.AddTri([3]float64{cx, first[1], cz}, p0, p1, [3]float64{0, -1, 0})
		}
	}
	last := profile[len(profile)-1]
	if last[0] > 1e-7 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + last[0]*math.Cos(a0), last[1], cz + last[0]*math.Sin(a0)}
			p1 := [3]float64{cx + last[0]*math.Cos(a1), last[1], cz + last[0]*math.Sin(a1)}
			b.AddTri([3]float64{cx, last[1], cz}, p1, p0, [3]float64{0, 1, 0})
		}
	}
}

// addLatheZ emits a closed surface of revolution around Z centered at (cx, cy).
// Each profile point is [radius, z] ordered from -Z to +Z.
func (b *dstrMeshBuilder) AddLatheZ(cx, cy float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, z0 := profile[k][0], profile[k][1]
		r1, z1 := profile[k+1][0], profile[k+1][1]
		dz := z1 - z0
		dr := r0 - r1
		slopeLen := math.Hypot(dz, dr)
		if slopeLen < 1e-7 {
			continue
		}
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

			nSide := dstrNormalize3([3]float64{nr * cm, nr * sm, nz})
			if r1 <= 1e-7 && r0 > 1e-7 {
				b.AddTri(p10, p00, [3]float64{cx, cy, z1}, nSide)
			} else if r0 <= 1e-7 && r1 > 1e-7 {
				b.AddTri([3]float64{cx, cy, z0}, p01, p11, nSide)
			} else if r0 > 1e-7 && r1 > 1e-7 {
				b.AddQuad(p10, p00, p01, p11, nSide)
			}
		}
	}
	first := profile[0]
	if first[0] > 1e-7 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + first[0]*math.Cos(a0), cy + first[0]*math.Sin(a0), first[1]}
			p1 := [3]float64{cx + first[0]*math.Cos(a1), cy + first[0]*math.Sin(a1), first[1]}
			b.AddTri([3]float64{cx, cy, first[1]}, p0, p1, [3]float64{0, 0, -1})
		}
	}
	last := profile[len(profile)-1]
	if last[0] > 1e-7 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + last[0]*math.Cos(a0), cy + last[0]*math.Sin(a0), last[1]}
			p1 := [3]float64{cx + last[0]*math.Cos(a1), cy + last[0]*math.Sin(a1), last[1]}
			b.AddTri([3]float64{cx, cy, last[1]}, p1, p0, [3]float64{0, 0, 1})
		}
	}
}

// addTube sweeps a circular tube with per-point radii along a 3D polyline using parallel transport frames.
func (b *dstrMeshBuilder) AddTube(pts [][3]float64, radii []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	tangents := make([][3]float64, n)
	for i := range n {
		switch {
		case i == 0:
			tangents[i] = dstrNormalize3(dstrSub3(pts[1], pts[0]))
		case i == n-1:
			tangents[i] = dstrNormalize3(dstrSub3(pts[n-1], pts[n-2]))
		default:
			t0 := dstrNormalize3(dstrSub3(pts[i], pts[i-1]))
			t1 := dstrNormalize3(dstrSub3(pts[i+1], pts[i]))
			sum := dstrAdd3(t0, t1)
			if math.Sqrt(dstrDot3(sum, sum)) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = dstrNormalize3(sum)
			}
		}
	}

	normals := make([][3]float64, n)
	binormals := make([][3]float64, n)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dstrDot3(tangents[0], ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	binormals[0] = dstrNormalize3(dstrCross3(tangents[0], ref))
	normals[0] = dstrNormalize3(dstrCross3(binormals[0], tangents[0]))

	for i := 1; i < n; i++ {
		prevN := normals[i-1]
		t := tangents[i]
		// Project previous normal orthogonal to new tangent.
		proj := dstrSub3(prevN, dstrScale3(t, dstrDot3(prevN, t)))
		if math.Sqrt(dstrDot3(proj, proj)) < 1e-6 {
			r := [3]float64{0, 1, 0}
			if math.Abs(dstrDot3(t, r)) > 0.92 {
				r = [3]float64{1, 0, 0}
			}
			binormals[i] = dstrNormalize3(dstrCross3(t, r))
			normals[i] = dstrNormalize3(dstrCross3(binormals[i], t))
		} else {
			normals[i] = dstrNormalize3(proj)
			binormals[i] = dstrNormalize3(dstrCross3(t, normals[i]))
		}
	}

	ringPt := func(k, i int) [3]float64 {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		offset := dstrAdd3(dstrScale3(normals[k], radii[k]*c), dstrScale3(binormals[k], radii[k]*s))
		return dstrAdd3(pts[k], offset)
	}

	for k := 0; k < n-1; k++ {
		for i := range segs {
			iNext := (i + 1) % segs
			p00 := ringPt(k, i)
			p01 := ringPt(k, iNext)
			p11 := ringPt(k+1, iNext)
			p10 := ringPt(k+1, i)
			am := 2.0 * math.Pi * (float64(i) + 0.5) / float64(segs)
			cm, sm := math.Cos(am), math.Sin(am)
			n0 := dstrAdd3(dstrScale3(normals[k], cm), dstrScale3(binormals[k], sm))
			n1 := dstrAdd3(dstrScale3(normals[k+1], cm), dstrScale3(binormals[k+1], sm))
			nOut := dstrNormalize3(dstrAdd3(n0, n1))
			b.AddQuad(p00, p01, p11, p10, nOut)
		}
	}

	if capEnds {
		negT0 := dstrScale3(tangents[0], -1)
		for i := range segs {
			iNext := (i + 1) % segs
			b.AddTri(pts[0], ringPt(0, iNext), ringPt(0, i), negT0)
		}
		tEnd := tangents[n-1]
		for i := range segs {
			iNext := (i + 1) % segs
			b.AddTri(pts[n-1], ringPt(n-1, i), ringPt(n-1, iNext), tEnd)
		}
	}
}

type dstrBuilders struct {
	burnishedCopper dstrMeshBuilder
	patinatedBrass  dstrMeshBuilder
	charredOak      dstrMeshBuilder
	forgedIron      dstrMeshBuilder
	agedFirebrick   dstrMeshBuilder
	spiritGlass     dstrMeshBuilder
	amberGlass      dstrMeshBuilder
	castGrate       dstrMeshBuilder
	emberLamp       dstrMeshBuilder
}

func dstrMergeSub(dst, src *dstrBuilders, ox, oy, oz float64) {
	mergeOne := func(d, s *dstrMeshBuilder) {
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
	mergeOne(&dst.burnishedCopper, &src.burnishedCopper)
	mergeOne(&dst.patinatedBrass, &src.patinatedBrass)
	mergeOne(&dst.charredOak, &src.charredOak)
	mergeOne(&dst.forgedIron, &src.forgedIron)
	mergeOne(&dst.agedFirebrick, &src.agedFirebrick)
	mergeOne(&dst.spiritGlass, &src.spiritGlass)
	mergeOne(&dst.amberGlass, &src.amberGlass)
	mergeOne(&dst.castGrate, &src.castGrate)
	mergeOne(&dst.emberLamp, &src.emberLamp)
}

// BuildDistillery generates a deterministic, y=0 grounded procedural craft whisky and moonshine
// distillery prop with multi-material PBR slots, clean outward unit normals, UVs, and glTF tangents.
func BuildDistillery(opts DistilleryOptions) (*scenemodel.Built, DistilleryReport, error) {
	norm, err := dstrResolveOptions(opts)
	if err != nil {
		return nil, DistilleryReport{}, err
	}

	rng := dstrNewRNG(norm.seed)
	var db dstrBuilders

	switch norm.assetType {
	case DistilleryTypeCopperStill:
		dstrBuildCopperStill(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeMashTun:
		dstrBuildMashTun(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeBarrelRick:
		dstrBuildBarrelRick(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeWormCondenser:
		dstrBuildWormCondenser(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeSpiritSafe:
		dstrBuildSpiritSafe(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeBottlingLine:
		dstrBuildBottlingLine(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeTastingBar:
		dstrBuildTastingBar(&db, norm.width, norm.depth, norm.height, rng)
	case DistilleryTypeStillhouseHall:
		dstrBuildStillhouseHall(&db, norm.width, norm.depth, norm.height, rng)
	}

	type dstrSlot struct {
		name    string
		builder *dstrMeshBuilder
		mat     dstrMatDef
	}
	pal := norm.palette
	slots := []dstrSlot{
		{name: "burnished_copper", builder: &db.burnishedCopper, mat: pal.burnishedCopper},
		{name: "patinated_brass", builder: &db.patinatedBrass, mat: pal.patinatedBrass},
		{name: "charred_oak", builder: &db.charredOak, mat: pal.charredOak},
		{name: "forged_iron", builder: &db.forgedIron, mat: pal.forgedIron},
		{name: "aged_firebrick", builder: &db.agedFirebrick, mat: pal.agedFirebrick},
		{name: "spirit_glass", builder: &db.spiritGlass, mat: pal.spiritGlass},
		{name: "amber_glass", builder: &db.amberGlass, mat: pal.amberGlass},
		{name: "cast_grate", builder: &db.castGrate, mat: pal.castGrate},
		{name: "ember_lamp", builder: &db.emberLamp, mat: pal.emberLamp},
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
			return nil, DistilleryReport{}, fmt.Errorf("scene: distillery %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, DistilleryReport{}, fmt.Errorf("scene: distillery %q produced no geometry", norm.assetType)
	}

	nodeName := "distillery_" + strings.ReplaceAll(norm.assetType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DistilleryReport{}, err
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

	report := DistilleryReport{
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

func dstrRoundF32(v float64) float32 {
	return float32(math.Round(v*1000) / 1000)
}

func dstrLookAtEuler(fromX, fromY, fromZ, toX, toY, toZ float64) (pitch, yaw float64) {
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

// BuildDistillerySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated craft
// distillery GLB asset with warm stillhouse lighting and hero camera framing.
func BuildDistillerySceneDoc(glbRelPath string, report DistilleryReport) *sceneformat.SceneDoc {
	pal, ok := dstrResolvePalette(report.Style)
	if !ok {
		pal, _ = dstrResolvePalette(DefaultDistilleryStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.50
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.7, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := dstrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)
	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "distillery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    dstrRoundF32(camX),
			Y:    dstrRoundF32(camY),
			PosZ: dstrRoundF32(camZ),
			RotX: dstrRoundF32(camPitch),
			RotY: dstrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "stillhouse_key",
			Name: "Stillhouse Clerestory Key",
			X:    dstrRoundF32(cx - dist*0.68),
			Y:    dstrRoundF32(cy + dist*1.08),
			PosZ: dstrRoundF32(cz + dist*0.58),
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
			ID:   "copper_rim",
			Name: "Cool Slate Rim",
			X:    dstrRoundF32(cx + dist*0.76),
			Y:    dstrRoundF32(cy + dist*0.52),
			PosZ: dstrRoundF32(cz - dist*0.76),
			RotX: -0.32,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "hearth_glow",
			Name: "Firebox Ember Glow",
			X:    dstrRoundF32(cx + spanX*0.22),
			Y:    dstrRoundF32(max(0.85, spanY*0.38)),
			PosZ: dstrRoundF32(cz + spanZ*0.38),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     dstrRoundF32(max(6.0, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Distillery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Craft Distillery - " + report.Type,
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

// BuildDistillerySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated craft distillery asset.
func BuildDistillerySceneYAML(glbRelPath string, report DistilleryReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: distillery scene model path cannot be empty")
	}
	doc := BuildDistillerySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate distillery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode distillery scene: %w", err)
	}
	return raw, nil
}

// ============================================================================
// Shared sub-prop helpers: industrial cage lamp, brass handwheel valve,
// oak whisky barrel, amber whisky bottle, crystal nosing glass.
// ============================================================================

func dstrAddCageLamp(db *dstrBuilders, cx, topY, cz, scale float64) {
	s := max(0.5, scale)
	// Iron pendant stem and shade dome.
	db.forgedIron.AddCylinderY(cx, cz, topY-0.14*s, topY, 0.018*s, 0.018*s, 8)
	db.forgedIron.AddCylinderY(cx, cz, topY-0.21*s, topY-0.14*s, 0.14*s, 0.05*s, 12)
	// Warm glowing bulb core.
	db.emberLamp.AddCylinderY(cx, cz, topY-0.36*s, topY-0.21*s, 0.045*s, 0.055*s, 10)
	// Protective brass wire cage rings and ribs.
	db.patinatedBrass.AddRingY(cx, cz, topY-0.37*s, topY-0.35*s, 0.068*s, 0.082*s, 10)
	db.patinatedBrass.AddRingY(cx, cz, topY-0.29*s, topY-0.27*s, 0.072*s, 0.086*s, 10)
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		rx := cx + 0.076*s*math.Cos(a)
		rz := cz + 0.076*s*math.Sin(a)
		db.patinatedBrass.AddCylinderY(rx, rz, topY-0.37*s, topY-0.20*s, 0.008*s, 0.008*s, 6)
	}
}

func dstrAddBrassValve(db *dstrBuilders, cx, cy, cz, r float64) {
	// Valve body, stem, and spoked brass handwheel facing +Z.
	db.patinatedBrass.AddCylinderZ(cx, cy, cz-0.06, cz+0.08, r*0.32, r*0.28, 10)
	db.patinatedBrass.AddRingZ(cx, cy, cz+0.07, cz+0.11, r*0.74, r, 14)
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		db.patinatedBrass.AddBeam(
			[3]float64{cx, cy, cz + 0.09},
			[3]float64{cx + r*0.86*math.Cos(a), cy + r*0.86*math.Sin(a), cz + 0.09},
			r*0.14, r*0.14,
		)
	}
}

func dstrAddWhiskyBarrelZ(db *dstrBuilders, cx, cy, cz, length, bilgeR float64) {
	halfL := length * 0.5
	headR := bilgeR * 0.80
	qtrR := bilgeR * 0.94
	prof := [][2]float64{
		{headR * 0.94, cz - halfL},
		{headR, cz - halfL + length*0.04},
		{qtrR, cz - halfL*0.52},
		{bilgeR, cz},
		{qtrR, cz + halfL*0.52},
		{headR, cz + halfL - length*0.04},
		{headR * 0.94, cz + halfL},
	}
	db.charredOak.AddLatheZ(cx, cy, prof, 18)

	// Six forged-iron hoops (chime, quarter, bilge on each half).
	hoopOffsets := [][2]float64{
		{-halfL * 0.88, headR + 0.008},
		{-halfL * 0.54, qtrR + 0.006},
		{-halfL * 0.20, bilgeR*0.985 + 0.006},
		{halfL * 0.20, bilgeR*0.985 + 0.006},
		{halfL * 0.54, qtrR + 0.006},
		{halfL * 0.88, headR + 0.008},
	}
	hoopW := length * 0.042
	for _, ho := range hoopOffsets {
		db.forgedIron.AddRingZ(cx, cy, cz+ho[0]-hoopW*0.5, cz+ho[0]+hoopW*0.5, ho[1]-0.012, ho[1]+0.010, 18)
	}
	// Brass bung plug on top bilge and brass tap spigot on front head.
	db.patinatedBrass.AddCylinderY(cx, cz, cy+bilgeR-0.01, cy+bilgeR+0.035, 0.028, 0.024, 8)
	db.patinatedBrass.AddCylinderZ(cx, cy-headR*0.42, cz+halfL-0.02, cz+halfL+0.09, 0.022, 0.018, 8)
}

func dstrAddWhiskyBottle(db *dstrBuilders, cx, baseY, cz, h float64) {
	r := h * 0.145
	prof := [][2]float64{
		{r * 0.94, baseY},
		{r, baseY + h*0.06},
		{r, baseY + h*0.56},
		{r * 0.86, baseY + h*0.66},
		{r * 0.34, baseY + h*0.76},
		{r * 0.34, baseY + h*0.92},
		{r * 0.40, baseY + h*0.95},
		{r * 0.32, baseY + h*0.96},
	}
	db.amberGlass.AddLatheY(cx, cz, prof, 10)
	// Brass foil capsule / wooden cork stopper.
	db.patinatedBrass.AddCylinderY(cx, cz, baseY+h*0.90, baseY+h, r*0.37, r*0.36, 10)
}

func dstrAddNosingGlass(db *dstrBuilders, cx, baseY, cz, h float64) {
	r := h * 0.24
	prof := [][2]float64{
		{r * 0.82, baseY},
		{r * 0.82, baseY + h*0.08},
		{r * 0.26, baseY + h*0.18},
		{r * 0.28, baseY + h*0.30},
		{r, baseY + h*0.55},
		{r * 0.88, baseY + h*0.82},
		{r * 0.72, baseY + h},
	}
	db.spiritGlass.AddLatheY(cx, cz, prof, 10)
	// Amber dram pool inside lower tulip bowl.
	db.amberGlass.AddCylinderY(cx, cz, baseY+h*0.34, baseY+h*0.52, r*0.52, r*0.78, 10)
}

// ============================================================================
// Preset 1: copper-still
// Swan-neck copper pot still on an aged red firebrick furnace hearth with
// glowing cast-iron firebox, brass manway hatch, pressure gauge, lyne arm,
// and industrial cage lamp.
// ============================================================================

func dstrBuildCopperStill(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	potR := min(w*0.34, d*0.36)
	hearthR := potR * 1.12
	hearthH := h * 0.24
	stillX := -w * 0.14
	stillZ := 0.0

	// 1. Aged firebrick furnace plinth with stepped base, mortar collar, and ash lip.
	db.agedFirebrick.AddCylinderY(stillX, stillZ, 0, 0.14, hearthR*1.08, hearthR*1.06, 16)
	db.agedFirebrick.AddCylinderY(stillX, stillZ, 0.14, hearthH, hearthR, hearthR*0.96, 16)
	db.forgedIron.AddRingY(stillX, stillZ, hearthH-0.08, hearthH+0.03, hearthR*0.94, hearthR*1.01, 16)
	// Front brick hearth apron.
	db.agedFirebrick.AddBox(stillX-hearthR*0.52, stillX+hearthR*0.52, 0, 0.12, stillZ+hearthR*0.72, stillZ+hearthR*1.22)

	// Cast-iron firebox door frame, grate bars, and glowing ember bed on +Z face.
	fbW := hearthR * 0.62
	fbH := hearthH * 0.56
	fbZ := stillZ + hearthR*0.94
	db.castGrate.AddBox(stillX-fbW*0.5-0.06, stillX+fbW*0.5+0.06, 0.14, 0.14+fbH+0.06, fbZ-0.08, fbZ+0.06)
	db.emberLamp.AddBox(stillX-fbW*0.44, stillX+fbW*0.44, 0.18, 0.14+fbH-0.04, fbZ-0.04, fbZ+0.03)
	// Vertical cast-iron firebox grate bars across the glowing embers.
	for i := range 5 {
		gx := stillX - fbW*0.36 + fbW*0.72*float64(i)/4.0
		db.castGrate.AddBox(gx-0.018, gx+0.018, 0.16, 0.14+fbH, fbZ+0.02, fbZ+0.065)
	}
	// Rear brick flue stub.
	db.castGrate.AddCylinderZ(stillX, hearthH*0.58, stillZ-hearthR*1.28, stillZ-hearthR*0.86, 0.15, 0.15, 10)

	// 2. Hammered burnished copper onion/pear pot body via lathe revolution.
	potY0 := hearthH
	potBodyH := h * 0.42
	bulge := 1.0 + rng.RangeF(-0.03, 0.04)
	potProf := [][2]float64{
		{potR * 0.88, potY0},
		{potR * 1.02 * bulge, potY0 + potBodyH*0.18},
		{potR * 0.98 * bulge, potY0 + potBodyH*0.36},
		{potR * 0.72, potY0 + potBodyH*0.56},
		{potR * 0.54, potY0 + potBodyH*0.66},
		{potR * 0.64, potY0 + potBodyH*0.78}, // classic whisky ogee / boil ball
		{potR * 0.42, potY0 + potBodyH*0.92},
		{potR * 0.24, potY0 + potBodyH},
	}
	db.burnishedCopper.AddLatheY(stillX, stillZ, potProf, 24)

	// Riveted brass waist band and flange collars.
	db.patinatedBrass.AddRingY(stillX, stillZ, potY0+potBodyH*0.34, potY0+potBodyH*0.38, potR*0.96*bulge, potR*1.01*bulge, 24)
	db.patinatedBrass.AddRingY(stillX, stillZ, potY0+potBodyH*0.97, potY0+potBodyH*1.02, potR*0.22, potR*0.30, 18)

	// Brass manway inspection hatch protruding on the +Z shoulder of the pot.
	hatchY := potY0 + potBodyH*0.42
	hatchZ := stillZ + potR*0.86
	db.patinatedBrass.AddCylinderZ(stillX, hatchY, hatchZ-0.08, hatchZ+0.12, 0.21, 0.21, 14)
	db.burnishedCopper.AddCylinderZ(stillX, hatchY, hatchZ+0.12, hatchZ+0.17, 0.19, 0.13, 14)
	db.forgedIron.AddBeam([3]float64{stillX - 0.22, hatchY, hatchZ + 0.18}, [3]float64{stillX + 0.22, hatchY, hatchZ + 0.18}, 0.04, 0.04)
	db.patinatedBrass.AddCylinderZ(stillX, hatchY, hatchZ+0.17, hatchZ+0.25, 0.045, 0.035, 8)

	// Sight glass window and pressure gauge dial on the upper shoulder.
	gaugeX := stillX + potR*0.52
	gaugeY := potY0 + potBodyH*0.62
	gaugeZ := stillZ + potR*0.46
	db.patinatedBrass.AddCylinderZ(gaugeX, gaugeY, gaugeZ-0.04, gaugeZ+0.06, 0.11, 0.11, 12)
	db.spiritGlass.AddCylinderZ(gaugeX, gaugeY, gaugeZ+0.055, gaugeZ+0.075, 0.085, 0.085, 12)
	// Brass drain valve near pot bottom.
	dstrAddBrassValve(db, stillX+potR*0.62, potY0+0.16, stillZ+potR*0.62, 0.11)

	// 3. Swept copper swan neck rising to peak height h and curving into the descending lyne arm.
	neckY0 := potY0 + potBodyH
	peakY := h - 0.12
	armEndX := w * 0.48
	armEndY := hearthH + potBodyH*0.72
	neckPts := [][3]float64{
		{stillX, neckY0 - 0.04, stillZ},
		{stillX, neckY0 + (peakY-neckY0)*0.36, stillZ},
		{stillX + 0.04, neckY0 + (peakY-neckY0)*0.72, stillZ},
		{stillX + 0.22, peakY - 0.06, stillZ},
		{stillX + 0.50, peakY, stillZ},
		{stillX + 0.80, peakY - 0.16, stillZ},
		{armEndX * 0.72, armEndY + 0.36, stillZ},
		{armEndX, armEndY, stillZ},
	}
	rBase := potR * 0.23
	neckRadii := []float64{
		rBase,
		rBase * 0.86,
		rBase * 0.72,
		rBase * 0.62,
		rBase * 0.54,
		rBase * 0.48,
		rBase * 0.42,
		rBase * 0.38,
	}
	db.burnishedCopper.AddTube(neckPts, neckRadii, 16, true)

	// Flanged brass union collar at the lyne-arm exit and iron stanchion support post.
	db.patinatedBrass.AddCylinderX(armEndY, stillZ, armEndX-0.07, armEndX+0.02, rBase*0.54, rBase*0.54, 14)
	supX := armEndX - 0.18
	db.forgedIron.AddBox(supX-0.14, supX+0.14, 0, 0.08, stillZ-0.16, stillZ+0.16)
	db.forgedIron.AddCylinderY(supX, stillZ, 0.08, armEndY+0.12, 0.042, 0.038, 8)
	db.patinatedBrass.AddCylinderX(armEndY+0.10, stillZ, supX-0.06, supX+0.06, rBase*0.52, rBase*0.52, 12)

	// Hanging industrial cage lamp mounted off the stanchion.
	db.forgedIron.AddBeam([3]float64{supX, armEndY - 0.18, stillZ}, [3]float64{supX, armEndY - 0.18, stillZ + 0.42}, 0.032, 0.032)
	dstrAddCageLamp(db, supX, armEndY-0.18, stillZ+0.42, 0.95)
}

// ============================================================================
// Preset 2: mash-tun
// Heavy iron-hooped charred-oak mash tun vat with copper dome cover, overhead
// forged-iron rake agitator bridge, brass runoff manifold valves, wooden access
// steps, and industrial work lamp.
// ============================================================================

func dstrBuildMashTun(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	vatR := min(w*0.36, d*0.38)
	pierH := 0.24
	vatTopY := h * 0.64
	vatX := -w * 0.08
	vatZ := 0.0

	// 1. Brick & cast-iron support piers under the vat.
	for i := range 6 {
		a := float64(i) * math.Pi / 3.0
		px := vatX + vatR*0.84*math.Cos(a)
		pz := vatZ + vatR*0.84*math.Sin(a)
		db.agedFirebrick.AddBox(px-0.14, px+0.14, 0, pierH, pz-0.14, pz+0.14)
	}
	db.forgedIron.AddCylinderY(vatX, vatZ, pierH-0.04, pierH+0.04, vatR*0.98, vatR*0.98, 22)

	// 2. Charred-oak staved cylindrical mash tun body with slightly flared lip.
	db.charredOak.AddRingY(vatX, vatZ, pierH+0.04, vatTopY, vatR*0.88, vatR, 24)
	db.charredOak.AddCylinderY(vatX, vatZ, pierH+0.04, pierH+0.16, vatR*0.90, vatR*0.90, 20)
	// Warm amber mash liquid surface visible inside the vat.
	db.amberGlass.AddCylinderY(vatX, vatZ, vatTopY-0.28, vatTopY-0.18, vatR*0.87, vatR*0.87, 20)

	// Five forged-iron tension hoops with brass turnbuckle lugs.
	for i := range 5 {
		hy := pierH + 0.14 + (vatTopY-pierH-0.24)*float64(i)/4.0
		db.forgedIron.AddRingY(vatX, vatZ, hy-0.025, hy+0.025, vatR-0.005, vatR+0.022, 24)
		db.patinatedBrass.AddBox(vatX+vatR-0.01, vatX+vatR+0.07, hy-0.032, hy+0.032, vatZ-0.05, vatZ+0.05)
	}

	// 3. Partial copper steam hood dome + hinged inspection lid on top of the vat.
	hoodY1 := vatTopY + h*0.18
	domeProf := [][2]float64{
		{vatR * 1.02, vatTopY},
		{vatR * 0.94, vatTopY + h*0.08},
		{vatR * 0.62, hoodY1 - 0.04},
		{vatR * 0.30, hoodY1},
	}
	db.burnishedCopper.AddLatheY(vatX, vatZ, domeProf, 22)
	// Copper steam vent stack rising from the dome.
	ventR := vatR * 0.18
	db.burnishedCopper.AddCylinderY(vatX, vatZ, hoodY1-0.04, h, ventR, ventR*0.94, 14)
	db.patinatedBrass.AddRingY(vatX, vatZ, h-0.06, h, ventR*0.90, ventR*1.12, 14)

	// 4. Forged-iron overhead rake agitator bridge & bevel-gear crank.
	bridgeY := vatTopY + h*0.24
	db.forgedIron.AddBox(vatX-vatR*1.14, vatX-vatR*1.02, 0, bridgeY, vatZ-0.08, vatZ+0.08)
	db.forgedIron.AddBox(vatX+vatR*1.02, vatX+vatR*1.14, 0, bridgeY, vatZ-0.08, vatZ+0.08)
	db.forgedIron.AddBox(vatX-vatR*1.16, vatX+vatR*1.16, bridgeY-0.09, bridgeY+0.05, vatZ-0.09, vatZ+0.09)
	// Vertical agitator shaft and brass handwheel on side.
	db.forgedIron.AddCylinderY(vatX+vatR*0.36, vatZ, vatTopY-0.20, bridgeY+0.18, 0.042, 0.042, 10)
	db.patinatedBrass.AddCylinderY(vatX+vatR*0.36, vatZ, bridgeY+0.05, bridgeY+0.15, 0.14, 0.14, 12)
	dstrAddBrassValve(db, vatX+vatR*0.72, bridgeY-0.02, vatZ+0.08, 0.16)

	// 5. Brass wort runoff manifold pipe with 3 sight-glass spigots on the +Z front.
	maniY := pierH + 0.34
	maniZ := vatZ + vatR + 0.18
	db.burnishedCopper.AddCylinderX(maniY, maniZ, vatX-vatR*0.58, vatX+vatR*0.58, 0.045, 0.045, 10)
	for i := range 3 {
		sx := vatX - vatR*0.42 + vatR*0.84*float64(i)/2.0 + rng.RangeF(-0.02, 0.02)
		db.burnishedCopper.AddCylinderZ(sx, maniY, vatZ+vatR*0.85, maniZ, 0.032, 0.032, 8)
		db.spiritGlass.AddCylinderY(sx, maniZ, maniY+0.04, maniY+0.26, 0.028, 0.028, 8)
		db.patinatedBrass.AddCylinderY(sx, maniZ, maniY+0.25, maniY+0.30, 0.036, 0.036, 8)
		dstrAddBrassValve(db, sx, maniY, maniZ+0.02, 0.085)
	}

	// 6. Wooden operator access steps on the +X side.
	stepX0 := vatX + vatR + 0.14
	stepX1 := min(w*0.5, stepX0+0.68)
	steps := 4
	for i := range steps {
		sy := (vatTopY * 0.72) * float64(i+1) / float64(steps)
		sz0 := vatZ + 0.36 - float64(i)*0.22
		db.charredOak.AddBox(stepX0, stepX1, sy-0.06, sy, sz0-0.22, sz0)
	}
	db.charredOak.AddBeam([3]float64{stepX0 + 0.04, 0, vatZ + 0.42}, [3]float64{stepX0 + 0.04, vatTopY * 0.74, vatZ - 0.38}, 0.06, 0.12)
	db.charredOak.AddBeam([3]float64{stepX1 - 0.04, 0, vatZ + 0.42}, [3]float64{stepX1 - 0.04, vatTopY * 0.74, vatZ - 0.38}, 0.06, 0.12)
	dstrAddCageLamp(db, vatX-vatR*0.86, bridgeY-0.05, vatZ+0.28, 0.90)
}

// ============================================================================
// Preset 3: barrel-rick
// Multi-tier charred-oak rickhouse timber rack loaded with bilged oak whisky
// barrels bound in forged-iron hoops, wooden chocks, brass tally plaque, and
// corner industrial cage lamp.
// ============================================================================

func dstrBuildBarrelRick(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	hw, hd := w*0.5, d*0.5
	postT := 0.12
	tierCount := 3
	cols := 3

	// 1. Stone/firebrick floor footing pads beneath the 8 upright posts.
	postXs := []float64{-hw + 0.12, -hw * 0.33, hw * 0.33, hw - 0.12}
	postZs := []float64{-hd + 0.18, hd - 0.18}
	for _, px := range postXs {
		for _, pz := range postZs {
			db.agedFirebrick.AddBox(px-0.11, px+0.11, 0, 0.10, pz-0.11, pz+0.11)
			db.charredOak.AddBox(px-postT*0.5, px+postT*0.5, 0.10, h, pz-postT*0.5, pz+postT*0.5)
		}
	}

	// Horizontal runner rails, end tie beams, forged-iron gusset brackets, and diagonal X-bracing.
	barrelLen := d * 0.78
	tierH := (h - 0.34) / float64(tierCount)
	bilgeR := min(tierH*0.37, (w/float64(cols))*0.38)

	for t := range tierCount {
		railY := 0.24 + float64(t)*tierH
		// Twin longitudinal runner rails supporting the barrels along X.
		for _, rz := range []float64{-barrelLen * 0.26, barrelLen * 0.26} {
			db.charredOak.AddBox(-hw+0.06, hw-0.06, railY-0.08, railY, rz-0.055, rz+0.055)
		}
		// Transverse tie beams at each upright pair.
		for _, px := range postXs {
			db.charredOak.AddBox(px-0.05, px+0.05, railY-0.14, railY-0.04, -hd+0.12, hd-0.12)
			db.forgedIron.AddBox(px-0.075, px+0.075, railY-0.16, railY+0.02, -hd+0.10, -hd+0.26)
			db.forgedIron.AddBox(px-0.075, px+0.075, railY-0.16, railY+0.02, hd-0.26, hd-0.10)
		}

		// Populate 3 bilged oak whisky barrels per tier with subtle seeded variation.
		for c := range cols {
			bx := -hw + (w/float64(cols))*(float64(c)+0.5) + rng.RangeF(-0.025, 0.025)
			bz := rng.RangeF(-0.03, 0.03)
			by := railY + bilgeR*0.92
			dstrAddWhiskyBarrelZ(db, bx, by, bz, barrelLen, bilgeR)
			// Wooden wedge chocks beside each barrel on the front runner rail.
			db.charredOak.AddBox(bx-bilgeR*0.72, bx-bilgeR*0.52, railY, railY+0.07, barrelLen*0.20, barrelLen*0.32)
			db.charredOak.AddBox(bx+bilgeR*0.52, bx+bilgeR*0.72, railY, railY+0.07, barrelLen*0.20, barrelLen*0.32)
		}
	}

	// Top tie cap beams and rear diagonal X-bracing.
	for _, pz := range postZs {
		db.charredOak.AddBox(-hw+0.04, hw-0.04, h-0.12, h, pz-0.07, pz+0.07)
	}
	for _, px := range postXs {
		db.charredOak.AddBox(px-0.06, px+0.06, h-0.12, h, -hd+0.12, hd-0.12)
	}
	backZ := -hd + 0.16
	db.forgedIron.AddBeam([3]float64{postXs[0], 0.24, backZ}, [3]float64{postXs[3], h - 0.14, backZ}, 0.04, 0.04)
	db.forgedIron.AddBeam([3]float64{postXs[3], 0.24, backZ}, [3]float64{postXs[0], h - 0.14, backZ}, 0.04, 0.04)

	// Brass rickhouse lot tally plaque + hanging cage lamp on the front-right corner.
	db.patinatedBrass.AddBox(postXs[0]-0.05, postXs[0]+0.05, h*0.46, h*0.58, hd-0.11, hd-0.09)
	db.forgedIron.AddBeam([3]float64{postXs[3], h - 0.06, hd - 0.16}, [3]float64{postXs[3] + 0.16, h - 0.06, hd + 0.18}, 0.032, 0.032)
	dstrAddCageLamp(db, postXs[3]+0.16, h-0.06, hd+0.18, 0.85)
}

// ============================================================================
// Preset 4: worm-condenser
// Iron-hooped oak condenser tub elevated on brick piers housing a helical
// coiled copper worm tube, translucent cooling water surface, brass cold-water
// inlet/overflow valves, and spirit tailpipe.
// ============================================================================

func dstrBuildWormCondenser(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	tubR := min(w*0.36, d*0.36)
	pierH := h * 0.18
	tubTopY := h * 0.84

	// 1. Circular brick & iron plinth piers supporting the condenser tub.
	for i := range 6 {
		a := float64(i) * math.Pi / 3.0
		px := tubR * 0.78 * math.Cos(a)
		pz := tubR * 0.78 * math.Sin(a)
		db.agedFirebrick.AddBox(px-0.14, px+0.14, 0, pierH, pz-0.14, pz+0.14)
	}
	db.forgedIron.AddCylinderY(0, 0, pierH-0.04, pierH+0.04, tubR*0.98, tubR*0.98, 22)

	// 2. Tall iron-hooped charred-oak condenser tub (open at top to showcase the copper worm).
	db.charredOak.AddRingY(0, 0, pierH+0.04, tubTopY, tubR*0.87, tubR, 24)
	db.charredOak.AddCylinderY(0, 0, pierH+0.04, pierH+0.16, tubR*0.89, tubR*0.89, 20)
	for i := range 6 {
		hy := pierH + 0.14 + (tubTopY-pierH-0.24)*float64(i)/5.0
		db.forgedIron.AddRingY(0, 0, hy-0.025, hy+0.025, tubR-0.005, tubR+0.022, 24)
	}
	// Translucent cooling water surface inside the upper tub.
	db.spiritGlass.AddCylinderY(0, 0, tubTopY-0.36, tubTopY-0.22, tubR*0.86, tubR*0.86, 22)

	// 3. Helical copper condenser "worm" spiraling down inside the tub and emerging at top & bottom.
	coilTurns := 4.5
	coilSteps := 54
	coilR := tubR * 0.62
	coilY0 := pierH + 0.34
	coilY1 := tubTopY + 0.24
	phase := rng.RangeF(-0.2, 0.2)

	wormPts := make([][3]float64, 0, coilSteps+4)
	wormRadii := make([]float64, 0, coilSteps+4)
	// Vapor inlet pipe arriving from -X above the tub.
	wormPts = append(wormPts,
		[3]float64{-w * 0.48, h - 0.14, 0},
		[3]float64{-coilR, h - 0.14, 0},
	)
	wormRadii = append(wormRadii, 0.072, 0.068)

	for i := 0; i <= coilSteps; i++ {
		u := float64(i) / float64(coilSteps)
		ang := phase + (1.0-u)*coilTurns*2.0*math.Pi
		y := coilY1 - u*(coilY1-coilY0)
		r := coilR * (1.0 - 0.10*u)
		wormPts = append(wormPts, [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)})
		wormRadii = append(wormRadii, 0.062-0.018*u)
	}
	// Spirit outlet tailpipe exiting out the +X lower side of the tub.
	wormPts = append(wormPts,
		[3]float64{tubR + 0.24, coilY0, 0},
		[3]float64{w * 0.48, coilY0 - 0.12, 0},
	)
	wormRadii = append(wormRadii, 0.042, 0.038)
	db.burnishedCopper.AddTube(wormPts, wormRadii, 12, true)

	// Brass inlet flange & outlet spirit tap valve.
	db.patinatedBrass.AddCylinderX(h-0.14, 0, -w*0.50, -w*0.44, 0.105, 0.105, 12)
	dstrAddBrassValve(db, tubR+0.20, coilY0, 0.04, 0.10)

	// 4. Cold-water inlet & warm overflow standpipes on the +Z front with wheel valves.
	pipeZ := tubR + 0.14
	db.forgedIron.AddCylinderY(-tubR*0.42, pipeZ, 0, tubTopY-0.14, 0.042, 0.042, 10)
	db.forgedIron.AddCylinderZ(-tubR*0.42, tubTopY-0.18, tubR*0.86, pipeZ, 0.040, 0.040, 10)
	dstrAddBrassValve(db, -tubR*0.42, pierH+0.42, pipeZ+0.02, 0.10)

	// Brass dial thermometer and timber inspection cleat on the front stave.
	db.patinatedBrass.AddCylinderZ(tubR*0.36, tubTopY-0.54, tubR-0.02, tubR+0.08, 0.10, 0.10, 12)
	db.spiritGlass.AddCylinderZ(tubR*0.36, tubTopY-0.54, tubR+0.075, tubR+0.095, 0.078, 0.078, 12)

	// Iron lamp post standing beside the tub.
	db.forgedIron.AddCylinderY(tubR*0.74, -tubR*0.64, 0, h-0.10, 0.035, 0.032, 8)
	db.forgedIron.AddBeam([3]float64{tubR * 0.74, h - 0.12, -tubR * 0.64}, [3]float64{tubR * 0.74, h - 0.12, -tubR * 0.24}, 0.03, 0.03)
	dstrAddCageLamp(db, tubR*0.74, h-0.12, -tubR*0.24, 0.90)
}

// ============================================================================
// Preset 5: spirit-safe
// Iconic distillery brass-and-glass spirit safe vitrine on pedestal stand with
// padlock hasp, 3 interior glass hydrometer cylinders, copper sample receivers,
// diverter levers, and warm overhead brass hood lamp.
// ============================================================================

func dstrBuildSpiritSafe(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	hw, hd := w*0.5, d*0.5
	standH := h * 0.44
	boxTopY := h * 0.86
	boxW := w * 0.86
	boxD := d * 0.76
	bhw, bhd := boxW*0.5, boxD*0.5

	// 1. Cast-iron & charred-oak pedestal stand with lower shelf.
	legX := bhw - 0.08
	legZ := bhd - 0.08
	for _, lx := range []float64{-legX, legX} {
		for _, lz := range []float64{-legZ, legZ} {
			db.castGrate.AddCylinderY(lx, lz, 0, 0.08, 0.085, 0.065, 10)
			db.charredOak.AddCylinderY(lx, lz, 0.08, standH, 0.055, 0.048, 10)
		}
	}
	db.charredOak.AddBox(-bhw+0.04, bhw-0.04, standH*0.32, standH*0.38, -bhd+0.04, bhd-0.04)
	db.charredOak.AddBox(-bhw-0.04, bhw+0.04, standH-0.08, standH, -bhd-0.04, bhd+0.04)
	// Brass rim molding around pedestal table.
	db.patinatedBrass.AddBox(-bhw-0.05, bhw+0.05, standH-0.03, standH+0.02, -bhd-0.05, bhd+0.05)

	// 2. Patinated-brass vitrine cabinet frame with translucent spirit-glass panes.
	frameT := 0.045
	// Corner uprights.
	for _, fx := range []float64{-bhw, bhw} {
		for _, fz := range []float64{-bhd, bhd} {
			db.patinatedBrass.AddBox(fx-frameT*0.5, fx+frameT*0.5, standH, boxTopY, fz-frameT*0.5, fz+frameT*0.5)
		}
	}
	// Top & bottom brass perimeter rails.
	for _, ry := range []float64{standH + 0.03, boxTopY - 0.02} {
		db.patinatedBrass.AddBox(-bhw, bhw, ry-frameT*0.5, ry+frameT*0.5, bhd-frameT*0.5, bhd+frameT*0.5)
		db.patinatedBrass.AddBox(-bhw, bhw, ry-frameT*0.5, ry+frameT*0.5, -bhd-frameT*0.5, -bhd+frameT*0.5)
		db.patinatedBrass.AddBox(-bhw-frameT*0.5, -bhw+frameT*0.5, ry-frameT*0.5, ry+frameT*0.5, -bhd, bhd)
		db.patinatedBrass.AddBox(bhw-frameT*0.5, bhw+frameT*0.5, ry-frameT*0.5, ry+frameT*0.5, -bhd, bhd)
	}
	// Center brass mullion + heavy padlock hasp on +Z front.
	db.patinatedBrass.AddBox(-0.022, 0.022, standH, boxTopY, bhd-0.024, bhd+0.024)
	padY := standH + (boxTopY-standH)*0.48
	db.patinatedBrass.AddBox(-0.055, 0.055, padY-0.08, padY+0.04, bhd+0.02, bhd+0.075)
	db.forgedIron.AddRingZ(0, padY+0.05, bhd+0.03, bhd+0.06, 0.025, 0.045, 10)

	// Translucent spirit_glass panes on front, back, left, right, and top lid.
	db.spiritGlass.AddBox(-bhw+0.03, bhw-0.03, standH+0.04, boxTopY-0.03, bhd-0.012, bhd+0.008)
	db.spiritGlass.AddBox(-bhw+0.03, bhw-0.03, standH+0.04, boxTopY-0.03, -bhd-0.008, -bhd+0.012)
	db.spiritGlass.AddBox(-bhw-0.008, -bhw+0.012, standH+0.04, boxTopY-0.03, -bhd+0.03, bhd-0.03)
	db.spiritGlass.AddBox(bhw-0.012, bhw+0.008, standH+0.04, boxTopY-0.03, -bhd+0.03, bhd-0.03)
	db.spiritGlass.AddBox(-bhw+0.03, bhw-0.03, boxTopY-0.012, boxTopY+0.008, -bhd+0.03, bhd-0.03)

	// 3. Interior copper receiving basin, 3 glass hydrometer jars with amber spirit, and sample spouts.
	basinY := standH + 0.14
	db.burnishedCopper.AddBox(-bhw*0.86, bhw*0.86, standH+0.02, basinY, -bhd*0.76, bhd*0.76)
	jarH := (boxTopY - basinY) * 0.72
	for i := range 3 {
		jx := -bhw*0.54 + bhw*0.54*float64(i) + rng.RangeF(-0.012, 0.012)
		db.patinatedBrass.AddCylinderY(jx, 0, basinY, basinY+0.06, 0.095, 0.088, 12)
		db.spiritGlass.AddCylinderY(jx, 0, basinY+0.06, basinY+jarH, 0.072, 0.072, 12)
		// Liquid spirit column + floating brass hydrometer bulb inside each jar.
		fillH := jarH * (0.64 + rng.RangeF(-0.08, 0.10))
		db.amberGlass.AddCylinderY(jx, 0, basinY+0.07, basinY+fillH, 0.056, 0.056, 10)
		db.patinatedBrass.AddCylinderY(jx, 0, basinY+fillH-0.12, basinY+fillH+0.08, 0.016, 0.008, 8)
		// Copper spirit feed pipe curving down into the jar from the rear manifold.
		pipePts := [][3]float64{
			{jx, standH - 0.04, -bhd - 0.16},
			{jx, boxTopY - 0.16, -bhd - 0.16},
			{jx, boxTopY - 0.12, -bhd * 0.25},
			{jx, basinY + jarH - 0.02, 0},
		}
		db.burnishedCopper.AddTube(pipePts, []float64{0.028, 0.028, 0.025, 0.022}, 8, true)
		// Exterior brass cut-selector lever protruding beneath the front edge.
		db.patinatedBrass.AddBeam(
			[3]float64{jx, standH - 0.04, bhd * 0.6},
			[3]float64{jx, standH - 0.08, bhd + 0.16},
			0.028, 0.028,
		)
	}

	// 4. Overhead arched brass hood lamp illuminating the hydrometer jars.
	archPts := [][3]float64{
		{-bhw * 0.65, boxTopY, 0},
		{-bhw * 0.48, h - 0.04, 0},
		{0, h, 0},
		{bhw * 0.48, h - 0.04, 0},
		{bhw * 0.65, boxTopY, 0},
	}
	db.patinatedBrass.AddTube(archPts, []float64{0.024, 0.022, 0.022, 0.022, 0.024}, 8, true)
	dstrAddCageLamp(db, 0, h-0.02, 0, 0.72)
	_ = hw
	_ = hd
}

// ============================================================================
// Preset 6: bottling-line
// Cast-iron roller conveyor table with overhead copper 4-nozzle gravity filler
// header, marching amber whisky bottles, wooden shipping crate, and gooseneck
// industrial lamp.
// ============================================================================

func dstrBuildBottlingLine(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	hw, hd := w*0.5, d*0.5
	beltY := h * 0.46
	beltD := d * 0.48
	hbD := beltD * 0.5

	// 1. Forged-iron conveyor frame, 6 braced legs, side rails, and rollers.
	legXs := []float64{-hw + 0.18, 0, hw - 0.18}
	for _, lx := range legXs {
		for _, lz := range []float64{-hbD, hbD} {
			db.forgedIron.AddBox(lx-0.045, lx+0.045, 0, beltY, lz-0.045, lz+0.045)
			db.castGrate.AddBox(lx-0.08, lx+0.08, 0, 0.04, lz-0.08, lz+0.08)
		}
		db.forgedIron.AddBox(lx-0.035, lx+0.035, beltY*0.32, beltY*0.38, -hbD, hbD)
	}
	// Longitudinal conveyor side rails & guard guides.
	db.forgedIron.AddBox(-hw+0.06, hw-0.06, beltY-0.10, beltY+0.02, -hbD-0.04, -hbD+0.02)
	db.forgedIron.AddBox(-hw+0.06, hw-0.06, beltY-0.10, beltY+0.02, hbD-0.02, hbD+0.04)
	db.patinatedBrass.AddBox(-hw+0.10, hw-0.10, beltY+0.12, beltY+0.15, -hbD+0.04, -hbD+0.065)
	db.patinatedBrass.AddBox(-hw+0.10, hw-0.10, beltY+0.12, beltY+0.15, hbD-0.065, hbD-0.04)
	// Conveyor belt deck & steel rollers.
	db.castGrate.AddBox(-hw+0.10, hw-0.10, beltY-0.04, beltY, -hbD+0.03, hbD-0.03)
	rollerCount := 16
	for i := range rollerCount {
		rx := -hw + 0.18 + (w-0.36)*float64(i)/float64(rollerCount-1)
		db.forgedIron.AddCylinderZ(rx, beltY-0.055, -hbD+0.02, hbD-0.02, 0.028, 0.028, 8)
	}
	// Drive motor housing & brass handwheel at -X end.
	db.castGrate.AddCylinderX(beltY-0.16, -hbD-0.16, -hw+0.16, -hw+0.56, 0.13, 0.13, 12)
	dstrAddBrassValve(db, -hw+0.26, beltY-0.04, hbD+0.04, 0.12)

	// 2. Overhead copper gravity-fed 4-nozzle filler tank on twin forged-iron stanchions.
	fillX0, fillX1 := -w*0.18, w*0.16
	tankY0 := beltY + 0.52
	tankY1 := min(h-0.16, beltY+0.86)
	for _, sx := range []float64{fillX0, fillX1} {
		db.forgedIron.AddCylinderY(sx, -hbD-0.04, beltY, tankY0+0.12, 0.038, 0.038, 10)
		db.forgedIron.AddCylinderY(sx, hbD+0.04, beltY, tankY0+0.12, 0.038, 0.038, 10)
	}
	db.burnishedCopper.AddCylinderX(0.5*(tankY0+tankY1), 0, fillX0-0.08, fillX1+0.08, 0.18, 0.18, 16)
	db.patinatedBrass.AddCylinderY(0.5*(fillX0+fillX1), 0, tankY1-0.04, tankY1+0.14, 0.055, 0.055, 10)
	dstrAddBrassValve(db, fillX0-0.04, 0.5*(tankY0+tankY1), 0.18, 0.095)

	// Four brass filler nozzles descending above bottles on the belt.
	for i := range 4 {
		nx := fillX0 + 0.12 + (fillX1-fillX0-0.24)*float64(i)/3.0
		db.patinatedBrass.AddCylinderY(nx, 0, beltY+0.34, tankY0, 0.022, 0.018, 8)
		db.patinatedBrass.AddCylinderY(nx, 0, beltY+0.28, beltY+0.34, 0.014, 0.010, 8)
	}

	// 3. Row of amber whisky bottles marching down the conveyor belt.
	bottleCount := 11
	bottleH := 0.30
	for i := range bottleCount {
		bx := -hw + 0.32 + (w-1.10)*float64(i)/float64(bottleCount-1)
		bz := rng.RangeF(-0.04, 0.04)
		dstrAddWhiskyBottle(db, bx, beltY, bz, bottleH)
	}

	// 4. Charred-oak shipping crate at the +X discharge end filled with 6 bottles.
	crateX0 := hw - 0.68
	crateX1 := hw - 0.08
	crateZ0 := -hbD + 0.05
	crateZ1 := hbD - 0.05
	crateH := 0.24
	db.charredOak.AddBox(crateX0, crateX1, beltY, beltY+0.03, crateZ0, crateZ1)
	db.charredOak.AddBox(crateX0, crateX1, beltY, beltY+crateH, crateZ0, crateZ0+0.03)
	db.charredOak.AddBox(crateX0, crateX1, beltY, beltY+crateH, crateZ1-0.03, crateZ1)
	db.charredOak.AddBox(crateX0, crateX0+0.03, beltY, beltY+crateH, crateZ0, crateZ1)
	db.charredOak.AddBox(crateX1-0.03, crateX1, beltY, beltY+crateH, crateZ0, crateZ1)
	for ix := range 3 {
		for iz := range 2 {
			bx := crateX0 + 0.12 + float64(ix)*0.18
			bz := crateZ0 + 0.12 + float64(iz)*(crateZ1-crateZ0-0.24)
			dstrAddWhiskyBottle(db, bx, beltY+0.03, bz, bottleH)
		}
	}

	// 5. Gooseneck industrial cage lamp arched over the filler station.
	lampPts := [][3]float64{
		{0, beltY, -hbD - 0.04},
		{0, h - 0.16, -hbD - 0.04},
		{0, h, -hbD * 0.4},
		{0, h - 0.04, 0.04},
	}
	db.forgedIron.AddTube(lampPts, []float64{0.028, 0.026, 0.024, 0.022}, 8, true)
	dstrAddCageLamp(db, 0, h-0.04, 0.04, 0.85)
	_ = hd
}

// ============================================================================
// Preset 7: tasting-bar
// Craft distillery tasting room bar counter with charred-oak stave paneling,
// brick plinth, brass foot rail, back-bar bottle display shelves, tabletop
// mini copper still, 3 barrel stools, nosing glasses, and twin pendant lamps.
// ============================================================================

func dstrBuildTastingBar(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	hw, hd := w*0.5, d*0.5
	counterH := min(1.12, h*0.48)
	barZ0 := 0.06
	barZ1 := hd - 0.24

	// 1. Aged firebrick toe-kick plinth & charred-oak staved bar counter body.
	db.agedFirebrick.AddBox(-hw+0.10, hw-0.10, 0, 0.16, barZ0+0.04, barZ1-0.04)
	db.charredOak.AddBox(-hw+0.06, hw-0.06, 0.16, counterH-0.07, barZ0, barZ1)
	// Decorative vertical oak stave battens on the +Z front facade.
	staveCount := 10
	for i := range staveCount {
		sx := -hw + 0.16 + (w-0.32)*float64(i)/float64(staveCount-1)
		db.charredOak.AddBox(sx-0.035, sx+0.035, 0.18, counterH-0.08, barZ1-0.01, barZ1+0.03)
	}
	// Thick cantilevered oak bar top with brass edge trim.
	db.charredOak.AddBox(-hw, hw, counterH-0.07, counterH, barZ0-0.08, barZ1+0.14)
	db.patinatedBrass.AddBox(-hw-0.01, hw+0.01, counterH-0.055, counterH-0.015, barZ1+0.13, barZ1+0.155)
	// Brass foot rail along the front of the bar.
	footZ := barZ1 + 0.18
	db.patinatedBrass.AddCylinderX(0.18, footZ, -hw+0.14, hw-0.14, 0.025, 0.025, 10)
	for _, bx := range []float64{-hw + 0.28, 0, hw - 0.28} {
		db.patinatedBrass.AddCylinderZ(bx, 0.18, barZ1-0.02, footZ, 0.020, 0.020, 8)
		db.patinatedBrass.AddCylinderY(bx, footZ, 0, 0.18, 0.020, 0.020, 8)
	}

	// 2. Back-bar oak & forged-iron bottle shelving unit (-Z side).
	backZ0 := -hd + 0.06
	backZ1 := -hd + 0.46
	db.charredOak.AddBox(-hw+0.08, hw-0.08, 0, counterH-0.08, backZ0, backZ1)
	db.charredOak.AddBox(-hw+0.04, hw-0.04, counterH-0.08, counterH-0.02, backZ0-0.02, backZ1+0.04)
	// Iron upright posts supporting 3 bottle shelves + overhead lamp beam.
	for _, px := range []float64{-hw + 0.14, 0, hw - 0.14} {
		db.forgedIron.AddBox(px-0.035, px+0.035, counterH-0.02, h, backZ0+0.04, backZ0+0.11)
		db.forgedIron.AddBox(px-0.035, px+0.035, counterH-0.02, h, backZ1-0.11, backZ1-0.04)
	}
	for s := range 3 {
		sy := counterH + 0.28 + float64(s)*0.34
		if sy > h-0.24 {
			break
		}
		db.charredOak.AddBox(-hw+0.12, hw-0.12, sy-0.03, sy, backZ0+0.04, backZ1-0.04)
		// Display bottles along each shelf.
		for b := range 7 {
			bx := -hw + 0.30 + (w-0.60)*float64(b)/6.0 + rng.RangeF(-0.02, 0.02)
			dstrAddWhiskyBottle(db, bx, sy, 0.5*(backZ0+backZ1), 0.28)
		}
	}

	// 3. Tabletop mini display copper pot still & crystal nosing glasses on the bar counter.
	miniX := -hw * 0.66
	miniZ := 0.5 * (barZ0 + barZ1)
	miniProf := [][2]float64{
		{0.13, counterH},
		{0.16, counterH + 0.08},
		{0.10, counterH + 0.18},
		{0.06, counterH + 0.28},
		{0.03, counterH + 0.36},
	}
	db.burnishedCopper.AddLatheY(miniX, miniZ, miniProf, 14)
	db.burnishedCopper.AddTube(
		[][3]float64{
			{miniX, counterH + 0.35, miniZ},
			{miniX + 0.06, counterH + 0.42, miniZ},
			{miniX + 0.18, counterH + 0.34, miniZ},
		},
		[]float64{0.028, 0.022, 0.016}, 8, true,
	)

	// Three tasting flights (nosing glass + bottle) along the counter.
	for i := range 3 {
		gx := -hw*0.18 + float64(i)*hw*0.42
		dstrAddNosingGlass(db, gx, counterH, barZ1-0.08, 0.15)
		dstrAddNosingGlass(db, gx+0.13, counterH, barZ1-0.06, 0.15)
		dstrAddWhiskyBottle(db, gx-0.14, counterH, barZ0+0.12, 0.30)
	}

	// 4. Three barrel-stave bar stools with forged-iron foot rings in front of the bar.
	stoolZ := hd + 0.18
	stoolH := counterH * 0.68
	for i := range 3 {
		sx := -hw*0.62 + float64(i)*hw*0.62
		db.charredOak.AddCylinderY(sx, stoolZ, stoolH-0.05, stoolH, 0.19, 0.19, 14)
		db.forgedIron.AddRingY(sx, stoolZ, stoolH*0.36, stoolH*0.40, 0.15, 0.175, 14)
		for leg := range 4 {
			a := float64(leg)*math.Pi*0.5 + math.Pi*0.25
			db.charredOak.AddBeam(
				[3]float64{sx + 0.19*math.Cos(a), 0, stoolZ + 0.19*math.Sin(a)},
				[3]float64{sx + 0.13*math.Cos(a), stoolH - 0.04, stoolZ + 0.13*math.Sin(a)},
				0.042, 0.042,
			)
		}
	}

	// 5. Overhead iron pendant beam carrying twin glowing industrial cage lamps over the bar.
	beamZ := 0.5 * (barZ0 + barZ1)
	db.forgedIron.AddBox(-hw+0.12, hw-0.12, h-0.07, h, beamZ-0.04, beamZ+0.04)
	for _, px := range []float64{-hw + 0.16, hw - 0.16} {
		db.forgedIron.AddBeam([3]float64{px, h - 0.04, backZ1 - 0.08}, [3]float64{px, h - 0.04, beamZ}, 0.05, 0.05)
	}
	dstrAddCageLamp(db, -hw*0.42, h-0.06, beamZ, 0.90)
	dstrAddCageLamp(db, hw*0.42, h-0.06, beamZ, 0.90)
}

// ============================================================================
// Preset 8: stillhouse-hall
// Complete composed craft distillery hall: aged firebrick stillhouse floor,
// cutaway masonry walls with arched translucent windows, oak roof trusses,
// twin swan-neck copper pot stills on brick hearths, overhead copper lyne-arm
// piping, worm condenser, central brass spirit safe, mash tun, oak barrel rick,
// and glowing overhead industrial cage lamps.
// ============================================================================

func dstrBuildStillhouseHall(db *dstrBuilders, w, d, h float64, rng *dstrRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.24
	wallT := 0.34
	eaveY := h * 0.76

	// 1. Grounded aged-firebrick stillhouse floor slab & recessed drainage grate channel.
	db.agedFirebrick.AddBox(-hw, hw, 0, floorH, -hd, hd)
	db.castGrate.AddBox(-hw*0.86, hw*0.86, floorH-0.02, floorH+0.015, 0.65, 0.95)

	// 2. Cutaway firebrick rear wall (-Z) and left side wall (-X) with arched windows.
	// Front (+Z) and right (+X) remain open so the interior copper stills are clearly framed.
	rearZ0, rearZ1 := -hd, -hd+wallT
	db.agedFirebrick.AddBox(-hw, hw, floorH, eaveY, rearZ0, rearZ1)
	// Rear arched clerestory windows (3 bays) with iron mullions and translucent spirit_glass.
	winY0 := floorH + (eaveY-floorH)*0.34
	winY1 := floorH + (eaveY-floorH)*0.82
	for i := range 3 {
		wx := -hw*0.56 + hw*0.56*float64(i)
		db.forgedIron.AddBox(wx-0.78, wx+0.78, winY0-0.06, winY1+0.06, rearZ1-0.04, rearZ1+0.08)
		db.spiritGlass.AddBox(wx-0.70, wx+0.70, winY0, winY1, rearZ1-0.01, rearZ1+0.05)
		db.forgedIron.AddBox(wx-0.03, wx+0.03, winY0, winY1, rearZ1+0.02, rearZ1+0.08)
		db.forgedIron.AddBox(wx-0.70, wx+0.70, 0.5*(winY0+winY1)-0.03, 0.5*(winY0+winY1)+0.03, rearZ1+0.02, rearZ1+0.08)
	}

	// Left firebrick wall (-X) with brick pilasters.
	db.agedFirebrick.AddBox(-hw, -hw+wallT, floorH, eaveY, -hd, hd)
	// Right-side masonry corner piers (+X) to anchor the open-sided oak roof trusses.
	for _, pz := range []float64{-hd + 0.32, 0, hd - 0.32} {
		db.agedFirebrick.AddBox(hw-0.46, hw, floorH, eaveY, pz-0.28, pz+0.28)
		db.charredOak.AddBox(hw-0.40, hw-0.06, eaveY-0.12, eaveY+0.06, pz-0.24, pz+0.24)
	}

	// 3. Heavy charred-oak king-post roof trusses & ridge purlin spanning the hall.
	trussZs := []float64{-hd + 0.36, -hd * 0.32, hd * 0.32, hd - 0.36}
	for _, tz := range trussZs {
		// Tie beam.
		db.charredOak.AddBox(-hw+0.12, hw-0.12, eaveY-0.16, eaveY+0.06, tz-0.11, tz+0.11)
		// Twin pitched rafters meeting at the ridge.
		db.charredOak.AddBeam([3]float64{-hw, eaveY, tz}, [3]float64{0, h, tz}, 0.18, 0.22)
		db.charredOak.AddBeam([3]float64{hw, eaveY, tz}, [3]float64{0, h, tz}, 0.18, 0.22)
		// King post & diagonal struts.
		db.charredOak.AddBox(-0.10, 0.10, eaveY, h-0.08, tz-0.09, tz+0.09)
		db.charredOak.AddBeam([3]float64{0, eaveY + 0.12, tz}, [3]float64{-hw * 0.45, 0.5 * (eaveY + h), tz}, 0.12, 0.14)
		db.charredOak.AddBeam([3]float64{0, eaveY + 0.12, tz}, [3]float64{hw * 0.45, 0.5 * (eaveY + h), tz}, 0.12, 0.14)
		// Iron truss tie-plate at the king-post foot.
		db.forgedIron.AddBox(-0.16, 0.16, eaveY-0.18, eaveY+0.18, tz-0.13, tz+0.13)
	}
	// Longitudinal oak ridge beam & eave wall plates.
	db.charredOak.AddBox(-0.14, 0.14, h-0.18, h+0.06, -hd, hd)
	db.charredOak.AddBox(-hw+0.06, -hw+0.34, eaveY-0.14, eaveY+0.08, -hd, hd)
	db.charredOak.AddBox(hw-0.34, hw-0.06, eaveY-0.14, eaveY+0.08, -hd, hd)

	// Helper to compose sub-presets onto the stillhouse floor.
	place := func(ox, oy, oz float64, build func(sub *dstrBuilders)) {
		var sub dstrBuilders
		build(&sub)
		dstrMergeSub(db, &sub, ox, oy, oz)
	}

	// 4. Twin hero swan-neck copper pot stills seated along the rear masonry bay.
	stillH := min(4.3, eaveY-floorH-0.35)
	place(-hw*0.24, floorH, -hd*0.42, func(sub *dstrBuilders) {
		dstrBuildCopperStill(sub, 2.35, 2.20, stillH, rng)
	})
	place(hw*0.18, floorH, -hd*0.42, func(sub *dstrBuilders) {
		dstrBuildCopperStill(sub, 2.35, 2.20, stillH, rng)
	})

	// 5. Worm condenser tub at the rear-right receiving the overhead copper lyne-arm pipes.
	condX := hw * 0.64
	condZ := -hd * 0.40
	place(condX, floorH, condZ, func(sub *dstrBuilders) {
		dstrBuildWormCondenser(sub, 2.0, 2.0, min(3.1, stillH*0.76), rng)
	})

	// Overhead copper transfer manifold linking both stills to the worm condenser and spirit safe.
	pipeY := floorH + stillH*0.64
	db.burnishedCopper.AddTube(
		[][3]float64{
			{-hw*0.24 + 0.95, pipeY, -hd * 0.42},
			{hw*0.18 + 0.95, pipeY - 0.08, -hd * 0.42},
			{condX - 0.88, pipeY - 0.14, condZ},
		},
		[]float64{0.072, 0.072, 0.068}, 12, true,
	)

	// 6. Central brass-and-glass spirit safe standing in the front-center inspection aisle.
	safeX := 0.20
	safeZ := hd * 0.24
	place(safeX, floorH, safeZ, func(sub *dstrBuilders) {
		dstrBuildSpiritSafe(sub, 1.75, 1.05, 2.05, rng)
	})
	// Copper spirit line running along the floor grate from the worm condenser to the spirit safe.
	db.burnishedCopper.AddTube(
		[][3]float64{
			{condX, floorH + 0.72, condZ + 0.80},
			{condX, floorH + 0.16, safeZ - 0.65},
			{safeX, floorH + 0.16, safeZ - 0.65},
			{safeX, floorH + 0.85, safeZ - 0.56},
		},
		[]float64{0.036, 0.036, 0.036, 0.034}, 10, true,
	)

	// 7. Mash tun vat on the left bay (-X, +Z).
	place(-hw*0.64, floorH, hd*0.22, func(sub *dstrBuilders) {
		dstrBuildMashTun(sub, 2.55, 2.35, 2.35, rng)
	})

	// 8. Multi-tier oak barrel rick on the right bay (+X, +Z).
	place(hw*0.56, floorH, hd*0.44, func(sub *dstrBuilders) {
		dstrBuildBarrelRick(sub, 3.1, 1.65, 2.75, rng)
	})

	// 9. Warm industrial pendant cage lamps suspended from the central roof trusses.
	for _, lx := range []float64{-hw * 0.34, 0, hw * 0.34} {
		db.forgedIron.AddCylinderY(lx, 0, eaveY-0.82, eaveY-0.14, 0.02, 0.02, 8)
		dstrAddCageLamp(db, lx, eaveY-0.82, 0, 1.15)
	}
}
