package scenetemple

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

// Supported procedural vintage post office and mailroom prop presets for BuildPostoffice.
const (
	PostofficeTypePOBoxWall      = "pobox-wall"
	PostofficeTypeTellerWindow   = "teller-window"
	PostofficeTypeSortingRack    = "sorting-rack"
	PostofficeTypePillarMailbox  = "pillar-mailbox"
	PostofficeTypeParcelScale    = "parcel-scale"
	PostofficeTypeMailCart       = "mail-cart"
	PostofficeTypeWritingDesk    = "writing-desk"
	PostofficeTypePostOfficeHall = "post-office-hall"
)

// Supported material and lighting styles for BuildPostoffice.
const (
	PostofficeStyleFederalBrass  = "federal-brass"
	PostofficeStyleRoyalCrimson  = "royal-crimson"
	PostofficeStyleParisianCream = "parisian-cream"
	PostofficeStyleNordicOak     = "nordic-oak"
)

// Defaults for procedural vintage post office asset generation.
const (
	DefaultPostofficeType  = PostofficeTypePOBoxWall
	DefaultPostofficeStyle = PostofficeStyleFederalBrass
	DefaultPostofficeSeed  = int64(1)
)

// PostofficeTypes returns all 8 supported post office prop presets in canonical order.
func PostofficeTypes() []string {
	return []string{
		PostofficeTypePOBoxWall,
		PostofficeTypeTellerWindow,
		PostofficeTypeSortingRack,
		PostofficeTypePillarMailbox,
		PostofficeTypeParcelScale,
		PostofficeTypeMailCart,
		PostofficeTypeWritingDesk,
		PostofficeTypePostOfficeHall,
	}
}

// PostofficeStyles returns all 4 supported post office styles in canonical order.
func PostofficeStyles() []string {
	return []string{
		PostofficeStyleFederalBrass,
		PostofficeStyleRoyalCrimson,
		PostofficeStyleParisianCream,
		PostofficeStyleNordicOak,
	}
}

// PostofficeOptions configures procedural vintage post office and mailroom prop
// generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type PostofficeOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PostofficeReport summarizes a generated procedural post office prop asset.
type PostofficeReport struct {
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

type pstoDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func pstoDefaultDims(preset string) (pstoDefaults, bool) {
	switch preset {
	case PostofficeTypePOBoxWall:
		return pstoDefaults{Width: 2.20, Depth: 0.52, Height: 2.35}, true
	case PostofficeTypeTellerWindow:
		return pstoDefaults{Width: 2.40, Depth: 0.92, Height: 2.25}, true
	case PostofficeTypeSortingRack:
		return pstoDefaults{Width: 1.95, Depth: 0.82, Height: 2.05}, true
	case PostofficeTypePillarMailbox:
		return pstoDefaults{Width: 0.78, Depth: 0.74, Height: 1.72}, true
	case PostofficeTypeParcelScale:
		return pstoDefaults{Width: 0.72, Depth: 0.50, Height: 0.78}, true
	case PostofficeTypeMailCart:
		return pstoDefaults{Width: 1.18, Depth: 0.72, Height: 1.05}, true
	case PostofficeTypeWritingDesk:
		return pstoDefaults{Width: 1.65, Depth: 0.68, Height: 1.48}, true
	case PostofficeTypePostOfficeHall:
		return pstoDefaults{Width: 7.80, Depth: 6.20, Height: 3.30}, true
	default:
		return pstoDefaults{}, false
	}
}

type pstoStyleSpec struct {
	oakRGB        [3]float32
	oakRough      float32
	brassRGB      [3]float32
	brassRough    float32
	brassMetal    float32
	marbleRGB     [3]float32
	ironRGB       [3]float32
	ironRough     float32
	ironMetal     float32
	canvasRGB     [3]float32
	kraftRGB      [3]float32
	twineRGB      [3]float32
	envelopeRGB   [3]float32
	glassRGB      [3]float32
	shadeRGB      [3]float32
	lampRGB       [3]float32
	lampGain      float32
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

func pstoResolveStyle(name string) (string, pstoStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultPostofficeStyle
	}
	switch s {
	case PostofficeStyleFederalBrass:
		return s, pstoStyleSpec{
			oakRGB:        [3]float32{0.34, 0.21, 0.11},
			oakRough:      0.42,
			brassRGB:      [3]float32{0.81, 0.63, 0.24},
			brassRough:    0.25,
			brassMetal:    0.94,
			marbleRGB:     [3]float32{0.21, 0.34, 0.27},
			ironRGB:       [3]float32{0.11, 0.18, 0.32},
			ironRough:     0.46,
			ironMetal:     0.82,
			canvasRGB:     [3]float32{0.73, 0.67, 0.55},
			kraftRGB:      [3]float32{0.64, 0.46, 0.28},
			twineRGB:      [3]float32{0.76, 0.64, 0.43},
			envelopeRGB:   [3]float32{0.93, 0.90, 0.82},
			glassRGB:      [3]float32{0.82, 0.89, 0.87},
			shadeRGB:      [3]float32{0.09, 0.44, 0.24},
			lampRGB:       [3]float32{1.00, 0.80, 0.46},
			lampGain:      3.8,
			skyZenith:     "#181b20",
			skyHorizon:    "#3d3830",
			skyGround:     "#161310",
			fogColor:      "#2b2620",
			keyHex:        "#ffebd0",
			fillHex:       "#ffbe78",
			ambientHex:    "#4a4035",
			keyIntensity:  2.30,
			fillIntensity: 1.05,
			ambientInt:    0.44,
			iblInt:        0.54,
			fogDensity:    0.0024,
		}, nil
	case PostofficeStyleRoyalCrimson:
		return s, pstoStyleSpec{
			oakRGB:        [3]float32{0.25, 0.12, 0.08},
			oakRough:      0.40,
			brassRGB:      [3]float32{0.85, 0.66, 0.22},
			brassRough:    0.22,
			brassMetal:    0.95,
			marbleRGB:     [3]float32{0.88, 0.85, 0.79},
			ironRGB:       [3]float32{0.64, 0.08, 0.09},
			ironRough:     0.38,
			ironMetal:     0.72,
			canvasRGB:     [3]float32{0.68, 0.62, 0.50},
			kraftRGB:      [3]float32{0.60, 0.43, 0.25},
			twineRGB:      [3]float32{0.72, 0.59, 0.39},
			envelopeRGB:   [3]float32{0.94, 0.91, 0.84},
			glassRGB:      [3]float32{0.85, 0.90, 0.89},
			shadeRGB:      [3]float32{0.58, 0.11, 0.12},
			lampRGB:       [3]float32{1.00, 0.76, 0.40},
			lampGain:      4.0,
			skyZenith:     "#1c1214",
			skyHorizon:    "#442a28",
			skyGround:     "#171010",
			fogColor:      "#2e1d1c",
			keyHex:        "#ffe5c2",
			fillHex:       "#ffaa72",
			ambientHex:    "#4c322e",
			keyIntensity:  2.25,
			fillIntensity: 1.00,
			ambientInt:    0.42,
			iblInt:        0.50,
			fogDensity:    0.0028,
		}, nil
	case PostofficeStyleParisianCream:
		return s, pstoStyleSpec{
			oakRGB:        [3]float32{0.84, 0.79, 0.70},
			oakRough:      0.38,
			brassRGB:      [3]float32{0.84, 0.71, 0.38},
			brassRough:    0.23,
			brassMetal:    0.92,
			marbleRGB:     [3]float32{0.92, 0.89, 0.85},
			ironRGB:       [3]float32{0.20, 0.28, 0.38},
			ironRough:     0.42,
			ironMetal:     0.78,
			canvasRGB:     [3]float32{0.79, 0.74, 0.64},
			kraftRGB:      [3]float32{0.68, 0.51, 0.33},
			twineRGB:      [3]float32{0.80, 0.70, 0.50},
			envelopeRGB:   [3]float32{0.96, 0.94, 0.89},
			glassRGB:      [3]float32{0.88, 0.93, 0.94},
			shadeRGB:      [3]float32{0.20, 0.48, 0.42},
			lampRGB:       [3]float32{1.00, 0.88, 0.64},
			lampGain:      3.5,
			skyZenith:     "#2a3038",
			skyHorizon:    "#645e56",
			skyGround:     "#282522",
			fogColor:      "#47423c",
			keyHex:        "#fff5e6",
			fillHex:       "#dce6f4",
			ambientHex:    "#6c655c",
			keyIntensity:  2.45,
			fillIntensity: 1.15,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0019,
		}, nil
	case PostofficeStyleNordicOak:
		return s, pstoStyleSpec{
			oakRGB:        [3]float32{0.63, 0.48, 0.31},
			oakRough:      0.46,
			brassRGB:      [3]float32{0.76, 0.71, 0.55},
			brassRough:    0.29,
			brassMetal:    0.89,
			marbleRGB:     [3]float32{0.74, 0.79, 0.76},
			ironRGB:       [3]float32{0.14, 0.30, 0.29},
			ironRough:     0.44,
			ironMetal:     0.76,
			canvasRGB:     [3]float32{0.76, 0.72, 0.63},
			kraftRGB:      [3]float32{0.66, 0.49, 0.30},
			twineRGB:      [3]float32{0.78, 0.68, 0.48},
			envelopeRGB:   [3]float32{0.95, 0.93, 0.87},
			glassRGB:      [3]float32{0.84, 0.91, 0.92},
			shadeRGB:      [3]float32{0.17, 0.39, 0.41},
			lampRGB:       [3]float32{1.00, 0.90, 0.72},
			lampGain:      3.4,
			skyZenith:     "#222c34",
			skyHorizon:    "#556268",
			skyGround:     "#222628",
			fogColor:      "#3c474c",
			keyHex:        "#fff7ec",
			fillHex:       "#c8dce8",
			ambientHex:    "#5c666a",
			keyIntensity:  2.40,
			fillIntensity: 1.12,
			ambientInt:    0.46,
			iblInt:        0.56,
			fogDensity:    0.0021,
		}, nil
	default:
		return "", pstoStyleSpec{}, fmt.Errorf("scene: unsupported postoffice style %q (want one of: %s)", name, strings.Join(PostofficeStyles(), ", "))
	}
}

type pstoResolvedOpts struct {
	preset  string
	style   string
	palette pstoStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims pstoDefaults
	seed    int64
}

func pstoIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func pstoResolveOptions(opts PostofficeOptions) (pstoResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPostofficeType
	}
	defs, ok := pstoDefaultDims(preset)
	if !ok {
		return pstoResolvedOpts{}, fmt.Errorf("scene: unsupported postoffice type %q (want one of: %s)", opts.Type, strings.Join(PostofficeTypes(), ", "))
	}

	styleName, pal, err := pstoResolveStyle(opts.Style)
	if err != nil {
		return pstoResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !pstoIsPosFinite(w) {
		return pstoResolvedOpts{}, fmt.Errorf("scene: postoffice width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !pstoIsPosFinite(d) {
		return pstoResolvedOpts{}, fmt.Errorf("scene: postoffice depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !pstoIsPosFinite(h) {
		return pstoResolvedOpts{}, fmt.Errorf("scene: postoffice height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPostofficeSeed
	}

	return pstoResolvedOpts{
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

// pstoRNG is a deterministic xorshift64* PRNG for post office prop generation.
type pstoRNG struct {
	state uint64
}

func pstoNewRNG(seed int64) *pstoRNG {
	s := uint64(seed) ^ 0x5053544f4d41494c
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &pstoRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *pstoRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *pstoRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *pstoRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *pstoRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// pstoMeshBuilder accumulates geometry for one PBR material slot.
type pstoMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type pstoBuilderSet struct {
	oak      pstoMeshBuilder
	brass    pstoMeshBuilder
	marble   pstoMeshBuilder
	iron     pstoMeshBuilder
	canvas   pstoMeshBuilder
	kraft    pstoMeshBuilder
	twine    pstoMeshBuilder
	envelope pstoMeshBuilder
	glass    pstoMeshBuilder
	shade    pstoMeshBuilder
	lampGlow pstoMeshBuilder
}

func (bs *pstoBuilderSet) AllBuilders() []*pstoMeshBuilder {
	return []*pstoMeshBuilder{
		&bs.oak,
		&bs.brass,
		&bs.marble,
		&bs.iron,
		&bs.canvas,
		&bs.kraft,
		&bs.twine,
		&bs.envelope,
		&bs.glass,
		&bs.shade,
		&bs.lampGlow,
	}
}

func pstoClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func pstoVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func pstoVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func pstoVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func pstoVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func pstoVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func pstoVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func pstoVecNorm(a [3]float64) [3]float64 {
	l := pstoVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func pstoToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func pstoRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func pstoPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *pstoMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := pstoVecSub(c, a)
	ac := pstoVecSub(d, a)
	cr := pstoVecCross(ab, ac)
	if pstoVecLen(cr) < 1e-12 {
		return
	}
	n := pstoVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := pstoToVec3(n)
	b.Pos = append(b.Pos, pstoToVec3(a), pstoToVec3(c), pstoToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		pstoPlanarUV(a, n, uvScale),
		pstoPlanarUV(c, n, uvScale),
		pstoPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *pstoMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := pstoVecSub(c, a)
	ad := pstoVecSub(e, a)
	cr := pstoVecCross(ab, ad)
	if pstoVecLen(cr) < 1e-12 {
		cr = pstoVecCross(pstoVecSub(d, c), pstoVecSub(e, c))
		if pstoVecLen(cr) < 1e-12 {
			return
		}
	}
	n := pstoVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := pstoToVec3(n)
	b.Pos = append(b.Pos, pstoToVec3(a), pstoToVec3(c), pstoToVec3(d), pstoToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		pstoPlanarUV(a, n, uvScale),
		pstoPlanarUV(c, n, uvScale),
		pstoPlanarUV(d, n, uvScale),
		pstoPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *pstoMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *pstoMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return pstoVecAdd(center, pstoRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *pstoMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := pstoVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := pstoVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, pstoToVec3(p00), pstoToVec3(p01), pstoToVec3(p11), pstoToVec3(p10))
			b.Nrm = append(b.Nrm, pstoToVec3(n0), pstoToVec3(n0), pstoToVec3(n1), pstoToVec3(n1))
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

func (b *pstoMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := pstoVecSub(c, a)
	length := pstoVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := pstoVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(pstoVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := pstoVecNorm(pstoVecCross(ref, axis))
	vAxis := pstoVecNorm(pstoVecCross(axis, uAxis))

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
		return pstoVecAdd(base, pstoVecAdd(pstoVecScale(uAxis, r*ca), pstoVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := pstoVecAdd(pstoVecScale(uAxis, ca*nr), pstoVecScale(vAxis, sa*nr))
		return pstoVecNorm(pstoVecAdd(radial, pstoVecScale(axis, na)))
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
			b.Pos = append(b.Pos, pstoToVec3(p00), pstoToVec3(p10), pstoToVec3(p11), pstoToVec3(p01))
			b.Nrm = append(b.Nrm, pstoToVec3(n0), pstoToVec3(n1), pstoToVec3(n1), pstoToVec3(n0))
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

func (b *pstoMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return pstoVecNorm([3]float64{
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
				b.Pos = append(b.Pos, pstoToVec3(p00), pstoToVec3(p01), pstoToVec3(p11), pstoToVec3(p10))
				b.Nrm = append(b.Nrm,
					pstoToVec3(nrm(phi0, th0)),
					pstoToVec3(nrm(phi0, th1)),
					pstoToVec3(nrm(phi1, th1)),
					pstoToVec3(nrm(phi1, th0)),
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

func (b *pstoMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := pstoVecAdd(center, pstoRotEuler(lp, rx, ry, rz))
		n := pstoVecNorm(pstoRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, pstoToVec3(p00), pstoToVec3(p01), pstoToVec3(p11), pstoToVec3(p10))
			b.Nrm = append(b.Nrm, pstoToVec3(n00), pstoToVec3(n01), pstoToVec3(n11), pstoToVec3(n10))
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

func (b *pstoMeshBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for s := 0; s < len(profile)-1; s++ {
		r0, y0 := profile[s][0], yBase+profile[s][1]
		r1, y1 := profile[s+1][0], yBase+profile[s+1][1]
		dy := y1 - y0
		dr := r0 - r1
		segLen := math.Sqrt(dy*dy + dr*dr)
		if segLen < 1e-7 {
			continue
		}
		ny := dr / segLen
		nr := dy / segLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := pstoVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := pstoVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(profile[s][1])
			v1 := float32(profile[s+1][1])

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, pstoToVec3(p00), pstoToVec3(p01), pstoToVec3(p11), pstoToVec3(p10))
				b.Nrm = append(b.Nrm, pstoToVec3(n0), pstoToVec3(n0), pstoToVec3(n1), pstoToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p01, p11, 1.0)
			}
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], yBase+profile[0][1]
		center := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, y1 := last[0], yBase+last[1]
		center := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

// AddLampShade adds a flared shade that is closed on top and shows its inside from below.
func (b *pstoMeshBuilder) AddLampShade(cx, y0, cz, rBot, rTop, height float64, segs int) {
	b.AddCylinder(cx, y0, cz, rBot, rTop, height, segs, false, true)
	b.AddLathe(cx, y0, cz, [][2]float64{{0, height * 0.92}, {rTop * 0.8, height * 0.92}, {rBot * 0.94, 0}, {rBot, 0}}, segs, false, false)
}

func (b *pstoMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := pstoVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = pstoToVec3(n)
		}
	}
}

func (b *pstoMeshBuilder) InternalAppendFrom(src *pstoMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := pstoVecAdd(offset, pstoRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := pstoVecNorm(pstoRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, pstoToVec3(pr))
		b.Nrm = append(b.Nrm, pstoToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func pstoAppendSet(dst, src *pstoBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func pstoSetBoundsY(bs *pstoBuilderSet) (float64, float64) {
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

// -----------------------------------------------------------------------------
// Shared postal sub-prop helpers (parcels, mailbags, letter bundles, lamps)
// -----------------------------------------------------------------------------

// pstoAddParcel builds a kraft cardboard parcel tied with crossed hemp twine
// and a cream shipping address label on top.
func pstoAddParcel(bs *pstoBuilderSet, cx, yBase, cz, pw, ph, pd, yaw float64) {
	center := [3]float64{cx, yBase + ph*0.5, cz}
	bs.kraft.AddOrientedBox(center, [3]float64{pw, ph, pd}, 0, yaw, 0)

	// Crossed hemp twine straps around both horizontal axes.
	tw := 0.011
	bs.twine.AddOrientedBox(center, [3]float64{pw + 0.006, ph + 0.006, tw}, 0, yaw, 0)
	bs.twine.AddOrientedBox(center, [3]float64{tw, ph + 0.006, pd + 0.006}, 0, yaw, 0)
	// Top twine knot.
	knot := pstoVecAdd(center, [3]float64{0, ph*0.5 + 0.006, 0})
	bs.twine.AddSphere(knot, 0.012, 0.008, 0.012, 5, 8)

	// Cream shipping label offset from knot on the top face.
	lblOff := pstoRotEuler([3]float64{pw * 0.22, ph*0.5 + 0.003, pd * 0.16}, 0, yaw, 0)
	bs.envelope.AddOrientedBox(pstoVecAdd(center, lblOff), [3]float64{pw * 0.36, 0.004, pd * 0.28}, 0, yaw, 0)
}

// pstoAddMailbag builds a cinched canvas postal mailbag with a brass grommet
// collar and twine tie at the neck.
func pstoAddMailbag(bs *pstoBuilderSet, cx, yBase, cz, r, h float64) {
	bs.canvas.AddLathe(cx, yBase, cz, [][2]float64{
		{r * 0.78, 0.00},
		{r * 1.04, h * 0.22},
		{r * 0.96, h * 0.56},
		{r * 0.44, h * 0.78},
		{r * 0.32, h * 0.84},
		{r * 0.52, h * 0.97},
		{r * 0.42, h * 1.00},
	}, 12, true, true)
	// Twine cinch rope and brass seal ring around the bag neck.
	bs.twine.AddTorus([3]float64{cx, yBase + h*0.83, cz}, r*0.35, 0.014, 12, 5, 0, 0, 0)
	bs.brass.AddTorus([3]float64{cx, yBase + h*0.86, cz}, r*0.38, 0.008, 12, 5, 0, 0, 0)
	// Cream route tag hanging from the tie.
	bs.envelope.AddOrientedBox([3]float64{cx + r*0.38, yBase + h*0.74, cz + r*0.18}, [3]float64{0.06, 0.09, 0.006}, 0.15, 0.4, -0.18)
}

// pstoAddLetterBundle builds a stack of cream envelopes tied with hemp twine.
func pstoAddLetterBundle(bs *pstoBuilderSet, cx, yBase, cz, bw, bh, bd, yaw float64) {
	center := [3]float64{cx, yBase + bh*0.5, cz}
	bs.envelope.AddOrientedBox(center, [3]float64{bw, bh, bd}, 0, yaw, 0)
	bs.twine.AddOrientedBox(center, [3]float64{0.008, bh + 0.004, bd + 0.004}, 0, yaw, 0)
	bs.twine.AddOrientedBox(center, [3]float64{bw + 0.004, bh + 0.004, 0.008}, 0, yaw, 0)
}

// pstoAddBankerLamp builds a classic brass post office banker's desk lamp with
// a stepped brass base, curved neck, hooded glass shade, and glowing bulb.
func pstoAddBankerLamp(bs *pstoBuilderSet, cx, yBase, cz, scale, yaw float64) {
	pt := func(lx, ly, lz float64) [3]float64 {
		p := pstoRotEuler([3]float64{lx * scale, ly * scale, lz * scale}, 0, yaw, 0)
		return [3]float64{cx + p[0], yBase + p[1], cz + p[2]}
	}
	// Stepped brass base.
	bs.brass.AddCylinder(cx, yBase, cz, 0.095*scale, 0.088*scale, 0.022*scale, 14, true, true)
	bs.brass.AddCylinder(cx, yBase+0.022*scale, cz, 0.070*scale, 0.045*scale, 0.024*scale, 14, true, true)
	// Vertical stem and curved arm.
	stemTop := pt(0, 0.34, -0.02)
	bs.brass.AddCylinderBetween(pt(0, 0.04, 0), stemTop, 0.014*scale, 0.012*scale, 10, true, true)
	armEnd := pt(0, 0.37, 0.05)
	bs.brass.AddCylinderBetween(stemTop, armEnd, 0.012*scale, 0.010*scale, 10, true, true)
	// Brass end caps holding the glass banker's shade.
	bs.brass.AddCylinderBetween(pt(-0.12, 0.34, 0.05), pt(0.12, 0.34, 0.05), 0.016*scale, 0.016*scale, 10, true, true)
	// Coved banker's glass shade.
	bs.shade.AddOrientedBox(pt(0, 0.365, 0.05), [3]float64{0.23 * scale, 0.055 * scale, 0.115 * scale}, 0.14, yaw, 0)
	// Warm glowing bulb nestled under the shade.
	bs.lampGlow.AddSphere(pt(0, 0.328, 0.055), 0.055*scale, 0.026*scale, 0.032*scale, 6, 10)
}

// pstoAddWallSconce builds a brass post office wall sconce lamp extending along +Z.
func pstoAddWallSconce(bs *pstoBuilderSet, cx, cy, wallZ, scale float64) {
	// Brass backplate on wall.
	bs.brass.AddCylinderBetween([3]float64{cx, cy, wallZ}, [3]float64{cx, cy, wallZ + 0.022*scale}, 0.055*scale, 0.048*scale, 12, true, true)
	// Curved swan-neck brass arm.
	p1 := [3]float64{cx, cy, wallZ + 0.02*scale}
	p2 := [3]float64{cx, cy + 0.06*scale, wallZ + 0.11*scale}
	p3 := [3]float64{cx, cy + 0.01*scale, wallZ + 0.18*scale}
	bs.brass.AddCylinderBetween(p1, p2, 0.011*scale, 0.010*scale, 8, true, true)
	bs.brass.AddCylinderBetween(p2, p3, 0.010*scale, 0.012*scale, 8, true, true)
	// Flared glass shade and warm emissive globe.
	bs.shade.AddLampShade(cx, p3[1]-0.055*scale, p3[2], 0.088*scale, 0.030*scale, 0.060*scale, 14)
	bs.lampGlow.AddSphere([3]float64{cx, p3[1] - 0.062*scale, p3[2]}, 0.044*scale, 0.048*scale, 0.044*scale, 7, 12)
}

// BuildPostoffice generates a deterministic procedural vintage post office and
// mailroom prop asset aligned flush to y = 0 with clean UVs, outward unit
// normals, tangents, and multi-material PBR slots.
func BuildPostoffice(opts PostofficeOptions) (*scenemodel.Built, PostofficeReport, error) {
	norm, err := pstoResolveOptions(opts)
	if err != nil {
		return nil, PostofficeReport{}, err
	}

	rng := pstoNewRNG(norm.seed)
	var bs pstoBuilderSet

	switch norm.preset {
	case PostofficeTypePOBoxWall:
		pstoBuildPOBoxWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypeTellerWindow:
		pstoBuildTellerWindow(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypeSortingRack:
		pstoBuildSortingRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypePillarMailbox:
		pstoBuildPillarMailbox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypeParcelScale:
		pstoBuildParcelScale(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypeMailCart:
		pstoBuildMailCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypeWritingDesk:
		pstoBuildWritingDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PostofficeTypePostOfficeHall:
		pstoBuildPostOfficeHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := pstoSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type pstoSlot struct {
		name         string
		builder      *pstoMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []pstoSlot{
		{
			name:      "quartered_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRough,
			metallic:  0.04,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  pal.brassMetal,
		},
		{
			name:      "veined_marble",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: 0.20,
			metallic:  0.02,
		},
		{
			name:      "cast_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRough,
			metallic:  pal.ironMetal,
		},
		{
			name:      "canvas_mailbag",
			builder:   &bs.canvas,
			color:     math3d.Vec4{X: pal.canvasRGB[0], Y: pal.canvasRGB[1], Z: pal.canvasRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "kraft_parcel",
			builder:   &bs.kraft,
			color:     math3d.Vec4{X: pal.kraftRGB[0], Y: pal.kraftRGB[1], Z: pal.kraftRGB[2], W: 1.0},
			roughness: 0.85,
			metallic:  0.00,
		},
		{
			name:      "hemp_twine",
			builder:   &bs.twine,
			color:     math3d.Vec4{X: pal.twineRGB[0], Y: pal.twineRGB[1], Z: pal.twineRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "envelope_cream",
			builder:   &bs.envelope,
			color:     math3d.Vec4{X: pal.envelopeRGB[0], Y: pal.envelopeRGB[1], Z: pal.envelopeRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:         "frosted_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.42},
			roughness:    0.22,
			metallic:     0.05,
			transmission: 0.72,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "banker_shade",
			builder:   &bs.shade,
			color:     math3d.Vec4{X: pal.shadeRGB[0], Y: pal.shadeRGB[1], Z: pal.shadeRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.06,
		},
		{
			name:      "warm_lamp_glow",
			builder:   &bs.lampGlow,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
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
			return nil, PostofficeReport{}, fmt.Errorf("scene: postoffice %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, PostofficeReport{}, fmt.Errorf("scene: postoffice %q produced no geometry", norm.preset)
	}

	nodeName := "postoffice_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PostofficeReport{}, err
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

	report := PostofficeReport{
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
// 1. pobox-wall: Vintage oak & brushed-brass P.O. box wall with combination dials
// -----------------------------------------------------------------------------

func pstoBuildPOBoxWall(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	hw, hd := w*0.5, d*0.5

	// Marble baseboard plinth resting flush at y = 0.
	baseH := 0.14
	bs.marble.AddBox(-hw, 0, -hd, hw, baseH, hd)

	// Quartered oak wainscot lower cabinet and recessed shadow panels.
	wainscotTop := 0.72
	bs.oak.AddBox(-hw+0.02, baseH, -hd+0.02, hw-0.02, wainscotTop, hd-0.02)
	for i := range 3 {
		x0 := -hw + 0.10 + float64(i)*((w-0.20)/3.0)
		x1 := x0 + (w-0.20)/3.0 - 0.06
		bs.oak.AddBox(x0, baseH+0.08, hd-0.02, x1, wainscotTop-0.08, hd+0.015)
		bs.brass.AddBox(x0+0.02, baseH+0.10, hd+0.015, x1-0.02, baseH+0.115, hd+0.022)
	}
	// Marble wainscot ledge with bullnose lip.
	ledgeTop := wainscotTop + 0.055
	bs.marble.AddBox(-hw-0.02, wainscotTop, -hd, hw+0.02, ledgeTop, hd+0.04)

	// Upper oak carcass surrounding the P.O. box grid.
	corniceBot := h - 0.16
	bs.oak.AddBox(-hw, ledgeTop, -hd, hw, corniceBot, hd-0.10)
	// Side oak pilasters with vertical fluting trim.
	pilW := 0.12
	bs.oak.AddBox(-hw, ledgeTop, -hd, -hw+pilW, corniceBot, hd+0.01)
	bs.oak.AddBox(hw-pilW, ledgeTop, -hd, hw, corniceBot, hd+0.01)
	bs.brass.AddBox(-hw+0.02, ledgeTop+0.04, hd+0.01, -hw+0.036, corniceBot-0.04, hd+0.02)
	bs.brass.AddBox(hw-0.036, ledgeTop+0.04, hd+0.01, hw-0.02, corniceBot-0.04, hd+0.02)

	// Stepped oak crown cornice and brass header plaque.
	bs.oak.AddBox(-hw-0.04, corniceBot, -hd-0.01, hw+0.04, corniceBot+0.08, hd+0.04)
	bs.oak.AddBox(-hw-0.07, corniceBot+0.08, -hd-0.02, hw+0.07, h, hd+0.07)
	bs.brass.AddBox(-0.42, corniceBot+0.015, hd+0.04, 0.42, corniceBot+0.065, hd+0.052)

	// Recessed brass P.O. box grid: 6 columns x 6 rows of small boxes + 1 bottom row of larger parcel boxes.
	gridLeft := -hw + pilW + 0.04
	gridRight := hw - pilW - 0.04
	gridBot := ledgeTop + 0.06
	gridTop := corniceBot - 0.08
	frontZ := hd - 0.04

	// Dark iron backing grid inside the recess.
	bs.iron.AddBox(gridLeft, gridBot, frontZ-0.08, gridRight, gridTop, frontZ-0.04)

	largeRowH := 0.28
	smallBot := gridBot + largeRowH + 0.03

	// Bottom row: 4 larger parcel P.O. box doors.
	largeCols := 4
	largeCellW := (gridRight - gridLeft) / float64(largeCols)
	for c := range largeCols {
		x0 := gridLeft + float64(c)*largeCellW + 0.012
		x1 := x0 + largeCellW - 0.024
		y0 := gridBot + 0.01
		y1 := gridBot + largeRowH - 0.01
		pstoAddPOBoxDoor(bs, x0, y0, x1, y1, frontZ, rng.Unit() < 0.45)
	}

	// Upper 6x6 grid of standard brass P.O. box doors.
	cols, rows := 6, 5
	cellW := (gridRight - gridLeft) / float64(cols)
	cellH := (gridTop - smallBot) / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := gridLeft + float64(c)*cellW + 0.010
			x1 := x0 + cellW - 0.020
			y0 := smallBot + float64(r)*cellH + 0.010
			y1 := y0 + cellH - 0.020
			pstoAddPOBoxDoor(bs, x0, y0, x1, y1, frontZ, rng.Unit() < 0.55)
		}
	}

	// Mail drop chute slot centered in the lower wainscot.
	bs.brass.AddBox(-0.24, baseH+0.34, hd-0.02, 0.24, baseH+0.46, hd+0.032)
	bs.iron.AddBox(-0.18, baseH+0.38, hd+0.022, 0.18, baseH+0.42, hd+0.038)

	// Twin overhead brass wall sconces glowing above the P.O. box wall.
	pstoAddWallSconce(bs, -hw*0.52, corniceBot-0.02, hd+0.01, 0.95)
	pstoAddWallSconce(bs, hw*0.52, corniceBot-0.02, hd+0.01, 0.95)
}

func pstoAddPOBoxDoor(bs *pstoBuilderSet, x0, y0, x1, y1, frontZ float64, hasMail bool) {
	cw := x1 - x0
	ch := y1 - y0
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	frameT := min(0.024, min(cw, ch)*0.16)

	// Brass perimeter frame (top, bottom, left, right rails) leaving central viewing window.
	bs.brass.AddBox(x0, y0, frontZ-0.015, x1, y0+frameT, frontZ+0.012)
	bs.brass.AddBox(x0, y1-frameT, frontZ-0.015, x1, y1, frontZ+0.012)
	bs.brass.AddBox(x0, y0+frameT, frontZ-0.015, x0+frameT, y1-frameT, frontZ+0.012)
	bs.brass.AddBox(x1-frameT, y0+frameT, frontZ-0.015, x1, y1-frameT, frontZ+0.012)

	// Frosted glass viewing pane inside the brass frame.
	bs.glass.AddBox(x0+frameT, y0+frameT, frontZ-0.004, x1-frameT, y1-frameT, frontZ+0.004)

	// Cream number plate at top of door.
	bs.envelope.AddBox(cx-cw*0.24, y1-frameT*0.82, frontZ+0.012, cx+cw*0.24, y1-frameT*0.18, frontZ+0.016)

	// Combination dial knob centered on the lower-right face.
	dialX := cx + cw*0.10
	dialY := cy - ch*0.06
	dialR := min(0.026, min(cw, ch)*0.16)
	bs.brass.AddCylinderBetween([3]float64{dialX, dialY, frontZ + 0.004}, [3]float64{dialX, dialY, frontZ + 0.022}, dialR, dialR*0.86, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{dialX, dialY, frontZ + 0.022}, [3]float64{dialX, dialY, frontZ + 0.028}, dialR*0.58, dialR*0.48, 8, true, true)

	// Optional visible envelope resting behind the glass pane.
	if hasMail {
		bs.envelope.AddOrientedBox([3]float64{cx - cw*0.05, y0 + frameT + ch*0.20, frontZ - 0.022}, [3]float64{cw * 0.56, ch * 0.34, 0.010}, 0.14, 0.05, 0.06)
	}
}

// -----------------------------------------------------------------------------
// 2. teller-window: Post office service counter with brass security grille
// -----------------------------------------------------------------------------

func pstoBuildTellerWindow(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	hw, hd := w*0.5, d*0.5
	counterH := 1.02

	// Marble plinth kickplate at y = 0.
	bs.marble.AddBox(-hw+0.02, 0, -hd+0.04, hw-0.02, 0.12, hd-0.04)

	// Quartered oak lower counter body with three raised front wainscot panels.
	bs.oak.AddBox(-hw+0.04, 0.12, -hd+0.06, hw-0.04, counterH-0.06, hd-0.06)
	panelSpan := (w - 0.24) / 3.0
	for i := range 3 {
		px0 := -hw + 0.12 + float64(i)*panelSpan + 0.03
		px1 := px0 + panelSpan - 0.06
		bs.oak.AddBox(px0, 0.22, hd-0.06, px1, counterH-0.16, hd-0.025)
		bs.brass.AddBox(px0+0.02, 0.24, hd-0.025, px1-0.02, 0.255, hd-0.018)
	}
	// Brass customer foot rail along the front of the counter.
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.14, 0.16, hd + 0.05}, [3]float64{hw - 0.14, 0.16, hd + 0.05}, 0.018, 0.018, 10, true, true)
	for _, bx := range []float64{-hw + 0.24, 0, hw - 0.24} {
		bs.brass.AddCylinderBetween([3]float64{bx, 0.16, hd - 0.05}, [3]float64{bx, 0.16, hd + 0.05}, 0.012, 0.012, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{bx, 0.0, hd + 0.05}, [3]float64{bx, 0.16, hd + 0.05}, 0.012, 0.012, 8, true, true)
	}

	// Veined marble transaction counter slab with recessed deal tray.
	bs.marble.AddBox(-hw, counterH-0.06, -hd, hw, counterH, hd+0.02)
	// Brass pass-through coin & letter dish set into the center of the marble top.
	bs.brass.AddBox(-0.24, counterH-0.004, -0.02, 0.24, counterH+0.010, 0.24)
	bs.marble.AddBox(-0.20, counterH+0.002, 0.02, 0.20, counterH+0.008, 0.20)

	// Upper oak teller screen pilasters & cornice.
	screenZ := 0.06
	pilW := 0.14
	archBaseY := h - 0.34
	bs.oak.AddBox(-hw, counterH, screenZ-0.08, -hw+pilW, h-0.14, screenZ+0.08)
	bs.oak.AddBox(hw-pilW, counterH, screenZ-0.08, hw, h-0.14, screenZ+0.08)
	// Inner oak mullions framing the central barred teller wicket.
	wicketHW := 0.44
	bs.oak.AddBox(-wicketHW-0.09, counterH, screenZ-0.06, -wicketHW, h-0.14, screenZ+0.06)
	bs.oak.AddBox(wicketHW, counterH, screenZ-0.06, wicketHW+0.09, h-0.14, screenZ+0.06)
	// Top cornice header beam.
	bs.oak.AddBox(-hw-0.05, h-0.14, screenZ-0.11, hw+0.05, h, screenZ+0.11)

	// Frosted glass side panels flanking the central teller wicket.
	bs.glass.AddBox(-hw+pilW, counterH+0.04, screenZ-0.012, -wicketHW-0.09, h-0.18, screenZ+0.012)
	bs.glass.AddBox(wicketHW+0.09, counterH+0.04, screenZ-0.012, hw-pilW, h-0.18, screenZ+0.012)
	// Brass horizontal mullions across the frosted glass bays.
	for _, my := range []float64{counterH + 0.38, counterH + 0.76} {
		bs.brass.AddBox(-hw+pilW, my, screenZ-0.02, -wicketHW-0.09, my+0.022, screenZ+0.02)
		bs.brass.AddBox(wicketHW+0.09, my, screenZ-0.02, hw-pilW, my+0.022, screenZ+0.02)
	}

	// Central arched brushed-brass security grille with pass-through opening.
	passTop := counterH + 0.22
	bs.brass.AddBox(-wicketHW, passTop, screenZ-0.02, wicketHW, passTop+0.026, screenZ+0.02)
	bs.brass.AddBox(-wicketHW, archBaseY, screenZ-0.02, wicketHW, archBaseY+0.026, screenZ+0.02)
	barCount := 9
	for i := range barCount {
		t := float64(i+1) / float64(barCount+1)
		bx := -wicketHW + t*(2*wicketHW)
		bs.brass.AddCylinder(bx, passTop+0.02, screenZ, 0.0085, 0.0085, archBaseY-passTop-0.02, 8, true, true)
	}
	// Decorative brass arch fanlight rings above the grille.
	for i := range 5 {
		ang := math.Pi * float64(i+1) / 6.0
		rx := math.Cos(ang) * (wicketHW * 0.78)
		ry := math.Sin(ang) * 0.16
		bs.brass.AddCylinderBetween([3]float64{0, archBaseY + 0.02, screenZ}, [3]float64{rx, archBaseY + 0.02 + ry, screenZ}, 0.007, 0.007, 8, true, true)
	}
	// Brass sign plaque above the wicket ("POSTAGE & PARCELS").
	bs.brass.AddBox(-0.34, h-0.12, screenZ+0.11, 0.34, h-0.03, screenZ+0.13)
	bs.envelope.AddBox(-0.30, h-0.105, screenZ+0.13, 0.30, h-0.045, screenZ+0.134)

	// Teller desk accessories behind the grille: banker's lamp, stamp stand, parcels, letters.
	pstoAddBankerLamp(bs, -0.68, counterH, -0.20, 0.92, 0.32)
	pstoAddParcel(bs, 0.72, counterH, -0.18, 0.30, 0.18, 0.24, rng.RangeF(-0.18, 0.18))
	pstoAddParcel(bs, 0.70, counterH+0.18, -0.16, 0.22, 0.12, 0.18, rng.RangeF(-0.24, 0.24))
	pstoAddLetterBundle(bs, -0.18, counterH, -0.24, 0.18, 0.08, 0.12, 0.14)

	// Cast-iron rubber stamp carousel & ink pad on the clerk side.
	bs.iron.AddCylinder(0.28, counterH, -0.22, 0.055, 0.042, 0.025, 12, true, true)
	bs.brass.AddCylinder(0.28, counterH+0.025, -0.22, 0.010, 0.010, 0.16, 8, true, true)
	bs.brass.AddTorus([3]float64{0.28, counterH + 0.16, -0.22}, 0.052, 0.007, 12, 5, 0, 0, 0)
	bs.iron.AddBox(0.08, counterH, -0.26, 0.20, counterH+0.022, -0.16)
}

// -----------------------------------------------------------------------------
// 3. sorting-rack: Mailroom pigeonhole sorting desk with canvas sacks & bundles
// -----------------------------------------------------------------------------

func pstoBuildSortingRack(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	hw, hd := w*0.5, d*0.5
	deskH := 0.86

	// Four sturdy oak corner legs with cast-iron floor shoes.
	legW := 0.075
	for _, lx := range []float64{-hw + legW*0.6, hw - legW*0.6} {
		for _, lz := range []float64{-hd + legW*0.6, hd - legW*0.6} {
			bs.iron.AddBox(lx-legW*0.55, 0, lz-legW*0.55, lx+legW*0.55, 0.06, lz+legW*0.55)
			bs.oak.AddBox(lx-legW*0.5, 0.06, lz-legW*0.5, lx+legW*0.5, deskH-0.04, lz+legW*0.5)
		}
	}

	// Lower storage shelf for canvas mailbags and parcels.
	shelfY := 0.18
	bs.oak.AddBox(-hw+0.04, shelfY, -hd+0.04, hw-0.04, shelfY+0.035, hd-0.04)

	// Main sorting tabletop with brass front anti-slip lip.
	bs.oak.AddBox(-hw, deskH-0.04, -hd, hw, deskH, hd)
	bs.brass.AddBox(-hw, deskH-0.04, hd-0.01, hw, deskH+0.018, hd+0.012)

	// Rear tiered pigeonhole sorting cabinet.
	caseD := d * 0.48
	caseZ0 := -hd
	caseZ1 := -hd + caseD
	bs.oak.AddBox(-hw, deskH, caseZ0, hw, h, caseZ0+0.03)                 // back board
	bs.oak.AddBox(-hw, deskH, caseZ0, -hw+0.035, h, caseZ1)               // left cheek
	bs.oak.AddBox(hw-0.035, deskH, caseZ0, hw, h, caseZ1)                 // right cheek
	bs.oak.AddBox(-hw-0.03, h-0.05, caseZ0-0.02, hw+0.03, h, caseZ1+0.04) // crown cap

	cols := 6
	rows := 5
	innerLeft := -hw + 0.035
	innerRight := hw - 0.035
	innerBot := deskH + 0.02
	innerTop := h - 0.05
	cellW := (innerRight - innerLeft) / float64(cols)
	cellH := (innerTop - innerBot) / float64(rows)

	// Vertical pigeonhole dividers.
	for c := 1; c < cols; c++ {
		x := innerLeft + float64(c)*cellW
		bs.oak.AddBox(x-0.009, innerBot, caseZ0+0.03, x+0.009, innerTop, caseZ1)
	}
	// Horizontal pigeonhole shelves with cream destination label strips along front edges.
	for r := range rows {
		y := innerBot + float64(r)*cellH
		if r > 0 {
			bs.oak.AddBox(innerLeft, y-0.009, caseZ0+0.03, innerRight, y+0.009, caseZ1)
		}
		for c := range cols {
			cx := innerLeft + (float64(c)+0.5)*cellW
			bs.brass.AddBox(cx-cellW*0.32, y-0.012, caseZ1, cx+cellW*0.32, y+0.012, caseZ1+0.006)
			bs.envelope.AddBox(cx-cellW*0.28, y-0.008, caseZ1+0.006, cx+cellW*0.28, y+0.008, caseZ1+0.010)
			// Populate ~70% of pigeonholes with sorted letter stacks.
			if rng.Unit() < 0.72 {
				stackH := cellH * rng.RangeF(0.28, 0.68)
				pstoAddLetterBundle(bs, cx+rng.RangeF(-0.02, 0.02), y+0.010, caseZ0+caseD*0.52, cellW*0.64, stackH, caseD*0.62, rng.RangeF(-0.08, 0.08))
			}
		}
	}

	// Mail sorting deck props: twine-tied parcel, envelope stacks, brass date stamp.
	pstoAddParcel(bs, -hw*0.48, deskH, hd*0.34, 0.28, 0.16, 0.22, 0.12)
	pstoAddLetterBundle(bs, 0.08, deskH, hd*0.42, 0.20, 0.09, 0.13, -0.18)
	pstoAddLetterBundle(bs, 0.36, deskH, hd*0.36, 0.18, 0.07, 0.12, 0.22)
	bs.brass.AddCylinder(0.64, deskH, hd*0.42, 0.028, 0.016, 0.09, 10, true, true)
	bs.oak.AddSphere([3]float64{0.64, deskH + 0.10, hd * 0.42}, 0.024, 0.028, 0.024, 6, 10)

	// Under-desk canvas mailbags and stacked kraft parcels on the lower shelf.
	pstoAddMailbag(bs, -hw*0.52, shelfY+0.035, 0.02, 0.19, 0.50)
	pstoAddMailbag(bs, -hw*0.08, shelfY+0.035, -0.04, 0.18, 0.46)
	pstoAddParcel(bs, hw*0.44, shelfY+0.035, 0.02, 0.42, 0.26, 0.34, 0.08)
	pstoAddParcel(bs, hw*0.42, shelfY+0.295, 0.00, 0.30, 0.18, 0.26, -0.14)

	// Overhead brass gooseneck sorting lamp mounted at top center of the pigeonhole crown.
	pstoAddWallSconce(bs, 0, h-0.02, caseZ1+0.03, 1.05)
}

// -----------------------------------------------------------------------------
// 4. pillar-mailbox: Cast-iron street pillar postbox with lantern & pickup sack
// -----------------------------------------------------------------------------

func pstoBuildPillarMailbox(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	_ = w
	_ = d
	px, pz := -0.06, 0.0

	// Stepped octagonal cast-iron plinth base resting flush at y = 0.
	bs.iron.AddCylinder(px, 0.0, pz, 0.27, 0.25, 0.12, 8, true, true)
	bs.iron.AddCylinder(px, 0.12, pz, 0.24, 0.22, 0.14, 16, true, true)
	bs.brass.AddTorus([3]float64{px, 0.26, pz}, 0.225, 0.012, 16, 6, 0, 0, 0)

	// Main cylindrical cast-iron pillar body.
	bodyBot := 0.26
	bodyTop := 1.24
	bodyR := 0.205
	bs.iron.AddCylinder(px, bodyBot, pz, bodyR, bodyR, bodyTop-bodyBot, 18, true, true)

	// Decorative cast-iron neck collar, stepped crown, and domed cap with brass finial.
	bs.iron.AddLathe(px, bodyTop, pz, [][2]float64{
		{bodyR, 0.00},
		{bodyR + 0.035, 0.04},
		{bodyR + 0.045, 0.08},
		{bodyR + 0.020, 0.12},
		{bodyR * 0.96, 0.18},
		{bodyR * 0.72, 0.28},
		{bodyR * 0.34, 0.36},
		{0.028, 0.40},
	}, 18, true, true)
	// Brass finial acorn atop the dome.
	bs.brass.AddLathe(px, bodyTop+0.40, pz, [][2]float64{
		{0.032, 0.00},
		{0.040, 0.03},
		{0.026, 0.065},
		{0.008, 0.09},
	}, 12, true, true)

	// Front hooded mail-drop aperture and brass lip.
	slotY := 1.06
	bs.iron.AddBox(px-0.11, slotY-0.02, pz+bodyR-0.02, px+0.11, slotY+0.08, pz+bodyR+0.065)
	bs.brass.AddBox(px-0.095, slotY, pz+bodyR+0.04, px+0.095, slotY+0.036, pz+bodyR+0.072)

	// Front recessed collection door frame, brass handle, and collection-times plate.
	bs.iron.AddBox(px-0.125, 0.34, pz+bodyR-0.015, px+0.125, 0.94, pz+bodyR+0.022)
	// Brass handle & keyhole escutcheon.
	bs.brass.AddBox(px+0.065, 0.62, pz+bodyR+0.022, px+0.095, 0.74, pz+bodyR+0.042)
	bs.brass.AddSphere([3]float64{px + 0.08, 0.68, pz + bodyR + 0.048}, 0.014, 0.014, 0.014, 6, 8)
	// Cream collection-times schedule card in brass frame.
	bs.brass.AddBox(px-0.085, 0.74, pz+bodyR+0.020, px+0.050, 0.89, pz+bodyR+0.030)
	bs.envelope.AddBox(px-0.074, 0.752, pz+bodyR+0.030, px+0.038, 0.878, pz+bodyR+0.034)

	// Side-mounted cast-iron street lantern bracket with warm emissive globe.
	lanX := px + bodyR + 0.14
	lanY := bodyTop + 0.12
	bs.iron.AddCylinderBetween([3]float64{px + bodyR - 0.02, bodyTop - 0.06, pz}, [3]float64{lanX, lanY, pz}, 0.014, 0.012, 8, true, true)
	bs.iron.AddCylinderBetween([3]float64{px + bodyR - 0.02, bodyTop + 0.05, pz}, [3]float64{lanX, lanY, pz}, 0.010, 0.010, 8, true, true)
	// Lantern hexagonal brass/iron cage, frosted glass panes, and glowing bulb.
	bs.brass.AddCylinder(lanX, lanY-0.02, pz, 0.045, 0.065, 0.035, 6, true, true)
	bs.glass.AddCylinder(lanX, lanY+0.015, pz, 0.062, 0.072, 0.12, 6, false, false)
	bs.lampGlow.AddSphere([3]float64{lanX, lanY + 0.072, pz}, 0.038, 0.044, 0.038, 7, 10)
	bs.iron.AddCylinder(lanX, lanY+0.135, pz, 0.082, 0.014, 0.055, 6, true, true)

	// Resting canvas mail pickup sack and twine-tied parcel beside the pillar base.
	pstoAddMailbag(bs, px+0.28, 0.0, pz+0.10, 0.15, 0.42)
	pstoAddParcel(bs, px+0.26, 0.0, pz-0.16, 0.22, 0.14, 0.18, rng.RangeF(-0.3, 0.3))
	_ = h
}

// -----------------------------------------------------------------------------
// 5. parcel-scale: Vintage brass & cast-iron counter parcel scale with weights
// -----------------------------------------------------------------------------

func pstoBuildParcelScale(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	_ = w
	_ = d
	_ = h

	// Heavy cast-iron stepped plinth base with four brass leveling feet.
	footY := 0.025
	for _, fx := range []float64{-0.22, 0.22} {
		for _, fz := range []float64{-0.16, 0.16} {
			bs.brass.AddCylinder(fx, 0, fz, 0.022, 0.018, footY, 10, true, true)
		}
	}
	bs.iron.AddBox(-0.26, footY, -0.19, 0.26, 0.095, 0.19)
	bs.iron.AddBox(-0.21, 0.095, -0.15, 0.21, 0.155, 0.15)

	// Rear upright brass & cast-iron dial column with circular graduated dial face.
	dialCX, dialCY, dialCZ := -0.02, 0.46, -0.10
	bs.iron.AddCylinder(dialCX, 0.155, dialCZ, 0.044, 0.034, 0.20, 14, true, true)
	// Brass circular dial housing bezel.
	dialR := 0.145
	bs.brass.AddCylinderBetween([3]float64{dialCX, dialCY, dialCZ - 0.038}, [3]float64{dialCX, dialCY, dialCZ + 0.038}, dialR, dialR, 20, true, true)
	// Cream enamel dial face.
	bs.envelope.AddCylinderBetween([3]float64{dialCX, dialCY, dialCZ + 0.036}, [3]float64{dialCX, dialCY, dialCZ + 0.042}, dialR*0.86, dialR*0.86, 20, true, true)
	// Cast-iron indicator needle pointing toward ~35 degrees.
	bs.iron.AddCylinderBetween([3]float64{dialCX, dialCY, dialCZ + 0.045}, [3]float64{dialCX + 0.068, dialCY + 0.072, dialCZ + 0.045}, 0.008, 0.003, 6, true, true)
	bs.brass.AddSphere([3]float64{dialCX, dialCY, dialCZ + 0.048}, 0.014, 0.014, 0.010, 6, 10)
	// Frosted/clear protective dial glass cover.
	bs.glass.AddCylinderBetween([3]float64{dialCX, dialCY, dialCZ + 0.048}, [3]float64{dialCX, dialCY, dialCZ + 0.052}, dialR*0.88, dialR*0.88, 20, true, true)
	// Brass finial on top of the dial bezel.
	bs.brass.AddCylinder(dialCX, dialCY+dialR, dialCZ, 0.016, 0.008, 0.045, 10, true, true)
	bs.brass.AddSphere([3]float64{dialCX, dialCY + dialR + 0.05, dialCZ}, 0.016, 0.016, 0.016, 6, 10)

	// Weighing platform pedestal and slatted brass & oak pan in front of the dial.
	panCX, panY, panCZ := -0.02, 0.27, 0.06
	bs.brass.AddCylinder(panCX, 0.155, panCZ, 0.028, 0.024, panY-0.155, 12, true, true)
	bs.brass.AddBox(panCX-0.18, panY, panCZ-0.13, panCX+0.18, panY+0.018, panCZ+0.13)
	for i := range 5 {
		sx := panCX - 0.15 + float64(i)*0.075
		bs.oak.AddBox(sx-0.026, panY+0.018, panCZ-0.115, sx+0.026, panY+0.028, panCZ+0.115)
	}

	// Twine-tied kraft parcel sitting on the weighing platform.
	pstoAddParcel(bs, panCX, panY+0.028, panCZ, 0.24, 0.14, 0.18, rng.RangeF(-0.16, 0.16))

	// Side oak counterweight block holding 4 graduated brass calibration weights.
	bs.oak.AddBox(0.24, 0.0, -0.08, 0.36, 0.036, 0.16)
	weightRadii := []float64{0.022, 0.018, 0.014, 0.011}
	weightHeights := []float64{0.062, 0.050, 0.040, 0.032}
	for i := range weightRadii {
		wz := -0.045 + float64(i)*0.056
		r := weightRadii[i]
		wh := weightHeights[i]
		bs.brass.AddCylinder(0.30, 0.036, wz, r, r*0.92, wh, 12, true, true)
		bs.brass.AddSphere([3]float64{0.30, 0.036 + wh + r*0.45, wz}, r*0.48, r*0.48, r*0.48, 6, 8)
	}

	// Small brass counter inspection lamp illuminating the dial face from the left.
	bs.brass.AddCylinder(-0.29, 0.0, -0.06, 0.048, 0.040, 0.018, 12, true, true)
	bs.brass.AddCylinderBetween([3]float64{-0.29, 0.018, -0.06}, [3]float64{-0.29, 0.42, -0.06}, 0.008, 0.007, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{-0.29, 0.42, -0.06}, [3]float64{-0.22, 0.46, 0.02}, 0.007, 0.009, 8, true, true)
	bs.shade.AddLampShade(-0.22, 0.43, 0.02, 0.052, 0.018, 0.040, 12)
	bs.lampGlow.AddSphere([3]float64{-0.22, 0.425, 0.02}, 0.024, 0.026, 0.024, 6, 10)
}

// -----------------------------------------------------------------------------
// 6. mail-cart: Rolling canvas & iron mailroom trolley loaded with sacks/parcels
// -----------------------------------------------------------------------------

func pstoBuildMailCart(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	hw, hd := w*0.5, d*0.5
	wheelR := 0.095
	deckY := wheelR*2.0 + 0.02

	// Four spoked cast-iron caster wheels resting flush at y = 0.
	for _, wx := range []float64{-hw + 0.16, hw - 0.16} {
		for _, wz := range []float64{-hd + 0.10, hd - 0.10} {
			// Wheel rim (torus rotated so axle runs along Z).
			bs.iron.AddTorus([3]float64{wx, wheelR, wz}, wheelR-0.016, 0.018, 16, 6, math.Pi*0.5, 0, 0)
			// Brass hub and axle fork.
			bs.brass.AddCylinderBetween([3]float64{wx, wheelR, wz - 0.024}, [3]float64{wx, wheelR, wz + 0.024}, 0.022, 0.022, 10, true, true)
			bs.iron.AddBox(wx-0.022, wheelR, wz-0.032, wx+0.022, deckY, wz+0.032)
		}
	}

	// Cast-iron lower chassis frame and oak deck slats.
	bs.iron.AddBox(-hw+0.06, deckY, -hd+0.04, hw-0.06, deckY+0.038, hd-0.04)
	for i := range 5 {
		sz := -hd + 0.08 + float64(i)*((d-0.16)/4.0)
		bs.oak.AddBox(-hw+0.08, deckY+0.038, sz-0.035, hw-0.08, deckY+0.056, sz+0.035)
	}

	// Tubular cast-iron cage uprights and top rim rails.
	rimY := h - 0.14
	for _, cx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, cz := range []float64{-hd + 0.06, hd - 0.06} {
			bs.iron.AddCylinder(cx, deckY+0.038, cz, 0.014, 0.014, rimY-(deckY+0.038), 10, true, true)
		}
	}
	// Top perimeter iron rails.
	bs.iron.AddCylinderBetween([3]float64{-hw + 0.08, rimY, -hd + 0.06}, [3]float64{hw - 0.08, rimY, -hd + 0.06}, 0.014, 0.014, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{-hw + 0.08, rimY, hd - 0.06}, [3]float64{hw - 0.08, rimY, hd - 0.06}, 0.014, 0.014, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{-hw + 0.08, rimY, -hd + 0.06}, [3]float64{-hw + 0.08, rimY, hd - 0.06}, 0.014, 0.014, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{hw - 0.08, rimY, -hd + 0.06}, [3]float64{hw - 0.08, rimY, hd - 0.06}, 0.014, 0.014, 10, true, true)

	// Deep canvas hopper basket suspended inside the iron cage with oak corner rub-strips.
	bs.canvas.AddBox(-hw+0.10, deckY+0.06, -hd+0.08, hw-0.10, rimY-0.01, hd-0.08)
	// Brass grommet rivets along the top canvas rim.
	for i := range 6 {
		rx := -hw + 0.16 + float64(i)*((w-0.32)/5.0)
		bs.brass.AddSphere([3]float64{rx, rimY - 0.02, hd - 0.075}, 0.011, 0.011, 0.011, 5, 8)
		bs.brass.AddSphere([3]float64{rx, rimY - 0.02, -hd + 0.075}, 0.011, 0.011, 0.011, 5, 8)
	}

	// Curved brass push handle extending off the +X end.
	handleX := hw + 0.06
	handleY := h - 0.02
	bs.iron.AddCylinderBetween([3]float64{hw - 0.08, rimY, -hd + 0.10}, [3]float64{handleX, handleY, -hd + 0.10}, 0.013, 0.013, 8, true, true)
	bs.iron.AddCylinderBetween([3]float64{hw - 0.08, rimY, hd - 0.10}, [3]float64{handleX, handleY, hd - 0.10}, 0.013, 0.013, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{handleX, handleY, -hd + 0.10}, [3]float64{handleX, handleY, hd - 0.10}, 0.017, 0.017, 10, true, true)

	// Overflowing cargo: two canvas mailbags, stacked kraft parcels, and letter bundles.
	pstoAddMailbag(bs, -hw*0.42, rimY-0.22, -0.06, 0.18, 0.44)
	pstoAddMailbag(bs, -hw*0.18, rimY-0.20, 0.10, 0.16, 0.38)
	pstoAddParcel(bs, hw*0.24, rimY-0.04, -0.06, 0.34, 0.20, 0.28, rng.RangeF(-0.18, 0.18))
	pstoAddParcel(bs, hw*0.20, rimY+0.16, -0.04, 0.24, 0.14, 0.20, rng.RangeF(-0.26, 0.26))
	pstoAddLetterBundle(bs, -0.02, rimY-0.02, 0.16, 0.20, 0.10, 0.14, 0.22)

	// Clip-on brass postal route lantern on the front-left corner post.
	lanX, lanY, lanZ := -hw+0.04, rimY+0.02, hd-0.04
	bs.brass.AddCylinder(lanX, lanY, lanZ, 0.042, 0.042, 0.024, 10, true, true)
	bs.glass.AddCylinder(lanX, lanY+0.024, lanZ, 0.036, 0.036, 0.085, 10, false, false)
	bs.lampGlow.AddSphere([3]float64{lanX, lanY + 0.064, lanZ}, 0.024, 0.030, 0.024, 6, 10)
	bs.brass.AddCylinder(lanX, lanY+0.109, lanZ, 0.048, 0.012, 0.032, 10, true, true)
}

// -----------------------------------------------------------------------------
// 7. writing-desk: Standing lobby writing desk with stationery gallery & lamp
// -----------------------------------------------------------------------------

func pstoBuildWritingDesk(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	hw, hd := w*0.5, d*0.5
	deskH := 1.04

	// Twin quartered-oak trestle pedestals with marble floor plinths.
	for _, px := range []float64{-hw + 0.18, hw - 0.18} {
		bs.marble.AddBox(px-0.11, 0, -hd+0.04, px+0.11, 0.08, hd-0.04)
		bs.oak.AddBox(px-0.075, 0.08, -hd+0.08, px+0.075, deskH-0.06, hd-0.08)
		// Decorative brass vertical inlay on each pedestal.
		bs.brass.AddBox(px-0.014, 0.18, hd-0.08, px+0.014, deskH-0.18, hd-0.07)
	}
	// Stretcher beam and brass lobby footrest rail.
	bs.oak.AddBox(-hw+0.25, 0.24, -0.05, hw-0.25, 0.34, 0.05)
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.18, 0.18, hd - 0.08}, [3]float64{hw - 0.18, 0.18, hd - 0.08}, 0.016, 0.016, 10, true, true)

	// Under-desk cast-iron mesh waste-paper bin centered below the stretcher.
	bs.iron.AddCylinder(0, 0, -0.04, 0.14, 0.17, 0.32, 12, true, false)
	bs.iron.AddLathe(0, 0, -0.04, [][2]float64{{0.17, 0.32}, {0.164, 0.32}, {0.134, 0.006}, {0, 0.006}}, 12, false, false)
	bs.brass.AddTorus([3]float64{0, 0.32, -0.04}, 0.17, 0.008, 12, 5, 0, 0, 0)

	// Oak apron and veined marble writing slab.
	bs.oak.AddBox(-hw+0.04, deskH-0.12, -hd+0.04, hw-0.04, deskH-0.045, hd-0.04)
	bs.marble.AddBox(-hw, deskH-0.045, -hd, hw, deskH, hd)

	// Rear oak stationery gallery rack stocked with telegram forms & envelopes.
	galH := h - deskH
	galZ0 := -hd + 0.02
	galZ1 := -hd + 0.22
	bs.oak.AddBox(-hw+0.04, deskH, galZ0, hw-0.04, deskH+galH*0.82, galZ0+0.028)
	bs.oak.AddBox(-hw+0.04, deskH, galZ0, -hw+0.075, deskH+galH*0.82, galZ1)
	bs.oak.AddBox(hw-0.075, deskH, galZ0, hw-0.04, deskH+galH*0.82, galZ1)
	// Brass gallery top rail.
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.06, deskH + galH*0.86, galZ0 + 0.015}, [3]float64{hw - 0.06, deskH + galH*0.86, galZ0 + 0.015}, 0.012, 0.012, 10, true, true)

	// Four divided form compartments filled with cream telegram slips and postcards.
	slots := 4
	slotW := (w - 0.18) / float64(slots)
	for i := range slots {
		sx0 := -hw + 0.09 + float64(i)*slotW
		if i > 0 {
			bs.oak.AddBox(sx0-0.008, deskH, galZ0+0.028, sx0+0.008, deskH+galH*0.64, galZ1)
		}
		cx := sx0 + slotW*0.5
		bs.envelope.AddOrientedBox([3]float64{cx, deskH + 0.11, galZ0 + 0.09}, [3]float64{slotW * 0.72, 0.19, 0.022}, -0.14, 0, 0)
	}

	// Twin cast-iron & brass inkwells with chained brass fountain pens.
	for _, ix := range []float64{-0.46, 0.46} {
		bs.iron.AddCylinder(ix, deskH, 0.02, 0.036, 0.030, 0.038, 10, true, true)
		bs.brass.AddCylinder(ix, deskH+0.038, 0.02, 0.020, 0.018, 0.014, 10, true, true)
		// Angled brass pen resting in holder.
		bs.brass.AddCylinderBetween([3]float64{ix + 0.06, deskH + 0.008, 0.04}, [3]float64{ix + 0.14, deskH + 0.13, -0.02}, 0.005, 0.004, 6, true, true)
	}

	// Desk blotter pad and loose cream envelopes on the marble writing surface.
	bs.iron.AddBox(-0.26, deskH, 0.06, 0.26, deskH+0.008, 0.28)
	bs.envelope.AddOrientedBox([3]float64{-0.04, deskH + 0.012, 0.16}, [3]float64{0.22, 0.006, 0.14}, 0, rng.RangeF(-0.15, 0.15), 0)
	pstoAddLetterBundle(bs, 0.62, deskH, 0.14, 0.18, 0.045, 0.12, -0.18)

	// Warm brass banker's reading lamp centered atop the writing desk.
	pstoAddBankerLamp(bs, 0, deskH, -0.06, 0.96, 0)
}

// -----------------------------------------------------------------------------
// 8. post-office-hall: Assembled vintage post office lobby & mailroom hall
// -----------------------------------------------------------------------------

func pstoBuildPostOfficeHall(bs *pstoBuilderSet, w, d, h float64, rng *pstoRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12

	// Checkered veined-marble & quartered-oak lobby floor platform resting at y = 0.
	bs.oak.AddBox(-hw, 0, -hd, hw, floorH, hd)
	tileCols, tileRows := 8, 6
	tileW := (w - 0.40) / float64(tileCols)
	tileD := (d - 0.40) / float64(tileRows)
	for r := range tileRows {
		for c := range tileCols {
			if (r+c)%2 != 0 {
				continue
			}
			x0 := -hw + 0.20 + float64(c)*tileW
			z0 := -hd + 0.20 + float64(r)*tileD
			bs.marble.AddBox(x0, floorH, z0, x0+tileW-0.01, floorH+0.012, z0+tileD-0.01)
		}
	}

	// Wainscoted rear & left oak hall walls with marble dado plinth and crown cornice.
	wallT := 0.18
	wallZ := -hd + wallT
	bs.oak.AddBox(-hw, floorH, -hd, hw, h, wallZ)
	bs.marble.AddBox(-hw, floorH, wallZ, hw, floorH+0.18, wallZ+0.03)
	bs.oak.AddBox(-hw, h-0.18, -hd, hw, h, wallZ+0.12)

	// Left side architectural wall.
	bs.oak.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd-0.20)
	bs.marble.AddBox(-hw+wallT, floorH, -hd, -hw+wallT+0.03, floorH+0.18, hd-0.20)
	bs.oak.AddBox(-hw, h-0.18, -hd, -hw+wallT+0.12, h, hd-0.20)

	// 1. Central rear teller service window & barred counter.
	var teller pstoBuilderSet
	pstoBuildTellerWindow(&teller, 2.40, 0.92, 2.25, rng)
	pstoAppendSet(bs, &teller, [3]float64{-0.25, floorH, -1.15}, 0, 0, 0, 1.0)

	// 2. Left wall bank of brushed-brass P.O. boxes.
	var pobox pstoBuilderSet
	pstoBuildPOBoxWall(&pobox, 2.20, 0.52, 2.35, rng)
	pstoAppendSet(bs, &pobox, [3]float64{-hw + wallT + 0.30, floorH, 0.35}, 0, math.Pi*0.5, 0, 1.0)

	// 3. Rear-right mailroom pigeonhole sorting rack.
	var rack pstoBuilderSet
	pstoBuildSortingRack(&rack, 1.95, 0.82, 2.05, rng)
	pstoAppendSet(bs, &rack, [3]float64{2.45, floorH, wallZ + 0.50}, 0, -0.18, 0, 0.96)

	// 4. Foreground public lobby standing writing desk.
	var desk pstoBuilderSet
	pstoBuildWritingDesk(&desk, 1.65, 0.68, 1.48, rng)
	pstoAppendSet(bs, &desk, [3]float64{-0.40, floorH, 1.65}, 0, math.Pi, 0, 1.0)

	// 5. Right-side rolling canvas mail cart loaded with bags and parcels.
	var cart pstoBuilderSet
	pstoBuildMailCart(&cart, 1.18, 0.72, 1.05, rng)
	pstoAppendSet(bs, &cart, [3]float64{2.35, floorH, 1.15}, 0, -0.45, 0, 1.0)

	// 6. Precision brass parcel scale placed on the teller marble counter.
	var scale pstoBuilderSet
	pstoBuildParcelScale(&scale, 0.72, 0.50, 0.78, rng)
	pstoAppendSet(bs, &scale, [3]float64{-1.05, floorH + 1.02, -0.92}, 0, 0.25, 0, 0.72)

	// 7. Cast-iron pillar mailbox positioned by the front-right lobby entrance.
	var pillar pstoBuilderSet
	pstoBuildPillarMailbox(&pillar, 0.78, 0.74, 1.72, rng)
	pstoAppendSet(bs, &pillar, [3]float64{3.10, floorH, 2.20}, 0, -0.52, 0, 0.96)

	// Twin overhead brass pendant post office hall lamps glowing above the lobby.
	for _, lx := range []float64{-1.20, 1.10} {
		bs.brass.AddCylinder(lx, h-0.58, 0.25, 0.012, 0.012, 0.50, 8, true, true)
		bs.shade.AddLampShade(lx, h-0.68, 0.25, 0.18, 0.055, 0.10, 16)
		bs.lampGlow.AddSphere([3]float64{lx, h - 0.74, 0.25}, 0.082, 0.088, 0.082, 8, 12)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with vintage post office lighting
// -----------------------------------------------------------------------------

// BuildPostofficeSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated post office prop GLB asset under style-matched lighting.
func BuildPostofficeSceneDoc(glbRelPath string, report PostofficeReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.45)

	az := 0.46
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := pstoLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := pstoResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = pstoResolveStyle(DefaultPostofficeStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.32)

	modelID := "postoffice_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    pstoRoundF32(camX),
			Y:    pstoRoundF32(camY),
			PosZ: pstoRoundF32(camZ),
			RotX: pstoRoundF32(camPitch),
			RotY: pstoRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "postoffice_key",
			Name: "Post Office Key Light",
			X:    pstoRoundF32(cx - dist*0.58),
			Y:    pstoRoundF32(cy + dist*1.08),
			PosZ: pstoRoundF32(cz + dist*0.66),
			RotX: -0.62,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "postoffice_fill",
			Name: "Post Office Lobby Fill",
			X:    pstoRoundF32(cx + spanX*0.72),
			Y:    pstoRoundF32(max(1.6, spanY*0.86)),
			PosZ: pstoRoundF32(cz + spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     pstoRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Postoffice " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Postoffice - " + report.Type,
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
				HeightFalloff: 0.16,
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

// BuildPostofficeSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated post office asset.
func BuildPostofficeSceneYAML(glbRelPath string, report PostofficeReport) ([]byte, error) {
	doc := BuildPostofficeSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate postoffice scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode postoffice scene: %w", err)
	}
	return raw, nil
}

func pstoLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(pstoClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func pstoRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
