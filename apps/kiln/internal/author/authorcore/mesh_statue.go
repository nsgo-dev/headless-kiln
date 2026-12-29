package authorcore

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// StatueStyle identifies one of the 5 procedural RPG monument statue presets
// supported by BuildMeshStatue and WriteMeshStatueGLB.
type StatueStyle string

const (
	StatueStyleKnight     StatueStyle = "knight"
	StatueStyleMonolith   StatueStyle = "monolith"
	StatueStyleBust       StatueStyle = "bust"
	StatueStyleIdol       StatueStyle = "idol"
	StatueStyleSwordstone StatueStyle = "swordstone"

	// DefaultStatueStyle is the default monument style when Style is empty.
	DefaultStatueStyle StatueStyle = StatueStyleKnight
	// DefaultStatueHeight is the default total monument height in metres.
	DefaultStatueHeight = 2.4
	// MinStatueHeight is the minimum allowed monument height in metres.
	MinStatueHeight = 0.2
	// MaxStatueHeight is the maximum allowed monument height in metres.
	MaxStatueHeight = 50.0
	// DefaultStatueWear is the default weathered stone chipping intensity in [0, 1].
	DefaultStatueWear = 0.15
	// DefaultStatueColor is the default sRGB hex colour for the statue body.
	DefaultStatueColor = "#8a8d8f"
	// DefaultStatuePlinthColor is the default sRGB hex colour for the plinth/dais.
	DefaultStatuePlinthColor = "#5a5d60"
	// DefaultStatueAccentColor is the default sRGB hex colour for metallic trim and rune inlays.
	DefaultStatueAccentColor = "#c8a24a"
	// DefaultStatueSeed is the default deterministic weathering seed.
	DefaultStatueSeed int64 = 1
)

// StatueStyles returns all 5 supported monument statue styles in canonical order.
func StatueStyles() []StatueStyle {
	return []StatueStyle{
		StatueStyleKnight,
		StatueStyleMonolith,
		StatueStyleBust,
		StatueStyleIdol,
		StatueStyleSwordstone,
	}
}

// StatueStyleNames returns the canonical string names of all supported statue styles.
func StatueStyleNames() []string {
	styles := StatueStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// ParseStatueStyle validates and normalizes a monument statue style name.
func ParseStatueStyle(raw string) (StatueStyle, error) {
	norm := StatueStyle(strings.ToLower(strings.TrimSpace(raw)))
	if norm == "" {
		return DefaultStatueStyle, nil
	}
	switch norm {
	case StatueStyleKnight, StatueStyleMonolith, StatueStyleBust, StatueStyleIdol, StatueStyleSwordstone:
		return norm, nil
	default:
		return "", fmt.Errorf("gen mesh statue: unsupported style %q (want one of: %s)", raw, strings.Join(StatueStyleNames(), ", "))
	}
}

// MeshStatueOptions configures procedural RPG monument statue generation.
type MeshStatueOptions struct {
	Style       StatueStyle `json:"style,omitempty"`
	Height      float64     `json:"height,omitempty"`
	Plinth      bool        `json:"plinth"`
	Glow        bool        `json:"glow"`
	Wear        float64     `json:"wear"`
	StatueColor string      `json:"statueColor,omitempty"`
	PlinthColor string      `json:"plinthColor,omitempty"`
	AccentColor string      `json:"accentColor,omitempty"`
	Seed        int64       `json:"seed"`
}

// DefaultMeshStatueOptions returns the default procedural monument statue settings.
func DefaultMeshStatueOptions() MeshStatueOptions {
	return MeshStatueOptions{
		Style:       DefaultStatueStyle,
		Height:      DefaultStatueHeight,
		Plinth:      true,
		Glow:        false,
		Wear:        DefaultStatueWear,
		StatueColor: DefaultStatueColor,
		PlinthColor: DefaultStatuePlinthColor,
		AccentColor: DefaultStatueAccentColor,
		Seed:        DefaultStatueSeed,
	}
}

// MeshStatueReport summarizes a generated monument statue asset.
type MeshStatueReport struct {
	Style       StatueStyle    `json:"style"`
	Height      float64        `json:"height"`
	Plinth      bool           `json:"plinth"`
	Glow        bool           `json:"glow"`
	Wear        float64        `json:"wear"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file,omitempty"`
	Bytes       int            `json:"bytes,omitempty"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type msttResolvedOpts struct {
	style       StatueStyle
	height      float64
	plinth      bool
	glow        bool
	wear        float64
	statueColor [3]float32
	plinthColor [3]float32
	accentColor [3]float32
	seed        int64
}

func msttSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func msttParseHexColor(name, raw string) ([3]float32, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(msttSRGBToLinear(r)),
		float32(msttSRGBToLinear(g)),
		float32(msttSRGBToLinear(b)),
	}, nil
}

func msttResolveOptions(opts MeshStatueOptions) (msttResolvedOpts, error) {
	style, err := ParseStatueStyle(string(opts.Style))
	if err != nil {
		return msttResolvedOpts{}, err
	}

	h := opts.Height
	if h == 0 {
		h = DefaultStatueHeight
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < MinStatueHeight || h > MaxStatueHeight {
		return msttResolvedOpts{}, fmt.Errorf("gen mesh statue: height must be in [%.1f, %.1f], got %v", MinStatueHeight, MaxStatueHeight, opts.Height)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
		return msttResolvedOpts{}, fmt.Errorf("gen mesh statue: wear must be in [0, 1], got %v", opts.Wear)
	}

	statueHex := strings.TrimSpace(opts.StatueColor)
	if statueHex == "" {
		statueHex = DefaultStatueColor
	}
	statueCol, err := msttParseHexColor("statue-color", statueHex)
	if err != nil {
		return msttResolvedOpts{}, err
	}

	plinthHex := strings.TrimSpace(opts.PlinthColor)
	if plinthHex == "" {
		plinthHex = DefaultStatuePlinthColor
	}
	plinthCol, err := msttParseHexColor("plinth-color", plinthHex)
	if err != nil {
		return msttResolvedOpts{}, err
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = DefaultStatueAccentColor
	}
	accentCol, err := msttParseHexColor("accent-color", accentHex)
	if err != nil {
		return msttResolvedOpts{}, err
	}

	return msttResolvedOpts{
		style:       style,
		height:      h,
		plinth:      opts.Plinth,
		glow:        opts.Glow,
		wear:        wear,
		statueColor: statueCol,
		plinthColor: plinthCol,
		accentColor: accentCol,
		seed:        opts.Seed,
	}, nil
}

// msttMeshBuilder accumulates faceted indexed triangle geometry for one material slot.
type msttMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type msttBuilderSet struct {
	statue msttMeshBuilder
	plinth msttMeshBuilder
	accent msttMeshBuilder
	glow   msttMeshBuilder
}

func (bs *msttBuilderSet) AllBuilders() []*msttMeshBuilder {
	return []*msttMeshBuilder{&bs.statue, &bs.plinth, &bs.accent, &bs.glow}
}

func msttVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func msttVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func msttVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func msttVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msttVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func msttVecNorm(a [3]float64) [3]float64 {
	l := msttVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func msttToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func msttRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func msttBoxUV(p, n [3]float64, uvScale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[2] * uvScale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * uvScale), Y: float32(p[1] * uvScale)}
	}
	return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[1] * uvScale)}
}

// addTri appends a single counter-clockwise outward triangle with face normal and triplanar UV.
func (b *msttMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	e1 := msttVecSub(c, a)
	e2 := msttVecSub(d, a)
	n := msttVecCross(e1, e2)
	if msttVecLen(n) < 1e-12 {
		return
	}
	n = msttVecNorm(n)
	nv := msttToVec3(n)
	base := uint32(len(b.pos))
	b.pos = append(b.pos, msttToVec3(a), msttToVec3(c), msttToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv, msttBoxUV(a, n, uvScale), msttBoxUV(c, n, uvScale), msttBoxUV(d, n, uvScale))
	b.idx = append(b.idx, base, base+1, base+2)
}

// addQuad appends a CCW outward quad split into two triangles.
func (b *msttMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	b.AddTri(p0, p1, p2, uvScale)
	b.AddTri(p0, p2, p3, uvScale)
}

func (b *msttMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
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

func (b *msttMeshBuilder) AddRotatedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	var w [8][3]float64
	for i, p := range local {
		w[i] = msttVecAdd(center, msttRotEuler(p, rx, ry, rz))
	}
	b.AddQuad(w[4], w[5], w[6], w[7], 1.0) // +Z
	b.AddQuad(w[1], w[0], w[3], w[2], 1.0) // -Z
	b.AddQuad(w[5], w[1], w[2], w[6], 1.0) // +X
	b.AddQuad(w[0], w[4], w[7], w[3], 1.0) // -X
	b.AddQuad(w[7], w[6], w[2], w[3], 1.0) // +Y
	b.AddQuad(w[0], w[1], w[5], w[4], 1.0) // -Y
}

func (b *msttMeshBuilder) AddFrustumBox(x0, y0, z0, x1, y1, z1, topScaleX, topScaleZ float64) {
	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hz := 0.5 * math.Abs(z1-z0)
	tx := hx * topScaleX
	tz := hz * topScaleZ

	p000 := [3]float64{cx - hx, y0, cz - hz}
	p100 := [3]float64{cx + hx, y0, cz - hz}
	p101 := [3]float64{cx + hx, y0, cz + hz}
	p001 := [3]float64{cx - hx, y0, cz + hz}

	p010 := [3]float64{cx - tx, y1, cz - tz}
	p110 := [3]float64{cx + tx, y1, cz - tz}
	p111 := [3]float64{cx + tx, y1, cz + tz}
	p011 := [3]float64{cx - tx, y1, cz + tz}

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

// addPolyPrism builds an N-sided vertical frustum prism centered at (cx, cz) from y0 to y1.
func (b *msttMeshBuilder) AddPolyPrism(cx, y0, cz, rBotX, rBotZ, rTopX, rTopZ, height float64, segs int, angleOffset float64, capBot, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	bot := make([][3]float64, segs)
	top := make([][3]float64, segs)
	for i := range segs {
		ang := angleOffset + float64(i)*2.0*math.Pi/float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = [3]float64{cx + ca*rBotX, y0, cz + sa*rBotZ}
		top[i] = [3]float64{cx + ca*rTopX, y1, cz + sa*rTopZ}
	}
	botCenter := [3]float64{cx, y0, cz}
	topCenter := [3]float64{cx, y1, cz}
	for i := range segs {
		j := (i + 1) % segs
		// Outward winding: looking from outside, bot[j] -> bot[i] -> top[i] -> top[j].
		b.AddQuad(bot[j], bot[i], top[i], top[j], 1.0)
		if capBot {
			b.AddTri(botCenter, bot[i], bot[j], 1.0)
		}
		if capTop {
			b.AddTri(topCenter, top[j], top[i], 1.0)
		}
	}
}

// addBeveledPrism builds an N-sided vertical prism with angled top/bottom chamfers.
func (b *msttMeshBuilder) addBeveledPrism(cx, y0, cz, rX, rZ, height, bevel float64, segs int, angleOffset float64) {
	if height <= 2*bevel {
		b.AddPolyPrism(cx, y0, cz, rX, rZ, rX, rZ, height, segs, angleOffset, true, true)
		return
	}
	b.AddPolyPrism(cx, y0, cz, rX-bevel, rZ-bevel, rX, rZ, bevel, segs, angleOffset, true, false)
	b.AddPolyPrism(cx, y0+bevel, cz, rX, rZ, rX, rZ, height-2*bevel, segs, angleOffset, false, false)
	b.AddPolyPrism(cx, y0+height-bevel, cz, rX, rZ, rX-bevel, rZ-bevel, bevel, segs, angleOffset, false, true)
}

// addTubeBetween connects p0 to p1 with a faceted polygonal tube.
func (b *msttMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int, capped bool) {
	axis := msttVecSub(p1, p0)
	length := msttVecLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := msttVecScale(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	u := msttVecNorm(msttVecCross(up, dir))
	v := msttVecNorm(msttVecCross(dir, u))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msttVecAdd(msttVecScale(u, ca), msttVecScale(v, sa))
		ring0[i] = msttVecAdd(p0, msttVecScale(radial, r0))
		ring1[i] = msttVecAdd(p1, msttVecScale(radial, r1))
	}
	for i := range segs {
		j := (i + 1) % segs
		b.AddQuad(ring0[j], ring1[j], ring1[i], ring0[i], 1.0)
		if capped {
			b.AddTri(p0, ring0[j], ring0[i], 1.0)
			b.AddTri(p1, ring1[i], ring1[j], 1.0)
		}
	}
}

// addFacetedEllipsoid builds a low-poly faceted ellipsoid centered at center.
func (b *msttMeshBuilder) addFacetedEllipsoid(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 3 {
		return
	}
	ringPt := func(st, sl int) [3]float64 {
		phi := math.Pi * float64(st) / float64(stacks)
		theta := 2.0 * math.Pi * float64(sl%slices) / float64(slices)
		sp := math.Sin(phi)
		return [3]float64{
			center[0] + rx*sp*math.Cos(theta),
			center[1] + ry*math.Cos(phi),
			center[2] + rz*sp*math.Sin(theta),
		}
	}
	topPole := [3]float64{center[0], center[1] + ry, center[2]}
	botPole := [3]float64{center[0], center[1] - ry, center[2]}

	for sl := range slices {
		b.AddTri(topPole, ringPt(1, sl+1), ringPt(1, sl), 1.0)
	}
	for st := 1; st < stacks-1; st++ {
		for sl := range slices {
			p00 := ringPt(st, sl)
			p01 := ringPt(st, sl+1)
			p11 := ringPt(st+1, sl+1)
			p10 := ringPt(st+1, sl)
			b.AddQuad(p01, p11, p10, p00, 1.0)
		}
	}
	for sl := range slices {
		b.AddTri(botPole, ringPt(stacks-1, sl), ringPt(stacks-1, sl+1), 1.0)
	}
}

// addBlade builds a diamond-section greatsword blade from baseCenter upward along +Y
// (rotated by rx, ry, rz around baseCenter).
func (b *msttMeshBuilder) addBlade(baseCenter [3]float64, length, halfWBase, halfWTip, halfThick, tipLen, rx, ry, rz float64) {
	bodyLen := max(0.05, length-tipLen)
	pt := func(x, y, z float64) [3]float64 {
		return msttVecAdd(baseCenter, msttRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	// Cross-section at base: +X edge, +Z ridge, -X edge, -Z ridge
	b0 := pt(halfWBase, 0, 0)
	b1 := pt(0, 0, halfThick)
	b2 := pt(-halfWBase, 0, 0)
	b3 := pt(0, 0, -halfThick)

	m0 := pt(halfWTip, bodyLen, 0)
	m1 := pt(0, bodyLen, halfThick*0.72)
	m2 := pt(-halfWTip, bodyLen, 0)
	m3 := pt(0, bodyLen, -halfThick*0.72)

	tip := pt(0, length, 0)

	// Shaft facets (outward CCW)
	b.AddQuad(b0, m0, m1, b1, 1.0)
	b.AddQuad(b1, m1, m2, b2, 1.0)
	b.AddQuad(b2, m2, m3, b3, 1.0)
	b.AddQuad(b3, m3, m0, b0, 1.0)

	// Pointed tip facets
	b.AddTri(m0, tip, m1, 1.0)
	b.AddTri(m1, tip, m2, 1.0)
	b.AddTri(m2, tip, m3, 1.0)
	b.AddTri(m3, tip, m0, 1.0)

	// Base cap
	b.AddTri(b0, b1, b2, 1.0)
	b.AddTri(b0, b2, b3, 1.0)
}

// -----------------------------------------------------------------------------
// Deterministic spatial weathering & grounding
// -----------------------------------------------------------------------------

func msttHash3(ix, iy, iz int64, seed uint64) uint64 {
	h := seed ^ 0x5354415455453031
	h ^= uint64(ix) * 0x9e3779b97f4a7c15
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h ^= uint64(iy) * 0x94d049bb133111eb
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= uint64(iz) * 0x2545f4914f6cdd1d
	h ^= h >> 31
	return h
}

func msttHashUnit(ix, iy, iz int64, seed uint64) float64 {
	// Signed value in [-1, 1]
	u := float64(msttHash3(ix, iy, iz, seed)>>11) / float64(uint64(1)<<53)
	return u*2.0 - 1.0
}

// msttApplyWeathering displaces vertices deterministically by quantized position so
// shared corners stay watertight, keeps the bottom contact plane flat, and recomputes
// outward unit face normals.
func (b *msttMeshBuilder) applyWeathering(wear float64, seed int64, minY float64) {
	if wear <= 0 || len(b.pos) == 0 {
		return
	}
	const maxAmp = 0.018 // metres in canonical ~2.4m space; safely below feature thickness
	amp := wear * maxAmp
	s := uint64(seed)

	for i := range b.pos {
		p := b.pos[i]
		// Keep bottom ground contact plane flat so the monument seats flush on Y=0.
		if float64(p.Y) <= minY+1e-3 {
			continue
		}
		// Quantize at 1mm resolution so coincident vertices across adjacent faces get identical offsets.
		qx := int64(math.Round(float64(p.X) * 1000.0))
		qy := int64(math.Round(float64(p.Y) * 1000.0))
		qz := int64(math.Round(float64(p.Z) * 1000.0))

		dx := msttHashUnit(qx, qy, qz, s^0x1111) * amp
		dy := msttHashUnit(qx, qy, qz, s^0x2222) * amp * 0.65
		dz := msttHashUnit(qx, qy, qz, s^0x3333) * amp

		// Attenuate vertical shift near the base so no vertex drops below minY.
		if float64(p.Y)+dy < minY+1e-3 {
			dy = 0
		}
		b.pos[i] = math3d.Vec3{
			X: p.X + float32(dx),
			Y: p.Y + float32(dy),
			Z: p.Z + float32(dz),
		}
	}

	// Recompute exact outward unit face normals for every triangle.
	for t := 0; t+2 < len(b.idx); t += 3 {
		i0, i1, i2 := b.idx[t], b.idx[t+1], b.idx[t+2]
		p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
		p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
		p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
		n := msttVecCross(msttVecSub(p1, p0), msttVecSub(p2, p0))
		if msttVecLen(n) > 1e-12 {
			nv := msttToVec3(msttVecNorm(n))
			b.nrm[i0], b.nrm[i1], b.nrm[i2] = nv, nv, nv
		}
	}
}

func msttSetBoundsY(bs *msttBuilderSet) (float64, float64) {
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

func (b *msttMeshBuilder) UniformScaleGround(scale, minY float64) {
	for i := range b.pos {
		p := b.pos[i]
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) - minY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func msttComputeTangents(m *render3d.Mesh) {
	if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == len(m.Positions) {
		return
	}
	// Fallback deterministic orthogonal tangents if a triangle has degenerate UV gradient.
	m.Tangents = make([]math3d.Vec4, len(m.Positions))
	for i, n := range m.Normals {
		ref := [3]float64{1, 0, 0}
		if math.Abs(float64(n.X)) > 0.9 {
			ref = [3]float64{0, 0, 1}
		}
		nv := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		t := msttVecNorm(msttVecCross(ref, nv))
		m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
	}
}

// -----------------------------------------------------------------------------
// Style 1: knight — Armored Guardian Statue holding a grounded greatsword
// -----------------------------------------------------------------------------

func msttBuildKnight(bs *msttBuilderSet, plinth bool) {
	baseY := 0.0
	if plinth {
		// 3-tier stepped stone plinth with chamfered corners and accent molding.
		bs.plinth.AddFrustumBox(-0.58, 0.00, -0.58, 0.58, 0.16, 0.58, 0.96, 0.96)
		bs.plinth.AddBox(-0.46, 0.16, -0.46, 0.46, 0.42, 0.46)
		// Corner pilasters on dado
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bs.plinth.AddBox(sx*0.44-0.06, 0.16, sz*0.44-0.06, sx*0.44+0.06, 0.42, sz*0.44+0.06)
			}
		}
		bs.accent.AddBox(-0.49, 0.40, -0.49, 0.49, 0.44, 0.49)
		bs.plinth.AddFrustumBox(-0.52, 0.44, -0.52, 0.52, 0.56, 0.52, 0.96, 0.96)
		baseY = 0.56
	}

	// Armored boots, greaves, and knees.
	for _, sx := range []float64{-1, 1} {
		cx := sx * 0.145
		// Sabaton boot
		bs.statue.AddFrustumBox(cx-0.085, baseY, -0.10, cx+0.085, baseY+0.10, 0.16, 0.86, 0.82)
		// Greave shin
		bs.statue.AddPolyPrism(cx, baseY+0.10, 0.00, 0.085, 0.095, 0.095, 0.105, 0.36, 6, math.Pi/6, true, true)
		// Knee cop
		bs.accent.addFacetedEllipsoid([3]float64{cx, baseY + 0.47, 0.075}, 0.065, 0.06, 0.055, 3, 6)
		// Thigh cuisse
		bs.statue.AddPolyPrism(cx, baseY+0.46, 0.00, 0.095, 0.105, 0.115, 0.12, 0.32, 6, math.Pi/6, true, true)
	}

	// Armored waist tassets / skirt plates.
	bs.statue.AddFrustumBox(-0.27, baseY+0.68, -0.18, 0.27, baseY+0.94, 0.19, 0.86, 0.88)
	bs.accent.AddBox(-0.26, baseY+0.91, -0.19, 0.26, baseY+0.98, 0.20) // armored belt

	// Broad faceted cuirass / breastplate torso.
	bs.statue.AddFrustumBox(-0.24, baseY+0.98, -0.16, 0.24, baseY+1.44, 0.18, 1.32, 1.18)
	// Breastplate central ridge & gorget collar
	bs.statue.AddFrustumBox(-0.14, baseY+1.04, 0.12, 0.14, baseY+1.40, 0.24, 0.72, 0.80)
	bs.accent.AddPolyPrism(0, baseY+1.42, 0.01, 0.15, 0.14, 0.12, 0.12, 0.09, 8, math.Pi/8, true, true)

	// Flowing faceted cloak draped down the back (-Z).
	bs.statue.AddFrustumBox(-0.36, baseY+0.04, -0.26, 0.36, baseY+1.40, -0.14, 0.84, 0.70)
	// Cloak side folds
	for _, sx := range []float64{-1, 1} {
		bs.statue.AddRotatedBox([3]float64{sx * 0.28, baseY + 0.72, -0.21}, 0.12, 1.28, 0.11, 0.04, sx*0.18, -sx*0.04)
	}

	// Layered pauldrons, arms, and gauntlets clasping the sword hilt in front.
	for _, sx := range []float64{-1, 1} {
		// Pauldron shoulder guard
		bs.statue.AddRotatedBox([3]float64{sx * 0.35, baseY + 1.37, 0.00}, 0.22, 0.20, 0.26, 0, 0, -sx*0.24)
		bs.accent.AddRotatedBox([3]float64{sx * 0.37, baseY + 1.44, 0.00}, 0.20, 0.05, 0.27, 0, 0, -sx*0.24)
		// Upper arm descending to elbow
		shoulder := [3]float64{sx * 0.34, baseY + 1.28, 0.02}
		elbow := [3]float64{sx * 0.30, baseY + 1.00, 0.14}
		hand := [3]float64{sx * 0.07, baseY + 1.04, 0.28}
		bs.statue.AddTubeBetween(shoulder, elbow, 0.085, 0.072, 6, true)
		bs.statue.AddTubeBetween(elbow, hand, 0.070, 0.058, 6, true)
		// Gauntlet cuff
		bs.accent.addFacetedEllipsoid(hand, 0.068, 0.055, 0.068, 3, 6)
	}

	// Visored knight helm with crest ridge and glowing visor slit.
	bs.statue.AddPolyPrism(0, baseY+1.50, 0.01, 0.135, 0.155, 0.115, 0.135, 0.28, 8, math.Pi/8, true, true)
	// Angled visor faceplate
	bs.statue.AddRotatedBox([3]float64{0, baseY + 1.62, 0.13}, 0.17, 0.14, 0.08, 0.18, 0, 0)
	// Crown dome & central crest fin
	bs.statue.addFacetedEllipsoid([3]float64{0, baseY + 1.77, 0.01}, 0.115, 0.07, 0.135, 3, 8)
	bs.accent.AddBox(-0.022, baseY+1.74, -0.14, 0.022, baseY+1.84, 0.13)
	// Recessed visor eye-slit (glow slot)
	bs.glow.AddBox(-0.085, baseY+1.635, 0.155, 0.085, baseY+1.665, 0.185)

	// Planted greatsword standing vertically in front of the guardian (+Z).
	swordZ := 0.28
	// Inverted blade tip resting on plinth top, widening upward toward crossguard
	bs.statue.addBlade([3]float64{0, baseY + 0.90, swordZ}, 0.90, 0.068, 0.036, 0.022, 0.18, math.Pi, 0, 0)
	// Wide ornate crossguard
	bs.accent.AddBox(-0.24, baseY+0.88, swordZ-0.038, 0.24, baseY+0.95, swordZ+0.038)
	for _, sx := range []float64{-1, 1} {
		bs.accent.AddRotatedBox([3]float64{sx * 0.25, baseY + 0.93, swordZ}, 0.06, 0.09, 0.06, 0, 0, -sx*0.4)
	}
	// Wrapped grip & faceted pommel jewel
	bs.accent.AddPolyPrism(0, baseY+0.95, swordZ, 0.028, 0.028, 0.026, 0.026, 0.22, 6, 0, true, true)
	bs.accent.addFacetedEllipsoid([3]float64{0, baseY + 1.20, swordZ}, 0.055, 0.062, 0.055, 3, 6)
	bs.glow.addFacetedEllipsoid([3]float64{0, baseY + 1.20, swordZ + 0.035}, 0.026, 0.030, 0.024, 3, 6)
}

// -----------------------------------------------------------------------------
// Style 2: monolith — Ancient Faceted Standing Stone / Runic Waystone
// -----------------------------------------------------------------------------

func msttBuildMonolith(bs *msttBuilderSet, plinth bool) {
	baseY := 0.0
	if plinth {
		// 2-tier circular stepped dais (12-sided) with cardinal buttress blocks & accent ring.
		bs.plinth.addBeveledPrism(0, 0.00, 0, 0.94, 0.94, 0.18, 0.03, 12, math.Pi/12)
		bs.plinth.addBeveledPrism(0, 0.18, 0, 0.72, 0.72, 0.20, 0.03, 12, math.Pi/12)
		bs.accent.AddPolyPrism(0, 0.36, 0, 0.60, 0.60, 0.58, 0.58, 0.04, 12, math.Pi/12, true, true)
		for i := range 4 {
			ang := float64(i) * math.Pi * 0.5
			cx := math.Cos(ang) * 0.80
			cz := math.Sin(ang) * 0.80
			bs.plinth.AddRotatedBox([3]float64{cx, 0.22, cz}, 0.24, 0.28, 0.20, 0, -ang, 0)
		}
		baseY = 0.38
	}

	// Main tall faceted hexagonal standing stone shaft tapering upward.
	bs.statue.AddPolyPrism(0, baseY, 0, 0.42, 0.34, 0.33, 0.26, 1.46, 6, math.Pi/6, true, true)
	// Chisel-beveled asymmetrical waystone crown peak.
	bs.statue.AddPolyPrism(0, baseY+1.46, 0, 0.33, 0.26, 0.14, 0.11, 0.34, 6, math.Pi/6, false, true)
	bs.statue.AddPolyPrism(0, baseY+1.80, 0, 0.14, 0.11, 0.02, 0.02, 0.14, 6, math.Pi/6, false, true)

	// Flanking leaning satellite rune-shard stones at the base.
	bs.statue.AddRotatedBox([3]float64{-0.46, baseY + 0.32, 0.12}, 0.20, 0.68, 0.16, 0.06, 0.30, 0.16)
	bs.statue.AddRotatedBox([3]float64{0.44, baseY + 0.26, -0.14}, 0.18, 0.54, 0.15, -0.08, -0.25, -0.18)

	// Three horizontal recessed/proud glowing rune bands wrapping the monolith.
	bands := []struct {
		y  float64
		rx float64
		rz float64
	}{
		{baseY + 0.44, 0.405, 0.330},
		{baseY + 0.88, 0.375, 0.305},
		{baseY + 1.32, 0.345, 0.280},
	}
	for _, bd := range bands {
		bs.accent.AddPolyPrism(0, bd.y-0.02, 0, bd.rx+0.012, bd.rz+0.012, bd.rx+0.012, bd.rz+0.012, 0.09, 6, math.Pi/6, false, false)
		bs.glow.AddPolyPrism(0, bd.y, 0, bd.rx+0.020, bd.rz+0.020, bd.rx+0.020, bd.rz+0.020, 0.05, 6, math.Pi/6, false, false)
	}

	// Vertical glowing rune sigil glyphs on front (+Z) and back (-Z) faces.
	for _, sz := range []float64{-1, 1} {
		zFace := sz * 0.275
		bs.glow.AddBox(-0.025, baseY+0.52, zFace-0.02, 0.025, baseY+1.26, zFace+0.02)
		bs.glow.AddRotatedBox([3]float64{0, baseY + 1.08, zFace}, 0.16, 0.032, 0.035, 0, 0, 0.55)
		bs.glow.AddRotatedBox([3]float64{0, baseY + 1.08, zFace}, 0.16, 0.032, 0.035, 0, 0, -0.55)
		bs.glow.AddRotatedBox([3]float64{0, baseY + 0.72, zFace}, 0.14, 0.032, 0.035, 0, 0, 0.55)
	}

	// Apex crystal socketed at the summit framed by accent brackets.
	bs.glow.addFacetedEllipsoid([3]float64{0, baseY + 1.98, 0}, 0.065, 0.11, 0.065, 3, 6)
	for _, sx := range []float64{-1, 1} {
		bs.accent.AddRotatedBox([3]float64{sx * 0.11, baseY + 1.88, 0}, 0.035, 0.22, 0.05, 0, 0, sx*0.24)
	}
}

// -----------------------------------------------------------------------------
// Style 3: bust — Classical Portrait Bust on a Turned Column Pedestal
// -----------------------------------------------------------------------------

func msttBuildBust(bs *msttBuilderSet, plinth bool) {
	baseY := 0.0
	if plinth {
		// Classical square base slab + molded column torus + fluted 12-sided shaft + capital.
		bs.plinth.AddFrustumBox(-0.40, 0.00, -0.40, 0.40, 0.14, 0.40, 0.96, 0.96)
		bs.plinth.AddPolyPrism(0, 0.14, 0, 0.34, 0.34, 0.28, 0.28, 0.10, 12, 0, true, true)
		bs.accent.AddPolyPrism(0, 0.24, 0, 0.28, 0.28, 0.25, 0.25, 0.05, 12, 0, false, true)
		// Tapered classical column shaft
		bs.plinth.AddPolyPrism(0, 0.29, 0, 0.24, 0.24, 0.21, 0.21, 0.78, 12, 0, true, true)
		// Necking ring and flared capital
		bs.accent.AddPolyPrism(0, 1.07, 0, 0.22, 0.22, 0.25, 0.25, 0.05, 12, 0, true, true)
		bs.plinth.AddPolyPrism(0, 1.12, 0, 0.25, 0.25, 0.33, 0.33, 0.10, 12, 0, false, true)
		bs.plinth.AddBox(-0.34, 1.22, -0.34, 0.34, 1.30, 0.34)
		baseY = 1.30
	}

	// Turned bronze/stone socle (waist pedestal foot of the bust).
	bs.accent.AddPolyPrism(0, baseY, 0, 0.18, 0.18, 0.14, 0.14, 0.07, 10, 0, true, true)
	bs.accent.AddPolyPrism(0, baseY+0.07, 0, 0.11, 0.11, 0.15, 0.15, 0.09, 10, 0, true, true)

	// Broad classical draped chest and shoulders.
	bs.statue.AddFrustumBox(-0.18, baseY+0.16, -0.14, 0.18, baseY+0.52, 0.16, 2.05, 1.15)
	// Rounded shoulder caps
	for _, sx := range []float64{-1, 1} {
		bs.statue.addFacetedEllipsoid([3]float64{sx * 0.31, baseY + 0.48, 0.00}, 0.13, 0.11, 0.15, 4, 8)
	}
	// Diagonal toga sash fold across chest & bronze fibula shoulder clasp
	bs.statue.AddRotatedBox([3]float64{0.02, baseY + 0.38, 0.15}, 0.50, 0.11, 0.07, 0.06, 0, 0.42)
	bs.accent.addFacetedEllipsoid([3]float64{0.24, baseY + 0.53, 0.12}, 0.052, 0.052, 0.035, 3, 8)

	// Sculpted neck column.
	bs.statue.AddPolyPrism(0, baseY+0.52, -0.01, 0.105, 0.11, 0.092, 0.098, 0.17, 10, 0, true, true)

	// Classical sculpted head (cranium, jawline, cheekbones, brow, nose, hair crown).
	headY := baseY + 0.84
	bs.statue.addFacetedEllipsoid([3]float64{0, headY, 0.01}, 0.155, 0.205, 0.175, 5, 10)
	// Strong angular jaw / chin block
	bs.statue.AddFrustumBox(-0.11, headY-0.19, -0.05, 0.11, headY-0.05, 0.16, 1.12, 1.05)
	// Prominent brow ridge
	bs.statue.AddBox(-0.125, headY+0.03, 0.12, 0.125, headY+0.085, 0.195)
	// Classical nose bridge
	bs.statue.AddFrustumBox(-0.026, headY-0.05, 0.15, 0.026, headY+0.05, 0.22, 0.72, 0.75)
	// Stylized laurel wreath / hair crown band
	bs.accent.AddPolyPrism(0, headY+0.07, 0.00, 0.168, 0.188, 0.160, 0.180, 0.055, 10, 0, true, true)
	// Crown hair volume
	bs.statue.addFacetedEllipsoid([3]float64{0, headY + 0.12, -0.02}, 0.162, 0.125, 0.182, 4, 10)

	// Eye inlays + laurel center gem (glow slot).
	for _, sx := range []float64{-1, 1} {
		bs.glow.addFacetedEllipsoid([3]float64{sx * 0.058, headY + 0.01, 0.162}, 0.024, 0.016, 0.016, 3, 6)
	}
	bs.glow.addFacetedEllipsoid([3]float64{0, headY + 0.10, 0.188}, 0.026, 0.028, 0.018, 3, 6)
}

// -----------------------------------------------------------------------------
// Style 4: idol — Stepped-Pyramid Temple Totem Idol with Geometric Mask & Crown
// -----------------------------------------------------------------------------

func msttBuildIdol(bs *msttBuilderSet, plinth bool) {
	baseY := 0.0
	if plinth {
		// 3-tier Mesoamerican stepped altar pyramid with front central staircase.
		bs.plinth.AddFrustumBox(-0.62, 0.00, -0.62, 0.62, 0.20, 0.62, 0.92, 0.92)
		bs.plinth.AddFrustumBox(-0.48, 0.20, -0.48, 0.48, 0.40, 0.48, 0.92, 0.92)
		bs.plinth.AddFrustumBox(-0.36, 0.40, -0.36, 0.36, 0.56, 0.36, 0.94, 0.94)
		bs.accent.AddBox(-0.37, 0.53, -0.37, 0.37, 0.57, 0.37)

		// Front (+Z) altar staircase steps & flanking sloped balustrades.
		for i := range 4 {
			y0 := float64(i) * 0.13
			y1 := y0 + 0.13
			z1 := 0.66 - float64(i)*0.08
			bs.plinth.AddBox(-0.18, y0, 0.30, 0.18, y1, z1)
		}
		for _, sx := range []float64{-1, 1} {
			bs.plinth.AddRotatedBox([3]float64{sx * 0.22, 0.24, 0.50}, 0.08, 0.14, 0.44, 0.62, 0, 0)
		}
		baseY = 0.56
	}

	// Monolithic blocky-tapered totem torso.
	bs.statue.AddFrustumBox(-0.32, baseY, -0.26, 0.32, baseY+0.78, 0.26, 0.92, 0.92)
	// Carved geometric pectoral plate & folded stylized arms.
	bs.accent.AddBox(-0.22, baseY+0.44, 0.22, 0.22, baseY+0.72, 0.30)
	for _, sx := range []float64{-1, 1} {
		// Upper side arms
		bs.statue.AddBox(sx*0.30-0.08, baseY+0.28, -0.10, sx*0.30+0.08, baseY+0.70, 0.18)
		// Folded horizontal forearms across belly
		bs.statue.AddBox(sx*0.18-0.14, baseY+0.26, 0.16, sx*0.18+0.14, baseY+0.40, 0.30)
	}

	// Oversized stylized geometric mask face.
	maskY := baseY + 0.78
	bs.statue.AddFrustumBox(-0.34, maskY, -0.25, 0.34, maskY+0.58, 0.28, 1.06, 1.02)
	// Flanking ear-spool / wing flanges
	for _, sx := range []float64{-1, 1} {
		bs.statue.AddBox(sx*0.42-0.09, maskY+0.12, -0.10, sx*0.42+0.09, maskY+0.46, 0.14)
		bs.accent.AddPolyPrism(sx*0.46, maskY+0.22, 0.02, 0.06, 0.06, 0.06, 0.06, 0.14, 6, 0, true, true)
	}
	// Heavy projecting brow bar
	bs.statue.AddBox(-0.35, maskY+0.38, 0.20, 0.35, maskY+0.52, 0.36)
	// Angular trapezoidal nose
	bs.statue.AddFrustumBox(-0.07, maskY+0.18, 0.24, 0.07, maskY+0.40, 0.36, 0.65, 0.80)
	// Grimacing geometric mouth recess & tooth-bar frame
	bs.accent.AddBox(-0.20, maskY+0.06, 0.25, 0.20, maskY+0.15, 0.33)
	// Deep-set glowing geometric eyes + forehead third-eye gem
	for _, sx := range []float64{-1, 1} {
		bs.glow.AddBox(sx*0.16-0.065, maskY+0.27, 0.26, sx*0.16+0.065, maskY+0.36, 0.33)
	}
	bs.glow.AddRotatedBox([3]float64{0, maskY + 0.45, 0.35}, 0.08, 0.08, 0.04, 0, 0, math.Pi/4)

	// Elaborate stepped feathered / solar crown crest radiating above the mask.
	crownY := maskY + 0.58
	bs.accent.AddBox(-0.38, crownY, -0.18, 0.38, crownY+0.09, 0.24)
	bs.statue.AddFrustumBox(-0.44, crownY+0.09, -0.16, 0.44, crownY+0.26, 0.18, 0.78, 0.84)
	bs.accent.AddFrustumBox(-0.28, crownY+0.26, -0.12, 0.28, crownY+0.38, 0.14, 0.72, 0.80)
	bs.statue.AddFrustumBox(-0.14, crownY+0.38, -0.09, 0.14, crownY+0.48, 0.10, 0.55, 0.70)
	// Radiating crown plume fins
	for _, sx := range []float64{-1, 1} {
		bs.accent.AddRotatedBox([3]float64{sx * 0.40, crownY + 0.26, 0.02}, 0.10, 0.28, 0.08, 0, 0, -sx*0.42)
	}
}

// -----------------------------------------------------------------------------
// Style 5: swordstone — Ornate Greatsword Driven into a Faceted Boulder Cairn
// -----------------------------------------------------------------------------

func msttBuildSwordstone(bs *msttBuilderSet, plinth bool) {
	baseY := 0.0
	if plinth {
		// Low stepped hexagonal shrine ring / cairn dais with 6 perimeter boundary stones.
		bs.plinth.addBeveledPrism(0, 0.00, 0, 0.96, 0.96, 0.16, 0.03, 6, 0)
		bs.plinth.addBeveledPrism(0, 0.16, 0, 0.78, 0.78, 0.16, 0.03, 6, math.Pi/6)
		for i := range 6 {
			ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
			cx := math.Cos(ang) * 0.82
			cz := math.Sin(ang) * 0.82
			bs.plinth.AddRotatedBox([3]float64{cx, 0.20, cz}, 0.18, 0.22, 0.16, 0.08, -ang, 0.06)
		}
		baseY = 0.32
	}

	// Central faceted boulder / rock cairn cluster.
	bs.plinth.AddPolyPrism(0, baseY, 0, 0.62, 0.56, 0.46, 0.42, 0.42, 7, 0.2, true, true)
	bs.plinth.AddPolyPrism(0.03, baseY+0.42, -0.02, 0.46, 0.42, 0.24, 0.22, 0.30, 7, 0.45, false, true)
	// Secondary angular flanking rock slabs wedged around the cairn.
	bs.plinth.AddRotatedBox([3]float64{-0.44, baseY + 0.22, 0.18}, 0.36, 0.40, 0.32, 0.12, 0.40, 0.22)
	bs.plinth.AddRotatedBox([3]float64{0.42, baseY + 0.20, -0.16}, 0.34, 0.36, 0.30, -0.14, -0.35, -0.20)
	bs.plinth.AddRotatedBox([3]float64{0.10, baseY + 0.18, 0.42}, 0.38, 0.32, 0.28, -0.22, 0.18, 0.08)

	// Massive ornate greatsword driven deep into the boulder at a slight dramatic 5-degree tilt.
	tiltZ := 0.085
	hiltOrigin := [3]float64{0.02, baseY + 0.56, 0.0}
	pt := func(lx, ly, lz float64) [3]float64 {
		return msttVecAdd(hiltOrigin, msttRotEuler([3]float64{lx, ly, lz}, 0, 0, tiltZ))
	}

	// Wide beveled blade rising from deep inside the boulder up to the crossguard (y = 0..0.94).
	bs.statue.addBlade(pt(0, 0.94, 0), 0.98, 0.095, 0.065, 0.028, 0.18, math.Pi, 0, tiltZ)

	// Recessed glowing fuller rune strip along both faces of the blade.
	bs.glow.AddRotatedBox(pt(0, 0.52, 0), 0.026, 0.62, 0.064, 0, 0, tiltZ)

	// Sweeping winged crossguard in accent bronze/gold.
	guardCenter := pt(0, 0.96, 0)
	bs.accent.AddRotatedBox(guardCenter, 0.56, 0.085, 0.09, 0, 0, tiltZ)
	for _, sx := range []float64{-1, 1} {
		wingPos := pt(sx*0.30, 1.01, 0)
		bs.accent.AddRotatedBox(wingPos, 0.14, 0.08, 0.075, 0, 0, tiltZ+sx*0.48)
	}
	// Central glowing guard gem on front and back
	bs.glow.addFacetedEllipsoid(pt(0, 0.96, 0.05), 0.038, 0.044, 0.024, 3, 6)
	bs.glow.addFacetedEllipsoid(pt(0, 0.96, -0.05), 0.038, 0.044, 0.024, 3, 6)

	// Ribbed grip & heavy faceted pommel.
	bs.accent.AddTubeBetween(pt(0, 1.00, 0), pt(0, 1.34, 0), 0.036, 0.032, 8, true)
	for _, gy := range []float64{1.09, 1.18, 1.27} {
		bs.statue.AddRotatedBox(pt(0, gy, 0), 0.082, 0.024, 0.082, 0, 0, tiltZ)
	}
	bs.accent.addFacetedEllipsoid(pt(0, 1.40, 0), 0.072, 0.082, 0.072, 4, 8)
}

// -----------------------------------------------------------------------------
// Build & GLB Export
// -----------------------------------------------------------------------------

// BuildMeshStatue builds the requested procedural RPG monument statue as a scenemodel.Built
// along with its structured MeshStatueReport.
func BuildMeshStatue(opts MeshStatueOptions) (*scenemodel.Built, MeshStatueReport, error) {
	norm, err := msttResolveOptions(opts)
	if err != nil {
		return nil, MeshStatueReport{}, err
	}

	var bs msttBuilderSet
	switch norm.style {
	case StatueStyleKnight:
		msttBuildKnight(&bs, norm.plinth)
	case StatueStyleMonolith:
		msttBuildMonolith(&bs, norm.plinth)
	case StatueStyleBust:
		msttBuildBust(&bs, norm.plinth)
	case StatueStyleIdol:
		msttBuildIdol(&bs, norm.plinth)
	case StatueStyleSwordstone:
		msttBuildSwordstone(&bs, norm.plinth)
	}

	// Apply deterministic weathering before final uniform scaling and grounding.
	rawMinY, _ := msttSetBoundsY(&bs)
	if norm.wear > 0 && !math.IsInf(rawMinY, 0) {
		bs.statue.applyWeathering(norm.wear, norm.seed, rawMinY)
		bs.plinth.applyWeathering(norm.wear, norm.seed^0x504c4e54, rawMinY)
		bs.accent.applyWeathering(norm.wear*0.35, norm.seed^0x41434354, rawMinY)
		bs.glow.applyWeathering(norm.wear*0.20, norm.seed^0x474c4f57, rawMinY)
	}

	// Uniformly scale so final height matches norm.height and ground flush at Y = 0.
	minY, maxY := msttSetBoundsY(&bs)
	spanY := maxY - minY
	if math.IsInf(minY, 0) || spanY <= 1e-6 {
		return nil, MeshStatueReport{}, fmt.Errorf("gen mesh statue: style %q produced degenerate geometry", norm.style)
	}
	scale := norm.height / spanY
	for _, b := range bs.AllBuilders() {
		b.UniformScaleGround(scale, minY)
	}

	// Configure multi-material PBR slots.
	var glowEmissive math3d.Vec3
	glowRoughness := float32(0.38)
	glowMetallic := float32(0.72)
	if norm.glow {
		glowRoughness = 0.22
		glowMetallic = 0.05
		glowEmissive = math3d.Vec3{
			X: float32(max(0.18, float64(norm.accentColor[0])) * 2.6),
			Y: float32(max(0.18, float64(norm.accentColor[1])) * 2.6),
			Z: float32(max(0.18, float64(norm.accentColor[2])) * 2.6),
		}
	}

	type msttMatSlot struct {
		name      string
		builder   *msttMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []msttMatSlot{
		{
			name:      "statue_body",
			builder:   &bs.statue,
			color:     math3d.Vec4{X: norm.statueColor[0], Y: norm.statueColor[1], Z: norm.statueColor[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.06,
		},
		{
			name:      "statue_plinth",
			builder:   &bs.plinth,
			color:     math3d.Vec4{X: norm.plinthColor[0], Y: norm.plinthColor[1], Z: norm.plinthColor[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "statue_accent",
			builder:   &bs.accent,
			color:     math3d.Vec4{X: norm.accentColor[0], Y: norm.accentColor[1], Z: norm.accentColor[2], W: 1.0},
			roughness: 0.38,
			metallic:  0.72,
		},
		{
			name:      "statue_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: norm.accentColor[0], Y: norm.accentColor[1], Z: norm.accentColor[2], W: 1.0},
			roughness: glowRoughness,
			metallic:  glowMetallic,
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
			Indices:   sl.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		msttComputeTangents(&mesh)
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
			Name:        sl.name,
			DoubleSided: sl.name == "statue_accent", // seen from both sides
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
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
		return nil, MeshStatueReport{}, fmt.Errorf("gen mesh statue: style %q produced no geometry", norm.style)
	}

	nodeName := "statue_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshStatueReport{}, err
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

	report := MeshStatueReport{
		Style:       norm.style,
		Height:      bounds.Max[1] - bounds.Min[1],
		Plinth:      norm.plinth,
		Glow:        norm.glow,
		Wear:        norm.wear,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteMeshStatueGLB generates the requested monument statue and writes it atomically as a GLB file.
func WriteMeshStatueGLB(path string, opts MeshStatueOptions) (MeshStatueReport, error) {
	if strings.TrimSpace(path) == "" {
		return MeshStatueReport{}, fmt.Errorf("gen mesh statue: output path is empty")
	}
	built, report, err := BuildMeshStatue(opts)
	if err != nil {
		return MeshStatueReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshStatueReport{}, fmt.Errorf("gen mesh statue: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return MeshStatueReport{}, err
	}
	if err := msttWriteFileAtomic(path, glbBytes); err != nil {
		return MeshStatueReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}

func msttWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstatue-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
