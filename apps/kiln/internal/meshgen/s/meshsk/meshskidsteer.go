package meshsk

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
	mskdsDefaultStyle  = "bucket"
	mskdsDefaultWidth  = 1.75
	mskdsDefaultDepth  = 3.20
	mskdsDefaultHeight = 2.05
	mskdsDefaultLift   = 0.0
	mskdsDefaultLit    = true
	mskdsDefaultSeed   = int64(1)
)

var MeshskidsteerCommand = &clikit.Command{
	Name:    "meshskidsteer",
	Summary: "Generate procedural compact jobsite skid-steer bucket loader, tracked pallet-fork loader, and hydraulic breaker skid-steer GLBs",
	Define:  mskdsDefine,
}

type mskdsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lift   float64
	Lit    bool
	Seed   int64
}

type mskdsReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lift      float64    `json:"lift"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mskdsResult struct {
	clikit.Result
	mskdsReport
}

func mskdsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lift    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mskdsDefaultStyle, "skid-steer `style`: bucket, tracked, or breaker")
	fs.Float64Var(&width, "width", mskdsDefaultWidth, "overall nominal `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mskdsDefaultDepth, "overall nominal `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mskdsDefaultHeight, "overall nominal cab `height` in meters (> 0)")
	fs.Float64Var(&lift, "lift", mskdsDefaultLift, "loader arm elevation `factor` in [0, 1]")
	fs.BoolVar(&lit, "lit", mskdsDefaultLit, "illuminate front/rear LED work lamps and amber roof beacon")
	fs.Int64Var(&seed, "seed", mskdsDefaultSeed, "deterministic PRNG `seed` for tread, bolt, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skidsteer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skidsteer needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "bucket", "tracked", "breaker":
		default:
			return clikit.Usagef("-style must be bucket, tracked, or breaker, got %q", style)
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
		if math.IsNaN(lift) || math.IsInf(lift, 0) || lift < 0 || lift > 1 {
			return clikit.Usagef("-lift must be finite and in [0, 1], got %v", lift)
		}

		opts := mskdsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lift:   lift,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mskdsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mskdsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshskidsteer"},
			mskdsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lift=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lift, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mskdsRNG struct {
	state uint64
}

func mskdsNewRNG(seed int64) *mskdsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mskdsRNG{state: s}
}

func (r *mskdsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mskdsRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mskdsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mskdsVec3 struct {
	x, y, z float64
}

func (v mskdsVec3) add(o mskdsVec3) mskdsVec3 { return mskdsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mskdsVec3) sub(o mskdsVec3) mskdsVec3 { return mskdsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mskdsVec3) scale(s float64) mskdsVec3 {
	return mskdsVec3{v.x * s, v.y * s, v.z * s}
}
func (v mskdsVec3) dot(o mskdsVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mskdsVec3) cross(o mskdsVec3) mskdsVec3 {
	return mskdsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mskdsVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mskdsVec3) norm() mskdsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mskdsVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mskdsOrthoBasis(dir mskdsVec3) (mskdsVec3, mskdsVec3) {
	d := dir.norm()
	ref := mskdsVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mskdsVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mskdsRotateEuler(p mskdsVec3, yaw, pitch, roll float64) mskdsVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mskdsVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mskdsRotatePitchAround(p, pivot mskdsVec3, pitch float64) mskdsVec3 {
	rel := p.sub(pivot)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	// Pitch raises +Z upward toward +Y when pitch > 0.
	return mskdsVec3{
		x: pivot.x + rel.x,
		y: pivot.y + rel.y*cp + rel.z*sp,
		z: pivot.z - rel.y*sp + rel.z*cp,
	}
}

func mskdsCleanVec3(v [3]float64) [3]float64 {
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

type mskdsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mskdsSubmesh) addVert(p, n mskdsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mskdsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mskdsSubmesh) addQuad(p0, p1, p2, p3, n mskdsVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mskdsSubmesh) addBox(center, size mskdsVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mskdsSubmesh) addOrientedBox(center, size mskdsVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mskdsVec3
		n   mskdsVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{
			pts: [4]mskdsVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mskdsVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		// -Z back
		{
			pts: [4]mskdsVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mskdsVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		// +X right
		{
			pts: [4]mskdsVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mskdsVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		// -X left
		{
			pts: [4]mskdsVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mskdsVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		// +Y top
		{
			pts: [4]mskdsVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mskdsVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		// -Y bottom
		{
			pts: [4]mskdsVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mskdsVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mskdsRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mskdsVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mskdsRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mskdsSubmesh) addBeam(p0, p1 mskdsVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mskdsOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mskdsVec3) [4]mskdsVec3 {
		return [4]mskdsVec3{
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

// addBeamFixedX creates a rectangular structural beam from p0 to p1 whose local
// width is always aligned with the world X axis (ideal for loader boom arms).
func (s *mskdsSubmesh) addBeamFixedX(p0, p1 mskdsVec3, widthX, heightPerp float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u := mskdsVec3{1, 0, 0}
	v := d.cross(u).norm()
	if v.len() < 1e-6 {
		s.addBeam(p0, p1, widthX, heightPerp)
		return
	}
	hw, hh := widthX*0.5, heightPerp*0.5
	corners := func(base mskdsVec3) [4]mskdsVec3 {
		return [4]mskdsVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)

	s.addQuad(c0[0], c0[1], c1[1], c1[0], v.scale(-1), 0, 0, widthX, length)
	s.addQuad(c0[1], c0[2], c1[2], c1[1], u, 0, 0, heightPerp, length)
	s.addQuad(c0[2], c0[3], c1[3], c1[2], v, 0, 0, widthX, length)
	s.addQuad(c0[3], c0[0], c1[0], c1[3], u.scale(-1), 0, 0, heightPerp, length)
	s.addQuad(c0[3], c0[2], c0[1], c0[0], d.scale(-1), 0, 0, widthX, heightPerp)
	s.addQuad(c1[0], c1[1], c1[2], c1[3], d, 0, 0, widthX, heightPerp)
}

func (s *mskdsSubmesh) addCylinder(p0, p1 mskdsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mskdsOrthoBasis(d)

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

func (s *mskdsSubmesh) addSphere(center mskdsVec3, radius float64, latSegs, lonSegs int) {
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
			n := mskdsVec3{sp * ct, cp, sp * st}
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

// addConvexPrismX extrudes a convex 2D polygon defined in (y, z) from x0 to x1.
func (s *mskdsSubmesh) addConvexPrismX(pts [][2]float64, x0, x1 float64) {
	n := len(pts)
	if n < 3 || x1 <= x0 {
		return
	}
	// Ensure CCW in (y, z) so (p1-p0)x(p2-p0) points +X.
	area := 0.0
	for i := 0; i < n; i++ {
		a := pts[i]
		b := pts[(i+1)%n]
		area += a[0]*b[1] - b[0]*a[1]
	}
	poly := make([][2]float64, n)
	if area < 0 {
		for i := 0; i < n; i++ {
			poly[i] = pts[n-1-i]
		}
	} else {
		copy(poly, pts)
	}

	// +X cap (x1)
	cx, cy, cz := 0.0, 0.0, 0.0
	for _, p := range poly {
		cy += p[0]
		cz += p[1]
	}
	cy /= float64(n)
	cz /= float64(n)
	_ = cx

	posXNorm := mskdsVec3{1, 0, 0}
	cPos := s.addVert(mskdsVec3{x1, cy, cz}, posXNorm, 0.5, 0.5)
	posRing := make([]uint32, n)
	for i, p := range poly {
		posRing[i] = s.addVert(mskdsVec3{x1, p[0], p[1]}, posXNorm, p[1], p[0])
	}
	for i := 0; i < n; i++ {
		s.addTri(cPos, posRing[i], posRing[(i+1)%n])
	}

	// -X cap (x0)
	negXNorm := mskdsVec3{-1, 0, 0}
	cNeg := s.addVert(mskdsVec3{x0, cy, cz}, negXNorm, 0.5, 0.5)
	negRing := make([]uint32, n)
	for i, p := range poly {
		negRing[i] = s.addVert(mskdsVec3{x0, p[0], p[1]}, negXNorm, p[1], p[0])
	}
	for i := 0; i < n; i++ {
		s.addTri(cNeg, negRing[(i+1)%n], negRing[i])
	}

	// Side faces
	w := x1 - x0
	for i := 0; i < n; i++ {
		a := poly[i]
		b := poly[(i+1)%n]
		p0 := mskdsVec3{x0, a[0], a[1]}
		p1 := mskdsVec3{x1, a[0], a[1]}
		p2 := mskdsVec3{x1, b[0], b[1]}
		p3 := mskdsVec3{x0, b[0], b[1]}
		edge := p3.sub(p0)
		sideN := mskdsVec3{1, 0, 0}.cross(edge).norm()
		s.addQuad(p0, p1, p2, p3, sideN, 0, 0, w, edge.len())
	}
}

func (s *mskdsSubmesh) addPipeCurve(pts []mskdsVec3, radius float64, radSegs int) {
	if len(pts) < 2 || radius <= 0 || radSegs < 4 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		s.addCylinder(pts[i], pts[i+1], radius, radius, radSegs, i == 0, i == len(pts)-2)
		if i > 0 {
			s.addSphere(pts[i], radius*1.02, 4, radSegs)
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mskdsMats struct {
	body      *mskdsSubmesh
	accent    *mskdsSubmesh
	darkSteel *mskdsSubmesh
	chrome    *mskdsSubmesh
	rubber    *mskdsSubmesh
	wheelRim  *mskdsSubmesh
	cabGlass  *mskdsSubmesh
	workLamp  *mskdsSubmesh
	beacon    *mskdsSubmesh
}

func mskdsNewMats() *mskdsMats {
	return &mskdsMats{
		body:      &mskdsSubmesh{},
		accent:    &mskdsSubmesh{},
		darkSteel: &mskdsSubmesh{},
		chrome:    &mskdsSubmesh{},
		rubber:    &mskdsSubmesh{},
		wheelRim:  &mskdsSubmesh{},
		cabGlass:  &mskdsSubmesh{},
		workLamp:  &mskdsSubmesh{},
		beacon:    &mskdsSubmesh{},
	}
}

func (m *mskdsMats) all() []*mskdsSubmesh {
	return []*mskdsSubmesh{
		m.body, m.accent, m.darkSteel, m.chrome,
		m.rubber, m.wheelRim, m.cabGlass, m.workLamp, m.beacon,
	}
}

// ---------------------------------------------------------------------------
// Skid-Steer Assembly Builders
// ---------------------------------------------------------------------------

func mskdsBuildChassisAndEngine(m *mskdsMats, opts mskdsOptions, rng *mskdsRNG) {
	// Lower armored steel hull tub (sits between the wheels/tracks).
	m.darkSteel.addBox(mskdsVec3{0, 0.44, -0.26}, mskdsVec3{0.96, 0.42, 1.72})
	// Tapered front belly pan & step plate.
	m.darkSteel.addConvexPrismX([][2]float64{
		{0.23, 0.60},
		{0.34, 0.72},
		{0.62, 0.62},
		{0.62, 0.46},
	}, -0.46, 0.46)
	// Front entry footstep tread bar.
	m.darkSteel.addBox(mskdsVec3{0, 0.43, 0.68}, mskdsVec3{0.58, 0.04, 0.14})

	// Heavy rear cast-iron counterweight bumper.
	m.darkSteel.addBox(mskdsVec3{0, 0.50, -1.16}, mskdsVec3{1.16, 0.42, 0.24})
	m.accent.addBox(mskdsVec3{0, 0.50, -1.285}, mskdsVec3{1.06, 0.12, 0.025})
	// Rear tie-down / tow D-rings.
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addBox(mskdsVec3{side * 0.42, 0.40, -1.30}, mskdsVec3{0.08, 0.10, 0.06})
		m.chrome.addCylinder(
			mskdsVec3{side*0.42 - 0.05, 0.40, -1.31},
			mskdsVec3{side*0.42 + 0.05, 0.40, -1.31},
			0.016, 0.016, 8, true, true,
		)
	}

	// Main painted rear engine hood / cowling (sloped profile).
	m.body.addConvexPrismX([][2]float64{
		{0.65, -1.18},
		{0.65, -0.34},
		{1.48, -0.34},
		{1.46, -0.82},
		{1.22, -1.16},
	}, -0.53, 0.53)

	// Side engine body fenders / cheek fairings with accent livery stripe.
	for _, side := range []float64{-1, 1} {
		m.body.addBox(mskdsVec3{side * 0.51, 0.86, -0.58}, mskdsVec3{0.08, 0.42, 1.02})
		m.accent.addBox(mskdsVec3{side * 0.555, 0.94, -0.62}, mskdsVec3{0.02, 0.11, 0.86})
		// Rear boom pivot towers (tall welded lugs where the side lift arms hinge).
		m.body.addConvexPrismX([][2]float64{
			{0.82, -1.06},
			{0.82, -0.62},
			{1.48, -0.68},
			{1.52, -0.94},
		}, side*0.50-0.06, side*0.50+0.06)
		// Pivot boss & chrome hinge pin.
		m.darkSteel.addCylinder(
			mskdsVec3{side * 0.44, 1.36, -0.82},
			mskdsVec3{side * 0.65, 1.36, -0.82},
			0.075, 0.075, 14, true, true,
		)
		m.chrome.addCylinder(
			mskdsVec3{side * 0.42, 1.36, -0.82},
			mskdsVec3{side * 0.67, 1.36, -0.82},
			0.036, 0.036, 12, true, true,
		)
	}

	// Recessed rear radiator door & horizontal ventilation louvers.
	m.darkSteel.addBox(mskdsVec3{0, 0.96, -1.17}, mskdsVec3{0.86, 0.48, 0.06})
	for i := 0; i < 6; i++ {
		ly := 0.78 + float64(i)*0.07
		m.darkSteel.addOrientedBox(mskdsVec3{0, ly, -1.205}, mskdsVec3{0.78, 0.026, 0.035}, 0, 0.25, 0)
	}
	// Rear engine service door latch handle.
	m.chrome.addBox(mskdsVec3{0.34, 0.98, -1.21}, mskdsVec3{0.05, 0.10, 0.03})

	// Top engine deck air intake grille slats.
	m.darkSteel.addBox(mskdsVec3{0, 1.47, -0.62}, mskdsVec3{0.78, 0.03, 0.36})
	for i := 0; i < 5; i++ {
		lz := -0.76 + float64(i)*0.07
		m.darkSteel.addBox(mskdsVec3{0, 1.49, lz}, mskdsVec3{0.72, 0.018, 0.025})
	}

	// Vertical exhaust muffler pipe with angled chrome tip.
	exX := -0.36 + rng.rangeF(-0.02, 0.02)
	m.darkSteel.addCylinder(mskdsVec3{exX, 1.36, -0.96}, mskdsVec3{exX, 1.62, -0.96}, 0.036, 0.036, 12, true, true)
	m.chrome.addCylinder(mskdsVec3{exX, 1.60, -0.96}, mskdsVec3{exX - 0.04, 1.72, -1.02}, 0.032, 0.034, 12, true, true)

	// Twin rear work lamps recessed into upper engine hood corners.
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addBox(mskdsVec3{side * 0.38, 1.30, -1.14}, mskdsVec3{0.14, 0.09, 0.07})
		m.workLamp.addBox(mskdsVec3{side * 0.38, 1.30, -1.18}, mskdsVec3{0.11, 0.06, 0.02})
	}
}

func mskdsBuildFourWheels(m *mskdsMats, rng *mskdsRNG) {
	const (
		tireR   = 0.39
		tireW   = 0.28
		rimR    = 0.21
		lugs    = 14
		lugBolt = 8
	)
	axlesZ := []float64{-0.60, 0.34}
	sides := []float64{-1, 1}

	for ai, az := range axlesZ {
		// Transverse axle housing beam.
		m.darkSteel.addCylinder(
			mskdsVec3{-0.62, tireR, az},
			mskdsVec3{0.62, tireR, az},
			0.075, 0.075, 12, true, true,
		)
		for _, side := range sides {
			cx := side * 0.66
			phase := rng.rangeF(0, 2*math.Pi/float64(lugs)) + float64(ai)*0.3

			// Main rubber tire carcass (3-section crowned barrel for chunky sidewall profile).
			xIn := cx - side*(tireW*0.5)
			xOut := cx + side*(tireW*0.5)
			xShIn := cx - side*(tireW*0.36)
			xShOut := cx + side*(tireW*0.36)

			m.rubber.addCylinder(mskdsVec3{xIn, tireR, az}, mskdsVec3{xShIn, tireR, az}, rimR+0.02, tireR-0.02, 20, true, false)
			m.rubber.addCylinder(mskdsVec3{xShIn, tireR, az}, mskdsVec3{xShOut, tireR, az}, tireR-0.02, tireR-0.02, 20, false, false)
			m.rubber.addCylinder(mskdsVec3{xShOut, tireR, az}, mskdsVec3{xOut, tireR, az}, tireR-0.02, rimR+0.02, 20, false, true)

			// Chunky alternating chevron tread lugs around the tire circumference.
			for k := 0; k < lugs; k++ {
				ang := phase + float64(k)*2.0*math.Pi/float64(lugs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				lugPos := mskdsVec3{cx, tireR + sa*(tireR-0.015), az + ca*(tireR-0.015)}
				yaw := 0.22
				if k%2 == 1 {
					yaw = -0.22
				}
				m.rubber.addOrientedBox(lugPos, mskdsVec3{tireW * 0.78, 0.032, 0.075}, yaw, ang, 0)
			}

			// Heavy-duty recessed steel wheel rim & center hub.
			rimOuterX := cx + side*(tireW*0.44)
			rimInnerX := cx - side*(tireW*0.30)
			m.wheelRim.addCylinder(mskdsVec3{rimInnerX, tireR, az}, mskdsVec3{rimOuterX, tireR, az}, rimR, rimR, 18, true, true)
			m.darkSteel.addCylinder(
				mskdsVec3{rimOuterX, tireR, az},
				mskdsVec3{rimOuterX + side*0.04, tireR, az},
				0.085, 0.075, 12, true, true,
			)

			// 8 wheel lug nuts in a bolt circle.
			boltX := rimOuterX + side*0.015
			for b := 0; b < lugBolt; b++ {
				bang := float64(b) * 2.0 * math.Pi / float64(lugBolt)
				by := tireR + math.Sin(bang)*0.135
				bz := az + math.Cos(bang)*0.135
				m.chrome.addCylinder(
					mskdsVec3{boltX - side*0.01, by, bz},
					mskdsVec3{boltX + side*0.02, by, bz},
					0.014, 0.014, 6, true, true,
				)
			}
		}
	}
}

func mskdsBuildRubberTracks(m *mskdsMats, rng *mskdsRNG) {
	const (
		trackW  = 0.31
		trackX  = 0.66
		rearZ   = -0.76
		frontZ  = 0.46
		sprockY = 0.34
		sprockR = 0.22
		idlerY  = 0.25
		idlerR  = 0.19
		beltT   = 0.055
	)

	// Transverse undercarriage cross-beams connecting left and right track frames.
	for _, z := range []float64{-0.52, 0.18} {
		m.darkSteel.addBox(mskdsVec3{0, 0.28, z}, mskdsVec3{1.32, 0.14, 0.16})
	}

	for _, side := range []float64{-1, 1} {
		cx := side * trackX
		xL := cx - trackW*0.5
		xR := cx + trackW*0.5

		// Heavy welded track frame & side rock guard.
		m.darkSteel.addBox(mskdsVec3{cx, 0.26, -0.15}, mskdsVec3{0.18, 0.20, 1.16})
		m.darkSteel.addBox(mskdsVec3{cx + side*0.11, 0.29, -0.15}, mskdsVec3{0.04, 0.14, 0.92})

		// Rear toothed drive sprocket.
		m.wheelRim.addCylinder(mskdsVec3{xL + 0.03, sprockY, rearZ}, mskdsVec3{xR - 0.03, sprockY, rearZ}, sprockR, sprockR, 18, true, true)
		m.darkSteel.addCylinder(mskdsVec3{cx - side*0.02, sprockY, rearZ}, mskdsVec3{cx + side*0.16, sprockY, rearZ}, 0.11, 0.095, 12, true, true)
		for t := 0; t < 12; t++ {
			ang := float64(t) * 2.0 * math.Pi / 12.0
			ty := sprockY + math.Sin(ang)*(sprockR+0.015)
			tz := rearZ + math.Cos(ang)*(sprockR+0.015)
			m.darkSteel.addOrientedBox(mskdsVec3{cx, ty, tz}, mskdsVec3{trackW * 0.55, 0.03, 0.04}, 0, ang, 0)
		}

		// Front tension idler wheel.
		m.wheelRim.addCylinder(mskdsVec3{xL + 0.03, idlerY, frontZ}, mskdsVec3{xR - 0.03, idlerY, frontZ}, idlerR, idlerR, 18, true, true)
		m.darkSteel.addCylinder(mskdsVec3{cx - side*0.02, idlerY, frontZ}, mskdsVec3{cx + side*0.14, idlerY, frontZ}, 0.075, 0.075, 10, true, true)

		// 4 bottom bogie rollers & 1 upper carrier roller.
		for _, rz := range []float64{-0.48, -0.22, 0.02, 0.24} {
			m.wheelRim.addCylinder(mskdsVec3{xL + 0.04, 0.14, rz}, mskdsVec3{xR - 0.04, 0.14, rz}, 0.085, 0.085, 12, true, true)
		}
		m.wheelRim.addCylinder(mskdsVec3{xL + 0.05, 0.49, -0.14}, mskdsVec3{xR - 0.05, 0.49, -0.14}, 0.07, 0.07, 12, true, true)

		// Continuous rubber crawler track belt loop.
		// Bottom flat run resting on y = 0.0.
		m.rubber.addBox(mskdsVec3{cx, beltT * 0.5, -0.15}, mskdsVec3{trackW, beltT, 1.24})
		// Top run sloping slightly from rear sprocket to front idler.
		m.rubber.addBeamFixedX(mskdsVec3{cx, sprockY + sprockR + 0.02, rearZ}, mskdsVec3{cx, idlerY + idlerR + 0.03, frontZ}, trackW, beltT)
		// Rear curved wrap around drive sprocket.
		const wrapSegs = 8
		for i := 0; i < wrapSegs; i++ {
			a0 := math.Pi*0.5 + float64(i)*math.Pi/float64(wrapSegs)
			a1 := math.Pi*0.5 + float64(i+1)*math.Pi/float64(wrapSegs)
			r := sprockR + beltT*0.5
			p0 := mskdsVec3{cx, sprockY + math.Sin(a0)*r, rearZ + math.Cos(a0)*r}
			p1 := mskdsVec3{cx, sprockY + math.Sin(a1)*r, rearZ + math.Cos(a1)*r}
			// Clamp bottom of wrap to >= beltT*0.5 so track rests flat on y=0.
			if p0.y < beltT*0.5 {
				p0.y = beltT * 0.5
			}
			if p1.y < beltT*0.5 {
				p1.y = beltT * 0.5
			}
			m.rubber.addBeamFixedX(p0, p1, trackW, beltT)
		}
		// Front curved wrap around tension idler.
		for i := 0; i < wrapSegs; i++ {
			a0 := -math.Pi*0.5 + float64(i)*math.Pi/float64(wrapSegs)
			a1 := -math.Pi*0.5 + float64(i+1)*math.Pi/float64(wrapSegs)
			r := idlerR + beltT*0.5
			p0 := mskdsVec3{cx, idlerY + math.Sin(a0)*r, frontZ + math.Cos(a0)*r}
			p1 := mskdsVec3{cx, idlerY + math.Sin(a1)*r, frontZ + math.Cos(a1)*r}
			if p0.y < beltT*0.5 {
				p0.y = beltT * 0.5
			}
			if p1.y < beltT*0.5 {
				p1.y = beltT * 0.5
			}
			m.rubber.addBeamFixedX(p0, p1, trackW, beltT)
		}

		// Molded rubber grouser tread bars along top and bottom track runs.
		treadOffset := rng.rangeF(0, 0.04)
		for gz := -0.72 + treadOffset; gz <= 0.44; gz += 0.13 {
			// Bottom grouser (flush with y = 0.0..0.025).
			m.rubber.addBox(mskdsVec3{cx, 0.012, gz}, mskdsVec3{trackW + 0.01, 0.024, 0.045})
			// Top grouser following the top slope.
			frac := (gz - rearZ) / (frontZ - rearZ)
			ty := (sprockY + sprockR + 0.055) + frac*((idlerY+idlerR+0.065)-(sprockY+sprockR+0.055))
			m.rubber.addBox(mskdsVec3{cx, ty, gz}, mskdsVec3{trackW + 0.01, 0.024, 0.045})
		}
	}
}

func mskdsBuildROPSCabAndInterior(m *mskdsMats, opts mskdsOptions) {
	// Cab floor deck and inner side footwells.
	m.darkSteel.addBox(mskdsVec3{0, 0.66, 0.06}, mskdsVec3{0.88, 0.06, 0.92})
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addBox(mskdsVec3{side * 0.43, 0.86, 0.06}, mskdsVec3{0.05, 0.36, 0.88})
	}

	// 4 sturdy ROPS structural roll-cage posts.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.43
		// Rear vertical ROPS post.
		m.darkSteel.addBeam(mskdsVec3{sx, 0.72, -0.38}, mskdsVec3{sx, 1.94, -0.38}, 0.065, 0.065)
		// Front sloped A-pillar post.
		m.darkSteel.addBeam(mskdsVec3{sx, 0.72, 0.48}, mskdsVec3{sx, 1.94, 0.30}, 0.062, 0.062)
		// Upper longitudinal roof rail.
		m.darkSteel.addBeam(mskdsVec3{sx, 1.94, -0.40}, mskdsVec3{sx, 1.94, 0.34}, 0.065, 0.065)
		// Mid side beltline rail.
		m.darkSteel.addBeam(mskdsVec3{sx, 1.08, -0.38}, mskdsVec3{sx, 1.08, 0.42}, 0.045, 0.045)

		// Side protective ROPS wire mesh safety screen (vertical & horizontal grid bars).
		for i := 0; i < 6; i++ {
			t := float64(i+1) / 7.0
			zBot := -0.36 + t*(0.40-(-0.36))
			zTop := -0.36 + t*(0.28-(-0.36))
			m.darkSteel.addBeam(mskdsVec3{sx, 1.10, zBot}, mskdsVec3{sx, 1.90, zTop}, 0.012, 0.012)
		}
		for j := 0; j < 6; j++ {
			t := float64(j+1) / 7.0
			y := 1.10 + t*(1.90-1.10)
			zFront := 0.42 + t*(0.30-0.42)
			m.darkSteel.addBeam(mskdsVec3{sx, y, -0.36}, mskdsVec3{sx, y, zFront}, 0.012, 0.012)
		}
	}

	// Front & rear ROPS roof crossbeams and canopy top plate.
	m.darkSteel.addBeam(mskdsVec3{-0.46, 1.94, -0.38}, mskdsVec3{0.46, 1.94, -0.38}, 0.065, 0.065)
	m.darkSteel.addBeam(mskdsVec3{-0.46, 1.94, 0.31}, mskdsVec3{0.46, 1.94, 0.31}, 0.065, 0.065)
	m.body.addBox(mskdsVec3{0, 1.97, -0.04}, mskdsVec3{0.94, 0.05, 0.78})
	// Overhead FOPS skylight protective grille bars.
	m.cabGlass.addBox(mskdsVec3{0, 1.95, 0.02}, mskdsVec3{0.62, 0.02, 0.42})
	for i := -2; i <= 2; i++ {
		m.darkSteel.addBox(mskdsVec3{float64(i) * 0.13, 2.00, 0.02}, mskdsVec3{0.018, 0.018, 0.46})
	}

	// Rear cab tinted glass window & frame.
	m.cabGlass.addBox(mskdsVec3{0, 1.54, -0.39}, mskdsVec3{0.76, 0.64, 0.02})
	m.darkSteel.addBox(mskdsVec3{0, 1.20, -0.38}, mskdsVec3{0.84, 0.05, 0.05})

	// Operator suspension bucket seat inside cab.
	m.darkSteel.addBox(mskdsVec3{0, 0.78, -0.14}, mskdsVec3{0.34, 0.20, 0.34})
	m.rubber.addBox(mskdsVec3{0, 0.92, -0.10}, mskdsVec3{0.44, 0.10, 0.42})
	m.rubber.addOrientedBox(mskdsVec3{0, 1.24, -0.26}, mskdsVec3{0.42, 0.56, 0.10}, 0, -0.18, 0)
	// Side seat bolsters.
	for _, side := range []float64{-1, 1} {
		m.rubber.addOrientedBox(mskdsVec3{side * 0.21, 1.18, -0.22}, mskdsVec3{0.06, 0.42, 0.14}, 0, -0.18, 0)
	}

	// Overhead padded operator lap safety restraint bar.
	m.darkSteel.addBeam(mskdsVec3{-0.39, 1.54, -0.26}, mskdsVec3{-0.36, 1.18, 0.14}, 0.028, 0.028)
	m.darkSteel.addBeam(mskdsVec3{0.39, 1.54, -0.26}, mskdsVec3{0.36, 1.18, 0.14}, 0.028, 0.028)
	m.rubber.addCylinder(mskdsVec3{-0.36, 1.18, 0.14}, mskdsVec3{0.36, 1.18, 0.14}, 0.026, 0.026, 10, true, true)

	// Twin operator joystick steering/hydraulic control levers + foot pedals.
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addBox(mskdsVec3{side * 0.28, 0.84, 0.12}, mskdsVec3{0.12, 0.26, 0.16})
		m.chrome.addCylinder(
			mskdsVec3{side * 0.28, 0.96, 0.12},
			mskdsVec3{side * 0.24, 1.24, 0.16},
			0.012, 0.012, 8, true, true,
		)
		m.rubber.addCylinder(
			mskdsVec3{side * 0.24, 1.22, 0.16},
			mskdsVec3{side * 0.23, 1.32, 0.17},
			0.022, 0.024, 10, true, true,
		)
		// Foot pedals.
		m.darkSteel.addOrientedBox(mskdsVec3{side * 0.18, 0.72, 0.36}, mskdsVec3{0.11, 0.03, 0.20}, 0, -0.35, 0)
	}

	// Overhead front instrument gauge pods.
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addOrientedBox(mskdsVec3{side * 0.30, 1.84, 0.24}, mskdsVec3{0.18, 0.10, 0.12}, 0, 0.35, 0)
	}

	// Front roof-mounted twin LED work lamps.
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addOrientedBox(mskdsVec3{side * 0.34, 1.92, 0.36}, mskdsVec3{0.14, 0.09, 0.08}, 0, 0.18, 0)
		m.workLamp.addOrientedBox(mskdsVec3{side * 0.34, 1.91, 0.405}, mskdsVec3{0.11, 0.065, 0.02}, 0, 0.18, 0)
	}

	// Roof-mounted amber rotating strobe beacon with base and protective ring.
	m.darkSteel.addCylinder(mskdsVec3{0, 1.99, -0.26}, mskdsVec3{0, 2.04, -0.26}, 0.065, 0.058, 14, true, true)
	m.beacon.addCylinder(mskdsVec3{0, 2.04, -0.26}, mskdsVec3{0, 2.13, -0.26}, 0.052, 0.044, 14, true, true)
	m.beacon.addSphere(mskdsVec3{0, 2.13, -0.26}, 0.044, 6, 14)

	// Extra heavy-duty front demolition rock-guard mesh door for breaker style.
	if opts.Style == "breaker" {
		// Perimeter frame spanning front A-pillars.
		m.darkSteel.addBeam(mskdsVec3{-0.41, 0.88, 0.47}, mskdsVec3{0.41, 0.88, 0.47}, 0.036, 0.036)
		m.darkSteel.addBeam(mskdsVec3{-0.41, 1.88, 0.32}, mskdsVec3{0.41, 1.88, 0.32}, 0.036, 0.036)
		m.darkSteel.addBeam(mskdsVec3{-0.41, 0.88, 0.47}, mskdsVec3{-0.41, 1.88, 0.32}, 0.036, 0.036)
		m.darkSteel.addBeam(mskdsVec3{0.41, 0.88, 0.47}, mskdsVec3{0.41, 1.88, 0.32}, 0.036, 0.036)
		// Protective polycarbonate glazing + steel rock-guard grille bars.
		m.cabGlass.addOrientedBox(mskdsVec3{0, 1.38, 0.385}, mskdsVec3{0.76, 0.94, 0.015}, 0, -0.15, 0)
		for i := -4; i <= 4; i++ {
			x := float64(i) * 0.088
			m.darkSteel.addBeam(mskdsVec3{x, 0.89, 0.475}, mskdsVec3{x, 1.87, 0.325}, 0.014, 0.014)
		}
		for j := 1; j <= 6; j++ {
			t := float64(j) / 7.0
			y := 0.88 + t*(1.88-0.88)
			z := 0.475 + t*(0.325-0.475)
			m.darkSteel.addBeam(mskdsVec3{-0.40, y, z}, mskdsVec3{0.40, y, z}, 0.014, 0.014)
		}
	}
}

// mskdsBuildLiftArmsAndCoupler constructs the twin side-pivoting loader boom
// arms, hydraulic lift & tilt cylinders, auxiliary hydraulic hoses, and the
// universal quick-attach plate, returning the world-space attachment mount point.
func mskdsBuildLiftArmsAndCoupler(m *mskdsMats, opts mskdsOptions) mskdsVec3 {
	pivotY := 1.36
	pivotZ := -0.82
	// Maximum upward boom swing is 64 degrees (1.12 rad) for full dump height.
	liftAngle := opts.Lift * 1.12

	// Canonical rest-pose boom geometry (lift = 0):
	// Rear pivot -> upper elbow -> lower front quick-attach wrist.
	restElbow := mskdsVec3{0, 1.18, 0.42}
	restWrist := mskdsVec3{0, 0.28, 0.86}
	restLiftLug := mskdsVec3{0, 1.24, 0.02}
	restTorqueTube := mskdsVec3{0, 0.56, 0.72}

	rot := func(p mskdsVec3) mskdsVec3 {
		return mskdsRotatePitchAround(p, mskdsVec3{p.x, pivotY, pivotZ}, liftAngle)
	}

	elbowC := rot(restElbow)
	wristC := rot(restWrist)
	torqueC := rot(restTorqueTube)

	for _, side := range []float64{-1, 1} {
		armX := side * 0.58
		pPivot := mskdsVec3{armX, pivotY, pivotZ}
		pElbow := mskdsVec3{armX, elbowC.y, elbowC.z}
		pWrist := mskdsVec3{armX, wristC.y, wristC.z}
		pLug := rot(mskdsVec3{armX - side*0.03, restLiftLug.y, restLiftLug.z})

		// Upper main boom section + lower front dog-leg arm section.
		m.body.addBeamFixedX(pPivot, pElbow, 0.10, 0.17)
		m.body.addBeamFixedX(pElbow, pWrist, 0.10, 0.15)
		// Gusset knee collar at elbow & wrist pivot boss.
		m.body.addCylinder(
			mskdsVec3{armX - 0.055, pElbow.y, pElbow.z},
			mskdsVec3{armX + 0.055, pElbow.y, pElbow.z},
			0.095, 0.095, 12, true, true,
		)
		m.darkSteel.addCylinder(
			mskdsVec3{armX - 0.07, pWrist.y, pWrist.z},
			mskdsVec3{armX + 0.07, pWrist.y, pWrist.z},
			0.065, 0.065, 12, true, true,
		)
		m.chrome.addCylinder(
			mskdsVec3{armX - 0.085, pWrist.y, pWrist.z},
			mskdsVec3{armX + 0.085, pWrist.y, pWrist.z},
			0.032, 0.032, 10, true, true,
		)

		// Main hydraulic lift cylinder (base anchored to lower chassis side -> boom lug).
		cylBase := mskdsVec3{side * 0.52, 0.62, -0.66}
		cylVec := pLug.sub(cylBase)
		cylLen := cylVec.len()
		cylDir := cylVec.norm()
		barrelEnd := cylBase.add(cylDir.scale(math.Min(0.68, cylLen*0.64)))

		m.darkSteel.addCylinder(cylBase, barrelEnd, 0.052, 0.052, 12, true, true)
		m.chrome.addCylinder(barrelEnd, pLug, 0.028, 0.028, 12, true, true)
		// Cylinder mounting clevis pins.
		m.chrome.addCylinder(
			mskdsVec3{cylBase.x - 0.05, cylBase.y, cylBase.z},
			mskdsVec3{cylBase.x + 0.05, cylBase.y, cylBase.z},
			0.022, 0.022, 8, true, true,
		)
		m.chrome.addCylinder(
			mskdsVec3{pLug.x - 0.05, pLug.y, pLug.z},
			mskdsVec3{pLug.x + 0.05, pLug.y, pLug.z},
			0.022, 0.022, 8, true, true,
		)
	}

	// Heavy front cross-torque tube tying left & right lift arms together.
	m.body.addCylinder(
		mskdsVec3{-0.56, torqueC.y, torqueC.z},
		mskdsVec3{0.56, torqueC.y, torqueC.z},
		0.065, 0.065, 14, true, true,
	)

	// Universal Quick-Attach (SSQA) coupler plate at wristC.
	// Parallel-lift linkage keeps the attachment face upright across lift range.
	attachCenter := mskdsVec3{0, wristC.y + 0.16, wristC.z + 0.08}
	m.darkSteel.addBox(attachCenter, mskdsVec3{1.14, 0.44, 0.075})
	// Quick-attach top bevel lip & twin vertical locking lever handles.
	m.darkSteel.addBox(mskdsVec3{0, attachCenter.y + 0.21, attachCenter.z + 0.03}, mskdsVec3{1.16, 0.05, 0.06})
	for _, side := range []float64{-1, 1} {
		m.accent.addBeam(
			mskdsVec3{side * 0.28, attachCenter.y + 0.06, attachCenter.z - 0.04},
			mskdsVec3{side * 0.34, attachCenter.y + 0.28, attachCenter.z - 0.06},
			0.032, 0.028,
		)
		// Twin hydraulic tilt cylinders from torque tube to upper coupler brackets.
		tiltBase := mskdsVec3{side * 0.30, torqueC.y, torqueC.z + 0.04}
		tiltTop := mskdsVec3{side * 0.30, attachCenter.y + 0.16, attachCenter.z - 0.04}
		tVec := tiltTop.sub(tiltBase)
		tDir := tVec.norm()
		tMid := tiltBase.add(tDir.scale(tVec.len() * 0.56))
		m.darkSteel.addCylinder(tiltBase, tMid, 0.042, 0.042, 12, true, true)
		m.chrome.addCylinder(tMid, tiltTop, 0.024, 0.024, 10, true, true)
	}

	// Auxiliary hydraulic lines along the left lift arm to quick-disconnect couplers.
	m.rubber.addPipeCurve([]mskdsVec3{
		{-0.51, pivotY - 0.06, pivotZ + 0.15},
		{-0.51, elbowC.y + 0.09, elbowC.z - 0.04},
		{-0.51, wristC.y + 0.14, wristC.z - 0.04},
	}, 0.016, 8)
	m.chrome.addCylinder(
		mskdsVec3{-0.51, wristC.y + 0.14, wristC.z - 0.04},
		mskdsVec3{-0.51, wristC.y + 0.14, wristC.z + 0.06},
		0.022, 0.022, 8, true, true,
	)

	return mskdsVec3{0, wristC.y, wristC.z + 0.12}
}

// mskdsBuildBucketAttachment constructs a wide heavy-duty toothed dirt scoop bucket.
func mskdsBuildBucketAttachment(m *mskdsMats, mount mskdsVec3) {
	const (
		bucketW = 1.74
		bucketD = 0.78
		bucketH = 0.56
		wallT   = 0.035
	)
	baseY := mount.y - 0.24
	if baseY < 0.015 {
		baseY = 0.015
	}
	backZ := mount.z

	// Flat reinforced bottom floor plate.
	m.darkSteel.addBox(mskdsVec3{0, baseY + wallT*0.5, backZ + bucketD*0.5}, mskdsVec3{bucketW, wallT, bucketD})

	// Sloped back wall + upper spill-guard lip.
	m.darkSteel.addConvexPrismX([][2]float64{
		{baseY, backZ},
		{baseY, backZ + 0.12},
		{baseY + bucketH, backZ + 0.06},
		{baseY + bucketH, backZ - 0.02},
	}, -bucketW*0.5, bucketW*0.5)
	// Top angled spill guard lip.
	m.darkSteel.addOrientedBox(mskdsVec3{0, baseY + bucketH + 0.03, backZ + 0.08}, mskdsVec3{bucketW, 0.035, 0.14}, 0, -0.25, 0)
	// Rear horizontal reinforcement stiffener ribs.
	m.darkSteel.addBox(mskdsVec3{0, baseY + 0.24, backZ - 0.01}, mskdsVec3{bucketW - 0.08, 0.06, 0.05})

	// Left and right contoured side cheek plates with bolt-on side cutters.
	for _, side := range []float64{-1, 1} {
		x0 := side*(bucketW*0.5) - wallT*0.5
		x1 := side*(bucketW*0.5) + wallT*0.5
		m.darkSteel.addConvexPrismX([][2]float64{
			{baseY, backZ},
			{baseY, backZ + bucketD},
			{baseY + 0.14, backZ + bucketD},
			{baseY + bucketH, backZ + 0.18},
			{baseY + bucketH, backZ},
		}, x0, x1)
		// Accent wear stripe on outer cheek.
		m.accent.addBox(mskdsVec3{side * (bucketW*0.5 + 0.022), baseY + 0.26, backZ + 0.22}, mskdsVec3{0.015, 0.12, 0.34})
	}

	// Front bolted cutting edge blade + 6 forged digging teeth.
	m.darkSteel.addBox(mskdsVec3{0, baseY + 0.022, backZ + bucketD + 0.03}, mskdsVec3{bucketW + 0.02, 0.03, 0.08})
	const numTeeth = 6
	for i := 0; i < numTeeth; i++ {
		tx := -bucketW*0.42 + float64(i)*(bucketW*0.84)/float64(numTeeth-1)
		// Tooth shank collar.
		m.darkSteel.addBox(mskdsVec3{tx, baseY + 0.032, backZ + bucketD + 0.05}, mskdsVec3{0.065, 0.055, 0.10})
		// Tapered forged steel digging tooth point.
		m.chrome.addConvexPrismX([][2]float64{
			{baseY + 0.005, backZ + bucketD + 0.08},
			{baseY + 0.012, backZ + bucketD + 0.21},
			{baseY + 0.056, backZ + bucketD + 0.08},
		}, tx-0.026, tx+0.026)
	}
}

// mskdsBuildPalletForksAttachment constructs a heavy pallet-fork carriage,
// tall slotted headache guard backrest, and twin forged steel tapered fork tines.
func mskdsBuildPalletForksAttachment(m *mskdsMats, mount mskdsVec3) {
	const (
		carriageW = 1.24
		carriageH = 0.50
		forkLen   = 1.04
		forkW     = 0.105
		forkThick = 0.042
	)
	baseY := mount.y - 0.22
	if baseY < 0.02 {
		baseY = 0.02
	}
	backZ := mount.z

	// Heavy top & bottom ITA carriage rail bars and side frames.
	m.darkSteel.addBox(mskdsVec3{0, baseY + 0.08, backZ + 0.04}, mskdsVec3{carriageW, 0.09, 0.07})
	m.darkSteel.addBox(mskdsVec3{0, baseY + carriageH - 0.04, backZ + 0.04}, mskdsVec3{carriageW, 0.09, 0.07})
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addBox(mskdsVec3{side * (carriageW*0.5 - 0.04), baseY + carriageH*0.5, backZ + 0.04}, mskdsVec3{0.08, carriageH, 0.07})
	}

	// Tall slotted brick/headache load backrest guard above the carriage.
	guardTopY := baseY + carriageH + 0.48
	m.darkSteel.addBox(mskdsVec3{0, guardTopY, backZ + 0.04}, mskdsVec3{carriageW, 0.055, 0.055})
	m.accent.addBox(mskdsVec3{0, guardTopY, backZ + 0.072}, mskdsVec3{carriageW * 0.86, 0.03, 0.012})
	for i := -4; i <= 4; i++ {
		sx := float64(i) * (carriageW * 0.115)
		m.darkSteel.addBox(mskdsVec3{sx, baseY + carriageH + 0.24, backZ + 0.04}, mskdsVec3{0.032, 0.48, 0.036})
	}

	// Twin forged L-shaped steel pallet fork tines with tapered tips.
	for _, side := range []float64{-1, 1} {
		fx := side * 0.34
		// Vertical fork shank hooked onto top and bottom carriage rails.
		m.darkSteel.addBox(mskdsVec3{fx, baseY + carriageH*0.5, backZ + 0.095}, mskdsVec3{forkW, carriageH + 0.02, 0.048})
		// Upper rail locking hook & chrome spring latch pin.
		m.darkSteel.addBox(mskdsVec3{fx, baseY + carriageH + 0.01, backZ + 0.055}, mskdsVec3{forkW, 0.05, 0.08})
		m.chrome.addCylinder(
			mskdsVec3{fx, baseY + carriageH + 0.02, backZ + 0.06},
			mskdsVec3{fx, baseY + carriageH + 0.09, backZ + 0.06},
			0.014, 0.014, 8, true, true,
		)
		// Horizontal forged fork blade tapering smoothly toward the front tip.
		m.darkSteel.addConvexPrismX([][2]float64{
			{baseY, backZ + 0.075},
			{baseY, backZ + 0.075 + forkLen},
			{baseY + 0.014, backZ + 0.075 + forkLen},
			{baseY + forkThick, backZ + 0.075 + forkLen*0.35},
			{baseY + forkThick + 0.012, backZ + 0.075},
		}, fx-forkW*0.5, fx+forkW*0.5)
	}
}

// mskdsBuildBreakerAttachment constructs a vertical hydraulic rock-breaker /
// jackhammer attachment with acoustic housing, nitrogen accumulator, hoses,
// and tapered chrome moil-point chisel.
func mskdsBuildBreakerAttachment(m *mskdsMats, mount mskdsVec3) {
	baseY := mount.y + 0.16
	backZ := mount.z
	headZ := backZ + 0.34

	// Heavy angled mounting adapter frame bolted to quick-attach coupler.
	m.darkSteel.addBox(mskdsVec3{0, baseY, backZ + 0.05}, mskdsVec3{0.72, 0.44, 0.08})
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addConvexPrismX([][2]float64{
			{baseY - 0.18, backZ + 0.08},
			{baseY - 0.14, headZ + 0.14},
			{baseY + 0.22, headZ + 0.14},
			{baseY + 0.22, backZ + 0.08},
		}, side*0.24-0.025, side*0.24+0.025)
	}

	// Vertical silenced hydraulic breaker box housing.
	housingBottomY := baseY - 0.28
	if housingBottomY < 0.42 {
		housingBottomY = 0.42
	}
	housingH := 0.94
	housingCenterY := housingBottomY + housingH*0.5

	m.accent.addBox(mskdsVec3{0, housingCenterY, headZ}, mskdsVec3{0.36, housingH, 0.38})
	// Heavy dark-steel front & rear wear armor plates and top head cap.
	m.darkSteel.addBox(mskdsVec3{0, housingCenterY, headZ + 0.195}, mskdsVec3{0.32, housingH - 0.06, 0.03})
	m.darkSteel.addBox(mskdsVec3{0, housingCenterY, headZ - 0.195}, mskdsVec3{0.32, housingH - 0.06, 0.03})
	m.darkSteel.addBox(mskdsVec3{0, housingBottomY + housingH + 0.04, headZ}, mskdsVec3{0.40, 0.08, 0.42})

	// Side through-bolt tie rods & service access plates.
	for _, side := range []float64{-1, 1} {
		m.darkSteel.addBox(mskdsVec3{side * 0.19, housingCenterY, headZ}, mskdsVec3{0.025, 0.56, 0.26})
		for _, by := range []float64{-0.32, 0.0, 0.32} {
			m.chrome.addCylinder(
				mskdsVec3{side * 0.18, housingCenterY + by, headZ + 0.10},
				mskdsVec3{side * 0.225, housingCenterY + by, headZ + 0.10},
				0.02, 0.02, 6, true, true,
			)
			m.chrome.addCylinder(
				mskdsVec3{side * 0.18, housingCenterY + by, headZ - 0.10},
				mskdsVec3{side * 0.225, housingCenterY + by, headZ - 0.10},
				0.02, 0.02, 6, true, true,
			)
		}
	}

	// Cylindrical side nitrogen gas accumulator dome.
	m.darkSteel.addCylinder(
		mskdsVec3{0.18, housingBottomY + housingH*0.72, headZ - 0.02},
		mskdsVec3{0.29, housingBottomY + housingH*0.72, headZ - 0.02},
		0.095, 0.085, 14, true, true,
	)

	// Twin looped high-pressure hydraulic supply hoses from breaker head to left arm.
	for idx, dz := range []float64{-0.05, 0.05} {
		m.rubber.addPipeCurve([]mskdsVec3{
			{-0.18, housingBottomY + housingH*0.68, headZ + dz},
			{-0.36, housingBottomY + housingH*0.78 + float64(idx)*0.05, headZ - 0.08 + dz},
			{-0.48, mount.y + 0.22, mount.z - 0.02 + dz},
		}, 0.018, 8)
	}

	// Lower hardened steel tool bushing collar & retainer pin.
	m.darkSteel.addCylinder(
		mskdsVec3{0, housingBottomY - 0.10, headZ},
		mskdsVec3{0, housingBottomY + 0.02, headZ},
		0.11, 0.13, 14, true, true,
	)

	// Gleaming chrome moil-point demolition chisel extending downward.
	chiselTopY := housingBottomY - 0.08
	chiselMidY := housingBottomY - 0.30
	chiselTipY := housingBottomY - 0.40
	if chiselTipY < 0.02 {
		shift := 0.02 - chiselTipY
		chiselTipY += shift
		chiselMidY += shift
	}
	m.chrome.addCylinder(
		mskdsVec3{0, chiselMidY, headZ},
		mskdsVec3{0, chiselTopY, headZ},
		0.052, 0.055, 14, true, true,
	)
	m.chrome.addCylinder(
		mskdsVec3{0, chiselTipY, headZ},
		mskdsVec3{0, chiselMidY, headZ},
		0.008, 0.052, 14, true, false,
	)
}

// ---------------------------------------------------------------------------
// Scaling, Grounding, Materials & GLB Export
// ---------------------------------------------------------------------------

func mskdsScaleAndGround(m *mskdsMats, opts mskdsOptions) {
	sx := opts.Width / mskdsDefaultWidth
	sy := opts.Height / mskdsDefaultHeight
	sz := opts.Depth / mskdsDefaultDepth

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

func mskdsPalette(style string) (body, accent, wheelRim math3d.Vec4) {
	switch style {
	case "tracked":
		// Caterpillar construction yellow & dark safety charcoal accent.
		return math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.06, W: 1.0},
			math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.17, W: 1.0},
			math3d.Vec4{X: 0.85, Y: 0.64, Z: 0.08, W: 1.0}
	case "breaker":
		// Industrial demolition safety orange & dark slate trim.
		return math3d.Vec4{X: 0.88, Y: 0.34, Z: 0.06, W: 1.0},
			math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.08, W: 1.0},
			math3d.Vec4{X: 0.28, Y: 0.29, Z: 0.31, W: 1.0}
	default:
		// Iconic Bobcat crisp off-white body with safety-orange trim & orange rims.
		return math3d.Vec4{X: 0.90, Y: 0.90, Z: 0.88, W: 1.0},
			math3d.Vec4{X: 0.90, Y: 0.28, Z: 0.05, W: 1.0},
			math3d.Vec4{X: 0.88, Y: 0.27, Z: 0.05, W: 1.0}
	}
}

func mskdsBuildScene(opts mskdsOptions) (*scenemodel.Built, mskdsReport, error) {
	mats := mskdsNewMats()
	rng := mskdsNewRNG(opts.Seed)

	mskdsBuildChassisAndEngine(mats, opts, rng)

	switch opts.Style {
	case "bucket":
		mskdsBuildFourWheels(mats, rng)
		mskdsBuildROPSCabAndInterior(mats, opts)
		mount := mskdsBuildLiftArmsAndCoupler(mats, opts)
		mskdsBuildBucketAttachment(mats, mount)
	case "tracked":
		mskdsBuildRubberTracks(mats, rng)
		mskdsBuildROPSCabAndInterior(mats, opts)
		mount := mskdsBuildLiftArmsAndCoupler(mats, opts)
		mskdsBuildPalletForksAttachment(mats, mount)
	case "breaker":
		mskdsBuildFourWheels(mats, rng)
		mskdsBuildROPSCabAndInterior(mats, opts)
		mount := mskdsBuildLiftArmsAndCoupler(mats, opts)
		mskdsBuildBreakerAttachment(mats, mount)
	default:
		return nil, mskdsReport{}, fmt.Errorf("gen mesh skidsteer: unsupported style %q", opts.Style)
	}

	mskdsScaleAndGround(mats, opts)

	bodyCol, accentCol, rimCol := mskdsPalette(opts.Style)

	lampMat := scenemodel.Material{
		Name:      "skidsteer_work_lamp",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.86, W: 1.0},
		Metallic:  0.10,
		Roughness: 0.22,
	}
	beaconMat := scenemodel.Material{
		Name:      "skidsteer_beacon",
		BaseColor: math3d.Vec4{X: 0.65, Y: 0.34, Z: 0.04, W: 1.0},
		Metallic:  0.08,
		Roughness: 0.20,
	}
	if opts.Lit {
		lampMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.97, Z: 0.88, W: 1.0}
		lampMat.Emissive = math3d.Vec3{X: 0.98, Y: 0.94, Z: 0.80}
		beaconMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.06, W: 1.0}
		beaconMat.Emissive = math3d.Vec3{X: 1.0, Y: 0.54, Z: 0.04}
	}

	type matDef struct {
		sub *mskdsSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "skidsteer_body",
				BaseColor: bodyCol,
				Metallic:  0.22,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "skidsteer_accent",
				BaseColor: accentCol,
				Metallic:  0.20,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.darkSteel,
			mat: scenemodel.Material{
				Name:      "skidsteer_dark_steel",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Metallic:  0.76,
				Roughness: 0.46,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "skidsteer_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
				Metallic:  0.94,
				Roughness: 0.14,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "skidsteer_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.wheelRim,
			mat: scenemodel.Material{
				Name:      "skidsteer_wheel_rim",
				BaseColor: rimCol,
				Metallic:  0.48,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.cabGlass,
			mat: scenemodel.Material{
				Name:      "skidsteer_cab_glass",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.18, Z: 0.22, W: 1.0},
				Metallic:  0.15,
				Roughness: 0.12,
			},
		},
		{
			sub: mats.workLamp,
			mat: lampMat,
		},
		{
			sub: mats.beacon,
			mat: beaconMat,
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
				Indices:   authorwinding.FaceOutward(md.sub.positions, md.sub.normals, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "skidsteer_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mskdsReport{}, fmt.Errorf("gen mesh skidsteer: build scene graph: %w", err)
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

	rep := mskdsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lift:      opts.Lift,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mskdsCleanVec3(bMin),
		BoundsMax: mskdsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mskdsWriteGLB(outPath string, opts mskdsOptions) (mskdsReport, error) {
	built, rep, err := mskdsBuildScene(opts)
	if err != nil {
		return mskdsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mskdsReport{}, fmt.Errorf("gen mesh skidsteer: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mskdsReport{}, fmt.Errorf("gen mesh skidsteer: mkdir: %w", err)
	}
	if err := mskdsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mskdsReport{}, fmt.Errorf("gen mesh skidsteer: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mskdsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshskidsteer-*.tmp")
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
