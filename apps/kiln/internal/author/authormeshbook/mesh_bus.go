package authormeshbook

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbusStyleCity         = "city"
	mbusStyleDoubleDecker = "doubledecker"
	mbusStyleSchool       = "school"
	mbusStyleCoach        = "coach"
	mbusStyleShuttle      = "shuttle"

	mbusDefaultCityLength         = 11.0
	mbusDefaultDoubleDeckerLength = 10.0
	mbusDefaultSchoolLength       = 10.0
	mbusDefaultCoachLength        = 11.0
	mbusDefaultShuttleLength      = 5.5

	mbusMinLength = 3.0
	mbusMaxLength = 25.0

	mbusEps = 1e-12
)

// MeshBusOptions configures BuildMeshBus and WriteMeshBusGLB
// (procedural city transit bus, London double-decker, school bus, highway coach, and autonomous shuttle generator).
type MeshBusOptions struct {
	// Style selects the bus archetype: "city", "doubledecker", "school",
	// "coach", or "shuttle" (default "city").
	Style string
	// Length is the overall vehicle length in metres (> 0; 0 uses style default:
	// 11.0 for city/coach, 10.0 for doubledecker/school, 5.5 for shuttle).
	Length float64
	// Lit illuminates headlights, taillights, warning lights, and destination
	// marquee / light strips with emissive PBR materials (default true).
	Lit bool
	// BodyColor is the sRGB #RRGGBB hex base color of the painted bus body
	// (empty uses style default).
	BodyColor string
	// GlassColor is the sRGB #RRGGBB hex base color of the tinted passenger
	// glass (empty uses style default).
	GlassColor string
	// TrimColor is the sRGB #RRGGBB hex base color of bumpers, rub-rails,
	// window frames, and rooftop trim (empty uses style default).
	TrimColor string
}

// DefaultMeshBusOptions returns the default bus options (city style, lit).
func DefaultMeshBusOptions() MeshBusOptions {
	return MeshBusOptions{
		Style:  mbusStyleCity,
		Length: 0,
		Lit:    true,
	}
}

// MeshBusReport summarizes a BuildMeshBus or WriteMeshBusGLB run.
type MeshBusReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Length     float64    `json:"length"`
	Lit        bool       `json:"lit"`
	BodyColor  string     `json:"bodyColor"`
	GlassColor string     `json:"glassColor"`
	TrimColor  string     `json:"trimColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Materials  int        `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

func mbusIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbusCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mbusCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mbusStyleDefaults(style string) (length float64, bodyHex, glassHex, trimHex string) {
	switch style {
	case mbusStyleDoubleDecker:
		return mbusDefaultDoubleDeckerLength, "#c81e24", "#1b2a36", "#232629"
	case mbusStyleSchool:
		return mbusDefaultSchoolLength, "#f2b705", "#20303b", "#1b1d20"
	case mbusStyleCoach:
		return mbusDefaultCoachLength, "#e6eaf0", "#121c26", "#2c333d"
	case mbusStyleShuttle:
		return mbusDefaultShuttleLength, "#dce4ec", "#102430", "#1e2833"
	default: // city
		return mbusDefaultCityLength, "#1f5fa8", "#1b2d3d", "#2e343b"
	}
}

func mbusParseHexColor(raw, field string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return "#" + strings.ToLower(s[1:]), math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mbusNormalizeOptions(o *MeshBusOptions) (bodyCol, glassCol, trimCol math3d.Vec4, err error) {
	o.Style = strings.ToLower(strings.TrimSpace(o.Style))
	if o.Style == "" {
		o.Style = mbusStyleCity
	}
	switch o.Style {
	case mbusStyleCity, mbusStyleDoubleDecker, mbusStyleSchool, mbusStyleCoach, mbusStyleShuttle:
	default:
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh bus: unknown style %q (want city, doubledecker, school, coach, or shuttle)", o.Style)
	}

	defLen, defBody, defGlass, defTrim := mbusStyleDefaults(o.Style)
	if !mbusIsFinite(o.Length) {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh bus: length must be finite, got %v", o.Length)
	}
	if o.Length == 0 {
		o.Length = defLen
	}
	if o.Length < mbusMinLength || o.Length > mbusMaxLength {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh bus: length must be in [%g, %g], got %v", mbusMinLength, mbusMaxLength, o.Length)
	}

	if strings.TrimSpace(o.BodyColor) == "" {
		o.BodyColor = defBody
	}
	if strings.TrimSpace(o.GlassColor) == "" {
		o.GlassColor = defGlass
	}
	if strings.TrimSpace(o.TrimColor) == "" {
		o.TrimColor = defTrim
	}

	o.BodyColor, bodyCol, err = mbusParseHexColor(o.BodyColor, "body-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.GlassColor, glassCol, err = mbusParseHexColor(o.GlassColor, "glass-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.TrimColor, trimCol, err = mbusParseHexColor(o.TrimColor, "trim-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	return bodyCol, glassCol, trimCol, nil
}

type mbusVec3 struct {
	x, y, z float64
}

func mbusV(x, y, z float64) mbusVec3 { return mbusVec3{x, y, z} }

func mbusAdd(a, b mbusVec3) mbusVec3 { return mbusVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbusSub(a, b mbusVec3) mbusVec3 { return mbusVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbusScale(a mbusVec3, s float64) mbusVec3 {
	return mbusVec3{a.x * s, a.y * s, a.z * s}
}

func mbusDot(a, b mbusVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mbusCross(a, b mbusVec3) mbusVec3 {
	return mbusVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mbusLen(a mbusVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mbusNorm(v mbusVec3) (mbusVec3, bool) {
	l := mbusLen(v)
	if l < mbusEps || !mbusIsFinite(l) {
		return mbusVec3{}, false
	}
	return mbusVec3{v.x / l, v.y / l, v.z / l}, true
}

func mbusOrthonormalBasis(axis mbusVec3) (u, v mbusVec3) {
	ref := mbusV(0, 1, 0)
	if math.Abs(mbusDot(axis, ref)) > 0.92 {
		ref = mbusV(1, 0, 0)
	}
	u, _ = mbusNorm(mbusCross(ref, axis))
	v = mbusCross(axis, u)
	return u, v
}

func mbusBoxUV(p, n mbusVec3) math3d.Vec2 {
	ax, ay, az := math.Abs(n.x), math.Abs(n.y), math.Abs(n.z)
	var u, v float64
	switch {
	case ay >= ax && ay >= az:
		u, v = p.x, p.z
	case ax >= az:
		u, v = p.z, p.y
	default:
		u, v = p.x, p.y
	}
	return math3d.Vec2{
		X: mbusCleanZero32(float32(u)),
		Y: mbusCleanZero32(float32(v)),
	}
}

type mbusBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbusBuilder) AddVert(p, n mbusVec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{
		X: mbusCleanZero32(float32(p.x)),
		Y: mbusCleanZero32(float32(p.y)),
		Z: mbusCleanZero32(float32(p.z)),
	})
	b.normals = append(b.normals, math3d.Vec3{
		X: mbusCleanZero32(float32(n.x)),
		Y: mbusCleanZero32(float32(n.y)),
		Z: mbusCleanZero32(float32(n.z)),
	})
	b.uvs = append(b.uvs, uv)
	return idx
}

func (b *mbusBuilder) AddQuad(a, bb, c, d mbusVec3) {
	e1 := mbusSub(bb, a)
	e2 := mbusSub(c, a)
	n, ok := mbusNorm(mbusCross(e1, e2))
	if !ok {
		return
	}
	i0 := b.AddVert(a, n, mbusBoxUV(a, n))
	i1 := b.AddVert(bb, n, mbusBoxUV(bb, n))
	i2 := b.AddVert(c, n, mbusBoxUV(c, n))
	i3 := b.AddVert(d, n, mbusBoxUV(d, n))
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned box [x0,x1] x [y0,y1] x [z0,z1] with outward normals.
func (b *mbusBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+mbusEps || y1 <= y0+mbusEps || z1 <= z0+mbusEps {
		return
	}
	// +Y top
	b.AddQuad(mbusV(x0, y1, z1), mbusV(x1, y1, z1), mbusV(x1, y1, z0), mbusV(x0, y1, z0))
	// -Y bottom
	b.AddQuad(mbusV(x0, y0, z0), mbusV(x1, y0, z0), mbusV(x1, y0, z1), mbusV(x0, y0, z1))
	// +X right
	b.AddQuad(mbusV(x1, y0, z1), mbusV(x1, y0, z0), mbusV(x1, y1, z0), mbusV(x1, y1, z1))
	// -X left
	b.AddQuad(mbusV(x0, y0, z0), mbusV(x0, y0, z1), mbusV(x0, y1, z1), mbusV(x0, y1, z0))
	// +Z front
	b.AddQuad(mbusV(x0, y0, z1), mbusV(x1, y0, z1), mbusV(x1, y1, z1), mbusV(x0, y1, z1))
	// -Z back
	b.AddQuad(mbusV(x1, y0, z0), mbusV(x0, y0, z0), mbusV(x0, y1, z0), mbusV(x1, y1, z0))
}

func (b *mbusBuilder) AddBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	b.AddBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

// addTaperedBox emits a 6-faced prism between bottom rectangle [bx0,bx1]x[bz0,bz1] at y0
// and top rectangle [tx0,tx1]x[tz0,tz1] at y1, allowing sloped windshields, hoods, and roof crowns.
func (b *mbusBuilder) AddTaperedBox(y0, y1, bx0, bx1, bz0, bz1, tx0, tx1, tz0, tz1 float64) {
	if y1 <= y0+mbusEps {
		return
	}
	b00 := mbusV(bx0, y0, bz0)
	b10 := mbusV(bx1, y0, bz0)
	b11 := mbusV(bx1, y0, bz1)
	b01 := mbusV(bx0, y0, bz1)

	t00 := mbusV(tx0, y1, tz0)
	t10 := mbusV(tx1, y1, tz0)
	t11 := mbusV(tx1, y1, tz1)
	t01 := mbusV(tx0, y1, tz1)

	// +Y top
	b.AddQuad(t01, t11, t10, t00)
	// -Y bottom
	b.AddQuad(b00, b10, b11, b01)
	// +X side
	b.AddQuad(b11, b10, t10, t11)
	// -X side
	b.AddQuad(b00, b01, t01, t00)
	// +Z front
	b.AddQuad(b01, b11, t11, t01)
	// -Z rear
	b.AddQuad(b10, b00, t00, t10)
}

// addCylinder emits a smooth cylinder or tapered frustum from p0 (r0) to p1 (r1).
func (b *mbusBuilder) AddCylinder(p0, p1 mbusVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := mbusSub(p1, p0)
	length := mbusLen(d)
	axis, ok := mbusNorm(d)
	if !ok || segs < 3 || (r0 <= mbusEps && r1 <= mbusEps) {
		return
	}
	u, v := mbusOrthonormalBasis(axis)

	ring0 := make([]mbusVec3, segs)
	ring1 := make([]mbusVec3, segs)
	dirs := make([]mbusVec3, segs)
	for i := range segs {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		dir := mbusAdd(mbusScale(u, ct), mbusScale(v, st))
		dirs[i] = dir
		ring0[i] = mbusAdd(p0, mbusScale(dir, r0))
		ring1[i] = mbusAdd(p1, mbusScale(dir, r1))
	}

	dr := r0 - r1
	for i := range segs {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0, ok0 := mbusNorm(mbusAdd(mbusScale(dirs[i], length), mbusScale(axis, dr)))
		n1, ok1 := mbusNorm(mbusAdd(mbusScale(dirs[ni], length), mbusScale(axis, dr)))
		if !ok0 || !ok1 {
			continue
		}

		v0 := b.AddVert(ring0[i], n0, math3d.Vec2{X: mbusCleanZero32(float32(u0)), Y: 0})
		v1 := b.AddVert(ring0[ni], n1, math3d.Vec2{X: mbusCleanZero32(float32(u1)), Y: 0})
		v2 := b.AddVert(ring1[ni], n1, math3d.Vec2{X: mbusCleanZero32(float32(u1)), Y: mbusCleanZero32(float32(length))})
		v3 := b.AddVert(ring1[i], n0, math3d.Vec2{X: mbusCleanZero32(float32(u0)), Y: mbusCleanZero32(float32(length))})
		b.indices = append(b.indices, v0, v1, v2, v0, v2, v3)
	}

	if cap1 && r1 > mbusEps {
		cIdx := b.AddVert(p1, axis, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := range segs {
			ni := (i + 1) % segs
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			i0 := b.AddVert(ring1[i], axis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t0)), Y: float32(0.5 + 0.5*math.Sin(t0))})
			i1 := b.AddVert(ring1[ni], axis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t1)), Y: float32(0.5 + 0.5*math.Sin(t1))})
			b.indices = append(b.indices, cIdx, i0, i1)
		}
	}
	if cap0 && r0 > mbusEps {
		negAxis := mbusScale(axis, -1)
		cIdx := b.AddVert(p0, negAxis, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := range segs {
			ni := (i + 1) % segs
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			i0 := b.AddVert(ring0[i], negAxis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t0)), Y: float32(0.5 + 0.5*math.Sin(t0))})
			i1 := b.AddVert(ring0[ni], negAxis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(t1)), Y: float32(0.5 + 0.5*math.Sin(t1))})
			b.indices = append(b.indices, cIdx, i1, i0)
		}
	}
}

func (b *mbusBuilder) Mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

type mbusBuilders struct {
	body       mbusBuilder
	glass      mbusBuilder
	trim       mbusBuilder
	tire       mbusBuilder
	rim        mbusBuilder
	lightFront mbusBuilder
	lightRear  mbusBuilder
}

// mbusAddWheel emits a chunky grounded rubber tire + metallic rim + hubcap at (cx, radius, cz).
// The wheel axis runs along X so the tire rolls forward along +Z and touches Y = 0 exactly.
func mbusAddWheel(bs *mbusBuilders, cx, cz, radius, width float64) {
	const segs = 20
	cy := radius
	hw := width * 0.5
	bevel := width * 0.14
	shoulderR := radius * 0.94

	// Tire tread & beveled sidewalls (inner bevel, main tread, outer bevel)
	bs.tire.AddCylinder(mbusV(cx-hw, cy, cz), mbusV(cx-hw+bevel, cy, cz), shoulderR, radius, segs, true, false)
	bs.tire.AddCylinder(mbusV(cx-hw+bevel, cy, cz), mbusV(cx+hw-bevel, cy, cz), radius, radius, segs, false, false)
	bs.tire.AddCylinder(mbusV(cx+hw-bevel, cy, cz), mbusV(cx+hw, cy, cz), radius, shoulderR, segs, false, true)

	// Metallic alloy rim slightly protruding from tire sidewalls
	rimR := radius * 0.56
	rimW := hw + 0.015
	bs.rim.AddCylinder(mbusV(cx-rimW, cy, cz), mbusV(cx+rimW, cy, cz), rimR, rimR, 16, true, true)

	// Outer hubcap boss facing outward along sign(cx)
	hubDir := 1.0
	if cx < 0 {
		hubDir = -1.0
	}
	hubX0 := cx + hubDir*rimW
	hubX1 := cx + hubDir*(rimW+0.04)
	bs.rim.AddCylinder(mbusV(hubX0, cy, cz), mbusV(hubX1, cy, cz), rimR*0.44, rimR*0.36, 12, true, true)
}

// mbusAddAxlePair emits left and right wheels plus an underbody axle shaft.
func mbusAddAxlePair(bs *mbusBuilders, halfW, cz, radius, tireW float64) {
	wx := halfW - tireW*0.52
	mbusAddWheel(bs, -wx, cz, radius, tireW)
	mbusAddWheel(bs, wx, cz, radius, tireW)
	// Underbody axle beam
	bs.trim.AddCylinder(mbusV(-wx, radius, cz), mbusV(wx, radius, cz), radius*0.18, radius*0.18, 8, false, false)
}

// mbusAddSideMirrors adds protruding left and right side mirrors on metallic stalks.
func mbusAddSideMirrors(bs *mbusBuilders, halfW, y, z float64) {
	for _, sx := range []float64{-1, 1} {
		// Stalk arm from pillar outward
		x0 := sx * (halfW - 0.02)
		x1 := sx * (halfW + 0.22)
		bs.rim.AddBox(min(x0, x1), y+0.08, z-0.02, max(x0, x1), y+0.12, z+0.02)
		bs.rim.AddBox(min(x0, x1), y-0.10, z-0.02, max(x0, x1), y-0.06, z+0.02)
		// Mirror housing
		mx := sx * (halfW + 0.22)
		bs.trim.AddBoxCenter(mx, y, z, 0.07, 0.34, 0.14)
	}
}

// mbusAddWindowRow emits a continuous glass band with dark trim mullions along both +/-X flanks.
func mbusAddWindowRow(bs *mbusBuilders, halfW, y0, y1, zStart, zEnd float64, bays int, mullionW float64) {
	if bays < 1 || zEnd <= zStart+mbusEps || y1 <= y0+mbusEps {
		return
	}
	glassOut := halfW + 0.014
	glassIn := halfW - 0.04
	trimOut := halfW + 0.022
	trimIn := halfW - 0.02

	// Continuous tinted glass backing on both flanks
	bs.glass.AddBox(glassIn, y0, zStart, glassOut, y1, zEnd)
	bs.glass.AddBox(-glassOut, y0, zStart, -glassIn, y1, zEnd)

	// Top & bottom window sill trim bars
	sillH := 0.045
	bs.trim.AddBox(trimIn, y0-sillH*0.5, zStart-0.02, trimOut, y0+sillH*0.5, zEnd+0.02)
	bs.trim.AddBox(-trimOut, y0-sillH*0.5, zStart-0.02, -trimIn, y0+sillH*0.5, zEnd+0.02)
	bs.trim.AddBox(trimIn, y1-sillH*0.5, zStart-0.02, trimOut, y1+sillH*0.5, zEnd+0.02)
	bs.trim.AddBox(-trimOut, y1-sillH*0.5, zStart-0.02, -trimIn, y1+sillH*0.5, zEnd+0.02)

	// Vertical mullions dividing bays
	span := zEnd - zStart
	for i := 0; i <= bays; i++ {
		z := zStart + span*float64(i)/float64(bays)
		bs.trim.AddBox(trimIn, y0, z-mullionW*0.5, trimOut, y1, z+mullionW*0.5)
		bs.trim.AddBox(-trimOut, y0, z-mullionW*0.5, -trimIn, y1, z+mullionW*0.5)
	}
}

// mbusBuildCity builds a modern low-floor urban municipal transit bus.
func mbusBuildCity(bs *mbusBuilders, L float64) {
	halfL := L * 0.5
	halfW := 1.275 // 2.55m standard transit width
	wheelR := 0.50
	tireW := 0.34
	floorY := 0.34
	beltY := 1.28
	winTopY := 2.48
	roofY := 2.92
	crownY := 3.04

	// 1. Wheels & axles (front & rear)
	frontZ := halfL * 0.56
	rearZ := -halfL * 0.52
	mbusAddAxlePair(bs, halfW, frontZ, wheelR, tireW)
	mbusAddAxlePair(bs, halfW, rearZ, wheelR, tireW)

	// Dark underbody chassis pan
	bs.trim.AddBox(-halfW*0.86, floorY-0.06, -halfL+0.25, halfW*0.86, floorY+0.04, halfL-0.25)

	// 2. Main bus body shell
	// Lower body skirt (floorY to beltY)
	bs.body.AddBox(-halfW, floorY, -halfL+0.08, halfW, beltY, halfL-0.06)
	// Upper body cabin (beltY to roofY) with subtle front rake
	bs.body.AddTaperedBox(
		beltY, roofY,
		-halfW, halfW, -halfL+0.08, halfL-0.06,
		-halfW+0.04, halfW-0.04, -halfL+0.12, halfL-0.24,
	)
	// Rounded roof crown
	bs.body.AddTaperedBox(
		roofY, crownY,
		-halfW+0.04, halfW-0.04, -halfL+0.12, halfL-0.24,
		-halfW+0.22, halfW-0.22, -halfL+0.28, halfL-0.42,
	)

	// Wheel arch fender trim lips
	for _, wz := range []float64{frontZ, rearZ} {
		for _, sx := range []float64{-1, 1} {
			x0 := sx * (halfW - 0.02)
			x1 := sx * (halfW + 0.03)
			bs.trim.AddBox(min(x0, x1), floorY+0.02, wz-wheelR-0.08, max(x0, x1), wheelR*2.0+0.10, wz+wheelR+0.08)
		}
	}

	// 3. Panoramic wrap-around front windshield
	bs.glass.AddTaperedBox(
		beltY+0.04, winTopY-0.04,
		-halfW+0.08, halfW-0.08, halfL-0.12, halfL-0.03,
		-halfW+0.11, halfW-0.11, halfL-0.25, halfL-0.16,
	)
	// Front destination LED marquee above windshield
	bs.trim.AddBox(-halfW*0.64, winTopY+0.04, halfL-0.28, halfW*0.64, roofY-0.06, halfL-0.16)
	bs.lightFront.AddBox(-halfW*0.56, winTopY+0.09, halfL-0.22, halfW*0.56, roofY-0.11, halfL-0.14)

	// 4. Side passenger windows & curb-side (-X) twin entry doors
	winBays := max(3, int(math.Round(L/1.45)))
	mbusAddWindowRow(bs, halfW, beltY+0.06, winTopY, -halfL+0.35, halfL-0.42, winBays, 0.09)

	// Curb-side (-X) front & middle transit doors
	doorZPositions := []float64{halfL - 0.95, -0.15}
	for _, dz := range doorZPositions {
		if dz-0.55 < -halfL+0.4 || dz+0.55 > halfL-0.4 {
			continue
		}
		bs.trim.AddBox(-halfW-0.026, floorY+0.04, dz-0.52, -halfW+0.01, winTopY+0.02, dz+0.52)
		bs.glass.AddBox(-halfW-0.032, floorY+0.26, dz-0.44, -halfW-0.005, winTopY-0.06, dz-0.04)
		bs.glass.AddBox(-halfW-0.032, floorY+0.26, dz+0.04, -halfW-0.005, winTopY-0.06, dz+0.44)
	}

	// Rear window & engine vent louvers
	bs.glass.AddBox(-halfW+0.22, beltY+0.22, -halfL+0.05, halfW-0.22, winTopY-0.12, -halfL+0.12)
	for i := range 4 {
		ly := floorY + 0.24 + float64(i)*0.16
		bs.trim.AddBox(-halfW*0.68, ly, -halfL+0.04, halfW*0.68, ly+0.06, -halfL+0.10)
	}

	// 5. Rooftop AC pod
	acLen := math.Min(L*0.38, 4.2)
	bs.trim.AddTaperedBox(
		crownY-0.02, crownY+0.26,
		-halfW*0.62, halfW*0.62, -acLen*0.5, acLen*0.5,
		-halfW*0.52, halfW*0.52, -acLen*0.44, acLen*0.44,
	)
	bs.body.AddBox(-halfW*0.46, crownY+0.24, -acLen*0.38, halfW*0.46, crownY+0.30, acLen*0.38)

	// 6. Front & rear bumpers, headlights, taillights, mirrors
	bs.trim.AddBox(-halfW-0.02, floorY-0.04, halfL-0.12, halfW+0.02, floorY+0.26, halfL+0.06)
	bs.trim.AddBox(-halfW-0.02, floorY-0.04, -halfL-0.04, halfW+0.02, floorY+0.26, -halfL+0.14)
	// Front grille
	bs.trim.AddBox(-halfW*0.45, floorY+0.32, halfL-0.08, halfW*0.45, floorY+0.68, halfL-0.02)

	// Headlights (+Z)
	for _, sx := range []float64{-1, 1} {
		hx := sx * (halfW - 0.30)
		bs.lightFront.AddBoxCenter(hx, floorY+0.44, halfL-0.03, 0.32, 0.16, 0.08)
	}
	// Taillights (-Z)
	for _, sx := range []float64{-1, 1} {
		tx := sx * (halfW - 0.24)
		bs.lightRear.AddBoxCenter(tx, floorY+0.52, -halfL+0.06, 0.24, 0.36, 0.08)
	}
	// Top rear brake marker bar
	bs.lightRear.AddBoxCenter(0, roofY-0.06, -halfL+0.10, 0.60, 0.08, 0.06)

	mbusAddSideMirrors(bs, halfW, beltY+0.62, halfL-0.14)
}

// mbusBuildDoubleDecker builds an iconic red 2-story London double-decker city bus.
func mbusBuildDoubleDecker(bs *mbusBuilders, L float64) {
	halfL := L * 0.5
	halfW := 1.26 // 2.52m width
	wheelR := 0.50
	tireW := 0.34
	floorY := 0.36
	lowBeltY := 1.16
	lowWinTopY := 2.08
	deckBandY := 2.38
	upBeltY := 2.72
	upWinTopY := 3.76
	roofY := 4.10
	crownY := 4.36

	// 1. Wheels & axles
	frontZ := halfL * 0.54
	rearZ := -halfL * 0.52
	mbusAddAxlePair(bs, halfW, frontZ, wheelR, tireW)
	mbusAddAxlePair(bs, halfW, rearZ, wheelR, tireW)

	// Underbody chassis pan
	bs.trim.AddBox(-halfW*0.85, floorY-0.06, -halfL+0.22, halfW*0.85, floorY+0.04, halfL-0.22)

	// 2. Two-story bus body
	// Lower deck shell
	bs.body.AddBox(-halfW, floorY, -halfL+0.06, halfW, deckBandY, halfL-0.06)
	// Upper deck shell (very slight taper for classic rounded double-decker silhouette)
	bs.body.AddTaperedBox(
		deckBandY, roofY,
		-halfW, halfW, -halfL+0.06, halfL-0.06,
		-halfW+0.05, halfW-0.05, -halfL+0.10, halfL-0.16,
	)
	// Tall rounded roofline crown (2-step bevel for smooth silhouette)
	bs.body.AddTaperedBox(
		roofY, roofY+0.16,
		-halfW+0.05, halfW-0.05, -halfL+0.10, halfL-0.16,
		-halfW+0.18, halfW-0.18, -halfL+0.24, halfL-0.30,
	)
	bs.body.AddTaperedBox(
		roofY+0.16, crownY,
		-halfW+0.18, halfW-0.18, -halfL+0.24, halfL-0.30,
		-halfW+0.42, halfW-0.42, -halfL+0.48, halfL-0.52,
	)

	// Mid-deck trim band separating lower and upper floors
	bs.trim.AddBox(-halfW-0.018, deckBandY-0.06, -halfL+0.04, halfW+0.018, deckBandY+0.06, halfL-0.04)

	// Wheel arch trim
	for _, wz := range []float64{frontZ, rearZ} {
		for _, sx := range []float64{-1, 1} {
			x0 := sx * (halfW - 0.02)
			x1 := sx * (halfW + 0.03)
			bs.trim.AddBox(min(x0, x1), floorY+0.02, wz-wheelR-0.07, max(x0, x1), wheelR*2.0+0.08, wz+wheelR+0.07)
		}
	}

	// 3. Lower & upper side window rows
	bays := max(4, int(math.Round(L/1.35)))
	mbusAddWindowRow(bs, halfW, lowBeltY, lowWinTopY, -halfL+0.32, halfL-0.38, bays, 0.08)
	mbusAddWindowRow(bs, halfW-0.01, upBeltY, upWinTopY, -halfL+0.30, halfL-0.36, bays, 0.08)

	// Curb-side (-X) entry doors on lower deck
	for _, dz := range []float64{halfL - 0.90, -0.25} {
		if dz-0.48 < -halfL+0.35 || dz+0.48 > halfL-0.35 {
			continue
		}
		bs.trim.AddBox(-halfW-0.026, floorY+0.04, dz-0.46, -halfW+0.01, lowWinTopY+0.02, dz+0.46)
		bs.glass.AddBox(-halfW-0.032, floorY+0.26, dz-0.38, -halfW-0.005, lowWinTopY-0.06, dz-0.03)
		bs.glass.AddBox(-halfW-0.032, floorY+0.26, dz+0.03, -halfW-0.005, lowWinTopY-0.06, dz+0.38)
	}

	// 4. Front lower & upper windshields + glowing front destination sign between decks
	// Lower driver windshield
	bs.glass.AddBox(-halfW+0.12, lowBeltY, halfL-0.12, halfW-0.12, lowWinTopY, halfL-0.03)
	// Front LED destination marquee housing between lower & upper decks
	bs.trim.AddBox(-halfW*0.76, lowWinTopY+0.08, halfL-0.12, halfW*0.76, upBeltY-0.06, halfL-0.02)
	bs.lightFront.AddBox(-halfW*0.68, lowWinTopY+0.14, halfL-0.08, halfW*0.68, upBeltY-0.12, halfL+0.005)
	// Upper deck panoramic front windshield
	bs.glass.AddTaperedBox(
		upBeltY+0.02, upWinTopY,
		-halfW+0.10, halfW-0.10, halfL-0.14, halfL-0.04,
		-halfW+0.13, halfW-0.13, halfL-0.20, halfL-0.11,
	)

	// Rear upper & lower windows
	bs.glass.AddBox(-halfW+0.20, upBeltY+0.08, -halfL+0.04, halfW-0.20, upWinTopY-0.08, -halfL+0.11)
	bs.glass.AddBox(-halfW+0.24, lowBeltY+0.12, -halfL+0.04, halfW-0.24, lowWinTopY-0.10, -halfL+0.11)

	// 5. Bumpers, headlights, taillights, mirrors
	bs.trim.AddBox(-halfW-0.02, floorY-0.04, halfL-0.10, halfW+0.02, floorY+0.24, halfL+0.06)
	bs.trim.AddBox(-halfW-0.02, floorY-0.04, -halfL-0.04, halfW+0.02, floorY+0.24, -halfL+0.12)
	bs.trim.AddBox(-halfW*0.42, floorY+0.30, halfL-0.08, halfW*0.42, floorY+0.64, halfL-0.02)

	// Headlights (+Z)
	for _, sx := range []float64{-1, 1} {
		hx := sx * (halfW - 0.28)
		bs.lightFront.AddBoxCenter(hx, floorY+0.42, halfL-0.03, 0.26, 0.16, 0.08)
	}
	// Taillights (-Z) & upper rear brake markers
	for _, sx := range []float64{-1, 1} {
		tx := sx * (halfW - 0.22)
		bs.lightRear.AddBoxCenter(tx, floorY+0.48, -halfL+0.04, 0.20, 0.34, 0.08)
		bs.lightRear.AddBoxCenter(tx, roofY-0.10, -halfL+0.09, 0.16, 0.10, 0.06)
	}

	mbusAddSideMirrors(bs, halfW, lowBeltY+0.55, halfL-0.12)
}

// mbusBuildSchool builds a classic American yellow long-nose school bus.
func mbusBuildSchool(bs *mbusBuilders, L float64) {
	halfL := L * 0.5
	halfW := 1.24 // 2.48m standard width
	wheelR := 0.52
	tireW := 0.34
	floorY := 0.54
	beltY := 1.48
	winTopY := 2.38
	roofY := 2.86
	crownY := 3.04

	// Protruding engine hood occupies the front ~18% of total length
	hoodLen := math.Max(1.15, math.Min(2.1, L*0.18))
	cabFrontZ := halfL - hoodLen
	hoodTopY := 1.54
	hoodHalfW := halfW * 0.72

	// 1. Wheels & axles (front axle under hood, rear axle aft)
	frontZ := cabFrontZ + hoodLen*0.42
	rearZ := -halfL * 0.46
	mbusAddAxlePair(bs, halfW, frontZ, wheelR, tireW)
	mbusAddAxlePair(bs, halfW, rearZ, wheelR, tireW)

	// Dark steel chassis rails underbody
	bs.trim.AddBox(-halfW*0.72, floorY-0.12, -halfL+0.20, halfW*0.72, floorY+0.04, halfL-0.20)

	// 2. Protruding engine hood & front fenders
	bs.body.AddTaperedBox(
		floorY+0.08, hoodTopY,
		-hoodHalfW, hoodHalfW, cabFrontZ-0.08, halfL-0.14,
		-hoodHalfW*0.86, hoodHalfW*0.86, cabFrontZ-0.04, halfL-0.22,
	)
	// Front wheel fenders flanking the hood
	for _, sx := range []float64{-1, 1} {
		fx0 := sx * (hoodHalfW - 0.04)
		fx1 := sx * (halfW - 0.04)
		bs.body.AddBox(min(fx0, fx1), floorY+0.12, cabFrontZ-0.06, max(fx0, fx1), floorY+0.68, halfL-0.18)
	}
	// Front chrome/dark radiator grille
	bs.trim.AddBox(-hoodHalfW*0.72, floorY+0.20, halfL-0.16, hoodHalfW*0.72, hoodTopY-0.12, halfL-0.09)
	for i := range 4 {
		gy := floorY + 0.30 + float64(i)*0.16
		bs.rim.AddBox(-hoodHalfW*0.64, gy, halfL-0.10, hoodHalfW*0.64, gy+0.04, halfL-0.06)
	}

	// 3. Main passenger cabin behind hood
	bs.body.AddBox(-halfW, floorY, -halfL+0.08, halfW, roofY, cabFrontZ)
	// Classic curved roof crown
	bs.body.AddTaperedBox(
		roofY, crownY,
		-halfW, halfW, -halfL+0.08, cabFrontZ,
		-halfW+0.30, halfW-0.30, -halfL+0.22, cabFrontZ-0.12,
	)

	// 4. Signature black horizontal side rub-rails (3 continuous strips along both flanks)
	for _, ry := range []float64{floorY + 0.18, floorY + 0.56, beltY - 0.06} {
		bs.trim.AddBox(halfW-0.01, ry, -halfL+0.08, halfW+0.025, ry+0.075, cabFrontZ-0.02)
		bs.trim.AddBox(-halfW-0.025, ry, -halfL+0.08, -halfW+0.01, ry+0.075, cabFrontZ-0.02)
	}

	// 5. Angled front windshield above hood
	bs.glass.AddTaperedBox(
		hoodTopY-0.04, winTopY+0.06,
		-halfW+0.10, halfW-0.10, cabFrontZ-0.06, cabFrontZ+0.03,
		-halfW+0.12, halfW-0.12, cabFrontZ-0.16, cabFrontZ-0.06,
	)
	// Windshield center divider
	bs.trim.AddBox(-0.04, hoodTopY-0.04, cabFrontZ-0.12, 0.04, winTopY+0.06, cabFrontZ+0.04)

	// 6. Classic school bus side windows (closely spaced sashes)
	winBays := max(4, int(math.Round((cabFrontZ+halfL-0.8)/0.88)))
	mbusAddWindowRow(bs, halfW, beltY+0.06, winTopY, -halfL+0.34, cabFrontZ-0.25, winBays, 0.075)

	// Curb-side (-X) folding entry door right behind the hood
	doorZ := cabFrontZ - 0.58
	if doorZ-0.36 > -halfL+0.5 {
		bs.trim.AddBox(-halfW-0.028, floorY+0.04, doorZ-0.38, -halfW+0.01, winTopY+0.02, doorZ+0.38)
		bs.glass.AddBox(-halfW-0.034, floorY+0.34, doorZ-0.30, -halfW-0.005, winTopY-0.06, doorZ-0.03)
		bs.glass.AddBox(-halfW-0.034, floorY+0.34, doorZ+0.03, -halfW-0.005, winTopY-0.06, doorZ+0.30)
	}

	// 7. Rear emergency exit door (-Z) with upper & lower glass panes and handle
	bs.trim.AddBox(-0.46, floorY+0.12, -halfL+0.04, 0.46, winTopY+0.04, -halfL+0.10)
	bs.glass.AddBox(-0.36, beltY+0.12, -halfL+0.03, 0.36, winTopY-0.08, -halfL+0.10)
	bs.glass.AddBox(-0.32, floorY+0.36, -halfL+0.03, 0.32, beltY-0.16, -halfL+0.10)
	bs.rim.AddBox(0.28, beltY-0.08, -halfL+0.02, 0.40, beltY+0.02, -halfL+0.06)
	// Rear flanking corner windows
	for _, sx := range []float64{-1, 1} {
		x0 := sx * 0.56
		x1 := sx * (halfW - 0.16)
		bs.glass.AddBox(min(x0, x1), beltY+0.12, -halfL+0.04, max(x0, x1), winTopY-0.08, -halfL+0.10)
	}

	// 8. Flashing roof warning light pods (front & rear) + roof emergency hatch
	bs.trim.AddBox(-0.96, roofY-0.14, cabFrontZ-0.08, 0.96, roofY+0.06, cabFrontZ+0.04)
	bs.trim.AddBox(-0.96, roofY-0.14, -halfL+0.04, 0.96, roofY+0.06, -halfL+0.16)
	for _, sx := range []float64{-1, 1} {
		// Outer red & inner amber front warning lights
		bs.lightRear.AddBoxCenter(sx*0.76, roofY-0.04, cabFrontZ+0.03, 0.18, 0.14, 0.08)
		bs.lightFront.AddBoxCenter(sx*0.50, roofY-0.04, cabFrontZ+0.03, 0.18, 0.14, 0.08)
		// Rear roof warning lights
		bs.lightRear.AddBoxCenter(sx*0.76, roofY-0.04, -halfL+0.05, 0.18, 0.14, 0.08)
		bs.lightFront.AddBoxCenter(sx*0.50, roofY-0.04, -halfL+0.05, 0.18, 0.14, 0.08)
	}
	// Roof emergency hatch
	bs.trim.AddBoxCenter(0, crownY+0.04, -halfL*0.10, 0.72, 0.08, 0.72)

	// 9. Heavy steel front & rear bumpers, round fender headlights, rear taillights, mirrors
	bs.trim.AddBox(-halfW-0.03, floorY-0.06, halfL-0.14, halfW+0.03, floorY+0.24, halfL+0.06)
	bs.trim.AddBox(-halfW-0.03, floorY-0.06, -halfL-0.06, halfW+0.03, floorY+0.24, -halfL+0.12)

	for _, sx := range []float64{-1, 1} {
		// Fender headlights (+Z)
		bs.lightFront.AddBoxCenter(sx*(halfW-0.22), floorY+0.44, halfL-0.16, 0.22, 0.20, 0.08)
		// Rear brake & tail lamps (-Z)
		bs.lightRear.AddBoxCenter(sx*(halfW-0.22), floorY+0.56, -halfL+0.05, 0.20, 0.34, 0.08)
	}

	mbusAddSideMirrors(bs, halfW, beltY+0.50, cabFrontZ-0.06)
}

// mbusBuildCoach builds a sleek high-deck highway intercity tour bus.
func mbusBuildCoach(bs *mbusBuilders, L float64) {
	halfL := L * 0.5
	halfW := 1.275 // 2.55m width
	wheelR := 0.52
	tireW := 0.36
	floorY := 0.42
	deckY := 1.42
	winTopY := 2.98
	roofY := 3.44
	crownY := 3.60

	// 1. Wheels & axles
	frontZ := halfL * 0.56
	rearZ := -halfL * 0.50
	mbusAddAxlePair(bs, halfW, frontZ, wheelR, tireW)
	mbusAddAxlePair(bs, halfW, rearZ, wheelR, tireW)

	// Underbody chassis pan
	bs.trim.AddBox(-halfW*0.86, floorY-0.06, -halfL+0.24, halfW*0.86, floorY+0.04, halfL-0.24)

	// 2. High-deck sleek coach body
	// Lower luggage bay body (floorY to deckY)
	bs.body.AddBox(-halfW, floorY, -halfL+0.08, halfW, deckY, halfL-0.04)
	// Upper passenger cabin (deckY to roofY) with aerodynamic raked front
	bs.body.AddTaperedBox(
		deckY, roofY,
		-halfW, halfW, -halfL+0.08, halfL-0.04,
		-halfW+0.05, halfW-0.05, -halfL+0.14, halfL-0.46,
	)
	// Aerodynamic sculpted roof crown
	bs.body.AddTaperedBox(
		roofY, crownY,
		-halfW+0.05, halfW-0.05, -halfL+0.14, halfL-0.46,
		-halfW+0.28, halfW-0.28, -halfL+0.34, halfL-0.78,
	)
	// Aerodynamic overhanging brow / visor above the raked front windshield
	bs.body.AddTaperedBox(
		winTopY+0.04, roofY+0.02,
		-halfW+0.06, halfW-0.06, halfL-0.54, halfL-0.16,
		-halfW+0.10, halfW-0.10, halfL-0.56, halfL-0.36,
	)

	// 3. Lower side luggage bay compartment doors & trim seams between axles
	bayZ0 := rearZ + wheelR + 0.22
	bayZ1 := frontZ - wheelR - 0.22
	if bayZ1 > bayZ0+0.6 {
		bayCount := max(2, int(math.Round((bayZ1-bayZ0)/1.45)))
		// Horizontal top & bottom luggage bay seam trim
		for _, sx := range []float64{-1, 1} {
			x0 := sx * (halfW - 0.005)
			x1 := sx * (halfW + 0.016)
			bs.trim.AddBox(min(x0, x1), floorY+0.10, bayZ0, max(x0, x1), floorY+0.14, bayZ1)
			bs.trim.AddBox(min(x0, x1), deckY-0.08, bayZ0, max(x0, x1), deckY-0.04, bayZ1)
			for i := 0; i <= bayCount; i++ {
				bz := bayZ0 + (bayZ1-bayZ0)*float64(i)/float64(bayCount)
				bs.trim.AddBox(min(x0, x1), floorY+0.10, bz-0.02, max(x0, x1), deckY-0.04, bz+0.02)
			}
			// Recessed chrome latch handles on each bay door
			for i := range bayCount {
				cz := bayZ0 + (bayZ1-bayZ0)*(float64(i)+0.5)/float64(bayCount)
				hx0 := sx * (halfW + 0.005)
				hx1 := sx * (halfW + 0.028)
				bs.rim.AddBox(min(hx0, hx1), floorY+0.34, cz-0.08, max(hx0, hx1), floorY+0.40, cz+0.08)
			}
		}
	}

	// Wheel arch trim
	for _, wz := range []float64{frontZ, rearZ} {
		for _, sx := range []float64{-1, 1} {
			x0 := sx * (halfW - 0.02)
			x1 := sx * (halfW + 0.028)
			bs.trim.AddBox(min(x0, x1), floorY+0.02, wz-wheelR-0.08, max(x0, x1), wheelR*2.0+0.08, wz+wheelR+0.08)
		}
	}

	// 4. Flush dark-tinted upper passenger glass band
	winBays := max(4, int(math.Round(L/1.50)))
	mbusAddWindowRow(bs, halfW-0.01, deckY+0.10, winTopY, -halfL+0.34, halfL-0.56, winBays, 0.06)

	// Sleek raked panoramic front windshield
	bs.glass.AddTaperedBox(
		deckY-0.06, winTopY+0.04,
		-halfW+0.08, halfW-0.08, halfL-0.14, halfL-0.02,
		-halfW+0.12, halfW-0.12, halfL-0.46, halfL-0.34,
	)
	// Front destination / route LED sign inside aerodynamic brow
	bs.lightFront.AddBox(-halfW*0.48, winTopY+0.12, halfL-0.38, halfW*0.48, roofY-0.12, halfL-0.28)

	// Curb-side (-X) front coach entry door
	doorZ := halfL - 0.85
	if doorZ-0.44 > frontZ+wheelR {
		bs.trim.AddBox(-halfW-0.022, floorY+0.04, doorZ-0.42, -halfW+0.01, deckY+0.95, doorZ+0.42)
		bs.glass.AddBox(-halfW-0.028, deckY-0.35, doorZ-0.34, -halfW-0.005, deckY+0.88, doorZ+0.34)
	}

	// Streamlined rooftop HVAC pod
	acLen := math.Min(L*0.42, 4.6)
	bs.body.AddTaperedBox(
		crownY-0.02, crownY+0.20,
		-halfW*0.56, halfW*0.56, -acLen*0.5, acLen*0.5,
		-halfW*0.42, halfW*0.42, -acLen*0.40, acLen*0.40,
	)
	bs.trim.AddBox(-halfW*0.38, crownY+0.18, -acLen*0.32, halfW*0.38, crownY+0.23, acLen*0.32)

	// Rear engine deck trim & upper rear window
	bs.glass.AddBox(-halfW+0.26, deckY+0.32, -halfL+0.06, halfW-0.26, winTopY-0.24, -halfL+0.14)
	bs.trim.AddBox(-halfW*0.72, floorY+0.28, -halfL+0.04, halfW*0.72, floorY+0.82, -halfL+0.10)

	// 5. Sleek bumpers, headlights, rear light bar, mirrors
	bs.trim.AddBox(-halfW-0.02, floorY-0.04, halfL-0.10, halfW+0.02, floorY+0.28, halfL+0.06)
	bs.trim.AddBox(-halfW-0.02, floorY-0.04, -halfL-0.04, halfW+0.02, floorY+0.28, -halfL+0.14)
	bs.trim.AddBox(-halfW*0.52, floorY+0.36, halfL-0.06, halfW*0.52, floorY+0.78, halfL)

	// Sleek swept headlights (+Z)
	for _, sx := range []float64{-1, 1} {
		bs.lightFront.AddBoxCenter(sx*(halfW-0.30), floorY+0.48, halfL-0.01, 0.38, 0.14, 0.08)
	}
	// Full-width rear taillight clusters & upper brake bar (-Z)
	for _, sx := range []float64{-1, 1} {
		bs.lightRear.AddBoxCenter(sx*(halfW-0.26), floorY+0.54, -halfL+0.06, 0.34, 0.24, 0.08)
	}
	bs.lightRear.AddBoxCenter(0, roofY-0.08, -halfL+0.12, 0.80, 0.08, 0.06)

	mbusAddSideMirrors(bs, halfW, deckY+0.45, halfL-0.20)
}

// mbusBuildShuttle builds a futuristic symmetrical boxy autonomous electric shuttle pod.
func mbusBuildShuttle(bs *mbusBuilders, L float64) {
	halfL := L * 0.5
	halfW := 1.075 // 2.15m compact smart-city shuttle width
	wheelR := 0.40
	tireW := 0.28
	floorY := 0.28
	beltY := 0.98
	winTopY := 2.24
	roofY := 2.54
	crownY := 2.66

	// 1. Wheels pushed near the four corners for maximum cabin volume
	axleZ := halfL * 0.62
	mbusAddAxlePair(bs, halfW, axleZ, wheelR, tireW)
	mbusAddAxlePair(bs, halfW, -axleZ, wheelR, tireW)

	// Flat battery-pack underbody skateboard chassis
	bs.trim.AddBox(-halfW*0.88, floorY-0.06, -halfL+0.18, halfW*0.88, floorY+0.08, halfL-0.18)

	// 2. Symmetrical futuristic lower & upper pod body
	// Lower beveled hull (symmetrical front & rear)
	bs.body.AddTaperedBox(
		floorY, beltY,
		-halfW+0.04, halfW-0.04, -halfL+0.10, halfL-0.10,
		-halfW, halfW, -halfL+0.02, halfL-0.02,
	)
	// Upper structural core (slightly inset behind wrap-around panoramic glass)
	bs.trim.AddTaperedBox(
		beltY, roofY,
		-halfW+0.04, halfW-0.04, -halfL+0.08, halfL-0.08,
		-halfW+0.12, halfW-0.12, -halfL+0.18, halfL-0.18,
	)
	// Painted roof cap & chamfered corner pillars
	bs.body.AddTaperedBox(
		winTopY+0.02, roofY,
		-halfW+0.04, halfW-0.04, -halfL+0.10, halfL-0.10,
		-halfW+0.12, halfW-0.12, -halfL+0.18, halfL-0.18,
	)
	bs.body.AddTaperedBox(
		roofY, crownY,
		-halfW+0.12, halfW-0.12, -halfL+0.18, halfL-0.18,
		-halfW+0.28, halfW-0.28, -halfL+0.34, halfL-0.34,
	)

	// 4 chamfered corner body pillars framing the wrap-around glass
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfW - 0.11)
			pz := sz * (halfL - 0.17)
			bs.body.AddBoxCenter(px, (beltY+winTopY)*0.5, pz, 0.22, winTopY-beltY+0.06, 0.24)
		}
	}

	// 3. Wrap-around panoramic glass (both sides, front +Z, and rear -Z)
	sideZ := halfL - 0.30
	// Left & right panoramic side glass
	bs.glass.AddBox(halfW-0.06, beltY+0.02, -sideZ, halfW+0.015, winTopY, sideZ)
	bs.glass.AddBox(-halfW-0.015, beltY+0.02, -sideZ, -halfW+0.06, winTopY, sideZ)
	// Central sliding glass door frames on both sides
	doorHalfZ := math.Min(0.72, sideZ*0.42)
	for _, sx := range []float64{-1, 1} {
		x0 := sx * (halfW - 0.01)
		x1 := sx * (halfW + 0.026)
		bs.trim.AddBox(min(x0, x1), floorY+0.08, -doorHalfZ-0.04, max(x0, x1), winTopY+0.02, -doorHalfZ+0.02)
		bs.trim.AddBox(min(x0, x1), floorY+0.08, doorHalfZ-0.02, max(x0, x1), winTopY+0.02, doorHalfZ+0.04)
		bs.trim.AddBox(min(x0, x1), floorY+0.08, -0.02, max(x0, x1), winTopY+0.02, 0.02)
		// Lower door glass panels
		gx0 := sx * (halfW - 0.02)
		gx1 := sx * (halfW + 0.018)
		bs.glass.AddBox(min(gx0, gx1), floorY+0.20, -doorHalfZ+0.04, max(gx0, gx1), beltY+0.04, -0.04)
		bs.glass.AddBox(min(gx0, gx1), floorY+0.20, 0.04, max(gx0, gx1), beltY+0.04, doorHalfZ-0.04)
	}

	// Symmetrical front (+Z) & rear (-Z) panoramic windshields
	bs.glass.AddTaperedBox(
		beltY+0.02, winTopY,
		-halfW+0.22, halfW-0.22, halfL-0.10, halfL-0.01,
		-halfW+0.24, halfW-0.24, halfL-0.18, halfL-0.09,
	)
	bs.glass.AddTaperedBox(
		beltY+0.02, winTopY,
		-halfW+0.22, halfW-0.22, -halfL+0.01, -halfL+0.10,
		-halfW+0.24, halfW-0.24, -halfL+0.09, -halfL+0.18,
	)

	// 4. Glowing cyan front & rear autonomous LED light strips + top display strips
	// Front (+Z) full-width cyan light strip + roof destination strip
	bs.lightFront.AddBox(-halfW+0.16, beltY-0.14, halfL-0.04, halfW-0.16, beltY-0.02, halfL+0.025)
	bs.lightFront.AddBox(-halfW*0.52, winTopY+0.08, halfL-0.16, halfW*0.52, roofY-0.08, halfL-0.08)
	// Rear (-Z) full-width cyan light strip + red brake accent strip
	bs.lightFront.AddBox(-halfW+0.16, beltY-0.14, -halfL-0.025, halfW-0.16, beltY-0.02, -halfL+0.04)
	bs.lightRear.AddBox(-halfW+0.24, floorY+0.24, -halfL-0.02, halfW-0.24, floorY+0.34, -halfL+0.05)

	// 5. Symmetrical front & rear bumper diffusers + autonomous rooftop LiDAR sensor pod
	bs.trim.AddBox(-halfW+0.02, floorY-0.02, halfL-0.12, halfW-0.02, floorY+0.16, halfL+0.04)
	bs.trim.AddBox(-halfW+0.02, floorY-0.02, -halfL-0.04, halfW-0.02, floorY+0.16, -halfL+0.12)

	// Rooftop LiDAR turret & sensor array
	bs.trim.AddCylinder(mbusV(0, crownY-0.01, 0), mbusV(0, crownY+0.14, 0), 0.22, 0.18, 16, true, true)
	bs.lightFront.AddCylinder(mbusV(0, crownY+0.13, 0), mbusV(0, crownY+0.18, 0), 0.16, 0.16, 16, false, true)
	// Fore & aft corner sensor pods
	bs.trim.AddBoxCenter(0, crownY+0.04, halfL-0.50, 0.42, 0.08, 0.18)
	bs.trim.AddBoxCenter(0, crownY+0.04, -halfL+0.50, 0.42, 0.08, 0.18)
}

// BuildMeshBus builds a procedural bus scenemodel.Built with multi-material PBR and report.
func BuildMeshBus(opts MeshBusOptions) (*scenemodel.Built, MeshBusReport, error) {
	bodyCol, glassCol, trimCol, err := mbusNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshBusReport{}, err
	}

	var bs mbusBuilders
	switch opts.Style {
	case mbusStyleDoubleDecker:
		mbusBuildDoubleDecker(&bs, opts.Length)
	case mbusStyleSchool:
		mbusBuildSchool(&bs, opts.Length)
	case mbusStyleCoach:
		mbusBuildCoach(&bs, opts.Length)
	case mbusStyleShuttle:
		mbusBuildShuttle(&bs, opts.Length)
	default:
		mbusBuildCity(&bs, opts.Length)
	}

	// Material properties tuned per archetype
	bodyRough, bodyMetal := float32(0.30), float32(0.18)
	if opts.Style == mbusStyleShuttle {
		bodyRough, bodyMetal = 0.24, 0.28
	}

	// Tire (matte vulcanized rubber) & Rim (metallic alloy)
	tireLin := SRGBToLinearRGB([3]float64{0x1b / 255.0, 0x1c / 255.0, 0x1e / 255.0})
	tireCol := math3d.Vec4{X: float32(tireLin[0]), Y: float32(tireLin[1]), Z: float32(tireLin[2]), W: 1.0}

	rimLin := SRGBToLinearRGB([3]float64{0xb8 / 255.0, 0xc0 / 255.0, 0xc8 / 255.0})
	rimCol := math3d.Vec4{X: float32(rimLin[0]), Y: float32(rimLin[1]), Z: float32(rimLin[2]), W: 1.0}

	// Front lights / LED destination marquee / cyan shuttle light strips
	var frontHex [3]float64
	frontStrength := float32(2.8)
	switch opts.Style {
	case mbusStyleShuttle:
		frontHex = [3]float64{0x26 / 255.0, 0xf0 / 255.0, 0xff / 255.0} // glowing cyan
		frontStrength = 3.2
	case mbusStyleSchool:
		frontHex = [3]float64{0xff / 255.0, 0xdc / 255.0, 0x7a / 255.0} // warm amber-white
	default:
		frontHex = [3]float64{0xff / 255.0, 0xf4 / 255.0, 0xd2 / 255.0} // warm LED white
	}
	frontLin := SRGBToLinearRGB(frontHex)
	rearLin := SRGBToLinearRGB([3]float64{0xff / 255.0, 0x24 / 255.0, 0x1c / 255.0})

	frontBase := math3d.Vec4{X: float32(frontLin[0]), Y: float32(frontLin[1]), Z: float32(frontLin[2]), W: 1.0}
	frontEmissive := math3d.Vec3{
		X: float32(frontLin[0]) * frontStrength,
		Y: float32(frontLin[1]) * frontStrength,
		Z: float32(frontLin[2]) * frontStrength,
	}
	rearBase := math3d.Vec4{X: float32(rearLin[0]), Y: float32(rearLin[1]), Z: float32(rearLin[2]), W: 1.0}
	rearEmissive := math3d.Vec3{
		X: float32(rearLin[0]) * 2.6,
		Y: float32(rearLin[1]) * 2.6,
		Z: float32(rearLin[2]) * 2.6,
	}
	lightRough := float32(0.14)
	if !opts.Lit {
		frontBase = math3d.Vec4{X: frontBase.X * 0.18, Y: frontBase.Y * 0.18, Z: frontBase.Z * 0.18, W: 1.0}
		rearBase = math3d.Vec4{X: rearBase.X * 0.18, Y: rearBase.Y * 0.18, Z: rearBase.Z * 0.18, W: 1.0}
		frontEmissive = math3d.Vec3{}
		rearEmissive = math3d.Vec3{}
		lightRough = 0.36
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("bus")
	root.AddChild(node)

	parts := []scenemodel.Part{
		{
			Mesh:       bs.body.Mesh(),
			MeshID:     0,
			MaterialID: 0,
			Material: scenemodel.Material{
				Name:      "bus_body",
				BaseColor: bodyCol,
				Roughness: bodyRough,
				Metallic:  bodyMetal,
			},
		},
		{
			Mesh:       bs.glass.Mesh(),
			MeshID:     1,
			MaterialID: 1,
			Material: scenemodel.Material{
				Name:      "bus_glass",
				BaseColor: glassCol,
				Roughness: 0.08,
				Metallic:  0.12,
			},
		},
		{
			Mesh:       bs.trim.Mesh(),
			MeshID:     2,
			MaterialID: 2,
			Material: scenemodel.Material{
				Name:      "bus_trim",
				BaseColor: trimCol,
				Roughness: 0.50,
				Metallic:  0.25,
			},
		},
		{
			Mesh:       bs.tire.Mesh(),
			MeshID:     3,
			MaterialID: 3,
			Material: scenemodel.Material{
				Name:      "bus_tire",
				BaseColor: tireCol,
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			Mesh:       bs.rim.Mesh(),
			MeshID:     4,
			MaterialID: 4,
			Material: scenemodel.Material{
				Name:      "bus_rim",
				BaseColor: rimCol,
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			Mesh:       bs.lightFront.Mesh(),
			MeshID:     5,
			MaterialID: 5,
			Material: scenemodel.Material{
				Name:      "bus_light_front",
				BaseColor: frontBase,
				Roughness: lightRough,
				Metallic:  0.0,
				Emissive:  frontEmissive,
			},
		},
		{
			Mesh:       bs.lightRear.Mesh(),
			MeshID:     6,
			MaterialID: 6,
			Material: scenemodel.Material{
				Name:      "bus_light_rear",
				BaseColor: rearBase,
				Roughness: lightRough,
				Metallic:  0.0,
				Emissive:  rearEmissive,
			},
		},
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bus": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "bus",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				bMin[axis] = min(bMin[axis], pt[axis])
				bMax[axis] = max(bMax[axis], pt[axis])
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mbusCleanZero64(bMin[axis])
		bMax[axis] = mbusCleanZero64(bMax[axis])
	}

	rep := MeshBusReport{
		Style:      opts.Style,
		Length:     mbusCleanZero64(opts.Length),
		Lit:        opts.Lit,
		BodyColor:  opts.BodyColor,
		GlassColor: opts.GlassColor,
		TrimColor:  opts.TrimColor,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  len(parts),
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

// WriteMeshBusGLB generates a procedural bus and writes it atomically to outPath as a GLB file.
func WriteMeshBusGLB(outPath string, opts MeshBusOptions) (MeshBusReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBusReport{}, errors.New("gen mesh bus: output path is required")
	}
	built, rep, err := BuildMeshBus(opts)
	if err != nil {
		return MeshBusReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBusReport{}, fmt.Errorf("gen mesh bus: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBusReport{}, fmt.Errorf("gen mesh bus: mkdir: %w", err)
	}
	if err := mbusWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBusReport{}, fmt.Errorf("gen mesh bus: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbusWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbus-*.tmp")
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
