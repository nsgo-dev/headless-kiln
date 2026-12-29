package meshbu

import (
	"errors"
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
	mbuyDefaultPreset = "channel"
	mbuyDefaultScale  = 1.0
	mbuyDefaultSeed   = int64(1)
	mbuyDefaultLit    = true
	mbuyDefaultBell   = true
)

var MeshbuoyCommand = &clikit.Command{
	Name:    "meshbuoy",
	Summary: "Generate procedural maritime navigation sea buoy GLBs (channel, weather, mooring, spar, racing, scifi, channel-lantern, weather-sensor, naval-mooring, bell, gong, discus-weather)",
	Define:  mbuyDefine,
}

type mbuyResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Bell      bool       `json:"bell"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbuyOptions struct {
	Preset string
	Scale  float64
	Lit    bool
	Bell   bool
	Color  string
	Seed   int64
}

func mbuyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		bell    bool
		color   string
		seed    int64
		asJSON  bool
		own     mbuyVariantFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbuyDefaultPreset, "buoy `style`: channel, weather, mooring, spar, racing, scifi, one of "+strings.Join(mbuymPresetNames, ", ")+" (red/green channel bell and lantern buoy, yellow oceanographic sensor buoy and naval mine-warning float), or one of "+strings.Join(mbblPresetNames, ", ")+" (coast-guard channel bell buoy, harbor fog-gong buoy and yellow discus weather buoy)")
	fs.Float64Var(&scale, "scale", mbuyDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&lit, "lit", mbuyDefaultLit, "include emissive flashing navigation lantern")
	fs.BoolVar(&bell, "bell", mbuyDefaultBell, "include suspended bronze fog bell")
	fs.StringVar(&color, "color", "", "primary hull `color`: red, green, yellow, orange, or rusted; with "+strings.Join(mbuymPresetNames, ", ")+", port-red, starboard-green, hazard-yellow, naval-grey, or weathered-steel; with "+strings.Join(mbblPresetNames, ", ")+", red, green, or yellow (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbuyDefaultSeed, "deterministic PRNG `seed` for weathering and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh buoy takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh buoy needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		variant := mbuyVariantArgs{preset: preset, color: color, lit: lit, seed: seed, out: outPath, asJSON: asJSON, own: own}
		if _, ok := mbuymPresets[preset]; ok {
			return mbuymRun(a, set, variant)
		}
		if _, ok := mbblPresets[preset]; ok {
			return mbblRun(a, set, variant)
		}
		for _, name := range mbuyVariantOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(append(append([]string{}, mbuymPresetNames...), mbblPresetNames...), ", "))
			}
		}
		switch preset {
		case "channel", "weather", "mooring", "spar", "racing", "scifi":
		default:
			return clikit.Usagef("-style must be channel, weather, mooring, spar, racing, scifi, %s, or %s, got %q", strings.Join(mbuymPresetNames, ", "), strings.Join(mbblPresetNames, ", "), preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "red", "green", "yellow", "orange", "rusted":
		default:
			return clikit.Usagef("-color must be red, green, yellow, orange, or rusted, got %q", color)
		}

		opts := mbuyOptions{
			Preset: preset,
			Scale:  scale,
			Lit:    lit,
			Bell:   bell,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mbuyWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbuyResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshbuoy"},
			Output:    rep.Output,
			Preset:    rep.Preset,
			Color:     rep.Color,
			Scale:     rep.Scale,
			Lit:       rep.Lit,
			Bell:      rep.Bell,
			Seed:      rep.Seed,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			Submeshes: rep.Submeshes,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, lit=%t, bell=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Color, doc.Scale, doc.Lit, doc.Bell, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mbuyReport struct {
	Output    string
	Preset    string
	Color     string
	Scale     float64
	Lit       bool
	Bell      bool
	Seed      int64
	Vertices  int
	Triangles int
	Submeshes int
	BoundsMin [3]float64
	BoundsMax [3]float64
}

type mbuyVec3 struct {
	x, y, z float64
}

func mbuyAdd(a, b mbuyVec3) mbuyVec3           { return mbuyVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbuySub(a, b mbuyVec3) mbuyVec3           { return mbuyVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbuyScale(a mbuyVec3, s float64) mbuyVec3 { return mbuyVec3{a.x * s, a.y * s, a.z * s} }

func mbuyCross(a, b mbuyVec3) mbuyVec3 {
	return mbuyVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbuyNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbuyUnit(a mbuyVec3) mbuyVec3 {
	nx, ny, nz := mbuyNormalize3(a.x, a.y, a.z)
	return mbuyVec3{nx, ny, nz}
}

type mbuyRNG struct {
	state uint64
}

func mbuyNewRNG(seed int64) *mbuyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbuyRNG{state: s}
}

func (r *mbuyRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbuyRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbuyRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

type mbuySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbuySubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbuyNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbuySubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbuySubmesh) addQuad(a, b, c, d, n mbuyVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// mbuyAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mbuySubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	m.addQuad(mbuyVec3{x1, y0, z1}, mbuyVec3{x1, y0, z0}, mbuyVec3{x1, y1, z0}, mbuyVec3{x1, y1, z1}, mbuyVec3{1, 0, 0}, 0, 0, 1, 1)
	// -X
	m.addQuad(mbuyVec3{x0, y0, z0}, mbuyVec3{x0, y0, z1}, mbuyVec3{x0, y1, z1}, mbuyVec3{x0, y1, z0}, mbuyVec3{-1, 0, 0}, 0, 0, 1, 1)
	// +Y
	m.addQuad(mbuyVec3{x0, y1, z1}, mbuyVec3{x1, y1, z1}, mbuyVec3{x1, y1, z0}, mbuyVec3{x0, y1, z0}, mbuyVec3{0, 1, 0}, 0, 0, 1, 1)
	// -Y
	m.addQuad(mbuyVec3{x0, y0, z0}, mbuyVec3{x1, y0, z0}, mbuyVec3{x1, y0, z1}, mbuyVec3{x0, y0, z1}, mbuyVec3{0, -1, 0}, 0, 0, 1, 1)
	// +Z
	m.addQuad(mbuyVec3{x0, y0, z1}, mbuyVec3{x1, y0, z1}, mbuyVec3{x1, y1, z1}, mbuyVec3{x0, y1, z1}, mbuyVec3{0, 0, 1}, 0, 0, 1, 1)
	// -Z
	m.addQuad(mbuyVec3{x1, y0, z0}, mbuyVec3{x0, y0, z0}, mbuyVec3{x0, y1, z0}, mbuyVec3{x1, y1, z0}, mbuyVec3{0, 0, -1}, 0, 0, 1, 1)
}

// addOrientedBox adds a box defined by center, three orthonormal basis axes (u, v, w), and full extents (su, sv, sw).
func (m *mbuySubmesh) addOrientedBox(center, u, v, w mbuyVec3, su, sv, sw float64) {
	hu := mbuyScale(u, su*0.5)
	hv := mbuyScale(v, sv*0.5)
	hw := mbuyScale(w, sw*0.5)

	pt := func(du, dv, dw float64) mbuyVec3 {
		return mbuyAdd(center, mbuyAdd(mbuyScale(hu, du), mbuyAdd(mbuyScale(hv, dv), mbuyScale(hw, dw))))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.addQuad(p101, p100, p110, p111, u, 0, 0, 1, 1)
	m.addQuad(p000, p001, p011, p010, mbuyScale(u, -1), 0, 0, 1, 1)
	m.addQuad(p011, p111, p110, p010, v, 0, 0, 1, 1)
	m.addQuad(p000, p100, p101, p001, mbuyScale(v, -1), 0, 0, 1, 1)
	m.addQuad(p001, p101, p111, p011, w, 0, 0, 1, 1)
	m.addQuad(p100, p000, p010, p110, mbuyScale(w, -1), 0, 0, 1, 1)
}

// addCylinder adds a vertical frustum/cylinder along Y from y0 to y1 with radii r0 and r1.
func (m *mbuySubmesh) addCylinder(cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	nLen := math.Sqrt(dy*dy + dr*dr)
	ny := 0.0
	nr := 1.0
	if nLen > 1e-12 {
		ny = dr / nLen
		nr = dy / nLen
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*nr, sa*nr
		m.addVertex(cx+r0*ca, y0, cz+r0*sa, nx, ny, nz, t, 0)
		m.addVertex(cx+r1*ca, y1, cz+r1*sa, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i3, i2)
		m.addTri(i0, i1, i3)
	}

	if capBot && r0 > 1e-6 {
		cIdx := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

// addTube adds a closed cylindrical strut between p0 and p1 with radii r0 and r1.
func (m *mbuySubmesh) addTube(p0, p1 mbuyVec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := mbuySub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 {
		return
	}
	dir := mbuyScale(axis, 1.0/length)
	ref := mbuyVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = mbuyVec3{1, 0, 0}
	}
	u := mbuyUnit(mbuyCross(ref, dir))
	v := mbuyUnit(mbuyCross(dir, u))

	dr := r0 - r1
	nLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / nLen
	nRadial := length / nLen

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbuyAdd(mbuyScale(u, ca), mbuyScale(v, sa))
		n := mbuyAdd(mbuyScale(rad, nRadial), mbuyScale(dir, nAxial))

		q0 := mbuyAdd(p0, mbuyScale(rad, r0))
		q1 := mbuyAdd(p1, mbuyScale(rad, r1))
		m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i2, i3)
		m.addTri(i0, i3, i1)
	}

	// End caps.
	if r0 > 1e-6 {
		n0 := mbuyScale(dir, -1)
		c0 := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		rb := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbuyAdd(mbuyScale(u, ca), mbuyScale(v, sa))
			q := mbuyAdd(p0, mbuyScale(rad, r0))
			m.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, rb+uint32(i+1), rb+uint32(i))
		}
	}
	if r1 > 1e-6 {
		c1 := m.addVertex(p1.x, p1.y, p1.z, dir.x, dir.y, dir.z, 0.5, 0.5)
		rb := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbuyAdd(mbuyScale(u, ca), mbuyScale(v, sa))
			q := mbuyAdd(p1, mbuyScale(rad, r1))
			m.addVertex(q.x, q.y, q.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, rb+uint32(i), rb+uint32(i+1))
		}
	}
}

// addSphere adds a UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mbuySubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(m.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			if j > 0 {
				m.addTri(a, d, b)
			}
			if j < rings-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

// addTorus adds a torus centered at center whose major circle lies in the plane spanned by u and v, with axis w.
func (m *mbuySubmesh) addTorus(center, u, v, w mbuyVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		rad := mbuyAdd(mbuyScale(u, ca), mbuyScale(v, sa))
		ringCenter := mbuyAdd(center, mbuyScale(rad, majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := mbuyAdd(mbuyScale(rad, cb), mbuyScale(w, sb))
			p := mbuyAdd(ringCenter, mbuyScale(n, minorR))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

type mbuyProfilePt struct {
	r, y float64
}

// addLathe revolves a 2D (radius, y) profile around the Y axis centered at (cx, cz).
func (m *mbuySubmesh) addLathe(cx, cz float64, profile []mbuyProfilePt, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		p0, p1 := profile[k], profile[k+1]
		if math.Abs(p1.y-p0.y) < 1e-7 && math.Abs(p1.r-p0.r) < 1e-7 {
			continue
		}
		m.addCylinder(cx, cz, p0.y, p1.y, p0.r, p1.r, segs, false, false)
	}
	if capBot && profile[0].r > 1e-6 {
		p := profile[0]
		cIdx := m.addVertex(cx, p.y, cz, 0, -1, 0, 0.5, 0.5)
		rb := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+p.r*ca, p.y, cz+p.r*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, rb+uint32(i), rb+uint32(i+1))
		}
	}
	if capTop && profile[len(profile)-1].r > 1e-6 {
		p := profile[len(profile)-1]
		cIdx := m.addVertex(cx, p.y, cz, 0, 1, 0, 0.5, 0.5)
		rb := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+p.r*ca, p.y, cz+p.r*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, rb+uint32(i+1), rb+uint32(i))
		}
	}
}

type mbuyParts struct {
	hull      *mbuySubmesh
	waterline *mbuySubmesh
	steel     *mbuySubmesh
	bronze    *mbuySubmesh
	solar     *mbuySubmesh
	beacon    *mbuySubmesh
}

func mbuyNewParts() *mbuyParts {
	return &mbuyParts{
		hull:      &mbuySubmesh{},
		waterline: &mbuySubmesh{},
		steel:     &mbuySubmesh{},
		bronze:    &mbuySubmesh{},
		solar:     &mbuySubmesh{},
		beacon:    &mbuySubmesh{},
	}
}

func mbuyDefaultColorForPreset(preset string) string {
	switch preset {
	case "channel":
		return "red"
	case "weather":
		return "yellow"
	case "mooring":
		return "orange"
	case "spar":
		return "green"
	case "racing":
		return "orange"
	case "scifi":
		return "yellow"
	default:
		return "red"
	}
}

type mbuyPalette struct {
	hullColor      [3]float64
	hullRough      float32
	hullMetal      float32
	waterlineColor [3]float64
	steelColor     [3]float64
	bronzeColor    [3]float64
	solarColor     [3]float64
	beaconColor    [3]float64
	beaconEmissive [3]float64
}

func mbuyBuildPalette(preset, colorName string) mbuyPalette {
	p := mbuyPalette{
		hullRough:      0.44,
		hullMetal:      0.42,
		waterlineColor: [3]float64{0.14, 0.16, 0.15},
		steelColor:     [3]float64{0.58, 0.61, 0.64},
		bronzeColor:    [3]float64{0.71, 0.52, 0.26},
		solarColor:     [3]float64{0.08, 0.14, 0.25},
		beaconColor:    [3]float64{1.0, 0.26, 0.16},
		beaconEmissive: [3]float64{2.4, 0.55, 0.25},
	}

	switch colorName {
	case "red":
		p.hullColor = [3]float64{0.78, 0.13, 0.11}
		p.beaconColor = [3]float64{1.0, 0.22, 0.16}
		p.beaconEmissive = [3]float64{2.4, 0.45, 0.24}
	case "green":
		p.hullColor = [3]float64{0.10, 0.48, 0.24}
		p.beaconColor = [3]float64{0.20, 0.96, 0.42}
		p.beaconEmissive = [3]float64{0.35, 2.3, 0.72}
	case "yellow":
		p.hullColor = [3]float64{0.92, 0.72, 0.10}
		p.beaconColor = [3]float64{1.0, 0.86, 0.22}
		p.beaconEmissive = [3]float64{2.4, 1.85, 0.35}
	case "orange":
		p.hullColor = [3]float64{0.92, 0.38, 0.08}
		p.beaconColor = [3]float64{1.0, 0.58, 0.16}
		p.beaconEmissive = [3]float64{2.3, 1.15, 0.28}
	case "rusted":
		p.hullColor = [3]float64{0.46, 0.23, 0.13}
		p.hullRough = 0.84
		p.hullMetal = 0.32
		p.steelColor = [3]float64{0.38, 0.28, 0.22}
		p.waterlineColor = [3]float64{0.18, 0.22, 0.16}
		p.beaconColor = [3]float64{1.0, 0.65, 0.22}
		p.beaconEmissive = [3]float64{2.0, 1.15, 0.30}
	}

	switch preset {
	case "racing":
		p.hullRough = 0.36
		p.hullMetal = 0.02
		p.waterlineColor = [3]float64{0.94, 0.94, 0.92}
	case "spar":
		p.waterlineColor = [3]float64{0.90, 0.91, 0.88}
	case "scifi":
		p.hullRough = 0.28
		p.hullMetal = 0.72
		p.steelColor = [3]float64{0.28, 0.34, 0.40}
		p.beaconColor = [3]float64{0.18, 0.92, 1.0}
		p.beaconEmissive = [3]float64{0.35, 2.2, 2.6}
	}
	return p
}

// mbuyAddFogBell adds a lathe-revolved bronze fog bell suspended from topY downward with 4 clapper hammers.
func mbuyAddFogBell(p *mbuyParts, topY, scale float64, rng *mbuyRNG) {
	// Suspension yoke and bolt.
	p.steel.addCylinder(0, 0, topY-0.06*scale, topY+0.04*scale, 0.045*scale, 0.045*scale, 10, true, true)
	p.bronze.addCylinder(0, 0, topY-0.12*scale, topY-0.05*scale, 0.06*scale, 0.05*scale, 12, true, true)

	// Bell body profile (bottom flare to crown).
	bellH := 0.48 * scale
	yBot := topY - 0.10*scale - bellH
	profile := []mbuyProfilePt{
		{r: 0.28 * scale, y: yBot},
		{r: 0.24 * scale, y: yBot + 0.06*scale},
		{r: 0.18 * scale, y: yBot + 0.18*scale},
		{r: 0.15 * scale, y: yBot + 0.34*scale},
		{r: 0.13 * scale, y: yBot + 0.43*scale},
		{r: 0.06 * scale, y: yBot + bellH},
	}
	p.bronze.addLathe(0, 0, profile, 18, true, true)

	// Four external clapper hammers around the bell lip.
	clapperPhase := rng.rangeF(0, math.Pi*0.25)
	for i := 0; i < 4; i++ {
		ang := clapperPhase + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		armTop := mbuyVec3{ca * 0.24 * scale, yBot + 0.30*scale, sa * 0.24 * scale}
		armBot := mbuyVec3{ca * 0.30 * scale, yBot + 0.04*scale, sa * 0.30 * scale}
		p.steel.addTube(armTop, armBot, 0.014*scale, 0.014*scale, 6)
		p.bronze.addSphere(armBot.x, armBot.y, armBot.z, 0.036*scale, 0.036*scale, 0.036*scale, 8, 6)
	}
}

// mbuyAddLantern adds a Fresnel navigation lantern cage and optional emissive beacon lens.
func mbuyAddLantern(p *mbuyParts, baseY, radius, height float64, lit bool) {
	// Lantern pedestal and top rain cap.
	p.steel.addCylinder(0, 0, baseY, baseY+height*0.18, radius*1.12, radius*1.05, 14, true, true)
	capBot := baseY + height*0.82
	p.steel.addCylinder(0, 0, capBot, baseY+height, radius*1.16, radius*0.65, 14, true, true)
	p.steel.addSphere(0, baseY+height, 0, radius*0.28, radius*0.22, radius*0.28, 10, 6)

	// 4 protective cage rods.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		r := radius * 1.04
		p.steel.addTube(
			mbuyVec3{ca * r, baseY + height*0.16, sa * r},
			mbuyVec3{ca * r, capBot + 0.01, sa * r},
			radius*0.07, radius*0.07, 6,
		)
	}

	if lit {
		// Ribbed Fresnel beacon lens in emissive material slot.
		lensY0 := baseY + height*0.18
		lensY1 := capBot
		lensMid := 0.5 * (lensY0 + lensY1)
		p.beacon.addCylinder(0, 0, lensY0, lensY1, radius*0.84, radius*0.84, 16, true, true)
		p.beacon.addTorus(
			mbuyVec3{0, lensMid, 0},
			mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
			radius*0.84, radius*0.11, 16, 6,
		)
	}
}

// mbuyAddSolarPanel adds an angled framed solar panel facing outward at azimuth angle ang.
func mbuyAddSolarPanel(p *mbuyParts, center mbuyVec3, ang, tiltRad, width, height float64) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	// Horizontal tangent along panel width.
	u := mbuyVec3{-sa, 0, ca}
	// Outward normal tilted upward.
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)
	w := mbuyUnit(mbuyVec3{ca * ct, st, sa * ct})
	v := mbuyUnit(mbuyCross(w, u))

	// Steel backing frame.
	p.steel.addOrientedBox(center, u, v, w, width+0.05, height+0.05, 0.032)
	// Solar cell face slightly proud of frame.
	faceCenter := mbuyAdd(center, mbuyScale(w, 0.016))
	p.solar.addOrientedBox(faceCenter, u, v, w, width, height, 0.016)
}

func mbuyBuildChannel(p *mbuyParts, opts mbuyOptions, rng *mbuyRNG) {
	// Underwater counterweight tube and tapered ballast skirt.
	skirtProfile := []mbuyProfilePt{
		{r: 0.28, y: 0.00},
		{r: 0.30, y: 0.55},
		{r: 0.68, y: 0.78},
		{r: 1.08, y: 1.10},
		{r: 1.15, y: 1.32},
	}
	p.waterline.addLathe(0, 0, skirtProfile, 24, true, false)

	// Deterministic barnacle/anode clusters on the lower skirt.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi*0.25 + rng.rangeF(-0.18, 0.18)
		h := rng.rangeF(0.68, 1.12)
		r := 0.50 + (h-0.68)*1.15
		sz := rng.rangeF(0.05, 0.095)
		p.waterline.addSphere(math.Cos(ang)*r, h, math.Sin(ang)*r, sz, sz*0.7, sz, 8, 6)
	}

	// Main painted steel cylindrical float hull with chamfered top deck.
	hullProfile := []mbuyProfilePt{
		{r: 1.15, y: 1.32},
		{r: 1.18, y: 1.38},
		{r: 1.18, y: 1.98},
		{r: 1.04, y: 2.12},
		{r: 0.90, y: 2.18},
	}
	p.hull.addLathe(0, 0, hullProfile, 24, false, true)

	// Protective rub-rail collar around hull rim.
	p.waterline.addTorus(
		mbuyVec3{0, 1.96, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		1.18, 0.055, 24, 8,
	)

	// Four perimeter lifting padeyes on the deck.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		u := mbuyVec3{ca, 0, sa}
		v := mbuyVec3{0, 1, 0}
		w := mbuyVec3{-sa, 0, ca}
		p.steel.addTorus(mbuyVec3{ca * 0.94, 2.15, sa * 0.94}, u, v, w, 0.075, 0.022, 12, 6)
	}

	// 4-leg tapered steel lattice tower.
	yBase := 2.14
	yMid := 3.05
	yTop := 3.92
	rBase := 0.72
	rMid := 0.50
	rTop := 0.30

	corners := func(r, y float64) [4]mbuyVec3 {
		var out [4]mbuyVec3
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			out[i] = mbuyVec3{math.Cos(ang) * r, y, math.Sin(ang) * r}
		}
		return out
	}
	cBase := corners(rBase, yBase)
	cMid := corners(rMid, yMid)
	cTop := corners(rTop, yTop)

	for i := 0; i < 4; i++ {
		next := (i + 1) % 4
		// Main corner legs.
		p.steel.addTube(cBase[i], cTop[i], 0.042, 0.032, 8)
		// Horizontal rings.
		p.steel.addTube(cBase[i], cBase[next], 0.032, 0.032, 6)
		p.steel.addTube(cMid[i], cMid[next], 0.028, 0.028, 6)
		p.steel.addTube(cTop[i], cTop[next], 0.028, 0.028, 6)
		// Diagonal X-bracing on lower and upper bays.
		p.steel.addTube(cBase[i], cMid[next], 0.018, 0.018, 6)
		p.steel.addTube(cBase[next], cMid[i], 0.018, 0.018, 6)
		p.steel.addTube(cMid[i], cTop[next], 0.016, 0.016, 6)
		p.steel.addTube(cMid[next], cTop[i], 0.016, 0.016, 6)
	}

	// Suspended bronze fog bell inside lower lattice bay.
	if opts.Bell {
		mbuyAddFogBell(p, yMid-0.02, 1.0, rng)
	}

	// Octahedral radar reflector in upper bay (3 intersecting orthogonal plates).
	refY := 3.46
	p.steel.addBox(0, refY, 0, 0.42, 0.42, 0.022)
	p.steel.addBox(0, refY, 0, 0.022, 0.42, 0.42)
	p.steel.addBox(0, refY, 0, 0.42, 0.022, 0.42)

	// Side-mounted solar panel.
	solarAng := rng.rangeF(-0.25, 0.25)
	mbuyAddSolarPanel(p, mbuyVec3{math.Cos(solarAng) * 0.48, 3.42, math.Sin(solarAng) * 0.48}, solarAng, 0.55, 0.44, 0.34)

	// Top lantern gallery plate & guard ring.
	p.steel.addCylinder(0, 0, yTop, yTop+0.06, 0.38, 0.38, 16, true, true)
	p.steel.addTorus(
		mbuyVec3{0, yTop + 0.24, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		0.36, 0.016, 16, 6,
	)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p.steel.addTube(mbuyVec3{ca * 0.36, yTop + 0.05, sa * 0.36}, mbuyVec3{ca * 0.36, yTop + 0.24, sa * 0.36}, 0.014, 0.014, 6)
	}

	// Navigation lantern at summit.
	mbuyAddLantern(p, yTop+0.06, 0.16, 0.42, opts.Lit)
}

func mbuyBuildWeather(p *mbuyParts, opts mbuyOptions, rng *mbuyRNG) {
	// Underwater stabilizer keel and ballast ring.
	p.waterline.addLathe(0, 0, []mbuyProfilePt{
		{r: 0.26, y: 0.00},
		{r: 0.36, y: 0.45},
		{r: 0.95, y: 0.68},
		{r: 1.48, y: 0.92},
	}, 28, true, false)

	// Wide yellow NOAA discus hull.
	p.hull.addLathe(0, 0, []mbuyProfilePt{
		{r: 1.48, y: 0.92},
		{r: 1.54, y: 1.04},
		{r: 1.54, y: 1.36},
		{r: 1.38, y: 1.50},
		{r: 0.60, y: 1.58},
	}, 28, false, true)

	// Heavy black rubber fender bumper around discus rim.
	p.waterline.addTorus(
		mbuyVec3{0, 1.20, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		1.55, 0.075, 28, 8,
	)

	// Central electronics hatch dome on deck.
	p.steel.addCylinder(0, 0, 1.56, 1.74, 0.42, 0.38, 16, true, true)

	// Aluminum tripod mast.
	yBase := 1.52
	yMid := 2.65
	yTop := 3.65
	rBase := 0.88
	rMid := 0.46
	rTop := 0.26

	var bPts, mPts, tPts [3]mbuyVec3
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bPts[i] = mbuyVec3{ca * rBase, yBase, sa * rBase}
		mPts[i] = mbuyVec3{ca * rMid, yMid, sa * rMid}
		tPts[i] = mbuyVec3{ca * rTop, yTop, sa * rTop}
	}
	for i := 0; i < 3; i++ {
		next := (i + 1) % 3
		p.steel.addTube(bPts[i], tPts[i], 0.044, 0.032, 8)
		p.steel.addTube(mPts[i], mPts[next], 0.026, 0.026, 6)
		p.steel.addTube(tPts[i], tPts[next], 0.026, 0.026, 6)
		p.steel.addTube(bPts[i], mPts[next], 0.018, 0.018, 6)
	}

	// 3 angled solar panel arrays around mast base.
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3) + math.Pi/3
		mbuyAddSolarPanel(p, mbuyVec3{math.Cos(ang) * 0.72, 2.02, math.Sin(ang) * 0.72}, ang, 0.65, 0.56, 0.42)
	}

	// Top instrument platform.
	p.steel.addCylinder(0, 0, yTop, yTop+0.06, 0.34, 0.34, 16, true, true)

	// Anemometer cross-arm with dual 3-cup rotors.
	anemAng := rng.rangeF(0, math.Pi)
	ca, sa := math.Cos(anemAng), math.Sin(anemAng)
	armY := yTop - 0.14
	leftEnd := mbuyVec3{-ca * 0.68, armY, -sa * 0.68}
	rightEnd := mbuyVec3{ca * 0.68, armY, sa * 0.68}
	p.steel.addTube(leftEnd, rightEnd, 0.020, 0.020, 8)
	for _, end := range []mbuyVec3{leftEnd, rightEnd} {
		topHub := mbuyVec3{end.x, end.y + 0.18, end.z}
		p.steel.addTube(end, topHub, 0.015, 0.015, 6)
		for k := 0; k < 3; k++ {
			ka := float64(k)*(2*math.Pi/3) + anemAng
			tip := mbuyVec3{topHub.x + math.Cos(ka)*0.11, topHub.y, topHub.z + math.Sin(ka)*0.11}
			p.steel.addTube(topHub, tip, 0.008, 0.008, 6)
			p.hull.addSphere(tip.x, tip.y, tip.z, 0.032, 0.032, 0.032, 8, 6)
		}
	}

	// Satellite telemetry antenna dome + whip antenna.
	satPos := mbuyVec3{-sa * 0.24, yTop + 0.12, ca * 0.24}
	p.waterline.addSphere(satPos.x, satPos.y, satPos.z, 0.11, 0.09, 0.11, 12, 8)
	p.steel.addTube(
		mbuyVec3{sa * 0.24, yTop + 0.06, -ca * 0.24},
		mbuyVec3{sa * 0.24, yTop + 0.72, -ca * 0.24},
		0.012, 0.006, 6,
	)

	// Optional suspended bronze acoustic fog bell inside tripod.
	if opts.Bell {
		mbuyAddFogBell(p, yMid-0.02, 0.72, rng)
	}

	// Top weather navigation beacon.
	mbuyAddLantern(p, yTop+0.06, 0.13, 0.36, opts.Lit)
}

func mbuyBuildMooring(p *mbuyParts, opts mbuyOptions, rng *mbuyRNG) {
	// Bottom forged anchor shackle & ballast collar.
	p.steel.addTorus(
		mbuyVec3{0, 0.14, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 1, 0}, mbuyVec3{0, 0, 1},
		0.11, 0.032, 16, 8,
	)
	p.waterline.addCylinder(0, 0, 0.22, 0.42, 0.36, 0.56, 20, true, true)

	// Heavy spherical steel harbor mooring hull.
	sphereY := 1.24
	sphereR := 0.96
	p.hull.addSphere(0, sphereY, 0, sphereR, sphereR*0.95, sphereR, 28, 18)

	// Equatorial rubber rub-strake torus and welded steel flange bands.
	p.waterline.addTorus(
		mbuyVec3{0, sphereY, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		sphereR+0.02, 0.085, 28, 10,
	)
	p.steel.addTorus(
		mbuyVec3{0, sphereY + 0.12, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		sphereR-0.01, 0.024, 24, 6,
	)
	p.steel.addTorus(
		mbuyVec3{0, sphereY - 0.12, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		sphereR-0.01, 0.024, 24, 6,
	)

	// Top mooring collar & swivel eye ring.
	topY := sphereY + sphereR*0.92
	p.steel.addCylinder(0, 0, topY-0.06, topY+0.12, 0.34, 0.26, 18, true, true)
	swivelAng := rng.rangeF(0, math.Pi)
	u := mbuyVec3{math.Cos(swivelAng), 0, math.Sin(swivelAng)}
	v := mbuyVec3{0, 1, 0}
	w := mbuyVec3{-math.Sin(swivelAng), 0, math.Cos(swivelAng)}
	p.steel.addTorus(mbuyVec3{0, topY + 0.26, 0}, u, v, w, 0.16, 0.042, 18, 8)

	// Bronze swivel bearing sleeve / compact harbor warning bell collar when -bell=true.
	if opts.Bell {
		p.bronze.addCylinder(0, 0, topY+0.02, topY+0.13, 0.29, 0.28, 18, true, true)
		p.bronze.addTorus(
			mbuyVec3{0, topY + 0.12, 0},
			mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
			0.28, 0.032, 18, 6,
		)
	}

	// Optional compact solar-charged harbor beacon cap on shoulder.
	if opts.Lit {
		p.solar.addCylinder(0, 0, topY+0.08, topY+0.12, 0.20, 0.18, 14, true, true)
		p.beacon.addSphere(0, topY+0.47, 0, 0.085, 0.075, 0.085, 12, 8)
		p.steel.addCylinder(0, 0, topY+0.40, topY+0.45, 0.095, 0.095, 12, true, true)
	}
}

func mbuyBuildSpar(p *mbuyParts, opts mbuyOptions, rng *mbuyRNG) {
	// Weighted submerged ballast cylinder.
	p.waterline.addCylinder(0, 0, 0.0, 0.95, 0.34, 0.38, 20, true, true)
	p.steel.addTorus(
		mbuyVec3{0, 0.08, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		0.36, 0.035, 20, 6,
	)

	// Tall slender tapered spar column with alternating high-visibility bands.
	p.hull.addCylinder(0, 0, 0.95, 2.05, 0.38, 0.32, 20, false, false)
	p.waterline.addCylinder(0, 0, 2.05, 2.55, 0.32, 0.29, 20, false, false)
	p.hull.addCylinder(0, 0, 2.55, 3.65, 0.29, 0.23, 20, false, false)
	p.waterline.addCylinder(0, 0, 3.65, 4.05, 0.23, 0.21, 20, false, true)

	// Short steel mast and maritime topmark (can/cone depending on seed parity).
	p.steel.addCylinder(0, 0, 4.05, 4.55, 0.065, 0.055, 12, true, true)
	if rng.nextU64()%2 == 0 {
		// Cylindrical can topmark.
		p.hull.addCylinder(0, 0, 4.28, 4.66, 0.24, 0.24, 18, true, true)
	} else {
		// Conical nun topmark.
		p.hull.addCylinder(0, 0, 4.28, 4.72, 0.26, 0.03, 18, true, true)
	}

	// Side solar charging strip.
	solarAng := rng.rangeF(0, 2*math.Pi)
	mbuyAddSolarPanel(p, mbuyVec3{math.Cos(solarAng) * 0.29, 3.20, math.Sin(solarAng) * 0.29}, solarAng, 0.25, 0.26, 0.42)

	// Optional bronze fog bell mounted on side bracket.
	if opts.Bell {
		bAng := solarAng + math.Pi
		ca, sa := math.Cos(bAng), math.Sin(bAng)
		p.steel.addTube(mbuyVec3{ca * 0.24, 3.55, sa * 0.24}, mbuyVec3{ca * 0.48, 3.55, sa * 0.48}, 0.022, 0.022, 6)
		// Small bell hanging from bracket end.
		bx, bz := ca*0.44, sa*0.44
		p.bronze.addLathe(bx, bz, []mbuyProfilePt{
			{r: 0.14, y: 3.16},
			{r: 0.11, y: 3.24},
			{r: 0.08, y: 3.42},
			{r: 0.04, y: 3.52},
		}, 14, true, true)
	}

	// Top flashing beacon.
	mbuyAddLantern(p, 4.72, 0.11, 0.34, opts.Lit)
}

func mbuyBuildRacing(p *mbuyParts, opts mbuyOptions, rng *mbuyRNG) {
	// Weighted dark ballast base collar and anchor ring.
	p.steel.addTorus(
		mbuyVec3{0, 0.06, 0},
		mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
		0.18, 0.028, 16, 6,
	)
	p.waterline.addCylinder(0, 0, 0.04, 0.22, 0.92, 1.02, 4, true, true)

	// Inflatable 4-sided pyramidal vinyl hull with slight convex puffiness.
	// Built as stacked 4-sided frustums (rotated 45 deg for clean alignment).
	layers := []struct {
		y, r float64
		band bool
	}{
		{0.22, 1.05, false},
		{0.62, 0.96, false},
		{0.98, 0.78, true},
		{1.34, 0.58, false},
		{1.82, 0.32, false},
		{2.22, 0.12, false},
	}
	for i := 0; i < len(layers)-1; i++ {
		l0, l1 := layers[i], layers[i+1]
		target := p.hull
		if l0.band {
			target = p.waterline
		}
		target.addCylinder(0, 0, l0.y, l1.y, l0.r, l1.r, 4, i == 0, i == len(layers)-2)
	}
	// Soft rounded inflatable apex cap.
	p.hull.addSphere(0, 2.22, 0, 0.12, 0.09, 0.12, 12, 8)

	// 4 side grab handles / tether loops on the lower hull.
	handleOffset := rng.rangeF(-0.04, 0.04)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		u := mbuyVec3{ca, 0, sa}
		v := mbuyVec3{0, 1, 0}
		w := mbuyVec3{-sa, 0, ca}
		p.steel.addTorus(mbuyVec3{ca * 0.72, 0.52 + handleOffset, sa * 0.72}, u, v, w, 0.07, 0.018, 10, 6)
	}

	// Optional racing night-course strobe light at apex.
	if opts.Lit {
		p.steel.addCylinder(0, 0, 2.28, 2.34, 0.09, 0.08, 12, true, true)
		p.beacon.addSphere(0, 2.40, 0, 0.075, 0.075, 0.075, 12, 8)
	}
}

func mbuyBuildSciFi(p *mbuyParts, opts mbuyOptions, rng *mbuyRNG) {
	// Lower acoustic sonar transducer dome.
	p.waterline.addSphere(0, 0.42, 0, 0.62, 0.42, 0.62, 16, 10)
	p.steel.addCylinder(0, 0, 0.42, 0.78, 0.74, 0.96, 8, false, false)

	// Armored octagonal main sonar hull.
	p.hull.addLathe(0, 0, []mbuyProfilePt{
		{r: 0.96, y: 0.78},
		{r: 1.18, y: 1.05},
		{r: 1.18, y: 1.56},
		{r: 0.88, y: 1.88},
		{r: 0.58, y: 2.02},
	}, 8, false, true)

	// 4 swept hydrofoil stabilizer fins radiating outward with wingtip pods.
	finPhase := rng.rangeF(-0.12, 0.12)
	for i := 0; i < 4; i++ {
		ang := finPhase + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		root := mbuyVec3{ca * 0.92, 1.05, sa * 0.92}
		tip := mbuyVec3{ca * 1.82, 0.62, sa * 1.82}
		p.steel.addTube(root, tip, 0.11, 0.06, 8)
		// Upper hydrofoil brace.
		p.steel.addTube(mbuyVec3{ca * 0.95, 1.52, sa * 0.95}, mbuyVec3{ca * 1.54, 0.78, sa * 1.54}, 0.045, 0.035, 6)
		// Wingtip sonar pod.
		p.hull.addCylinder(tip.x, tip.z, tip.y-0.14, tip.y+0.14, 0.09, 0.09, 10, true, true)
		if opts.Lit {
			p.beacon.addSphere(tip.x, tip.y+0.16, tip.z, 0.06, 0.06, 0.06, 8, 6)
		}
	}

	// 4 angled energy/solar collector panels around upper shoulder.
	for i := 0; i < 4; i++ {
		ang := finPhase + float64(i)*math.Pi*0.5 + math.Pi*0.25
		mbuyAddSolarPanel(p, mbuyVec3{math.Cos(ang) * 0.86, 1.86, math.Sin(ang) * 0.86}, ang, 0.72, 0.48, 0.36)
	}

	// Central armored telemetry spire & communications rings.
	p.steel.addCylinder(0, 0, 2.02, 3.38, 0.24, 0.12, 8, true, true)
	for _, ry := range []float64{2.42, 2.86, 3.24} {
		r := 0.46 - (ry-2.42)*0.20
		p.steel.addTorus(
			mbuyVec3{0, ry, 0},
			mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
			r, 0.028, 16, 6,
		)
	}

	// Optional bronze acoustic resonator bell on lower spire collar.
	if opts.Bell {
		p.bronze.addLathe(0, 0, []mbuyProfilePt{
			{r: 0.34, y: 2.04},
			{r: 0.30, y: 2.14},
			{r: 0.25, y: 2.34},
			{r: 0.22, y: 2.40},
		}, 16, true, true)
	}

	// Glowing sonar relay core ring and top emitter.
	if opts.Lit {
		p.beacon.addTorus(
			mbuyVec3{0, 1.32, 0},
			mbuyVec3{1, 0, 0}, mbuyVec3{0, 0, 1}, mbuyVec3{0, 1, 0},
			1.19, 0.055, 20, 8,
		)
		p.beacon.addSphere(0, 3.54, 0, 0.18, 0.22, 0.18, 16, 10)
		p.steel.addTorus(
			mbuyVec3{0, 3.54, 0},
			mbuyVec3{1, 0, 0}, mbuyVec3{0, 1, 0}, mbuyVec3{0, 0, 1},
			0.24, 0.022, 16, 6,
		)
	}
}

func mbuyCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbuyCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbuyCleanFloat(v[0]), mbuyCleanFloat(v[1]), mbuyCleanFloat(v[2])}
}

func mbuyBuildScene(opts mbuyOptions) (*scenemodel.Built, mbuyReport, error) {
	colorName := opts.Color
	if colorName == "" {
		colorName = mbuyDefaultColorForPreset(opts.Preset)
	}

	rng := mbuyNewRNG(opts.Seed)
	partsData := mbuyNewParts()

	switch opts.Preset {
	case "channel":
		mbuyBuildChannel(partsData, opts, rng)
	case "weather":
		mbuyBuildWeather(partsData, opts, rng)
	case "mooring":
		mbuyBuildMooring(partsData, opts, rng)
	case "spar":
		mbuyBuildSpar(partsData, opts, rng)
	case "racing":
		mbuyBuildRacing(partsData, opts, rng)
	case "scifi":
		mbuyBuildSciFi(partsData, opts, rng)
	default:
		return nil, mbuyReport{}, fmt.Errorf("gen mesh buoy: unsupported style %q", opts.Preset)
	}

	allSubs := []*mbuySubmesh{
		partsData.hull,
		partsData.waterline,
		partsData.steel,
		partsData.bronze,
		partsData.solar,
		partsData.beacon,
	}

	// Ground cleanly at Y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		sc := float32(opts.Scale)
		yShift := float32(minY)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].X = s.positions[i].X * sc
				s.positions[i].Y = (s.positions[i].Y - yShift) * sc
				s.positions[i].Z = s.positions[i].Z * sc
			}
		}
	}

	pal := mbuyBuildPalette(opts.Preset, colorName)
	matDefs := []struct {
		sub *mbuySubmesh
		mat scenemodel.Material
	}{
		{
			sub: partsData.hull,
			mat: scenemodel.Material{
				Name: "buoy_hull",
				BaseColor: math3d.Vec4{
					X: float32(pal.hullColor[0]),
					Y: float32(pal.hullColor[1]),
					Z: float32(pal.hullColor[2]),
					W: 1.0,
				},
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			sub: partsData.waterline,
			mat: scenemodel.Material{
				Name: "buoy_waterline",
				BaseColor: math3d.Vec4{
					X: float32(pal.waterlineColor[0]),
					Y: float32(pal.waterlineColor[1]),
					Z: float32(pal.waterlineColor[2]),
					W: 1.0,
				},
				Roughness: 0.78,
				Metallic:  0.10,
			},
		},
		{
			sub: partsData.steel,
			mat: scenemodel.Material{
				Name: "buoy_steel",
				BaseColor: math3d.Vec4{
					X: float32(pal.steelColor[0]),
					Y: float32(pal.steelColor[1]),
					Z: float32(pal.steelColor[2]),
					W: 1.0,
				},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
		{
			sub: partsData.bronze,
			mat: scenemodel.Material{
				Name: "buoy_bronze",
				BaseColor: math3d.Vec4{
					X: float32(pal.bronzeColor[0]),
					Y: float32(pal.bronzeColor[1]),
					Z: float32(pal.bronzeColor[2]),
					W: 1.0,
				},
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
		{
			sub: partsData.solar,
			mat: scenemodel.Material{
				Name: "buoy_solar",
				BaseColor: math3d.Vec4{
					X: float32(pal.solarColor[0]),
					Y: float32(pal.solarColor[1]),
					Z: float32(pal.solarColor[2]),
					W: 1.0,
				},
				Roughness: 0.16,
				Metallic:  0.25,
			},
		},
		{
			sub: partsData.beacon,
			mat: scenemodel.Material{
				Name: "buoy_beacon",
				BaseColor: math3d.Vec4{
					X: float32(pal.beaconColor[0]),
					Y: float32(pal.beaconColor[1]),
					Z: float32(pal.beaconColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(pal.beaconEmissive[0]),
					Y: float32(pal.beaconEmissive[1]),
					Z: float32(pal.beaconEmissive[2]),
				},
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("buoy")
	if err := root.AddChild(node); err != nil {
		return nil, mbuyReport{}, fmt.Errorf("gen mesh buoy: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"buoy": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "buoy",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mbuyReport{
		Preset:    opts.Preset,
		Color:     colorName,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Bell:      opts.Bell,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbuyCleanVec3(bMin),
		BoundsMax: mbuyCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbuyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbuoy-*.tmp")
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

func mbuyWriteGLB(outPath string, opts mbuyOptions) (mbuyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbuyReport{}, errors.New("gen mesh buoy: output path is required")
	}

	built, rep, err := mbuyBuildScene(opts)
	if err != nil {
		return mbuyReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbuyReport{}, fmt.Errorf("gen mesh buoy: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbuyReport{}, fmt.Errorf("gen mesh buoy: mkdir: %w", err)
	}
	if err := mbuyWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbuyReport{}, fmt.Errorf("gen mesh buoy: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
