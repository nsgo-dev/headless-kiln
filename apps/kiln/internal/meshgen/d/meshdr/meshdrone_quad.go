package meshdr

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdrnqStyleCinema = "cinema"
	mdrnqStyleRecon  = "recon"
	mdrnqStyleCargo  = "cargo"

	mdrnqDefaultStyle = mdrnqStyleCinema
	mdrnqDefaultSeed  = int64(1)

	mdrnqMinWidth  = 0.15
	mdrnqMaxWidth  = 5.0
	mdrnqMinDepth  = 0.15
	mdrnqMaxDepth  = 5.0
	mdrnqMinHeight = 0.10
	mdrnqMaxHeight = 3.0
	mdrnqEps       = 1e-12
)

type mdrnqOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Spin   float64
	Lit    bool
	Seed   int64
}

type mdrnqReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Spin        float64        `json:"spin"`
	Lit         bool           `json:"lit"`
	Rotors      int            `json:"rotors"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mdrnqResult struct {
	clikit.Result
	mdrnqReport
}

// mdrnqStyles are the -style values of gen mesh drone that build the cinema heavy-lift quadcopter, tactical recon quadcopter and parcel delivery hexacopter kiln gen mesh dronequad made before it was merged into drone.
var mdrnqStyles = []string{mdrnqStyleCinema, mdrnqStyleRecon, mdrnqStyleCargo}

// mdrnqOnly are the flags that only those styles read.
var mdrnqOnly = []string{"width", "depth", "height"}

// mdrnqFlags are those styles' own flags.
type mdrnqFlags struct {
	width, depth, height float64
}

func (f *mdrnqFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style cinema, recon or cargo, target width in `meters` (0 uses the style's own; range [0.15, 5.0])")
	fs.Float64Var(&f.depth, "depth", 0, "with -style cinema, recon or cargo, target depth in `meters` (0 uses the style's own; range [0.15, 5.0])")
	fs.Float64Var(&f.height, "height", 0, "with -style cinema, recon or cargo, target height in `meters` (0 uses the style's own; range [0.10, 3.0])")
}

// mdrnqArgs are the drone flags those styles read besides their own.
type mdrnqArgs struct {
	style  string
	spin   float64
	lit    bool
	seed   int64
	out    string
	asJSON bool
	flags  mdrnqFlags
}

// mdrnqRun builds -style cinema, recon or cargo, whose defaults for the flags it shares with drone (no rotor turn, -lit and seed 1) are drone's own.
func mdrnqRun(a *clikit.IO, set map[string]bool, v mdrnqArgs) error {
	for _, name := range []string{"span", "hull-color", "trim-color", "glow-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	opts := mdrnqOptions{
		Style:  v.style,
		Width:  v.flags.width,
		Depth:  v.flags.depth,
		Height: v.flags.height,
		Spin:   v.spin,
		Lit:    v.lit,
		Seed:   v.seed,
	}
	norm, err := mdrnqNormalizeOptions(opts)
	if err != nil {
		return clikit.Usagef("%v", err)
	}

	rep, err := mdrnqWriteGLB(v.out, norm)
	if err != nil {
		return err
	}

	doc := mdrnqResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdrone"},
		mdrnqReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, rotors=%d, %.2fx%.2fx%.2fm, rotor-angle=%.1fdeg, glow=%t, seed=%d, %d verts, %d tris, mats=%d)\n",
			rep.Output, rep.Style, rep.Rotors, rep.Width, rep.Depth, rep.Height, rep.Spin, rep.Lit, rep.Seed,
			rep.Vertices, rep.Triangles, len(rep.Materials))
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mdrnqNormalizeOptions(opts mdrnqOptions) (mdrnqOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdrnqDefaultStyle
	}
	switch style {
	case mdrnqStyleCinema, mdrnqStyleRecon, mdrnqStyleCargo:
	default:
		return mdrnqOptions{}, fmt.Errorf("-style must be cinema, recon, or cargo, got %q", opts.Style)
	}

	if err := mdrnqCheckDim("width", opts.Width, mdrnqMinWidth, mdrnqMaxWidth); err != nil {
		return mdrnqOptions{}, err
	}
	if err := mdrnqCheckDim("depth", opts.Depth, mdrnqMinDepth, mdrnqMaxDepth); err != nil {
		return mdrnqOptions{}, err
	}
	if err := mdrnqCheckDim("height", opts.Height, mdrnqMinHeight, mdrnqMaxHeight); err != nil {
		return mdrnqOptions{}, err
	}
	if math.IsNaN(opts.Spin) || math.IsInf(opts.Spin, 0) {
		return mdrnqOptions{}, fmt.Errorf("-rotor-angle must be finite, got %v", opts.Spin)
	}

	return mdrnqOptions{
		Style:  style,
		Width:  opts.Width,
		Depth:  opts.Depth,
		Height: opts.Height,
		Spin:   opts.Spin,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}, nil
}

func mdrnqCheckDim(name string, v, minV, maxV float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < minV || v > maxV {
		return fmt.Errorf("-%s must be 0 or in [%g, %g], got %v", name, minV, maxV, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mdrnqRNG struct {
	state uint64
}

func mdrnqNewRNG(seed int64) *mdrnqRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdrnqRNG{state: s}
}

func (r *mdrnqRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrnqRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mdrnqRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Geometry Accumulator & Vector Helpers
// -----------------------------------------------------------------------------

type mdrnqMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mdrnqMatSpec struct {
	name      string
	color     math3d.Vec4
	metallic  float32
	roughness float32
	clearcoat float32
	ior       float32
	emissive  math3d.Vec3
	mesh      *mdrnqMesh
}

func mdrnqV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdrnqV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mdrnqNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < mdrnqEps {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mdrnqCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mdrnqUnit(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < mdrnqEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mdrnqSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdrnqAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mdrnqScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func (m *mdrnqMesh) addVert(p, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p)
	m.nrm = append(m.nrm, n)
	m.uv = append(m.uv, mdrnqV2(u, v))
	return id
}

func (m *mdrnqMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

func (m *mdrnqMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (m *mdrnqMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox adds a box centered at c with orthonormal basis (ux, uy, uz) and extents (sx, sy, sz).
func (m *mdrnqMesh) addOrientedBox(c, ux, uy, uz [3]float64, sx, sy, sz float64) {
	ux = mdrnqUnit(ux)
	uy = mdrnqUnit(uy)
	uz = mdrnqUnit(uz)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	pt := func(lx, ly, lz float64) math3d.Vec3 {
		return mdrnqV3(
			c[0]+ux[0]*lx+uy[0]*ly+uz[0]*lz,
			c[1]+ux[1]*lx+uy[1]*ly+uz[1]*lz,
			c[2]+ux[2]*lx+uy[2]*ly+uz[2]*lz,
		)
	}

	type face struct {
		n    [3]float64
		p    [4][3]float64
		u, v float64
	}
	faces := []face{
		{uz, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, sx, sy},
		{mdrnqScale(uz, -1), [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, sx, sy},
		{ux, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, sz, sy},
		{mdrnqScale(ux, -1), [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, sz, sy},
		{uy, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, sx, sz},
		{mdrnqScale(uy, -1), [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, sx, sz},
	}

	for _, f := range faces {
		n := mdrnqNorm3(f.n[0], f.n[1], f.n[2])
		v0 := m.addVert(pt(f.p[0][0], f.p[0][1], f.p[0][2]), n, 0, 0)
		v1 := m.addVert(pt(f.p[1][0], f.p[1][1], f.p[1][2]), n, f.u, 0)
		v2 := m.addVert(pt(f.p[2][0], f.p[2][1], f.p[2][2]), n, f.u, f.v)
		v3 := m.addVert(pt(f.p[3][0], f.p[3][1], f.p[3][2]), n, 0, f.v)
		m.addQuad(v0, v1, v2, v3)
	}
}

// addCylinder adds a tapered cylinder/frustum between p0 and p1 with radii r0 and r1.
func (m *mdrnqMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mdrnqSub(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < mdrnqEps {
		return
	}
	dir := mdrnqScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mdrnqUnit(mdrnqCross(ref, dir))
	v := mdrnqUnit(mdrnqCross(dir, u))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := [3]float64{
			u[0]*ca + v[0]*sa,
			u[1]*ca + v[1]*sa,
			u[2]*ca + v[2]*sa,
		}
		n := mdrnqNorm3(
			radDir[0]+dir[0]*slope,
			radDir[1]+dir[1]*slope,
			radDir[2]+dir[2]*slope,
		)
		pos0 := mdrnqV3(p0[0]+radDir[0]*r0, p0[1]+radDir[1]*r0, p0[2]+radDir[2]*r0)
		pos1 := mdrnqV3(p1[0]+radDir[0]*r1, p1[1]+radDir[1]*r1, p1[2]+radDir[2]*r1)
		ring0[i] = m.addVert(pos0, n, t, 0)
		ring1[i] = m.addVert(pos1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > mdrnqEps {
		n0 := mdrnqNorm3(-dir[0], -dir[1], -dir[2])
		c0 := m.addVert(mdrnqV3(p0[0], p0[1], p0[2]), n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
			capVerts[i] = m.addVert(
				mdrnqV3(p0[0]+radDir[0]*r0, p0[1]+radDir[1]*r0, p0[2]+radDir[2]*r0),
				n0, 0.5+0.5*ca, 0.5+0.5*sa,
			)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capVerts[(i+1)%segs], capVerts[i])
		}
	}

	if cap1 && r1 > mdrnqEps {
		n1 := mdrnqNorm3(dir[0], dir[1], dir[2])
		c1 := m.addVert(mdrnqV3(p1[0], p1[1], p1[2]), n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
			capVerts[i] = m.addVert(
				mdrnqV3(p1[0]+radDir[0]*r1, p1[1]+radDir[1]*r1, p1[2]+radDir[2]*r1),
				n1, 0.5+0.5*ca, 0.5+0.5*sa,
			)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

// addTorusRing adds a horizontal torus ring in the XZ plane centered at (cx, cy, cz).
func (m *mdrnqMesh) addTorusRing(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			n := mdrnqNorm3(cp*ct, sp, cp*st)
			grid[i][j] = m.addVert(mdrnqV3(px, py, pz), n, u*4, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// addEllipsoid adds a full ellipsoid or upper dome centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mdrnqMesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, segs, rings int, upperOnly bool) {
	if segs < 8 {
		segs = 8
	}
	if rings < 4 {
		rings = 4
	}
	phiMin := -math.Pi * 0.5
	if upperOnly {
		phiMin = 0
	}
	phiMax := math.Pi * 0.5
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		vf := float64(r) / float64(rings)
		phi := phiMin + (phiMax-phiMin)*vf
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uf := float64(s) / float64(segs)
			theta := uf * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := cp * ct / math.Max(rx, mdrnqEps)
			ny := sp / math.Max(ry, mdrnqEps)
			nz := cp * st / math.Max(rz, mdrnqEps)
			grid[r][s] = m.addVert(mdrnqV3(px, py, pz), mdrnqNorm3(nx, ny, nz), uf, vf)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			m.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
	if upperOnly {
		// Close the bottom face of the dome.
		nDown := mdrnqNorm3(0, -1, 0)
		c := m.addVert(mdrnqV3(cx, cy, cz), nDown, 0.5, 0.5)
		rim := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			theta := float64(s) / float64(segs) * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rim[s] = m.addVert(mdrnqV3(cx+rx*ct, cy, cz+rz*st), nDown, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			m.addTri(c, rim[s], rim[(s+1)%segs])
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Multirotor Subassemblies
// -----------------------------------------------------------------------------

type mdrnqPalette struct {
	carbon  *mdrnqMesh
	canopy  *mdrnqMesh
	copper  *mdrnqMesh
	alum    *mdrnqMesh
	glass   *mdrnqMesh
	parcel  *mdrnqMesh
	ledRed  *mdrnqMesh
	ledGrn  *mdrnqMesh
	ledBcn  *mdrnqMesh
	specs   []mdrnqMatSpec
	numRots int
}

func mdrnqNewPalette(cfg mdrnqOptions) *mdrnqPalette {
	var canopyColor math3d.Vec4
	var canopyRough float32
	var canopyCoat float32
	var bcnColor math3d.Vec4
	var bcnEmissive math3d.Vec3

	switch cfg.Style {
	case mdrnqStyleRecon:
		canopyColor = math3d.Vec4{X: 0.23, Y: 0.27, Z: 0.30, W: 1.0}
		canopyRough = 0.62
		canopyCoat = 0.0
		bcnColor = math3d.Vec4{X: 0.18, Y: 0.78, Z: 0.98, W: 1.0}
		bcnEmissive = math3d.Vec3{X: 0.22, Y: 1.45, Z: 2.10}
	case mdrnqStyleCargo:
		canopyColor = math3d.Vec4{X: 0.92, Y: 0.35, Z: 0.08, W: 1.0}
		canopyRough = 0.32
		canopyCoat = 0.25
		bcnColor = math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.16, W: 1.0}
		bcnEmissive = math3d.Vec3{X: 2.20, Y: 1.50, Z: 0.20}
	default: // cinema
		canopyColor = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.92, W: 1.0}
		canopyRough = 0.28
		canopyCoat = 0.35
		bcnColor = math3d.Vec4{X: 0.98, Y: 0.86, Z: 0.28, W: 1.0}
		bcnEmissive = math3d.Vec3{X: 2.00, Y: 1.65, Z: 0.35}
	}

	var redEmissive, grnEmissive math3d.Vec3
	if cfg.Lit {
		redEmissive = math3d.Vec3{X: 2.20, Y: 0.18, Z: 0.12}
		grnEmissive = math3d.Vec3{X: 0.16, Y: 2.10, Z: 0.36}
	} else {
		bcnEmissive = math3d.Vec3{}
	}

	p := &mdrnqPalette{
		carbon: &mdrnqMesh{},
		canopy: &mdrnqMesh{},
		copper: &mdrnqMesh{},
		alum:   &mdrnqMesh{},
		glass:  &mdrnqMesh{},
		parcel: &mdrnqMesh{},
		ledRed: &mdrnqMesh{},
		ledGrn: &mdrnqMesh{},
		ledBcn: &mdrnqMesh{},
	}

	p.specs = []mdrnqMatSpec{
		{
			name:      "carbon_matte",
			color:     math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
			metallic:  0.15,
			roughness: 0.42,
			mesh:      p.carbon,
		},
		{
			name:      "canopy_shell",
			color:     canopyColor,
			metallic:  0.08,
			roughness: canopyRough,
			clearcoat: canopyCoat,
			mesh:      p.canopy,
		},
		{
			name:      "motor_copper",
			color:     math3d.Vec4{X: 0.78, Y: 0.48, Z: 0.20, W: 1.0},
			metallic:  0.88,
			roughness: 0.26,
			mesh:      p.copper,
		},
		{
			name:      "aluminum_machined",
			color:     math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0},
			metallic:  0.86,
			roughness: 0.28,
			mesh:      p.alum,
		},
		{
			name:      "lens_glass",
			color:     math3d.Vec4{X: 0.06, Y: 0.10, Z: 0.16, W: 1.0},
			metallic:  0.20,
			roughness: 0.08,
			clearcoat: 0.90,
			ior:       1.52,
			mesh:      p.glass,
		},
		{
			name:      "cargo_parcel",
			color:     math3d.Vec4{X: 0.68, Y: 0.54, Z: 0.36, W: 1.0},
			metallic:  0.02,
			roughness: 0.78,
			mesh:      p.parcel,
		},
		{
			name:      "led_nav_red",
			color:     math3d.Vec4{X: 0.94, Y: 0.14, Z: 0.10, W: 1.0},
			metallic:  0.05,
			roughness: 0.20,
			emissive:  redEmissive,
			mesh:      p.ledRed,
		},
		{
			name:      "led_nav_green",
			color:     math3d.Vec4{X: 0.12, Y: 0.92, Z: 0.26, W: 1.0},
			metallic:  0.05,
			roughness: 0.20,
			emissive:  grnEmissive,
			mesh:      p.ledGrn,
		},
		{
			name:      "led_beacon",
			color:     bcnColor,
			metallic:  0.05,
			roughness: 0.18,
			emissive:  bcnEmissive,
			mesh:      p.ledBcn,
		},
	}
	return p
}

// mdrnqAddMotorAndRotor builds a brushless motor can, mount plate, and pitched airfoil propeller.
func mdrnqAddMotorAndRotor(
	p *mdrnqPalette,
	cx, cy, cz float64,
	motorR, motorH float64,
	propR float64,
	blades int,
	phaseRad float64,
	cw bool,
) {
	// Aluminum motor mount baseplate.
	p.alum.addCylinder(
		[3]float64{cx, cy - 0.008, cz},
		[3]float64{cx, cy + 0.004, cz},
		motorR*1.12, motorR*1.08, 16, true, true,
	)
	// Brushless motor copper stator core and ribbed outer bell.
	p.copper.addCylinder(
		[3]float64{cx, cy + 0.004, cz},
		[3]float64{cx, cy + motorH*0.55, cz},
		motorR*0.92, motorR*0.96, 18, true, true,
	)
	p.carbon.addCylinder(
		[3]float64{cx, cy + motorH*0.52, cz},
		[3]float64{cx, cy + motorH, cz},
		motorR, motorR*0.94, 18, true, true,
	)
	// Propeller hub and anodized spinner cone.
	hubY := cy + motorH + 0.004
	p.alum.addCylinder(
		[3]float64{cx, cy + motorH, cz},
		[3]float64{cx, hubY + 0.010, cz},
		motorR*0.42, motorR*0.36, 12, true, true,
	)
	p.alum.addCylinder(
		[3]float64{cx, hubY + 0.010, cz},
		[3]float64{cx, hubY + 0.022, cz},
		motorR*0.32, 0.002, 12, false, true,
	)

	pitchSign := 1.0
	if cw {
		pitchSign = -1.0
	}
	chord := propR * 0.145
	bladeThick := math.Max(0.0025, propR*0.015)

	for b := 0; b < blades; b++ {
		ang := phaseRad + float64(b)*2*math.Pi/float64(blades)
		radDir := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		tanDir := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
		upDir := [3]float64{0, 1, 0}

		// Two-segment tapered airfoil blade for realistic paddle profile.
		innerLen := propR * 0.44
		outerLen := propR * 0.50
		rootR := motorR * 0.34

		pitch1 := 0.24 * pitchSign
		uy1 := mdrnqUnit(mdrnqAdd(mdrnqScale(upDir, math.Cos(pitch1)), mdrnqScale(tanDir, math.Sin(pitch1))))
		uz1 := mdrnqUnit(mdrnqCross(radDir, uy1))
		c1 := [3]float64{
			cx + radDir[0]*(rootR+innerLen*0.5),
			hubY + 0.005,
			cz + radDir[2]*(rootR+innerLen*0.5),
		}
		p.carbon.addOrientedBox(c1, radDir, uy1, uz1, innerLen, bladeThick, chord)

		pitch2 := 0.14 * pitchSign
		uy2 := mdrnqUnit(mdrnqAdd(mdrnqScale(upDir, math.Cos(pitch2)), mdrnqScale(tanDir, math.Sin(pitch2))))
		uz2 := mdrnqUnit(mdrnqCross(radDir, uy2))
		c2 := [3]float64{
			cx + radDir[0]*(rootR+innerLen+outerLen*0.48),
			hubY + 0.006,
			cz + radDir[2]*(rootR+innerLen+outerLen*0.48),
		}
		p.carbon.addOrientedBox(c2, radDir, uy2, uz2, outerLen, bladeThick*0.75, chord*0.76)
	}
}

// mdrnqAddNavLED adds an under-arm LED pod; red for port (x < 0), green for starboard (x >= 0).
func mdrnqAddNavLED(p *mdrnqPalette, x, y, z, r float64) {
	p.carbon.addCylinder([3]float64{x, y + r*0.4, z}, [3]float64{x, y - r*0.4, z}, r*1.3, r*1.1, 10, true, true)
	target := p.ledGrn
	if x < 0 {
		target = p.ledRed
	}
	target.addEllipsoid(x, y-r*0.5, z, r, r*0.7, r, 10, 5, false)
}

// -----------------------------------------------------------------------------
// Style 1: Cinema Heavy-Lift Quadcopter
// -----------------------------------------------------------------------------

func mdrnqBuildCinema(cfg mdrnqOptions, rng *mdrnqRNG) *mdrnqPalette {
	p := mdrnqNewPalette(cfg)
	p.numRots = 4

	const (
		skidR    = 0.011
		skidY    = skidR
		skidX    = 0.175
		skidHalf = 0.215
		deckLoY  = 0.210
		deckHiY  = 0.268
		armR     = 0.340
		motorR   = 0.032
		motorH   = 0.036
		propR    = 0.185
	)

	// Carbon landing skids resting at y = 0.
	for _, sx := range []float64{-skidX, skidX} {
		p.carbon.addCylinder([3]float64{sx, skidY, -skidHalf}, [3]float64{sx, skidY, skidHalf}, skidR, skidR, 12, true, true)
		// Rubber/aluminum end caps.
		p.alum.addCylinder([3]float64{sx, skidY, -skidHalf - 0.010}, [3]float64{sx, skidY, -skidHalf + 0.002}, skidR*1.12, skidR*1.12, 10, true, true)
		p.alum.addCylinder([3]float64{sx, skidY, skidHalf - 0.002}, [3]float64{sx, skidY, skidHalf + 0.010}, skidR*1.12, skidR*1.12, 10, true, true)
		// Angled vertical carbon struts to lower deck.
		for _, sz := range []float64{-0.115, 0.115} {
			p.carbon.addCylinder([3]float64{sx, skidY, sz}, [3]float64{sx * 0.56, deckLoY, sz * 0.85}, 0.0085, 0.0085, 10, true, true)
			// T-joint clamp at skid.
			p.alum.addCylinder([3]float64{sx, skidY, sz - 0.014}, [3]float64{sx, skidY, sz + 0.014}, skidR*1.25, skidR*1.25, 10, true, true)
		}
	}
	// Cross-brace tying the two landing legs together.
	p.carbon.addCylinder([3]float64{-skidX * 0.72, 0.135, -0.105}, [3]float64{skidX * 0.72, 0.135, -0.105}, 0.0065, 0.0065, 8, true, true)

	// Lower and upper octagonal carbon-fiber center plates.
	p.carbon.addCylinder([3]float64{0, deckLoY - 0.005, 0}, [3]float64{0, deckLoY + 0.005, 0}, 0.145, 0.145, 8, true, true)
	p.carbon.addCylinder([3]float64{0, deckHiY - 0.005, 0}, [3]float64{0, deckHiY + 0.005, 0}, 0.138, 0.138, 8, true, true)

	// Central LiPo battery pack between decks + 8 machined aluminum standoffs.
	p.carbon.addBox(0, (deckLoY+deckHiY)*0.5, -0.015, 0.115, 0.048, 0.175)
	p.alum.addBox(0, (deckLoY+deckHiY)*0.5, -0.104, 0.088, 0.030, 0.008) // battery latch plate
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4 + math.Pi/8
		sx, sz := math.Cos(ang)*0.118, math.Sin(ang)*0.118
		p.alum.addCylinder([3]float64{sx, deckLoY + 0.004, sz}, [3]float64{sx, deckHiY - 0.004, sz}, 0.005, 0.005, 8, false, false)
	}

	// Pearl-white aerodynamic top battery shell canopy.
	p.canopy.addEllipsoid(0, deckHiY+0.004, 0.0, 0.125, 0.056, 0.165, 24, 10, true)
	// Side canopy accent trim fins.
	for _, side := range []float64{-1, 1} {
		p.alum.addBox(side*0.115, deckHiY+0.020, 0.0, 0.010, 0.012, 0.125)
	}

	// Rear GPS puck mast and top status beacon.
	gpsX, gpsZ := 0.0, -0.085
	p.carbon.addCylinder([3]float64{gpsX, deckHiY + 0.042, gpsZ}, [3]float64{gpsX, deckHiY + 0.122, gpsZ}, 0.0055, 0.0055, 10, true, true)
	p.alum.addCylinder([3]float64{gpsX, deckHiY + 0.040, gpsZ}, [3]float64{gpsX, deckHiY + 0.054, gpsZ}, 0.011, 0.009, 10, true, true)
	p.canopy.addCylinder([3]float64{gpsX, deckHiY + 0.120, gpsZ}, [3]float64{gpsX, deckHiY + 0.136, gpsZ}, 0.032, 0.030, 18, true, true)
	p.ledBcn.addEllipsoid(gpsX, deckHiY+0.136, gpsZ, 0.011, 0.009, 0.011, 12, 6, true)

	// 4 folding carbon arms in X configuration with brushless motors, rotors, and nav LEDs.
	spinRad := cfg.Spin * math.Pi / 180.0
	armAngles := [4]float64{
		math.Pi * 0.25, // front-right (+x, +z)
		math.Pi * 0.75, // front-left  (-x, +z)
		math.Pi * 1.25, // rear-left   (-x, -z)
		math.Pi * 1.75, // rear-right  (+x, -z)
	}
	for i, ang := range armAngles {
		dx, dz := math.Cos(ang), math.Sin(ang)
		inner := [3]float64{dx * 0.105, deckLoY + 0.030, dz * 0.105}
		hinge := [3]float64{dx * 0.155, deckLoY + 0.034, dz * 0.155}
		tip := [3]float64{dx * armR, deckLoY + 0.048, dz * armR}

		// Inner stub + machined aluminum folding knuckle hinge + tapered carbon boom.
		p.carbon.addCylinder(inner, hinge, 0.014, 0.014, 12, true, true)
		p.alum.addCylinder(
			[3]float64{hinge[0], hinge[1] - 0.018, hinge[2]},
			[3]float64{hinge[0], hinge[1] + 0.018, hinge[2]},
			0.017, 0.017, 12, true, true,
		)
		p.carbon.addCylinder(hinge, tip, 0.014, 0.011, 14, true, true)

		jitter := rng.rangeF(-0.35, 0.35)
		mdrnqAddMotorAndRotor(p, tip[0], tip[1], tip[2], motorR, motorH, propR, 2, spinRad+jitter, i%2 == 0)
		mdrnqAddNavLED(p, tip[0], tip[1]-0.010, tip[2], 0.010)
	}

	// Underslung 3-axis cinema camera gimbal at front-center under lower deck.
	gimX, gimZ := 0.0, 0.075
	// Vibration isolation plate + 4 damper balls.
	p.carbon.addBox(gimX, deckLoY-0.022, gimZ, 0.082, 0.006, 0.072)
	for _, ox := range []float64{-0.032, 0.032} {
		for _, oz := range []float64{-0.026, 0.026} {
			p.carbon.addEllipsoid(gimX+ox, deckLoY-0.013, gimZ+oz, 0.008, 0.008, 0.008, 8, 5, false)
		}
	}
	// Yaw motor drum.
	yawY := deckLoY - 0.044
	p.alum.addCylinder([3]float64{gimX, deckLoY - 0.025, gimZ}, [3]float64{gimX, yawY, gimZ}, 0.022, 0.022, 16, true, true)
	// Machined aluminum L-arm (yaw -> roll -> pitch).
	p.alum.addBox(gimX, yawY-0.007, gimZ-0.022, 0.016, 0.012, 0.056)
	p.alum.addBox(gimX, yawY-0.038, gimZ-0.048, 0.016, 0.068, 0.012)
	// Roll motor.
	camY := yawY - 0.068
	p.copper.addCylinder([3]float64{gimX, camY, gimZ - 0.056}, [3]float64{gimX, camY, gimZ - 0.038}, 0.018, 0.018, 14, true, true)
	// Pitch fork yoke cradling the cinema camera.
	p.alum.addBox(gimX, camY, gimZ-0.034, 0.104, 0.012, 0.010)
	for _, side := range []float64{-1, 1} {
		p.alum.addBox(gimX+side*0.048, camY, gimZ+0.002, 0.010, 0.014, 0.076)
		p.copper.addCylinder([3]float64{gimX + side*0.054, camY, gimZ + 0.010}, [3]float64{gimX + side*0.042, camY, gimZ + 0.010}, 0.014, 0.014, 12, true, true)
	}
	// Cinema camera body, stepped aluminum lens barrel, matte box hood, and coated glass lens.
	p.carbon.addBox(gimX, camY, gimZ+0.004, 0.076, 0.064, 0.068)
	p.alum.addCylinder([3]float64{gimX, camY, gimZ + 0.038}, [3]float64{gimX, camY, gimZ + 0.076}, 0.028, 0.031, 20, true, true)
	p.carbon.addCylinder([3]float64{gimX, camY, gimZ + 0.072}, [3]float64{gimX, camY, gimZ + 0.088}, 0.033, 0.036, 20, false, true)
	p.glass.addEllipsoid(gimX, camY, gimZ+0.074, 0.025, 0.025, 0.008, 18, 8, false)

	return p
}

// -----------------------------------------------------------------------------
// Style 2: Tactical Recon Military Scouting Quadcopter UAV
// -----------------------------------------------------------------------------

func mdrnqBuildRecon(cfg mdrnqOptions, rng *mdrnqRNG) *mdrnqPalette {
	p := mdrnqNewPalette(cfg)
	p.numRots = 4

	const (
		bodyY   = 0.095
		motorR  = 0.022
		motorH  = 0.024
		propR   = 0.112
		shroudR = 0.128
	)

	// Low-profile carbon belly frame + stealth faceted matte-slate fuselage shell.
	p.carbon.addBox(0, bodyY-0.018, 0, 0.130, 0.012, 0.280)
	p.canopy.addBox(0, bodyY+0.012, -0.010, 0.145, 0.046, 0.255)
	// Chamfered nose fairing and tail bulkhead.
	p.canopy.addEllipsoid(0, bodyY+0.010, 0.110, 0.072, 0.028, 0.062, 16, 8, false)
	p.canopy.addBox(0, bodyY+0.038, -0.025, 0.108, 0.024, 0.165) // low-profile top battery pack
	p.alum.addBox(0, bodyY+0.040, -0.109, 0.065, 0.014, 0.008)   // battery release clasp
	// Side tactical cooling louvers.
	for _, side := range []float64{-1, 1} {
		p.carbon.addBox(side*0.074, bodyY+0.012, -0.015, 0.006, 0.018, 0.120)
	}

	// Compact belly landing rails resting at y = 0.
	for _, sx := range []float64{-0.062, 0.062} {
		p.carbon.addCylinder([3]float64{sx, 0.007, -0.105}, [3]float64{sx, 0.007, 0.075}, 0.007, 0.007, 10, true, true)
		for _, sz := range []float64{-0.080, 0.055} {
			p.carbon.addCylinder([3]float64{sx, 0.007, sz}, [3]float64{sx * 0.85, bodyY - 0.018, sz}, 0.0065, 0.0065, 8, true, true)
		}
	}

	// 4 swept arms with shrouded rotor guards and 3-blade tactical rotors.
	spinRad := cfg.Spin * math.Pi / 180.0
	armPositions := [4][2]float64{
		{0.185, 0.165},   // front-right
		{-0.185, 0.165},  // front-left
		{-0.185, -0.175}, // rear-left
		{0.185, -0.175},  // rear-right
	}
	for i, ap := range armPositions {
		ax, az := ap[0], ap[1]
		rootX := 0.055
		if ax < 0 {
			rootX = -0.055
		}
		rootZ := 0.070
		if az < 0 {
			rootZ = -0.075
		}
		p0 := [3]float64{rootX, bodyY + 0.004, rootZ}
		p1 := [3]float64{ax, bodyY + 0.018, az}

		// Swept rectangular carbon arm beam.
		dir := mdrnqSub(p1, p0)
		armLen := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
		ux := mdrnqUnit(dir)
		uz := mdrnqUnit(mdrnqCross(ux, [3]float64{0, 1, 0}))
		uy := mdrnqUnit(mdrnqCross(uz, ux))
		mid := mdrnqScale(mdrnqAdd(p0, p1), 0.5)
		p.carbon.addOrientedBox(mid, ux, uy, uz, armLen, 0.016, 0.022)

		// Folding hinge pin at fuselage root.
		p.alum.addCylinder([3]float64{rootX, bodyY - 0.010, rootZ}, [3]float64{rootX, bodyY + 0.022, rootZ}, 0.011, 0.011, 10, true, true)

		// Shrouded rotor guard ring + 3 radial carbon guard struts.
		shroudY := bodyY + 0.044
		p.carbon.addTorusRing(ax, shroudY, az, shroudR, 0.0075, 24, 8)
		for s := 0; s < 3; s++ {
			sa := float64(s)*2*math.Pi/3 + 0.35
			gx := ax + math.Cos(sa)*shroudR
			gz := az + math.Sin(sa)*shroudR
			p.carbon.addCylinder([3]float64{ax, bodyY + 0.016, az}, [3]float64{gx, shroudY, gz}, 0.0045, 0.0045, 8, true, true)
		}

		// Compact foot stub under each motor pod.
		p.carbon.addCylinder([3]float64{ax, bodyY + 0.012, az}, [3]float64{ax, 0.018, az}, 0.006, 0.005, 8, true, true)

		jitter := rng.rangeF(-0.4, 0.4)
		mdrnqAddMotorAndRotor(p, ax, bodyY+0.018, az, motorR, motorH, propR, 3, spinRad+jitter, i%2 == 0)
		mdrnqAddNavLED(p, ax, bodyY+0.008, az, 0.0075)
	}

	// Forward FLIR optical / thermal sensor turret under the nose.
	turretY, turretZ := bodyY-0.028, 0.135
	p.alum.addCylinder([3]float64{0, bodyY - 0.006, turretZ}, [3]float64{0, turretY + 0.018, turretZ}, 0.022, 0.018, 14, true, true)
	p.alum.addEllipsoid(0, turretY, turretZ, 0.032, 0.028, 0.032, 18, 10, false)
	// Dual optical & thermal coated glass lenses.
	p.glass.addEllipsoid(-0.012, turretY, turretZ+0.028, 0.010, 0.010, 0.005, 14, 6, false)
	p.glass.addEllipsoid(0.013, turretY+0.002, turretZ+0.028, 0.0075, 0.0075, 0.005, 12, 6, false)

	// Dual rear angled telemetry whip antennas + rear status beacon.
	for _, side := range []float64{-1, 1} {
		base := [3]float64{side * 0.036, bodyY + 0.030, -0.135}
		tip := [3]float64{side * 0.068, bodyY + 0.145, -0.215}
		p.alum.addCylinder(base, [3]float64{base[0], base[1] + 0.014, base[2] - 0.008}, 0.006, 0.005, 8, true, true)
		p.carbon.addCylinder(base, tip, 0.0035, 0.0018, 8, true, true)
		p.carbon.addEllipsoid(tip[0], tip[1], tip[2], 0.0035, 0.0035, 0.0035, 8, 4, false)
	}
	p.ledBcn.addEllipsoid(0, bodyY+0.052, -0.095, 0.009, 0.007, 0.009, 10, 5, true)

	return p
}

// -----------------------------------------------------------------------------
// Style 3: Autonomous Parcel Cargo Delivery Hexacopter
// -----------------------------------------------------------------------------

func mdrnqBuildCargo(cfg mdrnqOptions, rng *mdrnqRNG) *mdrnqPalette {
	p := mdrnqNewPalette(cfg)
	p.numRots = 6

	const (
		skidR    = 0.014
		skidY    = skidR
		skidX    = 0.305
		skidHalf = 0.320
		deckLoY  = 0.315
		deckHiY  = 0.382
		armR     = 0.485
		motorR   = 0.036
		motorH   = 0.042
		propR    = 0.215
	)

	// Wide heavy-duty carbon landing skids resting at y = 0.
	for _, sx := range []float64{-skidX, skidX} {
		p.carbon.addCylinder([3]float64{sx, skidY, -skidHalf}, [3]float64{sx, skidY, skidHalf}, skidR, skidR, 14, true, true)
		p.alum.addCylinder([3]float64{sx, skidY, -skidHalf - 0.012}, [3]float64{sx, skidY, -skidHalf + 0.002}, skidR*1.15, skidR*1.15, 10, true, true)
		p.alum.addCylinder([3]float64{sx, skidY, skidHalf - 0.002}, [3]float64{sx, skidY, skidHalf + 0.012}, skidR*1.15, skidR*1.15, 10, true, true)
		// Dual-truss angled struts up to the hex hub.
		for _, sz := range []float64{-0.185, 0.185} {
			p.carbon.addCylinder([3]float64{sx, skidY, sz}, [3]float64{sx * 0.52, deckLoY, sz * 0.68}, 0.011, 0.010, 10, true, true)
			p.alum.addCylinder([3]float64{sx, skidY, sz - 0.018}, [3]float64{sx, skidY, sz + 0.018}, skidR*1.28, skidR*1.28, 10, true, true)
		}
		// Diagonal longitudinal truss stabilizer between front and rear legs.
		p.carbon.addCylinder([3]float64{sx * 0.78, 0.165, -0.155}, [3]float64{sx * 0.78, 0.165, 0.155}, 0.0075, 0.0075, 8, true, true)
	}

	// Double-deck hexagonal carbon-fiber central hub.
	p.carbon.addCylinder([3]float64{0, deckLoY - 0.006, 0}, [3]float64{0, deckLoY + 0.006, 0}, 0.215, 0.215, 6, true, true)
	p.carbon.addCylinder([3]float64{0, deckHiY - 0.006, 0}, [3]float64{0, deckHiY + 0.006, 0}, 0.205, 0.205, 6, true, true)
	// Dual side-by-side heavy flight battery packs between decks.
	for _, bx := range []float64{-0.068, 0.068} {
		p.carbon.addBox(bx, (deckLoY+deckHiY)*0.5, 0, 0.095, 0.056, 0.215)
	}
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		sx, sz := math.Cos(ang)*0.175, math.Sin(ang)*0.175
		p.alum.addCylinder([3]float64{sx, deckLoY + 0.005, sz}, [3]float64{sx, deckHiY - 0.005, sz}, 0.007, 0.007, 8, false, false)
	}

	// High-visibility safety-orange top avionics dome + top strobe beacon.
	p.canopy.addEllipsoid(0, deckHiY+0.005, 0, 0.185, 0.095, 0.205, 24, 12, true)
	p.alum.addCylinder([3]float64{0, deckHiY + 0.092, 0}, [3]float64{0, deckHiY + 0.110, 0}, 0.028, 0.022, 16, true, true)
	p.ledBcn.addEllipsoid(0, deckHiY+0.112, 0, 0.018, 0.016, 0.018, 14, 7, true)

	// Front obstacle-avoidance stereo vision sensor bar.
	p.alum.addBox(0, deckHiY-0.025, 0.195, 0.115, 0.028, 0.026)
	for _, ox := range []float64{-0.036, 0.036} {
		p.glass.addEllipsoid(ox, deckHiY-0.025, 0.208, 0.009, 0.009, 0.004, 12, 6, false)
	}

	// 6 radial carbon arms (30, 90, 150, 210, 270, 330 deg — keeps front/rear clear).
	spinRad := cfg.Spin * math.Pi / 180.0
	for i := 0; i < 6; i++ {
		ang := (30.0 + float64(i)*60.0) * math.Pi / 180.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		inner := [3]float64{dx * 0.155, deckLoY + 0.034, dz * 0.155}
		clamp := [3]float64{dx * 0.210, deckLoY + 0.038, dz * 0.210}
		tip := [3]float64{dx * armR, deckLoY + 0.056, dz * armR}

		p.carbon.addCylinder(inner, clamp, 0.016, 0.016, 12, true, true)
		p.alum.addCylinder(
			[3]float64{clamp[0], clamp[1] - 0.020, clamp[2]},
			[3]float64{clamp[0], clamp[1] + 0.020, clamp[2]},
			0.020, 0.020, 12, true, true,
		)
		p.carbon.addCylinder(clamp, tip, 0.016, 0.012, 14, true, true)

		jitter := rng.rangeF(-0.35, 0.35)
		mdrnqAddMotorAndRotor(p, tip[0], tip[1], tip[2], motorR, motorH, propR, 2, spinRad+jitter, i%2 == 0)
		mdrnqAddNavLED(p, tip[0], tip[1]-0.012, tip[2], 0.012)
	}

	// Underslung quick-release cargo clamp cradle and parcel delivery crate.
	boxW, boxH, boxD := 0.300, 0.195, 0.245
	boxCenterY := 0.152 // bottom at y = 0.0545, clear of ground inside wide skids
	cradleY := boxCenterY + boxH*0.5 + 0.012

	// Upper clamp bridge bolted to lower deck.
	p.alum.addBox(0, (deckLoY+cradleY)*0.5, 0, 0.220, deckLoY-cradleY, 0.150)
	p.alum.addBox(0, cradleY, 0, boxW+0.024, 0.016, boxD+0.024)

	// 4 aluminum retaining L-claws gripping the parcel corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (boxW*0.5 + 0.008)
			cz := sz * (boxD*0.5 + 0.008)
			p.alum.addBox(cx, boxCenterY, cz, 0.014, boxH+0.016, 0.014)
			p.alum.addBox(cx-sx*0.022, boxCenterY-boxH*0.5-0.006, cz-sz*0.018, 0.044, 0.010, 0.036)
		}
	}

	// Corrugated delivery parcel box with shipping strap bands.
	p.parcel.addBox(0, boxCenterY, 0, boxW, boxH, boxD)
	for _, bx := range []float64{-0.082, 0.082} {
		p.carbon.addBox(bx, boxCenterY, 0, 0.014, boxH+0.004, boxD+0.004)
	}

	return p
}

// -----------------------------------------------------------------------------
// Grounding, Scaling, Tangents & GLB Export
// -----------------------------------------------------------------------------

func mdrnqComputeBounds(specs []mdrnqMatSpec) scenecore4.Box {
	var box scenecore4.Box
	first := true
	for _, sp := range specs {
		for _, v := range sp.mesh.pos {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if first {
				box.Min = [3]float64{x, y, z}
				box.Max = [3]float64{x, y, z}
				first = false
				continue
			}
			if x < box.Min[0] {
				box.Min[0] = x
			}
			if y < box.Min[1] {
				box.Min[1] = y
			}
			if z < box.Min[2] {
				box.Min[2] = z
			}
			if x > box.Max[0] {
				box.Max[0] = x
			}
			if y > box.Max[1] {
				box.Max[1] = y
			}
			if z > box.Max[2] {
				box.Max[2] = z
			}
		}
	}
	return box
}

func mdrnqTransformAndGround(specs []mdrnqMatSpec, cfg mdrnqOptions) scenecore4.Box {
	raw := mdrnqComputeBounds(specs)
	rawW := raw.Max[0] - raw.Min[0]
	rawH := raw.Max[1] - raw.Min[1]
	rawD := raw.Max[2] - raw.Min[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if cfg.Width > 0 && rawW > mdrnqEps {
		sx = cfg.Width / rawW
	}
	if cfg.Height > 0 && rawH > mdrnqEps {
		sy = cfg.Height / rawH
	}
	if cfg.Depth > 0 && rawD > mdrnqEps {
		sz = cfg.Depth / rawD
	}

	cx := (raw.Min[0] + raw.Max[0]) * 0.5
	cz := (raw.Min[2] + raw.Max[2]) * 0.5
	minY := raw.Min[1]
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sp := range specs {
		for i := range sp.mesh.pos {
			p := sp.mesh.pos[i]
			sp.mesh.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sp.mesh.nrm[i]
			sp.mesh.nrm[i] = mdrnqNorm3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
		}
	}
	return mdrnqComputeBounds(specs)
}

func mdrnqComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	nVerts := len(mesh.Positions)
	if nVerts == 0 || len(mesh.Normals) != nVerts || len(mesh.UVs) != nVerts {
		return
	}
	tan1 := make([][3]float64, nVerts)
	tan2 := make([][3]float64, nVerts)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(u1.X - u0.X)
		t1 := float64(u1.Y - u0.Y)
		s2 := float64(u2.X - u0.X)
		t2 := float64(u2.Y - u0.Y)

		denom := s1*t2 - s2*t1
		if math.Abs(denom) < mdrnqEps {
			continue
		}
		r := 1.0 / denom
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx][0] += sdir[0]
			tan1[idx][1] += sdir[1]
			tan1[idx][2] += sdir[2]
			tan2[idx][0] += tdir[0]
			tan2[idx][1] += tdir[1]
			tan2[idx][2] += tdir[2]
		}
	}

	tangents := make([]math3d.Vec4, nVerts)
	for i := 0; i < nVerts; i++ {
		n := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := n[0]*t[0] + n[1]*t[1] + n[2]*t[2]
		tx, ty, tz := t[0]-n[0]*dot, t[1]-n[1]*dot, t[2]-n[2]*dot
		l := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if l < mdrnqEps {
			ref := [3]float64{1, 0, 0}
			if math.Abs(n[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			ortho := mdrnqUnit(mdrnqCross(n, ref))
			tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: 1}
			continue
		}
		tx, ty, tz = tx/l, ty/l, tz/l
		c := mdrnqCross(n, [3]float64{tx, ty, tz})
		w := float32(1.0)
		if c[0]*tan2[i][0]+c[1]*tan2[i][1]+c[2]*tan2[i][2] < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: float32(tx), Y: float32(ty), Z: float32(tz), W: w}
	}
	mesh.Tangents = tangents
}

func mdrnqBuildScene(opts mdrnqOptions) (*scenemodel.Built, mdrnqReport, error) {
	cfg, err := mdrnqNormalizeOptions(opts)
	if err != nil {
		return nil, mdrnqReport{}, err
	}
	rng := mdrnqNewRNG(cfg.Seed)

	var pal *mdrnqPalette
	switch cfg.Style {
	case mdrnqStyleCinema:
		pal = mdrnqBuildCinema(cfg, rng)
	case mdrnqStyleRecon:
		pal = mdrnqBuildRecon(cfg, rng)
	case mdrnqStyleCargo:
		pal = mdrnqBuildCargo(cfg, rng)
	default:
		return nil, mdrnqReport{}, fmt.Errorf("unsupported style %q", cfg.Style)
	}

	bounds := mdrnqTransformAndGround(pal.specs, cfg)

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
	)

	for _, sp := range pal.specs {
		if len(sp.mesh.pos) == 0 || len(sp.mesh.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.mesh.pos,
			Normals:   sp.mesh.nrm,
			UVs:       sp.mesh.uv,
			Indices:   authorwinding.WithArea(sp.mesh.pos, sp.mesh.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mdrnqComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}

		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Clearcoat: sp.clearcoat,
			IOR:       sp.ior,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sp.name
		usedMats = append(usedMats, sp.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_dronequad_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdrnqReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	rep := mdrnqReport{
		Style:       cfg.Style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Spin:        cfg.Spin,
		Lit:         cfg.Lit,
		Rotors:      pal.numRots,
		Seed:        cfg.Seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, rep, nil
}

func mdrnqWriteGLB(outPath string, opts mdrnqOptions) (mdrnqReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mdrnqReport{}, fmt.Errorf("gen mesh drone: output path is empty")
	}
	built, rep, err := mdrnqBuildScene(opts)
	if err != nil {
		return mdrnqReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrnqReport{}, fmt.Errorf("gen mesh drone: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrnqReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mdrnqReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
