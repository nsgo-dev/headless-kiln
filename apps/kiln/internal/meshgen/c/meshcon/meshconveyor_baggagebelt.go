package meshcon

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbgblDefaultStyle    = "carousel"
	mbgblDefaultLength   = 7.2
	mbgblDefaultWidth    = 3.2
	mbgblDefaultHeight   = 2.5
	mbgblDefaultLuggage  = 3
	mbgblMaxLuggage      = 6
	mbgblDefaultLit      = true
	mbgblDefaultMaterial = ""
	mbgblDefaultSeed     = int64(1)
)

// mbgblCommand builds the carousel, powered-roller and scifi-cargo styles of kiln gen mesh conveyor, the models kiln gen mesh baggagebelt made before it was merged into conveyor.
var mbgblCommand = &clikit.Command{
	Name:   "meshconveyor",
	Define: mbgblDefine,
}

type mbgblOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Luggage  int
	Lit      bool
	Material string
	Seed     int64
}

type mbgblReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Luggage   int        `json:"luggage"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mbgblResult struct {
	clikit.Result
	mbgblReport
}

func mbgblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		luggage  int
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbgblDefaultStyle, "conveyor `style`: carousel, factory, or scifi")
	fs.Float64Var(&length, "length", mbgblDefaultLength, "overall belt or carousel `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", mbgblDefaultWidth, "overall belt or carousel `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mbgblDefaultHeight, "overall assembly `height` including overhead gantry in meters (> 0)")
	fs.IntVar(&luggage, "crates", mbgblDefaultLuggage, "number of suitcases or cargo crates resting on the belt (0..6)")
	fs.BoolVar(&lit, "lit", mbgblDefaultLit, "enable overhead glowing carousel/status display and warning beacon")
	fs.StringVar(&material, "material", mbgblDefaultMaterial, "material `preset`: stainless, industrial, painted, or titanium (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbgblDefaultSeed, "deterministic PRNG `seed` for curtain strip and luggage variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh conveyor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh conveyor needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "carousel", "factory", "scifi":
		default:
			return clikit.Usagef("-style must be carousel, factory, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if luggage < 0 || luggage > mbgblMaxLuggage {
			return clikit.Usagef("-crates must be between 0 and %d, got %d", mbgblMaxLuggage, luggage)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" {
			switch material {
			case "stainless", "industrial", "painted", "titanium":
			default:
				return clikit.Usagef("-material must be stainless, industrial, painted, or titanium, got %q", material)
			}
		}

		opts := mbgblOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Luggage:  luggage,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mbgblWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbgblResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshconveyor"},
			mbgblReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2f, width=%.2f, height=%.2f, luggage=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Luggage, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mbgblRNG struct {
	state uint64
}

func mbgblNewRNG(seed int64) *mbgblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbgblRNG{state: s}
}

func (r *mbgblRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbgblRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mbgblRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mbgblVec3 struct {
	x, y, z float64
}

func (v mbgblVec3) add(o mbgblVec3) mbgblVec3 { return mbgblVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mbgblVec3) sub(o mbgblVec3) mbgblVec3 { return mbgblVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mbgblVec3) scale(s float64) mbgblVec3 { return mbgblVec3{v.x * s, v.y * s, v.z * s} }
func (v mbgblVec3) dot(o mbgblVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mbgblVec3) len() float64              { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mbgblVec3) cross(o mbgblVec3) mbgblVec3 {
	return mbgblVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mbgblVec3) norm() mbgblVec3 {
	l := v.len()
	if l < 1e-12 {
		return mbgblVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mbgblOrthoBasis(dir mbgblVec3) (mbgblVec3, mbgblVec3) {
	d := dir.norm()
	ref := mbgblVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mbgblVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mbgblRotateEuler(p mbgblVec3, yaw, pitch, roll float64) mbgblVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mbgblVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mbgblCleanVec3(v [3]float64) [3]float64 {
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

type mbgblSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbgblSubmesh) addVert(p, n mbgblVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mbgblSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbgblSubmesh) addQuad(p0, p1, p2, p3, n mbgblVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mbgblSubmesh) addBox(center, size mbgblVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mbgblSubmesh) addOrientedBox(center, size mbgblVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mbgblVec3
		n   mbgblVec3
		u   float64
		v   float64
	}
	faces := []face{
		{
			pts: [4]mbgblVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mbgblVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mbgblVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mbgblVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mbgblVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mbgblVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mbgblVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mbgblVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mbgblVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mbgblVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		{
			pts: [4]mbgblVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mbgblVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mbgblRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mbgblVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mbgblRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mbgblSubmesh) addBeam(p0, p1 mbgblVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mbgblOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mbgblVec3) [4]mbgblVec3 {
		return [4]mbgblVec3{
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

func (s *mbgblSubmesh) addCylinder(p0, p1 mbgblVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mbgblOrthoBasis(d)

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

func (s *mbgblSubmesh) addSphere(center mbgblVec3, radius float64, latSegs, lonSegs int) {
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
			n := mbgblVec3{sp * ct, cp, sp * st}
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

// mbgblStadiumPt represents a point on a 2D stadium (racetrack) loop in XZ.
type mbgblStadiumPt struct {
	x, z   float64 // point coordinates on centerline
	nx, nz float64 // outward unit normal in XZ
	tx, tz float64 // tangent unit vector (CCW in XZ)
	s      float64 // cumulative arc length
}

// mbgblSampleStadium samples a closed stadium loop with straight half-length halfStraight
// along X and semicircular ends of radius radius, returning N+1 points (last closes to first).
func mbgblSampleStadium(halfStraight, radius float64, arcSegs, straightSegs int) []mbgblStadiumPt {
	pts := make([]mbgblStadiumPt, 0, 2*arcSegs+2*straightSegs+1)
	push := func(x, z, nx, nz, tx, tz float64) {
		s := 0.0
		if len(pts) > 0 {
			prev := pts[len(pts)-1]
			s = prev.s + math.Hypot(x-prev.x, z-prev.z)
		}
		pts = append(pts, mbgblStadiumPt{x: x, z: z, nx: nx, nz: nz, tx: tx, tz: tz, s: s})
	}

	// Front straight (+Z): x from -halfStraight to +halfStraight
	for i := 0; i < straightSegs; i++ {
		t := float64(i) / float64(straightSegs)
		x := -halfStraight + 2*halfStraight*t
		push(x, radius, 0, 1, 1, 0)
	}
	// Right semicircle (+X): angle from +pi/2 down to -pi/2
	for i := 0; i < arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := math.Pi*0.5 - math.Pi*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		push(halfStraight+radius*ca, radius*sa, ca, sa, sa, -ca)
	}
	// Back straight (-Z): x from +halfStraight to -halfStraight
	for i := 0; i < straightSegs; i++ {
		t := float64(i) / float64(straightSegs)
		x := halfStraight - 2*halfStraight*t
		push(x, -radius, 0, -1, -1, 0)
	}
	// Left semicircle (-X): angle from -pi/2 down to -3*pi/2
	for i := 0; i < arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := -math.Pi*0.5 - math.Pi*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		push(-halfStraight+radius*ca, radius*sa, ca, sa, sa, -ca)
	}
	// Close loop
	first := pts[0]
	push(first.x, first.z, first.nx, first.nz, first.tx, first.tz)
	return pts
}

// addStadiumRing extrudes a closed vertical or sloped band around a stadium path.
// rBot/yBot and rTop/yTop define the offset along the outward normal and elevation.
func (s *mbgblSubmesh) addStadiumRing(halfStraight, baseRadius, rBot, yBot, rTop, yTop float64, arcSegs, straightSegs int, outward bool) {
	pts := mbgblSampleStadium(halfStraight, baseRadius, arcSegs, straightSegs)
	dr := rTop - rBot
	dy := yTop - yBot
	segLen := math.Hypot(dr, dy)
	if segLen < 1e-6 {
		return
	}
	// Normal in (radial, Y) plane perpendicular to (dr, dy)
	nRad := dy / segLen
	nY := -dr / segLen
	if !outward {
		nRad = -nRad
		nY = -nY
	}

	for i := 0; i < len(pts)-1; i++ {
		a := pts[i]
		b := pts[i+1]
		p0 := mbgblVec3{a.x + a.nx*rBot, yBot, a.z + a.nz*rBot}
		p1 := mbgblVec3{b.x + b.nx*rBot, yBot, b.z + b.nz*rBot}
		p2 := mbgblVec3{b.x + b.nx*rTop, yTop, b.z + b.nz*rTop}
		p3 := mbgblVec3{a.x + a.nx*rTop, yTop, a.z + a.nz*rTop}

		midNx := 0.5 * (a.nx + b.nx)
		midNz := 0.5 * (a.nz + b.nz)
		n := mbgblVec3{midNx * nRad, nY, midNz * nRad}.norm()

		if outward {
			s.addQuad(p0, p1, p2, p3, n, a.s, 0, b.s, segLen)
		} else {
			s.addQuad(p1, p0, p3, p2, n, b.s, 0, a.s, segLen)
		}
	}
}

// addStadiumCap adds a flat horizontal cap filling the interior of a stadium loop at y.
func (s *mbgblSubmesh) addStadiumCap(halfStraight, radius, y float64, arcSegs, straightSegs int, topFace bool) {
	pts := mbgblSampleStadium(halfStraight, radius, arcSegs, straightSegs)
	n := mbgblVec3{0, 1, 0}
	if !topFace {
		n = mbgblVec3{0, -1, 0}
	}
	cIdx := s.addVert(mbgblVec3{0, y, 0}, n, 0.5, 0.5)
	ring := make([]uint32, len(pts))
	for i, p := range pts {
		ring[i] = s.addVert(mbgblVec3{p.x, y, p.z}, n, p.x*0.25+0.5, p.z*0.25+0.5)
	}
	for i := 0; i < len(pts)-1; i++ {
		if topFace {
			s.addTri(cIdx, ring[i], ring[i+1])
		} else {
			s.addTri(cIdx, ring[i+1], ring[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mbgblMats struct {
	frame      *mbgblSubmesh
	stainless  *mbgblSubmesh
	rubber     *mbgblSubmesh
	darkMetal  *mbgblSubmesh
	accent     *mbgblSubmesh
	luggage    *mbgblSubmesh
	luggageAlt *mbgblSubmesh
	display    *mbgblSubmesh
	beacon     *mbgblSubmesh
}

func mbgblNewMats() *mbgblMats {
	return &mbgblMats{
		frame:      &mbgblSubmesh{},
		stainless:  &mbgblSubmesh{},
		rubber:     &mbgblSubmesh{},
		darkMetal:  &mbgblSubmesh{},
		accent:     &mbgblSubmesh{},
		luggage:    &mbgblSubmesh{},
		luggageAlt: &mbgblSubmesh{},
		display:    &mbgblSubmesh{},
		beacon:     &mbgblSubmesh{},
	}
}

func (m *mbgblMats) all() []*mbgblSubmesh {
	return []*mbgblSubmesh{
		m.frame, m.stainless, m.rubber, m.darkMetal, m.accent,
		m.luggage, m.luggageAlt, m.display, m.beacon,
	}
}

// ---------------------------------------------------------------------------
// Shared Sub-Assemblies (Suitcases, Crates, Strip Curtains, Warning Beacons)
// ---------------------------------------------------------------------------

// mbgblAddBeacon builds a cylindrical rotating warning beacon with base collar,
// glowing dome, and protective stainless cage posts.
func mbgblAddBeacon(m *mbgblMats, base mbgblVec3, radius, height float64) {
	// Mounting base collar
	m.darkMetal.addCylinder(base, base.add(mbgblVec3{0, height * 0.28, 0}), radius*1.12, radius*1.04, 14, true, true)
	// Glowing amber lens cylinder + hemispherical cap
	lensBot := base.add(mbgblVec3{0, height * 0.28, 0})
	lensTop := base.add(mbgblVec3{0, height * 0.78, 0})
	m.beacon.addCylinder(lensBot, lensTop, radius*0.86, radius*0.82, 14, false, true)
	m.beacon.addSphere(lensTop, radius*0.80, 6, 12)
	// Protective stainless cage ring and 4 posts
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ox := math.Cos(ang) * radius * 1.04
		oz := math.Sin(ang) * radius * 1.04
		m.stainless.addCylinder(
			base.add(mbgblVec3{ox, height * 0.24, oz}),
			base.add(mbgblVec3{ox, height * 1.02, oz}),
			radius*0.08, radius*0.08, 6, true, true,
		)
	}
	m.stainless.addCylinder(
		base.add(mbgblVec3{0, height * 0.98, 0}),
		base.add(mbgblVec3{0, height * 1.06, 0}),
		radius*1.08, radius*1.08, 14, true, true,
	)
}

// mbgblAddStripCurtain hangs a row of flexible dark rubber PVC curtain strips
// spanning width spanZ at x = posX from topY down to botY.
func mbgblAddStripCurtain(m *mbgblMats, posX, centerZ, spanZ, topY, botY float64, strips int, rng *mbgblRNG) {
	if strips < 1 {
		return
	}
	// Top stainless mounting header rail
	m.stainless.addBox(mbgblVec3{posX, topY + 0.025, centerZ}, mbgblVec3{0.06, 0.05, spanZ + 0.06})
	stripW := spanZ / float64(strips)
	stripH := topY - botY
	if stripH < 0.05 {
		return
	}
	for i := 0; i < strips; i++ {
		z := centerZ - spanZ*0.5 + (float64(i)+0.5)*stripW
		// Slight PRNG sway in roll (tilt along X) so strips look flexible
		sway := rng.rangeF(-0.07, 0.07)
		// Stagger X slightly so adjacent strips overlap cleanly
		offX := 0.012
		if i%2 == 1 {
			offX = -0.012
		}
		center := mbgblVec3{posX + offX, botY + stripH*0.5, z}
		m.rubber.addOrientedBox(center, mbgblVec3{0.014, stripH, stripW * 0.94}, 0, 0, sway)
	}
}

// mbgblAddSuitcase places a detailed hardshell spinner suitcase or soft duffle bag
// resting on a local belt frame (center at bottom contact, rotated by yaw/pitch/roll).
func mbgblAddSuitcase(m *mbgblMats, pos mbgblVec3, yaw, pitch, roll float64, variant int, rng *mbgblRNG) {
	localToWorld := func(lp mbgblVec3) mbgblVec3 {
		return pos.add(mbgblRotateEuler(lp, yaw, pitch, roll))
	}
	addLocalBox := func(sub *mbgblSubmesh, lp, sz mbgblVec3) {
		sub.addOrientedBox(localToWorld(lp), sz, yaw, pitch, roll)
	}

	shell := m.luggage
	if variant%2 == 1 {
		shell = m.luggageAlt
	}

	switch variant % 3 {
	case 0:
		// Hardshell rolling spinner suitcase lying flat on belt
		l := rng.rangeF(0.62, 0.74)
		w := rng.rangeF(0.42, 0.50)
		h := rng.rangeF(0.24, 0.30)
		addLocalBox(shell, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l, h, w})
		// Center zipper seam band
		addLocalBox(m.darkMetal, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l + 0.012, 0.032, w + 0.012})
		// Molded ribs on top face
		for i := -1; i <= 1; i++ {
			addLocalBox(shell, mbgblVec3{float64(i) * l * 0.24, h + 0.008, 0}, mbgblVec3{0.04, 0.016, w * 0.86})
		}
		// Corner bumper guards
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				addLocalBox(m.rubber, mbgblVec3{sx * l * 0.48, h * 0.5, sz * w * 0.48}, mbgblVec3{0.055, h * 0.92, 0.055})
			}
		}
		// Telescoping handle housing + top carry handle + luggage tag
		addLocalBox(m.stainless, mbgblVec3{l * 0.52, h * 0.5, 0}, mbgblVec3{0.05, 0.04, w * 0.38})
		addLocalBox(m.rubber, mbgblVec3{0, h * 0.5, w * 0.52}, mbgblVec3{0.18, 0.035, 0.045})
		addLocalBox(m.accent, mbgblVec3{l * 0.54, h * 0.5, w * 0.24}, mbgblVec3{0.02, 0.02, 0.08})
	case 1:
		// Soft travel duffle / expedition bag with twin straps & side pockets
		l := rng.rangeF(0.58, 0.68)
		w := rng.rangeF(0.32, 0.38)
		h := rng.rangeF(0.28, 0.34)
		addLocalBox(shell, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l, h, w})
		// End pockets
		for _, sx := range []float64{-1, 1} {
			addLocalBox(shell, mbgblVec3{sx * (l*0.5 + 0.03), h * 0.46, 0}, mbgblVec3{0.06, h * 0.80, w * 0.84})
		}
		// Twin compression straps
		for _, sx := range []float64{-0.22, 0.22} {
			addLocalBox(m.accent, mbgblVec3{sx * l, h * 0.52, 0}, mbgblVec3{0.045, h + 0.02, w + 0.02})
		}
		// Top grab handle
		addLocalBox(m.rubber, mbgblVec3{0, h + 0.035, 0}, mbgblVec3{0.18, 0.03, 0.04})
	default:
		// Rigid travel trunk / equipment case with metal edge trim & latches
		l := rng.rangeF(0.66, 0.78)
		w := rng.rangeF(0.44, 0.52)
		h := rng.rangeF(0.30, 0.36)
		addLocalBox(shell, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l, h, w})
		// Stainless edge rails
		addLocalBox(m.stainless, mbgblVec3{0, h * 0.98, 0}, mbgblVec3{l + 0.015, 0.025, w + 0.015})
		addLocalBox(m.stainless, mbgblVec3{0, 0.02, 0}, mbgblVec3{l + 0.015, 0.025, w + 0.015})
		// Front latches
		for _, sx := range []float64{-0.28, 0.28} {
			addLocalBox(m.stainless, mbgblVec3{sx * l, h * 0.62, w*0.5 + 0.015}, mbgblVec3{0.055, 0.09, 0.025})
		}
		// Fragile / airline barcode sticker accent
		addLocalBox(m.accent, mbgblVec3{0, h + 0.012, 0}, mbgblVec3{0.18, 0.01, 0.10})
	}
}

// mbgblAddCargoCrate places a shipping crate, carton, or sci-fi containment pod
// resting flat at pos.y on a roller or magnetic conveyor belt.
func mbgblAddCargoCrate(m *mbgblMats, pos mbgblVec3, yaw float64, variant int, scifi bool, rng *mbgblRNG) {
	localToWorld := func(lp mbgblVec3) mbgblVec3 {
		return pos.add(mbgblRotateEuler(lp, yaw, 0, 0))
	}
	addLocalBox := func(sub *mbgblSubmesh, lp, sz mbgblVec3) {
		sub.addOrientedBox(localToWorld(lp), sz, yaw, 0, 0)
	}

	shell := m.luggage
	if variant%2 == 1 {
		shell = m.luggageAlt
	}

	if scifi {
		l := rng.rangeF(0.64, 0.80)
		w := rng.rangeF(0.52, 0.66)
		h := rng.rangeF(0.36, 0.48)
		// Armored bevelled containment crate
		addLocalBox(shell, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l, h, w})
		// Top armored lid & recessed locking ribs
		addLocalBox(m.darkMetal, mbgblVec3{0, h + 0.025, 0}, mbgblVec3{l * 0.90, 0.05, w * 0.90})
		for _, sx := range []float64{-0.30, 0.30} {
			addLocalBox(m.stainless, mbgblVec3{sx * l, h * 0.52, 0}, mbgblVec3{0.06, h + 0.04, w + 0.03})
		}
		// Corner impact bumpers
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				addLocalBox(m.rubber, mbgblVec3{sx * l * 0.49, h * 0.5, sz * w * 0.49}, mbgblVec3{0.07, h * 0.94, 0.07})
			}
		}
		// Status telemetry strip on front & back faces
		addLocalBox(m.display, mbgblVec3{0, h * 0.68, w*0.5 + 0.012}, mbgblVec3{l * 0.36, 0.04, 0.018})
		addLocalBox(m.display, mbgblVec3{0, h * 0.68, -w*0.5 - 0.012}, mbgblVec3{l * 0.36, 0.04, 0.018})
		return
	}

	// Factory style: industrial crates, taped shipping cartons, and logistics totes
	switch variant % 3 {
	case 0:
		// Slatted industrial shipping crate with perimeter frame
		l := rng.rangeF(0.62, 0.76)
		w := rng.rangeF(0.50, 0.62)
		h := rng.rangeF(0.40, 0.50)
		addLocalBox(shell, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l * 0.94, h * 0.94, w * 0.94})
		// Corner posts & top/bottom frame battens
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				addLocalBox(m.darkMetal, mbgblVec3{sx * l * 0.47, h * 0.5, sz * w * 0.47}, mbgblVec3{0.055, h, 0.055})
			}
		}
		addLocalBox(m.accent, mbgblVec3{0, h * 0.5, w*0.5 + 0.008}, mbgblVec3{0.20, 0.09, 0.012})
	case 1:
		// Corrugated parcel box with packing tape & shipping label
		l := rng.rangeF(0.54, 0.68)
		w := rng.rangeF(0.42, 0.52)
		h := rng.rangeF(0.32, 0.42)
		addLocalBox(shell, mbgblVec3{0, h * 0.5, 0}, mbgblVec3{l, h, w})
		// Center tape strip over top and sides
		addLocalBox(m.accent, mbgblVec3{0, h + 0.006, 0}, mbgblVec3{l + 0.01, 0.01, 0.07})
		addLocalBox(m.stainless, mbgblVec3{l * 0.22, h * 0.62, w*0.5 + 0.008}, mbgblVec3{0.14, 0.10, 0.01})
	default:
		// Molded logistics tote bin with hinged lid & side handles
		l := rng.rangeF(0.58, 0.66)
		w := rng.rangeF(0.40, 0.48)
		h := rng.rangeF(0.30, 0.36)
		addLocalBox(shell, mbgblVec3{0, h * 0.46, 0}, mbgblVec3{l, h * 0.88, w})
		addLocalBox(m.darkMetal, mbgblVec3{0, h * 0.94, 0}, mbgblVec3{l + 0.03, 0.045, w + 0.03})
		for _, sx := range []float64{-1, 1} {
			addLocalBox(m.stainless, mbgblVec3{sx * (l*0.5 + 0.018), h * 0.72, 0}, mbgblVec3{0.025, 0.06, 0.16})
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Airport Sloped-Slat Oval Baggage Claim Carousel
// ---------------------------------------------------------------------------

func mbgblBuildCarousel(m *mbgblMats, opts mbgblOptions, rng *mbgblRNG) {
	// Native proportions: ~7.2m long (X), ~3.2m wide (Z), ~2.5m high (Y).
	// Stadium parameters:
	halfStraight := 1.95
	outerR := 1.56
	innerR := 0.72
	arcSegs := 18
	straightSegs := 10

	// 1. Grounded recessed kick-plinth (y: 0.00 .. 0.12)
	m.darkMetal.addStadiumRing(halfStraight, outerR-0.08, 0, 0.0, 0, 0.12, arcSegs, straightSegs, true)
	m.darkMetal.addStadiumCap(halfStraight, outerR-0.08, 0.0, arcSegs, straightSegs, false)

	// 2. Angled brushed stainless outer bumper skirt (y: 0.12 .. 0.48)
	m.stainless.addStadiumRing(halfStraight, outerR-0.08, 0, 0.12, 0.08, 0.46, arcSegs, straightSegs, true)
	// Top lip of stainless bumper skirt
	m.stainless.addStadiumRing(halfStraight, outerR, 0.0, 0.46, -0.09, 0.50, arcSegs, straightSegs, true)
	// Protective dark rubber rub-rail band around outer perimeter
	m.rubber.addStadiumRing(halfStraight, outerR, 0.005, 0.40, 0.025, 0.46, arcSegs, straightSegs, true)

	// 3. Inner brushed stainless island wall & raised island deck (y: 0.0 .. 0.88)
	m.stainless.addStadiumRing(halfStraight, innerR, 0, 0.10, 0, 0.86, arcSegs, straightSegs, true)
	// Island top bevel & cap deck
	m.frame.addStadiumRing(halfStraight, innerR, 0.01, 0.86, -0.05, 0.90, arcSegs, straightSegs, true)
	m.frame.addStadiumCap(halfStraight, innerR-0.05, 0.90, arcSegs, straightSegs, true)
	// Stainless inspection hatches on top of island deck
	for _, hx := range []float64{-0.95, 0.95} {
		m.stainless.addBox(mbgblVec3{hx, 0.912, 0}, mbgblVec3{0.62, 0.024, 0.58})
		m.darkMetal.addBox(mbgblVec3{hx, 0.926, 0}, mbgblVec3{0.56, 0.008, 0.52})
	}

	// Under-slat support bed (sloped sheet metal pan from inner wall down to outer lip)
	m.darkMetal.addStadiumRing(halfStraight, innerR, 0.0, 0.72, outerR-innerR-0.06, 0.44, arcSegs, straightSegs, true)

	// 4. Overlapping Sloped Rubber Conveyor Slats around the entire oval perimeter
	trackR := 0.5 * (innerR + outerR - 0.06)
	slatRadialLen := (outerR - innerR) - 0.06
	slatSlope := math.Atan2(0.76-0.48, slatRadialLen) // downward slope outward
	trackPts := mbgblSampleStadium(halfStraight, trackR, 14, 9)
	slatCount := len(trackPts) - 1
	for i := 0; i < slatCount; i++ {
		a := trackPts[i]
		b := trackPts[i+1]
		mx := 0.5 * (a.x + b.x)
		mz := 0.5 * (a.z + b.z)
		nx := 0.5 * (a.nx + b.nx)
		nz := 0.5 * (a.nz + b.nz)
		nl := math.Hypot(nx, nz)
		if nl > 1e-6 {
			nx /= nl
			nz /= nl
		}
		segW := math.Hypot(b.x-a.x, b.z-a.z)
		// Align local +Z with outward normal (nx, nz), so local +X is tangent
		// RotateEuler yaw rotates (0,0,1) -> (sin(yaw), 0, cos(yaw))
		yaw := math.Atan2(nx, nz)
		slatCenter := mbgblVec3{mx, 0.64, mz}
		// Overlapping rubber slat plate tilted outward (pitch = +slatSlope dips +Z downward? Let's verify:
		// RotateEuler pitch: y2 = y*cos(p) - z*sin(p), z2 = y*sin(p) + z*cos(p).
		// So for +Z to go DOWN (negative y2), we need +sin(pitch) > 0 => pitch = +slatSlope!)
		m.rubber.addOrientedBox(slatCenter, mbgblVec3{segW * 1.16, 0.042, slatRadialLen}, yaw, slatSlope, 0)
		// Raised rubber grip rib across the slat
		ribCenter := slatCenter.add(mbgblVec3{0, 0.024, 0})
		m.darkMetal.addOrientedBox(ribCenter, mbgblVec3{0.022, 0.016, slatRadialLen * 0.90}, yaw, slatSlope, 0)
	}

	// 5. Feed Chute Tunnel with Hanging Rubber Strip Curtain at the -X end
	tunnelX := -halfStraight - outerR*0.42
	tunnelLen := 1.48
	tunnelW := 1.46
	tunnelTopY := 1.62
	// Left & right tunnel walls resting on floor/carousel
	for _, sz := range []float64{-1, 1} {
		m.stainless.addBox(mbgblVec3{tunnelX, tunnelTopY * 0.5, sz * (tunnelW*0.5 + 0.06)}, mbgblVec3{tunnelLen, tunnelTopY, 0.12})
		// Accent bumper trim along tunnel sides
		m.accent.addBox(mbgblVec3{tunnelX, 0.56, sz * (tunnelW*0.5 + 0.13)}, mbgblVec3{tunnelLen * 0.94, 0.08, 0.025})
	}
	// Back bulkhead wall closing -X end of feed tunnel
	m.frame.addBox(mbgblVec3{tunnelX - tunnelLen*0.5 - 0.06, tunnelTopY * 0.5, 0}, mbgblVec3{0.12, tunnelTopY, tunnelW + 0.24})
	// Tunnel top roof hood with chamfered brow
	m.stainless.addBox(mbgblVec3{tunnelX, tunnelTopY + 0.06, 0}, mbgblVec3{tunnelLen + 0.14, 0.12, tunnelW + 0.26})
	m.frame.addBox(mbgblVec3{tunnelX + tunnelLen*0.5 + 0.04, tunnelTopY - 0.04, 0}, mbgblVec3{0.08, 0.22, tunnelW + 0.24})
	// Inclined stainless feed chute ramp inside the tunnel
	m.stainless.addOrientedBox(mbgblVec3{tunnelX - 0.10, 0.88, 0}, mbgblVec3{1.10, 0.06, tunnelW * 0.86}, 0, 0, -0.22)
	// Hanging dark rubber PVC curtain strips across the tunnel exit portal
	mbgblAddStripCurtain(m, tunnelX+tunnelLen*0.5-0.02, 0, tunnelW*0.92, tunnelTopY-0.14, 0.72, 10, rng)
	// Emergency stop button housing on the +Z side of tunnel
	m.accent.addBox(mbgblVec3{tunnelX + tunnelLen*0.36, 1.12, tunnelW*0.5 + 0.15}, mbgblVec3{0.16, 0.20, 0.06})
	m.beacon.addCylinder(
		mbgblVec3{tunnelX + tunnelLen*0.36, 1.14, tunnelW*0.5 + 0.18},
		mbgblVec3{tunnelX + tunnelLen*0.36, 1.14, tunnelW*0.5 + 0.23},
		0.036, 0.036, 10, true, true,
	)
	// Warning beacon mounted atop the feed tunnel roof
	mbgblAddBeacon(m, mbgblVec3{tunnelX + tunnelLen*0.26, tunnelTopY + 0.12, 0}, 0.095, 0.22)

	// 6. Overhead Glowing Carousel Number / Flight Information Monitor Gantry
	gantryX := 0.55
	postSpan := 1.04
	gantryTopY := 2.46
	// Twin stainless vertical support columns anchored to the inner island
	for _, sx := range []float64{-1, 1} {
		px := gantryX + sx*postSpan*0.5
		m.stainless.addCylinder(mbgblVec3{px, 0.88, 0}, mbgblVec3{px, gantryTopY - 0.06, 0}, 0.055, 0.055, 14, true, true)
		// Base flange collar on island deck
		m.darkMetal.addCylinder(mbgblVec3{px, 0.88, 0}, mbgblVec3{px, 0.96, 0}, 0.10, 0.085, 14, true, true)
	}
	// Top cross-beam
	m.stainless.addBox(mbgblVec3{gantryX, gantryTopY - 0.04, 0}, mbgblVec3{postSpan + 0.24, 0.08, 0.12})
	// Double-sided overhead flight monitor cabinet
	monW := 1.56
	monH := 0.64
	monD := 0.24
	monY := 2.04
	m.darkMetal.addBox(mbgblVec3{gantryX, monY, 0}, mbgblVec3{monW, monH, monD})
	// Stainless header trim band
	m.accent.addBox(mbgblVec3{gantryX, monY + monH*0.5 - 0.06, 0}, mbgblVec3{monW + 0.02, 0.11, monD + 0.02})
	// Glowing flight display screens on +Z and -Z faces
	for _, sz := range []float64{-1, 1} {
		m.display.addBox(mbgblVec3{gantryX, monY - 0.04, sz * (monD*0.5 + 0.012)}, mbgblVec3{monW - 0.14, monH - 0.20, 0.022})
	}
	// Secondary overhead warning beacon on top of gantry
	mbgblAddBeacon(m, mbgblVec3{gantryX, gantryTopY, 0}, 0.085, 0.18)

	// 7. Optional Luggage Suitcases resting on the sloped oval slats
	if opts.Luggage > 0 {
		// Deterministic positions distributed around the exposed oval belt (avoiding the tunnel mouth)
		slotFracs := []float64{0.10, 0.26, 0.42, 0.58, 0.74, 0.88}
		for i := 0; i < opts.Luggage && i < len(slotFracs); i++ {
			idx := int(math.Round(slotFracs[i] * float64(slatCount-1)))
			if idx < 0 {
				idx = 0
			}
			if idx >= slatCount {
				idx = slatCount - 1
			}
			pt := trackPts[idx]
			// Skip if too close to the -X feed tunnel interior
			if pt.x < -halfStraight-0.35 && math.Abs(pt.z) < 0.78 {
				idx = (idx + slatCount/3) % slatCount
				pt = trackPts[idx]
			}
			yaw := math.Atan2(pt.nx, pt.nz) + rng.rangeF(-0.18, 0.18)
			bagPos := mbgblVec3{pt.x, 0.67, pt.z}
			mbgblAddSuitcase(m, bagPos, yaw, slatSlope*0.88, 0, i, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Factory Modular Powered Roller Conveyor Line with Guide Rails
// ---------------------------------------------------------------------------

func mbgblBuildFactory(m *mbgblMats, opts mbgblOptions, rng *mbgblRNG) {
	// Native proportions: ~7.2m long (X), ~1.65m wide (Z), ~2.25m high (Y).
	bedLen := 7.0
	bedW := 1.18
	rollerY := 0.90
	rollerR := 0.045

	// 1. Modular H-Frame Steel Support Legs & Cross-Braces (grounded at y = 0)
	legXs := []float64{-3.15, -1.60, 0.0, 1.60, 3.15}
	halfLegZ := bedW*0.5 + 0.05
	for _, lx := range legXs {
		for _, sz := range []float64{-1, 1} {
			lz := sz * halfLegZ
			// Bolted floor footplate (y: 0 .. 0.03)
			m.darkMetal.addBox(mbgblVec3{lx, 0.015, lz}, mbgblVec3{0.20, 0.03, 0.20})
			// Vertical square steel leg column (y: 0.03 .. 0.82)
			m.frame.addBox(mbgblVec3{lx, 0.425, lz}, mbgblVec3{0.075, 0.79, 0.075})
		}
		// Horizontal cross-tie bar
		m.frame.addBox(mbgblVec3{lx, 0.30, 0}, mbgblVec3{0.055, 0.055, halfLegZ * 2.0})
		// Diagonal sway brace
		m.darkMetal.addBeam(
			mbgblVec3{lx, 0.30, -halfLegZ},
			mbgblVec3{lx, 0.78, halfLegZ},
			0.035, 0.035,
		)
	}

	// 2. Twin Side C-Channel Frame Rails, Splice Plates & Stainless Bumper Skirts
	for _, sz := range []float64{-1, 1} {
		railZ := sz * (bedW*0.5 + 0.05)
		// Main structural C-channel side rail
		m.frame.addBox(mbgblVec3{0, 0.87, railZ}, mbgblVec3{bedLen, 0.16, 0.09})
		// Brushed stainless side bumper skirt & upper wear strip
		m.stainless.addBox(mbgblVec3{0, 0.87, sz * (bedW*0.5 + 0.105)}, mbgblVec3{bedLen - 0.08, 0.13, 0.025})
		// Safety yellow/accent hazard stripe along outer skirt
		m.accent.addBox(mbgblVec3{0, 0.82, sz * (bedW*0.5 + 0.122)}, mbgblVec3{bedLen - 0.16, 0.036, 0.012})

		// Modular section splice plates with bolt heads
		for _, sx := range []float64{-1.60, 1.60} {
			m.darkMetal.addBox(mbgblVec3{sx, 0.87, sz * (bedW*0.5 + 0.118)}, mbgblVec3{0.18, 0.18, 0.025})
		}

		// Adjustable Stainless Guide Rails mounted above the rollers
		guideZ := sz * (bedW*0.5 - 0.02)
		m.stainless.addBox(mbgblVec3{0.45, 1.05, guideZ}, mbgblVec3{bedLen - 1.2, 0.065, 0.028})
		m.rubber.addBox(mbgblVec3{0.45, 1.05, guideZ - sz*0.018}, mbgblVec3{bedLen - 1.2, 0.045, 0.014})
		for _, gx := range []float64{-2.0, -0.8, 0.4, 1.6, 2.8} {
			// L-bracket post holding the guide rail
			m.darkMetal.addBox(mbgblVec3{gx, 0.99, sz * (bedW*0.5 + 0.04)}, mbgblVec3{0.036, 0.16, 0.036})
			m.darkMetal.addBox(mbgblVec3{gx, 1.05, sz * (bedW*0.5 + 0.01)}, mbgblVec3{0.036, 0.036, 0.09})
		}
	}

	// Under-bed drive trough & electric drive motor + gearbox
	m.darkMetal.addBox(mbgblVec3{0, 0.76, 0}, mbgblVec3{bedLen - 0.20, 0.06, bedW * 0.72})
	// Electric drive motor cylinder + cooling fins + chain guard
	motorX := 0.85
	m.darkMetal.addCylinder(
		mbgblVec3{motorX - 0.24, 0.56, bedW*0.5 - 0.06},
		mbgblVec3{motorX + 0.24, 0.56, bedW*0.5 - 0.06},
		0.14, 0.14, 14, true, true,
	)
	m.accent.addBox(mbgblVec3{motorX + 0.30, 0.70, bedW*0.5 + 0.08}, mbgblVec3{0.18, 0.36, 0.10})
	// Side electrical control box + E-stop button
	m.frame.addBox(mbgblVec3{-0.55, 0.74, bedW*0.5 + 0.18}, mbgblVec3{0.34, 0.38, 0.16})
	m.accent.addBox(mbgblVec3{-0.55, 0.82, bedW*0.5 + 0.27}, mbgblVec3{0.12, 0.12, 0.025})
	m.beacon.addCylinder(
		mbgblVec3{-0.55, 0.82, bedW*0.5 + 0.28},
		mbgblVec3{-0.55, 0.82, bedW*0.5 + 0.33},
		0.032, 0.032, 10, true, true,
	)

	// 3. Dense Array of Galvanized/Stainless Powered Steel Rollers
	rollerCount := 34
	startX := -bedLen*0.5 + 0.16
	endX := bedLen*0.5 - 0.16
	for i := 0; i < rollerCount; i++ {
		t := float64(i) / float64(rollerCount-1)
		rx := startX + t*(endX-startX)
		m.stainless.addCylinder(
			mbgblVec3{rx, rollerY, -bedW*0.5 + 0.02},
			mbgblVec3{rx, rollerY, bedW*0.5 - 0.02},
			rollerR, rollerR, 12, true, true,
		)
		// Axle stub caps into side rails
		m.darkMetal.addCylinder(
			mbgblVec3{rx, rollerY, -bedW*0.5 - 0.02},
			mbgblVec3{rx, rollerY, bedW*0.5 + 0.02},
			rollerR*0.36, rollerR*0.36, 6, true, true,
		)
	}

	// 4. Infeed Inspection / Barcode Scanner Tunnel with Hanging Strip Curtain at -X end
	tunnelX := -bedLen*0.5 + 0.74
	tunnelLen := 1.32
	tunnelW := bedW + 0.22
	tunnelBotY := 0.86
	tunnelTopY := 1.72
	for _, sz := range []float64{-1, 1} {
		m.frame.addBox(mbgblVec3{tunnelX, 0.5 * (tunnelBotY + tunnelTopY), sz * (tunnelW*0.5 + 0.05)}, mbgblVec3{tunnelLen, tunnelTopY - tunnelBotY, 0.10})
	}
	m.frame.addBox(mbgblVec3{tunnelX, tunnelTopY + 0.05, 0}, mbgblVec3{tunnelLen + 0.08, 0.10, tunnelW + 0.20})
	m.accent.addBox(mbgblVec3{tunnelX + tunnelLen*0.5 + 0.01, tunnelTopY + 0.05, 0}, mbgblVec3{0.04, 0.10, tunnelW + 0.22})
	// Hanging rubber strip curtains at both tunnel portals
	mbgblAddStripCurtain(m, tunnelX+tunnelLen*0.5-0.02, 0, bedW*0.94, tunnelTopY-0.04, rollerY+0.07, 9, rng)
	mbgblAddStripCurtain(m, tunnelX-tunnelLen*0.5+0.02, 0, bedW*0.94, tunnelTopY-0.04, rollerY+0.07, 9, rng)

	// 5. Overhead Status Gantry, LED Line Monitor & Andon Warning Beacon
	gantryX := 1.25
	gantryH := 2.20
	for _, sz := range []float64{-1, 1} {
		m.darkMetal.addBox(mbgblVec3{gantryX, gantryH * 0.5, sz * (halfLegZ + 0.10)}, mbgblVec3{0.10, gantryH, 0.10})
		// Grounded footplate for gantry column
		m.darkMetal.addBox(mbgblVec3{gantryX, 0.015, sz * (halfLegZ + 0.10)}, mbgblVec3{0.24, 0.03, 0.24})
	}
	// Overhead bridge beam
	m.frame.addBox(mbgblVec3{gantryX, gantryH - 0.06, 0}, mbgblVec3{0.16, 0.12, (halfLegZ + 0.16) * 2.0})
	// Industrial LED status scoreboard housing (facing +X and -X / +Z)
	m.darkMetal.addBox(mbgblVec3{gantryX, gantryH - 0.28, 0}, mbgblVec3{0.22, 0.34, 1.08})
	m.display.addBox(mbgblVec3{gantryX + 0.118, gantryH - 0.28, 0}, mbgblVec3{0.02, 0.24, 0.94})
	m.display.addBox(mbgblVec3{gantryX - 0.118, gantryH - 0.28, 0}, mbgblVec3{0.02, 0.24, 0.94})
	// Andon warning beacon mounted on gantry top
	mbgblAddBeacon(m, mbgblVec3{gantryX, gantryH, 0}, 0.085, 0.22)

	// 6. Optional Cargo Crates & Shipping Cartons resting on the steel rollers
	if opts.Luggage > 0 {
		slotXs := []float64{-1.45, -0.55, 0.35, 1.25, 2.15, 2.95}
		for i := 0; i < opts.Luggage && i < len(slotXs); i++ {
			cx := slotXs[i] + rng.rangeF(-0.08, 0.08)
			cz := rng.rangeF(-0.10, 0.10)
			yaw := rng.rangeF(-0.14, 0.14)
			mbgblAddCargoCrate(m, mbgblVec3{cx, rollerY + rollerR, cz}, yaw, i, false, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Cargo Bay Automated Magnetic Transfer Belt
// ---------------------------------------------------------------------------

func mbgblBuildSciFi(m *mbgblMats, opts mbgblOptions, rng *mbgblRNG) {
	// Native proportions: ~7.2m long (X), ~2.3m wide (Z), ~2.45m high (Y).
	deckLen := 7.0
	beltW := 1.44
	deckY := 0.78

	// 1. Armored Deck Pedestal Stanchions & Power Conduits (grounded at y = 0)
	stanchionXs := []float64{-2.85, -1.05, 0.95, 2.75}
	for _, sx := range stanchionXs {
		// Wide armored floor footpad (y: 0 .. 0.08)
		m.darkMetal.addBox(mbgblVec3{sx, 0.04, 0}, mbgblVec3{0.58, 0.08, beltW + 0.62})
		// Chamfered central support pylon
		m.frame.addBox(mbgblVec3{sx, 0.38, 0}, mbgblVec3{0.42, 0.62, beltW + 0.24})
		// Angled outer stabilizer struts
		for _, sz := range []float64{-1, 1} {
			m.stainless.addBeam(
				mbgblVec3{sx, 0.08, sz * (beltW*0.5 + 0.26)},
				mbgblVec3{sx, 0.68, sz * (beltW*0.5 + 0.06)},
				0.09, 0.11,
			)
		}
	}
	// Longitudinal under-deck power spine & dual conduit pipes
	m.darkMetal.addBox(mbgblVec3{0, 0.56, 0}, mbgblVec3{deckLen - 0.30, 0.26, beltW * 0.74})
	for _, sz := range []float64{-1, 1} {
		m.stainless.addCylinder(
			mbgblVec3{-deckLen*0.5 + 0.20, 0.36, sz * 0.42},
			mbgblVec3{deckLen*0.5 - 0.20, 0.36, sz * 0.42},
			0.055, 0.055, 10, true, true,
		)
	}

	// 2. Angled Side Containment Skirts, Hazard Bumper Trim & Mag-Lev Guide Rails
	for _, sz := range []float64{-1, 1} {
		// Main armored side housing
		m.frame.addBox(mbgblVec3{0, deckY - 0.02, sz * (beltW*0.5 + 0.18)}, mbgblVec3{deckLen, 0.28, 0.28})
		// Angled stainless outer bumper skirt
		m.stainless.addOrientedBox(
			mbgblVec3{0, deckY - 0.06, sz * (beltW*0.5 + 0.34)},
			mbgblVec3{deckLen - 0.12, 0.22, 0.06},
			0, sz*0.28, 0,
		)
		// Recessed glowing magnetic guide strip along inner belt edge
		m.display.addBox(mbgblVec3{0, deckY + 0.09, sz * (beltW*0.5 + 0.02)}, mbgblVec3{deckLen - 0.24, 0.045, 0.04})
		// Accent hazard blocks at ends
		for _, ex := range []float64{-deckLen*0.5 + 0.22, deckLen*0.5 - 0.22} {
			m.accent.addBox(mbgblVec3{ex, deckY + 0.02, sz * (beltW*0.5 + 0.36)}, mbgblVec3{0.34, 0.10, 0.03})
		}
	}
	// End roller drums / magnetic return bumpers at +X and -X
	for _, ex := range []float64{-deckLen * 0.5, deckLen * 0.5} {
		m.darkMetal.addCylinder(
			mbgblVec3{ex, deckY - 0.02, -beltW*0.5 - 0.12},
			mbgblVec3{ex, deckY - 0.02, beltW*0.5 + 0.12},
			0.14, 0.14, 14, true, true,
		)
	}

	// 3. Overlapping Armored Rubber/Composite Magnetic Transfer Slats
	slatCount := 28
	startX := -deckLen*0.5 + 0.18
	endX := deckLen*0.5 - 0.18
	slatStep := (endX - startX) / float64(slatCount-1)
	for i := 0; i < slatCount; i++ {
		sx := startX + float64(i)*slatStep
		// Armored rubber-composite slat plate
		m.rubber.addBox(mbgblVec3{sx, deckY + 0.03, 0}, mbgblVec3{slatStep * 0.86, 0.05, beltW - 0.04})
		// Twin recessed stainless mag-lev induction cleats per slat
		for _, sz := range []float64{-0.36, 0.36} {
			m.stainless.addBox(mbgblVec3{sx, deckY + 0.062, sz * beltW}, mbgblVec3{slatStep * 0.44, 0.018, 0.14})
		}
	}

	// 4. Airlock / Decontamination Feed Tunnel with Hanging Baffle Curtain at -X end
	tunnelX := -deckLen*0.5 + 0.82
	tunnelLen := 1.48
	tunnelW := beltW + 0.44
	tunnelTopY := 1.88
	// Heavy bulkhead side walls (grounded to y = 0)
	for _, sz := range []float64{-1, 1} {
		m.frame.addBox(mbgblVec3{tunnelX, tunnelTopY * 0.5, sz * (tunnelW*0.5 + 0.12)}, mbgblVec3{tunnelLen, tunnelTopY, 0.24})
		// Exterior structural armor ribs
		for _, rx := range []float64{-0.46, 0.0, 0.46} {
			m.stainless.addBox(mbgblVec3{tunnelX + rx, tunnelTopY * 0.52, sz * (tunnelW*0.5 + 0.26)}, mbgblVec3{0.12, tunnelTopY * 0.86, 0.08})
		}
	}
	// Chamfered tunnel crown & back bulkhead
	m.frame.addBox(mbgblVec3{tunnelX, tunnelTopY + 0.08, 0}, mbgblVec3{tunnelLen + 0.12, 0.18, tunnelW + 0.48})
	m.darkMetal.addBox(mbgblVec3{tunnelX - tunnelLen*0.5 - 0.06, tunnelTopY * 0.5, 0}, mbgblVec3{0.14, tunnelTopY, tunnelW + 0.40})
	// Glowing portal status light bar above tunnel mouth
	m.display.addBox(mbgblVec3{tunnelX + tunnelLen*0.5 + 0.05, tunnelTopY + 0.06, 0}, mbgblVec3{0.04, 0.08, tunnelW * 0.86})
	// Hanging dark rubber/shield baffle curtain strips across airlock mouth
	mbgblAddStripCurtain(m, tunnelX+tunnelLen*0.5-0.04, 0, beltW*0.96, tunnelTopY-0.06, deckY+0.10, 10, rng)

	// 5. Swept Overhead Telemetry Scanner Arch & Dual Warning Beacons
	archX := 1.15
	archH := 2.38
	archHalfZ := beltW*0.5 + 0.40
	for _, sz := range []float64{-1, 1} {
		// Grounded base pod
		m.darkMetal.addBox(mbgblVec3{archX, 0.06, sz * archHalfZ}, mbgblVec3{0.34, 0.12, 0.28})
		// Swept angled pylon beam
		m.frame.addBeam(
			mbgblVec3{archX, 0.10, sz * archHalfZ},
			mbgblVec3{archX, archH - 0.12, sz * (archHalfZ - 0.18)},
			0.18, 0.14,
		)
	}
	// Overhead telemetry bridge & glowing wide status display
	m.frame.addBox(mbgblVec3{archX, archH - 0.10, 0}, mbgblVec3{0.34, 0.22, (archHalfZ - 0.12) * 2.0})
	m.darkMetal.addBox(mbgblVec3{archX, archH - 0.30, 0}, mbgblVec3{0.26, 0.24, beltW * 0.92})
	m.display.addBox(mbgblVec3{archX + 0.138, archH - 0.30, 0}, mbgblVec3{0.022, 0.16, beltW * 0.82})
	m.display.addBox(mbgblVec3{archX - 0.138, archH - 0.30, 0}, mbgblVec3{0.022, 0.16, beltW * 0.82})
	// Dual warning beacons on crown of telemetry arch
	for _, sz := range []float64{-1, 1} {
		mbgblAddBeacon(m, mbgblVec3{archX, archH + 0.01, sz * 0.56}, 0.075, 0.18)
	}

	// 6. Optional Sci-Fi Containment Crates resting on the magnetic slats
	if opts.Luggage > 0 {
		slotXs := []float64{-1.35, -0.45, 0.45, 1.35, 2.20, 2.95}
		for i := 0; i < opts.Luggage && i < len(slotXs); i++ {
			cx := slotXs[i] + rng.rangeF(-0.07, 0.07)
			cz := rng.rangeF(-0.12, 0.12)
			yaw := rng.rangeF(-0.10, 0.10)
			mbgblAddCargoCrate(m, mbgblVec3{cx, deckY + 0.055, cz}, yaw, i, true, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Normalization, Materials & Scene Assembly
// ---------------------------------------------------------------------------

func mbgblNormalizeAndScale(m *mbgblMats, targetL, targetW, targetH float64) {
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

	curL := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curW := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if curL > 1e-6 {
		sx = targetL / curL
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curW > 1e-6 {
		sz = targetW / curW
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

func mbgblResolveMaterial(style, matPreset string) string {
	if matPreset != "" {
		return matPreset
	}
	switch style {
	case "factory":
		return "industrial"
	case "scifi":
		return "titanium"
	default:
		return "stainless"
	}
}

func mbgblBuildScene(opts mbgblOptions) (*scenemodel.Built, mbgblReport, error) {
	mats := mbgblNewMats()
	rng := mbgblNewRNG(opts.Seed)

	switch opts.Style {
	case "carousel":
		mbgblBuildCarousel(mats, opts, rng)
	case "factory":
		mbgblBuildFactory(mats, opts, rng)
	case "scifi":
		mbgblBuildSciFi(mats, opts, rng)
	default:
		return nil, mbgblReport{}, fmt.Errorf("gen mesh conveyor: unsupported style %q", opts.Style)
	}

	mbgblNormalizeAndScale(mats, opts.Length, opts.Width, opts.Height)

	resolvedMat := mbgblResolveMaterial(opts.Style, opts.Material)

	// Material palette tuned by material preset
	frameColor := math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.31, W: 1.0}
	frameMetal := float32(0.45)
	frameRough := float32(0.42)
	stainlessColor := math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0}
	stainlessMetal := float32(0.88)
	stainlessRough := float32(0.24)
	accentColor := math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.08, W: 1.0}

	switch resolvedMat {
	case "industrial":
		frameColor = math3d.Vec4{X: 0.14, Y: 0.34, Z: 0.56, W: 1.0} // industrial machinery blue
		frameMetal = 0.36
		frameRough = 0.44
		stainlessColor = math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0} // galvanized steel
		stainlessMetal = 0.82
		stainlessRough = 0.30
		accentColor = math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.06, W: 1.0} // safety yellow
	case "painted":
		frameColor = math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0} // terminal matte white-gray
		frameMetal = 0.16
		frameRough = 0.46
		stainlessColor = math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0}
		stainlessMetal = 0.85
		stainlessRough = 0.26
		accentColor = math3d.Vec4{X: 0.12, Y: 0.38, Z: 0.76, W: 1.0} // aviation blue
	case "titanium":
		frameColor = math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.27, W: 1.0} // dark gunmetal titanium
		frameMetal = 0.78
		frameRough = 0.32
		stainlessColor = math3d.Vec4{X: 0.56, Y: 0.60, Z: 0.65, W: 1.0} // brushed titanium alloy
		stainlessMetal = 0.90
		stainlessRough = 0.22
		accentColor = math3d.Vec4{X: 0.92, Y: 0.42, Z: 0.06, W: 1.0} // cargo hazard orange
	}

	// Style-appropriate luggage / cargo crate palette
	lugColor := math3d.Vec4{X: 0.14, Y: 0.38, Z: 0.48, W: 1.0}    // hardshell teal suitcase
	lugAltColor := math3d.Vec4{X: 0.62, Y: 0.18, Z: 0.20, W: 1.0} // burgundy suitcase
	lugRough := float32(0.36)
	switch opts.Style {
	case "factory":
		lugColor = math3d.Vec4{X: 0.66, Y: 0.52, Z: 0.34, W: 1.0}    // shipping carton / wood crate
		lugAltColor = math3d.Vec4{X: 0.18, Y: 0.36, Z: 0.62, W: 1.0} // logistics plastic tote
		lugRough = 0.72
	case "scifi":
		lugColor = math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.74, W: 1.0}    // off-white cargo pod
		lugAltColor = math3d.Vec4{X: 0.32, Y: 0.38, Z: 0.28, W: 1.0} // tactical olive container
		lugRough = 0.42
	}

	displayMat := scenemodel.Material{
		Name:      "baggagebelt_display",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.20, W: 1.0},
		Metallic:  0.10,
		Roughness: 0.16,
	}
	beaconMat := scenemodel.Material{
		Name:      "baggagebelt_beacon",
		BaseColor: math3d.Vec4{X: 0.62, Y: 0.34, Z: 0.05, W: 1.0},
		Metallic:  0.06,
		Roughness: 0.22,
	}
	if opts.Lit {
		if opts.Style == "scifi" {
			displayMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.88, Z: 0.96, W: 1.0}
			displayMat.Emissive = math3d.Vec3{X: 0.12, Y: 0.84, Z: 0.94}
		} else {
			displayMat.BaseColor = math3d.Vec4{X: 0.22, Y: 0.72, Z: 0.96, W: 1.0}
			displayMat.Emissive = math3d.Vec3{X: 0.18, Y: 0.66, Z: 0.92}
		}
		beaconMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.62, Z: 0.06, W: 1.0}
		beaconMat.Emissive = math3d.Vec3{X: 0.96, Y: 0.54, Z: 0.05}
	}

	type matDef struct {
		sub *mbgblSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "baggagebelt_frame",
				BaseColor: frameColor,
				Metallic:  frameMetal,
				Roughness: frameRough,
			},
		},
		{
			sub: mats.stainless,
			mat: scenemodel.Material{
				Name:      "baggagebelt_stainless",
				BaseColor: stainlessColor,
				Metallic:  stainlessMetal,
				Roughness: stainlessRough,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:        "baggagebelt_rubber",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Metallic:    0.02,
				Roughness:   0.88,
			},
		},
		{
			sub: mats.darkMetal,
			mat: scenemodel.Material{
				Name:      "baggagebelt_dark_metal",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
				Metallic:  0.72,
				Roughness: 0.46,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "baggagebelt_accent",
				BaseColor: accentColor,
				Metallic:  0.18,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.luggage,
			mat: scenemodel.Material{
				Name:      "baggagebelt_luggage",
				BaseColor: lugColor,
				Metallic:  0.10,
				Roughness: lugRough,
			},
		},
		{
			sub: mats.luggageAlt,
			mat: scenemodel.Material{
				Name:      "baggagebelt_luggage_alt",
				BaseColor: lugAltColor,
				Metallic:  0.10,
				Roughness: lugRough,
			},
		},
		{sub: mats.display, mat: displayMat},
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
				Indices:   authorwinding.FaceOutward(md.sub.positions, md.sub.normals, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "baggagebelt_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbgblReport{}, fmt.Errorf("gen mesh conveyor: build scene graph: %w", err)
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

	rep := mbgblReport{
		Style:     opts.Style,
		Material:  resolvedMat,
		Length:    opts.Length,
		Width:     opts.Width,
		Height:    opts.Height,
		Luggage:   opts.Luggage,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbgblCleanVec3(bMin),
		BoundsMax: mbgblCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbgblWriteGLB(outPath string, opts mbgblOptions) (mbgblReport, error) {
	built, rep, err := mbgblBuildScene(opts)
	if err != nil {
		return mbgblReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbgblReport{}, fmt.Errorf("gen mesh conveyor: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbgblReport{}, fmt.Errorf("gen mesh conveyor: mkdir: %w", err)
	}
	if err := mbgblWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbgblReport{}, fmt.Errorf("gen mesh conveyor: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbgblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshconveyor-*.tmp")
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
