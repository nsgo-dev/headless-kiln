package meshfo

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var MeshforklifttruckCommand = &clikit.Command{
	Name:    "meshforklifttruck",
	Summary: "Generate procedural forklift truck GLBs (warehouse, reach, telehandler)",
	Define:  mfklfDefine,
}

const (
	mfklfDefaultStyle  = "warehouse"
	mfklfDefaultWidth  = 1.25
	mfklfDefaultDepth  = 3.1
	mfklfDefaultHeight = 2.25
	mfklfDefaultLift   = 0.15
	mfklfDefaultSeed   = int64(1)

	mfklfMinWidth  = 0.8
	mfklfMaxWidth  = 3.2
	mfklfMinDepth  = 1.8
	mfklfMaxDepth  = 6.5
	mfklfMinHeight = 1.6
	mfklfMaxHeight = 4.5
)

type mfklfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lift   float64
	Pallet bool
	Lit    bool
	Seed   int64
}

type mfklfReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lift        float64    `json:"lift"`
	Pallet      bool       `json:"pallet"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfklfResult struct {
	clikit.Result
	mfklfReport
}

func mfklfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lift    float64
		pallet  bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfklfDefaultStyle, "forklift `style`: warehouse, reach, or telehandler")
	fs.Float64Var(&width, "width", mfklfDefaultWidth, "overall chassis width along X in `metres` (0.8..3.2)")
	fs.Float64Var(&depth, "depth", mfklfDefaultDepth, "overall vehicle length along Z in `metres` (1.8..6.5)")
	fs.Float64Var(&height, "height", mfklfDefaultHeight, "overall overhead guard or mast height along Y in `metres` (1.6..4.5)")
	fs.Float64Var(&lift, "lift", mfklfDefaultLift, "fork carriage or telescopic boom elevation `ratio` (0.0..1.0)")
	fs.BoolVar(&pallet, "pallet", true, "place a weathered wooden shipping pallet and strapped crate on the forks")
	fs.BoolVar(&lit, "lit", true, "enable glowing LED mast work lights, amber warning beacon, and safety spotter")
	fs.Int64Var(&seed, "seed", mfklfDefaultSeed, "deterministic PRNG `seed` for subtle cargo and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh forklifttruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh forklifttruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mfklfValidStyle(style) {
			return clikit.Usagef("-style must be warehouse, reach, or telehandler, got %q", style)
		}
		if !mfklfInRange(width, mfklfMinWidth, mfklfMaxWidth) {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mfklfMinWidth, mfklfMaxWidth, width)
		}
		if !mfklfInRange(depth, mfklfMinDepth, mfklfMaxDepth) {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mfklfMinDepth, mfklfMaxDepth, depth)
		}
		if !mfklfInRange(height, mfklfMinHeight, mfklfMaxHeight) {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mfklfMinHeight, mfklfMaxHeight, height)
		}
		if !mfklfInRange(lift, 0.0, 1.0) {
			return clikit.Usagef("-lift must be in [0, 1], got %v", lift)
		}

		opts := mfklfOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lift:   lift,
			Pallet: pallet,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mfklfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfklfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshforklifttruck"},
			mfklfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lift=%.2f, pallet=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lift, rep.Pallet, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mfklfValidStyle(style string) bool {
	switch style {
	case "warehouse", "reach", "telehandler":
		return true
	default:
		return false
	}
}

func mfklfInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mfklfRNG struct {
	state uint64
}

func mfklfNewRNG(seed int64) *mfklfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfklfRNG{state: s}
}

func (r *mfklfRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfklfRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfklfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector Math & Submesh Primitives
// -----------------------------------------------------------------------------

type mfklfV3 [3]float64

func mfklfAdd(a, b mfklfV3) mfklfV3           { return mfklfV3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mfklfSub(a, b mfklfV3) mfklfV3           { return mfklfV3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mfklfScale(a mfklfV3, s float64) mfklfV3 { return mfklfV3{a[0] * s, a[1] * s, a[2] * s} }
func mfklfDot(a, b mfklfV3) float64           { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func mfklfCross(a, b mfklfV3) mfklfV3 {
	return mfklfV3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func mfklfLen(a mfklfV3) float64 { return math.Sqrt(mfklfDot(a, a)) }
func mfklfNorm(a mfklfV3) mfklfV3 {
	l := mfklfLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mfklfV3{0, 1, 0}
	}
	return mfklfScale(a, 1.0/l)
}

func mfklfBasisFromDir(dir mfklfV3) (mfklfV3, mfklfV3, mfklfV3) {
	t := mfklfNorm(dir)
	ref := mfklfV3{0, 1, 0}
	if math.Abs(mfklfDot(t, ref)) > 0.92 {
		ref = mfklfV3{1, 0, 0}
	}
	u := mfklfNorm(mfklfCross(ref, t))
	v := mfklfNorm(mfklfCross(t, u))
	return t, u, v
}

type mfklfMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfklfParts struct {
	bodyPaint *mfklfMesh
	darkSteel *mfklfMesh
	chrome    *mfklfMesh
	rubber    *mfklfMesh
	vinyl     *mfklfMesh
	alloy     *mfklfMesh
	glass     *mfklfMesh
	wood      *mfklfMesh
	cardboard *mfklfMesh
	workLight *mfklfMesh
	beacon    *mfklfMesh
	spotter   *mfklfMesh
}

func mfklfNewParts() *mfklfParts {
	return &mfklfParts{
		bodyPaint: &mfklfMesh{},
		darkSteel: &mfklfMesh{},
		chrome:    &mfklfMesh{},
		rubber:    &mfklfMesh{},
		vinyl:     &mfklfMesh{},
		alloy:     &mfklfMesh{},
		glass:     &mfklfMesh{},
		wood:      &mfklfMesh{},
		cardboard: &mfklfMesh{},
		workLight: &mfklfMesh{},
		beacon:    &mfklfMesh{},
		spotter:   &mfklfMesh{},
	}
}

func (p *mfklfParts) allMeshes() []*mfklfMesh {
	return []*mfklfMesh{
		p.bodyPaint, p.darkSteel, p.chrome, p.rubber, p.vinyl,
		p.alloy, p.glass, p.wood, p.cardboard,
		p.workLight, p.beacon, p.spotter,
	}
}

func (m *mfklfMesh) addVert(p, n mfklfV3, u, v float64) uint32 {
	n = mfklfNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfklfMesh) addQuadFlat(p0, p1, p2, p3 mfklfV3, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mfklfSub(p1, p0)
	e2 := mfklfSub(p2, p0)
	n := mfklfCross(e1, e2)
	if mfklfLen(n) < 1e-12 {
		e2 = mfklfSub(p3, p0)
		n = mfklfCross(e1, e2)
		if mfklfLen(n) < 1e-12 {
			return
		}
	}
	n = mfklfNorm(n)
	i0 := m.addVert(p0, n, uv0[0], uv0[1])
	i1 := m.addVert(p1, n, uv1[0], uv1[1])
	i2 := m.addVert(p2, n, uv2[0], uv2[1])
	i3 := m.addVert(p3, n, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mfklfMesh) addBox(center, halfExt mfklfV3) {
	m.addOrientedBox(center, mfklfV3{1, 0, 0}, mfklfV3{0, 1, 0}, mfklfV3{0, 0, 1}, halfExt)
}

func (m *mfklfMesh) addBoxMinMax(minP, maxP mfklfV3) {
	c := mfklfV3{(minP[0] + maxP[0]) * 0.5, (minP[1] + maxP[1]) * 0.5, (minP[2] + maxP[2]) * 0.5}
	h := mfklfV3{math.Abs(maxP[0]-minP[0]) * 0.5, math.Abs(maxP[1]-minP[1]) * 0.5, math.Abs(maxP[2]-minP[2]) * 0.5}
	if h[0] < 1e-6 || h[1] < 1e-6 || h[2] < 1e-6 {
		return
	}
	m.addBox(c, h)
}

func (m *mfklfMesh) addOrientedBox(center, ax, ay, az, halfExt mfklfV3) {
	ax = mfklfNorm(ax)
	ay = mfklfNorm(ay)
	az = mfklfNorm(az)
	// Ensure right-handed basis so outward winding is preserved.
	if mfklfDot(mfklfCross(ax, ay), az) < 0 {
		az = mfklfScale(az, -1)
	}
	hx, hy, hz := halfExt[0], halfExt[1], halfExt[2]
	pt := func(sx, sy, sz float64) mfklfV3 {
		return mfklfAdd(center, mfklfAdd(mfklfScale(ax, sx*hx), mfklfAdd(mfklfScale(ay, sy*hy), mfklfScale(az, sz*hz))))
	}
	c000 := pt(-1, -1, -1)
	c100 := pt(1, -1, -1)
	c110 := pt(1, 1, -1)
	c010 := pt(-1, 1, -1)
	c001 := pt(-1, -1, 1)
	c101 := pt(1, -1, 1)
	c111 := pt(1, 1, 1)
	c011 := pt(-1, 1, 1)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z
	m.addQuadFlat(c001, c101, c111, c011, u00, u10, u11, u01)
	// -Z
	m.addQuadFlat(c100, c000, c010, c110, u00, u10, u11, u01)
	// +X
	m.addQuadFlat(c101, c100, c110, c111, u00, u10, u11, u01)
	// -X
	m.addQuadFlat(c000, c001, c011, c010, u00, u10, u11, u01)
	// +Y
	m.addQuadFlat(c011, c111, c110, c010, u00, u10, u11, u01)
	// -Y
	m.addQuadFlat(c000, c100, c101, c001, u00, u10, u11, u01)
}

// addPrismYZ extrudes a convex 2D polygon in the (Y, Z) plane along X from x0 to x1.
// poly points are ordered counter-clockwise in the (Z, Y) plane (i.e. viewed from +X).
func (m *mfklfMesh) addPrismYZ(x0, x1 float64, poly [][2]float64) {
	n := len(poly)
	if n < 3 || x1 <= x0 {
		return
	}
	// Ensure polygon is CCW in (Z, Y) when viewed from +X (signed area > 0).
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	if area < 0 {
		for i := 0; i < n; i++ {
			pts[i] = poly[n-1-i]
		}
	} else {
		copy(pts, poly)
	}

	// Side faces around perimeter.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		p0 := mfklfV3{x0, y0, z0}
		p1 := mfklfV3{x1, y0, z0}
		p2 := mfklfV3{x1, y1, z1}
		p3 := mfklfV3{x0, y1, z1}
		m.addQuadFlat(p0, p1, p2, p3, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	}

	// +X cap (normal +X): fan around centroid.
	cz, cy := 0.0, 0.0
	for _, pt := range pts {
		cz += pt[0]
		cy += pt[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	nPosX := mfklfV3{1, 0, 0}
	cPosX := m.addVert(mfklfV3{x1, cy, cz}, nPosX, 0.5, 0.5)
	ringPos := make([]uint32, n)
	for i, pt := range pts {
		ringPos[i] = m.addVert(mfklfV3{x1, pt[1], pt[0]}, nPosX, pt[0], pt[1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// Cross((0, y_i-cy, z_i-cz), (0, y_j-cy, z_j-cz)) has X = (y_i-cy)(z_j-cz) - (z_i-cz)(y_j-cy) = -area < 0.
		// So (cPosX, ringPos[j], ringPos[i]) points along +X.
		m.indices = append(m.indices, cPosX, ringPos[j], ringPos[i])
	}

	// -X cap (normal -X).
	nNegX := mfklfV3{-1, 0, 0}
	cNegX := m.addVert(mfklfV3{x0, cy, cz}, nNegX, 0.5, 0.5)
	ringNeg := make([]uint32, n)
	for i, pt := range pts {
		ringNeg[i] = m.addVert(mfklfV3{x0, pt[1], pt[0]}, nNegX, pt[0], pt[1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.indices = append(m.indices, cNegX, ringNeg[i], ringNeg[j])
	}
}

// addCylinder builds a cylinder/frustum between p0 and p1 with radii r0 and r1.
func (m *mfklfMesh) addCylinder(p0, p1 mfklfV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mfklfSub(p1, p0)
	length := mfklfLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	t, u, v := mfklfBasisFromDir(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mfklfAdd(mfklfScale(u, ca), mfklfScale(v, sa))
		nrm := mfklfNorm(mfklfAdd(radial, mfklfScale(t, slope)))
		q0 := mfklfAdd(p0, mfklfScale(radial, r0))
		q1 := mfklfAdd(p1, mfklfScale(radial, r1))
		ring0[i] = m.addVert(q0, nrm, f, 0)
		ring1[i] = m.addVert(q1, nrm, f, 1)
	}
	for i := 0; i < segs; i++ {
		// u x v = t, so ring order (i, i+1) winds CCW viewed from +t.
		// Outward side normal requires (ring0[i], ring0[i+1], ring1[i+1]) and (ring0[i], ring1[i+1], ring1[i]).
		m.indices = append(m.indices,
			ring0[i], ring0[i+1], ring1[i+1],
			ring0[i], ring1[i+1], ring1[i],
		)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mfklfScale(t, -1)
		cIdx := m.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfklfAdd(mfklfScale(u, ca), mfklfScale(v, sa))
			capRing[i] = m.addVert(mfklfAdd(p0, mfklfScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[j], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := t
		cIdx := m.addVert(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfklfAdd(mfklfScale(u, ca), mfklfScale(v, sa))
			capRing[i] = m.addVert(mfklfAdd(p1, mfklfScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[i], capRing[j])
		}
	}
}

// addBeam places a rectangular steel member connecting p0 and p1 with cross-section (thickU, thickV).
func (m *mfklfMesh) addBeam(p0, p1 mfklfV3, thickU, thickV float64) {
	d := mfklfSub(p1, p0)
	l := mfklfLen(d)
	if l < 1e-6 {
		return
	}
	t, u, v := mfklfBasisFromDir(d)
	center := mfklfScale(mfklfAdd(p0, p1), 0.5)
	m.addOrientedBox(center, u, v, t, mfklfV3{thickU * 0.5, thickV * 0.5, l * 0.5})
}

// addDome builds a smooth dome/hemisphere centered at baseCenter, rising along +Y.
func (m *mfklfMesh) addDome(baseCenter mfklfV3, radius, height float64, segs, rings int) {
	if radius < 1e-6 || height < 1e-6 || segs < 4 || rings < 2 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		phi := float64(r) / float64(rings) * (math.Pi * 0.5)
		cp := math.Cos(phi)
		sp := math.Sin(phi)
		y := baseCenter[1] + height*sp
		rad := radius * cp
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			f := float64(s) / float64(segs)
			th := f * 2.0 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			p := mfklfV3{baseCenter[0] + rad*ct, y, baseCenter[2] + rad*st}
			n := mfklfNorm(mfklfV3{cp * ct / radius, sp / height, cp * st / radius})
			grid[r][s] = m.addVert(p, n, f, float64(r)/float64(rings))
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			// Outward normal on sphere: (r, s) -> (r, s+1) is -tangent, so wind (r,s), (r+1,s+1), (r,s+1).
			m.indices = append(m.indices,
				grid[r][s], grid[r+1][s+1], grid[r][s+1],
				grid[r][s], grid[r+1][s], grid[r+1][s+1],
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Reusable Mechanical Sub-Assemblies
// -----------------------------------------------------------------------------

// mfklfAddWheel creates a realistic tire, beveled sidewall, recessed alloy wheel rim,
// hubcap, lug bolts, and optional deep off-road tread lugs. Axle is along X.
func mfklfAddWheel(parts *mfklfParts, center mfklfV3, radius, tireWidth float64, lugs int, lugDepth float64, segs int) {
	halfW := tireWidth * 0.5
	bevelW := tireWidth * 0.14
	rimR := radius * 0.56
	treadR := radius

	xL := center[0] - halfW
	xR := center[0] + halfW
	xInnerL := xL + bevelW
	xInnerR := xR - bevelW

	// Tire outer tread + beveled shoulders (3-segment profile along X).
	parts.rubber.addCylinder(mfklfV3{xInnerL, center[1], center[2]}, mfklfV3{xInnerR, center[1], center[2]}, treadR, treadR, segs, false, false)
	parts.rubber.addCylinder(mfklfV3{xL, center[1], center[2]}, mfklfV3{xInnerL, center[1], center[2]}, treadR*0.92, treadR, segs, true, false)
	parts.rubber.addCylinder(mfklfV3{xInnerR, center[1], center[2]}, mfklfV3{xR, center[1], center[2]}, treadR, treadR*0.92, segs, false, true)

	// Wheel rim & hubcap slightly proud of sidewall recess.
	parts.alloy.addCylinder(mfklfV3{xL - 0.008, center[1], center[2]}, mfklfV3{xR + 0.008, center[1], center[2]}, rimR, rimR, segs, true, true)
	parts.darkSteel.addCylinder(mfklfV3{xL - 0.020, center[1], center[2]}, mfklfV3{xR + 0.020, center[1], center[2]}, rimR*0.38, rimR*0.38, 12, true, true)

	// Lug bolts on outer face (away from x=0).
	outerSign := 1.0
	if center[0] < 0 {
		outerSign = -1.0
	}
	lugX := center[0] + outerSign*(halfW+0.012)
	boltRingR := rimR * 0.65
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		by := center[1] + boltRingR*math.Cos(ang)
		bz := center[2] + boltRingR*math.Sin(ang)
		parts.chrome.addCylinder(
			mfklfV3{lugX, by, bz},
			mfklfV3{lugX + outerSign*0.012, by, bz},
			rimR*0.075, rimR*0.075, 6, true, true,
		)
	}

	// Optional deep off-road chevron/block tread lugs for rough-terrain telehandler.
	if lugs > 0 && lugDepth > 0 {
		lugR := treadR - lugDepth*0.15
		lugThick := (2.0 * math.Pi * treadR / float64(lugs)) * 0.36
		for i := 0; i < lugs; i++ {
			ang := float64(i) * (2.0 * math.Pi / float64(lugs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mfklfV3{0, ca, sa}
			tanDir := mfklfV3{0, -sa, ca}
			pos := mfklfAdd(center, mfklfScale(radDir, lugR+lugDepth*0.5))
			parts.rubber.addOrientedBox(pos, mfklfV3{1, 0, 0}, radDir, tanDir, mfklfV3{halfW * 0.86, lugDepth * 0.5, lugThick * 0.5})
		}
	}
}

// mfklfAddWorkLight adds a dark steel floodlight housing and LED emitter lens facing dirZ (+1 or -1).
func mfklfAddWorkLight(parts *mfklfParts, pos mfklfV3, dirZ float64, scale float64) {
	hw := 0.065 * scale
	hh := 0.048 * scale
	hd := 0.042 * scale
	parts.darkSteel.addBox(pos, mfklfV3{hw, hh, hd})
	// Bracket stem underneath.
	parts.darkSteel.addBox(mfklfV3{pos[0], pos[1] - hh - 0.018*scale, pos[2]}, mfklfV3{0.016 * scale, 0.020 * scale, 0.016 * scale})
	// Glowing LED face.
	lensPos := mfklfV3{pos[0], pos[1], pos[2] + dirZ*(hd+0.004*scale)}
	parts.workLight.addBox(lensPos, mfklfV3{hw * 0.82, hh * 0.78, 0.008 * scale})
}

// mfklfAddBeacon adds a roof-mounted amber rotating warning beacon.
func mfklfAddBeacon(parts *mfklfParts, basePos mfklfV3, scale float64) {
	baseR := 0.062 * scale
	baseH := 0.036 * scale
	parts.darkSteel.addCylinder(basePos, mfklfV3{basePos[0], basePos[1] + baseH, basePos[2]}, baseR, baseR*0.92, 14, true, true)
	domeBase := mfklfV3{basePos[0], basePos[1] + baseH, basePos[2]}
	parts.beacon.addCylinder(domeBase, mfklfV3{domeBase[0], domeBase[1] + 0.055*scale, domeBase[2]}, baseR*0.82, baseR*0.76, 14, false, false)
	parts.beacon.addDome(mfklfV3{domeBase[0], domeBase[1] + 0.055*scale, domeBase[2]}, baseR*0.76, 0.048*scale, 14, 5)
}

// mfklfAddOperatorSeat builds a contoured vinyl seat, backrest, armrests, and steel suspension pedestal.
func mfklfAddOperatorSeat(parts *mfklfParts, basePos mfklfV3, scale float64) {
	// Pedestal & accordion boot.
	parts.darkSteel.addBox(mfklfV3{basePos[0], basePos[1] + 0.06*scale, basePos[2]}, mfklfV3{0.15 * scale, 0.06 * scale, 0.16 * scale})
	// Seat cushion.
	seatY := basePos[1] + 0.16*scale
	parts.vinyl.addBox(mfklfV3{basePos[0], seatY, basePos[2] + 0.02*scale}, mfklfV3{0.22 * scale, 0.055 * scale, 0.21 * scale})
	// Side bolsters on cushion.
	for _, sx := range []float64{-1, 1} {
		parts.vinyl.addBox(mfklfV3{basePos[0] + sx*0.21*scale, seatY + 0.03*scale, basePos[2] + 0.01*scale}, mfklfV3{0.035 * scale, 0.045 * scale, 0.19 * scale})
	}
	// Reclined backrest.
	backCenter := mfklfV3{basePos[0], seatY + 0.25*scale, basePos[2] - 0.19*scale}
	backUp := mfklfNorm(mfklfV3{0, 0.96, -0.26})
	backFwd := mfklfNorm(mfklfV3{0, 0.26, 0.96})
	parts.vinyl.addOrientedBox(backCenter, mfklfV3{1, 0, 0}, backUp, backFwd, mfklfV3{0.21 * scale, 0.23 * scale, 0.045 * scale})
	// Steel backrest shell.
	parts.darkSteel.addOrientedBox(mfklfAdd(backCenter, mfklfScale(backFwd, -0.045*scale)), mfklfV3{1, 0, 0}, backUp, backFwd, mfklfV3{0.19 * scale, 0.21 * scale, 0.015 * scale})
	// Armrests.
	for _, sx := range []float64{-1, 1} {
		parts.vinyl.addBox(mfklfV3{basePos[0] + sx*0.24*scale, seatY + 0.16*scale, basePos[2] - 0.03*scale}, mfklfV3{0.03 * scale, 0.025 * scale, 0.15 * scale})
	}
}

// mfklfAddSteeringAndLevers adds a tilted steering column, 3-spoke steering wheel,
// dashboard console, and 3 hydraulic control levers.
func mfklfAddSteeringAndLevers(parts *mfklfParts, basePos mfklfV3, scale float64) {
	colTop := mfklfV3{basePos[0], basePos[1] + 0.58*scale, basePos[2] - 0.16*scale}
	parts.darkSteel.addCylinder(basePos, colTop, 0.042*scale, 0.034*scale, 10, true, true)

	// Steering wheel rim approximated as 12-segment torus ring perpendicular to column axis.
	colDir := mfklfNorm(mfklfSub(colTop, basePos))
	_, wu, wv := mfklfBasisFromDir(colDir)
	wheelR := 0.155 * scale
	segs := 12
	for i := 0; i < segs; i++ {
		a0 := float64(i) * (2.0 * math.Pi / float64(segs))
		a1 := float64(i+1) * (2.0 * math.Pi / float64(segs))
		p0 := mfklfAdd(colTop, mfklfAdd(mfklfScale(wu, math.Cos(a0)*wheelR), mfklfScale(wv, math.Sin(a0)*wheelR)))
		p1 := mfklfAdd(colTop, mfklfAdd(mfklfScale(wu, math.Cos(a1)*wheelR), mfklfScale(wv, math.Sin(a1)*wheelR)))
		parts.vinyl.addCylinder(p0, p1, 0.018*scale, 0.018*scale, 8, true, true)
	}
	// Hub & 3 spokes.
	parts.darkSteel.addCylinder(mfklfAdd(colTop, mfklfScale(colDir, -0.02*scale)), mfklfAdd(colTop, mfklfScale(colDir, 0.025*scale)), 0.045*scale, 0.038*scale, 10, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		rimPt := mfklfAdd(colTop, mfklfAdd(mfklfScale(wu, math.Cos(ang)*wheelR), mfklfScale(wv, math.Sin(ang)*wheelR)))
		parts.darkSteel.addCylinder(colTop, rimPt, 0.012*scale, 0.012*scale, 6, false, false)
	}

	// Hydraulic control levers to the right of the steering column.
	for i := 0; i < 3; i++ {
		lx := basePos[0] + (0.20+float64(i)*0.055)*scale
		lBase := mfklfV3{lx, basePos[1] + 0.30*scale, basePos[2] - 0.04*scale}
		lTop := mfklfV3{lx, basePos[1] + 0.48*scale, basePos[2] - (0.09+float64(i)*0.015)*scale}
		parts.chrome.addCylinder(lBase, lTop, 0.008*scale, 0.008*scale, 8, true, true)
		parts.vinyl.addCylinder(lTop, mfklfAdd(lTop, mfklfV3{0, 0.042 * scale, -0.012 * scale}), 0.018*scale, 0.016*scale, 8, true, true)
	}
}

// mfklfAddForkCarriage builds the carriage frame, slatted load backrest guard,
// two forged L-shaped tapered steel forks, and optional wooden pallet + strapped crate.
// carriageOrigin is at (0, forkTopY, carriageBackZ), with forks extending toward +Z.
func mfklfAddForkCarriage(parts *mfklfParts, carriageOrigin mfklfV3, carriageW, forkLen, forkThick, forkWidth, backrestH float64, withPallet bool, rng *mfklfRNG) {
	cx, fy, bz := carriageOrigin[0], carriageOrigin[1], carriageOrigin[2]

	// Upper and lower horizontal carriage hook bars.
	parts.darkSteel.addBox(mfklfV3{cx, fy + 0.36, bz + 0.035}, mfklfV3{carriageW * 0.5, 0.048, 0.035})
	parts.darkSteel.addBox(mfklfV3{cx, fy + 0.06, bz + 0.035}, mfklfV3{carriageW * 0.5, 0.048, 0.035})
	// Side carriage plates.
	for _, sx := range []float64{-1, 1} {
		parts.darkSteel.addBox(mfklfV3{cx + sx*(carriageW*0.46), fy + 0.21, bz + 0.035}, mfklfV3{0.038, 0.21, 0.038})
	}

	// Slatted load backrest guard.
	if backrestH > 0.2 {
		guardBot := fy + 0.40
		guardTop := guardBot + backrestH
		for _, sx := range []float64{-1, 1} {
			parts.darkSteel.addBox(mfklfV3{cx + sx*(carriageW*0.48), (guardBot + guardTop) * 0.5, bz + 0.032}, mfklfV3{0.025, backrestH * 0.5, 0.025})
		}
		parts.darkSteel.addBox(mfklfV3{cx, guardTop, bz + 0.032}, mfklfV3{carriageW * 0.5, 0.024, 0.024})
		slatCount := 5
		for i := 1; i < slatCount; i++ {
			t := float64(i) / float64(slatCount)
			sy := guardBot + t*backrestH
			parts.darkSteel.addBox(mfklfV3{cx, sy, bz + 0.032}, mfklfV3{carriageW * 0.47, 0.015, 0.014})
		}
		// Vertical center stiffener bar.
		parts.darkSteel.addBox(mfklfV3{cx, (guardBot + guardTop) * 0.5, bz + 0.032}, mfklfV3{0.018, backrestH * 0.5, 0.018})
	}

	// Two forged L-shaped steel forks with tapered tips.
	forkOffset := carriageW * 0.30
	shankZ0 := bz + 0.068
	shankZ1 := shankZ0 + forkThick*1.15
	for _, sx := range []float64{-1, 1} {
		fx := cx + sx*forkOffset
		// Vertical shank with upper/lower carriage hooks.
		parts.darkSteel.addBoxMinMax(
			mfklfV3{fx - forkWidth*0.5, fy - forkThick, shankZ0},
			mfklfV3{fx + forkWidth*0.5, fy + 0.42, shankZ1},
		)
		// Horizontal forged blade with forged heel & tapered tip profile in (Z, Y).
		zHeel := shankZ1
		zMid := zHeel + forkLen*0.62
		zTip := zHeel + forkLen
		bladePoly := [][2]float64{
			{zHeel, fy - forkThick},
			{zMid, fy - forkThick},
			{zTip, fy - forkThick*0.32},
			{zTip, fy - forkThick*0.08},
			{zHeel, fy},
		}
		parts.darkSteel.addPrismYZ(fx-forkWidth*0.5, fx+forkWidth*0.5, bladePoly)
	}

	// Optional weathered wooden shipping pallet and strapped cardboard crate.
	if withPallet {
		mfklfAddPalletAndCrate(parts, mfklfV3{cx, fy, shankZ1 + forkLen*0.50}, math.Min(carriageW*1.08, 1.18), math.Min(forkLen*0.95, 1.12), rng)
	}
}

// mfklfAddPalletAndCrate places a 3-stringer EUR/US wooden shipping pallet and strapped crates on the forks.
func mfklfAddPalletAndCrate(parts *mfklfParts, baseCenter mfklfV3, palW, palD float64, rng *mfklfRNG) {
	cx, y0, cz := baseCenter[0], baseCenter[1], baseCenter[2]
	deckH := 0.022
	blockH := 0.095
	topY := y0 + deckH + blockH + deckH

	// Bottom runner slats (3 along X).
	for _, sx := range []float64{-0.44, 0.0, 0.44} {
		parts.wood.addBox(mfklfV3{cx + sx*palW, y0 + deckH*0.5, cz}, mfklfV3{0.055, deckH * 0.5, palD * 0.5})
	}
	// 9 spacer blocks (3x3 grid).
	for _, sx := range []float64{-0.44, 0.0, 0.44} {
		for _, sz := range []float64{-0.43, 0.0, 0.43} {
			parts.wood.addBox(mfklfV3{cx + sx*palW, y0 + deckH + blockH*0.5, cz + sz*palD}, mfklfV3{0.055, blockH * 0.5, 0.062})
		}
	}
	// 6 top deck planks spanning X.
	slatCount := 6
	for i := 0; i < slatCount; i++ {
		f := -0.44 + 0.88*(float64(i)/float64(slatCount-1))
		parts.wood.addBox(mfklfV3{cx, topY - deckH*0.5, cz + f*palD}, mfklfV3{palW * 0.5, deckH * 0.5, 0.058})
	}

	// Main corrugated cardboard cargo crate with deterministic height/offset variation.
	crateW := palW * rng.rangeF(0.84, 0.92)
	crateD := palD * rng.rangeF(0.82, 0.90)
	crateH := rng.rangeF(0.62, 0.82)
	jitterX := rng.rangeF(-0.018, 0.018)
	jitterZ := rng.rangeF(-0.018, 0.018)
	crateCenter := mfklfV3{cx + jitterX, topY + crateH*0.5, cz + jitterZ}
	parts.cardboard.addBox(crateCenter, mfklfV3{crateW * 0.5, crateH * 0.5, crateD * 0.5})

	// Secondary smaller box stacked on top.
	topBoxW := crateW * rng.rangeF(0.46, 0.58)
	topBoxD := crateD * rng.rangeF(0.48, 0.62)
	topBoxH := rng.rangeF(0.24, 0.34)
	topBoxCenter := mfklfV3{
		crateCenter[0] + rng.rangeF(-0.08, 0.08),
		topY + crateH + topBoxH*0.5,
		crateCenter[2] + rng.rangeF(-0.06, 0.06),
	}
	parts.cardboard.addBox(topBoxCenter, mfklfV3{topBoxW * 0.5, topBoxH * 0.5, topBoxD * 0.5})

	// Packing strapping bands around main crate.
	for _, sx := range []float64{-0.28, 0.28} {
		bx := crateCenter[0] + sx*crateW
		parts.darkSteel.addBox(mfklfV3{bx, crateCenter[1], crateCenter[2]}, mfklfV3{0.011, crateH*0.5 + 0.005, crateD*0.5 + 0.006})
	}
}

// -----------------------------------------------------------------------------
// Style 1: Warehouse Counterbalance Forklift
// -----------------------------------------------------------------------------

func mfklfBuildWarehouse(parts *mfklfParts, opts mfklfOptions, rng *mfklfRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	lift := opts.Lift

	// Key longitudinal layout along Z (forks at +Z, counterweight at -Z).
	forkLen := D * 0.34
	bodyLen := D - forkLen
	mastZ := bodyLen * 0.36
	rearZ := mastZ - bodyLen

	frontTireR := math.Min(H*0.145, 0.34)
	rearTireR := frontTireR * 0.78
	frontTireW := W * 0.16
	rearTireW := W * 0.13

	frontAxleZ := mastZ - frontTireR*1.08
	rearAxleZ := rearZ + rearTireR*1.28
	trackFrontX := W*0.5 - frontTireW*0.5
	trackRearX := W*0.46 - rearTireW*0.5

	// 4 solid cushion tires & axles.
	for _, sx := range []float64{-1, 1} {
		mfklfAddWheel(parts, mfklfV3{sx * trackFrontX, frontTireR, frontAxleZ}, frontTireR, frontTireW, 0, 0, 20)
		mfklfAddWheel(parts, mfklfV3{sx * trackRearX, rearTireR, rearAxleZ}, rearTireR, rearTireW, 0, 0, 18)
	}
	parts.darkSteel.addCylinder(
		mfklfV3{-trackFrontX, frontTireR, frontAxleZ},
		mfklfV3{trackFrontX, frontTireR, frontAxleZ},
		frontTireR*0.24, frontTireR*0.24, 10, false, false,
	)
	parts.darkSteel.addCylinder(
		mfklfV3{-trackRearX, rearTireR, rearAxleZ},
		mfklfV3{trackRearX, rearTireR, rearAxleZ},
		rearTireR*0.22, rearTireR*0.22, 10, false, false,
	)

	// Underbody chassis frame rail.
	chassisBotY := rearTireR * 0.62
	deckY := frontTireR * 1.48
	bodyHalfW := W * 0.45
	parts.darkSteel.addBoxMinMax(
		mfklfV3{-bodyHalfW * 0.76, chassisBotY, rearAxleZ - 0.12},
		mfklfV3{bodyHalfW * 0.76, deckY, frontAxleZ + 0.18},
	)

	// Sculpted heavy counterweight body (rear -Z) + stepped engine hood + front cowl.
	hoodTopY := deckY + H*0.24
	cwTopY := hoodTopY + H*0.03
	cwPoly := [][2]float64{
		{rearZ + 0.08, chassisBotY + 0.04},
		{frontAxleZ + 0.24, chassisBotY + 0.04},
		{frontAxleZ + 0.24, deckY + 0.04},
		{frontAxleZ - 0.05, deckY + 0.04},
		{frontAxleZ - 0.14, hoodTopY},
		{rearZ + 0.18, cwTopY},
		{rearZ, cwTopY - 0.16},
		{rearZ - 0.03, chassisBotY + 0.24},
	}
	parts.bodyPaint.addPrismYZ(-bodyHalfW, bodyHalfW, cwPoly)

	// Side body sills framing the step-in operator floorboard.
	for _, sx := range []float64{-1, 1} {
		parts.bodyPaint.addBoxMinMax(
			mfklfV3{sx*bodyHalfW - 0.055, chassisBotY + 0.06, rearAxleZ + 0.10},
			mfklfV3{sx*bodyHalfW + 0.055, deckY + 0.05, frontAxleZ - 0.06},
		)
	}
	// Operator floor mat & pedals.
	parts.vinyl.addBoxMinMax(
		mfklfV3{-bodyHalfW * 0.72, deckY + 0.03, frontAxleZ - 0.46},
		mfklfV3{bodyHalfW * 0.72, deckY + 0.055, frontAxleZ + 0.12},
	)
	for _, px := range []float64{-0.14, 0.04, 0.18} {
		parts.darkSteel.addBox(mfklfV3{px, deckY + 0.085, frontAxleZ + 0.02}, mfklfV3{0.035, 0.015, 0.055})
	}

	// Front cowl & dashboard housing.
	cowlTopY := deckY + H*0.28
	cowlPoly := [][2]float64{
		{frontAxleZ - 0.04, deckY},
		{frontAxleZ + 0.28, deckY},
		{frontAxleZ + 0.26, cowlTopY},
		{frontAxleZ + 0.02, cowlTopY},
	}
	parts.darkSteel.addPrismYZ(-bodyHalfW*0.74, bodyHalfW*0.74, cowlPoly)
	// Instrument display glass pane.
	parts.glass.addBox(mfklfV3{0, cowlTopY + 0.015, frontAxleZ + 0.12}, mfklfV3{0.14, 0.012, 0.06})

	// Rear counterweight bumper pad & recessed tow pin.
	parts.rubber.addBox(mfklfV3{0, chassisBotY + 0.22, rearZ - 0.045}, mfklfV3{bodyHalfW * 0.75, 0.065, 0.035})
	parts.darkSteel.addBox(mfklfV3{0, chassisBotY + 0.36, rearZ - 0.01}, mfklfV3{0.11, 0.075, 0.045})
	parts.alloy.addCylinder(mfklfV3{0, chassisBotY + 0.29, rearZ - 0.02}, mfklfV3{0, chassisBotY + 0.44, rearZ - 0.02}, 0.020, 0.020, 8, true, true)

	// Rear horizontal LPG propane cylinder mounted on counterweight deck.
	lpgY := cwTopY + 0.155
	lpgZ := rearZ + 0.28
	lpgR := math.Min(0.145, W*0.12)
	lpgHalfL := bodyHalfW * 0.72
	parts.alloy.addCylinder(mfklfV3{-lpgHalfL, lpgY, lpgZ}, mfklfV3{lpgHalfL, lpgY, lpgZ}, lpgR, lpgR, 16, true, true)
	// Mounting straps.
	for _, sx := range []float64{-0.52, 0.52} {
		parts.darkSteel.addCylinder(mfklfV3{sx*lpgHalfL - 0.02, lpgY, lpgZ}, mfklfV3{sx*lpgHalfL + 0.02, lpgY, lpgZ}, lpgR*1.06, lpgR*1.06, 16, false, false)
	}
	// Valve collar.
	parts.chrome.addCylinder(mfklfV3{lpgHalfL, lpgY, lpgZ}, mfklfV3{lpgHalfL + 0.065, lpgY, lpgZ}, 0.036, 0.028, 10, true, true)

	// Operator seat, steering wheel & hydraulic levers.
	seatScale := math.Min(W/1.25, 1.25)
	mfklfAddOperatorSeat(parts, mfklfV3{0, hoodTopY - 0.01, (rearAxleZ + frontAxleZ) * 0.52}, seatScale)
	mfklfAddSteeringAndLevers(parts, mfklfV3{-0.06 * seatScale, deckY + 0.05, frontAxleZ + 0.06}, seatScale)

	// 4-post open ROPS overhead guard cage with slatted roof bars.
	roofY := H
	cageW := bodyHalfW * 0.90
	frontPostBotZ := frontAxleZ + 0.18
	frontPostTopZ := frontAxleZ - 0.12
	rearPostBotZ := rearZ + 0.34
	rearPostTopZ := rearZ + 0.42
	postThick := 0.052

	for _, sx := range []float64{-1, 1} {
		px := sx * cageW
		// Front angled pillar.
		parts.darkSteel.addBeam(mfklfV3{px, cowlTopY - 0.05, frontPostBotZ}, mfklfV3{px, roofY, frontPostTopZ}, postThick, postThick)
		// Rear vertical-ish pillar.
		parts.darkSteel.addBeam(mfklfV3{px, cwTopY - 0.02, rearPostBotZ}, mfklfV3{px, roofY, rearPostTopZ}, postThick, postThick)
		// Top longitudinal roof rail.
		parts.darkSteel.addBeam(mfklfV3{px, roofY, rearPostTopZ}, mfklfV3{px, roofY, frontPostTopZ}, postThick, postThick*1.1)
		// Grab handle on front pillar.
		parts.darkSteel.addCylinder(
			mfklfV3{px + sx*0.035, cowlTopY + 0.18, frontPostBotZ - 0.04},
			mfklfV3{px + sx*0.035, cowlTopY + 0.54, frontPostBotZ - 0.12},
			0.014, 0.014, 8, true, true,
		)
	}
	// Front & rear roof headers + protective overhead slats.
	parts.darkSteel.addBox(mfklfV3{0, roofY, frontPostTopZ}, mfklfV3{cageW + postThick*0.5, postThick * 0.55, postThick * 0.6})
	parts.darkSteel.addBox(mfklfV3{0, roofY, rearPostTopZ}, mfklfV3{cageW + postThick*0.5, postThick * 0.55, postThick * 0.6})
	slatCount := 7
	for i := 1; i < slatCount; i++ {
		f := float64(i) / float64(slatCount)
		sz := rearPostTopZ + f*(frontPostTopZ-rearPostTopZ)
		parts.darkSteel.addBox(mfklfV3{0, roofY + 0.005, sz}, mfklfV3{cageW - 0.02, 0.014, 0.018})
	}
	// Longitudinal center roof spine.
	parts.darkSteel.addBox(mfklfV3{0, roofY + 0.006, (rearPostTopZ + frontPostTopZ) * 0.5}, mfklfV3{0.022, 0.016, math.Abs(frontPostTopZ-rearPostTopZ) * 0.5})

	// Roof amber beacon & front LED mast work floodlights.
	mfklfAddBeacon(parts, mfklfV3{0, roofY + postThick*0.5, rearPostTopZ + 0.10}, 1.0)
	for _, sx := range []float64{-1, 1} {
		mfklfAddWorkLight(parts, mfklfV3{sx * (cageW - 0.04), roofY - 0.09, frontPostTopZ + 0.04}, 1.0, 1.0)
	}

	// Twin-stage vertical lift mast at front (+Z).
	mastBotY := frontTireR * 0.55
	outerMastH := H * 0.96
	mastHalfW := W * 0.28
	railW := 0.072
	railD := 0.115

	// Outer fixed mast C-channels.
	for _, sx := range []float64{-1, 1} {
		mx := sx * mastHalfW
		parts.darkSteel.addBoxMinMax(
			mfklfV3{mx - railW*0.5, mastBotY, mastZ - railD*0.5},
			mfklfV3{mx + railW*0.5, mastBotY + outerMastH, mastZ + railD*0.5},
		)
	}
	// Outer mast cross-ties.
	for _, yf := range []float64{0.08, 0.52, 0.96} {
		ty := mastBotY + yf*outerMastH
		parts.darkSteel.addBox(mfklfV3{0, ty, mastZ - 0.015}, mfklfV3{mastHalfW, 0.045, 0.032})
	}

	// Inner telescoping mast stage (extends upward once lift > 0.45).
	stage2Ext := math.Max(0, (lift-0.45)/0.55) * (outerMastH * 0.58)
	innerBotY := mastBotY + 0.06 + stage2Ext
	innerTopY := mastBotY + outerMastH - 0.04 + stage2Ext
	innerHalfW := mastHalfW - railW*0.92
	for _, sx := range []float64{-1, 1} {
		mx := sx * innerHalfW
		parts.darkSteel.addBoxMinMax(
			mfklfV3{mx - railW*0.38, innerBotY, mastZ - railD*0.36},
			mfklfV3{mx + railW*0.38, innerTopY, mastZ + railD*0.36},
		)
	}
	parts.darkSteel.addBox(mfklfV3{0, innerTopY - 0.04, mastZ}, mfklfV3{innerHalfW, 0.038, 0.028})

	// Central chrome hydraulic lift cylinder & piston rod.
	cylTopY := mastBotY + outerMastH*0.86
	parts.darkSteel.addCylinder(mfklfV3{0, mastBotY + 0.08, mastZ - 0.01}, mfklfV3{0, cylTopY, mastZ - 0.01}, 0.046, 0.046, 12, true, true)
	parts.chrome.addCylinder(mfklfV3{0, cylTopY, mastZ - 0.01}, mfklfV3{0, innerTopY - 0.04, mastZ - 0.01}, 0.028, 0.028, 12, true, true)

	// Dual chrome hydraulic tilt cylinders linking chassis to mast.
	for _, sx := range []float64{-1, 1} {
		tx := sx * (mastHalfW * 0.78)
		pChassis := mfklfV3{tx, deckY - 0.06, frontAxleZ - 0.08}
		pMast := mfklfV3{tx, deckY + 0.04, mastZ - railD*0.5}
		pMid := mfklfAdd(pChassis, mfklfScale(mfklfSub(pMast, pChassis), 0.55))
		parts.darkSteel.addCylinder(pChassis, pMid, 0.036, 0.036, 10, true, true)
		parts.chrome.addCylinder(pMid, pMast, 0.020, 0.020, 10, true, true)
	}

	// Fork carriage & forged L-shaped forks.
	minForkY := 0.065
	maxForkY := mastBotY + outerMastH*0.82 + stage2Ext
	forkY := minForkY + lift*(maxForkY-minForkY)
	carriageW := W * 0.84
	mfklfAddForkCarriage(parts, mfklfV3{0, forkY, mastZ + railD*0.5}, carriageW, forkLen, 0.045, 0.11, 0.56, opts.Pallet, rng)
}

// -----------------------------------------------------------------------------
// Style 2: Narrow-Aisle High-Bay Reach Truck
// -----------------------------------------------------------------------------

func mfklfBuildReach(parts *mfklfParts, opts mfklfOptions, rng *mfklfRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	lift := opts.Lift

	// Reach truck is narrower and sleeker with forward straddle outrigger legs.
	bodyHalfW := W * 0.46
	forkLen := D * 0.34
	legLen := D * 0.36
	bodyLen := D * 0.42
	mastZ := D * 0.08
	rearZ := mastZ - bodyLen
	legTipZ := mastZ + legLen

	// Rear drive wheel (large) + caster wheel under power compartment.
	driveR := math.Min(H*0.095, 0.22)
	driveW := W * 0.14
	mfklfAddWheel(parts, mfklfV3{-bodyHalfW * 0.45, driveR, rearZ + driveR*1.35}, driveR, driveW, 0, 0, 18)
	mfklfAddWheel(parts, mfklfV3{bodyHalfW * 0.52, driveR * 0.72, rearZ + driveR*1.25}, driveR*0.72, driveW*0.75, 0, 0, 16)

	// Extended forward stabilizer outrigger straddle legs with dual load rollers at tips.
	rollerR := math.Min(driveR*0.52, 0.105)
	legW := W * 0.11
	legH := rollerR * 1.45
	legX := bodyHalfW - legW*0.5
	for _, sx := range []float64{-1, 1} {
		lx := sx * legX
		parts.darkSteel.addBoxMinMax(
			mfklfV3{lx - legW*0.5, rollerR * 0.45, mastZ - 0.14},
			mfklfV3{lx + legW*0.5, rollerR*0.45 + legH, legTipZ},
		)
		// Rounded/beveled bumper cap at leg tip.
		parts.bodyPaint.addBox(mfklfV3{lx, rollerR*0.45 + legH*0.55, legTipZ + 0.03}, mfklfV3{legW * 0.52, legH * 0.46, 0.035})
		// Tandem polyurethane load wheels tucked inside straddle leg tip.
		mfklfAddWheel(parts, mfklfV3{lx, rollerR, legTipZ - rollerR*1.1}, rollerR, legW*0.76, 0, 0, 14)
		mfklfAddWheel(parts, mfklfV3{lx, rollerR, legTipZ - rollerR*3.4}, rollerR, legW*0.76, 0, 0, 14)
	}

	// Compact crimson lower chassis + tall battery/power bay behind the mast.
	deckY := driveR * 1.25
	bayTopY := deckY + H*0.44
	parts.bodyPaint.addBoxMinMax(
		mfklfV3{-bodyHalfW, driveR * 0.45, rearZ},
		mfklfV3{bodyHalfW, deckY + 0.04, mastZ + 0.06},
	)
	// Battery compartment housing (right/front side of body).
	parts.bodyPaint.addBoxMinMax(
		mfklfV3{-bodyHalfW, deckY, mastZ - bodyLen*0.46},
		mfklfV3{bodyHalfW, bayTopY, mastZ - 0.02},
	)
	// Battery bay top cover & recessed service louvers.
	parts.darkSteel.addBoxMinMax(
		mfklfV3{-bodyHalfW * 0.94, bayTopY, mastZ - bodyLen*0.44},
		mfklfV3{bodyHalfW * 0.94, bayTopY + 0.035, mastZ - 0.05},
	)
	// Rear bumper guard around stand-up operator compartment.
	rearWallH := deckY + H*0.42
	parts.bodyPaint.addBoxMinMax(
		mfklfV3{-bodyHalfW, deckY, rearZ},
		mfklfV3{bodyHalfW * 0.82, rearWallH, rearZ + 0.14},
	)
	parts.bodyPaint.addBoxMinMax(
		mfklfV3{-bodyHalfW, deckY, rearZ},
		mfklfV3{-bodyHalfW + 0.12, rearWallH, mastZ - bodyLen*0.46},
	)
	// Rear rubber bumper strip.
	parts.rubber.addBox(mfklfV3{0, driveR * 0.95, rearZ - 0.025}, mfklfV3{bodyHalfW * 0.92, 0.065, 0.028})

	// Stand-up side-facing operator compartment: cushioned hip/backrest pad, floor mat, tiller & joystick console.
	parts.vinyl.addBoxMinMax(
		mfklfV3{-bodyHalfW + 0.13, deckY + 0.03, rearZ + 0.15},
		mfklfV3{bodyHalfW * 0.85, deckY + 0.06, mastZ - bodyLen*0.48},
	)
	// Cushioned hip/backrest bolster along rear-left corner.
	parts.vinyl.addBox(mfklfV3{-bodyHalfW + 0.16, rearWallH - 0.18, (rearZ + mastZ - bodyLen*0.46) * 0.5}, mfklfV3{0.055, 0.22, bodyLen * 0.22})
	parts.vinyl.addBox(mfklfV3{0, rearWallH - 0.14, rearZ + 0.18}, mfklfV3{bodyHalfW * 0.62, 0.18, 0.055})

	// Angled operator control console & mini steering tiller + multifunction joystick.
	consoleZ := mastZ - bodyLen*0.48
	parts.darkSteel.addBox(mfklfV3{0.06, bayTopY - 0.02, consoleZ - 0.06}, mfklfV3{bodyHalfW * 0.72, 0.09, 0.12})
	parts.glass.addBox(mfklfV3{0.0, bayTopY + 0.075, consoleZ - 0.04}, mfklfV3{0.12, 0.012, 0.065})
	// Mini steering tiller wheel on left of console.
	tillerC := mfklfV3{-0.20, bayTopY + 0.11, consoleZ - 0.08}
	parts.chrome.addCylinder(mfklfV3{-0.20, bayTopY + 0.04, consoleZ - 0.08}, tillerC, 0.016, 0.016, 8, true, true)
	parts.vinyl.addCylinder(tillerC, mfklfAdd(tillerC, mfklfV3{0, 0.025, 0}), 0.095, 0.095, 14, true, true)
	// Multifunction joystick on right of console.
	joyBase := mfklfV3{0.22, bayTopY + 0.05, consoleZ - 0.08}
	joyTop := mfklfV3{0.22, bayTopY + 0.19, consoleZ - 0.11}
	parts.chrome.addCylinder(joyBase, joyTop, 0.010, 0.010, 8, true, true)
	parts.vinyl.addBox(joyTop, mfklfV3{0.026, 0.042, 0.026})

	// Cantilevered overhead ROPS guard cage with open right-side entry.
	roofY := H
	cageW := bodyHalfW * 0.90
	frontTopZ := mastZ - 0.12
	rearTopZ := rearZ + 0.12
	// Rear-left & front-left vertical pillars, plus front-right pillar.
	parts.darkSteel.addBeam(mfklfV3{-cageW, rearWallH - 0.02, rearTopZ}, mfklfV3{-cageW, roofY, rearTopZ}, 0.052, 0.052)
	parts.darkSteel.addBeam(mfklfV3{-cageW, bayTopY - 0.02, frontTopZ}, mfklfV3{-cageW, roofY, frontTopZ}, 0.052, 0.052)
	parts.darkSteel.addBeam(mfklfV3{cageW, bayTopY - 0.02, frontTopZ}, mfklfV3{cageW, roofY, frontTopZ}, 0.052, 0.052)
	// Roof perimeter frame & protective slats.
	parts.darkSteel.addBeam(mfklfV3{-cageW, roofY, rearTopZ}, mfklfV3{-cageW, roofY, frontTopZ}, 0.052, 0.056)
	parts.darkSteel.addBeam(mfklfV3{cageW, roofY, rearTopZ}, mfklfV3{cageW, roofY, frontTopZ}, 0.052, 0.056)
	parts.darkSteel.addBox(mfklfV3{0, roofY, frontTopZ}, mfklfV3{cageW + 0.025, 0.028, 0.032})
	parts.darkSteel.addBox(mfklfV3{0, roofY, rearTopZ}, mfklfV3{cageW + 0.025, 0.028, 0.032})
	for i := 1; i < 6; i++ {
		sz := rearTopZ + (float64(i)/6.0)*(frontTopZ-rearTopZ)
		parts.darkSteel.addBox(mfklfV3{0, roofY + 0.005, sz}, mfklfV3{cageW - 0.02, 0.014, 0.016})
	}

	// Roof amber beacon, twin LED work lights, and rear blue safety spotter lamp.
	mfklfAddBeacon(parts, mfklfV3{0, roofY + 0.028, (rearTopZ + frontTopZ) * 0.5}, 0.92)
	for _, sx := range []float64{-1, 1} {
		mfklfAddWorkLight(parts, mfklfV3{sx * (cageW - 0.05), roofY - 0.075, frontTopZ + 0.04}, 1.0, 0.90)
	}
	// Blue floor safety spotter lamp housing on rear overhead guard facing downward/rearward.
	spotPos := mfklfV3{0, roofY - 0.06, rearTopZ - 0.04}
	parts.darkSteel.addBox(spotPos, mfklfV3{0.055, 0.040, 0.040})
	parts.spotter.addBox(mfklfV3{spotPos[0], spotPos[1] - 0.01, spotPos[2] - 0.042}, mfklfV3{0.042, 0.028, 0.008})

	// Tall double-stage high-bay vertical mast.
	mastBotY := driveR * 0.55
	outerMastH := H * 1.18
	mastHalfW := bodyHalfW * 0.72
	railW := 0.068
	railD := 0.11

	for _, sx := range []float64{-1, 1} {
		mx := sx * mastHalfW
		parts.darkSteel.addBoxMinMax(
			mfklfV3{mx - railW*0.5, mastBotY, mastZ - railD*0.5},
			mfklfV3{mx + railW*0.5, mastBotY + outerMastH, mastZ + railD*0.5},
		)
	}
	for _, yf := range []float64{0.08, 0.48, 0.96} {
		parts.darkSteel.addBox(mfklfV3{0, mastBotY + yf*outerMastH, mastZ - 0.012}, mfklfV3{mastHalfW, 0.042, 0.028})
	}

	stage2Ext := math.Max(0, (lift-0.35)/0.65) * (outerMastH * 0.65)
	innerBotY := mastBotY + 0.08 + stage2Ext
	innerTopY := mastBotY + outerMastH - 0.04 + stage2Ext
	innerHalfW := mastHalfW - railW*0.92
	for _, sx := range []float64{-1, 1} {
		mx := sx * innerHalfW
		parts.darkSteel.addBoxMinMax(
			mfklfV3{mx - railW*0.36, innerBotY, mastZ - railD*0.35},
			mfklfV3{mx + railW*0.36, innerTopY, mastZ + railD*0.35},
		)
	}
	parts.darkSteel.addBox(mfklfV3{0, innerTopY - 0.04, mastZ}, mfklfV3{innerHalfW, 0.036, 0.026})

	// Central chrome hydraulic lift cylinder & piston.
	cylTopY := mastBotY + outerMastH*0.85
	parts.darkSteel.addCylinder(mfklfV3{0, mastBotY + 0.08, mastZ - 0.01}, mfklfV3{0, cylTopY, mastZ - 0.01}, 0.044, 0.044, 12, true, true)
	parts.chrome.addCylinder(mfklfV3{0, cylTopY, mastZ - 0.01}, mfklfV3{0, innerTopY - 0.04, mastZ - 0.01}, 0.026, 0.026, 12, true, true)

	// Scissor pantograph reach mechanism extending fork carriage forward.
	minForkY := 0.07
	maxForkY := mastBotY + outerMastH*0.84 + stage2Ext
	forkY := minForkY + lift*(maxForkY-minForkY)
	reachExt := 0.24 + lift*0.18
	scisBackZ := mastZ + railD*0.5
	scisFrontZ := scisBackZ + reachExt

	for _, sx := range []float64{-1, 1} {
		px := sx * (innerHalfW * 0.72)
		// Crossed scissor arms.
		parts.darkSteel.addBeam(mfklfV3{px, forkY + 0.08, scisBackZ}, mfklfV3{px, forkY + 0.36, scisFrontZ}, 0.026, 0.042)
		parts.darkSteel.addBeam(mfklfV3{px, forkY + 0.36, scisBackZ}, mfklfV3{px, forkY + 0.08, scisFrontZ}, 0.026, 0.042)
	}
	// Chrome reach actuator cylinder.
	parts.chrome.addCylinder(mfklfV3{0, forkY + 0.22, scisBackZ}, mfklfV3{0, forkY + 0.22, scisFrontZ}, 0.022, 0.022, 10, true, true)

	carriageW := W * 0.80
	mfklfAddForkCarriage(parts, mfklfV3{0, forkY, scisFrontZ}, carriageW, forkLen, 0.042, 0.10, 0.62, opts.Pallet, rng)
}

// -----------------------------------------------------------------------------
// Style 3: Rough-Terrain 4x4 Telescopic Telehandler Forklift
// -----------------------------------------------------------------------------

func mfklfBuildTelehandler(parts *mfklfParts, opts mfklfOptions, rng *mfklfRNG) {
	W := opts.Width * 1.38
	D := opts.Depth * 1.22
	H := opts.Height
	lift := opts.Lift

	// Oversized 4x4 deep-lugged off-road tires.
	tireR := math.Min(H*0.24, 0.56)
	tireW := W * 0.19
	lugDepth := tireR * 0.065
	wheelX := W*0.5 - tireW*0.5

	forkLen := D * 0.25
	chassisLen := D * 0.68
	frontAxleZ := chassisLen * 0.32
	rearAxleZ := -chassisLen * 0.34

	for _, sx := range []float64{-1, 1} {
		mfklfAddWheel(parts, mfklfV3{sx * wheelX, tireR, frontAxleZ}, tireR, tireW, 18, lugDepth, 22)
		mfklfAddWheel(parts, mfklfV3{sx * wheelX, tireR, rearAxleZ}, tireR, tireW, 18, lugDepth, 22)
	}

	// Heavy off-road axles & differential housings.
	for _, az := range []float64{frontAxleZ, rearAxleZ} {
		parts.darkSteel.addCylinder(mfklfV3{-wheelX, tireR, az}, mfklfV3{wheelX, tireR, az}, tireR*0.18, tireR*0.18, 10, false, false)
		parts.darkSteel.addCylinder(mfklfV3{-0.14, tireR, az}, mfklfV3{0.14, tireR, az}, tireR*0.28, tireR*0.28, 10, true, true)
	}

	// High-clearance heavy steel lower chassis frame + front/rear counterweight bumpers.
	chassisBotY := tireR * 0.78
	chassisTopY := tireR * 1.62
	chassisHalfW := W * 0.34
	parts.darkSteel.addBoxMinMax(
		mfklfV3{-chassisHalfW, chassisBotY, rearAxleZ - tireR*0.95},
		mfklfV3{chassisHalfW, chassisTopY, frontAxleZ + tireR*0.88},
	)
	// Yellow painted heavy rear counterweight & front frame nose.
	parts.bodyPaint.addBoxMinMax(
		mfklfV3{-chassisHalfW * 1.15, chassisBotY + 0.06, rearAxleZ - tireR*1.08},
		mfklfV3{chassisHalfW * 1.15, chassisTopY + 0.18, rearAxleZ - tireR*0.35},
	)
	parts.bodyPaint.addBoxMinMax(
		mfklfV3{-chassisHalfW * 1.05, chassisBotY + 0.08, frontAxleZ + tireR*0.35},
		mfklfV3{chassisHalfW * 1.05, chassisTopY + 0.06, frontAxleZ + tireR*0.95},
	)
	// Steel mudguards over all 4 tires.
	for _, sx := range []float64{-1, 1} {
		for _, az := range []float64{frontAxleZ, rearAxleZ} {
			parts.darkSteel.addBox(mfklfV3{sx * wheelX, tireR*2.0 + 0.07, az}, mfklfV3{tireW * 0.54, 0.024, tireR * 0.72})
		}
	}

	// Side-mounted enclosed glazed operator cab on the left (-X).
	cabMinX := -W * 0.44
	cabMaxX := -W * 0.04
	cabBotY := chassisTopY - 0.05
	cabTopY := H
	cabBackZ := rearAxleZ + tireR*0.25
	cabFrontZ := frontAxleZ + tireR*0.22
	cabW := cabMaxX - cabMinX
	cabMidX := (cabMinX + cabMaxX) * 0.5
	cabMidZ := (cabBackZ + cabFrontZ) * 0.5

	// Lower painted cab door/body tub.
	beltY := cabBotY + (cabTopY-cabBotY)*0.40
	parts.bodyPaint.addBoxMinMax(mfklfV3{cabMinX, cabBotY, cabBackZ}, mfklfV3{cabMaxX, beltY, cabFrontZ})
	// Cab roof cap.
	parts.bodyPaint.addBoxMinMax(mfklfV3{cabMinX - 0.02, cabTopY - 0.08, cabBackZ - 0.02}, mfklfV3{cabMaxX + 0.02, cabTopY, cabFrontZ + 0.04})

	// 4 ROPS cab corner pillars.
	pT := 0.048
	for _, cx := range []float64{cabMinX + pT*0.5, cabMaxX - pT*0.5} {
		for _, cz := range []float64{cabBackZ + pT*0.5, cabFrontZ - pT*0.5} {
			parts.darkSteel.addBoxMinMax(mfklfV3{cx - pT*0.5, beltY, cz - pT*0.5}, mfklfV3{cx + pT*0.5, cabTopY - 0.08, cz + pT*0.5})
		}
	}
	// Tinted safety glass windows (front windshield, rear, left door, right side).
	winMidY := (beltY + cabTopY - 0.08) * 0.5
	winHalfH := (cabTopY - 0.08 - beltY) * 0.46
	parts.glass.addBox(mfklfV3{cabMidX, winMidY, cabFrontZ - 0.015}, mfklfV3{cabW*0.5 - pT, winHalfH, 0.010})
	parts.glass.addBox(mfklfV3{cabMidX, winMidY, cabBackZ + 0.015}, mfklfV3{cabW*0.5 - pT, winHalfH, 0.010})
	parts.glass.addBox(mfklfV3{cabMinX + 0.015, winMidY, cabMidZ}, mfklfV3{0.010, winHalfH, (cabFrontZ-cabBackZ)*0.5 - pT})
	parts.glass.addBox(mfklfV3{cabMaxX - 0.015, winMidY, cabMidZ}, mfklfV3{0.010, winHalfH, (cabFrontZ-cabBackZ)*0.5 - pT})

	// Interior seat & steering wheel inside glazed cab.
	mfklfAddOperatorSeat(parts, mfklfV3{cabMidX, cabBotY + 0.12, cabMidZ - 0.16}, 0.85)
	mfklfAddSteeringAndLevers(parts, mfklfV3{cabMidX, cabBotY + 0.10, cabMidZ + 0.24}, 0.80)

	// Roof amber beacon & dual cab work floodlights.
	mfklfAddBeacon(parts, mfklfV3{cabMidX, cabTopY, cabBackZ + 0.22}, 1.05)
	mfklfAddWorkLight(parts, mfklfV3{cabMinX + 0.12, cabTopY - 0.04, cabFrontZ + 0.05}, 1.0, 1.05)
	mfklfAddWorkLight(parts, mfklfV3{cabMaxX - 0.12, cabTopY - 0.04, cabFrontZ + 0.05}, 1.0, 1.05)

	// Right-side (+X) engine bay housing with sloped hood, vents, & vertical exhaust stack.
	engMinX := W * 0.08
	engMaxX := W * 0.44
	engTopY := chassisTopY + (H-chassisTopY)*0.48
	parts.bodyPaint.addBoxMinMax(mfklfV3{engMinX, chassisTopY - 0.06, rearAxleZ - 0.10}, mfklfV3{engMaxX, engTopY, frontAxleZ + 0.08})
	// Dark cooling grille slats on engine bay side.
	for i := 0; i < 4; i++ {
		ly := chassisTopY + 0.10 + float64(i)*0.085
		parts.darkSteel.addBox(mfklfV3{engMaxX + 0.008, ly, (rearAxleZ + frontAxleZ) * 0.5}, mfklfV3{0.012, 0.022, (frontAxleZ - rearAxleZ) * 0.36})
	}
	// Vertical exhaust pipe stack.
	exX := engMaxX - 0.08
	exZ := rearAxleZ + 0.06
	parts.darkSteel.addCylinder(mfklfV3{exX, engTopY, exZ}, mfklfV3{exX, engTopY + 0.48, exZ}, 0.036, 0.032, 10, true, true)
	parts.alloy.addCylinder(mfklfV3{exX, engTopY + 0.48, exZ}, mfklfV3{exX + 0.04, engTopY + 0.58, exZ - 0.04}, 0.032, 0.032, 10, true, true)

	// Rear boom turret pedestal (between cab and engine bay, slightly right of center).
	boomX := W * 0.04
	pivotY := chassisTopY + 0.46
	pivotZ := rearAxleZ - 0.18
	for _, sx := range []float64{-1, 1} {
		parts.bodyPaint.addBoxMinMax(
			mfklfV3{boomX + sx*0.16 - 0.04, chassisTopY - 0.04, pivotZ - 0.18},
			mfklfV3{boomX + sx*0.16 + 0.04, pivotY + 0.14, pivotZ + 0.24},
		)
	}
	parts.chrome.addCylinder(mfklfV3{boomX - 0.22, pivotY, pivotZ}, mfklfV3{boomX + 0.22, pivotY, pivotZ}, 0.048, 0.048, 12, true, true)

	// Telescopic angled boom pitching upward and extending with -lift (0.0..1.0).
	boomPitchDeg := -8.0 + lift*44.0
	boomPitch := boomPitchDeg * math.Pi / 180.0
	boomDir := mfklfV3{0, math.Sin(boomPitch), math.Cos(boomPitch)}
	boomUp := mfklfV3{0, math.Cos(boomPitch), -math.Sin(boomPitch)}
	boomRight := mfklfV3{1, 0, 0}

	outerBoomLen := chassisLen * 0.92
	innerBoomExt := 0.28 + lift*(chassisLen*0.58)
	pivot := mfklfV3{boomX, pivotY, pivotZ}

	// Outer box-section painted boom.
	outerCenter := mfklfAdd(pivot, mfklfScale(boomDir, outerBoomLen*0.5))
	parts.bodyPaint.addOrientedBox(outerCenter, boomRight, boomUp, boomDir, mfklfV3{0.145, 0.175, outerBoomLen * 0.5})
	// Reinforced steel collar at outer boom mouth.
	outerTip := mfklfAdd(pivot, mfklfScale(boomDir, outerBoomLen))
	parts.darkSteel.addOrientedBox(outerTip, boomRight, boomUp, boomDir, mfklfV3{0.16, 0.19, 0.07})

	// Inner telescoping dark-steel boom stage.
	innerStart := mfklfAdd(pivot, mfklfScale(boomDir, outerBoomLen*0.55))
	innerTip := mfklfAdd(outerTip, mfklfScale(boomDir, innerBoomExt))
	innerLen := mfklfLen(mfklfSub(innerTip, innerStart))
	innerCenter := mfklfScale(mfklfAdd(innerStart, innerTip), 0.5)
	parts.darkSteel.addOrientedBox(innerCenter, boomRight, boomUp, boomDir, mfklfV3{0.11, 0.135, innerLen * 0.5})

	// Large underslung hydraulic boom lift cylinder (chassis to underside of outer boom).
	cylBase := mfklfV3{boomX, chassisTopY - 0.02, (rearAxleZ + frontAxleZ) * 0.55}
	cylAttach := mfklfAdd(mfklfAdd(pivot, mfklfScale(boomDir, outerBoomLen*0.52)), mfklfScale(boomUp, -0.17))
	cylMid := mfklfAdd(cylBase, mfklfScale(mfklfSub(cylAttach, cylBase), 0.55))
	parts.darkSteel.addCylinder(cylBase, cylMid, 0.068, 0.068, 12, true, true)
	parts.chrome.addCylinder(cylMid, cylAttach, 0.042, 0.042, 12, true, true)

	// Self-leveling boom nose quick-coupler head keeping pallet forks horizontal.
	headCenter := mfklfAdd(innerTip, mfklfV3{0, -0.14, 0.08})
	parts.darkSteel.addBox(headCenter, mfklfV3{0.16, 0.18, 0.12})
	parts.chrome.addCylinder(mfklfV3{headCenter[0] - 0.19, headCenter[1], headCenter[2]}, mfklfV3{headCenter[0] + 0.19, headCenter[1], headCenter[2]}, 0.036, 0.036, 10, true, true)

	// Level fork carriage & forged pallet forks at boom tip (clamped safely above ground y >= 0.08).
	forkY := math.Max(0.08, headCenter[1]-0.24)
	carriageW := W * 0.66
	mfklfAddForkCarriage(parts, mfklfV3{boomX, forkY, headCenter[2] + 0.10}, carriageW, forkLen, 0.048, 0.12, 0.58, opts.Pallet, rng)
}

// -----------------------------------------------------------------------------
// Grounding, Material Assembly & GLB Export
// -----------------------------------------------------------------------------

func mfklfBuild(opts mfklfOptions) (*scenemodel.Built, mfklfReport, error) {
	if !mfklfValidStyle(opts.Style) {
		return nil, mfklfReport{}, fmt.Errorf("gen mesh forklifttruck: invalid style %q", opts.Style)
	}

	rng := mfklfNewRNG(opts.Seed)
	parts := mfklfNewParts()

	switch opts.Style {
	case "reach":
		mfklfBuildReach(parts, opts, rng)
	case "telehandler":
		mfklfBuildTelehandler(parts, opts, rng)
	default:
		mfklfBuildWarehouse(parts, opts, rng)
	}

	// Ground all geometry so the lowest tire contact point rests cleanly at y = 0.
	minY := math.Inf(1)
	for _, m := range parts.allMeshes() {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, m := range parts.allMeshes() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	// Style-specific body paint PBR material.
	var bodyMat scenemodel.Material
	switch opts.Style {
	case "reach":
		bodyMat = scenemodel.Material{
			Name:      "forklift_crimson_enamel",
			BaseColor: math3d.Vec4{X: 0.77, Y: 0.14, Z: 0.16, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.22,
		}
	case "telehandler":
		bodyMat = scenemodel.Material{
			Name:      "forklift_construction_yellow",
			BaseColor: math3d.Vec4{X: 0.89, Y: 0.66, Z: 0.09, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.15,
		}
	default:
		bodyMat = scenemodel.Material{
			Name:      "forklift_safety_orange",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.38, Z: 0.08, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.18,
		}
	}

	workLightMat := scenemodel.Material{
		Name:      "forklift_led_worklight",
		BaseColor: math3d.Vec4{X: 0.82, Y: 0.86, Z: 0.90, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.05,
	}
	beaconMat := scenemodel.Material{
		Name:      "forklift_amber_beacon",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.50, Z: 0.08, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.04,
	}
	spotterMat := scenemodel.Material{
		Name:      "forklift_blue_spotter",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.45, Z: 0.86, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.05,
	}
	if opts.Lit {
		workLightMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.99, Z: 1.0, W: 1.0}
		workLightMat.Emissive = math3d.Vec3{X: 2.8, Y: 2.9, Z: 3.1}
		workLightMat.Roughness = 0.12

		beaconMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.68, Z: 0.14, W: 1.0}
		beaconMat.Emissive = math3d.Vec3{X: 3.0, Y: 1.55, Z: 0.18}
		beaconMat.Roughness = 0.14

		spotterMat.BaseColor = math3d.Vec4{X: 0.28, Y: 0.68, Z: 1.0, W: 1.0}
		spotterMat.Emissive = math3d.Vec3{X: 0.45, Y: 1.65, Z: 3.2}
		spotterMat.Roughness = 0.12
	}

	type mfklfEntry struct {
		sub *mfklfMesh
		mat scenemodel.Material
	}
	entries := []mfklfEntry{
		{sub: parts.bodyPaint, mat: bodyMat},
		{
			sub: parts.darkSteel,
			mat: scenemodel.Material{
				Name:      "forklift_gunmetal_steel",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.82,
			},
		},
		{
			sub: parts.chrome,
			mat: scenemodel.Material{
				Name:      "forklift_hydraulic_chrome",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.91, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.96,
			},
		},
		{
			sub: parts.rubber,
			mat: scenemodel.Material{
				Name:      "forklift_tire_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: parts.vinyl,
			mat: scenemodel.Material{
				Name:      "forklift_operator_vinyl",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.04,
			},
		},
		{
			sub: parts.alloy,
			mat: scenemodel.Material{
				Name:      "forklift_wheel_rim",
				BaseColor: math3d.Vec4{X: 0.50, Y: 0.53, Z: 0.56, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.78,
			},
		},
		{
			sub: parts.glass,
			mat: scenemodel.Material{
				Name:        "forklift_cab_glass",
				BaseColor:   math3d.Vec4{X: 0.62, Y: 0.74, Z: 0.80, W: 0.38},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: parts.wood,
			mat: scenemodel.Material{
				Name:      "forklift_pallet_pine",
				BaseColor: math3d.Vec4{X: 0.55, Y: 0.42, Z: 0.28, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.0,
			},
		},
		{
			sub: parts.cardboard,
			mat: scenemodel.Material{
				Name:      "forklift_cargo_crate",
				BaseColor: math3d.Vec4{X: 0.65, Y: 0.49, Z: 0.32, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{sub: parts.workLight, mat: workLightMat},
		{sub: parts.beacon, mat: beaconMat},
		{sub: parts.spotter, mat: spotterMat},
	}

	sceneParts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("forklifttruck")
	if err := root.AddChild(node); err != nil {
		return nil, mfklfReport{}, fmt.Errorf("gen mesh forklifttruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"forklifttruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "forklifttruck",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range sceneParts {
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

	rep := mfklfReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lift:        opts.Lift,
		Pallet:      opts.Pallet,
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(sceneParts),
		Materials:   matNames,
		BoundsMin:   mfklfCleanVec3(bMin),
		BoundsMax:   mfklfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfklfCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mfklfWriteGLB(outPath string, opts mfklfOptions) (mfklfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfklfReport{}, errors.New("gen mesh forklifttruck: output path is required")
	}

	built, rep, err := mfklfBuild(opts)
	if err != nil {
		return mfklfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfklfReport{}, fmt.Errorf("gen mesh forklifttruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfklfReport{}, fmt.Errorf("gen mesh forklifttruck: mkdir: %w", err)
	}
	if err := mfklfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfklfReport{}, fmt.Errorf("gen mesh forklifttruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfklfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshforklifttruck-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
