package meshar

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	marmcDefaultStyle  = "recon"
	marmcDefaultWidth  = 2.7
	marmcDefaultDepth  = 6.8
	marmcDefaultHeight = 2.8
	marmcDefaultTurret = 0.0
	marmcDefaultLit    = true
	marmcDefaultSeed   = int64(1)
)

var MesharmoredcarCommand = &clikit.Command{
	Name:    "mesharmoredcar",
	Summary: "Generate procedural armored car GLBs (8x8 recon APC, 4x4 turreted scout car, and urban tactical SWAT carrier)",
	Define:  marmcDefine,
}

type marmcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Turret float64
	Lit    bool
	Seed   int64
}

type marmcReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Turret    float64    `json:"turret"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type marmcResult struct {
	clikit.Result
	marmcReport
}

func marmcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		turret  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", marmcDefaultStyle, "armored car `style`: recon, scout, or swat")
	fs.Float64Var(&width, "width", marmcDefaultWidth, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", marmcDefaultDepth, "overall vehicle `length` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", marmcDefaultHeight, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&turret, "turret", marmcDefaultTurret, "roof turret yaw `angle` in degrees (-180..180)")
	fs.BoolVar(&lit, "lit", marmcDefaultLit, "enable glowing headlights, taillights, and tactical roof strobe/lightbar")
	fs.Int64Var(&seed, "seed", marmcDefaultSeed, "deterministic PRNG `seed` for stowage and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh armoredcar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh armoredcar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "recon", "scout", "swat":
		default:
			return clikit.Usagef("-style must be recon, scout, or swat, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(turret) || math.IsInf(turret, 0) || turret < -180 || turret > 180 {
			return clikit.Usagef("-turret must be finite and in [-180, 180], got %v", turret)
		}

		opts := marmcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Turret: turret,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := marmcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marmcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "mesharmoredcar"},
			marmcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, turret=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Turret, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type marmcRNG struct {
	state uint64
}

func marmcNewRNG(seed int64) *marmcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &marmcRNG{state: s}
}

func (r *marmcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *marmcRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *marmcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type marmcVec3 struct {
	x, y, z float64
}

func (v marmcVec3) add(o marmcVec3) marmcVec3 { return marmcVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v marmcVec3) sub(o marmcVec3) marmcVec3 { return marmcVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v marmcVec3) scale(s float64) marmcVec3 {
	return marmcVec3{v.x * s, v.y * s, v.z * s}
}
func (v marmcVec3) cross(o marmcVec3) marmcVec3 {
	return marmcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v marmcVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v marmcVec3) norm() marmcVec3 {
	l := v.len()
	if l < 1e-12 {
		return marmcVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func marmcOrthoBasis(dir marmcVec3) (marmcVec3, marmcVec3) {
	d := dir.norm()
	ref := marmcVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = marmcVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func marmcRotateEuler(p marmcVec3, yaw, pitch, roll float64) marmcVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return marmcVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func marmcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// marmcXform represents a yaw-rotated turret frame around pivot.
type marmcXform struct {
	pivot marmcVec3
	yaw   float64
}

func (xf marmcXform) pt(p marmcVec3) marmcVec3 {
	return xf.pivot.add(marmcRotateEuler(p, xf.yaw, 0, 0))
}

func (xf marmcXform) dir(d marmcVec3) marmcVec3 {
	return marmcRotateEuler(d, xf.yaw, 0, 0).norm()
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type marmcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *marmcSubmesh) addVert(p, n marmcVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *marmcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *marmcSubmesh) addQuad(p0, p1, p2, p3, n marmcVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *marmcSubmesh) addBox(center, size marmcVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *marmcSubmesh) addOrientedBox(center, size marmcVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]marmcVec3
		n   marmcVec3
		u   float64
		v   float64
	}
	faces := []face{
		{pts: [4]marmcVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: marmcVec3{0, 0, 1}, u: size.x, v: size.y},
		{pts: [4]marmcVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: marmcVec3{0, 0, -1}, u: size.x, v: size.y},
		{pts: [4]marmcVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: marmcVec3{1, 0, 0}, u: size.z, v: size.y},
		{pts: [4]marmcVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: marmcVec3{-1, 0, 0}, u: size.z, v: size.y},
		{pts: [4]marmcVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: marmcVec3{0, 1, 0}, u: size.x, v: size.z},
		{pts: [4]marmcVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: marmcVec3{0, -1, 0}, u: size.x, v: size.z},
	}

	for _, f := range faces {
		rn := marmcRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]marmcVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(marmcRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

// addHullSection lofts between two CCW XY cross-section profiles at z0 and z1 (z1 > z0)
// with flat-shaded outward normals and optional end caps.
func (s *marmcSubmesh) addHullSection(z0, z1 float64, poly0, poly1 [][2]float64, cap0, cap1 bool) {
	n := len(poly0)
	if n < 3 || len(poly1) != n || math.Abs(z1-z0) < 1e-6 {
		return
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		poly0, poly1 = poly1, poly0
		cap0, cap1 = cap1, cap0
	}

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p00 := marmcVec3{poly0[i][0], poly0[i][1], z0}
		p01 := marmcVec3{poly0[j][0], poly0[j][1], z0}
		p11 := marmcVec3{poly1[j][0], poly1[j][1], z1}
		p10 := marmcVec3{poly1[i][0], poly1[i][1], z1}

		e1 := p01.sub(p00)
		e2 := p10.sub(p00)
		nrm := e1.cross(e2)
		if nrm.len() < 1e-9 {
			nrm = p11.sub(p01).cross(p10.sub(p11))
		}
		if nrm.len() < 1e-9 {
			continue
		}
		nrm = nrm.norm()
		edgeLen := 0.5 * (e1.len() + p11.sub(p10).len())
		spanLen := 0.5 * (e2.len() + p11.sub(p01).len())
		s.addQuad(p00, p01, p11, p10, nrm, 0, 0, edgeLen, spanLen)
	}

	if cap0 {
		var cx, cy float64
		for _, pt := range poly0 {
			cx += pt[0]
			cy += pt[1]
		}
		cx /= float64(n)
		cy /= float64(n)
		n0 := marmcVec3{0, 0, -1}
		cIdx := s.addVert(marmcVec3{cx, cy, z0}, n0, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, pt := range poly0 {
			ring[i] = s.addVert(marmcVec3{pt[0], pt[1], z0}, n0, pt[0], pt[1])
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			s.addTri(cIdx, ring[j], ring[i])
		}
	}

	if cap1 {
		var cx, cy float64
		for _, pt := range poly1 {
			cx += pt[0]
			cy += pt[1]
		}
		cx /= float64(n)
		cy /= float64(n)
		n1 := marmcVec3{0, 0, 1}
		cIdx := s.addVert(marmcVec3{cx, cy, z1}, n1, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, pt := range poly1 {
			ring[i] = s.addVert(marmcVec3{pt[0], pt[1], z1}, n1, pt[0], pt[1])
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			s.addTri(cIdx, ring[i], ring[j])
		}
	}
}

// addHullSectionXF lofts a faceted section in turret-local coordinates and transforms to world space.
func (s *marmcSubmesh) addHullSectionXF(xf marmcXform, z0, z1 float64, poly0, poly1 [][2]float64, cap0, cap1 bool) {
	n := len(poly0)
	if n < 3 || len(poly1) != n || math.Abs(z1-z0) < 1e-6 {
		return
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		poly0, poly1 = poly1, poly0
		cap0, cap1 = cap1, cap0
	}

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p00 := xf.pt(marmcVec3{poly0[i][0], poly0[i][1], z0})
		p01 := xf.pt(marmcVec3{poly0[j][0], poly0[j][1], z0})
		p11 := xf.pt(marmcVec3{poly1[j][0], poly1[j][1], z1})
		p10 := xf.pt(marmcVec3{poly1[i][0], poly1[i][1], z1})

		e1 := p01.sub(p00)
		e2 := p10.sub(p00)
		nrm := e1.cross(e2)
		if nrm.len() < 1e-9 {
			nrm = p11.sub(p01).cross(p10.sub(p11))
		}
		if nrm.len() < 1e-9 {
			continue
		}
		nrm = nrm.norm()
		edgeLen := 0.5 * (e1.len() + p11.sub(p10).len())
		spanLen := 0.5 * (e2.len() + p11.sub(p01).len())
		s.addQuad(p00, p01, p11, p10, nrm, 0, 0, edgeLen, spanLen)
	}

	if cap0 {
		var cx, cy float64
		for _, pt := range poly0 {
			cx += pt[0]
			cy += pt[1]
		}
		cx /= float64(n)
		cy /= float64(n)
		n0 := xf.dir(marmcVec3{0, 0, -1})
		cIdx := s.addVert(xf.pt(marmcVec3{cx, cy, z0}), n0, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, pt := range poly0 {
			ring[i] = s.addVert(xf.pt(marmcVec3{pt[0], pt[1], z0}), n0, pt[0], pt[1])
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			s.addTri(cIdx, ring[j], ring[i])
		}
	}

	if cap1 {
		var cx, cy float64
		for _, pt := range poly1 {
			cx += pt[0]
			cy += pt[1]
		}
		cx /= float64(n)
		cy /= float64(n)
		n1 := xf.dir(marmcVec3{0, 0, 1})
		cIdx := s.addVert(xf.pt(marmcVec3{cx, cy, z1}), n1, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, pt := range poly1 {
			ring[i] = s.addVert(xf.pt(marmcVec3{pt[0], pt[1], z1}), n1, pt[0], pt[1])
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			s.addTri(cIdx, ring[i], ring[j])
		}
	}
}

func (s *marmcSubmesh) addBeam(p0, p1 marmcVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := marmcOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base marmcVec3) [4]marmcVec3 {
		return [4]marmcVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)

	s.addQuad(c0[0], c0[1], c1[1], c1[0], v.scale(-1), 0, 0, w, length)
	s.addQuad(c0[1], c0[2], c1[2], c1[1], u, 0, 0, h, length)
	s.addQuad(c0[2], c0[3], c1[3], c1[2], v, 0, 0, w, length)
	s.addQuad(c0[3], c0[0], c1[0], c1[3], u.scale(-1), 0, 0, h, length)
	s.addQuad(c0[3], c0[2], c0[1], c0[0], d.scale(-1), 0, 0, w, h)
	s.addQuad(c1[0], c1[1], c1[2], c1[3], d, 0, 0, w, h)
}

func (s *marmcSubmesh) addCylinder(p0, p1 marmcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := marmcOrthoBasis(d)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		n := rad.add(d.scale(slope)).norm()
		ring0[i] = s.addVert(p0.add(rad.scale(r0)), n, t, 0)
		ring1[i] = s.addVert(p1.add(rad.scale(r1)), n, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := d.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capVerts[i] = s.addVert(p0.add(rad.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVert(p1, d, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capVerts[i] = s.addVert(p1.add(rad.scale(r1)), d, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (s *marmcSubmesh) addTorus(center, axis marmcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := axis.norm()
	u, v := marmcOrthoBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := u.scale(cp).add(v.scale(sp))
		ringCenter := center.add(radDir.scale(majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := radDir.scale(ct).add(ax.scale(st)).norm()
			p := ringCenter.add(n.scale(minorR))
			row[j] = s.addVert(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *marmcSubmesh) addSphere(center marmcVec3, radius float64, latSegs, lonSegs int) {
	if latSegs < 4 || lonSegs < 6 || radius <= 0 {
		return
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			n := marmcVec3{sp * ct, cp, sp * st}
			p := center.add(n.scale(radius))
			row[j] = s.addVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				s.addTri(a, b, d)
			}
			if i < latSegs-1 {
				s.addTri(b, c, d)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets & Shared Tactical Sub-Assemblies
// ---------------------------------------------------------------------------

type marmcMats struct {
	armor       *marmcSubmesh
	armorAccent *marmcSubmesh
	gunmetal    *marmcSubmesh
	rubber      *marmcSubmesh
	wheelHub    *marmcSubmesh
	glass       *marmcSubmesh
	headlight   *marmcSubmesh
	taillight   *marmcSubmesh
	strobe      *marmcSubmesh
}

func marmcNewMats() *marmcMats {
	return &marmcMats{
		armor:       &marmcSubmesh{},
		armorAccent: &marmcSubmesh{},
		gunmetal:    &marmcSubmesh{},
		rubber:      &marmcSubmesh{},
		wheelHub:    &marmcSubmesh{},
		glass:       &marmcSubmesh{},
		headlight:   &marmcSubmesh{},
		taillight:   &marmcSubmesh{},
		strobe:      &marmcSubmesh{},
	}
}

func (m *marmcMats) all() []*marmcSubmesh {
	return []*marmcSubmesh{
		m.armor, m.armorAccent, m.gunmetal, m.rubber,
		m.wheelHub, m.glass, m.headlight, m.taillight, m.strobe,
	}
}

// marmcAddWheel builds a deep-lugged run-flat armored tire + recessed armored wheel hub.
// side is -1 for left (-X) or +1 for right (+X). Bottom of tire sits at center.y - outerR.
func marmcAddWheel(m *marmcMats, center marmcVec3, outerR, tireW, side float64, lugs int, phase float64) {
	halfW := tireW * 0.5
	rimR := outerR * 0.54
	shoulderR := outerR * 0.94
	treadR := outerR * 0.965
	lugH := outerR * 0.035

	// Beveled tire carcass: inner sidewall -> tread crown -> outer sidewall.
	pIn := marmcVec3{center.x - halfW, center.y, center.z}
	pInS := marmcVec3{center.x - halfW*0.78, center.y, center.z}
	pOutS := marmcVec3{center.x + halfW*0.78, center.y, center.z}
	pOut := marmcVec3{center.x + halfW, center.y, center.z}

	m.rubber.addCylinder(pIn, pInS, shoulderR, treadR, 24, true, false)
	m.rubber.addCylinder(pInS, pOutS, treadR, treadR, 24, false, false)
	m.rubber.addCylinder(pOutS, pOut, treadR, shoulderR, 24, false, true)

	// Deep radial off-road tread lugs around the circumference.
	if lugs < 12 {
		lugs = 16
	}
	lugW := tireW * 0.44
	lugD := (2.0 * math.Pi * outerR / float64(lugs)) * 0.48
	for i := 0; i < lugs; i++ {
		ang := phase + float64(i)/float64(lugs)*2.0*math.Pi
		cy, cz := math.Sin(ang), math.Cos(ang)
		rCenter := treadR + lugH*0.45
		// Staggered left/right chevron tread blocks for aggressive run-flat look.
		xOff := -tireW * 0.22
		if i%2 == 1 {
			xOff = tireW * 0.22
		}
		lPos := marmcVec3{center.x + xOff, center.y + cy*rCenter, center.z + cz*rCenter}
		pitch := math.Atan2(cy, cz)
		m.rubber.addOrientedBox(lPos, marmcVec3{lugW, lugD, lugH * 1.15}, 0, -pitch, 0)
	}

	// Recessed armored wheel rim and beadlock ring on outward face.
	outFaceX := center.x + side*(halfW*0.86)
	inFaceX := center.x - side*(halfW*0.86)
	hubOuter := marmcVec3{outFaceX + side*0.025, center.y, center.z}
	hubInner := marmcVec3{inFaceX, center.y, center.z}
	m.wheelHub.addCylinder(hubInner, hubOuter, rimR, rimR, 18, true, true)

	// Beadlock reinforcement torus around rim edge.
	beadCenter := marmcVec3{outFaceX + side*0.02, center.y, center.z}
	m.gunmetal.addTorus(beadCenter, marmcVec3{side, 0, 0}, rimR*0.92, rimR*0.075, 18, 6)

	// Central CTIS armored hubcap & planetary gear housing.
	capBase := marmcVec3{outFaceX + side*0.02, center.y, center.z}
	capTip := marmcVec3{outFaceX + side*0.10, center.y, center.z}
	m.gunmetal.addCylinder(capBase, capTip, rimR*0.36, rimR*0.28, 12, false, true)

	// 8 circumferential lug bolts.
	boltRingR := rimR * 0.64
	boltR := math.Max(0.014, rimR*0.065)
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2.0 * math.Pi
		by := center.y + math.Sin(ang)*boltRingR
		bz := center.z + math.Cos(ang)*boltRingR
		b0 := marmcVec3{outFaceX + side*0.015, by, bz}
		b1 := marmcVec3{outFaceX + side*0.065, by, bz}
		m.gunmetal.addCylinder(b0, b1, boltR, boltR, 6, false, true)
	}

	// Heavy axle stub connecting wheel to underbody differential.
	axleIn := marmcVec3{center.x - side*(halfW+0.32), center.y, center.z}
	m.gunmetal.addCylinder(axleIn, hubInner, rimR*0.26, rimR*0.22, 10, true, false)
	// Suspension shock strut angling up into the wheel well.
	strutBot := marmcVec3{center.x - side*(halfW+0.12), center.y + outerR*0.15, center.z}
	strutTop := marmcVec3{center.x - side*(halfW+0.22), center.y + outerR*0.95, center.z}
	m.gunmetal.addCylinder(strutBot, strutTop, outerR*0.075, outerR*0.075, 8, true, true)
}

// marmcAddSpareWheel mounts a spare armored tire flush against a hull side (normal along side*X).
func marmcAddSpareWheel(m *marmcMats, center marmcVec3, outerR, tireW, side float64) {
	halfW := tireW * 0.5
	rimR := outerR * 0.54
	p0 := marmcVec3{center.x - side*halfW, center.y, center.z}
	p1 := marmcVec3{center.x + side*halfW, center.y, center.z}
	m.rubber.addCylinder(p0, p1, outerR*0.96, outerR*0.96, 20, true, true)
	m.rubber.addTorus(center, marmcVec3{side, 0, 0}, outerR*0.76, tireW*0.42, 20, 8)
	m.wheelHub.addCylinder(p0, marmcVec3{center.x + side*(halfW+0.02), center.y, center.z}, rimR, rimR, 16, true, true)
	m.gunmetal.addCylinder(center, marmcVec3{center.x + side*(halfW+0.07), center.y, center.z}, rimR*0.30, rimR*0.24, 10, false, true)
}

// marmcAddSmokeBank adds an angled cluster of smoke-grenade launcher tubes in turret-local space.
func marmcAddSmokeBank(m *marmcMats, xf marmcXform, baseLocal marmcVec3, side float64, count int, scale float64) {
	// Mounting bracket plate.
	bCenter := xf.pt(baseLocal)
	m.gunmetal.addOrientedBox(bCenter, marmcVec3{0.08 * scale, 0.14 * scale, 0.24 * scale}, xf.yaw, 0, 0)

	tubeLen := 0.24 * scale
	tubeR := 0.036 * scale
	for i := 0; i < count; i++ {
		frac := 0.0
		if count > 1 {
			frac = float64(i)/float64(count-1) - 0.5
		}
		origin := baseLocal.add(marmcVec3{side * 0.04 * scale, 0.02 * scale, frac * 0.18 * scale})
		// Fan slightly outward and upward toward the front.
		dirLocal := marmcVec3{side * (0.28 + 0.10*float64(i%2)), 0.55 + 0.06*frac, 0.78}.norm()
		tip := origin.add(dirLocal.scale(tubeLen))
		m.gunmetal.addCylinder(xf.pt(origin), xf.pt(tip), tubeR, tubeR*1.06, 10, true, true)
	}
}

// marmcAddWhipAntenna adds a spring-mounted flexible tactical whip comms antenna.
func marmcAddWhipAntenna(m *marmcMats, base marmcVec3, height, leanZ, leanX float64) {
	// Armored base mount & spring coil.
	m.gunmetal.addCylinder(base, base.add(marmcVec3{0, 0.09, 0}), 0.042, 0.032, 10, true, true)
	m.gunmetal.addCylinder(base.add(marmcVec3{0, 0.09, 0}), base.add(marmcVec3{0, 0.18, 0}), 0.024, 0.024, 8, true, true)
	// Tapered whip mast in two gently flexed segments.
	p0 := base.add(marmcVec3{0, 0.18, 0})
	p1 := base.add(marmcVec3{leanX * 0.35, height * 0.58, leanZ * 0.35})
	p2 := base.add(marmcVec3{leanX, height, leanZ})
	m.gunmetal.addCylinder(p0, p1, 0.013, 0.008, 6, false, false)
	m.gunmetal.addCylinder(p1, p2, 0.008, 0.004, 6, false, true)
}

// marmcAddTowShackle adds a heavy cast-steel armored recovery tow loop.
func marmcAddTowShackle(m *marmcMats, base marmcVec3, facingZ float64, scale float64) {
	m.gunmetal.addBox(base, marmcVec3{0.10 * scale, 0.12 * scale, 0.10 * scale})
	loopCenter := base.add(marmcVec3{0, -0.02 * scale, facingZ * 0.075 * scale})
	m.gunmetal.addTorus(loopCenter, marmcVec3{1, 0, 0}, 0.055*scale, 0.018*scale, 12, 6)
}

// ---------------------------------------------------------------------------
// Style 1: Modern 8x8 Wheeled Amphibious Tactical Recon APC / Armored Car
// ---------------------------------------------------------------------------

func marmcBuildRecon(m *marmcMats, opts marmcOptions, rng *marmcRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	sW := W / 2.7
	sD := D / 6.8
	sH := H / 2.8

	// Wheel dimensions stay circular, derived from min vertical/longitudinal scale.
	wheelR := math.Min(0.54*sH, 0.56*sD)
	wheelR = math.Max(0.24, math.Min(wheelR, H*0.23))
	tireW := math.Min(0.42*sW, W*0.18)
	trackX := W*0.5 - tireW*0.5

	// Hull vertical landmarks anchored above wheel axle clearance.
	bellyY := wheelR * 0.72
	chineY := wheelR * 1.56
	roofY := H * 0.67
	if roofY < chineY+0.42*sH {
		roofY = chineY + 0.42*sH
	}

	// Half-widths of the boat-shaped faceted 8x8 hull.
	hwBelly := W * 0.28
	hwMid := W * 0.46
	hwRoof := W * 0.36
	halfD := D * 0.5

	// Cross-section helper: 8-point CCW symmetric V-hull + sloped upper armor.
	makePoly := func(wB, wM, wR, yB, yC, yTop float64) [][2]float64 {
		return [][2]float64{
			{-wB, yB},
			{wB, yB},
			{wM, yC},
			{wM, yC + (yTop-yC)*0.22},
			{wR, yTop},
			{-wR, yTop},
			{-wM, yC + (yTop-yC)*0.22},
			{-wM, yC},
		}
	}

	// Longitudinal Z stations from rear (-halfD) to sharp glacis beak (+halfD).
	zRear := -halfD * 0.96
	zRearSlope := -halfD * 0.86
	zCabStart := halfD * 0.34
	zGlacisMid := halfD * 0.78
	zNoseTip := halfD * 0.98

	polyRear := makePoly(hwBelly*0.86, hwMid*0.92, hwRoof*0.92, bellyY+0.12*sH, chineY, roofY-0.04*sH)
	polyMain := makePoly(hwBelly, hwMid, hwRoof, bellyY, chineY, roofY)
	polyFrontShoulder := makePoly(hwBelly*0.96, hwMid*0.98, hwRoof*0.94, bellyY, chineY, roofY-0.02*sH)
	polyGlacis := makePoly(hwBelly*0.78, hwMid*0.86, hwRoof*0.78, bellyY+0.16*sH, chineY-0.02*sH, chineY+0.34*(roofY-chineY))
	polyNose := makePoly(hwBelly*0.52, hwMid*0.64, hwRoof*0.58, chineY-0.14*sH, chineY+0.02*sH, chineY+0.12*sH)

	m.armor.addHullSection(zRear, zRearSlope, polyRear, polyMain, true, false)
	m.armor.addHullSection(zRearSlope, zCabStart, polyMain, polyFrontShoulder, false, false)
	m.armor.addHullSection(zCabStart, zGlacisMid, polyFrontShoulder, polyGlacis, false, false)
	m.armor.addHullSection(zGlacisMid, zNoseTip, polyGlacis, polyNose, false, true)

	// 8 oversized deep-lugged run-flat wheels (4 axles along Z).
	axleZs := [4]float64{
		-halfD * 0.68,
		-halfD * 0.24,
		halfD * 0.20,
		halfD * 0.64,
	}
	for _, az := range axleZs {
		phase := rng.rangeF(0, 0.4)
		marmcAddWheel(m, marmcVec3{-trackX, wheelR, az}, wheelR, tireW, -1, 18, phase)
		marmcAddWheel(m, marmcVec3{trackX, wheelR, az}, wheelR, tireW, 1, 18, phase+0.18)
	}

	// Armored fender sponsons & wheel-well mudguards along both sides.
	fenderY := chineY + 0.04*sH
	for _, side := range []float64{-1, 1} {
		fx := side * (hwMid + tireW*0.10)
		m.armorAccent.addBox(marmcVec3{fx, fenderY, -halfD * 0.04}, marmcVec3{0.18 * sW, 0.09 * sH, D * 0.80})
		// Bolted side applique armor panels above the chine.
		for k := 0; k < 3; k++ {
			pz := -halfD*0.58 + float64(k)*halfD*0.42
			px := side * (hwMid*0.95 + 0.02*sW)
			m.armorAccent.addOrientedBox(
				marmcVec3{px, chineY + (roofY-chineY)*0.48, pz},
				marmcVec3{0.055 * sW, (roofY - chineY) * 0.52, halfD * 0.34},
				0, 0, side*0.26,
			)
		}
		// Side pioneer stowage bin on rear quarter.
		m.armorAccent.addBox(
			marmcVec3{side * (hwRoof + 0.14*sW), roofY - 0.12*sH, -halfD * 0.56},
			marmcVec3{0.24 * sW, 0.22 * sH, halfD * 0.38},
		)
	}

	// Amphibious wave-breaker trim vane folded on upper glacis nose.
	m.armorAccent.addOrientedBox(
		marmcVec3{0, chineY + 0.22*sH, halfD * 0.84},
		marmcVec3{W * 0.58, 0.045 * sH, 0.38 * sD},
		0, 0.42, 0,
	)

	// Driver's armored periscope hood on front-left glacis + 3 ballistic vision blocks.
	drvCenter := marmcVec3{-hwRoof * 0.46, roofY + 0.05*sH, halfD * 0.36}
	m.armorAccent.addBox(drvCenter, marmcVec3{0.50 * sW, 0.14 * sH, 0.48 * sD})
	for _, ox := range []float64{-0.14, 0, 0.14} {
		m.glass.addBox(
			drvCenter.add(marmcVec3{ox * sW, 0.02 * sH, 0.24 * sD}),
			marmcVec3{0.10 * sW, 0.065 * sH, 0.04 * sD},
		)
	}

	// Engine deck armored intake louver grille on front-right glacis.
	for i := 0; i < 6; i++ {
		gz := halfD*0.30 + float64(i)*0.11*sD
		m.gunmetal.addOrientedBox(
			marmcVec3{hwRoof * 0.42, roofY - 0.06*sH - float64(i)*0.035*sH, gz},
			marmcVec3{0.48 * sW, 0.03 * sH, 0.06 * sD},
			0, 0.34, 0,
		)
	}

	// Rear armored infantry ramp door, hinges, vision port, and twin amphibious hydrojet pods.
	m.armorAccent.addBox(marmcVec3{0, chineY + 0.14*sH, zRear - 0.03*sD}, marmcVec3{W * 0.48, (roofY - chineY) * 0.84, 0.06 * sD})
	m.glass.addBox(marmcVec3{0, chineY + 0.30*sH, zRear - 0.065*sD}, marmcVec3{0.18 * sW, 0.08 * sH, 0.03 * sD})
	for _, side := range []float64{-1, 1} {
		// Rear hydrojet propulsion shroud.
		j0 := marmcVec3{side * hwBelly * 0.72, bellyY + 0.24*sH, zRear + 0.14*sD}
		j1 := marmcVec3{side * hwBelly * 0.72, bellyY + 0.24*sH, zRear - 0.14*sD}
		m.gunmetal.addCylinder(j0, j1, 0.14*sH, 0.12*sH, 12, true, true)
		// Front & rear heavy tow shackles.
		marmcAddTowShackle(m, marmcVec3{side * hwBelly * 0.56, chineY - 0.08*sH, zNoseTip - 0.04*sD}, 1, sW)
		marmcAddTowShackle(m, marmcVec3{side * hwBelly * 0.62, chineY - 0.04*sH, zRear}, -1, sW)
	}

	// Front armored headlights with brush guards + rear red taillights.
	for _, side := range []float64{-1, 1} {
		hlPos := marmcVec3{side * hwMid * 0.72, chineY + 0.10*sH, halfD * 0.88}
		m.gunmetal.addBox(hlPos.add(marmcVec3{0, 0, -0.02 * sD}), marmcVec3{0.24 * sW, 0.13 * sH, 0.10 * sD})
		m.headlight.addBox(hlPos.add(marmcVec3{0, 0, 0.035 * sD}), marmcVec3{0.18 * sW, 0.085 * sH, 0.03 * sD})

		tlPos := marmcVec3{side * hwMid * 0.72, chineY + 0.20*sH, zRear - 0.02*sD}
		m.gunmetal.addBox(tlPos, marmcVec3{0.18 * sW, 0.10 * sH, 0.06 * sD})
		m.taillight.addBox(tlPos.add(marmcVec3{0, 0, -0.035 * sD}), marmcVec3{0.13 * sW, 0.065 * sH, 0.02 * sD})
	}

	// Twin whip comms antennas & amber tactical strobe beacon on rear roof deck.
	marmcAddWhipAntenna(m, marmcVec3{-hwRoof * 0.76, roofY, -halfD * 0.76}, 1.05*sH, -0.14*sD, -0.04*sW)
	marmcAddWhipAntenna(m, marmcVec3{hwRoof * 0.76, roofY, -halfD * 0.76}, 0.92*sH, -0.10*sD, 0.04*sW)

	strobeBase := marmcVec3{0, roofY, -halfD * 0.78}
	m.gunmetal.addCylinder(strobeBase, strobeBase.add(marmcVec3{0, 0.08 * sH, 0}), 0.065*sW, 0.055*sW, 10, true, true)
	m.strobe.addCylinder(strobeBase.add(marmcVec3{0, 0.08 * sH, 0}), strobeBase.add(marmcVec3{0, 0.19 * sH, 0}), 0.052*sW, 0.046*sW, 12, false, true)

	// Rotating 30mm Autocannon Turret (yaw controlled by -turret).
	turretPivot := marmcVec3{0, roofY, -halfD * 0.08}
	turretYaw := opts.Turret * math.Pi / 180.0
	xf := marmcXform{pivot: turretPivot, yaw: turretYaw}
	tS := math.Min(sW, sH)

	// Turret race ring.
	m.gunmetal.addCylinder(turretPivot.add(marmcVec3{0, -0.02 * tS, 0}), turretPivot.add(marmcVec3{0, 0.07 * tS, 0}), 0.74*tS, 0.74*tS, 20, true, true)

	// Faceted low-profile armored turret hull (rear bustle -> main -> sloped cheeks -> mantlet).
	tPolyRear := [][2]float64{{-0.58 * tS, 0.06 * tS}, {0.58 * tS, 0.06 * tS}, {0.46 * tS, 0.50 * tS}, {-0.46 * tS, 0.50 * tS}}
	tPolyMid := [][2]float64{{-0.82 * tS, 0.06 * tS}, {0.82 * tS, 0.06 * tS}, {0.62 * tS, 0.56 * tS}, {-0.62 * tS, 0.56 * tS}}
	tPolyFront := [][2]float64{{-0.44 * tS, 0.08 * tS}, {0.44 * tS, 0.08 * tS}, {0.34 * tS, 0.48 * tS}, {-0.34 * tS, 0.48 * tS}}

	m.armor.addHullSectionXF(xf, -1.05*tS, -0.18*tS, tPolyRear, tPolyMid, true, false)
	m.armor.addHullSectionXF(xf, -0.18*tS, 0.82*tS, tPolyMid, tPolyFront, false, true)

	// Rear turret bustle stowage basket rails.
	m.gunmetal.addOrientedBox(xf.pt(marmcVec3{0, 0.30 * tS, -1.18 * tS}), marmcVec3{0.92 * tS, 0.24 * tS, 0.26 * tS}, xf.yaw, 0, 0)

	// Armored gun mantlet + 30mm autocannon barrel + fluted jacket + slotted muzzle brake + coaxial MG.
	m.armorAccent.addOrientedBox(xf.pt(marmcVec3{0, 0.30 * tS, 0.88 * tS}), marmcVec3{0.46 * tS, 0.26 * tS, 0.26 * tS}, xf.yaw, 0, 0)
	b0 := xf.pt(marmcVec3{0, 0.30 * tS, 0.96 * tS})
	b1 := xf.pt(marmcVec3{0, 0.30 * tS, 1.55 * tS})
	b2 := xf.pt(marmcVec3{0, 0.30 * tS, 2.75 * tS})
	b3 := xf.pt(marmcVec3{0, 0.30 * tS, 2.94 * tS})
	m.gunmetal.addCylinder(b0, b1, 0.078*tS, 0.066*tS, 12, true, true)
	m.gunmetal.addCylinder(b1, b2, 0.050*tS, 0.038*tS, 12, false, true)
	m.gunmetal.addCylinder(b2, b3, 0.064*tS, 0.060*tS, 10, true, true) // muzzle brake

	// Coaxial 7.62mm machine gun barrel alongside main cannon.
	c0 := xf.pt(marmcVec3{0.16 * tS, 0.28 * tS, 0.94 * tS})
	c1 := xf.pt(marmcVec3{0.16 * tS, 0.28 * tS, 1.48 * tS})
	m.gunmetal.addCylinder(c0, c1, 0.022*tS, 0.018*tS, 8, true, true)

	// Twin 4-tube smoke-grenade discharger banks on turret cheeks.
	marmcAddSmokeBank(m, xf, marmcVec3{-0.64 * tS, 0.32 * tS, 0.28 * tS}, -1, 4, tS)
	marmcAddSmokeBank(m, xf, marmcVec3{0.64 * tS, 0.32 * tS, 0.28 * tS}, 1, 4, tS)

	// Commander's armored cupola hatch + periscope optics pod on turret roof.
	cupolaBase := xf.pt(marmcVec3{-0.22 * tS, 0.56 * tS, -0.22 * tS})
	cupolaTop := xf.pt(marmcVec3{-0.22 * tS, 0.72 * tS, -0.22 * tS})
	m.armorAccent.addCylinder(cupolaBase, cupolaTop, 0.28*tS, 0.25*tS, 14, true, true)
	m.gunmetal.addCylinder(cupolaTop, cupolaTop.add(marmcVec3{0, 0.04 * tS, 0}), 0.22*tS, 0.22*tS, 14, false, true)
	// Electro-optical targeting sight on right turret roof.
	sightPos := xf.pt(marmcVec3{0.28 * tS, 0.66 * tS, 0.06 * tS})
	m.gunmetal.addOrientedBox(sightPos, marmcVec3{0.22 * tS, 0.20 * tS, 0.26 * tS}, xf.yaw, 0, 0)
	m.glass.addOrientedBox(xf.pt(marmcVec3{0.28 * tS, 0.66 * tS, 0.20 * tS}), marmcVec3{0.16 * tS, 0.11 * tS, 0.03 * tS}, xf.yaw, 0, 0)
}

// ---------------------------------------------------------------------------
// Style 2: Classic 4x4 Historical / Expedition Faceted Armored Scout Car
// ---------------------------------------------------------------------------

func marmcBuildScout(m *marmcMats, opts marmcOptions, rng *marmcRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	sW := W / 2.5
	sD := D / 5.4
	sH := H / 2.6

	wheelR := math.Min(0.56*sH, 0.58*sD)
	wheelR = math.Max(0.24, math.Min(wheelR, H*0.24))
	tireW := math.Min(0.38*sW, W*0.18)
	trackX := W*0.5 - tireW*0.5

	bellyY := wheelR * 0.74
	chineY := wheelR * 1.48
	hoodY := H * 0.56
	roofY := H * 0.72
	if roofY < chineY+0.44*sH {
		roofY = chineY + 0.44*sH
	}

	hwBelly := W * 0.26
	hwChine := W * 0.44
	hwRoof := W * 0.30
	halfD := D * 0.5

	// 6-point hexagonal faceted scout car cross-section (classic angled armor plates).
	makeHex := func(wB, wC, wT, yB, yC, yT float64) [][2]float64 {
		return [][2]float64{
			{-wB, yB},
			{wB, yB},
			{wC, yC},
			{wT, yT},
			{-wT, yT},
			{-wC, yC},
		}
	}

	zRear := -halfD * 0.94
	zRearEng := -halfD * 0.54
	zCabRear := -halfD * 0.42
	zCabFront := halfD * 0.22
	zHoodFront := halfD * 0.88
	zNose := halfD * 0.98

	// Rear sloped engine deck -> tall faceted fighting compartment -> tapered sloped front hood.
	pRear := makeHex(hwBelly*0.80, hwChine*0.82, hwRoof*0.78, bellyY+0.12*sH, chineY, hoodY-0.06*sH)
	pRearEng := makeHex(hwBelly*0.92, hwChine*0.94, hwRoof*0.92, bellyY, chineY, hoodY+0.08*sH)
	pCabRear := makeHex(hwBelly, hwChine, hwRoof, bellyY, chineY, roofY)
	pCabFront := makeHex(hwBelly, hwChine, hwRoof*0.96, bellyY, chineY, roofY)
	pHoodBase := makeHex(hwBelly*0.92, hwChine*0.84, hwRoof*0.82, bellyY, chineY, hoodY+0.04*sH)
	pHoodFront := makeHex(hwBelly*0.76, hwChine*0.70, hwRoof*0.64, bellyY+0.08*sH, chineY-0.02*sH, hoodY-0.12*sH)
	pNose := makeHex(hwBelly*0.60, hwChine*0.58, hwRoof*0.52, bellyY+0.18*sH, chineY-0.04*sH, hoodY-0.22*sH)

	m.armor.addHullSection(zRear, zRearEng, pRear, pRearEng, true, false)
	m.armor.addHullSection(zRearEng, zCabRear, pRearEng, pCabRear, false, false)
	m.armor.addHullSection(zCabRear, zCabFront, pCabRear, pCabFront, false, false)
	m.armor.addHullSection(zCabFront, zCabFront+halfD*0.18, pCabFront, pHoodBase, false, false)
	m.armor.addHullSection(zCabFront+halfD*0.18, zHoodFront, pHoodBase, pHoodFront, false, false)
	m.armor.addHullSection(zHoodFront, zNose, pHoodFront, pNose, false, true)

	// 4 oversized off-road lugged tires (2 axles).
	axleZs := [2]float64{-halfD * 0.58, halfD * 0.56}
	for _, az := range axleZs {
		phase := rng.rangeF(0, 0.5)
		marmcAddWheel(m, marmcVec3{-trackX, wheelR, az}, wheelR, tireW, -1, 16, phase)
		marmcAddWheel(m, marmcVec3{trackX, wheelR, az}, wheelR, tireW, 1, 16, phase+0.2)
	}

	// Flared angular fenders over each wheel + front & rear steel bumpers.
	for _, az := range axleZs {
		for _, side := range []float64{-1, 1} {
			fx := side * trackX
			m.armorAccent.addBox(marmcVec3{fx, wheelR*2.0 + 0.08*sH, az}, marmcVec3{tireW * 1.12, 0.055 * sH, wheelR * 1.65})
			m.armorAccent.addOrientedBox(marmcVec3{fx, wheelR*1.82 + 0.04*sH, az + wheelR*0.92}, marmcVec3{tireW * 1.10, 0.05 * sH, wheelR * 0.65}, 0, 0.52, 0)
			m.armorAccent.addOrientedBox(marmcVec3{fx, wheelR*1.82 + 0.04*sH, az - wheelR*0.92}, marmcVec3{tireW * 1.10, 0.05 * sH, wheelR * 0.65}, 0, -0.52, 0)
		}
	}
	m.gunmetal.addBox(marmcVec3{0, bellyY + 0.24*sH, zNose + 0.06*sD}, marmcVec3{W * 0.78, 0.14 * sH, 0.14 * sD})
	m.gunmetal.addBox(marmcVec3{0, bellyY + 0.22*sH, zRear - 0.05*sD}, marmcVec3{W * 0.72, 0.12 * sH, 0.12 * sD})

	// Front armored radiator grille slats on sloped nose.
	for i := 0; i < 4; i++ {
		ly := bellyY + 0.34*sH + float64(i)*0.07*sH
		m.gunmetal.addBox(marmcVec3{0, ly, zNose + 0.01*sD}, marmcVec3{W * 0.36, 0.032 * sH, 0.04 * sD})
	}

	// Driver's armored vision visor slit with hinged armored brow + ballistic glass.
	visorZ := zCabFront + halfD*0.10
	visorY := hoodY + (roofY-hoodY)*0.48
	m.armorAccent.addOrientedBox(marmcVec3{0, visorY + 0.08*sH, visorZ + 0.06*sD}, marmcVec3{W * 0.52, 0.045 * sH, 0.18 * sD}, 0, -0.28, 0)
	m.glass.addBox(marmcVec3{-W * 0.14, visorY, visorZ + 0.02*sD}, marmcVec3{0.22 * sW, 0.09 * sH, 0.05 * sD})
	m.glass.addBox(marmcVec3{W * 0.14, visorY, visorZ + 0.02*sD}, marmcVec3{0.22 * sW, 0.09 * sH, 0.05 * sD})

	// Side vision visors on fighting compartment flanks.
	for _, side := range []float64{-1, 1} {
		vx := side * (hwChine*0.76 + 0.02*sW)
		m.armorAccent.addBox(marmcVec3{vx, visorY + 0.03*sH, -halfD * 0.08}, marmcVec3{0.08 * sW, 0.14 * sH, 0.34 * sD})
		m.glass.addBox(marmcVec3{vx + side*0.03*sW, visorY + 0.02*sH, -halfD * 0.08}, marmcVec3{0.04 * sW, 0.075 * sH, 0.24 * sD})
		marmcAddTowShackle(m, marmcVec3{side * W * 0.26, bellyY + 0.24*sH, zNose + 0.10*sD}, 1, sW*0.9)
	}

	// Side-mounted spare wheel on left flank + exhaust muffler & stowage crate on right flank.
	marmcAddSpareWheel(m, marmcVec3{-hwChine - tireW*0.34, chineY + 0.10*sH, -halfD * 0.06}, wheelR*0.88, tireW*0.84, -1)
	m.gunmetal.addCylinder(
		marmcVec3{hwChine + 0.08*sW, chineY + 0.08*sH, -halfD * 0.34},
		marmcVec3{hwChine + 0.08*sW, chineY + 0.08*sH, -halfD * 0.80},
		0.075*sH, 0.075*sH, 10, true, true,
	)
	m.armorAccent.addBox(marmcVec3{0, hoodY + 0.12*sH, -halfD * 0.72}, marmcVec3{W * 0.44, 0.20 * sH, 0.38 * sD})

	// Fender-mounted armored blackout headlights + rear taillights + amber beacon + whip antenna.
	for _, side := range []float64{-1, 1} {
		hlPos := marmcVec3{side * (trackX - tireW*0.18), wheelR*2.0 + 0.18*sH, halfD * 0.68}
		m.gunmetal.addCylinder(hlPos.add(marmcVec3{0, 0, -0.09 * sD}), hlPos.add(marmcVec3{0, 0, 0.06 * sD}), 0.09*sH, 0.09*sH, 12, true, true)
		m.headlight.addCylinder(hlPos.add(marmcVec3{0, 0, 0.06 * sD}), hlPos.add(marmcVec3{0, 0, 0.085 * sD}), 0.072*sH, 0.072*sH, 12, false, true)

		tlPos := marmcVec3{side * hwChine * 0.72, chineY + 0.12*sH, zRear - 0.03*sD}
		m.gunmetal.addBox(tlPos, marmcVec3{0.14 * sW, 0.09 * sH, 0.06 * sD})
		m.taillight.addBox(tlPos.add(marmcVec3{0, 0, -0.035 * sD}), marmcVec3{0.10 * sW, 0.06 * sH, 0.02 * sD})
	}
	marmcAddWhipAntenna(m, marmcVec3{hwRoof * 0.72, roofY, -halfD * 0.36}, 0.96*sH, -0.14*sD, 0.05*sW)
	beaconBase := marmcVec3{-hwRoof * 0.62, roofY, -halfD * 0.36}
	m.gunmetal.addCylinder(beaconBase, beaconBase.add(marmcVec3{0, 0.06 * sH, 0}), 0.055*sW, 0.05*sW, 10, true, true)
	m.strobe.addCylinder(beaconBase.add(marmcVec3{0, 0.06 * sH, 0}), beaconBase.add(marmcVec3{0, 0.16 * sH, 0}), 0.048*sW, 0.042*sW, 10, false, true)

	// Domed / Octagonal Rotating Roof Machine-Gun Turret (yaw controlled by -turret).
	turretPivot := marmcVec3{0, roofY, -halfD * 0.06}
	xf := marmcXform{pivot: turretPivot, yaw: opts.Turret * math.Pi / 180.0}
	tS := math.Min(sW, sH)

	// Turret race ring + tapered octagonal turret body + domed cupola lid.
	m.gunmetal.addCylinder(turretPivot.add(marmcVec3{0, -0.02 * tS, 0}), turretPivot.add(marmcVec3{0, 0.07 * tS, 0}), 0.62*tS, 0.62*tS, 16, true, true)
	m.armor.addCylinder(turretPivot.add(marmcVec3{0, 0.06 * tS, 0}), turretPivot.add(marmcVec3{0, 0.44 * tS, 0}), 0.58*tS, 0.44*tS, 8, true, true)
	m.armorAccent.addCylinder(turretPivot.add(marmcVec3{0, 0.44 * tS, 0}), turretPivot.add(marmcVec3{0, 0.54 * tS, 0}), 0.34*tS, 0.24*tS, 12, false, true)

	// Mantlet + heavy machine gun / 20mm autocannon + perforated barrel shroud.
	m.armorAccent.addOrientedBox(xf.pt(marmcVec3{0, 0.26 * tS, 0.50 * tS}), marmcVec3{0.34 * tS, 0.22 * tS, 0.22 * tS}, xf.yaw, 0, 0)
	m.gunmetal.addCylinder(xf.pt(marmcVec3{0, 0.26 * tS, 0.56 * tS}), xf.pt(marmcVec3{0, 0.26 * tS, 1.18 * tS}), 0.058*tS, 0.052*tS, 10, true, true)
	m.gunmetal.addCylinder(xf.pt(marmcVec3{0, 0.26 * tS, 1.18 * tS}), xf.pt(marmcVec3{0, 0.26 * tS, 1.72 * tS}), 0.034*tS, 0.028*tS, 10, false, true)
	m.gunmetal.addCylinder(xf.pt(marmcVec3{0, 0.26 * tS, 1.72 * tS}), xf.pt(marmcVec3{0, 0.26 * tS, 1.84 * tS}), 0.044*tS, 0.044*tS, 8, true, true)

	// Turret side vision blocks & twin 2-tube smoke dischargers.
	m.glass.addOrientedBox(xf.pt(marmcVec3{-0.48 * tS, 0.28 * tS, 0.05 * tS}), marmcVec3{0.04 * tS, 0.07 * tS, 0.16 * tS}, xf.yaw, 0, 0)
	m.glass.addOrientedBox(xf.pt(marmcVec3{0.48 * tS, 0.28 * tS, 0.05 * tS}), marmcVec3{0.04 * tS, 0.07 * tS, 0.16 * tS}, xf.yaw, 0, 0)
	marmcAddSmokeBank(m, xf, marmcVec3{-0.48 * tS, 0.26 * tS, 0.22 * tS}, -1, 2, tS*0.9)
	marmcAddSmokeBank(m, xf, marmcVec3{0.48 * tS, 0.26 * tS, 0.22 * tS}, 1, 2, tS*0.9)
}

// ---------------------------------------------------------------------------
// Style 3: Heavy Urban Tactical SWAT 4x4 Armored Response Carrier
// ---------------------------------------------------------------------------

func marmcBuildSWAT(m *marmcMats, opts marmcOptions, rng *marmcRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	sW := W / 2.6
	sD := D / 6.0
	sH := H / 2.8

	wheelR := math.Min(0.54*sH, 0.56*sD)
	wheelR = math.Max(0.24, math.Min(wheelR, H*0.23))
	tireW := math.Min(0.38*sW, W*0.17)
	trackX := W*0.5 - tireW*0.5

	bellyY := wheelR * 0.72
	beltY := wheelR * 1.72
	hoodY := H * 0.56
	roofY := H * 0.80
	if roofY < beltY+0.68*sH {
		roofY = beltY + 0.68*sH
	}

	hwBody := W * 0.44
	hwRoof := W * 0.39
	halfD := D * 0.5

	makeBoxPoly := func(wB, wM, wT, yB, yM, yT float64) [][2]float64 {
		return [][2]float64{
			{-wB, yB},
			{wB, yB},
			{wM, yM},
			{wT, yT},
			{-wT, yT},
			{-wM, yM},
		}
	}

	zRear := -halfD * 0.94
	zWindBase := halfD * 0.34
	zWindTop := halfD * 0.20
	zHoodFront := halfD * 0.86

	// Rear & mid tactical troop compartment -> sloped armored windshield -> boxy armored hood.
	pRear := makeBoxPoly(hwBody*0.92, hwBody, hwRoof, bellyY, beltY, roofY)
	pCabFront := makeBoxPoly(hwBody*0.92, hwBody, hwRoof, bellyY, beltY, roofY)
	pWindBase := makeBoxPoly(hwBody*0.92, hwBody, hwBody*0.92, bellyY, beltY, hoodY+0.04*sH)
	pHoodFront := makeBoxPoly(hwBody*0.86, hwBody*0.94, hwBody*0.86, bellyY+0.06*sH, beltY-0.04*sH, hoodY-0.08*sH)

	m.armor.addHullSection(zRear, zWindTop, pRear, pCabFront, true, false)
	m.armor.addHullSection(zWindTop, zWindBase, pCabFront, pWindBase, false, false)
	m.armor.addHullSection(zWindBase, zHoodFront, pWindBase, pHoodFront, false, true)

	// 4 heavy-duty tactical run-flat tires (2 axles).
	axleZs := [2]float64{-halfD * 0.58, halfD * 0.56}
	for _, az := range axleZs {
		phase := rng.rangeF(0, 0.4)
		marmcAddWheel(m, marmcVec3{-trackX, wheelR, az}, wheelR, tireW, -1, 18, phase)
		marmcAddWheel(m, marmcVec3{trackX, wheelR, az}, wheelR, tireW, 1, 18, phase+0.15)
	}

	// Squared-off tactical wheel arch flares + full-length side running boards & roof grab rails.
	for _, side := range []float64{-1, 1} {
		for _, az := range axleZs {
			fx := side * (hwBody + 0.08*sW)
			m.armorAccent.addBox(marmcVec3{fx, wheelR*2.0 + 0.08*sH, az}, marmcVec3{0.18 * sW, 0.07 * sH, wheelR * 1.80})
		}
		// Full-length heavy steel side running board between axles.
		rbX := side * (hwBody + 0.16*sW)
		m.gunmetal.addBox(marmcVec3{rbX, bellyY + 0.06*sH, 0}, marmcVec3{0.24 * sW, 0.06 * sH, D * 0.42})
		// Roofline tactical team grab rail bar with stanchions.
		railX := side * (hwRoof + 0.08*sW)
		railY := roofY - 0.06*sH
		m.gunmetal.addCylinder(marmcVec3{railX, railY, -halfD * 0.82}, marmcVec3{railX, railY, halfD * 0.12}, 0.022*sW, 0.022*sW, 8, true, true)
		for k := 0; k < 4; k++ {
			sz := -halfD*0.76 + float64(k)*halfD*0.28
			m.gunmetal.addCylinder(marmcVec3{side * hwRoof, railY, sz}, marmcVec3{railX, railY, sz}, 0.018*sW, 0.018*sW, 6, false, false)
		}

		// Recessed side ballistic glass windows (driver + 2 troop windows) & gun ports.
		winY := beltY + (roofY-beltY)*0.56
		for _, wz := range []float64{halfD * 0.02, -halfD * 0.36, -halfD * 0.72} {
			wx := side * (hwBody*0.97 + 0.01*sW)
			m.armorAccent.addBox(marmcVec3{wx, winY, wz}, marmcVec3{0.05 * sW, 0.34 * sH, 0.46 * sD})
			m.glass.addBox(marmcVec3{wx + side*0.02*sW, winY, wz}, marmcVec3{0.03 * sW, 0.24 * sH, 0.36 * sD})
			// Circular firing port below troop windows.
			m.gunmetal.addCylinder(
				marmcVec3{side * (hwBody - 0.02*sW), winY - 0.24*sH, wz},
				marmcVec3{side * (hwBody + 0.04*sW), winY - 0.24*sH, wz},
				0.048*sH, 0.048*sH, 10, false, true,
			)
		}
	}

	// Sloped ballistic windshield + armored horizontal slat guards.
	wsCenterY := hoodY + (roofY-hoodY)*0.50
	wsCenterZ := 0.5*(zWindTop+zWindBase) + 0.03*sD
	wsPitch := math.Atan2(zWindBase-zWindTop, roofY-hoodY)
	for _, side := range []float64{-1, 1} {
		m.glass.addOrientedBox(
			marmcVec3{side * hwRoof * 0.44, wsCenterY, wsCenterZ},
			marmcVec3{hwRoof * 0.76, (roofY - hoodY) * 0.78, 0.04 * sD},
			0, wsPitch, 0,
		)
	}
	// Armored slat louver bars across windshield.
	for i := 0; i < 4; i++ {
		frac := float64(i)/3.0 - 0.5
		sy := wsCenterY + frac*(roofY-hoodY)*0.56
		sz := wsCenterZ + 0.05*sD - frac*(zWindBase-zWindTop)*0.56
		m.gunmetal.addBox(marmcVec3{0, sy, sz}, marmcVec3{hwRoof * 1.72, 0.032 * sH, 0.04 * sD})
	}

	// Heavy Front Bull-Bar & Battering Ram assembly.
	bumperZ := zHoodFront + 0.14*sD
	m.gunmetal.addBox(marmcVec3{0, bellyY + 0.24*sH, bumperZ}, marmcVec3{W * 0.88, 0.24 * sH, 0.22 * sD})
	// Horizontal bull-bar guard tubes & vertical push-bars.
	for _, by := range []float64{bellyY + 0.50*sH, bellyY + 0.76*sH} {
		m.gunmetal.addCylinder(
			marmcVec3{-W * 0.42, by, bumperZ + 0.04*sD},
			marmcVec3{W * 0.42, by, bumperZ + 0.04*sD},
			0.038*sH, 0.038*sH, 10, true, true,
		)
	}
	for _, bx := range []float64{-W * 0.24, W * 0.24} {
		m.gunmetal.addBox(marmcVec3{bx, bellyY + 0.52*sH, bumperZ + 0.04*sD}, marmcVec3{0.08 * sW, 0.66 * sH, 0.12 * sD})
	}
	// Forward battering-ram steel beam projecting from bumper center.
	m.gunmetal.addBeam(
		marmcVec3{0, bellyY + 0.26*sH, bumperZ + 0.06*sD},
		marmcVec3{0, bellyY + 0.26*sH, halfD * 1.00},
		0.22*sW, 0.20*sH,
	)
	m.armorAccent.addBox(marmcVec3{0, bellyY + 0.26*sH, halfD * 1.00}, marmcVec3{0.34 * sW, 0.28 * sH, 0.07 * sD})

	// Armored radiator grille slats + front headlights + rear twin doors & taillights.
	for i := 0; i < 4; i++ {
		gy := bellyY + 0.46*sH + float64(i)*0.09*sH
		m.gunmetal.addBox(marmcVec3{0, gy, zHoodFront + 0.02*sD}, marmcVec3{W * 0.44, 0.036 * sH, 0.04 * sD})
	}
	for _, side := range []float64{-1, 1} {
		hlPos := marmcVec3{side * hwBody * 0.66, bellyY + 0.58*sH, zHoodFront + 0.02*sD}
		m.gunmetal.addBox(hlPos, marmcVec3{0.24 * sW, 0.13 * sH, 0.06 * sD})
		m.headlight.addBox(hlPos.add(marmcVec3{0, 0, 0.035 * sD}), marmcVec3{0.18 * sW, 0.085 * sH, 0.02 * sD})

		tlPos := marmcVec3{side * hwBody * 0.74, beltY + 0.08*sH, zRear - 0.03*sD}
		m.gunmetal.addBox(tlPos, marmcVec3{0.16 * sW, 0.22 * sH, 0.06 * sD})
		m.taillight.addBox(tlPos.add(marmcVec3{0, 0, -0.035 * sD}), marmcVec3{0.11 * sW, 0.16 * sH, 0.02 * sD})

		// Rear ballistic door window.
		m.glass.addBox(marmcVec3{side * hwRoof * 0.34, beltY + (roofY-beltY)*0.56, zRear - 0.02*sD}, marmcVec3{0.28 * sW, 0.26 * sH, 0.03 * sD})
	}
	// Rear steel step bumper.
	m.gunmetal.addBox(marmcVec3{0, bellyY + 0.14*sH, zRear - 0.12*sD}, marmcVec3{W * 0.84, 0.12 * sH, 0.22 * sD})

	// Prominent Tactical Red/Blue Police Roof Lightbar on forward cab roof.
	lbY := roofY + 0.09*sH
	lbZ := zWindTop - 0.14*sD
	m.gunmetal.addBox(marmcVec3{0, roofY + 0.02*sH, lbZ}, marmcVec3{hwRoof * 1.48, 0.05 * sH, 0.22 * sD})
	m.gunmetal.addBox(marmcVec3{0, lbY, lbZ}, marmcVec3{0.24 * sW, 0.11 * sH, 0.20 * sD})
	m.taillight.addBox(marmcVec3{-hwRoof * 0.44, lbY, lbZ}, marmcVec3{hwRoof * 0.56, 0.10 * sH, 0.19 * sD}) // Red half
	m.strobe.addBox(marmcVec3{hwRoof * 0.44, lbY, lbZ}, marmcVec3{hwRoof * 0.56, 0.10 * sH, 0.19 * sD})     // Blue half

	// Dual short tactical comms antennas on rear roof.
	marmcAddWhipAntenna(m, marmcVec3{-hwRoof * 0.68, roofY, -halfD * 0.78}, 0.68*sH, -0.06*sD, 0)
	marmcAddWhipAntenna(m, marmcVec3{hwRoof * 0.68, roofY, -halfD * 0.78}, 0.68*sH, -0.06*sD, 0)

	// Rotating Armored Roof Gunner Turret Hatch with 3-Sided Ballistic Shield (yaw controlled by -turret).
	turretPivot := marmcVec3{0, roofY, -halfD * 0.28}
	xf := marmcXform{pivot: turretPivot, yaw: opts.Turret * math.Pi / 180.0}
	tS := math.Min(sW, sH)

	// Armored rotating cupola ring.
	m.gunmetal.addCylinder(turretPivot.add(marmcVec3{0, -0.02 * tS, 0}), turretPivot.add(marmcVec3{0, 0.11 * tS, 0}), 0.52*tS, 0.52*tS, 18, true, true)
	m.armorAccent.addCylinder(turretPivot.add(marmcVec3{0, 0.10 * tS, 0}), turretPivot.add(marmcVec3{0, 0.15 * tS, 0}), 0.48*tS, 0.48*tS, 18, false, true)

	// 3-sided ballistic turret shield (front + left/right angled wings) + armored viewport.
	m.armor.addOrientedBox(xf.pt(marmcVec3{0, 0.36 * tS, 0.42 * tS}), marmcVec3{0.62 * tS, 0.46 * tS, 0.06 * tS}, xf.yaw, 0, 0)
	m.glass.addOrientedBox(xf.pt(marmcVec3{0, 0.46 * tS, 0.44 * tS}), marmcVec3{0.28 * tS, 0.14 * tS, 0.04 * tS}, xf.yaw, 0, 0)
	m.armor.addOrientedBox(xf.pt(marmcVec3{-0.40 * tS, 0.34 * tS, 0.24 * tS}), marmcVec3{0.06 * tS, 0.42 * tS, 0.42 * tS}, xf.yaw+0.42, 0, 0)
	m.armor.addOrientedBox(xf.pt(marmcVec3{0.40 * tS, 0.34 * tS, 0.24 * tS}), marmcVec3{0.06 * tS, 0.42 * tS, 0.42 * tS}, xf.yaw-0.42, 0, 0)

	// Open tilted armored rear hatch lid.
	m.armorAccent.addOrientedBox(xf.pt(marmcVec3{0, 0.36 * tS, -0.46 * tS}), marmcVec3{0.58 * tS, 0.06 * tS, 0.52 * tS}, xf.yaw, -1.15, 0)

	// Tactical roof-mounted turret weapon barrel + smoke/flash launcher tubes.
	m.gunmetal.addCylinder(xf.pt(marmcVec3{0, 0.34 * tS, 0.16 * tS}), xf.pt(marmcVec3{0, 0.34 * tS, 1.15 * tS}), 0.036*tS, 0.026*tS, 10, true, true)
	marmcAddSmokeBank(m, xf, marmcVec3{-0.42 * tS, 0.28 * tS, 0.18 * tS}, -1, 2, tS*0.8)
	marmcAddSmokeBank(m, xf, marmcVec3{0.42 * tS, 0.28 * tS, 0.18 * tS}, 1, 2, tS*0.8)
}

// ---------------------------------------------------------------------------
// Grounding, Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func marmcGround(m *marmcMats) {
	minY := math.Inf(1)
	for _, sub := range m.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, sub := range m.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

func marmcBuildScene(opts marmcOptions) (*scenemodel.Built, marmcReport, error) {
	mats := marmcNewMats()
	rng := marmcNewRNG(opts.Seed)

	switch opts.Style {
	case "recon":
		marmcBuildRecon(mats, opts, rng)
	case "scout":
		marmcBuildScout(mats, opts, rng)
	case "swat":
		marmcBuildSWAT(mats, opts, rng)
	default:
		return nil, marmcReport{}, fmt.Errorf("gen mesh armoredcar: unsupported style %q", opts.Style)
	}

	marmcGround(mats)

	// Per-style PBR armor palette.
	var armorCol, accentCol, hubCol math3d.Vec4
	var armorRough, armorMetal float32
	switch opts.Style {
	case "recon":
		armorCol = math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.21, W: 1.0}
		accentCol = math3d.Vec4{X: 0.17, Y: 0.20, Z: 0.16, W: 1.0}
		hubCol = math3d.Vec4{X: 0.26, Y: 0.27, Z: 0.24, W: 1.0}
		armorMetal, armorRough = 0.28, 0.68
	case "scout":
		armorCol = math3d.Vec4{X: 0.56, Y: 0.50, Z: 0.36, W: 1.0}
		accentCol = math3d.Vec4{X: 0.38, Y: 0.33, Z: 0.23, W: 1.0}
		hubCol = math3d.Vec4{X: 0.36, Y: 0.33, Z: 0.26, W: 1.0}
		armorMetal, armorRough = 0.22, 0.72
	case "swat":
		armorCol = math3d.Vec4{X: 0.11, Y: 0.14, Z: 0.20, W: 1.0}
		accentCol = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0}
		hubCol = math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0}
		armorMetal, armorRough = 0.38, 0.50
	}

	hlMat := scenemodel.Material{
		Name:      "armoredcar_headlight",
		BaseColor: math3d.Vec4{X: 0.42, Y: 0.45, Z: 0.48, W: 1.0},
		Metallic:  0.10,
		Roughness: 0.18,
	}
	tlMat := scenemodel.Material{
		Name:      "armoredcar_taillight",
		BaseColor: math3d.Vec4{X: 0.32, Y: 0.06, Z: 0.06, W: 1.0},
		Metallic:  0.08,
		Roughness: 0.22,
	}
	strobeMat := scenemodel.Material{
		Name:      "armoredcar_strobe",
		BaseColor: math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.08, W: 1.0},
		Metallic:  0.10,
		Roughness: 0.20,
	}
	if opts.Style == "swat" {
		strobeMat.BaseColor = math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.36, W: 1.0}
	}
	if opts.Lit {
		hlMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.86, W: 1.0}
		hlMat.Emissive = math3d.Vec3{X: 1.0, Y: 0.94, Z: 0.76}
		tlMat.BaseColor = math3d.Vec4{X: 0.95, Y: 0.12, Z: 0.10, W: 1.0}
		tlMat.Emissive = math3d.Vec3{X: 0.95, Y: 0.08, Z: 0.05}
		if opts.Style == "swat" {
			strobeMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.50, Z: 1.0, W: 1.0}
			strobeMat.Emissive = math3d.Vec3{X: 0.08, Y: 0.44, Z: 1.0}
		} else {
			strobeMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.65, Z: 0.10, W: 1.0}
			strobeMat.Emissive = math3d.Vec3{X: 0.95, Y: 0.55, Z: 0.05}
		}
	}

	type matDef struct {
		sub *marmcSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "armoredcar_armor",
				BaseColor: armorCol,
				Metallic:  armorMetal,
				Roughness: armorRough,
			},
		},
		{
			sub: mats.armorAccent,
			mat: scenemodel.Material{
				Name:      "armoredcar_accent",
				BaseColor: accentCol,
				Metallic:  0.38,
				Roughness: 0.58,
			},
		},
		{
			sub: mats.gunmetal,
			mat: scenemodel.Material{
				Name:      "armoredcar_gunmetal",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Metallic:  0.82,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "armoredcar_rubber",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.075, Z: 0.08, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.wheelHub,
			mat: scenemodel.Material{
				Name:      "armoredcar_wheel_hub",
				BaseColor: hubCol,
				Metallic:  0.70,
				Roughness: 0.42,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "armoredcar_ballistic_glass",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.18, Z: 0.22, W: 1.0},
				Metallic:  0.15,
				Roughness: 0.12,
			},
		},
		{sub: mats.headlight, mat: hlMat},
		{sub: mats.taillight, mat: tlMat},
		{sub: mats.strobe, mat: strobeMat},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   md.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "armoredcar_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, marmcReport{}, fmt.Errorf("gen mesh armoredcar: build scene graph: %w", err)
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

	rep := marmcReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Turret:    opts.Turret,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: marmcCleanVec3(bMin),
		BoundsMax: marmcCleanVec3(bMax),
	}
	return built, rep, nil
}

func marmcWriteGLB(outPath string, opts marmcOptions) (marmcReport, error) {
	built, rep, err := marmcBuildScene(opts)
	if err != nil {
		return marmcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marmcReport{}, fmt.Errorf("gen mesh armoredcar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marmcReport{}, fmt.Errorf("gen mesh armoredcar: mkdir: %w", err)
	}
	if err := marmcWriteFileAtomic(outPath, glbBytes); err != nil {
		return marmcReport{}, fmt.Errorf("gen mesh armoredcar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func marmcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mesharmoredcar-*.tmp")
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
