package meshal

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	maltsDefaultStyle = "druid"
	maltsDefaultLit   = true
	maltsDefaultSeed  = int64(1)
)

type maltsSlot int

const (
	maltsSlotStone maltsSlot = iota
	maltsSlotStoneTrim
	maltsSlotDetail
	maltsSlotMetal
	maltsSlotAccent
	maltsSlotCarving
	maltsSlotVessel
	maltsSlotGlowPrimary
	maltsSlotGlowSecondary
	maltsSlotCount
)

type maltsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type maltsReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type maltsResult struct {
	clikit.Result
	maltsReport
}

// maltsStyleValues are the -style values of gen mesh altar that build the altars kiln gen mesh altarstone built before it was merged into altar, each naming the altarstone style it builds.
var maltsStyleValues = map[string]string{
	"druid":     "druid",
	"cathedral": "cathedral",
	"obsidian":  "obsidian",
}

// maltsStyleNames lists maltsStyleValues in help order.
var maltsStyleNames = []string{"druid", "cathedral", "obsidian"}

// maltsArgs are the altar flags the altarstone styles read.
type maltsArgs struct {
	style                string
	width, depth, height float64
	lit                  bool
	seed                 int64
	out                  string
	asJSON               bool
}

// maltsRun builds an altarstone style with its own builder: -lit, -width, -depth, -height and -seed keep their names, each taking the style's default when unset and altarstone's range when set.
func maltsRun(a *clikit.IO, set map[string]bool, v maltsArgs) error {
	for _, name := range []string{"steps", "candles", "stone-color", "cloth-color", "accent-color", "pillars", "glow-intensity"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	var width, depth, height float64
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["height"] {
		height = v.height
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0, got %v", width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	lit := maltsDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := maltsDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	opts := maltsOptions{
		Style:  maltsStyleValues[v.style],
		Width:  width,
		Depth:  depth,
		Height: height,
		Lit:    lit,
		Seed:   seed,
	}

	rep, err := maltsWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := maltsResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshaltar"},
		maltsReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func maltsDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "cathedral":
		return 2.80, 1.50, 2.15
	case "obsidian":
		return 2.70, 1.65, 2.25
	default: // druid
		return 2.65, 1.55, 1.85
	}
}

// maltsRNG is a deterministic splitmix64 PRNG so outputs never vary across platforms.
type maltsRNG struct {
	state uint64
}

func maltsNewRNG(seed int64) *maltsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &maltsRNG{state: s}
}

func (r *maltsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *maltsRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *maltsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type maltsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func maltsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func maltsCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func maltsRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func (m *maltsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = maltsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *maltsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *maltsSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addBox appends an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1] with outward normals.
func (m *maltsSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	w, h, d := x1-x0, y1-y0, z1-z0

	// +Z front
	a := m.addVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := m.addVertex(x1, y0, z1, 0, 0, 1, w, 0)
	c := m.addVertex(x1, y1, z1, 0, 0, 1, w, h)
	e := m.addVertex(x0, y1, z1, 0, 0, 1, 0, h)
	m.addQuad(a, b, c, e)

	// -Z back
	a = m.addVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = m.addVertex(x0, y0, z0, 0, 0, -1, w, 0)
	c = m.addVertex(x0, y1, z0, 0, 0, -1, w, h)
	e = m.addVertex(x1, y1, z0, 0, 0, -1, 0, h)
	m.addQuad(a, b, c, e)

	// +X right
	a = m.addVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = m.addVertex(x1, y0, z0, 1, 0, 0, d, 0)
	c = m.addVertex(x1, y1, z0, 1, 0, 0, d, h)
	e = m.addVertex(x1, y1, z1, 1, 0, 0, 0, h)
	m.addQuad(a, b, c, e)

	// -X left
	a = m.addVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = m.addVertex(x0, y0, z1, -1, 0, 0, d, 0)
	c = m.addVertex(x0, y1, z1, -1, 0, 0, d, h)
	e = m.addVertex(x0, y1, z0, -1, 0, 0, 0, h)
	m.addQuad(a, b, c, e)

	// +Y top
	a = m.addVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = m.addVertex(x1, y1, z1, 0, 1, 0, w, 0)
	c = m.addVertex(x1, y1, z0, 0, 1, 0, w, d)
	e = m.addVertex(x0, y1, z0, 0, 1, 0, 0, d)
	m.addQuad(a, b, c, e)

	// -Y bottom
	a = m.addVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = m.addVertex(x1, y0, z0, 0, -1, 0, w, 0)
	c = m.addVertex(x1, y0, z1, 0, -1, 0, w, d)
	e = m.addVertex(x0, y0, z1, 0, -1, 0, 0, d)
	m.addQuad(a, b, c, e)
}

// addRotatedBox appends a box centered at (cx,cy,cz) with dimensions (sx,sy,sz) rotated by Euler (rx,ry,rz).
func (m *maltsSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n    [3]float64
		pts  [4][3]float64
		uLen float64
		vLen float64
	}
	faces := []face{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, sx, sy},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, sx, sy},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, sz, sy},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, sz, sy},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, sx, sz},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, sx, sz},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := maltsRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := maltsRotateXYZ(f.pts[i][0], f.pts[i][1], f.pts[i][2], rx, ry, rz)
			idx[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0]*f.uLen, uvs[i][1]*f.vLen)
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addTaperedBox appends a closed frustum box from bottom (bw x bd) at y0 to top (tw x td) at y1.
func (m *maltsSubmesh) addTaperedBox(cx, y0, y1, cz, bw, bd, tw, td float64) {
	if y1 <= y0 || bw <= 0 || bd <= 0 || tw <= 0 || td <= 0 {
		return
	}
	bhw, bhd := bw*0.5, bd*0.5
	thw, thd := tw*0.5, td*0.5

	b0 := [3]float64{cx - bhw, y0, cz + bhd}
	b1 := [3]float64{cx + bhw, y0, cz + bhd}
	b2 := [3]float64{cx + bhw, y0, cz - bhd}
	b3 := [3]float64{cx - bhw, y0, cz - bhd}

	t0 := [3]float64{cx - thw, y1, cz + thd}
	t1 := [3]float64{cx + thw, y1, cz + thd}
	t2 := [3]float64{cx + thw, y1, cz - thd}
	t3 := [3]float64{cx - thw, y1, cz - thd}

	addFlatQuad := func(p0, p1, p2, p3 [3]float64) {
		ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		vx, vy, vz := p3[0]-p0[0], p3[1]-p0[1], p3[2]-p0[2]
		nx, ny, nz := maltsCross(ux, uy, uz, vx, vy, vz)
		nx, ny, nz = maltsNormalize3(nx, ny, nz)
		uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
		vLen := math.Sqrt(vx*vx + vy*vy + vz*vz)
		i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
		i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
		i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
		m.addQuad(i0, i1, i2, i3)
	}

	addFlatQuad(b0, b1, t1, t0) // +Z front
	addFlatQuad(b2, b3, t3, t2) // -Z back
	addFlatQuad(b1, b2, t2, t1) // +X right
	addFlatQuad(b3, b0, t0, t3) // -X left
	addFlatQuad(t0, t1, t2, t3) // +Y top
	addFlatQuad(b3, b2, b1, b0) // -Y bottom
}

// addChamferedSlab appends an octagonal-cornered slab (chamfered rectangle) extruded from y0 to y1.
func (m *maltsSubmesh) addChamferedSlab(cx, y0, y1, cz, w, d, chamfer float64) {
	if y1 <= y0 || w <= 0 || d <= 0 {
		return
	}
	hw, hd := w*0.5, d*0.5
	c := math.Min(chamfer, math.Min(hw, hd)*0.45)
	ring := [][2]float64{
		{cx - hw + c, cz + hd},
		{cx + hw - c, cz + hd},
		{cx + hw, cz + hd - c},
		{cx + hw, cz - hd + c},
		{cx + hw - c, cz - hd},
		{cx - hw + c, cz - hd},
		{cx - hw, cz - hd + c},
		{cx - hw, cz + hd - c},
	}
	m.addExtrudedPoly(ring, y0, y1)
}

// addExtrudedPoly extrudes a CCW 2D XZ polygon (viewed from +Y) from y0 to y1.
func (m *maltsSubmesh) addExtrudedPoly(pts [][2]float64, y0, y1 float64) {
	n := len(pts)
	if n < 3 || y1 <= y0 {
		return
	}
	h := y1 - y0
	// Side faces
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		dx, dz := p1[0]-p0[0], p1[1]-p0[1]
		segLen := math.Sqrt(dx*dx + dz*dz)
		if segLen < 1e-6 {
			continue
		}
		// Outward normal for CCW polygon in XZ (where +X is right, +Z is forward/down on 2D screen, so cross(edge, up))
		nx, ny, nz := maltsCross(dx, 0, dz, 0, 1, 0)
		nx, ny, nz = maltsNormalize3(nx, ny, nz)
		i0 := m.addVertex(p0[0], y0, p0[1], nx, ny, nz, 0, 0)
		i1 := m.addVertex(p1[0], y0, p1[1], nx, ny, nz, segLen, 0)
		i2 := m.addVertex(p1[0], y1, p1[1], nx, ny, nz, segLen, h)
		i3 := m.addVertex(p0[0], y1, p0[1], nx, ny, nz, 0, h)
		m.addQuad(i0, i1, i2, i3)
	}

	// Centroid for caps
	var cx, cz float64
	for _, p := range pts {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)

	// Top cap (+Y)
	topCenter := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, n)
	for i, p := range pts {
		topRing[i] = m.addVertex(p[0], y1, p[1], 0, 1, 0, p[0]-cx, p[1]-cz)
	}
	for i := 0; i < n; i++ {
		m.addTri(topCenter, topRing[i], topRing[(i+1)%n])
	}

	// Bottom cap (-Y)
	botCenter := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, n)
	for i, p := range pts {
		botRing[i] = m.addVertex(p[0], y0, p[1], 0, -1, 0, p[0]-cx, p[1]-cz)
	}
	for i := 0; i < n; i++ {
		m.addTri(botCenter, botRing[(i+1)%n], botRing[i])
	}
}

// addCylinder appends a vertical cylinder/frustum along Y from y0 to y1.
func (m *maltsSubmesh) addCylinder(cx, y0, y1, cz, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 || (rBottom <= 0 && rTop <= 0) {
		return
	}
	h := y1 - y0
	slope := (rBottom - rTop) / h
	ringB := make([]uint32, segs+1)
	ringT := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := maltsNormalize3(ca, slope, sa)
		ringB[i] = m.addVertex(cx+rBottom*ca, y0, cz+rBottom*sa, nx, ny, nz, u, 0)
		ringT[i] = m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, h)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringB[i], ringT[i], ringT[i+1], ringB[i+1])
	}
	if capBottom && rBottom > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+rBottom*ca, y0, cz+rBottom*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i], pts[i+1])
		}
	}
	if capTop && rTop > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i+1], pts[i])
		}
	}
}

// addCylinderBetween appends an oriented cylinder/frustum from point A to point B.
func (m *maltsSubmesh) addCylinderBetween(ax, ay, az, bx, by, bz, rA, rB float64, segs int, capEnds bool) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if segs < 3 || length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	tx, ty, tz := maltsCross(refX, refY, refZ, ux, uy, uz)
	tx, ty, tz = maltsNormalize3(tx, ty, tz)
	vx, vy, vz := maltsCross(ux, uy, uz, tx, ty, tz)
	vx, vy, vz = maltsNormalize3(vx, vy, vz)

	slope := (rA - rB) / length
	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := uFrac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*tx + sa*vx
		ry := ca*ty + sa*vy
		rz := ca*tz + sa*vz
		nx, ny, nz := maltsNormalize3(rx+slope*ux, ry+slope*uy, rz+slope*uz)
		ringA[i] = m.addVertex(ax+rA*rx, ay+rA*ry, az+rA*rz, nx, ny, nz, uFrac, 0)
		ringB[i] = m.addVertex(bx+rB*rx, by+rB*ry, bz+rB*rz, nx, ny, nz, uFrac, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}
	if capEnds {
		if rA > 1e-6 {
			cA := m.addVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
			pts := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ca*tx + sa*vx
				ry := ca*ty + sa*vy
				rz := ca*tz + sa*vz
				pts[i] = m.addVertex(ax+rA*rx, ay+rA*ry, az+rA*rz, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(cA, pts[i+1], pts[i])
			}
		}
		if rB > 1e-6 {
			cB := m.addVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
			pts := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ca*tx + sa*vx
				ry := ca*ty + sa*vy
				rz := ca*tz + sa*vz
				pts[i] = m.addVertex(bx+rB*rx, by+rB*ry, bz+rB*rz, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(cB, pts[i], pts[i+1])
			}
		}
	}
}

// addLathe revolves a profile of (radius, yOffset) pairs around vertical axis (cx, yBase, cz).
func (m *maltsSubmesh) addLathe(cx, yBase, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		r, y := pt[0], yBase+pt[1]
		if r < 1e-5 {
			r = 1e-5
		}
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case j == len(profile)-1:
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		vFrac := float64(j) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uFrac := float64(i) / float64(segs)
			ang := uFrac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := maltsNormalize3(dy*ca, -dr, dy*sa)
			ring[i] = m.addVertex(cx+r*ca, y, cz+r*sa, nx, ny, nz, uFrac, vFrac)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[j][i], rings[j+1][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
	if capBottom && profile[0][0] > 1e-4 {
		r0, y0 := profile[0][0], yBase+profile[0][1]
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i], pts[i+1])
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-4 {
		last := profile[len(profile)-1]
		r1, y1 := last[0], yBase+last[1]
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i+1], pts[i])
		}
	}
}

// addBoulder appends a rough-hewn organically displaced faceted boulder centered at (cx,cy,cz).
func (m *maltsSubmesh) addBoulder(cx, cy, cz, rx, ry, rz, rough float64, rings, segs int, rng *maltsRNG) {
	if rings < 3 || segs < 4 {
		return
	}
	p0 := rng.rangeF(0, 6.28)
	p1 := rng.rangeF(0, 6.28)
	p2 := rng.rangeF(0, 6.28)
	evalPt := func(theta, phi float64) [3]float64 {
		st, ct := math.Sin(theta), math.Cos(theta)
		sp, cp := math.Sin(phi), math.Cos(phi)
		dx, dy, dz := st*cp, ct, st*sp
		noise := math.Sin(dx*3.1+p0)*math.Cos(dy*2.7+p1)*math.Sin(dz*3.5+p2) +
			0.45*math.Cos((dx+dz)*5.2+p1)
		scale := 1.0 + rough*noise
		// Slightly flatten bottom so boulders sit solidly
		yScale := scale
		if dy < -0.5 {
			yScale *= 0.85
		}
		return [3]float64{cx + dx*rx*scale, cy + dy*ry*yScale, cz + dz*rz*scale}
	}

	grid := make([][][3]float64, rings+1)
	for j := 0; j <= rings; j++ {
		theta := float64(j) / float64(rings) * math.Pi
		row := make([][3]float64, segs+1)
		for i := 0; i <= segs; i++ {
			phi := float64(i%segs) / float64(segs) * 2 * math.Pi
			row[i] = evalPt(theta, phi)
		}
		grid[j] = row
	}

	// Emit faceted quads/tris with flat outward normals for crisp low-poly stone aesthetic.
	addFlatTri := func(a, b, c [3]float64, ua, va, ub, vb, uc, vc float64) {
		ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
		nx, ny, nz := maltsCross(ux, uy, uz, vx, vy, vz)
		if nx*nx+ny*ny+nz*nz < 1e-12 {
			return
		}
		// Ensure normal points outward from center
		mx, my, mz := (a[0]+b[0]+c[0])/3-cx, (a[1]+b[1]+c[1])/3-cy, (a[2]+b[2]+c[2])/3-cz
		if nx*mx+ny*my+nz*mz < 0 {
			b, c = c, b
			ub, uc = uc, ub
			vb, vc = vc, vb
			nx, ny, nz = -nx, -ny, -nz
		}
		nx, ny, nz = maltsNormalize3(nx, ny, nz)
		i0 := m.addVertex(a[0], a[1], a[2], nx, ny, nz, ua, va)
		i1 := m.addVertex(b[0], b[1], b[2], nx, ny, nz, ub, vb)
		i2 := m.addVertex(c[0], c[1], c[2], nx, ny, nz, uc, vc)
		m.addTri(i0, i1, i2)
	}

	for j := 0; j < rings; j++ {
		v0 := float64(j) / float64(rings)
		v1 := float64(j+1) / float64(rings)
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			p00 := grid[j][i]
			p10 := grid[j][i+1]
			p11 := grid[j+1][i+1]
			p01 := grid[j+1][i]
			if j > 0 {
				addFlatTri(p00, p01, p10, u0, v0, u0, v1, u1, v0)
			}
			if j < rings-1 {
				addFlatTri(p10, p01, p11, u1, v0, u0, v1, u1, v1)
			}
		}
	}
}

// addCrystal appends a faceted double-terminated crystal centered at (cx,cy,cz) with tilt (rx,ry,rz).
func (m *maltsSubmesh) addCrystal(cx, cy, cz, radius, halfLen, rx, ry, rz float64, sides int) {
	if sides < 4 || radius <= 0 || halfLen <= 0 {
		return
	}
	midY := halfLen * 0.42
	topPt := [3]float64{0, halfLen, 0}
	botPt := [3]float64{0, -halfLen, 0}
	upper := make([][3]float64, sides)
	lower := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		upper[i] = [3]float64{radius * ca, midY, radius * sa}
		lower[i] = [3]float64{radius * 0.88 * ca, -midY * 0.85, radius * 0.88 * sa}
	}

	xform := func(p [3]float64) [3]float64 {
		x, y, z := maltsRotateXYZ(p[0], p[1], p[2], rx, ry, rz)
		return [3]float64{cx + x, cy + y, cz + z}
	}

	addFaceTri := func(a, b, c [3]float64) {
		pa, pb, pc := xform(a), xform(b), xform(c)
		ux, uy, uz := pb[0]-pa[0], pb[1]-pa[1], pb[2]-pa[2]
		vx, vy, vz := pc[0]-pa[0], pc[1]-pa[1], pc[2]-pa[2]
		nx, ny, nz := maltsCross(ux, uy, uz, vx, vy, vz)
		mx, my, mz := (pa[0]+pb[0]+pc[0])/3-cx, (pa[1]+pb[1]+pc[1])/3-cy, (pa[2]+pb[2]+pc[2])/3-cz
		if nx*mx+ny*my+nz*mz < 0 {
			pb, pc = pc, pb
			nx, ny, nz = -nx, -ny, -nz
		}
		nx, ny, nz = maltsNormalize3(nx, ny, nz)
		i0 := m.addVertex(pa[0], pa[1], pa[2], nx, ny, nz, 0, 0)
		i1 := m.addVertex(pb[0], pb[1], pb[2], nx, ny, nz, 1, 0)
		i2 := m.addVertex(pc[0], pc[1], pc[2], nx, ny, nz, 0.5, 1)
		m.addTri(i0, i1, i2)
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		addFaceTri(upper[i], upper[next], topPt)
		addFaceTri(lower[i], lower[next], upper[next])
		addFaceTri(lower[i], upper[next], upper[i])
		addFaceTri(lower[next], lower[i], botPt)
	}
}

// addDrapedCloth appends a subdivided front altar cloth hanging from yTop down to yBot at zFront with sinusoidal folds.
func (m *maltsSubmesh) addDrapedCloth(x0, x1, yBot, yTop, zFront, thickness, foldAmp float64, cols, rows int) {
	if cols < 4 || rows < 2 || x1 <= x0 || yTop <= yBot {
		return
	}
	w := x1 - x0
	h := yTop - yBot
	evalZ := func(u, v float64) float64 {
		// v=0 at top, v=1 at bottom; folds grow toward bottom hem
		hemFactor := math.Pow(v, 0.85)
		wave := math.Sin(u*math.Pi*5.0)*0.65 + math.Sin(u*math.Pi*11.0)*0.25
		return zFront + foldAmp*hemFactor*wave
	}

	frontGrid := make([][]uint32, rows+1)
	backGrid := make([][]uint32, rows+1)
	for j := 0; j <= rows; j++ {
		v := float64(j) / float64(rows)
		y := yTop - v*h
		frontRow := make([]uint32, cols+1)
		backRow := make([]uint32, cols+1)
		for i := 0; i <= cols; i++ {
			u := float64(i) / float64(cols)
			x := x0 + u*w
			z := evalZ(u, v)
			// Approximate surface normal from finite differences
			du := 1.0 / float64(cols*4)
			dzdx := (evalZ(math.Min(1, u+du), v) - evalZ(math.Max(0, u-du), v)) / (2 * du * w)
			nx, ny, nz := maltsNormalize3(-dzdx, 0, 1)
			frontRow[i] = m.addVertex(x, y, z+thickness*0.5, nx, ny, nz, u*w, v*h)
			backRow[i] = m.addVertex(x, y, z-thickness*0.5, -nx, -ny, -nz, u*w, v*h)
		}
		frontGrid[j] = frontRow
		backGrid[j] = backRow
	}
	for j := 0; j < rows; j++ {
		for i := 0; i < cols; i++ {
			m.addQuad(frontGrid[j+1][i], frontGrid[j+1][i+1], frontGrid[j][i+1], frontGrid[j][i])
			m.addQuad(backGrid[j][i], backGrid[j][i+1], backGrid[j+1][i+1], backGrid[j+1][i])
		}
	}
}

type maltsBuilder struct {
	slots [maltsSlotCount]*maltsSubmesh
	rng   *maltsRNG
}

func maltsNewBuilder(seed int64) *maltsBuilder {
	b := &maltsBuilder{rng: maltsNewRNG(seed)}
	for i := range b.slots {
		b.slots[i] = &maltsSubmesh{}
	}
	return b
}

// maltsBuildDruid constructs a mossy druid forest standing-stone megalith altar:
// - Stepped irregular mossy granite dais platform
// - Two rough granite boulder legs supporting a heavy weathered megalith mensa slab
// - Draped moss & lichen patches, carved front spiral rune relief with glowing emerald inlays
// - Bronze-rimmed stone offering bowl with spirit embers and flanking carved standing stones
func maltsBuildDruid(b *maltsBuilder) {
	stone := b.slots[maltsSlotStone]
	trim := b.slots[maltsSlotStoneTrim]
	moss := b.slots[maltsSlotDetail]
	metal := b.slots[maltsSlotMetal]
	accent := b.slots[maltsSlotAccent]
	carving := b.slots[maltsSlotCarving]
	vessel := b.slots[maltsSlotVessel]
	glow1 := b.slots[maltsSlotGlowPrimary]
	glow2 := b.slots[maltsSlotGlowSecondary]

	// 1. Stepped irregular stone dais platform grounded at y = 0.
	daisOuter := make([][2]float64, 12)
	daisInner := make([][2]float64, 10)
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2 * math.Pi
		jitter := b.rng.rangeF(0.95, 1.05)
		daisOuter[i] = [2]float64{1.28 * jitter * math.Cos(ang), 0.74 * jitter * math.Sin(ang)}
	}
	for i := 0; i < 10; i++ {
		ang := float64(i) / 10.0 * 2 * math.Pi
		jitter := b.rng.rangeF(0.96, 1.04)
		daisInner[i] = [2]float64{1.02 * jitter * math.Cos(ang), 0.56 * jitter * math.Sin(ang)}
	}
	trim.addExtrudedPoly(daisOuter, 0.0, 0.14)
	stone.addExtrudedPoly(daisInner, 0.14, 0.28)

	// Scattered mossy flagstones around the dais perimeter.
	for i := 0; i < 8; i++ {
		ang := float64(i)/8.0*2*math.Pi + b.rng.rangeF(-0.12, 0.12)
		fx := 1.18 * math.Cos(ang)
		fz := 0.68 * math.Sin(ang)
		fw := b.rng.rangeF(0.18, 0.28)
		fd := b.rng.rangeF(0.14, 0.22)
		stone.addRotatedBox(fx, 0.04, fz, fw, 0.08, fd, 0, b.rng.rangeF(-0.4, 0.4), 0)
		if i%2 == 0 {
			moss.addBoulder(fx, 0.09, fz, fw*0.36, 0.035, fd*0.36, 0.22, 4, 6, b.rng)
		}
	}

	// 2. Two rough granite boulder legs resting on the upper dais (y = 0.28 to 0.90).
	for _, side := range []float64{-1, 1} {
		lx := side * 0.54
		stone.addBoulder(lx, 0.56, 0.0, 0.26, 0.32, 0.30, 0.18, 6, 8, b.rng)
		trim.addBoulder(lx+side*0.04, 0.34, 0.06, 0.22, 0.12, 0.24, 0.15, 5, 7, b.rng)
		// Moss cushions hugging the boulder shoulders
		moss.addBoulder(lx-side*0.08, 0.74, 0.14, 0.15, 0.07, 0.14, 0.24, 5, 7, b.rng)
		// Aged bronze binding ring around leg waist
		metal.addCylinder(lx, 0.48, 0.54, 0.0, 0.255, 0.255, 12, false, false)
	}

	// 3. Heavy weathered granite megalith mensa slab (y = 0.86 to 1.12).
	slabPts := make([][2]float64, 12)
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2 * math.Pi
		// Squircle-like irregular monolith outline
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx := math.Copysign(math.Pow(math.Abs(ca), 0.55), ca) * 0.96 * b.rng.rangeF(0.96, 1.04)
		sz := math.Copysign(math.Pow(math.Abs(sa), 0.55), sa) * 0.48 * b.rng.rangeF(0.95, 1.05)
		slabPts[i] = [2]float64{sx, sz}
	}
	stone.addExtrudedPoly(slabPts, 0.86, 1.10)
	// Chiseled upper altar lip bevel
	trim.addChamferedSlab(0, 1.09, 1.13, 0, 1.72, 0.82, 0.16)

	// Draped lichen-and-moss patches across slab corners and front edges.
	mossCoords := [][6]float64{
		{-0.76, 1.12, 0.28, 0.24, 0.055, 0.18},
		{0.74, 1.12, -0.24, 0.26, 0.05, 0.20},
		{-0.68, 1.00, 0.42, 0.16, 0.14, 0.06},
		{0.62, 1.02, 0.41, 0.18, 0.12, 0.06},
		{-0.22, 1.13, -0.34, 0.22, 0.04, 0.14},
	}
	for _, mc := range mossCoords {
		moss.addBoulder(mc[0], mc[1], mc[2], mc[3], mc[4], mc[5], 0.26, 5, 7, b.rng)
	}
	// Pale lichen crusts on top corners
	accent.addBoulder(-0.62, 1.14, -0.18, 0.14, 0.025, 0.11, 0.20, 4, 6, b.rng)
	accent.addBoulder(0.58, 1.14, 0.16, 0.13, 0.025, 0.10, 0.20, 4, 6, b.rng)

	// 4. Carved front relief / inlay panel with glowing emerald spiral rune carvings.
	// Recessed stone relief tablet on front face of mensa slab.
	carving.addBox(-0.46, 0.89, 0.42, 0.46, 1.08, 0.48)
	trim.addBox(-0.50, 0.87, 0.40, -0.46, 1.10, 0.49)
	trim.addBox(0.46, 0.87, 0.40, 0.50, 1.10, 0.49)

	// Glowing emerald spiral rune carvings (triple triskelion-inspired spirals) on front tablet.
	for _, cx := range []float64{-0.26, 0.0, 0.26} {
		cy := 0.985
		zFace := 0.485
		prevX, prevY := cx, cy
		for step := 1; step <= 18; step++ {
			t := float64(step) / 18.0
			ang := t * 3.5 * math.Pi
			rad := 0.012 + t*0.065
			nx := cx + rad*math.Cos(ang)
			ny := cy + rad*math.Sin(ang)
			glow1.addCylinderBetween(prevX, prevY, zFace, nx, ny, zFace, 0.008, 0.008, 6, true)
			prevX, prevY = nx, ny
		}
	}
	// Glowing emerald rune ring inlaid into the top of the mensa slab around the offering bowl.
	for i := 0; i < 16; i++ {
		a0 := float64(i) / 16.0 * 2 * math.Pi
		a1 := float64(i+1) / 16.0 * 2 * math.Pi
		if i%2 == 0 {
			glow1.addCylinderBetween(
				0.34*math.Cos(a0), 1.135, 0.28*math.Sin(a0),
				0.34*math.Cos(a1), 1.135, 0.28*math.Sin(a1),
				0.011, 0.011, 6, true,
			)
		}
	}

	// 5. Ceremonial stone offering bowl with bronze rim & glowing spirit embers on center of slab.
	bowlProfile := [][2]float64{
		{0.11, 0.00},
		{0.13, 0.03},
		{0.10, 0.06},
		{0.19, 0.14},
		{0.22, 0.20},
		{0.20, 0.21},
		{0.16, 0.15},
		{0.08, 0.11},
	}
	vessel.addLathe(0.0, 1.13, 0.0, bowlProfile, 16, true, true)
	// Aged bronze ritual rim & decorative handles on offering bowl
	metal.addCylinder(0.0, 1.31, 1.345, 0.0, 0.218, 0.224, 16, false, false)
	for _, side := range []float64{-1, 1} {
		metal.addRotatedBox(side*0.23, 1.28, 0.0, 0.04, 0.07, 0.04, 0, 0, side*0.25)
	}
	// Glowing offering embers / forest spirit wisps inside bowl
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2 * math.Pi
		r := 0.06 + b.rng.rangeF(0, 0.04)
		glow2.addBoulder(r*math.Cos(ang), 1.29+b.rng.rangeF(0, 0.03), r*math.Sin(ang), 0.035, 0.025, 0.035, 0.2, 4, 6, b.rng)
	}
	glow2.addCrystal(0.0, 1.37, 0.0, 0.045, 0.09, 0.08, 0.4, -0.06, 6)

	// Carved ritual offering totems / bleached antler-like stones flanking the bowl
	for _, side := range []float64{-1, 1} {
		accent.addCylinderBetween(side*0.48, 1.13, -0.10, side*0.54, 1.32, -0.14, 0.028, 0.012, 8, true)
		accent.addCylinderBetween(side*0.51, 1.22, -0.12, side*0.44, 1.29, -0.06, 0.016, 0.008, 6, true)
	}

	// 6. Flanking carved standing stones (menhirs) rising at left & right rear of dais.
	for _, side := range []float64{-1, 1} {
		sx := side * 1.08
		sz := -0.30
		tiltZ := -side * (0.06 + b.rng.rangeF(0, 0.04))
		// Tapered menhir body
		stone.addRotatedBox(sx, 0.96, sz, 0.34, 1.66, 0.24, 0.04, side*0.18, tiltZ)
		// Pointed weathered monolith cap
		trim.addCrystal(sx-side*0.05, 1.68, sz+0.02, 0.16, 0.22, 0.04, side*0.18, tiltZ, 6)
		// Moss cap on menhir shoulder
		moss.addBoulder(sx+side*0.06, 1.48, sz+0.04, 0.14, 0.08, 0.12, 0.24, 5, 7, b.rng)
		// Glowing vertical rune line carved on the front face of each standing stone
		for k := 0; k < 4; k++ {
			ry := 0.62 + float64(k)*0.22
			glow1.addRotatedBox(sx-side*0.02, ry, sz+0.125, 0.024, 0.14, 0.018, 0.04, side*0.18, tiltZ)
			if k%2 == 0 {
				glow1.addRotatedBox(sx-side*0.02+side*0.045, ry+0.03, sz+0.125, 0.065, 0.020, 0.018, 0.04, side*0.18, tiltZ+side*0.45)
			}
		}
	}
}

// maltsBuildCathedral constructs a white Carrara marble & gilded-gold gothic cathedral high altar:
// - Three-stepped marble predella dais with gilded brass nosing
// - Four fluted marble columns supporting a molded Carrara marble mensa slab
// - Draped crimson-embroidered antependium cloth with gold bullion orphrey bands
// - Carved gothic bas-relief side panels, marble gradine shelf, golden chalice, altar cross, and 6 tall brass candlesticks
func maltsBuildCathedral(b *maltsBuilder) {
	marble := b.slots[maltsSlotStone]
	trim := b.slots[maltsSlotStoneTrim]
	cloth := b.slots[maltsSlotDetail]
	gold := b.slots[maltsSlotMetal]
	embroidery := b.slots[maltsSlotAccent]
	carving := b.slots[maltsSlotCarving]
	wax := b.slots[maltsSlotVessel]
	flameOuter := b.slots[maltsSlotGlowPrimary]
	flameCore := b.slots[maltsSlotGlowSecondary]

	// 1. Three-stepped Carrara marble predella dais grounded at y = 0.
	steps := [][4]float64{
		{2.80, 1.50, 0.00, 0.12},
		{2.48, 1.24, 0.12, 0.24},
		{2.18, 1.00, 0.24, 0.36},
	}
	for _, st := range steps {
		w, d, y0, y1 := st[0], st[1], st[2], st[3]
		marble.addBox(-w*0.5, y0, -d*0.5, w*0.5, y1, d*0.5)
		// Veined marble riser accent & gilded brass step nosing
		trim.addBox(-w*0.5+0.04, y1-0.015, -d*0.5+0.04, w*0.5-0.04, y1+0.004, d*0.5-0.04)
		gold.addBox(-w*0.5-0.006, y1-0.022, d*0.5-0.008, w*0.5+0.006, y1+0.005, d*0.5+0.010)
	}

	// 2. Column-supported marble altar base & core (y = 0.36 to 1.16).
	// Recessed solid marble core
	marble.addBox(-0.84, 0.36, -0.34, 0.84, 1.12, 0.30)
	// Base plinth molding
	trim.addBox(-0.96, 0.36, -0.42, 0.96, 0.46, 0.38)

	// Carved gothic arcade relief panels on front, left, and right sides.
	for _, sx := range []float64{-0.52, 0.0, 0.52} {
		carving.addBox(sx-0.18, 0.50, 0.30, sx+0.18, 1.02, 0.335)
		gold.addBox(sx-0.19, 0.50, 0.33, sx-0.16, 1.02, 0.345)
		gold.addBox(sx+0.16, 0.50, 0.33, sx+0.19, 1.02, 0.345)
	}
	for _, side := range []float64{-1, 1} {
		carving.addBox(side*0.84, 0.52, -0.22, side*0.875, 1.00, 0.18)
		gold.addBox(side*0.87, 0.52, -0.22, side*0.885, 1.00, -0.19)
		gold.addBox(side*0.87, 0.52, 0.15, side*0.885, 1.00, 0.18)
	}

	// Four classical corner marble columns with Attic bases & gilded capitals.
	colCoords := [][2]float64{
		{-0.88, 0.32}, {0.88, 0.32},
		{-0.88, -0.36}, {0.88, -0.36},
	}
	colProfile := [][2]float64{
		{0.088, 0.00}, {0.088, 0.04}, {0.068, 0.07},
		{0.062, 0.12}, {0.056, 0.58}, {0.064, 0.62},
		{0.084, 0.68}, {0.090, 0.72},
	}
	for _, cc := range colCoords {
		marble.addLathe(cc[0], 0.42, cc[1], colProfile, 12, true, true)
		gold.addCylinder(cc[0], 0.46, 0.49, cc[1], 0.074, 0.074, 12, false, false)
		gold.addCylinder(cc[0], 1.05, 1.08, cc[1], 0.078, 0.086, 12, false, false)
	}

	// 3. Heavy molded Carrara marble mensa slab (y = 1.12 to 1.24).
	trim.addBox(-1.02, 1.12, -0.44, 1.02, 1.17, 0.42)
	marble.addBox(-1.08, 1.17, -0.48, 1.08, 1.24, 0.46)
	gold.addBox(-1.085, 1.16, -0.485, 1.085, 1.182, 0.465)

	// Crisp white linen altar cloth top runner (using accent/embroidery slightly above mensa).
	embroidery.addBox(-1.06, 1.24, -0.44, 1.06, 1.255, 0.45)

	// 4. Draped crimson-embroidered antependium cloth hanging across front of mensa.
	cloth.addDrapedCloth(-0.82, 0.82, 0.48, 1.245, 0.475, 0.018, 0.016, 18, 8)
	// Gold bullion vertical orphrey bands and bottom embroidered fringe on antependium.
	for _, ox := range []float64{-0.74, -0.26, 0.26, 0.74} {
		embroidery.addBox(ox-0.028, 0.48, 0.486, ox+0.028, 1.24, 0.502)
	}
	embroidery.addBox(-0.82, 0.465, 0.472, 0.82, 0.515, 0.502)
	// Central embroidered golden cross emblem on the antependium front.
	gold.addBox(-0.025, 0.66, 0.492, 0.025, 1.06, 0.510)
	gold.addBox(-0.14, 0.88, 0.492, 0.14, 0.93, 0.510)

	// 5. Marble gradine (retable shelf) at rear of mensa for cross & 6 candlesticks.
	marble.addBox(-0.98, 1.255, -0.46, 0.98, 1.40, -0.24)
	trim.addBox(-1.02, 1.38, -0.48, 1.02, 1.42, -0.22)
	gold.addBox(-1.025, 1.39, -0.23, 1.025, 1.415, -0.215)

	// 6. Central golden altar cross rising from gradine (y = 1.42 to 2.15).
	crossBase := [][2]float64{
		{0.11, 0.00}, {0.10, 0.03}, {0.06, 0.07}, {0.035, 0.12},
	}
	gold.addLathe(0.0, 1.42, -0.34, crossBase, 12, true, true)
	gold.addBox(-0.028, 1.52, -0.365, 0.028, 2.14, -0.315)
	gold.addBox(-0.22, 1.88, -0.365, 0.22, 1.94, -0.315)
	// Cross trefoil finial accents
	embroidery.addBox(-0.042, 2.10, -0.372, 0.042, 2.15, -0.308)
	embroidery.addBox(-0.24, 1.868, -0.372, -0.19, 1.952, -0.308)
	embroidery.addBox(0.19, 1.868, -0.372, 0.24, 1.952, -0.308)

	// 7. Golden chalice & paten plate centered on the front mensa.
	gold.addCylinder(0.0, 1.255, 1.268, 0.12, 0.11, 0.115, 16, true, true)
	chaliceProfile := [][2]float64{
		{0.075, 0.00},
		{0.070, 0.015},
		{0.032, 0.045},
		{0.020, 0.085},
		{0.038, 0.115}, // central knop
		{0.020, 0.145},
		{0.068, 0.185},
		{0.084, 0.255}, // cup lip
		{0.076, 0.258},
		{0.056, 0.185},
	}
	gold.addLathe(0.0, 1.268, 0.12, chaliceProfile, 16, true, true)

	// 8. Six tall brass altar candlesticks (3 left, 3 right) with ivory wax candles & glowing flames.
	candleXs := []float64{-0.82, -0.58, -0.34, 0.34, 0.58, 0.82}
	stickProfile := [][2]float64{
		{0.068, 0.00},
		{0.062, 0.025},
		{0.028, 0.065},
		{0.018, 0.16},
		{0.030, 0.20},
		{0.018, 0.24},
		{0.022, 0.33},
		{0.058, 0.36}, // drip pan
		{0.045, 0.37},
	}
	flameProfile := [][2]float64{
		{0.006, 0.00},
		{0.018, 0.025},
		{0.014, 0.060},
		{0.002, 0.095},
	}
	coreProfile := [][2]float64{
		{0.004, 0.005},
		{0.010, 0.022},
		{0.002, 0.052},
	}
	for idx, cx := range candleXs {
		cz := -0.33
		// Subtle seeded height variation on beeswax candles
		waxH := 0.24 + b.rng.rangeF(-0.02, 0.025)
		if idx == 2 || idx == 3 {
			waxH += 0.03
		}
		gold.addLathe(cx, 1.42, cz, stickProfile, 12, true, true)
		wax.addCylinder(cx, 1.79, 1.79+waxH, cz, 0.022, 0.020, 10, true, true)
		// Glowing teardrop flame
		fy := 1.79 + waxH + 0.006
		flameOuter.addLathe(cx, fy, cz, flameProfile, 8, true, false)
		flameCore.addLathe(cx, fy+0.004, cz, coreProfile, 8, true, false)
	}
}

// maltsBuildObsidian constructs a dark volcanic obsidian sacrificial ritual altar:
// - Two-tier angular chamfered basalt & obsidian dais platform
// - Battered obsidian sacrificial mensa slab with horned corners & crimson glowing blood-channel grooves
// - Carved front glyph relief tablet with glowing crimson runoff channel
// - Four spiked wrought-iron corner braziers with coal beds & glowing ember cores
// - Floating double-terminated dark crystal shard with orbiting splinters & glowing inner core
func maltsBuildObsidian(b *maltsBuilder) {
	obsidian := b.slots[maltsSlotStone]
	basalt := b.slots[maltsSlotStoneTrim]
	iron := b.slots[maltsSlotDetail]
	metal := b.slots[maltsSlotMetal]
	crystal := b.slots[maltsSlotAccent]
	carving := b.slots[maltsSlotCarving]
	coals := b.slots[maltsSlotVessel]
	crimsonGlow := b.slots[maltsSlotGlowPrimary]
	shardGlow := b.slots[maltsSlotGlowSecondary]

	// 1. Two-tier angular chamfered volcanic dais platform grounded at y = 0.
	basalt.addChamferedSlab(0, 0.00, 0.16, 0, 2.70, 1.65, 0.34)
	obsidian.addChamferedSlab(0, 0.16, 0.30, 0, 2.16, 1.26, 0.28)
	// Recessed crimson ritual perimeter channel on upper dais edge
	crimsonGlow.addBox(-0.88, 0.295, 0.56, 0.88, 0.312, 0.59)
	crimsonGlow.addBox(-0.88, 0.295, -0.59, 0.88, 0.312, -0.56)

	// 2. Angular battered obsidian pedestal core & buttresses (y = 0.30 to 1.04).
	obsidian.addTaperedBox(0, 0.30, 1.04, 0, 1.56, 0.84, 1.24, 0.66)
	// Four angular basalt corner buttress fins
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			basalt.addRotatedBox(sx*0.72, 0.62, sz*0.36, 0.20, 0.68, 0.22, sz*0.18, sx*sz*0.45, -sx*0.22)
			// Forged iron clamp straps
			metal.addRotatedBox(sx*0.74, 0.58, sz*0.37, 0.23, 0.07, 0.25, sz*0.18, sx*sz*0.45, -sx*0.22)
		}
	}

	// 3. Cantilevered angular obsidian sacrificial mensa slab (y = 1.02 to 1.22).
	obsidian.addTaperedBox(0, 1.02, 1.20, 0, 1.66, 0.88, 1.96, 1.04)
	// Sharp horned obsidian corner blades rising slightly at the 4 corners of the slab
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			obsidian.addCrystal(sx*0.96, 1.26, sz*0.48, 0.08, 0.22, sz*0.35, 0, -sx*0.38, 5)
		}
	}

	// 4. Recessed crimson glowing blood-channel grooves on top of mensa & central basin.
	// Central recessed basin rim
	basalt.addCylinder(0, 1.19, 1.23, 0, 0.30, 0.26, 8, false, true)
	crimsonGlow.addCylinder(0, 1.20, 1.236, 0, 0.22, 0.22, 8, false, true)
	// Longitudinal & transverse blood-channel grooves draining into central basin
	crimsonGlow.addBox(-0.84, 1.195, -0.022, 0.84, 1.214, 0.022)
	crimsonGlow.addBox(-0.022, 1.195, -0.42, 0.022, 1.214, 0.46)
	// Diagonal corner blood channels
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			crimsonGlow.addCylinderBetween(
				sx*0.20, 1.208, sz*0.14,
				sx*0.76, 1.208, sz*0.36,
				0.014, 0.012, 6, true,
			)
		}
	}

	// 5. Carved front glyph relief tablet with cascading crimson blood groove.
	carving.addRotatedBox(0, 0.68, 0.41, 0.82, 0.56, 0.07, -0.14, 0, 0)
	metal.addRotatedBox(-0.43, 0.68, 0.41, 0.05, 0.60, 0.09, -0.14, 0, 0)
	metal.addRotatedBox(0.43, 0.68, 0.41, 0.05, 0.60, 0.09, -0.14, 0, 0)
	// Vertical cascading crimson groove & geometric rune chevron on front tablet
	crimsonGlow.addCylinderBetween(0, 1.18, 0.46, 0, 0.36, 0.46, 0.018, 0.014, 6, true)
	for _, sy := range []float64{0.82, 0.64} {
		crimsonGlow.addCylinderBetween(-0.24, sy+0.06, 0.44, 0.0, sy-0.05, 0.46, 0.012, 0.012, 6, true)
		crimsonGlow.addCylinderBetween(0.24, sy+0.06, 0.44, 0.0, sy-0.05, 0.46, 0.012, 0.012, 6, true)
	}

	// 6. Four spiked wrought-iron corner braziers on the dais corners.
	brazierCoords := [][2]float64{
		{-1.12, 0.58}, {1.12, 0.58},
		{-1.12, -0.58}, {1.12, -0.58},
	}
	for _, bc := range brazierCoords {
		bx, bz := bc[0], bc[1]
		// Tripod wrought-iron legs grounded on lower dais (y = 0.16 to 1.08)
		for k := 0; k < 3; k++ {
			ang := float64(k)/3.0*2*math.Pi + b.rng.rangeF(-0.08, 0.08)
			iron.addCylinderBetween(
				bx+0.16*math.Cos(ang), 0.16, bz+0.16*math.Sin(ang),
				bx+0.05*math.Cos(ang), 1.06, bz+0.05*math.Sin(ang),
				0.024, 0.018, 6, true,
			)
		}
		// Central iron post & ring
		iron.addCylinder(bx, 0.38, 1.06, bz, 0.030, 0.022, 8, true, true)
		metal.addCylinder(bx, 0.68, 0.72, bz, 0.11, 0.11, 8, false, false)

		// Flared iron fire-basket bowl
		basketProfile := [][2]float64{
			{0.05, 0.00},
			{0.15, 0.06},
			{0.20, 0.18},
			{0.18, 0.19},
			{0.13, 0.08},
		}
		iron.addLathe(bx, 1.04, bz, basketProfile, 8, true, true)
		// Spiked iron crown around brazier rim
		for k := 0; k < 6; k++ {
			ang := float64(k) / 6.0 * 2 * math.Pi
			sx := bx + 0.19*math.Cos(ang)
			sz := bz + 0.19*math.Sin(ang)
			metal.addCylinderBetween(sx, 1.20, sz, bx+0.23*math.Cos(ang), 1.34, bz+0.23*math.Sin(ang), 0.016, 0.003, 5, true)
		}
		// Charred coal mound & glowing brazier embers
		coals.addBoulder(bx, 1.19, bz, 0.15, 0.06, 0.15, 0.25, 4, 6, b.rng)
		crimsonGlow.addBoulder(bx, 1.24, bz, 0.11, 0.06, 0.11, 0.28, 4, 6, b.rng)
		shardGlow.addCrystal(bx, 1.34, bz, 0.055, 0.12, b.rng.rangeF(-0.1, 0.1), b.rng.rangeF(0, 3.14), b.rng.rangeF(-0.1, 0.1), 5)
	}

	// 7. Floating dark crystal shard levitating above the central altar basin (y = 1.48 to 2.24).
	tiltX := b.rng.rangeF(-0.08, 0.08)
	tiltZ := b.rng.rangeF(-0.08, 0.08)
	crystal.addCrystal(0, 1.84, 0, 0.16, 0.40, tiltX, 0.35, tiltZ, 6)
	// Inner glowing shard core ribs peeking along the crystal facets
	shardGlow.addCrystal(0, 1.84, 0, 0.166, 0.20, tiltX, 0.87, tiltZ, 6)
	// Orbiting dark crystal splinters
	for i := 0; i < 4; i++ {
		ang := float64(i)/4.0*2*math.Pi + 0.4
		ox := 0.34 * math.Cos(ang)
		oz := 0.26 * math.Sin(ang)
		oy := 1.66 + float64(i%2)*0.18 + b.rng.rangeF(-0.04, 0.04)
		crystal.addCrystal(ox, oy, oz, 0.042, 0.12, 0.25*math.Sin(ang), ang, -0.25*math.Cos(ang), 5)
	}
}

func maltsMaterials(style string, lit bool) [maltsSlotCount]scenemodel.Material {
	var mats [maltsSlotCount]scenemodel.Material

	switch style {
	case "cathedral":
		mats[maltsSlotStone] = scenemodel.Material{
			Name:      "altar_carrara_marble",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.89, Z: 0.86, W: 1},
			Roughness: 0.28,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotStoneTrim] = scenemodel.Material{
			Name:      "altar_veined_travertine",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.74, Z: 0.68, W: 1},
			Roughness: 0.38,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotDetail] = scenemodel.Material{
			Name:        "altar_crimson_antependium",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.48, Y: 0.05, Z: 0.08, W: 1},
			Roughness:   0.84,
			Metallic:    0.0,
			AlphaMode:   render3d.AlphaOpaque,
		}
		mats[maltsSlotMetal] = scenemodel.Material{
			Name:      "altar_gilded_gold",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.71, Z: 0.24, W: 1},
			Roughness: 0.20,
			Metallic:  0.94,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotAccent] = scenemodel.Material{
			Name:      "altar_gold_linen_trim",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.88, Z: 0.74, W: 1},
			Roughness: 0.62,
			Metallic:  0.18,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotCarving] = scenemodel.Material{
			Name:      "altar_marble_relief",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.80, Z: 0.75, W: 1},
			Roughness: 0.42,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotVessel] = scenemodel.Material{
			Name:      "altar_beeswax_candles",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.90, Z: 0.78, W: 1},
			Roughness: 0.52,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			mats[maltsSlotGlowPrimary] = scenemodel.Material{
				Name:      "altar_candle_flame",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.20, W: 1},
				Emissive:  math3d.Vec3{X: 1.0, Y: 0.64, Z: 0.14},
				Roughness: 0.15,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[maltsSlotGlowSecondary] = scenemodel.Material{
				Name:      "altar_candle_core",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.82, W: 1},
				Emissive:  math3d.Vec3{X: 1.0, Y: 0.92, Z: 0.68},
				Roughness: 0.10,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		} else {
			mats[maltsSlotGlowPrimary] = scenemodel.Material{
				Name:      "altar_candle_wick",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.10, W: 1},
				Roughness: 0.90,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[maltsSlotGlowSecondary] = scenemodel.Material{
				Name:      "altar_candle_wick_tip",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.18, Z: 0.15, W: 1},
				Roughness: 0.88,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		}

	case "obsidian":
		mats[maltsSlotStone] = scenemodel.Material{
			Name:      "altar_volcanic_obsidian",
			BaseColor: math3d.Vec4{X: 0.06, Y: 0.05, Z: 0.08, W: 1},
			Roughness: 0.18,
			Metallic:  0.12,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotStoneTrim] = scenemodel.Material{
			Name:      "altar_charcoal_basalt",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.15, W: 1},
			Roughness: 0.82,
			Metallic:  0.04,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotDetail] = scenemodel.Material{
			Name:      "altar_wrought_iron",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1},
			Roughness: 0.52,
			Metallic:  0.86,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotMetal] = scenemodel.Material{
			Name:      "altar_spiked_steel",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.24, Z: 0.28, W: 1},
			Roughness: 0.36,
			Metallic:  0.90,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotAccent] = scenemodel.Material{
			Name:      "altar_dark_crystal",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.06, Z: 0.24, W: 1},
			Roughness: 0.12,
			Metallic:  0.15,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotCarving] = scenemodel.Material{
			Name:      "altar_etched_glyph_slate",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.09, Z: 0.12, W: 1},
			Roughness: 0.64,
			Metallic:  0.08,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotVessel] = scenemodel.Material{
			Name:      "altar_charred_coals",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.08, Z: 0.08, W: 1},
			Roughness: 0.94,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			mats[maltsSlotGlowPrimary] = scenemodel.Material{
				Name:      "altar_crimson_blood_glow",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.10, Z: 0.12, W: 1},
				Emissive:  math3d.Vec3{X: 0.96, Y: 0.10, Z: 0.08},
				Roughness: 0.16,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[maltsSlotGlowSecondary] = scenemodel.Material{
				Name:      "altar_brazier_ember_core",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.36, Z: 0.14, W: 1},
				Emissive:  math3d.Vec3{X: 1.0, Y: 0.30, Z: 0.10},
				Roughness: 0.14,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		} else {
			mats[maltsSlotGlowPrimary] = scenemodel.Material{
				Name:      "altar_dried_channel",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.06, Z: 0.06, W: 1},
				Roughness: 0.62,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[maltsSlotGlowSecondary] = scenemodel.Material{
				Name:      "altar_cold_ash",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.22, W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		}

	default: // druid
		mats[maltsSlotStone] = scenemodel.Material{
			Name:      "altar_weathered_granite",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.42, W: 1},
			Roughness: 0.86,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotStoneTrim] = scenemodel.Material{
			Name:      "altar_dark_river_stone",
			BaseColor: math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.28, W: 1},
			Roughness: 0.80,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotDetail] = scenemodel.Material{
			Name:      "altar_forest_moss",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.36, Z: 0.14, W: 1},
			Roughness: 0.92,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotMetal] = scenemodel.Material{
			Name:      "altar_aged_bronze",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.38, Z: 0.22, W: 1},
			Roughness: 0.42,
			Metallic:  0.82,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotAccent] = scenemodel.Material{
			Name:      "altar_lichen_bone",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.62, W: 1},
			Roughness: 0.78,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotCarving] = scenemodel.Material{
			Name:      "altar_carved_rune_slate",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.33, W: 1},
			Roughness: 0.84,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		mats[maltsSlotVessel] = scenemodel.Material{
			Name:      "altar_offering_bowl_stone",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.35, Z: 0.32, W: 1},
			Roughness: 0.74,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			mats[maltsSlotGlowPrimary] = scenemodel.Material{
				Name:      "altar_emerald_rune_glow",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.94, Z: 0.48, W: 1},
				Emissive:  math3d.Vec3{X: 0.12, Y: 0.90, Z: 0.42},
				Roughness: 0.14,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[maltsSlotGlowSecondary] = scenemodel.Material{
				Name:      "altar_spirit_ember_glow",
				BaseColor: math3d.Vec4{X: 0.38, Y: 0.96, Z: 0.78, W: 1},
				Emissive:  math3d.Vec3{X: 0.24, Y: 0.86, Z: 0.68},
				Roughness: 0.16,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		} else {
			mats[maltsSlotGlowPrimary] = scenemodel.Material{
				Name:      "altar_dormant_rune_inlay",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.32, Z: 0.24, W: 1},
				Roughness: 0.64,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
			mats[maltsSlotGlowSecondary] = scenemodel.Material{
				Name:      "altar_dried_herbs",
				BaseColor: math3d.Vec4{X: 0.26, Y: 0.34, Z: 0.22, W: 1},
				Roughness: 0.88,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			}
		}
	}

	return mats
}

func maltsBuildScene(opts maltsOptions) (*scenemodel.Built, maltsReport, error) {
	defW, defD, defH := maltsDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW == 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD == 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH == 0 {
		targetH = defH
	}

	b := maltsNewBuilder(opts.Seed)
	switch opts.Style {
	case "cathedral":
		maltsBuildCathedral(b)
	case "obsidian":
		maltsBuildObsidian(b)
	default:
		maltsBuildDruid(b)
	}

	// Scale to requested dimensions (if different from style defaults) with inverse-transpose normal transform.
	sx := targetW / defW
	sy := targetH / defH
	sz := targetD / defD
	if math.Abs(sx-1) > 1e-6 || math.Abs(sy-1) > 1e-6 || math.Abs(sz-1) > 1e-6 {
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].X = float32(float64(sub.positions[i].X) * sx)
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) * sy)
				sub.positions[i].Z = float32(float64(sub.positions[i].Z) * sz)
				nx, ny, nz := maltsNormalize3(
					float64(sub.normals[i].X)/sx,
					float64(sub.normals[i].Y)/sy,
					float64(sub.normals[i].Z)/sz,
				)
				sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	// Ground mesh so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sub := range b.slots {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shiftY := float32(minY)
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	slotSpecs := maltsMaterials(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, maltsSlotCount)
	matNames := make([]string, 0, maltsSlotCount)
	for s := maltsSlot(0); s < maltsSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := slotSpecs[s]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("altar_stone")
	if err := root.AddChild(node); err != nil {
		return nil, maltsReport{}, fmt.Errorf("gen mesh altarstone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"altar_stone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "altar_stone",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := maltsReport{
		Style:     opts.Style,
		Width:     math.Round(targetW*1e4) / 1e4,
		Depth:     math.Round(targetD*1e4) / 1e4,
		Height:    math.Round(targetH*1e4) / 1e4,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: maltsCleanVec3(bMin),
		BoundsMax: maltsCleanVec3(bMax),
	}
	return built, rep, nil
}

func maltsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func maltsWriteGLB(outPath string, opts maltsOptions) (maltsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return maltsReport{}, errors.New("gen mesh altarstone: output path is required")
	}

	built, rep, err := maltsBuildScene(opts)
	if err != nil {
		return maltsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return maltsReport{}, fmt.Errorf("gen mesh altarstone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return maltsReport{}, fmt.Errorf("gen mesh altarstone: mkdir: %w", err)
	}
	if err := maltsWriteFileAtomic(outPath, glbBytes); err != nil {
		return maltsReport{}, fmt.Errorf("gen mesh altarstone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func maltsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshaltarstone-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
