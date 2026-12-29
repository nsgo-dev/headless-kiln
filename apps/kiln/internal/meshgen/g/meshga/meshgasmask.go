package meshga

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
	mgsmDefaultPreset  = "tactical"
	mgsmDefaultScale   = 1.0
	mgsmDefaultFilters = 2
	mgsmDefaultTint    = "smoke"
	mgsmDefaultSeed    = int64(1)
	mgsmMaxScale       = 100.0
)

var MeshgasmaskCommand = &clikit.Command{
	Name:    "meshgasmask",
	Summary: "Generate procedural tactical, vintage GP-5, industrial, plague-doctor, sci-fi, and display-stand gas mask GLBs",
	Define:  mgsmDefine,
}

type mgsmOptions struct {
	Preset  string
	Scale   float64
	Filters int
	Hose    bool
	Tint    string
	Seed    int64
}

type mgsmReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Filters   int        `json:"filters"`
	Hose      bool       `json:"hose"`
	Tint      string     `json:"tint"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgsmResult struct {
	clikit.Result
	mgsmReport
}

func mgsmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		filters int
		hose    bool
		tint    string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgsmDefaultPreset, "gas mask `style`: tactical, vintage, industrial, plague, scifi, or stand")
	fs.Float64Var(&scale, "scale", mgsmDefaultScale, "uniform scale `factor` (> 0, <= 100)")
	fs.IntVar(&filters, "filters", mgsmDefaultFilters, "number of filter `canisters`: 1 or 2 (default 1 for vintage, 2 for others)")
	fs.BoolVar(&hose, "hose", false, "include corrugated breathing hose (default true for vintage, false for others)")
	fs.StringVar(&tint, "tint", mgsmDefaultTint, "eye lens `tint`: clear, amber, smoke, green, or cyber")
	fs.Int64Var(&seed, "seed", mgsmDefaultSeed, "deterministic PRNG `seed` for hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gasmask takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gasmask needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tactical", "vintage", "industrial", "plague", "scifi", "stand":
		default:
			return clikit.Usagef("-style must be tactical, vintage, industrial, plague, scifi, or stand, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > mgsmMaxScale {
			return clikit.Usagef("-scale must be finite and in (0, %.0f], got %v", mgsmMaxScale, scale)
		}

		filtersExplicit := false
		hoseExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "filters":
				filtersExplicit = true
			case "hose":
				hoseExplicit = true
			}
		})

		if !filtersExplicit && preset == "vintage" {
			filters = 1
		}
		if filters != 1 && filters != 2 {
			return clikit.Usagef("-filters must be 1 or 2, got %d", filters)
		}

		if !hoseExplicit && preset == "vintage" {
			hose = true
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		switch tint {
		case "clear", "amber", "smoke", "green", "cyber":
		default:
			return clikit.Usagef("-tint must be clear, amber, smoke, green, or cyber, got %q", tint)
		}

		opts := mgsmOptions{
			Preset:  preset,
			Scale:   scale,
			Filters: filters,
			Hose:    hose,
			Tint:    tint,
			Seed:    seed,
		}

		rep, err := mgsmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgsmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgasmask"},
			mgsmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, filters=%d, hose=%v, tint=%s, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Filters, rep.Hose, rep.Tint,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mgsmVec3 struct {
	x, y, z float64
}

func mgsmAdd(a, b mgsmVec3) mgsmVec3           { return mgsmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mgsmSub(a, b mgsmVec3) mgsmVec3           { return mgsmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mgsmScale(v mgsmVec3, s float64) mgsmVec3 { return mgsmVec3{v.x * s, v.y * s, v.z * s} }
func mgsmDot(a, b mgsmVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }
func mgsmCross(a, b mgsmVec3) mgsmVec3 {
	return mgsmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mgsmLen(v mgsmVec3) float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func mgsmNorm(v mgsmVec3) mgsmVec3 {
	l := mgsmLen(v)
	if l < 1e-12 {
		return mgsmVec3{0, 1, 0}
	}
	return mgsmVec3{v.x / l, v.y / l, v.z / l}
}

func mgsmBasis(dir mgsmVec3) (mgsmVec3, mgsmVec3, mgsmVec3) {
	w := mgsmNorm(dir)
	up := mgsmVec3{0, 1, 0}
	if math.Abs(mgsmDot(w, up)) > 0.96 {
		up = mgsmVec3{1, 0, 0}
	}
	u := mgsmNorm(mgsmCross(up, w))
	v := mgsmNorm(mgsmCross(w, u))
	return u, v, w
}

func mgsmRotEuler(v mgsmVec3, rx, ry, rz float64) mgsmVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mgsmVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mgsmVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mgsmVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

// mgsmRNG is a deterministic splitmix64-seeded PRNG.
type mgsmRNG struct {
	state uint64
}

func mgsmNewRNG(seed int64) *mgsmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgsmRNG{state: s}
}

func (r *mgsmRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgsmRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgsmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mgsmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgsmSubmesh) addVertex(p, n mgsmVec3, u, v float64) uint32 {
	n = mgsmNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgsmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgsmSubmesh) addQuad(a, b, c, d, n mgsmVec3, uScale, vScale float64) {
	va := m.addVertex(a, n, 0, 0)
	vb := m.addVertex(b, n, uScale, 0)
	vc := m.addVertex(c, n, uScale, vScale)
	vd := m.addVertex(d, n, 0, vScale)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

func (m *mgsmSubmesh) addBox(center, size, rot mgsmVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	xform := func(lx, ly, lz float64) mgsmVec3 {
		return mgsmAdd(center, mgsmRotEuler(mgsmVec3{lx, ly, lz}, rot.x, rot.y, rot.z))
	}
	nform := func(nx, ny, nz float64) mgsmVec3 {
		return mgsmNorm(mgsmRotEuler(mgsmVec3{nx, ny, nz}, rot.x, rot.y, rot.z))
	}
	// +Z front
	m.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), nform(0, 0, 1), 1, 1)
	// -Z back
	m.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), nform(0, 0, -1), 1, 1)
	// +X right
	m.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), nform(1, 0, 0), 1, 1)
	// -X left
	m.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), nform(-1, 0, 0), 1, 1)
	// +Y top
	m.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), nform(0, 1, 0), 1, 1)
	// -Y bottom
	m.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), nform(0, -1, 0), 1, 1)
}

func (m *mgsmSubmesh) addCylinder(p0, p1 mgsmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mgsmSub(p1, p0)
	length := mgsmLen(axis)
	if length < 1e-6 {
		return
	}
	u, v, w := mgsmBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgsmAdd(mgsmScale(u, ca), mgsmScale(v, sa))
		n := mgsmNorm(mgsmAdd(radial, mgsmScale(w, slope)))
		q0 := mgsmAdd(p0, mgsmScale(radial, r0))
		q1 := mgsmAdd(p1, mgsmScale(radial, r1))
		ring0[i] = m.addVertex(q0, n, t, 0)
		ring1[i] = m.addVertex(q1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mgsmScale(w, -1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mgsmAdd(mgsmScale(u, ca), mgsmScale(v, sa))
			capRing[i] = m.addVertex(mgsmAdd(p0, mgsmScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(c0, capRing[next], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mgsmAdd(mgsmScale(u, ca), mgsmScale(v, sa))
			capRing[i] = m.addVertex(mgsmAdd(p1, mgsmScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(c1, capRing[i], capRing[next])
		}
	}
}

func (m *mgsmSubmesh) addEllipsoid(center, radii, rot mgsmVec3, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			lx := radii.x * sp * ct
			ly := radii.y * cp
			lz := radii.z * sp * st
			// Ellipsoid outward normal is (x/rx^2, y/ry^2, z/rz^2).
			ln := mgsmVec3{
				sp * ct / math.Max(radii.x, 1e-5),
				cp / math.Max(radii.y, 1e-5),
				sp * st / math.Max(radii.z, 1e-5),
			}
			p := mgsmAdd(center, mgsmRotEuler(mgsmVec3{lx, ly, lz}, rot.x, rot.y, rot.z))
			n := mgsmNorm(mgsmRotEuler(ln, rot.x, rot.y, rot.z))
			grid[r][s] = m.addVertex(p, n, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				m.addTri(a, c, b)
			}
			if r < rings-1 {
				m.addTri(a, d, c)
			}
		}
	}
}

func (m *mgsmSubmesh) addTorus(center, axis mgsmVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	u, v, w := mgsmBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radial := mgsmAdd(mgsmScale(u, ca), mgsmScale(v, sa))
		ringCenter := mgsmAdd(center, mgsmScale(radial, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := mgsmNorm(mgsmAdd(mgsmScale(radial, cb), mgsmScale(w, sb)))
			p := mgsmAdd(ringCenter, mgsmScale(n, minorR))
			grid[i][j] = m.addVertex(p, n, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mgsmSubmesh) addTube(points []mgsmVec3, radii []float64, segs int, capEnds bool) {
	nPts := len(points)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 6 {
		segs = 6
	}

	// Parallel-transport frame along the polyline to avoid twist flips.
	tangents := make([]mgsmVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = mgsmNorm(mgsmSub(points[1], points[0]))
		case i == nPts-1:
			tangents[i] = mgsmNorm(mgsmSub(points[nPts-1], points[nPts-2]))
		default:
			tangents[i] = mgsmNorm(mgsmSub(points[i+1], points[i-1]))
		}
	}

	u0, v0, _ := mgsmBasis(tangents[0])
	us := make([]mgsmVec3, nPts)
	vs := make([]mgsmVec3, nPts)
	us[0], vs[0] = u0, v0
	for i := 1; i < nPts; i++ {
		// Project previous u onto plane orthogonal to tangents[i].
		t := tangents[i]
		proj := mgsmSub(us[i-1], mgsmScale(t, mgsmDot(us[i-1], t)))
		if mgsmLen(proj) < 1e-6 {
			us[i], vs[i], _ = mgsmBasis(t)
		} else {
			us[i] = mgsmNorm(proj)
			vs[i] = mgsmNorm(mgsmCross(t, us[i]))
		}
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		tv := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mgsmNorm(mgsmAdd(mgsmScale(us[i], ca), mgsmScale(vs[i], sa)))
			p := mgsmAdd(points[i], mgsmScale(n, radii[i]))
			rings[i][j] = m.addVertex(p, n, tu, tv)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capEnds {
		if radii[0] > 1e-6 {
			n0 := mgsmScale(tangents[0], -1)
			c0 := m.addVertex(points[0], n0, 0.5, 0.5)
			capRing := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				dir := mgsmAdd(mgsmScale(us[0], ca), mgsmScale(vs[0], sa))
				capRing[j] = m.addVertex(mgsmAdd(points[0], mgsmScale(dir, radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				m.addTri(c0, capRing[(j+1)%segs], capRing[j])
			}
		}
		last := nPts - 1
		if radii[last] > 1e-6 {
			n1 := tangents[last]
			c1 := m.addVertex(points[last], n1, 0.5, 0.5)
			capRing := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				dir := mgsmAdd(mgsmScale(us[last], ca), mgsmScale(vs[last], sa))
				capRing[j] = m.addVertex(mgsmAdd(points[last], mgsmScale(dir, radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				m.addTri(c1, capRing[j], capRing[(j+1)%segs])
			}
		}
	}
}

// addStrap sweeps a flat rectangular webbing strap along a 3D centerline.
func (m *mgsmSubmesh) addStrap(points []mgsmVec3, width, thickness float64) {
	nPts := len(points)
	if nPts < 2 {
		return
	}
	hw := width * 0.5
	ht := thickness * 0.5

	// Build 4-corner cross-section at each point oriented outward from origin.
	topL := make([]mgsmVec3, nPts)
	topR := make([]mgsmVec3, nPts)
	botL := make([]mgsmVec3, nPts)
	botR := make([]mgsmVec3, nPts)
	outN := make([]mgsmVec3, nPts)
	sideN := make([]mgsmVec3, nPts)

	for i := 0; i < nPts; i++ {
		var t mgsmVec3
		switch {
		case i == 0:
			t = mgsmNorm(mgsmSub(points[1], points[0]))
		case i == nPts-1:
			t = mgsmNorm(mgsmSub(points[nPts-1], points[nPts-2]))
		default:
			t = mgsmNorm(mgsmSub(points[i+1], points[i-1]))
		}
		radial := mgsmNorm(points[i])
		if math.Abs(mgsmDot(radial, t)) > 0.95 {
			radial = mgsmVec3{0, 1, 0}
		}
		side := mgsmNorm(mgsmCross(t, radial))
		out := mgsmNorm(mgsmCross(side, t))
		outN[i] = out
		sideN[i] = side
		p := points[i]
		topL[i] = mgsmAdd(mgsmAdd(p, mgsmScale(out, ht)), mgsmScale(side, -hw))
		topR[i] = mgsmAdd(mgsmAdd(p, mgsmScale(out, ht)), mgsmScale(side, hw))
		botL[i] = mgsmAdd(mgsmAdd(p, mgsmScale(out, -ht)), mgsmScale(side, -hw))
		botR[i] = mgsmAdd(mgsmAdd(p, mgsmScale(out, -ht)), mgsmScale(side, hw))
	}

	for i := 0; i < nPts-1; i++ {
		nOut := mgsmNorm(mgsmAdd(outN[i], outN[i+1]))
		nIn := mgsmScale(nOut, -1)
		nR := mgsmNorm(mgsmAdd(sideN[i], sideN[i+1]))
		nL := mgsmScale(nR, -1)

		m.addQuad(topL[i], topR[i], topR[i+1], topL[i+1], nOut, 1, 1)
		m.addQuad(botR[i], botL[i], botL[i+1], botR[i+1], nIn, 1, 1)
		m.addQuad(topR[i], botR[i], botR[i+1], topR[i+1], nR, 1, 1)
		m.addQuad(botL[i], topL[i], topL[i+1], botL[i+1], nL, 1, 1)
	}
}

func mgsmSampleBezier(p0, p1, p2, p3 mgsmVec3, steps int) []mgsmVec3 {
	pts := make([]mgsmVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1.0 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		pts[i] = mgsmVec3{
			x: b0*p0.x + b1*p1.x + b2*p2.x + b3*p3.x,
			y: b0*p0.y + b1*p1.y + b2*p2.y + b3*p3.y,
			z: b0*p0.z + b1*p1.z + b2*p2.z + b3*p3.z,
		}
	}
	return pts
}

type mgsmRig struct {
	facepiece *mgsmSubmesh
	metal     *mgsmSubmesh
	lens      *mgsmSubmesh
	bezel     *mgsmSubmesh
	harness   *mgsmSubmesh
	accent    *mgsmSubmesh
	stand     *mgsmSubmesh
}

func mgsmNewRig() *mgsmRig {
	return &mgsmRig{
		facepiece: &mgsmSubmesh{},
		metal:     &mgsmSubmesh{},
		lens:      &mgsmSubmesh{},
		bezel:     &mgsmSubmesh{},
		harness:   &mgsmSubmesh{},
		accent:    &mgsmSubmesh{},
		stand:     &mgsmSubmesh{},
	}
}

func (r *mgsmRig) allSubmeshes() []*mgsmSubmesh {
	return []*mgsmSubmesh{
		r.facepiece, r.metal, r.lens, r.bezel, r.harness, r.accent, r.stand,
	}
}

// addFilterCanister builds a multi-part cylindrical filter canister starting at origin along dir.
func (r *mgsmRig) addFilterCanister(origin, dir mgsmVec3, radius, length float64, segs int, hazardBand, scifiGlow bool) {
	d := mgsmNorm(dir)
	// Threaded neck collar
	neckLen := length * 0.18
	pNeckEnd := mgsmAdd(origin, mgsmScale(d, neckLen))
	r.bezel.addCylinder(origin, pNeckEnd, radius*0.58, radius*0.64, segs, true, false)

	// Main cylindrical canister body
	pBodyEnd := mgsmAdd(origin, mgsmScale(d, length))
	r.metal.addCylinder(pNeckEnd, pBodyEnd, radius, radius*0.98, segs, true, true)

	// Rolled crimp rims at front and back of canister
	r.bezel.addTorus(mgsmAdd(origin, mgsmScale(d, neckLen+0.004)), d, radius*0.99, radius*0.075, segs, 6)
	r.bezel.addTorus(mgsmAdd(origin, mgsmScale(d, length-0.004)), d, radius*0.97, radius*0.075, segs, 6)

	// Mid-body stiffening ribs or hazard band
	if hazardBand {
		bandStart := mgsmAdd(origin, mgsmScale(d, neckLen+length*0.20))
		bandEnd := mgsmAdd(origin, mgsmScale(d, neckLen+length*0.58))
		r.accent.addCylinder(bandStart, bandEnd, radius*1.03, radius*1.03, segs, false, false)
	} else {
		for _, frac := range []float64{0.42, 0.64} {
			ribPos := mgsmAdd(origin, mgsmScale(d, length*frac))
			r.metal.addTorus(ribPos, d, radius*0.99, radius*0.045, segs, 6)
		}
	}

	if scifiGlow {
		glowPos := mgsmAdd(origin, mgsmScale(d, length*0.80))
		r.accent.addTorus(glowPos, d, radius*1.01, radius*0.055, segs, 6)
	}

	// Intake cap boss with protective grille ring
	capEnd := mgsmAdd(pBodyEnd, mgsmScale(d, length*0.08))
	r.bezel.addCylinder(pBodyEnd, capEnd, radius*0.72, radius*0.66, segs, false, true)
}

// addVoiceDiaphragm builds a circular recessed speaker/exhalation grille.
func (r *mgsmRig) addVoiceDiaphragm(center, dir mgsmVec3, radius, depth float64, segs int) {
	d := mgsmNorm(dir)
	u, v, _ := mgsmBasis(d)
	pBack := center
	pFront := mgsmAdd(center, mgsmScale(d, depth))
	r.metal.addCylinder(pBack, pFront, radius, radius*0.94, segs, true, true)
	r.bezel.addTorus(pFront, d, radius*0.95, radius*0.11, segs, 6)

	// Horizontal louver slats across the front face
	for _, k := range []float64{-0.45, 0.0, 0.45} {
		slatHalf := radius * math.Sqrt(math.Max(0.1, 1.0-k*k)) * 0.78
		slatCenter := mgsmAdd(mgsmAdd(pFront, mgsmScale(d, radius*0.06)), mgsmScale(v, radius*k))
		a := mgsmSub(slatCenter, mgsmScale(u, slatHalf))
		b := mgsmAdd(slatCenter, mgsmScale(u, slatHalf))
		r.bezel.addCylinder(a, b, radius*0.055, radius*0.055, 6, true, true)
	}
}

// addCorrugatedHose sweeps a ribbed breathing hose along a cubic Bezier curve.
func (r *mgsmRig) addCorrugatedHose(p0, p1, p2, p3 mgsmVec3, baseR, ribAmp float64, ribs int) {
	steps := ribs * 4
	if steps < 24 {
		steps = 24
	}
	pts := mgsmSampleBezier(p0, p1, p2, p3, steps)
	radii := make([]float64, len(pts))
	for i := range pts {
		t := float64(i) / float64(len(pts)-1)
		// Smooth taper into collar clamps at ends.
		env := 1.0
		if t < 0.08 {
			env = t / 0.08
		} else if t > 0.92 {
			env = (1.0 - t) / 0.08
		}
		radii[i] = baseR + env*ribAmp*math.Sin(t*float64(ribs)*2.0*math.Pi)
	}
	r.harness.addTube(pts, radii, 14, true)

	// Metallic hose clamp collars at both ends
	d0 := mgsmNorm(mgsmSub(pts[1], pts[0]))
	d1 := mgsmNorm(mgsmSub(pts[len(pts)-1], pts[len(pts)-2]))
	r.bezel.addCylinder(pts[0], mgsmAdd(pts[0], mgsmScale(d0, 0.016)), baseR*1.18, baseR*1.18, 14, true, true)
	r.bezel.addCylinder(mgsmSub(pts[len(pts)-1], mgsmScale(d1, 0.016)), pts[len(pts)-1], baseR*1.18, baseR*1.18, 14, true, true)
}

// addHeadHarness builds a 5-point elastic webbing harness with occipital spider pad and buckles.
func (r *mgsmRig) addHeadHarness(center mgsmVec3, headR float64, rng *mgsmRNG) {
	// Rear occipital pad
	occPos := mgsmAdd(center, mgsmVec3{0, 0.015, -headR * 0.95})
	r.harness.addEllipsoid(occPos, mgsmVec3{0.044, 0.052, 0.012}, mgsmVec3{}, 8, 12)

	strapW := 0.016
	strapT := 0.004
	jitter := rng.rangeF(-0.002, 0.002)

	// Left and right upper temple straps
	for _, side := range []float64{-1, 1} {
		p0 := mgsmAdd(center, mgsmVec3{side * headR * 0.78, 0.045, headR * 0.42})
		p1 := mgsmAdd(center, mgsmVec3{side * headR * 1.04, 0.055 + jitter, 0.02})
		p2 := mgsmAdd(center, mgsmVec3{side * headR * 0.88, 0.042, -headR * 0.72})
		p3 := mgsmAdd(occPos, mgsmVec3{side * 0.028, 0.024, 0.0})
		pts := mgsmSampleBezier(p0, p1, p2, p3, 14)
		r.harness.addStrap(pts, strapW, strapT)

		// Adjustment buckle near temple
		r.metal.addBox(pts[3], mgsmVec3{0.008, 0.022, 0.014}, mgsmVec3{0, side * 0.25, 0})

		// Lower cheek/jaw straps
		q0 := mgsmAdd(center, mgsmVec3{side * headR * 0.72, -0.042, headR * 0.46})
		q1 := mgsmAdd(center, mgsmVec3{side * headR * 0.98, -0.048 - jitter, -0.02})
		q2 := mgsmAdd(center, mgsmVec3{side * headR * 0.82, -0.028, -headR * 0.74})
		q3 := mgsmAdd(occPos, mgsmVec3{side * 0.028, -0.024, 0.0})
		qpts := mgsmSampleBezier(q0, q1, q2, q3, 14)
		r.harness.addStrap(qpts, strapW, strapT)
		r.metal.addBox(qpts[3], mgsmVec3{0.008, 0.022, 0.014}, mgsmVec3{0, side * 0.2, 0})
	}

	// Central crown strap from forehead to occipital pad
	c0 := mgsmAdd(center, mgsmVec3{0, headR * 0.84, headR * 0.56})
	c1 := mgsmAdd(center, mgsmVec3{0, headR * 1.18, headR * 0.12})
	c2 := mgsmAdd(center, mgsmVec3{0, headR * 1.08, -headR * 0.65})
	c3 := mgsmAdd(occPos, mgsmVec3{0, 0.036, 0.0})
	r.harness.addStrap(mgsmSampleBezier(c0, c1, c2, c3, 16), strapW, strapT)
}

func mgsmBuildTactical(r *mgsmRig, opts mgsmOptions, rng *mgsmRNG, offset mgsmVec3) {
	// Contoured matte-black elastomer facepiece shell
	r.facepiece.addEllipsoid(mgsmAdd(offset, mgsmVec3{0, 0.005, 0.025}), mgsmVec3{0.086, 0.105, 0.082}, mgsmVec3{}, 14, 20)
	// Forehead brow seal ridge
	r.facepiece.addEllipsoid(mgsmAdd(offset, mgsmVec3{0, 0.068, 0.042}), mgsmVec3{0.076, 0.034, 0.062}, mgsmVec3{-0.18, 0, 0}, 10, 16)
	// Protruding nose-mouth respirator snout
	r.facepiece.addCylinder(
		mgsmAdd(offset, mgsmVec3{0, -0.022, 0.065}),
		mgsmAdd(offset, mgsmVec3{0, -0.046, 0.132}),
		0.056, 0.036, 16, true, true,
	)
	// Chin cup
	r.facepiece.addEllipsoid(mgsmAdd(offset, mgsmVec3{0, -0.078, 0.058}), mgsmVec3{0.052, 0.034, 0.048}, mgsmVec3{0.25, 0, 0}, 10, 14)

	// Dual canted panoramic polycarbonate eye lenses + bezels
	for _, side := range []float64{-1, 1} {
		lensPos := mgsmAdd(offset, mgsmVec3{side * 0.037, 0.028, 0.089})
		lensRot := mgsmVec3{-0.12, side * 0.34, side * -0.10}
		r.lens.addEllipsoid(lensPos, mgsmVec3{0.033, 0.024, 0.014}, lensRot, 10, 16)
		// Outer bezel ring
		bezelDir := mgsmNorm(mgsmVec3{side * 0.34, 0.12, 0.93})
		r.bezel.addTorus(mgsmAdd(lensPos, mgsmVec3{0, 0, -0.002}), bezelDir, 0.030, 0.0045, 18, 8)
	}
	// Nose bridge divider bar
	r.bezel.addBox(mgsmAdd(offset, mgsmVec3{0, 0.026, 0.102}), mgsmVec3{0.012, 0.034, 0.014}, mgsmVec3{-0.15, 0, 0})

	// Central voice diaphragm grille and lower exhalation valve
	r.addVoiceDiaphragm(mgsmAdd(offset, mgsmVec3{0, -0.045, 0.126}), mgsmVec3{0, -0.18, 0.98}, 0.026, 0.014, 16)
	r.metal.addCylinder(
		mgsmAdd(offset, mgsmVec3{0, -0.074, 0.088}),
		mgsmAdd(offset, mgsmVec3{0, -0.092, 0.106}),
		0.018, 0.016, 12, true, true,
	)

	// Angled cheek filter canisters (1 or 2)
	canisterRoll := rng.rangeF(-0.04, 0.04)
	if opts.Filters == 2 {
		for _, side := range []float64{-1, 1} {
			mount := mgsmAdd(offset, mgsmVec3{side * 0.048, -0.048, 0.088})
			dir := mgsmNorm(mgsmVec3{side * 0.72, -0.34 + canisterRoll, 0.60})
			r.addFilterCanister(mount, dir, 0.038, 0.068, 18, false, false)
		}
	} else {
		// Single right-cheek canister + left blanking plug
		mount := mgsmAdd(offset, mgsmVec3{0.048, -0.048, 0.088})
		dir := mgsmNorm(mgsmVec3{0.72, -0.34 + canisterRoll, 0.60})
		r.addFilterCanister(mount, dir, 0.042, 0.074, 18, false, false)
		plugMount := mgsmAdd(offset, mgsmVec3{-0.048, -0.048, 0.088})
		plugDir := mgsmNorm(mgsmVec3{-0.72, -0.34, 0.60})
		r.bezel.addCylinder(plugMount, mgsmAdd(plugMount, mgsmScale(plugDir, 0.014)), 0.022, 0.020, 12, true, true)
	}

	// 5-point elastic head harness
	r.addHeadHarness(offset, 0.095, rng)

	// Optional corrugated breathing hose
	if opts.Hose {
		sway := rng.rangeF(-0.015, 0.015)
		p0 := mgsmAdd(offset, mgsmVec3{0, -0.088, 0.102})
		p1 := mgsmAdd(offset, mgsmVec3{0.02 + sway, -0.18, 0.125})
		p2 := mgsmAdd(offset, mgsmVec3{0.09 + sway, -0.22, 0.035})
		p3 := mgsmAdd(offset, mgsmVec3{0.11, -0.16, -0.055})
		r.addCorrugatedHose(p0, p1, p2, p3, 0.018, 0.004, 18)
	}
}

func mgsmBuildVintage(r *mgsmRig, opts mgsmOptions, rng *mgsmRNG) {
	// Classic Cold-War GP-5 full olive-gray rubber hood
	r.facepiece.addEllipsoid(mgsmVec3{0, 0.020, 0.005}, mgsmVec3{0.092, 0.115, 0.104}, mgsmVec3{}, 16, 22)
	// Flared lower neck skirt
	r.facepiece.addCylinder(mgsmVec3{0, -0.055, -0.005}, mgsmVec3{0, -0.122, -0.008}, 0.068, 0.078, 20, false, true)
	// Molded rubber cheek-to-snout transition
	r.facepiece.addCylinder(mgsmVec3{0, -0.025, 0.070}, mgsmVec3{0, -0.048, 0.120}, 0.050, 0.032, 16, true, true)

	// Iconic round chrome-rimmed eyepieces
	for _, side := range []float64{-1, 1} {
		eyePos := mgsmVec3{side * 0.040, 0.028, 0.094}
		eyeDir := mgsmNorm(mgsmVec3{side * 0.28, 0.06, 0.96})
		r.bezel.addCylinder(mgsmSub(eyePos, mgsmScale(eyeDir, 0.012)), mgsmAdd(eyePos, mgsmScale(eyeDir, 0.008)), 0.031, 0.031, 20, true, false)
		r.bezel.addTorus(mgsmAdd(eyePos, mgsmScale(eyeDir, 0.008)), eyeDir, 0.030, 0.0042, 20, 8)
		r.lens.addEllipsoid(mgsmAdd(eyePos, mgsmScale(eyeDir, 0.006)), mgsmVec3{0.027, 0.027, 0.007}, mgsmVec3{0, side * 0.28, 0}, 8, 18)
	}

	// Protruding metallic GP-5 valve box snout
	snoutTop := mgsmVec3{0, -0.032, 0.116}
	snoutBot := mgsmVec3{0, -0.094, 0.132}
	r.metal.addCylinder(snoutTop, snoutBot, 0.026, 0.024, 16, true, true)
	r.bezel.addTorus(snoutBot, mgsmVec3{0, -0.96, 0.25}, 0.024, 0.0038, 16, 6)
	// Front exhalation flap cover
	r.addVoiceDiaphragm(mgsmVec3{0, -0.056, 0.144}, mgsmVec3{0, -0.15, 0.98}, 0.019, 0.010, 14)

	// Hose + belt filter canister OR direct snout filter
	sway := rng.rangeF(-0.015, 0.015)
	if opts.Hose {
		hoseEnd := mgsmVec3{0.105 + sway, -0.120, 0.015}
		p0 := snoutBot
		p1 := mgsmVec3{0.015, -0.185, 0.145}
		p2 := mgsmVec3{0.095 + sway, -0.205, 0.080}
		p3 := hoseEnd
		r.addCorrugatedHose(p0, p1, p2, p3, 0.019, 0.0045, 22)

		// Cylindrical Soviet-style belt filter canister standing vertically
		r.addFilterCanister(mgsmAdd(hoseEnd, mgsmVec3{0, 0.005, 0}), mgsmVec3{0, -1, 0}, 0.048, 0.112, 20, false, false)
		if opts.Filters == 2 {
			// Second spare/twin belt canister strapped alongside
			r.addFilterCanister(mgsmAdd(hoseEnd, mgsmVec3{-0.21, 0.005, 0}), mgsmVec3{0, -1, 0}, 0.048, 0.112, 20, false, false)
			q1 := mgsmVec3{-0.015, -0.185, 0.145}
			q2 := mgsmVec3{-0.095 - sway, -0.205, 0.080}
			q3 := mgsmAdd(hoseEnd, mgsmVec3{-0.21, 0, 0})
			r.addCorrugatedHose(p0, q1, q2, q3, 0.019, 0.0045, 22)
		}
	} else {
		if opts.Filters == 1 {
			// Direct GP-5 screw-on chin canister
			r.addFilterCanister(snoutBot, mgsmVec3{0, -0.96, 0.28}, 0.046, 0.082, 20, false, false)
		} else {
			for _, side := range []float64{-1, 1} {
				mount := mgsmVec3{side * 0.044, -0.052, 0.098}
				dir := mgsmNorm(mgsmVec3{side * 0.72, -0.32, 0.62})
				r.addFilterCanister(mount, dir, 0.040, 0.072, 18, false, false)
			}
		}
	}

	// Subtle rear rubber seam ridge
	r.harness.addStrap(mgsmSampleBezier(
		mgsmVec3{0, 0.128, 0.01},
		mgsmVec3{0, 0.115, -0.085},
		mgsmVec3{0, 0.02, -0.105},
		mgsmVec3{0, -0.10, -0.075},
		14,
	), 0.010, 0.003)
}

func mgsmBuildIndustrial(r *mgsmRig, opts mgsmOptions, rng *mgsmRNG) {
	// Half-face silicone nose-and-mouth respirator cup
	r.facepiece.addEllipsoid(mgsmVec3{0, -0.030, 0.052}, mgsmVec3{0.068, 0.062, 0.058}, mgsmVec3{0.12, 0, 0}, 14, 18)
	// Soft silicone facial seal flange
	r.facepiece.addTorus(mgsmVec3{0, -0.030, 0.022}, mgsmVec3{0, 0.05, 1}, 0.064, 0.009, 20, 8)
	// Nasal bridge arch
	r.facepiece.addEllipsoid(mgsmVec3{0, 0.014, 0.078}, mgsmVec3{0.026, 0.022, 0.032}, mgsmVec3{-0.25, 0, 0}, 10, 14)

	// Center front exhalation valve housing
	r.addVoiceDiaphragm(mgsmVec3{0, -0.036, 0.102}, mgsmVec3{0, -0.12, 0.99}, 0.024, 0.016, 16)

	// Low-profile protective safety goggles resting above the half-face bridge
	r.bezel.addBox(mgsmVec3{0, 0.044, 0.082}, mgsmVec3{0.132, 0.044, 0.022}, mgsmVec3{-0.08, 0, 0})
	for _, side := range []float64{-1, 1} {
		r.lens.addEllipsoid(mgsmVec3{side * 0.034, 0.044, 0.092}, mgsmVec3{0.030, 0.018, 0.008}, mgsmVec3{-0.08, side * 0.16, 0}, 8, 14)
	}

	// Particulate cartridges with pink/yellow hazard bands
	tilt := rng.rangeF(-0.04, 0.04)
	if opts.Filters == 2 {
		for _, side := range []float64{-1, 1} {
			mount := mgsmVec3{side * 0.052, -0.036, 0.072}
			dir := mgsmNorm(mgsmVec3{side * 0.85, -0.12 + tilt, 0.50})
			r.addFilterCanister(mount, dir, 0.040, 0.054, 18, true, false)
		}
	} else {
		mount := mgsmVec3{0, -0.052, 0.096}
		dir := mgsmNorm(mgsmVec3{0, -0.45 + tilt, 0.89})
		r.addFilterCanister(mount, dir, 0.044, 0.058, 18, true, false)
	}

	// Dual elastic cradle harness (upper crown loop + lower neck strap)
	for _, side := range []float64{-1, 1} {
		upper := mgsmSampleBezier(
			mgsmVec3{side * 0.064, 0.005, 0.042},
			mgsmVec3{side * 0.096, 0.048, -0.010},
			mgsmVec3{side * 0.072, 0.082, -0.078},
			mgsmVec3{0, 0.088, -0.098},
			14,
		)
		r.harness.addStrap(upper, 0.014, 0.0035)

		lower := mgsmSampleBezier(
			mgsmVec3{side * 0.058, -0.052, 0.044},
			mgsmVec3{side * 0.090, -0.058, -0.018},
			mgsmVec3{side * 0.064, -0.054, -0.082},
			mgsmVec3{0, -0.052, -0.096},
			14,
		)
		r.harness.addStrap(lower, 0.014, 0.0035)
	}
	// Rear plastic crown cradle cup
	r.metal.addEllipsoid(mgsmVec3{0, 0.085, -0.098}, mgsmVec3{0.036, 0.022, 0.010}, mgsmVec3{}, 8, 12)

	if opts.Hose {
		p0 := mgsmVec3{0, -0.068, 0.088}
		p1 := mgsmVec3{0.025, -0.150, 0.105}
		p2 := mgsmVec3{0.085, -0.175, 0.025}
		p3 := mgsmVec3{0.100, -0.125, -0.055}
		r.addCorrugatedHose(p0, p1, p2, p3, 0.016, 0.0038, 16)
	}
}

func mgsmBuildPlague(r *mgsmRig, opts mgsmOptions, rng *mgsmRNG) {
	// Fitted stitched leather hood/face shell
	r.facepiece.addEllipsoid(mgsmVec3{0, 0.012, 0.018}, mgsmVec3{0.086, 0.104, 0.088}, mgsmVec3{}, 14, 20)
	// Iconic long curved downward-tapering segmented leather beak
	beakPts := mgsmSampleBezier(
		mgsmVec3{0, -0.005, 0.072},
		mgsmVec3{0, -0.016, 0.165},
		mgsmVec3{0, -0.065, 0.245},
		mgsmVec3{0, -0.122, 0.285},
		14,
	)
	beakRadii := make([]float64, len(beakPts))
	for i := range beakPts {
		t := float64(i) / float64(len(beakPts)-1)
		beakRadii[i] = 0.058*(1.0-0.84*t) + 0.006
	}
	r.facepiece.addTube(beakPts, beakRadii, 12, true)

	// Brass center seam strip + rivets along the beak ridge
	for i := 1; i < len(beakPts)-1; i += 2 {
		p := beakPts[i]
		rad := beakRadii[i]
		rivetOff := rng.rangeF(-0.001, 0.001)
		r.bezel.addEllipsoid(mgsmVec3{rivetOff, p.y + rad*0.95, p.z}, mgsmVec3{0.0045, 0.0045, 0.0045}, mgsmVec3{}, 6, 8)
		for _, side := range []float64{-1, 1} {
			r.bezel.addEllipsoid(mgsmVec3{side * rad * 0.94, p.y, p.z}, mgsmVec3{0.0038, 0.0038, 0.0038}, mgsmVec3{}, 6, 8)
		}
	}

	// Louvered brass breathing vents on both sides of the beak
	for _, side := range []float64{-1, 1} {
		ventPos := mgsmVec3{side * 0.032, -0.034, 0.165}
		ventDir := mgsmNorm(mgsmVec3{side * 0.92, -0.12, 0.36})
		r.addVoiceDiaphragm(ventPos, ventDir, 0.015, 0.008, 12)
	}

	// Prominent brass-rimmed steampunk round goggles
	for _, side := range []float64{-1, 1} {
		eyePos := mgsmVec3{side * 0.038, 0.034, 0.095}
		eyeDir := mgsmNorm(mgsmVec3{side * 0.26, 0.06, 0.96})
		r.bezel.addCylinder(mgsmSub(eyePos, mgsmScale(eyeDir, 0.018)), mgsmAdd(eyePos, mgsmScale(eyeDir, 0.014)), 0.030, 0.029, 20, true, false)
		r.bezel.addTorus(mgsmAdd(eyePos, mgsmScale(eyeDir, 0.014)), eyeDir, 0.028, 0.0048, 20, 8)
		r.lens.addEllipsoid(mgsmAdd(eyePos, mgsmScale(eyeDir, 0.012)), mgsmVec3{0.025, 0.025, 0.010}, mgsmVec3{0, side * 0.26, 0}, 10, 16)
	}
	// Brass goggle bridge bar
	r.bezel.addCylinder(mgsmVec3{-0.018, 0.034, 0.108}, mgsmVec3{0.018, 0.034, 0.108}, 0.0045, 0.0045, 8, true, true)

	// Steampunk brass/copper side filter canisters (1 or 2)
	if opts.Filters == 2 {
		for _, side := range []float64{-1, 1} {
			mount := mgsmVec3{side * 0.056, -0.044, 0.072}
			dir := mgsmNorm(mgsmVec3{side * 0.78, -0.28, 0.56})
			r.addFilterCanister(mount, dir, 0.030, 0.058, 16, false, false)
		}
	} else {
		mount := mgsmVec3{0.056, -0.044, 0.072}
		dir := mgsmNorm(mgsmVec3{0.78, -0.28, 0.56})
		r.addFilterCanister(mount, dir, 0.034, 0.064, 16, false, false)
	}

	// Buckled leather head harness straps
	r.addHeadHarness(mgsmVec3{}, 0.096, rng)

	if opts.Hose {
		p0 := mgsmVec3{0, -0.065, 0.125}
		p1 := mgsmVec3{0.030, -0.155, 0.135}
		p2 := mgsmVec3{0.095, -0.180, 0.045}
		p3 := mgsmVec3{0.110, -0.120, -0.050}
		r.addCorrugatedHose(p0, p1, p2, p3, 0.016, 0.004, 18)
	}
}

func mgsmBuildSciFi(r *mgsmRig, opts mgsmOptions, rng *mgsmRNG) {
	// Sleek angular armored exo-breather faceplate
	r.facepiece.addBox(mgsmVec3{0, 0.058, 0.052}, mgsmVec3{0.144, 0.042, 0.095}, mgsmVec3{-0.18, 0, 0})
	// Faceted left and right cheek armor plates
	for _, side := range []float64{-1, 1} {
		r.facepiece.addBox(mgsmVec3{side * 0.054, -0.026, 0.064}, mgsmVec3{0.056, 0.088, 0.088}, mgsmVec3{0.14, side * 0.42, side * -0.14})
	}
	// Chiseled central respirator jaw & chin guard
	r.facepiece.addBox(mgsmVec3{0, -0.046, 0.098}, mgsmVec3{0.076, 0.074, 0.072}, mgsmVec3{0.22, 0, 0})
	// Rear cranial frame shell
	r.facepiece.addEllipsoid(mgsmVec3{0, 0.022, -0.012}, mgsmVec3{0.084, 0.096, 0.086}, mgsmVec3{}, 12, 16)

	// Continuous panoramic outer tinted visor shield + recessed glowing HUD visor strip
	r.lens.addEllipsoid(mgsmVec3{0, 0.024, 0.078}, mgsmVec3{0.076, 0.026, 0.044}, mgsmVec3{-0.06, 0, 0}, 10, 20)
	// Glowing HUD strip along the eye line
	hudPts := mgsmSampleBezier(
		mgsmVec3{-0.072, 0.024, 0.068},
		mgsmVec3{-0.036, 0.026, 0.124},
		mgsmVec3{0.036, 0.026, 0.124},
		mgsmVec3{0.072, 0.024, 0.068},
		16,
	)
	r.accent.addStrap(hudPts, 0.012, 0.005)
	// Machined upper/lower visor bezel frames
	bezelUpper := mgsmSampleBezier(
		mgsmVec3{-0.076, 0.044, 0.062},
		mgsmVec3{-0.038, 0.048, 0.120},
		mgsmVec3{0.038, 0.048, 0.120},
		mgsmVec3{0.076, 0.044, 0.062},
		16,
	)
	r.bezel.addStrap(bezelUpper, 0.009, 0.007)

	// Vented titanium respirator grille on chin
	r.addVoiceDiaphragm(mgsmVec3{0, -0.048, 0.128}, mgsmVec3{0, -0.18, 0.98}, 0.024, 0.012, 8)

	// Pressurized micro-filters with glowing status rings
	pitch := rng.rangeF(-0.04, 0.04)
	if opts.Filters == 2 {
		for _, side := range []float64{-1, 1} {
			mount := mgsmVec3{side * 0.048, -0.048, 0.088}
			dir := mgsmNorm(mgsmVec3{side * 0.65, -0.26 + pitch, 0.71})
			r.addFilterCanister(mount, dir, 0.028, 0.064, 16, false, true)
		}
	} else {
		mount := mgsmVec3{0, -0.074, 0.104}
		dir := mgsmNorm(mgsmVec3{0, -0.45 + pitch, 0.89})
		r.addFilterCanister(mount, dir, 0.032, 0.066, 16, false, true)
	}

	// Synthetic exo-harness tension straps
	r.addHeadHarness(mgsmVec3{}, 0.092, rng)

	if opts.Hose {
		p0 := mgsmVec3{0, -0.078, 0.098}
		p1 := mgsmVec3{0.028, -0.160, 0.112}
		p2 := mgsmVec3{0.092, -0.185, 0.028}
		p3 := mgsmVec3{0.105, -0.130, -0.060}
		r.addCorrugatedHose(p0, p1, p2, p3, 0.015, 0.0032, 20)
	}
}

func mgsmBuildStand(r *mgsmRig, opts mgsmOptions, rng *mgsmRNG) {
	// Weighted circular metallic display pedestal at bottom
	r.metal.addCylinder(mgsmVec3{0, -0.320, 0}, mgsmVec3{0, -0.296, 0}, 0.125, 0.118, 28, true, true)
	r.bezel.addTorus(mgsmVec3{0, -0.298, 0}, mgsmVec3{0, 1, 0}, 0.119, 0.005, 28, 8)

	// Brushed steel vertical support stem
	r.metal.addCylinder(mgsmVec3{0, -0.296, 0}, mgsmVec3{0, -0.120, 0}, 0.016, 0.014, 16, false, true)
	r.bezel.addCylinder(mgsmVec3{0, -0.296, 0}, mgsmVec3{0, -0.278, 0}, 0.028, 0.022, 16, false, true)

	// Sculpted matte mannequin neck and head form
	r.stand.addCylinder(mgsmVec3{0, -0.135, -0.005}, mgsmVec3{0, -0.062, -0.004}, 0.048, 0.044, 18, true, false)
	r.stand.addEllipsoid(mgsmVec3{0, 0.018, -0.006}, mgsmVec3{0.080, 0.104, 0.092}, mgsmVec3{}, 14, 20)

	// Tactical gas mask fitted cleanly onto the mannequin head
	mgsmBuildTactical(r, opts, rng, mgsmVec3{0, 0, 0.008})

	// Spare filter canister resting upright on the display base beside the stem
	spareAng := rng.rangeF(0.45, 0.85)
	spareX := 0.072 * math.Cos(spareAng)
	spareZ := 0.072 * math.Sin(spareAng)
	r.addFilterCanister(mgsmVec3{spareX, -0.228, spareZ}, mgsmVec3{0, -1, 0}, 0.032, 0.068, 18, false, false)
}

func mgsmTintColor(tint string) (base [3]float32, emissive [3]float32, rough float32) {
	switch tint {
	case "clear":
		return [3]float32{0.82, 0.88, 0.92}, [3]float32{0.35, 0.72, 0.90}, 0.06
	case "amber":
		return [3]float32{0.78, 0.44, 0.08}, [3]float32{0.95, 0.52, 0.08}, 0.10
	case "green":
		return [3]float32{0.12, 0.56, 0.24}, [3]float32{0.15, 0.92, 0.34}, 0.10
	case "cyber":
		return [3]float32{0.08, 0.76, 0.92}, [3]float32{0.12, 0.95, 1.00}, 0.08
	default: // smoke
		return [3]float32{0.09, 0.10, 0.12}, [3]float32{0.18, 0.75, 0.95}, 0.10
	}
}

func mgsmBuildMaterials(opts mgsmOptions) (face, metal, lens, bezel, harness, accent, stand scenemodel.Material) {
	lensRGB, glowRGB, lensRough := mgsmTintColor(opts.Tint)

	// Default tactical palette
	faceRGB := [3]float32{0.10, 0.11, 0.12}
	faceRough := float32(0.72)
	faceMetal := float32(0.05)

	metalRGB := [3]float32{0.24, 0.26, 0.28}
	metalRough := float32(0.38)
	metalMetallic := float32(0.82)

	bezelRGB := [3]float32{0.58, 0.60, 0.64}
	bezelRough := float32(0.24)
	bezelMetallic := float32(0.90)

	harnessRGB := [3]float32{0.14, 0.14, 0.15}
	harnessRough := float32(0.86)

	accentRGB := glowRGB
	accentEmissive := math3d.Vec3{}

	switch opts.Preset {
	case "vintage":
		faceRGB = [3]float32{0.44, 0.45, 0.38} // Cold-War olive-gray rubber
		faceRough = 0.78
		metalRGB = [3]float32{0.28, 0.34, 0.24} // olive drab painted steel canister
		metalRough = 0.48
		metalMetallic = 0.65
		bezelRGB = [3]float32{0.78, 0.80, 0.82} // bright chrome eyepiece rims
		bezelRough = 0.18
		bezelMetallic = 0.94
		harnessRGB = [3]float32{0.36, 0.37, 0.31} // corrugated olive rubber hose
	case "industrial":
		faceRGB = [3]float32{0.20, 0.26, 0.32} // slate-blue silicone
		faceRough = 0.58
		metalRGB = [3]float32{0.30, 0.32, 0.35}
		bezelRGB = [3]float32{0.64, 0.66, 0.68}
		harnessRGB = [3]float32{0.16, 0.18, 0.20}
		accentRGB = [3]float32{0.92, 0.26, 0.52} // P100 magenta/pink particulate cartridge band
	case "plague":
		faceRGB = [3]float32{0.24, 0.14, 0.09} // dark riveted leather
		faceRough = 0.68
		metalRGB = [3]float32{0.48, 0.34, 0.16} // aged bronze/copper canister
		metalRough = 0.36
		metalMetallic = 0.84
		bezelRGB = [3]float32{0.76, 0.58, 0.22} // polished steampunk brass goggles & rivets
		bezelRough = 0.24
		bezelMetallic = 0.92
		harnessRGB = [3]float32{0.18, 0.10, 0.06} // dark leather straps
	case "scifi":
		faceRGB = [3]float32{0.14, 0.16, 0.20} // carbon-titanium armor
		faceRough = 0.34
		faceMetal = 0.45
		metalRGB = [3]float32{0.34, 0.38, 0.44}
		metalRough = 0.28
		metalMetallic = 0.88
		bezelRGB = [3]float32{0.66, 0.72, 0.78}
		bezelRough = 0.20
		bezelMetallic = 0.92
		harnessRGB = [3]float32{0.12, 0.13, 0.15}
		accentEmissive = math3d.Vec3{X: glowRGB[0] * 1.4, Y: glowRGB[1] * 1.4, Z: glowRGB[2] * 1.4}
	case "stand":
		// Tactical mask on a brushed-metal/matte-gray display stand
		faceRGB = [3]float32{0.10, 0.11, 0.12}
		metalRGB = [3]float32{0.26, 0.28, 0.30}
		bezelRGB = [3]float32{0.62, 0.65, 0.68}
	}

	lensEmissive := math3d.Vec3{}
	if opts.Tint == "cyber" {
		lensEmissive = math3d.Vec3{X: lensRGB[0] * 0.35, Y: lensRGB[1] * 0.35, Z: lensRGB[2] * 0.35}
	}

	face = scenemodel.Material{
		Name:        "gasmask_facepiece",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: faceRGB[0], Y: faceRGB[1], Z: faceRGB[2], W: 1.0},
		Roughness:   faceRough,
		Metallic:    faceMetal,
	}
	metal = scenemodel.Material{
		Name:      "gasmask_metal",
		BaseColor: math3d.Vec4{X: metalRGB[0], Y: metalRGB[1], Z: metalRGB[2], W: 1.0},
		Roughness: metalRough,
		Metallic:  metalMetallic,
	}
	lens = scenemodel.Material{
		Name:      "gasmask_lens",
		BaseColor: math3d.Vec4{X: lensRGB[0], Y: lensRGB[1], Z: lensRGB[2], W: 1.0},
		Roughness: lensRough,
		Metallic:  0.18,
		Emissive:  lensEmissive,
	}
	bezel = scenemodel.Material{
		Name:      "gasmask_bezel",
		BaseColor: math3d.Vec4{X: bezelRGB[0], Y: bezelRGB[1], Z: bezelRGB[2], W: 1.0},
		Roughness: bezelRough,
		Metallic:  bezelMetallic,
	}
	harness = scenemodel.Material{
		Name:      "gasmask_harness",
		BaseColor: math3d.Vec4{X: harnessRGB[0], Y: harnessRGB[1], Z: harnessRGB[2], W: 1.0},
		Roughness: harnessRough,
		Metallic:  0.04,
	}
	accent = scenemodel.Material{
		Name:      "gasmask_accent",
		BaseColor: math3d.Vec4{X: accentRGB[0], Y: accentRGB[1], Z: accentRGB[2], W: 1.0},
		Roughness: 0.25,
		Metallic:  0.15,
		Emissive:  accentEmissive,
	}
	stand = scenemodel.Material{
		Name:        "gasmask_stand",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.42, Y: 0.43, Z: 0.45, W: 1.0},
		Roughness:   0.62,
		Metallic:    0.08,
	}
	return
}

func mgsmBuild(opts mgsmOptions) (*scenemodel.Built, mgsmReport, error) {
	rng := mgsmNewRNG(opts.Seed)
	rig := mgsmNewRig()

	switch opts.Preset {
	case "tactical":
		mgsmBuildTactical(rig, opts, rng, mgsmVec3{})
	case "vintage":
		mgsmBuildVintage(rig, opts, rng)
	case "industrial":
		mgsmBuildIndustrial(rig, opts, rng)
	case "plague":
		mgsmBuildPlague(rig, opts, rng)
	case "scifi":
		mgsmBuildSciFi(rig, opts, rng)
	case "stand":
		mgsmBuildStand(rig, opts, rng)
	default:
		return nil, mgsmReport{}, fmt.Errorf("gen mesh gasmask: unknown style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto Y = 0.
	minY := math.Inf(1)
	scaleF := float32(opts.Scale)
	for _, sm := range rig.allSubmeshes() {
		for i := range sm.positions {
			sm.positions[i].X *= scaleF
			sm.positions[i].Y *= scaleF
			sm.positions[i].Z *= scaleF
			if y := float64(sm.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) {
		shiftY := float32(-minY)
		for _, sm := range rig.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shiftY
			}
		}
	}

	faceMat, metalMat, lensMat, bezelMat, harnessMat, accentMat, standMat := mgsmBuildMaterials(opts)
	type mgsmGroup struct {
		mesh *mgsmSubmesh
		mat  scenemodel.Material
	}
	groups := []mgsmGroup{
		{rig.facepiece, faceMat},
		{rig.metal, metalMat},
		{rig.lens, lensMat},
		{rig.bezel, bezelMat},
		{rig.harness, harnessMat},
		{rig.accent, accentMat},
		{rig.stand, standMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gasmask")
	if err := root.AddChild(node); err != nil {
		return nil, mgsmReport{}, fmt.Errorf("gen mesh gasmask: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gasmask": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gasmask",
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

	rep := mgsmReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Filters:   opts.Filters,
		Hose:      opts.Hose,
		Tint:      opts.Tint,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgsmCleanVec3(bMin),
		BoundsMax: mgsmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgsmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mgsmWriteGLB(outPath string, opts mgsmOptions) (mgsmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgsmReport{}, errors.New("gen mesh gasmask: output path is required")
	}
	built, rep, err := mgsmBuild(opts)
	if err != nil {
		return mgsmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgsmReport{}, fmt.Errorf("gen mesh gasmask: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgsmReport{}, fmt.Errorf("gen mesh gasmask: mkdir: %w", err)
	}
	if err := mgsmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgsmReport{}, fmt.Errorf("gen mesh gasmask: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mgsmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgasmask-*.tmp")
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
