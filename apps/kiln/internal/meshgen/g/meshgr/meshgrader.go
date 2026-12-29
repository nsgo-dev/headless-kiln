package meshgr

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgrdrDefaultStyle  = "road"
	mgrdrDefaultWidth  = 3.6
	mgrdrDefaultDepth  = 9.2
	mgrdrDefaultHeight = 3.4
	mgrdrDefaultBlade  = 22.0
	mgrdrDefaultLit    = true
	mgrdrDefaultSeed   = int64(1)
)

var MeshgraderCommand = &clikit.Command{
	Name:    "meshgrader",
	Summary: "Generate procedural 6-wheel motor grader GLBs (road, mining, snow) with arched gooseneck beam, rotating moldboard blade, rear ripper, and panoramic cab",
	Define:  mgrdrDefine,
}

type mgrdrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Blade  float64
	Lit    bool
	Seed   int64
}

type mgrdrReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Blade     float64    `json:"blade"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mgrdrResult struct {
	clikit.Result
	mgrdrReport
}

func mgrdrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		blade   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrdrDefaultStyle, "grader `style`: road, mining, or snow")
	fs.Float64Var(&width, "width", mgrdrDefaultWidth, "overall footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mgrdrDefaultDepth, "overall vehicle `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mgrdrDefaultHeight, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&blade, "blade", mgrdrDefaultBlade, "center moldboard blade yaw `angle` in degrees (-45..45)")
	fs.BoolVar(&lit, "lit", mgrdrDefaultLit, "illuminate headlights, cab floodlights, and amber roof warning beacon")
	fs.Int64Var(&seed, "seed", mgrdrDefaultSeed, "deterministic PRNG `seed` for tire lug, bolt, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grader takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grader needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "road", "mining", "snow":
		default:
			return clikit.Usagef("-style must be road, mining, or snow, got %q", style)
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
		if math.IsNaN(blade) || math.IsInf(blade, 0) || blade < -45 || blade > 45 {
			return clikit.Usagef("-blade must be finite and in [-45, 45], got %v", blade)
		}

		opts := mgrdrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Blade:  blade,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mgrdrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrdrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgrader"},
			mgrdrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, blade=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Blade, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mgrdrRNG struct {
	state uint64
}

func mgrdrNewRNG(seed int64) *mgrdrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mgrdrRNG{state: s}
}

func (r *mgrdrRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgrdrRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mgrdrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mgrdrVec3 struct {
	x, y, z float64
}

func (v mgrdrVec3) add(o mgrdrVec3) mgrdrVec3 { return mgrdrVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgrdrVec3) sub(o mgrdrVec3) mgrdrVec3 { return mgrdrVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgrdrVec3) scale(s float64) mgrdrVec3 {
	return mgrdrVec3{v.x * s, v.y * s, v.z * s}
}
func (v mgrdrVec3) cross(o mgrdrVec3) mgrdrVec3 {
	return mgrdrVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mgrdrVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mgrdrVec3) norm() mgrdrVec3 {
	l := v.len()
	if l < 1e-12 {
		return mgrdrVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mgrdrOrthoBasis(dir mgrdrVec3) (mgrdrVec3, mgrdrVec3) {
	d := dir.norm()
	ref := mgrdrVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mgrdrVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mgrdrRotateEuler(p mgrdrVec3, yaw, pitch, roll float64) mgrdrVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mgrdrVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mgrdrRotateY(p mgrdrVec3, yaw float64) mgrdrVec3 {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mgrdrVec3{
		x: p.x*cy + p.z*sy,
		y: p.y,
		z: -p.x*sy + p.z*cy,
	}
}

func mgrdrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type mgrdrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mgrdrSubmesh) addVert(p, n mgrdrVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgrdrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mgrdrSubmesh) addQuad(p0, p1, p2, p3, n mgrdrVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mgrdrSubmesh) addBox(center, size mgrdrVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mgrdrSubmesh) addOrientedBox(center, size mgrdrVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mgrdrVec3
		n   mgrdrVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{
			pts: [4]mgrdrVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mgrdrVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		// -Z back
		{
			pts: [4]mgrdrVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mgrdrVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		// +X right
		{
			pts: [4]mgrdrVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mgrdrVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		// -X left
		{
			pts: [4]mgrdrVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mgrdrVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		// +Y top
		{
			pts: [4]mgrdrVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mgrdrVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		// -Y bottom
		{
			pts: [4]mgrdrVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mgrdrVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mgrdrRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mgrdrVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mgrdrRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mgrdrSubmesh) addBeam(p0, p1 mgrdrVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mgrdrOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mgrdrVec3) [4]mgrdrVec3 {
		return [4]mgrdrVec3{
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

// addTaperedBeam sweeps a rectangular section from p0 (w0 x h0) to p1 (w1 x h1)
// using world-X as horizontal width and perpendicular-up for height.
func (s *mgrdrSubmesh) addSpineSegment(p0, p1 mgrdrVec3, w0, h0, w1, h1 float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	right := mgrdrVec3{1, 0, 0}
	up := d.cross(right).norm()
	if up.y < 0 {
		up = up.scale(-1)
	}
	right = up.cross(d).norm()

	ring := func(base mgrdrVec3, w, h float64) [4]mgrdrVec3 {
		hw, hh := w*0.5, h*0.5
		return [4]mgrdrVec3{
			base.add(right.scale(-hw)).add(up.scale(-hh)),
			base.add(right.scale(hw)).add(up.scale(-hh)),
			base.add(right.scale(hw)).add(up.scale(hh)),
			base.add(right.scale(-hw)).add(up.scale(hh)),
		}
	}
	c0 := ring(p0, w0, h0)
	c1 := ring(p1, w1, h1)

	addFace := func(a, b, c, dd mgrdrVec3, uLen, vLen float64) {
		n := b.sub(a).cross(dd.sub(a)).norm()
		s.addQuad(a, b, c, dd, n, 0, 0, uLen, vLen)
	}
	addFace(c0[0], c0[1], c1[1], c1[0], w0, length)
	addFace(c0[1], c0[2], c1[2], c1[1], h0, length)
	addFace(c0[2], c0[3], c1[3], c1[2], w0, length)
	addFace(c0[3], c0[0], c1[0], c1[3], h0, length)
	addFace(c0[3], c0[2], c0[1], c0[0], w0, h0)
	addFace(c1[0], c1[1], c1[2], c1[3], w1, h1)
}

func (s *mgrdrSubmesh) addCylinder(p0, p1 mgrdrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mgrdrOrthoBasis(d)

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

func (s *mgrdrSubmesh) addHollowRing(center mgrdrVec3, innerR, outerR, height float64, segs int) {
	if segs < 6 || outerR <= innerR || height <= 0 {
		return
	}
	y0 := center.y - height*0.5
	y1 := center.y + height*0.5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := mgrdrVec3{center.x + outerR*c0, y0, center.z + outerR*s0}
		o10 := mgrdrVec3{center.x + outerR*c1, y0, center.z + outerR*s1}
		o11 := mgrdrVec3{center.x + outerR*c1, y1, center.z + outerR*s1}
		o01 := mgrdrVec3{center.x + outerR*c0, y1, center.z + outerR*s0}

		i00 := mgrdrVec3{center.x + innerR*c0, y0, center.z + innerR*s0}
		i10 := mgrdrVec3{center.x + innerR*c1, y0, center.z + innerR*s1}
		i11 := mgrdrVec3{center.x + innerR*c1, y1, center.z + innerR*s1}
		i01 := mgrdrVec3{center.x + innerR*c0, y1, center.z + innerR*s0}

		nOut := mgrdrVec3{c0 + c1, 0, s0 + s1}.norm()
		nIn := nOut.scale(-1)
		s.addQuad(o10, o00, o01, o11, nOut, t1, 0, t0, height)
		s.addQuad(i00, i10, i11, i01, nIn, t1, 0, t0, height)
		s.addQuad(o01, i01, i11, o11, mgrdrVec3{0, 1, 0}, t1, 0, t0, outerR-innerR)
		s.addQuad(i00, o00, o10, i10, mgrdrVec3{0, -1, 0}, t1, 0, t0, outerR-innerR)
	}
}

// addCurvedBlade builds a thick concave C-section moldboard or snow-wing blade
// centered at center, rotated by yaw around Y.
func (s *mgrdrSubmesh) addCurvedBlade(center mgrdrVec3, width, height, depth, thick, yaw float64, profileSegs int) {
	if profileSegs < 4 {
		profileSegs = 6
	}
	hw := width * 0.5
	hh := height * 0.5
	ht := thick * 0.5

	profilePt := func(t float64) (y, z float64) {
		// t in [0, 1] from bottom to top; concave toward +Z.
		u := t*2.0 - 1.0 // -1..+1
		y = u * hh
		z = depth * (u * u) // bottom & top protrude +Z, belly curves back to 0
		return y, z
	}
	profileNorm := func(t float64) (ny, nz float64) {
		u := t*2.0 - 1.0
		dy := 2.0 * hh
		dz := 4.0 * depth * u
		// Forward (+Z) normal to curve (y(u), z(u)) is (-dz, dy) normalized.
		l := math.Hypot(dz, dy)
		if l < 1e-9 {
			return 0, 1
		}
		return -dz / l, dy / l
	}

	toWorld := func(local mgrdrVec3) mgrdrVec3 {
		return center.add(mgrdrRotateY(local, yaw))
	}
	rotNorm := func(n mgrdrVec3) mgrdrVec3 {
		return mgrdrRotateY(n, yaw).norm()
	}

	// Build front (concave +Z) and back (convex -Z) curved surfaces plus end caps.
	for i := 0; i < profileSegs; i++ {
		t0 := float64(i) / float64(profileSegs)
		t1 := float64(i+1) / float64(profileSegs)
		y0, z0 := profilePt(t0)
		y1, z1 := profilePt(t1)
		ny0, nz0 := profileNorm(t0)
		ny1, nz1 := profileNorm(t1)
		nf := rotNorm(mgrdrVec3{0, ny0 + ny1, nz0 + nz1})
		nb := nf.scale(-1)

		fl0 := toWorld(mgrdrVec3{-hw, y0 + ny0*ht, z0 + nz0*ht})
		fr0 := toWorld(mgrdrVec3{hw, y0 + ny0*ht, z0 + nz0*ht})
		fr1 := toWorld(mgrdrVec3{hw, y1 + ny1*ht, z1 + nz1*ht})
		fl1 := toWorld(mgrdrVec3{-hw, y1 + ny1*ht, z1 + nz1*ht})
		s.addQuad(fl0, fr0, fr1, fl1, nf, 0, t0, width, t1)

		bl0 := toWorld(mgrdrVec3{-hw, y0 - ny0*ht, z0 - nz0*ht})
		br0 := toWorld(mgrdrVec3{hw, y0 - ny0*ht, z0 - nz0*ht})
		br1 := toWorld(mgrdrVec3{hw, y1 - ny1*ht, z1 - nz1*ht})
		bl1 := toWorld(mgrdrVec3{-hw, y1 - ny1*ht, z1 - nz1*ht})
		s.addQuad(br0, bl0, bl1, br1, nb, 0, t0, width, t1)

		// Left and right side thickness caps.
		nL := rotNorm(mgrdrVec3{-1, 0, 0})
		nR := rotNorm(mgrdrVec3{1, 0, 0})
		s.addQuad(bl0, fl0, fl1, bl1, nL, 0, t0, thick, t1)
		s.addQuad(fr0, br0, br1, fr1, nR, 0, t0, thick, t1)

		if i == 0 {
			nBot := rotNorm(mgrdrVec3{0, -1, 0})
			s.addQuad(bl0, br0, fr0, fl0, nBot, 0, 0, width, thick)
		}
		if i == profileSegs-1 {
			nTop := rotNorm(mgrdrVec3{0, 1, 0})
			s.addQuad(fl1, fr1, br1, bl1, nTop, 0, 0, width, thick)
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mgrdrMats struct {
	paint  *mgrdrSubmesh
	steel  *mgrdrSubmesh
	chrome *mgrdrSubmesh
	rubber *mgrdrSubmesh
	rim    *mgrdrSubmesh
	glass  *mgrdrSubmesh
	light  *mgrdrSubmesh
	beacon *mgrdrSubmesh
}

func mgrdrNewMats() *mgrdrMats {
	return &mgrdrMats{
		paint:  &mgrdrSubmesh{},
		steel:  &mgrdrSubmesh{},
		chrome: &mgrdrSubmesh{},
		rubber: &mgrdrSubmesh{},
		rim:    &mgrdrSubmesh{},
		glass:  &mgrdrSubmesh{},
		light:  &mgrdrSubmesh{},
		beacon: &mgrdrSubmesh{},
	}
}

func (m *mgrdrMats) all() []*mgrdrSubmesh {
	return []*mgrdrSubmesh{
		m.paint, m.steel, m.chrome, m.rubber, m.rim, m.glass, m.light, m.beacon,
	}
}

// ---------------------------------------------------------------------------
// Component Builders
// ---------------------------------------------------------------------------

func mgrdrAddWheel(m *mgrdrMats, center mgrdrVec3, radius, width float64, isRight bool, rng *mgrdrRNG) {
	hw := width * 0.5
	pL := mgrdrVec3{center.x - hw, center.y, center.z}
	pR := mgrdrVec3{center.x + hw, center.y, center.z}

	// Main tire carcass (slightly recessed by lug depth so tread lugs touch y=0).
	lugDepth := radius * 0.055
	carcassR := radius - lugDepth
	shoulderR := carcassR * 0.92
	rimR := radius * 0.52

	// Stepped sidewall-to-tread carcass profile.
	m.rubber.addCylinder(
		mgrdrVec3{center.x - hw*0.86, center.y, center.z},
		mgrdrVec3{center.x + hw*0.86, center.y, center.z},
		carcassR, carcassR, 24, false, false,
	)
	m.rubber.addCylinder(pL, mgrdrVec3{center.x - hw*0.86, center.y, center.z}, shoulderR, carcassR, 24, true, false)
	m.rubber.addCylinder(mgrdrVec3{center.x + hw*0.86, center.y, center.z}, pR, carcassR, shoulderR, 24, false, true)

	// Deep radial grader tread lugs around tire circumference.
	numLugs := 18
	lugPhase := rng.rangeF(0, 2.0*math.Pi/float64(numLugs))
	lugW := width * 0.42
	lugLen := (2.0 * math.Pi * radius / float64(numLugs)) * 0.42
	for i := 0; i < numLugs; i++ {
		ang := lugPhase + float64(i)*2.0*math.Pi/float64(numLugs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Stagger left and right half-width chevron lugs.
		for _, side := range []float64{-1, 1} {
			aOff := ang + side*0.07
			c2, s2 := math.Cos(aOff), math.Sin(aOff)
			rMid := carcassR + lugDepth*0.5
			pos := mgrdrVec3{
				x: center.x + side*width*0.21,
				y: center.y + rMid*c2,
				z: center.z + rMid*s2,
			}
			// Orient lug tangentially around X axis (pitch = aOff).
			m.rubber.addOrientedBox(pos, mgrdrVec3{lugW, lugDepth, lugLen}, 0, aOff, 0)
		}
		_ = ca
		_ = sa
	}

	// Heavy steel wheel rim & planetary hubcap.
	outerSign := -1.0
	if isRight {
		outerSign = 1.0
	}
	rimIn := mgrdrVec3{center.x - hw*0.90, center.y, center.z}
	rimOut := mgrdrVec3{center.x + hw*0.90, center.y, center.z}
	m.rim.addCylinder(rimIn, rimOut, rimR, rimR, 18, true, true)

	// Planetary hub boss protruding on outer face.
	hubBase := mgrdrVec3{center.x + outerSign*hw*0.85, center.y, center.z}
	hubTip := mgrdrVec3{center.x + outerSign*(hw*1.04), center.y, center.z}
	m.steel.addCylinder(hubBase, hubTip, rimR*0.46, rimR*0.38, 14, false, true)

	// Ring of wheel lug nuts on outer rim face.
	numBolts := 8
	boltR := rimR * 0.68
	for i := 0; i < numBolts; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(numBolts)
		bx := center.x + outerSign*(hw*0.93)
		by := center.y + boltR*math.Cos(ang)
		bz := center.z + boltR*math.Sin(ang)
		m.chrome.addCylinder(
			mgrdrVec3{bx - outerSign*0.02, by, bz},
			mgrdrVec3{bx + outerSign*0.03, by, bz},
			0.028, 0.024, 6, false, true,
		)
	}
}

func mgrdrAddHydraulicCylinder(m *mgrdrMats, pBase, pTip mgrdrVec3, barrelR, rodR, barrelFrac float64) {
	dir := pTip.sub(pBase)
	if dir.len() < 1e-5 {
		return
	}
	pMid := pBase.add(dir.scale(barrelFrac))
	// Dark steel outer barrel + collar.
	m.steel.addCylinder(pBase, pMid, barrelR, barrelR, 12, true, true)
	m.steel.addCylinder(pMid.sub(dir.norm().scale(0.05)), pMid.add(dir.norm().scale(0.02)), barrelR*1.18, barrelR*1.18, 12, true, true)
	// Gleaming chrome piston rod.
	m.chrome.addCylinder(pMid, pTip, rodR, rodR, 12, false, true)
}

func mgrdrBuildGooseneckAndFrame(m *mgrdrMats, style string, zFront, zTandem, frontTrack, rearTrack, tireR float64) {
	beamScale := 1.0
	if style == "mining" {
		beamScale = 1.18
	}

	// Front steerable leaning-wheel axle beam & bolster.
	axleY := tireR
	m.steel.addBox(mgrdrVec3{0, axleY, zFront}, mgrdrVec3{frontTrack * 1.92, 0.22 * beamScale, 0.24 * beamScale})
	// Front tie-rod & leaning wheel cylinder.
	m.steel.addCylinder(
		mgrdrVec3{-frontTrack * 0.88, axleY - 0.14, zFront - 0.14},
		mgrdrVec3{frontTrack * 0.88, axleY - 0.14, zFront - 0.14},
		0.038, 0.038, 8, true, true,
	)
	mgrdrAddHydraulicCylinder(
		m,
		mgrdrVec3{-0.45, axleY + 0.18, zFront + 0.12},
		mgrdrVec3{0.48, axleY + 0.18, zFront + 0.12},
		0.055, 0.034, 0.56,
	)
	// Left & right front steering knuckles.
	for _, side := range []float64{-1, 1} {
		kx := side * (frontTrack - 0.24)
		m.steel.addBox(mgrdrVec3{kx, axleY, zFront}, mgrdrVec3{0.20, 0.36, 0.26})
	}

	// Front gooseneck bolster kingpin tower.
	m.paint.addBox(mgrdrVec3{0, axleY + 0.34, zFront}, mgrdrVec3{0.58 * beamScale, 0.56, 0.54 * beamScale})
	m.steel.addCylinder(
		mgrdrVec3{0, axleY + 0.05, zFront},
		mgrdrVec3{0, axleY + 0.66, zFront},
		0.14, 0.14, 12, true, true,
	)

	// Long arched goose-neck main spine beam (5 smooth box-section segments).
	spinePts := []mgrdrVec3{
		{0, axleY + 0.54, zFront - 0.06},
		{0, 1.56, zFront - 0.68},
		{0, 1.72, 1.55},
		{0, 1.66, 0.55},
		{0, 1.38, -0.35},
		{0, 1.16, -0.95},
	}
	widths := []float64{0.34, 0.38, 0.42, 0.44, 0.50, 0.62}
	heights := []float64{0.36, 0.42, 0.44, 0.46, 0.48, 0.42}
	for i := 0; i < len(spinePts)-1; i++ {
		m.paint.addSpineSegment(
			spinePts[i], spinePts[i+1],
			widths[i]*beamScale, heights[i]*beamScale,
			widths[i+1]*beamScale, heights[i+1]*beamScale,
		)
	}

	// Articulation hinge joint & twin steering cylinders between front & rear frames.
	m.steel.addCylinder(mgrdrVec3{0, 0.90, -0.42}, mgrdrVec3{0, 1.64, -0.42}, 0.16, 0.16, 12, true, true)
	for _, side := range []float64{-1, 1} {
		mgrdrAddHydraulicCylinder(
			m,
			mgrdrVec3{side * 0.42, 1.24, -1.05},
			mgrdrVec3{side * 0.34, 1.44, 0.05},
			0.065, 0.038, 0.58,
		)
	}

	// Mining style side reinforcement plates along gooseneck.
	if style == "mining" {
		for _, side := range []float64{-1, 1} {
			m.steel.addBeam(
				mgrdrVec3{side * 0.27, 1.56, zFront - 0.68},
				mgrdrVec3{side * 0.29, 1.66, 0.55},
				0.06, 0.24,
			)
		}
	}

	// Rear main chassis frame rails & twin tandem drive bogie housings.
	m.steel.addBox(mgrdrVec3{0, 1.06, zTandem}, mgrdrVec3{1.10 * beamScale, 0.36, 2.75})
	for _, side := range []float64{-1, 1} {
		// Heavy tandem chain-drive bogie case connecting mid-rear and far-rear axles.
		tx := side * (rearTrack - 0.38)
		m.paint.addBox(mgrdrVec3{tx, tireR, zTandem}, mgrdrVec3{0.36 * beamScale, 0.46, 2.02})
		// Tandem axle hubs into bogie case.
		m.steel.addCylinder(
			mgrdrVec3{0, tireR, zTandem},
			mgrdrVec3{tx, tireR, zTandem},
			0.18, 0.16, 12, false, false,
		)
		// Rear mud flaps behind far-rear tires.
		m.rubber.addBox(mgrdrVec3{side * rearTrack, tireR * 0.72, zTandem - 1.54}, mgrdrVec3{0.46, 0.52, 0.04})
	}
}

func mgrdrBuildMoldboardAndCircle(m *mgrdrMats, style string, zFront, zCircle, bladeYawDeg float64) {
	bladeYaw := bladeYawDeg * math.Pi / 180.0
	circleCenter := mgrdrVec3{0, 0.90, zCircle}

	// Drawbar A-frame yoke from under gooseneck nose to circle turntable.
	noseHitch := mgrdrVec3{0, 0.92, zFront - 0.22}
	m.steel.addCylinder(
		mgrdrVec3{0, 0.80, zFront - 0.22},
		mgrdrVec3{0, 1.04, zFront - 0.22},
		0.11, 0.11, 10, true, true,
	)
	for _, side := range []float64{-1, 1} {
		armEnd := mgrdrVec3{side * 0.72, 0.96, zCircle - 0.18}
		m.paint.addBeam(noseHitch, armEnd, 0.16, 0.14)
	}
	// Cross-member of drawbar A-frame above circle.
	m.paint.addBox(mgrdrVec3{0, 0.98, zCircle}, mgrdrVec3{1.48, 0.14, 0.34})

	// Saddle / lift-arm bracket mounted onto the gooseneck arch.
	saddlePos := mgrdrVec3{0, 1.76, zCircle + 0.12}
	m.paint.addBox(saddlePos, mgrdrVec3{1.56, 0.24, 0.32})
	for _, side := range []float64{-1, 1} {
		// Twin vertical hydraulic blade-lift cylinders (signature motor grader silhouette).
		pTop := mgrdrVec3{side * 0.68, 1.80, zCircle + 0.12}
		pBot := mgrdrVec3{side * 0.64, 0.98, zCircle + 0.04}
		mgrdrAddHydraulicCylinder(m, pTop, pBot, 0.075, 0.042, 0.52)
		m.steel.addCylinder(
			mgrdrVec3{side*0.68 - 0.08, 1.80, zCircle + 0.12},
			mgrdrVec3{side*0.68 + 0.08, 1.80, zCircle + 0.12},
			0.09, 0.09, 10, true, true,
		)
	}
	// Diagonal center sideshift hydraulic cylinder.
	mgrdrAddHydraulicCylinder(
		m,
		mgrdrVec3{-0.52, 1.70, zCircle - 0.05},
		mgrdrVec3{0.58, 1.00, zCircle - 0.10},
		0.062, 0.036, 0.54,
	)

	// Rotating toothed circle-gear turntable ring.
	circleR := 0.72
	if style == "mining" {
		circleR = 0.84
	}
	m.steel.addHollowRing(circleCenter, circleR*0.72, circleR, 0.14, 24)
	// Circle gear teeth around the perimeter.
	numTeeth := 24
	for i := 0; i < numTeeth; i++ {
		ang := bladeYaw + float64(i)*2.0*math.Pi/float64(numTeeth)
		tx := circleCenter.x + (circleR+0.03)*math.Cos(ang)
		tz := circleCenter.z + (circleR+0.03)*math.Sin(ang)
		m.steel.addOrientedBox(mgrdrVec3{tx, circleCenter.y, tz}, mgrdrVec3{0.07, 0.11, 0.06}, -ang, 0, 0)
	}
	// Circle drive hydraulic motor housing on top of drawbar.
	m.steel.addCylinder(
		mgrdrVec3{0, 1.02, zCircle + 0.34},
		mgrdrVec3{0, 1.32, zCircle + 0.34},
		0.13, 0.12, 12, true, true,
	)

	// Curved C-section moldboard scraper blade suspended beneath the circle.
	bladeW := 3.55
	bladeH := 0.62
	if style == "mining" {
		bladeW = 4.18
		bladeH = 0.74
	} else if style == "snow" {
		bladeW = 3.35
		bladeH = 0.60
	}
	// Keep bottom edge at y = 0.09 so all 6 tires strictly ground at y = 0.
	bladeCenter := mgrdrVec3{0, 0.09 + bladeH*0.5, zCircle}
	m.paint.addCurvedBlade(bladeCenter, bladeW, bladeH, 0.18, 0.06, bladeYaw, 7)

	// Hardened dark-steel bottom cutting edge wear strip & side end-bits.
	edgeLocal := mgrdrVec3{0, -bladeH * 0.44, 0.16}
	m.steel.addOrientedBox(
		bladeCenter.add(mgrdrRotateY(edgeLocal, bladeYaw)),
		mgrdrVec3{bladeW + 0.04, 0.11, 0.075},
		bladeYaw, 0, 0,
	)
	for _, side := range []float64{-1, 1} {
		bitLocal := mgrdrVec3{side * (bladeW*0.5 + 0.02), -bladeH * 0.12, 0.08}
		m.steel.addOrientedBox(
			bladeCenter.add(mgrdrRotateY(bitLocal, bladeYaw)),
			mgrdrVec3{0.06, bladeH * 0.72, 0.24},
			bladeYaw, 0, 0,
		)
	}

	// Rear moldboard slide rails, brackets & side-shift hydraulic cylinder.
	for _, yOff := range []float64{-0.14, 0.16} {
		railLocal := mgrdrVec3{0, yOff, -0.07}
		m.steel.addOrientedBox(
			bladeCenter.add(mgrdrRotateY(railLocal, bladeYaw)),
			mgrdrVec3{bladeW * 0.88, 0.08, 0.08},
			bladeYaw, 0, 0,
		)
	}
	// Two heavy support hangers connecting rotating circle to moldboard back.
	for _, side := range []float64{-1, 1} {
		pCircle := circleCenter.add(mgrdrRotateY(mgrdrVec3{side * circleR * 0.68, -0.06, -0.05}, bladeYaw))
		pBlade := bladeCenter.add(mgrdrRotateY(mgrdrVec3{side * circleR * 0.68, 0.12, -0.10}, bladeYaw))
		m.steel.addBeam(pCircle, pBlade, 0.14, 0.14)
	}
	// Horizontal moldboard side-shift cylinder behind the blade.
	mgrdrAddHydraulicCylinder(
		m,
		bladeCenter.add(mgrdrRotateY(mgrdrVec3{-bladeW * 0.34, 0.02, -0.15}, bladeYaw)),
		bladeCenter.add(mgrdrRotateY(mgrdrVec3{bladeW * 0.34, 0.02, -0.15}, bladeYaw)),
		0.055, 0.032, 0.56,
	)
}

func mgrdrBuildCab(m *mgrdrMats, style string) {
	// Panoramic ROPS operator cab seated over the mid-rear platform.
	cabZ := -0.30
	floorY := 1.48
	roofY := 3.16
	cabW := 1.42
	cabD := 1.56
	if style == "mining" {
		cabW = 1.54
		roofY = 3.24
	}

	// Steel floor deck & lower painted console skirt.
	m.steel.addBox(mgrdrVec3{0, floorY, cabZ}, mgrdrVec3{cabW + 0.18, 0.12, cabD + 0.18})
	m.paint.addBox(mgrdrVec3{0, floorY + 0.24, cabZ - 0.06}, mgrdrVec3{cabW, 0.38, cabD * 0.90})

	// Left & right access ladders with steps and handrails.
	for _, side := range []float64{-1, 1} {
		lx := side * (cabW*0.5 + 0.18)
		for _, stepY := range []float64{0.68, 1.02, 1.34} {
			m.steel.addBox(mgrdrVec3{lx, stepY, cabZ - 0.18}, mgrdrVec3{0.22, 0.04, 0.44})
		}
		// Ladder side rails.
		m.steel.addBeam(mgrdrVec3{lx + side*0.09, 0.64, cabZ - 0.38}, mgrdrVec3{lx + side*0.09, floorY + 0.55, cabZ - 0.38}, 0.035, 0.035)
		m.steel.addBeam(mgrdrVec3{lx + side*0.09, 0.64, cabZ + 0.02}, mgrdrVec3{lx + side*0.09, floorY + 0.55, cabZ + 0.02}, 0.035, 0.035)
	}

	// Tall panoramic ROPS steel corner pillars (4 main + 2 front angled blade-view mullions).
	winBot := floorY + 0.42
	winTop := roofY - 0.14
	winH := winTop - winBot
	winMidY := 0.5 * (winBot + winTop)

	frontZ := cabZ + cabD*0.50
	rearZ := cabZ - cabD*0.48
	hw := cabW * 0.48

	pillars := [][2]mgrdrVec3{
		{{-hw, floorY + 0.06, rearZ}, {-hw * 0.94, roofY - 0.06, rearZ + 0.06}},
		{{hw, floorY + 0.06, rearZ}, {hw * 0.94, roofY - 0.06, rearZ + 0.06}},
		{{-hw, floorY + 0.06, frontZ - 0.18}, {-hw * 0.88, roofY - 0.06, frontZ - 0.06}},
		{{hw, floorY + 0.06, frontZ - 0.18}, {hw * 0.88, roofY - 0.06, frontZ - 0.06}},
		{{-hw * 0.52, floorY + 0.06, frontZ + 0.08}, {-hw * 0.48, roofY - 0.06, frontZ + 0.02}},
		{{hw * 0.52, floorY + 0.06, frontZ + 0.08}, {hw * 0.48, roofY - 0.06, frontZ + 0.02}},
	}
	for _, p := range pillars {
		m.steel.addBeam(p[0], p[1], 0.09, 0.09)
	}

	// Panoramic tinted glass panes (front, angled front-sides, main sides, rear).
	// Front windshield (tall full-height blade-view glass).
	m.glass.addOrientedBox(mgrdrVec3{0, winMidY - 0.08, frontZ + 0.03}, mgrdrVec3{cabW * 0.52, winH + 0.24, 0.04}, 0, -0.04, 0)
	// Angled front corner windows.
	for _, side := range []float64{-1, 1} {
		m.glass.addOrientedBox(
			mgrdrVec3{side * hw * 0.72, winMidY - 0.06, frontZ - 0.05},
			mgrdrVec3{0.34, winH + 0.18, 0.04},
			side*0.62, 0, 0,
		)
		// Main side door windows.
		m.glass.addBox(mgrdrVec3{side * hw * 0.96, winMidY, cabZ - 0.12}, mgrdrVec3{0.04, winH, cabD * 0.76})
	}
	// Rear window.
	m.glass.addBox(mgrdrVec3{0, winMidY, rearZ + 0.03}, mgrdrVec3{cabW * 0.86, winH * 0.92, 0.04})

	// Interior operator seat, steering console & dual joystick pedestals.
	m.steel.addBox(mgrdrVec3{0, floorY + 0.46, cabZ - 0.22}, mgrdrVec3{0.52, 0.14, 0.48})
	m.steel.addBox(mgrdrVec3{0, floorY + 0.82, cabZ - 0.42}, mgrdrVec3{0.48, 0.62, 0.12})
	m.steel.addBeam(mgrdrVec3{0, floorY + 0.12, cabZ + 0.32}, mgrdrVec3{0, floorY + 0.88, cabZ + 0.22}, 0.12, 0.12)
	m.steel.addCylinder(mgrdrVec3{0, floorY + 0.88, cabZ + 0.22}, mgrdrVec3{0, floorY + 0.92, cabZ + 0.18}, 0.20, 0.20, 12, true, true)

	// ROPS roof cap with overhanging sun visor brow.
	m.paint.addBox(mgrdrVec3{0, roofY, cabZ + 0.02}, mgrdrVec3{cabW * 0.98, 0.16, cabD * 1.04})
	m.steel.addBox(mgrdrVec3{0, roofY + 0.10, cabZ - 0.04}, mgrdrVec3{cabW * 0.86, 0.06, cabD * 0.84})

	// Mining FOPS protective overhead guard bars.
	if style == "mining" {
		for _, gx := range []float64{-0.52, -0.26, 0, 0.26, 0.52} {
			m.steel.addBeam(
				mgrdrVec3{gx, roofY + 0.18, rearZ},
				mgrdrVec3{gx, roofY + 0.18, frontZ + 0.14},
				0.045, 0.045,
			)
		}
		m.steel.addBox(mgrdrVec3{0, roofY + 0.18, frontZ + 0.14}, mgrdrVec3{cabW * 0.96, 0.06, 0.06})
		m.steel.addBox(mgrdrVec3{0, roofY + 0.18, rearZ}, mgrdrVec3{cabW * 0.96, 0.06, 0.06})
	}

	// Side rear-view mirrors on chrome arms.
	for _, side := range []float64{-1, 1} {
		m.chrome.addBeam(
			mgrdrVec3{side * hw, roofY - 0.22, frontZ - 0.10},
			mgrdrVec3{side * (hw + 0.34), roofY - 0.26, frontZ + 0.02},
			0.028, 0.028,
		)
		m.steel.addBox(mgrdrVec3{side * (hw + 0.36), roofY - 0.40, frontZ + 0.02}, mgrdrVec3{0.07, 0.30, 0.14})
	}

	// Roof amber warning beacon(s) & brow work floodlights.
	beaconY := roofY + 0.14
	if style == "mining" {
		beaconY = roofY + 0.22
	}
	if style == "snow" {
		// Twin amber strobes on a cab-top warning lightbar.
		m.steel.addBox(mgrdrVec3{0, beaconY + 0.04, cabZ + 0.10}, mgrdrVec3{1.16, 0.07, 0.18})
		for _, side := range []float64{-1, 1} {
			m.steel.addCylinder(
				mgrdrVec3{side * 0.46, beaconY + 0.07, cabZ + 0.10},
				mgrdrVec3{side * 0.46, beaconY + 0.13, cabZ + 0.10},
				0.09, 0.085, 12, true, true,
			)
			m.beacon.addCylinder(
				mgrdrVec3{side * 0.46, beaconY + 0.13, cabZ + 0.10},
				mgrdrVec3{side * 0.46, beaconY + 0.30, cabZ + 0.10},
				0.08, 0.065, 12, false, true,
			)
		}
	} else {
		// Single centered rotating amber beacon.
		m.steel.addCylinder(
			mgrdrVec3{0, beaconY, cabZ + 0.10},
			mgrdrVec3{0, beaconY + 0.08, cabZ + 0.10},
			0.095, 0.09, 12, true, true,
		)
		m.beacon.addCylinder(
			mgrdrVec3{0, beaconY + 0.08, cabZ + 0.10},
			mgrdrVec3{0, beaconY + 0.26, cabZ + 0.10},
			0.085, 0.068, 12, false, true,
		)
	}

	// Forward cab brow work floodlights (4 lamps) + rear cab work floodlights (2 lamps).
	for _, lx := range []float64{-0.50, -0.22, 0.22, 0.50} {
		m.steel.addBox(mgrdrVec3{lx, roofY + 0.02, frontZ + 0.12}, mgrdrVec3{0.15, 0.10, 0.10})
		m.light.addBox(mgrdrVec3{lx, roofY + 0.02, frontZ + 0.18}, mgrdrVec3{0.12, 0.07, 0.03})
	}
	for _, lx := range []float64{-0.44, 0.44} {
		m.steel.addBox(mgrdrVec3{lx, roofY + 0.02, rearZ - 0.04}, mgrdrVec3{0.15, 0.10, 0.10})
		m.light.addBox(mgrdrVec3{lx, roofY + 0.02, rearZ - 0.10}, mgrdrVec3{0.12, 0.07, 0.03})
	}
}

func mgrdrBuildEngineHood(m *mgrdrMats, style string, zTandem float64) {
	hoodW := 1.46
	hoodH := 1.24
	if style == "mining" {
		hoodW = 1.66
		hoodH = 1.38
	}
	hoodZ0 := -1.10
	hoodZ1 := zTandem - 1.42
	hoodMidZ := 0.5 * (hoodZ0 + hoodZ1)
	hoodLen := hoodZ0 - hoodZ1
	hoodMidY := 1.22 + hoodH*0.5

	// Main painted engine compartment hood.
	m.paint.addBox(mgrdrVec3{0, hoodMidY, hoodMidZ}, mgrdrVec3{hoodW, hoodH, hoodLen})
	// Tapered upper engine bonnet & sloped radiator shroud.
	m.paint.addBox(mgrdrVec3{0, hoodMidY + hoodH*0.52, hoodMidZ + 0.08}, mgrdrVec3{hoodW * 0.84, 0.18, hoodLen * 0.88})

	// Dark steel rear radiator grille & horizontal louver slats.
	m.steel.addBox(mgrdrVec3{0, hoodMidY, hoodZ1 - 0.03}, mgrdrVec3{hoodW * 0.84, hoodH * 0.82, 0.08})
	for i := 0; i < 6; i++ {
		ly := (hoodMidY - hoodH*0.32) + float64(i)*(hoodH*0.64/5.0)
		m.steel.addBox(mgrdrVec3{0, ly, hoodZ1 - 0.07}, mgrdrVec3{hoodW * 0.78, 0.035, 0.04})
	}

	// Side engine ventilation louvers.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			lz := hoodZ0 - 0.35 - float64(i)*0.48
			m.steel.addBox(mgrdrVec3{side * (hoodW*0.5 + 0.02), hoodMidY + 0.10, lz}, mgrdrVec3{0.04, 0.56, 0.32})
		}
	}

	// Air-intake pre-cleaner canister & exhaust stack(s).
	topY := hoodMidY + hoodH*0.60
	m.steel.addCylinder(
		mgrdrVec3{0.34, topY, hoodMidZ + 0.35},
		mgrdrVec3{0.34, topY + 0.42, hoodMidZ + 0.35},
		0.14, 0.14, 12, true, true,
	)
	m.steel.addCylinder(
		mgrdrVec3{0.34, topY + 0.42, hoodMidZ + 0.35},
		mgrdrVec3{0.34, topY + 0.52, hoodMidZ + 0.35},
		0.19, 0.17, 12, true, true,
	)

	stackOffsets := []float64{-0.36}
	if style == "mining" {
		stackOffsets = []float64{-0.46, 0.46}
	}
	for _, sx := range stackOffsets {
		sz := hoodMidZ - 0.25
		// Muffler barrel.
		m.steel.addCylinder(mgrdrVec3{sx, topY, sz}, mgrdrVec3{sx, topY + 0.48, sz}, 0.11, 0.11, 12, true, true)
		// Chrome exhaust stack pipe with angled top tip.
		m.chrome.addCylinder(mgrdrVec3{sx, topY + 0.48, sz}, mgrdrVec3{sx, topY + 1.04, sz}, 0.068, 0.068, 12, false, true)
		m.chrome.addCylinder(
			mgrdrVec3{sx, topY + 1.02, sz},
			mgrdrVec3{sx, topY + 1.16, sz - 0.10},
			0.068, 0.065, 10, false, true,
		)
	}

	// Rear brake & marker lamps on engine shroud corners.
	for _, side := range []float64{-1, 1} {
		m.steel.addBox(mgrdrVec3{side * (hoodW * 0.38), hoodMidY - 0.28, hoodZ1 - 0.06}, mgrdrVec3{0.18, 0.12, 0.08})
		m.beacon.addBox(mgrdrVec3{side * (hoodW * 0.38), hoodMidY - 0.28, hoodZ1 - 0.11}, mgrdrVec3{0.14, 0.08, 0.03})
	}
}

func mgrdrBuildHeadlights(m *mgrdrMats, style string, zFront float64) {
	// Front headlight stanchions mounted on gooseneck bolster sides.
	stanchionZ := zFront - 0.16
	stanchionY := 1.48
	if style == "snow" {
		// Elevated headlights clear the front V-plow.
		stanchionY = 1.92
	}
	for _, side := range []float64{-1, 1} {
		m.steel.addBeam(
			mgrdrVec3{side * 0.26, 1.24, stanchionZ},
			mgrdrVec3{side * 0.78, stanchionY, stanchionZ},
			0.06, 0.06,
		)
		m.steel.addBox(mgrdrVec3{side * 0.80, stanchionY + 0.06, stanchionZ}, mgrdrVec3{0.20, 0.14, 0.16})
		m.light.addBox(mgrdrVec3{side * 0.80, stanchionY + 0.06, stanchionZ + 0.09}, mgrdrVec3{0.16, 0.10, 0.03})
	}
	// Mid-frame blade work floodlights aimed down at the moldboard.
	for _, side := range []float64{-1, 1} {
		m.steel.addBox(mgrdrVec3{side * 0.42, 1.56, 1.45}, mgrdrVec3{0.14, 0.10, 0.12})
		m.light.addBox(mgrdrVec3{side * 0.42, 1.50, 1.45}, mgrdrVec3{0.11, 0.03, 0.09})
	}
}

func mgrdrBuildRearRipper(m *mgrdrMats, style string, zTandem float64) {
	rearFrameZ := zTandem - 1.44
	if style == "snow" {
		// Compact rear counterweight bumper + 3 light ice-scarifier shanks.
		m.paint.addBox(mgrdrVec3{0, 0.94, rearFrameZ - 0.24}, mgrdrVec3{1.92, 0.42, 0.36})
		m.steel.addBox(mgrdrVec3{0, 0.64, rearFrameZ - 0.34}, mgrdrVec3{1.68, 0.14, 0.18})
		for _, sx := range []float64{-0.62, 0.0, 0.62} {
			m.steel.addBeam(mgrdrVec3{sx, 0.64, rearFrameZ - 0.34}, mgrdrVec3{sx, 0.22, rearFrameZ - 0.20}, 0.07, 0.11)
		}
		return
	}

	barZ := rearFrameZ - 0.62
	barW := 2.08
	numShanks := 5
	if style == "mining" {
		barZ = rearFrameZ - 0.78
		barW = 2.48
		numShanks = 7
	}

	// Parallel-linkage upper and lower arms from rear frame to ripper toolbar.
	for _, side := range []float64{-1, 1} {
		ax := side * 0.54
		m.paint.addBeam(mgrdrVec3{ax, 0.78, rearFrameZ}, mgrdrVec3{ax, 0.70, barZ}, 0.12, 0.14)
		m.paint.addBeam(mgrdrVec3{ax, 1.18, rearFrameZ}, mgrdrVec3{ax, 1.02, barZ}, 0.10, 0.12)
		// Hydraulic ripper lift cylinders.
		mgrdrAddHydraulicCylinder(
			m,
			mgrdrVec3{ax, 1.38, rearFrameZ - 0.04},
			mgrdrVec3{ax, 0.88, barZ + 0.08},
			0.072, 0.040, 0.56,
		)
	}

	// Heavy steel ripper toolbar beam.
	m.paint.addBox(mgrdrVec3{0, 0.82, barZ}, mgrdrVec3{barW, 0.26, 0.26})

	// Curved scarifier/ripper shanks & replaceable ripper teeth (keep lowest tip >= 0.14).
	for i := 0; i < numShanks; i++ {
		t := float64(i) / float64(numShanks-1)
		sx := -barW*0.44 + t*(barW*0.88)
		// Shank pocket collar.
		m.steel.addBox(mgrdrVec3{sx, 0.84, barZ}, mgrdrVec3{0.13, 0.34, 0.32})
		// Upper curved shank leg.
		p0 := mgrdrVec3{sx, 0.76, barZ}
		p1 := mgrdrVec3{sx, 0.36, barZ - 0.14}
		p2 := mgrdrVec3{sx, 0.16, barZ + 0.04}
		m.steel.addBeam(p0, p1, 0.075, 0.14)
		m.steel.addBeam(p1, p2, 0.075, 0.12)
		// Hardened tooth tip.
		m.chrome.addOrientedBox(mgrdrVec3{sx, 0.15, barZ + 0.09}, mgrdrVec3{0.07, 0.08, 0.14}, 0, -0.35, 0)
	}
}

func mgrdrBuildMiningExtras(m *mgrdrMats, zFront, tireR float64) {
	// Massive front cast-steel push-block counterweight ahead of front axle.
	pbZ := zFront + 0.64
	m.paint.addBox(mgrdrVec3{0, tireR + 0.30, pbZ}, mgrdrVec3{1.58, 0.86, 0.62})
	// Heavy push-plate face & vertical wear ribs.
	m.steel.addBox(mgrdrVec3{0, tireR + 0.30, pbZ + 0.33}, mgrdrVec3{1.46, 0.76, 0.08})
	for _, rx := range []float64{-0.54, -0.18, 0.18, 0.54} {
		m.steel.addBox(mgrdrVec3{rx, tireR + 0.30, pbZ + 0.39}, mgrdrVec3{0.08, 0.68, 0.06})
	}
	// Structural side arms tying push-block back to front bolster.
	for _, side := range []float64{-1, 1} {
		m.steel.addBeam(
			mgrdrVec3{side * 0.44, tireR + 0.26, zFront},
			mgrdrVec3{side * 0.52, tireR + 0.26, pbZ - 0.24},
			0.18, 0.28,
		)
	}
}

func mgrdrBuildSnowExtras(m *mgrdrMats, zFront, tireR float64) {
	// 1. Front heavy-duty V-plow nose blade mounted ahead of front axle.
	prowZ := zFront + 1.55
	wingW := 1.48
	wingH := 1.04
	wingY := 0.12 + wingH*0.5

	// A-frame push hitch & lift mast from front bolster to V-plow.
	m.steel.addBox(mgrdrVec3{0, tireR + 0.42, zFront + 0.34}, mgrdrVec3{0.76, 0.82, 0.28})
	for _, side := range []float64{-1, 1} {
		m.steel.addBeam(
			mgrdrVec3{side * 0.32, tireR + 0.06, zFront + 0.32},
			mgrdrVec3{side * 0.54, 0.46, zFront + 1.02},
			0.14, 0.14,
		)
	}
	// Vertical V-plow lift cylinder.
	mgrdrAddHydraulicCylinder(
		m,
		mgrdrVec3{0, tireR + 0.96, zFront + 0.48},
		mgrdrVec3{0, 0.54, zFront + 0.96},
		0.072, 0.042, 0.54,
	)

	// Left and right swept concave V-plow wings meeting at the central prow.
	vAngle := 0.56 // ~32 degrees sweep back on each side
	for _, side := range []float64{-1, 1} {
		cx := side * (wingW * 0.48 * math.Cos(vAngle))
		cz := prowZ - (wingW * 0.48 * math.Sin(vAngle))
		yaw := -side * vAngle
		m.paint.addCurvedBlade(mgrdrVec3{cx, wingY, cz}, wingW, wingH, 0.22, 0.06, yaw, 7)
		// Bottom cutting edge strip on V-plow wing.
		edgeOff := mgrdrRotateY(mgrdrVec3{0, -wingH * 0.44, 0.19}, yaw)
		m.steel.addOrientedBox(
			mgrdrVec3{cx, wingY, cz}.add(edgeOff),
			mgrdrVec3{wingW + 0.02, 0.12, 0.08},
			yaw, 0, 0,
		)
	}
	// Central steel prow nose-spine sealing the V-plow apex.
	m.steel.addOrientedBox(mgrdrVec3{0, wingY, prowZ + 0.06}, mgrdrVec3{0.14, wingH * 1.02, 0.26}, 0, 0, 0)

	// 2. Right-side extendable snow-wing blade arm (+X side).
	mastX := 0.96
	mastZ := 1.92
	// Vertical side mast tower & mount bracket to gooseneck.
	m.steel.addBeam(mgrdrVec3{0.24, 1.62, mastZ}, mgrdrVec3{mastX, 1.62, mastZ}, 0.16, 0.18)
	m.steel.addBox(mgrdrVec3{mastX, 1.32, mastZ}, mgrdrVec3{0.20, 1.56, 0.22})
	// Hydraulic wing-lift cylinder inside/beside mast.
	mgrdrAddHydraulicCylinder(
		m,
		mgrdrVec3{mastX + 0.14, 2.02, mastZ},
		mgrdrVec3{mastX + 0.14, 0.72, mastZ},
		0.065, 0.038, 0.56,
	)

	// Angled side snow-wing blade sweeping out on +X side.
	wingCenter := mgrdrVec3{1.78, 0.62, 0.96}
	wingYaw := -0.74 // angled outward & backward to throw snow off shoulder
	m.paint.addCurvedBlade(wingCenter, 2.18, 0.78, 0.18, 0.055, wingYaw, 6)
	m.steel.addOrientedBox(
		wingCenter.add(mgrdrRotateY(mgrdrVec3{0, -0.34, 0.15}, wingYaw)),
		mgrdrVec3{2.20, 0.10, 0.07},
		wingYaw, 0, 0,
	)
	// Rear diagonal push-arm strut bracing outer snow-wing back to rear chassis.
	m.steel.addBeam(
		mgrdrVec3{0.82, 1.02, -0.58},
		mgrdrVec3{2.32, 0.68, 0.28},
		0.11, 0.11,
	)
	mgrdrAddHydraulicCylinder(
		m,
		mgrdrVec3{0.82, 1.36, -0.42},
		mgrdrVec3{2.18, 0.84, 0.44},
		0.055, 0.032, 0.56,
	)
}

// ---------------------------------------------------------------------------
// Normalization, Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mgrdrNormalizeAndScale(m *mgrdrMats, targetW, targetD, targetH float64) {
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
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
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
			nx := float64(n.X) * invX
			ny := float64(n.Y) * invY
			nz := float64(n.Z) * invZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l < 1e-12 {
				nx, ny, nz = 0, 1, 0
			} else {
				nx /= l
				ny /= l
				nz /= l
			}
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mgrdrBuildScene(opts mgrdrOptions) (*scenemodel.Built, mgrdrReport, error) {
	switch opts.Style {
	case "road", "mining", "snow":
	default:
		return nil, mgrdrReport{}, fmt.Errorf("gen mesh grader: unsupported style %q", opts.Style)
	}

	mats := mgrdrNewMats()
	rng := mgrdrNewRNG(opts.Seed)

	// Base canonical layout parameters per style.
	tireR := 0.68
	tireW := 0.44
	frontTrack := 1.12
	rearTrack := 1.14
	zFront := 3.35
	zTandem := -2.25
	zCircle := 0.85
	tandemHalf := 0.78

	if opts.Style == "mining" {
		tireR = 0.76
		tireW = 0.56
		frontTrack = 1.26
		rearTrack = 1.30
		tandemHalf = 0.86
	}

	// 6 heavy deep-tread grader tires (all resting on y = 0).
	mgrdrAddWheel(mats, mgrdrVec3{-frontTrack, tireR, zFront}, tireR, tireW, false, rng)
	mgrdrAddWheel(mats, mgrdrVec3{frontTrack, tireR, zFront}, tireR, tireW, true, rng)
	for _, zAxle := range []float64{zTandem + tandemHalf, zTandem - tandemHalf} {
		mgrdrAddWheel(mats, mgrdrVec3{-rearTrack, tireR, zAxle}, tireR, tireW, false, rng)
		mgrdrAddWheel(mats, mgrdrVec3{rearTrack, tireR, zAxle}, tireR, tireW, true, rng)
	}

	// Core motor grader chassis, gooseneck arch, rotating moldboard circle, cab, hood, lights & ripper.
	mgrdrBuildGooseneckAndFrame(mats, opts.Style, zFront, zTandem, frontTrack, rearTrack, tireR)
	mgrdrBuildMoldboardAndCircle(mats, opts.Style, zFront, zCircle, opts.Blade)
	mgrdrBuildCab(mats, opts.Style)
	mgrdrBuildEngineHood(mats, opts.Style, zTandem)
	mgrdrBuildHeadlights(mats, opts.Style, zFront)
	mgrdrBuildRearRipper(mats, opts.Style, zTandem)

	// Style-specific attachments.
	switch opts.Style {
	case "mining":
		mgrdrBuildMiningExtras(mats, zFront, tireR)
	case "snow":
		mgrdrBuildSnowExtras(mats, zFront, tireR)
	}

	mgrdrNormalizeAndScale(mats, opts.Width, opts.Depth, opts.Height)

	// Style-specific PBR material palettes.
	paintColor := math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.06, W: 1.0} // Caterpillar yellow-amber
	rimColor := math3d.Vec4{X: 0.82, Y: 0.60, Z: 0.08, W: 1.0}
	switch opts.Style {
	case "mining":
		paintColor = math3d.Vec4{X: 0.86, Y: 0.56, Z: 0.05, W: 1.0} // Quarry gold-ochre
		rimColor = math3d.Vec4{X: 0.72, Y: 0.48, Z: 0.06, W: 1.0}
	case "snow":
		paintColor = math3d.Vec4{X: 0.92, Y: 0.36, Z: 0.05, W: 1.0} // Municipal highway orange
		rimColor = math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1.0}
	}

	lightColor := math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.70, W: 1.0}
	lightEmissive := math3d.Vec3{}
	beaconColor := math3d.Vec4{X: 0.60, Y: 0.32, Z: 0.06, W: 1.0}
	beaconEmissive := math3d.Vec3{}
	if opts.Lit {
		lightColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.86, W: 1.0}
		lightEmissive = math3d.Vec3{X: 1.0, Y: 0.94, Z: 0.78}
		beaconColor = math3d.Vec4{X: 1.0, Y: 0.58, Z: 0.06, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 1.0, Y: 0.52, Z: 0.04}
	}

	type matDef struct {
		sub *mgrdrSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.paint,
			mat: scenemodel.Material{
				Name:      "grader_paint",
				BaseColor: paintColor,
				Metallic:  0.24,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "grader_steel",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Metallic:  0.80,
				Roughness: 0.44,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "grader_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1.0},
				Metallic:  0.96,
				Roughness: 0.14,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "grader_rubber",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.075, Z: 0.08, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.rim,
			mat: scenemodel.Material{
				Name:      "grader_rim",
				BaseColor: rimColor,
				Metallic:  0.46,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "grader_glass",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.30, W: 0.82},
				Metallic:  0.12,
				Roughness: 0.08,
			},
		},
		{
			sub: mats.light,
			mat: scenemodel.Material{
				Name:      "grader_light",
				BaseColor: lightColor,
				Metallic:  0.08,
				Roughness: 0.16,
				Emissive:  lightEmissive,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "grader_beacon",
				BaseColor: beaconColor,
				Metallic:  0.10,
				Roughness: 0.18,
				Emissive:  beaconEmissive,
			},
		},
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
	nodeName := "grader_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgrdrReport{}, fmt.Errorf("gen mesh grader: build scene graph: %w", err)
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

	rep := mgrdrReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Blade:     opts.Blade,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgrdrCleanVec3(bMin),
		BoundsMax: mgrdrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrdrWriteGLB(outPath string, opts mgrdrOptions) (mgrdrReport, error) {
	built, rep, err := mgrdrBuildScene(opts)
	if err != nil {
		return mgrdrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrdrReport{}, fmt.Errorf("gen mesh grader: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrdrReport{}, fmt.Errorf("gen mesh grader: mkdir: %w", err)
	}
	if err := mgrdrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrdrReport{}, fmt.Errorf("gen mesh grader: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgrdrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgrader-*.tmp")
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
