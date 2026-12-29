package meshma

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
	mpstbStyleAmerican = "american"
	mpstbStyleBritish  = "british"
	mpstbStyleJapanese = "japanese"

	mpstbMatDefault      = "default"
	mpstbMatPostalBlue   = "postal-blue"
	mpstbMatRoyalRed     = "royal-red"
	mpstbMatWeathered    = "weathered"
	mpstbMatVintageGreen = "vintage-green"
	mpstbMatBrushedSteel = "brushed-steel"

	mpstbDefaultOpen = 0.0
	mpstbDefaultSeed = int64(1)

	mpstbMinWidth  = 0.25
	mpstbMaxWidth  = 2.0
	mpstbMinDepth  = 0.25
	mpstbMaxDepth  = 2.0
	mpstbMinHeight = 0.60
	mpstbMaxHeight = 3.0
)

type mpstbOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Material string
	Seed     int64
}

type mpstbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpstbResult struct {
	clikit.Result
	mpstbReport
}

func mpstbValidMaterial(m string) bool {
	switch m {
	case "", mpstbMatDefault, mpstbMatPostalBlue, mpstbMatRoyalRed, mpstbMatWeathered, mpstbMatVintageGreen, mpstbMatBrushedSteel:
		return true
	default:
		return false
	}
}

func mpstbResolveMaterial(style, mat string) string {
	if mat != "" && mat != mpstbMatDefault {
		return mat
	}
	switch style {
	case mpstbStyleAmerican:
		return mpstbMatPostalBlue
	case mpstbStyleBritish, mpstbStyleJapanese:
		return mpstbMatRoyalRed
	default:
		return mpstbMatPostalBlue
	}
}

func mpstbDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mpstbStyleBritish:
		return 0.52, 0.52, 1.62
	case mpstbStyleJapanese:
		return 0.50, 0.48, 1.44
	default: // american
		return 0.56, 0.54, 1.36
	}
}

func mpstbValidDim(v, lo, hi float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= lo && v <= hi)
}

// mpstbStyles maps the -style values of gen mesh mailbox that build the American blue collection mailbox, British royal pillar postbox and Japanese twin-slot pedestal postbox kiln gen mesh postboxprop made, before it was merged into mailbox, to that builder's own style names.
var mpstbStyles = map[string]string{"american": mpstbStyleAmerican, "british": mpstbStyleBritish, "twin-slot": mpstbStyleJapanese}

// mpstbOpenDegrees is the chute or flap angle in degrees that each style opens to at the builder's open fraction 1, so -open-angle d is the fraction d/mpstbOpenDegrees.
var mpstbOpenDegrees = map[string]float64{mpstbStyleAmerican: 58, mpstbStyleBritish: 54, mpstbStyleJapanese: 55}

// mpstbFlags are those styles' own flags besides -width and -depth.
type mpstbFlags struct {
	material string
}

func (f *mpstbFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.material, "material", mpstbMatDefault, "with -style american, british or twin-slot, material `preset`: default, postal-blue, royal-red, weathered, vintage-green, or brushed-steel")
}

// mpstbArgs are the mailbox flags those styles read besides their own.
type mpstbArgs struct {
	style     string
	width     float64
	depth     float64
	height    float64
	openAngle float64
	seed      int64
	out       string
	asJSON    bool
	flags     mpstbFlags
}

// mpstbRun builds -style american, british or twin-slot with that builder's own defaults for the flags left unset: the style's own size, a closed chute and -seed 1; -open-angle takes 0 to the style's full opening, 58 degrees for american, 54 for british and 55 for twin-slot.
func mpstbRun(a *clikit.IO, set map[string]bool, v mpstbArgs) error {
	for _, name := range []string{"flag-up", "body-color", "post-color", "flag-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	styleNorm := mpstbStyles[v.style]
	width, depth := v.width, v.depth
	height := mmdrPick(set, "height", v.height, 0)
	seed := mmdrPick(set, "seed", v.seed, mpstbDefaultSeed)
	open := mpstbDefaultOpen
	maxDeg := mpstbOpenDegrees[styleNorm]
	if set["open-angle"] {
		if math.IsNaN(v.openAngle) || math.IsInf(v.openAngle, 0) || v.openAngle < 0 || v.openAngle > maxDeg {
			return clikit.Usagef("-open-angle must be in [0, %v] with -style %s, got %v", maxDeg, v.style, v.openAngle)
		}
		open = v.openAngle / maxDeg
	}

	material := v.flags.material
	matNorm := strings.ToLower(strings.TrimSpace(material))
	if !mpstbValidMaterial(matNorm) {
		return clikit.Usagef("-material must be default, postal-blue, royal-red, weathered, vintage-green, or brushed-steel, got %q", material)
	}
	if !mpstbValidDim(width, mpstbMinWidth, mpstbMaxWidth) {
		return clikit.Usagef("-width must be 0 or in [%.2f, %.2f] with -style %s, got %v", mpstbMinWidth, mpstbMaxWidth, v.style, width)
	}
	if !mpstbValidDim(depth, mpstbMinDepth, mpstbMaxDepth) {
		return clikit.Usagef("-depth must be 0 or in [%.2f, %.2f] with -style %s, got %v", mpstbMinDepth, mpstbMaxDepth, v.style, depth)
	}
	if !mpstbValidDim(height, mpstbMinHeight, mpstbMaxHeight) {
		return clikit.Usagef("-height must be 0 or in [%.2f, %.2f] with -style %s, got %v", mpstbMinHeight, mpstbMaxHeight, v.style, height)
	}

	defW, defD, defH := mpstbDefaultDims(styleNorm)
	if width == 0 {
		width = defW
	}
	if depth == 0 {
		depth = defD
	}
	if height == 0 {
		height = defH
	}

	opts := mpstbOptions{
		Style:    styleNorm,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Open:     open,
		Material: mpstbResolveMaterial(styleNorm, matNorm),
		Seed:     seed,
	}

	rep, err := mpstbWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mpstbResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmailbox"},
		mpstbReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mpstbRNG struct {
	state uint64
}

func mpstbNewRNG(seed int64) *mpstbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpstbRNG{state: s}
}

func (r *mpstbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpstbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpstbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mpstbTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mpstbIdentity() mpstbTransform {
	return mpstbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mpstbTranslate(x, y, z float64) mpstbTransform {
	t := mpstbIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mpstbRotX(rad float64) mpstbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpstbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mpstbRotY(rad float64) mpstbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpstbTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mpstbRotZ(rad float64) mpstbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mpstbTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mpstbTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mpstbTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mpstbTransform) then(local mpstbTransform) mpstbTransform {
	return mpstbTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mpstbTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mpstbTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type mpstbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpstbBuckets struct {
	body     *mpstbSubmesh
	trim     *mpstbSubmesh
	base     *mpstbSubmesh
	hardware *mpstbSubmesh
	plaque   *mpstbSubmesh
	interior *mpstbSubmesh
	bolts    *mpstbSubmesh
}

func mpstbNewBuckets() *mpstbBuckets {
	return &mpstbBuckets{
		body:     &mpstbSubmesh{},
		trim:     &mpstbSubmesh{},
		base:     &mpstbSubmesh{},
		hardware: &mpstbSubmesh{},
		plaque:   &mpstbSubmesh{},
		interior: &mpstbSubmesh{},
		bolts:    &mpstbSubmesh{},
	}
}

func (b *mpstbBuckets) all() []*mpstbSubmesh {
	return []*mpstbSubmesh{
		b.body, b.trim, b.base, b.hardware,
		b.plaque, b.interior, b.bolts,
	}
}

func (m *mpstbSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mpstbFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
	ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
	vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
}

func (m *mpstbSubmesh) addTri(p0, p1, p2, n math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i2, i1)
}

func (m *mpstbSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox appends an axis-aligned box centered at the origin of tf with dimensions (sx, sy, sz).
func (m *mpstbSubmesh) addBox(tf mpstbTransform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		verts [4][3]float64
		norm  [3]float64
		u, v  float32
	}{
		// +Z front
		{
			verts: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			norm:  [3]float64{0, 0, 1}, u: float32(sx), v: float32(sy),
		},
		// -Z back
		{
			verts: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			norm:  [3]float64{0, 0, -1}, u: float32(sx), v: float32(sy),
		},
		// +X right
		{
			verts: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			norm:  [3]float64{1, 0, 0}, u: float32(sz), v: float32(sy),
		},
		// -X left
		{
			verts: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			norm:  [3]float64{-1, 0, 0}, u: float32(sz), v: float32(sy),
		},
		// +Y top
		{
			verts: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			norm:  [3]float64{0, 1, 0}, u: float32(sx), v: float32(sz),
		},
		// -Y bottom
		{
			verts: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			norm:  [3]float64{0, -1, 0}, u: float32(sx), v: float32(sz),
		},
	}
	for _, f := range faces {
		n := tf.normal(f.norm[0], f.norm[1], f.norm[2])
		p0 := tf.point(f.verts[0][0], f.verts[0][1], f.verts[0][2])
		p1 := tf.point(f.verts[1][0], f.verts[1][1], f.verts[1][2])
		p2 := tf.point(f.verts[2][0], f.verts[2][1], f.verts[2][2])
		p3 := tf.point(f.verts[3][0], f.verts[3][1], f.verts[3][2])
		m.addQuad(p0, p1, p2, p3, n, 0, 0, f.u, f.v)
	}
}

// addTaperedBox appends a 4-sided frustum from y=0 (size bw x bd) to y=h (size tw x td).
func (m *mpstbSubmesh) addTaperedBox(tf mpstbTransform, bw, bd, tw, td, h float64) {
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5
	b0 := [3]float64{-hbw, 0, hbd}
	b1 := [3]float64{hbw, 0, hbd}
	b2 := [3]float64{hbw, 0, -hbd}
	b3 := [3]float64{-hbw, 0, -hbd}
	t0 := [3]float64{-htw, h, htd}
	t1 := [3]float64{htw, h, htd}
	t2 := [3]float64{htw, h, -htd}
	t3 := [3]float64{-htw, h, -htd}

	sides := [][4][3]float64{
		{b0, b1, t1, t0}, // +Z
		{b1, b2, t2, t1}, // +X
		{b2, b3, t3, t2}, // -Z
		{b3, b0, t0, t3}, // -X
		{t0, t1, t2, t3}, // +Y
		{b3, b2, b1, b0}, // -Y
	}
	for _, s := range sides {
		p0 := tf.point(s[0][0], s[0][1], s[0][2])
		p1 := tf.point(s[1][0], s[1][1], s[1][2])
		p2 := tf.point(s[2][0], s[2][1], s[2][2])
		p3 := tf.point(s[3][0], s[3][1], s[3][2])
		n := mpstbFaceNormal(p0, p1, p2)
		m.addQuad(p0, p1, p2, p3, n, 0, 0, 1, 1)
	}
}

// addCylinder appends a vertical frustum/cylinder along local Y from y=0 to y=h
// with elliptical radii (rxBot, rzBot) at bottom and (rxTop, rzTop) at top.
func (m *mpstbSubmesh) addCylinder(tf mpstbTransform, rxBot, rzBot, rxTop, rzTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dTheta := 2.0 * math.Pi / float64(segs)
	for i := 0; i < segs; i++ {
		a0 := float64(i) * dTheta
		a1 := float64(i+1) * dTheta
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := tf.point(rxBot*c0, 0, rzBot*s0)
		p1 := tf.point(rxBot*c1, 0, rzBot*s1)
		p2 := tf.point(rxTop*c1, h, rzTop*s1)
		p3 := tf.point(rxTop*c0, h, rzTop*s0)

		// Outward smooth side normals accounting for slope.
		slopeX := (rxBot - rxTop) / math.Max(h, 1e-6)
		slopeZ := (rzBot - rzTop) / math.Max(h, 1e-6)
		slopeAvg := 0.5 * (slopeX + slopeZ)
		n0 := tf.normal(c0/math.Max(rxBot, 1e-6), slopeAvg/math.Max(0.5*(rxBot+rzBot), 1e-6), s0/math.Max(rzBot, 1e-6))
		n1 := tf.normal(c1/math.Max(rxBot, 1e-6), slopeAvg/math.Max(0.5*(rxBot+rzBot), 1e-6), s1/math.Max(rzBot, 1e-6))
		if rxBot < 1e-5 && rxTop > 1e-5 {
			n0 = tf.normal(c0, slopeAvg, s0)
			n1 = tf.normal(c1, slopeAvg, s1)
		}

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vTop := float32(h)

		i0 := m.addVertex(p0, n0, u0, 0)
		i1 := m.addVertex(p1, n1, u1, 0)
		i2 := m.addVertex(p2, n1, u1, vTop)
		i3 := m.addVertex(p3, n0, u0, vTop)
		// Reverse winding because angle increases from +X toward +Z (clockwise from +Y).
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)

		if capTop && rxTop > 1e-6 && rzTop > 1e-6 {
			nt := tf.normal(0, 1, 0)
			ct := tf.point(0, h, 0)
			m.addTri(ct, p3, p2, nt, 0.5, 0.5, float32(0.5+0.5*c0), float32(0.5+0.5*s0), float32(0.5+0.5*c1), float32(0.5+0.5*s1))
		}
		if capBot && rxBot > 1e-6 && rzBot > 1e-6 {
			nb := tf.normal(0, -1, 0)
			cb := tf.point(0, 0, 0)
			m.addTri(cb, p1, p0, nb, 0.5, 0.5, float32(0.5+0.5*c1), float32(0.5+0.5*s1), float32(0.5+0.5*c0), float32(0.5+0.5*s0))
		}
	}
}

// addDome appends an elliptical dome from y=0 to y=h with base radii (rx, rz).
func (m *mpstbSubmesh) addDome(tf mpstbTransform, rx, rz, h float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	dTheta := 2.0 * math.Pi / float64(segs)
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		y0, y1 := h*sp0, h*sp1

		for i := 0; i < segs; i++ {
			a0 := float64(i) * dTheta
			a1 := float64(i+1) * dTheta
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p0 := tf.point(rx*cp0*c0, y0, rz*cp0*s0)
			p1 := tf.point(rx*cp0*c1, y0, rz*cp0*s1)
			p2 := tf.point(rx*cp1*c1, y1, rz*cp1*s1)
			p3 := tf.point(rx*cp1*c0, y1, rz*cp1*s0)

			n0 := tf.normal(cp0*c0/math.Max(rx, 1e-6), sp0/math.Max(h, 1e-6), cp0*s0/math.Max(rz, 1e-6))
			n1 := tf.normal(cp0*c1/math.Max(rx, 1e-6), sp0/math.Max(h, 1e-6), cp0*s1/math.Max(rz, 1e-6))
			n2 := tf.normal(cp1*c1/math.Max(rx, 1e-6), sp1/math.Max(h, 1e-6), cp1*s1/math.Max(rz, 1e-6))
			n3 := tf.normal(cp1*c0/math.Max(rx, 1e-6), sp1/math.Max(h, 1e-6), cp1*s0/math.Max(rz, 1e-6))

			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)
			v0 := float32(r) / float32(rings)
			v1 := float32(r+1) / float32(rings)

			if r == rings-1 {
				apex := tf.point(0, h, 0)
				na := tf.normal(0, 1, 0)
				i0 := m.addVertex(p0, n0, u0, v0)
				i1 := m.addVertex(p1, n1, u1, v0)
				ia := m.addVertex(apex, na, 0.5*(u0+u1), 1)
				m.indices = append(m.indices, i0, ia, i1)
			} else {
				i0 := m.addVertex(p0, n0, u0, v0)
				i1 := m.addVertex(p1, n1, u1, v0)
				i2 := m.addVertex(p2, n2, u1, v1)
				i3 := m.addVertex(p3, n3, u0, v1)
				m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
			}
		}
	}
}

// addArchVault appends a horizontal barrel-vault arch extruded along X from -width/2 to +width/2,
// arching in the Y-Z plane from z=-depth/2 to z=+depth/2 with peak at y=archH.
func (m *mpstbSubmesh) addArchVault(tf mpstbTransform, width, depth, archH float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hx := width * 0.5
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		// Angle runs from 0 (+Z) to pi (-Z)
		a0 := t0 * math.Pi
		a1 := t1 * math.Pi
		z0, y0 := hz*math.Cos(a0), archH*math.Sin(a0)
		z1, y1 := hz*math.Cos(a1), archH*math.Sin(a1)

		// Curved top shell
		p0 := tf.point(-hx, y0, z0)
		p1 := tf.point(hx, y0, z0)
		p2 := tf.point(hx, y1, z1)
		p3 := tf.point(-hx, y1, z1)

		n0 := tf.normal(0, math.Sin(a0)/math.Max(archH, 1e-6), math.Cos(a0)/math.Max(hz, 1e-6))
		n1 := tf.normal(0, math.Sin(a1)/math.Max(archH, 1e-6), math.Cos(a1)/math.Max(hz, 1e-6))

		i0 := m.addVertex(p0, n0, 0, float32(t0))
		i1 := m.addVertex(p1, n0, 1, float32(t0))
		i2 := m.addVertex(p2, n1, 1, float32(t1))
		i3 := m.addVertex(p3, n1, 0, float32(t1))
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)

		// Right end cap (+X)
		nr := tf.normal(1, 0, 0)
		cr := tf.point(hx, 0, 0)
		m.addTri(cr, p1, p2, nr, 0.5, 0, float32(0.5+0.5*math.Cos(a0)), float32(math.Sin(a0)), float32(0.5+0.5*math.Cos(a1)), float32(math.Sin(a1)))

		// Left end cap (-X)
		nl := tf.normal(-1, 0, 0)
		cl := tf.point(-hx, 0, 0)
		m.addTri(cl, p3, p0, nl, 0.5, 0, float32(0.5+0.5*math.Cos(a1)), float32(math.Sin(a1)), float32(0.5+0.5*math.Cos(a0)), float32(math.Sin(a0)))
	}
	// Flat bottom cap (-Y)
	nb := tf.normal(0, -1, 0)
	m.addQuad(
		tf.point(-hx, 0, -hz),
		tf.point(hx, 0, -hz),
		tf.point(hx, 0, hz),
		tf.point(-hx, 0, hz),
		nb, 0, 0, 1, 1,
	)
}

// addCurvedArcPanel appends a thickened cylindrical arc sector spanning angles [aMin, aMax]
// (measured from +Z toward +X), height [y0, y1], inner radius rIn, outer radius rOut.
func (m *mpstbSubmesh) addCurvedArcPanel(tf mpstbTransform, rInX, rInZ, rOutX, rOutZ, y0, y1, aMin, aMax float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	for i := 0; i < segs; i++ {
		f0 := float64(i) / float64(segs)
		f1 := float64(i+1) / float64(segs)
		a0 := aMin + (aMax-aMin)*f0
		a1 := aMin + (aMax-aMin)*f1
		s0, c0 := math.Sin(a0), math.Cos(a0)
		s1, c1 := math.Sin(a1), math.Cos(a1)

		// Outer face
		o0 := tf.point(rOutX*s0, y0, rOutZ*c0)
		o1 := tf.point(rOutX*s1, y0, rOutZ*c1)
		o2 := tf.point(rOutX*s1, y1, rOutZ*c1)
		o3 := tf.point(rOutX*s0, y1, rOutZ*c0)
		no0 := tf.normal(s0/math.Max(rOutX, 1e-6), 0, c0/math.Max(rOutZ, 1e-6))
		no1 := tf.normal(s1/math.Max(rOutX, 1e-6), 0, c1/math.Max(rOutZ, 1e-6))

		io0 := m.addVertex(o0, no0, float32(f0), 0)
		io1 := m.addVertex(o1, no1, float32(f1), 0)
		io2 := m.addVertex(o2, no1, float32(f1), 1)
		io3 := m.addVertex(o3, no0, float32(f0), 1)
		m.indices = append(m.indices, io0, io1, io2, io0, io2, io3)

		// Inner face
		in0 := tf.point(rInX*s0, y0, rInZ*c0)
		in1 := tf.point(rInX*s1, y0, rInZ*c1)
		in2 := tf.point(rInX*s1, y1, rInZ*c1)
		in3 := tf.point(rInX*s0, y1, rInZ*c0)
		ni0 := tf.normal(-s0/math.Max(rInX, 1e-6), 0, -c0/math.Max(rInZ, 1e-6))
		ni1 := tf.normal(-s1/math.Max(rInX, 1e-6), 0, -c1/math.Max(rInZ, 1e-6))

		ii0 := m.addVertex(in0, ni0, float32(f0), 0)
		ii1 := m.addVertex(in1, ni1, float32(f1), 0)
		ii2 := m.addVertex(in2, ni1, float32(f1), 1)
		ii3 := m.addVertex(in3, ni0, float32(f0), 1)
		m.indices = append(m.indices, ii0, ii2, ii1, ii0, ii3, ii2)

		// Top rim
		nt := tf.normal(0, 1, 0)
		m.addQuad(o3, o2, in2, in3, nt, float32(f0), 0, float32(f1), 1)
		// Bottom rim
		nb := tf.normal(0, -1, 0)
		m.addQuad(in0, in1, o1, o0, nb, float32(f0), 0, float32(f1), 1)

		// Side end caps
		if i == 0 {
			nStart := mpstbFaceNormal(in0, o0, o3)
			m.addQuad(in0, o0, o3, in3, nStart, 0, 0, 1, 1)
		}
		if i == segs-1 {
			nEnd := mpstbFaceNormal(o1, in1, in2)
			m.addQuad(o1, in1, in2, o2, nEnd, 0, 0, 1, 1)
		}
	}
}

// addHexBolt appends a washer and hexagonal bolt head standing on local y=0.
func (m *mpstbSubmesh) addHexBolt(tf mpstbTransform, radius, height, yaw float64) {
	bt := tf.then(mpstbRotY(yaw))
	m.addCylinder(bt, radius*1.32, radius*1.32, radius*1.32, radius*1.32, height*0.26, 10, false, true)
	m.addCylinder(bt.then(mpstbTranslate(0, height*0.26, 0)), radius, radius, radius*0.92, radius*0.92, height*0.74, 6, false, true)
}

// addSchedulePlaque appends a raised schedule plaque frame with recessed card, timetable bars, and corner rivets.
func mpstbAddSchedulePlaque(b *mpstbBuckets, tf mpstbTransform, w, h, frameDepth float64, rng *mpstbRNG) {
	// Outer beveled frame border (4 bars)
	border := math.Min(w, h) * 0.085
	b.trim.addBox(tf.then(mpstbTranslate(0, (h-border)*0.5, frameDepth*0.5)), w, border, frameDepth)
	b.trim.addBox(tf.then(mpstbTranslate(0, -(h-border)*0.5, frameDepth*0.5)), w, border, frameDepth)
	b.trim.addBox(tf.then(mpstbTranslate(-(w-border)*0.5, 0, frameDepth*0.5)), border, h-2*border, frameDepth)
	b.trim.addBox(tf.then(mpstbTranslate((w-border)*0.5, 0, frameDepth*0.5)), border, h-2*border, frameDepth)

	// Recessed high-contrast schedule card
	cardW := w - 1.8*border
	cardH := h - 1.8*border
	b.plaque.addBox(tf.then(mpstbTranslate(0, 0, frameDepth*0.30)), cardW, cardH, frameDepth*0.55)

	// Subtle horizontal schedule timetable header & text strips
	headerY := cardH * 0.28
	b.trim.addBox(tf.then(mpstbTranslate(0, headerY, frameDepth*0.62)), cardW*0.78, cardH*0.11, frameDepth*0.16)
	for row := 0; row < 3; row++ {
		ry := cardH*0.04 - float64(row)*cardH*0.18
		rw := cardW * (0.68 - 0.06*float64(row) + rng.rangeF(-0.03, 0.03))
		b.trim.addBox(tf.then(mpstbTranslate(-cardW*0.04, ry, frameDepth*0.61)), rw, cardH*0.055, frameDepth*0.12)
	}

	// 4 corner fastening rivets
	rx := (w - border) * 0.5
	ry := (h - border) * 0.5
	rivR := border * 0.28
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			rtf := tf.then(mpstbTranslate(sx*rx, sy*ry, frameDepth)).then(mpstbRotX(math.Pi * 0.5))
			b.bolts.addCylinder(rtf, rivR, rivR, rivR*0.7, rivR*0.7, frameDepth*0.25, 6, false, true)
		}
	}
}

// addLockEscutcheon appends a brass/metal lock escutcheon plate, cylinder boss, and keyhole recess facing +Z.
func mpstbAddLockEscutcheon(b *mpstbBuckets, tf mpstbTransform, scale float64) {
	// Outer oval/rectangular escutcheon plate
	b.hardware.addBox(tf.then(mpstbTranslate(0, 0, 0.004*scale)), 0.036*scale, 0.068*scale, 0.008*scale)
	// Raised lock cylinder barrel
	cylTF := tf.then(mpstbTranslate(0, 0.006*scale, 0.008*scale)).then(mpstbRotX(math.Pi * 0.5))
	b.hardware.addCylinder(cylTF, 0.012*scale, 0.012*scale, 0.010*scale, 0.010*scale, 0.009*scale, 12, false, true)
	// Dark vertical keyhole slot
	b.interior.addBox(tf.then(mpstbTranslate(0, 0.005*scale, 0.0175*scale)), 0.0032*scale, 0.011*scale, 0.002*scale)
	// Lower keyhole dust cover pivot stud
	b.bolts.addCylinder(tf.then(mpstbTranslate(0, -0.020*scale, 0.008*scale)).then(mpstbRotX(math.Pi*0.5)), 0.004*scale, 0.004*scale, 0.0035*scale, 0.0035*scale, 0.004*scale, 8, false, true)
}

// addBarrelHinge appends a vertical barrel hinge with mounting strap plates.
func mpstbAddBarrelHinge(b *mpstbBuckets, tf mpstbTransform, length, radius float64) {
	// Main hinge pin barrel
	b.bolts.addCylinder(tf.then(mpstbTranslate(0, -length*0.5, 0)), radius, radius, radius, radius, length, 10, true, true)
	// Top and bottom finial caps on hinge pin
	b.hardware.addCylinder(tf.then(mpstbTranslate(0, length*0.5, 0)), radius*1.2, radius*1.2, radius*0.6, radius*0.6, radius*0.9, 8, false, true)
	b.hardware.addCylinder(tf.then(mpstbTranslate(0, -length*0.5-radius*0.9, 0)), radius*0.6, radius*0.6, radius*1.2, radius*1.2, radius*0.9, 8, true, false)
	// Mounting strap leaf extending along -X
	b.bolts.addBox(tf.then(mpstbTranslate(-radius*2.2, 0, -radius*0.45)), radius*3.6, length*0.68, radius*0.7)
}

// -----------------------------------------------------------------------------
// Style 1: American Classic Blue Rounded-Top 4-Leg Street Collection Mailbox
// -----------------------------------------------------------------------------

func mpstbBuildAmerican(b *mpstbBuckets, opts mpstbOptions, rng *mpstbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	legH := H * 0.21
	bodyH := H * 0.56
	archH := H - legH - bodyH
	bodyBotY := legH
	bodyTopY := legH + bodyH

	// 4 splayed steel legs with bolted concrete-anchor foot plates
	footW := math.Min(W, D) * 0.19
	footH := math.Max(0.014, H*0.012)
	legTopW := footW * 0.54
	legBotW := footW * 0.62
	insetX := W*0.5 - footW*0.56
	insetZ := D*0.5 - footW*0.56
	splayX := W * 0.035
	splayZ := D * 0.035

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (insetX + splayX)
			fz := sz * (insetZ + splayZ)
			// Concrete-anchor base plate grounded at y=0
			b.base.addBox(mpstbTranslate(fx, footH*0.5, fz), footW, footH, footW)
			// 2 diagonal anchor hex bolts per foot plate
			boltOff := footW * 0.30
			boltR := math.Max(0.006, footW*0.085)
			boltH := math.Max(0.010, footH*0.78)
			b.bolts.addHexBolt(mpstbTranslate(fx+sx*boltOff, footH, fz+sz*boltOff), boltR, boltH, rng.rangeF(0, math.Pi))
			b.bolts.addHexBolt(mpstbTranslate(fx-sx*boltOff, footH, fz-sz*boltOff), boltR, boltH, rng.rangeF(0, math.Pi))

			// Slightly angled/tapered leg strut connecting foot plate to cabinet underside
			tx := sx * insetX
			tz := sz * insetZ
			dx := tx - fx
			dz := tz - fz
			legLen := legH - footH + 0.012
			yaw := math.Atan2(dx, dz)
			tilt := math.Atan2(math.Hypot(dx, dz), legLen)
			legTF := mpstbTranslate(fx, footH, fz).then(mpstbRotY(yaw)).then(mpstbRotX(tilt))
			b.base.addTaperedBox(legTF, legBotW, legBotW, legTopW, legTopW, legLen)
		}
	}

	// Lower body drip skirt & base reinforcement frame
	skirtH := H * 0.024
	b.trim.addBox(mpstbTranslate(0, bodyBotY+skirtH*0.5, 0), W*1.02, skirtH, D*1.02)

	// Main steel cabinet body
	b.body.addBox(mpstbTranslate(0, bodyBotY+bodyH*0.5, 0), W, bodyH, D)

	// Corner vertical structural trim strips & recessed side/back panels
	cornerW := math.Min(W, D) * 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.trim.addBox(mpstbTranslate(sx*(W*0.5-cornerW*0.35), bodyBotY+bodyH*0.5, sz*(D*0.5-cornerW*0.35)), cornerW, bodyH, cornerW)
		}
	}
	// Decorative horizontal postal waist stripe wrapping around sides & back
	stripeY := bodyBotY + bodyH*0.64
	stripeH := bodyH * 0.055
	b.trim.addBox(mpstbTranslate(0, stripeY, -D*0.5-0.003), W*0.92, stripeH, 0.006)
	b.trim.addBox(mpstbTranslate(-W*0.5-0.003, stripeY, 0), 0.006, stripeH, D*0.88)
	b.trim.addBox(mpstbTranslate(W*0.5+0.003, stripeY, 0), 0.006, stripeH, D*0.88)

	// Rounded barrel-vault roof curving front-to-back with overhanging rain hood on +Z
	roofW := W * 1.04
	roofD := D * 1.07
	roofTF := mpstbTranslate(0, bodyTopY, D*0.02)
	b.body.addArchVault(roofTF, roofW, roofD, archH, 16)
	// Raised arch seam ribs on left, center, and right of roof
	ribW := math.Max(0.012, W*0.025)
	for _, rx := range []float64{-roofW * 0.48, 0, roofW * 0.48} {
		b.trim.addArchVault(mpstbTranslate(rx, bodyTopY-0.002, D*0.02), ribW, roofD*1.015, archH*1.018, 16)
	}
	// Front rain-drip eave lip under arch brow
	b.trim.addBox(mpstbTranslate(0, bodyTopY+0.006, D*0.5+D*0.048), roofW, 0.016, 0.024)

	// Upper front articulated pull-down mail drop chute (+Z face)
	chuteW := W * 0.68
	chuteH := bodyH * 0.23
	chuteCenterY := bodyTopY - chuteH*0.62
	frontZ := D * 0.5

	// Beveled chute surround bezel
	bezelT := math.Max(0.016, W*0.032)
	bezelD := 0.026
	b.trim.addBox(mpstbTranslate(0, chuteCenterY+(chuteH+bezelT)*0.5, frontZ+bezelD*0.4), chuteW+2*bezelT, bezelT, bezelD)
	b.trim.addBox(mpstbTranslate(0, chuteCenterY-(chuteH+bezelT)*0.5, frontZ+bezelD*0.4), chuteW+2*bezelT, bezelT, bezelD)
	b.trim.addBox(mpstbTranslate(-(chuteW+bezelT)*0.5, chuteCenterY, frontZ+bezelD*0.4), bezelT, chuteH, bezelD)
	b.trim.addBox(mpstbTranslate((chuteW+bezelT)*0.5, chuteCenterY, frontZ+bezelD*0.4), bezelT, chuteH, bezelD)

	// Recessed dark interior mail throat cavity behind the chute door
	b.interior.addBox(mpstbTranslate(0, chuteCenterY, frontZ-0.004), chuteW*0.96, chuteH*0.94, 0.018)

	// Articulated pull-down chute door pivoted at its bottom horizontal hinge
	hingeY := chuteCenterY - chuteH*0.5
	hingeZ := frontZ + 0.012
	openAngle := opts.Open * (58.0 * math.Pi / 180.0)
	// Positive X rotation moves +Y toward +Z (pulling the top of the chute outward and down)
	chuteTF := mpstbTranslate(0, hingeY, hingeZ).then(mpstbRotX(openAngle))

	doorThick := 0.018
	b.body.addBox(chuteTF.then(mpstbTranslate(0, chuteH*0.5, doorThick*0.5)), chuteW, chuteH, doorThick)
	// Hopper side baffle wings extending backward (-Z) from the chute door
	wingDepth := math.Min(D*0.24, chuteH*0.85)
	wingThick := 0.010
	for _, sx := range []float64{-1, 1} {
		b.trim.addBox(chuteTF.then(mpstbTranslate(sx*(chuteW*0.48), chuteH*0.45, -wingDepth*0.45)), wingThick, chuteH*0.82, wingDepth)
	}
	// Pull-down tubular handle bar & mounting standoffs across upper chute face
	handleY := chuteH * 0.78
	handleW := chuteW * 0.56
	handleR := math.Max(0.007, W*0.014)
	standoffZ := doorThick + 0.024
	handleBarTF := chuteTF.then(mpstbTranslate(-handleW*0.5, handleY, standoffZ)).then(mpstbRotZ(-math.Pi * 0.5))
	b.hardware.addCylinder(handleBarTF, handleR, handleR, handleR, handleR, handleW, 10, true, true)
	for _, sx := range []float64{-1, 1} {
		b.hardware.addBox(chuteTF.then(mpstbTranslate(sx*handleW*0.42, handleY, doorThick+0.012)), handleR*1.6, handleR*1.8, 0.026)
	}

	// Lower front collection door with barrel hinges and brass lock escutcheon
	doorW := W * 0.78
	doorH := bodyH * 0.52
	doorCenterY := bodyBotY + bodyH*0.30
	// Recessed door perimeter seam
	b.interior.addBox(mpstbTranslate(0, doorCenterY, frontZ+0.002), doorW+0.014, doorH+0.014, 0.006)
	// Raised collection door leaf
	b.body.addBox(mpstbTranslate(0, doorCenterY, frontZ+0.009), doorW, doorH, 0.014)

	// Raised schedule plaque frame centered on the upper portion of the collection door
	plaqueW := doorW * 0.62
	plaqueH := doorH * 0.42
	plaqueY := doorCenterY + doorH*0.16
	mpstbAddSchedulePlaque(b, mpstbTranslate(0, plaqueY, frontZ+0.016), plaqueW, plaqueH, 0.012, rng)

	// 2 barrel hinges on right edge of collection door
	hingeLen := doorH * 0.14
	hingeRad := math.Max(0.007, W*0.013)
	for _, hy := range []float64{doorCenterY + doorH*0.32, doorCenterY - doorH*0.32} {
		mpstbAddBarrelHinge(b, mpstbTranslate(doorW*0.5+hingeRad*0.5, hy, frontZ+0.015), hingeLen, hingeRad)
	}

	// Brass lock escutcheon & keyhole on left edge of collection door
	lockScale := mpstbClamp(W/0.56, 0.75, 1.5)
	mpstbAddLockEscutcheon(b, mpstbTranslate(-doorW*0.38, doorCenterY-doorH*0.14, frontZ+0.016), lockScale)
}

// -----------------------------------------------------------------------------
// Style 2: British Cylindrical Red Cast-Iron Royal Pillar Postbox
// -----------------------------------------------------------------------------

func mpstbBuildBritish(b *mpstbBuckets, opts mpstbOptions, rng *mpstbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	rxBody := W * 0.42
	rzBody := D * 0.42
	segs := 28

	plinthH := H * 0.15
	shaftH := H * 0.64
	capBaseY := plinthH + shaftH
	capH := H - capBaseY

	// Stepped cast-iron plinth base grounded at y = 0 with concrete-anchor flange & bolts
	flangeH := plinthH * 0.24
	b.base.addCylinder(mpstbIdentity(), rxBody*1.19, rzBody*1.19, rxBody*1.17, rzBody*1.17, flangeH, segs, true, true)

	// 8 perimeter anchor hex bolts on the flange ledge
	boltR := math.Max(0.006, math.Min(rxBody, rzBody)*0.042)
	boltH := math.Max(0.009, flangeH*0.55)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		bx := rxBody * 1.11 * math.Cos(ang)
		bz := rzBody * 1.11 * math.Sin(ang)
		b.bolts.addHexBolt(mpstbTranslate(bx, flangeH, bz), boltR, boltH, rng.rangeF(0, math.Pi))
	}

	// Main black cast-iron plinth cylinder & molded ogee collar step
	b.base.addCylinder(mpstbTranslate(0, flangeH, 0), rxBody*1.08, rzBody*1.08, rxBody*1.06, rzBody*1.06, plinthH*0.52, segs, false, true)
	b.base.addCylinder(mpstbTranslate(0, flangeH+plinthH*0.52, 0), rxBody*1.06, rzBody*1.06, rxBody*1.01, rzBody*1.01, plinthH*0.24, segs, false, true)

	// Tall cylindrical red cast-iron pillar shaft
	b.body.addCylinder(mpstbTranslate(0, plinthH, 0), rxBody, rzBody, rxBody, rzBody, shaftH, segs, false, true)

	// Decorative cast-iron waist band & upper neck collar molding rings
	ringH := H * 0.018
	b.trim.addCylinder(mpstbTranslate(0, plinthH+shaftH*0.76, 0), rxBody*1.035, rzBody*1.035, rxBody*1.035, rzBody*1.035, ringH, segs, true, true)
	b.trim.addCylinder(mpstbTranslate(0, capBaseY-ringH*1.3, 0), rxBody*1.045, rzBody*1.045, rxBody*1.06, rzBody*1.06, ringH*1.3, segs, true, true)

	// Iconic overhanging stepped cornice rim, curved dome cap, and top finial knob
	rimH := capH * 0.22
	domeH := capH * 0.62
	finialH := capH * 0.16
	b.body.addCylinder(mpstbTranslate(0, capBaseY, 0), rxBody*1.16, rzBody*1.16, rxBody*1.19, rzBody*1.19, rimH*0.55, segs, true, true)
	b.trim.addCylinder(mpstbTranslate(0, capBaseY+rimH*0.55, 0), rxBody*1.14, rzBody*1.14, rxBody*1.06, rzBody*1.06, rimH*0.45, segs, false, true)
	b.body.addDome(mpstbTranslate(0, capBaseY+rimH, 0), rxBody*1.06, rzBody*1.06, domeH, segs, 10)

	// Turned cast-iron acorn/knob finial at apex
	finialBaseY := capBaseY + rimH + domeH*0.92
	b.trim.addCylinder(mpstbTranslate(0, finialBaseY, 0), rxBody*0.18, rzBody*0.18, rxBody*0.11, rzBody*0.11, finialH*0.45, 14, false, true)
	b.trim.addDome(mpstbTranslate(0, finialBaseY+finialH*0.42, 0), rxBody*0.15, rzBody*0.15, finialH*0.75, 14, 6)

	// Upper front (+Z) horizontal mail drop aperture & articulated rain flap/chute
	slotY := plinthH + shaftH*0.86
	slotW := rxBody * 1.02
	slotH := H * 0.044
	slotFrontZ := rzBody * 0.99

	// Raised cast-iron aperture hood & surround bezel
	b.trim.addBox(mpstbTranslate(0, slotY+slotH*0.62, slotFrontZ+0.018), slotW*1.16, slotH*0.42, 0.042)
	b.trim.addBox(mpstbTranslate(0, slotY-slotH*0.62, slotFrontZ+0.010), slotW*1.12, slotH*0.32, 0.026)
	for _, sx := range []float64{-1, 1} {
		b.trim.addBox(mpstbTranslate(sx*slotW*0.54, slotY, slotFrontZ+0.012), slotW*0.08, slotH*1.2, 0.030)
	}
	// Recessed dark mail throat cavity
	b.interior.addBox(mpstbTranslate(0, slotY, slotFrontZ+0.002), slotW*0.96, slotH*0.88, 0.018)

	// Articulated pull-down rain flap & horizontal grip handle (-open 0..1)
	flapHingeY := slotY - slotH*0.44
	flapHingeZ := slotFrontZ + 0.016
	openAngle := opts.Open * (54.0 * math.Pi / 180.0)
	flapTF := mpstbTranslate(0, flapHingeY, flapHingeZ).then(mpstbRotX(openAngle))
	b.body.addBox(flapTF.then(mpstbTranslate(0, slotH*0.44, 0.006)), slotW*0.94, slotH*0.88, 0.012)
	// Brass pull handle bar on the flap
	hBarW := slotW * 0.48
	hBarR := math.Max(0.005, rxBody*0.026)
	b.hardware.addCylinder(flapTF.then(mpstbTranslate(-hBarW*0.5, slotH*0.68, 0.018)).then(mpstbRotZ(-math.Pi*0.5)), hBarR, hBarR, hBarR, hBarR, hBarW, 8, true, true)
	for _, sx := range []float64{-1, 1} {
		b.hardware.addBox(flapTF.then(mpstbTranslate(sx*hBarW*0.42, slotH*0.68, 0.012)), hBarR*1.6, hBarR*1.6, 0.014)
	}

	// Front vertical curved collection door panel spanning lower-middle front arc
	doorY0 := plinthH + shaftH*0.06
	doorY1 := plinthH + shaftH*0.70
	doorMidY := 0.5 * (doorY0 + doorY1)
	doorH := doorY1 - doorY0
	doorArc := 0.62 // radians each side of +Z
	// Dark recessed seam arc slightly wider than door
	b.interior.addCurvedArcPanel(mpstbIdentity(), rxBody*0.99, rzBody*0.99, rxBody*1.012, rzBody*1.012, doorY0-0.008, doorY1+0.008, -doorArc-0.04, doorArc+0.04, 12)
	// Raised curved cast-iron collection door leaf
	b.body.addCurvedArcPanel(mpstbIdentity(), rxBody*1.00, rzBody*1.00, rxBody*1.028, rzBody*1.028, doorY0, doorY1, -doorArc, doorArc, 12)

	// Raised schedule plaque frame ("Next Collection" tablet) on upper front of door
	plaqueW := rxBody * 0.72
	plaqueH := doorH * 0.28
	plaqueY := doorY1 - plaqueH*0.72
	mpstbAddSchedulePlaque(b, mpstbTranslate(0, plaqueY, rzBody*1.028), plaqueW, plaqueH, 0.014, rng)

	// Raised Royal Cipher / Crown emblem medallion centered below the schedule plaque
	medY := doorMidY - doorH*0.08
	medR := rxBody * 0.24
	medTF := mpstbTranslate(0, medY, rzBody*1.028).then(mpstbRotX(math.Pi * 0.5))
	b.trim.addCylinder(medTF, medR, medR, medR*0.92, medR*0.92, 0.010, 16, false, true)
	b.hardware.addCylinder(medTF.then(mpstbTranslate(0, 0.009, 0)), medR*0.72, medR*0.72, medR*0.66, medR*0.66, 0.006, 16, false, true)
	// Crown finial relief bars atop the cipher medallion
	b.hardware.addBox(mpstbTranslate(0, medY+medR*0.85, rzBody*1.036), medR*0.82, medR*0.26, 0.010)
	b.hardware.addBox(mpstbTranslate(0, medY+medR*1.06, rzBody*1.036), medR*0.36, medR*0.22, 0.010)

	// 2 heavy cast-iron barrel hinges on the right seam of the curved door
	hingeAng := doorArc + 0.03
	hx := rxBody * 1.035 * math.Sin(hingeAng)
	hz := rzBody * 1.035 * math.Cos(hingeAng)
	hingeLen := doorH * 0.13
	hingeRad := math.Max(0.008, rxBody*0.042)
	for _, hy := range []float64{doorY1 - doorH*0.18, doorY0 + doorH*0.18} {
		mpstbAddBarrelHinge(b, mpstbTranslate(hx, hy, hz).then(mpstbRotY(hingeAng)), hingeLen, hingeRad)
	}

	// Brass lock escutcheon on the left side of the curved door
	lockAng := -(doorArc - 0.16)
	lx := rxBody * 1.028 * math.Sin(lockAng)
	lz := rzBody * 1.028 * math.Cos(lockAng)
	lockScale := mpstbClamp(W/0.52, 0.75, 1.5)
	mpstbAddLockEscutcheon(b, mpstbTranslate(lx, doorMidY-doorH*0.04, lz).then(mpstbRotY(lockAng)), lockScale)
}

// -----------------------------------------------------------------------------
// Style 3: Japanese Red Twin-Slot Pedestal Street Postbox
// -----------------------------------------------------------------------------

func mpstbBuildJapanese(b *mpstbBuckets, opts mpstbOptions, rng *mpstbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	plinthH := H * 0.075
	pedH := H * 0.355
	bodyBotY := plinthH + pedH
	bodyH := H - bodyBotY

	// Stepped square concrete-anchor plinth base grounded at y = 0
	plinthW := W * 0.74
	plinthD := D * 0.74
	b.base.addBox(mpstbTranslate(0, plinthH*0.35, 0), plinthW, plinthH*0.70, plinthD)
	b.base.addTaperedBox(mpstbTranslate(0, plinthH*0.70, 0), plinthW*0.86, plinthD*0.86, plinthW*0.64, plinthD*0.64, plinthH*0.30)

	// 4 corner anchor hex bolts on the plinth ledge
	boltR := math.Max(0.006, math.Min(W, D)*0.022)
	boltH := math.Max(0.010, plinthH*0.24)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.bolts.addHexBolt(mpstbTranslate(sx*plinthW*0.38, plinthH*0.70, sz*plinthD*0.38), boltR, boltH, rng.rangeF(0, math.Pi))
		}
	}

	// Central heavy steel pedestal column with mounting flanges & 4 radial gussets
	pedR := math.Min(W, D) * 0.17
	b.base.addCylinder(mpstbTranslate(0, plinthH, 0), pedR, pedR, pedR*0.95, pedR*0.95, pedH, 20, false, true)
	// Lower collar ring & upper capital mounting plate
	b.trim.addCylinder(mpstbTranslate(0, plinthH, 0), pedR*1.28, pedR*1.28, pedR*1.12, pedR*1.12, pedH*0.09, 20, false, true)
	b.base.addBox(mpstbTranslate(0, bodyBotY-0.014, 0), W*0.78, 0.028, D*0.78)
	// 4 radial gusset ribs under the cabinet
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi * 0.5)
		gtf := mpstbTranslate(0, bodyBotY-pedH*0.18, 0).then(mpstbRotY(ang)).then(mpstbTranslate(pedR*1.15, 0, 0))
		b.base.addBox(gtf, pedR*0.95, pedH*0.22, 0.016)
	}

	// Main boxy rounded-corner rectangular red Japanese postbox cabinet
	b.body.addBox(mpstbTranslate(0, bodyBotY+bodyH*0.5, 0), W, bodyH, D)

	// Rounded vertical corner bead columns for authentic stamped-steel cabinet silhouette
	cornerR := math.Min(W, D) * 0.042
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.body.addCylinder(mpstbTranslate(sx*(W*0.5-cornerR*0.4), bodyBotY, sz*(D*0.5-cornerR*0.4)), cornerR, cornerR, cornerR, cornerR, bodyH, 8, true, true)
		}
	}

	// Slightly pitched top rain cap & overhanging front rain visor brow (+Z)
	capH := H * 0.032
	b.body.addTaperedBox(mpstbTranslate(0, bodyBotY+bodyH, 0), W*1.03, D*1.03, W*0.94, D*0.94, capH)
	// Overhanging front visor brow sheltering the twin mail slots
	frontZ := D * 0.5
	visorY := bodyBotY + bodyH - 0.012
	b.trim.addBox(mpstbTranslate(0, visorY, frontZ+D*0.065), W*1.02, 0.020, D*0.14)

	// Twin side-by-side mail drop slots on upper front (+Z)
	slotY := bodyBotY + bodyH*0.80
	slotW := W * 0.36
	slotH := bodyH * 0.11
	slotGap := W * 0.225
	openAngle := opts.Open * (55.0 * math.Pi / 180.0)

	for _, sx := range []float64{-1, 1} {
		cx := sx * slotGap
		// Raised metallic slot surround bezel
		bezelT := math.Max(0.011, W*0.024)
		b.trim.addBox(mpstbTranslate(cx, slotY+(slotH+bezelT)*0.5, frontZ+0.010), slotW+2*bezelT, bezelT, 0.022)
		b.trim.addBox(mpstbTranslate(cx, slotY-(slotH+bezelT)*0.5, frontZ+0.010), slotW+2*bezelT, bezelT, 0.022)
		b.trim.addBox(mpstbTranslate(cx-(slotW+bezelT)*0.5, slotY, frontZ+0.010), bezelT, slotH, 0.022)
		b.trim.addBox(mpstbTranslate(cx+(slotW+bezelT)*0.5, slotY, frontZ+0.010), bezelT, slotH, 0.022)

		// Recessed dark mail throat cavity
		b.interior.addBox(mpstbTranslate(cx, slotY, frontZ+0.001), slotW*0.94, slotH*0.88, 0.016)

		// Articulated pull-down rain flap & horizontal grip bar (-open 0..1)
		// Subtle seed-driven micro-variation between left and right flap when partially open
		delta := 0.0
		if opts.Open > 0.01 && opts.Open < 0.99 {
			delta = rng.rangeF(-0.04, 0.04) * openAngle
		}
		flapHingeY := slotY - slotH*0.44
		flapTF := mpstbTranslate(cx, flapHingeY, frontZ+0.015).then(mpstbRotX(openAngle + delta))
		b.body.addBox(flapTF.then(mpstbTranslate(0, slotH*0.44, 0.006)), slotW*0.94, slotH*0.88, 0.012)
		// Chrome/brass horizontal pull bar on flap
		barW := slotW * 0.62
		barR := math.Max(0.005, W*0.011)
		b.hardware.addCylinder(flapTF.then(mpstbTranslate(-barW*0.5, slotH*0.66, 0.018)).then(mpstbRotZ(-math.Pi*0.5)), barR, barR, barR, barR, barW, 8, true, true)
		for _, bsx := range []float64{-1, 1} {
			b.hardware.addBox(flapTF.then(mpstbTranslate(bsx*barW*0.42, slotH*0.66, 0.012)), barR*1.5, barR*1.5, 0.012)
		}
	}

	// Twin raised schedule plaque frames below the twin slots
	plaqueW := slotW * 0.96
	plaqueH := bodyH * 0.21
	plaqueY := bodyBotY + bodyH*0.56
	for _, sx := range []float64{-1, 1} {
		mpstbAddSchedulePlaque(b, mpstbTranslate(sx*slotGap, plaqueY, frontZ+0.003), plaqueW, plaqueH, 0.011, rng)
	}

	// Lower front collection service door with barrel hinges, lock escutcheon, and 〒 emblem
	doorW := W * 0.84
	doorH := bodyH * 0.36
	doorY := bodyBotY + bodyH*0.21
	b.interior.addBox(mpstbTranslate(0, doorY, frontZ+0.002), doorW+0.012, doorH+0.012, 0.006)
	b.body.addBox(mpstbTranslate(0, doorY, frontZ+0.008), doorW, doorH, 0.012)

	// Iconic raised Japan Post 〒 (double-bar T) emblem centered on the collection door
	embW := doorW * 0.24
	embH := doorH * 0.44
	embT := math.Max(0.010, embH*0.18)
	embZ := frontZ + 0.018
	b.plaque.addBox(mpstbTranslate(0, doorY+embH*0.36, embZ), embW, embT, 0.008)
	b.plaque.addBox(mpstbTranslate(0, doorY+embH*0.10, embZ), embW, embT, 0.008)
	b.plaque.addBox(mpstbTranslate(0, doorY-embH*0.16, embZ), embT, embH*0.58, 0.008)

	// 2 barrel hinges on right edge of collection door
	hingeLen := doorH * 0.18
	hingeRad := math.Max(0.007, W*0.013)
	for _, hy := range []float64{doorY + doorH*0.28, doorY - doorH*0.28} {
		mpstbAddBarrelHinge(b, mpstbTranslate(doorW*0.5+hingeRad*0.5, hy, frontZ+0.014), hingeLen, hingeRad)
	}

	// Lock escutcheon on left side of collection door
	lockScale := mpstbClamp(W/0.50, 0.75, 1.5)
	mpstbAddLockEscutcheon(b, mpstbTranslate(-doorW*0.38, doorY, frontZ+0.014), lockScale)
}

// -----------------------------------------------------------------------------
// Material palettes & scene assembly
// -----------------------------------------------------------------------------

type mpstbPalette struct {
	body      [3]float32
	bodyR     float32
	bodyM     float32
	trim      [3]float32
	trimR     float32
	trimM     float32
	base      [3]float32
	baseR     float32
	baseM     float32
	hardware  [3]float32
	hardwareR float32
	hardwareM float32
	plaque    [3]float32
	plaqueR   float32
	interior  [3]float32
	bolts     [3]float32
	boltsR    float32
	boltsM    float32
}

func mpstbMaterialPalette(matPreset string) mpstbPalette {
	switch matPreset {
	case mpstbMatRoyalRed:
		return mpstbPalette{
			body:      [3]float32{0.68, 0.06, 0.07},
			bodyR:     0.28,
			bodyM:     0.18,
			trim:      [3]float32{0.52, 0.05, 0.06},
			trimR:     0.34,
			trimM:     0.24,
			base:      [3]float32{0.10, 0.10, 0.11},
			baseR:     0.62,
			baseM:     0.45,
			hardware:  [3]float32{0.78, 0.62, 0.24},
			hardwareR: 0.28,
			hardwareM: 0.88,
			plaque:    [3]float32{0.93, 0.91, 0.85},
			plaqueR:   0.52,
			interior:  [3]float32{0.05, 0.05, 0.06},
			bolts:     [3]float32{0.34, 0.35, 0.37},
			boltsR:    0.42,
			boltsM:    0.82,
		}
	case mpstbMatWeathered:
		return mpstbPalette{
			body:      [3]float32{0.26, 0.34, 0.44},
			bodyR:     0.78,
			bodyM:     0.16,
			trim:      [3]float32{0.36, 0.23, 0.16},
			trimR:     0.84,
			trimM:     0.25,
			base:      [3]float32{0.22, 0.19, 0.17},
			baseR:     0.88,
			baseM:     0.30,
			hardware:  [3]float32{0.48, 0.40, 0.26},
			hardwareR: 0.64,
			hardwareM: 0.72,
			plaque:    [3]float32{0.82, 0.77, 0.66},
			plaqueR:   0.74,
			interior:  [3]float32{0.06, 0.05, 0.05},
			bolts:     [3]float32{0.35, 0.27, 0.22},
			boltsR:    0.72,
			boltsM:    0.65,
		}
	case mpstbMatVintageGreen:
		return mpstbPalette{
			body:      [3]float32{0.09, 0.26, 0.17},
			bodyR:     0.38,
			bodyM:     0.22,
			trim:      [3]float32{0.46, 0.38, 0.20},
			trimR:     0.42,
			trimM:     0.65,
			base:      [3]float32{0.11, 0.13, 0.12},
			baseR:     0.65,
			baseM:     0.48,
			hardware:  [3]float32{0.70, 0.56, 0.26},
			hardwareR: 0.35,
			hardwareM: 0.85,
			plaque:    [3]float32{0.91, 0.88, 0.78},
			plaqueR:   0.56,
			interior:  [3]float32{0.04, 0.05, 0.04},
			bolts:     [3]float32{0.30, 0.32, 0.30},
			boltsR:    0.48,
			boltsM:    0.78,
		}
	case mpstbMatBrushedSteel:
		return mpstbPalette{
			body:      [3]float32{0.68, 0.70, 0.73},
			bodyR:     0.30,
			bodyM:     0.86,
			trim:      [3]float32{0.26, 0.28, 0.31},
			trimR:     0.40,
			trimM:     0.72,
			base:      [3]float32{0.18, 0.19, 0.21},
			baseR:     0.55,
			baseM:     0.62,
			hardware:  [3]float32{0.82, 0.84, 0.86},
			hardwareR: 0.20,
			hardwareM: 0.94,
			plaque:    [3]float32{0.94, 0.95, 0.96},
			plaqueR:   0.46,
			interior:  [3]float32{0.05, 0.05, 0.06},
			bolts:     [3]float32{0.58, 0.60, 0.63},
			boltsR:    0.32,
			boltsM:    0.88,
		}
	default: // mpstbMatPostalBlue
		return mpstbPalette{
			body:      [3]float32{0.07, 0.20, 0.46},
			bodyR:     0.32,
			bodyM:     0.22,
			trim:      [3]float32{0.05, 0.13, 0.32},
			trimR:     0.38,
			trimM:     0.28,
			base:      [3]float32{0.09, 0.14, 0.26},
			baseR:     0.56,
			baseM:     0.42,
			hardware:  [3]float32{0.76, 0.74, 0.68},
			hardwareR: 0.28,
			hardwareM: 0.86,
			plaque:    [3]float32{0.94, 0.94, 0.92},
			plaqueR:   0.48,
			interior:  [3]float32{0.04, 0.05, 0.07},
			bolts:     [3]float32{0.48, 0.50, 0.54},
			boltsR:    0.38,
			boltsM:    0.84,
		}
	}
}

func mpstbBuildScene(opts mpstbOptions) (*scenemodel.Built, mpstbReport, error) {
	defW, defD, defH := mpstbDefaultDims(opts.Style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	opts.Material = mpstbResolveMaterial(opts.Style, opts.Material)

	b := mpstbNewBuckets()
	rng := mpstbNewRNG(opts.Seed)

	switch opts.Style {
	case mpstbStyleAmerican:
		mpstbBuildAmerican(b, opts, rng)
	case mpstbStyleBritish:
		mpstbBuildBritish(b, opts, rng)
	case mpstbStyleJapanese:
		mpstbBuildJapanese(b, opts, rng)
	default:
		return nil, mpstbReport{}, fmt.Errorf("gen mesh postboxprop: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mpstbMaterialPalette(opts.Material)
	makeMat := func(name string, rgb [3]float32, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	type mpstbSpecMat struct {
		mesh *mpstbSubmesh
		mat  scenemodel.Material
	}
	specs := []mpstbSpecMat{
		{b.body, makeMat("postbox_body_paint", pal.body, pal.bodyR, pal.bodyM)},
		{b.trim, makeMat("postbox_accent_trim", pal.trim, pal.trimR, pal.trimM)},
		{b.base, makeMat("postbox_base_iron", pal.base, pal.baseR, pal.baseM)},
		{b.hardware, makeMat("postbox_lock_hardware", pal.hardware, pal.hardwareR, pal.hardwareM)},
		{b.plaque, makeMat("postbox_schedule_plaque", pal.plaque, pal.plaqueR, 0.04)},
		{b.interior, makeMat("postbox_chute_interior", pal.interior, 0.92, 0.05)},
		{b.bolts, makeMat("postbox_anchor_bolts", pal.bolts, pal.boltsR, pal.boltsM)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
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
	node := scene3d.NewNode("postbox_prop")
	if err := root.AddChild(node); err != nil {
		return nil, mpstbReport{}, fmt.Errorf("gen mesh postboxprop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"postbox_prop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "postbox_prop",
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

	rep := mpstbReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpstbCleanVec3(bMin),
		BoundsMax: mpstbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpstbWriteGLB(outPath string, opts mpstbOptions) (mpstbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpstbReport{}, errors.New("gen mesh postboxprop: output path is required")
	}
	built, rep, err := mpstbBuildScene(opts)
	if err != nil {
		return mpstbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpstbReport{}, fmt.Errorf("gen mesh postboxprop: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpstbReport{}, fmt.Errorf("gen mesh postboxprop: mkdir: %w", err)
	}
	if err := mpstbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpstbReport{}, fmt.Errorf("gen mesh postboxprop: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mpstbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpostboxprop-*.tmp")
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

func mpstbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mpstbCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
