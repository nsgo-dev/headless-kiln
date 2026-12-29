package meshlu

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
	mlggcDefaultStyle    = "bellhop"
	mlggcDefaultLength   = 1.22
	mlggcDefaultWidth    = 0.66
	mlggcDefaultHeight   = 1.92
	mlggcDefaultLuggage  = 2
	mlggcDefaultMaterial = "auto"
	mlggcDefaultSeed     = int64(1)
)

var MeshluggagecartCommand = &clikit.Command{
	Name:    "meshluggagecart",
	Summary: "Generate procedural luggage cart GLBs (bellhop birdcage, airport nesting trolley, vintage platform cart) with optional stacked suitcases",
	Define:  mlggcDefine,
}

type mlggcOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Luggage  int
	Material string
	Seed     int64
}

type mlggcReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Luggage   int        `json:"luggage"`
	Material  string     `json:"material"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mlggcResult struct {
	clikit.Result
	mlggcReport
}

func mlggcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		luggage  int
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlggcDefaultStyle, "cart `style`: bellhop, airport, or vintage")
	fs.Float64Var(&length, "length", mlggcDefaultLength, "overall cart `length` along Z in meters (> 0)")
	fs.Float64Var(&width, "width", mlggcDefaultWidth, "overall cart `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", mlggcDefaultHeight, "overall cart `height` along Y in meters (> 0)")
	fs.IntVar(&luggage, "luggage", mlggcDefaultLuggage, "number of stacked suitcases/trunks on the deck (0..4)")
	fs.StringVar(&material, "material", mlggcDefaultMaterial, "frame material `preset`: auto, brass, chrome, aluminum, bronze, or aged")
	fs.Int64Var(&seed, "seed", mlggcDefaultSeed, "deterministic PRNG `seed` for luggage layout and caster angle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh luggagecart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh luggagecart needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "bellhop", "airport", "vintage":
		default:
			return clikit.Usagef("-style must be bellhop, airport, or vintage, got %q", style)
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
		if luggage < 0 || luggage > 4 {
			return clikit.Usagef("-luggage must be in [0, 4], got %d", luggage)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "brass", "chrome", "aluminum", "bronze", "aged":
		default:
			return clikit.Usagef("-material must be auto, brass, chrome, aluminum, bronze, or aged, got %q", material)
		}

		opts := mlggcOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Luggage:  luggage,
			Material: material,
			Seed:     seed,
		}

		rep, err := mlggcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlggcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshluggagecart"},
			mlggcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, width=%.2f, height=%.2f, luggage=%d, material=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Height, rep.Luggage, rep.Material, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mlggcRNG struct {
	state uint64
}

func mlggcNewRNG(seed int64) *mlggcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mlggcRNG{state: s}
}

func (r *mlggcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlggcRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mlggcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mlggcVec3 struct {
	x, y, z float64
}

func (v mlggcVec3) add(o mlggcVec3) mlggcVec3 { return mlggcVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mlggcVec3) sub(o mlggcVec3) mlggcVec3 { return mlggcVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mlggcVec3) scale(s float64) mlggcVec3 { return mlggcVec3{v.x * s, v.y * s, v.z * s} }
func (v mlggcVec3) dot(o mlggcVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mlggcVec3) cross(o mlggcVec3) mlggcVec3 {
	return mlggcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mlggcVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mlggcVec3) norm() mlggcVec3 {
	l := v.len()
	if l < 1e-12 {
		return mlggcVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mlggcOrthoBasis(dir mlggcVec3) (mlggcVec3, mlggcVec3) {
	d := dir.norm()
	ref := mlggcVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mlggcVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mlggcRotateEuler(p mlggcVec3, yaw, pitch, roll float64) mlggcVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mlggcVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mlggcRotateY(p mlggcVec3, yaw float64) mlggcVec3 {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mlggcVec3{
		x: p.x*cy + p.z*sy,
		y: p.y,
		z: -p.x*sy + p.z*cy,
	}
}

func mlggcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mlggcCleanVec3(v [3]float64) [3]float64 {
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

type mlggcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mlggcSubmesh) addVert(p, n mlggcVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mlggcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mlggcSubmesh) addQuad(p0, p1, p2, p3, n mlggcVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mlggcSubmesh) addBox(center, size mlggcVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mlggcSubmesh) addOrientedBox(center, size mlggcVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	type face struct {
		pts [4]mlggcVec3
		n   mlggcVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{
			pts: [4]mlggcVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mlggcVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		// -Z back
		{
			pts: [4]mlggcVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mlggcVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		// +X right
		{
			pts: [4]mlggcVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mlggcVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		// -X left
		{
			pts: [4]mlggcVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mlggcVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		// +Y top
		{
			pts: [4]mlggcVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mlggcVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		// -Y bottom
		{
			pts: [4]mlggcVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mlggcVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mlggcRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mlggcVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mlggcRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mlggcSubmesh) addBeam(p0, p1 mlggcVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mlggcOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mlggcVec3) [4]mlggcVec3 {
		return [4]mlggcVec3{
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

func (s *mlggcSubmesh) addCylinder(p0, p1 mlggcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mlggcOrthoBasis(d)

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

func (s *mlggcSubmesh) addSphere(center mlggcVec3, r float64, stacks, slices int) {
	if r <= 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	rings := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mlggcVec3{sp * ct, cp, sp * st}
			p := center.add(n.scale(r))
			ring[j] = s.addVert(p, n, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			if i > 0 {
				s.addTri(a, d, b)
			}
			if i < stacks-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

// addTorus adds a torus centered at center whose hole axis is axis.
func (s *mlggcSubmesh) addTorus(center, axis mlggcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	a := axis.norm()
	u, v := mlggcOrthoBasis(a)

	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(radDir.scale(majorR))

		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radDir.scale(cp).add(a.scale(sp)).norm()
			p := ringCenter.add(n.scale(minorR))
			ring[j] = s.addVert(p, n, tu, tv)
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a0 := rings[i][j]
			a1 := rings[i+1][j]
			b1 := rings[i+1][j+1]
			b0 := rings[i][j+1]
			s.addTri(a0, a1, b1)
			s.addTri(a0, b1, b0)
		}
	}
}

// addTubePath sweeps a circular tube of radius r along a 3D polyline using parallel transport.
func (s *mlggcSubmesh) addTubePath(pts []mlggcVec3, r float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || r <= 1e-6 || segs < 4 {
		return
	}
	// Filter near-duplicate consecutive points.
	clean := make([]mlggcVec3, 0, len(pts))
	clean = append(clean, pts[0])
	for i := 1; i < len(pts); i++ {
		if pts[i].sub(clean[len(clean)-1]).len() > 1e-6 {
			clean = append(clean, pts[i])
		}
	}
	nPts := len(clean)
	if nPts < 2 {
		return
	}

	tangents := make([]mlggcVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = clean[1].sub(clean[0]).norm()
		case i == nPts-1:
			tangents[i] = clean[nPts-1].sub(clean[nPts-2]).norm()
		default:
			t0 := clean[i].sub(clean[i-1]).norm()
			t1 := clean[i+1].sub(clean[i]).norm()
			avg := t0.add(t1)
			if avg.len() < 1e-6 {
				tangents[i] = t0
			} else {
				tangents[i] = avg.norm()
			}
		}
	}

	uFrames := make([]mlggcVec3, nPts)
	vFrames := make([]mlggcVec3, nPts)
	uFrames[0], vFrames[0] = mlggcOrthoBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevU := uFrames[i-1]
		proj := prevU.sub(t.scale(prevU.dot(t)))
		if proj.len() < 1e-5 {
			uFrames[i], vFrames[i] = mlggcOrthoBasis(t)
		} else {
			uFrames[i] = proj.norm()
			vFrames[i] = t.cross(uFrames[i]).norm()
		}
	}

	rings := make([][]uint32, nPts)
	accumLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			accumLen += clean[i].sub(clean[i-1]).len()
		}
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := uFrames[i].scale(ca).add(vFrames[i].scale(sa)).norm()
			p := clean[i].add(n.scale(r))
			ring[j] = s.addVert(p, n, tu, accumLen)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			s.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			s.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart {
		n0 := tangents[0].scale(-1)
		cIdx := s.addVert(clean[0], n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := uFrames[0].scale(ca).add(vFrames[0].scale(sa))
			capRing[j] = s.addVert(clean[0].add(rad.scale(r)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			s.addTri(cIdx, capRing[j+1], capRing[j])
		}
	}
	if capEnd {
		last := nPts - 1
		n1 := tangents[last]
		cIdx := s.addVert(clean[last], n1, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := uFrames[last].scale(ca).add(vFrames[last].scale(sa))
			capRing[j] = s.addVert(clean[last].add(rad.scale(r)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			s.addTri(cIdx, capRing[j], capRing[j+1])
		}
	}
}

// addRoundedRectLoop builds a closed horizontal rounded-rectangle perimeter loop of points.
func mlggcRoundedRectPoints(y, halfW, halfL, cornerR float64, cornerSegs int) []mlggcVec3 {
	r := mlggcClamp(cornerR, 1e-4, math.Min(halfW, halfL)*0.95)
	cx := halfW - r
	cz := halfL - r

	type corner struct {
		x, z, a0, a1 float64
	}
	corners := []corner{
		{cx, cz, 0, math.Pi * 0.5},
		{-cx, cz, math.Pi * 0.5, math.Pi},
		{-cx, -cz, math.Pi, math.Pi * 1.5},
		{cx, -cz, math.Pi * 1.5, math.Pi * 2.0},
	}

	pts := make([]mlggcVec3, 0, 4*(cornerSegs+1)+1)
	for _, c := range corners {
		for i := 0; i <= cornerSegs; i++ {
			t := float64(i) / float64(cornerSegs)
			ang := c.a0 + (c.a1-c.a0)*t
			pts = append(pts, mlggcVec3{
				x: c.x + r*math.Cos(ang),
				y: y,
				z: c.z + r*math.Sin(ang),
			})
		}
	}
	pts = append(pts, pts[0])
	return pts
}

// addRoundedSlab extrudes a horizontal rounded-rectangle prism between yBot and yTop.
func (s *mlggcSubmesh) addRoundedSlab(yBot, yTop, halfW, halfL, cornerR float64, cornerSegs int) {
	if yTop <= yBot+1e-6 || halfW <= 1e-5 || halfL <= 1e-5 {
		return
	}
	loop := mlggcRoundedRectPoints(yBot, halfW, halfL, cornerR, cornerSegs)
	n := len(loop) - 1
	if n < 4 {
		return
	}
	h := yTop - yBot

	// Side walls
	for i := 0; i < n; i++ {
		p0 := loop[i]
		p1 := loop[i+1]
		edge := p1.sub(p0)
		eLen := edge.len()
		if eLen < 1e-7 {
			continue
		}
		// Loop winds CCW in XZ (viewed from +Y), so outward normal is (edge.z, 0, -edge.x).
		outN := mlggcVec3{edge.z, 0, -edge.x}.norm()
		p0Top := mlggcVec3{p0.x, yTop, p0.z}
		p1Top := mlggcVec3{p1.x, yTop, p1.z}
		s.addQuad(p1, p0, p0Top, p1Top, outN, eLen, 0, 0, h)
	}

	// Top cap (+Y)
	topCenter := s.addVert(mlggcVec3{0, yTop, 0}, mlggcVec3{0, 1, 0}, 0.5, 0.5)
	topRing := make([]uint32, n+1)
	for i := 0; i <= n; i++ {
		p := loop[i]
		u := 0.5 + p.x/(2*halfW)
		v := 0.5 + p.z/(2*halfL)
		topRing[i] = s.addVert(mlggcVec3{p.x, yTop, p.z}, mlggcVec3{0, 1, 0}, u, v)
	}
	for i := 0; i < n; i++ {
		s.addTri(topCenter, topRing[i+1], topRing[i])
	}

	// Bottom cap (-Y)
	botCenter := s.addVert(mlggcVec3{0, yBot, 0}, mlggcVec3{0, -1, 0}, 0.5, 0.5)
	botRing := make([]uint32, n+1)
	for i := 0; i <= n; i++ {
		p := loop[i]
		u := 0.5 + p.x/(2*halfW)
		v := 0.5 + p.z/(2*halfL)
		botRing[i] = s.addVert(mlggcVec3{p.x, yBot, p.z}, mlggcVec3{0, -1, 0}, u, v)
	}
	for i := 0; i < n; i++ {
		s.addTri(botCenter, botRing[i], botRing[i+1])
	}
}

// ---------------------------------------------------------------------------
// Submesh Container & Shared Assemblies
// ---------------------------------------------------------------------------

type mlggcMeshes struct {
	frame   *mlggcSubmesh // Primary tubular metal frame (brass / chrome / aluminum / bronze / aged)
	accent  *mlggcSubmesh // Hardware, caster forks, wheel hubs, latches, rivets, brake rod
	deck    *mlggcSubmesh // Plush red carpet / ribbed terminal platform / oiled oak planks
	rubber  *mlggcSubmesh // Wrap-around perimeter bumper, pneumatic tires, handle grips
	lugPri  *mlggcSubmesh // Primary luggage bodies (leather / hardshell / steamer trunk)
	lugSec  *mlggcSubmesh // Secondary luggage bodies (contrasting suitcase / carry-on)
	lugTrim *mlggcSubmesh // Straps, travel stickers, baggage tags, placard trim
}

func mlggcNewMeshes() *mlggcMeshes {
	return &mlggcMeshes{
		frame:   &mlggcSubmesh{},
		accent:  &mlggcSubmesh{},
		deck:    &mlggcSubmesh{},
		rubber:  &mlggcSubmesh{},
		lugPri:  &mlggcSubmesh{},
		lugSec:  &mlggcSubmesh{},
		lugTrim: &mlggcSubmesh{},
	}
}

// mlggcAddCasterWheel builds a swivel or fixed caster wheel whose tire bottom sits strictly at y=0.
func mlggcAddCasterWheel(m *mlggcMeshes, mountPos mlggcVec3, wheelR, tireW, mountY, swivelYaw float64, swivel bool) {
	// Tire bottom at y=0 => axle center at y=wheelR.
	minorR := math.Min(tireW*0.48, wheelR*0.36)
	majorR := wheelR - minorR
	if majorR < minorR*0.6 {
		majorR = wheelR * 0.65
		minorR = wheelR * 0.35
	}

	trailOffset := 0.0
	if swivel {
		trailOffset = -wheelR * 0.32
	}
	axleLocal := mlggcVec3{0, wheelR, trailOffset}
	axleCenter := mlggcVec3{mountPos.x, 0, mountPos.z}.add(mlggcRotateY(axleLocal, swivelYaw))
	axleAxis := mlggcRotateY(mlggcVec3{1, 0, 0}, swivelYaw).norm()

	// Rubber pneumatic tire (torus) + solid inner rim web.
	m.rubber.addTorus(axleCenter, axleAxis, majorR, minorR, 20, 10)
	hubR := majorR * 0.88
	halfHubW := tireW * 0.34
	m.accent.addCylinder(
		axleCenter.sub(axleAxis.scale(halfHubW)),
		axleCenter.add(axleAxis.scale(halfHubW)),
		hubR, hubR, 16, true, true,
	)
	// Center hubcap boss & axle bolt.
	bossW := tireW * 0.56
	m.frame.addCylinder(
		axleCenter.sub(axleAxis.scale(bossW)),
		axleCenter.add(axleAxis.scale(bossW)),
		hubR*0.36, hubR*0.36, 12, true, true,
	)

	// Caster fork yoke + swivel top plate.
	topPlateY := mountY - 0.008
	plateSize := math.Max(wheelR*0.72, 0.055)
	m.accent.addBox(mlggcVec3{mountPos.x, topPlateY, mountPos.z}, mlggcVec3{plateSize, 0.014, plateSize})

	kingpinTop := mlggcVec3{mountPos.x, topPlateY - 0.007, mountPos.z}
	kingpinBot := mlggcVec3{mountPos.x, topPlateY - 0.028, mountPos.z}
	m.accent.addCylinder(kingpinTop, kingpinBot, plateSize*0.24, plateSize*0.28, 12, true, true)

	forkSpread := tireW*0.58 + 0.008
	forkThick := math.Max(wheelR*0.10, 0.007)
	for _, side := range []float64{-1, 1} {
		topArm := kingpinBot.add(axleAxis.scale(side * forkSpread * 0.65))
		midArm := axleCenter.add(mlggcVec3{0, wheelR * 0.35, 0}).add(axleAxis.scale(side * forkSpread))
		botArm := axleCenter.add(axleAxis.scale(side * forkSpread))
		m.accent.addBeam(topArm, midArm, forkThick, forkThick*1.6)
		m.accent.addBeam(midArm, botArm, forkThick, forkThick*1.5)
	}
	// Axle bolt across fork legs.
	boltHalf := forkSpread + forkThick*0.9
	m.accent.addCylinder(
		axleCenter.sub(axleAxis.scale(boltHalf)),
		axleCenter.add(axleAxis.scale(boltHalf)),
		wheelR*0.11, wheelR*0.11, 10, true, true,
	)
}

// mlggcAddSpokedWheel builds a vintage cast-iron spoked wheel with rubber tire resting at y=0.
func mlggcAddSpokedWheel(m *mlggcMeshes, axleCenter mlggcVec3, wheelR, tireW float64, spokes int) {
	axleAxis := mlggcVec3{1, 0, 0}
	minorR := math.Min(tireW*0.48, wheelR*0.20)
	majorR := wheelR - minorR

	// Outer vulcanized rubber tire.
	m.rubber.addTorus(axleCenter, axleAxis, majorR, minorR, 24, 10)
	// Inner cast-iron rim band.
	rimMajor := majorR - minorR*0.85
	rimMinor := minorR * 0.55
	m.accent.addTorus(axleCenter, axleAxis, rimMajor, rimMinor, 24, 8)
	// Central hub.
	hubR := wheelR * 0.22
	m.accent.addCylinder(
		axleCenter.sub(axleAxis.scale(tireW*0.62)),
		axleCenter.add(axleAxis.scale(tireW*0.62)),
		hubR, hubR, 14, true, true,
	)
	m.frame.addCylinder(
		axleCenter.sub(axleAxis.scale(tireW*0.72)),
		axleCenter.add(axleAxis.scale(tireW*0.72)),
		hubR*0.45, hubR*0.45, 10, true, true,
	)
	// Radial iron spokes.
	spokeR := math.Max(wheelR*0.038, 0.005)
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2.0 * math.Pi
		dir := mlggcVec3{0, math.Cos(ang), math.Sin(ang)}
		p0 := axleCenter.add(dir.scale(hubR * 0.8))
		p1 := axleCenter.add(dir.scale(rimMajor))
		m.accent.addCylinder(p0, p1, spokeR, spokeR*0.85, 8, false, false)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Grand Hotel Polished Brass Birdcage Bellhop Trolley
// ---------------------------------------------------------------------------

func mlggcBuildBellhop(m *mlggcMeshes, opts mlggcOptions, rng *mlggcRNG) {
	W, L, H := opts.Width, opts.Length, opts.Height
	halfW, halfL := W*0.5, L*0.5

	// Wheel & deck vertical stack.
	wheelR := mlggcClamp(math.Min(math.Min(W, L)*0.15, H*0.085), 0.045, 0.105)
	tireW := wheelR * 0.44
	deckBot := wheelR*2.0 + 0.032
	deckThick := mlggcClamp(H*0.042, 0.045, 0.09)
	deckTop := deckBot + deckThick

	// Undercarriage frame rails & 4 caster wheels (2 fixed front, 2 swivel rear).
	wheelInsetX := math.Max(halfW*0.68, halfW-wheelR-0.05)
	wheelInsetZ := math.Max(halfL*0.68, halfL-wheelR-0.07)
	for _, sx := range []float64{-1, 1} {
		// Longitudinal steel undercarriage rail.
		m.accent.addBox(
			mlggcVec3{sx * wheelInsetX, deckBot - 0.012, 0},
			mlggcVec3{0.036, 0.024, wheelInsetZ * 2.05},
		)
	}
	for _, sz := range []float64{-1, 1} {
		m.accent.addBox(
			mlggcVec3{0, deckBot - 0.012, sz * wheelInsetZ},
			mlggcVec3{wheelInsetX * 2.05, 0.024, 0.036},
		)
	}

	// Front wheels (+Z) fixed straight; rear wheels (-Z) swivel with seed-varied yaw.
	for _, sx := range []float64{-1, 1} {
		mlggcAddCasterWheel(m, mlggcVec3{sx * wheelInsetX, 0, wheelInsetZ}, wheelR, tireW, deckBot, 0, false)
		rearYaw := rng.rangeF(-0.38, 0.38)
		mlggcAddCasterWheel(m, mlggcVec3{sx * wheelInsetX, 0, -wheelInsetZ}, wheelR, tireW, deckBot, rearYaw, true)
	}

	// Wrap-around black rubber bumper (outermost footprint = exactly [-W/2..W/2] x [-L/2..L/2]).
	bumperR := mlggcClamp(deckThick*0.42, 0.016, 0.032)
	cornerR := mlggcClamp(math.Min(W, L)*0.14, bumperR*1.5, 0.11)
	bumperLoop := mlggcRoundedRectPoints(deckBot+deckThick*0.48, halfW-bumperR, halfL-bumperR, cornerR, 6)
	m.rubber.addTubePath(bumperLoop, bumperR, 12, false, false)

	// Structural wooden/metal deck base inset cleanly inside bumper.
	deckHalfW := math.Max(halfW-bumperR*1.55, W*0.35)
	deckHalfL := math.Max(halfL-bumperR*1.55, L*0.35)
	m.accent.addRoundedSlab(deckBot, deckTop-0.012, deckHalfW, deckHalfL, cornerR*0.85, 6)

	// Plush carpeted deck inset on top of base.
	carpetTop := deckTop + 0.008
	m.deck.addRoundedSlab(deckTop-0.012, carpetTop, deckHalfW*0.97, deckHalfL*0.97, cornerR*0.80, 6)

	// Decorative brass perimeter carpet trim molding.
	trimR := mlggcClamp(bumperR*0.34, 0.005, 0.011)
	trimLoop := mlggcRoundedRectPoints(carpetTop-trimR*0.3, deckHalfW-trimR, deckHalfL-trimR, cornerR*0.82, 6)
	m.frame.addTubePath(trimLoop, trimR, 10, false, false)

	// Arched Tubular Brass Birdcage Superstructure.
	tubeR := mlggcClamp(math.Min(W, L)*0.028, 0.012, 0.024)
	postX := deckHalfW - tubeR*2.2
	postZ := deckHalfL - tubeR*2.2
	if postX < W*0.25 {
		postX = W * 0.25
	}
	if postZ < L*0.25 {
		postZ = L * 0.25
	}

	// Reserve headroom for the finial spire & ball so total height hits exact H.
	finialBallR := mlggcClamp(tubeR*2.15, 0.026, 0.048)
	finialNeckH := finialBallR * 1.15
	archApexY := H - finialBallR*2.0 - finialNeckH + tubeR*0.4
	if archApexY < carpetTop+0.4 {
		archApexY = carpetTop + (H-carpetTop)*0.82
		finialBallR = (H - archApexY) * 0.35
		finialNeckH = (H - archApexY) * 0.30
	}

	// Spring line where vertical posts curve into the domed birdcage arches.
	archRise := math.Min(postX*1.15, (archApexY-carpetTop)*0.34)
	springY := archApexY - archRise

	// Build front (+postZ) and rear (-postZ) arches sweeping from (-postX, carpetTop) up over (0, archApexY) to (+postX, carpetTop).
	buildArchPts := func(z float64) []mlggcVec3 {
		pts := make([]mlggcVec3, 0, 23)
		pts = append(pts, mlggcVec3{-postX, carpetTop, z})
		pts = append(pts, mlggcVec3{-postX, carpetTop + (springY-carpetTop)*0.5, z})
		archSegs := 18
		for i := 0; i <= archSegs; i++ {
			ang := math.Pi - float64(i)/float64(archSegs)*math.Pi // pi -> 0
			x := postX * math.Cos(ang)
			y := springY + archRise*math.Sin(ang)
			pts = append(pts, mlggcVec3{x, y, z})
		}
		pts = append(pts, mlggcVec3{postX, carpetTop + (springY-carpetTop)*0.5, z})
		pts = append(pts, mlggcVec3{postX, carpetTop, z})
		return pts
	}
	m.frame.addTubePath(buildArchPts(postZ), tubeR, 14, true, true)
	m.frame.addTubePath(buildArchPts(-postZ), tubeR, 14, true, true)

	// Base flanged brass sockets at all 4 post feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			foot := mlggcVec3{sx * postX, carpetTop, sz * postZ}
			m.frame.addCylinder(foot, foot.add(mlggcVec3{0, tubeR * 2.2, 0}), tubeR*1.85, tubeR*1.30, 14, true, true)
		}
	}

	// Curved upper crown ribs connecting left/right spring points along Z and arching gently up to the central finial.
	for _, sx := range []float64{-1, 1} {
		// Lower side retaining rail (keeps tall bags from sliding off sideways).
		lowY := carpetTop + (springY-carpetTop)*0.16
		m.frame.addCylinder(
			mlggcVec3{sx * postX, lowY, -postZ},
			mlggcVec3{sx * postX, lowY, postZ},
			tubeR*0.78, tubeR*0.78, 12, false, false,
		)
		// Upper shoulder rail connecting front and rear posts at springY.
		m.frame.addCylinder(
			mlggcVec3{sx * postX, springY, -postZ},
			mlggcVec3{sx * postX, springY, postZ},
			tubeR*0.86, tubeR*0.86, 12, false, false,
		)
		// Decorative collar rings at the shoulder joints.
		for _, sz := range []float64{-1, 1} {
			m.accent.addSphere(mlggcVec3{sx * postX, springY, sz * postZ}, tubeR*1.28, 8, 12)
		}
		// Curved mid-dome arch rib from (-postZ, springY) to (0, archApexY) to (+postZ, springY) bowed inward in X.
		ribPts := make([]mlggcVec3, 0, 15)
		for i := 0; i <= 14; i++ {
			t := float64(i) / 14.0
			ang := t * math.Pi
			z := -postZ + 2.0*postZ*t
			x := sx * postX * (0.58 + 0.42*math.Abs(math.Cos(ang)))
			y := springY + archRise*0.62*math.Sin(ang)
			ribPts = append(ribPts, mlggcVec3{x, y, z})
		}
		m.frame.addTubePath(ribPts, tubeR*0.68, 10, true, true)
	}

	// Top central garment crossbar (running along Z between front & rear arch apices).
	garmentR := tubeR * 1.05
	m.frame.addCylinder(
		mlggcVec3{0, archApexY, -postZ},
		mlggcVec3{0, archApexY, postZ},
		garmentR, garmentR, 14, true, true,
	)
	// Decorative brass collar rings on the garment bar for coat hangers.
	for _, zFrac := range []float64{-0.72, -0.36, 0.36, 0.72} {
		m.accent.addTorus(mlggcVec3{0, archApexY, postZ * zFrac}, mlggcVec3{0, 0, 1}, garmentR*1.08, garmentR*0.26, 14, 8)
	}

	// Turned brass central finial spire & top finial ball (top sits strictly at Y = H).
	finialBaseY := archApexY + garmentR*0.65
	finialBallCenterY := H - finialBallR
	m.frame.addCylinder(
		mlggcVec3{0, archApexY - garmentR*0.3, 0},
		mlggcVec3{0, finialBaseY + (finialBallCenterY-finialBaseY)*0.35, 0},
		tubeR*1.55, tubeR*0.95, 16, true, true,
	)
	m.frame.addCylinder(
		mlggcVec3{0, finialBaseY + (finialBallCenterY-finialBaseY)*0.35, 0},
		mlggcVec3{0, finialBallCenterY - finialBallR*0.75, 0},
		tubeR*0.95, tubeR*0.58, 16, true, true,
	)
	m.frame.addSphere(mlggcVec3{0, finialBallCenterY, 0}, finialBallR, 14, 20)

	// Rear push handle crossbar + front decorative hotel crest plaque.
	pushY := mlggcClamp(carpetTop+(springY-carpetTop)*0.58, carpetTop+0.45, springY-0.08)
	m.frame.addCylinder(
		mlggcVec3{-postX, pushY, -postZ},
		mlggcVec3{postX, pushY, -postZ},
		tubeR*0.92, tubeR*0.92, 12, false, false,
	)
	// Front arch hotel crest plate.
	crestY := archApexY - archRise*0.32
	m.accent.addBox(mlggcVec3{0, crestY, postZ}, mlggcVec3{postX * 0.56, archRise * 0.24, tubeR * 1.15})

	// Optional stacked vintage suitcases on the carpeted deck.
	if opts.Luggage > 0 {
		mlggcAddBellhopLuggage(m, carpetTop, postX*1.76, postZ*1.72, archApexY-carpetTop-0.14, opts.Luggage, rng)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Modern Airport Terminal 3-Wheel Nesting Aluminum Baggage Trolley
// ---------------------------------------------------------------------------

func mlggcBuildAirport(m *mlggcMeshes, opts mlggcOptions, rng *mlggcRNG) {
	W, L, H := opts.Width, opts.Length, opts.Height
	halfW, halfL := W*0.5, L*0.5

	// 3-wheel layout: 1 heavy front swivel wheel (+Z center), 2 rear fixed wheels (-Z left/right).
	wheelR := mlggcClamp(math.Min(math.Min(W, L)*0.15, H*0.095), 0.05, 0.105)
	tireW := wheelR * 0.42
	chassisY := wheelR*2.0 + 0.028

	tubeR := mlggcClamp(math.Min(W, L)*0.026, 0.012, 0.022)
	rearWheelX := halfW - tireW*0.65 - tubeR*1.4
	if rearWheelX < W*0.30 {
		rearWheelX = W * 0.30
	}
	rearWheelZ := -halfL + wheelR + 0.06
	frontWheelZ := halfL - wheelR - 0.08

	// Wheels.
	frontYaw := rng.rangeF(-0.30, 0.30)
	mlggcAddCasterWheel(m, mlggcVec3{0, 0, frontWheelZ}, wheelR, tireW, chassisY, frontYaw, true)
	for _, sx := range []float64{-1, 1} {
		mlggcAddCasterWheel(m, mlggcVec3{sx * rearWheelX, 0, rearWheelZ}, wheelR, tireW, chassisY, 0, false)
	}

	// Tapered nesting tubular aluminum chassis (wider at rear, narrower at front nose).
	rearX := halfW - tubeR
	frontX := math.Max(halfW*0.56, wheelR*1.2)
	noseZ := halfL - tubeR*1.8
	rearBaseZ := -halfL + tubeR*2.2
	handleZ := -halfL + tubeR*1.4
	handleY := H - tubeR*1.25

	// Continuous swept left & right aluminum side frames: front nose -> low deck rail -> sweeping upright to push handle.
	for _, sx := range []float64{-1, 1} {
		pts := []mlggcVec3{
			{sx * frontX * 0.65, chassisY + 0.02, noseZ},
			{sx * frontX, chassisY + 0.015, noseZ - 0.08},
			{sx * (frontX + (rearX-frontX)*0.45), chassisY, 0},
			{sx * rearX, chassisY + 0.01, rearBaseZ + 0.14},
			{sx * rearX, chassisY + 0.10, rearBaseZ + 0.04},
			{sx * rearX, chassisY + (handleY-chassisY)*0.48, rearBaseZ - 0.01},
			{sx * rearX, handleY, handleZ},
		}
		m.frame.addTubePath(pts, tubeR, 14, true, true)
	}

	// Front curved rubber nose bumper (reaches +halfL).
	bumperR := tubeR * 1.35
	nosePts := make([]mlggcVec3, 0, 11)
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		ang := -math.Pi*0.42 + t*math.Pi*0.84
		x := frontX * 0.96 * math.Sin(ang)
		z := (noseZ - 0.07) + (halfL-bumperR-(noseZ-0.07))*math.Cos(ang)
		nosePts = append(nosePts, mlggcVec3{x, chassisY + 0.02, z})
	}
	m.rubber.addTubePath(nosePts, bumperR, 12, true, true)

	// Rear wheel bumper guards (reaching ±halfW and -halfL).
	for _, sx := range []float64{-1, 1} {
		m.rubber.addBox(
			mlggcVec3{sx * (halfW - 0.016), chassisY + 0.02, rearBaseZ + 0.02},
			mlggcVec3{0.032, 0.048, 0.12},
		)
	}

	// Slatted aluminum & non-slip rubber cargo platform (slightly tilted back for stability).
	deckTop := chassisY + tubeR*1.65
	deckZ0 := rearBaseZ + 0.10
	deckZ1 := noseZ - 0.06
	deckLen := deckZ1 - deckZ0
	deckMidZ := (deckZ0 + deckZ1) * 0.5
	deckW := frontX * 1.72

	// Cross-members supporting the deck.
	for i := 0; i < 4; i++ {
		f := float64(i) / 3.0
		z := deckZ0 + deckLen*f
		wAtZ := (rearX - (rearX-frontX)*f) * 1.94
		m.frame.addBeam(mlggcVec3{-wAtZ * 0.5, chassisY, z}, mlggcVec3{wAtZ * 0.5, chassisY, z}, tubeR*1.3, tubeR*1.1)
	}
	// Deck base plate + ribbed non-slip rubber treads.
	m.deck.addBox(mlggcVec3{0, deckTop - 0.012, deckMidZ}, mlggcVec3{deckW, 0.024, deckLen * 0.94})
	ribCount := 5
	for i := 0; i < ribCount; i++ {
		f := (float64(i)/float64(ribCount-1) - 0.5) * 0.82
		m.rubber.addBox(mlggcVec3{f * deckW, deckTop + 0.004, deckMidZ}, mlggcVec3{0.024, 0.008, deckLen * 0.86})
	}
	// Front raised luggage stop rail (prevents bags from sliding off the nose).
	stopH := mlggcClamp(H*0.14, 0.12, 0.24)
	stopPts := []mlggcVec3{
		{-frontX * 0.85, chassisY + 0.02, deckZ1},
		{-frontX * 0.78, deckTop + stopH, deckZ1 + 0.02},
		{frontX * 0.78, deckTop + stopH, deckZ1 + 0.02},
		{frontX * 0.85, chassisY + 0.02, deckZ1},
	}
	m.frame.addTubePath(stopPts, tubeR*0.85, 12, true, true)

	// Push handle bar at top (with rubberized grip sleeve; top reaches Y = H).
	m.frame.addCylinder(
		mlggcVec3{-rearX, handleY, handleZ},
		mlggcVec3{rearX, handleY, handleZ},
		tubeR, tubeR, 14, true, true,
	)
	m.rubber.addCylinder(
		mlggcVec3{-rearX * 0.82, handleY, handleZ},
		mlggcVec3{rearX * 0.82, handleY, handleZ},
		tubeR*1.25, tubeR*1.25, 14, true, true,
	)

	// Squeeze hand-brake bar directly below the push handle + twin pivot arms + brake linkage rod.
	brakeY := handleY - tubeR*3.4
	brakeZ := handleZ + tubeR*1.4
	m.accent.addCylinder(
		mlggcVec3{-rearX * 0.78, brakeY, brakeZ},
		mlggcVec3{rearX * 0.78, brakeY, brakeZ},
		tubeR*0.72, tubeR*0.72, 12, true, true,
	)
	for _, sx := range []float64{-1, 1} {
		m.accent.addBeam(
			mlggcVec3{sx * rearX * 0.76, brakeY, brakeZ},
			mlggcVec3{sx * rearX * 0.94, handleY - tubeR*1.2, handleZ},
			tubeR*0.7, tubeR*0.7,
		)
	}
	// Brake actuator rod descending down the right upright to the rear wheel brake caliper.
	m.accent.addCylinder(
		mlggcVec3{rearX * 0.88, brakeY, brakeZ},
		mlggcVec3{rearWheelX, wheelR * 1.45, rearWheelZ},
		tubeR*0.32, tubeR*0.32, 8, true, true,
	)
	// Rear brake drum/caliper housing on both rear wheels.
	for _, sx := range []float64{-1, 1} {
		m.accent.addBox(
			mlggcVec3{sx * (rearWheelX - tireW*0.6), wheelR * 1.25, rearWheelZ},
			mlggcVec3{0.032, 0.055, 0.075},
		)
	}

	// Cantilevered Tapered Upper Hand-Luggage Wire Basket + Terminal Ad Placard.
	basketTopY := handleY - mlggcClamp(H*0.13, 0.14, 0.24)
	basketDepth := mlggcClamp(L*0.28, 0.22, 0.38)
	basketH := mlggcClamp(H*0.14, 0.14, 0.22)
	basketBotY := basketTopY - basketH
	basketBackZ := rearBaseZ + 0.04
	basketFrontZ := basketBackZ + basketDepth
	basketBackW := rearX * 0.90
	basketFrontW := rearX * 0.76
	wireR := mlggcClamp(tubeR*0.34, 0.004, 0.007)

	// Upper & lower tapered basket rim loops.
	topRim := []mlggcVec3{
		{-basketBackW, basketTopY, basketBackZ},
		{-basketFrontW, basketTopY, basketFrontZ},
		{basketFrontW, basketTopY, basketFrontZ},
		{basketBackW, basketTopY, basketBackZ},
		{-basketBackW, basketTopY, basketBackZ},
	}
	botRim := []mlggcVec3{
		{-basketBackW * 0.88, basketBotY, basketBackZ + 0.02},
		{-basketFrontW * 0.88, basketBotY, basketFrontZ - 0.02},
		{basketFrontW * 0.88, basketBotY, basketFrontZ - 0.02},
		{basketBackW * 0.88, basketBotY, basketBackZ + 0.02},
		{-basketBackW * 0.88, basketBotY, basketBackZ + 0.02},
	}
	m.frame.addTubePath(topRim, wireR*1.45, 10, false, false)
	m.frame.addTubePath(botRim, wireR*1.35, 10, false, false)

	// Basket floor wire ribs & front/side vertical ribs.
	for i := 0; i <= 5; i++ {
		f := float64(i)/5.0*2.0 - 1.0
		// Floor rib front-to-back.
		m.frame.addCylinder(
			mlggcVec3{f * basketBackW * 0.86, basketBotY, basketBackZ + 0.02},
			mlggcVec3{f * basketFrontW * 0.86, basketBotY, basketFrontZ - 0.02},
			wireR, wireR, 6, false, false,
		)
		// Front vertical rib.
		m.frame.addCylinder(
			mlggcVec3{f * basketFrontW * 0.86, basketBotY, basketFrontZ - 0.02},
			mlggcVec3{f * basketFrontW, basketTopY, basketFrontZ},
			wireR, wireR, 6, false, false,
		)
	}
	for i := 1; i <= 3; i++ {
		f := float64(i) / 4.0
		z := basketBackZ + basketDepth*f
		wTop := basketBackW + (basketFrontW-basketBackW)*f
		wBot := wTop * 0.88
		for _, sx := range []float64{-1, 1} {
			m.frame.addCylinder(
				mlggcVec3{sx * wBot, basketBotY, z},
				mlggcVec3{sx * wTop, basketTopY, z},
				wireR, wireR, 6, false, false,
			)
		}
	}

	// Front terminal branding placard panel on the basket front face.
	placardW := basketFrontW * 1.48
	placardH := basketH * 0.72
	m.lugTrim.addBox(
		mlggcVec3{0, (basketTopY + basketBotY) * 0.5, basketFrontZ + 0.008},
		mlggcVec3{placardW, placardH, 0.012},
	)

	// Optional modern hardshell suitcases (+ carry-on in basket when luggage >= 3).
	if opts.Luggage > 0 {
		mlggcAddAirportLuggage(m, deckTop+0.008, deckW*0.92, deckLen*0.76, deckMidZ+0.05, basketBotY+0.01, basketFrontW*1.4, basketDepth*0.75, (basketBackZ+basketFrontZ)*0.5, opts.Luggage, rng)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Vintage Train-Station Steamer-Trunk Platform Cart
// ---------------------------------------------------------------------------

func mlggcBuildVintage(m *mlggcMeshes, opts mlggcOptions, rng *mlggcRNG) {
	W, L, H := opts.Width, opts.Length, opts.Height
	halfW, halfL := W*0.5, L*0.5

	// Larger rear spoked iron wheels, slightly smaller front steerable turntable wheels.
	rearWheelR := mlggcClamp(math.Min(math.Min(W, L)*0.22, H*0.14), 0.075, 0.165)
	frontWheelR := rearWheelR * 0.82
	tireW := rearWheelR * 0.30

	deckBot := rearWheelR*2.0 + 0.045
	deckThick := mlggcClamp(H*0.045, 0.05, 0.095)
	deckTop := deckBot + deckThick

	wheelX := halfW - tireW*0.75 - 0.015
	if wheelX < W*0.30 {
		wheelX = W * 0.30
	}
	rearZ := -halfL * 0.62
	frontZ := halfL * 0.62

	// Rear fixed axle & spoked wheels.
	m.accent.addCylinder(
		mlggcVec3{-wheelX - tireW*0.5, rearWheelR, rearZ},
		mlggcVec3{wheelX + tireW*0.5, rearWheelR, rearZ},
		rearWheelR*0.14, rearWheelR*0.14, 12, true, true,
	)
	for _, sx := range []float64{-1, 1} {
		mlggcAddSpokedWheel(m, mlggcVec3{sx * wheelX, rearWheelR, rearZ}, rearWheelR, tireW, 8)
		// Heavy axle bolster bracket connecting axle to flatbed frame.
		m.accent.addBox(
			mlggcVec3{sx * wheelX * 0.82, (rearWheelR + deckBot) * 0.5, rearZ},
			mlggcVec3{0.055, deckBot - rearWheelR, 0.075},
		)
	}

	// Front steerable turntable fifth-wheel & smaller spoked wheels.
	m.accent.addCylinder(
		mlggcVec3{0, deckBot, frontZ},
		mlggcVec3{0, frontWheelR*2.0 + 0.02, frontZ},
		math.Min(W*0.26, 0.16), math.Min(W*0.26, 0.16), 18, true, true,
	)
	m.accent.addCylinder(
		mlggcVec3{-wheelX - tireW*0.45, frontWheelR, frontZ},
		mlggcVec3{wheelX + tireW*0.45, frontWheelR, frontZ},
		frontWheelR*0.15, frontWheelR*0.15, 12, true, true,
	)
	for _, sx := range []float64{-1, 1} {
		mlggcAddSpokedWheel(m, mlggcVec3{sx * wheelX, frontWheelR, frontZ}, frontWheelR, tireW*0.92, 6)
		m.accent.addBox(
			mlggcVec3{sx * wheelX * 0.78, (frontWheelR + frontWheelR*2.0 + 0.02) * 0.5, frontZ},
			mlggcVec3{0.05, frontWheelR + 0.02, 0.065},
		)
	}

	// Heavy iron perimeter channel frame with corner rubber rub-bumpers (outer = ±W/2 x ±L/2).
	bumperT := mlggcClamp(math.Min(W, L)*0.032, 0.015, 0.028)
	frameHalfW := halfW - bumperT*0.6
	frameHalfL := halfL - bumperT*0.6
	railW := mlggcClamp(W*0.055, 0.026, 0.048)

	// Side and end channel beams.
	for _, sx := range []float64{-1, 1} {
		m.accent.addBox(mlggcVec3{sx * (frameHalfW - railW*0.5), deckBot + deckThick*0.45, 0}, mlggcVec3{railW, deckThick * 0.90, frameHalfL * 2.0})
	}
	for _, sz := range []float64{-1, 1} {
		m.accent.addBox(mlggcVec3{0, deckBot + deckThick*0.45, sz * (frameHalfL - railW*0.5)}, mlggcVec3{frameHalfW * 2.0, deckThick * 0.90, railW})
	}
	// Heavy corner rubber bumpers reaching exact ±W/2 and ±L/2.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.rubber.addBox(
				mlggcVec3{sx * (halfW - bumperT*1.1), deckBot + deckThick*0.48, sz * (halfL - bumperT*1.1)},
				mlggcVec3{bumperT * 2.2, deckThick * 0.96, bumperT * 2.2},
			)
		}
	}

	// Oiled hardwood longitudinal planks with narrow recessed gaps.
	plankCount := 6
	innerW := (frameHalfW - railW) * 2.0
	innerL := (frameHalfL - railW) * 2.0
	gap := 0.008
	plankW := (innerW - gap*float64(plankCount+1)) / float64(plankCount)
	if plankW < 0.02 {
		plankCount = 4
		plankW = (innerW - gap*float64(plankCount+1)) / float64(plankCount)
	}
	for i := 0; i < plankCount; i++ {
		px := -innerW*0.5 + gap + plankW*0.5 + float64(i)*(plankW+gap)
		m.deck.addBox(mlggcVec3{px, deckTop - deckThick*0.24, 0}, mlggcVec3{plankW, deckThick * 0.48, innerL})
	}

	// Riveted corner iron plates on top of the deck corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.frame.addBox(
				mlggcVec3{sx * (frameHalfW - railW*1.1), deckTop + 0.004, sz * (frameHalfL - railW*1.1)},
				mlggcVec3{railW * 2.1, 0.008, railW * 2.1},
			)
		}
	}

	// Tall Slatted Iron/Bronze End Racks: Rear rack reaches exact Y = H, Front rack slightly lower.
	tubeR := mlggcClamp(math.Min(W, L)*0.025, 0.012, 0.022)
	rackHalfW := frameHalfW - railW*0.55
	rearRackZ := -(frameHalfL - railW*0.55)
	frontRackZ := frameHalfL - railW*0.55

	buildEndRack := func(zPos, topY float64, withPushGrip bool) {
		archTop := topY - tubeR
		archR := math.Min(rackHalfW*0.32, (archTop-deckTop)*0.25)
		pts := make([]mlggcVec3, 0, 18)
		pts = append(pts, mlggcVec3{-rackHalfW, deckTop, zPos})
		for i := 0; i <= 5; i++ {
			ang := math.Pi - float64(i)/5.0*math.Pi*0.5
			pts = append(pts, mlggcVec3{-rackHalfW + archR + archR*math.Cos(ang), archTop - archR + archR*math.Sin(ang), zPos})
		}
		for i := 0; i <= 5; i++ {
			ang := math.Pi*0.5 - float64(i)/5.0*math.Pi*0.5
			pts = append(pts, mlggcVec3{rackHalfW - archR + archR*math.Cos(ang), archTop - archR + archR*math.Sin(ang), zPos})
		}
		pts = append(pts, mlggcVec3{rackHalfW, deckTop, zPos})
		m.frame.addTubePath(pts, tubeR, 14, true, true)

		// Mid horizontal crossbar & vertical iron pickets.
		midY := deckTop + (archTop-deckTop)*0.48
		m.frame.addCylinder(
			mlggcVec3{-rackHalfW, midY, zPos},
			mlggcVec3{rackHalfW, midY, zPos},
			tubeR*0.80, tubeR*0.80, 10, false, false,
		)
		pickets := 4
		for i := 1; i <= pickets; i++ {
			f := float64(i)/float64(pickets+1)*2.0 - 1.0
			px := f * (rackHalfW - archR*0.5)
			m.accent.addCylinder(
				mlggcVec3{px, deckTop, zPos},
				mlggcVec3{px, archTop, zPos},
				tubeR*0.52, tubeR*0.52, 8, false, false,
			)
		}
		// Angled corner gusset braces from rack upright to deck side rail.
		braceH := math.Min((archTop-deckTop)*0.32, innerL*0.18)
		inwardDir := 1.0
		if zPos > 0 {
			inwardDir = -1.0
		}
		for _, sx := range []float64{-1, 1} {
			m.accent.addCylinder(
				mlggcVec3{sx * rackHalfW, deckTop + braceH, zPos},
				mlggcVec3{sx * rackHalfW, deckTop, zPos + inwardDir*braceH*0.85},
				tubeR*0.62, tubeR*0.62, 8, true, true,
			)
		}
		if withPushGrip {
			// Turned hardwood/rubberized push grip sleeve along top bar.
			m.rubber.addCylinder(
				mlggcVec3{-(rackHalfW - archR), archTop, zPos},
				mlggcVec3{rackHalfW - archR, archTop, zPos},
				tubeR*1.18, tubeR*1.18, 12, true, true,
			)
		}
	}

	rearTopY := H
	frontTopY := deckTop + (H-deckTop)*0.78
	buildEndRack(rearRackZ, rearTopY, true)
	buildEndRack(frontRackZ, frontTopY, false)

	// Vintage embossed station plaque mounted on the front rack.
	m.frame.addBox(
		mlggcVec3{0, deckTop + (frontTopY-deckTop)*0.68, frontRackZ + tubeR*0.75},
		mlggcVec3{rackHalfW * 1.15, (frontTopY - deckTop) * 0.16, 0.014},
	)

	// Optional stacked vintage steamer trunks & leather valises.
	if opts.Luggage > 0 {
		mlggcAddVintageLuggage(m, deckTop, innerW*0.92, innerL*0.86, opts.Luggage, rng)
	}
}

// ---------------------------------------------------------------------------
// Luggage Generators (Vintage Leather, Modern Hardshell, Steamer Trunks)
// ---------------------------------------------------------------------------

// mlggcAddSuitcase builds a detailed vintage leather suitcase with corner guards, belts, and handle.
func mlggcAddSuitcase(m *mlggcMeshes, body *mlggcSubmesh, center, size mlggcVec3, yaw float64, withStraps bool) {
	body.addOrientedBox(center, size, yaw, 0, 0)

	// Brass corner protectors on all 8 corners.
	cSz := mlggcClamp(math.Min(math.Min(size.x, size.y), size.z)*0.16, 0.014, 0.036)
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				local := mlggcVec3{sx * (hx - cSz*0.35), sy * (hy - cSz*0.35), sz * (hz - cSz*0.35)}
				m.frame.addOrientedBox(center.add(mlggcRotateY(local, yaw)), mlggcVec3{cSz, cSz, cSz}, yaw, 0, 0)
			}
		}
	}

	// Twin buckled leather luggage straps wrapping around the case.
	if withStraps {
		strapT := 0.008
		strapW := mlggcClamp(size.z*0.075, 0.018, 0.032)
		for _, sz := range []float64{-0.28, 0.28} {
			local := mlggcVec3{0, 0, sz * size.z}
			m.lugTrim.addOrientedBox(center.add(mlggcRotateY(local, yaw)), mlggcVec3{size.x + strapT*2, size.y + strapT*2, strapW}, yaw, 0, 0)
			// Brass buckle on top face.
			bLocal := mlggcVec3{0, hy + strapT*1.3, sz * size.z}
			m.frame.addOrientedBox(center.add(mlggcRotateY(bLocal, yaw)), mlggcVec3{strapW * 1.1, strapT * 1.2, strapW * 1.25}, yaw, 0, 0)
		}
	}

	// Carry handle on the +X side (or top if lying flat).
	handleW := mlggcClamp(size.z*0.28, 0.08, 0.16)
	handleD := 0.028
	hLocal := mlggcVec3{hx + handleD*0.5, 0, 0}
	m.rubber.addOrientedBox(center.add(mlggcRotateY(hLocal, yaw)), mlggcVec3{handleD, 0.018, handleW}, yaw, 0, 0)
	// Twin latch clasps flanking the handle.
	for _, sz := range []float64{-0.22, 0.22} {
		lLocal := mlggcVec3{hx + 0.006, 0, sz * size.z}
		m.frame.addOrientedBox(center.add(mlggcRotateY(lLocal, yaw)), mlggcVec3{0.012, 0.026, 0.024}, yaw, 0, 0)
	}
}

// mlggcAddHardshellSpinner builds a modern ribbed polycarbonate airport spinner suitcase.
func mlggcAddHardshellSpinner(m *mlggcMeshes, body *mlggcSubmesh, center, size mlggcVec3, yaw float64) {
	body.addOrientedBox(center, size, yaw, 0, 0)

	// Horizontal ribbed shell grooves along the outer faces.
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		fy := (float64(i)/float64(ribCount-1) - 0.5) * 0.68
		local := mlggcVec3{0, fy * size.y, 0}
		body.addOrientedBox(center.add(mlggcRotateY(local, yaw)), mlggcVec3{size.x + 0.008, 0.014, size.z + 0.008}, yaw, 0, 0)
	}

	// Center zipper seam band.
	m.rubber.addOrientedBox(center, mlggcVec3{size.x + 0.005, size.y + 0.004, 0.014}, yaw, 0, 0)

	// Telescoping twin-tube pull handle (partially extended on top).
	hy := size.y * 0.5
	extH := mlggcClamp(size.y*0.24, 0.06, 0.14)
	rodSpread := size.x * 0.28
	for _, sx := range []float64{-1, 1} {
		p0 := center.add(mlggcRotateY(mlggcVec3{sx * rodSpread, hy, 0}, yaw))
		p1 := center.add(mlggcRotateY(mlggcVec3{sx * rodSpread, hy + extH, 0}, yaw))
		m.accent.addCylinder(p0, p1, 0.007, 0.007, 8, false, true)
	}
	gripCenter := center.add(mlggcRotateY(mlggcVec3{0, hy + extH, 0}, yaw))
	m.rubber.addOrientedBox(gripCenter, mlggcVec3{rodSpread*2.25 + 0.02, 0.022, 0.026}, yaw, 0, 0)

	// Airline baggage barcode loop tag on the side.
	tagLocal := mlggcVec3{size.x*0.5 + 0.008, size.y * 0.18, size.z * 0.12}
	m.lugTrim.addOrientedBox(center.add(mlggcRotateY(tagLocal, yaw)), mlggcVec3{0.006, 0.065, 0.036}, yaw, 0, 0)
}

func mlggcAddBellhopLuggage(m *mlggcMeshes, deckY, maxW, maxL, maxH float64, count int, rng *mlggcRNG) {
	// Base large flat leather trunk/suitcase resting directly on carpet.
	s1W := mlggcClamp(maxW*0.84, 0.24, 0.52)
	s1L := mlggcClamp(maxL*0.66, 0.34, 0.72)
	s1H := mlggcClamp(maxH*0.20, 0.14, 0.26)
	yaw1 := rng.rangeF(-0.06, 0.06)
	c1 := mlggcVec3{rng.rangeF(-0.02, 0.02), deckY + s1H*0.5, -maxL * 0.06}
	mlggcAddSuitcase(m, m.lugPri, c1, mlggcVec3{s1W, s1H, s1L}, yaw1, true)
	if count <= 1 {
		return
	}

	// Second medium burgundy suitcase stacked on top of the first.
	s2W := s1W * 0.84
	s2L := s1L * 0.80
	s2H := s1H * 0.82
	yaw2 := rng.rangeF(-0.14, 0.14)
	c2 := mlggcVec3{c1.x + rng.rangeF(-0.02, 0.02), deckY + s1H + s2H*0.5, c1.z + rng.rangeF(-0.03, 0.03)}
	mlggcAddSuitcase(m, m.lugSec, c2, mlggcVec3{s2W, s2H, s2L}, yaw2, true)
	if count <= 2 {
		return
	}

	// Third upright weekender case tucked toward the front (+Z) of the deck.
	s3W := mlggcClamp(maxW*0.62, 0.20, 0.38)
	s3L := mlggcClamp(maxL*0.24, 0.14, 0.24)
	s3H := mlggcClamp(maxH*0.28, 0.22, 0.42)
	yaw3 := rng.rangeF(-0.09, 0.09)
	z3 := math.Min(maxL*0.48-s3L*0.52, c1.z+s1L*0.5+s3L*0.52+0.02)
	c3 := mlggcVec3{rng.rangeF(-0.03, 0.03), deckY + s3H*0.5, z3}
	mlggcAddSuitcase(m, m.lugPri, c3, mlggcVec3{s3W, s3H, s3L}, yaw3, false)
	if count <= 3 {
		return
	}

	// Fourth compact vanity/hatbox case perched atop the second suitcase.
	s4W := s2W * 0.68
	s4L := s2L * 0.56
	s4H := s2H * 0.78
	yaw4 := rng.rangeF(-0.22, 0.22)
	c4 := mlggcVec3{c2.x + rng.rangeF(-0.02, 0.02), deckY + s1H + s2H + s4H*0.5, c2.z + rng.rangeF(-0.02, 0.02)}
	mlggcAddSuitcase(m, m.lugSec, c4, mlggcVec3{s4W, s4H, s4L}, yaw4, false)
}

func mlggcAddAirportLuggage(m *mlggcMeshes, deckY, deckW, deckL, deckMidZ, basketBotY, basketW, basketD, basketZ float64, count int, rng *mlggcRNG) {
	// First large checked hardshell spinner lying flat on deck.
	s1W := mlggcClamp(deckW*0.88, 0.26, 0.48)
	s1L := mlggcClamp(deckL*0.64, 0.34, 0.68)
	s1H := mlggcClamp(s1L*0.42, 0.18, 0.28)
	yaw1 := rng.rangeF(-0.05, 0.05)
	c1 := mlggcVec3{0, deckY + s1H*0.5, deckMidZ}
	mlggcAddHardshellSpinner(m, m.lugPri, c1, mlggcVec3{s1W, s1H, s1L}, yaw1)
	if count <= 1 {
		return
	}

	// Second medium carry-on spinner stacked on top.
	s2W := s1W * 0.84
	s2L := s1L * 0.80
	s2H := s1H * 0.84
	yaw2 := rng.rangeF(-0.12, 0.12)
	c2 := mlggcVec3{rng.rangeF(-0.02, 0.02), deckY + s1H + s2H*0.5, deckMidZ + rng.rangeF(-0.02, 0.02)}
	mlggcAddHardshellSpinner(m, m.lugSec, c2, mlggcVec3{s2W, s2H, s2L}, yaw2)
	if count <= 2 {
		return
	}

	// Third compact personal bag sitting inside the upper wire basket.
	bW := mlggcClamp(basketW*0.76, 0.16, 0.34)
	bD := mlggcClamp(basketD*0.76, 0.12, 0.22)
	bH := mlggcClamp(bW*0.62, 0.14, 0.24)
	c3 := mlggcVec3{rng.rangeF(-0.02, 0.02), basketBotY + bH*0.5, basketZ}
	mlggcAddSuitcase(m, m.lugPri, c3, mlggcVec3{bW, bH, bD}, rng.rangeF(-0.08, 0.08), false)
	if count <= 3 {
		return
	}

	// Fourth small duffel/spinner perched atop the second suitcase.
	s4W := s2W * 0.72
	s4L := s2L * 0.64
	s4H := s2H * 0.74
	c4 := mlggcVec3{rng.rangeF(-0.02, 0.02), deckY + s1H + s2H + s4H*0.5, deckMidZ + rng.rangeF(-0.02, 0.02)}
	mlggcAddHardshellSpinner(m, m.lugPri, c4, mlggcVec3{s4W, s4H, s4L}, rng.rangeF(-0.18, 0.18))
}

func mlggcAddVintageLuggage(m *mlggcMeshes, deckY, maxW, maxL float64, count int, rng *mlggcRNG) {
	// Heavy steamer trunk (banded with wood battens and brass clasps).
	t1W := mlggcClamp(maxW*0.86, 0.28, 0.56)
	t1L := mlggcClamp(maxL*0.54, 0.38, 0.74)
	t1H := mlggcClamp(t1W*0.68, 0.22, 0.38)
	yaw1 := rng.rangeF(-0.04, 0.04)
	c1 := mlggcVec3{0, deckY + t1H*0.5, -maxL * 0.12}
	mlggcAddSuitcase(m, m.lugPri, c1, mlggcVec3{t1W, t1H, t1L}, yaw1, true)
	if count <= 1 {
		return
	}

	// Second leather valise beside or on top of the trunk.
	t2W := t1W * 0.82
	t2L := t1L * 0.76
	t2H := t1H * 0.62
	yaw2 := rng.rangeF(-0.12, 0.12)
	c2 := mlggcVec3{rng.rangeF(-0.02, 0.02), deckY + t1H + t2H*0.5, c1.z + rng.rangeF(-0.02, 0.02)}
	mlggcAddSuitcase(m, m.lugSec, c2, mlggcVec3{t2W, t2H, t2L}, yaw2, true)
	if count <= 2 {
		return
	}

	// Third upright Gladstone bag toward the front rack.
	t3W := mlggcClamp(maxW*0.70, 0.22, 0.42)
	t3L := mlggcClamp(maxL*0.26, 0.16, 0.28)
	t3H := mlggcClamp(t1H*0.92, 0.20, 0.34)
	z3 := math.Min(maxL*0.46-t3L*0.5, c1.z+t1L*0.5+t3L*0.5+0.02)
	c3 := mlggcVec3{rng.rangeF(-0.03, 0.03), deckY + t3H*0.5, z3}
	mlggcAddSuitcase(m, m.lugSec, c3, mlggcVec3{t3W, t3H, t3L}, rng.rangeF(-0.08, 0.08), false)
	if count <= 3 {
		return
	}

	// Fourth strapped hat/dispatch case on top of the stack.
	t4W := t2W * 0.68
	t4L := t2L * 0.62
	t4H := t2H * 0.78
	c4 := mlggcVec3{c2.x, deckY + t1H + t2H + t4H*0.5, c2.z}
	mlggcAddSuitcase(m, m.lugPri, c4, mlggcVec3{t4W, t4H, t4L}, rng.rangeF(-0.20, 0.20), true)
}

// ---------------------------------------------------------------------------
// Material Palette & Scene Assembly
// ---------------------------------------------------------------------------

func mlggcResolveMaterialPreset(style, matPreset string) string {
	if matPreset != "auto" {
		return matPreset
	}
	switch style {
	case "airport":
		return "aluminum"
	case "vintage":
		return "bronze"
	default:
		return "brass"
	}
}

func mlggcFrameMaterial(preset string) scenemodel.Material {
	switch preset {
	case "chrome":
		return scenemodel.Material{
			Name:      "cart_frame_chrome",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.91, W: 1.0},
			Metallic:  0.97,
			Roughness: 0.12,
		}
	case "aluminum":
		return scenemodel.Material{
			Name:      "cart_frame_aluminum",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
			Metallic:  0.88,
			Roughness: 0.30,
		}
	case "bronze":
		return scenemodel.Material{
			Name:      "cart_frame_bronze",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.27, Z: 0.17, W: 1.0},
			Metallic:  0.84,
			Roughness: 0.36,
		}
	case "aged":
		return scenemodel.Material{
			Name:      "cart_frame_aged",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.31, W: 1.0},
			Metallic:  0.66,
			Roughness: 0.56,
		}
	default: // brass
		return scenemodel.Material{
			Name:      "cart_frame_brass",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.67, Z: 0.27, W: 1.0},
			Metallic:  0.94,
			Roughness: 0.18,
		}
	}
}

func mlggcBuildScene(opts mlggcOptions) (*scenemodel.Built, mlggcReport, error) {
	rng := mlggcNewRNG(opts.Seed)
	m := mlggcNewMeshes()

	switch opts.Style {
	case "bellhop":
		mlggcBuildBellhop(m, opts, rng)
	case "airport":
		mlggcBuildAirport(m, opts, rng)
	case "vintage":
		mlggcBuildVintage(m, opts, rng)
	default:
		return nil, mlggcReport{}, fmt.Errorf("gen mesh luggagecart: unknown style %q", opts.Style)
	}

	resolvedMat := mlggcResolveMaterialPreset(opts.Style, opts.Material)
	frameMat := mlggcFrameMaterial(resolvedMat)

	var deckMat, lugPriMat, lugSecMat, lugTrimMat scenemodel.Material
	switch opts.Style {
	case "airport":
		deckMat = scenemodel.Material{
			Name:      "cart_deck_composite",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0},
			Metallic:  0.22,
			Roughness: 0.68,
		}
		lugPriMat = scenemodel.Material{
			Name:      "luggage_hardshell_navy",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.21, Z: 0.38, W: 1.0},
			Metallic:  0.18,
			Roughness: 0.34,
		}
		lugSecMat = scenemodel.Material{
			Name:      "luggage_hardshell_silver",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.69, Z: 0.74, W: 1.0},
			Metallic:  0.42,
			Roughness: 0.28,
		}
		lugTrimMat = scenemodel.Material{
			Name:      "cart_terminal_placard",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.42, Z: 0.72, W: 1.0},
			Metallic:  0.06,
			Roughness: 0.38,
		}
	case "vintage":
		deckMat = scenemodel.Material{
			Name:      "cart_deck_oak",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.13, W: 1.0},
			Metallic:  0.02,
			Roughness: 0.76,
		}
		lugPriMat = scenemodel.Material{
			Name:      "luggage_trunk_olive",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.27, Z: 0.19, W: 1.0},
			Metallic:  0.06,
			Roughness: 0.66,
		}
		lugSecMat = scenemodel.Material{
			Name:      "luggage_leather_cognac",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.24, Z: 0.12, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.54,
		}
		lugTrimMat = scenemodel.Material{
			Name:      "luggage_straps_tan",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.44, Z: 0.24, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.62,
		}
	default: // bellhop
		deckMat = scenemodel.Material{
			Name:      "cart_carpet_crimson",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.06, Z: 0.09, W: 1.0},
			Metallic:  0.01,
			Roughness: 0.92,
		}
		lugPriMat = scenemodel.Material{
			Name:      "luggage_leather_saddle",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.22, Z: 0.11, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.52,
		}
		lugSecMat = scenemodel.Material{
			Name:      "luggage_leather_oxblood",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.09, Z: 0.11, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.50,
		}
		lugTrimMat = scenemodel.Material{
			Name:      "luggage_straps_cream",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.62, Z: 0.42, W: 1.0},
			Metallic:  0.03,
			Roughness: 0.60,
		}
	}

	type matDef struct {
		sub *mlggcSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{sub: m.frame, mat: frameMat},
		{
			sub: m.accent,
			mat: scenemodel.Material{
				Name:      "cart_hardware_steel",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0},
				Metallic:  0.82,
				Roughness: 0.38,
			},
		},
		{sub: m.deck, mat: deckMat},
		{
			sub: m.rubber,
			mat: scenemodel.Material{
				Name:      "cart_rubber",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.075, Z: 0.08, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{sub: m.lugPri, mat: lugPriMat},
		{sub: m.lugSec, mat: lugSecMat},
		{sub: m.lugTrim, mat: lugTrimMat},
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
	nodeName := "luggage_cart_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mlggcReport{}, fmt.Errorf("gen mesh luggagecart: build scene graph: %w", err)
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

	rep := mlggcReport{
		Style:     opts.Style,
		Length:    opts.Length,
		Width:     opts.Width,
		Height:    opts.Height,
		Luggage:   opts.Luggage,
		Material:  resolvedMat,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlggcCleanVec3(bMin),
		BoundsMax: mlggcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlggcWriteGLB(outPath string, opts mlggcOptions) (mlggcReport, error) {
	built, rep, err := mlggcBuildScene(opts)
	if err != nil {
		return mlggcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlggcReport{}, fmt.Errorf("gen mesh luggagecart: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlggcReport{}, fmt.Errorf("gen mesh luggagecart: mkdir: %w", err)
	}
	if err := mlggcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlggcReport{}, fmt.Errorf("gen mesh luggagecart: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlggcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshluggagecart-*.tmp")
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
