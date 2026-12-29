package meshv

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshvanityCommand = &clikit.Command{
	Name:    "meshvanity",
	Summary: "Generate procedural Victorian boudoir, Hollywood backstage, and Art-Deco dressing vanity table GLBs",
	Define:  mvntyDefine,
}

const (
	mvntyDefaultStyle = "victorian"
	mvntyDefaultSeed  = int64(1)
	mvntyMinWidth     = 0.60
	mvntyMaxWidth     = 3.50
	mvntyMinDepth     = 0.35
	mvntyMaxDepth     = 1.50
	mvntyMinHeight    = 1.00
	mvntyMaxHeight    = 2.80
	mvntyCylSegs      = 16
)

type mvntyOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Stool  bool
	Lit    bool
	Seed   int64
}

type mvntyResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stool     bool       `json:"stool"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mvntyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stool   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mvntyDefaultStyle, "vanity `style`: victorian, backstage, or artdeco")
	fs.Float64Var(&width, "width", 0, "vanity desk `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "vanity desk `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "total vanity `height` including mirror in meters (0 uses style default)")
	fs.BoolVar(&stool, "stool", true, "include matching cushioned vanity stool tucked in front")
	fs.BoolVar(&lit, "lit", true, "enable glowing perimeter makeup bulbs or table lamps")
	fs.Int64Var(&seed, "seed", mvntyDefaultSeed, "deterministic PRNG `seed` for tabletop prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh vanity takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh vanity needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mvntyValidStyle(styleNorm) {
			return clikit.Usagef("-style must be victorian, backstage, or artdeco, got %q", style)
		}

		if err := mvntyValidateDim("-width", width, mvntyMinWidth, mvntyMaxWidth); err != nil {
			return err
		}
		if err := mvntyValidateDim("-depth", depth, mvntyMinDepth, mvntyMaxDepth); err != nil {
			return err
		}
		if err := mvntyValidateDim("-height", height, mvntyMinHeight, mvntyMaxHeight); err != nil {
			return err
		}

		opts := mvntyOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Stool:  stool,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mvntyWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshvanity"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, stool=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Stool, doc.Lit,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mvntyValidStyle(s string) bool {
	switch s {
	case "victorian", "backstage", "artdeco":
		return true
	default:
		return false
	}
}

func mvntyValidateDim(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < lo || v > hi {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, lo, hi, v)
	}
	return nil
}

func mvntyResolveOptions(opts mvntyOptions) mvntyOptions {
	if opts.Style == "" {
		opts.Style = mvntyDefaultStyle
	}
	var defW, defD, defH float64
	switch opts.Style {
	case "backstage":
		defW, defD, defH = 1.36, 0.56, 1.68
	case "artdeco":
		defW, defD, defH = 1.32, 0.52, 1.66
	default: // victorian
		defW, defD, defH = 1.24, 0.54, 1.62
	}
	if opts.Width <= 0 {
		opts.Width = defW
	}
	if opts.Depth <= 0 {
		opts.Depth = defD
	}
	if opts.Height <= 0 {
		opts.Height = defH
	}
	return opts
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type mvntyRNG struct {
	state uint64
}

func mvntyNewRNG(seed int64) *mvntyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mvntyRNG{state: s}
}

func (r *mvntyRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mvntyRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mvntyRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func mvntyCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mvntyCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mvntyCleanFloat(v[0]), mvntyCleanFloat(v[1]), mvntyCleanFloat(v[2])}
}

func mvntyClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mvntyRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func mvntyNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// -----------------------------------------------------------------------------
// Procedural Submesh Builder
// -----------------------------------------------------------------------------

type mvntySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mvntySubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *mvntySubmesh) addVert(x, y, z float64, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	sm.normals = append(sm.normals, n)
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mvntySubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mvntySubmesh) addQuad(a, b, c, d [3]float64, n math3d.Vec3, uLen, vLen float64) {
	i0 := sm.addVert(a[0], a[1], a[2], n, 0, 0)
	i1 := sm.addVert(b[0], b[1], b[2], n, uLen, 0)
	i2 := sm.addVert(c[0], c[1], c[2], n, uLen, vLen)
	i3 := sm.addVert(d[0], d[1], d[2], n, 0, vLen)
	sm.addTri(i0, i1, i2)
	sm.addTri(i0, i2, i3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (sm *mvntySubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// addRotBox appends an oriented box centered at (cx, cy, cz) with size (sx, sy, sz) and Euler angles (rx, ry, rz).
func (sm *mvntySubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	xform := func(lx, ly, lz float64) [3]float64 {
		px, py, pz := mvntyRotateEuler(lx, ly, lz, rx, ry, rz)
		return [3]float64{cx + px, cy + py, cz + pz}
	}
	xnorm := func(nx, ny, nz float64) math3d.Vec3 {
		px, py, pz := mvntyRotateEuler(nx, ny, nz, rx, ry, rz)
		return mvntyNormalize3(px, py, pz)
	}

	// +Z front
	sm.addQuad(
		xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz),
		xnorm(0, 0, 1), sx, sy,
	)
	// -Z back
	sm.addQuad(
		xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz),
		xnorm(0, 0, -1), sx, sy,
	)
	// +X right
	sm.addQuad(
		xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz),
		xnorm(1, 0, 0), sz, sy,
	)
	// -X left
	sm.addQuad(
		xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz),
		xnorm(-1, 0, 0), sz, sy,
	)
	// +Y top
	sm.addQuad(
		xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz),
		xnorm(0, 1, 0), sx, sz,
	)
	// -Y bottom
	sm.addQuad(
		xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz),
		xnorm(0, -1, 0), sx, sz,
	)
}

// addCylinder appends a vertical cylinder/frustum with base at y=y0 and top at y=y0+h.
func (sm *mvntySubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := mvntyNormalize3(c0*nr, ny, s0*nr)
		n1 := mvntyNormalize3(c1*nr, ny, s1*nr)

		vB0 := sm.addVert(cx+rBot*c0, y0, cz+rBot*s0, n0, u0, 0)
		vB1 := sm.addVert(cx+rBot*c1, y0, cz+rBot*s1, n1, u1, 0)
		vT0 := sm.addVert(cx+rTop*c0, y1, cz+rTop*s0, n0, u0, h)
		vT1 := sm.addVert(cx+rTop*c1, y1, cz+rTop*s1, n1, u1, h)
		sm.addTri(vB0, vT0, vT1)
		sm.addTri(vB0, vT1, vB1)
	}

	if capTop && rTop > 1e-6 {
		nTop := math3d.Vec3{X: 0, Y: 1, Z: 0}
		center := sm.addVert(cx, y1, cz, nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(cx+rTop*c, y1, cz+rTop*s, nTop, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		nBot := math3d.Vec3{X: 0, Y: -1, Z: 0}
		center := sm.addVert(cx, y0, cz, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(cx+rBot*c, y0, cz+rBot*s, nBot, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addRotCylinder appends an oriented cylinder centered at (cx, cy, cz) with local axis along Y.
func (sm *mvntySubmesh) addRotCylinder(cx, cy, cz, rBot, rTop, h, rx, ry, rz float64, segs int) {
	if h <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	hy := h * 0.5
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		px, py, pz := mvntyRotateEuler(lx, ly, lz, rx, ry, rz)
		return cx + px, cy + py, cz + pz
	}
	xnorm := func(nx, nyv, nz float64) math3d.Vec3 {
		px, py, pz := mvntyRotateEuler(nx, nyv, nz, rx, ry, rz)
		return mvntyNormalize3(px, py, pz)
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := xnorm(c0*nr, ny, s0*nr)
		n1 := xnorm(c1*nr, ny, s1*nr)

		bx0, by0, bz0 := xform(rBot*c0, -hy, rBot*s0)
		bx1, by1, bz1 := xform(rBot*c1, -hy, rBot*s1)
		tx0, ty0, tz0 := xform(rTop*c0, hy, rTop*s0)
		tx1, ty1, tz1 := xform(rTop*c1, hy, rTop*s1)

		vB0 := sm.addVert(bx0, by0, bz0, n0, u0, 0)
		vB1 := sm.addVert(bx1, by1, bz1, n1, u1, 0)
		vT0 := sm.addVert(tx0, ty0, tz0, n0, u0, h)
		vT1 := sm.addVert(tx1, ty1, tz1, n1, u1, h)
		sm.addTri(vB0, vT0, vT1)
		sm.addTri(vB0, vT1, vB1)
	}

	if rTop > 1e-6 {
		nTop := xnorm(0, 1, 0)
		tx, ty, tz := xform(0, hy, 0)
		center := sm.addVert(tx, ty, tz, nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			px, py, pz := xform(rTop*c, hy, rTop*s)
			ring[i] = sm.addVert(px, py, pz, nTop, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if rBot > 1e-6 {
		nBot := xnorm(0, -1, 0)
		bx, by, bz := xform(0, -hy, 0)
		center := sm.addVert(bx, by, bz, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			px, py, pz := xform(rBot*c, -hy, rBot*s)
			ring[i] = sm.addVert(px, py, pz, nBot, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addEllipsoid appends a UV sphere/ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (sm *mvntySubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v // 0 at +Y pole, pi at -Y pole
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := sp*ct, cp, sp*st
			n := mvntyNormalize3(lx/rx, ly/ry, lz/rz)
			row[s] = sm.addVert(cx+lx*rx, cy+ly*ry, cz+lz*rz, n, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				sm.addTri(a, d, b)
			}
			if r < rings-1 {
				sm.addTri(d, c, b)
			}
		}
	}
}

// addSphere appends a UV sphere centered at (cx, cy, cz) with radius rad.
func (sm *mvntySubmesh) addSphere(cx, cy, cz, rad float64, rings, segs int) {
	sm.addEllipsoid(cx, cy, cz, rad, rad, rad, rings, segs)
}

// addTorusXY appends a torus or torus arc in the XY plane centered at (cx, cy, cz),
// sweeping angle from a0 to a1 (0 = +X, pi/2 = +Y), with optional Y-axis yaw ry.
func (sm *mvntySubmesh) addTorusXY(cx, cy, cz, majorR, minorR, a0, a1, ry float64, arcSegs, tubeSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || arcSegs < 2 || tubeSegs < 4 {
		return
	}
	rings := make([][]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		u := float64(i) / float64(arcSegs)
		ang := a0 + (a1-a0)*u
		ca, sa := math.Cos(ang), math.Sin(ang)
		row := make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			t := 2 * math.Pi * v
			ct, st := math.Cos(t), math.Sin(t)
			r := majorR + minorR*ct
			lx := r * ca
			ly := r * sa
			lz := minorR * st
			nx, ny, nz := ct*ca, ct*sa, st
			px, py, pz := mvntyRotateEuler(lx, ly, lz, 0, ry, 0)
			rnx, rny, rnz := mvntyRotateEuler(nx, ny, nz, 0, ry, 0)
			row[j] = sm.addVert(cx+px, cy+py, cz+pz, mvntyNormalize3(rnx, rny, rnz), u, v)
		}
		rings[i] = row
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			v00 := rings[i][j]
			v10 := rings[i+1][j]
			v11 := rings[i+1][j+1]
			v01 := rings[i][j+1]
			sm.addTri(v00, v10, v11)
			sm.addTri(v00, v11, v01)
		}
	}
}

// addTorusXZ appends a horizontal torus ring in the XZ plane centered at (cx, cy, cz).
func (sm *mvntySubmesh) addTorusXZ(cx, cy, cz, majorR, minorR float64, arcSegs, tubeSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || arcSegs < 3 || tubeSegs < 4 {
		return
	}
	rings := make([][]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		u := float64(i) / float64(arcSegs)
		ang := 2 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		row := make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			t := 2 * math.Pi * v
			ct, st := math.Cos(t), math.Sin(t)
			r := majorR + minorR*ct
			px := cx + r*ca
			py := cy + minorR*st
			pz := cz + r*sa
			n := mvntyNormalize3(ct*ca, st, ct*sa)
			row[j] = sm.addVert(px, py, pz, n, u, v)
		}
		rings[i] = row
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			v00 := rings[i][j]
			v10 := rings[i+1][j]
			v11 := rings[i+1][j+1]
			v01 := rings[i][j+1]
			sm.addTri(v00, v11, v10)
			sm.addTri(v00, v01, v11)
		}
	}
}

// addDiscZ appends a thin circular disc facing +Z (or -Z when flipZ is true) centered at (cx, cy, cz).
func (sm *mvntySubmesh) addDiscZ(cx, cy, cz, rad, ry float64, segs int, flipZ bool) {
	if rad <= 1e-6 || segs < 6 {
		return
	}
	nz := 1.0
	if flipZ {
		nz = -1.0
	}
	rnx, rny, rnz := mvntyRotateEuler(0, 0, nz, 0, ry, 0)
	n := mvntyNormalize3(rnx, rny, rnz)
	center := sm.addVert(cx, cy, cz, n, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		px, py, pz := mvntyRotateEuler(rad*ca, rad*sa, 0, 0, ry, 0)
		ring[i] = sm.addVert(cx+px, cy+py, cz+pz, n, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if flipZ {
			sm.addTri(center, ring[next], ring[i])
		} else {
			sm.addTri(center, ring[i], ring[next])
		}
	}
}

// addArchPanelZ appends a flat arch-topped panel (rectangle + semicircular crown) facing +Z at local z=0,
// rotated around Y by ry around (cx, yBot, cz).
func (sm *mvntySubmesh) addArchPanelZ(cx, yBot, cz, w, rectH, archR, ry float64, segs int) {
	if w <= 1e-6 || segs < 4 {
		return
	}
	rnx, rny, rnz := mvntyRotateEuler(0, 0, 1, 0, ry, 0)
	n := mvntyNormalize3(rnx, rny, rnz)
	hw := w * 0.5

	xform := func(lx, ly float64) (float64, float64, float64) {
		px, py, pz := mvntyRotateEuler(lx, ly, 0, 0, ry, 0)
		return cx + px, yBot + py, cz + pz
	}

	// Lower rectangular portion.
	if rectH > 1e-6 {
		x0, y0, z0 := xform(-hw, 0)
		x1, y1, z1 := xform(hw, 0)
		x2, y2, z2 := xform(hw, rectH)
		x3, y3, z3 := xform(-hw, rectH)
		sm.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y1, z1}, [3]float64{x2, y2, z2}, [3]float64{x3, y3, z3}, n, w, rectH)
	}

	// Upper elliptical/semicircular arch fan.
	if archR > 1e-6 {
		tx, ty, tz := xform(0, rectH)
		center := sm.addVert(tx, ty, tz, n, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			px, py, pz := xform(hw*ca, rectH+archR*sa)
			pts[i] = sm.addVert(px, py, pz, n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, pts[i], pts[i+1])
		}
	}
}

// addTubePath sweeps a tapered circular tube along a 3D polyline with capped ends.
func (sm *mvntySubmesh) addTubePath(pts [][3]float64, radii []float64, segs int) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts || segs < 4 {
		return
	}
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		var tx, ty, tz float64
		switch {
		case i == 0:
			tx = pts[1][0] - pts[0][0]
			ty = pts[1][1] - pts[0][1]
			tz = pts[1][2] - pts[0][2]
		case i == nPts-1:
			tx = pts[i][0] - pts[i-1][0]
			ty = pts[i][1] - pts[i-1][1]
			tz = pts[i][2] - pts[i-1][2]
		default:
			tx = pts[i+1][0] - pts[i-1][0]
			ty = pts[i+1][1] - pts[i-1][1]
			tz = pts[i+1][2] - pts[i-1][2]
		}
		tl := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if tl < 1e-9 {
			tx, ty, tz = 0, 1, 0
		} else {
			tx, ty, tz = tx/tl, ty/tl, tz/tl
		}

		// Pick a stable reference axis not parallel to tangent.
		refX, refY, refZ := 1.0, 0.0, 0.0
		if math.Abs(tx) > 0.9 {
			refX, refY, refZ = 0.0, 0.0, 1.0
		}
		// uAxis = normalize(cross(tangent, ref))
		ux := ty*refZ - tz*refY
		uy := tz*refX - tx*refZ
		uz := tx*refY - ty*refX
		ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
		if ul < 1e-9 {
			ux, uy, uz = 0, 0, 1
		} else {
			ux, uy, uz = ux/ul, uy/ul, uz/ul
		}
		// vAxis = cross(tangent, uAxis)
		vx := ty*uz - tz*uy
		vy := tz*ux - tx*uz
		vz := tx*uy - ty*ux

		rad := radii[i]
		vCoord := float64(i) / float64(nPts-1)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			a := 2 * math.Pi * uCoord
			ca, sa := math.Cos(a), math.Sin(a)
			nx := ux*ca + vx*sa
			ny := uy*ca + vy*sa
			nz := uz*ca + vz*sa
			px := pts[i][0] + nx*rad
			py := pts[i][1] + ny*rad
			pz := pts[i][2] + nz*rad
			row[s] = sm.addVert(px, py, pz, mvntyNormalize3(nx, ny, nz), uCoord, vCoord)
		}
		rings[i] = row
	}
	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			v00 := rings[i][s]
			v01 := rings[i][s+1]
			v10 := rings[i+1][s]
			v11 := rings[i+1][s+1]
			sm.addTri(v00, v11, v10)
			sm.addTri(v00, v01, v11)
		}
	}
}

// -----------------------------------------------------------------------------
// Material Palette & Submesh Buckets
// -----------------------------------------------------------------------------

type mvntyParts struct {
	body       *mvntySubmesh
	trim       *mvntySubmesh
	metal      *mvntySubmesh
	mirror     *mvntySubmesh
	fabric     *mvntySubmesh
	glass      *mvntySubmesh
	bulb       *mvntySubmesh
	propAccent *mvntySubmesh
	darkAccent *mvntySubmesh
}

func mvntyNewParts() *mvntyParts {
	return &mvntyParts{
		body:       &mvntySubmesh{},
		trim:       &mvntySubmesh{},
		metal:      &mvntySubmesh{},
		mirror:     &mvntySubmesh{},
		fabric:     &mvntySubmesh{},
		glass:      &mvntySubmesh{},
		bulb:       &mvntySubmesh{},
		propAccent: &mvntySubmesh{},
		darkAccent: &mvntySubmesh{},
	}
}

func (mp *mvntyParts) allSubmeshes() []*mvntySubmesh {
	return []*mvntySubmesh{
		mp.body, mp.trim, mp.metal, mp.mirror, mp.fabric,
		mp.glass, mp.bulb, mp.propAccent, mp.darkAccent,
	}
}

func mvntyMaterialsForStyle(style string, lit bool) map[string]scenemodel.Material {
	var bodyMat, trimMat, metalMat, fabricMat, glassMat, bulbMat, propMat scenemodel.Material

	switch style {
	case "backstage":
		bodyMat = scenemodel.Material{
			Name:      "body",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.14, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.04,
		}
		trimMat = scenemodel.Material{
			Name:      "trim",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.31, Z: 0.19, W: 1.0},
			Roughness: 0.50,
			Metallic:  0.0,
		}
		metalMat = scenemodel.Material{
			Name:      "metal",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.84, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.92,
		}
		fabricMat = scenemodel.Material{
			Name:      "fabric",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.09, Z: 0.14, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.0,
		}
		glassMat = scenemodel.Material{
			Name:               "glass",
			BaseColor:          math3d.Vec4{X: 0.86, Y: 0.72, Z: 0.76, W: 0.44},
			Roughness:          0.07,
			Metallic:           0.04,
			Clearcoat:          0.92,
			ClearcoatRoughness: 0.05,
			AlphaMode:          render3d.AlphaBlend,
		}
		bulbMat = scenemodel.Material{
			Name:      "bulb",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.82, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.0,
		}
		if lit {
			bulbMat.Emissive = math3d.Vec3{X: 1.65, Y: 1.32, Z: 0.82}
		}
		propMat = scenemodel.Material{
			Name:      "prop_accent",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.88, Z: 0.80, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.0,
		}

	case "artdeco":
		bodyMat = scenemodel.Material{
			Name:               "body",
			BaseColor:          math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1.0},
			Roughness:          0.14,
			Metallic:           0.06,
			Clearcoat:          0.94,
			ClearcoatRoughness: 0.05,
		}
		trimMat = scenemodel.Material{
			Name:               "trim",
			BaseColor:          math3d.Vec4{X: 0.16, Y: 0.11, Z: 0.09, W: 1.0},
			Roughness:          0.26,
			Metallic:           0.04,
			Clearcoat:          0.70,
			ClearcoatRoughness: 0.10,
		}
		metalMat = scenemodel.Material{
			Name:      "metal",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.69, Z: 0.28, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.94,
		}
		fabricMat = scenemodel.Material{
			Name:      "fabric",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.34, Z: 0.31, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.0,
		}
		glassMat = scenemodel.Material{
			Name:               "glass",
			BaseColor:          math3d.Vec4{X: 0.78, Y: 0.88, Z: 0.86, W: 0.42},
			Roughness:          0.06,
			Metallic:           0.05,
			Clearcoat:          0.95,
			ClearcoatRoughness: 0.04,
			AlphaMode:          render3d.AlphaBlend,
		}
		bulbMat = scenemodel.Material{
			Name:      "bulb",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.94, Z: 0.86, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.0,
		}
		if lit {
			bulbMat.Emissive = math3d.Vec3{X: 1.48, Y: 1.30, Z: 0.92}
		}
		propMat = scenemodel.Material{
			Name:      "prop_accent",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.89, Z: 0.82, W: 1.0},
			Roughness: 0.45,
			Metallic:  0.04,
		}

	default: // victorian
		bodyMat = scenemodel.Material{
			Name:               "body",
			BaseColor:          math3d.Vec4{X: 0.24, Y: 0.11, Z: 0.08, W: 1.0},
			Roughness:          0.38,
			Metallic:           0.0,
			Clearcoat:          0.38,
			ClearcoatRoughness: 0.22,
		}
		trimMat = scenemodel.Material{
			Name:      "trim",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.17, Z: 0.11, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.0,
		}
		metalMat = scenemodel.Material{
			Name:      "metal",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.56, Z: 0.24, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.88,
		}
		fabricMat = scenemodel.Material{
			Name:      "fabric",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.08, Z: 0.14, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
		}
		glassMat = scenemodel.Material{
			Name:               "glass",
			BaseColor:          math3d.Vec4{X: 0.88, Y: 0.76, Z: 0.80, W: 0.42},
			Roughness:          0.06,
			Metallic:           0.04,
			Clearcoat:          0.95,
			ClearcoatRoughness: 0.04,
			AlphaMode:          render3d.AlphaBlend,
		}
		bulbMat = scenemodel.Material{
			Name:      "bulb",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.80, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.0,
		}
		if lit {
			bulbMat.Emissive = math3d.Vec3{X: 1.42, Y: 1.12, Z: 0.68}
		}
		propMat = scenemodel.Material{
			Name:      "prop_accent",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.85, Z: 0.76, W: 1.0},
			Roughness: 0.64,
			Metallic:  0.0,
		}
	}

	mirrorMat := scenemodel.Material{
		Name:               "mirror",
		DoubleSided:        true,
		BaseColor:          math3d.Vec4{X: 0.86, Y: 0.90, Z: 0.93, W: 1.0},
		Roughness:          0.04,
		Metallic:           0.96,
		Clearcoat:          0.95,
		ClearcoatRoughness: 0.02,
	}
	darkMat := scenemodel.Material{
		Name:      "dark_accent",
		BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
		Roughness: 0.74,
		Metallic:  0.08,
	}

	return map[string]scenemodel.Material{
		"body":        bodyMat,
		"trim":        trimMat,
		"metal":       metalMat,
		"mirror":      mirrorMat,
		"fabric":      fabricMat,
		"glass":       glassMat,
		"bulb":        bulbMat,
		"prop_accent": propMat,
		"dark_accent": darkMat,
	}
}

// -----------------------------------------------------------------------------
// Shared Dressing-Table Prop Components
// -----------------------------------------------------------------------------

// mvntyAddPerfumeAtomizer places a faceted crystal perfume bottle with a vintage squeeze-bulb atomizer on yBase.
func mvntyAddPerfumeAtomizer(mp *mvntyParts, cx, yBase, cz, scale, yaw float64) {
	// Cut-crystal pedestal base and bulbous bottle body.
	mp.glass.addCylinder(cx, yBase, cz, 0.024*scale, 0.028*scale, 0.012*scale, 8, true, true)
	mp.glass.addCylinder(cx, yBase+0.012*scale, cz, 0.028*scale, 0.032*scale, 0.042*scale, 8, false, true)
	mp.glass.addCylinder(cx, yBase+0.054*scale, cz, 0.032*scale, 0.014*scale, 0.018*scale, 8, false, true)

	// Brass atomizer collar and spray nozzle.
	mp.metal.addCylinder(cx, yBase+0.072*scale, cz, 0.013*scale, 0.013*scale, 0.016*scale, 10, true, true)
	mp.metal.addCylinder(cx, yBase+0.088*scale, cz, 0.008*scale, 0.008*scale, 0.010*scale, 10, false, true)

	// Spray spout (+dir) and squeeze bulb (-dir) rotated by yaw.
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	mp.metal.addRotCylinder(cx+dx*0.014*scale, yBase+0.091*scale, cz+dz*0.014*scale,
		0.003*scale, 0.0025*scale, 0.018*scale, 0, -yaw, -math.Pi*0.5, 8)
	// Flexible cord tube to fabric squeeze bulb.
	mp.darkAccent.addRotCylinder(cx-dx*0.018*scale, yBase+0.088*scale, cz-dz*0.018*scale,
		0.0025*scale, 0.0025*scale, 0.026*scale, 0, -yaw, math.Pi*0.42, 8)
	mp.fabric.addEllipsoid(cx-dx*0.040*scale, yBase+0.082*scale, cz-dz*0.040*scale,
		0.016*scale, 0.014*scale, 0.014*scale, 8, 12)
}

// mvntyAddPerfumeFlacon places a tall crystal perfume flacon with a faceted stopper on yBase.
func mvntyAddPerfumeFlacon(mp *mvntyParts, cx, yBase, cz, scale float64) {
	mp.glass.addBox(cx, yBase+0.034*scale, cz, 0.042*scale, 0.068*scale, 0.028*scale)
	mp.metal.addCylinder(cx, yBase+0.068*scale, cz, 0.010*scale, 0.010*scale, 0.012*scale, 10, true, true)
	mp.glass.addEllipsoid(cx, yBase+0.092*scale, cz, 0.016*scale, 0.018*scale, 0.012*scale, 8, 10)
}

// mvntyAddJewelryBox places a small hinged jewelry box with brass trim and velvet interior lining on yBase.
func mvntyAddJewelryBox(mp *mvntyParts, cx, yBase, cz, w, h, d, yaw float64, ajar bool) {
	// Main lacquered/wood box body.
	mp.trim.addRotBox(cx, yBase+h*0.36, cz, w, h*0.72, d, 0, yaw, 0)
	// Four tiny brass corner feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, _, lz := mvntyRotateEuler(sx*(w*0.44), 0, sz*(d*0.42), 0, yaw, 0)
			mp.metal.addCylinder(cx+lx, yBase, cz+lz, 0.005, 0.004, 0.006, 8, true, true)
		}
	}
	// Front brass clasp.
	fx, _, fz := mvntyRotateEuler(0, 0, d*0.5+0.003, 0, yaw, 0)
	mp.metal.addRotBox(cx+fx, yBase+h*0.64, cz+fz, w*0.16, h*0.24, 0.006, 0, yaw, 0)
	// Velvet interior pad.
	mp.fabric.addRotBox(cx, yBase+h*0.70, cz, w*0.86, 0.006, d*0.84, 0, yaw, 0)

	if ajar {
		// Lid propped slightly open toward -Z.
		lx, _, lz := mvntyRotateEuler(0, 0, -d*0.18, 0, yaw, 0)
		mp.body.addRotBox(cx+lx, yBase+h*0.92, cz+lz, w*1.02, h*0.24, d*1.02, -0.42, yaw, 0)
		// Small brass ring resting inside.
		mp.metal.addTorusXZ(cx, yBase+h*0.76, cz, 0.010, 0.0025, 12, 6)
	} else {
		mp.body.addRotBox(cx, yBase+h*0.84, cz, w*1.02, h*0.24, d*1.02, 0, yaw, 0)
	}
}

// mvntyAddHandMirrorAndBrush places an oval hand mirror and matching hairbrush flat on yBase.
func mvntyAddHandMirrorAndBrush(mp *mvntyParts, cx, yBase, cz, yaw float64) {
	// Hand mirror frame (oval rim + handle) + reflective mirror disc.
	mp.metal.addEllipsoid(cx, yBase+0.006, cz, 0.044, 0.006, 0.056, 8, 14)
	mp.mirror.addCylinder(cx, yBase+0.010, cz, 0.036, 0.036, 0.003, 14, false, true)
	hx, _, hz := mvntyRotateEuler(0, 0, 0.088, 0, yaw, 0)
	mp.metal.addRotCylinder(cx+hx, yBase+0.007, cz+hz, 0.008, 0.006, 0.085, math.Pi*0.5, yaw, 0, 10)
	// Finial bead at handle tip.
	tx, _, tz := mvntyRotateEuler(0, 0, 0.132, 0, yaw, 0)
	mp.metal.addSphere(cx+tx, yBase+0.007, cz+tz, 0.010, 8, 10)

	// Hairbrush resting beside the hand mirror.
	bx, _, bz := mvntyRotateEuler(0.086, 0, 0.018, 0, yaw+0.25, 0)
	bcx, bcz := cx+bx, cz+bz
	mp.propAccent.addEllipsoid(bcx, yBase+0.014, bcz, 0.032, 0.009, 0.046, 8, 12)
	mp.darkAccent.addEllipsoid(bcx, yBase+0.006, bcz, 0.026, 0.006, 0.038, 6, 10)
	bhx, _, bhz := mvntyRotateEuler(0, 0, 0.078, 0, yaw+0.25, 0)
	mp.propAccent.addRotCylinder(bcx+bhx, yBase+0.012, bcz+bhz, 0.008, 0.006, 0.080, math.Pi*0.5, yaw+0.25, 0, 10)
}

// mvntyAddCabrioleLeg appends an S-curved carved cabriole leg from y=0 up to yTop.
func mvntyAddCabrioleLeg(mp *mvntyParts, x, z, yTop, bowX, bowZ, baseR float64) {
	pts := [][3]float64{
		{x + bowX*0.18, 0.014, z + bowZ*0.18},
		{x - bowX*0.25, yTop * 0.22, z - bowZ*0.25},
		{x - bowX*0.10, yTop * 0.48, z - bowZ*0.10},
		{x + bowX*0.52, yTop * 0.76, z + bowZ*0.52},
		{x + bowX*0.22, yTop * 0.92, z + bowZ*0.22},
		{x, yTop, z},
	}
	radii := []float64{
		baseR * 0.85,
		baseR * 0.62,
		baseR * 0.78,
		baseR * 1.18,
		baseR * 1.05,
		baseR * 0.96,
	}
	mp.body.addTubePath(pts, radii, 10)
	// Ball/pad foot resting cleanly on y = 0.
	mp.body.addEllipsoid(x+bowX*0.18, 0.014, z+bowZ*0.18, baseR*1.08, 0.014, baseR*1.08, 8, 12)
	// Decorative carved knee collar.
	mp.trim.addEllipsoid(x+bowX*0.52, yTop*0.76, z+bowZ*0.52, baseR*1.26, baseR*0.65, baseR*1.26, 6, 10)
}

// mvntyAddDrawerPull adds a style-appropriate metal drawer pull on +Z face at zFace.
func mvntyAddDrawerPull(mp *mvntyParts, style string, cx, cy, zFace, pullW float64) {
	switch style {
	case "backstage":
		// Brushed-chrome bar pull with two standoffs.
		mp.metal.addBox(cx-pullW*0.36, cy, zFace+0.008, 0.008, 0.008, 0.016)
		mp.metal.addBox(cx+pullW*0.36, cy, zFace+0.008, 0.008, 0.008, 0.016)
		mp.metal.addBox(cx, cy, zFace+0.018, pullW, 0.009, 0.008)
	case "artdeco":
		// Stepped geometric brushed-gold fan/chevron pull.
		mp.metal.addBox(cx, cy, zFace+0.005, pullW*0.92, 0.014, 0.008)
		mp.metal.addBox(cx, cy, zFace+0.011, pullW*0.64, 0.022, 0.008)
		mp.metal.addBox(cx, cy, zFace+0.017, pullW*0.30, 0.028, 0.008)
	default: // victorian
		// Ornate brass backplate + bail drop handle.
		mp.metal.addEllipsoid(cx, cy, zFace+0.003, pullW*0.52, 0.014, 0.004, 6, 10)
		mp.metal.addTorusXY(cx, cy-0.004, zFace+0.012, pullW*0.30, 0.0038, math.Pi, 2*math.Pi, 0, 10, 6)
		mp.metal.addSphere(cx-pullW*0.30, cy-0.002, zFace+0.010, 0.0055, 6, 8)
		mp.metal.addSphere(cx+pullW*0.30, cy-0.002, zFace+0.010, 0.0055, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Victorian Mahogany Tri-Fold Mirror Boudoir Vanity
// -----------------------------------------------------------------------------

func mvntyBuildVictorian(mp *mvntyParts, opts mvntyOptions, rng *mvntyRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	deskY := mvntyClamp(h*0.47, 0.62, 0.88)
	topT := 0.036
	topBotY := deskY - topT

	// Overhanging molded mahogany tabletop.
	mp.body.addBox(0, deskY-topT*0.5, 0, w, topT, d)
	mp.trim.addBox(0, deskY-topT*0.86, 0, w-0.024, topT*0.32, d-0.024)
	mp.trim.addBox(0, deskY+0.004, -d*0.48, w*0.98, 0.010, 0.024)

	// Pedestal & knee-well dimensions.
	pedW := w * 0.27
	pedD := d * 0.88
	pedBotY := deskY * 0.24
	pedH := topBotY - pedBotY
	pedZ := -0.01
	legInsetX := w*0.5 - 0.048
	legInsetZ := d*0.5 - 0.048
	innerLegX := w*0.5 - pedW + 0.028

	// Four outer + two inner knee-well cabriole legs grounded on y = 0.
	for _, sx := range []float64{-1, 1} {
		mvntyAddCabrioleLeg(mp, sx*legInsetX, legInsetZ, pedBotY+0.03, sx*0.024, 0.024, 0.022)
		mvntyAddCabrioleLeg(mp, sx*legInsetX, -legInsetZ, pedBotY+0.03, sx*0.024, -0.024, 0.022)
		mvntyAddCabrioleLeg(mp, sx*innerLegX, legInsetZ*0.86, pedBotY+0.03, -sx*0.014, 0.016, 0.019)
		mvntyAddCabrioleLeg(mp, sx*innerLegX, -legInsetZ*0.86, pedBotY+0.03, -sx*0.014, -0.016, 0.019)
	}

	// Left and right 3-drawer pedestals with raised moldings and brass bail pulls.
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pedW*0.5 - 0.020)
		mp.body.addBox(px, pedBotY+pedH*0.5, pedZ, pedW, pedH, pedD)
		// Bottom carved molding skirt.
		mp.trim.addBox(px, pedBotY+0.012, pedZ, pedW+0.016, 0.024, pedD+0.016)
		// Three stacked drawers.
		nDrawers := 3
		drH := (pedH - 0.045) / float64(nDrawers)
		zFront := pedZ + pedD*0.5
		for i := 0; i < nDrawers; i++ {
			dy := pedBotY + 0.024 + drH*(float64(i)+0.5)
			mp.trim.addBox(px, dy, zFront+0.006, pedW-0.028, drH-0.014, 0.014)
			mp.darkAccent.addBox(px, dy, zFront+0.002, pedW-0.018, drH-0.006, 0.004)
			mvntyAddDrawerPull(mp, "victorian", px, dy, zFront+0.013, math.Min(0.085, pedW*0.32))
		}
	}

	// Central knee-well apron drawer + scalloped lower rail.
	kneeW := w - 2*pedW - 0.040
	if kneeW > 0.16 {
		apronH := mvntyClamp(pedH*0.26, 0.09, 0.14)
		apronY := topBotY - apronH*0.5
		zFront := pedZ + pedD*0.5
		mp.body.addBox(0, apronY, pedZ, kneeW, apronH, pedD*0.92)
		mp.trim.addBox(0, apronY, zFront-0.010, kneeW-0.026, apronH-0.018, 0.014)
		mvntyAddDrawerPull(mp, "victorian", 0, apronY, zFront-0.003, math.Min(0.09, kneeW*0.22))
		// Carved center pendant drop beneath knee-well apron.
		mp.trim.addEllipsoid(0, topBotY-apronH-0.012, zFront-0.016, 0.042, 0.016, 0.012, 6, 10)
	}

	// Arched Tri-Fold Mirror Assembly mounted on rear of tabletop.
	mirAvailH := h - deskY
	if mirAvailH < 0.35 {
		mirAvailH = 0.35
	}
	riserH := mvntyClamp(mirAvailH*0.13, 0.08, 0.14)
	mirZ := -d*0.5 + 0.075

	// Left and right trinket-box risers flanking mirror base.
	riserW := pedW * 0.92
	riserD := 0.14
	for _, sx := range []float64{-1, 1} {
		rx := sx * (w*0.5 - riserW*0.5 - 0.03)
		mp.body.addBox(rx, deskY+riserH*0.5, mirZ+0.02, riserW, riserH, riserD)
		mp.trim.addBox(rx, deskY+riserH+0.007, mirZ+0.02, riserW+0.016, 0.014, riserD+0.016)
		// Tiny trinket drawer pull.
		mvntyAddDrawerPull(mp, "victorian", rx, deskY+riserH*0.5, mirZ+0.02+riserD*0.5, 0.045)
	}

	// Center arched mirror frame and pane.
	centerW := mvntyClamp(w*0.44, 0.34, 0.72)
	centerBaseY := deskY + 0.03
	archR := centerW * 0.34
	centerRectH := mirAvailH - 0.03 - archR - 0.055
	if centerRectH < 0.20 {
		centerRectH = 0.20
	}
	frameT := 0.032
	frameD := 0.034

	// Center frame vertical stiles, bottom rail, backing, and arched crown.
	mp.body.addBox(0, centerBaseY+frameT*0.5, mirZ, centerW, frameT, frameD)
	mp.body.addBox(-centerW*0.5+frameT*0.5, centerBaseY+centerRectH*0.5, mirZ, frameT, centerRectH, frameD)
	mp.body.addBox(centerW*0.5-frameT*0.5, centerBaseY+centerRectH*0.5, mirZ, frameT, centerRectH, frameD)
	mp.darkAccent.addBox(0, centerBaseY+centerRectH*0.5, mirZ-frameD*0.42, centerW-frameT*0.5, centerRectH, 0.008)

	// Arched top frame molding using segmented torus arc.
	archCenterY := centerBaseY + centerRectH
	mp.body.addTorusXY(0, archCenterY, mirZ, centerW*0.5-frameT*0.45, frameT*0.55, 0, math.Pi, 0, 18, 8)
	mp.trim.addTorusXY(0, archCenterY, mirZ+0.008, centerW*0.5-frameT*0.75, frameT*0.24, 0, math.Pi, 0, 18, 6)

	// Carved Victorian crest finial at the apex of the center arch.
	apexY := archCenterY + centerW*0.5 - frameT*0.2
	mp.trim.addEllipsoid(0, apexY+0.020, mirZ, 0.068, 0.026, 0.022, 8, 12)
	mp.metal.addSphere(0, apexY+0.048, mirZ, 0.014, 8, 10)

	// Center mirror glass pane (arched).
	mp.mirror.addArchPanelZ(0, centerBaseY+frameT*0.9, mirZ+0.004,
		centerW-frameT*1.9, centerRectH-frameT*0.9, centerW*0.5-frameT*1.1, 0, 18)

	// Angled side wing mirrors (left & right, angled inward ~26 deg).
	wingW := mvntyClamp(w*0.23, 0.18, 0.36)
	wingH := centerRectH * 0.90
	wingArchR := wingW * 0.28
	wingYaw := 0.45 // ~26 degrees inward
	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (centerW*0.5 + 0.004)
		ry := -sx * wingYaw
		// Brass barrel hinges (top & bottom).
		mp.metal.addCylinder(hingeX, centerBaseY+wingH*0.18, mirZ+0.010, 0.007, 0.007, 0.036, 8, true, true)
		mp.metal.addCylinder(hingeX, centerBaseY+wingH*0.78, mirZ+0.010, 0.007, 0.007, 0.036, 8, true, true)

		// Wing center in world coordinates.
		wx, _, wz := mvntyRotateEuler(sx*wingW*0.5, 0, 0, 0, ry, 0)
		wcx, wcz := hingeX+wx, mirZ+wz

		// Wing frame surround & dark backing.
		mp.body.addRotBox(wcx, centerBaseY+frameT*0.45, wcz, wingW, frameT*0.9, frameD*0.85, 0, ry, 0)
		lxIn, _, lzIn := mvntyRotateEuler(-sx*(wingW*0.5-frameT*0.45), 0, 0, 0, ry, 0)
		lxOut, _, lzOut := mvntyRotateEuler(sx*(wingW*0.5-frameT*0.45), 0, 0, 0, ry, 0)
		mp.body.addRotBox(wcx+lxIn, centerBaseY+wingH*0.5, wcz+lzIn, frameT*0.9, wingH, frameD*0.85, 0, ry, 0)
		mp.body.addRotBox(wcx+lxOut, centerBaseY+wingH*0.5, wcz+lzOut, frameT*0.9, wingH, frameD*0.85, 0, ry, 0)
		bx, _, bz := mvntyRotateEuler(0, 0, -frameD*0.36, 0, ry, 0)
		mp.darkAccent.addRotBox(wcx+bx, centerBaseY+wingH*0.5, wcz+bz, wingW-frameT*0.4, wingH, 0.007, 0, ry, 0)

		// Curved wing top molding.
		mp.body.addTorusXY(wcx, centerBaseY+wingH, wcz, wingW*0.5-frameT*0.4, frameT*0.46, 0, math.Pi, ry, 14, 8)

		// Wing mirror reflective glass.
		fx, _, fz := mvntyRotateEuler(0, 0, 0.004, 0, ry, 0)
		mp.mirror.addArchPanelZ(wcx+fx, centerBaseY+frameT*0.85, wcz+fz,
			wingW-frameT*1.75, wingH-frameT*0.85, wingArchR, ry, 14)
	}

	// Twin brass boudoir sconce lamps on the riser pedestals.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (w*0.5 - riserW*0.48 - 0.03)
		ly := deskY + riserH + 0.014
		lz := mirZ + 0.045
		mp.metal.addCylinder(lx, ly, lz, 0.036, 0.022, 0.024, 12, true, true)
		mp.metal.addCylinder(lx, ly+0.024, lz, 0.010, 0.008, 0.14, 10, false, true)
		mp.metal.addCylinder(lx, ly+0.164, lz, 0.024, 0.014, 0.016, 12, true, true)
		// Frosted milk-glass tulip globe (glowing when -lit=true).
		mp.bulb.addEllipsoid(lx, ly+0.215, lz, 0.042, 0.050, 0.042, 10, 14)
	}

	// Victorian tabletop dressing props (seeded subtle jitter).
	j1 := rng.rangeF(-0.018, 0.018)
	j2 := rng.rangeF(-0.018, 0.018)
	// Crystal perfume atomizer & tall flacon on left side.
	mvntyAddPerfumeAtomizer(mp, -w*0.33+j1, deskY, 0.06+j2*0.5, 1.05, rng.rangeF(-0.4, 0.4))
	mvntyAddPerfumeFlacon(mp, -w*0.24+j1*0.5, deskY, -0.02, 1.0)
	// Velvet pincushion in brass dish.
	pinX, pinZ := -w*0.36, 0.15+j1*0.4
	mp.metal.addCylinder(pinX, deskY, pinZ, 0.036, 0.042, 0.016, 14, true, true)
	mp.fabric.addEllipsoid(pinX, deskY+0.024, pinZ, 0.036, 0.024, 0.036, 8, 14)
	for i := 0; i < 5; i++ {
		ang := float64(i)*1.25 + rng.rangeF(-0.2, 0.2)
		px := pinX + math.Cos(ang)*0.018
		pz := pinZ + math.Sin(ang)*0.018
		mp.metal.addRotCylinder(px, deskY+0.046, pz, 0.0012, 0.0012, 0.024, 0.25*math.Sin(ang), 0, -0.25*math.Cos(ang), 6)
		mp.metal.addSphere(px+0.003*math.Cos(ang), deskY+0.058, pz+0.003*math.Sin(ang), 0.0035, 6, 6)
	}
	// Hinged jewelry box on right side + hand mirror & brush in front-center.
	mvntyAddJewelryBox(mp, w*0.30+j2, deskY, 0.04, 0.16, 0.065, 0.11, -0.22+rng.rangeF(-0.1, 0.1), true)
	mvntyAddHandMirrorAndBrush(mp, 0.02+j1, deskY, 0.09+j2*0.4, 0.35+rng.rangeF(-0.2, 0.2))

	// Optional matching Victorian cabriole vanity stool tucked in front.
	if opts.Stool {
		stoolW := mvntyClamp(kneeW*0.78, 0.36, 0.52)
		stoolD := 0.34
		stoolH := mvntyClamp(deskY*0.60, 0.40, 0.50)
		stoolZ := d*0.5 + stoolD*0.34
		apronY := stoolH - 0.085

		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mvntyAddCabrioleLeg(mp, sx*(stoolW*0.44), stoolZ+sz*(stoolD*0.42), apronY, sx*0.018, sz*0.018, 0.018)
			}
		}
		// Stool mahogany frame apron.
		mp.body.addBox(0, apronY+0.026, stoolZ, stoolW, 0.052, stoolD)
		mp.trim.addBox(0, apronY+0.004, stoolZ, stoolW+0.012, 0.014, stoolD+0.012)
		// Plump tufted burgundy velvet cushion.
		mp.fabric.addEllipsoid(0, stoolH-0.018, stoolZ, stoolW*0.50, 0.046, stoolD*0.50, 10, 16)
		// Corner brass upholstery tacks.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mp.metal.addSphere(sx*stoolW*0.44, apronY+0.048, stoolZ+sz*stoolD*0.42, 0.006, 6, 6)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Hollywood Backstage Theater Bulb-Rimmed Makeup Vanity
// -----------------------------------------------------------------------------

func mvntyBuildBackstage(mp *mvntyParts, opts mvntyOptions, rng *mvntyRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	deskY := mvntyClamp(h*0.46, 0.64, 0.88)
	topT := 0.042
	topBotY := deskY - topT

	// Thick theater dressing-room counter top with warm wood edge trim.
	mp.body.addBox(0, deskY-topT*0.5, 0, w, topT, d)
	mp.trim.addBox(0, deskY-topT*0.5, d*0.5+0.004, w, topT*0.92, 0.010)
	mp.trim.addBox(0, deskY+0.016, -d*0.5+0.016, w, 0.032, 0.024)

	// Side drawer pedestals grounded on recessed plinth bases at y = 0.
	pedW := w * 0.26
	pedD := d * 0.90
	plinthH := 0.065
	pedH := topBotY - plinthH
	pedZ := -0.012

	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pedW*0.5 - 0.015)
		// Recessed plinth kick base on y = 0.
		mp.darkAccent.addBox(px, plinthH*0.5, pedZ-0.012, pedW-0.024, plinthH, pedD-0.030)
		// Main pedestal carcass.
		mp.body.addBox(px, plinthH+pedH*0.5, pedZ, pedW, pedH, pedD)
		// Four studio storage drawers with brushed-chrome bar pulls.
		nDrawers := 4
		drH := (pedH - 0.036) / float64(nDrawers)
		zFront := pedZ + pedD*0.5
		for i := 0; i < nDrawers; i++ {
			dy := plinthH + 0.018 + drH*(float64(i)+0.5)
			mp.body.addBox(px, dy, zFront+0.008, pedW-0.020, drH-0.012, 0.016)
			mp.darkAccent.addBox(px, dy, zFront+0.002, pedW-0.010, drH-0.004, 0.004)
			mvntyAddDrawerPull(mp, "backstage", px, dy, zFront+0.016, math.Min(0.11, pedW*0.38))
		}
	}

	// Central shallow makeup drawer & rear modesty panel.
	kneeW := w - 2*pedW - 0.030
	if kneeW > 0.16 {
		apronH := mvntyClamp(pedH*0.18, 0.08, 0.12)
		apronY := topBotY - apronH*0.5
		zFront := pedZ + pedD*0.5
		mp.body.addBox(0, apronY, pedZ, kneeW, apronH, pedD*0.92)
		mp.body.addBox(0, apronY, zFront-0.008, kneeW-0.020, apronH-0.014, 0.014)
		mvntyAddDrawerPull(mp, "backstage", 0, apronY, zFront-0.001, math.Min(0.14, kneeW*0.24))
		// Rear structural modesty board.
		mp.darkAccent.addBox(0, plinthH+pedH*0.48, -d*0.5+0.04, kneeW+0.04, pedH*0.86, 0.020)
	}

	// Large Rectangular Hollywood Mirror framed by 12 glowing incandescent bulbs.
	mirAvailH := h - deskY
	if mirAvailH < 0.42 {
		mirAvailH = 0.42
	}
	mirW := mvntyClamp(w*0.86, 0.56, w-0.06)
	mirH := mirAvailH - 0.02
	mirBotY := deskY + 0.02
	mirCy := mirBotY + mirH*0.5
	mirZ := -d*0.5 + 0.065
	border := mvntyClamp(math.Min(mirW, mirH)*0.11, 0.068, 0.095)
	frameD := 0.062

	// Outer wooden mirror housing + inner brushed-chrome lip + dark backing.
	mp.body.addBox(0, mirBotY+border*0.5, mirZ, mirW, border, frameD)
	mp.body.addBox(0, mirBotY+mirH-border*0.5, mirZ, mirW, border, frameD)
	mp.body.addBox(-mirW*0.5+border*0.5, mirCy, mirZ, border, mirH-border*2, frameD)
	mp.body.addBox(mirW*0.5-border*0.5, mirCy, mirZ, border, mirH-border*2, frameD)
	mp.trim.addBox(0, mirBotY+mirH+0.008, mirZ, mirW+0.016, 0.016, frameD+0.010)
	mp.darkAccent.addBox(0, mirCy, mirZ-frameD*0.44, mirW-0.02, mirH-0.02, 0.012)

	// Side gusset brackets anchoring the mirror frame to the tabletop.
	for _, sx := range []float64{-1, 1} {
		mp.metal.addBox(sx*(mirW*0.5+0.014), mirBotY+0.08, mirZ+0.018, 0.018, 0.16, 0.085)
	}
	// Dimmer switch & outlet box mounted on the right frame edge.
	mp.darkAccent.addBox(mirW*0.5+0.022, mirBotY+0.24, mirZ, 0.028, 0.095, 0.048)
	mp.metal.addRotCylinder(mirW*0.5+0.040, mirBotY+0.26, mirZ, 0.012, 0.012, 0.014, 0, 0, math.Pi*0.5, 10)

	// Recessed rectangular silvered mirror pane.
	innerW := mirW - border*2
	innerH := mirH - border*2
	mp.mirror.addBox(0, mirCy, mirZ+0.008, innerW, innerH, 0.008)
	// Inner thin chrome trim bezel around the mirror pane.
	mp.metal.addBox(0, mirBotY+border+0.004, mirZ+frameD*0.48, innerW+0.016, 0.008, 0.010)
	mp.metal.addBox(0, mirBotY+mirH-border-0.004, mirZ+frameD*0.48, innerW+0.016, 0.008, 0.010)
	mp.metal.addBox(-innerW*0.5-0.004, mirCy, mirZ+frameD*0.48, 0.008, innerH, 0.010)
	mp.metal.addBox(innerW*0.5+0.004, mirCy, mirZ+frameD*0.48, 0.008, innerH, 0.010)

	// 12 Spherical Incandescent Hollywood Makeup Bulbs (4 top, 4 left, 4 right).
	bulbZ := mirZ + frameD*0.5
	bulbR := mvntyClamp(border*0.33, 0.022, 0.032)
	addHollywoodBulb := func(bx, by float64) {
		// Chrome Edison socket collar protruding toward +Z.
		mp.metal.addRotCylinder(bx, by, bulbZ+0.010, bulbR*0.62, bulbR*0.52, 0.020, math.Pi*0.5, 0, 0, 12)
		// Spherical glass bulb.
		mp.bulb.addSphere(bx, by, bulbZ+0.018+bulbR*0.88, bulbR, 10, 14)
	}
	// 4 bulbs along top border.
	topY := mirBotY + mirH - border*0.5
	for i := 0; i < 4; i++ {
		t := (float64(i) + 0.5) / 4.0
		bx := -mirW*0.5 + border + t*(mirW-border*2)
		addHollywoodBulb(bx, topY)
	}
	// 4 bulbs along left and 4 along right border.
	sideBotY := mirBotY + border*0.95
	sideTopY := mirBotY + mirH - border*1.35
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		by := sideBotY + t*(sideTopY-sideBotY)
		addHollywoodBulb(-mirW*0.5+border*0.5, by)
		addHollywoodBulb(mirW*0.5-border*0.5, by)
	}

	// Backstage tabletop props: brush cup, script stack, makeup palette, perfume, jewelry box, hand mirror & brush.
	j1 := rng.rangeF(-0.016, 0.016)
	j2 := rng.rangeF(-0.016, 0.016)

	// Makeup brush cup with 6 angled cosmetic brushes on left side.
	cupX, cupZ := -w*0.34+j1, 0.03+j2*0.5
	mp.metal.addCylinder(cupX, deskY, cupZ, 0.036, 0.042, 0.095, 14, true, false)
	mp.darkAccent.addCylinder(cupX, deskY+0.006, cupZ, 0.032, 0.037, 0.086, 12, false, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2 * math.Pi / 6.0)
		bLen := 0.145 + float64(i%3)*0.018
		bx := cupX + math.Cos(ang)*0.016
		bz := cupZ + math.Sin(ang)*0.016
		tilt := 0.16 + float64(i%2)*0.08
		rx := math.Sin(ang) * tilt
		rz := -math.Cos(ang) * tilt
		mp.darkAccent.addRotCylinder(bx, deskY+bLen*0.5+0.01, bz, 0.0038, 0.0044, bLen, rx, 0, rz, 8)
		tipX := bx + math.Cos(ang)*math.Sin(tilt)*bLen*0.52
		tipZ := bz + math.Sin(ang)*math.Sin(tilt)*bLen*0.52
		mp.metal.addRotCylinder(tipX, deskY+bLen+0.010, tipZ, 0.0048, 0.0056, 0.022, rx, 0, rz, 8)
		mp.fabric.addEllipsoid(tipX+math.Cos(ang)*0.004, deskY+bLen+0.030, tipZ+math.Sin(ang)*0.004, 0.011, 0.015, 0.011, 6, 8)
	}

	// Slightly fanned stack of theater scripts / playbill pages on right side.
	scrX, scrZ := w*0.29+j2, 0.07+j1*0.4
	for i := 0; i < 4; i++ {
		yaw := -0.18 + float64(i)*0.05 + rng.rangeF(-0.02, 0.02)
		mp.propAccent.addRotBox(scrX, deskY+0.005+float64(i)*0.010, scrZ, 0.21, 0.009, 0.28, 0, yaw, 0)
	}
	// Pencil resting atop the script stack.
	mp.trim.addRotCylinder(scrX+0.02, deskY+0.044, scrZ+0.02, 0.0038, 0.0038, 0.16, math.Pi*0.5, 0.45, 0, 8)

	// Open makeup powder compact, perfume atomizer, small jewelry box, and hand mirror & brush.
	mvntyAddPerfumeAtomizer(mp, -w*0.22+j1*0.5, deskY, -0.04, 0.95, 0.25)
	mvntyAddJewelryBox(mp, w*0.14+j2*0.4, deskY, -0.06, 0.13, 0.052, 0.095, -0.12, false)
	mvntyAddHandMirrorAndBrush(mp, -0.04+j1, deskY, 0.08+j2*0.4, -0.25+rng.rangeF(-0.15, 0.15))

	// Optional matching backstage studio stool tucked in front.
	if opts.Stool {
		stoolR := mvntyClamp(kneeW*0.30, 0.16, 0.22)
		stoolH := mvntyClamp(deskY*0.61, 0.42, 0.52)
		stoolZ := d*0.5 + stoolR*0.65
		seatBotY := stoolH - 0.065

		// Four splayed tubular brushed-chrome legs grounded on rubber feet at y = 0.
		for i := 0; i < 4; i++ {
			a := math.Pi*0.25 + float64(i)*math.Pi*0.5
			ca, sa := math.Cos(a), math.Sin(a)
			pts := [][3]float64{
				{ca * (stoolR * 1.05), 0.008, stoolZ + sa*(stoolR*1.05)},
				{ca * (stoolR * 0.72), seatBotY, stoolZ + sa*(stoolR*0.72)},
			}
			mp.metal.addTubePath(pts, []float64{0.011, 0.011}, 10)
			// Rubber foot pad at y = 0.
			mp.darkAccent.addCylinder(ca*(stoolR*1.05), 0, stoolZ+sa*(stoolR*1.05), 0.015, 0.013, 0.014, 10, true, true)
		}
		// Circular chrome footrest ring.
		mp.metal.addTorusXZ(0, seatBotY*0.36, stoolZ, stoolR*0.92, 0.0085, 22, 8)
		// Chrome seat rim band & padded crimson leatherette cushion.
		mp.metal.addCylinder(0, seatBotY, stoolZ, stoolR, stoolR, 0.028, 22, true, true)
		mp.fabric.addEllipsoid(0, stoolH-0.024, stoolZ, stoolR*0.98, 0.040, stoolR*0.98, 10, 22)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Art-Deco Brass-and-Lacquer Glamour Dressing Table
// -----------------------------------------------------------------------------

func mvntyBuildArtDeco(mp *mvntyParts, opts mvntyOptions, rng *mvntyRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	deskY := mvntyClamp(h*0.45, 0.62, 0.86)
	topT := 0.038
	topBotY := deskY - topT

	// Glossy black-lacquer tabletop with brushed-gold inlaid perimeter pinstripe.
	mp.body.addBox(0, deskY-topT*0.5, 0, w, topT, d)
	mp.metal.addBox(0, deskY-topT*0.5, d*0.5+0.002, w+0.004, 0.009, 0.006)
	mp.metal.addBox(-w*0.5-0.002, deskY-topT*0.5, 0, 0.006, 0.009, d+0.004)
	mp.metal.addBox(w*0.5+0.002, deskY-topT*0.5, 0, 0.006, 0.009, d+0.004)

	// Stepped Art-Deco lacquer pedestals on brushed-gold plinth bases grounded at y = 0.
	pedW := w * 0.27
	pedD := d * 0.90
	plinthH := 0.055
	pedH := topBotY - plinthH
	pedZ := -0.008

	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pedW*0.5 - 0.016)
		// Brushed-gold plinth base grounded on y = 0.
		mp.metal.addBox(px, plinthH*0.5, pedZ, pedW-0.012, plinthH, pedD-0.016)
		// Black-lacquer pedestal body.
		mp.body.addBox(px, plinthH+pedH*0.5, pedZ, pedW, pedH, pedD)
		// Vertical fluted/reeded brass accent ribs along the outer side face.
		outerX := px + sx*(pedW*0.5+0.004)
		for r := -2; r <= 2; r++ {
			rz := pedZ + float64(r)*(pedD*0.16)
			mp.metal.addCylinder(outerX, plinthH+0.02, rz, 0.006, 0.006, pedH-0.04, 8, true, true)
		}
		// Three geometric lacquer drawers with stepped gold chevron pulls.
		nDrawers := 3
		drH := (pedH - 0.036) / float64(nDrawers)
		zFront := pedZ + pedD*0.5
		for i := 0; i < nDrawers; i++ {
			dy := plinthH + 0.018 + drH*(float64(i)+0.5)
			mp.trim.addBox(px, dy, zFront+0.007, pedW-0.022, drH-0.014, 0.014)
			// Thin horizontal gold reveal strip between drawers.
			mp.metal.addBox(px, dy-drH*0.5+0.003, zFront+0.006, pedW-0.010, 0.005, 0.010)
			mvntyAddDrawerPull(mp, "artdeco", px, dy, zFront+0.014, math.Min(0.10, pedW*0.36))
		}
	}

	// Floating central bridge drawer with Art-Deco sunburst brass inlay.
	kneeW := w - 2*pedW - 0.032
	if kneeW > 0.16 {
		apronH := mvntyClamp(pedH*0.20, 0.085, 0.13)
		apronY := topBotY - apronH*0.5
		zFront := pedZ + pedD*0.5
		mp.body.addBox(0, apronY, pedZ, kneeW, apronH, pedD*0.88)
		mp.trim.addBox(0, apronY, zFront-0.012, kneeW-0.024, apronH-0.018, 0.012)
		mvntyAddDrawerPull(mp, "artdeco", 0, apronY, zFront-0.006, math.Min(0.11, kneeW*0.26))
		// Flanking diagonal gold sunburst rays on drawer front.
		for _, sx := range []float64{-1, 1} {
			for k := 1; k <= 3; k++ {
				ang := sx * (0.28 * float64(k))
				mp.metal.addRotBox(sx*(0.06+float64(k)*0.025), apronY, zFront-0.004, 0.006, apronH*0.55, 0.006, 0, 0, ang)
			}
		}
	}

	// Huge Circular Halo Mirror mounted on stepped geometric cradle.
	mirAvailH := h - deskY
	if mirAvailH < 0.44 {
		mirAvailH = 0.44
	}
	haloR := mvntyClamp(math.Min(mirAvailH*0.44, w*0.34), 0.24, 0.48)
	mirCy := deskY + haloR + 0.055
	mirZ := -d*0.5 + 0.075

	// Stepped Art-Deco cradle base anchoring the circular mirror to the tabletop.
	mp.body.addBox(0, deskY+0.026, mirZ, haloR*1.15, 0.052, 0.095)
	mp.metal.addBox(0, deskY+0.056, mirZ, haloR*0.86, 0.014, 0.082)
	for _, sx := range []float64{-1, 1} {
		mp.metal.addBox(sx*haloR*0.46, deskY+0.095, mirZ, 0.024, 0.09, 0.048)
	}

	// Concentric brushed-gold outer halo ring & dark-lacquer shadow bezel.
	mp.metal.addTorusXY(0, mirCy, mirZ, haloR, 0.024, 0, 2*math.Pi, 0, 32, 10)
	mp.body.addTorusXY(0, mirCy, mirZ-0.006, haloR-0.022, 0.016, 0, 2*math.Pi, 0, 32, 8)
	// Rear dark backing disc + front circular silvered mirror disc.
	mp.darkAccent.addDiscZ(0, mirCy, mirZ-0.018, haloR-0.010, 0, 32, true)
	mp.mirror.addDiscZ(0, mirCy, mirZ+0.006, haloR-0.032, 0, 32, false)

	// Subtle backlit halo ring behind the circular mirror.
	mp.bulb.addTorusXY(0, mirCy, mirZ-0.026, haloR-0.014, 0.010, 0, 2*math.Pi, 0, 32, 8)

	// Geometric Art-Deco fan/sunburst brass crest atop the circular mirror.
	crestY := mirCy + haloR + 0.018
	mp.metal.addBox(0, crestY+0.016, mirZ, 0.022, 0.056, 0.016)
	for _, sx := range []float64{-1, 1} {
		mp.metal.addRotBox(sx*0.038, crestY+0.008, mirZ, 0.016, 0.044, 0.014, 0, 0, -sx*0.42)
		mp.metal.addRotBox(sx*0.072, crestY-0.006, mirZ, 0.014, 0.036, 0.012, 0, 0, -sx*0.78)
	}

	// Twin Frosted-Glass Globe Lamps flanking the circular mirror.
	lampX := math.Min(w*0.5-0.11, haloR+0.15)
	for _, sx := range []float64{-1, 1} {
		lx := sx * lampX
		lz := mirZ + 0.045
		// Tiered octagonal Art-Deco gold & lacquer lamp base.
		mp.metal.addCylinder(lx, deskY, lz, 0.052, 0.048, 0.016, 8, true, true)
		mp.body.addCylinder(lx, deskY+0.016, lz, 0.042, 0.036, 0.020, 8, false, true)
		mp.metal.addCylinder(lx, deskY+0.036, lz, 0.030, 0.018, 0.018, 8, false, true)
		// Fluted brass stem & collar.
		mp.metal.addCylinder(lx, deskY+0.054, lz, 0.011, 0.011, 0.145, 10, false, true)
		mp.metal.addCylinder(lx, deskY+0.199, lz, 0.024, 0.028, 0.018, 12, true, true)
		// Large frosted-glass globe (warm glowing emissive when -lit=true).
		mp.bulb.addSphere(lx, deskY+0.275, lz, 0.068, 12, 18)
	}

	// Art-Deco tabletop props: mirrored brass tray with perfume bottles, octagonal jewelry box, hand mirror & brush.
	j1 := rng.rangeF(-0.016, 0.016)
	j2 := rng.rangeF(-0.016, 0.016)

	// Mirrored brass perfume tray on left side.
	trayX, trayZ := -w*0.28+j1, 0.06+j2*0.5
	mp.metal.addCylinder(trayX, deskY, trayZ, 0.095, 0.098, 0.012, 8, true, true)
	mp.mirror.addCylinder(trayX, deskY+0.011, trayZ, 0.084, 0.084, 0.003, 8, false, true)
	mvntyAddPerfumeAtomizer(mp, trayX-0.032, deskY+0.014, trayZ-0.014, 0.96, 0.4)
	mvntyAddPerfumeFlacon(mp, trayX+0.034, deskY+0.014, trayZ+0.016, 1.04)

	// Octagonal lacquer & gold jewelry box on right side.
	mvntyAddJewelryBox(mp, w*0.27+j2, deskY, 0.05, 0.145, 0.062, 0.105, -0.32+rng.rangeF(-0.1, 0.1), true)
	// Geometric hand mirror & brush in front-center.
	mvntyAddHandMirrorAndBrush(mp, 0.02+j1, deskY, 0.09+j2*0.4, 0.20+rng.rangeF(-0.15, 0.15))

	// Optional matching Art-Deco ribbed drum stool tucked in front.
	if opts.Stool {
		stoolR := mvntyClamp(kneeW*0.32, 0.17, 0.22)
		stoolH := mvntyClamp(deskY*0.60, 0.40, 0.50)
		stoolZ := d*0.5 + stoolR*0.68
		plinthS := 0.042
		drumH := stoolH - plinthS - 0.068

		// Brushed-gold recessed drum plinth grounded at y = 0.
		mp.metal.addCylinder(0, 0, stoolZ, stoolR*0.92, stoolR*0.92, plinthS, 24, true, true)
		// Core black-lacquer drum cylinder.
		mp.body.addCylinder(0, plinthS, stoolZ, stoolR*0.94, stoolR*0.94, drumH, 24, false, true)
		// 18 vertical ribbed staves around the drum perimeter.
		nRibs := 18
		for i := 0; i < nRibs; i++ {
			a := 2 * math.Pi * float64(i) / float64(nRibs)
			rx := math.Cos(a) * (stoolR * 0.96)
			rz := stoolZ + math.Sin(a)*(stoolR*0.96)
			mp.trim.addCylinder(rx, plinthS+0.004, rz, 0.014, 0.014, drumH-0.008, 8, true, true)
		}
		// Brushed-gold waist ring & top collar ring.
		mp.metal.addTorusXZ(0, plinthS+drumH*0.5, stoolZ, stoolR*1.00, 0.009, 24, 8)
		mp.metal.addTorusXZ(0, plinthS+drumH, stoolZ, stoolR*0.99, 0.010, 24, 8)
		// Plush circular emerald velvet cushion.
		mp.fabric.addEllipsoid(0, stoolH-0.036, stoolZ, stoolR*1.00, 0.046, stoolR*1.00, 10, 24)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Grounding & GLB Export
// -----------------------------------------------------------------------------

func mvntyBuildScene(opts mvntyOptions) (*scenemodel.Built, mvntyResult, error) {
	opts = mvntyResolveOptions(opts)
	rng := mvntyNewRNG(opts.Seed)
	mp := mvntyNewParts()

	switch opts.Style {
	case "backstage":
		mvntyBuildBackstage(mp, opts, rng)
	case "artdeco":
		mvntyBuildArtDeco(mp, opts, rng)
	default:
		mvntyBuildVictorian(mp, opts, rng)
	}

	// Ground all geometry cleanly so BoundsMin[1] == 0.
	minY := math.Inf(1)
	for _, sm := range mp.allSubmeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range mp.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mvntyMaterialsForStyle(opts.Style, opts.Lit)
	entries := []struct {
		name string
		sm   *mvntySubmesh
	}{
		{"body", mp.body},
		{"trim", mp.trim},
		{"metal", mp.metal},
		{"mirror", mp.mirror},
		{"fabric", mp.fabric},
		{"glass", mp.glass},
		{"bulb", mp.bulb},
		{"prop_accent", mp.propAccent},
		{"dark_accent", mp.darkAccent},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.sm.empty() {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[e.name],
		})
		matNames = append(matNames, e.name)
	}

	root := scene3d.NewNode("main")
	objName := "vanity_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mvntyResult{}, fmt.Errorf("gen mesh vanity: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{objName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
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

	rep := mvntyResult{
		Style:     opts.Style,
		Width:     mvntyCleanFloat(opts.Width),
		Depth:     mvntyCleanFloat(opts.Depth),
		Height:    mvntyCleanFloat(opts.Height),
		Stool:     opts.Stool,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mvntyCleanVec3(bMin),
		BoundsMax: mvntyCleanVec3(bMax),
	}
	return built, rep, nil
}

func mvntyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshvanity-*.tmp")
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

func mvntyWriteGLB(outPath string, opts mvntyOptions) (mvntyResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mvntyResult{}, errors.New("gen mesh vanity: output path is required")
	}
	built, rep, err := mvntyBuildScene(opts)
	if err != nil {
		return mvntyResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvntyResult{}, fmt.Errorf("gen mesh vanity: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvntyResult{}, fmt.Errorf("gen mesh vanity: mkdir: %w", err)
	}
	if err := mvntyWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvntyResult{}, fmt.Errorf("gen mesh vanity: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
