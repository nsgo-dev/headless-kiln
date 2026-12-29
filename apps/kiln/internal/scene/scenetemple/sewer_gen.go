package scenetemple

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural modular sewer presets for BuildSewer.
const (
	SewerTypeTunnelStraight = "tunnel-straight"
	SewerTypeTunnelCorner   = "tunnel-corner"
	SewerTypeTunnelJunction = "tunnel-junction"
	SewerTypeSluiceGate     = "sluice-gate"
	SewerTypeDrainGrate     = "drain-grate"
	SewerTypePipeCluster    = "pipe-cluster"
	SewerTypeManholeShaft   = "manhole-shaft"
	SewerTypeSewerCistern   = "sewer-cistern"
)

// Supported masonry/concrete styles for BuildSewer.
const (
	SewerStyleBrick        = "brick"
	SewerStyleConcrete     = "concrete"
	SewerStyleAncientStone = "ancient-stone"
)

// Supported channel liquid modes for BuildSewer.
const (
	SewerWaterMurky = "murky"
	SewerWaterSlime = "slime"
	SewerWaterDry   = "dry"
)

// Defaults for procedural sewer generation.
const (
	DefaultSewerType  = SewerTypeTunnelStraight
	DefaultSewerStyle = SewerStyleBrick
	DefaultSewerWater = SewerWaterMurky
	DefaultSewerSeed  = int64(1)
)

// SewerTypes returns all 8 supported modular sewer presets in canonical order.
func SewerTypes() []string {
	return []string{
		SewerTypeTunnelStraight,
		SewerTypeTunnelCorner,
		SewerTypeTunnelJunction,
		SewerTypeSluiceGate,
		SewerTypeDrainGrate,
		SewerTypePipeCluster,
		SewerTypeManholeShaft,
		SewerTypeSewerCistern,
	}
}

// SewerStyles returns all 3 supported sewer masonry/concrete styles in canonical order.
func SewerStyles() []string {
	return []string{
		SewerStyleBrick,
		SewerStyleConcrete,
		SewerStyleAncientStone,
	}
}

// SewerWaterModes returns all 3 supported sewer water modes in canonical order.
func SewerWaterModes() []string {
	return []string{
		SewerWaterMurky,
		SewerWaterSlime,
		SewerWaterDry,
	}
}

// SewerSpec configures procedural modular underground sewer, culvert, grate, and cistern generation.
// Generated pieces rest flush on Y = 0 with bottom-center pivot near (0, 0, 0).
type SewerSpec struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Water  string  `json:"water,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SewerStats summarizes a generated modular sewer asset.
type SewerStats struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Water       string         `json:"water"`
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

type sewerResolvedSpec struct {
	sewerType string
	style     string
	water     string
	width     float64
	depth     float64
	height    float64
	seed      int64
}

type sewerMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type sewerPalette struct {
	masonry  sewerMatDef
	trim     sewerMatDef
	walkway  sewerMatDef
	iron     sewerMatDef
	valveRed sewerMatDef
	brass    sewerMatDef
	water    sewerMatDef
}

func sewerDefaultDims(sewerType string) (w, d, h float64) {
	switch sewerType {
	case SewerTypeTunnelStraight:
		return 4.2, 4.0, 3.6
	case SewerTypeTunnelCorner:
		return 4.2, 4.2, 3.6
	case SewerTypeTunnelJunction:
		return 5.2, 5.2, 4.0
	case SewerTypeSluiceGate:
		return 4.2, 1.6, 3.8
	case SewerTypeDrainGrate:
		return 3.6, 2.2, 3.2
	case SewerTypePipeCluster:
		return 3.4, 1.4, 3.0
	case SewerTypeManholeShaft:
		return 2.6, 2.6, 4.6
	case SewerTypeSewerCistern:
		return 7.6, 7.2, 4.4
	default:
		return 4.2, 4.0, 3.6
	}
}

func sewerResolveSpec(spec SewerSpec) (sewerResolvedSpec, error) {
	st := strings.ToLower(strings.TrimSpace(spec.Type))
	if st == "" {
		st = DefaultSewerType
	}
	validType := false
	for _, t := range SewerTypes() {
		if st == t {
			validType = true
			break
		}
	}
	if !validType {
		return sewerResolvedSpec{}, fmt.Errorf("scene: unsupported sewer type %q (want one of: %s)", spec.Type, strings.Join(SewerTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultSewerStyle
	}
	validStyle := false
	for _, s := range SewerStyles() {
		if style == s {
			validStyle = true
			break
		}
	}
	if !validStyle {
		return sewerResolvedSpec{}, fmt.Errorf("scene: unsupported sewer style %q (want one of: %s)", spec.Style, strings.Join(SewerStyles(), ", "))
	}

	water := strings.ToLower(strings.TrimSpace(spec.Water))
	if water == "" {
		water = DefaultSewerWater
	}
	validWater := false
	for _, wm := range SewerWaterModes() {
		if water == wm {
			validWater = true
			break
		}
	}
	if !validWater {
		return sewerResolvedSpec{}, fmt.Errorf("scene: unsupported sewer water mode %q (want one of: %s)", spec.Water, strings.Join(SewerWaterModes(), ", "))
	}

	defW, defD, defH := sewerDefaultDims(st)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !sceneprop.IsPositiveFinite(w) {
		return sewerResolvedSpec{}, fmt.Errorf("scene: sewer width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !sceneprop.IsPositiveFinite(d) {
		return sewerResolvedSpec{}, fmt.Errorf("scene: sewer depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !sceneprop.IsPositiveFinite(h) {
		return sewerResolvedSpec{}, fmt.Errorf("scene: sewer height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultSewerSeed
	}

	return sewerResolvedSpec{
		sewerType: st,
		style:     style,
		water:     water,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
	}, nil
}

func sewerHexVec4(hex string) math3d.Vec4 {
	c, err := scenescatter.ParseCurveColor(hex)
	if err != nil {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}
	return c
}

func sewerResolvePalette(style, water string) sewerPalette {
	var pal sewerPalette
	switch style {
	case SewerStyleConcrete:
		pal.masonry = sewerMatDef{
			Color:     sewerHexVec4("#6c7270"),
			Roughness: 0.84,
			Metallic:  0.0,
		}
		pal.trim = sewerMatDef{
			Color:     sewerHexVec4("#505654"),
			Roughness: 0.72,
			Metallic:  0.02,
		}
		pal.walkway = sewerMatDef{
			Color:     sewerHexVec4("#5c6360"),
			Roughness: 0.68,
			Metallic:  0.0,
		}
	case SewerStyleAncientStone:
		pal.masonry = sewerMatDef{
			Color:     sewerHexVec4("#5d6255"),
			Roughness: 0.90,
			Metallic:  0.0,
		}
		pal.trim = sewerMatDef{
			Color:     sewerHexVec4("#444a3f"),
			Roughness: 0.78,
			Metallic:  0.02,
		}
		pal.walkway = sewerMatDef{
			Color:     sewerHexVec4("#4f544a"),
			Roughness: 0.74,
			Metallic:  0.0,
		}
	default: // brick
		pal.masonry = sewerMatDef{
			Color:     sewerHexVec4("#6d4537"),
			Roughness: 0.86,
			Metallic:  0.0,
		}
		pal.trim = sewerMatDef{
			Color:     sewerHexVec4("#52544f"),
			Roughness: 0.74,
			Metallic:  0.02,
		}
		pal.walkway = sewerMatDef{
			Color:     sewerHexVec4("#595b54"),
			Roughness: 0.70,
			Metallic:  0.0,
		}
	}

	pal.iron = sewerMatDef{
		Color:     sewerHexVec4("#332d29"),
		Roughness: 0.58,
		Metallic:  0.84,
	}
	pal.valveRed = sewerMatDef{
		Color:     sewerHexVec4("#8f2c22"),
		Roughness: 0.54,
		Metallic:  0.42,
	}
	pal.brass = sewerMatDef{
		Color:     sewerHexVec4("#9c8348"),
		Roughness: 0.42,
		Metallic:  0.86,
	}

	if water == SewerWaterSlime {
		pal.water = sewerMatDef{
			Color:     sewerHexVec4("#2ea63b"),
			Roughness: 0.16,
			Metallic:  0.04,
			Emissive:  math3d.Vec3{X: 0.18, Y: 0.88, Z: 0.16},
		}
	} else {
		pal.water = sewerMatDef{
			Color:     sewerHexVec4("#1e3124"),
			Roughness: 0.12,
			Metallic:  0.06,
		}
	}
	return pal
}

type sewerMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type sewerBuilders struct {
	masonry  sewerMeshBuilder
	trim     sewerMeshBuilder
	walkway  sewerMeshBuilder
	iron     sewerMeshBuilder
	valveRed sewerMeshBuilder
	brass    sewerMeshBuilder
	water    sewerMeshBuilder
}

func (b *sewerMeshBuilder) AddTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	n := math3d.Vec3{
		X: e1.Y*e2.Z - e1.Z*e2.Y,
		Y: e1.Z*e2.X - e1.X*e2.Z,
		Z: e1.X*e2.Y - e1.Y*e2.X,
	}
	nLen := float32(math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)))
	if nLen < 1e-7 {
		return
	}
	n.X /= nLen
	n.Y /= nLen
	n.Z /= nLen

	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, p0, p1, p2)
	b.Nrm = append(b.Nrm, n, n, n)
	b.Uv = append(b.Uv, uv0, uv1, uv2)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *sewerMeshBuilder) AddQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	n := math3d.Vec3{
		X: e1.Y*e2.Z - e1.Z*e2.Y,
		Y: e1.Z*e2.X - e1.X*e2.Z,
		Z: e1.X*e2.Y - e1.Y*e2.X,
	}
	nLen := float32(math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)))
	if nLen < 1e-7 {
		return
	}
	n.X /= nLen
	n.Y /= nLen
	n.Z /= nLen

	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, p0, p1, p2, p3)
	b.Nrm = append(b.Nrm, n, n, n, n)
	b.Uv = append(b.Uv, uv0, uv1, uv2, uv3)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *sewerMeshBuilder) addSmoothQuad(p0, p1, p2, p3, n0, n1, n2, n3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	c := math3d.Vec3{
		X: e1.Y*e2.Z - e1.Z*e2.Y,
		Y: e1.Z*e2.X - e1.X*e2.Z,
		Z: e1.X*e2.Y - e1.Y*e2.X,
	}
	if c.X*c.X+c.Y*c.Y+c.Z*c.Z < 1e-13 {
		return
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, p0, p1, p2, p3)
	b.Nrm = append(b.Nrm, sewerNormalize(n0), sewerNormalize(n1), sewerNormalize(n2), sewerNormalize(n3))
	b.Uv = append(b.Uv, uv0, uv1, uv2, uv3)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func sewerNormalize(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l < 1e-7 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
}

func sewerVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func sewerVec2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func (b *sewerMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-6 || y1 <= y0+1e-6 || z1 <= z0+1e-6 {
		return
	}
	dx := x1 - x0
	dy := y1 - y0
	dz := z1 - z0

	// +Z face
	b.AddQuad(
		sewerVec3(x0, y0, z1), sewerVec3(x1, y0, z1), sewerVec3(x1, y1, z1), sewerVec3(x0, y1, z1),
		sewerVec2(0, 0), sewerVec2(dx, 0), sewerVec2(dx, dy), sewerVec2(0, dy),
	)
	// -Z face
	b.AddQuad(
		sewerVec3(x1, y0, z0), sewerVec3(x0, y0, z0), sewerVec3(x0, y1, z0), sewerVec3(x1, y1, z0),
		sewerVec2(0, 0), sewerVec2(dx, 0), sewerVec2(dx, dy), sewerVec2(0, dy),
	)
	// +X face
	b.AddQuad(
		sewerVec3(x1, y0, z1), sewerVec3(x1, y0, z0), sewerVec3(x1, y1, z0), sewerVec3(x1, y1, z1),
		sewerVec2(0, 0), sewerVec2(dz, 0), sewerVec2(dz, dy), sewerVec2(0, dy),
	)
	// -X face
	b.AddQuad(
		sewerVec3(x0, y0, z0), sewerVec3(x0, y0, z1), sewerVec3(x0, y1, z1), sewerVec3(x0, y1, z0),
		sewerVec2(0, 0), sewerVec2(dz, 0), sewerVec2(dz, dy), sewerVec2(0, dy),
	)
	// +Y face
	b.AddQuad(
		sewerVec3(x0, y1, z1), sewerVec3(x1, y1, z1), sewerVec3(x1, y1, z0), sewerVec3(x0, y1, z0),
		sewerVec2(0, 0), sewerVec2(dx, 0), sewerVec2(dx, dz), sewerVec2(0, dz),
	)
	// -Y face
	b.AddQuad(
		sewerVec3(x0, y0, z0), sewerVec3(x1, y0, z0), sewerVec3(x1, y0, z1), sewerVec3(x0, y0, z1),
		sewerVec2(0, 0), sewerVec2(dx, 0), sewerVec2(dx, dz), sewerVec2(0, dz),
	)
}

func (b *sewerMeshBuilder) addYawBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	co, si := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return sewerVec3(cx+lx*co+lz*si, cy+ly, cz-lx*si+lz*co)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, sewerVec2(0, 0), sewerVec2(sx, 0), sewerVec2(sx, sy), sewerVec2(0, sy))
	b.AddQuad(p100, p000, p010, p110, sewerVec2(0, 0), sewerVec2(sx, 0), sewerVec2(sx, sy), sewerVec2(0, sy))
	b.AddQuad(p101, p100, p110, p111, sewerVec2(0, 0), sewerVec2(sz, 0), sewerVec2(sz, sy), sewerVec2(0, sy))
	b.AddQuad(p000, p001, p011, p010, sewerVec2(0, 0), sewerVec2(sz, 0), sewerVec2(sz, sy), sewerVec2(0, sy))
	b.AddQuad(p011, p111, p110, p010, sewerVec2(0, 0), sewerVec2(sx, 0), sewerVec2(sx, sz), sewerVec2(0, sz))
	b.AddQuad(p000, p100, p101, p001, sewerVec2(0, 0), sewerVec2(sx, 0), sewerVec2(sx, sz), sewerVec2(0, sz))
}

func (b *sewerMeshBuilder) AddCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 8
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v) perpendicular to axis.
	up := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	ux := up[1]*az - up[2]*ay
	uy := up[2]*ax - up[0]*az
	uz := up[0]*ay - up[1]*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(base [3]float64, r, theta float64) (math3d.Vec3, math3d.Vec3) {
		c, s := math.Cos(theta), math.Sin(theta)
		nx := c*ux + s*vx
		ny := c*uy + s*vy
		nz := c*uz + s*vz
		pt := sewerVec3(base[0]+nx*r, base[1]+ny*r, base[2]+nz*r)
		return pt, sewerVec3(nx, ny, nz)
	}

	circ := math.Pi * (r0 + r1)
	for i := range segs {
		t0 := 2 * math.Pi * float64(i) / float64(segs)
		t1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ

		a0, na0 := ringPt(p0, r0, t0)
		a1, na1 := ringPt(p0, r0, t1)
		b0, nb0 := ringPt(p1, r1, t0)
		b1, nb1 := ringPt(p1, r1, t1)

		b.addSmoothQuad(a0, a1, b1, b0, na0, na1, nb1, nb0,
			sewerVec2(u0, 0), sewerVec2(u1, 0), sewerVec2(u1, length), sewerVec2(u0, length))
	}

	if cap0 && r0 > 1e-6 {
		c0 := sewerVec3(p0[0], p0[1], p0[2])
		for i := range segs {
			t0 := 2 * math.Pi * float64(i) / float64(segs)
			t1 := 2 * math.Pi * float64(i+1) / float64(segs)
			a0, _ := ringPt(p0, r0, t0)
			a1, _ := ringPt(p0, r0, t1)
			b.AddTri(c0, a1, a0,
				sewerVec2(0.5, 0.5),
				sewerVec2(0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1)),
				sewerVec2(0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0)))
		}
	}
	if cap1 && r1 > 1e-6 {
		c1 := sewerVec3(p1[0], p1[1], p1[2])
		for i := range segs {
			t0 := 2 * math.Pi * float64(i) / float64(segs)
			t1 := 2 * math.Pi * float64(i+1) / float64(segs)
			b0, _ := ringPt(p1, r1, t0)
			b1, _ := ringPt(p1, r1, t1)
			b.AddTri(c1, b0, b1,
				sewerVec2(0.5, 0.5),
				sewerVec2(0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0)),
				sewerVec2(0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1)))
		}
	}
}

func (b *sewerMeshBuilder) AddTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	eval := func(u, v float64) (math3d.Vec3, math3d.Vec3) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lx, ly, lz := r*cu, minorR*sv, r*su
		nx, ny, nz := cv*cu, sv, cv*su
		switch axis {
		case 'x':
			return sewerVec3(cx+ly, cy+lx, cz+lz), sewerVec3(ny, nx, nz)
		case 'z':
			return sewerVec3(cx+lx, cy+lz, cz+ly), sewerVec3(nx, nz, ny)
		default: // 'y'
			return sewerVec3(cx+lx, cy+ly, cz+lz), sewerVec3(nx, ny, nz)
		}
	}
	for i := range majorSegs {
		u0 := 2 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float64(i) / float64(majorSegs)
		tu1 := float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			v0 := 2 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float64(j) / float64(minorSegs)
			tv1 := float64(j+1) / float64(minorSegs)

			p00, n00 := eval(u0, v0)
			p10, n10 := eval(u1, v0)
			p11, n11 := eval(u1, v1)
			p01, n01 := eval(u0, v1)
			b.addSmoothQuad(p00, p01, p11, p10, n00, n01, n11, n10,
				sewerVec2(tu0, tv0), sewerVec2(tu0, tv1), sewerVec2(tu1, tv1), sewerVec2(tu1, tv0))
		}
	}
}

// addArchZ extrudes a semicircular barrel-vault arch along Z from z0 to z1.
func (b *sewerMeshBuilder) addArchZ(cx, springY, z0, z1, innerR, outerR float64, segs int, capEnds bool) {
	if z1 <= z0+1e-6 || outerR <= innerR+1e-6 || segs < 4 {
		return
	}
	dz := z1 - z0
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0 := [2]float64{cx + innerR*c0, springY + innerR*s0}
		in1 := [2]float64{cx + innerR*c1, springY + innerR*s1}
		out0 := [2]float64{cx + outerR*c0, springY + outerR*s0}
		out1 := [2]float64{cx + outerR*c1, springY + outerR*s1}

		u0 := float64(i) / float64(segs) * math.Pi * innerR
		u1 := float64(i+1) / float64(segs) * math.Pi * innerR

		// Inner soffit (normals point inward toward arch center).
		b.addSmoothQuad(
			sewerVec3(in0[0], in0[1], z0),
			sewerVec3(in0[0], in0[1], z1),
			sewerVec3(in1[0], in1[1], z1),
			sewerVec3(in1[0], in1[1], z0),
			sewerVec3(-c0, -s0, 0),
			sewerVec3(-c0, -s0, 0),
			sewerVec3(-c1, -s1, 0),
			sewerVec3(-c1, -s1, 0),
			sewerVec2(u0, 0), sewerVec2(u0, dz), sewerVec2(u1, dz), sewerVec2(u1, 0),
		)

		// Outer extrados (normals point outward).
		b.addSmoothQuad(
			sewerVec3(out0[0], out0[1], z0),
			sewerVec3(out1[0], out1[1], z0),
			sewerVec3(out1[0], out1[1], z1),
			sewerVec3(out0[0], out0[1], z1),
			sewerVec3(c0, s0, 0),
			sewerVec3(c1, s1, 0),
			sewerVec3(c1, s1, 0),
			sewerVec3(c0, s0, 0),
			sewerVec2(u0, 0), sewerVec2(u1, 0), sewerVec2(u1, dz), sewerVec2(u0, dz),
		)

		if capEnds {
			// Front (+Z) cap.
			b.AddQuad(
				sewerVec3(in0[0], in0[1], z1),
				sewerVec3(out0[0], out0[1], z1),
				sewerVec3(out1[0], out1[1], z1),
				sewerVec3(in1[0], in1[1], z1),
				sewerVec2(in0[0], in0[1]), sewerVec2(out0[0], out0[1]),
				sewerVec2(out1[0], out1[1]), sewerVec2(in1[0], in1[1]),
			)
			// Back (-Z) cap.
			b.AddQuad(
				sewerVec3(out0[0], out0[1], z0),
				sewerVec3(in0[0], in0[1], z0),
				sewerVec3(in1[0], in1[1], z0),
				sewerVec3(out1[0], out1[1], z0),
				sewerVec2(out0[0], out0[1]), sewerVec2(in0[0], in0[1]),
				sewerVec2(in1[0], in1[1]), sewerVec2(out1[0], out1[1]),
			)
		}
	}
}

// addArchX extrudes a semicircular barrel-vault arch along X from x0 to x1.
func (b *sewerMeshBuilder) addArchX(cz, springY, x0, x1, innerR, outerR float64, segs int, capEnds bool) {
	if x1 <= x0+1e-6 || outerR <= innerR+1e-6 || segs < 4 {
		return
	}
	dx := x1 - x0
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0 := [2]float64{cz + innerR*c0, springY + innerR*s0}
		in1 := [2]float64{cz + innerR*c1, springY + innerR*s1}
		out0 := [2]float64{cz + outerR*c0, springY + outerR*s0}
		out1 := [2]float64{cz + outerR*c1, springY + outerR*s1}

		u0 := float64(i) / float64(segs) * math.Pi * innerR
		u1 := float64(i+1) / float64(segs) * math.Pi * innerR

		// Inner soffit.
		b.addSmoothQuad(
			sewerVec3(x0, in0[1], in0[0]),
			sewerVec3(x0, in1[1], in1[0]),
			sewerVec3(x1, in1[1], in1[0]),
			sewerVec3(x1, in0[1], in0[0]),
			sewerVec3(0, -s0, -c0),
			sewerVec3(0, -s1, -c1),
			sewerVec3(0, -s1, -c1),
			sewerVec3(0, -s0, -c0),
			sewerVec2(u0, 0), sewerVec2(u1, 0), sewerVec2(u1, dx), sewerVec2(u0, dx),
		)
		// Outer extrados.
		b.addSmoothQuad(
			sewerVec3(x0, out0[1], out0[0]),
			sewerVec3(x1, out0[1], out0[0]),
			sewerVec3(x1, out1[1], out1[0]),
			sewerVec3(x0, out1[1], out1[0]),
			sewerVec3(0, s0, c0),
			sewerVec3(0, s0, c0),
			sewerVec3(0, s1, c1),
			sewerVec3(0, s1, c1),
			sewerVec2(u0, 0), sewerVec2(u0, dx), sewerVec2(u1, dx), sewerVec2(u1, 0),
		)
		if capEnds {
			// +X cap.
			b.AddQuad(
				sewerVec3(x1, in0[1], in0[0]),
				sewerVec3(x1, in1[1], in1[0]),
				sewerVec3(x1, out1[1], out1[0]),
				sewerVec3(x1, out0[1], out0[0]),
				sewerVec2(in0[0], in0[1]), sewerVec2(in1[0], in1[1]),
				sewerVec2(out1[0], out1[1]), sewerVec2(out0[0], out0[1]),
			)
			// -X cap.
			b.AddQuad(
				sewerVec3(x0, out0[1], out0[0]),
				sewerVec3(x0, out1[1], out1[0]),
				sewerVec3(x0, in1[1], in1[0]),
				sewerVec3(x0, in0[1], in0[0]),
				sewerVec2(out0[0], out0[1]), sewerVec2(out1[0], out1[1]),
				sewerVec2(in1[0], in1[1]), sewerVec2(in0[0], in0[1]),
			)
		}
	}
}

// sewerAddVoussoirRibZ adds a segmented stone/brick rib arch with alternating protruding voussoirs and a keystone.
func sewerAddVoussoirRibZ(b *sewerMeshBuilder, cx, springY, zCenter, ribDepth, innerR, outerR float64, count int) {
	if count < 5 {
		count = 9
	}
	for i := range count {
		a0 := math.Pi * float64(i) / float64(count)
		a1 := math.Pi * float64(i+1) / float64(count)
		extraR := 0.0
		extraZ := 0.0
		if i == count/2 {
			// Keystone protrudes further in both radius and depth.
			extraR = 0.08
			extraZ = 0.04
		} else if i%2 == 1 {
			extraR = 0.025
		}
		rIn := innerR - 0.04
		rOut := outerR + extraR
		z0 := zCenter - (ribDepth+extraZ)*0.5
		z1 := zCenter + (ribDepth+extraZ)*0.5

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		in0 := [2]float64{cx + rIn*c0, springY + rIn*s0}
		in1 := [2]float64{cx + rIn*c1, springY + rIn*s1}
		out0 := [2]float64{cx + rOut*c0, springY + rOut*s0}
		out1 := [2]float64{cx + rOut*c1, springY + rOut*s1}

		dz := z1 - z0
		// Inner face.
		b.AddQuad(
			sewerVec3(in0[0], in0[1], z0), sewerVec3(in0[0], in0[1], z1),
			sewerVec3(in1[0], in1[1], z1), sewerVec3(in1[0], in1[1], z0),
			sewerVec2(0, 0), sewerVec2(0, dz), sewerVec2(0.3, dz), sewerVec2(0.3, 0),
		)
		// Outer face.
		b.AddQuad(
			sewerVec3(out0[0], out0[1], z0), sewerVec3(out1[0], out1[1], z0),
			sewerVec3(out1[0], out1[1], z1), sewerVec3(out0[0], out0[1], z1),
			sewerVec2(0, 0), sewerVec2(0.3, 0), sewerVec2(0.3, dz), sewerVec2(0, dz),
		)
		// +Z face.
		b.AddQuad(
			sewerVec3(in0[0], in0[1], z1), sewerVec3(out0[0], out0[1], z1),
			sewerVec3(out1[0], out1[1], z1), sewerVec3(in1[0], in1[1], z1),
			sewerVec2(0, 0), sewerVec2(rOut-rIn, 0), sewerVec2(rOut-rIn, 0.3), sewerVec2(0, 0.3),
		)
		// -Z face.
		b.AddQuad(
			sewerVec3(out0[0], out0[1], z0), sewerVec3(in0[0], in0[1], z0),
			sewerVec3(in1[0], in1[1], z0), sewerVec3(out1[0], out1[1], z0),
			sewerVec2(0, 0), sewerVec2(rOut-rIn, 0), sewerVec2(rOut-rIn, 0.3), sewerVec2(0, 0.3),
		)
		// Radial end faces.
		b.AddQuad(
			sewerVec3(in0[0], in0[1], z0), sewerVec3(out0[0], out0[1], z0),
			sewerVec3(out0[0], out0[1], z1), sewerVec3(in0[0], in0[1], z1),
			sewerVec2(0, 0), sewerVec2(rOut-rIn, 0), sewerVec2(rOut-rIn, dz), sewerVec2(0, dz),
		)
		b.AddQuad(
			sewerVec3(out1[0], out1[1], z0), sewerVec3(in1[0], in1[1], z0),
			sewerVec3(in1[0], in1[1], z1), sewerVec3(out1[0], out1[1], z1),
			sewerVec2(0, 0), sewerVec2(rOut-rIn, 0), sewerVec2(rOut-rIn, dz), sewerVec2(0, dz),
		)
	}
}

func sewerAddWaterSheet(b *sewerMeshBuilder, x0, x1, z0, z1, y float64, rng *rand.Rand) {
	if x1 <= x0+1e-4 || z1 <= z0+1e-4 {
		return
	}
	nx := max(4, int(math.Ceil((x1-x0)/0.45)))
	nz := max(4, int(math.Ceil((z1-z0)/0.45)))
	phase := rng.Float64() * 2 * math.Pi
	gridY := func(ix, iz int) float64 {
		if ix == 0 || ix == nx || iz == 0 || iz == nz {
			return y
		}
		x := x0 + (x1-x0)*float64(ix)/float64(nx)
		z := z0 + (z1-z0)*float64(iz)/float64(nz)
		return y + 0.012*math.Sin(x*4.2+phase)*math.Cos(z*3.6-phase*0.7)
	}
	for ix := range nx {
		xa := x0 + (x1-x0)*float64(ix)/float64(nx)
		xb := x0 + (x1-x0)*float64(ix+1)/float64(nx)
		for iz := range nz {
			za := z0 + (z1-z0)*float64(iz)/float64(nz)
			zb := z0 + (z1-z0)*float64(iz+1)/float64(nz)
			p00 := sewerVec3(xa, gridY(ix, iz), za)
			p10 := sewerVec3(xb, gridY(ix+1, iz), za)
			p11 := sewerVec3(xb, gridY(ix+1, iz+1), zb)
			p01 := sewerVec3(xa, gridY(ix, iz+1), zb)
			b.AddQuad(p01, p11, p10, p00,
				sewerVec2(xa, zb), sewerVec2(xb, zb), sewerVec2(xb, za), sewerVec2(xa, za))
		}
	}
}

// sewerBuildTunnelStraight builds a modular arched vaulted sewer tunnel segment.
func sewerBuildTunnelStraight(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	wallT := math.Min(0.36, w*0.10)
	innerHW := hw - wallT
	chanHW := math.Max(0.35, innerHW*0.44)
	baseY := 0.14
	walkY := math.Min(0.52, h*0.18)
	archOuterR := hw
	archInnerR := innerHW
	springY := math.Max(walkY+0.6, h-archOuterR)

	// Base foundation slab resting at y=0.
	sb.masonry.AddBox(-hw, 0, -hd, hw, baseY, hd)

	// Left and right maintenance walkways with stone curb edges.
	sb.walkway.AddBox(-innerHW, baseY, -hd, -chanHW, walkY, hd)
	sb.walkway.AddBox(chanHW, baseY, -hd, innerHW, walkY, hd)
	curbW := 0.14
	sb.trim.AddBox(-chanHW-curbW, walkY-0.06, -hd, -chanHW+0.02, walkY+0.05, hd)
	sb.trim.AddBox(chanHW-0.02, walkY-0.06, -hd, chanHW+curbW, walkY+0.05, hd)

	// Side walls from foundation to arch springline.
	sb.masonry.AddBox(-hw, baseY, -hd, -innerHW, springY, hd)
	sb.masonry.AddBox(innerHW, baseY, -hd, hw, springY, hd)

	// Lower damp stone plinth skirting along inner walls.
	sb.trim.AddBox(-innerHW, walkY, -hd, -innerHW+0.08, walkY+0.22, hd)
	sb.trim.AddBox(innerHW-0.08, walkY, -hd, innerHW, walkY+0.22, hd)

	// Barrel-vaulted ceiling arch.
	sb.masonry.addArchZ(0, springY, -hd, hd, archInnerR, archOuterR, 18, true)

	// Spaced brick/stone rib arches with pilasters and voussoirs.
	ribCount := max(2, int(math.Round(d/1.8))+1)
	ribDepth := 0.24
	for i := range ribCount {
		t := float64(i) / float64(ribCount-1)
		rz := -hd + ribDepth*0.5 + t*(d-ribDepth)
		sewerAddVoussoirRibZ(&sb.trim, 0, springY, rz, ribDepth, archInnerR, archOuterR+0.04, 11)
		// Side pilasters supporting each rib.
		sb.trim.AddBox(-innerHW-0.02, walkY, rz-ribDepth*0.55, -innerHW+0.12, springY+0.04, rz+ribDepth*0.55)
		sb.trim.AddBox(innerHW-0.12, walkY, rz-ribDepth*0.55, innerHW+0.02, springY+0.04, rz+ribDepth*0.55)
	}

	// Side wall iron conduit pipe with wall brackets.
	pipeX := innerHW - 0.14
	pipeY := walkY + (springY-walkY)*0.68
	sb.iron.AddCylinderAxis([3]float64{pipeX, pipeY, -hd + 0.05}, [3]float64{pipeX, pipeY, hd - 0.05}, 0.055, 0.055, 10, true, true)
	for i := range 3 {
		bz := -hd*0.7 + float64(i)*hd*0.7
		sb.iron.AddBox(pipeX-0.07, pipeY-0.08, bz-0.05, innerHW+0.01, pipeY+0.08, bz+0.05)
	}

	// Water/slime surface in the recessed central channel.
	if spec.water != SewerWaterDry {
		waterY := baseY + (walkY-baseY)*0.55
		sewerAddWaterSheet(&sb.water, -chanHW+0.01, chanHW-0.01, -hd+0.01, hd-0.01, waterY, rng)
	}
}

// sewerBuildTunnelCorner builds a 90-degree vaulted brick sewer bend connecting -Z to +X.
func sewerBuildTunnelCorner(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	turnR := math.Min(w, d) * 0.5
	wallT := math.Min(0.32, turnR*0.16)
	innerHW := math.Min(turnR*0.64, hw-wallT)
	outerHW := innerHW + wallT
	chanHW := math.Max(0.32, innerHW*0.42)
	baseY := 0.14
	walkY := math.Min(0.52, h*0.18)
	springY := math.Max(walkY+0.55, h-outerHW)

	// Center of curvature at (+turnR, -turnR) so angle Pi sits at (0, -turnR) and Pi/2 sits at (+turnR, 0).
	cx, cz := turnR, -turnR
	arcSegs := 14
	archSegs := 14

	// Helper to convert (sweep angle theta in [Pi/2, Pi], lateral offset u in [-outerHW, +outerHW]) to world (x, z).
	// u < 0 is toward the inner corner (smaller radius), u > 0 is toward the outer bend (larger radius).
	toXZ := func(theta, u float64) (float64, float64) {
		r := turnR + u
		return cx + r*math.Cos(theta), cz + r*math.Sin(theta)
	}

	// Sweep a rectangular band [u0, u1] x [y0, y1] along the 90-degree curve.
	sweepBand := func(mb *sewerMeshBuilder, u0, u1, y0, y1 float64) {
		for i := range arcSegs {
			th0 := math.Pi - (math.Pi*0.5)*float64(i)/float64(arcSegs)
			th1 := math.Pi - (math.Pi*0.5)*float64(i+1)/float64(arcSegs)
			x00, z00 := toXZ(th0, u0)
			x01, z01 := toXZ(th0, u1)
			x10, z10 := toXZ(th1, u0)
			x11, z11 := toXZ(th1, u1)

			// Top (+Y).
			mb.AddQuad(
				sewerVec3(x00, y1, z00), sewerVec3(x10, y1, z10),
				sewerVec3(x11, y1, z11), sewerVec3(x01, y1, z01),
				sewerVec2(0, 0), sewerVec2(1, 0), sewerVec2(1, 1), sewerVec2(0, 1),
			)
			// Bottom (-Y).
			mb.AddQuad(
				sewerVec3(x01, y0, z01), sewerVec3(x11, y0, z11),
				sewerVec3(x10, y0, z10), sewerVec3(x00, y0, z00),
				sewerVec2(0, 0), sewerVec2(1, 0), sewerVec2(1, 1), sewerVec2(0, 1),
			)
			// Inner side (u0).
			mb.AddQuad(
				sewerVec3(x00, y0, z00), sewerVec3(x10, y0, z10),
				sewerVec3(x10, y1, z10), sewerVec3(x00, y1, z00),
				sewerVec2(0, 0), sewerVec2(1, 0), sewerVec2(1, y1-y0), sewerVec2(0, y1-y0),
			)
			// Outer side (u1).
			mb.AddQuad(
				sewerVec3(x11, y0, z11), sewerVec3(x01, y0, z01),
				sewerVec3(x01, y1, z01), sewerVec3(x11, y1, z11),
				sewerVec2(0, 0), sewerVec2(1, 0), sewerVec2(1, y1-y0), sewerVec2(0, y1-y0),
			)
		}
		// Cap both ends.
		for _, th := range []float64{math.Pi, math.Pi * 0.5} {
			xa, za := toXZ(th, u0)
			xb, zb := toXZ(th, u1)
			if th > 2.0 {
				mb.AddQuad(sewerVec3(xa, y0, za), sewerVec3(xa, y1, za), sewerVec3(xb, y1, zb), sewerVec3(xb, y0, zb),
					sewerVec2(0, 0), sewerVec2(0, y1-y0), sewerVec2(u1-u0, y1-y0), sewerVec2(u1-u0, 0))
			} else {
				mb.AddQuad(sewerVec3(xb, y0, zb), sewerVec3(xb, y1, zb), sewerVec3(xa, y1, za), sewerVec3(xa, y0, za),
					sewerVec2(0, 0), sewerVec2(0, y1-y0), sewerVec2(u1-u0, y1-y0), sewerVec2(u1-u0, 0))
			}
		}
	}

	// Foundation floor, curved walkways, stone curbs, and side walls.
	sweepBand(&sb.masonry, -outerHW, outerHW, 0, baseY)
	sweepBand(&sb.walkway, -innerHW, -chanHW, baseY, walkY)
	sweepBand(&sb.walkway, chanHW, innerHW, baseY, walkY)
	sweepBand(&sb.trim, -chanHW-0.12, -chanHW+0.02, walkY-0.05, walkY+0.05)
	sweepBand(&sb.trim, chanHW-0.02, chanHW+0.12, walkY-0.05, walkY+0.05)
	sweepBand(&sb.masonry, -outerHW, -innerHW, baseY, springY)
	sweepBand(&sb.masonry, innerHW, outerHW, baseY, springY)

	// Swept vaulted ceiling arch.
	for i := range arcSegs {
		th0 := math.Pi - (math.Pi*0.5)*float64(i)/float64(arcSegs)
		th1 := math.Pi - (math.Pi*0.5)*float64(i+1)/float64(arcSegs)
		for j := range archSegs {
			a0 := math.Pi * float64(j) / float64(archSegs)
			a1 := math.Pi * float64(j+1) / float64(archSegs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Inner soffit.
			ix00, iz00 := toXZ(th0, innerHW*c0)
			ix01, iz01 := toXZ(th0, innerHW*c1)
			ix10, iz10 := toXZ(th1, innerHW*c0)
			ix11, iz11 := toXZ(th1, innerHW*c1)
			iy0 := springY + innerHW*s0
			iy1 := springY + innerHW*s1

			sb.masonry.AddQuad(
				sewerVec3(ix00, iy0, iz00), sewerVec3(ix01, iy1, iz01),
				sewerVec3(ix11, iy1, iz11), sewerVec3(ix10, iy0, iz10),
				sewerVec2(float64(i), float64(j)), sewerVec2(float64(i), float64(j+1)),
				sewerVec2(float64(i+1), float64(j+1)), sewerVec2(float64(i+1), float64(j)),
			)

			// Outer extrados.
			ox00, oz00 := toXZ(th0, outerHW*c0)
			ox01, oz01 := toXZ(th0, outerHW*c1)
			ox10, oz10 := toXZ(th1, outerHW*c0)
			ox11, oz11 := toXZ(th1, outerHW*c1)
			oy0 := springY + outerHW*s0
			oy1 := springY + outerHW*s1

			sb.masonry.AddQuad(
				sewerVec3(ox00, oy0, oz00), sewerVec3(ox10, oy0, oz10),
				sewerVec3(ox11, oy1, oz11), sewerVec3(ox01, oy1, oz01),
				sewerVec2(float64(i), float64(j)), sewerVec2(float64(i+1), float64(j)),
				sewerVec2(float64(i+1), float64(j+1)), sewerVec2(float64(i), float64(j+1)),
			)

			// Cut faces of the vault at the entry and the exit.
			if i == 0 {
				sb.masonry.AddQuad(
					sewerVec3(ix00, iy0, iz00), sewerVec3(ox00, oy0, oz00),
					sewerVec3(ox01, oy1, oz01), sewerVec3(ix01, iy1, iz01),
					sewerVec2(innerHW*c0, iy0), sewerVec2(outerHW*c0, oy0),
					sewerVec2(outerHW*c1, oy1), sewerVec2(innerHW*c1, iy1),
				)
			}
			if i == arcSegs-1 {
				sb.masonry.AddQuad(
					sewerVec3(ox10, oy0, oz10), sewerVec3(ix10, iy0, iz10),
					sewerVec3(ix11, iy1, iz11), sewerVec3(ox11, oy1, oz11),
					sewerVec2(outerHW*c0, oy0), sewerVec2(innerHW*c0, iy0),
					sewerVec2(innerHW*c1, iy1), sewerVec2(outerHW*c1, oy1),
				)
			}
		}
	}

	// Three radial masonry rib arches along the bend (entry, 45-deg mid, exit).
	for _, frac := range []float64{0.04, 0.5, 0.96} {
		th := math.Pi - (math.Pi*0.5)*frac
		ribD := 0.22
		for j := range 10 {
			a0 := math.Pi * float64(j) / 10.0
			a1 := math.Pi * float64(j+1) / 10.0
			am := 0.5 * (a0 + a1)
			rm := 0.5 * (innerHW + outerHW)
			bx, bz := toXZ(th, rm*math.Cos(am))
			by := springY + rm*math.Sin(am)
			sb.trim.addYawBox(bx, by, bz, outerHW-innerHW+0.08, 0.28, ribD, th-math.Pi*0.5)
		}
	}

	// Curved water/slime channel surface.
	if spec.water != SewerWaterDry {
		waterY := baseY + (walkY-baseY)*0.55
		phase := rng.Float64() * 2 * math.Pi
		for i := range arcSegs {
			th0 := math.Pi - (math.Pi*0.5)*float64(i)/float64(arcSegs)
			th1 := math.Pi - (math.Pi*0.5)*float64(i+1)/float64(arcSegs)
			xa0, za0 := toXZ(th0, -chanHW+0.01)
			xb0, zb0 := toXZ(th0, chanHW-0.01)
			xa1, za1 := toXZ(th1, -chanHW+0.01)
			xb1, zb1 := toXZ(th1, chanHW-0.01)
			dy0 := 0.01 * math.Sin(float64(i)*0.9+phase)
			dy1 := 0.01 * math.Sin(float64(i+1)*0.9+phase)
			sb.water.AddQuad(
				sewerVec3(xb0, waterY+dy0, zb0), sewerVec3(xb1, waterY+dy1, zb1),
				sewerVec3(xa1, waterY+dy1, za1), sewerVec3(xa0, waterY+dy0, za0),
				sewerVec2(1, float64(i)), sewerVec2(1, float64(i+1)),
				sewerVec2(0, float64(i+1)), sewerVec2(0, float64(i)),
			)
		}
	}
	_ = hd
}

// sewerBuildTunnelJunction builds a 4-way vaulted cross-vault sewer intersection chamber.
func sewerBuildTunnelJunction(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	baseY := 0.14
	walkY := math.Min(0.54, h*0.16)
	passageHW := math.Min(w, d) * 0.30
	chanHW := math.Max(0.36, passageHW*0.44)
	pierW := hw - passageHW
	pierD := hd - passageHW
	springY := math.Max(walkY+0.7, h-passageHW-0.38)

	// Full chamber foundation slab at y=0.
	sb.masonry.AddBox(-hw, 0, -hd, hw, baseY, hd)

	// Four corner masonry piers & walkway quadrants.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Corner walkway platform.
			wx0 := sx * chanHW
			wx1 := sx * hw
			if wx0 > wx1 {
				wx0, wx1 = wx1, wx0
			}
			wz0 := sz * chanHW
			wz1 := sz * hd
			if wz0 > wz1 {
				wz0, wz1 = wz1, wz0
			}
			sb.walkway.AddBox(wx0, baseY, wz0, wx1, walkY, wz1)

			// Stone curb ledges bordering the crossing channels.
			curbW := 0.14
			cx0 := sx * chanHW
			cx1 := sx * (chanHW + curbW)
			if cx0 > cx1 {
				cx0, cx1 = cx1, cx0
			}
			sb.trim.AddBox(cx0, walkY-0.05, wz0, cx1, walkY+0.05, wz1)
			cz0 := sz * chanHW
			cz1 := sz * (chanHW + curbW)
			if cz0 > cz1 {
				cz0, cz1 = cz1, cz0
			}
			sb.trim.AddBox(wx0, walkY-0.05, cz0, wx1, walkY+0.05, cz1)

			// Heavy corner brick pier rising to springline.
			px0 := sx * passageHW
			px1 := sx * hw
			if px0 > px1 {
				px0, px1 = px1, px0
			}
			pz0 := sz * passageHW
			pz1 := sz * hd
			if pz0 > pz1 {
				pz0, pz1 = pz1, pz0
			}
			sb.masonry.AddBox(px0, walkY, pz0, px1, springY+0.25, pz1)

			// Pier base plinth and capital trim.
			sb.trim.AddBox(px0-0.05, walkY, pz0-0.05, px1+0.05, walkY+0.24, pz1+0.05)
			sb.trim.AddBox(px0-0.06, springY-0.12, pz0-0.06, px1+0.06, springY+0.12, pz1+0.06)
		}
	}

	// Four entry barrel arches (N, S along Z; E, W along X).
	archOutR := passageHW + 0.34
	sb.masonry.addArchZ(0, springY, -hd, -passageHW, passageHW, archOutR, 14, true)
	sb.masonry.addArchZ(0, springY, passageHW, hd, passageHW, archOutR, 14, true)
	sb.masonry.addArchX(0, springY, -hw, -passageHW, passageHW, archOutR, 14, true)
	sb.masonry.addArchX(0, springY, passageHW, hw, passageHW, archOutR, 14, true)

	// Voussoir rib arches at all four portal openings.
	sewerAddVoussoirRibZ(&sb.trim, 0, springY, -hd+0.16, 0.28, passageHW, archOutR+0.04, 9)
	sewerAddVoussoirRibZ(&sb.trim, 0, springY, hd-0.16, 0.28, passageHW, archOutR+0.04, 9)

	// Cross-vault ceiling cap over the central intersection bay.
	vaultTopY := springY + archOutR
	sb.masonry.AddBox(-hw, vaultTopY-0.28, -hd, hw, vaultTopY, hd)
	// Diagonal cross-vault ribs meeting at central keystone ring.
	diagSpan := math.Sqrt(passageHW * passageHW * 2)
	for _, ang := range []float64{math.Pi * 0.25, -math.Pi * 0.25} {
		for s := range 8 {
			t0 := -1.0 + 2.0*float64(s)/8.0
			t1 := -1.0 + 2.0*float64(s+1)/8.0
			tm := 0.5 * (t0 + t1)
			r := tm * diagSpan
			y := springY + math.Sqrt(math.Max(0.01, 1.0-tm*tm))*passageHW
			sb.trim.addYawBox(r*math.Cos(ang), y, r*math.Sin(ang), diagSpan*0.28, 0.22, 0.20, ang)
		}
	}
	// Central overhead keystone boss.
	sb.trim.AddTorus(0, springY+passageHW-0.06, 0, 0.34, 0.09, 14, 8, 'y')

	// Central iron sump grate set in the crossing channel center.
	grateR := chanHW * 0.86
	grateY := baseY + 0.08
	sb.iron.AddTorus(0, grateY, 0, grateR, 0.055, 16, 8, 'y')
	barN := 5
	for i := range barN {
		off := -grateR*0.72 + float64(i)*(grateR*1.44)/float64(barN-1)
		halfLen := math.Sqrt(math.Max(0.02, grateR*grateR-off*off))
		sb.iron.AddCylinderAxis([3]float64{-halfLen, grateY, off}, [3]float64{halfLen, grateY, off}, 0.022, 0.022, 6, true, true)
		sb.iron.AddCylinderAxis([3]float64{off, grateY, -halfLen}, [3]float64{off, grateY, halfLen}, 0.022, 0.022, 6, true, true)
	}

	// Crossing water/slime channels.
	if spec.water != SewerWaterDry {
		waterY := baseY + (walkY-baseY)*0.55
		sewerAddWaterSheet(&sb.water, -chanHW+0.01, chanHW-0.01, -hd+0.01, hd-0.01, waterY, rng)
		sewerAddWaterSheet(&sb.water, -hw+0.01, -chanHW-0.01, -chanHW+0.01, chanHW-0.01, waterY, rng)
		sewerAddWaterSheet(&sb.water, chanHW+0.01, hw-0.01, -chanHW+0.01, chanHW-0.01, waterY, rng)
	}
	_, _ = pierW, pierD
}

// sewerBuildSluiceGate builds a heavy iron-barred floodgate in a stone arch frame with overhead lifting mechanism.
func sewerBuildSluiceGate(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	baseY := 0.14
	walkY := math.Min(0.50, h*0.15)
	openHW := w * 0.28
	chanHW := openHW
	archSpringY := math.Max(walkY+1.1, h*0.54)
	deckY := math.Min(h-0.78, archSpringY+openHW+0.32)

	// Base slab and side walkway ledges.
	sb.masonry.AddBox(-hw, 0, -hd, hw, baseY, hd)
	sb.walkway.AddBox(-hw, baseY, -hd, -chanHW, walkY, hd)
	sb.walkway.AddBox(chanHW, baseY, -hd, hw, walkY, hd)

	// Thick masonry piers flanking the sluice opening.
	sb.masonry.AddBox(-hw, walkY, -hd, -openHW, deckY, hd)
	sb.masonry.AddBox(openHW, walkY, -hd, hw, deckY, hd)

	// Stone arch over the sluice opening + bulkhead header wall up to deckY.
	sb.masonry.addArchZ(0, archSpringY, -hd, hd, openHW, openHW+0.34, 14, true)
	sb.masonry.AddBox(-hw, deckY-0.22, -hd-0.06, hw, deckY, hd+0.06)
	sewerAddVoussoirRibZ(&sb.trim, 0, archSpringY, hd-0.08, 0.22, openHW, openHW+0.34, 9)
	sewerAddVoussoirRibZ(&sb.trim, 0, archSpringY, -hd+0.08, 0.22, openHW, openHW+0.34, 9)

	// Vertical iron guide channels mounted on inner pier faces.
	for _, sx := range []float64{-1, 1} {
		gx := sx * (openHW - 0.04)
		sb.iron.AddBox(gx-0.06, baseY, -0.14, gx+0.06, deckY, 0.14)
	}

	// Heavy iron floodgate leaf (partially raised with subtle seeded height variation).
	lift := 0.22 + rng.Float64()*0.32
	gateBotY := baseY + lift
	gateTopY := math.Min(archSpringY+openHW*0.65, gateBotY+h*0.44)
	gateHW := openHW - 0.06

	// Horizontal crossbeams (bottom, mid, top).
	sb.iron.AddBox(-gateHW, gateBotY, -0.07, gateHW, gateBotY+0.12, 0.07)
	midY := 0.5 * (gateBotY + gateTopY)
	sb.iron.AddBox(-gateHW, midY-0.05, -0.06, gateHW, midY+0.05, 0.06)
	sb.iron.AddBox(-gateHW, gateTopY-0.14, -0.09, gateHW, gateTopY, 0.09)

	// Vertical iron bars across the sluice gate.
	barCount := max(5, int(math.Round(gateHW*2/0.24)))
	for i := range barCount {
		bx := -gateHW + 0.10 + float64(i)*(2*gateHW-0.20)/float64(barCount-1)
		sb.iron.AddCylinderAxis([3]float64{bx, gateBotY + 0.05, 0}, [3]float64{bx, gateTopY - 0.05, 0}, 0.028, 0.028, 8, true, true)
	}

	// Overhead lifting gear mechanism on top of deckY.
	yokeH := h - deckY
	gearY := deckY + yokeH*0.52
	// A-frame / yoke pedestals.
	sb.iron.AddBox(-0.46, deckY, -0.22, -0.32, gearY+0.16, 0.22)
	sb.iron.AddBox(0.32, deckY, -0.22, 0.46, gearY+0.16, 0.22)
	sb.iron.AddBox(-0.48, gearY+0.06, -0.20, 0.48, gearY+0.22, 0.20)
	// Central threaded lifting screw rod passing from gate top through gear housing.
	screwTopY := math.Min(h, gearY+0.42)
	sb.iron.AddCylinderAxis([3]float64{0, gateTopY - 0.02, 0}, [3]float64{0, screwTopY, 0}, 0.048, 0.048, 12, true, true)
	// Brass gearbox nut collar.
	sb.brass.AddCylinderAxis([3]float64{0, gearY - 0.04, 0}, [3]float64{0, gearY + 0.26, 0}, 0.11, 0.11, 10, true, true)
	// Horizontal gear axle + chain wheel on the right side.
	sb.iron.AddCylinderAxis([3]float64{-0.52, gearY + 0.12, 0}, [3]float64{0.68, gearY + 0.12, 0}, 0.036, 0.036, 10, true, true)
	wheelX := 0.62
	wheelR := math.Min(0.36, yokeH*0.42)
	sb.valveRed.AddTorus(wheelX, gearY+0.12, 0, wheelR, 0.035, 16, 8, 'x')
	for k := range 4 {
		ang := float64(k) * math.Pi * 0.5
		sb.valveRed.AddCylinderAxis(
			[3]float64{wheelX, gearY + 0.12, 0},
			[3]float64{wheelX, gearY + 0.12 + wheelR*math.Cos(ang), wheelR * math.Sin(ang)},
			0.02, 0.02, 6, true, true,
		)
	}
	// Hanging iron pull chain loop from the chain wheel down toward the right walkway.
	chainBotY := walkY + 0.65
	sb.iron.AddCylinderAxis([3]float64{wheelX, chainBotY, wheelR * 0.82}, [3]float64{wheelX, gearY + 0.12, wheelR * 0.82}, 0.018, 0.018, 6, true, true)
	sb.iron.AddCylinderAxis([3]float64{wheelX, chainBotY, -wheelR * 0.82}, [3]float64{wheelX, gearY + 0.12, -wheelR * 0.82}, 0.018, 0.018, 6, true, true)

	// Water/slime flowing beneath the gate.
	if spec.water != SewerWaterDry {
		waterY := baseY + 0.16
		sewerAddWaterSheet(&sb.water, -chanHW+0.01, chanHW-0.01, -hd+0.01, hd-0.01, waterY, rng)
	}
}

// sewerBuildDrainGrate builds a circular wall outfall culvert with heavy iron bars and dripping spill.
func sewerBuildDrainGrate(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	baseY := 0.14
	wallD := math.Min(0.82, d*0.42)
	wallFrontZ := -hd + wallD

	// Splash apron / catch basin resting at y=0.
	sb.walkway.AddBox(-hw, 0, -hd, hw, baseY, hd)
	// Low basin retaining curbs along left, right, and front edges.
	curbH := 0.28
	sb.trim.AddBox(-hw, baseY, wallFrontZ, -hw+0.24, curbH, hd)
	sb.trim.AddBox(hw-0.24, baseY, wallFrontZ, hw, curbH, hd)
	sb.trim.AddBox(-hw, baseY, hd-0.20, hw, curbH-0.06, hd)

	// Retaining headwall with top coping cap and flanking wing buttresses.
	sb.masonry.AddBox(-hw, baseY, -hd, hw, h-0.16, wallFrontZ)
	sb.trim.AddBox(-hw-0.06, h-0.18, -hd-0.06, hw+0.06, h, wallFrontZ+0.08)
	for _, sx := range []float64{-1, 1} {
		bx0 := sx * (hw - 0.34)
		bx1 := sx * hw
		if bx0 > bx1 {
			bx0, bx1 = bx1, bx0
		}
		sb.masonry.AddBox(bx0, baseY, wallFrontZ, bx1, h*0.65, wallFrontZ+0.34)
	}

	// Circular outfall culvert surround & recessed barrel mouth.
	culvertR := math.Min(w*0.28, (h-baseY)*0.34)
	culvertCY := baseY + culvertR + 0.32
	// Protruding stone collar ring.
	sb.trim.AddTorus(0, culvertCY, wallFrontZ+0.06, culvertR+0.12, 0.14, 20, 10, 'z')
	// Dark iron recessed culvert liner sleeve.
	sb.iron.AddTorus(0, culvertCY, wallFrontZ+0.02, culvertR-0.02, 0.05, 20, 8, 'z')
	// Heavy iron bars across the circular culvert mouth.
	barCount := 5
	for i := range barCount {
		bx := -culvertR*0.72 + float64(i)*(culvertR*1.44)/float64(barCount-1)
		halfY := math.Sqrt(math.Max(0.02, culvertR*culvertR-bx*bx))
		sb.iron.AddCylinderAxis(
			[3]float64{bx, culvertCY - halfY, wallFrontZ + 0.08},
			[3]float64{bx, culvertCY + halfY, wallFrontZ + 0.08},
			0.028, 0.028, 8, true, true,
		)
	}
	// Two horizontal cross-bars.
	for _, yf := range []float64{-0.35, 0.35} {
		by := culvertCY + yf*culvertR
		halfX := math.Sqrt(math.Max(0.02, culvertR*culvertR-(yf*culvertR)*(yf*culvertR)))
		sb.iron.AddCylinderAxis(
			[3]float64{-halfX, by, wallFrontZ + 0.10},
			[3]float64{halfX, by, wallFrontZ + 0.10},
			0.024, 0.024, 8, true, true,
		)
	}

	// Dripping water/slime spill and catch basin pool.
	if spec.water != SewerWaterDry {
		poolY := baseY + 0.08
		sewerAddWaterSheet(&sb.water, -hw+0.25, hw-0.25, wallFrontZ+0.02, hd-0.21, poolY, rng)
		// Falling stream from lower culvert lip into the catch basin.
		lipY := culvertCY - culvertR + 0.06
		sb.water.AddCylinderAxis(
			[3]float64{0, lipY, wallFrontZ + 0.10},
			[3]float64{0, poolY, wallFrontZ + 0.42},
			culvertR*0.26, culvertR*0.34, 10, true, true,
		)
		// Secondary thin drips hanging from grate bars.
		for i := range 3 {
			dx := -culvertR*0.42 + float64(i)*culvertR*0.42
			dropLen := 0.24 + rng.Float64()*0.18
			sb.water.AddCylinderAxis(
				[3]float64{dx, lipY + 0.04, wallFrontZ + 0.12},
				[3]float64{dx, math.Max(poolY, lipY-dropLen), wallFrontZ + 0.14},
				0.022, 0.008, 6, true, true,
			)
		}
	}
}

// sewerBuildPipeCluster builds wall-mounted cast-iron sewer pipes with flanges, brackets, gauge, and valve wheel.
func sewerBuildPipeCluster(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	baseY := 0.14
	wallD := math.Min(0.42, d*0.34)
	wallFrontZ := -hd + wallD

	// Floor plinth and masonry backing wall.
	sb.walkway.AddBox(-hw, 0, -hd, hw, baseY, hd)
	sb.masonry.AddBox(-hw, baseY, -hd, hw, h-0.14, wallFrontZ)
	sb.trim.AddBox(-hw-0.04, h-0.16, -hd-0.04, hw+0.04, h, wallFrontZ+0.06)

	// Main lower horizontal cast-iron pipe.
	mainY := baseY + (h-baseY)*0.34
	mainZ := wallFrontZ + 0.34
	mainR := math.Min(0.20, h*0.075)
	sb.iron.AddCylinderAxis([3]float64{-hw + 0.04, mainY, mainZ}, [3]float64{hw - 0.04, mainY, mainZ}, mainR, mainR, 14, true, true)

	// Upper secondary horizontal pipe.
	topY := baseY + (h-baseY)*0.70
	topZ := wallFrontZ + 0.26
	topR := mainR * 0.68
	sb.iron.AddCylinderAxis([3]float64{-hw + 0.04, topY, topZ}, [3]float64{hw - 0.04, topY, topZ}, topR, topR, 12, true, true)

	// Vertical riser pipe on the right connecting upper pipe down to the floor plinth.
	riserX := hw * 0.56
	sb.iron.AddCylinderAxis([3]float64{riserX, baseY, topZ}, [3]float64{riserX, topY, topZ}, topR*0.88, topR*0.88, 12, true, true)
	// Bolted flanges & wall mounting brackets along both horizontal pipes.
	flangeXs := []float64{-hw * 0.62, 0.0, hw * 0.36}
	for _, fx := range flangeXs {
		// Main pipe flange ring + mounting bracket.
		sb.iron.AddTorus(fx, mainY, mainZ, mainR+0.045, 0.038, 14, 6, 'x')
		sb.iron.AddBox(fx-0.06, mainY-mainR-0.06, wallFrontZ-0.02, fx+0.06, mainY+mainR+0.06, mainZ)
		// Top pipe flange ring + mounting bracket.
		sb.iron.AddTorus(fx, topY, topZ, topR+0.035, 0.028, 12, 6, 'x')
		sb.iron.AddBox(fx-0.05, topY-topR-0.05, wallFrontZ-0.02, fx+0.05, topY+topR+0.05, topZ)
	}
	// Floor flange for the vertical riser.
	sb.iron.AddTorus(riserX, baseY+0.04, topZ, topR+0.05, 0.035, 12, 6, 'y')

	// Red/rusted valve wheel assembly mounted on the main pipe.
	valveX := -hw * 0.14
	valveStemZ := mainZ + mainR + 0.24
	sb.iron.AddCylinderAxis([3]float64{valveX, mainY, mainZ + mainR*0.5}, [3]float64{valveX, mainY, valveStemZ}, 0.042, 0.032, 10, true, true)
	sb.brass.AddCylinderAxis([3]float64{valveX, mainY, mainZ + mainR*0.7}, [3]float64{valveX, mainY, mainZ + mainR + 0.09}, 0.075, 0.075, 8, true, true)
	wheelR := math.Min(0.28, h*0.10)
	sb.valveRed.AddTorus(valveX, mainY, valveStemZ, wheelR, 0.032, 16, 8, 'z')
	for k := range 4 {
		ang := float64(k) * math.Pi * 0.5
		sb.valveRed.AddCylinderAxis(
			[3]float64{valveX, mainY, valveStemZ},
			[3]float64{valveX + wheelR*math.Cos(ang), mainY + wheelR*math.Sin(ang), valveStemZ},
			0.02, 0.02, 6, true, true,
		)
	}

	// Brass pressure gauge on top of the upper pipe.
	gaugeX := -hw * 0.34
	gaugeY := topY + topR + 0.22
	sb.brass.AddCylinderAxis([3]float64{gaugeX, topY + topR*0.6, topZ}, [3]float64{gaugeX, gaugeY - 0.08, topZ}, 0.024, 0.024, 8, true, true)
	sb.brass.AddCylinderAxis([3]float64{gaugeX, gaugeY, topZ - 0.04}, [3]float64{gaugeX, gaugeY, topZ + 0.05}, 0.11, 0.11, 14, true, true)
	sb.brass.AddTorus(gaugeX, gaugeY, topZ+0.05, 0.11, 0.02, 14, 6, 'z')

	// Leaky flange drip & puddle on the floor plinth.
	if spec.water != SewerWaterDry {
		puddleY := baseY + 0.03
		sewerAddWaterSheet(&sb.water, valveX-0.48, valveX+0.48, wallFrontZ+0.08, hd-0.08, puddleY, rng)
		sb.water.AddCylinderAxis(
			[3]float64{valveX, mainY - mainR, mainZ},
			[3]float64{valveX, puddleY, mainZ + 0.05},
			0.024, 0.014, 6, true, true,
		)
	}
}

// sewerBuildManholeShaft builds a vertical brick access shaft with iron ladder rungs, manhole ring, and side landing.
func sewerBuildManholeShaft(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	outerR := math.Min(w, d) * 0.48
	wallT := math.Min(0.28, outerR*0.24)
	innerR := outerR - wallT
	baseY := 0.14
	landingY := 0.44
	collarY := h - 0.45

	// Circular base sump floor resting at y=0.
	sb.masonry.AddCylinderAxis([3]float64{0, 0, 0}, [3]float64{0, baseY, 0}, outerR+0.08, outerR+0.08, 16, true, true)

	// Side maintenance landing ledge inside the lower shaft.
	sb.walkway.AddBox(-innerR*0.92, baseY, -innerR*0.92, -innerR*0.18, landingY, innerR*0.72)
	sb.trim.AddBox(-innerR*0.24, landingY-0.06, -innerR*0.92, -innerR*0.14, landingY+0.04, innerR*0.72)

	// Vertical cylindrical brick shaft built in angular segments, leaving a lower arched access portal on +Z.
	segs := 16
	portalTopY := math.Min(collarY-0.4, 2.05)
	// The segments that face the +Z portal opening start above it.
	inPortal := func(i int) bool {
		return math.Sin(2*math.Pi*(float64(i)+0.5)/float64(segs)) > 0.72
	}
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		startY := baseY
		if inPortal(i) {
			startY = portalTopY
		}
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		// Inner wall face.
		sb.masonry.AddQuad(
			sewerVec3(innerR*c0, startY, innerR*s0), sewerVec3(innerR*c1, startY, innerR*s1),
			sewerVec3(innerR*c1, collarY, innerR*s1), sewerVec3(innerR*c0, collarY, innerR*s0),
			sewerVec2(0, startY), sewerVec2(0.5, startY), sewerVec2(0.5, collarY), sewerVec2(0, collarY),
		)
		// Outer wall face.
		sb.masonry.AddQuad(
			sewerVec3(outerR*c0, startY, outerR*s0), sewerVec3(outerR*c0, collarY, outerR*s0),
			sewerVec3(outerR*c1, collarY, outerR*s1), sewerVec3(outerR*c1, startY, outerR*s1),
			sewerVec2(0, startY), sewerVec2(0, collarY), sewerVec2(0.5, collarY), sewerVec2(0.5, startY),
		)
		// Portal soffit underside if raised.
		if startY > baseY+0.01 {
			sb.trim.AddQuad(
				sewerVec3(innerR*c0, startY, innerR*s0), sewerVec3(outerR*c0, startY, outerR*s0),
				sewerVec3(outerR*c1, startY, outerR*s1), sewerVec3(innerR*c1, startY, innerR*s1),
				sewerVec2(0, 0), sewerVec2(0, wallT), sewerVec2(0.5, wallT), sewerVec2(0.5, 0),
			)
			// Jambs, the cut faces of the wall on both sides of the portal.
			if !inPortal(i - 1) {
				sb.masonry.AddQuad(
					sewerVec3(innerR*c0, baseY, innerR*s0), sewerVec3(outerR*c0, baseY, outerR*s0),
					sewerVec3(outerR*c0, startY, outerR*s0), sewerVec3(innerR*c0, startY, innerR*s0),
					sewerVec2(0, baseY), sewerVec2(wallT, baseY), sewerVec2(wallT, startY), sewerVec2(0, startY),
				)
			}
			if !inPortal(i + 1) {
				sb.masonry.AddQuad(
					sewerVec3(outerR*c1, baseY, outerR*s1), sewerVec3(innerR*c1, baseY, innerR*s1),
					sewerVec3(innerR*c1, startY, innerR*s1), sewerVec3(outerR*c1, startY, outerR*s1),
					sewerVec2(0, baseY), sewerVec2(wallT, baseY), sewerVec2(wallT, startY), sewerVec2(0, startY),
				)
			}
		}
	}

	// Exterior stone reinforcement band midway up the shaft.
	sb.trim.AddTorus(0, (portalTopY+collarY)*0.5, 0, outerR+0.03, 0.07, 18, 8, 'y')

	// Corbelled brick neck collar tapering to the top cast-iron manhole ring.
	neckInR := innerR * 0.68
	neckOutR := outerR * 0.78
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		// Outer tapered cone.
		sb.masonry.AddQuad(
			sewerVec3(outerR*c0, collarY, outerR*s0), sewerVec3(neckOutR*c0, h-0.10, neckOutR*s0),
			sewerVec3(neckOutR*c1, h-0.10, neckOutR*s1), sewerVec3(outerR*c1, collarY, outerR*s1),
			sewerVec2(0, 0), sewerVec2(0, 0.4), sewerVec2(0.5, 0.4), sewerVec2(0.5, 0),
		)
		// Inner tapered cone.
		sb.masonry.AddQuad(
			sewerVec3(innerR*c0, collarY, innerR*s0), sewerVec3(innerR*c1, collarY, innerR*s1),
			sewerVec3(neckInR*c1, h-0.10, neckInR*s1), sewerVec3(neckInR*c0, h-0.10, neckInR*s0),
			sewerVec2(0, 0), sewerVec2(0.5, 0), sewerVec2(0.5, 0.4), sewerVec2(0, 0.4),
		)
		// Top of the neck, on which the manhole ring lies.
		sb.masonry.AddQuad(
			sewerVec3(neckInR*c0, h-0.10, neckInR*s0), sewerVec3(neckInR*c1, h-0.10, neckInR*s1),
			sewerVec3(neckOutR*c1, h-0.10, neckOutR*s1), sewerVec3(neckOutR*c0, h-0.10, neckOutR*s0),
			sewerVec2(0, 0), sewerVec2(0.5, 0), sewerVec2(0.5, neckOutR-neckInR), sewerVec2(0, neckOutR-neckInR),
		)
	}

	// Top cast-iron manhole ring frame and slightly offset manhole cover.
	sb.iron.AddTorus(0, h-0.06, 0, neckInR+0.08, 0.08, 18, 8, 'y')
	coverOffX := neckInR * 0.55
	sb.iron.AddCylinderAxis([3]float64{coverOffX, h - 0.05, 0}, [3]float64{coverOffX, h, 0}, neckInR*0.95, neckInR*0.95, 16, true, true)
	// Raised grip ribs on the manhole cover.
	sb.iron.AddBox(coverOffX-neckInR*0.6, h, -0.04, coverOffX+neckInR*0.6, h+0.025, 0.04)
	sb.iron.AddBox(coverOffX-0.04, h, -neckInR*0.6, coverOffX+0.04, h+0.025, neckInR*0.6)

	// Iron ladder mounted along the -Z interior wall from base up to top collar.
	ladderZ := -innerR + 0.14
	railHalfW := 0.24
	sb.iron.AddCylinderAxis([3]float64{-railHalfW, baseY, ladderZ}, [3]float64{-railHalfW, h - 0.12, ladderZ}, 0.026, 0.026, 8, true, true)
	sb.iron.AddCylinderAxis([3]float64{railHalfW, baseY, ladderZ}, [3]float64{railHalfW, h - 0.12, ladderZ}, 0.026, 0.026, 8, true, true)
	rungSpacing := 0.34
	for ry := baseY + 0.30; ry < h-0.25; ry += rungSpacing {
		sb.iron.AddCylinderAxis([3]float64{-railHalfW, ry, ladderZ}, [3]float64{railHalfW, ry, ladderZ}, 0.02, 0.02, 8, true, true)
		// Wall anchor studs every 3rd rung.
		sb.iron.AddCylinderAxis([3]float64{-railHalfW, ry, ladderZ}, [3]float64{-railHalfW, ry, -innerR - 0.02}, 0.016, 0.016, 6, true, true)
		sb.iron.AddCylinderAxis([3]float64{railHalfW, ry, ladderZ}, [3]float64{railHalfW, ry, -innerR - 0.02}, 0.016, 0.016, 6, true, true)
	}

	// Shallow sump pool at the bottom of the shaft.
	if spec.water != SewerWaterDry {
		poolY := baseY + 0.12
		sewerAddWaterSheet(&sb.water, -innerR*0.14, innerR*0.72, -innerR*0.65, innerR*0.65, poolY, rng)
	}
}

// sewerBuildCistern builds a complete miniature underground sewer chamber diorama.
func sewerBuildCistern(sb *sewerBuilders, spec sewerResolvedSpec, rng *rand.Rand) {
	w, d, h := spec.width, spec.depth, spec.height
	hw, hd := w*0.5, d*0.5
	baseY := 0.14
	walkY := math.Min(0.58, h*0.15)
	wallT := 0.38
	innerHW := hw - wallT
	innerHD := hd - wallT
	basinHW := innerHW * 0.56
	basinHD := innerHD * 0.74
	springY := math.Max(walkY+1.4, h-innerHW*0.48)

	// Full diorama foundation base resting at y=0.
	sb.masonry.AddBox(-hw, 0, -hd, hw, baseY, hd)

	// Perimeter walkways (left, right, back-side ledges) framing the central recessed cistern basin.
	sb.walkway.AddBox(-innerHW, baseY, -innerHD, -basinHW, walkY, hd)
	sb.walkway.AddBox(basinHW, baseY, -innerHD, innerHW, walkY, hd)
	// Stone curbs bordering the cistern basin.
	sb.trim.AddBox(-basinHW-0.16, walkY-0.05, -innerHD, -basinHW+0.02, walkY+0.06, hd)
	sb.trim.AddBox(basinHW-0.02, walkY-0.05, -innerHD, basinHW+0.16, walkY+0.06, hd)

	// Left, right, and back enclosure walls (front +Z left open for diorama framing).
	sb.masonry.AddBox(-hw, baseY, -hd, -innerHW, springY, hd)
	sb.masonry.AddBox(innerHW, baseY, -hd, hw, springY, hd)
	sb.masonry.AddBox(-hw, baseY, -hd, hw, h-0.18, -innerHD)

	// Back arched tunnel recess with integrated iron sluice gate.
	gateHW := basinHW * 0.78
	gateSpringY := math.Min(springY-0.2, walkY+1.35)
	sewerAddVoussoirRibZ(&sb.trim, 0, gateSpringY, -innerHD+0.12, 0.28, gateHW, gateHW+0.34, 9)
	gateBotY := baseY + 0.36
	gateTopY := gateSpringY + gateHW*0.65
	sb.iron.AddBox(-gateHW, gateBotY, -innerHD+0.08, gateHW, gateBotY+0.10, -innerHD+0.20)
	sb.iron.AddBox(-gateHW, gateTopY-0.12, -innerHD+0.08, gateHW, gateTopY, -innerHD+0.20)
	for i := range 7 {
		bx := -gateHW + 0.12 + float64(i)*(2*gateHW-0.24)/6.0
		sb.iron.AddCylinderAxis([3]float64{bx, gateBotY, -innerHD + 0.14}, [3]float64{bx, gateTopY, -innerHD + 0.14}, 0.026, 0.026, 8, true, true)
	}
	// Lifting screw & red handwheel above the back sluice gate.
	sb.iron.AddCylinderAxis([3]float64{0, gateTopY, -innerHD + 0.16}, [3]float64{0, h - 0.40, -innerHD + 0.16}, 0.042, 0.042, 10, true, true)
	sb.valveRed.AddTorus(0.32, h-0.55, -innerHD+0.16, 0.24, 0.028, 14, 6, 'x')

	// Left wall circular outfall drain grate pouring into the cistern.
	grateR := math.Min(0.62, (springY-walkY)*0.34)
	grateY := walkY + grateR + 0.36
	grateZ := -0.35
	sb.trim.AddTorus(-innerHW+0.04, grateY, grateZ, grateR+0.10, 0.10, 16, 8, 'x')
	for i := range 5 {
		off := -grateR*0.7 + float64(i)*(grateR*1.4)/4.0
		hy := math.Sqrt(math.Max(0.02, grateR*grateR-off*off))
		sb.iron.AddCylinderAxis(
			[3]float64{-innerHW + 0.08, grateY - hy, grateZ + off},
			[3]float64{-innerHW + 0.08, grateY + hy, grateZ + off},
			0.022, 0.022, 6, true, true,
		)
	}

	// Right wall mounted cast-iron pipe cluster with bolted flanges, brass gauge, and red valve wheel.
	pX := innerHW - 0.24
	pY1 := walkY + 0.72
	pY2 := walkY + 1.38
	sb.iron.AddCylinderAxis([3]float64{pX, pY1, -innerHD + 0.20}, [3]float64{pX, pY1, hd - 0.20}, 0.14, 0.14, 12, true, true)
	sb.iron.AddCylinderAxis([3]float64{pX, pY2, -innerHD + 0.20}, [3]float64{pX, pY2, hd - 0.20}, 0.095, 0.095, 10, true, true)
	for _, fz := range []float64{-innerHD * 0.55, 0.0, hd * 0.52} {
		sb.iron.AddTorus(pX, pY1, fz, 0.18, 0.03, 12, 6, 'z')
		sb.iron.AddBox(pX, pY1-0.18, fz-0.05, innerHW+0.02, pY1+0.18, fz+0.05)
		sb.iron.AddTorus(pX, pY2, fz, 0.125, 0.025, 10, 6, 'z')
		sb.iron.AddBox(pX, pY2-0.12, fz-0.04, innerHW+0.02, pY2+0.12, fz+0.04)
	}
	sb.valveRed.AddTorus(pX-0.22, pY1, 0.45, 0.22, 0.026, 14, 6, 'x')
	sb.iron.AddCylinderAxis([3]float64{pX, pY1, 0.45}, [3]float64{pX - 0.22, pY1, 0.45}, 0.03, 0.03, 8, true, true)
	sb.brass.AddCylinderAxis([3]float64{pX, pY2 + 0.08, -0.55}, [3]float64{pX, pY2 + 0.26, -0.55}, 0.02, 0.02, 8, true, true)
	sb.brass.AddCylinderAxis([3]float64{pX - 0.04, pY2 + 0.32, -0.55}, [3]float64{pX + 0.04, pY2 + 0.32, -0.55}, 0.09, 0.09, 12, true, true)

	// Iron safety bollards & handrail along the right walkway edge.
	railX := basinHW + 0.10
	railTopY := walkY + 0.88
	sb.iron.AddCylinderAxis([3]float64{railX, railTopY, -innerHD + 0.40}, [3]float64{railX, railTopY, hd - 0.30}, 0.026, 0.026, 8, true, true)
	sb.iron.AddCylinderAxis([3]float64{railX, walkY + 0.48, -innerHD + 0.40}, [3]float64{railX, walkY + 0.48, hd - 0.30}, 0.02, 0.02, 8, true, true)
	for i := range 4 {
		pz := -innerHD + 0.45 + float64(i)*(hd+innerHD-0.80)/3.0
		sb.iron.AddCylinderAxis([3]float64{railX, walkY, pz}, [3]float64{railX, railTopY + 0.04, pz}, 0.034, 0.028, 8, true, true)
	}

	// Corner manhole ladder climbing the front-left interior wall.
	ladX := -innerHW + 0.14
	ladZ := hd * 0.48
	sb.iron.AddCylinderAxis([3]float64{ladX, walkY, ladZ - 0.22}, [3]float64{ladX, h - 0.15, ladZ - 0.22}, 0.024, 0.024, 8, true, true)
	sb.iron.AddCylinderAxis([3]float64{ladX, walkY, ladZ + 0.22}, [3]float64{ladX, h - 0.15, ladZ + 0.22}, 0.024, 0.024, 8, true, true)
	for ry := walkY + 0.32; ry < h-0.25; ry += 0.34 {
		sb.iron.AddCylinderAxis([3]float64{ladX, ry, ladZ - 0.22}, [3]float64{ladX, ry, ladZ + 0.22}, 0.018, 0.018, 6, true, true)
	}

	// Overhead vaulted brick rib arches spanning the cistern chamber (3 bays).
	ribArchR := innerHW
	ribSpringY := math.Max(walkY+1.1, h-ribArchR-0.22)
	for _, rz := range []float64{-innerHD + 0.20, 0.0, hd - 0.24} {
		sewerAddVoussoirRibZ(&sb.trim, 0, ribSpringY, rz, 0.28, ribArchR, ribArchR+0.26, 13)
		// Pilasters supporting each vault rib.
		sb.trim.AddBox(-innerHW-0.02, walkY, rz-0.18, -innerHW+0.16, ribSpringY+0.06, rz+0.18)
		sb.trim.AddBox(innerHW-0.16, walkY, rz-0.18, innerHW+0.02, ribSpringY+0.06, rz+0.18)
	}
	// Back half of barrel-vaulted ceiling over the rear bay (keeps front open for camera framing).
	sb.masonry.addArchZ(0, ribSpringY, -hd, 0.0, ribArchR, ribArchR+0.26, 18, true)

	// Central cistern water/slime channel + outfall pour stream.
	if spec.water != SewerWaterDry {
		waterY := baseY + (walkY-baseY)*0.56
		sewerAddWaterSheet(&sb.water, -basinHW+0.01, basinHW-0.01, -innerHD+0.01, hd-0.01, waterY, rng)
		// Outfall stream pouring from the left drain grate into the cistern.
		sb.water.AddCylinderAxis(
			[3]float64{-innerHW + 0.12, grateY - grateR*0.65, grateZ},
			[3]float64{-basinHW + 0.28, waterY, grateZ},
			grateR*0.24, grateR*0.30, 8, true, true,
		)
	}
	_ = basinHD
}

// BuildSewer generates a deterministic, Y=0 ground-aligned modular underground sewer asset
// with clean UVs, unit normals, glTF tangents, and distinct PBR materials.
func BuildSewer(spec SewerSpec) (*sceneclothedit1.Scene, SewerStats, error) {
	norm, err := sewerResolveSpec(spec)
	if err != nil {
		return nil, SewerStats{}, err
	}

	rng := rand.New(rand.NewPCG(uint64(norm.seed), uint64(norm.seed)^0x5e3e7a11c0ffee01))
	var sb sewerBuilders

	switch norm.sewerType {
	case SewerTypeTunnelStraight:
		sewerBuildTunnelStraight(&sb, norm, rng)
	case SewerTypeTunnelCorner:
		sewerBuildTunnelCorner(&sb, norm, rng)
	case SewerTypeTunnelJunction:
		sewerBuildTunnelJunction(&sb, norm, rng)
	case SewerTypeSluiceGate:
		sewerBuildSluiceGate(&sb, norm, rng)
	case SewerTypeDrainGrate:
		sewerBuildDrainGrate(&sb, norm, rng)
	case SewerTypePipeCluster:
		sewerBuildPipeCluster(&sb, norm, rng)
	case SewerTypeManholeShaft:
		sewerBuildManholeShaft(&sb, norm, rng)
	case SewerTypeSewerCistern:
		sewerBuildCistern(&sb, norm, rng)
	}

	pal := sewerResolvePalette(norm.style, norm.water)
	type slotSpec struct {
		name    string
		builder *sewerMeshBuilder
		mat     sewerMatDef
	}
	slots := []slotSpec{
		{name: "masonry", builder: &sb.masonry, mat: pal.masonry},
		{name: "trim", builder: &sb.trim, mat: pal.trim},
		{name: "walkway", builder: &sb.walkway, mat: pal.walkway},
		{name: "iron", builder: &sb.iron, mat: pal.iron},
		{name: "valve_red", builder: &sb.valveRed, mat: pal.valveRed},
		{name: "brass", builder: &sb.brass, mat: pal.brass},
	}
	if norm.water != SewerWaterDry {
		slots = append(slots, slotSpec{name: "water", builder: &sb.water, mat: pal.water})
	}

	// Compute global minY and shift all vertices so the asset rests flush on Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shift
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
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
			return nil, SewerStats{}, fmt.Errorf("scene: sewer %s %s tangents: %w", norm.sewerType, sl.name, err)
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
			Name:      sl.name,
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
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
		return nil, SewerStats{}, fmt.Errorf("scene: sewer %q produced no geometry", norm.sewerType)
	}

	nodeName := "sewer_" + strings.ReplaceAll(norm.sewerType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, SewerStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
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

	stats := SewerStats{
		Type:        norm.sewerType,
		Style:       norm.style,
		Water:       norm.water,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// BuildSewerSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with atmospheric underground sewer lighting.
func BuildSewerSceneYAML(glbRef string, stats SewerStats) ([]byte, error) {
	spanX := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	spanY := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	spanZ := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	span := math.Max(spanX, math.Max(spanY, spanZ))
	if span < 2.0 {
		span = 2.0
	}
	midX := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	midY := 0.45 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	midZ := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	// Front-three-quarter overview camera looking into the sewer piece.
	camX := midX + span*0.72
	camY := midY + span*0.52
	camZ := midZ + span*1.12
	pitch, yaw := scenebiome.LookAtEuler(camX, camY, camZ, midX, midY, midZ)

	// Low atmospheric interior camera looking straight down the channel.
	intX := midX
	intY := math.Max(1.0, stats.Bounds.Min[1]+spanY*0.36)
	intZ := stats.Bounds.Max[2] + span*0.55
	intPitch, intYaw := scenebiome.LookAtEuler(intX, intY, intZ, midX, midY, midZ)

	fov := float32(48)
	near := float32(0.1)
	far := float32(math.Max(120, span*20))

	// Atmospheric point light inside the sewer chamber (toxic green glow for slime, warm lantern otherwise).
	ptColor := "#ffae5c"
	ptIntensity := float32(2.6)
	if stats.Water == SewerWaterSlime {
		ptColor = "#42ff66"
		ptIntensity = 3.2
	}
	ptRange := float32(math.Max(8.0, span*2.4))

	title := "Sewer " + strings.ReplaceAll(stats.Type, "-", " ")
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "sewer_cam",
						Name: "Sewer Overview Camera",
						X:    scenebiome.RoundF32Signed(camX),
						Y:    scenebiome.RoundF32Signed(camY),
						PosZ: scenebiome.RoundF32Signed(camZ),
						RotX: scenebiome.RoundF32Signed(pitch),
						RotY: scenebiome.RoundF32Signed(yaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "channel_cam",
						Name: "Sewer Channel Camera",
						X:    scenebiome.RoundF32Signed(intX),
						Y:    scenebiome.RoundF32Signed(intY),
						PosZ: scenebiome.RoundF32Signed(intZ),
						RotX: scenebiome.RoundF32Signed(intPitch),
						RotY: scenebiome.RoundF32Signed(intYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:   "sewer_accent_light",
						Name: "Sewer Accent Light",
						X:    scenebiome.RoundF32Signed(midX),
						Y:    scenebiome.RoundF32Signed(math.Max(0.8, stats.Bounds.Max[1]*0.55)),
						PosZ: scenebiome.RoundF32Signed(midZ),
						Light: &sceneformat.LightDoc{
							Kind:      "point",
							Color:     ptColor,
							Intensity: &ptIntensity,
							Range:     ptRange,
						},
					},
					{
						ID:     "sewer",
						Name:   title,
						Groups: []string{"sewer", stats.Type, stats.Style},
						Model:  glbRef,
					},
				},
			},
		},
	}

	if _, err := scenelighting.ApplyMood(doc, "dungeon", scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.45}); err != nil {
		return nil, fmt.Errorf("scene: apply sewer mood: %w", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate sewer scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode sewer scene: %w", err)
	}
	return encoded, nil
}
