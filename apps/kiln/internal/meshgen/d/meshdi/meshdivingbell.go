package meshdi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdblDefaultPreset = "bathysphere"
	mdblDefaultScale  = 1.0
	mdblDefaultSeed   = int64(1)
)

var MeshdivingbellCommand = &clikit.Command{
	Name:    "meshdivingbell",
	Summary: "Generate procedural deep-sea diving bell, bathysphere, offshore saturation bell, Victorian copper bell, Art-Deco pod, wrecked bell, and gantry cradle GLBs",
	Define:  mdblBellDefine,
}

type mdblBellResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Tanks     bool       `json:"tanks"`
	Cage      bool       `json:"cage"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdblOptions struct {
	preset string
	finish string
	scale  float64
	lit    bool
	tanks  bool
	cage   bool
	seed   int64
}

func mdblBellDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		tanks   bool
		cage    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdblDefaultPreset, "diving bell `style`: bathysphere, saturation, victorian, artdeco, wrecked, or gantry")
	fs.Float64Var(&scale, "scale", mdblDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&lit, "lit", true, "include emissive interior cabin glow and exterior dive floodlights")
	fs.BoolVar(&tanks, "tanks", false, "include external breathing-gas cylinder rack (defaults true for saturation)")
	fs.BoolVar(&cage, "cage", false, "include protective tubular bumper frame (defaults true for bathysphere, saturation, wrecked, gantry)")
	fs.StringVar(&finish, "finish", "", "hull material `finish`: yellow, iron, copper, artdeco, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mdblDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh divingbell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh divingbell needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "bathysphere", "saturation", "victorian", "artdeco", "wrecked", "gantry":
		default:
			return clikit.Usagef("-style must be bathysphere, saturation, victorian, artdeco, wrecked, or gantry, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm == "" {
			finishNorm = mdblDefaultFinish(presetNorm)
		} else {
			switch finishNorm {
			case "yellow", "iron", "copper", "artdeco", "rusted":
			default:
				return clikit.Usagef("-finish must be yellow, iron, copper, artdeco, or rusted, got %q", finish)
			}
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		effectiveTanks := tanks
		if !visited["tanks"] && presetNorm == "saturation" {
			effectiveTanks = true
		}

		effectiveCage := cage
		if !visited["cage"] {
			switch presetNorm {
			case "bathysphere", "saturation", "wrecked", "gantry":
				effectiveCage = true
			}
		}

		opts := mdblOptions{
			preset: presetNorm,
			finish: finishNorm,
			scale:  scale,
			lit:    lit,
			tanks:  effectiveTanks,
			cage:   effectiveCage,
			seed:   seed,
		}

		built, rep, err := mdblBuild(opts)
		if err != nil {
			return err
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh divingbell: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh divingbell: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh divingbell: write %s: %w", outPath, err)
		}

		rep.Output = outPath
		doc := mdblBellResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshdivingbell"},
			Output:    rep.Output,
			Preset:    rep.Preset,
			Finish:    rep.Finish,
			Scale:     rep.Scale,
			Lit:       rep.Lit,
			Tanks:     rep.Tanks,
			Cage:      rep.Cage,
			Seed:      rep.Seed,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			Submeshes: rep.Submeshes,
			Materials: rep.Materials,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, lit=%t, tanks=%t, cage=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Scale, doc.Lit, doc.Tanks, doc.Cage, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdblDefaultFinish(preset string) string {
	switch preset {
	case "saturation", "gantry":
		return "yellow"
	case "victorian":
		return "copper"
	case "artdeco":
		return "artdeco"
	case "wrecked":
		return "rusted"
	default:
		return "iron"
	}
}

// mdblRNG is a deterministic splitmix64-backed PRNG so output is identical across platforms.
type mdblRNG struct {
	state uint64
}

func mdblNewRNG(seed int64) *mdblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mdblRNG{state: s}
}

func (r *mdblRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdblRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mdblRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mdblVec3 struct {
	x, y, z float64
}

func mdblV(x, y, z float64) mdblVec3 { return mdblVec3{x: x, y: y, z: z} }

func (a mdblVec3) add(b mdblVec3) mdblVec3  { return mdblVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a mdblVec3) sub(b mdblVec3) mdblVec3  { return mdblVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a mdblVec3) scale(s float64) mdblVec3 { return mdblVec3{a.x * s, a.y * s, a.z * s} }
func (a mdblVec3) dot(b mdblVec3) float64   { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a mdblVec3) cross(b mdblVec3) mdblVec3 {
	return mdblVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func (a mdblVec3) len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func (a mdblVec3) norm() mdblVec3 {
	l := a.len()
	if l < 1e-12 {
		return mdblVec3{0, 1, 0}
	}
	return a.scale(1.0 / l)
}

// mdblBasis returns an orthonormal basis (u, v, w) where w = axis.norm().
func mdblBasis(axis mdblVec3) (mdblVec3, mdblVec3, mdblVec3) {
	w := axis.norm()
	ref := mdblV(0, 1, 0)
	if math.Abs(w.y) > 0.92 {
		ref = mdblV(1, 0, 0)
	}
	u := ref.cross(w).norm()
	v := w.cross(u).norm()
	return u, v, w
}

// mdblSubmesh accumulates indexed triangles with unit normals and UVs for one material slot.
type mdblSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdblSubmesh) addVertex(p, n mdblVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdblSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdblSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mdblRotateEuler(v mdblVec3, rx, ry, rz float64) mdblVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mdblV(v.x, v.y*c-v.z*s, v.y*s+v.z*c)
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mdblV(v.x*c+v.z*s, v.y, -v.x*s+v.z*c)
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mdblV(v.x*c-v.y*s, v.x*s+v.y*c, v.z)
	}
	return v
}

// addBox appends an oriented box centered at center with full extents size.
func (m *mdblSubmesh) addBox(center, size mdblVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	faces := [6]struct {
		n mdblVec3
		c [4]mdblVec3
	}{
		{mdblV(0, 0, 1), [4]mdblVec3{mdblV(-hx, -hy, hz), mdblV(hx, -hy, hz), mdblV(hx, hy, hz), mdblV(-hx, hy, hz)}},
		{mdblV(0, 0, -1), [4]mdblVec3{mdblV(hx, -hy, -hz), mdblV(-hx, -hy, -hz), mdblV(-hx, hy, -hz), mdblV(hx, hy, -hz)}},
		{mdblV(1, 0, 0), [4]mdblVec3{mdblV(hx, -hy, hz), mdblV(hx, -hy, -hz), mdblV(hx, hy, -hz), mdblV(hx, hy, hz)}},
		{mdblV(-1, 0, 0), [4]mdblVec3{mdblV(-hx, -hy, -hz), mdblV(-hx, -hy, hz), mdblV(-hx, hy, hz), mdblV(-hx, hy, -hz)}},
		{mdblV(0, 1, 0), [4]mdblVec3{mdblV(-hx, hy, hz), mdblV(hx, hy, hz), mdblV(hx, hy, -hz), mdblV(-hx, hy, -hz)}},
		{mdblV(0, -1, 0), [4]mdblVec3{mdblV(-hx, -hy, -hz), mdblV(hx, -hy, -hz), mdblV(hx, -hy, hz), mdblV(-hx, -hy, hz)}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mdblRotateEuler(f.n, rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			p := center.add(mdblRotateEuler(f.c[i], rx, ry, rz))
			idx[i] = m.addVertex(p, rn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addCylinder appends a tapered cylinder between p0 (radius r0) and p1 (radius r1).
func (m *mdblSubmesh) addCylinder(p0, p1 mdblVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mdblBasis(axis)
	slope := (r0 - r1) / length

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		sideN := radDir.add(w.scale(slope)).norm()

		pos0 := p0.add(radDir.scale(r0))
		pos1 := p1.add(radDir.scale(r1))
		m.addVertex(pos0, sideN, t, 0)
		m.addVertex(pos1, sideN, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addQuad(i0, i2, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := w.scale(-1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p0.add(u.scale(ca * r0)).add(v.scale(sa * r0))
			m.addVertex(pos, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p1.add(u.scale(ca * r1)).add(v.scale(sa * r1))
			m.addVertex(pos, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

// addSphere appends an ellipsoid centered at center with radii (rx, ry, rz).
func (m *mdblSubmesh) addSphere(center mdblVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 3 || lonSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(lonSegs + 1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)

			nx := sp * ct
			ny := cp
			nz := sp * st
			pos := mdblV(center.x+rx*nx, center.y+ry*ny, center.z+rz*nz)
			n := mdblV(nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6))
			m.addVertex(pos, n, u, v)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := base + uint32(lat)*stride + uint32(lon)
			b := a + stride
			c := b + 1
			d := a + 1
			if lat > 0 {
				m.addTri(a, d, b)
			}
			if lat < latSegs-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

// addTorus appends a torus centered at center whose hole axis is axis.
func (m *mdblSubmesh) addTorus(center, axis mdblVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	u, v, w := mdblBasis(axis)
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		ang := tu * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		ringCenter := center.add(radDir.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			beta := tv * 2 * math.Pi
			cb, sb := math.Cos(beta), math.Sin(beta)
			n := radDir.scale(cb).add(w.scale(sb))
			pos := ringCenter.add(n.scale(minorR))
			m.addVertex(pos, n, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			m.addQuad(a, b, c, d)
		}
	}
}

// addLathe appends a Y-axis surface of revolution from profile points [radius, y].
// Points should progress from bottom to top so outward normals point away from the Y axis.
func (m *mdblSubmesh) addLathe(center mdblVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for row := 0; row < len(profile); row++ {
		r := profile[row][0]
		y := profile[row][1]
		var dr, dy float64
		switch {
		case row == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case row == len(profile)-1:
			dr = r - profile[row-1][0]
			dy = y - profile[row-1][1]
		default:
			dr = profile[row+1][0] - profile[row-1][0]
			dy = profile[row+1][1] - profile[row-1][1]
		}
		// Outward normal in (r, y) plane for upward tangent (dr, dy) is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		tv := float64(row) / float64(len(profile)-1)
		for col := 0; col <= segs; col++ {
			tu := float64(col) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mdblV(center.x+r*ca, center.y+y, center.z+r*sa)
			n := mdblV(nr*ca, ny, nr*sa)
			m.addVertex(pos, n, tu, tv)
		}
	}
	for row := 0; row < len(profile)-1; row++ {
		for col := 0; col < segs; col++ {
			a := base + uint32(row)*stride + uint32(col)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			m.addQuad(a, d, c, b)
		}
	}
}

// addRivetRing places count small rivet heads around a circle of radius ringR perpendicular to axis.
func (m *mdblSubmesh) addRivetRing(center, axis mdblVec3, ringR, rivetR float64, count int) {
	u, v, _ := mdblBasis(axis)
	for i := 0; i < count; i++ {
		ang := float64(i) / float64(count) * 2 * math.Pi
		p := center.add(u.scale(math.Cos(ang) * ringR)).add(v.scale(math.Sin(ang) * ringR))
		m.addSphere(p, rivetR, rivetR, rivetR, 4, 6)
	}
}

type mdblParts struct {
	hull   *mdblSubmesh
	brass  *mdblSubmesh
	glass  *mdblSubmesh
	frame  *mdblSubmesh
	tanks  *mdblSubmesh
	hose   *mdblSubmesh
	light  *mdblSubmesh
	seabed *mdblSubmesh
}

func mdblNewParts() *mdblParts {
	return &mdblParts{
		hull:   &mdblSubmesh{},
		brass:  &mdblSubmesh{},
		glass:  &mdblSubmesh{},
		frame:  &mdblSubmesh{},
		tanks:  &mdblSubmesh{},
		hose:   &mdblSubmesh{},
		light:  &mdblSubmesh{},
		seabed: &mdblSubmesh{},
	}
}

func (p *mdblParts) all() []*mdblSubmesh {
	return []*mdblSubmesh{p.hull, p.brass, p.glass, p.frame, p.tanks, p.hose, p.light, p.seabed}
}

// mdblAddPorthole adds a bolted brass viewport porthole protruding along dir from hullCenter.
func mdblAddPorthole(parts *mdblParts, hullCenter, dir mdblVec3, hullR, portR float64, bolts int, cracked bool) {
	d := dir.norm()
	bossStart := hullCenter.add(d.scale(hullR * 0.86))
	bossEnd := hullCenter.add(d.scale(hullR + 0.09))
	parts.hull.addCylinder(bossStart, bossEnd, portR*1.16, portR*1.08, 18, false, true)

	bezelCenter := hullCenter.add(d.scale(hullR + 0.11))
	parts.brass.addTorus(bezelCenter, d, portR*0.98, portR*0.14, 20, 8)
	if bolts > 0 {
		parts.brass.addRivetRing(bezelCenter.add(d.scale(portR*0.10)), d, portR*1.02, portR*0.065, bolts)
	}

	glassCenter := hullCenter.add(d.scale(hullR + 0.08))
	if cracked {
		// Split cracked glass into two offset angled shards inside the rim.
		u, v, _ := mdblBasis(d)
		parts.glass.addBox(glassCenter.add(u.scale(portR*0.26)).add(v.scale(portR*0.12)),
			mdblV(portR*0.95, portR*0.65, 0.04), 0.18, -0.14, 0.35)
		parts.glass.addBox(glassCenter.add(u.scale(-portR*0.24)).add(v.scale(-portR*0.18)),
			mdblV(portR*0.85, portR*0.55, 0.04), -0.22, 0.19, -0.42)
	} else {
		parts.glass.addCylinder(
			glassCenter.sub(d.scale(0.03)),
			glassCenter.add(d.scale(0.04)),
			portR*0.86, portR*0.82, 18, false, true,
		)
		// Subtle convex dome lens bulge.
		parts.glass.addSphere(glassCenter.add(d.scale(0.01)), portR*0.78, portR*0.78, portR*0.78, 8, 16)
	}
}

// mdblAddHatch adds a heavy dogged circular entry hatch with wheel and hinge bar.
func mdblAddHatch(parts *mdblParts, hullCenter, dir mdblVec3, hullR, hatchR float64) {
	d := dir.norm()
	u, v, _ := mdblBasis(d)
	collarStart := hullCenter.add(d.scale(hullR * 0.85))
	collarEnd := hullCenter.add(d.scale(hullR + 0.12))
	parts.hull.addCylinder(collarStart, collarEnd, hatchR*1.12, hatchR*1.06, 20, false, true)
	parts.brass.addTorus(collarEnd, d, hatchR*1.02, 0.045, 20, 8)
	parts.brass.addRivetRing(collarEnd.add(d.scale(0.03)), d, hatchR*0.94, 0.022, 12)

	// Dogging wheel hub and 4 spokes.
	wheelCenter := collarEnd.add(d.scale(0.11))
	parts.brass.addCylinder(collarEnd, wheelCenter, 0.045, 0.038, 12, false, true)
	parts.brass.addTorus(wheelCenter, d, hatchR*0.44, 0.024, 16, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		spokeDir := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
		parts.brass.addCylinder(wheelCenter, wheelCenter.add(spokeDir.scale(hatchR*0.44)), 0.018, 0.018, 8, false, false)
	}

	// Side hinge knuckle.
	hingeBase := collarEnd.add(u.scale(hatchR * 1.08))
	parts.frame.addCylinder(hingeBase.sub(v.scale(hatchR*0.38)), hingeBase.add(v.scale(hatchR*0.38)), 0.042, 0.042, 10, true, true)
}

// mdblAddFloodlight adds a marine dive floodlight on an angled bracket.
func mdblAddFloodlight(parts *mdblParts, mountPos, aimDir mdblVec3, lit bool) {
	d := aimDir.norm()
	// Mounting stem.
	parts.frame.addCylinder(mountPos.sub(mdblV(0, 0.12, 0)), mountPos, 0.025, 0.025, 8, true, true)
	// Housing can.
	canBack := mountPos.sub(d.scale(0.10))
	canFront := mountPos.add(d.scale(0.09))
	parts.hose.addCylinder(canBack, canFront, 0.072, 0.098, 14, true, true)
	parts.brass.addTorus(canFront, d, 0.098, 0.014, 14, 6)
	// Emissive or dark lens face.
	lensEnd := canFront.add(d.scale(0.022))
	if lit {
		parts.light.addCylinder(canFront, lensEnd, 0.084, 0.080, 14, false, true)
	} else {
		parts.glass.addCylinder(canFront, lensEnd, 0.084, 0.080, 14, false, true)
	}
}

// mdblAddLiftingEye adds a heavy forged top lifting bail/shackle.
func mdblAddLiftingEye(parts *mdblParts, topCenter mdblVec3, scale float64) {
	parts.brass.addCylinder(topCenter.sub(mdblV(0, 0.06*scale, 0)), topCenter.add(mdblV(0, 0.10*scale, 0)), 0.22*scale, 0.16*scale, 16, true, true)
	parts.frame.addTorus(topCenter.add(mdblV(0, 0.24*scale, 0)), mdblV(0, 0, 1), 0.15*scale, 0.042*scale, 18, 8)
}

// mdblAddUmbilicalCoil adds a coiled umbilical hose bundle on the upper deck or flank.
func mdblAddUmbilicalCoil(parts *mdblParts, center, axis mdblVec3, coilR float64, turns int) {
	_, _, w := mdblBasis(axis)
	tubeR := 0.032
	for i := 0; i < turns; i++ {
		off := w.scale(float64(i) * tubeR * 1.75)
		parts.hose.addTorus(center.add(off), w, coilR, tubeR, 20, 8)
	}
	parts.brass.addCylinder(center.sub(w.scale(0.05)), center.add(w.scale(float64(turns)*tubeR*1.75+0.04)), 0.055, 0.055, 10, true, true)
}

// mdblAddGasTankRack adds an external bank of vertical O2/helium gas cylinders with brass manifold.
func mdblAddGasTankRack(parts *mdblParts, center mdblVec3, radius, baseY, tankH float64, count int, startAng, endAng float64) {
	if count < 1 {
		return
	}
	tankR := 0.105
	var manifoldPts []mdblVec3
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		ang := startAng + (endAng-startAng)*t
		tx := center.x + math.Cos(ang)*radius
		tz := center.z + math.Sin(ang)*radius
		pBot := mdblV(tx, baseY, tz)
		pTop := mdblV(tx, baseY+tankH, tz)
		parts.tanks.addCylinder(pBot, pTop, tankR, tankR, 14, true, true)
		parts.tanks.addSphere(pTop, tankR, tankR*0.85, tankR, 6, 12)
		// Valve neck and brass handwheel.
		valveTop := pTop.add(mdblV(0, tankR*0.85+0.09, 0))
		parts.brass.addCylinder(pTop.add(mdblV(0, tankR*0.7, 0)), valveTop, 0.032, 0.026, 8, false, true)
		parts.brass.addTorus(valveTop, mdblV(0, 1, 0), 0.048, 0.012, 10, 6)
		// Retention straps.
		parts.frame.addTorus(mdblV(tx, baseY+tankH*0.25, tz), mdblV(0, 1, 0), tankR+0.014, 0.015, 14, 6)
		parts.frame.addTorus(mdblV(tx, baseY+tankH*0.75, tz), mdblV(0, 1, 0), tankR+0.014, 0.015, 14, 6)
		manifoldPts = append(manifoldPts, valveTop.sub(mdblV(0, 0.02, 0)))
	}
	// Connect manifold pipe and lower rack rail.
	for i := 0; i < len(manifoldPts)-1; i++ {
		parts.brass.addCylinder(manifoldPts[i], manifoldPts[i+1], 0.018, 0.018, 8, true, true)
		b0 := mdblV(manifoldPts[i].x, baseY-0.02, manifoldPts[i].z)
		b1 := mdblV(manifoldPts[i+1].x, baseY-0.02, manifoldPts[i+1].z)
		parts.frame.addCylinder(b0, b1, 0.032, 0.032, 8, true, true)
	}
}

// mdblAddBumperCage adds a protective tubular steel bumper skid & cage around a diving bell.
func mdblAddBumperCage(parts *mdblParts, center mdblVec3, halfW, halfD, yBot, yTop float64, octagonal bool) {
	tubeR := 0.042
	// Bottom twin sled skids along Z.
	for _, sx := range []float64{-halfW, halfW} {
		parts.frame.addCylinder(
			mdblV(center.x+sx, yBot+tubeR, center.z-halfD-0.18),
			mdblV(center.x+sx, yBot+tubeR, center.z+halfD+0.18),
			tubeR*1.25, tubeR*1.25, 10, true, true,
		)
	}
	// Cross ties on sled.
	for _, sz := range []float64{-halfD, 0, halfD} {
		parts.frame.addCylinder(
			mdblV(center.x-halfW, yBot+tubeR, center.z+sz),
			mdblV(center.x+halfW, yBot+tubeR, center.z+sz),
			tubeR, tubeR, 10, true, true,
		)
	}

	// Corner posts.
	var posts [][2]float64
	if octagonal {
		r := math.Max(halfW, halfD)
		for i := 0; i < 8; i++ {
			ang := float64(i)*math.Pi*0.25 + math.Pi*0.125
			posts = append(posts, [2]float64{math.Cos(ang) * r, math.Sin(ang) * r})
		}
	} else {
		posts = [][2]float64{
			{-halfW, -halfD},
			{halfW, -halfD},
			{halfW, halfD},
			{-halfW, halfD},
		}
	}

	for i, pt := range posts {
		p0 := mdblV(center.x+pt[0], yBot+tubeR, center.z+pt[1])
		p1 := mdblV(center.x+pt[0], yTop, center.z+pt[1])
		parts.frame.addCylinder(p0, p1, tubeR, tubeR, 10, true, true)

		next := posts[(i+1)%len(posts)]
		n0 := mdblV(center.x+next[0], yBot+tubeR, center.z+next[1])
		n1 := mdblV(center.x+next[0], yTop, center.z+next[1])
		// Top ring rail.
		parts.frame.addCylinder(p1, n1, tubeR*0.95, tubeR*0.95, 10, true, true)
		// Mid bumper rail (skip front opening for viewport visibility when 4-post).
		if octagonal || i != 2 {
			ym := (yBot + yTop) * 0.52
			parts.frame.addCylinder(
				mdblV(center.x+pt[0], ym, center.z+pt[1]),
				mdblV(center.x+next[0], ym, center.z+next[1]),
				tubeR*0.85, tubeR*0.85, 8, true, true,
			)
		}
		// Bottom perimeter tie.
		parts.frame.addCylinder(p0, n0, tubeR*0.95, tubeR*0.95, 8, true, true)
	}
}

// mdblBuildBathysphere builds the classic riveted spherical deep-sea bathysphere.
func mdblBuildBathysphere(opts mdblOptions, parts *mdblParts) {
	center := mdblV(0, 1.48, 0)
	hullR := 1.05

	// Main riveted cast-steel pressure sphere.
	parts.hull.addSphere(center, hullR, hullR, hullR, 20, 28)
	// Equatorial riveted flange seam.
	parts.hull.addTorus(center, mdblV(0, 1, 0), hullR+0.02, 0.055, 28, 8)
	parts.brass.addRivetRing(center.add(mdblV(0, 0.05, 0)), mdblV(0, 1, 0), hullR+0.03, 0.024, 24)
	parts.brass.addRivetRing(center.sub(mdblV(0, 0.05, 0)), mdblV(0, 1, 0), hullR+0.03, 0.024, 24)

	// 3 bolted brass circular viewport portholes (front, front-left, front-right).
	mdblAddPorthole(parts, center, mdblV(0, 0.05, 1), hullR, 0.30, 10, false)
	mdblAddPorthole(parts, center, mdblV(-0.68, 0.08, 0.73), hullR, 0.24, 8, false)
	mdblAddPorthole(parts, center, mdblV(0.68, 0.08, 0.73), hullR, 0.24, 8, false)

	// Heavy rear dogged entry hatch.
	mdblAddHatch(parts, center, mdblV(0, 0.02, -1), hullR, 0.44)

	// Top lifting eye and umbilical coil.
	mdblAddLiftingEye(parts, center.add(mdblV(0, hullR, 0)), 1.0)
	mdblAddUmbilicalCoil(parts, center.add(mdblV(-0.42, hullR*0.86, -0.25)), mdblV(-0.25, 0.94, -0.15), 0.22, 3)

	// Twin exterior dive floodlights flanking upper front viewport.
	mdblAddFloodlight(parts, center.add(mdblV(-0.46, 0.72, 0.82)), mdblV(-0.15, -0.18, 1.0), opts.lit)
	mdblAddFloodlight(parts, center.add(mdblV(0.46, 0.72, 0.82)), mdblV(0.15, -0.18, 1.0), opts.lit)

	// Bottom ballast weight box & cradle saddle.
	parts.frame.addBox(mdblV(0, 0.28, 0), mdblV(1.15, 0.32, 1.25), 0, 0, 0)
	parts.hull.addCylinder(mdblV(0, 0.42, 0), mdblV(0, 0.62, 0), 0.62, 0.78, 18, true, false)

	if opts.cage {
		mdblAddBumperCage(parts, mdblV(0, 0, 0), 1.24, 1.24, 0.0, 2.48, false)
	}
	if opts.tanks {
		mdblAddGasTankRack(parts, center, hullR+0.24, 0.62, 1.12, 4, math.Pi*0.72, math.Pi*1.28)
		mdblAddGasTankRack(parts, center, hullR+0.24, 0.62, 1.12, 4, -math.Pi*0.28, math.Pi*0.28)
	}
}

// mdblBuildSaturation builds a modern commercial offshore saturation diving bell.
func mdblBuildSaturation(opts mdblOptions, parts *mdblParts) {
	// Vertical pressure vessel: bottom hemisphere + cylindrical barrel + top hemisphere.
	r := 0.90
	yBotSphere := 1.18
	yTopSphere := 2.12

	// Bottom mating trunk and heavy flange collar.
	parts.frame.addCylinder(mdblV(0, 0.04, 0), mdblV(0, 0.52, 0), 0.56, 0.48, 20, true, true)
	parts.brass.addTorus(mdblV(0, 0.14, 0), mdblV(0, 1, 0), 0.58, 0.045, 20, 8)
	parts.brass.addRivetRing(mdblV(0, 0.18, 0), mdblV(0, 1, 0), 0.58, 0.022, 16)

	// Main pressure hull (high-vis yellow by default).
	parts.hull.addSphere(mdblV(0, yBotSphere, 0), r, r*0.78, r, 16, 26)
	parts.hull.addCylinder(mdblV(0, yBotSphere, 0), mdblV(0, yTopSphere, 0), r, r, 26, false, false)
	parts.hull.addSphere(mdblV(0, yTopSphere, 0), r, r*0.78, r, 16, 26)

	// Ribbed black/steel hull bumper rings.
	parts.frame.addTorus(mdblV(0, yBotSphere+0.05, 0), mdblV(0, 1, 0), r+0.03, 0.042, 26, 8)
	parts.frame.addTorus(mdblV(0, yTopSphere-0.05, 0), mdblV(0, 1, 0), r+0.03, 0.042, 26, 8)

	// 4 observation viewports around the middle/lower hull.
	midCenter := mdblV(0, (yBotSphere+yTopSphere)*0.5, 0)
	mdblAddPorthole(parts, midCenter, mdblV(0, 0, 1), r, 0.24, 8, false)
	mdblAddPorthole(parts, midCenter, mdblV(0.82, -0.15, 0.55), r, 0.20, 8, false)
	mdblAddPorthole(parts, midCenter, mdblV(-0.82, -0.15, 0.55), r, 0.20, 8, false)
	mdblAddPorthole(parts, mdblV(0, yBotSphere-0.12, 0), mdblV(0, -0.45, 0.89), r*0.92, 0.18, 8, false)

	// Side transfer hatch on rear-right.
	mdblAddHatch(parts, midCenter, mdblV(0, 0, -1), r, 0.38)

	// Top lifting padeye, strobe beacon & umbilical coil.
	topY := yTopSphere + r*0.78
	mdblAddLiftingEye(parts, mdblV(0, topY, 0), 1.1)
	mdblAddUmbilicalCoil(parts, mdblV(0.46, topY-0.12, -0.32), mdblV(0, 1, 0), 0.24, 4)

	// Twin exterior floodlights.
	mdblAddFloodlight(parts, mdblV(-0.55, yTopSphere+0.32, 0.88), mdblV(-0.1, -0.25, 1.0), opts.lit)
	mdblAddFloodlight(parts, mdblV(0.55, yTopSphere+0.32, 0.88), mdblV(0.1, -0.25, 1.0), opts.lit)

	if opts.tanks {
		// External bank of 8 vertical O2/helium gas cylinders flanking left and right rear.
		mdblAddGasTankRack(parts, mdblV(0, 0, 0), r+0.24, 0.56, 1.48, 4, math.Pi*0.62, math.Pi*0.96)
		mdblAddGasTankRack(parts, mdblV(0, 0, 0), r+0.24, 0.56, 1.48, 4, math.Pi*1.04, math.Pi*1.38)
	}
	if opts.cage {
		mdblAddBumperCage(parts, mdblV(0, 0, 0), 1.32, 1.32, 0.0, topY+0.12, true)
	}
}

// mdblBuildVictorian builds a classic tapered riveted copper-and-brass open-bottom bell.
func mdblBuildVictorian(opts mdblOptions, parts *mdblParts) {
	// Tapered riveted copper bell profile via lathe.
	profile := [][2]float64{
		{1.08, 0.12},
		{1.14, 0.16},
		{1.10, 0.34},
		{1.02, 0.82},
		{0.91, 1.38},
		{0.78, 1.88},
		{0.64, 2.22},
		{0.44, 2.42},
		{0.20, 2.52},
		{0.02, 2.55},
	}
	parts.hull.addLathe(mdblV(0, 0, 0), profile, 28)

	// Heavy bolted lead/iron ballast skirt & 6 standing footpads.
	parts.frame.addTorus(mdblV(0, 0.18, 0), mdblV(0, 1, 0), 1.12, 0.11, 28, 10)
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2 * math.Pi
		fx, fz := math.Cos(ang)*1.08, math.Sin(ang)*1.08
		parts.frame.addBox(mdblV(fx, 0.08, fz), mdblV(0.24, 0.16, 0.24), 0, -ang, 0)
	}

	// Interior warm lantern glow core (visible under open skirt when lit) & interior bench ring.
	parts.frame.addTorus(mdblV(0, 0.52, 0), mdblV(0, 1, 0), 0.84, 0.075, 20, 8)
	if opts.lit {
		parts.light.addSphere(mdblV(0, 1.92, 0), 0.22, 0.26, 0.22, 8, 12)
	}

	// 3 horizontal riveted brass reinforcement bands.
	bands := [3][2]float64{{0.58, 1.07}, {1.28, 0.94}, {1.92, 0.77}}
	for _, b := range bands {
		parts.brass.addTorus(mdblV(0, b[0], 0), mdblV(0, 1, 0), b[1], 0.036, 28, 8)
		parts.brass.addRivetRing(mdblV(0, b[0], 0), mdblV(0, 1, 0), b[1]+0.028, 0.020, 20)
	}

	// 6 circular bullseye viewing ports around the upper bell.
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + math.Pi/6.0
		dir := mdblV(math.Cos(ang), 0.14, math.Sin(ang))
		mdblAddPorthole(parts, mdblV(0, 1.56, 0), dir, 0.84, 0.17, 8, false)
	}

	// Cast-brass top crown finial, lifting shackle & 3 heavy draped suspension chains.
	mdblAddLiftingEye(parts, mdblV(0, 2.55, 0), 1.15)
	for i := 0; i < 3; i++ {
		ang := float64(i) / 3.0 * 2 * math.Pi
		lug := mdblV(math.Cos(ang)*0.96, 1.28, math.Sin(ang)*0.96)
		crown := mdblV(math.Cos(ang)*0.16, 2.74, math.Sin(ang)*0.16)
		parts.brass.addSphere(lug, 0.075, 0.075, 0.075, 6, 8)
		// Chain links from crown down to side lug.
		links := 10
		for k := 0; k <= links; k++ {
			t := float64(k) / float64(links)
			p := crown.scale(1 - t).add(lug.scale(t))
			// Slight catenary droop outward.
			sag := math.Sin(t*math.Pi) * 0.14
			p.x += math.Cos(ang) * sag
			p.z += math.Sin(ang) * sag
			p.y -= sag * 0.45
			axis := mdblV(-math.Sin(ang), 0, math.Cos(ang))
			if k%2 == 1 {
				axis = mdblV(math.Cos(ang), 0.3, math.Sin(ang))
			}
			parts.frame.addTorus(p, axis, 0.068, 0.020, 10, 6)
		}
	}

	// Air supply hose entering crown.
	mdblAddUmbilicalCoil(parts, mdblV(0.32, 2.42, -0.22), mdblV(0.3, 0.9, -0.2), 0.18, 3)

	if opts.tanks {
		mdblAddGasTankRack(parts, mdblV(0, 0, 0), 1.28, 0.24, 1.20, 4, math.Pi*0.75, math.Pi*1.25)
	}
	if opts.cage {
		mdblAddBumperCage(parts, mdblV(0, 0, 0), 1.36, 1.36, 0.0, 2.52, false)
	}
}

// mdblBuildArtDeco builds an ornate gilded brass-and-iron fluted Art-Deco bathysphere pod.
func mdblBuildArtDeco(opts mdblOptions, parts *mdblParts) {
	// Stepped circular Art-Deco pedestal base.
	baseProfile := [][2]float64{
		{1.16, 0.00},
		{1.16, 0.12},
		{1.02, 0.16},
		{1.02, 0.28},
		{0.86, 0.34},
		{0.82, 0.50},
	}
	parts.frame.addLathe(mdblV(0, 0, 0), baseProfile, 28)
	parts.brass.addTorus(mdblV(0, 0.14, 0), mdblV(0, 1, 0), 1.09, 0.032, 28, 8)
	parts.brass.addTorus(mdblV(0, 0.31, 0), mdblV(0, 1, 0), 0.94, 0.032, 28, 8)

	// Tall ovoid pressure pod hull.
	center := mdblV(0, 1.72, 0)
	parts.hull.addSphere(center, 1.00, 1.34, 1.00, 22, 32)

	// 8 ornate gilded brass Art-Deco vertical flutes/fins wrapping the ovoid hull.
	for i := 0; i < 8; i++ {
		ang := float64(i)/8.0*2*math.Pi + math.Pi/8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		steps := 10
		for s := 0; s < steps; s++ {
			t0 := -0.78 + 1.56*float64(s)/float64(steps)
			t1 := -0.78 + 1.56*float64(s+1)/float64(steps)
			r0 := math.Sqrt(math.Max(0.04, 1.0-t0*t0)) * 1.04
			r1 := math.Sqrt(math.Max(0.04, 1.0-t1*t1)) * 1.04
			p0 := mdblV(ca*r0, center.y+t0*1.34, sa*r0)
			p1 := mdblV(ca*r1, center.y+t1*1.34, sa*r1)
			parts.brass.addCylinder(p0, p1, 0.048, 0.048, 8, true, true)
		}
		// Stabilizer fin at base.
		finPos := mdblV(ca*1.04, 0.56, sa*1.04)
		parts.brass.addBox(finPos, mdblV(0.07, 0.58, 0.28), 0, -ang+math.Pi*0.5, 0)
	}

	// Stepped sunburst crown spire on top.
	spireProfile := [][2]float64{
		{0.58, 2.94},
		{0.58, 3.06},
		{0.42, 3.12},
		{0.42, 3.24},
		{0.26, 3.30},
		{0.18, 3.48},
		{0.04, 3.74},
	}
	parts.brass.addLathe(mdblV(0, 0, 0), spireProfile, 24)
	mdblAddLiftingEye(parts, mdblV(0, 3.68, 0), 0.72)

	// Large panoramic glowing front porthole dome with Art-Deco sunburst mullions.
	frontCenter := center.add(mdblV(0, 0.06, 0.88))
	parts.brass.addTorus(frontCenter, mdblV(0, 0, 1), 0.56, 0.068, 28, 10)
	parts.brass.addTorus(frontCenter.add(mdblV(0, 0, 0.05)), mdblV(0, 0, 1), 0.48, 0.028, 24, 8)
	parts.glass.addSphere(frontCenter.sub(mdblV(0, 0, 0.08)), 0.50, 0.50, 0.36, 12, 22)
	// Sunburst radial mullion bars across front dome.
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * math.Pi
		dx, dy := math.Cos(ang)*0.50, math.Sin(ang)*0.50
		parts.brass.addCylinder(
			frontCenter.add(mdblV(-dx, -dy, 0.24)),
			frontCenter.add(mdblV(dx, dy, 0.24)),
			0.018, 0.018, 8, true, true,
		)
	}

	// Side ornate portholes & rear gilded entry hatch.
	mdblAddPorthole(parts, center, mdblV(-1, 0.08, 0.12), 1.00, 0.24, 10, false)
	mdblAddPorthole(parts, center, mdblV(1, 0.08, 0.12), 1.00, 0.24, 10, false)
	mdblAddHatch(parts, center, mdblV(0, 0, -1), 1.00, 0.42)

	// Side sconce dive floodlights.
	mdblAddFloodlight(parts, center.add(mdblV(-0.76, 0.62, 0.68)), mdblV(-0.18, -0.14, 1.0), opts.lit)
	mdblAddFloodlight(parts, center.add(mdblV(0.76, 0.62, 0.68)), mdblV(0.18, -0.14, 1.0), opts.lit)
	mdblAddUmbilicalCoil(parts, center.add(mdblV(0, 1.24, -0.42)), mdblV(0, 0.85, -0.52), 0.20, 3)

	if opts.tanks {
		mdblAddGasTankRack(parts, center, 1.24, 0.68, 1.22, 4, math.Pi*0.72, math.Pi*1.28)
	}
	if opts.cage {
		mdblAddBumperCage(parts, mdblV(0, 0, 0), 1.32, 1.32, 0.0, 2.95, true)
	}
}

// mdblBuildWrecked builds a corroded barnacle-covered sunken diving bell tilted on seabed rocks.
func mdblBuildWrecked(opts mdblOptions, rng *mdblRNG, parts *mdblParts) {
	// Build bell into temporary parts so we can tilt it before adding seabed rocks.
	bellParts := mdblNewParts()
	center := mdblV(0, 1.28, 0)
	hullR := 1.02

	bellParts.hull.addSphere(center, hullR, hullR, hullR, 18, 24)
	bellParts.hull.addTorus(center, mdblV(0, 1, 0), hullR+0.02, 0.052, 24, 8)
	bellParts.brass.addRivetRing(center.add(mdblV(0, 0.04, 0)), mdblV(0, 1, 0), hullR+0.03, 0.024, 20)

	// Cracked front viewport & intact/cracked side portholes.
	mdblAddPorthole(bellParts, center, mdblV(0, 0.05, 1), hullR, 0.30, 10, true)
	mdblAddPorthole(bellParts, center, mdblV(-0.75, 0.10, 0.66), hullR, 0.22, 8, false)
	mdblAddPorthole(bellParts, center, mdblV(0.75, 0.10, 0.66), hullR, 0.22, 8, true)
	mdblAddHatch(bellParts, center, mdblV(0, 0.04, -1), hullR, 0.42)
	mdblAddLiftingEye(bellParts, center.add(mdblV(0, hullR, 0)), 0.95)
	mdblAddFloodlight(bellParts, center.add(mdblV(-0.48, 0.70, 0.78)), mdblV(-0.22, -0.35, 0.90), opts.lit)

	// Bent/broken bumper frame if cage enabled.
	if opts.cage {
		mdblAddBumperCage(bellParts, mdblV(0, 0, 0), 1.18, 1.18, 0.18, 2.24, false)
	}
	if opts.tanks {
		mdblAddGasTankRack(bellParts, center, hullR+0.22, 0.48, 1.05, 3, math.Pi*0.78, math.Pi*1.22)
	}

	// Barnacle encrustations scattered on the hull.
	for i := 0; i < 36; i++ {
		theta := rng.rangeF(0, 2*math.Pi)
		phi := rng.rangeF(0.45*math.Pi, 0.92*math.Pi)
		nx := math.Sin(phi) * math.Cos(theta)
		ny := math.Cos(phi)
		nz := math.Sin(phi) * math.Sin(theta)
		p := center.add(mdblV(nx, ny, nz).scale(hullR * 0.99))
		br := rng.rangeF(0.035, 0.095)
		bellParts.seabed.addSphere(p, br, br*0.75, br, 4, 6)
	}

	// Tilt the sunken bell deterministically based on seed.
	tiltX := rng.rangeF(0.22, 0.38)
	tiltZ := rng.rangeF(-0.36, -0.18)
	if rng.float64() > 0.5 {
		tiltZ = -tiltZ
	}
	mdblRotateSubmeshes(bellParts.all(), center, tiltX, rng.rangeF(-0.3, 0.3), tiltZ)
	mdblMergeParts(parts, bellParts)

	// Seabed rock bed & scattered boulders underneath.
	parts.seabed.addCylinder(mdblV(0, 0.0, 0), mdblV(0, 0.28, 0), 1.75, 1.52, 16, true, true)
	for i := 0; i < 12; i++ {
		ang := float64(i)/12.0*2*math.Pi + rng.rangeF(-0.2, 0.2)
		dist := rng.rangeF(0.85, 1.62)
		rx := rng.rangeF(0.24, 0.54)
		ry := rng.rangeF(0.16, 0.38)
		rz := rng.rangeF(0.22, 0.48)
		parts.seabed.addSphere(mdblV(math.Cos(ang)*dist, ry*0.65, math.Sin(ang)*dist), rx, ry, rz, 5, 7)
	}

	// Snapped umbilical hose draped across the seabed.
	prev := mdblV(0.55, 1.05, 0.42)
	for i := 1; i <= 7; i++ {
		t := float64(i) / 7.0
		cur := mdblV(
			0.55+t*1.15+math.Sin(t*4.0)*0.18,
			math.Max(0.10, 1.05*(1-t)*(1-t)+0.08),
			0.42+t*0.65+math.Cos(t*3.0)*0.14,
		)
		parts.hose.addCylinder(prev, cur, 0.036, 0.036, 8, true, true)
		prev = cur
	}
}

// mdblBuildGantry builds a diving bell suspended inside a steel deck A-frame launch-and-recovery cradle.
func mdblBuildGantry(opts mdblOptions, parts *mdblParts) {
	// Heavy deck baseplate sled and anchor rails.
	deckY := 0.14
	parts.frame.addBox(mdblV(-1.72, deckY*0.5, 0), mdblV(0.46, deckY, 2.70), 0, 0, 0)
	parts.frame.addBox(mdblV(1.72, deckY*0.5, 0), mdblV(0.46, deckY, 2.70), 0, 0, 0)
	parts.frame.addBox(mdblV(0, deckY*0.5, -1.16), mdblV(3.80, deckY, 0.34), 0, 0, 0)
	parts.frame.addBox(mdblV(0, deckY*0.5, 1.16), mdblV(3.80, deckY, 0.34), 0, 0, 0)

	// Twin steel A-frame legs (left and right) rising to crossbeam at y = 4.25m.
	topY := 4.25
	legR := 0.095
	for _, sx := range []float64{-1.68, 1.68} {
		topPt := mdblV(sx*0.86, topY, 0)
		frontFoot := mdblV(sx, deckY, 1.12)
		rearFoot := mdblV(sx, deckY, -1.12)
		parts.frame.addCylinder(frontFoot, topPt, legR, legR*0.88, 12, true, true)
		parts.frame.addCylinder(rearFoot, topPt, legR, legR*0.88, 12, true, true)
		// Horizontal mid-brace between front & rear A-frame legs.
		midF := frontFoot.scale(0.55).add(topPt.scale(0.45))
		midR := rearFoot.scale(0.55).add(topPt.scale(0.45))
		parts.frame.addCylinder(midF, midR, legR*0.68, legR*0.68, 10, true, true)
	}

	// Upper A-frame crossbeam, central sheave pulley & hydraulic winch drum.
	parts.frame.addCylinder(mdblV(-1.58, topY, 0), mdblV(1.58, topY, 0), 0.12, 0.12, 14, true, true)
	// Winch drum mounted on top-left beam.
	parts.brass.addCylinder(mdblV(-0.98, topY+0.24, 0), mdblV(-0.42, topY+0.24, 0), 0.20, 0.20, 16, true, true)
	parts.hose.addCylinder(mdblV(-0.92, topY+0.24, 0), mdblV(-0.48, topY+0.24, 0), 0.23, 0.23, 16, false, false)
	// Central pulley sheave & hoist cable down to bell lifting eye.
	parts.brass.addTorus(mdblV(0, topY-0.12, 0), mdblV(1, 0, 0), 0.18, 0.045, 16, 8)
	parts.frame.addCylinder(mdblV(0, topY-0.12, 0), mdblV(0, 3.12, 0), 0.028, 0.028, 8, true, true)

	// Side umbilical cable reel on rear right deck.
	mdblAddUmbilicalCoil(parts, mdblV(1.42, 0.66, -0.78), mdblV(1, 0, 0), 0.34, 4)

	// Suspended diving bell hanging cleanly above the deck at center y = 1.98m.
	bellCenter := mdblV(0, 1.98, 0)
	hullR := 0.88
	parts.hull.addSphere(bellCenter, hullR, hullR*1.06, hullR, 18, 26)
	parts.hull.addTorus(bellCenter, mdblV(0, 1, 0), hullR+0.02, 0.045, 24, 8)
	parts.brass.addRivetRing(bellCenter.add(mdblV(0, 0.04, 0)), mdblV(0, 1, 0), hullR+0.03, 0.022, 20)

	mdblAddPorthole(parts, bellCenter, mdblV(0, 0.02, 1), hullR, 0.26, 8, false)
	mdblAddPorthole(parts, bellCenter, mdblV(-0.74, 0.04, 0.67), hullR, 0.20, 8, false)
	mdblAddPorthole(parts, bellCenter, mdblV(0.74, 0.04, 0.67), hullR, 0.20, 8, false)
	mdblAddHatch(parts, bellCenter, mdblV(0, 0, -1), hullR, 0.38)
	mdblAddLiftingEye(parts, bellCenter.add(mdblV(0, hullR*1.06, 0)), 0.92)
	mdblAddFloodlight(parts, bellCenter.add(mdblV(-0.42, 0.64, 0.70)), mdblV(-0.12, -0.20, 1.0), opts.lit)
	mdblAddFloodlight(parts, bellCenter.add(mdblV(0.42, 0.64, 0.70)), mdblV(0.12, -0.20, 1.0), opts.lit)

	// Bottom mating collar on suspended bell.
	parts.frame.addCylinder(mdblV(0, 0.86, 0), mdblV(0, 1.12, 0), 0.44, 0.50, 18, true, true)

	if opts.cage {
		mdblAddBumperCage(parts, mdblV(0, 0, 0), 1.08, 1.08, 0.82, 2.86, false)
	}
	if opts.tanks {
		mdblAddGasTankRack(parts, bellCenter, hullR+0.20, 1.24, 1.10, 4, math.Pi*0.72, math.Pi*1.28)
	}
}

func mdblRotateSubmeshes(subs []*mdblSubmesh, pivot mdblVec3, rx, ry, rz float64) {
	for _, s := range subs {
		for i := range s.positions {
			p := mdblV(float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z))
			rp := mdblRotateEuler(p.sub(pivot), rx, ry, rz).add(pivot)
			s.positions[i] = math3d.Vec3{X: float32(rp.x), Y: float32(rp.y), Z: float32(rp.z)}

			n := mdblV(float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z))
			rn := mdblRotateEuler(n, rx, ry, rz).norm()
			s.normals[i] = math3d.Vec3{X: float32(rn.x), Y: float32(rn.y), Z: float32(rn.z)}
		}
	}
}

func mdblMergeSubmesh(dst, src *mdblSubmesh) {
	if len(src.positions) == 0 {
		return
	}
	base := uint32(len(dst.positions))
	dst.positions = append(dst.positions, src.positions...)
	dst.normals = append(dst.normals, src.normals...)
	dst.uvs = append(dst.uvs, src.uvs...)
	for _, idx := range src.indices {
		dst.indices = append(dst.indices, base+idx)
	}
}

func mdblMergeParts(dst, src *mdblParts) {
	mdblMergeSubmesh(dst.hull, src.hull)
	mdblMergeSubmesh(dst.brass, src.brass)
	mdblMergeSubmesh(dst.glass, src.glass)
	mdblMergeSubmesh(dst.frame, src.frame)
	mdblMergeSubmesh(dst.tanks, src.tanks)
	mdblMergeSubmesh(dst.hose, src.hose)
	mdblMergeSubmesh(dst.light, src.light)
	mdblMergeSubmesh(dst.seabed, src.seabed)
}

// mdblGroundAndScale shifts all vertices so minY == 0 and scales uniformly by scale.
func mdblGroundAndScale(subs []*mdblSubmesh, scale float64) ([3]float64, [3]float64) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return [3]float64{}, [3]float64{}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range subs {
		for i := range s.positions {
			x := float64(s.positions[i].X) * scale
			y := (float64(s.positions[i].Y) - minY) * scale
			z := float64(s.positions[i].Z) * scale
			if math.Abs(y) < 1e-7 {
				y = 0
			}
			s.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}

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
	return mdblCleanVec3(bMin), mdblCleanVec3(bMax)
}

func mdblCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mdblMaterialsFor(opts mdblOptions) (
	hull, brass, glass, frame, tanks, hose, light, seabed scenemodel.Material,
) {
	switch opts.finish {
	case "yellow":
		hull = scenemodel.Material{
			Name:        "bell_hull",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.89, Y: 0.66, Z: 0.12, W: 1},
			Metallic:    0.22,
			Roughness:   0.36,
		}
	case "copper":
		hull = scenemodel.Material{
			Name:        "bell_hull",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.72, Y: 0.42, Z: 0.23, W: 1},
			Metallic:    0.86,
			Roughness:   0.32,
		}
	case "artdeco":
		hull = scenemodel.Material{
			Name:        "bell_hull",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.17, Y: 0.21, Z: 0.24, W: 1},
			Metallic:    0.72,
			Roughness:   0.34,
		}
	case "rusted":
		hull = scenemodel.Material{
			Name:        "bell_hull",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.16, W: 1},
			Metallic:    0.38,
			Roughness:   0.84,
		}
	default: // iron
		hull = scenemodel.Material{
			Name:        "bell_hull",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.29, W: 1},
			Metallic:    0.78,
			Roughness:   0.46,
		}
	}

	if opts.finish == "rusted" {
		brass = scenemodel.Material{
			Name:      "bell_brass",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.47, Z: 0.36, W: 1},
			Metallic:  0.46,
			Roughness: 0.68,
		}
		frame = scenemodel.Material{
			Name:        "bell_frame",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.24, Y: 0.18, Z: 0.15, W: 1},
			Metallic:    0.42,
			Roughness:   0.80,
		}
		tanks = scenemodel.Material{
			Name:      "bell_tanks",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.34, Z: 0.29, W: 1},
			Metallic:  0.34,
			Roughness: 0.76,
		}
	} else {
		brass = scenemodel.Material{
			Name:      "bell_brass",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.61, Z: 0.27, W: 1},
			Metallic:  0.88,
			Roughness: 0.28,
		}
		frame = scenemodel.Material{
			Name:        "bell_frame",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.20, W: 1},
			Metallic:    0.75,
			Roughness:   0.52,
		}
		tanks = scenemodel.Material{
			Name:      "bell_tanks",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.49, Z: 0.48, W: 1},
			Metallic:  0.45,
			Roughness: 0.34,
		}
	}

	if opts.lit {
		switch opts.preset {
		case "artdeco":
			glass = scenemodel.Material{
				Name:      "bell_glass",
				BaseColor: math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.60, W: 1},
				Emissive:  math3d.Vec3{X: 1.55, Y: 1.20, Z: 0.52},
				Metallic:  0.04,
				Roughness: 0.12,
			}
		case "wrecked":
			glass = scenemodel.Material{
				Name:      "bell_glass",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.48, Z: 0.24, W: 1},
				Emissive:  math3d.Vec3{X: 0.45, Y: 0.24, Z: 0.08},
				Metallic:  0.04,
				Roughness: 0.24,
			}
		default:
			glass = scenemodel.Material{
				Name:      "bell_glass",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.42, W: 1},
				Emissive:  math3d.Vec3{X: 1.40, Y: 0.92, Z: 0.34},
				Metallic:  0.05,
				Roughness: 0.12,
			}
		}
	} else {
		glass = scenemodel.Material{
			Name:      "bell_glass",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.29, Z: 0.37, W: 1},
			Metallic:  0.05,
			Roughness: 0.14,
		}
	}

	hose = scenemodel.Material{
		Name:      "bell_hose",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1},
		Metallic:  0.10,
		Roughness: 0.74,
	}

	light = scenemodel.Material{
		Name:      "bell_light",
		BaseColor: math3d.Vec4{X: 1.00, Y: 0.96, Z: 0.86, W: 1},
		Emissive:  math3d.Vec3{X: 2.20, Y: 2.00, Z: 1.55},
		Metallic:  0.02,
		Roughness: 0.10,
	}

	seabed = scenemodel.Material{
		Name:      "bell_seabed",
		BaseColor: math3d.Vec4{X: 0.31, Y: 0.32, Z: 0.28, W: 1},
		Metallic:  0.02,
		Roughness: 0.90,
	}

	return hull, brass, glass, frame, tanks, hose, light, seabed
}

func mdblBuild(opts mdblOptions) (*scenemodel.Built, mdblBellResult, error) {
	parts := mdblNewParts()
	rng := mdblNewRNG(opts.seed)

	switch opts.preset {
	case "bathysphere":
		mdblBuildBathysphere(opts, parts)
	case "saturation":
		mdblBuildSaturation(opts, parts)
	case "victorian":
		mdblBuildVictorian(opts, parts)
	case "artdeco":
		mdblBuildArtDeco(opts, parts)
	case "wrecked":
		mdblBuildWrecked(opts, rng, parts)
	case "gantry":
		mdblBuildGantry(opts, parts)
	default:
		return nil, mdblBellResult{}, fmt.Errorf("gen mesh divingbell: unknown style %q", opts.preset)
	}

	bMin, bMax := mdblGroundAndScale(parts.all(), opts.scale)

	hullMat, brassMat, glassMat, frameMat, tanksMat, hoseMat, lightMat, seabedMat := mdblMaterialsFor(opts)
	slotDefs := []struct {
		sub *mdblSubmesh
		mat scenemodel.Material
	}{
		{parts.hull, hullMat},
		{parts.brass, brassMat},
		{parts.glass, glassMat},
		{parts.frame, frameMat},
		{parts.tanks, tanksMat},
		{parts.hose, hoseMat},
		{parts.light, lightMat},
		{parts.seabed, seabedMat},
	}

	sceneParts := make([]scenemodel.Part, 0, len(slotDefs))
	matNames := make([]string, 0, len(slotDefs))
	totalVerts := 0
	totalTris := 0
	for _, sd := range slotDefs {
		if len(sd.sub.positions) == 0 || len(sd.sub.indices) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sd.sub.positions,
				Normals:   sd.sub.normals,
				UVs:       sd.sub.uvs,
				Indices:   authorwinding.FaceOutward(sd.sub.positions, sd.sub.normals, sd.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sd.mat,
		})
		matNames = append(matNames, sd.mat.Name)
		totalVerts += len(sceneParts[len(sceneParts)-1].Mesh.Positions)
		totalTris += len(sceneParts[len(sceneParts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("diving_bell")
	if err := root.AddChild(node); err != nil {
		return nil, mdblBellResult{}, fmt.Errorf("gen mesh divingbell: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"diving_bell": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "diving_bell",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	rep := mdblBellResult{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Lit:       opts.lit,
		Tanks:     opts.tanks,
		Cage:      opts.cage,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(sceneParts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}
