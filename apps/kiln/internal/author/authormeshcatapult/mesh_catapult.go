package authormeshcatapult

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mctpDefaultStyle      = "mangonel"
	mctpDefaultLength     = 3.4
	mctpDefaultHeight     = 2.4
	mctpDefaultArmAngle   = 25.0
	mctpDefaultLoaded     = true
	mctpDefaultWoodColor  = "#6b472a"
	mctpDefaultMetalColor = "#3f4348"
	mctpDefaultStoneColor = "#85827c"
	mctpDefaultRopeColor  = "#9c825a"
	mctpDefaultSeed       = int64(42)

	mctpMinDim   = 0.5
	mctpMaxDim   = 50.0
	mctpMinAngle = 0.0
	mctpMaxAngle = 90.0

	mctpWoodRoughness  = 0.82
	mctpMetalMetallic  = 0.85
	mctpMetalRoughness = 0.38
	mctpRopeRoughness  = 0.92
	mctpStoneRoughness = 0.90
)

// MeshCatapultOptions configures BuildMeshCatapult and WriteMeshCatapultGLB.
type MeshCatapultOptions struct {
	// Style selects the siege engine variant: mangonel, trebuchet, onager, ram, or warwagon (default "mangonel").
	Style string
	// Length is the overall chassis length in metres (range [0.5, 50], default 3.4).
	Length float64
	// Height is the overall frame height in metres (range [0.5, 50], default 2.4).
	Height float64
	// ArmAngle is the throwing arm or battering ram pose angle in degrees (range [0, 90], default 25).
	ArmAngle float64
	// Loaded places a faceted stone boulder projectile in the throwing cup/sling or ballast stones on the ram (default true).
	Loaded bool
	// WoodColor is the sRGB #RRGGBB base timber colour (default "#6b472a").
	WoodColor string
	// MetalColor is the sRGB #RRGGBB forged iron colour (default "#3f4348").
	MetalColor string
	// StoneColor is the sRGB #RRGGBB boulder/counterweight stone colour (default "#85827c").
	StoneColor string
	// Seed controls deterministic boulder faceting and subtle timber variation (default 42).
	Seed int64
}

// DefaultMeshCatapultOptions returns the default procedural siege engine generator options.
func DefaultMeshCatapultOptions() MeshCatapultOptions {
	return MeshCatapultOptions{
		Style:      mctpDefaultStyle,
		Length:     mctpDefaultLength,
		Height:     mctpDefaultHeight,
		ArmAngle:   mctpDefaultArmAngle,
		Loaded:     mctpDefaultLoaded,
		WoodColor:  mctpDefaultWoodColor,
		MetalColor: mctpDefaultMetalColor,
		StoneColor: mctpDefaultStoneColor,
		Seed:       mctpDefaultSeed,
	}
}

// MeshCatapultReport summarizes a BuildMeshCatapult or WriteMeshCatapultGLB run.
type MeshCatapultReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Height    float64    `json:"height"`
	ArmAngle  float64    `json:"armAngle"`
	Loaded    bool       `json:"loaded"`
	Seed      int64      `json:"seed"`
	Parts     int        `json:"parts"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mctpNormalizedOpts struct {
	style    string
	length   float64
	height   float64
	armAngle float64
	loaded   bool
	woodLin  [3]float32
	metalLin [3]float32
	stoneLin [3]float32
	ropeLin  [3]float32
	seed     int64
}

func mctpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mctpParseColor(flagName, s, fallback string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", flagName, s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", flagName, s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mctpNormalizeOptions(opts MeshCatapultOptions) (mctpNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mctpDefaultStyle
	}
	switch style {
	case "mangonel", "trebuchet", "onager", "ram", "warwagon":
	default:
		return mctpNormalizedOpts{}, fmt.Errorf("gen mesh catapult: unsupported style %q (want mangonel, trebuchet, onager, ram, or warwagon)", opts.Style)
	}
	if !mctpIsFinite(opts.Length) || opts.Length < mctpMinDim || opts.Length > mctpMaxDim {
		return mctpNormalizedOpts{}, fmt.Errorf("gen mesh catapult: length must be in [%g, %g], got %v", mctpMinDim, mctpMaxDim, opts.Length)
	}
	if !mctpIsFinite(opts.Height) || opts.Height < mctpMinDim || opts.Height > mctpMaxDim {
		return mctpNormalizedOpts{}, fmt.Errorf("gen mesh catapult: height must be in [%g, %g], got %v", mctpMinDim, mctpMaxDim, opts.Height)
	}
	if !mctpIsFinite(opts.ArmAngle) || opts.ArmAngle < mctpMinAngle || opts.ArmAngle > mctpMaxAngle {
		return mctpNormalizedOpts{}, fmt.Errorf("gen mesh catapult: arm-angle must be in [%g, %g], got %v", mctpMinAngle, mctpMaxAngle, opts.ArmAngle)
	}
	woodLin, err := mctpParseColor("wood-color", opts.WoodColor, mctpDefaultWoodColor)
	if err != nil {
		return mctpNormalizedOpts{}, err
	}
	metalLin, err := mctpParseColor("metal-color", opts.MetalColor, mctpDefaultMetalColor)
	if err != nil {
		return mctpNormalizedOpts{}, err
	}
	stoneLin, err := mctpParseColor("stone-color", opts.StoneColor, mctpDefaultStoneColor)
	if err != nil {
		return mctpNormalizedOpts{}, err
	}
	ropeLin, _ := mctpParseColor("rope-color", mctpDefaultRopeColor, mctpDefaultRopeColor)
	return mctpNormalizedOpts{
		style:    style,
		length:   opts.Length,
		height:   opts.Height,
		armAngle: opts.ArmAngle,
		loaded:   opts.Loaded,
		woodLin:  woodLin,
		metalLin: metalLin,
		stoneLin: stoneLin,
		ropeLin:  ropeLin,
		seed:     opts.Seed,
	}, nil
}

// mctpVec is an internal float64 3D vector for clean procedural geometry math.
type mctpVec struct {
	x, y, z float64
}

func mctpV(x, y, z float64) mctpVec { return mctpVec{x, y, z} }

func (a mctpVec) Add(b mctpVec) mctpVec { return mctpVec{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mctpVec) Sub(b mctpVec) mctpVec { return mctpVec{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mctpVec) Scale(s float64) mctpVec { return mctpVec{a.x * s, a.y * s, a.z * s} }

func (a mctpVec) Dot(b mctpVec) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mctpVec) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mctpVec) ToVec3() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

func (a mctpVec) Cross(b mctpVec) mctpVec {
	return mctpVec{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mctpVec) Norm() mctpVec {
	l := a.Len()
	if l < 1e-12 {
		return mctpVec{0, 1, 0}
	}
	return a.Scale(1.0 / l)
}

func mctpRotX(v mctpVec, rad float64) mctpVec {
	c, s := math.Cos(rad), math.Sin(rad)
	return mctpVec{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mctpRotY(v mctpVec, rad float64) mctpVec {
	c, s := math.Cos(rad), math.Sin(rad)
	return mctpVec{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mctpRotZ(v mctpVec, rad float64) mctpVec {
	c, s := math.Cos(rad), math.Sin(rad)
	return mctpVec{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mctpMesh accumulates indexed triangles for one material bucket.
type mctpMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mctpMesh) AddQuad(a, b, c, d mctpVec, uScale, vScale float64) {
	n := b.Sub(a).Cross(c.Sub(a)).Norm()
	base := uint32(len(m.positions))
	nf := n.ToVec3()
	m.positions = append(m.positions, a.ToVec3(), b.ToVec3(), c.ToVec3(), d.ToVec3())
	m.normals = append(m.normals, nf, nf, nf, nf)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mctpMesh) AddTri(a, b, c mctpVec, uvA, uvB, uvC math3d.Vec2) {
	n := b.Sub(a).Cross(c.Sub(a)).Norm()
	base := uint32(len(m.positions))
	nf := n.ToVec3()
	m.positions = append(m.positions, a.ToVec3(), b.ToVec3(), c.ToVec3())
	m.normals = append(m.normals, nf, nf, nf)
	m.uvs = append(m.uvs, uvA, uvB, uvC)
	m.indices = append(m.indices, base, base+1, base+2)
}

// addBox appends an oriented box with exact outward face normals and metric-scaled UVs.
func (m *mctpMesh) AddBox(center mctpVec, sx, sy, sz, rotX, rotY, rotZ float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xform := func(x, y, z float64) mctpVec {
		v := mctpV(x, y, z)
		if rotX != 0 {
			v = mctpRotX(v, rotX)
		}
		if rotY != 0 {
			v = mctpRotY(v, rotY)
		}
		if rotZ != 0 {
			v = mctpRotZ(v, rotZ)
		}
		return v.Add(center)
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(+hx, -hy, -hz)
	p110 := xform(+hx, +hy, -hz)
	p010 := xform(-hx, +hy, -hz)
	p001 := xform(-hx, -hy, +hz)
	p101 := xform(+hx, -hy, +hz)
	p111 := xform(+hx, +hy, +hz)
	p011 := xform(-hx, +hy, +hz)

	m.AddQuad(p101, p100, p110, p111, sz, sy) // +X
	m.AddQuad(p000, p001, p011, p010, sz, sy) // -X
	m.AddQuad(p011, p111, p110, p010, sx, sz) // +Y
	m.AddQuad(p000, p100, p101, p001, sx, sz) // -Y
	m.AddQuad(p001, p101, p111, p011, sx, sy) // +Z
	m.AddQuad(p100, p000, p010, p110, sx, sy) // -Z
}

// addBeam appends a rectangular timber or iron beam spanning p0 to p1.
func (m *mctpMesh) AddBeam(p0, p1 mctpVec, width, thickness float64) {
	delta := p1.Sub(p0)
	length := delta.Len()
	if length < 1e-6 || width <= 1e-6 || thickness <= 1e-6 {
		return
	}
	dir := delta.Scale(1.0 / length)
	ref := mctpV(0, 1, 0)
	if math.Abs(dir.y) > 0.95 {
		ref = mctpV(1, 0, 0)
	}
	u := ref.Cross(dir).Norm()
	v := dir.Cross(u).Norm()

	hw := width * 0.5
	ht := thickness * 0.5

	corner := func(base mctpVec, su, sv float64) mctpVec {
		return base.Add(u.Scale(su * hw)).Add(v.Scale(sv * ht))
	}
	a0 := corner(p0, -1, -1)
	b0 := corner(p0, +1, -1)
	c0 := corner(p0, +1, +1)
	d0 := corner(p0, -1, +1)
	a1 := corner(p1, -1, -1)
	b1 := corner(p1, +1, -1)
	c1 := corner(p1, +1, +1)
	d1 := corner(p1, -1, +1)

	// Side faces (u x v = dir, so check outward winding)
	m.AddQuad(a0, a1, b1, b0, length, width)     // -v face
	m.AddQuad(b0, c0, c1, b1, thickness, length) // +u face
	m.AddQuad(c0, c1, d1, d0, length, width)     // +v face
	m.AddQuad(d0, a0, a1, d1, thickness, length) // -u face
	// End caps
	m.AddQuad(a0, b0, c0, d0, width, thickness) // -dir cap
	m.AddQuad(b1, a1, d1, c1, width, thickness) // +dir cap
}

// addCylinder appends a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (m *mctpMesh) AddCylinder(p0, p1 mctpVec, r0, r1 float64, segs int, capped bool) {
	delta := p1.Sub(p0)
	length := delta.Len()
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := delta.Scale(1.0 / length)
	ref := mctpV(0, 1, 0)
	if math.Abs(dir.y) > 0.95 {
		ref = mctpV(1, 0, 0)
	}
	u := ref.Cross(dir).Norm()
	v := dir.Cross(u).Norm()

	// Side surface
	sideBase := uint32(len(m.positions))
	slope := r0 - r1
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		theta := t * 2.0 * math.Pi
		radial := u.Scale(math.Cos(theta)).Add(v.Scale(math.Sin(theta)))
		n := radial.Scale(length).Add(dir.Scale(slope)).Norm().ToVec3()

		v0 := p0.Add(radial.Scale(r0)).ToVec3()
		v1 := p1.Add(radial.Scale(r1)).ToVec3()
		m.positions = append(m.positions, v0, v1)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(t), Y: 0},
			math3d.Vec2{X: float32(t), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := sideBase + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Outward CCW: (b_i, b_{i+1}, t_{i+1}) and (b_i, t_{i+1}, t_i)
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if !capped {
		return
	}

	// Bottom cap at p0 (normal = -dir)
	if r0 > 1e-6 {
		nBot := dir.Scale(-1).ToVec3()
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p0.ToVec3())
		m.normals = append(m.normals, nBot)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(theta), math.Sin(theta)
			pt := p0.Add(u.Scale(c * r0)).Add(v.Scale(s * r0)).ToVec3()
			m.positions = append(m.positions, pt)
			m.normals = append(m.normals, nBot)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	// Top cap at p1 (normal = +dir)
	if r1 > 1e-6 {
		nTop := dir.ToVec3()
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p1.ToVec3())
		m.normals = append(m.normals, nTop)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(theta), math.Sin(theta)
			pt := p1.Add(u.Scale(c * r1)).Add(v.Scale(s * r1)).ToVec3()
			m.positions = append(m.positions, pt)
			m.normals = append(m.normals, nTop)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

// addBoulder appends a deterministic faceted stone boulder using a 1x-subdivided icosahedron.
func (m *mctpMesh) addBoulder(center mctpVec, radius float64, rng *rand.Rand) {
	if radius <= 1e-6 {
		return
	}
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	baseVerts := []mctpVec{
		mctpV(-1, phi, 0).Norm(), mctpV(1, phi, 0).Norm(),
		mctpV(-1, -phi, 0).Norm(), mctpV(1, -phi, 0).Norm(),
		mctpV(0, -1, phi).Norm(), mctpV(0, 1, phi).Norm(),
		mctpV(0, -1, -phi).Norm(), mctpV(0, 1, -phi).Norm(),
		mctpV(phi, 0, -1).Norm(), mctpV(phi, 0, 1).Norm(),
		mctpV(-phi, 0, -1).Norm(), mctpV(-phi, 0, 1).Norm(),
	}
	baseFaces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	// Subdivide once into 80 triangles for crisp faceted boulder silhouette.
	verts := append([]mctpVec(nil), baseVerts...)
	midCache := make(map[[2]int]int, 60)
	midpoint := func(i, j int) int {
		if i > j {
			i, j = j, i
		}
		key := [2]int{i, j}
		if idx, ok := midCache[key]; ok {
			return idx
		}
		mv := verts[i].Add(verts[j]).Norm()
		idx := len(verts)
		verts = append(verts, mv)
		midCache[key] = idx
		return idx
	}
	faces := make([][3]int, 0, len(baseFaces)*4)
	for _, f := range baseFaces {
		a := midpoint(f[0], f[1])
		b := midpoint(f[1], f[2])
		c := midpoint(f[2], f[0])
		faces = append(faces,
			[3]int{f[0], a, c},
			[3]int{f[1], b, a},
			[3]int{f[2], c, b},
			[3]int{a, b, c},
		)
	}

	// Seeded organic stone displacement per vertex.
	p1 := rng.Float64() * 6.2831853
	p2 := rng.Float64() * 6.2831853
	p3 := rng.Float64() * 6.2831853
	displaced := make([]mctpVec, len(verts))
	for i, d := range verts {
		n1 := math.Sin(d.x*3.1+p1) * math.Cos(d.y*2.7+p2)
		n2 := math.Sin(d.z*3.5+p3) * math.Cos(d.x*2.3-p2)
		jitter := (rng.Float64() - 0.5) * 0.14
		r := radius * (1.0 + 0.12*n1 + 0.08*n2 + jitter)
		displaced[i] = center.Add(d.Scale(r))
	}

	uvOf := func(v mctpVec) math3d.Vec2 {
		d := v.Sub(center).Norm()
		u := 0.5 + math.Atan2(d.z, d.x)/(2.0*math.Pi)
		vv := 0.5 - math.Asin(math.Max(-1, math.Min(1, d.y)))/math.Pi
		return math3d.Vec2{X: float32(u), Y: float32(vv)}
	}

	for _, f := range faces {
		a, b, c := displaced[f[0]], displaced[f[1]], displaced[f[2]]
		centroid := a.Add(b).Add(c).Scale(1.0 / 3.0).Sub(center)
		if b.Sub(a).Cross(c.Sub(a)).Dot(centroid) < 0 {
			b, c = c, b
		}
		m.AddTri(a, b, c, uvOf(a), uvOf(b), uvOf(c))
	}
}

type mctpScene struct {
	wood  mctpMesh
	metal mctpMesh
	rope  mctpMesh
	stone mctpMesh
	rng   *rand.Rand
}

func (s *mctpScene) Jitter(scale float64) float64 {
	return (s.rng.Float64() - 0.5) * 2.0 * scale
}

// addWheel builds a solid medieval timber wheel with forged iron tire rim, spokes, and hub cap.
func (s *mctpScene) AddWheel(center mctpVec, radius, width float64, sideSign float64) {
	halfW := width * 0.5
	pIn := mctpV(center.x-sideSign*halfW, center.y, center.z)
	pOut := mctpV(center.x+sideSign*halfW, center.y, center.z)

	// Timber wheel body
	s.wood.AddCylinder(pIn, pOut, radius*0.93, radius*0.93, 18, true)

	// Forged iron rim band (slightly wider radius, narrow band)
	rimIn := mctpV(center.x-sideSign*halfW*0.92, center.y, center.z)
	rimOut := mctpV(center.x+sideSign*halfW*0.92, center.y, center.z)
	s.metal.AddCylinder(rimIn, rimOut, radius, radius, 18, false)

	// Raised wooden reinforcing crossbars on outer face
	barX := center.x + sideSign*(halfW+width*0.12)
	s.wood.AddBox(mctpV(barX, center.y, center.z), width*0.22, radius*1.65, width*0.42, 0, 0, 0)
	s.wood.AddBox(mctpV(barX, center.y, center.z), width*0.22, width*0.42, radius*1.65, 0, 0, 0)

	// Iron hub collar and axle pin
	hubIn := mctpV(center.x-sideSign*halfW*1.1, center.y, center.z)
	hubOut := mctpV(center.x+sideSign*(halfW+width*0.48), center.y, center.z)
	s.metal.AddCylinder(hubIn, hubOut, radius*0.24, radius*0.20, 12, true)
}

// addAxleAndWheels adds a pair of left/right wheels connected by an iron-shod timber axle.
func (s *mctpScene) addAxleAndWheels(zPos, halfTrack, wheelR, wheelW float64) {
	axleY := wheelR
	s.metal.AddCylinder(mctpV(-halfTrack-wheelW*0.5, axleY, zPos), mctpV(halfTrack+wheelW*0.5, axleY, zPos), wheelR*0.13, wheelR*0.13, 12, true)
	s.AddWheel(mctpV(-halfTrack, axleY, zPos), wheelR, wheelW, -1)
	s.AddWheel(mctpV(+halfTrack, axleY, zPos), wheelR, wheelW, +1)
}

// addIronBracket adds a decorative/structural forged iron strap around a timber joint.
func (s *mctpScene) addIronBracket(center mctpVec, sx, sy, sz float64) {
	s.metal.AddBox(center, sx, sy, sz, 0, 0, 0)
}

// addThrowingCup appends a 5-sided hollowed wooden spoon/cup with iron reinforcement bands at the arm tip.
func (s *mctpScene) addThrowingCup(tip, armDir, armUp mctpVec, cupSize float64) mctpVec {
	// Construct cup aligned with armDir (along arm) and armUp (perpendicular to arm pointing upward).
	side := armDir.Cross(armUp).Norm()
	up := side.Cross(armDir).Norm()

	wallT := cupSize * 0.14
	halfC := cupSize * 0.5
	depth := cupSize * 0.42

	// Cup floor center sits slightly above arm tip
	floorCenter := tip.Add(up.Scale(wallT * 0.6))
	// Build local oriented quad helper
	addLocalBox := func(dst *mctpMesh, localOff mctpVec, lSide, lUp, lDir float64) {
		c := floorCenter.Add(side.Scale(localOff.x)).Add(up.Scale(localOff.y)).Add(armDir.Scale(localOff.z))
		// Build via 8 corners in (side, up, armDir) basis
		hs, hu, hd := lSide*0.5, lUp*0.5, lDir*0.5
		pt := func(xs, xu, xd float64) mctpVec {
			return c.Add(side.Scale(xs * hs)).Add(up.Scale(xu * hu)).Add(armDir.Scale(xd * hd))
		}
		p000 := pt(-1, -1, -1)
		p100 := pt(+1, -1, -1)
		p110 := pt(+1, +1, -1)
		p010 := pt(-1, +1, -1)
		p001 := pt(-1, -1, +1)
		p101 := pt(+1, -1, +1)
		p111 := pt(+1, +1, +1)
		p011 := pt(-1, +1, +1)
		// side x up = -armDir, so check right-handedness: armDir x up = side => side x up = -armDir
		// Wait: side = armDir x up, up = side x armDir => (armDir, up, side) is right-handed?
		// Let's check: armDir x up = side. Then (side, armDir, up) has side x armDir = up (right-handed!).
		// Using (armDir, up, side): armDir x up = side. So x=armDir, y=up, z=side is right-handed!
		// Instead of guessing, use addQuad with centroid check so winding is always outward.
		faces := [][4]mctpVec{
			{p101, p100, p110, p111},
			{p000, p001, p011, p010},
			{p011, p111, p110, p010},
			{p000, p100, p101, p001},
			{p001, p101, p111, p011},
			{p100, p000, p010, p110},
		}
		for _, f := range faces {
			fc := f[0].Add(f[1]).Add(f[2]).Add(f[3]).Scale(0.25).Sub(c)
			n := f[1].Sub(f[0]).Cross(f[2].Sub(f[0]))
			if n.Dot(fc) >= 0 {
				dst.AddQuad(f[0], f[1], f[2], f[3], lSide, lUp)
			} else {
				dst.AddQuad(f[0], f[3], f[2], f[1], lSide, lUp)
			}
		}
	}

	// Bottom floor
	addLocalBox(&s.wood, mctpV(0, 0, 0), cupSize, wallT, cupSize)
	// Four raised walls
	addLocalBox(&s.wood, mctpV(-halfC+wallT*0.5, depth*0.5, 0), wallT, depth, cupSize)
	addLocalBox(&s.wood, mctpV(+halfC-wallT*0.5, depth*0.5, 0), wallT, depth, cupSize)
	addLocalBox(&s.wood, mctpV(0, depth*0.5, -halfC+wallT*0.5), cupSize, depth, wallT)
	addLocalBox(&s.wood, mctpV(0, depth*0.5, +halfC-wallT*0.5), cupSize, depth, wallT)

	// Iron strap rim around cup exterior
	addLocalBox(&s.metal, mctpV(0, depth*0.72, -halfC-wallT*0.15), cupSize+wallT*0.4, wallT*0.7, wallT*0.35)
	addLocalBox(&s.metal, mctpV(0, depth*0.72, +halfC+wallT*0.15), cupSize+wallT*0.4, wallT*0.7, wallT*0.35)
	addLocalBox(&s.metal, mctpV(-halfC-wallT*0.15, depth*0.72, 0), wallT*0.35, wallT*0.7, cupSize+wallT*0.4)
	addLocalBox(&s.metal, mctpV(+halfC+wallT*0.15, depth*0.72, 0), wallT*0.35, wallT*0.7, cupSize+wallT*0.4)

	// Return center where a boulder sits inside the cup
	return floorCenter.Add(up.Scale(depth*0.55 + cupSize*0.22))
}

// buildMangonel builds a classic wheeled medieval torsion catapult.
func (s *mctpScene) buildMangonel(cfg mctpNormalizedOpts) {
	L := cfg.length
	H := cfg.height
	W := L * 0.44
	halfL := L * 0.5
	halfW := W * 0.5
	beamT := math.Max(0.10, math.Min(L, H)*0.075)
	wheelR := math.Min(H*0.22, L*0.15)
	wheelW := beamT * 0.85
	baseY := wheelR * 1.15

	// 4 wheels & axles
	s.addAxleAndWheels(halfL*0.62, halfW+wheelW*0.65, wheelR, wheelW)
	s.addAxleAndWheels(-halfL*0.62, halfW+wheelW*0.65, wheelR, wheelW)

	// Twin longitudinal chassis rails
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.5)
		s.wood.AddBox(mctpV(x, baseY, s.Jitter(0.004)), beamT, beamT*1.25, L, 0, 0, 0)
		// Corner iron straps
		s.addIronBracket(mctpV(x, baseY, halfL-beamT*0.6), beamT*1.12, beamT*1.38, beamT*0.55)
		s.addIronBracket(mctpV(x, baseY, -halfL+beamT*0.6), beamT*1.12, beamT*1.38, beamT*0.55)
	}

	// Front, mid, and rear crossbeams
	for _, zf := range []float64{-0.46, -0.05, 0.36} {
		z := zf * L
		s.wood.AddBox(mctpV(0, baseY, z), W-beamT*0.4, beamT*1.05, beamT*1.1, 0, 0, 0)
	}

	// Upright A-frame stop stanchions
	stopZ := halfL * 0.36
	topY := baseY + H*0.66
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.5)
		// Main vertical post
		s.wood.AddBeam(mctpV(x, baseY, stopZ), mctpV(x, topY, stopZ), beamT, beamT)
		// Front & rear diagonal braces
		s.wood.AddBeam(mctpV(x, baseY+beamT*0.3, halfL*0.86), mctpV(x, topY-beamT*0.5, stopZ), beamT*0.82, beamT*0.82)
		s.wood.AddBeam(mctpV(x, baseY+beamT*0.3, -halfL*0.32), mctpV(x, topY-beamT*0.5, stopZ), beamT*0.82, beamT*0.82)
		// Top iron cap
		s.addIronBracket(mctpV(x, topY, stopZ), beamT*1.15, beamT*0.5, beamT*1.15)
	}

	// Top stop crossbar + padded rope/leather cushion
	s.wood.AddBox(mctpV(0, topY-beamT*0.35, stopZ), W+beamT*0.4, beamT*1.1, beamT*1.1, 0, 0, 0)
	s.rope.AddCylinder(mctpV(-halfW*0.65, topY-beamT*0.35, stopZ-beamT*0.55), mctpV(halfW*0.65, topY-beamT*0.35, stopZ-beamT*0.55), beamT*0.55, beamT*0.55, 12, true)

	// Torsion skein (heavy twisted rope bundle across front-mid chassis)
	pivotZ := halfL * 0.28
	pivotY := baseY + beamT*0.95
	s.rope.AddCylinder(mctpV(-halfW+beamT*0.2, pivotY, pivotZ), mctpV(halfW-beamT*0.2, pivotY, pivotZ), beamT*0.78, beamT*0.78, 14, true)
	// Iron torsion ratchet washers on outside of rails
	for _, sx := range []float64{-1, 1} {
		s.metal.AddCylinder(
			mctpV(sx*(halfW-beamT*0.1), pivotY, pivotZ),
			mctpV(sx*(halfW+beamT*0.35), pivotY, pivotZ),
			beamT*0.92, beamT*0.92, 12, true,
		)
	}

	// Pivoting throwing arm (0 deg = cocked low toward rear -Z, 90 deg = raised upright near stop bar)
	armLen := L * 0.68
	angleRad := (15.0 + cfg.armAngle*0.72) * math.Pi / 180.0
	armDir := mctpV(0, math.Sin(angleRad), -math.Cos(angleRad)).Norm()
	armUp := mctpV(0, math.Cos(angleRad), math.Sin(angleRad)).Norm()
	pivot := mctpV(0, pivotY, pivotZ)
	armTip := pivot.Add(armDir.Scale(armLen))

	s.wood.AddBeam(pivot.Sub(armDir.Scale(beamT*0.8)), armTip, beamT*0.85, beamT*0.85)
	// Iron bands along arm
	for _, f := range []float64{0.25, 0.55, 0.82} {
		p := pivot.Add(armDir.Scale(armLen * f))
		s.metal.AddCylinder(p.Sub(armDir.Scale(beamT*0.18)), p.Add(armDir.Scale(beamT*0.18)), beamT*0.56, beamT*0.56, 10, true)
	}

	// Throwing spoon cup + optional boulder
	cupSize := math.Min(W*0.36, L*0.17)
	boulderPos := s.addThrowingCup(armTip, armDir, armUp, cupSize)
	if cfg.loaded {
		s.stone.addBoulder(boulderPos, cupSize*0.38, s.rng)
	}

	// Rear crank winch + pullback rope
	winchZ := -halfL * 0.80
	winchY := baseY + beamT*1.05
	s.wood.AddCylinder(mctpV(-halfW+beamT*0.2, winchY, winchZ), mctpV(halfW-beamT*0.2, winchY, winchZ), beamT*0.62, beamT*0.62, 12, true)
	// Iron crank shafts & handles
	for _, sx := range []float64{-1, 1} {
		s.metal.AddCylinder(mctpV(sx*(halfW-beamT*0.2), winchY, winchZ), mctpV(sx*(halfW+beamT*0.65), winchY, winchZ), beamT*0.22, beamT*0.22, 10, true)
		s.metal.AddBeam(mctpV(sx*(halfW+beamT*0.60), winchY, winchZ), mctpV(sx*(halfW+beamT*0.60), winchY+beamT*1.5, winchZ), beamT*0.24, beamT*0.24)
		s.wood.AddCylinder(mctpV(sx*(halfW+beamT*0.60), winchY+beamT*1.5, winchZ), mctpV(sx*(halfW+beamT*1.35), winchY+beamT*1.5, winchZ), beamT*0.20, beamT*0.20, 8, true)
	}
	// Pullback rope from winch to arm hook
	hookPos := pivot.Add(armDir.Scale(armLen * 0.78))
	s.rope.AddCylinder(mctpV(0, winchY+beamT*0.45, winchZ), hookPos, beamT*0.14, beamT*0.14, 8, true)
}

// buildTrebuchet builds a tall A-frame counterweight siege trebuchet.
func (s *mctpScene) buildTrebuchet(cfg mctpNormalizedOpts) {
	L := cfg.length
	H := cfg.height
	W := L * 0.48
	halfL := L * 0.5
	halfW := W * 0.5
	beamT := math.Max(0.10, math.Min(L, H)*0.068)
	baseY := beamT * 0.6

	// Heavy timber base skids & crossbeams
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.5)
		s.wood.AddBox(mctpV(x, baseY, s.Jitter(0.004)), beamT*1.15, beamT*1.2, L, 0, 0, 0)
		s.addIronBracket(mctpV(x, baseY, halfL-beamT*0.6), beamT*1.28, beamT*1.32, beamT*0.6)
		s.addIronBracket(mctpV(x, baseY, -halfL+beamT*0.6), beamT*1.28, beamT*1.32, beamT*0.6)
	}
	for _, zf := range []float64{-0.46, 0.0, 0.46} {
		s.wood.AddBox(mctpV(0, baseY, zf*L), W, beamT*1.05, beamT*1.15, 0, 0, 0)
	}

	// Firing trough along centerline
	troughW := W * 0.28
	s.wood.AddBox(mctpV(0, baseY+beamT*0.55, -L*0.05), troughW, beamT*0.35, L*0.82, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		s.wood.AddBox(mctpV(sx*(troughW*0.5), baseY+beamT*0.95, -L*0.05), beamT*0.32, beamT*0.75, L*0.82, 0, 0, 0)
	}

	// Tall twin A-frame trestles supporting the main pivot axle
	axleZ := halfL * 0.16
	axleY := H * 0.72
	topHalfW := halfW * 0.56
	for _, sx := range []float64{-1, 1} {
		baseX := sx * (halfW - beamT*0.5)
		topX := sx * topHalfW
		// Front & rear A-frame legs
		s.wood.AddBeam(mctpV(baseX, baseY, halfL*0.84), mctpV(topX, axleY, axleZ), beamT, beamT)
		s.wood.AddBeam(mctpV(baseX, baseY, -halfL*0.68), mctpV(topX, axleY, axleZ), beamT, beamT)
		// Lateral outrigger brace
		s.wood.AddBeam(mctpV(baseX, baseY, axleZ), mctpV(topX, axleY, axleZ), beamT*0.9, beamT*0.9)
		// Horizontal mid-tie bar on each A-frame
		midY := baseY + (axleY-baseY)*0.45
		midX := baseX + (topX-baseX)*0.45
		s.wood.AddBeam(mctpV(midX, midY, halfL*0.52), mctpV(midX, midY, -halfL*0.30), beamT*0.75, beamT*0.75)
		// Iron axle bearing housing at apex
		s.addIronBracket(mctpV(topX, axleY, axleZ), beamT*1.35, beamT*1.35, beamT*1.35)
	}

	// Main forged-iron pivot axle
	s.metal.AddCylinder(mctpV(-topHalfW-beamT*0.7, axleY, axleZ), mctpV(topHalfW+beamT*0.7, axleY, axleZ), beamT*0.42, beamT*0.42, 14, true)

	// Long asymmetric throwing beam: short end toward +Z (counterweight), long end toward -Z (sling)
	// ArmAngle 0 = cocked (long end down near trough, counterweight high); 90 = fired (long end high, counterweight low).
	pivot := mctpV(0, axleY, axleZ)
	shortLen := H * 0.28
	longLen := L * 0.72
	// Beam tilt angle: at armAngle=0 -> -32 deg (long end down); at armAngle=90 -> +58 deg (long end up)
	tiltRad := (-32.0 + cfg.armAngle) * math.Pi / 180.0
	longDir := mctpV(0, math.Sin(tiltRad), -math.Cos(tiltRad)).Norm()
	shortTip := pivot.Sub(longDir.Scale(shortLen))
	longTip := pivot.Add(longDir.Scale(longLen))

	s.wood.AddBeam(shortTip, longTip, beamT*0.92, beamT*1.12)
	// Iron pivot collar & tip bands
	s.metal.AddCylinder(pivot.Sub(longDir.Scale(beamT*0.8)), pivot.Add(longDir.Scale(beamT*0.8)), beamT*0.72, beamT*0.72, 12, true)
	s.metal.AddCylinder(longTip.Sub(longDir.Scale(beamT*0.5)), longTip, beamT*0.52, beamT*0.45, 10, true)

	// Swinging counterweight box hanging vertically (-Y) from shortTip
	hangerLen := H * 0.22
	boxW := topHalfW * 1.15
	boxH := H * 0.24
	boxD := L * 0.18
	boxTopY := math.Max(baseY+beamT*1.4+boxH, shortTip.y-hangerLen)
	boxCenter := mctpV(0, boxTopY-boxH*0.5, shortTip.z)

	// Twin iron suspension straps from shortTip down to counterweight box
	for _, sx := range []float64{-1, 1} {
		s.metal.AddBeam(
			mctpV(sx*boxW*0.38, shortTip.y, shortTip.z),
			mctpV(sx*boxW*0.38, boxTopY, shortTip.z),
			beamT*0.28, beamT*0.45,
		)
	}
	s.metal.AddCylinder(mctpV(-boxW*0.46, shortTip.y, shortTip.z), mctpV(boxW*0.46, shortTip.y, shortTip.z), beamT*0.24, beamT*0.24, 10, true)

	// Timber counterweight hopper box + iron straps
	s.wood.AddBox(boxCenter, boxW, boxH, boxD, 0, 0, 0)
	s.addIronBracket(mctpV(0, boxCenter.y+boxH*0.32, boxCenter.z), boxW+beamT*0.18, beamT*0.35, boxD+beamT*0.18)
	s.addIronBracket(mctpV(0, boxCenter.y-boxH*0.32, boxCenter.z), boxW+beamT*0.18, beamT*0.35, boxD+beamT*0.18)
	// Counterweight stone fill mound visible on top of box
	for i := -1; i <= 1; i++ {
		s.stone.addBoulder(mctpV(float64(i)*boxW*0.24, boxTopY+boxH*0.10, boxCenter.z+s.Jitter(boxD*0.08)), boxD*0.34, s.rng)
	}

	// Sling cords + pouch extending from longTip
	slingLen := longLen * 0.34
	pouchPos := mctpV(0, math.Max(baseY+beamT*1.3, longTip.y-slingLen*0.72), longTip.z-slingLen*0.58)
	for _, sx := range []float64{-1, 1} {
		s.rope.AddCylinder(longTip, pouchPos.Add(mctpV(sx*beamT*0.55, 0, 0)), beamT*0.11, beamT*0.11, 8, true)
	}
	s.rope.AddBox(pouchPos, beamT*1.6, beamT*0.35, beamT*1.6, 0, 0, 0)

	if cfg.loaded {
		s.stone.addBoulder(pouchPos.Add(mctpV(0, beamT*0.95, 0)), beamT*0.95, s.rng)
	}
}

// buildOnager builds a compact Roman low-slung torsion sling catapult on sled runners.
func (s *mctpScene) buildOnager(cfg mctpNormalizedOpts) {
	L := cfg.length
	H := cfg.height
	W := L * 0.42
	halfL := L * 0.5
	halfW := W * 0.5
	beamT := math.Max(0.09, math.Min(L, H)*0.078)
	runnerH := beamT * 1.45
	baseY := runnerH * 0.5

	// Heavy curved-tip sled runners
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.5)
		s.wood.AddBox(mctpV(x, baseY, s.Jitter(0.003)), beamT*1.15, runnerH, L*0.86, 0, 0, 0)
		// Upturned front & rear sled tips
		s.wood.AddBeam(mctpV(x, baseY, halfL*0.84), mctpV(x, baseY+runnerH*0.75, halfL*1.04), beamT*1.12, runnerH*0.82)
		s.wood.AddBeam(mctpV(x, baseY, -halfL*0.84), mctpV(x, baseY+runnerH*0.65, -halfL*1.02), beamT*1.12, runnerH*0.82)
		// Iron skid plates along bottom & bolts
		s.metal.AddBox(mctpV(x, beamT*0.12, 0), beamT*1.20, beamT*0.24, L*0.82, 0, 0, 0)
	}

	// Low crossbeams tying the sled runners together
	for _, zf := range []float64{-0.40, 0.0, 0.40} {
		s.wood.AddBox(mctpV(0, baseY+runnerH*0.12, zf*L), W-beamT*0.3, beamT*1.1, beamT*1.2, 0, 0, 0)
	}

	// Angled braced stop frame leaning slightly forward
	stopBaseZ := halfL * 0.34
	stopTopZ := halfL * 0.52
	stopTopY := baseY + H*0.62
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.5)
		s.wood.AddBeam(mctpV(x, baseY+runnerH*0.3, stopBaseZ), mctpV(x, stopTopY, stopTopZ), beamT, beamT)
		// Rear raking strut
		s.wood.AddBeam(mctpV(x, baseY+runnerH*0.3, -halfL*0.36), mctpV(x, stopTopY-beamT*0.4, stopTopZ), beamT*0.85, beamT*0.85)
		s.addIronBracket(mctpV(x, stopTopY, stopTopZ), beamT*1.18, beamT*0.55, beamT*1.18)
	}
	// Heavy padded crossbar cushion
	s.wood.AddBox(mctpV(0, stopTopY-beamT*0.3, stopTopZ), W+beamT*0.3, beamT*1.1, beamT*1.1, 0, 0, 0)
	s.rope.AddCylinder(mctpV(-halfW*0.68, stopTopY-beamT*0.3, stopTopZ-beamT*0.58), mctpV(halfW*0.68, stopTopY-beamT*0.3, stopTopZ-beamT*0.58), beamT*0.62, beamT*0.62, 12, true)

	// Heavy Roman torsion rope skein near front-mid base
	pivotZ := halfL * 0.14
	pivotY := baseY + runnerH*0.68
	s.rope.AddCylinder(mctpV(-halfW+beamT*0.15, pivotY, pivotZ), mctpV(halfW-beamT*0.15, pivotY, pivotZ), beamT*0.88, beamT*0.88, 14, true)
	for _, sx := range []float64{-1, 1} {
		s.metal.AddCylinder(mctpV(sx*(halfW-beamT*0.1), pivotY, pivotZ), mctpV(sx*(halfW+beamT*0.42), pivotY, pivotZ), beamT*0.95, beamT*0.95, 12, true)
	}

	// Single-beam throwing arm + iron-strapped sling cup
	armLen := L * 0.64
	angleRad := (18.0 + cfg.armAngle*0.72) * math.Pi / 180.0
	armDir := mctpV(0, math.Sin(angleRad), -math.Cos(angleRad)).Norm()
	armUp := mctpV(0, math.Cos(angleRad), math.Sin(angleRad)).Norm()
	pivot := mctpV(0, pivotY, pivotZ)
	armTip := pivot.Add(armDir.Scale(armLen))

	s.wood.AddBeam(pivot.Sub(armDir.Scale(beamT*0.7)), armTip, beamT*0.88, beamT*0.88)
	for _, f := range []float64{0.35, 0.72} {
		p := pivot.Add(armDir.Scale(armLen * f))
		s.metal.AddCylinder(p.Sub(armDir.Scale(beamT*0.16)), p.Add(armDir.Scale(beamT*0.16)), beamT*0.58, beamT*0.58, 10, true)
	}

	cupSize := math.Min(W*0.34, L*0.16)
	boulderPos := s.addThrowingCup(armTip, armDir, armUp, cupSize)
	if cfg.loaded {
		s.stone.addBoulder(boulderPos, cupSize*0.38, s.rng)
	}

	// Rear Roman windlass roller with handspikes
	windlassZ := -halfL * 0.72
	windlassY := baseY + runnerH*0.75
	s.wood.AddCylinder(mctpV(-halfW+beamT*0.2, windlassY, windlassZ), mctpV(halfW-beamT*0.2, windlassY, windlassZ), beamT*0.58, beamT*0.58, 12, true)
	for _, sx := range []float64{-1, 1} {
		s.wood.AddBeam(mctpV(sx*(halfW+beamT*0.35), windlassY-beamT*1.1, windlassZ), mctpV(sx*(halfW+beamT*0.35), windlassY+beamT*1.1, windlassZ), beamT*0.24, beamT*0.24)
	}
	s.rope.AddCylinder(mctpV(0, windlassY+beamT*0.4, windlassZ), pivot.Add(armDir.Scale(armLen*0.75)), beamT*0.13, beamT*0.13, 8, true)
}

// buildRam builds a covered medieval wheeled battering ram shed with pitched timber shield roof and suspended iron-capped log ram.
func (s *mctpScene) buildRam(cfg mctpNormalizedOpts) {
	L := cfg.length
	H := cfg.height
	W := L * 0.50
	halfL := L * 0.5
	halfW := W * 0.5
	beamT := math.Max(0.10, math.Min(L, H)*0.068)
	wheelR := math.Min(H*0.19, L*0.13)
	wheelW := beamT * 0.85
	baseY := wheelR * 1.15
	eaveY := baseY + H*0.44
	ridgeY := baseY + H*0.86

	// 4 wheels & axles
	s.addAxleAndWheels(halfL*0.64, halfW+wheelW*0.62, wheelR, wheelW)
	s.addAxleAndWheels(-halfL*0.64, halfW+wheelW*0.62, wheelR, wheelW)

	// Base chassis rails & crossbeams
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.5)
		s.wood.AddBox(mctpV(x, baseY, s.Jitter(0.004)), beamT, beamT*1.2, L, 0, 0, 0)
	}
	for _, zf := range []float64{-0.46, 0.46} {
		s.wood.AddBox(mctpV(0, baseY, zf*L), W-beamT*0.3, beamT*1.05, beamT*1.1, 0, 0, 0)
	}

	// Upright shed posts, eaves beams, and pitched roof rafters
	postZs := []float64{-halfL * 0.82, 0, halfL * 0.82}
	for _, z := range postZs {
		for _, sx := range []float64{-1, 1} {
			x := sx * (halfW - beamT*0.5)
			s.wood.AddBeam(mctpV(x, baseY, z), mctpV(x, eaveY, z), beamT*0.95, beamT*0.95)
			// Pitched rafter from eave to ridge
			s.wood.AddBeam(mctpV(x, eaveY, z), mctpV(0, ridgeY, z), beamT*0.92, beamT*0.92)
		}
		// Tie beam below ridge
		s.wood.AddBeam(mctpV(-halfW+beamT*0.5, eaveY, z), mctpV(halfW-beamT*0.5, eaveY, z), beamT*0.75, beamT*0.75)
	}

	// Ridge beam + iron ridge cap
	s.wood.AddBox(mctpV(0, ridgeY, 0), beamT*1.05, beamT*1.1, L*1.04, 0, 0, 0)
	s.metal.AddBox(mctpV(0, ridgeY+beamT*0.62, 0), beamT*1.25, beamT*0.26, L*1.06, 0, 0, 0)

	// Side protective plank walls
	wallH := eaveY - baseY - beamT*0.4
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.08)
		s.wood.AddBox(mctpV(x, baseY+wallH*0.5+beamT*0.2, 0), beamT*0.42, wallH, L*0.94, 0, 0, 0)
		// Horizontal iron reinforcement straps on side walls
		s.metal.AddBox(mctpV(x+sx*beamT*0.22, baseY+wallH*0.30, 0), beamT*0.14, beamT*0.32, L*0.95, 0, 0, 0)
		s.metal.AddBox(mctpV(x+sx*beamT*0.22, baseY+wallH*0.72, 0), beamT*0.14, beamT*0.32, L*0.95, 0, 0, 0)
	}

	// Pitched timber shield roof planks (left & right slopes)
	slopeDx := halfW + beamT*0.45
	slopeDy := ridgeY - eaveY + beamT*0.15
	slopeLen := math.Hypot(slopeDx, slopeDy)
	slopeAngle := math.Atan2(slopeDy, slopeDx)
	for _, sx := range []float64{-1, 1} {
		cx := sx * (slopeDx * 0.5)
		cy := (eaveY+ridgeY)*0.5 + beamT*0.35
		// Rotate around Z so plank lies flush along roof slope
		s.wood.AddBox(mctpV(cx, cy, 0), slopeLen, beamT*0.45, L*1.04, 0, 0, -sx*slopeAngle)
		// Iron roof straps
		for _, zf := range []float64{-0.35, 0.0, 0.35} {
			s.metal.AddBox(mctpV(cx, cy+beamT*0.18, zf*L), slopeLen*0.98, beamT*0.16, beamT*0.38, 0, 0, -sx*slopeAngle)
		}
	}

	// Suspended heavy log battering ram hanging on iron chains from the ridge beam.
	// ArmAngle swings the ram pendulum backward/forward (-30..+30 deg mapped from 0..90 deg).
	pendulumRad := (cfg.armAngle - 45.0) * (24.0 / 45.0) * math.Pi / 180.0
	chainLen := (ridgeY - baseY) * 0.52
	ramY := ridgeY - beamT*0.5 - chainLen*math.Cos(pendulumRad)
	ramZShift := chainLen * math.Sin(pendulumRad)
	ramLen := L * 1.18
	ramR := math.Min(W*0.14, H*0.095)

	ramRear := mctpV(0, ramY, -ramLen*0.46+ramZShift)
	ramFront := mctpV(0, ramY, +ramLen*0.54+ramZShift)
	// Heavy oak log body
	s.wood.AddCylinder(ramRear, ramFront.Sub(mctpV(0, 0, ramR*1.6)), ramR*0.92, ramR, 14, true)
	// Forged iron ram head cap (tapered blunt battering head + reinforcing collar rings)
	headStart := ramFront.Sub(mctpV(0, 0, ramR*1.7))
	s.metal.AddCylinder(headStart, ramFront, ramR*1.12, ramR*0.72, 14, true)
	for _, zf := range []float64{-0.28, 0.0, 0.28} {
		rz := zf*ramLen + ramZShift
		s.metal.AddCylinder(mctpV(0, ramY, rz-beamT*0.22), mctpV(0, ramY, rz+beamT*0.22), ramR*1.06, ramR*1.06, 12, true)
	}

	// Twin iron suspension chains from ridge beam to log collars
	for _, zf := range []float64{-0.28, 0.28} {
		topPt := mctpV(0, ridgeY-beamT*0.4, zf*L*0.72)
		botPt := mctpV(0, ramY+ramR*0.9, zf*ramLen+ramZShift)
		s.metal.AddCylinder(topPt, botPt, beamT*0.16, beamT*0.16, 8, true)
	}

	// Optional stone ballast / siege counterweight blocks stowed on lower side decks
	if cfg.loaded {
		for _, sx := range []float64{-1, 1} {
			s.stone.addBoulder(mctpV(sx*(halfW-beamT*1.6), baseY+beamT*1.1, -halfL*0.42), beamT*0.95, s.rng)
			s.stone.addBoulder(mctpV(sx*(halfW-beamT*1.6), baseY+beamT*1.1, +halfL*0.42), beamT*0.90, s.rng)
		}
	}
}

// buildWarwagon builds an armored siege chassis catapult with a sloped wooden front mantlet shield.
func (s *mctpScene) buildWarwagon(cfg mctpNormalizedOpts) {
	// Start from the core mangonel chassis & throwing mechanism, then armor it with a front mantlet and side skirts.
	s.buildMangonel(cfg)

	L := cfg.length
	H := cfg.height
	W := L * 0.44
	halfL := L * 0.5
	halfW := W * 0.5
	beamT := math.Max(0.10, math.Min(L, H)*0.075)
	wheelR := math.Min(H*0.22, L*0.15)
	baseY := wheelR * 1.15

	// Sloped armored front mantlet shield protecting the throwing mechanism
	mantletW := W + beamT*2.2
	mantletH := H * 0.72
	mantletTilt := -0.26 // sloped backward from bottom (+Z) to top
	mantletCenter := mctpV(0, baseY+mantletH*0.46, halfL+beamT*0.65)
	s.wood.AddBox(mantletCenter, mantletW, mantletH, beamT*0.72, mantletTilt, 0, 0)

	// Forged iron edge trim & reinforcing vertical ribs on the front mantlet
	s.metal.AddBox(mantletCenter.Add(mctpV(0, mantletH*0.46, -mantletH*0.46*math.Sin(-mantletTilt))), mantletW+beamT*0.2, beamT*0.36, beamT*0.86, mantletTilt, 0, 0)
	for _, xf := range []float64{-0.42, 0.0, 0.42} {
		s.metal.AddBox(mantletCenter.Add(mctpV(xf*mantletW, 0, beamT*0.32)), beamT*0.32, mantletH*0.94, beamT*0.24, mantletTilt, 0, 0)
	}
	// Rear diagonal struts bracing the mantlet to the chassis
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW - beamT*0.4)
		s.wood.AddBeam(mctpV(x, baseY+beamT*0.4, halfL*0.45), mctpV(x, baseY+mantletH*0.72, halfL+beamT*0.35), beamT*0.75, beamT*0.75)
	}

	// Armored side skirt panels with iron trim
	skirtH := H * 0.34
	for _, sx := range []float64{-1, 1} {
		x := sx * (halfW + beamT*0.18)
		s.wood.AddBox(mctpV(x, baseY+skirtH*0.42, 0), beamT*0.38, skirtH, L*0.92, 0, 0, 0)
		s.metal.AddBox(mctpV(x+sx*beamT*0.20, baseY+skirtH*0.80, 0), beamT*0.14, beamT*0.28, L*0.94, 0, 0, 0)
	}
}

// BuildMeshCatapult generates a procedural medieval siege engine as a multi-material scenemodel.Built.
func BuildMeshCatapult(opts MeshCatapultOptions) (*scenemodel.Built, MeshCatapultReport, error) {
	cfg, err := mctpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCatapultReport{}, err
	}

	sc := &mctpScene{
		rng: rand.New(rand.NewSource(cfg.seed)),
	}

	switch cfg.style {
	case "mangonel":
		sc.buildMangonel(cfg)
	case "trebuchet":
		sc.buildTrebuchet(cfg)
	case "onager":
		sc.buildOnager(cfg)
	case "ram":
		sc.buildRam(cfg)
	case "warwagon":
		sc.buildWarwagon(cfg)
	}

	type bucket struct {
		name      string
		mesh      *mctpMesh
		color     [3]float32
		metallic  float32
		roughness float32
	}
	buckets := []bucket{
		{"wood", &sc.wood, cfg.woodLin, 0.0, mctpWoodRoughness},
		{"metal", &sc.metal, cfg.metalLin, mctpMetalMetallic, mctpMetalRoughness},
		{"rope", &sc.rope, cfg.ropeLin, 0.0, mctpRopeRoughness},
		{"stone", &sc.stone, cfg.stoneLin, 0.0, mctpStoneRoughness},
	}

	// Compute global minY and shift all vertices so the engine rests cleanly at Y = 0.
	minY := math.Inf(1)
	for _, b := range buckets {
		for _, p := range b.mesh.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, MeshCatapultReport{}, fmt.Errorf("gen mesh catapult: generated empty geometry")
	}
	shiftY := float32(-minY)

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var (
		parts     []scenemodel.Part
		matNames  = map[uint32]string{}
		usedMats  []string
		totalV    int
		totalTris int
		nextID    uint32 = 1
	)

	for _, b := range buckets {
		if len(b.mesh.indices) == 0 {
			continue
		}
		for i := range b.mesh.positions {
			b.mesh.positions[i].Y += shiftY
			p := b.mesh.positions[i]
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
		id := nextID
		nextID++
		mat := scenemodel.Material{
			Name:        b.name,
			DoubleSided: b.name == "metal", // seen from both sides
			BaseColor:   math3d.Vec4{X: b.color[0], Y: b.color[1], Z: b.color[2], W: 1},
			Metallic:    b.metallic,
			Roughness:   b.roughness,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.mesh.positions,
				Normals:   b.mesh.normals,
				UVs:       b.mesh.uvs,
				Indices:   authorwinding.FaceOutward(b.mesh.positions, b.mesh.normals, b.mesh.indices),
			}),
			MeshID:     id,
			Material:   mat,
			MaterialID: id,
		})
		matNames[id] = b.name
		usedMats = append(usedMats, b.name)
		totalV += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	nodeName := "mesh_catapult_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshCatapultReport{}, err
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

	report := MeshCatapultReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Height:    cfg.height,
		ArmAngle:  cfg.armAngle,
		Loaded:    cfg.loaded,
		Seed:      cfg.seed,
		Parts:     len(parts),
		Materials: usedMats,
		Vertices:  totalV,
		Triangles: totalTris,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, report, nil
}

// WriteMeshCatapultGLB generates a procedural medieval siege engine and writes it as a binary glTF (.glb) file.
func WriteMeshCatapultGLB(outPath string, opts MeshCatapultOptions) (MeshCatapultReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshCatapultReport{}, fmt.Errorf("gen mesh catapult: output path is empty")
	}
	built, report, err := BuildMeshCatapult(opts)
	if err != nil {
		return MeshCatapultReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCatapultReport{}, fmt.Errorf("gen mesh catapult: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCatapultReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshCatapultReport{}, err
	}
	report.Output = outPath
	return report, nil
}
