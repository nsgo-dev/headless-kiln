package cmdb

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mabgStyleMedieval = "medieval"
	mabgStyleJapanese = "japanese"
	mabgStyleVenetian = "venetian"

	mabgDefaultStyle  = mabgStyleMedieval
	mabgDefaultWidth  = 10.0
	mabgDefaultDepth  = 3.2
	mabgDefaultHeight = 3.2
	mabgDefaultLamps  = true
	mabgDefaultSeed   = int64(1)

	mabgMinWidth  = 4.0
	mabgMaxWidth  = 30.0
	mabgMinDepth  = 1.2
	mabgMaxDepth  = 10.0
	mabgMinHeight = 1.2
	mabgMaxHeight = 10.0
)

type mabgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lamps  bool
	Seed   int64
}

type mabgReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lamps       bool       `json:"lamps"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mabgResult struct {
	clikit.Result
	mabgReport
}

// mabgStyleValues are the -style values of gen mesh bridge that build the footbridges kiln gen mesh archbridge built before it was merged into bridgearch and that into bridge, each naming the archbridge style it builds.
var mabgStyleValues = map[string]string{
	"medieval":         mabgStyleMedieval,
	"taiko-footbridge": mabgStyleJapanese,
	"venetian":         mabgStyleVenetian,
}

// mabgStyleNames lists mabgStyleValues in help order.
var mabgStyleNames = []string{"medieval", "taiko-footbridge", "venetian"}

// mabgArgs are the bridge flags the archbridge styles read.
type mabgArgs struct {
	style                 string
	length, width, height float64
	lit                   bool
	seed                  int64
	out                   string
	asJSON                bool
}

// mabgRun builds an archbridge style with its own builder: -length is its span, the old -width along X, -width its walkway breadth, the old -depth along Z, and -lit its -lamps, while -height and -seed keep their names, each taking archbridge's default when unset and its range when set.
func mabgRun(a *clikit.IO, set map[string]bool, v mabgArgs) error {
	for _, name := range []string{"arches", "material"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	width, depth, height := mabgDefaultWidth, mabgDefaultDepth, mabgDefaultHeight
	if set["length"] {
		width = v.length
	}
	if set["width"] {
		depth = v.width
	}
	if set["height"] {
		height = v.height
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mabgMinWidth || width > mabgMaxWidth {
		return clikit.Usagef("-length must be in [%.1f, %.1f] with -style %s, got %v", mabgMinWidth, mabgMaxWidth, v.style, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mabgMinDepth || depth > mabgMaxDepth {
		return clikit.Usagef("-width must be in [%.1f, %.1f] with -style %s, got %v", mabgMinDepth, mabgMaxDepth, v.style, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mabgMinHeight || height > mabgMaxHeight {
		return clikit.Usagef("-height must be in [%.1f, %.1f] with -style %s, got %v", mabgMinHeight, mabgMaxHeight, v.style, height)
	}
	lamps := mabgDefaultLamps
	if set["lit"] {
		lamps = v.lit
	}
	seed := mabgDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	opts := mabgOptions{
		Style:  mabgStyleValues[v.style],
		Width:  width,
		Depth:  depth,
		Height: height,
		Lamps:  lamps,
		Seed:   seed,
	}

	rep, err := mabgWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	rep.Style = v.style
	doc := mabgResult{
		Result:     clikit.Result{Version: clikit.JSONVersion, Command: "bridge"},
		mabgReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, width=%.2fm, height=%.2fm, lit=%t, mats=%d, verts=%d, tris=%d)\n",
			rep.Output, v.style, rep.Width, rep.Depth, rep.Height, rep.Lamps, len(rep.Materials), rep.Vertices, rep.Triangles)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mabgValidStyle(s string) bool {
	switch s {
	case mabgStyleMedieval, mabgStyleJapanese, mabgStyleVenetian:
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// Deterministic SplitMix64 PRNG
// ---------------------------------------------------------------------------

type mabgRNG struct {
	state uint64
}

func mabgNewRNG(seed int64) *mabgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mabgRNG{state: s}
}

func (r *mabgRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mabgRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mabgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Vector Math & Submesh Primitives
// ---------------------------------------------------------------------------

type mabgVec3 struct {
	x, y, z float64
}

func mabgV3(x, y, z float64) mabgVec3 { return mabgVec3{x, y, z} }

func (v mabgVec3) add(o mabgVec3) mabgVec3 { return mabgVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mabgVec3) sub(o mabgVec3) mabgVec3 { return mabgVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mabgVec3) mul(s float64) mabgVec3  { return mabgVec3{v.x * s, v.y * s, v.z * s} }
func (v mabgVec3) dot(o mabgVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mabgVec3) cross(o mabgVec3) mabgVec3 {
	return mabgVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mabgVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mabgVec3) norm() mabgVec3 {
	l := v.length()
	if l < 1e-12 {
		return mabgVec3{0, 1, 0}
	}
	return mabgVec3{v.x / l, v.y / l, v.z / l}
}
func (v mabgVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mabgMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mabgMesh) empty() bool { return len(m.idx) == 0 }

func (m *mabgMesh) addVert(p, n mabgVec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p.to32())
	m.nrm = append(m.nrm, n.norm().to32())
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mabgMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mabgMesh) addTriFlat(p0, p1, p2 mabgVec3) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-12 {
		return
	}
	n = n.norm()
	t := e1.norm()
	b := n.cross(t).norm()
	u0, v0 := p0.dot(t), p0.dot(b)
	u1, v1 := p1.dot(t), p1.dot(b)
	u2, v2 := p2.dot(t), p2.dot(b)
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v1)
	i2 := m.addVert(p2, n, u2, v2)
	m.addTri(i0, i1, i2)
}

func (m *mabgMesh) addQuadFlat(p0, p1, p2, p3 mabgVec3) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-12 {
		e2 = p3.sub(p0)
		n = e1.cross(e2)
		if n.length() < 1e-12 {
			return
		}
	}
	n = n.norm()
	t := e1
	if t.length() < 1e-12 {
		t = p3.sub(p0)
	}
	t = t.norm()
	b := n.cross(t).norm()
	i0 := m.addVert(p0, n, p0.dot(t), p0.dot(b))
	i1 := m.addVert(p1, n, p1.dot(t), p1.dot(b))
	i2 := m.addVert(p2, n, p2.dot(t), p2.dot(b))
	i3 := m.addVert(p3, n, p3.dot(t), p3.dot(b))
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mabgAddOrientedBox(m *mabgMesh, center, xAxis, yAxis, zAxis mabgVec3, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	ux := xAxis.norm()
	uy := yAxis.norm()
	uz := zAxis.norm()
	// Ensure right-handed basis so face winding stays outward.
	if ux.cross(uy).dot(uz) < 0 {
		uz = uz.mul(-1)
	}
	dx := ux.mul(hx)
	dy := uy.mul(hy)
	dz := uz.mul(hz)

	c000 := center.sub(dx).sub(dy).sub(dz)
	c100 := center.add(dx).sub(dy).sub(dz)
	c110 := center.add(dx).add(dy).sub(dz)
	c010 := center.sub(dx).add(dy).sub(dz)
	c001 := center.sub(dx).sub(dy).add(dz)
	c101 := center.add(dx).sub(dy).add(dz)
	c111 := center.add(dx).add(dy).add(dz)
	c011 := center.sub(dx).add(dy).add(dz)

	// +Z front
	m.addQuadFlat(c001, c101, c111, c011)
	// -Z back
	m.addQuadFlat(c100, c000, c010, c110)
	// +X right
	m.addQuadFlat(c101, c100, c110, c111)
	// -X left
	m.addQuadFlat(c000, c001, c011, c010)
	// +Y top
	m.addQuadFlat(c011, c111, c110, c010)
	// -Y bottom
	m.addQuadFlat(c000, c100, c101, c001)
}

func mabgAddBox(m *mabgMesh, center mabgVec3, hx, hy, hz float64) {
	mabgAddOrientedBox(m, center, mabgV3(1, 0, 0), mabgV3(0, 1, 0), mabgV3(0, 0, 1), hx, hy, hz)
}

// mabgAddExtrudedQuadStrip extrudes a ribbon between bottom/top XY profiles along Z in [z0, z1].
// bottomPts and topPts must have the same length >= 2 and run left-to-right (increasing X).
func mabgAddExtrudedStrip(m *mabgMesh, bottomPts, topPts [][2]float64, z0, z1 float64) {
	n := len(bottomPts)
	if n < 2 || len(topPts) != n || z1 <= z0+1e-6 {
		return
	}
	for i := 0; i < n-1; i++ {
		b0 := bottomPts[i]
		b1 := bottomPts[i+1]
		t0 := topPts[i]
		t1 := topPts[i+1]

		fB0 := mabgV3(b0[0], b0[1], z1)
		fB1 := mabgV3(b1[0], b1[1], z1)
		fT1 := mabgV3(t1[0], t1[1], z1)
		fT0 := mabgV3(t0[0], t0[1], z1)

		kB0 := mabgV3(b0[0], b0[1], z0)
		kB1 := mabgV3(b1[0], b1[1], z0)
		kT1 := mabgV3(t1[0], t1[1], z0)
		kT0 := mabgV3(t0[0], t0[1], z0)

		// Front (+Z) face
		m.addQuadFlat(fB0, fB1, fT1, fT0)
		// Back (-Z) face
		m.addQuadFlat(kB1, kB0, kT0, kT1)
		// Top surface
		m.addQuadFlat(fT0, fT1, kT1, kT0)
		// Bottom soffit surface
		m.addQuadFlat(kB0, kB1, fB1, fB0)
	}
	// Left end cap (-X)
	{
		b0, t0 := bottomPts[0], topPts[0]
		m.addQuadFlat(
			mabgV3(b0[0], b0[1], z0),
			mabgV3(b0[0], b0[1], z1),
			mabgV3(t0[0], t0[1], z1),
			mabgV3(t0[0], t0[1], z0),
		)
	}
	// Right end cap (+X)
	{
		b1, t1 := bottomPts[n-1], topPts[n-1]
		m.addQuadFlat(
			mabgV3(b1[0], b1[1], z1),
			mabgV3(b1[0], b1[1], z0),
			mabgV3(t1[0], t1[1], z0),
			mabgV3(t1[0], t1[1], z1),
		)
	}
}

// mabgAddCutwaterPrism builds a pointed triangular prow projecting from zBase to zTip along Z.
func mabgAddCutwaterPrism(m *mabgMesh, cx, halfW, y0, y1, zBase, zTip float64, capHeight float64) {
	if y1 <= y0+1e-6 || halfW <= 1e-6 {
		return
	}
	// Base triangle in XZ: left (cx-halfW, zBase), right (cx+halfW, zBase), tip (cx, zTip)
	pL0 := mabgV3(cx-halfW, y0, zBase)
	pR0 := mabgV3(cx+halfW, y0, zBase)
	pT0 := mabgV3(cx, y0, zTip)

	pL1 := mabgV3(cx-halfW, y1, zBase)
	pR1 := mabgV3(cx+halfW, y1, zBase)
	pT1 := mabgV3(cx, y1, zTip)

	if zTip > zBase {
		// Pointing toward +Z
		m.addQuadFlat(pL0, pT0, pT1, pL1)
		m.addQuadFlat(pT0, pR0, pR1, pT1)
		m.addQuadFlat(pR0, pL0, pL1, pR1)
		m.addTriFlat(pL0, pR0, pT0)
		if capHeight > 1e-4 {
			apex := mabgV3(cx, y1+capHeight, zBase)
			m.addTriFlat(pL1, pT1, apex)
			m.addTriFlat(pT1, pR1, apex)
			m.addTriFlat(pR1, pL1, apex)
		} else {
			m.addTriFlat(pL1, pT1, pR1)
		}
	} else {
		// Pointing toward -Z
		m.addQuadFlat(pR0, pT0, pT1, pR1)
		m.addQuadFlat(pT0, pL0, pL1, pT1)
		m.addQuadFlat(pL0, pR0, pR1, pL1)
		m.addTriFlat(pR0, pL0, pT0)
		if capHeight > 1e-4 {
			apex := mabgV3(cx, y1+capHeight, zBase)
			m.addTriFlat(pR1, pT1, apex)
			m.addTriFlat(pT1, pL1, apex)
			m.addTriFlat(pL1, pR1, apex)
		} else {
			m.addTriFlat(pR1, pT1, pL1)
		}
	}
}

// mabgAddLathe revolves a (radius, y) profile around the vertical axis at (cx, cz).
func mabgAddLathe(m *mabgMesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Precompute vertical profile normals in (dr, dy).
	pNrm := make([][2]float64, rings)
	for i := 0; i < rings; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == rings-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for ascending profile is (dy, -dr).
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-12 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		pNrm[i] = [2]float64{nr, ny}
	}

	grid := make([][]uint32, rings)
	for i := 0; i < rings; i++ {
		r := math.Max(profile[i][0], 0.0005)
		y := profile[i][1]
		vCoord := float64(i) / float64(rings-1)
		grid[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mabgV3(cx+r*ca, y, cz+r*sa)
			n := mabgV3(pNrm[i][0]*ca, pNrm[i][1], pNrm[i][0]*sa)
			grid[i][s] = m.addVert(p, n, uCoord, vCoord)
		}
	}

	for i := 0; i < rings-1; i++ {
		for s := 0; s < segs; s++ {
			a := grid[i][s]
			b := grid[i][s+1]
			c := grid[i+1][s+1]
			d := grid[i+1][s]
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}

	// Bottom cap if open
	if profile[0][0] > 0.002 {
		center := m.addVert(mabgV3(cx, profile[0][1], cz), mabgV3(0, -1, 0), 0.5, 0.5)
		ringIdx := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mabgV3(cx+profile[0][0]*ca, profile[0][1], cz+profile[0][0]*sa)
			ringIdx[s] = m.addVert(p, mabgV3(0, -1, 0), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ringIdx[s], ringIdx[s+1])
		}
	}
	// Top cap if open
	last := rings - 1
	if profile[last][0] > 0.002 {
		center := m.addVert(mabgV3(cx, profile[last][1], cz), mabgV3(0, 1, 0), 0.5, 0.5)
		ringIdx := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mabgV3(cx+profile[last][0]*ca, profile[last][1], cz+profile[last][0]*sa)
			ringIdx[s] = m.addVert(p, mabgV3(0, 1, 0), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ringIdx[s+1], ringIdx[s])
		}
	}
}

// mabgAddTube builds a tapered cylinder from p0 to p1 with radii r0 and r1.
func mabgAddTube(m *mabgMesh, p0, p1 mabgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := axis.norm()
	ref := mabgV3(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mabgV3(1, 0, 0)
	}
	uAxis := ref.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		uCoord := float64(s) / float64(segs)
		ang := uCoord * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		slope := (r0 - r1) / length
		nrm := radial.add(dir.mul(slope)).norm()
		ring0[s] = m.addVert(p0.add(radial.mul(r0)), nrm, uCoord, 0)
		ring1[s] = m.addVert(p1.add(radial.mul(r1)), nrm, uCoord, length)
	}
	for s := 0; s < segs; s++ {
		m.addTri(ring0[s], ring0[s+1], ring1[s+1])
		m.addTri(ring0[s], ring1[s+1], ring1[s])
	}
	if cap0 && r0 > 1e-5 {
		nCap := dir.mul(-1)
		c := m.addVert(p0, nCap, 0.5, 0.5)
		cr := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.mul(ca).add(vAxis.mul(sa))
			cr[s] = m.addVert(p0.add(radial.mul(r0)), nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(c, cr[s+1], cr[s])
		}
	}
	if cap1 && r1 > 1e-5 {
		nCap := dir
		c := m.addVert(p1, nCap, 0.5, 0.5)
		cr := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.mul(ca).add(vAxis.mul(sa))
			cr[s] = m.addVert(p1.add(radial.mul(r1)), nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(c, cr[s], cr[s+1])
		}
	}
}

func mabgAddSphere(m *mabgMesh, center mabgVec3, r float64, rings, segs int) {
	if r <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			n := mabgV3(nx, ny, nz)
			p := center.add(n.mul(r))
			grid[i][s] = m.addVert(p, n, u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for s := 0; s < segs; s++ {
			a := grid[i][s]
			b := grid[i+1][s]
			c := grid[i+1][s+1]
			d := grid[i][s+1]
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Material Palette & Buffers
// ---------------------------------------------------------------------------

type mabgMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

type mabgBuffers struct {
	granite   mabgMesh
	cobble    mabgMesh
	vermilion mabgMesh
	timber    mabgMesh
	brass     mabgMesh
	marble    mabgMesh
	iron      mabgMesh
	glow      mabgMesh
}

func mabgSRGBToLinear(r, g, b float64) math3d.Vec4 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(r), Y: conv(g), Z: conv(b), W: 1}
}

type mabgSlot struct {
	mesh *mabgMesh
	spec mabgMatSpec
}

func mabgSlots(bufs *mabgBuffers) []mabgSlot {
	return []mabgSlot{
		{
			mesh: &bufs.granite,
			spec: mabgMatSpec{
				name:      "ashlar_granite",
				color:     mabgSRGBToLinear(0.56, 0.54, 0.50),
				roughness: 0.86,
				metallic:  0.0,
			},
		},
		{
			mesh: &bufs.cobble,
			spec: mabgMatSpec{
				name:      "cobbled_paving",
				color:     mabgSRGBToLinear(0.36, 0.34, 0.32),
				roughness: 0.88,
				metallic:  0.0,
			},
		},
		{
			mesh: &bufs.vermilion,
			spec: mabgMatSpec{
				name:      "vermilion_lacquer",
				color:     mabgSRGBToLinear(0.76, 0.14, 0.08),
				roughness: 0.28,
				metallic:  0.04,
			},
		},
		{
			mesh: &bufs.timber,
			spec: mabgMatSpec{
				name:      "aged_timber",
				color:     mabgSRGBToLinear(0.52, 0.36, 0.22),
				roughness: 0.74,
				metallic:  0.0,
			},
		},
		{
			mesh: &bufs.brass,
			spec: mabgMatSpec{
				name:      "burnished_brass",
				color:     mabgSRGBToLinear(0.84, 0.66, 0.26),
				roughness: 0.22,
				metallic:  0.92,
			},
		},
		{
			mesh: &bufs.marble,
			spec: mabgMatSpec{
				name:      "carrara_marble",
				color:     mabgSRGBToLinear(0.90, 0.89, 0.85),
				roughness: 0.34,
				metallic:  0.0,
			},
		},
		{
			mesh: &bufs.iron,
			spec: mabgMatSpec{
				name:      "forged_iron",
				color:     mabgSRGBToLinear(0.16, 0.17, 0.19),
				roughness: 0.44,
				metallic:  0.86,
			},
		},
		{
			mesh: &bufs.glow,
			spec: mabgMatSpec{
				name:      "lantern_glow",
				color:     mabgSRGBToLinear(1.0, 0.84, 0.46),
				roughness: 0.16,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.4, Y: 1.55, Z: 0.55},
			},
		},
	}
}

// ---------------------------------------------------------------------------
// Style 1: Medieval Cobblestone Humped Stone Arch Bridge
// ---------------------------------------------------------------------------

func mabgBuildMedieval(bufs *mabgBuffers, opts mabgOptions, rng *mabgRNG) {
	halfW := opts.Width * 0.5
	halfD := opts.Depth * 0.5
	H := opts.Height

	// Arch opening spans central 56% of total bridge width.
	archHalf := halfW * 0.56
	springY := math.Max(0.22, H*0.18)
	archCrownY := math.Max(springY+0.6, H*0.76)
	archRise := archCrownY - springY

	// Humpback roadbed deck profile: smoothly rises from low approaches to crown.
	deckEndY := math.Max(0.28, H*0.16)
	deckCrownY := H
	deckY := func(x float64) float64 {
		t := math.Min(1.0, math.Abs(x)/halfW)
		// Smooth raised cosine humpback profile.
		return deckEndY + (deckCrownY-deckEndY)*0.5*(1.0+math.Cos(math.Pi*t))
	}

	// Semicircular/elliptical arch intrados for |x| <= archHalf.
	archY := func(x float64) float64 {
		u := x / archHalf
		if math.Abs(u) >= 1.0 {
			return 0.0
		}
		return springY + archRise*math.Sqrt(math.Max(0, 1.0-u*u))
	}

	// 1. Vaulted arch barrel & spandrel masonry across the full width.
	const segs = 36
	spandrelBot := make([][2]float64, segs+1)
	spandrelTop := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := -halfW + t*opts.Width
		by := 0.0
		if math.Abs(x) < archHalf {
			by = archY(x)
		}
		ty := deckY(x)
		spandrelBot[i] = [2]float64{x, by}
		spandrelTop[i] = [2]float64{x, ty}
	}
	mabgAddExtrudedStrip(&bufs.granite, spandrelBot, spandrelTop, -halfD, +halfD)

	// 2. Cutwater abutment piers flanking the arch with pointed triangular prows.
	pierW := math.Min(halfW-archHalf, math.Max(0.7, opts.Width*0.14))
	pierHalfW := pierW * 0.5
	prowLen := math.Max(0.45, opts.Depth*0.26)
	for _, side := range []float64{-1.0, 1.0} {
		px := side * (archHalf + pierHalfW*0.85)
		pierTop := deckY(px) - 0.05
		// Slightly proud pier buttress cheeks
		mabgAddBox(&bufs.granite, mabgV3(px, pierTop*0.5, 0), pierHalfW*1.04, pierTop*0.5, halfD+0.08)
		// Pointed cutwater prows projecting upstream (+Z) and downstream (-Z)
		cutH := math.Min(pierTop*0.72, springY+archRise*0.42)
		capH := math.Max(0.22, prowLen*0.42)
		mabgAddCutwaterPrism(&bufs.granite, px, pierHalfW*0.92, 0, cutH, halfD+0.06, halfD+0.06+prowLen, capH)
		mabgAddCutwaterPrism(&bufs.granite, px, pierHalfW*0.92, 0, cutH, -(halfD + 0.06), -(halfD + 0.06 + prowLen), capH)
	}

	// 3. Radial voussoir arch ring & proud keystone on both facades (+Z and -Z).
	const voussoirCount = 19
	ringThick := math.Max(0.24, H*0.095)
	ringDepth := 0.14
	for i := 0; i < voussoirCount; i++ {
		a0 := math.Pi * float64(i) / float64(voussoirCount)
		a1 := math.Pi * float64(i+1) / float64(voussoirCount)
		amid := 0.5 * (a0 + a1)
		isKeystone := i == voussoirCount/2

		vx := -archHalf * math.Cos(amid)
		vy := springY + archRise*math.Sin(amid)

		// Tangent along arch ellipse
		tx := archHalf * math.Sin(amid)
		ty := archRise * math.Cos(amid)
		tanVec := mabgV3(tx, ty, 0).norm()
		radVec := mabgV3(-tanVec.y, tanVec.x, 0).norm()
		if radVec.y < 0 {
			radVec = radVec.mul(-1)
		}

		// Arc chord width of this voussoir
		x0 := -archHalf * math.Cos(a0)
		y0 := springY + archRise*math.Sin(a0)
		x1 := -archHalf * math.Cos(a1)
		y1 := springY + archRise*math.Sin(a1)
		chord := math.Hypot(x1-x0, y1-y0)

		thick := ringThick
		protrude := 0.055 + rng.rangeF(-0.008, 0.012)
		if isKeystone {
			thick *= 1.38
			protrude += 0.045
		}
		center := mabgV3(vx, vy, 0).add(radVec.mul(thick * 0.44))
		for _, zSign := range []float64{-1.0, 1.0} {
			c := mabgV3(center.x, center.y, zSign*(halfD+protrude-ringDepth*0.35))
			mabgAddOrientedBox(&bufs.granite, c, tanVec, radVec, mabgV3(0, 0, 1), chord*0.48, thick*0.5, ringDepth*0.5)
		}
	}

	// 4. Cobbled curved roadbed & individual relief cobblestones.
	parapetThick := math.Max(0.24, opts.Depth*0.095)
	roadHalfD := halfD - parapetThick
	roadBot := make([][2]float64, segs+1)
	roadTop := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := -halfW + t*opts.Width
		y := deckY(x)
		roadBot[i] = [2]float64{x, y - 0.02}
		roadTop[i] = [2]float64{x, y + 0.055}
	}
	mabgAddExtrudedStrip(&bufs.cobble, roadBot, roadTop, -roadHalfD, +roadHalfD)

	// Cobblestone courses across the roadbed for crisp silhouette and surface relief.
	cobbleRows := int(math.Max(14, math.Round(opts.Width*2.4)))
	cobbleCols := int(math.Max(4, math.Round((roadHalfD*2.0)*2.2)))
	stepX := opts.Width / float64(cobbleRows)
	stepZ := (roadHalfD * 2.0) / float64(cobbleCols)
	for r := 0; r < cobbleRows; r++ {
		xc := -halfW + (float64(r)+0.5)*stepX
		yc := deckY(xc) + 0.055
		// Slope tangent
		dx := 0.05
		slope := (deckY(xc+dx) - deckY(xc-dx)) / (2 * dx)
		xAxis := mabgV3(1, slope, 0).norm()
		yAxis := mabgV3(-slope, 1, 0).norm()
		zOffset := 0.0
		if r%2 == 1 {
			zOffset = stepZ * 0.28
		}
		for c := 0; c < cobbleCols; c++ {
			zc := -roadHalfD + (float64(c)+0.5)*stepZ + zOffset
			if math.Abs(zc) > roadHalfD-stepZ*0.35 {
				continue
			}
			ch := 0.018 + rng.rangeF(0.0, 0.016)
			cw := stepX * rng.rangeF(0.36, 0.44)
			cd := stepZ * rng.rangeF(0.34, 0.43)
			pos := mabgV3(xc, yc, zc).add(yAxis.mul(ch * 0.5))
			mabgAddOrientedBox(&bufs.cobble, pos, xAxis, yAxis, mabgV3(0, 0, 1), cw, ch*0.5, cd)
		}
	}

	// 5. Mortared ashlar parapet walls with beveled coping capstones & terminal piers.
	parapetH := math.Max(0.72, math.Min(1.05, H*0.28))
	parapetBot := make([][2]float64, segs+1)
	parapetTop := make([][2]float64, segs+1)
	capBot := make([][2]float64, segs+1)
	capTop := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := -halfW + t*opts.Width
		y := deckY(x)
		parapetBot[i] = [2]float64{x, y - 0.04}
		parapetTop[i] = [2]float64{x, y + parapetH}
		capBot[i] = [2]float64{x, y + parapetH}
		capTop[i] = [2]float64{x, y + parapetH + 0.11}
	}
	for _, zSign := range []float64{-1.0, 1.0} {
		zInner := zSign * (halfD - parapetThick)
		zOuter := zSign * halfD
		zMin, zMax := math.Min(zInner, zOuter), math.Max(zInner, zOuter)
		mabgAddExtrudedStrip(&bufs.granite, parapetBot, parapetTop, zMin, zMax)
		// Overhanging beveled coping capstones
		mabgAddExtrudedStrip(&bufs.granite, capBot, capTop, zMin-0.045, zMax+0.045)
	}

	// Four sturdy terminal stone bridgehead piers & optional forged-iron lantern posts.
	pierSize := parapetThick * 1.45
	for _, xSign := range []float64{-1.0, 1.0} {
		px := xSign * (halfW - pierSize*0.5)
		baseY := deckY(px)
		pierTopY := baseY + parapetH + 0.24
		for _, zSign := range []float64{-1.0, 1.0} {
			pz := zSign * (halfD - parapetThick*0.5)
			// Pier shaft + stepped stone cap
			mabgAddBox(&bufs.granite, mabgV3(px, (baseY+pierTopY)*0.5, pz), pierSize*0.5, (pierTopY-baseY)*0.5, pierSize*0.5)
			mabgAddBox(&bufs.granite, mabgV3(px, pierTopY+0.05, pz), pierSize*0.58, 0.05, pierSize*0.58)
			if opts.Lamps {
				mabgAddMedievalLantern(bufs, px, pierTopY+0.10, pz, xSign)
			}
		}
	}
}

func mabgAddMedievalLantern(bufs *mabgBuffers, x, baseY, z, xSign float64) {
	// Cast-iron base plate
	mabgAddBox(&bufs.iron, mabgV3(x, baseY+0.025, z), 0.12, 0.025, 0.12)
	// Tapered wrought-iron post
	postTop := baseY + 1.08
	mabgAddTube(&bufs.iron, mabgV3(x, baseY+0.05, z), mabgV3(x, postTop, z), 0.042, 0.028, 8, true, true)
	// Collar ring
	mabgAddLathe(&bufs.iron, x, z, [][2]float64{
		{0.055, baseY + 0.12},
		{0.072, baseY + 0.16},
		{0.042, baseY + 0.22},
	}, 8)
	// Decorative side scroll bracket pointing inward toward bridge center
	inDir := -xSign
	mabgAddTube(&bufs.iron, mabgV3(x, postTop-0.28, z), mabgV3(x+inDir*0.14, postTop-0.12, z), 0.012, 0.012, 6, true, true)
	mabgAddTube(&bufs.iron, mabgV3(x+inDir*0.14, postTop-0.12, z), mabgV3(x, postTop-0.04, z), 0.012, 0.012, 6, true, true)

	// Hexagonal lantern cage base & roof
	cageBot := postTop
	cageTop := postTop + 0.32
	mabgAddLathe(&bufs.iron, x, z, [][2]float64{
		{0.05, cageBot},
		{0.11, cageBot + 0.04},
		{0.11, cageBot + 0.06},
	}, 6)
	// 6 vertical iron cage bars
	for k := 0; k < 6; k++ {
		ang := float64(k) * math.Pi / 3.0
		bx := x + 0.105*math.Cos(ang)
		bz := z + 0.105*math.Sin(ang)
		mabgAddTube(&bufs.iron, mabgV3(bx, cageBot+0.04, bz), mabgV3(bx, cageTop, bz), 0.008, 0.008, 5, false, false)
	}
	// Glowing amber glass lantern core
	mabgAddLathe(&bufs.glow, x, z, [][2]float64{
		{0.072, cageBot + 0.05},
		{0.088, cageBot + 0.17},
		{0.082, cageTop - 0.01},
	}, 8)
	// Pyramidal iron roof hood + brass finial tip
	mabgAddLathe(&bufs.iron, x, z, [][2]float64{
		{0.155, cageTop},
		{0.12, cageTop + 0.05},
		{0.045, cageTop + 0.14},
		{0.018, cageTop + 0.18},
	}, 6)
	mabgAddSphere(&bufs.brass, mabgV3(x, cageTop+0.20, z), 0.026, 8, 10)
}

// ---------------------------------------------------------------------------
// Style 2: Japanese Vermilion Garden Taiko-Bashi (Drum / Moon Bridge)
// ---------------------------------------------------------------------------

func mabgBuildJapanese(bufs *mabgBuffers, opts mabgOptions, rng *mabgRNG) {
	halfW := opts.Width * 0.5
	halfD := opts.Depth * 0.5
	H := opts.Height

	// Graceful high circular-arc drum profile (taiko-bashi).
	deckEndY := math.Max(0.24, H*0.10)
	deckCrownY := H
	// Circular arc passing through (-halfW, deckEndY), (0, deckCrownY), (+halfW, deckEndY).
	rise := deckCrownY - deckEndY
	arcR := (halfW*halfW + rise*rise) / (2.0 * rise)
	arcCenterY := deckCrownY - arcR

	deckY := func(x float64) float64 {
		clamped := math.Max(-halfW, math.Min(halfW, x))
		dy := math.Sqrt(math.Max(0.0, arcR*arcR-clamped*clamped))
		return arcCenterY + dy
	}
	deckSlope := func(x float64) float64 {
		clamped := math.Max(-halfW*0.999, math.Min(halfW*0.999, x))
		dy := math.Sqrt(math.Max(1e-6, arcR*arcR-clamped*clamped))
		return -clamped / dy
	}

	// 1. Weathered granite stone abutment pads at both bridge ends (grounded at y = 0).
	padW := math.Max(0.75, opts.Width*0.10)
	padH := deckEndY + 0.06
	for _, xSign := range []float64{-1.0, 1.0} {
		px := xSign * (halfW - padW*0.35)
		mabgAddBox(&bufs.granite, mabgV3(px, padH*0.5, 0), padW*0.55, padH*0.5, halfD+0.22)
		// Stepped stone threshold slab slightly outward
		tx := xSign * (halfW + padW*0.24)
		mabgAddBox(&bufs.granite, mabgV3(tx, padH*0.28, 0), padW*0.30, padH*0.28, halfD+0.12)
	}

	// 2. Curved laminated vermilion arch stringers & under-deck structural ribs.
	const archSegs = 32
	beamThick := math.Max(0.26, H*0.10)
	ribBot := make([][2]float64, archSegs+1)
	ribTop := make([][2]float64, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		x := -halfW + t*opts.Width
		y := deckY(x)
		// Taper stringer slightly thicker toward the abutments
		localThick := beamThick * (1.0 + 0.18*math.Abs(2*t-1))
		ribBot[i] = [2]float64{x, math.Max(0.04, y-localThick)}
		ribTop[i] = [2]float64{x, y}
	}

	// Two outer vermilion stringer beams + two inner supporting ribs
	outerBeamW := math.Max(0.14, opts.Depth*0.055)
	for _, zSign := range []float64{-1.0, 1.0} {
		z0 := zSign*(halfD-outerBeamW) - outerBeamW*0.5
		z1 := zSign*(halfD-outerBeamW) + outerBeamW*0.5
		mabgAddExtrudedStrip(&bufs.vermilion, ribBot, ribTop, math.Min(z0, z1), math.Max(z0, z1))
	}
	innerOffset := halfD * 0.36
	for _, zSign := range []float64{-1.0, 1.0} {
		zc := zSign * innerOffset
		mabgAddExtrudedStrip(&bufs.vermilion, ribBot, ribTop, zc-0.06, zc+0.06)
	}

	// Transverse under-deck crossbeams (nuki) with protruding vermilion ends & brass caps.
	const crossCount = 9
	for i := 1; i < crossCount; i++ {
		t := float64(i) / float64(crossCount)
		x := -halfW + t*opts.Width
		y := deckY(x) - beamThick*0.62
		if y < 0.14 {
			continue
		}
		mabgAddBox(&bufs.vermilion, mabgV3(x, y, 0), 0.065, 0.075, halfD+0.12)
		for _, zSign := range []float64{-1.0, 1.0} {
			mabgAddBox(&bufs.brass, mabgV3(x, y, zSign*(halfD+0.13)), 0.055, 0.065, 0.015)
		}
	}

	// 3. Individual arched weathered hinoki timber deck planks with anti-slip cleats.
	plankCount := int(math.Max(22, math.Round(opts.Width*3.8)))
	plankHalfD := halfD - outerBeamW*0.25
	plankThick := 0.055
	for i := 0; i < plankCount; i++ {
		t := (float64(i) + 0.5) / float64(plankCount)
		x := -halfW + t*opts.Width
		y := deckY(x)
		sl := deckSlope(x)
		xAxis := mabgV3(1, sl, 0).norm()
		yAxis := mabgV3(-sl, 1, 0).norm()
		// Arc step length along curve
		stepLen := (opts.Width / float64(plankCount)) * math.Sqrt(1.0+sl*sl)
		pThick := plankThick + rng.rangeF(-0.004, 0.005)
		center := mabgV3(x, y, 0).add(yAxis.mul(pThick * 0.5))
		mabgAddOrientedBox(&bufs.timber, center, xAxis, yAxis, mabgV3(0, 0, 1), stepLen*0.44, pThick*0.5, plankHalfD)

		// Anti-slip grip cleat on steeper sections (|slope| > 0.25)
		if math.Abs(sl) > 0.25 && i%2 == 0 {
			cleatPos := center.add(yAxis.mul(pThick*0.5 + 0.014))
			mabgAddOrientedBox(&bufs.timber, cleatPos, xAxis, yAxis, mabgV3(0, 0, 1), stepLen*0.14, 0.014, plankHalfD*0.88)
		}
	}

	// 4. Curved vermilion railings (Koran) with brass giboshi onion finials.
	railH := math.Max(0.82, math.Min(1.08, H*0.30))
	postCount := int(math.Max(5, math.Round(opts.Width*0.65)))
	if postCount%2 == 0 {
		postCount++ // ensure a central post at the crown
	}
	railZ := halfD - outerBeamW*0.55

	// Continuous curved rails: bottom curb (ji-fuku), mid rail (hirageta), top handrail (kasagi).
	buildRailStrip := func(yOffset, halfH, halfZ float64, flareEnds bool) {
		bot := make([][2]float64, archSegs+1)
		top := make([][2]float64, archSegs+1)
		extW := opts.Width
		if flareEnds {
			extW += 0.44
		}
		extHalfW := extW * 0.5
		for i := 0; i <= archSegs; i++ {
			t := float64(i) / float64(archSegs)
			x := -extHalfW + t*extW
			baseY := deckY(x)
			// Traditional upward sori scroll flare past the end posts
			flare := 0.0
			if flareEnds && math.Abs(x) > halfW {
				over := (math.Abs(x) - halfW) / 0.22
				flare = 0.075 * over * over
			}
			bot[i] = [2]float64{x, baseY + yOffset - halfH + flare}
			top[i] = [2]float64{x, baseY + yOffset + halfH + flare}
		}
		for _, zSign := range []float64{-1.0, 1.0} {
			zc := zSign * railZ
			mabgAddExtrudedStrip(&bufs.vermilion, bot, top, zc-halfZ, zc+halfZ)
		}
	}

	buildRailStrip(0.10, 0.055, 0.052, false)       // bottom curb beam (ji-fuku)
	buildRailStrip(railH*0.56, 0.036, 0.038, false) // mid rail (hirageta)
	buildRailStrip(railH, 0.048, 0.058, true)       // top handrail (kasagi) with sori end flare

	// Vertical main posts (hashira) + burnished brass giboshi onion finials.
	for i := 0; i < postCount; i++ {
		t := float64(i) / float64(postCount-1)
		x := -halfW + t*opts.Width
		baseY := deckY(x)
		isEnd := i == 0 || i == postCount-1
		pH := railH + 0.14
		pRad := 0.058
		if isEnd {
			pH += 0.12
			pRad = 0.070
		}
		for _, zSign := range []float64{-1.0, 1.0} {
			zc := zSign * railZ
			// Square vermilion post
			mabgAddBox(&bufs.vermilion, mabgV3(x, baseY+pH*0.5, zc), pRad, pH*0.5, pRad)
			// Brass collar band at handrail intersection
			mabgAddBox(&bufs.brass, mabgV3(x, baseY+railH, zc), pRad*1.12, 0.055, pRad*1.12)
			// Burnished brass giboshi onion finial crowning the post
			mabgAddGiboshi(bufs, x, baseY+pH, zc, pRad*1.18)
		}

		// Slender intermediate balusters between main posts
		if i < postCount-1 {
			xNext := -halfW + (float64(i+1)/float64(postCount-1))*opts.Width
			const subBalusters = 3
			for k := 1; k <= subBalusters; k++ {
				bx := x + (xNext-x)*float64(k)/float64(subBalusters+1)
				by := deckY(bx)
				for _, zSign := range []float64{-1.0, 1.0} {
					zc := zSign * railZ
					mabgAddBox(&bufs.vermilion, mabgV3(bx, by+railH*0.52, zc), 0.024, railH*0.44, 0.024)
				}
			}
		}
	}

	// 5. Optional traditional Japanese stone/wood garden bridgehead lanterns (toro).
	if opts.Lamps {
		for _, xSign := range []float64{-1.0, 1.0} {
			lx := xSign * (halfW + padW*0.18)
			for _, zSign := range []float64{-1.0, 1.0} {
				lz := zSign * (halfD + 0.18)
				mabgAddJapaneseToro(bufs, lx, padH*0.56, lz)
			}
		}
	}
}

// mabgAddGiboshi constructs a lathe-turned brass lotus/onion jewel finial atop a bridge post.
func mabgAddGiboshi(bufs *mabgBuffers, x, baseY, z, scale float64) {
	s := scale / 0.075
	profile := [][2]float64{
		{0.068 * s, baseY + 0.00},
		{0.076 * s, baseY + 0.02*s},
		{0.058 * s, baseY + 0.045*s},
		{0.082 * s, baseY + 0.085*s},
		{0.086 * s, baseY + 0.125*s},
		{0.072 * s, baseY + 0.165*s},
		{0.042 * s, baseY + 0.205*s},
		{0.018 * s, baseY + 0.235*s},
		{0.003 * s, baseY + 0.260*s},
	}
	mabgAddLathe(&bufs.brass, x, z, profile, 12)
}

// mabgAddJapaneseToro adds a miniature stone garden lantern (toro) with warm emissive firebox.
func mabgAddJapaneseToro(bufs *mabgBuffers, x, baseY, z float64) {
	// Stone base plinth & shaft
	mabgAddBox(&bufs.granite, mabgV3(x, baseY+0.08, z), 0.18, 0.08, 0.18)
	mabgAddTube(&bufs.granite, mabgV3(x, baseY+0.16, z), mabgV3(x, baseY+0.64, z), 0.085, 0.072, 8, true, true)
	// Middle platform (chudai)
	mabgAddBox(&bufs.granite, mabgV3(x, baseY+0.68, z), 0.17, 0.045, 0.17)
	// Glowing shoji firebox (hibukuro) framed by 4 stone corner posts
	fireY0 := baseY + 0.725
	fireY1 := baseY + 0.96
	mabgAddBox(&bufs.glow, mabgV3(x, (fireY0+fireY1)*0.5, z), 0.095, (fireY1-fireY0)*0.5, 0.095)
	for _, dx := range []float64{-0.115, 0.115} {
		for _, dz := range []float64{-0.115, 0.115} {
			mabgAddBox(&bufs.granite, mabgV3(x+dx, (fireY0+fireY1)*0.5, z+dz), 0.022, (fireY1-fireY0)*0.5, 0.022)
		}
	}
	// Curved pyramidal stone roof (kasa) + brass jewel top (hoju)
	mabgAddLathe(&bufs.granite, x, z, [][2]float64{
		{0.26, fireY1},
		{0.21, fireY1 + 0.045},
		{0.12, fireY1 + 0.11},
		{0.05, fireY1 + 0.16},
	}, 4)
	mabgAddGiboshi(bufs, x, fireY1+0.15, z, 0.042)
}

// ---------------------------------------------------------------------------
// Style 3: Venetian Canal Stepped Marble Arch Footbridge
// ---------------------------------------------------------------------------

func mabgBuildVenetian(bufs *mabgBuffers, opts mabgOptions, rng *mabgRNG) {
	halfW := opts.Width * 0.5
	halfD := opts.Depth * 0.5
	H := opts.Height

	// Flat central viewing landing spanning 22% of bridge width; stepped approaches on both sides.
	landingHalf := math.Max(0.75, halfW*0.22)
	archHalf := halfW * 0.72
	springY := math.Max(0.18, H*0.14)
	archCrownY := math.Max(springY+0.65, H*0.76)
	archRise := archCrownY - springY

	deckEndY := math.Max(0.18, H*0.09)
	deckCrownY := H

	// Continuous smooth ramp profile for spandrel/cornice/balustrade alignment.
	deckY := func(x float64) float64 {
		ax := math.Abs(x)
		if ax <= landingHalf {
			return deckCrownY
		}
		t := math.Min(1.0, (ax-landingHalf)/(halfW-landingHalf))
		// Gentle Venetian convex stair slope
		return deckCrownY - (deckCrownY-deckEndY)*math.Pow(t, 1.12)
	}
	archY := func(x float64) float64 {
		u := x / archHalf
		if math.Abs(u) >= 1.0 {
			return 0.0
		}
		// Wide graceful segmental/elliptical Venetian canal arch
		return springY + archRise*math.Pow(math.Max(0.0, 1.0-u*u), 0.55)
	}

	// 1. White Carrara marble arch vault & spandrel walls.
	const segs = 36
	spandrelBot := make([][2]float64, segs+1)
	spandrelTop := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := -halfW + t*opts.Width
		by := 0.0
		if math.Abs(x) < archHalf {
			by = archY(x)
		}
		spandrelBot[i] = [2]float64{x, by}
		spandrelTop[i] = [2]float64{x, deckY(x) - 0.04}
	}
	mabgAddExtrudedStrip(&bufs.marble, spandrelBot, spandrelTop, -halfD, +halfD)

	// Canal bank stone waterline plinth bases grounded at y = 0.
	bankW := math.Max(0.65, halfW-archHalf)
	for _, xSign := range []float64{-1.0, 1.0} {
		bx := xSign * (archHalf + bankW*0.5)
		mabgAddBox(&bufs.cobble, mabgV3(bx, springY*0.5+0.04, 0), bankW*0.52, springY*0.5+0.04, halfD+0.07)
	}

	// 2. Molded marble archivolt ring, carved keystone & continuous projecting cornice band.
	const archRingSegs = 24
	ringBot := make([][2]float64, archRingSegs+1)
	ringTop := make([][2]float64, archRingSegs+1)
	for i := 0; i <= archRingSegs; i++ {
		t := float64(i) / float64(archRingSegs)
		x := -archHalf + t*(archHalf*2.0)
		ay := archY(x)
		ringBot[i] = [2]float64{x, ay}
		ringTop[i] = [2]float64{x, ay + math.Max(0.16, H*0.065)}
	}
	for _, zSign := range []float64{-1.0, 1.0} {
		zc := zSign * (halfD + 0.03)
		mabgAddExtrudedStrip(&bufs.marble, ringBot, ringTop, zc-0.04, zc+0.04)
		// Carved central scrolled keystone
		mabgAddBox(&bufs.marble, mabgV3(0, archCrownY+0.12, zSign*(halfD+0.065)), 0.14, 0.22, 0.055)
		mabgAddBox(&bufs.marble, mabgV3(0, archCrownY+0.28, zSign*(halfD+0.075)), 0.18, 0.045, 0.065)
	}

	// Continuous molded cornice band (marcapiano) along deck edge on both facades.
	corniceBot := make([][2]float64, segs+1)
	corniceTop := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := -halfW + t*opts.Width
		y := deckY(x)
		corniceBot[i] = [2]float64{x, y - 0.16}
		corniceTop[i] = [2]float64{x, y - 0.02}
	}
	for _, zSign := range []float64{-1.0, 1.0} {
		zc := zSign * (halfD + 0.055)
		mabgAddExtrudedStrip(&bufs.marble, corniceBot, corniceTop, zc-0.065, zc+0.065)
	}

	// 3. Stepped Venetian pedestrian stairways & flat central marble landing.
	balustradeW := math.Max(0.22, opts.Depth*0.08)
	walkHalfD := halfD - balustradeW
	// Central flat landing slab (dark basalt base + Carrara marble border & paving)
	mabgAddBox(&bufs.cobble, mabgV3(0, deckCrownY-0.015, 0), landingHalf, 0.045, walkHalfD)
	mabgAddBox(&bufs.marble, mabgV3(0, deckCrownY+0.02, 0), landingHalf-0.04, 0.02, walkHalfD-0.04)

	// Stepped stair flights ascending symmetrically from both ends to the central landing.
	flightLen := halfW - landingHalf
	stepCount := int(math.Max(5, math.Round((deckCrownY-deckEndY)/0.165)))
	stepRun := flightLen / float64(stepCount)
	for _, xSign := range []float64{-1.0, 1.0} {
		for s := 0; s < stepCount; s++ {
			t0 := float64(s) / float64(stepCount)
			t1 := float64(s+1) / float64(stepCount)
			xOuter := halfW - t0*flightLen
			xInner := halfW - t1*flightLen
			stepCenterX := xSign * 0.5 * (xOuter + xInner)
			stepY := deckY(xSign * (xOuter - stepRun*0.15))
			nextY := deckY(xSign * xInner)
			riserH := math.Max(0.10, nextY-stepY)
			jitter := rng.rangeF(-0.002, 0.002)

			// Dark trachyte/basalt step body
			mabgAddBox(&bufs.cobble, mabgV3(stepCenterX, stepY+riserH*0.42, 0), stepRun*0.50, riserH*0.48, walkHalfD)
			// White Carrara marble overhanging nosing tread
			mabgAddBox(&bufs.marble, mabgV3(stepCenterX, stepY+riserH+0.015+jitter, 0), stepRun*0.53, 0.024, walkHalfD+0.02)
		}
	}

	// 4. Turned white-marble balustrade spindles, molded rails & carved square piers.
	balH := math.Max(0.86, math.Min(1.08, H*0.31))
	balZ := halfD - balustradeW*0.5

	// Bottom plinth rail & top molded handrail following deckY(x).
	plinthBot := make([][2]float64, segs+1)
	plinthTop := make([][2]float64, segs+1)
	handBot := make([][2]float64, segs+1)
	handTop := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		x := -halfW + t*opts.Width
		y := deckY(x)
		plinthBot[i] = [2]float64{x, y - 0.03}
		plinthTop[i] = [2]float64{x, y + 0.14}
		handBot[i] = [2]float64{x, y + balH - 0.08}
		handTop[i] = [2]float64{x, y + balH}
	}
	for _, zSign := range []float64{-1.0, 1.0} {
		zc := zSign * balZ
		mabgAddExtrudedStrip(&bufs.marble, plinthBot, plinthTop, zc-balustradeW*0.46, zc+balustradeW*0.46)
		mabgAddExtrudedStrip(&bufs.marble, handBot, handTop, zc-balustradeW*0.55, zc+balustradeW*0.55)
	}

	// Square marble piers at the two ends and flanking the central landing.
	pierXs := []float64{-halfW + balustradeW*0.6, -landingHalf, landingHalf, halfW - balustradeW*0.6}
	for _, px := range pierXs {
		py := deckY(px)
		for _, zSign := range []float64{-1.0, 1.0} {
			zc := zSign * balZ
			// Pier shaft + molded base + cap
			mabgAddBox(&bufs.marble, mabgV3(px, py+balH*0.52, zc), balustradeW*0.60, balH*0.52, balustradeW*0.60)
			mabgAddBox(&bufs.marble, mabgV3(px, py+balH+0.055, zc), balustradeW*0.68, 0.045, balustradeW*0.68)
		}
	}

	// Classical lathe-turned marble balustrade spindles arrayed between the piers.
	addSpindleSpan := func(x0, x1 float64) {
		span := x1 - x0 - balustradeW*1.3
		if span < 0.25 {
			return
		}
		count := int(math.Max(2, math.Round(span/0.24)))
		for i := 0; i < count; i++ {
			t := (float64(i) + 0.5) / float64(count)
			sx := (x0 + balustradeW*0.65) + t*span
			sy := deckY(sx)
			spBot := sy + 0.13
			spTop := sy + balH - 0.07
			for _, zSign := range []float64{-1.0, 1.0} {
				mabgAddVenetianSpindle(bufs, sx, spBot, spTop, zSign*balZ)
			}
		}
	}
	addSpindleSpan(pierXs[0], pierXs[1])
	addSpindleSpan(pierXs[1], pierXs[2])
	addSpindleSpan(pierXs[2], pierXs[3])

	// 5. Ornate wrought-iron Venetian canal lamp posts atop the central landing piers.
	if opts.Lamps {
		for _, px := range []float64{-landingHalf, landingHalf} {
			py := deckY(px) + balH + 0.10
			for _, zSign := range []float64{-1.0, 1.0} {
				mabgAddVenetianLamp(bufs, px, py, zSign*balZ)
			}
		}
	}
}

// mabgAddVenetianSpindle builds a lathe-turned classical vase-shaped marble baluster.
func mabgAddVenetianSpindle(bufs *mabgBuffers, x, y0, y1, z float64) {
	h := y1 - y0
	if h < 0.15 {
		return
	}
	profile := [][2]float64{
		{0.052, y0},
		{0.052, y0 + h*0.08},
		{0.032, y0 + h*0.16},
		{0.058, y0 + h*0.36},
		{0.062, y0 + h*0.48},
		{0.044, y0 + h*0.66},
		{0.028, y0 + h*0.80},
		{0.048, y0 + h*0.92},
		{0.052, y1},
	}
	mabgAddLathe(&bufs.marble, x, z, profile, 10)
}

// mabgAddVenetianLamp builds an ornate wrought-iron canal lamp post with emissive glass lantern.
func mabgAddVenetianLamp(bufs *mabgBuffers, x, baseY, z float64) {
	// Fluted cast-iron base pedestal
	mabgAddLathe(&bufs.iron, x, z, [][2]float64{
		{0.115, baseY},
		{0.105, baseY + 0.05},
		{0.072, baseY + 0.14},
		{0.082, baseY + 0.19},
		{0.046, baseY + 0.28},
	}, 10)

	// Slender tapered wrought-iron column
	shaftTop := baseY + 1.32
	mabgAddTube(&bufs.iron, mabgV3(x, baseY+0.26, z), mabgV3(x, shaftTop, z), 0.038, 0.024, 10, true, true)

	// Decorative brass collar rings
	mabgAddLathe(&bufs.brass, x, z, [][2]float64{
		{0.042, baseY + 0.62},
		{0.052, baseY + 0.65},
		{0.042, baseY + 0.68},
	}, 10)
	mabgAddLathe(&bufs.brass, x, z, [][2]float64{
		{0.036, shaftTop - 0.12},
		{0.048, shaftTop - 0.09},
		{0.034, shaftTop - 0.06},
	}, 10)

	// Four ornate wrought-iron C-scroll volute brackets below the lantern head
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mabgV3(x+0.028*ca, shaftTop-0.24, z+0.028*sa)
		p1 := mabgV3(x+0.125*ca, shaftTop-0.14, z+0.125*sa)
		p2 := mabgV3(x+0.095*ca, shaftTop-0.02, z+0.095*sa)
		mabgAddTube(&bufs.iron, p0, p1, 0.009, 0.009, 5, true, true)
		mabgAddTube(&bufs.iron, p1, p2, 0.009, 0.009, 5, true, true)
	}

	// Hexagonal Venetian filigree lantern housing + warm glowing core
	lanBot := shaftTop
	lanTop := shaftTop + 0.36
	mabgAddLathe(&bufs.iron, x, z, [][2]float64{
		{0.045, lanBot},
		{0.105, lanBot + 0.04},
		{0.125, lanBot + 0.06},
	}, 6)
	for k := 0; k < 6; k++ {
		ang := float64(k) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mabgV3(x+0.10*ca, lanBot+0.05, z+0.10*sa)
		pTop := mabgV3(x+0.135*ca, lanTop, z+0.135*sa)
		mabgAddTube(&bufs.iron, pBot, pTop, 0.008, 0.008, 5, false, false)
	}
	// Emissive glass core
	mabgAddLathe(&bufs.glow, x, z, [][2]float64{
		{0.075, lanBot + 0.05},
		{0.105, lanBot + 0.22},
		{0.095, lanTop - 0.01},
	}, 8)
	// Crowned ogee lantern dome + burnished brass finial spire
	mabgAddLathe(&bufs.iron, x, z, [][2]float64{
		{0.165, lanTop},
		{0.135, lanTop + 0.06},
		{0.065, lanTop + 0.14},
		{0.025, lanTop + 0.20},
	}, 6)
	mabgAddLathe(&bufs.brass, x, z, [][2]float64{
		{0.028, lanTop + 0.19},
		{0.036, lanTop + 0.23},
		{0.012, lanTop + 0.30},
		{0.003, lanTop + 0.34},
	}, 8)
}

// ---------------------------------------------------------------------------
// Scene Assembly & Atomic GLB Export
// ---------------------------------------------------------------------------

func mabgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mabgBuild(opts mabgOptions) (*scenemodel.Built, mabgReport, error) {
	rng := mabgNewRNG(opts.Seed)
	var bufs mabgBuffers

	switch opts.Style {
	case mabgStyleMedieval:
		mabgBuildMedieval(&bufs, opts, rng)
	case mabgStyleJapanese:
		mabgBuildJapanese(&bufs, opts, rng)
	case mabgStyleVenetian:
		mabgBuildVenetian(&bufs, opts, rng)
	default:
		return nil, mabgReport{}, fmt.Errorf("gen mesh archbridge: unknown style %q", opts.Style)
	}

	slots := mabgSlots(&bufs)

	// Ground geometry so minimum Y sits cleanly at y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.mesh.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(minY)
		for _, sl := range slots {
			for i := range sl.mesh.pos {
				sl.mesh.pos[i].Y -= shift
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    []string
		totalVerts  int
		totalTris   int
		hasEmissive bool
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.mesh.empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.pos,
			Normals:   sl.mesh.nrm,
			UVs:       sl.mesh.uv,
			Indices:   sl.mesh.idx,
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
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
		if sl.spec.emissive.X > 0 || sl.spec.emissive.Y > 0 || sl.spec.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      sl.spec.name,
				BaseColor: sl.spec.color,
				Roughness: float32(sl.spec.roughness),
				Metallic:  float32(sl.spec.metallic),
				Emissive:  sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mabgCleanZero(bMin[axis])
		bMax[axis] = mabgCleanZero(bMax[axis])
	}

	nodeName := "archbridge_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mabgReport{}, err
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

	rep := mabgReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lamps:       opts.Lamps,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mabgWriteGLB(outPath string, opts mabgOptions) (mabgReport, error) {
	built, rep, err := mabgBuild(opts)
	if err != nil {
		return mabgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mabgReport{}, fmt.Errorf("gen mesh archbridge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mabgReport{}, err
	}
	if err := mabgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mabgReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mabgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mesharchbridge-*.tmp")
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
