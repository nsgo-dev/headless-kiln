package meshmi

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

var MeshmillmachineCommand = &clikit.Command{
	Name:    "meshmillmachine",
	Summary: "Generate procedural milling machine GLBs (knee, cnc, boring)",
	Define:  mmllmDefine,
}

const (
	mmllmDefaultStyle  = "knee"
	mmllmDefaultWidth  = 1.5
	mmllmDefaultDepth  = 1.7
	mmllmDefaultHeight = 2.2
	mmllmDefaultOpen   = 0.35
	mmllmDefaultSeed   = int64(1)

	mmllmMinWidth  = 0.9
	mmllmMaxWidth  = 4.5
	mmllmMinDepth  = 1.0
	mmllmMaxDepth  = 5.0
	mmllmMinHeight = 1.4
	mmllmMaxHeight = 4.0
)

type mmllmOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mmllmReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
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

type mmllmResult struct {
	clikit.Result
	mmllmReport
}

func mmllmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		open     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmllmDefaultStyle, "milling machine `style`: knee, cnc, or boring")
	fs.StringVar(&material, "material", "", "body paint `material` preset: enamel, industrial, machinist, weathered, or cleanroom (empty uses style default)")
	fs.Float64Var(&width, "width", mmllmDefaultWidth, "overall machine width along X in `metres` (0.9..4.5)")
	fs.Float64Var(&depth, "depth", mmllmDefaultDepth, "overall machine depth along Z in `metres` (1.0..5.0)")
	fs.Float64Var(&height, "height", mmllmDefaultHeight, "overall machine height along Y in `metres` (1.4..4.0)")
	fs.Float64Var(&open, "open", mmllmDefaultOpen, "sliding enclosure door or safety chip shield opening `ratio` (0.0..1.0)")
	fs.BoolVar(&lit, "lit", true, "enable glowing DRO/CNC readout screen, status beacon, and LED worklamp")
	fs.Int64Var(&seed, "seed", mmllmDefaultSeed, "deterministic PRNG `seed` for handwheel angles, tool carousel, and shop detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh millmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh millmachine needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mmllmValidStyle(style) {
			return clikit.Usagef("-style must be knee, cnc, or boring, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mmllmDefaultMaterialForStyle(style)
		} else if !mmllmValidMaterial(material) {
			return clikit.Usagef("-material must be enamel, industrial, machinist, weathered, or cleanroom, got %q", material)
		}

		if !mmllmInRange(width, mmllmMinWidth, mmllmMaxWidth) {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mmllmMinWidth, mmllmMaxWidth, width)
		}
		if !mmllmInRange(depth, mmllmMinDepth, mmllmMaxDepth) {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mmllmMinDepth, mmllmMaxDepth, depth)
		}
		if !mmllmInRange(height, mmllmMinHeight, mmllmMaxHeight) {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mmllmMinHeight, mmllmMaxHeight, height)
		}
		if !mmllmInRange(open, 0.0, 1.0) {
			return clikit.Usagef("-open must be in [0, 1], got %v", open)
		}

		opts := mmllmOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mmllmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmllmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmillmachine"},
			mmllmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmllmValidStyle(style string) bool {
	switch style {
	case "knee", "cnc", "boring":
		return true
	default:
		return false
	}
}

func mmllmValidMaterial(mat string) bool {
	switch mat {
	case "enamel", "industrial", "machinist", "weathered", "cleanroom":
		return true
	default:
		return false
	}
}

func mmllmDefaultMaterialForStyle(style string) string {
	switch style {
	case "cnc":
		return "industrial"
	case "boring":
		return "machinist"
	default:
		return "enamel"
	}
}

func mmllmInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mmllmRNG struct {
	state uint64
}

func mmllmNewRNG(seed int64) *mmllmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmllmRNG{state: s}
}

func (r *mmllmRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmllmRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmllmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector Math & Submesh Primitives
// -----------------------------------------------------------------------------

type mmllmV3 [3]float64

func mmllmAdd(a, b mmllmV3) mmllmV3           { return mmllmV3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mmllmSub(a, b mmllmV3) mmllmV3           { return mmllmV3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mmllmScale(a mmllmV3, s float64) mmllmV3 { return mmllmV3{a[0] * s, a[1] * s, a[2] * s} }
func mmllmDot(a, b mmllmV3) float64           { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func mmllmCross(a, b mmllmV3) mmllmV3 {
	return mmllmV3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func mmllmLen(a mmllmV3) float64 { return math.Sqrt(mmllmDot(a, a)) }
func mmllmNorm(a mmllmV3) mmllmV3 {
	l := mmllmLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mmllmV3{0, 1, 0}
	}
	return mmllmScale(a, 1.0/l)
}

func mmllmBasisFromDir(dir mmllmV3) (mmllmV3, mmllmV3, mmllmV3) {
	t := mmllmNorm(dir)
	ref := mmllmV3{0, 1, 0}
	if math.Abs(mmllmDot(t, ref)) > 0.92 {
		ref = mmllmV3{1, 0, 0}
	}
	u := mmllmNorm(mmllmCross(ref, t))
	v := mmllmNorm(mmllmCross(t, u))
	return t, u, v
}

type mmllmMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmllmParts struct {
	bodyPaint     *mmllmMesh
	darkSteel     *mmllmMesh
	machinedSteel *mmllmMesh
	chrome        *mmllmMesh
	accentPaint   *mmllmMesh
	rubber        *mmllmMesh
	glass         *mmllmMesh
	brass         *mmllmMesh
	screenGlow    *mmllmMesh
	workLamp      *mmllmMesh
	statusBeacon  *mmllmMesh
}

func mmllmNewParts() *mmllmParts {
	return &mmllmParts{
		bodyPaint:     &mmllmMesh{},
		darkSteel:     &mmllmMesh{},
		machinedSteel: &mmllmMesh{},
		chrome:        &mmllmMesh{},
		accentPaint:   &mmllmMesh{},
		rubber:        &mmllmMesh{},
		glass:         &mmllmMesh{},
		brass:         &mmllmMesh{},
		screenGlow:    &mmllmMesh{},
		workLamp:      &mmllmMesh{},
		statusBeacon:  &mmllmMesh{},
	}
}

func (p *mmllmParts) allMeshes() []*mmllmMesh {
	return []*mmllmMesh{
		p.bodyPaint,
		p.darkSteel,
		p.machinedSteel,
		p.chrome,
		p.accentPaint,
		p.rubber,
		p.glass,
		p.brass,
		p.screenGlow,
		p.workLamp,
		p.statusBeacon,
	}
}

func (m *mmllmMesh) addVert(pos, nrm mmllmV3, u, v float64) uint32 {
	n := mmllmNorm(nrm)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmllmMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmllmMesh) addQuad(p0, p1, p2, p3 mmllmV3, u0, v0, u1, v1 float64) {
	n := mmllmNorm(mmllmCross(mmllmSub(p1, p0), mmllmSub(p2, p0)))
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v0)
	i2 := m.addVert(p2, n, u1, v1)
	i3 := m.addVert(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mmllmAddBox(m *mmllmMesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mmllmV3{x0, y0, z1}, mmllmV3{x1, y0, z1}, mmllmV3{x1, y1, z1}, mmllmV3{x0, y1, z1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mmllmV3{x1, y0, z0}, mmllmV3{x0, y0, z0}, mmllmV3{x0, y1, z0}, mmllmV3{x1, y1, z0}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mmllmV3{x1, y0, z1}, mmllmV3{x1, y0, z0}, mmllmV3{x1, y1, z0}, mmllmV3{x1, y1, z1}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mmllmV3{x0, y0, z0}, mmllmV3{x0, y0, z1}, mmllmV3{x0, y1, z1}, mmllmV3{x0, y1, z0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mmllmV3{x0, y1, z1}, mmllmV3{x1, y1, z1}, mmllmV3{x1, y1, z0}, mmllmV3{x0, y1, z0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mmllmV3{x0, y0, z0}, mmllmV3{x1, y0, z0}, mmllmV3{x1, y0, z1}, mmllmV3{x0, y0, z1}, 0, 0, sx, sz)
}

func mmllmAddOrientedBox(m *mmllmMesh, center, ax, ay, az mmllmV3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ux := mmllmNorm(ax)
	uy := mmllmNorm(ay)
	uz := mmllmNorm(az)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ix, iy, iz float64) mmllmV3 {
		return mmllmAdd(center, mmllmAdd(mmllmScale(ux, ix*hx), mmllmAdd(mmllmScale(uy, iy*hy), mmllmScale(uz, iz*hz))))
	}

	// +Z
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, sx, sy)
	// -Z
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, sx, sy)
	// +X
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, sz, sy)
	// -X
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, sz, sy)
	// +Y
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, sx, sz)
	// -Y
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, sx, sz)
}

func mmllmAddCylinder(m *mmllmMesh, p0, p1 mmllmV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mmllmSub(p1, p0)
	length := mmllmLen(axis)
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	t, u, v := mmllmBasisFromDir(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mmllmAdd(mmllmScale(u, ca), mmllmScale(v, sa))
		nrm := mmllmNorm(mmllmAdd(radDir, mmllmScale(t, slope)))
		uCoord := float64(i) / float64(segs)

		pos0 := mmllmAdd(p0, mmllmScale(radDir, r0))
		pos1 := mmllmAdd(p1, mmllmScale(radDir, r1))
		ring0[i] = m.addVert(pos0, nrm, uCoord, 0)
		ring1[i] = m.addVert(pos1, nrm, uCoord, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		nCap := mmllmScale(t, -1)
		cIdx := m.addVert(p0, nCap, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmllmAdd(mmllmScale(u, ca), mmllmScale(v, sa))
			pos := mmllmAdd(p0, mmllmScale(radDir, r0))
			capRing[i] = m.addVert(pos, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capRing[next], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		nCap := t
		cIdx := m.addVert(p1, nCap, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmllmAdd(mmllmScale(u, ca), mmllmScale(v, sa))
			pos := mmllmAdd(p1, mmllmScale(radDir, r1))
			capRing[i] = m.addVert(pos, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[next])
		}
	}
}

func mmllmAddTorus(m *mmllmMesh, center, axis mmllmV3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	t, u, v := mmllmBasisFromDir(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mmllmAdd(mmllmScale(u, ct), mmllmScale(v, st))
		ringCenter := mmllmAdd(center, mmllmScale(rad, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mmllmAdd(mmllmScale(rad, cp), mmllmScale(t, sp))
			pos := mmllmAdd(ringCenter, mmllmScale(nrm, minorR))
			row[j] = m.addVert(pos, nrm, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mmllmAddTaperedColumn(m *mmllmMesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64) {
	if y1-y0 <= 1e-6 {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5
	b0 := mmllmV3{cx - hx0, y0, cz + hz0}
	b1 := mmllmV3{cx + hx0, y0, cz + hz0}
	b2 := mmllmV3{cx + hx0, y0, cz - hz0}
	b3 := mmllmV3{cx - hx0, y0, cz - hz0}
	t0 := mmllmV3{cx - hx1, y1, cz + hz1}
	t1 := mmllmV3{cx + hx1, y1, cz + hz1}
	t2 := mmllmV3{cx + hx1, y1, cz - hz1}
	t3 := mmllmV3{cx - hx1, y1, cz - hz1}

	m.addQuad(b0, b1, t1, t0, 0, 0, sx0, y1-y0)
	m.addQuad(b1, b2, t2, t1, 0, 0, sz0, y1-y0)
	m.addQuad(b2, b3, t3, t2, 0, 0, sx0, y1-y0)
	m.addQuad(b3, b0, t0, t3, 0, 0, sz0, y1-y0)
	m.addQuad(t0, t1, t2, t3, 0, 0, sx1, sz1)
	m.addQuad(b3, b2, b1, b0, 0, 0, sx0, sz0)
}

// -----------------------------------------------------------------------------
// Reusable Machine-Shop Assemblies
// -----------------------------------------------------------------------------

// mmllmAddHandwheel builds a spoked machinist handwheel with a chrome rim,
// graduated dial collar, and offset folding ball-crank handle.
func mmllmAddHandwheel(p *mmllmParts, center, axis mmllmV3, radius, crankAngle float64) {
	t, u, v := mmllmBasisFromDir(axis)
	hubR := radius * 0.24
	rimMinor := radius * 0.11

	// Graduated brass/machined dial collar behind the wheel.
	mmllmAddCylinder(p.machinedSteel, mmllmSub(center, mmllmScale(t, radius*0.28)), center, hubR*1.25, hubR*1.25, 14, true, true)
	mmllmAddCylinder(p.brass, mmllmSub(center, mmllmScale(t, radius*0.32)), mmllmSub(center, mmllmScale(t, radius*0.26)), hubR*1.32, hubR*1.32, 14, true, true)

	// Center hub & chrome cap nut.
	hubFront := mmllmAdd(center, mmllmScale(t, radius*0.18))
	mmllmAddCylinder(p.darkSteel, center, hubFront, hubR, hubR*0.85, 12, true, true)
	mmllmAddCylinder(p.chrome, hubFront, mmllmAdd(hubFront, mmllmScale(t, radius*0.09)), hubR*0.52, hubR*0.42, 10, true, true)

	// Chrome outer rim torus.
	rimCenter := mmllmAdd(center, mmllmScale(t, radius*0.12))
	mmllmAddTorus(p.chrome, rimCenter, t, radius, rimMinor, 20, 8)

	// Three spokes connecting hub to rim.
	for i := 0; i < 3; i++ {
		ang := crankAngle + float64(i)*2.0*math.Pi/3.0
		dir := mmllmAdd(mmllmScale(u, math.Cos(ang)), mmllmScale(v, math.Sin(ang)))
		s0 := mmllmAdd(center, mmllmScale(dir, hubR*0.7))
		s1 := mmllmAdd(rimCenter, mmllmScale(dir, radius))
		mmllmAddCylinder(p.darkSteel, s0, s1, rimMinor*0.75, rimMinor*0.65, 8, true, true)
	}

	// Revolving ball-crank handle on rim.
	cDir := mmllmAdd(mmllmScale(u, math.Cos(crankAngle)), mmllmScale(v, math.Sin(crankAngle)))
	hBase := mmllmAdd(rimCenter, mmllmScale(cDir, radius))
	hMid := mmllmAdd(hBase, mmllmScale(t, radius*0.48))
	hTip := mmllmAdd(hBase, mmllmScale(t, radius*0.62))
	mmllmAddCylinder(p.chrome, hBase, hMid, rimMinor*0.65, rimMinor*0.95, 8, true, true)
	mmllmAddCylinder(p.rubber, hMid, hTip, rimMinor*1.05, rimMinor*0.65, 8, true, true)
}

// mmllmAddTSlotTable constructs a ground machined-steel X-Y table with recessed
// longitudinal T-slots and end coolant troughs.
func mmllmAddTSlotTable(p *mmllmParts, cx, bottomY, cz, lengthX, thicknessY, widthZ float64, slotCount int) {
	if slotCount < 2 {
		slotCount = 3
	}
	baseH := thicknessY * 0.68
	landH := thicknessY - baseH
	mmllmAddBox(p.machinedSteel, cx, bottomY+baseH*0.5, cz, lengthX, baseH, widthZ)

	// End coolant dams & cast-iron underside skirt.
	damX := lengthX * 0.04
	mmllmAddBox(p.darkSteel, cx-lengthX*0.5+damX*0.5, bottomY+thicknessY*0.52, cz, damX, thicknessY*0.95, widthZ*0.96)
	mmllmAddBox(p.darkSteel, cx+lengthX*0.5-damX*0.5, bottomY+thicknessY*0.52, cz, damX, thicknessY*0.95, widthZ*0.96)
	mmllmAddBox(p.darkSteel, cx, bottomY-thicknessY*0.18, cz, lengthX*0.78, thicknessY*0.36, widthZ*0.72)

	// Raised lands separated by recessed T-slots along X.
	innerLen := lengthX - 2*damX - 0.01
	slotW := (widthZ / float64(slotCount+1)) * 0.24
	landCount := slotCount + 1
	landW := (widthZ - float64(slotCount)*slotW) / float64(landCount)
	startZ := cz - widthZ*0.5
	for i := 0; i < landCount; i++ {
		lz := startZ + float64(i)*(landW+slotW) + landW*0.5
		mmllmAddBox(p.machinedSteel, cx, bottomY+baseH+landH*0.5, lz, innerLen, landH, landW)
	}
	// Dark slot floor strips for crisp T-slot visual contrast.
	for i := 0; i < slotCount; i++ {
		sz := startZ + float64(i+1)*landW + (float64(i)+0.5)*slotW
		mmllmAddBox(p.darkSteel, cx, bottomY+baseH+landH*0.08, sz, innerLen, landH*0.16, slotW*0.85)
	}
}

// mmllmAddKurtVise builds a Kurt-style precision machinist vise with hardened
// jaws, leadscrew hex, hold-down ears, and a clamped billet workpiece.
func mmllmAddKurtVise(p *mmllmParts, cx, tableTopY, cz, scale float64, rng *mmllmRNG) {
	bodyW := 0.165 * scale
	bodyH := 0.072 * scale
	bodyD := 0.34 * scale

	// Cast-iron / accent vise base & hold-down flanges.
	mmllmAddBox(p.accentPaint, cx, tableTopY+bodyH*0.5, cz, bodyW, bodyH, bodyD)
	mmllmAddBox(p.darkSteel, cx-bodyW*0.58, tableTopY+bodyH*0.16, cz, bodyW*0.18, bodyH*0.32, bodyD*0.82)
	mmllmAddBox(p.darkSteel, cx+bodyW*0.58, tableTopY+bodyH*0.16, cz, bodyW*0.18, bodyH*0.32, bodyD*0.82)
	// T-slot hold-down bolts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.28, 0.28} {
			bx := cx + sx*bodyW*0.58
			bz := cz + sz*bodyD
			mmllmAddCylinder(p.chrome, mmllmV3{bx, tableTopY + bodyH*0.32, bz}, mmllmV3{bx, tableTopY + bodyH*0.52, bz}, 0.011*scale, 0.011*scale, 6, true, true)
		}
	}

	// Ground top slideway rails.
	mmllmAddBox(p.machinedSteel, cx, tableTopY+bodyH+0.008*scale, cz, bodyW*0.92, 0.016*scale, bodyD*0.92)

	// Fixed rear jaw & hardened jaw plate.
	jawH := 0.056 * scale
	jawD := 0.036 * scale
	rearJawZ := cz - bodyD*0.34
	mmllmAddBox(p.accentPaint, cx, tableTopY+bodyH+0.016*scale+jawH*0.5, rearJawZ, bodyW*0.96, jawH, jawD)
	mmllmAddBox(p.machinedSteel, cx, tableTopY+bodyH+0.016*scale+jawH*0.52, rearJawZ+jawD*0.5+0.007*scale, bodyW*0.94, jawH*0.9, 0.014*scale)

	// Movable front jaw & hardened plate.
	jawGap := (0.07 + rng.rangeF(-0.012, 0.018)) * scale
	frontJawZ := rearJawZ + jawD + 0.014*scale + jawGap + 0.014*scale + jawD*0.5
	mmllmAddBox(p.darkSteel, cx, tableTopY+bodyH+0.016*scale+jawH*0.5, frontJawZ, bodyW*0.94, jawH, jawD)
	mmllmAddBox(p.machinedSteel, cx, tableTopY+bodyH+0.016*scale+jawH*0.52, frontJawZ-jawD*0.5-0.007*scale, bodyW*0.92, jawH*0.9, 0.014*scale)

	// Front vise leadscrew hex & handle boss.
	screwZ0 := cz + bodyD*0.5
	screwZ1 := screwZ0 + 0.048*scale
	mmllmAddCylinder(p.chrome, mmllmV3{cx, tableTopY + bodyH*0.55, screwZ0}, mmllmV3{cx, tableTopY + bodyH*0.55, screwZ1}, 0.016*scale, 0.016*scale, 6, true, true)

	// Clamped billet workpiece sitting on parallels between the jaws.
	wpZ := (rearJawZ + jawD*0.5 + 0.014*scale + frontJawZ - jawD*0.5 - 0.014*scale) * 0.5
	wpH := jawH * 0.88
	wpW := bodyW * 0.78
	mmllmAddBox(p.machinedSteel, cx, tableTopY+bodyH+0.016*scale+wpH*0.62, wpZ, wpW, wpH*0.82, jawGap*0.96)
	// Machined pocket cut step on top of the workpiece.
	mmllmAddBox(p.brass, cx, tableTopY+bodyH+0.016*scale+wpH*1.04, wpZ, wpW*0.55, 0.008*scale, jawGap*0.52)
}

// mmllmAddSpindleAndEndmill builds a precision vertical spindle nose, collet
// chuck, and fluted carbide endmill extending downward from topY.
func mmllmAddSpindleAndEndmill(p *mmllmParts, cx, topY, cz, quillR, quillLen float64) {
	// Chrome quill sleeve.
	qBot := topY - quillLen
	mmllmAddCylinder(p.chrome, mmllmV3{cx, topY, cz}, mmllmV3{cx, qBot, cz}, quillR, quillR, 18, true, true)
	// Spindle nose flange & brass lock ring.
	noseBot := qBot - quillR*0.65
	mmllmAddCylinder(p.darkSteel, mmllmV3{cx, qBot, cz}, mmllmV3{cx, qBot - quillR*0.18, cz}, quillR*1.16, quillR*1.16, 16, true, true)
	mmllmAddCylinder(p.machinedSteel, mmllmV3{cx, qBot - quillR*0.18, cz}, mmllmV3{cx, noseBot, cz}, quillR*0.86, quillR*0.64, 16, true, true)
	// Collet nut & toolholder taper.
	nutBot := noseBot - quillR*0.55
	mmllmAddCylinder(p.darkSteel, mmllmV3{cx, noseBot, cz}, mmllmV3{cx, nutBot, cz}, quillR*0.56, quillR*0.48, 8, true, true)
	// Fluted endmill cutter.
	millBot := nutBot - quillR*1.55
	mmllmAddCylinder(p.chrome, mmllmV3{cx, nutBot, cz}, mmllmV3{cx, millBot, cz}, quillR*0.24, quillR*0.22, 10, true, true)
}

// mmllmAddArticulatedPendant constructs a multi-joint articulated control arm
// and tilted DRO or CNC operator pendant with glowing screen, keypad, and E-stop.
func mmllmAddArticulatedPendant(p *mmllmParts, mountPt, headPt mmllmV3, panelW, panelH, panelD float64, isCNC bool) {
	// Pivot flange on machine body.
	mmllmAddCylinder(p.darkSteel, mmllmSub(mountPt, mmllmV3{0.02, 0, 0}), mmllmAdd(mountPt, mmllmV3{0.02, 0, 0}), 0.042, 0.042, 12, true, true)

	// Two-segment articulated elbow arm.
	elbow := mmllmV3{
		(mountPt[0] + headPt[0]) * 0.5,
		math.Max(mountPt[1], headPt[1]) + 0.08,
		(mountPt[2]+headPt[2])*0.5 - 0.05,
	}
	mmllmAddCylinder(p.darkSteel, mountPt, elbow, 0.024, 0.022, 10, true, true)
	mmllmAddCylinder(p.chrome, mmllmSub(elbow, mmllmV3{0, 0.032, 0}), mmllmAdd(elbow, mmllmV3{0, 0.032, 0}), 0.032, 0.032, 12, true, true)
	mmllmAddCylinder(p.darkSteel, elbow, headPt, 0.022, 0.020, 10, true, true)
	mmllmAddCylinder(p.chrome, mmllmSub(headPt, mmllmV3{0, 0.03, 0}), mmllmAdd(headPt, mmllmV3{0, 0.03, 0}), 0.028, 0.028, 12, true, true)

	// Pendant enclosure slightly angled toward the operator (+Z, slight yaw toward center).
	yaw := -0.22
	if headPt[0] < 0 {
		yaw = 0.22
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	ax := mmllmV3{cy, 0, -sy}
	ay := mmllmV3{0, 1, 0}
	az := mmllmV3{sy, 0, cy}

	boxCenter := mmllmAdd(headPt, mmllmScale(az, panelD*0.5))
	mmllmAddOrientedBox(p.darkSteel, boxCenter, ax, ay, az, panelW, panelH, panelD)
	// Front bezel frame.
	bezelCenter := mmllmAdd(headPt, mmllmScale(az, panelD+0.006))
	mmllmAddOrientedBox(p.bodyPaint, bezelCenter, ax, ay, az, panelW*0.95, panelH*0.95, 0.012)

	// Glowing DRO / CNC display screen.
	scrW := panelW * 0.78
	scrH := panelH * 0.42
	scrY := panelH * 0.18
	if !isCNC {
		scrW = panelW * 0.82
		scrH = panelH * 0.48
		scrY = panelH * 0.14
	}
	scrCenter := mmllmAdd(mmllmAdd(headPt, mmllmScale(az, panelD+0.014)), mmllmScale(ay, scrY))
	mmllmAddOrientedBox(p.screenGlow, scrCenter, ax, ay, az, scrW, scrH, 0.008)

	// Keypad matrix below screen.
	rows := 3
	cols := 4
	if isCNC {
		rows = 4
		cols = 5
	}
	kpW := panelW * 0.56
	kpH := panelH * 0.28
	kpBase := mmllmAdd(mmllmAdd(headPt, mmllmScale(az, panelD+0.015)), mmllmAdd(mmllmScale(ax, -panelW*0.12), mmllmScale(ay, -panelH*0.22)))
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			fx := (float64(c)/float64(cols-1) - 0.5) * kpW
			fy := (float64(r)/float64(rows-1) - 0.5) * kpH
			kPos := mmllmAdd(kpBase, mmllmAdd(mmllmScale(ax, fx), mmllmScale(ay, fy)))
			mmllmAddOrientedBox(p.rubber, kPos, ax, ay, az, kpW/float64(cols)*0.65, kpH/float64(rows)*0.62, 0.010)
		}
	}

	// Emergency-stop mushroom button (red accent collar + cap).
	ePos := mmllmAdd(mmllmAdd(headPt, mmllmScale(az, panelD+0.014)), mmllmAdd(mmllmScale(ax, panelW*0.30), mmllmScale(ay, -panelH*0.24)))
	mmllmAddCylinder(p.brass, ePos, mmllmAdd(ePos, mmllmScale(az, 0.012)), 0.022, 0.022, 10, true, true)
	mmllmAddCylinder(p.accentPaint, mmllmAdd(ePos, mmllmScale(az, 0.012)), mmllmAdd(ePos, mmllmScale(az, 0.028)), 0.018, 0.020, 12, true, true)

	// CNC rotary MPG jog wheel if CNC style.
	if isCNC {
		jPos := mmllmAdd(mmllmAdd(headPt, mmllmScale(az, panelD+0.012)), mmllmAdd(mmllmScale(ax, panelW*0.30), mmllmScale(ay, -panelH*0.02)))
		mmllmAddCylinder(p.chrome, jPos, mmllmAdd(jPos, mmllmScale(az, 0.018)), 0.032, 0.030, 14, true, true)
	}
}

// mmllmAddGooseneckLamp adds a flexible articulated LED worklamp illuminating
// the spindle and vise zone.
func mmllmAddGooseneckLamp(p *mmllmParts, basePt, headPt mmllmV3) {
	mid := mmllmV3{
		(basePt[0] + headPt[0]) * 0.5,
		math.Max(basePt[1], headPt[1]) + 0.09,
		(basePt[2] + headPt[2]) * 0.5,
	}
	mmllmAddCylinder(p.rubber, basePt, mid, 0.011, 0.010, 8, true, true)
	mmllmAddCylinder(p.rubber, mid, headPt, 0.010, 0.009, 8, true, true)
	aimDir := mmllmNorm(mmllmSub(mmllmV3{0, headPt[1] - 0.35, headPt[2] + 0.12}, headPt))
	hoodTip := mmllmAdd(headPt, mmllmScale(aimDir, 0.075))
	mmllmAddCylinder(p.darkSteel, headPt, hoodTip, 0.018, 0.036, 12, true, true)
	mmllmAddCylinder(p.workLamp, mmllmAdd(headPt, mmllmScale(aimDir, 0.068)), mmllmAdd(headPt, mmllmScale(aimDir, 0.078)), 0.030, 0.030, 12, true, true)
}

// -----------------------------------------------------------------------------
// Style 1: Classic Bridgeport-Style Vertical Turret Knee Mill
// -----------------------------------------------------------------------------

func mmllmBuildKnee(p *mmllmParts, opts mmllmOptions, rng *mmllmRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Scale structural proportions cleanly within requested envelope.
	baseW := w * 0.52
	baseD := d * 0.62
	baseH := h * 0.055
	colZ := -d * 0.18

	// Floor leveling pads (rubber) under cast-iron base.
	padH := 0.025
	for _, sx := range []float64{-0.42, 0.42} {
		for _, sz := range []float64{-0.42, 0.42} {
			px := sx * baseW
			pz := colZ + sz*baseD + d*0.08
			mmllmAddCylinder(p.rubber, mmllmV3{px, 0, pz}, mmllmV3{px, padH, pz}, 0.055, 0.05, 10, true, true)
		}
	}

	// Flared cast-iron floor base & coolant sump lip.
	mmllmAddBox(p.bodyPaint, 0, padH+baseH*0.5, colZ+d*0.08, baseW, baseH, baseD)
	mmllmAddBox(p.darkSteel, 0, padH+baseH+0.012, colZ+d*0.08, baseW*0.92, 0.024, baseD*0.92)

	// Tapered cast-iron vertical column.
	colY0 := padH + baseH
	colY1 := h * 0.66
	colW0, colD0 := baseW*0.66, baseD*0.52
	colW1, colD1 := baseW*0.50, baseD*0.42
	mmllmAddTaperedColumn(p.bodyPaint, 0, colY0, colY1, colZ, colW0, colD0, colW1, colD1)

	// Precision ground vertical dovetail ways on front face of column.
	wayFrontZ := colZ + colD0*0.48
	mmllmAddBox(p.machinedSteel, 0, (colY0+colY1)*0.48, wayFrontZ, colW1*0.62, (colY1-colY0)*0.78, 0.045)
	// Rear electrical control box & disconnect switch.
	mmllmAddBox(p.darkSteel, 0, colY0+(colY1-colY0)*0.55, colZ-colD0*0.52, colW1*0.72, (colY1-colY0)*0.34, 0.12)
	mmllmAddBox(p.accentPaint, colW1*0.18, colY0+(colY1-colY0)*0.62, colZ-colD0*0.585, 0.05, 0.08, 0.02)

	// Elevating knee screw pedestal rising from base.
	kneeBotY := h * 0.28
	kneeTopY := h * 0.45
	kneeZ := wayFrontZ + d*0.16
	mmllmAddCylinder(p.darkSteel, mmllmV3{0, colY0, kneeZ}, mmllmV3{0, kneeBotY + 0.04, kneeZ}, 0.068, 0.062, 14, true, true)
	mmllmAddCylinder(p.chrome, mmllmV3{0, colY0 + 0.04, kneeZ}, mmllmV3{0, kneeBotY + 0.02, kneeZ}, 0.036, 0.036, 12, true, true)

	// Heavy cast-iron elevating knee with tapered gusset underside.
	kneeW := baseW * 0.56
	kneeD := d * 0.34
	mmllmAddTaperedColumn(p.bodyPaint, 0, kneeBotY, kneeTopY, kneeZ, kneeW*0.62, kneeD*0.58, kneeW, kneeD)
	// Knee top dovetail ways & accordion rubber way cover against column.
	mmllmAddBox(p.machinedSteel, 0, kneeTopY+0.018, kneeZ, kneeW*0.72, 0.036, kneeD*0.92)
	mmllmAddBox(p.rubber, 0, kneeTopY+0.045, wayFrontZ+0.04, kneeW*0.76, 0.045, 0.08)

	// Cross-slide saddle riding on the knee.
	saddleY0 := kneeTopY + 0.036
	saddleH := h * 0.042
	saddleZ := kneeZ + 0.03
	mmllmAddBox(p.bodyPaint, 0, saddleY0+saddleH*0.5, saddleZ, w*0.48, saddleH, kneeD*0.58)
	mmllmAddBox(p.brass, w*0.245, saddleY0+saddleH*0.5, saddleZ, 0.02, saddleH*0.5, kneeD*0.42)

	// Machined steel T-slotted X-Y table.
	tableY0 := saddleY0 + saddleH
	tableH := h * 0.044
	tableLenX := w * 0.88
	tableW := d * 0.20
	mmllmAddTSlotTable(p, 0, tableY0, saddleZ, tableLenX, tableH, tableW, 3)

	// Handwheels: X-axis (left & right ends), Y-axis (front of knee), Z-axis (left of knee).
	hwR := math.Min(w, h) * 0.072
	// X-axis right handwheel.
	mmllmAddHandwheel(p, mmllmV3{tableLenX*0.5 + 0.03, tableY0 + tableH*0.45, saddleZ}, mmllmV3{1, 0, 0}, hwR, rng.rangeF(0, 2*math.Pi))
	// X-axis left power-feed box + handwheel.
	mmllmAddBox(p.darkSteel, -tableLenX*0.5-0.065, tableY0+tableH*0.35, saddleZ, 0.13, 0.12, 0.11)
	mmllmAddHandwheel(p, mmllmV3{-tableLenX*0.5 - 0.145, tableY0 + tableH*0.45, saddleZ}, mmllmV3{-1, 0, 0}, hwR*0.88, rng.rangeF(0, 2*math.Pi))
	// Y-axis front cross-feed handwheel.
	mmllmAddHandwheel(p, mmllmV3{0, kneeTopY - 0.03, kneeZ + kneeD*0.5 + 0.045}, mmllmV3{0, 0, 1}, hwR*1.05, rng.rangeF(0, 2*math.Pi))
	// Z-axis knee elevation crank (left side of knee).
	mmllmAddHandwheel(p, mmllmV3{-kneeW*0.5 - 0.05, (kneeBotY + kneeTopY) * 0.52, kneeZ}, mmllmV3{-1, 0, 0}, hwR*1.12, rng.rangeF(0, 2*math.Pi))

	// Kurt-style machinist vise bolted to center of T-slot table.
	viseScale := math.Min(w/1.5, d/1.7)
	if viseScale < 0.75 {
		viseScale = 0.75
	}
	if viseScale > 1.35 {
		viseScale = 1.35
	}
	mmllmAddKurtVise(p, rng.rangeF(-0.04, 0.04)*w, tableY0+tableH, saddleZ, viseScale, rng)

	// Swiveling turret ring atop column.
	turretH := h * 0.048
	turretR := colW1 * 0.54
	mmllmAddCylinder(p.bodyPaint, mmllmV3{0, colY1, colZ}, mmllmV3{0, colY1 + turretH, colZ}, turretR, turretR*1.04, 20, true, true)
	mmllmAddTorus(p.darkSteel, mmllmV3{0, colY1 + turretH*0.5, colZ}, mmllmV3{0, 1, 0}, turretR*1.02, 0.015, 20, 6)

	// Sliding overarm ram extending forward over the table.
	ramY0 := colY1 + turretH
	ramH := h * 0.095
	ramZ0 := colZ - d*0.24
	ramZ1 := saddleZ + 0.02
	ramLen := ramZ1 - ramZ0
	ramCz := (ramZ0 + ramZ1) * 0.5
	mmllmAddBox(p.bodyPaint, 0, ramY0+ramH*0.5, ramCz, colW1*0.62, ramH, ramLen)
	mmllmAddBox(p.machinedSteel, 0, ramY0+ramH*0.08, ramCz, colW1*0.66, ramH*0.18, ramLen*0.92)

	// Knuckle & vertical turret milling head (Bridgeport J-head silhouette).
	headZ := saddleZ
	headBaseY := ramY0 - h*0.03
	headTopY := h * 0.90
	// Front vertical spindle housing.
	mmllmAddBox(p.bodyPaint, 0, (headBaseY+headTopY)*0.48, headZ, w*0.18, headTopY-headBaseY, d*0.16)
	// Stepped belt-drive upper hood bridging spindle to rear motor.
	beltH := h * 0.085
	beltZ := headZ - d*0.10
	mmllmAddBox(p.bodyPaint, 0, headTopY-beltH*0.4, beltZ, w*0.22, beltH, d*0.32)
	mmllmAddBox(p.accentPaint, 0, headTopY-beltH*0.4, headZ+d*0.065, w*0.16, beltH*0.45, 0.018)

	// Vertical electric drive motor mounted at rear of belt hood.
	motorZ := headZ - d*0.21
	motorR := math.Min(w, d) * 0.082
	mmllmAddCylinder(p.darkSteel, mmllmV3{0, headTopY - beltH*0.2, motorZ}, mmllmV3{0, h, motorZ}, motorR, motorR*0.95, 16, true, true)
	// Cooling fins around motor.
	for i := 0; i < 4; i++ {
		fy := headTopY + float64(i)*((h-headTopY)*0.22)
		mmllmAddTorus(p.darkSteel, mmllmV3{0, fy, motorZ}, mmllmV3{0, 1, 0}, motorR*1.04, 0.008, 16, 6)
	}

	// Quill, vertical spindle nose, collet chuck, and fluted endmill.
	quillLen := (headBaseY - (tableY0 + tableH)) * 0.44
	if quillLen < 0.14 {
		quillLen = 0.14
	}
	mmllmAddSpindleAndEndmill(p, 0, headBaseY, headZ, math.Min(w, d)*0.032, quillLen)

	// Right-side 3-spoke quill feed spider handle.
	spiderPt := mmllmV3{w*0.09 + 0.03, headBaseY + (headTopY-headBaseY)*0.32, headZ}
	mmllmAddCylinder(p.chrome, mmllmV3{w * 0.09, spiderPt[1], headZ}, spiderPt, 0.022, 0.022, 10, true, true)
	for i := 0; i < 3; i++ {
		ang := 0.4 + float64(i)*2.0*math.Pi/3.0
		tip := mmllmV3{spiderPt[0] + 0.03, spiderPt[1] + 0.16*math.Cos(ang), spiderPt[2] + 0.16*math.Sin(ang)}
		mmllmAddCylinder(p.chrome, spiderPt, tip, 0.008, 0.007, 8, true, true)
		mmllmAddCylinder(p.rubber, tip, mmllmAdd(tip, mmllmScale(mmllmNorm(mmllmSub(tip, spiderPt)), 0.03)), 0.015, 0.013, 8, true, true)
	}

	// Flexible brass/rubber coolant nozzle aimed at endmill.
	cBase := mmllmV3{-w * 0.09, headBaseY + 0.02, headZ}
	cMid := mmllmV3{-w * 0.12, headBaseY - quillLen*0.55, headZ + 0.06}
	cTip := mmllmV3{-0.04, headBaseY - quillLen*1.05, headZ + 0.02}
	mmllmAddCylinder(p.rubber, cBase, cMid, 0.009, 0.009, 8, true, true)
	mmllmAddCylinder(p.brass, cMid, cTip, 0.009, 0.006, 8, true, true)

	// Pivoting polycarbonate safety chip shield controlled by -open (0..1).
	pivotX := -w * 0.12
	pivotY := headBaseY - quillLen*0.35
	pivotZ := headZ + d*0.09
	mmllmAddCylinder(p.darkSteel, mmllmV3{pivotX, pivotY + 0.08, pivotZ}, mmllmV3{pivotX, pivotY - 0.08, pivotZ}, 0.012, 0.012, 8, true, true)
	shieldAngle := opts.Open * (math.Pi * 0.58)
	cs, ss := math.Cos(shieldAngle), math.Sin(shieldAngle)
	sAx := mmllmV3{cs, 0, ss}
	sAy := mmllmV3{0, 1, 0}
	sAz := mmllmV3{-ss, 0, cs}
	shieldW := w * 0.24
	shieldH := quillLen * 1.15
	shieldCenter := mmllmAdd(mmllmV3{pivotX, pivotY - shieldH*0.25, pivotZ}, mmllmScale(sAx, shieldW*0.5))
	mmllmAddOrientedBox(p.glass, shieldCenter, sAx, sAy, sAz, shieldW, shieldH, 0.008)
	// Shield top & bottom frame bars.
	mmllmAddOrientedBox(p.darkSteel, mmllmAdd(shieldCenter, mmllmScale(sAy, shieldH*0.5)), sAx, sAy, sAz, shieldW, 0.016, 0.016)
	mmllmAddOrientedBox(p.darkSteel, mmllmAdd(shieldCenter, mmllmScale(sAy, -shieldH*0.5)), sAx, sAy, sAz, shieldW, 0.016, 0.016)

	// Articulated DRO control pendant mounted to left side of column.
	droMount := mmllmV3{-colW1 * 0.5, colY1 - h*0.08, colZ + 0.04}
	droHead := mmllmV3{-w * 0.40, h * 0.64, saddleZ + 0.04}
	mmllmAddArticulatedPendant(p, droMount, droHead, 0.28, 0.20, 0.075, false)

	// Gooseneck LED worklamp on right side of ram.
	lampBase := mmllmV3{colW1 * 0.32, ramY0 + ramH*0.4, headZ - 0.08}
	lampHead := mmllmV3{w * 0.20, headBaseY + 0.05, headZ + 0.05}
	mmllmAddGooseneckLamp(p, lampBase, lampHead)

	// Power/spindle status beacon on top of head hood.
	mmllmAddCylinder(p.darkSteel, mmllmV3{w * 0.08, headTopY, beltZ}, mmllmV3{w * 0.08, headTopY + 0.04, beltZ}, 0.022, 0.020, 10, true, true)
	mmllmAddCylinder(p.statusBeacon, mmllmV3{w * 0.08, headTopY + 0.04, beltZ}, mmllmV3{w * 0.08, headTopY + 0.09, beltZ}, 0.019, 0.019, 10, true, true)
}

// -----------------------------------------------------------------------------
// Style 2: Enclosed 3-Axis / 5-Axis CNC Vertical Machining Center
// -----------------------------------------------------------------------------

func mmllmBuildCNC(p *mmllmParts, opts mmllmOptions, rng *mmllmRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Leveling feet pads.
	padH := 0.03
	for _, sx := range []float64{-0.44, 0.0, 0.44} {
		for _, sz := range []float64{-0.42, 0.42} {
			mmllmAddCylinder(p.rubber, mmllmV3{sx * w, 0, sz * d}, mmllmV3{sx * w, padH, sz * d}, 0.06, 0.055, 10, true, true)
		}
	}

	// Heavy lower machine base & recessed chip pan.
	baseH := h * 0.27
	mmllmAddBox(p.darkSteel, 0, padH+baseH*0.5, 0, w*0.96, baseH, d*0.92)
	// Front chip-pan apron & accent stripe.
	mmllmAddBox(p.bodyPaint, 0, padH+baseH*0.52, d*0.465, w*0.94, baseH*0.84, 0.03)
	mmllmAddBox(p.accentPaint, 0, padH+baseH*0.86, d*0.482, w*0.92, baseH*0.14, 0.014)

	// Enclosure walls framing the front machining bay opening.
	bayY0 := padH + baseH
	bayY1 := h * 0.84
	bayH := bayY1 - bayY0
	wallT := 0.065

	// Rear enclosure wall & electrical cabinet.
	mmllmAddBox(p.bodyPaint, 0, bayY0+bayH*0.5, -d*0.44, w*0.96, bayH, wallT)
	mmllmAddBox(p.darkSteel, 0, bayY0+bayH*0.45, -d*0.49, w*0.62, bayH*0.72, 0.10)

	// Left & right enclosure sidewalls with recessed service panels.
	mmllmAddBox(p.bodyPaint, -w*0.48+wallT*0.5, bayY0+bayH*0.5, 0, wallT, bayH, d*0.92)
	mmllmAddBox(p.bodyPaint, w*0.48-wallT*0.5, bayY0+bayH*0.5, 0, wallT, bayH, d*0.92)
	mmllmAddBox(p.darkSteel, -w*0.482, bayY0+bayH*0.46, 0, 0.016, bayH*0.66, d*0.54)
	mmllmAddBox(p.darkSteel, w*0.482, bayY0+bayH*0.46, 0, 0.016, bayH*0.66, d*0.54)

	// Front left & right fixed corner pilasters flanking the sliding door bay.
	pilasterW := w * 0.14
	frontZ := d * 0.44
	mmllmAddBox(p.bodyPaint, -w*0.48+pilasterW*0.5, bayY0+bayH*0.5, frontZ, pilasterW, bayH, wallT)
	mmllmAddBox(p.bodyPaint, w*0.48-pilasterW*0.5, bayY0+bayH*0.5, frontZ, pilasterW, bayH, wallT)

	// Top sloped sheet-metal hood & upper spindle clearance canopy.
	hoodH := h - bayY1
	mmllmAddTaperedColumn(p.bodyPaint, 0, bayY1, h-0.02, 0, w*0.96, d*0.92, w*0.86, d*0.82)
	mmllmAddBox(p.accentPaint, 0, bayY1+hoodH*0.26, frontZ+wallT*0.5+0.008, w*0.92, hoodH*0.26, 0.018)

	// Linear door tracks (top & bottom) across front opening.
	openW := w*0.96 - 2*pilasterW
	trackZ := frontZ + wallT*0.5 + 0.018
	mmllmAddBox(p.darkSteel, 0, bayY0+0.022, trackZ, w*0.94, 0.044, 0.045)
	mmllmAddBox(p.darkSteel, 0, bayY1-0.022, trackZ, w*0.94, 0.044, 0.045)

	// Twin sliding enclosure doors with polycarbonate safety glass windows.
	// -open 0.0 = meeting at X=0; -open 1.0 = slid wide outward along front tracks.
	doorW := openW * 0.51
	doorH := bayH - 0.06
	doorY := bayY0 + bayH*0.5
	maxSlide := openW * 0.38
	slideOffset := opts.Open * maxSlide
	frameW := doorW * 0.14
	frameH := doorH * 0.13

	for _, side := range []float64{-1, 1} {
		dcx := side * (doorW*0.5 + slideOffset)
		dz := trackZ + 0.014
		// Outer perimeter rails of the sliding door.
		mmllmAddBox(p.bodyPaint, dcx, doorY+doorH*0.5-frameH*0.5, dz, doorW, frameH, 0.028)
		mmllmAddBox(p.bodyPaint, dcx, doorY-doorH*0.5+frameH*0.5, dz, doorW, frameH, 0.028)
		mmllmAddBox(p.bodyPaint, dcx-doorW*0.5+frameW*0.5, doorY, dz, frameW, doorH-2*frameH, 0.028)
		mmllmAddBox(p.bodyPaint, dcx+doorW*0.5-frameW*0.5, doorY, dz, frameW, doorH-2*frameH, 0.028)
		// Rubber meeting-edge seal strip.
		mmllmAddBox(p.rubber, dcx-side*(doorW*0.5+0.006), doorY, dz, 0.012, doorH*0.96, 0.030)
		// Polycarbonate viewing window.
		mmllmAddBox(p.glass, dcx, doorY, dz, doorW-2*frameW, doorH-2*frameH, 0.010)
		// Vertical chrome door handle near center edge.
		hx := dcx - side*(doorW*0.5-frameW*0.55)
		mmllmAddCylinder(p.chrome, mmllmV3{hx, doorY - 0.16, dz + 0.036}, mmllmV3{hx, doorY + 0.16, dz + 0.036}, 0.011, 0.011, 10, true, true)
		mmllmAddCylinder(p.chrome, mmllmV3{hx, doorY - 0.14, dz + 0.014}, mmllmV3{hx, doorY - 0.14, dz + 0.036}, 0.009, 0.009, 8, true, true)
		mmllmAddCylinder(p.chrome, mmllmV3{hx, doorY + 0.14, dz + 0.014}, mmllmV3{hx, doorY + 0.14, dz + 0.036}, 0.009, 0.009, 8, true, true)
	}

	// Interior machining chamber: cast-iron column, linear rails, vertical spindle head.
	colZ := -d * 0.22
	mmllmAddBox(p.darkSteel, 0, bayY0+bayH*0.52, colZ, w*0.26, bayH*0.92, d*0.22)
	// Vertical linear guideways on interior column face.
	for _, rx := range []float64{-w * 0.08, w * 0.08} {
		mmllmAddBox(p.machinedSteel, rx, bayY0+bayH*0.54, colZ+d*0.115, 0.028, bayH*0.82, 0.025)
	}
	// Heavy CNC vertical spindle head carriage.
	headY := bayY0 + bayH*0.64
	headZ := 0.02
	mmllmAddBox(p.darkSteel, 0, headY, (colZ+headZ)*0.5, w*0.24, bayH*0.26, (headZ-colZ)+0.16)
	mmllmAddBox(p.bodyPaint, 0, headY+0.02, headZ+0.08, w*0.22, bayH*0.22, 0.04)
	mmllmAddSpindleAndEndmill(p, 0, headY-bayH*0.13, headZ, math.Min(w, d)*0.034, bayH*0.15)

	// Interior X-Y table with T-slots & 5-axis trunnion rotary cradle + Kurt vise.
	bedY := bayY0 + 0.06
	mmllmAddBox(p.darkSteel, 0, bedY+0.05, headZ, w*0.52, 0.10, d*0.36)
	tableY := bedY + 0.10
	tableH := 0.065
	mmllmAddTSlotTable(p, 0, tableY, headZ, w*0.58, tableH, d*0.30, 4)
	// 5-axis trunnion end-brackets on table edges.
	for _, sx := range []float64{-1, 1} {
		mmllmAddBox(p.darkSteel, sx*w*0.24, tableY+tableH+0.05, headZ, 0.055, 0.10, d*0.24)
		mmllmAddCylinder(p.machinedSteel, mmllmV3{sx * w * 0.27, tableY + tableH + 0.06, headZ}, mmllmV3{sx * w * 0.21, tableY + tableH + 0.06, headZ}, 0.038, 0.038, 12, true, true)
	}
	viseScale := math.Min(w/1.6, d/1.7)
	if viseScale < 0.72 {
		viseScale = 0.72
	}
	if viseScale > 1.25 {
		viseScale = 1.25
	}
	mmllmAddKurtVise(p, 0, tableY+tableH, headZ, viseScale, rng)

	// Side-mount Automatic Tool Changer (ATC) carousel drum inside upper-left bay.
	atcCenter := mmllmV3{-w * 0.28, bayY0 + bayH*0.66, -d * 0.04}
	atcR := math.Min(w, h) * 0.105
	mmllmAddCylinder(p.darkSteel, mmllmSub(atcCenter, mmllmV3{0, 0.035, 0}), mmllmAdd(atcCenter, mmllmV3{0, 0.035, 0}), atcR, atcR, 20, true, true)
	mmllmAddTorus(p.machinedSteel, atcCenter, mmllmV3{0, 1, 0}, atcR, 0.012, 20, 6)
	toolCount := 10
	for i := 0; i < toolCount; i++ {
		if rng.float01() < 0.18 {
			continue // realistic empty tool pocket
		}
		ang := float64(i) * 2.0 * math.Pi / float64(toolCount)
		tx := atcCenter[0] + atcR*0.86*math.Cos(ang)
		tz := atcCenter[2] + atcR*0.86*math.Sin(ang)
		tLen := 0.08 + rng.rangeF(0.0, 0.05)
		mmllmAddCylinder(p.chrome, mmllmV3{tx, atcCenter[1] - 0.02, tz}, mmllmV3{tx, atcCenter[1] - 0.02 - tLen, tz}, 0.016, 0.008, 8, true, true)
	}

	// Twin interior LED chamber worklamps under top header.
	for _, lx := range []float64{-w * 0.20, w * 0.20} {
		mmllmAddBox(p.darkSteel, lx, bayY1-0.055, headZ+0.12, 0.22, 0.03, 0.06)
		mmllmAddBox(p.workLamp, lx, bayY1-0.072, headZ+0.12, 0.19, 0.012, 0.045)
	}

	// Right-side chip auger / coolant tank extension.
	mmllmAddBox(p.darkSteel, w*0.54, padH+baseH*0.36, -d*0.18, w*0.12, baseH*0.65, d*0.42)
	mmllmAddCylinder(p.brass, mmllmV3{w * 0.56, padH + baseH*0.68, -d * 0.28}, mmllmV3{w * 0.56, padH + baseH*0.84, -d * 0.28}, 0.022, 0.022, 10, true, true)

	// Articulated CNC control pendant on right front corner.
	cncMount := mmllmV3{w * 0.48, bayY0 + bayH*0.58, frontZ - 0.02}
	cncHead := mmllmV3{w * 0.62, bayY0 + bayH*0.50, frontZ + 0.14}
	mmllmAddArticulatedPendant(p, cncMount, cncHead, 0.34, 0.42, 0.095, true)

	// Roof-mounted 3-tier industrial status light tower.
	towerX := w * 0.34
	towerZ := frontZ - 0.08
	mmllmAddCylinder(p.chrome, mmllmV3{towerX, h - 0.03, towerZ}, mmllmV3{towerX, h + 0.08, towerZ}, 0.012, 0.012, 10, true, true)
	mmllmAddCylinder(p.statusBeacon, mmllmV3{towerX, h + 0.08, towerZ}, mmllmV3{towerX, h + 0.22, towerZ}, 0.030, 0.030, 14, true, true)
	mmllmAddCylinder(p.darkSteel, mmllmV3{towerX, h + 0.22, towerZ}, mmllmV3{towerX, h + 0.24, towerZ}, 0.032, 0.026, 14, true, true)
}

// -----------------------------------------------------------------------------
// Style 3: Heavy Industrial Horizontal Boring Mill
// -----------------------------------------------------------------------------

func mmllmBuildBoring(p *mmllmParts, opts mmllmOptions, rng *mmllmRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Heavy anchor leveling pads.
	padH := 0.03
	for _, sx := range []float64{-0.44, 0.0, 0.44} {
		for _, sz := range []float64{-0.44, 0.44} {
			mmllmAddCylinder(p.rubber, mmllmV3{sx * w, 0, sz * d}, mmllmV3{sx * w, padH, sz * d}, 0.065, 0.06, 10, true, true)
		}
	}

	// Massive ribbed cast-iron floor bed & precision ground Z-axis ways.
	bedH := h * 0.16
	mmllmAddBox(p.bodyPaint, 0, padH+bedH*0.5, 0, w*0.92, bedH, d*0.94)
	mmllmAddBox(p.darkSteel, 0, padH+bedH*0.18, 0, w*0.96, bedH*0.32, d*0.98)
	bedTopY := padH + bedH

	// Precision ground bed ways running along Z.
	for _, wx := range []float64{-w * 0.26, w * 0.26} {
		mmllmAddBox(p.machinedSteel, wx, bedTopY+0.022, d*0.10, 0.085, 0.044, d*0.66)
	}
	// Central Z-axis leadscrew.
	mmllmAddCylinder(p.chrome, mmllmV3{0, bedTopY + 0.025, -d * 0.20}, mmllmV3{0, bedTopY + 0.025, d * 0.44}, 0.024, 0.024, 12, true, true)

	// Heavy box-way rear column.
	colW := w * 0.42
	colD := d * 0.30
	colZ := -d * 0.30
	colY1 := h * 0.94
	mmllmAddTaperedColumn(p.bodyPaint, 0, bedTopY, colY1, colZ, colW, colD, colW*0.90, colD*0.88)
	// Column crown cap & counterweight pulley box.
	mmllmAddBox(p.darkSteel, 0, colY1+h*0.03, colZ, colW*0.96, h*0.06, colD*0.94)
	// Vertical ground box ways on front of column.
	wayZ := colZ + colD*0.48
	for _, wx := range []float64{-colW * 0.32, colW * 0.32} {
		mmllmAddBox(p.machinedSteel, wx, (bedTopY+colY1)*0.5, wayZ, 0.068, (colY1-bedTopY)*0.88, 0.038)
	}

	// Travelling horizontal boring headstock riding on the column ways.
	hsY := h * 0.56
	hsH := h * 0.26
	hsW := colW * 0.96
	hsD := d * 0.28
	hsZ := wayZ + hsD*0.46
	mmllmAddBox(p.bodyPaint, 0, hsY, hsZ, hsW, hsH, hsD)
	// Gearbox access plate, brass sight glasses, & speed selector levers.
	mmllmAddBox(p.darkSteel, hsW*0.5+0.012, hsY, hsZ, 0.024, hsH*0.72, hsD*0.68)
	mmllmAddCylinder(p.brass, mmllmV3{hsW*0.5 + 0.024, hsY + hsH*0.18, hsZ + hsD*0.14}, mmllmV3{hsW*0.5 + 0.034, hsY + hsH*0.18, hsZ + hsD*0.14}, 0.024, 0.024, 10, true, true)
	mmllmAddBox(p.accentPaint, 0, hsY+hsH*0.36, hsZ+hsD*0.5+0.008, hsW*0.76, hsH*0.16, 0.016)

	// Heavy rear spindle drive motor behind column.
	motorR := math.Min(w, h) * 0.09
	mmllmAddCylinder(p.darkSteel, mmllmV3{0, hsY, colZ - colD*0.46}, mmllmV3{0, hsY, colZ - colD*0.46 - d*0.18}, motorR, motorR*0.95, 16, true, true)

	// Horizontal boring spindle faceplate, quill, boring chuck, and long boring bar.
	spindleZ0 := hsZ + hsD*0.5
	faceR := math.Min(hsW, hsH) * 0.28
	mmllmAddCylinder(p.darkSteel, mmllmV3{0, hsY, spindleZ0}, mmllmV3{0, hsY, spindleZ0 + 0.06}, faceR, faceR*0.95, 20, true, true)
	mmllmAddCylinder(p.machinedSteel, mmllmV3{0, hsY, spindleZ0 + 0.06}, mmllmV3{0, hsY, spindleZ0 + 0.14}, faceR*0.72, faceR*0.56, 18, true, true)
	mmllmAddCylinder(p.chrome, mmllmV3{0, hsY, spindleZ0 + 0.14}, mmllmV3{0, hsY, spindleZ0 + 0.24}, faceR*0.42, faceR*0.38, 16, true, true)
	// Horizontal boring bar extending toward workpiece.
	barLen := d * 0.24
	mmllmAddCylinder(p.chrome, mmllmV3{0, hsY, spindleZ0 + 0.24}, mmllmV3{0, hsY, spindleZ0 + 0.24 + barLen}, faceR*0.16, faceR*0.15, 12, true, true)
	// Boring head cutter insert tip.
	mmllmAddBox(p.brass, 0, hsY, spindleZ0+0.24+barLen*0.86, faceR*0.44, 0.026, 0.026)

	// Secondary vertical turret/headstock handwheel on right side.
	hwR := math.Min(w, h) * 0.075
	mmllmAddHandwheel(p, mmllmV3{hsW*0.5 + 0.05, hsY - hsH*0.14, hsZ + hsD*0.12}, mmllmV3{1, 0, 0}, hwR, rng.rangeF(0, 2*math.Pi))

	// Heavy saddle, cross-slide, and rotary indexing T-slotted table.
	tableZ := d * 0.20
	saddleH := h * 0.08
	mmllmAddBox(p.bodyPaint, 0, bedTopY+0.044+saddleH*0.5, tableZ, w*0.74, saddleH, d*0.38)
	rotBaseY := bedTopY + 0.044 + saddleH
	rotH := h * 0.045
	rotR := math.Min(w, d) * 0.26
	mmllmAddCylinder(p.darkSteel, mmllmV3{0, rotBaseY, tableZ}, mmllmV3{0, rotBaseY + rotH, tableZ}, rotR, rotR, 24, true, true)
	mmllmAddTorus(p.brass, mmllmV3{0, rotBaseY + rotH*0.5, tableZ}, mmllmV3{0, 1, 0}, rotR*1.01, 0.010, 24, 6)

	// Square T-slotted machined-steel indexing table atop rotary base.
	tableY0 := rotBaseY + rotH
	tableH := h * 0.05
	tableSpan := rotR * 1.85
	mmllmAddTSlotTable(p, 0, tableY0, tableZ, tableSpan, tableH, tableSpan*0.92, 4)

	// Table X and Z axis handwheels.
	mmllmAddHandwheel(p, mmllmV3{w*0.37 + 0.04, bedTopY + 0.044 + saddleH*0.5, tableZ}, mmllmV3{1, 0, 0}, hwR*1.05, rng.rangeF(0, 2*math.Pi))
	mmllmAddHandwheel(p, mmllmV3{0, bedTopY + 0.044 + saddleH*0.5, tableZ + d*0.19 + 0.04}, mmllmV3{0, 0, 1}, hwR*1.05, rng.rangeF(0, 2*math.Pi))

	// Heavy Kurt-style machinist vise & workpiece aligned with boring bar.
	viseScale := math.Min(w/1.4, d/1.6)
	if viseScale < 0.85 {
		viseScale = 0.85
	}
	if viseScale > 1.45 {
		viseScale = 1.45
	}
	mmllmAddKurtVise(p, 0, tableY0+tableH, tableZ, viseScale, rng)

	// Sliding front operator chip guard / safety splash door on lower rail (-open 0..1).
	railZ := d * 0.45
	guardW := w * 0.46
	guardH := h * 0.34
	guardY := bedTopY + guardH*0.5 + 0.04
	mmllmAddBox(p.darkSteel, 0, bedTopY+0.02, railZ, w*0.90, 0.036, 0.04)
	guardX := opts.Open * (w * 0.36)
	// Guard frame & polycarbonate window.
	mmllmAddBox(p.darkSteel, guardX, guardY+guardH*0.5-0.02, railZ, guardW, 0.04, 0.032)
	mmllmAddBox(p.darkSteel, guardX, guardY-guardH*0.5+0.02, railZ, guardW, 0.04, 0.032)
	mmllmAddBox(p.darkSteel, guardX-guardW*0.5+0.02, guardY, railZ, 0.04, guardH-0.08, 0.032)
	mmllmAddBox(p.darkSteel, guardX+guardW*0.5-0.02, guardY, railZ, 0.04, guardH-0.08, 0.032)
	mmllmAddBox(p.glass, guardX, guardY, railZ, guardW-0.08, guardH-0.08, 0.010)
	mmllmAddCylinder(p.chrome, mmllmV3{guardX - guardW*0.42, guardY - 0.09, railZ + 0.035}, mmllmV3{guardX - guardW*0.42, guardY + 0.09, railZ + 0.035}, 0.010, 0.010, 8, true, true)

	// Overhead articulated CNC/DRO pendant jib arm from column top.
	pendMount := mmllmV3{-colW * 0.48, colY1 - 0.06, colZ + 0.06}
	pendHead := mmllmV3{-w * 0.44, h * 0.62, tableZ + 0.06}
	mmllmAddArticulatedPendant(p, pendMount, pendHead, 0.32, 0.36, 0.09, true)

	// Gooseneck LED worklamp on headstock aiming at the boring bar & vise.
	mmllmAddGooseneckLamp(p, mmllmV3{hsW * 0.38, hsY + hsH*0.42, hsZ + hsD*0.32}, mmllmV3{hsW * 0.32, hsY + hsH*0.52, spindleZ0 + 0.16})

	// Column-top status beacon tower.
	mmllmAddCylinder(p.chrome, mmllmV3{colW * 0.30, colY1 + h*0.06, colZ}, mmllmV3{colW * 0.30, colY1 + h*0.06 + 0.06, colZ}, 0.014, 0.014, 10, true, true)
	mmllmAddCylinder(p.statusBeacon, mmllmV3{colW * 0.30, colY1 + h*0.06 + 0.06, colZ}, mmllmV3{colW * 0.30, colY1 + h*0.06 + 0.17, colZ}, 0.028, 0.028, 12, true, true)
}

// -----------------------------------------------------------------------------
// Material Presets & Scene Assembly
// -----------------------------------------------------------------------------

func mmllmBodyMaterial(preset string) (scenemodel.Material, scenemodel.Material) {
	switch preset {
	case "industrial":
		return scenemodel.Material{
			Name:      "mill_cnc_offwhite",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.84, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.12,
		}, scenemodel.Material{
			Name:      "mill_accent_cobalt",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.36, Z: 0.68, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.18,
		}
	case "machinist":
		return scenemodel.Material{
			Name:      "mill_heritage_green",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.38, Z: 0.30, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.20,
		}, scenemodel.Material{
			Name:      "mill_accent_signal_red",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.14, Z: 0.12, W: 1.0},
			Roughness: 0.40,
			Metallic:  0.15,
		}
	case "weathered":
		return scenemodel.Material{
			Name:      "mill_weathered_slate",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.33, Z: 0.35, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.28,
		}, scenemodel.Material{
			Name:      "mill_accent_amber",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.46, Z: 0.10, W: 1.0},
			Roughness: 0.58,
			Metallic:  0.18,
		}
	case "cleanroom":
		return scenemodel.Material{
			Name:      "mill_cleanroom_white",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.08,
		}, scenemodel.Material{
			Name:      "mill_accent_teal",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.56, Z: 0.60, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.15,
		}
	default: // "enamel"
		return scenemodel.Material{
			Name:      "mill_cast_enamel_grey",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.52, Z: 0.54, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.22,
		}, scenemodel.Material{
			Name:      "mill_accent_vise_blue",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.34, Z: 0.56, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.22,
		}
	}
}

func mmllmBuild(opts mmllmOptions) (*scenemodel.Built, mmllmReport, error) {
	if !mmllmValidStyle(opts.Style) {
		return nil, mmllmReport{}, fmt.Errorf("gen mesh millmachine: unsupported style %q", opts.Style)
	}
	if opts.Material == "" {
		opts.Material = mmllmDefaultMaterialForStyle(opts.Style)
	}
	if !mmllmValidMaterial(opts.Material) {
		return nil, mmllmReport{}, fmt.Errorf("gen mesh millmachine: unsupported material %q", opts.Material)
	}

	parts := mmllmNewParts()
	rng := mmllmNewRNG(opts.Seed)

	switch opts.Style {
	case "knee":
		mmllmBuildKnee(parts, opts, rng)
	case "cnc":
		mmllmBuildCNC(parts, opts, rng)
	case "boring":
		mmllmBuildBoring(parts, opts, rng)
	}

	// Ground the entire assembly so BoundsMin[1] == 0.
	minY := math.Inf(1)
	for _, m := range parts.allMeshes() {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, m := range parts.allMeshes() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	bodyMat, accentMat := mmllmBodyMaterial(opts.Material)

	screenMat := scenemodel.Material{
		Name:      "mill_dro_readout",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.14, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
	}
	workLampMat := scenemodel.Material{
		Name:      "mill_led_worklamp",
		BaseColor: math3d.Vec4{X: 0.85, Y: 0.88, Z: 0.90, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.0,
	}
	beaconMat := scenemodel.Material{
		Name:      "mill_status_beacon",
		BaseColor: math3d.Vec4{X: 0.22, Y: 0.56, Z: 0.28, W: 1.0},
		Roughness: 0.25,
		Metallic:  0.05,
	}
	if opts.Lit {
		screenMat.BaseColor = math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.72, W: 1.0}
		screenMat.Emissive = math3d.Vec3{X: 0.30, Y: 1.60, Z: 1.30}
		workLampMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.98, Z: 0.92, W: 1.0}
		workLampMat.Emissive = math3d.Vec3{X: 2.20, Y: 2.10, Z: 1.85}
		beaconMat.BaseColor = math3d.Vec4{X: 0.28, Y: 0.96, Z: 0.42, W: 1.0}
		beaconMat.Emissive = math3d.Vec3{X: 0.35, Y: 1.75, Z: 0.55}
	}

	type mmllmEntry struct {
		sub *mmllmMesh
		mat scenemodel.Material
	}
	entries := []mmllmEntry{
		{sub: parts.bodyPaint, mat: bodyMat},
		{
			sub: parts.darkSteel,
			mat: scenemodel.Material{
				Name:      "mill_dark_steel",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.82,
			},
		},
		{
			sub: parts.machinedSteel,
			mat: scenemodel.Material{
				Name:      "mill_machined_steel",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.94,
			},
		},
		{
			sub: parts.chrome,
			mat: scenemodel.Material{
				Name:      "mill_polished_chrome",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.92, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.98,
			},
		},
		{sub: parts.accentPaint, mat: accentMat},
		{
			sub: parts.rubber,
			mat: scenemodel.Material{
				Name:      "mill_way_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: parts.glass,
			mat: scenemodel.Material{
				Name:        "mill_safety_glass",
				BaseColor:   math3d.Vec4{X: 0.74, Y: 0.84, Z: 0.88, W: 0.36},
				Roughness:   0.08,
				Metallic:    0.05,
				DoubleSided: true,
			},
		},
		{
			sub: parts.brass,
			mat: scenemodel.Material{
				Name:      "mill_machined_brass",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.65, Z: 0.28, W: 1.0},
				Roughness: 0.30,
				Metallic:  0.90,
			},
		},
		{sub: parts.screenGlow, mat: screenMat},
		{sub: parts.workLamp, mat: workLampMat},
		{sub: parts.statusBeacon, mat: beaconMat},
	}

	sceneParts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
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
	node := scene3d.NewNode("millmachine")
	if err := root.AddChild(node); err != nil {
		return nil, mmllmReport{}, fmt.Errorf("gen mesh millmachine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"millmachine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "millmachine",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sp := range sceneParts {
		totalVerts += len(sp.Mesh.Positions)
		totalTris += len(sp.Mesh.Indices) / 3
		for _, v := range sp.Mesh.Positions {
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

	rep := mmllmReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(sceneParts),
		Materials:   matNames,
		BoundsMin:   mmllmCleanVec3(bMin),
		BoundsMax:   mmllmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmllmCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mmllmWriteGLB(outPath string, opts mmllmOptions) (mmllmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmllmReport{}, errors.New("gen mesh millmachine: output path is required")
	}

	built, rep, err := mmllmBuild(opts)
	if err != nil {
		return mmllmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmllmReport{}, fmt.Errorf("gen mesh millmachine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmllmReport{}, fmt.Errorf("gen mesh millmachine: mkdir: %w", err)
	}
	if err := mmllmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmllmReport{}, fmt.Errorf("gen mesh millmachine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmllmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmillmachine-*.tmp")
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
