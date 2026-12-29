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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mshgDefaultPreset = "pump"
	mshgDefaultScale  = 1.0
	mshgDefaultShells = 4
	mshgDefaultSeed   = int64(1)
	mshgMinShells     = 0
	mshgMaxShells     = 12
)

var MeshshotgunCommand = &clikit.Command{
	Name:    "meshshotgun",
	Summary: "Generate procedural shotgun weapon prop GLBs (pump, double, sawedoff, tactical, drum, scifi)",
	Define:  mshgDefine,
}

type mshgOptions struct {
	preset     string
	scale      float64
	shells     int
	saddle     bool
	heatshield bool
	finish     string
	seed       int64
}

type mshgReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Finish     string     `json:"finish"`
	Scale      float64    `json:"scale"`
	Shells     int        `json:"shells"`
	Saddle     bool       `json:"saddle"`
	Heatshield bool       `json:"heatshield"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mshgResult struct {
	clikit.Result
	mshgReport
}

func mshgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		shells     int
		saddle     bool
		heatshield bool
		finish     string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mshgDefaultPreset, "shotgun `style`: pump, double, sawedoff, tactical, drum, or scifi")
	fs.Float64Var(&scale, "scale", mshgDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&shells, "shells", mshgDefaultShells, "number of loose 12-gauge `shells` beside the shotgun (0..12)")
	fs.BoolVar(&saddle, "saddle", false, "include side receiver shell holder (auto-enabled on tactical unless explicitly false)")
	fs.BoolVar(&heatshield, "heatshield", false, "include perforated barrel heat-shield (auto-enabled on tactical unless explicitly false)")
	fs.StringVar(&finish, "finish", "", "surface `finish`: wood, tactical, weathered, chrome, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mshgDefaultSeed, "deterministic PRNG `seed` for loose shell placement and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shotgun takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shotgun needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "pump", "double", "sawedoff", "tactical", "drum", "scifi":
		default:
			return clikit.Usagef("-style must be pump, double, sawedoff, tactical, drum, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if shells < mshgMinShells || shells > mshgMaxShells {
			return clikit.Usagef("-shells must be in [%d, %d], got %d", mshgMinShells, mshgMaxShells, shells)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mshgDefaultFinishForPreset(preset)
		} else {
			switch finish {
			case "wood", "tactical", "weathered", "chrome", "scifi":
			default:
				return clikit.Usagef("-finish must be wood, tactical, weathered, chrome, or scifi, got %q", finish)
			}
		}

		// Auto-enable saddle and heatshield on the tactical style unless the caller explicitly passed the flag.
		saddleSet := false
		heatshieldSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "saddle" {
				saddleSet = true
			}
			if f.Name == "heatshield" {
				heatshieldSet = true
			}
		})
		if preset == "tactical" {
			if !saddleSet {
				saddle = true
			}
			if !heatshieldSet {
				heatshield = true
			}
		}

		opts := mshgOptions{
			preset:     preset,
			scale:      scale,
			shells:     shells,
			saddle:     saddle,
			heatshield: heatshield,
			finish:     finish,
			seed:       seed,
		}

		rep, err := mshgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshshotgun"},
			mshgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, shells=%d, saddle=%t, heatshield=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Shells, rep.Saddle, rep.Heatshield, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mshgDefaultFinishForPreset(preset string) string {
	switch preset {
	case "tactical", "drum":
		return "tactical"
	case "scifi":
		return "scifi"
	default:
		return "wood"
	}
}

type mshgVec3 struct {
	x, y, z float64
}

func mshgAdd3(a, b mshgVec3) mshgVec3 {
	return mshgVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mshgSub3(a, b mshgVec3) mshgVec3 {
	return mshgVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mshgScale3(v mshgVec3, s float64) mshgVec3 {
	return mshgVec3{v.x * s, v.y * s, v.z * s}
}

func mshgCross3(a, b mshgVec3) mshgVec3 {
	return mshgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mshgNormalize3(v mshgVec3) mshgVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mshgVec3{0, 1, 0}
	}
	return mshgVec3{v.x / l, v.y / l, v.z / l}
}

// mshgRNG is a deterministic splitmix64 PRNG so shell layouts are identical across architectures.
type mshgRNG struct {
	state uint64
}

func mshgNewRNG(seed int64) *mshgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mshgRNG{state: s}
}

func (r *mshgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mshgRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mshgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// mshgSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mshgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mshgSubmesh) addVertex(p, n mshgVec3, u, v float64) uint32 {
	n = mshgNormalize3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mshgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mshgSubmesh) addQuad(p0, p1, p2, p3, n mshgVec3, uScale, vScale float64) {
	// Ensure CCW winding matches outward normal n.
	e1 := mshgSub3(p1, p0)
	e2 := mshgSub3(p2, p0)
	cr := mshgCross3(e1, e2)
	if cr.x*n.x+cr.y*n.y+cr.z*n.z < 0 {
		p1, p3 = p3, p1
	}
	v0 := m.addVertex(p0, n, 0, 0)
	v1 := m.addVertex(p1, n, uScale, 0)
	v2 := m.addVertex(p2, n, uScale, vScale)
	v3 := m.addVertex(p3, n, 0, vScale)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func (m *mshgSubmesh) translateY(dy float64) {
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func (m *mshgSubmesh) scaleUniform(s float64) {
	fs := float32(s)
	for i := range m.positions {
		m.positions[i].X *= fs
		m.positions[i].Y *= fs
		m.positions[i].Z *= fs
	}
}

type mshgMaterials struct {
	steel    *mshgSubmesh
	stock    *mshgSubmesh
	hardware *mshgSubmesh
	hull     *mshgSubmesh
	brass    *mshgSubmesh
	emissive *mshgSubmesh
}

func (m *mshgMaterials) all() []*mshgSubmesh {
	return []*mshgSubmesh{m.steel, m.stock, m.hardware, m.hull, m.brass, m.emissive}
}

func (m *mshgMaterials) minY() float64 {
	minY := math.Inf(1)
	for _, s := range m.all() {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return 0
	}
	return minY
}

// mshgAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mshgAddBox(sub *mshgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	sub.addQuad(mshgVec3{x1, y0, z1}, mshgVec3{x1, y0, z0}, mshgVec3{x1, y1, z0}, mshgVec3{x1, y1, z1}, mshgVec3{1, 0, 0}, sz, sy)
	// -X
	sub.addQuad(mshgVec3{x0, y0, z0}, mshgVec3{x0, y0, z1}, mshgVec3{x0, y1, z1}, mshgVec3{x0, y1, z0}, mshgVec3{-1, 0, 0}, sz, sy)
	// +Y
	sub.addQuad(mshgVec3{x0, y1, z1}, mshgVec3{x1, y1, z1}, mshgVec3{x1, y1, z0}, mshgVec3{x0, y1, z0}, mshgVec3{0, 1, 0}, sx, sz)
	// -Y
	sub.addQuad(mshgVec3{x0, y0, z0}, mshgVec3{x1, y0, z0}, mshgVec3{x1, y0, z1}, mshgVec3{x0, y0, z1}, mshgVec3{0, -1, 0}, sx, sz)
	// +Z
	sub.addQuad(mshgVec3{x0, y0, z1}, mshgVec3{x1, y0, z1}, mshgVec3{x1, y1, z1}, mshgVec3{x0, y1, z1}, mshgVec3{0, 0, 1}, sx, sy)
	// -Z
	sub.addQuad(mshgVec3{x1, y0, z0}, mshgVec3{x0, y0, z0}, mshgVec3{x0, y1, z0}, mshgVec3{x1, y1, z0}, mshgVec3{0, 0, -1}, sx, sy)
}

// mshgAddOrientedBox appends a box with local orthonormal basis (ax, ay, az) centered at c.
func mshgAddOrientedBox(sub *mshgSubmesh, c, ax, ay, az mshgVec3, sx, sy, sz float64) {
	ax = mshgNormalize3(ax)
	ay = mshgNormalize3(ay)
	az = mshgNormalize3(az)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	pt := func(ux, uy, uz float64) mshgVec3 {
		return mshgVec3{
			x: c.x + ax.x*ux + ay.x*uy + az.x*uz,
			y: c.y + ax.y*ux + ay.y*uy + az.y*uz,
			z: c.z + ax.z*ux + ay.z*uy + az.z*uz,
		}
	}

	sub.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ax, sz, sy)
	sub.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mshgScale3(ax, -1), sz, sy)
	sub.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ay, sx, sz)
	sub.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mshgScale3(ay, -1), sx, sz)
	sub.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az, sx, sy)
	sub.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mshgScale3(az, -1), sx, sy)
}

// mshgAddLoftX appends a tapered 6-face prism from X=x0 to X=x1 with separate vertical spans and widths.
func mshgAddLoftX(sub *mshgSubmesh, x0, y0Bot, y0Top, w0, x1, y1Bot, y1Top, w1 float64) {
	hz0, hz1 := w0*0.5, w1*0.5
	// 8 corners: 0..3 at x0, 4..7 at x1
	c00 := mshgVec3{x0, y0Bot, -hz0}
	c01 := mshgVec3{x0, y0Bot, hz0}
	c02 := mshgVec3{x0, y0Top, hz0}
	c03 := mshgVec3{x0, y0Top, -hz0}

	c10 := mshgVec3{x1, y1Bot, -hz1}
	c11 := mshgVec3{x1, y1Bot, hz1}
	c12 := mshgVec3{x1, y1Top, hz1}
	c13 := mshgVec3{x1, y1Top, -hz1}

	dx := math.Abs(x1 - x0)
	// Back (-X)
	sub.addQuad(c00, c01, c02, c03, mshgVec3{-1, 0, 0}, w0, y0Top-y0Bot)
	// Front (+X)
	sub.addQuad(c11, c10, c13, c12, mshgVec3{1, 0, 0}, w1, y1Top-y1Bot)
	// Top (+Y-ish)
	nTop := mshgNormalize3(mshgCross3(mshgSub3(c12, c02), mshgSub3(c03, c02)))
	sub.addQuad(c02, c12, c13, c03, nTop, dx, (w0+w1)*0.5)
	// Bottom (-Y-ish)
	nBot := mshgNormalize3(mshgCross3(mshgSub3(c10, c00), mshgSub3(c01, c00)))
	sub.addQuad(c00, c10, c11, c01, nBot, dx, (w0+w1)*0.5)
	// Right (+Z)
	nR := mshgNormalize3(mshgCross3(mshgSub3(c11, c01), mshgSub3(c02, c01)))
	sub.addQuad(c01, c11, c12, c02, nR, dx, ((y0Top-y0Bot)+(y1Top-y1Bot))*0.5)
	// Left (-Z)
	nL := mshgNormalize3(mshgCross3(mshgSub3(c00, c10), mshgSub3(c13, c10)))
	sub.addQuad(c10, c00, c03, c13, nL, dx, ((y0Top-y0Bot)+(y1Top-y1Bot))*0.5)
}

// mshgAddCylinderAxis appends a tapered or straight cylinder from p0 to p1 with radii r0, r1.
func mshgAddCylinderAxis(sub *mshgSubmesh, p0, p1 mshgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mshgSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	dir := mshgScale3(axis, 1.0/length)
	up := mshgVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		up = mshgVec3{1, 0, 0}
	}
	uAxis := mshgNormalize3(mshgCross3(up, dir))
	vAxis := mshgNormalize3(mshgCross3(dir, uAxis))

	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nRad := length / slopeLen
	nAx := dr / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mshgAdd3(mshgScale3(uAxis, ca), mshgScale3(vAxis, sa))
		n := mshgAdd3(mshgScale3(radDir, nRad), mshgScale3(dir, nAx))
		q0 := mshgAdd3(p0, mshgScale3(radDir, r0))
		q1 := mshgAdd3(p1, mshgScale3(radDir, r1))
		ring0[i] = sub.addVertex(q0, n, t, 0)
		ring1[i] = sub.addVertex(q1, n, t, length)
	}

	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mshgScale3(dir, -1)
		cIdx := sub.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mshgAdd3(mshgScale3(uAxis, ca), mshgScale3(vAxis, sa))
			q := mshgAdd3(p0, mshgScale3(radDir, r0))
			capVerts[i] = sub.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}

	if cap1 && r1 > 1e-7 {
		n1 := dir
		cIdx := sub.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mshgAdd3(mshgScale3(uAxis, ca), mshgScale3(vAxis, sa))
			q := mshgAdd3(p1, mshgScale3(radDir, r1))
			capVerts[i] = sub.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func mshgAddCylinderX(sub *mshgSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	mshgAddCylinderAxis(sub, mshgVec3{x0, cy, cz}, mshgVec3{x1, cy, cz}, r0, r1, segs, cap0, cap1)
}

func mshgAddCylinderZ(sub *mshgSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	mshgAddCylinderAxis(sub, mshgVec3{cx, cy, z0}, mshgVec3{cx, cy, z1}, r0, r1, segs, cap0, cap1)
}

// mshgAddArcShroudX appends a curved cylindrical shell segment spanning [startAngle, endAngle] around the X axis.
// Angle 0 is +Z, pi/2 is +Y, pi is -Z.
func mshgAddArcShroudX(sub *mshgSubmesh, x0, x1, cy, cz, rIn, rOut, a0, a1 float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ang0 := a0 + (a1-a0)*t0
		ang1 := a0 + (a1-a0)*t1

		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)
		nMid := mshgNormalize3(mshgVec3{0, (s0 + s1) * 0.5, (c0 + c1) * 0.5})

		o00 := mshgVec3{x0, cy + s0*rOut, cz + c0*rOut}
		o01 := mshgVec3{x0, cy + s1*rOut, cz + c1*rOut}
		o10 := mshgVec3{x1, cy + s0*rOut, cz + c0*rOut}
		o11 := mshgVec3{x1, cy + s1*rOut, cz + c1*rOut}

		i00 := mshgVec3{x0, cy + s0*rIn, cz + c0*rIn}
		i01 := mshgVec3{x0, cy + s1*rIn, cz + c1*rIn}
		i10 := mshgVec3{x1, cy + s0*rIn, cz + c0*rIn}
		i11 := mshgVec3{x1, cy + s1*rIn, cz + c1*rIn}

		// Outer curved face
		sub.addQuad(o00, o10, o11, o01, nMid, x1-x0, rOut*(ang1-ang0))
		// Inner curved face
		sub.addQuad(i01, i11, i10, i00, mshgScale3(nMid, -1), x1-x0, rIn*(ang1-ang0))
		// Back cap (-X)
		sub.addQuad(i00, o00, o01, i01, mshgVec3{-1, 0, 0}, rOut-rIn, rOut*(ang1-ang0))
		// Front cap (+X)
		sub.addQuad(o10, i10, i11, o11, mshgVec3{1, 0, 0}, rOut-rIn, rOut*(ang1-ang0))
	}
	// Side edges at a0 and a1
	c0, s0 := math.Cos(a0), math.Sin(a0)
	nEdge0 := mshgVec3{0, -c0, s0}
	sub.addQuad(
		mshgVec3{x0, cy + s0*rIn, cz + c0*rIn},
		mshgVec3{x1, cy + s0*rIn, cz + c0*rIn},
		mshgVec3{x1, cy + s0*rOut, cz + c0*rOut},
		mshgVec3{x0, cy + s0*rOut, cz + c0*rOut},
		nEdge0, x1-x0, rOut-rIn,
	)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	nEdge1 := mshgVec3{0, c1, -s1}
	sub.addQuad(
		mshgVec3{x0, cy + s1*rOut, cz + c1*rOut},
		mshgVec3{x1, cy + s1*rOut, cz + c1*rOut},
		mshgVec3{x1, cy + s1*rIn, cz + c1*rIn},
		mshgVec3{x0, cy + s1*rIn, cz + c1*rIn},
		nEdge1, x1-x0, rOut-rIn,
	)
}

// mshgAddShell builds a detailed 12-gauge shotgun shell (overall length ~0.068m, diameter ~0.020m)
// starting at basePos (brass rim bottom) and extending along unit direction dir.
func mshgAddShell(hull, brass *mshgSubmesh, basePos, dir mshgVec3) {
	dir = mshgNormalize3(dir)
	const (
		rimLen   = 0.0022
		brassLen = 0.0165
		hullLen  = 0.0475
		crimpLen = 0.0020
		rimR     = 0.0112
		bodyR    = 0.0101
		crimpR   = 0.0086
		segs     = 14
	)
	p0 := basePos
	p1 := mshgAdd3(p0, mshgScale3(dir, rimLen))
	p2 := mshgAdd3(p1, mshgScale3(dir, brassLen))
	p3 := mshgAdd3(p2, mshgScale3(dir, hullLen))
	p4 := mshgAdd3(p3, mshgScale3(dir, crimpLen))

	// Extractor rim flange + high-brass base
	mshgAddCylinderAxis(brass, p0, p1, rimR, rimR, segs, true, true)
	mshgAddCylinderAxis(brass, p1, p2, bodyR+0.0002, bodyR+0.0001, segs, false, true)
	// Red plastic hull + crimped nose
	mshgAddCylinderAxis(hull, p2, p3, bodyR, bodyR, segs, false, false)
	mshgAddCylinderAxis(hull, p3, p4, bodyR, crimpR, segs, false, true)
}

// mshgAddTriggerGroup adds a trigger guard loop and curved trigger shoe below the receiver.
func mshgAddTriggerGroup(mats *mshgMaterials, xCenter, yTop, zCenter float64, doubleTrigger bool) {
	// Guard loop: rear strut, bottom bow, front strut
	mshgAddBox(mats.steel, xCenter-0.032, yTop-0.022, zCenter, 0.005, 0.044, 0.013)
	mshgAddBox(mats.steel, xCenter, yTop-0.042, zCenter, 0.068, 0.005, 0.013)
	mshgAddBox(mats.steel, xCenter+0.032, yTop-0.022, zCenter, 0.005, 0.044, 0.013)

	// Trigger shoe(s)
	if doubleTrigger {
		mshgAddOrientedBox(mats.hardware, mshgVec3{xCenter - 0.008, yTop - 0.020, zCenter - 0.002},
			mshgVec3{0.94, 0.34, 0}, mshgVec3{-0.34, 0.94, 0}, mshgVec3{0, 0, 1}, 0.005, 0.028, 0.005)
		mshgAddOrientedBox(mats.hardware, mshgVec3{xCenter + 0.009, yTop - 0.020, zCenter + 0.002},
			mshgVec3{0.94, 0.34, 0}, mshgVec3{-0.34, 0.94, 0}, mshgVec3{0, 0, 1}, 0.005, 0.028, 0.005)
	} else {
		mshgAddOrientedBox(mats.hardware, mshgVec3{xCenter + 0.002, yTop - 0.020, zCenter},
			mshgVec3{0.92, 0.39, 0}, mshgVec3{-0.39, 0.92, 0}, mshgVec3{0, 0, 1}, 0.006, 0.028, 0.006)
	}
}

// mshgAddClassicStock builds a contoured walnut/polymer shotgun buttstock extending toward -X.
func mshgAddClassicStock(mats *mshgMaterials, xAttach, yMid, buttWidth float64, brassPlate bool) {
	// Wrist transition from receiver rear
	mshgAddLoftX(mats.stock, xAttach-0.075, yMid-0.042, yMid+0.012, 0.034, xAttach, yMid-0.026, yMid+0.026, 0.038)
	// Swept grip neck
	mshgAddLoftX(mats.stock, xAttach-0.145, yMid-0.068, yMid+0.002, 0.036, xAttach-0.075, yMid-0.042, yMid+0.012, 0.034)
	// Main buttstock body
	mshgAddLoftX(mats.stock, xAttach-0.325, yMid-0.112, yMid-0.004, buttWidth, xAttach-0.145, yMid-0.068, yMid+0.002, 0.036)
	// Recoil pad or brass buttplate
	padMat := mats.steel
	if brassPlate {
		padMat = mats.brass
	}
	mshgAddLoftX(padMat, xAttach-0.342, yMid-0.114, yMid-0.004, buttWidth+0.001, xAttach-0.325, yMid-0.112, yMid-0.004, buttWidth)
}

// mshgAddHeatshield mounts a perforated upper barrel shroud with cooling ribs and end clamps.
func mshgAddHeatshield(mats *mshgMaterials, x0, x1, yCenter, rBarrel, zHalfSpan float64) {
	// For side-by-side double barrels, widen the shroud over both barrels.
	rIn := rBarrel + 0.0028
	rOut := rIn + 0.0024
	if zHalfSpan > 0.001 {
		rIn = zHalfSpan + rBarrel + 0.0025
		rOut = rIn + 0.0025
	}
	// Clamping rings at rear and front
	mshgAddArcShroudX(mats.steel, x0, x0+0.016, yCenter, 0, rIn, rOut+0.0012, -0.15, math.Pi+0.15, 12)
	mshgAddArcShroudX(mats.steel, x1-0.016, x1, yCenter, 0, rIn, rOut+0.0012, -0.15, math.Pi+0.15, 12)
	// Segmented perforated bands with cooling gaps between them
	bandCount := 9
	span := (x1 - x0) - 0.036
	step := span / float64(bandCount)
	for i := 0; i < bandCount; i++ {
		bx0 := x0 + 0.018 + float64(i)*step
		bx1 := bx0 + step*0.62
		mshgAddArcShroudX(mats.steel, bx0, bx1, yCenter, 0, rIn, rOut, -0.05, math.Pi+0.05, 10)
	}
	// Longitudinal spine and side rails tying the perforated rings together
	mshgAddBox(mats.steel, (x0+x1)*0.5, yCenter+rOut-0.0008, 0, x1-x0, 0.0032, 0.007)
	mshgAddBox(mats.steel, (x0+x1)*0.5, yCenter+0.001, rOut-0.001, x1-x0, 0.005, 0.003)
	mshgAddBox(mats.steel, (x0+x1)*0.5, yCenter+0.001, -(rOut - 0.001), x1-x0, 0.005, 0.003)
}

// mshgAddSideSaddle mounts a 6-shell polymer carrier on the -Z side of the receiver.
func mshgAddSideSaddle(mats *mshgMaterials, xCenter, yCenter, zReceiverLeft float64) {
	plateW := 0.148
	plateH := 0.044
	plateZ := zReceiverLeft - 0.004
	// Carrier backplate and mounting screws
	mshgAddBox(mats.stock, xCenter, yCenter, plateZ, plateW, plateH, 0.006)
	mshgAddCylinderZ(mats.hardware, xCenter-0.056, yCenter+0.012, plateZ-0.004, plateZ+0.002, 0.003, 0.003, 8, true, true)
	mshgAddCylinderZ(mats.hardware, xCenter+0.056, yCenter+0.012, plateZ-0.004, plateZ+0.002, 0.003, 0.003, 8, true, true)

	// 6 vertical shell loops with loaded 12-gauge shells (brass base up)
	const count = 6
	spacing := 0.0235
	xStart := xCenter - spacing*float64(count-1)*0.5
	shellZ := plateZ - 0.0125
	for i := 0; i < count; i++ {
		sx := xStart + float64(i)*spacing
		// Retention loop collar
		mshgAddBox(mats.stock, sx, yCenter, shellZ+0.004, 0.021, 0.032, 0.014)
		// Shell oriented brass-up so the red hull protrudes below and brass rim sits cleanly on top
		mshgAddShell(mats.hull, mats.brass, mshgVec3{sx, yCenter + 0.034, shellZ}, mshgVec3{0, -1, 0})
	}
}

// mshgAddPicatinnyRail adds a slotted tactical rail along the top of the receiver or shroud.
func mshgAddPicatinnyRail(sub *mshgSubmesh, x0, x1, yBase, zCenter float64) {
	length := x1 - x0
	mshgAddBox(sub, (x0+x1)*0.5, yBase+0.003, zCenter, length, 0.006, 0.019)
	nSlots := int(length / 0.014)
	if nSlots < 2 {
		nSlots = 2
	}
	step := length / float64(nSlots)
	for i := 0; i < nSlots; i++ {
		sx := x0 + (float64(i)+0.5)*step
		mshgAddBox(sub, sx, yBase+0.008, zCenter, step*0.58, 0.005, 0.021)
	}
}

func mshgBuildPump(mats *mshgMaterials, opts mshgOptions) {
	// Receiver centered around X=0..0.20, Y=0.14
	const recY = 0.14
	mshgAddBox(mats.steel, 0.10, recY, 0, 0.20, 0.062, 0.040)
	// Top receiver bevel cap
	mshgAddBox(mats.steel, 0.10, recY+0.033, 0, 0.192, 0.008, 0.032)
	// Ejection port bolt carrier (+Z right side)
	mshgAddBox(mats.hardware, 0.125, recY+0.008, 0.0205, 0.072, 0.019, 0.004)
	// Bottom loading gate plate
	mshgAddBox(mats.hardware, 0.115, recY-0.031, 0, 0.076, 0.004, 0.022)
	// Receiver assembly pins
	mshgAddCylinderZ(mats.hardware, 0.055, recY-0.012, -0.021, 0.021, 0.0028, 0.0028, 8, true, true)
	mshgAddCylinderZ(mats.hardware, 0.110, recY-0.016, -0.021, 0.021, 0.0028, 0.0028, 8, true, true)

	// Trigger group
	mshgAddTriggerGroup(mats, 0.045, recY-0.031, 0, false)

	// Long 12-gauge barrel (X=0.20..0.72)
	barrelY := recY + 0.016
	mshgAddCylinderX(mats.steel, 0.195, 0.72, barrelY, 0, 0.0135, 0.0115, 18, true, true)
	// Recessed dark bore ring at muzzle
	mshgAddCylinderX(mats.hardware, 0.718, 0.722, barrelY, 0, 0.0092, 0.0092, 14, false, true)
	// Front brass bead sight
	mshgAddBox(mats.steel, 0.706, barrelY+0.013, 0, 0.014, 0.005, 0.006)
	mshgAddCylinderAxis(mats.brass, mshgVec3{0.706, barrelY + 0.015, 0}, mshgVec3{0.706, barrelY + 0.020, 0}, 0.0026, 0.0022, 10, false, true)

	// Under-barrel tubular magazine (X=0.20..0.63)
	magY := recY - 0.011
	mshgAddCylinderX(mats.steel, 0.195, 0.625, magY, 0, 0.0112, 0.0112, 16, true, true)
	// Knurled magazine cap
	mshgAddCylinderX(mats.hardware, 0.625, 0.642, magY, 0, 0.0124, 0.0118, 14, true, true)
	// Barrel-to-magazine support clamp
	mshgAddBox(mats.steel, 0.595, (barrelY+magY)*0.5, 0, 0.018, 0.044, 0.024)

	// Ribbed wood/polymer pump forend slide (X=0.28..0.46)
	mshgAddCylinderX(mats.stock, 0.28, 0.46, magY-0.002, 0, 0.0195, 0.0185, 16, true, true)
	for i := 0; i < 9; i++ {
		rx := 0.292 + float64(i)*0.019
		mshgAddCylinderX(mats.stock, rx, rx+0.009, magY-0.002, 0, 0.0215, 0.0215, 16, true, true)
	}
	// Twin action bars linking forend to receiver
	mshgAddBox(mats.hardware, 0.24, magY+0.002, 0.014, 0.09, 0.005, 0.003)
	mshgAddBox(mats.hardware, 0.24, magY+0.002, -0.014, 0.09, 0.005, 0.003)

	// Classic walnut/polymer buttstock
	mshgAddClassicStock(mats, 0.0, recY, 0.040, false)

	// Optional attachments
	if opts.heatshield {
		mshgAddHeatshield(mats, 0.22, 0.57, barrelY, 0.0125, 0)
	}
	if opts.saddle {
		mshgAddSideSaddle(mats, 0.10, recY+0.002, -0.020)
	}
}

func mshgBuildDouble(mats *mshgMaterials, opts mshgOptions, sawedOff bool) {
	const recY = 0.14
	barrelLen := 0.50
	if sawedOff {
		barrelLen = 0.27
	}
	zOff := 0.0122
	barrelY := recY + 0.014

	// Break-action receiver breech block
	mshgAddBox(mats.steel, 0.06, recY, 0, 0.12, 0.056, 0.046)
	// Scalloped breech face shoulders
	mshgAddBox(mats.steel, 0.115, recY+0.016, 0, 0.028, 0.032, 0.048)
	// Top break-action opening lever
	mshgAddBox(mats.hardware, 0.025, recY+0.033, 0, 0.055, 0.006, 0.010)
	mshgAddCylinderAxis(mats.hardware, mshgVec3{0.050, recY + 0.028, 0}, mshgVec3{0.050, recY + 0.039, 0}, 0.006, 0.005, 10, false, true)

	// Twin exposed coach-gun hammers
	for _, side := range []float64{-1, 1} {
		hz := side * 0.023
		mshgAddOrientedBox(mats.hardware, mshgVec3{0.042, recY + 0.032, hz},
			mshgVec3{0.80, -0.60, 0}, mshgVec3{0.60, 0.80, 0}, mshgVec3{0, 0, 1}, 0.008, 0.026, 0.005)
		// Hammer thumb spur
		mshgAddBox(mats.hardware, 0.028, recY+0.045, hz, 0.014, 0.006, 0.007)
	}

	// Double triggers and guard
	mshgAddTriggerGroup(mats, 0.035, recY-0.028, 0, true)

	// Twin side-by-side barrels
	xEnd := 0.12 + barrelLen
	for _, side := range []float64{-1, 1} {
		bz := side * zOff
		mshgAddCylinderX(mats.steel, 0.115, xEnd, barrelY, bz, 0.0124, 0.0110, 16, true, true)
		mshgAddCylinderX(mats.hardware, xEnd-0.002, xEnd+0.001, barrelY, bz, 0.0088, 0.0088, 12, false, true)
	}
	// Center barrel rib + brass bead front sight
	mshgAddBox(mats.steel, 0.12+barrelLen*0.5, barrelY+0.008, 0, barrelLen-0.006, 0.008, 0.007)
	mshgAddCylinderAxis(mats.brass, mshgVec3{xEnd - 0.012, barrelY + 0.012, 0}, mshgVec3{xEnd - 0.012, barrelY + 0.017, 0}, 0.0024, 0.0020, 8, false, true)

	// Splinter walnut forend beneath twin barrels
	foreLen := 0.21
	if sawedOff {
		foreLen = 0.15
	}
	mshgAddLoftX(mats.stock, 0.125, barrelY-0.028, barrelY-0.002, 0.042, 0.125+foreLen, barrelY-0.020, barrelY-0.004, 0.032)
	// Forend latch inlay
	mshgAddBox(mats.hardware, 0.125+foreLen*0.55, barrelY-0.026, 0, 0.026, 0.004, 0.012)

	// Buttstock vs cut-down survival pistol grip
	if sawedOff {
		// Curved birds-head survival grip
		mshgAddLoftX(mats.stock, -0.070, recY-0.044, recY+0.012, 0.034, 0.0, recY-0.024, recY+0.022, 0.038)
		mshgAddLoftX(mats.stock, -0.145, recY-0.095, recY-0.032, 0.032, -0.070, recY-0.044, recY+0.012, 0.034)
		// Rounded grip cap
		mshgAddBox(mats.brass, -0.148, recY-0.064, 0, 0.008, 0.060, 0.033)
	} else {
		mshgAddClassicStock(mats, 0.0, recY, 0.042, true)
	}

	if opts.heatshield {
		hsEnd := xEnd - 0.05
		if hsEnd > 0.20 {
			mshgAddHeatshield(mats, 0.16, hsEnd, barrelY, 0.012, zOff)
		}
	}
	if opts.saddle {
		mshgAddSideSaddle(mats, 0.06, recY+0.002, -0.023)
	}
}

func mshgBuildTactical(mats *mshgMaterials, opts mshgOptions) {
	const recY = 0.16
	// Matte-black receiver
	mshgAddBox(mats.steel, 0.10, recY, 0, 0.21, 0.064, 0.042)
	// Ejection port bolt carrier
	mshgAddBox(mats.hardware, 0.125, recY+0.008, 0.0215, 0.072, 0.019, 0.004)
	// Bottom loading port lifter
	mshgAddBox(mats.hardware, 0.115, recY-0.032, 0, 0.076, 0.004, 0.022)
	// Top Picatinny rail
	mshgAddPicatinnyRail(mats.steel, 0.01, 0.195, recY+0.032, 0)

	// Ghost-ring rear sight with protective ears
	mshgAddBox(mats.steel, 0.028, recY+0.048, 0.011, 0.016, 0.020, 0.004)
	mshgAddBox(mats.steel, 0.028, recY+0.048, -0.011, 0.016, 0.020, 0.004)
	mshgAddBox(mats.steel, 0.028, recY+0.056, 0, 0.014, 0.004, 0.022)
	mshgAddBox(mats.hardware, 0.028, recY+0.047, 0, 0.006, 0.012, 0.012)

	// Trigger group
	mshgAddTriggerGroup(mats, 0.048, recY-0.032, 0, false)

	// Tactical barrel + breaching muzzle choke
	barrelY := recY + 0.017
	mshgAddCylinderX(mats.steel, 0.20, 0.66, barrelY, 0, 0.0138, 0.0122, 18, true, true)
	// Breacher stand-off muzzle brake
	mshgAddCylinderX(mats.hardware, 0.66, 0.695, barrelY, 0, 0.0145, 0.0145, 14, true, true)
	// Elevated front blade sight with glowing tritium dot
	mshgAddBox(mats.steel, 0.635, barrelY+0.020, 0, 0.018, 0.018, 0.008)
	mshgAddBox(mats.emissive, 0.631, barrelY+0.026, 0, 0.005, 0.005, 0.005)

	// Full-length extended magazine tube
	magY := recY - 0.011
	mshgAddCylinderX(mats.steel, 0.20, 0.65, magY, 0, 0.0116, 0.0116, 16, true, true)
	mshgAddCylinderX(mats.hardware, 0.65, 0.668, magY, 0, 0.0128, 0.0122, 14, true, true)
	// Tactical barrel clamp with side sling stud
	mshgAddBox(mats.steel, 0.615, (barrelY+magY)*0.5, 0, 0.020, 0.048, 0.026)
	mshgAddCylinderZ(mats.hardware, 0.615, magY, -0.022, -0.013, 0.004, 0.004, 8, true, true)

	// Ribbed tactical polymer forend with lower accessory rail
	mshgAddBox(mats.stock, 0.37, magY-0.004, 0, 0.185, 0.038, 0.038)
	for i := 0; i < 8; i++ {
		rx := 0.292 + float64(i)*0.022
		mshgAddBox(mats.stock, rx, magY-0.004, 0, 0.010, 0.042, 0.042)
	}
	mshgAddBox(mats.hardware, 0.37, magY-0.026, 0, 0.11, 0.006, 0.018)
	// Twin action bars
	mshgAddBox(mats.hardware, 0.24, magY+0.002, 0.015, 0.09, 0.005, 0.003)
	mshgAddBox(mats.hardware, 0.24, magY+0.002, -0.015, 0.09, 0.005, 0.003)

	// Dedicated tactical pistol grip
	mshgAddOrientedBox(mats.stock, mshgVec3{-0.018, recY - 0.072, 0},
		mshgVec3{0.92, 0.39, 0}, mshgVec3{-0.39, 0.92, 0}, mshgVec3{0, 0, 1}, 0.036, 0.105, 0.032)

	// Collapsible tactical stock with buffer tube, cheek riser, and recoil pad
	mshgAddCylinderX(mats.steel, -0.24, 0.0, recY+0.006, 0, 0.015, 0.015, 14, true, true)
	mshgAddLoftX(mats.stock, -0.315, recY-0.078, recY+0.024, 0.038, -0.175, recY-0.022, recY+0.024, 0.036)
	// Cheek riser saddle
	mshgAddBox(mats.stock, -0.21, recY+0.027, 0, 0.11, 0.014, 0.038)
	// Lower strut brace
	mshgAddOrientedBox(mats.stock, mshgVec3{-0.15, recY - 0.045, 0},
		mshgVec3{0.93, 0.37, 0}, mshgVec3{-0.37, 0.93, 0}, mshgVec3{0, 0, 1}, 0.145, 0.018, 0.022)
	// Rubber buttpad
	mshgAddBox(mats.steel, -0.322, recY-0.027, 0, 0.014, 0.104, 0.040)

	if opts.heatshield {
		mshgAddHeatshield(mats, 0.22, 0.59, barrelY, 0.0132, 0)
	}
	if opts.saddle {
		mshgAddSideSaddle(mats, 0.105, recY+0.002, -0.021)
	}
}

func mshgBuildDrum(mats *mshgMaterials, opts mshgOptions) {
	const recY = 0.20
	// Heavy boxy automatic shotgun receiver
	mshgAddBox(mats.steel, 0.11, recY, 0, 0.27, 0.082, 0.048)
	// Side charging handle (+Z) and ejection port
	mshgAddBox(mats.hardware, 0.15, recY+0.014, 0.0245, 0.075, 0.022, 0.004)
	mshgAddCylinderZ(mats.hardware, 0.195, recY+0.014, 0.024, 0.046, 0.0055, 0.0065, 10, true, true)

	// Raised top carry-handle rail
	mshgAddBox(mats.steel, 0.00, recY+0.060, 0, 0.032, 0.040, 0.028)
	mshgAddBox(mats.steel, 0.22, recY+0.060, 0, 0.032, 0.040, 0.028)
	mshgAddBox(mats.steel, 0.11, recY+0.078, 0, 0.26, 0.014, 0.028)
	mshgAddPicatinnyRail(mats.steel, -0.01, 0.23, recY+0.085, 0)
	// Red-dot / iron sight pip on carry handle
	mshgAddBox(mats.emissive, 0.225, recY+0.097, 0, 0.006, 0.006, 0.006)

	// Trigger group
	mshgAddTriggerGroup(mats, 0.025, recY-0.041, 0, false)

	// Cylindrical drum magazine beneath forward receiver (axis along X so flat circular face faces front/back)
	drumX := 0.155
	drumY := recY - 0.118
	// Feed tower
	mshgAddBox(mats.steel, drumX, recY-0.056, 0, 0.052, 0.042, 0.036)
	// Main cylindrical drum body
	mshgAddCylinderX(mats.steel, drumX-0.034, drumX+0.034, drumY, 0, 0.082, 0.082, 24, true, true)
	// Front & rear reinforcement bezel rings + central winding key hub
	mshgAddCylinderX(mats.stock, drumX-0.038, drumX-0.032, drumY, 0, 0.072, 0.072, 20, true, true)
	mshgAddCylinderX(mats.stock, drumX+0.032, drumX+0.038, drumY, 0, 0.072, 0.072, 20, true, true)
	mshgAddCylinderX(mats.hardware, drumX+0.036, drumX+0.046, drumY, 0, 0.022, 0.018, 12, false, true)
	// Radial ribs on front face of drum
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dy := math.Sin(ang) * 0.046
		dz := math.Cos(ang) * 0.046
		mshgAddBox(mats.hardware, drumX+0.038, drumY+dy, dz, 0.005, 0.010, 0.010)
	}

	// Ventilated rectangular handguard shroud & heavy barrel
	barrelY := recY + 0.014
	mshgAddBox(mats.stock, 0.355, recY+0.006, 0, 0.22, 0.056, 0.044)
	// Cooling slots accent strips along shroud
	for i := 0; i < 5; i++ {
		sx := 0.275 + float64(i)*0.038
		mshgAddBox(mats.hardware, sx, recY+0.012, 0.0225, 0.022, 0.012, 0.003)
		mshgAddBox(mats.hardware, sx, recY+0.012, -0.0225, 0.022, 0.012, 0.003)
	}
	// Heavy barrel protruding through handguard + ported muzzle brake
	mshgAddCylinderX(mats.steel, 0.24, 0.61, barrelY, 0, 0.0155, 0.0140, 18, true, true)
	mshgAddBox(mats.hardware, 0.625, barrelY, 0, 0.042, 0.032, 0.030)
	// Front sight post
	mshgAddBox(mats.steel, 0.56, barrelY+0.024, 0, 0.016, 0.022, 0.008)

	// Ergonomic pistol grip
	mshgAddOrientedBox(mats.stock, mshgVec3{-0.035, recY - 0.082, 0},
		mshgVec3{0.92, 0.39, 0}, mshgVec3{-0.39, 0.92, 0}, mshgVec3{0, 0, 1}, 0.038, 0.110, 0.034)

	// Heavy inline combat buttstock
	mshgAddLoftX(mats.stock, -0.275, recY-0.068, recY+0.036, 0.044, -0.025, recY-0.036, recY+0.036, 0.044)
	mshgAddBox(mats.steel, -0.285, recY-0.016, 0, 0.018, 0.106, 0.046)

	if opts.heatshield {
		mshgAddHeatshield(mats, 0.26, 0.55, barrelY, 0.016, 0)
	}
	if opts.saddle {
		mshgAddSideSaddle(mats, 0.11, recY+0.004, -0.024)
	}
}

func mshgBuildSciFi(mats *mshgMaterials, opts mshgOptions) {
	const recY = 0.17
	// Angular main receiver chassis
	mshgAddBox(mats.steel, 0.10, recY, 0, 0.28, 0.092, 0.056)
	// Faceted upper armor cowling
	mshgAddLoftX(mats.stock, -0.04, recY+0.046, recY+0.066, 0.044, 0.25, recY+0.046, recY+0.062, 0.048)
	// Lower beveled chassis skirt
	mshgAddLoftX(mats.stock, 0.02, recY-0.062, recY-0.046, 0.044, 0.24, recY-0.058, recY-0.046, 0.048)

	// Holographic optic hood + glowing reticle bar
	mshgAddBox(mats.steel, 0.08, recY+0.084, 0.018, 0.095, 0.036, 0.006)
	mshgAddBox(mats.steel, 0.08, recY+0.084, -0.018, 0.095, 0.036, 0.006)
	mshgAddBox(mats.steel, 0.08, recY+0.101, 0, 0.095, 0.006, 0.042)
	mshgAddBox(mats.emissive, 0.08, recY+0.082, 0, 0.006, 0.016, 0.022)

	// Twin side glowing flechette ammo charge cells
	for _, side := range []float64{-1, 1} {
		cz := side * 0.032
		mshgAddCylinderX(mats.hardware, 0.02, 0.18, recY+0.006, cz, 0.013, 0.013, 12, true, true)
		mshgAddCylinderX(mats.emissive, 0.04, 0.16, recY+0.006, cz+side*0.002, 0.0105, 0.0105, 12, true, true)
		// End retention clamps
		mshgAddBox(mats.steel, 0.035, recY+0.006, cz, 0.016, 0.030, 0.018)
		mshgAddBox(mats.steel, 0.165, recY+0.006, cz, 0.016, 0.030, 0.018)
	}

	// Dual-vented angular muzzle shroud (X=0.24..0.62)
	barrelY := recY + 0.014
	// Outer armored shroud top and bottom rails
	mshgAddBox(mats.steel, 0.43, barrelY+0.028, 0, 0.38, 0.016, 0.048)
	mshgAddBox(mats.steel, 0.43, barrelY-0.026, 0, 0.36, 0.018, 0.046)
	// Dual side shroud plates with glowing energy vents
	for _, side := range []float64{-1, 1} {
		sz := side * 0.024
		mshgAddBox(mats.stock, 0.32, barrelY+0.002, sz, 0.16, 0.044, 0.008)
		mshgAddBox(mats.steel, 0.51, barrelY+0.002, sz, 0.20, 0.046, 0.008)
		// Twin emissive accelerator vent slits per side
		mshgAddBox(mats.emissive, 0.46, barrelY+0.008, sz+side*0.003, 0.085, 0.008, 0.004)
		mshgAddBox(mats.emissive, 0.46, barrelY-0.008, sz+side*0.003, 0.085, 0.008, 0.004)
	}
	// Recessed twin accelerator barrels inside shroud
	mshgAddCylinderX(mats.hardware, 0.24, 0.635, barrelY+0.010, 0, 0.0105, 0.0105, 14, true, true)
	mshgAddCylinderX(mats.hardware, 0.24, 0.635, barrelY-0.010, 0, 0.0105, 0.0105, 14, true, true)
	// Angular muzzle compensator jaws
	mshgAddBox(mats.steel, 0.63, barrelY+0.026, 0, 0.052, 0.014, 0.048)
	mshgAddBox(mats.steel, 0.63, barrelY-0.024, 0, 0.052, 0.014, 0.048)

	// Angled pump foregrip under shroud
	mshgAddLoftX(mats.stock, 0.27, recY-0.058, recY-0.020, 0.044, 0.46, recY-0.048, recY-0.020, 0.040)
	mshgAddBox(mats.emissive, 0.365, recY-0.044, 0.022, 0.12, 0.005, 0.003)
	mshgAddBox(mats.emissive, 0.365, recY-0.044, -0.022, 0.12, 0.005, 0.003)

	// Full handguard pistol grip + trigger
	mshgAddTriggerGroup(mats, 0.04, recY-0.048, 0, false)
	mshgAddOrientedBox(mats.stock, mshgVec3{-0.015, recY - 0.095, 0},
		mshgVec3{0.92, 0.39, 0}, mshgVec3{-0.39, 0.92, 0}, mshgVec3{0, 0, 1}, 0.040, 0.112, 0.036)
	// Full knuckle guard connecting grip base to forward chassis
	mshgAddBox(mats.steel, 0.045, recY-0.140, 0, 0.11, 0.012, 0.028)
	mshgAddOrientedBox(mats.steel, mshgVec3{0.105, recY - 0.098, 0},
		mshgVec3{0.34, 0.94, 0}, mshgVec3{-0.94, 0.34, 0}, mshgVec3{0, 0, 1}, 0.095, 0.014, 0.026)

	// Reinforced angular sci-fi buttstock
	mshgAddLoftX(mats.stock, -0.28, recY-0.088, recY+0.048, 0.050, -0.04, recY-0.046, recY+0.048, 0.052)
	mshgAddBox(mats.steel, -0.292, recY-0.020, 0, 0.022, 0.138, 0.052)
	// Charge status bar on stock spine
	mshgAddBox(mats.emissive, -0.15, recY+0.050, 0, 0.11, 0.005, 0.014)

	if opts.heatshield {
		mshgAddHeatshield(mats, 0.25, 0.58, barrelY+0.010, 0.024, 0)
	}
	if opts.saddle {
		mshgAddSideSaddle(mats, 0.10, recY-0.006, -0.038)
	}
}

// mshgAddLooseShells scatters N 12-gauge shotgun shells beside the shotgun, all grounded cleanly on Y=0.
func mshgAddLooseShells(mats *mshgMaterials, count int, rng *mshgRNG) {
	if count <= 0 {
		return
	}
	const shellRadius = 0.0112 // outer brass rim radius so lying shells rest cleanly at y=0
	for i := 0; i < count; i++ {
		row := i / 4
		col := i % 4
		// Place shells in a neat but natural cluster beside the receiver on the +Z side
		baseX := -0.06 + float64(col)*0.085 + rng.rangeF(-0.016, 0.016)
		baseZ := 0.105 + float64(row)*0.082 + rng.rangeF(-0.014, 0.014)

		if i%3 == 0 {
			// Standing upright on its brass base (y=0)
			mshgAddShell(mats.hull, mats.brass, mshgVec3{baseX, 0, baseZ}, mshgVec3{0, 1, 0})
		} else {
			// Lying horizontally on the ground plane (center at y=shellRadius)
			yaw := rng.rangeF(0, 2.0*math.Pi)
			dir := mshgVec3{math.Cos(yaw), 0, math.Sin(yaw)}
			// Shift start back by half-length so shell stays centered on (baseX, baseZ)
			p0 := mshgVec3{
				x: baseX - dir.x*0.034,
				y: shellRadius,
				z: baseZ - dir.z*0.034,
			}
			mshgAddShell(mats.hull, mats.brass, p0, dir)
		}
	}
}

type mshgFinishPalette struct {
	steelColor    [3]float32
	steelMetal    float32
	steelRough    float32
	stockColor    [3]float32
	stockMetal    float32
	stockRough    float32
	hardwareColor [3]float32
	hardwareMetal float32
	hardwareRough float32
	hullColor     [3]float32
	hullRough     float32
	brassColor    [3]float32
	brassRough    float32
	emissiveColor [3]float32
	emissiveGlow  [3]float32
}

func mshgPaletteForFinish(finish string) mshgFinishPalette {
	switch finish {
	case "tactical":
		return mshgFinishPalette{
			steelColor:    [3]float32{0.118, 0.125, 0.141},
			steelMetal:    0.78,
			steelRough:    0.48,
			stockColor:    [3]float32{0.106, 0.114, 0.125},
			stockMetal:    0.06,
			stockRough:    0.72,
			hardwareColor: [3]float32{0.290, 0.310, 0.337},
			hardwareMetal: 0.86,
			hardwareRough: 0.32,
			hullColor:     [3]float32{0.722, 0.114, 0.094},
			hullRough:     0.38,
			brassColor:    [3]float32{0.812, 0.639, 0.286},
			brassRough:    0.24,
			emissiveColor: [3]float32{0.95, 0.22, 0.14},
			emissiveGlow:  [3]float32{1.70, 0.28, 0.16},
		}
	case "weathered":
		return mshgFinishPalette{
			steelColor:    [3]float32{0.231, 0.220, 0.208},
			steelMetal:    0.72,
			steelRough:    0.58,
			stockColor:    [3]float32{0.290, 0.200, 0.141},
			stockMetal:    0.02,
			stockRough:    0.78,
			hardwareColor: [3]float32{0.463, 0.447, 0.416},
			hardwareMetal: 0.80,
			hardwareRough: 0.46,
			hullColor:     [3]float32{0.561, 0.149, 0.118},
			hullRough:     0.55,
			brassColor:    [3]float32{0.612, 0.482, 0.235},
			brassRough:    0.44,
			emissiveColor: [3]float32{0.95, 0.52, 0.14},
			emissiveGlow:  [3]float32{1.50, 0.72, 0.18},
		}
	case "chrome":
		return mshgFinishPalette{
			steelColor:    [3]float32{0.784, 0.804, 0.831},
			steelMetal:    0.96,
			steelRough:    0.16,
			stockColor:    [3]float32{0.227, 0.133, 0.086},
			stockMetal:    0.04,
			stockRough:    0.48,
			hardwareColor: [3]float32{0.863, 0.882, 0.910},
			hardwareMetal: 0.98,
			hardwareRough: 0.12,
			hullColor:     [3]float32{0.745, 0.110, 0.090},
			hullRough:     0.34,
			brassColor:    [3]float32{0.843, 0.675, 0.310},
			brassRough:    0.20,
			emissiveColor: [3]float32{0.25, 0.85, 0.98},
			emissiveGlow:  [3]float32{0.35, 1.40, 1.80},
		}
	case "scifi":
		return mshgFinishPalette{
			steelColor:    [3]float32{0.145, 0.173, 0.212},
			steelMetal:    0.88,
			steelRough:    0.28,
			stockColor:    [3]float32{0.227, 0.267, 0.314},
			stockMetal:    0.24,
			stockRough:    0.42,
			hardwareColor: [3]float32{0.557, 0.604, 0.659},
			hardwareMetal: 0.92,
			hardwareRough: 0.22,
			hullColor:     [3]float32{0.851, 0.231, 0.110},
			hullRough:     0.34,
			brassColor:    [3]float32{0.788, 0.533, 0.220},
			brassRough:    0.26,
			emissiveColor: [3]float32{0.133, 0.847, 1.000},
			emissiveGlow:  [3]float32{0.28, 1.75, 2.20},
		}
	default: // wood
		return mshgFinishPalette{
			steelColor:    [3]float32{0.173, 0.188, 0.212},
			steelMetal:    0.85,
			steelRough:    0.34,
			stockColor:    [3]float32{0.361, 0.220, 0.125},
			stockMetal:    0.02,
			stockRough:    0.62,
			hardwareColor: [3]float32{0.659, 0.682, 0.714},
			hardwareMetal: 0.90,
			hardwareRough: 0.26,
			hullColor:     [3]float32{0.722, 0.114, 0.094},
			hullRough:     0.38,
			brassColor:    [3]float32{0.812, 0.639, 0.286},
			brassRough:    0.24,
			emissiveColor: [3]float32{0.95, 0.22, 0.14},
			emissiveGlow:  [3]float32{1.50, 0.25, 0.14},
		}
	}
}

func mshgBuild(opts mshgOptions) (*scenemodel.Built, mshgReport, error) {
	mats := &mshgMaterials{
		steel:    &mshgSubmesh{},
		stock:    &mshgSubmesh{},
		hardware: &mshgSubmesh{},
		hull:     &mshgSubmesh{},
		brass:    &mshgSubmesh{},
		emissive: &mshgSubmesh{},
	}

	switch opts.preset {
	case "pump":
		mshgBuildPump(mats, opts)
	case "double":
		mshgBuildDouble(mats, opts, false)
	case "sawedoff":
		mshgBuildDouble(mats, opts, true)
	case "tactical":
		mshgBuildTactical(mats, opts)
	case "drum":
		mshgBuildDrum(mats, opts)
	case "scifi":
		mshgBuildSciFi(mats, opts)
	default:
		return nil, mshgReport{}, fmt.Errorf("gen mesh shotgun: unknown style %q", opts.preset)
	}

	// Ground the shotgun itself cleanly on Y=0 before placing loose shells on Y=0.
	gunMinY := mats.minY()
	if gunMinY != 0 {
		for _, sub := range mats.all() {
			sub.translateY(-gunMinY)
		}
	}

	// Scatter loose 12-gauge shells directly on Y=0 beside the gun.
	rng := mshgNewRNG(opts.seed)
	mshgAddLooseShells(mats, opts.shells, rng)

	// Apply uniform scale around origin (preserving Y=0 grounding).
	if opts.scale != 1.0 {
		for _, sub := range mats.all() {
			sub.scaleUniform(opts.scale)
		}
	}

	pal := mshgPaletteForFinish(opts.finish)
	matDefs := []struct {
		sub *mshgSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "shotgun_receiver_steel",
				BaseColor: math3d.Vec4{X: pal.steelColor[0], Y: pal.steelColor[1], Z: pal.steelColor[2], W: 1.0},
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: mats.stock,
			mat: scenemodel.Material{
				Name:      "shotgun_stock_furniture",
				BaseColor: math3d.Vec4{X: pal.stockColor[0], Y: pal.stockColor[1], Z: pal.stockColor[2], W: 1.0},
				Roughness: pal.stockRough,
				Metallic:  pal.stockMetal,
			},
		},
		{
			sub: mats.hardware,
			mat: scenemodel.Material{
				Name:      "shotgun_bolt_hardware",
				BaseColor: math3d.Vec4{X: pal.hardwareColor[0], Y: pal.hardwareColor[1], Z: pal.hardwareColor[2], W: 1.0},
				Roughness: pal.hardwareRough,
				Metallic:  pal.hardwareMetal,
			},
		},
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:      "shotgun_shell_hull",
				BaseColor: math3d.Vec4{X: pal.hullColor[0], Y: pal.hullColor[1], Z: pal.hullColor[2], W: 1.0},
				Roughness: pal.hullRough,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "shotgun_shell_brass",
				BaseColor: math3d.Vec4{X: pal.brassColor[0], Y: pal.brassColor[1], Z: pal.brassColor[2], W: 1.0},
				Roughness: pal.brassRough,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "shotgun_emissive_cell",
				BaseColor: math3d.Vec4{X: pal.emissiveColor[0], Y: pal.emissiveColor[1], Z: pal.emissiveColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.emissiveGlow[0], Y: pal.emissiveGlow[1], Z: pal.emissiveGlow[2]},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shotgun")
	if err := root.AddChild(node); err != nil {
		return nil, mshgReport{}, fmt.Errorf("gen mesh shotgun: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shotgun": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shotgun",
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

	rep := mshgReport{
		Preset:     opts.preset,
		Finish:     opts.finish,
		Scale:      opts.scale,
		Shells:     opts.shells,
		Saddle:     opts.saddle,
		Heatshield: opts.heatshield,
		Seed:       opts.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mshgCleanVec3(bMin),
		BoundsMax:  mshgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mshgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Round(v[i]*1e5) / 1e5
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mshgWriteGLB(outPath string, opts mshgOptions) (mshgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshgReport{}, errors.New("gen mesh shotgun: output path is required")
	}

	built, rep, err := mshgBuild(opts)
	if err != nil {
		return mshgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshgReport{}, fmt.Errorf("gen mesh shotgun: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mshgReport{}, fmt.Errorf("gen mesh shotgun: mkdir: %w", err)
	}
	if err := mshgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mshgReport{}, fmt.Errorf("gen mesh shotgun: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mshgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshotgun-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
