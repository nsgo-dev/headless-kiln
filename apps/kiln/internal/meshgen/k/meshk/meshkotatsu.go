package meshk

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

var MeshkotatsuCommand = &clikit.Command{
	Name:    "meshkotatsu",
	Summary: "Generate procedural Japanese kotatsu heated table setpieces (classic, ryokan, modern, round, summer, hearth)",
	Define:  mktsDefine,
}

const (
	mktsDefaultPreset   = "classic"
	mktsDefaultScale    = 1.0
	mktsDefaultCushions = 4
	mktsDefaultSeed     = int64(1)
	mktsMinCushions     = 0
	mktsMaxCushions     = 4
)

type mktsOptions struct {
	Preset   string
	Scale    float64
	Cushions int
	Tea      bool
	Tatami   bool
	Color    string
	Seed     int64
}

type mktsReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Cushions  int        `json:"cushions"`
	Tea       bool       `json:"tea"`
	Tatami    bool       `json:"tatami"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mktsResult struct {
	clikit.Result
	mktsReport
}

func mktsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		cushions int
		tea      bool
		tatami   bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mktsDefaultPreset, "kotatsu `style`: classic, ryokan, modern, round, summer, or hearth")
	fs.Float64Var(&scale, "scale", mktsDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&cushions, "cushions", mktsDefaultCushions, "number of zabuton floor `cushions` or zaisu chairs (0..4)")
	fs.BoolVar(&tea, "tea", true, "include teapot, teacups, and mikan tangerine bowl (or style tabletop props)")
	fs.BoolVar(&tatami, "tatami", true, "include woven tatami floor mat base with brocade border")
	fs.StringVar(&color, "color", "", "fabric `color` theme: indigo, crimson, plaid, cream, or matcha (empty uses style default)")
	fs.Int64Var(&seed, "seed", mktsDefaultSeed, "deterministic PRNG `seed` for prop and fabric variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh kotatsu takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kotatsu needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classic", "ryokan", "modern", "round", "summer", "hearth":
		default:
			return clikit.Usagef("-style must be classic, ryokan, modern, round, summer, or hearth, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if cushions < mktsMinCushions || cushions > mktsMaxCushions {
			return clikit.Usagef("-cushions must be in [%d, %d], got %d", mktsMinCushions, mktsMaxCushions, cushions)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "indigo", "crimson", "plaid", "cream", "matcha":
		default:
			return clikit.Usagef("-color must be indigo, crimson, plaid, cream, or matcha, got %q", color)
		}

		opts := mktsOptions{
			Preset:   preset,
			Scale:    scale,
			Cushions: cushions,
			Tea:      tea,
			Tatami:   tatami,
			Color:    color,
			Seed:     seed,
		}

		rep, err := mktsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mktsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshkotatsu"},
			mktsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, cushions=%d, tea=%t, tatami=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Cushions, rep.Tea, rep.Tatami, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mktsRNG is a deterministic SplitMix64 generator for reproducible procedural variation.
type mktsRNG struct {
	state uint64
}

func mktsNewRNG(seed int64) *mktsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mktsRNG{state: s}
}

func (r *mktsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mktsRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mktsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mktsVec3 struct {
	x, y, z float64
}

func mktsAdd(a, b mktsVec3) mktsVec3            { return mktsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mktsSub(a, b mktsVec3) mktsVec3            { return mktsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mktsScale3(a mktsVec3, s float64) mktsVec3 { return mktsVec3{a.x * s, a.y * s, a.z * s} }

func mktsCross(a, b mktsVec3) mktsVec3 {
	return mktsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mktsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mktsUnit(a mktsVec3) mktsVec3 {
	nx, ny, nz := mktsNormalize3(a.x, a.y, a.z)
	return mktsVec3{nx, ny, nz}
}

func mktsRotY(p mktsVec3, angle float64) mktsVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mktsVec3{
		x: p.x*c + p.z*s,
		y: p.y,
		z: -p.x*s + p.z*c,
	}
}

func mktsOrthoBasis(axis mktsVec3) (mktsVec3, mktsVec3, mktsVec3) {
	w := mktsUnit(axis)
	ref := mktsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mktsVec3{1, 0, 0}
	}
	u := mktsUnit(mktsCross(ref, w))
	v := mktsUnit(mktsCross(w, u))
	return u, v, w
}

// mktsSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mktsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mktsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mktsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mktsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mktsSubmesh) addQuad(a, b, c, d, n mktsVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// mktsAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mktsAddBox(m *mktsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mktsAddBoxYaw(m, cx, cy, cz, sx, sy, sz, 0)
}

// mktsAddBoxYaw adds a box rotated around Y by yaw radians, centered at (cx, cy, cz).
func mktsAddBoxYaw(m *mktsSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xform := func(lx, ly, lz float64) mktsVec3 {
		r := mktsRotY(mktsVec3{lx, ly, lz}, yaw)
		return mktsVec3{cx + r.x, cy + r.y, cz + r.z}
	}
	nform := func(nx, ny, nz float64) mktsVec3 {
		return mktsUnit(mktsRotY(mktsVec3{nx, ny, nz}, yaw))
	}

	// +Y top
	m.addQuad(xform(-hx, hy, -hz), xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), nform(0, 1, 0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(xform(-hx, -hy, hz), xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), nform(0, -1, 0), 0, 0, sx, sz)
	// +X right
	m.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), nform(1, 0, 0), 0, 0, sz, sy)
	// -X left
	m.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), nform(-1, 0, 0), 0, 0, sz, sy)
	// +Z front
	m.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), nform(0, 0, 1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), nform(0, 0, -1), 0, 0, sx, sy)
}

// mktsAddBeveledBox adds a rectangular slab with chamfered top and bottom edges.
func mktsAddBeveledBox(m *mktsSubmesh, cx, cy, cz, sx, sy, sz, bevel float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.25)
	if b <= 1e-5 {
		mktsAddBox(m, cx, cy, cz, sx, sy, sz)
		return
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-b, hy-b, hz-b

	// Vertical profile rings: bottom-inner, bottom-outer, top-outer, top-inner.
	type ringSpec struct {
		y, rx, rz float64
	}
	rings := []ringSpec{
		{cy - hy, ix, iz},
		{cy - iy, hx, hz},
		{cy + iy, hx, hz},
		{cy + hy, ix, iz},
	}

	corners := func(r ringSpec) [4]mktsVec3 {
		return [4]mktsVec3{
			{cx - r.rx, r.y, cz + r.rz}, // front-left
			{cx + r.rx, r.y, cz + r.rz}, // front-right
			{cx + r.rx, r.y, cz - r.rz}, // back-right
			{cx - r.rx, r.y, cz - r.rz}, // back-left
		}
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		c0 := corners(rings[ri])
		c1 := corners(rings[ri+1])
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			p00, p10 := c0[side], c0[next]
			p11, p01 := c1[next], c1[side]
			n := mktsUnit(mktsCross(mktsSub(p10, p00), mktsSub(p01, p00)))
			m.addQuad(p00, p10, p11, p01, n, 0, float64(ri)/3.0, 1, float64(ri+1)/3.0)
		}
	}

	// Top face (+Y)
	topC := corners(rings[3])
	m.addQuad(topC[0], topC[1], topC[2], topC[3], mktsVec3{0, 1, 0}, 0, 0, sx, sz)
	// Bottom face (-Y)
	botC := corners(rings[0])
	m.addQuad(botC[3], botC[2], botC[1], botC[0], mktsVec3{0, -1, 0}, 0, 0, sx, sz)
}

// mktsAddCylinder adds a closed tapered cylinder along Y from y0 to y1.
func mktsAddCylinder(m *mktsSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 <= y0 || (r0 <= 0 && r1 <= 0) || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := 0; i < segs; i++ {
		t0 := 2 * math.Pi * float64(i) / float64(segs)
		t1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v00 := m.addVertex(cx+r0*c0, y0, cz+r0*s0, nr*c0, ny, nr*s0, u0, 0)
		v10 := m.addVertex(cx+r0*c1, y0, cz+r0*s1, nr*c1, ny, nr*s1, u1, 0)
		v11 := m.addVertex(cx+r1*c1, y1, cz+r1*s1, nr*c1, ny, nr*s1, u1, 1)
		v01 := m.addVertex(cx+r1*c0, y1, cz+r1*s0, nr*c0, ny, nr*s0, u0, 1)
		m.addTri(v00, v11, v10)
		m.addTri(v00, v01, v11)
	}

	if r1 > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			t := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			ring[i] = m.addVertex(cx+r1*c, y1, cz+r1*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, ring[next], ring[i])
		}
	}

	if r0 > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			t := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			ring[i] = m.addVertex(cx+r0*c, y0, cz+r0*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, ring[i], ring[next])
		}
	}
}

// mktsAddLathe revolves a (radius, y) profile around the Y axis at (cx, cz).
func mktsAddLathe(m *mktsSubmesh, cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Compute smooth profile normals.
	profN := make([][2]float64, rings)
	for i := 0; i < rings; i++ {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == rings-1:
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for ascending profile is (dy, -dr).
		l := math.Hypot(dy, dr)
		if l < 1e-12 {
			profN[i] = [2]float64{1, 0}
		} else {
			profN[i] = [2]float64{dy / l, -dr / l}
		}
	}

	grid := make([][]uint32, rings)
	for r := 0; r < rings; r++ {
		rad := profile[r][0]
		y := profile[r][1]
		nr, ny := profN[r][0], profN[r][1]
		vCoord := float64(r) / float64(rings-1)
		grid[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			uCoord := float64(i) / float64(segs)
			grid[r][i] = m.addVertex(cx+rad*c, y, cz+rad*s, nr*c, ny, nr*s, uCoord, vCoord)
		}
	}

	for r := 0; r < rings-1; r++ {
		for i := 0; i < segs; i++ {
			a := grid[r][i]
			b := grid[r][i+1]
			c := grid[r+1][i+1]
			d := grid[r+1][i]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		rad, y := profile[0][0], profile[0][1]
		center := m.addVertex(cx, y, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			t := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			ring[i] = m.addVertex(cx+rad*c, y, cz+rad*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}

	if capTop && profile[rings-1][0] > 1e-6 {
		rad, y := profile[rings-1][0], profile[rings-1][1]
		center := m.addVertex(cx, y, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			t := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			ring[i] = m.addVertex(cx+rad*c, y, cz+rad*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

// mktsAddEllipsoid adds a smooth ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mktsAddEllipsoid(m *mktsSubmesh, cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || slices < 4 || stacks < 3 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for j := 0; j <= stacks; j++ {
		phi := math.Pi * float64(j) / float64(stacks)
		sp, cp := math.Sin(phi), math.Cos(phi)
		v := float64(j) / float64(stacks)
		grid[j] = make([]uint32, slices+1)
		for i := 0; i <= slices; i++ {
			theta := 2 * math.Pi * float64(i) / float64(slices)
			st, ct := math.Sin(theta), math.Cos(theta)
			u := float64(i) / float64(slices)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / rx
			ny := cp / ry
			nz := sp * st / rz
			grid[j][i] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := grid[j][i]
			b := grid[j][i+1]
			c := grid[j+1][i+1]
			d := grid[j+1][i]
			if j > 0 {
				m.addTri(a, b, c)
			}
			if j < stacks-1 {
				m.addTri(a, c, d)
			}
		}
	}
}

// mktsAddTube adds a closed tube sweeping a circular cross-section along a polyline.
func mktsAddTube(m *mktsSubmesh, pts []mktsVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(pts))
	for i, p := range pts {
		var tangent mktsVec3
		switch {
		case i == 0:
			tangent = mktsSub(pts[1], pts[0])
		case i == len(pts)-1:
			tangent = mktsSub(pts[i], pts[i-1])
		default:
			tangent = mktsSub(pts[i+1], pts[i-1])
		}
		u, v, _ := mktsOrthoBasis(tangent)
		vCoord := float64(i) / float64(len(pts)-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			a := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			n := mktsAdd(mktsScale3(u, ca), mktsScale3(v, sa))
			pos := mktsAdd(p, mktsScale3(n, radius))
			rings[i][s] = m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, float64(s)/float64(segs), vCoord)
		}
	}
	for i := 0; i < len(pts)-1; i++ {
		for s := 0; s < segs; s++ {
			a := rings[i][s]
			b := rings[i][s+1]
			c := rings[i+1][s+1]
			d := rings[i+1][s]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// mktsAddSmoothGrid emits a grid of positions with smoothly averaged vertex normals.
func mktsAddSmoothGrid(m *mktsSubmesh, pts [][]mktsVec3, uvs [][][2]float64, flip bool) {
	rows := len(pts)
	if rows < 2 {
		return
	}
	cols := len(pts[0])
	if cols < 2 {
		return
	}

	norms := make([][]mktsVec3, rows)
	for r := 0; r < rows; r++ {
		norms[r] = make([]mktsVec3, cols)
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			p00 := pts[r][c]
			p10 := pts[r][c+1]
			p11 := pts[r+1][c+1]
			p01 := pts[r+1][c]
			var n1, n2 mktsVec3
			if flip {
				n1 = mktsCross(mktsSub(p11, p00), mktsSub(p10, p00))
				n2 = mktsCross(mktsSub(p01, p00), mktsSub(p11, p00))
			} else {
				n1 = mktsCross(mktsSub(p10, p00), mktsSub(p11, p00))
				n2 = mktsCross(mktsSub(p11, p00), mktsSub(p01, p00))
			}
			norms[r][c] = mktsAdd(norms[r][c], mktsAdd(n1, n2))
			norms[r][c+1] = mktsAdd(norms[r][c+1], n1)
			norms[r+1][c+1] = mktsAdd(norms[r+1][c+1], mktsAdd(n1, n2))
			norms[r+1][c] = mktsAdd(norms[r+1][c], n2)
		}
	}

	idx := make([][]uint32, rows)
	for r := 0; r < rows; r++ {
		idx[r] = make([]uint32, cols)
		for c := 0; c < cols; c++ {
			p := pts[r][c]
			n := mktsUnit(norms[r][c])
			uv := uvs[r][c]
			idx[r][c] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, uv[0], uv[1])
		}
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			a := idx[r][c]
			b := idx[r][c+1]
			cc := idx[r+1][c+1]
			d := idx[r+1][c]
			if flip {
				m.addTri(a, cc, b)
				m.addTri(a, d, cc)
			} else {
				m.addTri(a, b, cc)
				m.addTri(a, cc, d)
			}
		}
	}
}

type mktsPalette struct {
	wood         [3]float64
	woodRough    float64
	futon        [3]float64
	cushion      [3]float64
	bamboo       [3]float64
	mikan        [3]float64
	ceramicIron  [3]float64
	ironMetal    float64
	tatami       [3]float64
	tatamiBorder [3]float64
	ember        [3]float64
}

func mktsDefaultColorForPreset(preset string) string {
	switch preset {
	case "ryokan":
		return "crimson"
	case "modern":
		return "cream"
	case "round":
		return "plaid"
	case "summer":
		return "matcha"
	default:
		return "indigo"
	}
}

func mktsPaletteFor(preset, color string) mktsPalette {
	p := mktsPalette{
		wood:         [3]float64{0.46, 0.29, 0.16},
		woodRough:    0.36,
		futon:        [3]float64{0.16, 0.24, 0.42},
		cushion:      [3]float64{0.22, 0.30, 0.48},
		bamboo:       [3]float64{0.72, 0.56, 0.32},
		mikan:        [3]float64{0.94, 0.44, 0.06},
		ceramicIron:  [3]float64{0.14, 0.14, 0.15},
		ironMetal:    0.55,
		tatami:       [3]float64{0.71, 0.68, 0.48},
		tatamiBorder: [3]float64{0.14, 0.17, 0.20},
		ember:        [3]float64{0.96, 0.30, 0.05},
	}

	switch preset {
	case "ryokan":
		p.wood = [3]float64{0.34, 0.20, 0.11}
		p.woodRough = 0.32
		p.tatamiBorder = [3]float64{0.18, 0.12, 0.10}
	case "modern":
		p.wood = [3]float64{0.76, 0.65, 0.50}
		p.woodRough = 0.44
		p.ceramicIron = [3]float64{0.24, 0.26, 0.29}
		p.ironMetal = 0.42
	case "round":
		p.wood = [3]float64{0.52, 0.34, 0.19}
		p.woodRough = 0.35
	case "summer":
		p.wood = [3]float64{0.56, 0.36, 0.18}
		p.woodRough = 0.30
	case "hearth":
		p.wood = [3]float64{0.24, 0.15, 0.09}
		p.woodRough = 0.52
		p.ceramicIron = [3]float64{0.11, 0.11, 0.12}
		p.ironMetal = 0.68
	}

	switch color {
	case "indigo":
		p.futon = [3]float64{0.15, 0.23, 0.41}
		p.cushion = [3]float64{0.22, 0.31, 0.50}
	case "crimson":
		p.futon = [3]float64{0.54, 0.14, 0.16}
		p.cushion = [3]float64{0.44, 0.16, 0.18}
	case "plaid":
		p.futon = [3]float64{0.58, 0.24, 0.17}
		p.cushion = [3]float64{0.20, 0.33, 0.27}
	case "cream":
		p.futon = [3]float64{0.85, 0.81, 0.74}
		p.cushion = [3]float64{0.68, 0.63, 0.56}
	case "matcha":
		p.futon = [3]float64{0.34, 0.45, 0.26}
		p.cushion = [3]float64{0.44, 0.52, 0.34}
	}

	return p
}

type mktsMats struct {
	wood         *mktsSubmesh
	futon        *mktsSubmesh
	cushion      *mktsSubmesh
	bamboo       *mktsSubmesh
	mikan        *mktsSubmesh
	ceramicIron  *mktsSubmesh
	tatami       *mktsSubmesh
	tatamiBorder *mktsSubmesh
	ember        *mktsSubmesh
}

func mktsBuild(opts mktsOptions) (*scenemodel.Built, mktsReport, error) {
	color := opts.Color
	if color == "" {
		color = mktsDefaultColorForPreset(opts.Preset)
	}
	pal := mktsPaletteFor(opts.Preset, color)
	rng := mktsNewRNG(opts.Seed)

	mats := mktsMats{
		wood:         &mktsSubmesh{},
		futon:        &mktsSubmesh{},
		cushion:      &mktsSubmesh{},
		bamboo:       &mktsSubmesh{},
		mikan:        &mktsSubmesh{},
		ceramicIron:  &mktsSubmesh{},
		tatami:       &mktsSubmesh{},
		tatamiBorder: &mktsSubmesh{},
		ember:        &mktsSubmesh{},
	}

	// Base dimensions per preset (meters, before uniform scale).
	var tableW, tableD, tableH float64
	switch opts.Preset {
	case "ryokan":
		tableW, tableD, tableH = 1.20, 0.82, 0.38
	case "modern":
		tableW, tableD, tableH = 1.02, 0.74, 0.37
	case "round":
		tableW, tableD, tableH = 0.92, 0.92, 0.38
	case "summer":
		tableW, tableD, tableH = 0.90, 0.90, 0.36
	case "hearth":
		tableW, tableD, tableH = 1.12, 1.12, 0.34
	default: // classic
		tableW, tableD, tableH = 0.86, 0.86, 0.38
	}

	baseY := 0.0
	if opts.Tatami {
		tatamiH := 0.036
		matSpanX := tableW + 1.85
		matSpanZ := tableD + 1.85
		if opts.Preset == "ryokan" {
			matSpanX += 0.25
			matSpanZ += 0.25
		}
		mktsBuildTatamiBase(&mats, matSpanX, matSpanZ, tatamiH)
		baseY = tatamiH
	}

	topThickness := 0.036
	var topSurfaceY float64

	switch opts.Preset {
	case "round":
		radius := tableW * 0.5
		mktsBuildRoundKotatsu(&mats, radius, tableH, topThickness, baseY, rng)
		topSurfaceY = baseY + tableH
		mktsBuildRoundCushions(&mats, radius+0.42, baseY, opts.Cushions, rng)
		if opts.Tea {
			mktsBuildTeaAndMikan(&mats, topSurfaceY, 0.0, 0.0, rng)
		}
	case "summer":
		mktsBuildSummerKotatsu(&mats, tableW, tableD, tableH, topThickness, baseY)
		topSurfaceY = baseY + tableH
		mktsBuildZabutonCushions(&mats, tableW, tableD, baseY, opts.Cushions, false, rng)
		if opts.Tea {
			mktsBuildTeaAndMikan(&mats, topSurfaceY, 0.0, 0.0, rng)
		}
	case "hearth":
		mktsBuildHearthKotatsu(&mats, tableW, tableD, tableH, baseY, opts.Tea, rng)
		topSurfaceY = baseY + tableH
		mktsBuildZabutonCushions(&mats, tableW+0.12, tableD+0.12, baseY, opts.Cushions, false, rng)
	case "ryokan":
		mktsBuildRectKotatsu(&mats, tableW, tableD, tableH, topThickness, baseY, rng)
		topSurfaceY = baseY + tableH
		mktsBuildZabutonCushions(&mats, tableW+0.16, tableD+0.16, baseY, opts.Cushions, true, rng)
		if opts.Tea {
			mktsBuildTeaAndMikan(&mats, topSurfaceY, 0.04, 0.0, rng)
		}
	case "modern":
		mktsBuildRectKotatsu(&mats, tableW, tableD, tableH, topThickness, baseY, rng)
		topSurfaceY = baseY + tableH
		mktsBuildZabutonCushions(&mats, tableW+0.12, tableD+0.12, baseY, opts.Cushions, false, rng)
		if opts.Tea {
			mktsBuildModernProps(&mats, topSurfaceY, rng)
		}
	default: // classic
		mktsBuildRectKotatsu(&mats, tableW, tableD, tableH, topThickness, baseY, rng)
		topSurfaceY = baseY + tableH
		mktsBuildZabutonCushions(&mats, tableW+0.12, tableD+0.12, baseY, opts.Cushions, false, rng)
		if opts.Tea {
			mktsBuildTeaAndMikan(&mats, topSurfaceY, 0.0, 0.0, rng)
		}
	}

	// Apply uniform scale and ground cleanly on y=0.
	allSubs := []*mktsSubmesh{
		mats.wood, mats.futon, mats.cushion, mats.bamboo,
		mats.mikan, mats.ceramicIron, mats.tatami, mats.tatamiBorder, mats.ember,
	}
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for i := range sub.positions {
			sub.positions[i].X *= float32(opts.Scale)
			sub.positions[i].Y *= float32(opts.Scale)
			sub.positions[i].Z *= float32(opts.Scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	type mktsMatDef struct {
		sub *mktsSubmesh
		mat scenemodel.Material
	}
	matDefs := []mktsMatDef{
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "kotatsu_wood",
				BaseColor: math3d.Vec4{X: float32(pal.wood[0]), Y: float32(pal.wood[1]), Z: float32(pal.wood[2]), W: 1.0},
				Roughness: float32(pal.woodRough),
				Metallic:  0.0,
			},
		},
		{
			sub: mats.futon,
			mat: scenemodel.Material{
				Name:      "kotatsu_futon",
				BaseColor: math3d.Vec4{X: float32(pal.futon[0]), Y: float32(pal.futon[1]), Z: float32(pal.futon[2]), W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.cushion,
			mat: scenemodel.Material{
				Name:      "kotatsu_cushion",
				BaseColor: math3d.Vec4{X: float32(pal.cushion[0]), Y: float32(pal.cushion[1]), Z: float32(pal.cushion[2]), W: 1.0},
				Roughness: 0.85,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.bamboo,
			mat: scenemodel.Material{
				Name:      "kotatsu_bamboo",
				BaseColor: math3d.Vec4{X: float32(pal.bamboo[0]), Y: float32(pal.bamboo[1]), Z: float32(pal.bamboo[2]), W: 1.0},
				Roughness: 0.72,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.mikan,
			mat: scenemodel.Material{
				Name:      "kotatsu_mikan",
				BaseColor: math3d.Vec4{X: float32(pal.mikan[0]), Y: float32(pal.mikan[1]), Z: float32(pal.mikan[2]), W: 1.0},
				Roughness: 0.36,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.ceramicIron,
			mat: scenemodel.Material{
				Name:      "kotatsu_ceramic_iron",
				BaseColor: math3d.Vec4{X: float32(pal.ceramicIron[0]), Y: float32(pal.ceramicIron[1]), Z: float32(pal.ceramicIron[2]), W: 1.0},
				Roughness: 0.34,
				Metallic:  float32(pal.ironMetal),
			},
		},
		{
			sub: mats.tatami,
			mat: scenemodel.Material{
				Name:      "kotatsu_tatami",
				BaseColor: math3d.Vec4{X: float32(pal.tatami[0]), Y: float32(pal.tatami[1]), Z: float32(pal.tatami[2]), W: 1.0},
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.tatamiBorder,
			mat: scenemodel.Material{
				Name:      "kotatsu_tatami_border",
				BaseColor: math3d.Vec4{X: float32(pal.tatamiBorder[0]), Y: float32(pal.tatamiBorder[1]), Z: float32(pal.tatamiBorder[2]), W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.ember,
			mat: scenemodel.Material{
				Name:      "kotatsu_ember",
				BaseColor: math3d.Vec4{X: float32(pal.ember[0]), Y: float32(pal.ember[1]), Z: float32(pal.ember[2]), W: 1.0},
				Emissive:  math3d.Vec3{X: float32(pal.ember[0] * 1.8), Y: float32(pal.ember[1] * 1.4), Z: float32(pal.ember[2] * 0.8)},
				Roughness: 0.55,
				Metallic:  0.0,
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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kotatsu")
	if err := root.AddChild(node); err != nil {
		return nil, mktsReport{}, fmt.Errorf("gen mesh kotatsu: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kotatsu": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kotatsu",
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

	rep := mktsReport{
		Preset:    opts.Preset,
		Color:     color,
		Scale:     opts.Scale,
		Cushions:  opts.Cushions,
		Tea:       opts.Tea,
		Tatami:    opts.Tatami,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mktsCleanVec3(bMin),
		BoundsMax: mktsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mktsWriteGLB(outPath string, opts mktsOptions) (mktsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mktsReport{}, errors.New("gen mesh kotatsu: output path is required")
	}

	built, rep, err := mktsBuild(opts)
	if err != nil {
		return mktsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mktsReport{}, fmt.Errorf("gen mesh kotatsu: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mktsReport{}, fmt.Errorf("gen mesh kotatsu: mkdir: %w", err)
	}
	if err := mktsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mktsReport{}, fmt.Errorf("gen mesh kotatsu: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mktsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshkotatsu-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func mktsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// mktsBuildTatamiBase constructs a 2x2 woven tatami floor mat base with dark brocade heri borders.
func mktsBuildTatamiBase(mats *mktsMats, spanX, spanZ, h float64) {
	borderW := 0.042
	seamGap := 0.006
	panelW := (spanX - 2*borderW - seamGap) * 0.5
	panelD := (spanZ - 2*borderW - seamGap) * 0.5

	// Four slightly beveled tatami reed panels.
	for ix := -1; ix <= 1; ix += 2 {
		for iz := -1; iz <= 1; iz += 2 {
			cx := float64(ix) * (panelW*0.5 + seamGap*0.5)
			cz := float64(iz) * (panelD*0.5 + seamGap*0.5)
			mktsAddBeveledBox(mats.tatami, cx, h*0.5, cz, panelW, h, panelD, 0.004)
		}
	}

	// Outer dark brocade heri border frame.
	mktsAddBox(mats.tatamiBorder, 0, h*0.5, -(spanZ-borderW)*0.5, spanX, h+0.002, borderW)
	mktsAddBox(mats.tatamiBorder, 0, h*0.5, (spanZ-borderW)*0.5, spanX, h+0.002, borderW)
	mktsAddBox(mats.tatamiBorder, -(spanX-borderW)*0.5, h*0.5, 0, borderW, h+0.002, spanZ-2*borderW)
	mktsAddBox(mats.tatamiBorder, (spanX-borderW)*0.5, h*0.5, 0, borderW, h+0.002, spanZ-2*borderW)

	// Center brocade seam ribbons between the tatami panels.
	mktsAddBox(mats.tatamiBorder, 0, h*0.5+0.001, 0, spanX-2*borderW, h, borderW*0.65)
	mktsAddBox(mats.tatamiBorder, 0, h*0.5+0.001, 0, borderW*0.65, h, spanZ-2*borderW)
}

// mktsBuildRectKotatsu builds a rectangular/square heated kotatsu with frame, draped quilted futon, and beveled tabletop.
func mktsBuildRectKotatsu(mats *mktsMats, w, d, h, topThick, baseY float64, rng *mktsRNG) {
	underY := baseY + h - topThick
	futonTopY := underY - 0.002

	// Under-table wooden frame & 4 sturdy legs resting on baseY.
	legW := 0.056
	legInsetX := w*0.5 - 0.09
	legInsetZ := d*0.5 - 0.09
	legH := underY - baseY - 0.02
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mktsAddBox(mats.wood, sx*legInsetX, baseY+legH*0.5, sz*legInsetZ, legW, legH, legW)
		}
	}
	// Recessed apron & underside electric heater box.
	mktsAddBox(mats.wood, 0, baseY+legH-0.03, 0, w-0.14, 0.055, d-0.14)
	mktsAddBox(mats.ceramicIron, 0, baseY+legH-0.068, 0, 0.28, 0.04, 0.28)

	// Smoothly draped pleated quilted futon blanket overhanging all 4 sides down to baseY.
	mktsBuildDrapedRectFuton(mats.futon, w*0.5, d*0.5, baseY, futonTopY, rng)

	// Removable polished wooden tabletop sitting on top of the futon.
	mktsAddBeveledBox(mats.wood, 0, baseY+h-topThick*0.5, 0, w, topThick, d, 0.008)
}

// mktsBuildDrapedRectFuton builds a sculpted, quilted, pleated rectangular kotatsu futon blanket.
func mktsBuildDrapedRectFuton(m *mktsSubmesh, halfW, halfD, baseY, topY float64, rng *mktsRNG) {
	const (
		segsTheta = 48
		segsR     = 14
	)
	phase := rng.rangeFloat(0, 2*math.Pi)
	drapeH := topY - baseY
	puddleOut := 0.26 // floor puddle extension beyond tabletop edge

	pts := make([][]mktsVec3, segsR)
	uvs := make([][][2]float64, segsR)

	for r := 0; r < segsR; r++ {
		t := float64(r) / float64(segsR-1) // 0 = center, 1 = outer hem resting on floor
		pts[r] = make([]mktsVec3, segsTheta+1)
		uvs[r] = make([][2]float64, segsTheta+1)

		for i := 0; i <= segsTheta; i++ {
			theta := 2 * math.Pi * float64(i) / float64(segsTheta)
			ct, st := math.Cos(theta), math.Sin(theta)

			// Superellipse-blended rectangular perimeter radius at angle theta.
			ax, az := math.Abs(ct), math.Abs(st)
			denom := math.Pow(math.Pow(ax/halfW, 4.0)+math.Pow(az/halfD, 4.0), 0.25)
			edgeR := 1.0 / math.Max(denom, 1e-6)

			var rad, y float64
			switch {
			case t <= 0.36:
				// Flat top under the removable tabletop.
				u := t / 0.36
				rad = u * (edgeR + 0.015)
				y = topY
			case t <= 0.78:
				// Rounded shoulder curving smoothly down into a pleated curtain.
				u := (t - 0.36) / 0.42
				// Smooth cosine drop with gentle outward flare.
				drop := 0.5 - 0.5*math.Cos(u*math.Pi)
				flare := 0.02 + (puddleOut*0.62)*math.Pow(u, 1.35)
				// Pleat folds strongest near the lower drape and corners.
				pleatAmp := 0.026 * math.Sin(u*math.Pi*0.85)
				pleat := pleatAmp * (math.Sin(12*theta+phase) + 0.45*math.Cos(20*theta-phase*0.7))
				// Subtle quilted diamond puffiness.
				quilt := 0.008 * math.Sin(16*theta) * math.Sin(u*math.Pi*4.0)
				rad = edgeR + flare + pleat + quilt
				y = topY - drop*(drapeH-0.022)
			default:
				// Soft floor puddle hem settling onto baseY with a tucked bottom edge.
				u := (t - 0.78) / 0.22
				pleat := 0.022 * (math.Sin(12*theta+phase) + 0.45*math.Cos(20*theta-phase*0.7))
				if u < 0.75 {
					v := u / 0.75
					rad = edgeR + puddleOut*(0.64+0.36*v) + pleat*(1.0-0.2*v)
					y = baseY + 0.022*(1.0-v) + 0.008*math.Sin(v*math.Pi)
				} else {
					// Tuck edge slightly inward down to baseY so the blanket has plush thickness.
					v := (u - 0.75) / 0.25
					rad = edgeR + puddleOut*(1.0-0.06*v) + pleat*0.75
					y = baseY + 0.004*(1.0-v)
				}
			}

			if y < baseY {
				y = baseY
			}
			pts[r][i] = mktsVec3{rad * ct, y, rad * st}
			uvs[r][i] = [2]float64{float64(i) / float64(segsTheta) * 4.0, t * 2.5}
		}
	}

	mktsAddSmoothGrid(m, pts, uvs, false)
}

// mktsBuildRoundKotatsu builds a circular kotatsu with radial pleated futon and round beveled tabletop.
func mktsBuildRoundKotatsu(mats *mktsMats, radius, h, topThick, baseY float64, rng *mktsRNG) {
	underY := baseY + h - topThick
	futonTopY := underY - 0.002

	// 4 splayed turned wooden legs beneath the circular apron.
	legR := radius * 0.62
	legH := underY - baseY - 0.02
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		lx, lz := legR*math.Cos(ang), legR*math.Sin(ang)
		mktsAddCylinder(mats.wood, lx, lz, baseY, baseY+legH, 0.022, 0.032, 12)
	}
	mktsAddCylinder(mats.wood, 0, 0, baseY+legH-0.045, baseY+legH, radius*0.76, radius*0.78, 24)
	mktsAddBox(mats.ceramicIron, 0, baseY+legH-0.065, 0, 0.24, 0.038, 0.24)

	// Radial pleated comforter draping around the circular edge.
	const (
		segsTheta = 48
		segsR     = 14
	)
	phase := rng.rangeFloat(0, 2*math.Pi)
	drapeH := futonTopY - baseY
	puddleOut := 0.25

	pts := make([][]mktsVec3, segsR)
	uvs := make([][][2]float64, segsR)
	for r := 0; r < segsR; r++ {
		t := float64(r) / float64(segsR-1)
		pts[r] = make([]mktsVec3, segsTheta+1)
		uvs[r] = make([][2]float64, segsTheta+1)
		for i := 0; i <= segsTheta; i++ {
			theta := 2 * math.Pi * float64(i) / float64(segsTheta)
			ct, st := math.Cos(theta), math.Sin(theta)
			var rad, y float64
			switch {
			case t <= 0.35:
				rad = (t / 0.35) * (radius + 0.015)
				y = futonTopY
			case t <= 0.78:
				u := (t - 0.35) / 0.43
				drop := 0.5 - 0.5*math.Cos(u*math.Pi)
				flare := 0.02 + puddleOut*0.64*math.Pow(u, 1.3)
				pleat := 0.028 * math.Sin(u*math.Pi*0.85) * (math.Sin(14*theta+phase) + 0.4*math.Cos(22*theta-phase))
				rad = radius + flare + pleat
				y = futonTopY - drop*(drapeH-0.022)
			default:
				u := (t - 0.78) / 0.22
				pleat := 0.024 * (math.Sin(14*theta+phase) + 0.4*math.Cos(22*theta-phase))
				if u < 0.75 {
					v := u / 0.75
					rad = radius + puddleOut*(0.66+0.34*v) + pleat
					y = baseY + 0.022*(1.0-v) + 0.007*math.Sin(v*math.Pi)
				} else {
					v := (u - 0.75) / 0.25
					rad = radius + puddleOut*(1.0-0.05*v) + pleat*0.75
					y = baseY + 0.003*(1.0-v)
				}
			}
			if y < baseY {
				y = baseY
			}
			pts[r][i] = mktsVec3{rad * ct, y, rad * st}
			uvs[r][i] = [2]float64{float64(i) / float64(segsTheta) * 4.0, t * 2.5}
		}
	}
	mktsAddSmoothGrid(mats.futon, pts, uvs, false)

	// Beveled circular wooden tabletop via lathe profile.
	yBot := baseY + h - topThick
	yTop := baseY + h
	b := 0.007
	topProfile := [][2]float64{
		{radius - b, yBot},
		{radius, yBot + b},
		{radius, yTop - b},
		{radius - b, yTop},
	}
	mktsAddLathe(mats.wood, 0, 0, topProfile, 32, true, true)
}

// mktsBuildSummerKotatsu builds a blanket-removed summer chabudai low table with turned legs and visible underside heater unit.
func mktsBuildSummerKotatsu(mats *mktsMats, w, d, h, topThick, baseY float64) {
	underY := baseY + h - topThick
	// Beveled polished wooden tabletop.
	mktsAddBeveledBox(mats.wood, 0, baseY+h-topThick*0.5, 0, w, topThick, d, 0.008)

	// Apron frame rails beneath tabletop.
	apronH := 0.052
	apronThick := 0.024
	apronY := underY - apronH*0.5
	apronW := w - 0.14
	apronD := d - 0.14
	mktsAddBox(mats.wood, 0, apronY, (apronD-apronThick)*0.5, apronW, apronH, apronThick)
	mktsAddBox(mats.wood, 0, apronY, -(apronD-apronThick)*0.5, apronW, apronH, apronThick)
	mktsAddBox(mats.wood, (apronW-apronThick)*0.5, apronY, 0, apronThick, apronH, apronD-2*apronThick)
	mktsAddBox(mats.wood, -(apronW-apronThick)*0.5, apronY, 0, apronThick, apronH, apronD-2*apronThick)

	// 4 turned tapered wooden legs with decorative collar rings.
	legX := apronW*0.5 - 0.028
	legZ := apronD*0.5 - 0.028
	legTop := underY
	legProfile := [][2]float64{
		{0.017, baseY},
		{0.020, baseY + 0.03},
		{0.026, baseY + (legTop-baseY)*0.55},
		{0.031, legTop - 0.075},
		{0.025, legTop - 0.062},
		{0.033, legTop - 0.048},
		{0.033, legTop},
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mktsAddLathe(mats.wood, sx*legX, sz*legZ, legProfile, 16, true, true)
		}
	}

	// Underside electric heater unit with protective grille bars and recessed quartz element.
	heaterY := underY - 0.024
	mktsAddBeveledBox(mats.ceramicIron, 0, heaterY, 0, 0.30, 0.042, 0.30, 0.006)
	for i := -3; i <= 3; i++ {
		offset := float64(i) * 0.036
		mktsAddBox(mats.ceramicIron, offset, heaterY-0.024, 0, 0.006, 0.006, 0.26)
	}
	// Warm recessed quartz heater tube.
	mktsAddBox(mats.ember, 0, heaterY-0.014, 0, 0.18, 0.010, 0.022)
}

// mktsBuildHearthKotatsu builds a historic sunken Japanese irori charcoal hearth table with hanging iron kettle and glowing embers.
func mktsBuildHearthKotatsu(mats *mktsMats, w, d, h, baseY float64, withKettle bool, rng *mktsRNG) {
	// Thick timber perimeter surround forming a wide table ledge around a central sunken firebox.
	pitW := w * 0.44
	pitD := d * 0.44
	ledgeW := (w - pitW) * 0.5
	ledgeD := (d - pitD) * 0.5
	rimThick := 0.068
	topY := baseY + h

	// Four outer timber plinth walls supporting the hearth surround.
	wallH := h - rimThick
	wallY := baseY + wallH*0.5
	mktsAddBox(mats.wood, 0, wallY, (d-0.06)*0.5, w-0.04, wallH, 0.055)
	mktsAddBox(mats.wood, 0, wallY, -(d-0.06)*0.5, w-0.04, wallH, 0.055)
	mktsAddBox(mats.wood, (w-0.06)*0.5, wallY, 0, 0.055, wallH, d-0.14)
	mktsAddBox(mats.wood, -(w-0.06)*0.5, wallY, 0, 0.055, wallH, d-0.14)

	// Four wide beveled timber tabletop ledges around the open hearth pit.
	ledgeY := topY - rimThick*0.5
	mktsAddBeveledBox(mats.wood, 0, ledgeY, (pitD+ledgeD)*0.5, w, rimThick, ledgeD, 0.008)
	mktsAddBeveledBox(mats.wood, 0, ledgeY, -(pitD+ledgeD)*0.5, w, rimThick, ledgeD, 0.008)
	mktsAddBeveledBox(mats.wood, (pitW+ledgeW)*0.5, ledgeY, 0, ledgeW, rimThick, pitD, 0.008)
	mktsAddBeveledBox(mats.wood, -(pitW+ledgeW)*0.5, ledgeY, 0, ledgeW, rimThick, pitD, 0.008)

	// Sunken stone/ash pit floor & dark inner liner walls.
	ashY := baseY + 0.14
	mktsAddBox(mats.tatamiBorder, 0, baseY+0.07, 0, pitW+0.04, 0.14, pitD+0.04)
	mktsAddBox(mats.ceramicIron, 0, ashY+0.01, 0, pitW-0.02, 0.02, pitD-0.02)

	// Glowing charcoal embers mounded in the center of the ash bed.
	for i := 0; i < 9; i++ {
		ang := float64(i)*2.39996 + rng.rangeFloat(-0.2, 0.2)
		rad := 0.02 + 0.11*math.Sqrt(float64(i)/9.0)
		ex := rad * math.Cos(ang)
		ez := rad * math.Sin(ang)
		sx := rng.rangeFloat(0.045, 0.085)
		sy := rng.rangeFloat(0.022, 0.040)
		sz := rng.rangeFloat(0.032, 0.058)
		mktsAddBoxYaw(mats.ember, ex, ashY+0.022+sy*0.4, ez, sx, sy, sz, rng.rangeFloat(0, math.Pi))
	}
	// Charred crossed hearth logs resting over the embers.
	mktsAddBoxYaw(mats.ceramicIron, -0.02, ashY+0.055, 0.01, 0.22, 0.036, 0.038, 0.42)
	mktsAddBoxYaw(mats.ceramicIron, 0.02, ashY+0.068, -0.01, 0.21, 0.034, 0.036, -0.68)

	// Overhead rustic timber frame and jizai-kagi pot hook suspending an iron kettle.
	if withKettle {
		postX := w*0.5 - 0.07
		postTop := baseY + 1.18
		mktsAddCylinder(mats.wood, -postX, 0, topY-0.01, postTop, 0.026, 0.024, 12)
		mktsAddCylinder(mats.wood, postX, 0, topY-0.01, postTop, 0.026, 0.024, 12)
		mktsAddBox(mats.wood, 0, postTop-0.02, 0, w-0.06, 0.046, 0.052)

		// Vertical bamboo jizai-kagi tube and iron hook rod.
		kettleBaseY := ashY + 0.24
		mktsAddCylinder(mats.bamboo, 0, 0, kettleBaseY+0.26, postTop-0.04, 0.016, 0.018, 12)
		mktsAddCylinder(mats.ceramicIron, 0, 0, kettleBaseY+0.15, kettleBaseY+0.27, 0.006, 0.006, 8)
		// Decorative wooden yokogi fish-shaped counterweight lever.
		mktsAddBoxYaw(mats.wood, 0.04, kettleBaseY+0.34, 0, 0.16, 0.042, 0.022, 0.18)

		// Hanging cast-iron tetsubin kettle.
		mktsBuildTeapot(mats.ceramicIron, 0, kettleBaseY, 0, 1.35, 0.2)

		// Two ceramic teacups resting on the wide timber hearth ledge.
		mktsBuildTeacup(mats.ceramicIron, w*0.36, topY, d*0.28, 1.0)
		mktsBuildTeacup(mats.ceramicIron, -w*0.35, topY, -d*0.26, 1.0)
	}
}

// mktsBuildZabutonCushions places 0..4 plush zabuton floor cushions (or zaisu backrest chairs for ryokan) around the kotatsu.
func mktsBuildZabutonCushions(mats *mktsMats, tableW, tableD, baseY float64, count int, zaisu bool, rng *mktsRNG) {
	if count <= 0 {
		return
	}
	type seatSlot struct {
		x, z, yaw float64
	}
	offX := tableW*0.5 + 0.34
	offZ := tableD*0.5 + 0.34
	slots := []seatSlot{
		{0, offZ, 0},
		{0, -offZ, math.Pi},
		{offX, 0, -math.Pi * 0.5},
		{-offX, 0, math.Pi * 0.5},
	}

	for i := 0; i < count && i < len(slots); i++ {
		s := slots[i]
		jx := rng.rangeFloat(-0.02, 0.02)
		jz := rng.rangeFloat(-0.02, 0.02)
		jyaw := rng.rangeFloat(-0.06, 0.06)
		if zaisu {
			mktsBuildZaisuChair(mats, s.x+jx, baseY, s.z+jz, s.yaw+jyaw)
		} else {
			mktsBuildSquareZabuton(mats.cushion, s.x+jx, baseY, s.z+jz, 0.52, 0.52, 0.085, s.yaw+jyaw)
		}
	}
}

// mktsBuildRoundCushions places 0..4 round tufted cushions radially around a round kotatsu.
func mktsBuildRoundCushions(mats *mktsMats, ringR, baseY float64, count int, rng *mktsRNG) {
	if count <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		ang := float64(i)*2*math.Pi/float64(count) + rng.rangeFloat(-0.05, 0.05)
		cx := ringR * math.Cos(ang)
		cz := ringR * math.Sin(ang)
		mktsBuildRoundZabuton(mats.cushion, cx, baseY, cz, 0.26, 0.082)
	}
}

// mktsBuildSquareZabuton creates a plush tufted square floor pillow with pinched corners and center button dimple.
func mktsBuildSquareZabuton(m *mktsSubmesh, cx, baseY, cz, w, d, h, yaw float64) {
	const gridN = 11
	ptsTop := make([][]mktsVec3, gridN)
	ptsBot := make([][]mktsVec3, gridN)
	uvs := make([][][2]float64, gridN)

	for r := 0; r < gridN; r++ {
		v := float64(r) / float64(gridN-1) // 0..1
		lz := (v - 0.5) * d
		ptsTop[r] = make([]mktsVec3, gridN)
		ptsBot[r] = make([]mktsVec3, gridN)
		uvs[r] = make([][2]float64, gridN)

		for c := 0; c < gridN; c++ {
			u := float64(c) / float64(gridN-1) // 0..1
			lx := (u - 0.5) * w

			// Pillow puff profile: smoothly domed to 0 at edges, plus a subtle central tuft dimple.
			edgeFalloff := math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
			puff := math.Pow(math.Max(edgeFalloff, 0), 0.55)
			dist2 := (u-0.5)*(u-0.5) + (v-0.5)*(v-0.5)
			tuft := 0.24 * math.Exp(-dist2*42.0)

			topY := baseY + 0.012 + (h-0.012)*math.Max(puff-tuft, 0.0)
			botY := baseY + 0.012*(1.0-puff)

			pT := mktsRotY(mktsVec3{lx, topY, lz}, yaw)
			pB := mktsRotY(mktsVec3{lx, botY, lz}, yaw)
			ptsTop[r][c] = mktsVec3{cx + pT.x, pT.y, cz + pT.z}
			ptsBot[r][c] = mktsVec3{cx + pB.x, pB.y, cz + pB.z}
			uvs[r][c] = [2]float64{u, v}
		}
	}

	mktsAddSmoothGrid(m, ptsTop, uvs, true)
	mktsAddSmoothGrid(m, ptsBot, uvs, false)
}

// mktsBuildRoundZabuton creates a plush circular floor cushion via a tufted lathe profile.
func mktsBuildRoundZabuton(m *mktsSubmesh, cx, baseY, cz, radius, h float64) {
	profile := [][2]float64{
		{0.001, baseY},
		{radius * 0.72, baseY},
		{radius * 0.96, baseY + h*0.18},
		{radius, baseY + h*0.45},
		{radius * 0.92, baseY + h*0.78},
		{radius * 0.62, baseY + h},
		{radius * 0.24, baseY + h*0.92},
		{0.001, baseY + h*0.74},
	}
	mktsAddLathe(m, cx, cz, profile, 24, false, false)
}

// mktsBuildZaisuChair constructs a traditional ryokan legless wooden floor chair with padded cushion.
func mktsBuildZaisuChair(mats *mktsMats, cx, baseY, cz, yaw float64) {
	// Wooden seat base slab resting on baseY.
	mktsAddBoxYaw(mats.wood, cx, baseY+0.014, cz, 0.48, 0.028, 0.46, yaw)

	// Cushioned seat pad on top of the wooden base.
	mktsBuildSquareZabuton(mats.cushion, cx, baseY+0.026, cz-0.01, 0.44, 0.40, 0.056, yaw)

	// Reclined curved wooden backrest rising from the rear edge (+Z in chair-local space).
	backSteps := 6
	for s := 0; s < backSteps; s++ {
		t := float64(s) / float64(backSteps-1)
		localY := baseY + 0.04 + t*0.42
		localZ := 0.22 + t*0.10 + 0.02*math.Sin(t*math.Pi)
		p := mktsRotY(mktsVec3{0, localY, localZ}, yaw)
		mktsAddBoxYaw(mats.wood, cx+p.x, p.y, cz+p.z, 0.46, 0.075, 0.026, yaw)
	}
	// Side backrest rails.
	for _, side := range []float64{-0.21, 0.21} {
		p := mktsRotY(mktsVec3{side, baseY + 0.25, 0.27}, yaw)
		mktsAddBoxYaw(mats.wood, cx+p.x, p.y, cz+p.z, 0.036, 0.44, 0.032, yaw)
	}
}

// mktsBuildTeaAndMikan builds a lacquered tea tray with cast-iron tetsubin teapot, teacups, and woven bamboo bowl of mikan tangerines.
func mktsBuildTeaAndMikan(mats *mktsMats, topY, offsetX, offsetZ float64, rng *mktsRNG) {
	// Woven bamboo basket piled with bright orange mikan tangerines.
	bowlX := offsetX - 0.17 + rng.rangeFloat(-0.02, 0.02)
	bowlZ := offsetZ + 0.11 + rng.rangeFloat(-0.02, 0.02)
	mktsBuildMikanBowl(mats, bowlX, topY, bowlZ, rng)

	// Lacquered wooden tea tray with raised rim.
	trayX := offsetX + 0.15 + rng.rangeFloat(-0.02, 0.02)
	trayZ := offsetZ - 0.06 + rng.rangeFloat(-0.02, 0.02)
	trayW, trayD, trayH := 0.34, 0.24, 0.012
	mktsAddBox(mats.wood, trayX, topY+trayH*0.5, trayZ, trayW, trayH, trayD)
	rimH := 0.016
	rimW := 0.012
	mktsAddBox(mats.wood, trayX, topY+trayH+rimH*0.5, trayZ+(trayD-rimW)*0.5, trayW, rimH, rimW)
	mktsAddBox(mats.wood, trayX, topY+trayH+rimH*0.5, trayZ-(trayD-rimW)*0.5, trayW, rimH, rimW)
	mktsAddBox(mats.wood, trayX+(trayW-rimW)*0.5, topY+trayH+rimH*0.5, trayZ, rimW, rimH, trayD-2*rimW)
	mktsAddBox(mats.wood, trayX-(trayW-rimW)*0.5, topY+trayH+rimH*0.5, trayZ, rimW, rimH, trayD-2*rimW)

	// Cast-iron tetsubin teapot on the tray.
	mktsBuildTeapot(mats.ceramicIron, trayX-0.06, topY+trayH, trayZ-0.01, 1.0, rng.rangeFloat(-0.3, 0.3))

	// Two ceramic yunomi teacups on the tray + one near the guest side.
	mktsBuildTeacup(mats.ceramicIron, trayX+0.09, topY+trayH, trayZ-0.04, 1.0)
	mktsBuildTeacup(mats.ceramicIron, trayX+0.08, topY+trayH, trayZ+0.05, 1.0)
	mktsBuildTeacup(mats.ceramicIron, offsetX+0.04, topY, offsetZ+0.22, 1.0)
}

// mktsBuildMikanBowl constructs a flared woven bamboo bowl piled with 6 bright orange mikan tangerines.
func mktsBuildMikanBowl(mats *mktsMats, cx, topY, cz float64, rng *mktsRNG) {
	bowlProfile := [][2]float64{
		{0.055, topY},
		{0.085, topY + 0.012},
		{0.118, topY + 0.042},
		{0.128, topY + 0.068},
		{0.120, topY + 0.072},
		{0.106, topY + 0.044},
		{0.076, topY + 0.018},
		{0.001, topY + 0.014},
	}
	mktsAddLathe(mats.bamboo, cx, cz, bowlProfile, 24, true, false)

	// Lower ring of 5 mikan tangerines + 1 crowning tangerine on top.
	mikanRX, mikanRY := 0.032, 0.025
	for i := 0; i < 5; i++ {
		ang := float64(i)*2*math.Pi/5.0 + rng.rangeFloat(-0.15, 0.15)
		r := 0.050 + rng.rangeFloat(-0.004, 0.004)
		mx := cx + r*math.Cos(ang)
		mz := cz + r*math.Sin(ang)
		my := topY + 0.018 + mikanRY
		mktsAddEllipsoid(mats.mikan, mx, my, mz, mikanRX, mikanRY, mikanRX, 12, 8)
	}
	// Top mikan resting in the center pocket.
	mktsAddEllipsoid(mats.mikan, cx+0.004, topY+0.018+mikanRY*2.45, cz-0.003, mikanRX*0.96, mikanRY*0.96, mikanRX*0.96, 12, 8)
}

// mktsBuildTeapot builds a Japanese cast-iron tetsubin teapot with domed lid, spout, and arched bail handle.
func mktsBuildTeapot(m *mktsSubmesh, cx, baseY, cz, s, yaw float64) {
	// Squat rounded kettle body + domed lid + knob.
	bodyProfile := [][2]float64{
		{0.042 * s, baseY},
		{0.068 * s, baseY + 0.018*s},
		{0.074 * s, baseY + 0.046*s},
		{0.064 * s, baseY + 0.078*s},
		{0.046 * s, baseY + 0.094*s},
		{0.048 * s, baseY + 0.100*s},
		{0.036 * s, baseY + 0.112*s},
		{0.012 * s, baseY + 0.116*s},
		{0.014 * s, baseY + 0.126*s},
		{0.001 * s, baseY + 0.130*s},
	}
	mktsAddLathe(m, cx, cz, bodyProfile, 20, true, false)

	// Curved pouring spout.
	spoutPts := []mktsVec3{
		{0.055 * s, 0.048 * s, 0},
		{0.082 * s, 0.066 * s, 0},
		{0.098 * s, 0.088 * s, 0},
		{0.108 * s, 0.098 * s, 0},
	}
	for i := range spoutPts {
		p := mktsRotY(spoutPts[i], yaw)
		spoutPts[i] = mktsVec3{cx + p.x, baseY + p.y, cz + p.z}
	}
	mktsAddTube(m, spoutPts, 0.0085*s, 8)

	// Arched overhead iron bail handle.
	handlePts := make([]mktsVec3, 9)
	for i := 0; i < 9; i++ {
		a := math.Pi * float64(i) / 8.0
		lx := 0.0
		ly := 0.088*s + 0.076*s*math.Sin(a)
		lz := 0.056 * s * math.Cos(a)
		p := mktsRotY(mktsVec3{lx, ly, lz}, yaw)
		handlePts[i] = mktsVec3{cx + p.x, baseY + p.y, cz + p.z}
	}
	mktsAddTube(m, handlePts, 0.0055*s, 8)
}

// mktsBuildTeacup builds a handleless Japanese yunomi ceramic teacup.
func mktsBuildTeacup(m *mktsSubmesh, cx, baseY, cz, s float64) {
	cupProfile := [][2]float64{
		{0.022 * s, baseY},
		{0.024 * s, baseY + 0.008*s},
		{0.030 * s, baseY + 0.032*s},
		{0.032 * s, baseY + 0.062*s},
		{0.028 * s, baseY + 0.062*s},
		{0.024 * s, baseY + 0.016*s},
		{0.001 * s, baseY + 0.014*s},
	}
	mktsAddLathe(m, cx, cz, cupProfile, 16, true, false)
}

// mktsBuildModernProps builds a laptop, stacked books, ceramic mug, and small mikan bowl for the modern preset.
func mktsBuildModernProps(mats *mktsMats, topY float64, rng *mktsRNG) {
	// Sleek open laptop (base deck + angled lid screen).
	lapX, lapZ := -0.14, -0.02
	lapYaw := rng.rangeFloat(-0.14, 0.14)
	mktsAddBoxYaw(mats.ceramicIron, lapX, topY+0.007, lapZ, 0.30, 0.014, 0.21, lapYaw)
	// Angled screen lid attached along rear hinge.
	hinge := mktsRotY(mktsVec3{0, 0.014, -0.10}, lapYaw)
	for s := 0; s < 5; s++ {
		t := float64(s) / 4.0
		localY := 0.014 + t*0.19
		localZ := -0.10 - t*0.055
		p := mktsRotY(mktsVec3{0, localY, localZ}, lapYaw)
		mktsAddBoxYaw(mats.ceramicIron, lapX+p.x, topY+p.y, lapZ+p.z, 0.30, 0.052, 0.010, lapYaw)
	}
	_ = hinge

	// Stack of two hardcover books on the right side.
	bookX, bookZ := 0.24, -0.08
	mktsAddBoxYaw(mats.cushion, bookX, topY+0.014, bookZ, 0.17, 0.028, 0.23, 0.12)
	mktsAddBoxYaw(mats.bamboo, bookX+0.008, topY+0.039, bookZ-0.006, 0.15, 0.022, 0.20, -0.18)

	// Ceramic coffee mug with C-shaped handle.
	mugX, mugZ := 0.16, 0.16
	mugProfile := [][2]float64{
		{0.034, topY},
		{0.038, topY + 0.082},
		{0.033, topY + 0.082},
		{0.031, topY + 0.012},
		{0.001, topY + 0.010},
	}
	mktsAddLathe(mats.ceramicIron, mugX, mugZ, mugProfile, 18, true, false)
	handlePts := make([]mktsVec3, 7)
	for i := 0; i < 7; i++ {
		a := -math.Pi*0.48 + math.Pi*0.96*float64(i)/6.0
		handlePts[i] = mktsVec3{
			mugX + 0.036 + 0.022*math.Cos(a),
			topY + 0.044 + 0.024*math.Sin(a),
			mugZ,
		}
	}
	mktsAddTube(mats.ceramicIron, handlePts, 0.0055, 8)

	// Small cozy bowl of 3 mikan tangerines.
	bowlX, bowlZ := -0.26, 0.18
	smallBowl := [][2]float64{
		{0.042, topY},
		{0.078, topY + 0.032},
		{0.082, topY + 0.046},
		{0.075, topY + 0.048},
		{0.048, topY + 0.014},
		{0.001, topY + 0.012},
	}
	mktsAddLathe(mats.bamboo, bowlX, bowlZ, smallBowl, 18, true, false)
	for i := 0; i < 3; i++ {
		a := float64(i) * 2 * math.Pi / 3.0
		mktsAddEllipsoid(mats.mikan, bowlX+0.028*math.Cos(a), topY+0.034, bowlZ+0.028*math.Sin(a), 0.028, 0.022, 0.028, 10, 8)
	}
}
