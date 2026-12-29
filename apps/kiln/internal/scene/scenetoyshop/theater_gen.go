package scenetoyshop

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

// Supported procedural theater, concert stage, and vintage cinema prop presets for BuildTheater.
const (
	TheaterTypeProsceniumStage = "proscenium-stage"
	TheaterTypeVelvetSeats     = "velvet-seats"
	TheaterTypeSpotlightRig    = "spotlight-rig"
	TheaterTypeTicketMarquee   = "ticket-marquee"
	TheaterTypeOrchestraStand  = "orchestra-stand"
	TheaterTypeProjectorBooth  = "projector-booth"
	TheaterTypeVelvetCurtain   = "velvet-curtain"
	TheaterTypeGrandAuditorium = "grand-auditorium"
)

// Supported visual styles for procedural theater and cinema assets.
const (
	TheaterStyleOperaCrimson = "opera-crimson"
	TheaterStyleArtDecoGold  = "art-deco-gold"
	TheaterStyleIndieNoir    = "indie-noir"
	TheaterStyleConcertNeon  = "concert-neon"
)

// Defaults for procedural theater generation.
const (
	DefaultTheaterType  = TheaterTypeProsceniumStage
	DefaultTheaterStyle = TheaterStyleOperaCrimson
	DefaultTheaterSeed  = int64(1)
)

// TheaterTypes returns all 8 supported theater presets in canonical order.
func TheaterTypes() []string {
	return []string{
		TheaterTypeProsceniumStage,
		TheaterTypeVelvetSeats,
		TheaterTypeSpotlightRig,
		TheaterTypeTicketMarquee,
		TheaterTypeOrchestraStand,
		TheaterTypeProjectorBooth,
		TheaterTypeVelvetCurtain,
		TheaterTypeGrandAuditorium,
	}
}

// TheaterStyles returns all 4 supported theater material styles in canonical order.
func TheaterStyles() []string {
	return []string{
		TheaterStyleOperaCrimson,
		TheaterStyleArtDecoGold,
		TheaterStyleIndieNoir,
		TheaterStyleConcertNeon,
	}
}

// TheaterOptions configures procedural theater, concert stage, and vintage cinema prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type TheaterOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// TheaterReport summarizes a generated procedural theater or cinema asset.
type TheaterReport struct {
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

type thtrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func thtrDefaultDims(preset string) (thtrDefaults, bool) {
	switch preset {
	case TheaterTypeProsceniumStage:
		return thtrDefaults{Width: 8.40, Depth: 4.80, Height: 5.40}, true
	case TheaterTypeVelvetSeats:
		return thtrDefaults{Width: 3.40, Depth: 1.15, Height: 1.18}, true
	case TheaterTypeSpotlightRig:
		return thtrDefaults{Width: 5.60, Depth: 1.40, Height: 4.40}, true
	case TheaterTypeTicketMarquee:
		return thtrDefaults{Width: 4.80, Depth: 2.30, Height: 3.80}, true
	case TheaterTypeOrchestraStand:
		return thtrDefaults{Width: 3.60, Depth: 2.20, Height: 1.55}, true
	case TheaterTypeProjectorBooth:
		return thtrDefaults{Width: 1.10, Depth: 1.65, Height: 1.85}, true
	case TheaterTypeVelvetCurtain:
		return thtrDefaults{Width: 5.20, Depth: 0.72, Height: 3.90}, true
	case TheaterTypeGrandAuditorium:
		return thtrDefaults{Width: 11.20, Depth: 12.60, Height: 5.60}, true
	default:
		return thtrDefaults{}, false
	}
}

type thtrStylePalette struct {
	velvet     math3d.Vec4
	velvetTrim math3d.Vec4
	hardwood   math3d.Vec4
	gilded     math3d.Vec4
	trussSteel math3d.Vec4
	brass      math3d.Vec4
	sheetIvory math3d.Vec4
	darkWalnut math3d.Vec4
	lensGlass  math3d.Vec4
	bulbBase   math3d.Vec4
	bulbEmit   math3d.Vec3
	accentBase math3d.Vec4
	accentEmit math3d.Vec3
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

func thtrResolveStyle(style string) (string, thtrStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultTheaterStyle
	}
	switch s {
	case TheaterStyleOperaCrimson:
		return s, thtrStylePalette{
			velvet:     math3d.Vec4{X: 0.56, Y: 0.05, Z: 0.08, W: 1.0},
			velvetTrim: math3d.Vec4{X: 0.34, Y: 0.04, Z: 0.06, W: 1.0},
			hardwood:   math3d.Vec4{X: 0.44, Y: 0.24, Z: 0.12, W: 1.0},
			gilded:     math3d.Vec4{X: 0.86, Y: 0.67, Z: 0.25, W: 1.0},
			trussSteel: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.14, W: 1.0},
			brass:      math3d.Vec4{X: 0.90, Y: 0.72, Z: 0.28, W: 1.0},
			sheetIvory: math3d.Vec4{X: 0.94, Y: 0.90, Z: 0.80, W: 1.0},
			darkWalnut: math3d.Vec4{X: 0.22, Y: 0.12, Z: 0.07, W: 1.0},
			lensGlass:  math3d.Vec4{X: 0.78, Y: 0.86, Z: 0.92, W: 1.0},
			bulbBase:   math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.54, W: 1.0},
			bulbEmit:   math3d.Vec3{X: 3.10, Y: 2.15, Z: 0.75},
			accentBase: math3d.Vec4{X: 1.00, Y: 0.72, Z: 0.38, W: 1.0},
			accentEmit: math3d.Vec3{X: 2.50, Y: 1.40, Z: 0.45},
			skyZenith:  "#14090c",
			skyHorizon: "#3b171b",
			skyGround:  "#180b0b",
			ambientHex: "#7c5646",
			fogHex:     "#241013",
			keyHex:     "#ffd394",
			rimHex:     "#ff9f6e",
			pointHex:   "#ffbe5c",
			ambInt:     0.34,
			iblInt:     0.38,
			keyInt:     2.10,
			rimInt:     0.72,
			pointInt:   3.20,
			fogDensity: 0.012,
			exposure:   1.06,
		}, nil
	case TheaterStyleArtDecoGold:
		return s, thtrStylePalette{
			velvet:     math3d.Vec4{X: 0.08, Y: 0.24, Z: 0.34, W: 1.0},
			velvetTrim: math3d.Vec4{X: 0.05, Y: 0.15, Z: 0.23, W: 1.0},
			hardwood:   math3d.Vec4{X: 0.32, Y: 0.19, Z: 0.11, W: 1.0},
			gilded:     math3d.Vec4{X: 0.92, Y: 0.79, Z: 0.42, W: 1.0},
			trussSteel: math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.14, W: 1.0},
			brass:      math3d.Vec4{X: 0.94, Y: 0.81, Z: 0.44, W: 1.0},
			sheetIvory: math3d.Vec4{X: 0.96, Y: 0.93, Z: 0.84, W: 1.0},
			darkWalnut: math3d.Vec4{X: 0.16, Y: 0.11, Z: 0.08, W: 1.0},
			lensGlass:  math3d.Vec4{X: 0.76, Y: 0.90, Z: 0.92, W: 1.0},
			bulbBase:   math3d.Vec4{X: 1.00, Y: 0.94, Z: 0.70, W: 1.0},
			bulbEmit:   math3d.Vec3{X: 2.95, Y: 2.45, Z: 1.20},
			accentBase: math3d.Vec4{X: 0.46, Y: 0.92, Z: 0.86, W: 1.0},
			accentEmit: math3d.Vec3{X: 0.85, Y: 2.35, Z: 2.15},
			skyZenith:  "#09131c",
			skyHorizon: "#233642",
			skyGround:  "#121417",
			ambientHex: "#7b7460",
			fogHex:     "#15222b",
			keyHex:     "#ffe3ad",
			rimHex:     "#6cd4cc",
			pointHex:   "#ffd27a",
			ambInt:     0.36,
			iblInt:     0.44,
			keyInt:     2.20,
			rimInt:     0.78,
			pointInt:   3.00,
			fogDensity: 0.011,
			exposure:   1.05,
		}, nil
	case TheaterStyleIndieNoir:
		return s, thtrStylePalette{
			velvet:     math3d.Vec4{X: 0.24, Y: 0.10, Z: 0.12, W: 1.0},
			velvetTrim: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.15, W: 1.0},
			hardwood:   math3d.Vec4{X: 0.25, Y: 0.22, Z: 0.19, W: 1.0},
			gilded:     math3d.Vec4{X: 0.56, Y: 0.54, Z: 0.50, W: 1.0},
			trussSteel: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0},
			brass:      math3d.Vec4{X: 0.62, Y: 0.56, Z: 0.38, W: 1.0},
			sheetIvory: math3d.Vec4{X: 0.86, Y: 0.85, Z: 0.81, W: 1.0},
			darkWalnut: math3d.Vec4{X: 0.11, Y: 0.10, Z: 0.11, W: 1.0},
			lensGlass:  math3d.Vec4{X: 0.72, Y: 0.82, Z: 0.90, W: 1.0},
			bulbBase:   math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.88, W: 1.0},
			bulbEmit:   math3d.Vec3{X: 2.45, Y: 2.45, Z: 2.15},
			accentBase: math3d.Vec4{X: 0.55, Y: 0.82, Z: 0.98, W: 1.0},
			accentEmit: math3d.Vec3{X: 1.10, Y: 1.95, Z: 2.75},
			skyZenith:  "#07080d",
			skyHorizon: "#1c222d",
			skyGround:  "#0b0c10",
			ambientHex: "#555d6b",
			fogHex:     "#131720",
			keyHex:     "#dce6f5",
			rimHex:     "#7aa4cc",
			pointHex:   "#e8e4cf",
			ambInt:     0.26,
			iblInt:     0.30,
			keyInt:     1.85,
			rimInt:     0.86,
			pointInt:   2.65,
			fogDensity: 0.016,
			exposure:   1.02,
		}, nil
	case TheaterStyleConcertNeon:
		return s, thtrStylePalette{
			velvet:     math3d.Vec4{X: 0.22, Y: 0.06, Z: 0.36, W: 1.0},
			velvetTrim: math3d.Vec4{X: 0.11, Y: 0.05, Z: 0.22, W: 1.0},
			hardwood:   math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.18, W: 1.0},
			gilded:     math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.56, W: 1.0},
			trussSteel: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.14, W: 1.0},
			brass:      math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.88, W: 1.0},
			sheetIvory: math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.98, W: 1.0},
			darkWalnut: math3d.Vec4{X: 0.08, Y: 0.07, Z: 0.12, W: 1.0},
			lensGlass:  math3d.Vec4{X: 0.48, Y: 0.86, Z: 0.98, W: 1.0},
			bulbBase:   math3d.Vec4{X: 1.00, Y: 0.28, Z: 0.78, W: 1.0},
			bulbEmit:   math3d.Vec3{X: 3.50, Y: 0.60, Z: 2.40},
			accentBase: math3d.Vec4{X: 0.28, Y: 0.94, Z: 1.00, W: 1.0},
			accentEmit: math3d.Vec3{X: 0.55, Y: 2.95, Z: 3.60},
			skyZenith:  "#060514",
			skyHorizon: "#1e0d36",
			skyGround:  "#090612",
			ambientHex: "#514174",
			fogHex:     "#140b24",
			keyHex:     "#a4beff",
			rimHex:     "#ff4cc6",
			pointHex:   "#38e8ff",
			ambInt:     0.28,
			iblInt:     0.34,
			keyInt:     1.90,
			rimInt:     0.95,
			pointInt:   3.40,
			fogDensity: 0.015,
			exposure:   1.08,
		}, nil
	default:
		return "", thtrStylePalette{}, fmt.Errorf("scene: unsupported theater style %q (want one of: %s)", style, strings.Join(TheaterStyles(), ", "))
	}
}

type thtrResolvedOpts struct {
	preset  string
	style   string
	palette thtrStylePalette
	width   float64
	depth   float64
	height  float64
	defDims thtrDefaults
	seed    int64
}

func thtrResolveOptions(opts TheaterOptions) (thtrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultTheaterType
	}
	defs, ok := thtrDefaultDims(preset)
	if !ok {
		return thtrResolvedOpts{}, fmt.Errorf("scene: unsupported theater type %q (want one of: %s)", opts.Type, strings.Join(TheaterTypes(), ", "))
	}

	style, pal, err := thtrResolveStyle(opts.Style)
	if err != nil {
		return thtrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !thtrIsPosFinite(w) {
		return thtrResolvedOpts{}, fmt.Errorf("scene: theater width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !thtrIsPosFinite(d) {
		return thtrResolvedOpts{}, fmt.Errorf("scene: theater depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !thtrIsPosFinite(h) {
		return thtrResolvedOpts{}, fmt.Errorf("scene: theater height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTheaterSeed
	}

	return thtrResolvedOpts{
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

func thtrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// thtrRNG is a deterministic xorshift64* PRNG for theater prop variations.
type thtrRNG struct {
	state uint64
}

func thtrNewRNG(seed int64) *thtrRNG {
	s := uint64(seed) ^ 0x5448454154455231
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &thtrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *thtrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *thtrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *thtrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// thtrMeshBuilder accumulates geometry for one PBR material slot.
type thtrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type thtrBuilderSet struct {
	velvet     thtrMeshBuilder
	velvetTrim thtrMeshBuilder
	hardwood   thtrMeshBuilder
	gilded     thtrMeshBuilder
	trussSteel thtrMeshBuilder
	brass      thtrMeshBuilder
	sheetIvory thtrMeshBuilder
	darkWalnut thtrMeshBuilder
	lensGlass  thtrMeshBuilder
	bulbGlow   thtrMeshBuilder
	accentGlow thtrMeshBuilder
}

func thtrAllBuilders(bs *thtrBuilderSet) []*thtrMeshBuilder {
	return []*thtrMeshBuilder{
		&bs.velvet,
		&bs.velvetTrim,
		&bs.hardwood,
		&bs.gilded,
		&bs.trussSteel,
		&bs.brass,
		&bs.sheetIvory,
		&bs.darkWalnut,
		&bs.lensGlass,
		&bs.bulbGlow,
		&bs.accentGlow,
	}
}

func thtrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func thtrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func thtrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func thtrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func thtrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func thtrVecNorm(a [3]float64) [3]float64 {
	l := thtrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func thtrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func thtrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thtrToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func thtrPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := thtrVecNorm(thtrVecCross(up, dir))
	v := thtrVecNorm(thtrVecCross(dir, u))
	return u, v
}

func (b *thtrMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := thtrVecCross(thtrVecSub(c, a), thtrVecSub(d, a))
	if thtrVecLen(cr) < 1e-12 {
		return
	}
	nv := thtrToVec3(thtrVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, thtrToVec3(a), thtrToVec3(c), thtrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *thtrMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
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

func (b *thtrMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = thtrVecAdd(thtrRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *thtrMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := thtrVecSub(p1, p0)
	length := thtrVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := thtrVecScale(axis, 1.0/length)
	u, v := thtrPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := thtrVecAdd(thtrVecScale(u, ca), thtrVecScale(v, sa))
		ring0[i] = thtrVecAdd(p0, thtrVecScale(radial, r0))
		ring1[i] = thtrVecAdd(p1, thtrVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		if r0 > 1e-6 {
			b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		}
		if r1 > 1e-6 {
			b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		}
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

// addTubeInside adds the inner side of a tube from p0 to p1 that is open at both ends.
func (b *thtrMeshBuilder) addTubeInside(p0, p1 [3]float64, r0, r1 float64, segs int) {
	firstVertex, firstIndex := len(b.Nrm), len(b.Idx)
	b.AddCylinderBetween(p0, p1, r0, r1, segs, false, false)
	for i := firstVertex; i < len(b.Nrm); i++ {
		b.Nrm[i] = b.Nrm[i].Scale(-1)
	}
	for i := firstIndex; i+2 < len(b.Idx); i += 3 {
		b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
	}
}

func (b *thtrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		phi := math.Pi * float64(lat) / float64(latSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[lat] = make([][3]float64, lonSegs)
		for lon := 0; lon < lonSegs; lon++ {
			theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			st, ct := math.Sin(theta), math.Cos(theta)
			grid[lat][lon] = [3]float64{
				center[0] + rx*sp*ct,
				center[1] + ry*cp,
				center[2] + rz*sp*st,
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
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *thtrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 4 {
		minSegs = 4
	}
	grid := make([][][3]float64, majSegs)
	for i := 0; i < majSegs; i++ {
		u := 2.0 * math.Pi * float64(i) / float64(majSegs)
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			local := [3]float64{rr * cu, minorR * sv, rr * su}
			grid[i][j] = thtrVecAdd(thtrRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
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

func (b *thtrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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

func thtrSetBoundsY(bs *thtrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range thtrAllBuilders(bs) {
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

// thtrAddPleatedCurtain builds a double-sided sinusoidal pleated velvet drapery panel
// between x0 and x1, yBottom and yTop, centered around z0, with optional parted tieback curve.
func thtrAddPleatedCurtain(b *thtrMeshBuilder, x0, x1, yBot, yTop, z0, pleatAmp, thickness float64, pleats, cols, rows int, pullDir float64, phase float64) {
	if cols < 6 {
		cols = 6
	}
	if rows < 4 {
		rows = 4
	}
	spanX := x1 - x0
	spanY := yTop - yBot
	halfT := thickness * 0.5

	front := make([][][3]float64, rows+1)
	back := make([][][3]float64, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows) // 0 = bottom, 1 = top
		y := yBot + spanY*v
		// Tieback gather pulls inner edge outward near mid-height when pullDir != 0.
		gather := 0.0
		if pullDir != 0 {
			bell := math.Sin(v * math.Pi)
			gather = pullDir * 0.34 * spanX * math.Pow(bell, 1.35) * (1.0 - v*0.25)
		}
		front[r] = make([][3]float64, cols+1)
		back[r] = make([][3]float64, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols)
			// Inner edge moves most when pulled back.
			edgeWeight := u
			if pullDir < 0 {
				edgeWeight = 1.0 - u
			}
			x := x0 + spanX*u + gather*edgeWeight
			wave := math.Sin(u*float64(pleats)*2.0*math.Pi + phase)
			// Pleats deepen slightly toward bottom hem.
			amp := pleatAmp * (0.72 + 0.36*(1.0-v))
			z := z0 + wave*amp
			front[r][c] = [3]float64{x, y, z + halfT}
			back[r][c] = [3]float64{x, y, z - halfT}
		}
	}

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			b.AddQuad(front[r][c], front[r][c+1], front[r+1][c+1], front[r+1][c], 1.0/float64(cols), 1.0/float64(rows))
			b.AddQuad(back[r][c+1], back[r][c], back[r+1][c], back[r+1][c+1], 1.0/float64(cols), 1.0/float64(rows))
		}
	}
	// Stitch left, right, bottom, and top edges to keep the drapery solid.
	for r := 0; r < rows; r++ {
		b.AddQuad(back[r][0], front[r][0], front[r+1][0], back[r+1][0], thickness, 1.0/float64(rows))
		b.AddQuad(front[r][cols], back[r][cols], back[r+1][cols], front[r+1][cols], thickness, 1.0/float64(rows))
	}
	for c := 0; c < cols; c++ {
		b.AddQuad(back[0][c], back[0][c+1], front[0][c+1], front[0][c], 1.0/float64(cols), thickness)
		b.AddQuad(front[rows][c], front[rows][c+1], back[rows][c+1], back[rows][c], 1.0/float64(cols), thickness)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: proscenium-stage
// Raised hardwood stage deck with carved gilded proscenium arch, parted pleated
// velvet curtains, valance swag, and recessed footlights along the front apron.
// -----------------------------------------------------------------------------
func thtrBuildProsceniumStage(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	deckH := h * 0.165
	deckZ := oz
	deckFrontZ := oz + d*0.50
	deckBackZ := oz - d*0.50

	// Dark walnut stage base plinth & recessed apron kickplate.
	bs.darkWalnut.AddBox([3]float64{ox, deckH * 0.45, deckZ - d*0.03}, [3]float64{w * 0.96, deckH * 0.90, d * 0.90}, 0, 0, 0)
	// Front apron curved/faceted fascia trim.
	bs.gilded.AddBox([3]float64{ox, deckH * 0.12, deckFrontZ - 0.14}, [3]float64{w * 0.98, deckH * 0.14, 0.12}, 0, 0, 0)
	bs.gilded.AddBox([3]float64{ox, deckH * 0.84, deckFrontZ - 0.10}, [3]float64{w * 0.99, deckH * 0.10, 0.10}, 0, 0, 0)

	// Hardwood stage deck planks with subtle plank seams.
	plankCount := 12
	plankD := (d * 0.96) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := deckBackZ + d*0.02 + (float64(i)+0.5)*plankD
		bs.hardwood.AddBox([3]float64{ox, deckH - 0.045, pz}, [3]float64{w * 0.99, 0.09, plankD * 0.94}, 0, 0, 0)
	}

	// Side stage steps on left and right of front apron.
	for _, side := range []float64{-1, 1} {
		sx := ox + side*(w*0.44)
		for st := 0; st < 3; st++ {
			sh := deckH * float64(st+1) / 3.0
			sz := deckFrontZ + 0.22 - float64(st)*0.22
			bs.hardwood.AddBox([3]float64{sx, sh * 0.5, sz}, [3]float64{0.82, sh, 0.24}, 0, 0, 0)
			bs.brass.AddBox([3]float64{sx, sh + 0.008, sz + 0.11}, [3]float64{0.82, 0.016, 0.025}, 0, 0, 0)
		}
	}

	// Recessed footlight troughs and glowing bulbs along the front apron edge.
	footCount := 9
	footSpan := w * 0.72
	for i := 0; i < footCount; i++ {
		t := float64(i) / float64(footCount-1)
		fx := ox - footSpan*0.5 + t*footSpan
		fz := deckFrontZ - 0.18
		// Hooded brass reflector shell.
		bs.brass.AddBox([3]float64{fx, deckH + 0.055, fz + 0.045}, [3]float64{0.22, 0.11, 0.03}, -0.35, 0, 0)
		bs.trussSteel.AddBox([3]float64{fx, deckH + 0.02, fz}, [3]float64{0.20, 0.04, 0.14}, 0, 0, 0)
		// Glowing warm footlight bulb.
		bs.bulbGlow.AddSphere([3]float64{fx, deckH + 0.065, fz - 0.01}, 0.052, 0.045, 0.045, 6, 8)
	}

	// Proscenium arch structure positioned slightly back from the apron.
	archZ := oz + d*0.24
	openW := w * 0.68
	pilasterW := (w - openW) * 0.5
	archSpringY := deckH + (h-deckH)*0.68
	archTopY := h - 0.28

	// Left and right fluted gilded proscenium pilasters.
	for _, side := range []float64{-1, 1} {
		px := ox + side*(openW*0.5+pilasterW*0.5)
		// Plinth base.
		bs.darkWalnut.AddBox([3]float64{px, deckH + 0.24, archZ}, [3]float64{pilasterW * 1.06, 0.48, 0.66}, 0, 0, 0)
		bs.gilded.AddBox([3]float64{px, deckH + 0.50, archZ}, [3]float64{pilasterW * 1.12, 0.10, 0.72}, 0, 0, 0)
		// Main shaft.
		shaftH := archSpringY - (deckH + 0.55)
		bs.gilded.AddBox([3]float64{px, deckH + 0.55 + shaftH*0.5, archZ}, [3]float64{pilasterW * 0.90, shaftH, 0.56}, 0, 0, 0)
		// Vertical decorative flutes on front face.
		for fl := -1; fl <= 1; fl++ {
			fx := px + float64(fl)*pilasterW*0.24
			bs.brass.AddCylinderBetween(
				[3]float64{fx, deckH + 0.62, archZ + 0.28},
				[3]float64{fx, archSpringY - 0.12, archZ + 0.28},
				0.045, 0.045, 8, true, true,
			)
		}
		// Ornate capital cornice.
		bs.gilded.AddBox([3]float64{px, archSpringY + 0.06, archZ}, [3]float64{pilasterW * 1.16, 0.16, 0.74}, 0, 0, 0)
		bs.brass.AddBox([3]float64{px, archSpringY + 0.18, archZ}, [3]float64{pilasterW * 1.24, 0.09, 0.80}, 0, 0, 0)
	}

	// Curved gilded proscenium arch segments + stepped entablature header.
	archSegs := 14
	archRx := openW * 0.54
	archRy := (archTopY - archSpringY) * 0.86
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		tm := 0.5 * (t0 + t1)
		ang := math.Pi * (1.0 - tm)
		segLen := math.Pi * archRx / float64(archSegs) * 1.12
		ax := ox + math.Cos(ang)*archRx
		ay := archSpringY + math.Sin(ang)*archRy
		bs.gilded.AddBox([3]float64{ax, ay, archZ}, [3]float64{segLen, 0.34, 0.60}, 0, 0, ang-math.Pi*0.5)
		bs.brass.AddBox([3]float64{ax, ay, archZ + 0.28}, [3]float64{segLen * 0.92, 0.12, 0.10}, 0, 0, ang-math.Pi*0.5)
	}
	// Entablature spandrel beam & grand crest medallion at center keystone.
	bs.gilded.AddBox([3]float64{ox, archTopY + 0.06, archZ}, [3]float64{w * 1.02, 0.32, 0.74}, 0, 0, 0)
	bs.brass.AddBox([3]float64{ox, archTopY + 0.24, archZ + 0.02}, [3]float64{w * 1.06, 0.10, 0.82}, 0, 0, 0)
	// Keystone crest & glowing theater emblem.
	bs.brass.AddBox([3]float64{ox, archTopY + 0.02, archZ + 0.38}, [3]float64{0.72, 0.64, 0.18}, 0, 0, 0)
	bs.accentGlow.AddSphere([3]float64{ox, archTopY + 0.04, archZ + 0.48}, 0.16, 0.16, 0.08, 6, 10)

	// Parted pleated velvet main curtains just behind the proscenium arch.
	curtainZ := archZ - 0.42
	curtainTop := archSpringY + archRy*0.65
	phaseL := rng.RangeF(0, 1.5)
	phaseR := rng.RangeF(0, 1.5)
	// Left parted wing curtain.
	thtrAddPleatedCurtain(&bs.velvet, ox-openW*0.52, ox-openW*0.14, deckH+0.02, curtainTop, curtainZ, 0.11, 0.05, 6, 18, 10, -1.0, phaseL)
	// Right parted wing curtain.
	thtrAddPleatedCurtain(&bs.velvet, ox+openW*0.14, ox+openW*0.52, deckH+0.02, curtainTop, curtainZ, 0.11, 0.05, 6, 18, 10, 1.0, phaseR)
	// Gold tieback cords cinching each side curtain.
	tieY := deckH + (curtainTop-deckH)*0.42
	for _, side := range []float64{-1, 1} {
		tx := ox + side*(openW*0.40)
		bs.brass.AddTorus([3]float64{tx, tieY, curtainZ}, 0.22, 0.032, 12, 6, 0.25, 0, side*0.35)
	}
	// Overhead velvet grand valance pelmet & gold fringe trim.
	valBot := curtainTop - 0.56
	thtrAddPleatedCurtain(&bs.velvetTrim, ox-openW*0.52, ox+openW*0.52, valBot, curtainTop+0.08, curtainZ+0.12, 0.06, 0.04, 12, 24, 4, 0, 0.2)
	bs.brass.AddBox([3]float64{ox, valBot - 0.02, curtainZ + 0.14}, [3]float64{openW * 1.04, 0.05, 0.06}, 0, 0, 0)

	// Rear stage cyclorama backdrop drape & side masking wings.
	backZ := deckBackZ + 0.30
	thtrAddPleatedCurtain(&bs.velvetTrim, ox-w*0.44, ox+w*0.44, deckH+0.02, archSpringY+0.45, backZ, 0.08, 0.04, 10, 20, 6, 0, 0.6)
	bs.trussSteel.AddCylinderBetween([3]float64{ox - w*0.46, archSpringY + 0.52, backZ}, [3]float64{ox + w*0.46, archSpringY + 0.52, backZ}, 0.04, 0.04, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 2: velvet-seats
// Tiered row of 5 folding plush theater seats with gilded cast-iron side
// standards, sculpted armrests, curved wood backrest shells, and aisle glow.
// -----------------------------------------------------------------------------
func thtrBuildVelvetSeats(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	seatCount := 5
	plinthH := 0.14
	// Stepped auditorium floor riser with carpet trim and brass nosing.
	bs.darkWalnut.AddBox([3]float64{ox, plinthH * 0.5, oz}, [3]float64{w, plinthH, d}, 0, 0, 0)
	bs.velvetTrim.AddBox([3]float64{ox, plinthH + 0.008, oz}, [3]float64{w * 0.97, 0.016, d * 0.94}, 0, 0, 0)
	bs.brass.AddBox([3]float64{ox, plinthH + 0.01, oz + d*0.49}, [3]float64{w, 0.024, 0.032}, 0, 0, 0)
	// Subtle aisle step glow strips on both end caps of the riser.
	for _, side := range []float64{-1, 1} {
		bs.bulbGlow.AddBox([3]float64{ox + side*(w*0.495), plinthH * 0.55, oz + d*0.36}, [3]float64{0.025, 0.05, 0.22}, 0, 0, 0)
	}

	usableW := w * 0.92
	pitch := usableW / float64(seatCount)
	baseY := plinthH + 0.016
	seatY := baseY + (h-baseY)*0.40
	armY := baseY + (h-baseY)*0.60
	backTopY := h

	// Cast-iron gilded side standards (6 standards framing 5 seats).
	for i := 0; i <= seatCount; i++ {
		sx := ox - usableW*0.5 + float64(i)*pitch
		// Floor mounting foot.
		bs.gilded.AddBox([3]float64{sx, baseY + 0.025, oz + 0.02}, [3]float64{0.075, 0.05, d * 0.62}, 0, 0, 0)
		// Sculpted vertical side frame panel.
		frameH := armY - baseY - 0.04
		bs.gilded.AddBox([3]float64{sx, baseY + 0.04 + frameH*0.5, oz - 0.02}, [3]float64{0.045, frameH, d * 0.44}, 0, 0, 0)
		// Decorative brass scroll medallion on outer aisle standards.
		if i == 0 || i == seatCount {
			outSign := -1.0
			if i == seatCount {
				outSign = 1.0
			}
			bs.brass.AddTorus([3]float64{sx + outSign*0.028, baseY + frameH*0.55, oz + 0.04}, 0.11, 0.018, 12, 6, 0, 0, math.Pi*0.5)
			bs.bulbGlow.AddSphere([3]float64{sx + outSign*0.04, baseY + 0.18, oz + 0.18}, 0.028, 0.036, 0.022, 6, 8)
		}
		// Hardwood contoured armrest.
		bs.hardwood.AddBox([3]float64{sx, armY + 0.022, oz + 0.04}, [3]float64{0.078, 0.044, d * 0.54}, 0, 0, 0)
		bs.velvet.AddBox([3]float64{sx, armY + 0.048, oz + 0.04}, [3]float64{0.064, 0.020, d * 0.44}, 0, 0, 0)
	}

	// Individual folding seats with plush velvet cushions and curved hardwood backs.
	for i := 0; i < seatCount; i++ {
		cx := ox - usableW*0.5 + (float64(i)+0.5)*pitch
		seatW := pitch - 0.072
		// Slight seed-driven fold angle variation on some seats.
		foldTilt := rng.RangeF(-0.08, 0.18)

		// Seat pan underside wood shell + thick tufted velvet cushion.
		bs.hardwood.AddBox([3]float64{cx, seatY - 0.035, oz + 0.08}, [3]float64{seatW * 0.96, 0.045, d * 0.46}, foldTilt, 0, 0)
		bs.velvet.AddBox([3]float64{cx, seatY + 0.025, oz + 0.09}, [3]float64{seatW * 0.94, 0.10, d * 0.44}, foldTilt, 0, 0)
		// Rounded front knee bolster roll.
		bs.velvet.AddCylinderBetween(
			[3]float64{cx - seatW*0.46, seatY + 0.02, oz + 0.09 + d*0.21},
			[3]float64{cx + seatW*0.46, seatY + 0.02, oz + 0.09 + d*0.21},
			0.052, 0.052, 10, true, true,
		)

		// Reclined backrest: curved hardwood rear shell + plush velvet front cushion + top bolster.
		backH := backTopY - seatY
		backCY := seatY + backH*0.50
		backZ := oz - d*0.22
		bs.hardwood.AddBox([3]float64{cx, backCY, backZ - 0.045}, [3]float64{seatW * 0.98, backH * 0.96, 0.04}, -0.16, 0, 0)
		bs.velvet.AddBox([3]float64{cx, backCY, backZ + 0.015}, [3]float64{seatW * 0.94, backH * 0.92, 0.095}, -0.16, 0, 0)
		// Vertical channel tuft ribs on backrest.
		for rib := -1; rib <= 1; rib++ {
			rx := cx + float64(rib)*seatW*0.26
			bs.velvetTrim.AddBox([3]float64{rx, backCY, backZ + 0.062}, [3]float64{0.025, backH * 0.80, 0.022}, -0.16, 0, 0)
		}
		// Brass seat number plaque on top wood rail.
		bs.brass.AddBox([3]float64{cx, backTopY - 0.04, backZ - 0.06}, [3]float64{0.10, 0.05, 0.014}, -0.16, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: spotlight-rig
// Overhead black-steel box lighting truss bar supported on twin heavy-base
// lighting towers, with 6 angled stage PAR cans, barn doors, and glowing lenses.
// -----------------------------------------------------------------------------
func thtrBuildSpotlightRig(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	trussY := h - 0.34
	trussH := 0.32
	trussD := 0.32
	spanX := w * 0.94
	towerX := spanX * 0.47

	// Twin steel support towers with weighted floor base plates & outrigger feet.
	for _, side := range []float64{-1, 1} {
		tx := ox + side*towerX
		// Heavy floor base plate.
		bs.trussSteel.AddBox([3]float64{tx, 0.03, oz}, [3]float64{0.68, 0.06, d * 0.88}, 0, 0, 0)
		// Four angled outrigger gussets.
		for _, gz := range []float64{-1, 1} {
			bs.trussSteel.AddCylinderBetween(
				[3]float64{tx, 0.06, oz + gz*(d*0.40)},
				[3]float64{tx, 0.68, oz + gz*0.10},
				0.024, 0.024, 6, true, true,
			)
		}
		// Four corner vertical chords of the tower truss.
		cOff := 0.11
		for _, dx := range []float64{-cOff, cOff} {
			for _, dz := range []float64{-cOff, cOff} {
				bs.trussSteel.AddCylinderBetween(
					[3]float64{tx + dx, 0.06, oz + dz},
					[3]float64{tx + dx, trussY + trussH*0.5, oz + dz},
					0.022, 0.022, 8, true, true,
				)
			}
		}
		// Horizontal & diagonal lattice rungs up each tower.
		rungs := 8
		for r := 0; r < rungs; r++ {
			y0 := 0.18 + float64(r)*(trussY-0.36)/float64(rungs)
			y1 := 0.18 + float64(r+1)*(trussY-0.36)/float64(rungs)
			bs.trussSteel.AddCylinderBetween([3]float64{tx - cOff, y0, oz + cOff}, [3]float64{tx + cOff, y1, oz + cOff}, 0.013, 0.013, 6, false, false)
			bs.trussSteel.AddCylinderBetween([3]float64{tx + cOff, y0, oz - cOff}, [3]float64{tx - cOff, y1, oz - cOff}, 0.013, 0.013, 6, false, false)
			bs.trussSteel.AddCylinderBetween([3]float64{tx + cOff, y0, oz - cOff}, [3]float64{tx + cOff, y0, oz + cOff}, 0.013, 0.013, 6, false, false)
			bs.trussSteel.AddCylinderBetween([3]float64{tx - cOff, y0, oz - cOff}, [3]float64{tx - cOff, y0, oz + cOff}, 0.013, 0.013, 6, false, false)
		}
		// Top brass corner junction collar.
		bs.brass.AddBox([3]float64{tx, trussY, oz}, [3]float64{0.34, trussH + 0.06, trussD + 0.06}, 0, 0, 0)
	}

	// Horizontal overhead box truss (4 main rails + zigzag diagonal bracing).
	halfH := trussH * 0.5
	halfD := trussD * 0.5
	xL := ox - towerX
	xR := ox + towerX
	for _, dy := range []float64{-halfH, halfH} {
		for _, dz := range []float64{-halfD, halfD} {
			bs.trussSteel.AddCylinderBetween([3]float64{xL, trussY + dy, oz + dz}, [3]float64{xR, trussY + dy, oz + dz}, 0.024, 0.024, 8, true, true)
		}
	}
	bays := 12
	bayW := (xR - xL) / float64(bays)
	for i := 0; i < bays; i++ {
		bx0 := xL + float64(i)*bayW
		bx1 := bx0 + bayW
		// Front & rear diagonal web struts.
		bs.trussSteel.AddCylinderBetween([3]float64{bx0, trussY - halfH, oz + halfD}, [3]float64{bx1, trussY + halfH, oz + halfD}, 0.013, 0.013, 6, false, false)
		bs.trussSteel.AddCylinderBetween([3]float64{bx0, trussY + halfH, oz - halfD}, [3]float64{bx1, trussY - halfH, oz - halfD}, 0.013, 0.013, 6, false, false)
		// Bottom & top cross-ties.
		bs.trussSteel.AddCylinderBetween([3]float64{bx0, trussY - halfH, oz - halfD}, [3]float64{bx0, trussY - halfH, oz + halfD}, 0.013, 0.013, 6, false, false)
		bs.trussSteel.AddCylinderBetween([3]float64{bx0, trussY + halfH, oz - halfD}, [3]float64{bx0, trussY + halfH, oz + halfD}, 0.013, 0.013, 6, false, false)
	}

	// 6 angled stage PAR cans hung along the lower front chord with yokes, barn doors, and glowing colored lenses.
	parCount := 6
	parSpan := (xR - xL) * 0.80
	for i := 0; i < parCount; i++ {
		t := float64(i) / float64(parCount-1)
		px := ox - parSpan*0.5 + t*parSpan
		clampY := trussY - halfH
		clampZ := oz + halfD

		// Brass C-clamp & hanging U-yoke.
		bs.brass.AddBox([3]float64{px, clampY - 0.03, clampZ}, [3]float64{0.07, 0.08, 0.07}, 0, 0, 0)
		bs.trussSteel.AddBox([3]float64{px, clampY - 0.14, clampZ}, [3]float64{0.26, 0.025, 0.035}, 0, 0, 0)
		bs.trussSteel.AddBox([3]float64{px - 0.12, clampY - 0.24, clampZ}, [3]float64{0.024, 0.20, 0.035}, 0, 0, 0)
		bs.trussSteel.AddBox([3]float64{px + 0.12, clampY - 0.24, clampZ}, [3]float64{0.024, 0.20, 0.035}, 0, 0, 0)

		// Aim vector: angled downward and slightly inward toward stage center.
		yaw := (0.5-t)*0.42 + rng.RangeF(-0.06, 0.06)
		pitch := 0.58 + rng.RangeF(-0.08, 0.08)
		canOrigin := [3]float64{px, clampY - 0.30, clampZ}
		dir := thtrVecNorm(thtrRotEuler([3]float64{0, 0, 1}, pitch, yaw, 0))
		canBack := thtrVecAdd(canOrigin, thtrVecScale(dir, -0.18))
		canFront := thtrVecAdd(canOrigin, thtrVecScale(dir, 0.20))

		// PAR can housing cylinder & rear cooling cap.
		bs.trussSteel.AddCylinderBetween(canBack, canFront, 0.088, 0.115, 12, true, true)
		bs.brass.AddCylinderBetween(thtrVecAdd(canOrigin, thtrVecScale(dir, 0.17)), thtrVecAdd(canOrigin, thtrVecScale(dir, 0.21)), 0.120, 0.120, 12, false, false)

		// Glowing colored lens alternating primary bulbGlow and accentGlow.
		lensP0 := thtrVecAdd(canOrigin, thtrVecScale(dir, 0.19))
		lensP1 := thtrVecAdd(canOrigin, thtrVecScale(dir, 0.215))
		if i%2 == 0 {
			bs.bulbGlow.AddCylinderBetween(lensP0, lensP1, 0.098, 0.094, 12, false, true)
		} else {
			bs.accentGlow.AddCylinderBetween(lensP0, lensP1, 0.098, 0.094, 12, false, true)
		}

		// 4 barn-door flaps around the front rim.
		u, v := thtrPerpBasis(dir)
		for _, axis := range [][3]float64{u, thtrVecScale(u, -1), v, thtrVecScale(v, -1)} {
			flapCenter := thtrVecAdd(canFront, thtrVecAdd(thtrVecScale(dir, 0.055), thtrVecScale(axis, 0.125)))
			bs.trussSteel.AddBox(flapCenter, [3]float64{0.11, 0.016, 0.09}, pitch, yaw, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: ticket-marquee
// Ornate Art Deco illuminated theater entrance marquee canopy with brass-trimmed
// ticket booth base, backlit letterboard, stepped crown, and glowing marquee bulbs.
// -----------------------------------------------------------------------------
func thtrBuildTicketMarquee(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	// Entry plinth & Art Deco entrance rear facade pier walls.
	plinthH := 0.14
	bs.darkWalnut.AddBox([3]float64{ox, plinthH * 0.5, oz}, [3]float64{w * 0.96, plinthH, d * 0.96}, 0, 0, 0)
	bs.velvet.AddBox([3]float64{ox, plinthH + 0.008, oz + d*0.10}, [3]float64{w * 0.52, 0.016, d * 0.72}, 0, 0, 0)

	// Rear facade wall piers supporting the cantilevered marquee canopy.
	backZ := oz - d*0.34
	canopyBotY := h * 0.58
	canopyTopY := h * 0.84
	for _, side := range []float64{-1, 1} {
		px := ox + side*(w*0.36)
		bs.darkWalnut.AddBox([3]float64{px, plinthH + (canopyBotY-plinthH)*0.5, backZ}, [3]float64{w * 0.20, canopyBotY - plinthH, 0.42}, 0, 0, 0)
		// Fluted Art Deco gilded pilasters.
		bs.gilded.AddBox([3]float64{px, plinthH + (canopyBotY-plinthH)*0.5, backZ + 0.22}, [3]float64{w * 0.14, canopyBotY - plinthH - 0.10, 0.08}, 0, 0, 0)
		// Poster display lightboxes on each pier.
		bs.brass.AddBox([3]float64{px, plinthH + 1.15, backZ + 0.27}, [3]float64{0.58, 0.84, 0.05}, 0, 0, 0)
		bs.accentGlow.AddBox([3]float64{px, plinthH + 1.15, backZ + 0.295}, [3]float64{0.48, 0.74, 0.02}, 0, 0, 0)
	}
	// Rear lintel backing wall.
	bs.darkWalnut.AddBox([3]float64{ox, canopyBotY * 0.92, backZ - 0.04}, [3]float64{w * 0.92, 0.55, 0.34}, 0, 0, 0)

	// Central Art Deco brass-and-glass ticket booth kiosk under the marquee.
	boothW := w * 0.28
	boothD := d * 0.42
	boothZ := oz - d*0.02
	counterY := plinthH + 0.96
	boothTopY := canopyBotY - 0.04
	// Lower wainscoted wood & gilded base.
	bs.darkWalnut.AddBox([3]float64{ox, plinthH + (counterY-plinthH)*0.5, boothZ}, [3]float64{boothW, counterY - plinthH, boothD}, 0, 0, 0)
	bs.gilded.AddBox([3]float64{ox, plinthH + (counterY-plinthH)*0.5, boothZ + boothD*0.51}, [3]float64{boothW * 0.82, (counterY - plinthH) * 0.72, 0.04}, 0, 0, 0)
	// Brass counter ledge.
	bs.brass.AddBox([3]float64{ox, counterY + 0.03, boothZ + 0.05}, [3]float64{boothW * 1.12, 0.06, boothD * 1.14}, 0, 0, 0)
	// Upper glass enclosure + 4 brass corner mullions.
	glassH := boothTopY - (counterY + 0.06)
	bs.lensGlass.AddBox([3]float64{ox, counterY + 0.06 + glassH*0.5, boothZ}, [3]float64{boothW * 0.90, glassH, boothD * 0.90}, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddCylinderBetween(
				[3]float64{ox + sx*boothW*0.46, counterY + 0.06, boothZ + sz*boothD*0.46},
				[3]float64{ox + sx*boothW*0.46, boothTopY, boothZ + sz*boothD*0.46},
				0.026, 0.026, 8, true, true,
			)
		}
	}
	// Brass speak-through grille rosette on front glass.
	bs.brass.AddTorus([3]float64{ox, counterY + glassH*0.46, boothZ + boothD*0.46}, 0.095, 0.016, 12, 6, math.Pi*0.5, 0, 0)

	// Cantilevered Art Deco marquee canopy box (stepped soffit + backlit letterboard + gilded fascia).
	canopyH := canopyTopY - canopyBotY
	canopyZ := oz + d*0.04
	canopyD := d * 0.84
	bs.trussSteel.AddBox([3]float64{ox, canopyBotY + canopyH*0.5, canopyZ}, [3]float64{w * 0.94, canopyH, canopyD}, 0, 0, 0)
	// Gilded bottom & top cornice mouldings wrapping the marquee.
	bs.gilded.AddBox([3]float64{ox, canopyBotY + 0.05, canopyZ}, [3]float64{w * 1.00, 0.10, canopyD * 1.04}, 0, 0, 0)
	bs.gilded.AddBox([3]float64{ox, canopyTopY - 0.05, canopyZ}, [3]float64{w * 1.02, 0.12, canopyD * 1.06}, 0, 0, 0)

	// Front & side backlit cream letterboard panels with horizontal brass letter tracks.
	frontBoardZ := canopyZ + canopyD*0.5 + 0.015
	bs.sheetIvory.AddBox([3]float64{ox, canopyBotY + canopyH*0.5, frontBoardZ}, [3]float64{w * 0.88, canopyH * 0.66, 0.03}, 0, 0, 0)
	bs.accentGlow.AddBox([3]float64{ox, canopyBotY + canopyH*0.5, frontBoardZ - 0.008}, [3]float64{w * 0.86, canopyH * 0.62, 0.02}, 0, 0, 0)
	// 3 horizontal letter tracks & bold geometric marquee title bars.
	for row := -1; row <= 1; row++ {
		ry := canopyBotY + canopyH*0.5 + float64(row)*canopyH*0.18
		bs.trussSteel.AddBox([3]float64{ox, ry - 0.06, frontBoardZ + 0.018}, [3]float64{w * 0.84, 0.014, 0.014}, 0, 0, 0)
		// Geometric letter blocks across the marquee sign.
		letters := 9 + int(rng.RangeF(0, 3))
		for l := 0; l < letters; l++ {
			if (l+row+2)%5 == 0 {
				continue // word space
			}
			lx := ox - w*0.36 + (float64(l)+0.5)*(w*0.72)/float64(letters)
			bs.trussSteel.AddBox([3]float64{lx, ry, frontBoardZ + 0.022}, [3]float64{0.11, 0.10, 0.018}, 0, 0, 0)
		}
	}
	// Side letterboards.
	for _, side := range []float64{-1, 1} {
		sx := ox + side*(w*0.475)
		bs.sheetIvory.AddBox([3]float64{sx, canopyBotY + canopyH*0.5, canopyZ}, [3]float64{0.03, canopyH * 0.64, canopyD * 0.84}, 0, 0, 0)
	}

	// Perimeter rows of glowing marquee chase bulbs along top & bottom front edges + soffit grid.
	bulbCols := 13
	for i := 0; i < bulbCols; i++ {
		t := float64(i) / float64(bulbCols-1)
		bx := ox - w*0.46 + t*(w*0.92)
		bs.bulbGlow.AddSphere([3]float64{bx, canopyBotY + 0.05, frontBoardZ + 0.045}, 0.038, 0.038, 0.038, 5, 8)
		bs.bulbGlow.AddSphere([3]float64{bx, canopyTopY - 0.05, frontBoardZ + 0.045}, 0.038, 0.038, 0.038, 5, 8)
	}
	// Underside soffit recessed glowing bulbs.
	for ix := -2; ix <= 2; ix++ {
		for iz := -1; iz <= 1; iz++ {
			bx := ox + float64(ix)*w*0.18
			bz := canopyZ + float64(iz)*canopyD*0.28
			bs.bulbGlow.AddSphere([3]float64{bx, canopyBotY - 0.02, bz}, 0.045, 0.030, 0.045, 5, 8)
		}
	}

	// Stepped Art Deco illuminated crown fin on top of the marquee.
	crownH := h - canopyTopY
	bs.gilded.AddBox([3]float64{ox, canopyTopY + crownH*0.24, canopyZ + canopyD*0.36}, [3]float64{w * 0.56, crownH * 0.48, 0.22}, 0, 0, 0)
	bs.gilded.AddBox([3]float64{ox, canopyTopY + crownH*0.60, canopyZ + canopyD*0.36}, [3]float64{w * 0.34, crownH * 0.42, 0.20}, 0, 0, 0)
	bs.brass.AddBox([3]float64{ox, canopyTopY + crownH*0.88, canopyZ + canopyD*0.36}, [3]float64{w * 0.14, crownH * 0.24, 0.18}, 0, 0, 0)
	bs.bulbGlow.AddBox([3]float64{ox, canopyTopY + crownH*0.48, canopyZ + canopyD*0.36 + 0.12}, [3]float64{w * 0.28, crownH * 0.36, 0.03}, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// Preset 5: orchestra-stand
// Tiered conductor podium with brass safety rail, central conductor's score
// stand, and curved arc of 3 brass musician stands with sheet music & lamps.
// -----------------------------------------------------------------------------
func thtrBuildOrchestraStand(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	// 2-tier stepped conductor podium centered slightly back.
	podZ := oz + d*0.18
	tier1H := 0.16
	tier2H := 0.16
	bs.darkWalnut.AddBox([3]float64{ox, tier1H * 0.5, podZ}, [3]float64{1.48, tier1H, 1.24}, 0, 0, 0)
	bs.velvet.AddBox([3]float64{ox, tier1H + 0.008, podZ}, [3]float64{1.42, 0.016, 1.18}, 0, 0, 0)
	bs.brass.AddBox([3]float64{ox, tier1H + 0.008, podZ - 0.61}, [3]float64{1.48, 0.022, 0.024}, 0, 0, 0)

	bs.darkWalnut.AddBox([3]float64{ox, tier1H + tier2H*0.5, podZ + 0.08}, [3]float64{1.12, tier2H, 0.92}, 0, 0, 0)
	bs.velvet.AddBox([3]float64{ox, tier1H + tier2H + 0.008, podZ + 0.08}, [3]float64{1.06, 0.016, 0.86}, 0, 0, 0)
	podTopY := tier1H + tier2H + 0.016

	// Brass conductor safety rail along the rear edge of the podium.
	railY := podTopY + 0.78
	railZ := podZ + 0.48
	for _, side := range []float64{-1, 1} {
		rx := ox + side*0.48
		bs.brass.AddCylinderBetween([3]float64{rx, podTopY, railZ}, [3]float64{rx, railY, railZ}, 0.022, 0.022, 8, true, true)
		bs.brass.AddSphere([3]float64{rx, railY + 0.02, railZ}, 0.036, 0.036, 0.036, 6, 8)
	}
	bs.brass.AddCylinderBetween([3]float64{ox - 0.48, railY, railZ}, [3]float64{ox + 0.48, railY, railZ}, 0.020, 0.020, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{ox - 0.48, podTopY + 0.42, railZ}, [3]float64{ox + 0.48, podTopY + 0.42, railZ}, 0.014, 0.014, 8, true, true)

	// Helper to place a detailed brass music stand with tripod base, angled desk, sheet music folio, and warm stand lamp.
	addMusicStand := func(sx, sy, sz, deskW, deskH, standH, rotY float64) {
		// Weighted tripod feet.
		for leg := 0; leg < 3; leg++ {
			ang := rotY + float64(leg)*2.0*math.Pi/3.0
			fx := sx + math.Cos(ang)*0.24
			fz := sz + math.Sin(ang)*0.24
			bs.trussSteel.AddCylinderBetween([3]float64{sx, sy + 0.14, sz}, [3]float64{fx, sy + 0.018, fz}, 0.016, 0.014, 6, true, true)
		}
		// Lower black-steel column & upper telescoping brass shaft.
		bs.trussSteel.AddCylinderBetween([3]float64{sx, sy + 0.04, sz}, [3]float64{sx, sy + standH*0.58, sz}, 0.024, 0.020, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{sx, sy + standH*0.56, sz}, [3]float64{sx, sy + standH, sz}, 0.015, 0.014, 8, true, true)
		bs.brass.AddSphere([3]float64{sx, sy + standH*0.58, sz}, 0.032, 0.024, 0.032, 6, 8)

		// Tilted desk plate & bottom book lip.
		tilt := -0.46 + rng.RangeF(-0.04, 0.04)
		deskPos := [3]float64{sx, sy + standH + 0.04, sz}
		bs.hardwood.AddBox(deskPos, [3]float64{deskW, deskH, 0.022}, tilt, rotY, 0)
		bs.brass.AddBox(deskPos, [3]float64{deskW + 0.03, deskH + 0.03, 0.014}, tilt, rotY, 0)
		// Bottom lip shelf.
		lipLocal := thtrRotEuler([3]float64{0, -deskH * 0.48, 0.032}, tilt, rotY, 0)
		bs.brass.AddBox(thtrVecAdd(deskPos, lipLocal), [3]float64{deskW + 0.02, 0.018, 0.064}, tilt, rotY, 0)

		// Open twin-page sheet music folio resting on the desk.
		for _, pageSide := range []float64{-1, 1} {
			pLocal := thtrRotEuler([3]float64{pageSide * deskW * 0.23, 0.0, 0.022}, tilt, rotY, 0)
			bs.sheetIvory.AddBox(thtrVecAdd(deskPos, pLocal), [3]float64{deskW * 0.42, deskH * 0.84, 0.012}, tilt, rotY, pageSide*0.03)
		}

		// Clip-on brass music stand lamp hood & glowing warm bulb along top edge.
		lampLocal := thtrRotEuler([3]float64{0, deskH*0.50 + 0.04, 0.06}, tilt, rotY, 0)
		lampPos := thtrVecAdd(deskPos, lampLocal)
		bs.brass.AddBox(lampPos, [3]float64{deskW * 0.56, 0.045, 0.065}, tilt*0.5, rotY, 0)
		bulbLocal := thtrRotEuler([3]float64{0, deskH*0.50 + 0.015, 0.055}, tilt, rotY, 0)
		bs.bulbGlow.AddBox(thtrVecAdd(deskPos, bulbLocal), [3]float64{deskW * 0.46, 0.024, 0.032}, tilt*0.5, rotY, 0)
	}

	// Central wide conductor's stand on the top podium tier.
	addMusicStand(ox, podTopY, podZ-0.28, 0.72, 0.44, h-podTopY-0.26, 0)

	// 3 musician stands arranged in an orchestra semicircle facing the conductor.
	arcR := min(w*0.42, d*0.48)
	angles := []float64{-0.78, 0.0, 0.78}
	for _, ang := range angles {
		mx := ox + math.Sin(ang)*arcR
		mz := podZ - 0.52 - math.Cos(ang)*arcR*0.62
		addMusicStand(mx, 0, mz, 0.50, 0.36, h*0.66, math.Pi-ang)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: projector-booth
// Vintage 35mm cinema film projector on a cast-iron pedestal with twin spoked
// film reels, ribbed lamphouse, brass lens barrel, and glowing projection beam.
// -----------------------------------------------------------------------------
func thtrBuildProjectorBooth(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	// Heavy cast-iron pedestal base with 4 leveling feet.
	bs.trussSteel.AddBox([3]float64{ox, 0.045, oz}, [3]float64{w * 0.68, 0.09, d * 0.52}, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddCylinderBetween(
				[3]float64{ox + sx*w*0.30, 0.0, oz + sz*d*0.22},
				[3]float64{ox + sx*w*0.30, 0.04, oz + sz*d*0.22},
				0.042, 0.032, 8, true, true,
			)
		}
	}

	// Angled cast-iron pedestal column rising to projector head deck.
	deckY := h * 0.54
	bs.trussSteel.AddCylinderBetween([3]float64{ox, 0.09, oz - 0.06}, [3]float64{ox, deckY, oz + 0.04}, 0.14, 0.095, 10, true, true)
	bs.trussSteel.AddBox([3]float64{ox, deckY + 0.03, oz + 0.04}, [3]float64{0.42, 0.06, 0.86}, 0, 0, 0)
	bs.brass.AddBox([3]float64{ox, deckY + 0.065, oz + 0.04}, [3]float64{0.44, 0.018, 0.88}, 0, 0, 0)

	// Rear carbon-arc lamphouse drum with cooling louver ribs & exhaust chimney.
	lampZ := oz - 0.24
	lampY := deckY + 0.25
	bs.trussSteel.AddBox([3]float64{ox, lampY, lampZ}, [3]float64{0.34, 0.36, 0.46}, 0, 0, 0)
	for fin := -2; fin <= 2; fin++ {
		bs.brass.AddBox([3]float64{ox, lampY + float64(fin)*0.06, lampZ}, [3]float64{0.36, 0.016, 0.36}, 0, 0, 0)
	}
	// Ventilation chimney stack on top of lamphouse.
	bs.trussSteel.AddCylinderBetween([3]float64{ox, lampY + 0.18, lampZ}, [3]float64{ox, lampY + 0.34, lampZ}, 0.075, 0.065, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{ox, lampY + 0.33, lampZ}, [3]float64{ox, lampY + 0.38, lampZ}, 0.11, 0.04, 10, true, true)
	// Warm glowing inspection slit on the lamphouse side.
	bs.bulbGlow.AddBox([3]float64{ox + 0.175, lampY, lampZ}, [3]float64{0.014, 0.07, 0.14}, 0, 0, 0)

	// Central film gate & intermittent mechanism housing.
	mechZ := oz + 0.14
	bs.trussSteel.AddBox([3]float64{ox, lampY + 0.02, mechZ}, [3]float64{0.28, 0.34, 0.30}, 0, 0, 0)
	// Side brass crank wheel & sprocket knobs.
	bs.brass.AddTorus([3]float64{ox + 0.16, lampY, mechZ}, 0.085, 0.014, 12, 6, 0, 0, math.Pi*0.5)
	bs.brass.AddCylinderBetween([3]float64{ox + 0.14, lampY + 0.10, mechZ + 0.06}, [3]float64{ox + 0.21, lampY + 0.10, mechZ + 0.06}, 0.028, 0.028, 8, true, true)

	// Twin spoked 35mm cinema film reels (upper feed reel + lower take-up reel).
	addFilmReel := func(rx, ry, rz, outerR, spokePhase float64) {
		reelThick := 0.055
		// Support arm from mechanism to reel hub.
		bs.trussSteel.AddCylinderBetween([3]float64{ox, lampY + 0.04, mechZ}, [3]float64{rx, ry, rz}, 0.026, 0.022, 8, true, true)
		// Outer brass flange rings (left & right sides of reel).
		for _, side := range []float64{-1, 1} {
			fx := rx + side*reelThick*0.5
			bs.brass.AddTorus([3]float64{fx, ry, rz}, outerR, 0.016, 18, 6, 0, 0, math.Pi*0.5)
			// 5 radial spokes.
			for sp := 0; sp < 5; sp++ {
				ang := spokePhase + float64(sp)*2.0*math.Pi/5.0
				p1 := [3]float64{fx, ry + math.Sin(ang)*outerR, rz + math.Cos(ang)*outerR}
				bs.brass.AddCylinderBetween([3]float64{fx, ry, rz}, p1, 0.011, 0.011, 6, false, false)
			}
		}
		// Wound dark film roll core inside the reel.
		bs.darkWalnut.AddCylinderBetween([3]float64{rx - reelThick*0.42, ry, rz}, [3]float64{rx + reelThick*0.42, ry, rz}, outerR*0.72, outerR*0.72, 16, true, true)
		// Center brass spindle hub.
		bs.brass.AddCylinderBetween([3]float64{rx - reelThick*0.75, ry, rz}, [3]float64{rx + reelThick*0.75, ry, rz}, 0.036, 0.036, 10, true, true)
	}

	upperReelR := 0.26
	lowerReelR := 0.24
	upperReelPos := [3]float64{ox, h - upperReelR - 0.04, oz + 0.06}
	lowerReelPos := [3]float64{ox, deckY - 0.24, oz + 0.24}
	addFilmReel(upperReelPos[0], upperReelPos[1], upperReelPos[2], upperReelR, rng.RangeF(0, 1.2))
	addFilmReel(lowerReelPos[0], lowerReelPos[1], lowerReelPos[2], lowerReelR, rng.RangeF(0, 1.2))

	// Film strip ribbons threading between reels and mechanism.
	bs.sheetIvory.AddBox([3]float64{ox + 0.02, (upperReelPos[1] + lampY) * 0.5, mechZ - 0.02}, [3]float64{0.035, upperReelPos[1] - lampY - 0.10, 0.010}, 0.12, 0, 0)
	bs.sheetIvory.AddBox([3]float64{ox + 0.02, (lowerReelPos[1] + lampY) * 0.5, mechZ + 0.04}, [3]float64{0.035, lampY - lowerReelPos[1] - 0.08, 0.010}, -0.18, 0, 0)

	// Telescoping brass projection lens barrel + glowing lens & light cone.
	lensZ0 := mechZ + 0.15
	lensZ1 := lensZ0 + 0.30
	bs.brass.AddCylinderBetween([3]float64{ox, lampY + 0.02, lensZ0}, [3]float64{ox, lampY + 0.02, lensZ0 + 0.16}, 0.082, 0.068, 14, true, true)
	bs.brass.AddCylinderBetween([3]float64{ox, lampY + 0.02, lensZ0 + 0.16}, [3]float64{ox, lampY + 0.02, lensZ1}, 0.064, 0.072, 14, true, true)
	bs.lensGlass.AddCylinderBetween([3]float64{ox, lampY + 0.02, lensZ1 - 0.01}, [3]float64{ox, lampY + 0.02, lensZ1 + 0.02}, 0.062, 0.062, 14, false, true)
	// Glowing projector lens aperture & crisp short projection cone.
	bs.accentGlow.AddCylinderBetween([3]float64{ox, lampY + 0.02, lensZ1 + 0.015}, [3]float64{ox, lampY + 0.02, lensZ1 + 0.36}, 0.056, 0.22, 16, false, false)
	bs.accentGlow.addTubeInside([3]float64{ox, lampY + 0.02, lensZ1 + 0.015}, [3]float64{ox, lampY + 0.02, lensZ1 + 0.36}, 0.056, 0.22, 16)
	bs.bulbGlow.AddSphere([3]float64{ox, lampY + 0.02, lensZ1 + 0.01}, 0.054, 0.054, 0.025, 6, 10)
}

// -----------------------------------------------------------------------------
// Preset 7: velvet-curtain
// Tall freestanding pleated stage backdrop curtain suspended from an ornate
// brass valance rail on weighted uprights with scalloped valance & uplights.
// -----------------------------------------------------------------------------
func thtrBuildVelvetCurtain(bs *thtrBuilderSet, ox, oz, w, d, h float64, rng *thtrRNG) {
	railY := h - 0.18
	postX := w * 0.47

	// Twin weighted floor base plates & vertical steel/brass support uprights.
	for _, side := range []float64{-1, 1} {
		px := ox + side*postX
		bs.trussSteel.AddBox([3]float64{px, 0.028, oz}, [3]float64{0.46, 0.056, d * 0.92}, 0, 0, 0)
		bs.trussSteel.AddCylinderBetween([3]float64{px, 0.056, oz}, [3]float64{px, railY, oz}, 0.036, 0.030, 10, true, true)
		bs.brass.AddCylinderBetween([3]float64{px, railY - 0.12, oz}, [3]float64{px, railY + 0.08, oz}, 0.044, 0.044, 10, true, true)
		// Decorative finial end-caps extending outside the uprights.
		bs.brass.AddSphere([3]float64{px + side*0.18, railY, oz}, 0.072, 0.064, 0.064, 6, 10)
	}

	// Horizontal overhead brass valance rail + hanging curtain rings.
	bs.brass.AddCylinderBetween([3]float64{ox - postX - 0.14, railY, oz}, [3]float64{ox + postX + 0.14, railY, oz}, 0.034, 0.034, 10, true, true)
	ringCount := 14
	curtW := w * 0.88
	for i := 0; i < ringCount; i++ {
		t := float64(i) / float64(ringCount-1)
		rx := ox - curtW*0.5 + t*curtW
		bs.brass.AddTorus([3]float64{rx, railY, oz}, 0.052, 0.010, 10, 6, 0, math.Pi*0.5, 0)
	}

	// Tall deeply-pleated velvet backdrop drapery.
	phase := rng.RangeF(0, 2.0)
	thtrAddPleatedCurtain(&bs.velvet, ox-curtW*0.5, ox+curtW*0.5, 0.02, railY-0.04, oz, 0.11, 0.045, 11, 32, 10, 0, phase)

	// Upper pleated valance pelmet with gold bullion fringe bar.
	valBot := railY - 0.50
	thtrAddPleatedCurtain(&bs.velvetTrim, ox-curtW*0.51, ox+curtW*0.51, valBot, railY+0.02, oz+0.13, 0.05, 0.036, 11, 24, 4, 0, phase+0.4)
	bs.gilded.AddBox([3]float64{ox, valBot - 0.025, oz + 0.14}, [3]float64{curtW * 1.02, 0.055, 0.05}, 0, 0, 0)

	// Floor uplight batten bar in front of the curtain hem with glowing wash lenses.
	uplightZ := oz + d*0.36
	bs.trussSteel.AddBox([3]float64{ox, 0.04, uplightZ}, [3]float64{curtW * 0.72, 0.08, 0.12}, 0, 0, 0)
	for i := -2; i <= 2; i++ {
		lx := ox + float64(i)*(curtW*0.15)
		bs.bulbGlow.AddBox([3]float64{lx, 0.086, uplightZ}, [3]float64{0.18, 0.022, 0.07}, -0.22, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 8: grand-auditorium
// Complete curated theater vignette combining proscenium stage, orchestra stand,
// two tiered rows of velvet theater seats, and overhead spotlight truss rig.
// -----------------------------------------------------------------------------
func thtrBuildGrandAuditorium(bs *thtrBuilderSet, w, d, h float64, rng *thtrRNG) {
	// Unified dark walnut auditorium floor deck with crimson center aisle carpet.
	floorH := 0.12
	bs.darkWalnut.AddBox([3]float64{0, floorH * 0.5, 0}, [3]float64{w, floorH, d}, 0, 0, 0)
	bs.velvet.AddBox([3]float64{0, floorH + 0.008, d * 0.12}, [3]float64{1.55, 0.016, d * 0.62}, 0, 0, 0)
	// Brass aisle trim strips flanking the center carpet.
	for _, side := range []float64{-1, 1} {
		bs.brass.AddBox([3]float64{side * 0.80, floorH + 0.010, d * 0.12}, [3]float64{0.04, 0.018, d * 0.62}, 0, 0, 0)
	}

	// Rear hero proscenium stage anchored at the back of the auditorium.
	stageW := w * 0.84
	stageD := d * 0.38
	stageZ := -d*0.5 + stageD*0.5 + 0.25
	thtrBuildProsceniumStage(bs, 0, stageZ, stageW, stageD, h*0.96, rng)

	// Orchestra conductor stand & musician stands in the pit just ahead of the stage apron.
	orchZ := stageZ + stageD*0.5 + 1.45
	thtrBuildOrchestraStand(bs, 0, orchZ, 3.40, 2.00, 1.50, rng)

	// Two tiered rows of velvet theater seats on left and right of the center aisle.
	rowZ1 := orchZ + 2.05
	rowZ2 := rowZ1 + 1.55
	for _, side := range []float64{-1, 1} {
		sx := side * (w * 0.26)
		thtrBuildVelvetSeats(bs, sx, rowZ1, 3.30, 1.10, 1.16, rng)
		thtrBuildVelvetSeats(bs, sx, rowZ2, 3.30, 1.10, 1.32, rng)
	}

	// Overhead spotlight truss rig spanning across the auditorium above the orchestra pit.
	thtrBuildSpotlightRig(bs, 0, orchZ+0.35, w*0.86, 1.35, h*0.92, rng)
}

// BuildTheater generates a procedural theater, concert stage, or vintage cinema prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildTheater(opts TheaterOptions) (*scenemodel.Built, TheaterReport, error) {
	norm, err := thtrResolveOptions(opts)
	if err != nil {
		return nil, TheaterReport{}, err
	}

	rng := thtrNewRNG(norm.seed)
	var bs thtrBuilderSet

	switch norm.preset {
	case TheaterTypeProsceniumStage:
		thtrBuildProsceniumStage(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeVelvetSeats:
		thtrBuildVelvetSeats(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeSpotlightRig:
		thtrBuildSpotlightRig(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeTicketMarquee:
		thtrBuildTicketMarquee(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeOrchestraStand:
		thtrBuildOrchestraStand(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeProjectorBooth:
		thtrBuildProjectorBooth(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeVelvetCurtain:
		thtrBuildVelvetCurtain(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TheaterTypeGrandAuditorium:
		thtrBuildGrandAuditorium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := thtrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range thtrAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type thtrSlot struct {
		name      string
		builder   *thtrMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []thtrSlot{
		{
			name:      "plush_velvet",
			builder:   &bs.velvet,
			color:     pal.velvet,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "velvet_trim",
			builder:   &bs.velvetTrim,
			color:     pal.velvetTrim,
			roughness: 0.82,
			metallic:  0.04,
		},
		{
			name:      "hardwood_stage",
			builder:   &bs.hardwood,
			color:     pal.hardwood,
			roughness: 0.46,
			metallic:  0.02,
		},
		{
			name:      "gilded_plaster",
			builder:   &bs.gilded,
			color:     pal.gilded,
			roughness: 0.34,
			metallic:  0.65,
		},
		{
			name:      "truss_steel",
			builder:   &bs.trussSteel,
			color:     pal.trussSteel,
			roughness: 0.38,
			metallic:  0.82,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     pal.brass,
			roughness: 0.22,
			metallic:  0.92,
		},
		{
			name:      "sheet_ivory",
			builder:   &bs.sheetIvory,
			color:     pal.sheetIvory,
			roughness: 0.72,
			metallic:  0.0,
		},
		{
			name:      "dark_walnut",
			builder:   &bs.darkWalnut,
			color:     pal.darkWalnut,
			roughness: 0.58,
			metallic:  0.04,
		},
		{
			name:      "lens_glass",
			builder:   &bs.lensGlass,
			color:     pal.lensGlass,
			roughness: 0.08,
			metallic:  0.12,
		},
		{
			name:      "stage_bulb_glow",
			builder:   &bs.bulbGlow,
			color:     pal.bulbBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.bulbEmit,
		},
		{
			name:      "accent_lens_glow",
			builder:   &bs.accentGlow,
			color:     pal.accentBase,
			roughness: 0.20,
			metallic:  0.0,
			emissive:  pal.accentEmit,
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, TheaterReport{}, fmt.Errorf("scene: theater %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, TheaterReport{}, fmt.Errorf("scene: theater %q produced no geometry", norm.preset)
	}

	nodeName := "theater_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TheaterReport{}, err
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

	report := TheaterReport{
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

// BuildTheaterSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated theater
// or cinema GLB asset under atmospheric stage lighting with hero framing.
func BuildTheaterSceneDoc(glbRelPath string, report TheaterReport) *sceneformat.SceneDoc {
	_, pal, err := thtrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = thtrResolveStyle(DefaultTheaterStyle)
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
	el := 0.21
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := thtrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.76)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "theater_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    thtrRoundF32(camX),
			Y:    thtrRoundF32(camY),
			PosZ: thtrRoundF32(camZ),
			RotX: thtrRoundF32(camPitch),
			RotY: thtrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "stage_key",
			Name: "Stage Key Spotlight",
			X:    thtrRoundF32(cx - dist*0.58),
			Y:    thtrRoundF32(cy + dist*1.02),
			PosZ: thtrRoundF32(cz + dist*0.64),
			RotX: -0.68,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "auditorium_rim",
			Name: "Auditorium Rim Light",
			X:    thtrRoundF32(cx + dist*0.78),
			Y:    thtrRoundF32(cy + dist*0.55),
			PosZ: thtrRoundF32(cz - dist*0.78),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "footlight_accent",
			Name: "Footlight & Marquee Accent",
			X:    thtrRoundF32(cx + spanX*0.16),
			Y:    thtrRoundF32(max(1.10, spanY*0.60)),
			PosZ: thtrRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     thtrRoundF32(max(6.5, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Theater " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Theater & Cinema - " + report.Type,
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
				HeightFalloff: 0.22,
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

// BuildTheaterSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated theater or cinema asset.
func BuildTheaterSceneYAML(glbRelPath string, report TheaterReport) ([]byte, error) {
	doc := BuildTheaterSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate theater scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode theater scene: %w", err)
	}
	return raw, nil
}

func thtrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(thtrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func thtrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
