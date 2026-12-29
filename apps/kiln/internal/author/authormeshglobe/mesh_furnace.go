package authormeshglobe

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

// Supported procedural furnace, kiln, smelter, and crucible styles.
const (
	MeshFurnaceStyleStone    = "stone"
	MeshFurnaceStyleKiln     = "kiln"
	MeshFurnaceStyleBlast    = "blast"
	MeshFurnaceStyleCrucible = "crucible"
	MeshFurnaceStyleDwarven  = "dwarven"
)

// Default parameters and validation limits for BuildMeshFurnaceBuilt and BuildMeshFurnaceGLB.
const (
	DefaultMeshFurnaceStyle      = MeshFurnaceStyleStone
	DefaultMeshFurnaceHeight     = 2.2
	MinMeshFurnaceHeight         = 0.5
	MaxMeshFurnaceHeight         = 12.0
	DefaultMeshFurnaceRadius     = 0.75
	MinMeshFurnaceRadius         = 0.2
	MaxMeshFurnaceRadius         = 5.0
	DefaultMeshFurnaceLit        = true
	DefaultMeshFurnaceBodyColor  = "#6f6a63"
	DefaultMeshFurnaceMetalColor = "#34383f"
	DefaultMeshFurnaceFireColor  = "#ff5a14"
	DefaultMeshFurnaceSeed       = int64(1)

	mfrnInteriorColor      = "#1f1d1b"
	mfrnUnlitFireColor     = "#24211f"
	mfrnEmissiveScale      = float32(2.8)
	mfrnStoneRoughness     = float32(0.88)
	mfrnSteelBodyMetallic  = float32(0.76)
	mfrnSteelBodyRoughness = float32(0.46)
	mfrnMetalMetallic      = float32(0.86)
	mfrnMetalRoughness     = float32(0.38)
	mfrnInteriorRoughness  = float32(0.95)
	mfrnFireLitRoughness   = float32(0.30)
	mfrnFireUnlitRoughness = float32(0.94)
)

// MeshFurnaceStyles returns the supported procedural furnace styles in canonical order.
func MeshFurnaceStyles() []string {
	return []string{
		MeshFurnaceStyleStone,
		MeshFurnaceStyleKiln,
		MeshFurnaceStyleBlast,
		MeshFurnaceStyleCrucible,
		MeshFurnaceStyleDwarven,
	}
}

// MeshFurnaceOptions configures procedural furnace, kiln, blast tower, crucible, and dwarven smelter generation.
type MeshFurnaceOptions struct {
	Style      string
	Height     float64
	Radius     float64
	Lit        bool
	BodyColor  string
	MetalColor string
	FireColor  string
	Seed       int64
}

// DefaultMeshFurnaceOptions returns default parameters for BuildMeshFurnaceBuilt and BuildMeshFurnaceGLB.
func DefaultMeshFurnaceOptions() MeshFurnaceOptions {
	return MeshFurnaceOptions{
		Style:      DefaultMeshFurnaceStyle,
		Height:     DefaultMeshFurnaceHeight,
		Radius:     DefaultMeshFurnaceRadius,
		Lit:        DefaultMeshFurnaceLit,
		BodyColor:  DefaultMeshFurnaceBodyColor,
		MetalColor: DefaultMeshFurnaceMetalColor,
		FireColor:  DefaultMeshFurnaceFireColor,
		Seed:       DefaultMeshFurnaceSeed,
	}
}

// MeshFurnaceReport summarizes the generated furnace GLB mesh, materials, and world bounds.
type MeshFurnaceReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Radius      float64    `json:"radius"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
	Bytes       int        `json:"bytes,omitempty"`
}

type mfrnResolved struct {
	style      string
	height     float64
	radius     float64
	lit        bool
	seed       int64
	bodyColor  math3d.Vec4
	metalColor math3d.Vec4
	fireColor  math3d.Vec4
}

func mfrnResolveOptions(opts MeshFurnaceOptions) (mfrnResolved, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultMeshFurnaceStyle
	}
	validStyle := false
	for _, s := range MeshFurnaceStyles() {
		if style == s {
			validStyle = true
			break
		}
	}
	if !validStyle {
		return mfrnResolved{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshFurnaceStyles(), ", "), opts.Style)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < MinMeshFurnaceHeight || height > MaxMeshFurnaceHeight {
		return mfrnResolved{}, fmt.Errorf("gen mesh furnace: height must be in [%g, %g], got %v", MinMeshFurnaceHeight, MaxMeshFurnaceHeight, opts.Height)
	}

	radius := opts.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinMeshFurnaceRadius || radius > MaxMeshFurnaceRadius {
		return mfrnResolved{}, fmt.Errorf("gen mesh furnace: radius must be in [%g, %g], got %v", MinMeshFurnaceRadius, MaxMeshFurnaceRadius, opts.Radius)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = DefaultMeshFurnaceBodyColor
	}
	bodyCol, err := mfrnParseHexColor(bodyHex, "body-color")
	if err != nil {
		return mfrnResolved{}, err
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = DefaultMeshFurnaceMetalColor
	}
	metalCol, err := mfrnParseHexColor(metalHex, "metal-color")
	if err != nil {
		return mfrnResolved{}, err
	}

	fireHex := strings.TrimSpace(opts.FireColor)
	if fireHex == "" {
		fireHex = DefaultMeshFurnaceFireColor
	}
	fireCol, err := mfrnParseHexColor(fireHex, "fire-color")
	if err != nil {
		return mfrnResolved{}, err
	}

	return mfrnResolved{
		style:      style,
		height:     height,
		radius:     radius,
		lit:        opts.Lit,
		seed:       opts.Seed,
		bodyColor:  bodyCol,
		metalColor: metalCol,
		fireColor:  fireCol,
	}, nil
}

func mfrnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mfrnParseHexColor(raw, label string) (math3d.Vec4, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return math3d.Vec4{
		X: float32(mfrnSRGBToLinear(r)),
		Y: float32(mfrnSRGBToLinear(g)),
		Z: float32(mfrnSRGBToLinear(b)),
		W: 1,
	}, nil
}

// mfrnRNG is a deterministic splitmix64 PRNG so outputs are identical across platforms.
type mfrnRNG struct {
	state uint64
}

func mfrnNewRNG(seed int64) *mfrnRNG {
	return &mfrnRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mfrnRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrnRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfrnRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

type mfrnVec [3]float64

func (v mfrnVec) Add(o mfrnVec) mfrnVec { return mfrnVec{v[0] + o[0], v[1] + o[1], v[2] + o[2]} }

func (v mfrnVec) Sub(o mfrnVec) mfrnVec { return mfrnVec{v[0] - o[0], v[1] - o[1], v[2] - o[2]} }

func (v mfrnVec) Scale(s float64) mfrnVec {
	return mfrnVec{v[0] * s, v[1] * s, v[2] * s}
}

func (v mfrnVec) Dot(o mfrnVec) float64 { return v[0]*o[0] + v[1]*o[1] + v[2]*o[2] }

func (v mfrnVec) Cross(o mfrnVec) mfrnVec {
	return mfrnVec{
		v[1]*o[2] - v[2]*o[1],
		v[2]*o[0] - v[0]*o[2],
		v[0]*o[1] - v[1]*o[0],
	}
}

func (v mfrnVec) Length() float64 { return math.Sqrt(v.Dot(v)) }

func (v mfrnVec) Norm() mfrnVec {
	l := v.Length()
	if l < 1e-12 {
		return mfrnVec{0, 1, 0}
	}
	return v.Scale(1.0 / l)
}

type mfrnMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mfrnMesh) Empty() bool { return len(m.idx) == 0 }

func (m *mfrnMesh) pushVert(p, n mfrnVec, u, v float64) uint32 {
	id := uint32(len(m.pos))
	nn := n.Norm()
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mfrnMesh) AddFlatTri(a, b, c mfrnVec, ua, ub, uc [2]float64) {
	n := b.Sub(a).Cross(c.Sub(a))
	if n.Length() < 1e-12 {
		return
	}
	nn := n.Norm()
	ia := m.pushVert(a, nn, ua[0], ua[1])
	ib := m.pushVert(b, nn, ub[0], ub[1])
	ic := m.pushVert(c, nn, uc[0], uc[1])
	m.idx = append(m.idx, ia, ib, ic)
}

func (m *mfrnMesh) AddFlatQuad(a, b, c, d mfrnVec, ua, ub, uc, ud [2]float64) {
	n := b.Sub(a).Cross(c.Sub(a))
	if n.Length() < 1e-12 {
		n = c.Sub(a).Cross(d.Sub(a))
	}
	if n.Length() < 1e-12 {
		return
	}
	nn := n.Norm()
	ia := m.pushVert(a, nn, ua[0], ua[1])
	ib := m.pushVert(b, nn, ub[0], ub[1])
	ic := m.pushVert(c, nn, uc[0], uc[1])
	id := m.pushVert(d, nn, ud[0], ud[1])
	m.idx = append(m.idx, ia, ib, ic, ia, ic, id)
}

// addBoxFrame adds an oriented solid box centered at center with full extents size along unit axes xA, yA, zA.
func (m *mfrnMesh) addBoxFrame(center, size, xA, yA, zA mfrnVec) {
	hx := xA.Norm().Scale(size[0] * 0.5)
	hy := yA.Norm().Scale(size[1] * 0.5)
	hz := zA.Norm().Scale(size[2] * 0.5)

	p := func(sx, sy, sz float64) mfrnVec {
		return center.Add(hx.Scale(sx)).Add(hy.Scale(sy)).Add(hz.Scale(sz))
	}
	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Z face
	m.AddFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), u00, u10, u11, u01)
	// -Z face
	m.AddFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), u00, u10, u11, u01)
	// +X face
	m.AddFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), u00, u10, u11, u01)
	// -X face
	m.AddFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), u00, u10, u11, u01)
	// +Y face
	m.AddFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), u00, u10, u11, u01)
	// -Y face
	m.AddFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), u00, u10, u11, u01)
}

// addBox adds an axis-aligned box rotated around Y by rotY radians.
func (m *mfrnMesh) AddBox(center, size mfrnVec, rotY float64) {
	c, s := math.Cos(rotY), math.Sin(rotY)
	xA := mfrnVec{c, 0, -s}
	yA := mfrnVec{0, 1, 0}
	zA := mfrnVec{s, 0, c}
	m.addBoxFrame(center, size, xA, yA, zA)
}

func mfrnOrthoBasis(axis mfrnVec) (u, v mfrnVec) {
	n := axis.Norm()
	ref := mfrnVec{0, 1, 0}
	if math.Abs(n.Dot(ref)) > 0.92 {
		ref = mfrnVec{1, 0, 0}
	}
	u = ref.Cross(n).Norm()
	v = n.Cross(u).Norm()
	return u, v
}

// addCylinder adds a tapered cylinder from p0 to p1 with radii r0, r1 and optional end caps.
func (m *mfrnMesh) AddCylinder(p0, p1 mfrnVec, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.Sub(p0)
	h := axis.Length()
	if h < 1e-9 {
		return
	}
	nAxis := axis.Scale(1.0 / h)
	uA, vA := mfrnOrthoBasis(nAxis)

	slope := (r0 - r1) / h
	ring0 := make([]mfrnVec, segs+1)
	ring1 := make([]mfrnVec, segs+1)
	nrms := make([]mfrnVec, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uA.Scale(ca).Add(vA.Scale(sa))
		ring0[i] = p0.Add(radial.Scale(r0))
		ring1[i] = p1.Add(radial.Scale(r1))
		nrms[i] = radial.Add(nAxis.Scale(slope)).Norm()
	}

	// Side wall: verify winding matches radial outward normal.
	// dP/dAxis = nAxis, dP/dAng = -sin*uA + cos*vA.
	// nAxis x (dP/dAng) = -(radial) because uA x vA = nAxis => nAxis x vA = -uA, nAxis x (-uA) = -vA.
	// Therefore (dP/dAng) x nAxis = +radial (outward).
	base := uint32(len(m.pos))
	for i := 0; i <= segs; i++ {
		uCoord := float64(i) / float64(segs)
		m.pushVert(ring0[i], nrms[i], uCoord, 0)
		m.pushVert(ring1[i], nrms[i], uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		a0 := base + uint32(2*i)
		a1 := base + uint32(2*i+1)
		b0 := base + uint32(2*(i+1))
		b1 := base + uint32(2*(i+1)+1)
		m.idx = append(m.idx, a0, b0, b1, a0, b1, a1)
	}

	if cap0 && r0 > 1e-6 {
		negN := nAxis.Scale(-1)
		cIdx := m.pushVert(p0, negN, 0.5, 0.5)
		capBase := uint32(len(m.pos))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			m.pushVert(ring0[i], negN, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.idx = append(m.idx, cIdx, capBase+uint32(i+1), capBase+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.pushVert(p1, nAxis, 0.5, 0.5)
		capBase := uint32(len(m.pos))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			m.pushVert(ring1[i], nAxis, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.idx = append(m.idx, cIdx, capBase+uint32(i), capBase+uint32(i+1))
		}
	}
}

type mfrnLatheRing struct {
	y float64
	r float64
}

// addLathe creates a Y-axis surface of revolution from bottom to top rings with optional radial jitter.
func (m *mfrnMesh) AddLathe(rings []mfrnLatheRing, segs int, capBottom, capTop bool, jitter func(ri, si int, ang, y, r float64) float64) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	nR := len(rings)
	pts := make([][]mfrnVec, nR)
	for ri, rg := range rings {
		pts[ri] = make([]mfrnVec, segs+1)
		for si := 0; si <= segs; si++ {
			idx := si % segs
			ang := 2 * math.Pi * float64(idx) / float64(segs)
			rad := rg.r
			if jitter != nil && rad > 1e-6 {
				rad += jitter(ri, idx, ang, rg.y, rad)
				if rad < 1e-4 {
					rad = 1e-4
				}
			}
			pts[ri][si] = mfrnVec{rad * math.Cos(ang), rg.y, rad * math.Sin(ang)}
		}
	}

	// Build side quads with exact outward face normals (or smooth averaged per ring).
	// For angle increasing CCW in XZ (x=cos, z=sin), +Y x +dAng = +radial (outward).
	for ri := 0; ri < nR-1; ri++ {
		v0 := float64(ri) / float64(nR-1)
		v1 := float64(ri+1) / float64(nR-1)
		for si := 0; si < segs; si++ {
			u0 := float64(si) / float64(segs)
			u1 := float64(si+1) / float64(segs)
			p00 := pts[ri][si]
			p10 := pts[ri+1][si]
			p11 := pts[ri+1][si+1]
			p01 := pts[ri][si+1]
			m.AddFlatQuad(p00, p10, p11, p01, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	if capBottom && rings[0].r > 1e-5 {
		c := mfrnVec{0, rings[0].y, 0}
		down := mfrnVec{0, -1, 0}
		cIdx := m.pushVert(c, down, 0.5, 0.5)
		capBase := uint32(len(m.pos))
		for si := 0; si <= segs; si++ {
			ang := 2 * math.Pi * float64(si) / float64(segs)
			m.pushVert(pts[0][si], down, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for si := 0; si < segs; si++ {
			m.idx = append(m.idx, cIdx, capBase+uint32(si), capBase+uint32(si+1))
		}
	}
	if capTop && rings[nR-1].r > 1e-5 {
		c := mfrnVec{0, rings[nR-1].y, 0}
		up := mfrnVec{0, 1, 0}
		cIdx := m.pushVert(c, up, 0.5, 0.5)
		capBase := uint32(len(m.pos))
		for si := 0; si <= segs; si++ {
			ang := 2 * math.Pi * float64(si) / float64(segs)
			m.pushVert(pts[nR-1][si], up, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for si := 0; si < segs; si++ {
			m.idx = append(m.idx, cIdx, capBase+uint32(si+1), capBase+uint32(si))
		}
	}
}

// addHollowRing creates a thick cylindrical collar / rim between y0 and y1 with outerR > innerR.
func (m *mfrnMesh) addHollowRing(y0, y1, innerR, outerR float64, segs int) {
	if segs < 3 || outerR <= innerR+1e-5 || y1 <= y0+1e-5 {
		return
	}
	o0 := make([]mfrnVec, segs+1)
	o1 := make([]mfrnVec, segs+1)
	i0 := make([]mfrnVec, segs+1)
	i1 := make([]mfrnVec, segs+1)
	for s := 0; s <= segs; s++ {
		ang := 2 * math.Pi * float64(s%segs) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		o0[s] = mfrnVec{outerR * ca, y0, outerR * sa}
		o1[s] = mfrnVec{outerR * ca, y1, outerR * sa}
		i0[s] = mfrnVec{innerR * ca, y0, innerR * sa}
		i1[s] = mfrnVec{innerR * ca, y1, innerR * sa}
	}
	for s := 0; s < segs; s++ {
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		// Outer wall (outward)
		m.AddFlatQuad(o0[s], o1[s], o1[s+1], o0[s+1], [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Inner wall (inward toward axis)
		m.AddFlatQuad(i0[s], i0[s+1], i1[s+1], i1[s], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Top rim (+Y)
		m.AddFlatQuad(o1[s], i1[s], i1[s+1], o1[s+1], [2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		// Bottom rim (-Y)
		m.AddFlatQuad(i0[s], o0[s], o0[s+1], i0[s+1], [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

// addTorus adds a closed torus centered at center around axis with majorR and tube minorR.
func (m *mfrnMesh) AddTorus(center, axis mfrnVec, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	nAxis := axis.Norm()
	uA, vA := mfrnOrthoBasis(nAxis)

	pts := make([][]mfrnVec, majorSegs+1)
	nrms := make([][]mfrnVec, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := uA.Scale(ct).Add(vA.Scale(st))
		ringCenter := center.Add(radDir.Scale(majorR))
		pts[i] = make([]mfrnVec, minorSegs+1)
		nrms[i] = make([]mfrnVec, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			phi := 2 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			outDir := radDir.Scale(cp).Add(nAxis.Scale(sp))
			pts[i][j] = ringCenter.Add(outDir.Scale(minorR))
			nrms[i][j] = outDir
		}
	}

	// Verify winding: dP/dTheta = -st*uA + ct*vA (tangent along major ring).
	// dP/dPhi = -sp*radDir + cp*nAxis.
	// At theta=0, phi=0: radDir=uA, dP/dTheta=vA, dP/dPhi=nAxis.
	// dP/dTheta x dP/dPhi = vA x nAxis = +uA = +outDir (outward!).
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			ia := m.pushVert(pts[i][j], nrms[i][j], u0, v0)
			ib := m.pushVert(pts[i+1][j], nrms[i+1][j], u1, v0)
			ic := m.pushVert(pts[i+1][j+1], nrms[i+1][j+1], u1, v1)
			id := m.pushVert(pts[i][j+1], nrms[i][j+1], u0, v1)
			m.idx = append(m.idx, ia, ib, ic, ia, ic, id)
		}
	}
}

// addTube sweeps a circular cross-section along pts with matching radii using parallel-transport frames.
func (m *mfrnMesh) AddTube(pts []mfrnVec, radii []float64, segs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	tangents := make([]mfrnVec, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = pts[1].Sub(pts[0]).Norm()
		case i == n-1:
			tangents[i] = pts[n-1].Sub(pts[n-2]).Norm()
		default:
			t := pts[i+1].Sub(pts[i-1])
			if t.Length() < 1e-9 {
				t = pts[i+1].Sub(pts[i])
			}
			tangents[i] = t.Norm()
		}
	}

	uFrames := make([]mfrnVec, n)
	vFrames := make([]mfrnVec, n)
	uFrames[0], vFrames[0] = mfrnOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		// Parallel transport previous uFrame onto plane perpendicular to tangents[i].
		u := uFrames[i-1].Sub(tangents[i].Scale(uFrames[i-1].Dot(tangents[i])))
		if u.Length() < 1e-6 {
			u, vFrames[i] = mfrnOrthoBasis(tangents[i])
			uFrames[i] = u
		} else {
			uFrames[i] = u.Norm()
			vFrames[i] = tangents[i].Cross(uFrames[i]).Norm()
		}
	}

	rings := make([][]mfrnVec, n)
	nrms := make([][]mfrnVec, n)
	for i := 0; i < n; i++ {
		rings[i] = make([]mfrnVec, segs+1)
		nrms[i] = make([]mfrnVec, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j%segs) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := uFrames[i].Scale(ca).Add(vFrames[i].Scale(sa))
			rings[i][j] = pts[i].Add(rad.Scale(radii[i]))
			nrms[i][j] = rad
		}
	}

	// Same orientation as addCylinder: (dP/dAng) x tangent = +radial (outward).
	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for j := 0; j < segs; j++ {
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			ia := m.pushVert(rings[i][j], nrms[i][j], u0, v0)
			ib := m.pushVert(rings[i][j+1], nrms[i][j+1], u1, v0)
			ic := m.pushVert(rings[i+1][j+1], nrms[i+1][j+1], u1, v1)
			id := m.pushVert(rings[i+1][j], nrms[i+1][j], u0, v1)
			m.idx = append(m.idx, ia, ib, ic, ia, ic, id)
		}
	}

	if capStart && radii[0] > 1e-6 {
		negT := tangents[0].Scale(-1)
		cIdx := m.pushVert(pts[0], negT, 0.5, 0.5)
		capBase := uint32(len(m.pos))
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			m.pushVert(rings[0][j], negT, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.idx = append(m.idx, cIdx, capBase+uint32(j+1), capBase+uint32(j))
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		tEnd := tangents[n-1]
		cIdx := m.pushVert(pts[n-1], tEnd, 0.5, 0.5)
		capBase := uint32(len(m.pos))
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			m.pushVert(rings[n-1][j], tEnd, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.idx = append(m.idx, cIdx, capBase+uint32(j), capBase+uint32(j+1))
		}
	}
}

// addRock adds a deterministically perturbed stone or coal nugget centered at center with radii.
func (m *mfrnMesh) AddRock(center, radii mfrnVec, rng *mfrnRNG, latSegs, lonSegs int, bump float64) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 5 {
		lonSegs = 5
	}
	phase1 := rng.RangeF(0, 2*math.Pi)
	phase2 := rng.RangeF(0, 2*math.Pi)
	phase3 := rng.RangeF(0, 2*math.Pi)

	pts := make([][]mfrnVec, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := math.Pi * float64(i) / float64(latSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		pts[i] = make([]mfrnVec, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			theta := 2 * math.Pi * float64(j%lonSegs) / float64(lonSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			disp := 1.0 + bump*(0.5*math.Sin(3*theta+phase1)*sp+0.35*math.Cos(2*phi+phase2)+0.15*math.Sin(5*theta+2*phi+phase3))
			pts[i][j] = mfrnVec{
				center[0] + radii[0]*nx*disp,
				center[1] + radii[1]*ny*disp,
				center[2] + radii[2]*nz*disp,
			}
		}
	}

	// Sphere winding: i goes from north pole (+Y) down to south pole (-Y), j goes CCW in XZ.
	// dP/dPhi points downward (-Y), dP/dTheta points +Z at theta=0.
	// (dP/dTheta) x (dP/dPhi) = (+Z) x (-Y) = +X (outward!).
	for i := 0; i < latSegs; i++ {
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)
			p00 := pts[i][j]
			p01 := pts[i][j+1]
			p11 := pts[i+1][j+1]
			p10 := pts[i+1][j]
			if i > 0 {
				m.AddFlatTri(p00, p01, p11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if i < latSegs-1 {
				m.AddFlatTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// addArchVoussoirs places a semicircular arch of stone/brick voussoirs in the XY plane extruded along Z.
func (m *mfrnMesh) AddArchVoussoirs(center mfrnVec, innerR, thickness, depth float64, count int, rng *mfrnRNG, jitter float64) {
	if count < 3 {
		count = 3
	}
	midR := innerR + thickness*0.5
	arcStep := math.Pi / float64(count)
	for i := 0; i < count; i++ {
		ang := (float64(i) + 0.5) * arcStep
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mfrnVec{ca, sa, 0}
		tanDir := mfrnVec{-sa, ca, 0}
		zDir := mfrnVec{0, 0, 1}
		jR := 1.0
		jD := 1.0
		if rng != nil && jitter > 0 {
			jR = rng.RangeF(1.0-jitter, 1.0+jitter)
			jD = rng.RangeF(1.0-jitter, 1.0+jitter)
		}
		pos := center.Add(radDir.Scale(midR))
		segLen := midR * arcStep * 0.96
		m.addBoxFrame(pos, mfrnVec{thickness * jR, segLen, depth * jD}, radDir, tanDir, zDir)
	}
}

type mfrnBuckets struct {
	body     mfrnMesh
	metal    mfrnMesh
	interior mfrnMesh
	fire     mfrnMesh
}

func (b *mfrnBuckets) All() []*mfrnMesh {
	return []*mfrnMesh{&b.body, &b.metal, &b.interior, &b.fire}
}

// groundAndBounds shifts all geometry vertically so minY == 0 and returns exact world bounds.
func (b *mfrnBuckets) groundAndBounds() ([3]float64, [3]float64) {
	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range b.All() {
		for _, p := range m.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minB[0] {
				minB[0] = x
			}
			if y < minB[1] {
				minB[1] = y
			}
			if z < minB[2] {
				minB[2] = z
			}
			if x > maxB[0] {
				maxB[0] = x
			}
			if y > maxB[1] {
				maxB[1] = y
			}
			if z > maxB[2] {
				maxB[2] = z
			}
		}
	}
	if math.IsInf(minB[1], 1) {
		return [3]float64{}, [3]float64{}
	}
	shiftY := float32(-minB[1])
	for _, m := range b.All() {
		for i := range m.pos {
			m.pos[i].Y += shiftY
		}
	}
	maxB[1] -= minB[1]
	minB[1] = 0
	return minB, maxB
}

// buildStoneFurnace generates a cobbled-stone conical/domed survival ore smelting furnace.
func mfrnBuildStone(b *mfrnBuckets, cfg mfrnResolved, rng *mfrnRNG) {
	H := cfg.height
	R := cfg.radius

	// 1. Circular cobbled base plinth.
	plinthH := H * 0.08
	b.body.AddLathe([]mfrnLatheRing{
		{y: 0, r: R * 1.08},
		{y: plinthH * 0.7, r: R * 1.05},
		{y: plinthH, r: R * 0.98},
	}, 20, true, true, func(ri, si int, ang, y, r float64) float64 {
		return R * 0.025 * math.Sin(float64(si)*2.7+float64(ri)*1.3+rng.RangeF(-0.08, 0.08))
	})

	// Perimeter cobble stones ringing the base.
	cobbleCount := 14
	for i := 0; i < cobbleCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(cobbleCount)
		// Leave opening at +Z (ang around pi/2) for the hearth apron.
		if math.Abs(ang-math.Pi*0.5) < 0.42 {
			continue
		}
		cr := R * rng.RangeF(0.96, 1.04)
		cx := cr * math.Cos(ang)
		cz := cr * math.Sin(ang)
		b.body.AddRock(
			mfrnVec{cx, plinthH * 0.55, cz},
			mfrnVec{R * rng.RangeF(0.16, 0.22), plinthH * rng.RangeF(0.65, 0.95), R * rng.RangeF(0.16, 0.22)},
			rng, 4, 7, 0.16,
		)
	}

	// 2. Main conical/domed stone smelter belly.
	bellyBase := plinthH
	bellyTop := H * 0.62
	rings := []mfrnLatheRing{
		{y: bellyBase, r: R * 0.96},
		{y: bellyBase + (bellyTop-bellyBase)*0.22, r: R * 0.94},
		{y: bellyBase + (bellyTop-bellyBase)*0.48, r: R * 0.85},
		{y: bellyBase + (bellyTop-bellyBase)*0.72, r: R * 0.69},
		{y: bellyBase + (bellyTop-bellyBase)*0.90, r: R * 0.48},
		{y: bellyTop, r: R * 0.34},
	}
	b.body.AddLathe(rings, 20, true, false, func(ri, si int, ang, y, r float64) float64 {
		bump := math.Sin(float64(si)*3.0+float64(ri)*2.1) * R * 0.022
		return bump + rng.RangeF(-R*0.012, R*0.012)
	})

	// Scattered projecting masonry cobbles embedded around the belly.
	for tier := 0; tier < 3; tier++ {
		ty := bellyBase + (bellyTop-bellyBase)*(0.2+0.25*float64(tier))
		tr := R * (0.91 - 0.14*float64(tier))
		nStones := 10 - tier*2
		for i := 0; i < nStones; i++ {
			ang := 2*math.Pi*(float64(i)+0.5*float64(tier))/float64(nStones) + rng.RangeF(-0.1, 0.1)
			if math.Abs(math.Mod(ang+2*math.Pi, 2*math.Pi)-math.Pi*0.5) < 0.52 {
				continue
			}
			b.body.AddRock(
				mfrnVec{tr * math.Cos(ang), ty, tr * math.Sin(ang)},
				mfrnVec{R * rng.RangeF(0.11, 0.16), H * rng.RangeF(0.045, 0.065), R * rng.RangeF(0.11, 0.16)},
				rng, 4, 6, 0.18,
			)
		}
	}

	// 3. Tapered stone chimney stack with stone collar lip & hollow flue top.
	chimBase := bellyTop - H*0.02
	chimTop := H * 0.96
	b.body.AddLathe([]mfrnLatheRing{
		{y: chimBase, r: R * 0.36},
		{y: chimBase + (chimTop-chimBase)*0.35, r: R * 0.31},
		{y: chimBase + (chimTop-chimBase)*0.72, r: R * 0.27},
		{y: chimTop, r: R * 0.25},
	}, 14, false, false, func(ri, si int, ang, y, r float64) float64 {
		return rng.RangeF(-R*0.01, R*0.01)
	})
	// Chimney crown collar and dark recessed flue.
	b.body.addHollowRing(chimTop-H*0.03, H, R*0.18, R*0.30, 14)
	b.interior.AddCylinder(mfrnVec{0, chimTop - H*0.14, 0}, mfrnVec{0, H - 0.015, 0}, R*0.175, R*0.175, 12, true, true)

	// 4. Recessed arched firebox opening facing +Z.
	mouthW := R * 0.68
	mouthH := H * 0.24
	mouthZ := R * 0.86
	hearthY := plinthH

	// Stone hearth apron slab extending in front of firebox.
	b.body.AddBox(mfrnVec{0, hearthY * 0.55, mouthZ + R*0.20}, mfrnVec{mouthW * 1.48, hearthY * 1.1, R * 0.42}, 0)

	// Side stone jamb pillars flanking the arched mouth.
	jambW := R * 0.18
	jambH := mouthH * 0.65
	b.body.AddBox(mfrnVec{-mouthW*0.5 - jambW*0.42, hearthY + jambH*0.5, mouthZ + R*0.06}, mfrnVec{jambW, jambH, R * 0.36}, 0)
	b.body.AddBox(mfrnVec{mouthW*0.5 + jambW*0.42, hearthY + jambH*0.5, mouthZ + R*0.06}, mfrnVec{jambW, jambH, R * 0.36}, 0)

	// Semicircular arched voussoir stone surround.
	archCenter := mfrnVec{0, hearthY + jambH, mouthZ + R*0.07}
	b.body.AddArchVoussoirs(archCenter, mouthW*0.46, R*0.18, R*0.34, 9, rng, 0.08)

	// Dark soot-lined recessed firebox chamber inside the mouth.
	b.interior.AddBox(mfrnVec{0, hearthY + mouthH*0.46, mouthZ - R*0.12}, mfrnVec{mouthW * 0.92, mouthH * 0.92, R * 0.38}, 0)
	b.interior.AddCylinder(
		mfrnVec{0, hearthY + jambH, mouthZ - R*0.28},
		mfrnVec{0, hearthY + jambH, mouthZ + R*0.04},
		mouthW*0.45, mouthW*0.45, 14, true, true,
	)

	// 5. Glowing molten coal bed and embers inside the firebox.
	b.fire.AddCylinder(
		mfrnVec{0, hearthY + 0.01, mouthZ - R*0.02},
		mfrnVec{0, hearthY + H*0.045, mouthZ - R*0.02},
		mouthW*0.46, mouthW*0.38, 14, true, true,
	)
	for i := 0; i < 11; i++ {
		cx := rng.RangeF(-mouthW*0.36, mouthW*0.36)
		cz := mouthZ + rng.RangeF(-R*0.12, R*0.16)
		cy := hearthY + H*rng.RangeF(0.03, 0.075)
		b.fire.AddRock(
			mfrnVec{cx, cy, cz},
			mfrnVec{R * rng.RangeF(0.06, 0.11), H * rng.RangeF(0.025, 0.045), R * rng.RangeF(0.06, 0.11)},
			rng, 3, 6, 0.22,
		)
	}

	// 6. Wrought-iron reinforcement bands and lower firebox grate bars.
	b.metal.AddTorus(mfrnVec{0, bellyBase + (bellyTop-bellyBase)*0.52, 0}, mfrnVec{0, 1, 0}, R*0.84, R*0.026, 24, 8)
	b.metal.AddTorus(mfrnVec{0, bellyTop + H*0.02, 0}, mfrnVec{0, 1, 0}, R*0.36, R*0.024, 18, 8)
	// Iron grate bars across the lower firebox mouth.
	for i := -2; i <= 2; i++ {
		gx := float64(i) * mouthW * 0.17
		b.metal.AddCylinder(
			mfrnVec{gx, hearthY + 0.02, mouthZ + R*0.12},
			mfrnVec{gx, hearthY + mouthH*0.52, mouthZ + R*0.12},
			R*0.016, R*0.016, 6, true, true,
		)
	}
	b.metal.AddCylinder(
		mfrnVec{-mouthW * 0.46, hearthY + mouthH*0.48, mouthZ + R*0.12},
		mfrnVec{mouthW * 0.46, hearthY + mouthH*0.48, mouthZ + R*0.12},
		R*0.02, R*0.02, 8, true, true,
	)
}

// mfrnBuildKiln generates a domed masonry pottery/brick baking kiln with banded iron tension rings and arched loading tunnel.
func mfrnBuildKiln(b *mfrnBuckets, cfg mfrnResolved, rng *mfrnRNG) {
	H := cfg.height
	R := cfg.radius

	// 1. Stepped circular masonry foundation.
	baseH := H * 0.09
	b.body.AddCylinder(mfrnVec{0, 0, 0}, mfrnVec{0, baseH * 0.55, 0}, R*1.08, R*1.06, 24, true, true)
	b.body.AddCylinder(mfrnVec{0, baseH * 0.55, 0}, mfrnVec{0, baseH, 0}, R*1.02, R*1.0, 24, true, true)

	// 2. Beehive domed masonry kiln body with subtle brick-course ribbing.
	domeBase := baseH
	domeTop := H * 0.80
	const domeSteps = 10
	rings := make([]mfrnLatheRing, domeSteps+1)
	for i := 0; i <= domeSteps; i++ {
		t := float64(i) / float64(domeSteps)
		y := domeBase + (domeTop-domeBase)*t
		// Beehive dome curve: gentle vertical lower wall transitioning smoothly into rounded dome.
		var r float64
		if t < 0.35 {
			r = R * (0.98 - 0.04*(t/0.35))
		} else {
			u := (t - 0.35) / 0.65
			r = R * (0.26 + 0.68*math.Cos(u*math.Pi*0.48))
		}
		// Subtle masonry course ridge.
		if i%2 == 1 {
			r += R * 0.012
		}
		rings[i] = mfrnLatheRing{y: y, r: r}
	}
	b.body.AddLathe(rings, 24, true, false, func(ri, si int, ang, y, r float64) float64 {
		return rng.RangeF(-R*0.008, R*0.008)
	})

	// 3. Banded iron tension rings with bolted tension turnbuckle lugs.
	bandFracs := []float64{0.18, 0.42, 0.66}
	for bi, f := range bandFracs {
		by := domeBase + (domeTop-domeBase)*f
		var br float64
		if f < 0.35 {
			br = R * (0.98 - 0.04*(f/0.35))
		} else {
			u := (f - 0.35) / 0.65
			br = R * (0.26 + 0.68*math.Cos(u*math.Pi*0.48))
		}
		bandH := H * 0.026
		b.metal.addHollowRing(by-bandH*0.5, by+bandH*0.5, br-R*0.01, br+R*0.032, 24)
		// Tension lug clasps at ±X.
		for _, side := range []float64{-1, 1} {
			lx := side * (br + R*0.045)
			b.metal.AddBox(mfrnVec{lx, by, 0}, mfrnVec{R * 0.06, bandH * 1.65, R * 0.10}, 0)
			if bi < 2 {
				b.metal.AddCylinder(
					mfrnVec{lx, by, -R * 0.07},
					mfrnVec{lx, by, R * 0.07},
					R*0.015, R*0.015, 6, true, true,
				)
			}
		}
	}

	// 4. Top brick vent flue and iron damper collar.
	flueBase := domeTop - H*0.02
	flueTop := H * 0.95
	b.body.addHollowRing(flueBase, flueTop, R*0.18, R*0.28, 16)
	b.body.addHollowRing(flueTop, H, R*0.17, R*0.32, 16)
	b.metal.addHollowRing(flueBase+H*0.04, flueBase+H*0.07, R*0.27, R*0.305, 16)
	b.interior.AddCylinder(mfrnVec{0, flueBase - H*0.05, 0}, mfrnVec{0, H - 0.02, 0}, R*0.175, R*0.175, 14, true, true)

	// 5. Projecting arched brick loading tunnel along +Z.
	tunW := R * 0.72
	tunWall := R * 0.16
	tunJambH := H * 0.17
	tunStartZ := R * 0.72
	tunEndZ := R * 1.24
	tunLen := tunEndZ - tunStartZ
	tunMidZ := (tunStartZ + tunEndZ) * 0.5

	// Tunnel floor hearth.
	b.body.AddBox(mfrnVec{0, baseH * 0.55, tunMidZ + R*0.04}, mfrnVec{tunW + tunWall*2.4, baseH * 1.1, tunLen + R*0.16}, 0)
	// Tunnel left/right brick walls.
	b.body.AddBox(mfrnVec{-tunW*0.5 - tunWall*0.5, baseH + tunJambH*0.5, tunMidZ}, mfrnVec{tunWall, tunJambH, tunLen}, 0)
	b.body.AddBox(mfrnVec{tunW*0.5 + tunWall*0.5, baseH + tunJambH*0.5, tunMidZ}, mfrnVec{tunWall, tunJambH, tunLen}, 0)
	// Arched brick barrel vault over loading tunnel.
	b.body.AddArchVoussoirs(mfrnVec{0, baseH + tunJambH, tunMidZ}, tunW*0.48, tunWall*1.08, tunLen*1.04, 11, rng, 0.04)

	// Iron arch lintel strap and door hinge pins on tunnel front face.
	b.metal.AddBox(mfrnVec{-tunW*0.5 - tunWall*0.55, baseH + tunJambH*0.35, tunEndZ + R*0.015}, mfrnVec{R * 0.08, R * 0.045, R * 0.04}, 0)
	b.metal.AddBox(mfrnVec{-tunW*0.5 - tunWall*0.55, baseH + tunJambH*0.80, tunEndZ + R*0.015}, mfrnVec{R * 0.08, R * 0.045, R * 0.04}, 0)

	// Dark interior baking chamber + glowing kiln fire bed inside tunnel.
	b.interior.AddBox(mfrnVec{0, baseH + tunJambH*0.5, tunStartZ + tunLen*0.28}, mfrnVec{tunW * 0.94, tunJambH * 0.96, tunLen * 0.56}, 0)
	b.interior.AddCylinder(
		mfrnVec{0, baseH + tunJambH, tunStartZ},
		mfrnVec{0, baseH + tunJambH, tunStartZ + tunLen*0.58},
		tunW*0.46, tunW*0.46, 14, true, true,
	)

	// Glowing kiln hearth coals.
	b.fire.AddBox(mfrnVec{0, baseH + H*0.025, tunMidZ - R*0.02}, mfrnVec{tunW * 0.86, H * 0.045, tunLen * 0.72}, 0)
	for i := 0; i < 8; i++ {
		cx := rng.RangeF(-tunW*0.35, tunW*0.35)
		cz := rng.RangeF(tunStartZ+R*0.06, tunEndZ-R*0.08)
		b.fire.AddRock(
			mfrnVec{cx, baseH + H*0.055, cz},
			mfrnVec{R * rng.RangeF(0.05, 0.09), H * rng.RangeF(0.022, 0.036), R * rng.RangeF(0.05, 0.09)},
			rng, 3, 6, 0.18,
		)
	}
}

// mfrnBuildBlast generates a heavy industrial riveted-steel blast furnace tower with twin side heat-exchanger pipes,
// flanged collar rings, glowing slag tap port, and tall smokestack.
func mfrnBuildBlast(b *mfrnBuckets, cfg mfrnResolved, rng *mfrnRNG) {
	H := cfg.height
	R := cfg.radius

	// 1. Octagonal concrete/steel foundation plinth.
	baseH := H * 0.09
	b.metal.AddCylinder(mfrnVec{0, 0, 0}, mfrnVec{0, baseH, 0}, R*1.10, R*1.04, 8, true, true)

	// 2. Multi-tier riveted-steel blast furnace tower (hearth, bosh, belly, shaft).
	towerTop := H * 0.68
	b.body.AddLathe([]mfrnLatheRing{
		{y: baseH, r: R * 0.90},
		{y: H * 0.22, r: R * 0.92},
		{y: H * 0.30, r: R * 0.98}, // Bosh flare
		{y: H * 0.46, r: R * 0.84},
		{y: H * 0.62, r: R * 0.68},
		{y: towerTop, r: R * 0.56},
	}, 20, true, true, nil)

	// 3. Flanged collar rings + circumferential rivet studs.
	flanges := []struct {
		y float64
		r float64
	}{
		{H * 0.22, R * 0.93},
		{H * 0.30, R * 0.99},
		{H * 0.46, R * 0.85},
		{H * 0.62, R * 0.69},
		{towerTop, R * 0.57},
	}
	for _, fl := range flanges {
		fh := H * 0.022
		b.metal.addHollowRing(fl.y-fh*0.5, fl.y+fh*0.5, fl.r-R*0.02, fl.r+R*0.075, 20)
		// Rivet studs around each flange ring.
		rivets := 12
		for i := 0; i < rivets; i++ {
			ang := 2 * math.Pi * float64(i) / float64(rivets)
			rx := (fl.r + R*0.045) * math.Cos(ang)
			rz := (fl.r + R*0.045) * math.Sin(ang)
			b.metal.AddCylinder(
				mfrnVec{rx, fl.y + fh*0.45, rz},
				mfrnVec{rx, fl.y + fh*0.95, rz},
				R*0.018, R*0.014, 6, false, true,
			)
		}
	}

	// 4. Tall industrial smokestack with exhaust flange crown and recessed soot bore.
	stackBase := towerTop
	stackTop := H * 0.97
	b.body.AddCylinder(mfrnVec{0, stackBase, 0}, mfrnVec{0, stackTop, 0}, R*0.34, R*0.26, 16, false, false)
	b.metal.addHollowRing(stackTop-H*0.025, H, R*0.20, R*0.33, 16)
	b.metal.addHollowRing(stackBase+(stackTop-stackBase)*0.48, stackBase+(stackTop-stackBase)*0.52, R*0.28, R*0.35, 16)
	b.interior.AddCylinder(mfrnVec{0, stackTop - H*0.10, 0}, mfrnVec{0, H - 0.015, 0}, R*0.195, R*0.195, 14, true, true)

	// 5. Twin side heat-exchanger / hot-blast pipes on ±X.
	pipeR := R * 0.13
	for _, side := range []float64{-1, 1} {
		pts := []mfrnVec{
			{side * R * 0.50, H * 0.64, 0},
			{side * R * 1.05, H * 0.64, 0},
			{side * R * 1.20, H * 0.57, 0},
			{side * R * 1.20, H * 0.28, 0},
			{side * R * 1.05, H * 0.21, 0},
			{side * R * 0.85, H * 0.21, 0},
		}
		radii := []float64{pipeR, pipeR, pipeR, pipeR, pipeR, pipeR}
		b.metal.AddTube(pts, radii, 12, true, true)
		// Pipe flange collars along vertical riser.
		b.metal.AddCylinder(
			mfrnVec{side * R * 1.20, H * 0.41, 0},
			mfrnVec{side * R * 1.20, H * 0.44, 0},
			pipeR*1.32, pipeR*1.32, 12, true, true,
		)
		// Support strut anchoring pipe to foundation.
		b.metal.AddCylinder(
			mfrnVec{side * R * 1.15, baseH * 0.8, 0},
			mfrnVec{side * R * 1.15, H * 0.21, 0},
			pipeR*0.42, pipeR*0.42, 8, true, true,
		)
	}

	// 6. Glowing slag tap port at +Z lower hearth with cast-iron frame and pouring trough.
	portW := R * 0.56
	portH := H * 0.15
	portY := baseH + portH*0.58
	portZ := R * 0.90

	// Heavy cast-iron surround frame.
	b.metal.AddBox(mfrnVec{-portW*0.5 - R*0.06, portY, portZ + R*0.06}, mfrnVec{R * 0.12, portH + R*0.08, R * 0.24}, 0)
	b.metal.AddBox(mfrnVec{portW*0.5 + R*0.06, portY, portZ + R*0.06}, mfrnVec{R * 0.12, portH + R*0.08, R * 0.24}, 0)
	b.metal.AddBox(mfrnVec{0, portY + portH*0.5 + R*0.04, portZ + R*0.06}, mfrnVec{portW + R*0.24, R * 0.10, R * 0.24}, 0)
	// Slag pouring trough extending forward.
	b.metal.AddBox(mfrnVec{0, baseH + H*0.02, portZ + R*0.22}, mfrnVec{portW * 0.92, H * 0.04, R * 0.44}, 0)
	b.metal.AddBox(mfrnVec{-portW * 0.42, baseH + H*0.055, portZ + R*0.22}, mfrnVec{R * 0.06, H * 0.05, R * 0.44}, 0)
	b.metal.AddBox(mfrnVec{portW * 0.42, baseH + H*0.055, portZ + R*0.22}, mfrnVec{R * 0.06, H * 0.05, R * 0.44}, 0)

	// Dark tap chamber & glowing molten slag core + glowing trough pool.
	b.interior.AddBox(mfrnVec{0, portY, portZ - R*0.04}, mfrnVec{portW * 0.94, portH * 0.94, R * 0.22}, 0)
	b.fire.AddBox(mfrnVec{0, portY - portH*0.14, portZ + R*0.02}, mfrnVec{portW * 0.80, portH * 0.56, R * 0.16}, 0)
	b.fire.AddBox(mfrnVec{0, baseH + H*0.045, portZ + R*0.20}, mfrnVec{portW * 0.72, H * 0.028, R * 0.36}, 0)
	for i := 0; i < 4; i++ {
		b.fire.AddRock(
			mfrnVec{rng.RangeF(-portW*0.25, portW*0.25), baseH + H*0.065, portZ + R*rng.RangeF(0.06, 0.28)},
			mfrnVec{R * 0.05, H * 0.018, R * 0.05},
			rng, 3, 5, 0.15,
		)
	}
}

// mfrnBuildCrucible generates a compact foundry cast-iron tilting melting furnace with recessed glowing molten-metal
// crucible pot and side handwheel/trunnion stand.
func mfrnBuildCrucible(b *mfrnBuckets, cfg mfrnResolved, rng *mfrnRNG) {
	H := cfg.height
	R := cfg.radius

	// 1. Heavy foundry cast-iron base plate and twin A-frame trunnion uprights.
	plateH := H * 0.06
	b.metal.AddBox(mfrnVec{0, plateH * 0.5, 0}, mfrnVec{R * 2.35, plateH, R * 1.75}, 0)

	trunnionY := H * 0.62
	standX := R * 0.98
	legThick := R * 0.14
	for _, side := range []float64{-1, 1} {
		sx := side * standX
		// Front and rear angled A-frame legs meeting at trunnion bearing.
		b.metal.AddCylinder(
			mfrnVec{sx, plateH * 0.8, R * 0.58},
			mfrnVec{sx, trunnionY, 0},
			legThick*0.65, legThick*0.55, 8, true, true,
		)
		b.metal.AddCylinder(
			mfrnVec{sx, plateH * 0.8, -R * 0.58},
			mfrnVec{sx, trunnionY, 0},
			legThick*0.65, legThick*0.55, 8, true, true,
		)
		// Trunnion bearing collar.
		b.metal.AddCylinder(
			mfrnVec{sx - legThick*0.6, trunnionY, 0},
			mfrnVec{sx + legThick*0.6, trunnionY, 0},
			legThick*1.05, legThick*1.05, 12, true, true,
		)
		// Horizontal axle shaft into furnace drum.
		b.metal.AddCylinder(
			mfrnVec{side * R * 0.72, trunnionY, 0},
			mfrnVec{sx + side*R*0.18, trunnionY, 0},
			legThick*0.48, legThick*0.48, 10, true, true,
		)
	}

	// 2. Cylindrical cast-iron tilting furnace drum suspended between trunnions.
	drumBottom := H * 0.18
	drumTop := H * 0.94
	drumOuterR := R * 0.76
	drumInnerR := R * 0.56
	// Solid refractory floor inside bottom of drum.
	b.body.AddCylinder(mfrnVec{0, drumBottom, 0}, mfrnVec{0, drumBottom + H*0.12, 0}, drumOuterR, drumOuterR, 20, true, true)
	// Hollow upper furnace drum shell.
	b.body.addHollowRing(drumBottom+H*0.10, drumTop, drumInnerR, drumOuterR, 20)
	// Dark refractory interior wall & burner chamber floor.
	b.interior.AddCylinder(mfrnVec{0, drumBottom + H*0.12, 0}, mfrnVec{0, drumBottom + H*0.16, 0}, drumInnerR*0.98, drumInnerR*0.98, 18, true, true)

	// Banded steel reinforcement hoops around the drum.
	b.metal.addHollowRing(drumBottom+H*0.10, drumBottom+H*0.145, drumOuterR-R*0.01, drumOuterR+R*0.04, 20)
	b.metal.addHollowRing(trunnionY-H*0.025, trunnionY+H*0.025, drumOuterR-R*0.01, drumOuterR+R*0.045, 20)
	b.metal.addHollowRing(drumTop-H*0.045, drumTop+H*0.015, drumInnerR-R*0.01, drumOuterR+R*0.05, 20)

	// Pouring lip spout projecting at +Z top rim.
	b.metal.AddBox(mfrnVec{0, drumTop - H*0.02, drumOuterR + R*0.12}, mfrnVec{R * 0.34, H * 0.06, R * 0.32}, 0)
	b.metal.AddBox(mfrnVec{-R * 0.15, drumTop + H*0.02, drumOuterR + R*0.12}, mfrnVec{R * 0.05, H * 0.06, R * 0.32}, 0)
	b.metal.AddBox(mfrnVec{R * 0.15, drumTop + H*0.02, drumOuterR + R*0.12}, mfrnVec{R * 0.05, H * 0.06, R * 0.32}, 0)

	// Bottom burner intake nozzle on -Z.
	b.metal.AddCylinder(
		mfrnVec{0, drumBottom + H*0.14, -drumOuterR * 0.92},
		mfrnVec{0, drumBottom + H*0.14, -drumOuterR * 1.38},
		R*0.12, R*0.10, 10, true, true,
	)

	// 3. Recessed graphite crucible pot nestled inside drum + glowing molten metal pool.
	potBottom := drumBottom + H*0.16
	potTop := drumTop + H*0.04
	potOuterR := drumInnerR * 0.78
	potInnerR := potOuterR * 0.78
	b.interior.AddCylinder(mfrnVec{0, potBottom, 0}, mfrnVec{0, potBottom + H*0.08, 0}, potOuterR*0.86, potOuterR, 18, true, true)
	b.interior.addHollowRing(potBottom+H*0.08, potTop, potInnerR, potOuterR, 18)

	// Glowing molten metal surface inside the crucible pot + bright slag ripples.
	poolY := potTop - H*0.07
	b.fire.AddCylinder(mfrnVec{0, potBottom + H*0.10, 0}, mfrnVec{0, poolY, 0}, potInnerR*0.98, potInnerR*0.98, 18, true, true)
	for i := 0; i < 6; i++ {
		ang := 2*math.Pi*float64(i)/6.0 + rng.RangeF(-0.2, 0.2)
		rr := potInnerR * rng.RangeF(0.18, 0.62)
		b.fire.AddRock(
			mfrnVec{rr * math.Cos(ang), poolY + H*0.006, rr * math.Sin(ang)},
			mfrnVec{R * rng.RangeF(0.04, 0.07), H * 0.012, R * rng.RangeF(0.04, 0.07)},
			rng, 3, 5, 0.14,
		)
	}

	// 4. Side tilting spoke handwheel on +X.
	wheelX := standX + R*0.24
	wheelR := R * 0.42
	wheelCenter := mfrnVec{wheelX, trunnionY, 0}
	b.metal.AddTorus(wheelCenter, mfrnVec{1, 0, 0}, wheelR, R*0.035, 20, 8)
	b.metal.AddCylinder(mfrnVec{wheelX - R*0.06, trunnionY, 0}, mfrnVec{wheelX + R*0.06, trunnionY, 0}, R*0.09, R*0.09, 10, true, true)
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		p1 := mfrnVec{wheelX, trunnionY + wheelR*math.Cos(ang), wheelR * math.Sin(ang)}
		b.metal.AddCylinder(wheelCenter, p1, R*0.025, R*0.022, 6, true, true)
	}
	// Handwheel crank grip.
	b.metal.AddCylinder(
		mfrnVec{wheelX, trunnionY + wheelR, 0},
		mfrnVec{wheelX + R*0.18, trunnionY + wheelR, 0},
		R*0.028, R*0.028, 8, true, true,
	)
}

// mfrnBuildDwarven generates an ornate angular fantasy dwarven runic forge-smelter with stepped basalt buttresses,
// horned iron chimney vents, and glowing magma grate.
func mfrnBuildDwarven(b *mfrnBuckets, cfg mfrnResolved, rng *mfrnRNG) {
	H := cfg.height
	R := cfg.radius

	// 1. Stepped octagonal basalt plinth.
	p1H := H * 0.07
	p2H := H * 0.13
	b.body.AddCylinder(mfrnVec{0, 0, 0}, mfrnVec{0, p1H, 0}, R*1.16, R*1.12, 8, true, true)
	b.body.AddCylinder(mfrnVec{0, p1H, 0}, mfrnVec{0, p2H, 0}, R*1.04, R*0.98, 8, true, true)

	// 2. Angular octagonal basalt smelter core.
	coreTop := H * 0.74
	b.body.AddLathe([]mfrnLatheRing{
		{y: p2H, r: R * 0.94},
		{y: H * 0.34, r: R * 0.90},
		{y: H * 0.54, r: R * 0.78},
		{y: H * 0.66, r: R * 0.84}, // Heavy dwarven cornice flare
		{y: coreTop, r: R * 0.66},
	}, 8, true, true, func(ri, si int, ang, y, r float64) float64 {
		return rng.RangeF(-R*0.008, R*0.008)
	})

	// 3. Four stepped diagonal basalt buttresses at ±45°, ±135° with iron runic trim plates.
	buttressAngles := []float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	for _, ang := range buttressAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mfrnVec{ca, 0, sa}
		tanDir := mfrnVec{-sa, 0, ca}
		upDir := mfrnVec{0, 1, 0}

		// Lower buttress step.
		b.body.addBoxFrame(
			radDir.Scale(R*0.98).Add(mfrnVec{0, p2H + H*0.14, 0}),
			mfrnVec{R * 0.38, H * 0.28, R * 0.28},
			radDir, upDir, tanDir,
		)
		// Upper buttress step.
		b.body.addBoxFrame(
			radDir.Scale(R*0.86).Add(mfrnVec{0, p2H + H*0.35, 0}),
			mfrnVec{R * 0.28, H * 0.22, R * 0.22},
			radDir, upDir, tanDir,
		)
		// Forged iron angular cap & runic spine plate.
		b.metal.addBoxFrame(
			radDir.Scale(R*1.04).Add(mfrnVec{0, p2H + H*0.28, 0}),
			mfrnVec{R * 0.32, H * 0.04, R * 0.32},
			radDir, upDir, tanDir,
		)
		b.metal.addBoxFrame(
			radDir.Scale(R*0.94).Add(mfrnVec{0, p2H + H*0.47, 0}),
			mfrnVec{R * 0.24, H * 0.04, R * 0.26},
			radDir, upDir, tanDir,
		)
	}

	// 4. Central stepped octagonal basalt flue tower & iron crown collar.
	flueTop := H * 0.96
	b.body.addHollowRing(coreTop-H*0.02, flueTop, R*0.24, R*0.40, 8)
	b.metal.addHollowRing(H*0.64, H*0.68, R*0.82, R*0.89, 8)
	b.metal.addHollowRing(flueTop-H*0.02, H, R*0.22, R*0.45, 8)
	b.interior.AddCylinder(mfrnVec{0, coreTop, 0}, mfrnVec{0, H - 0.015, 0}, R*0.235, R*0.235, 8, true, true)

	// 5. Twin sweeping horned iron chimney vents curving outward and upward on ±X.
	for _, side := range []float64{-1, 1} {
		hornPts := []mfrnVec{
			{side * R * 0.42, coreTop + H*0.02, 0},
			{side * R * 0.78, coreTop + H*0.08, 0},
			{side * R * 1.04, coreTop + H*0.18, 0},
			{side * R * 0.96, H * 0.98, 0},
		}
		hornRadii := []float64{R * 0.14, R * 0.125, R * 0.10, R * 0.06}
		b.metal.AddTube(hornPts, hornRadii, 8, true, true)
		// Decorative iron horn collar band.
		b.metal.AddTorus(
			mfrnVec{side * R * 0.78, coreTop + H*0.08, 0},
			mfrnVec{side * 0.85, 0.52, 0},
			R*0.135, R*0.025, 10, 6,
		)
	}

	// 6. Angular dwarven magma hearth facing +Z with glowing magma core & heavy iron magma grate.
	grateW := R * 0.76
	grateH := H * 0.25
	hearthY := p2H
	hearthZ := R * 0.88

	// Beveled angular basalt surround pillars & heavy runic lintel.
	b.body.AddBox(mfrnVec{-grateW*0.5 - R*0.10, hearthY + grateH*0.5, hearthZ + R*0.06}, mfrnVec{R * 0.20, grateH, R * 0.30}, 0)
	b.body.AddBox(mfrnVec{grateW*0.5 + R*0.10, hearthY + grateH*0.5, hearthZ + R*0.06}, mfrnVec{R * 0.20, grateH, R * 0.30}, 0)
	b.body.AddBox(mfrnVec{0, hearthY + grateH + R*0.09, hearthZ + R*0.08}, mfrnVec{grateW + R*0.44, R * 0.18, R * 0.34}, 0)
	// Iron runic brow plate across lintel.
	b.metal.AddBox(mfrnVec{0, hearthY + grateH + R*0.09, hearthZ + R*0.26}, mfrnVec{grateW + R*0.20, R * 0.10, R * 0.04}, 0)

	// Dark interior magma chamber + glowing magma core.
	b.interior.AddBox(mfrnVec{0, hearthY + grateH*0.5, hearthZ - R*0.10}, mfrnVec{grateW * 0.96, grateH * 0.96, R * 0.32}, 0)
	b.fire.AddBox(mfrnVec{0, hearthY + grateH*0.44, hearthZ - R*0.02}, mfrnVec{grateW * 0.88, grateH * 0.78, R * 0.18}, 0)
	for i := 0; i < 7; i++ {
		b.fire.AddRock(
			mfrnVec{rng.RangeF(-grateW*0.36, grateW*0.36), hearthY + H*rng.RangeF(0.03, 0.08), hearthZ + rng.RangeF(-R*0.04, R*0.10)},
			mfrnVec{R * rng.RangeF(0.055, 0.09), H * rng.RangeF(0.025, 0.04), R * rng.RangeF(0.055, 0.09)},
			rng, 3, 5, 0.20,
		)
	}

	// Heavy vertical iron magma grate bars + cross rails.
	for i := -3; i <= 3; i++ {
		bx := float64(i) * grateW * 0.135
		b.metal.AddBox(mfrnVec{bx, hearthY + grateH*0.5, hearthZ + R*0.14}, mfrnVec{R * 0.038, grateH * 0.96, R * 0.038}, 0)
	}
	b.metal.AddBox(mfrnVec{0, hearthY + grateH*0.26, hearthZ + R*0.14}, mfrnVec{grateW * 0.98, R * 0.042, R * 0.048}, 0)
	b.metal.AddBox(mfrnVec{0, hearthY + grateH*0.74, hearthZ + R*0.14}, mfrnVec{grateW * 0.98, R * 0.042, R * 0.048}, 0)
}

// BuildMeshFurnaceBuilt builds an in-memory scenemodel.Built for the requested procedural furnace station.
func BuildMeshFurnaceBuilt(opts MeshFurnaceOptions) (*scenemodel.Built, MeshFurnaceReport, error) {
	cfg, err := mfrnResolveOptions(opts)
	if err != nil {
		return nil, MeshFurnaceReport{}, err
	}

	rng := mfrnNewRNG(cfg.seed)
	var buckets mfrnBuckets

	switch cfg.style {
	case MeshFurnaceStyleStone:
		mfrnBuildStone(&buckets, cfg, rng)
	case MeshFurnaceStyleKiln:
		mfrnBuildKiln(&buckets, cfg, rng)
	case MeshFurnaceStyleBlast:
		mfrnBuildBlast(&buckets, cfg, rng)
	case MeshFurnaceStyleCrucible:
		mfrnBuildCrucible(&buckets, cfg, rng)
	case MeshFurnaceStyleDwarven:
		mfrnBuildDwarven(&buckets, cfg, rng)
	}

	bMin, bMax := buckets.groundAndBounds()

	interiorCol, _ := mfrnParseHexColor(mfrnInteriorColor, "interior")
	unlitFireCol, _ := mfrnParseHexColor(mfrnUnlitFireColor, "unlit-fire")

	bodyMetallic := float32(0)
	bodyRoughness := mfrnStoneRoughness
	if cfg.style == MeshFurnaceStyleBlast || cfg.style == MeshFurnaceStyleCrucible {
		bodyMetallic = mfrnSteelBodyMetallic
		bodyRoughness = mfrnSteelBodyRoughness
	}

	fireMat := scenemodel.Material{
		Name:      "fire",
		BaseColor: unlitFireCol,
		Metallic:  0,
		Roughness: mfrnFireUnlitRoughness,
	}
	hasEmissive := false
	if cfg.lit {
		fireMat.BaseColor = cfg.fireColor
		fireMat.Roughness = mfrnFireLitRoughness
		fireMat.Emissive = math3d.Vec3{
			X: cfg.fireColor.X * mfrnEmissiveScale,
			Y: cfg.fireColor.Y * mfrnEmissiveScale,
			Z: cfg.fireColor.Z * mfrnEmissiveScale,
		}
		hasEmissive = true
	}

	type mfrnSlot struct {
		mesh *mfrnMesh
		mat  scenemodel.Material
	}
	slots := []mfrnSlot{
		{
			mesh: &buckets.body,
			mat: scenemodel.Material{
				Name:      "body",
				BaseColor: cfg.bodyColor,
				Metallic:  bodyMetallic,
				Roughness: bodyRoughness,
			},
		},
		{
			mesh: &buckets.metal,
			mat: scenemodel.Material{
				Name:      "metal",
				BaseColor: cfg.metalColor,
				Metallic:  mfrnMetalMetallic,
				Roughness: mfrnMetalRoughness,
			},
		},
		{
			mesh: &buckets.interior,
			mat: scenemodel.Material{
				Name:      "interior",
				BaseColor: interiorCol,
				Metallic:  0,
				Roughness: mfrnInteriorRoughness,
			},
		},
		{
			mesh: &buckets.fire,
			mat:  fireMat,
		},
	}

	var (
		parts     []scenemodel.Part
		matNames  []string
		totalVert int
		totalTris int
	)
	for _, sl := range slots {
		if sl.mesh.Empty() {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.pos,
				Normals:   sl.mesh.nrm,
				UVs:       sl.mesh.uv,
				Indices:   sl.mesh.idx,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		totalVert += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.idx) / 3
	}

	root := scene3d.NewNode("root")
	nodeName := "furnace_" + cfg.style
	node := scene3d.NewNode(nodeName)
	root.AddChild(node)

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

	rep := MeshFurnaceReport{
		Style:       cfg.style,
		Height:      cfg.height,
		Radius:      cfg.radius,
		Lit:         cfg.lit,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVert,
		Triangles:   totalTris,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// BuildMeshFurnaceGLB generates a procedural furnace crafting station and writes it atomically to outPath as a GLB file.
func BuildMeshFurnaceGLB(outPath string, opts MeshFurnaceOptions) (MeshFurnaceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFurnaceReport{}, errors.New("gen mesh furnace: output path is required")
	}
	built, rep, err := BuildMeshFurnaceBuilt(opts)
	if err != nil {
		return MeshFurnaceReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFurnaceReport{}, fmt.Errorf("gen mesh furnace: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFurnaceReport{}, fmt.Errorf("gen mesh furnace: mkdir: %w", err)
	}
	if err := mfrnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFurnaceReport{}, fmt.Errorf("gen mesh furnace: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mfrnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mfrn-*.tmp")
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
