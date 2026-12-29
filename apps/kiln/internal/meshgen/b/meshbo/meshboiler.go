package meshbo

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

var MeshboilerCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshboiler",
	Summary: "Generate procedural industrial steam boiler, basement horror furnace, steampunk pressure tank, marine boiler, and hot-water tank GLBs, and riveted horizontal, vertical and steampunk boiler machines with valves and piping",
	Define:  mblrDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"horizontal", "horizontal"}, {"vertical", "vertical"}, {"steampunk-engine", "steampunk"}},
	Command: mblrmCommand,
})

type mblrOptions struct {
	Preset string
	Finish string
	Scale  float64
	Pipes  bool
	Glow   bool
	Gauges bool
	Seed   int64
}

type mblrReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Pipes     bool       `json:"pipes"`
	Glow      bool       `json:"glow"`
	Gauges    bool       `json:"gauges"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblrResult struct {
	clikit.Result
	mblrReport
}

func mblrDefaultOptions() mblrOptions {
	return mblrOptions{
		Preset: "industrial",
		Finish: "",
		Scale:  1.0,
		Pipes:  true,
		Glow:   true,
		Gauges: true,
		Seed:   42,
	}
}

func mblrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mblrDefaultOptions()
	var (
		outPath string
		preset  string
		scale   float64
		pipes   bool
		glow    bool
		gauges  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "boiler `style`: industrial, basement, steampunk, marine, tank, or dual")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&pipes, "pipes", defaults.Pipes, "include outlet steam pipe manifold and red handwheel valves")
	fs.BoolVar(&glow, "lit", defaults.Glow, "include glowing firebox embers behind grate")
	fs.BoolVar(&gauges, "gauges", defaults.Gauges, "include brass pressure dial gauges")
	fs.StringVar(&finish, "finish", defaults.Finish, "surface `finish`: iron, rusted, copper, industrial, or green (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rivet, pipe, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boiler takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boiler needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "industrial", "basement", "steampunk", "marine", "tank", "dual":
		default:
			return clikit.Usagef("-style must be industrial, basement, steampunk, marine, tank, or dual, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "iron", "rusted", "copper", "industrial", "green":
			default:
				return clikit.Usagef("-finish must be iron, rusted, copper, industrial, or green, got %q", finish)
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mblrOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Pipes:  pipes,
			Glow:   glow,
			Gauges: gauges,
			Seed:   seed,
		}

		rep, err := mblrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshboiler"},
			mblrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mblrDefaultFinish(preset string) string {
	switch preset {
	case "basement":
		return "rusted"
	case "steampunk":
		return "copper"
	case "marine":
		return "iron"
	case "tank":
		return "industrial"
	case "dual":
		return "green"
	default:
		return "industrial"
	}
}

// mblrRNG is a deterministic SplitMix64 PRNG so geometry variation is repeatable across platforms.
type mblrRNG struct {
	state uint64
}

func mblrNewRNG(seed int64) *mblrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mblrRNG{state: s}
}

func (r *mblrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mblrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mblrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// mblrMesh accumulates indexed triangle geometry for one material slot.
type mblrMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mblrBuckets struct {
	drum     *mblrMesh
	support  *mblrMesh
	brass    *mblrMesh
	valve    *mblrMesh
	pipe     *mblrMesh
	darkIron *mblrMesh
	glass    *mblrMesh
	ember    *mblrMesh
}

func mblrNewBuckets() *mblrBuckets {
	return &mblrBuckets{
		drum:     &mblrMesh{},
		support:  &mblrMesh{},
		brass:    &mblrMesh{},
		valve:    &mblrMesh{},
		pipe:     &mblrMesh{},
		darkIron: &mblrMesh{},
		glass:    &mblrMesh{},
		ember:    &mblrMesh{},
	}
}

func (b *mblrBuckets) all() []*mblrMesh {
	return []*mblrMesh{b.drum, b.support, b.brass, b.valve, b.pipe, b.darkIron, b.glass, b.ember}
}

func (m *mblrMesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l > 1e-9 {
		nx /= l
		ny /= l
		nz /= l
	} else {
		nx, ny, nz = 0, 1, 0
	}
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mblrMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mblrMesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64, uScale, vScale float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], uScale, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], uScale, vScale)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mblrCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mblrSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mblrNorm(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-9 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// mblrAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mblrAddBox(m *mblrMesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, sx, sy)
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, sx, sy)
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, sz, sy)
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, sz, sy)
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, sx, sz)
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, sx, sz)
}

// mblrAddTaperedBox adds a tapered block from y0 (width sx0, depth sz0) to y1 (width sx1, depth sz1).
func mblrAddTaperedBox(m *mblrMesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64) {
	b0 := [3]float64{cx - sx0*0.5, y0, cz + sz0*0.5}
	b1 := [3]float64{cx + sx0*0.5, y0, cz + sz0*0.5}
	b2 := [3]float64{cx + sx0*0.5, y0, cz - sz0*0.5}
	b3 := [3]float64{cx - sx0*0.5, y0, cz - sz0*0.5}

	t0 := [3]float64{cx - sx1*0.5, y1, cz + sz1*0.5}
	t1 := [3]float64{cx + sx1*0.5, y1, cz + sz1*0.5}
	t2 := [3]float64{cx + sx1*0.5, y1, cz - sz1*0.5}
	t3 := [3]float64{cx - sx1*0.5, y1, cz - sz1*0.5}

	h := math.Abs(y1 - y0)
	addFace := func(p0, p1, p2, p3 [3]float64, u, v float64) {
		n := mblrNorm(mblrCross(mblrSub(p1, p0), mblrSub(p3, p0)))
		m.addQuad(p0, p1, p2, p3, n, u, v)
	}
	addFace(b0, b1, t1, t0, sx0, h)
	addFace(b1, b2, t2, t1, sz0, h)
	addFace(b2, b3, t3, t2, sx0, h)
	addFace(b3, b0, t0, t3, sz0, h)
	m.addQuad(t0, t1, t2, t3, [3]float64{0, 1, 0}, sx1, sz1)
	m.addQuad(b3, b2, b1, b0, [3]float64{0, -1, 0}, sx0, sz0)
}

// mblrAddCylinderY adds a vertical cylinder or frustum from y0 to y1.
func mblrAddCylinderY(m *mblrMesh, cx, y0, y1, cz, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	nLen := math.Sqrt(dy*dy + dr*dr)
	ny := 0.0
	nr := 1.0
	if nLen > 1e-9 {
		ny = dr / nLen
		nr = dy / nLen
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*nr, sa*nr
		m.addVertex(cx+r0*ca, y0, cz+r0*sa, nx, ny, nz, u, 0)
		m.addVertex(cx+r1*ca, y1, cz+r1*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		v0 := base + uint32(i*2)
		v1 := v0 + 1
		v2 := v0 + 2
		v3 := v0 + 3
		m.addTri(v0, v1, v3)
		m.addTri(v0, v3, v2)
	}

	if capTop && r1 > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capBottom && r0 > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mblrAddCylinderZ adds a horizontal cylinder or frustum along Z from z0 to z1.
func mblrAddCylinderZ(m *mblrMesh, cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dz := z1 - z0
	dr := r0 - r1
	nLen := math.Sqrt(dz*dz + dr*dr)
	nz := 0.0
	nr := 1.0
	if nLen > 1e-9 {
		nz = dr / nLen
		nr = dz / nLen
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny := ca*nr, sa*nr
		m.addVertex(cx+r0*ca, cy+r0*sa, z0, nx, ny, nz, u, 0)
		m.addVertex(cx+r1*ca, cy+r1*sa, z1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		v0 := base + uint32(i*2)
		v1 := v0 + 1
		v2 := v0 + 2
		v3 := v0 + 3
		m.addTri(v0, v2, v3)
		m.addTri(v0, v3, v1)
	}

	if cap1 && r1 > 1e-6 {
		center := m.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r1*ca, cy+r1*sa, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if cap0 && r0 > 1e-6 {
		center := m.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r0*ca, cy+r0*sa, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// mblrAddCylinderX adds a horizontal cylinder or frustum along X from x0 to x1.
func mblrAddCylinderX(m *mblrMesh, x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx := x1 - x0
	dr := r0 - r1
	nLen := math.Sqrt(dx*dx + dr*dr)
	nx := 0.0
	nr := 1.0
	if nLen > 1e-9 {
		nx = dr / nLen
		nr = dx / nLen
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ny, nz := ca*nr, sa*nr
		m.addVertex(x0, cy+r0*ca, cz+r0*sa, nx, ny, nz, u, 0)
		m.addVertex(x1, cy+r1*ca, cz+r1*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		v0 := base + uint32(i*2)
		v1 := v0 + 1
		v2 := v0 + 2
		v3 := v0 + 3
		m.addTri(v0, v2, v3)
		m.addTri(v0, v3, v1)
	}

	if cap1 && r1 > 1e-6 {
		center := m.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(x1, cy+r1*ca, cz+r1*sa, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if cap0 && r0 > 1e-6 {
		center := m.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(x0, cy+r0*ca, cz+r0*sa, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// mblrAddDomeZ adds a dished end cap protruding along +Z (signZ=+1) or -Z (signZ=-1).
func mblrAddDomeZ(m *mblrMesh, cx, cy, zBase, r, depth float64, segs, rings int, signZ float64) {
	if segs < 4 {
		segs = 4
	}
	if rings < 2 {
		rings = 2
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi * 0.5
		cr := math.Cos(phi) * r
		cz := zBase + signZ*math.Sin(phi)*depth
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + cr*ct
			py := cy + cr*st
			nx := math.Cos(phi) * ct * depth
			ny := math.Cos(phi) * st * depth
			nz := signZ * math.Sin(phi) * r
			m.addVertex(px, py, cz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			if signZ >= 0 {
				m.addTri(a, b, d)
				m.addTri(a, d, c)
			} else {
				m.addTri(a, d, b)
				m.addTri(a, c, d)
			}
		}
	}
}

// mblrAddDomeY adds a domed cap protruding along +Y.
func mblrAddDomeY(m *mblrMesh, cx, yBase, cz, r, height float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 2 {
		rings = 2
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi * 0.5
		cr := math.Cos(phi) * r
		cy := yBase + math.Sin(phi)*height
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + cr*ct
			pz := cz + cr*st
			nx := math.Cos(phi) * ct * height
			ny := math.Sin(phi) * r
			nz := math.Cos(phi) * st * height
			m.addVertex(px, cy, pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			m.addTri(a, d, b)
			m.addTri(a, c, d)
		}
	}
}

// mblrAddTorus adds a torus centered at (cx, cy, cz) whose hole axis is 'x', 'y', or 'z'.
func mblrAddTorus(m *mblrMesh, cx, cy, cz, majorR, minorR float64, axis byte, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			var px, py, pz, nx, ny, nz float64
			switch axis {
			case 'x':
				px = cx + minorR*sp
				py = cy + rr*ct
				pz = cz + rr*st
				nx = sp
				ny = cp * ct
				nz = cp * st
			case 'y':
				px = cx + rr*ct
				py = cy + minorR*sp
				pz = cz + rr*st
				nx = cp * ct
				ny = sp
				nz = cp * st
			default: // 'z'
				px = cx + rr*ct
				py = cy + rr*st
				pz = cz + minorR*sp
				nx = cp * ct
				ny = cp * st
				nz = sp
			}
			m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			m.addTri(a, c, d)
			m.addTri(a, d, b)
		}
	}
}

// mblrAddPipeSegment adds a capped cylinder connecting arbitrary 3D points a and b.
func mblrAddPipeSegment(m *mblrMesh, a, b [3]float64, r float64, segs int) {
	dir := mblrSub(b, a)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-6 || r <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	w := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.9 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := mblrNorm(mblrCross(up, w))
	vAxis := mblrCross(w, uAxis)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := uAxis[0]*ca + vAxis[0]*sa
		ny := uAxis[1]*ca + vAxis[1]*sa
		nz := uAxis[2]*ca + vAxis[2]*sa
		m.addVertex(a[0]+r*nx, a[1]+r*ny, a[2]+r*nz, nx, ny, nz, u, 0)
		m.addVertex(b[0]+r*nx, b[1]+r*ny, b[2]+r*nz, nx, ny, nz, u, length)
	}
	for i := 0; i < segs; i++ {
		v0 := base + uint32(i*2)
		v1 := v0 + 1
		v2 := v0 + 2
		v3 := v0 + 3
		m.addTri(v0, v2, v3)
		m.addTri(v0, v3, v1)
	}
}

// mblrAddValveWheel adds a red cast-iron spoked valve handwheel with a brass stem hub.
func mblrAddValveWheel(b *mblrBuckets, cx, cy, cz, radius float64, axis byte) {
	minor := radius * 0.16
	mblrAddTorus(b.valve, cx, cy, cz, radius, minor, axis, 16, 8)
	spokeR := radius * 0.10
	hubR := radius * 0.24
	hubLen := radius * 0.36
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		var pA, pB [3]float64
		switch axis {
		case 'x':
			pA = [3]float64{cx, cy, cz}
			pB = [3]float64{cx, cy + radius*ca, cz + radius*sa}
		case 'y':
			pA = [3]float64{cx, cy, cz}
			pB = [3]float64{cx + radius*ca, cy, cz + radius*sa}
		default:
			pA = [3]float64{cx, cy, cz}
			pB = [3]float64{cx + radius*ca, cy + radius*sa, cz}
		}
		mblrAddPipeSegment(b.valve, pA, pB, spokeR, 6)
	}
	switch axis {
	case 'x':
		mblrAddCylinderX(b.brass, cx-hubLen, cx+hubLen*0.5, cy, cz, hubR, hubR*0.85, 10, true, true)
	case 'y':
		mblrAddCylinderY(b.brass, cx, cy-hubLen, cy+hubLen*0.5, cz, hubR, hubR*0.85, 10, true, true)
	default:
		mblrAddCylinderZ(b.brass, cx, cy, cz-hubLen, cz+hubLen*0.5, hubR, hubR*0.85, 10, true, true)
	}
}

// mblrAddGauge adds a brass pressure dial gauge facing +Z (facing='z') or +X (facing='x').
func mblrAddGauge(b *mblrBuckets, cx, cy, cz, radius float64, facing byte, needleAngle float64) {
	depth := radius * 0.55
	stemLen := radius * 1.15
	stemR := radius * 0.16
	if facing == 'x' {
		mblrAddCylinderX(b.brass, cx-depth*0.5, cx+depth*0.5, cy, cz, radius, radius, 16, true, true)
		mblrAddTorus(b.brass, cx+depth*0.5, cy, cz, radius*0.96, radius*0.11, 'x', 16, 6)
		mblrAddCylinderX(b.glass, cx+depth*0.42, cx+depth*0.54, cy, cz, radius*0.84, radius*0.84, 16, false, true)
		// Red indicator needle
		nx := cx + depth*0.58
		p0 := [3]float64{nx, cy, cz}
		p1 := [3]float64{nx, cy + math.Sin(needleAngle)*radius*0.66, cz + math.Cos(needleAngle)*radius*0.66}
		mblrAddPipeSegment(b.valve, p0, p1, radius*0.045, 5)
		// Brass stem below
		mblrAddCylinderY(b.brass, cx, cy-radius-stemLen, cy-radius*0.85, cz, stemR, stemR, 8, true, true)
		return
	}
	// Default facing +Z
	mblrAddCylinderZ(b.brass, cx, cy, cz-depth*0.5, cz+depth*0.5, radius, radius, 16, true, true)
	mblrAddTorus(b.brass, cx, cy, cz+depth*0.5, radius*0.96, radius*0.11, 'z', 16, 6)
	mblrAddCylinderZ(b.glass, cx, cy, cz+depth*0.42, cz+depth*0.54, radius*0.84, radius*0.84, 16, false, true)
	nz := cz + depth*0.58
	p0 := [3]float64{cx, cy, nz}
	p1 := [3]float64{cx + math.Cos(needleAngle)*radius*0.66, cy + math.Sin(needleAngle)*radius*0.66, nz}
	mblrAddPipeSegment(b.valve, p0, p1, radius*0.045, 5)
	mblrAddCylinderY(b.brass, cx, cy-radius-stemLen, cy-radius*0.85, cz, stemR, stemR, 8, true, true)
}

func mblrAddRivetRingZ(m *mblrMesh, cx, cy, z, radius float64, count int, rivetR float64) {
	for i := 0; i < count; i++ {
		ang := float64(i) / float64(count) * 2 * math.Pi
		rx := cx + math.Cos(ang)*radius
		ry := cy + math.Sin(ang)*radius
		mblrAddBox(m, rx, ry, z, rivetR*1.6, rivetR*1.6, rivetR*1.4)
	}
}

func mblrAddRivetRingY(m *mblrMesh, cx, y, cz, radius float64, count int, rivetR float64) {
	for i := 0; i < count; i++ {
		ang := float64(i) / float64(count) * 2 * math.Pi
		rx := cx + math.Cos(ang)*radius
		rz := cz + math.Sin(ang)*radius
		mblrAddBox(m, rx, y, rz, rivetR*1.6, rivetR*1.4, rivetR*1.6)
	}
}

// mblrAddIndustrialUnit builds one horizontal fire-tube steam boiler centered at xOffset.
func mblrAddIndustrialUnit(b *mblrBuckets, rng *mblrRNG, xOffset float64, pipes, glow, gauges bool, includeStack bool) {
	drumR := 0.88
	drumY := 1.24
	zBack, zFront := -1.35, 1.35

	// Twin concrete support saddles grounded at y=0.
	for _, zs := range []float64{-0.82, 0.82} {
		mblrAddBox(b.support, xOffset, 0.08, zs, 1.72, 0.16, 0.44)
		mblrAddTaperedBox(b.support, xOffset, 0.16, 0.72, zs, 1.56, 0.36, 1.34, 0.30)
		// Cradle shoulders embracing lower curve of drum.
		mblrAddBox(b.support, xOffset-0.62, 0.86, zs, 0.24, 0.32, 0.28)
		mblrAddBox(b.support, xOffset+0.62, 0.86, zs, 0.24, 0.32, 0.28)
	}

	// Main horizontal pressure drum + dished end caps.
	mblrAddCylinderZ(b.drum, xOffset, drumY, zBack, zFront, drumR, drumR, 28, false, false)
	mblrAddDomeZ(b.drum, xOffset, drumY, zBack, drumR, 0.30, 28, 6, -1)
	mblrAddDomeZ(b.drum, xOffset, drumY, zFront, drumR, 0.22, 28, 6, 1)

	// Circumferential riveted belly bands.
	for _, zb := range []float64{-1.12, -0.38, 0.38, 1.12} {
		mblrAddCylinderZ(b.darkIron, xOffset, drumY, zb-0.055, zb+0.055, drumR+0.025, drumR+0.025, 28, true, true)
		mblrAddRivetRingZ(b.darkIron, xOffset, drumY, zb, drumR+0.032, 18, 0.022)
	}

	// Front bolted smokebox collar and circular fire-door assembly.
	smokeZ := zFront + 0.14
	mblrAddCylinderZ(b.darkIron, xOffset, drumY, zFront-0.06, smokeZ+0.14, drumR*0.86, drumR*0.82, 24, true, true)
	mblrAddRivetRingZ(b.brass, xOffset, drumY, smokeZ+0.13, drumR*0.76, 16, 0.020)

	// Circular fire-door upper-center with hinges and latch.
	doorY := drumY + 0.08
	doorZ := smokeZ + 0.16
	mblrAddCylinderZ(b.darkIron, xOffset, doorY, doorZ, doorZ+0.09, 0.38, 0.35, 20, true, true)
	mblrAddTorus(b.darkIron, xOffset, doorY, doorZ+0.07, 0.34, 0.035, 'z', 20, 6)
	// Hinges on left, brass latch handle on right.
	mblrAddBox(b.darkIron, xOffset-0.38, doorY+0.14, doorZ+0.04, 0.14, 0.07, 0.08)
	mblrAddBox(b.darkIron, xOffset-0.38, doorY-0.14, doorZ+0.04, 0.14, 0.07, 0.08)
	mblrAddBox(b.brass, xOffset+0.39, doorY, doorZ+0.06, 0.12, 0.05, 0.07)
	mblrAddCylinderY(b.valve, xOffset+0.45, doorY-0.12, doorY+0.12, doorZ+0.08, 0.024, 0.024, 8, true, true)

	// Firebox grate slit and optional glowing embers.
	grateY := drumY - 0.34
	mblrAddBox(b.darkIron, xOffset, grateY, doorZ+0.02, 0.56, 0.24, 0.07)
	for i := -2; i <= 2; i++ {
		mblrAddBox(b.darkIron, xOffset+float64(i)*0.095, grateY, doorZ+0.06, 0.028, 0.20, 0.03)
	}
	if glow {
		mblrAddBox(b.ember, xOffset, grateY, doorZ+0.038, 0.48, 0.17, 0.025)
		// Subtle glow slit on main circular fire-door draft vent.
		mblrAddBox(b.ember, xOffset, doorY-0.06, doorZ+0.095, 0.24, 0.045, 0.015)
	}

	// Top cylindrical steam dome with bolted flange cap.
	domeZ := -0.15
	domeBaseY := drumY + drumR - 0.08
	domeTopY := domeBaseY + 0.58
	mblrAddCylinderY(b.drum, xOffset, domeBaseY, domeTopY, domeZ, 0.34, 0.32, 20, false, true)
	mblrAddCylinderY(b.darkIron, xOffset, domeTopY-0.04, domeTopY+0.04, domeZ, 0.39, 0.39, 20, true, true)
	mblrAddRivetRingY(b.brass, xOffset, domeTopY+0.045, domeZ, 0.35, 12, 0.018)
	mblrAddDomeY(b.drum, xOffset, domeTopY+0.04, domeZ, 0.32, 0.14, 20, 5)

	// Vertical exhaust flue stack rising from front smokebox.
	if includeStack {
		stackZ := zFront - 0.18
		stackY0 := drumY + drumR - 0.12
		stackY1 := stackY0 + 1.55 + rng.rangeFloat(-0.06, 0.08)
		mblrAddCylinderY(b.darkIron, xOffset, stackY0, stackY0+0.12, stackZ, 0.34, 0.30, 18, true, true)
		mblrAddCylinderY(b.pipe, xOffset, stackY0+0.10, stackY1, stackZ, 0.23, 0.21, 18, false, true)
		mblrAddCylinderY(b.darkIron, xOffset, stackY1-0.05, stackY1+0.03, stackZ, 0.28, 0.28, 18, true, true)
		// Flue rain-cap cone on 3 struts.
		capY := stackY1 + 0.16
		mblrAddCylinderY(b.darkIron, xOffset, capY, capY+0.12, stackZ, 0.32, 0.04, 16, true, true)
		for k := 0; k < 3; k++ {
			ang := float64(k) * 2 * math.Pi / 3
			px := xOffset + math.Cos(ang)*0.19
			pz := stackZ + math.Sin(ang)*0.19
			mblrAddCylinderY(b.darkIron, px, stackY1, capY+0.02, pz, 0.015, 0.015, 6, false, false)
		}
	}

	// Brass pressure dial gauges.
	if gauges {
		mblrAddGauge(b, xOffset+0.52, drumY+0.52, smokeZ+0.16, 0.14, 'z', rng.rangeFloat(0.4, 2.4))
		mblrAddGauge(b, xOffset-0.52, drumY+0.52, smokeZ+0.16, 0.11, 'z', rng.rangeFloat(0.8, 2.7))
	}

	// Steam outlet pipe manifold and red handwheel valves.
	if pipes {
		riserTop := domeTopY + 0.56
		mblrAddCylinderY(b.pipe, xOffset, domeTopY+0.12, riserTop, domeZ, 0.09, 0.09, 12, false, true)
		mblrAddCylinderY(b.darkIron, xOffset, domeTopY+0.26, domeTopY+0.32, domeZ, 0.14, 0.14, 12, true, true)
		// Side horizontal header + drop pipe on +X flank.
		sideX := xOffset + drumR + 0.28
		mblrAddCylinderX(b.pipe, xOffset, sideX, riserTop-0.04, domeZ, 0.085, 0.085, 12, true, true)
		mblrAddCylinderY(b.pipe, sideX, 0.22, riserTop, domeZ, 0.085, 0.085, 12, true, true)
		mblrAddCylinderZ(b.pipe, sideX, 0.26, zBack+0.25, domeZ+0.15, 0.075, 0.075, 12, true, true)
		// Flanged collars on drop pipe.
		for _, fy := range []float64{0.75, 1.55, 2.25} {
			mblrAddCylinderY(b.brass, sideX, fy-0.03, fy+0.03, domeZ, 0.125, 0.125, 12, true, true)
		}
		// Red spoked handwheel valves.
		mblrAddValveWheel(b, sideX+0.16, 1.32, domeZ, 0.18, 'x')
		mblrAddValveWheel(b, xOffset, domeTopY+0.30, domeZ+0.22, 0.16, 'z')
	}
}

func mblrBuildIndustrial(b *mblrBuckets, rng *mblrRNG, opts mblrOptions) {
	mblrAddIndustrialUnit(b, rng, 0, opts.Pipes, opts.Glow, opts.Gauges, true)
}

func mblrBuildBasement(b *mblrBuckets, rng *mblrRNG, opts mblrOptions) {
	// Heavy cast-iron base plinth on y=0 with ash drawer.
	mblrAddBox(b.support, 0, 0.09, 0, 1.38, 0.18, 1.34)
	mblrAddBox(b.darkIron, 0, 0.24, 0, 1.24, 0.14, 1.20)
	// Ash pit drawer front + handle.
	mblrAddBox(b.darkIron, 0, 0.24, 0.62, 0.56, 0.12, 0.06)
	mblrAddBox(b.brass, 0, 0.24, 0.67, 0.20, 0.035, 0.04)

	// Stacked sectional ribbed cast-iron vertical boiler body.
	bodyY0 := 0.31
	sections := 6
	secH := 0.28
	for i := 0; i < sections; i++ {
		sy0 := bodyY0 + float64(i)*secH
		sy1 := sy0 + secH - 0.03
		r := 0.54 + rng.rangeFloat(-0.008, 0.008)
		mblrAddCylinderY(b.drum, 0, sy0, sy1, 0, r, r, 12, true, true)
		// Cast-iron cooling/reinforcing rib ring between sections.
		mblrAddCylinderY(b.darkIron, 0, sy1-0.01, sy1+0.035, 0, r+0.045, r+0.045, 12, true, true)
	}
	bodyTop := bodyY0 + float64(sections)*secH

	// Vertical tie-rods holding sectional cast-iron rings.
	for k := 0; k < 4; k++ {
		ang := math.Pi*0.25 + float64(k)*math.Pi*0.5
		tx := math.Cos(ang) * 0.57
		tz := math.Sin(ang) * 0.57
		mblrAddCylinderY(b.darkIron, tx, 0.26, bodyTop+0.06, tz, 0.022, 0.022, 8, true, true)
	}

	// Front furnace door frame with horizontal grate bars and glowing ember slit.
	doorY := 0.88
	doorZ := 0.55
	mblrAddBox(b.darkIron, 0, doorY, doorZ, 0.56, 0.50, 0.10)
	mblrAddBox(b.darkIron, 0, doorY+0.27, doorZ+0.01, 0.46, 0.08, 0.10)
	// Horizontal iron grate bars across firebox opening.
	for i := -2; i <= 2; i++ {
		mblrAddBox(b.darkIron, 0, doorY+float64(i)*0.07, doorZ+0.065, 0.42, 0.022, 0.03)
	}
	// Heavy latch handle on right side of door.
	mblrAddBox(b.brass, 0.30, doorY, doorZ+0.05, 0.08, 0.045, 0.06)
	if opts.Glow {
		mblrAddBox(b.ember, 0, doorY, doorZ+0.045, 0.40, 0.34, 0.025)
	}

	// Upper cast-iron hood tapering into a slightly crooked vertical flue pipe.
	hoodTop := bodyTop + 0.36
	mblrAddCylinderY(b.drum, 0, bodyTop, hoodTop, 0, 0.54, 0.24, 14, true, true)
	flueMid := [3]float64{0.04, hoodTop + 0.62, -0.04}
	flueTop := [3]float64{0.10, hoodTop + 1.35, -0.08}
	mblrAddPipeSegment(b.pipe, [3]float64{0, hoodTop - 0.04, 0}, flueMid, 0.15, 14)
	mblrAddPipeSegment(b.pipe, flueMid, flueTop, 0.145, 14)
	// Flue damper collar + brass damper handle.
	mblrAddCylinderY(b.darkIron, 0.03, hoodTop+0.42, hoodTop+0.49, -0.03, 0.18, 0.18, 12, true, true)
	mblrAddCylinderX(b.brass, 0.18, 0.36, hoodTop+0.45, -0.03, 0.018, 0.018, 8, true, true)

	// Side-mounted cylindrical expansion tank on iron brackets.
	tankX := -0.96
	tankY := 1.65
	mblrAddCylinderZ(b.drum, tankX, tankY, -0.42, 0.42, 0.24, 0.24, 16, false, false)
	mblrAddDomeZ(b.drum, tankX, tankY, -0.42, 0.24, 0.09, 16, 4, -1)
	mblrAddDomeZ(b.drum, tankX, tankY, 0.42, 0.24, 0.09, 16, 4, 1)
	// Iron support straps & arm connecting expansion tank to boiler.
	for _, zs := range []float64{-0.22, 0.22} {
		mblrAddCylinderZ(b.darkIron, tankX, tankY, zs-0.025, zs+0.025, 0.255, 0.255, 16, true, true)
		mblrAddBox(b.darkIron, -0.72, tankY-0.18, zs, 0.56, 0.05, 0.06)
	}
	mblrAddPipeSegment(b.pipe, [3]float64{tankX, tankY - 0.24, 0}, [3]float64{-0.52, tankY - 0.44, 0}, 0.045, 10)

	// Front brass temperature/pressure gauge.
	if opts.Gauges {
		mblrAddGauge(b, 0.28, bodyTop-0.16, 0.59, 0.12, 'z', rng.rangeFloat(0.5, 2.5))
		// Small sight-glass tube beside gauge.
		mblrAddCylinderY(b.glass, -0.26, bodyTop-0.44, bodyTop-0.06, 0.57, 0.028, 0.028, 10, true, true)
		mblrAddCylinderY(b.brass, -0.26, bodyTop-0.48, bodyTop-0.42, 0.57, 0.045, 0.045, 10, true, true)
		mblrAddCylinderY(b.brass, -0.26, bodyTop-0.08, bodyTop-0.02, 0.57, 0.045, 0.045, 10, true, true)
	}

	// Rusty insulated supply/return steam pipes & red handwheel valves.
	if opts.Pipes {
		mblrAddCylinderY(b.pipe, 0.78, 0.22, hoodTop+0.55, 0.08, 0.075, 0.075, 12, true, true)
		mblrAddCylinderX(b.pipe, 0.34, 0.78, hoodTop+0.48, 0.08, 0.07, 0.07, 12, true, true)
		mblrAddCylinderX(b.pipe, 0.52, 0.78, 0.48, 0.08, 0.065, 0.065, 12, true, true)
		mblrAddCylinderY(b.pipe, 0.78, 0.22, 1.52, -0.26, 0.06, 0.06, 12, true, true)
		mblrAddCylinderX(b.pipe, 0.50, 0.78, 1.48, -0.26, 0.055, 0.055, 12, true, true)
		// Insulated pipe joint collars.
		for _, fy := range []float64{0.68, 1.24, 1.80} {
			mblrAddCylinderY(b.darkIron, 0.78, fy-0.03, fy+0.03, 0.08, 0.10, 0.10, 12, true, true)
		}
		mblrAddValveWheel(b, 0.94, 1.18, 0.08, 0.16, 'x')
		mblrAddValveWheel(b, 0.78, 1.48, -0.40, 0.13, 'z')
	}
}

func mblrBuildSteampunk(b *mblrBuckets, rng *mblrRNG, opts mblrOptions) {
	// Ornate stepped octagonal pedestal base on y=0.
	mblrAddCylinderY(b.support, 0, 0, 0.14, 0, 1.05, 0.98, 8, true, true)
	mblrAddCylinderY(b.darkIron, 0, 0.14, 0.26, 0, 0.92, 0.86, 8, true, true)
	mblrAddRivetRingY(b.brass, 0, 0.20, 0, 0.90, 16, 0.022)

	// Main polished copper vertical pressure drum.
	drumY0 := 0.26
	drumY1 := 2.18
	drumR := 0.72
	mblrAddCylinderY(b.drum, 0, drumY0, drumY1, 0, drumR, drumR, 28, false, false)
	mblrAddDomeY(b.drum, 0, drumY1, 0, drumR, 0.36, 28, 7)

	// Heavy brass compression bands + prominent brass rivet rings.
	for _, yb := range []float64{0.42, 1.02, 1.62, 2.14} {
		mblrAddCylinderY(b.brass, 0, yb-0.055, yb+0.055, 0, drumR+0.028, drumR+0.028, 28, true, true)
		mblrAddRivetRingY(b.brass, 0, yb, 0, drumR+0.04, 20, 0.022)
	}

	// Ornate front brass firebox portal with lattice grate.
	doorY := 0.74
	doorZ := drumR + 0.02
	mblrAddBox(b.brass, 0, doorY, doorZ, 0.56, 0.48, 0.10)
	mblrAddCylinderZ(b.brass, 0, doorY+0.24, doorZ-0.05, doorZ+0.05, 0.28, 0.28, 16, true, true)
	mblrAddBox(b.darkIron, 0, doorY, doorZ+0.04, 0.44, 0.38, 0.04)
	for i := -2; i <= 2; i++ {
		mblrAddBox(b.brass, float64(i)*0.085, doorY, doorZ+0.068, 0.024, 0.36, 0.022)
	}
	if opts.Glow {
		mblrAddBox(b.ember, 0, doorY, doorZ+0.052, 0.40, 0.34, 0.02)
	}

	// Vertical brass-capped glass water-level sight-tube on front-right.
	stX, stZ := 0.56, 0.56
	mblrAddCylinderY(b.glass, stX, 1.10, 1.98, stZ, 0.055, 0.055, 14, true, true)
	mblrAddCylinderY(b.brass, stX, 1.02, 1.12, stZ, 0.085, 0.085, 14, true, true)
	mblrAddCylinderY(b.brass, stX, 1.96, 2.06, stZ, 0.085, 0.085, 14, true, true)
	mblrAddPipeSegment(b.brass, [3]float64{stX, 1.07, stZ}, [3]float64{0.44, 1.07, 0.44}, 0.04, 8)
	mblrAddPipeSegment(b.brass, [3]float64{stX, 2.01, stZ}, [3]float64{0.44, 2.01, 0.44}, 0.04, 8)

	// Top brass safety whistle + domed pressure crown.
	crownY := drumY1 + 0.34
	mblrAddCylinderY(b.brass, 0, crownY-0.04, crownY+0.12, 0, 0.22, 0.18, 18, true, true)
	// Brass safety whistle offset to +X.
	mblrAddCylinderY(b.brass, 0.26, crownY-0.06, crownY+0.44, 0.05, 0.055, 0.065, 14, true, true)
	mblrAddDomeY(b.brass, 0.26, crownY+0.44, 0.05, 0.065, 0.06, 14, 4)
	// Ornate rear exhaust chimney with flared brass crown.
	chimZ := -0.46
	mblrAddCylinderY(b.pipe, 0, drumY1-0.04, drumY1+1.25, chimZ, 0.18, 0.15, 18, false, true)
	mblrAddCylinderY(b.brass, 0, drumY1+1.16, drumY1+1.32, chimZ, 0.17, 0.25, 18, true, true)

	// Twin ornate brass pressure dials on front-left and upper-center.
	if opts.Gauges {
		mblrAddGauge(b, -0.34, 1.72, drumR+0.14, 0.16, 'z', rng.rangeFloat(0.4, 2.6))
		mblrAddGauge(b, 0.14, 1.92, drumR+0.14, 0.13, 'z', rng.rangeFloat(0.6, 2.4))
	}

	// Copper piping manifold wrapping drum with brass flanges and red handwheels.
	if opts.Pipes {
		mblrAddCylinderY(b.pipe, -0.92, 0.32, 2.28, 0.0, 0.08, 0.08, 12, true, true)
		mblrAddCylinderX(b.pipe, -0.92, -0.18, 2.26, 0.0, 0.075, 0.075, 12, true, true)
		mblrAddCylinderX(b.pipe, -0.92, -0.68, 0.56, 0.0, 0.07, 0.07, 12, true, true)
		mblrAddCylinderY(b.pipe, 0.92, 0.32, 1.88, -0.10, 0.07, 0.07, 12, true, true)
		mblrAddCylinderX(b.pipe, 0.68, 0.92, 1.84, -0.10, 0.065, 0.065, 12, true, true)
		for _, fy := range []float64{0.82, 1.48, 2.04} {
			mblrAddCylinderY(b.brass, -0.92, fy-0.03, fy+0.03, 0.0, 0.115, 0.115, 12, true, true)
		}
		mblrAddValveWheel(b, -0.92, 1.24, 0.16, 0.18, 'z')
		mblrAddValveWheel(b, 1.06, 1.36, -0.10, 0.16, 'x')
	}
}

func mblrBuildMarine(b *mblrBuckets, rng *mblrRNG, opts mblrOptions) {
	// Heavy welded steel marine bedplate & chock cradles on y=0.
	mblrAddBox(b.support, 0, 0.08, 0, 2.50, 0.16, 2.15)
	for _, zs := range []float64{-0.76, 0.76} {
		mblrAddTaperedBox(b.darkIron, 0, 0.16, 0.64, zs, 2.24, 0.30, 1.96, 0.24)
		// Side gusset brackets.
		mblrAddBox(b.darkIron, -1.04, 0.54, zs, 0.20, 0.48, 0.22)
		mblrAddBox(b.darkIron, 1.04, 0.54, zs, 0.20, 0.48, 0.22)
	}

	// Wide, stubby horizontal Scotch marine boiler shell.
	shellR := 1.18
	shellY := 1.56
	zBack, zFront := -1.02, 1.02
	mblrAddCylinderZ(b.drum, 0, shellY, zBack, zFront, shellR, shellR, 32, true, true)
	// Heavy circumferential riveted stiffener rings.
	for _, zb := range []float64{-0.96, -0.32, 0.32, 0.96} {
		mblrAddCylinderZ(b.darkIron, 0, shellY, zb-0.055, zb+0.055, shellR+0.035, shellR+0.035, 32, true, true)
		mblrAddRivetRingZ(b.darkIron, 0, shellY, zb, shellR+0.042, 24, 0.024)
	}

	// Triple circular furnace doors across the front face (Scotch marine signature).
	furnaces := [][2]float64{
		{-0.52, shellY - 0.34},
		{0.52, shellY - 0.34},
		{0.0, shellY + 0.18},
	}
	for _, f := range furnaces {
		fx, fy := f[0], f[1]
		mblrAddCylinderZ(b.darkIron, fx, fy, zFront, zFront+0.12, 0.31, 0.29, 18, true, true)
		mblrAddTorus(b.darkIron, fx, fy, zFront+0.11, 0.28, 0.032, 'z', 18, 6)
		mblrAddBox(b.brass, fx+0.30, fy, zFront+0.09, 0.08, 0.045, 0.06)
		// Grate bars across door slit.
		for k := -1; k <= 1; k++ {
			mblrAddBox(b.darkIron, fx+float64(k)*0.08, fy, zFront+0.135, 0.022, 0.18, 0.02)
		}
		if opts.Glow {
			mblrAddBox(b.ember, fx, fy, zFront+0.122, 0.28, 0.14, 0.018)
		}
	}

	// Front rectangular uptake/smokebox hood tapering into twin-flanged ship funnel stack.
	hoodY0 := shellY + 0.62
	hoodY1 := shellY + shellR + 0.32
	mblrAddTaperedBox(b.darkIron, 0, hoodY0, hoodY1, zFront+0.02, 1.44, 0.44, 0.92, 0.40)
	mblrAddCylinderY(b.pipe, 0, hoodY1-0.04, hoodY1+1.15, zFront+0.02, 0.34, 0.32, 20, false, true)
	mblrAddCylinderY(b.darkIron, 0, hoodY1+0.42, hoodY1+0.49, zFront+0.02, 0.40, 0.40, 20, true, true)
	mblrAddCylinderY(b.darkIron, 0, hoodY1+1.10, hoodY1+1.17, zFront+0.02, 0.40, 0.40, 20, true, true)

	// Overhead steel catwalk platform and handrails along the upper right flank.
	catX := shellR + 0.34
	catY := shellY + 0.72
	mblrAddBox(b.darkIron, catX, catY, 0, 0.56, 0.06, 2.20)
	// Support struts from bedplate to catwalk.
	for _, zPost := range []float64{-0.96, 0.96} {
		mblrAddCylinderY(b.darkIron, catX+0.22, 0.16, catY+0.88, zPost, 0.032, 0.032, 8, true, true)
		mblrAddPipeSegment(b.darkIron, [3]float64{shellR * 0.85, shellY, zPost}, [3]float64{catX + 0.20, catY, zPost}, 0.032, 8)
	}
	// Handrail bars.
	mblrAddCylinderZ(b.darkIron, catX+0.22, catY+0.86, -0.98, 0.98, 0.025, 0.025, 8, true, true)
	mblrAddCylinderZ(b.darkIron, catX+0.22, catY+0.44, -0.98, 0.98, 0.020, 0.020, 8, true, true)

	// Cluster of 3 brass marine pressure gauges.
	if opts.Gauges {
		for i, gx := range []float64{-0.42, 0.0, 0.42} {
			mblrAddGauge(b, gx, shellY+0.62, zFront+0.16, 0.115, 'z', rng.rangeFloat(0.4, 2.5)+float64(i)*0.2)
		}
	}

	// Overhead catwalk steam supply pipes and red marine valve wheels.
	if opts.Pipes {
		pipeY := shellY + shellR + 0.28
		mblrAddCylinderY(b.pipe, 0, shellY+shellR-0.08, pipeY, -0.25, 0.13, 0.13, 14, false, true)
		mblrAddCylinderX(b.pipe, -shellR-0.18, catX+0.12, pipeY-0.04, -0.25, 0.11, 0.11, 14, true, true)
		mblrAddCylinderY(b.pipe, -shellR-0.14, 0.16, pipeY, -0.25, 0.10, 0.10, 14, true, true)
		mblrAddCylinderY(b.pipe, catX-0.08, catY+0.03, pipeY, -0.25, 0.09, 0.09, 12, true, true)
		mblrAddValveWheel(b, catX+0.10, catY+0.48, -0.25, 0.19, 'x')
		mblrAddValveWheel(b, -shellR-0.28, 1.32, -0.25, 0.19, 'x')
	}
}

func mblrBuildTank(b *mblrBuckets, rng *mblrRNG, opts mblrOptions) {
	// Circular steel drip pan on y=0 with 3 stubby leveling feet.
	mblrAddCylinderY(b.support, 0, 0, 0.05, 0, 0.56, 0.56, 24, true, true)
	mblrAddTorus(b.darkIron, 0, 0.06, 0, 0.55, 0.025, 'y', 24, 6)
	for k := 0; k < 3; k++ {
		ang := float64(k) * 2 * math.Pi / 3
		mblrAddCylinderY(b.darkIron, math.Cos(ang)*0.34, 0.04, 0.14, math.Sin(ang)*0.34, 0.045, 0.045, 10, true, true)
	}

	// Tall vertical commercial galvanized hot-water heater tank.
	tankR := 0.44
	tankY0 := 0.12
	tankY1 := 2.02
	mblrAddCylinderY(b.drum, 0, tankY0, tankY1, 0, tankR, tankR, 28, true, false)
	mblrAddDomeY(b.drum, 0, tankY1, 0, tankR, 0.16, 28, 6)
	// Rolled steel seam bands.
	for _, yb := range []float64{0.24, 1.12, 1.98} {
		mblrAddCylinderY(b.darkIron, 0, yb-0.02, yb+0.02, 0, tankR+0.012, tankR+0.012, 28, true, true)
	}

	// Lower burner access panel + pilot-light sight slit.
	mblrAddBox(b.darkIron, 0, 0.42, tankR+0.01, 0.30, 0.34, 0.04)
	if opts.Glow {
		mblrAddBox(b.ember, 0, 0.36, tankR+0.032, 0.12, 0.05, 0.014)
	}

	// Top central draft hood and galvanized vent flue.
	hoodY := tankY1 + 0.16
	mblrAddCylinderY(b.darkIron, 0, hoodY, hoodY+0.14, 0, 0.22, 0.12, 16, true, true)
	mblrAddCylinderY(b.pipe, 0, hoodY+0.12, hoodY+0.88, 0, 0.11, 0.105, 16, false, true)

	// Side brass T&P relief valve + vertical copper discharge pipe.
	mblrAddCylinderX(b.brass, tankR-0.02, tankR+0.14, 1.72, 0, 0.035, 0.035, 10, true, true)
	mblrAddCylinderY(b.brass, tankR+0.12, 0.16, 1.72, 0, 0.024, 0.024, 10, true, true)

	// Front thermostat control box + brass bezel dial.
	if opts.Gauges {
		mblrAddBox(b.darkIron, 0, 0.78, tankR+0.04, 0.22, 0.24, 0.09)
		mblrAddGauge(b, 0, 0.80, tankR+0.09, 0.085, 'z', rng.rangeFloat(0.5, 2.4))
	}

	// Twin copper cold-inlet and hot-outlet pipes rising from top dome with red shutoff valves.
	if opts.Pipes {
		for _, sx := range []float64{-0.22, 0.22} {
			mblrAddCylinderY(b.brass, sx, tankY1+0.08, tankY1+0.68, 0.06, 0.032, 0.032, 10, false, true)
			mblrAddCylinderY(b.brass, sx, tankY1+0.26, tankY1+0.32, 0.06, 0.052, 0.052, 10, true, true)
			mblrAddCylinderZ(b.pipe, sx, tankY1+0.66, -0.44, 0.08, 0.030, 0.030, 10, true, true)
		}
		mblrAddValveWheel(b, -0.22, tankY1+0.48, 0.16, 0.11, 'z')
		mblrAddValveWheel(b, 0.22, tankY1+0.48, 0.16, 0.11, 'z')
	}
}

func mblrBuildDual(b *mblrBuckets, rng *mblrRNG, opts mblrOptions) {
	offset := 1.28
	// Two paired industrial boilers side-by-side.
	mblrAddIndustrialUnit(b, rng, -offset, false, opts.Glow, opts.Gauges, true)
	mblrAddIndustrialUnit(b, rng, offset, false, opts.Glow, opts.Gauges, true)

	// Shared overhead steam header manifold bridging both steam domes.
	domeZ := -0.15
	headerY := 2.96
	for _, xOff := range []float64{-offset, offset} {
		mblrAddCylinderY(b.pipe, xOff, 2.56, headerY, domeZ, 0.10, 0.10, 14, false, true)
		mblrAddCylinderY(b.darkIron, xOff, 2.72, 2.78, domeZ, 0.15, 0.15, 14, true, true)
	}
	// Cross-connecting main overhead header beam pipe.
	mblrAddCylinderX(b.pipe, -offset-0.14, offset+0.14, headerY, domeZ, 0.125, 0.125, 16, true, true)
	// Central flanged T-junction & main riser.
	mblrAddCylinderY(b.darkIron, 0, headerY-0.16, headerY+0.16, domeZ, 0.17, 0.17, 16, true, true)
	mblrAddCylinderY(b.pipe, 0, headerY+0.12, headerY+0.66, domeZ, 0.12, 0.12, 14, false, true)
	mblrAddCylinderY(b.brass, 0, headerY+0.40, headerY+0.46, domeZ, 0.17, 0.17, 14, true, true)

	if opts.Gauges {
		mblrAddGauge(b, 0, headerY+0.24, domeZ+0.18, 0.14, 'z', rng.rangeFloat(0.6, 2.3))
	}

	if opts.Pipes {
		// Outer condensate return lines + red handwheels on both units and central header.
		for _, sign := range []float64{-1, 1} {
			outerX := sign * (offset + 1.12)
			mblrAddCylinderX(b.pipe, sign*offset, outerX, headerY, domeZ, 0.085, 0.085, 12, true, true)
			mblrAddCylinderY(b.pipe, outerX, 0.18, headerY+0.04, domeZ, 0.085, 0.085, 12, true, true)
			mblrAddValveWheel(b, outerX+sign*0.16, 1.32, domeZ, 0.18, 'x')
		}
		mblrAddValveWheel(b, 0, headerY, domeZ+0.26, 0.21, 'z')
	}
}

type mblrMaterialSet struct {
	drum     scenemodel.Material
	support  scenemodel.Material
	brass    scenemodel.Material
	valve    scenemodel.Material
	pipe     scenemodel.Material
	darkIron scenemodel.Material
	glass    scenemodel.Material
	ember    scenemodel.Material
}

func mblrBuildMaterials(finish string) mblrMaterialSet {
	drumColor := math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.26, W: 1.0}
	drumRough := float32(0.46)
	drumMetal := float32(0.80)
	pipeColor := math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.40, W: 1.0}
	pipeRough := float32(0.68)
	pipeMetal := float32(0.35)

	switch finish {
	case "iron":
		drumColor = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0}
		drumRough = 0.52
		drumMetal = 0.82
		pipeColor = math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.33, W: 1.0}
		pipeRough = 0.56
		pipeMetal = 0.65
	case "rusted":
		drumColor = math3d.Vec4{X: 0.34, Y: 0.19, Z: 0.13, W: 1.0}
		drumRough = 0.78
		drumMetal = 0.42
		pipeColor = math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.20, W: 1.0}
		pipeRough = 0.82
		pipeMetal = 0.28
	case "copper":
		drumColor = math3d.Vec4{X: 0.74, Y: 0.41, Z: 0.24, W: 1.0}
		drumRough = 0.28
		drumMetal = 0.90
		pipeColor = math3d.Vec4{X: 0.68, Y: 0.38, Z: 0.22, W: 1.0}
		pipeRough = 0.32
		pipeMetal = 0.88
	case "green":
		drumColor = math3d.Vec4{X: 0.17, Y: 0.34, Z: 0.25, W: 1.0}
		drumRough = 0.40
		drumMetal = 0.58
		pipeColor = math3d.Vec4{X: 0.46, Y: 0.45, Z: 0.41, W: 1.0}
		pipeRough = 0.66
		pipeMetal = 0.32
	}

	return mblrMaterialSet{
		drum: scenemodel.Material{
			Name:      "boiler_drum",
			BaseColor: drumColor,
			Roughness: drumRough,
			Metallic:  drumMetal,
		},
		support: scenemodel.Material{
			Name:      "boiler_support",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.45, Z: 0.42, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.04,
		},
		brass: scenemodel.Material{
			Name:      "boiler_brass",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.24, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.92,
		},
		valve: scenemodel.Material{
			Name:      "boiler_valve",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.13, Z: 0.11, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.35,
		},
		pipe: scenemodel.Material{
			Name:        "boiler_pipe",
			DoubleSided: true,
			BaseColor:   pipeColor,
			Roughness:   pipeRough,
			Metallic:    pipeMetal,
		},
		darkIron: scenemodel.Material{
			Name:      "boiler_iron",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.78,
		},
		glass: scenemodel.Material{
			Name:      "boiler_glass",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.86, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.05,
			Emissive:  math3d.Vec3{X: 0.14, Y: 0.15, Z: 0.13},
		},
		ember: scenemodel.Material{
			Name:      "boiler_ember",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.36, Z: 0.08, W: 1.0},
			Roughness: 0.45,
			Metallic:  0.0,
			Emissive:  math3d.Vec3{X: 2.2, Y: 0.68, Z: 0.14},
		},
	}
}

func mblrApplyScaleAndGround(buckets *mblrBuckets, scale float64) ([3]float64, [3]float64) {
	minY := math.Inf(1)
	for _, m := range buckets.all() {
		for _, p := range m.positions {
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
	for _, m := range buckets.all() {
		for i := range m.positions {
			x := float64(m.positions[i].X) * scale
			y := (float64(m.positions[i].Y) - minY) * scale
			z := float64(m.positions[i].Z) * scale
			m.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			fx, fy, fz := float64(m.positions[i].X), float64(m.positions[i].Y), float64(m.positions[i].Z)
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
	return mblrCleanVec3(bMin), mblrCleanVec3(bMax)
}

func mblrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mblrBuild(opts mblrOptions) (*scenemodel.Built, mblrReport, error) {
	if opts.Finish == "" {
		opts.Finish = mblrDefaultFinish(opts.Preset)
	}
	buckets := mblrNewBuckets()
	rng := mblrNewRNG(opts.Seed)

	switch opts.Preset {
	case "industrial":
		mblrBuildIndustrial(buckets, rng, opts)
	case "basement":
		mblrBuildBasement(buckets, rng, opts)
	case "steampunk":
		mblrBuildSteampunk(buckets, rng, opts)
	case "marine":
		mblrBuildMarine(buckets, rng, opts)
	case "tank":
		mblrBuildTank(buckets, rng, opts)
	case "dual":
		mblrBuildDual(buckets, rng, opts)
	default:
		return nil, mblrReport{}, fmt.Errorf("gen mesh boiler: unsupported style %q", opts.Preset)
	}

	bMin, bMax := mblrApplyScaleAndGround(buckets, opts.Scale)
	mats := mblrBuildMaterials(opts.Finish)

	entries := []struct {
		mesh *mblrMesh
		mat  scenemodel.Material
	}{
		{buckets.drum, mats.drum},
		{buckets.support, mats.support},
		{buckets.brass, mats.brass},
		{buckets.valve, mats.valve},
		{buckets.pipe, mats.pipe},
		{buckets.darkIron, mats.darkIron},
		{buckets.glass, mats.glass},
		{buckets.ember, mats.ember},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	totalVerts := 0
	totalTris := 0
	for _, e := range entries {
		if len(e.mesh.positions) == 0 || len(e.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("boiler")
	if err := root.AddChild(node); err != nil {
		return nil, mblrReport{}, fmt.Errorf("gen mesh boiler: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"boiler": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "boiler",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mblrReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Pipes:     opts.Pipes,
		Glow:      opts.Glow,
		Gauges:    opts.Gauges,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mblrWriteGLB(outPath string, opts mblrOptions) (mblrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblrReport{}, errors.New("gen mesh boiler: output path is required")
	}
	built, rep, err := mblrBuild(opts)
	if err != nil {
		return mblrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblrReport{}, fmt.Errorf("gen mesh boiler: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblrReport{}, fmt.Errorf("gen mesh boiler: mkdir: %w", err)
	}
	if err := mblrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblrReport{}, fmt.Errorf("gen mesh boiler: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mblrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshboiler-*.tmp")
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
