package meshme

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

var MeshmedcabinetCommand = &clikit.Command{
	Name:    "meshmedcabinet",
	Summary: "Generate procedural first-aid, sci-fi bio-gel, and vintage hospital medical cabinet GLBs",
	Define:  mmdcbDefine,
}

const (
	mmdcbDefaultStyle = "firstaid"
	mmdcbDefaultOpen  = 0.45
	mmdcbDefaultLit   = true
	mmdcbDefaultSeed  = int64(1)
	mmdcbMinWidth     = 0.30
	mmdcbMaxWidth     = 3.00
	mmdcbMinDepth     = 0.14
	mmdcbMaxDepth     = 1.50
	mmdcbMinHeight    = 0.35
	mmdcbMaxHeight    = 3.00
	mmdcbCylSegs      = 16
)

type mmdcbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mmdcbResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mmdcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openVal float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmdcbDefaultStyle, "cabinet `style`: firstaid, scifi, or vintage")
	fs.Float64Var(&width, "width", 0, "cabinet `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "cabinet `height` in meters (0 uses style default)")
	fs.Float64Var(&openVal, "open", mmdcbDefaultOpen, "hinged door `opening` fraction in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", mmdcbDefaultLit, "enable glowing status cross, bio-gel light, or diagnostic screen")
	fs.Int64Var(&seed, "seed", mmdcbDefaultSeed, "deterministic PRNG `seed` for interior supply placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh medcabinet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh medcabinet needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mmdcbValidStyle(styleNorm) {
			return clikit.Usagef("-style must be firstaid, scifi, or vintage, got %q", style)
		}

		if err := mmdcbValidateDim("-width", width, mmdcbMinWidth, mmdcbMaxWidth); err != nil {
			return err
		}
		if err := mmdcbValidateDim("-depth", depth, mmdcbMinDepth, mmdcbMaxDepth); err != nil {
			return err
		}
		if err := mmdcbValidateDim("-height", height, mmdcbMinHeight, mmdcbMaxHeight); err != nil {
			return err
		}
		if math.IsNaN(openVal) || math.IsInf(openVal, 0) || openVal < 0.0 || openVal > 1.0 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", openVal)
		}

		opts := mmdcbOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openVal,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mmdcbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshmedcabinet"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Open, doc.Lit,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmdcbValidStyle(s string) bool {
	switch s {
	case "firstaid", "scifi", "vintage":
		return true
	default:
		return false
	}
}

func mmdcbValidateDim(name string, v, lo, hi float64) error {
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

func mmdcbResolveOptions(opts mmdcbOptions) mmdcbOptions {
	if opts.Style == "" {
		opts.Style = mmdcbDefaultStyle
	}
	var defW, defD, defH float64
	switch opts.Style {
	case "scifi":
		defW, defD, defH = 0.76, 0.30, 1.05
	case "vintage":
		defW, defD, defH = 0.72, 0.36, 1.48
	default: // firstaid
		defW, defD, defH = 0.62, 0.24, 0.78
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
	if opts.Open < 0 {
		opts.Open = 0
	}
	if opts.Open > 1 {
		opts.Open = 1
	}
	return opts
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type mmdcbRNG struct {
	state uint64
}

func mmdcbNewRNG(seed int64) *mmdcbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmdcbRNG{state: s}
}

func (r *mmdcbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmdcbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmdcbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func mmdcbCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mmdcbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmdcbCleanFloat(v[0]), mmdcbCleanFloat(v[1]), mmdcbCleanFloat(v[2])}
}

func mmdcbVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mmdcbNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mmdcbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mmdcbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mmdcbRotateEuler(p math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	return mmdcbVec3(x, y, z)
}

func mmdcbHingeTransform(pivotX, pivotZ, angleY, lx, ly, lz float64) math3d.Vec3 {
	c, s := math.Cos(angleY), math.Sin(angleY)
	wx := pivotX + lx*c - lz*s
	wz := pivotZ + lx*s + lz*c
	return mmdcbVec3(wx, ly, wz)
}

// -----------------------------------------------------------------------------
// Submesh Builder & Primitives
// -----------------------------------------------------------------------------

type mmdcbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mmdcbSubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *mmdcbSubmesh) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p)
	sm.normals = append(sm.normals, mmdcbNormalize(n))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (sm *mmdcbSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mmdcbSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, uScale, vScale float32) {
	n := mmdcbNormalize(mmdcbCross(mmdcbSub(p1, p0), mmdcbSub(p2, p0)))
	i0 := sm.addVert(p0, n, 0, 0)
	i1 := sm.addVert(p1, n, uScale, 0)
	i2 := sm.addVert(p2, n, uScale, vScale)
	i3 := sm.addVert(p3, n, 0, vScale)
	sm.addTri(i0, i1, i2)
	sm.addTri(i0, i2, i3)
}

func (sm *mmdcbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	p000 := mmdcbVec3(x0, y0, z0)
	p100 := mmdcbVec3(x1, y0, z0)
	p110 := mmdcbVec3(x1, y1, z0)
	p010 := mmdcbVec3(x0, y1, z0)
	p001 := mmdcbVec3(x0, y0, z1)
	p101 := mmdcbVec3(x1, y0, z1)
	p111 := mmdcbVec3(x1, y1, z1)
	p011 := mmdcbVec3(x0, y1, z1)

	us, vs, ds := float32(sx), float32(sy), float32(sz)
	// +Z front
	sm.addQuad(p001, p101, p111, p011, us, vs)
	// -Z back
	sm.addQuad(p100, p000, p010, p110, us, vs)
	// +X right
	sm.addQuad(p101, p100, p110, p111, ds, vs)
	// -X left
	sm.addQuad(p000, p001, p011, p010, ds, vs)
	// +Y top
	sm.addQuad(p011, p111, p110, p010, us, ds)
	// -Y bottom
	sm.addQuad(p000, p100, p101, p001, us, ds)
}

func (sm *mmdcbSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		r := mmdcbRotateEuler(mmdcbVec3(lx, ly, lz), rx, ry, rz)
		return math3d.Vec3{X: r.X + float32(cx), Y: r.Y + float32(cy), Z: r.Z + float32(cz)}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	us, vs, ds := float32(sx), float32(sy), float32(sz)
	sm.addQuad(p001, p101, p111, p011, us, vs)
	sm.addQuad(p100, p000, p010, p110, us, vs)
	sm.addQuad(p101, p100, p110, p111, ds, vs)
	sm.addQuad(p000, p001, p011, p010, ds, vs)
	sm.addQuad(p011, p111, p110, p010, us, ds)
	sm.addQuad(p000, p100, p101, p001, us, ds)
}

// addHingedBox places an axis-aligned box in door-local space and swings it around the vertical hinge at (pivotX, pivotZ).
func (sm *mmdcbSubmesh) addHingedBox(pivotX, pivotZ, angleY, lx, ly, lz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(dx, dy, dz float64) math3d.Vec3 {
		return mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+dx, ly+dy, lz+dz)
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	us, vs, ds := float32(sx), float32(sy), float32(sz)
	sm.addQuad(p001, p101, p111, p011, us, vs)
	sm.addQuad(p100, p000, p010, p110, us, vs)
	sm.addQuad(p101, p100, p110, p111, ds, vs)
	sm.addQuad(p000, p001, p011, p010, ds, vs)
	sm.addQuad(p011, p111, p110, p010, us, ds)
	sm.addQuad(p000, p100, p101, p001, us, ds)
}

// addCylinder creates a vertical cylinder or frustum from y0 to y0+h.
func (sm *mmdcbSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 0 || (rBot <= 0 && rTop <= 0) || segs < 3 {
		return
	}
	y1 := y0 + h
	slopeY := (rBot - rTop) / h

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := mmdcbVec3(cx+rBot*c0, y0, cz+rBot*s0)
		p1 := mmdcbVec3(cx+rBot*c1, y0, cz+rBot*s1)
		p2 := mmdcbVec3(cx+rTop*c1, y1, cz+rTop*s1)
		p3 := mmdcbVec3(cx+rTop*c0, y1, cz+rTop*s0)

		n0 := mmdcbNormalize(mmdcbVec3(c0, slopeY, s0))
		n1 := mmdcbNormalize(mmdcbVec3(c1, slopeY, s1))

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		i0 := sm.addVert(p0, n0, u0, 0)
		i1 := sm.addVert(p1, n1, u1, 0)
		i2 := sm.addVert(p2, n1, u1, float32(h))
		i3 := sm.addVert(p3, n0, u0, float32(h))

		// Note: +X toward +Z via cos/sin is clockwise when viewed from +Y, so outward winding is (i0, i3, i2) & (i0, i2, i1).
		sm.addTri(i0, i3, i2)
		sm.addTri(i0, i2, i1)
	}

	if capTop && rTop > 0 {
		nTop := math3d.Vec3{X: 0, Y: 1, Z: 0}
		center := sm.addVert(mmdcbVec3(cx, y1, cz), nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(mmdcbVec3(cx+rTop*c, y1, cz+rTop*s), nTop, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	if capBot && rBot > 0 {
		nBot := math3d.Vec3{X: 0, Y: -1, Z: 0}
		center := sm.addVert(mmdcbVec3(cx, y0, cz), nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(mmdcbVec3(cx+rBot*c, y0, cz+rBot*s), nBot, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addCylinderX creates a horizontal cylinder along +X from x0 to x0+length.
func (sm *mmdcbSubmesh) addCylinderX(x0, cy, cz, r0, r1, length float64, segs int, cap0, cap1 bool) {
	if length <= 0 || (r0 <= 0 && r1 <= 0) || segs < 3 {
		return
	}
	x1 := x0 + length
	slopeX := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := mmdcbVec3(x0, cy+r0*c0, cz+r0*s0)
		p1 := mmdcbVec3(x0, cy+r0*c1, cz+r0*s1)
		p2 := mmdcbVec3(x1, cy+r1*c1, cz+r1*s1)
		p3 := mmdcbVec3(x1, cy+r1*c0, cz+r1*s0)

		n0 := mmdcbNormalize(mmdcbVec3(slopeX, c0, s0))
		n1 := mmdcbNormalize(mmdcbVec3(slopeX, c1, s1))

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		i0 := sm.addVert(p0, n0, u0, 0)
		i1 := sm.addVert(p1, n1, u1, 0)
		i2 := sm.addVert(p2, n1, u1, float32(length))
		i3 := sm.addVert(p3, n0, u0, float32(length))

		sm.addTri(i0, i1, i2)
		sm.addTri(i0, i2, i3)
	}

	if cap1 && r1 > 0 {
		nPos := math3d.Vec3{X: 1, Y: 0, Z: 0}
		center := sm.addVert(mmdcbVec3(x1, cy, cz), nPos, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(mmdcbVec3(x1, cy+r1*c, cz+r1*s), nPos, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}

	if cap0 && r0 > 0 {
		nNeg := math3d.Vec3{X: -1, Y: 0, Z: 0}
		center := sm.addVert(mmdcbVec3(x0, cy, cz), nNeg, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(mmdcbVec3(x0, cy+r0*c, cz+r0*s), nNeg, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

// addHingedCylinderZ creates a cylinder protruding along door-local +Z (for door knobs, latches, gauges).
func (sm *mmdcbSubmesh) addHingedCylinderZ(pivotX, pivotZ, angleY, lx, ly, lz0, r0, r1, length float64, segs int, cap0, cap1 bool) {
	if length <= 0 || (r0 <= 0 && r1 <= 0) || segs < 3 {
		return
	}
	lz1 := lz0 + length
	slopeZ := (r0 - r1) / length
	ca, sa := math.Cos(angleY), math.Sin(angleY)
	rotN := func(nx, ny, nz float64) math3d.Vec3 {
		return mmdcbNormalize(mmdcbVec3(nx*ca-nz*sa, ny, nx*sa+nz*ca))
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+r0*c0, ly+r0*s0, lz0)
		p1 := mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+r0*c1, ly+r0*s1, lz0)
		p2 := mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+r1*c1, ly+r1*s1, lz1)
		p3 := mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+r1*c0, ly+r1*s0, lz1)

		n0 := rotN(c0, s0, slopeZ)
		n1 := rotN(c1, s1, slopeZ)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		i0 := sm.addVert(p0, n0, u0, 0)
		i1 := sm.addVert(p1, n1, u1, 0)
		i2 := sm.addVert(p2, n1, u1, float32(length))
		i3 := sm.addVert(p3, n0, u0, float32(length))

		sm.addTri(i0, i2, i3)
		sm.addTri(i0, i1, i2)
	}

	if cap1 && r1 > 0 {
		nFront := rotN(0, 0, 1)
		center := sm.addVert(mmdcbHingeTransform(pivotX, pivotZ, angleY, lx, ly, lz1), nFront, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+r1*c, ly+r1*s, lz1), nFront, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}

	if cap0 && r0 > 0 {
		nBack := rotN(0, 0, -1)
		center := sm.addVert(mmdcbHingeTransform(pivotX, pivotZ, angleY, lx, ly, lz0), nBack, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVert(mmdcbHingeTransform(pivotX, pivotZ, angleY, lx+r0*c, ly+r0*s, lz0), nBack, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

// -----------------------------------------------------------------------------
// Material Parts & Palettes
// -----------------------------------------------------------------------------

type mmdcbParts struct {
	body     *mmdcbSubmesh
	accent   *mmdcbSubmesh
	hardware *mmdcbSubmesh
	cross    *mmdcbSubmesh
	glass    *mmdcbSubmesh
	amber    *mmdcbSubmesh
	bandage  *mmdcbSubmesh
	dark     *mmdcbSubmesh
	emissive *mmdcbSubmesh
}

func mmdcbNewParts() *mmdcbParts {
	return &mmdcbParts{
		body:     &mmdcbSubmesh{},
		accent:   &mmdcbSubmesh{},
		hardware: &mmdcbSubmesh{},
		cross:    &mmdcbSubmesh{},
		glass:    &mmdcbSubmesh{},
		amber:    &mmdcbSubmesh{},
		bandage:  &mmdcbSubmesh{},
		dark:     &mmdcbSubmesh{},
		emissive: &mmdcbSubmesh{},
	}
}

func mmdcbMaterialsForStyle(style string, lit bool) map[string]scenemodel.Material {
	var (
		bodyColor, accentColor, hwColor, crossColor, glassColor, amberColor, emColor math3d.Vec4
		bodyRough, accentRough, hwRough, hwMetal                                     float32
		emGlow                                                                       math3d.Vec3
	)

	switch style {
	case "scifi":
		// Chamfered ceramic-white & clinical teal trauma station with cyan bio-gel glow.
		bodyColor = math3d.Vec4{X: 0.87, Y: 0.90, Z: 0.93, W: 1.0}
		accentColor = math3d.Vec4{X: 0.09, Y: 0.45, Z: 0.48, W: 1.0}
		hwColor = math3d.Vec4{X: 0.28, Y: 0.31, Z: 0.35, W: 1.0}
		crossColor = math3d.Vec4{X: 0.08, Y: 0.72, Z: 0.56, W: 1.0}
		glassColor = math3d.Vec4{X: 0.52, Y: 0.86, Z: 0.92, W: 0.34}
		amberColor = math3d.Vec4{X: 0.14, Y: 0.56, Z: 0.72, W: 1.0}
		bodyRough = 0.28
		accentRough = 0.34
		hwRough = 0.36
		hwMetal = 0.85
		if lit {
			emColor = math3d.Vec4{X: 0.20, Y: 0.94, Z: 0.98, W: 1.0}
			emGlow = math3d.Vec3{X: 0.35, Y: 1.75, Z: 1.90}
		} else {
			emColor = math3d.Vec4{X: 0.10, Y: 0.24, Z: 0.27, W: 1.0}
		}
	case "vintage":
		// Antique dark-mint enameled hospital apothecary cabinet with brass fittings & amber tincture glass.
		bodyColor = math3d.Vec4{X: 0.21, Y: 0.37, Z: 0.33, W: 1.0}
		accentColor = math3d.Vec4{X: 0.15, Y: 0.26, Z: 0.24, W: 1.0}
		hwColor = math3d.Vec4{X: 0.76, Y: 0.60, Z: 0.26, W: 1.0}
		crossColor = math3d.Vec4{X: 0.68, Y: 0.14, Z: 0.14, W: 1.0}
		glassColor = math3d.Vec4{X: 0.76, Y: 0.87, Z: 0.83, W: 0.32}
		amberColor = math3d.Vec4{X: 0.54, Y: 0.24, Z: 0.06, W: 1.0}
		bodyRough = 0.38
		accentRough = 0.44
		hwRough = 0.32
		hwMetal = 0.88
		if lit {
			emColor = math3d.Vec4{X: 0.98, Y: 0.84, Z: 0.52, W: 1.0}
			emGlow = math3d.Vec3{X: 1.45, Y: 1.15, Z: 0.62}
		} else {
			emColor = math3d.Vec4{X: 0.32, Y: 0.28, Z: 0.22, W: 1.0}
		}
	default: // firstaid
		// Classic glossy white enameled steel first-aid wall cabinet with bold crimson cross & chrome hardware.
		bodyColor = math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.92, W: 1.0}
		accentColor = math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0}
		hwColor = math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1.0}
		crossColor = math3d.Vec4{X: 0.78, Y: 0.10, Z: 0.12, W: 1.0}
		glassColor = math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.92, W: 0.34}
		amberColor = math3d.Vec4{X: 0.58, Y: 0.26, Z: 0.07, W: 1.0}
		bodyRough = 0.24
		accentRough = 0.34
		hwRough = 0.18
		hwMetal = 0.92
		if lit {
			emColor = math3d.Vec4{X: 0.95, Y: 0.24, Z: 0.22, W: 1.0}
			emGlow = math3d.Vec3{X: 1.65, Y: 0.32, Z: 0.28}
		} else {
			emColor = math3d.Vec4{X: 0.30, Y: 0.10, Z: 0.10, W: 1.0}
		}
	}

	return map[string]scenemodel.Material{
		"cabinet_body": {
			Name:               "cabinet_body",
			BaseColor:          bodyColor,
			Roughness:          bodyRough,
			Metallic:           0.18,
			Clearcoat:          0.45,
			ClearcoatRoughness: 0.18,
		},
		"cabinet_accent": {
			Name:      "cabinet_accent",
			BaseColor: accentColor,
			Roughness: accentRough,
			Metallic:  0.25,
		},
		"metal_hardware": {
			Name:      "metal_hardware",
			BaseColor: hwColor,
			Roughness: hwRough,
			Metallic:  hwMetal,
		},
		"medical_cross": {
			Name:               "medical_cross",
			BaseColor:          crossColor,
			Roughness:          0.26,
			Metallic:           0.05,
			Clearcoat:          0.55,
			ClearcoatRoughness: 0.14,
		},
		"glass": {
			Name:               "glass",
			BaseColor:          glassColor,
			Roughness:          0.07,
			Metallic:           0.04,
			Clearcoat:          0.92,
			ClearcoatRoughness: 0.05,
			AlphaMode:          render3d.AlphaBlend,
		},
		"bottle_amber": {
			Name:               "bottle_amber",
			BaseColor:          amberColor,
			Roughness:          0.16,
			Metallic:           0.06,
			Clearcoat:          0.80,
			ClearcoatRoughness: 0.10,
		},
		"bandage_fabric": {
			Name:      "bandage_fabric",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.89, Z: 0.83, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
		},
		"med_dark": {
			Name:      "med_dark",
			BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.12,
		},
		"emissive_glow": {
			Name:      "emissive_glow",
			BaseColor: emColor,
			Roughness: 0.20,
			Metallic:  0.05,
			Emissive:  emGlow,
		},
	}
}

// -----------------------------------------------------------------------------
// Shared Interior Medical Supply Props
// -----------------------------------------------------------------------------

// mmdcbAddMedicineBottle builds a shouldered pill or tincture bottle resting at shelfY.
func mmdcbAddMedicineBottle(mp *mmdcbParts, cx, shelfY, cz, radius, height float64, withLabel bool) {
	bodyH := height * 0.66
	shoulderH := height * 0.12
	neckH := height * 0.10
	capH := height * 0.12
	neckR := radius * 0.52

	// Main bottle body, tapered shoulder, and neck.
	mp.amber.addCylinder(cx, shelfY, cz, radius, radius, bodyH, 12, true, false)
	mp.amber.addCylinder(cx, shelfY+bodyH, cz, radius, neckR, shoulderH, 12, false, false)
	mp.amber.addCylinder(cx, shelfY+bodyH+shoulderH, cz, neckR, neckR, neckH, 10, false, true)
	// Screw cap / stopper.
	mp.dark.addCylinder(cx, shelfY+bodyH+shoulderH+neckH, cz, neckR*1.12, neckR*1.08, capH, 10, true, true)
	// Paper prescription label wrap around midsection.
	if withLabel {
		mp.bandage.addCylinder(cx, shelfY+bodyH*0.20, cz, radius*1.03, radius*1.03, bodyH*0.56, 12, false, false)
	}
}

// mmdcbAddBandageRoll builds a rolled gauze bandage drum resting at shelfY.
func mmdcbAddBandageRoll(mp *mmdcbParts, cx, shelfY, cz, radius, height float64) {
	// Outer white gauze cylinder.
	mp.bandage.addCylinder(cx, shelfY, cz, radius, radius, height, 14, true, true)
	// Inner cardboard spool core peeking slightly at top.
	mp.dark.addCylinder(cx, shelfY+height*0.02, cz, radius*0.36, radius*0.36, height*0.99, 10, true, true)
	// Retention band around center.
	mp.cross.addCylinder(cx, shelfY+height*0.42, cz, radius*1.025, radius*1.025, height*0.16, 14, false, false)
}

// mmdcbAddSyringe builds a horizontal medical syringe resting on a shelf or tray at shelfY.
func mmdcbAddSyringe(mp *mmdcbParts, cx, shelfY, cz, length, barrelR float64) {
	y := shelfY + barrelR*1.35
	barrelLen := length * 0.50
	plungerLen := length * 0.24
	needleLen := length * 0.26

	xStart := cx - length*0.5
	// Thumb flange & plunger rod.
	mp.dark.addCylinderX(xStart, y, cz, barrelR*1.35, barrelR*1.35, length*0.04, 10, true, true)
	mp.dark.addCylinderX(xStart+length*0.04, y, cz, barrelR*0.42, barrelR*0.42, plungerLen, 8, false, true)
	// Finger grip flange at back of barrel.
	mp.hardware.addBox(xStart+plungerLen+length*0.03, y, cz, length*0.03, barrelR*2.8, barrelR*2.4)
	// Translucent syringe barrel + inner plunger seal.
	barrelX := xStart + plungerLen + length*0.04
	mp.glass.addCylinderX(barrelX, y, cz, barrelR, barrelR, barrelLen, 12, true, true)
	mp.cross.addCylinderX(barrelX+barrelLen*0.18, y, cz, barrelR*0.72, barrelR*0.72, barrelLen*0.35, 10, true, true)
	// Tapered metal hub + fine needle.
	hubX := barrelX + barrelLen
	mp.hardware.addCylinderX(hubX, y, cz, barrelR*0.55, barrelR*0.24, needleLen*0.30, 8, true, true)
	mp.hardware.addCylinderX(hubX+needleLen*0.30, y, cz, barrelR*0.14, barrelR*0.08, needleLen*0.70, 6, false, true)
}

// mmdcbAddMiniMedKit builds a compact first-aid kit box tucked onto a shelf at shelfY.
func mmdcbAddMiniMedKit(mp *mmdcbParts, cx, shelfY, cz, w, h, d float64) {
	cy := shelfY + h*0.5
	mp.body.addBox(cx, cy, cz, w, h, d)
	// Red trim band & embossed cross on front face.
	mp.cross.addBox(cx, cy, cz+d*0.5+0.002, w*0.16, h*0.54, 0.004)
	mp.cross.addBox(cx, cy, cz+d*0.5+0.002, w*0.44, h*0.18, 0.004)
	// Top carrying handle & latches.
	mp.hardware.addBox(cx, shelfY+h+0.012, cz, w*0.42, 0.008, 0.012)
	for _, sx := range []float64{-1, 1} {
		mp.hardware.addBox(cx+sx*w*0.18, shelfY+h+0.006, cz, 0.008, 0.012, 0.012)
		mp.dark.addBox(cx+sx*w*0.34, cy+h*0.32, cz+d*0.5+0.003, w*0.08, h*0.16, 0.005)
	}
}

// mmdcbAddHingedCross adds an embossed medical cross emblem on a hinged door surface.
func mmdcbAddHingedCross(sm *mmdcbSubmesh, pivotX, pivotZ, angleY, lx, ly, lz, armLen, armThick, depth float64) {
	sm.addHingedBox(pivotX, pivotZ, angleY, lx, ly, lz, armThick, armLen, depth)
	sm.addHingedBox(pivotX, pivotZ, angleY, lx, ly, lz, armLen, armThick, depth)
}

// -----------------------------------------------------------------------------
// Style 1: Classic White Enameled Steel First-Aid Wall Cabinet ("firstaid")
// -----------------------------------------------------------------------------

func mmdcbBuildFirstAid(mp *mmdcbParts, opts mmdcbOptions, rng *mmdcbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	wallT := math.Max(0.016, math.Min(w, d)*0.07)
	backT := math.Max(0.014, d*0.07)
	footH := 0.012

	// Grounded rubber anti-vibration bottom pads (y = 0..footH).
	padW := math.Min(0.06, w*0.12)
	padD := math.Min(0.05, d*0.24)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.dark.addBox(sx*(w*0.5-padW*0.8), footH*0.5, sz*(d*0.5-padD*0.9), padW, footH, padD)
		}
	}

	cabY0 := footH
	cabH := h - footH
	innerW := w - 2*wallT
	innerD := d - backT - 0.018
	innerZ0 := -d*0.5 + backT

	// Hollow enameled steel carcass: back, bottom, top, left, right walls.
	mp.body.addBox(0, cabY0+cabH*0.5, -d*0.5+backT*0.5, w, cabH, backT)
	mp.body.addBox(0, cabY0+wallT*0.5, 0, w, wallT, d)
	mp.body.addBox(0, cabY0+cabH-wallT*0.5, 0, w, wallT, d)
	mp.body.addBox(-w*0.5+wallT*0.5, cabY0+cabH*0.5, 0, wallT, cabH, d)
	mp.body.addBox(w*0.5-wallT*0.5, cabY0+cabH*0.5, 0, wallT, cabH, d)

	// Corner trim ribs & recessed front gasket seal.
	gasketT := 0.008
	mp.dark.addBox(0, cabY0+wallT+gasketT*0.5, d*0.5-0.012, innerW, gasketT, 0.010)
	mp.dark.addBox(0, cabY0+cabH-wallT-gasketT*0.5, d*0.5-0.012, innerW, gasketT, 0.010)
	mp.dark.addBox(-w*0.5+wallT+gasketT*0.5, cabY0+cabH*0.5, d*0.5-0.012, gasketT, cabH-2*wallT, 0.010)
	mp.dark.addBox(w*0.5-wallT-gasketT*0.5, cabY0+cabH*0.5, d*0.5-0.012, gasketT, cabH-2*wallT, 0.010)

	// Rear wall-mounting flange brackets with hex bolt heads.
	flangeW := math.Min(0.055, w*0.10)
	flangeH := math.Min(0.075, cabH*0.12)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{cabY0 + cabH*0.16, cabY0 + cabH*0.84} {
			fx := sx * (w*0.5 + flangeW*0.35)
			mp.accent.addBox(fx, sy, -d*0.5+0.008, flangeW, flangeH, 0.010)
			mp.hardware.addCylinder(fx, sy-0.006, -d*0.5+0.016, 0.007, 0.007, 0.012, 6, true, true)
		}
	}

	// Interior recessed steel shelves (2 mid shelves dividing 3 storage bays).
	shelfT := 0.012
	shelfD := innerD * 0.88
	shelfCz := innerZ0 + shelfD*0.5 + 0.004
	bayH := (cabH - 2*wallT) / 3.0

	shelfYs := []float64{
		cabY0 + wallT,
		cabY0 + wallT + bayH,
		cabY0 + wallT + 2*bayH,
	}

	for i := 1; i < len(shelfYs); i++ {
		sy := shelfYs[i]
		mp.accent.addBox(0, sy-shelfT*0.5, shelfCz, innerW-0.006, shelfT, shelfD)
		// Rolled front lip rail so bottles don't slide out.
		mp.hardware.addBox(0, sy+0.006, shelfCz+shelfD*0.5-0.004, innerW-0.008, 0.014, 0.006)
	}

	// Stock bottom bay: compact red-cross field med-kit + stacked gauze bandage rolls.
	b0Y := shelfYs[0]
	kitW := math.Min(innerW*0.42, 0.22)
	kitH := math.Min(bayH*0.68, 0.15)
	kitD := math.Min(shelfD*0.72, 0.12)
	mmdcbAddMiniMedKit(mp, -innerW*0.24, b0Y, shelfCz+0.005, kitW, kitH, kitD)

	rollR := math.Min(innerW*0.075, 0.032)
	rollH := math.Min(bayH*0.52, 0.095)
	for i := 0; i < 3; i++ {
		rx := innerW*0.10 + float64(i)*rollR*2.25 + rng.rangeF(-0.004, 0.004)
		if rx+rollR < innerW*0.48 {
			rz := shelfCz + rng.rangeF(-shelfD*0.16, shelfD*0.16)
			mmdcbAddBandageRoll(mp, rx, b0Y, rz, rollR, rollH*rng.rangeF(0.85, 1.05))
		}
	}

	// Stock middle bay: row of amber medicine/pill bottles with labels.
	b1Y := shelfYs[1]
	nBottles := 5
	stepX := (innerW * 0.86) / float64(nBottles)
	for i := 0; i < nBottles; i++ {
		bx := -innerW*0.43 + (float64(i)+0.5)*stepX + rng.rangeF(-0.005, 0.005)
		bz := shelfCz + rng.rangeF(-shelfD*0.18, shelfD*0.18)
		br := math.Min(stepX*0.34, 0.026) * rng.rangeF(0.82, 1.08)
		bh := math.Min(bayH*0.68, 0.13) * rng.rangeF(0.75, 1.05)
		mmdcbAddMedicineBottle(mp, bx, b1Y, bz, br, bh, true)
	}

	// Stock top bay: stainless instrument tray with syringes + antiseptic bottle + gauze drum.
	b2Y := shelfYs[2]
	trayW := innerW * 0.50
	trayD := shelfD * 0.68
	mp.hardware.addBox(-innerW*0.16, b2Y+0.004, shelfCz, trayW, 0.008, trayD)
	mp.hardware.addBox(-innerW*0.16, b2Y+0.011, shelfCz+trayD*0.5-0.003, trayW, 0.012, 0.005)
	mp.hardware.addBox(-innerW*0.16, b2Y+0.011, shelfCz-trayD*0.5+0.003, trayW, 0.012, 0.005)
	syrLen := math.Min(trayW*0.80, 0.16)
	mmdcbAddSyringe(mp, -innerW*0.16, b2Y+0.008, shelfCz-trayD*0.18, syrLen, 0.007)
	mmdcbAddSyringe(mp, -innerW*0.16, b2Y+0.008, shelfCz+trayD*0.16, syrLen*0.92, 0.0065)

	mmdcbAddMedicineBottle(mp, innerW*0.24, b2Y, shelfCz-shelfD*0.08, math.Min(innerW*0.065, 0.028), math.Min(bayH*0.72, 0.14), true)
	mmdcbAddBandageRoll(mp, innerW*0.36, b2Y, shelfCz+shelfD*0.10, math.Min(innerW*0.060, 0.026), math.Min(bayH*0.48, 0.085))

	// Hinged front door pivoted on the left edge.
	doorT := 0.020
	doorW := w - wallT*0.6
	doorH := cabH - wallT*0.6
	doorCy := cabY0 + cabH*0.5
	pivotX := -w*0.5 + wallT*0.3
	pivotZ := d * 0.5
	angleY := opts.Open * (115.0 * math.Pi / 180.0)

	// Chrome barrel hinges along left vertical edge.
	for _, hy := range []float64{cabY0 + cabH*0.18, cabY0 + cabH*0.82} {
		mp.hardware.addCylinder(pivotX-0.004, hy-0.028, pivotZ+0.004, 0.008, 0.008, 0.056, 10, true, true)
	}

	// Main door slab + stepped front bevel frame.
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT*0.5, doorW, doorH, doorT)
	mp.accent.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT+0.003, doorW*0.90, doorH*0.90, 0.006)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT+0.007, doorW*0.84, doorH*0.84, 0.006)

	// Embossed crimson medical cross emblem centered on the front face.
	crossLen := math.Min(doorW, doorH) * 0.44
	crossThick := crossLen * 0.30
	mmdcbAddHingedCross(mp.cross, pivotX, pivotZ, angleY, doorW*0.5, doorCy+doorH*0.04, doorT+0.015, crossLen, crossThick, 0.010)

	// Illuminated status bar & indicator lens above the cross (emissive when -lit=true).
	mp.dark.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, cabY0+cabH*0.86, doorT+0.013, doorW*0.36, 0.026, 0.008)
	mp.emissive.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, cabY0+cabH*0.86, doorT+0.018, doorW*0.28, 0.014, 0.006)

	// Chrome rotary latch & vertical grab handle on right edge of door.
	handleX := doorW - 0.042
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, handleX, doorCy, doorT+0.012, 0.024, 0.13, 0.008)
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, handleX, doorCy, doorT+0.030, 0.012, 0.095, 0.012)
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, handleX, doorCy+0.042, doorT+0.020, 0.012, 0.012, 0.020)
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, handleX, doorCy-0.042, doorT+0.020, 0.012, 0.012, 0.020)
	// Keyhole cylinder below handle.
	mp.hardware.addHingedCylinderZ(pivotX, pivotZ, angleY, handleX, doorCy-0.10, doorT+0.008, 0.011, 0.011, 0.010, 10, true, true)

	// Interior door pocket retainer bar holding emergency gauze packets.
	pocketY := cabY0 + cabH*0.30
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, pocketY-0.04, -0.018, doorW*0.72, 0.008, 0.032)
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, pocketY+0.01, -0.032, doorW*0.72, 0.010, 0.006)
	mp.bandage.addHingedBox(pivotX, pivotZ, angleY, doorW*0.34, pocketY+0.01, -0.016, doorW*0.24, 0.09, 0.016)
	mp.bandage.addHingedBox(pivotX, pivotZ, angleY, doorW*0.66, pocketY+0.01, -0.016, doorW*0.24, 0.09, 0.016)
}

// -----------------------------------------------------------------------------
// Style 2: Sci-Fi Illuminated Bio-Gel Trauma Dispenser Station ("scifi")
// -----------------------------------------------------------------------------

func mmdcbBuildSciFi(mp *mmdcbParts, opts mmdcbOptions, rng *mmdcbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseH := math.Max(0.055, h*0.06)
	crownH := math.Max(0.075, h*0.08)
	wallT := math.Max(0.028, w*0.045)
	backT := math.Max(0.024, d*0.09)

	// Grounded heavy armored base pedestal (y = 0..baseH).
	mp.hardware.addBox(0, baseH*0.35, 0, w*0.96, baseH*0.70, d*0.96)
	mp.accent.addBox(0, baseH*0.85, 0, w*0.90, baseH*0.30, d*0.90)

	cabY0 := baseH
	cabH := h - baseH - crownH
	innerW := w - 2*wallT
	innerD := d - backT - 0.025
	innerZ0 := -d*0.5 + backT

	// Armored hollow trauma bay chassis (white ceramic shell + teal side cheek armor + dark spine).
	mp.hardware.addBox(0, cabY0+cabH*0.5, -d*0.5+backT*0.5+0.0015, w*0.98, cabH-0.006, backT-0.003)
	mp.body.addBox(0, cabY0+wallT*0.5, 0, w, wallT, d)
	mp.body.addBox(0, cabY0+cabH-wallT*0.5, 0, w, wallT, d)
	mp.body.addBox(-w*0.5+wallT*0.5, cabY0+cabH*0.5, 0, wallT, cabH, d)
	mp.body.addBox(w*0.5-wallT*0.5, cabY0+cabH*0.5, 0, wallT, cabH, d)

	// Chamfered corner armor ribs & side cooling louver fins.
	for _, sx := range []float64{-1, 1} {
		// Teal exterior side armor plates.
		mp.accent.addBox(sx*(w*0.5+0.008), cabY0+cabH*0.52, -d*0.05, 0.016, cabH*0.72, d*0.74)
		// Angled corner bevel strips along front vertical edges.
		mp.body.addRotBox(sx*(w*0.5-0.010), cabY0+cabH*0.5, d*0.5-0.012, 0.026, cabH*0.94, 0.026, 0, sx*math.Pi*0.25, 0)
		// Dark side cooling vent louvers.
		for v := 0; v < 4; v++ {
			vy := cabY0 + cabH*0.24 + float64(v)*cabH*0.14
			mp.dark.addBox(sx*(w*0.5+0.017), vy, -d*0.05, 0.006, cabH*0.04, d*0.42)
		}
	}

	// Crown header module with holographic diagnostic vitals screen & illuminated status light bar.
	crownY0 := cabY0 + cabH
	mp.body.addBox(0, crownY0+crownH*0.45, -d*0.04, w*0.94, crownH*0.90, d*0.88)
	mp.accent.addBox(0, crownY0+crownH*0.92, -d*0.06, w*0.80, crownH*0.16, d*0.74)
	// Top recessed vitals screen bezel + emissive readout strip.
	screenZ := -d*0.04 + d*0.44
	mp.dark.addBox(0, crownY0+crownH*0.46, screenZ+0.004, w*0.66, crownH*0.58, 0.010)
	mp.emissive.addBox(-w*0.14, crownY0+crownH*0.48, screenZ+0.011, w*0.28, crownH*0.28, 0.005)
	// Segmented heartbeat / charge bars beside display.
	for i := 0; i < 4; i++ {
		bx := w*0.08 + float64(i)*w*0.055
		bh := crownH * (0.14 + 0.06*float64((i+1)%3))
		mp.emissive.addBox(bx, crownY0+crownH*0.46, screenZ+0.011, w*0.032, bh, 0.005)
	}

	// Interior layout: left half houses vertical glowing Bio-Gel Injector Canister; right half has two shelves + vitals panel.
	dividerX := -innerW * 0.06
	mp.hardware.addBox(dividerX, cabY0+cabH*0.5, innerZ0+innerD*0.48, 0.016, cabH-2*wallT, innerD*0.86)

	// Left bay: Glowing cyan bio-gel injector canister in a precision cradle dock.
	canX := (-innerW*0.5 + dividerX) * 0.5
	canZ := innerZ0 + innerD*0.50
	canR := math.Min((dividerX+innerW*0.5)*0.34, innerD*0.34)
	canY0 := cabY0 + wallT + 0.04
	canH := (cabH - 2*wallT) * 0.68

	// Lower & upper metallic dock collars.
	mp.hardware.addCylinder(canX, cabY0+wallT, canZ, canR*1.28, canR*1.18, 0.045, mmdcbCylSegs, true, true)
	mp.hardware.addCylinder(canX, canY0+canH, canZ, canR*1.18, canR*1.28, 0.050, mmdcbCylSegs, true, true)
	// Glowing inner bio-gel core + outer clear armored glass cylinder.
	mp.emissive.addCylinder(canX, canY0, canZ, canR*0.76, canR*0.76, canH, mmdcbCylSegs, true, true)
	mp.glass.addCylinder(canX, canY0, canZ, canR, canR, canH, mmdcbCylSegs, false, false)
	// Three metallic containment rings around the bio-gel canister.
	for _, frac := range []float64{0.25, 0.50, 0.75} {
		mp.hardware.addCylinder(canX, canY0+canH*frac-0.008, canZ, canR*1.08, canR*1.08, 0.016, mmdcbCylSegs, true, true)
	}
	// Injector dispenser nozzle & pressure collar below canister.
	mp.dark.addCylinder(canX, cabY0+wallT+0.045, canZ+canR*0.95, 0.014, 0.010, 0.08, 10, true, true)
	mp.accent.addBox(canX, canY0+canH+0.065, canZ, canR*1.6, 0.032, canR*1.4)

	// Right bay: Upper holographic diagnostic panel + two stocked trauma shelves.
	rightW := innerW*0.5 - dividerX - 0.012
	rightCx := dividerX + 0.008 + rightW*0.5
	shelfD := innerD * 0.84
	shelfCz := innerZ0 + shelfD*0.5 + 0.006
	bayH := (cabH - 2*wallT) / 3.0

	// Recessed glowing interior vitals diagnostic screen on upper back wall.
	diagY := cabY0 + wallT + bayH*2.5
	mp.dark.addBox(rightCx, diagY, innerZ0+0.012, rightW*0.86, bayH*0.74, 0.014)
	mp.emissive.addBox(rightCx, diagY+bayH*0.08, innerZ0+0.021, rightW*0.74, bayH*0.36, 0.004)
	mp.cross.addBox(rightCx-rightW*0.24, diagY-bayH*0.18, innerZ0+0.021, rightW*0.16, bayH*0.10, 0.004)

	// Two metal shelves with glowing edge strips in the right bay.
	s1Y := cabY0 + wallT + bayH
	s2Y := cabY0 + wallT + 2*bayH
	for _, sy := range []float64{s1Y, s2Y} {
		mp.hardware.addBox(rightCx, sy-0.007, shelfCz, rightW-0.008, 0.014, shelfD)
		mp.emissive.addBox(rightCx, sy-0.007, shelfCz+shelfD*0.5+0.002, rightW*0.82, 0.006, 0.004)
	}

	// Bottom right bay: armored trauma med-kit + auto-injector syringe.
	b0Y := cabY0 + wallT
	mmdcbAddMiniMedKit(mp, rightCx-rightW*0.14, b0Y, shelfCz, math.Min(rightW*0.56, 0.20), math.Min(bayH*0.58, 0.14), math.Min(shelfD*0.70, 0.13))
	mmdcbAddBandageRoll(mp, rightCx+rightW*0.28, b0Y, shelfCz+rng.rangeF(-0.01, 0.01), math.Min(rightW*0.14, 0.028), math.Min(bayH*0.52, 0.10))

	// Middle right bay: angled rack of stimulant/nanite bio-vials + auto-injector syringe.
	nVials := 4
	vStep := (rightW * 0.84) / float64(nVials)
	for i := 0; i < nVials; i++ {
		vx := rightCx - rightW*0.42 + (float64(i)+0.5)*vStep
		vz := shelfCz - shelfD*0.14 + rng.rangeF(-0.006, 0.006)
		vr := math.Min(vStep*0.34, 0.022)
		vh := math.Min(bayH*0.58, 0.11) * rng.rangeF(0.86, 1.04)
		mmdcbAddMedicineBottle(mp, vx, s1Y, vz, vr, vh, false)
	}
	mmdcbAddSyringe(mp, rightCx, s1Y, shelfCz+shelfD*0.24, math.Min(rightW*0.72, 0.17), 0.0075)

	// Top right bay: gauze roll & bio-gel cartridge.
	mmdcbAddBandageRoll(mp, rightCx-rightW*0.20, s2Y, shelfCz+0.01, math.Min(rightW*0.15, 0.028), math.Min(bayH*0.42, 0.085))
	mmdcbAddMedicineBottle(mp, rightCx+rightW*0.18, s2Y, shelfCz+0.01, math.Min(rightW*0.13, 0.025), math.Min(bayH*0.48, 0.10), true)

	// Hinged armored shield door pivoted on heavy-duty left mechanical hinges.
	doorT := 0.026
	doorW := w - wallT*0.5
	doorH := cabH - wallT*0.4
	doorCy := cabY0 + cabH*0.5
	pivotX := -w*0.5 + wallT*0.25
	pivotZ := d * 0.5
	angleY := opts.Open * (105.0 * math.Pi / 180.0)

	// Heavy mechanical hinge knuckles.
	for _, hy := range []float64{cabY0 + cabH*0.16, cabY0 + cabH*0.50, cabY0 + cabH*0.84} {
		mp.hardware.addCylinder(pivotX-0.006, hy-0.032, pivotZ+0.006, 0.013, 0.013, 0.064, 12, true, true)
	}

	// Armored shield perimeter frame with central translucent viewport window so bio-gel glow shows through.
	stileW := doorW * 0.16
	railH := doorH * 0.14
	winW := doorW - 2*stileW
	winH := doorH - 2*railH

	// Left, right stiles; top, bottom rails.
	mp.body.addHingedBox(pivotX, pivotZ, angleY, stileW*0.5, doorCy, doorT*0.5, stileW, doorH, doorT)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW-stileW*0.5, doorCy, doorT*0.5, stileW, doorH, doorT)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy+doorH*0.5-railH*0.5, doorT*0.5, winW, railH, doorT)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy-doorH*0.5+railH*0.5, doorT*0.5, winW, railH, doorT)

	// Teal armored reinforcement plates on lower & upper rails.
	mp.accent.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy-doorH*0.5+railH*0.5, doorT+0.004, doorW*0.86, railH*0.62, 0.008)
	mp.accent.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy+doorH*0.5-railH*0.5, doorT+0.004, doorW*0.86, railH*0.62, 0.008)

	// Translucent armored glass viewport pane.
	mp.glass.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT*0.5, winW+0.006, winH+0.006, 0.008)

	// Horizontal armored crossbar & glowing emerald-cyan medical cross emblem mounted over viewport.
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT+0.003, winW+0.02, 0.024, 0.010)
	crossSize := math.Min(winW, winH) * 0.40
	mmdcbAddHingedCross(mp.cross, pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT+0.012, crossSize, crossSize*0.30, 0.010)
	mmdcbAddHingedCross(mp.emissive, pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT+0.018, crossSize*0.72, crossSize*0.14, 0.005)

	// Magnetic lock actuator & ergonomic sci-fi grab bar on right stile.
	lockX := doorW - stileW*0.5
	mp.dark.addHingedBox(pivotX, pivotZ, angleY, lockX, doorCy, doorT+0.010, stileW*0.62, 0.18, 0.014)
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, lockX, doorCy, doorT+0.028, 0.016, 0.14, 0.014)
	mp.emissive.addHingedBox(pivotX, pivotZ, angleY, lockX, doorCy+0.11, doorT+0.018, stileW*0.36, 0.014, 0.006)
}

// -----------------------------------------------------------------------------
// Style 3: Vintage Dark-Mint Hospital Apothecary Floor Cabinet ("vintage")
// -----------------------------------------------------------------------------

func mmdcbBuildVintage(mp *mmdcbParts, opts mmdcbOptions, rng *mmdcbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	legH := math.Max(0.24, h*0.24)
	drawerH := math.Max(0.11, h*0.09)
	crownH := math.Max(0.055, h*0.045)
	cabY0 := legH + drawerH
	cabH := h - cabY0 - crownH
	wallT := math.Max(0.022, w*0.035)
	backT := math.Max(0.018, d*0.06)

	// Four slender tapered tubular steel legs with brass floor feet grounded at y = 0.
	legR := math.Min(0.018, math.Min(w, d)*0.045)
	legInsetX := w*0.5 - legR*1.6
	legInsetZ := d*0.5 - legR*1.6
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legInsetX, sz*legInsetZ
			// Brass floor ferrule foot at y = 0..0.026.
			mp.hardware.addCylinder(lx, 0, lz, legR*1.12, legR*0.92, 0.026, 12, true, true)
			// Slender dark-mint enameled leg shaft rising to underside of apron.
			mp.body.addCylinder(lx, 0.026, lz, legR*0.90, legR*1.08, legH-0.026, 12, false, true)
		}
	}

	// Lower cross-stretchers & enamel utility deck resting between the legs.
	deckY := legH * 0.36
	mp.accent.addBox(0, deckY, 0, w-legR*3.2, 0.016, d-legR*3.2)
	for _, sz := range []float64{-1, 1} {
		mp.body.addBox(0, deckY, sz*legInsetZ, 2*legInsetX, 0.020, 0.018)
	}
	for _, sx := range []float64{-1, 1} {
		mp.body.addBox(sx*legInsetX, deckY, 0, 0.018, 0.020, 2*legInsetZ)
	}

	// Vintage enamel first-aid supply tin & extra bandage rolls on the lower deck.
	mmdcbAddMiniMedKit(mp, -w*0.16, deckY+0.008, 0, math.Min(w*0.36, 0.24), math.Min(legH*0.42, 0.13), math.Min(d*0.52, 0.16))
	mmdcbAddBandageRoll(mp, w*0.20, deckY+0.008, -d*0.06, math.Min(w*0.065, 0.036), math.Min(legH*0.38, 0.10))
	mmdcbAddBandageRoll(mp, w*0.30, deckY+0.008, d*0.08, math.Min(w*0.060, 0.032), math.Min(legH*0.34, 0.09))

	// Lower apothecary apron box with pull drawer and brass cup handle.
	mp.body.addBox(0, legH+drawerH*0.5, 0, w, drawerH, d)
	mp.accent.addBox(0, legH+drawerH*0.5, d*0.5+0.005, w*0.86, drawerH*0.72, 0.012)
	// Brass cup pull handle & label frame on drawer front.
	mp.hardware.addBox(0, legH+drawerH*0.5, d*0.5+0.018, math.Min(0.11, w*0.18), 0.028, 0.018)
	mp.bandage.addBox(0, legH+drawerH*0.5, d*0.5+0.013, math.Min(0.08, w*0.14), 0.020, 0.004)

	// Upper glazed apothecary cabinet carcass: solid back, bottom, top, and framed glass side walls.
	innerW := w - 2*wallT
	innerD := d - backT - 0.022
	innerZ0 := -d*0.5 + backT

	mp.body.addBox(0, cabY0+cabH*0.5, -d*0.5+backT*0.5, w, cabH, backT)
	mp.body.addBox(0, cabY0+wallT*0.5, 0, w, wallT, d)
	mp.body.addBox(0, cabY0+cabH-wallT*0.5, 0, w, wallT, d)

	// Side walls: four vertical corner posts + top/bottom side rails + translucent glass side panes.
	postW := wallT * 1.45
	for _, sx := range []float64{-1, 1} {
		xPos := sx * (w*0.5 - wallT*0.5)
		mp.body.addBox(xPos, cabY0+cabH*0.5, -d*0.5+postW*0.5, wallT, cabH, postW)
		mp.body.addBox(xPos, cabY0+cabH*0.5, d*0.5-postW*0.5, wallT, cabH, postW)
		mp.body.addBox(xPos, cabY0+wallT*1.3, 0, wallT, wallT*1.6, d)
		mp.body.addBox(xPos, cabY0+cabH-wallT*1.3, 0, wallT, wallT*1.6, d)
		// Side viewing glass pane.
		mp.glass.addBox(xPos, cabY0+cabH*0.5, 0, 0.006, cabH-wallT*4.0, d-postW*2.0)
	}

	// Stepped antique cornice crown + brass gallery rail + hooded cabinet examination lamp at top.
	crownY0 := cabY0 + cabH
	mp.accent.addBox(0, crownY0+crownH*0.35, 0, w+0.032, crownH*0.70, d+0.032)
	mp.body.addBox(0, crownY0+crownH*0.80, 0, w+0.048, crownH*0.32, d+0.048)

	// Brass gallery posts and rail along top crown perimeter.
	topY := crownY0 + crownH*0.96
	railH := 0.036
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.hardware.addCylinder(sx*(w*0.46), topY, sz*(d*0.44), 0.006, 0.005, railH, 8, true, true)
		}
		mp.hardware.addBox(sx*(w*0.46), topY+railH*0.78, 0, 0.006, 0.006, d*0.88)
	}
	mp.hardware.addBox(0, topY+railH*0.78, -d*0.44, w*0.92, 0.006, 0.006)

	// Hooded brass examination indicator lamp centered at top front of crown.
	mp.hardware.addBox(0, crownY0+crownH*0.50, d*0.5+0.028, 0.11, 0.032, 0.034)
	mp.emissive.addBox(0, crownY0+crownH*0.34, d*0.5+0.032, 0.086, 0.014, 0.020)

	// Interior: 3 translucent glass shelves supported on brass corner peg brackets.
	shelfD := innerD * 0.86
	shelfCz := innerZ0 + shelfD*0.5 + 0.006
	bayH := (cabH - 2*wallT) / 4.0

	shelfYs := []float64{
		cabY0 + wallT,
		cabY0 + wallT + bayH,
		cabY0 + wallT + 2*bayH,
		cabY0 + wallT + 3*bayH,
	}

	for i := 1; i < len(shelfYs); i++ {
		sy := shelfYs[i]
		mp.glass.addBox(0, sy-0.005, shelfCz, innerW-0.012, 0.010, shelfD)
		// Four brass shelf support pegs.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-0.38, 0.38} {
				mp.hardware.addBox(sx*(innerW*0.5-0.010), sy-0.014, shelfCz+sz*shelfD, 0.018, 0.010, 0.014)
			}
		}
	}

	// Populate all 4 apothecary shelves with amber tincture bottles, rolled linen bandages, and glass syringes.
	for bay := 0; bay < 4; bay++ {
		by := shelfYs[bay]
		switch bay {
		case 0:
			// Bottom interior shelf: large amber tincture bottles + rolled gauze.
			nBot := 4
			step := (innerW * 0.86) / float64(nBot)
			for i := 0; i < nBot; i++ {
				bx := -innerW*0.43 + (float64(i)+0.5)*step + rng.rangeF(-0.005, 0.005)
				bz := shelfCz + rng.rangeF(-shelfD*0.18, shelfD*0.18)
				mmdcbAddMedicineBottle(mp, bx, by, bz, math.Min(step*0.34, 0.034), math.Min(bayH*0.72, 0.16)*rng.rangeF(0.84, 1.04), true)
			}
		case 1:
			// Second shelf: porcelain tray with vintage glass-and-brass syringes + two tincture bottles.
			trayW := innerW * 0.48
			mp.bandage.addBox(-innerW*0.18, by+0.005, shelfCz, trayW, 0.010, shelfD*0.64)
			mmdcbAddSyringe(mp, -innerW*0.18, by+0.010, shelfCz-shelfD*0.14, math.Min(trayW*0.80, 0.18), 0.0075)
			mmdcbAddSyringe(mp, -innerW*0.18, by+0.010, shelfCz+shelfD*0.14, math.Min(trayW*0.74, 0.16), 0.007)
			mmdcbAddMedicineBottle(mp, innerW*0.20, by, shelfCz-0.02, math.Min(innerW*0.06, 0.028), math.Min(bayH*0.68, 0.14), true)
			mmdcbAddMedicineBottle(mp, innerW*0.34, by, shelfCz+0.02, math.Min(innerW*0.055, 0.026), math.Min(bayH*0.62, 0.12), true)
		case 2:
			// Third shelf: apothecary row of 5 amber elixir bottles.
			nBot := 5
			step := (innerW * 0.88) / float64(nBot)
			for i := 0; i < nBot; i++ {
				bx := -innerW*0.44 + (float64(i)+0.5)*step + rng.rangeF(-0.004, 0.004)
				bz := shelfCz + rng.rangeF(-shelfD*0.16, shelfD*0.16)
				mmdcbAddMedicineBottle(mp, bx, by, bz, math.Min(step*0.32, 0.027), math.Min(bayH*0.66, 0.13)*rng.rangeF(0.80, 1.05), true)
			}
		default:
			// Top shelf: stacked rolled linen bandage drums & small amber vials.
			rollR := math.Min(innerW*0.068, 0.032)
			rollH := math.Min(bayH*0.54, 0.10)
			for i := 0; i < 3; i++ {
				rx := -innerW*0.30 + float64(i)*rollR*2.3
				mmdcbAddBandageRoll(mp, rx, by, shelfCz+rng.rangeF(-0.02, 0.02), rollR, rollH*rng.rangeF(0.88, 1.05))
			}
			mmdcbAddMedicineBottle(mp, innerW*0.24, by, shelfCz, math.Min(innerW*0.058, 0.026), math.Min(bayH*0.66, 0.13), true)
			mmdcbAddMedicineBottle(mp, innerW*0.37, by, shelfCz-0.01, math.Min(innerW*0.050, 0.022), math.Min(bayH*0.56, 0.11), true)
		}
	}

	// Hinged glass-fronted apothecary door pivoted on brass left pin hinges.
	doorT := 0.024
	doorW := w - wallT*0.4
	doorH := cabH - wallT*0.4
	doorCy := cabY0 + cabH*0.5
	pivotX := -w*0.5 + wallT*0.2
	pivotZ := d * 0.5
	angleY := opts.Open * (110.0 * math.Pi / 180.0)

	// Brass pin hinges.
	for _, hy := range []float64{cabY0 + cabH*0.15, cabY0 + cabH*0.50, cabY0 + cabH*0.85} {
		mp.hardware.addCylinder(pivotX-0.004, hy-0.022, pivotZ+0.004, 0.008, 0.008, 0.044, 10, true, true)
	}

	// Perimeter dark-mint steel door frame (stiles & rails) + central horizontal muntin bar.
	stileW := math.Max(0.042, doorW*0.09)
	doorRailH := math.Max(0.045, doorH*0.06)
	paneW := doorW - 2*stileW
	paneH := doorH - 2*doorRailH

	mp.body.addHingedBox(pivotX, pivotZ, angleY, stileW*0.5, doorCy, doorT*0.5, stileW, doorH, doorT)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW-stileW*0.5, doorCy, doorT*0.5, stileW, doorH, doorT)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy+doorH*0.5-doorRailH*0.5, doorT*0.5, paneW, doorRailH, doorT)
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy-doorH*0.5+doorRailH*0.5, doorT*0.5, paneW, doorRailH, doorT)
	// Slender horizontal mullion dividing upper and lower glass panes.
	mp.accent.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy+doorH*0.18, doorT*0.5, paneW, 0.018, doorT*0.75)

	// Translucent vintage cabinet glass pane.
	mp.glass.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, doorCy, doorT*0.5, paneW+0.006, paneH+0.006, 0.006)

	// Embossed vintage crimson apothecary cross medallion mounted on the upper glass transom bar.
	badgeY := doorCy + doorH*0.18
	mp.body.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, badgeY, doorT+0.002, 0.095, 0.095, 0.008)
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, doorW*0.5, badgeY, doorT+0.005, 0.104, 0.104, 0.004)
	mmdcbAddHingedCross(mp.cross, pivotX, pivotZ, angleY, doorW*0.5, badgeY, doorT+0.010, 0.068, 0.022, 0.008)

	// Brass mortise latch escutcheon & turned brass knob on right stile.
	latchX := doorW - stileW*0.5
	mp.hardware.addHingedBox(pivotX, pivotZ, angleY, latchX, doorCy, doorT+0.006, stileW*0.56, 0.12, 0.008)
	mp.hardware.addHingedCylinderZ(pivotX, pivotZ, angleY, latchX, doorCy+0.012, doorT+0.010, 0.008, 0.016, 0.024, 12, true, true)
	mp.dark.addHingedBox(pivotX, pivotZ, angleY, latchX, doorCy-0.032, doorT+0.011, 0.006, 0.018, 0.004)
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mmdcbBuildScene(opts mmdcbOptions) (*scenemodel.Built, mmdcbResult, error) {
	opts = mmdcbResolveOptions(opts)
	rng := mmdcbNewRNG(opts.Seed)
	mp := mmdcbNewParts()

	switch opts.Style {
	case "firstaid":
		mmdcbBuildFirstAid(mp, opts, rng)
	case "scifi":
		mmdcbBuildSciFi(mp, opts, rng)
	case "vintage":
		mmdcbBuildVintage(mp, opts, rng)
	default:
		return nil, mmdcbResult{}, fmt.Errorf("gen mesh medcabinet: unsupported style %q", opts.Style)
	}

	mats := mmdcbMaterialsForStyle(opts.Style, opts.Lit)
	entries := []struct {
		name string
		sm   *mmdcbSubmesh
	}{
		{"cabinet_body", mp.body},
		{"cabinet_accent", mp.accent},
		{"metal_hardware", mp.hardware},
		{"medical_cross", mp.cross},
		{"glass", mp.glass},
		{"bottle_amber", mp.amber},
		{"bandage_fabric", mp.bandage},
		{"med_dark", mp.dark},
		{"emissive_glow", mp.emissive},
	}

	// Ground all geometry strictly at y = 0.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, e := range entries {
			for i := range e.sm.positions {
				e.sm.positions[i].Y += shift
			}
		}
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
	objName := "medcabinet_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mmdcbResult{}, fmt.Errorf("gen mesh medcabinet: build scene graph: %w", err)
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

	rep := mmdcbResult{
		Style:     opts.Style,
		Width:     mmdcbCleanFloat(opts.Width),
		Depth:     mmdcbCleanFloat(opts.Depth),
		Height:    mmdcbCleanFloat(opts.Height),
		Open:      mmdcbCleanFloat(opts.Open),
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmdcbCleanVec3(bMin),
		BoundsMax: mmdcbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmdcbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmedcabinet-*.tmp")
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

func mmdcbWriteGLB(outPath string, opts mmdcbOptions) (mmdcbResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmdcbResult{}, errors.New("gen mesh medcabinet: output path is required")
	}
	built, rep, err := mmdcbBuildScene(opts)
	if err != nil {
		return mmdcbResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmdcbResult{}, fmt.Errorf("gen mesh medcabinet: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmdcbResult{}, fmt.Errorf("gen mesh medcabinet: mkdir: %w", err)
	}
	if err := mmdcbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmdcbResult{}, fmt.Errorf("gen mesh medcabinet: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
