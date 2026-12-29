package meshti

import (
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

const (
	mtkiDefaultStyle = "idol"
	mtkiDefaultSeed  = int64(1)
	mtkiDefaultLit   = true
)

var MeshtikiCommand = &clikit.Command{
	Name:    "meshtiki",
	Summary: "Generate procedural tropical island carved tiki idol statue, bamboo tiki torch stand, and beachfront tiki hut bar GLBs",
	Define:  mtkiDefine,
}

type mtkiOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
	Lit    bool
}

type mtkiReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Lit       bool       `json:"lit"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mtkiResult struct {
	clikit.Result
	mtkiReport
}

func mtkiDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "torch":
		return 0.44, 0.44, 2.15
	case "bar":
		return 3.20, 2.20, 2.85
	default:
		return 1.15, 0.95, 2.65
	}
}

func mtkiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		lit     bool
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtkiDefaultStyle, "tiki prop `style`: idol, torch, or bar; kiln gen mesh torch makes torches to hold or hang on a wall")
	fs.Float64Var(&width, "width", 0, "overall target `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall target `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall target `height` in meters (0 uses style default)")
	fs.Int64Var(&seed, "seed", mtkiDefaultSeed, "deterministic PRNG `seed` for carving and detail variation")
	fs.BoolVar(&lit, "lit", mtkiDefaultLit, "include glowing fire-bowl eyes, torch flame, or cabana string bulbs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tiki takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tiki needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "idol", "torch", "bar":
		default:
			return clikit.Usagef("-style must be idol, torch, or bar, got %q", style)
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

		defW, defD, defH := mtkiDefaultDims(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := mtkiOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
			Lit:    lit,
		}

		rep, err := mtkiWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtkiResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtiki"},
			mtkiReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mtkiRNG struct {
	state uint64
}

func mtkiNewRNG(seed int64) *mtkiRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mtkiRNG{state: s}
}

func (r *mtkiRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mtkiRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mtkiRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mtkiVec3 struct {
	x, y, z float64
}

func (v mtkiVec3) add(o mtkiVec3) mtkiVec3 { return mtkiVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mtkiVec3) sub(o mtkiVec3) mtkiVec3 { return mtkiVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mtkiVec3) scale(s float64) mtkiVec3 {
	return mtkiVec3{v.x * s, v.y * s, v.z * s}
}
func (v mtkiVec3) cross(o mtkiVec3) mtkiVec3 {
	return mtkiVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mtkiVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mtkiVec3) norm() mtkiVec3 {
	l := v.len()
	if l < 1e-12 {
		return mtkiVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mtkiOrthoBasis(dir mtkiVec3) (mtkiVec3, mtkiVec3) {
	d := dir.norm()
	ref := mtkiVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mtkiVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mtkiRotateEuler(p mtkiVec3, yaw, pitch, roll float64) mtkiVec3 {
	// Roll (Z)
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z
	// Pitch (X)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp
	// Yaw (Y)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mtkiVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mtkiCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Submesh & Primitive Builders
// ---------------------------------------------------------------------------

type mtkiSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtkiSubmesh) addVert(p, n mtkiVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtkiSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtkiSubmesh) addQuad(p0, p1, p2, p3, n mtkiVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mtkiSubmesh) addBox(center, size mtkiVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mtkiSubmesh) addOrientedBox(center, size mtkiVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mtkiVec3
		n   mtkiVec3
	}
	faces := []face{
		{[4]mtkiVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, mtkiVec3{0, 0, 1}},
		{[4]mtkiVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, mtkiVec3{0, 0, -1}},
		{[4]mtkiVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, mtkiVec3{1, 0, 0}},
		{[4]mtkiVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, mtkiVec3{-1, 0, 0}},
		{[4]mtkiVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, mtkiVec3{0, 1, 0}},
		{[4]mtkiVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, mtkiVec3{0, -1, 0}},
	}
	for _, f := range faces {
		rn := mtkiRotateEuler(f.n, yaw, pitch, roll)
		var rp [4]mtkiVec3
		for i := 0; i < 4; i++ {
			rp[i] = mtkiRotateEuler(f.pts[i], yaw, pitch, roll).add(center)
		}
		s.addQuad(rp[0], rp[1], rp[2], rp[3], rn, 0, 0, 1, 1)
	}
}

func (s *mtkiSubmesh) addCylinder(p0, p1 mtkiVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-9 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mtkiOrthoBasis(dir)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		ring0[i] = s.addVert(p0.add(radial.scale(r0)), n, t, 0)
		ring1[i] = s.addVert(p1.add(radial.scale(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-6 {
		nDown := dir.scale(-1)
		cIdx := s.addVert(p0, nDown, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = s.addVert(p0.add(radial.scale(r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capTop && r1 > 1e-6 {
		nUp := dir
		cIdx := s.addVert(p1, nUp, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = s.addVert(p1.add(radial.scale(r1)), nUp, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (s *mtkiSubmesh) addSphere(center mtkiVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		vr := float64(r) / float64(rings)
		phi := vr * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			us := float64(i) / float64(segs)
			theta := us * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			p := mtkiVec3{center.x + dx*rx, center.y + dy*ry, center.z + dz*rz}
			n := mtkiVec3{dx / math.Max(rx, 1e-6), dy / math.Max(ry, 1e-6), dz / math.Max(rz, 1e-6)}.norm()
			row[i] = s.addVert(p, n, us, vr)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			s.addTri(grid[r][i], grid[r+1][i+1], grid[r+1][i])
			s.addTri(grid[r][i], grid[r][i+1], grid[r+1][i+1])
		}
	}
}

func (s *mtkiSubmesh) addTorus(center, axis mtkiVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	d := axis.norm()
	u, v := mtkiOrthoBasis(d)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radial := u.scale(ca).add(v.scale(sa))
		ringCenter := center.add(radial.scale(majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := radial.scale(cb).add(d.scale(sb)).norm()
			p := ringCenter.add(n.scale(minorR))
			row[j] = s.addVert(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			s.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

type mtkiProfilePt struct {
	y float64
	r float64
}

func (s *mtkiSubmesh) addLathe(center mtkiVec3, pts []mtkiProfilePt, scaleX, scaleZ float64, segs int, capBottom, capTop bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	rows := make([][]uint32, len(pts))
	for j, pt := range pts {
		var dy, dr float64
		if j == 0 {
			dy = pts[1].y - pts[0].y
			dr = pts[1].r - pts[0].r
		} else if j == len(pts)-1 {
			dy = pts[j].y - pts[j-1].y
			dr = pts[j].r - pts[j-1].r
		} else {
			dy = pts[j+1].y - pts[j-1].y
			dr = pts[j+1].r - pts[j-1].r
		}
		vCoord := float64(j) / float64(len(pts)-1)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mtkiVec3{
				x: center.x + ca*pt.r*scaleX,
				y: center.y + pt.y,
				z: center.z + sa*pt.r*scaleZ,
			}
			n := mtkiVec3{
				x: ca * dy / math.Max(scaleX, 1e-6),
				y: -dr,
				z: sa * dy / math.Max(scaleZ, 1e-6),
			}.norm()
			row[i] = s.addVert(p, n, uCoord, vCoord)
		}
		rows[j] = row
	}
	for j := 0; j < len(pts)-1; j++ {
		for i := 0; i < segs; i++ {
			s.addTri(rows[j][i], rows[j+1][i+1], rows[j][i+1])
			s.addTri(rows[j][i], rows[j+1][i], rows[j+1][i+1])
		}
	}
	if capBottom && pts[0].r > 1e-6 {
		c := mtkiVec3{center.x, center.y + pts[0].y, center.z}
		cIdx := s.addVert(c, mtkiVec3{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = s.addVert(mtkiVec3{c.x + ca*pts[0].r*scaleX, c.y, c.z + sa*pts[0].r*scaleZ}, mtkiVec3{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i], ring[i+1])
		}
	}
	if capTop && pts[len(pts)-1].r > 1e-6 {
		top := pts[len(pts)-1]
		c := mtkiVec3{center.x, center.y + top.y, center.z}
		cIdx := s.addVert(c, mtkiVec3{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = s.addVert(mtkiVec3{c.x + ca*top.r*scaleX, c.y, c.z + sa*top.r*scaleZ}, mtkiVec3{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i+1], ring[i])
		}
	}
}

func (s *mtkiSubmesh) addBambooPole(p0, p1 mtkiVec3, radius float64, nodes int, segs int) {
	s.addCylinder(p0, p1, radius*1.04, radius*0.95, segs, true, true)
	axis := p1.sub(p0)
	for i := 1; i <= nodes; i++ {
		t := float64(i) / float64(nodes+1)
		pos := p0.add(axis.scale(t))
		rAt := radius * (1.04 - 0.09*t)
		s.addTorus(pos, axis, rAt*1.04, radius*0.16, segs, 6)
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mtkiMats struct {
	hardwood *mtkiSubmesh
	bamboo   *mtkiSubmesh
	thatch   *mtkiSubmesh
	basalt   *mtkiSubmesh
	rattan   *mtkiSubmesh
	glow     *mtkiSubmesh
}

func mtkiNewMats() *mtkiMats {
	return &mtkiMats{
		hardwood: &mtkiSubmesh{},
		bamboo:   &mtkiSubmesh{},
		thatch:   &mtkiSubmesh{},
		basalt:   &mtkiSubmesh{},
		rattan:   &mtkiSubmesh{},
		glow:     &mtkiSubmesh{},
	}
}

func (m *mtkiMats) all() []*mtkiSubmesh {
	return []*mtkiSubmesh{m.hardwood, m.bamboo, m.thatch, m.basalt, m.rattan, m.glow}
}

// ---------------------------------------------------------------------------
// Style 1: Carved Polynesian Tiki Idol Statue ("idol")
// ---------------------------------------------------------------------------

func mtkiBuildIdol(m *mtkiMats, opts mtkiOptions, rng *mtkiRNG) {
	// Build in canonical idol proportions (~1.15 x 0.95 x 2.65), then scale to target bounds.
	// Stepped volcanic basalt plinth (y = 0 .. 0.44).
	m.basalt.addCylinder(mtkiVec3{0, 0, 0}, mtkiVec3{0, 0.16, 0}, 0.56, 0.52, 8, true, true)
	m.basalt.addCylinder(mtkiVec3{0, 0.16, 0}, mtkiVec3{0, 0.32, 0}, 0.47, 0.43, 8, true, true)
	m.basalt.addCylinder(mtkiVec3{0, 0.32, 0}, mtkiVec3{0, 0.44, 0}, 0.38, 0.35, 8, true, true)

	// Flanking volcanic fire-bowl pedestals on the front-left and front-right plinth corners.
	for _, side := range []float64{-1, 1} {
		bx := side * 0.42
		bz := 0.24
		m.basalt.addCylinder(mtkiVec3{bx, 0.16, bz}, mtkiVec3{bx, 0.34, bz}, 0.10, 0.08, 8, true, true)
		bowlProfile := []mtkiProfilePt{
			{0.34, 0.06},
			{0.38, 0.12},
			{0.44, 0.14},
			{0.45, 0.11},
			{0.40, 0.08},
		}
		m.basalt.addLathe(mtkiVec3{bx, 0, bz}, bowlProfile, 1.0, 1.0, 12, true, true)
		if opts.Lit {
			m.glow.addSphere(mtkiVec3{bx, 0.43, bz}, 0.075, 0.045, 0.075, 6, 10)
			// Small flame tongue above each offering bowl.
			flamePts := []mtkiProfilePt{
				{0.44, 0.055},
				{0.50, 0.045},
				{0.58, 0.024},
				{0.65, 0.005},
			}
			m.glow.addLathe(mtkiVec3{bx + rng.rangeF(-0.01, 0.01), 0, bz}, flamePts, 1.0, 1.0, 10, false, true)
		}
	}

	// Main carved hardwood totem trunk (y = 0.44 .. 2.24).
	trunkPts := []mtkiProfilePt{
		{0.44, 0.30},
		{0.58, 0.28},
		{0.82, 0.27},
		{1.06, 0.25},
		{1.16, 0.29}, // jawline flare
		{1.52, 0.31}, // cheeks
		{1.86, 0.30}, // forehead
		{2.08, 0.28}, // brow base
		{2.22, 0.26}, // crown seat
	}
	m.hardwood.addLathe(mtkiVec3{0, 0, 0}, trunkPts, 1.05, 0.92, 14, true, true)

	// Woven rattan waist collar and neck lashing.
	m.rattan.addTorus(mtkiVec3{0, 0.50, 0}, mtkiVec3{0, 1, 0}, 0.30, 0.028, 16, 8)
	m.rattan.addTorus(mtkiVec3{0, 1.08, 0}, mtkiVec3{0, 1, 0}, 0.26, 0.024, 16, 8)

	// Stylized carved torso arms folded across the belly (y = 0.62 .. 1.04).
	for _, side := range []float64{-1, 1} {
		// Upper arm
		m.hardwood.addOrientedBox(mtkiVec3{side * 0.29, 0.88, 0.08}, mtkiVec3{0.10, 0.28, 0.12}, side*0.18, 0.08, side*0.14)
		// Forearm crossing belly
		m.hardwood.addOrientedBox(mtkiVec3{side * 0.16, 0.74, 0.23}, mtkiVec3{0.24, 0.10, 0.10}, -side*0.20, 0, -side*0.10)
		// Carved fingers
		for f := 0; f < 3; f++ {
			fy := 0.71 + float64(f)*0.032
			m.hardwood.addBox(mtkiVec3{side * 0.04, fy, 0.275}, mtkiVec3{0.06, 0.022, 0.035})
		}
	}
	// Carved belly diamond medallion.
	m.rattan.addOrientedBox(mtkiVec3{0, 0.92, 0.265}, mtkiVec3{0.10, 0.10, 0.03}, 0, 0, math.Pi/4)

	// Bold angular overhanging brow ridge.
	browTilt := 0.24 + rng.rangeF(-0.04, 0.04)
	m.hardwood.addOrientedBox(mtkiVec3{-0.15, 1.94, 0.27}, mtkiVec3{0.34, 0.13, 0.18}, 0.18, 0.10, -browTilt)
	m.hardwood.addOrientedBox(mtkiVec3{0.15, 1.94, 0.27}, mtkiVec3{0.34, 0.13, 0.18}, -0.18, 0.10, browTilt)
	m.hardwood.addBox(mtkiVec3{0, 1.90, 0.29}, mtkiVec3{0.12, 0.12, 0.16})

	// Deep-set almond eye frames & glowing amber fire-bowl eyes.
	for _, side := range []float64{-1, 1} {
		ex := side * 0.155
		ey := 1.75
		ez := 0.255
		// Dark recessed socket
		m.basalt.addOrientedBox(mtkiVec3{ex, ey, ez}, mtkiVec3{0.18, 0.11, 0.06}, -side*0.24, 0, side*0.18)
		// Raised upper and lower carved eyelids
		m.hardwood.addOrientedBox(mtkiVec3{ex, ey + 0.06, ez + 0.02}, mtkiVec3{0.20, 0.035, 0.07}, -side*0.24, 0, side*0.20)
		m.hardwood.addOrientedBox(mtkiVec3{ex, ey - 0.06, ez + 0.02}, mtkiVec3{0.20, 0.035, 0.07}, -side*0.24, 0, -side*0.12)
		// Glowing amber eye or dark volcanic pupil
		if opts.Lit {
			m.glow.addSphere(mtkiVec3{ex, ey, ez + 0.025}, 0.062, 0.036, 0.040, 8, 12)
		} else {
			m.basalt.addSphere(mtkiVec3{ex, ey, ez + 0.025}, 0.058, 0.034, 0.038, 8, 12)
		}
	}

	// Broad sculpted Polynesian nose bridge & flared nostrils.
	m.hardwood.addOrientedBox(mtkiVec3{0, 1.64, 0.30}, mtkiVec3{0.10, 0.24, 0.12}, 0, -0.18, 0)
	m.hardwood.addBox(mtkiVec3{0, 1.52, 0.33}, mtkiVec3{0.22, 0.08, 0.11})
	for _, side := range []float64{-1, 1} {
		m.basalt.addSphere(mtkiVec3{side * 0.065, 1.50, 0.37}, 0.024, 0.020, 0.024, 6, 8)
	}

	// Wide grimacing figure-eight toothy mouth (y = 1.24 .. 1.44).
	m.basalt.addBox(mtkiVec3{0, 1.33, 0.255}, mtkiVec3{0.44, 0.16, 0.08})
	// Raised upper and lower lip rims
	m.hardwood.addBox(mtkiVec3{0, 1.42, 0.285}, mtkiVec3{0.48, 0.045, 0.09})
	m.hardwood.addBox(mtkiVec3{0, 1.24, 0.285}, mtkiVec3{0.48, 0.045, 0.09})
	// Cheek lip corners
	for _, side := range []float64{-1, 1} {
		m.hardwood.addBox(mtkiVec3{side * 0.23, 1.33, 0.28}, mtkiVec3{0.05, 0.20, 0.09})
	}
	// Two rows of interlocking carved teeth (bone/rattan color)
	teethCount := 7
	for i := 0; i < teethCount; i++ {
		tx := -0.18 + float64(i)*(0.36/float64(teethCount-1))
		// Upper tooth
		m.rattan.addBox(mtkiVec3{tx, 1.375, 0.295}, mtkiVec3{0.038, 0.060, 0.040})
		// Lower tooth
		m.rattan.addBox(mtkiVec3{tx, 1.285, 0.295}, mtkiVec3{0.038, 0.060, 0.040})
	}

	// Carved side ear flares with stepped notches and bamboo peg accents.
	for _, side := range []float64{-1, 1} {
		ex := side * 0.39
		m.hardwood.addOrientedBox(mtkiVec3{ex, 1.62, 0.02}, mtkiVec3{0.18, 0.56, 0.10}, side*0.18, 0, -side*0.08)
		m.hardwood.addOrientedBox(mtkiVec3{side * 0.48, 1.70, 0.00}, mtkiVec3{0.12, 0.36, 0.08}, side*0.22, 0, -side*0.12)
		m.rattan.addOrientedBox(mtkiVec3{ex, 1.62, 0.06}, mtkiVec3{0.14, 0.05, 0.04}, side*0.18, 0, 0)
		m.bamboo.addCylinder(
			mtkiVec3{side * 0.34, 1.46, 0.02},
			mtkiVec3{side * 0.50, 1.44, 0.02},
			0.026, 0.022, 8, true, true,
		)
	}

	// Geometric headdress crown (y = 2.12 .. 2.65).
	m.hardwood.addCylinder(mtkiVec3{0, 2.12, 0}, mtkiVec3{0, 2.28, 0}, 0.31, 0.34, 12, true, true)
	m.rattan.addTorus(mtkiVec3{0, 2.18, 0}, mtkiVec3{0, 1, 0}, 0.33, 0.026, 16, 8)
	// Crown chevron spikes fanning around the top
	spikeCount := 7
	for i := 0; i < spikeCount; i++ {
		frac := float64(i)/float64(spikeCount-1) - 0.5 // -0.5 .. 0.5
		ang := frac * 1.15
		sx := math.Sin(ang) * 0.28
		sz := math.Cos(ang)*0.12 + 0.04
		hSpike := 0.34 - math.Abs(frac)*0.16 + rng.rangeF(-0.015, 0.015)
		m.hardwood.addOrientedBox(
			mtkiVec3{sx, 2.28 + hSpike*0.5, sz},
			mtkiVec3{0.075, hSpike, 0.07},
			0, 0, -ang*0.55,
		)
		// Alternating thatch/rattan feather tip
		m.thatch.addOrientedBox(
			mtkiVec3{sx * 1.08, 2.28 + hSpike + 0.05, sz},
			mtkiVec3{0.055, 0.11, 0.04},
			0, 0, -ang*0.65,
		)
	}
	// Central crest medallion on forehead of crown
	m.rattan.addOrientedBox(mtkiVec3{0, 2.22, 0.33}, mtkiVec3{0.11, 0.11, 0.04}, 0, 0, math.Pi/4)
}

// ---------------------------------------------------------------------------
// Style 2: Lashed Bamboo Island Tiki Torch Stand ("torch")
// ---------------------------------------------------------------------------

func mtkiBuildTorch(m *mtkiMats, opts mtkiOptions, rng *mtkiRNG) {
	// Grounded volcanic basalt anchor stone at y = 0.
	m.basalt.addCylinder(mtkiVec3{0, 0, 0}, mtkiVec3{0, 0.10, 0}, 0.21, 0.17, 10, true, true)
	m.basalt.addCylinder(mtkiVec3{0, 0.10, 0}, mtkiVec3{0, 0.17, 0}, 0.13, 0.09, 10, true, true)

	// Slight organic lean driven by seed.
	leanX := rng.rangeF(-0.018, 0.018)
	leanZ := rng.rangeF(-0.018, 0.018)
	poleBase := mtkiVec3{0, 0.10, 0}
	poleTop := mtkiVec3{leanX, 1.54, leanZ}

	// Main multi-node bamboo post.
	m.bamboo.addBambooPole(poleBase, poleTop, 0.036, 4, 12)

	// Three splayed bamboo tripod brace struts lashed to the lower pole.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3 + rng.rangeF(-0.08, 0.08)
		foot := mtkiVec3{math.Cos(ang) * 0.20, 0.0, math.Sin(ang) * 0.20}
		join := mtkiVec3{leanX * 0.28, 0.50, leanZ * 0.28}
		m.bamboo.addBambooPole(foot, join, 0.018, 1, 8)
		m.basalt.addCylinder(foot, foot.add(mtkiVec3{0, 0.03, 0}), 0.032, 0.026, 8, true, true)
	}
	// Rattan tripod lashing collar.
	for k := 0; k < 3; k++ {
		yRing := 0.47 + float64(k)*0.028
		m.rattan.addTorus(mtkiVec3{leanX * 0.28, yRing, leanZ * 0.28}, mtkiVec3{0, 1, 0}, 0.048, 0.013, 12, 6)
	}

	// Carved mini-mask medallion lashed to upper pole (y = 1.05 .. 1.38).
	mx := leanX * 0.78
	my := 1.22
	mz := leanZ*0.78 + 0.048
	m.hardwood.addBox(mtkiVec3{mx, my, mz}, mtkiVec3{0.14, 0.28, 0.055})
	// Mini brow ridge
	m.hardwood.addOrientedBox(mtkiVec3{mx - 0.035, my + 0.08, mz + 0.032}, mtkiVec3{0.075, 0.032, 0.035}, 0.12, 0, -0.22)
	m.hardwood.addOrientedBox(mtkiVec3{mx + 0.035, my + 0.08, mz + 0.032}, mtkiVec3{0.075, 0.032, 0.035}, -0.12, 0, 0.22)
	// Mini eyes
	for _, side := range []float64{-1, 1} {
		if opts.Lit {
			m.glow.addSphere(mtkiVec3{mx + side*0.034, my + 0.032, mz + 0.032}, 0.016, 0.011, 0.012, 6, 8)
		} else {
			m.basalt.addSphere(mtkiVec3{mx + side*0.034, my + 0.032, mz + 0.032}, 0.016, 0.011, 0.012, 6, 8)
		}
	}
	// Mini nose & toothy mouth
	m.hardwood.addBox(mtkiVec3{mx, my - 0.01, mz + 0.036}, mtkiVec3{0.028, 0.065, 0.028})
	m.basalt.addBox(mtkiVec3{mx, my - 0.075, mz + 0.026}, mtkiVec3{0.10, 0.042, 0.018})
	for i := 0; i < 4; i++ {
		tx := mx - 0.034 + float64(i)*0.023
		m.rattan.addBox(mtkiVec3{tx, my - 0.075, mz + 0.034}, mtkiVec3{0.014, 0.032, 0.014})
	}
	// Rattan straps tying mask to bamboo pole
	m.rattan.addTorus(mtkiVec3{mx, my + 0.11, leanZ * 0.78}, mtkiVec3{0, 1, 0}, 0.056, 0.011, 12, 6)
	m.rattan.addTorus(mtkiVec3{mx, my - 0.11, leanZ * 0.78}, mtkiVec3{0, 1, 0}, 0.056, 0.011, 12, 6)

	// Woven rattan collar at the base of the flared fuel basket.
	for k := 0; k < 4; k++ {
		m.rattan.addTorus(mtkiVec3{leanX, 1.50 + float64(k)*0.022, leanZ}, mtkiVec3{0, 1, 0}, 0.045+float64(k)*0.004, 0.012, 14, 6)
	}

	// Flared split-bamboo fuel cup (8 staves fanning outward from y = 1.52 to y = 1.88).
	staves := 8
	for i := 0; i < staves; i++ {
		ang := float64(i) * 2 * math.Pi / float64(staves)
		ca, sa := math.Cos(ang), math.Sin(ang)
		s0 := mtkiVec3{leanX + ca*0.040, 1.52, leanZ + sa*0.040}
		s1 := mtkiVec3{leanX + ca*0.135, 1.88, leanZ + sa*0.135}
		m.bamboo.addCylinder(s0, s1, 0.013, 0.016, 6, true, true)
	}
	// Woven rattan basket hoops binding the flared staves.
	m.rattan.addTorus(mtkiVec3{leanX, 1.66, leanZ}, mtkiVec3{0, 1, 0}, 0.082, 0.012, 16, 6)
	m.rattan.addTorus(mtkiVec3{leanX, 1.79, leanZ}, mtkiVec3{0, 1, 0}, 0.116, 0.013, 16, 6)
	m.rattan.addTorus(mtkiVec3{leanX, 1.87, leanZ}, mtkiVec3{0, 1, 0}, 0.136, 0.012, 16, 6)

	// Dark oil reservoir canister & braided wick inside the cup.
	m.basalt.addCylinder(mtkiVec3{leanX, 1.60, leanZ}, mtkiVec3{leanX, 1.86, leanZ}, 0.055, 0.088, 12, true, true)
	m.rattan.addCylinder(mtkiVec3{leanX, 1.86, leanZ}, mtkiVec3{leanX, 1.92, leanZ}, 0.016, 0.013, 8, false, true)

	// Sculpted glowing flame when lit.
	if opts.Lit {
		corePts := []mtkiProfilePt{
			{1.87, 0.068},
			{1.94, 0.082},
			{2.03, 0.056},
			{2.11, 0.025},
			{2.16, 0.004},
		}
		m.glow.addLathe(mtkiVec3{leanX, 0, leanZ}, corePts, 1.0, 1.0, 12, true, true)
		// Side licking flame tongues
		for i := 0; i < 3; i++ {
			ang := float64(i)*2*math.Pi/3 + rng.rangeF(-0.3, 0.3)
			ox := leanX + math.Cos(ang)*0.042
			oz := leanZ + math.Sin(ang)*0.042
			hTop := 2.06 + rng.rangeF(-0.03, 0.04)
			tonguePts := []mtkiProfilePt{
				{1.88, 0.036},
				{1.95, 0.040},
				{hTop, 0.004},
			}
			m.glow.addLathe(mtkiVec3{ox, 0, oz}, tonguePts, 1.0, 1.0, 8, false, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Beachfront Tiki Hut Bar ("bar")
// ---------------------------------------------------------------------------

func mtkiBuildBar(m *mtkiMats, opts mtkiOptions, rng *mtkiRNG) {
	// Canonical dimensions: ~3.20m wide (X: -1.6..1.6), ~2.20m deep (Z: -1.1..1.1), ~2.85m tall (Y: 0..2.85).
	postX := 1.24
	postZFront := 0.48
	postZBack := -0.78
	eaveY := 2.12

	// 4 volcanic basalt stone footings grounded at y = 0.
	postCorners := [][2]float64{
		{-postX, postZFront},
		{postX, postZFront},
		{-postX, postZBack},
		{postX, postZBack},
	}
	for _, c := range postCorners {
		m.basalt.addCylinder(mtkiVec3{c[0], 0, c[1]}, mtkiVec3{c[0], 0.10, c[1]}, 0.14, 0.11, 8, true, true)
		// Main corner bamboo structural post
		m.bamboo.addBambooPole(mtkiVec3{c[0], 0.06, c[1]}, mtkiVec3{c[0], eaveY, c[1]}, 0.062, 5, 10)
		// Rattan lashings at top and counter height
		m.rattan.addTorus(mtkiVec3{c[0], eaveY - 0.04, c[1]}, mtkiVec3{0, 1, 0}, 0.072, 0.018, 12, 6)
		m.rattan.addTorus(mtkiVec3{c[0], 1.04, c[1]}, mtkiVec3{0, 1, 0}, 0.070, 0.016, 12, 6)
	}

	// Diagonal bamboo knee braces at the top of each corner post.
	for _, side := range []float64{-1, 1} {
		// Along front eave
		m.bamboo.addCylinder(
			mtkiVec3{side * postX, eaveY - 0.42, postZFront},
			mtkiVec3{side * (postX - 0.42), eaveY, postZFront},
			0.032, 0.032, 8, true, true,
		)
		// Along back eave
		m.bamboo.addCylinder(
			mtkiVec3{side * postX, eaveY - 0.42, postZBack},
			mtkiVec3{side * (postX - 0.42), eaveY, postZBack},
			0.032, 0.032, 8, true, true,
		)
		// Along side eaves
		m.bamboo.addCylinder(
			mtkiVec3{side * postX, eaveY - 0.38, postZFront},
			mtkiVec3{side * postX, eaveY, postZFront - 0.36},
			0.030, 0.030, 8, true, true,
		)
	}

	// Perimeter horizontal bamboo eave beams.
	m.bamboo.addBambooPole(mtkiVec3{-postX - 0.14, eaveY, postZFront}, mtkiVec3{postX + 0.14, eaveY, postZFront}, 0.052, 5, 10)
	m.bamboo.addBambooPole(mtkiVec3{-postX - 0.14, eaveY, postZBack}, mtkiVec3{postX + 0.14, eaveY, postZBack}, 0.052, 5, 10)
	m.bamboo.addBambooPole(mtkiVec3{-postX, eaveY, postZBack - 0.10}, mtkiVec3{-postX, eaveY, postZFront + 0.10}, 0.048, 3, 10)
	m.bamboo.addBambooPole(mtkiVec3{postX, eaveY, postZBack - 0.10}, mtkiVec3{postX, eaveY, postZFront + 0.10}, 0.048, 3, 10)

	// Bar counter body (dark hardwood core + bamboo-slatted front & side aprons).
	counterY := 1.06
	counterZ := 0.24
	// Grounded timber kickplate base
	m.hardwood.addBox(mtkiVec3{0, 0.06, counterZ}, mtkiVec3{2.46, 0.12, 0.62})
	// Inner counter cabinet core
	m.hardwood.addBox(mtkiVec3{0, 0.56, counterZ}, mtkiVec3{2.36, 0.90, 0.54})
	// Thick overhanging dark hardwood bar countertop
	m.hardwood.addBox(mtkiVec3{0, counterY, counterZ + 0.04}, mtkiVec3{2.66, 0.08, 0.78})
	// Bamboo front lip trim along the countertop
	m.bamboo.addBambooPole(mtkiVec3{-1.34, counterY, counterZ + 0.44}, mtkiVec3{1.34, counterY, counterZ + 0.44}, 0.032, 5, 8)

	// Row of vertical bamboo slats across the bar front apron.
	slatCount := 25
	for i := 0; i < slatCount; i++ {
		sx := -1.18 + float64(i)*(2.36/float64(slatCount-1))
		rVar := 0.032 + rng.rangeF(-0.003, 0.003)
		m.bamboo.addCylinder(
			mtkiVec3{sx, 0.10, counterZ + 0.29},
			mtkiVec3{sx, counterY - 0.04, counterZ + 0.29},
			rVar, rVar*0.96, 6, false, false,
		)
	}
	// Side bamboo slats on left & right ends of counter.
	for _, side := range []float64{-1, 1} {
		for j := 0; j < 6; j++ {
			sz := counterZ - 0.24 + float64(j)*0.095
			m.bamboo.addCylinder(
				mtkiVec3{side * 1.21, 0.10, sz},
				mtkiVec3{side * 1.21, counterY - 0.04, sz},
				0.030, 0.030, 6, false, false,
			)
		}
	}
	// Horizontal bamboo rails & woven rattan lashings across the bar apron.
	m.bamboo.addBambooPole(mtkiVec3{-1.24, 0.22, counterZ + 0.33}, mtkiVec3{1.24, 0.22, counterZ + 0.33}, 0.026, 4, 8)
	m.bamboo.addBambooPole(mtkiVec3{-1.24, 0.92, counterZ + 0.33}, mtkiVec3{1.24, 0.92, counterZ + 0.33}, 0.026, 4, 8)
	for _, rx := range []float64{-0.80, 0.0, 0.80} {
		m.rattan.addBox(mtkiVec3{rx, 0.22, counterZ + 0.34}, mtkiVec3{0.07, 0.06, 0.04})
		m.rattan.addBox(mtkiVec3{rx, 0.92, counterZ + 0.34}, mtkiVec3{0.07, 0.06, 0.04})
	}

	// Carved mini-tiki emblem mounted center-front on the bar apron.
	emZ := counterZ + 0.35
	m.hardwood.addBox(mtkiVec3{0, 0.58, emZ}, mtkiVec3{0.26, 0.40, 0.06})
	m.hardwood.addOrientedBox(mtkiVec3{-0.06, 0.68, emZ + 0.035}, mtkiVec3{0.13, 0.045, 0.04}, 0.10, 0, -0.20)
	m.hardwood.addOrientedBox(mtkiVec3{0.06, 0.68, emZ + 0.035}, mtkiVec3{0.13, 0.045, 0.04}, -0.10, 0, 0.20)
	for _, side := range []float64{-1, 1} {
		if opts.Lit {
			m.glow.addSphere(mtkiVec3{side * 0.058, 0.61, emZ + 0.035}, 0.024, 0.015, 0.015, 6, 8)
		} else {
			m.basalt.addSphere(mtkiVec3{side * 0.058, 0.61, emZ + 0.035}, 0.024, 0.015, 0.015, 6, 8)
		}
	}
	m.basalt.addBox(mtkiVec3{0, 0.48, emZ + 0.032}, mtkiVec3{0.18, 0.06, 0.02})
	for i := 0; i < 5; i++ {
		tx := -0.064 + float64(i)*0.032
		m.rattan.addBox(mtkiVec3{tx, 0.48, emZ + 0.042}, mtkiVec3{0.020, 0.046, 0.016})
	}

	// Back-bar shelving unit between the rear posts.
	m.hardwood.addBox(mtkiVec3{0, 0.90, postZBack + 0.14}, mtkiVec3{2.10, 0.05, 0.32})
	m.hardwood.addBox(mtkiVec3{0, 1.42, postZBack + 0.14}, mtkiVec3{2.10, 0.045, 0.26})
	// Decorative rum bottles & mugs on back shelf
	for i := 0; i < 5; i++ {
		bx := -0.78 + float64(i)*0.39 + rng.rangeF(-0.04, 0.04)
		bz := postZBack + 0.14 + rng.rangeF(-0.03, 0.03)
		m.basalt.addCylinder(mtkiVec3{bx, 1.44, bz}, mtkiVec3{bx, 1.62, bz}, 0.038, 0.034, 8, true, true)
		m.basalt.addCylinder(mtkiVec3{bx, 1.62, bz}, mtkiVec3{bx, 1.70, bz}, 0.015, 0.013, 8, false, true)
	}

	// Woven palm-leaf pitched hipped thatch roof (y = 2.02 .. 2.85).
	roofCenterZ := (postZFront + postZBack) * 0.5
	roofTiers := 5
	for tier := 0; tier < roofTiers; tier++ {
		f0 := float64(tier) / float64(roofTiers)
		f1 := float64(tier+1) / float64(roofTiers)
		yMid := 2.08 + f0*0.68
		wTier := 3.16*(1.0-f0*0.62) + 0.06
		dTier := 1.98*(1.0-f0*0.78) + 0.08
		hTier := 0.18 - f0*0.02
		m.thatch.addBox(mtkiVec3{0, yMid, roofCenterZ}, mtkiVec3{wTier, hTier, dTier})

		// Fringed palm-leaf bundles hanging slightly over the front and back edges of each tier.
		fringeCount := 14 - tier*2
		if fringeCount < 4 {
			fringeCount = 4
		}
		for k := 0; k < fringeCount; k++ {
			fx := -wTier*0.46 + float64(k)*(wTier*0.92/float64(fringeCount-1))
			jitter := rng.rangeF(-0.025, 0.025)
			for _, sideZ := range []float64{-1, 1} {
				fz := roofCenterZ + sideZ*(dTier*0.5+0.02)
				m.thatch.addOrientedBox(
					mtkiVec3{fx, yMid - 0.06 + jitter*0.4, fz},
					mtkiVec3{wTier/float64(fringeCount) + 0.04, 0.11 + math.Abs(jitter), 0.06},
					0, sideZ*0.45, jitter*1.5,
				)
			}
		}
		_ = f1
	}
	// Thick woven thatch ridge cap & bamboo ridge pole at the apex.
	m.thatch.addCylinder(mtkiVec3{-0.82, 2.78, roofCenterZ}, mtkiVec3{0.82, 2.78, roofCenterZ}, 0.095, 0.095, 8, true, true)
	m.bamboo.addBambooPole(mtkiVec3{-0.96, 2.81, roofCenterZ}, mtkiVec3{0.96, 2.81, roofCenterZ}, 0.036, 3, 8)

	// Hanging string bulbs festooned along the front eave.
	bulbCount := 7
	for i := 0; i < bulbCount; i++ {
		t := float64(i+1) / float64(bulbCount+1)
		bx := -postX + t*(2*postX)
		sag := math.Sin(t*math.Pi) * 0.14
		by := eaveY - 0.06 - sag
		bz := postZFront + 0.06
		// Cord segment / socket
		m.rattan.addCylinder(mtkiVec3{bx, eaveY - 0.02, bz}, mtkiVec3{bx, by + 0.035, bz}, 0.008, 0.008, 6, false, false)
		m.basalt.addCylinder(mtkiVec3{bx, by + 0.02, bz}, mtkiVec3{bx, by + 0.045, bz}, 0.016, 0.014, 6, true, true)
		if opts.Lit {
			m.glow.addSphere(mtkiVec3{bx, by - 0.015, bz}, 0.034, 0.042, 0.034, 6, 8)
		} else {
			m.basalt.addSphere(mtkiVec3{bx, by - 0.015, bz}, 0.032, 0.040, 0.032, 6, 8)
		}
	}

	// Coconut drinks with bamboo straws on the bar countertop.
	drinkXs := []float64{-0.76, -0.08, 0.64}
	for _, dx := range drinkXs {
		cx := dx + rng.rangeF(-0.06, 0.06)
		cz := counterZ + 0.16 + rng.rangeF(-0.06, 0.06)
		cy := counterY + 0.04 + 0.065
		// Carved coconut shell cup
		m.hardwood.addSphere(mtkiVec3{cx, cy, cz}, 0.068, 0.072, 0.068, 8, 10)
		// Inner coconut rim
		m.rattan.addTorus(mtkiVec3{cx, cy + 0.052, cz}, mtkiVec3{0, 1, 0}, 0.048, 0.010, 10, 6)
		// Angled bamboo drinking straw
		m.bamboo.addCylinder(
			mtkiVec3{cx, cy + 0.02, cz},
			mtkiVec3{cx + 0.055, cy + 0.17, cz + 0.02},
			0.007, 0.007, 6, false, true,
		)
		// Little palm garnish wedge
		m.thatch.addOrientedBox(mtkiVec3{cx - 0.045, cy + 0.075, cz}, mtkiVec3{0.05, 0.04, 0.012}, 0.3, 0.2, 0.5)
	}

	// 3 bamboo-legged barstools lined up in front of the bar counter.
	stoolZ := 0.90
	for i := 0; i < 3; i++ {
		sx := -0.82 + float64(i)*0.82 + rng.rangeF(-0.05, 0.05)
		sz := stoolZ + rng.rangeF(-0.04, 0.04)
		seatY := 0.72
		// Round hardwood barstool seat
		m.hardwood.addCylinder(mtkiVec3{sx, seatY - 0.04, sz}, mtkiVec3{sx, seatY, sz}, 0.18, 0.185, 12, true, true)
		// 4 splayed bamboo legs grounded at y = 0
		for leg := 0; leg < 4; leg++ {
			ang := float64(leg)*math.Pi/2 + math.Pi/4 + rng.rangeF(-0.06, 0.06)
			ca, sa := math.Cos(ang), math.Sin(ang)
			foot := mtkiVec3{sx + ca*0.21, 0.0, sz + sa*0.21}
			top := mtkiVec3{sx + ca*0.12, seatY - 0.03, sz + sa*0.12}
			m.bamboo.addCylinder(foot, top, 0.020, 0.022, 6, true, false)
		}
		// Circular bamboo footrest ring & rattan bindings
		m.bamboo.addTorus(mtkiVec3{sx, 0.24, sz}, mtkiVec3{0, 1, 0}, 0.18, 0.015, 14, 6)
		m.rattan.addTorus(mtkiVec3{sx, seatY - 0.05, sz}, mtkiVec3{0, 1, 0}, 0.14, 0.012, 12, 6)
	}
}

// ---------------------------------------------------------------------------
// Scaling, Grounding, Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mtkiFitAndGround(m *mtkiMats, targetW, targetD, targetH float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, sub := range m.all() {
		for _, p := range sub.positions {
			hasVerts = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if !hasVerts {
		return
	}

	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 && targetW > 0 {
		sx = targetW / curW
	}
	if curH > 1e-6 && targetH > 0 {
		sy = targetH / curH
	}
	if curD > 1e-6 && targetD > 0 {
		sz = targetD / curD
	}
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range m.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nv := mtkiVec3{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ}.norm()
			sub.normals[i] = math3d.Vec3{X: float32(nv.x), Y: float32(nv.y), Z: float32(nv.z)}
		}
	}
}

func mtkiBuildScene(opts mtkiOptions) (*scenemodel.Built, mtkiReport, error) {
	rng := mtkiNewRNG(opts.Seed)
	mats := mtkiNewMats()

	switch opts.Style {
	case "idol":
		mtkiBuildIdol(mats, opts, rng)
	case "torch":
		mtkiBuildTorch(mats, opts, rng)
	case "bar":
		mtkiBuildBar(mats, opts, rng)
	default:
		return nil, mtkiReport{}, fmt.Errorf("gen mesh tiki: unsupported style %q", opts.Style)
	}

	mtkiFitAndGround(mats, opts.Width, opts.Depth, opts.Height)

	type matDef struct {
		sub *mtkiSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.hardwood,
			mat: scenemodel.Material{
				Name:      "tiki_hardwood",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.13, Z: 0.07, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.72,
			},
		},
		{
			sub: mats.bamboo,
			mat: scenemodel.Material{
				Name:      "tiki_bamboo",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.50, Z: 0.25, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.52,
			},
		},
		{
			sub: mats.thatch,
			mat: scenemodel.Material{
				Name:      "tiki_thatch",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.30, W: 1.0},
				Metallic:  0.00,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.basalt,
			mat: scenemodel.Material{
				Name:      "tiki_basalt",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1.0},
				Metallic:  0.05,
				Roughness: 0.85,
			},
		},
		{
			sub: mats.rattan,
			mat: scenemodel.Material{
				Name:      "tiki_rattan",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.24, W: 1.0},
				Metallic:  0.00,
				Roughness: 0.82,
			},
		},
		{
			sub: mats.glow,
			mat: scenemodel.Material{
				Name:      "tiki_glow",
				BaseColor: math3d.Vec4{X: 1.00, Y: 0.62, Z: 0.16, W: 1.0},
				Metallic:  0.00,
				Roughness: 0.25,
				Emissive:  math3d.Vec3{X: 1.80, Y: 0.78, Z: 0.16},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   authorwinding.WithArea(md.sub.positions, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "tiki_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtkiReport{}, fmt.Errorf("gen mesh tiki: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mtkiReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Seed:      opts.Seed,
		Lit:       opts.Lit,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtkiCleanVec3(bMin),
		BoundsMax: mtkiCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtkiWriteGLB(outPath string, opts mtkiOptions) (mtkiReport, error) {
	built, rep, err := mtkiBuildScene(opts)
	if err != nil {
		return mtkiReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtkiReport{}, fmt.Errorf("gen mesh tiki: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtkiReport{}, fmt.Errorf("gen mesh tiki: mkdir: %w", err)
	}
	if err := mtkiWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtkiReport{}, fmt.Errorf("gen mesh tiki: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtkiWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtiki-*.tmp")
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
