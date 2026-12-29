package meshwe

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
	mwlhDefaultStyle  = "oil"
	mwlhDefaultWidth  = 2.6
	mwlhDefaultDepth  = 2.6
	mwlhDefaultHeight = 3.4
	mwlhDefaultCage   = true
	mwlhDefaultSeed   = int64(1)
)

var MeshwellheadCommand = &clikit.Command{
	Name:    "meshwellhead",
	Summary: "Generate procedural industrial oil/gas Christmas-tree wellhead and geothermal steam wellhead GLBs",
	Define: func(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
		run := mwlhDefine(a, fs)
		style := fs.Lookup("style")
		style.Usage = "wellhead `style`: oil or geothermal; kiln gen mesh miningrig -style timber-headframe makes a mine shaft headframe"
		return func(args []string) error {
			if s := strings.ToLower(strings.TrimSpace(style.Value.String())); s != "oil" && s != "geothermal" {
				return clikit.Usagef("-style must be oil or geothermal, got %q; kiln gen mesh miningrig -style timber-headframe makes the mineshaft style it had", s)
			}
			return run(args)
		}
	},
}

// MineshaftCommand builds the timber-headframe style of kiln gen mesh miningrig, the model kiln gen mesh wellhead -style mineshaft made before it moved there.
var MineshaftCommand = &clikit.Command{
	Name:   "meshminingrig",
	Define: mwlhDefine,
}

type mwlhOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Cage   bool
	Seed   int64
}

type mwlhReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Cage      bool       `json:"cage"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mwlhResult struct {
	clikit.Result
	mwlhReport
}

func mwlhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		cage    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwlhDefaultStyle, "wellhead `style`: oil, geothermal, or mineshaft")
	fs.Float64Var(&width, "width", mwlhDefaultWidth, "overall footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mwlhDefaultDepth, "overall footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mwlhDefaultHeight, "overall assembly `height` in meters (> 0)")
	fs.BoolVar(&cage, "cage", mwlhDefaultCage, "include protective crash cage, service stairs, or shaft grate")
	fs.Int64Var(&seed, "seed", mwlhDefaultSeed, "deterministic PRNG `seed` for valve, bolt, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	kind := strings.TrimPrefix(fs.Name(), "kiln ") // the generator that has these styles
	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("%s takes no positional arguments, got %d", kind, len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("%s needs -o <output.glb>", kind)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "oil", "geothermal", "mineshaft":
		default:
			return clikit.Usagef("-style must be oil, geothermal, or mineshaft, got %q", style)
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

		opts := mwlhOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Cage:   cage,
			Seed:   seed,
		}

		rep, err := mwlhWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwlhResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwellhead"},
			mwlhReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, cage=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Cage, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mwlhRNG struct {
	state uint64
}

func mwlhNewRNG(seed int64) *mwlhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mwlhRNG{state: s}
}

func (r *mwlhRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mwlhRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mwlhRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mwlhVec3 struct {
	x, y, z float64
}

func (v mwlhVec3) add(o mwlhVec3) mwlhVec3 { return mwlhVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mwlhVec3) sub(o mwlhVec3) mwlhVec3 { return mwlhVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mwlhVec3) scale(s float64) mwlhVec3 {
	return mwlhVec3{v.x * s, v.y * s, v.z * s}
}
func (v mwlhVec3) dot(o mwlhVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mwlhVec3) cross(o mwlhVec3) mwlhVec3 {
	return mwlhVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mwlhVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mwlhVec3) norm() mwlhVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwlhVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mwlhOrthoBasis(dir mwlhVec3) (mwlhVec3, mwlhVec3) {
	d := dir.norm()
	ref := mwlhVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mwlhVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mwlhRotateEuler(p mwlhVec3, yaw, pitch, roll float64) mwlhVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mwlhVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mwlhCleanVec3(v [3]float64) [3]float64 {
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

type mwlhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwlhSubmesh) addVert(p, n mwlhVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwlhSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mwlhSubmesh) addQuad(p0, p1, p2, p3, n mwlhVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mwlhSubmesh) addBox(center, size mwlhVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mwlhSubmesh) addOrientedBox(center, size mwlhVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mwlhVec3
		n   mwlhVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{
			pts: [4]mwlhVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mwlhVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		// -Z back
		{
			pts: [4]mwlhVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mwlhVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		// +X right
		{
			pts: [4]mwlhVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mwlhVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		// -X left
		{
			pts: [4]mwlhVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mwlhVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		// +Y top
		{
			pts: [4]mwlhVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mwlhVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		// -Y bottom
		{
			pts: [4]mwlhVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mwlhVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mwlhRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mwlhVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mwlhRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mwlhSubmesh) addBeam(p0, p1 mwlhVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mwlhOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mwlhVec3) [4]mwlhVec3 {
		return [4]mwlhVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)

	// Side faces
	s.addQuad(c0[0], c0[1], c1[1], c1[0], v.scale(-1), 0, 0, w, length)
	s.addQuad(c0[1], c0[2], c1[2], c1[1], u, 0, 0, h, length)
	s.addQuad(c0[2], c0[3], c1[3], c1[2], v, 0, 0, w, length)
	s.addQuad(c0[3], c0[0], c1[0], c1[3], u.scale(-1), 0, 0, h, length)
	// End caps
	s.addQuad(c0[3], c0[2], c0[1], c0[0], d.scale(-1), 0, 0, w, h)
	s.addQuad(c1[0], c1[1], c1[2], c1[3], d, 0, 0, w, h)
}

func (s *mwlhSubmesh) addCylinder(p0, p1 mwlhVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mwlhOrthoBasis(d)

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

func (s *mwlhSubmesh) addTorus(center, axis mwlhVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := axis.norm()
	u, v := mwlhOrthoBasis(ax)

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

func (s *mwlhSubmesh) addSphere(center mwlhVec3, radius float64, latSegs, lonSegs int) {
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
			n := mwlhVec3{sp * ct, cp, sp * st}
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

func (s *mwlhSubmesh) addPipeArc(center, uAxis, vAxis mwlhVec3, bendR, pipeR, startAng, endAng float64, arcSegs, radSegs int) {
	if arcSegs < 2 || radSegs < 4 || bendR <= 0 || pipeR <= 0 {
		return
	}
	u := uAxis.norm()
	v := vAxis.norm()
	w := u.cross(v).norm()

	rings := make([][]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := startAng + (endAng-startAng)*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radOut := u.scale(ca).add(v.scale(sa))
		ringCenter := center.add(radOut.scale(bendR))

		row := make([]uint32, radSegs+1)
		for j := 0; j <= radSegs; j++ {
			sfrac := float64(j) / float64(radSegs)
			phi := sfrac * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radOut.scale(cp).add(w.scale(sp)).norm()
			p := ringCenter.add(n.scale(pipeR))
			row[j] = s.addVert(p, n, sfrac, t)
		}
		rings[i] = row
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < radSegs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets & Composite Helpers
// ---------------------------------------------------------------------------

type mwlhMats struct {
	steel     *mwlhSubmesh
	darkSteel *mwlhSubmesh
	yellow    *mwlhSubmesh
	crimson   *mwlhSubmesh
	aluminum  *mwlhSubmesh
	concrete  *mwlhSubmesh
	timber    *mwlhSubmesh
	emissive  *mwlhSubmesh
}

func mwlhNewMats() *mwlhMats {
	return &mwlhMats{
		steel:     &mwlhSubmesh{},
		darkSteel: &mwlhSubmesh{},
		yellow:    &mwlhSubmesh{},
		crimson:   &mwlhSubmesh{},
		aluminum:  &mwlhSubmesh{},
		concrete:  &mwlhSubmesh{},
		timber:    &mwlhSubmesh{},
		emissive:  &mwlhSubmesh{},
	}
}

func (m *mwlhMats) all() []*mwlhSubmesh {
	return []*mwlhSubmesh{
		m.steel, m.darkSteel, m.yellow, m.crimson,
		m.aluminum, m.concrete, m.timber, m.emissive,
	}
}

// addBoltedFlange builds a pair of mated flanges with circumferential hex bolts.
func mwlhAddBoltedFlange(m *mwlhMats, bodySub *mwlhSubmesh, center, axis mwlhVec3, radius, thickness float64, bolts int) {
	ax := axis.norm()
	p0 := center.sub(ax.scale(thickness * 0.5))
	p1 := center.add(ax.scale(thickness * 0.5))
	bodySub.addCylinder(p0, p1, radius, radius, 16, true, true)

	// Center gasket seam ring in dark steel.
	g0 := center.sub(ax.scale(thickness * 0.12))
	g1 := center.add(ax.scale(thickness * 0.12))
	m.darkSteel.addCylinder(g0, g1, radius*1.015, radius*1.015, 16, false, false)

	if bolts < 4 {
		bolts = 4
	}
	u, v := mwlhOrthoBasis(ax)
	boltRingR := radius * 0.80
	boltR := math.Max(0.012, radius*0.085)
	boltHalf := thickness*0.5 + boltR*1.4
	for i := 0; i < bolts; i++ {
		ang := float64(i) / float64(bolts) * 2.0 * math.Pi
		offset := u.scale(math.Cos(ang) * boltRingR).add(v.scale(math.Sin(ang) * boltRingR))
		bp0 := center.add(offset).sub(ax.scale(boltHalf))
		bp1 := center.add(offset).add(ax.scale(boltHalf))
		m.darkSteel.addCylinder(bp0, bp1, boltR, boltR, 6, true, true)
	}
}

// addHandwheel adds a spoked industrial gate-valve handwheel along axis starting at stemBase.
func mwlhAddHandwheel(m *mwlhMats, wheelSub *mwlhSubmesh, stemBase, axis mwlhVec3, stemLen, wheelR float64, spokes int, angleOffset float64) {
	ax := axis.norm()
	wheelCenter := stemBase.add(ax.scale(stemLen))

	// Valve stem shaft & bonnet collar.
	m.darkSteel.addCylinder(stemBase, wheelCenter.add(ax.scale(0.025)), wheelR*0.14, wheelR*0.14, 10, true, true)
	m.steel.addCylinder(stemBase, stemBase.add(ax.scale(stemLen*0.38)), wheelR*0.26, wheelR*0.22, 12, true, true)

	// Central wheel hub.
	hubHalf := wheelR * 0.14
	wheelSub.addCylinder(wheelCenter.sub(ax.scale(hubHalf)), wheelCenter.add(ax.scale(hubHalf)), wheelR*0.24, wheelR*0.24, 12, true, true)

	// Outer torus rim.
	rimMinor := math.Max(0.016, wheelR*0.115)
	wheelSub.addTorus(wheelCenter, ax, wheelR, rimMinor, 20, 8)

	// Radial spokes.
	if spokes < 3 {
		spokes = 5
	}
	u, v := mwlhOrthoBasis(ax)
	spokeR := rimMinor * 0.72
	for i := 0; i < spokes; i++ {
		ang := angleOffset + float64(i)/float64(spokes)*2.0*math.Pi
		dir := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
		sp0 := wheelCenter.add(dir.scale(wheelR * 0.18))
		sp1 := wheelCenter.add(dir.scale(wheelR * 0.96))
		wheelSub.addCylinder(sp0, sp1, spokeR, spokeR, 8, false, false)
	}
}

// addPressureGauge builds an industrial cylindrical pressure gauge with emissive dial face.
func mwlhAddPressureGauge(m *mwlhMats, basePos mwlhVec3, facing mwlhVec3, dialR float64) {
	f := facing.norm()
	// Vertical riser stem.
	stemTop := basePos.add(mwlhVec3{0, dialR * 1.45, 0})
	m.darkSteel.addCylinder(basePos, stemTop, dialR*0.22, dialR*0.22, 10, true, true)
	m.darkSteel.addCylinder(basePos.add(mwlhVec3{0, dialR * 0.3, 0}), basePos.add(mwlhVec3{0, dialR * 0.65, 0}), dialR*0.34, dialR*0.34, 6, true, true)

	// Cylindrical aluminum casing facing `f`.
	center := stemTop.add(mwlhVec3{0, dialR * 0.85, 0})
	back := center.sub(f.scale(dialR * 0.45))
	front := center.add(f.scale(dialR * 0.35))
	m.aluminum.addCylinder(back, front, dialR, dialR, 16, true, true)
	m.darkSteel.addTorus(front, f, dialR*0.98, dialR*0.10, 16, 6)

	// Emissive dial face slightly proud of front casing.
	dialFront := front.add(f.scale(dialR * 0.06))
	m.emissive.addCylinder(front, dialFront, dialR*0.82, dialR*0.82, 16, false, true)

	// Gauge needle bar across the dial face.
	u, v := mwlhOrthoBasis(f)
	needleEnd := dialFront.add(f.scale(dialR * 0.04)).add(u.scale(dialR * 0.55)).add(v.scale(dialR * 0.32))
	needleStart := dialFront.add(f.scale(dialR * 0.04)).sub(u.scale(dialR * 0.15)).sub(v.scale(dialR * 0.08))
	m.darkSteel.addBeam(needleStart, needleEnd, dialR*0.10, dialR*0.06)
}

// ---------------------------------------------------------------------------
// Style 1: Oil/Gas "Christmas Tree" Wellhead Valve Assembly
// ---------------------------------------------------------------------------

func mwlhBuildOil(m *mwlhMats, opts mwlhOptions, rng *mwlhRNG) {
	// Reference dimensions: 2.6 x 2.6 x 3.4 meters (rescaled to opts after build).
	padW, padD, padH := 2.45, 2.45, 0.24

	// Square bolted concrete cellar pad with stepped bevel plinth.
	m.concrete.addBox(mwlhVec3{0, padH * 0.5, 0}, mwlhVec3{padW, padH, padD})
	m.concrete.addBox(mwlhVec3{0, padH + 0.04, 0}, mwlhVec3{padW * 0.88, 0.08, padD * 0.88})

	// Recessed dark steel cellar cover ring & base casing head flange.
	baseY := padH + 0.08
	m.darkSteel.addCylinder(mwlhVec3{0, baseY, 0}, mwlhVec3{0, baseY + 0.06, 0}, 0.56, 0.54, 16, false, true)
	m.darkSteel.addCylinder(mwlhVec3{0, baseY + 0.06, 0}, mwlhVec3{0, baseY + 0.34, 0}, 0.28, 0.26, 16, false, true)
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{0, baseY + 0.34, 0}, mwlhVec3{0, 1, 0}, 0.38, 0.09, 12)

	// Lower casing spool with side annulus bleed ports.
	spool0Y := baseY + 0.38
	spool1Y := spool0Y + 0.36
	m.steel.addCylinder(mwlhVec3{0, spool0Y, 0}, mwlhVec3{0, spool1Y, 0}, 0.22, 0.22, 16, false, false)
	for _, side := range []float64{-1, 1} {
		p0 := mwlhVec3{0, spool0Y + 0.18, side * 0.18}
		p1 := mwlhVec3{0, spool0Y + 0.18, side * 0.48}
		m.steel.addCylinder(p0, p1, 0.065, 0.065, 12, false, true)
		mwlhAddBoltedFlange(m, m.darkSteel, mwlhVec3{0, spool0Y + 0.18, side * 0.44}, mwlhVec3{0, 0, side}, 0.11, 0.045, 6)
	}
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{0, spool1Y, 0}, mwlhVec3{0, 1, 0}, 0.34, 0.085, 10)

	// Lower Master Gate Valve (LMV) with front protruding crimson handwheel.
	lmvY := spool1Y + 0.28
	m.steel.addBox(mwlhVec3{0, lmvY, 0}, mwlhVec3{0.34, 0.42, 0.36})
	m.steel.addCylinder(mwlhVec3{0, spool1Y, 0}, mwlhVec3{0, lmvY + 0.24, 0}, 0.19, 0.19, 16, false, false)
	mwlhAddHandwheel(m, m.crimson, mwlhVec3{0, lmvY, 0.18}, mwlhVec3{0, 0, 1}, 0.42, 0.26, 5, rng.rangeF(0, 1.2))
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{0, lmvY + 0.25, 0}, mwlhVec3{0, 1, 0}, 0.32, 0.08, 10)

	// Upper Master Gate Valve (UMV) with opposite-side yellow handwheel.
	umvY := lmvY + 0.56
	m.steel.addBox(mwlhVec3{0, umvY, 0}, mwlhVec3{0.32, 0.40, 0.34})
	m.steel.addCylinder(mwlhVec3{0, lmvY + 0.25, 0}, mwlhVec3{0, umvY + 0.24, 0}, 0.18, 0.18, 16, false, false)
	mwlhAddHandwheel(m, m.yellow, mwlhVec3{0, umvY, -0.17}, mwlhVec3{0, 0, -1}, 0.40, 0.24, 5, rng.rangeF(0, 1.2))
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{0, umvY + 0.25, 0}, mwlhVec3{0, 1, 0}, 0.30, 0.08, 8)

	// Cross Tee Manifold at the heart of the Christmas Tree.
	crossY := umvY + 0.54
	m.steel.addBox(mwlhVec3{0, crossY, 0}, mwlhVec3{0.38, 0.36, 0.34})
	m.steel.addCylinder(mwlhVec3{0, umvY + 0.25, 0}, mwlhVec3{0, crossY + 0.24, 0}, 0.16, 0.16, 16, false, false)

	// Twin horizontal wing flowline pipes extending -X and +X with wing valves, chokes & downward elbows.
	for _, side := range []float64{-1, 1} {
		// Wing flange & wing gate valve.
		mwlhAddBoltedFlange(m, m.steel, mwlhVec3{side * 0.22, crossY, 0}, mwlhVec3{side, 0, 0}, 0.21, 0.065, 8)
		m.steel.addCylinder(mwlhVec3{side * 0.18, crossY, 0}, mwlhVec3{side * 0.88, crossY, 0}, 0.115, 0.115, 14, false, false)
		m.steel.addBox(mwlhVec3{side * 0.48, crossY, 0}, mwlhVec3{0.24, 0.26, 0.24})

		// Wing valve handwheel facing +Z.
		mwlhAddHandwheel(m, m.crimson, mwlhVec3{side * 0.48, crossY, 0.12}, mwlhVec3{0, 0, 1}, 0.34, 0.20, 5, rng.rangeF(0, 1.2))

		// Choke valve flange & tapered choke body.
		mwlhAddBoltedFlange(m, m.steel, mwlhVec3{side * 0.72, crossY, 0}, mwlhVec3{side, 0, 0}, 0.18, 0.055, 8)
		m.aluminum.addCylinder(mwlhVec3{side * 0.75, crossY, 0}, mwlhVec3{side * 0.96, crossY, 0}, 0.12, 0.095, 12, false, false)

		// 90-degree downward flowline elbow.
		bendR := 0.22
		elbowCenter := mwlhVec3{side * 0.96, crossY - bendR, 0}
		if side > 0 {
			m.steel.addPipeArc(elbowCenter, mwlhVec3{0, 1, 0}, mwlhVec3{1, 0, 0}, bendR, 0.095, 0, math.Pi*0.5, 10, 12)
		} else {
			m.steel.addPipeArc(elbowCenter, mwlhVec3{0, 1, 0}, mwlhVec3{-1, 0, 0}, bendR, 0.095, 0, math.Pi*0.5, 10, 12)
		}

		// Vertical drop pipe down to concrete pad flowline stub + support stanchion.
		dropX := side * (0.96 + bendR)
		dropTop := crossY - bendR
		dropBot := baseY + 0.14
		m.steel.addCylinder(mwlhVec3{dropX, dropBot, 0}, mwlhVec3{dropX, dropTop, 0}, 0.095, 0.095, 12, true, false)
		mwlhAddBoltedFlange(m, m.darkSteel, mwlhVec3{dropX, dropBot + 0.16, 0}, mwlhVec3{0, 1, 0}, 0.15, 0.05, 6)

		// Ground-level horizontal flowline stub exiting toward -Z.
		m.darkSteel.addBox(mwlhVec3{dropX, dropBot, 0}, mwlhVec3{0.24, 0.22, 0.24})
		m.steel.addCylinder(mwlhVec3{dropX, dropBot, 0}, mwlhVec3{dropX, dropBot, -0.78}, 0.085, 0.085, 12, false, true)
		mwlhAddBoltedFlange(m, m.darkSteel, mwlhVec3{dropX, dropBot, -0.75}, mwlhVec3{0, 0, -1}, 0.14, 0.045, 6)
		// Concrete pipe saddle block.
		m.concrete.addBox(mwlhVec3{dropX, baseY + 0.05, -0.45}, mwlhVec3{0.26, 0.10, 0.18})
	}

	// Swab Valve & Tree Cap above the cross tee.
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{0, crossY + 0.22, 0}, mwlhVec3{0, 1, 0}, 0.26, 0.07, 8)
	swabY := crossY + 0.48
	m.steel.addBox(mwlhVec3{0, swabY, 0}, mwlhVec3{0.28, 0.34, 0.28})
	m.steel.addCylinder(mwlhVec3{0, crossY + 0.22, 0}, mwlhVec3{0, swabY + 0.24, 0}, 0.14, 0.14, 14, false, false)
	mwlhAddHandwheel(m, m.crimson, mwlhVec3{0.14, swabY, 0}, mwlhVec3{1, 0, 0}, 0.32, 0.19, 5, rng.rangeF(0, 1.2))

	// Top tree cap flange & crown pressure gauge dial.
	capY := swabY + 0.26
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{0, capY, 0}, mwlhVec3{0, 1, 0}, 0.22, 0.065, 8)
	m.darkSteel.addCylinder(mwlhVec3{0, capY + 0.03, 0}, mwlhVec3{0, capY + 0.16, 0}, 0.14, 0.11, 14, false, true)
	mwlhAddPressureGauge(m, mwlhVec3{0, capY + 0.16, 0}, mwlhVec3{0, 0, 1}, 0.13)

	// Corner anchor plates on the concrete pad.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*1.04, sz*1.04
			m.darkSteel.addBox(mwlhVec3{cx, baseY + 0.015, cz}, mwlhVec3{0.22, 0.03, 0.22})
			for _, bx := range []float64{-0.07, 0.07} {
				for _, bz := range []float64{-0.07, 0.07} {
					m.darkSteel.addCylinder(
						mwlhVec3{cx + bx, baseY + 0.02, cz + bz},
						mwlhVec3{cx + bx, baseY + 0.06, cz + bz},
						0.014, 0.014, 6, false, true,
					)
				}
			}
		}
	}

	// Protective yellow crash cage around the wellhead when enabled.
	if opts.Cage {
		cageX, cageZ := 1.04, 1.04
		cageTop := capY + 0.22
		midRailY := baseY + (cageTop-baseY)*0.48
		postR := 0.048
		railR := 0.038

		corners := [4][2]float64{
			{-cageX, -cageZ},
			{cageX, -cageZ},
			{cageX, cageZ},
			{-cageX, cageZ},
		}
		for _, c := range corners {
			m.yellow.addCylinder(mwlhVec3{c[0], baseY + 0.03, c[1]}, mwlhVec3{c[0], cageTop, c[1]}, postR, postR, 12, false, true)
			m.darkSteel.addCylinder(mwlhVec3{c[0], cageTop, c[1]}, mwlhVec3{c[0], cageTop + 0.03, c[1]}, postR*1.1, postR*0.95, 12, false, true)
		}

		// Top perimeter rails (all 4 sides) & mid rails (3 sides, open +Z front for valve service access).
		for i := 0; i < 4; i++ {
			c0 := corners[i]
			c1 := corners[(i+1)%4]
			m.yellow.addCylinder(mwlhVec3{c0[0], cageTop - 0.08, c0[1]}, mwlhVec3{c1[0], cageTop - 0.08, c1[1]}, railR, railR, 10, true, true)
			if i != 2 { // Leave +Z front open at mid-height for operator access.
				m.yellow.addCylinder(mwlhVec3{c0[0], midRailY, c0[1]}, mwlhVec3{c1[0], midRailY, c1[1]}, railR*0.9, railR*0.9, 10, true, true)
			}
		}

		// Diagonal corner crash braces on left and right sides.
		for _, sx := range []float64{-1, 1} {
			m.yellow.addCylinder(
				mwlhVec3{sx * cageX, baseY + 0.14, -cageZ},
				mwlhVec3{sx * cageX, midRailY, cageZ},
				railR*0.75, railR*0.75, 8, false, false,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Geothermal Steam Wellhead Manifold & Silencer Drum
// ---------------------------------------------------------------------------

func mwlhBuildGeothermal(m *mwlhMats, opts mwlhOptions, rng *mwlhRNG) {
	padW, padD, padH := 2.6, 2.5, 0.22
	baseY := padH

	// Reinforced concrete pad with steam drainage curb.
	m.concrete.addBox(mwlhVec3{0, padH * 0.5, 0}, mwlhVec3{padW, padH, padD})
	m.darkSteel.addBox(mwlhVec3{-0.52, baseY + 0.05, 0}, mwlhVec3{1.15, 0.10, 1.55})

	// Vertical geothermal steam master wellhead riser (left side, X = -0.62).
	wx := -0.62
	wz := 0.15
	m.darkSteel.addCylinder(mwlhVec3{wx, baseY + 0.10, wz}, mwlhVec3{wx, baseY + 0.42, wz}, 0.26, 0.23, 16, false, true)
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{wx, baseY + 0.42, wz}, mwlhVec3{0, 1, 0}, 0.34, 0.085, 10)

	// Insulated main steam riser column.
	riserTop := baseY + 1.85
	m.aluminum.addCylinder(mwlhVec3{wx, baseY + 0.45, wz}, mwlhVec3{wx, riserTop, wz}, 0.20, 0.20, 18, false, true)
	// Circumferential cladding bands.
	for _, yFrac := range []float64{0.35, 0.70} {
		by := baseY + 0.45 + (riserTop-(baseY+0.45))*yFrac
		m.darkSteel.addCylinder(mwlhVec3{wx, by - 0.02, wz}, mwlhVec3{wx, by + 0.02, wz}, 0.212, 0.212, 18, false, false)
	}

	// Main steam master gate valve halfway up the riser.
	mvY := baseY + 1.05
	m.steel.addBox(mwlhVec3{wx, mvY, wz}, mwlhVec3{0.36, 0.34, 0.36})
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{wx, mvY - 0.20, wz}, mwlhVec3{0, 1, 0}, 0.30, 0.075, 8)
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{wx, mvY + 0.20, wz}, mwlhVec3{0, 1, 0}, 0.30, 0.075, 8)
	mwlhAddHandwheel(m, m.crimson, mwlhVec3{wx, mvY, wz + 0.18}, mwlhVec3{0, 0, 1}, 0.40, 0.24, 5, rng.rangeF(0, 1.2))

	// Top steam wellhead cap & pressure gauge.
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{wx, riserTop, wz}, mwlhVec3{0, 1, 0}, 0.28, 0.075, 8)
	mwlhAddPressureGauge(m, mwlhVec3{wx, riserTop + 0.04, wz}, mwlhVec3{0, 0, 1}, 0.13)

	// High-pressure U-shaped thermal expansion loop pipe arching from riser toward silencer drum.
	loopY := baseY + 1.55
	loopPeakY := baseY + 2.65
	pipeR := 0.11
	bendR := 0.24

	// Horizontal stub from riser to expansion loop start.
	m.aluminum.addCylinder(mwlhVec3{wx + 0.16, loopY, wz}, mwlhVec3{wx + 0.42, loopY, wz}, pipeR, pipeR, 14, false, false)
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{wx + 0.32, loopY, wz}, mwlhVec3{1, 0, 0}, 0.18, 0.055, 8)

	// Upward elbow, vertical leg, top U-arch, downward leg, horizontal entry into silencer.
	el1X := wx + 0.42
	m.aluminum.addPipeArc(mwlhVec3{el1X, loopY + bendR, wz}, mwlhVec3{0, -1, 0}, mwlhVec3{1, 0, 0}, bendR, pipeR, 0, math.Pi*0.5, 8, 12)
	leg1X := el1X + bendR
	m.aluminum.addCylinder(mwlhVec3{leg1X, loopY + bendR, wz}, mwlhVec3{leg1X, loopPeakY - bendR, wz}, pipeR, pipeR, 14, false, false)

	// Top U-bend (180 degrees over the top).
	archMidX := leg1X + bendR
	m.aluminum.addPipeArc(mwlhVec3{archMidX, loopPeakY - bendR, wz}, mwlhVec3{-1, 0, 0}, mwlhVec3{0, 1, 0}, bendR, pipeR, 0, math.Pi, 14, 12)

	leg2X := archMidX + bendR
	m.aluminum.addCylinder(mwlhVec3{leg2X, loopY + bendR, wz}, mwlhVec3{leg2X, loopPeakY - bendR, wz}, pipeR, pipeR, 14, false, false)
	m.aluminum.addPipeArc(mwlhVec3{leg2X + bendR, loopY + bendR, wz}, mwlhVec3{-1, 0, 0}, mwlhVec3{0, -1, 0}, bendR, pipeR, 0, math.Pi*0.5, 8, 12)

	// Horizontal feed pipe into the silencer drum.
	silX, silZ := 0.68, -0.08
	m.aluminum.addCylinder(mwlhVec3{leg2X + bendR, loopY, wz}, mwlhVec3{silX - 0.25, loopY, wz}, pipeR, pipeR, 14, false, false)
	mwlhAddBoltedFlange(m, m.steel, mwlhVec3{leg2X + bendR + 0.08, loopY, wz}, mwlhVec3{1, 0, 0}, 0.17, 0.055, 8)

	// Insulated aluminum-clad vertical steam silencer / muffler drum (right side).
	silR := 0.48
	silBaseY := baseY + 0.22
	silTopY := baseY + 2.95

	// Heavy concrete & steel drum pedestal.
	m.concrete.addCylinder(mwlhVec3{silX, baseY, silZ}, mwlhVec3{silX, silBaseY, silZ}, silR*1.12, silR*1.08, 20, false, true)
	m.aluminum.addCylinder(mwlhVec3{silX, silBaseY, silZ}, mwlhVec3{silX, silTopY, silZ}, silR, silR, 24, true, false)

	// Ribbed seam bands around silencer drum.
	for i := 0; i < 4; i++ {
		by := silBaseY + 0.35 + float64(i)*0.68
		m.darkSteel.addCylinder(mwlhVec3{silX, by - 0.025, silZ}, mwlhVec3{silX, by + 0.025, silZ}, silR+0.022, silR+0.022, 24, false, false)
	}

	// Open ribbed steam exhaust rim & internal conical baffle.
	m.darkSteel.addTorus(mwlhVec3{silX, silTopY, silZ}, mwlhVec3{0, 1, 0}, silR-0.02, 0.045, 24, 8)
	m.darkSteel.addCylinder(mwlhVec3{silX, silTopY - 0.35, silZ}, mwlhVec3{silX, silTopY - 0.05, silZ}, silR*0.62, silR*0.86, 20, true, false)

	// Safety relief vent stack with yellow bonnet valve on rear side of riser.
	ventX, ventZ := wx, wz-0.52
	m.steel.addCylinder(mwlhVec3{wx, mvY + 0.45, wz}, mwlhVec3{ventX, mvY + 0.45, ventZ}, 0.075, 0.075, 12, false, true)
	m.yellow.addCylinder(mwlhVec3{ventX, mvY + 0.35, ventZ}, mwlhVec3{ventX, mvY + 0.72, ventZ}, 0.11, 0.09, 12, true, true)
	mwlhAddHandwheel(m, m.yellow, mwlhVec3{ventX - 0.10, mvY + 0.55, ventZ}, mwlhVec3{-1, 0, 0}, 0.22, 0.14, 4, rng.rangeF(0, 1.2))
	// Tall relief vent pipe rising above silencer with angled rain cap.
	ventTopY := baseY + 3.18
	m.steel.addCylinder(mwlhVec3{ventX, mvY + 0.72, ventZ}, mwlhVec3{ventX, ventTopY, ventZ}, 0.068, 0.068, 12, false, true)
	m.darkSteel.addOrientedBox(mwlhVec3{ventX, ventTopY + 0.09, ventZ}, mwlhVec3{0.22, 0.025, 0.22}, 0, 0.28, 0)

	// Grated service steps and safety yellow handrails when `-cage` is true.
	if opts.Cage {
		stepX := -0.05
		stepBaseZ := 0.72
		stepW := 0.72
		for i := 0; i < 4; i++ {
			sy := baseY + 0.16 + float64(i)*0.22
			sz := stepBaseZ + float64(3-i)*0.16
			m.darkSteel.addBox(mwlhVec3{stepX, sy, sz}, mwlhVec3{stepW, 0.035, 0.15})
		}
		// Top landing grate platform.
		platY := baseY + 0.90
		m.darkSteel.addBox(mwlhVec3{stepX, platY, stepBaseZ - 0.12}, mwlhVec3{stepW + 0.12, 0.045, 0.44})
		// Stringers and support posts.
		for _, sx := range []float64{stepX - stepW*0.5, stepX + stepW*0.5} {
			m.darkSteel.addBeam(mwlhVec3{sx, baseY + 0.04, stepBaseZ + 0.52}, mwlhVec3{sx, platY, stepBaseZ - 0.02}, 0.04, 0.09)
			m.darkSteel.addCylinder(mwlhVec3{sx, baseY, stepBaseZ - 0.28}, mwlhVec3{sx, platY, stepBaseZ - 0.28}, 0.032, 0.032, 8, false, true)
			// Yellow handrail posts and sloped rail.
			m.yellow.addCylinder(mwlhVec3{sx, baseY + 0.06, stepBaseZ + 0.50}, mwlhVec3{sx, baseY + 0.92, stepBaseZ + 0.50}, 0.024, 0.024, 8, false, true)
			m.yellow.addCylinder(mwlhVec3{sx, platY, stepBaseZ - 0.28}, mwlhVec3{sx, platY + 0.88, stepBaseZ - 0.28}, 0.024, 0.024, 8, false, true)
			m.yellow.addCylinder(mwlhVec3{sx, baseY + 0.90, stepBaseZ + 0.50}, mwlhVec3{sx, platY + 0.86, stepBaseZ - 0.28}, 0.024, 0.024, 8, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Deep Mine Shaft Collar Headframe
// ---------------------------------------------------------------------------

func mwlhBuildMineshaft(m *mwlhMats, opts mwlhOptions, rng *mwlhRNG) {
	padW, padD, padH := 2.50, 2.50, 0.26
	baseY := padH

	// Heavy weathered concrete shaft collar foundation framing a recessed central shaft opening.
	curbW := 0.52
	// Left, right, front, back concrete collar curbs around central pit.
	m.concrete.addBox(mwlhVec3{-(padW - curbW) * 0.5, padH * 0.5, 0}, mwlhVec3{curbW, padH, padD})
	m.concrete.addBox(mwlhVec3{(padW - curbW) * 0.5, padH * 0.5, 0}, mwlhVec3{curbW, padH, padD})
	innerW := padW - 2*curbW
	m.concrete.addBox(mwlhVec3{0, padH * 0.5, -(padD - curbW) * 0.5}, mwlhVec3{innerW, padH, curbW})
	m.concrete.addBox(mwlhVec3{0, padH * 0.5, (padD - curbW) * 0.5}, mwlhVec3{innerW, padH, curbW})

	// Dark recessed mine shaft liner floor & side walls.
	m.darkSteel.addBox(mwlhVec3{0, 0.03, 0}, mwlhVec3{innerW, 0.06, innerW})

	// Protective grated steel shaft cover & yellow hazard curb trim when `-cage` is true.
	if opts.Cage {
		grateY := baseY - 0.02
		m.yellow.addBox(mwlhVec3{0, baseY + 0.02, -innerW*0.5 - 0.04}, mwlhVec3{innerW + 0.16, 0.04, 0.08})
		m.yellow.addBox(mwlhVec3{0, baseY + 0.02, innerW*0.5 + 0.04}, mwlhVec3{innerW + 0.16, 0.04, 0.08})
		m.yellow.addBox(mwlhVec3{-innerW*0.5 - 0.04, baseY + 0.02, 0}, mwlhVec3{0.08, 0.04, innerW})
		m.yellow.addBox(mwlhVec3{innerW*0.5 + 0.04, baseY + 0.02, 0}, mwlhVec3{0.08, 0.04, innerW})

		bars := 7
		for i := 0; i < bars; i++ {
			t := -0.45 + 0.90*float64(i)/float64(bars-1)
			m.darkSteel.addBox(mwlhVec3{t * innerW, grateY, 0}, mwlhVec3{0.032, 0.035, innerW})
			m.darkSteel.addBox(mwlhVec3{0, grateY - 0.015, t * innerW}, mwlhVec3{innerW, 0.025, 0.032})
		}
	}

	// 4-post tapered timber headframe tower with steel gusset plates & diagonal X-bracing.
	towerH := 2.95
	topY := baseY + towerH
	botHalfX, botHalfZ := 0.94, 0.72
	topHalfX, topHalfZ := 0.56, 0.42

	botPts := [4]mwlhVec3{
		{-botHalfX, baseY, -botHalfZ},
		{botHalfX, baseY, -botHalfZ},
		{botHalfX, baseY, botHalfZ},
		{-botHalfX, baseY, botHalfZ},
	}
	topPts := [4]mwlhVec3{
		{-topHalfX, topY, -topHalfZ},
		{topHalfX, topY, -topHalfZ},
		{topHalfX, topY, topHalfZ},
		{-topHalfX, topY, topHalfZ},
	}

	for i := 0; i < 4; i++ {
		// Heavy creosoted timber corner post.
		m.timber.addBeam(botPts[i], topPts[i], 0.15, 0.15)
		// Steel base shoe bolted to concrete collar.
		m.darkSteel.addBox(mwlhVec3{botPts[i].x, baseY + 0.08, botPts[i].z}, mwlhVec3{0.22, 0.16, 0.22})
	}

	// Mid-level & upper-level horizontal girt beams + diagonal X-bracing on left and right bays.
	midFrac := 0.46
	midPts := [4]mwlhVec3{}
	for i := 0; i < 4; i++ {
		midPts[i] = botPts[i].add(topPts[i].sub(botPts[i]).scale(midFrac))
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		m.timber.addBeam(midPts[i], midPts[j], 0.10, 0.12)
		m.timber.addBeam(topPts[i], topPts[j], 0.12, 0.14)
	}

	// Diagonal timber X-bracing on the left (-X), right (+X), and back (-Z) faces.
	bracePairs := [][2]int{{0, 3}, {1, 2}, {0, 1}}
	for _, bp := range bracePairs {
		a, b := bp[0], bp[1]
		m.timber.addBeam(botPts[a], midPts[b], 0.075, 0.075)
		m.timber.addBeam(botPts[b], midPts[a], 0.075, 0.075)
		m.timber.addBeam(midPts[a], topPts[b], 0.075, 0.075)
		m.timber.addBeam(midPts[b], topPts[a], 0.075, 0.075)
	}

	// Angled rear backstay struts anchoring the headframe crown to rear thrust blocks (-Z).
	for _, sx := range []float64{-1, 1} {
		foot := mwlhVec3{sx * 0.88, baseY, -1.16}
		crown := mwlhVec3{sx * topHalfX, topY - 0.12, -topHalfZ}
		m.steel.addBeam(foot, crown, 0.11, 0.11)
		m.darkSteel.addBox(mwlhVec3{foot.x, baseY + 0.06, foot.z}, mwlhVec3{0.24, 0.12, 0.24})
	}

	// Steel crown deck & pillow-block bearing beams for twin sheave pulley wheels.
	m.steel.addBox(mwlhVec3{0, topY + 0.05, 0}, mwlhVec3{topHalfX*2 + 0.26, 0.10, topHalfZ*2 + 0.24})

	sheaveY := topY + 0.42
	sheaveR := 0.34
	wheelOffset := rng.rangeF(0, 1.0)
	for _, sx := range []float64{-0.26, 0.26} {
		// Pillow-block bearing pedestals.
		for _, dx := range []float64{-0.09, 0.09} {
			m.darkSteel.addBox(mwlhVec3{sx + dx, topY + 0.26, 0}, mwlhVec3{0.06, 0.34, 0.16})
		}
		// Horizontal axle shaft.
		m.darkSteel.addCylinder(mwlhVec3{sx - 0.13, sheaveY, 0}, mwlhVec3{sx + 0.13, sheaveY, 0}, 0.042, 0.042, 10, true, true)
		// Grooved crimson sheave pulley wheel (double rim + hub + 6 spokes).
		m.crimson.addTorus(mwlhVec3{sx - 0.025, sheaveY, 0}, mwlhVec3{1, 0, 0}, sheaveR, 0.032, 24, 8)
		m.crimson.addTorus(mwlhVec3{sx + 0.025, sheaveY, 0}, mwlhVec3{1, 0, 0}, sheaveR, 0.032, 24, 8)
		m.darkSteel.addCylinder(mwlhVec3{sx - 0.035, sheaveY, 0}, mwlhVec3{sx + 0.035, sheaveY, 0}, sheaveR*0.92, sheaveR*0.92, 20, false, false)
		m.crimson.addCylinder(mwlhVec3{sx - 0.06, sheaveY, 0}, mwlhVec3{sx + 0.06, sheaveY, 0}, 0.095, 0.095, 12, true, true)

		for k := 0; k < 6; k++ {
			ang := wheelOffset + float64(k)/6.0*2.0*math.Pi
			spEnd := mwlhVec3{sx, sheaveY + math.Cos(ang)*(sheaveR-0.02), math.Sin(ang) * (sheaveR - 0.02)}
			m.crimson.addCylinder(mwlhVec3{sx, sheaveY, 0}, spEnd, 0.022, 0.022, 8, false, false)
		}

		// Hoist cable: rear tensioned line from winch direction over sheave and vertically down into shaft.
		m.darkSteel.addCylinder(mwlhVec3{sx, baseY + 0.35, -1.18}, mwlhVec3{sx, sheaveY + sheaveR*0.85, -sheaveR * 0.45}, 0.018, 0.018, 8, true, true)
		m.darkSteel.addCylinder(mwlhVec3{sx, baseY + 0.12, sheaveR * 0.85}, mwlhVec3{sx, sheaveY, sheaveR * 0.85}, 0.018, 0.018, 8, true, true)
	}

	// Suspended ore-skip guide crosshead bail frame hanging in the shaft headframe.
	skipY := baseY + 1.12
	m.steel.addBox(mwlhVec3{0, skipY, sheaveR * 0.85}, mwlhVec3{0.78, 0.10, 0.18})
	m.darkSteel.addBox(mwlhVec3{0, skipY - 0.34, sheaveR * 0.85}, mwlhVec3{0.62, 0.48, 0.42})
	m.steel.addBeam(mwlhVec3{-0.32, skipY, sheaveR * 0.85}, mwlhVec3{-0.30, skipY - 0.34, sheaveR * 0.85}, 0.05, 0.05)
	m.steel.addBeam(mwlhVec3{0.32, skipY, sheaveR * 0.85}, mwlhVec3{0.30, skipY - 0.34, sheaveR * 0.85}, 0.05, 0.05)

	// Industrial warning beacon lantern mounted on top crown post + control box on front post.
	beaconPos := mwlhVec3{topHalfX + 0.06, topY + 0.14, topHalfZ + 0.04}
	m.darkSteel.addCylinder(beaconPos, beaconPos.add(mwlhVec3{0, 0.12, 0}), 0.075, 0.068, 12, true, true)
	m.emissive.addSphere(beaconPos.add(mwlhVec3{0, 0.21, 0}), 0.078, 10, 14)
	m.yellow.addTorus(beaconPos.add(mwlhVec3{0, 0.21, 0}), mwlhVec3{0, 1, 0}, 0.095, 0.012, 14, 6)

	// Side electrical junction box with emissive status lamp.
	boxPos := mwlhVec3{botHalfX - 0.06, baseY + 1.18, botHalfZ - 0.04}
	m.steel.addBox(boxPos, mwlhVec3{0.24, 0.34, 0.18})
	m.emissive.addSphere(boxPos.add(mwlhVec3{0, 0.08, 0.10}), 0.028, 8, 10)
}

// ---------------------------------------------------------------------------
// Scaling, Grounding, Scene Assembly & Atomic GLB Export
// ---------------------------------------------------------------------------

func mwlhNormalizeAndScale(m *mwlhMats, targetW, targetD, targetH float64) {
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

func mwlhBuildScene(opts mwlhOptions) (*scenemodel.Built, mwlhReport, error) {
	mats := mwlhNewMats()
	rng := mwlhNewRNG(opts.Seed)

	switch opts.Style {
	case "oil":
		mwlhBuildOil(mats, opts, rng)
	case "geothermal":
		mwlhBuildGeothermal(mats, opts, rng)
	case "mineshaft":
		mwlhBuildMineshaft(mats, opts, rng)
	default:
		return nil, mwlhReport{}, fmt.Errorf("gen mesh wellhead: unsupported style %q", opts.Style)
	}

	mwlhNormalizeAndScale(mats, opts.Width, opts.Depth, opts.Height)

	type matDef struct {
		sub *mwlhSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "wellhead_steel",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.36, Z: 0.42, W: 1.0},
				Metallic:  0.65,
				Roughness: 0.42,
			},
		},
		{
			sub: mats.darkSteel,
			mat: scenemodel.Material{
				Name:        "wellhead_dark_steel",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Metallic:    0.78,
				Roughness:   0.46,
			},
		},
		{
			sub: mats.yellow,
			mat: scenemodel.Material{
				Name:      "wellhead_yellow",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.08, W: 1.0},
				Metallic:  0.25,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.crimson,
			mat: scenemodel.Material{
				Name:      "wellhead_crimson",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.11, Z: 0.11, W: 1.0},
				Metallic:  0.35,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.aluminum,
			mat: scenemodel.Material{
				Name:        "wellhead_aluminum",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
				Metallic:    0.86,
				Roughness:   0.28,
			},
		},
		{
			sub: mats.concrete,
			mat: scenemodel.Material{
				Name:      "wellhead_concrete",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.53, Z: 0.50, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.timber,
			mat: scenemodel.Material{
				Name:      "wellhead_timber",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.23, Z: 0.14, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.82,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "wellhead_emissive",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.68, Z: 0.18, W: 1.0},
				Metallic:  0.10,
				Roughness: 0.18,
				Emissive:  math3d.Vec3{X: 0.95, Y: 0.52, Z: 0.08},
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
				Indices:   authorwinding.FaceOutward(md.sub.positions, md.sub.normals, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "wellhead_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mwlhReport{}, fmt.Errorf("gen mesh wellhead: build scene graph: %w", err)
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

	rep := mwlhReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Cage:      opts.Cage,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwlhCleanVec3(bMin),
		BoundsMax: mwlhCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwlhWriteGLB(outPath string, opts mwlhOptions) (mwlhReport, error) {
	built, rep, err := mwlhBuildScene(opts)
	if err != nil {
		return mwlhReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwlhReport{}, fmt.Errorf("gen mesh wellhead: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwlhReport{}, fmt.Errorf("gen mesh wellhead: mkdir: %w", err)
	}
	if err := mwlhWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwlhReport{}, fmt.Errorf("gen mesh wellhead: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwlhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwellhead-*.tmp")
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
