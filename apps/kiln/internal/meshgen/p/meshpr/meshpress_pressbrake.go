package meshpr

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// mprsbCommand builds the brake, stamping-flywheel and hframe styles of kiln gen mesh press, the models kiln gen mesh pressbrake made before it was merged into press.
var mprsbCommand = &clikit.Command{
	Name:   "meshpress",
	Define: mprsbDefine,
}

const (
	mprsbDefaultStyle  = "hydraulic"
	mprsbDefaultWidth  = 2.60
	mprsbDefaultDepth  = 1.45
	mprsbDefaultHeight = 2.45
	mprsbDefaultStroke = 0.25
	mprsbDefaultSeed   = int64(1)

	mprsbMinWidth  = 0.65
	mprsbMaxWidth  = 5.50
	mprsbMinDepth  = 0.55
	mprsbMaxDepth  = 3.50
	mprsbMinHeight = 1.20
	mprsbMaxHeight = 4.20
)

type mprsbOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Stroke   float64
	Lit      bool
	Material string
	Seed     int64
}

type mprsbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Stroke      float64    `json:"stroke"`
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

type mprsbResult struct {
	clikit.Result
	mprsbReport
}

func mprsbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		stroke   float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprsbDefaultStyle, "press `style`: hydraulic, stamping, or hframe")
	fs.Float64Var(&width, "width", mprsbDefaultWidth, "overall machine width along X in `metres` (0.65..5.5)")
	fs.Float64Var(&depth, "depth", mprsbDefaultDepth, "overall frame depth along Z in `metres` (0.55..3.5)")
	fs.Float64Var(&height, "height", mprsbDefaultHeight, "overall machine height along Y in `metres` (1.2..4.2)")
	fs.Float64Var(&stroke, "stroke", mprsbDefaultStroke, "ram stroke closure `ratio` from 0.0 (open) to 1.0 (closed)")
	fs.BoolVar(&lit, "lit", true, "enable glowing CNC HMI screen, status indicator lamps, and work-zone LED")
	fs.StringVar(&material, "material", "", "material `preset`: industrial, vintage, workshop, safety, or weathered (empty selects style default)")
	fs.Int64Var(&seed, "seed", mprsbDefaultSeed, "deterministic PRNG `seed` for subtle tooling, hose, and workpiece variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh press takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh press needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mprsbValidStyle(style) {
			return clikit.Usagef("-style must be hydraulic, stamping, or hframe, got %q", style)
		}
		if !mprsbInRange(width, mprsbMinWidth, mprsbMaxWidth) {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mprsbMinWidth, mprsbMaxWidth, width)
		}
		if !mprsbInRange(depth, mprsbMinDepth, mprsbMaxDepth) {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mprsbMinDepth, mprsbMaxDepth, depth)
		}
		if !mprsbInRange(height, mprsbMinHeight, mprsbMaxHeight) {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mprsbMinHeight, mprsbMaxHeight, height)
		}
		if !mprsbInRange(stroke, 0.0, 1.0) {
			return clikit.Usagef("-stroke must be in [0, 1], got %v", stroke)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mprsbDefaultMaterialForStyle(style)
		}
		if !mprsbValidMaterial(material) {
			return clikit.Usagef("-material must be industrial, vintage, workshop, safety, or weathered, got %q", material)
		}

		opts := mprsbOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Stroke:   stroke,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mprsbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprsbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpress"},
			mprsbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, stroke=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Stroke, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mprsbValidStyle(style string) bool {
	switch style {
	case "hydraulic", "stamping", "hframe":
		return true
	default:
		return false
	}
}

func mprsbDefaultMaterialForStyle(style string) string {
	switch style {
	case "stamping":
		return "vintage"
	case "hframe":
		return "workshop"
	default:
		return "industrial"
	}
}

func mprsbValidMaterial(mat string) bool {
	switch mat {
	case "industrial", "vintage", "workshop", "safety", "weathered":
		return true
	default:
		return false
	}
}

func mprsbInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mprsbRNG struct {
	state uint64
}

func mprsbNewRNG(seed int64) *mprsbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprsbRNG{state: s}
}

func (r *mprsbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprsbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mprsbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector Math & Mesh Primitives
// -----------------------------------------------------------------------------

type mprsbV3 [3]float64

func mprsbAdd(a, b mprsbV3) mprsbV3           { return mprsbV3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mprsbSub(a, b mprsbV3) mprsbV3           { return mprsbV3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mprsbScale(a mprsbV3, s float64) mprsbV3 { return mprsbV3{a[0] * s, a[1] * s, a[2] * s} }
func mprsbDot(a, b mprsbV3) float64           { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func mprsbCross(a, b mprsbV3) mprsbV3 {
	return mprsbV3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func mprsbLen(a mprsbV3) float64 { return math.Sqrt(mprsbDot(a, a)) }
func mprsbNorm(a mprsbV3) mprsbV3 {
	l := mprsbLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mprsbV3{0, 1, 0}
	}
	return mprsbScale(a, 1.0/l)
}

func mprsbBasisFromDir(dir mprsbV3) (mprsbV3, mprsbV3, mprsbV3) {
	t := mprsbNorm(dir)
	ref := mprsbV3{0, 1, 0}
	if math.Abs(mprsbDot(t, ref)) > 0.92 {
		ref = mprsbV3{1, 0, 0}
	}
	u := mprsbNorm(mprsbCross(ref, t))
	v := mprsbNorm(mprsbCross(t, u))
	return t, u, v
}

type mprsbMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mprsbParts struct {
	framePaint   *mprsbMesh
	accentPaint  *mprsbMesh
	darkSteel    *mprsbMesh
	toolSteel    *mprsbMesh
	chrome       *mprsbMesh
	safetyYellow *mprsbMesh
	safetyRed    *mprsbMesh
	rubber       *mprsbMesh
	sheetMetal   *mprsbMesh
	screenLit    *mprsbMesh
	statusGreen  *mprsbMesh
	statusRed    *mprsbMesh
}

func mprsbNewParts() *mprsbParts {
	return &mprsbParts{
		framePaint:   &mprsbMesh{},
		accentPaint:  &mprsbMesh{},
		darkSteel:    &mprsbMesh{},
		toolSteel:    &mprsbMesh{},
		chrome:       &mprsbMesh{},
		safetyYellow: &mprsbMesh{},
		safetyRed:    &mprsbMesh{},
		rubber:       &mprsbMesh{},
		sheetMetal:   &mprsbMesh{},
		screenLit:    &mprsbMesh{},
		statusGreen:  &mprsbMesh{},
		statusRed:    &mprsbMesh{},
	}
}

func (p *mprsbParts) allMeshes() []*mprsbMesh {
	return []*mprsbMesh{
		p.framePaint, p.accentPaint, p.darkSteel, p.toolSteel,
		p.chrome, p.safetyYellow, p.safetyRed, p.rubber,
		p.sheetMetal, p.screenLit, p.statusGreen, p.statusRed,
	}
}

func (m *mprsbMesh) addVert(p, n mprsbV3, u, v float64) uint32 {
	n = mprsbNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprsbMesh) addQuadFlat(p0, p1, p2, p3 mprsbV3, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mprsbSub(p1, p0)
	e2 := mprsbSub(p2, p0)
	n := mprsbCross(e1, e2)
	if mprsbLen(n) < 1e-12 {
		e2 = mprsbSub(p3, p0)
		n = mprsbCross(e1, e2)
		if mprsbLen(n) < 1e-12 {
			return
		}
	}
	n = mprsbNorm(n)
	i0 := m.addVert(p0, n, uv0[0], uv0[1])
	i1 := m.addVert(p1, n, uv1[0], uv1[1])
	i2 := m.addVert(p2, n, uv2[0], uv2[1])
	i3 := m.addVert(p3, n, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mprsbMesh) addBox(center, halfExt mprsbV3) {
	m.addOrientedBox(center, mprsbV3{1, 0, 0}, mprsbV3{0, 1, 0}, mprsbV3{0, 0, 1}, halfExt)
}

func (m *mprsbMesh) addBoxMinMax(minP, maxP mprsbV3) {
	c := mprsbV3{(minP[0] + maxP[0]) * 0.5, (minP[1] + maxP[1]) * 0.5, (minP[2] + maxP[2]) * 0.5}
	h := mprsbV3{math.Abs(maxP[0]-minP[0]) * 0.5, math.Abs(maxP[1]-minP[1]) * 0.5, math.Abs(maxP[2]-minP[2]) * 0.5}
	if h[0] < 1e-6 || h[1] < 1e-6 || h[2] < 1e-6 {
		return
	}
	m.addBox(c, h)
}

func (m *mprsbMesh) addOrientedBox(center, ax, ay, az, halfExt mprsbV3) {
	ax = mprsbNorm(ax)
	ay = mprsbNorm(ay)
	az = mprsbNorm(az)
	if mprsbDot(mprsbCross(ax, ay), az) < 0 {
		az = mprsbScale(az, -1)
	}
	hx, hy, hz := halfExt[0], halfExt[1], halfExt[2]
	pt := func(sx, sy, sz float64) mprsbV3 {
		return mprsbAdd(center, mprsbAdd(mprsbScale(ax, sx*hx), mprsbAdd(mprsbScale(ay, sy*hy), mprsbScale(az, sz*hz))))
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
	m.addQuadFlat(c001, c101, c111, c011, u00, u10, u11, u01)
	m.addQuadFlat(c100, c000, c010, c110, u00, u10, u11, u01)
	m.addQuadFlat(c101, c100, c110, c111, u00, u10, u11, u01)
	m.addQuadFlat(c000, c001, c011, c010, u00, u10, u11, u01)
	m.addQuadFlat(c011, c111, c110, c010, u00, u10, u11, u01)
	m.addQuadFlat(c000, c100, c101, c001, u00, u10, u11, u01)
}

// addCylinder builds a capped cylinder/frustum between p0 and p1 with radii r0 and r1.
func (m *mprsbMesh) addCylinder(p0, p1 mprsbV3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := mprsbSub(p1, p0)
	length := mprsbLen(axis)
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	t, u, v := mprsbBasisFromDir(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mprsbAdd(mprsbScale(u, ca), mprsbScale(v, sa))
		n := mprsbNorm(mprsbAdd(radDir, mprsbScale(t, slope)))
		uCoord := float64(i) / float64(segs)
		pos0 := mprsbAdd(p0, mprsbScale(radDir, r0))
		pos1 := mprsbAdd(p1, mprsbScale(radDir, r1))
		ring0[i] = m.addVert(pos0, n, uCoord, 0)
		ring1[i] = m.addVert(pos1, n, uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		a, b := ring0[i], ring0[i+1]
		c, d := ring1[i+1], ring1[i]
		m.indices = append(m.indices, a, b, c, a, c, d)
	}

	// Bottom cap (-t).
	if r0 > 1e-6 {
		nBot := mprsbScale(t, -1)
		cIdx := m.addVert(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mprsbAdd(mprsbScale(u, ca), mprsbScale(v, sa))
			pos := mprsbAdd(p0, mprsbScale(radDir, r0))
			capRing[i] = m.addVert(pos, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[j], capRing[i])
		}
	}

	// Top cap (+t).
	if r1 > 1e-6 {
		nTop := t
		cIdx := m.addVert(p1, nTop, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mprsbAdd(mprsbScale(u, ca), mprsbScale(v, sa))
			pos := mprsbAdd(p1, mprsbScale(radDir, r1))
			capRing[i] = m.addVert(pos, nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[i], capRing[j])
		}
	}
}

// addRing builds a hollow cylindrical ring (e.g. flywheel rim, collar, bearing race) between p0 and p1.
func (m *mprsbMesh) addRing(p0, p1 mprsbV3, rInner, rOuter float64, segs int) {
	if segs < 8 || rOuter <= rInner+1e-6 {
		return
	}
	axis := mprsbSub(p1, p0)
	if mprsbLen(axis) < 1e-6 {
		return
	}
	t, u, v := mprsbBasisFromDir(axis)
	nNeg := mprsbScale(t, -1)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		d0 := mprsbAdd(mprsbScale(u, math.Cos(a0)), mprsbScale(v, math.Sin(a0)))
		d1 := mprsbAdd(mprsbScale(u, math.Cos(a1)), mprsbScale(v, math.Sin(a1)))

		o00 := mprsbAdd(p0, mprsbScale(d0, rOuter))
		o10 := mprsbAdd(p0, mprsbScale(d1, rOuter))
		o11 := mprsbAdd(p1, mprsbScale(d1, rOuter))
		o01 := mprsbAdd(p1, mprsbScale(d0, rOuter))

		i00 := mprsbAdd(p0, mprsbScale(d0, rInner))
		i10 := mprsbAdd(p0, mprsbScale(d1, rInner))
		i11 := mprsbAdd(p1, mprsbScale(d1, rInner))
		i01 := mprsbAdd(p1, mprsbScale(d0, rInner))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer wall
		vo0 := m.addVert(o00, d0, u0, 0)
		vo1 := m.addVert(o10, d1, u1, 0)
		vo2 := m.addVert(o11, d1, u1, 1)
		vo3 := m.addVert(o01, d0, u0, 1)
		m.indices = append(m.indices, vo0, vo1, vo2, vo0, vo2, vo3)

		// Inner wall (normals inward)
		vi0 := m.addVert(i10, mprsbScale(d1, -1), u1, 0)
		vi1 := m.addVert(i00, mprsbScale(d0, -1), u0, 0)
		vi2 := m.addVert(i01, mprsbScale(d0, -1), u0, 1)
		vi3 := m.addVert(i11, mprsbScale(d1, -1), u1, 1)
		m.indices = append(m.indices, vi0, vi1, vi2, vi0, vi2, vi3)

		// Top cap (+t)
		vt0 := m.addVert(i01, t, u0, 0)
		vt1 := m.addVert(o01, t, u0, 1)
		vt2 := m.addVert(o11, t, u1, 1)
		vt3 := m.addVert(i11, t, u1, 0)
		m.indices = append(m.indices, vt0, vt1, vt2, vt0, vt2, vt3)

		// Bottom cap (-t)
		vb0 := m.addVert(o00, nNeg, u0, 1)
		vb1 := m.addVert(i00, nNeg, u0, 0)
		vb2 := m.addVert(i10, nNeg, u1, 0)
		vb3 := m.addVert(o10, nNeg, u1, 1)
		m.indices = append(m.indices, vb0, vb1, vb2, vb0, vb2, vb3)
	}
}

// addTube sweeps a circular tube along a polyline of control points.
func (m *mprsbMesh) addTube(pts []mprsbV3, radius float64, segs int) {
	if len(pts) < 2 || radius < 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs)
	}
}

// addPrismYZ extrudes a convex 2D polygon in the (Z, Y) plane along X from x0 to x1.
func (m *mprsbMesh) addPrismYZ(x0, x1 float64, poly [][2]float64) {
	n := len(poly)
	if n < 3 || x1 <= x0 {
		return
	}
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

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		p0 := mprsbV3{x0, y0, z0}
		p1 := mprsbV3{x1, y0, z0}
		p2 := mprsbV3{x1, y1, z1}
		p3 := mprsbV3{x0, y1, z1}
		m.addQuadFlat(p0, p1, p2, p3, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	}

	cz, cy := 0.0, 0.0
	for _, pt := range pts {
		cz += pt[0]
		cy += pt[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	nPosX := mprsbV3{1, 0, 0}
	cPosX := m.addVert(mprsbV3{x1, cy, cz}, nPosX, 0.5, 0.5)
	ringPos := make([]uint32, n)
	for i, pt := range pts {
		ringPos[i] = m.addVert(mprsbV3{x1, pt[1], pt[0]}, nPosX, pt[0], pt[1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.indices = append(m.indices, cPosX, ringPos[j], ringPos[i])
	}

	nNegX := mprsbV3{-1, 0, 0}
	cNegX := m.addVert(mprsbV3{x0, cy, cz}, nNegX, 0.5, 0.5)
	ringNeg := make([]uint32, n)
	for i, pt := range pts {
		ringNeg[i] = m.addVert(mprsbV3{x0, pt[1], pt[0]}, nNegX, pt[0], pt[1])
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.indices = append(m.indices, cNegX, ringNeg[i], ringNeg[j])
	}
}

// addBoltRing places hexagonal/cylindrical flange bolts in a circle around center along axis.
func (m *mprsbMesh) addBoltRing(center, axis mprsbV3, ringR, boltR, boltH float64, count int) {
	t, u, v := mprsbBasisFromDir(axis)
	for i := 0; i < count; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(count)
		dir := mprsbAdd(mprsbScale(u, math.Cos(ang)), mprsbScale(v, math.Sin(ang)))
		base := mprsbAdd(center, mprsbScale(dir, ringR))
		top := mprsbAdd(base, mprsbScale(t, boltH))
		m.addCylinder(base, top, boltR, boltR, 6)
	}
}

// -----------------------------------------------------------------------------
// Shared Sub-Assemblies
// -----------------------------------------------------------------------------

// mprsbAddFootPedal adds a shrouded floor foot pedal switch at (x, 0, z) with armored cable routed back to cableTarget.
func mprsbAddFootPedal(p *mprsbParts, x, z float64, scale float64, cableTarget mprsbV3, rng *mprsbRNG) {
	pw := 0.24 * scale
	pd := 0.30 * scale
	ph := 0.16 * scale

	// Heavy cast base plate resting on Y=0.
	p.darkSteel.addBoxMinMax(
		mprsbV3{x - pw*0.5, 0.0, z - pd*0.5},
		mprsbV3{x + pw*0.5, 0.022 * scale, z + pd*0.5},
	)
	// Non-slip rubber tread mat under base.
	p.rubber.addBoxMinMax(
		mprsbV3{x - pw*0.46, 0.0, z - pd*0.46},
		mprsbV3{x + pw*0.46, 0.006 * scale, z + pd*0.46},
	)
	// Yellow protective top shroud (left wall, right wall, top hood, rear backplate).
	wallT := 0.016 * scale
	p.safetyYellow.addBoxMinMax(
		mprsbV3{x - pw*0.5, 0.022 * scale, z - pd*0.48},
		mprsbV3{x - pw*0.5 + wallT, ph, z + pd*0.36},
	)
	p.safetyYellow.addBoxMinMax(
		mprsbV3{x + pw*0.5 - wallT, 0.022 * scale, z - pd*0.48},
		mprsbV3{x + pw*0.5, ph, z + pd*0.36},
	)
	p.safetyYellow.addBoxMinMax(
		mprsbV3{x - pw*0.5, ph - wallT, z - pd*0.48},
		mprsbV3{x + pw*0.5, ph, z + pd*0.42},
	)
	p.safetyYellow.addBoxMinMax(
		mprsbV3{x - pw*0.5, 0.022 * scale, z - pd*0.48},
		mprsbV3{x + pw*0.5, ph, z - pd*0.48 + wallT},
	)
	// Top carry handle on shroud.
	p.darkSteel.addCylinder(
		mprsbV3{x - pw*0.26, ph + 0.032*scale, z - pd*0.04},
		mprsbV3{x + pw*0.26, ph + 0.032*scale, z - pd*0.04},
		0.010*scale, 0.010*scale, 8,
	)
	p.darkSteel.addBoxMinMax(
		mprsbV3{x - pw*0.26, ph, z - pd*0.04 - 0.012*scale},
		mprsbV3{x - pw*0.20, ph + 0.035*scale, z - pd*0.04 + 0.012*scale},
	)
	p.darkSteel.addBoxMinMax(
		mprsbV3{x + pw*0.20, ph, z - pd*0.04 - 0.012*scale},
		mprsbV3{x + pw*0.26, ph + 0.035*scale, z - pd*0.04 + 0.012*scale},
	)
	// Angled interior foot treadle pedal + ribbed grip.
	treadleAx := mprsbV3{1, 0, 0}
	treadleAy := mprsbNorm(mprsbV3{0, 0.92, 0.38})
	treadleAz := mprsbNorm(mprsbCross(treadleAx, treadleAy))
	p.darkSteel.addOrientedBox(
		mprsbV3{x, 0.055 * scale, z + 0.02*scale},
		treadleAx, treadleAy, treadleAz,
		mprsbV3{pw * 0.28, 0.010 * scale, pd * 0.30},
	)
	p.rubber.addOrientedBox(
		mprsbV3{x, 0.064 * scale, z + 0.025*scale},
		treadleAx, treadleAy, treadleAz,
		mprsbV3{pw * 0.24, 0.005 * scale, pd * 0.25},
	)
	// Side emergency kick-stop button on shroud.
	p.safetyRed.addCylinder(
		mprsbV3{x + pw*0.5, ph * 0.55, z - pd*0.18},
		mprsbV3{x + pw*0.5 + 0.024*scale, ph * 0.55, z - pd*0.18},
		0.018*scale, 0.022*scale, 12,
	)

	// Flexible armored floor cable curving from rear of foot pedal to cableTarget.
	start := mprsbV3{x, 0.035 * scale, z - pd*0.48}
	mid1 := mprsbV3{
		x + (cableTarget[0]-x)*0.32 + rng.rangeF(-0.04, 0.04)*scale,
		0.015 * scale,
		z - pd*0.55 + (cableTarget[2]-(z-pd*0.55))*0.35,
	}
	mid2 := mprsbV3{
		x + (cableTarget[0]-x)*0.72 + rng.rangeF(-0.03, 0.03)*scale,
		0.018 * scale,
		z - pd*0.55 + (cableTarget[2]-(z-pd*0.55))*0.78,
	}
	mid3 := mprsbV3{
		cableTarget[0],
		cableTarget[1] * 0.45,
		cableTarget[2] + 0.04*scale,
	}
	p.rubber.addTube([]mprsbV3{start, mid1, mid2, mid3, cableTarget}, 0.012*scale, 8)
}

// mprsbAddCNCPendant adds a swinging tubular arm with sloped CNC controller box, glowing screen, keypad, and E-stop.
func mprsbAddCNCPendant(p *mprsbParts, anchor mprsbV3, reachX, reachZ, dropY float64, scale float64) {
	// Pivot flange mounted on side of C-frame.
	p.darkSteel.addBox(anchor, mprsbV3{0.035 * scale, 0.08 * scale, 0.08 * scale})
	p.chrome.addCylinder(
		mprsbAdd(anchor, mprsbV3{0.03 * scale, -0.06 * scale, 0}),
		mprsbAdd(anchor, mprsbV3{0.03 * scale, 0.06 * scale, 0}),
		0.024*scale, 0.024*scale, 12,
	)

	elbow := mprsbV3{anchor[0] + reachX*0.70, anchor[1] + 0.02*scale, anchor[2] + reachZ*0.58}
	wrist := mprsbV3{anchor[0] + reachX, anchor[1] - dropY*0.25, anchor[2] + reachZ}
	boxCenter := mprsbV3{wrist[0], wrist[1] - dropY*0.75, wrist[2]}

	// Articulated swing-arm tubing.
	p.darkSteel.addTube([]mprsbV3{anchor, elbow, wrist}, 0.026*scale, 10)
	// Elbow joint cap.
	p.chrome.addCylinder(
		mprsbAdd(elbow, mprsbV3{0, -0.04 * scale, 0}),
		mprsbAdd(elbow, mprsbV3{0, 0.04 * scale, 0}),
		0.034*scale, 0.034*scale, 12,
	)
	// Vertical drop stem into pendant top.
	p.darkSteel.addCylinder(wrist, mprsbAdd(boxCenter, mprsbV3{0, 0.16 * scale, 0}), 0.024*scale, 0.024*scale, 10)

	// Pendant angled slightly inward toward operator (-X, +Z).
	yaw := -0.28
	ax := mprsbV3{math.Cos(yaw), 0, math.Sin(yaw)}
	ay := mprsbV3{0, 1, 0}
	az := mprsbV3{-math.Sin(yaw), 0, math.Cos(yaw)}

	bw := 0.22 * scale
	bh := 0.17 * scale
	bd := 0.065 * scale

	// Main CNC controller enclosure.
	p.accentPaint.addOrientedBox(boxCenter, ax, ay, az, mprsbV3{bw, bh, bd})
	// Dark front bezel frame.
	frontOff := mprsbScale(az, bd+0.006*scale)
	p.darkSteel.addOrientedBox(mprsbAdd(boxCenter, frontOff), ax, ay, az, mprsbV3{bw * 0.92, bh * 0.90, 0.008 * scale})

	// Glowing CNC HMI touchscreen on upper-left of panel.
	screenCenter := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(az, bd+0.015*scale), mprsbAdd(mprsbScale(ax, -bw*0.14), mprsbScale(ay, bh*0.16))))
	p.screenLit.addOrientedBox(screenCenter, ax, ay, az, mprsbV3{bw * 0.62, bh * 0.50, 0.004 * scale})

	// Membrane keypad buttons along lower edge.
	for i := 0; i < 6; i++ {
		bx := -bw*0.66 + float64(i)*bw*0.21
		btnPos := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(az, bd+0.017*scale), mprsbAdd(mprsbScale(ax, bx), mprsbScale(ay, -bh*0.58))))
		p.darkSteel.addOrientedBox(btnPos, ax, ay, az, mprsbV3{0.016 * scale, 0.013 * scale, 0.006 * scale})
	}

	// Cycle-start green illuminated button.
	greenPos := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(az, bd+0.018*scale), mprsbAdd(mprsbScale(ax, bw*0.68), mprsbScale(ay, bh*0.36))))
	p.statusGreen.addCylinder(greenPos, mprsbAdd(greenPos, mprsbScale(az, 0.012*scale)), 0.014*scale, 0.014*scale, 10)

	// Red fault indicator lamp.
	redLampPos := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(az, bd+0.018*scale), mprsbAdd(mprsbScale(ax, bw*0.68), mprsbScale(ay, bh*0.06))))
	p.statusRed.addCylinder(redLampPos, mprsbAdd(redLampPos, mprsbScale(az, 0.012*scale)), 0.012*scale, 0.012*scale, 10)

	// Prominent red mushroom E-stop button with yellow collar.
	estopBase := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(az, bd+0.014*scale), mprsbAdd(mprsbScale(ax, bw*0.66), mprsbScale(ay, -bh*0.42))))
	p.safetyYellow.addCylinder(estopBase, mprsbAdd(estopBase, mprsbScale(az, 0.012*scale)), 0.028*scale, 0.028*scale, 12)
	p.safetyRed.addCylinder(mprsbAdd(estopBase, mprsbScale(az, 0.012*scale)), mprsbAdd(estopBase, mprsbScale(az, 0.032*scale)), 0.015*scale, 0.024*scale, 12)

	// Side operator grab handles.
	for _, s := range []float64{-1, 1} {
		h0 := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(ax, s*(bw+0.032*scale)), mprsbScale(ay, -bh*0.55)))
		h1 := mprsbAdd(boxCenter, mprsbAdd(mprsbScale(ax, s*(bw+0.032*scale)), mprsbScale(ay, bh*0.55)))
		p.rubber.addCylinder(h0, h1, 0.012*scale, 0.012*scale, 8)
		p.darkSteel.addCylinder(mprsbAdd(h0, mprsbScale(ax, -s*0.032*scale)), h0, 0.009*scale, 0.009*scale, 8)
		p.darkSteel.addCylinder(mprsbAdd(h1, mprsbScale(ax, -s*0.032*scale)), h1, 0.009*scale, 0.009*scale, 8)
	}
}

// mprsbAddPressureGauge adds an industrial oil-filled dial pressure gauge at center facing +Z.
func mprsbAddPressureGauge(p *mprsbParts, center mprsbV3, radius float64) {
	// Chrome outer casing.
	p.chrome.addCylinder(
		mprsbAdd(center, mprsbV3{0, 0, -radius * 0.45}),
		mprsbAdd(center, mprsbV3{0, 0, radius * 0.25}),
		radius, radius, 18,
	)
	// Illuminated dial face.
	p.screenLit.addCylinder(
		mprsbAdd(center, mprsbV3{0, 0, radius * 0.24}),
		mprsbAdd(center, mprsbV3{0, 0, radius * 0.29}),
		radius*0.84, radius*0.84, 18,
	)
	// Gauge needle.
	p.safetyRed.addOrientedBox(
		mprsbAdd(center, mprsbV3{radius * 0.16, radius * 0.14, radius * 0.31}),
		mprsbNorm(mprsbV3{0.75, 0.66, 0}),
		mprsbNorm(mprsbV3{-0.66, 0.75, 0}),
		mprsbV3{0, 0, 1},
		mprsbV3{radius * 0.36, radius * 0.05, radius * 0.03},
	)
	// Bottom threaded brass/steel stem.
	p.darkSteel.addCylinder(
		mprsbAdd(center, mprsbV3{0, -radius * 1.55, -radius * 0.10}),
		mprsbAdd(center, mprsbV3{0, -radius * 0.92, -radius * 0.10}),
		radius*0.22, radius*0.22, 8,
	)
}

// -----------------------------------------------------------------------------
// Style 1: Heavy Factory CNC Hydraulic Sheet-Metal Press Brake
// -----------------------------------------------------------------------------

func mprsbBuildHydraulic(p *mprsbParts, opts mprsbOptions, rng *mprsbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	plateT := math.Max(0.065, W*0.034)
	sideX := W*0.5 - plateT*0.5
	innerW := W - plateT*2.0
	if innerW < 0.30 {
		innerW = 0.30
		sideX = innerW*0.5 + plateT*0.5
	}

	zBack := -D * 0.48
	zFront := D * 0.36
	bedY := H * 0.36
	throatTopY := H * 0.64
	throatBackZ := zBack + D*0.44
	crownTopY := H * 0.88

	// 1. Heavy C-Frame side plates with deep throat gap cutout.
	for _, s := range []float64{-1, 1} {
		x0 := s*sideX - plateT*0.5
		x1 := s*sideX + plateT*0.5

		// Rear full-height spine column of the C-frame.
		p.framePaint.addBoxMinMax(
			mprsbV3{x0, 0.04, zBack},
			mprsbV3{x1, crownTopY, throatBackZ},
		)
		// Lower forward bed jaw (below throat gap).
		p.framePaint.addPrismYZ(x0, x1, [][2]float64{
			{throatBackZ, 0.04},
			{zFront, 0.04},
			{zFront, bedY},
			{throatBackZ, bedY},
		})
		// Upper forward cylinder horn (above throat gap).
		p.framePaint.addPrismYZ(x0, x1, [][2]float64{
			{throatBackZ, throatTopY},
			{zFront, throatTopY},
			{zFront, crownTopY - H*0.04},
			{throatBackZ + D*0.06, crownTopY},
			{throatBackZ, crownTopY},
		})
		// Throat radius corner gusset reinforcement at rear of throat.
		p.darkSteel.addBoxMinMax(
			mprsbV3{x0 - 0.008, bedY - 0.04, throatBackZ - 0.06},
			mprsbV3{x1 + 0.008, throatTopY + 0.04, throatBackZ + 0.02},
		)
		// Heavy floor base foot flange + vibration isolation pads (grounded at Y=0).
		footPadW := plateT * 2.1
		p.darkSteel.addBoxMinMax(
			mprsbV3{s*sideX - footPadW*0.5, 0.015, zBack - 0.04},
			mprsbV3{s*sideX + footPadW*0.5, 0.045, zFront + 0.04},
		)
		for _, fz := range []float64{zBack + 0.08, zFront - 0.08} {
			p.rubber.addBoxMinMax(
				mprsbV3{s*sideX - footPadW*0.48, 0.0, fz - 0.09},
				mprsbV3{s*sideX + footPadW*0.48, 0.018, fz + 0.09},
			)
		}
		// Welded outer side stiffener ribs.
		ribX0 := x1
		ribX1 := x1 + 0.024
		if s < 0 {
			ribX0 = x0 - 0.024
			ribX1 = x0
		}
		p.accentPaint.addBoxMinMax(
			mprsbV3{ribX0, H * 0.14, zBack + 0.05},
			mprsbV3{ribX1, H * 0.78, zBack + 0.12},
		)
		p.accentPaint.addBoxMinMax(
			mprsbV3{ribX0, bedY - 0.05, throatBackZ - 0.04},
			mprsbV3{ribX1, bedY + 0.02, zFront - 0.04},
		)
	}

	// Rear structural tie-beams & rear enclosure panel spanning between C-frames.
	p.framePaint.addBoxMinMax(
		mprsbV3{-sideX + plateT*0.5, 0.10, zBack},
		mprsbV3{sideX - plateT*0.5, H * 0.28, zBack + D*0.18},
	)
	p.accentPaint.addBoxMinMax(
		mprsbV3{-sideX + plateT*0.5, H * 0.72, zBack},
		mprsbV3{sideX - plateT*0.5, crownTopY - 0.04, zBack + D*0.24},
	)
	// Rear electrical cabinet with safety disconnect handle.
	cabW := math.Min(innerW*0.42, 0.78)
	p.accentPaint.addBoxMinMax(
		mprsbV3{-cabW * 0.5, H * 0.26, zBack - 0.16},
		mprsbV3{cabW * 0.5, H * 0.68, zBack},
	)
	p.safetyRed.addBoxMinMax(
		mprsbV3{cabW*0.5 - 0.11, H * 0.56, zBack - 0.185},
		mprsbV3{cabW*0.5 - 0.05, H * 0.62, zBack - 0.16},
	)

	// 2. Massive lower bed beam & lower V-die bed.
	bedZ := zFront - 0.12
	p.framePaint.addBoxMinMax(
		mprsbV3{-W * 0.50, 0.08, bedZ - 0.16},
		mprsbV3{W * 0.50, bedY, bedZ + 0.14},
	)
	// Front T-slot apron rail for sliding sheet support arms.
	p.darkSteel.addBoxMinMax(
		mprsbV3{-W * 0.49, bedY - 0.09, bedZ + 0.14},
		mprsbV3{W * 0.49, bedY - 0.01, bedZ + 0.19},
	)
	// Machined crowning table & die riser rail.
	dieBaseY := bedY
	dieHolderTopY := bedY + 0.075
	p.darkSteel.addBoxMinMax(
		mprsbV3{-W * 0.48, dieBaseY, bedZ - 0.08},
		mprsbV3{W * 0.48, dieHolderTopY, bedZ + 0.08},
	)
	// Lower V-die block with actual V-groove notch along X (built from left and right beveled cheeks).
	vDieH := 0.085
	vDieTopY := dieHolderTopY + vDieH
	vHalfW := 0.055
	vGrooveHalf := 0.022
	vGrooveDepth := 0.032
	// Rear cheek of V-die.
	p.toolSteel.addPrismYZ(-W*0.47, W*0.47, [][2]float64{
		{bedZ - vHalfW, dieHolderTopY},
		{bedZ, dieHolderTopY},
		{bedZ, vDieTopY - vGrooveDepth},
		{bedZ - vGrooveHalf, vDieTopY},
		{bedZ - vHalfW, vDieTopY},
	})
	// Front cheek of V-die.
	p.toolSteel.addPrismYZ(-W*0.47, W*0.47, [][2]float64{
		{bedZ, dieHolderTopY},
		{bedZ + vHalfW, dieHolderTopY},
		{bedZ + vHalfW, vDieTopY},
		{bedZ + vGrooveHalf, vDieTopY},
		{bedZ, vDieTopY - vGrooveDepth},
	})

	// 3. Front sheet support arms cantilevered forward from the T-slot rail.
	numArms := 2
	if W >= 3.2 {
		numArms = 3
	}
	armLen := math.Min(D*0.46, 0.62)
	for i := 0; i < numArms; i++ {
		frac := 0.25 + 0.50*float64(i)
		if numArms == 3 {
			frac = 0.20 + 0.30*float64(i)
		}
		ax := -W*0.45 + frac*W*0.90
		// Sliding rail carriage.
		p.darkSteel.addBoxMinMax(
			mprsbV3{ax - 0.045, bedY - 0.11, bedZ + 0.14},
			mprsbV3{ax + 0.045, bedY + 0.02, bedZ + 0.23},
		)
		// Cantilevered support arm beam.
		p.accentPaint.addBoxMinMax(
			mprsbV3{ax - 0.028, vDieTopY - 0.075, bedZ + 0.18},
			mprsbV3{ax + 0.028, vDieTopY - 0.015, bedZ + 0.18 + armLen},
		)
		// Diagonal under-brace.
		p.darkSteel.addCylinder(
			mprsbV3{ax, bedY - 0.09, bedZ + 0.20},
			mprsbV3{ax, vDieTopY - 0.06, bedZ + 0.18 + armLen*0.72},
			0.014, 0.014, 8,
		)
		// Chrome roller brush bar & flip-up sheet stop on top of arm.
		p.chrome.addCylinder(
			mprsbV3{ax - 0.026, vDieTopY - 0.008, bedZ + 0.18 + armLen*0.55},
			mprsbV3{ax + 0.026, vDieTopY - 0.008, bedZ + 0.18 + armLen*0.55},
			0.012, 0.012, 10,
		)
		p.safetyYellow.addBoxMinMax(
			mprsbV3{ax - 0.032, vDieTopY - 0.02, bedZ + 0.18 + armLen - 0.04},
			mprsbV3{ax + 0.032, vDieTopY + 0.032, bedZ + 0.18 + armLen - 0.015},
		)
	}

	// 4. Moving Upper Ram Beam & Segmented Gooseneck Upper Punches (reacts to opts.Stroke!).
	ramHeight := H * 0.24
	punchHeight := 0.135
	openDaylight := math.Max(0.14, throatTopY-vDieTopY-punchHeight-0.02)
	maxTravel := openDaylight + vGrooveDepth*0.72
	punchTipY := vDieTopY + openDaylight - opts.Stroke*maxTravel
	ramBottomY := punchTipY + punchHeight
	ramTopY := ramBottomY + ramHeight

	// Heavy upper ram apron beam.
	p.accentPaint.addBoxMinMax(
		mprsbV3{-W * 0.495, ramBottomY, bedZ - 0.075},
		mprsbV3{W * 0.495, ramTopY, bedZ + 0.085},
	)
	// Front bevel trim & laser-etched stroke scale bar on ram.
	p.framePaint.addBoxMinMax(
		mprsbV3{-W * 0.48, ramTopY - ramHeight*0.28, bedZ + 0.085},
		mprsbV3{W * 0.48, ramTopY - ramHeight*0.08, bedZ + 0.105},
	)
	// Work-zone LED light strip mounted along the bottom front edge of the ram.
	p.statusGreen.addBoxMinMax(
		mprsbV3{-W * 0.36, ramBottomY + 0.012, bedZ + 0.085},
		mprsbV3{W * 0.36, ramBottomY + 0.028, bedZ + 0.096},
	)

	// Segmented upper punch clamping blocks & gooseneck punches.
	numSegs := int(math.Max(4, math.Round(W/0.34)))
	totalPunchW := W * 0.90
	segGap := 0.008
	segW := (totalPunchW - segGap*float64(numSegs-1)) / float64(numSegs)
	startX := -totalPunchW * 0.5
	for i := 0; i < numSegs; i++ {
		sx0 := startX + float64(i)*(segW+segGap)
		sx1 := sx0 + segW
		// Quick-release clamp block with locking lever.
		p.darkSteel.addBoxMinMax(
			mprsbV3{sx0 + 0.005, ramBottomY - 0.042, bedZ - 0.045},
			mprsbV3{sx1 - 0.005, ramBottomY + 0.005, bedZ + 0.048},
		)
		// Subtle seed-based lever angle variation.
		leverOff := rng.rangeF(-0.008, 0.008)
		p.safetyRed.addCylinder(
			mprsbV3{(sx0 + sx1) * 0.5, ramBottomY - 0.020, bedZ + 0.048},
			mprsbV3{(sx0+sx1)*0.5 + 0.028, ramBottomY - 0.020 + leverOff, bedZ + 0.072},
			0.006, 0.006, 8,
		)
		// Tapered gooseneck upper punch blade ending cleanly at punchTipY.
		p.toolSteel.addPrismYZ(sx0, sx1, [][2]float64{
			{bedZ - 0.028, ramBottomY - 0.040},
			{bedZ + 0.028, ramBottomY - 0.040},
			{bedZ + 0.022, punchTipY + 0.045},
			{bedZ + 0.005, punchTipY},
			{bedZ - 0.005, punchTipY},
			{bedZ - 0.022, punchTipY + 0.045},
		})
	}

	// Sheet-metal workpiece resting on the V-die & front support arms, bending up when stroke > 0.6.
	sheetW := W * (0.48 + rng.rangeF(-0.06, 0.08))
	sheetDepth := math.Min(armLen*0.85, 0.44)
	sheetT := 0.006
	bendAngle := 0.0
	if opts.Stroke > 0.60 {
		bendAngle = (opts.Stroke - 0.60) / 0.40 * 0.42
	}
	sAx := mprsbV3{1, 0, 0}
	sAz := mprsbNorm(mprsbV3{0, math.Sin(bendAngle), math.Cos(bendAngle)})
	sAy := mprsbNorm(mprsbCross(sAz, sAx))
	sheetOrigin := mprsbV3{0, vDieTopY + sheetT*0.6, bedZ}
	sheetCenter := mprsbAdd(sheetOrigin, mprsbScale(sAz, sheetDepth*0.48))
	p.sheetMetal.addOrientedBox(sheetCenter, sAx, sAy, sAz, mprsbV3{sheetW * 0.5, sheetT * 0.5, sheetDepth * 0.5})

	// 5. Twin Overhead Hydraulic Cylinders, Chrome Piston Rods, Reservoir Tank & Motor.
	cylR := math.Min(plateT*1.35, 0.115)
	cylBaseY := crownTopY - H*0.10
	cylTopY := H
	rodR := cylR * 0.52

	for _, s := range []float64{-1, 1} {
		cx := s * sideX
		// Heavy cylinder barrel.
		p.darkSteel.addCylinder(
			mprsbV3{cx, cylBaseY, bedZ},
			mprsbV3{cx, cylTopY - 0.04, bedZ},
			cylR, cylR, 20,
		)
		// Top & bottom bolted end-cap flanges.
		p.framePaint.addCylinder(
			mprsbV3{cx, cylTopY - 0.055, bedZ},
			mprsbV3{cx, cylTopY, bedZ},
			cylR*1.26, cylR*1.26, 20,
		)
		p.framePaint.addCylinder(
			mprsbV3{cx, cylBaseY - 0.03, bedZ},
			mprsbV3{cx, cylBaseY + 0.025, bedZ},
			cylR*1.22, cylR*1.22, 20,
		)
		p.chrome.addBoltRing(mprsbV3{cx, cylTopY, bedZ}, mprsbV3{0, 1, 0}, cylR*1.06, 0.008, 0.014, 8)

		// Polished chrome hydraulic piston rod connecting cylinder to ram clevis.
		p.chrome.addCylinder(
			mprsbV3{cx, ramTopY - 0.02, bedZ},
			mprsbV3{cx, cylBaseY, bedZ},
			rodR, rodR, 16,
		)
		// Ram clevis knuckle & pin.
		p.darkSteel.addBoxMinMax(
			mprsbV3{cx - rodR*1.5, ramTopY - 0.05, bedZ - rodR*1.5},
			mprsbV3{cx + rodR*1.5, ramTopY + 0.03, bedZ + rodR*1.5},
		)
	}

	// Overhead hydraulic oil tank, manifold block & main drive motor between twin cylinders.
	tankW := innerW * 0.62
	tankH := H * 0.13
	p.framePaint.addBoxMinMax(
		mprsbV3{-tankW * 0.5, crownTopY - 0.04, zBack + 0.06},
		mprsbV3{tankW * 0.5, crownTopY - 0.04 + tankH, bedZ - cylR*1.3},
	)
	// Ribbed electric motor & hydraulic pump atop crown.
	motorZ := (zBack + 0.06 + bedZ - cylR*1.3) * 0.5
	p.darkSteel.addCylinder(
		mprsbV3{-tankW * 0.42, crownTopY + tankH + 0.06, motorZ},
		mprsbV3{-tankW * 0.05, crownTopY + tankH + 0.06, motorZ},
		0.10, 0.10, 16,
	)
	// Hydraulic valve manifold block.
	p.toolSteel.addBoxMinMax(
		mprsbV3{tankW * 0.05, crownTopY + tankH - 0.04, motorZ - 0.09},
		mprsbV3{tankW * 0.36, crownTopY + tankH + 0.09, motorZ + 0.09},
	)
	// Braided hydraulic hoses looping from manifold to both cylinders.
	for _, s := range []float64{-1, 1} {
		cx := s * sideX
		sag := rng.rangeF(-0.025, 0.025)
		p.rubber.addTube([]mprsbV3{
			{tankW * 0.20, crownTopY + tankH + 0.06, motorZ},
			{cx * 0.55, crownTopY + tankH + 0.08 + sag, (motorZ + bedZ) * 0.5},
			{cx, cylTopY - 0.09, bedZ - cylR},
		}, 0.015, 8)
	}

	// 6. Rear CNC Backgauge Assembly (visible through the throat gap).
	bgY := vDieTopY - 0.03
	bgZ := throatBackZ + 0.08
	p.darkSteel.addBoxMinMax(
		mprsbV3{-innerW * 0.46, bgY - 0.045, bgZ - 0.04},
		mprsbV3{innerW * 0.46, bgY + 0.045, bgZ + 0.04},
	)
	p.chrome.addCylinder(
		mprsbV3{-innerW * 0.46, bgY + 0.02, bgZ + 0.045},
		mprsbV3{innerW * 0.46, bgY + 0.02, bgZ + 0.045},
		0.012, 0.012, 10,
	)
	// Two CNC backgauge finger stops.
	for _, s := range []float64{-0.28, 0.28} {
		fx := s * innerW
		p.accentPaint.addBoxMinMax(
			mprsbV3{fx - 0.03, bgY - 0.02, bgZ + 0.04},
			mprsbV3{fx + 0.03, bgY + 0.05, bedZ - 0.09},
		)
		p.toolSteel.addBoxMinMax(
			mprsbV3{fx - 0.014, bgY + 0.02, bedZ - 0.11},
			mprsbV3{fx + 0.014, bgY + 0.065, bedZ - 0.065},
		)
	}

	// 7. Light-Curtain Optical Safety Guard Stanchions flanking die zone.
	for _, s := range []float64{-1, 1} {
		gx := s * (W*0.5 + 0.04)
		p.safetyYellow.addBoxMinMax(
			mprsbV3{gx - 0.024, bedY - 0.06, bedZ + 0.08},
			mprsbV3{gx + 0.024, throatTopY + 0.08, bedZ + 0.13},
		)
		// Mounting brackets to C-frame.
		p.darkSteel.addBoxMinMax(
			mprsbV3{math.Min(gx, s*sideX), bedY - 0.04, bedZ + 0.06},
			mprsbV3{math.Max(gx, s*sideX), bedY, bedZ + 0.10},
		)
		p.darkSteel.addBoxMinMax(
			mprsbV3{math.Min(gx, s*sideX), throatTopY + 0.02, bedZ + 0.06},
			mprsbV3{math.Max(gx, s*sideX), throatTopY + 0.06, bedZ + 0.10},
		)
	}

	// 8. Swinging CNC Controller Pendant on upper right C-frame side.
	pendantScale := math.Max(0.85, math.Min(1.20, H/2.40))
	mprsbAddCNCPendant(
		p,
		mprsbV3{W*0.5 + 0.01, H * 0.72, bedZ + 0.02},
		0.32*pendantScale,
		0.38*pendantScale,
		0.24*pendantScale,
		pendantScale,
	)

	// 9. Shrouded Floor Foot Pedal Switch in front of machine.
	pedalScale := math.Max(0.85, math.Min(1.15, W/2.50))
	pedalX := 0.18 * W * 0.5
	pedalZ := bedZ + 0.22 + armLen + 0.18
	mprsbAddFootPedal(p, pedalX, pedalZ, pedalScale, mprsbV3{sideX, 0.16, bedZ + 0.06}, rng)
}

// -----------------------------------------------------------------------------
// Style 2: Vintage Cast-Iron Flywheel Mechanical Punch Stamping Press
// -----------------------------------------------------------------------------

func mprsbBuildStamping(p *mprsbParts, opts mprsbOptions, rng *mprsbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Stamping press has a stout central cast-iron C-frame narrower than a wide press brake,
	// with a large spoked side flywheel and splayed cast-iron legs.
	bodyW := math.Min(W*0.56, D*0.85)
	if bodyW < 0.42 {
		bodyW = 0.42
	}
	zBack := -D * 0.46
	zFront := D * 0.34
	bolsterY := H * 0.38
	throatTopY := H * 0.64
	throatBackZ := zBack + D*0.44
	crownY := H * 0.88
	crankY := H * 0.78
	crankZ := (zBack + throatBackZ) * 0.52

	// 1. Cast-Iron C-Frame Column & Splayed Legs.
	legSpanX := W * 0.42
	legW := math.Max(0.11, bodyW*0.24)
	for _, s := range []float64{-1, 1} {
		// Splayed lower cast-iron A-frame legs resting on rubber floor pads.
		lx0 := s*legSpanX - legW*0.5
		lx1 := s*legSpanX + legW*0.5
		p.framePaint.addPrismYZ(lx0, lx1, [][2]float64{
			{zBack - 0.04, 0.02},
			{zFront + 0.04, 0.02},
			{zFront - 0.04, bolsterY},
			{zBack + 0.04, bolsterY},
		})
		// Grounded cast feet + pads.
		p.darkSteel.addBoxMinMax(
			mprsbV3{lx0 - 0.03, 0.015, zBack - 0.08},
			mprsbV3{lx1 + 0.03, 0.045, zFront + 0.08},
		)
		p.rubber.addBoxMinMax(
			mprsbV3{lx0 - 0.025, 0.0, zBack - 0.07},
			mprsbV3{lx1 + 0.025, 0.018, zFront + 0.07},
		)
	}
	// Cross tie-web between legs.
	p.framePaint.addBoxMinMax(
		mprsbV3{-legSpanX + legW*0.4, H * 0.12, zBack + 0.08},
		mprsbV3{legSpanX - legW*0.4, bolsterY - 0.06, zFront - 0.10},
	)

	// Main cast-iron C-frame torso with open-back throat gap.
	p.framePaint.addBoxMinMax(
		mprsbV3{-bodyW * 0.5, bolsterY - 0.06, zBack},
		mprsbV3{bodyW * 0.5, crownY, throatBackZ},
	)
	// Cast-iron lower bolster knee.
	p.framePaint.addBoxMinMax(
		mprsbV3{-bodyW * 0.56, bolsterY - 0.14, throatBackZ},
		mprsbV3{bodyW * 0.56, bolsterY, zFront + 0.06},
	)
	// Upper eccentric ram nose/head housing above throat.
	p.framePaint.addBoxMinMax(
		mprsbV3{-bodyW * 0.44, throatTopY, throatBackZ},
		mprsbV3{bodyW * 0.44, crownY - 0.02, zFront + 0.02},
	)
	// Decorative cast reinforcement ribs along side cheeks.
	for _, s := range []float64{-1, 1} {
		p.accentPaint.addBoxMinMax(
			mprsbV3{s*bodyW*0.5 - 0.015, bolsterY, zBack + 0.06},
			mprsbV3{s*bodyW*0.5 + 0.015, crownY - 0.08, zBack + 0.16},
		)
	}

	// 2. Heavy Spoked Cast-Iron Flywheel on Right Side + Crankshaft & Clutch Cover.
	flyR := math.Min(H*0.26, D*0.42)
	flyRimW := 0.10
	flyX := bodyW*0.5 + 0.14
	// Ensure flywheel stays inside nominal width envelope if W is large, or extends cleanly.
	if flyX+flyRimW*0.5 > W*0.5 {
		flyX = W*0.5 - flyRimW*0.5
	}
	// Crankshaft axle passing through upper crown.
	p.chrome.addCylinder(
		mprsbV3{-bodyW*0.5 - 0.12, crankY, crankZ},
		mprsbV3{flyX + flyRimW*0.75, crankY, crankZ},
		0.055, 0.055, 16,
	)
	// Heavy flywheel outer rim.
	p.toolSteel.addRing(
		mprsbV3{flyX - flyRimW*0.5, crankY, crankZ},
		mprsbV3{flyX + flyRimW*0.5, crankY, crankZ},
		flyR*0.78, flyR, 28,
	)
	// Flywheel central hub.
	p.framePaint.addCylinder(
		mprsbV3{flyX - flyRimW*0.58, crankY, crankZ},
		mprsbV3{flyX + flyRimW*0.58, crankY, crankZ},
		flyR*0.22, flyR*0.22, 16,
	)
	// 6 heavy cast-iron spokes.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dir := mprsbV3{0, math.Sin(ang), math.Cos(ang)}
		p0 := mprsbAdd(mprsbV3{flyX, crankY, crankZ}, mprsbScale(dir, flyR*0.18))
		p1 := mprsbAdd(mprsbV3{flyX, crankY, crankZ}, mprsbScale(dir, flyR*0.80))
		p.framePaint.addCylinder(p0, p1, 0.026, 0.022, 8)
	}
	// Left-side clutch & brake housing cover.
	p.accentPaint.addCylinder(
		mprsbV3{-bodyW*0.5 - 0.16, crankY, crankZ},
		mprsbV3{-bodyW * 0.5, crankY, crankZ},
		flyR*0.44, flyR*0.48, 20,
	)
	// Top rear electric drive motor + V-belt guard running to flywheel.
	motorPos := mprsbV3{flyX - 0.02, crownY + 0.08, zBack + 0.14}
	p.darkSteel.addCylinder(
		mprsbAdd(motorPos, mprsbV3{-0.22, 0, 0}),
		mprsbAdd(motorPos, mprsbV3{0.02, 0, 0}),
		0.095, 0.095, 16,
	)
	// Belt loop connecting motor pulley to flywheel.
	p.rubber.addCylinder(
		mprsbAdd(motorPos, mprsbV3{0, 0.06, 0}),
		mprsbV3{flyX, crankY + flyR*0.82, crankZ - 0.06},
		0.016, 0.016, 8,
	)
	p.rubber.addCylinder(
		mprsbAdd(motorPos, mprsbV3{0, -0.06, 0}),
		mprsbV3{flyX, crankY - flyR*0.65, crankZ - flyR*0.45},
		0.016, 0.016, 8,
	)

	// 3. Bolster Plate, Die Shoe, Guide Posts & Front Feed Support Arms.
	dieZ := (throatBackZ + zFront) * 0.56
	bolsterTopY := bolsterY + 0.065
	p.darkSteel.addBoxMinMax(
		mprsbV3{-bodyW * 0.54, bolsterY, throatBackZ + 0.02},
		mprsbV3{bodyW * 0.54, bolsterTopY, zFront + 0.06},
	)
	// Lower die shoe + stamping die block.
	dieTopY := bolsterTopY + 0.085
	p.toolSteel.addBoxMinMax(
		mprsbV3{-bodyW * 0.36, bolsterTopY, dieZ - 0.14},
		mprsbV3{bodyW * 0.36, dieTopY, dieZ + 0.14},
	)
	// Twin chrome die-set guide posts.
	for _, s := range []float64{-1, 1} {
		p.chrome.addCylinder(
			mprsbV3{s * bodyW * 0.30, bolsterTopY, dieZ - 0.10},
			mprsbV3{s * bodyW * 0.30, throatTopY - 0.02, dieZ - 0.10},
			0.020, 0.020, 12,
		)
	}
	// Front sheet feed rest arms extending forward.
	for _, s := range []float64{-1, 1} {
		ax := s * bodyW * 0.36
		p.accentPaint.addBoxMinMax(
			mprsbV3{ax - 0.025, bolsterY - 0.03, zFront + 0.04},
			mprsbV3{ax + 0.025, bolsterTopY, zFront + 0.34},
		)
	}
	// Sheet-metal blank strip resting across die.
	p.sheetMetal.addBoxMinMax(
		mprsbV3{-bodyW * 0.48, dieTopY, dieZ - 0.06},
		mprsbV3{bodyW * 0.48, dieTopY + 0.008, dieZ + 0.06},
	)

	// 4. Moving Eccentric Ram Slide, Pitman Rod & Upper Punch Holder (reacts to opts.Stroke!).
	daylight := math.Max(0.12, throatTopY-dieTopY-0.12)
	punchTipY := dieTopY + daylight*(1.0-opts.Stroke) + 0.006
	ramBottomY := punchTipY + 0.105
	ramTopY := ramBottomY + H*0.18

	// Gib guideways on front nose.
	for _, s := range []float64{-1, 1} {
		p.toolSteel.addBoxMinMax(
			mprsbV3{s*bodyW*0.30 - 0.03, throatTopY - 0.04, dieZ - 0.08},
			mprsbV3{s*bodyW*0.30 + 0.03, crownY - 0.06, dieZ + 0.12},
		)
	}
	// Moving ram slide block.
	p.accentPaint.addBoxMinMax(
		mprsbV3{-bodyW * 0.27, ramBottomY, dieZ - 0.11},
		mprsbV3{bodyW * 0.27, ramTopY, dieZ + 0.12},
	)
	// Eccentric pitman connecting rod linking crankshaft to ram slide.
	p.chrome.addCylinder(
		mprsbV3{0, ramTopY - 0.02, dieZ},
		mprsbV3{0, crankY, crankZ + 0.08},
		0.038, 0.038, 12,
	)
	// Upper punch holder & stepped circular stamping punches.
	p.darkSteel.addBoxMinMax(
		mprsbV3{-bodyW * 0.32, ramBottomY - 0.045, dieZ - 0.11},
		mprsbV3{bodyW * 0.32, ramBottomY, dieZ + 0.11},
	)
	for _, s := range []float64{-0.16, 0.0, 0.16} {
		px := s * bodyW
		p.toolSteel.addCylinder(
			mprsbV3{px, punchTipY, dieZ},
			mprsbV3{px, ramBottomY - 0.042, dieZ},
			0.028, 0.034, 12,
		)
	}
	// Yellow front pinch-guard bar.
	p.safetyYellow.addBoxMinMax(
		mprsbV3{-bodyW * 0.42, throatTopY - 0.025, zFront + 0.05},
		mprsbV3{bodyW * 0.42, throatTopY + 0.015, zFront + 0.075},
	)

	// 5. Dual-Palm Operator Control Bar, Vintage Counter Box & E-Stop (-lit).
	// Dual palm-button bar in front of bolster.
	p.darkSteel.addBoxMinMax(
		mprsbV3{-bodyW * 0.52, bolsterY - 0.09, zFront + 0.06},
		mprsbV3{bodyW * 0.52, bolsterY - 0.02, zFront + 0.16},
	)
	for _, s := range []float64{-1, 1} {
		p.safetyYellow.addCylinder(
			mprsbV3{s * bodyW * 0.36, bolsterY - 0.02, zFront + 0.11},
			mprsbV3{s * bodyW * 0.36, bolsterY + 0.015, zFront + 0.11},
			0.040, 0.040, 12,
		)
		p.statusGreen.addCylinder(
			mprsbV3{s * bodyW * 0.36, bolsterY + 0.015, zFront + 0.11},
			mprsbV3{s * bodyW * 0.36, bolsterY + 0.032, zFront + 0.11},
			0.028, 0.028, 12,
		)
	}
	// Center red mushroom E-stop on palm bar.
	p.safetyYellow.addCylinder(
		mprsbV3{0, bolsterY - 0.02, zFront + 0.11},
		mprsbV3{0, bolsterY + 0.005, zFront + 0.11},
		0.032, 0.032, 12,
	)
	p.safetyRed.addCylinder(
		mprsbV3{0, bolsterY + 0.005, zFront + 0.11},
		mprsbV3{0, bolsterY + 0.032, zFront + 0.11},
		0.016, 0.026, 12,
	)

	// Side electrical control box with illuminated stroke counter screen & fault lamp.
	boxX := -bodyW*0.5 - 0.14
	p.accentPaint.addBoxMinMax(
		mprsbV3{boxX - 0.10, bolsterY + 0.12, dieZ - 0.10},
		mprsbV3{boxX + 0.10, bolsterY + 0.44, dieZ + 0.12},
	)
	p.screenLit.addBoxMinMax(
		mprsbV3{boxX - 0.07, bolsterY + 0.28, dieZ + 0.12},
		mprsbV3{boxX + 0.07, bolsterY + 0.39, dieZ + 0.132},
	)
	p.statusRed.addCylinder(
		mprsbV3{boxX, bolsterY + 0.44, dieZ + 0.01},
		mprsbV3{boxX, bolsterY + 0.50, dieZ + 0.01},
		0.024, 0.020, 12,
	)

	// 6. Shrouded Floor Foot Pedal Switch.
	mprsbAddFootPedal(p, bodyW*0.24, zFront+0.42, 0.92, mprsbV3{legSpanX, 0.14, zFront}, rng)
}

// -----------------------------------------------------------------------------
// Style 3: Compact Workshop H-Frame Hydraulic Shop Arbor Press
// -----------------------------------------------------------------------------

func mprsbBuildHFrame(p *mprsbParts, opts mprsbOptions, rng *mprsbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Compact workshop H-frame proportions inside requested W, D, H.
	frameW := math.Min(W*0.76, 1.45)
	if frameW < 0.55 {
		frameW = W * 0.84
	}
	uprightW := math.Max(0.065, frameW*0.085)
	uprightD := math.Max(0.11, D*0.18)
	colX := frameW*0.5 - uprightW*0.5
	skidLen := math.Min(D*0.88, 1.10)
	topCrossY := H * 0.80
	bedY := H * 0.42

	// 1. Twin H-Frame Upright Channels, Grounded Base Skids & Gussets.
	for _, s := range []float64{-1, 1} {
		cx := s * colX
		// Front & rear channel flanges of the H-frame upright (creating a true open C-channel profile).
		p.framePaint.addBoxMinMax(
			mprsbV3{cx - uprightW*0.5, 0.07, -uprightD * 0.5},
			mprsbV3{cx + uprightW*0.5, topCrossY + 0.12, -uprightD*0.5 + 0.026},
		)
		p.framePaint.addBoxMinMax(
			mprsbV3{cx - uprightW*0.5, 0.07, uprightD*0.5 - 0.026},
			mprsbV3{cx + uprightW*0.5, topCrossY + 0.12, uprightD * 0.5},
		)
		// Side web connecting flanges.
		webX0 := cx + uprightW*0.5 - 0.022
		webX1 := cx + uprightW*0.5
		if s < 0 {
			webX0 = cx - uprightW*0.5
			webX1 = cx - uprightW*0.5 + 0.022
		}
		p.framePaint.addBoxMinMax(
			mprsbV3{webX0, 0.07, -uprightD * 0.5},
			mprsbV3{webX1, topCrossY + 0.12, uprightD * 0.5},
		)

		// Grounded horizontal base skid beam + rubber feet.
		p.framePaint.addBoxMinMax(
			mprsbV3{cx - uprightW*0.65, 0.015, -skidLen * 0.5},
			mprsbV3{cx + uprightW*0.65, 0.085, skidLen * 0.5},
		)
		for _, fz := range []float64{-skidLen * 0.42, skidLen * 0.42} {
			p.rubber.addBoxMinMax(
				mprsbV3{cx - uprightW*0.70, 0.0, fz - 0.055},
				mprsbV3{cx + uprightW*0.70, 0.018, fz + 0.055},
			)
		}
		// Diagonal steel gusset braces from skid to upright.
		for _, sz := range []float64{-1, 1} {
			p.darkSteel.addCylinder(
				mprsbV3{cx, 0.07, sz * skidLen * 0.38},
				mprsbV3{cx, H * 0.26, sz * uprightD * 0.42},
				0.020, 0.020, 8,
			)
		}

		// Vertical ladder of height-adjustment pin-hole bosses along upright.
		for k := 0; k < 6; k++ {
			hy := H*0.24 + float64(k)*H*0.075
			p.darkSteel.addCylinder(
				mprsbV3{cx, hy, -uprightD*0.5 - 0.008},
				mprsbV3{cx, hy, uprightD*0.5 + 0.008},
				0.014, 0.014, 10,
			)
		}
	}
	// Lower horizontal tie-bar between skids.
	p.darkSteel.addBoxMinMax(
		mprsbV3{-colX, 0.03, -0.04},
		mprsbV3{colX, 0.075, 0.04},
	)

	// 2. Twin-Beam Upper Crosshead & Overhead Hydraulic Cylinder.
	for _, sz := range []float64{-1, 1} {
		p.framePaint.addBoxMinMax(
			mprsbV3{-colX - uprightW*0.7, topCrossY - 0.08, sz*uprightD*0.36 - 0.028},
			mprsbV3{colX + uprightW*0.7, topCrossY + 0.09, sz*uprightD*0.36 + 0.028},
		)
	}
	// Crosshead clamping bolts.
	for _, sx := range []float64{-1, 1} {
		for _, dy := range []float64{-0.04, 0.04} {
			p.chrome.addCylinder(
				mprsbV3{sx * colX, topCrossY + dy, -uprightD*0.5 - 0.025},
				mprsbV3{sx * colX, topCrossY + dy, uprightD*0.5 + 0.025},
				0.012, 0.012, 6,
			)
		}
	}

	// Central overhead hydraulic ram cylinder.
	cylR := math.Min(uprightD*0.42, 0.078)
	cylBotY := topCrossY - 0.14
	cylTopY := H
	p.accentPaint.addCylinder(
		mprsbV3{0, cylBotY, 0},
		mprsbV3{0, cylTopY - 0.02, 0},
		cylR, cylR, 20,
	)
	p.darkSteel.addCylinder(
		mprsbV3{0, cylTopY - 0.03, 0},
		mprsbV3{0, cylTopY, 0},
		cylR*1.16, cylR*1.16, 20,
	)
	// Twin external return coil-spring housings flanking cylinder.
	for _, s := range []float64{-1, 1} {
		p.darkSteel.addCylinder(
			mprsbV3{s * (cylR + 0.045), cylBotY - 0.04, 0},
			mprsbV3{s * (cylR + 0.045), topCrossY + 0.06, 0},
			0.020, 0.020, 10,
		)
	}

	// 3. Movable Pinned Press Bed, Twin Arbor V-Blocks & Bearing Workpiece.
	// Two heavy steel support pins through uprights under press bed.
	for _, s := range []float64{-1, 1} {
		p.chrome.addCylinder(
			mprsbV3{s * colX, bedY - 0.06, -uprightD*0.5 - 0.045},
			mprsbV3{s * colX, bedY - 0.06, uprightD*0.5 + 0.045},
			0.018, 0.018, 12,
		)
	}
	// Twin-channel movable press bolster bed.
	for _, sz := range []float64{-1, 1} {
		p.framePaint.addBoxMinMax(
			mprsbV3{-colX - uprightW*0.65, bedY - 0.04, sz*uprightD*0.36 - 0.030},
			mprsbV3{colX + uprightW*0.65, bedY + 0.07, sz*uprightD*0.36 + 0.030},
		)
	}
	// Two notched tool-steel V-arbor plates resting on press bed.
	arborTopY := bedY + 0.105
	for _, s := range []float64{-1, 1} {
		p.toolSteel.addBoxMinMax(
			mprsbV3{s*0.095 - 0.065, bedY + 0.07, -uprightD * 0.62},
			mprsbV3{s*0.095 + 0.065, arborTopY, uprightD * 0.62},
		)
	}
	// Workpiece bushing/sleeve centered on arbor plates.
	workH := 0.055 + rng.rangeF(-0.006, 0.008)
	p.sheetMetal.addRing(
		mprsbV3{0, arborTopY, 0},
		mprsbV3{0, arborTopY + workH, 0},
		0.032, 0.056, 18,
	)

	// 4. Moving Chrome Hydraulic Piston Rod & Hardened Press Nose (reacts to opts.Stroke!).
	openGap := math.Max(0.10, cylBotY-(arborTopY+workH)-0.08)
	noseTipY := arborTopY + workH + openGap*(1.0-opts.Stroke)
	p.chrome.addCylinder(
		mprsbV3{0, noseTipY + 0.04, 0},
		mprsbV3{0, cylBotY, 0},
		cylR*0.48, cylR*0.48, 16,
	)
	p.toolSteel.addCylinder(
		mprsbV3{0, noseTipY, 0},
		mprsbV3{0, noseTipY + 0.045, 0},
		cylR*0.62, cylR*0.56, 16,
	)

	// 5. Side-Mounted Hydraulic Hand Pump, Pressure Gauge & Work Lamp (-lit).
	pumpX := colX + uprightW*0.5 + 0.09
	pumpY := H * 0.44
	// Mounting bracket & hydraulic oil reservoir cylinder.
	p.darkSteel.addBoxMinMax(
		mprsbV3{colX + uprightW*0.4, pumpY - 0.06, -0.05},
		mprsbV3{pumpX + 0.06, pumpY + 0.06, 0.05},
	)
	p.accentPaint.addCylinder(
		mprsbV3{pumpX, pumpY - 0.05, 0},
		mprsbV3{pumpX, pumpY + 0.24, 0},
		0.052, 0.052, 16,
	)
	// Knurled red release valve knob.
	p.safetyRed.addCylinder(
		mprsbV3{pumpX, pumpY + 0.03, 0.05},
		mprsbV3{pumpX, pumpY + 0.03, 0.09},
		0.018, 0.018, 10,
	)
	// Long angled tubular pump handle with rubber grip.
	handleStart := mprsbV3{pumpX + 0.04, pumpY + 0.08, 0.02}
	handleMid := mprsbV3{pumpX + 0.24, pumpY + 0.28, 0.10}
	handleEnd := mprsbV3{pumpX + 0.34, pumpY + 0.38, 0.14}
	p.chrome.addCylinder(handleStart, handleMid, 0.012, 0.012, 10)
	p.rubber.addCylinder(handleMid, handleEnd, 0.018, 0.018, 10)

	// Flexible hydraulic pressure hose from pump to top cylinder port.
	p.rubber.addTube([]mprsbV3{
		{pumpX, pumpY + 0.22, -0.02},
		{pumpX + 0.05, topCrossY + 0.06, -0.04},
		{cylR * 0.9, cylTopY - 0.08, 0},
	}, 0.012, 8)

	// Illuminated oil-filled pressure gauge on upper right upright.
	gaugeCenter := mprsbV3{colX + 0.02, topCrossY + 0.02, uprightD*0.5 + 0.045}
	mprsbAddPressureGauge(p, gaugeCenter, 0.058)

	// Compact magnetic workshop power/E-stop box & work-zone LED on left upright.
	p.darkSteel.addBoxMinMax(
		mprsbV3{-colX - uprightW*0.5 - 0.08, topCrossY - 0.16, -0.05},
		mprsbV3{-colX - uprightW*0.5, topCrossY + 0.02, 0.06},
	)
	p.statusGreen.addBoxMinMax(
		mprsbV3{-colX + uprightW*0.5, topCrossY - 0.10, -0.04},
		mprsbV3{-colX + uprightW*0.5 + 0.02, topCrossY - 0.02, 0.04},
	)
	p.statusRed.addCylinder(
		mprsbV3{-colX - uprightW*0.5 - 0.04, topCrossY + 0.02, 0.0},
		mprsbV3{-colX - uprightW*0.5 - 0.04, topCrossY + 0.055, 0.0},
		0.016, 0.014, 10,
	)

	// 6. Compact Shrouded Pneumatic/Hydraulic Floor Foot Pedal.
	mprsbAddFootPedal(p, colX*0.75, skidLen*0.5+0.24, 0.82, mprsbV3{pumpX, pumpY - 0.04, 0.0}, rng)
}

// -----------------------------------------------------------------------------
// Material Presets, Grounding & Scene Assembly
// -----------------------------------------------------------------------------

type mprsbPalette struct {
	frameName   string
	frameColor  math3d.Vec4
	frameRough  float32
	frameMetal  float32
	accentName  string
	accentColor math3d.Vec4
	accentRough float32
	accentMetal float32
}

func mprsbMaterialPalette(preset string) mprsbPalette {
	switch preset {
	case "vintage":
		return mprsbPalette{
			frameName:   "press_cast_iron_green",
			frameColor:  math3d.Vec4{X: 0.22, Y: 0.32, Z: 0.25, W: 1.0},
			frameRough:  0.56,
			frameMetal:  0.28,
			accentName:  "press_charcoal_trim",
			accentColor: math3d.Vec4{X: 0.17, Y: 0.19, Z: 0.21, W: 1.0},
			accentRough: 0.50,
			accentMetal: 0.45,
		}
	case "workshop":
		return mprsbPalette{
			frameName:   "press_shop_crimson",
			frameColor:  math3d.Vec4{X: 0.62, Y: 0.14, Z: 0.12, W: 1.0},
			frameRough:  0.40,
			frameMetal:  0.30,
			accentName:  "press_matte_slate",
			accentColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0},
			accentRough: 0.52,
			accentMetal: 0.50,
		}
	case "safety":
		return mprsbPalette{
			frameName:   "press_safety_ochre",
			frameColor:  math3d.Vec4{X: 0.80, Y: 0.56, Z: 0.10, W: 1.0},
			frameRough:  0.42,
			frameMetal:  0.24,
			accentName:  "press_dark_graphite",
			accentColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1.0},
			accentRough: 0.48,
			accentMetal: 0.55,
		}
	case "weathered":
		return mprsbPalette{
			frameName:   "press_weathered_gunmetal",
			frameColor:  math3d.Vec4{X: 0.29, Y: 0.27, Z: 0.25, W: 1.0},
			frameRough:  0.74,
			frameMetal:  0.42,
			accentName:  "press_oxidized_rust",
			accentColor: math3d.Vec4{X: 0.36, Y: 0.20, Z: 0.15, W: 1.0},
			accentRough: 0.80,
			accentMetal: 0.32,
		}
	default: // industrial
		return mprsbPalette{
			frameName:   "press_factory_blue",
			frameColor:  math3d.Vec4{X: 0.17, Y: 0.36, Z: 0.49, W: 1.0},
			frameRough:  0.42,
			frameMetal:  0.35,
			accentName:  "press_machine_grey",
			accentColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.81, W: 1.0},
			accentRough: 0.40,
			accentMetal: 0.28,
		}
	}
}

func mprsbGroundParts(parts *mprsbParts) {
	minY := math.Inf(1)
	for _, m := range parts.allMeshes() {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) || math.Abs(minY) < 1e-7 {
		return
	}
	dy := float32(-minY)
	for _, m := range parts.allMeshes() {
		for i := range m.positions {
			m.positions[i].Y += dy
		}
	}
}

func mprsbBuild(opts mprsbOptions) (*scenemodel.Built, mprsbReport, error) {
	rng := mprsbNewRNG(opts.Seed)
	parts := mprsbNewParts()

	switch opts.Style {
	case "hydraulic":
		mprsbBuildHydraulic(parts, opts, rng)
	case "stamping":
		mprsbBuildStamping(parts, opts, rng)
	case "hframe":
		mprsbBuildHFrame(parts, opts, rng)
	default:
		return nil, mprsbReport{}, fmt.Errorf("gen mesh press: unsupported style %q", opts.Style)
	}

	mprsbGroundParts(parts)

	pal := mprsbMaterialPalette(opts.Material)

	screenMat := scenemodel.Material{
		Name:      "press_cnc_hmi_screen",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.18, W: 1.0},
		Roughness: 0.12,
		Metallic:  0.10,
	}
	statusGreenMat := scenemodel.Material{
		Name:      "press_status_green_led",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.18, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.05,
	}
	statusRedMat := scenemodel.Material{
		Name:      "press_status_red_lamp",
		BaseColor: math3d.Vec4{X: 0.45, Y: 0.08, Z: 0.08, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.05,
	}
	if opts.Lit {
		screenMat.BaseColor = math3d.Vec4{X: 0.22, Y: 0.68, Z: 0.86, W: 1.0}
		screenMat.Emissive = math3d.Vec3{X: 0.20, Y: 0.72, Z: 0.95}
		statusGreenMat.BaseColor = math3d.Vec4{X: 0.32, Y: 0.92, Z: 0.42, W: 1.0}
		statusGreenMat.Emissive = math3d.Vec3{X: 0.28, Y: 0.95, Z: 0.40}
		statusRedMat.BaseColor = math3d.Vec4{X: 0.92, Y: 0.16, Z: 0.14, W: 1.0}
		statusRedMat.Emissive = math3d.Vec3{X: 0.95, Y: 0.15, Z: 0.12}
	}

	type mprsbEntry struct {
		sub *mprsbMesh
		mat scenemodel.Material
	}
	entries := []mprsbEntry{
		{
			sub: parts.framePaint,
			mat: scenemodel.Material{
				Name:      pal.frameName,
				BaseColor: pal.frameColor,
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: parts.accentPaint,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: pal.accentColor,
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: parts.darkSteel,
			mat: scenemodel.Material{
				Name:      "press_structural_steel",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.82,
			},
		},
		{
			sub: parts.toolSteel,
			mat: scenemodel.Material{
				Name:      "press_hardened_tool_steel",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.44, Z: 0.47, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			sub: parts.chrome,
			mat: scenemodel.Material{
				Name:      "press_hydraulic_chrome",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.91, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.96,
			},
		},
		{
			sub: parts.safetyYellow,
			mat: scenemodel.Material{
				Name:      "press_safety_yellow",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.69, Z: 0.09, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.12,
			},
		},
		{
			sub: parts.safetyRed,
			mat: scenemodel.Material{
				Name:      "press_estop_red",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.12, Z: 0.12, W: 1.0},
				Roughness: 0.35,
				Metallic:  0.10,
			},
		},
		{
			sub: parts.rubber,
			mat: scenemodel.Material{
				Name:      "press_hose_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: parts.sheetMetal,
			mat: scenemodel.Material{
				Name:      "press_sheet_metal_workpiece",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.69, Z: 0.72, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
		{sub: parts.screenLit, mat: screenMat},
		{sub: parts.statusGreen, mat: statusGreenMat},
		{sub: parts.statusRed, mat: statusRedMat},
	}

	sceneParts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		if e.mat.Emissive.X != 0 || e.mat.Emissive.Y != 0 || e.mat.Emissive.Z != 0 {
			hasEmissive = true
		}
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pressbrake")
	if err := root.AddChild(node); err != nil {
		return nil, mprsbReport{}, fmt.Errorf("gen mesh press: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pressbrake": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pressbrake",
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

	rep := mprsbReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Stroke:      opts.Stroke,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(sceneParts),
		Materials:   matNames,
		BoundsMin:   mprsbCleanVec3(bMin),
		BoundsMax:   mprsbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprsbCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mprsbWriteGLB(outPath string, opts mprsbOptions) (mprsbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprsbReport{}, errors.New("gen mesh press: output path is required")
	}

	built, rep, err := mprsbBuild(opts)
	if err != nil {
		return mprsbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprsbReport{}, fmt.Errorf("gen mesh press: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprsbReport{}, fmt.Errorf("gen mesh press: mkdir: %w", err)
	}
	if err := mprsbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprsbReport{}, fmt.Errorf("gen mesh press: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mprsbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpress-*.tmp")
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
