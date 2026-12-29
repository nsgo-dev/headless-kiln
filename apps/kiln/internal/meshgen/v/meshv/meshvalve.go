package meshv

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mvlvDefaultPreset  = "gate"
	mvlvDefaultScale   = 1.0
	mvlvDefaultSpokes  = 5
	mvlvDefaultGauge   = true
	mvlvDefaultFlanges = true
	mvlvDefaultSeed    = int64(1)

	mvlvMinSpokes = 4
	mvlvMaxSpokes = 6
)

var MeshvalveCommand = &clikit.Command{
	Name:    "meshvalve",
	Summary: "Generate procedural industrial pipe gate-valve, refinery manifold, brass bulkhead valve, ball valve, wellhead tree, and puzzle console GLBs (gate, manifold, brass, ball, christmas, puzzle)",
	Define:  mvlvDefine,
}

type mvlvOptions struct {
	Preset  string
	Scale   float64
	Spokes  int
	Gauge   bool
	Flanges bool
	Color   string
	Seed    int64
}

type mvlvResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Spokes    int        `json:"spokes"`
	Gauge     bool       `json:"gauge"`
	Flanges   bool       `json:"flanges"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

func mvlvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		spokes  int
		gauge   bool
		flanges bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mvlvDefaultPreset, "valve `style`: gate, manifold, brass, ball, christmas, or puzzle; kiln gen mesh wellhead is the full version of christmas")
	fs.Float64Var(&scale, "scale", mvlvDefaultScale, "uniform prop `scale` multiplier (> 0)")
	fs.IntVar(&spokes, "spokes", mvlvDefaultSpokes, "number of handwheel `spokes` (4..6)")
	fs.BoolVar(&gauge, "gauge", mvlvDefaultGauge, "include brass dial pressure gauge")
	fs.BoolVar(&flanges, "flanges", mvlvDefaultFlanges, "include bolted pipe mating flanges")
	fs.StringVar(&color, "color", "", "handwheel and finish `color`: red, yellow, blue, brass, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mvlvDefaultSeed, "deterministic PRNG `seed` for bolt rotation, gauge needles, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh valve takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh valve needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "gate", "manifold", "brass", "ball", "christmas", "puzzle":
		default:
			return clikit.Usagef("-style must be gate, manifold, brass, ball, christmas, or puzzle, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if spokes < mvlvMinSpokes || spokes > mvlvMaxSpokes {
			return clikit.Usagef("-spokes must be in [%d, %d], got %d", mvlvMinSpokes, mvlvMaxSpokes, spokes)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm == "" {
			colorNorm = mvlvDefaultColorForPreset(presetNorm)
		}
		switch colorNorm {
		case "red", "yellow", "blue", "brass", "rusted":
		default:
			return clikit.Usagef("-color must be red, yellow, blue, brass, or rusted, got %q", color)
		}

		opts := mvlvOptions{
			Preset:  presetNorm,
			Scale:   scale,
			Spokes:  spokes,
			Gauge:   gauge,
			Flanges: flanges,
			Color:   colorNorm,
			Seed:    seed,
		}

		rep, err := mvlvWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		rep.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshvalve"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, spokes=%d, gauge=%t, flanges=%t, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Spokes, rep.Gauge, rep.Flanges, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &rep, &rep.Result)
	}
}

func mvlvDefaultColorForPreset(preset string) string {
	switch preset {
	case "brass":
		return "brass"
	case "ball":
		return "yellow"
	default:
		return "red"
	}
}

// mvlvRNG is a deterministic splitmix64 PRNG so outputs are bit-identical across runs.
type mvlvRNG struct {
	state uint64
}

func mvlvNewRNG(seed int64) *mvlvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mvlvRNG{state: s}
}

func (r *mvlvRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mvlvRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mvlvRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mvlvVec3 is an internal float64 3D vector for geometry construction.
type mvlvVec3 struct {
	x, y, z float64
}

func mvlvAdd(a, b mvlvVec3) mvlvVec3           { return mvlvVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mvlvSub(a, b mvlvVec3) mvlvVec3           { return mvlvVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mvlvScale(a mvlvVec3, s float64) mvlvVec3 { return mvlvVec3{a.x * s, a.y * s, a.z * s} }

func mvlvDot(a, b mvlvVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mvlvCross(a, b mvlvVec3) mvlvVec3 {
	return mvlvVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mvlvNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mvlvUnit(a mvlvVec3) mvlvVec3 {
	nx, ny, nz := mvlvNormalize3(a.x, a.y, a.z)
	return mvlvVec3{nx, ny, nz}
}

func mvlvOrthoBasis(axis mvlvVec3) (mvlvVec3, mvlvVec3, mvlvVec3) {
	w := mvlvUnit(axis)
	ref := mvlvVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mvlvVec3{1, 0, 0}
	}
	u := mvlvUnit(mvlvCross(ref, w))
	v := mvlvUnit(mvlvCross(w, u))
	return u, v, w
}

func mvlvTriNormal(p0, p1, p2 mvlvVec3) (float64, float64, float64) {
	e1 := mvlvSub(p1, p0)
	e2 := mvlvSub(p2, p0)
	c := mvlvCross(e1, e2)
	return mvlvNormalize3(c.x, c.y, c.z)
}

// mvlvSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mvlvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mvlvSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mvlvNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mvlvSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mvlvSubmesh) addFlatQuad(p0, p1, p2, p3 mvlvVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mvlvTriNormal(p0, p1, p2)
	ia := m.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	id := m.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// mvlvAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mvlvAddBox(m *mvlvSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addFlatQuad(mvlvVec3{x0, y0, z1}, mvlvVec3{x1, y0, z1}, mvlvVec3{x1, y1, z1}, mvlvVec3{x0, y1, z1}, 0, 0, sx, sy)
	// -Z back
	m.addFlatQuad(mvlvVec3{x1, y0, z0}, mvlvVec3{x0, y0, z0}, mvlvVec3{x0, y1, z0}, mvlvVec3{x1, y1, z0}, 0, 0, sx, sy)
	// +X right
	m.addFlatQuad(mvlvVec3{x1, y0, z1}, mvlvVec3{x1, y0, z0}, mvlvVec3{x1, y1, z0}, mvlvVec3{x1, y1, z1}, 0, 0, sz, sy)
	// -X left
	m.addFlatQuad(mvlvVec3{x0, y0, z0}, mvlvVec3{x0, y0, z1}, mvlvVec3{x0, y1, z1}, mvlvVec3{x0, y1, z0}, 0, 0, sz, sy)
	// +Y top
	m.addFlatQuad(mvlvVec3{x0, y1, z1}, mvlvVec3{x1, y1, z1}, mvlvVec3{x1, y1, z0}, mvlvVec3{x0, y1, z0}, 0, 0, sx, sz)
	// -Y bottom
	m.addFlatQuad(mvlvVec3{x0, y0, z0}, mvlvVec3{x1, y0, z0}, mvlvVec3{x1, y0, z1}, mvlvVec3{x0, y0, z1}, 0, 0, sx, sz)
}

// mvlvAddOrientedBox adds a box centered at center with orthonormal axes (u, v, w) and extents (su, sv, sw).
func mvlvAddOrientedBox(m *mvlvSubmesh, center, u, v, w mvlvVec3, su, sv, sw float64) {
	if su <= 1e-8 || sv <= 1e-8 || sw <= 1e-8 {
		return
	}
	u = mvlvUnit(u)
	v = mvlvUnit(v)
	w = mvlvUnit(w)
	hu := mvlvScale(u, su*0.5)
	hv := mvlvScale(v, sv*0.5)
	hw := mvlvScale(w, sw*0.5)

	pt := func(suSign, svSign, swSign float64) mvlvVec3 {
		return mvlvAdd(center, mvlvAdd(mvlvAdd(mvlvScale(hu, suSign), mvlvScale(hv, svSign)), mvlvScale(hw, swSign)))
	}

	// +w
	m.addFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, su, sv)
	// -w
	m.addFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, su, sv)
	// +u
	m.addFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, sw, sv)
	// -u
	m.addFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, sw, sv)
	// +v
	m.addFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, su, sw)
	// -v
	m.addFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, su, sw)
}

// mvlvAddCylinder adds a cylinder or frustum from p0 to p1 with radii r0, r1 and segs radial subdivisions.
func mvlvAddCylinder(m *mvlvSubmesh, p0, p1 mvlvVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mvlvSub(p1, p0)
	length := math.Sqrt(mvlvDot(axis, axis))
	if length <= 1e-8 || segs < 3 {
		return
	}
	u, v, w := mvlvOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mvlvAdd(mvlvScale(u, ca), mvlvScale(v, sa))
		n := mvlvUnit(mvlvAdd(rad, mvlvScale(w, slope)))

		q0 := mvlvAdd(p0, mvlvScale(rad, r0))
		q1 := mvlvAdd(p1, mvlvScale(rad, r1))
		m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i2, i3)
		m.addTri(i0, i3, i1)
	}

	if cap0 && r0 > 1e-8 {
		nw := mvlvScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mvlvAdd(mvlvScale(u, ca), mvlvScale(v, sa))
			q := mvlvAdd(p0, mvlvScale(rad, r0))
			m.addVertex(q.x, q.y, q.z, nw.x, nw.y, nw.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			a := ringStart + uint32(i)
			b := ringStart + uint32((i+1)%segs)
			m.addTri(cIdx, b, a)
		}
	}

	if cap1 && r1 > 1e-8 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mvlvAdd(mvlvScale(u, ca), mvlvScale(v, sa))
			q := mvlvAdd(p1, mvlvScale(rad, r1))
			m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			a := ringStart + uint32(i)
			b := ringStart + uint32((i+1)%segs)
			m.addTri(cIdx, a, b)
		}
	}
}

// mvlvAddTorus adds a torus centered at center with symmetry axis axis.
func mvlvAddTorus(m *mvlvSubmesh, center, axis mvlvVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-8 || minorR <= 1e-8 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	u, v, w := mvlvOrthoBasis(axis)
	baseIdx := uint32(len(m.positions))
	cols := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mvlvAdd(mvlvScale(u, ct), mvlvScale(v, st))
		ringCenter := mvlvAdd(center, mvlvScale(radDir, majorR))

		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mvlvAdd(mvlvScale(radDir, cp), mvlvScale(w, sp))
			p := mvlvAdd(ringCenter, mvlvScale(n, minorR))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu*4.0, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i*cols+j)
			b := baseIdx + uint32((i+1)*cols+j)
			c := baseIdx + uint32((i+1)*cols+j+1)
			d := baseIdx + uint32(i*cols+j+1)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// mvlvAddLathe revolves a 2D profile (axisOffset, radius) around (origin, axis).
func mvlvAddLathe(m *mvlvSubmesh, origin, axis mvlvVec3, profile [][2]float64, segs int, capStart, capEnd bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	u, v, w := mvlvOrthoBasis(axis)
	rows := len(profile)
	cols := segs + 1

	// Compute smooth radial/axial normals along profile.
	profN := make([][2]float64, rows)
	for r := 0; r < rows; r++ {
		var da, dr float64
		if r == 0 {
			da = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		} else if r == rows-1 {
			da = profile[r][0] - profile[r-1][0]
			dr = profile[r][1] - profile[r-1][1]
		} else {
			da = profile[r+1][0] - profile[r-1][0]
			dr = profile[r+1][1] - profile[r-1][1]
		}
		// Outward normal for increasing axial coordinate is (dr, -da) -> radial=+da, axial=-dr.
		nr, na := da, -dr
		l := math.Sqrt(nr*nr + na*na)
		if l < 1e-12 {
			profN[r] = [2]float64{1, 0}
		} else {
			profN[r] = [2]float64{nr / l, na / l}
		}
	}

	baseIdx := uint32(len(m.positions))
	for r := 0; r < rows; r++ {
		aOff := profile[r][0]
		rad := profile[r][1]
		nr, na := profN[r][0], profN[r][1]
		tv := float64(r) / float64(rows-1)
		center := mvlvAdd(origin, mvlvScale(w, aOff))
		for s := 0; s <= segs; s++ {
			tu := float64(s) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mvlvAdd(mvlvScale(u, ca), mvlvScale(v, sa))
			p := mvlvAdd(center, mvlvScale(radDir, rad))
			n := mvlvAdd(mvlvScale(radDir, nr), mvlvScale(w, na))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for r := 0; r < rows-1; r++ {
		for s := 0; s < segs; s++ {
			a := baseIdx + uint32(r*cols+s)
			b := baseIdx + uint32(r*cols+s+1)
			c := baseIdx + uint32((r+1)*cols+s+1)
			d := baseIdx + uint32((r+1)*cols+s)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capStart && profile[0][1] > 1e-8 {
		p0 := mvlvAdd(origin, mvlvScale(w, profile[0][0]))
		nw := mvlvScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s < segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mvlvAdd(mvlvScale(u, ca), mvlvScale(v, sa))
			q := mvlvAdd(p0, mvlvScale(radDir, profile[0][1]))
			m.addVertex(q.x, q.y, q.z, nw.x, nw.y, nw.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, ringStart+uint32((s+1)%segs), ringStart+uint32(s))
		}
	}

	if capEnd && profile[rows-1][1] > 1e-8 {
		p1 := mvlvAdd(origin, mvlvScale(w, profile[rows-1][0]))
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s < segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mvlvAdd(mvlvScale(u, ca), mvlvScale(v, sa))
			q := mvlvAdd(p1, mvlvScale(radDir, profile[rows-1][1]))
			m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, ringStart+uint32(s), ringStart+uint32((s+1)%segs))
		}
	}
}

// mvlvMeshSet holds the distinct material submeshes for a valve assembly.
type mvlvMeshSet struct {
	body   mvlvSubmesh // Cast-iron / forged steel / brass valve body and bonnet
	wheel  mvlvSubmesh // Painted spoked handwheel or insulated lever grip
	stem   mvlvSubmesh // Threaded rising steel/brass stem and packing gland
	bolts  mvlvSubmesh // Hex flange bolts, bonnet studs, nuts, and washers
	gauge  mvlvSubmesh // Pressure gauge dial face and dial graphics
	pipes  mvlvSubmesh // Pipe stubs, mating collars, concrete curb / mounting base
	accent mvlvSubmesh // Secondary painted accents, gauge needles, or emissive puzzle lamps
}

func (ms *mvlvMeshSet) allSubmeshes() []*mvlvSubmesh {
	return []*mvlvSubmesh{&ms.body, &ms.wheel, &ms.stem, &ms.bolts, &ms.gauge, &ms.pipes, &ms.accent}
}

// mvlvAddHexBolt adds a washer, hexagonal bolt head, and short threaded stud tip along axis.
func mvlvAddHexBolt(bolts *mvlvSubmesh, base, axis mvlvVec3, headR, headH float64) {
	w := mvlvUnit(axis)
	pWasher := mvlvAdd(base, mvlvScale(w, headH*0.22))
	pHead := mvlvAdd(pWasher, mvlvScale(w, headH))
	pTip := mvlvAdd(pHead, mvlvScale(w, headH*0.28))
	mvlvAddCylinder(bolts, base, pWasher, headR*1.2, headR*1.2, 10, true, true)
	mvlvAddCylinder(bolts, pWasher, pHead, headR, headR, 6, true, true)
	mvlvAddCylinder(bolts, pHead, pTip, headR*0.52, headR*0.46, 8, false, true)
}

// mvlvAddBoltedFlange adds a circular pipe flange disc with raised sealing face and a ring of hex bolts.
func mvlvAddBoltedFlange(body, bolts *mvlvSubmesh, center, axis mvlvVec3, pipeR, flangeR, thickness float64, boltCount int, rng *mvlvRNG) {
	w := mvlvUnit(axis)
	p0 := mvlvAdd(center, mvlvScale(w, -thickness*0.5))
	p1 := mvlvAdd(center, mvlvScale(w, thickness*0.5))
	mvlvAddCylinder(body, p0, p1, flangeR, flangeR, 24, true, true)

	// Raised sealing face lip on outer side.
	pLip := mvlvAdd(p1, mvlvScale(w, thickness*0.18))
	mvlvAddCylinder(body, p1, pLip, pipeR*1.28, pipeR*1.26, 20, false, true)

	// Hub weld-neck transition on inner side.
	pHub := mvlvAdd(p0, mvlvScale(w, -thickness*0.55))
	mvlvAddCylinder(body, pHub, p0, pipeR*1.08, pipeR*1.32, 20, false, false)

	if boltCount <= 0 {
		return
	}
	u, v, _ := mvlvOrthoBasis(w)
	boltCircleR := pipeR + (flangeR-pipeR)*0.56
	boltR := math.Max(0.008, (flangeR-pipeR)*0.22)
	boltH := thickness * 0.42
	phase := rng.rangeF(0, 2.0*math.Pi/float64(boltCount))

	for i := 0; i < boltCount; i++ {
		ang := phase + float64(i)/float64(boltCount)*2.0*math.Pi
		radial := mvlvAdd(mvlvScale(u, math.Cos(ang)), mvlvScale(v, math.Sin(ang)))
		posFront := mvlvAdd(p1, mvlvScale(radial, boltCircleR))
		posBack := mvlvAdd(p0, mvlvScale(radial, boltCircleR))
		mvlvAddHexBolt(bolts, posFront, w, boltR, boltH)
		mvlvAddHexBolt(bolts, posBack, mvlvScale(w, -1), boltR, boltH*0.85)
	}
}

// mvlvAddThreadedStem adds an acme-threaded rising valve stem with hexagonal packing gland nut.
func mvlvAddThreadedStem(stem *mvlvSubmesh, base, axis mvlvVec3, length, radius float64) {
	w := mvlvUnit(axis)
	// Packing gland hex nut at the base.
	pNut0 := base
	pNut1 := mvlvAdd(base, mvlvScale(w, radius*1.8))
	mvlvAddCylinder(stem, pNut0, pNut1, radius*1.95, radius*1.95, 6, true, true)

	// Collar sleeve above gland nut.
	pCol1 := mvlvAdd(pNut1, mvlvScale(w, radius*1.1))
	mvlvAddCylinder(stem, pNut1, pCol1, radius*1.45, radius*1.35, 14, false, true)

	// Ribbed acme-threaded rod profile.
	threadStart := radius * 2.8
	if threadStart >= length*0.8 {
		mvlvAddCylinder(stem, base, mvlvAdd(base, mvlvScale(w, length)), radius, radius, 14, true, true)
		return
	}
	profile := make([][2]float64, 0, 32)
	profile = append(profile, [2]float64{threadStart * 0.85, radius * 0.95})
	ribs := 8
	span := length - threadStart
	step := span / float64(ribs)
	for i := 0; i < ribs; i++ {
		z0 := threadStart + float64(i)*step
		profile = append(profile,
			[2]float64{z0, radius * 0.86},
			[2]float64{z0 + step*0.28, radius * 1.08},
			[2]float64{z0 + step*0.62, radius * 1.08},
			[2]float64{z0 + step*0.86, radius * 0.86},
		)
	}
	profile = append(profile, [2]float64{length, radius * 0.92})
	mvlvAddLathe(stem, base, w, profile, 14, false, true)
}

// mvlvAddHandwheel adds a cast-iron or ornate brass spoked handwheel centered at center with normal axis.
func mvlvAddHandwheel(wheel, stem *mvlvSubmesh, center, axis mvlvVec3, wheelR, rimR float64, spokes int, ornate bool, rng *mvlvRNG) {
	u, v, w := mvlvOrthoBasis(axis)
	hubR := wheelR * 0.21
	hubH := rimR * 2.5

	// Central hub boss on wheel material.
	pHub0 := mvlvAdd(center, mvlvScale(w, -hubH*0.5))
	pHub1 := mvlvAdd(center, mvlvScale(w, hubH*0.5))
	mvlvAddCylinder(wheel, pHub0, pHub1, hubR*1.08, hubR*0.95, 16, true, true)

	// Retaining hex nut on top of hub.
	pNut1 := mvlvAdd(pHub1, mvlvScale(w, hubH*0.42))
	mvlvAddCylinder(stem, pHub1, pNut1, hubR*0.64, hubR*0.64, 6, true, true)

	// Outer toroidal rim (slightly dished upward along +w).
	dish := rimR * 0.9
	rimCenter := mvlvAdd(center, mvlvScale(w, dish))
	mvlvAddTorus(wheel, rimCenter, w, wheelR, rimR, 28, 12)

	// Spokes connecting hub to rim.
	phase := rng.rangeF(0, 2.0*math.Pi/float64(spokes))
	spokeR := rimR * 0.62
	for i := 0; i < spokes; i++ {
		ang := phase + float64(i)/float64(spokes)*2.0*math.Pi
		radDir := mvlvAdd(mvlvScale(u, math.Cos(ang)), mvlvScale(v, math.Sin(ang)))
		pStart := mvlvAdd(center, mvlvScale(radDir, hubR*0.75))
		pEnd := mvlvAdd(rimCenter, mvlvScale(radDir, wheelR-rimR*0.35))
		mvlvAddCylinder(wheel, pStart, pEnd, spokeR*1.18, spokeR*0.88, 10, false, false)

		if ornate {
			// Decorative beaded collar mid-spoke and finger knob on rim.
			pMid := mvlvAdd(pStart, mvlvScale(mvlvSub(pEnd, pStart), 0.52))
			pMidA := mvlvAdd(pMid, mvlvScale(radDir, -spokeR*0.9))
			pMidB := mvlvAdd(pMid, mvlvScale(radDir, spokeR*0.9))
			mvlvAddCylinder(wheel, pMidA, pMidB, spokeR*1.55, spokeR*1.55, 12, true, true)

			pKnob0 := mvlvAdd(rimCenter, mvlvScale(radDir, wheelR+rimR*0.6))
			pKnob1 := mvlvAdd(rimCenter, mvlvScale(radDir, wheelR+rimR*1.55))
			mvlvAddCylinder(wheel, pKnob0, pKnob1, rimR*0.62, rimR*0.35, 10, true, true)
		}
	}

	if ornate {
		// Inner decorative concentric ring for brass/steampunk wheels.
		mvlvAddTorus(wheel, mvlvAdd(center, mvlvScale(w, dish*0.5)), w, wheelR*0.52, rimR*0.42, 24, 8)
	}
}

// mvlvAddPressureGauge adds a dial pressure gauge on a brass siphon stem with needle and bezel.
func mvlvAddPressureGauge(body, gauge, stem, accent *mvlvSubmesh, base, stemAxis, faceDir mvlvVec3, radius float64, rng *mvlvRNG) {
	sw := mvlvUnit(stemAxis)
	fw := mvlvUnit(faceDir)
	// Ensure faceDir is roughly orthogonal to stemAxis.
	proj := mvlvDot(fw, sw)
	fw = mvlvUnit(mvlvSub(fw, mvlvScale(sw, proj)))
	if math.Sqrt(mvlvDot(fw, fw)) < 0.1 {
		fw, _, _ = mvlvOrthoBasis(sw)
	}
	fu := mvlvUnit(mvlvCross(sw, fw))
	fv := mvlvUnit(mvlvCross(fw, fu))

	stemLen := radius * 1.45
	stemR := radius * 0.18
	pStemTop := mvlvAdd(base, mvlvScale(sw, stemLen))
	mvlvAddCylinder(stem, base, pStemTop, stemR, stemR, 10, true, true)

	// Hex fitting nut near base of gauge stem.
	pNut0 := mvlvAdd(base, mvlvScale(sw, stemLen*0.18))
	pNut1 := mvlvAdd(base, mvlvScale(sw, stemLen*0.42))
	mvlvAddCylinder(stem, pNut0, pNut1, stemR*1.85, stemR*1.85, 6, true, true)

	// Cylindrical brass gauge casing centered above stem.
	dialCenter := mvlvAdd(pStemTop, mvlvScale(sw, radius*0.92))
	caseDepth := radius * 0.56
	pBack := mvlvAdd(dialCenter, mvlvScale(fw, -caseDepth*0.5))
	pFront := mvlvAdd(dialCenter, mvlvScale(fw, caseDepth*0.5))
	mvlvAddCylinder(stem, pBack, pFront, radius*1.08, radius*1.12, 20, true, true)

	// Bezel lip torus around front face.
	mvlvAddTorus(stem, pFront, fw, radius*1.02, radius*0.11, 20, 8)

	// Recessed cream/white dial face disc.
	pDial0 := mvlvAdd(pFront, mvlvScale(fw, -caseDepth*0.08))
	pDial1 := mvlvAdd(pFront, mvlvScale(fw, caseDepth*0.04))
	mvlvAddCylinder(gauge, pDial0, pDial1, radius*0.92, radius*0.92, 20, false, true)

	// Pressure needle rotated deterministically by rng.
	needleAng := rng.rangeF(-2.1, 2.1)
	needleDir := mvlvAdd(mvlvScale(fu, math.Sin(needleAng)), mvlvScale(fv, math.Cos(needleAng)))
	needleSide := mvlvUnit(mvlvCross(fw, needleDir))
	needleLen := radius * 0.72
	needleCenter := mvlvAdd(pDial1, mvlvAdd(mvlvScale(fw, radius*0.04), mvlvScale(needleDir, needleLen*0.28)))
	mvlvAddOrientedBox(accent, needleCenter, needleSide, needleDir, fw, radius*0.08, needleLen, radius*0.05)

	// Center pin cap.
	mvlvAddCylinder(body, pDial1, mvlvAdd(pDial1, mvlvScale(fw, radius*0.1)), radius*0.13, radius*0.1, 10, false, true)
}

// mvlvAddGateValveCore adds a flanged cast-iron or brass gate valve unit centered at center.
func mvlvAddGateValveCore(ms *mvlvMeshSet, center, pipeAxis, stemAxis mvlvVec3, unit float64, spokes int, includeFlanges, includeGauge, ornate bool, rng *mvlvRNG) {
	pw := mvlvUnit(pipeAxis)
	sw := mvlvUnit(stemAxis)
	side := mvlvUnit(mvlvCross(pw, sw))

	pipeR := 0.105 * unit
	flangeR := 0.195 * unit
	flangeT := 0.042 * unit
	halfRun := 0.34 * unit

	// Central valve body chamber along pipeAxis.
	bodyProf := [][2]float64{
		{-0.22 * unit, pipeR * 1.15},
		{-0.16 * unit, pipeR * 1.48},
		{-0.09 * unit, pipeR * 1.72},
		{0.0, pipeR * 1.82},
		{0.09 * unit, pipeR * 1.72},
		{0.16 * unit, pipeR * 1.48},
		{0.22 * unit, pipeR * 1.15},
	}
	mvlvAddLathe(&ms.body, center, pw, bodyProf, 20, true, true)

	// Gate wedge housing bulge perpendicular to pipe along stemAxis.
	gateBoxCenter := mvlvAdd(center, mvlvScale(sw, 0.08*unit))
	mvlvAddOrientedBox(&ms.body, gateBoxCenter, pw, sw, side, 0.20*unit, 0.34*unit, 0.28*unit)

	// Pipe stubs extending in both directions.
	pLeft := mvlvAdd(center, mvlvScale(pw, -halfRun))
	pRight := mvlvAdd(center, mvlvScale(pw, halfRun))
	mvlvAddCylinder(&ms.pipes, pLeft, mvlvAdd(center, mvlvScale(pw, -0.18*unit)), pipeR, pipeR, 20, true, false)
	mvlvAddCylinder(&ms.pipes, mvlvAdd(center, mvlvScale(pw, 0.18*unit)), pRight, pipeR, pipeR, 20, false, true)

	if includeFlanges {
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvAdd(pLeft, mvlvScale(pw, flangeT*0.5)), mvlvScale(pw, -1), pipeR, flangeR, flangeT, 8, rng)
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvAdd(pRight, mvlvScale(pw, -flangeT*0.5)), pw, pipeR, flangeR, flangeT, 8, rng)
	}

	// Bolted bonnet collar and neck rising along stemAxis.
	bonnetBase := mvlvAdd(center, mvlvScale(sw, 0.22*unit))
	bonnetFlangeTop := mvlvAdd(bonnetBase, mvlvScale(sw, 0.048*unit))
	mvlvAddCylinder(&ms.body, bonnetBase, bonnetFlangeTop, 0.165*unit, 0.165*unit, 18, true, true)

	// Bonnet flange bolts.
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2.0 * math.Pi
		rad := mvlvAdd(mvlvScale(pw, math.Cos(ang)), mvlvScale(side, math.Sin(ang)))
		bPos := mvlvAdd(bonnetFlangeTop, mvlvScale(rad, 0.132*unit))
		mvlvAddHexBolt(&ms.bolts, bPos, sw, 0.015*unit, 0.022*unit)
	}

	// Bonnet dome / yoke neck.
	neckProf := [][2]float64{
		{0.0, 0.125 * unit},
		{0.07 * unit, 0.105 * unit},
		{0.15 * unit, 0.068 * unit},
		{0.21 * unit, 0.078 * unit},
		{0.24 * unit, 0.062 * unit},
	}
	mvlvAddLathe(&ms.body, bonnetFlangeTop, sw, neckProf, 16, false, true)

	// Rising threaded stem.
	stemBase := mvlvAdd(bonnetFlangeTop, mvlvScale(sw, 0.23*unit))
	stemLen := 0.26 * unit
	mvlvAddThreadedStem(&ms.stem, stemBase, sw, stemLen, 0.024*unit)

	// Spoked handwheel mounted near top of stem.
	wheelPos := mvlvAdd(stemBase, mvlvScale(sw, stemLen*0.78))
	mvlvAddHandwheel(&ms.wheel, &ms.stem, wheelPos, sw, 0.245*unit, 0.024*unit, spokes, ornate, rng)

	// Optional pressure gauge tapped into bonnet shoulder.
	if includeGauge {
		gaugeBase := mvlvAdd(bonnetFlangeTop, mvlvAdd(mvlvScale(pw, 0.11*unit), mvlvScale(sw, 0.03*unit)))
		mvlvAddPressureGauge(&ms.body, &ms.gauge, &ms.stem, &ms.accent, gaugeBase, sw, side, 0.068*unit, rng)
	}
}

// mvlvBuildGate builds the classic flanged cast-iron industrial gate valve style.
func mvlvBuildGate(ms *mvlvMeshSet, opts mvlvOptions, rng *mvlvRNG) {
	center := mvlvVec3{0, 0.32, 0}
	mvlvAddGateValveCore(ms, center, mvlvVec3{1, 0, 0}, mvlvVec3{0, 1, 0}, 1.0, opts.Spokes, opts.Flanges, opts.Gauge, false, rng)

	// Heavy cast-iron floor saddle cradle supporting the gate valve.
	mvlvAddBox(&ms.pipes, 0, 0.025, 0, 0.56, 0.05, 0.34)
	mvlvAddBox(&ms.body, -0.19, 0.13, 0, 0.06, 0.18, 0.22)
	mvlvAddBox(&ms.body, 0.19, 0.13, 0, 0.06, 0.18, 0.22)
	// Base anchor bolts.
	for _, sx := range []float64{-0.22, 0.22} {
		for _, sz := range []float64{-0.12, 0.12} {
			mvlvAddHexBolt(&ms.bolts, mvlvVec3{sx, 0.05, sz}, mvlvVec3{0, 1, 0}, 0.016, 0.022)
		}
	}
}

// mvlvBuildManifold builds the 3-pipe vertical steel refinery/boiler-room manifold rack style.
func mvlvBuildManifold(ms *mvlvMeshSet, opts mvlvOptions, rng *mvlvRNG) {
	// Concrete curb base pad grounded at Y=0.
	mvlvAddBox(&ms.pipes, 0, 0.06, 0, 1.86, 0.12, 0.62)

	// Steel structural rack frame behind the risers.
	frameZ := -0.16
	mvlvAddBox(&ms.body, -0.82, 0.78, frameZ, 0.07, 1.32, 0.07)
	mvlvAddBox(&ms.body, 0.82, 0.78, frameZ, 0.07, 1.32, 0.07)
	mvlvAddBox(&ms.body, 0, 1.40, frameZ, 1.72, 0.07, 0.07)
	mvlvAddBox(&ms.body, 0, 0.76, frameZ, 1.64, 0.05, 0.05)

	// Frame footplates & anchor bolts.
	for _, x := range []float64{-0.82, 0.82} {
		mvlvAddBox(&ms.body, x, 0.135, frameZ, 0.16, 0.03, 0.16)
		mvlvAddHexBolt(&ms.bolts, mvlvVec3{x - 0.05, 0.15, frameZ - 0.05}, mvlvVec3{0, 1, 0}, 0.014, 0.02)
		mvlvAddHexBolt(&ms.bolts, mvlvVec3{x + 0.05, 0.15, frameZ + 0.05}, mvlvVec3{0, 1, 0}, 0.014, 0.02)
	}

	// Lower horizontal steel distribution header pipe.
	headerY := 0.30
	headerR := 0.095
	mvlvAddCylinder(&ms.pipes, mvlvVec3{-0.92, headerY, 0.02}, mvlvVec3{0.92, headerY, 0.02}, headerR, headerR, 20, true, true)
	if opts.Flanges {
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{-0.90, headerY, 0.02}, mvlvVec3{-1, 0, 0}, headerR, 0.175, 0.038, 8, rng)
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{0.90, headerY, 0.02}, mvlvVec3{1, 0, 0}, headerR, 0.175, 0.038, 8, rng)
	}

	// 3 vertical riser pipes with staggered handwheel valves facing +Z.
	xs := []float64{-0.52, 0.0, 0.52}
	valveYs := []float64{0.78, 0.96, 0.78}
	for i, x := range xs {
		vy := valveYs[i]
		// Vertical riser pipe from header to top manifold cap.
		mvlvAddCylinder(&ms.pipes, mvlvVec3{x, headerY, 0.02}, mvlvVec3{x, 1.46, 0.02}, 0.072, 0.072, 18, false, true)
		// Rear U-clamp bracket tying riser to frame.
		mvlvAddBox(&ms.body, x, 0.76, -0.07, 0.12, 0.05, 0.18)

		if opts.Flanges {
			mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{x, 1.44, 0.02}, mvlvVec3{0, 1, 0}, 0.072, 0.135, 0.032, 6, rng)
		}

		// Staggered inline gate valve on vertical riser with handwheel facing +Z.
		mvlvAddGateValveCore(ms, mvlvVec3{x, vy, 0.02}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.68, opts.Spokes, opts.Flanges, false, false, rng)

		if opts.Gauge {
			mvlvAddPressureGauge(&ms.body, &ms.gauge, &ms.stem, &ms.accent, mvlvVec3{x, 1.46, 0.02}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.068, rng)
		}
	}
}

// mvlvBuildBrass builds the ornate brass/bronze steampunk or submarine bulkhead globe valve style.
func mvlvBuildBrass(ms *mvlvMeshSet, opts mvlvOptions, rng *mvlvRNG) {
	// Heavy riveted submarine bulkhead mounting plate on a low floor plinth.
	mvlvAddBox(&ms.pipes, 0, 0.03, -0.18, 0.68, 0.06, 0.34)
	mvlvAddCylinder(&ms.pipes, mvlvVec3{0, 0.42, -0.26}, mvlvVec3{0, 0.42, -0.18}, 0.36, 0.35, 28, true, true)
	// Perimeter rivets/bolts on bulkhead plate.
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2.0 * math.Pi
		bx := math.Cos(ang) * 0.30
		by := 0.42 + math.Sin(ang)*0.30
		mvlvAddHexBolt(&ms.bolts, mvlvVec3{bx, by, -0.18}, mvlvVec3{0, 0, 1}, 0.014, 0.018)
	}

	// Ornate globe valve chamber projecting forward from bulkhead along +Z.
	center := mvlvVec3{0, 0.42, 0.02}
	pipeAxis := mvlvVec3{1, 0, 0}
	stemAxis := mvlvVec3{0, 0, 1}

	// Rear mounting neck into bulkhead.
	mvlvAddCylinder(&ms.body, mvlvVec3{0, 0.42, -0.18}, center, 0.13, 0.11, 20, false, false)

	// Spherical ornate brass globe body with decorative rings.
	globeProf := [][2]float64{
		{-0.22, 0.095},
		{-0.17, 0.135},
		{-0.11, 0.175},
		{-0.05, 0.198},
		{0.0, 0.205},
		{0.05, 0.198},
		{0.11, 0.175},
		{0.17, 0.135},
		{0.22, 0.095},
	}
	mvlvAddLathe(&ms.body, center, pipeAxis, globeProf, 24, true, true)

	// Side brass pipe stubs with ornate union collars.
	mvlvAddCylinder(&ms.pipes, mvlvVec3{-0.36, 0.42, 0.02}, mvlvVec3{-0.20, 0.42, 0.02}, 0.088, 0.088, 20, true, false)
	mvlvAddCylinder(&ms.pipes, mvlvVec3{0.20, 0.42, 0.02}, mvlvVec3{0.36, 0.42, 0.02}, 0.088, 0.088, 20, false, true)
	if opts.Flanges {
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{-0.34, 0.42, 0.02}, mvlvVec3{-1, 0, 0}, 0.088, 0.165, 0.036, 8, rng)
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{0.34, 0.42, 0.02}, mvlvVec3{1, 0, 0}, 0.088, 0.165, 0.036, 8, rng)
	}

	// Ornate lathe-turned forward bonnet and hex union nut.
	bonnetProf := [][2]float64{
		{0.0, 0.155},
		{0.04, 0.165},
		{0.07, 0.125},
		{0.13, 0.135},
		{0.17, 0.088},
		{0.23, 0.098},
		{0.26, 0.072},
	}
	mvlvAddLathe(&ms.body, mvlvVec3{0, 0.42, 0.14}, stemAxis, bonnetProf, 20, true, true)

	// Threaded stem and ornate spoked bulkhead handwheel.
	stemBase := mvlvVec3{0, 0.42, 0.39}
	mvlvAddThreadedStem(&ms.stem, stemBase, stemAxis, 0.22, 0.024)
	mvlvAddHandwheel(&ms.wheel, &ms.stem, mvlvVec3{0, 0.42, 0.56}, stemAxis, 0.265, 0.024, opts.Spokes, true, rng)

	// Top vintage brass pressure dial gauge facing +Z.
	if opts.Gauge {
		mvlvAddPressureGauge(&ms.body, &ms.gauge, &ms.stem, &ms.accent, mvlvVec3{0, 0.61, 0.02}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.088, rng)
	}
}

// mvlvBuildBall builds the high-pressure flanged steel ball valve with insulated quarter-turn lever handle.
func mvlvBuildBall(ms *mvlvMeshSet, opts mvlvOptions, rng *mvlvRNG) {
	center := mvlvVec3{0, 0.28, 0}
	pipeR := 0.105
	flangeR := 0.20
	flangeT := 0.044

	// Steel floor cradle stand grounded at Y=0.
	mvlvAddBox(&ms.pipes, 0, 0.025, 0, 0.52, 0.05, 0.32)
	mvlvAddBox(&ms.body, -0.17, 0.12, 0, 0.06, 0.16, 0.20)
	mvlvAddBox(&ms.body, 0.17, 0.12, 0, 0.06, 0.16, 0.20)
	for _, sx := range []float64{-0.20, 0.20} {
		for _, sz := range []float64{-0.11, 0.11} {
			mvlvAddHexBolt(&ms.bolts, mvlvVec3{sx, 0.05, sz}, mvlvVec3{0, 1, 0}, 0.015, 0.02)
		}
	}

	// Split-body forged steel ball chamber.
	ballProf := [][2]float64{
		{-0.20, pipeR * 1.12},
		{-0.14, pipeR * 1.62},
		{-0.04, pipeR * 1.85},
		{0.04, pipeR * 1.85},
		{0.14, pipeR * 1.62},
		{0.20, pipeR * 1.12},
	}
	mvlvAddLathe(&ms.body, center, mvlvVec3{1, 0, 0}, ballProf, 24, true, true)

	// Center split-body bolted flange ring around the ball housing.
	mvlvAddBoltedFlange(&ms.body, &ms.bolts, center, mvlvVec3{1, 0, 0}, pipeR*1.55, pipeR*2.18, 0.052, 8, rng)

	// Pipe stubs and mating end flanges.
	mvlvAddCylinder(&ms.pipes, mvlvVec3{-0.36, 0.28, 0}, mvlvVec3{-0.18, 0.28, 0}, pipeR, pipeR, 20, true, false)
	mvlvAddCylinder(&ms.pipes, mvlvVec3{0.18, 0.28, 0}, mvlvVec3{0.36, 0.28, 0}, pipeR, pipeR, 20, false, true)
	if opts.Flanges {
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{-0.34, 0.28, 0}, mvlvVec3{-1, 0, 0}, pipeR, flangeR, flangeT, 8, rng)
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{0.34, 0.28, 0}, mvlvVec3{1, 0, 0}, pipeR, flangeR, flangeT, 8, rng)
	}

	// ISO top mounting pad, square stem, and quarter-turn stop plate.
	padBase := mvlvVec3{0, 0.46, 0}
	mvlvAddBox(&ms.body, 0, 0.49, 0, 0.14, 0.06, 0.14)
	mvlvAddCylinder(&ms.stem, padBase, mvlvVec3{0, 0.62, 0}, 0.032, 0.032, 12, true, true)
	// Stop plate with travel limit ears.
	mvlvAddCylinder(&ms.body, mvlvVec3{0, 0.525, 0}, mvlvVec3{0, 0.545, 0}, 0.065, 0.065, 16, true, true)
	mvlvAddBox(&ms.bolts, 0.052, 0.56, 0.035, 0.018, 0.035, 0.018)
	mvlvAddBox(&ms.bolts, -0.035, 0.56, 0.052, 0.018, 0.035, 0.018)

	// Long quarter-turn lever arm with insulated dipped grip sleeve (angle subtly varied by seed).
	leverAng := rng.rangeF(-0.18, 0.35)
	dir := mvlvVec3{math.Cos(leverAng), 0, math.Sin(leverAng)}
	side := mvlvVec3{-math.Sin(leverAng), 0, math.Cos(leverAng)}
	up := mvlvVec3{0, 1, 0}

	// Steel lever shank rising slightly then running horizontally.
	pHub := mvlvVec3{0, 0.59, 0}
	mvlvAddCylinder(&ms.stem, mvlvVec3{0, 0.565, 0}, mvlvVec3{0, 0.63, 0}, 0.044, 0.044, 12, true, true)
	mvlvAddHexBolt(&ms.bolts, mvlvVec3{0, 0.63, 0}, up, 0.024, 0.022)

	shankCenter := mvlvAdd(pHub, mvlvAdd(mvlvScale(dir, 0.15), mvlvVec3{0, 0.02, 0}))
	mvlvAddOrientedBox(&ms.stem, shankCenter, dir, up, side, 0.30, 0.024, 0.042)

	// Thick insulated colored grip sleeve over the outer half of the lever.
	gripStart := mvlvAdd(pHub, mvlvAdd(mvlvScale(dir, 0.24), mvlvVec3{0, 0.025, 0}))
	gripEnd := mvlvAdd(pHub, mvlvAdd(mvlvScale(dir, 0.58), mvlvVec3{0, 0.035, 0}))
	mvlvAddCylinder(&ms.wheel, gripStart, gripEnd, 0.026, 0.028, 14, true, true)
	// Grip finger-guard collar.
	mvlvAddCylinder(&ms.wheel, gripStart, mvlvAdd(gripStart, mvlvScale(dir, 0.028)), 0.036, 0.036, 14, true, true)

	if opts.Gauge {
		mvlvAddPressureGauge(&ms.body, &ms.gauge, &ms.stem, &ms.accent, mvlvVec3{-0.23, 0.38, 0}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.068, rng)
	}
}

// mvlvBuildChristmas builds the oilfield/refinery wellhead "Christmas tree" multi-wheel valve stack.
func mvlvBuildChristmas(ms *mvlvMeshSet, opts mvlvOptions, rng *mvlvRNG) {
	// Concrete plinth and heavy wellhead casing flange grounded at Y=0.
	mvlvAddBox(&ms.pipes, 0, 0.07, 0, 0.92, 0.14, 0.92)
	mvlvAddCylinder(&ms.body, mvlvVec3{0, 0.14, 0}, mvlvVec3{0, 0.24, 0}, 0.32, 0.30, 16, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2.0 * math.Pi
		mvlvAddHexBolt(&ms.bolts, mvlvVec3{math.Cos(ang) * 0.25, 0.24, math.Sin(ang) * 0.25}, mvlvVec3{0, 1, 0}, 0.02, 0.028)
	}

	// Vertical wellhead spool column.
	mvlvAddCylinder(&ms.pipes, mvlvVec3{0, 0.24, 0}, mvlvVec3{0, 2.05, 0}, 0.105, 0.095, 20, false, true)

	// Lower master gate valve (handwheel facing +Z).
	mvlvAddGateValveCore(ms, mvlvVec3{0, 0.58, 0}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.85, opts.Spokes, opts.Flanges, false, false, rng)

	// Upper master gate valve (handwheel facing -Z for balanced clearance).
	mvlvAddGateValveCore(ms, mvlvVec3{0, 1.06, 0}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, -1}, 0.80, opts.Spokes, opts.Flanges, false, false, rng)

	// Central 4-way high-pressure forged cross block.
	crossY := 1.46
	mvlvAddBox(&ms.body, 0, crossY, 0, 0.30, 0.28, 0.28)
	if opts.Flanges {
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{0, crossY - 0.16, 0}, mvlvVec3{0, -1, 0}, 0.10, 0.19, 0.04, 8, rng)
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{0, crossY + 0.16, 0}, mvlvVec3{0, 1, 0}, 0.095, 0.185, 0.04, 8, rng)
	}

	// Left and right horizontal wing valves along -X and +X.
	mvlvAddGateValveCore(ms, mvlvVec3{-0.46, crossY, 0}, mvlvVec3{1, 0, 0}, mvlvVec3{0, 0, 1}, 0.72, opts.Spokes, opts.Flanges, false, false, rng)
	mvlvAddGateValveCore(ms, mvlvVec3{0.46, crossY, 0}, mvlvVec3{1, 0, 0}, mvlvVec3{0, 0, 1}, 0.72, opts.Spokes, opts.Flanges, false, false, rng)

	// Top swab valve and tree cap.
	mvlvAddGateValveCore(ms, mvlvVec3{0, 1.88, 0}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.70, opts.Spokes, opts.Flanges, false, false, rng)
	mvlvAddCylinder(&ms.body, mvlvVec3{0, 2.04, 0}, mvlvVec3{0, 2.16, 0}, 0.13, 0.11, 16, true, true)

	if opts.Gauge {
		mvlvAddPressureGauge(&ms.body, &ms.gauge, &ms.stem, &ms.accent, mvlvVec3{0, 2.16, 0}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.092, rng)
	}
}

// mvlvBuildPuzzle builds the interactive game-puzzle triple-wheel steam valve console style.
func mvlvBuildPuzzle(ms *mvlvMeshSet, opts mvlvOptions, rng *mvlvRNG) {
	// Heavy floor base plate grounded at Y=0.
	mvlvAddBox(&ms.pipes, 0, 0.035, 0, 1.66, 0.07, 0.78)
	for _, sx := range []float64{-0.76, 0.76} {
		for _, sz := range []float64{-0.32, 0.32} {
			mvlvAddHexBolt(&ms.bolts, mvlvVec3{sx, 0.07, sz}, mvlvVec3{0, 1, 0}, 0.018, 0.022)
		}
	}

	// Main riveted industrial console cabinet.
	mvlvAddBox(&ms.body, 0, 0.56, -0.04, 1.54, 0.98, 0.54)
	// Upper gauge hood / instrument cowl.
	mvlvAddBox(&ms.body, 0, 1.20, -0.10, 1.54, 0.34, 0.42)
	// Top protective overhang lip.
	mvlvAddBox(&ms.body, 0, 1.38, -0.04, 1.58, 0.05, 0.54)

	// Side reinforcement vertical ribs.
	for _, sx := range []float64{-0.78, 0.78} {
		mvlvAddBox(&ms.pipes, sx, 0.72, -0.04, 0.04, 1.30, 0.56)
	}

	// Rear horizontal steam header pipe feeding the console.
	mvlvAddCylinder(&ms.pipes, mvlvVec3{-0.96, 0.52, -0.44}, mvlvVec3{0.96, 0.52, -0.44}, 0.085, 0.085, 20, true, true)
	if opts.Flanges {
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{-0.94, 0.52, -0.44}, mvlvVec3{-1, 0, 0}, 0.085, 0.16, 0.036, 6, rng)
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{0.94, 0.52, -0.44}, mvlvVec3{1, 0, 0}, 0.085, 0.16, 0.036, 6, rng)
	}

	// 3 aligned steam puzzle handwheels, rear feed pipes, pressure dials, and indicator lamps.
	xs := []float64{-0.48, 0.0, 0.48}
	for _, x := range xs {
		// Rear branch pipe into console.
		mvlvAddCylinder(&ms.pipes, mvlvVec3{x, 0.52, -0.44}, mvlvVec3{x, 0.52, -0.28}, 0.062, 0.062, 16, false, false)

		// Front bolted gland flange collar on console face.
		frontZ := 0.23
		mvlvAddBoltedFlange(&ms.body, &ms.bolts, mvlvVec3{x, 0.62, frontZ}, mvlvVec3{0, 0, 1}, 0.055, 0.125, 0.032, 6, rng)

		// Threaded stem and spoked puzzle handwheel projecting along +Z.
		mvlvAddThreadedStem(&ms.stem, mvlvVec3{x, 0.62, frontZ + 0.016}, mvlvVec3{0, 0, 1}, 0.22, 0.022)
		mvlvAddHandwheel(&ms.wheel, &ms.stem, mvlvVec3{x, 0.62, frontZ + 0.19}, mvlvVec3{0, 0, 1}, 0.185, 0.021, opts.Spokes, false, rng)

		// Status indicator lamp in bezel above each wheel.
		lampBase := mvlvVec3{x, 1.00, 0.23}
		mvlvAddCylinder(&ms.body, lampBase, mvlvAdd(lampBase, mvlvVec3{0, 0, 0.03}), 0.042, 0.038, 14, true, true)
		mvlvAddCylinder(&ms.accent, mvlvAdd(lampBase, mvlvVec3{0, 0, 0.025}), mvlvAdd(lampBase, mvlvVec3{0, 0, 0.068}), 0.028, 0.022, 14, false, true)

		// Upper dial pressure gauge mounted on cowl face.
		if opts.Gauge {
			mvlvAddPressureGauge(&ms.body, &ms.gauge, &ms.stem, &ms.accent, mvlvVec3{x, 1.08, 0.14}, mvlvVec3{0, 1, 0}, mvlvVec3{0, 0, 1}, 0.082, rng)
		}
	}
}

type mvlvPalette struct {
	bodyColor   [3]float32
	bodyRough   float32
	bodyMetal   float32
	wheelColor  [3]float32
	wheelRough  float32
	wheelMetal  float32
	stemColor   [3]float32
	stemRough   float32
	stemMetal   float32
	boltsColor  [3]float32
	boltsRough  float32
	boltsMetal  float32
	pipesColor  [3]float32
	pipesRough  float32
	pipesMetal  float32
	accentColor [3]float32
	accentEmiss [3]float32
}

func mvlvPaletteFor(preset, color string) mvlvPalette {
	p := mvlvPalette{
		bodyColor:   [3]float32{0.24, 0.26, 0.29},
		bodyRough:   0.56,
		bodyMetal:   0.78,
		wheelColor:  [3]float32{0.78, 0.14, 0.12},
		wheelRough:  0.42,
		wheelMetal:  0.22,
		stemColor:   [3]float32{0.72, 0.74, 0.77},
		stemRough:   0.28,
		stemMetal:   0.92,
		boltsColor:  [3]float32{0.52, 0.54, 0.58},
		boltsRough:  0.36,
		boltsMetal:  0.88,
		pipesColor:  [3]float32{0.34, 0.36, 0.38},
		pipesRough:  0.62,
		pipesMetal:  0.65,
		accentColor: [3]float32{0.12, 0.12, 0.14},
	}

	if preset == "brass" {
		p.bodyColor = [3]float32{0.76, 0.58, 0.24}
		p.bodyRough = 0.28
		p.bodyMetal = 0.90
		p.stemColor = [3]float32{0.84, 0.68, 0.30}
		p.stemRough = 0.22
		p.stemMetal = 0.94
		p.boltsColor = [3]float32{0.58, 0.44, 0.20}
		p.pipesColor = [3]float32{0.32, 0.34, 0.36}
	}

	if preset == "puzzle" {
		p.accentColor = [3]float32{0.96, 0.62, 0.14}
		p.accentEmiss = [3]float32{1.2, 0.68, 0.14}
	}

	switch color {
	case "red":
		p.wheelColor = [3]float32{0.78, 0.14, 0.12}
		p.wheelRough = 0.42
		p.wheelMetal = 0.22
	case "yellow":
		p.wheelColor = [3]float32{0.92, 0.72, 0.10}
		p.wheelRough = 0.40
		p.wheelMetal = 0.15
	case "blue":
		p.wheelColor = [3]float32{0.14, 0.38, 0.76}
		p.wheelRough = 0.42
		p.wheelMetal = 0.22
	case "brass":
		p.wheelColor = [3]float32{0.82, 0.64, 0.26}
		p.wheelRough = 0.26
		p.wheelMetal = 0.92
	case "rusted":
		p.bodyColor = [3]float32{0.36, 0.22, 0.16}
		p.bodyRough = 0.84
		p.bodyMetal = 0.48
		p.wheelColor = [3]float32{0.54, 0.24, 0.14}
		p.wheelRough = 0.82
		p.wheelMetal = 0.35
		p.pipesColor = [3]float32{0.34, 0.24, 0.18}
		p.pipesRough = 0.86
		p.pipesMetal = 0.42
		p.boltsColor = [3]float32{0.42, 0.26, 0.18}
		p.boltsRough = 0.78
	}

	return p
}

// mvlvGroundAndScale shifts all vertices so minY == 0 and applies uniform scale.
func mvlvGroundAndScale(ms *mvlvMeshSet, scale float64) ([3]float64, [3]float64) {
	minY := math.Inf(1)
	for _, sm := range ms.allSubmeshes() {
		for _, p := range sm.positions {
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
	for _, sm := range ms.allSubmeshes() {
		for i := range sm.positions {
			x := float64(sm.positions[i].X) * scale
			y := (float64(sm.positions[i].Y) - minY) * scale
			z := float64(sm.positions[i].Z) * scale
			sm.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}

			fx, fy, fz := float64(sm.positions[i].X), float64(sm.positions[i].Y), float64(sm.positions[i].Z)
			if fx < bMin[0] {
				bMin[0] = fx
			}
			if fy < bMin[1] {
				bMin[1] = fy
			}
			if fz < bMin[2] {
				bMin[2] = fz
			}
			if fx > bMax[0] {
				bMax[0] = fx
			}
			if fy > bMax[1] {
				bMax[1] = fy
			}
			if fz > bMax[2] {
				bMax[2] = fz
			}
		}
	}
	return mvlvCleanVec3(bMin), mvlvCleanVec3(bMax)
}

func mvlvCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
		v[i] = math.Round(v[i]*1e6) / 1e6
	}
	return v
}

func mvlvBuildScene(opts mvlvOptions) (*scenemodel.Built, mvlvResult, error) {
	rng := mvlvNewRNG(opts.Seed)
	var ms mvlvMeshSet

	switch opts.Preset {
	case "gate":
		mvlvBuildGate(&ms, opts, rng)
	case "manifold":
		mvlvBuildManifold(&ms, opts, rng)
	case "brass":
		mvlvBuildBrass(&ms, opts, rng)
	case "ball":
		mvlvBuildBall(&ms, opts, rng)
	case "christmas":
		mvlvBuildChristmas(&ms, opts, rng)
	case "puzzle":
		mvlvBuildPuzzle(&ms, opts, rng)
	default:
		return nil, mvlvResult{}, fmt.Errorf("gen mesh valve: unsupported style %q", opts.Preset)
	}

	bMin, bMax := mvlvGroundAndScale(&ms, opts.Scale)
	pal := mvlvPaletteFor(opts.Preset, opts.Color)

	matDefs := []struct {
		mesh *mvlvSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: &ms.body,
			mat: scenemodel.Material{
				Name:      "valve_body",
				BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1.0},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			mesh: &ms.wheel,
			mat: scenemodel.Material{
				Name:      "valve_wheel",
				BaseColor: math3d.Vec4{X: pal.wheelColor[0], Y: pal.wheelColor[1], Z: pal.wheelColor[2], W: 1.0},
				Roughness: pal.wheelRough,
				Metallic:  pal.wheelMetal,
			},
		},
		{
			mesh: &ms.stem,
			mat: scenemodel.Material{
				Name:      "valve_stem",
				BaseColor: math3d.Vec4{X: pal.stemColor[0], Y: pal.stemColor[1], Z: pal.stemColor[2], W: 1.0},
				Roughness: pal.stemRough,
				Metallic:  pal.stemMetal,
			},
		},
		{
			mesh: &ms.bolts,
			mat: scenemodel.Material{
				Name:      "valve_bolts",
				BaseColor: math3d.Vec4{X: pal.boltsColor[0], Y: pal.boltsColor[1], Z: pal.boltsColor[2], W: 1.0},
				Roughness: pal.boltsRough,
				Metallic:  pal.boltsMetal,
			},
		},
		{
			mesh: &ms.gauge,
			mat: scenemodel.Material{
				Name:      "valve_gauge",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.92, Z: 0.85, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.04,
			},
		},
		{
			mesh: &ms.pipes,
			mat: scenemodel.Material{
				Name:      "valve_pipes",
				BaseColor: math3d.Vec4{X: pal.pipesColor[0], Y: pal.pipesColor[1], Z: pal.pipesColor[2], W: 1.0},
				Roughness: pal.pipesRough,
				Metallic:  pal.pipesMetal,
			},
		},
		{
			mesh: &ms.accent,
			mat: scenemodel.Material{
				Name:      "valve_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.accentEmiss[0], Y: pal.accentEmiss[1], Z: pal.accentEmiss[2]},
				Roughness: 0.30,
				Metallic:  0.15,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
	for _, def := range matDefs {
		if len(def.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.mesh.positions,
				Normals:   def.mesh.normals,
				UVs:       def.mesh.uvs,
				Indices:   def.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(def.mesh.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("valve")
	if err := root.AddChild(node); err != nil {
		return nil, mvlvResult{}, fmt.Errorf("gen mesh valve: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"valve": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "valve",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mvlvResult{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Spokes:    opts.Spokes,
		Gauge:     opts.Gauge,
		Flanges:   opts.Flanges,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mvlvWriteGLB(outPath string, opts mvlvOptions) (mvlvResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mvlvResult{}, errors.New("gen mesh valve: output path is required")
	}

	built, rep, err := mvlvBuildScene(opts)
	if err != nil {
		return mvlvResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvlvResult{}, fmt.Errorf("gen mesh valve: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvlvResult{}, fmt.Errorf("gen mesh valve: mkdir: %w", err)
	}
	if err := mvlvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvlvResult{}, fmt.Errorf("gen mesh valve: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mvlvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshvalve-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
