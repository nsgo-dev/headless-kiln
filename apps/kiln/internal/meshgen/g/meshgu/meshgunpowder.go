package meshgu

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
	mgpwDefaultPreset = "keg"
	mgpwDefaultScale  = 1.0
	mgpwDefaultLit    = true
	mgpwDefaultHoops  = 4
	mgpwDefaultColor  = "red"
	mgpwDefaultSeed   = int64(1)
)

var MeshgunpowderCommand = &clikit.Command{
	Name:    "meshgunpowder",
	Summary: "Generate procedural explosive gunpowder keg, barrel stack, open powder keg, horn flask, naval magazine, and blasting detonator GLBs",
	Define:  mgpwDefine,
}

type mgpwOptions struct {
	Preset string
	Scale  float64
	Lit    bool
	Hoops  int
	Color  string
	Seed   int64
}

type mgpwReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Hoops     int        `json:"hoops"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mgpwResult struct {
	clikit.Result
	mgpwReport
}

func mgpwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		hoops   int
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgpwDefaultPreset, "gunpowder prop `style`: keg, stack, open, horn, magazine, or blasting")
	fs.Float64Var(&scale, "scale", mgpwDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.BoolVar(&lit, "lit", mgpwDefaultLit, "include lit glowing spark at the fuse tip")
	fs.IntVar(&hoops, "hoops", mgpwDefaultHoops, "number of metal barrel `hoops` (4 or 6)")
	fs.StringVar(&color, "color", mgpwDefaultColor, "barrel finish `color`: red, oak, charred, yellow, or naval")
	fs.Int64Var(&seed, "seed", mgpwDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gunpowder takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gunpowder needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "keg", "stack", "open", "horn", "magazine", "blasting":
		default:
			return clikit.Usagef("-style must be keg, stack, open, horn, magazine, or blasting, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if hoops != 4 && hoops != 6 {
			return clikit.Usagef("-hoops must be 4 or 6, got %d", hoops)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "red", "oak", "charred", "yellow", "naval":
		default:
			return clikit.Usagef("-color must be red, oak, charred, yellow, or naval, got %q", color)
		}

		opts := mgpwOptions{
			Preset: preset,
			Scale:  scale,
			Lit:    lit,
			Hoops:  hoops,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mgpwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgpwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgunpowder"},
			mgpwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, hoops=%d, lit=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Hoops, rep.Lit, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mgpwPalette holds RGB colors (0..1) and roughness/metallic values for a finish theme.
type mgpwPalette struct {
	staveRGB   [3]float64
	staveRough float64
	hoopRGB    [3]float64
	hoopRough  float64
	hoopMetal  float64
	rawOakRGB  [3]float64
	brassRGB   [3]float64
	powderRGB  [3]float64
	fuseRGB    [3]float64
	sparkRGB   [3]float64
	hornRGB    [3]float64
}

func mgpwPaletteFor(color string) mgpwPalette {
	base := mgpwPalette{
		rawOakRGB: [3]float64{0.46, 0.31, 0.19},
		brassRGB:  [3]float64{0.80, 0.63, 0.25},
		powderRGB: [3]float64{0.08, 0.08, 0.09},
		fuseRGB:   [3]float64{0.66, 0.56, 0.38},
		sparkRGB:  [3]float64{1.00, 0.56, 0.14},
		hornRGB:   [3]float64{0.78, 0.70, 0.53},
	}
	switch color {
	case "oak":
		base.staveRGB = [3]float64{0.43, 0.29, 0.17}
		base.staveRough = 0.78
		base.hoopRGB = [3]float64{0.21, 0.22, 0.24}
		base.hoopRough = 0.42
		base.hoopMetal = 0.86
	case "charred":
		base.staveRGB = [3]float64{0.16, 0.14, 0.12}
		base.staveRough = 0.86
		base.hoopRGB = [3]float64{0.30, 0.26, 0.23}
		base.hoopRough = 0.48
		base.hoopMetal = 0.82
	case "yellow":
		base.staveRGB = [3]float64{0.77, 0.56, 0.12}
		base.staveRough = 0.68
		base.hoopRGB = [3]float64{0.19, 0.20, 0.22}
		base.hoopRough = 0.38
		base.hoopMetal = 0.88
	case "naval":
		base.staveRGB = [3]float64{0.15, 0.25, 0.36}
		base.staveRough = 0.66
		base.hoopRGB = [3]float64{0.77, 0.47, 0.26}
		base.hoopRough = 0.32
		base.hoopMetal = 0.90
	default: // "red"
		base.staveRGB = [3]float64{0.65, 0.13, 0.11}
		base.staveRough = 0.70
		base.hoopRGB = [3]float64{0.72, 0.43, 0.24}
		base.hoopRough = 0.34
		base.hoopMetal = 0.88
	}
	return base
}

type mgpwVec3 struct {
	x, y, z float64
}

func (v mgpwVec3) add(o mgpwVec3) mgpwVec3 { return mgpwVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgpwVec3) sub(o mgpwVec3) mgpwVec3 { return mgpwVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgpwVec3) mul(s float64) mgpwVec3  { return mgpwVec3{v.x * s, v.y * s, v.z * s} }
func (v mgpwVec3) dot(o mgpwVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mgpwVec3) cross(o mgpwVec3) mgpwVec3 {
	return mgpwVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mgpwVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mgpwVec3) norm() mgpwVec3 {
	l := v.len()
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mgpwVec3{0, 1, 0}
	}
	return mgpwVec3{v.x / l, v.y / l, v.z / l}
}

func mgpwRotX(v mgpwVec3, a float64) mgpwVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mgpwVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mgpwRotY(v mgpwVec3, a float64) mgpwVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mgpwVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mgpwRotZ(v mgpwVec3, a float64) mgpwVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mgpwVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

type mgpwXform struct {
	pos mgpwVec3
	rx  float64
	ry  float64
	rz  float64
}

func (xf mgpwXform) point(p mgpwVec3) mgpwVec3 {
	p = mgpwRotX(p, xf.rx)
	p = mgpwRotZ(p, xf.rz)
	p = mgpwRotY(p, xf.ry)
	return p.add(xf.pos)
}

func (xf mgpwXform) dir(d mgpwVec3) mgpwVec3 {
	d = mgpwRotX(d, xf.rx)
	d = mgpwRotZ(d, xf.rz)
	d = mgpwRotY(d, xf.ry)
	return d.norm()
}

type mgpwRNG struct {
	state uint64
}

func mgpwNewRNG(seed int64) *mgpwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgpwRNG{state: s}
}

func (r *mgpwRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgpwRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mgpwRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mgpwSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mgpwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgpwSubmesh) addVertex(p, n mgpwVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgpwSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgpwSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// mgpwMeshSet groups all material submeshes for a gunpowder prop.
type mgpwMeshSet struct {
	stave  *mgpwSubmesh
	oakRaw *mgpwSubmesh
	hoop   *mgpwSubmesh
	brass  *mgpwSubmesh
	powder *mgpwSubmesh
	fuse   *mgpwSubmesh
	spark  *mgpwSubmesh
	horn   *mgpwSubmesh
}

func mgpwNewMeshSet() *mgpwMeshSet {
	return &mgpwMeshSet{
		stave:  &mgpwSubmesh{},
		oakRaw: &mgpwSubmesh{},
		hoop:   &mgpwSubmesh{},
		brass:  &mgpwSubmesh{},
		powder: &mgpwSubmesh{},
		fuse:   &mgpwSubmesh{},
		spark:  &mgpwSubmesh{},
		horn:   &mgpwSubmesh{},
	}
}

func (ms *mgpwMeshSet) allSubmeshes() []*mgpwSubmesh {
	return []*mgpwSubmesh{ms.stave, ms.oakRaw, ms.hoop, ms.brass, ms.powder, ms.fuse, ms.spark, ms.horn}
}

// mgpwAddBox adds an oriented rectangular prism centered at local (0,0,0) with extents (sx, sy, sz).
func mgpwAddBox(m *mgpwSubmesh, xf mgpwXform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n     mgpwVec3
		verts [4]mgpwVec3
	}{
		{mgpwVec3{0, 0, 1}, [4]mgpwVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{mgpwVec3{0, 0, -1}, [4]mgpwVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{mgpwVec3{1, 0, 0}, [4]mgpwVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{mgpwVec3{-1, 0, 0}, [4]mgpwVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{mgpwVec3{0, 1, 0}, [4]mgpwVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{mgpwVec3{0, -1, 0}, [4]mgpwVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		wn := xf.dir(f.n)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = m.addVertex(xf.point(f.verts[i]), wn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mgpwAddCylinder adds a cylinder or tapered frustum from p0 to p1.
func mgpwAddCylinder(m *mgpwSubmesh, p0, p1 mgpwVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h <= 1e-9 {
		return
	}
	up := axis.mul(1.0 / h)
	ref := mgpwVec3{1, 0, 0}
	if math.Abs(up.dot(ref)) > 0.9 {
		ref = mgpwVec3{0, 0, 1}
	}
	uAxis := up.cross(ref).norm()
	vAxis := up.cross(uAxis).norm()

	dr := r0 - r1
	slopeLen := math.Hypot(h, dr)
	nr := h / slopeLen
	ny := dr / slopeLen

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		n := radial.mul(nr).add(up.mul(ny)).norm()
		m.addVertex(p0.add(radial.mul(r0)), n, t, 0)
		m.addVertex(p1.add(radial.mul(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addQuad(i0, i2, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n := up.mul(-1)
		cIdx := m.addVertex(p0, n, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.mul(ca).add(vAxis.mul(sa))
			m.addVertex(p0.add(radial.mul(r0)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n := up
		cIdx := m.addVertex(p1, n, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.mul(ca).add(vAxis.mul(sa))
			m.addVertex(p1.add(radial.mul(r1)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mgpwAddSphere adds an ellipsoid centered at center with radii (rx, ry, rz) and optional organic bump.
func mgpwAddSphere(m *mgpwSubmesh, center mgpwVec3, rx, ry, rz float64, rings, segs int, bumpAmp float64, bumpFreq float64) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	baseIdx := uint32(len(m.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			scale := 1.0
			if bumpAmp > 0 {
				scale += bumpAmp * math.Sin(theta*bumpFreq+phi*2.3) * math.Cos(phi*bumpFreq*0.7) * sp
			}
			px := center.x + rx*sp*ct*scale
			py := center.y + ry*cp*scale
			pz := center.z + rz*sp*st*scale
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			m.addVertex(mgpwVec3{px, py, pz}, mgpwVec3{nx, ny, nz}.norm(), u, v)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			m.addQuad(a, b, d, c)
		}
	}
}

// mgpwAddTube sweeps a circular cross-section along a 3D polyline with per-point radii.
// If braidAmp > 0, applies helical rope-braid modulation along the tube.
func mgpwAddTube(m *mgpwSubmesh, pts []mgpwVec3, radii []float64, segs int, braidAmp float64, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 5 {
		segs = 5
	}

	tangents := make([]mgpwVec3, nPts)
	for i := 0; i < nPts; i++ {
		var d mgpwVec3
		switch {
		case i == 0:
			d = pts[1].sub(pts[0])
		case i == nPts-1:
			d = pts[nPts-1].sub(pts[nPts-2])
		default:
			d = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = d.norm()
	}

	// Parallel transport frames along the curve to prevent twist artifacts.
	normals := make([]mgpwVec3, nPts)
	binormals := make([]mgpwVec3, nPts)
	ref := mgpwVec3{0, 1, 0}
	if math.Abs(tangents[0].dot(ref)) > 0.9 {
		ref = mgpwVec3{1, 0, 0}
	}
	normals[0] = tangents[0].cross(ref).norm()
	binormals[0] = tangents[0].cross(normals[0]).norm()

	for i := 1; i < nPts; i++ {
		prevN := normals[i-1]
		t := tangents[i]
		proj := prevN.sub(t.mul(prevN.dot(t)))
		if proj.len() < 1e-6 {
			r := mgpwVec3{1, 0, 0}
			if math.Abs(t.dot(r)) > 0.9 {
				r = mgpwVec3{0, 0, 1}
			}
			normals[i] = t.cross(r).norm()
		} else {
			normals[i] = proj.norm()
		}
		binormals[i] = t.cross(normals[i]).norm()
	}

	baseIdx := uint32(len(m.positions))
	arc := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arc += pts[i].sub(pts[i-1]).len()
		}
		vCoord := arc * 4.0
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			r := radii[i]
			if braidAmp > 0 {
				r *= 1.0 + braidAmp*math.Sin(ang*3.0+arc*42.0)
			}
			dir := normals[i].mul(math.Cos(ang)).add(binormals[i].mul(math.Sin(ang)))
			p := pts[i].add(dir.mul(r))
			m.addVertex(p, dir.norm(), uCoord, vCoord)
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			m.addQuad(a, b, d, c)
		}
	}

	if capStart && radii[0] > 1e-6 {
		n := tangents[0].mul(-1)
		cIdx := m.addVertex(pts[0], n, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			dir := normals[0].mul(math.Cos(ang)).add(binormals[0].mul(math.Sin(ang)))
			m.addVertex(pts[0].add(dir.mul(radii[0])), n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.addTri(cIdx, ring+uint32(j+1), ring+uint32(j))
		}
	}

	if capEnd && radii[nPts-1] > 1e-6 {
		last := nPts - 1
		n := tangents[last]
		cIdx := m.addVertex(pts[last], n, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			dir := normals[last].mul(math.Cos(ang)).add(binormals[last].mul(math.Sin(ang)))
			m.addVertex(pts[last].add(dir.mul(radii[last])), n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.addTri(cIdx, ring+uint32(j), ring+uint32(j+1))
		}
	}
}

// mgpwBarrelRadius returns the bulged stave radius at normalized height t in [0, 1].
func mgpwBarrelRadius(rEnd, rBelly, t float64) float64 {
	u := 2.0*t - 1.0 // -1 at bottom, 0 at belly, +1 at top
	bulge := 1.0 - u*u
	return rEnd + (rBelly-rEnd)*math.Pow(math.Max(bulge, 0), 0.85)
}

// mgpwAddKeg constructs an oak gunpowder barrel with recessed heads, stave fluting, metal hoops,
// rivets, and optional bung plug. Local origin is at bottom center (0, 0, 0) up to (0, height, 0).
func mgpwAddKeg(ms *mgpwMeshSet, xf mgpwXform, height, rEnd, rBelly float64, hoops int, openTop bool, withBung bool, rng *mgpwRNG) {
	const (
		staves = 20
		rings  = 12
	)
	staveRib := 0.0045
	wallThick := 0.024
	recess := 0.032

	// Outer bulged stave shell.
	baseIdx := uint32(len(ms.stave.positions))
	for j := 0; j <= rings; j++ {
		t := float64(j) / float64(rings)
		y := t * height
		rBase := mgpwBarrelRadius(rEnd, rBelly, t)
		// Compute vertical slope for smooth outward normal.
		dt := 0.01
		t0 := math.Max(0, t-dt)
		t1 := math.Min(1, t+dt)
		drdy := (mgpwBarrelRadius(rEnd, rBelly, t1) - mgpwBarrelRadius(rEnd, rBelly, t0)) / ((t1 - t0) * height)

		for i := 0; i <= staves*2; i++ {
			u := float64(i) / float64(staves*2)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Subtle concave groove at stave seams.
			seam := math.Abs(math.Sin(ang * float64(staves) * 0.5))
			r := rBase - staveRib*(1.0-seam)
			lp := mgpwVec3{r * ca, y, r * sa}
			ln := mgpwVec3{ca, -drdy, sa}.norm()
			ms.stave.addVertex(xf.point(lp), xf.dir(ln), u*4.0, t*2.0)
		}
	}
	stride := uint32(staves*2 + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < staves*2; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			ms.stave.addQuad(a, c, d, b)
		}
	}

	// Bottom chime rim and recessed wooden head.
	mgpwAddBarrelRim(ms.stave, xf, 0, rEnd, rEnd-wallThick, false, staves*2)
	mgpwAddBarrelInnerWall(ms.stave, xf, 0, recess, rEnd-wallThick, staves*2)
	mgpwAddDisk(ms.oakRaw, xf, recess, rEnd-wallThick+0.002, false, staves)

	// Top chime rim, inner wall, and either sealed lid or open interior.
	mgpwAddBarrelRim(ms.stave, xf, height, rEnd, rEnd-wallThick, true, staves*2)
	if openTop {
		// Visible hollow interior down to powder level.
		innerDepth := height * 0.28
		mgpwAddBarrelInnerWall(ms.stave, xf, height-innerDepth, height, rEnd-wallThick, staves*2)
	} else {
		mgpwAddBarrelInnerWall(ms.stave, xf, height-recess, height, rEnd-wallThick, staves*2)
		mgpwAddDisk(ms.oakRaw, xf, height-recess, rEnd-wallThick+0.002, true, staves)
		if withBung {
			bungX := rEnd * 0.34
			bungZ := rEnd * 0.12
			p0 := xf.point(mgpwVec3{bungX, height - recess - 0.005, bungZ})
			p1 := xf.point(mgpwVec3{bungX, height - recess + 0.022, bungZ})
			mgpwAddCylinder(ms.oakRaw, p0, p1, 0.030, 0.024, 12, false, true)
			// Brass reinforcement collar around bung.
			c0 := xf.point(mgpwVec3{bungX, height - recess - 0.002, bungZ})
			c1 := xf.point(mgpwVec3{bungX, height - recess + 0.008, bungZ})
			mgpwAddCylinder(ms.brass, c0, c1, 0.036, 0.034, 12, false, true)
		}
	}

	// Metal hoops hugging the barrel profile.
	var hoopTs []float64
	if hoops == 6 {
		hoopTs = []float64{0.07, 0.23, 0.41, 0.59, 0.77, 0.93}
	} else {
		hoopTs = []float64{0.08, 0.32, 0.68, 0.92}
	}
	hoopH := 0.036
	hoopThick := 0.008
	for _, ht := range hoopTs {
		yCenter := ht * height
		y0 := yCenter - hoopH*0.5
		y1 := yCenter + hoopH*0.5
		r0 := mgpwBarrelRadius(rEnd, rBelly, math.Max(0, y0/height)) + 0.002
		r1 := mgpwBarrelRadius(rEnd, rBelly, math.Min(1, y1/height)) + 0.002
		mgpwAddHoopBand(ms.hoop, xf, y0, y1, r0, r1, hoopThick, 32)

		// Add small rivets along each hoop.
		rivetAngle := rng.rangeF(0, 2*math.Pi)
		rMid := 0.5*(r0+r1) + hoopThick + 0.002
		for k := 0; k < 2; k++ {
			a := rivetAngle + float64(k)*0.16
			rp := xf.point(mgpwVec3{rMid * math.Cos(a), yCenter, rMid * math.Sin(a)})
			mgpwAddSphere(ms.hoop, rp, 0.0055, 0.0055, 0.0055, 5, 8, 0, 0)
		}
	}
}

func mgpwAddBarrelRim(m *mgpwSubmesh, xf mgpwXform, y, rOut, rIn float64, faceUp bool, segs int) {
	ny := -1.0
	if faceUp {
		ny = 1.0
	}
	wn := xf.dir(mgpwVec3{0, ny, 0})
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(xf.point(mgpwVec3{rIn * ca, y, rIn * sa}), wn, u, 0)
		m.addVertex(xf.point(mgpwVec3{rOut * ca, y, rOut * sa}), wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		if faceUp {
			m.addQuad(i0, i2, i3, i1)
		} else {
			m.addQuad(i0, i1, i3, i2)
		}
	}
}

func mgpwAddBarrelInnerWall(m *mgpwSubmesh, xf mgpwXform, y0, y1, r float64, segs int) {
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		wn := xf.dir(mgpwVec3{-ca, 0, -sa})
		m.addVertex(xf.point(mgpwVec3{r * ca, y0, r * sa}), wn, u, 0)
		m.addVertex(xf.point(mgpwVec3{r * ca, y1, r * sa}), wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addQuad(i0, i2, i3, i1)
	}
}

func mgpwAddDisk(m *mgpwSubmesh, xf mgpwXform, y, r float64, faceUp bool, segs int) {
	ny := -1.0
	if faceUp {
		ny = 1.0
	}
	wn := xf.dir(mgpwVec3{0, ny, 0})
	cIdx := m.addVertex(xf.point(mgpwVec3{0, y, 0}), wn, 0.5, 0.5)
	ring := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(xf.point(mgpwVec3{r * ca, y, r * sa}), wn, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		if faceUp {
			m.addTri(cIdx, ring+uint32(i+1), ring+uint32(i))
		} else {
			m.addTri(cIdx, ring+uint32(i), ring+uint32(i+1))
		}
	}
}

func mgpwAddHoopBand(m *mgpwSubmesh, xf mgpwXform, y0, y1, r0, r1, thick float64, segs int) {
	// Outer cylindrical face.
	ro0, ro1 := r0+thick, r1+thick
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		wn := xf.dir(mgpwVec3{ca, 0, sa})
		m.addVertex(xf.point(mgpwVec3{ro0 * ca, y0, ro0 * sa}), wn, u*2, 0)
		m.addVertex(xf.point(mgpwVec3{ro1 * ca, y1, ro1 * sa}), wn, u*2, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		m.addQuad(i0, i0+1, i0+3, i0+2)
	}
	// Top and bottom band rims so hoops have clean thickness.
	mgpwAddBarrelRim(m, xf, y1, ro1, r1, true, segs)
	mgpwAddBarrelRim(m, xf, y0, ro0, r0, false, segs)
}

// mgpwAddSpark builds a bright emissive ember core with radiating spark spikes at tip.
func mgpwAddSpark(m *mgpwSubmesh, tip mgpwVec3, radius float64, rng *mgpwRNG) {
	mgpwAddSphere(m, tip, radius, radius, radius, 6, 10, 0.14, 5.0)
	// Radiating spark needles.
	rays := 9
	for i := 0; i < rays; i++ {
		theta := float64(i)/float64(rays)*2*math.Pi + rng.rangeF(-0.2, 0.2)
		elev := rng.rangeF(-0.45, 0.95)
		dir := mgpwVec3{math.Cos(theta) * math.Cos(elev), math.Sin(elev), math.Sin(theta) * math.Cos(elev)}.norm()
		length := radius * rng.rangeF(1.8, 3.3)
		p0 := tip.add(dir.mul(radius * 0.4))
		p1 := tip.add(dir.mul(length))
		mgpwAddCylinder(m, p0, p1, radius*0.24, radius*0.03, 5, false, true)
	}
}

// mgpwAddPowderMound creates a granular black-powder cone plus scattered small granules on y=groundY.
func mgpwAddPowderMound(m *mgpwSubmesh, center mgpwVec3, radius, height float64, rng *mgpwRNG) {
	const (
		rings = 6
		segs  = 18
	)
	baseIdx := uint32(len(m.positions))
	for j := 0; j <= rings; j++ {
		t := float64(j) / float64(rings) // 0 at base perimeter, 1 at peak
		r := radius * (1.0 - t)
		y := height * math.Pow(t, 0.82)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ripple := 1.0 + 0.10*math.Sin(ang*5.0+t*4.0) + 0.06*math.Cos(ang*9.0)
			if t > 0.95 {
				ripple = 1.0
			}
			px := center.x + r*math.Cos(ang)*ripple
			pz := center.z + r*math.Sin(ang)*ripple
			py := center.y + y
			n := mgpwVec3{math.Cos(ang) * height, radius, math.Sin(ang) * height}.norm()
			if t > 0.95 {
				n = mgpwVec3{0, 1, 0}
			}
			m.addVertex(mgpwVec3{px, py, pz}, n, u, t)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			m.addQuad(a, c, d, b)
		}
	}
	// Scattered granular clumps around mound.
	for k := 0; k < 6; k++ {
		ang := rng.rangeF(0, 2*math.Pi)
		dist := radius * rng.rangeF(0.85, 1.45)
		gr := radius * rng.rangeF(0.08, 0.16)
		gh := gr * 0.45
		gx := center.x + math.Cos(ang)*dist
		gz := center.z + math.Sin(ang)*dist
		mgpwAddSphere(m, mgpwVec3{gx, center.y + gh*0.5, gz}, gr, gh, gr, 4, 7, 0.15, 4.0)
	}
}

// mgpwBuildKeg builds the classic explosive gunpowder keg preset.
func mgpwBuildKeg(ms *mgpwMeshSet, opts mgpwOptions, rng *mgpwRNG) {
	height := 0.74
	rEnd := 0.25
	rBelly := 0.315
	yaw := rng.rangeF(-0.25, 0.25)
	xf := mgpwXform{ry: yaw}
	mgpwAddKeg(ms, xf, height, rEnd, rBelly, opts.Hoops, false, true, rng)

	// Protruding braided hemp fuse emerging from top bung.
	bungLocal := mgpwVec3{rEnd * 0.34, height - 0.014, rEnd * 0.12}
	fusePts := make([]mgpwVec3, 10)
	fuseRad := make([]float64, 10)
	for i := 0; i < 10; i++ {
		t := float64(i) / 9.0
		lp := mgpwVec3{
			bungLocal.x + 0.17*t + 0.05*math.Sin(t*math.Pi),
			bungLocal.y + 0.22*math.Sin(t*math.Pi*0.72) - 0.04*t*t,
			bungLocal.z + 0.08*t + 0.03*math.Sin(t*math.Pi*1.4),
		}
		fusePts[i] = xf.point(lp)
		fuseRad[i] = 0.011 * (1.0 - 0.12*t)
	}
	mgpwAddTube(ms.fuse, fusePts, fuseRad, 10, 0.14, true, true)

	if opts.Lit {
		mgpwAddSpark(ms.spark, fusePts[len(fusePts)-1], 0.024, rng)
	}

	// Spilled black-powder mound near barrel base.
	moundPos := xf.point(mgpwVec3{rBelly + 0.08, 0, 0.12})
	mgpwAddPowderMound(ms.powder, moundPos, 0.16, 0.065, rng)
}

// mgpwBuildStack builds a pyramidal cluster of 3 gunpowder kegs lashed on a wooden pallet.
func mgpwBuildStack(ms *mgpwMeshSet, opts mgpwOptions, rng *mgpwRNG) {
	// Wooden shipping pallet grounded at y=0.
	palletW := 1.18
	palletD := 0.88
	runnerH := 0.065
	deckH := 0.028
	deckY := runnerH + deckH*0.5

	for _, rx := range []float64{-0.48, 0.0, 0.48} {
		mgpwAddBox(ms.oakRaw, mgpwXform{pos: mgpwVec3{rx, runnerH * 0.5, 0}}, 0.09, runnerH, palletD)
	}
	for i := 0; i < 5; i++ {
		z := -0.35 + float64(i)*0.175
		mgpwAddBox(ms.oakRaw, mgpwXform{pos: mgpwVec3{0, deckY, z}}, palletW, deckH, 0.14)
	}
	topY := runnerH + deckH

	// 3 horizontal kegs stacked in a 2+1 pyramid.
	kegLen := 0.72
	rEnd := 0.23
	rBelly := 0.285
	sepX := rBelly * 2.04
	bottomCY := topY + rBelly - 0.005

	// Wooden cradle chocks preventing bottom barrels from rolling.
	for _, cx := range []float64{-sepX*0.5 - rBelly*0.82, sepX*0.5 + rBelly*0.82} {
		mgpwAddBox(ms.oakRaw, mgpwXform{pos: mgpwVec3{cx, topY + 0.032, 0}}, 0.07, 0.064, kegLen*0.78)
	}

	// Bottom-left and bottom-right kegs (rotated onto side along Z).
	for i, bx := range []float64{-sepX * 0.5, sepX * 0.5} {
		yawJitter := rng.rangeF(-0.04, 0.04)
		xf := mgpwXform{
			pos: mgpwVec3{bx, bottomCY, -kegLen * 0.5},
			rx:  math.Pi * 0.5,
			ry:  yawJitter,
		}
		mgpwAddKeg(ms, xf, kegLen, rEnd, rBelly, opts.Hoops, false, i == 0, rng)
	}

	// Top keg nested in the saddle between the bottom two.
	topCY := bottomCY + math.Sqrt(math.Max(0.01, (2*rBelly)*(2*rBelly)-(sepX*0.5)*(sepX*0.5))) - 0.012
	topXF := mgpwXform{
		pos: mgpwVec3{0, topCY, -kegLen * 0.5},
		rx:  math.Pi * 0.5,
		ry:  rng.rangeF(-0.03, 0.03),
	}
	mgpwAddKeg(ms, topXF, kegLen, rEnd, rBelly, opts.Hoops, false, true, rng)

	// Hemp lashing ropes binding the pyramid to the pallet.
	for _, lz := range []float64{-0.20, 0.20} {
		lashPts := []mgpwVec3{
			{-palletW * 0.46, topY + 0.01, lz},
			{-sepX*0.5 - rBelly*0.95, bottomCY + 0.02, lz},
			{-rBelly * 0.92, topCY + rBelly*0.58, lz},
			{0, topCY + rBelly + 0.022, lz},
			{rBelly * 0.92, topCY + rBelly*0.58, lz},
			{sepX*0.5 + rBelly*0.95, bottomCY + 0.02, lz},
			{palletW * 0.46, topY + 0.01, lz},
		}
		lashRad := make([]float64, len(lashPts))
		for i := range lashRad {
			lashRad[i] = 0.013
		}
		mgpwAddTube(ms.fuse, lashPts, lashRad, 8, 0.16, true, true)
	}

	// Trailing fuse rope emerging from the top keg front head down to the front edge.
	fusePts := []mgpwVec3{
		{0.05, topCY + 0.04, kegLen*0.5 - 0.02},
		{0.11, topCY + 0.08, kegLen*0.5 + 0.12},
		{0.18, topCY - 0.08, kegLen*0.5 + 0.22},
		{0.24, bottomCY - 0.05, kegLen*0.5 + 0.26},
		{0.31, topY + 0.02, palletD*0.5 + 0.16},
	}
	fuseRad := []float64{0.011, 0.011, 0.010, 0.010, 0.009}
	mgpwAddTube(ms.fuse, fusePts, fuseRad, 10, 0.14, true, true)
	if opts.Lit {
		mgpwAddSpark(ms.spark, fusePts[len(fusePts)-1], 0.024, rng)
	}

	// Small spilled black-powder patch beside the pallet.
	mgpwAddPowderMound(ms.powder, mgpwVec3{-0.46, 0, palletD*0.5 + 0.14}, 0.14, 0.05, rng)
}

// mgpwBuildOpen builds an unsealed upright oak powder keg brim-full of black powder with a brass scoop.
func mgpwBuildOpen(ms *mgpwMeshSet, opts mgpwOptions, rng *mgpwRNG) {
	height := 0.72
	rEnd := 0.26
	rBelly := 0.32
	xf := mgpwXform{ry: rng.rangeF(-0.2, 0.2)}
	mgpwAddKeg(ms, xf, height, rEnd, rBelly, opts.Hoops, true, false, rng)

	// Brim-full heaped granular black powder inside the open barrel top.
	innerR := rEnd - 0.024
	powderBaseY := height - 0.045
	mgpwAddPowderMound(ms.powder, mgpwVec3{0, powderBaseY, 0}, innerR, 0.11, rng)
	// Extra bumpy powder crest to look rich and full.
	mgpwAddSphere(ms.powder, mgpwVec3{0, powderBaseY + 0.025, 0}, innerR*0.92, 0.065, innerR*0.92, 8, 16, 0.10, 6.0)

	// Brass loading scoop thrust into the black powder heap at an angle.
	scoopXF := mgpwXform{
		pos: mgpwVec3{0.04, height + 0.03, 0.02},
		rx:  0.42,
		ry:  0.55,
		rz:  -0.38,
	}
	// Scoop bowl: open half-trough built from curved shell + back endcap.
	mgpwAddBrassScoop(ms.brass, ms.oakRaw, scoopXF)

	// Removed circular wooden barrel lid leaning against the side of the keg.
	lidR := rEnd - 0.020
	lidXF := mgpwXform{
		pos: mgpwVec3{rBelly + 0.11, lidR * 0.94, -0.06},
		ry:  -0.25,
		rz:  1.24,
	}
	mgpwAddCylinder(ms.oakRaw, lidXF.point(mgpwVec3{0, -0.015, 0}), lidXF.point(mgpwVec3{0, 0.015, 0}), lidR, lidR, 20, true, true)
	// Lid cross-batten cleat.
	mgpwAddBox(ms.stave, lidXF, lidR*1.4, 0.042, 0.075)

	// Spilled black-powder mound at the keg base.
	mgpwAddPowderMound(ms.powder, mgpwVec3{-rBelly - 0.09, 0, 0.16}, 0.18, 0.065, rng)

	// Short coiled spare fuse resting beside the keg.
	fusePts := []mgpwVec3{
		{-rBelly - 0.04, 0.014, -0.18},
		{-rBelly - 0.16, 0.016, -0.10},
		{-rBelly - 0.22, 0.022, 0.02},
		{-rBelly - 0.14, 0.035, 0.10},
	}
	fuseRad := []float64{0.010, 0.010, 0.010, 0.009}
	mgpwAddTube(ms.fuse, fusePts, fuseRad, 9, 0.14, true, true)
	if opts.Lit {
		mgpwAddSpark(ms.spark, fusePts[len(fusePts)-1], 0.021, rng)
	}
}

func mgpwAddBrassScoop(brass, wood *mgpwSubmesh, xf mgpwXform) {
	// Half-cylinder scoop trough along local +Z.
	const (
		segs = 12
		lenZ = 0.18
		rad  = 0.044
		thk  = 0.005
	)
	baseIdx := uint32(len(brass.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := math.Pi + u*math.Pi // bottom half trough (-X through -Y to +X)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ro := rad + thk
		// Outer curve
		p0 := xf.point(mgpwVec3{ro * ca, ro * sa, -lenZ * 0.5})
		p1 := xf.point(mgpwVec3{ro * ca, ro * sa, lenZ * 0.5})
		nOut := xf.dir(mgpwVec3{ca, sa, 0})
		brass.addVertex(p0, nOut, u, 0)
		brass.addVertex(p1, nOut, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		brass.addQuad(i0, i0+2, i0+3, i0+1)
	}
	// Inner trough surface.
	inIdx := uint32(len(brass.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := math.Pi + u*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := xf.point(mgpwVec3{rad * ca, rad * sa, -lenZ * 0.5})
		p1 := xf.point(mgpwVec3{rad * ca, rad * sa, lenZ * 0.5})
		nIn := xf.dir(mgpwVec3{-ca, -sa, 0})
		brass.addVertex(p0, nIn, u, 0)
		brass.addVertex(p1, nIn, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := inIdx + uint32(i*2)
		brass.addQuad(i0, i0+1, i0+3, i0+2)
	}
	// Back cap of scoop + brass ferrule + turned oak handle.
	mgpwAddCylinder(brass, xf.point(mgpwVec3{0, -rad * 0.25, -lenZ * 0.52}), xf.point(mgpwVec3{0, -rad * 0.25, -lenZ * 0.45}), rad*0.92, rad*0.92, 12, true, true)
	mgpwAddCylinder(brass, xf.point(mgpwVec3{0, -rad * 0.1, -lenZ * 0.52}), xf.point(mgpwVec3{0, -rad * 0.1, -lenZ * 0.85}), 0.016, 0.013, 10, true, true)
	mgpwAddCylinder(wood, xf.point(mgpwVec3{0, -rad * 0.1, -lenZ * 0.84}), xf.point(mgpwVec3{0, -rad * 0.1, -lenZ * 1.48}), 0.015, 0.018, 10, true, true)
}

// mgpwBuildHorn builds a carved curved cow-horn & brass powder flask with cork stopper and strap on an oak plank.
func mgpwBuildHorn(ms *mgpwMeshSet, opts mgpwOptions, rng *mgpwRNG) {
	// Weathered oak display plank resting on y=0.
	plankW := 0.72
	plankH := 0.042
	plankD := 0.34
	mgpwAddBox(ms.oakRaw, mgpwXform{pos: mgpwVec3{0, plankH * 0.5, 0}}, plankW, plankH, plankD)
	// Decorative iron corner nail studs on plank.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgpwAddSphere(ms.hoop, mgpwVec3{sx * (plankW*0.5 - 0.045), plankH + 0.004, sz * (plankD*0.5 - 0.04)}, 0.009, 0.005, 0.009, 5, 8, 0, 0)
		}
	}
	// Two small oak cradle cleats supporting the horn.
	mgpwAddBox(ms.stave, mgpwXform{pos: mgpwVec3{-0.11, plankH + 0.022, 0.01}}, 0.045, 0.044, 0.12)
	mgpwAddBox(ms.stave, mgpwXform{pos: mgpwVec3{0.10, plankH + 0.018, -0.02}}, 0.04, 0.036, 0.09)

	// Curved tapering cow-horn body swept along a graceful 3D arc.
	const hornSteps = 18
	hornPts := make([]mgpwVec3, hornSteps)
	hornRad := make([]float64, hornSteps)
	for i := 0; i < hornSteps; i++ {
		t := float64(i) / float64(hornSteps-1)
		x := -0.22 + 0.44*t
		y := plankH + 0.095 - 0.028*math.Sin(t*math.Pi*0.75) + 0.075*math.Pow(t, 2.1)
		z := 0.05*math.Sin(t*math.Pi*1.15) - 0.02*t
		hornPts[i] = mgpwVec3{x, y, z}
		// Broad butt tapering smoothly to narrow spout neck.
		hornRad[i] = 0.068*math.Pow(1.0-t, 0.72) + 0.015
	}
	mgpwAddTube(ms.horn, hornPts, hornRad, 18, 0, true, true)

	// Ornate brass butt cap with domed boss and lanyard ring.
	buttDir := hornPts[0].sub(hornPts[1]).norm()
	mgpwAddCylinder(ms.brass, hornPts[0].sub(buttDir.mul(0.012)), hornPts[0].add(buttDir.mul(0.024)), hornRad[0]*1.04, hornRad[0]*0.96, 18, true, true)
	mgpwAddSphere(ms.brass, hornPts[0].add(buttDir.mul(0.024)), hornRad[0]*0.65, hornRad[0]*0.65, hornRad[0]*0.65, 8, 14, 0, 0)
	buttRingPos := hornPts[0].add(buttDir.mul(0.062))
	mgpwAddSphere(ms.brass, buttRingPos, 0.014, 0.014, 0.014, 6, 10, 0, 0)

	// Mid-body decorative brass collar band.
	mid := hornSteps / 2
	midDir := hornPts[mid+1].sub(hornPts[mid-1]).norm()
	mgpwAddCylinder(ms.brass, hornPts[mid].sub(midDir.mul(0.014)), hornPts[mid].add(midDir.mul(0.014)), hornRad[mid]*1.08, hornRad[mid]*1.06, 18, true, true)

	// Stepped brass pouring nozzle collar + cork stopper at spout tip.
	last := hornSteps - 1
	tipDir := hornPts[last].sub(hornPts[last-1]).norm()
	nozzleEnd := hornPts[last].add(tipDir.mul(0.055))
	mgpwAddCylinder(ms.brass, hornPts[last].sub(tipDir.mul(0.012)), nozzleEnd, hornRad[last]*1.18, hornRad[last]*0.82, 16, true, true)
	// Cork stopper fitted into the brass nozzle.
	corkEnd := nozzleEnd.add(tipDir.mul(0.042))
	mgpwAddCylinder(ms.oakRaw, nozzleEnd.sub(tipDir.mul(0.005)), corkEnd, hornRad[last]*0.66, hornRad[last]*0.82, 12, true, true)
	mgpwAddSphere(ms.brass, corkEnd.add(tipDir.mul(0.008)), 0.009, 0.009, 0.009, 5, 8, 0, 0)

	// Looped leather carrying strap draped from butt cap to spout collar onto the plank.
	strapPts := []mgpwVec3{
		buttRingPos,
		{buttRingPos.x - 0.02, plankH + 0.055, 0.11},
		{-0.06, plankH + 0.016, 0.14},
		{0.10, plankH + 0.018, 0.12},
		{hornPts[last-1].x, plankH + 0.065, 0.06},
		hornPts[last-1],
	}
	strapRad := []float64{0.008, 0.009, 0.009, 0.009, 0.008, 0.008}
	mgpwAddTube(ms.fuse, strapPts, strapRad, 8, 0.06, true, true)

	// Small brass powder measure cup and spilled black-powder pile on the plank.
	mgpwAddCylinder(ms.brass, mgpwVec3{0.23, plankH, -0.09}, mgpwVec3{0.23, plankH + 0.048, -0.09}, 0.022, 0.026, 14, true, true)
	mgpwAddPowderMound(ms.powder, mgpwVec3{0.20, plankH, 0.07}, 0.075, 0.028, rng)

	// Optional slow-match ember resting on plank edge when lit=true.
	matchPts := []mgpwVec3{
		{-0.26, plankH + 0.010, -0.11},
		{-0.15, plankH + 0.012, -0.12},
		{-0.04, plankH + 0.015, -0.10},
	}
	matchRad := []float64{0.007, 0.007, 0.006}
	mgpwAddTube(ms.fuse, matchPts, matchRad, 8, 0.14, true, true)
	if opts.Lit {
		mgpwAddSpark(ms.spark, matchPts[len(matchPts)-1], 0.016, rng)
	}
}

// mgpwBuildMagazine builds a ship's copper-strapped naval gunpowder chest flanked by 2 strapped kegs.
func mgpwBuildMagazine(ms *mgpwMeshSet, opts mgpwOptions, rng *mgpwRNG) {
	// Heavy naval magazine chest centered at origin.
	chestW := 0.92
	chestH := 0.56
	chestD := 0.54
	lidH := 0.11
	baseH := chestH - lidH

	// Skids underneath chest so it sits cleanly off deck.
	for _, sz := range []float64{-chestD * 0.36, chestD * 0.36} {
		mgpwAddBox(ms.oakRaw, mgpwXform{pos: mgpwVec3{0, 0.025, sz}}, chestW*0.96, 0.05, 0.08)
	}
	bodyBottomY := 0.05
	// Main timber chest body.
	mgpwAddBox(ms.stave, mgpwXform{pos: mgpwVec3{0, bodyBottomY + baseH*0.5, 0}}, chestW, baseH, chestD)
	// Slightly overhanging beveled lid.
	mgpwAddBox(ms.stave, mgpwXform{pos: mgpwVec3{0, bodyBottomY + baseH + lidH*0.45, 0}}, chestW+0.03, lidH*0.9, chestD+0.03)
	mgpwAddBox(ms.oakRaw, mgpwXform{pos: mgpwVec3{0, bodyBottomY + baseH + lidH*0.92, 0}}, chestW-0.06, lidH*0.32, chestD-0.08)

	// Copper/iron reinforcement straps around the chest (density follows opts.Hoops).
	strapCount := 2
	if opts.Hoops == 6 {
		strapCount = 3
	}
	for i := 0; i < strapCount; i++ {
		t := 0.5
		if strapCount > 1 {
			t = float64(i) / float64(strapCount-1)
		}
		sx := -chestW*0.36 + t*(chestW*0.72)
		mgpwAddBox(ms.hoop, mgpwXform{pos: mgpwVec3{sx, bodyBottomY + baseH*0.5, 0}}, 0.052, baseH+0.01, chestD+0.022)
		mgpwAddBox(ms.hoop, mgpwXform{pos: mgpwVec3{sx, bodyBottomY + baseH + lidH*0.55, 0}}, 0.052, lidH+0.015, chestD+0.048)
	}
	// Horizontal rim band at chest/lid seam.
	mgpwAddBox(ms.hoop, mgpwXform{pos: mgpwVec3{0, bodyBottomY + baseH, 0}}, chestW+0.042, 0.035, chestD+0.042)

	// Heavy brass lockplate and hasp on front face.
	mgpwAddBox(ms.brass, mgpwXform{pos: mgpwVec3{0, bodyBottomY + baseH - 0.04, chestD*0.5 + 0.018}}, 0.14, 0.14, 0.022)
	mgpwAddBox(ms.brass, mgpwXform{pos: mgpwVec3{0, bodyBottomY + baseH + 0.02, chestD*0.5 + 0.030}}, 0.05, 0.13, 0.018)

	// Twin side brass carrying handles.
	for _, side := range []float64{-1, 1} {
		hx := side * (chestW*0.5 + 0.025)
		hy := bodyBottomY + baseH*0.58
		mgpwAddBox(ms.brass, mgpwXform{pos: mgpwVec3{side * (chestW*0.5 + 0.01), hy, 0}}, 0.02, 0.09, 0.14)
		mgpwAddCylinder(ms.brass, mgpwVec3{hx, hy - 0.03, -0.06}, mgpwVec3{hx, hy - 0.03, 0.06}, 0.012, 0.012, 10, true, true)
	}

	// Flanking upright strapped gunpowder kegs on left and right.
	kegH := 0.68
	kegREnd := 0.22
	kegRBelly := 0.275
	leftX := -chestW*0.5 - kegRBelly - 0.09
	rightX := chestW*0.5 + kegRBelly + 0.09

	mgpwAddKeg(ms, mgpwXform{pos: mgpwVec3{leftX, 0, 0.04}, ry: rng.rangeF(-0.4, 0.4)}, kegH, kegREnd, kegRBelly, opts.Hoops, false, true, rng)
	rightXF := mgpwXform{pos: mgpwVec3{rightX, 0, -0.03}, ry: rng.rangeF(-0.4, 0.4)}
	mgpwAddKeg(ms, rightXF, kegH, kegREnd, kegRBelly, opts.Hoops, false, true, rng)

	// Fuse emerging from right keg.
	fusePts := []mgpwVec3{
		rightXF.point(mgpwVec3{kegREnd * 0.34, kegH - 0.015, kegREnd * 0.12}),
		rightXF.point(mgpwVec3{kegREnd*0.34 + 0.06, kegH + 0.10, kegREnd*0.12 + 0.05}),
		rightXF.point(mgpwVec3{kegREnd*0.34 + 0.14, kegH + 0.12, kegREnd*0.12 + 0.10}),
		rightXF.point(mgpwVec3{kegREnd*0.34 + 0.19, kegH + 0.06, kegREnd*0.12 + 0.15}),
	}
	fuseRad := []float64{0.010, 0.010, 0.010, 0.009}
	mgpwAddTube(ms.fuse, fusePts, fuseRad, 9, 0.14, true, true)
	if opts.Lit {
		mgpwAddSpark(ms.spark, fusePts[len(fusePts)-1], 0.022, rng)
	}

	// Spilled powder mound in front of the magazine chest.
	mgpwAddPowderMound(ms.powder, mgpwVec3{-0.18, 0, chestD*0.5 + 0.15}, 0.15, 0.05, rng)
}

// mgpwBuildBlasting builds a western mine explosive keg wired to a T-handle wooden plunger detonator box.
func mgpwBuildBlasting(ms *mgpwMeshSet, opts mgpwOptions, rng *mgpwRNG) {
	// Left: upright explosive keg with top blasting cap.
	kegX := -0.44
	kegH := 0.72
	rEnd := 0.24
	rBelly := 0.30
	kegXF := mgpwXform{pos: mgpwVec3{kegX, 0, 0}, ry: rng.rangeF(-0.2, 0.2)}
	mgpwAddKeg(ms, kegXF, kegH, rEnd, rBelly, opts.Hoops, false, true, rng)

	// Brass blasting cap mounted at keg center top.
	capBase := mgpwVec3{kegX, kegH - 0.030, 0}
	capTop := mgpwVec3{kegX, kegH + 0.055, 0}
	mgpwAddCylinder(ms.brass, capBase, capTop, 0.022, 0.018, 12, true, true)

	// Right: classic western wooden T-handle plunger detonator box.
	boxX := 0.48
	boxW := 0.26
	boxH := 0.34
	boxD := 0.22
	boxXF := mgpwXform{pos: mgpwVec3{boxX, boxH * 0.5, 0.04}, ry: -0.18}
	mgpwAddBox(ms.oakRaw, boxXF, boxW, boxH, boxD)

	// Corner metal reinforcement strips on the detonator box.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (boxW*0.5 - 0.008)
			cz := sz * (boxD*0.5 - 0.008)
			mgpwAddBox(ms.hoop, mgpwXform{pos: boxXF.point(mgpwVec3{cx, 0, cz}), ry: boxXF.ry}, 0.026, boxH+0.008, 0.026)
		}
	}
	// Top brass collar plate and dual binding posts.
	mgpwAddBox(ms.brass, mgpwXform{pos: boxXF.point(mgpwVec3{0, boxH*0.5 + 0.007, 0}), ry: boxXF.ry}, boxW*0.86, 0.014, boxD*0.82)
	postA := boxXF.point(mgpwVec3{-0.065, boxH*0.5 + 0.045, -0.045})
	postB := boxXF.point(mgpwVec3{-0.065, boxH*0.5 + 0.045, 0.045})
	mgpwAddCylinder(ms.brass, boxXF.point(mgpwVec3{-0.065, boxH * 0.5, -0.045}), postA, 0.012, 0.010, 10, false, true)
	mgpwAddCylinder(ms.brass, boxXF.point(mgpwVec3{-0.065, boxH * 0.5, 0.045}), postB, 0.012, 0.010, 10, false, true)
	mgpwAddSphere(ms.brass, postA, 0.014, 0.012, 0.014, 6, 8, 0, 0)
	mgpwAddSphere(ms.brass, postB, 0.014, 0.012, 0.014, 6, 8, 0, 0)

	// Vertical raised plunger rod + horizontal T-handle grip.
	rodBottom := boxXF.point(mgpwVec3{0.02, boxH * 0.5, 0})
	rodTop := boxXF.point(mgpwVec3{0.02, boxH*0.5 + 0.25, 0})
	mgpwAddCylinder(ms.brass, rodBottom, rodTop, 0.016, 0.016, 12, false, true)
	// T-handle crossbar (turned wooden grip with brass endcaps).
	tLeft := boxXF.point(mgpwVec3{0.02, boxH*0.5 + 0.25, -0.125})
	tRight := boxXF.point(mgpwVec3{0.02, boxH*0.5 + 0.25, 0.125})
	mgpwAddCylinder(ms.stave, tLeft, tRight, 0.022, 0.022, 12, true, true)
	mgpwAddSphere(ms.brass, tLeft, 0.023, 0.023, 0.023, 6, 10, 0, 0)
	mgpwAddSphere(ms.brass, tRight, 0.023, 0.023, 0.023, 6, 10, 0, 0)

	// Twin insulated blasting lead wires running from detonator posts along the ground up to the keg cap.
	for i, post := range []mgpwVec3{postA, postB} {
		zOff := -0.035 + float64(i)*0.070
		wirePts := []mgpwVec3{
			post,
			{boxX - 0.17, boxH * 0.58, zOff * 1.4},
			{0.18, 0.016, zOff * 1.8},
			{-0.04, 0.014, zOff * 1.5},
			{kegX + rBelly + 0.04, 0.022, zOff},
			{kegX + rBelly + 0.02, kegH * 0.55, zOff * 0.7},
			{kegX + 0.012*float64(i*2-1), kegH + 0.04, zOff * 0.2},
		}
		wireRad := make([]float64, len(wirePts))
		for j := range wireRad {
			wireRad[j] = 0.007
		}
		mgpwAddTube(ms.fuse, wirePts, wireRad, 8, 0.08, true, true)
	}

	if opts.Lit {
		mgpwAddSpark(ms.spark, capTop.add(mgpwVec3{0, 0.01, 0}), 0.025, rng)
	}

	// Spilled black-powder patch between keg and detonator.
	mgpwAddPowderMound(ms.powder, mgpwVec3{0.02, 0, 0.22}, 0.14, 0.048, rng)
}

// mgpwBuild generates the procedural gunpowder prop scene and metadata report.
func mgpwBuild(opts mgpwOptions) (*scenemodel.Built, mgpwReport, error) {
	if opts.Scale <= 0 || math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, mgpwReport{}, errors.New("gen mesh gunpowder: scale must be finite and > 0")
	}

	rng := mgpwNewRNG(opts.Seed)
	ms := mgpwNewMeshSet()

	switch opts.Preset {
	case "keg":
		mgpwBuildKeg(ms, opts, rng)
	case "stack":
		mgpwBuildStack(ms, opts, rng)
	case "open":
		mgpwBuildOpen(ms, opts, rng)
	case "horn":
		mgpwBuildHorn(ms, opts, rng)
	case "magazine":
		mgpwBuildMagazine(ms, opts, rng)
	case "blasting":
		mgpwBuildBlasting(ms, opts, rng)
	default:
		return nil, mgpwReport{}, fmt.Errorf("gen mesh gunpowder: unsupported style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto y = 0.
	minY := math.Inf(1)
	scaleF := float32(opts.Scale)
	for _, sub := range ms.allSubmeshes() {
		for i := range sub.positions {
			sub.positions[i].X *= scaleF
			sub.positions[i].Y *= scaleF
			sub.positions[i].Z *= scaleF
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && !math.IsNaN(minY) {
		shiftY := float32(-minY)
		for _, sub := range ms.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	pal := mgpwPaletteFor(opts.Color)
	type mgpwSlot struct {
		sub       *mgpwSubmesh
		name      string
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []mgpwSlot{
		{
			sub:       ms.stave,
			name:      "gunpowder_stave",
			color:     math3d.Vec4{X: float32(pal.staveRGB[0]), Y: float32(pal.staveRGB[1]), Z: float32(pal.staveRGB[2]), W: 1},
			roughness: float32(pal.staveRough),
			metallic:  0.0,
		},
		{
			sub:       ms.oakRaw,
			name:      "gunpowder_oak",
			color:     math3d.Vec4{X: float32(pal.rawOakRGB[0]), Y: float32(pal.rawOakRGB[1]), Z: float32(pal.rawOakRGB[2]), W: 1},
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			sub:       ms.hoop,
			name:      "gunpowder_hoop",
			color:     math3d.Vec4{X: float32(pal.hoopRGB[0]), Y: float32(pal.hoopRGB[1]), Z: float32(pal.hoopRGB[2]), W: 1},
			roughness: float32(pal.hoopRough),
			metallic:  float32(pal.hoopMetal),
		},
		{
			sub:       ms.brass,
			name:      "gunpowder_brass",
			color:     math3d.Vec4{X: float32(pal.brassRGB[0]), Y: float32(pal.brassRGB[1]), Z: float32(pal.brassRGB[2]), W: 1},
			roughness: 0.28,
			metallic:  0.92,
		},
		{
			sub:       ms.powder,
			name:      "gunpowder_black_powder",
			color:     math3d.Vec4{X: float32(pal.powderRGB[0]), Y: float32(pal.powderRGB[1]), Z: float32(pal.powderRGB[2]), W: 1},
			roughness: 0.95,
			metallic:  0.04,
		},
		{
			sub:       ms.fuse,
			name:      "gunpowder_fuse",
			color:     math3d.Vec4{X: float32(pal.fuseRGB[0]), Y: float32(pal.fuseRGB[1]), Z: float32(pal.fuseRGB[2]), W: 1},
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			sub:       ms.spark,
			name:      "gunpowder_spark",
			color:     math3d.Vec4{X: float32(pal.sparkRGB[0]), Y: float32(pal.sparkRGB[1]), Z: float32(pal.sparkRGB[2]), W: 1},
			roughness: 0.18,
			metallic:  0.02,
			emissive:  math3d.Vec3{X: 3.2, Y: 1.35, Z: 0.25},
		},
		{
			sub:       ms.horn,
			name:      "gunpowder_horn",
			color:     math3d.Vec4{X: float32(pal.hornRGB[0]), Y: float32(pal.hornRGB[1]), Z: float32(pal.hornRGB[2]), W: 1},
			roughness: 0.42,
			metallic:  0.02,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		matNames = append(matNames, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gunpowder")
	if err := root.AddChild(node); err != nil {
		return nil, mgpwReport{}, fmt.Errorf("gen mesh gunpowder: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gunpowder": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gunpowder",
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

	rep := mgpwReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Hoops:     opts.Hoops,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgpwCleanVec3(bMin),
		BoundsMax: mgpwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgpwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mgpwWriteGLB(outPath string, opts mgpwOptions) (mgpwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgpwReport{}, errors.New("gen mesh gunpowder: output path is required")
	}
	built, rep, err := mgpwBuild(opts)
	if err != nil {
		return mgpwReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgpwReport{}, fmt.Errorf("gen mesh gunpowder: export glb: %w", err)
	}
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mgpwReport{}, fmt.Errorf("gen mesh gunpowder: mkdir: %w", err)
	}
	if err := mgpwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgpwReport{}, fmt.Errorf("gen mesh gunpowder: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgpwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mgpw-*.tmp")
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
