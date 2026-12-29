package meshcon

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
	mcnvDefaultPreset = "straight"
	mcnvDefaultScale  = 1.0
	mcnvDefaultLength = 4.0
	mcnvDefaultWidth  = 1.0
	mcnvDefaultCrates = 2
	mcnvDefaultRails  = true
	mcnvDefaultColor  = "industrial"
	mcnvDefaultSeed   = int64(1)

	mcnvMinCrates = 0
	mcnvMaxCrates = 5
	mcnvBedHeight = 0.85
)

var MeshconveyorCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshconveyor",
	Summary: "Generate procedural industrial conveyor belt GLBs (straight, curve, incline, mining, scanner, scifi), parcel sorting conveyors (diverter, incline, curve), an airport baggage carousel, a powered roller conveyor and a sci-fi cargo belt",
	Define:  mcnvDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"diverter", "diverter"}, {"sort-incline", "incline"}, {"sort-curve", "curve"}},
	Command: mcnvsCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"carousel", "carousel"}, {"powered-roller", "factory"}, {"scifi-cargo", "scifi"}},
	Command: mbgblCommand,
})

type mcnvOptions struct {
	Preset string
	Scale  float64
	Length float64
	Width  float64
	Crates int
	Rails  bool
	Color  string
	Seed   int64
}

type mcnvReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Crates    int        `json:"crates"`
	Rails     bool       `json:"rails"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnvResult struct {
	clikit.Result
	mcnvReport
}

func mcnvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		length  float64
		width   float64
		crates  int
		rails   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcnvDefaultPreset, "conveyor `style`: straight, curve, incline, mining, scanner, or scifi")
	fs.Float64Var(&scale, "scale", mcnvDefaultScale, "uniform overall `scale` multiplier (> 0)")
	fs.Float64Var(&length, "length", mcnvDefaultLength, "conveyor `length` in meters (> 0)")
	fs.Float64Var(&width, "width", mcnvDefaultWidth, "belt `width` in meters (> 0)")
	fs.IntVar(&crates, "crates", mcnvDefaultCrates, "number of cargo `crates` riding on the belt (0..5)")
	fs.BoolVar(&rails, "rails", mcnvDefaultRails, "include side guide rails")
	fs.StringVar(&color, "color", mcnvDefaultColor, "finish `palette`: industrial, yellow, blue, rusted, or scifi")
	fs.Int64Var(&seed, "seed", mcnvDefaultSeed, "deterministic PRNG `seed` for cargo and detail placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh conveyor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh conveyor needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mcnvValidPreset(preset) {
			return clikit.Usagef("-style must be straight, curve, incline, mining, scanner, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if crates < mcnvMinCrates || crates > mcnvMaxCrates {
			return clikit.Usagef("-crates must be in [%d, %d], got %d", mcnvMinCrates, mcnvMaxCrates, crates)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if !mcnvValidColor(color) {
			return clikit.Usagef("-color must be industrial, yellow, blue, rusted, or scifi, got %q", color)
		}

		opts := mcnvOptions{
			Preset: preset,
			Scale:  scale,
			Length: length,
			Width:  width,
			Crates: crates,
			Rails:  rails,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mcnvWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnvResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshconveyor"},
			mcnvReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, length=%.2f, width=%.2f, scale=%.2f, crates=%d, rails=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Length, rep.Width, rep.Scale, rep.Crates, rep.Rails, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcnvValidPreset(preset string) bool {
	switch preset {
	case "straight", "curve", "incline", "mining", "scanner", "scifi":
		return true
	default:
		return false
	}
}

func mcnvValidColor(color string) bool {
	switch color {
	case "industrial", "yellow", "blue", "rusted", "scifi":
		return true
	default:
		return false
	}
}

type mcnvPalette struct {
	frameColor [3]float32
	frameRough float32
	frameMetal float32

	beltColor [3]float32
	beltRough float32
	beltMetal float32

	rollerColor [3]float32
	rollerRough float32
	rollerMetal float32

	trimColor    [3]float32
	trimRough    float32
	trimMetal    float32
	trimEmissive [3]float32

	motorColor [3]float32
	motorRough float32
	motorMetal float32

	cargoColor [3]float32
	cargoRough float32
	cargoMetal float32
}

func mcnvResolvePalette(preset, color string) mcnvPalette {
	p := mcnvPalette{
		frameColor:  [3]float32{0.28, 0.33, 0.38},
		frameRough:  0.48,
		frameMetal:  0.65,
		beltColor:   [3]float32{0.08, 0.085, 0.09},
		beltRough:   0.84,
		beltMetal:   0.04,
		rollerColor: [3]float32{0.72, 0.75, 0.78},
		rollerRough: 0.28,
		rollerMetal: 0.88,
		trimColor:   [3]float32{0.92, 0.72, 0.08},
		trimRough:   0.42,
		trimMetal:   0.25,
		motorColor:  [3]float32{0.18, 0.28, 0.36},
		motorRough:  0.46,
		motorMetal:  0.58,
		cargoColor:  [3]float32{0.64, 0.48, 0.30},
		cargoRough:  0.78,
		cargoMetal:  0.06,
	}

	switch color {
	case "yellow":
		p.frameColor = [3]float32{0.85, 0.64, 0.10}
		p.frameRough = 0.44
		p.frameMetal = 0.48
		p.trimColor = [3]float32{0.12, 0.12, 0.13}
		p.motorColor = [3]float32{0.20, 0.22, 0.24}
	case "blue":
		p.frameColor = [3]float32{0.16, 0.36, 0.62}
		p.frameRough = 0.42
		p.frameMetal = 0.55
		p.trimColor = [3]float32{0.94, 0.74, 0.10}
		p.motorColor = [3]float32{0.14, 0.22, 0.34}
	case "rusted":
		p.frameColor = [3]float32{0.44, 0.24, 0.15}
		p.frameRough = 0.82
		p.frameMetal = 0.38
		p.beltColor = [3]float32{0.11, 0.10, 0.095}
		p.rollerColor = [3]float32{0.52, 0.46, 0.42}
		p.rollerRough = 0.62
		p.rollerMetal = 0.66
		p.trimColor = [3]float32{0.68, 0.44, 0.12}
		p.trimRough = 0.72
		p.motorColor = [3]float32{0.34, 0.20, 0.14}
		p.motorRough = 0.78
	case "scifi":
		p.frameColor = [3]float32{0.16, 0.19, 0.24}
		p.frameRough = 0.32
		p.frameMetal = 0.82
		p.beltColor = [3]float32{0.06, 0.08, 0.11}
		p.beltRough = 0.52
		p.beltMetal = 0.28
		p.rollerColor = [3]float32{0.62, 0.70, 0.78}
		p.rollerRough = 0.22
		p.rollerMetal = 0.92
		p.trimColor = [3]float32{0.12, 0.86, 0.96}
		p.trimRough = 0.18
		p.trimMetal = 0.15
		p.trimEmissive = [3]float32{0.20, 1.40, 1.65}
		p.motorColor = [3]float32{0.22, 0.26, 0.32}
		p.motorRough = 0.34
		p.motorMetal = 0.76
		p.cargoColor = [3]float32{0.42, 0.48, 0.54}
		p.cargoRough = 0.38
		p.cargoMetal = 0.65
	}

	switch preset {
	case "mining":
		if color == "industrial" {
			p.frameColor = [3]float32{0.36, 0.34, 0.30}
			p.frameRough = 0.64
		}
		p.cargoColor = [3]float32{0.34, 0.31, 0.29}
		p.cargoRough = 0.88
		p.cargoMetal = 0.14
	case "scanner":
		if color == "industrial" {
			p.frameColor = [3]float32{0.68, 0.71, 0.74}
			p.frameRough = 0.38
			p.frameMetal = 0.55
		}
		p.motorColor = [3]float32{0.82, 0.84, 0.86}
		p.motorRough = 0.36
		p.motorMetal = 0.25
		p.cargoColor = [3]float32{0.24, 0.32, 0.44}
		p.cargoRough = 0.62
		p.cargoMetal = 0.12
	case "scifi":
		if p.trimEmissive[0] == 0 && p.trimEmissive[1] == 0 && p.trimEmissive[2] == 0 {
			p.trimColor = [3]float32{0.14, 0.88, 0.95}
			p.trimRough = 0.18
			p.trimMetal = 0.15
			p.trimEmissive = [3]float32{0.22, 1.45, 1.70}
		}
		p.cargoColor = [3]float32{0.46, 0.52, 0.58}
		p.cargoRough = 0.36
		p.cargoMetal = 0.68
	}

	return p
}

// mcnvRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mcnvRNG struct {
	state uint64
}

func mcnvNewRNG(seed int64) *mcnvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnvRNG{state: s}
}

func (r *mcnvRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnvRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mcnvRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mcnvVec3 struct {
	x, y, z float64
}

func (v mcnvVec3) add(o mcnvVec3) mcnvVec3 { return mcnvVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mcnvVec3) sub(o mcnvVec3) mcnvVec3 { return mcnvVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mcnvVec3) mul(s float64) mcnvVec3  { return mcnvVec3{v.x * s, v.y * s, v.z * s} }
func (v mcnvVec3) dot(o mcnvVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mcnvVec3) cross(o mcnvVec3) mcnvVec3 {
	return mcnvVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mcnvVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mcnvVec3) norm() mcnvVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mcnvVec3{0, 1, 0}
	}
	return mcnvVec3{v.x / l, v.y / l, v.z / l}
}

type mcnvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcnvSubmesh) addVertex(p, n mcnvVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnvSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcnvSubmesh) addFlatTri(a, b, c mcnvVec3, au, av, bu, bv, cu, cv float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, au, av)
	ib := m.addVertex(b, n, bu, bv)
	ic := m.addVertex(c, n, cu, cv)
	m.addTri(ia, ib, ic)
}

func (m *mcnvSubmesh) addFlatQuad(a, b, c, d mcnvVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mcnvSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mcnvVec3{cx, cy, cz},
		mcnvVec3{1, 0, 0},
		mcnvVec3{0, 1, 0},
		mcnvVec3{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox adds a box centered at center with orthonormal axes ax, ay, az and full extents sx, sy, sz.
func (m *mcnvSubmesh) addOrientedBox(center, ax, ay, az mcnvVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx := ax.mul(sx * 0.5)
	hy := ay.mul(sy * 0.5)
	hz := az.mul(sz * 0.5)

	pt := func(ix, iy, iz float64) mcnvVec3 {
		return center.add(hx.mul(ix)).add(hy.mul(iy)).add(hz.mul(iz))
	}

	// +X face
	m.addFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, sz, sy)
	// -X face
	m.addFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, sz, sy)
	// +Y face
	m.addFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, sx, sz)
	// -Y face
	m.addFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, sx, sz)
	// +Z face
	m.addFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, sx, sy)
	// -Z face
	m.addFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, sx, sy)
}

// addCylinder adds a cylinder or tapered frustum from p0 (radius r0) to p1 (radius r1).
func (m *mcnvSubmesh) addCylinder(p0, p1 mcnvVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-8 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := mcnvVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = mcnvVec3{1, 0, 0}
	}
	uAxis := ref.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	slope := (r0 - r1) / length

	ring0 := make([]mcnvVec3, segs)
	ring1 := make([]mcnvVec3, segs)
	norms := make([]mcnvVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		ring0[i] = p0.add(radial.mul(r0))
		ring1[i] = p1.add(radial.mul(r1))
		norms[i] = radial.add(dir.mul(slope)).norm()
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ia := m.addVertex(ring0[i], norms[i], u0, 0)
		ib := m.addVertex(ring0[next], norms[next], u1, 0)
		ic := m.addVertex(ring1[next], norms[next], u1, length)
		id := m.addVertex(ring1[i], norms[i], u0, length)
		m.addTri(ia, ib, ic)
		m.addTri(ia, ic, id)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.mul(-1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVertex(ring0[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capVerts[next], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVertex(ring1[i], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capVerts[i], capVerts[next])
		}
	}
}

func (m *mcnvSubmesh) addBeam(p0, p1 mcnvVec3, thickness, height float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-6 {
		return
	}
	ax := axis.mul(1.0 / length)
	up := mcnvVec3{0, 1, 0}
	if math.Abs(ax.dot(up)) > 0.96 {
		up = mcnvVec3{0, 0, 1}
	}
	az := ax.cross(up).norm()
	ay := az.cross(ax).norm()
	center := p0.add(p1).mul(0.5)
	m.addOrientedBox(center, ax, ay, az, length, height, thickness)
}

// addRock adds a faceted low-poly ore chunk centered at (cx, cy, cz).
func (m *mcnvSubmesh) addRock(cx, cy, cz, rx, ry, rz float64, rng *mcnvRNG) {
	const (
		rings = 4
		segs  = 7
	)
	verts := make([][]mcnvVec3, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		verts[r] = make([]mcnvVec3, segs)
		for s := 0; s < segs; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			jitter := 0.78 + 0.42*rng.float64()
			if r == 0 || r == rings {
				jitter = 0.88 + 0.16*rng.float64()
			}
			x := cx + rx*jitter*math.Sin(phi)*math.Cos(theta)
			y := cy + ry*jitter*math.Cos(phi)
			z := cz + rz*jitter*math.Sin(phi)*math.Sin(theta)
			verts[r][s] = mcnvVec3{x, y, z}
		}
	}
	top := mcnvVec3{cx, cy + ry*0.92, cz}
	bot := mcnvVec3{cx, cy - ry*0.85, cz}
	for s := 0; s < segs; s++ {
		next := (s + 1) % segs
		m.addFlatTri(top, verts[1][next], verts[1][s], 0.5, 1, 1, 0.75, 0, 0.75)
		for r := 1; r < rings-1; r++ {
			m.addFlatQuad(verts[r+1][s], verts[r][s], verts[r][next], verts[r+1][next], 1, 0, 0, 1)
		}
		m.addFlatTri(verts[rings-1][s], bot, verts[rings-1][next], 0, 0.25, 0.5, 0, 1, 0.25)
	}
}

type mcnvBuckets struct {
	frame  *mcnvSubmesh
	belt   *mcnvSubmesh
	roller *mcnvSubmesh
	trim   *mcnvSubmesh
	motor  *mcnvSubmesh
	cargo  *mcnvSubmesh
}

func mcnvNewBuckets() *mcnvBuckets {
	return &mcnvBuckets{
		frame:  &mcnvSubmesh{},
		belt:   &mcnvSubmesh{},
		roller: &mcnvSubmesh{},
		trim:   &mcnvSubmesh{},
		motor:  &mcnvSubmesh{},
		cargo:  &mcnvSubmesh{},
	}
}

func (b *mcnvBuckets) all() []*mcnvSubmesh {
	return []*mcnvSubmesh{b.frame, b.belt, b.roller, b.trim, b.motor, b.cargo}
}

// addHFrameLeg adds an adjustable industrial H-frame support stand at x spanning from y=0 to y=topY.
func (b *mcnvBuckets) addHFrameLeg(x, width, topY float64) {
	halfSpan := width*0.5 + 0.045
	legW := 0.065
	footR := 0.055
	footH := 0.035

	for _, side := range []float64{-1, 1} {
		z := side * halfSpan
		// Vertical leg post
		b.frame.addBox(x, (topY+footH)*0.5, z, legW, math.Max(0.05, topY-footH), legW)
		// Threaded leveling stem and floor foot pad
		b.roller.addCylinder(mcnvVec3{x, 0, z}, mcnvVec3{x, footH, z}, footR, footR*0.82, 10, true, true)
		// Gusset bracket at top
		b.frame.addBox(x, topY-0.05, z-side*0.03, legW*1.3, 0.08, 0.08)
	}
	// Horizontal crossbars (upper and lower)
	span := halfSpan * 2
	b.frame.addBox(x, topY-0.06, 0, legW*0.8, 0.06, span)
	if topY > 0.45 {
		b.frame.addBox(x, topY*0.34, 0, legW*0.75, 0.05, span)
	}
}

// addDriveMotor adds a side-mounted electric drive motor with cooling fins, gearbox, and e-stop control box.
func (b *mcnvBuckets) addDriveMotor(x, y, zSide, sideSign float64) {
	// Gearbox housing bolted to the frame side
	gbZ := zSide + sideSign*0.10
	b.motor.addBox(x, y-0.06, gbZ, 0.24, 0.22, 0.18)
	// Drive shaft coupling into roller
	b.roller.addCylinder(
		mcnvVec3{x, y - 0.02, zSide - sideSign*0.03},
		mcnvVec3{x, y - 0.02, gbZ + sideSign*0.08},
		0.035, 0.035, 10, true, true,
	)
	// Electric motor cylinder parallel to conveyor axis
	mZ := gbZ + sideSign*0.14
	b.motor.addCylinder(
		mcnvVec3{x - 0.02, y - 0.06, mZ},
		mcnvVec3{x - 0.34, y - 0.06, mZ},
		0.11, 0.11, 14, true, true,
	)
	// Cooling ribs around motor barrel
	for i := 0; i < 4; i++ {
		fx := x - 0.08 - float64(i)*0.065
		b.motor.addCylinder(
			mcnvVec3{fx, y - 0.06, mZ},
			mcnvVec3{fx - 0.02, y - 0.06, mZ},
			0.125, 0.125, 14, true, true,
		)
	}
	// Junction box on top of motor
	b.motor.addBox(x-0.16, y+0.07, mZ, 0.10, 0.07, 0.09)

	// Emergency stop control box nearby on the frame
	esX := x - 0.48
	esZ := zSide + sideSign*0.055
	b.trim.addBox(esX, y+0.04, esZ, 0.12, 0.14, 0.09)
	// E-stop button cap
	b.motor.addCylinder(
		mcnvVec3{esX, y + 0.05, esZ + sideSign*0.045},
		mcnvVec3{esX, y + 0.05, esZ + sideSign*0.085},
		0.028, 0.032, 10, true, true,
	)
}

// addCrateProp adds a detailed game-ready cargo crate resting on its bottom face at baseCenter.
func (b *mcnvBuckets) addCrateProp(baseCenter, ax, ay, az mcnvVec3, sx, sy, sz float64, preset string) {
	center := baseCenter.add(ay.mul(sy * 0.5))
	b.cargo.addOrientedBox(center, ax, ay, az, sx, sy, sz)

	switch preset {
	case "scifi":
		// Chamfered metal lid and glowing strip accent
		lidCenter := baseCenter.add(ay.mul(sy + 0.015))
		b.frame.addOrientedBox(lidCenter, ax, ay, az, sx*0.92, 0.03, sz*0.92)
		b.trim.addOrientedBox(center.add(ay.mul(sy*0.18)), ax, ay, az, sx*1.02, 0.025, sz*1.02)
	case "scanner":
		// Airport luggage bin / suitcase with top handle
		handleCenter := baseCenter.add(ay.mul(sy + 0.03))
		b.roller.addOrientedBox(handleCenter, ax, ay, az, sx*0.32, 0.022, 0.025)
		b.trim.addOrientedBox(center, ax, ay, az, sx*1.01, 0.025, sz*0.18)
	default:
		// Strapping bands and corner trim on cardboard/industrial crate
		b.trim.addOrientedBox(center, ax, ay, az, sx*1.01, sy*1.01, 0.03)
		b.trim.addOrientedBox(center, ax, ay, az, 0.03, sy*1.01, sz*1.01)
		// Top lid flange
		b.cargo.addOrientedBox(baseCenter.add(ay.mul(sy-0.015)), ax, ay, az, sx*1.03, 0.03, sz*1.03)
	}
}

func mcnvBuildStraight(b *mcnvBuckets, opts mcnvOptions, rng *mcnvRNG) {
	L := opts.Length
	W := opts.Width
	bedY := mcnvBedHeight
	beltThick := 0.06
	frameH := 0.14
	railW := 0.055
	halfL := L * 0.5
	halfW := W * 0.5

	// Side steel C-channels along length
	for _, side := range []float64{-1, 1} {
		z := side * (halfW + railW*0.5 + 0.01)
		b.frame.addBox(0, bedY-beltThick*0.5, z, L, frameH, railW)
		// Top & bottom channel flanges
		b.frame.addBox(0, bedY-beltThick*0.5+frameH*0.5-0.01, z-side*0.015, L, 0.02, railW+0.03)
		b.frame.addBox(0, bedY-beltThick*0.5-frameH*0.5+0.01, z-side*0.015, L, 0.02, railW+0.03)
	}

	// Main black rubber belt slab + end roller drums
	b.belt.addBox(0, bedY-beltThick*0.5, 0, L-0.12, beltThick, W)
	drumR := 0.065
	for _, endSign := range []float64{-1, 1} {
		ex := endSign * (halfL - 0.06)
		b.roller.addCylinder(
			mcnvVec3{ex, bedY - beltThick*0.5, -halfW - 0.02},
			mcnvVec3{ex, bedY - beltThick*0.5, halfW + 0.02},
			drumR, drumR, 14, true, true,
		)
	}

	// Galvanized support rollers underneath belt and directional rubber chevrons on top
	numRollers := int(math.Max(3, math.Round(L/0.45)))
	for i := 0; i < numRollers; i++ {
		t := float64(i) / float64(numRollers-1)
		rx := -halfL + 0.25 + t*(L-0.50)
		if L <= 0.6 {
			rx = -halfL*0.5 + t*halfL
		}
		b.roller.addCylinder(
			mcnvVec3{rx, bedY - beltThick - 0.03, -halfW},
			mcnvVec3{rx, bedY - beltThick - 0.03, halfW},
			0.032, 0.032, 10, true, true,
		)
	}

	// Directional chevron cleats on top of the belt
	numChevrons := int(math.Max(4, math.Round(L/0.28)))
	for i := 0; i < numChevrons; i++ {
		cx := -halfL + 0.16 + (float64(i)+0.5)*(L-0.32)/float64(numChevrons)
		for _, side := range []float64{-1, 1} {
			p0 := mcnvVec3{cx + 0.04, bedY + 0.008, 0}
			p1 := mcnvVec3{cx - 0.04, bedY + 0.008, side * (halfW * 0.82)}
			b.belt.addBeam(p0, p1, 0.022, 0.014)
		}
	}

	// Optional side guide rails with safety trim
	if opts.Rails {
		guardH := 0.12
		for _, side := range []float64{-1, 1} {
			z := side * (halfW + 0.035)
			b.trim.addBox(0, bedY+guardH, z, L-0.08, 0.038, 0.022)
			posts := int(math.Max(2, math.Round(L/0.9)+1))
			for i := 0; i < posts; i++ {
				px := -halfL + 0.15 + float64(i)*(L-0.30)/float64(posts-1)
				b.roller.addBox(px, bedY+guardH*0.5, z+side*0.01, 0.026, guardH+0.04, 0.026)
			}
		}
	}

	// Adjustable H-frame legs
	numLegs := int(math.Max(2, math.Round(L/1.8)+1))
	for i := 0; i < numLegs; i++ {
		lx := -halfL + 0.35 + float64(i)*(L-0.70)/float64(numLegs-1)
		if L < 0.9 {
			lx = -halfL*0.6 + float64(i)*L*0.6/float64(numLegs-1)
		}
		b.addHFrameLeg(lx, W, bedY-beltThick*0.5-frameH*0.5)
	}

	// Drive motor, gearbox & e-stop box near discharge end
	b.addDriveMotor(halfL-0.35, bedY-beltThick*0.5, halfW+railW+0.01, 1)

	// Cargo crates riding on belt
	for i := 0; i < opts.Crates; i++ {
		frac := (float64(i) + 0.5) / float64(opts.Crates)
		cx := -halfL + 0.35 + frac*(L-0.70)
		cz := rng.rangeFloat(-halfW*0.18, halfW*0.18)
		sx := math.Min(W*0.62, rng.rangeFloat(0.32, 0.52))
		sy := rng.rangeFloat(0.26, 0.44)
		sz := math.Min(W*0.68, rng.rangeFloat(0.32, 0.52))
		yaw := rng.rangeFloat(-0.18, 0.18)
		ax := mcnvVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		ay := mcnvVec3{0, 1, 0}
		az := mcnvVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
		b.addCrateProp(mcnvVec3{cx, bedY + 0.012, cz}, ax, ay, az, sx, sy, sz, opts.Preset)
	}
}

func mcnvBuildCurve(b *mcnvBuckets, opts mcnvOptions, rng *mcnvRNG) {
	W := opts.Width
	// Arc centerline radius derived from length (quarter circle = pi/2 * R)
	centerR := math.Max(W*0.95, opts.Length/(math.Pi*0.5))
	innerR := math.Max(0.25, centerR-W*0.5)
	outerR := innerR + W
	bedY := mcnvBedHeight
	frameH := 0.14
	railW := 0.055
	arcSegs := 14

	// Inner and outer curved steel channels
	for i := 0; i < arcSegs; i++ {
		a0 := (math.Pi * 0.5) * float64(i) / float64(arcSegs)
		a1 := (math.Pi * 0.5) * float64(i+1) / float64(arcSegs)
		for _, r := range []float64{innerR - railW*0.5, outerR + railW*0.5} {
			p0 := mcnvVec3{r * math.Cos(a0), bedY - 0.04, r * math.Sin(a0)}
			p1 := mcnvVec3{r * math.Cos(a1), bedY - 0.04, r * math.Sin(a1)}
			b.frame.addBeam(p0, p1, railW, frameH)
		}
		// Curved dark under-pan between rails
		am := 0.5 * (a0 + a1)
		segLen := centerR * (a1 - a0)
		rad := mcnvVec3{math.Cos(am), 0, math.Sin(am)}
		tan := mcnvVec3{-math.Sin(am), 0, math.Cos(am)}
		b.belt.addOrientedBox(
			mcnvVec3{centerR * math.Cos(am), bedY - 0.065, centerR * math.Sin(am)},
			tan, mcnvVec3{0, 1, 0}, rad,
			segLen*1.04, 0.025, W*0.96,
		)
	}

	// Tapered steel gravity rollers arrayed radially around the 90-degree curve
	numRollers := int(math.Max(9, math.Round(opts.Length/0.22)))
	for i := 0; i < numRollers; i++ {
		ang := (math.Pi * 0.5) * (float64(i) + 0.5) / float64(numRollers)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := mcnvVec3{(innerR + 0.01) * ca, bedY - 0.015, (innerR + 0.01) * sa}
		pOut := mcnvVec3{(outerR - 0.01) * ca, bedY - 0.015, (outerR - 0.01) * sa}
		// Tapered roller: smaller radius on inner curve, larger on outer curve
		b.roller.addCylinder(pIn, pOut, 0.026, 0.044, 12, true, true)
	}

	// Outer safety guard rail (and inner lip if rails enabled)
	if opts.Rails {
		guardH := 0.13
		for i := 0; i < arcSegs; i++ {
			a0 := (math.Pi * 0.5) * float64(i) / float64(arcSegs)
			a1 := (math.Pi * 0.5) * float64(i+1) / float64(arcSegs)
			ro := outerR + 0.04
			b.trim.addBeam(
				mcnvVec3{ro * math.Cos(a0), bedY + guardH, ro * math.Sin(a0)},
				mcnvVec3{ro * math.Cos(a1), bedY + guardH, ro * math.Sin(a1)},
				0.028, 0.045,
			)
			ri := innerR - 0.035
			b.trim.addBeam(
				mcnvVec3{ri * math.Cos(a0), bedY + guardH*0.7, ri * math.Sin(a0)},
				mcnvVec3{ri * math.Cos(a1), bedY + guardH*0.7, ri * math.Sin(a1)},
				0.022, 0.032,
			)
		}
		for i := 0; i <= 4; i++ {
			ang := (math.Pi * 0.5) * float64(i) / 4.0
			ro := outerR + 0.045
			b.roller.addBox(ro*math.Cos(ang), bedY+guardH*0.5, ro*math.Sin(ang), 0.028, guardH+0.04, 0.028)
		}
	}

	// Radial leg stands at 0, 45, and 90 degrees
	legTop := bedY - 0.04 - frameH*0.5
	for _, ang := range []float64{0.08, math.Pi * 0.25, math.Pi*0.5 - 0.08} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := mcnvVec3{(innerR - 0.02) * ca, 0, (innerR - 0.02) * sa}
		pOut := mcnvVec3{(outerR + 0.02) * ca, 0, (outerR + 0.02) * sa}
		for _, base := range []mcnvVec3{pIn, pOut} {
			b.frame.addBox(base.x, (legTop+0.035)*0.5, base.z, 0.065, legTop-0.035, 0.065)
			b.roller.addCylinder(base, mcnvVec3{base.x, 0.035, base.z}, 0.055, 0.045, 10, true, true)
		}
		// Radial crossbar
		b.frame.addBeam(
			mcnvVec3{pIn.x, legTop * 0.36, pIn.z},
			mcnvVec3{pOut.x, legTop * 0.36, pOut.z},
			0.05, 0.05,
		)
		b.frame.addBeam(
			mcnvVec3{pIn.x, legTop - 0.04, pIn.z},
			mcnvVec3{pOut.x, legTop - 0.04, pOut.z},
			0.055, 0.055,
		)
	}

	// Compact chain-drive box on outer mid-arc
	midAng := math.Pi * 0.25
	mx := (outerR + 0.14) * math.Cos(midAng)
	mz := (outerR + 0.14) * math.Sin(midAng)
	b.motor.addBox(mx, bedY-0.08, mz, 0.22, 0.20, 0.22)
	b.trim.addBox(mx+0.12*math.Cos(midAng), bedY+0.04, mz+0.12*math.Sin(midAng), 0.10, 0.12, 0.10)

	// Cargo crates following the 90-degree curve
	for i := 0; i < opts.Crates; i++ {
		ang := (math.Pi * 0.5) * (float64(i) + 0.5) / float64(opts.Crates)
		r := centerR + rng.rangeFloat(-W*0.10, W*0.10)
		rad := mcnvVec3{math.Cos(ang), 0, math.Sin(ang)}
		tan := mcnvVec3{-math.Sin(ang), 0, math.Cos(ang)}
		sx := math.Min(W*0.56, rng.rangeFloat(0.30, 0.48))
		sy := rng.rangeFloat(0.24, 0.40)
		sz := math.Min(W*0.58, rng.rangeFloat(0.30, 0.46))
		b.addCrateProp(
			mcnvVec3{r * math.Cos(ang), bedY + 0.022, r * math.Sin(ang)},
			tan, mcnvVec3{0, 1, 0}, rad,
			sx, sy, sz, opts.Preset,
		)
	}
}

func mcnvBuildIncline(b *mcnvBuckets, opts mcnvOptions, rng *mcnvRNG) {
	L := opts.Length
	W := opts.Width
	halfL := L * 0.5
	halfW := W * 0.5
	lowY := 0.55
	rise := math.Max(0.8, math.Min(2.4, L*0.36))
	highY := lowY + rise

	inStub := math.Min(0.65, L*0.16)
	outStub := math.Min(0.65, L*0.16)
	x0 := -halfL
	x1 := -halfL + inStub
	x2 := halfL - outStub
	x3 := halfL

	rampDx := x2 - x1
	rampDy := highY - lowY
	rampLen := math.Hypot(rampDx, rampDy)
	rampAx := mcnvVec3{rampDx / rampLen, rampDy / rampLen, 0}
	rampAy := mcnvVec3{-rampDy / rampLen, rampDx / rampLen, 0}
	rampAz := mcnvVec3{0, 0, 1}
	rampMid := mcnvVec3{(x1 + x2) * 0.5, (lowY + highY) * 0.5, 0}

	beltThick := 0.06
	frameH := 0.14
	railW := 0.055

	// Lower intake stub, inclined main ramp, and upper discharge stub
	// Intake
	b.belt.addBox((x0+x1)*0.5, lowY-beltThick*0.5, 0, inStub, beltThick, W)
	// Discharge
	b.belt.addBox((x2+x3)*0.5, highY-beltThick*0.5, 0, outStub, beltThick, W)
	// Inclined belt
	b.belt.addOrientedBox(rampMid.sub(rampAy.mul(beltThick*0.5)), rampAx, rampAy, rampAz, rampLen+0.06, beltThick, W)

	// Raised horizontal flight cleats along inclined belt so cargo does not slip
	numCleats := int(math.Max(6, math.Round(rampLen/0.24)))
	for i := 0; i < numCleats; i++ {
		t := (float64(i) + 0.5) / float64(numCleats)
		cp := mcnvVec3{x1 + t*rampDx, lowY + t*rampDy, 0}.add(rampAy.mul(0.022))
		b.belt.addOrientedBox(cp, rampAx, rampAy, rampAz, 0.026, 0.044, W*0.92)
	}

	// Side channels
	for _, side := range []float64{-1, 1} {
		z := side * (halfW + railW*0.5 + 0.01)
		b.frame.addBox((x0+x1)*0.5, lowY-beltThick*0.5, z, inStub, frameH, railW)
		b.frame.addBox((x2+x3)*0.5, highY-beltThick*0.5, z, outStub, frameH, railW)
		b.frame.addOrientedBox(
			mcnvVec3{rampMid.x, rampMid.y, z}.sub(rampAy.mul(beltThick*0.5)),
			rampAx, rampAy, rampAz,
			rampLen+0.08, frameH, railW,
		)
	}

	// End rollers and transition bend rollers
	for _, pt := range [][2]float64{{x0 + 0.05, lowY}, {x1, lowY}, {x2, highY}, {x3 - 0.05, highY}} {
		b.roller.addCylinder(
			mcnvVec3{pt[0], pt[1] - beltThick*0.5, -halfW - 0.02},
			mcnvVec3{pt[0], pt[1] - beltThick*0.5, halfW + 0.02},
			0.06, 0.06, 12, true, true,
		)
	}

	// Side guide rails
	if opts.Rails {
		guardH := 0.13
		for _, side := range []float64{-1, 1} {
			z := side * (halfW + 0.035)
			b.trim.addBox((x0+x1)*0.5, lowY+guardH, z, inStub, 0.035, 0.022)
			b.trim.addBox((x2+x3)*0.5, highY+guardH, z, outStub, 0.035, 0.022)
			b.trim.addOrientedBox(
				mcnvVec3{rampMid.x, rampMid.y, z}.add(rampAy.mul(guardH)),
				rampAx, rampAy, rampAz,
				rampLen+0.06, 0.038, 0.024,
			)
			for i := 0; i <= 3; i++ {
				t := float64(i) / 3.0
				px := x1 + t*rampDx
				py := lowY + t*rampDy
				b.roller.addOrientedBox(
					mcnvVec3{px, py, z}.add(rampAy.mul(guardH*0.5)),
					rampAx, rampAy, rampAz,
					0.026, guardH+0.04, 0.026,
				)
			}
		}
	}

	// Graduated H-frame legs supporting intake, mid-slope, and high discharge
	legXs := []float64{x0 + 0.25, x1 + rampDx*0.38, x1 + rampDx*0.76, x3 - 0.22}
	for _, lx := range legXs {
		ly := lowY
		if lx >= x2 {
			ly = highY
		} else if lx > x1 {
			ly = lowY + (lx-x1)/rampDx*rampDy
		}
		b.addHFrameLeg(lx, W, ly-beltThick*0.5-frameH*0.5)
	}
	// Diagonal brace between tall rear legs
	b.frame.addBeam(
		mcnvVec3{legXs[2], 0.30, halfW + 0.045},
		mcnvVec3{legXs[3], highY - 0.35, halfW + 0.045},
		0.04, 0.04,
	)
	b.frame.addBeam(
		mcnvVec3{legXs[2], 0.30, -halfW - 0.045},
		mcnvVec3{legXs[3], highY - 0.35, -halfW - 0.045},
		0.04, 0.04,
	)

	// Drive motor at lower intake end
	b.addDriveMotor(x0+0.45, lowY-beltThick*0.5, halfW+railW+0.01, 1)

	// Cargo crates ascending the inclined belt
	for i := 0; i < opts.Crates; i++ {
		t := (float64(i) + 0.5) / float64(opts.Crates)
		t = 0.12 + t*0.76
		px := x1 + t*rampDx
		py := lowY + t*rampDy
		pz := rng.rangeFloat(-halfW*0.14, halfW*0.14)
		sx := math.Min(W*0.56, rng.rangeFloat(0.28, 0.44))
		sy := rng.rangeFloat(0.24, 0.38)
		sz := math.Min(W*0.62, rng.rangeFloat(0.28, 0.44))
		b.addCrateProp(
			mcnvVec3{px, py, pz}.add(rampAy.mul(0.01)),
			rampAx, rampAy, rampAz,
			sx, sy, sz, opts.Preset,
		)
	}
}

func mcnvBuildMining(b *mcnvBuckets, opts mcnvOptions, rng *mcnvRNG) {
	L := opts.Length
	W := opts.Width
	halfL := L * 0.5
	halfW := W * 0.5
	bedY := mcnvBedHeight + 0.20
	trussH := 0.42
	sideZ := halfW + 0.10

	// Open-truss steel lattice side frames (top chord, bottom chord, verticals, diagonals)
	bays := int(math.Max(4, math.Round(L/0.65)))
	bayLen := L / float64(bays)
	topY := bedY - 0.02
	botY := topY - trussH

	for _, side := range []float64{-1, 1} {
		z := side * sideZ
		b.frame.addBox(0, topY, z, L, 0.06, 0.06)
		b.frame.addBox(0, botY, z, L, 0.06, 0.06)
		for i := 0; i <= bays; i++ {
			x := -halfL + float64(i)*bayLen
			b.frame.addBox(x, (topY+botY)*0.5, z, 0.05, trussH, 0.05)
			if i < bays {
				xNext := x + bayLen
				if i%2 == 0 {
					b.frame.addBeam(mcnvVec3{x, botY, z}, mcnvVec3{xNext, topY, z}, 0.04, 0.04)
				} else {
					b.frame.addBeam(mcnvVec3{x, topY, z}, mcnvVec3{xNext, botY, z}, 0.04, 0.04)
				}
			}
		}
	}
	// Bottom cross ties
	for i := 0; i <= bays; i++ {
		x := -halfL + float64(i)*bayLen
		b.frame.addBox(x, botY, 0, 0.05, 0.05, sideZ*2)
	}

	// Concave V/U-troughed rubber belt: flat center strip + two angled wing strips
	centerW := W * 0.42
	wingW := W * 0.34
	wingAng := 0.44 // ~25 degrees trough angle
	b.belt.addBox(0, bedY-0.02, 0, L-0.12, 0.04, centerW)
	for _, side := range []float64{-1, 1} {
		wz := side * (centerW*0.5 + wingW*0.5*math.Cos(wingAng))
		wy := bedY - 0.02 + wingW*0.5*math.Sin(wingAng)
		ay := mcnvVec3{0, math.Cos(wingAng), -side * math.Sin(wingAng)}
		az := mcnvVec3{0, side * math.Sin(wingAng), math.Cos(wingAng)}
		b.belt.addOrientedBox(mcnvVec3{0, wy, wz}, mcnvVec3{1, 0, 0}, ay, az, L-0.12, 0.04, wingW)
	}

	// 3-roller troughing idler sets underneath the belt
	numIdlers := int(math.Max(4, math.Round(L/0.55)))
	for i := 0; i < numIdlers; i++ {
		ix := -halfL + 0.25 + float64(i)*(L-0.50)/float64(numIdlers-1)
		// Center horizontal roller
		b.roller.addCylinder(
			mcnvVec3{ix, bedY - 0.065, -centerW * 0.52},
			mcnvVec3{ix, bedY - 0.065, centerW * 0.52},
			0.036, 0.036, 10, true, true,
		)
		// Angled wing idler rollers
		for _, side := range []float64{-1, 1} {
			p0 := mcnvVec3{ix, bedY - 0.065, side * centerW * 0.52}
			p1 := mcnvVec3{ix, bedY - 0.065 + wingW*math.Sin(wingAng), side * (centerW*0.52 + wingW*math.Cos(wingAng))}
			b.roller.addCylinder(p0, p1, 0.036, 0.036, 10, true, true)
		}
	}

	// Heavy head and tail pulleys
	for _, endSign := range []float64{-1, 1} {
		ex := endSign * (halfL - 0.06)
		b.roller.addCylinder(
			mcnvVec3{ex, bedY - 0.04, -sideZ + 0.02},
			mcnvVec3{ex, bedY - 0.04, sideZ - 0.02},
			0.095, 0.095, 14, true, true,
		)
	}

	// Heavy steel discharge chute hood at +X end
	chuteX := halfL + 0.08
	b.frame.addBox(chuteX, bedY+0.26, 0, 0.36, 0.04, W*1.08)
	for _, side := range []float64{-1, 1} {
		b.frame.addBox(chuteX, bedY+0.08, side*(halfW+0.04), 0.36, 0.38, 0.04)
	}
	b.trim.addBox(chuteX+0.17, bedY+0.26, 0, 0.04, 0.06, W*1.12)

	// Optional heavy skirtboard rails
	if opts.Rails {
		for _, side := range []float64{-1, 1} {
			b.trim.addBox(-0.1, bedY+0.22, side*(sideZ-0.02), L-0.30, 0.06, 0.03)
		}
	}

	// Heavy A-frame quarry support legs
	numLegs := int(math.Max(2, math.Round(L/2.0)+1))
	for i := 0; i < numLegs; i++ {
		lx := -halfL + 0.45 + float64(i)*(L-0.90)/float64(numLegs-1)
		b.addHFrameLeg(lx, W+0.12, botY)
	}

	// Heavy drive motor at tail
	b.addDriveMotor(-halfL+0.50, botY+0.12, sideZ+0.03, 1)

	// Ore chunks scattered along the trough
	oreCount := int(math.Max(6, math.Round(L*2.4)))
	for i := 0; i < oreCount; i++ {
		ox := rng.rangeFloat(-halfL+0.30, halfL-0.30)
		oz := rng.rangeFloat(-centerW*0.48, centerW*0.48)
		rx := rng.rangeFloat(0.08, 0.16)
		ry := rng.rangeFloat(0.06, 0.12)
		rz := rng.rangeFloat(0.08, 0.15)
		b.cargo.addRock(ox, bedY+ry*0.55, oz, rx, ry, rz, rng)
	}

	// Optional ore buckets / sample crates if crates > 0
	for i := 0; i < opts.Crates; i++ {
		frac := (float64(i) + 0.5) / float64(opts.Crates)
		cx := -halfL + 0.45 + frac*(L-0.90)
		sx := math.Min(centerW*0.95, 0.34)
		sy := 0.22
		sz := math.Min(centerW*0.95, 0.34)
		b.addCrateProp(
			mcnvVec3{cx, bedY + 0.01, 0},
			mcnvVec3{1, 0, 0}, mcnvVec3{0, 1, 0}, mcnvVec3{0, 0, 1},
			sx, sy, sz, opts.Preset,
		)
	}
}

func mcnvBuildScanner(b *mcnvBuckets, opts mcnvOptions, rng *mcnvRNG) {
	L := opts.Length
	W := opts.Width
	halfL := L * 0.5
	halfW := W * 0.5
	bedY := mcnvBedHeight - 0.05
	beltThick := 0.055
	frameH := 0.13
	railW := 0.05

	tunnelLen := math.Min(L*0.46, math.Max(1.0, W*1.25))
	tunnelH := math.Max(0.72, W*0.78)
	tunnelHalfL := tunnelLen * 0.5
	tableLen := math.Max(0.35, (L-tunnelLen)*0.5)

	// Side frames along full length
	for _, side := range []float64{-1, 1} {
		z := side * (halfW + railW*0.5 + 0.01)
		b.frame.addBox(0, bedY-beltThick*0.5, z, L, frameH, railW)
	}

	// Central belt through scanner + stainless steel roller tables at infeed/outfeed
	b.belt.addBox(0, bedY-beltThick*0.5, 0, tunnelLen+0.30, beltThick, W)
	for _, endSign := range []float64{-1, 1} {
		startX := endSign * (tunnelHalfL + 0.15)
		endX := endSign * (halfL - 0.06)
		span := math.Abs(endX - startX)
		rollers := int(math.Max(3, math.Round(span/0.11)))
		for i := 0; i < rollers; i++ {
			t := float64(i) / float64(math.Max(1, float64(rollers-1)))
			rx := startX + (endX-startX)*t
			b.roller.addCylinder(
				mcnvVec3{rx, bedY - 0.02, -halfW},
				mcnvVec3{rx, bedY - 0.02, halfW},
				0.024, 0.024, 10, true, true,
			)
		}
	}

	// X-ray radiation-shielded scanner tunnel housing
	wallT := 0.10
	roofY := bedY + tunnelH
	// Left and right thick housing walls
	for _, side := range []float64{-1, 1} {
		z := side * (halfW + wallT*0.5 + 0.03)
		b.motor.addBox(0, bedY+tunnelH*0.5-0.06, z, tunnelLen, tunnelH+0.12, wallT)
	}
	// Top shielded roof hood + generator crown
	b.motor.addBox(0, roofY+0.06, 0, tunnelLen, 0.14, W+wallT*2+0.06)
	b.frame.addBox(0, roofY+0.16, 0, tunnelLen*0.72, 0.08, W*0.78)
	// Safety warning trim stripes and status indicator bar on tunnel portals
	for _, endSign := range []float64{-1, 1} {
		px := endSign * (tunnelHalfL + 0.015)
		b.trim.addBox(px, roofY+0.04, 0, 0.03, 0.06, W+wallT*2+0.08)
		// Hanging segmented lead-rubber curtain strips at both tunnel entrances
		strips := int(math.Max(5, math.Round(W/0.12)))
		stripW := (W * 0.96) / float64(strips)
		for s := 0; s < strips; s++ {
			sz := -W*0.48 + (float64(s)+0.5)*stripW
			b.belt.addBox(px, bedY+tunnelH*0.48, sz, 0.014, tunnelH*0.86, stripW*0.84)
		}
	}

	// Operator control console and tilted monitor stand on +Z side
	conZ := halfW + wallT + 0.24
	b.frame.addBox(0.15, (bedY+0.15)*0.5, conZ, 0.36, bedY+0.15, 0.30)
	b.motor.addBox(0.15, bedY+0.32, conZ, 0.44, 0.28, 0.05)
	b.trim.addBox(0.15, bedY+0.32, conZ-0.03, 0.36, 0.20, 0.015)

	// Optional low luggage guide rails on roller tables
	if opts.Rails && tableLen > 0.2 {
		for _, side := range []float64{-1, 1} {
			z := side * (halfW + 0.035)
			for _, endSign := range []float64{-1, 1} {
				cx := endSign * (tunnelHalfL + tableLen*0.5)
				b.roller.addBox(cx, bedY+0.08, z, tableLen-0.08, 0.03, 0.022)
			}
		}
	}

	// Support legs under roller tables and scanner housing
	legTop := bedY - beltThick*0.5 - frameH*0.5
	for _, lx := range []float64{-halfL + 0.22, -tunnelHalfL + 0.12, tunnelHalfL - 0.12, halfL - 0.22} {
		b.addHFrameLeg(lx, W, legTop)
	}

	// Luggage / security bins on infeed & outfeed tables
	for i := 0; i < opts.Crates; i++ {
		sideSign := -1.0
		if i%2 == 1 {
			sideSign = 1.0
		}
		slot := float64(i/2) + 0.5
		maxSlots := math.Max(1, float64((opts.Crates+1)/2))
		cx := sideSign * (tunnelHalfL + 0.18 + (slot/maxSlots)*math.Max(0.2, tableLen-0.36))
		if math.Abs(cx) > halfL-0.24 {
			cx = sideSign * (halfL - 0.24)
		}
		cz := rng.rangeFloat(-halfW*0.14, halfW*0.14)
		sx := math.Min(W*0.54, rng.rangeFloat(0.28, 0.42))
		sy := rng.rangeFloat(0.20, 0.34)
		sz := math.Min(W*0.62, rng.rangeFloat(0.32, 0.48))
		b.addCrateProp(
			mcnvVec3{cx, bedY + 0.008, cz},
			mcnvVec3{1, 0, 0}, mcnvVec3{0, 1, 0}, mcnvVec3{0, 0, 1},
			sx, sy, sz, opts.Preset,
		)
	}
}

func mcnvBuildScifi(b *mcnvBuckets, opts mcnvOptions, rng *mcnvRNG) {
	L := opts.Length
	W := opts.Width
	halfL := L * 0.5
	halfW := W * 0.5
	bedY := mcnvBedHeight
	deckThick := 0.10

	// Sleek dark metallic mag-lev track bed
	b.belt.addBox(0, bedY-deckThick*0.5, 0, L, deckThick, W)
	// Lower armored spine hull
	b.frame.addBox(0, bedY-deckThick-0.06, 0, L-0.12, 0.12, W*0.86)

	// Chamfered side rails with glowing neon conduit strips
	for _, side := range []float64{-1, 1} {
		z := side * (halfW + 0.06)
		b.frame.addBox(0, bedY-0.02, z, L, 0.16, 0.10)
		// Glowing side strip
		b.trim.addBox(0, bedY+0.01, z+side*0.052, L-0.10, 0.032, 0.016)
		// Metallic roller/mag-lev emitter pods along rail
		pods := int(math.Max(4, math.Round(L/0.60)))
		for i := 0; i < pods; i++ {
			px := -halfL + 0.25 + float64(i)*(L-0.50)/float64(pods-1)
			b.roller.addBox(px, bedY+0.065, z, 0.12, 0.035, 0.07)
		}
	}

	// Glowing directional chevron strips embedded on track surface
	numChevrons := int(math.Max(4, math.Round(L/0.45)))
	for i := 0; i < numChevrons; i++ {
		cx := -halfL + 0.25 + (float64(i)+0.5)*(L-0.50)/float64(numChevrons)
		for _, side := range []float64{-1, 1} {
			p0 := mcnvVec3{cx + 0.07, bedY + 0.008, 0}
			p1 := mcnvVec3{cx - 0.06, bedY + 0.008, side * (halfW * 0.72)}
			b.trim.addBeam(p0, p1, 0.032, 0.014)
		}
	}

	// Overhead futuristic scanner / assembly arch
	archH := math.Max(0.88, W*0.92)
	archZ := halfW + 0.10
	for _, side := range []float64{-1, 1} {
		// Slanted arch pillar
		b.frame.addBeam(
			mcnvVec3{0, bedY - 0.04, side * archZ},
			mcnvVec3{0, bedY + archH, side * (halfW + 0.02)},
			0.11, 0.14,
		)
		// Glowing inner sensor bar
		b.trim.addBeam(
			mcnvVec3{0, bedY + 0.10, side * (archZ - 0.055)},
			mcnvVec3{0, bedY + archH - 0.08, side * (halfW - 0.02)},
			0.03, 0.03,
		)
	}
	// Overhead gantry bridge & downward laser scanner emitter
	b.frame.addBox(0, bedY+archH+0.04, 0, 0.24, 0.12, W+0.20)
	b.motor.addBox(0, bedY+archH-0.03, 0, 0.18, 0.06, W*0.64)
	b.trim.addBox(0, bedY+archH-0.065, 0, 0.06, 0.022, W*0.56)

	// Optional energy-rail side guides
	if opts.Rails {
		for _, side := range []float64{-1, 1} {
			z := side * (halfW + 0.06)
			b.roller.addBox(0, bedY+0.16, z, L-0.16, 0.026, 0.026)
			b.trim.addBox(0, bedY+0.13, z-side*0.01, L-0.20, 0.018, 0.014)
		}
	}

	// Futuristic pedestal support pylons
	numPylons := int(math.Max(2, math.Round(L/1.7)+1))
	pylonTop := bedY - deckThick - 0.12
	for i := 0; i < numPylons; i++ {
		px := -halfL + 0.42 + float64(i)*(L-0.84)/float64(numPylons-1)
		// Broad floor plinth
		b.frame.addBox(px, 0.04, 0, 0.34, 0.08, W*0.92)
		// Tapered central pylon core
		b.frame.addBox(px, (pylonTop+0.08)*0.5, 0, 0.20, math.Max(0.08, pylonTop-0.08), W*0.58)
		// Side metallic struts
		for _, side := range []float64{-1, 1} {
			b.roller.addBeam(
				mcnvVec3{px, 0.08, side * (W * 0.40)},
				mcnvVec3{px, pylonTop, side * (W * 0.26)},
				0.05, 0.05,
			)
		}
		// Power core accent
		b.trim.addBox(px, pylonTop*0.55, 0, 0.22, 0.06, W*0.60)
	}

	// Sci-fi cargo pods riding on track
	for i := 0; i < opts.Crates; i++ {
		frac := (float64(i) + 0.5) / float64(opts.Crates)
		cx := -halfL + 0.40 + frac*(L-0.80)
		// Avoid clipping directly into the overhead arch posts
		cz := rng.rangeFloat(-halfW*0.14, halfW*0.14)
		sx := math.Min(W*0.56, rng.rangeFloat(0.32, 0.48))
		sy := rng.rangeFloat(0.26, 0.42)
		sz := math.Min(W*0.58, rng.rangeFloat(0.32, 0.48))
		b.addCrateProp(
			mcnvVec3{cx, bedY + 0.015, cz},
			mcnvVec3{1, 0, 0}, mcnvVec3{0, 1, 0}, mcnvVec3{0, 0, 1},
			sx, sy, sz, opts.Preset,
		)
	}
}

func mcnvBuild(opts mcnvOptions) (*scenemodel.Built, mcnvReport, error) {
	if !mcnvValidPreset(opts.Preset) {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: unknown style %q", opts.Preset)
	}
	if !mcnvValidColor(opts.Color) {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: unknown color %q", opts.Color)
	}
	if opts.Scale <= 0 || math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: invalid scale %v", opts.Scale)
	}
	if opts.Length <= 0 || math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: invalid length %v", opts.Length)
	}
	if opts.Width <= 0 || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: invalid width %v", opts.Width)
	}
	if opts.Crates < mcnvMinCrates || opts.Crates > mcnvMaxCrates {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: crates must be in [%d, %d], got %d", mcnvMinCrates, mcnvMaxCrates, opts.Crates)
	}

	b := mcnvNewBuckets()
	rng := mcnvNewRNG(opts.Seed)

	switch opts.Preset {
	case "straight":
		mcnvBuildStraight(b, opts, rng)
	case "curve":
		mcnvBuildCurve(b, opts, rng)
	case "incline":
		mcnvBuildIncline(b, opts, rng)
	case "mining":
		mcnvBuildMining(b, opts, rng)
	case "scanner":
		mcnvBuildScanner(b, opts, rng)
	case "scifi":
		mcnvBuildScifi(b, opts, rng)
	}

	// Apply uniform scale and ground cleanly on y = 0.
	scaleF := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range b.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scaleF
			sub.positions[i].Y *= scaleF
			sub.positions[i].Z *= scaleF
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && math.Abs(float64(minY)) > 1e-6 {
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	pal := mcnvResolvePalette(opts.Preset, opts.Color)
	type mcnvSlot struct {
		sub *mcnvSubmesh
		mat scenemodel.Material
	}
	slots := []mcnvSlot{
		{
			sub: b.frame,
			mat: scenemodel.Material{
				Name:      "conveyor_frame",
				BaseColor: math3d.Vec4{X: pal.frameColor[0], Y: pal.frameColor[1], Z: pal.frameColor[2], W: 1},
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: b.belt,
			mat: scenemodel.Material{
				Name:      "conveyor_belt",
				BaseColor: math3d.Vec4{X: pal.beltColor[0], Y: pal.beltColor[1], Z: pal.beltColor[2], W: 1},
				Roughness: pal.beltRough,
				Metallic:  pal.beltMetal,
			},
		},
		{
			sub: b.roller,
			mat: scenemodel.Material{
				Name:      "conveyor_roller",
				BaseColor: math3d.Vec4{X: pal.rollerColor[0], Y: pal.rollerColor[1], Z: pal.rollerColor[2], W: 1},
				Roughness: pal.rollerRough,
				Metallic:  pal.rollerMetal,
			},
		},
		{
			sub: b.trim,
			mat: scenemodel.Material{
				Name:      "conveyor_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1},
				Emissive:  math3d.Vec3{X: pal.trimEmissive[0], Y: pal.trimEmissive[1], Z: pal.trimEmissive[2]},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: b.motor,
			mat: scenemodel.Material{
				Name:      "conveyor_motor",
				BaseColor: math3d.Vec4{X: pal.motorColor[0], Y: pal.motorColor[1], Z: pal.motorColor[2], W: 1},
				Roughness: pal.motorRough,
				Metallic:  pal.motorMetal,
			},
		},
		{
			sub: b.cargo,
			mat: scenemodel.Material{
				Name:      "conveyor_cargo",
				BaseColor: math3d.Vec4{X: pal.cargoColor[0], Y: pal.cargoColor[1], Z: pal.cargoColor[2], W: 1},
				Roughness: pal.cargoRough,
				Metallic:  pal.cargoMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("conveyor")
	if err := root.AddChild(node); err != nil {
		return nil, mcnvReport{}, fmt.Errorf("gen mesh conveyor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"conveyor": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "conveyor",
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

	rep := mcnvReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Length:    opts.Length,
		Width:     opts.Width,
		Crates:    opts.Crates,
		Rails:     opts.Rails,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcnvCleanVec3(bMin),
		BoundsMax: mcnvCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcnvCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcnvWriteGLB(outPath string, opts mcnvOptions) (mcnvReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcnvReport{}, errors.New("gen mesh conveyor: output path is required")
	}

	built, rep, err := mcnvBuild(opts)
	if err != nil {
		return mcnvReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnvReport{}, fmt.Errorf("gen mesh conveyor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcnvReport{}, fmt.Errorf("gen mesh conveyor: mkdir: %w", err)
	}
	if err := mcnvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnvReport{}, fmt.Errorf("gen mesh conveyor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcnvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshconveyor-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
