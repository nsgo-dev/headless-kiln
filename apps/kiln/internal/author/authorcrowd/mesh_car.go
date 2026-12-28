package authorcrowd

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshCarStyle selects the procedural low-poly vehicle archetype for BuildMeshCar.
type MeshCarStyle string

const (
	// MeshCarSedan is a classic 4-door city traffic sedan with sloped glass cabin, sculpted wheel arches, and spoked wheels.
	MeshCarSedan MeshCarStyle = "sedan"
	// MeshCarSports is a low-slung wide aerodynamic supercar/coupe with steeply raked canopy, rear diffuser, and elevated spoiler wing.
	MeshCarSports MeshCarStyle = "sports"
	// MeshCarSUV is a boxy off-road 4x4 utility SUV with high ground clearance, roof rack rails, and rear-mounted spare tire.
	MeshCarSUV MeshCarStyle = "suv"
	// MeshCarPolice is a city patrol cruiser sedan with a red/blue rooftop lightbar and front push-bumper bar.
	MeshCarPolice MeshCarStyle = "police"
	// MeshCarHovercar is a cyberpunk wedge-shaped spinner hovercar with underside hover-thruster pads, gullwing canopy, and rear neon lightbar.
	MeshCarHovercar MeshCarStyle = "hovercar"
)

const (
	mcarDefaultStyle  MeshCarStyle = MeshCarSedan
	mcarMinLength     float64      = 0.5
	mcarMaxLength     float64      = 50.0
	mcarNormalEps     float64      = 1e-12
	mcarDefaultLength float64      = 4.4
)

// MeshCarStyles returns all 5 supported vehicle styles in canonical order.
func MeshCarStyles() []MeshCarStyle {
	return []MeshCarStyle{
		MeshCarSedan,
		MeshCarSports,
		MeshCarSUV,
		MeshCarPolice,
		MeshCarHovercar,
	}
}

// MeshCarStyleNames returns the canonical string names of all supported vehicle styles.
func MeshCarStyleNames() []string {
	styles := MeshCarStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// MeshCarDefaultLength returns the realistic canonical length in metres for a vehicle style.
func MeshCarDefaultLength(style MeshCarStyle) float64 {
	switch style {
	case MeshCarSports:
		return 4.45
	case MeshCarSUV:
		return 4.55
	case MeshCarPolice:
		return 4.50
	case MeshCarHovercar:
		return 4.60
	default: // sedan
		return mcarDefaultLength
	}
}

// MeshCarOptions configures BuildMeshCar and WriteMeshCarGLB.
type MeshCarOptions struct {
	// Style selects the vehicle archetype (default "sedan").
	Style MeshCarStyle
	// Length is the optional overall vehicle length in metres (0 uses the realistic ~4.4m style default).
	Length float64
	// Lit enables emissive illumination on headlights, taillights, and police lightbar or hover thrusters (default true).
	Lit bool
	// BodyColor is an optional sRGB #RRGGBB override for the painted car body material.
	BodyColor string
	// GlassColor is an optional sRGB #RRGGBB override for the dark tinted cabin glass material.
	GlassColor string
	// WheelColor is an optional sRGB #RRGGBB override for the matte rubber tire material.
	WheelColor string
}

// DefaultMeshCarOptions returns the default procedural vehicle generator options.
func DefaultMeshCarOptions() MeshCarOptions {
	return MeshCarOptions{
		Style:  mcarDefaultStyle,
		Length: 0,
		Lit:    true,
	}
}

// MeshCarReport summarizes a BuildMeshCar or WriteMeshCarGLB run.
type MeshCarReport struct {
	Output     string         `json:"output,omitempty"`
	Style      MeshCarStyle   `json:"style"`
	Length     float64        `json:"length"`
	Width      float64        `json:"width"`
	Height     float64        `json:"height"`
	Lit        bool           `json:"lit"`
	BodyColor  string         `json:"bodyColor"`
	GlassColor string         `json:"glassColor"`
	WheelColor string         `json:"wheelColor"`
	Meshes     int            `json:"meshes"`
	Vertices   int            `json:"vertices"`
	Triangles  int            `json:"triangles"`
	Materials  []string       `json:"materials"`
	Bounds     scenecore4.Box `json:"bounds"`
	HasUVs     bool           `json:"hasUVs"`
}

type mcarStylePalette struct {
	bodyHex   string
	glassHex  string
	wheelHex  string
	bodyMetal float32
	bodyRough float32
}

func mcarPaletteForStyle(style MeshCarStyle) (mcarStylePalette, bool) {
	switch style {
	case MeshCarSedan:
		return mcarStylePalette{
			bodyHex: "#C83228", glassHex: "#1A2938", wheelHex: "#1E2024",
			bodyMetal: 0.25, bodyRough: 0.22,
		}, true
	case MeshCarSports:
		return mcarStylePalette{
			bodyHex: "#E89B14", glassHex: "#142230", wheelHex: "#1A1C20",
			bodyMetal: 0.35, bodyRough: 0.18,
		}, true
	case MeshCarSUV:
		return mcarStylePalette{
			bodyHex: "#3E5C3A", glassHex: "#1C2A36", wheelHex: "#202224",
			bodyMetal: 0.18, bodyRough: 0.34,
		}, true
	case MeshCarPolice:
		return mcarStylePalette{
			bodyHex: "#1B2436", glassHex: "#162433", wheelHex: "#1D1F22",
			bodyMetal: 0.28, bodyRough: 0.22,
		}, true
	case MeshCarHovercar:
		return mcarStylePalette{
			bodyHex: "#2D3648", glassHex: "#13293D", wheelHex: "#1E2229",
			bodyMetal: 0.45, bodyRough: 0.20,
		}, true
	default:
		return mcarStylePalette{}, false
	}
}

type mcarNormalizedOpts struct {
	style    MeshCarStyle
	length   float64
	lit      bool
	bodyHex  string
	glassHex string
	wheelHex string
	bodyLin  [3]float32
	glassLin [3]float32
	wheelLin [3]float32
	palette  mcarStylePalette
}

func mcarIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcarParseHexColor(raw, fallback, field string) (string, [3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh car: %s %q must be #RRGGBB", field, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh car: invalid hex %s %q", field, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	norm := "#" + strings.ToUpper(hexStr)
	return norm, [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func mcarNormalizeOptions(opts MeshCarOptions) (mcarNormalizedOpts, error) {
	style := MeshCarStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mcarDefaultStyle
	}
	pal, ok := mcarPaletteForStyle(style)
	if !ok {
		return mcarNormalizedOpts{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshCarStyleNames(), ", "), opts.Style)
	}

	length := opts.Length
	if !mcarIsFinite(length) {
		return mcarNormalizedOpts{}, fmt.Errorf("gen mesh car: length must be finite, got %v", opts.Length)
	}
	if length == 0 {
		length = MeshCarDefaultLength(style)
	}
	if length < mcarMinLength || length > mcarMaxLength {
		return mcarNormalizedOpts{}, fmt.Errorf("gen mesh car: length must be 0 or in [%g, %g], got %v", mcarMinLength, mcarMaxLength, opts.Length)
	}

	bodyHex, bodyLin, err := mcarParseHexColor(opts.BodyColor, pal.bodyHex, "body-color")
	if err != nil {
		return mcarNormalizedOpts{}, err
	}
	glassHex, glassLin, err := mcarParseHexColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mcarNormalizedOpts{}, err
	}
	wheelHex, wheelLin, err := mcarParseHexColor(opts.WheelColor, pal.wheelHex, "wheel-color")
	if err != nil {
		return mcarNormalizedOpts{}, err
	}

	return mcarNormalizedOpts{
		style:    style,
		length:   length,
		lit:      opts.Lit,
		bodyHex:  bodyHex,
		glassHex: glassHex,
		wheelHex: wheelHex,
		bodyLin:  bodyLin,
		glassLin: glassLin,
		wheelLin: wheelLin,
		palette:  pal,
	}, nil
}

// mcarVec3 is an internal float64 3D vector for clean deterministic geometry construction.
type mcarVec3 struct{ x, y, z float64 }

func (a mcarVec3) Add(b mcarVec3) mcarVec3 { return mcarVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mcarVec3) Sub(b mcarVec3) mcarVec3 { return mcarVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mcarVec3) Scale(s float64) mcarVec3 { return mcarVec3{a.x * s, a.y * s, a.z * s} }

func (a mcarVec3) Dot(b mcarVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mcarVec3) Cross(b mcarVec3) mcarVec3 {
	return mcarVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mcarVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mcarVec3) Norm() (mcarVec3, bool) {
	l := a.Len()
	if l <= mcarNormalEps {
		return mcarVec3{}, false
	}
	return mcarVec3{a.x / l, a.y / l, a.z / l}, true
}

func (a mcarVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

// mcarPartBuilder accumulates indexed triangle geometry for one PBR material slot.
type mcarPartBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mcarPartBuilder) AddTri(v0, v1, v2 mcarVec3, uv0, uv1, uv2 math3d.Vec2) {
	n, ok := v1.Sub(v0).Cross(v2.Sub(v0)).Norm()
	if !ok {
		return
	}
	n32 := n.To32()
	base := uint32(len(b.pos))
	b.pos = append(b.pos, v0.To32(), v1.To32(), v2.To32())
	b.nrm = append(b.nrm, n32, n32, n32)
	b.uv = append(b.uv, uv0, uv1, uv2)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mcarPartBuilder) addTriSmooth(v0, v1, v2, n0, n1, n2 mcarVec3, uv0, uv1, uv2 math3d.Vec2) {
	faceN, ok := v1.Sub(v0).Cross(v2.Sub(v0)).Norm()
	if !ok {
		return
	}
	nn0, ok0 := n0.Norm()
	if !ok0 {
		nn0 = faceN
	}
	nn1, ok1 := n1.Norm()
	if !ok1 {
		nn1 = faceN
	}
	nn2, ok2 := n2.Norm()
	if !ok2 {
		nn2 = faceN
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, v0.To32(), v1.To32(), v2.To32())
	b.nrm = append(b.nrm, nn0.To32(), nn1.To32(), nn2.To32())
	b.uv = append(b.uv, uv0, uv1, uv2)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mcarPartBuilder) AddQuad(v0, v1, v2, v3 mcarVec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	b.AddTri(v0, v1, v2, uv0, uv1, uv2)
	b.AddTri(v0, v2, v3, uv0, uv2, uv3)
}

func (b *mcarPartBuilder) addQuadDefaultUV(v0, v1, v2, v3 mcarVec3) {
	b.AddQuad(v0, v1, v2, v3,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (b *mcarPartBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y0, y1 := cy-sy*0.5, cy+sy*0.5
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	p000 := mcarVec3{x0, y0, z0}
	p100 := mcarVec3{x1, y0, z0}
	p110 := mcarVec3{x1, y1, z0}
	p010 := mcarVec3{x0, y1, z0}
	p001 := mcarVec3{x0, y0, z1}
	p101 := mcarVec3{x1, y0, z1}
	p111 := mcarVec3{x1, y1, z1}
	p011 := mcarVec3{x0, y1, z1}

	// +Z, -Z, +X, -X, +Y, -Y (all CCW outward)
	b.addQuadDefaultUV(p001, p101, p111, p011)
	b.addQuadDefaultUV(p100, p000, p010, p110)
	b.addQuadDefaultUV(p101, p100, p110, p111)
	b.addQuadDefaultUV(p000, p001, p011, p010)
	b.addQuadDefaultUV(p011, p111, p110, p010)
	b.addQuadDefaultUV(p000, p100, p101, p001)
}

// addTaperedBox appends a frustum/trapezoid box between y0 and y1 with optional top Z shift.
func (b *mcarPartBuilder) AddTaperedBox(cx, y0, y1, cz, sx0, sz0, sx1, sz1, zShiftTop float64) {
	if y1 <= y0 || sx0 <= 0 || sz0 <= 0 || sx1 <= 0 || sz1 <= 0 {
		return
	}
	b00 := mcarVec3{cx - sx0*0.5, y0, cz - sz0*0.5}
	b10 := mcarVec3{cx + sx0*0.5, y0, cz - sz0*0.5}
	b11 := mcarVec3{cx + sx0*0.5, y0, cz + sz0*0.5}
	b01 := mcarVec3{cx - sx0*0.5, y0, cz + sz0*0.5}

	czTop := cz + zShiftTop
	t00 := mcarVec3{cx - sx1*0.5, y1, czTop - sz1*0.5}
	t10 := mcarVec3{cx + sx1*0.5, y1, czTop - sz1*0.5}
	t11 := mcarVec3{cx + sx1*0.5, y1, czTop + sz1*0.5}
	t01 := mcarVec3{cx - sx1*0.5, y1, czTop + sz1*0.5}

	b.addQuadDefaultUV(b01, b11, t11, t01) // +Z
	b.addQuadDefaultUV(b10, b00, t00, t10) // -Z
	b.addQuadDefaultUV(b11, b10, t10, t11) // +X
	b.addQuadDefaultUV(b00, b01, t01, t00) // -X
	b.addQuadDefaultUV(t01, t11, t10, t00) // +Y
	b.addQuadDefaultUV(b00, b10, b11, b01) // -Y
}

// mcarProfilePt is a vertex of a 2D (Z, Y) side silhouette with its own half-width in X.
type mcarProfilePt struct {
	z     float64
	y     float64
	halfW float64
}

// addProfileExtrusion extrudes a closed star-shaped 2D (Z, Y) side profile across X using per-vertex half-widths.
func (b *mcarPartBuilder) addProfileExtrusion(pts []mcarProfilePt) {
	n := len(pts)
	if n < 3 {
		return
	}
	// Copy and ensure CCW ordering in the (Y, Z) plane so (+X) cap normals point +X.
	poly := make([]mcarProfilePt, n)
	copy(poly, pts)
	area2 := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area2 += poly[i].y*poly[j].z - poly[i].z*poly[j].y
	}
	if area2 < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			poly[i], poly[j] = poly[j], poly[i]
		}
	}

	var cy, cz, cw float64
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range poly {
		cy += p.y
		cz += p.z
		cw += p.halfW
		if p.z < minZ {
			minZ = p.z
		}
		if p.z > maxZ {
			maxZ = p.z
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	cy /= float64(n)
	cz /= float64(n)
	cw /= float64(n)

	spanZ := math.Max(maxZ-minZ, 1e-4)
	spanY := math.Max(maxY-minY, 1e-4)
	sideUV := func(z, y float64) math3d.Vec2 {
		return math3d.Vec2{X: float32((z - minZ) / spanZ), Y: float32((y - minY) / spanY)}
	}

	cR := mcarVec3{cw, cy, cz}
	cL := mcarVec3{-cw, cy, cz}
	cUV := sideUV(cz, cy)

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0, p1 := poly[i], poly[j]
		r0 := mcarVec3{p0.halfW, p0.y, p0.z}
		r1 := mcarVec3{p1.halfW, p1.y, p1.z}
		l0 := mcarVec3{-p0.halfW, p0.y, p0.z}
		l1 := mcarVec3{-p1.halfW, p1.y, p1.z}

		uv0 := sideUV(p0.z, p0.y)
		uv1 := sideUV(p1.z, p1.y)

		// +X side cap
		b.AddTri(cR, r0, r1, cUV, uv0, uv1)
		// -X side cap
		b.AddTri(cL, l1, l0, cUV, uv1, uv0)
		// Perimeter quad (outward in Y/Z)
		u0 := float32(i) / float32(n)
		u1 := float32(i+1) / float32(n)
		b.AddQuad(l0, l1, r1, r0,
			math3d.Vec2{X: 0, Y: u0},
			math3d.Vec2{X: 0, Y: u1},
			math3d.Vec2{X: 1, Y: u1},
			math3d.Vec2{X: 1, Y: u0},
		)
	}
}

// addCylinderX appends a capped cylinder aligned along the X axis (axle direction) with smooth radial tread normals.
func (b *mcarPartBuilder) AddCylinderX(cx, cy, cz, rL, rR, width float64, segs int) {
	if width <= 0 || (rL <= 0 && rR <= 0) || segs < 3 {
		return
	}
	xL := cx - width*0.5
	xR := cx + width*0.5
	cL := mcarVec3{xL, cy, cz}
	cR := mcarVec3{xR, cy, cz}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pL0 := mcarVec3{xL, cy + rL*c0, cz + rL*s0}
		pL1 := mcarVec3{xL, cy + rL*c1, cz + rL*s1}
		pR0 := mcarVec3{xR, cy + rR*c0, cz + rR*s0}
		pR1 := mcarVec3{xR, cy + rR*c1, cz + rR*s1}

		n0 := mcarVec3{0, c0, s0}
		n1 := mcarVec3{0, c1, s1}

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		// Smooth radial side quad: (pL0, pL1, pR1, pR0)
		b.addTriSmooth(pL0, pL1, pR1, n0, n1, n1,
			math3d.Vec2{X: 0, Y: u0}, math3d.Vec2{X: 0, Y: u1}, math3d.Vec2{X: 1, Y: u1})
		b.addTriSmooth(pL0, pR1, pR0, n0, n1, n0,
			math3d.Vec2{X: 0, Y: u0}, math3d.Vec2{X: 1, Y: u1}, math3d.Vec2{X: 1, Y: u0})

		// Flat end caps
		uvC := math3d.Vec2{X: 0.5, Y: 0.5}
		uv0 := math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)}
		uv1 := math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)}
		if rR > 0 {
			b.AddTri(cR, pR0, pR1, uvC, uv0, uv1)
		}
		if rL > 0 {
			b.AddTri(cL, pL1, pL0, uvC, uv1, uv0)
		}
	}
}

// addCylinderY appends a capped vertical cylinder along the Y axis.
func (b *mcarPartBuilder) AddCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if y1 <= y0 || (rBot <= 0 && rTop <= 0) || segs < 3 {
		return
	}
	cBot := mcarVec3{cx, y0, cz}
	cTop := mcarVec3{cx, y1, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := mcarVec3{cx + rBot*c0, y0, cz + rBot*s0}
		b1 := mcarVec3{cx + rBot*c1, y0, cz + rBot*s1}
		t0 := mcarVec3{cx + rTop*c0, y1, cz + rTop*s0}
		t1 := mcarVec3{cx + rTop*c1, y1, cz + rTop*s1}

		n0 := mcarVec3{c0, 0, s0}
		n1 := mcarVec3{c1, 0, s1}
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b.addTriSmooth(b0, t0, t1, n0, n0, n1,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		b.addTriSmooth(b0, t1, b1, n0, n1, n1,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u1, Y: 0})

		uvC := math3d.Vec2{X: 0.5, Y: 0.5}
		uv0 := math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)}
		uv1 := math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)}
		if rTop > 0 {
			b.AddTri(cTop, t1, t0, uvC, uv1, uv0)
		}
		if rBot > 0 {
			b.AddTri(cBot, b0, b1, uvC, uv0, uv1)
		}
	}
}

// addCylinderZ appends a capped cylinder aligned along the Z axis (for exhausts and rear spare tires).
func (b *mcarPartBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if z1 <= z0 || (r0 <= 0 && r1 <= 0) || segs < 3 {
		return
	}
	c0Pt := mcarVec3{cx, cy, z0}
	c1Pt := mcarVec3{cx, cy, z1}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		f0 := mcarVec3{cx + r0*c0, cy + r0*s0, z0}
		f1 := mcarVec3{cx + r0*c1, cy + r0*s1, z0}
		k0 := mcarVec3{cx + r1*c0, cy + r1*s0, z1}
		k1 := mcarVec3{cx + r1*c1, cy + r1*s1, z1}

		n0 := mcarVec3{c0, s0, 0}
		n1 := mcarVec3{c1, s1, 0}
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b.addTriSmooth(f0, f1, k1, n0, n1, n1,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1})
		b.addTriSmooth(f0, k1, k0, n0, n1, n0,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})

		uvC := math3d.Vec2{X: 0.5, Y: 0.5}
		uv0 := math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)}
		uv1 := math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)}
		if r1 > 0 {
			b.AddTri(c1Pt, k0, k1, uvC, uv0, uv1)
		}
		if r0 > 0 {
			b.AddTri(c0Pt, f1, f0, uvC, uv1, uv0)
		}
	}
}

// addOrientedBox appends a rectangular bar between p0 and p1 with cross-section (2*halfW x 2*halfH).
func (b *mcarPartBuilder) AddOrientedBox(p0, p1 mcarVec3, halfW, halfH float64) {
	axis, ok := p1.Sub(p0).Norm()
	if !ok || halfW <= 0 || halfH <= 0 {
		return
	}
	up := mcarVec3{0, 1, 0}
	if math.Abs(axis.Dot(up)) > 0.95 {
		up = mcarVec3{1, 0, 0}
	}
	right, ok := axis.Cross(up).Norm()
	if !ok {
		return
	}
	orthoUp := right.Cross(axis)

	rVec := right.Scale(halfW)
	uVec := orthoUp.Scale(halfH)

	a0 := p0.Sub(rVec).Sub(uVec)
	a1 := p0.Add(rVec).Sub(uVec)
	a2 := p0.Add(rVec).Add(uVec)
	a3 := p0.Sub(rVec).Add(uVec)

	b0 := p1.Sub(rVec).Sub(uVec)
	b1 := p1.Add(rVec).Sub(uVec)
	b2 := p1.Add(rVec).Add(uVec)
	b3 := p1.Sub(rVec).Add(uVec)

	// Side faces (CCW outward when viewed from outside)
	b.addQuadDefaultUV(a0, b0, b1, a1)
	b.addQuadDefaultUV(a1, b1, b2, a2)
	b.addQuadDefaultUV(a2, b2, b3, a3)
	b.addQuadDefaultUV(a3, b3, b0, a0)
	// End caps
	b.addQuadDefaultUV(a0, a1, a2, a3)
	b.addQuadDefaultUV(b0, b3, b2, b1)
}

// mcarBuilders holds the per-material geometry accumulators for a vehicle.
type mcarBuilders struct {
	body      mcarPartBuilder
	glass     mcarPartBuilder
	tire      mcarPartBuilder
	rim       mcarPartBuilder
	trim      mcarPartBuilder
	headlight mcarPartBuilder
	taillight mcarPartBuilder
	accent    mcarPartBuilder
}

// mcarAddSpokedWheel creates a stylized low-poly rubber tire with metallic rim barrel, spokes, and hubcap.
// The wheel is centered at (cx, radius, cz) so its lowest point rests at Y = 0.
func mcarAddSpokedWheel(bs *mcarBuilders, cx, radius, cz, width float64, spokes int, sideSign float64) {
	cy := radius
	segs := 16
	bevelW := width * 0.14
	innerW := width - 2*bevelW
	treadR := radius
	shoulderR := radius * 0.94

	// Main rubber tread + beveled sidewalls
	bs.tire.AddCylinderX(cx, cy, cz, treadR, treadR, innerW, segs)
	bs.tire.AddCylinderX(cx-innerW*0.5-bevelW*0.5, cy, cz, shoulderR, treadR, bevelW, segs)
	bs.tire.AddCylinderX(cx+innerW*0.5+bevelW*0.5, cy, cz, treadR, shoulderR, bevelW, segs)

	// Metallic rim dish + hubcap on the outer face
	rimR := radius * 0.62
	rimW := width * 0.86
	bs.rim.AddCylinderX(cx, cy, cz, rimR, rimR, rimW, segs)

	outerFaceX := cx + sideSign*(width*0.44)
	hubR := radius * 0.20
	bs.rim.AddCylinderX(outerFaceX, cy, cz, hubR, hubR, width*0.14, 10)

	// Radial metallic spokes on the outer face
	if spokes < 3 {
		spokes = 5
	}
	spokeHalfW := radius * 0.055
	spokeHalfH := width * 0.05
	for i := 0; i < spokes; i++ {
		ang := 2 * math.Pi * float64(i) / float64(spokes)
		p0 := mcarVec3{outerFaceX, cy + hubR*0.6*math.Cos(ang), cz + hubR*0.6*math.Sin(ang)}
		p1 := mcarVec3{outerFaceX, cy + rimR*0.92*math.Cos(ang), cz + rimR*0.92*math.Sin(ang)}
		bs.rim.AddOrientedBox(p0, p1, spokeHalfH, spokeHalfW)
	}
}

// mcarAddWheelArch adds a sculpted semicircular fender flare arching over a wheel well.
func mcarAddWheelArch(archBuilder, linerBuilder *mcarPartBuilder, sideSign, bodyHalfW, cy, cz, radius, flareOut, flareThick float64, segs int) {
	if segs < 6 {
		segs = 8
	}
	rIn := radius
	rOut := radius + flareThick
	xIn := sideSign * (bodyHalfW - 0.04)
	xOut := sideSign * (bodyHalfW + flareOut)
	if xIn > xOut {
		xIn, xOut = xOut, xIn
	}

	// Semicircular arch from -12 deg to 192 deg around wheel center
	startAng := -0.06 * math.Pi
	endAng := 1.06 * math.Pi
	for i := 0; i < segs; i++ {
		t0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		t1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		// z = cos, y = sin so arch rises above wheel
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		inL0 := mcarVec3{xIn, cy + rIn*s0, cz + rIn*c0}
		inL1 := mcarVec3{xIn, cy + rIn*s1, cz + rIn*c1}
		inR0 := mcarVec3{xOut, cy + rIn*s0, cz + rIn*c0}
		inR1 := mcarVec3{xOut, cy + rIn*s1, cz + rIn*c1}

		outL0 := mcarVec3{xIn, cy + rOut*s0, cz + rOut*c0}
		outL1 := mcarVec3{xIn, cy + rOut*s1, cz + rOut*c1}
		outR0 := mcarVec3{xOut, cy + rOut*s0, cz + rOut*c0}
		outR1 := mcarVec3{xOut, cy + rOut*s1, cz + rOut*c1}

		// Outer lip
		archBuilder.addQuadDefaultUV(outL0, outR0, outR1, outL1)
		// Inner arch lip
		archBuilder.addQuadDefaultUV(inR0, inL0, inL1, inR1)
		// +X face
		archBuilder.addQuadDefaultUV(inR0, inR1, outR1, outR0)
		// -X face
		archBuilder.addQuadDefaultUV(outL0, outL1, inL1, inL0)
	}

	// Dark inner wheel-well backing box
	if linerBuilder != nil {
		linerBuilder.AddBox(sideSign*(bodyHalfW-0.16), cy+radius*0.18, cz, 0.24, radius*1.45, radius*1.85)
	}
}

// mcarAddSideMirror adds a sleek low-poly wing mirror on a stalk.
func mcarAddSideMirror(bs *mcarBuilders, sideSign, xBase, yBase, zPos float64) {
	p0 := mcarVec3{sideSign * xBase, yBase, zPos}
	p1 := mcarVec3{sideSign * (xBase + 0.11), yBase + 0.04, zPos - 0.03}
	bs.trim.AddOrientedBox(p0, p1, 0.02, 0.02)
	bs.body.AddBox(sideSign*(xBase+0.15), yBase+0.05, zPos-0.04, 0.14, 0.08, 0.10)
}

// mcarBuildSedanBase builds a 4-door sedan chassis (used by both sedan and police cruiser).
func mcarBuildSedanBase(bs *mcarBuilders, isPolice bool) {
	halfW := 0.90
	wheelR := 0.33
	wheelW := 0.22
	frontZ := 1.32
	rearZ := -1.30
	axleX := 0.80

	// 4 spoked wheels grounded at Y = 0
	for _, s := range []float64{-1, 1} {
		mcarAddSpokedWheel(bs, s*axleX, wheelR, frontZ, wheelW, 6, s)
		mcarAddSpokedWheel(bs, s*axleX, wheelR, rearZ, wheelW, 6, s)
		mcarAddWheelArch(&bs.body, &bs.trim, s, halfW, wheelR, frontZ, wheelR+0.06, 0.045, 0.06, 8)
		mcarAddWheelArch(&bs.body, &bs.trim, s, halfW, wheelR, rearZ, wheelR+0.06, 0.045, 0.06, 8)
	}

	// Sculpted lower car body side profile (Z, Y, halfW)
	bs.body.addProfileExtrusion([]mcarProfilePt{
		{z: -2.14, y: 0.28, halfW: halfW * 0.92},
		{z: -2.18, y: 0.58, halfW: halfW * 0.95},
		{z: -2.06, y: 0.86, halfW: halfW * 0.93},
		{z: -1.32, y: 0.90, halfW: halfW},
		{z: 1.05, y: 0.89, halfW: halfW},
		{z: 1.98, y: 0.78, halfW: halfW * 0.95},
		{z: 2.18, y: 0.56, halfW: halfW * 0.92},
		{z: 2.14, y: 0.26, halfW: halfW * 0.90},
		{z: 1.65, y: 0.23, halfW: halfW * 0.94},
		{z: -1.65, y: 0.24, halfW: halfW * 0.94},
	})

	// Upper greenhouse cabin (tapered inward at the roof for realistic tumblehome)
	cabinBuilder := &bs.body
	if isPolice {
		// Classic white/light patrol roof contrast
		cabinBuilder = &bs.rim
	}
	cabinBuilder.addProfileExtrusion([]mcarProfilePt{
		{z: -1.40, y: 0.88, halfW: halfW * 0.91},
		{z: -0.92, y: 1.44, halfW: halfW * 0.74},
		{z: 0.42, y: 1.44, halfW: halfW * 0.74},
		{z: 1.04, y: 0.88, halfW: halfW * 0.91},
	})

	// Tinted cabin glass shell slightly inset in Z and proud on sides/windshield
	bs.glass.addProfileExtrusion([]mcarProfilePt{
		{z: -1.36, y: 0.92, halfW: halfW * 0.925},
		{z: -0.92, y: 1.38, halfW: halfW * 0.76},
		{z: 0.40, y: 1.38, halfW: halfW * 0.76},
		{z: 1.00, y: 0.92, halfW: halfW * 0.925},
	})

	// B-pillar and C-pillar window dividers + side mirrors + door handles
	for _, s := range []float64{-1, 1} {
		// B-pillar between front and rear doors
		bs.trim.AddOrientedBox(
			mcarVec3{s * (halfW * 0.92), 0.90, -0.18},
			mcarVec3{s * (halfW * 0.76), 1.41, -0.22},
			0.025, 0.05,
		)
		// A-pillar trim
		bs.trim.AddOrientedBox(
			mcarVec3{s * (halfW * 0.91), 0.89, 1.01},
			mcarVec3{s * (halfW * 0.75), 1.42, 0.41},
			0.025, 0.04,
		)
		// C-pillar trim
		bs.trim.AddOrientedBox(
			mcarVec3{s * (halfW * 0.91), 0.89, -1.37},
			mcarVec3{s * (halfW * 0.75), 1.42, -0.91},
			0.025, 0.05,
		)
		// Door handles (front & rear)
		bs.trim.AddBox(s*(halfW+0.015), 0.78, 0.15, 0.03, 0.035, 0.14)
		bs.trim.AddBox(s*(halfW+0.015), 0.78, -0.62, 0.03, 0.035, 0.14)
		// Side mirrors
		mcarAddSideMirror(bs, s, halfW*0.92, 0.90, 0.72)
	}

	// Patrol door white accent panels for police cruiser
	if isPolice {
		for _, s := range []float64{-1, 1} {
			bs.rim.AddBox(s*(halfW+0.008), 0.58, -0.15, 0.016, 0.54, 1.48)
		}
	}

	// Front & rear bumpers
	bs.trim.AddBox(0, 0.34, 2.18, halfW*1.86, 0.18, 0.12)
	bs.trim.AddBox(0, 0.36, -2.18, halfW*1.88, 0.20, 0.12)
	// Side rocker skirts
	for _, s := range []float64{-1, 1} {
		bs.trim.AddBox(s*(halfW-0.02), 0.25, 0.01, 0.08, 0.08, 1.82)
	}

	// Front grille + horizontal chrome slats
	bs.trim.AddBox(0, 0.56, 2.18, 0.86, 0.22, 0.06)
	for _, gy := range []float64{0.50, 0.56, 0.62} {
		bs.rim.AddBox(0, gy, 2.21, 0.80, 0.022, 0.02)
	}

	// Glowing headlights & taillights
	for _, s := range []float64{-1, 1} {
		bs.headlight.AddBox(s*0.64, 0.62, 2.17, 0.30, 0.14, 0.06)
		bs.taillight.AddBox(s*0.64, 0.68, -2.17, 0.34, 0.13, 0.06)
	}

	// Rear license plate + dual exhaust tips
	bs.rim.AddBox(0, 0.52, -2.19, 0.38, 0.14, 0.02)
	bs.rim.AddCylinderZ(-0.46, 0.26, -2.26, -2.06, 0.04, 0.04, 8)
	bs.rim.AddCylinderZ(0.46, 0.26, -2.26, -2.06, 0.04, 0.04, 8)

	// Police-specific rooftop red/blue lightbar, front push-bumper, and radio antenna
	if isPolice {
		// Rooftop lightbar mount & housing
		barY := 1.50
		barZ := -0.18
		for _, s := range []float64{-1, 1} {
			bs.trim.AddBox(s*0.44, 1.45, barZ, 0.08, 0.07, 0.18)
		}
		bs.trim.AddBox(0, barY, barZ, 1.06, 0.04, 0.20)
		// Red left half, white/chrome center divider, blue right half
		bs.taillight.AddBox(-0.30, barY+0.06, barZ, 0.42, 0.11, 0.18)
		bs.rim.AddBox(0, barY+0.06, barZ, 0.18, 0.11, 0.18)
		bs.accent.AddBox(0.30, barY+0.06, barZ, 0.42, 0.11, 0.18)

		// Front steel push-bumper bar
		for _, s := range []float64{-1, 1} {
			bs.trim.AddBox(s*0.42, 0.50, 2.28, 0.07, 0.44, 0.10)
			bs.trim.AddBox(s*0.42, 0.36, 2.22, 0.07, 0.08, 0.14)
		}
		bs.trim.AddBox(0, 0.64, 2.29, 0.90, 0.06, 0.07)
		bs.trim.AddBox(0, 0.44, 2.29, 0.90, 0.06, 0.07)

		// Rear trunk whip antenna
		bs.trim.AddCylinderY(-0.62, 0.88, 1.62, -1.78, 0.012, 0.005, 6)
	}
}

// mcarBuildSports builds a low-slung wide aerodynamic supercar/coupe.
func mcarBuildSports(bs *mcarBuilders) {
	halfW := 0.99
	frontR, frontW := 0.33, 0.25
	rearR, rearW := 0.35, 0.30
	frontZ := 1.34
	rearZ := -1.32

	// 4 wide low-profile supercar wheels grounded at Y = 0
	for _, s := range []float64{-1, 1} {
		mcarAddSpokedWheel(bs, s*0.85, frontR, frontZ, frontW, 8, s)
		mcarAddSpokedWheel(bs, s*0.84, rearR, rearZ, rearW, 8, s)
		mcarAddWheelArch(&bs.body, &bs.trim, s, halfW, frontR, frontZ, frontR+0.05, 0.04, 0.055, 10)
		mcarAddWheelArch(&bs.body, &bs.trim, s, halfW, rearR, rearZ, rearR+0.05, 0.05, 0.06, 10)
	}

	// Low aerodynamic wedge chassis
	bs.body.addProfileExtrusion([]mcarProfilePt{
		{z: -2.20, y: 0.22, halfW: halfW * 0.94},
		{z: -2.22, y: 0.72, halfW: halfW * 0.96},
		{z: -1.65, y: 0.80, halfW: halfW},
		{z: -0.60, y: 0.76, halfW: halfW},
		{z: 1.05, y: 0.70, halfW: halfW * 0.98},
		{z: 2.02, y: 0.52, halfW: halfW * 0.93},
		{z: 2.22, y: 0.30, halfW: halfW * 0.88},
		{z: 2.16, y: 0.16, halfW: halfW * 0.90},
		{z: 1.55, y: 0.14, halfW: halfW * 0.94},
		{z: -1.70, y: 0.15, halfW: halfW * 0.94},
	})

	// Steeply raked teardrop coupe canopy
	bs.body.addProfileExtrusion([]mcarProfilePt{
		{z: -1.45, y: 0.76, halfW: halfW * 0.84},
		{z: -0.65, y: 1.18, halfW: halfW * 0.66},
		{z: 0.28, y: 1.17, halfW: halfW * 0.66},
		{z: 1.18, y: 0.68, halfW: halfW * 0.86},
	})

	// Wrap-around dark tinted canopy glass
	bs.glass.addProfileExtrusion([]mcarProfilePt{
		{z: -1.38, y: 0.79, halfW: halfW * 0.855},
		{z: -0.64, y: 1.14, halfW: halfW * 0.68},
		{z: 0.26, y: 1.13, halfW: halfW * 0.68},
		{z: 1.14, y: 0.71, halfW: halfW * 0.875},
	})

	// Front carbon splitter, side skirts, side air intakes, and wing mirrors
	bs.trim.AddBox(0, 0.16, 2.20, halfW*1.84, 0.05, 0.22)
	for _, s := range []float64{-1, 1} {
		bs.trim.AddBox(s*(halfW-0.01), 0.17, 0.0, 0.08, 0.06, 1.88)
		// Sculpted side engine air intake scoop
		bs.trim.AddBox(s*(halfW+0.01), 0.50, -0.52, 0.06, 0.24, 0.56)
		mcarAddSideMirror(bs, s, halfW*0.86, 0.76, 0.68)
	}

	// Rear diffuser with vertical aerodynamic strakes + quad exhaust tips
	bs.trim.AddBox(0, 0.24, -2.20, halfW*1.76, 0.18, 0.12)
	for _, fx := range []float64{-0.56, -0.28, 0.0, 0.28, 0.56} {
		bs.trim.AddBox(fx, 0.21, -2.23, 0.03, 0.14, 0.16)
	}
	for _, ex := range []float64{-0.42, -0.30, 0.30, 0.42} {
		bs.rim.AddCylinderZ(ex, 0.25, -2.30, -2.12, 0.038, 0.038, 8)
	}

	// Elevated rear spoiler wing on twin pylons with side endplates
	wingY := 1.06
	wingZ := -2.06
	bs.body.AddTaperedBox(0, wingY, wingY+0.05, wingZ, halfW*1.86, 0.28, halfW*1.82, 0.26, -0.02)
	for _, s := range []float64{-1, 1} {
		bs.trim.AddOrientedBox(
			mcarVec3{s * 0.48, 0.76, -1.94},
			mcarVec3{s * 0.48, wingY + 0.01, wingZ},
			0.025, 0.07,
		)
		// Wing endplates
		bs.trim.AddBox(s*(halfW*0.93), wingY+0.02, wingZ, 0.035, 0.18, 0.34)
	}

	// Slim angular glowing headlights & full-width rear LED taillight strip
	for _, s := range []float64{-1, 1} {
		bs.headlight.AddBox(s*0.68, 0.48, 2.16, 0.36, 0.08, 0.08)
	}
	bs.taillight.AddBox(0, 0.64, -2.22, halfW*1.68, 0.09, 0.05)
}

// mcarBuildSUV builds a boxy off-road 4x4 utility SUV with roof rack and rear spare tire.
func mcarBuildSUV(bs *mcarBuilders) {
	halfW := 0.96
	wheelR := 0.41
	wheelW := 0.28
	frontZ := 1.38
	rearZ := -1.32
	axleX := 0.84

	// 4 chunky off-road tires grounded at Y = 0
	for _, s := range []float64{-1, 1} {
		mcarAddSpokedWheel(bs, s*axleX, wheelR, frontZ, wheelW, 5, s)
		mcarAddSpokedWheel(bs, s*axleX, wheelR, rearZ, wheelW, 5, s)
		// Bold dark off-road fender flares
		mcarAddWheelArch(&bs.trim, &bs.trim, s, halfW, wheelR, frontZ, wheelR+0.08, 0.08, 0.08, 6)
		mcarAddWheelArch(&bs.trim, &bs.trim, s, halfW, wheelR, rearZ, wheelR+0.08, 0.08, 0.08, 6)
	}

	// High-clearance boxy lower body
	bs.body.addProfileExtrusion([]mcarProfilePt{
		{z: -2.14, y: 0.42, halfW: halfW * 0.96},
		{z: -2.16, y: 1.06, halfW: halfW * 0.98},
		{z: 1.08, y: 1.06, halfW: halfW},
		{z: 2.12, y: 1.02, halfW: halfW * 0.96},
		{z: 2.20, y: 0.62, halfW: halfW * 0.95},
		{z: 2.12, y: 0.40, halfW: halfW * 0.92},
		{z: 1.72, y: 0.36, halfW: halfW * 0.94},
		{z: -1.72, y: 0.36, halfW: halfW * 0.94},
	})

	// Tall boxy 4x4 cabin
	bs.body.addProfileExtrusion([]mcarProfilePt{
		{z: -2.10, y: 1.05, halfW: halfW * 0.95},
		{z: -1.96, y: 1.78, halfW: halfW * 0.88},
		{z: 0.72, y: 1.78, halfW: halfW * 0.88},
		{z: 1.12, y: 1.05, halfW: halfW * 0.95},
	})

	// Tinted cabin windows
	bs.glass.addProfileExtrusion([]mcarProfilePt{
		{z: -2.06, y: 1.12, halfW: halfW * 0.965},
		{z: -1.94, y: 1.70, halfW: halfW * 0.90},
		{z: 0.68, y: 1.70, halfW: halfW * 0.90},
		{z: 1.08, y: 1.12, halfW: halfW * 0.965},
	})

	// Pillars, side running boards, mirrors, and door handles
	for _, s := range []float64{-1, 1} {
		// B-pillar and C-pillar
		bs.trim.AddBox(s*(halfW*0.94), 1.41, -0.15, 0.05, 0.66, 0.11)
		bs.trim.AddBox(s*(halfW*0.94), 1.41, -1.12, 0.05, 0.66, 0.11)
		// Running boards
		bs.trim.AddBox(s*(halfW+0.05), 0.36, 0.03, 0.16, 0.06, 1.65)
		// Mirrors
		mcarAddSideMirror(bs, s, halfW*0.95, 1.10, 0.80)
		// Door handles
		bs.trim.AddBox(s*(halfW+0.015), 0.94, 0.12, 0.03, 0.04, 0.15)
		bs.trim.AddBox(s*(halfW+0.015), 0.94, -0.78, 0.03, 0.04, 0.15)
	}

	// Roof rack rails + 3 crossbars
	roofY := 1.78
	for _, s := range []float64{-1, 1} {
		rx := s * (halfW * 0.74)
		bs.trim.AddBox(rx, roofY+0.09, -0.64, 0.055, 0.05, 2.32)
		for _, pz := range []float64{-1.68, -0.64, 0.42} {
			bs.trim.AddBox(rx, roofY+0.04, pz, 0.05, 0.08, 0.07)
		}
	}
	for _, cz := range []float64{-1.60, -0.64, 0.34} {
		bs.rim.AddBox(0, roofY+0.09, cz, halfW*1.48, 0.035, 0.06)
	}

	// Rear-mounted full-size spare tire on tailgate
	spareZ0 := -2.42
	spareZ1 := -2.16
	bs.tire.AddCylinderZ(0, 0.96, spareZ0, spareZ1, 0.39, 0.39, 16)
	bs.rim.AddCylinderZ(0, 0.96, spareZ0-0.01, spareZ1-0.02, 0.23, 0.23, 12)
	bs.trim.AddBox(0, 0.96, -2.15, 0.22, 0.22, 0.10)

	// Rugged front & rear bumpers + front skid plate
	bs.trim.AddBox(0, 0.46, 2.22, halfW*2.02, 0.22, 0.16)
	bs.trim.AddBox(0, 0.46, -2.20, halfW*2.02, 0.22, 0.14)
	bs.rim.AddTaperedBox(0, 0.32, 0.44, 2.16, 0.88, 0.22, 0.84, 0.14, 0.06)

	// Classic vertical-slat 4x4 grille
	bs.trim.AddBox(0, 0.78, 2.20, 0.96, 0.34, 0.06)
	for _, sx := range []float64{-0.36, -0.24, -0.12, 0.0, 0.12, 0.24, 0.36} {
		bs.rim.AddBox(sx, 0.78, 2.23, 0.035, 0.28, 0.03)
	}

	// Boxy/round glowing headlights & vertical rear taillights
	for _, s := range []float64{-1, 1} {
		bs.headlight.AddCylinderZ(s*0.68, 0.80, 2.14, 2.23, 0.12, 0.12, 12)
		bs.taillight.AddBox(s*0.80, 0.84, -2.18, 0.16, 0.32, 0.06)
	}
}

// mcarBuildHovercar builds a cyberpunk wedge-shaped spinner hovercar grounded on underside skids at Y = 0.
func mcarBuildHovercar(bs *mcarBuilders) {
	halfW := 1.04

	// Grounded twin underside landing skids (rubberized pads resting at Y = 0)
	for _, s := range []float64{-1, 1} {
		bs.tire.AddBox(s*0.76, 0.04, 0.02, 0.16, 0.08, 3.10)
		// Forward & rear skid struts connecting to hull
		bs.trim.AddBox(s*0.76, 0.12, 1.24, 0.12, 0.12, 0.26)
		bs.trim.AddBox(s*0.76, 0.12, -1.24, 0.12, 0.12, 0.26)
	}

	// 4 recessed glowing underside hover-thruster pads inside dark metallic housings
	for _, s := range []float64{-1, 1} {
		for _, tz := range []float64{1.28, -1.24} {
			tx := s * 0.74
			bs.trim.AddCylinderY(tx, 0.08, 0.26, tz, 0.32, 0.36, 12)
			bs.accent.AddCylinderY(tx, 0.05, 0.11, tz, 0.25, 0.27, 12)
		}
	}

	// Main chiseled cyberpunk wedge spinner hull
	bs.body.addProfileExtrusion([]mcarProfilePt{
		{z: -2.28, y: 0.30, halfW: halfW * 0.94},
		{z: -2.30, y: 0.78, halfW: halfW * 0.92},
		{z: -1.40, y: 0.88, halfW: halfW},
		{z: 0.45, y: 0.76, halfW: halfW * 0.98},
		{z: 2.10, y: 0.50, halfW: halfW * 0.82},
		{z: 2.30, y: 0.32, halfW: halfW * 0.72},
		{z: 2.18, y: 0.18, halfW: halfW * 0.76},
		{z: -2.05, y: 0.20, halfW: halfW * 0.88},
	})

	// Twin forward spinner nose sponsons & side thruster nacelle pods
	for _, s := range []float64{-1, 1} {
		// Side hover nacelle pod
		bs.body.AddTaperedBox(s*0.98, 0.22, 0.62, -0.05, 0.28, 3.00, 0.22, 2.72, -0.06)
		// Glowing side intake neon accent strip
		bs.accent.AddBox(s*1.11, 0.44, 0.10, 0.035, 0.06, 1.55)
		// Rear vertical stabilizer fins
		bs.body.AddTaperedBox(s*0.86, 0.74, 1.04, -1.86, 0.08, 0.76, 0.05, 0.42, -0.14)
	}

	// Forward-swept gullwing cabin canopy (faceted dark tinted glass + central spine rib)
	bs.glass.addProfileExtrusion([]mcarProfilePt{
		{z: -1.25, y: 0.80, halfW: halfW * 0.78},
		{z: -0.50, y: 1.28, halfW: halfW * 0.56},
		{z: 0.48, y: 1.24, halfW: halfW * 0.54},
		{z: 1.48, y: 0.66, halfW: halfW * 0.74},
	})
	// Gullwing center spine & seam ribs
	bs.trim.addProfileExtrusion([]mcarProfilePt{
		{z: -1.30, y: 0.82, halfW: 0.06},
		{z: -0.52, y: 1.31, halfW: 0.055},
		{z: 0.50, y: 1.27, halfW: 0.055},
		{z: 1.52, y: 0.68, halfW: 0.06},
	})
	for _, s := range []float64{-1, 1} {
		// Gullwing door seam frame
		bs.trim.AddOrientedBox(
			mcarVec3{s * (halfW * 0.77), 0.78, 0.42},
			mcarVec3{s * (halfW * 0.56), 1.25, 0.30},
			0.025, 0.035,
		)
	}

	// Rear thruster exhaust vents
	bs.trim.AddBox(0, 0.44, -2.28, halfW*1.58, 0.24, 0.10)
	for _, rx := range []float64{-0.46, 0.0, 0.46} {
		bs.rim.AddBox(rx, 0.44, -2.31, 0.30, 0.14, 0.06)
	}

	// Glowing front laser-strip headlights & full-width rear cyberpunk neon lightbar
	bs.headlight.AddBox(0, 0.42, 2.28, halfW*1.32, 0.06, 0.06)
	bs.taillight.AddBox(0, 0.66, -2.30, halfW*1.76, 0.09, 0.06)
}

// BuildMeshCar generates a procedural multi-material stylized low-poly vehicle mesh grounded at Y = 0 facing +Z.
func BuildMeshCar(opts MeshCarOptions) (*scenemodel.Built, MeshCarReport, error) {
	cfg, err := mcarNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCarReport{}, err
	}

	var bs mcarBuilders
	switch cfg.style {
	case MeshCarSedan:
		mcarBuildSedanBase(&bs, false)
	case MeshCarSports:
		mcarBuildSports(&bs)
	case MeshCarSUV:
		mcarBuildSUV(&bs)
	case MeshCarPolice:
		mcarBuildSedanBase(&bs, true)
	case MeshCarHovercar:
		mcarBuildHovercar(&bs)
	}

	allBuilders := []*mcarPartBuilder{
		&bs.body, &bs.glass, &bs.tire, &bs.rim,
		&bs.trim, &bs.headlight, &bs.taillight, &bs.accent,
	}

	// Normalize grounding (minY == 0), center X/Z, and scale uniformly to requested length.
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, b := range allBuilders {
		for _, p := range b.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !mcarIsFinite(minY) || !mcarIsFinite(maxZ) || maxZ <= minZ {
		return nil, MeshCarReport{}, fmt.Errorf("gen mesh car: generated empty geometry for style %q", cfg.style)
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	scale := cfg.length / (maxZ - minZ)

	for _, b := range allBuilders {
		for i, p := range b.pos {
			b.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * scale),
				Y: float32((float64(p.Y) - minY) * scale),
				Z: float32((float64(p.Z) - cz) * scale),
			}
		}
	}

	var headEmissive, tailEmissive, accentEmissive math3d.Vec3
	var accentBase math3d.Vec4
	if cfg.style == MeshCarHovercar {
		accentBase = math3d.Vec4{X: 0.02, Y: 0.72, Z: 0.95, W: 1}
		if cfg.lit {
			accentEmissive = math3d.Vec3{X: 0.20, Y: 2.40, Z: 3.20}
		}
	} else {
		// Police blue lightbar
		accentBase = math3d.Vec4{X: 0.03, Y: 0.18, Z: 0.95, W: 1}
		if cfg.lit {
			accentEmissive = math3d.Vec3{X: 0.20, Y: 0.85, Z: 3.20}
		}
	}
	if cfg.lit {
		headEmissive = math3d.Vec3{X: 3.0, Y: 2.85, Z: 2.30}
		tailEmissive = math3d.Vec3{X: 2.6, Y: 0.14, Z: 0.12}
	}

	type matSlot struct {
		name      string
		builder   *mcarPartBuilder
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}
	slots := []matSlot{
		{
			name:      "car_body",
			builder:   &bs.body,
			color:     math3d.Vec4{X: cfg.bodyLin[0], Y: cfg.bodyLin[1], Z: cfg.bodyLin[2], W: 1},
			metallic:  cfg.palette.bodyMetal,
			roughness: cfg.palette.bodyRough,
		},
		{
			name:      "car_glass",
			builder:   &bs.glass,
			color:     math3d.Vec4{X: cfg.glassLin[0], Y: cfg.glassLin[1], Z: cfg.glassLin[2], W: 1},
			metallic:  0.15,
			roughness: 0.08,
		},
		{
			name:      "car_tire",
			builder:   &bs.tire,
			color:     math3d.Vec4{X: cfg.wheelLin[0], Y: cfg.wheelLin[1], Z: cfg.wheelLin[2], W: 1},
			metallic:  0.0,
			roughness: 0.88,
		},
		{
			name:      "car_rim",
			builder:   &bs.rim,
			color:     math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.69, W: 1},
			metallic:  0.80,
			roughness: 0.26,
		},
		{
			name:      "car_trim",
			builder:   &bs.trim,
			color:     math3d.Vec4{X: 0.04, Y: 0.045, Z: 0.052, W: 1},
			metallic:  0.35,
			roughness: 0.55,
		},
		{
			name:      "car_headlight",
			builder:   &bs.headlight,
			color:     math3d.Vec4{X: 0.98, Y: 0.94, Z: 0.82, W: 1},
			metallic:  0.05,
			roughness: 0.12,
			emissive:  headEmissive,
		},
		{
			name:      "car_taillight",
			builder:   &bs.taillight,
			color:     math3d.Vec4{X: 0.78, Y: 0.02, Z: 0.02, W: 1},
			metallic:  0.05,
			roughness: 0.15,
			emissive:  tailEmissive,
		},
		{
			name:      "car_accent_light",
			builder:   &bs.accent,
			color:     accentBase,
			metallic:  0.05,
			roughness: 0.14,
			emissive:  accentEmissive,
		},
	}

	var (
		parts      []scenemodel.Part
		usedMats   []string
		matNames   = make(map[uint32]string, len(slots))
		totalVerts int
		totalTris  int
		hasUVs     = true
		bounds     = scenecore4.Box{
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
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Metallic:  sl.metallic,
				Roughness: sl.roughness,
				Emissive:  sl.emissive,
			},
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_car_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshCarReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	report := MeshCarReport{
		Style:      cfg.style,
		Length:     bounds.Max[2] - bounds.Min[2],
		Width:      bounds.Max[0] - bounds.Min[0],
		Height:     bounds.Max[1] - bounds.Min[1],
		Lit:        cfg.lit,
		BodyColor:  cfg.bodyHex,
		GlassColor: cfg.glassHex,
		WheelColor: cfg.wheelHex,
		Meshes:     len(parts),
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  usedMats,
		Bounds:     bounds,
		HasUVs:     hasUVs,
	}
	return built, report, nil
}

// WriteMeshCarGLB generates a procedural vehicle and writes it as a binary glTF (.glb) file.
func WriteMeshCarGLB(outPath string, opts MeshCarOptions) (MeshCarReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshCarReport{}, fmt.Errorf("gen mesh car: output path is empty")
	}
	built, report, err := BuildMeshCar(opts)
	if err != nil {
		return MeshCarReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCarReport{}, fmt.Errorf("gen mesh car: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCarReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshCarReport{}, err
	}
	report.Output = outPath
	return report, nil
}
