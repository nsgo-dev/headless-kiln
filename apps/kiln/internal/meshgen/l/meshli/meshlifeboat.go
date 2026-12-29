package meshli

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

var MeshlifeboatCommand = &clikit.Command{
	Name:    "meshlifeboat",
	Summary: "Generate procedural SOLAS enclosed lifeboats, classic clinker wooden ocean-liner lifeboats, and inflatable rescue rafts as GLBs (solas, wooden, raft)",
	Define:  mlfbtDefine,
}

const (
	mlfbtDefaultStyle  = "solas"
	mlfbtDefaultChocks = true
	mlfbtDefaultLit    = true
	mlfbtDefaultSeed   = int64(1)
)

type mlfbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Chocks bool
	Lit    bool
	Seed   int64
}

type mlfbtReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Chocks      bool       `json:"chocks"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlfbtResult struct {
	clikit.Result
	mlfbtReport
}

func mlfbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		chocks  bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlfbtDefaultStyle, "lifeboat `style`: solas, wooden, or raft; kiln gen mesh raft is the full version of raft")
	fs.Float64Var(&width, "width", 0, "hull beam `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "hull length `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall vessel `height` along Y in meters (0 uses style default)")
	fs.BoolVar(&chocks, "chocks", mlfbtDefaultChocks, "include steel or timber deck support cradle chocks")
	fs.BoolVar(&lit, "lit", mlfbtDefaultLit, "enable glowing top SOS distress strobe beacon")
	fs.Int64Var(&seed, "seed", mlfbtDefaultSeed, "deterministic PRNG `seed` for hull, rope, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lifeboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lifeboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mlfbtValidStyle(style) {
			return clikit.Usagef("-style must be solas, wooden, or raft, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mlfbtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Chocks: chocks,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mlfbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlfbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlifeboat"},
			mlfbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, chocks=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Chocks, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlfbtValidStyle(s string) bool {
	switch s {
	case "solas", "wooden", "raft":
		return true
	default:
		return false
	}
}

func mlfbtStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "wooden":
		return 2.40, 7.20, 1.55
	case "raft":
		return 2.80, 3.40, 1.65
	default:
		return 2.60, 7.40, 2.50
	}
}

type mlfbtConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	chocks bool
	lit    bool
	seed   int64
}

func mlfbtResolveConfig(opts mlfbtOptions) (mlfbtConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mlfbtDefaultStyle
	}
	if !mlfbtValidStyle(style) {
		return mlfbtConfig{}, fmt.Errorf("gen mesh lifeboat: unknown style %q", style)
	}
	defW, defD, defH := mlfbtStyleDefaults(style)

	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return mlfbtConfig{}, fmt.Errorf("gen mesh lifeboat: invalid width %v", width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return mlfbtConfig{}, fmt.Errorf("gen mesh lifeboat: invalid depth %v", depth)
	}

	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return mlfbtConfig{}, fmt.Errorf("gen mesh lifeboat: invalid height %v", height)
	}

	return mlfbtConfig{
		style:  style,
		width:  width,
		depth:  depth,
		height: height,
		chocks: opts.Chocks,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

// mlfbtRNG is a deterministic SplitMix64 PRNG.
type mlfbtRNG struct {
	state uint64
}

func mlfbtNewRNG(seed int64) *mlfbtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mlfbtRNG{state: s}
}

func (r *mlfbtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlfbtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mlfbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mlfbtVec3 struct {
	x, y, z float64
}

func mlfbtAdd(a, b mlfbtVec3) mlfbtVec3              { return mlfbtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mlfbtSub(a, b mlfbtVec3) mlfbtVec3              { return mlfbtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mlfbtScaleVec(a mlfbtVec3, s float64) mlfbtVec3 { return mlfbtVec3{a.x * s, a.y * s, a.z * s} }
func mlfbtDot(a, b mlfbtVec3) float64                { return a.x*b.x + a.y*b.y + a.z*b.z }

func mlfbtCross(a, b mlfbtVec3) mlfbtVec3 {
	return mlfbtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mlfbtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mlfbtUnit(a mlfbtVec3) mlfbtVec3 {
	nx, ny, nz := mlfbtNormalize3(a.x, a.y, a.z)
	return mlfbtVec3{nx, ny, nz}
}

func mlfbtLen(a mlfbtVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mlfbtOrthoBasis(axis mlfbtVec3) (mlfbtVec3, mlfbtVec3, mlfbtVec3) {
	w := mlfbtUnit(axis)
	ref := mlfbtVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mlfbtVec3{1, 0, 0}
	}
	u := mlfbtUnit(mlfbtCross(ref, w))
	v := mlfbtUnit(mlfbtCross(w, u))
	return u, v, w
}

// mlfbtSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mlfbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlfbtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mlfbtNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlfbtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mlfbtSubmesh) addQuad(a, b, c, d, n mlfbtVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mlfbtSubmesh) addTriFlat(a, b, c mlfbtVec3, ua, va, ub, vb, uc, vc float64) {
	n := mlfbtCross(mlfbtSub(b, a), mlfbtSub(c, a))
	if mlfbtLen(n) < 1e-12 {
		return
	}
	nu := mlfbtUnit(n)
	ia := m.addVertex(a.x, a.y, a.z, nu.x, nu.y, nu.z, ua, va)
	ib := m.addVertex(b.x, b.y, b.z, nu.x, nu.y, nu.z, ub, vb)
	ic := m.addVertex(c.x, c.y, c.z, nu.x, nu.y, nu.z, uc, vc)
	m.addTri(ia, ib, ic)
}

func (m *mlfbtSubmesh) addQuadFlat(a, b, c, d mlfbtVec3, u0, v0, u1, v1 float64) {
	n1 := mlfbtCross(mlfbtSub(b, a), mlfbtSub(c, a))
	n2 := mlfbtCross(mlfbtSub(c, a), mlfbtSub(d, a))
	l1 := mlfbtLen(n1)
	l2 := mlfbtLen(n2)
	if l1 < 1e-12 && l2 < 1e-12 {
		return
	}
	if l1 >= 1e-12 && l2 >= 1e-12 {
		nu := mlfbtUnit(mlfbtAdd(n1, n2))
		m.addQuad(a, b, c, d, nu, u0, v0, u1, v1)
		return
	}
	if l1 >= 1e-12 {
		m.addTriFlat(a, b, c, u0, v0, u1, v0, u1, v1)
	}
	if l2 >= 1e-12 {
		m.addTriFlat(a, c, d, u0, v0, u1, v1, u0, v1)
	}
}

func (m *mlfbtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad(mlfbtVec3{x0, y0, z1}, mlfbtVec3{x1, y0, z1}, mlfbtVec3{x1, y1, z1}, mlfbtVec3{x0, y1, z1}, mlfbtVec3{0, 0, 1}, 0, 0, sx, sy)
	m.addQuad(mlfbtVec3{x1, y0, z0}, mlfbtVec3{x0, y0, z0}, mlfbtVec3{x0, y1, z0}, mlfbtVec3{x1, y1, z0}, mlfbtVec3{0, 0, -1}, 0, 0, sx, sy)
	m.addQuad(mlfbtVec3{x1, y0, z1}, mlfbtVec3{x1, y0, z0}, mlfbtVec3{x1, y1, z0}, mlfbtVec3{x1, y1, z1}, mlfbtVec3{1, 0, 0}, 0, 0, sz, sy)
	m.addQuad(mlfbtVec3{x0, y0, z0}, mlfbtVec3{x0, y0, z1}, mlfbtVec3{x0, y1, z1}, mlfbtVec3{x0, y1, z0}, mlfbtVec3{-1, 0, 0}, 0, 0, sz, sy)
	m.addQuad(mlfbtVec3{x0, y1, z1}, mlfbtVec3{x1, y1, z1}, mlfbtVec3{x1, y1, z0}, mlfbtVec3{x0, y1, z0}, mlfbtVec3{0, 1, 0}, 0, 0, sx, sz)
	m.addQuad(mlfbtVec3{x0, y0, z0}, mlfbtVec3{x1, y0, z0}, mlfbtVec3{x1, y0, z1}, mlfbtVec3{x0, y0, z1}, mlfbtVec3{0, -1, 0}, 0, 0, sx, sz)
}

func (m *mlfbtSubmesh) addBeam(p0, p1 mlfbtVec3, w, h float64) {
	axis := mlfbtSub(p1, p0)
	length := mlfbtLen(axis)
	if length <= 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	u, v, dir := mlfbtOrthoBasis(axis)
	hu := mlfbtScaleVec(u, w*0.5)
	hv := mlfbtScaleVec(v, h*0.5)

	c0 := mlfbtAdd(mlfbtSub(p0, hu), mlfbtScaleVec(hv, -1))
	c1 := mlfbtAdd(mlfbtAdd(p0, hu), mlfbtScaleVec(hv, -1))
	c2 := mlfbtAdd(mlfbtAdd(p0, hu), hv)
	c3 := mlfbtAdd(mlfbtSub(p0, hu), hv)

	d0 := mlfbtAdd(mlfbtSub(p1, hu), mlfbtScaleVec(hv, -1))
	d1 := mlfbtAdd(mlfbtAdd(p1, hu), mlfbtScaleVec(hv, -1))
	d2 := mlfbtAdd(mlfbtAdd(p1, hu), hv)
	d3 := mlfbtAdd(mlfbtSub(p1, hu), hv)

	m.addQuad(c0, c1, d1, d0, mlfbtScaleVec(v, -1), 0, 0, w, length)
	m.addQuad(c1, c2, d2, d1, u, 0, 0, h, length)
	m.addQuad(c2, c3, d3, d2, v, 0, 0, w, length)
	m.addQuad(c3, c0, d0, d3, mlfbtScaleVec(u, -1), 0, 0, h, length)
	m.addQuad(c3, c2, c1, c0, mlfbtScaleVec(dir, -1), 0, 0, w, h)
	m.addQuad(d0, d1, d2, d3, dir, 0, 0, w, h)
}

func (m *mlfbtSubmesh) addCylinder(p0, p1 mlfbtVec3, r0, r1 float64, segs int) {
	axis := mlfbtSub(p1, p0)
	length := mlfbtLen(axis)
	if length <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, dir := mlfbtOrthoBasis(axis)
	slope := (r0 - r1) / length

	bRing := make([]uint32, segs+1)
	tRing := make([]uint32, segs+1)
	perim := 2.0 * math.Pi * math.Max(r0, r1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mlfbtAdd(mlfbtScaleVec(u, ca), mlfbtScaleVec(v, sa))
		n := mlfbtUnit(mlfbtAdd(radial, mlfbtScaleVec(dir, slope)))
		pb := mlfbtAdd(p0, mlfbtScaleVec(radial, r0))
		pt := mlfbtAdd(p1, mlfbtScaleVec(radial, r1))
		bRing[i] = m.addVertex(pb.x, pb.y, pb.z, n.x, n.y, n.z, t*perim, 0)
		tRing[i] = m.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, t*perim, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(bRing[i], bRing[i+1], tRing[i+1])
		m.addTri(bRing[i], tRing[i+1], tRing[i])
	}

	if r0 > 1e-6 {
		nBot := mlfbtScaleVec(dir, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, nBot.x, nBot.y, nBot.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlfbtAdd(mlfbtScaleVec(u, ca), mlfbtScaleVec(v, sa))
			pb := mlfbtAdd(p0, mlfbtScaleVec(radial, r0))
			capRing[i] = m.addVertex(pb.x, pb.y, pb.z, nBot.x, nBot.y, nBot.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	if r1 > 1e-6 {
		nTop := dir
		cIdx := m.addVertex(p1.x, p1.y, p1.z, nTop.x, nTop.y, nTop.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlfbtAdd(mlfbtScaleVec(u, ca), mlfbtScaleVec(v, sa))
			pt := mlfbtAdd(p1, mlfbtScaleVec(radial, r1))
			capRing[i] = m.addVertex(pt.x, pt.y, pt.z, nTop.x, nTop.y, nTop.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (m *mlfbtSubmesh) addTorusRing(center, axis mlfbtVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	u, v, w := mlfbtOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mlfbtAdd(mlfbtScaleVec(u, cp), mlfbtScaleVec(v, sp))
		ringCenter := mlfbtAdd(center, mlfbtScaleVec(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mlfbtUnit(mlfbtAdd(mlfbtScaleVec(radDir, ct), mlfbtScaleVec(w, st)))
			p := mlfbtAdd(ringCenter, mlfbtScaleVec(n, minorR))
			row[j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu*2.0*math.Pi*majorR, tv*2.0*math.Pi*minorR)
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

func (m *mlfbtSubmesh) addEllipsoid(center mlfbtVec3, rx, ry, rz float64, segsU, segsV int, halfTop bool) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if segsU < 8 {
		segsU = 8
	}
	if segsV < 4 {
		segsV = 4
	}
	vMin := -math.Pi * 0.5
	if halfTop {
		vMin = 0.0
	}
	vMax := math.Pi * 0.5

	grid := make([][]uint32, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		tv := float64(iv) / float64(segsV)
		lat := vMin + (vMax-vMin)*tv
		clat, slat := math.Cos(lat), math.Sin(lat)
		row := make([]uint32, segsU+1)
		for iu := 0; iu <= segsU; iu++ {
			tu := float64(iu) / float64(segsU)
			lon := tu * 2.0 * math.Pi
			clon, slon := math.Cos(lon), math.Sin(lon)
			lx, ly, lz := clat*clon, slat, clat*slon
			px := center.x + rx*lx
			py := center.y + ry*ly
			pz := center.z + rz*lz
			nx, ny, nz := mlfbtNormalize3(lx/rx, ly/ry, lz/rz)
			row[iu] = m.addVertex(px, py, pz, nx, ny, nz, tu, tv)
		}
		grid[iv] = row
	}
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			// Skip zero-area cap triangles at poles cleanly.
			a, b, c, d := grid[iv][iu], grid[iv][iu+1], grid[iv+1][iu+1], grid[iv+1][iu]
			if iv > 0 || halfTop {
				m.addTri(a, c, b)
			}
			if iv < segsV-1 {
				m.addTri(a, d, c)
			}
		}
	}
	if halfTop {
		cIdx := m.addVertex(center.x, center.y, center.z, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segsU+1)
		for iu := 0; iu <= segsU; iu++ {
			lon := float64(iu) / float64(segsU) * 2.0 * math.Pi
			clon, slon := math.Cos(lon), math.Sin(lon)
			ring[iu] = m.addVertex(center.x+rx*clon, center.y, center.z+rz*slon, 0, -1, 0, 0.5+0.5*clon, 0.5+0.5*slon)
		}
		for iu := 0; iu < segsU; iu++ {
			m.addTri(cIdx, ring[iu], ring[iu+1])
		}
	}
}

// addTubeSwept sweeps a circular tube of given radius along a 3D polyline (open or closed).
func (m *mlfbtSubmesh) addTubeSwept(pts []mlfbtVec3, radius float64, radialSegs int, closed bool) {
	n := len(pts)
	if radius <= 1e-6 || n < 2 {
		return
	}
	if closed && n < 3 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}

	tangents := make([]mlfbtVec3, n)
	for i := 0; i < n; i++ {
		var prev, next mlfbtVec3
		if closed {
			prev = pts[(i-1+n)%n]
			next = pts[(i+1)%n]
		} else {
			if i == 0 {
				prev = pts[0]
				next = pts[1]
			} else if i == n-1 {
				prev = pts[n-2]
				next = pts[n-1]
			} else {
				prev = pts[i-1]
				next = pts[i+1]
			}
		}
		tangents[i] = mlfbtUnit(mlfbtSub(next, prev))
	}

	// Parallel-transport frame along the polyline to avoid twist artifacts.
	normals := make([]mlfbtVec3, n)
	binormals := make([]mlfbtVec3, n)
	u0, v0, _ := mlfbtOrthoBasis(tangents[0])
	normals[0] = u0
	binormals[0] = v0
	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		// Project previous normal orthogonal to current tangent.
		proj := mlfbtSub(normals[i-1], mlfbtScaleVec(tCur, mlfbtDot(normals[i-1], tCur)))
		if mlfbtLen(proj) < 1e-6 {
			proj, _, _ = mlfbtOrthoBasis(tCur)
		}
		_ = tPrev
		normals[i] = mlfbtUnit(proj)
		binormals[i] = mlfbtUnit(mlfbtCross(tCur, normals[i]))
	}

	ringCount := n
	if closed {
		ringCount = n + 1
	}
	rings := make([][]uint32, ringCount)
	arc := 0.0
	perim := 2.0 * math.Pi * radius
	for i := 0; i < ringCount; i++ {
		idx := i % n
		if i > 0 {
			arc += mlfbtLen(mlfbtSub(pts[idx], pts[(i-1)%n]))
		}
		row := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			tj := float64(j) / float64(radialSegs)
			ang := tj * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mlfbtAdd(mlfbtScaleVec(normals[idx], ca), mlfbtScaleVec(binormals[idx], sa))
			p := mlfbtAdd(pts[idx], mlfbtScaleVec(rad, radius))
			row[j] = m.addVertex(p.x, p.y, p.z, rad.x, rad.y, rad.z, arc, tj*perim)
		}
		rings[i] = row
	}
	for i := 0; i < ringCount-1; i++ {
		for j := 0; j < radialSegs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if !closed {
		// Cap start
		nStart := mlfbtScaleVec(tangents[0], -1)
		cStart := m.addVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		capS := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mlfbtAdd(mlfbtScaleVec(normals[0], ca), mlfbtScaleVec(binormals[0], sa))
			p := mlfbtAdd(pts[0], mlfbtScaleVec(rad, radius))
			capS[j] = m.addVertex(p.x, p.y, p.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			m.addTri(cStart, capS[j+1], capS[j])
		}
		// Cap end
		nEnd := tangents[n-1]
		cEnd := m.addVertex(pts[n-1].x, pts[n-1].y, pts[n-1].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		capE := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mlfbtAdd(mlfbtScaleVec(normals[n-1], ca), mlfbtScaleVec(binormals[n-1], sa))
			p := mlfbtAdd(pts[n-1], mlfbtScaleVec(rad, radius))
			capE[j] = m.addVertex(p.x, p.y, p.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			m.addTri(cEnd, capE[j], capE[j+1])
		}
	}
}

// addLoftGrid lofts a quad strip surface over a grid of stations [i][j].
// Winding assumes i increases along +Z and j increases CCW around the cross-section.
func (m *mlfbtSubmesh) addLoftGrid(stations [][]mlfbtVec3, flip bool) {
	if len(stations) < 2 {
		return
	}
	nCols := len(stations[0])
	if nCols < 2 {
		return
	}
	for i := 0; i < len(stations)-1; i++ {
		u0 := float64(i) / float64(len(stations)-1)
		u1 := float64(i+1) / float64(len(stations)-1)
		for j := 0; j < nCols-1; j++ {
			v0 := float64(j) / float64(nCols-1)
			v1 := float64(j+1) / float64(nCols-1)
			a := stations[i][j]
			b := stations[i][j+1]
			c := stations[i+1][j+1]
			d := stations[i+1][j]
			if flip {
				m.addQuadFlat(a, d, c, b, u0, v0, u1, v1)
			} else {
				m.addQuadFlat(a, b, c, d, u0, v0, u1, v1)
			}
		}
	}
}

type mlfbtMeshSet struct {
	hullUpper   *mlfbtSubmesh
	hullLower   *mlfbtSubmesh
	woodOrTrim  *mlfbtSubmesh
	rubber      *mlfbtSubmesh
	metal       *mlfbtSubmesh
	glass       *mlfbtSubmesh
	reflective  *mlfbtSubmesh
	beaconLit   *mlfbtSubmesh
	beaconUnlit *mlfbtSubmesh
}

func mlfbtNewMeshSet() *mlfbtMeshSet {
	return &mlfbtMeshSet{
		hullUpper:   &mlfbtSubmesh{},
		hullLower:   &mlfbtSubmesh{},
		woodOrTrim:  &mlfbtSubmesh{},
		rubber:      &mlfbtSubmesh{},
		metal:       &mlfbtSubmesh{},
		glass:       &mlfbtSubmesh{},
		reflective:  &mlfbtSubmesh{},
		beaconLit:   &mlfbtSubmesh{},
		beaconUnlit: &mlfbtSubmesh{},
	}
}

func (ms *mlfbtMeshSet) allSubmeshes() []*mlfbtSubmesh {
	return []*mlfbtSubmesh{
		ms.hullUpper,
		ms.hullLower,
		ms.woodOrTrim,
		ms.rubber,
		ms.metal,
		ms.glass,
		ms.reflective,
		ms.beaconLit,
		ms.beaconUnlit,
	}
}

// groundToZero shifts all vertices along Y so the minimum Y rests exactly at 0.
func (ms *mlfbtMeshSet) groundToZero() {
	minY := math.Inf(1)
	for _, s := range ms.allSubmeshes() {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(minY)
	for _, s := range ms.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].Y -= shift
		}
	}
}

type mlfbtPalette struct {
	upperColor  math3d.Vec4
	upperRough  float32
	upperMetal  float32
	lowerColor  math3d.Vec4
	lowerRough  float32
	lowerMetal  float32
	trimColor   math3d.Vec4
	trimRough   float32
	trimMetal   float32
	rubberColor math3d.Vec4
	rubberRough float32
	metalColor  math3d.Vec4
	metalRough  float32
	metalMetal  float32
	glassColor  math3d.Vec4
	glassRough  float32
	reflColor   math3d.Vec4
	beaconBase  math3d.Vec4
	beaconEmit  math3d.Vec3
	unlitBase   math3d.Vec4
}

func mlfbtPaletteForStyle(style string, rng *mlfbtRNG) mlfbtPalette {
	jitter := float32(rng.rangeF(-0.015, 0.015))
	clamp01 := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	v4 := func(r, g, b float32) math3d.Vec4 {
		return math3d.Vec4{X: clamp01(r), Y: clamp01(g), Z: clamp01(b), W: 1}
	}
	switch style {
	case "wooden":
		return mlfbtPalette{
			upperColor:  v4(0.92+jitter, 0.90+jitter, 0.85+jitter),
			upperRough:  0.52,
			upperMetal:  0.02,
			lowerColor:  v4(0.46+jitter, 0.16+jitter*0.5, 0.12),
			lowerRough:  0.60,
			lowerMetal:  0.04,
			trimColor:   v4(0.50+jitter, 0.30+jitter*0.5, 0.14),
			trimRough:   0.42,
			trimMetal:   0.04,
			rubberColor: v4(0.18, 0.17, 0.16),
			rubberRough: 0.85,
			metalColor:  v4(0.72, 0.56, 0.24), // maritime brass
			metalRough:  0.30,
			metalMetal:  0.86,
			glassColor:  v4(0.20, 0.30, 0.34),
			glassRough:  0.12,
			reflColor:   v4(0.78, 0.72, 0.56), // hemp rope / canvas
			beaconBase:  v4(1.0, 0.72, 0.18),
			beaconEmit:  math3d.Vec3{X: 2.6, Y: 1.35, Z: 0.22},
			unlitBase:   v4(0.34, 0.24, 0.12),
		}
	case "raft":
		return mlfbtPalette{
			upperColor:  v4(0.96+jitter*0.5, 0.30+jitter, 0.05), // SOLAS orange
			upperRough:  0.46,
			upperMetal:  0.02,
			lowerColor:  v4(0.16, 0.18, 0.21), // dark rubberized floor
			lowerRough:  0.76,
			lowerMetal:  0.04,
			trimColor:   v4(0.95+jitter*0.5, 0.74+jitter, 0.10), // high-vis yellow webbing/trim
			trimRough:   0.58,
			trimMetal:   0.02,
			rubberColor: v4(0.11, 0.12, 0.13),
			rubberRough: 0.82,
			metalColor:  v4(0.68, 0.71, 0.74),
			metalRough:  0.34,
			metalMetal:  0.82,
			glassColor:  v4(0.14, 0.24, 0.32),
			glassRough:  0.14,
			reflColor:   v4(0.93, 0.95, 0.97), // SOLAS retro-reflective tape
			beaconBase:  v4(1.0, 0.58, 0.10),
			beaconEmit:  math3d.Vec3{X: 3.0, Y: 1.20, Z: 0.14},
			unlitBase:   v4(0.38, 0.20, 0.10),
		}
	default: // solas
		return mlfbtPalette{
			upperColor:  v4(0.95+jitter*0.5, 0.28+jitter, 0.04), // SOLAS fiberglass orange
			upperRough:  0.28,
			upperMetal:  0.05,
			lowerColor:  v4(0.93+jitter*0.5, 0.94+jitter*0.5, 0.95), // marine white hull
			lowerRough:  0.32,
			lowerMetal:  0.04,
			trimColor:   v4(0.26, 0.30, 0.34), // industrial deck steel / hatch frame
			trimRough:   0.48,
			trimMetal:   0.55,
			rubberColor: v4(0.10, 0.11, 0.12), // heavy black fender rub-rail
			rubberRough: 0.84,
			metalColor:  v4(0.72, 0.75, 0.78), // galvanized steel davit hooks & prop
			metalRough:  0.32,
			metalMetal:  0.86,
			glassColor:  v4(0.08, 0.14, 0.22), // tinted cupola windows
			glassRough:  0.10,
			reflColor:   v4(0.94, 0.96, 0.98), // retro-reflective SOLAS tape
			beaconBase:  v4(1.0, 0.54, 0.08),
			beaconEmit:  math3d.Vec3{X: 3.2, Y: 1.15, Z: 0.12},
			unlitBase:   v4(0.36, 0.18, 0.08),
		}
	}
}

// mlfbtHullBeamFactor returns a smooth double-ended boat half-beam profile in [0, 1]
// for normalized longitudinal coordinate u in [-1, 1] (-1 = stern, +1 = bow).
func mlfbtHullBeamFactor(u float64, fullness float64) float64 {
	au := math.Abs(u)
	if au >= 1.0 {
		return 0.0
	}
	return math.Pow(1.0-math.Pow(au, fullness), 0.62)
}

// mlfbtAddDeckChocks builds a pair of deck cradle chocks (steel or timber) resting at y=0
// that cradle a double-ended hull at z = ±zPos.
func mlfbtAddDeckChocks(sub *mlfbtSubmesh, padSub *mlfbtSubmesh, beam, length, keelY, chockH float64, zFrac float64, isSteel bool) {
	chockZ := length * zFrac
	chockThick := math.Max(0.12, length*0.028)
	baseW := beam * 0.84
	baseH := math.Max(0.06, chockH*0.18)

	for _, sideZ := range []float64{-chockZ, chockZ} {
		// Grounded base sill beam
		sub.addBox(0, baseH*0.5, sideZ, baseW, baseH, chockThick*1.65)
		// Longitudinal deck mounting flange / bolts
		if isSteel {
			sub.addBox(-baseW*0.42, baseH*0.28, sideZ, baseW*0.14, baseH*0.55, chockThick*2.4)
			sub.addBox(baseW*0.42, baseH*0.28, sideZ, baseW*0.14, baseH*0.55, chockThick*2.4)
		}

		// Curved saddle cradle arms rising from baseH to support the bilges
		nSeg := 8
		for i := 0; i < nSeg; i++ {
			t0 := -1.0 + 2.0*float64(i)/float64(nSeg)
			t1 := -1.0 + 2.0*float64(i+1)/float64(nSeg)
			tm := 0.5 * (t0 + t1)
			x := tm * baseW * 0.46
			segW := (baseW * 0.92) / float64(nSeg) * 1.04
			// Cradle profile follows hull bilge curvature
			topY := keelY + chockH*0.95*tm*tm + chockH*0.08
			colH := topY - baseH
			if colH > 0.02 {
				sub.addBox(x, baseH+colH*0.5, sideZ, segW, colH, chockThick)
				// Protective rubber/felt saddle pad along the contact lip
				padSub.addBox(x, topY+0.015, sideZ, segW*0.96, 0.032, chockThick*1.12)
			}
		}

		// Diagonal gusset braces on outer edges
		for _, sx := range []float64{-1, 1} {
			p0 := mlfbtVec3{sx * baseW * 0.45, baseH, sideZ}
			p1 := mlfbtVec3{sx * baseW * 0.34, keelY + chockH*0.85, sideZ}
			sub.addBeam(p0, p1, chockThick*0.55, chockThick*0.55)
		}
	}

	// Longitudinal tie rails connecting the two chocks
	tieY := baseH * 0.55
	for _, sx := range []float64{-1, 1} {
		sub.addBox(sx*baseW*0.36, tieY, 0, chockThick*0.75, baseH*0.78, chockZ*2.0)
	}
}

// mlfbtAddGrabLines adds catenary-looped exterior grab ropes along port & starboard flanks.
func mlfbtAddGrabLines(ropeSub, cleatSub *mlfbtSubmesh, beam, length, railY float64, loops int, fullness float64) {
	if loops < 3 {
		loops = 3
	}
	zStart := -length * 0.36
	zEnd := length * 0.36
	sag := math.Max(0.08, beam*0.055)
	ropeR := math.Max(0.014, beam*0.0065)

	for _, side := range []float64{-1, 1} {
		for l := 0; l < loops; l++ {
			t0 := float64(l) / float64(loops)
			t1 := float64(l+1) / float64(loops)
			z0 := zStart + (zEnd-zStart)*t0
			z1 := zStart + (zEnd-zStart)*t1

			pts := make([]mlfbtVec3, 7)
			for k := 0; k < 7; k++ {
				tk := float64(k) / 6.0
				zk := z0 + (z1-z0)*tk
				u := zk / (length * 0.5)
				bf := mlfbtHullBeamFactor(u, fullness)
				xk := side * (beam*0.5*bf + ropeR*1.6)
				yk := railY - math.Sin(tk*math.Pi)*sag
				pts[k] = mlfbtVec3{xk, yk, zk}
			}
			ropeSub.addTubeSwept(pts, ropeR, 6, false)

			// Attachment fairlead patch / cleat at start of each loop
			u0 := z0 / (length * 0.5)
			x0 := side * (beam*0.5*mlfbtHullBeamFactor(u0, fullness) + ropeR*0.6)
			cleatSub.addBox(x0, railY, z0, ropeR*2.4, ropeR*2.8, ropeR*3.4)
			if l == loops-1 {
				u1 := z1 / (length * 0.5)
				x1 := side * (beam*0.5*mlfbtHullBeamFactor(u1, fullness) + ropeR*0.6)
				cleatSub.addBox(x1, railY, z1, ropeR*2.4, ropeR*2.8, ropeR*3.4)
			}
		}
	}
}

// mlfbtAddDavitHook adds a galvanized steel lifting post and forged hook ring.
func mlfbtAddDavitHook(metalSub *mlfbtSubmesh, zPos, baseY, hookH, scale float64) {
	postR := math.Max(0.028, scale*0.015)
	topY := baseY + hookH
	// Mounting base plate
	metalSub.addBox(0, baseY+postR*0.6, zPos, postR*4.5, postR*1.2, postR*5.0)
	// Vertical lifting post / shackle stem
	metalSub.addCylinder(mlfbtVec3{0, baseY, zPos}, mlfbtVec3{0, topY, zPos}, postR*1.15, postR*0.95, 10)
	// Lifting ring / hook eye oriented in YZ plane (normal along X)
	ringR := postR * 2.3
	metalSub.addTorusRing(mlfbtVec3{0, topY + ringR*0.75, zPos}, mlfbtVec3{1, 0, 0}, ringR, postR*0.62, 14, 8)
	// Release pin cross-bar
	metalSub.addCylinder(mlfbtVec3{-postR * 2.0, baseY + hookH*0.45, zPos}, mlfbtVec3{postR * 2.0, baseY + hookH*0.45, zPos}, postR*0.45, postR*0.45, 8)
}

// mlfbtAddStrobeBeacon adds a roof-mounted SOS distress strobe beacon (emissive if lit).
func mlfbtAddStrobeBeacon(ms *mlfbtMeshSet, pos mlfbtVec3, scale float64, lit bool) {
	baseR := math.Max(0.055, scale*0.032)
	baseH := baseR * 0.85
	ms.rubber.addCylinder(pos, mlfbtVec3{pos.x, pos.y + baseH, pos.z}, baseR*1.15, baseR, 12)
	lensPos := mlfbtVec3{pos.x, pos.y + baseH, pos.z}
	beaconSub := ms.beaconUnlit
	if lit {
		beaconSub = ms.beaconLit
	}
	beaconSub.addCylinder(lensPos, mlfbtVec3{pos.x, pos.y + baseH + baseR*1.3, pos.z}, baseR*0.85, baseR*0.78, 12)
	beaconSub.addEllipsoid(mlfbtVec3{pos.x, pos.y + baseH + baseR*1.3, pos.z}, baseR*0.78, baseR*0.62, baseR*0.78, 12, 6, true)
	// Protective metal guard ring
	ms.metal.addTorusRing(mlfbtVec3{pos.x, pos.y + baseH + baseR*0.95, pos.z}, mlfbtVec3{0, 1, 0}, baseR*1.10, baseR*0.14, 12, 6)
}

// mlfbtBuildSOLAS constructs a modern enclosed orange fiberglass SOLAS ship survival lifeboat.
func mlfbtBuildSOLAS(ms *mlfbtMeshSet, cfg mlfbtConfig, rng *mlfbtRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5

	chockLift := 0.0
	if cfg.chocks {
		chockLift = h * 0.16
	}

	keelY := chockLift
	hullH := (h - chockLift) * 0.44
	gunwaleY := keelY + hullH
	canopyH := (h - chockLift) * 0.38
	canopyTopY := gunwaleY + canopyH

	nStations := 22
	nLowerSegs := 12 // across lower hull from port gunwale -> keel -> starboard gunwale
	nUpperSegs := 14 // across enclosed canopy from starboard gunwale -> crown -> port gunwale

	lowerGrid := make([][]mlfbtVec3, nStations+1)
	upperGrid := make([][]mlfbtVec3, nStations+1)
	rubRailPts := make([]mlfbtVec3, 0, (nStations+1)*2)
	starboardRail := make([]mlfbtVec3, nStations+1)
	portRail := make([]mlfbtVec3, nStations+1)

	for i := 0; i <= nStations; i++ {
		u := -1.0 + 2.0*float64(i)/float64(nStations)
		z := u * halfD
		bf := mlfbtHullBeamFactor(u, 2.35)
		// Slight bow/stern sheer lift
		sheer := (u * u) * hullH * 0.14
		keelRise := math.Pow(math.Abs(u), 3.2) * hullH * 0.58
		yKeel := keelY + keelRise
		yGun := gunwaleY + sheer
		bw := halfW * bf

		// Lower hull cross-section (port gunwale -> bottom keel -> starboard gunwale)
		lowRow := make([]mlfbtVec3, nLowerSegs+1)
		for j := 0; j <= nLowerSegs; j++ {
			// ang goes from pi (port) through -pi/2 (bottom) to 0 (starboard) -> use s in [-1, 1]
			s := -1.0 + 2.0*float64(j)/float64(nLowerSegs)
			ang := (s - 1.0) * math.Pi * 0.5 // -pi .. 0 (at s=-1: -pi port; s=0: -pi/2 keel; s=1: 0 stbd)
			x := math.Cos(ang) * bw
			// Bilge fullness
			yNorm := 1.0 + math.Sin(ang) // 1 at gunwale, 0 at keel
			y := yKeel + (yGun-yKeel)*math.Pow(yNorm, 0.78)
			lowRow[j] = mlfbtVec3{x, y, z}
		}
		lowerGrid[i] = lowRow

		// Enclosed orange canopy cross-section (starboard gunwale -> roof crown -> port gunwale)
		canopyFactor := math.Pow(math.Max(0, 1.0-math.Pow(math.Abs(u), 2.8)), 0.52)
		yCrown := yGun + canopyH*canopyFactor
		upRow := make([]mlfbtVec3, nUpperSegs+1)
		for j := 0; j <= nUpperSegs; j++ {
			t := float64(j) / float64(nUpperSegs)
			ang := t * math.Pi // 0 (stbd) -> pi/2 (crown) -> pi (port)
			// Slightly flattened dome sides with rounded shoulders
			cx := math.Cos(ang)
			sy := math.Sin(ang)
			x := cx * bw * (0.96 + 0.04*math.Abs(cx))
			y := yGun + (yCrown-yGun)*math.Pow(sy, 0.72)
			upRow[j] = mlfbtVec3{x, y, z}
		}
		upperGrid[i] = upRow

		starboardRail[i] = mlfbtVec3{bw * 1.01, yGun, z}
		portRail[i] = mlfbtVec3{-bw * 1.01, yGun, z}
	}

	// Loft lower white fiberglass hull & upper orange enclosed canopy
	ms.hullLower.addLoftGrid(lowerGrid, false)
	ms.hullUpper.addLoftGrid(upperGrid, false)

	// Heavy black perimeter rubber fender rub-rail
	for i := 0; i <= nStations; i++ {
		rubRailPts = append(rubRailPts, starboardRail[i])
	}
	for i := nStations - 1; i >= 1; i-- {
		rubRailPts = append(rubRailPts, portRail[i])
	}
	rubR := math.Max(0.042, w*0.022)
	ms.rubber.addTubeSwept(rubRailPts, rubR, 8, true)

	// Keel bar & stern skeg
	ms.hullLower.addBox(0, keelY+hullH*0.04, 0, w*0.06, hullH*0.09, d*0.64)
	ms.metal.addBox(0, keelY+hullH*0.015, 0, w*0.045, hullH*0.03, d*0.60)

	// Raised aft helmsman cupola / conning tower
	cupolaZ := -d * 0.23
	cupolaW := w * 0.44
	cupolaD := d * 0.16
	cupolaBaseY := canopyTopY - canopyH*0.24
	cupolaH := (h - chockLift) * 0.24
	// Cupola collar & orange hood
	ms.hullUpper.addBox(0, cupolaBaseY+cupolaH*0.42, cupolaZ, cupolaW, cupolaH*0.84, cupolaD)
	ms.hullUpper.addEllipsoid(mlfbtVec3{0, cupolaBaseY + cupolaH*0.82, cupolaZ}, cupolaW*0.52, cupolaH*0.26, cupolaD*0.52, 14, 6, true)

	// Tinted cupola navigation windows (forward, port, starboard, aft)
	winY := cupolaBaseY + cupolaH*0.52
	winH := cupolaH * 0.34
	ms.glass.addBox(0, winY, cupolaZ+cupolaD*0.505, cupolaW*0.76, winH, 0.03)
	ms.glass.addBox(0, winY, cupolaZ-cupolaD*0.505, cupolaW*0.64, winH*0.88, 0.03)
	for _, sx := range []float64{-1, 1} {
		ms.glass.addBox(sx*cupolaW*0.505, winY, cupolaZ, 0.03, winH, cupolaD*0.68)
		// Window rubber gaskets
		ms.rubber.addBox(sx*cupolaW*0.502, winY+winH*0.52, cupolaZ, 0.04, 0.022, cupolaD*0.74)
		ms.rubber.addBox(sx*cupolaW*0.502, winY-winH*0.52, cupolaZ, 0.04, 0.022, cupolaD*0.74)
	}
	ms.rubber.addBox(0, winY+winH*0.52, cupolaZ+cupolaD*0.502, cupolaW*0.82, 0.024, 0.04)
	ms.rubber.addBox(0, winY-winH*0.52, cupolaZ+cupolaD*0.502, cupolaW*0.82, 0.024, 0.04)

	// Side boarding hatches (port & starboard amidships)
	hatchZ := d * 0.08
	hatchW := d * 0.14
	hatchH := canopyH * 0.62
	hatchY := gunwaleY + canopyH*0.36
	for _, sx := range []float64{-1, 1} {
		hx := sx * halfW * 0.87
		ms.rubber.addBox(hx, hatchY, hatchZ, 0.055, hatchH*1.08, hatchW*1.08)
		ms.trimOrDoorSOLAS(hx+sx*0.015, hatchY, hatchZ, hatchH, hatchW, sx)
		// Small circular porthole window on the hatch
		ms.glass.addCylinder(
			mlfbtVec3{hx, hatchY + hatchH*0.16, hatchZ},
			mlfbtVec3{hx + sx*0.048, hatchY + hatchH*0.16, hatchZ},
			hatchW*0.16, hatchW*0.16, 12,
		)
	}

	// Retro-reflective SOLAS silver-white visibility strips along canopy roof & flanks
	stripW := math.Max(0.055, d*0.012)
	for _, zFrac := range []float64{-0.10, 0.02, 0.22, 0.34} {
		sz := d * zFrac
		u := sz / halfD
		bf := mlfbtHullBeamFactor(u, 2.35)
		cf := math.Pow(math.Max(0, 1.0-math.Pow(math.Abs(u), 2.8)), 0.52)
		yTop := gunwaleY + (u*u)*hullH*0.14 + canopyH*cf + 0.008
		ms.reflective.addBox(0, yTop, sz, halfW*bf*0.72, 0.018, stripW)
		for _, sx := range []float64{-1, 1} {
			ms.reflective.addBox(sx*halfW*bf*0.78, gunwaleY+canopyH*cf*0.52, sz, 0.022, canopyH*0.26, stripW)
		}
	}

	// Exterior side grab-lines along hull flanks
	mlfbtAddGrabLines(ms.reflective, ms.rubber, w, d, gunwaleY-hullH*0.14, 5, 2.35)

	// Twin galvanized steel davit lifting hooks (bow & stern)
	for _, zFrac := range []float64{-0.41, 0.41} {
		hz := d * zFrac
		u := hz / halfD
		cf := math.Pow(math.Max(0, 1.0-math.Pow(math.Abs(u), 2.8)), 0.52)
		baseY := gunwaleY + (u*u)*hullH*0.14 + canopyH*cf*0.72
		mlfbtAddDavitHook(ms.metal, hz, baseY, h*0.13, w)
	}

	// Stern Kort-nozzle shrouded propeller & rudder blade
	sternZ := -halfD * 0.88
	propY := keelY + hullH*0.30
	nozzleR := math.Min(hullH*0.28, w*0.13)
	ms.metal.addTorusRing(mlfbtVec3{0, propY, sternZ}, mlfbtVec3{0, 0, 1}, nozzleR, nozzleR*0.18, 16, 8)
	// Propeller hub & 3 blades
	ms.metal.addCylinder(mlfbtVec3{0, propY, sternZ + nozzleR*0.75}, mlfbtVec3{0, propY, sternZ - nozzleR*0.28}, nozzleR*0.22, nozzleR*0.12, 10)
	for b := 0; b < 3; b++ {
		ang := float64(b)*2.0*math.Pi/3.0 + rng.rangeF(-0.1, 0.1)
		tip := mlfbtVec3{math.Cos(ang) * nozzleR * 0.82, propY + math.Sin(ang)*nozzleR*0.82, sternZ}
		ms.metal.addBeam(mlfbtVec3{0, propY, sternZ}, tip, nozzleR*0.24, nozzleR*0.08)
	}
	// Rudder blade behind nozzle
	ms.metal.addBox(0, propY+nozzleR*0.15, sternZ-nozzleR*0.65, 0.04, nozzleR*2.0, nozzleR*0.95)

	// Roof-mounted SOS distress strobe beacon & VHF whip antenna on cupola crown
	beaconPos := mlfbtVec3{0, cupolaBaseY + cupolaH*1.04, cupolaZ}
	mlfbtAddStrobeBeacon(ms, beaconPos, w, cfg.lit)
	antBase := mlfbtVec3{cupolaW * 0.34, cupolaBaseY + cupolaH*0.82, cupolaZ - cupolaD*0.25}
	ms.metal.addCylinder(antBase, mlfbtVec3{antBase.x, antBase.y + h*0.24, antBase.z}, 0.014, 0.005, 8)

	// Optional steel deck support cradle chocks
	if cfg.chocks {
		mlfbtAddDeckChocks(ms.metal, ms.rubber, w, d, keelY, chockLift, 0.25, true)
	}
}

func (ms *mlfbtMeshSet) trimOrDoorSOLAS(x, y, z, hatchH, hatchW, sx float64) {
	ms.woodOrTrim.addBox(x, y, z, 0.036, hatchH*0.94, hatchW*0.94)
	// Grab handle bar
	ms.metal.addCylinder(
		mlfbtVec3{x + sx*0.032, y - hatchH*0.12, z + hatchW*0.28},
		mlfbtVec3{x + sx*0.032, y + hatchH*0.12, z + hatchW*0.28},
		0.014, 0.014, 8,
	)
}

// mlfbtBuildWooden constructs a classic double-ended ocean-liner clinker wooden open lifeboat.
func mlfbtBuildWooden(ms *mlfbtMeshSet, cfg mlfbtConfig, rng *mlfbtRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5

	chockLift := 0.0
	if cfg.chocks {
		chockLift = h * 0.22
	}

	keelY := chockLift
	hullH := (h - chockLift) * 0.78
	gunwaleY := keelY + hullH
	fullness := 2.15

	nStations := 24
	nHalfSegs := 10 // per side from keel up to gunwale (with clinker strake overlap steps)

	lowerOut := make([][]mlfbtVec3, nStations+1)
	upperOut := make([][]mlfbtVec3, nStations+1)
	innerGrid := make([][]mlfbtVec3, nStations+1)
	starboardGun := make([]mlfbtVec3, nStations+1)
	portGun := make([]mlfbtVec3, nStations+1)

	wallThick := math.Max(0.045, w*0.025)
	splitIdx := 4 // lower 4 strakes antifouling paint, upper 6 strakes white clinker planks

	for i := 0; i <= nStations; i++ {
		u := -1.0 + 2.0*float64(i)/float64(nStations)
		z := u * halfD
		bf := mlfbtHullBeamFactor(u, fullness)
		sheer := (u * u) * hullH * 0.24
		keelRise := math.Pow(math.Abs(u), 3.6) * hullH * 0.52
		yKeel := keelY + keelRise
		yGun := gunwaleY + sheer
		bw := halfW * bf

		// Build full cross-section from port gunwale -> keel -> starboard gunwale
		totalSegs := nHalfSegs * 2
		fullOuter := make([]mlfbtVec3, totalSegs+1)
		fullInner := make([]mlfbtVec3, totalSegs+1)

		for j := 0; j <= totalSegs; j++ {
			s := -1.0 + 2.0*float64(j)/float64(totalSegs) // -1 port, 0 keel, +1 stbd
			ang := (s - 1.0) * math.Pi * 0.5
			absS := math.Abs(s)
			// Clinker lapstrake step modulation
			strakeRidge := 0.0
			if bw > 0.08 && absS > 0.08 && absS < 0.96 {
				strakeRidge = 0.012 * math.Sin(absS*6.0*math.Pi) * bf
			}
			x := math.Cos(ang) * (bw + strakeRidge)
			yNorm := 1.0 + math.Sin(ang)
			y := yKeel + (yGun-yKeel)*math.Pow(yNorm, 0.84)
			fullOuter[j] = mlfbtVec3{x, y, z}

			// Inner plank lining offset inward
			inBW := math.Max(0, bw-wallThick)
			ix := math.Cos(ang) * inBW
			iy := math.Min(yGun, y+wallThick*0.65*(1.0-yNorm))
			fullInner[j] = mlfbtVec3{ix, iy, z}
		}

		// Split outer hull into antifouling bottom (lowerOut) and white clinker topsides (upperOut)
		lowStart := nHalfSegs - splitIdx
		lowEnd := nHalfSegs + splitIdx
		lowerOut[i] = fullOuter[lowStart : lowEnd+1]

		// Upper outer has port strip + starboard strip; store full outer above split by building two strips cleanly
		upperOut[i] = fullOuter
		innerGrid[i] = fullInner

		starboardGun[i] = fullOuter[totalSegs]
		portGun[i] = fullOuter[0]
	}

	// Loft antifouling bottom
	ms.hullLower.addLoftGrid(lowerOut, false)

	// Loft port & starboard white clinker topsides
	portTop := make([][]mlfbtVec3, nStations+1)
	stbdTop := make([][]mlfbtVec3, nStations+1)
	lowStart := nHalfSegs - splitIdx
	lowEnd := nHalfSegs + splitIdx
	for i := 0; i <= nStations; i++ {
		portTop[i] = upperOut[i][:lowStart+1]
		stbdTop[i] = upperOut[i][lowEnd:]
	}
	ms.hullUpper.addLoftGrid(portTop, false)
	ms.hullUpper.addLoftGrid(stbdTop, false)

	// Loft inner wooden planking (flipped winding to face inward)
	ms.woodOrTrim.addLoftGrid(innerGrid, true)

	// Varnished mahogany gunwale sheer rails wrapping both sides
	gunR := math.Max(0.036, w*0.020)
	ms.woodOrTrim.addTubeSwept(starboardGun, gunR, 8, false)
	ms.woodOrTrim.addTubeSwept(portGun, gunR, 8, false)

	// Oak keel timber, bow stem post & stern post
	ms.woodOrTrim.addBox(0, keelY+hullH*0.035, 0, w*0.055, hullH*0.08, d*0.72)
	for _, endSign := range []float64{-1, 1} {
		pBot := mlfbtVec3{0, keelY + hullH*0.12, endSign * halfD * 0.86}
		pTop := mlfbtVec3{0, gunwaleY + hullH*0.26, endSign * halfD * 0.99}
		ms.woodOrTrim.addBeam(pBot, pTop, w*0.05, w*0.07)
	}

	// Interior slatted duckboard floorboards along the bottom
	floorY := keelY + hullH*0.22
	for s := -2; s <= 2; s++ {
		fx := float64(s) * w * 0.11
		ms.woodOrTrim.addBox(fx, floorY, 0, w*0.085, 0.032, d*0.58)
	}

	// Cross-beam rowing thwarts (varnished wooden benches)
	thwartY := keelY + hullH*0.66
	thwartFracs := []float64{-0.28, -0.14, 0.0, 0.14, 0.28}
	for _, zf := range thwartFracs {
		tz := d * zf
		u := tz / halfD
		bf := mlfbtHullBeamFactor(u, fullness)
		tw := (w * bf) - wallThick*2.6
		if tw > 0.3 {
			ms.woodOrTrim.addBox(0, thwartY, tz, tw, 0.048, d*0.048)
			// Under-thwart knees / vertical stanchion support
			ms.woodOrTrim.addBox(0, (floorY+thwartY)*0.5, tz, 0.055, thwartY-floorY, 0.055)
		}
	}

	// Bow & stern triangular buoyancy deck locker platforms
	for _, endSign := range []float64{-1, 1} {
		dz := endSign * d * 0.38
		u := dz / halfD
		bf := mlfbtHullBeamFactor(u, fullness)
		ms.woodOrTrim.addBox(0, thwartY+0.04, dz, w*bf*0.68, 0.045, d*0.11)
	}

	// Stowed wooden oars resting along port & starboard thwarts + brass oarlocks
	oarLen := d * 0.50
	for _, sx := range []float64{-1, 1} {
		ox := sx * w * 0.24
		oy := thwartY + 0.055
		// Oar shaft
		ms.woodOrTrim.addCylinder(
			mlfbtVec3{ox, oy, -oarLen * 0.48},
			mlfbtVec3{ox, oy, oarLen * 0.34},
			0.022, 0.018, 8,
		)
		// Flat oar blade
		ms.woodOrTrim.addBox(ox, oy, oarLen*0.44, 0.11, 0.018, oarLen*0.26)

		// Brass oarlock sockets on gunwale
		for _, zf := range []float64{-0.18, 0.0, 0.18} {
			oz := d * zf
			u := oz / halfD
			bf := mlfbtHullBeamFactor(u, fullness)
			gx := sx * halfW * bf
			gy := gunwaleY + (u*u)*hullH*0.24 + gunR*0.9
			ms.metal.addCylinder(mlfbtVec3{gx, gy, oz}, mlfbtVec3{gx, gy + 0.075, oz}, 0.014, 0.014, 8)
			ms.metal.addTorusRing(mlfbtVec3{gx, gy + 0.09, oz}, mlfbtVec3{0, 0, 1}, 0.032, 0.008, 10, 6)
		}
	}

	// Maritime wooden water keg / breaker cask with brass hoops near bow
	kegZ := d * 0.21
	kegY := floorY + 0.15
	kegR := math.Min(0.14, w*0.065)
	kegL := kegR * 2.4
	ms.woodOrTrim.addCylinder(mlfbtVec3{-kegL * 0.5, kegY, kegZ}, mlfbtVec3{kegL * 0.5, kegY, kegZ}, kegR, kegR, 12)
	for _, hx := range []float64{-0.32, 0.32} {
		ms.metal.addCylinder(
			mlfbtVec3{kegL*hx - 0.015, kegY, kegZ},
			mlfbtVec3{kegL*hx + 0.015, kegY, kegZ},
			kegR*1.04, kegR*1.04, 12,
		)
	}

	// Coiled bow painter rope
	ms.reflective.addTorusRing(mlfbtVec3{0, thwartY + 0.085, d * 0.36}, mlfbtVec3{0, 1, 0}, w*0.09, 0.024, 14, 8)

	// Exterior side grab-rope loops
	mlfbtAddGrabLines(ms.reflective, ms.metal, w, d, gunwaleY-hullH*0.08, 5, fullness)

	// Twin davit lifting rings (bow & stern)
	for _, zFrac := range []float64{-0.43, 0.43} {
		hz := d * zFrac
		u := hz / halfD
		baseY := thwartY + 0.04 + (u*u)*hullH*0.18
		mlfbtAddDavitHook(ms.metal, hz, baseY, h*0.16, w)
	}

	// Classic wooden/brass stern rudder blade & tiller
	rudderZ := -halfD * 0.96
	rudderH := hullH * 0.72
	ms.woodOrTrim.addBox(0, keelY+rudderH*0.62, rudderZ-0.12, 0.042, rudderH, 0.28)
	// Brass pintle straps
	ms.metal.addBox(0, keelY+rudderH*0.85, rudderZ-0.06, 0.054, 0.04, 0.18)
	ms.metal.addBox(0, keelY+rudderH*0.40, rudderZ-0.06, 0.054, 0.04, 0.18)
	// Tiller handle extending forward
	tillerY := gunwaleY + hullH*0.24
	ms.woodOrTrim.addCylinder(
		mlfbtVec3{0, tillerY, rudderZ - 0.04},
		mlfbtVec3{0, tillerY + 0.04, rudderZ + d*0.14},
		0.024, 0.018, 8,
	)

	// Short stern distress signal staff with marine lantern beacon
	staffZ := -d*0.35 + rng.rangeF(-0.02, 0.02)
	staffBaseY := thwartY + 0.04
	staffTopY := gunwaleY + (h-chockLift)*0.24
	ms.metal.addCylinder(mlfbtVec3{0, staffBaseY, staffZ}, mlfbtVec3{0, staffTopY, staffZ}, 0.018, 0.014, 8)
	mlfbtAddStrobeBeacon(ms, mlfbtVec3{0, staffTopY, staffZ}, w*0.85, cfg.lit)

	// Optional timber deck support chocks
	if cfg.chocks {
		mlfbtAddDeckChocks(ms.woodOrTrim, ms.rubber, w, d, keelY, chockLift, 0.24, false)
	}
}

// mlfbtBuildRaft constructs an inflatable oval/octagonal maritime emergency rescue life raft.
func mlfbtBuildRaft(ms *mlfbtMeshSet, cfg mlfbtConfig, rng *mlfbtRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5

	chockLift := 0.0
	if cfg.chocks {
		chockLift = h * 0.12
	}

	tubeR := math.Min(w, d) * 0.115
	ringRX := math.Max(tubeR*1.4, halfW-tubeR)
	ringRZ := math.Max(tubeR*1.4, halfD-tubeR)

	baseY := chockLift
	lowerTubeY := baseY + tubeR
	upperTubeY := lowerTubeY + tubeR*1.58

	// 12-sided rounded octagonal/oval buoyancy tube loop
	nSegs := 16
	lowerPts := make([]mlfbtVec3, nSegs)
	upperPts := make([]mlfbtVec3, nSegs)
	rubPts := make([]mlfbtVec3, nSegs)

	for i := 0; i < nSegs; i++ {
		ang := float64(i) / float64(nSegs) * 2.0 * math.Pi
		// Superellipse shaping gives classic faceted inflatable maritime raft profile
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx := math.Copysign(math.Pow(math.Abs(ca), 0.84), ca)
		sz := math.Copysign(math.Pow(math.Abs(sa), 0.84), sa)
		px := sx * ringRX
		pz := sz * ringRZ
		lowerPts[i] = mlfbtVec3{px, lowerTubeY, pz}
		upperPts[i] = mlfbtVec3{px, upperTubeY, pz}
		rubPts[i] = mlfbtVec3{px * (1.0 + (tubeR*0.98)/ringRX), (lowerTubeY + upperTubeY) * 0.5, pz * (1.0 + (tubeR*0.98)/ringRZ)}
	}

	// Twin stacked high-visibility orange buoyancy tubes
	ms.hullUpper.addTubeSwept(lowerPts, tubeR, 12, true)
	ms.hullUpper.addTubeSwept(upperPts, tubeR*0.94, 12, true)

	// Heavy black rubber rub-strake bumper around the outer waist seam
	ms.rubber.addTubeSwept(rubPts, tubeR*0.20, 8, true)

	// Inflatable insulated dark floor deck
	floorThick := tubeR * 0.42
	ms.hullLower.addCylinder(
		mlfbtVec3{0, baseY + floorThick*0.15, 0},
		mlfbtVec3{0, baseY + floorThick, 0},
		math.Min(ringRX, ringRZ)*0.96, math.Min(ringRX, ringRZ)*0.96, 16,
	)
	// Floor oval extension along Z when depth > width
	if ringRZ > ringRX*1.05 {
		ms.hullLower.addBox(0, baseY+floorThick*0.58, 0, ringRX*1.75, floorThick*0.85, (ringRZ-ringRX)*1.95)
	}

	// Arched survival canopy tent supported by inflatable tubular ribs
	canopyBaseY := upperTubeY + tubeR*0.55
	canopyPeakY := math.Max(canopyBaseY+tubeR*1.8, h)
	canopyH := canopyPeakY - canopyBaseY

	// Inflatable arch ribs (crossed longitudinal & transverse arches)
	archR := tubeR * 0.30
	archSteps := 12
	for _, zOff := range []float64{-ringRZ * 0.36, 0.0, ringRZ * 0.36} {
		ribPts := make([]mlfbtVec3, archSteps+1)
		zScale := math.Sqrt(math.Max(0.25, 1.0-(zOff/ringRZ)*(zOff/ringRZ)*0.55))
		for k := 0; k <= archSteps; k++ {
			ang := float64(k) / float64(archSteps) * math.Pi
			rx := math.Cos(ang) * ringRX * 0.95 * zScale
			ry := canopyBaseY + math.Sin(ang)*canopyH*zScale
			ribPts[k] = mlfbtVec3{rx, ry, zOff}
		}
		ms.hullUpper.addTubeSwept(ribPts, archR, 8, false)
	}

	// Lofted canopy tent skin over the arched frame (leaving a boarding entrance on +Z)
	nCanopyV := 8
	canopyGrid := make([][]mlfbtVec3, nCanopyV+1)
	for iv := 0; iv <= nCanopyV; iv++ {
		tv := float64(iv) / float64(nCanopyV) // 0 = base ring, 1 = apex
		angElev := tv * math.Pi * 0.5
		radScale := math.Cos(angElev)
		y := canopyBaseY + math.Sin(angElev)*canopyH
		row := make([]mlfbtVec3, nSegs+1)
		for iu := 0; iu <= nSegs; iu++ {
			// Skip front boarding door opening near ang = pi/2 (+Z) on lower half of canopy
			idx := iu % nSegs
			ang := float64(idx) / float64(nSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sx := math.Copysign(math.Pow(math.Abs(ca), 0.84), ca)
			sz := math.Copysign(math.Pow(math.Abs(sa), 0.84), sa)
			px := sx * ringRX * 0.98 * radScale
			pz := sz * ringRZ * 0.98 * radScale
			row[iu] = mlfbtVec3{px, y, pz}
		}
		canopyGrid[iv] = row
	}
	// Add canopy quads except the front entrance arch cutout (+Z, lower tiers)
	for iv := 0; iv < nCanopyV; iv++ {
		u0 := float64(iv) / float64(nCanopyV)
		u1 := float64(iv+1) / float64(nCanopyV)
		for iu := 0; iu < nSegs; iu++ {
			angMid := (float64(iu) + 0.5) / float64(nSegs) * 2.0 * math.Pi
			isFrontDoor := iv < 4 && math.Abs(angMid-math.Pi*0.5) < 0.42
			if isFrontDoor {
				continue
			}
			v0 := float64(iu) / float64(nSegs)
			v1 := float64(iu+1) / float64(nSegs)
			a := canopyGrid[iv][iu]
			b := canopyGrid[iv][iu+1]
			c := canopyGrid[iv+1][iu+1]
			d := canopyGrid[iv+1][iu]
			ms.hullUpper.addQuadFlat(a, d, c, b, u0, v0, u1, v1)
		}
	}

	// Rolled-up entrance doorway flap & boarding webbing ladder at +Z
	doorY := canopyBaseY + canopyH*0.56
	doorZ := ringRZ * 0.84
	ms.woodOrTrim.addCylinder(
		mlfbtVec3{-ringRX * 0.36, doorY, doorZ},
		mlfbtVec3{ringRX * 0.36, doorY, doorZ},
		tubeR*0.24, tubeR*0.24, 10,
	)
	// Rear lookout porthole window on -Z canopy slope
	ms.glass.addBox(0, canopyBaseY+canopyH*0.38, -ringRZ*0.84, ringRX*0.36, canopyH*0.24, 0.04)
	ms.rubber.addBox(0, canopyBaseY+canopyH*0.38, -ringRZ*0.83, ringRX*0.42, canopyH*0.28, 0.03)

	// Boarding ladder webbing straps hanging over the +Z buoyancy tubes
	ladZ := ringRZ + tubeR*0.92
	for _, sx := range []float64{-1, 1} {
		ms.woodOrTrim.addBox(sx*ringRX*0.22, lowerTubeY+tubeR*0.45, ladZ, 0.055, tubeR*2.2, 0.025)
	}
	for _, ry := range []float64{baseY + tubeR*0.35, lowerTubeY + tubeR*0.45, upperTubeY + tubeR*0.15} {
		ms.woodOrTrim.addBox(0, ry, ladZ+0.015, ringRX*0.48, 0.045, 0.028)
	}

	// Retro-reflective SOLAS tape strips on canopy crown & buoyancy tubes
	for _, ang := range []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca * ringRX * 0.52
		rz := sa * ringRZ * 0.52
		ms.reflective.addBox(rx, canopyBaseY+canopyH*0.84, rz, 0.24, 0.03, 0.09)
	}
	for _, sx := range []float64{-1, 1} {
		ms.reflective.addBox(sx*(ringRX+tubeR*0.92), upperTubeY+tubeR*0.25, 0, 0.025, 0.08, ringRZ*0.58)
	}

	// Perimeter grab-line rope loops threaded through rubber D-ring patches around upper tube
	ropeR := math.Max(0.014, tubeR*0.085)
	for i := 0; i < nSegs; i += 2 {
		p0 := upperPts[i]
		p1 := upperPts[(i+2)%nSegs]
		// Offset outward on the tube flank
		out0 := mlfbtUnit(mlfbtVec3{p0.x, 0, p0.z})
		out1 := mlfbtUnit(mlfbtVec3{p1.x, 0, p1.z})
		a := mlfbtAdd(p0, mlfbtScaleVec(out0, tubeR*0.98))
		b := mlfbtAdd(p1, mlfbtScaleVec(out1, tubeR*0.98))

		// Rubber patch at anchor point
		ms.rubber.addBox(a.x, a.y, a.z, ropeR*3.6, ropeR*3.6, ropeR*3.6)

		loopPts := make([]mlfbtVec3, 6)
		for k := 0; k < 6; k++ {
			tk := float64(k) / 5.0
			mid := mlfbtAdd(mlfbtScaleVec(a, 1.0-tk), mlfbtScaleVec(b, tk))
			outMid := mlfbtUnit(mlfbtVec3{mid.x, 0, mid.z})
			mid = mlfbtAdd(mid, mlfbtScaleVec(outMid, math.Sin(tk*math.Pi)*tubeR*0.22))
			mid.y -= math.Sin(tk*math.Pi) * tubeR * 0.42
			loopPts[k] = mid
		}
		ms.reflective.addTubeSwept(loopPts, ropeR, 6, false)
	}

	// Top apex SOS locator strobe beacon
	beaconPos := mlfbtVec3{rng.rangeF(-0.01, 0.01), canopyPeakY, 0}
	mlfbtAddStrobeBeacon(ms, beaconPos, w*0.9, cfg.lit)

	// Optional low deck cradle / stowage chocks beneath the raft floor
	if cfg.chocks {
		chockW := ringRX * 1.45
		chockD := ringRZ * 0.16
		for _, sz := range []float64{-ringRZ * 0.42, ringRZ * 0.42} {
			ms.metal.addBox(0, chockLift*0.5, sz, chockW, chockLift, chockD)
			ms.rubber.addBox(0, chockLift+0.012, sz, chockW*0.96, 0.025, chockD*1.08)
		}
		for _, sx := range []float64{-1, 1} {
			ms.metal.addBox(sx*chockW*0.42, chockLift*0.32, 0, chockD*0.65, chockLift*0.64, ringRZ*0.84)
		}
	}
}

func mlfbtBuild(opts mlfbtOptions) (*scenemodel.Built, mlfbtReport, error) {
	cfg, err := mlfbtResolveConfig(opts)
	if err != nil {
		return nil, mlfbtReport{}, err
	}

	rng := mlfbtNewRNG(cfg.seed)
	ms := mlfbtNewMeshSet()
	pal := mlfbtPaletteForStyle(cfg.style, rng)

	switch cfg.style {
	case "solas":
		mlfbtBuildSOLAS(ms, cfg, rng)
	case "wooden":
		mlfbtBuildWooden(ms, cfg, rng)
	case "raft":
		mlfbtBuildRaft(ms, cfg, rng)
	}

	ms.groundToZero()

	type matDef struct {
		sub      *mlfbtSubmesh
		mat      scenemodel.Material
		emissive bool
	}
	matDefs := []matDef{
		{
			sub: ms.hullUpper,
			mat: scenemodel.Material{
				Name:      "lifeboat_hull_upper",
				BaseColor: pal.upperColor,
				Roughness: pal.upperRough,
				Metallic:  pal.upperMetal,
			},
		},
		{
			sub: ms.hullLower,
			mat: scenemodel.Material{
				Name:      "lifeboat_hull_lower",
				BaseColor: pal.lowerColor,
				Roughness: pal.lowerRough,
				Metallic:  pal.lowerMetal,
			},
		},
		{
			sub: ms.woodOrTrim,
			mat: scenemodel.Material{
				Name:      "lifeboat_trim",
				BaseColor: pal.trimColor,
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "lifeboat_rubber",
				BaseColor: pal.rubberColor,
				Roughness: pal.rubberRough,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.metal,
			mat: scenemodel.Material{
				Name:      "lifeboat_metal",
				BaseColor: pal.metalColor,
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "lifeboat_glass",
				BaseColor: pal.glassColor,
				Roughness: pal.glassRough,
				Metallic:  0.15,
			},
		},
		{
			sub: ms.reflective,
			mat: scenemodel.Material{
				Name:      "lifeboat_reflective",
				BaseColor: pal.reflColor,
				Roughness: 0.28,
				Metallic:  0.32,
			},
		},
		{
			sub: ms.beaconLit,
			mat: scenemodel.Material{
				Name:      "lifeboat_beacon_emissive",
				BaseColor: pal.beaconBase,
				Emissive:  pal.beaconEmit,
				Roughness: 0.18,
				Metallic:  0.05,
			},
			emissive: true,
		},
		{
			sub: ms.beaconUnlit,
			mat: scenemodel.Material{
				Name:      "lifeboat_beacon_unlit",
				BaseColor: pal.unlitBase,
				Roughness: 0.24,
				Metallic:  0.08,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lifeboat")
	if err := root.AddChild(node); err != nil {
		return nil, mlfbtReport{}, fmt.Errorf("gen mesh lifeboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lifeboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lifeboat",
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

	rep := mlfbtReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Chocks:      cfg.chocks,
		Lit:         cfg.lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mlfbtCleanVec3(bMin),
		BoundsMax:   mlfbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlfbtCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return out
}

func mlfbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mlfbt-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func mlfbtWriteGLB(outPath string, opts mlfbtOptions) (mlfbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlfbtReport{}, errors.New("gen mesh lifeboat: output path is required")
	}

	built, rep, err := mlfbtBuild(opts)
	if err != nil {
		return mlfbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlfbtReport{}, fmt.Errorf("gen mesh lifeboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlfbtReport{}, fmt.Errorf("gen mesh lifeboat: mkdir: %w", err)
	}
	if err := mlfbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlfbtReport{}, fmt.Errorf("gen mesh lifeboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
