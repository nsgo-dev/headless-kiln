package authormeshbook

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mkskDefaultStyle = "yatai"

	mkskMinWidth  = 0.80
	mkskMaxWidth  = 8.00
	mkskMinDepth  = 0.60
	mkskMaxDepth  = 6.00
	mkskMinHeight = 1.40
	mkskMaxHeight = 6.00

	mkskEmissiveStrength = 2.4
)

// MeshKioskOptions configures BuildMeshKiosk and WriteMeshKioskGLB.
type MeshKioskOptions struct {
	Style       string  `json:"style,omitempty"`
	Width       float64 `json:"width,omitempty"`
	Depth       float64 `json:"depth,omitempty"`
	Height      float64 `json:"height,omitempty"`
	Lit         bool    `json:"lit"`
	Stools      bool    `json:"stools"`
	BodyColor   string  `json:"bodyColor,omitempty"`
	AwningColor string  `json:"awningColor,omitempty"`
	GlowColor   string  `json:"glowColor,omitempty"`
}

// DefaultMeshKioskOptions returns the default procedural kiosk generation options.
func DefaultMeshKioskOptions() MeshKioskOptions {
	return MeshKioskOptions{
		Style:  mkskDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Lit:    true,
		Stools: true,
	}
}

// MeshKioskReport summarizes geometry, materials, and world bounds of a generated kiosk asset.
type MeshKioskReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Stools      bool       `json:"stools"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mkskStyleDefaults struct {
	width       float64
	depth       float64
	height      float64
	bodyHex     string
	awningHex   string
	trimHex     string
	glassHex    string
	glowHex     string
	bodyRough   float64
	bodyMetal   float64
	awningRough float64
	awningMetal float64
	trimRough   float64
	trimMetal   float64
}

func mkskDefaultsForStyle(style string) (mkskStyleDefaults, bool) {
	switch style {
	case "yatai":
		return mkskStyleDefaults{
			width:       2.40,
			depth:       1.50,
			height:      2.35,
			bodyHex:     "#6e4427",
			awningHex:   "#1e3557",
			trimHex:     "#c99e67",
			glassHex:    "#223340",
			glowHex:     "#e83b28",
			bodyRough:   0.80,
			bodyMetal:   0.00,
			awningRough: 0.90,
			awningMetal: 0.00,
			trimRough:   0.72,
			trimMetal:   0.00,
		}, true
	case "newsstand":
		return mkskStyleDefaults{
			width:       2.20,
			depth:       2.20,
			height:      3.10,
			bodyHex:     "#234d3a",
			awningHex:   "#1c3a2d",
			trimHex:     "#262b29",
			glassHex:    "#1e2d33",
			glowHex:     "#ffdf9e",
			bodyRough:   0.44,
			bodyMetal:   0.55,
			awningRough: 0.48,
			awningMetal: 0.50,
			trimRough:   0.38,
			trimMetal:   0.75,
		}, true
	case "ticket":
		return mkskStyleDefaults{
			width:       1.60,
			depth:       1.50,
			height:      2.70,
			bodyHex:     "#7d2929",
			awningHex:   "#4a1c1c",
			trimHex:     "#c49a3a",
			glassHex:    "#1d2c36",
			glowHex:     "#ffbe42",
			bodyRough:   0.52,
			bodyMetal:   0.18,
			awningRough: 0.62,
			awningMetal: 0.25,
			trimRough:   0.28,
			trimMetal:   0.85,
		}, true
	case "foodcart":
		return mkskStyleDefaults{
			width:       1.80,
			depth:       1.00,
			height:      2.45,
			bodyHex:     "#2c5d8a",
			awningHex:   "#c83e37",
			trimHex:     "#b8bfc7",
			glassHex:    "#243845",
			glowHex:     "#ffd27d",
			bodyRough:   0.36,
			bodyMetal:   0.45,
			awningRough: 0.88,
			awningMetal: 0.00,
			trimRough:   0.26,
			trimMetal:   0.82,
		}, true
	case "cyberpunk":
		return mkskStyleDefaults{
			width:       2.60,
			depth:       1.65,
			height:      2.60,
			bodyHex:     "#2a2f3a",
			awningHex:   "#3c424f",
			trimHex:     "#1d2129",
			glassHex:    "#162630",
			glowHex:     "#00e5ff",
			bodyRough:   0.48,
			bodyMetal:   0.65,
			awningRough: 0.45,
			awningMetal: 0.72,
			trimRough:   0.36,
			trimMetal:   0.80,
		}, true
	default:
		return mkskStyleDefaults{}, false
	}
}

type mkskResolvedOpts struct {
	style       string
	width       float64
	depth       float64
	height      float64
	lit         bool
	stools      bool
	bodyColor   math3d.Vec4
	awningColor math3d.Vec4
	trimColor   math3d.Vec4
	glassColor  math3d.Vec4
	glowColor   math3d.Vec4
	defaults    mkskStyleDefaults
}

func mkskIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mkskCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return v
}

func mkskParseHexColor(label, raw string) (math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mkskResolveOptions(opts MeshKioskOptions) (mkskResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mkskDefaultStyle
	}
	def, ok := mkskDefaultsForStyle(style)
	if !ok {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: unknown style %q (want yatai, newsstand, ticket, foodcart, or cyberpunk)", opts.Style)
	}

	if !mkskIsFinite(opts.Width) || opts.Width < 0 {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mkskIsFinite(opts.Depth) || opts.Depth < 0 {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mkskIsFinite(opts.Height) || opts.Height < 0 {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: height must be finite and >= 0, got %v", opts.Height)
	}

	w := opts.Width
	if w == 0 {
		w = def.width
	}
	if w < mkskMinWidth || w > mkskMaxWidth {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: width must be in [%.2f, %.2f], got %v", mkskMinWidth, mkskMaxWidth, w)
	}

	d := opts.Depth
	if d == 0 {
		d = def.depth
	}
	if d < mkskMinDepth || d > mkskMaxDepth {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: depth must be in [%.2f, %.2f], got %v", mkskMinDepth, mkskMaxDepth, d)
	}

	h := opts.Height
	if h == 0 {
		h = def.height
	}
	if h < mkskMinHeight || h > mkskMaxHeight {
		return mkskResolvedOpts{}, fmt.Errorf("gen mesh kiosk: height must be in [%.2f, %.2f], got %v", mkskMinHeight, mkskMaxHeight, h)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = def.bodyHex
	}
	bodyColor, err := mkskParseHexColor("body-color", bodyHex)
	if err != nil {
		return mkskResolvedOpts{}, err
	}

	awningHex := strings.TrimSpace(opts.AwningColor)
	if awningHex == "" {
		awningHex = def.awningHex
	}
	awningColor, err := mkskParseHexColor("awning-color", awningHex)
	if err != nil {
		return mkskResolvedOpts{}, err
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = def.glowHex
	}
	glowColor, err := mkskParseHexColor("glow-color", glowHex)
	if err != nil {
		return mkskResolvedOpts{}, err
	}

	trimColor, _ := mkskParseHexColor("trim", def.trimHex)
	glassColor, _ := mkskParseHexColor("glass", def.glassHex)

	return mkskResolvedOpts{
		style:       style,
		width:       w,
		depth:       d,
		height:      h,
		lit:         opts.Lit,
		stools:      opts.Stools,
		bodyColor:   bodyColor,
		awningColor: awningColor,
		trimColor:   trimColor,
		glassColor:  glassColor,
		glowColor:   glowColor,
		defaults:    def,
	}, nil
}

type mkskVec3 struct {
	x, y, z float64
}

func (v mkskVec3) Add(o mkskVec3) mkskVec3 { return mkskVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mkskVec3) Sub(o mkskVec3) mkskVec3 { return mkskVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mkskVec3) Scale(s float64) mkskVec3 { return mkskVec3{v.x * s, v.y * s, v.z * s} }

func (v mkskVec3) Cross(o mkskVec3) mkskVec3 {
	return mkskVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mkskVec3) Length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mkskVec3) Norm() mkskVec3 {
	l := v.Length()
	if l < 1e-12 {
		return mkskVec3{0, 1, 0}
	}
	return mkskVec3{v.x / l, v.y / l, v.z / l}
}

func (v mkskVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mkskBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mkskBuilder) Empty() bool {
	return len(b.idx) == 0
}

func (b *mkskBuilder) AddVertex(p, n mkskVec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p.To32())
	b.nrm = append(b.nrm, n.Norm().To32())
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mkskBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

// addQuad adds a CCW quad (p0, p1, p2, p3) with computed outward unit normal and [u0..u1]x[v0..v1] UVs.
func (b *mkskBuilder) AddQuad(p0, p1, p2, p3 mkskVec3, u0, v0, u1, v1 float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Length() < 1e-12 {
		n = p2.Sub(p0).Cross(p3.Sub(p0))
	}
	n = n.Norm()
	i0 := b.AddVertex(p0, n, u0, v0)
	i1 := b.AddVertex(p1, n, u1, v0)
	i2 := b.AddVertex(p2, n, u1, v1)
	i3 := b.AddVertex(p3, n, u0, v1)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
// Every face has exact [0, 1]^2 UVs and outward unit normals.
func (b *mkskBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.AddQuad(mkskVec3{x0, y0, z1}, mkskVec3{x1, y0, z1}, mkskVec3{x1, y1, z1}, mkskVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	b.AddQuad(mkskVec3{x1, y0, z0}, mkskVec3{x0, y0, z0}, mkskVec3{x0, y1, z0}, mkskVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	b.AddQuad(mkskVec3{x1, y0, z1}, mkskVec3{x1, y0, z0}, mkskVec3{x1, y1, z0}, mkskVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	b.AddQuad(mkskVec3{x0, y0, z0}, mkskVec3{x0, y0, z1}, mkskVec3{x0, y1, z1}, mkskVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	b.AddQuad(mkskVec3{x0, y1, z1}, mkskVec3{x1, y1, z1}, mkskVec3{x1, y1, z0}, mkskVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	b.AddQuad(mkskVec3{x0, y0, z0}, mkskVec3{x1, y0, z0}, mkskVec3{x1, y0, z1}, mkskVec3{x0, y0, z1}, 0, 0, 1, 1)
}

// addBoxY adds an axis-aligned box with bottom at y0 and height sy.
func (b *mkskBuilder) AddBoxY(cx, y0, cz, sx, sy, sz float64) {
	b.AddBox(cx, y0+sy*0.5, cz, sx, sy, sz)
}

// addOrientedBox adds a box along segment p0->p1 with cross-section (width, thickness) using upHint.
func (b *mkskBuilder) AddOrientedBox(p0, p1 mkskVec3, width, thickness float64, upHint mkskVec3) {
	dir := p1.Sub(p0)
	if dir.Length() < 1e-9 {
		return
	}
	fwd := dir.Norm()
	right := fwd.Cross(upHint)
	if right.Length() < 1e-6 {
		right = fwd.Cross(mkskVec3{1, 0, 0})
	}
	right = right.Norm()
	up := right.Cross(fwd).Norm()

	hw := width * 0.5
	ht := thickness * 0.5

	corner := func(base mkskVec3, sr, su float64) mkskVec3 {
		return base.Add(right.Scale(sr * hw)).Add(up.Scale(su * ht))
	}

	c000 := corner(p0, -1, -1)
	c100 := corner(p0, 1, -1)
	c110 := corner(p0, 1, 1)
	c010 := corner(p0, -1, 1)

	c001 := corner(p1, -1, -1)
	c101 := corner(p1, 1, -1)
	c111 := corner(p1, 1, 1)
	c011 := corner(p1, -1, 1)

	// Top (+up)
	b.AddQuad(c010, c110, c111, c011, 0, 0, 1, 1)
	// Bottom (-up)
	b.AddQuad(c001, c101, c100, c000, 0, 0, 1, 1)
	// Right (+right)
	b.AddQuad(c100, c101, c111, c110, 0, 0, 1, 1)
	// Left (-right)
	b.AddQuad(c001, c000, c010, c011, 0, 0, 1, 1)
	// End cap (+fwd)
	b.AddQuad(c001, c011, c111, c101, 0, 0, 1, 1)
	// Start cap (-fwd)
	b.AddQuad(c100, c110, c010, c000, 0, 0, 1, 1)
}

// addCylinderY adds a vertical frustum/cylinder from y0 to y0+h centered at (cx, cz).
func (b *mkskBuilder) AddCylinderY(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mkskVec3{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := mkskVec3{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := mkskVec3{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := mkskVec3{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := mkskVec3{c0 * nr, ny, s0 * nr}.Norm()
		n1 := mkskVec3{c1 * nr, ny, s1 * nr}.Norm()

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outward winding when theta increases from +X toward +Z: (p00, p01, p11, p10)
		i00 := b.AddVertex(p00, n0, u0, 0)
		i01 := b.AddVertex(p01, n0, u0, 1)
		i11 := b.AddVertex(p11, n1, u1, 1)
		i10 := b.AddVertex(p10, n1, u1, 0)
		b.AddTri(i00, i01, i11)
		b.AddTri(i00, i11, i10)
	}

	if capTop && rTop > 1e-6 {
		nTop := mkskVec3{0, 1, 0}
		center := b.AddVertex(mkskVec3{cx, y1, cz}, nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := b.AddVertex(mkskVec3{cx + rTop*c0, y1, cz + rTop*s0}, nTop, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex(mkskVec3{cx + rTop*c1, y1, cz + rTop*s1}, nTop, 0.5+0.5*c1, 0.5+0.5*s1)
			b.AddTri(center, v1, v0)
		}
	}
	if capBot && rBot > 1e-6 {
		nBot := mkskVec3{0, -1, 0}
		center := b.AddVertex(mkskVec3{cx, y0, cz}, nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := b.AddVertex(mkskVec3{cx + rBot*c0, y0, cz + rBot*s0}, nBot, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex(mkskVec3{cx + rBot*c1, y0, cz + rBot*s1}, nBot, 0.5+0.5*c1, 0.5+0.5*s1)
			b.AddTri(center, v0, v1)
		}
	}
}

// addPolyPrism adds a flat-shaded regular N-sided prism (e.g. octagon) from y0 to y0+h.
func (b *mkskBuilder) AddPolyPrism(cx, y0, cz, rBot, rTop, h float64, sides int, angleOffset float64, capBot, capTop bool) {
	if sides < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	for i := 0; i < sides; i++ {
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mkskVec3{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := mkskVec3{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := mkskVec3{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := mkskVec3{cx + rTop*c0, y1, cz + rTop*s0}

		// Outward winding: (p00, p01, p11, p10)
		b.AddQuad(p00, p01, p11, p10, 0, 0, 1, 1)
	}
	if capTop && rTop > 1e-6 {
		nTop := mkskVec3{0, 1, 0}
		center := b.AddVertex(mkskVec3{cx, y1, cz}, nTop, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			a0 := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(sides)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := b.AddVertex(mkskVec3{cx + rTop*c0, y1, cz + rTop*s0}, nTop, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex(mkskVec3{cx + rTop*c1, y1, cz + rTop*s1}, nTop, 0.5+0.5*c1, 0.5+0.5*s1)
			b.AddTri(center, v1, v0)
		}
	}
	if capBot && rBot > 1e-6 {
		nBot := mkskVec3{0, -1, 0}
		center := b.AddVertex(mkskVec3{cx, y0, cz}, nBot, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			a0 := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(sides)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := b.AddVertex(mkskVec3{cx + rBot*c0, y0, cz + rBot*s0}, nBot, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex(mkskVec3{cx + rBot*c1, y0, cz + rBot*s1}, nBot, 0.5+0.5*c1, 0.5+0.5*s1)
			b.AddTri(center, v0, v1)
		}
	}
}

// addCylinderX adds a horizontal cylinder along X from x0 to x1 centered at (cy, cz).
func (b *mkskBuilder) AddCylinderX(x0, x1, cy, cz, r float64, segs int, capEnds bool) {
	if segs < 3 || x1 <= x0 || r <= 0 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mkskVec3{x0, cy + r*c0, cz + r*s0}
		p10 := mkskVec3{x1, cy + r*c0, cz + r*s0}
		p11 := mkskVec3{x1, cy + r*c1, cz + r*s1}
		p01 := mkskVec3{x0, cy + r*c1, cz + r*s1}

		n0 := mkskVec3{0, c0, s0}
		n1 := mkskVec3{0, c1, s1}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outward winding around +X: (p00, p10, p11, p01)
		i00 := b.AddVertex(p00, n0, 0, u0)
		i10 := b.AddVertex(p10, n0, 1, u0)
		i11 := b.AddVertex(p11, n1, 1, u1)
		i01 := b.AddVertex(p01, n1, 0, u1)
		b.AddTri(i00, i11, i10)
		b.AddTri(i00, i01, i11)
	}
	if capEnds {
		nPos := mkskVec3{1, 0, 0}
		cPos := b.AddVertex(mkskVec3{x1, cy, cz}, nPos, 0.5, 0.5)
		nNeg := mkskVec3{-1, 0, 0}
		cNeg := b.AddVertex(mkskVec3{x0, cy, cz}, nNeg, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			v0p := b.AddVertex(mkskVec3{x1, cy + r*c0, cz + r*s0}, nPos, 0.5+0.5*c0, 0.5+0.5*s0)
			v1p := b.AddVertex(mkskVec3{x1, cy + r*c1, cz + r*s1}, nPos, 0.5+0.5*c1, 0.5+0.5*s1)
			b.AddTri(cPos, v0p, v1p)

			v0n := b.AddVertex(mkskVec3{x0, cy + r*c0, cz + r*s0}, nNeg, 0.5+0.5*c0, 0.5+0.5*s0)
			v1n := b.AddVertex(mkskVec3{x0, cy + r*c1, cz + r*s1}, nNeg, 0.5+0.5*c1, 0.5+0.5*s1)
			b.AddTri(cNeg, v1n, v0n)
		}
	}
}

// addLathe revolves profile pairs [radius, y] around (cx, yBase, cz).
// Profile should be ordered from bottom y to top y.
func (b *mkskBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], yBase+profile[k][1]
		r1, y1 := profile[k+1][0], yBase+profile[k+1][1]
		dy := y1 - y0
		dr := r0 - r1
		sl := math.Hypot(dy, dr)
		if sl < 1e-9 {
			continue
		}
		nr := dy / sl
		ny := dr / sl

		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			p00 := mkskVec3{cx + r0*c0, y0, cz + r0*s0}
			p10 := mkskVec3{cx + r0*c1, y0, cz + r0*s1}
			p11 := mkskVec3{cx + r1*c1, y1, cz + r1*s1}
			p01 := mkskVec3{cx + r1*c0, y1, cz + r1*s0}

			n0 := mkskVec3{c0 * nr, ny, s0 * nr}.Norm()
			n1 := mkskVec3{c1 * nr, ny, s1 * nr}.Norm()

			i00 := b.AddVertex(p00, n0, u0, v0)
			i01 := b.AddVertex(p01, n0, u0, v1)
			i11 := b.AddVertex(p11, n1, u1, v1)
			i10 := b.AddVertex(p10, n1, u1, v0)
			b.AddTri(i00, i01, i11)
			b.AddTri(i00, i11, i10)
		}
	}
}

// addWheelX adds a spoked wheel in the YZ plane (axle along X) centered at (cx, cy, cz).
// Bottom of tire touches cy - radius.
func mkskAddWheelX(rimB, hubB *mkskBuilder, cx, cy, cz, radius, tireThick, width float64, spokes int) {
	innerR := radius - tireThick
	if innerR < 0.02 {
		innerR = radius * 0.6
	}
	hw := width * 0.5
	segs := 20

	// Tire ring (extruded annulus in YZ plane)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0L := mkskVec3{cx - hw, cy + radius*c0, cz + radius*s0}
		o0R := mkskVec3{cx + hw, cy + radius*c0, cz + radius*s0}
		o1R := mkskVec3{cx + hw, cy + radius*c1, cz + radius*s1}
		o1L := mkskVec3{cx - hw, cy + radius*c1, cz + radius*s1}

		i0L := mkskVec3{cx - hw, cy + innerR*c0, cz + innerR*s0}
		i0R := mkskVec3{cx + hw, cy + innerR*c0, cz + innerR*s0}
		i1R := mkskVec3{cx + hw, cy + innerR*c1, cz + innerR*s1}
		i1L := mkskVec3{cx - hw, cy + innerR*c1, cz + innerR*s1}

		// Outer tread
		rimB.AddQuad(o0R, o0L, o1L, o1R, 1, 0, 0, 1)
		// Inner rim face
		rimB.AddQuad(i0L, i0R, i1R, i1L, 1, 0, 0, 1)
		// +X side wall
		rimB.AddQuad(i0R, o0R, o1R, i1R, 0, 0, 1, 1)
		// -X side wall
		rimB.AddQuad(o0L, i0L, i1L, o1L, 0, 0, 1, 1)
	}

	// Hub
	hubB.AddCylinderX(cx-width*0.8, cx+width*0.8, cy, cz, math.Min(0.055, radius*0.22), 12, true)

	// Spokes
	spokeT := math.Max(0.014, width*0.32)
	for s := 0; s < spokes; s++ {
		ang := 2 * math.Pi * float64(s) / float64(spokes)
		p0 := mkskVec3{cx, cy, cz}
		p1 := mkskVec3{cx, cy + (innerR+0.005)*math.Cos(ang), cz + (innerR+0.005)*math.Sin(ang)}
		hubB.AddOrientedBox(p0, p1, spokeT, spokeT, mkskVec3{1, 0, 0})
	}
}

// mkskAddCatenaryCable adds a draped cylindrical cable between p0 and p1 with downward sag.
func (b *mkskBuilder) addCatenaryCable(p0, p1 mkskVec3, sag, radius float64, segs, radialSegs int) {
	if segs < 2 || radialSegs < 3 || radius <= 0 {
		return
	}
	pts := make([]mkskVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		p := p0.Scale(1 - t).Add(p1.Scale(t))
		p.y -= 4.0 * sag * t * (1 - t)
		pts[i] = p
	}
	for i := 0; i < segs; i++ {
		a, c := pts[i], pts[i+1]
		dir := c.Sub(a)
		if dir.Length() < 1e-8 {
			continue
		}
		fwd := dir.Norm()
		ref := mkskVec3{0, 1, 0}
		if math.Abs(fwd.y) > 0.9 {
			ref = mkskVec3{1, 0, 0}
		}
		right := fwd.Cross(ref).Norm()
		up := right.Cross(fwd).Norm()

		v0 := float64(i) / float64(segs)
		v1 := float64(i+1) / float64(segs)
		for j := 0; j < radialSegs; j++ {
			a0 := 2 * math.Pi * float64(j) / float64(radialSegs)
			a1 := 2 * math.Pi * float64(j+1) / float64(radialSegs)
			n0 := right.Scale(math.Cos(a0)).Add(up.Scale(math.Sin(a0))).Norm()
			n1 := right.Scale(math.Cos(a1)).Add(up.Scale(math.Sin(a1))).Norm()

			p00 := a.Add(n0.Scale(radius))
			p10 := a.Add(n1.Scale(radius))
			p11 := c.Add(n1.Scale(radius))
			p01 := c.Add(n0.Scale(radius))

			u0 := float64(j) / float64(radialSegs)
			u1 := float64(j+1) / float64(radialSegs)

			i00 := b.AddVertex(p00, n0, u0, v0)
			i10 := b.AddVertex(p10, n1, u1, v0)
			i11 := b.AddVertex(p11, n1, u1, v1)
			i01 := b.AddVertex(p01, n0, u0, v1)
			b.AddTri(i00, i11, i10)
			b.AddTri(i00, i01, i11)
		}
	}
}

// mkskAddStool places a grounded customer stool at (cx, cz) with seat top at height seatH.
func mkskAddStool(seatB, frameB *mkskBuilder, cx, cz, seatH float64) {
	seatR := 0.165
	seatT := 0.045
	legTopY := seatH - seatT
	legSpreadBot := 0.16
	legSpreadTop := 0.11

	// Round seat cushion/plank
	seatB.AddCylinderY(cx, legTopY, cz, seatR, seatR*0.97, seatT, 16, true, true)

	// 4 splayed legs touching Y = 0
	for i := 0; i < 4; i++ {
		ang := math.Pi/4 + float64(i)*math.Pi/2
		c, s := math.Cos(ang), math.Sin(ang)
		pBot := mkskVec3{cx + legSpreadBot*c, 0, cz + legSpreadBot*s}
		pTop := mkskVec3{cx + legSpreadTop*c, legTopY + 0.005, cz + legSpreadTop*s}
		frameB.AddOrientedBox(pBot, pTop, 0.032, 0.032, mkskVec3{1, 0, 0})
	}

	// Footrest stretcher ring bars at 35% height
	rungY := seatH * 0.34
	rungR := legSpreadBot + (legSpreadTop-legSpreadBot)*0.34
	for i := 0; i < 4; i++ {
		a0 := math.Pi/4 + float64(i)*math.Pi/2
		a1 := math.Pi/4 + float64(i+1)*math.Pi/2
		p0 := mkskVec3{cx + rungR*math.Cos(a0), rungY, cz + rungR*math.Sin(a0)}
		p1 := mkskVec3{cx + rungR*math.Cos(a1), rungY, cz + rungR*math.Sin(a1)}
		frameB.AddOrientedBox(p0, p1, 0.022, 0.022, mkskVec3{0, 1, 0})
	}
}

// mkskAddFrontStools places 2 or 3 customer stools neatly spaced along the front counter (+Z).
func mkskAddFrontStools(seatB, frameB *mkskBuilder, width, counterFrontZ, counterH float64) {
	count := 3
	if width < 1.9 {
		count = 2
	}
	seatH := math.Min(0.56, counterH*0.64)
	if seatH < 0.42 {
		seatH = 0.42
	}
	stoolZ := counterFrontZ + 0.30
	span := width * 0.62
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		sx := -span*0.5 + span*t
		mkskAddStool(seatB, frameB, sx, stoolZ, seatH)
	}
}

type mkskParts struct {
	body   *mkskBuilder
	awning *mkskBuilder
	trim   *mkskBuilder
	glass  *mkskBuilder
	glow   *mkskBuilder
}

func mkskBuildYatai(p mkskParts, o mkskResolvedOpts) {
	w, d, h := o.width, o.depth, o.height
	hw, hd := w*0.5, d*0.5

	wheelR := math.Min(0.36, h*0.16)
	chassisY := wheelR * 0.85
	counterY := math.Min(0.86, h*0.37)
	eaveY := h * 0.78
	ridgeY := h

	// Twin spoked wooden wheels on left/right sides grounded at Y = 0
	wheelX := hw - 0.14
	wheelZ := -hd * 0.05
	mkskAddWheelX(p.trim, p.body, -wheelX, wheelR, wheelZ, wheelR, 0.045, 0.06, 10)
	mkskAddWheelX(p.trim, p.body, wheelX, wheelR, wheelZ, wheelR, 0.045, 0.06, 10)
	// Axle beam
	p.trim.AddCylinderX(-wheelX-0.05, wheelX+0.05, wheelR, wheelZ, 0.032, 10, true)

	// 4 wooden stabilizer legs reaching Y = 0
	postSize := 0.075
	insetX := hw - 0.24
	insetZ := hd - 0.18
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.body.AddBoxY(sx*insetX, 0, sz*insetZ, postSize, eaveY, postSize)
		}
	}

	// Lower paneled cart body box (raised above wheel axle)
	cartW := w - 0.42
	cartD := d - 0.30
	cartH := counterY - chassisY
	p.body.AddBoxY(0, chassisY, 0, cartW, cartH, cartD)

	// Horizontal wooden plank trim bands on front and sides
	for i := 0; i < 3; i++ {
		bandY := chassisY + cartH*(0.22+0.28*float64(i))
		p.trim.AddBox(0, bandY, cartD*0.5+0.012, cartW+0.02, 0.035, 0.024)
	}

	// Wrap-around hinoki wood serving counter (+Z front and +-X sides)
	counterThick := 0.065
	frontOverhang := 0.26
	sideOverhang := 0.18
	// Front main counter plank
	p.trim.AddBoxY(0, counterY, cartD*0.5+frontOverhang*0.35, cartW+sideOverhang*2, counterThick, frontOverhang+0.20)
	// Left & right wing counters
	for _, sx := range []float64{-1, 1} {
		p.trim.AddBoxY(sx*(cartW*0.5+sideOverhang*0.35), counterY, 0, sideOverhang+0.16, counterThick, cartD+0.06)
	}
	// Rear prep counter lip
	p.trim.AddBoxY(0, counterY, -cartD*0.5+0.12, cartW-0.06, counterThick*0.8, 0.24)

	// Countertop ramen pot & wooden condiment box accents
	p.trim.AddCylinderY(-cartW*0.18, counterY+counterThick, -0.05, 0.14, 0.15, 0.16, 14, true, true)
	p.body.AddBoxY(cartW*0.22, counterY+counterThick, cartD*0.5-0.04, 0.22, 0.10, 0.12)

	// Push handles extending backward (-Z)
	for _, sx := range []float64{-1, 1} {
		p.trim.AddOrientedBox(
			mkskVec3{sx * (insetX - 0.04), chassisY + cartH*0.65, -cartD * 0.5},
			mkskVec3{sx * (insetX - 0.04), chassisY + cartH*0.72, -hd - 0.28},
			0.045, 0.045, mkskVec3{0, 1, 0},
		)
	}

	// Pitched gable roof with overhanging eaves
	roofW := w + 0.36
	roofD := d + 0.50
	roofOverZ := roofD * 0.5
	roofThick := 0.06
	// Front roof slope (from ridge down to +Z eave)
	p.body.AddOrientedBox(
		mkskVec3{0, ridgeY - 0.03, 0},
		mkskVec3{0, eaveY - 0.02, roofOverZ},
		roofW, roofThick, mkskVec3{0, 1, 0},
	)
	// Rear roof slope (from ridge down to -Z eave)
	p.body.AddOrientedBox(
		mkskVec3{0, ridgeY - 0.03, 0},
		mkskVec3{0, eaveY - 0.02, -roofOverZ},
		roofW, roofThick, mkskVec3{0, 1, 0},
	)
	// Ridge beam
	p.trim.AddBox(0, ridgeY, 0, roofW+0.06, 0.08, 0.09)
	// Front & rear fascia boards
	p.trim.AddBox(0, eaveY-0.02, roofOverZ, roofW+0.04, 0.07, 0.04)
	p.trim.AddBox(0, eaveY-0.02, -roofOverZ, roofW+0.04, 0.07, 0.04)

	// Hanging bamboo rod & noren fabric curtains across front (+Z)
	norenZ := hd + 0.08
	norenTopY := eaveY - 0.06
	p.trim.AddCylinderX(-hw-0.06, hw+0.06, norenTopY, norenZ, 0.018, 10, true)

	panels := 4
	if w >= 2.6 {
		panels = 5
	}
	norenSpan := w - 0.16
	gap := 0.035
	panelW := (norenSpan - gap*float64(panels-1)) / float64(panels)
	norenH := math.Min(0.46, (eaveY-counterY)*0.40)
	for i := 0; i < panels; i++ {
		px := -norenSpan*0.5 + panelW*0.5 + float64(i)*(panelW+gap)
		// Slightly billowing hanging curtain flap
		p.awning.AddOrientedBox(
			mkskVec3{px, norenTopY, norenZ},
			mkskVec3{px, norenTopY - norenH, norenZ + 0.028},
			panelW, 0.016, mkskVec3{0, 0, 1},
		)
	}

	// Twin hanging red paper lanterns (chochin) at front left & right eaves
	lanternY := eaveY - 0.42
	lanternZ := roofOverZ - 0.06
	lanternR := math.Min(0.13, w*0.055)
	lanternH := lanternR * 2.2
	chochinProfile := [][2]float64{
		{lanternR * 0.42, 0.00},
		{lanternR * 0.88, lanternH * 0.18},
		{lanternR * 1.00, lanternH * 0.40},
		{lanternR * 0.94, lanternH * 0.50},
		{lanternR * 1.00, lanternH * 0.60},
		{lanternR * 0.88, lanternH * 0.82},
		{lanternR * 0.42, lanternH},
	}
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw + 0.06)
		// Hanging cord
		p.trim.AddCylinderY(lx, lanternY+lanternH, lanternZ, 0.007, 0.007, eaveY-0.03-(lanternY+lanternH), 6, false, false)
		// Top & bottom black caps
		p.trim.AddCylinderY(lx, lanternY-0.022, lanternZ, lanternR*0.46, lanternR*0.46, 0.024, 12, true, true)
		p.trim.AddCylinderY(lx, lanternY+lanternH-0.002, lanternZ, lanternR*0.46, lanternR*0.46, 0.024, 12, true, true)
		// Ribbed paper lantern body
		p.glow.AddLathe(lx, lanternY, lanternZ, chochinProfile, 14)
	}

	// Warm interior hanging bulb beneath the ridge
	bulbY := eaveY + (ridgeY-eaveY)*0.30
	p.trim.AddCylinderY(0, bulbY+0.06, 0, 0.008, 0.008, ridgeY-0.08-(bulbY+0.06), 6, false, false)
	p.glow.AddLathe(0, bulbY, 0, [][2]float64{
		{0.01, 0.00},
		{0.055, 0.025},
		{0.055, 0.055},
		{0.025, 0.08},
	}, 10)

	// Optional front customer stools
	if o.stools {
		mkskAddFrontStools(p.trim, p.body, w, cartD*0.5+frontOverhang*0.85, counterY+counterThick)
	}
}

func mkskBuildNewsstand(p mkskParts, o mkskResolvedOpts) {
	w, d, h := o.width, o.depth, o.height
	radius := math.Min(w, d) * 0.48
	angleOff := math.Pi / 8.0 // flat face aligned with +Z

	plinthH := 0.14
	counterY := math.Min(0.92, h*0.30)
	eaveY := h * 0.64
	friezeTopY := h * 0.76
	domeTopY := h * 0.93

	// Octagonal plinth base grounded at Y = 0
	p.trim.AddPolyPrism(0, 0, 0, radius*1.06, radius*1.04, plinthH, 8, angleOff, true, true)

	// Lower octagonal cast-iron wainscot body
	p.body.AddPolyPrism(0, plinthH, 0, radius*0.96, radius*0.96, counterY-plinthH, 8, angleOff, false, true)

	// Wrap-around octagonal display counter ledge
	counterThick := 0.07
	p.trim.AddPolyPrism(0, counterY, 0, radius*1.12, radius*1.14, counterThick, 8, angleOff, true, true)

	// 8 corner cast-iron pilasters rising from plinth to eave
	pilasterR := math.Max(0.055, radius*0.065)
	for i := 0; i < 8; i++ {
		ang := angleOff + 2*math.Pi*float64(i)/8.0
		px := radius * 0.97 * math.Cos(ang)
		pz := radius * 0.97 * math.Sin(ang)
		p.body.AddCylinderY(px, plinthH, pz, pilasterR, pilasterR*0.92, eaveY-plinthH, 8, false, true)
	}

	// Upper octagonal glass display windows (recessed behind pilasters, open on front +Z serving side)
	winH := eaveY - (counterY + counterThick) - 0.06
	winY0 := counterY + counterThick + 0.02
	for i := 0; i < 8; i++ {
		a0 := angleOff + 2*math.Pi*float64(i)/8.0
		a1 := angleOff + 2*math.Pi*float64(i+1)/8.0
		midA := (a0 + a1) * 0.5
		// Leave front (+Z) face open as the vendor serving window
		if math.Sin(midA) > 0.85 {
			continue
		}
		rGlass := radius * 0.91
		p00 := mkskVec3{rGlass * math.Cos(a0), winY0, rGlass * math.Sin(a0)}
		p10 := mkskVec3{rGlass * math.Cos(a1), winY0, rGlass * math.Sin(a1)}
		p11 := mkskVec3{rGlass * math.Cos(a1), winY0 + winH, rGlass * math.Sin(a1)}
		p01 := mkskVec3{rGlass * math.Cos(a0), winY0 + winH, rGlass * math.Sin(a0)}
		p.glass.AddQuad(p00, p01, p11, p10, 0, 0, 1, 1)
	}

	// Ornate projecting cornice collar
	p.body.AddPolyPrism(0, eaveY, 0, radius*1.04, radius*1.16, 0.10, 8, angleOff, true, true)

	// Backlit advertisement header frieze panels around the octagon (exact [0,1]^2 UV per panel)
	friezeY0 := eaveY + 0.10
	friezeH := friezeTopY - friezeY0
	// Inner structural drum behind ad panels
	p.trim.AddPolyPrism(0, friezeY0, 0, radius*1.02, radius*1.02, friezeH, 8, angleOff, false, true)
	// Outer glowing backlit ad faces
	rAd := radius * 1.07
	for i := 0; i < 8; i++ {
		a0 := angleOff + 2*math.Pi*float64(i)/8.0
		a1 := angleOff + 2*math.Pi*float64(i+1)/8.0
		// Inset slightly from corners so cast-iron frame shows between panels
		da := (a1 - a0) * 0.08
		aa0, aa1 := a0+da, a1-da
		p00 := mkskVec3{rAd * math.Cos(aa0), friezeY0 + 0.03, rAd * math.Sin(aa0)}
		p10 := mkskVec3{rAd * math.Cos(aa1), friezeY0 + 0.03, rAd * math.Sin(aa1)}
		p11 := mkskVec3{rAd * math.Cos(aa1), friezeTopY - 0.03, rAd * math.Sin(aa1)}
		p01 := mkskVec3{rAd * math.Cos(aa0), friezeTopY - 0.03, rAd * math.Sin(aa0)}
		p.glow.AddQuad(p00, p01, p11, p10, 0, 0, 1, 1)
	}
	// Upper frieze crown molding
	p.trim.AddPolyPrism(0, friezeTopY, 0, radius*1.14, radius*1.08, 0.07, 8, angleOff, true, true)

	// Sculpted Parisian domed cupola roof
	domeBaseY := friezeTopY + 0.07
	domeH := domeTopY - domeBaseY
	cupolaProfile := [][2]float64{
		{radius * 1.12, 0.00},
		{radius * 1.04, domeH * 0.18},
		{radius * 0.88, domeH * 0.45},
		{radius * 0.62, domeH * 0.72},
		{radius * 0.30, domeH * 0.92},
		{radius * 0.14, domeH},
	}
	p.awning.AddLathe(0, domeBaseY, 0, cupolaProfile, 16)

	// Turned cast-iron finial spire at apex
	finialH := h - domeTopY
	p.trim.AddLathe(0, domeTopY, 0, [][2]float64{
		{radius * 0.15, 0.00},
		{radius * 0.07, finialH * 0.25},
		{radius * 0.11, finialH * 0.45},
		{radius * 0.05, finialH * 0.68},
		{0.012, finialH},
	}, 12)

	if o.stools {
		mkskAddFrontStools(p.trim, p.body, w*0.85, radius*1.14, counterY+counterThick)
	}
}

func mkskBuildTicket(p mkskParts, o mkskResolvedOpts) {
	w, d, h := o.width, o.depth, o.height
	hw, hd := w*0.5, d*0.5

	plinthH := 0.12
	counterY := math.Min(1.00, h*0.37)
	corniceY := h * 0.78
	marqueeTopY := h * 0.94

	// Stepped base plinth grounded at Y = 0
	p.trim.AddBoxY(0, 0, 0, w+0.10, plinthH, d+0.10)

	// Lower booth body (wainscoting base)
	p.body.AddBoxY(0, plinthH, 0, w, counterY-plinthH, d)
	// Decorative recessed front waist panel trim
	p.trim.AddBox(0, plinthH+(counterY-plinthH)*0.5, hd+0.012, w*0.72, (counterY-plinthH)*0.64, 0.024)

	// Side and back walls above counter
	wallT := 0.10
	upperH := corniceY - counterY
	// Back wall
	p.body.AddBoxY(0, counterY, -hd+wallT*0.5, w, upperH, wallT)
	// Left & right walls
	p.body.AddBoxY(-hw+wallT*0.5, counterY, 0, wallT, upperH, d)
	p.body.AddBoxY(hw-wallT*0.5, counterY, 0, wallT, upperH, d)

	// Front corner pilasters flanking arched window
	pilW := math.Max(0.14, w*0.14)
	p.body.AddBoxY(-hw+pilW*0.5, counterY, hd-wallT*0.5, pilW, upperH, wallT)
	p.body.AddBoxY(hw-pilW*0.5, counterY, hd-wallT*0.5, pilW, upperH, wallT)

	// Front arched glass window opening
	winW := w - pilW*2
	archR := winW * 0.5
	archSpringY := corniceY - archR - 0.08
	if archSpringY < counterY+0.25 {
		archSpringY = counterY + upperH*0.55
		archR = math.Min(archR, corniceY-archSpringY-0.06)
	}
	// Header spandrel above the arch
	p.body.AddBoxY(0, archSpringY+archR, hd-wallT*0.5, winW, corniceY-(archSpringY+archR), wallT)

	// Arched window glass pane (rectangular lower glass + semicircular arch fan)
	glassZ := hd - wallT*0.45
	p.glass.AddQuad(
		mkskVec3{-winW * 0.5, counterY + 0.06, glassZ},
		mkskVec3{winW * 0.5, counterY + 0.06, glassZ},
		mkskVec3{winW * 0.5, archSpringY, glassZ},
		mkskVec3{-winW * 0.5, archSpringY, glassZ},
		0, 0, 1, 1,
	)
	archSegs := 14
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		// Glass fan segment (CCW facing +Z)
		cCenter := p.glass.AddVertex(mkskVec3{0, archSpringY, glassZ}, mkskVec3{0, 0, 1}, 0.5, 0)
		v0 := p.glass.AddVertex(mkskVec3{archR * math.Cos(a0), archSpringY + archR*math.Sin(a0), glassZ}, mkskVec3{0, 0, 1}, 0.5+0.5*math.Cos(a0), math.Sin(a0))
		v1 := p.glass.AddVertex(mkskVec3{archR * math.Cos(a1), archSpringY + archR*math.Sin(a1), glassZ}, mkskVec3{0, 0, 1}, 0.5+0.5*math.Cos(a1), math.Sin(a1))
		p.glass.AddTri(cCenter, v0, v1)

		// Brass arch surround frame segment
		p0 := mkskVec3{archR * math.Cos(a0), archSpringY + archR*math.Sin(a0), glassZ + 0.015}
		p1 := mkskVec3{archR * math.Cos(a1), archSpringY + archR*math.Sin(a1), glassZ + 0.015}
		p.trim.AddOrientedBox(p0, p1, 0.038, 0.042, mkskVec3{0, 0, 1})
	}

	// Circular brass speaking grille mounted on front glass
	grilleY := counterY + 0.42
	grilleR := math.Min(0.11, winW*0.14)
	grilleSegs := 12
	for i := 0; i < grilleSegs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(grilleSegs)
		a1 := 2 * math.Pi * float64(i+1) / float64(grilleSegs)
		p0 := mkskVec3{grilleR * math.Cos(a0), grilleY + grilleR*math.Sin(a0), glassZ + 0.022}
		p1 := mkskVec3{grilleR * math.Cos(a1), grilleY + grilleR*math.Sin(a1), glassZ + 0.022}
		p.trim.AddOrientedBox(p0, p1, 0.018, 0.022, mkskVec3{0, 0, 1})
	}
	// Horizontal brass grille bars
	for _, dy := range []float64{-0.45, 0.0, 0.45} {
		by := grilleY + dy*grilleR
		bw := grilleR * math.Sqrt(math.Max(0.05, 1-dy*dy)) * 1.9
		p.trim.AddBox(0, by, glassZ+0.022, bw, 0.014, 0.018)
	}

	// Projecting front counter ledge + corbel brackets + ticket pass tray
	ledgeD := 0.24
	ledgeThick := 0.06
	p.trim.AddBoxY(0, counterY, hd+ledgeD*0.42, w+0.12, ledgeThick, ledgeD)
	for _, sx := range []float64{-1, 1} {
		p.body.AddOrientedBox(
			mkskVec3{sx * (hw - 0.14), counterY - 0.16, hd},
			mkskVec3{sx * (hw - 0.14), counterY, hd + ledgeD*0.72},
			0.06, 0.05, mkskVec3{0, 1, 0},
		)
	}
	// Ticket pass slot tray
	p.trim.AddBox(0, counterY+ledgeThick+0.012, hd+0.03, math.Min(0.32, winW*0.42), 0.024, 0.14)

	// Interior desk shelf & warm ceiling bulb
	p.trim.AddBoxY(0, counterY-0.02, 0, w-wallT*2.2, 0.04, d-wallT*2.2)
	p.glow.AddCylinderY(0, corniceY-0.14, 0, 0.06, 0.04, 0.08, 10, true, true)

	// Cornice collar
	p.body.AddBoxY(0, corniceY, 0, w+0.16, 0.08, d+0.16)

	// Glowing vintage marquee header box atop front cornice with exact [0, 1]^2 UV front panel
	marqueeY0 := corniceY + 0.08
	marqueeH := marqueeTopY - marqueeY0
	marqueeW := w + 0.22
	marqueeD := d + 0.24
	p.body.AddBoxY(0, marqueeY0, 0.04, marqueeW, marqueeH, marqueeD)

	// Brass marquee border bars
	p.trim.AddBox(0, marqueeY0+0.02, marqueeD*0.5+0.05, marqueeW+0.04, 0.035, 0.03)
	p.trim.AddBox(0, marqueeTopY-0.02, marqueeD*0.5+0.05, marqueeW+0.04, 0.035, 0.03)

	// Glowing marquee sign front panel (exact [0, 1]^2 UV!)
	signW := marqueeW - 0.12
	signH := marqueeH - 0.10
	signZ := marqueeD*0.5 + 0.055
	p.glow.AddQuad(
		mkskVec3{-signW * 0.5, marqueeY0 + 0.05, signZ},
		mkskVec3{signW * 0.5, marqueeY0 + 0.05, signZ},
		mkskVec3{signW * 0.5, marqueeY0 + 0.05 + signH, signZ},
		mkskVec3{-signW * 0.5, marqueeY0 + 0.05 + signH, signZ},
		0, 0, 1, 1,
	)

	// Stepped low cap roof above marquee
	capH := h - marqueeTopY
	p.awning.AddBoxY(0, marqueeTopY, 0, w+0.06, capH*0.55, d+0.06)
	p.awning.AddBoxY(0, marqueeTopY+capH*0.55, 0, w*0.72, capH*0.45, d*0.72)

	if o.stools {
		mkskAddFrontStools(p.trim, p.body, w, hd+ledgeD*0.92, counterY+ledgeThick)
	}
}

func mkskBuildFoodcart(p mkskParts, o mkskResolvedOpts) {
	w, d, h := o.width, o.depth, o.height
	hw, hd := w*0.5, d*0.5

	wheelR := math.Min(0.32, h*0.14)
	cartBotY := wheelR * 0.78
	counterY := math.Min(0.92, h*0.38)
	cartH := counterY - cartBotY

	// Two bicycle/rubber spoked wheels on left & right sides touching Y = 0
	wheelX := hw - 0.10
	mkskAddWheelX(p.trim, p.body, -wheelX, wheelR, 0, wheelR, 0.04, 0.055, 12)
	mkskAddWheelX(p.trim, p.body, wheelX, wheelR, 0, wheelR, 0.04, 0.055, 12)
	// Undercarriage axle
	p.trim.AddCylinderX(-wheelX-0.04, wheelX+0.04, wheelR, 0, 0.024, 10, true)

	// Stabilizer legs with foot pads reaching Y = 0
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.26)
		lz := hd * 0.65
		p.trim.AddCylinderY(lx, 0.02, lz, 0.020, 0.020, cartBotY-0.02, 8, false, false)
		p.trim.AddCylinderY(lx, 0, lz, 0.042, 0.036, 0.024, 10, true, true)
	}

	// Compact enameled cart body
	bodyW := w - 0.30
	bodyD := d - 0.14
	p.body.AddBoxY(0, cartBotY, 0, bodyW, cartH, bodyD)

	// Side trim bumper rails
	p.trim.AddBox(0, cartBotY+cartH*0.15, bodyD*0.5+0.015, bodyW+0.04, 0.04, 0.03)
	p.trim.AddBox(0, cartBotY+cartH*0.85, bodyD*0.5+0.015, bodyW+0.04, 0.04, 0.03)

	// Stainless steel serving counter top
	counterThick := 0.055
	p.trim.AddBoxY(0, counterY, 0, bodyW+0.12, counterThick, bodyD+0.16)

	// Recessed steam-table lid & condiment box on counter
	p.trim.AddBoxY(-bodyW*0.18, counterY+counterThick, -0.02, bodyW*0.38, 0.09, bodyD*0.52)
	p.body.AddBoxY(bodyW*0.24, counterY+counterThick, -0.04, bodyW*0.26, 0.11, bodyD*0.42)

	// Glass sneeze guard along front of counter
	sneezeH := 0.26
	sneezeZ := bodyD*0.5 + 0.02
	p.glass.AddQuad(
		mkskVec3{-bodyW * 0.44, counterY + counterThick, sneezeZ},
		mkskVec3{bodyW * 0.44, counterY + counterThick, sneezeZ},
		mkskVec3{bodyW * 0.44, counterY + counterThick + sneezeH, sneezeZ},
		mkskVec3{-bodyW * 0.44, counterY + counterThick + sneezeH, sneezeZ},
		0, 0, 1, 1,
	)
	for _, sx := range []float64{-1, 1} {
		p.trim.AddCylinderY(sx*bodyW*0.44, counterY+counterThick, sneezeZ, 0.012, 0.012, sneezeH+0.02, 8, false, true)
	}

	// Push handle extending from +X side
	handleX0 := bodyW*0.5 + 0.02
	handleX1 := hw + 0.26
	handleY := counterY + 0.06
	for _, sz := range []float64{-1, 1} {
		hz := sz * (bodyD * 0.34)
		p.trim.AddOrientedBox(
			mkskVec3{handleX0, counterY - 0.04, hz},
			mkskVec3{handleX1, handleY, hz},
			0.026, 0.026, mkskVec3{0, 1, 0},
		)
	}
	p.trim.AddOrientedBox(
		mkskVec3{handleX1, handleY, -bodyD * 0.38},
		mkskVec3{handleX1, handleY, bodyD * 0.38},
		0.030, 0.030, mkskVec3{1, 0, 0},
	)

	// Central umbrella pole rising to apex
	poleTopY := h - 0.04
	p.trim.AddCylinderY(0, counterY+counterThick, 0, 0.026, 0.022, poleTopY-(counterY+counterThick), 12, false, true)

	// Striped octagonal umbrella canopy (alternating awning & body panels)
	umbR := math.Max(w*0.64, d*0.95)
	umbEaveY := h * 0.78
	umbApexY := h
	valanceH := 0.14
	umbSegs := 8
	for i := 0; i < umbSegs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(umbSegs)
		a1 := 2 * math.Pi * float64(i+1) / float64(umbSegs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		target := p.awning
		if i%2 == 1 {
			target = p.body
		}
		apex := mkskVec3{0, umbApexY, 0}
		e0 := mkskVec3{umbR * c0, umbEaveY, umbR * s0}
		e1 := mkskVec3{umbR * c1, umbEaveY, umbR * s1}

		// Top face of sloped umbrella gore (outward normal pointing up & out)
		n := e1.Sub(apex).Cross(e0.Sub(apex)).Norm()
		ia := target.AddVertex(apex, n, 0.5, 1.0)
		i1 := target.AddVertex(e1, n, 1.0, 0.0)
		i0 := target.AddVertex(e0, n, 0.0, 0.0)
		target.AddTri(ia, i1, i0)

		// Underside of canopy so it is solid from below
		nUnder := n.Scale(-1)
		ua := target.AddVertex(apex.Add(mkskVec3{0, -0.015, 0}), nUnder, 0.5, 1.0)
		u0 := target.AddVertex(e0.Add(mkskVec3{0, -0.015, 0}), nUnder, 0.0, 0.0)
		u1 := target.AddVertex(e1.Add(mkskVec3{0, -0.015, 0}), nUnder, 1.0, 0.0)
		target.AddTri(ua, u0, u1)

		// Hanging valance skirt
		v0 := mkskVec3{umbR * c0, umbEaveY - valanceH, umbR * s0}
		v1 := mkskVec3{umbR * c1, umbEaveY - valanceH, umbR * s1}
		target.AddQuad(v0, e0, e1, v1, 0, 0, 1, 1)

		// Radial metal rib beneath canopy
		p.trim.AddOrientedBox(
			mkskVec3{0, umbEaveY - 0.12, 0},
			mkskVec3{umbR * 0.92 * c0, umbEaveY - 0.02, umbR * 0.92 * s0},
			0.016, 0.016, mkskVec3{0, 1, 0},
		)

		// Warm under-umbrella string bulbs on alternating ribs
		if i%2 == 0 {
			bx := umbR * 0.72 * c0
			bz := umbR * 0.72 * s0
			p.glow.AddLathe(bx, umbEaveY-0.11, bz, [][2]float64{
				{0.008, 0.00},
				{0.032, 0.02},
				{0.032, 0.048},
				{0.014, 0.068},
			}, 8)
		}
	}

	if o.stools {
		mkskAddFrontStools(p.trim, p.body, w, bodyD*0.5+0.12, counterY+counterThick)
	}
}

func mkskBuildCyberpunk(p mkskParts, o mkskResolvedOpts) {
	w, d, h := o.width, o.depth, o.height
	hw, hd := w*0.5, d*0.5

	plinthH := 0.14
	counterY := math.Min(0.95, h*0.37)
	roofY := h * 0.80
	wallT := 0.12

	// Armored base plinth grounded at Y = 0
	p.trim.AddBoxY(0, 0, 0, w+0.06, plinthH, d+0.06)

	// Lower kiosk front bulkhead + recessed kickplate
	p.body.AddBoxY(0, plinthH, 0, w, counterY-plinthH, d)
	p.trim.AddBox(0, plinthH+(counterY-plinthH)*0.5, hd+0.012, w*0.86, (counterY-plinthH)*0.55, 0.024)

	// Upper modular shell (back wall, left/right side bulkheads, roof deck)
	upperH := roofY - counterY
	p.body.AddBoxY(0, counterY, -hd+wallT*0.5, w, upperH, wallT)
	p.body.AddBoxY(-hw+wallT*0.5, counterY, 0, wallT, upperH, d)
	p.body.AddBoxY(hw-wallT*0.5, counterY, 0, wallT, upperH, d)
	p.body.AddBoxY(0, roofY, 0, w+0.16, 0.14, d+0.24)

	// Cantilevered metal serving counter + glowing under-counter LED strip
	counterThick := 0.07
	counterOverZ := 0.28
	p.trim.AddBoxY(0, counterY, hd+counterOverZ*0.36, w+0.08, counterThick, counterOverZ+0.18)
	p.glow.AddBox(0, counterY-0.018, hd+counterOverZ*0.62, w*0.88, 0.022, 0.024)

	// Rolled metal shutter hood across front opening
	shutterW := w - wallT*2
	shutterDrumY := roofY - 0.10
	p.awning.AddCylinderX(-shutterW*0.5, shutterW*0.5, shutterDrumY, hd+0.02, 0.11, 14, true)
	// Partially rolled corrugated metal slats hanging below drum
	slatCount := 4
	for i := 0; i < slatCount; i++ {
		sy := shutterDrumY - 0.11 - float64(i)*0.062
		p.awning.AddBox(0, sy, hd+0.01, shutterW, 0.052, 0.028)
	}
	// Side shutter guide rails
	for _, sx := range []float64{-1, 1} {
		p.trim.AddBoxY(sx*(hw-wallT-0.02), counterY+counterThick, hd+0.01, 0.04, roofY-(counterY+counterThick), 0.05)
	}

	// Interior menu display screen against back wall
	screenW := math.Min(1.2, shutterW*0.62)
	screenH := math.Min(0.46, upperH*0.42)
	screenY := counterY + upperH*0.54
	p.trim.AddBox(0, screenY, -hd+wallT+0.03, screenW+0.06, screenH+0.06, 0.04)
	p.glass.AddQuad(
		mkskVec3{-screenW * 0.5, screenY - screenH*0.5, -hd + wallT + 0.055},
		mkskVec3{screenW * 0.5, screenY - screenH*0.5, -hd + wallT + 0.055},
		mkskVec3{screenW * 0.5, screenY + screenH*0.5, -hd + wallT + 0.055},
		mkskVec3{-screenW * 0.5, screenY + screenH*0.5, -hd + wallT + 0.055},
		0, 0, 1, 1,
	)

	// Overhead neon signboard mounted on steel brackets atop roof (exact [0, 1]^2 UV front panel)
	signY0 := roofY + 0.18
	signH := h - signY0 - 0.04
	if signH < 0.24 {
		signH = 0.24
	}
	signW := w * 0.88
	signZ := hd + 0.14
	// Steel mounting struts
	for _, sx := range []float64{-1, 1} {
		p.trim.AddBoxY(sx*signW*0.36, roofY+0.12, signZ-0.05, 0.05, signH+0.06, 0.05)
	}
	// Sign backing box
	p.trim.AddBoxY(0, signY0, signZ-0.03, signW+0.08, signH+0.04, 0.07)
	// Front glowing neon sign face (exact [0, 1]^2 UV)
	p.glow.AddQuad(
		mkskVec3{-signW * 0.5, signY0 + 0.02, signZ + 0.01},
		mkskVec3{signW * 0.5, signY0 + 0.02, signZ + 0.01},
		mkskVec3{signW * 0.5, signY0 + 0.02 + signH, signZ + 0.01},
		mkskVec3{-signW * 0.5, signY0 + 0.02 + signH, signZ + 0.01},
		0, 0, 1, 1,
	)

	// Twin vertical neon tube bars flanking the front opening
	tubeY0 := counterY + 0.14
	tubeH := roofY - tubeY0 - 0.12
	for _, sx := range []float64{-1, 1} {
		tx := sx * (hw + 0.035)
		p.glow.AddCylinderY(tx, tubeY0, hd+0.03, 0.020, 0.020, tubeH, 10, true, true)
		// Top & bottom brackets
		p.trim.AddBox(tx-sx*0.02, tubeY0, hd+0.03, 0.06, 0.03, 0.04)
		p.trim.AddBox(tx-sx*0.02, tubeY0+tubeH, hd+0.03, 0.06, 0.03, 0.04)
	}

	// Cantilevered vertical blade sign on +X side
	bladeX := hw + 0.22
	bladeY0 := counterY + 0.20
	bladeH := math.Min(0.95, upperH*0.85)
	p.trim.AddBox(hw+0.11, bladeY0+0.10, 0, 0.22, 0.035, 0.035)
	p.trim.AddBox(hw+0.11, bladeY0+bladeH-0.10, 0, 0.22, 0.035, 0.035)
	p.trim.AddBoxY(bladeX, bladeY0, 0, 0.04, bladeH, 0.24)
	p.glow.AddBoxY(bladeX, bladeY0+0.04, 0, 0.052, bladeH-0.08, 0.18)

	// Exterior AC / ventilation box on -X side
	acY := counterY + 0.16
	p.trim.AddBoxY(-hw-0.16, acY, -0.10, 0.30, 0.42, 0.56)

	// Hanging catenary conduit cables along roofline and side AC unit
	p.trim.addCatenaryCable(
		mkskVec3{-hw - 0.14, acY + 0.40, -0.10},
		mkskVec3{-hw + 0.02, roofY + 0.06, hd * 0.4},
		0.14, 0.018, 12, 8,
	)
	p.trim.addCatenaryCable(
		mkskVec3{-hw - 0.02, roofY + 0.04, hd + 0.08},
		mkskVec3{hw + 0.02, roofY + 0.04, hd + 0.08},
		0.12, 0.015, 14, 8,
	)
	p.trim.addCatenaryCable(
		mkskVec3{hw + 0.04, roofY + 0.02, -hd * 0.4},
		mkskVec3{bladeX, bladeY0 + bladeH - 0.06, 0},
		0.10, 0.014, 10, 8,
	)

	if o.stools {
		mkskAddFrontStools(p.trim, p.body, w, hd+counterOverZ*0.76, counterY+counterThick)
	}
}

// BuildMeshKiosk generates a procedural street-vendor kiosk or stall as a multi-material scenemodel.Built.
func BuildMeshKiosk(opts MeshKioskOptions) (*scenemodel.Built, MeshKioskReport, error) {
	o, err := mkskResolveOptions(opts)
	if err != nil {
		return nil, MeshKioskReport{}, err
	}

	parts := mkskParts{
		body:   &mkskBuilder{},
		awning: &mkskBuilder{},
		trim:   &mkskBuilder{},
		glass:  &mkskBuilder{},
		glow:   &mkskBuilder{},
	}

	switch o.style {
	case "yatai":
		mkskBuildYatai(parts, o)
	case "newsstand":
		mkskBuildNewsstand(parts, o)
	case "ticket":
		mkskBuildTicket(parts, o)
	case "foodcart":
		mkskBuildFoodcart(parts, o)
	case "cyberpunk":
		mkskBuildCyberpunk(parts, o)
	}

	// Ground strictly at Y = 0 if any tiny floating-point drift occurred.
	allBuilders := []*mkskBuilder{parts.body, parts.awning, parts.trim, parts.glass, parts.glow}
	minY := math.Inf(1)
	for _, b := range allBuilders {
		for _, pos := range b.pos {
			if float64(pos.Y) < minY {
				minY = float64(pos.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(minY)
		for _, b := range allBuilders {
			for i := range b.pos {
				b.pos[i].Y -= shift
			}
		}
	}

	type mkskSlot struct {
		name      string
		builder   *mkskBuilder
		color     math3d.Vec4
		roughness float64
		metallic  float64
		emissive  math3d.Vec3
	}

	var glowEmissive math3d.Vec3
	glowRough := 0.55
	if o.lit {
		glowEmissive = math3d.Vec3{
			X: o.glowColor.X * mkskEmissiveStrength,
			Y: o.glowColor.Y * mkskEmissiveStrength,
			Z: o.glowColor.Z * mkskEmissiveStrength,
		}
		glowRough = 0.25
	}

	slots := []mkskSlot{
		{
			name:      "body",
			builder:   parts.body,
			color:     o.bodyColor,
			roughness: o.defaults.bodyRough,
			metallic:  o.defaults.bodyMetal,
		},
		{
			name:      "awning",
			builder:   parts.awning,
			color:     o.awningColor,
			roughness: o.defaults.awningRough,
			metallic:  o.defaults.awningMetal,
		},
		{
			name:      "trim",
			builder:   parts.trim,
			color:     o.trimColor,
			roughness: o.defaults.trimRough,
			metallic:  o.defaults.trimMetal,
		},
		{
			name:      "glass",
			builder:   parts.glass,
			color:     o.glassColor,
			roughness: 0.12,
			metallic:  0.18,
		},
		{
			name:      "glow",
			builder:   parts.glow,
			color:     o.glowColor,
			roughness: glowRough,
			metallic:  0.0,
			emissive:  glowEmissive,
		},
	}

	var modelParts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.builder.Empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		for _, pos := range mesh.Positions {
			px, py, pz := float64(pos.X), float64(pos.Y), float64(pos.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.name,
				DoubleSided: sl.name == "glass", // seen from both sides
				BaseColor:   sl.color,
				Roughness:   float32(sl.roughness),
				Metallic:    float32(sl.metallic),
				Emissive:    sl.emissive,
			},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mkskCleanZero(bMin[axis])
		bMax[axis] = mkskCleanZero(bMax[axis])
	}

	nodeName := "kiosk_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshKioskReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	report := MeshKioskReport{
		Style:       o.style,
		Width:       o.width,
		Depth:       o.depth,
		Height:      o.height,
		Lit:         o.lit,
		Stools:      o.stools,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(modelParts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshKioskGLB generates a procedural kiosk asset and writes it atomically as a GLB file.
func WriteMeshKioskGLB(outPath string, opts MeshKioskOptions) (MeshKioskReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshKioskReport{}, fmt.Errorf("gen mesh kiosk: output path is required")
	}
	built, report, err := BuildMeshKiosk(opts)
	if err != nil {
		return MeshKioskReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshKioskReport{}, fmt.Errorf("gen mesh kiosk: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshKioskReport{}, err
	}
	if err := mkskWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshKioskReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mkskWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshkiosk-*.tmp")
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
