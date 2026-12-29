package scenepyramid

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

// Supported procedural Ancient Egyptian pyramid, obelisk, and royal tomb chamber presets for BuildPyramid.
const (
	PyramidTypeSteppedPyramid  = "stepped-pyramid"
	PyramidTypeGraniteObelisk  = "granite-obelisk"
	PyramidTypeSarcophagus     = "sarcophagus"
	PyramidTypeAnubisStatue    = "anubis-statue"
	PyramidTypeLotusPillar     = "lotus-pillar"
	PyramidTypeCanopicAltar    = "canopic-altar"
	PyramidTypeHieroglyphStele = "hieroglyph-stele"
	PyramidTypeTombChamber     = "tomb-chamber"
)

// Supported visual styles for procedural Ancient Egyptian monuments and tomb props.
const (
	PyramidStyleSandstoneSun    = "sandstone-sun"
	PyramidStyleRoyalLapis      = "royal-lapis"
	PyramidStyleObsidianCurse   = "obsidian-curse"
	PyramidStyleAlabasterTemple = "alabaster-temple"
)

// Defaults for procedural pyramid and tomb prop generation.
const (
	DefaultPyramidType  = PyramidTypeSteppedPyramid
	DefaultPyramidStyle = PyramidStyleSandstoneSun
	DefaultPyramidSeed  = int64(1)
)

// PyramidTypes returns all 8 supported Ancient Egyptian presets in canonical order.
func PyramidTypes() []string {
	return []string{
		PyramidTypeSteppedPyramid,
		PyramidTypeGraniteObelisk,
		PyramidTypeSarcophagus,
		PyramidTypeAnubisStatue,
		PyramidTypeLotusPillar,
		PyramidTypeCanopicAltar,
		PyramidTypeHieroglyphStele,
		PyramidTypeTombChamber,
	}
}

// PyramidStyles returns all 4 supported Ancient Egyptian visual styles in canonical order.
func PyramidStyles() []string {
	return []string{
		PyramidStyleSandstoneSun,
		PyramidStyleRoyalLapis,
		PyramidStyleObsidianCurse,
		PyramidStyleAlabasterTemple,
	}
}

// PyramidOptions configures procedural Ancient Egyptian pyramid, obelisk, and royal tomb
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// UVs, outward unit normals, tangents, and distinct PBR materials.
type PyramidOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PyramidReport summarizes a generated procedural Ancient Egyptian asset.
type PyramidReport struct {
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

type pyrmDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func pyrmDefaultDims(preset string) (pyrmDefaults, bool) {
	switch preset {
	case PyramidTypeSteppedPyramid:
		return pyrmDefaults{Width: 14.00, Depth: 14.00, Height: 9.60}, true
	case PyramidTypeGraniteObelisk:
		return pyrmDefaults{Width: 2.80, Depth: 2.80, Height: 11.20}, true
	case PyramidTypeSarcophagus:
		return pyrmDefaults{Width: 2.90, Depth: 4.20, Height: 2.15}, true
	case PyramidTypeAnubisStatue:
		return pyrmDefaults{Width: 2.20, Depth: 3.10, Height: 4.60}, true
	case PyramidTypeLotusPillar:
		return pyrmDefaults{Width: 2.10, Depth: 2.10, Height: 6.40}, true
	case PyramidTypeCanopicAltar:
		return pyrmDefaults{Width: 2.80, Depth: 2.00, Height: 2.30}, true
	case PyramidTypeHieroglyphStele:
		return pyrmDefaults{Width: 2.40, Depth: 1.35, Height: 4.20}, true
	case PyramidTypeTombChamber:
		return pyrmDefaults{Width: 13.60, Depth: 14.40, Height: 6.80}, true
	default:
		return pyrmDefaults{}, false
	}
}

type pyrmStylePalette struct {
	limestone        math3d.Vec4
	redGranite       math3d.Vec4
	darkBasalt       math3d.Vec4
	burnishedGold    math3d.Vec4
	lapisInlay       math3d.Vec4
	turquoiseFaience math3d.Vec4
	alabaster        math3d.Vec4
	brazierBase      math3d.Vec4
	brazierEmit      math3d.Vec3
	runeBase         math3d.Vec4
	runeEmit         math3d.Vec3
	skyZenith        string
	skyHorizon       string
	skyGround        string
	ambientHex       string
	fogHex           string
	keyHex           string
	rimHex           string
	pointHex         string
	ambInt           float32
	iblInt           float32
	keyInt           float32
	rimInt           float32
	pointInt         float32
	fogDensity       float32
	exposure         float32
}

func pyrmResolveStyle(style string) (string, pyrmStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultPyramidStyle
	}
	switch s {
	case PyramidStyleSandstoneSun:
		return s, pyrmStylePalette{
			limestone:        math3d.Vec4{X: 0.82, Y: 0.69, Z: 0.47, W: 1.0},
			redGranite:       math3d.Vec4{X: 0.58, Y: 0.27, Z: 0.20, W: 1.0},
			darkBasalt:       math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.15, W: 1.0},
			burnishedGold:    math3d.Vec4{X: 0.93, Y: 0.74, Z: 0.24, W: 1.0},
			lapisInlay:       math3d.Vec4{X: 0.11, Y: 0.23, Z: 0.56, W: 1.0},
			turquoiseFaience: math3d.Vec4{X: 0.14, Y: 0.62, Z: 0.58, W: 1.0},
			alabaster:        math3d.Vec4{X: 0.93, Y: 0.89, Z: 0.79, W: 1.0},
			brazierBase:      math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.24, W: 1.0},
			brazierEmit:      math3d.Vec3{X: 3.60, Y: 1.85, Z: 0.45},
			runeBase:         math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.42, W: 1.0},
			runeEmit:         math3d.Vec3{X: 2.90, Y: 2.05, Z: 0.68},
			skyZenith:        "#21528c",
			skyHorizon:       "#e8b97c",
			skyGround:        "#8c6943",
			ambientHex:       "#bfa480",
			fogHex:           "#c9a06d",
			keyHex:           "#ffe2b0",
			rimHex:           "#ffaa5c",
			pointHex:         "#ff9438",
			ambInt:           0.44,
			iblInt:           0.50,
			keyInt:           2.55,
			rimInt:           0.76,
			pointInt:         2.50,
			fogDensity:       0.008,
			exposure:         1.02,
		}, nil
	case PyramidStyleRoyalLapis:
		return s, pyrmStylePalette{
			limestone:        math3d.Vec4{X: 0.86, Y: 0.81, Z: 0.68, W: 1.0},
			redGranite:       math3d.Vec4{X: 0.63, Y: 0.34, Z: 0.28, W: 1.0},
			darkBasalt:       math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.18, W: 1.0},
			burnishedGold:    math3d.Vec4{X: 0.97, Y: 0.79, Z: 0.27, W: 1.0},
			lapisInlay:       math3d.Vec4{X: 0.08, Y: 0.20, Z: 0.68, W: 1.0},
			turquoiseFaience: math3d.Vec4{X: 0.10, Y: 0.70, Z: 0.68, W: 1.0},
			alabaster:        math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.88, W: 1.0},
			brazierBase:      math3d.Vec4{X: 1.00, Y: 0.76, Z: 0.30, W: 1.0},
			brazierEmit:      math3d.Vec3{X: 3.45, Y: 2.10, Z: 0.60},
			runeBase:         math3d.Vec4{X: 0.42, Y: 0.84, Z: 1.00, W: 1.0},
			runeEmit:         math3d.Vec3{X: 0.95, Y: 2.40, Z: 3.60},
			skyZenith:        "#101f4a",
			skyHorizon:       "#c9925e",
			skyGround:        "#342c24",
			ambientHex:       "#8296c8",
			fogHex:           "#4d597a",
			keyHex:           "#ffe7ba",
			rimHex:           "#7cb2ff",
			pointHex:         "#ffb84d",
			ambInt:           0.38,
			iblInt:           0.46,
			keyInt:           2.25,
			rimInt:           0.88,
			pointInt:         2.85,
			fogDensity:       0.011,
			exposure:         1.05,
		}, nil
	case PyramidStyleObsidianCurse:
		return s, pyrmStylePalette{
			limestone:        math3d.Vec4{X: 0.34, Y: 0.32, Z: 0.30, W: 1.0},
			redGranite:       math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.16, W: 1.0},
			darkBasalt:       math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
			burnishedGold:    math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.22, W: 1.0},
			lapisInlay:       math3d.Vec4{X: 0.10, Y: 0.14, Z: 0.34, W: 1.0},
			turquoiseFaience: math3d.Vec4{X: 0.14, Y: 0.46, Z: 0.38, W: 1.0},
			alabaster:        math3d.Vec4{X: 0.56, Y: 0.58, Z: 0.55, W: 1.0},
			brazierBase:      math3d.Vec4{X: 0.48, Y: 1.00, Z: 0.62, W: 1.0},
			brazierEmit:      math3d.Vec3{X: 0.90, Y: 3.45, Z: 1.65},
			runeBase:         math3d.Vec4{X: 0.36, Y: 0.96, Z: 0.78, W: 1.0},
			runeEmit:         math3d.Vec3{X: 0.65, Y: 3.20, Z: 2.35},
			skyZenith:        "#070b10",
			skyHorizon:       "#172924",
			skyGround:        "#0c100f",
			ambientHex:       "#44625a",
			fogHex:           "#14211e",
			keyHex:           "#a4c4bd",
			rimHex:           "#4be0a8",
			pointHex:         "#52ff9c",
			ambInt:           0.24,
			iblInt:           0.30,
			keyInt:           1.55,
			rimInt:           0.96,
			pointInt:         3.20,
			fogDensity:       0.019,
			exposure:         1.08,
		}, nil
	case PyramidStyleAlabasterTemple:
		return s, pyrmStylePalette{
			limestone:        math3d.Vec4{X: 0.91, Y: 0.87, Z: 0.78, W: 1.0},
			redGranite:       math3d.Vec4{X: 0.72, Y: 0.48, Z: 0.40, W: 1.0},
			darkBasalt:       math3d.Vec4{X: 0.24, Y: 0.24, Z: 0.26, W: 1.0},
			burnishedGold:    math3d.Vec4{X: 0.94, Y: 0.81, Z: 0.42, W: 1.0},
			lapisInlay:       math3d.Vec4{X: 0.20, Y: 0.36, Z: 0.66, W: 1.0},
			turquoiseFaience: math3d.Vec4{X: 0.28, Y: 0.74, Z: 0.69, W: 1.0},
			alabaster:        math3d.Vec4{X: 0.98, Y: 0.97, Z: 0.93, W: 1.0},
			brazierBase:      math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.46, W: 1.0},
			brazierEmit:      math3d.Vec3{X: 3.15, Y: 2.25, Z: 0.88},
			runeBase:         math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.68, W: 1.0},
			runeEmit:         math3d.Vec3{X: 2.65, Y: 2.20, Z: 1.15},
			skyZenith:        "#4578b8",
			skyHorizon:       "#f2e2c4",
			skyGround:        "#b8a890",
			ambientHex:       "#d6ceb8",
			fogHex:           "#dfd3bc",
			keyHex:           "#fff2d8",
			rimHex:           "#ffdca6",
			pointHex:         "#ffc86e",
			ambInt:           0.52,
			iblInt:           0.58,
			keyInt:           2.40,
			rimInt:           0.68,
			pointInt:         2.20,
			fogDensity:       0.006,
			exposure:         0.98,
		}, nil
	default:
		return "", pyrmStylePalette{}, fmt.Errorf("scene: unsupported pyramid style %q (want one of: %s)", style, strings.Join(PyramidStyles(), ", "))
	}
}

type pyrmResolvedOpts struct {
	preset  string
	style   string
	palette pyrmStylePalette
	width   float64
	depth   float64
	height  float64
	defDims pyrmDefaults
	seed    int64
}

func pyrmResolveOptions(opts PyramidOptions) (pyrmResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPyramidType
	}
	defs, ok := pyrmDefaultDims(preset)
	if !ok {
		return pyrmResolvedOpts{}, fmt.Errorf("scene: unsupported pyramid type %q (want one of: %s)", opts.Type, strings.Join(PyramidTypes(), ", "))
	}

	style, pal, err := pyrmResolveStyle(opts.Style)
	if err != nil {
		return pyrmResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !pyrmIsPosFinite(w) {
		return pyrmResolvedOpts{}, fmt.Errorf("scene: pyramid width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !pyrmIsPosFinite(d) {
		return pyrmResolvedOpts{}, fmt.Errorf("scene: pyramid depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !pyrmIsPosFinite(h) {
		return pyrmResolvedOpts{}, fmt.Errorf("scene: pyramid height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPyramidSeed
	}

	return pyrmResolvedOpts{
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

func pyrmIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// pyrmRNG is a deterministic xorshift64* PRNG for Ancient Egyptian prop variations.
type pyrmRNG struct {
	state uint64
}

func pyrmNewRNG(seed int64) *pyrmRNG {
	s := uint64(seed) ^ 0x505952414d494436
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &pyrmRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *pyrmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *pyrmRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *pyrmRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// pyrmMeshBuilder accumulates geometry for one PBR material slot.
type pyrmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type pyrmBuilderSet struct {
	limestone        pyrmMeshBuilder
	redGranite       pyrmMeshBuilder
	darkBasalt       pyrmMeshBuilder
	burnishedGold    pyrmMeshBuilder
	lapisInlay       pyrmMeshBuilder
	turquoiseFaience pyrmMeshBuilder
	alabaster        pyrmMeshBuilder
	brazierFlame     pyrmMeshBuilder
	curseRuneGlow    pyrmMeshBuilder
}

func pyrmAllBuilders(bs *pyrmBuilderSet) []*pyrmMeshBuilder {
	return []*pyrmMeshBuilder{
		&bs.limestone,
		&bs.redGranite,
		&bs.darkBasalt,
		&bs.burnishedGold,
		&bs.lapisInlay,
		&bs.turquoiseFaience,
		&bs.alabaster,
		&bs.brazierFlame,
		&bs.curseRuneGlow,
	}
}

func pyrmVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func pyrmVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func pyrmVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func pyrmVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func pyrmVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func pyrmVecNorm(a [3]float64) [3]float64 {
	l := pyrmVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func pyrmRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func pyrmRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func pyrmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func pyrmToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func pyrmPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := pyrmVecNorm(pyrmVecCross(up, dir))
	v := pyrmVecNorm(pyrmVecCross(dir, u))
	return u, v
}

func pyrmXform(ox, oz, yaw float64, local [3]float64) [3]float64 {
	r := pyrmRotY(local, yaw)
	return [3]float64{ox + r[0], r[1], oz + r[2]}
}

func (b *pyrmMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := pyrmVecCross(pyrmVecSub(c, a), pyrmVecSub(d, a))
	if pyrmVecLen(cr) < 1e-12 {
		return
	}
	nv := pyrmToVec3(pyrmVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, pyrmToVec3(a), pyrmToVec3(c), pyrmToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *pyrmMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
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

func (b *pyrmMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = pyrmVecAdd(pyrmRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

// addFrustumBox adds a tapered rectangular frustum (or sharp pyramidion when tw==0 && td==0)
// centered at (cx, cz) spanning y0 to y1 with optional yaw around Y.
func (b *pyrmMeshBuilder) AddFrustumBox(cx, cz, y0, y1, bw, bd, tw, td, yaw float64) {
	h := y1 - y0
	if h <= 1e-6 || (bw <= 1e-6 && tw <= 1e-6) || (bd <= 1e-6 && td <= 1e-6) {
		return
	}
	bhx, bhz := bw*0.5, bd*0.5
	thx, thz := tw*0.5, td*0.5
	c := [8][3]float64{
		{-bhx, y0, -bhz}, {bhx, y0, -bhz}, {thx, y1, -thz}, {-thx, y1, -thz},
		{-bhx, y0, bhz}, {bhx, y0, bhz}, {thx, y1, thz}, {-thx, y1, thz},
	}
	for i := range c {
		r := pyrmRotY([3]float64{c[i][0], 0, c[i][2]}, yaw)
		c[i] = [3]float64{cx + r[0], c[i][1], cz + r[2]}
	}
	avgW := max(0.05, 0.5*(bw+tw))
	avgD := max(0.05, 0.5*(bd+td))
	if tw <= 1e-5 && td <= 1e-5 {
		apex := [3]float64{cx, y1, cz}
		b.AddTri(c[4], c[5], apex, [2]float64{0, 0}, [2]float64{bw, 0}, [2]float64{bw * 0.5, h})
		b.AddTri(c[1], c[0], apex, [2]float64{0, 0}, [2]float64{bw, 0}, [2]float64{bw * 0.5, h})
		b.AddTri(c[5], c[1], apex, [2]float64{0, 0}, [2]float64{bd, 0}, [2]float64{bd * 0.5, h})
		b.AddTri(c[0], c[4], apex, [2]float64{0, 0}, [2]float64{bd, 0}, [2]float64{bd * 0.5, h})
		b.AddQuad(c[0], c[1], c[5], c[4], bw, bd)
		return
	}
	b.AddQuad(c[4], c[5], c[6], c[7], avgW, h)
	b.AddQuad(c[1], c[0], c[3], c[2], avgW, h)
	b.AddQuad(c[5], c[1], c[2], c[6], avgD, h)
	b.AddQuad(c[0], c[4], c[7], c[3], avgD, h)
	b.AddQuad(c[7], c[6], c[2], c[3], tw, td)
	b.AddQuad(c[0], c[1], c[5], c[4], bw, bd)
}

func (b *pyrmMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := pyrmVecSub(p1, p0)
	length := pyrmVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := pyrmVecScale(axis, 1.0/length)
	u, v := pyrmPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := pyrmVecAdd(pyrmVecScale(u, ca), pyrmVecScale(v, sa))
		ring0[i] = pyrmVecAdd(p0, pyrmVecScale(radial, r0))
		ring1[i] = pyrmVecAdd(p1, pyrmVecScale(radial, r1))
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

// addFlutedColumn builds a vertical fluted or reed-bundled cylindrical segment with sinusoidal radial modulation.
func (b *pyrmMeshBuilder) AddFlutedColumn(cx, cz, y0, y1, r0, r1, fluteAmp float64, flutes, segs int) {
	if segs < flutes*2 {
		segs = flutes * 2
	}
	h := y1 - y0
	if h <= 1e-6 {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		mod := 1.0 + fluteAmp*math.Cos(float64(flutes)*ang)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + r0*mod*ca, y0, cz + r0*mod*sa}
		ring1[i] = [3]float64{cx + r1*mod*ca, y1, cz + r1*mod*sa}
	}
	circ := max(0.05, math.Pi*(r0+r1))
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		b.AddTri(ring0[i], ring1[ni], ring0[ni], [2]float64{u0, 0}, [2]float64{u1, h}, [2]float64{u1, 0})
		b.AddTri(ring0[i], ring1[i], ring1[ni], [2]float64{u0, 0}, [2]float64{u0, h}, [2]float64{u1, h})
	}
}

// addFlutedCap closes the top of a fluted column at height y with a shallow cone that rises by rise in the middle, into whatever stands on the column, so that it shares no plane with it.
func (b *pyrmMeshBuilder) addFlutedCap(cx, cz, y, r, rise, fluteAmp float64, flutes, segs int) {
	at := func(i int) ([3]float64, [2]float64) {
		ang := 2.0 * math.Pi * float64(i%segs) / float64(segs)
		rr := r * (1.0 + fluteAmp*math.Cos(float64(flutes)*ang))
		x, z := rr*math.Cos(ang), rr*math.Sin(ang)
		return [3]float64{cx + x, y, cz + z}, [2]float64{x, z}
	}
	for i := range segs {
		p0, uv0 := at(i)
		p1, uv1 := at(i + 1)
		b.AddTri([3]float64{cx, y + rise, cz}, p1, p0, [2]float64{0, 0}, uv1, uv0)
	}
}

func (b *pyrmMeshBuilder) AddSphere(center [3]float64, radius float64, lonSegs, latSegs int) {
	if radius <= 1e-5 {
		return
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	if latSegs < 4 {
		latSegs = 4
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		theta := math.Pi * float64(lat) / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		grid[lat] = make([][3]float64, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			phi := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			sp, cp := math.Sin(phi), math.Cos(phi)
			grid[lat][lon] = [3]float64{
				center[0] + radius*st*cp,
				center[1] + radius*ct,
				center[2] + radius*st*sp,
			}
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][lon+1]
			e := grid[lat][lon+1]
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *pyrmMeshBuilder) AddTorusArc(center [3]float64, majorR, minorR float64, startAng, endAng float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 3 {
		majSegs = 3
	}
	if minSegs < 4 {
		minSegs = 4
	}
	fullLoop := math.Abs((endAng-startAng)-2.0*math.Pi) < 1e-4
	steps := majSegs
	if !fullLoop {
		steps = majSegs + 1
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
			grid[i][j] = pyrmVecAdd(pyrmRotEuler(local, rx, ry, rz), center)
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

// addArchSlab builds a vertical rounded-top (lunette) slab for Egyptian steles.
func (b *pyrmMeshBuilder) addArchSlab(ox, oz, yaw, yBase, rectH, width, depth float64, arcSegs int) {
	if arcSegs < 6 {
		arcSegs = 6
	}
	hw := width * 0.5
	hd := depth * 0.5
	// Rectangular body below the arch.
	if rectH > 1e-4 {
		c := pyrmXform(ox, oz, yaw, [3]float64{0, yBase + rectH*0.5, 0})
		b.AddBox(c, [3]float64{width, rectH, depth}, 0, yaw, 0)
	}
	// Semicircular lunette cap centered at y = yBase + rectH with radius hw.
	archY := yBase + rectH
	frontCenter := pyrmXform(ox, oz, yaw, [3]float64{0, archY, hd})
	backCenter := pyrmXform(ox, oz, yaw, [3]float64{0, archY, -hd})
	for i := 0; i < arcSegs; i++ {
		a0 := math.Pi * float64(i) / float64(arcSegs)
		a1 := math.Pi * float64(i+1) / float64(arcSegs)
		x0, y0 := hw*math.Cos(a0), archY+hw*math.Sin(a0)
		x1, y1 := hw*math.Cos(a1), archY+hw*math.Sin(a1)
		f0 := pyrmXform(ox, oz, yaw, [3]float64{x0, y0, hd})
		f1 := pyrmXform(ox, oz, yaw, [3]float64{x1, y1, hd})
		k0 := pyrmXform(ox, oz, yaw, [3]float64{x0, y0, -hd})
		k1 := pyrmXform(ox, oz, yaw, [3]float64{x1, y1, -hd})
		// Front face (+Z)
		b.AddTri(frontCenter, f0, f1,
			[2]float64{0.5, 0},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 * math.Sin(a0)},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 * math.Sin(a1)})
		// Back face (-Z)
		b.AddTri(backCenter, k1, k0,
			[2]float64{0.5, 0},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 * math.Sin(a1)},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 * math.Sin(a0)})
		// Curved outer rim
		b.AddQuad(f0, k0, k1, f1, depth, hw*math.Pi/float64(arcSegs))
	}
}

func (b *pyrmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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

func pyrmSetBoundsY(bs *pyrmBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range pyrmAllBuilders(bs) {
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

// pyrmAddBrazier builds a standing Egyptian tripod or pedestal brazier with a glowing flame core.
func pyrmAddBrazier(bs *pyrmBuilderSet, cx, yBase, cz, scale float64) {
	// Stepped dark basalt foot
	bs.darkBasalt.AddCylinderBetween(
		[3]float64{cx, yBase, cz},
		[3]float64{cx, yBase + 0.14*scale, cz},
		0.24*scale, 0.19*scale, 8, true, true,
	)
	// Three splayed gilded tripod legs
	bowlY := yBase + 0.72*scale
	for i := 0; i < 3; i++ {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		p0 := [3]float64{cx + 0.19*scale*math.Cos(ang), yBase + 0.12*scale, cz + 0.19*scale*math.Sin(ang)}
		p1 := [3]float64{cx + 0.22*scale*math.Cos(ang), bowlY, cz + 0.22*scale*math.Sin(ang)}
		bs.burnishedGold.AddCylinderBetween(p0, p1, 0.028*scale, 0.024*scale, 6, true, true)
	}
	// Decorative turquoise ring collar at mid-height
	bs.turquoiseFaience.AddTorusArc([3]float64{cx, yBase + 0.44*scale, cz}, 0.17*scale, 0.024*scale, 0, 2*math.Pi, 12, 6, 0, 0, 0)
	// Flared basalt fire bowl with gilded rim
	bs.darkBasalt.AddCylinderBetween(
		[3]float64{cx, bowlY - 0.06*scale, cz},
		[3]float64{cx, bowlY + 0.16*scale, cz},
		0.14*scale, 0.27*scale, 10, true, true,
	)
	bs.burnishedGold.AddTorusArc([3]float64{cx, bowlY + 0.16*scale, cz}, 0.26*scale, 0.028*scale, 0, 2*math.Pi, 12, 6, 0, 0, 0)
	// Glowing embers and layered flame tongues
	bs.brazierFlame.AddSphere([3]float64{cx, bowlY + 0.19*scale, cz}, 0.15*scale, 8, 6)
	bs.brazierFlame.AddCylinderBetween(
		[3]float64{cx, bowlY + 0.20*scale, cz},
		[3]float64{cx, bowlY + 0.46*scale, cz},
		0.11*scale, 0.01*scale, 7, false, true,
	)
}

// pyrmAddWingedSun builds a sculpted Egyptian winged sun disk mounted facing +Z (rotated by yaw).
func pyrmAddWingedSun(bs *pyrmBuilderSet, ox, oz, yaw, yCenter, zOffset, span, height float64) {
	sunR := height * 0.44
	sunC := pyrmXform(ox, oz, yaw, [3]float64{0, yCenter, zOffset + 0.04})
	bs.burnishedGold.AddSphere(sunC, sunR, 10, 8)
	// Flanking uraeus cobra loops
	for _, side := range []float64{-1, 1} {
		uC := pyrmXform(ox, oz, yaw, [3]float64{side * sunR * 1.15, yCenter - sunR*0.18, zOffset + 0.03})
		bs.lapisInlay.AddSphere(uC, sunR*0.36, 8, 6)
	}
	// Layered feather wings in gold, lapis, and turquoise
	wingSegs := 5
	halfSpan := span * 0.5
	for _, side := range []float64{-1, 1} {
		for i := 0; i < wingSegs; i++ {
			t0 := float64(i) / float64(wingSegs)
			t1 := float64(i+1) / float64(wingSegs)
			tm := 0.5 * (t0 + t1)
			xPos := side * (sunR*1.1 + tm*(halfSpan-sunR*1.1))
			segW := (halfSpan - sunR*1.1) / float64(wingSegs) * 1.08
			segH := height * (0.42 - 0.18*tm)
			drop := -height * 0.14 * tm * tm
			cGold := pyrmXform(ox, oz, yaw, [3]float64{xPos, yCenter + segH*0.35 + drop, zOffset})
			bs.burnishedGold.AddBox(cGold, [3]float64{segW, segH * 0.52, 0.09}, 0, yaw, -side*0.08*tm)
			cLapis := pyrmXform(ox, oz, yaw, [3]float64{xPos, yCenter - segH*0.12 + drop, zOffset - 0.01})
			bs.lapisInlay.AddBox(cLapis, [3]float64{segW * 0.94, segH * 0.40, 0.07}, 0, yaw, -side*0.10*tm)
			cTurq := pyrmXform(ox, oz, yaw, [3]float64{xPos, yCenter - segH*0.50 + drop, zOffset - 0.02})
			bs.turquoiseFaience.AddBox(cTurq, [3]float64{segW * 0.88, segH * 0.32, 0.06}, 0, yaw, -side*0.12*tm)
		}
	}
}

// -----------------------------------------------------------------------------
// 1. Stepped Pyramid
// -----------------------------------------------------------------------------

func pyrmBuildSteppedPyramid(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// Ground plinth apron
	plinthH := height * 0.045
	bs.limestone.AddFrustumBox(ox, oz, 0, plinthH, width, depth, width*0.985, depth*0.985, yaw)

	// 6 stepped limestone tiers tapering upward
	tiers := 6
	tierBodyH := height * 0.785
	curY := plinthH
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		tH := tierBodyH / float64(tiers)
		bw := width * (0.94 - 0.72*t0)
		bd := depth * (0.94 - 0.72*t0)
		tw := bw * 0.945
		td := bd * 0.945
		bs.limestone.AddFrustumBox(ox, oz, curY, curY+tH, bw, bd, tw, td, yaw)
		// Carved red-granite coping band at the top of each tier
		bandH := tH * 0.13
		bs.redGranite.AddFrustumBox(ox, oz, curY+tH-bandH, curY+tH+0.02, tw*1.015, td*1.015, tw*1.005, td*1.005, yaw)
		// Subtle lapis/gold accent strips on alternating upper tiers
		if i == 2 || i == 4 {
			bs.lapisInlay.AddFrustumBox(ox, oz, curY+tH*0.42, curY+tH*0.52, (bw+tw)*0.505, (bd+td)*0.505, (bw+tw)*0.50, (bd+td)*0.50, yaw)
		}
		_ = t1
		curY += tH
	}

	// Crown sanctuary collar and gilded electrum pyramidion capstone
	topW := width * 0.20
	topD := depth * 0.20
	collarH := height * 0.032
	bs.darkBasalt.AddFrustumBox(ox, oz, curY, curY+collarH, topW*1.08, topD*1.08, topW*1.02, topD*1.02, yaw)
	bs.burnishedGold.AddFrustumBox(ox, oz, curY+collarH, height, topW, topD, 0, 0, yaw)

	// Central processional stairway ascending the front (+Z) face
	stairW := width * 0.18
	balustradeW := width * 0.036
	stairStartZ := depth * 0.50
	stairEndZ := depth * 0.14
	stairTopY := plinthH + tierBodyH*0.78
	steps := 22
	for i := 0; i < steps; i++ {
		f := float64(i) / float64(steps)
		sy0 := plinthH + f*(stairTopY-plinthH)
		sy1 := plinthH + float64(i+1)/float64(steps)*(stairTopY-plinthH)
		sz := stairStartZ + (stairEndZ-stairStartZ)*f
		stepD := (stairStartZ-stairEndZ)/float64(steps) + 0.18
		c := pyrmXform(ox, oz, yaw, [3]float64{0, 0.5 * (plinthH + sy1), sz})
		bs.limestone.AddBox(c, [3]float64{stairW, sy1 - plinthH, stepD}, 0, yaw, 0)
		// Red granite stair nosing
		nose := pyrmXform(ox, oz, yaw, [3]float64{0, sy1 - 0.03, sz + stepD*0.45})
		bs.redGranite.AddBox(nose, [3]float64{stairW * 0.96, 0.06, 0.09}, 0, yaw, 0)
		_ = sy0
	}
	// Flanking stepped balustrades along the stairway
	for _, side := range []float64{-1, 1} {
		bx := side * (stairW*0.5 + balustradeW*0.52)
		for i := 0; i < 6; i++ {
			f := float64(i) / 6.0
			by1 := plinthH + (f+0.20)*(stairTopY-plinthH)
			bz := stairStartZ + (stairEndZ-stairStartZ)*(f+0.08)
			segD := (stairStartZ - stairEndZ) / 5.4
			c := pyrmXform(ox, oz, yaw, [3]float64{bx, 0.5 * (plinthH + by1), bz})
			bs.redGranite.AddBox(c, [3]float64{balustradeW, by1 - plinthH, segD}, 0, yaw, 0)
			capC := pyrmXform(ox, oz, yaw, [3]float64{bx, by1 + 0.04, bz})
			bs.burnishedGold.AddBox(capC, [3]float64{balustradeW * 1.12, 0.08, segD * 1.02}, 0, yaw, 0)
		}
	}

	// Recessed monumental entrance portal at the lower-front base of the stairway
	portalZ := depth * 0.455
	portalW := stairW * 1.55
	portalH := height * 0.25
	// Flanking battered pylon jambs
	for _, side := range []float64{-1, 1} {
		px := side * (portalW * 0.44)
		pPos := pyrmXform(ox, oz, yaw, [3]float64{px, 0, portalZ})
		bs.limestone.AddFrustumBox(pPos[0], pPos[2], plinthH, plinthH+portalH, portalW*0.28, depth*0.10, portalW*0.22, depth*0.08, yaw)
		// Turquoise & gold trim strip on pylon face
		trimC := pyrmXform(ox, oz, yaw, [3]float64{px, plinthH + portalH*0.52, portalZ + depth*0.046})
		bs.turquoiseFaience.AddBox(trimC, [3]float64{portalW * 0.08, portalH * 0.62, 0.06}, 0, yaw, 0)
	}
	// Heavy cavetto lintel and winged sun disk over the portal
	lintelC := pyrmXform(ox, oz, yaw, [3]float64{0, plinthH + portalH + 0.22, portalZ})
	bs.redGranite.AddBox(lintelC, [3]float64{portalW * 1.24, 0.44, depth * 0.11}, 0, yaw, 0)
	cornicePos := pyrmXform(ox, oz, yaw, [3]float64{0, 0, portalZ})
	bs.limestone.AddFrustumBox(cornicePos[0], cornicePos[2], plinthH+portalH+0.44, plinthH+portalH+0.70, portalW*1.24, depth*0.11, portalW*1.36, depth*0.14, yaw)
	pyrmAddWingedSun(bs, ox, oz, yaw, plinthH+portalH+0.24, portalZ+depth*0.056, portalW*0.92, 0.34)

	// Recessed dark basalt inner doorway threshold and glowing sacred rune strip
	doorC := pyrmXform(ox, oz, yaw, [3]float64{0, plinthH + portalH*0.46, portalZ - depth*0.025})
	bs.darkBasalt.AddBox(doorC, [3]float64{portalW * 0.56, portalH * 0.88, depth * 0.04}, 0, yaw, 0)
	runeC := pyrmXform(ox, oz, yaw, [3]float64{0, plinthH + portalH*0.78, portalZ - depth*0.002})
	bs.curseRuneGlow.AddBox(runeC, [3]float64{portalW * 0.42, 0.12, 0.04}, 0, yaw, 0)

	// Twin flanking entrance braziers on pedestals
	for _, side := range []float64{-1, 1} {
		bPos := pyrmXform(ox, oz, yaw, [3]float64{side * (portalW*0.64 + rng.RangeF(0.0, 0.08)), 0, portalZ + depth*0.075})
		bs.limestone.AddFrustumBox(bPos[0], bPos[2], plinthH, plinthH+0.42, 0.66, 0.66, 0.54, 0.54, yaw)
		pyrmAddBrazier(bs, bPos[0], plinthH+0.42, bPos[2], 1.10)
	}
}

// -----------------------------------------------------------------------------
// 2. Granite Obelisk
// -----------------------------------------------------------------------------

func pyrmBuildGraniteObelisk(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// 3-tier stepped limestone & granite pedestal
	step1H := height * 0.055
	step2H := height * 0.050
	plinthH := height * 0.115
	bs.limestone.AddFrustumBox(ox, oz, 0, step1H, width, depth, width*0.96, depth*0.96, yaw)
	bs.limestone.AddFrustumBox(ox, oz, step1H, step1H+step2H, width*0.84, depth*0.84, width*0.80, depth*0.80, yaw)
	pedTopY := step1H + step2H + plinthH
	bs.redGranite.AddFrustumBox(ox, oz, step1H+step2H, pedTopY, width*0.66, depth*0.66, width*0.58, depth*0.58, yaw)

	// Gilded collar & lapis band between pedestal and monolith shaft
	collarH := height * 0.022
	bs.burnishedGold.AddFrustumBox(ox, oz, pedTopY, pedTopY+collarH, width*0.56, depth*0.56, width*0.52, depth*0.52, yaw)

	// Tall tapered red-granite monolith shaft
	shaftY0 := pedTopY + collarH
	shaftH := height * 0.655
	shaftY1 := shaftY0 + shaftH
	shaftBW := width * 0.44
	shaftBD := depth * 0.44
	shaftTW := width * 0.255
	shaftTD := depth * 0.255
	bs.redGranite.AddFrustumBox(ox, oz, shaftY0, shaftY1, shaftBW, shaftBD, shaftTW, shaftTD, yaw)

	// Recessed/raised cartouche and hieroglyphic relief bands on all 4 faces
	cartoucheCount := 5
	for i := 0; i < cartoucheCount; i++ {
		f := (float64(i) + 0.5) / float64(cartoucheCount)
		cy := shaftY0 + shaftH*(0.10+0.78*f)
		fw := shaftBW + (shaftTW-shaftBW)*(0.10+0.78*f)
		fd := shaftBD + (shaftTD-shaftBD)*(0.10+0.78*f)
		glyphH := shaftH * 0.085
		glyphW := fw * 0.34
		if i%2 == 0 {
			for _, side := range []float64{-1, 1} {
				pZ := pyrmXform(ox, oz, yaw, [3]float64{0, cy, side * (fd*0.5 + 0.015)})
				bs.burnishedGold.AddBox(pZ, [3]float64{glyphW, glyphH, 0.035}, 0, yaw, 0)
				pX := pyrmXform(ox, oz, yaw, [3]float64{side * (fw*0.5 + 0.015), cy, 0})
				bs.burnishedGold.AddBox(pX, [3]float64{0.035, glyphH, glyphW}, 0, yaw, 0)
			}
		} else {
			for _, side := range []float64{-1, 1} {
				pZ := pyrmXform(ox, oz, yaw, [3]float64{0, cy, side * (fd*0.5 + 0.015)})
				bs.lapisInlay.AddBox(pZ, [3]float64{glyphW * 0.85, glyphH * 0.92, 0.032}, 0, yaw, 0)
				pX := pyrmXform(ox, oz, yaw, [3]float64{side * (fw*0.5 + 0.015), cy, 0})
				bs.lapisInlay.AddBox(pX, [3]float64{0.032, glyphH * 0.92, glyphW * 0.85}, 0, yaw, 0)
			}
		}
	}

	// Glowing sacred rune band just below the pyramidion
	runeY0 := shaftY1 - height*0.022
	bs.curseRuneGlow.AddFrustumBox(ox, oz, runeY0, shaftY1, shaftTW*1.04, shaftTD*1.04, shaftTW*1.02, shaftTD*1.02, yaw)

	// Burnished electrum / gold pyramidion apex
	bs.burnishedGold.AddFrustumBox(ox, oz, shaftY1, height, shaftTW*1.03, shaftTD*1.03, 0, 0, yaw)

	// Four corner pedestal braziers / offering bowls
	cornerOff := width * 0.37
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cPos := pyrmXform(ox, oz, yaw, [3]float64{sx * cornerOff, 0, sz * cornerOff})
			pyrmAddBrazier(bs, cPos[0], step1H+step2H, cPos[2], 0.62+rng.RangeF(-0.02, 0.02))
		}
	}
}

// -----------------------------------------------------------------------------
// 3. Royal Tomb Sarcophagus
// -----------------------------------------------------------------------------

func pyrmBuildSarcophagus(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// 2-tier stepped alabaster & limestone dais
	dais1H := height * 0.12
	dais2H := height * 0.11
	daisTopY := dais1H + dais2H
	bs.limestone.AddFrustumBox(ox, oz, 0, dais1H, width, depth, width*0.97, depth*0.97, yaw)
	bs.alabaster.AddFrustumBox(ox, oz, dais1H, daisTopY, width*0.84, depth*0.86, width*0.81, depth*0.83, yaw)

	// Gold inlay border framing the upper dais
	bs.burnishedGold.AddFrustumBox(ox, oz, daisTopY-0.04, daisTopY+0.015, width*0.825, depth*0.845, width*0.815, depth*0.835, yaw)

	// Carved dark basalt sarcophagus coffer body
	cofW := width * 0.44
	cofD := depth * 0.64
	cofH := height * 0.42
	cofY1 := daisTopY + cofH
	bs.darkBasalt.AddFrustumBox(ox, oz, daisTopY, cofY1, cofW*0.94, cofD*0.95, cofW, cofD, yaw)

	// Cavetto gold cornice rim around the coffer lip
	corniceH := height * 0.065
	bs.burnishedGold.AddFrustumBox(ox, oz, cofY1, cofY1+corniceH, cofW*1.01, cofD*1.01, cofW*1.08, cofD*1.06, yaw)

	// Recessed lapis & turquoise hieroglyphic side panels on coffer flanks
	panelY := daisTopY + cofH*0.52
	for _, side := range []float64{-1, 1} {
		// Long sides (+X / -X)
		for i := 0; i < 3; i++ {
			fz := (float64(i) - 1.0) * cofD * 0.27
			pC := pyrmXform(ox, oz, yaw, [3]float64{side * (cofW*0.5 + 0.012), panelY, fz})
			if i == 1 {
				bs.lapisInlay.AddBox(pC, [3]float64{0.04, cofH * 0.56, cofD * 0.21}, 0, yaw, 0)
			} else {
				bs.turquoiseFaience.AddBox(pC, [3]float64{0.04, cofH * 0.56, cofD * 0.19}, 0, yaw, 0)
			}
			// Gold vertical divider
			divC := pyrmXform(ox, oz, yaw, [3]float64{side * (cofW*0.5 + 0.018), panelY, fz + cofD*0.13})
			if i < 2 {
				bs.burnishedGold.AddBox(divC, [3]float64{0.045, cofH * 0.64, 0.045}, 0, yaw, 0)
			}
		}
		// Head and foot ends (+Z / -Z)
		endC := pyrmXform(ox, oz, yaw, [3]float64{0, panelY, side * (cofD*0.5 + 0.012)})
		bs.lapisInlay.AddBox(endC, [3]float64{cofW * 0.58, cofH * 0.54, 0.04}, 0, yaw, 0)
	}

	// Ridged royal relief lid with sculpted pharaonic effigy silhouette
	lidY0 := cofY1 + corniceH
	lidH := height * 0.16
	bs.darkBasalt.AddFrustumBox(ox, oz, lidY0, lidY0+lidH*0.55, cofW*1.05, cofD*1.03, cofW*0.86, cofD*0.92, yaw)
	bs.burnishedGold.AddFrustumBox(ox, oz, lidY0+lidH*0.55, lidY0+lidH, cofW*0.78, cofD*0.86, cofW*0.48, cofD*0.74, yaw)

	// Sculpted nemes headdress & royal face relief at the -Z (head) end of the lid
	headZ := -cofD * 0.24
	headY := lidY0 + lidH + 0.07
	headC := pyrmXform(ox, oz, yaw, [3]float64{0, headY, headZ})
	bs.burnishedGold.AddBox(headC, [3]float64{cofW * 0.34, 0.18, cofD * 0.17}, 0, yaw, 0)
	// Nemes striped lappets in lapis lazuli
	for _, side := range []float64{-1, 1} {
		lapC := pyrmXform(ox, oz, yaw, [3]float64{side * cofW * 0.22, headY - 0.03, headZ + cofD*0.04})
		bs.lapisInlay.AddBox(lapC, [3]float64{cofW * 0.12, 0.12, cofD * 0.20}, 0, yaw, 0)
	}
	// Broad turquoise & gold pectoral collar and crossed royal scepter bars
	collarC := pyrmXform(ox, oz, yaw, [3]float64{0, lidY0 + lidH + 0.03, headZ + cofD*0.18})
	bs.turquoiseFaience.AddBox(collarC, [3]float64{cofW * 0.44, 0.08, cofD * 0.13}, 0, yaw, 0)
	for _, side := range []float64{-1, 1} {
		armC := pyrmXform(ox, oz, yaw, [3]float64{side * cofW * 0.08, lidY0 + lidH + 0.05, headZ + cofD*0.30})
		bs.burnishedGold.AddBox(armC, [3]float64{cofW * 0.28, 0.07, 0.07}, 0, yaw+side*0.52, 0)
	}
	// Glowing central cartouche rune seal along lower lid
	sealC := pyrmXform(ox, oz, yaw, [3]float64{0, lidY0 + lidH + 0.025, cofD * 0.18})
	bs.curseRuneGlow.AddBox(sealC, [3]float64{cofW * 0.14, 0.05, cofD * 0.28}, 0, yaw, 0)

	// 4 corner standing braziers guarding the dais
	bxOff := width * 0.41
	bzOff := depth * 0.42
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bPos := pyrmXform(ox, oz, yaw, [3]float64{sx * bxOff, 0, sz * bzOff})
			pyrmAddBrazier(bs, bPos[0], dais1H, bPos[2], 0.88+rng.RangeF(-0.03, 0.03))
		}
	}
}

// -----------------------------------------------------------------------------
// 4. Anubis Guardian Statue
// -----------------------------------------------------------------------------

func pyrmBuildAnubisStatue(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// Stepped carved sandstone plinth with gilded cornice
	base1H := height * 0.08
	plinthH := height * 0.19
	plinthTopY := base1H + plinthH
	bs.limestone.AddFrustumBox(ox, oz, 0, base1H, width, depth, width*0.95, depth*0.95, yaw)
	bs.limestone.AddFrustumBox(ox, oz, base1H, plinthTopY, width*0.86, depth*0.88, width*0.80, depth*0.82, yaw)
	bs.burnishedGold.AddFrustumBox(ox, oz, plinthTopY-0.06, plinthTopY+0.04, width*0.82, depth*0.84, width*0.86, depth*0.88, yaw)

	// Front cartouche inlay on plinth
	cartC := pyrmXform(ox, oz, yaw, [3]float64{0, base1H + plinthH*0.48, depth * 0.43})
	bs.lapisInlay.AddBox(cartC, [3]float64{width * 0.36, plinthH * 0.56, 0.05}, 0, yaw, 0)

	// Throne block behind the seated jackal guardian
	throneY0 := plinthTopY + 0.04
	throneH := height * 0.28
	throneZ := -depth * 0.12
	thronePos := pyrmXform(ox, oz, yaw, [3]float64{0, 0, throneZ})
	bs.redGranite.AddFrustumBox(thronePos[0], thronePos[2], throneY0, throneY0+throneH, width*0.62, depth*0.44, width*0.58, depth*0.40, yaw)
	// Back pillar (dorsal stele) behind torso
	backPos := pyrmXform(ox, oz, yaw, [3]float64{0, 0, -depth * 0.30})
	bs.limestone.AddFrustumBox(backPos[0], backPos[2], throneY0, height*0.84, width*0.34, depth*0.14, width*0.28, depth*0.12, yaw)

	// Seated dark-basalt guardian legs & kilted lap
	kneeZ := depth * 0.20
	lapY := throneY0 + throneH*0.88
	// Thighs & royal shendyt pleated kilt
	lapC := pyrmXform(ox, oz, yaw, [3]float64{0, lapY, depth * 0.04})
	bs.alabaster.AddBox(lapC, [3]float64{width * 0.52, height * 0.085, depth * 0.38}, 0, yaw, 0)
	kiltTabC := pyrmXform(ox, oz, yaw, [3]float64{0, throneY0 + throneH*0.46, kneeZ + 0.04})
	bs.burnishedGold.AddBox(kiltTabC, [3]float64{width * 0.15, throneH * 0.72, 0.06}, 0, yaw, 0)
	// Lower shins and feet resting on plinth
	for _, side := range []float64{-1, 1} {
		lx := side * width * 0.16
		pFoot := pyrmXform(ox, oz, yaw, [3]float64{lx, throneY0, kneeZ})
		pKnee := pyrmXform(ox, oz, yaw, [3]float64{lx, lapY, kneeZ - 0.04})
		bs.darkBasalt.AddCylinderBetween(pFoot, pKnee, width*0.095, width*0.105, 8, true, true)
		footC := pyrmXform(ox, oz, yaw, [3]float64{lx, throneY0 + 0.08, kneeZ + 0.14})
		bs.darkBasalt.AddBox(footC, [3]float64{width * 0.17, 0.16, depth * 0.20}, 0, yaw, 0)
		// Gold ankle cuff
		ankC := pyrmXform(ox, oz, yaw, [3]float64{lx, throneY0 + 0.18, kneeZ})
		bs.burnishedGold.AddTorusArc(ankC, width*0.102, 0.025, 0, 2*math.Pi, 10, 5, 0, 0, 0)
	}

	// Broad sculpted basalt torso tapering from waist to shoulders
	torsoY0 := lapY + height*0.04
	torsoY1 := height * 0.72
	torsoPos := pyrmXform(ox, oz, yaw, [3]float64{0, 0, -depth * 0.08})
	bs.darkBasalt.AddFrustumBox(torsoPos[0], torsoPos[2], torsoY0, torsoY1, width*0.36, depth*0.22, width*0.54, depth*0.26, yaw)

	// Broad lapis-and-gold usekh collar draped across chest and shoulders
	collarY := torsoY1 - height*0.055
	collarC := pyrmXform(ox, oz, yaw, [3]float64{0, collarY, -depth * 0.04})
	bs.lapisInlay.AddTorusArc(collarC, width*0.24, height*0.036, 0, 2*math.Pi, 14, 6, 0.16, yaw, 0)
	collarGoldC := pyrmXform(ox, oz, yaw, [3]float64{0, collarY - height*0.028, -depth * 0.02})
	bs.burnishedGold.AddTorusArc(collarGoldC, width*0.27, height*0.020, 0, 2*math.Pi, 14, 6, 0.18, yaw, 0)
	collarTurqC := pyrmXform(ox, oz, yaw, [3]float64{0, collarY + height*0.015, -depth * 0.05})
	bs.turquoiseFaience.AddTorusArc(collarTurqC, width*0.21, height*0.018, 0, 2*math.Pi, 14, 6, 0.14, yaw, 0)

	// Arms resting down onto the knees with gold armlets
	for _, side := range []float64{-1, 1} {
		sh := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.28, torsoY1 - height*0.04, -depth * 0.06})
		el := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.27, lapY + height*0.07, -depth * 0.02})
		hd := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.19, lapY + height*0.06, kneeZ - 0.04})
		bs.darkBasalt.AddCylinderBetween(sh, el, width*0.078, width*0.068, 8, true, true)
		bs.darkBasalt.AddCylinderBetween(el, hd, width*0.066, width*0.058, 8, true, true)
		armBand := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.275, 0.5 * (sh[1] + el[1]), -depth * 0.04})
		bs.burnishedGold.AddTorusArc(armBand, width*0.078, 0.022, 0, 2*math.Pi, 10, 5, 0, 0, 0)
	}

	// Ceremonial gilded Was scepter held vertically by the right hand
	staffX := width * 0.24
	staffZ := kneeZ + 0.06
	staffBot := pyrmXform(ox, oz, yaw, [3]float64{staffX, throneY0, staffZ})
	staffTop := pyrmXform(ox, oz, yaw, [3]float64{staffX, height * 0.84, staffZ})
	bs.burnishedGold.AddCylinderBetween(staffBot, staffTop, 0.032, 0.028, 8, true, true)
	staffHead := pyrmXform(ox, oz, yaw, [3]float64{staffX, height * 0.86, staffZ + 0.05})
	bs.burnishedGold.AddBox(staffHead, [3]float64{0.07, 0.16, 0.18}, 0.25, yaw, 0)

	// Stylized jackal head, nemes headcloth lappets, elongated snout, glowing eyes, and tall pointed ears
	neckBot := pyrmXform(ox, oz, yaw, [3]float64{0, torsoY1, -depth * 0.08})
	neckTop := pyrmXform(ox, oz, yaw, [3]float64{0, height * 0.78, -depth * 0.07})
	bs.darkBasalt.AddCylinderBetween(neckBot, neckTop, width*0.12, width*0.10, 8, true, true)

	headY := height * 0.81
	headC := pyrmXform(ox, oz, yaw, [3]float64{0, headY, -depth * 0.03})
	bs.darkBasalt.AddBox(headC, [3]float64{width * 0.24, height * 0.095, depth * 0.20}, 0, yaw, 0)

	// Nemes royal headcloth flaps flanking the head in gold & lapis
	for _, side := range []float64{-1, 1} {
		flapC := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.18, headY - height*0.05, -depth * 0.07})
		bs.lapisInlay.AddBox(flapC, [3]float64{width * 0.11, height * 0.17, depth * 0.16}, 0, yaw, side*0.12)
		stripeC := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.185, headY - height*0.03, -depth * 0.00})
		bs.burnishedGold.AddBox(stripeC, [3]float64{width * 0.09, height * 0.13, 0.04}, 0, yaw, side*0.12)
	}

	// Elongated jackal snout projecting forward (+Z)
	snoutBase := pyrmXform(ox, oz, yaw, [3]float64{0, headY - height*0.012, depth * 0.04})
	snoutTip := pyrmXform(ox, oz, yaw, [3]float64{0, headY - height*0.025, depth * 0.23})
	bs.darkBasalt.AddCylinderBetween(snoutBase, snoutTip, width*0.095, width*0.042, 6, true, true)
	// Lower jaw ridge
	jawC := pyrmXform(ox, oz, yaw, [3]float64{0, headY - height*0.042, depth * 0.12})
	bs.darkBasalt.AddBox(jawC, [3]float64{width * 0.11, height * 0.032, depth * 0.18}, 0.06, yaw, 0)

	// Glowing sacred eyes
	for _, side := range []float64{-1, 1} {
		eyeC := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.088, headY + height*0.012, depth * 0.055})
		bs.curseRuneGlow.AddSphere(eyeC, width*0.026, 7, 5)
	}

	// Tall erect pointed jackal ears reaching full height
	earSkew := rng.RangeF(0.04, 0.07)
	for _, side := range []float64{-1, 1} {
		earBase := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.085, headY + height*0.04, -depth * 0.06})
		earTip := pyrmXform(ox, oz, yaw, [3]float64{side * (width*0.105 + earSkew), height, -depth * 0.08})
		bs.darkBasalt.AddCylinderBetween(earBase, earTip, width*0.052, 0.012, 5, true, true)
		innerEar := pyrmXform(ox, oz, yaw, [3]float64{side * width * 0.092, headY + height*0.10, -depth * 0.04})
		bs.burnishedGold.AddBox(innerEar, [3]float64{width * 0.032, height * 0.095, 0.025}, 0, yaw, -side*0.06)
	}
}

// -----------------------------------------------------------------------------
// 5. Lotus Pillar
// -----------------------------------------------------------------------------

func pyrmBuildLotusPillar(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// Square limestone plinth & rounded cushion torus base
	plinthH := height * 0.055
	torusH := height * 0.045
	bs.limestone.AddFrustumBox(ox, oz, 0, plinthH, width*0.92, depth*0.92, width*0.88, depth*0.88, yaw)
	bs.redGranite.AddCylinderBetween(
		[3]float64{ox, plinthH, oz},
		[3]float64{ox, plinthH + torusH, oz},
		width*0.40, width*0.33, 16, true, true,
	)

	// Fluted / papyrus-bundled column shaft
	shaftY0 := plinthH + torusH
	shaftY1 := height * 0.72
	rBot := width * 0.29
	rTop := width * 0.24
	// Lower leaf-sheath flare
	sheathH := height * 0.08
	bs.limestone.AddFlutedColumn(ox, oz, shaftY0, shaftY0+sheathH, rBot*1.04, rBot*0.98, 0.045, 12, 24)
	bs.limestone.AddFlutedColumn(ox, oz, shaftY0+sheathH, shaftY1, rBot*0.98, rTop, 0.055, 12, 24)

	// Five incised necking binding rings in gold, lapis, and turquoise at top of shaft
	neckY0 := shaftY1 - height*0.045
	for i := 0; i < 5; i++ {
		ry := neckY0 + float64(i)*height*0.011
		ringR := rTop * 1.035
		switch i % 3 {
		case 0:
			bs.burnishedGold.AddTorusArc([3]float64{ox, ry, oz}, ringR, height*0.0055, 0, 2*math.Pi, 16, 6, 0, 0, 0)
		case 1:
			bs.lapisInlay.AddTorusArc([3]float64{ox, ry, oz}, ringR, height*0.0055, 0, 2*math.Pi, 16, 6, 0, 0, 0)
		default:
			bs.turquoiseFaience.AddTorusArc([3]float64{ox, ry, oz}, ringR, height*0.0055, 0, 2*math.Pi, 16, 6, 0, 0, 0)
		}
	}

	// Flared bell-shaped papyrus / lotus blossom capital with sculpted petals
	capY0 := shaftY1
	capY1 := height * 0.875
	capH := capY1 - capY0
	// Multi-ring flaring lotus bell
	bellSegs := 4
	for i := 0; i < bellSegs; i++ {
		f0 := float64(i) / float64(bellSegs)
		f1 := float64(i+1) / float64(bellSegs)
		y0 := capY0 + f0*capH
		y1 := capY0 + f1*capH
		rad0 := rTop + (width*0.44-rTop)*math.Pow(f0, 1.35)
		rad1 := rTop + (width*0.44-rTop)*math.Pow(f1, 1.35)
		bs.limestone.AddFlutedColumn(ox, oz, y0, y1, rad0, rad1, 0.06, 12, 24)
	}
	bs.limestone.addFlutedCap(ox, oz, capY1, width*0.44, height*0.02, 0.06, 12, 24)
	// Colored lotus petal inlays around the capital bell
	petalCount := 12
	for i := 0; i < petalCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(petalCount) + rng.RangeF(-0.005, 0.005)
		p0 := [3]float64{ox + rTop*1.04*math.Cos(ang), capY0 + capH*0.08, oz + rTop*1.04*math.Sin(ang)}
		p1 := [3]float64{ox + width*0.435*math.Cos(ang), capY1 - capH*0.06, oz + width*0.435*math.Sin(ang)}
		if i%2 == 0 {
			bs.turquoiseFaience.AddCylinderBetween(p0, p1, 0.036, 0.052, 6, true, true)
		} else {
			bs.lapisInlay.AddCylinderBetween(p0, p1, 0.032, 0.046, 6, true, true)
		}
	}
	// Gold capital rim ring
	bs.burnishedGold.AddTorusArc([3]float64{ox, capY1, oz}, width*0.43, 0.032, 0, 2*math.Pi, 18, 6, 0, 0, 0)

	// Square abacus block and heavy carved architrave with cavetto cornice
	abacusY1 := height * 0.915
	bs.redGranite.AddFrustumBox(ox, oz, capY1, abacusY1, width*0.58, depth*0.58, width*0.58, depth*0.58, yaw)
	bs.limestone.AddFrustumBox(ox, oz, abacusY1, height*0.975, width*0.92, depth*0.92, width*0.92, depth*0.92, yaw)
	bs.limestone.AddFrustumBox(ox, oz, height*0.975, height, width*0.92, depth*0.92, width, depth, yaw)
	// Gold & lapis architrave frieze band
	bs.burnishedGold.AddFrustumBox(ox, oz, abacusY1+0.04, abacusY1+0.11, width*0.935, depth*0.935, width*0.935, depth*0.935, yaw)
}

// -----------------------------------------------------------------------------
// 6. Canopic Altar
// -----------------------------------------------------------------------------

func pyrmBuildCanopicAltar(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// Stepped alabaster offering shrine base
	step1H := height * 0.09
	step2H := height * 0.08
	altarH := height * 0.44
	tableY := step1H + step2H + altarH
	bs.limestone.AddFrustumBox(ox, oz, 0, step1H, width, depth, width*0.96, depth*0.96, yaw)
	bs.alabaster.AddFrustumBox(ox, oz, step1H, step1H+step2H, width*0.86, depth*0.84, width*0.83, depth*0.81, yaw)

	// Main battered alabaster shrine body
	bs.alabaster.AddFrustumBox(ox, oz, step1H+step2H, tableY-0.12, width*0.76, depth*0.66, width*0.71, depth*0.61, yaw)
	// Flared cavetto cornice & gilded tabletop rim
	bs.alabaster.AddFrustumBox(ox, oz, tableY-0.12, tableY, width*0.71, depth*0.61, width*0.84, depth*0.74, yaw)
	bs.burnishedGold.AddFrustumBox(ox, oz, tableY-0.03, tableY+0.025, width*0.83, depth*0.73, width*0.84, depth*0.74, yaw)

	// Front lapis & turquoise inlaid frieze panels
	friezeY := step1H + step2H + altarH*0.52
	friezeC := pyrmXform(ox, oz, yaw, [3]float64{0, friezeY, depth*0.32 + 0.01})
	bs.lapisInlay.AddBox(friezeC, [3]float64{width * 0.56, altarH * 0.48, 0.04}, 0, yaw, 0)
	friezeInner := pyrmXform(ox, oz, yaw, [3]float64{0, friezeY, depth*0.32 + 0.028})
	bs.turquoiseFaience.AddBox(friezeInner, [3]float64{width * 0.44, altarH * 0.26, 0.03}, 0, yaw, 0)
	pyrmAddWingedSun(bs, ox, oz, yaw, tableY-0.14, depth*0.35, width*0.62, 0.16)

	// 4 gold-capped alabaster canopic jars arranged in a ritual arc along the rear table
	jarTopY := tableY + 0.025
	jarH := height * 0.25
	for i := 0; i < 4; i++ {
		t := float64(i)/3.0 - 0.5 // -0.5 .. +0.5
		jx := t * width * 0.58
		jz := -depth*0.12 + math.Abs(t)*depth*0.09
		jPos := pyrmXform(ox, oz, yaw, [3]float64{jx, 0, jz})
		// Tapered alabaster jar belly (foot -> widest shoulder -> neck)
		bs.alabaster.AddCylinderBetween(
			[3]float64{jPos[0], jarTopY, jPos[2]},
			[3]float64{jPos[0], jarTopY + jarH*0.72, jPos[2]},
			0.095, 0.145, 12, true, true,
		)
		bs.alabaster.AddCylinderBetween(
			[3]float64{jPos[0], jarTopY + jarH*0.72, jPos[2]},
			[3]float64{jPos[0], jarTopY + jarH, jPos[2]},
			0.145, 0.105, 12, true, true,
		)
		// Turquoise & lapis painted collar band around jar shoulder
		bs.turquoiseFaience.AddTorusArc([3]float64{jPos[0], jarTopY + jarH*0.76, jPos[2]}, 0.140, 0.015, 0, 2*math.Pi, 12, 5, 0, 0, 0)
		// Burnished gold sculpted deity lid (4 Sons of Horus silhouettes)
		lidY := jarTopY + jarH
		bs.burnishedGold.AddSphere([3]float64{jPos[0], lidY + 0.09, jPos[2]}, 0.105, 10, 8)
		switch i {
		case 0: // Jackal (Duamutef) — pointed ears + snout
			for _, s := range []float64{-1, 1} {
				p0 := pyrmXform(ox, oz, yaw, [3]float64{jx + s*0.045, lidY + 0.16, jz - 0.01})
				p1 := pyrmXform(ox, oz, yaw, [3]float64{jx + s*0.055, lidY + 0.28, jz - 0.02})
				bs.burnishedGold.AddCylinderBetween(p0, p1, 0.024, 0.008, 5, true, true)
			}
			sn0 := pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.09, jz + 0.07})
			sn1 := pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.07, jz + 0.16})
			bs.burnishedGold.AddCylinderBetween(sn0, sn1, 0.042, 0.020, 6, true, true)
		case 1: // Falcon (Qebehsenuef) — curved beak + solar crown
			bk0 := pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.10, jz + 0.08})
			bk1 := pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.06, jz + 0.15})
			bs.burnishedGold.AddCylinderBetween(bk0, bk1, 0.036, 0.012, 6, true, true)
			bs.lapisInlay.AddSphere(pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.22, jz}), 0.052, 8, 6)
		case 2: // Baboon (Hapi) — broad mane & muzzle
			bs.lapisInlay.AddTorusArc([3]float64{jPos[0], lidY + 0.08, jPos[2]}, 0.11, 0.032, 0, 2*math.Pi, 10, 5, 0, 0, 0)
			mz := pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.08, jz + 0.10})
			bs.burnishedGold.AddBox(mz, [3]float64{0.085, 0.07, 0.09}, 0, yaw, 0)
		case 3: // Human (Imsety) — nemes headdress & beard
			for _, s := range []float64{-1, 1} {
				nem := pyrmXform(ox, oz, yaw, [3]float64{jx + s*0.095, lidY + 0.06, jz})
				bs.lapisInlay.AddBox(nem, [3]float64{0.045, 0.12, 0.08}, 0, yaw, 0)
			}
			bd := pyrmXform(ox, oz, yaw, [3]float64{jx, lidY + 0.01, jz + 0.105})
			bs.burnishedGold.AddBox(bd, [3]float64{0.035, 0.09, 0.035}, 0, yaw, 0)
		}
	}

	// Central glowing incense brazier at the front of the altar table
	incPos := pyrmXform(ox, oz, yaw, [3]float64{rng.RangeF(-0.02, 0.02), 0, depth * 0.14})
	bs.darkBasalt.AddCylinderBetween(
		[3]float64{incPos[0], jarTopY, incPos[2]},
		[3]float64{incPos[0], jarTopY + 0.14, incPos[2]},
		0.14, 0.24, 12, true, true,
	)
	bs.burnishedGold.AddTorusArc([3]float64{incPos[0], jarTopY + 0.14, incPos[2]}, 0.23, 0.024, 0, 2*math.Pi, 12, 6, 0, 0, 0)
	bs.brazierFlame.AddSphere([3]float64{incPos[0], jarTopY + 0.17, incPos[2]}, 0.13, 8, 6)
	bs.brazierFlame.AddCylinderBetween(
		[3]float64{incPos[0], jarTopY + 0.18, incPos[2]},
		[3]float64{incPos[0], jarTopY + 0.40, incPos[2]},
		0.09, 0.01, 7, false, true,
	)
}

// -----------------------------------------------------------------------------
// 7. Hieroglyph Stele
// -----------------------------------------------------------------------------

func pyrmBuildHieroglyphStele(bs *pyrmBuilderSet, ox, oz, yaw, width, depth, height float64, rng *pyrmRNG) {
	// Stepped limestone plinth with offering shelf projecting forward (+Z)
	baseH := height * 0.085
	plinthH := height * 0.095
	plinthTopY := baseH + plinthH
	bs.limestone.AddFrustumBox(ox, oz, 0, baseH, width, depth, width*0.95, depth*0.95, yaw)
	bs.redGranite.AddFrustumBox(ox, oz, baseH, plinthTopY, width*0.86, depth*0.78, width*0.82, depth*0.74, yaw)

	// Rounded-top carved limestone tablet monument
	tabletW := width * 0.64
	tabletD := depth * 0.34
	tabletRectH := height*0.64 - tabletW*0.5
	if tabletRectH < height*0.25 {
		tabletRectH = height * 0.25
	}
	bs.limestone.addArchSlab(ox, oz, yaw, plinthTopY, tabletRectH, tabletW, tabletD, 14)

	// Flanking battered framing pilasters with lapis & turquoise inlay strips
	pilasterH := height * 0.66
	for _, side := range []float64{-1, 1} {
		px := side * (tabletW*0.5 + width*0.10)
		pPos := pyrmXform(ox, oz, yaw, [3]float64{px, 0, 0})
		bs.redGranite.AddFrustumBox(pPos[0], pPos[2], plinthTopY, plinthTopY+pilasterH, width*0.18, depth*0.42, width*0.15, depth*0.36, yaw)
		inlayC := pyrmXform(ox, oz, yaw, [3]float64{px, plinthTopY + pilasterH*0.50, depth * 0.20})
		bs.turquoiseFaience.AddBox(inlayC, [3]float64{width * 0.055, pilasterH * 0.78, 0.04}, 0, yaw, 0)
	}

	// Gilded winged-sun cornice crowning the stele frame
	corniceY0 := plinthTopY + pilasterH
	corniceH := height - corniceY0
	bs.limestone.AddFrustumBox(ox, oz, corniceY0, corniceY0+corniceH*0.52, width*0.92, depth*0.46, width*1.04, depth*0.56, yaw)
	bs.burnishedGold.AddFrustumBox(ox, oz, corniceY0+corniceH*0.52, height, width*1.02, depth*0.55, width*1.00, depth*0.53, yaw)
	pyrmAddWingedSun(bs, ox, oz, yaw, corniceY0+corniceH*0.32, depth*0.28, width*0.86, corniceH*0.56)

	// Horizontal register divider bars and geometric carved hieroglyph / cartouche relief blocks
	registers := 5
	for r := 0; r < registers; r++ {
		ry := plinthTopY + tabletRectH*(0.14+0.78*float64(r)/float64(registers-1))
		barC := pyrmXform(ox, oz, yaw, [3]float64{0, ry, tabletD*0.5 + 0.015})
		bs.burnishedGold.AddBox(barC, [3]float64{tabletW * 0.84, 0.036, 0.035}, 0, yaw, 0)
		// Sculpted glyph blocks inside each register
		if r < registers-1 {
			midY := ry + tabletRectH*0.78/float64(registers-1)*0.5
			cols := 5
			for c := 0; c < cols; c++ {
				gx := (float64(c)/float64(cols-1) - 0.5) * tabletW * 0.68
				gw := tabletW * (0.075 + 0.025*rng.Unit())
				gh := tabletRectH * 0.105
				gC := pyrmXform(ox, oz, yaw, [3]float64{gx, midY, tabletD*0.5 + 0.018})
				switch (r + c) % 3 {
				case 0:
					bs.lapisInlay.AddBox(gC, [3]float64{gw, gh, 0.032}, 0, yaw, 0)
				case 1:
					bs.burnishedGold.AddBox(gC, [3]float64{gw * 0.85, gh * 0.9, 0.035}, 0, yaw, 0)
				default:
					bs.curseRuneGlow.AddBox(gC, [3]float64{gw * 0.72, gh * 0.78, 0.030}, 0, yaw, 0)
				}
			}
		}
	}

	// Lunette emblem (solar disk + crescent) inside the rounded arch top
	lunC := pyrmXform(ox, oz, yaw, [3]float64{0, plinthTopY + tabletRectH + tabletW*0.18, tabletD*0.5 + 0.02})
	bs.burnishedGold.AddSphere(lunC, tabletW*0.12, 10, 8)
	bs.curseRuneGlow.AddTorusArc(lunC, tabletW*0.16, 0.022, 0, 2*math.Pi, 14, 6, math.Pi*0.5, yaw, 0)

	// Small offering bowl with glowing incense resting on the front plinth ledge
	bowlPos := pyrmXform(ox, oz, yaw, [3]float64{0, 0, depth * 0.34})
	bs.alabaster.AddCylinderBetween(
		[3]float64{bowlPos[0], plinthTopY, bowlPos[2]},
		[3]float64{bowlPos[0], plinthTopY + 0.14, bowlPos[2]},
		0.14, 0.22, 10, true, true,
	)
	bs.brazierFlame.AddSphere([3]float64{bowlPos[0], plinthTopY + 0.17, bowlPos[2]}, 0.10, 8, 6)
}

// -----------------------------------------------------------------------------
// 8. Royal Tomb Chamber Vignette
// -----------------------------------------------------------------------------

func pyrmBuildTombChamber(bs *pyrmBuilderSet, width, depth, height float64, rng *pyrmRNG) {
	// 1. Flagstone temple floor slab with inlaid red-granite border & gold/lapis processional runner
	floorH := 0.26
	bs.limestone.AddFrustumBox(0, 0, 0, floorH, width, depth, width*0.99, depth*0.99, 0)
	// Inlaid central processional carpet strip
	bs.redGranite.AddBox([3]float64{0, floorH + 0.012, 0.20}, [3]float64{width * 0.24, 0.024, depth * 0.86}, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		bs.burnishedGold.AddBox([3]float64{side * width * 0.125, floorH + 0.018, 0.20}, [3]float64{0.09, 0.032, depth * 0.86}, 0, 0, 0)
		bs.lapisInlay.AddBox([3]float64{side * width * 0.145, floorH + 0.015, 0.20}, [3]float64{0.07, 0.026, depth * 0.86}, 0, 0, 0)
	}

	// 2. Back sanctuary wall (-Z) with battered buttresses, cavetto cornice, and winged-sun relief
	backZ := -depth * 0.44
	wallH := height * 0.76
	bs.limestone.AddFrustumBox(0, backZ, floorH, floorH+wallH, width*0.92, 0.88, width*0.88, 0.68, 0)
	bs.limestone.AddFrustumBox(0, backZ, floorH+wallH, floorH+wallH+0.42, width*0.88, 0.68, width*0.94, 0.86, 0)
	bs.burnishedGold.AddBox([3]float64{0, floorH + wallH + 0.02, backZ + 0.37}, [3]float64{width * 0.86, 0.12, 0.08}, 0, 0, 0)
	bs.turquoiseFaience.AddBox([3]float64{0, floorH + wallH - 0.16, backZ + 0.36}, [3]float64{width * 0.84, 0.14, 0.06}, 0, 0, 0)
	pyrmAddWingedSun(bs, 0, backZ, 0, floorH+wallH-0.65, 0.42, width*0.36, 0.56)

	// Low side dado walls flanking the chamber (+X / -X) for grounded framing
	for _, side := range []float64{-1, 1} {
		wx := side * width * 0.46
		bs.limestone.AddFrustumBox(wx, -depth*0.04, floorH, floorH+1.25, 0.62, depth*0.82, 0.52, depth*0.80, 0)
		bs.redGranite.AddBox([3]float64{wx, floorH + 1.29, -depth * 0.04}, [3]float64{0.58, 0.08, depth * 0.81}, 0, 0, 0)
	}

	// 3. Central royal sarcophagus resting on the chamber floor
	pyrmBuildSarcophagus(bs, 0, -0.35, 0, 2.85, 4.10, 2.15, rng)

	// 4. Four monumental lotus pillars flanking the burial hall with connecting architrave beams
	pillarPositions := [4][2]float64{
		{-4.10, -2.90},
		{4.10, -2.90},
		{-4.10, 2.90},
		{4.10, 2.90},
	}
	pillarH := height * 0.94
	for _, pp := range pillarPositions {
		pyrmBuildLotusPillar(bs, pp[0], pp[1], 0, 1.85, 1.85, pillarH, rng)
	}
	// Longitudinal stone architrave beams spanning front-to-back pillars on both flanks
	for _, side := range []float64{-1, 1} {
		bs.limestone.AddBox([3]float64{side * 4.10, pillarH - 0.24, 0}, [3]float64{1.25, 0.52, 7.60}, 0, 0, 0)
		bs.burnishedGold.AddBox([3]float64{side * 4.10, pillarH - 0.46, 0}, [3]float64{1.28, 0.08, 7.62}, 0, 0, 0)
	}

	// 5. Twin Anubis guardian statues flanking the southern approach, angled slightly inward
	pyrmBuildAnubisStatue(bs, -3.55, 5.10, 0.28, 1.95, 2.65, 4.15, rng)
	pyrmBuildAnubisStatue(bs, 3.55, 5.10, -0.28, 1.95, 2.65, 4.15, rng)

	// 6. Canopic altar set against the rear sanctuary wall behind the sarcophagus
	pyrmBuildCanopicAltar(bs, 0, -4.35, 0, 2.70, 1.85, 2.20, rng)

	// 7. Flanking hieroglyph steles set into the back sanctuary wings
	pyrmBuildHieroglyphStele(bs, -3.50, -4.90, 0.14, 1.85, 1.05, 3.35, rng)
	pyrmBuildHieroglyphStele(bs, 3.50, -4.90, -0.14, 1.85, 1.05, 3.35, rng)

	// 8. Glowing wall/dado braziers illuminating the side aisles
	for _, side := range []float64{-1, 1} {
		for _, bz := range []float64{-3.60, 0.0, 3.60} {
			pyrmAddBrazier(bs, side*width*0.44, floorH+1.33, bz, 0.92)
		}
	}
}

// BuildPyramid generates a procedural Ancient Egyptian pyramid, obelisk, or royal tomb prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildPyramid(opts PyramidOptions) (*scenemodel.Built, PyramidReport, error) {
	norm, err := pyrmResolveOptions(opts)
	if err != nil {
		return nil, PyramidReport{}, err
	}

	rng := pyrmNewRNG(norm.seed)
	var bs pyrmBuilderSet

	switch norm.preset {
	case PyramidTypeSteppedPyramid:
		pyrmBuildSteppedPyramid(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeGraniteObelisk:
		pyrmBuildGraniteObelisk(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeSarcophagus:
		pyrmBuildSarcophagus(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeAnubisStatue:
		pyrmBuildAnubisStatue(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeLotusPillar:
		pyrmBuildLotusPillar(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeCanopicAltar:
		pyrmBuildCanopicAltar(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeHieroglyphStele:
		pyrmBuildHieroglyphStele(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PyramidTypeTombChamber:
		pyrmBuildTombChamber(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := pyrmSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range pyrmAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type pyrmSlot struct {
		name      string
		builder   *pyrmMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []pyrmSlot{
		{
			name:      "limestone",
			builder:   &bs.limestone,
			color:     pal.limestone,
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "red_granite",
			builder:   &bs.redGranite,
			color:     pal.redGranite,
			roughness: 0.58,
			metallic:  0.05,
		},
		{
			name:      "dark_basalt",
			builder:   &bs.darkBasalt,
			color:     pal.darkBasalt,
			roughness: 0.38,
			metallic:  0.12,
		},
		{
			name:      "burnished_gold",
			builder:   &bs.burnishedGold,
			color:     pal.burnishedGold,
			roughness: 0.22,
			metallic:  0.92,
		},
		{
			name:      "lapis_inlay",
			builder:   &bs.lapisInlay,
			color:     pal.lapisInlay,
			roughness: 0.32,
			metallic:  0.08,
		},
		{
			name:      "turquoise_faience",
			builder:   &bs.turquoiseFaience,
			color:     pal.turquoiseFaience,
			roughness: 0.26,
			metallic:  0.06,
		},
		{
			name:      "alabaster",
			builder:   &bs.alabaster,
			color:     pal.alabaster,
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "brazier_flame",
			builder:   &bs.brazierFlame,
			color:     pal.brazierBase,
			roughness: 0.16,
			metallic:  0.0,
			emissive:  pal.brazierEmit,
		},
		{
			name:      "curse_rune_glow",
			builder:   &bs.curseRuneGlow,
			color:     pal.runeBase,
			roughness: 0.14,
			metallic:  0.04,
			emissive:  pal.runeEmit,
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
			return nil, PyramidReport{}, fmt.Errorf("scene: pyramid %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, PyramidReport{}, fmt.Errorf("scene: pyramid %q produced no geometry", norm.preset)
	}

	nodeName := "pyramid_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PyramidReport{}, err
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

	report := PyramidReport{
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

// BuildPyramidSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated Ancient Egyptian
// GLB asset under desert sun or royal tomb chamber lighting with hero framing.
func BuildPyramidSceneDoc(glbRelPath string, report PyramidReport) *sceneformat.SceneDoc {
	_, pal, err := pyrmResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = pyrmResolveStyle(DefaultPyramidStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.65)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := pyrmLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.76)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "pyramid_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    pyrmRoundF32(camX),
			Y:    pyrmRoundF32(camY),
			PosZ: pyrmRoundF32(camZ),
			RotX: pyrmRoundF32(camPitch),
			RotY: pyrmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "desert_sun_key",
			Name: "Desert Sun Key Light",
			X:    pyrmRoundF32(cx - dist*0.58),
			Y:    pyrmRoundF32(cy + dist*1.08),
			PosZ: pyrmRoundF32(cz + dist*0.60),
			RotX: -0.72,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "temple_rim",
			Name: "Temple Rim Light",
			X:    pyrmRoundF32(cx + dist*0.80),
			Y:    pyrmRoundF32(cy + dist*0.50),
			PosZ: pyrmRoundF32(cz - dist*0.74),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "brazier_accent",
			Name: "Brazier & Torchlight Accent",
			X:    pyrmRoundF32(cx + spanX*0.14),
			Y:    pyrmRoundF32(max(1.20, spanY*0.58)),
			PosZ: pyrmRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     pyrmRoundF32(max(7.0, radius*3.6)),
			},
		},
		{
			ID:    modelID,
			Name:  "Pyramid " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Ancient Egypt - " + report.Type,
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

// BuildPyramidSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated Ancient Egyptian asset.
func BuildPyramidSceneYAML(glbRelPath string, report PyramidReport) ([]byte, error) {
	doc := BuildPyramidSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate pyramid scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode pyramid scene: %w", err)
	}
	return raw, nil
}

func pyrmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(pyrmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func pyrmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
