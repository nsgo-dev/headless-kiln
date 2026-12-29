package meshdi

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
	mdstDefaultPreset  = "copper"
	mdstDefaultScale   = 1.0
	mdstDefaultBarrels = 1
	mdstDefaultGlow    = true
	mdstDefaultFinish  = ""
	mdstDefaultSeed    = int64(1)
)

var MeshdistilleryCommand = &clikit.Command{
	Name:    "meshdistillery",
	Summary: "Generate procedural multi-material distillery, moonshine still, brewery vat, and alchemist alembic GLBs (copper, moonshine, brewery, alchemist, column, cellar)",
	Define:  mdstDefine,
}

type mdstOptions struct {
	Preset  string
	Scale   float64
	Barrels int
	Glow    bool
	Finish  string
	Seed    int64
}

type mdstReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Barrels   int        `json:"barrels"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Submeshes int        `json:"submeshes"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdstResult struct {
	clikit.Result
	mdstReport
}

func mdstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		barrels int
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdstDefaultPreset, "distillery `style`: copper, moonshine, brewery, alchemist, column, or cellar; kiln gen mesh alchemystand is the full version of alchemist; kiln gen kit distillery makes the mash tun, barrel rick, bottling line, tasting bar and a whole stillhouse, with an optional scene")
	fs.Float64Var(&scale, "scale", mdstDefaultScale, "uniform scale multiplier (> 0)")
	fs.IntVar(&barrels, "barrels", mdstDefaultBarrels, "number of oak aging or condenser `barrels` (0..4)")
	fs.BoolVar(&glow, "lit", mdstDefaultGlow, "include glowing firebox embers or glowing alchemy distillate")
	fs.StringVar(&finish, "finish", mdstDefaultFinish, "metal and patina `finish`: copper, aged, steel, brass, or alchemy (empty uses style default)")
	fs.Int64Var(&seed, "seed", mdstDefaultSeed, "deterministic PRNG `seed` for prop and stone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh distillery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh distillery needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "copper", "moonshine", "brewery", "alchemist", "column", "cellar":
		default:
			return clikit.Usagef("-style must be copper, moonshine, brewery, alchemist, column, or cellar, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if barrels < 0 || barrels > 4 {
			return clikit.Usagef("-barrels must be in [0, 4], got %d", barrels)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "", "copper", "aged", "steel", "brass", "alchemy":
		default:
			return clikit.Usagef("-finish must be copper, aged, steel, brass, or alchemy, got %q", finish)
		}

		opts := mdstOptions{
			Preset:  preset,
			Scale:   scale,
			Barrels: barrels,
			Glow:    glow,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mdstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdstResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdistillery"},
			mdstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, barrels=%d, glow=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Barrels, rep.Glow,
				rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdstResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "brewery":
		return "steel"
	case "alchemist":
		return "alchemy"
	case "moonshine":
		return "aged"
	default:
		return "copper"
	}
}

// mdstRNG is a deterministic xorshift64* PRNG.
type mdstRNG struct {
	state uint64
}

func mdstNewRNG(seed int64) *mdstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mdstRNG{state: s}
}

func (r *mdstRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdstRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mdstRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mdstVec3 struct {
	x, y, z float64
}

func mdstAdd(a, b mdstVec3) mdstVec3           { return mdstVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdstSub(a, b mdstVec3) mdstVec3           { return mdstVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdstScale(a mdstVec3, s float64) mdstVec3 { return mdstVec3{a.x * s, a.y * s, a.z * s} }
func mdstDot(a, b mdstVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mdstCross(a, b mdstVec3) mdstVec3 {
	return mdstVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdstNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdstUnit(a mdstVec3) mdstVec3 {
	nx, ny, nz := mdstNormalize3(a.x, a.y, a.z)
	return mdstVec3{nx, ny, nz}
}

func mdstOrthoBasis(axis mdstVec3) (mdstVec3, mdstVec3, mdstVec3) {
	w := mdstUnit(axis)
	ref := mdstVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdstVec3{1, 0, 0}
	}
	u := mdstUnit(mdstCross(ref, w))
	v := mdstUnit(mdstCross(w, u))
	return u, v, w
}

type mdstProfilePt struct {
	r float64
	y float64
}

// mdstSubmesh accumulates indexed triangles with unit normals and UVs.
type mdstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdstSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdstNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdstSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdstSubmesh) addQuad(a, b, c, d, n mdstVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box spanning [x0..x1] x [y0..y1] x [z0..z1].
func (m *mdstSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	p000 := mdstVec3{x0, y0, z0}
	p100 := mdstVec3{x1, y0, z0}
	p110 := mdstVec3{x1, y1, z0}
	p010 := mdstVec3{x0, y1, z0}
	p001 := mdstVec3{x0, y0, z1}
	p101 := mdstVec3{x1, y0, z1}
	p111 := mdstVec3{x1, y1, z1}
	p011 := mdstVec3{x0, y1, z1}

	m.addQuad(p001, p101, p111, p011, mdstVec3{0, 0, 1}, 0, 0, 1, 1)  // +Z
	m.addQuad(p100, p000, p010, p110, mdstVec3{0, 0, -1}, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, mdstVec3{1, 0, 0}, 0, 0, 1, 1)  // +X
	m.addQuad(p000, p001, p011, p010, mdstVec3{-1, 0, 0}, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, mdstVec3{0, 1, 0}, 0, 0, 1, 1)  // +Y
	m.addQuad(p000, p100, p101, p001, mdstVec3{0, -1, 0}, 0, 0, 1, 1) // -Y
}

// addOrientedBox appends a box centered at center with half-extents along orthonormal axes u, v, w.
func (m *mdstSubmesh) addOrientedBox(center, u, v, w mdstVec3, hx, hy, hz float64) {
	ux := mdstScale(u, hx)
	vy := mdstScale(v, hy)
	wz := mdstScale(w, hz)

	pt := func(sx, sy, sz float64) mdstVec3 {
		return mdstAdd(mdstAdd(mdstAdd(center, mdstScale(ux, sx)), mdstScale(vy, sy)), mdstScale(wz, sz))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.addQuad(p001, p101, p111, p011, w, 0, 0, 1, 1)
	m.addQuad(p100, p000, p010, p110, mdstScale(w, -1), 0, 0, 1, 1)
	m.addQuad(p101, p100, p110, p111, u, 0, 0, 1, 1)
	m.addQuad(p000, p001, p011, p010, mdstScale(u, -1), 0, 0, 1, 1)
	m.addQuad(p011, p111, p110, p010, v, 0, 0, 1, 1)
	m.addQuad(p000, p100, p101, p001, mdstScale(v, -1), 0, 0, 1, 1)
}

// addLathe revolves profile points (r, y) around the vertical axis at (cx, cz).
func (m *mdstSubmesh) addLathe(cx, cz float64, profile []mdstProfilePt, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Compute per-ring 2D outward normal (nr, ny) in the (r, y) plane.
	nrs := make([]float64, rings)
	nys := make([]float64, rings)
	for i := 0; i < rings; i++ {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		case i == rings-1:
			dr = profile[rings-1].r - profile[rings-2].r
			dy = profile[rings-1].y - profile[rings-2].y
		default:
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		// Outward normal for ascending y is (dy, -dr).
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-12 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		nrs[i] = nr
		nys[i] = ny
	}

	cols := segs + 1
	base := uint32(len(m.positions))
	for i := 0; i < rings; i++ {
		v := float64(i) / float64(rings-1)
		r := profile[i].r
		y := profile[i].y
		for j := 0; j < cols; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + r*ca
			pz := cz + r*sa
			nx := nrs[i] * ca
			nz := nrs[i] * sa
			ny := nys[i]
			m.addVertex(px, y, pz, nx, ny, nz, u, v)
		}
	}

	for i := 0; i < rings-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}

	if capBottom && profile[0].r > 1e-6 {
		r := profile[0].r
		y := profile[0].y
		center := m.addVertex(cx, y, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r*ca, y, cz+r*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			m.addTri(center, ringStart+uint32(j), ringStart+uint32(jn))
		}
	}

	if capTop && profile[rings-1].r > 1e-6 {
		r := profile[rings-1].r
		y := profile[rings-1].y
		center := m.addVertex(cx, y, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r*ca, y, cz+r*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			m.addTri(center, ringStart+uint32(jn), ringStart+uint32(j))
		}
	}
}

// addCylinder creates a cylinder/frustum from p0 to p1 with radii r0 and r1.
func (m *mdstSubmesh) addCylinder(p0, p1 mdstVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mdstSub(p1, p0)
	length := math.Sqrt(mdstDot(axis, axis))
	if length < 1e-9 || segs < 3 {
		return
	}
	u, v, w := mdstOrthoBasis(axis)
	slope := (r0 - r1) / length

	cols := segs + 1
	base := uint32(len(m.positions))
	for i := 0; i < 2; i++ {
		p := p0
		r := r0
		tv := 0.0
		if i == 1 {
			p = p1
			r = r1
			tv = 1.0
		}
		for j := 0; j < cols; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mdstAdd(mdstScale(u, ca), mdstScale(v, sa))
			pos := mdstAdd(p, mdstScale(radDir, r))
			n := mdstUnit(mdstAdd(radDir, mdstScale(w, slope)))
			m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, tu, tv)
		}
	}

	for j := 0; j < segs; j++ {
		a := base + uint32(j)
		b := base + uint32(j+1)
		c := base + uint32(cols+j+1)
		d := base + uint32(cols+j)
		m.addTri(a, b, c)
		m.addTri(a, c, d)
	}

	if cap0 && r0 > 1e-6 {
		n := mdstScale(w, -1)
		center := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mdstAdd(p0, mdstScale(mdstAdd(mdstScale(u, ca), mdstScale(v, sa)), r0))
			m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			m.addTri(center, ring+uint32(jn), ring+uint32(j))
		}
	}

	if cap1 && r1 > 1e-6 {
		n := w
		center := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mdstAdd(p1, mdstScale(mdstAdd(mdstScale(u, ca), mdstScale(v, sa)), r1))
			m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			m.addTri(center, ring+uint32(j), ring+uint32(jn))
		}
	}
}

// addTube sweeps a circular cross-section along pts with per-point radii using parallel transport.
func (m *mdstSubmesh) addTube(pts []mdstVec3, radii []float64, segs int, capEnds bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts || segs < 3 {
		return
	}

	tangents := make([]mdstVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mdstVec3
		switch {
		case i == 0:
			t = mdstSub(pts[1], pts[0])
		case i == nPts-1:
			t = mdstSub(pts[nPts-1], pts[nPts-2])
		default:
			t = mdstSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mdstUnit(t)
	}

	u, v, _ := mdstOrthoBasis(tangents[0])
	cols := segs + 1
	base := uint32(len(m.positions))

	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Parallel transport u onto the plane perpendicular to tangents[i].
			t := tangents[i]
			dot := mdstDot(u, t)
			uProj := mdstSub(u, mdstScale(t, dot))
			if math.Sqrt(mdstDot(uProj, uProj)) < 1e-6 {
				u, v, _ = mdstOrthoBasis(t)
			} else {
				u = mdstUnit(uProj)
				v = mdstUnit(mdstCross(t, u))
			}
		}
		tv := float64(i) / float64(nPts-1)
		r := radii[i]
		p := pts[i]
		for j := 0; j < cols; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mdstAdd(mdstScale(u, ca), mdstScale(v, sa))
			pos := mdstAdd(p, mdstScale(dir, r))
			m.addVertex(pos.x, pos.y, pos.z, dir.x, dir.y, dir.z, tu, tv)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capEnds {
		// Start cap.
		if radii[0] > 1e-6 {
			u0, v0, w0 := mdstOrthoBasis(tangents[0])
			n := mdstScale(w0, -1)
			center := m.addVertex(pts[0].x, pts[0].y, pts[0].z, n.x, n.y, n.z, 0.5, 0.5)
			ring := uint32(len(m.positions))
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				pos := mdstAdd(pts[0], mdstScale(mdstAdd(mdstScale(u0, ca), mdstScale(v0, sa)), radii[0]))
				m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				m.addTri(center, ring+uint32(jn), ring+uint32(j))
			}
		}
		// End cap.
		last := nPts - 1
		if radii[last] > 1e-6 {
			u1, v1, w1 := mdstOrthoBasis(tangents[last])
			n := w1
			center := m.addVertex(pts[last].x, pts[last].y, pts[last].z, n.x, n.y, n.z, 0.5, 0.5)
			ring := uint32(len(m.positions))
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				pos := mdstAdd(pts[last], mdstScale(mdstAdd(mdstScale(u1, ca), mdstScale(v1, sa)), radii[last]))
				m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				m.addTri(center, ring+uint32(j), ring+uint32(jn))
			}
		}
	}
}

// addTorus adds a torus centered at center whose hole axis is axis.
func (m *mdstSubmesh) addTorus(center, axis mdstVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, w := mdstOrthoBasis(axis)
	cols := minorSegs + 1
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mdstAdd(mdstScale(u, cp), mdstScale(v, sp))
		ringCenter := mdstAdd(center, mdstScale(radDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mdstAdd(mdstScale(radDir, ct), mdstScale(w, st))
			pos := mdstAdd(ringCenter, mdstScale(n, minorR))
			m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

// addSphere adds a UV sphere centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mdstSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	cols := segs + 1
	base := uint32(len(m.positions))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			m.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6), u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			m.addTri(a, c, d)
			m.addTri(a, b, c)
		}
	}
}

type mdstSlots struct {
	metal  *mdstSubmesh
	hearth *mdstSubmesh
	wood   *mdstSubmesh
	trim   *mdstSubmesh
	glass  *mdstSubmesh
	glow   *mdstSubmesh
}

func mdstNewSlots() *mdstSlots {
	return &mdstSlots{
		metal:  &mdstSubmesh{},
		hearth: &mdstSubmesh{},
		wood:   &mdstSubmesh{},
		trim:   &mdstSubmesh{},
		glass:  &mdstSubmesh{},
		glow:   &mdstSubmesh{},
	}
}

func (s *mdstSlots) all() []*mdstSubmesh {
	return []*mdstSubmesh{s.metal, s.hearth, s.wood, s.trim, s.glass, s.glow}
}

// mdstAddOakBarrel places an upright oak barrel grounded at (cx, y0, cz).
func mdstAddOakBarrel(s *mdstSlots, cx, y0, cz, radius, height float64, openTop bool) {
	bilge := radius * 1.15
	profile := []mdstProfilePt{
		{r: radius * 0.94, y: y0},
		{r: radius, y: y0 + height*0.08},
		{r: bilge * 0.97, y: y0 + height*0.28},
		{r: bilge, y: y0 + height*0.50},
		{r: bilge * 0.97, y: y0 + height*0.72},
		{r: radius, y: y0 + height*0.92},
		{r: radius * 0.95, y: y0 + height},
	}
	s.wood.addLathe(cx, cz, profile, 18, true, !openTop)
	if openTop {
		// Recessed inner rim so open worm-tub barrels read as hollow.
		inner := []mdstProfilePt{
			{r: radius * 0.95, y: y0 + height},
			{r: radius * 0.88, y: y0 + height},
			{r: radius * 0.88, y: y0 + height*0.86},
		}
		s.wood.addLathe(cx, cz, inner, 18, false, true)
	}
	// Four iron barrel hoops.
	hoopFracs := []float64{0.10, 0.30, 0.70, 0.90}
	for _, f := range hoopFracs {
		// Interpolate bulge radius at height fraction f.
		bulge := 1.0 + 0.15*math.Sin(f*math.Pi)
		hr := radius * bulge
		s.trim.addTorus(mdstVec3{cx, y0 + height*f, cz}, mdstVec3{0, 1, 0}, hr+0.008, 0.014, 18, 6)
	}
}

// mdstAddHorizontalBarrel places a horizontal whiskey aging barrel centered at (cx, cy, cz) with its axis along axis.
func mdstAddHorizontalBarrel(s *mdstSlots, center, axis mdstVec3, radius, length float64) {
	u, v, w := mdstOrthoBasis(axis)
	const segs = 18
	const rings = 7
	halfL := length * 0.5
	fracs := [rings]float64{-1.0, -0.84, -0.45, 0.0, 0.45, 0.84, 1.0}
	rScale := [rings]float64{0.93, 1.00, 1.12, 1.16, 1.12, 1.00, 0.93}

	cols := segs + 1
	base := uint32(len(s.wood.positions))
	for i := 0; i < rings; i++ {
		zOff := fracs[i] * halfL
		r := radius * rScale[i]
		ringCenter := mdstAdd(center, mdstScale(w, zOff))
		tv := float64(i) / float64(rings-1)
		for j := 0; j < cols; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mdstAdd(mdstScale(u, ca), mdstScale(v, sa))
			pos := mdstAdd(ringCenter, mdstScale(dir, r))
			s.wood.addVertex(pos.x, pos.y, pos.z, dir.x, dir.y, dir.z, tu, tv)
		}
	}
	for i := 0; i < rings-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			s.wood.addTri(a, b, c)
			s.wood.addTri(a, c, d)
		}
	}

	// End caps.
	for _, end := range []float64{-1.0, 1.0} {
		endCenter := mdstAdd(center, mdstScale(w, end*halfL))
		n := mdstScale(w, end)
		rEnd := radius * 0.93
		cIdx := s.wood.addVertex(endCenter.x, endCenter.y, endCenter.z, n.x, n.y, n.z, 0.5, 0.5)
		ringStart := uint32(len(s.wood.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := mdstAdd(endCenter, mdstScale(mdstAdd(mdstScale(u, ca), mdstScale(v, sa)), rEnd))
			s.wood.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			if end > 0 {
				s.wood.addTri(cIdx, ringStart+uint32(j), ringStart+uint32(jn))
			} else {
				s.wood.addTri(cIdx, ringStart+uint32(jn), ringStart+uint32(j))
			}
		}
	}

	// Iron hoops along the barrel.
	for _, f := range []float64{-0.76, -0.34, 0.34, 0.76} {
		hc := mdstAdd(center, mdstScale(w, f*halfL))
		bulge := 1.0 + 0.16*math.Cos(f*math.Pi*0.5)
		s.trim.addTorus(hc, w, radius*bulge+0.008, 0.013, 18, 6)
	}
	// Wooden bung plug on top.
	bungBase := mdstAdd(center, mdstVec3{0, radius * 1.15, 0})
	s.wood.addCylinder(bungBase, mdstAdd(bungBase, mdstVec3{0, 0.035, 0}), 0.025, 0.020, 10, false, true)
}

// mdstAddSightGlass adds a brass porthole bezel with a glass lens facing normal dir.
func mdstAddSightGlass(s *mdstSlots, center, dir mdstVec3, radius float64) {
	d := mdstUnit(dir)
	s.trim.addTorus(center, d, radius, radius*0.20, 16, 8)
	p0 := mdstSub(center, mdstScale(d, radius*0.08))
	p1 := mdstAdd(center, mdstScale(d, radius*0.08))
	s.glass.addCylinder(p0, p1, radius*0.86, radius*0.86, 16, true, true)
}

// mdstAddGauge adds a pressure/temperature dial gauge on a short brass stem.
func mdstAddGauge(s *mdstSlots, basePos, stemDir, faceDir mdstVec3, dialR float64) {
	sd := mdstUnit(stemDir)
	fd := mdstUnit(faceDir)
	tip := mdstAdd(basePos, mdstScale(sd, dialR*1.4))
	s.trim.addCylinder(basePos, tip, dialR*0.18, dialR*0.18, 10, true, true)
	back := mdstSub(tip, mdstScale(fd, dialR*0.24))
	front := mdstAdd(tip, mdstScale(fd, dialR*0.24))
	s.trim.addCylinder(back, front, dialR, dialR, 16, true, true)
	s.trim.addTorus(front, fd, dialR*0.95, dialR*0.12, 16, 6)
	s.glass.addCylinder(front, mdstAdd(front, mdstScale(fd, dialR*0.06)), dialR*0.84, dialR*0.84, 16, false, true)
}

// mdstAddHelixCoil adds a helical copper or glass condenser coil.
func mdstAddHelixCoil(target *mdstSubmesh, cx, cz, yBot, yTop, coilR, tubeR float64, turns float64, steps int) {
	if steps < 12 {
		steps = 12
	}
	pts := make([]mdstVec3, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * turns * 2 * math.Pi
		pts[i] = mdstVec3{
			x: cx + coilR*math.Cos(ang),
			y: yTop - t*(yTop-yBot),
			z: cz + coilR*math.Sin(ang),
		}
		rads[i] = tubeR
	}
	target.addTube(pts, rads, 10, true)
}

// mdstAddStonewareJug adds a classic moonshine jug at (cx, y0, cz).
func mdstAddStonewareJug(s *mdstSlots, cx, y0, cz, scale float64) {
	profile := []mdstProfilePt{
		{r: 0.10 * scale, y: y0},
		{r: 0.13 * scale, y: y0 + 0.08*scale},
		{r: 0.14 * scale, y: y0 + 0.18*scale},
		{r: 0.11 * scale, y: y0 + 0.25*scale},
		{r: 0.042 * scale, y: y0 + 0.30*scale},
		{r: 0.038 * scale, y: y0 + 0.35*scale},
		{r: 0.048 * scale, y: y0 + 0.37*scale},
	}
	s.glass.addLathe(cx, cz, profile, 14, true, true)
	// Cork stopper.
	s.wood.addCylinder(
		mdstVec3{cx, y0 + 0.36*scale, cz},
		mdstVec3{cx, y0 + 0.40*scale, cz},
		0.030*scale, 0.034*scale, 10, false, true,
	)
	// Small jug ear handle.
	hPts := []mdstVec3{
		{cx + 0.04*scale, y0 + 0.33*scale, cz},
		{cx + 0.11*scale, y0 + 0.31*scale, cz},
		{cx + 0.13*scale, y0 + 0.25*scale, cz},
		{cx + 0.11*scale, y0 + 0.21*scale, cz},
	}
	hRads := []float64{0.013 * scale, 0.013 * scale, 0.013 * scale, 0.013 * scale}
	s.glass.addTube(hPts, hRads, 8, false)
}

// mdstAddPotStillCore builds a Scottish bulbous copper pot still on a brick firebox hearth.
func mdstAddPotStillCore(s *mdstSlots, cx, cz, scale float64, glow bool, rng *mdstRNG) (neckTop mdstVec3) {
	// Octagonal/cylindrical brick firebox hearth.
	hearthH := 0.62 * scale
	hearthR := 0.64 * scale
	hearthProf := []mdstProfilePt{
		{r: hearthR * 1.06, y: 0},
		{r: hearthR * 1.06, y: 0.08 * scale},
		{r: hearthR, y: 0.10 * scale},
		{r: hearthR, y: hearthH - 0.06*scale},
		{r: hearthR * 1.04, y: hearthH},
	}
	s.hearth.addLathe(cx, cz, hearthProf, 16, true, true)

	// Cast-iron firebox door frame & damper on +Z face.
	doorZ := cz + hearthR*0.97
	s.trim.addBox(cx-0.18*scale, 0.10*scale, doorZ, cx+0.18*scale, 0.44*scale, doorZ+0.06*scale)
	// Door bars / grate slots.
	for i := -2; i <= 2; i++ {
		bx := cx + float64(i)*0.055*scale
		s.trim.addBox(bx-0.010*scale, 0.14*scale, doorZ+0.05*scale, bx+0.010*scale, 0.38*scale, doorZ+0.075*scale)
	}
	// Firebox handle.
	s.trim.addCylinder(
		mdstVec3{cx + 0.16*scale, 0.27 * scale, doorZ + 0.06*scale},
		mdstVec3{cx + 0.22*scale, 0.27 * scale, doorZ + 0.10*scale},
		0.014*scale, 0.014*scale, 8, true, true,
	)
	// Rear brick chimney flue stub.
	s.hearth.addBox(cx-0.16*scale, 0, cz-hearthR-0.22*scale, cx+0.16*scale, hearthH*1.15, cz-hearthR*0.75)

	if glow {
		// Glowing firebox embers visible behind the grate.
		s.glow.addBox(cx-0.14*scale, 0.14*scale, doorZ+0.025*scale, cx+0.14*scale, 0.36*scale, doorZ+0.055*scale)
		for i := 0; i < 4; i++ {
			ex := cx + rng.rangeF(-0.10, 0.10)*scale
			ey := 0.16*scale + rng.rangeF(0.0, 0.12)*scale
			s.glow.addSphere(ex, ey, doorZ+0.055*scale, 0.035*scale, 0.028*scale, 0.024*scale, 6, 8)
		}
	}

	// Bulbous hammered-copper pot still body + onion boil ball + tapered neck.
	y0 := hearthH - 0.02*scale
	stillProf := []mdstProfilePt{
		{r: 0.56 * scale, y: y0},
		{r: 0.62 * scale, y: y0 + 0.16*scale},
		{r: 0.64 * scale, y: y0 + 0.38*scale},
		{r: 0.58 * scale, y: y0 + 0.60*scale},
		{r: 0.42 * scale, y: y0 + 0.78*scale},
		{r: 0.32 * scale, y: y0 + 0.90*scale},
		// Onion boil ball.
		{r: 0.40 * scale, y: y0 + 1.06*scale},
		{r: 0.36 * scale, y: y0 + 1.22*scale},
		// Tall tapered swan neck base.
		{r: 0.22 * scale, y: y0 + 1.44*scale},
		{r: 0.15 * scale, y: y0 + 1.72*scale},
		{r: 0.11 * scale, y: y0 + 1.98*scale},
	}
	s.metal.addLathe(cx, cz, stillProf, 24, true, false)

	// Riveted brass waist band and flange collars.
	s.trim.addTorus(mdstVec3{cx, y0 + 0.78*scale, cz}, mdstVec3{0, 1, 0}, 0.425*scale, 0.022*scale, 20, 8)
	s.trim.addTorus(mdstVec3{cx, y0 + 1.44*scale, cz}, mdstVec3{0, 1, 0}, 0.225*scale, 0.018*scale, 18, 8)

	// Sight-glass porthole on the still shoulder.
	mdstAddSightGlass(s, mdstVec3{cx, y0 + 0.62*scale, cz + 0.56*scale}, mdstVec3{0, 0.35, 0.94}, 0.11*scale)

	// Brass pressure gauge on the upper belly.
	mdstAddGauge(
		s,
		mdstVec3{cx - 0.48*scale, y0 + 0.64*scale, cz + 0.28*scale},
		mdstVec3{-0.5, 0.35, 0.78},
		mdstVec3{-0.4, 0.1, 0.91},
		0.075*scale,
	)

	// Rummager inspection hatch on front belly.
	s.trim.addTorus(mdstVec3{cx + 0.30*scale, y0 + 0.36*scale, cz + 0.55*scale}, mdstVec3{0.48, 0, 0.88}, 0.12*scale, 0.022*scale, 14, 6)

	return mdstVec3{cx, y0 + 1.98*scale, cz}
}

func mdstBuildCopper(s *mdstSlots, opts mdstOptions, rng *mdstRNG) {
	neckTop := mdstAddPotStillCore(s, -0.45, 0, 1.0, opts.Glow, rng)

	// Iconic tapered swan-neck lyne arm arching from neckTop over to the condenser at x=+0.82.
	swanPts := []mdstVec3{
		neckTop,
		{neckTop.x + 0.03, neckTop.y + 0.22, 0},
		{neckTop.x + 0.16, neckTop.y + 0.38, 0},
		{neckTop.x + 0.40, neckTop.y + 0.42, 0},
		{neckTop.x + 0.72, neckTop.y + 0.32, 0},
		{neckTop.x + 1.05, neckTop.y + 0.12, 0},
		{0.82, 1.80, 0},
		{0.82, 1.05, 0},
	}
	swanRads := []float64{0.11, 0.095, 0.084, 0.074, 0.064, 0.056, 0.048, 0.042}
	s.metal.addTube(swanPts, swanRads, 14, true)

	// Brass union flange where lyne arm meets the condenser.
	s.trim.addTorus(mdstVec3{0.82, 1.12, 0}, mdstVec3{0, 1, 0}, 0.058, 0.016, 14, 6)

	if opts.Barrels >= 1 {
		// Oak worm-tub condenser barrel with internal helical copper worm coil.
		mdstAddOakBarrel(s, 0.82, 0, 0, 0.38, 1.05, true)
		mdstAddHelixCoil(s.metal, 0.82, 0, 0.20, 1.02, 0.24, 0.024, 5.5, 64)
		// Spirit-safe spout & brass valve at barrel base.
		s.metal.addCylinder(mdstVec3{0.82, 0.20, 0.38}, mdstVec3{0.82, 0.18, 0.56}, 0.022, 0.018, 10, true, true)
		s.trim.addTorus(mdstVec3{0.82, 0.24, 0.48}, mdstVec3{0, 1, 0}, 0.035, 0.008, 10, 6)
	} else {
		// Compact copper shell-and-tube condenser on iron tripod legs when barrels == 0.
		s.metal.addCylinder(mdstVec3{0.82, 0.32, 0}, mdstVec3{0.82, 1.10, 0}, 0.18, 0.18, 16, true, true)
		for i := 0; i < 3; i++ {
			ang := float64(i) * 2 * math.Pi / 3.0
			s.trim.addCylinder(
				mdstVec3{0.82 + 0.14*math.Cos(ang), 0.34, 0.14 * math.Sin(ang)},
				mdstVec3{0.82 + 0.24*math.Cos(ang), 0, 0.24 * math.Sin(ang)},
				0.024, 0.020, 8, true, true,
			)
		}
	}

	// Extra oak aging barrels (barrels 2..4) arranged beside/behind the condenser.
	extraOffsets := [][2]float64{
		{1.58, -0.35},
		{1.58, 0.42},
		{-1.38, -0.25},
	}
	for i := 1; i < opts.Barrels && i-1 < len(extraOffsets); i++ {
		ox := extraOffsets[i-1][0] + rng.rangeF(-0.03, 0.03)
		oz := extraOffsets[i-1][1] + rng.rangeF(-0.03, 0.03)
		mdstAddOakBarrel(s, ox, 0, oz, 0.30, 0.88, false)
	}
}

func mdstBuildMoonshine(s *mdstSlots, opts mdstOptions, rng *mdstRNG) {
	// Stacked fieldstone firepit ring.
	const stones = 11
	for i := 0; i < stones; i++ {
		ang := float64(i) / float64(stones) * 2 * math.Pi
		r := 0.52 + rng.rangeF(-0.04, 0.04)
		sx := -0.48 + r*math.Cos(ang)
		sz := r * math.Sin(ang)
		s.hearth.addSphere(sx, 0.12, sz, 0.15+rng.rangeF(-0.02, 0.02), 0.12, 0.14+rng.rangeF(-0.02, 0.02), 6, 8)
		// Second course of stones on back/sides (leaving front opening for fire).
		if math.Sin(ang) < 0.65 {
			s.hearth.addSphere(sx*0.98, 0.29, sz*0.98, 0.13, 0.10, 0.12, 6, 8)
		}
	}

	// Glowing coals and charred logs in the firepit.
	s.wood.addCylinder(mdstVec3{-0.72, 0.06, -0.10}, mdstVec3{-0.24, 0.08, 0.14}, 0.045, 0.04, 8, true, true)
	s.wood.addCylinder(mdstVec3{-0.68, 0.07, 0.16}, mdstVec3{-0.28, 0.06, -0.14}, 0.042, 0.038, 8, true, true)
	if opts.Glow {
		for i := 0; i < 8; i++ {
			ang := float64(i) * 0.785
			rr := rng.rangeF(0.05, 0.30)
			s.glow.addSphere(-0.48+rr*math.Cos(ang), 0.09+rng.rangeF(0, 0.05), rr*math.Sin(ang), 0.07, 0.045, 0.06, 6, 8)
		}
	}

	// Squat riveted copper moonshine boiler drum sitting over the firepit.
	boilerProf := []mdstProfilePt{
		{r: 0.44, y: 0.34},
		{r: 0.46, y: 0.38},
		{r: 0.46, y: 1.02},
		{r: 0.42, y: 1.12},
		{r: 0.24, y: 1.24},
		{r: 0.16, y: 1.38},
		{r: 0.18, y: 1.42},
	}
	s.metal.addLathe(-0.48, 0, boilerProf, 20, true, true)
	// Rivet bands.
	s.trim.addTorus(mdstVec3{-0.48, 0.56, 0}, mdstVec3{0, 1, 0}, 0.465, 0.014, 20, 6)
	s.trim.addTorus(mdstVec3{-0.48, 0.88, 0}, mdstVec3{0, 1, 0}, 0.465, 0.014, 20, 6)

	// Small copper thumper keg between boiler and condenser.
	s.metal.addCylinder(mdstVec3{0.20, 0, 0.08}, mdstVec3{0.20, 0.58, 0.08}, 0.18, 0.18, 16, true, true)
	s.trim.addTorus(mdstVec3{0.20, 0.14, 0.08}, mdstVec3{0, 1, 0}, 0.185, 0.010, 16, 6)
	s.trim.addTorus(mdstVec3{0.20, 0.44, 0.08}, mdstVec3{0, 1, 0}, 0.185, 0.010, 16, 6)

	// Crooked hand-bent copper vapor pipe from boiler cap -> thumper -> condenser barrel.
	pipe1 := []mdstVec3{
		{-0.48, 1.42, 0},
		{-0.46, 1.66, 0.02},
		{-0.22, 1.72, 0.05},
		{0.12, 1.48, 0.08},
		{0.16, 0.58, 0.08},
	}
	s.metal.addTube(pipe1, []float64{0.036, 0.034, 0.032, 0.030, 0.028}, 10, true)

	pipe2 := []mdstVec3{
		{0.24, 0.58, 0.08},
		{0.28, 1.15, 0.05},
		{0.58, 1.24, 0.02},
		{0.84, 1.06, 0},
		{0.84, 0.94, 0},
	}
	s.metal.addTube(pipe2, []float64{0.028, 0.026, 0.026, 0.024, 0.024}, 10, true)

	// Condenser worm coil and oak barrel(s).
	if opts.Barrels >= 1 {
		mdstAddOakBarrel(s, 0.84, 0, 0, 0.34, 0.94, true)
		mdstAddHelixCoil(s.metal, 0.84, 0, 0.18, 0.92, 0.21, 0.020, 5.0, 56)
	} else {
		mdstAddHelixCoil(s.metal, 0.84, 0, 0.18, 0.92, 0.21, 0.020, 5.0, 56)
		// Simple wooden tripod stand for exposed coil when barrels == 0.
		s.wood.addBox(0.60, 0, -0.24, 1.08, 0.18, 0.24)
	}
	// Drip spout exiting the barrel toward the jugs.
	s.metal.addCylinder(mdstVec3{0.84, 0.18, 0.34}, mdstVec3{0.84, 0.14, 0.54}, 0.016, 0.014, 8, true, true)

	// Stoneware moonshine jugs clustered near the drip spout.
	mdstAddStonewareJug(s, 0.84, 0, 0.62, 0.95)
	mdstAddStonewareJug(s, 0.56, 0, 0.72, 0.85)
	mdstAddStonewareJug(s, 1.12, 0, 0.66, 0.80)

	// Extra rustic oak barrels if barrels > 1.
	extraPos := [][2]float64{
		{1.52, -0.26},
		{-1.22, -0.30},
		{1.48, 0.44},
	}
	for i := 1; i < opts.Barrels && i-1 < len(extraPos); i++ {
		mdstAddOakBarrel(s, extraPos[i-1][0], 0, extraPos[i-1][1], 0.28, 0.82, false)
	}
}

func mdstBuildBrewery(s *mdstSlots, opts mdstOptions, rng *mdstRNG) {
	// Concrete equipment plinth.
	s.hearth.addBox(-1.45, 0, -0.85, 1.45, 0.10, 0.85)

	// Twin brushed stainless-steel conical fermenter tanks.
	tankXs := []float64{-0.74, 0.74}
	for idx, tx := range tankXs {
		// Conical fermenter profile from discharge valve up to domed top.
		prof := []mdstProfilePt{
			{r: 0.05, y: 0.34},
			{r: 0.46, y: 1.05},
			{r: 0.48, y: 1.10},
			{r: 0.48, y: 2.38},
			{r: 0.44, y: 2.54},
			{r: 0.30, y: 2.68},
			{r: 0.10, y: 2.74},
			{r: 0.10, y: 2.82},
		}
		s.metal.addLathe(tx, 0, prof, 24, true, true)

		// Four stainless support legs with footpads.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			lx := tx + 0.44*math.Cos(ang)
			lz := 0.44 * math.Sin(ang)
			s.trim.addCylinder(mdstVec3{lx, 0.10, lz}, mdstVec3{lx, 1.24, lz}, 0.032, 0.032, 10, true, true)
			s.trim.addCylinder(mdstVec3{lx, 0.10, lz}, mdstVec3{lx, 0.14, lz}, 0.060, 0.060, 10, true, true)
		}

		// Tri-clamp cooling jacket bands.
		s.trim.addTorus(mdstVec3{tx, 1.32, 0}, mdstVec3{0, 1, 0}, 0.485, 0.015, 24, 6)
		s.trim.addTorus(mdstVec3{tx, 2.18, 0}, mdstVec3{0, 1, 0}, 0.485, 0.015, 24, 6)

		// Front manway sight-glass door.
		mdstAddSightGlass(s, mdstVec3{tx, 1.72, 0.48}, mdstVec3{0, 0, 1}, 0.13)

		// Dial thermometer on the front jacket.
		mdstAddGauge(
			s,
			mdstVec3{tx + 0.24*float64(1-2*idx), 1.98, 0.42},
			mdstVec3{0, 0, 1},
			mdstVec3{0, 0, 1},
			0.065,
		)

		// Bottom dump valve & racking arm.
		s.trim.addCylinder(mdstVec3{tx, 0.24, 0}, mdstVec3{tx, 0.34, 0}, 0.045, 0.045, 10, true, true)
		s.metal.addCylinder(mdstVec3{tx, 0.26, 0}, mdstVec3{tx, 0.26, 0.36}, 0.028, 0.028, 10, true, true)

		if opts.Glow {
			// Warm illuminated level/status sight strip inside manway.
			s.glow.addSphere(tx, 1.72, 0.46, 0.055, 0.055, 0.025, 6, 8)
		}
	}

	// Overhead tri-clamp transfer manifold pipe bridging both fermenters.
	manifold := []mdstVec3{
		{-0.74, 2.82, 0},
		{-0.74, 3.04, 0},
		{0.0, 3.04, 0},
		{0.74, 3.04, 0},
		{0.74, 2.82, 0},
	}
	s.metal.addTube(manifold, []float64{0.040, 0.040, 0.040, 0.040, 0.040}, 12, true)
	// Center sight-glass flow section on the overhead manifold.
	s.glass.addCylinder(mdstVec3{-0.18, 3.04, 0}, mdstVec3{0.18, 3.04, 0}, 0.048, 0.048, 14, true, true)
	s.trim.addTorus(mdstVec3{-0.18, 3.04, 0}, mdstVec3{1, 0, 0}, 0.056, 0.012, 14, 6)
	s.trim.addTorus(mdstVec3{0.18, 3.04, 0}, mdstVec3{1, 0, 0}, 0.056, 0.012, 14, 6)

	// Central catwalk platform & access steps between the twin tanks.
	s.wood.addBox(-0.24, 1.38, -0.52, 0.24, 1.44, 0.56)
	// Catwalk support columns.
	for _, cx := range []float64{-0.20, 0.20} {
		for _, cz := range []float64{-0.48, 0.48} {
			s.trim.addCylinder(mdstVec3{cx, 0.10, cz}, mdstVec3{cx, 1.38, cz}, 0.024, 0.024, 8, true, true)
		}
		// Handrail stanchions & top rail.
		s.trim.addCylinder(mdstVec3{cx, 1.44, -0.48}, mdstVec3{cx, 2.24, -0.48}, 0.018, 0.018, 8, true, true)
		s.trim.addCylinder(mdstVec3{cx, 1.44, 0.48}, mdstVec3{cx, 2.24, 0.48}, 0.018, 0.018, 8, true, true)
		s.trim.addCylinder(mdstVec3{cx, 2.24, -0.48}, mdstVec3{cx, 2.24, 0.48}, 0.018, 0.018, 8, true, true)
	}
	// Access stair stringers & treads descending to +Z.
	for step := 0; step < 5; step++ {
		sy := 0.26 + float64(step)*0.24
		sz := 1.18 - float64(step)*0.15
		s.wood.addBox(-0.20, sy, sz-0.08, 0.20, sy+0.04, sz+0.08)
	}
	s.trim.addCylinder(mdstVec3{-0.21, 0.10, 1.24}, mdstVec3{-0.21, 1.40, 0.52}, 0.022, 0.022, 8, true, true)
	s.trim.addCylinder(mdstVec3{0.21, 0.10, 1.24}, mdstVec3{0.21, 1.40, 0.52}, 0.022, 0.022, 8, true, true)

	// Optional oak barrel-aging casks staged along the side.
	caskPos := [][2]float64{
		{-1.76, 0.22},
		{1.76, 0.22},
		{-1.76, -0.48},
		{1.76, -0.48},
	}
	for i := 0; i < opts.Barrels && i < len(caskPos); i++ {
		ox := caskPos[i][0] + rng.rangeF(-0.02, 0.02)
		oz := caskPos[i][1] + rng.rangeF(-0.02, 0.02)
		mdstAddOakBarrel(s, ox, 0, oz, 0.26, 0.78, false)
	}
}

func mdstBuildAlchemist(s *mdstSlots, opts mdstOptions, rng *mdstRNG) {
	// Carved dark oak apothecary workbench.
	tableY := 0.84
	s.hearth.addBox(-0.82, tableY-0.06, -0.44, 0.82, tableY, 0.44)
	// Lower shelf.
	s.hearth.addBox(-0.74, 0.20, -0.36, 0.74, 0.24, 0.36)
	// Four stout legs with brass corner ferrules.
	for _, lx := range []float64{-0.74, 0.74} {
		for _, lz := range []float64{-0.36, 0.36} {
			s.hearth.addBox(lx-0.045, 0, lz-0.045, lx+0.045, tableY-0.06, lz+0.045)
			s.trim.addBox(lx-0.052, 0, lz-0.052, lx+0.052, 0.08, lz+0.052)
			s.trim.addBox(lx-0.052, tableY-0.065, lz-0.052, lx+0.052, tableY+0.005, lz+0.052)
		}
	}

	// Brass spirit brazier burner under the alembic flask.
	bx, bz := -0.36, 0.0
	s.trim.addLathe(bx, bz, []mdstProfilePt{
		{r: 0.14, y: tableY},
		{r: 0.11, y: tableY + 0.06},
		{r: 0.15, y: tableY + 0.14},
		{r: 0.13, y: tableY + 0.16},
	}, 16, true, true)
	// Brass tripod ring-stand supporting the boiling flask.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + 0.3
		s.trim.addCylinder(
			mdstVec3{bx + 0.16*math.Cos(ang), tableY, bz + 0.16*math.Sin(ang)},
			mdstVec3{bx + 0.13*math.Cos(ang), tableY + 0.30, bz + 0.13*math.Sin(ang)},
			0.012, 0.010, 8, true, true,
		)
	}
	s.trim.addTorus(mdstVec3{bx, tableY + 0.30, bz}, mdstVec3{0, 1, 0}, 0.13, 0.012, 16, 6)

	// Bulbous glass alembic retort flask.
	flaskProf := []mdstProfilePt{
		{r: 0.06, y: tableY + 0.24},
		{r: 0.18, y: tableY + 0.34},
		{r: 0.20, y: tableY + 0.46},
		{r: 0.14, y: tableY + 0.58},
		{r: 0.065, y: tableY + 0.68},
		{r: 0.065, y: tableY + 0.78},
	}
	s.glass.addLathe(bx, bz, flaskProf, 20, true, false)

	// Brass/bronze cucurbit alembic helm capping the retort.
	helmProf := []mdstProfilePt{
		{r: 0.072, y: tableY + 0.76},
		{r: 0.14, y: tableY + 0.84},
		{r: 0.13, y: tableY + 0.94},
		{r: 0.05, y: tableY + 1.04},
	}
	s.metal.addLathe(bx, bz, helmProf, 18, false, true)
	s.trim.addTorus(mdstVec3{bx, tableY + 0.77, bz}, mdstVec3{0, 1, 0}, 0.074, 0.014, 16, 6)

	// Curved brass vapor swan-tube from helm to glass cooling column at x=+0.28.
	vaporPts := []mdstVec3{
		{bx, tableY + 1.02, bz},
		{bx + 0.08, tableY + 1.16, bz},
		{-0.04, tableY + 1.20, bz},
		{0.20, tableY + 1.08, bz},
		{0.28, tableY + 0.92, bz},
	}
	s.metal.addTube(vaporPts, []float64{0.026, 0.024, 0.022, 0.020, 0.018}, 10, true)

	// Tall brass-framed cooling column housing a coiled glass condenser.
	cx, cz := 0.28, 0.0
	s.trim.addCylinder(mdstVec3{cx, tableY, cz}, mdstVec3{cx, tableY + 0.04, cz}, 0.16, 0.15, 16, true, true)
	s.trim.addTorus(mdstVec3{cx, tableY + 0.92, cz}, mdstVec3{0, 1, 0}, 0.14, 0.014, 16, 6)
	s.trim.addTorus(mdstVec3{cx, tableY + 0.34, cz}, mdstVec3{0, 1, 0}, 0.14, 0.014, 16, 6)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2 * math.Pi / 3.0
		s.trim.addCylinder(
			mdstVec3{cx + 0.14*math.Cos(ang), tableY + 0.04, cz + 0.14*math.Sin(ang)},
			mdstVec3{cx + 0.14*math.Cos(ang), tableY + 0.92, cz + 0.14*math.Sin(ang)},
			0.010, 0.010, 8, true, true,
		)
	}
	mdstAddHelixCoil(s.glass, cx, cz, tableY+0.36, tableY+0.90, 0.095, 0.014, 6.0, 64)

	// Receiver flask sitting under the condenser drip spout.
	recvProf := []mdstProfilePt{
		{r: 0.08, y: tableY + 0.04},
		{r: 0.12, y: tableY + 0.12},
		{r: 0.09, y: tableY + 0.22},
		{r: 0.036, y: tableY + 0.29},
		{r: 0.044, y: tableY + 0.34},
	}
	s.glass.addLathe(cx, cz, recvProf, 16, true, false)

	// Extra tabletop reagent vials.
	vialCoords := [][3]float64{
		{0.58, 0.18, 0.72},
		{0.64, -0.14, 0.85},
		{-0.62, 0.22, 0.65},
	}
	for _, vc := range vialCoords {
		vx, vz, vs := vc[0]+rng.rangeF(-0.02, 0.02), vc[1]+rng.rangeF(-0.02, 0.02), vc[2]
		s.glass.addLathe(vx, vz, []mdstProfilePt{
			{r: 0.045 * vs, y: tableY},
			{r: 0.065 * vs, y: tableY + 0.07*vs},
			{r: 0.025 * vs, y: tableY + 0.15*vs},
			{r: 0.030 * vs, y: tableY + 0.18*vs},
		}, 12, true, true)
	}

	if opts.Glow {
		// Glowing burner flame + glowing alchemy distillate inside retort, receiver, and vials.
		s.glow.addSphere(bx, tableY+0.19, bz, 0.055, 0.065, 0.055, 8, 10)
		s.glow.addSphere(bx, tableY+0.42, bz, 0.145, 0.115, 0.145, 8, 12)
		s.glow.addSphere(cx, tableY+0.13, cz, 0.088, 0.068, 0.088, 8, 12)
		s.glow.addSphere(0.58, tableY+0.05, 0.18, 0.036, 0.032, 0.036, 6, 8)
		s.glow.addSphere(0.64, tableY+0.06, -0.14, 0.042, 0.036, 0.042, 6, 8)
	}

	// Optional oak reagent barrels stowed beside/under the workbench.
	caskCoords := [][3]float64{
		{1.14, 0, 0.0},
		{-1.14, 0, 0.0},
		{0.0, 0.24, 0.0},
		{1.14, 0, -0.58},
	}
	for i := 0; i < opts.Barrels && i < len(caskCoords); i++ {
		rad, h := 0.24, 0.68
		if i == 2 {
			rad, h = 0.18, 0.44
		}
		mdstAddOakBarrel(s, caskCoords[i][0], caskCoords[i][1], caskCoords[i][2], rad, h, false)
	}
}

func mdstBuildColumn(s *mdstSlots, opts mdstOptions, rng *mdstRNG) {
	// Heavy riveted cast-iron & brick reboiler base.
	s.hearth.addLathe(-0.28, 0, []mdstProfilePt{
		{r: 0.72, y: 0},
		{r: 0.72, y: 0.10},
		{r: 0.66, y: 0.12},
		{r: 0.66, y: 0.50},
		{r: 0.70, y: 0.54},
	}, 20, true, true)
	s.trim.addBox(-0.46, 0.10, 0.62, -0.10, 0.42, 0.70)
	if opts.Glow {
		s.glow.addBox(-0.41, 0.14, 0.68, -0.15, 0.36, 0.71)
	}

	// Wide reboiler kettle drum.
	s.metal.addLathe(-0.28, 0, []mdstProfilePt{
		{r: 0.62, y: 0.52},
		{r: 0.64, y: 0.60},
		{r: 0.64, y: 1.18},
		{r: 0.54, y: 1.32},
		{r: 0.28, y: 1.44},
	}, 24, true, false)
	mdstAddGauge(s, mdstVec3{-0.86, 1.02, 0.28}, mdstVec3{-0.7, 0.2, 0.7}, mdstVec3{-0.5, 0, 0.86}, 0.08)

	// Tall fractional reflux column with 5 stacked bubble-plate sight-glass tiers.
	colX, colZ := -0.28, 0.0
	const tiers = 5
	tierH := 0.42
	colBaseY := 1.44
	colTopY := colBaseY + float64(tiers)*tierH
	s.metal.addCylinder(mdstVec3{colX, colBaseY, colZ}, mdstVec3{colX, colTopY, colZ}, 0.26, 0.26, 20, false, false)

	for t := 0; t < tiers; t++ {
		ty := colBaseY + float64(t)*tierH
		// Bolted brass flange collar between tiers.
		s.trim.addTorus(mdstVec3{colX, ty, colZ}, mdstVec3{0, 1, 0}, 0.285, 0.024, 20, 8)
		// Front sight-glass porthole on each bubble-plate tier.
		mdstAddSightGlass(s, mdstVec3{colX, ty + tierH*0.5, colZ + 0.26}, mdstVec3{0, 0, 1}, 0.082)
		if opts.Glow && t%2 == 0 {
			s.glow.addSphere(colX, ty+tierH*0.5, colZ+0.24, 0.042, 0.042, 0.020, 6, 8)
		}
	}
	// Top flange & domed dephlegmator cap.
	s.trim.addTorus(mdstVec3{colX, colTopY, colZ}, mdstVec3{0, 1, 0}, 0.285, 0.024, 20, 8)
	s.metal.addLathe(colX, colZ, []mdstProfilePt{
		{r: 0.26, y: colTopY},
		{r: 0.24, y: colTopY + 0.14},
		{r: 0.14, y: colTopY + 0.26},
		{r: 0.07, y: colTopY + 0.34},
	}, 20, false, true)

	// Overhead vapor crossover pipe to vertical shell-and-tube product cooler.
	coolerX := 0.56
	overPts := []mdstVec3{
		{colX, colTopY + 0.34, 0},
		{colX, colTopY + 0.52, 0},
		{0.14, colTopY + 0.56, 0},
		{coolerX, colTopY + 0.44, 0},
		{coolerX, 2.55, 0},
	}
	s.metal.addTube(overPts, []float64{0.064, 0.058, 0.054, 0.052, 0.048}, 12, true)

	// Vertical tubular product cooler on steel frame legs.
	s.metal.addCylinder(mdstVec3{coolerX, 0.62, 0}, mdstVec3{coolerX, 2.55, 0}, 0.16, 0.16, 18, true, true)
	s.trim.addTorus(mdstVec3{coolerX, 0.85, 0}, mdstVec3{0, 1, 0}, 0.175, 0.018, 16, 6)
	s.trim.addTorus(mdstVec3{coolerX, 2.32, 0}, mdstVec3{0, 1, 0}, 0.175, 0.018, 16, 6)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2 * math.Pi / 3.0
		s.trim.addCylinder(
			mdstVec3{coolerX + 0.13*math.Cos(ang), 0.65, 0.13 * math.Sin(ang)},
			mdstVec3{coolerX + 0.22*math.Cos(ang), 0, 0.22 * math.Sin(ang)},
			0.024, 0.022, 8, true, true,
		)
	}
	// Parrot spirit-safe cylinder at cooler outlet.
	s.trim.addCylinder(mdstVec3{coolerX, 0.28, 0.22}, mdstVec3{coolerX, 0.62, 0.22}, 0.040, 0.040, 12, true, true)
	s.metal.addCylinder(mdstVec3{coolerX, 0.64, 0}, mdstVec3{coolerX, 0.56, 0.22}, 0.020, 0.020, 8, true, true)

	// Optional receiving oak barrels.
	bCoords := [][2]float64{
		{1.22, 0.05},
		{1.22, -0.68},
		{-1.34, 0.0},
		{1.22, 0.72},
	}
	for i := 0; i < opts.Barrels && i < len(bCoords); i++ {
		ox := bCoords[i][0] + rng.rangeF(-0.02, 0.02)
		oz := bCoords[i][1] + rng.rangeF(-0.02, 0.02)
		mdstAddOakBarrel(s, ox, 0, oz, 0.28, 0.84, false)
	}
}

func mdstBuildCellar(s *mdstSlots, opts mdstOptions, rng *mdstRNG) {
	// Low stone cellar plinth under central pot still.
	s.hearth.addBox(-0.78, 0, -0.78, 0.78, 0.10, 0.78)
	neckTop := mdstAddPotStillCore(s, 0, 0, 0.86, opts.Glow, rng)

	// Swan-neck curving cleanly to a compact back-right condenser pipe.
	swanPts := []mdstVec3{
		neckTop,
		{neckTop.x + 0.06, neckTop.y + 0.20, -0.05},
		{neckTop.x + 0.28, neckTop.y + 0.30, -0.18},
		{0.58, neckTop.y + 0.14, -0.34},
		{0.66, 1.12, -0.44},
		{0.66, 0.12, -0.44},
	}
	s.metal.addTube(swanPts, []float64{0.095, 0.082, 0.070, 0.056, 0.044, 0.036}, 12, true)
	s.metal.addCylinder(mdstVec3{0.66, 0.28, -0.44}, mdstVec3{0.66, 1.18, -0.44}, 0.12, 0.12, 14, true, true)

	// Left and right heavy timber barrel ricks.
	rickXs := []float64{-1.42, 1.42}
	for _, rx := range rickXs {
		// Two longitudinal sleeper rails & end cross-chocks.
		s.wood.addBox(rx-0.46, 0, -0.56, rx+0.46, 0.12, -0.42)
		s.wood.addBox(rx-0.46, 0, 0.42, rx+0.46, 0.12, 0.56)
		s.wood.addBox(rx-0.44, 0.12, -0.56, rx-0.32, 0.22, 0.56)
		s.wood.addBox(rx+0.32, 0.12, -0.56, rx+0.44, 0.22, 0.56)
		// Second-tier rack uprights when barrels >= 3.
		if opts.Barrels >= 3 {
			for _, ux := range []float64{rx - 0.42, rx + 0.42} {
				for _, uz := range []float64{-0.52, 0.52} {
					s.wood.addBox(ux-0.045, 0.12, uz-0.045, ux+0.045, 0.96, uz+0.045)
				}
			}
			s.wood.addBox(rx-0.46, 0.88, -0.56, rx+0.46, 0.96, -0.42)
			s.wood.addBox(rx-0.46, 0.88, 0.42, rx+0.46, 0.96, 0.56)
		}
	}

	// Horizontal oak whiskey aging barrels placed symmetrically on the timber ricks.
	barrelSlots := [][3]float64{
		{-1.42, 0.48, 0.0},
		{1.42, 0.48, 0.0},
		{-1.42, 1.26, 0.0},
		{1.42, 1.26, 0.0},
	}
	for i := 0; i < opts.Barrels && i < len(barrelSlots); i++ {
		bs := barrelSlots[i]
		jitter := rng.rangeF(-0.02, 0.02)
		mdstAddHorizontalBarrel(s, mdstVec3{bs[0], bs[1], bs[2] + jitter}, mdstVec3{0, 0, 1}, 0.29, 0.88)
	}
}

func mdstMaterials(preset, finish string, rng *mdstRNG) [6]scenemodel.Material {
	// 0: metal (still kettle / tanks / column)
	metalCol := [3]float32{0.78, 0.46, 0.27} // burnished copper
	metalMet, metalRough := float32(0.88), float32(0.28)
	switch finish {
	case "aged":
		metalCol = [3]float32{0.54, 0.39, 0.29}
		metalMet, metalRough = 0.72, 0.48
	case "steel":
		metalCol = [3]float32{0.77, 0.80, 0.83}
		metalMet, metalRough = 0.90, 0.24
	case "brass":
		metalCol = [3]float32{0.79, 0.64, 0.30}
		metalMet, metalRough = 0.88, 0.26
	case "alchemy":
		metalCol = [3]float32{0.48, 0.38, 0.27}
		metalMet, metalRough = 0.82, 0.34
	}

	// 1: hearth (brick / stone / concrete / oak table)
	hearthCol := [3]float32{0.55, 0.26, 0.20}
	hearthMet, hearthRough := float32(0.02), float32(0.84)
	switch preset {
	case "moonshine":
		hearthCol = [3]float32{0.43, 0.41, 0.39}
		hearthRough = 0.88
	case "brewery":
		hearthCol = [3]float32{0.36, 0.38, 0.40}
		hearthMet, hearthRough = 0.12, 0.74
	case "alchemist":
		hearthCol = [3]float32{0.29, 0.21, 0.15}
		hearthMet, hearthRough = 0.04, 0.68
	case "column":
		hearthCol = [3]float32{0.28, 0.29, 0.31}
		hearthMet, hearthRough = 0.52, 0.58
	}

	// 2: wood (oak barrel staves & timber ricks)
	woodCol := [3]float32{0.43, 0.29, 0.17}

	// 3: trim (brass gauges / iron hoops / steel clamps)
	trimCol := [3]float32{0.78, 0.61, 0.27}
	trimMet, trimRough := float32(0.86), float32(0.28)
	if finish == "steel" || preset == "brewery" {
		trimCol = [3]float32{0.30, 0.33, 0.36}
		trimMet, trimRough = 0.84, 0.36
	} else if preset == "moonshine" {
		trimCol = [3]float32{0.22, 0.22, 0.24}
		trimMet, trimRough = 0.78, 0.52
	}

	// 4: glass (sight-glass / alembic flasks / stoneware jugs)
	glassCol := [3]float32{0.66, 0.82, 0.86}
	glassMet, glassRough := float32(0.05), float32(0.10)
	if preset == "moonshine" {
		glassCol = [3]float32{0.72, 0.61, 0.48}
		glassMet, glassRough = 0.02, 0.42
	}

	// 5: glow (firebox embers or glowing alchemy distillate)
	glowCol := [3]float32{1.0, 0.42, 0.10}
	glowEmissive := [3]float32{1.9, 0.78, 0.18}
	if preset == "alchemist" || finish == "alchemy" {
		if rng.float64() < 0.5 {
			// Emerald-cyan alchemy distillate.
			glowCol = [3]float32{0.23, 0.95, 0.54}
			glowEmissive = [3]float32{0.42, 1.75, 0.96}
		} else {
			// Arcane violet distillate.
			glowCol = [3]float32{0.65, 0.32, 1.0}
			glowEmissive = [3]float32{1.15, 0.52, 1.85}
		}
	}

	return [6]scenemodel.Material{
		{
			Name:      "distillery_metal",
			BaseColor: math3d.Vec4{X: metalCol[0], Y: metalCol[1], Z: metalCol[2], W: 1.0},
			Metallic:  metalMet,
			Roughness: metalRough,
		},
		{
			Name:      "distillery_hearth",
			BaseColor: math3d.Vec4{X: hearthCol[0], Y: hearthCol[1], Z: hearthCol[2], W: 1.0},
			Metallic:  hearthMet,
			Roughness: hearthRough,
		},
		{
			Name:      "distillery_wood",
			BaseColor: math3d.Vec4{X: woodCol[0], Y: woodCol[1], Z: woodCol[2], W: 1.0},
			Metallic:  0.03,
			Roughness: 0.74,
		},
		{
			Name:      "distillery_trim",
			BaseColor: math3d.Vec4{X: trimCol[0], Y: trimCol[1], Z: trimCol[2], W: 1.0},
			Metallic:  trimMet,
			Roughness: trimRough,
		},
		{
			Name:      "distillery_glass",
			BaseColor: math3d.Vec4{X: glassCol[0], Y: glassCol[1], Z: glassCol[2], W: 1.0},
			Metallic:  glassMet,
			Roughness: glassRough,
		},
		{
			Name:      "distillery_glow",
			BaseColor: math3d.Vec4{X: glowCol[0], Y: glowCol[1], Z: glowCol[2], W: 1.0},
			Emissive:  math3d.Vec3{X: glowEmissive[0], Y: glowEmissive[1], Z: glowEmissive[2]},
			Metallic:  0.04,
			Roughness: 0.22,
		},
	}
}

func mdstBuild(opts mdstOptions) (*scenemodel.Built, mdstReport, error) {
	finish := mdstResolveFinish(opts.Preset, opts.Finish)
	rng := mdstNewRNG(opts.Seed)
	slots := mdstNewSlots()

	switch opts.Preset {
	case "copper":
		mdstBuildCopper(slots, opts, rng)
	case "moonshine":
		mdstBuildMoonshine(slots, opts, rng)
	case "brewery":
		mdstBuildBrewery(slots, opts, rng)
	case "alchemist":
		mdstBuildAlchemist(slots, opts, rng)
	case "column":
		mdstBuildColumn(slots, opts, rng)
	case "cellar":
		mdstBuildCellar(slots, opts, rng)
	default:
		return nil, mdstReport{}, fmt.Errorf("gen mesh distillery: unknown style %q", opts.Preset)
	}

	// Ground all geometry cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range slots.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(opts.Scale)
	yShift := float32(-minY)
	for _, sub := range slots.all() {
		for i := range sub.positions {
			sub.positions[i].X *= sc
			sub.positions[i].Y = (sub.positions[i].Y + yShift) * sc
			sub.positions[i].Z *= sc
		}
	}

	mats := mdstMaterials(opts.Preset, finish, rng)
	subs := slots.all()
	parts := make([]scenemodel.Part, 0, len(subs))
	for i, sub := range subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("distillery")
	if err := root.AddChild(node); err != nil {
		return nil, mdstReport{}, fmt.Errorf("gen mesh distillery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"distillery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "distillery",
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

	rep := mdstReport{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Barrels:   opts.Barrels,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Materials: len(parts),
		Submeshes: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mdstCleanVec3(bMin),
		BoundsMax: mdstCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdstCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mdstWriteGLB(outPath string, opts mdstOptions) (mdstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdstReport{}, errors.New("gen mesh distillery: output path is required")
	}
	built, rep, err := mdstBuild(opts)
	if err != nil {
		return mdstReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdstReport{}, fmt.Errorf("gen mesh distillery: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdstReport{}, fmt.Errorf("gen mesh distillery: mkdir: %w", err)
	}
	if err := mdstWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdstReport{}, fmt.Errorf("gen mesh distillery: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdistillery-*.tmp")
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
