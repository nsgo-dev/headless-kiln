package meshst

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
	mstswDefaultStyle   = "municipal"
	mstswDefaultWidth   = 2.5
	mstswDefaultDepth   = 6.4
	mstswDefaultHeight  = 2.9
	mstswDefaultBrushes = true
	mstswDefaultLit     = true
	mstswDefaultSeed    = int64(1)
)

var MeshstreetsweeperCommand = &clikit.Command{
	Name:    "meshstreetsweeper",
	Summary: "Generate procedural municipal street sweeper truck, compact sidewalk vacuum sweeper, and airport runway jet-blower sweeper GLBs",
	Define:  mstswDefine,
}

type mstswOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Brushes bool
	Lit     bool
	Seed    int64
}

type mstswReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Brushes   bool       `json:"brushes"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mstswResult struct {
	clikit.Result
	mstswReport
}

func mstswDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		brushes bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstswDefaultStyle, "sweeper `style`: municipal, compact, or runway")
	fs.Float64Var(&width, "width", mstswDefaultWidth, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mstswDefaultDepth, "overall vehicle `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mstswDefaultHeight, "overall vehicle `height` in meters (> 0)")
	fs.BoolVar(&brushes, "brushes", mstswDefaultBrushes, "deploy rotary gutter brushes outward in sweeping position")
	fs.BoolVar(&lit, "lit", mstswDefaultLit, "enable glowing headlights, taillights, and amber roof strobe")
	fs.Int64Var(&seed, "seed", mstswDefaultSeed, "deterministic PRNG `seed` for brush bristle and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh streetsweeper takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh streetsweeper needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "municipal", "compact", "runway":
		default:
			return clikit.Usagef("-style must be municipal, compact, or runway, got %q", style)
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

		opts := mstswOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Brushes: brushes,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mstswWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstswResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstreetsweeper"},
			mstswReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, brushes=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Brushes, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mstswRNG struct {
	state uint64
}

func mstswNewRNG(seed int64) *mstswRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mstswRNG{state: s}
}

func (r *mstswRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mstswRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mstswRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mstswVec3 struct {
	x, y, z float64
}

func (v mstswVec3) add(o mstswVec3) mstswVec3 { return mstswVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mstswVec3) sub(o mstswVec3) mstswVec3 { return mstswVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mstswVec3) scale(s float64) mstswVec3 {
	return mstswVec3{v.x * s, v.y * s, v.z * s}
}
func (v mstswVec3) cross(o mstswVec3) mstswVec3 {
	return mstswVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mstswVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mstswVec3) norm() mstswVec3 {
	l := v.len()
	if l < 1e-12 {
		return mstswVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mstswOrthoBasis(dir mstswVec3) (mstswVec3, mstswVec3) {
	d := dir.norm()
	ref := mstswVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mstswVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mstswRotateEuler(p mstswVec3, yaw, pitch, roll float64) mstswVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mstswVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mstswCleanVec3(v [3]float64) [3]float64 {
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

type mstswSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mstswSubmesh) addVert(p, n mstswVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mstswSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mstswSubmesh) addQuad(p0, p1, p2, p3, n mstswVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mstswSubmesh) addBox(center, size mstswVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mstswSubmesh) addOrientedBox(center, size mstswVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mstswVec3
		n   mstswVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{
			pts: [4]mstswVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mstswVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		// -Z back
		{
			pts: [4]mstswVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mstswVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		// +X right
		{
			pts: [4]mstswVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mstswVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		// -X left
		{
			pts: [4]mstswVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mstswVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		// +Y top
		{
			pts: [4]mstswVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mstswVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		// -Y bottom
		{
			pts: [4]mstswVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mstswVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mstswRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mstswVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mstswRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mstswSubmesh) addBeam(p0, p1 mstswVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mstswOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mstswVec3) [4]mstswVec3 {
		return [4]mstswVec3{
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

func (s *mstswSubmesh) addCylinder(p0, p1 mstswVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mstswOrthoBasis(d)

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

func (s *mstswSubmesh) addTorus(center, axis mstswVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := axis.norm()
	u, v := mstswOrthoBasis(ax)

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

func (s *mstswSubmesh) addSphere(center mstswVec3, radius float64, latSegs, lonSegs int) {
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
			n := mstswVec3{sp * ct, cp, sp * st}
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
				s.addTri(a, d, b)
			}
			if i < latSegs-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mstswMats struct {
	body      *mstswSubmesh
	trim      *mstswSubmesh
	chassis   *mstswSubmesh
	stainless *mstswSubmesh
	bristle   *mstswSubmesh
	rubber    *mstswSubmesh
	glass     *mstswSubmesh
	headlight *mstswSubmesh
	taillight *mstswSubmesh
	beacon    *mstswSubmesh
}

func mstswNewMats() *mstswMats {
	return &mstswMats{
		body:      &mstswSubmesh{},
		trim:      &mstswSubmesh{},
		chassis:   &mstswSubmesh{},
		stainless: &mstswSubmesh{},
		bristle:   &mstswSubmesh{},
		rubber:    &mstswSubmesh{},
		glass:     &mstswSubmesh{},
		headlight: &mstswSubmesh{},
		taillight: &mstswSubmesh{},
		beacon:    &mstswSubmesh{},
	}
}

func (m *mstswMats) all() []*mstswSubmesh {
	return []*mstswSubmesh{
		m.body, m.trim, m.chassis, m.stainless, m.bristle,
		m.rubber, m.glass, m.headlight, m.taillight, m.beacon,
	}
}

// ---------------------------------------------------------------------------
// Shared Sweeper Sub-Assemblies
// ---------------------------------------------------------------------------

// mstswAddWheel builds a grounded tire-and-rim assembly whose lowest tread point
// rests at y = 0 when center.y == outerR.
func mstswAddWheel(m *mstswMats, center mstswVec3, outerR, width float64, dual bool) {
	addSingle := func(cx float64) {
		c := mstswVec3{cx, center.y, center.z}
		pL := mstswVec3{cx - width*0.5, center.y, center.z}
		pR := mstswVec3{cx + width*0.5, center.y, center.z}
		// Tire tread cylinder + shoulder bevels
		m.rubber.addCylinder(pL, pR, outerR, outerR, 20, true, true)
		sideW := width * 0.44
		m.rubber.addTorus(mstswVec3{cx - sideW, center.y, center.z}, mstswVec3{1, 0, 0}, outerR*0.78, outerR*0.20, 18, 8)
		m.rubber.addTorus(mstswVec3{cx + sideW, center.y, center.z}, mstswVec3{1, 0, 0}, outerR*0.78, outerR*0.20, 18, 8)

		// Steel wheel rim & hub
		rimR := outerR * 0.56
		m.stainless.addCylinder(
			mstswVec3{cx - width*0.52, center.y, center.z},
			mstswVec3{cx + width*0.52, center.y, center.z},
			rimR, rimR, 16, true, true,
		)
		// Hub cap & lug ring
		hubR := outerR * 0.24
		outDir := 1.0
		if cx < 0 {
			outDir = -1.0
		}
		m.chassis.addCylinder(
			mstswVec3{cx + outDir*width*0.48, center.y, center.z},
			mstswVec3{cx + outDir*width*0.58, center.y, center.z},
			hubR, hubR*0.85, 12, true, true,
		)
		lugOrbit := outerR * 0.38
		for i := 0; i < 6; i++ {
			ang := float64(i) * (2.0 * math.Pi / 6.0)
			ly := center.y + math.Sin(ang)*lugOrbit
			lz := center.z + math.Cos(ang)*lugOrbit
			m.chassis.addCylinder(
				mstswVec3{cx + outDir*width*0.50, ly, lz},
				mstswVec3{cx + outDir*width*0.56, ly, lz},
				outerR*0.045, outerR*0.045, 6, true, true,
			)
		}
		_ = c
	}

	if !dual {
		addSingle(center.x)
		return
	}
	gap := width * 0.56
	addSingle(center.x - gap)
	addSingle(center.x + gap)
}

// mstswAddRotaryGutterBrush builds a circular steel spinner disc, hydraulic motor hub,
// articulated swing arm, and stiff angled bristle skirt. When grounded is true, the
// bottom bristle tips rest cleanly at y = 0.
func mstswAddRotaryGutterBrush(m *mstswMats, anchor, discCenter mstswVec3, discR, bristleH float64, sideSign float64, deployed bool, rng *mstswRNG) {
	bottomY := 0.0
	if !deployed {
		bottomY = 0.14
	}
	discY := bottomY + bristleH

	// Outer bristle skirt (flared cone of stiff bristles)
	m.bristle.addCylinder(
		mstswVec3{discCenter.x, bottomY, discCenter.z},
		mstswVec3{discCenter.x, discY, discCenter.z},
		discR*1.08, discR*0.92, 20, true, true,
	)

	// Radial bristle tufts around the perimeter for crisp silhouette
	tuftCount := 14
	for i := 0; i < tuftCount; i++ {
		ang := float64(i)*2.0*math.Pi/float64(tuftCount) + rng.rangeF(-0.04, 0.04)
		ca, sa := math.Cos(ang), math.Sin(ang)
		topP := mstswVec3{discCenter.x + ca*discR*0.88, discY, discCenter.z + sa*discR*0.88}
		botP := mstswVec3{discCenter.x + ca*discR*1.12, bottomY, discCenter.z + sa*discR*1.12}
		m.bristle.addCylinder(botP, topP, 0.032, 0.026, 5, true, true)
	}

	// Steel backing plate & protective top shroud
	m.chassis.addCylinder(
		mstswVec3{discCenter.x, discY, discCenter.z},
		mstswVec3{discCenter.x, discY + 0.05, discCenter.z},
		discR*0.95, discR*0.92, 18, true, true,
	)
	// Hydraulic spin motor on top of disc
	m.chassis.addCylinder(
		mstswVec3{discCenter.x, discY + 0.05, discCenter.z},
		mstswVec3{discCenter.x, discY + 0.22, discCenter.z},
		discR*0.28, discR*0.24, 12, true, true,
	)
	// Splash guard arc on outer edge
	guardX := discCenter.x + sideSign*discR*0.92
	m.rubber.addBox(mstswVec3{guardX, discY - bristleH*0.25, discCenter.z}, mstswVec3{0.03, bristleH * 0.65, discR * 1.1})

	// Articulated swing arm + hydraulic actuator ram from chassis anchor to motor hub
	hubTop := mstswVec3{discCenter.x, discY + 0.16, discCenter.z}
	midJoint := mstswVec3{
		(anchor.x + hubTop.x) * 0.5,
		anchor.y - 0.08,
		(anchor.z+hubTop.z)*0.5 + 0.08,
	}
	m.chassis.addBeam(anchor, midJoint, 0.075, 0.075)
	m.chassis.addBeam(midJoint, hubTop, 0.065, 0.065)
	// Hydraulic piston cylinder + chrome rod
	pistonBase := mstswVec3{anchor.x, anchor.y + 0.14, anchor.z - 0.12}
	pistonMid := pistonBase.add(hubTop.sub(pistonBase).scale(0.55))
	m.chassis.addCylinder(pistonBase, pistonMid, 0.036, 0.036, 8, true, true)
	m.stainless.addCylinder(pistonMid, hubTop, 0.020, 0.020, 8, true, true)

	// Water mist spray nozzle bar ahead of brush
	if deployed {
		nozzlePos := mstswVec3{discCenter.x + sideSign*discR*0.3, discY + 0.08, discCenter.z + discR*0.82}
		m.stainless.addCylinder(
			mstswVec3{discCenter.x - sideSign*discR*0.15, discY + 0.08, discCenter.z + discR*0.82},
			nozzlePos,
			0.016, 0.016, 8, true, true,
		)
		m.stainless.addCylinder(
			nozzlePos,
			mstswVec3{nozzlePos.x, nozzlePos.y - 0.07, nozzlePos.z + 0.03},
			0.014, 0.024, 8, true, true,
		)
	}
}

// mstswAddRollerBroom builds an under-chassis horizontal cylindrical main broom with
// bristle drum, steel shroud, and rubber dust skirt.
func mstswAddRollerBroom(m *mstswMats, center mstswVec3, length, radius float64, deployed bool) {
	yCenter := radius
	if !deployed {
		yCenter = radius + 0.12
	}
	pL := mstswVec3{center.x - length*0.5, yCenter, center.z}
	pR := mstswVec3{center.x + length*0.5, yCenter, center.z}

	// Main bristle cylinder
	m.bristle.addCylinder(pL, pR, radius, radius, 24, true, true)
	// Core steel shaft protruding slightly into end bearings
	m.chassis.addCylinder(
		mstswVec3{center.x - length*0.56, yCenter, center.z},
		mstswVec3{center.x + length*0.56, yCenter, center.z},
		radius*0.32, radius*0.32, 10, true, true,
	)
	// Upper protective hood & side plates
	m.chassis.addBox(mstswVec3{center.x, yCenter + radius + 0.05, center.z}, mstswVec3{length + 0.12, 0.08, radius * 2.15})
	m.chassis.addBox(mstswVec3{center.x - length*0.54, yCenter + 0.04, center.z}, mstswVec3{0.05, radius * 1.4, radius * 2.0})
	m.chassis.addBox(mstswVec3{center.x + length*0.54, yCenter + 0.04, center.z}, mstswVec3{0.05, radius * 1.4, radius * 2.0})
	// Trailing rubber dust-containment flap
	m.rubber.addBox(mstswVec3{center.x, yCenter - radius*0.25, center.z - radius*1.08}, mstswVec3{length + 0.08, radius * 1.35, 0.03})
}

// mstswAddRoofLightbar builds a municipal/airport amber strobe lightbar on roof brackets.
func mstswAddRoofLightbar(m *mstswMats, center mstswVec3, barWidth float64) {
	// Mounting feet
	for _, s := range []float64{-1, 1} {
		m.stainless.addBox(mstswVec3{center.x + s*barWidth*0.38, center.y - 0.04, center.z}, mstswVec3{0.07, 0.08, 0.14})
	}
	// Aluminum base bar
	m.chassis.addBox(mstswVec3{center.x, center.y + 0.02, center.z}, mstswVec3{barWidth, 0.05, 0.22})
	// Left & right glowing amber strobe pods + center clear/amber section
	podW := barWidth * 0.36
	m.beacon.addBox(mstswVec3{center.x - barWidth*0.30, center.y + 0.09, center.z}, mstswVec3{podW, 0.11, 0.20})
	m.beacon.addBox(mstswVec3{center.x + barWidth*0.30, center.y + 0.09, center.z}, mstswVec3{podW, 0.11, 0.20})
	m.stainless.addBox(mstswVec3{center.x, center.y + 0.09, center.z}, mstswVec3{barWidth * 0.24, 0.10, 0.18})
}

// mstswAddSideMirror builds a truck exterior mirror on tubular stainless brackets.
func mstswAddSideMirror(m *mstswMats, cabX, y, z, sideSign float64) {
	outerX := cabX + sideSign*0.22
	m.stainless.addCylinder(mstswVec3{cabX, y + 0.20, z}, mstswVec3{outerX, y + 0.20, z + 0.06}, 0.015, 0.015, 6, true, true)
	m.stainless.addCylinder(mstswVec3{cabX, y - 0.18, z}, mstswVec3{outerX, y - 0.18, z + 0.06}, 0.015, 0.015, 6, true, true)
	m.stainless.addCylinder(mstswVec3{outerX, y - 0.19, z + 0.06}, mstswVec3{outerX, y + 0.21, z + 0.06}, 0.016, 0.016, 6, true, true)
	m.chassis.addBox(mstswVec3{outerX, y + 0.01, z + 0.04}, mstswVec3{0.05, 0.34, 0.16})
	m.glass.addBox(mstswVec3{outerX, y + 0.01, z + 0.01}, mstswVec3{0.02, 0.30, 0.13})
}

// ---------------------------------------------------------------------------
// Style 1: Municipal Full-Size Street Sweeper Truck
// ---------------------------------------------------------------------------

func mstswBuildMunicipal(m *mstswMats, opts mstswOptions, rng *mstswRNG) {
	// Native proportions (~2.4m wide x 6.3m long x 2.85m high)
	wheelR := 0.46
	frontZ := 2.05
	rearZ := -1.55
	trackX := 0.96

	// 1. Wheels & Axles (grounded at y = 0)
	mstswAddWheel(m, mstswVec3{-trackX, wheelR, frontZ}, wheelR, 0.30, false)
	mstswAddWheel(m, mstswVec3{trackX, wheelR, frontZ}, wheelR, 0.30, false)
	mstswAddWheel(m, mstswVec3{-trackX + 0.06, wheelR, rearZ}, wheelR, 0.24, true)
	mstswAddWheel(m, mstswVec3{trackX - 0.06, wheelR, rearZ}, wheelR, 0.24, true)

	// Front & rear axles + differential housing
	m.chassis.addCylinder(mstswVec3{-trackX, wheelR, frontZ}, mstswVec3{trackX, wheelR, frontZ}, 0.07, 0.07, 10, true, true)
	m.chassis.addCylinder(mstswVec3{-trackX, wheelR, rearZ}, mstswVec3{trackX, wheelR, rearZ}, 0.085, 0.085, 10, true, true)
	m.chassis.addSphere(mstswVec3{0, wheelR, rearZ}, 0.19, 8, 12)

	// 2. Twin-rail ladder chassis frame & bumpers
	frameY := 0.78
	for _, s := range []float64{-1, 1} {
		m.chassis.addBox(mstswVec3{s * 0.48, frameY, 0.05}, mstswVec3{0.11, 0.18, 5.75})
	}
	for _, cz := range []float64{-2.6, -1.5, -0.2, 1.0, 2.5} {
		m.chassis.addBox(mstswVec3{0, frameY, cz}, mstswVec3{0.96, 0.12, 0.10})
	}
	// Heavy front bumper with recessed step & tow hooks
	m.chassis.addBox(mstswVec3{0, 0.62, 3.04}, mstswVec3{2.22, 0.28, 0.22})
	m.trim.addBox(mstswVec3{0, 0.62, 3.16}, mstswVec3{1.90, 0.10, 0.02})
	for _, s := range []float64{-1, 1} {
		m.chassis.addCylinder(mstswVec3{s * 0.55, 0.56, 3.12}, mstswVec3{s * 0.55, 0.56, 3.22}, 0.035, 0.035, 8, true, true)
	}
	// Rear bumper & rubber mudflaps
	m.chassis.addBox(mstswVec3{0, 0.60, -2.92}, mstswVec3{2.24, 0.22, 0.18})
	for _, s := range []float64{-1, 1} {
		m.rubber.addBox(mstswVec3{s * 0.90, 0.34, rearZ - 0.56}, mstswVec3{0.54, 0.44, 0.03})
	}

	// 3. Cab-Over-Engine (COE) Municipal Cab (z: 1.15 .. 2.95)
	cabLowerY := 1.24
	m.body.addBox(mstswVec3{0, cabLowerY, 2.08}, mstswVec3{2.18, 0.84, 1.78})
	// Upper cab with slightly sloped front face
	m.body.addBox(mstswVec3{0, 2.12, 1.98}, mstswVec3{2.14, 0.96, 1.62})
	m.body.addOrientedBox(mstswVec3{0, 2.12, 2.83}, mstswVec3{2.12, 0.96, 0.18}, 0, -0.14, 0)
	// Roof cap & visor brow
	m.body.addBox(mstswVec3{0, 2.63, 1.98}, mstswVec3{2.06, 0.10, 1.56})
	m.chassis.addOrientedBox(mstswVec3{0, 2.58, 2.86}, mstswVec3{2.02, 0.05, 0.24}, 0, 0.22, 0)
	// High-visibility white safety stripe around cab doors
	m.trim.addBox(mstswVec3{0, 1.38, 2.08}, mstswVec3{2.20, 0.13, 1.72})

	// Panoramic front windshield + center divider + wipers
	m.glass.addOrientedBox(mstswVec3{0, 2.12, 2.89}, mstswVec3{1.90, 0.72, 0.04}, 0, -0.14, 0)
	m.chassis.addOrientedBox(mstswVec3{0, 2.12, 2.91}, mstswVec3{0.05, 0.74, 0.03}, 0, -0.14, 0)
	for _, s := range []float64{-1, 1} {
		// Wiper arm
		m.chassis.addBeam(
			mstswVec3{s * 0.45, 1.78, 2.96},
			mstswVec3{s*0.45 - 0.26, 2.12, 2.91},
			0.022, 0.022,
		)
		// Side door window + lower curb-view window (essential on street sweepers)
		m.glass.addBox(mstswVec3{s * 1.075, 2.12, 2.10}, mstswVec3{0.03, 0.68, 0.96})
		m.glass.addBox(mstswVec3{s * 1.095, 1.24, 2.38}, mstswVec3{0.03, 0.34, 0.42})
		// Door handle & cab entry step
		m.chassis.addBox(mstswVec3{s * 1.10, 1.52, 1.74}, mstswVec3{0.04, 0.05, 0.14})
		m.stainless.addBox(mstswVec3{s * 1.04, 0.56, 2.08}, mstswVec3{0.20, 0.05, 0.48})
		// Wheel arch flare
		m.chassis.addBox(mstswVec3{s * 1.06, 0.98, frontZ}, mstswVec3{0.18, 0.08, 1.02})
		// Side mirrors
		mstswAddSideMirror(m, s*1.08, 2.08, 2.66, s)
	}

	// Front grille slats & headlights
	m.chassis.addBox(mstswVec3{0, 1.16, 2.97}, mstswVec3{1.42, 0.46, 0.05})
	for i := 0; i < 4; i++ {
		gy := 1.00 + float64(i)*0.105
		m.stainless.addBox(mstswVec3{0, gy, 3.00}, mstswVec3{1.34, 0.025, 0.03})
	}
	for _, s := range []float64{-1, 1} {
		// Main rectangular headlight + amber turn signal
		m.chassis.addBox(mstswVec3{s * 0.86, 0.98, 2.97}, mstswVec3{0.34, 0.18, 0.05})
		m.headlight.addBox(mstswVec3{s * 0.84, 0.98, 3.00}, mstswVec3{0.24, 0.14, 0.03})
		m.beacon.addBox(mstswVec3{s * 1.00, 0.98, 3.00}, mstswVec3{0.07, 0.14, 0.03})
	}

	// Roof amber strobe lightbar + antenna
	mstswAddRoofLightbar(m, mstswVec3{0, 2.71, 2.26}, 1.36)
	m.stainless.addCylinder(mstswVec3{0.78, 2.66, 1.65}, mstswVec3{0.82, 2.96, 1.56}, 0.010, 0.006, 6, true, true)

	// 4. Sweeping Assembly: Twin Rotary Curb-Gutter Brushes + Under-Belly Roller Broom
	brushOutX := 1.18
	if !opts.Brushes {
		brushOutX = 0.74
	}
	brushZ := 0.56 + rng.rangeF(-0.03, 0.03)
	for _, s := range []float64{-1, 1} {
		anchor := mstswVec3{s * 0.52, frameY - 0.06, brushZ - 0.36}
		discC := mstswVec3{s * brushOutX, 0, brushZ}
		mstswAddRotaryGutterBrush(m, anchor, discC, 0.44, 0.22, s, opts.Brushes, rng)
	}
	// Main cylindrical under-chassis roller broom & suction duct
	mstswAddRollerBroom(m, mstswVec3{0, 0, -0.34}, 1.62, 0.26, opts.Brushes)
	// Curved suction intake hood rising from roller broom into rear hopper
	m.chassis.addOrientedBox(mstswVec3{0, 0.62, -0.62}, mstswVec3{0.78, 0.54, 0.42}, 0, 0.35, 0)
	m.chassis.addCylinder(mstswVec3{-0.55, 0.42, -0.45}, mstswVec3{-0.65, 1.12, -0.92}, 0.15, 0.15, 12, true, true)

	// 5. Rear Tilting Debris Hopper, Water Tank & Exhaust Stack (z: -2.85 .. 0.95)
	// Auxiliary engine bay behind cab
	m.chassis.addBox(mstswVec3{0, 1.36, 0.66}, mstswVec3{1.92, 0.92, 0.64})
	// Vertical brushed stainless exhaust stack + heat shield
	m.stainless.addCylinder(mstswVec3{-0.96, 1.05, 1.02}, mstswVec3{-0.96, 2.74, 1.02}, 0.055, 0.055, 12, true, true)
	m.stainless.addCylinder(mstswVec3{-0.96, 2.72, 1.02}, mstswVec3{-1.04, 2.86, 0.96}, 0.055, 0.050, 10, true, true)
	m.chassis.addCylinder(mstswVec3{-0.96, 1.38, 1.02}, mstswVec3{-0.96, 2.26, 1.02}, 0.075, 0.075, 10, true, true)

	// Main debris hopper body
	m.body.addBox(mstswVec3{0, 1.82, -1.24}, mstswVec3{2.18, 1.48, 3.16})
	// Tapered roof crown + top inspection hatch + filter screen
	m.body.addBox(mstswVec3{0, 2.60, -1.20}, mstswVec3{1.96, 0.14, 2.94})
	m.chassis.addBox(mstswVec3{0, 2.69, -0.78}, mstswVec3{1.22, 0.08, 0.92})
	// Side structural stiffening ribs & safety stripe
	for _, rz := range []float64{-2.35, -1.62, -0.88, -0.15} {
		for _, s := range []float64{-1, 1} {
			m.body.addBox(mstswVec3{s * 1.11, 1.82, rz}, mstswVec3{0.05, 1.44, 0.09})
		}
	}
	m.trim.addBox(mstswVec3{0, 1.38, -1.24}, mstswVec3{2.20, 0.14, 3.10})

	// Rear tilting hydraulic dump tailgate + twin lift cylinders
	m.body.addBox(mstswVec3{0, 1.78, -2.86}, mstswVec3{2.12, 1.36, 0.10})
	for _, s := range []float64{-1, 1} {
		// Upper hinges
		m.chassis.addCylinder(
			mstswVec3{s*0.86 - 0.08, 2.52, -2.84},
			mstswVec3{s*0.86 + 0.08, 2.52, -2.84},
			0.055, 0.055, 10, true, true,
		)
		// Rear taillights & reverse lamps
		m.chassis.addBox(mstswVec3{s * 0.84, 0.96, -2.90}, mstswVec3{0.42, 0.16, 0.06})
		m.taillight.addBox(mstswVec3{s * 0.88, 0.96, -2.94}, mstswVec3{0.26, 0.12, 0.03})
		m.beacon.addBox(mstswVec3{s * 0.68, 0.96, -2.94}, mstswVec3{0.09, 0.12, 0.03})
		// Rear high-mount amber warning strobes
		m.beacon.addCylinder(mstswVec3{s * 0.86, 2.66, -2.74}, mstswVec3{s * 0.86, 2.82, -2.74}, 0.075, 0.065, 12, true, true)
	}
	// Rear chevron warning bar
	m.trim.addBox(mstswVec3{0, 1.24, -2.92}, mstswVec3{1.86, 0.16, 0.03})

	// Brushed stainless water spray tank strapped on right side
	m.stainless.addCylinder(mstswVec3{0.82, 0.88, 0.25}, mstswVec3{0.82, 0.88, -0.82}, 0.26, 0.26, 14, true, true)
	for _, tz := range []float64{0.05, -0.62} {
		m.chassis.addTorus(mstswVec3{0.82, 0.88, tz}, mstswVec3{0, 0, 1}, 0.265, 0.022, 14, 6)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Compact Articulated Sidewalk Vacuum Sweeper
// ---------------------------------------------------------------------------

func mstswBuildCompact(m *mstswMats, opts mstswOptions, rng *mstswRNG) {
	// Native proportions (~1.45m wide x 3.8m long x 2.05m high; scaled cleanly by opts)
	wheelR := 0.30
	frontZ := 0.72
	rearZ := -0.96
	trackX := 0.56

	// 1. 4 Compact Wide-Profile Wheels (grounded at y = 0)
	mstswAddWheel(m, mstswVec3{-trackX, wheelR, frontZ}, wheelR, 0.22, false)
	mstswAddWheel(m, mstswVec3{trackX, wheelR, frontZ}, wheelR, 0.22, false)
	mstswAddWheel(m, mstswVec3{-trackX, wheelR, rearZ}, wheelR, 0.22, false)
	mstswAddWheel(m, mstswVec3{trackX, wheelR, rearZ}, wheelR, 0.22, false)

	// Axles
	m.chassis.addCylinder(mstswVec3{-trackX, wheelR, frontZ}, mstswVec3{trackX, wheelR, frontZ}, 0.05, 0.05, 10, true, true)
	m.chassis.addCylinder(mstswVec3{-trackX, wheelR, rearZ}, mstswVec3{trackX, wheelR, rearZ}, 0.055, 0.055, 10, true, true)

	// 2. Articulated Two-Section Chassis + Central Pivot Joint
	m.chassis.addBox(mstswVec3{0, 0.44, 0.68}, mstswVec3{0.88, 0.16, 1.15})
	m.chassis.addBox(mstswVec3{0, 0.48, -0.84}, mstswVec3{0.92, 0.18, 1.38})
	// Central vertical articulation kingpin & twin steering hydraulic rams
	m.chassis.addCylinder(mstswVec3{0, 0.34, -0.02}, mstswVec3{0, 0.74, -0.02}, 0.11, 0.11, 12, true, true)
	for _, s := range []float64{-1, 1} {
		m.chassis.addCylinder(mstswVec3{s * 0.28, 0.46, 0.18}, mstswVec3{s * 0.30, 0.46, -0.10}, 0.036, 0.036, 8, true, true)
		m.stainless.addCylinder(mstswVec3{s * 0.30, 0.46, -0.10}, mstswVec3{s * 0.28, 0.46, -0.26}, 0.022, 0.022, 8, true, true)
	}

	// 3. Forward Panoramic Glass Bubble Cab (z: 0.08 .. 1.36)
	// Lower cab tub
	m.body.addBox(mstswVec3{0, 0.74, 0.72}, mstswVec3{1.22, 0.44, 1.18})
	m.trim.addBox(mstswVec3{0, 0.78, 0.72}, mstswVec3{1.24, 0.10, 1.14})
	// Four slender cab corner pillars framing the panoramic glass
	pillars := [][4]float64{
		{-0.56, 1.24, -0.52, 1.18},
		{0.56, 1.24, 0.52, 1.18},
		{-0.56, 0.18, -0.52, 0.22},
		{0.56, 0.18, 0.52, 0.22},
	}
	for _, pl := range pillars {
		m.chassis.addBeam(mstswVec3{pl[0], 0.94, pl[1]}, mstswVec3{pl[2], 1.84, pl[3]}, 0.055, 0.055)
	}
	// Wrap-around panoramic windshield & full-height glass doors
	m.glass.addOrientedBox(mstswVec3{0, 1.38, 1.25}, mstswVec3{1.06, 0.88, 0.04}, 0, -0.12, 0)
	for _, s := range []float64{-1, 1} {
		m.glass.addBox(mstswVec3{s * 0.56, 1.38, 0.72}, mstswVec3{0.03, 0.84, 0.96})
		// Compact side mirror
		m.stainless.addCylinder(mstswVec3{s * 0.56, 1.62, 1.12}, mstswVec3{s * 0.72, 1.62, 1.20}, 0.012, 0.012, 6, true, true)
		m.chassis.addBox(mstswVec3{s * 0.73, 1.56, 1.20}, mstswVec3{0.04, 0.22, 0.11})
	}
	// Rear cab window
	m.glass.addBox(mstswVec3{0, 1.44, 0.18}, mstswVec3{0.98, 0.68, 0.03})
	// Single pantograph wiper
	m.chassis.addBeam(mstswVec3{0, 0.98, 1.32}, mstswVec3{0.24, 1.42, 1.27}, 0.02, 0.02)

	// Sculpted cab roof + HVAC pod + centered amber dome strobe beacon
	m.body.addBox(mstswVec3{0, 1.88, 0.70}, mstswVec3{1.16, 0.11, 1.10})
	m.chassis.addBox(mstswVec3{0, 1.97, 0.48}, mstswVec3{0.62, 0.09, 0.42})
	m.chassis.addCylinder(mstswVec3{0, 1.93, 0.98}, mstswVec3{0, 2.00, 0.98}, 0.085, 0.080, 14, true, true)
	m.beacon.addCylinder(mstswVec3{0, 2.00, 0.98}, mstswVec3{0, 2.13, 0.98}, 0.075, 0.062, 14, true, true)
	m.beacon.addSphere(mstswVec3{0, 2.13, 0.98}, 0.062, 8, 12)

	// Twin round headlights recessed into front nose
	for _, s := range []float64{-1, 1} {
		m.chassis.addCylinder(mstswVec3{s * 0.42, 0.76, 1.30}, mstswVec3{s * 0.42, 0.76, 1.35}, 0.095, 0.095, 12, true, true)
		m.headlight.addCylinder(mstswVec3{s * 0.42, 0.76, 1.34}, mstswVec3{s * 0.42, 0.76, 1.37}, 0.078, 0.078, 12, true, true)
	}

	// 4. Twin Front Outstretched Circular Scrub Brushes + Central Vacuum Suction Nozzle
	brushOutX := 0.64
	brushZ := 1.72 + rng.rangeF(-0.02, 0.02)
	if !opts.Brushes {
		brushOutX = 0.36
		brushZ = 1.56
	}
	for _, s := range []float64{-1, 1} {
		anchor := mstswVec3{s * 0.34, 0.46, 1.24}
		discC := mstswVec3{s * brushOutX, 0, brushZ}
		mstswAddRotaryGutterBrush(m, anchor, discC, 0.34, 0.16, s, opts.Brushes, rng)
	}
	// Central forward vacuum suction mouth + flexible corrugated hose curving to rear hopper
	mouthY := 0.08
	if !opts.Brushes {
		mouthY = 0.18
	}
	m.chassis.addBox(mstswVec3{0, mouthY + 0.07, 1.36}, mstswVec3{0.58, 0.14, 0.28})
	m.rubber.addBox(mstswVec3{0, mouthY + 0.03, 1.49}, mstswVec3{0.60, 0.09, 0.03})
	// Corrugated vacuum hose segments rising under cab to hopper
	hosePts := []mstswVec3{
		{0, mouthY + 0.12, 1.24},
		{0, 0.32, 0.65},
		{0, 0.36, -0.02},
		{0, 0.84, -0.34},
	}
	for i := 0; i < len(hosePts)-1; i++ {
		m.rubber.addCylinder(hosePts[i], hosePts[i+1], 0.10, 0.10, 12, true, true)
	}

	// 5. Rear Brushed Stainless Vacuum Hopper & Turbine Housing (z: -1.68 .. -0.14)
	m.stainless.addBox(mstswVec3{0, 1.18, -0.88}, mstswVec3{1.20, 1.14, 1.44})
	// Sloped rear top shroud & vacuum impeller housing
	m.body.addOrientedBox(mstswVec3{0, 1.78, -0.84}, mstswVec3{1.16, 0.18, 1.34}, 0, 0.12, 0)
	m.stainless.addCylinder(mstswVec3{0, 1.46, -1.60}, mstswVec3{0, 1.46, -1.72}, 0.34, 0.30, 16, true, true)
	// Side accent trim stripes & rear bumper/taillights
	m.trim.addBox(mstswVec3{0, 1.04, -0.88}, mstswVec3{1.22, 0.14, 1.36})
	m.chassis.addBox(mstswVec3{0, 0.44, -1.66}, mstswVec3{1.24, 0.16, 0.14})
	for _, s := range []float64{-1, 1} {
		m.taillight.addBox(mstswVec3{s * 0.46, 0.66, -1.63}, mstswVec3{0.18, 0.10, 0.04})
		m.beacon.addBox(mstswVec3{s * 0.48, 1.72, -1.58}, mstswVec3{0.10, 0.08, 0.06})
		// Rear fender arches
		m.chassis.addBox(mstswVec3{s * 0.58, 0.64, rearZ}, mstswVec3{0.24, 0.06, 0.68})
	}
}

// ---------------------------------------------------------------------------
// Style 3: Heavy Airport Runway Jet-Blower Sweeper Truck
// ---------------------------------------------------------------------------

func mstswBuildRunway(m *mstswMats, opts mstswOptions, rng *mstswRNG) {
	// Native proportions (~2.8m wide x 8.4m long x 3.1m high; scaled cleanly by opts)
	wheelR := 0.50
	frontZ := 1.85
	rearZ1 := -1.35
	rearZ2 := -2.55
	trackX := 1.04

	// 1. 3-Axle Heavy Airport Truck Wheels (grounded at y = 0)
	mstswAddWheel(m, mstswVec3{-trackX, wheelR, frontZ}, wheelR, 0.34, false)
	mstswAddWheel(m, mstswVec3{trackX, wheelR, frontZ}, wheelR, 0.34, false)
	mstswAddWheel(m, mstswVec3{-trackX + 0.06, wheelR, rearZ1}, wheelR, 0.25, true)
	mstswAddWheel(m, mstswVec3{trackX - 0.06, wheelR, rearZ1}, wheelR, 0.25, true)
	mstswAddWheel(m, mstswVec3{-trackX + 0.06, wheelR, rearZ2}, wheelR, 0.25, true)
	mstswAddWheel(m, mstswVec3{trackX - 0.06, wheelR, rearZ2}, wheelR, 0.25, true)

	for _, az := range []float64{frontZ, rearZ1, rearZ2} {
		m.chassis.addCylinder(mstswVec3{-trackX, wheelR, az}, mstswVec3{trackX, wheelR, az}, 0.085, 0.085, 10, true, true)
	}

	// 2. Heavy Extended Chassis Rails & Rear Bumper
	frameY := 0.84
	for _, s := range []float64{-1, 1} {
		m.chassis.addBox(mstswVec3{s * 0.52, frameY, -0.35}, mstswVec3{0.13, 0.22, 6.75})
	}
	m.chassis.addBox(mstswVec3{0, 0.68, 2.98}, mstswVec3{2.42, 0.32, 0.24})
	m.chassis.addBox(mstswVec3{0, 0.64, -3.72}, mstswVec3{2.44, 0.24, 0.20})

	// 3. Heavy High-Visibility Airport Truck Cab (z: 1.05 .. 2.88)
	m.body.addBox(mstswVec3{0, 1.34, 1.98}, mstswVec3{2.36, 0.90, 1.82})
	m.body.addBox(mstswVec3{0, 2.24, 1.88}, mstswVec3{2.32, 0.96, 1.66})
	m.body.addOrientedBox(mstswVec3{0, 2.24, 2.76}, mstswVec3{2.30, 0.96, 0.20}, 0, -0.14, 0)
	m.body.addBox(mstswVec3{0, 2.76, 1.88}, mstswVec3{2.24, 0.12, 1.60})
	// Black-and-yellow airport hazard band
	m.trim.addBox(mstswVec3{0, 1.46, 1.98}, mstswVec3{2.38, 0.16, 1.78})

	// Windshield, side windows, grille & dual headlights
	m.glass.addOrientedBox(mstswVec3{0, 2.24, 2.85}, mstswVec3{2.08, 0.72, 0.04}, 0, -0.14, 0)
	for _, s := range []float64{-1, 1} {
		m.glass.addBox(mstswVec3{s * 1.165, 2.24, 1.98}, mstswVec3{0.03, 0.68, 0.96})
		mstswAddSideMirror(m, s*1.16, 2.18, 2.58, s)
		m.stainless.addBox(mstswVec3{s * 1.14, 0.60, 1.98}, mstswVec3{0.22, 0.05, 0.56})
		// Dual-beam headlights
		m.chassis.addBox(mstswVec3{s * 0.92, 1.04, 2.89}, mstswVec3{0.42, 0.20, 0.06})
		m.headlight.addBox(mstswVec3{s * 0.84, 1.04, 2.93}, mstswVec3{0.18, 0.14, 0.03})
		m.headlight.addBox(mstswVec3{s * 1.04, 1.04, 2.93}, mstswVec3{0.12, 0.14, 0.03})
	}
	m.chassis.addBox(mstswVec3{0, 1.24, 2.90}, mstswVec3{1.38, 0.50, 0.05})
	for i := 0; i < 4; i++ {
		m.stainless.addBox(mstswVec3{0, 1.08 + float64(i)*0.11, 2.93}, mstswVec3{1.30, 0.025, 0.03})
	}
	// Wide airport roof strobe lightbar + twin whip antennas
	mstswAddRoofLightbar(m, mstswVec3{0, 2.86, 2.18}, 1.72)
	for _, s := range []float64{-1, 1} {
		m.stainless.addCylinder(mstswVec3{s * 0.96, 2.80, 1.48}, mstswVec3{s * 1.00, 3.16, 1.38}, 0.010, 0.006, 6, true, true)
	}

	// 4. Wide Forward Angled Cylindrical Runway Broom Hood (z: 3.10 .. 4.55)
	broomYaw := 0.30 + rng.rangeF(-0.02, 0.02)
	broomY := 0.40
	if !opts.Brushes {
		broomYaw = 0.0
		broomY = 0.56
	}
	broomCenter := mstswVec3{0, broomY, 4.02}
	broomLen := 3.18
	broomR := 0.40

	// Front A-frame push hitch & twin hydraulic angling rams
	for _, s := range []float64{-1, 1} {
		m.chassis.addBeam(mstswVec3{s * 0.58, 0.72, 2.96}, mstswVec3{s * 0.36, broomY + 0.18, 3.74}, 0.11, 0.11)
		// Hydraulic lift/angle ram
		ramP0 := mstswVec3{s * 0.78, 0.96, 2.96}
		ramP1 := broomCenter.add(mstswRotateEuler(mstswVec3{s * 0.92, 0.24, -0.32}, broomYaw, 0, 0))
		ramMid := ramP0.add(ramP1.sub(ramP0).scale(0.55))
		m.chassis.addCylinder(ramP0, ramMid, 0.045, 0.045, 8, true, true)
		m.stainless.addCylinder(ramMid, ramP1, 0.026, 0.026, 8, true, true)
	}

	// Cylindrical rotary bristle drum (rotated by broomYaw so bristles rest at y = 0 when deployed)
	pL := broomCenter.add(mstswRotateEuler(mstswVec3{-broomLen * 0.5, 0, 0}, broomYaw, 0, 0))
	pR := broomCenter.add(mstswRotateEuler(mstswVec3{broomLen * 0.5, 0, 0}, broomYaw, 0, 0))
	m.bristle.addCylinder(pL, pR, broomR, broomR, 24, true, true)
	// Bristle rib rings along drum
	for i := -3; i <= 3; i++ {
		offset := float64(i) * (broomLen * 0.13)
		rc := broomCenter.add(mstswRotateEuler(mstswVec3{offset, 0, 0}, broomYaw, 0, 0))
		ax := mstswRotateEuler(mstswVec3{1, 0, 0}, broomYaw, 0, 0)
		m.chassis.addTorus(rc, ax, broomR*0.92, 0.024, 16, 6)
	}
	// Heavy yellow steel broom hood shroud over top & back of drum
	m.body.addOrientedBox(
		broomCenter.add(mstswVec3{0, broomR + 0.06, 0}),
		mstswVec3{broomLen + 0.18, 0.12, broomR * 2.10},
		broomYaw, 0, 0,
	)
	m.body.addOrientedBox(
		broomCenter.add(mstswRotateEuler(mstswVec3{0, 0.12, -broomR - 0.04}, broomYaw, 0, 0)),
		mstswVec3{broomLen + 0.18, broomR * 1.4, 0.08},
		broomYaw, 0, 0,
	)
	// End drive-motor plates & caster support wheels
	for _, s := range []float64{-1, 1} {
		endPos := broomCenter.add(mstswRotateEuler(mstswVec3{s * (broomLen*0.5 + 0.07), 0.06, 0}, broomYaw, 0, 0))
		m.chassis.addOrientedBox(endPos, mstswVec3{0.08, broomR * 1.6, broomR * 1.9}, broomYaw, 0, 0)
		// Trailing caster wheel behind broom hood
		casterPos := broomCenter.add(mstswRotateEuler(mstswVec3{s * broomLen * 0.36, -broomY + 0.16, -broomR - 0.24}, broomYaw, 0, 0))
		if !opts.Brushes {
			casterPos.y += 0.16
		}
		m.chassis.addCylinder(
			mstswVec3{casterPos.x, casterPos.y + 0.14, casterPos.z},
			mstswVec3{casterPos.x, broomY + 0.22, casterPos.z},
			0.035, 0.035, 8, true, true,
		)
		m.rubber.addCylinder(
			mstswVec3{casterPos.x - 0.08, casterPos.y, casterPos.z},
			mstswVec3{casterPos.x + 0.08, casterPos.y, casterPos.z},
			0.16, 0.16, 12, true, true,
		)
	}

	// 5. Rear Auxiliary Turbine Jet-Blower Unit & Air-Blast Duct (z: -3.65 .. 0.85)
	// Main yellow turbine enclosure
	m.body.addBox(mstswVec3{0, 1.88, -1.35}, mstswVec3{2.34, 1.56, 4.30})
	m.trim.addBox(mstswVec3{0, 1.46, -1.35}, mstswVec3{2.36, 0.16, 4.22})
	// Top air-intake plenum & twin stainless turbine exhaust stacks
	m.chassis.addBox(mstswVec3{0, 2.74, -0.82}, mstswVec3{1.78, 0.22, 1.96})
	for _, s := range []float64{-1, 1} {
		m.stainless.addCylinder(mstswVec3{s * 0.88, 2.40, 0.42}, mstswVec3{s * 0.88, 3.06, 0.42}, 0.085, 0.085, 12, true, true)
		// Side turbine intake louver banks
		for i := 0; i < 4; i++ {
			lz := -2.45 + float64(i)*0.68
			m.chassis.addBox(mstswVec3{s * 1.18, 2.02, lz}, mstswVec3{0.04, 0.56, 0.46})
		}
		// Brushed stainless fuel / de-icer tanks slung under chassis
		m.stainless.addCylinder(mstswVec3{s * 0.92, 0.86, 0.55}, mstswVec3{s * 0.92, 0.86, -0.58}, 0.26, 0.26, 14, true, true)
	}

	// High-velocity rear air-blast blower volute & tarmac nozzle duct
	m.chassis.addCylinder(mstswVec3{0, 1.56, -3.50}, mstswVec3{0, 1.56, -3.76}, 0.56, 0.48, 16, true, true)
	m.stainless.addOrientedBox(mstswVec3{0, 0.72, -3.68}, mstswVec3{1.92, 0.26, 0.46}, 0, -0.35, 0)
	// Rear taillights & high-mount amber beacons
	for _, s := range []float64{-1, 1} {
		m.taillight.addBox(mstswVec3{s * 0.96, 1.02, -3.54}, mstswVec3{0.28, 0.14, 0.05})
		m.beacon.addCylinder(mstswVec3{s * 0.94, 2.66, -3.38}, mstswVec3{s * 0.94, 2.86, -3.38}, 0.085, 0.072, 12, true, true)
	}
}

// ---------------------------------------------------------------------------
// Normalization, Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mstswNormalizeAndScale(m *mstswMats, targetW, targetD, targetH float64) {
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

func mstswBuildScene(opts mstswOptions) (*scenemodel.Built, mstswReport, error) {
	mats := mstswNewMats()
	rng := mstswNewRNG(opts.Seed)

	switch opts.Style {
	case "municipal":
		mstswBuildMunicipal(mats, opts, rng)
	case "compact":
		mstswBuildCompact(mats, opts, rng)
	case "runway":
		mstswBuildRunway(mats, opts, rng)
	default:
		return nil, mstswReport{}, fmt.Errorf("gen mesh streetsweeper: unsupported style %q", opts.Style)
	}

	mstswNormalizeAndScale(mats, opts.Width, opts.Depth, opts.Height)

	// Style-specific livery palette
	bodyColor := math3d.Vec4{X: 0.90, Y: 0.36, Z: 0.06, W: 1.0} // municipal safety orange
	trimColor := math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.94, W: 1.0} // reflective white stripe
	switch opts.Style {
	case "compact":
		bodyColor = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.92, W: 1.0} // municipal white
		trimColor = math3d.Vec4{X: 0.12, Y: 0.56, Z: 0.30, W: 1.0} // civic green accent
	case "runway":
		bodyColor = math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.06, W: 1.0} // airport high-vis yellow
		trimColor = math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0} // charcoal hazard band
	}

	headMat := scenemodel.Material{
		Name:      "streetsweeper_headlight",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
		Metallic:  0.08,
		Roughness: 0.16,
	}
	tailMat := scenemodel.Material{
		Name:      "streetsweeper_taillight",
		BaseColor: math3d.Vec4{X: 0.42, Y: 0.06, Z: 0.06, W: 1.0},
		Metallic:  0.08,
		Roughness: 0.22,
	}
	beaconMat := scenemodel.Material{
		Name:      "streetsweeper_beacon",
		BaseColor: math3d.Vec4{X: 0.68, Y: 0.40, Z: 0.06, W: 1.0},
		Metallic:  0.06,
		Roughness: 0.20,
	}
	if opts.Lit {
		headMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.86, W: 1.0}
		headMat.Emissive = math3d.Vec3{X: 0.96, Y: 0.92, Z: 0.78}
		tailMat.BaseColor = math3d.Vec4{X: 0.92, Y: 0.10, Z: 0.08, W: 1.0}
		tailMat.Emissive = math3d.Vec3{X: 0.88, Y: 0.08, Z: 0.06}
		beaconMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.64, Z: 0.08, W: 1.0}
		beaconMat.Emissive = math3d.Vec3{X: 0.96, Y: 0.56, Z: 0.06}
	}

	type matDef struct {
		sub *mstswSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "streetsweeper_body",
				BaseColor: bodyColor,
				Metallic:  0.30,
				Roughness: 0.34,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "streetsweeper_trim",
				BaseColor: trimColor,
				Metallic:  0.18,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.chassis,
			mat: scenemodel.Material{
				Name:      "streetsweeper_chassis",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Metallic:  0.72,
				Roughness: 0.48,
			},
		},
		{
			sub: mats.stainless,
			mat: scenemodel.Material{
				Name:      "streetsweeper_stainless",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
				Metallic:  0.88,
				Roughness: 0.24,
			},
		},
		{
			sub: mats.bristle,
			mat: scenemodel.Material{
				Name:      "streetsweeper_bristle",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.12, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "streetsweeper_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "streetsweeper_glass",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.28, W: 1.0},
				Metallic:  0.15,
				Roughness: 0.10,
			},
		},
		{sub: mats.headlight, mat: headMat},
		{sub: mats.taillight, mat: tailMat},
		{sub: mats.beacon, mat: beaconMat},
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
	nodeName := "streetsweeper_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mstswReport{}, fmt.Errorf("gen mesh streetsweeper: build scene graph: %w", err)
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

	rep := mstswReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Brushes:   opts.Brushes,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstswCleanVec3(bMin),
		BoundsMax: mstswCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstswWriteGLB(outPath string, opts mstswOptions) (mstswReport, error) {
	built, rep, err := mstswBuildScene(opts)
	if err != nil {
		return mstswReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstswReport{}, fmt.Errorf("gen mesh streetsweeper: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstswReport{}, fmt.Errorf("gen mesh streetsweeper: mkdir: %w", err)
	}
	if err := mstswWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstswReport{}, fmt.Errorf("gen mesh streetsweeper: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mstswWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstreetsweeper-*.tmp")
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
