package meshbe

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbhbDefaultStyle  = "langstroth"
	mbhbDefaultFinish = "cream"
	mbhbDefaultTiers  = 3
	mbhbDefaultSeed   = int64(1)

	mbhbMinTiers = 2
	mbhbMaxTiers = 4
	mbhbMinDim   = 0.15
	mbhbMaxDim   = 10.0
)

// mbhbCommand builds the tiered-langstroth, sheltered-skep and topbar styles of kiln gen mesh beehive, the models kiln gen mesh beehivebox made before it was merged into beehive.
var mbhbCommand = &clikit.Command{
	Name:   "meshbeehive",
	Define: mbhbDefine,
}

type mbhbOptions struct {
	Style  string
	Finish string
	Width  float64
	Depth  float64
	Height float64
	Tiers  int
	Props  bool
	Seed   int64
}

type mbhbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Finish    string     `json:"finish"`
	Tiers     int        `json:"tiers"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	Bytes     int        `json:"bytes,omitempty"`
}

type mbhbResult struct {
	clikit.Result
	mbhbReport
}

func mbhbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		finish  string
		width   float64
		depth   float64
		height  float64
		tiers   int
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbhbDefaultStyle, "beehive `style`: langstroth, skep, or topbar")
	fs.StringVar(&finish, "finish", mbhbDefaultFinish, "painted wood `finish`: cream, sage, honey, or weathered")
	fs.Float64Var(&width, "width", 0, "optional target overall `width` in meters (0 uses style default, otherwise 0.15..10)")
	fs.Float64Var(&depth, "depth", 0, "optional target overall `depth` in meters (0 uses style default, otherwise 0.15..10)")
	fs.Float64Var(&height, "height", 0, "optional target overall `height` in meters (0 uses style default, otherwise 0.15..10)")
	fs.IntVar(&tiers, "tiers", mbhbDefaultTiers, "number of stacked brood and honey super `boxes` on langstroth (2..4)")
	fs.BoolVar(&props, "props", true, "include companion apiary props (brass smoker or terracotta honey pot)")
	fs.Int64Var(&seed, "seed", mbhbDefaultSeed, "deterministic PRNG `seed` for organic straw, wood, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh beehive takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh beehive needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbhbValidStyle(style) {
			return clikit.Usagef("-style must be langstroth, skep, or topbar, got %q", style)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mbhbValidFinish(finish) {
			return clikit.Usagef("-finish must be cream, sage, honey, or weathered, got %q", finish)
		}

		if tiers < mbhbMinTiers || tiers > mbhbMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mbhbMinTiers, mbhbMaxTiers, tiers)
		}

		if err := mbhbValidateOptionalDim("width", width); err != nil {
			return err
		}
		if err := mbhbValidateOptionalDim("depth", depth); err != nil {
			return err
		}
		if err := mbhbValidateOptionalDim("height", height); err != nil {
			return err
		}

		opts := mbhbOptions{
			Style:  style,
			Finish: finish,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiers:  tiers,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mbhbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbhbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbeehive"},
			mbhbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, finish=%s, tiers=%d, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Finish, rep.Tiers, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbhbValidStyle(style string) bool {
	switch style {
	case "langstroth", "skep", "topbar":
		return true
	default:
		return false
	}
}

func mbhbValidFinish(finish string) bool {
	switch finish {
	case "cream", "sage", "honey", "weathered":
		return true
	default:
		return false
	}
}

func mbhbValidateOptionalDim(name string, v float64) error {
	if !mbhbIsFinite(v) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < mbhbMinDim || v > mbhbMaxDim {
		return clikit.Usagef("-%s must be 0 (default) or in [%.2f, %.1f], got %v", name, mbhbMinDim, mbhbMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mbhbRNG struct {
	state uint64
}

func mbhbNewRNG(seed int64) *mbhbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mbhbRNG{state: s}
}

func (r *mbhbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbhbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbhbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Vector helpers & Submesh accumulator
// -----------------------------------------------------------------------------

func mbhbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbhbSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbhbAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbhbScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbhbCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbhbLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbhbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mbhbRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func mbhbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbhbRound6(v[0]), mbhbRound6(v[1]), mbhbRound6(v[2])}
}

type mbhbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbhbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbhbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbhbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbhbSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mbhbSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	e1 := mbhbSub3(p1, p0)
	e2 := mbhbSub3(p3, p0)
	n := mbhbCross3(e1, e2)
	nx, ny, nz := mbhbNormalize3(n[0], n[1], n[2])
	uLen := mbhbLen3(e1)
	vLen := mbhbLen3(e2)
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
	m.addQuad(i0, i1, i2, i3)
}

// addBox appends an axis-aligned box with outward flat normals and metric UVs.
func (m *mbhbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addFlatQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	m.addFlatQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X right
	m.addFlatQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Y top
	m.addFlatQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
}

// addRotatedBox appends a box centered at (cx, cy, cz) rotated by Euler XYZ angles (radians).
func (m *mbhbSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, hz},  // 0
		{hx, -hy, hz},   // 1
		{hx, hy, hz},    // 2
		{-hx, hy, hz},   // 3
		{-hx, -hy, -hz}, // 4
		{hx, -hy, -hz},  // 5
		{hx, hy, -hz},   // 6
		{-hx, hy, -hz},  // 7
	}
	var w [8][3]float64
	for i, p := range local {
		rp := mbhbRotXYZ(p, rx, ry, rz)
		w[i] = [3]float64{cx + rp[0], cy + rp[1], cz + rp[2]}
	}
	m.addFlatQuad(w[0], w[1], w[2], w[3]) // +Z
	m.addFlatQuad(w[5], w[4], w[7], w[6]) // -Z
	m.addFlatQuad(w[1], w[5], w[6], w[2]) // +X
	m.addFlatQuad(w[4], w[0], w[3], w[7]) // -X
	m.addFlatQuad(w[3], w[2], w[6], w[7]) // +Y
	m.addFlatQuad(w[4], w[5], w[1], w[0]) // -Y
}

// addHexahedron appends a convex 8-corner hexahedron:
// bottom face b0..b3 in CCW order looking from +Y (b0=(-x,+z), b1=(+x,+z), b2=(+x,-z), b3=(-x,-z))
// and matching top face t0..t3.
func (m *mbhbSubmesh) addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 [3]float64) {
	m.addFlatQuad(b0, b1, t1, t0) // front
	m.addFlatQuad(b2, b3, t3, t2) // back
	m.addFlatQuad(b1, b2, t2, t1) // right
	m.addFlatQuad(b3, b0, t0, t3) // left
	m.addFlatQuad(t0, t1, t2, t3) // top
	m.addFlatQuad(b3, b2, b1, b0) // bottom
}

// addFrustum appends a vertical cylinder or tapered frustum from y0 (r0) to y1 (r1).
func (m *mbhbSubmesh) addFrustum(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*nr, sa*nr
		ring0[i] = m.addVertex(cx+ca*r0, y0, cz+sa*r0, nx, ny, nz, u, 0)
		ring1[i] = m.addVertex(cx+ca*r1, y1, cz+sa*r1, nx, ny, nz, u, math.Abs(dy))
	}
	for i := 0; i < segs; i++ {
		// Outward winding for +Y axis: (ring0[i], ring1[i], ring1[i+1], ring0[i+1])
		m.addQuad(ring0[i], ring1[i], ring1[i+1], ring0[i+1])
	}

	if capTop && r1 > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(cx+ca*r1, y1, cz+sa*r1, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, rim[(i+1)%segs], rim[i])
		}
	}

	if capBottom && r0 > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(cx+ca*r0, y0, cz+sa*r0, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, rim[i], rim[(i+1)%segs])
		}
	}
}

// addBeamBetween appends a rectangular timber beam connecting p0 to p1 with cross-section (w, h).
func (m *mbhbSubmesh) addBeamBetween(p0, p1 [3]float64, w, h float64) {
	dir := mbhbSub3(p1, p0)
	length := mbhbLen3(dir)
	if length < 1e-6 {
		return
	}
	ax := mbhbScale3(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(ax[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	side := mbhbCross3(up, ax)
	sx, sy, sz := mbhbNormalize3(side[0], side[1], side[2])
	side = [3]float64{sx, sy, sz}
	binorm := mbhbCross3(ax, side)
	bx, by, bz := mbhbNormalize3(binorm[0], binorm[1], binorm[2])
	binorm = [3]float64{bx, by, bz}

	hw, hh := w*0.5, h*0.5
	corner := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + side[0]*su + binorm[0]*sv,
			base[1] + side[1]*su + binorm[1]*sv,
			base[2] + side[2]*su + binorm[2]*sv,
		}
	}
	b0 := corner(p0, -hw, hh)
	b1 := corner(p0, hw, hh)
	b2 := corner(p0, hw, -hh)
	b3 := corner(p0, -hw, -hh)

	t0 := corner(p1, -hw, hh)
	t1 := corner(p1, hw, hh)
	t2 := corner(p1, hw, -hh)
	t3 := corner(p1, -hw, -hh)

	m.addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

// addLathe appends a surface of revolution around the vertical axis (cx, cz).
// profile is a slice of (radius, y) pairs ordered from bottom to top.
func (m *mbhbSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	rings := make([][]uint32, nProf)
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		// Estimate radial/vertical normal from adjacent profile segments.
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if j == nProf-1 {
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl > 1e-9 {
			nr /= nl
			ny /= nl
		} else {
			nr, ny = 1, 0
		}

		v := float64(j) / float64(nProf-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVertex(cx+ca*r, y, cz+sa*r, ca*nr, ny, sa*nr, u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < nProf-1; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[j][i], rings[j+1][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
	if capBottom && profile[0][0] > 1e-5 {
		r0, y0 := profile[0][0], profile[0][1]
		c := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(cx+ca*r0, y0, cz+sa*r0, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c, rim[i], rim[(i+1)%segs])
		}
	}
	if capTop && profile[nProf-1][0] > 1e-5 {
		r1, y1 := profile[nProf-1][0], profile[nProf-1][1]
		c := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(cx+ca*r1, y1, cz+sa*r1, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c, rim[(i+1)%segs], rim[i])
		}
	}
}

// addStrawCoil appends a horizontal woven straw torus coil with subtle organic wobble.
func (m *mbhbSubmesh) addStrawCoil(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int, wobbleAmp, wobblePhase float64) {
	if majorR < 1e-4 || minorR < 1e-4 {
		return
	}
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		wobble := wobbleAmp * math.Sin(theta*5.0+wobblePhase)
		yOff := wobbleAmp * 0.45 * math.Cos(theta*3.0+wobblePhase*1.3)
		rCur := majorR + wobble
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := rCur + minorR*cp
			px := cx + ct*rr
			py := cy + yOff + minorR*sp*0.86
			pz := cz + st*rr
			nx, ny, nz := ct*cp, sp, st*cp
			ring[j] = m.addVertex(px, py, pz, nx, ny, nz, u*6.0, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

func mbhbRotXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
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
	return [3]float64{x, y, z}
}

// -----------------------------------------------------------------------------
// Materials & Palette
// -----------------------------------------------------------------------------

type mbhbMaterials struct {
	woodPainted *mbhbSubmesh
	woodOak     *mbhbSubmesh
	roofMetal   *mbhbSubmesh
	roofCedar   *mbhbSubmesh
	straw       *mbhbSubmesh
	terracotta  *mbhbSubmesh
	brass       *mbhbSubmesh
	dark        *mbhbSubmesh
	glass       *mbhbSubmesh
	honey       *mbhbSubmesh
}

func mbhbNewMaterials() *mbhbMaterials {
	return &mbhbMaterials{
		woodPainted: &mbhbSubmesh{},
		woodOak:     &mbhbSubmesh{},
		roofMetal:   &mbhbSubmesh{},
		roofCedar:   &mbhbSubmesh{},
		straw:       &mbhbSubmesh{},
		terracotta:  &mbhbSubmesh{},
		brass:       &mbhbSubmesh{},
		dark:        &mbhbSubmesh{},
		glass:       &mbhbSubmesh{},
		honey:       &mbhbSubmesh{},
	}
}

func (ms *mbhbMaterials) allSubmeshes() []*mbhbSubmesh {
	return []*mbhbSubmesh{
		ms.woodPainted,
		ms.woodOak,
		ms.roofMetal,
		ms.roofCedar,
		ms.straw,
		ms.terracotta,
		ms.brass,
		ms.dark,
		ms.glass,
		ms.honey,
	}
}

type mbhbPalette struct {
	paintedBase  [3]float64
	paintedRough float32
	oakBase      [3]float64
	oakRough     float32
	metalBase    [3]float64
	metalRough   float32
	metalMetal   float32
	cedarBase    [3]float64
	cedarRough   float32
	strawBase    [3]float64
	strawRough   float32
	terraBase    [3]float64
	terraRough   float32
	brassBase    [3]float64
	brassRough   float32
	brassMetal   float32
}

func mbhbPaletteForFinish(finish string) mbhbPalette {
	p := mbhbPalette{
		paintedBase:  [3]float64{0.91, 0.87, 0.77}, // warm cottage cream
		paintedRough: 0.72,
		oakBase:      [3]float64{0.44, 0.30, 0.18}, // aged rough-hewn oak
		oakRough:     0.86,
		metalBase:    [3]float64{0.71, 0.74, 0.76}, // galvanized steel
		metalRough:   0.38,
		metalMetal:   0.82,
		cedarBase:    [3]float64{0.52, 0.31, 0.19}, // weathered cedar shingles
		cedarRough:   0.84,
		strawBase:    [3]float64{0.79, 0.64, 0.31}, // golden woven straw
		strawRough:   0.90,
		terraBase:    [3]float64{0.68, 0.34, 0.21}, // terracotta clay pot
		terraRough:   0.68,
		brassBase:    [3]float64{0.78, 0.60, 0.24}, // burnished brass smoker
		brassRough:   0.30,
		brassMetal:   0.88,
	}

	switch finish {
	case "sage":
		p.paintedBase = [3]float64{0.58, 0.69, 0.57}
		p.paintedRough = 0.74
	case "honey":
		p.paintedBase = [3]float64{0.85, 0.68, 0.36}
		p.paintedRough = 0.68
	case "weathered":
		p.paintedBase = [3]float64{0.62, 0.58, 0.52}
		p.paintedRough = 0.88
		p.oakBase = [3]float64{0.37, 0.32, 0.26}
		p.cedarBase = [3]float64{0.41, 0.35, 0.29}
		p.metalBase = [3]float64{0.58, 0.60, 0.61}
		p.metalRough = 0.52
	}
	return p
}

// -----------------------------------------------------------------------------
// Build Pipeline
// -----------------------------------------------------------------------------

func mbhbBuild(opts mbhbOptions) (*scenemodel.Built, mbhbReport, error) {
	rng := mbhbNewRNG(opts.Seed)
	mats := mbhbNewMaterials()

	switch opts.Style {
	case "langstroth":
		mbhbBuildLangstroth(mats, opts, rng)
	case "skep":
		mbhbBuildSkep(mats, opts, rng)
	case "topbar":
		mbhbBuildTopbar(mats, opts, rng)
	default:
		return nil, mbhbReport{}, fmt.Errorf("gen mesh beehive: unknown style %q", opts.Style)
	}

	// Measure raw bounds.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range mats.allSubmeshes() {
		for _, v := range sub.positions {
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
	if math.IsInf(bMin[1], 1) {
		return nil, mbhbReport{}, errors.New("gen mesh beehive: generated empty geometry")
	}

	rawW := bMax[0] - bMin[0]
	rawH := bMax[1] - bMin[1]
	rawD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	yShift := bMin[1]
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for _, sub := range mats.allSubmeshes() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * sx)
			sub.positions[i].Y = float32((float64(sub.positions[i].Y) - yShift) * sy)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * sz)
			if nonUniform {
				nx, ny, nz := mbhbNormalize3(
					float64(sub.normals[i].X)/sx,
					float64(sub.normals[i].Y)/sy,
					float64(sub.normals[i].Z)/sz,
				)
				sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	pal := mbhbPaletteForFinish(opts.Finish)

	type mbhbMatDef struct {
		sub *mbhbSubmesh
		mat scenemodel.Material
	}
	matDefs := []mbhbMatDef{
		{
			sub: mats.woodPainted,
			mat: scenemodel.Material{
				Name:      "beehivebox_wood_painted",
				BaseColor: math3d.Vec4{X: float32(pal.paintedBase[0]), Y: float32(pal.paintedBase[1]), Z: float32(pal.paintedBase[2]), W: 1.0},
				Roughness: pal.paintedRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.woodOak,
			mat: scenemodel.Material{
				Name:      "beehivebox_wood_oak",
				BaseColor: math3d.Vec4{X: float32(pal.oakBase[0]), Y: float32(pal.oakBase[1]), Z: float32(pal.oakBase[2]), W: 1.0},
				Roughness: pal.oakRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.roofMetal,
			mat: scenemodel.Material{
				Name:      "beehivebox_roof_metal",
				BaseColor: math3d.Vec4{X: float32(pal.metalBase[0]), Y: float32(pal.metalBase[1]), Z: float32(pal.metalBase[2]), W: 1.0},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: mats.roofCedar,
			mat: scenemodel.Material{
				Name:      "beehivebox_roof_cedar",
				BaseColor: math3d.Vec4{X: float32(pal.cedarBase[0]), Y: float32(pal.cedarBase[1]), Z: float32(pal.cedarBase[2]), W: 1.0},
				Roughness: pal.cedarRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.straw,
			mat: scenemodel.Material{
				Name:      "beehivebox_straw",
				BaseColor: math3d.Vec4{X: float32(pal.strawBase[0]), Y: float32(pal.strawBase[1]), Z: float32(pal.strawBase[2]), W: 1.0},
				Roughness: pal.strawRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.terracotta,
			mat: scenemodel.Material{
				Name:      "beehivebox_terracotta",
				BaseColor: math3d.Vec4{X: float32(pal.terraBase[0]), Y: float32(pal.terraBase[1]), Z: float32(pal.terraBase[2]), W: 1.0},
				Roughness: pal.terraRough,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "beehivebox_brass",
				BaseColor: math3d.Vec4{X: float32(pal.brassBase[0]), Y: float32(pal.brassBase[1]), Z: float32(pal.brassBase[2]), W: 1.0},
				Roughness: pal.brassRough,
				Metallic:  pal.brassMetal,
			},
		},
		{
			sub: mats.dark,
			mat: scenemodel.Material{
				Name:      "beehivebox_dark",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.06, Z: 0.05, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "beehivebox_glass",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.74, Z: 0.76, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.honey,
			mat: scenemodel.Material{
				Name:      "beehivebox_honey",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.56, Z: 0.09, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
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
	node := scene3d.NewNode("beehivebox")
	if err := root.AddChild(node); err != nil {
		return nil, mbhbReport{}, fmt.Errorf("gen mesh beehive: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"beehivebox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "beehivebox",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	finalMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	finalMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < finalMin[0] {
				finalMin[0] = x
			}
			if y < finalMin[1] {
				finalMin[1] = y
			}
			if z < finalMin[2] {
				finalMin[2] = z
			}
			if x > finalMax[0] {
				finalMax[0] = x
			}
			if y > finalMax[1] {
				finalMax[1] = y
			}
			if z > finalMax[2] {
				finalMax[2] = z
			}
		}
	}

	rep := mbhbReport{
		Style:     opts.Style,
		Finish:    opts.Finish,
		Tiers:     opts.Tiers,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbhbCleanVec3(finalMin),
		BoundsMax: mbhbCleanVec3(finalMax),
	}
	return built, rep, nil
}

func mbhbWriteGLB(outPath string, opts mbhbOptions) (mbhbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbhbReport{}, errors.New("gen mesh beehive: output path is required")
	}

	built, rep, err := mbhbBuild(opts)
	if err != nil {
		return mbhbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbhbReport{}, fmt.Errorf("gen mesh beehive: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbhbReport{}, fmt.Errorf("gen mesh beehive: mkdir: %w", err)
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mbhbReport{}, fmt.Errorf("gen mesh beehive: write glb: %w", err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Langstroth Farmyard Apiary Hive
// -----------------------------------------------------------------------------

func mbhbBuildLangstroth(m *mbhbMaterials, opts mbhbOptions, rng *mbhbRNG) {
	// Authentic 10-frame Langstroth proportions (meters).
	boxW := 0.42
	boxD := 0.51
	standH := 0.30
	legW := 0.052

	// 1. Timber 4-legged hive stand with cross-stretchers and foot pads.
	legX := boxW*0.5 - 0.015
	legZ := boxD*0.5 - 0.025
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			m.woodOak.addBox(lx, standH*0.5, lz, legW, standH, legW)
			m.woodOak.addBox(lx, 0.012, lz, legW*1.25, 0.024, legW*1.25)
		}
	}
	// Upper frame rails carrying the bottom board.
	railY := standH - 0.032
	railH := 0.056
	m.woodOak.addBox(-legX, railY, 0, 0.044, railH, boxD+0.04)
	m.woodOak.addBox(legX, railY, 0, 0.044, railH, boxD+0.04)
	m.woodOak.addBox(0, railY, -legZ, boxW+0.02, railH, 0.044)
	m.woodOak.addBox(0, railY, legZ, boxW+0.02, railH, 0.044)
	// Lower cross-stretchers for rigidity.
	m.woodOak.addBox(-legX, 0.095, 0, 0.032, 0.036, legZ*2.0)
	m.woodOak.addBox(legX, 0.095, 0, 0.032, 0.036, legZ*2.0)
	m.woodOak.addBox(0, 0.095, -legZ, legX*2.0, 0.036, 0.032)

	// 2. Bottom board, protruding angled landing board, and entrance reducer slot.
	botY := standH
	botH := 0.038
	// Main bottom tray extending forward into the landing porch.
	porchExt := 0.095
	m.woodOak.addBox(0, botY+botH*0.5, porchExt*0.5, boxW+0.014, botH, boxD+porchExt)
	// Sloped alighting ramp at the front edge of the landing board.
	rampZ0 := boxD*0.5 + porchExt
	rampZ1 := rampZ0 + 0.065
	rw := (boxW + 0.014) * 0.5
	m.woodOak.addHexahedron(
		[3]float64{-rw, botY - 0.018, rampZ1},
		[3]float64{rw, botY - 0.018, rampZ1},
		[3]float64{rw, botY, rampZ0},
		[3]float64{-rw, botY, rampZ0},
		[3]float64{-rw, botY + 0.004, rampZ1},
		[3]float64{rw, botY + 0.004, rampZ1},
		[3]float64{rw, botY + botH, rampZ0},
		[3]float64{-rw, botY + botH, rampZ0},
	)
	// Side rim cleats on bottom board and entrance reducer bar with dark recessed entry notch.
	rimY := botY + botH
	rimH := 0.024
	m.woodOak.addBox(-boxW*0.5+0.012, rimY+rimH*0.5, 0, 0.024, rimH, boxD)
	m.woodOak.addBox(boxW*0.5-0.012, rimY+rimH*0.5, 0, 0.024, rimH, boxD)
	m.woodOak.addBox(0, rimY+rimH*0.5, -boxD*0.5+0.012, boxW, rimH, 0.024)
	// Entrance reducer bar split by a central bee entrance slot.
	slotW := 0.11
	sideBarW := (boxW - 0.048 - slotW) * 0.5
	m.woodOak.addBox(-slotW*0.5-sideBarW*0.5, rimY+rimH*0.5, boxD*0.5-0.012, sideBarW, rimH, 0.024)
	m.woodOak.addBox(slotW*0.5+sideBarW*0.5, rimY+rimH*0.5, boxD*0.5-0.012, sideBarW, rimH, 0.024)
	// Dark interior recess behind the entrance slot.
	m.dark.addBox(0, rimY+rimH*0.5, boxD*0.5-0.026, slotW+0.006, rimH-0.002, 0.036)

	// 3. Tiered Langstroth brood box + honey supers.
	curY := rimY + rimH
	for tier := 0; tier < opts.Tiers; tier++ {
		tierH := 0.172
		if tier == 0 {
			tierH = 0.244 // Deep brood chamber at the bottom
		}
		// Subtle deterministic horizontal micro-offset for authentic hand-stacked look.
		jitX := rng.rangeF(-0.0025, 0.0025)
		jitZ := rng.rangeF(-0.0025, 0.0025)

		// Main painted box body.
		m.woodPainted.addBox(jitX, curY+tierH*0.5, jitZ, boxW, tierH-0.004, boxD)
		// Subtle shadow seam lip between stacked boxes.
		m.woodOak.addBox(jitX, curY+0.002, jitZ, boxW-0.008, 0.004, boxD-0.008)

		// Recessed finger-grip handhold cleats on front, back, left, and right faces.
		gripY := curY + tierH - 0.046
		gripH := 0.026
		gripD := 0.018
		gripWFront := boxW * 0.44
		gripWSide := boxD * 0.38
		// Front & back cleats
		m.woodPainted.addBox(jitX, gripY, jitZ+boxD*0.5+gripD*0.45, gripWFront, gripH, gripD)
		m.dark.addBox(jitX, gripY-gripH*0.55, jitZ+boxD*0.5+0.002, gripWFront*0.92, 0.009, 0.008)
		m.woodPainted.addBox(jitX, gripY, jitZ-boxD*0.5-gripD*0.45, gripWFront, gripH, gripD)
		m.dark.addBox(jitX, gripY-gripH*0.55, jitZ-boxD*0.5-0.002, gripWFront*0.92, 0.009, 0.008)
		// Left & right cleats
		m.woodPainted.addBox(jitX-boxW*0.5-gripD*0.45, gripY, jitZ, gripD, gripH, gripWSide)
		m.dark.addBox(jitX-boxW*0.5-0.002, gripY-gripH*0.55, jitZ, 0.008, 0.009, gripWSide*0.92)
		m.woodPainted.addBox(jitX+boxW*0.5+gripD*0.45, gripY, jitZ, gripD, gripH, gripWSide)
		m.dark.addBox(jitX+boxW*0.5+0.002, gripY-gripH*0.55, jitZ, 0.008, 0.009, gripWSide*0.92)

		// Brass side box-joint clasps connecting tiers.
		if tier > 0 {
			m.brass.addBox(jitX-boxW*0.5-0.004, curY, jitZ+0.08, 0.008, 0.042, 0.020)
			m.brass.addBox(jitX+boxW*0.5+0.004, curY, jitZ-0.08, 0.008, 0.042, 0.020)
		}

		curY += tierH
	}

	// 4. Inner cover trim + overhanging galvanized-metal telescoping roof cap.
	innerH := 0.022
	m.woodOak.addBox(0, curY+innerH*0.5, 0, boxW+0.012, innerH, boxD+0.012)
	curY += innerH

	roofW := boxW + 0.072
	roofD := boxD + 0.080
	roofH := 0.068
	// Wooden roof frame under-skirt.
	m.woodPainted.addBox(0, curY+roofH*0.35, 0, roofW-0.008, roofH*0.7, roofD-0.008)
	// Galvanized sheet-metal telescoping cap with folded lip and gentle crown.
	m.roofMetal.addBox(0, curY+roofH*0.55, 0, roofW+0.008, roofH*0.85, roofD+0.008)
	// Raised beveled top crown plate for rain runoff.
	hw, hd := (roofW+0.008)*0.5, (roofD+0.008)*0.5
	m.roofMetal.addHexahedron(
		[3]float64{-hw, curY + roofH, hd},
		[3]float64{hw, curY + roofH, hd},
		[3]float64{hw, curY + roofH, -hd},
		[3]float64{-hw, curY + roofH, -hd},
		[3]float64{-hw * 0.86, curY + roofH + 0.018, hd * 0.86},
		[3]float64{hw * 0.86, curY + roofH + 0.018, hd * 0.86},
		[3]float64{hw * 0.86, curY + roofH + 0.018, -hd * 0.86},
		[3]float64{-hw * 0.86, curY + roofH + 0.018, -hd * 0.86},
	)
	// Brass roof tie-down corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.brass.addBox(sx*(hw-0.002), curY+roofH*0.55, sz*(hd-0.002), 0.018, roofH*0.82, 0.018)
		}
	}

	// 5. Optional companion props: burnished brass bee smoker beside the stand.
	if opts.Props {
		sx := boxW*0.5 + 0.14 + rng.rangeF(-0.015, 0.015)
		sz := 0.08 + rng.rangeF(-0.03, 0.03)
		mbhbAddSmoker(m, sx, 0, sz, 0.24+rng.rangeF(-0.2, 0.2))
	}
}

// -----------------------------------------------------------------------------
// Style 2: Medieval Woven Straw Skep Hive on Oak Stool under Shingled Canopy
// -----------------------------------------------------------------------------

func mbhbBuildSkep(m *mbhbMaterials, opts mbhbOptions, rng *mbhbRNG) {
	stoolH := 0.36
	seatR := 0.29
	seatThick := 0.048

	// 1. Rough-hewn oak 4-legged rustic apiary stool with splayed legs and cross-rungs.
	m.woodOak.addFrustum(0, 0, stoolH-seatThick, stoolH, seatR, seatR*0.98, 16, true, true)

	legTopR := seatR * 0.68
	legBotR := seatR * 0.88
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := [3]float64{ca * legBotR, 0, sa * legBotR}
		pTop := [3]float64{ca * legTopR, stoolH - seatThick*0.6, sa * legTopR}
		m.woodOak.addBeamBetween(pBot, pTop, 0.048, 0.048)
	}
	// Cross-rungs connecting adjacent splayed legs.
	rungY := stoolH * 0.36
	rungR := legBotR + (legTopR-legBotR)*(rungY/stoolH)
	for i := 0; i < 4; i++ {
		a0 := (float64(i) + 0.5) * math.Pi * 0.5
		a1 := (float64(i+1) + 0.5) * math.Pi * 0.5
		p0 := [3]float64{math.Cos(a0) * rungR, rungY, math.Sin(a0) * rungR}
		p1 := [3]float64{math.Cos(a1) * rungR, rungY, math.Sin(a1) * rungR}
		m.woodOak.addBeamBetween(p0, p1, 0.028, 0.028)
	}

	// 2. Coiled golden-straw dome skep perched on the oak stool.
	skepBaseY := stoolH
	coilCount := 13
	skepH := 0.44
	baseR := 0.215
	coilMinor := 0.021

	for i := 0; i < coilCount; i++ {
		t := float64(i) / float64(coilCount-1)
		// Classic bell-dome profile: slight outward swell near bottom, then smooth dome taper.
		r := baseR * (0.96 + 0.07*math.Sin(t*math.Pi*0.7)) * math.Pow(math.Cos(t*math.Pi*0.475), 0.78)
		if r < 0.028 {
			r = 0.028
		}
		cy := skepBaseY + coilMinor*0.85 + t*(skepH-coilMinor*1.4)
		wobble := 0.0035 * (1.0 - 0.5*t)
		phase := rng.rangeF(0, math.Pi*2.0)
		m.straw.addStrawCoil(0, cy, 0, r, coilMinor, 22, 8, wobble, phase)
	}
	// Braided crown top-knot finial.
	m.straw.addFrustum(0, 0, skepBaseY+skepH-0.01, skepBaseY+skepH+0.042, 0.036, 0.018, 12, true, true)
	m.woodOak.addFrustum(0, 0, skepBaseY+skepH+0.012, skepBaseY+skepH+0.024, 0.032, 0.030, 12, false, false)

	// Arched bee entry cutout at front bottom of skep + tiny alighting ledge.
	entZ := baseR + 0.006
	m.dark.addBox(0, skepBaseY+0.034, entZ-0.014, 0.068, 0.064, 0.046)
	m.dark.addFrustum(0, entZ-0.014, skepBaseY+0.060, skepBaseY+0.076, 0.034, 0.016, 10, false, true)
	// Tiny oak alighting board projecting from stool front.
	m.woodOak.addBox(0, skepBaseY-0.008, entZ+0.038, 0.13, 0.018, 0.075)
	// Honey/wax drip accent at the arched entrance lip.
	m.honey.addBox(0, skepBaseY+0.003, entZ+0.010, 0.052, 0.007, 0.018)

	// 3. Tiny shingled rain-shelter canopy over the skep.
	postX := seatR + 0.045
	postZ := 0.21
	eaveY := skepBaseY + skepH + 0.14
	peakY := eaveY + 0.21
	roofHalfW := postX + 0.14
	roofHalfD := postZ + 0.16

	// Four timber shelter corner posts grounded to y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*postX, sz*postZ
			m.woodOak.addBox(px, eaveY*0.5, pz, 0.046, eaveY, 0.046)
			// Knee braces under the eaves.
			m.woodOak.addBeamBetween(
				[3]float64{px, eaveY - 0.15, pz},
				[3]float64{px - sx*0.10, eaveY - 0.02, pz},
				0.028, 0.028,
			)
		}
		// Side eave wall-plates.
		m.woodOak.addBox(sx*postX, eaveY-0.022, 0, 0.048, 0.046, postZ*2.0+0.12)
	}
	// Front and back tie beams + ridge beam.
	m.woodOak.addBox(0, eaveY-0.022, postZ, postX*2.0+0.06, 0.042, 0.042)
	m.woodOak.addBox(0, eaveY-0.022, -postZ, postX*2.0+0.06, 0.042, 0.042)
	m.woodOak.addBox(0, peakY-0.020, 0, 0.046, 0.046, roofHalfD*2.0+0.02)

	// Overlapping pitched cedar shingle rows on both roof slopes.
	slopeLen := math.Hypot(roofHalfW, peakY-eaveY)
	slopeAng := math.Atan2(peakY-eaveY, roofHalfW)
	shingleRows := 5
	rowLen := slopeLen / float64(shingleRows)
	for _, side := range []float64{-1, 1} {
		// Under-sheathing roof deck.
		midX := side * roofHalfW * 0.5
		midY := (eaveY + peakY) * 0.5
		m.woodOak.addRotatedBox(midX, midY-0.012, 0, slopeLen+0.02, 0.022, roofHalfD*2.0, 0, 0, -side*slopeAng)
		// Shingle courses.
		for r := 0; r < shingleRows; r++ {
			frac := (float64(r) + 0.5) / float64(shingleRows)
			cx := side * roofHalfW * (1.0 - frac)
			cy := eaveY + (peakY-eaveY)*frac + 0.010
			m.roofCedar.addRotatedBox(cx, cy, 0, rowLen*1.12, 0.016, roofHalfD*2.0+0.01, 0, 0, -side*(slopeAng-0.05))
		}
	}
	// Cedar ridge cap beam.
	m.roofCedar.addBox(0, peakY+0.018, 0, 0.075, 0.032, roofHalfD*2.0+0.03)

	// 4. Optional companion prop: turned terracotta clay honey pot next to the stool.
	if opts.Props {
		px := postX + 0.14 + rng.rangeF(-0.015, 0.015)
		pz := 0.16 + rng.rangeF(-0.025, 0.025)
		mbhbAddHoneyPot(m, px, 0, pz)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Rustic Horizontal Kenyan Top-Bar Beehive on A-Frame Legs
// -----------------------------------------------------------------------------

func mbhbBuildTopbar(m *mbhbMaterials, opts mbhbOptions, rng *mbhbRNG) {
	bodyLen := 0.96 // along X
	topW := 0.44    // along Z at top rim
	botW := 0.24    // along Z at trough floor
	troughH := 0.30
	floorY := 0.52
	topY := floorY + troughH

	// 1. Twin A-frame timber leg trestles grounded at y=0.
	trestleX := bodyLen*0.5 - 0.13
	footHalfZ := topW*0.5 + 0.14
	topHalfZ := topW*0.5 + 0.02
	for _, sx := range []float64{-1, 1} {
		tx := sx * trestleX
		// Splayed front and back A-frame legs.
		m.woodOak.addBeamBetween([3]float64{tx, 0, footHalfZ}, [3]float64{tx, topY - 0.02, topHalfZ}, 0.052, 0.052)
		m.woodOak.addBeamBetween([3]float64{tx, 0, -footHalfZ}, [3]float64{tx, topY - 0.02, -topHalfZ}, 0.052, 0.052)
		// Horizontal saddle cradle beam under the trough floor.
		m.woodOak.addBox(tx, floorY-0.026, 0, 0.056, 0.052, botW+0.24)
		// Lower A-frame cross-tie.
		m.woodOak.addBox(tx, 0.20, 0, 0.040, 0.044, footHalfZ*1.58)
	}
	// Longitudinal lower stretcher connecting the two A-frames.
	m.woodOak.addBox(0, 0.20, 0, trestleX*2.0, 0.040, 0.044)

	// 2. Trapezoidal wooden Kenyan top-bar trough body.
	hl := bodyLen * 0.5
	m.woodPainted.addHexahedron(
		[3]float64{-hl, floorY, botW * 0.5},
		[3]float64{hl, floorY, botW * 0.5},
		[3]float64{hl, floorY, -botW * 0.5},
		[3]float64{-hl, floorY, -botW * 0.5},
		[3]float64{-hl, topY, topW * 0.5},
		[3]float64{hl, topY, topW * 0.5},
		[3]float64{hl, topY, -topW * 0.5},
		[3]float64{-hl, topY, -topW * 0.5},
	)
	// End-cap timber framing strips.
	for _, sx := range []float64{-1, 1} {
		m.woodOak.addBox(sx*(hl+0.010), topY-0.018, 0, 0.024, 0.036, topW+0.02)
	}

	// Row of wooden top bars resting across the upper trough rim.
	barCount := 14
	barPitch := (bodyLen - 0.08) / float64(barCount)
	for i := 0; i < barCount; i++ {
		bx := -hl + 0.04 + (float64(i)+0.5)*barPitch
		m.woodOak.addBox(bx, topY+0.011, 0, barPitch*0.86, 0.022, topW+0.028)
	}

	// Front row of bee entrance holes + wooden alighting perch strip.
	slopeAngZ := math.Atan2((topW-botW)*0.5, troughH)
	entY := floorY + 0.055
	entZ := botW*0.5 + (entY-floorY)*((topW-botW)*0.5/troughH)
	m.woodOak.addBox(0, entY-0.018, entZ+0.032, bodyLen*0.52, 0.018, 0.064)
	for _, ox := range []float64{-0.16, -0.055, 0.055, 0.16} {
		m.dark.addRotatedBox(ox, entY+0.008, entZ+0.002, 0.038, 0.022, 0.016, -slopeAngZ, 0, 0)
	}

	// 3. Side observation window on the front sloped face with oak trim, glass pane, and golden honeycomb glimpse.
	winW := 0.34
	winH := 0.13
	winY := floorY + troughH*0.62
	winZ := botW*0.5 + (winY-floorY)*((topW-botW)*0.5/troughH)
	// Outer oak window frame.
	m.woodOak.addRotatedBox(0, winY, winZ+0.009, winW+0.044, winH+0.040, 0.022, -slopeAngZ, 0, 0)
	// Recessed warm honeycomb interior behind glass.
	m.honey.addRotatedBox(0, winY, winZ+0.008, winW-0.012, winH-0.012, 0.008, -slopeAngZ, 0, 0)
	// Glazed glass pane slightly proud of honeycomb.
	m.glass.addRotatedBox(0, winY, winZ+0.016, winW-0.006, winH-0.006, 0.008, -slopeAngZ, 0, 0)
	// Brass observation shutter latch & hinges.
	m.brass.addRotatedBox(-winW*0.5-0.012, winY, winZ+0.020, 0.018, 0.046, 0.010, -slopeAngZ, 0, 0)
	m.brass.addRotatedBox(winW*0.5+0.012, winY, winZ+0.020, 0.018, 0.046, 0.010, -slopeAngZ, 0, 0)

	// 4. Pitched overhanging cedar gable lid with brass hinges.
	lidBaseY := topY + 0.024
	lidPeakY := lidBaseY + 0.15
	lidLen := bodyLen + 0.16
	lidHalfZ := topW*0.5 + 0.13
	lidSlopeLen := math.Hypot(lidHalfZ, lidPeakY-lidBaseY)
	lidSlopeAng := math.Atan2(lidPeakY-lidBaseY, lidHalfZ)

	// End gable triangular/trapezoidal filler boards.
	for _, sx := range []float64{-1, 1} {
		gx := sx * (bodyLen*0.5 + 0.016)
		m.woodOak.addHexahedron(
			[3]float64{gx - 0.014, lidBaseY, lidHalfZ * 0.85},
			[3]float64{gx + 0.014, lidBaseY, lidHalfZ * 0.85},
			[3]float64{gx + 0.014, lidBaseY, -lidHalfZ * 0.85},
			[3]float64{gx - 0.014, lidBaseY, -lidHalfZ * 0.85},
			[3]float64{gx - 0.014, lidPeakY - 0.01, 0.02},
			[3]float64{gx + 0.014, lidPeakY - 0.01, 0.02},
			[3]float64{gx + 0.014, lidPeakY - 0.01, -0.02},
			[3]float64{gx - 0.014, lidPeakY - 0.01, -0.02},
		)
	}
	// Overlapping pitched cedar roof boards on front and back slopes.
	courses := 4
	cLen := lidSlopeLen / float64(courses)
	for _, sz := range []float64{-1, 1} {
		midZ := sz * lidHalfZ * 0.5
		midY := (lidBaseY + lidPeakY) * 0.5
		m.woodOak.addRotatedBox(0, midY-0.010, midZ, lidLen, 0.020, lidSlopeLen+0.02, sz*lidSlopeAng, 0, 0)
		for c := 0; c < courses; c++ {
			frac := (float64(c) + 0.5) / float64(courses)
			cz := sz * lidHalfZ * (1.0 - frac)
			cy := lidBaseY + (lidPeakY-lidBaseY)*frac + 0.010
			m.roofCedar.addRotatedBox(0, cy, cz, lidLen+0.012, 0.015, cLen*1.12, sz*(lidSlopeAng-0.04), 0, 0)
		}
	}
	// Ridge cap and brass lid hinges at back edge.
	m.roofCedar.addBox(0, lidPeakY+0.014, 0, lidLen+0.024, 0.032, 0.074)
	for _, hx := range []float64{-0.30, 0.30} {
		m.brass.addBox(hx, lidBaseY-0.008, -topW*0.5-0.016, 0.032, 0.048, 0.014)
	}

	// 5. Optional companion props: brass smoker and terracotta honey pot beneath the A-frame.
	if opts.Props {
		sx := -0.18 + rng.rangeF(-0.02, 0.02)
		sz := 0.02 + rng.rangeF(-0.02, 0.02)
		mbhbAddSmoker(m, sx, 0, sz, 0.4+rng.rangeF(-0.2, 0.2))

		px := 0.20 + rng.rangeF(-0.02, 0.02)
		pz := 0.04 + rng.rangeF(-0.02, 0.02)
		mbhbAddHoneyPot(m, px, 0, pz)
	}
}

// -----------------------------------------------------------------------------
// Companion Apiary Props (Brass Bee Smoker & Terracotta Honey Pot)
// -----------------------------------------------------------------------------

// mbhbAddSmoker places a classic burnished-brass bee smoker with conical nozzle and bellows.
func mbhbAddSmoker(m *mbhbMaterials, cx, baseY, cz, yaw float64) {
	// Cylindrical firepot chamber.
	canR := 0.056
	canH := 0.145
	m.brass.addFrustum(cx, cz, baseY, baseY+canH, canR, canR*0.98, 16, true, true)
	// Decorative rolled heat-shield bands.
	m.brass.addFrustum(cx, cz, baseY+0.022, baseY+0.034, canR+0.006, canR+0.006, 16, true, true)
	m.brass.addFrustum(cx, cz, baseY+canH-0.034, baseY+canH-0.022, canR+0.006, canR+0.006, 16, true, true)

	// Conical smoker lid + angled spout nozzle.
	m.brass.addFrustum(cx, cz, baseY+canH, baseY+canH+0.072, canR*1.02, 0.019, 16, true, true)
	m.dark.addFrustum(cx, cz, baseY+canH+0.068, baseY+canH+0.076, 0.015, 0.014, 12, false, true)

	// Squeeze bellows attached to the side of the chamber (wood paddles + dark leather accordion).
	off := mbhbRotXYZ([3]float64{canR + 0.045, 0, 0}, 0, yaw, 0)
	bx, bz := cx+off[0], cz+off[2]
	// Inner wooden paddle against firepot.
	innerOff := mbhbRotXYZ([3]float64{canR + 0.018, 0, 0}, 0, yaw, 0)
	m.woodOak.addRotatedBox(cx+innerOff[0], baseY+0.088, cz+innerOff[2], 0.014, 0.115, 0.086, 0, yaw, 0)
	// Dark leather accordion bellows core.
	m.dark.addRotatedBox(bx, baseY+0.088, bz, 0.048, 0.105, 0.078, 0, yaw, -0.14)
	// Outer tilted wooden squeeze paddle.
	outerOff := mbhbRotXYZ([3]float64{canR + 0.072, 0, 0}, 0, yaw, 0)
	m.woodOak.addRotatedBox(cx+outerOff[0], baseY+0.088, cz+outerOff[2], 0.014, 0.118, 0.088, 0, yaw, -0.24)
}

// mbhbAddHoneyPot places a turned terracotta honey pot with a wooden lid and golden honey glaze.
func mbhbAddHoneyPot(m *mbhbMaterials, cx, baseY, cz float64) {
	profile := [][2]float64{
		{0.056, baseY},
		{0.074, baseY + 0.025},
		{0.094, baseY + 0.075},
		{0.092, baseY + 0.125},
		{0.068, baseY + 0.165},
		{0.078, baseY + 0.184},
		{0.072, baseY + 0.194},
	}
	m.terracotta.addLathe(cx, cz, profile, 18, true, true)
	// Glossy golden honey glaze ring around the pot rim.
	m.honey.addFrustum(cx, cz, baseY+0.180, baseY+0.196, 0.075, 0.070, 18, false, true)
	// Turned oak lid and round knob.
	m.woodOak.addFrustum(cx, cz, baseY+0.194, baseY+0.212, 0.072, 0.064, 16, true, true)
	m.woodOak.addFrustum(cx, cz, baseY+0.212, baseY+0.236, 0.016, 0.022, 12, true, true)
}
