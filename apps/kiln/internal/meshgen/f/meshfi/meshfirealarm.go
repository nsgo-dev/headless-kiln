package meshfi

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
	mfrlmDefaultStyle    = "pullstation"
	mfrlmDefaultWidth    = 0.18
	mfrlmDefaultDepth    = 0.12
	mfrlmDefaultHeight   = 0.42
	mfrlmDefaultPulled   = 0.0
	mfrlmDefaultLit      = true
	mfrlmDefaultMaterial = "red"
	mfrlmDefaultSeed     = int64(1)
)

var MeshfirealarmCommand = &clikit.Command{
	Name:    "meshfirealarm",
	Summary: "Generate procedural wall-mounted fire alarm pull-station, gong bell, and dual-action strobe assembly GLBs (pullstation, bell, modern)",
	Define:  mfrlmDefine,
}

type mfrlmOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Pulled   float64
	Lit      bool
	Material string
	Seed     int64
}

type mfrlmReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Pulled      float64    `json:"pulled"`
	Lit         bool       `json:"lit"`
	Material    string     `json:"material"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mfrlmResult struct {
	clikit.Result
	mfrlmReport
}

func mfrlmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		pulled   float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfrlmDefaultStyle, "fire alarm `style`: pullstation, bell, or modern")
	fs.Float64Var(&width, "width", mfrlmDefaultWidth, "overall assembly `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mfrlmDefaultDepth, "overall assembly `depth` (wall projection) in meters (> 0)")
	fs.Float64Var(&height, "height", mfrlmDefaultHeight, "overall assembly `height` in meters (> 0)")
	fs.Float64Var(&pulled, "pulled", mfrlmDefaultPulled, "pulled handle, activated striker, or lifted protective cover `state` (0..1)")
	fs.BoolVar(&lit, "lit", mfrlmDefaultLit, "enable glowing xenon fire-strobe beacon and alarm indicator LED")
	fs.StringVar(&material, "material", mfrlmDefaultMaterial, "surface `material` preset: red, weathered, brass, or industrial")
	fs.Int64Var(&seed, "seed", mfrlmDefaultSeed, "deterministic PRNG `seed` for fastener orientation and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh firealarm takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh firealarm needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "pullstation", "bell", "modern":
		default:
			return clikit.Usagef("-style must be pullstation, bell, or modern, got %q", style)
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
		if math.IsNaN(pulled) || math.IsInf(pulled, 0) || pulled < 0 || pulled > 1 {
			return clikit.Usagef("-pulled must be finite and in [0, 1], got %v", pulled)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "red", "weathered", "brass", "industrial":
		default:
			return clikit.Usagef("-material must be red, weathered, brass, or industrial, got %q", material)
		}

		opts := mfrlmOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Pulled:   pulled,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mfrlmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrlmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfirealarm"},
			mfrlmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.3f, depth=%.3f, height=%.3f, pulled=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Pulled, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mfrlmRNG struct {
	state uint64
}

func mfrlmNewRNG(seed int64) *mfrlmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mfrlmRNG{state: s}
}

func (r *mfrlmRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mfrlmRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mfrlmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mfrlmVec3 struct {
	x, y, z float64
}

func (v mfrlmVec3) add(o mfrlmVec3) mfrlmVec3 { return mfrlmVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mfrlmVec3) sub(o mfrlmVec3) mfrlmVec3 { return mfrlmVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mfrlmVec3) scale(s float64) mfrlmVec3 { return mfrlmVec3{v.x * s, v.y * s, v.z * s} }
func (v mfrlmVec3) cross(o mfrlmVec3) mfrlmVec3 {
	return mfrlmVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mfrlmVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mfrlmVec3) norm() mfrlmVec3 {
	l := v.len()
	if l < 1e-12 {
		return mfrlmVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mfrlmOrthoBasis(dir mfrlmVec3) (mfrlmVec3, mfrlmVec3) {
	d := dir.norm()
	ref := mfrlmVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mfrlmVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mfrlmRotateEuler(p mfrlmVec3, yaw, pitch, roll float64) mfrlmVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mfrlmVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mfrlmRotateAroundX(p, pivot mfrlmVec3, angle float64) mfrlmVec3 {
	rel := p.sub(pivot)
	c, s := math.Cos(angle), math.Sin(angle)
	rot := mfrlmVec3{
		x: rel.x,
		y: rel.y*c - rel.z*s,
		z: rel.y*s + rel.z*c,
	}
	return pivot.add(rot)
}

func mfrlmCleanVec3(v [3]float64) [3]float64 {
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

type mfrlmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mfrlmSubmesh) addVert(p, n mfrlmVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mfrlmSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mfrlmSubmesh) addQuad(p0, p1, p2, p3, n mfrlmVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mfrlmSubmesh) addBox(center, size mfrlmVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mfrlmSubmesh) addOrientedBox(center, size mfrlmVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mfrlmVec3
		n   mfrlmVec3
		u   float64
		v   float64
	}
	faces := []face{
		{
			pts: [4]mfrlmVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mfrlmVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mfrlmVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mfrlmVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mfrlmVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mfrlmVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		{
			pts: [4]mfrlmVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mfrlmVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mfrlmRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mfrlmVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mfrlmRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u*4, f.v*4)
	}
}

// addPivotedBox adds a box defined by its resting center and size, rotated around pivot by pitchX (around +X).
func (s *mfrlmSubmesh) addPivotedBox(center, size, pivot mfrlmVec3, pitchX float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mfrlmVec3
		n   mfrlmVec3
		u   float64
		v   float64
	}
	faces := []face{
		{
			pts: [4]mfrlmVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mfrlmVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mfrlmVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mfrlmVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mfrlmVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mfrlmVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mfrlmVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		{
			pts: [4]mfrlmVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mfrlmVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	c, sn := math.Cos(pitchX), math.Sin(pitchX)
	for _, f := range faces {
		rn := mfrlmVec3{
			x: f.n.x,
			y: f.n.y*c - f.n.z*sn,
			z: f.n.y*sn + f.n.z*c,
		}.norm()
		var wp [4]mfrlmVec3
		for i := 0; i < 4; i++ {
			wp[i] = mfrlmRotateAroundX(center.add(f.pts[i]), pivot, pitchX)
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u*4, f.v*4)
	}
}

func (s *mfrlmSubmesh) addCylinder(p0, p1 mfrlmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mfrlmOrthoBasis(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		ring0[i] = s.addVert(p0.add(radial.scale(r0)), n, t, 0)
		ring1[i] = s.addVert(p1.add(radial.scale(r1)), n, t, length*4)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = s.addVert(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := s.addVert(p1, dir, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = s.addVert(p1.add(radial.scale(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addLatheZ revolves a 2D (radius, zOffset) profile around the +Z axis centered at origin.
func (s *mfrlmSubmesh) addLatheZ(origin mfrlmVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 8 {
		return
	}
	rows := len(profile)
	grid := make([][]uint32, rows)
	for j := 0; j < rows; j++ {
		r := profile[j][0]
		z := profile[j][1]
		var dr, dz float64
		switch j {
		case 0:
			dr = profile[1][0] - profile[0][0]
			dz = profile[1][1] - profile[0][1]
		case rows - 1:
			dr = profile[j][0] - profile[j-1][0]
			dz = profile[j][1] - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dz = profile[j+1][1] - profile[j-1][1]
		}
		// Outward normal for a profile progressing from base (z small) to apex (z large).
		nr := dz
		nz := -dr
		nl := math.Hypot(nr, nz)
		if nl < 1e-12 {
			nr, nz = 0, 1
		} else {
			nr /= nl
			nz /= nl
		}
		vCoord := float64(j) / float64(rows-1)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mfrlmVec3{
				x: origin.x + r*ca,
				y: origin.y + r*sa,
				z: origin.z + z,
			}
			n := mfrlmVec3{x: nr * ca, y: nr * sa, z: nz}.norm()
			grid[j][i] = s.addVert(p, n, t, vCoord)
		}
	}
	for j := 0; j < rows-1; j++ {
		for i := 0; i < segs; i++ {
			a := grid[j][i]
			b := grid[j][i+1]
			c := grid[j+1][i+1]
			d := grid[j+1][i]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *mfrlmSubmesh) addSphere(center mfrlmVec3, radius float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 8 {
		segs = 8
	}
	profile := make([][2]float64, rings+1)
	for j := 0; j <= rings; j++ {
		phi := -0.5*math.Pi + math.Pi*float64(j)/float64(rings)
		r := radius * math.Cos(phi)
		if r < 1e-5 {
			r = 1e-5
		}
		z := radius * math.Sin(phi)
		profile[j] = [2]float64{r, z}
	}
	s.addLatheZ(center, profile, segs)
}

func (s *mfrlmSubmesh) addDomeZ(base mfrlmVec3, radius, height float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 8 {
		segs = 8
	}
	profile := make([][2]float64, rings+1)
	for j := 0; j <= rings; j++ {
		phi := 0.5 * math.Pi * float64(j) / float64(rings)
		r := radius * math.Cos(phi)
		if r < 1e-5 {
			r = 1e-5
		}
		z := height * math.Sin(phi)
		profile[j] = [2]float64{r, z}
	}
	s.addLatheZ(base, profile, segs)
}

// ---------------------------------------------------------------------------
// Material Bucket Collection
// ---------------------------------------------------------------------------

type mfrlmMats struct {
	body    *mfrlmSubmesh
	accent  *mfrlmSubmesh
	conduit *mfrlmSubmesh
	metal   *mfrlmSubmesh
	dark    *mfrlmSubmesh
	glass   *mfrlmSubmesh
	strobe  *mfrlmSubmesh
	led     *mfrlmSubmesh
}

func mfrlmNewMats() *mfrlmMats {
	return &mfrlmMats{
		body:    &mfrlmSubmesh{},
		accent:  &mfrlmSubmesh{},
		conduit: &mfrlmSubmesh{},
		metal:   &mfrlmSubmesh{},
		dark:    &mfrlmSubmesh{},
		glass:   &mfrlmSubmesh{},
		strobe:  &mfrlmSubmesh{},
		led:     &mfrlmSubmesh{},
	}
}

func (m *mfrlmMats) all() []*mfrlmSubmesh {
	return []*mfrlmSubmesh{m.body, m.accent, m.conduit, m.metal, m.dark, m.glass, m.strobe, m.led}
}

// ---------------------------------------------------------------------------
// Shared Hardware Detail Builders
// ---------------------------------------------------------------------------

func mfrlmAddScrew(m *mfrlmMats, pos mfrlmVec3, radius, depth float64, rng *mfrlmRNG) {
	m.metal.addCylinder(pos, mfrlmVec3{pos.x, pos.y, pos.z + depth}, radius, radius*0.92, 10, false, true)
	slotAngle := rng.rangeF(0, math.Pi)
	m.dark.addOrientedBox(
		mfrlmVec3{pos.x, pos.y, pos.z + depth + 0.0004},
		mfrlmVec3{radius * 1.45, radius * 0.24, 0.0008},
		0, 0, slotAngle,
	)
}

func mfrlmAddConduitSegment(m *mfrlmMats, x, y0, y1, zCenter, radius float64, withClamp bool, rng *mfrlmRNG) {
	if y1 <= y0+1e-5 {
		return
	}
	// Main EMT steel conduit pipe.
	m.conduit.addCylinder(
		mfrlmVec3{x, y0, zCenter},
		mfrlmVec3{x, y1, zCenter},
		radius, radius, 16, true, true,
	)
	// Bottom compression connector collar & hex locknut at entry.
	nutH := math.Min(0.011, (y1-y0)*0.22)
	m.metal.addCylinder(
		mfrlmVec3{x, y0, zCenter},
		mfrlmVec3{x, y0 + nutH, zCenter},
		radius*1.38, radius*1.38, 6, true, true,
	)
	m.conduit.addCylinder(
		mfrlmVec3{x, y0 + nutH, zCenter},
		mfrlmVec3{x, y0 + nutH*1.85, zCenter},
		radius*1.26, radius*1.16, 12, false, true,
	)

	if withClamp {
		clampY := y0 + (y1-y0)*0.56
		// Wall saddle strap around the conduit.
		m.conduit.addCylinder(
			mfrlmVec3{x, clampY - 0.007, zCenter},
			mfrlmVec3{x, clampY + 0.007, zCenter},
			radius*1.22, radius*1.22, 14, true, true,
		)
		// Mounting flange ears flush against wall.
		m.conduit.addBox(
			mfrlmVec3{x, clampY, zCenter * 0.45},
			mfrlmVec3{radius * 4.4, 0.014, zCenter * 0.90},
		)
		mfrlmAddScrew(m, mfrlmVec3{x - radius*1.75, clampY, zCenter * 0.90}, 0.0026, 0.0020, rng)
		mfrlmAddScrew(m, mfrlmVec3{x + radius*1.75, clampY, zCenter * 0.90}, 0.0026, 0.0020, rng)
	}
}

func mfrlmAddLouverGrille(m *mfrlmMats, center mfrlmVec3, width, height, depth float64, blades int) {
	if blades < 3 {
		blades = 3
	}
	// Recessed dark acoustic cavity behind louvers.
	m.dark.addBox(
		mfrlmVec3{center.x, center.y, center.z - depth*0.35},
		mfrlmVec3{width * 0.94, height * 0.92, depth * 0.70},
	)
	// Outer grille surround ribs.
	frameT := 0.0045
	m.body.addBox(mfrlmVec3{center.x, center.y + height*0.5 - frameT*0.5, center.z}, mfrlmVec3{width, frameT, depth})
	m.body.addBox(mfrlmVec3{center.x, center.y - height*0.5 + frameT*0.5, center.z}, mfrlmVec3{width, frameT, depth})
	m.body.addBox(mfrlmVec3{center.x - width*0.5 + frameT*0.5, center.y, center.z}, mfrlmVec3{frameT, height, depth})
	m.body.addBox(mfrlmVec3{center.x + width*0.5 - frameT*0.5, center.y, center.z}, mfrlmVec3{frameT, height, depth})

	// Angled horizontal louver slats.
	innerH := height - frameT*2.2
	step := innerH / float64(blades)
	for i := 0; i < blades; i++ {
		by := (center.y - innerH*0.5) + (float64(i)+0.5)*step
		m.body.addOrientedBox(
			mfrlmVec3{center.x, by, center.z + depth*0.18},
			mfrlmVec3{width - frameT*2.0, step * 0.42, depth * 0.92},
			0, -0.45, 0,
		)
	}
}

func mfrlmAddStrobeBeacon(m *mfrlmMats, base mfrlmVec3, radius, height float64) {
	// Reflector base collar.
	m.metal.addCylinder(
		base,
		mfrlmVec3{base.x, base.y, base.z + height*0.18},
		radius*1.04, radius*0.98, 18, true, true,
	)
	// Parabolic inner reflector dish.
	m.metal.addCylinder(
		mfrlmVec3{base.x, base.y, base.z + height*0.16},
		mfrlmVec3{base.x, base.y, base.z + height*0.42},
		radius*0.74, radius*0.42, 16, false, true,
	)
	// Xenon flash tube / luminous core.
	m.strobe.addCylinder(
		mfrlmVec3{base.x, base.y, base.z + height*0.24},
		mfrlmVec3{base.x, base.y, base.z + height*0.72},
		radius*0.30, radius*0.26, 14, true, true,
	)
	m.strobe.addSphere(
		mfrlmVec3{base.x, base.y, base.z + height*0.70},
		radius*0.28, 8, 14,
	)
	// Clear polycarbonate protective strobe dome.
	m.glass.addCylinder(
		mfrlmVec3{base.x, base.y, base.z + height*0.16},
		mfrlmVec3{base.x, base.y, base.z + height*0.62},
		radius*0.95, radius*0.88, 20, false, false,
	)
	m.glass.addDomeZ(
		mfrlmVec3{base.x, base.y, base.z + height*0.62},
		radius*0.88, height*0.38, 8, 20,
	)
}

func mfrlmAddIndicatorLED(m *mfrlmMats, base mfrlmVec3, radius float64) {
	m.metal.addCylinder(
		base,
		mfrlmVec3{base.x, base.y, base.z + radius*0.85},
		radius*1.45, radius*1.30, 12, true, true,
	)
	m.led.addDomeZ(
		mfrlmVec3{base.x, base.y, base.z + radius*0.75},
		radius, radius*1.15, 6, 12,
	)
}

// ---------------------------------------------------------------------------
// Style 1: Classic Red Cast-Metal T-Bar Fire Pull Station with Strobe Horn
// ---------------------------------------------------------------------------

func mfrlmBuildPullStation(m *mfrlmMats, opts mfrlmOptions, rng *mfrlmRNG) {
	// Lower pull-station surface backbox (z=0 flush with wall).
	m.dark.addBox(mfrlmVec3{0, 0.088, 0.0025}, mfrlmVec3{0.126, 0.172, 0.005})
	m.body.addBox(mfrlmVec3{0, 0.088, 0.029}, mfrlmVec3{0.122, 0.168, 0.048})

	// Mounting flange ears on lower backbox.
	m.body.addBox(mfrlmVec3{0, 0.088, 0.009}, mfrlmVec3{0.142, 0.028, 0.010})
	mfrlmAddScrew(m, mfrlmVec3{-0.066, 0.088, 0.014}, 0.0030, 0.0024, rng)
	mfrlmAddScrew(m, mfrlmVec3{0.066, 0.088, 0.014}, 0.0030, 0.0024, rng)

	// Side conduit knockout plugs.
	m.body.addCylinder(mfrlmVec3{-0.061, 0.055, 0.030}, mfrlmVec3{-0.063, 0.055, 0.030}, 0.009, 0.0085, 12, false, true)
	m.body.addCylinder(mfrlmVec3{0.061, 0.055, 0.030}, mfrlmVec3{0.063, 0.055, 0.030}, 0.009, 0.0085, 12, false, true)

	// Cast-metal front housing bevel & frame rails around recessed pull chamber.
	m.body.addBox(mfrlmVec3{0, 0.150, 0.062}, mfrlmVec3{0.128, 0.046, 0.020})
	m.body.addBox(mfrlmVec3{0, 0.016, 0.062}, mfrlmVec3{0.128, 0.026, 0.020})
	m.body.addBox(mfrlmVec3{-0.050, 0.082, 0.062}, mfrlmVec3{0.028, 0.106, 0.020})
	m.body.addBox(mfrlmVec3{0.050, 0.082, 0.062}, mfrlmVec3{0.028, 0.106, 0.020})

	// Recessed dark pull chamber backplate & activation flag.
	m.dark.addBox(mfrlmVec3{0, 0.082, 0.055}, mfrlmVec3{0.074, 0.104, 0.008})
	// Internal plunger switch visible when pulled.
	m.metal.addCylinder(
		mfrlmVec3{0, 0.106, 0.058},
		mfrlmVec3{0, 0.106, 0.063 + 0.008*opts.Pulled},
		0.006, 0.005, 10, false, true,
	)
	if opts.Pulled > 0.05 {
		m.accent.addBox(mfrlmVec3{0, 0.118, 0.061}, mfrlmVec3{0.048, 0.014, 0.004})
	}

	// Upper header "FIRE" relief plaque & key-reset lock cylinder.
	m.accent.addBox(mfrlmVec3{0, 0.149, 0.074}, mfrlmVec3{0.092, 0.022, 0.004})
	m.body.addBox(mfrlmVec3{0, 0.149, 0.0765}, mfrlmVec3{0.074, 0.0035, 0.002})
	m.body.addBox(mfrlmVec3{0, 0.155, 0.0765}, mfrlmVec3{0.054, 0.0025, 0.002})
	m.metal.addCylinder(mfrlmVec3{0.046, 0.163, 0.072}, mfrlmVec3{0.046, 0.163, 0.077}, 0.0055, 0.0052, 12, false, true)
	m.dark.addBox(mfrlmVec3{0.046, 0.163, 0.0775}, mfrlmVec3{0.0018, 0.0055, 0.0012})

	// Lower "PULL DOWN" trim strip.
	m.accent.addBox(mfrlmVec3{0, 0.017, 0.0735}, mfrlmVec3{0.076, 0.011, 0.003})

	// Four front faceplate corner screws.
	mfrlmAddScrew(m, mfrlmVec3{-0.054, 0.162, 0.072}, 0.0028, 0.0020, rng)
	mfrlmAddScrew(m, mfrlmVec3{-0.054, 0.013, 0.072}, 0.0028, 0.0020, rng)
	mfrlmAddScrew(m, mfrlmVec3{0.054, 0.013, 0.072}, 0.0028, 0.0020, rng)

	// Actuated T-Bar Pull Handle pivoting around bottom hinge pin.
	pivot := mfrlmVec3{0, 0.042, 0.064}
	m.metal.addCylinder(
		mfrlmVec3{-0.038, pivot.y, pivot.z},
		mfrlmVec3{0.038, pivot.y, pivot.z},
		0.0032, 0.0032, 10, true, true,
	)
	pullAngle := opts.Pulled * 1.08 // up to ~62 deg outward & downward
	// Vertical T-bar stem.
	m.accent.addPivotedBox(mfrlmVec3{0, 0.074, 0.069}, mfrlmVec3{0.022, 0.064, 0.014}, pivot, pullAngle)
	// Horizontal T-bar top grip bar.
	m.accent.addPivotedBox(mfrlmVec3{0, 0.106, 0.077}, mfrlmVec3{0.068, 0.020, 0.020}, pivot, pullAngle)
	// Grip indentation ridge on T-bar.
	m.body.addPivotedBox(mfrlmVec3{0, 0.106, 0.088}, mfrlmVec3{0.052, 0.005, 0.003}, pivot, pullAngle)

	// Interconnecting steel conduit between lower pull station and upper strobe-horn.
	mfrlmAddConduitSegment(m, 0, 0.172, 0.214, 0.026, 0.011, false, rng)

	// Upper Strobe-Horn Combo Backbox & Housing (y=0.212..0.348).
	m.dark.addBox(mfrlmVec3{0, 0.280, 0.0025}, mfrlmVec3{0.152, 0.136, 0.005})
	m.body.addBox(mfrlmVec3{0, 0.280, 0.028}, mfrlmVec3{0.148, 0.132, 0.046})
	m.body.addBox(mfrlmVec3{0, 0.280, 0.056}, mfrlmVec3{0.142, 0.126, 0.014})

	// White "FIRE" side accent stripes on upper horn-strobe unit.
	m.accent.addBox(mfrlmVec3{-0.062, 0.280, 0.064}, mfrlmVec3{0.010, 0.102, 0.003})
	m.accent.addBox(mfrlmVec3{0.062, 0.280, 0.064}, mfrlmVec3{0.010, 0.102, 0.003})

	// Louvered piezo horn grille (lower half of upper unit).
	mfrlmAddLouverGrille(m, mfrlmVec3{0, 0.244, 0.064}, 0.102, 0.044, 0.009, 5)

	// Xenon fire-strobe beacon (upper half of upper unit).
	mfrlmAddStrobeBeacon(m, mfrlmVec3{0, 0.304, 0.062}, 0.026, 0.048)

	// Alarm indicator LED on upper-right bezel.
	mfrlmAddIndicatorLED(m, mfrlmVec3{0.046, 0.324, 0.063}, 0.0048)

	// Top surface conduit riser with wall saddle clamp.
	mfrlmAddConduitSegment(m, 0, 0.346, 0.420, 0.026, 0.011, true, rng)
}

// ---------------------------------------------------------------------------
// Style 2: Vintage Industrial Electric Fire Gong Bell & Break-Glass Box
// ---------------------------------------------------------------------------

func mfrlmBuildBell(m *mfrlmMats, opts mfrlmOptions, rng *mfrlmRNG) {
	// Lower Break-Glass Call Box (y=0.00..0.156).
	m.dark.addBox(mfrlmVec3{0, 0.078, 0.0025}, mfrlmVec3{0.132, 0.156, 0.005})
	m.body.addBox(mfrlmVec3{0, 0.078, 0.030}, mfrlmVec3{0.128, 0.152, 0.050})

	// Mounting lugs on lower cast-iron box.
	m.body.addBox(mfrlmVec3{0, 0.078, 0.010}, mfrlmVec3{0.152, 0.024, 0.010})
	mfrlmAddScrew(m, mfrlmVec3{-0.070, 0.078, 0.015}, 0.0030, 0.0024, rng)
	mfrlmAddScrew(m, mfrlmVec3{0.070, 0.078, 0.015}, 0.0030, 0.0024, rng)

	// Recessed break-glass cavity & bezel frame.
	m.dark.addBox(mfrlmVec3{0, 0.074, 0.054}, mfrlmVec3{0.088, 0.096, 0.010})
	m.body.addBox(mfrlmVec3{0, 0.138, 0.062}, mfrlmVec3{0.128, 0.032, 0.016})
	m.body.addBox(mfrlmVec3{0, 0.014, 0.062}, mfrlmVec3{0.128, 0.024, 0.016})
	m.body.addBox(mfrlmVec3{-0.054, 0.074, 0.062}, mfrlmVec3{0.020, 0.098, 0.016})
	m.body.addBox(mfrlmVec3{0.054, 0.074, 0.062}, mfrlmVec3{0.020, 0.098, 0.016})

	// Vintage top nameplate & corner fasteners.
	m.accent.addBox(mfrlmVec3{0, 0.138, 0.071}, mfrlmVec3{0.090, 0.016, 0.003})
	mfrlmAddScrew(m, mfrlmVec3{-0.055, 0.142, 0.070}, 0.0026, 0.0020, rng)
	mfrlmAddScrew(m, mfrlmVec3{0.055, 0.142, 0.070}, 0.0026, 0.0020, rng)
	mfrlmAddScrew(m, mfrlmVec3{-0.055, 0.014, 0.070}, 0.0026, 0.0020, rng)
	mfrlmAddScrew(m, mfrlmVec3{0.055, 0.014, 0.070}, 0.0026, 0.0020, rng)

	// Spring-loaded internal alarm push-button (extends forward when pulled/activated).
	btnDepth := 0.014 + 0.014*opts.Pulled
	m.metal.addCylinder(
		mfrlmVec3{0, 0.074, 0.056},
		mfrlmVec3{0, 0.074, 0.056 + btnDepth*0.45},
		0.018, 0.016, 16, false, true,
	)
	m.accent.addCylinder(
		mfrlmVec3{0, 0.074, 0.056 + btnDepth*0.40},
		mfrlmVec3{0, 0.074, 0.056 + btnDepth},
		0.014, 0.013, 16, false, true,
	)

	// Break-glass front pane (pivots open slightly when pulled > 0 so activated state is clear).
	glassPivot := mfrlmVec3{0, 0.122, 0.068}
	glassTilt := -opts.Pulled * 0.55
	m.glass.addPivotedBox(mfrlmVec3{0, 0.074, 0.068}, mfrlmVec3{0.086, 0.094, 0.004}, glassPivot, glassTilt)
	// Thin metal retention rim around glass.
	m.metal.addPivotedBox(mfrlmVec3{0, 0.028, 0.070}, mfrlmVec3{0.088, 0.005, 0.005}, glassPivot, glassTilt)

	// Small metal glass-breaker hammer hanging on side bracket.
	m.metal.addBox(mfrlmVec3{0.070, 0.112, 0.038}, mfrlmVec3{0.014, 0.008, 0.018})
	m.metal.addCylinder(mfrlmVec3{0.073, 0.110, 0.042}, mfrlmVec3{0.073, 0.050, 0.042}, 0.0032, 0.0032, 10, true, true)
	m.metal.addCylinder(mfrlmVec3{0.061, 0.050, 0.042}, mfrlmVec3{0.085, 0.050, 0.042}, 0.0065, 0.0045, 10, true, true)

	// Interconnecting galvanized steel conduit between break-glass box and gong bell.
	mfrlmAddConduitSegment(m, 0, 0.154, 0.215, 0.026, 0.011, false, rng)

	// Upper Gong Bell Rear Cast-Iron Base & Solenoid Striker Housing (y=0.20..0.38).
	bellCenter := mfrlmVec3{0, 0.296, 0.044}
	m.dark.addCylinder(
		mfrlmVec3{0, bellCenter.y, 0.002},
		mfrlmVec3{0, bellCenter.y, 0.044},
		0.064, 0.058, 22, true, true,
	)

	// Domed Red Fire Gong Bell (lathe profile around +Z).
	bellProfile := [][2]float64{
		{0.092, 0.000},
		{0.094, 0.006},
		{0.091, 0.014},
		{0.086, 0.026},
		{0.076, 0.040},
		{0.061, 0.053},
		{0.042, 0.062},
		{0.022, 0.067},
		{0.008, 0.068},
		{0.001, 0.066},
	}
	m.body.addLatheZ(bellCenter, bellProfile, 28)
	// Inner bell rim underside lip for solid silhouette from below.
	m.dark.addCylinder(
		mfrlmVec3{0, bellCenter.y, bellCenter.z - 0.002},
		mfrlmVec3{0, bellCenter.y, bellCenter.z + 0.004},
		0.088, 0.088, 24, true, false,
	)

	// Central chrome acorn cap nut & washer at bell apex.
	m.metal.addCylinder(
		mfrlmVec3{0, bellCenter.y, bellCenter.z + 0.065},
		mfrlmVec3{0, bellCenter.y, bellCenter.z + 0.073},
		0.014, 0.013, 14, false, true,
	)
	m.metal.addDomeZ(
		mfrlmVec3{0, bellCenter.y, bellCenter.z + 0.072},
		0.011, 0.012, 6, 14,
	)

	// Protruding motorized solenoid striker housing at lower bell rim.
	m.dark.addBox(mfrlmVec3{0, 0.194, 0.042}, mfrlmVec3{0.048, 0.036, 0.046})
	m.metal.addBox(mfrlmVec3{0, 0.194, 0.066}, mfrlmVec3{0.036, 0.022, 0.004})
	// Oscillating striker arm & head (pivots toward/against bell rim with pulled state).
	strikerPivot := mfrlmVec3{0, 0.200, 0.066}
	strikerAngle := 0.22 - 0.34*opts.Pulled
	m.metal.addPivotedBox(mfrlmVec3{0, 0.214, 0.072}, mfrlmVec3{0.006, 0.030, 0.006}, strikerPivot, strikerAngle)
	strikerHead := mfrlmRotateAroundX(mfrlmVec3{0, 0.228, 0.074}, strikerPivot, strikerAngle)
	m.metal.addSphere(strikerHead, 0.0095, 8, 12)

	// Compact pilot strobe beacon & alarm indicator LED on upper-left/right bell mounting shoulder.
	m.body.addBox(mfrlmVec3{-0.068, 0.210, 0.028}, mfrlmVec3{0.034, 0.034, 0.044})
	mfrlmAddStrobeBeacon(m, mfrlmVec3{-0.068, 0.210, 0.050}, 0.013, 0.028)
	mfrlmAddIndicatorLED(m, mfrlmVec3{0.048, 0.196, 0.052}, 0.0050)

	// Top surface conduit riser with wall saddle clamp.
	mfrlmAddConduitSegment(m, 0, 0.354, 0.440, 0.026, 0.011, true, rng)
}

// ---------------------------------------------------------------------------
// Style 3: Modern Commercial Dual-Action Pull Station with Lift Cover
// ---------------------------------------------------------------------------

func mfrlmBuildModern(m *mfrlmMats, opts mfrlmOptions, rng *mfrlmRNG) {
	// Sleek continuous commercial red backbox (y=0.00..0.345).
	m.dark.addBox(mfrlmVec3{0, 0.172, 0.002}, mfrlmVec3{0.146, 0.344, 0.004})
	m.body.addBox(mfrlmVec3{0, 0.172, 0.024}, mfrlmVec3{0.142, 0.340, 0.040})
	// Chamfered sleek front bezel.
	m.body.addBox(mfrlmVec3{0, 0.172, 0.048}, mfrlmVec3{0.136, 0.332, 0.010})
	// Horizontal recessed divider channel between lower pull module and upper strobe/horn.
	m.dark.addBox(mfrlmVec3{0, 0.204, 0.052}, mfrlmVec3{0.138, 0.008, 0.006})

	// Lower Dual-Action Pull Station Module (y=0.012..0.194).
	m.accent.addBox(mfrlmVec3{0, 0.168, 0.0545}, mfrlmVec3{0.108, 0.026, 0.004})
	m.body.addBox(mfrlmVec3{0, 0.168, 0.057}, mfrlmVec3{0.084, 0.004, 0.002})
	// Recessed dual-action chamber.
	m.dark.addBox(mfrlmVec3{0, 0.086, 0.050}, mfrlmVec3{0.094, 0.118, 0.008})

	// Upper "PUSH IN" hinged flap (depresses inward during first phase of pull).
	pushFrac := math.Min(1.0, opts.Pulled*2.0)
	pushPivot := mfrlmVec3{0, 0.142, 0.055}
	m.accent.addPivotedBox(mfrlmVec3{0, 0.124, 0.058}, mfrlmVec3{0.082, 0.032, 0.008}, pushPivot, -pushFrac*0.32)

	// Lower "PULL DOWN" angled lever (pivots outward & downward with pulled state).
	leverPivot := mfrlmVec3{0, 0.040, 0.056}
	leverAngle := opts.Pulled * 1.02
	m.body.addPivotedBox(mfrlmVec3{0, 0.072, 0.062}, mfrlmVec3{0.078, 0.062, 0.014}, leverPivot, leverAngle)
	m.accent.addPivotedBox(mfrlmVec3{0, 0.094, 0.070}, mfrlmVec3{0.064, 0.014, 0.004}, leverPivot, leverAngle)
	m.metal.addCylinder(
		mfrlmVec3{-0.042, leverPivot.y, leverPivot.z},
		mfrlmVec3{0.042, leverPivot.y, leverPivot.z},
		0.0028, 0.0028, 10, true, true,
	)

	// Clear Polycarbonate Protective Lift Cover hinged at top of pull station.
	coverPivot := mfrlmVec3{0, 0.194, 0.054}
	// Top red hinge bar & hinge pin.
	m.body.addBox(mfrlmVec3{0, 0.194, 0.058}, mfrlmVec3{0.122, 0.012, 0.012})
	m.metal.addCylinder(mfrlmVec3{-0.064, 0.194, 0.058}, mfrlmVec3{0.064, 0.194, 0.058}, 0.0030, 0.0030, 10, true, true)

	// Lifts upward and forward (+Y, +Z) as pulled goes 0 -> 1.
	coverAngle := -opts.Pulled * 1.36 // up to ~78 deg lifted
	// Front clear polycarbonate face.
	m.glass.addPivotedBox(mfrlmVec3{0, 0.104, 0.092}, mfrlmVec3{0.122, 0.178, 0.0045}, coverPivot, coverAngle)
	// Left & right clear protective side skirts.
	m.glass.addPivotedBox(mfrlmVec3{-0.060, 0.104, 0.073}, mfrlmVec3{0.0045, 0.178, 0.038}, coverPivot, coverAngle)
	m.glass.addPivotedBox(mfrlmVec3{0.060, 0.104, 0.073}, mfrlmVec3{0.0045, 0.178, 0.038}, coverPivot, coverAngle)
	// Top lip & bottom finger-lift grip ear.
	m.glass.addPivotedBox(mfrlmVec3{0, 0.192, 0.073}, mfrlmVec3{0.122, 0.0045, 0.038}, coverPivot, coverAngle)
	m.accent.addPivotedBox(mfrlmVec3{0, 0.017, 0.095}, mfrlmVec3{0.056, 0.010, 0.006}, coverPivot, coverAngle)

	// Upper Commercial Strobe & Piezo Horn Module (y=0.212..0.336).
	m.accent.addBox(mfrlmVec3{-0.058, 0.274, 0.054}, mfrlmVec3{0.008, 0.104, 0.003})
	m.accent.addBox(mfrlmVec3{0.058, 0.274, 0.054}, mfrlmVec3{0.008, 0.104, 0.003})

	// Louvered piezo horn grille (lower band of upper module).
	mfrlmAddLouverGrille(m, mfrlmVec3{0, 0.236, 0.054}, 0.096, 0.038, 0.008, 5)

	// Compact high-intensity xenon strobe beacon (upper band).
	mfrlmAddStrobeBeacon(m, mfrlmVec3{0, 0.296, 0.053}, 0.025, 0.044)

	// Alarm status indicator LED & flush test keyhole.
	mfrlmAddIndicatorLED(m, mfrlmVec3{0.045, 0.318, 0.053}, 0.0045)
	m.metal.addCylinder(mfrlmVec3{-0.045, 0.318, 0.053}, mfrlmVec3{-0.045, 0.318, 0.056}, 0.0045, 0.0042, 10, false, true)
	m.dark.addBox(mfrlmVec3{-0.045, 0.318, 0.0565}, mfrlmVec3{0.0016, 0.0045, 0.0010})

	// Corner mounting screws on backbox flange.
	mfrlmAddScrew(m, mfrlmVec3{-0.062, 0.330, 0.053}, 0.0024, 0.0018, rng)
	mfrlmAddScrew(m, mfrlmVec3{0.062, 0.330, 0.053}, 0.0024, 0.0018, rng)

	// Top surface conduit riser with compression nut & wall saddle clamp.
	mfrlmAddConduitSegment(m, 0, 0.342, 0.420, 0.024, 0.010, true, rng)
}

// ---------------------------------------------------------------------------
// Normalization & Scene Assembly
// ---------------------------------------------------------------------------

type mfrlmTransform struct {
	cx, minY, minZ float64
	sx, sy, sz     float64
}

func mfrlmComputeBounds(m *mfrlmMats) ([3]float64, [3]float64, bool) {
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
	return bMin, bMax, hasVerts
}

func mfrlmComputeTransform(m *mfrlmMats, targetW, targetD, targetH float64) mfrlmTransform {
	bMin, bMax, hasVerts := mfrlmComputeBounds(m)
	if !hasVerts {
		return mfrlmTransform{sx: 1, sy: 1, sz: 1}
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
	return mfrlmTransform{
		cx:   0.5 * (bMin[0] + bMax[0]),
		minY: bMin[1],
		minZ: bMin[2],
		sx:   sx,
		sy:   sy,
		sz:   sz,
	}
}

func mfrlmApplyTransform(m *mfrlmMats, tr mfrlmTransform) {
	invX, invY, invZ := 1.0/tr.sx, 1.0/tr.sy, 1.0/tr.sz
	for _, sub := range m.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - tr.cx) * tr.sx),
				Y: float32((float64(p.Y) - tr.minY) * tr.sy),
				Z: float32((float64(p.Z) - tr.minZ) * tr.sz),
			}
			n := sub.normals[i]
			nx := float64(n.X) * invX
			ny := float64(n.Y) * invY
			nz := float64(n.Z) * invZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l < 1e-12 {
				nx, ny, nz = 0, 0, 1
			} else {
				nx /= l
				ny /= l
				nz /= l
			}
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mfrlmBuildStyleGeometry(mats *mfrlmMats, opts mfrlmOptions, rng *mfrlmRNG) error {
	switch opts.Style {
	case "pullstation":
		mfrlmBuildPullStation(mats, opts, rng)
	case "bell":
		mfrlmBuildBell(mats, opts, rng)
	case "modern":
		mfrlmBuildModern(mats, opts, rng)
	default:
		return fmt.Errorf("gen mesh firealarm: unsupported style %q", opts.Style)
	}
	return nil
}

type mfrlmPalette struct {
	bodyColor    math3d.Vec4
	bodyMetal    float32
	bodyRough    float32
	accentColor  math3d.Vec4
	accentMetal  float32
	accentRough  float32
	conduitColor math3d.Vec4
	conduitMetal float32
	conduitRough float32
	metalColor   math3d.Vec4
	metalMetal   float32
	metalRough   float32
	darkColor    math3d.Vec4
	glassColor   math3d.Vec4
	glassRough   float32
}

func mfrlmMaterialPalette(preset string) mfrlmPalette {
	switch preset {
	case "weathered":
		return mfrlmPalette{
			bodyColor:    math3d.Vec4{X: 0.56, Y: 0.11, Z: 0.09, W: 1.0},
			bodyMetal:    0.26,
			bodyRough:    0.66,
			accentColor:  math3d.Vec4{X: 0.80, Y: 0.77, Z: 0.70, W: 1.0},
			accentMetal:  0.06,
			accentRough:  0.62,
			conduitColor: math3d.Vec4{X: 0.42, Y: 0.43, Z: 0.44, W: 1.0},
			conduitMetal: 0.76,
			conduitRough: 0.58,
			metalColor:   math3d.Vec4{X: 0.62, Y: 0.54, Z: 0.36, W: 1.0},
			metalMetal:   0.82,
			metalRough:   0.46,
			darkColor:    math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
			glassColor:   math3d.Vec4{X: 0.86, Y: 0.84, Z: 0.76, W: 0.44},
			glassRough:   0.26,
		}
	case "brass":
		return mfrlmPalette{
			bodyColor:    math3d.Vec4{X: 0.52, Y: 0.07, Z: 0.08, W: 1.0},
			bodyMetal:    0.40,
			bodyRough:    0.32,
			accentColor:  math3d.Vec4{X: 0.94, Y: 0.90, Z: 0.80, W: 1.0},
			accentMetal:  0.08,
			accentRough:  0.34,
			conduitColor: math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.24, W: 1.0},
			conduitMetal: 0.90,
			conduitRough: 0.26,
			metalColor:   math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.30, W: 1.0},
			metalMetal:   0.92,
			metalRough:   0.22,
			darkColor:    math3d.Vec4{X: 0.11, Y: 0.09, Z: 0.08, W: 1.0},
			glassColor:   math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.90, W: 0.36},
			glassRough:   0.10,
		}
	case "industrial":
		return mfrlmPalette{
			bodyColor:    math3d.Vec4{X: 0.74, Y: 0.10, Z: 0.08, W: 1.0},
			bodyMetal:    0.34,
			bodyRough:    0.44,
			accentColor:  math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.10, W: 1.0},
			accentMetal:  0.10,
			accentRough:  0.40,
			conduitColor: math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.41, W: 1.0},
			conduitMetal: 0.84,
			conduitRough: 0.42,
			metalColor:   math3d.Vec4{X: 0.70, Y: 0.72, Z: 0.75, W: 1.0},
			metalMetal:   0.88,
			metalRough:   0.30,
			darkColor:    math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.10, W: 1.0},
			glassColor:   math3d.Vec4{X: 0.86, Y: 0.90, Z: 0.94, W: 0.36},
			glassRough:   0.12,
		}
	default: // "red"
		return mfrlmPalette{
			bodyColor:    math3d.Vec4{X: 0.82, Y: 0.08, Z: 0.07, W: 1.0},
			bodyMetal:    0.32,
			bodyRough:    0.30,
			accentColor:  math3d.Vec4{X: 0.93, Y: 0.92, Z: 0.90, W: 1.0},
			accentMetal:  0.06,
			accentRough:  0.34,
			conduitColor: math3d.Vec4{X: 0.66, Y: 0.69, Z: 0.72, W: 1.0},
			conduitMetal: 0.86,
			conduitRough: 0.34,
			metalColor:   math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.85, W: 1.0},
			metalMetal:   0.92,
			metalRough:   0.20,
			darkColor:    math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
			glassColor:   math3d.Vec4{X: 0.90, Y: 0.94, Z: 0.98, W: 0.34},
			glassRough:   0.08,
		}
	}
}

func mfrlmBuildScene(opts mfrlmOptions) (*scenemodel.Built, mfrlmReport, error) {
	mats := mfrlmNewMats()
	rng := mfrlmNewRNG(opts.Seed)
	if err := mfrlmBuildStyleGeometry(mats, opts, rng); err != nil {
		return nil, mfrlmReport{}, err
	}

	// Normalize against the resting (pulled=0) assembly envelope so actuated handles
	// and lifted covers extend naturally without compressing the wall-mounted housing.
	var tr mfrlmTransform
	if opts.Pulled == 0 {
		tr = mfrlmComputeTransform(mats, opts.Width, opts.Depth, opts.Height)
	} else {
		refOpts := opts
		refOpts.Pulled = 0
		refMats := mfrlmNewMats()
		refRNG := mfrlmNewRNG(opts.Seed)
		if err := mfrlmBuildStyleGeometry(refMats, refOpts, refRNG); err != nil {
			return nil, mfrlmReport{}, err
		}
		tr = mfrlmComputeTransform(refMats, opts.Width, opts.Depth, opts.Height)
	}
	mfrlmApplyTransform(mats, tr)

	pal := mfrlmMaterialPalette(opts.Material)

	strobeMat := scenemodel.Material{
		Name:      "firealarm_strobe",
		BaseColor: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.84, W: 1.0},
		Metallic:  0.12,
		Roughness: 0.18,
	}
	ledMat := scenemodel.Material{
		Name:      "firealarm_led",
		BaseColor: math3d.Vec4{X: 0.44, Y: 0.06, Z: 0.06, W: 1.0},
		Metallic:  0.08,
		Roughness: 0.22,
	}
	if opts.Lit {
		strobeMat.BaseColor = math3d.Vec4{X: 1.00, Y: 0.97, Z: 0.88, W: 1.0}
		strobeMat.Emissive = math3d.Vec3{X: 1.00, Y: 0.94, Z: 0.78}
		ledMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.12, Z: 0.08, W: 1.0}
		ledMat.Emissive = math3d.Vec3{X: 0.96, Y: 0.10, Z: 0.06}
	}

	type matDef struct {
		sub *mfrlmSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:        "firealarm_body",
				DoubleSided: true,
				BaseColor:   pal.bodyColor,
				Metallic:    pal.bodyMetal,
				Roughness:   pal.bodyRough,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "firealarm_accent",
				BaseColor: pal.accentColor,
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: mats.conduit,
			mat: scenemodel.Material{
				Name:      "firealarm_conduit",
				BaseColor: pal.conduitColor,
				Metallic:  pal.conduitMetal,
				Roughness: pal.conduitRough,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "firealarm_metal",
				BaseColor: pal.metalColor,
				Metallic:  pal.metalMetal,
				Roughness: pal.metalRough,
			},
		},
		{
			sub: mats.dark,
			mat: scenemodel.Material{
				Name:      "firealarm_dark",
				BaseColor: pal.darkColor,
				Metallic:  0.14,
				Roughness: 0.78,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "firealarm_glass",
				BaseColor:   pal.glassColor,
				Metallic:    0.06,
				Roughness:   pal.glassRough,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{sub: mats.strobe, mat: strobeMat},
		{sub: mats.led, mat: ledMat},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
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
	nodeName := "firealarm_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mfrlmReport{}, fmt.Errorf("gen mesh firealarm: build scene graph: %w", err)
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

	rep := mfrlmReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Pulled:      opts.Pulled,
		Lit:         opts.Lit,
		Material:    opts.Material,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mfrlmCleanVec3(bMin),
		BoundsMax:   mfrlmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfrlmWriteGLB(outPath string, opts mfrlmOptions) (mfrlmReport, error) {
	built, rep, err := mfrlmBuildScene(opts)
	if err != nil {
		return mfrlmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfrlmReport{}, fmt.Errorf("gen mesh firealarm: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfrlmReport{}, fmt.Errorf("gen mesh firealarm: mkdir: %w", err)
	}
	if err := mfrlmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfrlmReport{}, fmt.Errorf("gen mesh firealarm: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mfrlmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfirealarm-*.tmp")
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
