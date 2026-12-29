package meshph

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
	mpypbStyleBritish  = "british"
	mpypbStyleNYC      = "nyc"
	mpypbStyleJapanese = "japanese"

	mpypbMatDefault   = "default"
	mpypbMatWeathered = "weathered"
	mpypbMatChrome    = "chrome"
	mpypbMatNight     = "night"

	mpypbDefaultMaterial = mpypbMatDefault
	mpypbDefaultWidth    = 1.05
	mpypbDefaultDepth    = 1.05
	mpypbDefaultHeight   = 2.45
	mpypbDefaultOpen     = 0.25
	mpypbDefaultLit      = true
	mpypbDefaultSeed     = int64(1)

	mpypbMinWidth  = 0.75
	mpypbMaxWidth  = 2.20
	mpypbMinDepth  = 0.75
	mpypbMaxDepth  = 2.20
	mpypbMinHeight = 1.95
	mpypbMaxHeight = 3.60
)

type mpypbOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mpypbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpypbResult struct {
	clikit.Result
	mpypbReport
}

func mpypbValidStyle(s string) bool {
	switch s {
	case mpypbStyleBritish, mpypbStyleNYC, mpypbStyleJapanese:
		return true
	default:
		return false
	}
}

func mpypbValidMaterial(m string) bool {
	switch m {
	case mpypbMatDefault, mpypbMatWeathered, mpypbMatChrome, mpypbMatNight:
		return true
	default:
		return false
	}
}

// mpypbStyles maps the -style values of gen mesh phonebooth that build the red K6 domed phone box, 1980s NYC folding-door payphone booth and green-frame Japanese telephone kiosk kiln gen mesh payphonebooth made, before it was merged into phonebooth, to that builder's own style names.
var mpypbStyles = map[string]string{"k6": mpypbStyleBritish, "nyc": mpypbStyleNYC, "green-kiosk": mpypbStyleJapanese}

// mpypbDoorDegrees is the angle in degrees that each style's door opens to at the builder's open fraction 1, so -door-angle d is the fraction d/mpypbDoorDegrees.
var mpypbDoorDegrees = map[string]float64{mpypbStyleBritish: 85, mpypbStyleNYC: 80, mpypbStyleJapanese: 85}

// mpypbOnly are the flags that only those styles read.
var mpypbOnly = []string{"material", "width", "depth"}

// mpypbFlags are those styles' own flags.
type mpypbFlags struct {
	material string
	width    float64
	depth    float64
}

func (f *mpypbFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.material, "material", mpypbDefaultMaterial, "with -style k6, nyc or green-kiosk, material `preset`: default, weathered, chrome, or night")
	fs.Float64Var(&f.width, "width", mpypbDefaultWidth, "with -style k6, nyc or green-kiosk, overall booth `width` in meters (0.75..2.20)")
	fs.Float64Var(&f.depth, "depth", mpypbDefaultDepth, "with -style k6, nyc or green-kiosk, overall booth `depth` in meters (0.75..2.20)")
}

// mpypbArgs are the phone booth flags those styles read besides their own.
type mpypbArgs struct {
	style     string
	height    float64
	doorAngle float64
	lit       bool
	seed      int64
	out       string
	asJSON    bool
	flags     mpypbFlags
}

// mpypbRun builds -style k6, nyc or green-kiosk with that builder's own defaults for the flags left unset: -height 2.45, the door a quarter open (21.25 degrees for k6 and green-kiosk, 20 for nyc), -lit and -seed 1; -height takes 1.95 to 3.60 meters and -door-angle 0 to 85 degrees, 80 for nyc, with them.
func mpypbRun(a *clikit.IO, set map[string]bool, v mpypbArgs) error {
	for _, name := range []string{"body-color", "glass-color", "glow-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	styleNorm := mpypbStyles[v.style]
	material, width, depth := v.flags.material, v.flags.width, v.flags.depth
	height := mpypbDefaultHeight
	if set["height"] {
		height = v.height
	}
	lit := mpypbDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := mpypbDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	open := mpypbDefaultOpen
	maxDeg := mpypbDoorDegrees[styleNorm]
	if set["door-angle"] {
		if math.IsNaN(v.doorAngle) || math.IsInf(v.doorAngle, 0) || v.doorAngle < 0 || v.doorAngle > maxDeg {
			return clikit.Usagef("-door-angle must be in [0, %v] with -style %s, got %v", maxDeg, v.style, v.doorAngle)
		}
		open = v.doorAngle / maxDeg
	}

	matNorm := strings.ToLower(strings.TrimSpace(material))
	if !mpypbValidMaterial(matNorm) {
		return clikit.Usagef("-material must be default, weathered, chrome, or night, got %q", material)
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mpypbMinWidth || width > mpypbMaxWidth {
		return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", mpypbMinWidth, mpypbMaxWidth, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mpypbMinDepth || depth > mpypbMaxDepth {
		return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", mpypbMinDepth, mpypbMaxDepth, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mpypbMinHeight || height > mpypbMaxHeight {
		return clikit.Usagef("-height must be finite and in [%.2f, %.2f] with -style %s, got %v", mpypbMinHeight, mpypbMaxHeight, v.style, height)
	}

	opts := mpypbOptions{
		Style:    styleNorm,
		Material: matNorm,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Open:     open,
		Lit:      lit,
		Seed:     seed,
	}

	rep, err := mpypbWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mpypbResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshphonebooth"},
		mpypbReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mpypbRNG struct {
	state uint64
}

func mpypbNewRNG(seed int64) *mpypbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpypbRNG{state: s}
}

func (r *mpypbRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mpypbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpypbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mpypbTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mpypbIdentity() mpypbTransform {
	return mpypbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mpypbTranslate(x, y, z float64) mpypbTransform {
	t := mpypbIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mpypbRotX(rad float64) mpypbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpypbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mpypbRotY(rad float64) mpypbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpypbTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mpypbRotZ(rad float64) mpypbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpypbTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mpypbTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mpypbTransform) point(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mpypbTransform) mul(o mpypbTransform) mpypbTransform {
	return mpypbTransform{
		pos:   t.point(o.pos[0], o.pos[1], o.pos[2]),
		right: t.vec(o.right[0], o.right[1], o.right[2]),
		up:    t.vec(o.up[0], o.up[1], o.up[2]),
		fwd:   t.vec(o.fwd[0], o.fwd[1], o.fwd[2]),
	}
}

func mpypbNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mpypbCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpypbSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

// -----------------------------------------------------------------------------
// Submesh & primitive geometry builders
// -----------------------------------------------------------------------------

type mpypbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpypbSubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	nn := mpypbNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpypbSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uScale, 0)
	i2 := m.addVertex(p2, n, uScale, vScale)
	i3 := m.addVertex(p3, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox adds an axis-aligned box centered at the transform origin with full extents (sx, sy, sz).
func (m *mpypbSubmesh) addBox(t mpypbTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) [3]float64 { return t.point(x, y, z) }
	nv := func(x, y, z float64) [3]float64 { return mpypbNormalize(t.vec(x, y, z)) }

	// +Z front
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), nv(0, 0, 1), sx, sy)
	// -Z back
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), nv(0, 0, -1), sx, sy)
	// +X right
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), nv(1, 0, 0), sz, sy)
	// -X left
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), nv(-1, 0, 0), sz, sy)
	// +Y top
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), nv(0, 1, 0), sx, sz)
	// -Y bottom
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), nv(0, -1, 0), sx, sz)
}

// addCylinder adds a Y-axis cylinder centered at the transform origin with height h.
func (m *mpypbSubmesh) addCylinder(t mpypbTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	hy := h * 0.5
	slope := (rBot - rTop) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := t.point(rBot*c0, -hy, rBot*s0)
		p10 := t.point(rBot*c1, -hy, rBot*s1)
		p11 := t.point(rTop*c1, hy, rTop*s1)
		p01 := t.point(rTop*c0, hy, rTop*s0)

		n0 := mpypbNormalize(t.vec(c0, slope, s0))
		n1 := mpypbNormalize(t.vec(c1, slope, s1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := m.addVertex(p00, n0, u0, 0)
		i1 := m.addVertex(p10, n1, u1, 0)
		i2 := m.addVertex(p11, n1, u1, h)
		i3 := m.addVertex(p01, n0, u0, h)
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
	}
	if capTop && rTop > 1e-6 {
		nTop := mpypbNormalize(t.vec(0, 1, 0))
		center := m.addVertex(t.point(0, hy, 0), nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(t.point(rTop*c, hy, rTop*s), nTop, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[next], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		nBot := mpypbNormalize(t.vec(0, -1, 0))
		center := m.addVertex(t.point(0, -hy, 0), nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(t.point(rBot*c, -hy, rBot*s), nBot, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[i], ring[next])
		}
	}
}

// addVaultDome adds a rectangular-plan vaulted dome (as on a K6 telephone box) rising by riseY above the transform origin.
func (m *mpypbSubmesh) addVaultDome(t mpypbTransform, sx, sz, riseY float64, gridX, gridZ int) {
	if sx <= 1e-6 || sz <= 1e-6 || riseY <= 1e-6 {
		return
	}
	if gridX < 4 {
		gridX = 4
	}
	if gridZ < 4 {
		gridZ = 4
	}
	hx, hz := sx*0.5, sz*0.5
	eval := func(u, v float64) ([3]float64, [3]float64) {
		// u, v in [-1, 1]; dome profile blends barrel vaults in X and Z.
		cx := math.Cos(u * math.Pi * 0.5)
		cz := math.Cos(v * math.Pi * 0.5)
		sxP := math.Sin(u * math.Pi * 0.5)
		szP := math.Sin(v * math.Pi * 0.5)
		px := u * hx
		pz := v * hz
		py := riseY * math.Pow(cx*cz, 0.72)
		// Analytical partial derivatives for smooth normals.
		base := math.Max(cx*cz, 1e-5)
		dydu := -riseY * 0.72 * math.Pow(base, -0.28) * (math.Pi * 0.5) * sxP * cz
		dydv := -riseY * 0.72 * math.Pow(base, -0.28) * (math.Pi * 0.5) * cx * szP
		tx := [3]float64{hx, dydu, 0}
		tz := [3]float64{0, dydv, hz}
		n := mpypbNormalize(mpypbCross(tz, tx))
		return t.point(px, py, pz), mpypbNormalize(t.vec(n[0], n[1], n[2]))
	}

	cols := gridX + 1
	rows := gridZ + 1
	verts := make([]uint32, cols*rows)
	for iz := 0; iz <= gridZ; iz++ {
		vz := float64(iz) / float64(gridZ)
		v := -1.0 + 2.0*vz
		for ix := 0; ix <= gridX; ix++ {
			ux := float64(ix) / float64(gridX)
			u := -1.0 + 2.0*ux
			p, n := eval(u, v)
			verts[iz*cols+ix] = m.addVertex(p, n, ux, vz)
		}
	}
	for iz := 0; iz < gridZ; iz++ {
		for ix := 0; ix < gridX; ix++ {
			a := verts[iz*cols+ix]
			b := verts[iz*cols+ix+1]
			c := verts[(iz+1)*cols+ix+1]
			d := verts[(iz+1)*cols+ix]
			m.indices = append(m.indices, a, d, c, a, c, b)
		}
	}
}

// addTube sweeps a circular cross-section along a polyline (used for the armored handset cord).
func (m *mpypbSubmesh) addTube(points [][3]float64, radius float64, segs int) {
	if len(points) < 2 || radius <= 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	rings := make([][]uint32, len(points))
	for i, p := range points {
		var tangent [3]float64
		switch {
		case i == 0:
			tangent = mpypbNormalize(mpypbSub(points[1], points[0]))
		case i == len(points)-1:
			tangent = mpypbNormalize(mpypbSub(points[i], points[i-1]))
		default:
			tangent = mpypbNormalize(mpypbSub(points[i+1], points[i-1]))
		}
		ref := [3]float64{0, 0, 1}
		if math.Abs(tangent[2]) > 0.9 {
			ref = [3]float64{1, 0, 0}
		}
		binorm := mpypbNormalize(mpypbCross(tangent, ref))
		norm := mpypbNormalize(mpypbCross(binorm, tangent))

		ring := make([]uint32, segs)
		vCoord := float64(i) / float64(len(points)-1)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(ang), math.Sin(ang)
			dir := [3]float64{
				norm[0]*c + binorm[0]*sn,
				norm[1]*c + binorm[1]*sn,
				norm[2]*c + binorm[2]*sn,
			}
			pos := [3]float64{
				p[0] + dir[0]*radius,
				p[1] + dir[1]*radius,
				p[2] + dir[2]*radius,
			}
			ring[s] = m.addVertex(pos, dir, float64(s)/float64(segs), vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < len(rings)-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			m.indices = append(m.indices, r0[s], r1[sn], r1[s], r0[s], r0[sn], r1[sn])
		}
	}
}

// -----------------------------------------------------------------------------
// Booth builder container & style/material palettes
// -----------------------------------------------------------------------------

type mpypbBuilder struct {
	frame     *mpypbSubmesh
	trim      *mpypbSubmesh
	base      *mpypbSubmesh
	glass     *mpypbSubmesh
	payphone  *mpypbSubmesh
	chrome    *mpypbSubmesh
	directory *mpypbSubmesh
	lamp      *mpypbSubmesh
	sign      *mpypbSubmesh
}

func mpypbNewBuilder() *mpypbBuilder {
	return &mpypbBuilder{
		frame:     &mpypbSubmesh{},
		trim:      &mpypbSubmesh{},
		base:      &mpypbSubmesh{},
		glass:     &mpypbSubmesh{},
		payphone:  &mpypbSubmesh{},
		chrome:    &mpypbSubmesh{},
		directory: &mpypbSubmesh{},
		lamp:      &mpypbSubmesh{},
		sign:      &mpypbSubmesh{},
	}
}

func (b *mpypbBuilder) allSubmeshes() []*mpypbSubmesh {
	return []*mpypbSubmesh{
		b.frame, b.trim, b.base, b.glass, b.payphone, b.chrome, b.directory, b.lamp, b.sign,
	}
}

type mpypbPalette struct {
	frame     scenemodel.Material
	trim      scenemodel.Material
	base      scenemodel.Material
	glass     scenemodel.Material
	payphone  scenemodel.Material
	chrome    scenemodel.Material
	directory scenemodel.Material
	lamp      scenemodel.Material
	sign      scenemodel.Material
}

func mpypbClamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mpypbBuildPalette(style, preset string, lit bool) mpypbPalette {
	var p mpypbPalette
	switch style {
	case mpypbStyleNYC:
		p.frame = scenemodel.Material{
			Name:      "booth_nyc_anodized_aluminum",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.84,
		}
		p.trim = scenemodel.Material{
			Name:      "booth_nyc_bell_blue_fascia",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.24, Z: 0.54, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.22,
		}
		p.base = scenemodel.Material{
			Name:      "booth_nyc_terrazzo_deck",
			BaseColor: math3d.Vec4{X: 0.25, Y: 0.26, Z: 0.28, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.10,
		}
		p.glass = scenemodel.Material{
			Name:         "booth_nyc_tempered_glass",
			BaseColor:    math3d.Vec4{X: 0.78, Y: 0.88, Z: 0.93, W: 0.32},
			Roughness:    0.08,
			Metallic:     0.04,
			Transmission: 0.74,
			IOR:          1.50,
			AlphaMode:    render3d.AlphaBlend,
			DoubleSided:  true,
		}
		p.payphone = scenemodel.Material{
			Name:      "booth_nyc_coin_box",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.20, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.48,
		}
		p.directory = scenemodel.Material{
			Name:      "booth_nyc_yellow_pages",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.16, W: 1.0},
			Roughness: 0.76,
			Metallic:  0.02,
		}
	case mpypbStyleJapanese:
		p.frame = scenemodel.Material{
			Name:      "booth_jp_green_frame",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.46, Z: 0.32, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.34,
		}
		p.trim = scenemodel.Material{
			Name:      "booth_jp_ivory_fascia",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.88, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.12,
		}
		p.base = scenemodel.Material{
			Name:      "booth_jp_concrete_curb",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.46, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.04,
		}
		p.glass = scenemodel.Material{
			Name:         "booth_jp_clear_glass",
			BaseColor:    math3d.Vec4{X: 0.82, Y: 0.94, Z: 0.92, W: 0.28},
			Roughness:    0.06,
			Metallic:     0.03,
			Transmission: 0.78,
			IOR:          1.50,
			AlphaMode:    render3d.AlphaBlend,
			DoubleSided:  true,
		}
		p.payphone = scenemodel.Material{
			Name:      "booth_jp_green_payphone",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.48, Z: 0.30, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.18,
		}
		p.directory = scenemodel.Material{
			Name:      "booth_jp_directory_book",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.44, Z: 0.76, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.02,
		}
	default: // british K6
		p.frame = scenemodel.Material{
			Name:      "booth_k6_crimson_cast_iron",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.08, Z: 0.08, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.26,
		}
		p.trim = scenemodel.Material{
			Name:      "booth_k6_gold_crown_trim",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.22, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.76,
		}
		p.base = scenemodel.Material{
			Name:      "booth_k6_granite_plinth",
			BaseColor: math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.22, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.05,
		}
		p.glass = scenemodel.Material{
			Name:         "booth_k6_mullioned_glass",
			BaseColor:    math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.92, W: 0.34},
			Roughness:    0.10,
			Metallic:     0.03,
			Transmission: 0.70,
			IOR:          1.50,
			AlphaMode:    render3d.AlphaBlend,
			DoubleSided:  true,
		}
		p.payphone = scenemodel.Material{
			Name:      "booth_k6_black_coin_box",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.34,
		}
		p.directory = scenemodel.Material{
			Name:      "booth_k6_directory_book",
			BaseColor: math3d.Vec4{X: 0.20, Y: 0.34, Z: 0.56, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.02,
		}
	}

	p.chrome = scenemodel.Material{
		Name:      "booth_chrome_hardware",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
		Roughness: 0.16,
		Metallic:  0.94,
	}

	var lampEm, signEm math3d.Vec3
	lampCol := math3d.Vec4{X: 0.92, Y: 0.90, Z: 0.84, W: 1.0}
	signCol := math3d.Vec4{X: 0.94, Y: 0.93, Z: 0.88, W: 1.0}
	if style == mpypbStyleJapanese {
		lampCol = math3d.Vec4{X: 0.90, Y: 0.96, Z: 0.94, W: 1.0}
		signCol = math3d.Vec4{X: 0.86, Y: 0.96, Z: 0.90, W: 1.0}
	} else if style == mpypbStyleNYC {
		lampCol = math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.98, W: 1.0}
		signCol = math3d.Vec4{X: 0.88, Y: 0.93, Z: 0.98, W: 1.0}
	}

	if lit {
		switch style {
		case mpypbStyleNYC:
			lampEm = math3d.Vec3{X: 1.75, Y: 1.85, Z: 2.05}
			signEm = math3d.Vec3{X: 1.35, Y: 1.55, Z: 1.95}
		case mpypbStyleJapanese:
			lampEm = math3d.Vec3{X: 1.70, Y: 1.95, Z: 1.85}
			signEm = math3d.Vec3{X: 1.15, Y: 1.85, Z: 1.45}
		default:
			lampEm = math3d.Vec3{X: 2.15, Y: 1.78, Z: 1.15}
			signEm = math3d.Vec3{X: 1.85, Y: 1.62, Z: 1.18}
		}
	}

	// Apply material preset modifiers.
	switch preset {
	case mpypbMatWeathered:
		p.frame.BaseColor.X = mpypbClamp01(p.frame.BaseColor.X*0.78 + 0.08)
		p.frame.BaseColor.Y = mpypbClamp01(p.frame.BaseColor.Y*0.78 + 0.07)
		p.frame.BaseColor.Z = mpypbClamp01(p.frame.BaseColor.Z*0.78 + 0.06)
		p.frame.Roughness = mpypbClamp01(p.frame.Roughness + 0.34)
		p.frame.Metallic = mpypbClamp01(p.frame.Metallic * 0.72)
		p.trim.Roughness = mpypbClamp01(p.trim.Roughness + 0.28)
		p.chrome.Roughness = 0.42
		p.chrome.Metallic = 0.72
		p.glass.Roughness = 0.28
		p.glass.BaseColor.W = 0.46
	case mpypbMatChrome:
		p.frame.BaseColor = math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.88, W: 1.0}
		p.frame.Roughness = 0.14
		p.frame.Metallic = 0.94
		p.trim.Roughness = 0.16
		p.trim.Metallic = 0.90
		p.glass.BaseColor = math3d.Vec4{X: 0.62, Y: 0.72, Z: 0.80, W: 0.36}
	case mpypbMatNight:
		p.frame.BaseColor.X *= 0.72
		p.frame.BaseColor.Y *= 0.72
		p.frame.BaseColor.Z *= 0.76
		p.trim.BaseColor.X *= 0.75
		p.trim.BaseColor.Y *= 0.75
		p.trim.BaseColor.Z *= 0.80
		if lit {
			lampEm = math3d.Vec3{X: lampEm.X * 1.45, Y: lampEm.Y * 1.45, Z: lampEm.Z * 1.45}
			signEm = math3d.Vec3{X: signEm.X * 1.50, Y: signEm.Y * 1.50, Z: signEm.Z * 1.50}
		}
	}

	p.lamp = scenemodel.Material{
		Name:      "booth_ceiling_lamp",
		BaseColor: lampCol,
		Roughness: 0.22,
		Metallic:  0.02,
		Emissive:  lampEm,
	}
	p.sign = scenemodel.Material{
		Name:      "booth_transom_sign",
		BaseColor: signCol,
		Roughness: 0.24,
		Metallic:  0.04,
		Emissive:  signEm,
	}
	return p
}

// -----------------------------------------------------------------------------
// Shared glazing panel & interior payphone assembly
// -----------------------------------------------------------------------------

// mpypbAddMullionedWindow builds a glazed opening with outer frame, horizontal/vertical muntins, and glass pane.
// The panel lies in the local XY plane centered at t's origin, spanning [-w/2, w/2] x [-h/2, h/2] with thickness thick.
func mpypbAddMullionedWindow(b *mpypbBuilder, t mpypbTransform, w, h, thick, barW float64, cols, rows int) {
	if w <= 1e-4 || h <= 1e-4 {
		return
	}
	// Glass sheet.
	b.glass.addBox(t, w-barW*0.5, h-barW*0.5, thick*0.28)
	// Perimeter rails.
	b.frame.addBox(t.mul(mpypbTranslate(0, h*0.5-barW*0.5, 0)), w, barW, thick)
	b.frame.addBox(t.mul(mpypbTranslate(0, -h*0.5+barW*0.5, 0)), w, barW, thick)
	b.frame.addBox(t.mul(mpypbTranslate(-w*0.5+barW*0.5, 0, 0)), barW, h, thick)
	b.frame.addBox(t.mul(mpypbTranslate(w*0.5-barW*0.5, 0, 0)), barW, h, thick)

	innerW := w - barW*2
	innerH := h - barW*2
	muntinT := barW * 0.62
	muntinD := thick * 0.72
	// Vertical mullions.
	if cols > 1 {
		for c := 1; c < cols; c++ {
			frac := float64(c) / float64(cols)
			// K6-style narrower outer panes when cols == 3.
			if cols == 3 {
				if c == 1 {
					frac = 0.24
				} else {
					frac = 0.76
				}
			}
			x := -innerW*0.5 + innerW*frac
			b.frame.addBox(t.mul(mpypbTranslate(x, 0, 0)), muntinT, innerH, muntinD)
		}
	}
	// Horizontal glazing bars.
	if rows > 1 {
		for r := 1; r < rows; r++ {
			y := -innerH*0.5 + innerH*(float64(r)/float64(rows))
			b.frame.addBox(t.mul(mpypbTranslate(0, y, 0)), innerW, muntinT, muntinD)
		}
	}
}

// mpypbBuildInterior constructs the interior coin-box payphone, keypad, handset, armored cord, directory shelf, and ceiling lamp.
func mpypbBuildInterior(b *mpypbBuilder, opts mpypbOptions, floorY, ceilY, backWallZ float64, rng *mpypbRNG) {
	w := opts.Width
	// Ergonomic phone mount height scaled smoothly with booth height.
	phoneY := floorY + math.Min(1.36, (ceilY-floorY)*0.60)
	phoneW := math.Min(0.27, w*0.30)
	phoneH := 0.40
	phoneD := 0.16
	phoneZ := backWallZ + phoneD*0.5 + 0.015

	// Back mounting plate on rear wall.
	b.trim.addBox(mpypbTranslate(0, phoneY, backWallZ+0.012), phoneW*1.28, phoneH*1.22, 0.022)

	// Main cast-metal payphone body.
	b.payphone.addBox(mpypbTranslate(0, phoneY, phoneZ), phoneW, phoneH, phoneD)
	// Upper protective beveled hood / coin housing top.
	b.payphone.addBox(mpypbTranslate(0, phoneY+phoneH*0.5+0.018, phoneZ+0.012), phoneW*1.04, 0.036, phoneD*1.12)
	// Chrome top faceplate bezel.
	b.chrome.addBox(mpypbTranslate(0, phoneY+phoneH*0.24, phoneZ+phoneD*0.5+0.008), phoneW*0.82, phoneH*0.34, 0.014)

	// Coin slot assembly on upper right.
	coinX := phoneW * 0.24
	coinY := phoneY + phoneH*0.30
	b.chrome.addBox(mpypbTranslate(coinX, coinY, phoneZ+phoneD*0.5+0.018), 0.044, 0.064, 0.014)
	b.payphone.addBox(mpypbTranslate(coinX, coinY, phoneZ+phoneD*0.5+0.026), 0.008, 0.032, 0.006)
	// Coin release lever beside keypad.
	b.chrome.addBox(mpypbTranslate(phoneW*0.31, phoneY-0.01, phoneZ+phoneD*0.5+0.016), 0.024, 0.032, 0.016)

	// Instruction plaque / card slot (Japanese style adds an IC/telecard reader slot).
	b.directory.addBox(mpypbTranslate(-phoneW*0.08, phoneY+phoneH*0.28, phoneZ+phoneD*0.5+0.017), phoneW*0.44, 0.068, 0.008)
	if opts.Style == mpypbStyleJapanese {
		b.chrome.addBox(mpypbTranslate(phoneW*0.22, phoneY+0.05, phoneZ+phoneD*0.5+0.018), 0.062, 0.018, 0.012)
	}

	// 3x4 metallic push-button keypad.
	keyCols, keyRows := 3, 4
	keyPitchX, keyPitchY := 0.028, 0.026
	keyStartX := -float64(keyCols-1) * 0.5 * keyPitchX
	keyStartY := phoneY + 0.025
	for r := 0; r < keyRows; r++ {
		for c := 0; c < keyCols; c++ {
			kx := keyStartX + float64(c)*keyPitchX
			ky := keyStartY - float64(r)*keyPitchY
			b.chrome.addBox(mpypbTranslate(kx, ky, phoneZ+phoneD*0.5+0.012), 0.019, 0.018, 0.014)
		}
	}

	// Lower coin-return hopper pocket and hinged chrome flap.
	b.payphone.addBox(mpypbTranslate(0, phoneY-phoneH*0.33, phoneZ+phoneD*0.5+0.010), phoneW*0.54, 0.088, 0.022)
	b.chrome.addBox(mpypbTranslate(0, phoneY-phoneH*0.34, phoneZ+phoneD*0.5+0.022), phoneW*0.38, 0.058, 0.010)

	// Hook-switch cradle on the left side of the phone housing.
	cradleX := -phoneW*0.5 - 0.024
	cradleY := phoneY + phoneH*0.18
	cradleZ := phoneZ + 0.01
	b.chrome.addBox(mpypbTranslate(cradleX, cradleY, cradleZ), 0.048, 0.022, 0.044)
	b.chrome.addBox(mpypbTranslate(cradleX-0.018, cradleY+0.016, cradleZ), 0.014, 0.032, 0.038)

	// Contoured G-style handset resting on the cradle.
	handsetX := cradleX - 0.016
	handsetY := phoneY + 0.04
	handsetZ := cradleZ + 0.015
	// Grip spine.
	b.payphone.addBox(mpypbTranslate(handsetX, handsetY, handsetZ), 0.030, 0.19, 0.034)
	// Earpiece cup (upper) & mouthpiece cup (lower).
	earT := mpypbTranslate(handsetX+0.024, handsetY+0.082, handsetZ).mul(mpypbRotZ(-math.Pi * 0.5))
	mouthT := mpypbTranslate(handsetX+0.024, handsetY-0.082, handsetZ).mul(mpypbRotZ(-math.Pi * 0.5))
	b.payphone.addCylinder(earT, 0.028, 0.032, 0.042, 12, true, true)
	b.payphone.addCylinder(mouthT, 0.026, 0.030, 0.042, 12, true, true)

	// Armored flexible metal cord looping from bottom of phone housing to handset mouthpiece.
	cordAnchor := [3]float64{-phoneW * 0.24, phoneY - phoneH*0.5, phoneZ + 0.02}
	cordEnd := [3]float64{handsetX, handsetY - 0.095, handsetZ}
	cordDip := 0.22 + rng.rangeF(-0.02, 0.03)
	cordPts := make([][3]float64, 15)
	for i := range cordPts {
		u := float64(i) / float64(len(cordPts)-1)
		sag := math.Sin(u*math.Pi) * cordDip
		bowZ := math.Sin(u*math.Pi) * 0.055
		cordPts[i] = [3]float64{
			cordAnchor[0]*(1-u) + cordEnd[0]*u,
			cordAnchor[1]*(1-u) + cordEnd[1]*u - sag,
			cordAnchor[2]*(1-u) + cordEnd[2]*u + bowZ,
		}
	}
	b.chrome.addTube(cordPts, 0.0085, 8)

	// Interior writing & directory shelf beneath the payphone.
	shelfY := phoneY - phoneH*0.5 - 0.24
	shelfW := math.Min(w-0.22, 0.72)
	shelfD := 0.26
	shelfZ := backWallZ + shelfD*0.5 + 0.01
	b.payphone.addBox(mpypbTranslate(0, shelfY, shelfZ), shelfW, 0.026, shelfD)
	// Front lip retainer.
	b.trim.addBox(mpypbTranslate(0, shelfY+0.016, backWallZ+shelfD+0.006), shelfW, 0.022, 0.016)
	// Angled support brackets.
	for _, side := range []float64{-1, 1} {
		bx := side * (shelfW*0.5 - 0.05)
		b.trim.addBox(mpypbTranslate(bx, shelfY-0.065, backWallZ+0.08), 0.022, 0.12, 0.14)
	}

	// Bound telephone directory book resting on the shelf with deterministic seed offset.
	bookOffX := rng.rangeF(-0.10, 0.12)
	bookYaw := rng.rangeF(-0.14, 0.14)
	bookW, bookH, bookD := 0.21, 0.044, 0.18
	bookT := mpypbTranslate(bookOffX, shelfY+0.013+bookH*0.5, shelfZ+0.01).mul(mpypbRotY(bookYaw))
	b.directory.addBox(bookT, bookW, bookH, bookD)
	// Spine band on the directory book.
	b.trim.addBox(bookT.mul(mpypbTranslate(-bookW*0.5+0.008, 0, 0)), 0.016, bookH*1.02, bookD*1.01)

	// Interior ceiling lamp housing and glowing diffuser.
	lampW := math.Min(0.28, w*0.28)
	b.trim.addBox(mpypbTranslate(0, ceilY-0.016, 0), lampW*1.12, 0.030, lampW*1.12)
	b.lamp.addBox(mpypbTranslate(0, ceilY-0.042, 0), lampW, 0.026, lampW)
}

// -----------------------------------------------------------------------------
// Style 1: Classic British Red K6 Domed Cast-Iron Phone Box
// -----------------------------------------------------------------------------

func mpypbBuildBritish(b *mpypbBuilder, opts mpypbOptions, rng *mpypbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	hx, hz := w*0.5, d*0.5

	// Heavy stepped granite base plinth + tiled interior floor.
	plinthH := 0.12
	b.base.addBox(mpypbTranslate(0, plinthH*0.42, 0), w+0.06, plinthH*0.84, d+0.06)
	b.base.addBox(mpypbTranslate(0, plinthH*0.92, 0), w+0.01, plinthH*0.16, d+0.01)
	floorY := plinthH

	// Roof zone heights: cornice frieze (with transom signs) + vaulted K6 dome.
	domeH := math.Min(0.28, h*0.12)
	friezeH := 0.24
	bodyTopY := h - domeH - friezeH
	bodyH := bodyTopY - floorY
	postW := 0.095

	// Four fluted cast-iron corner pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hx - postW*0.5)
			pz := sz * (hz - postW*0.5)
			b.frame.addBox(mpypbTranslate(px, floorY+bodyH*0.5, pz), postW, bodyH, postW)
			// Base & capital collar moldings.
			b.frame.addBox(mpypbTranslate(px, floorY+0.05, pz), postW*1.14, 0.10, postW*1.14)
			b.frame.addBox(mpypbTranslate(px, bodyTopY-0.035, pz), postW*1.14, 0.07, postW*1.14)
		}
	}

	// Solid paneled cast-iron rear wall (-Z) with recessed panel framing and upper ventilation louvers.
	rearW := w - postW*2 + 0.02
	rearZ := -hz + 0.035
	b.frame.addBox(mpypbTranslate(0, floorY+bodyH*0.5, rearZ), rearW, bodyH, 0.055)
	// Decorative raised molding rails on rear interior/exterior.
	b.frame.addBox(mpypbTranslate(0, floorY+0.36, rearZ), rearW*0.96, 0.045, 0.072)
	for i := 0; i < 4; i++ {
		ly := bodyTopY - 0.10 - float64(i)*0.038
		b.trim.addBox(mpypbTranslate(0, ly, -hz+0.008), rearW*0.62, 0.014, 0.020)
	}

	// Left (-X) and Right (+X) side walls: lower cast-iron kickplate + K6 3x6 mullioned glass window.
	kickH := 0.34
	winH := bodyH - kickH - 0.04
	sideSpan := d - postW*2
	for _, side := range []float64{-1, 1} {
		wx := side * (hx - 0.032)
		b.frame.addBox(mpypbTranslate(wx, floorY+kickH*0.5, 0), 0.052, kickH, sideSpan+0.02)
		winT := mpypbTranslate(wx, floorY+kickH+winH*0.5+0.02, 0).mul(mpypbRotY(math.Pi * 0.5))
		mpypbAddMullionedWindow(b, winT, sideSpan, winH, 0.046, 0.030, 3, 6)
	}

	// Front (+Z) hinged glazed K6 entrance door.
	doorW := w - postW*2 - 0.02
	doorH := bodyH - 0.02
	hingeX := -doorW * 0.5
	hingeZ := hz - 0.032
	// Swing outward around the left jamb (-X, +Z) by up to 85 degrees.
	swingRad := -opts.Open * (85.0 * math.Pi / 180.0)
	doorRoot := mpypbTranslate(hingeX, floorY, hingeZ).mul(mpypbRotY(swingRad))

	// Lower door kickplate.
	b.frame.addBox(doorRoot.mul(mpypbTranslate(doorW*0.5, kickH*0.5, 0)), doorW, kickH, 0.048)
	// Upper 3x6 mullioned glass door panel.
	doorWinH := doorH - kickH - 0.02
	doorWinT := doorRoot.mul(mpypbTranslate(doorW*0.5, kickH+doorWinH*0.5+0.01, 0))
	mpypbAddMullionedWindow(b, doorWinT, doorW, doorWinH, 0.046, 0.030, 3, 6)
	// Exterior & interior vertical brass/chrome pull handles.
	handleX := doorW - 0.075
	handleY := 1.06
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(handleX, handleY, 0.052)), 0.020, 0.24, 0.018)
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(handleX, handleY+0.10, 0.036)), 0.020, 0.018, 0.032)
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(handleX, handleY-0.10, 0.036)), 0.020, 0.018, 0.032)
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(handleX, handleY, -0.046)), 0.018, 0.20, 0.016)
	// Three door hinge barrels along the left jamb.
	for _, frac := range []float64{0.18, 0.50, 0.82} {
		b.chrome.addCylinder(mpypbTranslate(hingeX, floorY+doorH*frac, hingeZ+0.028), 0.013, 0.013, 0.065, 10, true, true)
	}

	// Cornice frieze with backlit "TELEPHONE" transom sign panels and crown medallions on all four faces.
	friezeMidY := bodyTopY + friezeH*0.5
	b.frame.addBox(mpypbTranslate(0, bodyTopY+0.022, 0), w+0.04, 0.044, d+0.04)
	b.frame.addBox(mpypbTranslate(0, friezeMidY, 0), w-0.01, friezeH, d-0.01)
	b.frame.addBox(mpypbTranslate(0, bodyTopY+friezeH-0.018, 0), w+0.05, 0.038, d+0.05)

	// Four backlit transom sign recesses + gold crown relief medallions above each sign.
	signH := friezeH * 0.44
	for _, face := range []struct {
		t    mpypbTransform
		span float64
	}{
		{mpypbTranslate(0, friezeMidY-0.01, hz+0.004), w * 0.68},
		{mpypbTranslate(0, friezeMidY-0.01, -hz-0.004).mul(mpypbRotY(math.Pi)), w * 0.68},
		{mpypbTranslate(hx+0.004, friezeMidY-0.01, 0).mul(mpypbRotY(math.Pi * 0.5)), d * 0.68},
		{mpypbTranslate(-hx-0.004, friezeMidY-0.01, 0).mul(mpypbRotY(-math.Pi * 0.5)), d * 0.68},
	} {
		b.sign.addBox(face.t, face.span, signH, 0.018)
		// Subtle lettering bars across the backlit transom glass.
		b.frame.addBox(face.t.mul(mpypbTranslate(0, 0, 0.010)), face.span*0.76, signH*0.18, 0.006)
		// Decorative Tudor crown medallion above transom.
		b.trim.addBox(face.t.mul(mpypbTranslate(0, signH*0.86, 0.008)), 0.085, 0.055, 0.016)
	}

	// Vaulted K6 cast-iron dome with four corner ridge ribs.
	domeBaseY := bodyTopY + friezeH
	b.frame.addVaultDome(mpypbTranslate(0, domeBaseY, 0), w+0.02, d+0.02, domeH, 10, 10)
	// Decorative crest finial cap at dome apex.
	b.frame.addBox(mpypbTranslate(0, domeBaseY+domeH-0.01, 0), 0.14, 0.026, 0.14)

	// Interior payphone unit, directory shelf, and ceiling lamp.
	mpypbBuildInterior(b, opts, floorY, bodyTopY, rearZ+0.028, rng)
}

// -----------------------------------------------------------------------------
// Style 2: 1980s NYC Aluminum & Glass Folding-Door Payphone Booth
// -----------------------------------------------------------------------------

func mpypbBuildNYC(b *mpypbBuilder, opts mpypbOptions, rng *mpypbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	hx, hz := w*0.5, d*0.5

	// Raised steel/terrazzo floor deck with chamfered entry threshold.
	floorY := 0.075
	b.base.addBox(mpypbTranslate(0, floorY*0.5, 0), w, floorY, d)
	b.chrome.addBox(mpypbTranslate(0, floorY+0.006, hz-0.025), w-0.08, 0.012, 0.05)

	canopyH := 0.24
	bodyTopY := h - canopyH
	bodyH := bodyTopY - floorY
	postW := 0.068

	// Brushed anodized aluminum corner extrusions.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.frame.addBox(mpypbTranslate(sx*(hx-postW*0.5), floorY+bodyH*0.5, sz*(hz-postW*0.5)), postW, bodyH, postW)
		}
	}

	// Rear acoustic perforated-steel panel (-Z) with blue accent header strip.
	rearZ := -hz + 0.028
	rearW := w - postW*2 + 0.01
	b.frame.addBox(mpypbTranslate(0, floorY+bodyH*0.5, rearZ), rearW, bodyH, 0.044)
	b.trim.addBox(mpypbTranslate(0, bodyTopY-0.12, rearZ+0.026), rearW*0.92, 0.14, 0.012)

	// Side walls: anodized aluminum kickplate, mid-height horizontal bumper rail, and 2-pane glass.
	kickH := 0.44
	winH := bodyH - kickH - 0.04
	sideSpan := d - postW*2
	for _, side := range []float64{-1, 1} {
		wx := side * (hx - 0.024)
		b.frame.addBox(mpypbTranslate(wx, floorY+kickH*0.5, 0), 0.040, kickH, sideSpan+0.01)
		// Mid-height exterior bumper rail.
		b.chrome.addBox(mpypbTranslate(wx+side*0.024, floorY+kickH+0.02, 0), 0.016, 0.042, sideSpan+0.02)
		winT := mpypbTranslate(wx, floorY+kickH+winH*0.5+0.02, 0).mul(mpypbRotY(math.Pi * 0.5))
		mpypbAddMullionedWindow(b, winT, sideSpan, winH, 0.036, 0.024, 1, 2)
	}

	// Overhead & bottom folding-door slide tracks along front (+Z).
	doorSpan := w - postW*2 - 0.01
	doorH := bodyH - 0.04
	doorZ := hz - 0.030
	b.chrome.addBox(mpypbTranslate(0, bodyTopY-0.022, doorZ), doorSpan+0.02, 0.034, 0.044)

	// Signature 1980s NYC bi-fold glazed door:
	// Leaf 1 hinges at left jamb (-doorSpan/2, doorZ) and folds inward (-Z) by angle theta;
	// Leaf 2 hinges at the far edge of Leaf 1 and folds back so its right edge slides along the front track.
	leafW := doorSpan * 0.5
	theta := opts.Open * (80.0 * math.Pi / 180.0)
	leftJambX := -doorSpan * 0.5

	// Leaf 1 transform: origin at left hinge, +X runs along leaf width.
	// Rotating by +theta around Y swings +X into -Z (inward into booth).
	leaf1Root := mpypbTranslate(leftJambX, floorY+0.01, doorZ).mul(mpypbRotY(theta))
	// Center knuckle hinge position in world coordinates.
	knuckleX := leftJambX + leafW*math.Cos(theta)
	knuckleZ := doorZ - leafW*math.Sin(theta)
	// Leaf 2 transform: origin at center knuckle, rotated by -theta so its right edge stays on z=doorZ.
	leaf2Root := mpypbTranslate(knuckleX, floorY+0.01, knuckleZ).mul(mpypbRotY(-theta))

	for idx, lRoot := range []mpypbTransform{leaf1Root, leaf2Root} {
		// Lower solid aluminum kickplate on each bi-fold leaf.
		b.frame.addBox(lRoot.mul(mpypbTranslate(leafW*0.5, kickH*0.5, 0)), leafW-0.008, kickH, 0.036)
		// Upper glazed panel on each bi-fold leaf.
		lWinH := doorH - kickH - 0.02
		lWinT := lRoot.mul(mpypbTranslate(leafW*0.5, kickH+lWinH*0.5+0.01, 0))
		mpypbAddMullionedWindow(b, lWinT, leafW-0.008, lWinH, 0.034, 0.022, 1, 2)
		if idx == 1 {
			// Exterior chrome vertical pull handle near the sliding edge of leaf 2.
			hxLocal := leafW - 0.06
			b.chrome.addBox(lRoot.mul(mpypbTranslate(hxLocal, 1.04, 0.042)), 0.018, 0.24, 0.016)
			b.chrome.addBox(lRoot.mul(mpypbTranslate(hxLocal, 1.14, 0.028)), 0.018, 0.016, 0.028)
			b.chrome.addBox(lRoot.mul(mpypbTranslate(hxLocal, 0.94, 0.028)), 0.018, 0.016, 0.028)
		}
	}
	// Center knuckle hinge pin connecting the two leaves.
	b.chrome.addCylinder(mpypbTranslate(knuckleX, floorY+doorH*0.5, knuckleZ), 0.011, 0.011, doorH*0.92, 8, true, true)

	// Flat cantilevered aluminum canopy fascia with wrap-around backlit transom sign panels.
	canopyMidY := bodyTopY + canopyH*0.5
	b.trim.addBox(mpypbTranslate(0, canopyMidY, 0), w+0.06, canopyH-0.006, d+0.06) // ends inside the cap and the lip
	// Brushed aluminum top rain cap & bottom soffit lip.
	b.frame.addBox(mpypbTranslate(0, h-0.016, 0), w+0.09, 0.032, d+0.09)
	b.frame.addBox(mpypbTranslate(0, bodyTopY+0.012, 0), w+0.07, 0.024, d+0.07)

	// Backlit wrap-around "PHONE" transom sign boxes on front, left, and right.
	signH := canopyH * 0.56
	for _, face := range []struct {
		t    mpypbTransform
		span float64
	}{
		{mpypbTranslate(0, canopyMidY, hz+0.034), w * 0.86},
		{mpypbTranslate(hx+0.034, canopyMidY, 0).mul(mpypbRotY(math.Pi * 0.5)), d * 0.82},
		{mpypbTranslate(-hx-0.034, canopyMidY, 0).mul(mpypbRotY(-math.Pi * 0.5)), d * 0.82},
	} {
		b.sign.addBox(face.t, face.span, signH, 0.016)
		// Bell-blue graphic stripe across the backlit sign.
		b.trim.addBox(face.t.mul(mpypbTranslate(0, -signH*0.28, 0.009)), face.span*0.92, signH*0.18, 0.006)
	}

	// Rooftop vent louver cap.
	b.frame.addBox(mpypbTranslate(0, h+0.022, 0), w*0.36, 0.044, d*0.36)

	// Interior payphone unit, directory shelf, and ceiling lamp.
	mpypbBuildInterior(b, opts, floorY, bodyTopY, rearZ+0.024, rng)
}

// -----------------------------------------------------------------------------
// Style 3: Japanese Street Green-Frame Glass Telephone Kiosk
// -----------------------------------------------------------------------------

func mpypbBuildJapanese(b *mpypbBuilder, opts mpypbOptions, rng *mpypbRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	hx, hz := w*0.5, d*0.5

	// Low concrete street curb + non-slip interior floor mat.
	floorY := 0.08
	b.base.addBox(mpypbTranslate(0, floorY*0.5, 0), w+0.04, floorY, d+0.04)
	b.payphone.addBox(mpypbTranslate(0, floorY+0.005, 0), w-0.14, 0.010, d-0.14)

	roofH := 0.24
	beaconH := 0.14
	bodyTopY := h - roofH - beaconH
	bodyH := bodyTopY - floorY
	postW := 0.056

	// Slim powder-coated green tubular steel corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.frame.addBox(mpypbTranslate(sx*(hx-postW*0.5), floorY+bodyH*0.5, sz*(hz-postW*0.5)), postW, bodyH, postW)
		}
	}

	// Full-height minimalist glass rear & side panels with low kickrail and frosted safety band.
	kickH := 0.16
	winH := bodyH - kickH - 0.03
	rearZ := -hz + 0.022
	rearSpan := w - postW*2
	b.frame.addBox(mpypbTranslate(0, floorY+kickH*0.5, rearZ), rearSpan+0.01, kickH, 0.036)
	mpypbAddMullionedWindow(b, mpypbTranslate(0, floorY+kickH+winH*0.5+0.015, rearZ), rearSpan, winH, 0.032, 0.020, 1, 2)
	// Interior vertical mounting spine on rear wall to support the green payphone unit.
	b.frame.addBox(mpypbTranslate(0, floorY+bodyH*0.5, rearZ+0.020), 0.34, bodyH*0.92, 0.028)

	sideSpan := d - postW*2
	for _, side := range []float64{-1, 1} {
		wx := side * (hx - 0.022)
		b.frame.addBox(mpypbTranslate(wx, floorY+kickH*0.5, 0), 0.036, kickH, sideSpan+0.01)
		winT := mpypbTranslate(wx, floorY+kickH+winH*0.5+0.015, 0).mul(mpypbRotY(math.Pi * 0.5))
		mpypbAddMullionedWindow(b, winT, sideSpan, winH, 0.032, 0.020, 1, 3)
		// Subtle frosted green safety stripe at eye/waist level.
		b.trim.addBox(mpypbTranslate(wx+side*0.014, floorY+1.05, 0), 0.008, 0.065, sideSpan-0.04)
	}

	// Front (+Z) swing-out full-glass green-framed door with long stainless push/pull bar.
	doorW := w - postW*2 - 0.015
	doorH := bodyH - 0.02
	hingeX := -doorW * 0.5
	hingeZ := hz - 0.022
	swingRad := -opts.Open * (85.0 * math.Pi / 180.0)
	doorRoot := mpypbTranslate(hingeX, floorY, hingeZ).mul(mpypbRotY(swingRad))

	b.frame.addBox(doorRoot.mul(mpypbTranslate(doorW*0.5, kickH*0.5, 0)), doorW, kickH, 0.036)
	dWinH := doorH - kickH - 0.02
	mpypbAddMullionedWindow(b, doorRoot.mul(mpypbTranslate(doorW*0.5, kickH+dWinH*0.5+0.01, 0)), doorW, dWinH, 0.032, 0.022, 1, 2)
	// Long vertical stainless push/pull bar on exterior & horizontal push bar on interior.
	barX := doorW - 0.085
	b.chrome.addCylinder(doorRoot.mul(mpypbTranslate(barX, 1.08, 0.044)), 0.011, 0.011, 0.52, 10, true, true)
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(barX, 1.30, 0.026)), 0.020, 0.020, 0.034)
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(barX, 0.86, 0.026)), 0.020, 0.020, 0.034)
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(doorW*0.5, 1.02, -0.036)), doorW*0.72, 0.028, 0.018)
	// Hydraulic top door closer arm.
	b.chrome.addBox(doorRoot.mul(mpypbTranslate(doorW*0.24, doorH-0.045, -0.026)), 0.16, 0.034, 0.026)

	// Overhanging flat kiosk roof with wide 4-sided backlit transom sign band ("TEL").
	roofMidY := bodyTopY + roofH*0.5
	b.frame.addBox(mpypbTranslate(0, bodyTopY+0.018, 0), w+0.12, 0.036, d+0.12)
	b.trim.addBox(mpypbTranslate(0, roofMidY, 0), w+0.10, roofH-0.04, d+0.10)
	b.frame.addBox(mpypbTranslate(0, bodyTopY+roofH-0.018, 0), w+0.14, 0.036, d+0.14)

	signH := roofH * 0.54
	for _, face := range []struct {
		t    mpypbTransform
		span float64
	}{
		{mpypbTranslate(0, roofMidY, hz+0.055), w * 0.92},
		{mpypbTranslate(0, roofMidY, -hz-0.055).mul(mpypbRotY(math.Pi)), w * 0.92},
		{mpypbTranslate(hx+0.055, roofMidY, 0).mul(mpypbRotY(math.Pi * 0.5)), d * 0.92},
		{mpypbTranslate(-hx-0.055, roofMidY, 0).mul(mpypbRotY(-math.Pi * 0.5)), d * 0.92},
	} {
		b.sign.addBox(face.t, face.span, signH, 0.014)
		// Green telephone emblem bar on backlit transom.
		b.frame.addBox(face.t.mul(mpypbTranslate(-face.span*0.30, 0, 0.009)), face.span*0.14, signH*0.52, 0.006)
		b.frame.addBox(face.t.mul(mpypbTranslate(face.span*0.10, 0, 0.009)), face.span*0.44, signH*0.22, 0.006)
	}

	// Rooftop glowing green-trimmed beacon sign box.
	beaconMidY := bodyTopY + roofH + beaconH*0.5
	b.frame.addBox(mpypbTranslate(0, beaconMidY, 0), w*0.42, beaconH, d*0.42)
	b.sign.addBox(mpypbTranslate(0, beaconMidY, 0), w*0.44, beaconH*0.64, d*0.34)
	b.sign.addBox(mpypbTranslate(0, beaconMidY, 0), w*0.34, beaconH*0.64, d*0.44)

	// Interior payphone unit, directory shelf, and ceiling lamp.
	mpypbBuildInterior(b, opts, floorY, bodyTopY, rearZ+0.034, rng)
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mpypbBuildScene(opts mpypbOptions) (*scenemodel.Built, mpypbReport, error) {
	if !mpypbValidStyle(opts.Style) {
		return nil, mpypbReport{}, fmt.Errorf("gen mesh payphonebooth: unsupported style %q", opts.Style)
	}
	if !mpypbValidMaterial(opts.Material) {
		return nil, mpypbReport{}, fmt.Errorf("gen mesh payphonebooth: unsupported material %q", opts.Material)
	}

	rng := mpypbNewRNG(opts.Seed)
	b := mpypbNewBuilder()

	switch opts.Style {
	case mpypbStyleNYC:
		mpypbBuildNYC(b, opts, rng)
	case mpypbStyleJapanese:
		mpypbBuildJapanese(b, opts, rng)
	default:
		mpypbBuildBritish(b, opts, rng)
	}

	// Ground the entire booth so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sub := range b.allSubmeshes() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shiftY := float32(minY)
		for _, sub := range b.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mpypbBuildPalette(opts.Style, opts.Material, opts.Lit)
	type mpypbSpecMat struct {
		mesh *mpypbSubmesh
		mat  scenemodel.Material
	}
	specs := []mpypbSpecMat{
		{b.frame, pal.frame},
		{b.trim, pal.trim},
		{b.base, pal.base},
		{b.glass, pal.glass},
		{b.payphone, pal.payphone},
		{b.chrome, pal.chrome},
		{b.directory, pal.directory},
		{b.lamp, pal.lamp},
		{b.sign, pal.sign},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("payphone_booth")
	if err := root.AddChild(node); err != nil {
		return nil, mpypbReport{}, fmt.Errorf("gen mesh payphonebooth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"payphone_booth": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "payphone_booth",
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

	rep := mpypbReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mpypbCleanVec3(bMin),
		BoundsMax:   mpypbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpypbWriteGLB(outPath string, opts mpypbOptions) (mpypbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpypbReport{}, errors.New("gen mesh payphonebooth: output path is required")
	}
	built, rep, err := mpypbBuildScene(opts)
	if err != nil {
		return mpypbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpypbReport{}, fmt.Errorf("gen mesh payphonebooth: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpypbReport{}, fmt.Errorf("gen mesh payphonebooth: mkdir: %w", err)
	}
	if err := mpypbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpypbReport{}, fmt.Errorf("gen mesh payphonebooth: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mpypbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpayphonebooth-*.tmp")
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

func mpypbCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
