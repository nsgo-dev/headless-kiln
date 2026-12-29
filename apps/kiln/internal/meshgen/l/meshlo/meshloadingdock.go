package meshlo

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshloadingdockCommand = &clikit.Command{
	Name:    "meshloadingdock",
	Summary: "Generate procedural warehouse truck loading dock bay, factory freight platform, and starport cargo apron GLBs",
	Define:  mlddkDefine,
}

const (
	mlddkDefaultStyle    = "warehouse"
	mlddkDefaultMaterial = "concrete"
	mlddkDefaultWidth    = 6.0
	mlddkDefaultDepth    = 5.0
	mlddkDefaultHeight   = 4.8
	mlddkDefaultOpen     = 0.35
	mlddkDefaultLit      = true
	mlddkDefaultSeed     = int64(1)

	mlddkMinWidth  = 3.5
	mlddkMaxWidth  = 14.0
	mlddkMinDepth  = 2.8
	mlddkMaxDepth  = 12.0
	mlddkMinHeight = 3.2
	mlddkMaxHeight = 9.0
)

type mlddkOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mlddkReport struct {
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

type mlddkResult struct {
	clikit.Result
	mlddkReport
}

func mlddkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mlddkDefaultStyle, "loading dock `style`: warehouse, factory, or starport")
	fs.StringVar(&material, "material", mlddkDefaultMaterial, "surface `material` preset: concrete, weathered, industrial, or titanium")
	fs.Float64Var(&width, "width", mlddkDefaultWidth, "overall bay width along X in `metres` (3.5..14.0)")
	fs.Float64Var(&depth, "depth", mlddkDefaultDepth, "overall dock and apron depth along Z in `metres` (2.8..12.0)")
	fs.Float64Var(&height, "height", mlddkDefaultHeight, "overall bay facade height along Y in `metres` (3.2..9.0)")
	fs.Float64Var(&open, "open", mlddkDefaultOpen, "bay roll-up or blast door opening `ratio` (0.0..1.0)")
	fs.BoolVar(&lit, "lit", mlddkDefaultLit, "illuminate red/green dock-lock traffic signal and overhead bay floodlight")
	fs.Int64Var(&seed, "seed", mlddkDefaultSeed, "deterministic PRNG `seed` for subtle structural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh loadingdock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh loadingdock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mlddkValidStyle(style) {
			return clikit.Usagef("-style must be warehouse, factory, or starport, got %q", style)
		}
		material = strings.ToLower(strings.TrimSpace(material))
		if !mlddkValidMaterial(material) {
			return clikit.Usagef("-material must be concrete, weathered, industrial, or titanium, got %q", material)
		}
		if !mlddkInRange(width, mlddkMinWidth, mlddkMaxWidth) {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mlddkMinWidth, mlddkMaxWidth, width)
		}
		if !mlddkInRange(depth, mlddkMinDepth, mlddkMaxDepth) {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mlddkMinDepth, mlddkMaxDepth, depth)
		}
		if !mlddkInRange(height, mlddkMinHeight, mlddkMaxHeight) {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mlddkMinHeight, mlddkMaxHeight, height)
		}
		if !mlddkInRange(open, 0.0, 1.0) {
			return clikit.Usagef("-open must be in [0, 1], got %v", open)
		}

		opts := mlddkOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mlddkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlddkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshloadingdock"},
			mlddkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlddkValidStyle(style string) bool {
	switch style {
	case "warehouse", "factory", "starport":
		return true
	default:
		return false
	}
}

func mlddkValidMaterial(mat string) bool {
	switch mat {
	case "concrete", "weathered", "industrial", "titanium":
		return true
	default:
		return false
	}
}

func mlddkInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func mlddkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mlddkRNG struct {
	state uint64
}

func mlddkNewRNG(seed int64) *mlddkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlddkRNG{state: s}
}

func (r *mlddkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlddkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mlddkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector Math & Submesh Primitives
// -----------------------------------------------------------------------------

type mlddkV3 [3]float64

func mlddkAdd(a, b mlddkV3) mlddkV3           { return mlddkV3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mlddkSub(a, b mlddkV3) mlddkV3           { return mlddkV3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mlddkScale(a mlddkV3, s float64) mlddkV3 { return mlddkV3{a[0] * s, a[1] * s, a[2] * s} }
func mlddkDot(a, b mlddkV3) float64           { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func mlddkCross(a, b mlddkV3) mlddkV3 {
	return mlddkV3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func mlddkLen(a mlddkV3) float64 { return math.Sqrt(mlddkDot(a, a)) }
func mlddkNorm(a mlddkV3) mlddkV3 {
	l := mlddkLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mlddkV3{0, 1, 0}
	}
	return mlddkScale(a, 1.0/l)
}

func mlddkBasisFromDir(dir mlddkV3) (mlddkV3, mlddkV3, mlddkV3) {
	t := mlddkNorm(dir)
	ref := mlddkV3{0, 1, 0}
	if math.Abs(mlddkDot(t, ref)) > 0.92 {
		ref = mlddkV3{1, 0, 0}
	}
	u := mlddkNorm(mlddkCross(ref, t))
	v := mlddkNorm(mlddkCross(t, u))
	return t, u, v
}

type mlddkMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlddkParts struct {
	concrete    *mlddkMesh
	apron       *mlddkMesh
	facade      *mlddkMesh
	steel       *mlddkMesh
	darkSteel   *mlddkMesh
	doorSlat    *mlddkMesh
	foamSeal    *mlddkMesh
	rubber      *mlddkMesh
	safetyYel   *mlddkMesh
	signalRed   *mlddkMesh
	signalGreen *mlddkMesh
	floodLight  *mlddkMesh
	accentLight *mlddkMesh
}

func mlddkNewParts() *mlddkParts {
	return &mlddkParts{
		concrete:    &mlddkMesh{},
		apron:       &mlddkMesh{},
		facade:      &mlddkMesh{},
		steel:       &mlddkMesh{},
		darkSteel:   &mlddkMesh{},
		doorSlat:    &mlddkMesh{},
		foamSeal:    &mlddkMesh{},
		rubber:      &mlddkMesh{},
		safetyYel:   &mlddkMesh{},
		signalRed:   &mlddkMesh{},
		signalGreen: &mlddkMesh{},
		floodLight:  &mlddkMesh{},
		accentLight: &mlddkMesh{},
	}
}

func (m *mlddkMesh) addVert(p, n mlddkV3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := mlddkNorm(n)
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlddkMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mlddkMesh) addQuad(p0, p1, p2, p3 mlddkV3) {
	e1 := mlddkSub(p1, p0)
	e2 := mlddkSub(p3, p0)
	cr := mlddkCross(e1, e2)
	if mlddkLen(cr) < 1e-12 {
		return
	}
	n := mlddkNorm(cr)
	uLen := mlddkLen(e1)
	vLen := mlddkLen(e2)
	i0 := m.addVert(p0, n, 0, 0)
	i1 := m.addVert(p1, n, uLen, 0)
	i2 := m.addVert(p2, n, uLen, vLen)
	i3 := m.addVert(p3, n, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mlddkMesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	p000 := mlddkV3{x0, y0, z0}
	p100 := mlddkV3{x1, y0, z0}
	p110 := mlddkV3{x1, y1, z0}
	p010 := mlddkV3{x0, y1, z0}
	p001 := mlddkV3{x0, y0, z1}
	p101 := mlddkV3{x1, y0, z1}
	p111 := mlddkV3{x1, y1, z1}
	p011 := mlddkV3{x0, y1, z1}

	// +Z front
	m.addQuad(p001, p101, p111, p011)
	// -Z back
	m.addQuad(p100, p000, p010, p110)
	// +X right
	m.addQuad(p101, p100, p110, p111)
	// -X left
	m.addQuad(p000, p001, p011, p010)
	// +Y top
	m.addQuad(p011, p111, p110, p010)
	// -Y bottom
	m.addQuad(p000, p100, p101, p001)
}

func (m *mlddkMesh) addOrientedBox(center, right, up, fwd mlddkV3, hx, hy, hz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	rx := mlddkNorm(right)
	uy := mlddkNorm(up)
	fz := mlddkNorm(fwd)
	// Ensure right-handed orthonormal frame.
	if mlddkDot(mlddkCross(rx, uy), fz) < 0 {
		fz = mlddkScale(fz, -1)
	}
	pt := func(sx, sy, sz float64) mlddkV3 {
		return mlddkAdd(center,
			mlddkAdd(mlddkScale(rx, sx*hx),
				mlddkAdd(mlddkScale(uy, sy*hy), mlddkScale(fz, sz*hz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.addQuad(p001, p101, p111, p011)
	m.addQuad(p100, p000, p010, p110)
	m.addQuad(p101, p100, p110, p111)
	m.addQuad(p000, p001, p011, p010)
	m.addQuad(p011, p111, p110, p010)
	m.addQuad(p000, p100, p101, p001)
}

func (m *mlddkMesh) addCylinder(p0, p1 mlddkV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mlddkSub(p1, p0)
	length := mlddkLen(axis)
	if length < 1e-6 || segs < 3 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	t, u, v := mlddkBasisFromDir(axis)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := mlddkAdd(mlddkScale(u, c0), mlddkScale(v, s0))
		rad1 := mlddkAdd(mlddkScale(u, c1), mlddkScale(v, s1))

		q0 := mlddkAdd(p0, mlddkScale(rad0, r0))
		q1 := mlddkAdd(p0, mlddkScale(rad1, r0))
		q2 := mlddkAdd(p1, mlddkScale(rad1, r1))
		q3 := mlddkAdd(p1, mlddkScale(rad0, r1))

		n0 := mlddkNorm(mlddkAdd(rad0, mlddkScale(t, slope)))
		n1 := mlddkNorm(mlddkAdd(rad1, mlddkScale(t, slope)))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVert(q0, n0, u0, 0)
		i1 := m.addVert(q1, n1, u1, 0)
		i2 := m.addVert(q2, n1, u1, length)
		i3 := m.addVert(q3, n0, u0, length)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	if cap0 && r0 > 1e-6 {
		nCap := mlddkScale(t, -1)
		cIdx := m.addVert(p0, nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			rad := mlddkAdd(mlddkScale(u, c), mlddkScale(v, s))
			ring[i] = m.addVert(mlddkAdd(p0, mlddkScale(rad, r0)), nCap, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, ring[next], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		nCap := t
		cIdx := m.addVert(p1, nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			rad := mlddkAdd(mlddkScale(u, c), mlddkScale(v, s))
			ring[i] = m.addVert(mlddkAdd(p1, mlddkScale(rad, r1)), nCap, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, ring[i], ring[next])
		}
	}
}

func (m *mlddkMesh) addDome(center mlddkV3, radius float64, segs, rings int) {
	if radius < 1e-6 || segs < 4 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		y0, rr0 := math.Sin(phi0), math.Cos(phi0)
		y1, rr1 := math.Sin(phi1), math.Cos(phi1)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n00 := mlddkV3{rr0 * c0, y0, rr0 * s0}
			n10 := mlddkV3{rr0 * c1, y0, rr0 * s1}
			n11 := mlddkV3{rr1 * c1, y1, rr1 * s1}
			n01 := mlddkV3{rr1 * c0, y1, rr1 * s0}

			p00 := mlddkAdd(center, mlddkScale(n00, radius))
			p10 := mlddkAdd(center, mlddkScale(n10, radius))
			p11 := mlddkAdd(center, mlddkScale(n11, radius))
			p01 := mlddkAdd(center, mlddkScale(n01, radius))

			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			v0 := float64(r) / float64(rings)
			v1 := float64(r+1) / float64(rings)

			i00 := m.addVert(p00, n00, u0, v0)
			i10 := m.addVert(p10, n10, u1, v0)
			i11 := m.addVert(p11, n11, u1, v1)
			i01 := m.addVert(p01, n01, u0, v1)

			// Outward-facing winding on +Y hemisphere.
			m.addTri(i00, i11, i10)
			if r < rings-1 {
				m.addTri(i00, i01, i11)
			}
		}
	}
}

func (m *mlddkMesh) addWedgeZ(x0, x1, y0, yBack, yFront, zBack, zFront float64) {
	if x1-x0 < 1e-6 || zFront-zBack < 1e-6 {
		return
	}
	b00 := mlddkV3{x0, y0, zBack}
	b10 := mlddkV3{x1, y0, zBack}
	b11 := mlddkV3{x1, y0, zFront}
	b01 := mlddkV3{x0, y0, zFront}
	t00 := mlddkV3{x0, yBack, zBack}
	t10 := mlddkV3{x1, yBack, zBack}
	t11 := mlddkV3{x1, yFront, zFront}
	t01 := mlddkV3{x0, yFront, zFront}

	// Bottom
	m.addQuad(b00, b10, b11, b01)
	// Sloped top
	m.addQuad(t01, t11, t10, t00)
	// Back
	if yBack-y0 > 1e-6 {
		m.addQuad(b10, b00, t00, t10)
	}
	// Front
	if yFront-y0 > 1e-6 {
		m.addQuad(b01, b11, t11, t01)
	}
	// Right (+X)
	m.addQuad(b11, b10, t10, t11)
	// Left (-X)
	m.addQuad(b00, b01, t01, t00)
}

// -----------------------------------------------------------------------------
// Layout & Geometry Builders
// -----------------------------------------------------------------------------

type mlddkLayout struct {
	W          float64
	D          float64
	H          float64
	halfW      float64
	halfD      float64
	apronH     float64
	dockH      float64
	zBack      float64
	zWallFront float64
	zDockEdge  float64
	zFront     float64
	doorW      float64
	doorH      float64
	doorX0     float64
	doorX1     float64
	doorCenter float64
	pitW       float64
	stairX0    float64
	stairX1    float64
}

func mlddkComputeLayout(opts mlddkOptions) mlddkLayout {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	apronH := 0.06

	dockH := mlddkClamp(1.22*(h/4.8), 1.05, 1.38)
	if opts.Style == "factory" {
		dockH = mlddkClamp(1.28*(h/4.8), 1.12, 1.44)
	} else if opts.Style == "starport" {
		dockH = mlddkClamp(1.32*(h/4.8), 1.15, 1.50)
	}

	zBack := -d * 0.5
	zFront := d * 0.5
	chamberDepth := mlddkClamp(d*0.20, 0.70, 1.45)
	wallThick := 0.34
	zWallFront := zBack + chamberDepth + wallThick

	platformDepth := mlddkClamp(d*0.22, 0.72, 1.85)
	if opts.Style == "factory" {
		platformDepth = mlddkClamp(d*0.32, 1.05, 2.50)
	} else if opts.Style == "starport" {
		platformDepth = mlddkClamp(d*0.28, 0.95, 2.25)
	}
	zDockEdge := zWallFront + platformDepth
	if zDockEdge > zFront-0.95 {
		zDockEdge = zFront - 0.95
	}

	// Reserve right side (+X) for steel access stairs.
	stairW := mlddkClamp(w*0.145, 0.74, 1.15)
	stairMargin := 0.16
	stairX1 := w*0.5 - stairMargin
	stairX0 := stairX1 - stairW

	// Shift bay door slightly left of center to leave clean room for side stairs.
	availLeft := -w*0.5 + 0.45
	availRight := stairX0 - 0.42
	availSpan := availRight - availLeft
	doorCenter := 0.5 * (availLeft + availRight)

	doorW := mlddkClamp(availSpan*0.66, 2.0, 3.6)
	if opts.Style == "starport" {
		doorW = mlddkClamp(availSpan*0.70, 2.2, 4.0)
	}
	if doorW > availSpan-0.30 {
		doorW = math.Max(1.6, availSpan-0.30)
	}

	maxDoorH := h - dockH - 0.62
	doorH := mlddkClamp(maxDoorH*0.86, 1.85, 3.45)

	pitW := mlddkClamp(doorW*0.76, 1.55, 2.45)

	return mlddkLayout{
		W:          w,
		D:          d,
		H:          h,
		halfW:      w * 0.5,
		halfD:      d * 0.5,
		apronH:     apronH,
		dockH:      dockH,
		zBack:      zBack,
		zWallFront: zWallFront,
		zDockEdge:  zDockEdge,
		zFront:     zFront,
		doorW:      doorW,
		doorH:      doorH,
		doorX0:     doorCenter - doorW*0.5,
		doorX1:     doorCenter + doorW*0.5,
		doorCenter: doorCenter,
		pitW:       pitW,
		stairX0:    stairX0,
		stairX1:    stairX1,
	}
}

func mlddkBuildApronAndPlatform(p *mlddkParts, L mlddkLayout, opts mlddkOptions, rng *mlddkRNG) {
	// Grounded concrete truck apron / deck slab resting cleanly on Y = 0.
	p.apron.addBox(-L.halfW, 0, L.zBack, L.halfW, L.apronH, L.zFront)

	// Recessed trench drain across the truck apron just ahead of the dock face.
	drainZ := L.zDockEdge + mlddkClamp((L.zFront-L.zDockEdge)*0.22, 0.25, 0.65)
	drainX0 := L.doorCenter - L.doorW*0.62
	drainX1 := L.doorCenter + L.doorW*0.62
	p.darkSteel.addBox(drainX0, L.apronH, drainZ-0.11, drainX1, L.apronH+0.014, drainZ+0.11)
	grateBars := int(math.Max(6, math.Round((drainX1-drainX0)/0.16)))
	for i := 0; i <= grateBars; i++ {
		gx := drainX0 + (drainX1-drainX0)*float64(i)/float64(grateBars)
		p.steel.addBox(gx-0.012, L.apronH+0.012, drainZ-0.10, gx+0.012, L.apronH+0.022, drainZ+0.10)
	}

	// Painted yellow truck alignment guide stripes on the apron.
	stripeSpan := L.zFront - (L.zDockEdge + 0.18)
	if stripeSpan > 0.45 {
		for _, side := range []float64{-1, 1} {
			sx := L.doorCenter + side*(L.doorW*0.52)
			if sx > -L.halfW+0.25 && sx < L.stairX0-0.15 {
				p.safetyYel.addBox(sx-0.06, L.apronH, L.zDockEdge+0.18, sx+0.06, L.apronH+0.012, L.zFront-0.10)
			}
		}
	}

	// Elevated reinforced concrete dock platform (split around the recessed dock-leveler pit).
	pitX0 := L.doorCenter - L.pitW*0.5
	pitX1 := L.doorCenter + L.pitW*0.5
	pitDepth := mlddkClamp((L.zDockEdge-L.zWallFront)*0.72, 0.55, 1.35)
	pitZ0 := L.zDockEdge - pitDepth
	pitFloorY := L.dockH - 0.36

	// Rear full-width dock slab behind the leveler pit.
	p.concrete.addBox(-L.halfW, L.apronH, L.zBack, L.halfW, L.dockH, pitZ0)
	// Left wing of dock platform beside leveler pit.
	p.concrete.addBox(-L.halfW, L.apronH, pitZ0, pitX0, L.dockH, L.zDockEdge)
	// Right wing of dock platform beside leveler pit.
	p.concrete.addBox(pitX1, L.apronH, pitZ0, L.halfW, L.dockH, L.zDockEdge)
	// Lower foundation concrete beneath the recessed leveler pit.
	p.concrete.addBox(pitX0, L.apronH, pitZ0, pitX1, pitFloorY, L.zDockEdge)

	// Structural concrete foundation pilasters along the front dock face.
	pilasterPositions := []float64{-L.halfW + 0.24, pitX0 - 0.22, pitX1 + 0.22, L.halfW - 0.24}
	for _, px := range pilasterPositions {
		if px > -L.halfW+0.08 && px < L.halfW-0.08 {
			p.concrete.addBox(px-0.11, L.apronH, L.zDockEdge, px+0.11, L.dockH-0.06, L.zDockEdge+0.07)
		}
	}

	// Steel edge-angle curb armor along the front lip of the elevated platform.
	p.steel.addBox(-L.halfW, L.dockH-0.08, L.zDockEdge-0.02, pitX0, L.dockH+0.015, L.zDockEdge+0.03)
	p.steel.addBox(pitX1, L.dockH-0.08, L.zDockEdge-0.02, L.halfW, L.dockH+0.015, L.zDockEdge+0.03)

	// Yellow/black safety curb edge stripe along front dock edge.
	p.safetyYel.addBox(-L.halfW+0.04, L.dockH+0.005, L.zDockEdge-0.14, pitX0-0.02, L.dockH+0.018, L.zDockEdge-0.02)
	p.safetyYel.addBox(pitX1+0.02, L.dockH+0.005, L.zDockEdge-0.14, L.stairX0-0.05, L.dockH+0.018, L.zDockEdge-0.02)

	// Style-specific apron & platform reinforcements.
	switch opts.Style {
	case "warehouse":
		// Recessed truck-well concrete wing curb walls & yellow steel wheel-guide rails.
		wingW := 0.26
		p.concrete.addWedgeZ(-L.halfW, -L.halfW+wingW, L.apronH, L.dockH*0.85, L.apronH+0.26, L.zDockEdge, L.zFront-0.12)
		// Heavy steel wheel guides flanking the truck backing lane.
		guideLen := mlddkClamp((L.zFront-L.zDockEdge)*0.62, 0.65, 1.85)
		guideZ0 := L.zDockEdge + 0.28
		guideZ1 := guideZ0 + guideLen
		for _, side := range []float64{-1, 1} {
			gx := L.doorCenter + side*(L.doorW*0.56)
			if gx > -L.halfW+0.38 && gx < L.stairX0-0.30 {
				p.safetyYel.addCylinder(
					mlddkV3{gx, L.apronH + 0.16, guideZ0},
					mlddkV3{gx, L.apronH + 0.16, guideZ1},
					0.065, 0.065, 10, true, true,
				)
				// Support stanchion feet bolted to apron.
				p.darkSteel.addBox(gx-0.08, L.apronH, guideZ0-0.06, gx+0.08, L.apronH+0.16, guideZ0+0.08)
				p.darkSteel.addBox(gx-0.08, L.apronH, guideZ1-0.08, gx+0.08, L.apronH+0.16, guideZ1+0.06)
			}
		}

	case "factory":
		// Industrial steel diamond-plate wear deck overlay on platform top + I-beam edge fascia.
		p.darkSteel.addBox(-L.halfW+0.04, L.dockH, L.zWallFront, pitX0-0.02, L.dockH+0.02, L.zDockEdge-0.14)
		p.darkSteel.addBox(pitX1+0.02, L.dockH, L.zWallFront, L.halfW-0.04, L.dockH+0.02, L.zDockEdge-0.14)
		// Exposed structural steel fascia beam beneath front platform edge.
		p.darkSteel.addBox(-L.halfW, L.dockH-0.22, L.zDockEdge, pitX0, L.dockH-0.16, L.zDockEdge+0.09)
		p.darkSteel.addBox(pitX1, L.dockH-0.22, L.zDockEdge, L.halfW, L.dockH-0.16, L.zDockEdge+0.09)
		// Subtle seed-driven drain valve / conduit box on platform wall.
		boxX := -L.halfW + 0.55 + rng.rangeF(0, 0.25)
		if boxX < pitX0-0.55 {
			p.darkSteel.addBox(boxX, L.apronH+0.25, L.zDockEdge, boxX+0.34, L.apronH+0.78, L.zDockEdge+0.16)
		}

	case "starport":
		// Heavy beveled armored docking apron rails & glowing deck-edge guidance strips.
		p.darkSteel.addWedgeZ(-L.halfW, -L.halfW+0.34, L.apronH, L.dockH*0.95, L.apronH+0.32, L.zDockEdge, L.zFront-0.08)
		// Recessed armored conduit plates on apron.
		for _, side := range []float64{-1, 1} {
			cx := L.doorCenter + side*(L.doorW*0.58)
			if cx > -L.halfW+0.42 && cx < L.stairX0-0.24 {
				p.darkSteel.addBox(cx-0.14, L.apronH, L.zDockEdge+0.15, cx+0.14, L.apronH+0.05, L.zFront-0.14)
				// Glowing alignment strip inset into the armored rail.
				p.accentLight.addBox(cx-0.04, L.apronH+0.045, L.zDockEdge+0.25, cx+0.04, L.apronH+0.062, L.zFront-0.24)
			}
		}
		// Heavy angled docking buttresses along front deck face.
		p.steel.addWedgeZ(pitX0-0.38, pitX0-0.10, L.apronH, L.dockH-0.05, L.apronH+0.18, L.zDockEdge, L.zDockEdge+0.28)
		p.steel.addWedgeZ(pitX1+0.10, pitX1+0.38, L.apronH, L.dockH-0.05, L.apronH+0.18, L.zDockEdge, L.zDockEdge+0.28)
	}
}

func mlddkBuildFacadeAndBayChamber(p *mlddkParts, L mlddkLayout, opts mlddkOptions, rng *mlddkRNG) {
	wallThick := 0.34
	zWallBack := L.zWallFront - wallThick
	doorTopY := L.dockH + L.doorH

	// Recessed interior dock chamber (back wall, side walls, ceiling) so opening the door reveals real interior depth.
	p.concrete.addBox(-L.halfW, L.dockH, L.zBack, L.halfW, L.H-0.12, L.zBack+0.16)
	p.concrete.addBox(-L.halfW, L.dockH, L.zBack, -L.halfW+0.18, L.H-0.12, zWallBack)
	p.concrete.addBox(L.halfW-0.18, L.dockH, L.zBack, L.halfW, L.H-0.12, zWallBack)
	p.concrete.addBox(-L.halfW, L.H-0.20, L.zBack, L.halfW, L.H-0.02, L.zWallFront)

	// Main facade wall around the bay door opening (left pier, right pier, header lintel).
	p.facade.addBox(-L.halfW, L.dockH, zWallBack, L.doorX0, L.H-0.14, L.zWallFront)
	p.facade.addBox(L.doorX1, L.dockH, zWallBack, L.halfW, L.H-0.14, L.zWallFront)
	p.facade.addBox(L.doorX0, doorTopY, zWallBack, L.doorX1, L.H-0.14, L.zWallFront)

	// Roof parapet flashing cap.
	p.steel.addBox(-L.halfW-0.04, L.H-0.14, L.zBack-0.04, L.halfW+0.04, L.H, L.zWallFront+0.08)

	// Steel structural lintel beam & vertical jamb channels framing the doorway.
	p.darkSteel.addBox(L.doorX0-0.12, doorTopY-0.04, L.zWallFront-0.04, L.doorX1+0.12, doorTopY+0.14, L.zWallFront+0.06)
	p.darkSteel.addBox(L.doorX0-0.08, L.dockH, L.zWallFront-0.06, L.doorX0+0.02, doorTopY, L.zWallFront+0.04)
	p.darkSteel.addBox(L.doorX1-0.02, L.dockH, L.zWallFront-0.06, L.doorX1+0.08, doorTopY, L.zWallFront+0.04)

	// Style-specific facade architectural detailing.
	switch opts.Style {
	case "warehouse":
		// Tilt-up precast concrete panel reveal pilasters & horizontal cornice trim.
		pilasters := []float64{-L.halfW + 0.16, L.doorX0 - 0.34, L.doorX1 + 0.34, L.halfW - 0.16}
		for _, px := range pilasters {
			if px > -L.halfW+0.05 && px < L.halfW-0.05 {
				p.concrete.addBox(px-0.09, L.dockH, L.zWallFront, px+0.09, L.H-0.14, L.zWallFront+0.06)
			}
		}
		// Horizontal architectural accent band below parapet.
		p.steel.addBox(-L.halfW, L.H-0.46, L.zWallFront, L.halfW, L.H-0.36, L.zWallFront+0.05)

	case "factory":
		// Vertical corrugated steel cladding ribs across facade piers and header.
		ribStep := 0.24
		for x := -L.halfW + 0.14; x < L.halfW-0.10; x += ribStep {
			if x > L.doorX0-0.08 && x < L.doorX1+0.08 {
				// Header corrugation above doorway.
				p.steel.addBox(x-0.03, doorTopY+0.16, L.zWallFront, x+0.03, L.H-0.16, L.zWallFront+0.045)
			} else {
				// Full-height side pier corrugation.
				p.steel.addBox(x-0.03, L.dockH+0.55, L.zWallFront, x+0.03, L.H-0.16, L.zWallFront+0.045)
			}
		}
		// Exposed vertical structural H-columns at outer edges.
		for _, sx := range []float64{-L.halfW + 0.10, L.halfW - 0.10} {
			p.darkSteel.addBox(sx-0.10, L.dockH, L.zWallFront-0.02, sx+0.10, L.H-0.14, L.zWallFront+0.14)
		}
		// Cantilevered corrugated steel rain canopy over the freight platform.
		canopyY0 := math.Min(L.H-0.28, doorTopY+0.42)
		canopyZ1 := math.Min(L.zDockEdge+0.35, L.zFront-0.35)
		canopyX0 := -L.halfW + 0.08
		canopyX1 := L.halfW - 0.08
		p.darkSteel.addBox(canopyX0, canopyY0-0.08, L.zWallFront, canopyX1, canopyY0, canopyZ1)
		// Sloped canopy roof deck.
		p.steel.addWedgeZ(canopyX0-0.04, canopyX1+0.04, canopyY0, canopyY0+0.16, canopyY0+0.05, L.zWallFront, canopyZ1+0.06)
		// Diagonal steel tension tie-rods anchoring the canopy back to the upper wall.
		tieAnchorY := math.Min(L.H-0.16, canopyY0+0.58)
		tieXs := []float64{canopyX0 + 0.40, L.doorX0 - 0.25, L.doorX1 + 0.25, canopyX1 - 0.40}
		for _, tx := range tieXs {
			if tx > canopyX0+0.10 && tx < canopyX1-0.10 {
				p.darkSteel.addCylinder(
					mlddkV3{tx, tieAnchorY, L.zWallFront + 0.02},
					mlddkV3{tx, canopyY0 + 0.04, canopyZ1 - 0.12},
					0.024, 0.024, 8, true, true,
				)
			}
		}
		// Projecting overhead steel I-beam hoist rail centered over the bay.
		hoistY := doorTopY + 0.24
		hoistZ1 := canopyZ1 + 0.18
		p.safetyYel.addBox(L.doorCenter-0.09, hoistY-0.03, L.zWallFront-0.25, L.doorCenter+0.09, hoistY+0.03, hoistZ1)
		p.safetyYel.addBox(L.doorCenter-0.025, hoistY+0.03, L.zWallFront-0.25, L.doorCenter+0.025, hoistY+0.16, hoistZ1)
		p.safetyYel.addBox(L.doorCenter-0.09, hoistY+0.16, L.zWallFront-0.25, L.doorCenter+0.09, hoistY+0.21, hoistZ1)

	case "starport":
		// Canted armored bulkhead buttresses flanking the cargo bay doorway.
		for _, side := range []float64{-1, 1} {
			bx := L.doorCenter + side*(L.doorW*0.5+0.42)
			if bx > -L.halfW+0.20 && bx < L.halfW-0.20 {
				p.darkSteel.addWedgeZ(bx-0.16, bx+0.16, L.dockH, L.H-0.16, L.dockH+0.45, L.zWallFront, L.zWallFront+0.34)
				// Glowing vertical status channel on each armored buttress.
				p.accentLight.addBox(bx-0.035, L.dockH+0.65, L.zWallFront+0.16, bx+0.035, L.H-0.55, L.zWallFront+0.21)
			}
		}
		// Heavy chamfered overhead gantry brow hood with dual sensor pods.
		browY := math.Min(L.H-0.22, doorTopY+0.36)
		browZ1 := L.zWallFront + 0.68
		p.darkSteel.addBox(L.doorX0-0.45, browY-0.14, L.zWallFront, L.doorX1+0.45, browY+0.12, browZ1)
		p.steel.addWedgeZ(L.doorX0-0.38, L.doorX1+0.38, browY+0.12, browY+0.32, browY+0.16, L.zWallFront, browZ1-0.05)
		// Twin overhead telemetry/docking sensor pods.
		for _, side := range []float64{-1, 1} {
			px := L.doorCenter + side*(L.doorW*0.44)
			p.steel.addBox(px-0.16, browY-0.24, browZ1-0.28, px+0.16, browY-0.10, browZ1+0.06)
			p.accentLight.addBox(px-0.10, browY-0.21, browZ1+0.05, px+0.10, browY-0.14, browZ1+0.08)
		}
	}

	// Bay number placard & exterior control box next to doorway.
	signX := L.doorX0 - 0.36
	if signX > -L.halfW+0.22 {
		signY := doorTopY - 0.35 + rng.rangeF(-0.04, 0.04)
		p.darkSteel.addBox(signX-0.16, signY-0.16, L.zWallFront, signX+0.16, signY+0.16, L.zWallFront+0.04)
		p.safetyYel.addBox(signX-0.12, signY-0.12, L.zWallFront+0.035, signX+0.12, signY+0.12, L.zWallFront+0.05)
	}
}

func mlddkBuildRollupDoor(p *mlddkParts, L mlddkLayout, opts mlddkOptions) {
	doorTopY := L.dockH + L.doorH
	doorZ := L.zWallFront - 0.16

	// Vertical C-channel door guide tracks on both jambs.
	p.darkSteel.addBox(L.doorX0-0.02, L.dockH, doorZ-0.07, L.doorX0+0.05, doorTopY+0.18, doorZ+0.07)
	p.darkSteel.addBox(L.doorX1-0.05, L.dockH, doorZ-0.07, L.doorX1+0.02, doorTopY+0.18, doorZ+0.07)

	// Overhead roll-up drum barrel & torsion housing box just behind header.
	drumY := doorTopY + 0.18
	drumR := 0.15 + 0.06*opts.Open
	p.darkSteel.addCylinder(
		mlddkV3{L.doorX0 - 0.04, drumY, doorZ - 0.04},
		mlddkV3{L.doorX1 + 0.04, drumY, doorZ - 0.04},
		drumR, drumR, 14, true, true,
	)

	// Door curtain bottom edge rises with -open (0 = closed at dockH, 1 = retracted 92%).
	bottomY := L.dockH + L.doorH*0.92*opts.Open
	visibleH := doorTopY - bottomY
	if visibleH < 0.05 {
		return
	}

	if opts.Style == "starport" {
		// Segmented heavy armored interlocking blast-shutter panels.
		panelH := 0.42
		numPanels := int(math.Max(1, math.Ceil(visibleH/panelH)))
		actualH := visibleH / float64(numPanels)
		for i := 0; i < numPanels; i++ {
			y0 := bottomY + float64(i)*actualH
			y1 := y0 + actualH - 0.025
			p.doorSlat.addBox(L.doorX0+0.03, y0, doorZ-0.045, L.doorX1-0.03, y1, doorZ+0.045)
			// Horizontal reinforcement rib across each blast panel.
			midY := 0.5 * (y0 + y1)
			p.darkSteel.addBox(L.doorX0+0.08, midY-0.03, doorZ+0.04, L.doorX1-0.08, midY+0.03, doorZ+0.075)
		}
		// Bottom armored hazard bumper bar.
		p.safetyYel.addBox(L.doorX0+0.04, bottomY, doorZ-0.05, L.doorX1-0.04, bottomY+0.08, doorZ+0.065)
		return
	}

	// Horizontal corrugated galvanized steel roll-up slats for warehouse & factory.
	slatH := 0.14
	numSlats := int(math.Max(1, math.Ceil(visibleH/slatH)))
	actualH := visibleH / float64(numSlats)
	for i := 0; i < numSlats; i++ {
		y0 := bottomY + float64(i)*actualH
		y1 := y0 + actualH - 0.008
		p.doorSlat.addBox(L.doorX0+0.03, y0, doorZ-0.025, L.doorX1-0.03, y1, doorZ+0.025)
		// Raised horizontal stiffening rib on each slat.
		midY := 0.5 * (y0 + y1)
		p.steel.addBox(L.doorX0+0.05, midY-0.018, doorZ+0.022, L.doorX1-0.05, midY+0.018, doorZ+0.042)
	}

	// Bottom rubber astragal weather-seal bar and dual lift handles.
	p.rubber.addBox(L.doorX0+0.03, bottomY-0.025, doorZ-0.035, L.doorX1-0.03, bottomY+0.025, doorZ+0.04)
	for _, side := range []float64{-1, 1} {
		hx := L.doorCenter + side*(L.doorW*0.26)
		p.darkSteel.addBox(hx-0.09, bottomY+0.06, doorZ+0.03, hx+0.09, bottomY+0.095, doorZ+0.08)
	}
}

func mlddkBuildFoamDockShelter(p *mlddkParts, L mlddkLayout, opts mlddkOptions) {
	doorTopY := L.dockH + L.doorH
	padW := mlddkClamp(L.doorW*0.105, 0.22, 0.34)
	padD := mlddkClamp(L.doorW*0.11, 0.24, 0.38)
	if opts.Style == "starport" {
		padW *= 1.15
		padD *= 1.20
	}

	// Left & right vertical compressible foam dock seal pads.
	leftX0, leftX1 := L.doorX0-padW*0.72, L.doorX0+padW*0.28
	rightX0, rightX1 := L.doorX1-padW*0.28, L.doorX1+padW*0.72
	padTopY := doorTopY + padW*0.95

	p.foamSeal.addBox(leftX0, L.dockH+0.04, L.zWallFront, leftX1, padTopY, L.zWallFront+padD)
	p.foamSeal.addBox(rightX0, L.dockH+0.04, L.zWallFront, rightX1, padTopY, L.zWallFront+padD)

	// Chamfered outer steel backing frame behind the foam pads.
	p.darkSteel.addBox(leftX0-0.04, L.dockH+0.02, L.zWallFront, leftX0, padTopY+0.04, L.zWallFront+0.09)
	p.darkSteel.addBox(rightX1, L.dockH+0.02, L.zWallFront, rightX1+0.04, padTopY+0.04, L.zWallFront+0.09)

	// Top header foam cushion pad + overlapping pleated wear flaps.
	p.foamSeal.addBox(leftX0, doorTopY-0.06, L.zWallFront, rightX1, padTopY, L.zWallFront+padD+0.05)

	// Pleated protective wear-shingle slats along outer faces of vertical pads.
	pleats := 7
	pleatSpan := (doorTopY - (L.dockH + 0.14)) / float64(pleats)
	for i := 0; i < pleats; i++ {
		py0 := L.dockH + 0.14 + float64(i)*pleatSpan
		py1 := py0 + pleatSpan*0.62
		p.rubber.addBox(leftX0+0.02, py0, L.zWallFront+padD-0.01, leftX1-0.02, py1, L.zWallFront+padD+0.025)
		p.rubber.addBox(rightX0+0.02, py0, L.zWallFront+padD-0.01, rightX1-0.02, py1, L.zWallFront+padD+0.025)
	}

	// High-visibility yellow vertical driver-alignment guide stripes on the front face of both pads.
	stripeW := padW * 0.28
	stripeY0 := L.dockH + 0.22
	stripeY1 := doorTopY - 0.16
	lMid := 0.5 * (leftX0 + leftX1)
	rMid := 0.5 * (rightX0 + rightX1)
	p.safetyYel.addBox(lMid-stripeW*0.5, stripeY0, L.zWallFront+padD+0.02, lMid+stripeW*0.5, stripeY1, L.zWallFront+padD+0.042)
	p.safetyYel.addBox(rMid-stripeW*0.5, stripeY0, L.zWallFront+padD+0.02, rMid+stripeW*0.5, stripeY1, L.zWallFront+padD+0.042)

	// Top header yellow center alignment chevron marker.
	p.safetyYel.addBox(L.doorCenter-0.28, doorTopY+0.02, L.zWallFront+padD+0.045, L.doorCenter+0.28, doorTopY+0.12, L.zWallFront+padD+0.07)

	// Rain diverter flashing lip over the top foam header.
	p.steel.addWedgeZ(leftX0-0.05, rightX1+0.05, padTopY, padTopY+0.12, padTopY+0.03, L.zWallFront, L.zWallFront+padD+0.10)
}

func mlddkBuildRubberBumpers(p *mlddkParts, L mlddkLayout) {
	pitX0 := L.doorCenter - L.pitW*0.5
	pitX1 := L.doorCenter + L.pitW*0.5

	bumperW := mlddkClamp(L.doorW*0.18, 0.34, 0.56)
	bumperH := mlddkClamp(L.dockH*0.28, 0.26, 0.36)
	bumperD := 0.16
	bumperY1 := L.dockH - 0.04
	bumperY0 := bumperY1 - bumperH

	centers := []float64{
		pitX0 - bumperW*0.5 - 0.12,
		pitX1 + bumperW*0.5 + 0.12,
	}
	for _, cx := range centers {
		if cx-bumperW*0.5 < -L.halfW+0.06 || cx+bumperW*0.5 > L.halfW-0.06 {
			continue
		}
		x0 := cx - bumperW*0.5
		x1 := cx + bumperW*0.5

		// Heavy galvanized steel vertical mounting angle brackets flanking the rubber block.
		p.steel.addBox(x0-0.055, bumperY0-0.03, L.zDockEdge, x0+0.015, bumperY1+0.03, L.zDockEdge+0.075)
		p.steel.addBox(x1-0.015, bumperY0-0.03, L.zDockEdge, x1+0.055, bumperY1+0.03, L.zDockEdge+0.075)

		// Laminated black rubber bumper stack (7 compressed rubber plies separated by thin compression seams).
		plies := 7
		plyW := (x1 - x0) / float64(plies)
		for i := 0; i < plies; i++ {
			px0 := x0 + float64(i)*plyW + 0.004
			px1 := x0 + float64(i+1)*plyW - 0.004
			p.rubber.addBox(px0, bumperY0, L.zDockEdge+0.01, px1, bumperY1, L.zDockEdge+bumperD)
		}

		// Two horizontal steel tie-rods & anchor bolts clamping the laminated rubber plies.
		for _, by := range []float64{bumperY0 + bumperH*0.28, bumperY0 + bumperH*0.72} {
			p.darkSteel.addCylinder(
				mlddkV3{x0 - 0.07, by, L.zDockEdge + 0.055},
				mlddkV3{x1 + 0.07, by, L.zDockEdge + 0.055},
				0.014, 0.014, 8, true, true,
			)
		}
	}

	// Trailer-restraint locking hook box mounted on the concrete face below the left bumper.
	hookX := pitX0 - 0.14
	if hookX > -L.halfW+0.25 {
		p.darkSteel.addBox(hookX-0.11, L.apronH+0.12, L.zDockEdge, hookX+0.11, L.apronH+0.54, L.zDockEdge+0.13)
		p.safetyYel.addBox(hookX-0.04, L.apronH+0.34, L.zDockEdge+0.12, hookX+0.04, L.apronH+0.52, L.zDockEdge+0.24)
	}
}

func mlddkBuildDockLeveler(p *mlddkParts, L mlddkLayout, opts mlddkOptions) {
	pitX0 := L.doorCenter - L.pitW*0.5
	pitX1 := L.doorCenter + L.pitW*0.5
	pitDepth := mlddkClamp((L.zDockEdge-L.zWallFront)*0.72, 0.55, 1.35)
	pitZ0 := L.zDockEdge - pitDepth
	pitFloorY := L.dockH - 0.36

	// Recessed steel pit curb frame.
	p.darkSteel.addBox(pitX0, pitFloorY, pitZ0, pitX0+0.04, L.dockH+0.01, L.zDockEdge)
	p.darkSteel.addBox(pitX1-0.04, pitFloorY, pitZ0, pitX1, L.dockH+0.01, L.zDockEdge)
	p.darkSteel.addBox(pitX0, pitFloorY, pitZ0, pitX1, L.dockH+0.01, pitZ0+0.04)

	// Ramp elevation tilt: rises smoothly as the bay opens to engage a truck bed.
	tiltRad := (2.0 + 7.5*opts.Open) * math.Pi / 180.0
	rampLen := pitDepth - 0.06
	deckW := L.pitW - 0.10
	hingeZ := pitZ0 + 0.04
	hingeY := L.dockH - 0.02

	fwd := mlddkV3{0, math.Sin(tiltRad), math.Cos(tiltRad)}
	up := mlddkV3{0, math.Cos(tiltRad), -math.Sin(tiltRad)}
	right := mlddkV3{1, 0, 0}

	deckCenter := mlddkAdd(mlddkV3{L.doorCenter, hingeY, hingeZ}, mlddkScale(fwd, rampLen*0.5))
	p.steel.addOrientedBox(deckCenter, right, up, fwd, deckW*0.5, 0.032, rampLen*0.5)

	// Anti-slip diamond-plate traction ribs across the steel leveler deck.
	ribCount := 6
	for i := 1; i < ribCount; i++ {
		frac := float64(i) / float64(ribCount)
		rc := mlddkAdd(
			mlddkAdd(mlddkV3{L.doorCenter, hingeY, hingeZ}, mlddkScale(fwd, rampLen*frac)),
			mlddkScale(up, 0.036),
		)
		p.darkSteel.addOrientedBox(rc, right, up, fwd, deckW*0.46, 0.008, 0.016)
	}

	// Yellow safety toe-guard side skirts along both sides of the leveler pit.
	frontTip := mlddkAdd(mlddkV3{L.doorCenter, hingeY, hingeZ}, mlddkScale(fwd, rampLen))
	for _, side := range []float64{-1, 1} {
		sx := L.doorCenter + side*(deckW*0.5-0.015)
		p.safetyYel.addWedgeZ(sx-0.014, sx+0.014, pitFloorY+0.02, L.dockH-0.02, frontTip[1]-0.02, hingeZ, frontTip[2])
	}

	// Hinged front steel lip plate (folds down when closed, extends forward onto trailer bed when open).
	lipLen := 0.34
	lipAngle := -72.0*(1.0-opts.Open) - 4.0*opts.Open
	lipRad := lipAngle * math.Pi / 180.0
	lipFwd := mlddkV3{0, math.Sin(lipRad), math.Cos(lipRad)}
	lipUp := mlddkV3{0, math.Cos(lipRad), -math.Sin(lipRad)}
	lipCenter := mlddkAdd(frontTip, mlddkScale(lipFwd, lipLen*0.5))
	p.darkSteel.addOrientedBox(lipCenter, right, lipUp, lipFwd, deckW*0.48, 0.022, lipLen*0.5)

	// Piano hinge barrel connecting leveler deck to hinged front lip plate.
	p.steel.addCylinder(
		mlddkV3{L.doorCenter - deckW*0.48, frontTip[1] - 0.02, frontTip[2]},
		mlddkV3{L.doorCenter + deckW*0.48, frontTip[1] - 0.02, frontTip[2]},
		0.028, 0.028, 10, true, true,
	)

	// Hydraulic lift cylinder(s) underneath the leveler deck.
	cylOffsets := []float64{0.0}
	if opts.Style == "starport" {
		cylOffsets = []float64{-deckW * 0.26, deckW * 0.26}
	}
	for _, ox := range cylOffsets {
		baseP := mlddkV3{L.doorCenter + ox, pitFloorY + 0.03, pitZ0 + pitDepth*0.32}
		topP := mlddkAdd(
			mlddkAdd(mlddkV3{L.doorCenter + ox, hingeY, hingeZ}, mlddkScale(fwd, rampLen*0.66)),
			mlddkScale(up, -0.04),
		)
		midP := mlddkAdd(baseP, mlddkScale(mlddkSub(topP, baseP), 0.56))
		p.darkSteel.addCylinder(baseP, midP, 0.048, 0.048, 10, true, true)
		p.steel.addCylinder(midP, topP, 0.028, 0.028, 10, true, true)
	}
}

func mlddkBuildSideStairsAndRailings(p *mlddkParts, L mlddkLayout, opts mlddkOptions) {
	// Side steel access steps ascending from ground apron (Y = apronH) to dock platform (Y = dockH).
	stairW := L.stairX1 - L.stairX0
	runLen := mlddkClamp(L.zFront-L.zDockEdge-0.45, 0.95, 1.85)
	zTop := L.zDockEdge
	zBot := zTop + runLen
	rise := L.dockH - L.apronH
	steps := int(mlddkClamp(math.Round(rise/0.19), 5, 8))
	stepRise := rise / float64(steps)
	stepRun := runLen / float64(steps)

	// Steel treads with front yellow nosing strips.
	for i := 0; i < steps; i++ {
		ty := L.apronH + float64(i+1)*stepRise
		tz0 := zTop + float64(steps-1-i)*stepRun
		tz1 := tz0 + stepRun + 0.02
		p.darkSteel.addBox(L.stairX0+0.04, ty-0.035, tz0, L.stairX1-0.04, ty, tz1)
		p.safetyYel.addBox(L.stairX0+0.04, ty-0.012, tz1-0.032, L.stairX1-0.04, ty+0.005, tz1+0.004)
	}

	// Inclined steel stringer carriages on left & right sides of the stair flight, seated flush on apronH.
	for _, sx := range []float64{L.stairX0 + 0.025, L.stairX1 - 0.025} {
		p.darkSteel.addWedgeZ(sx-0.024, sx+0.024, L.apronH, L.dockH, L.apronH+stepRise, zTop, zBot)
	}

	// Tubular yellow steel safety handrails & stanchions along both sides of the stair flight.
	railH := 0.96
	railR := 0.024
	for _, sx := range []float64{L.stairX0 + 0.03, L.stairX1 - 0.03} {
		pTop := mlddkV3{sx, L.dockH + railH, zTop}
		pBot := mlddkV3{sx, L.apronH + railH, zBot}
		pMidTop := mlddkV3{sx, L.dockH + railH*0.52, zTop}
		pMidBot := mlddkV3{sx, L.apronH + railH*0.52, zBot}

		// Top rail & mid rail.
		p.safetyYel.addCylinder(pTop, pBot, railR, railR, 8, true, true)
		p.safetyYel.addCylinder(pMidTop, pMidBot, railR*0.78, railR*0.78, 8, true, true)

		// Vertical stanchion posts at top, middle, and bottom.
		for _, frac := range []float64{0.0, 0.5, 1.0} {
			pyBase := L.dockH - rise*frac
			pz := zTop + runLen*frac
			p.safetyYel.addCylinder(
				mlddkV3{sx, pyBase, pz},
				mlddkV3{sx, pyBase + railH, pz},
				railR, railR, 8, true, true,
			)
		}
	}

	// Top landing guardrail returning along the outer right edge of the dock platform.
	rx := L.halfW - 0.08
	p.safetyYel.addCylinder(mlddkV3{rx, L.dockH + railH, L.zWallFront + 0.08}, mlddkV3{rx, L.dockH + railH, zTop}, railR, railR, 8, true, true)
	p.safetyYel.addCylinder(mlddkV3{rx, L.dockH + railH*0.52, L.zWallFront + 0.08}, mlddkV3{rx, L.dockH + railH*0.52, zTop}, railR*0.78, railR*0.78, 8, true, true)
	p.safetyYel.addCylinder(mlddkV3{rx, L.dockH, L.zWallFront + 0.08}, mlddkV3{rx, L.dockH + railH, L.zWallFront + 0.08}, railR, railR, 8, true, true)
	// Steel kickplate along outer landing edge.
	p.safetyYel.addBox(rx-0.015, L.dockH, L.zWallFront+0.08, rx+0.015, L.dockH+0.12, zTop)

	// Factory & starport add an additional safety railing on the far-left platform edge.
	if opts.Style == "factory" || opts.Style == "starport" {
		lx := -L.halfW + 0.08
		p.safetyYel.addCylinder(mlddkV3{lx, L.dockH + railH, L.zWallFront + 0.08}, mlddkV3{lx, L.dockH + railH, L.zDockEdge - 0.06}, railR, railR, 8, true, true)
		p.safetyYel.addCylinder(mlddkV3{lx, L.dockH + railH*0.52, L.zWallFront + 0.08}, mlddkV3{lx, L.dockH + railH*0.52, L.zDockEdge - 0.06}, railR*0.78, railR*0.78, 8, true, true)
		for _, pz := range []float64{L.zWallFront + 0.08, L.zDockEdge - 0.06} {
			p.safetyYel.addCylinder(mlddkV3{lx, L.dockH, pz}, mlddkV3{lx, L.dockH + railH, pz}, railR, railR, 8, true, true)
		}
		p.safetyYel.addBox(lx-0.015, L.dockH, L.zWallFront+0.08, lx+0.015, L.dockH+0.12, L.zDockEdge-0.06)
	}
	_ = stairW
}

func mlddkBuildSafetyBollards(p *mlddkParts, L mlddkLayout, opts mlddkOptions) {
	bollardR := 0.095
	bollardH := 1.05
	if opts.Style == "starport" {
		bollardR = 0.115
		bollardH = 1.15
	}

	// Place protective yellow safety bollards at front apron corners and flanking the stair entrance.
	positions := [][2]float64{
		{-L.halfW + 0.28, L.zFront - 0.28},
		{L.stairX0 - 0.22, L.zFront - 0.28},
		{L.halfW - 0.26, L.zFront - 0.28},
	}
	// Also add a pair of interior jamb-guard bollards on the dock deck if room permits.
	if L.doorX0-(-L.halfW) > 0.85 {
		positions = append(positions, [2]float64{L.doorX0 - 0.45, L.zDockEdge - 0.22})
	}

	for idx, pos := range positions {
		bx, bz := pos[0], pos[1]
		baseY := L.apronH
		if idx >= 3 {
			baseY = L.dockH
			bollardH = 0.92
		}

		// Heavy square steel base anchor plate with corner bolt nubs.
		p.darkSteel.addBox(bx-0.16, baseY, bz-0.16, bx+0.16, baseY+0.028, bz+0.16)

		// Main concrete-filled yellow steel bollard shaft.
		p.safetyYel.addCylinder(
			mlddkV3{bx, baseY + 0.025, bz},
			mlddkV3{bx, baseY + bollardH, bz},
			bollardR, bollardR, 14, false, false,
		)

		// Black reflective/rubber collar stripe band near top.
		p.rubber.addCylinder(
			mlddkV3{bx, baseY + bollardH*0.72, bz},
			mlddkV3{bx, baseY + bollardH*0.84, bz},
			bollardR+0.006, bollardR+0.006, 14, true, true,
		)

		// Domed steel cap on top.
		p.safetyYel.addDome(mlddkV3{bx, baseY + bollardH, bz}, bollardR, 14, 5)

		if opts.Style == "starport" && idx < 3 {
			// Glowing mooring beacon ring on starport cargo bollards.
			p.accentLight.addCylinder(
				mlddkV3{bx, baseY + bollardH*0.88, bz},
				mlddkV3{bx, baseY + bollardH*0.95, bz},
				bollardR+0.010, bollardR+0.010, 14, true, true,
			)
		}
	}
}

func mlddkBuildSignalAndFloodlight(p *mlddkParts, L mlddkLayout, opts mlddkOptions) {
	doorTopY := L.dockH + L.doorH

	// Exterior red/green dock-lock traffic signal mounted on the left jamb wall.
	sigX := L.doorX0 - 0.44
	if sigX < -L.halfW+0.26 {
		sigX = -L.halfW + 0.26
	}
	sigY := L.dockH + math.Min(L.doorH*0.62, 1.95)
	sigZ := L.zWallFront + 0.04

	// Signal housing box & mounting bracket.
	p.darkSteel.addBox(sigX-0.12, sigY-0.24, sigZ, sigX+0.12, sigY+0.24, sigZ+0.15)
	p.safetyYel.addBox(sigX-0.135, sigY-0.255, sigZ+0.01, sigX+0.135, sigY+0.255, sigZ+0.045)

	// Red (top) and Green (bottom) circular signal lenses with sun-hood visors.
	redY := sigY + 0.11
	grnY := sigY - 0.11
	lensR := 0.068

	// Red lens + visor.
	p.signalRed.addCylinder(
		mlddkV3{sigX, redY, sigZ + 0.14},
		mlddkV3{sigX, redY, sigZ + 0.175},
		lensR, lensR*0.92, 14, false, true,
	)
	p.darkSteel.addBox(sigX-0.09, redY+0.055, sigZ+0.14, sigX+0.09, redY+0.085, sigZ+0.25)

	// Green lens + visor.
	p.signalGreen.addCylinder(
		mlddkV3{sigX, grnY, sigZ + 0.14},
		mlddkV3{sigX, grnY, sigZ + 0.175},
		lensR, lensR*0.92, 14, false, true,
	)
	p.darkSteel.addBox(sigX-0.09, grnY+0.055, sigZ+0.14, sigX+0.09, grnY+0.085, sigZ+0.25)

	// Electrical conduit pipe feeding down from signal housing.
	p.steel.addCylinder(
		mlddkV3{sigX, L.dockH + 0.05, sigZ + 0.03},
		mlddkV3{sigX, sigY - 0.24, sigZ + 0.03},
		0.018, 0.018, 8, true, true,
	)

	// Overhead bay floodlight mounted above the doorway / shelter header, angled down toward apron.
	lightY := math.Min(L.H-0.24, doorTopY+0.52)
	lightXs := []float64{L.doorCenter}
	if opts.Style == "starport" {
		lightXs = []float64{L.doorCenter - L.doorW*0.32, L.doorCenter + L.doorW*0.32}
	}

	tiltRad := 32.0 * math.Pi / 180.0
	lFwd := mlddkV3{0, -math.Sin(tiltRad), math.Cos(tiltRad)}
	lUp := mlddkV3{0, math.Cos(tiltRad), math.Sin(tiltRad)}
	lRight := mlddkV3{1, 0, 0}

	for _, lx := range lightXs {
		// Articulated gooseneck steel mounting arm projecting forward from facade.
		armZ1 := L.zWallFront + 0.56
		p.darkSteel.addBox(lx-0.07, lightY-0.07, L.zWallFront, lx+0.07, lightY+0.07, L.zWallFront+0.05)
		p.steel.addCylinder(
			mlddkV3{lx, lightY, L.zWallFront + 0.04},
			mlddkV3{lx, lightY + 0.04, armZ1},
			0.024, 0.024, 8, true, true,
		)

		// Die-cast finned floodlight housing & bright emissive LED lens face.
		headCenter := mlddkV3{lx, lightY + 0.02, armZ1 + 0.05}
		p.darkSteel.addOrientedBox(headCenter, lRight, lUp, lFwd, 0.22, 0.10, 0.08)
		lensCenter := mlddkAdd(headCenter, mlddkScale(lFwd, 0.082))
		p.floodLight.addOrientedBox(lensCenter, lRight, lUp, lFwd, 0.18, 0.075, 0.012)
	}
}

// -----------------------------------------------------------------------------
// Material Presets & Scene Assembly
// -----------------------------------------------------------------------------

type mlddkPalette struct {
	concrete  scenemodel.Material
	apron     scenemodel.Material
	facade    scenemodel.Material
	steel     scenemodel.Material
	darkSteel scenemodel.Material
	doorSlat  scenemodel.Material
	foamSeal  scenemodel.Material
	rubber    scenemodel.Material
	safetyYel scenemodel.Material
}

func mlddkBuildPalette(opts mlddkOptions) mlddkPalette {
	var pal mlddkPalette
	switch opts.Material {
	case "weathered":
		pal = mlddkPalette{
			concrete: scenemodel.Material{
				Name:      "dock_weathered_concrete",
				BaseColor: math3d.Vec4{X: 0.50, Y: 0.48, Z: 0.44, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.02,
			},
			apron: scenemodel.Material{
				Name:      "dock_weathered_apron",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.29, Z: 0.28, W: 1.0},
				Roughness: 0.94,
				Metallic:  0.02,
			},
			facade: scenemodel.Material{
				Name:      "dock_weathered_facade",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.53, Z: 0.48, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.05,
			},
			steel: scenemodel.Material{
				Name:      "dock_oxidized_steel",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.44, Z: 0.41, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.72,
			},
			darkSteel: scenemodel.Material{
				Name:      "dock_rusted_iron",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.21, Z: 0.19, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.65,
			},
			doorSlat: scenemodel.Material{
				Name:      "dock_weathered_door",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.60, Z: 0.56, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.48,
			},
			foamSeal: scenemodel.Material{
				Name:      "dock_scuffed_foam_shelter",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.15, Z: 0.16, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			rubber: scenemodel.Material{
				Name:      "dock_laminated_rubber",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
			safetyYel: scenemodel.Material{
				Name:      "dock_aged_safety_yellow",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.10, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.08,
			},
		}

	case "industrial":
		pal = mlddkPalette{
			concrete: scenemodel.Material{
				Name:      "dock_industrial_concrete",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.48, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.04,
			},
			apron: scenemodel.Material{
				Name:      "dock_asphalt_apron",
				BaseColor: math3d.Vec4{X: 0.21, Y: 0.22, Z: 0.24, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.02,
			},
			facade: scenemodel.Material{
				Name:      "dock_industrial_cladding",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.40, Z: 0.46, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.55,
			},
			steel: scenemodel.Material{
				Name:      "dock_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.84,
			},
			darkSteel: scenemodel.Material{
				Name:      "dock_gunmetal_steel",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.82,
			},
			doorSlat: scenemodel.Material{
				Name:      "dock_corrugated_door",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.70, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.65,
			},
			foamSeal: scenemodel.Material{
				Name:      "dock_vinyl_foam_shelter",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.03,
			},
			rubber: scenemodel.Material{
				Name:      "dock_laminated_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			safetyYel: scenemodel.Material{
				Name:      "dock_osha_safety_yellow",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.06, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.12,
			},
		}

	case "titanium":
		pal = mlddkPalette{
			concrete: scenemodel.Material{
				Name:      "dock_armored_deck",
				BaseColor: math3d.Vec4{X: 0.36, Y: 0.39, Z: 0.44, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.72,
			},
			apron: scenemodel.Material{
				Name:      "dock_starport_apron",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.28, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.62,
			},
			facade: scenemodel.Material{
				Name:      "dock_titanium_bulkhead",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.68, Z: 0.73, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.86,
			},
			steel: scenemodel.Material{
				Name:      "dock_brushed_titanium",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.90,
			},
			darkSteel: scenemodel.Material{
				Name:      "dock_carbon_alloy",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.86,
			},
			doorSlat: scenemodel.Material{
				Name:      "dock_blast_shutter_alloy",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.56, Z: 0.62, W: 1.0},
				Roughness: 0.35,
				Metallic:  0.84,
			},
			foamSeal: scenemodel.Material{
				Name:      "dock_pressure_gasket",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.18, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.14,
			},
			rubber: scenemodel.Material{
				Name:      "dock_impact_elastomer",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.12, W: 1.0},
				Roughness: 0.80,
				Metallic:  0.06,
			},
			safetyYel: scenemodel.Material{
				Name:      "dock_hazard_amber",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.68, Z: 0.08, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.22,
			},
		}

	default: // "concrete"
		pal = mlddkPalette{
			concrete: scenemodel.Material{
				Name:      "dock_reinforced_concrete",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.58, Z: 0.56, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			apron: scenemodel.Material{
				Name:      "dock_concrete_apron",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.36, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
			facade: scenemodel.Material{
				Name:      "dock_precast_facade",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.69, Z: 0.67, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.04,
			},
			steel: scenemodel.Material{
				Name:      "dock_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.64, Z: 0.67, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.84,
			},
			darkSteel: scenemodel.Material{
				Name:      "dock_structural_steel",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.80,
			},
			doorSlat: scenemodel.Material{
				Name:      "dock_rollup_door_steel",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.80, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.55,
			},
			foamSeal: scenemodel.Material{
				Name:      "dock_foam_shelter",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.02,
			},
			rubber: scenemodel.Material{
				Name:      "dock_laminated_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			safetyYel: scenemodel.Material{
				Name:      "dock_safety_yellow",
				BaseColor: math3d.Vec4{X: 0.93, Y: 0.73, Z: 0.07, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.10,
			},
		}
	}

	// Subtle style tinting when using default concrete preset so each style reads distinctly.
	if opts.Material == "concrete" {
		if opts.Style == "factory" {
			pal.facade.BaseColor = math3d.Vec4{X: 0.46, Y: 0.50, Z: 0.54, W: 1.0}
			pal.facade.Metallic = 0.45
			pal.facade.Roughness = 0.54
		} else if opts.Style == "starport" {
			pal.facade.BaseColor = math3d.Vec4{X: 0.54, Y: 0.58, Z: 0.64, W: 1.0}
			pal.facade.Metallic = 0.74
			pal.facade.Roughness = 0.36
		}
	}

	return pal
}

func mlddkBuild(opts mlddkOptions) (*scenemodel.Built, mlddkReport, error) {
	rng := mlddkNewRNG(opts.Seed)
	L := mlddkComputeLayout(opts)
	parts := mlddkNewParts()

	mlddkBuildApronAndPlatform(parts, L, opts, rng)
	mlddkBuildFacadeAndBayChamber(parts, L, opts, rng)
	mlddkBuildRollupDoor(parts, L, opts)
	mlddkBuildFoamDockShelter(parts, L, opts)
	mlddkBuildRubberBumpers(parts, L)
	mlddkBuildDockLeveler(parts, L, opts)
	mlddkBuildSideStairsAndRailings(parts, L, opts)
	mlddkBuildSafetyBollards(parts, L, opts)
	mlddkBuildSignalAndFloodlight(parts, L, opts)

	pal := mlddkBuildPalette(opts)

	// Emissive materials for dock-lock traffic signal, overhead floodlight, and starport beacons.
	bayOpenClear := opts.Open >= 0.5
	signalRedMat := scenemodel.Material{
		Name:      "dock_signal_red",
		BaseColor: math3d.Vec4{X: 0.65, Y: 0.09, Z: 0.08, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.04,
	}
	signalGreenMat := scenemodel.Material{
		Name:      "dock_signal_green",
		BaseColor: math3d.Vec4{X: 0.09, Y: 0.62, Z: 0.18, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.04,
	}
	floodLightMat := scenemodel.Material{
		Name:      "dock_floodlight_lens",
		BaseColor: math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.95, W: 1.0},
		Roughness: 0.16,
		Metallic:  0.05,
	}
	accentLightMat := scenemodel.Material{
		Name:      "dock_starport_beacon",
		BaseColor: math3d.Vec4{X: 0.18, Y: 0.78, Z: 0.95, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
	}

	if opts.Lit {
		if bayOpenClear {
			signalGreenMat.Emissive = math3d.Vec3{X: 0.20, Y: 3.40, Z: 0.55}
		} else {
			signalRedMat.Emissive = math3d.Vec3{X: 3.60, Y: 0.25, Z: 0.18}
		}
		floodLightMat.Emissive = math3d.Vec3{X: 3.40, Y: 3.25, Z: 2.95}
		accentLightMat.Emissive = math3d.Vec3{X: 0.35, Y: 2.40, Z: 3.20}
	}

	type mlddkEntry struct {
		sub *mlddkMesh
		mat scenemodel.Material
	}
	entries := []mlddkEntry{
		{sub: parts.concrete, mat: pal.concrete},
		{sub: parts.apron, mat: pal.apron},
		{sub: parts.facade, mat: pal.facade},
		{sub: parts.steel, mat: pal.steel},
		{sub: parts.darkSteel, mat: pal.darkSteel},
		{sub: parts.doorSlat, mat: pal.doorSlat},
		{sub: parts.foamSeal, mat: pal.foamSeal},
		{sub: parts.rubber, mat: pal.rubber},
		{sub: parts.safetyYel, mat: pal.safetyYel},
		{sub: parts.signalRed, mat: signalRedMat},
		{sub: parts.signalGreen, mat: signalGreenMat},
		{sub: parts.floodLight, mat: floodLightMat},
		{sub: parts.accentLight, mat: accentLightMat},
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
	node := scene3d.NewNode("loadingdock")
	if err := root.AddChild(node); err != nil {
		return nil, mlddkReport{}, fmt.Errorf("gen mesh loadingdock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"loadingdock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "loadingdock",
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

	rep := mlddkReport{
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
		BoundsMin:   mlddkCleanVec3(bMin),
		BoundsMax:   mlddkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlddkCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mlddkWriteGLB(outPath string, opts mlddkOptions) (mlddkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlddkReport{}, errors.New("gen mesh loadingdock: output path is required")
	}

	built, rep, err := mlddkBuild(opts)
	if err != nil {
		return mlddkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlddkReport{}, fmt.Errorf("gen mesh loadingdock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlddkReport{}, fmt.Errorf("gen mesh loadingdock: mkdir: %w", err)
	}
	if err := mlddkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlddkReport{}, fmt.Errorf("gen mesh loadingdock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mlddkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshloadingdock-*.tmp")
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
