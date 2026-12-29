package authorcore

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshAltarStyle identifies one of the procedural RPG altar and shrine presets.
type MeshAltarStyle string

// Supported procedural altar and shrine styles.
const (
	MeshAltarTemple  MeshAltarStyle = "temple"
	MeshAltarRunic   MeshAltarStyle = "runic"
	MeshAltarEnchant MeshAltarStyle = "enchant"
	MeshAltarShrine  MeshAltarStyle = "shrine"
	MeshAltarGothic  MeshAltarStyle = "gothic"
)

// Defaults for procedural altar generation.
const (
	DefaultMeshAltarStyle       MeshAltarStyle = MeshAltarTemple
	DefaultMeshAltarWidth       float64        = 1.8
	DefaultMeshAltarDepth       float64        = 0.9
	DefaultMeshAltarHeight      float64        = 1.05
	DefaultMeshAltarStoneColor  string         = "#8A867E"
	DefaultMeshAltarClothColor  string         = "#7A1F2B"
	DefaultMeshAltarAccentColor string         = "#D4AF37"
	DefaultMeshAltarSeed        int64          = 1
)

// MeshAltarStyles returns all supported altar styles in canonical order.
func MeshAltarStyles() []MeshAltarStyle {
	return []MeshAltarStyle{
		MeshAltarTemple,
		MeshAltarRunic,
		MeshAltarEnchant,
		MeshAltarShrine,
		MeshAltarGothic,
	}
}

// MeshAltarStyleNames returns all supported altar style names as strings in canonical order.
func MeshAltarStyleNames() []string {
	styles := MeshAltarStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// MeshAltarOptions configures procedural RPG temple altar, enchanting pedestal,
// gothic shrine, runic slab, and wayside offering table generation.
type MeshAltarOptions struct {
	Style       MeshAltarStyle `json:"style,omitempty"`
	Width       float64        `json:"width,omitempty"`
	Depth       float64        `json:"depth,omitempty"`
	Height      float64        `json:"height,omitempty"`
	Steps       *bool          `json:"steps,omitempty"`
	Candles     *bool          `json:"candles,omitempty"`
	Glow        *bool          `json:"glow,omitempty"`
	StoneColor  string         `json:"stoneColor,omitempty"`
	ClothColor  string         `json:"clothColor,omitempty"`
	AccentColor string         `json:"accentColor,omitempty"`
	Seed        int64          `json:"seed,omitempty"`
}

// MeshAltarReport summarizes a generated procedural altar GLB asset.
type MeshAltarReport struct {
	Style       MeshAltarStyle `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Steps       bool           `json:"steps"`
	Candles     bool           `json:"candles"`
	Glow        bool           `json:"glow"`
	StoneColor  string         `json:"stoneColor"`
	ClothColor  string         `json:"clothColor"`
	AccentColor string         `json:"accentColor"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type maltResolvedOpts struct {
	style       MeshAltarStyle
	width       float64
	depth       float64
	height      float64
	steps       bool
	candles     bool
	glow        bool
	stoneHex    string
	clothHex    string
	accentHex   string
	stoneColor  math3d.Vec4
	clothColor  math3d.Vec4
	accentColor math3d.Vec4
	seed        int64
}

func maltIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func maltBoolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func maltSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func maltParseHexColor(raw string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return "", math3d.Vec4{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	canon := "#" + strings.ToUpper(s)
	return canon, math3d.Vec4{
		X: maltSRGBToLinear(r),
		Y: maltSRGBToLinear(g),
		Z: maltSRGBToLinear(b),
		W: 1.0,
	}, nil
}

func maltResolveOptions(opts MeshAltarOptions) (maltResolvedOpts, error) {
	style := MeshAltarStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = DefaultMeshAltarStyle
	}
	switch style {
	case MeshAltarTemple, MeshAltarRunic, MeshAltarEnchant, MeshAltarShrine, MeshAltarGothic:
	default:
		return maltResolvedOpts{}, fmt.Errorf("author: unsupported altar style %q (want one of: %s)", opts.Style, strings.Join(MeshAltarStyleNames(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = DefaultMeshAltarWidth
	} else if !maltIsPosFinite(w) {
		return maltResolvedOpts{}, fmt.Errorf("author: altar width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = DefaultMeshAltarDepth
	} else if !maltIsPosFinite(d) {
		return maltResolvedOpts{}, fmt.Errorf("author: altar depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultMeshAltarHeight
	} else if !maltIsPosFinite(h) {
		return maltResolvedOpts{}, fmt.Errorf("author: altar height must be positive, got %v", opts.Height)
	}

	stoneRaw := strings.TrimSpace(opts.StoneColor)
	if stoneRaw == "" {
		stoneRaw = DefaultMeshAltarStoneColor
	}
	stoneHex, stoneCol, err := maltParseHexColor(stoneRaw)
	if err != nil {
		return maltResolvedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	clothRaw := strings.TrimSpace(opts.ClothColor)
	if clothRaw == "" {
		clothRaw = DefaultMeshAltarClothColor
	}
	clothHex, clothCol, err := maltParseHexColor(clothRaw)
	if err != nil {
		return maltResolvedOpts{}, diag.Usagef("-cloth-color: %v", err)
	}

	accentRaw := strings.TrimSpace(opts.AccentColor)
	if accentRaw == "" {
		accentRaw = DefaultMeshAltarAccentColor
	}
	accentHex, accentCol, err := maltParseHexColor(accentRaw)
	if err != nil {
		return maltResolvedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMeshAltarSeed
	}

	return maltResolvedOpts{
		style:       style,
		width:       w,
		depth:       d,
		height:      h,
		steps:       maltBoolOr(opts.Steps, true),
		candles:     maltBoolOr(opts.Candles, true),
		glow:        maltBoolOr(opts.Glow, true),
		stoneHex:    stoneHex,
		clothHex:    clothHex,
		accentHex:   accentHex,
		stoneColor:  stoneCol,
		clothColor:  clothCol,
		accentColor: accentCol,
		seed:        seed,
	}, nil
}

// maltRNG is a deterministic xorshift64* PRNG for organic stone and candle variation.
type maltRNG struct {
	state uint64
}

func maltNewRNG(seed int64) *maltRNG {
	s := uint64(seed) ^ 0x4d455348414c5452
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &maltRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *maltRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *maltRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *maltRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// maltMeshBuilder accumulates vertices and triangle indices for one PBR material slot.
type maltMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type maltBuilderSet struct {
	stone     maltMeshBuilder
	stoneDark maltMeshBuilder
	cloth     maltMeshBuilder
	trim      maltMeshBuilder
	wax       maltMeshBuilder
	parchment maltMeshBuilder
	glow      maltMeshBuilder
}

func (bs *maltBuilderSet) AllBuilders() []*maltMeshBuilder {
	return []*maltMeshBuilder{
		&bs.stone,
		&bs.stoneDark,
		&bs.cloth,
		&bs.trim,
		&bs.wax,
		&bs.parchment,
		&bs.glow,
	}
}

func maltVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func maltVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func maltVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func maltVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func maltVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func maltVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func maltVecNorm(a [3]float64) [3]float64 {
	l := maltVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func maltToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func maltRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func maltPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *maltMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := maltVecSub(c, a)
	ac := maltVecSub(d, a)
	cr := maltVecCross(ab, ac)
	if maltVecLen(cr) < 1e-12 {
		return
	}
	n := maltVecNorm(cr)
	base := uint32(len(b.pos))
	nv := maltToVec3(n)
	b.pos = append(b.pos, maltToVec3(a), maltToVec3(c), maltToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		maltPlanarUV(a, n, uvScale),
		maltPlanarUV(c, n, uvScale),
		maltPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *maltMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := maltVecSub(c, a)
	ad := maltVecSub(e, a)
	cr := maltVecCross(ab, ad)
	if maltVecLen(cr) < 1e-12 {
		cr = maltVecCross(maltVecSub(d, c), maltVecSub(e, c))
		if maltVecLen(cr) < 1e-12 {
			return
		}
	}
	n := maltVecNorm(cr)
	base := uint32(len(b.pos))
	nv := maltToVec3(n)
	b.pos = append(b.pos, maltToVec3(a), maltToVec3(c), maltToVec3(d), maltToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		maltPlanarUV(a, n, uvScale),
		maltPlanarUV(c, n, uvScale),
		maltPlanarUV(d, n, uvScale),
		maltPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *maltMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

// addBeveledBox builds a slab with chamfered top and bottom perimeter edges.
func (b *maltMeshBuilder) AddBeveledBox(x0, y0, z0, x1, y1, z1, bev float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	maxBev := math.Min(math.Min(dx, dz)*0.25, dy*0.35)
	if bev <= 1e-5 || maxBev <= 1e-5 {
		b.AddBox(x0, y0, z0, x1, y1, z1)
		return
	}
	if bev > maxBev {
		bev = maxBev
	}

	// Build 4 rings from y0 -> y0+bev -> y1-bev -> y1 with inset on top and bottom.
	rings := [4][4][3]float64{
		{
			{x0 + bev, y0, z1 - bev},
			{x1 - bev, y0, z1 - bev},
			{x1 - bev, y0, z0 + bev},
			{x0 + bev, y0, z0 + bev},
		},
		{
			{x0, y0 + bev, z1},
			{x1, y0 + bev, z1},
			{x1, y0 + bev, z0},
			{x0, y0 + bev, z0},
		},
		{
			{x0, y1 - bev, z1},
			{x1, y1 - bev, z1},
			{x1, y1 - bev, z0},
			{x0, y1 - bev, z0},
		},
		{
			{x0 + bev, y1, z1 - bev},
			{x1 - bev, y1, z1 - bev},
			{x1 - bev, y1, z0 + bev},
			{x0 + bev, y1, z0 + bev},
		},
	}

	for r := range 3 {
		for i := range 4 {
			ni := (i + 1) % 4
			b.AddQuad(rings[r][i], rings[r][ni], rings[r+1][ni], rings[r+1][i], 1.0)
		}
	}
	// Top and bottom caps.
	b.AddQuad(rings[3][0], rings[3][1], rings[3][2], rings[3][3], 1.0)
	b.AddQuad(rings[0][3], rings[0][2], rings[0][1], rings[0][0], 1.0)
}

func (b *maltMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return maltVecAdd(center, maltRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

// addFrustumY builds a vertical tapered polygonal prism (e.g. octagonal pedestal or cylinder).
func (b *maltMeshBuilder) AddFrustumY(cx, cz, y0, y1, r0, r1 float64, sides int, rotOffset float64, capBot, capTop bool) {
	if sides < 3 || y1 <= y0+1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	bot := make([][3]float64, sides)
	top := make([][3]float64, sides)
	for i := range sides {
		ang := rotOffset + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = [3]float64{cx + r0*ca, y0, cz + r0*sa}
		top[i] = [3]float64{cx + r1*ca, y1, cz + r1*sa}
	}
	for i := range sides {
		ni := (i + 1) % sides
		if r0 > 1e-6 && r1 > 1e-6 {
			b.AddQuad(bot[ni], bot[i], top[i], top[ni], 1.0)
		} else if r1 <= 1e-6 {
			b.AddTri(bot[ni], bot[i], [3]float64{cx, y1, cz}, 1.0)
		} else {
			b.AddTri([3]float64{cx, y0, cz}, top[i], top[ni], 1.0)
		}
	}
	if capTop && r1 > 1e-6 {
		center := [3]float64{cx, y1, cz}
		for i := range sides {
			ni := (i + 1) % sides
			b.AddTri(center, top[ni], top[i], 1.0)
		}
	}
	if capBot && r0 > 1e-6 {
		center := [3]float64{cx, y0, cz}
		for i := range sides {
			ni := (i + 1) % sides
			b.AddTri(center, bot[i], bot[ni], 1.0)
		}
	}
}

// addFlutedColumn builds a classical fluted stone column with base plinth, shaft, and capital.
func (b *maltMeshBuilder) addFlutedColumn(cx, cz, y0, y1, r float64, flutes int) {
	h := y1 - y0
	if h < 1e-4 || r < 1e-4 {
		return
	}
	if flutes < 6 {
		flutes = 8
	}
	plinthH := h * 0.11
	capH := h * 0.12
	shaftY0 := y0 + plinthH
	shaftY1 := y1 - capH

	// Base square plinth + collar.
	pr := r * 1.28
	b.AddBox(cx-pr, y0, cz-pr, cx+pr, y0+plinthH*0.58, cz+pr)
	b.AddFrustumY(cx, cz, y0+plinthH*0.58, shaftY0, r*1.16, r*1.02, 12, 0, false, true)

	// Fluted shaft: alternate outer ridge and inner concave flute valley.
	segs := flutes * 2
	bot := make([][3]float64, segs)
	top := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		rad := r
		if i%2 == 1 {
			rad = r * 0.87
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = [3]float64{cx + rad*ca, shaftY0, cz + rad*sa}
		top[i] = [3]float64{cx + rad*0.95*ca, shaftY1, cz + rad*0.95*sa}
	}
	for i := range segs {
		ni := (i + 1) % segs
		b.AddQuad(bot[ni], bot[i], top[i], top[ni], 1.5)
	}

	// Echinus + abacus capital.
	b.AddFrustumY(cx, cz, shaftY1, y1-capH*0.42, r*0.98, r*1.20, 12, 0, true, false)
	b.AddBox(cx-pr, y1-capH*0.42, cz-pr, cx+pr, y1, cz+pr)
}

// addCrystal builds a faceted bipyramid arcane crystal centered at (cx, cy, cz).
func (b *maltMeshBuilder) AddCrystal(cx, cy, cz, r, h float64, sides int) {
	if sides < 4 {
		sides = 6
	}
	hh := h * 0.5
	midY0 := cy - hh*0.32
	midY1 := cy + hh*0.32
	b.AddFrustumY(cx, cz, cy-hh, midY0, 0, r*0.86, sides, 0, false, false)
	b.AddFrustumY(cx, cz, midY0, midY1, r*0.86, r, sides, 0, false, false)
	b.AddFrustumY(cx, cz, midY1, cy+hh, r, 0, sides, 0, false, false)
}

// addTorusRingY builds a horizontal faceted ring centered at (cx, cy, cz).
func (b *maltMeshBuilder) addTorusRingY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 16
	}
	if minorSegs < 4 {
		minorSegs = 6
	}
	pt := func(u, v float64) [3]float64 {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		rad := majorR + minorR*cv
		return [3]float64{cx + rad*cu, cy + minorR*sv, cz + rad*su}
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			p00 := pt(u0, v0)
			p10 := pt(u1, v0)
			p11 := pt(u1, v1)
			p01 := pt(u0, v1)
			b.AddQuad(p00, p01, p11, p10, 2.0)
		}
	}
}

func (b *maltMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * sx)
		b.pos[i].Y = float32(float64(b.pos[i].Y)*sy + dy)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.nrm {
			n := maltVecNorm([3]float64{
				float64(b.nrm[i].X) * invX,
				float64(b.nrm[i].Y) * invY,
				float64(b.nrm[i].Z) * invZ,
			})
			b.nrm[i] = maltToVec3(n)
		}
	}
}

func maltSetBoundsY(bs *maltBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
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

// maltComputeTangents computes orthogonalized per-vertex Vec4 tangents.
func maltComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && GenerateGLTFAwareTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1, y1, z1 := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		x2, y2, z2 := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		s1, t1 := float64(u1.X-u0.X), float64(u1.Y-u0.Y)
		s2, t2 := float64(u2.X-u0.X), float64(u2.Y-u0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range [3]uint32{i0, i1, i2} {
			tan1[vi] = maltVecAdd(tan1[vi], sdir)
			tan2[vi] = maltVecAdd(tan2[vi], tdir)
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := range n {
		nv := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		proj := maltVecSub(t, maltVecScale(nv, maltVecDot(nv, t)))
		if maltVecLen(proj) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(maltVecDot(nv, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			proj = maltVecCross(nv, ref)
		}
		proj = maltVecNorm(proj)
		w := float32(1.0)
		if maltVecDot(maltVecCross(nv, t), tan2[i]) < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: float32(proj[0]), Y: float32(proj[1]), Z: float32(proj[2]), W: w}
	}
	mesh.Tangents = tangents
}

// maltAddCandleCluster adds a brass saucer holder, 2 wax pillar candles with deterministic
// height variation, and flame tips (emissive when glow is enabled).
func maltAddCandleCluster(bs *maltBuilderSet, x, y, z float64, scale float64, rng *maltRNG, glow bool) {
	// Brass saucer dish.
	bs.trim.AddFrustumY(x, z, y, y+0.018*scale, 0.068*scale, 0.078*scale, 10, 0, true, true)
	bs.trim.AddFrustumY(x, z, y+0.018*scale, y+0.028*scale, 0.078*scale, 0.072*scale, 10, 0, false, true)

	// Main tall pillar candle + shorter companion candle.
	offsets := [2][3]float64{
		{-0.016 * scale, 0.16 * scale * rng.RangeF(0.85, 1.18), -0.010 * scale},
		{0.024 * scale, 0.105 * scale * rng.RangeF(0.82, 1.18), 0.016 * scale},
	}
	radii := [2]float64{0.024 * scale, 0.018 * scale}

	for i := range 2 {
		cx := x + offsets[i][0]
		ch := offsets[i][1]
		cz := z + offsets[i][2]
		cr := radii[i]
		cy0 := y + 0.024*scale
		cy1 := cy0 + ch
		bs.wax.AddFrustumY(cx, cz, cy0, cy1, cr*1.04, cr*0.96, 10, 0, true, true)
		// Melted wax lip collar near top.
		bs.wax.AddFrustumY(cx, cz, cy1-0.012*scale, cy1+0.004*scale, cr*1.05, cr*0.92, 10, 0, false, true)
		// Flame tip or unlit wick.
		if glow {
			flameH := 0.044 * scale * rng.RangeF(0.90, 1.15)
			flameR := 0.011 * scale
			bs.glow.AddFrustumY(cx, cz, cy1+0.004*scale, cy1+0.004*scale+flameH*0.35, flameR*0.5, flameR, 8, 0, true, false)
			bs.glow.AddFrustumY(cx, cz, cy1+0.004*scale+flameH*0.35, cy1+0.004*scale+flameH, flameR, 0, 8, 0, false, false)
		} else {
			bs.stoneDark.AddFrustumY(cx, cz, cy1+0.002*scale, cy1+0.018*scale, 0.003*scale, 0.002*scale, 6, 0, false, true)
		}
	}
}

// maltAddRectSteps builds a 2-step rectangular stone dais and returns the top surface Y.
func maltAddRectSteps(bs *maltBuilderSet, w, d, stepH float64, trimNosing bool) float64 {
	hw, hd := w*0.5, d*0.5
	// Lower step (widest).
	s0W, s0D := hw+0.34, hd+0.34
	bs.stoneDark.AddBox(-s0W+0.02, 0, -s0D+0.02, s0W-0.02, stepH*0.72, s0D-0.02)
	bs.stone.AddBeveledBox(-s0W, stepH*0.65, -s0D, s0W, stepH, s0D, 0.014)
	if trimNosing {
		bs.trim.AddBox(-s0W+0.02, stepH-0.012, s0D-0.025, s0W-0.02, stepH+0.003, s0D+0.004)
	}
	// Upper step.
	s1W, s1D := hw+0.17, hd+0.17
	bs.stoneDark.AddBox(-s1W+0.02, stepH, -s1D+0.02, s1W-0.02, stepH*1.72, s1D-0.02)
	bs.stone.AddBeveledBox(-s1W, stepH*1.65, -s1D, s1W, stepH*2.0, s1D, 0.014)
	if trimNosing {
		bs.trim.AddBox(-s1W+0.02, stepH*2.0-0.012, s1D-0.025, s1W-0.02, stepH*2.0+0.003, s1D+0.004)
	}
	return stepH * 2.0
}

// -----------------------------------------------------------------------------
// 1. temple: Classic carved stone cathedral altar
// -----------------------------------------------------------------------------

func maltBuildTemple(bs *maltBuilderSet, w, d, h float64, steps, candles, glow bool, rng *maltRNG) {
	hw, hd := w*0.5, d*0.5
	baseY := 0.0
	if steps {
		baseY = maltAddRectSteps(bs, w, d, h*0.10, false)
	}

	mensaH := h * 0.13
	mensaTopY := h
	mensaBotY := mensaTopY - mensaH
	bodyH := mensaBotY - baseY

	// Recessed central antependium body with carved dark inset panels.
	coreHW := hw * 0.72
	coreHD := hd * 0.64
	bs.stone.AddBox(-coreHW, baseY, -coreHD, coreHW, mensaBotY, coreHD)
	// Front and back recessed decorative frames.
	bs.stoneDark.AddBox(-coreHW*0.76, baseY+bodyH*0.14, coreHD-0.01, coreHW*0.76, mensaBotY-bodyH*0.14, coreHD+0.02)
	bs.stoneDark.AddBox(-coreHW*0.76, baseY+bodyH*0.14, -coreHD-0.02, coreHW*0.76, mensaBotY-bodyH*0.14, -coreHD+0.01)
	// Gilded border trim framing the front panel.
	bs.trim.AddBox(-coreHW*0.80, baseY+bodyH*0.11, coreHD+0.01, coreHW*0.80, baseY+bodyH*0.145, coreHD+0.028)
	bs.trim.AddBox(-coreHW*0.80, mensaBotY-bodyH*0.145, coreHD+0.01, coreHW*0.80, mensaBotY-bodyH*0.11, coreHD+0.028)

	// Four corner fluted support pillars.
	colR := math.Min(w, d) * 0.095
	colX := hw * 0.80
	colZ := hd * 0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.stone.addFlutedColumn(sx*colX, sz*colZ, baseY, mensaBotY, colR, 8)
		}
	}

	// Under-cornice molding + overhanging beveled mensa slab.
	bs.stoneDark.AddBox(-hw*0.92, mensaBotY-0.035, -hd*0.90, hw*0.92, mensaBotY, hd*0.90)
	bs.stone.AddBeveledBox(-hw, mensaBotY, -hd, hw, mensaTopY, hd, 0.026)

	// Draped altar cloth runner across the center third, hanging down front and back.
	clothHW := hw * 0.34
	clothThick := 0.014
	bs.cloth.AddBox(-clothHW, mensaTopY-0.002, -hd-clothThick, clothHW, mensaTopY+clothThick, hd+clothThick)
	// Front and rear hanging cloth drapes with subtle pleated ridges.
	drapeLen := bodyH * 0.62
	drapeBotY := mensaTopY - drapeLen
	bs.cloth.AddBox(-clothHW, drapeBotY, hd, clothHW, mensaTopY+clothThick, hd+clothThick*1.2)
	bs.cloth.AddBox(-clothHW, drapeBotY, -hd-clothThick*1.2, clothHW, mensaTopY+clothThick, -hd)
	for i := -2; i <= 2; i++ {
		px := float64(i) * (clothHW * 0.36)
		bs.cloth.AddBox(px-0.016, drapeBotY+0.01, hd+clothThick*0.8, px+0.016, mensaTopY, hd+clothThick*1.65)
	}
	// Gold embroidered hem trim along front & back cloth bottom edges.
	bs.trim.AddBox(-clothHW-0.004, drapeBotY-0.022, hd-0.002, clothHW+0.004, drapeBotY+0.008, hd+clothThick*1.5)
	bs.trim.AddBox(-clothHW-0.004, drapeBotY-0.022, -hd-clothThick*1.5, clothHW+0.004, drapeBotY+0.008, -hd+0.002)

	// Twin corner brass candelabra/braziers at rear corners of the mensa.
	for _, sx := range []float64{-1, 1} {
		bx := sx * (hw * 0.78)
		bz := -hd * 0.56
		bs.trim.AddFrustumY(bx, bz, mensaTopY, mensaTopY+0.04, 0.075, 0.042, 10, 0, true, true)
		bs.trim.AddFrustumY(bx, bz, mensaTopY+0.04, mensaTopY+0.15, 0.028, 0.022, 10, 0, false, false)
		bs.trim.AddFrustumY(bx, bz, mensaTopY+0.15, mensaTopY+0.23, 0.036, 0.105, 10, 0, false, true)
		if glow {
			// Glowing brazier ember bed + flame crown.
			bs.glow.AddFrustumY(bx, bz, mensaTopY+0.22, mensaTopY+0.27, 0.078, 0.035, 8, 0, true, false)
			bs.glow.AddFrustumY(bx, bz, mensaTopY+0.27, mensaTopY+0.33, 0.035, 0, 8, 0, false, false)
		} else {
			bs.stoneDark.AddFrustumY(bx, bz, mensaTopY+0.22, mensaTopY+0.245, 0.075, 0.055, 8, 0, true, true)
		}
	}

	if candles {
		for _, sx := range []float64{-1, 1} {
			maltAddCandleCluster(bs, sx*(hw*0.64), mensaTopY, hd*0.52, 1.0, rng, glow)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. runic: Ancient weathered monolith ritual/sacrificial altar
// -----------------------------------------------------------------------------

func maltBuildRunic(bs *maltBuilderSet, w, d, h float64, steps, candles, glow bool, rng *maltRNG) {
	hw, hd := w*0.5, d*0.5
	baseY := 0.0
	if steps {
		stepH := h * 0.095
		// Rugged weathered monolith steps with slight deterministic offset.
		j0 := rng.RangeF(-0.025, 0.025)
		j1 := rng.RangeF(-0.02, 0.02)
		bs.stoneDark.AddBeveledBox(-hw-0.32+j0, 0, -hd-0.30, hw+0.32+j0, stepH, hd+0.30, 0.022)
		bs.stone.AddBeveledBox(-hw-0.15+j1, stepH, -hd-0.14, hw+0.15+j1, stepH*2.0, hd+0.14, 0.020)
		baseY = stepH * 2.0
	}

	slabH := h * 0.24
	slabTopY := h
	slabBotY := slabTopY - slabH

	// Two chunky tapered carved stone monolith legs.
	legW := w * 0.24
	legD := d * 0.72
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw * 0.54)
		// Base block + tapered monolith pillar.
		bs.stoneDark.AddBeveledBox(lx-legW*0.56, baseY, -legD*0.54, lx+legW*0.56, baseY+0.08, legD*0.54, 0.015)
		bs.stone.AddBeveledBox(lx-legW*0.50, baseY+0.06, -legD*0.48, lx+legW*0.50, slabBotY+0.02, legD*0.48, 0.028)
		// Carved vertical dark rune recess on outer leg face.
		outX := lx + sx*(legW*0.50)
		bs.stoneDark.AddBox(outX-0.012, baseY+0.14, -legD*0.24, outX+0.012, slabBotY-0.08, legD*0.24)
		runeSlot := &bs.stoneDark
		if glow {
			runeSlot = &bs.glow
		}
		runeSlot.AddBox(outX-0.016, baseY+0.18, -0.028, outX+0.016, slabBotY-0.12, 0.028)
		runeSlot.AddBox(outX-0.016, (baseY+slabBotY)*0.5-0.022, -legD*0.18, outX+0.016, (baseY+slabBotY)*0.5+0.022, legD*0.18)
	}

	// Heavy weathered monolith sacrificial top slab.
	bs.stone.AddBeveledBox(-hw, slabBotY, -hd, hw, slabTopY, hd, 0.036)
	// Subtle carved stone lip / drainage rim around top perimeter.
	rimW := 0.065
	bs.stoneDark.AddBox(-hw+rimW, slabTopY-0.012, -hd+rimW, hw-rimW, slabTopY+0.006, hd-rimW)
	bs.stone.AddBeveledBox(-hw+rimW*1.6, slabTopY-0.005, -hd+rimW*1.6, hw-rimW*1.6, slabTopY+0.012, hd-rimW*1.6, 0.010)

	// Recessed glowing rune channels across the top surface and front/back sides.
	runeTarget := &bs.stoneDark
	if glow {
		runeTarget = &bs.glow
	}
	// Top perimeter rune channel bars.
	chY0, chY1 := slabTopY+0.002, slabTopY+0.016
	runeTarget.AddBox(-hw+rimW*1.15, chY0, hd-rimW*1.45, hw-rimW*1.15, chY1, hd-rimW*1.15)
	runeTarget.AddBox(-hw+rimW*1.15, chY0, -hd+rimW*1.15, hw-rimW*1.15, chY1, -hd+rimW*1.45)
	runeTarget.AddBox(-hw+rimW*1.15, chY0, -hd+rimW*1.15, -hw+rimW*1.45, chY1, hd-rimW*1.15)
	runeTarget.AddBox(hw-rimW*1.45, chY0, -hd+rimW*1.15, hw-rimW*1.15, chY1, hd-rimW*1.15)

	// Central ritual rune ring + cardinal rune strokes on top slab.
	sigilR := math.Min(hw, hd) * 0.44
	runeTarget.addTorusRingY(0, slabTopY+0.014, 0, sigilR, 0.014, 16, 6)
	runeTarget.AddBox(-sigilR*1.25, chY0, -0.016, sigilR*1.25, chY1+0.004, 0.016)
	runeTarget.AddBox(-0.016, chY0, -sigilR*1.25, 0.016, chY1+0.004, sigilR*1.25)

	// Front and back carved side rune glyphs along the monolith slab edge.
	midSlabY := (slabBotY + slabTopY) * 0.5
	for _, sz := range []float64{-1, 1} {
		fz := sz * hd
		for i := -3; i <= 3; i++ {
			gx := float64(i) * (w * 0.115)
			gh := slabH * rng.RangeF(0.26, 0.40)
			runeTarget.AddBox(gx-0.016, midSlabY-gh*0.5, fz-0.014, gx+0.016, midSlabY+gh*0.5, fz+0.014)
			if i%2 == 0 {
				runeTarget.AddBox(gx-0.042, midSlabY-0.012, fz-0.014, gx+0.042, midSlabY+0.012, fz+0.014)
			}
		}
	}

	// Small ritual cloth/trim offering mat tucked under the central sigil.
	bs.cloth.AddBox(-hw*0.26, slabBotY-0.02, -hd*0.28, hw*0.26, slabBotY+0.004, hd*0.28)
	bs.trim.AddBox(-hw*0.28, slabBotY-0.024, hd*0.25, hw*0.28, slabBotY+0.002, hd*0.29)

	if candles {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				maltAddCandleCluster(bs, sx*(hw*0.76), slabTopY+0.006, sz*(hd*0.66), 0.92, rng, glow)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// 3. enchant: RPG enchanting lectern/pedestal with hovering open arcane tome
// -----------------------------------------------------------------------------

func maltBuildEnchant(bs *maltBuilderSet, w, d, h float64, steps, candles, glow bool, rng *maltRNG) {
	rad := math.Min(w, d) * 0.56
	rot8 := math.Pi / 8.0
	baseY := 0.0
	if steps {
		stepH := h * 0.085
		bs.stoneDark.AddFrustumY(0, 0, 0, stepH, rad*1.28, rad*1.24, 8, rot8, true, true)
		bs.stone.AddFrustumY(0, 0, stepH, stepH*2.0, rad*1.04, rad*1.00, 8, rot8, true, true)
		bs.trim.addTorusRingY(0, stepH*2.0, 0, rad*0.98, 0.012, 16, 6)
		baseY = stepH * 2.0
	}

	pedTopY := h * 0.72
	pedH := pedTopY - baseY

	// Octagonal stepped obsidian/stone pedestal column.
	bs.stoneDark.AddFrustumY(0, 0, baseY, baseY+pedH*0.18, rad*0.76, rad*0.60, 8, rot8, true, true)
	bs.stoneDark.AddFrustumY(0, 0, baseY+pedH*0.18, baseY+pedH*0.76, rad*0.46, rad*0.42, 8, rot8, false, false)
	bs.stone.AddFrustumY(0, 0, baseY+pedH*0.76, pedTopY, rad*0.44, rad*0.72, 8, rot8, false, true)

	// Metallic trim collars & corner ribs on the octagonal shaft.
	bs.trim.AddFrustumY(0, 0, baseY+pedH*0.17, baseY+pedH*0.21, rad*0.62, rad*0.54, 8, rot8, false, true)
	bs.trim.AddFrustumY(0, 0, baseY+pedH*0.74, baseY+pedH*0.78, rad*0.50, rad*0.56, 8, rot8, false, true)
	bs.trim.AddFrustumY(0, 0, pedTopY-0.025, pedTopY+0.008, rad*0.73, rad*0.75, 8, rot8, false, true)

	// Draped arcane cloth banner hanging down the front facet of the pedestal.
	bannerW := rad * 0.42
	bs.cloth.AddBox(-bannerW*0.5, baseY+pedH*0.22, rad*0.44, bannerW*0.5, pedTopY-0.03, rad*0.48)
	bs.trim.AddBox(-bannerW*0.52, baseY+pedH*0.20, rad*0.435, bannerW*0.52, baseY+pedH*0.24, rad*0.49)

	// Angled lectern book rest tilted toward +Z.
	tilt := 0.34 // ~19.5 degrees
	restCenter := [3]float64{0, pedTopY + 0.045, 0}
	restW := rad * 1.05
	restD := rad * 0.74
	bs.stone.AddOrientedBox(restCenter, [3]float64{restW, 0.036, restD}, tilt, 0, 0)
	// Lower lip ledge to catch the book.
	lipPos := maltVecAdd(restCenter, maltRotEuler([3]float64{0, 0.025, restD*0.5 - 0.015}, tilt, 0, 0))
	bs.trim.AddOrientedBox(lipPos, [3]float64{restW * 1.02, 0.026, 0.024}, tilt, 0, 0)

	// Hovering open arcane tome floating above the lectern.
	tomeY := pedTopY + 0.165
	tomeCenter := [3]float64{0, tomeY, 0.02}
	coverW := restW * 0.44
	coverD := restD * 0.76
	// Spine.
	bs.cloth.AddOrientedBox(tomeCenter, [3]float64{0.04, 0.022, coverD}, tilt, 0, 0)
	// Left & right open covers + parchment page blocks.
	for _, sx := range []float64{-1, 1} {
		roll := -sx * 0.24
		cOff := maltRotEuler([3]float64{sx * (coverW*0.5 + 0.012), 0.028, 0}, tilt, 0, 0)
		bs.cloth.AddOrientedBox(maltVecAdd(tomeCenter, cOff), [3]float64{coverW, 0.016, coverD}, tilt, 0, roll)
		pOff := maltRotEuler([3]float64{sx * (coverW*0.48 + 0.012), 0.046, 0}, tilt, 0, 0)
		bs.parchment.AddOrientedBox(maltVecAdd(tomeCenter, pOff), [3]float64{coverW * 0.92, 0.024, coverD * 0.92}, tilt, 0, roll)
		// Brass corner clasps on outer edges.
		clOff := maltRotEuler([3]float64{sx * (coverW*0.92 + 0.012), 0.045, coverD * 0.38}, tilt, 0, 0)
		bs.trim.AddOrientedBox(maltVecAdd(tomeCenter, clOff), [3]float64{0.036, 0.024, 0.036}, tilt, 0, roll)
	}

	// Hovering arcane crystal focus + orbiting rune ring above the open tome.
	focusY := h - 0.07
	focusTarget := &bs.trim
	if glow {
		focusTarget = &bs.glow
	}
	focusTarget.AddCrystal(0, focusY, 0, 0.052, 0.14, 6)
	focusTarget.addTorusRingY(0, focusY, 0, 0.14, 0.010, 16, 6)

	if candles {
		for _, sx := range []float64{-1, 1} {
			cx := sx * (rad * 0.86)
			cz := -rad * 0.34
			// Small stone sconce pedestal arm.
			bs.trim.AddBox(sx*(rad*0.55), pedTopY-0.06, cz-0.02, cx, pedTopY-0.03, cz+0.02)
			maltAddCandleCluster(bs, cx, pedTopY-0.03, cz, 0.78, rng, glow)
		}
	}
}

// -----------------------------------------------------------------------------
// 4. shrine: East-Asian / fantasy wayside stone shrine (hokora)
// -----------------------------------------------------------------------------

func maltBuildShrine(bs *maltBuilderSet, w, d, h float64, steps, candles, glow bool, rng *maltRNG) {
	hw, hd := w*0.5, d*0.5
	baseY := 0.0
	if steps {
		baseY = maltAddRectSteps(bs, w*0.86, d*0.92, h*0.09, false)
	}

	// Carved stone shrine pedestal plinth.
	plinthH := (h - baseY) * 0.24
	plinthTopY := baseY + plinthH
	shrineHW := hw * 0.56
	shrineHD := hd * 0.54
	bs.stoneDark.AddBeveledBox(-shrineHW*1.12, baseY, -shrineHD*1.12, shrineHW*1.12, baseY+plinthH*0.45, shrineHD*1.12, 0.016)
	bs.stone.AddBeveledBox(-shrineHW*1.04, baseY+plinthH*0.42, -shrineHD*1.04, shrineHW*1.04, plinthTopY, shrineHD*1.04, 0.018)

	// Main hokora chamber with recessed front niche.
	chamberH := (h - plinthTopY) * 0.52
	chamberTopY := plinthTopY + chamberH
	wallT := shrineHW * 0.24
	// Back wall, left wall, right wall, floor, ceiling lintel.
	bs.stone.AddBox(-shrineHW, plinthTopY, -shrineHD, shrineHW, chamberTopY, -shrineHD+wallT)
	bs.stone.AddBox(-shrineHW, plinthTopY, -shrineHD+wallT, -shrineHW+wallT, chamberTopY, shrineHD)
	bs.stone.AddBox(shrineHW-wallT, plinthTopY, -shrineHD+wallT, shrineHW, chamberTopY, shrineHD)
	// Dark interior niche backing & floor.
	bs.stoneDark.AddBox(-shrineHW+wallT, plinthTopY, -shrineHD+wallT, shrineHW-wallT, plinthTopY+0.025, shrineHD-0.02)
	bs.stoneDark.AddBox(-shrineHW+wallT, plinthTopY+0.025, -shrineHD+wallT, shrineHW-wallT, chamberTopY-0.04, -shrineHD+wallT+0.02)
	// Front eaves lintel beam & red sacred cloth banner (shimenawa/curtain accent).
	bs.stone.AddBox(-shrineHW*1.06, chamberTopY-0.055, shrineHD-0.04, shrineHW*1.06, chamberTopY, shrineHD+0.04)
	bs.cloth.AddBox(-shrineHW+wallT, chamberTopY-0.11, shrineHD-0.01, shrineHW-wallT, chamberTopY-0.05, shrineHD+0.018)
	bs.trim.AddBox(-shrineHW+wallT, chamberTopY-0.118, shrineHD-0.01, shrineHW-wallT, chamberTopY-0.105, shrineHD+0.022)

	// Sacred talisman/guardian orb inside the recessed niche.
	nicheZ := -shrineHD * 0.12
	bs.trim.AddFrustumY(0, nicheZ, plinthTopY+0.025, plinthTopY+0.075, 0.068, 0.048, 8, 0, true, true)
	if glow {
		bs.glow.AddCrystal(0, plinthTopY+0.155, nicheZ, 0.048, 0.14, 8)
	} else {
		bs.stone.AddCrystal(0, plinthTopY+0.155, nicheZ, 0.048, 0.14, 8)
	}

	// Miniature gabled stone roof with overhanging eaves and ridge beam.
	roofBaseY := chamberTopY
	roofPeakY := h
	roofHW := shrineHW * 1.48
	roofHD := shrineHD * 1.38
	roofThick := 0.048
	slopeAngle := math.Atan2(roofPeakY-roofBaseY, roofHW)
	slopeLen := math.Hypot(roofHW, roofPeakY-roofBaseY) * 1.04

	// Left and right sloped roof planes.
	for _, sx := range []float64{-1, 1} {
		midX := sx * (roofHW * 0.48)
		midY := (roofBaseY+roofPeakY)*0.5 + 0.01
		bs.stone.AddOrientedBox([3]float64{midX, midY, 0}, [3]float64{slopeLen, roofThick, roofHD * 2.0}, 0, 0, -sx*slopeAngle)
	}
	// Triangular gable end infill panels (front & back).
	for _, sz := range []float64{-1, 1} {
		gz := sz * (shrineHD * 1.02)
		if sz > 0 {
			bs.stoneDark.AddTri([3]float64{-shrineHW, roofBaseY, gz}, [3]float64{shrineHW, roofBaseY, gz}, [3]float64{0, roofPeakY - 0.02, gz}, 1.0)
		} else {
			bs.stoneDark.AddTri([3]float64{shrineHW, roofBaseY, gz}, [3]float64{-shrineHW, roofBaseY, gz}, [3]float64{0, roofPeakY - 0.02, gz}, 1.0)
		}
	}
	// Heavy ridge beam (mune) with brass end ornaments.
	bs.stoneDark.AddBeveledBox(-0.048, roofPeakY-0.028, -roofHD*1.06, 0.048, roofPeakY+0.032, roofHD*1.06, 0.012)
	for _, sz := range []float64{-1, 1} {
		bs.trim.AddBox(-0.056, roofPeakY-0.032, sz*(roofHD*1.04)-0.022, 0.056, roofPeakY+0.044, sz*(roofHD*1.04)+0.022)
	}

	// Offering box (saisen-bako) on the front apron.
	boxW := shrineHW * 1.18
	boxH := plinthH * 0.85
	boxZ0 := shrineHD*1.04 + 0.02
	boxZ1 := boxZ0 + d*0.24
	bs.cloth.AddBox(-boxW*0.5, baseY, boxZ0, boxW*0.5, baseY+boxH, boxZ1)
	bs.trim.AddBox(-boxW*0.52, baseY+boxH-0.018, boxZ0-0.008, boxW*0.52, baseY+boxH+0.008, boxZ1+0.008)
	// Slatted coin grate bars across the top of the offering box.
	for i := -2; i <= 2; i++ {
		sx := float64(i) * (boxW * 0.16)
		bs.stoneDark.AddBox(sx-0.012, baseY+boxH+0.004, boxZ0+0.015, sx+0.012, baseY+boxH+0.020, boxZ1-0.015)
	}

	if candles {
		for _, sx := range []float64{-1, 1} {
			maltAddCandleCluster(bs, sx*(shrineHW*1.26), baseY, boxZ0+0.04, 0.85, rng, glow)
		}
	}
}

// -----------------------------------------------------------------------------
// 5. gothic: Ornate pointed-arch cathedral high altar with stepped reredos
// -----------------------------------------------------------------------------

func maltBuildGothic(bs *maltBuilderSet, w, d, h float64, steps, candles, glow bool, rng *maltRNG) {
	hw, hd := w*0.5, d*0.5
	baseY := 0.0
	if steps {
		baseY = maltAddRectSteps(bs, w, d, h*0.085, true)
	}

	mensaTopY := h * 0.64
	mensaH := h * 0.085
	mensaBotY := mensaTopY - mensaH
	bodyH := mensaBotY - baseY

	// Main altar chest behind the front arcade.
	chestHW := hw * 0.90
	chestHD := hd * 0.82
	bs.stoneDark.AddBox(-chestHW, baseY, -chestHD, chestHW, mensaBotY, chestHD-0.06)
	// Top and bottom chest plinth/cornice moldings with brass trim.
	bs.stone.AddBeveledBox(-chestHW*1.04, baseY, -chestHD*1.04, chestHW*1.04, baseY+0.06, chestHD*1.04, 0.012)
	bs.trim.AddBox(-chestHW*1.02, baseY+0.056, chestHD*1.02, chestHW*1.02, baseY+0.072, chestHD*1.05)
	bs.trim.AddBox(-chestHW*1.02, mensaBotY-0.024, chestHD*1.02, chestHW*1.02, mensaBotY-0.008, chestHD*1.05)

	// Three pointed-arch bays with buttress colonnettes & trefoil recessed tracery along +Z.
	bays := 3
	bayW := (chestHW * 1.92) / float64(bays)
	frontZ := chestHD
	for i := 0; i <= bays; i++ {
		px := -chestHW*0.96 + float64(i)*bayW
		bs.stone.AddBox(px-0.042, baseY+0.05, frontZ-0.06, px+0.042, mensaBotY, frontZ+0.025)
		bs.trim.AddBox(px-0.022, baseY+0.07, frontZ+0.022, px+0.022, mensaBotY-0.02, frontZ+0.032)
	}
	for i := range bays {
		cx := -chestHW*0.96 + (float64(i)+0.5)*bayW
		archSpringY := baseY + bodyH*0.58
		archApexY := mensaBotY - 0.04
		halfSpan := bayW*0.5 - 0.042
		// Pointed lancet arch voussoirs (left & right angled ribs meeting at apex).
		ribLen := math.Hypot(halfSpan, archApexY-archSpringY)
		ribAng := math.Atan2(archApexY-archSpringY, halfSpan)
		bs.stone.AddOrientedBox([3]float64{cx - halfSpan*0.5, (archSpringY + archApexY) * 0.5, frontZ - 0.015}, [3]float64{ribLen, 0.038, 0.065}, 0, 0, ribAng)
		bs.stone.AddOrientedBox([3]float64{cx + halfSpan*0.5, (archSpringY + archApexY) * 0.5, frontZ - 0.015}, [3]float64{ribLen, 0.038, 0.065}, 0, 0, -ribAng)
		// Trefoil brass tracery cusps inside each arch bay.
		cuspY := archSpringY + (archApexY-archSpringY)*0.22
		bs.trim.addTorusRingY(cx, cuspY, frontZ-0.03, halfSpan*0.30, 0.009, 10, 5)
		bs.trim.AddBox(cx-0.014, baseY+0.08, frontZ-0.045, cx+0.014, cuspY, frontZ-0.025)
	}

	// Overhanging beveled mensa slab + central crimson frontal runner with gold trim.
	bs.stone.AddBeveledBox(-hw, mensaBotY, -hd, hw, mensaTopY, hd, 0.022)
	clothHW := hw * 0.28
	bs.cloth.AddBox(-clothHW, mensaTopY-0.002, -hd*0.42, clothHW, mensaTopY+0.012, hd+0.014)
	bs.cloth.AddBox(-clothHW, mensaTopY-bodyH*0.48, hd, clothHW, mensaTopY+0.012, hd+0.016)
	bs.trim.AddBox(-clothHW-0.004, mensaTopY-bodyH*0.48-0.018, hd-0.002, clothHW+0.004, mensaTopY-bodyH*0.48+0.008, hd+0.020)

	// Stepped reredos backscreen rising along the rear (-Z) edge of the mensa.
	rerZ0 := -hd
	rerZ1 := -hd * 0.56
	gradineH := 0.075
	bs.stone.AddBeveledBox(-hw*0.94, mensaTopY, rerZ0, hw*0.94, mensaTopY+gradineH, rerZ1+0.06, 0.012)

	// Side wings + taller central tabernacle/spire section.
	wingTopY := mensaTopY + (h-mensaTopY)*0.62
	centerTopY := h - 0.09
	bs.stone.AddBox(-hw*0.86, mensaTopY+gradineH, rerZ0, hw*0.86, wingTopY, rerZ1)
	bs.stone.AddBox(-hw*0.32, mensaTopY+gradineH, rerZ0-0.01, hw*0.32, centerTopY, rerZ1+0.03)

	// Central pointed gothic gable + pinnacle finial.
	gableW := hw * 0.34
	gableH := 0.11
	gableLen := math.Hypot(gableW, gableH)
	gableAng := math.Atan2(gableH, gableW)
	bs.stone.AddOrientedBox([3]float64{-gableW * 0.5, centerTopY + gableH*0.42, (rerZ0 + rerZ1) * 0.5}, [3]float64{gableLen, 0.036, rerZ1 - rerZ0 + 0.04}, 0, 0, gableAng)
	bs.stone.AddOrientedBox([3]float64{gableW * 0.5, centerTopY + gableH*0.42, (rerZ0 + rerZ1) * 0.5}, [3]float64{gableLen, 0.036, rerZ1 - rerZ0 + 0.04}, 0, 0, -gableAng)
	bs.trim.AddFrustumY(0, (rerZ0+rerZ1)*0.5, centerTopY+gableH*0.72, h+0.06, 0.026, 0.004, 6, 0, true, false)

	// Flanking gothic pinnacles with gold spires.
	for _, sx := range []float64{-1, 1} {
		for _, frac := range []float64{0.34, 0.84} {
			px := sx * (hw * frac)
			pTop := wingTopY
			if frac < 0.5 {
				pTop = centerTopY - 0.02
			}
			bs.stone.AddBox(px-0.042, mensaTopY+gradineH, rerZ0, px+0.042, pTop+0.06, rerZ1+0.02)
			bs.trim.AddFrustumY(px, (rerZ0+rerZ1)*0.5, pTop+0.06, pTop+0.19, 0.036, 0.004, 4, math.Pi/4, true, false)
		}
	}

	// Central reliquary niche in the reredos (glowing stained-glass / arcane cross when glow=true).
	bs.stoneDark.AddBox(-hw*0.20, mensaTopY+gradineH+0.04, rerZ1, hw*0.20, centerTopY-0.05, rerZ1+0.04)
	relicTarget := &bs.trim
	if glow {
		relicTarget = &bs.glow
	}
	relicMidY := (mensaTopY + gradineH + 0.04 + centerTopY - 0.05) * 0.5
	relicTarget.AddBox(-0.022, mensaTopY+gradineH+0.07, rerZ1+0.028, 0.022, centerTopY-0.08, rerZ1+0.050)
	relicTarget.AddBox(-hw*0.12, relicMidY-0.018, rerZ1+0.028, hw*0.12, relicMidY+0.024, rerZ1+0.050)

	if candles {
		for _, sx := range []float64{-1, 1} {
			maltAddCandleCluster(bs, sx*(hw*0.58), mensaTopY+gradineH, rerZ1+0.01, 0.90, rng, glow)
		}
	}
}

// BuildMeshAltar generates a deterministic procedural RPG altar or shrine aligned
// flush to Y = 0 with clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildMeshAltar(opts MeshAltarOptions) (*scenemodel.Built, MeshAltarReport, error) {
	norm, err := maltResolveOptions(opts)
	if err != nil {
		return nil, MeshAltarReport{}, err
	}

	rng := maltNewRNG(norm.seed)
	var bs maltBuilderSet

	baseW := DefaultMeshAltarWidth
	baseD := DefaultMeshAltarDepth
	baseH := DefaultMeshAltarHeight

	switch norm.style {
	case MeshAltarTemple:
		maltBuildTemple(&bs, baseW, baseD, baseH, norm.steps, norm.candles, norm.glow, rng)
	case MeshAltarRunic:
		maltBuildRunic(&bs, baseW, baseD, baseH, norm.steps, norm.candles, norm.glow, rng)
	case MeshAltarEnchant:
		maltBuildEnchant(&bs, baseW, baseD, baseH, norm.steps, norm.candles, norm.glow, rng)
	case MeshAltarShrine:
		maltBuildShrine(&bs, baseW, baseD, baseH, norm.steps, norm.candles, norm.glow, rng)
	case MeshAltarGothic:
		maltBuildGothic(&bs, baseW, baseD, baseH, norm.steps, norm.candles, norm.glow, rng)
	}

	sx := norm.width / baseW
	sy := norm.height / baseH
	sz := norm.depth / baseD

	minY, _ := maltSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	stoneDarkCol := math3d.Vec4{
		X: norm.stoneColor.X * 0.56,
		Y: norm.stoneColor.Y * 0.56,
		Z: norm.stoneColor.Z * 0.56,
		W: 1.0,
	}

	clamp01 := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}

	glowEmissive := math3d.Vec3{}
	if norm.glow {
		glowEmissive = math3d.Vec3{
			X: clamp01(norm.accentColor.X*0.92 + 0.08),
			Y: clamp01(norm.accentColor.Y*0.92 + 0.08),
			Z: clamp01(norm.accentColor.Z*0.92 + 0.08),
		}
	}

	type maltSlot struct {
		name      string
		builder   *maltMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []maltSlot{
		{
			name:      "altar_stone",
			builder:   &bs.stone,
			color:     norm.stoneColor,
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "altar_stone_dark",
			builder:   &bs.stoneDark,
			color:     stoneDarkCol,
			roughness: 0.90,
			metallic:  0.03,
		},
		{
			name:      "altar_cloth",
			builder:   &bs.cloth,
			color:     norm.clothColor,
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "altar_trim",
			builder:   &bs.trim,
			color:     norm.accentColor,
			roughness: 0.28,
			metallic:  0.85,
		},
		{
			name:      "altar_wax",
			builder:   &bs.wax,
			color:     math3d.Vec4{X: 0.80, Y: 0.72, Z: 0.56, W: 1.0},
			roughness: 0.55,
			metallic:  0.00,
		},
		{
			name:      "altar_parchment",
			builder:   &bs.parchment,
			color:     math3d.Vec4{X: 0.78, Y: 0.68, Z: 0.48, W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:      "altar_glow",
			builder:   &bs.glow,
			color:     norm.accentColor,
			roughness: 0.22,
			metallic:  0.05,
			emissive:  glowEmissive,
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
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.WithArea(sl.builder.pos, sl.builder.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		maltComputeTangents(&mesh)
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
		return nil, MeshAltarReport{}, fmt.Errorf("author: altar style %q produced no geometry", norm.style)
	}

	nodeName := "altar_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshAltarReport{}, err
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

	report := MeshAltarReport{
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Steps:       norm.steps,
		Candles:     norm.candles,
		Glow:        norm.glow,
		StoneColor:  norm.stoneHex,
		ClothColor:  norm.clothHex,
		AccentColor: norm.accentHex,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Materials:   usedMats,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// WriteMeshAltarGLB builds a procedural altar and writes it as a binary glTF (.glb) file.
func WriteMeshAltarGLB(outPath string, opts MeshAltarOptions) (MeshAltarReport, int, error) {
	built, report, err := BuildMeshAltar(opts)
	if err != nil {
		return MeshAltarReport{}, 0, err
	}
	glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAltarReport{}, 0, fmt.Errorf("author: export altar GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAltarReport{}, 0, err
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return MeshAltarReport{}, 0, err
	}
	report.Meshes = glbRep.Meshes
	return report, len(glbBytes), nil
}
