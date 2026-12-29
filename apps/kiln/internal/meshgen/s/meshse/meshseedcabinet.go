package meshse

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

var MeshseedcabinetCommand = &clikit.Command{
	Name:    "meshseedcabinet",
	Summary: "Generate procedural apothecary, botanical, and general-store seed & herb specimen cabinet GLBs",
	Define:  msdcbDefine,
}

const (
	msdcbDefaultStyle = "apothecary"
	msdcbDefaultOpen  = 3
	msdcbDefaultSeed  = int64(1)
	msdcbMinWidth     = 0.4
	msdcbMaxWidth     = 5.0
	msdcbMinDepth     = 0.25
	msdcbMaxDepth     = 3.0
	msdcbMinHeight    = 0.5
	msdcbMaxHeight    = 4.5
	msdcbMinGrid      = 1
	msdcbMaxGrid      = 16
	msdcbCylSegs      = 14
)

type msdcbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Cols   int
	Rows   int
	Open   int
	Seed   int64
}

type msdcbResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Cols      int        `json:"cols"`
	Rows      int        `json:"rows"`
	Open      int        `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func msdcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		cols    int
		rows    int
		openCnt int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msdcbDefaultStyle, "cabinet `style`: apothecary, botanical, or generalstore")
	fs.Float64Var(&width, "width", 0, "cabinet `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "cabinet `height` in meters (0 uses style default)")
	fs.IntVar(&cols, "cols", 0, "drawer or bin `columns` (0 uses style default)")
	fs.IntVar(&rows, "rows", 0, "drawer `rows` (0 uses style default)")
	fs.IntVar(&openCnt, "open-drawers", msdcbDefaultOpen, "number of drawers pulled partly `open`")
	fs.Int64Var(&seed, "seed", msdcbDefaultSeed, "deterministic PRNG `seed` for drawer and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh seedcabinet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh seedcabinet needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !msdcbValidStyle(styleNorm) {
			return clikit.Usagef("-style must be apothecary, botanical, or generalstore, got %q", style)
		}

		if err := msdcbValidateDim("-width", width, msdcbMinWidth, msdcbMaxWidth); err != nil {
			return err
		}
		if err := msdcbValidateDim("-depth", depth, msdcbMinDepth, msdcbMaxDepth); err != nil {
			return err
		}
		if err := msdcbValidateDim("-height", height, msdcbMinHeight, msdcbMaxHeight); err != nil {
			return err
		}
		if cols < 0 || cols > msdcbMaxGrid {
			return clikit.Usagef("-cols must be 0 or in [%d, %d], got %d", msdcbMinGrid, msdcbMaxGrid, cols)
		}
		if rows < 0 || rows > msdcbMaxGrid {
			return clikit.Usagef("-rows must be 0 or in [%d, %d], got %d", msdcbMinGrid, msdcbMaxGrid, rows)
		}
		if openCnt < 0 {
			return clikit.Usagef("-open-drawers must be >= 0, got %d", openCnt)
		}

		opts := msdcbOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Cols:   cols,
			Rows:   rows,
			Open:   openCnt,
			Seed:   seed,
		}

		rep, err := msdcbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshseedcabinet"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, grid=%dx%d, open=%d, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Cols, doc.Rows, doc.Open,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msdcbValidStyle(s string) bool {
	switch s {
	case "apothecary", "botanical", "generalstore":
		return true
	default:
		return false
	}
}

func msdcbValidateDim(name string, v, lo, hi float64) error {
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

func msdcbResolveOptions(opts msdcbOptions) msdcbOptions {
	if opts.Style == "" {
		opts.Style = msdcbDefaultStyle
	}
	var defW, defD, defH float64
	var defC, defR int
	switch opts.Style {
	case "botanical":
		defW, defD, defH = 1.50, 0.62, 1.76
		defC, defR = 5, 4
	case "generalstore":
		defW, defD, defH = 1.40, 0.58, 1.58
		defC, defR = 5, 3
	default: // apothecary
		defW, defD, defH = 1.36, 0.48, 1.88
		defC, defR = 6, 7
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
	if opts.Cols <= 0 {
		opts.Cols = defC
	}
	if opts.Rows <= 0 {
		opts.Rows = defR
	}
	if opts.Open < 0 {
		opts.Open = 0
	}
	return opts
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type msdcbRNG struct {
	state uint64
}

func msdcbNewRNG(seed int64) *msdcbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msdcbRNG{state: s}
}

func (r *msdcbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msdcbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msdcbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *msdcbRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func msdcbCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func msdcbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msdcbCleanFloat(v[0]), msdcbCleanFloat(v[1]), msdcbCleanFloat(v[2])}
}

func msdcbRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func msdcbNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// -----------------------------------------------------------------------------
// Procedural Submesh Builder
// -----------------------------------------------------------------------------

type msdcbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *msdcbSubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *msdcbSubmesh) addVert(x, y, z float64, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	sm.normals = append(sm.normals, n)
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *msdcbSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *msdcbSubmesh) addQuad(a, b, c, d [3]float64, n math3d.Vec3, uLen, vLen float64) {
	i0 := sm.addVert(a[0], a[1], a[2], n, 0, 0)
	i1 := sm.addVert(b[0], b[1], b[2], n, uLen, 0)
	i2 := sm.addVert(c[0], c[1], c[2], n, uLen, vLen)
	i3 := sm.addVert(d[0], d[1], d[2], n, 0, vLen)
	sm.addTri(i0, i1, i2)
	sm.addTri(i0, i2, i3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (sm *msdcbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// addRotBox appends an oriented box centered at (cx, cy, cz) with size (sx, sy, sz) and Euler angles (rx, ry, rz).
func (sm *msdcbSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	xform := func(lx, ly, lz float64) [3]float64 {
		px, py, pz := msdcbRotateEuler(lx, ly, lz, rx, ry, rz)
		return [3]float64{cx + px, cy + py, cz + pz}
	}
	xnorm := func(nx, ny, nz float64) math3d.Vec3 {
		rxn, ryn, rzn := msdcbRotateEuler(nx, ny, nz, rx, ry, rz)
		return msdcbNormalize3(rxn, ryn, rzn)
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
func (sm *msdcbSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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

		n0 := msdcbNormalize3(c0*nr, ny, s0*nr)
		n1 := msdcbNormalize3(c1*nr, ny, s1*nr)

		// Outward winding around +Y: from a0 to a1 goes CW when viewed from +Y if using (cos, sin),
		// so to face outward, triangle order is (bot0, top0, top1) and (bot0, top1, bot1).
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
func (sm *msdcbSubmesh) addRotCylinder(cx, cy, cz, rBot, rTop, h, rx, ry, rz float64, segs int) {
	if h <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	hy := h * 0.5
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		px, py, pz := msdcbRotateEuler(lx, ly, lz, rx, ry, rz)
		return cx + px, cy + py, cz + pz
	}
	xnorm := func(nx, nyv, nz float64) math3d.Vec3 {
		px, py, pz := msdcbRotateEuler(nx, nyv, nz, rx, ry, rz)
		return msdcbNormalize3(px, py, pz)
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

// -----------------------------------------------------------------------------
// Material Parts & Palettes
// -----------------------------------------------------------------------------

type msdcbParts struct {
	carcass   *msdcbSubmesh
	trim      *msdcbSubmesh
	brass     *msdcbSubmesh
	iron      *msdcbSubmesh
	parchment *msdcbSubmesh
	glass     *msdcbSubmesh
	cork      *msdcbSubmesh
	botanical *msdcbSubmesh
}

func msdcbNewParts() *msdcbParts {
	return &msdcbParts{
		carcass:   &msdcbSubmesh{},
		trim:      &msdcbSubmesh{},
		brass:     &msdcbSubmesh{},
		iron:      &msdcbSubmesh{},
		parchment: &msdcbSubmesh{},
		glass:     &msdcbSubmesh{},
		cork:      &msdcbSubmesh{},
		botanical: &msdcbSubmesh{},
	}
}

func msdcbMaterialsForStyle(style string) map[string]scenemodel.Material {
	var carcassColor, trimColor math3d.Vec4
	var carcassRough, trimRough float32

	switch style {
	case "botanical":
		// Rich Victorian dark walnut and mahogany trim.
		carcassColor = math3d.Vec4{X: 0.31, Y: 0.19, Z: 0.11, W: 1.0}
		trimColor = math3d.Vec4{X: 0.21, Y: 0.12, Z: 0.07, W: 1.0}
		carcassRough = 0.48
		trimRough = 0.42
	case "generalstore":
		// Warm country honey pine carcass with heritage sage-green painted trim & header.
		carcassColor = math3d.Vec4{X: 0.58, Y: 0.41, Z: 0.23, W: 1.0}
		trimColor = math3d.Vec4{X: 0.18, Y: 0.30, Z: 0.21, W: 1.0}
		carcassRough = 0.62
		trimRough = 0.55
	default: // apothecary
		// Aged oak carcass with deep smoked-oak molding & inner drawer boxes.
		carcassColor = math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.16, W: 1.0}
		trimColor = math3d.Vec4{X: 0.27, Y: 0.17, Z: 0.10, W: 1.0}
		carcassRough = 0.56
		trimRough = 0.60
	}

	return map[string]scenemodel.Material{
		"wood_carcass": {
			Name:      "wood_carcass",
			BaseColor: carcassColor,
			Roughness: carcassRough,
			Metallic:  0.0,
		},
		"wood_trim": {
			Name:      "wood_trim",
			BaseColor: trimColor,
			Roughness: trimRough,
			Metallic:  0.0,
		},
		"brass": {
			Name:      "brass",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.24, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.88,
		},
		"iron": {
			Name:      "iron",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.17, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.82,
		},
		"parchment": {
			Name:      "parchment",
			BaseColor: math3d.Vec4{X: 0.89, Y: 0.84, Z: 0.72, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.0,
		},
		"glass": {
			Name:               "glass",
			BaseColor:          math3d.Vec4{X: 0.68, Y: 0.82, Z: 0.78, W: 0.36},
			Roughness:          0.08,
			Metallic:           0.05,
			Clearcoat:          0.90,
			ClearcoatRoughness: 0.05,
			AlphaMode:          render3d.AlphaBlend,
		},
		"cork": {
			Name:      "cork",
			BaseColor: math3d.Vec4{X: 0.66, Y: 0.50, Z: 0.33, W: 1.0},
			Roughness: 0.90,
			Metallic:  0.0,
		},
		"botanical": {
			Name:      "botanical",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.44, Z: 0.24, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.0,
		},
	}
}

// -----------------------------------------------------------------------------
// Reusable Furniture & Prop Components
// -----------------------------------------------------------------------------

// msdcbAddCornerBrackets adds dark wrought-iron L-brackets on the four front/back vertical corners at y.
func msdcbAddCornerBrackets(mp *msdcbParts, w, d, y, h, armLen, thick float64) {
	hw, hd := w*0.5, d*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// X-facing flange
			mp.iron.addBox(sx*(hw-armLen*0.5), y, sz*(hd+thick*0.5), armLen, h, thick)
			// Z-facing flange
			mp.iron.addBox(sx*(hw+thick*0.5), y, sz*(hd-armLen*0.5), thick, h, armLen)
		}
	}
}

// msdcbAddLabelFrame adds a brass index-card label holder with an ivory parchment card on the +Z face at zFace.
func msdcbAddLabelFrame(mp *msdcbParts, cx, cy, zFace, w, h float64) {
	frameT := math.Min(w, h) * 0.14
	if frameT < 0.003 {
		frameT = 0.003
	}
	if frameT > 0.009 {
		frameT = 0.009
	}
	depth := 0.004

	// Ivory parchment index card slightly recessed inside the brass frame.
	mp.parchment.addBox(cx, cy, zFace+depth*0.35, w-frameT*1.6, h-frameT*1.6, depth*0.6)

	// Four brass border strips.
	mp.brass.addBox(cx, cy+h*0.5-frameT*0.5, zFace+depth*0.5, w, frameT, depth)
	mp.brass.addBox(cx, cy-h*0.5+frameT*0.5, zFace+depth*0.5, w, frameT, depth)
	mp.brass.addBox(cx-w*0.5+frameT*0.5, cy, zFace+depth*0.5, frameT, h-frameT*2, depth)
	mp.brass.addBox(cx+w*0.5-frameT*0.5, cy, zFace+depth*0.5, frameT, h-frameT*2, depth)

	// Tiny brass side rivets.
	rivetR := frameT * 0.45
	mp.brass.addBox(cx-w*0.5-rivetR*0.6, cy, zFace+depth*0.4, rivetR*1.4, rivetR*1.4, depth*0.8)
	mp.brass.addBox(cx+w*0.5+rivetR*0.6, cy, zFace+depth*0.4, rivetR*1.4, rivetR*1.4, depth*0.8)
}

// msdcbAddCupPull adds a hooded brass apothecary cup-pull handle on the +Z face at zFace.
func msdcbAddCupPull(mp *msdcbParts, cx, cy, zFace, w, h, d float64) {
	// Mounting backplate flange.
	mp.brass.addBox(cx, cy+h*0.18, zFace+0.002, w*1.08, h*0.38, 0.004)
	// Angled hooded shell (top slope + curved lip).
	mp.brass.addRotBox(cx, cy+h*0.04, zFace+d*0.48, w*0.86, h*0.55, d*0.85, 0.42, 0, 0)
	// Lower horizontal finger-grip lip.
	mp.brass.addBox(cx, cy-h*0.26, zFace+d*0.72, w*0.82, h*0.20, d*0.34)
	// Side cheeks of the cup pull.
	mp.brass.addBox(cx-w*0.41, cy-h*0.04, zFace+d*0.45, w*0.08, h*0.54, d*0.76)
	mp.brass.addBox(cx+w*0.41, cy-h*0.04, zFace+d*0.45, w*0.08, h*0.54, d*0.76)
}

// msdcbAddSeedPacket adds a parchment seed packet envelope with a botanical graphic patch.
func msdcbAddSeedPacket(mp *msdcbParts, cx, cy, cz, w, h, t, rx, ry, rz float64) {
	mp.parchment.addRotBox(cx, cy, cz, w, h, t, rx, ry, rz)
	// Botanical illustration patch on the front face.
	offX, offY, offZ := msdcbRotateEuler(0, -h*0.04, t*0.55, rx, ry, rz)
	mp.botanical.addRotBox(cx+offX, cy+offY, cz+offZ, w*0.68, h*0.46, t*0.35, rx, ry, rz)
	// Folded top flap seam.
	fx, fy, fz := msdcbRotateEuler(0, h*0.38, t*0.42, rx, ry, rz)
	mp.cork.addRotBox(cx+fx, cy+fy, cz+fz, w*0.92, h*0.10, t*0.30, rx, ry, rz)
}

// msdcbAddSpecimenJar adds an apothecary glass specimen jar with cork stopper, dried herb fill, and parchment label.
func msdcbAddSpecimenJar(mp *msdcbParts, cx, yBase, cz, radius, height float64, rng *msdcbRNG) {
	bodyH := height * 0.68
	shoulderH := height * 0.14
	neckH := height * 0.12
	neckR := radius * 0.62
	corkH := height * 0.14
	corkR := neckR * 0.88

	// Main cylindrical glass body.
	mp.glass.addCylinder(cx, yBase, cz, radius, radius, bodyH, msdcbCylSegs, true, false)
	// Tapered glass shoulder.
	mp.glass.addCylinder(cx, yBase+bodyH, cz, radius, neckR, shoulderH, msdcbCylSegs, false, false)
	// Glass neck and lip ring.
	mp.glass.addCylinder(cx, yBase+bodyH+shoulderH, cz, neckR, neckR, neckH, msdcbCylSegs, false, true)
	mp.glass.addCylinder(cx, yBase+bodyH+shoulderH+neckH*0.72, cz, neckR*1.12, neckR*1.12, neckH*0.28, msdcbCylSegs, true, true)

	// Cork stopper protruding above neck.
	mp.cork.addCylinder(cx, yBase+bodyH+shoulderH+neckH*0.55, cz, corkR*0.92, corkR*1.04, corkH, 12, true, true)

	// Dried botanical fill visible inside jar.
	fillH := bodyH * rng.rangeF(0.42, 0.76)
	mp.botanical.addCylinder(cx, yBase+0.004, cz, radius*0.80, radius*0.76, fillH, 10, true, true)

	// Front ivory parchment label strip.
	labelW := radius * 1.15
	labelH := bodyH * 0.36
	mp.parchment.addBox(cx, yBase+bodyH*0.52, cz+radius+0.0015, labelW, labelH, 0.0025)
}

// msdcbAddHerbBundle adds a tied bundle of dried botanical herbs resting horizontally.
func msdcbAddHerbBundle(mp *msdcbParts, cx, cy, cz, radius, length, ry float64, rng *msdcbRNG) {
	// Clustered stems along local Y, rotated flat to X/Z.
	stems := 5
	for i := 0; i < stems; i++ {
		ang := 2 * math.Pi * float64(i) / float64(stems)
		offR := radius * 0.42
		ox := math.Cos(ang) * offR
		oz := math.Sin(ang) * offR
		rx := math.Pi * 0.5
		rz := ry + rng.rangeF(-0.10, 0.10)
		mp.botanical.addRotCylinder(cx+ox*0.4, cy+math.Abs(oz)*0.3, cz+oz*0.4, radius*0.32, radius*0.55, length, rx, 0, rz, 8)
	}
	// Twine wrap around the middle.
	mp.cork.addRotCylinder(cx, cy, cz, radius*0.96, radius*0.96, length*0.14, math.Pi*0.5, 0, ry, 10)
}

// msdcbAddBrassScoop adds a small brass seed/herb scoop resting at (cx, yBase, cz) rotated by ry.
func msdcbAddBrassScoop(mp *msdcbParts, cx, yBase, cz, scale, ry float64) {
	bowlL := 0.09 * scale
	bowlW := 0.048 * scale
	bowlH := 0.026 * scale
	handleL := 0.075 * scale

	// Scoop trough floor & walls.
	mp.brass.addRotBox(cx, yBase+bowlH*0.18, cz, bowlW, bowlH*0.24, bowlL, 0, ry, 0)
	lx, ly, lz := msdcbRotateEuler(-bowlW*0.45, bowlH*0.52, 0, 0, ry, 0)
	mp.brass.addRotBox(cx+lx, yBase+ly, cz+lz, bowlW*0.12, bowlH*0.72, bowlL, 0, ry, 0)
	rxp, ryp, rzp := msdcbRotateEuler(bowlW*0.45, bowlH*0.52, 0, 0, ry, 0)
	mp.brass.addRotBox(cx+rxp, yBase+ryp, cz+rzp, bowlW*0.12, bowlH*0.72, bowlL, 0, ry, 0)
	bx, by, bz := msdcbRotateEuler(0, bowlH*0.52, -bowlL*0.46, 0, ry, 0)
	mp.brass.addRotBox(cx+bx, yBase+by, cz+bz, bowlW, bowlH*0.72, bowlW*0.12, 0, ry, 0)

	// Cylindrical handle extending behind the scoop.
	hx, hy, hz := msdcbRotateEuler(0, bowlH*0.55, -bowlL*0.5-handleL*0.46, 0, ry, 0)
	mp.brass.addRotCylinder(cx+hx, yBase+hy, cz+hz, 0.008*scale, 0.006*scale, handleL, math.Pi*0.5, ry, 0, 10)
}

// msdcbAddDrawer builds one drawer cell; if pullDist > 0 it builds the full recessed wooden box and botanical contents.
func msdcbAddDrawer(mp *msdcbParts, cx, cy, zFront, cellW, cellH, boxDepth, pullDist float64, rng *msdcbRNG) {
	gap := math.Min(cellW, cellH) * 0.035
	if gap < 0.003 {
		gap = 0.003
	}
	if gap > 0.008 {
		gap = 0.008
	}
	frontW := cellW - gap*2
	frontH := cellH - gap*2
	frontT := 0.018

	zFace := zFront + pullDist

	// Main drawer front face & subtle raised bevel panel.
	mp.carcass.addBox(cx, cy, zFace-frontT*0.5, frontW, frontH, frontT)
	bevelInset := math.Min(frontW, frontH) * 0.08
	if frontW-bevelInset*2 > 0.03 && frontH-bevelInset*2 > 0.03 {
		mp.carcass.addBox(cx, cy, zFace+0.002, frontW-bevelInset*2, frontH-bevelInset*2, 0.004)
	}

	// Brass label holder + ivory parchment card on upper half, brass cup pull on lower half.
	labelW := math.Min(frontW*0.58, 0.11)
	labelH := math.Min(frontH*0.30, 0.044)
	if labelW > 0.025 && labelH > 0.014 {
		msdcbAddLabelFrame(mp, cx, cy+frontH*0.21, zFace+0.004, labelW, labelH)
	}

	pullW := math.Min(frontW*0.46, 0.085)
	pullH := math.Min(frontH*0.24, 0.034)
	pullD := math.Min(pullH*0.65, 0.022)
	if pullW > 0.02 && pullH > 0.012 {
		msdcbAddCupPull(mp, cx, cy-frontH*0.18, zFace+0.004, pullW, pullH, pullD)
	}

	if pullDist <= 0.005 {
		return
	}

	// Build recessed open drawer box behind the drawer front.
	wallT := 0.010
	boxW := frontW - 0.010
	boxH := frontH * 0.78
	boxD := math.Min(boxDepth, pullDist+0.14)
	if boxD < 0.08 {
		boxD = 0.08
	}
	boxCy := cy - (frontH-boxH)*0.45
	boxCz := zFace - frontT - boxD*0.5

	// Bottom floor.
	mp.trim.addBox(cx, boxCy-boxH*0.5+wallT*0.5, boxCz, boxW, wallT, boxD)
	// Left & right side walls.
	mp.trim.addBox(cx-boxW*0.5+wallT*0.5, boxCy, boxCz, wallT, boxH, boxD)
	mp.trim.addBox(cx+boxW*0.5-wallT*0.5, boxCy, boxCz, wallT, boxH, boxD)
	// Back wall.
	mp.trim.addBox(cx, boxCy, boxCz-boxD*0.5+wallT*0.5, boxW-wallT*2, boxH, wallT)

	// Populate the exposed portion of the open drawer with seed packets and dried botanicals.
	floorY := boxCy - boxH*0.5 + wallT
	innerW := boxW - wallT*2.4
	if innerW < 0.03 {
		return
	}

	pktW := math.Min(innerW*0.46, 0.075)
	pktH := math.Min(boxH*0.88, 0.095)
	pktT := 0.006
	numPkts := 2 + rng.intN(2)
	for i := 0; i < numPkts; i++ {
		frac := 0.0
		if numPkts > 1 {
			frac = float64(i)/float64(numPkts-1) - 0.5
		}
		px := cx + frac*(innerW-pktW)*0.65
		pz := zFace - frontT - 0.022 - float64(i)*0.018
		if pz < zFront-0.02 {
			continue
		}
		py := floorY + pktH*0.46
		msdcbAddSeedPacket(mp, px, py, pz, pktW, pktH, pktT, -0.28, rng.rangeF(-0.18, 0.18), rng.rangeF(-0.08, 0.08))
	}

	// Dried herb tuft peeking inside the drawer.
	herbR := math.Min(innerW*0.24, 0.028)
	herbH := math.Min(boxH*0.55, 0.045)
	mp.botanical.addCylinder(cx+rng.rangeF(-innerW*0.22, innerW*0.22), floorY, zFace-frontT-0.03, herbR, herbR*0.75, herbH, 8, true, true)
}

// msdcbSelectOpenDrawers deterministically selects `count` unique drawer indices out of `total`.
func msdcbSelectOpenDrawers(total, count int, rng *msdcbRNG) map[int]float64 {
	res := make(map[int]float64)
	if total <= 0 || count <= 0 {
		return res
	}
	if count > total {
		count = total
	}
	perm := make([]int, total)
	for i := 0; i < total; i++ {
		perm[i] = i
	}
	for i := total - 1; i > 0; i-- {
		j := rng.intN(i + 1)
		perm[i], perm[j] = perm[j], perm[i]
	}
	for i := 0; i < count; i++ {
		res[perm[i]] = rng.rangeF(0.075, 0.165)
	}
	return res
}

// msdcbAddCrownMolding adds a carved multi-step overhanging cornice at the top of a cabinet.
func msdcbAddCrownMolding(mp *msdcbParts, w, d, yStart, crownH float64) {
	tier1H := crownH * 0.30
	tier2H := crownH * 0.32
	tier3H := crownH * 0.38

	// Lower trim fillet.
	mp.trim.addBox(0, yStart+tier1H*0.5, 0, w+0.028, tier1H, d+0.024)
	// Middle cove band.
	mp.carcass.addBox(0, yStart+tier1H+tier2H*0.5, 0.008, w+0.056, tier2H, d+0.048)
	// Top overhanging cornice cap.
	mp.trim.addBox(0, yStart+tier1H+tier2H+tier3H*0.5, 0.014, w+0.088, tier3H, d+0.072)
}

// msdcbAddSidePanels adds decorative recessed side moldings to the left and right walls.
func msdcbAddSidePanels(mp *msdcbParts, w, d, y0, y1 float64) {
	h := y1 - y0
	if h < 0.20 || d < 0.20 {
		return
	}
	hw := w * 0.5
	cy := (y0 + y1) * 0.5
	panelD := d * 0.72
	panelH := h * 0.80
	railT := 0.022
	protrude := 0.008

	for _, sx := range []float64{-1, 1} {
		x := sx * (hw + protrude*0.5)
		// Top & bottom rails of side frame.
		mp.trim.addBox(x, cy+panelH*0.5, 0, protrude, railT, panelD)
		mp.trim.addBox(x, cy-panelH*0.5, 0, protrude, railT, panelD)
		// Front & back stiles of side frame.
		mp.trim.addBox(x, cy, panelD*0.5-railT*0.5, protrude, panelH, railT)
		mp.trim.addBox(x, cy, -panelD*0.5+railT*0.5, protrude, panelH, railT)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Apothecary Tall Multi-Drawer Chest
// -----------------------------------------------------------------------------

func msdcbBuildApothecary(mp *msdcbParts, opts msdcbOptions, rng *msdcbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	cols, rows := opts.Cols, opts.Rows

	plinthH := math.Min(h*0.08, 0.14)
	crownH := math.Min(h*0.065, 0.12)
	bodyY0 := plinthH
	bodyY1 := h - crownH
	bodyH := bodyY1 - bodyY0

	// Grounded stepped plinth base with bracket feet & front toe-kick.
	footH := plinthH * 0.35
	mp.trim.addBox(0, plinthH*0.5+footH*0.35, -0.01, w-0.02, plinthH-footH*0.7, d-0.02)
	// Four corner feet grounded at y = 0.
	footW := math.Min(w*0.12, 0.12)
	footD := math.Min(d*0.22, 0.10)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.trim.addBox(sx*(w*0.5-footW*0.5), plinthH*0.5, sz*(d*0.5-footD*0.5), footW, plinthH, footD)
		}
	}
	// Plinth upper molding lip.
	mp.carcass.addBox(0, plinthH-0.012, 0.008, w+0.032, 0.024, d+0.024)

	// Main carcass shell: left wall, right wall, back panel, top & bottom decks.
	wallT := 0.032
	backT := 0.020
	mp.carcass.addBox(-w*0.5+wallT*0.5, (bodyY0+bodyY1)*0.5, 0, wallT, bodyH, d)
	mp.carcass.addBox(w*0.5-wallT*0.5, (bodyY0+bodyY1)*0.5, 0, wallT, bodyH, d)
	mp.carcass.addBox(0, (bodyY0+bodyY1)*0.5, -d*0.5+backT*0.5, w-wallT*2, bodyH, backT)
	mp.carcass.addBox(0, bodyY0+wallT*0.5, 0, w-wallT*2, wallT, d)
	mp.carcass.addBox(0, bodyY1-wallT*0.5, 0, w-wallT*2, wallT, d)

	// Side recessed panel trim & iron corner brackets.
	msdcbAddSidePanels(mp, w, d, bodyY0+0.04, bodyY1-0.04)
	msdcbAddCornerBrackets(mp, w, d, bodyY0+0.06, 0.055, 0.065, 0.006)
	msdcbAddCornerBrackets(mp, w, d, bodyY1-0.06, 0.055, 0.065, 0.006)

	// Internal pigeonhole grid dividers.
	innerW := w - wallT*2
	innerH := bodyH - wallT*2
	divT := 0.012
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)

	for c := 1; c < cols; c++ {
		x := -innerW*0.5 + float64(c)*cellW
		mp.trim.addBox(x, (bodyY0+bodyY1)*0.5, -0.01, divT, innerH, d-backT-0.02)
	}
	for r := 1; r < rows; r++ {
		y := bodyY0 + wallT + float64(r)*cellH
		mp.trim.addBox(0, y, -0.01, innerW, divT, d-backT-0.02)
	}

	// Populate cols x rows apothecary drawers.
	totalDrawers := cols * rows
	openMap := msdcbSelectOpenDrawers(totalDrawers, opts.Open, rng)
	zFront := d * 0.5
	boxDepth := d - backT - 0.04

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := bodyY0 + wallT + (float64(r)+0.5)*cellH
			pull := openMap[idx]
			msdcbAddDrawer(mp, cx, cy, zFront, cellW-divT*0.8, cellH-divT*0.8, boxDepth, pull, rng)
		}
	}

	// Carved crown molding.
	msdcbAddCrownMolding(mp, w, d, bodyY1, crownH)

	// Top surface props: apothecary glass specimen jars, dried herb bundle, and brass scoop.
	topY := h
	jarCount := 3 + rng.intN(3)
	for i := 0; i < jarCount; i++ {
		frac := (float64(i) + 0.5) / float64(jarCount)
		jx := -w*0.38 + frac*w*0.76 + rng.rangeF(-0.03, 0.03)
		jz := rng.rangeF(-d*0.18, d*0.16)
		jr := rng.rangeF(0.034, 0.056)
		jh := rng.rangeF(0.11, 0.21)
		msdcbAddSpecimenJar(mp, jx, topY, jz, jr, jh, rng)
	}
	// Tied herb bundle resting near the right top corner.
	msdcbAddHerbBundle(mp, w*0.26, topY+0.024, d*0.14, 0.024, 0.22, rng.rangeF(-0.35, 0.35), rng)
	// Small brass scoop resting near the left front top.
	msdcbAddBrassScoop(mp, -w*0.28, topY, d*0.16, 1.0, rng.rangeF(-0.5, 0.5))
}

// -----------------------------------------------------------------------------
// Style 2: Botanical Museum Herbarium & Seed-Catalog Chest
// -----------------------------------------------------------------------------

func msdcbBuildBotanical(mp *msdcbParts, opts msdcbOptions, rng *msdcbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	cols, rows := opts.Cols, opts.Rows

	plinthH := math.Min(h*0.07, 0.12)
	lowerH := h * 0.36
	deskY := plinthH + lowerH
	ledgeH := math.Min(h*0.09, 0.15)
	crownH := math.Min(h*0.07, 0.12)
	upperY0 := deskY + ledgeH*0.25
	upperY1 := h - crownH
	upperH := upperY1 - upperY0

	// Grounded plinth & turned/tapered Victorian corner feet.
	footW := math.Min(w*0.10, 0.11)
	footD := math.Min(d*0.18, 0.10)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.trim.addBox(sx*(w*0.5-footW*0.5), plinthH*0.5, sz*(d*0.5-footD*0.5), footW, plinthH, footD)
		}
	}
	mp.trim.addBox(0, plinthH*0.62, -0.01, w-0.02, plinthH*0.76, d-0.02)

	// Lower folio cupboard carcass.
	wallT := 0.032
	backT := 0.020
	lowerCy := plinthH + lowerH*0.5
	mp.carcass.addBox(0, lowerCy, -0.01, w, lowerH, d-0.02)
	msdcbAddSidePanels(mp, w, d-0.02, plinthH+0.03, deskY-0.03)
	msdcbAddCornerBrackets(mp, w, d-0.02, plinthH+0.05, 0.05, 0.06, 0.006)

	// Double folio cupboard doors on the front (+Z).
	doorGap := 0.008
	doorW := (w - wallT*2 - doorGap) * 0.5
	doorH := lowerH - 0.04
	doorZ := d*0.5 - 0.01
	for _, sx := range []float64{-1, 1} {
		dx := sx * (doorW*0.5 + doorGap*0.5)
		mp.carcass.addBox(dx, lowerCy, doorZ, doorW, doorH, 0.022)
		// Recessed inner panel molding.
		mp.trim.addBox(dx, lowerCy, doorZ+0.012, doorW*0.74, doorH*0.76, 0.006)
		// Brass escutcheon & knob near center seam.
		kx := sx * (doorGap*0.5 + 0.042)
		mp.brass.addBox(kx, lowerCy+0.02, doorZ+0.014, 0.022, 0.065, 0.004)
		mp.brass.addRotCylinder(kx, lowerCy+0.02, doorZ+0.028, 0.013, 0.010, 0.024, math.Pi*0.5, 0, 0, 10)
		// Iron strap hinges on outer edges.
		hx := sx * (w*0.5 - wallT - 0.025)
		mp.iron.addBox(hx, lowerCy+doorH*0.32, doorZ+0.013, 0.055, 0.018, 0.005)
		mp.iron.addBox(hx, lowerCy-doorH*0.32, doorZ+0.013, 0.055, 0.018, 0.005)
	}
	// Vertical center astragal trim strip.
	mp.trim.addBox(0, lowerCy, doorZ+0.011, 0.018, doorH, 0.008)

	// Slanted writing & sorting ledge protruding forward (+Z).
	ledgeOverhang := 0.10
	ledgeD := d + ledgeOverhang
	ledgeCz := ledgeOverhang * 0.5
	mp.trim.addBox(0, deskY+0.018, ledgeCz, w+0.04, 0.036, ledgeD)

	// Slanted sorting deck on the front half of the desk.
	upperD := d * 0.66
	upperCz := -d*0.5 + upperD*0.5
	frontDeckD := (ledgeCz + ledgeD*0.5) - (upperCz + upperD*0.5)
	frontDeckCz := (upperCz + upperD*0.5) + frontDeckD*0.5
	slopeAngle := 0.14
	mp.carcass.addRotBox(0, deskY+0.048, frontDeckCz, w-0.02, 0.022, frontDeckD*0.92, slopeAngle, 0, 0)
	// Brass lip rail along front edge to keep catalog sheets from sliding off.
	mp.brass.addBox(0, deskY+0.048, ledgeCz+ledgeD*0.5-0.016, w-0.04, 0.016, 0.010)

	// Open parchment botanical catalog ledger sheet & brass scoop on the sorting ledge.
	mp.parchment.addRotBox(-w*0.14, deskY+0.064, frontDeckCz+0.01, math.Min(w*0.28, 0.34), 0.006, math.Min(frontDeckD*0.62, 0.22), slopeAngle, 0.06, 0)
	mp.botanical.addRotBox(-w*0.14, deskY+0.069, frontDeckCz+0.01, math.Min(w*0.14, 0.16), 0.003, math.Min(frontDeckD*0.38, 0.12), slopeAngle, 0.06, 0)
	msdcbAddBrassScoop(mp, w*0.24, deskY+0.038, frontDeckCz+0.02, 1.05, -0.45)

	// Upper specimen & seed-catalog chest.
	mp.carcass.addBox(-w*0.5+wallT*0.5, (upperY0+upperY1)*0.5, upperCz, wallT, upperH, upperD)
	mp.carcass.addBox(w*0.5-wallT*0.5, (upperY0+upperY1)*0.5, upperCz, wallT, upperH, upperD)
	mp.carcass.addBox(0, (upperY0+upperY1)*0.5, upperCz-upperD*0.5+backT*0.5, w-wallT*2, upperH, backT)
	mp.carcass.addBox(0, upperY0+wallT*0.5, upperCz, w-wallT*2, wallT, upperD)
	mp.carcass.addBox(0, upperY1-wallT*0.5, upperCz, w-wallT*2, wallT, upperD)

	// Upper drawer grid dividers & drawers.
	innerW := w - wallT*2
	innerH := upperH - wallT*2
	divT := 0.012
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)

	for c := 1; c < cols; c++ {
		x := -innerW*0.5 + float64(c)*cellW
		mp.trim.addBox(x, (upperY0+upperY1)*0.5, upperCz, divT, innerH, upperD-backT-0.02)
	}
	for r := 1; r < rows; r++ {
		y := upperY0 + wallT + float64(r)*cellH
		mp.trim.addBox(0, y, upperCz, innerW, divT, upperD-backT-0.02)
	}

	totalDrawers := cols * rows
	openMap := msdcbSelectOpenDrawers(totalDrawers, opts.Open, rng)
	zFront := upperCz + upperD*0.5
	boxDepth := upperD - backT - 0.03

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := upperY0 + wallT + (float64(r)+0.5)*cellH
			msdcbAddDrawer(mp, cx, cy, zFront, cellW-divT*0.8, cellH-divT*0.8, boxDepth, openMap[idx], rng)
		}
	}

	// Crown molding & central museum pediment crest.
	tier1H := crownH * 0.35
	tier2H := crownH * 0.45
	mp.trim.addBox(0, upperY1+tier1H*0.5, upperCz, w+0.03, tier1H, upperD+0.03)
	mp.carcass.addBox(0, upperY1+tier1H+tier2H*0.5, upperCz+0.01, w+0.07, tier2H, upperD+0.06)
	// Stepped central pediment plaque with brass emblem.
	pedH := crownH * 0.65
	pedY := upperY1 + tier1H + tier2H + pedH*0.5
	mp.trim.addBox(0, pedY, upperCz+0.01, w*0.36, pedH, 0.045)
	mp.brass.addBox(0, pedY, upperCz+0.036, w*0.18, pedH*0.48, 0.008)

	// Specimen glass jars flanking the top pediment.
	topY := upperY1 + tier1H + tier2H
	for _, sx := range []float64{-1, 1} {
		msdcbAddSpecimenJar(mp, sx*w*0.34, topY, upperCz+0.02, 0.046, 0.17, rng)
		msdcbAddSpecimenJar(mp, sx*w*0.24, topY, upperCz-0.02, 0.036, 0.13, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 3: General-Store Country Seed-Merchant Counter Rack
// -----------------------------------------------------------------------------

func msdcbBuildGeneralStore(mp *msdcbParts, opts msdcbOptions, rng *msdcbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	cols, rows := opts.Cols, opts.Rows

	plinthH := math.Min(h*0.07, 0.10)
	counterH := h * 0.42
	counterTopY := plinthH + counterH
	rackH := h * 0.35
	headerY0 := counterTopY + rackH
	headerH := h - headerY0

	// Grounded plinth & country bracket base.
	mp.trim.addBox(0, plinthH*0.5, -0.005, w-0.01, plinthH, d-0.01)

	// Lower storage counter carcass.
	wallT := 0.030
	backT := 0.020
	counterCy := plinthH + counterH*0.5
	mp.carcass.addBox(-w*0.5+wallT*0.5, counterCy, 0, wallT, counterH, d)
	mp.carcass.addBox(w*0.5-wallT*0.5, counterCy, 0, wallT, counterH, d)
	mp.carcass.addBox(0, counterCy, -d*0.5+backT*0.5, w-wallT*2, counterH, backT)
	mp.carcass.addBox(0, plinthH+wallT*0.5, 0, w-wallT*2, wallT, d)
	// Overhanging counter deck.
	mp.trim.addBox(0, counterTopY-0.014, 0.02, w+0.04, 0.028, d+0.05)

	msdcbAddSidePanels(mp, w, d, plinthH+0.03, counterTopY-0.04)
	msdcbAddCornerBrackets(mp, w, d, plinthH+0.05, 0.05, 0.06, 0.006)

	// Lower bulk-seed storage drawers (cols x rows).
	innerW := w - wallT*2
	innerH := counterH - wallT*2 - 0.014
	divT := 0.012
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)

	for c := 1; c < cols; c++ {
		x := -innerW*0.5 + float64(c)*cellW
		mp.trim.addBox(x, counterCy-0.007, -0.01, divT, innerH, d-backT-0.02)
	}
	for r := 1; r < rows; r++ {
		y := plinthH + wallT + float64(r)*cellH
		mp.trim.addBox(0, y, -0.01, innerW, divT, d-backT-0.02)
	}

	totalDrawers := cols * rows
	openMap := msdcbSelectOpenDrawers(totalDrawers, opts.Open, rng)
	zFront := d * 0.5
	boxDepth := d - backT - 0.03

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := plinthH + wallT + (float64(r)+0.5)*cellH
			msdcbAddDrawer(mp, cx, cy, zFront, cellW-divT*0.8, cellH-divT*0.8, boxDepth, openMap[idx], rng)
		}
	}

	// Stepped tilted seed-packet display rack (3 stepped tiers rising toward back).
	tiers := 3
	rackSideH := rackH
	// Tapered/stepped wooden side cheeks & back panel of display rack.
	mp.carcass.addBox(0, counterTopY+rackSideH*0.5, -d*0.5+backT*0.5, w, rackSideH, backT)
	for _, sx := range []float64{-1, 1} {
		mp.carcass.addBox(sx*(w*0.5-wallT*0.5), counterTopY+rackSideH*0.5, -d*0.12, wallT, rackSideH, d*0.76)
	}

	binW := innerW / float64(cols)
	tierD := (d * 0.72) / float64(tiers)
	tierRise := (rackH * 0.78) / float64(tiers)

	for t := 0; t < tiers; t++ {
		// Tier 0 is front-most & lowest; tier 2 is back-most & highest.
		tz := d*0.24 - float64(t)*tierD
		ty := counterTopY + 0.03 + float64(t)*tierRise

		// Angled bin shelf floor & front lip rail.
		mp.carcass.addRotBox(0, ty, tz, innerW, 0.016, tierD*0.96, 0.22, 0, 0)
		mp.trim.addBox(0, ty+0.024, tz+tierD*0.44, innerW, 0.044, 0.012)
		// Brass price/seed-name strip along the front lip of each tier.
		mp.brass.addBox(0, ty+0.024, tz+tierD*0.44+0.008, innerW*0.96, 0.016, 0.004)

		// Column dividers between seed-packet bins.
		for c := 1; c < cols; c++ {
			x := -innerW*0.5 + float64(c)*binW
			mp.carcass.addBox(x, ty+0.055, tz, 0.010, 0.11, tierD*0.92)
		}

		// Fanned seed packets standing inside each compartment.
		pktW := math.Min(binW*0.68, 0.11)
		pktH := math.Min(tierRise*1.05, 0.14)
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*binW
			for p := 0; p < 3; p++ {
				pz := tz + tierD*0.22 - float64(p)*0.026
				py := ty + 0.015 + pktH*0.48
				msdcbAddSeedPacket(mp, cx+rng.rangeF(-0.008, 0.008), py, pz, pktW, pktH, 0.007, -0.24, rng.rangeF(-0.08, 0.08), rng.rangeF(-0.05, 0.05))
			}
		}
	}

	// Two brass scoops & a small specimen jar on the front counter ledge.
	msdcbAddBrassScoop(mp, -w*0.30, counterTopY, d*0.44, 1.0, 0.35)
	msdcbAddBrassScoop(mp, w*0.26, counterTopY, d*0.44, 0.95, -0.40)
	msdcbAddSpecimenJar(mp, w*0.40, counterTopY, d*0.40, 0.036, 0.11, rng)

	// Painted vintage merchant header sign board at top.
	signZ := -d*0.5 + 0.04
	postW := 0.042
	for _, sx := range []float64{-1, 1} {
		mp.carcass.addBox(sx*(w*0.5-postW*0.5), headerY0+headerH*0.5, signZ, postW, headerH, 0.044)
		// Finial cap on each side post.
		mp.brass.addCylinder(sx*(w*0.5-postW*0.5), headerY0+headerH, signZ, 0.018, 0.006, 0.036, 10, true, true)
	}
	// Painted sign board frame + parchment center plaque + iron brackets.
	signBoardH := headerH * 0.78
	signCy := headerY0 + headerH*0.52
	mp.trim.addBox(0, signCy, signZ, w-postW*1.6, signBoardH, 0.028)
	mp.parchment.addBox(0, signCy, signZ+0.016, (w-postW*2)*0.84, signBoardH*0.64, 0.006)
	// Brass decorative corner medallions on sign board.
	for _, sx := range []float64{-1, 1} {
		mp.brass.addBox(sx*(w*0.5-postW-0.04), signCy, signZ+0.018, 0.028, 0.028, 0.006)
	}
	// Top cornice rail over sign board.
	mp.carcass.addBox(0, headerY0+headerH-0.014, signZ+0.006, w+0.04, 0.028, 0.068)
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func msdcbBuildScene(opts msdcbOptions) (*scenemodel.Built, msdcbResult, error) {
	opts = msdcbResolveOptions(opts)
	rng := msdcbNewRNG(opts.Seed)
	mp := msdcbNewParts()

	switch opts.Style {
	case "apothecary":
		msdcbBuildApothecary(mp, opts, rng)
	case "botanical":
		msdcbBuildBotanical(mp, opts, rng)
	case "generalstore":
		msdcbBuildGeneralStore(mp, opts, rng)
	default:
		return nil, msdcbResult{}, fmt.Errorf("gen mesh seedcabinet: unsupported style %q", opts.Style)
	}

	mats := msdcbMaterialsForStyle(opts.Style)
	entries := []struct {
		name string
		sm   *msdcbSubmesh
	}{
		{"wood_carcass", mp.carcass},
		{"wood_trim", mp.trim},
		{"brass", mp.brass},
		{"iron", mp.iron},
		{"parchment", mp.parchment},
		{"glass", mp.glass},
		{"cork", mp.cork},
		{"botanical", mp.botanical},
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
				Indices:   e.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[e.name],
		})
		matNames = append(matNames, e.name)
	}

	root := scene3d.NewNode("main")
	objName := "seedcabinet_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, msdcbResult{}, fmt.Errorf("gen mesh seedcabinet: build scene graph: %w", err)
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

	openActual := opts.Open
	if maxD := opts.Cols * opts.Rows; openActual > maxD {
		openActual = maxD
	}

	rep := msdcbResult{
		Style:     opts.Style,
		Width:     msdcbCleanFloat(opts.Width),
		Depth:     msdcbCleanFloat(opts.Depth),
		Height:    msdcbCleanFloat(opts.Height),
		Cols:      opts.Cols,
		Rows:      opts.Rows,
		Open:      openActual,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msdcbCleanVec3(bMin),
		BoundsMax: msdcbCleanVec3(bMax),
	}
	return built, rep, nil
}

func msdcbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshseedcabinet-*.tmp")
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

func msdcbWriteGLB(outPath string, opts msdcbOptions) (msdcbResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return msdcbResult{}, errors.New("gen mesh seedcabinet: output path is required")
	}
	built, rep, err := msdcbBuildScene(opts)
	if err != nil {
		return msdcbResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msdcbResult{}, fmt.Errorf("gen mesh seedcabinet: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msdcbResult{}, fmt.Errorf("gen mesh seedcabinet: mkdir: %w", err)
	}
	if err := msdcbWriteFileAtomic(outPath, glbBytes); err != nil {
		return msdcbResult{}, fmt.Errorf("gen mesh seedcabinet: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
