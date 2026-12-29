package meshsh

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mshjPresetSliding = "sliding"
	mshjPresetFolding = "folding"
	mshjPresetYukimi  = "yukimi"
	mshjPresetMoon    = "moon"
	mshjPresetFusuma  = "fusuma"
	mshjPresetTorn    = "torn"

	mshjFinishCedar    = "cedar"
	mshjFinishDarkwood = "darkwood"
	mshjFinishLacquer  = "lacquer"
	mshjFinishBamboo   = "bamboo"
	mshjFinishAged     = "aged"

	mshjDefaultPreset = mshjPresetSliding
	mshjDefaultFinish = mshjFinishCedar
	mshjDefaultScale  = 1.0
	mshjDefaultPanels = 4
	mshjDefaultOpen   = 0.25
	mshjDefaultSeed   = int64(1)

	mshjMinPanels = 2
	mshjMaxPanels = 6
)

var MeshshojiCommand = &clikit.Command{
	Name:    "meshshoji",
	Summary: "Generate procedural Japanese shoji screen, folding byobu, yukimi-shoji, moon-window, fusuma, and torn dojo partition GLBs",
	Define:  mshjDefine,
}

type mshjOptions struct {
	Preset string
	Scale  float64
	Panels int
	Open   float64
	Lit    bool
	Finish string
	Seed   int64
}

type mshjReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Panels    int        `json:"panels"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mshjResult struct {
	clikit.Result
	mshjReport
}

func mshjDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		panels  int
		open    float64
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mshjDefaultPreset, "shoji `style`: sliding, folding, yukimi, moon, fusuma, or torn")
	fs.Float64Var(&scale, "scale", mshjDefaultScale, "uniform world `scale` multiplier (> 0)")
	fs.IntVar(&panels, "panels", mshjDefaultPanels, "number of screen `panels` (2..6)")
	fs.Float64Var(&open, "open", mshjDefaultOpen, "sliding door `open` fraction or folding zigzag angle factor (0..1)")
	fs.BoolVar(&lit, "lit", false, "enable warm backlit translucent paper glow")
	fs.StringVar(&finish, "finish", mshjDefaultFinish, "wood and trim `finish`: cedar, darkwood, lacquer, bamboo, or aged")
	fs.Int64Var(&seed, "seed", mshjDefaultSeed, "deterministic PRNG `seed` for grain and damage variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shoji takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shoji needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mshjValidPreset(preset) {
			return clikit.Usagef("-style must be sliding, folding, yukimi, moon, fusuma, or torn, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mshjValidFinish(finish) {
			return clikit.Usagef("-finish must be cedar, darkwood, lacquer, bamboo, or aged, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if panels < mshjMinPanels || panels > mshjMaxPanels {
			return clikit.Usagef("-panels must be in [%d, %d], got %d", mshjMinPanels, mshjMaxPanels, panels)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite in [0, 1], got %v", open)
		}

		opts := mshjOptions{
			Preset: preset,
			Scale:  scale,
			Panels: panels,
			Open:   open,
			Lit:    lit,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mshjWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshjResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshshoji"},
			mshjReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, panels=%d, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Panels, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mshjValidPreset(p string) bool {
	switch p {
	case mshjPresetSliding, mshjPresetFolding, mshjPresetYukimi, mshjPresetMoon, mshjPresetFusuma, mshjPresetTorn:
		return true
	default:
		return false
	}
}

func mshjValidFinish(f string) bool {
	switch f {
	case mshjFinishCedar, mshjFinishDarkwood, mshjFinishLacquer, mshjFinishBamboo, mshjFinishAged:
		return true
	default:
		return false
	}
}

// mshjRNG is a deterministic SplitMix64 PRNG so CPU output is identical across platforms.
type mshjRNG struct {
	state uint64
}

func mshjNewRNG(seed int64) *mshjRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshjRNG{state: s}
}

func (r *mshjRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mshjRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mshjRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mshjVec3 struct {
	x, y, z float64
}

func (v mshjVec3) add(o mshjVec3) mshjVec3 { return mshjVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mshjVec3) sub(o mshjVec3) mshjVec3 { return mshjVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mshjVec3) scale(s float64) mshjVec3 {
	return mshjVec3{v.x * s, v.y * s, v.z * s}
}
func (v mshjVec3) dot(o mshjVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mshjVec3) cross(o mshjVec3) mshjVec3 {
	return mshjVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mshjVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mshjVec3) normalize() mshjVec3 {
	l := v.length()
	if l < 1e-12 {
		return mshjVec3{0, 1, 0}
	}
	return mshjVec3{v.x / l, v.y / l, v.z / l}
}

// mshjSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mshjSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mshjSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mshjVec3{nx, ny, nz}.normalize()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mshjSubmesh) addQuad(p0, p1, p2, p3 mshjVec3, uv0, uv1, uv2, uv3 [2]float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.length() < 1e-12 {
		return
	}
	n = n.normalize()
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, uv0[0], uv0[1])
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uv1[0], uv1[1])
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uv2[0], uv2[1])
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mshjSubmesh) addTri(p0, p1, p2 mshjVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.length() < 1e-12 {
		return
	}
	n = n.normalize()
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, uv0[0], uv0[1])
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uv1[0], uv1[1])
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uv2[0], uv2[1])
	m.indices = append(m.indices, i0, i1, i2)
}

// addBox appends an axis-aligned solid box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mshjSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	m.addOrientedBox(
		mshjVec3{cx, cy, cz},
		mshjVec3{1, 0, 0},
		mshjVec3{0, 1, 0},
		mshjVec3{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox appends a solid box with orthonormal basis (ux, uy, uz) and dimensions (sx, sy, sz).
func (m *mshjSubmesh) addOrientedBox(center, ux, uy, uz mshjVec3, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) mshjVec3 {
		return center.add(ux.scale(ax)).add(uy.scale(ay)).add(uz.scale(az))
	}

	// +Z front face
	m.addQuad(
		pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy},
	)
	// -Z back face
	m.addQuad(
		pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy},
	)
	// +X right face
	m.addQuad(
		pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy},
	)
	// -X left face
	m.addQuad(
		pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy},
	)
	// +Y top face
	m.addQuad(
		pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz},
	)
	// -Y bottom face
	m.addQuad(
		pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz},
	)
}

// addCylinder appends a capped cylinder from p0 to p1 with radius r and radial segment count segs.
func (m *mshjSubmesh) addCylinder(p0, p1 mshjVec3, r float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-7 || r <= 1e-7 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	ref := mshjVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = mshjVec3{1, 0, 0}
	}
	u := dir.cross(ref).normalize()
	v := dir.cross(u).normalize()

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		n0 := u.scale(c0).add(v.scale(s0))
		n1 := u.scale(c1).add(v.scale(s1))

		b0 := p0.add(n0.scale(r))
		b1 := p0.add(n1.scale(r))
		t1 := p1.add(n1.scale(r))
		t0 := p1.add(n0.scale(r))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(b0.x, b0.y, b0.z, n0.x, n0.y, n0.z, u0, 0)
		i1 := m.addVertex(b1.x, b1.y, b1.z, n1.x, n1.y, n1.z, u1, 0)
		i2 := m.addVertex(t1.x, t1.y, t1.z, n1.x, n1.y, n1.z, u1, length)
		i3 := m.addVertex(t0.x, t0.y, t0.z, n0.x, n0.y, n0.z, u0, length)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)

		// Bottom cap (-dir)
		m.addTri(p0, b1, b0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		// Top cap (+dir)
		m.addTri(p1, t0, t1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
	}
}

// addDiscZ appends a thin double-sided circular disc centered at (cx, cy, cz) in the XY plane with thickness depth.
func (m *mshjSubmesh) addDiscZ(cx, cy, cz, r, depth float64, segs int) {
	if r <= 1e-7 || depth <= 1e-7 || segs < 3 {
		return
	}
	hz := depth * 0.5
	cFront := mshjVec3{cx, cy, cz + hz}
	cBack := mshjVec3{cx, cy, cz - hz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		f0 := mshjVec3{cx + r*c0, cy + r*s0, cz + hz}
		f1 := mshjVec3{cx + r*c1, cy + r*s1, cz + hz}
		b0 := mshjVec3{cx + r*c0, cy + r*s0, cz - hz}
		b1 := mshjVec3{cx + r*c1, cy + r*s1, cz - hz}
		m.addTri(cFront, f0, f1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		m.addTri(cBack, b1, b0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
	}
}

// addRingZ appends an extruded circular ring in the XY plane centered at (cx, cy, cz).
func (m *mshjSubmesh) addRingZ(cx, cy, cz, rIn, rOut, depth float64, segs int) {
	if rOut <= rIn || depth <= 1e-7 || segs < 6 {
		return
	}
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		inF0 := mshjVec3{cx + rIn*c0, cy + rIn*s0, cz + hz}
		inF1 := mshjVec3{cx + rIn*c1, cy + rIn*s1, cz + hz}
		outF0 := mshjVec3{cx + rOut*c0, cy + rOut*s0, cz + hz}
		outF1 := mshjVec3{cx + rOut*c1, cy + rOut*s1, cz + hz}

		inB0 := mshjVec3{cx + rIn*c0, cy + rIn*s0, cz - hz}
		inB1 := mshjVec3{cx + rIn*c1, cy + rIn*s1, cz - hz}
		outB0 := mshjVec3{cx + rOut*c0, cy + rOut*s0, cz - hz}
		outB1 := mshjVec3{cx + rOut*c1, cy + rOut*s1, cz - hz}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Front face (+Z)
		m.addQuad(inF0, outF0, outF1, inF1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Back face (-Z)
		m.addQuad(outB0, inB0, inB1, outB1, [2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		// Outer rim
		m.addQuad(outB0, outB1, outF1, outF0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, depth}, [2]float64{u0, depth})
		// Inner rim
		m.addQuad(inF0, inF1, inB1, inB0, [2]float64{u0, depth}, [2]float64{u1, depth}, [2]float64{u1, 0}, [2]float64{u0, 0})
	}
}

// addWallWithCircularHole appends a watertight rectangular wall panel in the XY plane
// with a circular aperture of radius holeR centered at (cx, cy).
func (m *mshjSubmesh) addWallWithCircularHole(cx, cy, cz, w, h, depth, holeR float64, segs int) {
	hw, hh, hz := w*0.5, h*0.5, depth*0.5
	if holeR >= hw*0.95 || holeR >= hh*0.95 || segs < 8 {
		return
	}
	// Map each angle around the circle to the corresponding point on the rectangle boundary.
	rectBoundary := func(angle float64) (float64, float64) {
		ca, sa := math.Cos(angle), math.Sin(angle)
		tx := math.Inf(1)
		if math.Abs(ca) > 1e-9 {
			tx = hw / math.Abs(ca)
		}
		ty := math.Inf(1)
		if math.Abs(sa) > 1e-9 {
			ty = hh / math.Abs(sa)
		}
		t := math.Min(tx, ty)
		return cx + ca*t, cy + sa*t
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)

		ix0, iy0 := cx+holeR*math.Cos(a0), cy+holeR*math.Sin(a0)
		ix1, iy1 := cx+holeR*math.Cos(a1), cy+holeR*math.Sin(a1)
		ox0, oy0 := rectBoundary(a0)
		ox1, oy1 := rectBoundary(a1)

		inF0 := mshjVec3{ix0, iy0, cz + hz}
		inF1 := mshjVec3{ix1, iy1, cz + hz}
		outF0 := mshjVec3{ox0, oy0, cz + hz}
		outF1 := mshjVec3{ox1, oy1, cz + hz}

		inB0 := mshjVec3{ix0, iy0, cz - hz}
		inB1 := mshjVec3{ix1, iy1, cz - hz}
		outB0 := mshjVec3{ox0, oy0, cz - hz}
		outB1 := mshjVec3{ox1, oy1, cz - hz}

		// Front face (+Z)
		m.addQuad(inF0, outF0, outF1, inF1,
			[2]float64{ix0, iy0}, [2]float64{ox0, oy0}, [2]float64{ox1, oy1}, [2]float64{ix1, iy1})
		// Back face (-Z)
		m.addQuad(outB0, inB0, inB1, outB1,
			[2]float64{ox0, oy0}, [2]float64{ix0, iy0}, [2]float64{ix1, iy1}, [2]float64{ox1, oy1})
		// Inner circular wall rim
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(inF0, inF1, inB1, inB0,
			[2]float64{u0, depth}, [2]float64{u1, depth}, [2]float64{u1, 0}, [2]float64{u0, 0})
		// Outer perimeter rim
		m.addQuad(outB0, outB1, outF1, outF0,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, depth}, [2]float64{u0, depth})
	}
}

func (m *mshjSubmesh) scaleUniform(s float64) {
	if s == 1.0 {
		return
	}
	sf := float32(s)
	for i := range m.positions {
		m.positions[i].X *= sf
		m.positions[i].Y *= sf
		m.positions[i].Z *= sf
	}
}

type mshjMeshSet struct {
	frame     *mshjSubmesh
	paper     *mshjSubmesh
	hardware  *mshjSubmesh
	kickboard *mshjSubmesh
	glass     *mshjSubmesh
}

func mshjNewMeshSet() *mshjMeshSet {
	return &mshjMeshSet{
		frame:     &mshjSubmesh{},
		paper:     &mshjSubmesh{},
		hardware:  &mshjSubmesh{},
		kickboard: &mshjSubmesh{},
		glass:     &mshjSubmesh{},
	}
}

func (ms *mshjMeshSet) all() []*mshjSubmesh {
	return []*mshjSubmesh{ms.frame, ms.paper, ms.hardware, ms.kickboard, ms.glass}
}

type mshjPalette struct {
	frameColor     [3]float64
	frameRough     float32
	frameMetal     float32
	frameClearcoat float32

	kickColor [3]float64
	kickRough float32

	paperColor [3]float64
	paperRough float32
	paperMetal float32

	hardwareColor [3]float64
	hardwareRough float32
	hardwareMetal float32
}

func mshjPaletteFor(preset, finish string) mshjPalette {
	var p mshjPalette
	switch finish {
	case mshjFinishDarkwood:
		p = mshjPalette{
			frameColor:    [3]float64{0.18, 0.11, 0.07},
			frameRough:    0.52,
			kickColor:     [3]float64{0.14, 0.085, 0.055},
			kickRough:     0.58,
			paperColor:    [3]float64{0.93, 0.89, 0.78},
			paperRough:    0.86,
			hardwareColor: [3]float64{0.24, 0.19, 0.13},
			hardwareRough: 0.34,
			hardwareMetal: 0.86,
		}
	case mshjFinishLacquer:
		p = mshjPalette{
			frameColor:     [3]float64{0.07, 0.05, 0.05},
			frameRough:     0.18,
			frameClearcoat: 0.85,
			kickColor:      [3]float64{0.26, 0.07, 0.06},
			kickRough:      0.24,
			paperColor:     [3]float64{0.95, 0.91, 0.80},
			paperRough:     0.82,
			hardwareColor:  [3]float64{0.72, 0.56, 0.24},
			hardwareRough:  0.26,
			hardwareMetal:  0.90,
		}
	case mshjFinishBamboo:
		p = mshjPalette{
			frameColor:    [3]float64{0.62, 0.49, 0.27},
			frameRough:    0.46,
			kickColor:     [3]float64{0.52, 0.40, 0.21},
			kickRough:     0.50,
			paperColor:    [3]float64{0.94, 0.91, 0.81},
			paperRough:    0.85,
			hardwareColor: [3]float64{0.34, 0.27, 0.17},
			hardwareRough: 0.34,
			hardwareMetal: 0.84,
		}
	case mshjFinishAged:
		p = mshjPalette{
			frameColor:    [3]float64{0.31, 0.25, 0.19},
			frameRough:    0.74,
			kickColor:     [3]float64{0.24, 0.19, 0.14},
			kickRough:     0.78,
			paperColor:    [3]float64{0.82, 0.76, 0.62},
			paperRough:    0.92,
			hardwareColor: [3]float64{0.20, 0.18, 0.15},
			hardwareRough: 0.52,
			hardwareMetal: 0.72,
		}
	default: // cedar (hinoki cypress / warm cedar)
		p = mshjPalette{
			frameColor:    [3]float64{0.64, 0.46, 0.28},
			frameRough:    0.58,
			kickColor:     [3]float64{0.54, 0.36, 0.20},
			kickRough:     0.62,
			paperColor:    [3]float64{0.95, 0.91, 0.82},
			paperRough:    0.86,
			hardwareColor: [3]float64{0.26, 0.20, 0.14},
			hardwareRough: 0.34,
			hardwareMetal: 0.85,
		}
	}

	// Preset-specific material overrides for authentic architectural character.
	switch preset {
	case mshjPresetFusuma:
		// Palace fusuma: black lacquer outer borders, warm gold-leaf/cream silk paper, rich bronze pulls.
		p.frameColor = [3]float64{0.06, 0.05, 0.05}
		p.frameRough = 0.20
		p.frameClearcoat = 0.80
		p.paperColor = [3]float64{0.86, 0.74, 0.46}
		p.paperRough = 0.46
		p.paperMetal = 0.22
		p.kickColor = [3]float64{0.72, 0.56, 0.26}
		p.kickRough = 0.38
		p.hardwareColor = [3]float64{0.34, 0.25, 0.13}
		p.hardwareRough = 0.28
		p.hardwareMetal = 0.88
	case mshjPresetMoon:
		// Teahouse wall plaster surround uses kickboard slot in warm sand/clay tone.
		if finish == mshjFinishCedar || finish == mshjFinishBamboo {
			p.kickColor = [3]float64{0.76, 0.70, 0.58}
			p.kickRough = 0.86
		}
	case mshjPresetTorn:
		// Slightly weathered, dusty paper tone for haunted dojo atmosphere.
		p.paperColor = [3]float64{p.paperColor[0] * 0.88, p.paperColor[1] * 0.85, p.paperColor[2] * 0.78}
		p.paperRough = 0.94
	}
	return p
}

// mshjBuild constructs the procedural shoji scene and summary report.
func mshjBuild(opts mshjOptions) (*scenemodel.Built, mshjReport, error) {
	if !mshjValidPreset(opts.Preset) {
		return nil, mshjReport{}, fmt.Errorf("gen mesh shoji: invalid style %q", opts.Preset)
	}
	if !mshjValidFinish(opts.Finish) {
		return nil, mshjReport{}, fmt.Errorf("gen mesh shoji: invalid finish %q", opts.Finish)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mshjReport{}, fmt.Errorf("gen mesh shoji: invalid scale %v", opts.Scale)
	}
	if opts.Panels < mshjMinPanels || opts.Panels > mshjMaxPanels {
		return nil, mshjReport{}, fmt.Errorf("gen mesh shoji: panels must be in [%d, %d], got %d", mshjMinPanels, mshjMaxPanels, opts.Panels)
	}
	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < 0 || opts.Open > 1 {
		return nil, mshjReport{}, fmt.Errorf("gen mesh shoji: open must be in [0, 1], got %v", opts.Open)
	}

	ms := mshjNewMeshSet()
	rng := mshjNewRNG(opts.Seed)

	switch opts.Preset {
	case mshjPresetSliding:
		mshjBuildSliding(ms, opts, rng)
	case mshjPresetFolding:
		mshjBuildFolding(ms, opts, rng)
	case mshjPresetYukimi:
		mshjBuildYukimi(ms, opts, rng)
	case mshjPresetMoon:
		mshjBuildMoon(ms, opts, rng)
	case mshjPresetFusuma:
		mshjBuildFusuma(ms, opts, rng)
	case mshjPresetTorn:
		mshjBuildTorn(ms, opts, rng)
	}

	// Ground strictly at y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		dy := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
	}
	for _, sub := range ms.all() {
		sub.scaleUniform(opts.Scale)
	}

	pal := mshjPaletteFor(opts.Preset, opts.Finish)
	paperMat := scenemodel.Material{
		Name: "shoji_paper",
		BaseColor: math3d.Vec4{
			X: float32(pal.paperColor[0]),
			Y: float32(pal.paperColor[1]),
			Z: float32(pal.paperColor[2]),
			W: 1.0,
		},
		Roughness: pal.paperRough,
		Metallic:  pal.paperMetal,
	}
	if opts.Preset != mshjPresetFusuma {
		paperMat.Backlight = render3d.BacklightFeature{
			Color: [3]float32{0.45, 0.38, 0.26},
		}
	}
	if opts.Lit {
		emissiveScale := float32(1.15)
		if opts.Preset == mshjPresetFusuma {
			emissiveScale = 0.45
		}
		paperMat.Emissive = math3d.Vec3{
			X: float32(pal.paperColor[0]) * emissiveScale * 1.05,
			Y: float32(pal.paperColor[1]) * emissiveScale * 0.82,
			Z: float32(pal.paperColor[2]) * emissiveScale * 0.46,
		}
	}

	frameMat := scenemodel.Material{
		Name: "shoji_frame",
		BaseColor: math3d.Vec4{
			X: float32(pal.frameColor[0]),
			Y: float32(pal.frameColor[1]),
			Z: float32(pal.frameColor[2]),
			W: 1.0,
		},
		Roughness:          pal.frameRough,
		Metallic:           pal.frameMetal,
		Clearcoat:          pal.frameClearcoat,
		ClearcoatRoughness: 0.14,
	}

	hardwareMat := scenemodel.Material{
		Name: "shoji_hardware",
		BaseColor: math3d.Vec4{
			X: float32(pal.hardwareColor[0]),
			Y: float32(pal.hardwareColor[1]),
			Z: float32(pal.hardwareColor[2]),
			W: 1.0,
		},
		Roughness: pal.hardwareRough,
		Metallic:  pal.hardwareMetal,
	}

	kickMat := scenemodel.Material{
		Name: "shoji_kickboard",
		BaseColor: math3d.Vec4{
			X: float32(pal.kickColor[0]),
			Y: float32(pal.kickColor[1]),
			Z: float32(pal.kickColor[2]),
			W: 1.0,
		},
		Roughness: pal.kickRough,
		Metallic:  0.0,
	}

	glassMat := scenemodel.Material{
		Name:         "shoji_glass",
		BaseColor:    math3d.Vec4{X: 0.86, Y: 0.93, Z: 0.96, W: 0.28},
		Roughness:    0.06,
		Metallic:     0.0,
		Transmission: 0.85,
		IOR:          1.5,
		AlphaMode:    render3d.AlphaBlend,
		DoubleSided:  true,
	}

	matDefs := []struct {
		sub *mshjSubmesh
		mat scenemodel.Material
	}{
		{sub: ms.frame, mat: frameMat},
		{sub: ms.paper, mat: paperMat},
		{sub: ms.hardware, mat: hardwareMat},
		{sub: ms.kickboard, mat: kickMat},
		{sub: ms.glass, mat: glassMat},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shoji")
	if err := root.AddChild(node); err != nil {
		return nil, mshjReport{}, fmt.Errorf("gen mesh shoji: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shoji": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shoji",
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

	rep := mshjReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Panels:    opts.Panels,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mshjCleanVec3(bMin),
		BoundsMax: mshjCleanVec3(bMax),
	}
	return built, rep, nil
}

func mshjCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mshjWriteGLB(outPath string, opts mshjOptions) (mshjReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshjReport{}, errors.New("gen mesh shoji: output path is required")
	}
	built, rep, err := mshjBuild(opts)
	if err != nil {
		return mshjReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshjReport{}, fmt.Errorf("gen mesh shoji: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mshjReport{}, fmt.Errorf("gen mesh shoji: mkdir: %w", err)
	}
	if err := mshjWriteFileAtomic(outPath, glbBytes); err != nil {
		return mshjReport{}, fmt.Errorf("gen mesh shoji: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mshjWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshoji-*.tmp")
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

// -----------------------------------------------------------------------------
// Shared architectural builders: tracks, jambs, hikite pulls, standard panels
// -----------------------------------------------------------------------------

// mshjAddDoorwayTracks builds the lower grooved sill (shikii), upper grooved lintel (kamoi),
// and left/right outer jamb posts (hashira) grounded on y = 0.
func mshjAddDoorwayTracks(ms *mshjMeshSet, spanW, panelH float64) (sillTopY, trackOffsetZ float64) {
	sillBaseH := 0.032
	grooveDepth := 0.014
	sillTopY = sillBaseH
	lintelH := 0.052
	trackDepth := 0.114
	jambW := 0.068
	jambDepth := 0.122
	totalW := spanW + 2*jambW
	totalH := sillBaseH + panelH + lintelH
	trackOffsetZ = 0.022

	// Lower sill base grounded at y = 0.
	ms.frame.addBox(0, sillBaseH*0.5, 0, totalW, sillBaseH, trackDepth)
	// Three longitudinal guide ribs on top of the lower sill creating 2 sliding grooves.
	ribW := 0.016
	ribZ := [3]float64{-trackDepth*0.5 + ribW*0.5, 0, trackDepth*0.5 - ribW*0.5}
	for _, rz := range ribZ {
		ms.frame.addBox(0, sillBaseH+grooveDepth*0.5, rz, spanW, grooveDepth, ribW)
	}

	// Upper lintel (kamoi) with downward groove ribs.
	lintelBottomY := sillBaseH + panelH
	ms.frame.addBox(0, lintelBottomY+lintelH*0.5, 0, totalW, lintelH, trackDepth)
	for _, rz := range ribZ {
		ms.frame.addBox(0, lintelBottomY-grooveDepth*0.5, rz, spanW, grooveDepth, ribW)
	}

	// Left and right vertical jamb posts (hashira).
	postCX := spanW*0.5 + jambW*0.5
	ms.frame.addBox(-postCX, totalH*0.5, 0, jambW, totalH, jambDepth)
	ms.frame.addBox(postCX, totalH*0.5, 0, jambW, totalH, jambDepth)

	// Subtle bronze corner reinforcement plates at the top jamb corners.
	plateH := 0.044
	plateW := 0.056
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.hardware.addBox(sx*postCX, totalH-plateH*0.65, sz*(jambDepth*0.5+0.002), plateW, plateH, 0.004)
		}
	}
	return sillTopY, trackOffsetZ
}

// mshjAddHikite appends a recessed bronze hikite finger pull on both front and back faces
// of a panel centered at (px, py, pz) with panel thickness pThick.
func mshjAddHikite(ms *mshjMeshSet, px, py, pz, pThick float64, ornate bool) {
	w := 0.044
	h := 0.072
	if ornate {
		w = 0.056
		h = 0.056
	}
	bezelT := 0.007
	halfT := pThick * 0.5

	for _, side := range []float64{-1, 1} {
		zFace := pz + side*(halfT+0.0025)
		// Outer bronze bezel frame (4 bars around recessed finger well).
		ms.hardware.addBox(px, py+h*0.5-bezelT*0.5, zFace, w, bezelT, 0.005)
		ms.hardware.addBox(px, py-h*0.5+bezelT*0.5, zFace, w, bezelT, 0.005)
		ms.hardware.addBox(px-w*0.5+bezelT*0.5, py, zFace, bezelT, h-2*bezelT, 0.005)
		ms.hardware.addBox(px+w*0.5-bezelT*0.5, py, zFace, bezelT, h-2*bezelT, 0.005)
		// Recessed inner backing plate set slightly inward.
		ms.hardware.addBox(px, py, pz+side*(halfT-0.001), w-2*bezelT, h-2*bezelT, 0.003)
		if ornate {
			// Decorative circular bronze ring collar for fusuma palace pulls.
			ms.hardware.addRingZ(px, py, zFace+side*0.001, 0.016, 0.028, 0.004, 16)
		}
	}
}

// mshjSlidingPanelOffsets computes X center positions and track Z signs for N sliding panels.
func mshjSlidingPanelOffsets(n int, panelW, open float64) (xs []float64, zSigns []float64) {
	overlap := 0.018
	spanW := float64(n)*panelW - float64(n-1)*overlap
	xs = make([]float64, n)
	zSigns = make([]float64, n)

	// Closed base positions spanning [-spanW/2, +spanW/2].
	for i := 0; i < n; i++ {
		xs[i] = -spanW*0.5 + panelW*0.5 + float64(i)*(panelW-overlap)
		if i%2 == 0 {
			zSigns[i] = -1
		} else {
			zSigns[i] = 1
		}
	}

	// Open motion: inner panels slide outward toward outer jambs without leaving the doorway.
	maxSlide := (panelW - overlap) * 0.88 * open
	leftLimit := -spanW*0.5 + panelW*0.5
	rightLimit := spanW*0.5 - panelW*0.5
	mid := n / 2

	if n == 2 {
		// Right panel slides left behind/in front of left panel.
		xs[1] = math.Max(leftLimit, xs[1]-maxSlide)
		return xs, zSigns
	}
	for i := 0; i < n; i++ {
		if i == 0 || i == n-1 {
			continue
		}
		if i < mid {
			xs[i] = math.Max(leftLimit, xs[i]-maxSlide)
		} else {
			xs[i] = math.Min(rightLimit, xs[i]+maxSlide)
		}
	}
	return xs, zSigns
}

// mshjAddShojiPanel builds a single classic shoji panel with outer stiles/rails,
// lower kickboard (koshita), fine kumiko grid muntins, washi paper, and hikite pull.
func mshjAddShojiPanel(ms *mshjMeshSet, cx, baseY, cz, panelW, panelH, panelT float64, pullSide float64) {
	stileW := 0.044
	topRailH := 0.048
	botRailH := 0.052
	kickH := 0.34
	midRailH := 0.036

	// Outer stiles and top/bottom rails.
	ms.frame.addBox(cx-panelW*0.5+stileW*0.5, baseY+panelH*0.5, cz, stileW, panelH, panelT)
	ms.frame.addBox(cx+panelW*0.5-stileW*0.5, baseY+panelH*0.5, cz, stileW, panelH, panelT)
	ms.frame.addBox(cx, baseY+panelH-topRailH*0.5, cz, panelW-2*stileW, topRailH, panelT)
	ms.frame.addBox(cx, baseY+botRailH*0.5, cz, panelW-2*stileW, botRailH, panelT)

	// Lower wooden kickboard (koshita) + middle waist rail.
	innerW := panelW - 2*stileW
	kickCenterY := baseY + botRailH + kickH*0.5
	ms.kickboard.addBox(cx, kickCenterY, cz, innerW, kickH, panelT*0.62)
	midRailY := baseY + botRailH + kickH + midRailH*0.5
	ms.frame.addBox(cx, midRailY, cz, innerW, midRailH, panelT)

	// Kumiko lattice grid region above the waist rail.
	gridBotY := baseY + botRailH + kickH + midRailH
	gridTopY := baseY + panelH - topRailH
	gridH := gridTopY - gridBotY
	gridCenterY := (gridBotY + gridTopY) * 0.5

	// Translucent washi paper sheet.
	ms.paper.addBox(cx, gridCenterY, cz, innerW, gridH, 0.004)

	// Fine kumiko muntins (3 columns x 5 rows).
	cols := 3
	rows := 5
	muntinW := 0.013
	muntinT := panelT * 0.56
	for c := 1; c < cols; c++ {
		mx := cx - innerW*0.5 + innerW*float64(c)/float64(cols)
		ms.frame.addBox(mx, gridCenterY, cz, muntinW, gridH, muntinT)
	}
	for r := 1; r < rows; r++ {
		my := gridBotY + gridH*float64(r)/float64(rows)
		ms.frame.addBox(cx, my, cz, innerW, muntinW, muntinT)
	}

	// Recessed bronze hikite finger pull.
	pullX := cx + pullSide*(panelW*0.5-stileW-0.045)
	pullY := baseY + 0.92
	mshjAddHikite(ms, pullX, pullY, cz, panelT, false)
}

// -----------------------------------------------------------------------------
// Preset 1: sliding
// -----------------------------------------------------------------------------

func mshjBuildSliding(ms *mshjMeshSet, opts mshjOptions, _ *mshjRNG) {
	panelW := 0.88
	panelH := 2.00
	panelT := 0.032
	overlap := 0.018
	spanW := float64(opts.Panels)*panelW - float64(opts.Panels-1)*overlap

	sillTopY, trackOffsetZ := mshjAddDoorwayTracks(ms, spanW, panelH)
	xs, zSigns := mshjSlidingPanelOffsets(opts.Panels, panelW, opts.Open)

	for i := 0; i < opts.Panels; i++ {
		pullSide := 1.0
		if i >= opts.Panels/2 {
			pullSide = -1.0
		}
		mshjAddShojiPanel(ms, xs[i], sillTopY, zSigns[i]*trackOffsetZ, panelW, panelH, panelT, pullSide)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: folding (freestanding zigzag hinged byobu / shoji screen)
// -----------------------------------------------------------------------------

func mshjBuildFolding(ms *mshjMeshSet, opts mshjOptions, _ *mshjRNG) {
	panelW := 0.62
	panelH := 1.82
	panelT := 0.028
	stileW := 0.038
	topRailH := 0.042
	botRailH := 0.046
	kickH := 0.28
	midRailH := 0.032
	footH := 0.022

	// Fold angle in radians: open=0 => ~14 deg subtle zigzag, open=1 => ~66 deg deep fold.
	foldAngle := (14.0 + 52.0*opts.Open) * math.Pi / 180.0
	hingeGap := 0.008
	stepLen := panelW + hingeGap

	// Compute hinge joints in XZ plane and recenter around origin.
	joints := make([][2]float64, opts.Panels+1)
	x, z := 0.0, 0.0
	joints[0] = [2]float64{x, z}
	for i := 0; i < opts.Panels; i++ {
		dir := foldAngle
		if i%2 == 1 {
			dir = -foldAngle
		}
		x += math.Cos(dir) * stepLen
		z += math.Sin(dir) * stepLen
		joints[i+1] = [2]float64{x, z}
	}
	minX, maxX := joints[0][0], joints[0][0]
	minZ, maxZ := joints[0][1], joints[0][1]
	for _, j := range joints {
		if j[0] < minX {
			minX = j[0]
		}
		if j[0] > maxX {
			maxX = j[0]
		}
		if j[1] < minZ {
			minZ = j[1]
		}
		if j[1] > maxZ {
			maxZ = j[1]
		}
	}
	offX := -(minX + maxX) * 0.5
	offZ := -(minZ + maxZ) * 0.5
	for i := range joints {
		joints[i][0] += offX
		joints[i][1] += offZ
	}

	uy := mshjVec3{0, 1, 0}
	innerW := panelW - 2*stileW
	gridBotY := footH + botRailH + kickH + midRailH
	gridTopY := footH + panelH - topRailH
	gridH := gridTopY - gridBotY
	gridCenterY := (gridBotY + gridTopY) * 0.5

	for i := 0; i < opts.Panels; i++ {
		pA := mshjVec3{joints[i][0], 0, joints[i][1]}
		pB := mshjVec3{joints[i+1][0], 0, joints[i+1][1]}
		ux := pB.sub(pA).normalize()
		uz := ux.cross(uy).normalize()
		midXZ := pA.add(pB).scale(0.5)

		addPanelBox := func(localX, yCenter, localZ, sx, sy, sz float64, sub *mshjSubmesh) {
			c := midXZ.add(ux.scale(localX)).add(uy.scale(yCenter)).add(uz.scale(localZ))
			sub.addOrientedBox(c, ux, uy, uz, sx, sy, sz)
		}

		// Two small wooden feet grounded at y = 0.
		addPanelBox(-panelW*0.5+stileW*0.6, footH*0.5, 0, stileW*1.1, footH, panelT*1.1, ms.frame)
		addPanelBox(panelW*0.5-stileW*0.6, footH*0.5, 0, stileW*1.1, footH, panelT*1.1, ms.frame)

		// Outer stiles and top/bottom rails.
		addPanelBox(-panelW*0.5+stileW*0.5, footH+panelH*0.5, 0, stileW, panelH, panelT, ms.frame)
		addPanelBox(panelW*0.5-stileW*0.5, footH+panelH*0.5, 0, stileW, panelH, panelT, ms.frame)
		addPanelBox(0, footH+panelH-topRailH*0.5, 0, innerW, topRailH, panelT, ms.frame)
		addPanelBox(0, footH+botRailH*0.5, 0, innerW, botRailH, panelT, ms.frame)

		// Kickboard + waist rail.
		addPanelBox(0, footH+botRailH+kickH*0.5, 0, innerW, kickH, panelT*0.62, ms.kickboard)
		addPanelBox(0, footH+botRailH+kickH+midRailH*0.5, 0, innerW, midRailH, panelT, ms.frame)

		// Translucent washi paper sheet.
		addPanelBox(0, gridCenterY, 0, innerW, gridH, 0.004, ms.paper)

		// Kumiko grid muntins (3 cols x 5 rows).
		cols, rows := 3, 5
		muntinW := 0.011
		muntinT := panelT * 0.56
		for c := 1; c < cols; c++ {
			lx := -innerW*0.5 + innerW*float64(c)/float64(cols)
			addPanelBox(lx, gridCenterY, 0, muntinW, gridH, muntinT, ms.frame)
		}
		for r := 1; r < rows; r++ {
			ly := gridBotY + gridH*float64(r)/float64(rows)
			addPanelBox(0, ly, 0, innerW, muntinW, muntinT, ms.frame)
		}

		// Brass corner brackets at top and bottom outer corners.
		for _, sx := range []float64{-1, 1} {
			addPanelBox(sx*(panelW*0.5-0.022), footH+panelH-0.022, 0, 0.044, 0.044, panelT+0.004, ms.hardware)
			addPanelBox(sx*(panelW*0.5-0.022), footH+0.022, 0, 0.044, 0.044, panelT+0.004, ms.hardware)
		}
	}

	// Articulated brass barrel hinges between adjacent panels.
	hingeHeights := []float64{footH + 0.24, footH + panelH*0.5, footH + panelH - 0.24}
	for i := 1; i < opts.Panels; i++ {
		jx, jz := joints[i][0], joints[i][1]
		for _, hy := range hingeHeights {
			ms.hardware.addCylinder(
				mshjVec3{jx, hy - 0.035, jz},
				mshjVec3{jx, hy + 0.035, jz},
				0.0085, 10,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: yukimi (snow-viewing shoji with lower glass pane & mini sliding sash)
// -----------------------------------------------------------------------------

func mshjBuildYukimi(ms *mshjMeshSet, opts mshjOptions, _ *mshjRNG) {
	panelW := 0.90
	panelH := 2.00
	panelT := 0.036
	overlap := 0.018
	spanW := float64(opts.Panels)*panelW - float64(opts.Panels-1)*overlap

	sillTopY, trackOffsetZ := mshjAddDoorwayTracks(ms, spanW, panelH)
	// Gentle door slide combined with vertical snow-viewing sash lift controlled by -open.
	xs, zSigns := mshjSlidingPanelOffsets(opts.Panels, panelW, opts.Open*0.35)

	stileW := 0.046
	topRailH := 0.048
	botRailH := 0.048
	kickH := 0.16
	glassRailH := 0.034
	glassH := 0.66
	innerW := panelW - 2*stileW

	for i := 0; i < opts.Panels; i++ {
		cx := xs[i]
		cz := zSigns[i] * trackOffsetZ
		baseY := sillTopY

		// Outer stiles and top/bottom rails.
		ms.frame.addBox(cx-panelW*0.5+stileW*0.5, baseY+panelH*0.5, cz, stileW, panelH, panelT)
		ms.frame.addBox(cx+panelW*0.5-stileW*0.5, baseY+panelH*0.5, cz, stileW, panelH, panelT)
		ms.frame.addBox(cx, baseY+panelH-topRailH*0.5, cz, innerW, topRailH, panelT)
		ms.frame.addBox(cx, baseY+botRailH*0.5, cz, innerW, botRailH, panelT)

		// Short lower kickboard so seated viewers see the snow garden.
		ms.kickboard.addBox(cx, baseY+botRailH+kickH*0.5, cz, innerW, kickH, panelT*0.62)
		lowerRailY := baseY + botRailH + kickH + glassRailH*0.5
		ms.frame.addBox(cx, lowerRailY, cz, innerW, glassRailH, panelT)

		// Lower clear glass viewing window.
		glassBotY := baseY + botRailH + kickH + glassRailH
		glassTopY := glassBotY + glassH
		glassCenterY := (glassBotY + glassTopY) * 0.5
		ms.glass.addBox(cx, glassCenterY, cz-panelT*0.18, innerW, glassH, 0.005)

		// Horizontal transom rail separating lower glass from upper paper kumiko.
		upperRailY := glassTopY + glassRailH*0.5
		ms.frame.addBox(cx, upperRailY, cz, innerW, glassRailH, panelT)

		// Upper kumiko shoji section.
		gridBotY := glassTopY + glassRailH
		gridTopY := baseY + panelH - topRailH
		gridH := gridTopY - gridBotY
		gridCenterY := (gridBotY + gridTopY) * 0.5
		ms.paper.addBox(cx, gridCenterY, cz, innerW, gridH, 0.004)

		cols, rows := 3, 4
		muntinW := 0.013
		muntinT := panelT * 0.54
		for c := 1; c < cols; c++ {
			mx := cx - innerW*0.5 + innerW*float64(c)/float64(cols)
			ms.frame.addBox(mx, gridCenterY, cz, muntinW, gridH, muntinT)
		}
		for r := 1; r < rows; r++ {
			my := gridBotY + gridH*float64(r)/float64(rows)
			ms.frame.addBox(cx, my, cz, innerW, muntinW, muntinT)
		}

		// Sliding mini inner paper sash (age-sage shoji) mounted on inner guide rails.
		// Slides upward from covering the glass (open=0) to revealing the glass (open=1).
		sashW := innerW - 0.016
		sashH := glassH - 0.012
		sashLift := opts.Open * (glassH * 0.88)
		sashBotY := glassBotY + 0.006 + sashLift
		sashCenterY := sashBotY + sashH*0.5
		sashZ := cz + panelT*0.24
		sashFrameW := 0.022
		sashT := 0.014

		// Vertical guide channels for the mini sash.
		ms.frame.addBox(cx-innerW*0.5+0.007, (glassBotY+gridTopY)*0.5, sashZ, 0.012, gridTopY-glassBotY, 0.012)
		ms.frame.addBox(cx+innerW*0.5-0.007, (glassBotY+gridTopY)*0.5, sashZ, 0.012, gridTopY-glassBotY, 0.012)

		// Mini sash frame + 3x2 kumiko + washi paper + bronze finger lift tab.
		ms.frame.addBox(cx-sashW*0.5+sashFrameW*0.5, sashCenterY, sashZ, sashFrameW, sashH, sashT)
		ms.frame.addBox(cx+sashW*0.5-sashFrameW*0.5, sashCenterY, sashZ, sashFrameW, sashH, sashT)
		ms.frame.addBox(cx, sashBotY+sashFrameW*0.5, sashZ, sashW-2*sashFrameW, sashFrameW, sashT)
		ms.frame.addBox(cx, sashBotY+sashH-sashFrameW*0.5, sashZ, sashW-2*sashFrameW, sashFrameW, sashT)
		sashInnerW := sashW - 2*sashFrameW
		sashInnerH := sashH - 2*sashFrameW
		ms.paper.addBox(cx, sashCenterY, sashZ, sashInnerW, sashInnerH, 0.003)
		for c := 1; c < 3; c++ {
			mx := cx - sashInnerW*0.5 + sashInnerW*float64(c)/3.0
			ms.frame.addBox(mx, sashCenterY, sashZ, 0.009, sashInnerH, sashT*0.7)
		}
		ms.frame.addBox(cx, sashCenterY, sashZ, sashInnerW, 0.009, sashT*0.7)
		ms.hardware.addBox(cx, sashBotY+sashFrameW*0.5, sashZ+sashT*0.5+0.004, 0.048, 0.014, 0.008)

		// Main panel hikite pull.
		pullSide := 1.0
		if i >= opts.Panels/2 {
			pullSide = -1.0
		}
		mshjAddHikite(ms, cx+pullSide*(panelW*0.5-stileW-0.042), baseY+1.04, cz, panelT, false)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: moon (architectural teahouse wall with circular marumado moon-window)
// -----------------------------------------------------------------------------

func mshjBuildMoon(ms *mshjMeshSet, opts mshjOptions, _ *mshjRNG) {
	wallH := 2.24
	wallDepth := 0.12
	sillH := 0.055
	lintelH := 0.065
	postW := 0.085
	dadoH := 0.36

	// Center wall bay width + optional flanking bays driven by -panels.
	centerBayW := 1.76
	sideBayW := 0.0
	if opts.Panels >= 3 {
		sideBayW = 0.42 + 0.14*float64(opts.Panels-3)
	}
	totalSpanW := centerBayW + 2*sideBayW
	totalW := totalSpanW + 2*postW

	// Floor sill grounded at y = 0 and upper lintel beam.
	ms.frame.addBox(0, sillH*0.5, 0, totalW, sillH, wallDepth+0.02)
	ms.frame.addBox(0, wallH-lintelH*0.5, 0, totalW, lintelH, wallDepth+0.02)

	// Outer structural posts (hashira).
	ms.frame.addBox(-totalSpanW*0.5-postW*0.5, wallH*0.5, 0, postW, wallH, wallDepth+0.025)
	ms.frame.addBox(totalSpanW*0.5+postW*0.5, wallH*0.5, 0, postW, wallH, wallDepth+0.025)

	// Center wall panel with recessed circular marumado moon-window aperture.
	innerH := wallH - sillH - lintelH
	wallCenterY := sillH + innerH*0.5
	moonR := 0.56
	moonCY := sillH + dadoH + (innerH-dadoH)*0.52

	// Lower wainscot dado strip below the circular moon-window zone.
	dadoCenterY := sillH + dadoH*0.5
	ms.kickboard.addBox(0, dadoCenterY, 0, centerBayW, dadoH, wallDepth*0.86)
	ms.frame.addBox(0, sillH+dadoH, 0, centerBayW, 0.032, wallDepth*0.96)

	// Upper wall section containing the circular aperture (watertight radial quad mesh).
	upperWallH := innerH - dadoH
	upperWallCY := sillH + dadoH + upperWallH*0.5
	if moonCY-moonR < sillH+dadoH+0.05 {
		moonCY = upperWallCY
	}
	ms.kickboard.addWallWithCircularHole(0, upperWallCY, 0, centerBayW, upperWallH, wallDepth*0.86, moonR, 36)

	// Turned circular cedar/bamboo marumado frame ring around the aperture.
	ms.frame.addRingZ(0, upperWallCY, 0, moonR-0.028, moonR+0.024, wallDepth*0.98, 36)

	// Circular translucent washi paper disc inside the moon-window.
	paperR := moonR - 0.024
	ms.paper.addDiscZ(0, upperWallCY, -0.012, paperR, 0.004, 36)

	// Slender bamboo/cedar kumiko lattice rods clipped cleanly inside the circular opening.
	rodR := 0.0085
	gridOffsets := []float64{-0.34, -0.17, 0.0, 0.17, 0.34}
	for _, ox := range gridOffsets {
		if math.Abs(ox) >= paperR*0.96 {
			continue
		}
		halfChord := math.Sqrt(paperR*paperR - ox*ox)
		ms.frame.addCylinder(
			mshjVec3{ox, upperWallCY - halfChord, 0.004},
			mshjVec3{ox, upperWallCY + halfChord, 0.004},
			rodR, 8,
		)
	}
	for _, oy := range gridOffsets {
		if math.Abs(oy) >= paperR*0.96 {
			continue
		}
		halfChord := math.Sqrt(paperR*paperR - oy*oy)
		ms.frame.addCylinder(
			mshjVec3{-halfChord, upperWallCY + oy, 0.016},
			mshjVec3{halfChord, upperWallCY + oy, 0.016},
			rodR*0.9, 8,
		)
	}

	// Optional sliding inner crescent shutter on the back side driven by -open.
	// At open=0 it sits flush to the side; at open=1 it slides across partially to frame the moon.
	shutterW := moonR * 1.15
	shutterH := moonR * 2.02
	shutterX := -moonR*1.48 + opts.Open*(moonR*0.72)
	shutterZ := -wallDepth*0.5 - 0.018
	ms.frame.addBox(shutterX, upperWallCY, shutterZ, shutterW, 0.024, 0.018)
	ms.frame.addBox(shutterX-shutterW*0.5+0.014, upperWallCY, shutterZ, 0.028, shutterH, 0.018)
	ms.frame.addBox(shutterX+shutterW*0.5-0.014, upperWallCY, shutterZ, 0.028, shutterH, 0.018)
	ms.frame.addBox(shutterX, upperWallCY+shutterH*0.5-0.014, shutterZ, shutterW, 0.028, 0.018)
	ms.frame.addBox(shutterX, upperWallCY-shutterH*0.5+0.014, shutterZ, shutterW, 0.028, 0.018)
	ms.paper.addBox(shutterX, upperWallCY, shutterZ, shutterW-0.056, shutterH-0.056, 0.003)

	// Flanking vertical divider posts and side shoji alcove panels when panels >= 3.
	if sideBayW > 0 {
		for _, sx := range []float64{-1, 1} {
			divX := sx * (centerBayW*0.5 + 0.026)
			ms.frame.addBox(divX, wallCenterY, 0, 0.052, innerH, wallDepth*0.95)
			bayCX := sx * (centerBayW*0.5 + 0.052 + (sideBayW-0.052)*0.5)
			bayW := sideBayW - 0.052
			if bayW > 0.12 {
				ms.kickboard.addBox(bayCX, dadoCenterY, 0, bayW, dadoH, wallDepth*0.84)
				ms.frame.addBox(bayCX, sillH+dadoH, 0, bayW, 0.032, wallDepth*0.94)
				ms.paper.addBox(bayCX, upperWallCY, 0, bayW-0.02, upperWallH-0.02, 0.005)
				for r := 1; r < 5; r++ {
					ry := sillH + dadoH + upperWallH*float64(r)/5.0
					ms.frame.addBox(bayCX, ry, 0, bayW, 0.012, 0.022)
				}
				ms.frame.addBox(bayCX, upperWallCY, 0, 0.012, upperWallH, 0.022)
			}
		}
	}

	// Bronze decorative nail-head studs (kugikakushi) on the lintel and posts.
	for _, sx := range []float64{-1, 1} {
		px := sx * (totalSpanW*0.5 + postW*0.5)
		ms.hardware.addBox(px, wallH-lintelH*0.5, wallDepth*0.5+0.015, 0.036, 0.036, 0.010)
		ms.hardware.addBox(px, wallH-lintelH*0.5, -wallDepth*0.5-0.015, 0.036, 0.036, 0.010)
		ms.hardware.addBox(px, sillH+dadoH, wallDepth*0.5+0.015, 0.028, 0.028, 0.008)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: fusuma (opaque painted gold-leaf/cream sliding palace doors)
// -----------------------------------------------------------------------------

func mshjBuildFusuma(ms *mshjMeshSet, opts mshjOptions, _ *mshjRNG) {
	panelW := 0.94
	panelH := 2.04
	panelT := 0.038
	overlap := 0.018
	spanW := float64(opts.Panels)*panelW - float64(opts.Panels-1)*overlap

	sillTopY, trackOffsetZ := mshjAddDoorwayTracks(ms, spanW, panelH)
	xs, zSigns := mshjSlidingPanelOffsets(opts.Panels, panelW, opts.Open)

	borderW := 0.034
	innerW := panelW - 2*borderW
	innerH := panelH - 2*borderW

	for i := 0; i < opts.Panels; i++ {
		cx := xs[i]
		cz := zSigns[i] * trackOffsetZ
		baseY := sillTopY

		// Black lacquer outer border frame (fuchi).
		ms.frame.addBox(cx-panelW*0.5+borderW*0.5, baseY+panelH*0.5, cz, borderW, panelH, panelT)
		ms.frame.addBox(cx+panelW*0.5-borderW*0.5, baseY+panelH*0.5, cz, borderW, panelH, panelT)
		ms.frame.addBox(cx, baseY+panelH-borderW*0.5, cz, innerW, borderW, panelT)
		ms.frame.addBox(cx, baseY+borderW*0.5, cz, innerW, borderW, panelT)

		// Solid opaque painted silk-paper / gold-leaf fusuma core.
		ms.paper.addBox(cx, baseY+panelH*0.5, cz, innerW, innerH, panelT*0.78)

		// Subtle gilded decorative horizon/cloud accent bands on both faces (kickboard material slot).
		bandZ := panelT*0.39 + 0.0015
		for _, side := range []float64{-1, 1} {
			// Lower gilded ground band and upper cloud trim band.
			ms.kickboard.addBox(cx, baseY+0.26, cz+side*bandZ, innerW-0.02, 0.22, 0.003)
			ms.kickboard.addBox(cx, baseY+panelH-0.28, cz+side*bandZ, innerW-0.02, 0.14, 0.003)
			ms.kickboard.addBox(cx, baseY+0.42, cz+side*bandZ, innerW-0.02, 0.018, 0.003)
		}

		// Ornate recessed circular bronze hikite pull.
		pullSide := 1.0
		if i >= opts.Panels/2 {
			pullSide = -1.0
		}
		mshjAddHikite(ms, cx+pullSide*(panelW*0.5-borderW-0.075), baseY+0.94, cz, panelT*0.78, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: torn (abandoned/haunted dojo shoji with torn paper & broken muntins)
// -----------------------------------------------------------------------------

func mshjBuildTorn(ms *mshjMeshSet, opts mshjOptions, rng *mshjRNG) {
	panelW := 0.88
	panelH := 2.00
	panelT := 0.032
	overlap := 0.018
	spanW := float64(opts.Panels)*panelW - float64(opts.Panels-1)*overlap

	sillTopY, trackOffsetZ := mshjAddDoorwayTracks(ms, spanW, panelH)
	xs, zSigns := mshjSlidingPanelOffsets(opts.Panels, panelW, opts.Open)

	stileW := 0.044
	topRailH := 0.048
	botRailH := 0.052
	kickH := 0.34
	midRailH := 0.036
	innerW := panelW - 2*stileW

	cols := 3
	rows := 5
	muntinW := 0.013
	muntinT := panelT * 0.56

	for i := 0; i < opts.Panels; i++ {
		cx := xs[i]
		cz := zSigns[i] * trackOffsetZ
		baseY := sillTopY

		// Outer stiles and top/bottom rails.
		ms.frame.addBox(cx-panelW*0.5+stileW*0.5, baseY+panelH*0.5, cz, stileW, panelH, panelT)
		ms.frame.addBox(cx+panelW*0.5-stileW*0.5, baseY+panelH*0.5, cz, stileW, panelH, panelT)
		ms.frame.addBox(cx, baseY+panelH-topRailH*0.5, cz, innerW, topRailH, panelT)
		ms.frame.addBox(cx, baseY+botRailH*0.5, cz, innerW, botRailH, panelT)

		// Lower kickboard + waist rail.
		ms.kickboard.addBox(cx, baseY+botRailH+kickH*0.5, cz, innerW, kickH, panelT*0.62)
		ms.frame.addBox(cx, baseY+botRailH+kickH+midRailH*0.5, cz, innerW, midRailH, panelT)

		gridBotY := baseY + botRailH + kickH + midRailH
		gridTopY := baseY + panelH - topRailH
		gridH := gridTopY - gridBotY
		cellW := innerW / float64(cols)
		cellH := gridH / float64(rows)

		// Populate each cell: intact paper, ragged torn paper remnants, or completely ripped open.
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				x0 := cx - innerW*0.5 + float64(c)*cellW
				x1 := x0 + cellW
				y0 := gridBotY + float64(r)*cellH
				y1 := y0 + cellH

				roll := rng.float64()
				switch {
				case roll < 0.42:
					// Intact paper pane.
					ms.paper.addBox((x0+x1)*0.5, (y0+y1)*0.5, cz, cellW, cellH, 0.004)
				case roll < 0.82:
					// Torn paper: jagged triangular flaps clinging to cell edges.
					mshjAddTornPaperCell(ms.paper, x0, x1, y0, y1, cz, rng)
				default:
					// Completely torn out cell, leaving only one small corner shred.
					f := rng.rangeFloat(0.22, 0.42)
					mshjAddDoubleTri(ms.paper,
						mshjVec3{x0, y1, cz},
						mshjVec3{x0 + cellW*f, y1, cz},
						mshjVec3{x0, y1 - cellH*f, cz},
					)
				}
			}
		}

		// Vertical kumiko muntins: some intact, some snapped into hanging splinters.
		for c := 1; c < cols; c++ {
			mx := cx - innerW*0.5 + float64(c)*cellW
			for r := 0; r < rows; r++ {
				y0 := gridBotY + float64(r)*cellH
				y1 := y0 + cellH
				roll := rng.float64()
				if roll < 0.72 {
					ms.frame.addBox(mx, (y0+y1)*0.5, cz, muntinW, cellH, muntinT)
				} else if roll < 0.90 {
					// Snapped dangling stub tilted slightly forward/sideways.
					stubLen := cellH * rng.rangeFloat(0.32, 0.58)
					tilt := rng.rangeFloat(-0.22, 0.22)
					ux := mshjVec3{math.Cos(tilt), math.Sin(tilt), 0}
					uy := mshjVec3{-math.Sin(tilt), math.Cos(tilt), 0}
					uz := mshjVec3{0, 0, 1}
					ms.frame.addOrientedBox(mshjVec3{mx, y1 - stubLen*0.5, cz + 0.004}, ux, uy, uz, muntinW, stubLen, muntinT)
				}
			}
		}

		// Horizontal kumiko muntins: some intact, some broken mid-span.
		for r := 1; r < rows; r++ {
			my := gridBotY + float64(r)*cellH
			for c := 0; c < cols; c++ {
				x0 := cx - innerW*0.5 + float64(c)*cellW
				x1 := x0 + cellW
				roll := rng.float64()
				if roll < 0.74 {
					ms.frame.addBox((x0+x1)*0.5, my, cz, cellW, muntinW, muntinT)
				} else if roll < 0.92 {
					stubLen := cellW * rng.rangeFloat(0.28, 0.55)
					ms.frame.addBox(x0+stubLen*0.5, my, cz, stubLen, muntinW, muntinT)
				}
			}
		}

		// Recessed bronze hikite pull.
		pullSide := 1.0
		if i >= opts.Panels/2 {
			pullSide = -1.0
		}
		mshjAddHikite(ms, cx+pullSide*(panelW*0.5-stileW-0.045), baseY+0.92, cz, panelT, false)
	}
}

func mshjAddTornPaperCell(sub *mshjSubmesh, x0, x1, y0, y1, cz float64, rng *mshjRNG) {
	w := x1 - x0
	h := y1 - y0
	// Add 3 jagged paper shards along different edges of the cell with slight curl in Z.
	curl := rng.rangeFloat(0.004, 0.014)
	// Top-left jagged flap
	mshjAddDoubleTri(sub,
		mshjVec3{x0, y1, cz},
		mshjVec3{x0 + w*rng.rangeFloat(0.45, 0.85), y1, cz},
		mshjVec3{x0 + w*rng.rangeFloat(0.12, 0.38), y1 - h*rng.rangeFloat(0.32, 0.62), cz + curl},
	)
	// Bottom-right jagged flap
	mshjAddDoubleTri(sub,
		mshjVec3{x1, y0, cz},
		mshjVec3{x1 - w*rng.rangeFloat(0.42, 0.82), y0, cz},
		mshjVec3{x1 - w*rng.rangeFloat(0.15, 0.40), y0 + h*rng.rangeFloat(0.28, 0.58), cz - curl},
	)
	// Left-edge hanging strip
	mshjAddDoubleTri(sub,
		mshjVec3{x0, y0, cz},
		mshjVec3{x0, y0 + h*rng.rangeFloat(0.40, 0.72), cz},
		mshjVec3{x0 + w*rng.rangeFloat(0.18, 0.42), y0 + h*rng.rangeFloat(0.15, 0.35), cz + curl*0.7},
	)
}

func mshjAddDoubleTri(sub *mshjSubmesh, p0, p1, p2 mshjVec3) {
	uv0, uv1, uv2 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1}
	sub.addTri(p0, p1, p2, uv0, uv1, uv2)
	sub.addTri(p0, p2, p1, uv0, uv2, uv1)
}
