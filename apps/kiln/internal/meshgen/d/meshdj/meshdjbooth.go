package meshdj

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdjbDefaultPreset = "club"
	mdjbDefaultColor  = "neon"
	mdjbDefaultScale  = 1.0
	mdjbDefaultSeed   = int64(1)
)

// meshdjboothCommand generates procedural nightclub, festival, lounge, portable, and cyberpunk DJ booth GLBs.
var MeshdjboothCommand = &clikit.Command{
	Name:    "meshdjbooth",
	Summary: "Generate procedural nightclub, vinyl, festival, lounge, portable, and cyberpunk DJ booth GLBs",
	Define:  mdjbDefine,
}

type mdjbOptions struct {
	Preset   string
	Scale    float64
	Lit      bool
	Monitors bool
	Laptop   bool
	Color    string
	Seed     int64
}

type mdjbReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Monitors  bool       `json:"monitors"`
	Laptop    bool       `json:"laptop"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdjbResult struct {
	clikit.Result
	mdjbReport
}

func mdjbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		lit      bool
		monitors bool
		laptop   bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdjbDefaultPreset, "DJ booth `style`: club, vinyl, festival, lounge, portable, or cyber")
	fs.Float64Var(&scale, "scale", mdjbDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&lit, "lit", true, "include emissive LED facade, jog rings, and mixer meters")
	fs.BoolVar(&monitors, "monitors", true, "include flanking booth monitor speakers")
	fs.BoolVar(&laptop, "laptop", true, "include angled DJ laptop stand and headphones")
	fs.StringVar(&color, "color", mdjbDefaultColor, "lighting and finish `color` theme: neon, cyan, magenta, amber, or wood")
	fs.Int64Var(&seed, "seed", mdjbDefaultSeed, "deterministic PRNG `seed` for meter bars, sleeves, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh djbooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh djbooth needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "club", "vinyl", "festival", "lounge", "portable", "cyber":
		default:
			return clikit.Usagef("-style must be club, vinyl, festival, lounge, portable, or cyber, got %q", preset)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "neon", "cyan", "magenta", "amber", "wood":
		default:
			return clikit.Usagef("-color must be neon, cyan, magenta, amber, or wood, got %q", color)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mdjbOptions{
			Preset:   preset,
			Scale:    scale,
			Lit:      lit,
			Monitors: monitors,
			Laptop:   laptop,
			Color:    color,
			Seed:     seed,
		}

		built, rep, err := mdjbBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh djbooth: export glb: %w", err)
		}

		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh djbooth: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh djbooth: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mdjbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdjbooth"},
			mdjbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Mesh Builder Primitives
// -----------------------------------------------------------------------------

type mdjbRNG struct {
	state uint64
}

func mdjbNewRNG(seed int64) *mdjbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdjbRNG{state: s}
}

func (r *mdjbRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdjbRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mdjbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

type mdjbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdjbParts struct {
	body     *mdjbSubmesh
	trim     *mdjbSubmesh
	ledMain  *mdjbSubmesh
	ledAcc   *mdjbSubmesh
	deck     *mdjbSubmesh
	controls *mdjbSubmesh
	speaker  *mdjbSubmesh
}

func mdjbNewParts() *mdjbParts {
	return &mdjbParts{
		body:     &mdjbSubmesh{},
		trim:     &mdjbSubmesh{},
		ledMain:  &mdjbSubmesh{},
		ledAcc:   &mdjbSubmesh{},
		deck:     &mdjbSubmesh{},
		controls: &mdjbSubmesh{},
		speaker:  &mdjbSubmesh{},
	}
}

func (m *mdjbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdjbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdjbSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mdjbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdjbCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mdjbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	type faceSpec struct {
		p [4][3]float64
		n [3]float64
		u [2]float64
	}
	faces := [6]faceSpec{
		// +Z front
		{p: [4][3]float64{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}, n: [3]float64{0, 0, 1}, u: [2]float64{sx, sy}},
		// -Z back
		{p: [4][3]float64{{x1, y0, z0}, {x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}}, n: [3]float64{0, 0, -1}, u: [2]float64{sx, sy}},
		// +X right
		{p: [4][3]float64{{x1, y0, z1}, {x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}}, n: [3]float64{1, 0, 0}, u: [2]float64{sz, sy}},
		// -X left
		{p: [4][3]float64{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}, n: [3]float64{-1, 0, 0}, u: [2]float64{sz, sy}},
		// +Y top
		{p: [4][3]float64{{x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}, {x0, y1, z0}}, n: [3]float64{0, 1, 0}, u: [2]float64{sx, sz}},
		// -Y bottom
		{p: [4][3]float64{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}, n: [3]float64{0, -1, 0}, u: [2]float64{sx, sz}},
	}
	for _, f := range faces {
		v0 := m.addVertex(f.p[0][0], f.p[0][1], f.p[0][2], f.n[0], f.n[1], f.n[2], 0, 0)
		v1 := m.addVertex(f.p[1][0], f.p[1][1], f.p[1][2], f.n[0], f.n[1], f.n[2], f.u[0], 0)
		v2 := m.addVertex(f.p[2][0], f.p[2][1], f.p[2][2], f.n[0], f.n[1], f.n[2], f.u[0], f.u[1])
		v3 := m.addVertex(f.p[3][0], f.p[3][1], f.p[3][2], f.n[0], f.n[1], f.n[2], 0, f.u[1])
		m.addQuad(v0, v1, v2, v3)
	}
}

func mdjbRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

// addRotatedBox appends a box centered at (cx, cy, cz) rotated by Euler angles (rx, ry, rz) in radians.
func (m *mdjbSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type faceSpec struct {
		p [4][3]float64
		n [3]float64
		u [2]float64
	}
	faces := [6]faceSpec{
		{p: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: [3]float64{0, 0, 1}, u: [2]float64{sx, sy}},
		{p: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: [3]float64{0, 0, -1}, u: [2]float64{sx, sy}},
		{p: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: [3]float64{1, 0, 0}, u: [2]float64{sz, sy}},
		{p: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: [3]float64{-1, 0, 0}, u: [2]float64{sz, sy}},
		{p: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: [3]float64{0, 1, 0}, u: [2]float64{sx, sz}},
		{p: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: [3]float64{0, -1, 0}, u: [2]float64{sx, sz}},
	}
	for _, f := range faces {
		nx, ny, nz := mdjbRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		nx, ny, nz = mdjbNormalize3(nx, ny, nz)
		var v [4]uint32
		uvs := [4][2]float64{{0, 0}, {f.u[0], 0}, {f.u[0], f.u[1]}, {0, f.u[1]}}
		for i := 0; i < 4; i++ {
			px, py, pz := mdjbRotateXYZ(f.p[i][0], f.p[i][1], f.p[i][2], rx, ry, rz)
			v[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(v[0], v[1], v[2], v[3])
	}
}

// addBeveledPrism appends a frustum-shaped prism with bottom size (wBot, dBot) at y0 and top size (wTop, dTop) at y1.
func (m *mdjbSubmesh) addBeveledPrism(cx, y0, y1, cz, wBot, dBot, wTop, dTop float64) {
	if y1 <= y0 || wBot <= 0 || dBot <= 0 || wTop <= 0 || dTop <= 0 {
		return
	}
	xb, zb := wBot*0.5, dBot*0.5
	xt, zt := wTop*0.5, dTop*0.5

	b0 := [3]float64{cx - xb, y0, cz + zb}
	b1 := [3]float64{cx + xb, y0, cz + zb}
	b2 := [3]float64{cx + xb, y0, cz - zb}
	b3 := [3]float64{cx - xb, y0, cz - zb}

	t0 := [3]float64{cx - xt, y1, cz + zt}
	t1 := [3]float64{cx + xt, y1, cz + zt}
	t2 := [3]float64{cx + xt, y1, cz - zt}
	t3 := [3]float64{cx - xt, y1, cz - zt}

	addFlatQuad := func(p0, p1, p2, p3 [3]float64) {
		e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		e2x, e2y, e2z := p3[0]-p0[0], p3[1]-p0[1], p3[2]-p0[2]
		nx, ny, nz := mdjbCross3(e1x, e1y, e1z, e2x, e2y, e2z)
		nx, ny, nz = mdjbNormalize3(nx, ny, nz)
		v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
		v2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
		v3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	}

	addFlatQuad(b0, b1, t1, t0) // +Z front
	addFlatQuad(b1, b2, t2, t1) // +X right
	addFlatQuad(b2, b3, t3, t2) // -Z back
	addFlatQuad(b3, b0, t0, t3) // -X left
	addFlatQuad(t0, t1, t2, t3) // +Y top
	addFlatQuad(b3, b2, b1, b0) // -Y bottom
}

// addCylinderY appends a vertical cylinder/frustum along Y from y0 to y1.
func (m *mdjbSubmesh) addCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	if y1 <= y0 || (rBot <= 0 && rTop <= 0) {
		return
	}
	h := y1 - y0
	slope := (rBot - rTop) / h
	nyLen := math.Sqrt(1 + slope*slope)
	nRad := 1.0 / nyLen
	nUp := slope / nyLen

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := ca*nRad, nUp, sa*nRad
		m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i1, i3)
		m.addTri(i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

// addRingY appends a hollow vertical cylindrical ring (annulus) between rInner and rOuter.
func (m *mdjbSubmesh) addRingY(cx, y0, y1, cz, rInner, rOuter float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	if y1 <= y0 || rOuter <= rInner || rInner <= 0 {
		return
	}
	// Outer wall
	outBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rOuter, y0, cz+sa*rOuter, ca, 0, sa, u, 0)
		m.addVertex(cx+ca*rOuter, y1, cz+sa*rOuter, ca, 0, sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := outBase + uint32(i*2)
		m.addTri(i0, i0+1, i0+3)
		m.addTri(i0, i0+3, i0+2)
	}
	// Inner wall
	inBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rInner, y0, cz+sa*rInner, -ca, 0, -sa, u, 0)
		m.addVertex(cx+ca*rInner, y1, cz+sa*rInner, -ca, 0, -sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := inBase + uint32(i*2)
		m.addTri(i0, i0+3, i0+1)
		m.addTri(i0, i0+2, i0+3)
	}
	// Top annular cap
	topBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rInner, y1, cz+sa*rInner, 0, 1, 0, u, 0)
		m.addVertex(cx+ca*rOuter, y1, cz+sa*rOuter, 0, 1, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := topBase + uint32(i*2)
		m.addTri(i0, i0+2, i0+3)
		m.addTri(i0, i0+3, i0+1)
	}
	// Bottom annular cap
	botBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rInner, y0, cz+sa*rInner, 0, -1, 0, u, 0)
		m.addVertex(cx+ca*rOuter, y0, cz+sa*rOuter, 0, -1, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := botBase + uint32(i*2)
		m.addTri(i0, i0+3, i0+2)
		m.addTri(i0, i0+1, i0+3)
	}
}

// addCylinderAxis appends a cylinder between arbitrary 3D points A and B.
func (m *mdjbSubmesh) addCylinderAxis(ax, ay, az, bx, by, bz, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Pick orthogonal basis (tx, ty, tz) and (bxv, byv, bzv).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	tx, ty, tz := mdjbCross3(refX, refY, refZ, ux, uy, uz)
	tx, ty, tz = mdjbNormalize3(tx, ty, tz)
	vx, vy, vz := mdjbCross3(ux, uy, uz, tx, ty, tz)
	vx, vy, vz = mdjbNormalize3(vx, vy, vz)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := tx*ca + vx*sa
		ny := ty*ca + vy*sa
		nz := tz*ca + vz*sa
		m.addVertex(ax+nx*r0, ay+ny*r0, az+nz*r0, nx, ny, nz, u, 0)
		m.addVertex(bx+nx*r1, by+ny*r1, bz+nz*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.addTri(i0, i0+3, i0+1)
		m.addTri(i0, i0+2, i0+3)
	}
	if capA && r0 > 1e-6 {
		center := m.addVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := tx*ca + vx*sa
			ry := ty*ca + vy*sa
			rz := tz*ca + vz*sa
			m.addVertex(ax+rx*r0, ay+ry*r0, az+rz*r0, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capB && r1 > 1e-6 {
		center := m.addVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := tx*ca + vx*sa
			ry := ty*ca + vy*sa
			rz := tz*ca + vz*sa
			m.addVertex(bx+rx*r1, by+ry*r1, bz+rz*r1, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

// -----------------------------------------------------------------------------
// Shared DJ Equipment Sub-Assemblies
// -----------------------------------------------------------------------------

// mdjbAddCDJDeck builds a modern CDJ media player deck on top of deckY.
func mdjbAddCDJDeck(mp *mdjbParts, cx, deckY, cz float64, scale float64) {
	w := 0.34 * scale
	d := 0.42 * scale
	h := 0.065 * scale

	// Chassis body & brushed top rim.
	mp.body.addBox(cx, deckY+h*0.5, cz, w, h, d)
	mp.trim.addBox(cx, deckY+h+0.002, cz, w*0.96, 0.004, d*0.96)

	// Circular jog wheel platter + glowing concentric LED ring.
	jogZ := cz - d*0.10
	jogR := 0.102 * scale
	mp.deck.addCylinderY(cx, deckY+h, deckY+h+0.022*scale, jogZ, jogR, jogR*0.96, 24, false, true)
	mp.ledMain.addRingY(cx, deckY+h+0.004*scale, deckY+h+0.024*scale, jogZ, jogR*0.78, jogR*0.87, 24)
	mp.trim.addCylinderY(cx, deckY+h+0.022*scale, deckY+h+0.025*scale, jogZ, jogR*0.36, jogR*0.36, 16, false, true)

	// Angled top LCD waveform display screen (+Z side facing DJ).
	scrZ := cz + d*0.31
	mp.body.addRotatedBox(cx, deckY+h+0.022*scale, scrZ, w*0.76, 0.016*scale, 0.10*scale, -0.22, 0, 0)
	mp.ledAcc.addRotatedBox(cx, deckY+h+0.030*scale, scrZ-0.002, w*0.66, 0.004*scale, 0.078*scale, -0.22, 0, 0)

	// Play/Cue circular transport pads.
	padZ := cz - d*0.36
	mp.ledMain.addCylinderY(cx-w*0.34, deckY+h, deckY+h+0.010*scale, padZ, 0.018*scale, 0.018*scale, 14, false, true)
	mp.ledAcc.addCylinderY(cx-w*0.20, deckY+h, deckY+h+0.010*scale, padZ, 0.018*scale, 0.018*scale, 14, false, true)

	// Tempo pitch fader slot + knob on right edge.
	pitchX := cx + w*0.39
	mp.deck.addBox(pitchX, deckY+h+0.003, cz-d*0.08, 0.016*scale, 0.006, 0.14*scale)
	mp.controls.addBox(pitchX, deckY+h+0.013*scale, cz-d*0.09, 0.024*scale, 0.016*scale, 0.020*scale)
}

// mdjbAddVinylTurntable builds a direct-drive 12-inch vinyl turntable with tonearm.
func mdjbAddVinylTurntable(mp *mdjbParts, cx, deckY, cz float64, mirrorTonearm bool, rng *mdjbRNG) {
	w := 0.44
	d := 0.36
	h := 0.068

	// Heavy plinth + isolation feet.
	for _, fx := range []float64{-w * 0.42, w * 0.42} {
		for _, fz := range []float64{-d * 0.40, d * 0.40} {
			mp.trim.addCylinderY(cx+fx, deckY, deckY+0.012, cz+fz, 0.022, 0.020, 10, true, false)
		}
	}
	mp.body.addBox(cx, deckY+0.012+h*0.5, cz, w, h, d)
	topY := deckY + 0.012 + h

	// Aluminum platter with strobe rim.
	armSide := 1.0
	if mirrorTonearm {
		armSide = -1.0
	}
	platterX := cx - armSide*0.038
	platterR := 0.155
	mp.trim.addCylinderY(platterX, topY, topY+0.018, cz, platterR, platterR*0.97, 28, false, true)

	// Glossy black 12-inch LP vinyl record + center label + spindle.
	mp.deck.addCylinderY(platterX, topY+0.018, topY+0.023, cz, platterR*0.95, platterR*0.95, 28, false, true)
	mp.controls.addCylinderY(platterX, topY+0.023, topY+0.025, cz, 0.048, 0.048, 18, false, true)
	mp.trim.addCylinderY(platterX, topY+0.025, topY+0.036, cz, 0.004, 0.003, 8, false, true)

	// Gimbal base, counterweight, S-shaped tonearm, and angled headshell.
	gimbalX := cx + armSide*0.158
	gimbalZ := cz + 0.095
	mp.trim.addCylinderY(gimbalX, topY, topY+0.028, gimbalZ, 0.036, 0.032, 14, false, true)
	mp.controls.addCylinderY(gimbalX, topY+0.028, topY+0.044, gimbalZ, 0.016, 0.016, 12, false, true)

	armY := topY + 0.038
	midX := gimbalX - armSide*0.018
	midZ := cz - 0.015
	tipOffset := rng.rangeFloat(-0.012, 0.012)
	headX := platterX + armSide*(0.088+tipOffset)
	headZ := cz - 0.075
	mp.trim.addCylinderAxis(gimbalX, armY, gimbalZ+0.030, gimbalX, armY, gimbalZ-0.010, 0.009, 0.009, 10, true, true)
	mp.trim.addCylinderAxis(gimbalX, armY, gimbalZ, midX, armY, midZ, 0.0045, 0.0045, 8, true, true)
	mp.trim.addCylinderAxis(midX, armY, midZ, headX, armY-0.006, headZ, 0.0042, 0.0040, 8, true, true)
	mp.controls.addRotatedBox(headX, armY-0.010, headZ-0.010, 0.020, 0.012, 0.036, 0, armSide*0.35, 0)

	// Start/stop button & strobe pop-up lamp.
	btnX := cx - armSide*0.175
	mp.trim.addBox(btnX, topY+0.006, cz-0.130, 0.042, 0.012, 0.032)
	mp.ledMain.addCylinderY(btnX+armSide*0.045, topY, topY+0.016, cz-0.132, 0.008, 0.006, 10, false, true)

	// Pitch slider.
	pitchX := cx + armSide*0.185
	mp.deck.addBox(pitchX, topY+0.003, cz-0.045, 0.018, 0.006, 0.135)
	mp.controls.addBox(pitchX, topY+0.013, cz-0.045+rng.rangeFloat(-0.02, 0.02), 0.024, 0.015, 0.018)
}

// mdjbAddClubMixer builds a 4-channel club DJ mixer with faders, EQ knobs, VU meters, and RGB pads.
func mdjbAddClubMixer(mp *mdjbParts, cx, deckY, cz float64, channels int, rng *mdjbRNG) {
	if channels < 2 {
		channels = 2
	}
	w := 0.34
	if channels == 2 {
		w = 0.28
	}
	d := 0.42
	h := 0.068

	mp.body.addBox(cx, deckY+h*0.5, cz, w, h, d)
	mp.deck.addBox(cx, deckY+h+0.002, cz, w*0.95, 0.004, d*0.95)
	topY := deckY + h + 0.004

	// Channel strips: fader track + fader cap + 4 EQ/filter rotary knobs.
	span := w * 0.68
	for i := 0; i < channels; i++ {
		t := 0.5
		if channels > 1 {
			t = float64(i) / float64(channels-1)
		}
		x := cx - span*0.5 + t*span
		// Channel fader slot and cap.
		mp.body.addBox(x, topY+0.002, cz-0.070, 0.008, 0.004, 0.095)
		capZ := cz - 0.070 + rng.rangeFloat(-0.028, 0.028)
		mp.controls.addBox(x, topY+0.013, capZ, 0.022, 0.018, 0.015)

		// 4 EQ / trim / filter rotary knobs.
		for k := 0; k < 4; k++ {
			kz := cz + 0.015 + float64(k)*0.044
			mp.controls.addCylinderY(x, topY, topY+0.018, kz, 0.011, 0.009, 10, false, true)
			mp.trim.addCylinderY(x, topY+0.018, topY+0.020, kz, 0.008, 0.008, 10, false, true)
		}
	}

	// Horizontal crossfader at front-bottom (-Z edge closest to DJ).
	mp.body.addBox(cx, topY+0.002, cz-0.165, 0.11, 0.004, 0.008)
	mp.controls.addBox(cx+rng.rangeFloat(-0.025, 0.025), topY+0.013, cz-0.165, 0.016, 0.018, 0.024)

	// Twin vertical LED VU meter columns on right side of mixer.
	meterBaseX := cx + w*0.39
	for col := 0; col < 2; col++ {
		mx := meterBaseX + float64(col)*0.018
		litBars := 4 + int(rng.float01()*4.0)
		for b := 0; b < 7; b++ {
			bz := cz - 0.08 + float64(b)*0.024
			target := mp.ledMain
			if b >= 5 {
				target = mp.ledAcc
			}
			if b < litBars {
				target.addBox(mx, topY+0.004, bz, 0.011, 0.006, 0.014)
			} else {
				mp.body.addBox(mx, topY+0.003, bz, 0.011, 0.004, 0.014)
			}
		}
	}

	// 4 backlit RGB performance pads along the left side.
	padX := cx - w*0.40
	for p := 0; p < 4; p++ {
		pz := cz - 0.09 + float64(p)*0.042
		if p%2 == 0 {
			mp.ledMain.addBox(padX, topY+0.005, pz, 0.026, 0.008, 0.026)
		} else {
			mp.ledAcc.addBox(padX, topY+0.005, pz, 0.026, 0.008, 0.026)
		}
	}
}

// mdjbAddRotaryMixer builds an audiophile boutique rotary mixer with large knurled pots and warm VU windows.
func mdjbAddRotaryMixer(mp *mdjbParts, cx, deckY, cz float64, rng *mdjbRNG) {
	w, d, h := 0.34, 0.36, 0.072
	mp.body.addBox(cx, deckY+h*0.5, cz, w, h, d)
	mp.trim.addBox(cx, deckY+h+0.002, cz, w*0.94, 0.004, d*0.94)
	topY := deckY + h + 0.004

	// 4 large rotary level pots + 3-band isolator pots above.
	for i := 0; i < 4; i++ {
		x := cx - 0.105 + float64(i)*0.070
		mp.controls.addCylinderY(x, topY, topY+0.024, cz-0.085, 0.022, 0.020, 16, false, true)
		mp.ledMain.addRingY(x, topY, topY+0.005, cz-0.085, 0.023, 0.027, 16)
		for k := 0; k < 2; k++ {
			kz := cz - 0.010 + float64(k)*0.052
			mp.controls.addCylinderY(x, topY, topY+0.018, kz, 0.013, 0.012, 12, false, true)
		}
	}

	// Dual warm backlit analog VU meter windows at top (+Z).
	for _, side := range []float64{-1, 1} {
		vx := cx + side*0.072
		vz := cz + 0.115
		mp.body.addBox(vx, topY+0.012, vz, 0.105, 0.024, 0.058)
		mp.ledAcc.addRotatedBox(vx, topY+0.023, vz-0.003, 0.090, 0.004, 0.044, -0.18, 0, 0)
		// Needle line
		mp.body.addRotatedBox(vx+rng.rangeFloat(-0.015, 0.015), topY+0.026, vz-0.003, 0.004, 0.004, 0.032, -0.18, rng.rangeFloat(-0.3, 0.3), 0)
	}
}

// mdjbAddLaptopStand builds a raised C-frame DJ laptop stand with an open laptop.
func mdjbAddLaptopStand(mp *mdjbParts, cx, deckY, cz, yaw float64) {
	// Base plate, vertical riser column, and angled cradle tray.
	mp.trim.addRotatedBox(cx, deckY+0.006, cz, 0.24, 0.012, 0.20, 0, yaw, 0)
	mp.trim.addCylinderAxis(cx, deckY+0.012, cz+0.06, cx, deckY+0.25, cz+0.05, 0.016, 0.014, 12, true, true)
	mp.trim.addRotatedBox(cx, deckY+0.255, cz, 0.28, 0.010, 0.21, -0.18, yaw, 0)

	// Open laptop base (keyboard deck) on the cradle.
	baseY := deckY + 0.268
	mp.trim.addRotatedBox(cx, baseY, cz, 0.32, 0.014, 0.22, -0.18, yaw, 0)
	mp.deck.addRotatedBox(cx, baseY+0.008, cz-0.008, 0.27, 0.004, 0.13, -0.18, yaw, 0)

	// Hinged display lid facing DJ (-Z) with glowing DJ software waveform screen.
	hingeZ := cz + 0.105*math.Cos(yaw)
	hingeX := cx + 0.105*math.Sin(yaw)
	scrY := baseY + 0.125
	mp.trim.addRotatedBox(hingeX, scrY, hingeZ+0.025*math.Cos(yaw), 0.32, 0.21, 0.010, -0.22, yaw, 0)
	mp.ledMain.addRotatedBox(hingeX-0.006*math.Sin(yaw), scrY, hingeZ+0.018*math.Cos(yaw), 0.29, 0.18, 0.004, -0.22, yaw, 0)
	mp.ledAcc.addRotatedBox(hingeX-0.009*math.Sin(yaw), scrY+0.02, hingeZ+0.015*math.Cos(yaw), 0.25, 0.028, 0.004, -0.22, yaw, 0)
}

// mdjbAddHeadphones builds resting over-ear DJ headphones on the console surface.
func mdjbAddHeadphones(mp *mdjbParts, cx, deckY, cz float64) {
	// Two circular earcups resting slightly angled on the deck.
	cupR := 0.044
	for _, side := range []float64{-1, 1} {
		ex := cx + side*0.072
		ez := cz - 0.025
		mp.deck.addCylinderY(ex, deckY+0.008, deckY+0.032, ez, cupR, cupR*0.92, 16, true, true)
		mp.controls.addRingY(ex, deckY, deckY+0.014, ez, cupR*0.58, cupR*1.04, 16)
		mp.trim.addCylinderY(ex, deckY+0.032, deckY+0.036, ez, cupR*0.42, cupR*0.42, 12, false, true)
	}
	// Arched headband lying flat across +Z side of the earcups.
	segs := 10
	prevX := cx - 0.072
	prevZ := cz - 0.025
	bandY := deckY + 0.022
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - t)
		nx := cx + math.Cos(ang)*0.078
		nz := cz - 0.025 + math.Sin(ang)*0.115
		mp.controls.addCylinderAxis(prevX, bandY, prevZ, nx, bandY, nz, 0.011, 0.011, 8, true, true)
		prevX, prevZ = nx, nz
	}
}

// mdjbAddMonitorSpeakers adds twin flanking booth monitor speakers on telescoping floor stands.
func mdjbAddMonitorSpeakers(mp *mdjbParts, halfSpan, standH, zPos float64, walnutStyle bool) {
	for _, side := range []float64{-1, 1} {
		sx := side * halfSpan
		// Weighted tripod/plate base grounded at y = 0.
		mp.body.addCylinderY(sx, 0, 0.024, zPos, 0.22, 0.20, 16, true, true)
		mp.trim.addCylinderY(sx, 0.024, standH, zPos, 0.024, 0.020, 12, false, true)
		mp.trim.addBox(sx, standH+0.010, zPos, 0.24, 0.020, 0.24)

		// Speaker enclosure angled inward toward the DJ (-Z).
		yaw := -side * 0.34
		cabW, cabH, cabD := 0.28, 0.42, 0.27
		cabY := standH + 0.020 + cabH*0.5
		if walnutStyle {
			mp.body.addRotatedBox(sx, cabY, zPos, cabW, cabH, cabD, 0, yaw, 0)
		} else {
			mp.deck.addRotatedBox(sx, cabY, zPos, cabW, cabH, cabD, 0, yaw, 0)
		}
		// Front acoustic baffle facing DJ (-Z rotated by yaw).
		fwdX := -math.Sin(yaw)
		fwdZ := -math.Cos(yaw)
		baffleOff := cabD*0.5 + 0.005
		bx := sx + fwdX*baffleOff
		bz := zPos + fwdZ*baffleOff

		// Main woofer cone & tweeter dome.
		wooY := cabY - 0.065
		mp.speaker.addCylinderAxis(bx-fwdX*0.012, wooY, bz-fwdZ*0.012, bx+fwdX*0.014, wooY, bz+fwdZ*0.014, 0.095, 0.072, 18, true, true)
		mp.trim.addCylinderAxis(bx, wooY, bz, bx+fwdX*0.010, wooY, bz+fwdZ*0.010, 0.102, 0.102, 18, false, false)

		tweY := cabY + 0.115
		mp.speaker.addCylinderAxis(bx-fwdX*0.008, tweY, bz-fwdZ*0.008, bx+fwdX*0.012, tweY, bz+fwdZ*0.012, 0.042, 0.028, 14, true, true)
		// Status power LED.
		mp.ledMain.addRotatedBox(bx+fwdX*0.006, cabY+0.18, bz+fwdZ*0.006, 0.036, 0.008, 0.008, 0, yaw, 0)
	}
}

// mdjbAddSubwoofer adds a large floor-standing festival subwoofer cabinet.
func mdjbAddSubwoofer(mp *mdjbParts, cx, y0, cz, w, h, d float64) {
	mp.body.addBox(cx, y0+h*0.5, cz, w, h, d)
	// Brushed metal corner edge trims.
	for _, sx := range []float64{-w * 0.49, w * 0.49} {
		mp.trim.addBox(cx+sx, y0+h*0.5, cz+d*0.49, 0.025, h*0.96, 0.025)
	}
	// Dual massive 18-inch woofer drivers on front (+Z).
	frontZ := cz + d*0.5
	r := math.Min(w, h*0.44) * 0.42
	for _, dy := range []float64{-h * 0.23, h * 0.23} {
		wy := y0 + h*0.5 + dy
		mp.speaker.addCylinderAxis(cx, wy, frontZ-0.02, cx, wy, frontZ+0.022, r, r*0.76, 20, true, true)
		mp.controls.addCylinderAxis(cx, wy, frontZ+0.015, cx, wy, frontZ+0.030, r*0.32, r*0.24, 14, false, true)
	}
	// Front LED accent strip at top.
	mp.ledMain.addBox(cx, y0+h-0.028, frontZ+0.008, w*0.86, 0.018, 0.012)
}

// mdjbAddTrussColumn builds a 4-chord aluminum box truss column from y0 to y1.
func mdjbAddTrussColumn(mp *mdjbParts, cx, y0, y1, cz, size float64, bays int) {
	hs := size * 0.5
	rChord := 0.020
	rBrace := 0.011
	corners := [4][2]float64{{-hs, -hs}, {hs, -hs}, {hs, hs}, {-hs, hs}}
	for _, c := range corners {
		mp.trim.addCylinderY(cx+c[0], y0, y1, cz+c[1], rChord, rChord, 8, true, true)
	}
	if bays < 1 {
		bays = 1
	}
	bayH := (y1 - y0) / float64(bays)
	for b := 0; b < bays; b++ {
		ya := y0 + float64(b)*bayH
		yb := ya + bayH
		for i := 0; i < 4; i++ {
			c0 := corners[i]
			c1 := corners[(i+1)%4]
			mp.trim.addCylinderAxis(cx+c0[0], ya, cz+c0[1], cx+c1[0], yb, cz+c1[1], rBrace, rBrace, 6, false, false)
			mp.trim.addCylinderAxis(cx+c0[0], yb, cz+c0[1], cx+c1[0], yb, cz+c1[1], rBrace, rBrace, 6, false, false)
		}
	}
}

// mdjbAddTrussBeam builds a horizontal 4-chord aluminum box truss span from x0 to x1.
func mdjbAddTrussBeam(mp *mdjbParts, x0, x1, cy, cz, size float64, bays int) {
	hs := size * 0.5
	rChord := 0.020
	rBrace := 0.011
	corners := [4][2]float64{{-hs, -hs}, {hs, -hs}, {hs, hs}, {-hs, hs}}
	for _, c := range corners {
		mp.trim.addCylinderAxis(x0, cy+c[0], cz+c[1], x1, cy+c[0], cz+c[1], rChord, rChord, 8, true, true)
	}
	if bays < 1 {
		bays = 1
	}
	bayW := (x1 - x0) / float64(bays)
	for b := 0; b < bays; b++ {
		xa := x0 + float64(b)*bayW
		xb := xa + bayW
		for i := 0; i < 4; i++ {
			c0 := corners[i]
			c1 := corners[(i+1)%4]
			mp.trim.addCylinderAxis(xa, cy+c0[0], cz+c0[1], xb, cy+c1[0], cz+c1[1], rBrace, rBrace, 6, false, false)
		}
	}
}

// mdjbAddVinylCrate adds a floor-standing milk crate filled with slightly jittered vinyl record sleeves.
func mdjbAddVinylCrate(mp *mdjbParts, cx, y0, cz float64, rng *mdjbRNG) {
	w, h, d := 0.36, 0.32, 0.36
	// Crate bottom + corner posts + horizontal rails.
	mp.body.addBox(cx, y0+0.012, cz, w, 0.024, d)
	for _, sx := range []float64{-w * 0.46, w * 0.46} {
		for _, sz := range []float64{-d * 0.46, d * 0.46} {
			mp.body.addBox(cx+sx, y0+h*0.5, cz+sz, 0.026, h, 0.026)
		}
	}
	for _, ry := range []float64{y0 + 0.11, y0 + 0.21, y0 + h - 0.015} {
		mp.body.addBox(cx, ry, cz+d*0.47, w, 0.022, 0.018)
		mp.body.addBox(cx, ry, cz-d*0.47, w, 0.022, 0.018)
		mp.body.addBox(cx+w*0.47, ry, cz, 0.018, 0.022, d)
		mp.body.addBox(cx-w*0.47, ry, cz, 0.018, 0.022, d)
	}
	// 12 vinyl sleeves protruding slightly above the crate rim.
	sleeveCount := 12
	for i := 0; i < sleeveCount; i++ {
		t := (float64(i) + 0.5) / float64(sleeveCount)
		sz := cz - d*0.38 + t*(d*0.76)
		tilt := rng.rangeFloat(-0.08, 0.08)
		hOff := rng.rangeFloat(0.0, 0.025)
		target := mp.controls
		if i%3 == 0 {
			target = mp.deck
		} else if i%4 == 1 {
			target = mp.ledAcc
		}
		target.addRotatedBox(cx+rng.rangeFloat(-0.008, 0.008), y0+0.024+0.165+hOff, sz, 0.31, 0.315, 0.009, tilt, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset Builders
// -----------------------------------------------------------------------------

// mdjbBuildClub builds a modern beveled matte-black nightclub DJ booth with glowing geometric LED fascia.
func mdjbBuildClub(mp *mdjbParts, opts mdjbOptions, rng *mdjbRNG) {
	w, d, deskH := 2.15, 0.86, 1.02

	// Stepped base plinth + underglow kickplate LED strip.
	mp.body.addBox(0, 0.045, 0, w*0.94, 0.09, d*0.92)
	mp.ledMain.addBox(0, 0.032, d*0.465, w*0.88, 0.022, 0.016)

	// Main beveled angular matte-black cabinet carcass.
	mp.body.addBeveledPrism(0, 0.09, deskH, 0, w*0.92, d*0.86, w, d)

	// Brushed aluminum vertical corner frames & top edge lip.
	for _, side := range []float64{-1, 1} {
		mp.trim.addBox(side*(w*0.495), (0.09+deskH)*0.5, d*0.45, 0.035, deskH-0.09, 0.045)
		mp.trim.addBox(side*(w*0.495), deskH+0.012, 0, 0.030, 0.024, d*1.01)
	}
	mp.trim.addBox(0, deskH+0.012, d*0.495, w*1.01, 0.024, 0.030)

	// Front recessed dark acrylic panel + geometric cyan/magenta chevron LED fascia.
	frontZ := d*0.49 + 0.012
	mp.deck.addBox(0, 0.56, frontZ, w*0.82, 0.72, 0.022)
	// Top and bottom horizontal neon framing bars.
	mp.ledMain.addBox(0, 0.90, frontZ+0.016, w*0.80, 0.024, 0.018)
	mp.ledMain.addBox(0, 0.22, frontZ+0.016, w*0.80, 0.024, 0.018)
	// Geometric V-chevron neon centerpiece.
	for _, side := range []float64{-1, 1} {
		mp.ledAcc.addRotatedBox(side*0.24, 0.56, frontZ+0.020, 0.56, 0.030, 0.020, 0, 0, side*0.46)
		mp.ledMain.addRotatedBox(side*0.44, 0.56, frontZ+0.018, 0.44, 0.024, 0.018, 0, 0, side*0.46)
		// Flanking vertical equalizer strips.
		for k := 0; k < 4; k++ {
			kx := side * (0.64 + float64(k)*0.062)
			kh := 0.20 + rng.rangeFloat(0.08, 0.42)
			target := mp.ledMain
			if k%2 == 1 {
				target = mp.ledAcc
			}
			target.addBox(kx, 0.25+kh*0.5, frontZ+0.018, 0.026, kh, 0.016)
		}
	}

	// Front privacy riser lip along the audience side of the tabletop.
	mp.body.addBox(0, deskH+0.085, d*0.43, w*0.96, 0.14, 0.055)
	mp.ledAcc.addBox(0, deskH+0.158, d*0.455, w*0.92, 0.014, 0.016)

	// Console equipment: twin CDJs + 4-channel club mixer.
	deckY := deskH
	mdjbAddCDJDeck(mp, -0.52, deckY, -0.05, 1.0)
	mdjbAddCDJDeck(mp, 0.52, deckY, -0.05, 1.0)
	mdjbAddClubMixer(mp, 0, deckY, -0.05, 4, rng)

	if opts.Laptop {
		mdjbAddLaptopStand(mp, -0.84, deckY, 0.14, 0.24)
		mdjbAddHeadphones(mp, 0.84, deckY, -0.10)
	}
	if opts.Monitors {
		mdjbAddMonitorSpeakers(mp, w*0.5+0.28, 1.24, 0.05, false)
	}
}

// mdjbBuildVinyl builds a hip-hop/house road-worn aluminum flight-case table with dual turntables and milk crate.
func mdjbBuildVinyl(mp *mdjbParts, opts mdjbOptions, rng *mdjbRNG) {
	w, d, deskH := 2.08, 0.80, 0.96
	caseH := 0.20

	// Folding heavy-duty aluminum road-case legs & cross-braces grounded at y = 0.
	legY := deskH - caseH
	for _, sx := range []float64{-w * 0.44, w * 0.44} {
		for _, sz := range []float64{-d * 0.38, d * 0.38} {
			mp.trim.addCylinderY(sx, 0, legY, sz, 0.022, 0.022, 10, true, true)
			mp.body.addCylinderY(sx, 0, 0.028, sz, 0.032, 0.028, 10, true, true)
		}
		// Side X-brace.
		mp.trim.addCylinderAxis(sx, 0.12, -d*0.36, sx, legY-0.06, d*0.36, 0.014, 0.014, 8, false, false)
		mp.trim.addCylinderAxis(sx, 0.12, d*0.36, sx, legY-0.06, -d*0.36, 0.014, 0.014, 8, false, false)
	}
	// Front apron panel with subtle LED strip under the case.
	mp.body.addBox(0, legY*0.5+0.06, d*0.36, w*0.86, legY*0.76, 0.024)
	mp.ledMain.addBox(0, legY-0.02, d*0.385, w*0.80, 0.018, 0.014)

	// Main flight-case coffin enclosure.
	caseMidY := legY + caseH*0.5
	mp.body.addBox(0, caseMidY, 0, w, caseH, d)

	// Brushed aluminum L-extrusion trim around all 12 edges + 8 ball corner protectors.
	mp.trim.addBox(0, legY+0.014, d*0.502, w+0.02, 0.028, 0.024)
	mp.trim.addBox(0, deskH-0.014, d*0.502, w+0.02, 0.028, 0.024)
	mp.trim.addBox(0, legY+0.014, -d*0.502, w+0.02, 0.028, 0.024)
	mp.trim.addBox(0, deskH-0.014, -d*0.502, w+0.02, 0.028, 0.024)
	for _, sx := range []float64{-w * 0.502, w * 0.502} {
		mp.trim.addBox(sx, legY+0.014, 0, 0.024, 0.028, d+0.02)
		mp.trim.addBox(sx, deskH-0.014, 0, 0.024, 0.028, d+0.02)
		for _, sz := range []float64{-d * 0.502, d * 0.502} {
			mp.trim.addBox(sx, caseMidY, sz, 0.032, caseH+0.01, 0.032)
			for _, cy := range []float64{legY, deskH} {
				mp.trim.addBox(sx, cy, sz, 0.056, 0.056, 0.056)
			}
		}
	}
	// Front butterfly latches.
	for _, lx := range []float64{-0.62, 0, 0.62} {
		mp.trim.addBox(lx, caseMidY, d*0.512, 0.085, 0.065, 0.016)
	}

	// Twin direct-drive vinyl turntables + 2-channel battle mixer.
	mdjbAddVinylTurntable(mp, -0.52, deskH, -0.02, false, rng)
	mdjbAddVinylTurntable(mp, 0.52, deskH, -0.02, true, rng)
	mdjbAddClubMixer(mp, 0, deskH, -0.02, 2, rng)

	// Milk crate of vinyl sleeves grounded on floor beside the right side.
	mdjbAddVinylCrate(mp, w*0.5+0.24, 0, -0.10, rng)

	if opts.Laptop {
		mdjbAddLaptopStand(mp, -0.84, deskH, 0.16, 0.20)
		mdjbAddHeadphones(mp, 0.84, deskH, -0.14)
	}
	if opts.Monitors {
		mdjbAddMonitorSpeakers(mp, w*0.5+0.64, 1.18, 0.06, false)
	}
}

// mdjbBuildFestival builds a grand EDM stage DJ riser with rear aluminum lighting truss arch, LED video wall, and subwoofers.
func mdjbBuildFestival(mp *mdjbParts, opts mdjbOptions, rng *mdjbRNG) {
	riserW, riserD, riserH := 3.40, 1.55, 0.34
	// Raised stage riser platform grounded at y = 0.
	mp.body.addBox(0, riserH*0.5, 0, riserW, riserH, riserD)
	mp.trim.addBox(0, riserH-0.015, riserD*0.502, riserW+0.02, 0.030, 0.020)
	mp.ledMain.addBox(0, riserH*0.35, riserD*0.508, riserW*0.92, 0.026, 0.014)

	// Dual floor-standing subwoofer stacks flanking front-left and front-right.
	mdjbAddSubwoofer(mp, -riserW*0.5-0.40, 0, 0.30, 0.68, 1.12, 0.72)
	mdjbAddSubwoofer(mp, riserW*0.5+0.40, 0, 0.30, 0.68, 1.12, 0.72)

	// Wide angular festival booth centered on the riser.
	boothW, boothD := 2.35, 0.88
	deskY := riserH + 1.00
	boothZ := 0.24
	mp.body.addBeveledPrism(0, riserH, deskY, boothZ, boothW*0.90, boothD*0.86, boothW, boothD)
	// Front illuminated festival LED screen fascia.
	fZ := boothZ + boothD*0.49
	mp.deck.addBox(0, riserH+0.50, fZ, boothW*0.88, 0.80, 0.026)
	mp.ledMain.addBox(0, riserH+0.88, fZ+0.018, boothW*0.86, 0.026, 0.016)
	mp.ledMain.addBox(0, riserH+0.14, fZ+0.018, boothW*0.86, 0.026, 0.016)
	for i := 0; i < 11; i++ {
		bx := -0.90 + float64(i)*0.18
		bh := 0.18 + rng.rangeFloat(0.10, 0.54)
		target := mp.ledMain
		if i%2 == 1 {
			target = mp.ledAcc
		}
		target.addBox(bx, riserH+0.18+bh*0.5, fZ+0.020, 0.11, bh, 0.016)
	}

	// Twin CDJs + 4-channel club mixer on festival booth top.
	mdjbAddCDJDeck(mp, -0.54, deskY, boothZ-0.06, 1.02)
	mdjbAddCDJDeck(mp, 0.54, deskY, boothZ-0.06, 1.02)
	mdjbAddClubMixer(mp, 0, deskY, boothZ-0.06, 4, rng)

	// Rear aluminum lighting truss arch.
	trussZ := -riserD*0.5 + 0.18
	trussH := 2.95
	trussSpan := riserW*0.5 - 0.18
	mdjbAddTrussColumn(mp, -trussSpan, riserH, trussH, trussZ, 0.24, 7)
	mdjbAddTrussColumn(mp, trussSpan, riserH, trussH, trussZ, 0.24, 7)
	mdjbAddTrussBeam(mp, -trussSpan-0.12, trussSpan+0.12, trussH-0.12, trussZ, 0.24, 9)

	// Overhead stage PAR / moving-head light fixtures hanging from top truss beam.
	for i := 0; i < 4; i++ {
		lx := -1.05 + float64(i)*0.70
		mp.body.addCylinderAxis(lx, trussH-0.28, trussZ, lx, trussH-0.42, trussZ+0.12, 0.075, 0.090, 12, true, true)
		if i%2 == 0 {
			mp.ledMain.addCylinderAxis(lx, trussH-0.41, trussZ+0.11, lx, trussH-0.44, trussZ+0.14, 0.078, 0.078, 12, false, true)
		} else {
			mp.ledAcc.addCylinderAxis(lx, trussH-0.41, trussZ+0.11, lx, trussH-0.44, trussZ+0.14, 0.078, 0.078, 12, false, true)
		}
	}

	// Suspended rear LED video wall backdrop inside the truss frame.
	wallW, wallH := riserW*0.76, 1.48
	wallY := riserH + 1.15
	mp.deck.addBox(0, wallY, trussZ+0.04, wallW, wallH, 0.05)
	mp.trim.addBox(0, wallY+wallH*0.5, trussZ+0.04, wallW+0.04, 0.03, 0.06)
	mp.trim.addBox(0, wallY-wallH*0.5, trussZ+0.04, wallW+0.04, 0.03, 0.06)
	for i := 0; i < 12; i++ {
		ex := -wallW*0.44 + float64(i)*(wallW*0.88/11.0)
		eh := 0.24 + rng.rangeFloat(0.15, 0.92)
		target := mp.ledMain
		if i%3 == 1 {
			target = mp.ledAcc
		}
		target.addBox(ex, wallY-wallH*0.45+eh*0.5, trussZ+0.072, 0.12, eh, 0.015)
	}

	if opts.Laptop {
		mdjbAddLaptopStand(mp, -0.92, deskY, boothZ+0.14, 0.22)
		mdjbAddHeadphones(mp, 0.92, deskY, boothZ-0.12)
	}
	if opts.Monitors {
		// Stage booth monitors mounted on the riser wings.
		for _, side := range []float64{-1, 1} {
			mx := side * (boothW*0.5 + 0.26)
			mp.trim.addCylinderY(mx, riserH, riserH+0.88, boothZ-0.02, 0.024, 0.020, 10, true, true)
			yaw := -side * 0.42
			mp.deck.addRotatedBox(mx, riserH+1.08, boothZ-0.02, 0.28, 0.40, 0.26, 0, yaw, 0)
			fwdX := -math.Sin(yaw)
			fwdZ := -math.Cos(yaw)
			mp.speaker.addCylinderAxis(mx+fwdX*0.12, riserH+1.04, boothZ-0.02+fwdZ*0.12, mx+fwdX*0.15, riserH+1.04, boothZ-0.02+fwdZ*0.15, 0.095, 0.072, 16, true, true)
			mp.ledMain.addRotatedBox(mx+fwdX*0.135, riserH+1.23, boothZ-0.02+fwdZ*0.135, 0.04, 0.008, 0.008, 0, yaw, 0)
		}
	}
}

// mdjbBuildLounge builds a warm walnut-and-brass upscale cocktail-bar vinyl listening booth with rotary mixer.
func mdjbBuildLounge(mp *mdjbParts, opts mdjbOptions, rng *mdjbRNG) {
	w, d, deskH := 1.94, 0.78, 1.00

	// Recessed brass toe-kick base + warm cove light strip.
	mp.trim.addBox(0, 0.045, 0, w*0.92, 0.09, d*0.88)
	mp.ledMain.addBox(0, 0.095, d*0.445, w*0.90, 0.016, 0.014)

	// Solid walnut cabinet core + fluted vertical wooden front slats.
	mp.body.addBox(0, (0.09+deskH)*0.5, -0.02, w*0.96, deskH-0.09, d*0.92)
	slatCount := 24
	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		sx := -w*0.46 + t*(w*0.92)
		mp.body.addBox(sx, (0.11+deskH-0.03)*0.5, d*0.465, 0.036, deskH-0.14, 0.032)
	}
	// Brushed brass horizontal inlay rails & thick beveled walnut tabletop.
	mp.trim.addBox(0, 0.12, d*0.482, w*0.96, 0.022, 0.018)
	mp.trim.addBox(0, deskH-0.03, d*0.482, w*0.96, 0.024, 0.020)
	mp.body.addBox(0, deskH-0.015, 0, w*1.02, 0.032, d*1.02)

	// Side vinyl record storage shelves with neatly stacked LP spines.
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 6; k++ {
			rz := -0.22 + float64(k)*0.075
			mp.controls.addBox(side*(w*0.485), 0.34, rz, 0.022, 0.30, 0.014)
		}
	}

	// Twin audiophile vinyl turntables + glowing boutique rotary mixer.
	mdjbAddVinylTurntable(mp, -0.50, deskH, -0.02, false, rng)
	mdjbAddVinylTurntable(mp, 0.50, deskH, -0.02, true, rng)
	mdjbAddRotaryMixer(mp, 0, deskH, -0.02, rng)

	if opts.Laptop {
		mdjbAddLaptopStand(mp, -0.78, deskH, 0.14, 0.25)
		mdjbAddHeadphones(mp, 0.78, deskH, -0.14)
	}
	if opts.Monitors {
		mdjbAddMonitorSpeakers(mp, w*0.5+0.26, 1.16, 0.04, true)
	}
}

// mdjbBuildPortable builds a compact folding mobile event DJ table with scrim facade and laptop controller.
func mdjbBuildPortable(mp *mdjbParts, opts mdjbOptions, rng *mdjbRNG) {
	w, d, deskH := 1.48, 0.68, 0.96

	// Folding aluminum tubular frame (4 legs + top/bottom perimeter rails).
	for _, sx := range []float64{-w * 0.48, w * 0.48} {
		for _, sz := range []float64{-d * 0.46, d * 0.46} {
			mp.trim.addCylinderY(sx, 0, deskH, sz, 0.016, 0.016, 8, true, true)
		}
		mp.trim.addBox(sx, 0.06, 0, 0.020, 0.020, d*0.92)
		mp.trim.addBox(sx, deskH-0.02, 0, 0.020, 0.020, d*0.92)
	}
	mp.trim.addBox(0, 0.06, d*0.46, w*0.96, 0.020, 0.020)
	mp.trim.addBox(0, deskH-0.02, d*0.46, w*0.96, 0.020, 0.020)

	// Hinged front & side scrim facade panels rising slightly above tabletop.
	scrimH := deskH + 0.18
	mp.body.addBox(0, scrimH*0.5+0.02, d*0.47, w*0.96, scrimH-0.04, 0.022)
	for _, side := range []float64{-1, 1} {
		mp.body.addBox(side*w*0.485, scrimH*0.5+0.02, 0.02, 0.022, scrimH-0.04, d*0.90)
	}
	// Internal LED uplighting bars glowing along the scrim panels.
	mp.ledMain.addBox(-w*0.24, scrimH*0.48, d*0.486, w*0.40, scrimH*0.76, 0.010)
	mp.ledAcc.addBox(w*0.24, scrimH*0.48, d*0.486, w*0.40, scrimH*0.76, 0.010)

	// Compact tabletop + all-in-one 2-deck DJ controller.
	mp.deck.addBox(0, deskH-0.012, 0, w*0.94, 0.024, d*0.90)
	ctrlW, ctrlD, ctrlH := 0.78, 0.38, 0.052
	mp.body.addBox(0, deskH+ctrlH*0.5, -0.02, ctrlW, ctrlH, ctrlD)
	topY := deskH + ctrlH
	for _, side := range []float64{-1, 1} {
		jx := side * 0.24
		mp.deck.addCylinderY(jx, topY, topY+0.018, -0.02, 0.088, 0.084, 20, false, true)
		mp.ledMain.addRingY(jx, topY+0.003, topY+0.020, -0.02, 0.068, 0.077, 20)
		// 4 RGB performance pads beneath each jog wheel.
		for p := 0; p < 4; p++ {
			px := jx - 0.06 + float64(p)*0.040
			target := mp.ledAcc
			if p%2 == 0 {
				target = mp.ledMain
			}
			target.addBox(px, topY+0.005, -0.155, 0.026, 0.008, 0.026)
		}
	}
	// Center 2-channel controller mixer faders + knobs.
	for _, fx := range []float64{-0.036, 0.036} {
		mp.controls.addBox(fx, topY+0.012, -0.06+rng.rangeFloat(-0.02, 0.02), 0.018, 0.016, 0.014)
		for k := 0; k < 3; k++ {
			mp.controls.addCylinderY(fx, topY, topY+0.015, 0.02+float64(k)*0.040, 0.010, 0.009, 10, false, true)
		}
	}
	mp.controls.addBox(0, topY+0.012, -0.145, 0.016, 0.016, 0.020)

	if opts.Laptop {
		mdjbAddLaptopStand(mp, 0, deskH, 0.22, 0)
		mdjbAddHeadphones(mp, 0.54, deskH, -0.04)
	}
	if opts.Monitors {
		mdjbAddMonitorSpeakers(mp, w*0.5+0.26, 1.22, 0.02, false)
	}
}

// mdjbBuildCyber builds an angular futuristic holographic nightclub DJ deck with floating neon EQ bars.
func mdjbBuildCyber(mp *mdjbParts, opts mdjbOptions, rng *mdjbRNG) {
	w, d, deskH := 2.30, 0.96, 1.04

	// Sculpted swept obsidian pedestal grounded at y = 0 with neon floor halo.
	mp.body.addBeveledPrism(0, 0, 0.14, 0, 1.55, 0.78, 1.15, 0.62)
	mp.ledMain.addBox(0, 0.020, 0.40, 1.48, 0.024, 0.022)
	mp.body.addBeveledPrism(0, 0.14, 0.92, 0.02, 1.08, 0.56, 1.85, 0.84)

	// Swept angular side wings with chrome edge blades & neon conduits.
	for _, side := range []float64{-1, 1} {
		mp.body.addRotatedBox(side*0.92, 0.68, 0.04, 0.54, 0.72, 0.76, 0, side*0.18, -side*0.24)
		mp.trim.addRotatedBox(side*1.12, 0.72, 0.34, 0.04, 0.78, 0.08, 0, side*0.18, -side*0.24)
		mp.ledAcc.addRotatedBox(side*1.04, 0.70, 0.40, 0.028, 0.74, 0.026, 0, side*0.18, -side*0.24)
	}

	// Suspended glossy dark synth deck bridge.
	mp.deck.addBox(0, deskH-0.025, 0, w, 0.052, d*0.86)
	mp.ledMain.addBox(0, deskH-0.025, d*0.438, w*0.96, 0.020, 0.018)

	// Twin holographic circular synth platter rings + central touch-fader console.
	for _, side := range []float64{-1, 1} {
		px := side * 0.56
		mp.deck.addCylinderY(px, deskH, deskH+0.014, -0.04, 0.16, 0.15, 24, false, true)
		mp.ledMain.addRingY(px, deskH+0.014, deskH+0.028, -0.04, 0.132, 0.152, 24)
		mp.ledAcc.addRingY(px, deskH+0.020, deskH+0.032, -0.04, 0.072, 0.088, 20)
		mp.trim.addCylinderY(px, deskH+0.014, deskH+0.036, -0.04, 0.032, 0.024, 14, false, true)
	}
	mdjbAddClubMixer(mp, 0, deskH, -0.04, 4, rng)

	// Floating holographic neon equalizer bars arrayed across the front upper arc.
	eqCount := 13
	for i := 0; i < eqCount; i++ {
		t := float64(i)/float64(eqCount-1)*2.0 - 1.0
		ex := t * 0.94
		ez := d*0.44 + (1.0-t*t)*0.12
		eh := 0.16 + (1.0-math.Abs(t)*0.55)*rng.rangeFloat(0.16, 0.40)
		ey := deskH + 0.16 + eh*0.5
		target := mp.ledMain
		if i%2 == 1 {
			target = mp.ledAcc
		}
		target.addBox(ex, ey, ez, 0.048, eh, 0.018)
	}
	// Dual angled holographic side HUD panels.
	for _, side := range []float64{-1, 1} {
		mp.ledAcc.addRotatedBox(side*0.98, deskH+0.26, 0.18, 0.34, 0.22, 0.012, -0.15, side*0.36, 0)
		mp.trim.addCylinderAxis(side*0.96, deskH, 0.18, side*0.98, deskH+0.15, 0.18, 0.010, 0.008, 8, true, true)
	}

	if opts.Laptop {
		mdjbAddLaptopStand(mp, -0.84, deskH, -0.10, 0.30)
		mdjbAddHeadphones(mp, 0.84, deskH, -0.16)
	}
	if opts.Monitors {
		mdjbAddMonitorSpeakers(mp, w*0.5+0.28, 1.28, 0.04, false)
	}
}

// -----------------------------------------------------------------------------
// Material Palette & Scene Assembly
// -----------------------------------------------------------------------------

type mdjbPalette struct {
	bodyColor     [3]float64
	bodyRough     float64
	trimColor     [3]float64
	trimRough     float64
	ledMainColor  [3]float64
	ledAccColor   [3]float64
	deckColor     [3]float64
	controlsColor [3]float64
	speakerColor  [3]float64
}

func mdjbSelectPalette(preset, color string) mdjbPalette {
	p := mdjbPalette{
		bodyColor:     [3]float64{0.09, 0.09, 0.11},
		bodyRough:     0.62,
		trimColor:     [3]float64{0.76, 0.79, 0.82},
		trimRough:     0.26,
		ledMainColor:  [3]float64{0.08, 0.88, 1.00},
		ledAccColor:   [3]float64{1.00, 0.14, 0.65},
		deckColor:     [3]float64{0.05, 0.05, 0.06},
		controlsColor: [3]float64{0.82, 0.82, 0.84},
		speakerColor:  [3]float64{0.14, 0.14, 0.16},
	}

	switch color {
	case "cyan":
		p.ledMainColor = [3]float64{0.05, 0.92, 1.00}
		p.ledAccColor = [3]float64{0.16, 0.44, 1.00}
		p.bodyColor = [3]float64{0.08, 0.10, 0.13}
	case "magenta":
		p.ledMainColor = [3]float64{1.00, 0.12, 0.62}
		p.ledAccColor = [3]float64{0.62, 0.18, 1.00}
		p.bodyColor = [3]float64{0.10, 0.08, 0.12}
	case "amber":
		p.ledMainColor = [3]float64{1.00, 0.62, 0.08}
		p.ledAccColor = [3]float64{1.00, 0.28, 0.08}
		p.bodyColor = [3]float64{0.12, 0.10, 0.09}
		p.trimColor = [3]float64{0.82, 0.66, 0.34}
	case "wood":
		p.bodyColor = [3]float64{0.32, 0.18, 0.09}
		p.bodyRough = 0.56
		p.trimColor = [3]float64{0.82, 0.66, 0.32}
		p.trimRough = 0.28
		p.ledMainColor = [3]float64{1.00, 0.78, 0.42}
		p.ledAccColor = [3]float64{0.95, 0.52, 0.16}
		p.controlsColor = [3]float64{0.84, 0.68, 0.34}
	}

	// Preset-specific material character.
	switch preset {
	case "lounge":
		if color != "wood" {
			p.bodyColor = [3]float64{0.30, 0.17, 0.09}
			p.bodyRough = 0.54
			p.trimColor = [3]float64{0.82, 0.65, 0.30}
		}
	case "portable":
		p.bodyRough = 0.82
		if color == "neon" {
			p.bodyColor = [3]float64{0.16, 0.16, 0.19}
		}
	case "vinyl":
		p.controlsColor = [3]float64{0.84, 0.26, 0.18}
	case "cyber":
		p.bodyColor = [3]float64{0.06, 0.07, 0.10}
		p.bodyRough = 0.38
	}

	return p
}

func mdjbCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mdjbBuildScene(opts mdjbOptions) (*scenemodel.Built, mdjbReport, error) {
	rng := mdjbNewRNG(opts.Seed)
	mp := mdjbNewParts()

	switch opts.Preset {
	case "club":
		mdjbBuildClub(mp, opts, rng)
	case "vinyl":
		mdjbBuildVinyl(mp, opts, rng)
	case "festival":
		mdjbBuildFestival(mp, opts, rng)
	case "lounge":
		mdjbBuildLounge(mp, opts, rng)
	case "portable":
		mdjbBuildPortable(mp, opts, rng)
	case "cyber":
		mdjbBuildCyber(mp, opts, rng)
	default:
		return nil, mdjbReport{}, fmt.Errorf("gen mesh djbooth: unsupported style %q", opts.Preset)
	}

	allSubs := []*mdjbSubmesh{mp.body, mp.trim, mp.ledMain, mp.ledAcc, mp.deck, mp.controls, mp.speaker}

	// Ground cleanly at y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	s := float32(opts.Scale)
	shiftY := float32(minY)
	for _, sm := range allSubs {
		for i := range sm.positions {
			sm.positions[i].X *= s
			sm.positions[i].Y = (sm.positions[i].Y - shiftY) * s
			sm.positions[i].Z *= s
		}
	}

	pal := mdjbSelectPalette(opts.Preset, opts.Color)
	ledEmissiveMain := float32(0.0)
	ledEmissiveAcc := float32(0.0)
	ledDimFactor := float32(0.28)
	if opts.Lit {
		ledEmissiveMain = 2.2
		ledEmissiveAcc = 1.9
		ledDimFactor = 1.0
	}

	bodyMat := scenemodel.Material{
		Name: "booth_body",
		BaseColor: math3d.Vec4{
			X: float32(pal.bodyColor[0]),
			Y: float32(pal.bodyColor[1]),
			Z: float32(pal.bodyColor[2]),
			W: 1.0,
		},
		Roughness: float32(pal.bodyRough),
		Metallic:  0.08,
	}
	trimMat := scenemodel.Material{
		Name: "aluminum_trim",
		BaseColor: math3d.Vec4{
			X: float32(pal.trimColor[0]),
			Y: float32(pal.trimColor[1]),
			Z: float32(pal.trimColor[2]),
			W: 1.0,
		},
		Roughness: float32(pal.trimRough),
		Metallic:  0.88,
	}
	ledMainMat := scenemodel.Material{
		Name: "led_primary",
		BaseColor: math3d.Vec4{
			X: float32(pal.ledMainColor[0]) * ledDimFactor,
			Y: float32(pal.ledMainColor[1]) * ledDimFactor,
			Z: float32(pal.ledMainColor[2]) * ledDimFactor,
			W: 1.0,
		},
		Roughness: 0.18,
		Metallic:  0.0,
		Emissive: math3d.Vec3{
			X: float32(pal.ledMainColor[0]) * ledEmissiveMain,
			Y: float32(pal.ledMainColor[1]) * ledEmissiveMain,
			Z: float32(pal.ledMainColor[2]) * ledEmissiveMain,
		},
	}
	ledAccMat := scenemodel.Material{
		Name: "led_accent",
		BaseColor: math3d.Vec4{
			X: float32(pal.ledAccColor[0]) * ledDimFactor,
			Y: float32(pal.ledAccColor[1]) * ledDimFactor,
			Z: float32(pal.ledAccColor[2]) * ledDimFactor,
			W: 1.0,
		},
		Roughness: 0.20,
		Metallic:  0.0,
		Emissive: math3d.Vec3{
			X: float32(pal.ledAccColor[0]) * ledEmissiveAcc,
			Y: float32(pal.ledAccColor[1]) * ledEmissiveAcc,
			Z: float32(pal.ledAccColor[2]) * ledEmissiveAcc,
		},
	}
	deckMat := scenemodel.Material{
		Name: "deck_surface",
		BaseColor: math3d.Vec4{
			X: float32(pal.deckColor[0]),
			Y: float32(pal.deckColor[1]),
			Z: float32(pal.deckColor[2]),
			W: 1.0,
		},
		Roughness:          0.18,
		Metallic:           0.12,
		Clearcoat:          0.65,
		ClearcoatRoughness: 0.12,
	}
	controlsMat := scenemodel.Material{
		Name: "controls_tactile",
		BaseColor: math3d.Vec4{
			X: float32(pal.controlsColor[0]),
			Y: float32(pal.controlsColor[1]),
			Z: float32(pal.controlsColor[2]),
			W: 1.0,
		},
		Roughness: 0.44,
		Metallic:  0.22,
	}
	speakerMat := scenemodel.Material{
		Name: "speaker_cone",
		BaseColor: math3d.Vec4{
			X: float32(pal.speakerColor[0]),
			Y: float32(pal.speakerColor[1]),
			Z: float32(pal.speakerColor[2]),
			W: 1.0,
		},
		Roughness: 0.72,
		Metallic:  0.06,
	}

	entries := []struct {
		sm  *mdjbSubmesh
		mat scenemodel.Material
	}{
		{mp.body, bodyMat},
		{mp.trim, trimMat},
		{mp.ledMain, ledMainMat},
		{mp.ledAcc, ledAccMat},
		{mp.deck, deckMat},
		{mp.controls, controlsMat},
		{mp.speaker, speakerMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   e.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "djbooth_" + opts.Preset
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdjbReport{}, fmt.Errorf("gen mesh djbooth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mdjbReport{
		Preset:    opts.Preset,
		Color:     opts.Color,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Monitors:  opts.Monitors,
		Laptop:    opts.Laptop,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdjbCleanVec3(bMin),
		BoundsMax: mdjbCleanVec3(bMax),
	}
	return built, rep, nil
}
