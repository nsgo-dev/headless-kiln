package meshte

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
	mtlpzStyleStarship = "starship"
	mtlpzStyleQuantum  = "quantum"
	mtlpzStyleArcane   = "arcane"

	mtlpzMatDefault  = "default"
	mtlpzMatTitanium = "titanium"
	mtlpzMatObsidian = "obsidian"
	mtlpzMatBrass    = "brass"
	mtlpzMatMarble   = "marble"
	mtlpzMatRust     = "rust"

	mtlpzDefaultStyle    = mtlpzStyleStarship
	mtlpzDefaultMaterial = mtlpzMatDefault
	mtlpzDefaultDiameter = 4.4
	mtlpzDefaultHeight   = 3.6
	mtlpzDefaultLit      = true
	mtlpzDefaultSeed     = int64(1)

	mtlpzMinDiameter = 2.0
	mtlpzMaxDiameter = 14.0
	mtlpzMinHeight   = 1.6
	mtlpzMaxHeight   = 12.0
)

type mtlpzOptions struct {
	Style    string
	Material string
	Diameter float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mtlpzReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Diameter    float64    `json:"diameter"`
	Height      float64    `json:"height"`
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

type mtlpzResult struct {
	clikit.Result
	mtlpzReport
}

func mtlpzValidStyle(s string) bool {
	switch s {
	case mtlpzStyleStarship, mtlpzStyleQuantum, mtlpzStyleArcane:
		return true
	default:
		return false
	}
}

func mtlpzValidMaterial(m string) bool {
	switch m {
	case mtlpzMatDefault, mtlpzMatTitanium, mtlpzMatObsidian, mtlpzMatBrass, mtlpzMatMarble, mtlpzMatRust:
		return true
	default:
		return false
	}
}

// mtlpzOnly are the flags that only the -style values of gen mesh teleporter read that build the starship, quantum and arcane teleporter pads kiln gen mesh teleporterpad made, before it was merged into teleporter, under that builder's own style names, which mtlpzValidStyle accepts.
var mtlpzOnly = []string{"diameter", "height"}

// mtlpzFlags are those styles' own flags.
type mtlpzFlags struct {
	diameter float64
	height   float64
}

func (f *mtlpzFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.diameter, "diameter", mtlpzDefaultDiameter, "with -style starship, quantum or arcane, overall platform `diameter` in meters (2.0..14.0)")
	fs.Float64Var(&f.height, "height", mtlpzDefaultHeight, "with -style starship, quantum or arcane, overall pylon or arch `height` in meters (1.6..12.0)")
}

// mtlpzArgs are the teleporter flags those presets read besides their own.
type mtlpzArgs struct {
	preset string
	finish string
	active bool
	seed   int64
	out    string
	asJSON bool
	flags  mtlpzFlags
}

func mtlpzPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mtlpzRun builds -style starship, quantum or arcane with those builds' own defaults for every flag left unset: a 4.4 m platform, 3.6 m high, -finish default, -active and seed 1.
func mtlpzRun(a *clikit.IO, set map[string]bool, v mtlpzArgs) error {
	for _, name := range []string{"scale", "pylons", "color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	material := mtlpzPick(set, "finish", v.finish, mtlpzDefaultMaterial)
	matNorm := strings.ToLower(strings.TrimSpace(material))
	if !mtlpzValidMaterial(matNorm) {
		return clikit.Usagef("-finish must be default, titanium, obsidian, brass, marble, or rust with -style %s, got %q", v.preset, material)
	}
	diameter, height := v.flags.diameter, v.flags.height
	if math.IsNaN(diameter) || math.IsInf(diameter, 0) || diameter < mtlpzMinDiameter || diameter > mtlpzMaxDiameter {
		return clikit.Usagef("-diameter must be finite and in [%.1f, %.1f], got %v", mtlpzMinDiameter, mtlpzMaxDiameter, diameter)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mtlpzMinHeight || height > mtlpzMaxHeight {
		return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mtlpzMinHeight, mtlpzMaxHeight, height)
	}

	opts := mtlpzOptions{
		Style:    v.preset,
		Material: matNorm,
		Diameter: diameter,
		Height:   height,
		Lit:      mtlpzPick(set, "active", v.active, mtlpzDefaultLit),
		Seed:     mtlpzPick(set, "seed", v.seed, mtlpzDefaultSeed),
	}

	rep, err := mtlpzWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mtlpzResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshteleporter"},
		mtlpzReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, diameter=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Diameter, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mtlpzRNG struct {
	state uint64
}

func mtlpzNewRNG(seed int64) *mtlpzRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtlpzRNG{state: s}
}

func (r *mtlpzRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mtlpzRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtlpzRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mtlpzTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mtlpzIdentity() mtlpzTransform {
	return mtlpzTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mtlpzTranslate(x, y, z float64) mtlpzTransform {
	t := mtlpzIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mtlpzRotX(rad float64) mtlpzTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtlpzTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mtlpzRotY(rad float64) mtlpzTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtlpzTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mtlpzRotZ(rad float64) mtlpzTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtlpzTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mtlpzTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mtlpzTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mtlpzTransform) then(local mtlpzTransform) mtlpzTransform {
	return mtlpzTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mtlpzTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mtlpzTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mtlpzSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtlpzBuckets struct {
	base    *mtlpzSubmesh
	frame   *mtlpzSubmesh
	deck    *mtlpzSubmesh
	trim    *mtlpzSubmesh
	conduit *mtlpzSubmesh
	glass   *mtlpzSubmesh
	core    *mtlpzSubmesh
	accent  *mtlpzSubmesh
}

func mtlpzNewBuckets() *mtlpzBuckets {
	return &mtlpzBuckets{
		base:    &mtlpzSubmesh{},
		frame:   &mtlpzSubmesh{},
		deck:    &mtlpzSubmesh{},
		trim:    &mtlpzSubmesh{},
		conduit: &mtlpzSubmesh{},
		glass:   &mtlpzSubmesh{},
		core:    &mtlpzSubmesh{},
		accent:  &mtlpzSubmesh{},
	}
}

func (b *mtlpzBuckets) all() []*mtlpzSubmesh {
	return []*mtlpzSubmesh{
		b.base, b.frame, b.deck, b.trim,
		b.conduit, b.glass, b.core, b.accent,
	}
}

func (m *mtlpzSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mtlpzFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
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

func (m *mtlpzSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mtlpzSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mtlpzFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mtlpzSubmesh) addBox(t mtlpzTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	uX, uY, uZ := float32(sx), float32(sy), float32(sz)

	// +Z face
	m.addQuad(
		t.point(-hx, -hy, hz), t.point(hx, -hy, hz),
		t.point(hx, hy, hz), t.point(-hx, hy, hz),
		t.normal(0, 0, 1), 0, 0, uX, uY,
	)
	// -Z face
	m.addQuad(
		t.point(hx, -hy, -hz), t.point(-hx, -hy, -hz),
		t.point(-hx, hy, -hz), t.point(hx, hy, -hz),
		t.normal(0, 0, -1), 0, 0, uX, uY,
	)
	// +X face
	m.addQuad(
		t.point(hx, -hy, hz), t.point(hx, -hy, -hz),
		t.point(hx, hy, -hz), t.point(hx, hy, hz),
		t.normal(1, 0, 0), 0, 0, uZ, uY,
	)
	// -X face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(-hx, -hy, hz),
		t.point(-hx, hy, hz), t.point(-hx, hy, -hz),
		t.normal(-1, 0, 0), 0, 0, uZ, uY,
	)
	// +Y face
	m.addQuad(
		t.point(-hx, hy, hz), t.point(hx, hy, hz),
		t.point(hx, hy, -hz), t.point(-hx, hy, -hz),
		t.normal(0, 1, 0), 0, 0, uX, uZ,
	)
	// -Y face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(hx, -hy, -hz),
		t.point(hx, -hy, hz), t.point(-hx, -hy, hz),
		t.normal(0, -1, 0), 0, 0, uX, uZ,
	)
}

// addBeam builds a rectangular beam connecting p0 to p1 with cross-section w x h.
func (m *mtlpzSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	invL := 1.0 / length
	fwd := [3]float64{dx * invL, dy * invL, dz * invL}
	upRef := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.96 {
		upRef = [3]float64{1, 0, 0}
	}
	rx := upRef[1]*fwd[2] - upRef[2]*fwd[1]
	ry := upRef[2]*fwd[0] - upRef[0]*fwd[2]
	rz := upRef[0]*fwd[1] - upRef[1]*fwd[0]
	rLen := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rLen < 1e-12 {
		return
	}
	right := [3]float64{rx / rLen, ry / rLen, rz / rLen}
	up := [3]float64{
		fwd[1]*right[2] - fwd[2]*right[1],
		fwd[2]*right[0] - fwd[0]*right[2],
		fwd[0]*right[1] - fwd[1]*right[0],
	}
	t := mtlpzTransform{
		pos:   [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5},
		right: right,
		up:    up,
		fwd:   fwd,
	}
	m.addBox(t, w, h, length)
}

// addCylinder builds a vertical tapered cylinder centered at t.pos along local Y in [-h/2, +h/2].
func (m *mtlpzSubmesh) addCylinder(t mtlpzTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) || segs < 3 {
		return
	}
	hy := h * 0.5
	slopeY := (rBot - rTop) / h
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vH := float32(h)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := t.normal(c0, slopeY, s0)
			n1 := t.normal(c1, slopeY, s1)
			i0 := m.addVertex(t.point(rBot*c0, -hy, rBot*s0), n0, u0, 0)
			i1 := m.addVertex(t.point(rBot*c1, -hy, rBot*s1), n1, u1, 0)
			i2 := m.addVertex(t.point(rTop*c1, hy, rTop*s1), n1, u1, vH)
			i3 := m.addVertex(t.point(rTop*c0, hy, rTop*s0), n0, u0, vH)
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		} else if rTop <= 1e-6 {
			p0 := t.point(rBot*c0, -hy, rBot*s0)
			p1 := t.point(rBot*c1, -hy, rBot*s1)
			pTop := t.point(0, hy, 0)
			m.addTriAuto(p0, pTop, p1, u0, 0, (u0+u1)*0.5, vH, u1, 0)
		} else {
			p0 := t.point(rTop*c0, hy, rTop*s0)
			p1 := t.point(rTop*c1, hy, rTop*s1)
			pBot := t.point(0, -hy, 0)
			m.addTriAuto(p0, p1, pBot, u0, vH, u1, vH, (u0+u1)*0.5, 0)
		}
	}

	if capTop && rTop > 1e-6 {
		nUp := t.normal(0, 1, 0)
		center := m.addVertex(t.point(0, hy, 0), nUp, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(t.point(rTop*c, hy, rTop*s), nUp, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[next], ring[i])
		}
	}

	if capBot && rBot > 1e-6 {
		nDn := t.normal(0, -1, 0)
		center := m.addVertex(t.point(0, -hy, 0), nDn, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(t.point(rBot*c, -hy, rBot*s), nDn, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[i], ring[next])
		}
	}
}

// addRing builds a hollow cylindrical annulus centered at t.pos along local Y in [-h/2, +h/2].
func (m *mtlpzSubmesh) addRing(t mtlpzTransform, rIn, rOut, h float64, segs int) {
	if h <= 1e-6 || rOut <= rIn+1e-6 || rIn < 1e-6 || segs < 3 {
		return
	}
	hy := h * 0.5
	nUp := t.normal(0, 1, 0)
	nDn := t.normal(0, -1, 0)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vH := float32(h)

		// Outer wall
		no0 := t.normal(c0, 0, s0)
		no1 := t.normal(c1, 0, s1)
		o0 := m.addVertex(t.point(rOut*c0, -hy, rOut*s0), no0, u0, 0)
		o1 := m.addVertex(t.point(rOut*c1, -hy, rOut*s1), no1, u1, 0)
		o2 := m.addVertex(t.point(rOut*c1, hy, rOut*s1), no1, u1, vH)
		o3 := m.addVertex(t.point(rOut*c0, hy, rOut*s0), no0, u0, vH)
		m.indices = append(m.indices, o0, o2, o1, o0, o3, o2)

		// Inner wall
		ni0 := t.normal(-c0, 0, -s0)
		ni1 := t.normal(-c1, 0, -s1)
		in0 := m.addVertex(t.point(rIn*c0, -hy, rIn*s0), ni0, u0, 0)
		in1 := m.addVertex(t.point(rIn*c1, -hy, rIn*s1), ni1, u1, 0)
		in2 := m.addVertex(t.point(rIn*c1, hy, rIn*s1), ni1, u1, vH)
		in3 := m.addVertex(t.point(rIn*c0, hy, rIn*s0), ni0, u0, vH)
		m.indices = append(m.indices, in0, in1, in2, in0, in2, in3)

		// Top face
		t0 := m.addVertex(t.point(rIn*c0, hy, rIn*s0), nUp, u0, 0)
		t1 := m.addVertex(t.point(rOut*c0, hy, rOut*s0), nUp, u0, 1)
		t2 := m.addVertex(t.point(rOut*c1, hy, rOut*s1), nUp, u1, 1)
		t3 := m.addVertex(t.point(rIn*c1, hy, rIn*s1), nUp, u1, 0)
		m.indices = append(m.indices, t0, t2, t1, t0, t3, t2)

		// Bottom face
		b0 := m.addVertex(t.point(rIn*c0, -hy, rIn*s0), nDn, u0, 0)
		b1 := m.addVertex(t.point(rOut*c0, -hy, rOut*s0), nDn, u0, 1)
		b2 := m.addVertex(t.point(rOut*c1, -hy, rOut*s1), nDn, u1, 1)
		b3 := m.addVertex(t.point(rIn*c1, -hy, rIn*s1), nDn, u1, 0)
		m.indices = append(m.indices, b0, b1, b2, b0, b2, b3)
	}
}

// addTorusArc builds a tubular arc in the local XY plane (center at origin, angle 0 on +X, PI/2 on +Y).
func (m *mtlpzSubmesh) addTorusArc(t mtlpzTransform, majorR, minorR, startRad, endRad float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 2 || minorSegs < 3 {
		return
	}
	closed := math.Abs((endRad-startRad)-2*math.Pi) < 1e-4
	ringCount := majorSegs + 1
	ringVerts := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		frac := float64(i) / float64(majorSegs)
		theta := startRad + (endRad-startRad)*frac
		ct, st := math.Cos(theta), math.Sin(theta)
		ringVerts[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx := r * ct
			ly := r * st
			lz := minorR * sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			ringVerts[i][j] = m.addVertex(
				t.point(lx, ly, lz),
				t.normal(nx, ny, nz),
				float32(frac*4.0),
				float32(j)/float32(minorSegs),
			)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := ringVerts[i][j]
			b := ringVerts[i+1][j]
			c := ringVerts[i+1][j+1]
			d := ringVerts[i][j+1]
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
	if !closed {
		addEndCap := func(theta float64, flip bool) {
			ct, st := math.Cos(theta), math.Sin(theta)
			cx, cy := majorR*ct, majorR*st
			// Tangent along increasing theta is (-st, ct, 0)
			tx, ty := -st, ct
			if !flip {
				tx, ty = -tx, -ty
			}
			nCap := t.normal(tx, ty, 0)
			center := m.addVertex(t.point(cx, cy, 0), nCap, 0.5, 0.5)
			capRing := make([]uint32, minorSegs)
			for j := 0; j < minorSegs; j++ {
				phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
				cp, sp := math.Cos(phi), math.Sin(phi)
				r := majorR + minorR*cp
				capRing[j] = m.addVertex(t.point(r*ct, r*st, minorR*sp), nCap, float32(0.5+0.5*cp), float32(0.5+0.5*sp))
			}
			for j := 0; j < minorSegs; j++ {
				next := (j + 1) % minorSegs
				if flip {
					m.indices = append(m.indices, center, capRing[next], capRing[j])
				} else {
					m.indices = append(m.indices, center, capRing[j], capRing[next])
				}
			}
		}
		addEndCap(startRad, false)
		addEndCap(endRad, true)
	}
}

// addCrystal builds a faceted arcane crystal with base at y=0 and pointed apex at y=h.
func (m *mtlpzSubmesh) addCrystal(t mtlpzTransform, radius, h float64, sides int) {
	if radius <= 1e-6 || h <= 1e-6 || sides < 4 {
		return
	}
	shoulderY := h * 0.68
	rBase := radius * 0.72
	rMid := radius
	apex := t.point(0, h, 0)
	botCenter := t.point(0, 0, 0)
	for i := 0; i < sides; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(sides)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)

		b0 := t.point(rBase*c0, 0, rBase*s0)
		b1 := t.point(rBase*c1, 0, rBase*s1)
		sPt0 := t.point(rMid*c0, shoulderY, rMid*s0)
		sPt1 := t.point(rMid*c1, shoulderY, rMid*s1)

		// Lower prism facet (flat shaded)
		nSide := mtlpzFaceNormal(b0, sPt1, b1)
		m.addQuad(b0, sPt0, sPt1, b1, nSide, u0, 0, u1, 0.7)
		// Upper pyramid facet
		m.addTriAuto(sPt0, apex, sPt1, u0, 0.7, (u0+u1)*0.5, 1.0, u1, 0.7)
		// Bottom cap triangle
		m.addTriAuto(botCenter, b0, b1, 0.5, 0.5, u0, 0, u1, 0)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Starship Transporter Chamber Dais
// -----------------------------------------------------------------------------

func mtlpzBuildStarship(b *mtlpzBuckets, opts mtlpzOptions, rng *mtlpzRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	tier1H := math.Max(0.14, H*0.045)
	tier2H := math.Max(0.12, H*0.04)
	tier3H := math.Max(0.08, H*0.025)
	deckY := tier1H + tier2H + tier3H

	// 3-step concentric dais plinth.
	b.base.addCylinder(mtlpzTranslate(0, tier1H*0.5, 0), R, R*0.97, tier1H, 32, true, true)
	b.base.addCylinder(mtlpzTranslate(0, tier1H+tier2H*0.5, 0), R*0.90, R*0.87, tier2H, 32, true, true)
	b.deck.addCylinder(mtlpzTranslate(0, tier1H+tier2H+tier3H*0.5, 0), R*0.81, R*0.80, tier3H, 32, true, true)

	// Metallic bevel collar rings at tier boundaries.
	b.trim.addRing(mtlpzTranslate(0, tier1H+0.01, 0), R*0.89, R*0.97, 0.03, 32)
	b.trim.addRing(mtlpzTranslate(0, tier1H+tier2H+0.01, 0), R*0.80, R*0.875, 0.03, 32)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.015, 0), R*0.75, R*0.805, 0.035, 32)

	// Front boarding stairs (+Z side).
	stairW := R * 0.64
	stepDepth := R * 0.14
	for s := 0; s < 3; s++ {
		sy := (float64(3-s) / 3.0) * deckY
		sz := R*0.80 + stepDepth*(float64(s)+0.45)
		b.base.addBox(mtlpzTranslate(0, sy*0.5, sz), stairW, sy, stepDepth*1.08)
		b.trim.addBox(mtlpzTranslate(0, sy+0.01, sz+stepDepth*0.42), stairW*0.96, 0.02, 0.04)
		b.accent.addBox(mtlpzTranslate(0, sy-0.015, sz+stepDepth*0.54), stairW*0.82, 0.022, 0.015)
	}
	// Low side stair cheeks.
	for _, side := range []float64{-1, 1} {
		b.frame.addBox(mtlpzTranslate(side*(stairW*0.5+0.05), deckY*0.52, R*0.80+stepDepth*1.4), 0.09, deckY*1.04, stepDepth*3.0)
	}

	// Central glowing transporter core disc + protective lens + concentric emitter rings.
	coreR := R * 0.25
	b.core.addCylinder(mtlpzTranslate(0, deckY+0.012, 0), coreR, coreR*0.98, 0.024, 32, true, true)
	b.glass.addCylinder(mtlpzTranslate(0, deckY+0.028, 0), coreR*0.96, coreR*0.92, 0.012, 32, true, true)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.022, 0), coreR*0.98, coreR*1.12, 0.045, 32)

	// Two outer concentric emitter rings.
	b.core.addRing(mtlpzTranslate(0, deckY+0.016, 0), R*0.37, R*0.41, 0.025, 36)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.020, 0), R*0.41, R*0.45, 0.036, 36)
	b.accent.addRing(mtlpzTranslate(0, deckY+0.014, 0), R*0.67, R*0.70, 0.022, 36)

	// 6 hexagonal individual transporter sub-pads around the central core.
	subPadOrbit := R * 0.54
	subPadR := R * 0.125
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		px := subPadOrbit * math.Cos(ang)
		pz := subPadOrbit * math.Sin(ang)
		b.trim.addRing(mtlpzTranslate(px, deckY+0.025, pz), subPadR*0.82, subPadR, 0.042, 20)
		b.core.addCylinder(mtlpzTranslate(px, deckY+0.018, pz), subPadR*0.82, subPadR*0.80, 0.026, 20, true, true)
		b.glass.addCylinder(mtlpzTranslate(px, deckY+0.033, pz), subPadR*0.78, subPadR*0.74, 0.010, 20, true, true)
		// Radial energy conduit from center to each sub-pad.
		p0 := [3]float64{coreR * 1.08 * math.Cos(ang), deckY + 0.015, coreR * 1.08 * math.Sin(ang)}
		p1 := [3]float64{(subPadOrbit - subPadR) * math.Cos(ang), deckY + 0.015, (subPadOrbit - subPadR) * math.Sin(ang)}
		b.accent.addBeam(p0, p1, 0.04, 0.02)
	}

	// 5 perimeter canted vertical energy pylons (leaving +Z boarding stairs open).
	pylonAngles := []float64{
		-math.Pi * 0.85,
		-math.Pi * 0.62,
		-math.Pi * 0.38,
		-math.Pi * 0.15,
		math.Pi * 0.14,
		math.Pi * 0.86,
	}
	canopyY := H * 0.88
	pylonBaseR := R * 0.84
	canopyR := R * 0.72
	for idx, ang := range pylonAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		bx, bz := pylonBaseR*ca, pylonBaseR*sa
		tx, tz := canopyR*ca, canopyR*sa
		jitter := rng.rangeF(-0.02, 0.02)

		// Anchor foot on tier 2.
		footT := mtlpzTranslate(bx, tier1H+tier2H+0.12, bz).then(mtlpzRotY(-ang + math.Pi*0.5))
		b.frame.addBox(footT, 0.28, 0.24, 0.34)
		b.trim.addBox(footT.then(mtlpzTranslate(0, 0.14, 0)), 0.32, 0.04, 0.38)

		// Main canted pylon spine from foot to overhead canopy.
		pBot := [3]float64{bx, tier1H + tier2H + 0.16, bz}
		pTop := [3]float64{tx, canopyY, tz}
		b.frame.addBeam(pBot, pTop, 0.18, 0.24)

		// Inner glowing phase-transition strip facing center.
		inOffset := 0.11
		pGlowBot := [3]float64{bx - ca*inOffset, deckY + 0.22, bz - sa*inOffset}
		pGlowTop := [3]float64{tx - ca*inOffset, canopyY - 0.16, tz - sa*inOffset}
		b.accent.addBeam(pGlowBot, pGlowTop, 0.055, 0.045)

		// External cooling ribs along each pylon.
		ribs := 4 + (idx % 2)
		for r := 1; r <= ribs; r++ {
			f := float64(r) / float64(ribs+1)
			rx := bx + (tx-bx)*f + ca*0.13
			ry := pBot[1] + (pTop[1]-pBot[1])*f + jitter
			rz := bz + (tz-bz)*f + sa*0.13
			ribT := mtlpzTranslate(rx, ry, rz).then(mtlpzRotY(-ang + math.Pi*0.5))
			b.trim.addBox(ribT, 0.24, 0.05, 0.10)
		}

		// Floor power conduit from pylon base inward.
		b.conduit.addBeam(
			[3]float64{bx * 0.96, deckY + 0.03, bz * 0.96},
			[3]float64{R * 0.72 * ca, deckY + 0.03, R * 0.72 * sa},
			0.08, 0.05,
		)
	}

	// Overhead circular phase-transition collector canopy.
	canopyThick := math.Max(0.16, H*0.055)
	b.frame.addRing(mtlpzTranslate(0, canopyY, 0), canopyR*0.58, canopyR*1.06, canopyThick, 32)
	b.trim.addRing(mtlpzTranslate(0, canopyY+canopyThick*0.52, 0), canopyR*0.64, canopyR*1.02, 0.05, 32)
	b.core.addRing(mtlpzTranslate(0, canopyY-canopyThick*0.50, 0), canopyR*0.68, canopyR*0.88, 0.04, 32)
	b.glass.addRing(mtlpzTranslate(0, canopyY-canopyThick*0.56, 0), canopyR*0.66, canopyR*0.90, 0.02, 32)

	// Upper collector dome cap and radial sensor spokes.
	domeH := H - (canopyY + canopyThick*0.5)
	if domeH > 0.08 {
		b.frame.addCylinder(mtlpzTranslate(0, canopyY+canopyThick*0.5+domeH*0.5, 0), canopyR*0.62, canopyR*0.36, domeH, 24, true, true)
		b.core.addCylinder(mtlpzTranslate(0, canopyY-canopyThick*0.2, 0), canopyR*0.28, canopyR*0.24, 0.06, 24, true, true)
	}
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		p0 := [3]float64{canopyR * 0.24 * math.Cos(ang), canopyY, canopyR * 0.24 * math.Sin(ang)}
		p1 := [3]float64{canopyR * 0.62 * math.Cos(ang), canopyY, canopyR * 0.62 * math.Sin(ang)}
		b.trim.addBeam(p0, p1, 0.08, 0.09)
	}

	// Side operator control console at front-right perimeter (+X, +Z).
	cAng := math.Pi * 0.30
	cDist := R * 1.18
	cx, cz := cDist*math.Cos(cAng), cDist*math.Sin(cAng)
	cBase := mtlpzTranslate(cx, 0, cz).then(mtlpzRotY(-cAng + math.Pi*0.5))
	consoleH := math.Min(1.12, H*0.36)

	b.base.addBox(cBase.then(mtlpzTranslate(0, 0.06, 0)), 0.92, 0.12, 0.56)
	b.conduit.addBox(cBase.then(mtlpzTranslate(0, consoleH*0.5, 0)), 0.72, consoleH, 0.40)
	b.trim.addBox(cBase.then(mtlpzTranslate(0, consoleH*0.5, 0.21)), 0.64, consoleH*0.75, 0.03)

	// Angled LCARS desk and dual screen top.
	deskT := cBase.then(mtlpzTranslate(0, consoleH+0.04, 0.04)).then(mtlpzRotX(-0.36))
	b.frame.addBox(deskT, 0.96, 0.10, 0.54)
	b.glass.addBox(deskT.then(mtlpzTranslate(0, 0.055, 0)), 0.84, 0.02, 0.42)
	// Glowing readout bars and transport slider tracks.
	for i := -1; i <= 1; i++ {
		b.accent.addBox(deskT.then(mtlpzTranslate(float64(i)*0.22, 0.068, 0.08)), 0.14, 0.012, 0.18)
	}
	b.core.addBox(deskT.then(mtlpzTranslate(0, 0.068, -0.10)), 0.72, 0.012, 0.10)

	// Armored floor conduit linking console to dais.
	b.conduit.addBeam(
		[3]float64{cx * 0.86, 0.05, cz * 0.86},
		[3]float64{R * 0.92 * math.Cos(cAng), 0.05, R * 0.92 * math.Sin(cAng)},
		0.14, 0.08,
	)
}

// -----------------------------------------------------------------------------
// Style 2: Industrial Quantum Matter-Relay Portal Ring
// -----------------------------------------------------------------------------

func mtlpzBuildQuantum(b *mtlpzBuckets, opts mtlpzOptions, rng *mtlpzRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	plinth1H := math.Max(0.16, H*0.05)
	plinth2H := math.Max(0.14, H*0.04)
	deckY := plinth1H + plinth2H

	// Octagonal heavy industrial plinth + grated inner deck.
	b.base.addCylinder(mtlpzTranslate(0, plinth1H*0.5, 0), R*1.04, R*1.00, plinth1H, 8, true, true)
	b.deck.addCylinder(mtlpzTranslate(0, plinth1H+plinth2H*0.5, 0), R*0.88, R*0.86, plinth2H, 16, true, true)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.02, 0), R*0.76, R*0.86, 0.05, 16)

	// 8 perimeter bumper anchor blocks.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		bx := R * 0.95 * math.Cos(ang)
		bz := R * 0.95 * math.Sin(ang)
		bt := mtlpzTranslate(bx, plinth1H+0.07, bz).then(mtlpzRotY(-ang))
		b.frame.addBox(bt, 0.24, 0.16, 0.34)
		b.trim.addBox(bt.then(mtlpzTranslate(0, 0.09, 0)), 0.26, 0.03, 0.36)
	}

	// Opposing industrial access ramps (+Z and -Z).
	rampW := R * 0.58
	rampLen := R * 0.42
	for _, dir := range []float64{1, -1} {
		// Sloped ramp deck.
		slopeAngle := math.Atan2(deckY, rampLen) * dir
		rz := dir * (R*0.86 + rampLen*0.48)
		rt := mtlpzTranslate(0, deckY*0.5, rz).then(mtlpzRotX(slopeAngle))
		b.deck.addBox(rt, rampW, 0.08, math.Hypot(rampLen, deckY))
		// Side safety curbs.
		for _, side := range []float64{-1, 1} {
			b.frame.addBox(mtlpzTranslate(side*(rampW*0.5+0.05), deckY*0.58, rz), 0.10, deckY*1.16, rampLen*0.95)
			b.accent.addBox(mtlpzTranslate(side*(rampW*0.5+0.05), deckY*1.18, rz), 0.05, 0.03, rampLen*0.75)
		}
	}

	// Recessed quantum emitter well, electromagnetic rings, and glowing core disc.
	coreR := R * 0.42
	b.core.addCylinder(mtlpzTranslate(0, deckY+0.015, 0), coreR, coreR*0.98, 0.03, 32, true, true)
	b.glass.addCylinder(mtlpzTranslate(0, deckY+0.034, 0), coreR*0.94, coreR*0.90, 0.014, 32, true, true)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.035, 0), coreR*0.98, coreR*1.14, 0.07, 32)
	b.core.addRing(mtlpzTranslate(0, deckY+0.025, 0), R*0.56, R*0.62, 0.03, 32)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.032, 0), R*0.62, R*0.69, 0.055, 32)

	// 4 heavy radial busbars feeding the central core.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.conduit.addBeam(
			[3]float64{coreR * 1.10 * ca, deckY + 0.04, coreR * 1.10 * sa},
			[3]float64{R * 0.84 * ca, deckY + 0.04, R * 0.84 * sa},
			0.14, 0.07,
		)
		b.accent.addBeam(
			[3]float64{coreR * 1.14 * ca, deckY + 0.08, coreR * 1.14 * sa},
			[3]float64{R * 0.80 * ca, deckY + 0.08, R * 0.80 * sa},
			0.04, 0.02,
		)
	}

	// Massive overhead quantum induction portal arch spanning X-axis.
	archMajorR := math.Min(R*0.86, (H-deckY)*0.82)
	if archMajorR < R*0.55 {
		archMajorR = R * 0.55
	}
	archCenterY := H - archMajorR - 0.18
	if archCenterY < deckY+0.35 {
		archCenterY = deckY + 0.35
	}
	archThick := math.Max(0.14, R*0.075)
	archT := mtlpzTranslate(0, archCenterY, 0)

	// Twin parallel structural arch ribs (front/back in Z).
	ribOffsetZ := archThick * 1.35
	b.frame.addTorusArc(archT.then(mtlpzTranslate(0, 0, -ribOffsetZ)), archMajorR, archThick, -0.18, math.Pi+0.18, 28, 10)
	b.frame.addTorusArc(archT.then(mtlpzTranslate(0, 0, ribOffsetZ)), archMajorR, archThick, -0.18, math.Pi+0.18, 28, 10)

	// Inner glowing plasma accelerator ring inside the portal bore.
	b.core.addTorusArc(archT, archMajorR-archThick*1.15, archThick*0.42, -0.12, math.Pi+0.12, 28, 10)
	b.glass.addTorusArc(archT, archMajorR-archThick*1.05, archThick*0.52, 0.05, math.Pi-0.05, 24, 8)

	// 9 electromagnetic field coil collars clamping the twin arch ribs.
	coilCount := 9
	for i := 0; i < coilCount; i++ {
		theta := 0.08 + (math.Pi-0.16)*float64(i)/float64(coilCount-1)
		ct, st := math.Cos(theta), math.Sin(theta)
		cx := archMajorR * ct
		cy := archCenterY + archMajorR*st
		collarT := mtlpzTranslate(cx, cy, 0).then(mtlpzRotZ(theta - math.Pi*0.5))
		b.trim.addBox(collarT, archThick*2.6, archThick*1.1, ribOffsetZ*2.6+archThick)
		b.accent.addBox(collarT.then(mtlpzTranslate(0, -archThick*0.7, 0)), archThick*1.2, 0.05, ribOffsetZ*1.6)
	}

	// Side A-frame arch stanchions & capacitor towers at -X and +X.
	for _, side := range []float64{-1, 1} {
		sx := side * archMajorR
		// Vertical main leg.
		b.frame.addBox(mtlpzTranslate(sx, (deckY+archCenterY)*0.5, 0), archThick*2.4, archCenterY-deckY+0.25, ribOffsetZ*2.8)
		// Heavy base anchor foot.
		b.base.addBox(mtlpzTranslate(sx, deckY+0.18, 0), archThick*3.4, 0.36, ribOffsetZ*3.4)
		// Angled outer buttress strut.
		b.frame.addBeam(
			[3]float64{side * (R * 1.02), plinth1H, 0},
			[3]float64{sx + side*archThick*0.5, archCenterY + archMajorR*0.25, 0},
			archThick*1.1, archThick*1.3,
		)
		// Twin industrial capacitor cylinders flanking each leg.
		for _, zOff := range []float64{-ribOffsetZ * 1.35, ribOffsetZ * 1.35} {
			capH := math.Min(1.25, (H-deckY)*0.42) + rng.rangeF(-0.04, 0.04)
			capX := sx + side*archThick*1.45
			b.conduit.addCylinder(mtlpzTranslate(capX, deckY+capH*0.5, zOff), 0.14, 0.14, capH, 12, true, true)
			b.trim.addRing(mtlpzTranslate(capX, deckY+capH*0.75, zOff), 0.135, 0.165, 0.06, 12)
			b.accent.addCylinder(mtlpzTranslate(capX, deckY+capH+0.04, zOff), 0.09, 0.09, 0.08, 12, true, true)
		}
		// Power feed cable from capacitor into arch.
		b.conduit.addBeam(
			[3]float64{sx + side*archThick*1.45, deckY + 0.55, 0},
			[3]float64{sx, deckY + 0.72, 0},
			0.11, 0.11,
		)
	}

	// Overhead apex warning beacon & cooling fin crown.
	apexY := archCenterY + archMajorR + archThick*1.15
	b.frame.addBox(mtlpzTranslate(0, apexY, 0), 0.52, 0.22, ribOffsetZ*2.2)
	b.accent.addCylinder(mtlpzTranslate(0, apexY+0.17, 0), 0.09, 0.07, 0.12, 12, true, true)

	// Ruggedized industrial control terminal at front-left (-X, +Z).
	tAng := math.Pi * 0.72
	tDist := R * 1.18
	tx, tz := tDist*math.Cos(tAng), tDist*math.Sin(tAng)
	termBase := mtlpzTranslate(tx, 0, tz).then(mtlpzRotY(-tAng + math.Pi*0.5))
	termH := math.Min(1.20, H*0.38)

	b.base.addBox(termBase.then(mtlpzTranslate(0, 0.07, 0)), 0.86, 0.14, 0.58)
	b.conduit.addBox(termBase.then(mtlpzTranslate(0, termH*0.5, 0)), 0.76, termH, 0.46)
	// Keyboard shelf.
	b.trim.addBox(termBase.then(mtlpzTranslate(0, termH*0.72, 0.28)), 0.72, 0.06, 0.26)
	// Hooded monitor screen.
	b.frame.addBox(termBase.then(mtlpzTranslate(0, termH+0.18, -0.04)), 0.74, 0.44, 0.34)
	b.glass.addBox(termBase.then(mtlpzTranslate(0, termH+0.18, 0.14)), 0.62, 0.34, 0.02)
	b.accent.addBox(termBase.then(mtlpzTranslate(0, termH+0.20, 0.155)), 0.52, 0.22, 0.012)
	// Heavy cable linking terminal to plinth.
	b.conduit.addBeam(
		[3]float64{tx * 0.88, 0.06, tz * 0.88},
		[3]float64{R * 0.92 * math.Cos(tAng), 0.06, R * 0.92 * math.Sin(tAng)},
		0.14, 0.09,
	)
}

// -----------------------------------------------------------------------------
// Style 3: Fantasy Runic Stone Waystone Teleporter
// -----------------------------------------------------------------------------

func mtlpzBuildArcane(b *mtlpzBuckets, opts mtlpzOptions, rng *mtlpzRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	tier1H := math.Max(0.18, H*0.055)
	tier2H := math.Max(0.16, H*0.045)
	deckY := tier1H + tier2H

	// Two stepped carved dodecagonal stone tiers.
	b.base.addCylinder(mtlpzTranslate(0, tier1H*0.5, 0), R*1.02, R*0.98, tier1H, 12, true, true)
	b.deck.addCylinder(mtlpzTranslate(0, tier1H+tier2H*0.5, 0), R*0.86, R*0.83, tier2H, 12, true, true)

	// Carved radial border curb stones with seeded micro-variation.
	slabCount := 12
	for i := 0; i < slabCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(slabCount)
		// Leave the front +Z entrance clear for stairs.
		if math.Abs(math.Sin(ang)-1.0) < 0.15 {
			continue
		}
		sx := R * 0.88 * math.Cos(ang)
		sz := R * 0.88 * math.Sin(ang)
		hVar := rng.rangeF(-0.015, 0.02)
		st := mtlpzTranslate(sx, deckY+0.03+hVar*0.5, sz).then(mtlpzRotY(-ang + math.Pi*0.5))
		b.trim.addBox(st, R*0.36, 0.07+hVar, 0.22)
	}

	// Ancient carved stone stairs at +Z.
	stairW := R * 0.62
	stepDepth := R * 0.16
	for s := 0; s < 3; s++ {
		sy := (float64(3-s) / 3.0) * deckY
		sz := R*0.82 + stepDepth*(float64(s)+0.45)
		b.base.addBox(mtlpzTranslate(0, sy*0.5, sz), stairW*(1.0+0.06*float64(s)), sy, stepDepth*1.05)
	}

	// Central glowing arcane summoning disc + protective runic ring + octagram inlays.
	coreR := R * 0.34
	b.core.addCylinder(mtlpzTranslate(0, deckY+0.014, 0), coreR, coreR*0.98, 0.028, 24, true, true)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.025, 0), coreR*0.98, coreR*1.12, 0.05, 24)
	b.accent.addRing(mtlpzTranslate(0, deckY+0.018, 0), R*0.52, R*0.57, 0.025, 24)
	b.trim.addRing(mtlpzTranslate(0, deckY+0.022, 0), R*0.57, R*0.64, 0.04, 24)

	// Inscribed glowing octagram (two rotated squares) & 8 radial rune conduits.
	for sq := 0; sq < 2; sq++ {
		rot := float64(sq) * math.Pi * 0.25
		octR := R * 0.54
		for k := 0; k < 4; k++ {
			a0 := rot + float64(k)*math.Pi*0.5
			a1 := rot + float64(k+1)*math.Pi*0.5
			b.accent.addBeam(
				[3]float64{octR * math.Cos(a0), deckY + 0.022, octR * math.Sin(a0)},
				[3]float64{octR * math.Cos(a1), deckY + 0.022, octR * math.Sin(a1)},
				0.045, 0.018,
			)
		}
	}
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.conduit.addBeam(
			[3]float64{coreR * 1.12 * ca, deckY + 0.014, coreR * 1.12 * sa},
			[3]float64{R * 0.78 * ca, deckY + 0.014, R * 0.78 * sa},
			0.11, 0.024,
		)
		b.accent.addBeam(
			[3]float64{coreR * 1.14 * ca, deckY + 0.024, coreR * 1.14 * sa},
			[3]float64{R * 0.76 * ca, deckY + 0.024, R * 0.76 * sa},
			0.038, 0.016,
		)
	}

	// 5 tall carved standing waystone monoliths in a horseshoe around the rear & sides.
	monolithAngles := []float64{
		-math.Pi * 0.88,
		-math.Pi * 0.68,
		-math.Pi * 0.50,
		-math.Pi * 0.32,
		-math.Pi * 0.12,
	}
	monolithTops := make([][3]float64, len(monolithAngles))
	for i, ang := range monolithAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Rear center monolith is tallest, stepping gracefully down toward sides.
		heightScale := 0.84 + 0.16*math.Abs(math.Sin(ang)) + rng.rangeF(-0.03, 0.03)
		mH := (H - deckY) * heightScale
		if mH < 1.0 {
			mH = 1.0
		}
		mx, mz := R*0.86*ca, R*0.86*sa
		mt := mtlpzTranslate(mx, deckY, mz).then(mtlpzRotY(-ang + math.Pi*0.5))

		// Stepped plinth collar.
		b.base.addBox(mt.then(mtlpzTranslate(0, 0.14, 0)), 0.58, 0.28, 0.44)
		b.trim.addBox(mt.then(mtlpzTranslate(0, 0.30, 0)), 0.52, 0.07, 0.38)

		// Tapered monolith shaft (6-sided hewn obelisk).
		b.frame.addCylinder(mt.then(mtlpzTranslate(0, 0.30+mH*0.44, 0)), 0.26, 0.19, mH*0.88, 6, true, true)
		// Pointed capstone crown.
		b.frame.addCylinder(mt.then(mtlpzTranslate(0, 0.30+mH*0.94, 0)), 0.21, 0.02, mH*0.18, 6, true, true)

		// Carved glowing vertical rune channel facing inward toward the pad center.
		b.accent.addBox(mt.then(mtlpzTranslate(0, 0.34+mH*0.42, 0.20)), 0.06, mH*0.64, 0.04)
		// Horizontal rune cross-glyphs.
		for g := 0; g < 3; g++ {
			gy := 0.48 + mH*0.18*float64(g+1)
			b.accent.addBox(mt.then(mtlpzTranslate(0, gy, 0.21)), 0.18, 0.04, 0.03)
		}

		monolithTops[i] = [3]float64{mx, deckY + 0.30 + mH*0.84, mz}
	}

	// Ancient stone lintel arch beams linking the 3 central rear monoliths.
	b.frame.addBeam(monolithTops[1], monolithTops[2], 0.24, 0.28)
	b.frame.addBeam(monolithTops[2], monolithTops[3], 0.24, 0.28)
	b.trim.addBeam(
		[3]float64{monolithTops[1][0], monolithTops[1][1] + 0.16, monolithTops[1][2]},
		[3]float64{monolithTops[2][0], monolithTops[2][1] + 0.16, monolithTops[2][2]},
		0.28, 0.06,
	)
	b.trim.addBeam(
		[3]float64{monolithTops[2][0], monolithTops[2][1] + 0.16, monolithTops[2][2]},
		[3]float64{monolithTops[3][0], monolithTops[3][1] + 0.16, monolithTops[3][2]},
		0.28, 0.06,
	)

	// Floating arcane crown ring suspended above the central circle.
	crownY := deckY + (H-deckY)*0.82
	b.trim.addRing(mtlpzTranslate(0, crownY, 0), R*0.30, R*0.38, 0.08, 24)
	b.core.addRing(mtlpzTranslate(0, crownY, 0), R*0.26, R*0.30, 0.05, 24)

	// Crystal focus nodes flanking the front stairs (+X/+Z and -X/+Z) and outer perimeter.
	crystalAngles := []float64{math.Pi * 0.28, math.Pi * 0.72, math.Pi * 0.06, math.Pi * 0.94}
	for idx, ang := range crystalAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		dist := R * 1.06
		if idx >= 2 {
			dist = R * 0.96
		}
		px, pz := dist*ca, dist*sa
		pedH := 0.56 + rng.rangeF(-0.06, 0.08)
		pedT := mtlpzTranslate(px, 0, pz).then(mtlpzRotY(-ang))

		// Carved stone focus pedestal.
		b.base.addCylinder(pedT.then(mtlpzTranslate(0, pedH*0.5, 0)), 0.28, 0.22, pedH, 6, true, true)
		b.trim.addCylinder(pedT.then(mtlpzTranslate(0, pedH+0.04, 0)), 0.26, 0.24, 0.08, 6, true, true)

		// Main faceted focus crystal (glass outer shell + glowing core).
		crysH := 0.62 + rng.rangeF(-0.08, 0.12)
		crysR := 0.14
		crysT := pedT.then(mtlpzTranslate(0, pedH+0.07, 0))
		b.glass.addCrystal(crysT, crysR, crysH, 6)
		b.core.addCrystal(crysT.then(mtlpzTranslate(0, 0.04, 0)), crysR*0.62, crysH*0.76, 6)

		// Two smaller satellite crystal shards tilted outward.
		for _, sSide := range []float64{-1, 1} {
			shardT := crysT.then(mtlpzTranslate(sSide*0.12, -0.02, 0.06)).then(mtlpzRotZ(-sSide * 0.34))
			b.glass.addCrystal(shardT, crysR*0.52, crysH*0.52, 5)
			b.accent.addCrystal(shardT.then(mtlpzTranslate(0, 0.02, 0)), crysR*0.32, crysH*0.38, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// PBR Material Palette (style + material preset + lit toggle)
// -----------------------------------------------------------------------------

type mtlpzPalette struct {
	baseCol    [3]float32
	baseR      float32
	baseM      float32
	frameCol   [3]float32
	frameR     float32
	frameM     float32
	deckCol    [3]float32
	deckR      float32
	deckM      float32
	trimCol    [3]float32
	trimR      float32
	trimM      float32
	conduitCol [3]float32
	conduitR   float32
	conduitM   float32
	glassCol   [3]float32
	coreCol    [3]float32
	coreEm     math3d.Vec3
	accentCol  [3]float32
	accentEm   math3d.Vec3
}

func mtlpzResolvePalette(style, matPreset string, lit bool) mtlpzPalette {
	var p mtlpzPalette
	switch style {
	case mtlpzStyleQuantum:
		p = mtlpzPalette{
			baseCol:    [3]float32{0.24, 0.26, 0.29},
			baseR:      0.74,
			baseM:      0.28,
			frameCol:   [3]float32{0.31, 0.35, 0.39},
			frameR:     0.46,
			frameM:     0.72,
			deckCol:    [3]float32{0.19, 0.21, 0.24},
			deckR:      0.58,
			deckM:      0.62,
			trimCol:    [3]float32{0.78, 0.56, 0.22},
			trimR:      0.34,
			trimM:      0.86,
			conduitCol: [3]float32{0.15, 0.16, 0.18},
			conduitR:   0.64,
			conduitM:   0.45,
			glassCol:   [3]float32{0.58, 0.84, 0.92},
			coreCol:    [3]float32{0.22, 0.88, 1.00},
			coreEm:     math3d.Vec3{X: 0.45, Y: 2.20, Z: 2.80},
			accentCol:  [3]float32{1.00, 0.62, 0.16},
			accentEm:   math3d.Vec3{X: 2.20, Y: 1.15, Z: 0.20},
		}
	case mtlpzStyleArcane:
		p = mtlpzPalette{
			baseCol:    [3]float32{0.35, 0.34, 0.32},
			baseR:      0.88,
			baseM:      0.04,
			frameCol:   [3]float32{0.42, 0.41, 0.39},
			frameR:     0.84,
			frameM:     0.05,
			deckCol:    [3]float32{0.28, 0.27, 0.29},
			deckR:      0.82,
			deckM:      0.06,
			trimCol:    [3]float32{0.68, 0.56, 0.30},
			trimR:      0.42,
			trimM:      0.78,
			conduitCol: [3]float32{0.23, 0.22, 0.25},
			conduitR:   0.85,
			conduitM:   0.08,
			glassCol:   [3]float32{0.68, 0.52, 0.96},
			coreCol:    [3]float32{0.58, 0.38, 1.00},
			coreEm:     math3d.Vec3{X: 1.50, Y: 0.85, Z: 2.90},
			accentCol:  [3]float32{0.32, 0.92, 0.88},
			accentEm:   math3d.Vec3{X: 0.45, Y: 2.10, Z: 2.00},
		}
	default: // starship
		p = mtlpzPalette{
			baseCol:    [3]float32{0.68, 0.71, 0.76},
			baseR:      0.38,
			baseM:      0.58,
			frameCol:   [3]float32{0.78, 0.81, 0.85},
			frameR:     0.32,
			frameM:     0.72,
			deckCol:    [3]float32{0.34, 0.38, 0.44},
			deckR:      0.44,
			deckM:      0.65,
			trimCol:    [3]float32{0.84, 0.72, 0.44},
			trimR:      0.28,
			trimM:      0.88,
			conduitCol: [3]float32{0.22, 0.25, 0.30},
			conduitR:   0.52,
			conduitM:   0.55,
			glassCol:   [3]float32{0.62, 0.88, 0.98},
			coreCol:    [3]float32{0.26, 0.82, 1.00},
			coreEm:     math3d.Vec3{X: 0.40, Y: 2.00, Z: 2.85},
			accentCol:  [3]float32{0.98, 0.72, 0.26},
			accentEm:   math3d.Vec3{X: 2.10, Y: 1.35, Z: 0.30},
		}
	}

	// Apply explicit material preset overrides to structural surfaces.
	switch matPreset {
	case mtlpzMatTitanium:
		p.baseCol = [3]float32{0.62, 0.66, 0.71}
		p.baseR, p.baseM = 0.32, 0.82
		p.frameCol = [3]float32{0.74, 0.78, 0.83}
		p.frameR, p.frameM = 0.26, 0.88
		p.deckCol = [3]float32{0.42, 0.46, 0.52}
		p.deckR, p.deckM = 0.38, 0.78
		p.trimCol = [3]float32{0.85, 0.88, 0.92}
		p.trimR, p.trimM = 0.22, 0.92
	case mtlpzMatObsidian:
		p.baseCol = [3]float32{0.10, 0.10, 0.13}
		p.baseR, p.baseM = 0.24, 0.32
		p.frameCol = [3]float32{0.14, 0.14, 0.18}
		p.frameR, p.frameM = 0.20, 0.38
		p.deckCol = [3]float32{0.08, 0.08, 0.11}
		p.deckR, p.deckM = 0.28, 0.28
		p.trimCol = [3]float32{0.72, 0.58, 0.28}
		p.trimR, p.trimM = 0.30, 0.86
	case mtlpzMatBrass:
		p.baseCol = [3]float32{0.48, 0.38, 0.22}
		p.baseR, p.baseM = 0.40, 0.78
		p.frameCol = [3]float32{0.72, 0.56, 0.26}
		p.frameR, p.frameM = 0.28, 0.88
		p.deckCol = [3]float32{0.34, 0.27, 0.18}
		p.deckR, p.deckM = 0.48, 0.68
		p.trimCol = [3]float32{0.86, 0.70, 0.34}
		p.trimR, p.trimM = 0.22, 0.92
	case mtlpzMatMarble:
		p.baseCol = [3]float32{0.84, 0.83, 0.80}
		p.baseR, p.baseM = 0.28, 0.04
		p.frameCol = [3]float32{0.90, 0.89, 0.86}
		p.frameR, p.frameM = 0.24, 0.04
		p.deckCol = [3]float32{0.74, 0.73, 0.71}
		p.deckR, p.deckM = 0.32, 0.05
		p.trimCol = [3]float32{0.82, 0.68, 0.32}
		p.trimR, p.trimM = 0.26, 0.88
	case mtlpzMatRust:
		p.baseCol = [3]float32{0.38, 0.24, 0.17}
		p.baseR, p.baseM = 0.84, 0.35
		p.frameCol = [3]float32{0.46, 0.27, 0.18}
		p.frameR, p.frameM = 0.78, 0.44
		p.deckCol = [3]float32{0.30, 0.20, 0.16}
		p.deckR, p.deckM = 0.86, 0.32
		p.trimCol = [3]float32{0.58, 0.38, 0.22}
		p.trimR, p.trimM = 0.72, 0.55
	}

	if !lit {
		p.coreCol = [3]float32{0.18, 0.24, 0.28}
		p.coreEm = math3d.Vec3{}
		p.accentCol = [3]float32{0.22, 0.24, 0.26}
		p.accentEm = math3d.Vec3{}
	}
	return p
}

// -----------------------------------------------------------------------------
// Scene assembly & atomic GLB export
// -----------------------------------------------------------------------------

func mtlpzBuildScene(opts mtlpzOptions) (*scenemodel.Built, mtlpzReport, error) {
	b := mtlpzNewBuckets()
	rng := mtlpzNewRNG(opts.Seed)

	switch opts.Style {
	case mtlpzStyleStarship:
		mtlpzBuildStarship(b, opts, rng)
	case mtlpzStyleQuantum:
		mtlpzBuildQuantum(b, opts, rng)
	case mtlpzStyleArcane:
		mtlpzBuildArcane(b, opts, rng)
	default:
		return nil, mtlpzReport{}, fmt.Errorf("gen mesh teleporterpad: unknown style %q", opts.Style)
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

	pal := mtlpzResolvePalette(opts.Style, opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mtlpzSpecMat struct {
		mesh *mtlpzSubmesh
		mat  scenemodel.Material
	}
	specs := []mtlpzSpecMat{
		{b.base, makeMat("teleporter_base_plinth", pal.baseCol, pal.baseR, pal.baseM, math3d.Vec3{})},
		{b.frame, makeMat("teleporter_structural_frame", pal.frameCol, pal.frameR, pal.frameM, math3d.Vec3{})},
		{b.deck, makeMat("teleporter_pad_deck", pal.deckCol, pal.deckR, pal.deckM, math3d.Vec3{})},
		{b.trim, makeMat("teleporter_metallic_trim", pal.trimCol, pal.trimR, pal.trimM, math3d.Vec3{})},
		{b.conduit, makeMat("teleporter_power_conduit", pal.conduitCol, pal.conduitR, pal.conduitM, math3d.Vec3{})},
		{b.glass, makeMat("teleporter_lens_glass", pal.glassCol, 0.12, 0.08, math3d.Vec3{})},
		{b.core, makeMat("teleporter_energy_core", pal.coreCol, 0.18, 0.06, pal.coreEm)},
		{b.accent, makeMat("teleporter_accent_glow", pal.accentCol, 0.22, 0.08, pal.accentEm)},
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
		matNames = append(matNames, s.mat.Name)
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("teleporter_pad")
	if err := root.AddChild(node); err != nil {
		return nil, mtlpzReport{}, fmt.Errorf("gen mesh teleporterpad: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"teleporter_pad": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "teleporter_pad",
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

	rep := mtlpzReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Diameter:    opts.Diameter,
		Height:      opts.Height,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mtlpzCleanVec3(bMin),
		BoundsMax:   mtlpzCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtlpzWriteGLB(outPath string, opts mtlpzOptions) (mtlpzReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtlpzReport{}, errors.New("gen mesh teleporterpad: output path is required")
	}
	built, rep, err := mtlpzBuildScene(opts)
	if err != nil {
		return mtlpzReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtlpzReport{}, fmt.Errorf("gen mesh teleporterpad: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtlpzReport{}, fmt.Errorf("gen mesh teleporterpad: mkdir: %w", err)
	}
	if err := mtlpzWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtlpzReport{}, fmt.Errorf("gen mesh teleporterpad: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtlpzWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshteleporterpad-*.tmp")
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

func mtlpzCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
