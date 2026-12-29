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
	mwldDefaultPreset = "mig"
	mwldDefaultScale  = 1.0
	mwldDefaultHelmet = true
	mwldDefaultCables = true
	mwldDefaultSeed   = int64(1)
)

var MeshwelderCommand = &clikit.Command{
	Name:    "meshwelder",
	Summary: "Generate procedural welding cart, oxy-acetylene trolley, robotic arm, spot welder, portable inverter, plasma rig, MIG/TIG cart, twin-tank oxy-acetylene cart, and plasma-cutter cart GLBs",
	Define:  mwldWelderDefine,
}

type mwldOptions struct {
	Preset string
	Scale  float64
	Helmet bool
	Cables bool
	Color  string
	Seed   int64
}

type mwldReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Helmet    bool       `json:"helmet"`
	Cables    bool       `json:"cables"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mwldWelderResult struct {
	clikit.Result
	mwldReport
}

func mwldWelderDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		helmet  bool
		cables  bool
		color   string
		seed    int64
		asJSON  bool
		cart    mwldcFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwldDefaultPreset, "welder `style`: mig, oxy, robot, spot, portable, or plasma, or mig-tig, twin-tank, or plasma-cutter for the workshop MIG/TIG welder cart, twin-tank oxy-acetylene cart and sci-fi plasma-cutter cart, which take -length, -width, -height, -material and -lit; kiln gen mesh robotarm is the full version of robot, with its pose and yaw to set")
	fs.Float64Var(&scale, "scale", mwldDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&helmet, "helmet", mwldDefaultHelmet, "include a welding hood/helmet resting on the unit")
	fs.BoolVar(&cables, "cables", mwldDefaultCables, "include coiled torch, hose, and ground clamp cables")
	fs.StringVar(&color, "color", "", "body paint `color` theme: blue, red, yellow, industrial, or scifi (default per style)")
	fs.Int64Var(&seed, "seed", mwldDefaultSeed, "deterministic PRNG `seed` for pose and cable variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	cart.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh welder takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh welder needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mwldcStyles[preset]; ok {
			return mwldcRun(a, set, mwldcArgs{preset: preset, helmet: helmet, seed: seed, out: outPath, asJSON: asJSON, flags: cart})
		}
		switch preset {
		case "mig", "oxy", "robot", "spot", "portable", "plasma":
		default:
			return clikit.Usagef("-style must be mig, oxy, robot, spot, portable, plasma, mig-tig, twin-tank, or plasma-cutter, got %q", preset)
		}
		for _, name := range mwldcOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style mig-tig, twin-tank, or plasma-cutter only", name)
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color == "" {
			color = mwldDefaultColorForPreset(preset)
		}
		switch color {
		case "blue", "red", "yellow", "industrial", "scifi":
		default:
			return clikit.Usagef("-color must be blue, red, yellow, industrial, or scifi, got %q", color)
		}

		opts := mwldOptions{
			Preset: preset,
			Scale:  scale,
			Helmet: helmet,
			Cables: cables,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mwldWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwldWelderResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwelder"},
			mwldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, helmet=%t, cables=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Helmet, rep.Cables, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwldDefaultColorForPreset(preset string) string {
	switch preset {
	case "mig":
		return "blue"
	case "oxy":
		return "red"
	case "robot":
		return "yellow"
	case "spot":
		return "industrial"
	case "portable":
		return "red"
	case "plasma":
		return "scifi"
	default:
		return "blue"
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mwldRNG struct {
	state uint64
}

func mwldNewRNG(seed int64) *mwldRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mwldRNG{state: s}
}

func (r *mwldRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mwldRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mwldRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mwldVec3 struct {
	x, y, z float64
}

func (v mwldVec3) add(o mwldVec3) mwldVec3 { return mwldVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mwldVec3) sub(o mwldVec3) mwldVec3 { return mwldVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mwldVec3) scale(s float64) mwldVec3 {
	return mwldVec3{v.x * s, v.y * s, v.z * s}
}
func (v mwldVec3) dot(o mwldVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mwldVec3) cross(o mwldVec3) mwldVec3 {
	return mwldVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mwldVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mwldVec3) norm() mwldVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwldVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mwldOrthoBasis(dir mwldVec3) (mwldVec3, mwldVec3) {
	d := dir.norm()
	ref := mwldVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mwldVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mwldRotateEuler(p mwldVec3, yaw, pitch, roll float64) mwldVec3 {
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
	return mwldVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mwldCleanVec3(v [3]float64) [3]float64 {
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

type mwldSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwldSubmesh) addVert(p, n mwldVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwldSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mwldSubmesh) addQuad(p0, p1, p2, p3, n mwldVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mwldSubmesh) addBox(center, size mwldVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mwldSubmesh) addOrientedBox(center, size mwldVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mwldVec3
		n   mwldVec3
	}
	faces := []face{
		// +Z front
		{[4]mwldVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, mwldVec3{0, 0, 1}},
		// -Z back
		{[4]mwldVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, mwldVec3{0, 0, -1}},
		// +X right
		{[4]mwldVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, mwldVec3{1, 0, 0}},
		// -X left
		{[4]mwldVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, mwldVec3{-1, 0, 0}},
		// +Y top
		{[4]mwldVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, mwldVec3{0, 1, 0}},
		// -Y bottom
		{[4]mwldVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, mwldVec3{0, -1, 0}},
	}
	for _, f := range faces {
		rn := mwldRotateEuler(f.n, yaw, pitch, roll)
		var rp [4]mwldVec3
		for i := 0; i < 4; i++ {
			rp[i] = mwldRotateEuler(f.pts[i], yaw, pitch, roll).add(center)
		}
		s.addQuad(rp[0], rp[1], rp[2], rp[3], rn, 0, 0, 1, 1)
	}
}

func (s *mwldSubmesh) addCylinder(p0, p1 mwldVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mwldOrthoBasis(dir)
	slope := (r0 - r1) / length

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		bPt := p0.add(radial.scale(r0))
		tPt := p1.add(radial.scale(r1))
		s.addVert(bPt, n, frac, 0)
		s.addVert(tPt, n, frac, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := base + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		s.addTri(b0, b1, t1)
		s.addTri(b0, t1, t0)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.add(u.scale(ca * r0)).add(v.scale(sa * r0))
			s.addVert(pt, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.add(u.scale(ca * r1)).add(v.scale(sa * r1))
			s.addVert(pt, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (s *mwldSubmesh) addSphere(center mwldVec3, radius float64, stacks, slices int) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 6 {
		slices = 6
	}
	base := uint32(len(s.positions))
	stride := uint32(slices + 1)
	for st := 0; st <= stacks; st++ {
		vf := float64(st) / float64(stacks)
		phi := vf * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			uf := float64(sl) / float64(slices)
			theta := uf * 2 * math.Pi
			ct, stheta := math.Cos(theta), math.Sin(theta)
			n := mwldVec3{sp * ct, cp, sp * stheta}
			p := center.add(n.scale(radius))
			s.addVert(p, n, uf, vf)
		}
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			i0 := base + uint32(st)*stride + uint32(sl)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.addTri(i0, i1, i2)
			s.addTri(i1, i3, i2)
		}
	}
}

func (s *mwldSubmesh) addTorus(center mwldVec3, majorR, minorR float64, majorSegs, minorSegs int, axis mwldVec3) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	d := axis.norm()
	u, v := mwldOrthoBasis(d)
	base := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		theta := uf * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(radial.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			phi := vf * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radial.scale(cp).add(d.scale(sp))
			p := ringCenter.add(n.scale(minorR))
			s.addVert(p, n, uf, vf)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.addTri(i0, i2, i1)
			s.addTri(i1, i2, i3)
		}
	}
}

func (s *mwldSubmesh) addTube(points []mwldVec3, radius float64, radialSegs int) {
	if len(points) < 2 || radius <= 0 {
		return
	}
	if radialSegs < 4 {
		radialSegs = 4
	}
	nPts := len(points)
	base := uint32(len(s.positions))
	stride := uint32(radialSegs + 1)

	var prevU mwldVec3
	for i := 0; i < nPts; i++ {
		var tangent mwldVec3
		switch {
		case i == 0:
			tangent = points[1].sub(points[0]).norm()
		case i == nPts-1:
			tangent = points[nPts-1].sub(points[nPts-2]).norm()
		default:
			t0 := points[i].sub(points[i-1]).norm()
			t1 := points[i+1].sub(points[i]).norm()
			tangent = t0.add(t1).norm()
			if tangent.len() < 1e-6 {
				tangent = t1
			}
		}
		var u, v mwldVec3
		if i == 0 {
			u, v = mwldOrthoBasis(tangent)
		} else {
			// Parallel transport to minimize twist along the tube.
			proj := prevU.sub(tangent.scale(prevU.dot(tangent)))
			if proj.len() < 1e-6 {
				u, v = mwldOrthoBasis(tangent)
			} else {
				u = proj.norm()
				v = tangent.cross(u).norm()
			}
		}
		prevU = u
		vf := float64(i) / float64(nPts-1)
		for j := 0; j <= radialSegs; j++ {
			uf := float64(j) / float64(radialSegs)
			ang := uf * 2 * math.Pi
			n := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			p := points[i].add(n.scale(radius))
			s.addVert(p, n, uf, vf)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.addTri(i0, i1, i2)
			s.addTri(i1, i3, i2)
		}
	}
}

// ---------------------------------------------------------------------------
// Material Palette & Shared Welder Prop Components
// ---------------------------------------------------------------------------

type mwldMats struct {
	body    *mwldSubmesh
	steel   *mwldSubmesh
	rubber  *mwldSubmesh
	tankA   *mwldSubmesh
	tankB   *mwldSubmesh
	brass   *mwldSubmesh
	helmet  *mwldSubmesh
	visor   *mwldSubmesh
	allList []*mwldSubmesh
}

func mwldNewMats() *mwldMats {
	m := &mwldMats{
		body:   &mwldSubmesh{},
		steel:  &mwldSubmesh{},
		rubber: &mwldSubmesh{},
		tankA:  &mwldSubmesh{},
		tankB:  &mwldSubmesh{},
		brass:  &mwldSubmesh{},
		helmet: &mwldSubmesh{},
		visor:  &mwldSubmesh{},
	}
	m.allList = []*mwldSubmesh{m.body, m.steel, m.rubber, m.tankA, m.tankB, m.brass, m.helmet, m.visor}
	return m
}

type mwldPalette struct {
	bodyColor  [3]float32
	bodyMetal  float32
	bodyRough  float32
	tankAColor [3]float32
	tankBColor [3]float32
	visorColor [3]float32
	visorEmis  [3]float32
}

func mwldPaletteFor(color, preset string) mwldPalette {
	p := mwldPalette{
		bodyColor:  [3]float32{0.10, 0.36, 0.72},
		bodyMetal:  0.35,
		bodyRough:  0.36,
		tankAColor: [3]float32{0.12, 0.42, 0.22}, // Argon/Oxygen green
		tankBColor: [3]float32{0.46, 0.11, 0.14}, // Acetylene maroon
		visorColor: [3]float32{0.05, 0.14, 0.11},
		visorEmis:  [3]float32{0.0, 0.0, 0.0},
	}
	switch color {
	case "blue":
		p.bodyColor = [3]float32{0.09, 0.35, 0.74}
	case "red":
		p.bodyColor = [3]float32{0.72, 0.13, 0.12}
	case "yellow":
		p.bodyColor = [3]float32{0.92, 0.66, 0.08}
	case "industrial":
		p.bodyColor = [3]float32{0.28, 0.33, 0.31}
		p.bodyMetal = 0.50
		p.bodyRough = 0.46
	case "scifi":
		p.bodyColor = [3]float32{0.22, 0.29, 0.36}
		p.bodyMetal = 0.62
		p.bodyRough = 0.30
		p.tankAColor = [3]float32{0.18, 0.32, 0.38}
		p.tankBColor = [3]float32{0.78, 0.42, 0.08}
	}
	if preset == "plasma" {
		p.visorColor = [3]float32{0.14, 0.85, 0.98}
		p.visorEmis = [3]float32{0.22, 1.35, 1.85}
	}
	return p
}

// mwldAddGasCylinder builds a pressurized shielding-gas or fuel tank with dome, valve collar, and twin-gauge brass regulator.
func mwldAddGasCylinder(m *mwldMats, tankSub *mwldSubmesh, basePos mwldVec3, radius, bodyHeight float64, yaw float64) {
	p0 := basePos
	p1 := basePos.add(mwldVec3{0, bodyHeight, 0})
	// Cylinder body + domed shoulder
	tankSub.addCylinder(p0, p1, radius, radius, 18, true, false)
	tankSub.addSphere(p1, radius, 8, 18)

	// Foot ring
	m.steel.addTorus(basePos.add(mwldVec3{0, 0.015, 0}), radius*0.98, 0.012, 16, 6, mwldVec3{0, 1, 0})

	// Threaded neck collar
	neckBase := p1.add(mwldVec3{0, radius * 0.88, 0})
	neckTop := neckBase.add(mwldVec3{0, 0.055, 0})
	m.steel.addCylinder(neckBase, neckTop, radius*0.30, radius*0.26, 12, true, true)

	// Brass valve stem & handwheel
	valveTop := neckTop.add(mwldVec3{0, 0.065, 0})
	m.brass.addCylinder(neckTop, valveTop, 0.016, 0.016, 10, true, true)
	wheelCenter := valveTop.add(mwldVec3{0, 0.012, 0})
	m.rubber.addTorus(wheelCenter, 0.036, 0.008, 14, 6, mwldVec3{0, 1, 0})
	m.brass.addCylinder(wheelCenter.add(mwldVec3{-0.034, 0, 0}), wheelCenter.add(mwldVec3{0.034, 0, 0}), 0.005, 0.005, 6, false, false)
	m.brass.addCylinder(wheelCenter.add(mwldVec3{0, 0, -0.034}), wheelCenter.add(mwldVec3{0, 0, 0.034}), 0.005, 0.005, 6, false, false)

	// Twin-gauge brass regulator projecting outward along yaw
	fwd := mwldRotateEuler(mwldVec3{0, 0, 1}, yaw, 0, 0)
	right := mwldRotateEuler(mwldVec3{1, 0, 0}, yaw, 0, 0)
	regBase := neckTop.add(mwldVec3{0, 0.032, 0})
	regBody := regBase.add(fwd.scale(0.068))
	m.brass.addCylinder(regBase, regBody, 0.013, 0.013, 8, true, true)
	m.brass.addSphere(regBody, 0.026, 6, 10)

	// Left and right pressure gauges
	for _, side := range []float64{-1, 1} {
		gPos := regBody.add(right.scale(side * 0.042)).add(mwldVec3{0, 0.045, 0})
		m.brass.addCylinder(regBody, gPos, 0.007, 0.007, 6, false, false)
		gBack := gPos.sub(fwd.scale(0.012))
		gFront := gPos.add(fwd.scale(0.012))
		m.brass.addCylinder(gBack, gFront, 0.028, 0.028, 12, true, true)
		m.visor.addCylinder(gFront, gFront.add(fwd.scale(0.004)), 0.023, 0.023, 12, false, true)
	}
}

// mwldAddWheel builds a rubber tire wheel with steel rim and hub cap along the X axis.
func mwldAddWheel(m *mwldMats, center mwldVec3, radius, width float64) {
	halfW := width * 0.5
	m.rubber.addCylinder(center.add(mwldVec3{-halfW, 0, 0}), center.add(mwldVec3{halfW, 0, 0}), radius, radius, 18, true, true)
	m.steel.addCylinder(center.add(mwldVec3{-halfW * 1.06, 0, 0}), center.add(mwldVec3{halfW * 1.06, 0, 0}), radius*0.58, radius*0.58, 14, true, true)
	m.brass.addCylinder(center.add(mwldVec3{-halfW * 1.18, 0, 0}), center.add(mwldVec3{halfW * 1.18, 0, 0}), radius*0.22, radius*0.22, 10, true, true)
}

// mwldAddCaster builds a swivel steel fork with small rubber caster wheel grounded at y=0.
func mwldAddCaster(m *mwldMats, mountPos mwldVec3, wheelR float64) {
	wheelCenter := mwldVec3{mountPos.x, wheelR, mountPos.z}
	m.steel.addBox(mountPos.add(mwldVec3{0, -0.012, 0}), mwldVec3{0.065, 0.014, 0.065})
	for _, sx := range []float64{-0.022, 0.022} {
		m.steel.addCylinder(
			mountPos.add(mwldVec3{sx, -0.015, 0}),
			wheelCenter.add(mwldVec3{sx, 0, 0}),
			0.006, 0.006, 6, true, true,
		)
	}
	mwldAddWheel(m, wheelCenter, wheelR, 0.028)
}

// mwldAddHelmet builds a polycarbonate auto-darkening welding helmet resting cleanly at basePos.
func mwldAddHelmet(m *mwldMats, basePos mwldVec3, yaw float64) {
	c := basePos.add(mwldVec3{0, 0.135, 0})
	// Main front face shield (slightly angled)
	m.helmet.addOrientedBox(c.add(mwldRotateEuler(mwldVec3{0, 0, 0.085}, yaw, 0, 0)), mwldVec3{0.21, 0.25, 0.032}, yaw, -0.14, 0)
	// Crown top dome
	m.helmet.addOrientedBox(c.add(mwldRotateEuler(mwldVec3{0, 0.125, -0.01}, yaw, 0, 0)), mwldVec3{0.21, 0.038, 0.20}, yaw, 0.10, 0)
	// Left and right cheek/ear guards
	for _, side := range []float64{-1, 1} {
		m.helmet.addOrientedBox(
			c.add(mwldRotateEuler(mwldVec3{side * 0.105, -0.005, -0.01}, yaw, 0, 0)),
			mwldVec3{0.026, 0.23, 0.18},
			yaw, 0, side*0.08,
		)
	}
	// Chin bib
	m.helmet.addOrientedBox(c.add(mwldRotateEuler(mwldVec3{0, -0.115, 0.065}, yaw, 0, 0)), mwldVec3{0.18, 0.045, 0.065}, yaw, 0.35, 0)
	// Recessed auto-darkening tinted visor lens + bezel frame
	visorPos := c.add(mwldRotateEuler(mwldVec3{0, 0.028, 0.102}, yaw, 0, 0))
	m.steel.addOrientedBox(visorPos, mwldVec3{0.135, 0.082, 0.016}, yaw, -0.14, 0)
	m.visor.addOrientedBox(c.add(mwldRotateEuler(mwldVec3{0, 0.028, 0.109}, yaw, 0, 0)), mwldVec3{0.112, 0.060, 0.008}, yaw, -0.14, 0)
	// Internal rear ratchet headband
	bandCenter := c.add(mwldRotateEuler(mwldVec3{0, 0.02, -0.05}, yaw, 0, 0))
	m.rubber.addTorus(bandCenter, 0.085, 0.010, 14, 6, mwldVec3{0, 1, 0})
}

// mwldAddCoiledCable builds a hanging or resting multi-loop rubber cable coil.
func mwldAddCoiledCable(m *mwldMats, sub *mwldSubmesh, center mwldVec3, majorR, wireR float64, loops int, axis mwldVec3, phase float64) {
	d := axis.norm()
	for i := 0; i < loops; i++ {
		off := (float64(i) - 0.5*float64(loops-1)) * wireR * 2.15
		rJitter := majorR * (1.0 + 0.03*math.Sin(phase+float64(i)*1.7))
		sub.addTorus(center.add(d.scale(off)), rJitter, wireR, 20, 7, d)
	}
}

// mwldAddMIGTorch builds a gooseneck MIG welding gun with trigger handle and brass gas nozzle.
func mwldAddMIGTorch(m *mwldMats, pos mwldVec3, yaw float64) {
	// Ergonomic rubber grip handle
	p0 := pos
	p1 := pos.add(mwldRotateEuler(mwldVec3{0, 0.04, 0.16}, yaw, 0, 0))
	m.rubber.addCylinder(p0, p1, 0.022, 0.019, 10, true, true)
	// Curved swan-neck brass barrel
	pts := []mwldVec3{
		p1,
		p1.add(mwldRotateEuler(mwldVec3{0, 0.025, 0.065}, yaw, 0, 0)),
		p1.add(mwldRotateEuler(mwldVec3{0, 0.015, 0.125}, yaw, 0, 0)),
		p1.add(mwldRotateEuler(mwldVec3{0, -0.035, 0.165}, yaw, 0, 0)),
	}
	m.brass.addTube(pts, 0.0085, 8)
	// Brass gas shroud cup at tip
	tipStart := pts[len(pts)-1]
	tipEnd := tipStart.add(mwldRotateEuler(mwldVec3{0, -0.035, 0.028}, yaw, 0, 0))
	m.brass.addCylinder(tipStart, tipEnd, 0.012, 0.009, 10, true, true)
}

// mwldAddGroundClamp builds a heavy brass spring-loaded alligator ground clamp.
func mwldAddGroundClamp(m *mwldMats, pos mwldVec3, yaw float64) {
	m.brass.addOrientedBox(pos.add(mwldRotateEuler(mwldVec3{0, 0.014, 0}, yaw, 0, 0)), mwldVec3{0.026, 0.012, 0.11}, yaw, 0.14, 0)
	m.brass.addOrientedBox(pos.add(mwldRotateEuler(mwldVec3{0, -0.014, 0}, yaw, 0, 0)), mwldVec3{0.026, 0.012, 0.11}, yaw, -0.14, 0)
	m.steel.addCylinder(
		pos.add(mwldRotateEuler(mwldVec3{-0.018, 0, 0.01}, yaw, 0, 0)),
		pos.add(mwldRotateEuler(mwldVec3{0.018, 0, 0.01}, yaw, 0, 0)),
		0.011, 0.011, 8, true, true,
	)
}

// ---------------------------------------------------------------------------
// Preset 1: mig — Wheeled MIG/TIG Welding Cart with Argon Cylinder
// ---------------------------------------------------------------------------

func mwldBuildMIG(m *mwldMats, opts mwldOptions, rng *mwldRNG) {
	// Bottom steel chassis deck (y=0.11)
	m.steel.addBox(mwldVec3{0, 0.11, 0}, mwldVec3{0.50, 0.035, 0.92})
	// Middle storage shelf (y=0.40)
	m.steel.addBox(mwldVec3{0, 0.40, 0.15}, mwldVec3{0.46, 0.025, 0.56})
	// Upper sloped welder tray (y=0.66)
	m.steel.addOrientedBox(mwldVec3{0, 0.66, 0.18}, mwldVec3{0.46, 0.026, 0.54}, 0, -0.08, 0)

	// Vertical tubular cart frame uprights
	for _, sx := range []float64{-0.22, 0.22} {
		// Front upright
		m.steel.addCylinder(mwldVec3{sx, 0.11, 0.42}, mwldVec3{sx, 0.68, 0.42}, 0.014, 0.014, 8, true, true)
		// Mid upright (behind welder box, in front of gas cylinder)
		m.steel.addCylinder(mwldVec3{sx, 0.11, -0.10}, mwldVec3{sx, 0.88, -0.10}, 0.015, 0.015, 8, true, true)
		// Rear tank rail brace
		m.steel.addCylinder(mwldVec3{sx, 0.11, -0.42}, mwldVec3{sx, 0.72, -0.10}, 0.013, 0.013, 8, true, true)
		// Side push handle extension arching forward
		handlePts := []mwldVec3{
			{sx, 0.68, 0.42},
			{sx, 0.86, 0.50},
			{sx, 0.94, 0.58},
		}
		m.steel.addTube(handlePts, 0.013, 8)
	}
	// Crossbar push handle with rubber grip
	m.steel.addCylinder(mwldVec3{-0.22, 0.94, 0.58}, mwldVec3{0.22, 0.94, 0.58}, 0.013, 0.013, 10, true, true)
	m.rubber.addCylinder(mwldVec3{-0.16, 0.94, 0.58}, mwldVec3{0.16, 0.94, 0.58}, 0.018, 0.018, 10, true, true)

	// Rear large wheels + axle
	m.steel.addCylinder(mwldVec3{-0.31, 0.11, -0.34}, mwldVec3{0.31, 0.11, -0.34}, 0.012, 0.012, 10, true, true)
	mwldAddWheel(m, mwldVec3{-0.29, 0.11, -0.34}, 0.11, 0.044)
	mwldAddWheel(m, mwldVec3{0.29, 0.11, -0.34}, 0.11, 0.044)

	// Front swivel casters
	mwldAddCaster(m, mwldVec3{-0.19, 0.10, 0.36}, 0.048)
	mwldAddCaster(m, mwldVec3{0.19, 0.10, 0.36}, 0.048)

	// Painted MIG Inverter Welder Power Box on upper tray
	boxCenter := mwldVec3{0, 0.86, 0.18}
	m.body.addOrientedBox(boxCenter, mwldVec3{0.36, 0.38, 0.48}, 0, -0.08, 0)
	// Dark steel front control panel bezel
	m.steel.addOrientedBox(mwldVec3{0, 0.88, 0.425}, mwldVec3{0.31, 0.31, 0.025}, 0, -0.08, 0)
	// Digital amperage display window
	m.visor.addOrientedBox(mwldVec3{0, 0.98, 0.434}, mwldVec3{0.13, 0.055, 0.010}, 0, -0.08, 0)
	// Twin amperage & wire-feed rotary dials
	for _, dx := range []float64{-0.075, 0.075} {
		dialCenter := mwldVec3{dx, 0.87, 0.445}
		m.rubber.addCylinder(dialCenter, dialCenter.add(mwldVec3{0, 0.004, 0.028}), 0.028, 0.024, 12, true, true)
		m.brass.addCylinder(dialCenter.add(mwldVec3{0, 0.004, 0.028}), dialCenter.add(mwldVec3{0, 0.005, 0.034}), 0.010, 0.010, 10, false, true)
	}
	// Front Dinse brass cable connectors
	for _, dx := range []float64{-0.08, 0.0, 0.08} {
		cPos := mwldVec3{dx, 0.77, 0.435}
		m.brass.addCylinder(cPos, cPos.add(mwldVec3{0, 0, 0.026}), 0.015, 0.013, 10, true, true)
	}
	// Side cooling louvers
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 5; i++ {
			ly := 0.76 + float64(i)*0.048
			m.steel.addOrientedBox(mwldVec3{side * 0.182, ly, 0.18}, mwldVec3{0.012, 0.018, 0.30}, 0, -0.08, 0)
		}
	}

	// Rear pressurized green Argon shielding-gas cylinder
	tankBase := mwldVec3{0, 0.128, -0.28}
	mwldAddGasCylinder(m, m.tankA, tankBase, 0.115, 1.02, 0.12)
	// Retention steel cradle & safety chain loops around cylinder
	for _, cy := range []float64{0.48, 0.78} {
		m.steel.addTorus(mwldVec3{0, cy, -0.28}, 0.126, 0.010, 18, 6, mwldVec3{0, 1, 0})
	}
	// Shielding gas hose from regulator to rear of inverter
	gasHose := []mwldVec3{
		{0, 1.24, -0.21},
		{0.08, 1.15, -0.14},
		{0.06, 0.96, -0.08},
		{0, 0.86, -0.05},
	}
	m.rubber.addTube(gasHose, 0.009, 7)

	// Side cable hooks + coiled MIG torch & ground clamp
	if opts.Cables {
		phase := rng.rangeF(0, 2*math.Pi)
		// Right side MIG gun cable coil
		m.steel.addCylinder(mwldVec3{0.22, 0.72, 0.16}, mwldVec3{0.31, 0.72, 0.16}, 0.009, 0.009, 8, true, true)
		mwldAddCoiledCable(m, m.rubber, mwldVec3{0.29, 0.56, 0.16}, 0.16, 0.011, 4, mwldVec3{1, 0, 0}, phase)
		mwldAddMIGTorch(m, mwldVec3{0.27, 0.69, 0.04}, 0.15)
		// Left side ground lead coil + brass alligator clamp
		m.steel.addCylinder(mwldVec3{-0.22, 0.72, 0.16}, mwldVec3{-0.31, 0.72, 0.16}, 0.009, 0.009, 8, true, true)
		mwldAddCoiledCable(m, m.rubber, mwldVec3{-0.29, 0.57, 0.16}, 0.14, 0.010, 3, mwldVec3{1, 0, 0}, phase+1.3)
		mwldAddGroundClamp(m, mwldVec3{-0.28, 0.42, 0.24}, -0.4)
	}

	// Welding helmet resting atop the MIG inverter box
	if opts.Helmet {
		hYaw := rng.rangeF(-0.35, 0.35)
		mwldAddHelmet(m, mwldVec3{0, 1.055, 0.16}, hYaw)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: oxy — Dual-Cylinder Oxy-Acetylene Hand Truck Trolley
// ---------------------------------------------------------------------------

func mwldBuildOxy(m *mwldMats, opts mwldOptions, rng *mwldRNG) {
	// Heavy beveled steel toe baseplate at y=0.015
	m.steel.addBox(mwldVec3{0, 0.02, 0.04}, mwldVec3{0.68, 0.03, 0.36})
	// Side containment lips on baseplate
	m.steel.addBox(mwldVec3{-0.33, 0.055, 0.04}, mwldVec3{0.02, 0.06, 0.36})
	m.steel.addBox(mwldVec3{0.33, 0.055, 0.04}, mwldVec3{0.02, 0.06, 0.36})

	// Twin vertical tubular steel hand-truck frame posts with curved push handles
	for _, sx := range []float64{-0.28, 0.28} {
		framePts := []mwldVec3{
			{sx, 0.03, -0.12},
			{sx, 0.96, -0.14},
			{sx, 1.12, -0.22},
			{sx, 1.14, -0.34},
		}
		m.body.addTube(framePts, 0.018, 10)
		// Rubber handle grips
		m.rubber.addCylinder(mwldVec3{sx, 1.14, -0.24}, mwldVec3{sx, 1.14, -0.36}, 0.023, 0.023, 10, true, true)
	}
	// Crossbars & tank cradle retaining brackets
	for _, cy := range []float64{0.38, 0.72, 0.96} {
		m.body.addCylinder(mwldVec3{-0.28, cy, -0.13}, mwldVec3{0.28, cy, -0.13}, 0.014, 0.014, 8, true, true)
	}
	// Safety retention chain wrapping around both tanks at mid-height
	chainPts := []mwldVec3{
		{-0.28, 0.62, -0.13},
		{-0.30, 0.62, 0.14},
		{0.0, 0.62, 0.21},
		{0.30, 0.62, 0.14},
		{0.28, 0.62, -0.13},
	}
	m.steel.addTube(chainPts, 0.009, 6)

	// Large rear rubber wheels on steel axle
	m.steel.addCylinder(mwldVec3{-0.41, 0.14, -0.19}, mwldVec3{0.41, 0.14, -0.19}, 0.014, 0.014, 10, true, true)
	mwldAddWheel(m, mwldVec3{-0.38, 0.14, -0.19}, 0.14, 0.052)
	mwldAddWheel(m, mwldVec3{0.38, 0.14, -0.19}, 0.14, 0.052)

	// Tall green Oxygen tank (left) and shorter wider maroon Acetylene tank (right)
	mwldAddGasCylinder(m, m.tankA, mwldVec3{-0.155, 0.035, 0.04}, 0.115, 1.18, 0.22)
	mwldAddGasCylinder(m, m.tankB, mwldVec3{0.155, 0.035, 0.04}, 0.135, 0.88, -0.22)

	// Side steel torch tray & brass oxy-acetylene cutting torch
	m.steel.addBox(mwldVec3{0.0, 0.72, -0.22}, mwldVec3{0.36, 0.08, 0.14})
	torchBase := mwldVec3{0.08, 0.78, -0.22}
	torchTip := mwldVec3{-0.14, 0.92, -0.22}
	m.brass.addCylinder(torchBase, torchTip, 0.014, 0.010, 10, true, true)
	// Angled cutting head nozzle
	m.brass.addCylinder(torchTip, torchTip.add(mwldVec3{-0.03, -0.055, 0.02}), 0.009, 0.007, 8, true, true)
	// Twin oxygen/acetylene mixing valve knobs
	m.tankA.addSphere(torchBase.add(mwldVec3{0.02, 0.015, 0.025}), 0.016, 6, 8)
	m.tankB.addSphere(torchBase.add(mwldVec3{0.02, -0.015, -0.025}), 0.016, 6, 8)

	// Twin coiled hoses (green oxygen hose + maroon acetylene hose)
	if opts.Cables {
		phase := rng.rangeF(0, 2*math.Pi)
		m.steel.addCylinder(mwldVec3{-0.28, 0.84, -0.14}, mwldVec3{-0.39, 0.84, -0.14}, 0.010, 0.010, 8, true, true)
		mwldAddCoiledCable(m, m.tankA, mwldVec3{-0.35, 0.67, -0.14}, 0.16, 0.0095, 3, mwldVec3{1, 0, 0}, phase)
		mwldAddCoiledCable(m, m.tankB, mwldVec3{-0.39, 0.67, -0.14}, 0.16, 0.0095, 3, mwldVec3{1, 0, 0}, phase+0.8)
	}

	// Welding hood hanging on the right handle / side
	if opts.Helmet {
		hYaw := rng.rangeF(-0.3, 0.3)
		mwldAddHelmet(m, mwldVec3{0.0, 0.76, -0.22}, math.Pi+hYaw)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: robot — 6-Axis Articulated Factory Robotic Welding Arm
// ---------------------------------------------------------------------------

func mwldBuildRobot(m *mwldMats, opts mwldOptions, rng *mwldRNG) {
	waistYaw := rng.rangeF(-0.22, 0.22)

	// Bolted heavy steel floor pedestal baseplate (y=0)
	m.steel.addCylinder(mwldVec3{0, 0, 0}, mwldVec3{0, 0.045, 0}, 0.42, 0.40, 8, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		bx, bz := 0.34*math.Cos(ang), 0.34*math.Sin(ang)
		m.brass.addCylinder(mwldVec3{bx, 0.045, bz}, mwldVec3{bx, 0.068, bz}, 0.016, 0.016, 6, true, true)
	}
	// Pedestal column
	m.steel.addCylinder(mwldVec3{0, 0.045, 0}, mwldVec3{0, 0.36, 0}, 0.28, 0.25, 16, true, true)

	// Helper to rotate robot upper assembly by waistYaw
	rot := func(v mwldVec3) mwldVec3 { return mwldRotateEuler(v, waistYaw, 0, 0) }

	// Axis 1: Rotating turret waist
	m.body.addCylinder(mwldVec3{0, 0.36, 0}, mwldVec3{0, 0.56, 0}, 0.24, 0.22, 16, true, true)
	// Shoulder turret fork & servo motor cylinder
	shPos := rot(mwldVec3{0, 0.66, 0.06})
	m.body.addOrientedBox(rot(mwldVec3{0, 0.62, 0.02}), mwldVec3{0.34, 0.22, 0.28}, waistYaw, 0, 0)
	m.steel.addCylinder(
		shPos.add(rot(mwldVec3{-0.24, 0, 0})),
		shPos.add(rot(mwldVec3{0.24, 0, 0})),
		0.11, 0.11, 14, true, true,
	)

	// Axis 2: Lower arm boom angling upward and slightly back
	elbowPos := rot(mwldVec3{0, 1.32, -0.14})
	m.body.addCylinder(shPos, elbowPos, 0.095, 0.082, 14, true, true)
	// Twin side structural stiffener ribs
	for _, sx := range []float64{-0.085, 0.085} {
		m.steel.addCylinder(shPos.add(rot(mwldVec3{sx, 0, 0})), elbowPos.add(rot(mwldVec3{sx * 0.85, 0, 0})), 0.022, 0.020, 8, true, true)
	}

	// Axis 3: Elbow housing & servo drive
	m.body.addSphere(elbowPos, 0.125, 8, 14)
	m.steel.addCylinder(
		elbowPos.add(rot(mwldVec3{-0.18, 0, 0})),
		elbowPos.add(rot(mwldVec3{0.18, 0, 0})),
		0.085, 0.085, 14, true, true,
	)
	// Rear counterweight / wire-feeder pack on elbow
	m.steel.addOrientedBox(elbowPos.add(rot(mwldVec3{0, 0.04, -0.22})), mwldVec3{0.22, 0.18, 0.24}, waistYaw, 0, 0)
	m.tankA.addCylinder(
		elbowPos.add(rot(mwldVec3{-0.12, 0.04, -0.26})),
		elbowPos.add(rot(mwldVec3{0.12, 0.04, -0.26})),
		0.085, 0.085, 14, true, true,
	)

	// Axis 4: Forearm boom extending forward & slightly downward
	wristPos := rot(mwldVec3{0, 1.18, 0.62})
	m.body.addCylinder(elbowPos, wristPos, 0.082, 0.058, 14, true, true)

	// Axis 5 & 6: Articulated wrist & industrial robotic MIG welding torch
	m.steel.addSphere(wristPos, 0.068, 8, 12)
	flangePos := wristPos.add(rot(mwldVec3{0, -0.09, 0.11}))
	m.steel.addCylinder(wristPos, flangePos, 0.046, 0.036, 12, true, true)
	// Torch mount bracket + gooseneck copper/brass welding head
	torchNeck := flangePos.add(rot(mwldVec3{0, -0.14, 0.08}))
	torchTip := torchNeck.add(rot(mwldVec3{0, -0.11, 0.04}))
	m.brass.addCylinder(flangePos, torchNeck, 0.022, 0.016, 10, true, true)
	m.brass.addCylinder(torchNeck, torchTip, 0.016, 0.008, 10, true, true)
	// Laser seam-tracking sensor box on wrist
	m.visor.addOrientedBox(flangePos.add(rot(mwldVec3{0, 0.04, 0.02})), mwldVec3{0.055, 0.035, 0.06}, waistYaw, 0.4, 0)

	// Corrugated robotic dress-pack cable conduit
	if opts.Cables {
		conduitPts := []mwldVec3{
			rot(mwldVec3{0.20, 0.12, -0.16}),
			rot(mwldVec3{0.24, 0.56, -0.12}),
			rot(mwldVec3{0.20, 1.02, -0.18}),
			rot(mwldVec3{0.14, 1.44, -0.06}),
			rot(mwldVec3{0.09, 1.36, 0.30}),
			rot(mwldVec3{0.05, 1.24, 0.58}),
		}
		m.rubber.addTube(conduitPts, 0.028, 10)
	}

	// Optional operator welding helmet resting beside the floor pedestal
	if opts.Helmet {
		mwldAddHelmet(m, mwldVec3{-0.52, 0.0, 0.24}, 0.5+waistYaw)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: spot — Industrial Pedestal Resistance Spot-Welding Machine
// ---------------------------------------------------------------------------

func mwldBuildSpot(m *mwldMats, opts mwldOptions, rng *mwldRNG) {
	// Heavy cast-steel floor baseplate (y=0)
	m.steel.addBox(mwldVec3{0, 0.03, 0.02}, mwldVec3{0.56, 0.06, 0.78})
	// Main transformer cabinet column
	m.body.addBox(mwldVec3{0, 0.68, -0.06}, mwldVec3{0.44, 1.24, 0.58})
	// Side cooling louver grilles
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 6; i++ {
			m.steel.addBox(mwldVec3{side * 0.224, 0.42 + float64(i)*0.075, -0.06}, mwldVec3{0.012, 0.026, 0.36})
		}
	}
	// Front control panel with weld-current dial & pressure gauge
	m.steel.addBox(mwldVec3{0, 1.08, 0.235}, mwldVec3{0.34, 0.22, 0.022})
	m.visor.addBox(mwldVec3{-0.07, 1.11, 0.248}, mwldVec3{0.11, 0.06, 0.010})
	m.brass.addCylinder(mwldVec3{0.08, 1.11, 0.245}, mwldVec3{0.08, 1.11, 0.272}, 0.032, 0.032, 12, true, true)
	m.visor.addCylinder(mwldVec3{0.08, 1.11, 0.272}, mwldVec3{0.08, 1.11, 0.276}, 0.026, 0.026, 12, false, true)
	m.rubber.addCylinder(mwldVec3{-0.07, 1.02, 0.245}, mwldVec3{-0.07, 1.02, 0.275}, 0.024, 0.020, 10, true, true)

	// Top pneumatic actuation cylinder + brass air fittings
	m.steel.addCylinder(mwldVec3{0, 1.30, 0.14}, mwldVec3{0, 1.56, 0.14}, 0.078, 0.078, 14, true, true)
	m.brass.addCylinder(mwldVec3{0.078, 1.48, 0.14}, mwldVec3{0.125, 1.48, 0.14}, 0.012, 0.012, 8, true, true)

	// Heavy insulated front horn blocks
	m.steel.addBox(mwldVec3{0, 0.90, 0.27}, mwldVec3{0.18, 0.14, 0.10})
	m.steel.addBox(mwldVec3{0, 0.62, 0.27}, mwldVec3{0.18, 0.14, 0.10})

	// Upper and lower thick copper electrode arms + tapered meeting tips
	m.brass.addCylinder(mwldVec3{0, 0.90, 0.28}, mwldVec3{0, 0.90, 0.72}, 0.032, 0.028, 14, true, true)
	m.brass.addCylinder(mwldVec3{0, 0.62, 0.28}, mwldVec3{0, 0.62, 0.72}, 0.032, 0.028, 14, true, true)
	// Vertical electrode holders + opposing tapered copper weld tips (small weld gap at y=0.76)
	m.brass.addCylinder(mwldVec3{0, 0.90, 0.69}, mwldVec3{0, 0.775, 0.69}, 0.020, 0.008, 12, true, true)
	m.brass.addCylinder(mwldVec3{0, 0.62, 0.69}, mwldVec3{0, 0.745, 0.69}, 0.020, 0.008, 12, true, true)

	// Mechanical foot pedal projecting forward near the floor
	m.steel.addOrientedBox(mwldVec3{0, 0.11, 0.36}, mwldVec3{0.06, 0.028, 0.38}, 0, -0.16, 0)
	m.rubber.addOrientedBox(mwldVec3{0, 0.155, 0.54}, mwldVec3{0.12, 0.026, 0.16}, 0, -0.18, 0)
	// Pedal vertical linkage rod
	m.steel.addCylinder(mwldVec3{0, 0.10, 0.22}, mwldVec3{0, 0.60, 0.22}, 0.011, 0.011, 8, true, true)

	// Side water-cooling & heavy power cables
	if opts.Cables {
		phase := rng.rangeF(0, 2*math.Pi)
		m.steel.addCylinder(mwldVec3{0.22, 0.94, -0.06}, mwldVec3{0.31, 0.94, -0.06}, 0.010, 0.010, 8, true, true)
		mwldAddCoiledCable(m, m.rubber, mwldVec3{0.28, 0.78, -0.06}, 0.15, 0.013, 3, mwldVec3{1, 0, 0}, phase)
	}

	// Welding helmet resting on the rear top deck
	if opts.Helmet {
		hYaw := rng.rangeF(-0.3, 0.3)
		mwldAddHelmet(m, mwldVec3{0, 1.30, -0.14}, hYaw)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: portable — Compact Suitcase Stick/TIG Inverter Welder
// ---------------------------------------------------------------------------

func mwldBuildPortable(m *mwldMats, opts mwldOptions, rng *mwldRNG) {
	// 4 rubber feet pads grounded at y=0
	for _, sx := range []float64{-0.075, 0.075} {
		for _, sz := range []float64{-0.15, 0.15} {
			m.rubber.addCylinder(mwldVec3{sx, 0, sz}, mwldVec3{sx, 0.022, sz}, 0.018, 0.020, 10, true, true)
		}
	}

	// Compact inverter body case
	m.body.addBox(mwldVec3{0, 0.152, 0}, mwldVec3{0.18, 0.26, 0.38})
	// Protective steel front and rear corner bumpers
	m.steel.addBox(mwldVec3{0, 0.152, 0.19}, mwldVec3{0.194, 0.274, 0.032})
	m.steel.addBox(mwldVec3{0, 0.152, -0.19}, mwldVec3{0.194, 0.274, 0.032})

	// Recessed front control panel: LED readout, amperage dial, brass Dinse sockets
	m.visor.addBox(mwldVec3{0, 0.225, 0.208}, mwldVec3{0.075, 0.034, 0.006})
	m.rubber.addCylinder(mwldVec3{0, 0.155, 0.206}, mwldVec3{0, 0.155, 0.232}, 0.024, 0.020, 12, true, true)
	for _, sx := range []float64{-0.045, 0.045} {
		m.brass.addCylinder(mwldVec3{sx, 0.075, 0.204}, mwldVec3{sx, 0.075, 0.228}, 0.015, 0.013, 10, true, true)
	}

	// Side cooling louver slots
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			m.steel.addBox(mwldVec3{side * 0.092, 0.09 + float64(i)*0.042, 0}, mwldVec3{0.008, 0.014, 0.22})
		}
	}

	// Top carry handle with rubber grip
	m.steel.addCylinder(mwldVec3{0, 0.282, -0.11}, mwldVec3{0, 0.335, -0.11}, 0.010, 0.010, 8, true, true)
	m.steel.addCylinder(mwldVec3{0, 0.282, 0.11}, mwldVec3{0, 0.335, 0.11}, 0.010, 0.010, 8, true, true)
	m.rubber.addCylinder(mwldVec3{0, 0.335, -0.12}, mwldVec3{0, 0.335, 0.12}, 0.015, 0.015, 10, true, true)

	// Arched shoulder carrying strap with brass D-ring buckles
	m.brass.addTorus(mwldVec3{0, 0.285, -0.17}, 0.018, 0.004, 10, 5, mwldVec3{1, 0, 0})
	m.brass.addTorus(mwldVec3{0, 0.285, 0.17}, 0.018, 0.004, 10, 5, mwldVec3{1, 0, 0})
	strapPts := []mwldVec3{
		{0.02, 0.285, -0.17},
		{0.14, 0.36, -0.10},
		{0.19, 0.38, 0.0},
		{0.14, 0.36, 0.10},
		{0.02, 0.285, 0.17},
	}
	m.tankB.addTube(strapPts, 0.011, 6)

	// Coiled stick stinger cable + electrode holder & ground clamp beside the suitcase
	if opts.Cables {
		phase := rng.rangeF(0, 2*math.Pi)
		mwldAddCoiledCable(m, m.rubber, mwldVec3{-0.26, 0.032, 0.02}, 0.13, 0.0095, 3, mwldVec3{0, 1, 0}, phase)
		// Electrode stinger grip + brass jaws
		m.rubber.addCylinder(mwldVec3{-0.22, 0.022, 0.16}, mwldVec3{-0.12, 0.024, 0.22}, 0.015, 0.014, 8, true, true)
		m.brass.addOrientedBox(mwldVec3{-0.08, 0.026, 0.245}, mwldVec3{0.024, 0.018, 0.065}, 0.55, 0, 0)
		mwldAddGroundClamp(m, mwldVec3{-0.36, 0.026, -0.06}, 0.8)
	}

	// Welding helmet resting beside the portable inverter
	if opts.Helmet {
		hYaw := rng.rangeF(-0.4, 0.4)
		mwldAddHelmet(m, mwldVec3{0.28, 0.0, 0.02}, -0.35+hYaw)
	}
}

// ---------------------------------------------------------------------------
// Preset 6: plasma — Sci-Fi Industrial Plasma-Arc Repair Rig
// ---------------------------------------------------------------------------

func mwldBuildPlasma(m *mwldMats, opts mwldOptions, rng *mwldRNG) {
	// Ruggedized armored hover/wheeled chassis base
	m.steel.addBox(mwldVec3{0, 0.13, 0}, mwldVec3{0.64, 0.08, 0.96})
	// Four heavy ruggedized armored corner wheel pods
	for _, sx := range []float64{-0.33, 0.33} {
		for _, sz := range []float64{-0.34, 0.34} {
			mwldAddWheel(m, mwldVec3{sx, 0.10, sz}, 0.10, 0.068)
			m.steel.addBox(mwldVec3{sx * 0.92, 0.18, sz}, mwldVec3{0.10, 0.04, 0.20})
		}
	}

	// Main armored plasma generator core housing (chamfered tiered silhouette)
	m.body.addBox(mwldVec3{0, 0.44, 0.08}, mwldVec3{0.52, 0.54, 0.62})
	m.body.addOrientedBox(mwldVec3{0, 0.76, 0.10}, mwldVec3{0.42, 0.14, 0.50}, 0, -0.06, 0)
	// Angled side armor plates + cooling fins
	for _, side := range []float64{-1, 1} {
		m.steel.addOrientedBox(mwldVec3{side * 0.28, 0.44, 0.08}, mwldVec3{0.04, 0.42, 0.52}, 0, 0, side*0.10)
		for i := 0; i < 4; i++ {
			m.brass.addBox(mwldVec3{side * 0.305, 0.32 + float64(i)*0.075, 0.08}, mwldVec3{0.015, 0.022, 0.36})
		}
	}

	// Central vertical glowing plasma containment column on top front deck
	colBase := mwldVec3{0, 0.80, 0.20}
	colTop := mwldVec3{0, 1.24, 0.20}
	m.steel.addCylinder(colBase, colBase.add(mwldVec3{0, 0.05, 0}), 0.14, 0.12, 14, true, true)
	m.visor.addCylinder(colBase.add(mwldVec3{0, 0.05, 0}), colTop.add(mwldVec3{0, -0.05, 0}), 0.078, 0.078, 16, false, false)
	m.steel.addCylinder(colTop.add(mwldVec3{0, -0.05, 0}), colTop, 0.12, 0.14, 14, true, true)
	// 3 glowing magnetic containment coil rings around the plasma core
	for i := 0; i < 3; i++ {
		ry := 0.92 + float64(i)*0.11
		m.brass.addTorus(mwldVec3{0, ry, 0.20}, 0.112, 0.016, 18, 8, mwldVec3{0, 1, 0})
		m.visor.addTorus(mwldVec3{0, ry, 0.20}, 0.095, 0.009, 18, 6, mwldVec3{0, 1, 0})
	}
	// Front plasma-arc emitter barrel
	m.brass.addCylinder(mwldVec3{0, 0.52, 0.39}, mwldVec3{0, 0.52, 0.58}, 0.048, 0.032, 12, true, true)
	m.visor.addTorus(mwldVec3{0, 0.52, 0.56}, 0.036, 0.008, 14, 6, mwldVec3{0, 0, 1})

	// Twin rear armored containment tanks (cryo-coolant + plasma fuel)
	mwldAddGasCylinder(m, m.tankA, mwldVec3{-0.15, 0.17, -0.34}, 0.105, 0.82, 0.15)
	mwldAddGasCylinder(m, m.tankB, mwldVec3{0.15, 0.17, -0.34}, 0.105, 0.82, -0.15)
	// Armored roll-cage guard over rear tanks
	for _, sx := range []float64{-0.28, 0.28} {
		cagePts := []mwldVec3{
			{sx, 0.17, -0.45},
			{sx, 1.18, -0.45},
			{sx, 1.24, -0.20},
			{sx, 0.82, -0.10},
		}
		m.steel.addTube(cagePts, 0.016, 8)
	}
	m.steel.addCylinder(mwldVec3{-0.28, 1.20, -0.40}, mwldVec3{0.28, 1.20, -0.40}, 0.016, 0.016, 10, true, true)

	// Heavy armored umbilical plasma conduits
	if opts.Cables {
		phase := rng.rangeF(0, 2*math.Pi)
		for _, side := range []float64{-1, 1} {
			umb := []mwldVec3{
				{side * 0.15, 1.04, -0.28},
				{side * 0.34, 0.96, -0.14},
				{side * 0.36, 0.78, 0.08},
				{side * 0.16, 0.94, 0.20},
			}
			m.rubber.addTube(umb, 0.018, 8)
		}
		mwldAddCoiledCable(m, m.rubber, mwldVec3{0.34, 0.44, 0.18}, 0.15, 0.013, 3, mwldVec3{1, 0, 0}, phase)
	}

	// Futuristic welding visor helmet resting on rear top deck
	if opts.Helmet {
		hYaw := rng.rangeF(-0.3, 0.3)
		mwldAddHelmet(m, mwldVec3{0, 0.82, -0.05}, hYaw)
	}
}

// ---------------------------------------------------------------------------
// Scene Assembly & Atomic GLB Export
// ---------------------------------------------------------------------------

func mwldBuildScene(opts mwldOptions) (*scenemodel.Built, mwldReport, error) {
	rng := mwldNewRNG(opts.Seed)
	mats := mwldNewMats()

	switch opts.Preset {
	case "mig":
		mwldBuildMIG(mats, opts, rng)
	case "oxy":
		mwldBuildOxy(mats, opts, rng)
	case "robot":
		mwldBuildRobot(mats, opts, rng)
	case "spot":
		mwldBuildSpot(mats, opts, rng)
	case "portable":
		mwldBuildPortable(mats, opts, rng)
	case "plasma":
		mwldBuildPlasma(mats, opts, rng)
	default:
		return nil, mwldReport{}, fmt.Errorf("gen mesh welder: unsupported style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto Y = 0.
	s32 := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range mats.allList {
		for i := range sub.positions {
			sub.positions[i].X *= s32
			sub.positions[i].Y *= s32
			sub.positions[i].Z *= s32
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range mats.allList {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	pal := mwldPaletteFor(opts.Color, opts.Preset)
	type matDef struct {
		sub *mwldSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "welder_body",
				BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1.0},
				Metallic:  pal.bodyMetal,
				Roughness: pal.bodyRough,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "welder_steel",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Metallic:  0.72,
				Roughness: 0.44,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "welder_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.86,
			},
		},
		{
			sub: mats.tankA,
			mat: scenemodel.Material{
				Name:      "welder_tank_primary",
				BaseColor: math3d.Vec4{X: pal.tankAColor[0], Y: pal.tankAColor[1], Z: pal.tankAColor[2], W: 1.0},
				Metallic:  0.38,
				Roughness: 0.34,
			},
		},
		{
			sub: mats.tankB,
			mat: scenemodel.Material{
				Name:      "welder_tank_secondary",
				BaseColor: math3d.Vec4{X: pal.tankBColor[0], Y: pal.tankBColor[1], Z: pal.tankBColor[2], W: 1.0},
				Metallic:  0.32,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "welder_brass",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.62, Z: 0.24, W: 1.0},
				Metallic:  0.88,
				Roughness: 0.28,
			},
		},
		{
			sub: mats.helmet,
			mat: scenemodel.Material{
				Name:      "welder_helmet",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Metallic:  0.12,
				Roughness: 0.42,
			},
		},
		{
			sub: mats.visor,
			mat: scenemodel.Material{
				Name:      "welder_visor",
				BaseColor: math3d.Vec4{X: pal.visorColor[0], Y: pal.visorColor[1], Z: pal.visorColor[2], W: 1.0},
				Metallic:  0.20,
				Roughness: 0.14,
				Emissive:  math3d.Vec3{X: pal.visorEmis[0], Y: pal.visorEmis[1], Z: pal.visorEmis[2]},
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
	node := scene3d.NewNode("welder_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mwldReport{}, fmt.Errorf("gen mesh welder: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"welder_" + opts.Preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "welder_" + opts.Preset,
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

	rep := mwldReport{
		Preset:    opts.Preset,
		Color:     opts.Color,
		Scale:     opts.Scale,
		Helmet:    opts.Helmet,
		Cables:    opts.Cables,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mwldCleanVec3(bMin),
		BoundsMax: mwldCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwldWriteGLB(outPath string, opts mwldOptions) (mwldReport, error) {
	built, rep, err := mwldBuildScene(opts)
	if err != nil {
		return mwldReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwldReport{}, fmt.Errorf("gen mesh welder: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwldReport{}, fmt.Errorf("gen mesh welder: mkdir: %w", err)
	}
	if err := mwldWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwldReport{}, fmt.Errorf("gen mesh welder: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwldWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwelder-*.tmp")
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
