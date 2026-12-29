package meshhe

import (
	"errors"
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
	mhlpdStyleRooftop  = "rooftop"
	mhlpdStyleMilitary = "military"
	mhlpdStyleScifi    = "scifi"

	mhlpdShapeOctagon = "octagon"
	mhlpdShapeCircle  = "circle"

	mhlpdMatAuto      = "auto"
	mhlpdMatConcrete  = "concrete"
	mhlpdMatSteel     = "steel"
	mhlpdMatMarston   = "marston"
	mhlpdMatComposite = "composite"

	mhlpdDefaultStyle    = mhlpdStyleRooftop
	mhlpdDefaultShape    = mhlpdShapeOctagon
	mhlpdDefaultMaterial = mhlpdMatAuto
	mhlpdDefaultDiameter = 16.0
	mhlpdDefaultWidth    = 0.0
	mhlpdDefaultHeight   = 2.4
	mhlpdDefaultLit      = true
	mhlpdDefaultSeed     = int64(1)

	mhlpdMinDiameter = 8.0
	mhlpdMaxDiameter = 36.0
	mhlpdMinHeight   = 0.25
	mhlpdMaxHeight   = 10.0
)

type mhlpdOptions struct {
	Style    string
	Shape    string
	Material string
	Diameter float64
	Width    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mhlpdReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Shape       string     `json:"shape"`
	Material    string     `json:"material"`
	Diameter    float64    `json:"diameter"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mhlpdResult struct {
	clikit.Result
	mhlpdReport
}

func mhlpdValidStyle(s string) bool {
	switch s {
	case mhlpdStyleRooftop, mhlpdStyleMilitary, mhlpdStyleScifi:
		return true
	default:
		return false
	}
}

func mhlpdValidShape(s string) bool {
	switch s {
	case mhlpdShapeOctagon, mhlpdShapeCircle:
		return true
	default:
		return false
	}
}

func mhlpdValidMaterial(s string) bool {
	switch s {
	case mhlpdMatAuto, mhlpdMatConcrete, mhlpdMatSteel, mhlpdMatMarston, mhlpdMatComposite:
		return true
	default:
		return false
	}
}

func mhlpdResolveMaterial(style, mat string) string {
	if mat != mhlpdMatAuto {
		return mat
	}
	switch style {
	case mhlpdStyleMilitary:
		return mhlpdMatMarston
	case mhlpdStyleScifi:
		return mhlpdMatComposite
	default:
		return mhlpdMatConcrete
	}
}

// mhlpdPresets are the -style values of gen mesh helipad that build the elevated deck platforms kiln gen mesh helipadprop built before it was merged into helipad, each naming the helipadprop style it builds.
var mhlpdPresets = map[string]string{
	"rooftop-deck":  mhlpdStyleRooftop,
	"military-deck": mhlpdStyleMilitary,
	"scifi-deck":    mhlpdStyleScifi,
}

// mhlpdPresetNames lists mhlpdPresets in help order.
var mhlpdPresetNames = []string{"rooftop-deck", "military-deck", "scifi-deck"}

// mhlpdArgs are the helipad flags the helipadprop presets read.
type mhlpdArgs struct {
	preset, shape, material   string
	radius, width, deckHeight float64
	lit                       bool
	seed                      int64
	out                       string
	asJSON                    bool
}

// mhlpdRun builds a helipadprop style with its own builder: -radius R is its -diameter 2R, -deck-height is its -height, and -shape, -material, -width, -lit and -seed keep their names, each taking helipadprop's default when unset and its range when set.
func mhlpdRun(a *clikit.IO, set map[string]bool, v mhlpdArgs) error {
	for _, name := range []string{"light-count", "windsock", "safety-net", "segments", "deck-color", "marking-color", "steel-color", "light-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	styleNorm := mhlpdPresets[v.preset]
	shape, material, diameter, width, height := mhlpdDefaultShape, mhlpdDefaultMaterial, mhlpdDefaultDiameter, mhlpdDefaultWidth, mhlpdDefaultHeight
	if set["shape"] {
		shape = v.shape
	}
	if set["material"] {
		material = v.material
	}
	if set["radius"] {
		diameter = 2 * v.radius
	}
	if set["width"] {
		width = v.width
	}
	if set["deck-height"] {
		height = v.deckHeight
	}
	shapeNorm := strings.ToLower(strings.TrimSpace(shape))
	if !mhlpdValidShape(shapeNorm) {
		return clikit.Usagef("-shape must be octagon or circle, got %q", shape)
	}
	matNorm := strings.ToLower(strings.TrimSpace(material))
	if !mhlpdValidMaterial(matNorm) {
		return clikit.Usagef("-material must be auto, concrete, steel, marston, or composite, got %q", material)
	}
	if math.IsNaN(diameter) || math.IsInf(diameter, 0) || diameter < mhlpdMinDiameter || diameter > mhlpdMaxDiameter {
		return clikit.Usagef("-radius must be finite and in [%.1f, %.1f] with -style %s, got %v", mhlpdMinDiameter/2, mhlpdMaxDiameter/2, v.preset, diameter/2)
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mhlpdMinDiameter || width > mhlpdMaxDiameter)) {
		return clikit.Usagef("-width must be 0 or finite in [%.1f, %.1f], got %v", mhlpdMinDiameter, mhlpdMaxDiameter, width)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mhlpdMinHeight || height > mhlpdMaxHeight {
		return clikit.Usagef("-deck-height must be finite and in [%.2f, %.1f] with -style %s, got %v", mhlpdMinHeight, mhlpdMaxHeight, v.preset, height)
	}
	lit := mhlpdDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := mhlpdDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	effWidth := width
	if effWidth == 0 {
		effWidth = diameter
	}

	opts := mhlpdOptions{
		Style:    styleNorm,
		Shape:    shapeNorm,
		Material: mhlpdResolveMaterial(styleNorm, matNorm),
		Diameter: diameter,
		Width:    effWidth,
		Height:   height,
		Lit:      lit,
		Seed:     seed,
	}

	rep, err := mhlpdWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mhlpdResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhelipad"},
		mhlpdReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, shape=%s, material=%s, diameter=%.2f, width=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.preset, rep.Shape, rep.Material, rep.Diameter, rep.Width, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mhlpdRNG struct {
	state uint64
}

func mhlpdNewRNG(seed int64) *mhlpdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhlpdRNG{state: s}
}

func (r *mhlpdRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mhlpdRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mhlpdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mhlpdTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mhlpdIdentity() mhlpdTransform {
	return mhlpdTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mhlpdTranslate(x, y, z float64) mhlpdTransform {
	t := mhlpdIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mhlpdRotX(rad float64) mhlpdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mhlpdTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mhlpdRotY(rad float64) mhlpdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mhlpdTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mhlpdRotZ(rad float64) mhlpdTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mhlpdTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mhlpdTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mhlpdTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mhlpdTransform) then(local mhlpdTransform) mhlpdTransform {
	return mhlpdTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mhlpdTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mhlpdTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mhlpdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhlpdBuckets struct {
	deck      *mhlpdSubmesh
	structure *mhlpdSubmesh
	marking   *mhlpdSubmesh
	netting   *mhlpdSubmesh
	accent    *mhlpdSubmesh
	equipment *mhlpdSubmesh
	beacon    *mhlpdSubmesh
	warning   *mhlpdSubmesh
}

func mhlpdNewBuckets() *mhlpdBuckets {
	return &mhlpdBuckets{
		deck:      &mhlpdSubmesh{},
		structure: &mhlpdSubmesh{},
		marking:   &mhlpdSubmesh{},
		netting:   &mhlpdSubmesh{},
		accent:    &mhlpdSubmesh{},
		equipment: &mhlpdSubmesh{},
		beacon:    &mhlpdSubmesh{},
		warning:   &mhlpdSubmesh{},
	}
}

func (b *mhlpdBuckets) all() []*mhlpdSubmesh {
	return []*mhlpdSubmesh{
		b.deck, b.structure, b.marking, b.netting,
		b.accent, b.equipment, b.beacon, b.warning,
	}
}

func (m *mhlpdSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mhlpdFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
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

func (m *mhlpdSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mhlpdSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mhlpdFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mhlpdSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mhlpdFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mhlpdSubmesh) addBox(t mhlpdTransform, sx, sy, sz float64) {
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

func (m *mhlpdSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	invL := 1.0 / length
	fwd := [3]float64{dx * invL, dy * invL, dz * invL}

	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	rx := ref[1]*fwd[2] - ref[2]*fwd[1]
	ry := ref[2]*fwd[0] - ref[0]*fwd[2]
	rz := ref[0]*fwd[1] - ref[1]*fwd[0]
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
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	t := mhlpdTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addBox(t, w, h, length)
}

func (m *mhlpdSubmesh) addCylinder(t mhlpdTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / height
	nLen := math.Sqrt(1.0 + slope*slope)
	ny := slope / nLen
	nr := 1.0 / nLen

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := t.normal(ca*nr, ny, sa*nr)
		m.addVertex(t.point(ca*rBot, -hy, sa*rBot), n, float32(u), 0)
		m.addVertex(t.point(ca*rTop, hy, sa*rTop), n, float32(u), float32(height))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		nTop := t.normal(0, 1, 0)
		center := m.addVertex(t.point(0, hy, 0), nTop, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rTop, hy, sa*rTop), nTop, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := t.normal(0, -1, 0)
		center := m.addVertex(t.point(0, -hy, 0), nBot, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rBot, -hy, sa*rBot), nBot, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (m *mhlpdSubmesh) addDome(t mhlpdTransform, radius, height float64, rings, segs int) {
	if radius <= 1e-6 || height <= 1e-6 {
		return
	}
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	for r := 0; r < rings; r++ {
		phi0 := (float64(r) / float64(rings)) * (math.Pi * 0.5)
		phi1 := (float64(r+1) / float64(rings)) * (math.Pi * 0.5)
		r0, y0 := radius*math.Cos(phi0), height*math.Sin(phi0)
		r1, y1 := radius*math.Cos(phi1), height*math.Sin(phi1)
		for s := 0; s < segs; s++ {
			th0 := (float64(s) / float64(segs)) * 2.0 * math.Pi
			th1 := (float64(s+1) / float64(segs)) * 2.0 * math.Pi
			p00 := t.point(r0*math.Cos(th0), y0, r0*math.Sin(th0))
			p10 := t.point(r0*math.Cos(th1), y0, r0*math.Sin(th1))
			p11 := t.point(r1*math.Cos(th1), y1, r1*math.Sin(th1))
			p01 := t.point(r1*math.Cos(th0), y1, r1*math.Sin(th0))
			if r == rings-1 {
				m.addTriAuto(p00, p01, p10, float32(s)/float32(segs), float32(r)/float32(rings), float32(s)/float32(segs), 1, float32(s+1)/float32(segs), float32(r)/float32(rings))
			} else {
				m.addQuadAuto(p00, p01, p11, p10, float32(s)/float32(segs), float32(r)/float32(rings), float32(s+1)/float32(segs), float32(r+1)/float32(rings))
			}
		}
	}
}

// addPolygonPrism extrudes a 2D closed polygon (CCW in XZ) vertically from yBot to yTop.
func (m *mhlpdSubmesh) addPolygonPrism(pts [][2]float64, yBot, yTop float64, capBot, capTop bool) {
	n := len(pts)
	if n < 3 || yTop <= yBot+1e-6 {
		return
	}
	h := float32(yTop - yBot)
	// Side quads
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		dx := p1[0] - p0[0]
		dz := p1[1] - p0[1]
		segLen := math.Sqrt(dx*dx + dz*dz)
		if segLen < 1e-6 {
			continue
		}
		v0 := math3d.Vec3{X: float32(p0[0]), Y: float32(yBot), Z: float32(p0[1])}
		v1 := math3d.Vec3{X: float32(p1[0]), Y: float32(yBot), Z: float32(p1[1])}
		v2 := math3d.Vec3{X: float32(p1[0]), Y: float32(yTop), Z: float32(p1[1])}
		v3 := math3d.Vec3{X: float32(p0[0]), Y: float32(yTop), Z: float32(p0[1])}
		m.addQuadAuto(v0, v3, v2, v1, 0, 0, float32(segLen), h)
	}

	cx, cz := 0.0, 0.0
	for _, p := range pts {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)

	if capTop {
		nTop := math3d.Vec3{Y: 1}
		cIdx := m.addVertex(math3d.Vec3{X: float32(cx), Y: float32(yTop), Z: float32(cz)}, nTop, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, p := range pts {
			ring[i] = m.addVertex(
				math3d.Vec3{X: float32(p[0]), Y: float32(yTop), Z: float32(p[1])},
				nTop, float32(p[0]*0.1+0.5), float32(p[1]*0.1+0.5),
			)
		}
		for i := 0; i < n; i++ {
			m.indices = append(m.indices, cIdx, ring[(i+1)%n], ring[i])
		}
	}

	if capBot {
		nBot := math3d.Vec3{Y: -1}
		cIdx := m.addVertex(math3d.Vec3{X: float32(cx), Y: float32(yBot), Z: float32(cz)}, nBot, 0.5, 0.5)
		ring := make([]uint32, n)
		for i, p := range pts {
			ring[i] = m.addVertex(
				math3d.Vec3{X: float32(p[0]), Y: float32(yBot), Z: float32(p[1])},
				nBot, float32(p[0]*0.1+0.5), float32(p[1]*0.1+0.5),
			)
		}
		for i := 0; i < n; i++ {
			m.indices = append(m.indices, cIdx, ring[i], ring[(i+1)%n])
		}
	}
}

// addAnnularRing adds a raised flat ring (annulus) between rIn and rOut from yBot to yTop.
func (m *mhlpdSubmesh) addAnnularRing(rxIn, rzIn, rxOut, rzOut, yBot, yTop float64, segs int, phase float64) {
	if segs < 6 || rxOut <= rxIn+1e-5 || rzOut <= rzIn+1e-5 || yTop <= yBot+1e-6 {
		return
	}
	nTop := math3d.Vec3{Y: 1}
	nBot := math3d.Vec3{Y: -1}
	for i := 0; i < segs; i++ {
		a0 := phase + (float64(i)/float64(segs))*2.0*math.Pi
		a1 := phase + (float64(i+1)/float64(segs))*2.0*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0Top := math3d.Vec3{X: float32(rxIn * c0), Y: float32(yTop), Z: float32(rzIn * s0)}
		in1Top := math3d.Vec3{X: float32(rxIn * c1), Y: float32(yTop), Z: float32(rzIn * s1)}
		out0Top := math3d.Vec3{X: float32(rxOut * c0), Y: float32(yTop), Z: float32(rzOut * s0)}
		out1Top := math3d.Vec3{X: float32(rxOut * c1), Y: float32(yTop), Z: float32(rzOut * s1)}

		in0Bot := math3d.Vec3{X: float32(rxIn * c0), Y: float32(yBot), Z: float32(rzIn * s0)}
		in1Bot := math3d.Vec3{X: float32(rxIn * c1), Y: float32(yBot), Z: float32(rzIn * s1)}
		out0Bot := math3d.Vec3{X: float32(rxOut * c0), Y: float32(yBot), Z: float32(rzOut * s0)}
		out1Bot := math3d.Vec3{X: float32(rxOut * c1), Y: float32(yBot), Z: float32(rzOut * s1)}

		u0, u1 := float32(i)/float32(segs), float32(i+1)/float32(segs)
		// Top face
		m.addQuad(out0Top, in0Top, in1Top, out1Top, nTop, u1, 0, u0, 1)
		// Bottom face
		m.addQuad(in0Bot, in1Bot, out1Bot, out0Bot, nBot, u0, 0, u1, 1)
		// Outer wall
		m.addQuadAuto(out0Bot, out0Top, out1Top, out1Bot, u0, 0, u1, float32(yTop-yBot))
		// Inner wall
		m.addQuadAuto(in1Bot, in1Top, in0Top, in0Bot, u0, 0, u1, float32(yTop-yBot))
	}
}

// -----------------------------------------------------------------------------
// Deck planform helpers
// -----------------------------------------------------------------------------

func mhlpdDeckPolygon(rx, rz float64, shape string) ([][2]float64, int, float64) {
	if shape == mhlpdShapeCircle {
		segs := 32
		pts := make([][2]float64, segs)
		for i := 0; i < segs; i++ {
			a := (float64(i) / float64(segs)) * 2.0 * math.Pi
			pts[i] = [2]float64{rx * math.Cos(a), rz * math.Sin(a)}
		}
		return pts, segs, 0
	}
	// Octagon with flat sides aligned to cardinal axes (+/-X, +/-Z).
	segs := 8
	phase := math.Pi / 8.0
	// Scale so the inscribed apothem matches rx, rz closely.
	scale := 1.0 / math.Cos(phase)
	pts := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		a := phase + (float64(i)/float64(segs))*2.0*math.Pi
		pts[i] = [2]float64{rx * scale * math.Cos(a), rz * scale * math.Sin(a)}
	}
	return pts, segs, phase
}

// -----------------------------------------------------------------------------
// Shared assemblies: Touchdown H marking, safety catch-net, stairs, windsock,
// fire-extinguisher / refueling station, perimeter touchdown beacons
// -----------------------------------------------------------------------------

func mhlpdAddTouchdownMarkings(b *mhlpdBuckets, rx, rz, deckTop float64, opts mhlpdOptions) {
	rMin := math.Min(rx, rz)
	ringSegs := 36
	if opts.Shape == mhlpdShapeOctagon && opts.Style == mhlpdStyleScifi {
		ringSegs = 8
	}

	// Raised aiming circle (TLOF aiming ring).
	aimOuter := rMin * 0.62
	aimInner := rMin * 0.54
	mhlpdPhase := 0.0
	if ringSegs == 8 {
		mhlpdPhase = math.Pi / 8.0
	}
	b.marking.addAnnularRing(aimInner, aimInner, aimOuter, aimOuter, deckTop, deckTop+0.026, ringSegs, mhlpdPhase)

	// Outer perimeter safety line band near deck edge.
	if opts.Shape == mhlpdShapeCircle {
		b.marking.addAnnularRing(rx*0.89, rz*0.89, rx*0.94, rz*0.94, deckTop, deckTop+0.018, 32, 0)
	} else {
		scale := 1.0 / math.Cos(math.Pi/8.0)
		b.marking.addAnnularRing(rx*0.88*scale, rz*0.88*scale, rx*0.93*scale, rz*0.93*scale, deckTop, deckTop+0.018, 8, math.Pi/8.0)
	}

	// Raised center 'H' touchdown marking.
	hHeight := rMin * 0.44
	hWidth := rMin * 0.32
	barW := math.Max(0.28, rMin*0.072)
	barThick := 0.032
	yMid := deckTop + barThick*0.5

	// Left and right vertical stems of 'H'.
	stemX := (hWidth - barW) * 0.5
	b.marking.addBox(mhlpdTranslate(-stemX, yMid, 0), barW, barThick, hHeight)
	b.marking.addBox(mhlpdTranslate(stemX, yMid, 0), barW, barThick, hHeight)
	// Crossbar of 'H'.
	b.marking.addBox(mhlpdTranslate(0, yMid, 0), hWidth-barW*0.5, barThick, barW*1.05)

	// Rooftop hospital cross accents inside the outer ring (4 small cardinal ticks).
	if opts.Style == mhlpdStyleRooftop {
		tickLen := rMin * 0.11
		tickW := barW * 0.72
		tickDist := (aimOuter + rMin*0.84) * 0.5
		b.accent.addBox(mhlpdTranslate(0, deckTop+0.014, tickDist), tickW, 0.028, tickLen)
		b.accent.addBox(mhlpdTranslate(0, deckTop+0.014, -tickDist), tickW, 0.028, tickLen)
		b.accent.addBox(mhlpdTranslate(tickDist, deckTop+0.014, 0), tickLen, 0.028, tickW)
		b.accent.addBox(mhlpdTranslate(-tickDist, deckTop+0.014, 0), tickLen, 0.028, tickW)
	}

	// Tie-down mooring rings around the touchdown circle.
	nRings := 8
	tieR := rMin * 0.75
	for i := 0; i < nRings; i++ {
		ang := (float64(i)/float64(nRings))*2.0*math.Pi + math.Pi/8.0
		tx := tieR * math.Cos(ang)
		tz := tieR * math.Sin(ang)
		b.equipment.addBox(mhlpdTranslate(tx, deckTop+0.015, tz), 0.24, 0.03, 0.24)
		b.structure.addBox(mhlpdTranslate(tx, deckTop+0.045, tz), 0.16, 0.04, 0.05)
	}
}

func mhlpdAddSafetyCatchNet(b *mhlpdBuckets, pts [][2]float64, deckTop float64, opts mhlpdOptions) {
	n := len(pts)
	// Keep the +Z access side (edges whose midpoint has z > 0.72*maxZ and |x| < 2.2) open for stairs.
	maxZ := 0.0
	for _, p := range pts {
		if p[1] > maxZ {
			maxZ = p[1]
		}
	}

	outReach := 1.45
	cantRise := 0.36
	if opts.Style == mhlpdStyleMilitary {
		outReach = 1.05
		cantRise = 0.28
	} else if opts.Style == mhlpdStyleScifi {
		outReach = 1.65
		cantRise = 0.48
	}

	netBaseY := deckTop - 0.14
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		mx := (p0[0] + p1[0]) * 0.5
		mz := (p0[1] + p1[1]) * 0.5

		// Leave stair access opening on +Z centerline.
		if mz > maxZ*0.70 && math.Abs(mx) < 2.1 {
			continue
		}

		// Outward unit normal in XZ plane for edge p0->p1.
		ex, ez := p1[0]-p0[0], p1[1]-p0[1]
		edgeLen := math.Sqrt(ex*ex + ez*ez)
		if edgeLen < 1e-5 {
			continue
		}
		// Compute outward normal using midpoint direction from origin.
		nx, nz := ez/edgeLen, -ex/edgeLen
		if nx*mx+nz*mz < 0 {
			nx, nz = -nx, -nz
		}

		// Outer edge endpoints of the canted safety catch-net frame.
		q0 := [3]float64{p0[0] + nx*outReach, netBaseY + cantRise, p0[1] + nz*outReach}
		q1 := [3]float64{p1[0] + nx*outReach, netBaseY + cantRise, p1[1] + nz*outReach}
		i0 := [3]float64{p0[0], netBaseY, p0[1]}
		i1 := [3]float64{p1[0], netBaseY, p1[1]}

		// Outer perimeter rail and inner attachment rail.
		railThick := 0.075
		b.structure.addBeam(q0, q1, railThick, railThick)
		b.structure.addBeam(i0, i1, railThick*0.8, railThick*0.8)

		// Outrigger cantilever arms along the edge.
		nArms := int(math.Max(2, math.Round(edgeLen/2.2)+1))
		for k := 0; k < nArms; k++ {
			f := float64(k) / float64(nArms-1)
			aIn := [3]float64{
				i0[0] + (i1[0]-i0[0])*f,
				netBaseY,
				i0[2] + (i1[2]-i0[2])*f,
			}
			aOut := [3]float64{
				q0[0] + (q1[0]-q0[0])*f,
				netBaseY + cantRise,
				q0[2] + (q1[2]-q0[2])*f,
			}
			b.structure.addBeam(aIn, aOut, 0.08, 0.09)
			// Underside gusset knee brace.
			if opts.Height >= 0.8 {
				braceBot := [3]float64{aIn[0] - nx*0.18, math.Max(0.12, netBaseY-0.48), aIn[2] - nz*0.18}
				braceMid := [3]float64{
					aIn[0] + (aOut[0]-aIn[0])*0.45,
					aIn[1] + (aOut[1]-aIn[1])*0.45,
					aIn[2] + (aOut[2]-aIn[2])*0.45,
				}
				b.structure.addBeam(braceBot, braceMid, 0.055, 0.055)
			}
		}

		// Canted catch-net grid (longitudinal wires + transverse crossbars).
		nLong := 4
		for l := 1; l < nLong; l++ {
			fl := float64(l) / float64(nLong)
			w0 := [3]float64{
				i0[0] + (q0[0]-i0[0])*fl,
				i0[1] + (q0[1]-i0[1])*fl,
				i0[2] + (q0[2]-i0[2])*fl,
			}
			w1 := [3]float64{
				i1[0] + (q1[0]-i1[0])*fl,
				i1[1] + (q1[1]-i1[1])*fl,
				i1[2] + (q1[2]-i1[2])*fl,
			}
			b.netting.addBeam(w0, w1, 0.028, 0.028)
		}
		nCross := int(math.Max(3, math.Round(edgeLen/0.65)))
		for c := 1; c < nCross; c++ {
			fc := float64(c) / float64(nCross)
			c0 := [3]float64{
				i0[0] + (i1[0]-i0[0])*fc,
				netBaseY,
				i0[2] + (i1[2]-i0[2])*fc,
			}
			c1 := [3]float64{
				q0[0] + (q1[0]-q0[0])*fc,
				netBaseY + cantRise,
				q0[2] + (q1[2]-q0[2])*fc,
			}
			b.netting.addBeam(c0, c1, 0.025, 0.025)
		}
	}
}

func mhlpdAddAccessStairs(b *mhlpdBuckets, rz, deckTop float64, opts mhlpdOptions) {
	stairW := 1.45
	landingDepth := 1.15
	zDeckEdge := rz

	// Top access landing platform flush with deckTop.
	landingZ := zDeckEdge + landingDepth*0.5
	b.netting.addBox(mhlpdTranslate(0, deckTop-0.06, landingZ), stairW+0.24, 0.12, landingDepth)
	// Landing support posts down to y = 0.
	if deckTop > 0.35 {
		for _, sx := range []float64{-stairW*0.5 - 0.06, stairW*0.5 + 0.06} {
			b.structure.addBox(mhlpdTranslate(sx, (deckTop-0.12)*0.5, zDeckEdge+landingDepth-0.08), 0.12, deckTop-0.12, 0.12)
		}
	}

	// Calculate stair run from landing to ground y = 0.
	nSteps := int(math.Max(2, math.Round(deckTop/0.22)))
	stepRise := deckTop / float64(nSteps)
	stepRun := 0.30
	totalRun := float64(nSteps) * stepRun
	zStart := zDeckEdge + landingDepth
	zEnd := zStart + totalRun

	// Twin steel stringers.
	for _, sx := range []float64{-stairW * 0.5, stairW * 0.5} {
		pTop := [3]float64{sx, deckTop - 0.08, zStart}
		pBot := [3]float64{sx, 0.06, zEnd}
		b.structure.addBeam(pTop, pBot, 0.09, 0.22)

		// Handrail posts & sloped top/mid rails.
		railH := 1.02
		b.structure.addBeam([3]float64{sx, deckTop, zStart}, [3]float64{sx, deckTop + railH, zStart}, 0.05, 0.05)
		b.structure.addBeam([3]float64{sx, 0, zEnd}, [3]float64{sx, railH, zEnd}, 0.05, 0.05)
		midZ := (zStart + zEnd) * 0.5
		midY := deckTop * 0.5
		b.structure.addBeam([3]float64{sx, midY, midZ}, [3]float64{sx, midY + railH, midZ}, 0.045, 0.045)

		// Top and mid sloped handrails.
		b.netting.addBeam([3]float64{sx, deckTop + railH, zStart}, [3]float64{sx, railH, zEnd}, 0.045, 0.045)
		b.netting.addBeam([3]float64{sx, deckTop + railH*0.52, zStart}, [3]float64{sx, railH * 0.52, zEnd}, 0.032, 0.032)

		// Landing side guardrails.
		b.structure.addBeam([3]float64{sx, deckTop, zDeckEdge}, [3]float64{sx, deckTop + railH, zDeckEdge}, 0.05, 0.05)
		b.netting.addBeam([3]float64{sx, deckTop + railH, zDeckEdge}, [3]float64{sx, deckTop + railH, zStart}, 0.045, 0.045)
		b.netting.addBeam([3]float64{sx, deckTop + railH*0.52, zDeckEdge}, [3]float64{sx, deckTop + railH*0.52, zStart}, 0.032, 0.032)

		// Entry warning beacon at stair top post.
		b.warning.addDome(mhlpdTranslate(sx, deckTop+railH+0.02, zStart), 0.065, 0.085, 4, 10)
	}

	// Individual stair treads.
	for i := 0; i < nSteps; i++ {
		ty := deckTop - float64(i+1)*stepRise + 0.03
		tz := zStart + (float64(i)+0.5)*stepRun
		b.netting.addBox(mhlpdTranslate(0, ty, tz), stairW-0.06, 0.055, stepRun*0.92)
		if opts.Style == mhlpdStyleScifi && i%2 == 0 {
			// Glowing step edge strip on sci-fi boarding ramp.
			b.warning.addBox(mhlpdTranslate(0, ty+0.025, tz+stepRun*0.44), stairW-0.18, 0.02, 0.03)
		}
	}

	// Ground footing pad at stair bottom.
	b.structure.addBox(mhlpdTranslate(0, 0.04, zEnd+0.25), stairW+0.35, 0.08, 0.65)
}

func mhlpdAddWindsockMast(b *mhlpdBuckets, rx, rz, deckTop float64, opts mhlpdOptions, rng *mhlpdRNG) {
	// Place windsock mast on an outrigger bracket on the -X, -Z quadrant.
	mastAngle := -math.Pi*0.75 + rng.rangeF(-0.14, 0.14)
	rScale := 1.0
	if opts.Shape == mhlpdShapeOctagon {
		rScale = 1.0 / math.Cos(math.Pi/8.0)
	}
	mx := (rx*rScale + 0.65) * math.Cos(mastAngle)
	mz := (rz*rScale + 0.65) * math.Sin(mastAngle)

	// Outrigger support cantilever back to deck edge.
	ex := rx * 0.92 * math.Cos(mastAngle)
	ez := rz * 0.92 * math.Sin(mastAngle)
	b.structure.addBeam([3]float64{ex, deckTop - 0.15, ez}, [3]float64{mx, deckTop - 0.15, mz}, 0.22, 0.18)
	b.structure.addBox(mhlpdTranslate(mx, deckTop-0.05, mz), 0.52, 0.10, 0.52)

	// Tapered mast pole rising above deck.
	mastH := 3.6 + rng.rangeF(-0.25, 0.45)
	b.structure.addCylinder(mhlpdTranslate(mx, deckTop+mastH*0.5, mz), 0.095, 0.055, mastH, 12, true, true)
	// Base gusset fins.
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		gx := mx + 0.15*math.Cos(ang)
		gz := mz + 0.15*math.Sin(ang)
		b.structure.addBeam([3]float64{gx, deckTop, gz}, [3]float64{mx, deckTop + 0.42, mz}, 0.04, 0.06)
	}

	// Top obstruction warning light housing + glowing dome.
	topY := deckTop + mastH
	b.equipment.addCylinder(mhlpdTranslate(mx, topY+0.06, mz), 0.09, 0.08, 0.12, 12, true, true)
	b.warning.addDome(mhlpdTranslate(mx, topY+0.12, mz), 0.075, 0.11, 5, 12)

	// Swivel arm & segmented alternating orange/white windsock cone.
	windDir := rng.rangeF(0, 2.0*math.Pi)
	swivelY := topY - 0.35
	sockFrame := mhlpdTranslate(mx, swivelY, mz).then(mhlpdRotY(windDir))
	// Swivel collar + hoop strut.
	b.structure.addCylinder(mhlpdTranslate(mx, swivelY, mz), 0.085, 0.085, 0.14, 10, true, true)
	b.structure.addBeam(
		sockFrame.point3(0, 0, 0.06),
		sockFrame.point3(0, 0, 0.36),
		0.035, 0.035,
	)

	// 5 alternating bands (orange accent / white marking), drooping slightly along +Z in sockFrame.
	nBands := 5
	bandLen := 0.34
	rStart := 0.24
	rEnd := 0.09
	curZ := 0.36
	curY := 0.0
	for i := 0; i < nBands; i++ {
		f0 := float64(i) / float64(nBands)
		f1 := float64(i+1) / float64(nBands)
		r0 := rStart + (rEnd-rStart)*f0
		r1 := rStart + (rEnd-rStart)*f1
		droop := 0.10 + 0.08*f0
		segMidZ := curZ + bandLen*0.5
		segMidY := curY - math.Sin(droop)*bandLen*0.5
		// Cylinder aligned along +Z (rotate +X by +90 deg + droop).
		segT := sockFrame.then(mhlpdTranslate(0, segMidY, segMidZ)).then(mhlpdRotX(math.Pi*0.5 + droop))
		target := b.accent
		if i%2 == 1 {
			target = b.marking
		}
		target.addCylinder(segT, r0, r1, bandLen*1.02, 14, false, false)
		curZ += math.Cos(droop) * bandLen
		curY -= math.Sin(droop) * bandLen
	}
}

func mhlpdAddFireAndRefuelStation(b *mhlpdBuckets, rx, rz, deckTop float64, opts mhlpdOptions, rng *mhlpdRNG) {
	// Place service alcove on +X, +Z side near the stair entry.
	sideSign := 1.0
	if rng.float64() < 0.5 {
		sideSign = -1.0
	}
	sx := sideSign * (rx*0.42 + 1.15)
	sz := rz*0.86 + 0.55

	// Service grating platform + support legs down to ground.
	platW, platD := 2.4, 1.35
	b.netting.addBox(mhlpdTranslate(sx, deckTop-0.06, sz), platW, 0.12, platD)
	if deckTop > 0.35 {
		for _, dx := range []float64{-platW * 0.44, platW * 0.44} {
			for _, dz := range []float64{-platD * 0.42, platD * 0.42} {
				b.structure.addBox(mhlpdTranslate(sx+dx, (deckTop-0.12)*0.5, sz+dz), 0.11, deckTop-0.12, 0.11)
			}
		}
	}

	// Refueling / foam-monitor cabinet box.
	cabX := sx - sideSign*0.42
	cabZ := sz + 0.08
	cabW, cabH, cabD := 1.05, 1.28, 0.68
	b.equipment.addBox(mhlpdTranslate(cabX, deckTop+cabH*0.5, cabZ), cabW, cabH, cabD)
	// Sloped weather hood / top bezel.
	b.structure.addBox(mhlpdTranslate(cabX, deckTop+cabH+0.04, cabZ), cabW+0.08, 0.08, cabD+0.10)
	// Front control door recess & status meter panel.
	b.structure.addBox(mhlpdTranslate(cabX, deckTop+cabH*0.62, cabZ-cabD*0.5-0.02), cabW*0.72, cabH*0.46, 0.04)
	if opts.Style == mhlpdStyleScifi {
		b.warning.addBox(mhlpdTranslate(cabX, deckTop+cabH*0.76, cabZ-cabD*0.5-0.045), cabW*0.56, 0.12, 0.025)
	} else {
		b.marking.addBox(mhlpdTranslate(cabX, deckTop+cabH*0.76, cabZ-cabD*0.5-0.045), cabW*0.44, 0.16, 0.02)
	}

	// Side-mounted hose reel drum on cabinet.
	reelX := cabX + sideSign*(cabW*0.5+0.18)
	reelY := deckTop + 0.72
	reelT := mhlpdTranslate(reelX, reelY, cabZ).then(mhlpdRotZ(math.Pi * 0.5))
	b.accent.addCylinder(reelT, 0.28, 0.28, 0.24, 16, true, true)
	b.structure.addCylinder(mhlpdTranslate(reelX+sideSign*0.13, reelY, cabZ).then(mhlpdRotZ(math.Pi*0.5)), 0.32, 0.32, 0.03, 16, true, true)
	b.structure.addCylinder(mhlpdTranslate(reelX-sideSign*0.13, reelY, cabZ).then(mhlpdRotZ(math.Pi*0.5)), 0.32, 0.32, 0.03, 16, true, true)

	// Twin fire-extinguisher cylinders in a steel rack next to the cabinet.
	extBaseX := sx + sideSign*0.68
	b.structure.addBox(mhlpdTranslate(extBaseX, deckTop+0.04, cabZ), 0.72, 0.08, 0.44)
	for _, offset := range []float64{-0.18, 0.18} {
		ex := extBaseX + offset
		// Red/orange pressurized cylinder body.
		b.accent.addCylinder(mhlpdTranslate(ex, deckTop+0.48, cabZ), 0.125, 0.125, 0.78, 14, true, true)
		b.accent.addDome(mhlpdTranslate(ex, deckTop+0.87, cabZ), 0.125, 0.10, 4, 12)
		// Brass/steel valve neck and discharge horn.
		b.equipment.addCylinder(mhlpdTranslate(ex, deckTop+1.00, cabZ), 0.038, 0.032, 0.10, 10, true, true)
		b.equipment.addBox(mhlpdTranslate(ex, deckTop+1.04, cabZ-0.06), 0.04, 0.04, 0.14)
	}
}

func mhlpdAddPerimeterBeacons(b *mhlpdBuckets, pts [][2]float64, deckTop float64, opts mhlpdOptions) {
	n := len(pts)
	// Place touchdown beacon lights at regular intervals around the perimeter.
	step := 1
	if n > 16 {
		step = 2
	}
	for i := 0; i < n; i += step {
		p := pts[i]
		// Pull slightly inward onto the deck curb.
		bx := p[0] * 0.945
		bz := p[1] * 0.945

		// Low-profile cast beacon housing.
		b.equipment.addCylinder(mhlpdTranslate(bx, deckTop+0.045, bz), 0.15, 0.125, 0.09, 12, true, true)
		// Protective lens guard ring.
		b.structure.addCylinder(mhlpdTranslate(bx, deckTop+0.095, bz), 0.135, 0.135, 0.025, 12, false, false)
		// Glowing touchdown beacon dome.
		b.beacon.addDome(mhlpdTranslate(bx, deckTop+0.09, bz), 0.105, 0.10, 5, 12)
	}

	// For octagon decks, also add mid-edge beacons for denser lighting.
	if n == 8 {
		for i := 0; i < n; i++ {
			p0 := pts[i]
			p1 := pts[(i+1)%n]
			mx := (p0[0] + p1[0]) * 0.5 * 0.945
			mz := (p0[1] + p1[1]) * 0.5 * 0.945
			// Skip the exact stair opening center on +Z.
			if mz > 0 && math.Abs(mx) < 1.2 {
				continue
			}
			b.equipment.addCylinder(mhlpdTranslate(mx, deckTop+0.04, mz), 0.13, 0.11, 0.08, 10, true, true)
			b.beacon.addDome(mhlpdTranslate(mx, deckTop+0.08, mz), 0.09, 0.085, 4, 10)
		}
	}

	// Style-specific extra approach strobes on sci-fi deck corners.
	if opts.Style == mhlpdStyleScifi {
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			px := pts[0][0] // just to ensure non-zero ref
			_ = px
			rMax := math.Hypot(pts[0][0], pts[0][1])
			sx := rMax * 0.84 * math.Cos(ang)
			sz := rMax * 0.84 * math.Sin(ang)
			b.warning.addBox(mhlpdTranslate(sx, deckTop+0.02, sz), 0.55, 0.04, 0.14)
		}
	}
}

// -----------------------------------------------------------------------------
// Style-specific deck & substructure builders
// -----------------------------------------------------------------------------

func mhlpdBuildRooftop(b *mhlpdBuckets, pts [][2]float64, rx, rz float64, opts mhlpdOptions, rng *mhlpdRNG) {
	deckTop := opts.Height
	slabThick := math.Min(0.46, math.Max(0.20, deckTop*0.42))
	deckBot := deckTop - slabThick

	// Main rooftop helipad deck slab.
	b.deck.addPolygonPrism(pts, deckBot, deckTop, true, true)

	// Stepped perimeter steel drainage curb / coping flange.
	curbPts := make([][2]float64, len(pts))
	for i, p := range pts {
		curbPts[i] = [2]float64{p[0] * 1.025, p[1] * 1.025}
	}
	b.structure.addPolygonPrism(curbPts, deckBot-0.06, deckBot+0.12, true, true)

	// Under-deck steel I-beam grillage & support columns when elevated.
	if deckBot > 0.12 {
		beamH := math.Min(0.32, deckBot*0.45)
		beamY := deckBot - beamH*0.5

		// Primary transverse & longitudinal grillage beams.
		nBeams := 4
		for i := 0; i < nBeams; i++ {
			f := -0.62 + 1.24*float64(i)/float64(nBeams-1)
			bx := rx * f
			bz := rz * f
			spanZ := rz * math.Sqrt(math.Max(0.2, 1.0-f*f*0.85)) * 1.75
			spanX := rx * math.Sqrt(math.Max(0.2, 1.0-f*f*0.85)) * 1.75
			b.structure.addBox(mhlpdTranslate(bx, beamY, 0), 0.24, beamH, spanZ)
			b.structure.addBox(mhlpdTranslate(0, beamY, bz), spanX, beamH, 0.24)
		}

		// 8 perimeter steel columns with concrete base plinths and X-bracing.
		colH := deckBot - beamH*0.2
		nCols := 8
		colPos := make([][2]float64, nCols)
		for i := 0; i < nCols; i++ {
			ang := (float64(i)/float64(nCols))*2.0*math.Pi + math.Pi/8.0
			cx := rx * 0.78 * math.Cos(ang)
			cz := rz * 0.78 * math.Sin(ang)
			colPos[i] = [2]float64{cx, cz}

			// Column shaft & base plinth.
			b.structure.addBox(mhlpdTranslate(cx, colH*0.5, cz), 0.34, colH, 0.34)
			b.equipment.addBox(mhlpdTranslate(cx, 0.10, cz), 0.62, 0.20, 0.62)
			// Top capital plate.
			b.structure.addBox(mhlpdTranslate(cx, colH-0.06, cz), 0.54, 0.12, 0.54)
		}

		// Perimeter X-bracing between columns if tall enough.
		if colH >= 0.95 {
			for i := 0; i < nCols; i++ {
				if i%2 == 1 {
					continue
				}
				c0 := colPos[i]
				c1 := colPos[(i+1)%nCols]
				b.structure.addBeam([3]float64{c0[0], 0.22, c0[1]}, [3]float64{c1[0], colH - 0.18, c1[1]}, 0.085, 0.085)
				b.structure.addBeam([3]float64{c1[0], 0.22, c1[1]}, [3]float64{c0[0], colH - 0.18, c0[1]}, 0.085, 0.085)
			}
		}

		// 4 inner core columns.
		for _, sx := range []float64{-0.30, 0.30} {
			for _, sz := range []float64{-0.30, 0.30} {
				cx, cz := rx*sx, rz*sz
				b.structure.addBox(mhlpdTranslate(cx, colH*0.5, cz), 0.38, colH, 0.38)
				b.equipment.addBox(mhlpdTranslate(cx, 0.10, cz), 0.68, 0.20, 0.68)
			}
		}
	}

	mhlpdAddTouchdownMarkings(b, rx, rz, deckTop, opts)
	mhlpdAddSafetyCatchNet(b, pts, deckTop, opts)
	mhlpdAddAccessStairs(b, rz, deckTop, opts)
	mhlpdAddWindsockMast(b, rx, rz, deckTop, opts, rng)
	mhlpdAddFireAndRefuelStation(b, rx, rz, deckTop, opts, rng)
	mhlpdAddPerimeterBeacons(b, pts, deckTop, opts)
}

func mhlpdBuildMilitary(b *mhlpdBuckets, pts [][2]float64, rx, rz float64, opts mhlpdOptions, rng *mhlpdRNG) {
	deckTop := opts.Height
	slabThick := math.Min(0.26, math.Max(0.14, deckTop*0.55))
	deckBot := deckTop - slabThick

	// Base field embankment / compacted foundation pad extending to y = 0.
	basePts := make([][2]float64, len(pts))
	skirtExpand := 1.0 + math.Min(0.18, deckBot*0.08)
	for i, p := range pts {
		basePts[i] = [2]float64{p[0] * skirtExpand, p[1] * skirtExpand}
	}
	if deckBot > 0.05 {
		b.equipment.addPolygonPrism(basePts, 0, deckBot, true, true)
	}

	// Main steel deck sub-slab.
	b.deck.addPolygonPrism(pts, deckBot, deckTop, true, true)

	// Marston-Mat (PSP - Pierced Steel Planking) interlocking plank ribs laid across the deck.
	plankPitch := 0.85
	nPlanks := int(math.Floor((rz * 1.78) / plankPitch))
	if nPlanks < 6 {
		nPlanks = 6
	}
	for i := 0; i < nPlanks; i++ {
		z := -rz*0.86 + (float64(i)+0.5)*(rz*1.72)/float64(nPlanks)
		ratio := math.Abs(z) / math.Max(1e-4, rz)
		halfW := rx * math.Sqrt(math.Max(0.12, 1.0-ratio*ratio*0.85)) * 0.92
		if halfW < 0.8 {
			continue
		}
		// Plank rib strip & interlocking seam bevel.
		b.structure.addBox(mhlpdTranslate(0, deckTop+0.008, z), halfW*2.0, 0.016, 0.08)
	}

	// Heavy perimeter steel anchor stakes & angled blast-berm gussets around the pad.
	nStakes := 12
	for i := 0; i < nStakes; i++ {
		ang := (float64(i) / float64(nStakes)) * 2.0 * math.Pi
		px := rx * 1.01 * math.Cos(ang)
		pz := rz * 1.01 * math.Sin(ang)
		// Skip stair centerline on +Z.
		if pz > rz*0.75 && math.Abs(px) < 1.8 {
			continue
		}
		b.structure.addBox(mhlpdTranslate(px, deckTop*0.5, pz), 0.16, deckTop+0.12, 0.16)
		// Ground anchor brace plate.
		ox := rx * (skirtExpand + 0.04) * math.Cos(ang)
		oz := rz * (skirtExpand + 0.04) * math.Sin(ang)
		b.structure.addBeam([3]float64{px, deckTop - 0.10, pz}, [3]float64{ox, 0.06, oz}, 0.11, 0.11)
	}

	// Tactical fuel drum & supply crate cluster near the perimeter edge.
	crateAng := math.Pi * 0.72
	cx := rx * 0.76 * math.Cos(crateAng)
	cz := rz * 0.76 * math.Sin(crateAng)
	b.equipment.addBox(mhlpdTranslate(cx, deckTop+0.32, cz), 1.15, 0.64, 0.78)
	b.accent.addCylinder(mhlpdTranslate(cx+0.88, deckTop+0.44, cz), 0.28, 0.28, 0.88, 14, true, true)
	b.accent.addCylinder(mhlpdTranslate(cx+0.88, deckTop+0.44, cz-0.62), 0.28, 0.28, 0.88, 14, true, true)

	mhlpdAddTouchdownMarkings(b, rx, rz, deckTop, opts)
	mhlpdAddSafetyCatchNet(b, pts, deckTop, opts)
	mhlpdAddAccessStairs(b, rz, deckTop, opts)
	mhlpdAddWindsockMast(b, rx, rz, deckTop, opts, rng)
	mhlpdAddFireAndRefuelStation(b, rx, rz, deckTop, opts, rng)
	mhlpdAddPerimeterBeacons(b, pts, deckTop, opts)
}

func mhlpdBuildScifi(b *mhlpdBuckets, pts [][2]float64, rx, rz float64, opts mhlpdOptions, rng *mhlpdRNG) {
	deckTop := opts.Height
	slabThick := math.Min(0.62, math.Max(0.22, deckTop*0.46))
	deckBot := deckTop - slabThick

	// Upper armored composite landing deck.
	b.deck.addPolygonPrism(pts, deckBot+slabThick*0.35, deckTop, true, true)

	// Chamfered lower hull fairing (slightly inset).
	lowerPts := make([][2]float64, len(pts))
	for i, p := range pts {
		lowerPts[i] = [2]float64{p[0] * 0.90, p[1] * 0.90}
	}
	b.structure.addPolygonPrism(lowerPts, deckBot, deckBot+slabThick*0.35, true, true)

	// 4 recessed VTOL thruster exhaust blast-deflector vent grates in quadrants.
	rMin := math.Min(rx, rz)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		vx := rMin * 0.72 * math.Cos(ang)
		vz := rMin * 0.72 * math.Sin(ang)
		vt := mhlpdTranslate(vx, deckTop+0.015, vz).then(mhlpdRotY(-ang))
		// Vent frame.
		b.equipment.addBox(vt, 1.45, 0.04, 0.82)
		// Angled blast louvers inside vent.
		for l := -2; l <= 2; l++ {
			lt := vt.then(mhlpdTranslate(float64(l)*0.24, 0.02, 0)).then(mhlpdRotZ(0.32))
			b.netting.addBox(lt, 0.08, 0.06, 0.70)
		}
	}

	// Radial armored deck seam ribs.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		p0 := [3]float64{rx * 0.65 * math.Cos(ang), deckTop + 0.014, rz * 0.65 * math.Sin(ang)}
		p1 := [3]float64{rx * 0.93 * math.Cos(ang), deckTop + 0.014, rz * 0.93 * math.Sin(ang)}
		b.structure.addBeam(p0, p1, 0.14, 0.028)
	}

	// Heavy battered orbital support pylons & central under-deck reactor core ring.
	if deckBot > 0.12 {
		// Central power/service core cylinder.
		coreR := rMin * 0.26
		b.equipment.addCylinder(mhlpdTranslate(0, deckBot*0.5, 0), coreR*1.12, coreR, deckBot, 16, true, true)
		// Glowing energy conduit ring around central core.
		b.warning.addAnnularRing(coreR*1.02, coreR*1.02, coreR*1.16, coreR*1.16, deckBot*0.42, deckBot*0.56, 16, 0)

		// 8 battered hydraulic landing pylons radiating outward to armored ground footings.
		nLegs := 8
		for i := 0; i < nLegs; i++ {
			ang := (float64(i)/float64(nLegs))*2.0*math.Pi + math.Pi/8.0
			topX := rx * 0.68 * math.Cos(ang)
			topZ := rz * 0.68 * math.Sin(ang)
			botX := rx * 0.92 * math.Cos(ang)
			botZ := rz * 0.92 * math.Sin(ang)

			// Main battered strut.
			b.structure.addBeam([3]float64{topX, deckBot + 0.04, topZ}, [3]float64{botX, 0.14, botZ}, 0.42, 0.42)
			// Hydraulic piston sleeve along inner face.
			b.accent.addBeam(
				[3]float64{topX * 0.92, deckBot * 0.82, topZ * 0.92},
				[3]float64{botX * 0.92, 0.24, botZ * 0.92},
				0.18, 0.18,
			)
			// Armored ground footpad.
			b.equipment.addCylinder(mhlpdTranslate(botX, 0.11, botZ), 0.66, 0.52, 0.22, 8, true, true)
			// Horizontal tie strut to central core.
			b.structure.addBeam(
				[3]float64{coreR * math.Cos(ang), deckBot * 0.48, coreR * math.Sin(ang)},
				[3]float64{(topX + botX) * 0.5, deckBot * 0.48, (topZ + botZ) * 0.5},
				0.20, 0.22,
			)
		}
	}

	mhlpdAddTouchdownMarkings(b, rx, rz, deckTop, opts)
	mhlpdAddSafetyCatchNet(b, pts, deckTop, opts)
	mhlpdAddAccessStairs(b, rz, deckTop, opts)
	mhlpdAddWindsockMast(b, rx, rz, deckTop, opts, rng)
	mhlpdAddFireAndRefuelStation(b, rx, rz, deckTop, opts, rng)
	mhlpdAddPerimeterBeacons(b, pts, deckTop, opts)
}

// -----------------------------------------------------------------------------
// Material palettes & scene assembly
// -----------------------------------------------------------------------------

type mhlpdPalette struct {
	deck       [3]float32
	deckR      float32
	deckM      float32
	structure  [3]float32
	structureR float32
	structureM float32
	marking    [3]float32
	markingR   float32
	netting    [3]float32
	nettingR   float32
	nettingM   float32
	accent     [3]float32
	accentR    float32
	equipment  [3]float32
	equipmentR float32
	equipmentM float32
	beaconCol  [3]float32
	beaconEm   math3d.Vec3
	warningCol [3]float32
	warningEm  math3d.Vec3
}

func mhlpdStylePalette(style, matPreset string, lit bool) mhlpdPalette {
	var pal mhlpdPalette
	switch style {
	case mhlpdStyleMilitary:
		pal = mhlpdPalette{
			deck:       [3]float32{0.31, 0.34, 0.26},
			deckR:      0.74,
			deckM:      0.42,
			structure:  [3]float32{0.26, 0.29, 0.22},
			structureR: 0.62,
			structureM: 0.58,
			marking:    [3]float32{0.86, 0.74, 0.22},
			markingR:   0.64,
			netting:    [3]float32{0.34, 0.36, 0.30},
			nettingR:   0.52,
			nettingM:   0.65,
			accent:     [3]float32{0.82, 0.30, 0.14},
			accentR:    0.46,
			equipment:  [3]float32{0.34, 0.31, 0.24},
			equipmentR: 0.80,
			equipmentM: 0.12,
			beaconCol:  [3]float32{0.92, 0.68, 0.16},
			warningCol: [3]float32{0.92, 0.20, 0.14},
		}
		if lit {
			pal.beaconEm = math3d.Vec3{X: 2.2, Y: 1.45, Z: 0.22}
			pal.warningEm = math3d.Vec3{X: 2.3, Y: 0.32, Z: 0.18}
		}
	case mhlpdStyleScifi:
		pal = mhlpdPalette{
			deck:       [3]float32{0.20, 0.23, 0.28},
			deckR:      0.46,
			deckM:      0.62,
			structure:  [3]float32{0.28, 0.32, 0.38},
			structureR: 0.38,
			structureM: 0.78,
			marking:    [3]float32{0.88, 0.92, 0.96},
			markingR:   0.42,
			netting:    [3]float32{0.38, 0.44, 0.52},
			nettingR:   0.36,
			nettingM:   0.82,
			accent:     [3]float32{0.90, 0.46, 0.12},
			accentR:    0.38,
			equipment:  [3]float32{0.16, 0.19, 0.24},
			equipmentR: 0.44,
			equipmentM: 0.68,
			beaconCol:  [3]float32{0.18, 0.88, 0.96},
			warningCol: [3]float32{0.96, 0.42, 0.14},
		}
		if lit {
			pal.beaconEm = math3d.Vec3{X: 0.35, Y: 2.25, Z: 2.55}
			pal.warningEm = math3d.Vec3{X: 2.40, Y: 0.85, Z: 0.22}
		}
	default: // rooftop
		pal = mhlpdPalette{
			deck:       [3]float32{0.44, 0.46, 0.48},
			deckR:      0.86,
			deckM:      0.04,
			structure:  [3]float32{0.32, 0.36, 0.40},
			structureR: 0.48,
			structureM: 0.72,
			marking:    [3]float32{0.92, 0.82, 0.18},
			markingR:   0.58,
			netting:    [3]float32{0.58, 0.62, 0.66},
			nettingR:   0.42,
			nettingM:   0.78,
			accent:     [3]float32{0.88, 0.24, 0.14},
			accentR:    0.42,
			equipment:  [3]float32{0.36, 0.39, 0.42},
			equipmentR: 0.58,
			equipmentM: 0.34,
			beaconCol:  [3]float32{0.18, 0.90, 0.42},
			warningCol: [3]float32{0.94, 0.22, 0.16},
		}
		if lit {
			pal.beaconEm = math3d.Vec3{X: 0.30, Y: 2.30, Z: 0.80}
			pal.warningEm = math3d.Vec3{X: 2.40, Y: 0.35, Z: 0.20}
		}
	}

	// Apply explicit deck material preset override.
	switch matPreset {
	case mhlpdMatConcrete:
		pal.deck = [3]float32{0.46, 0.48, 0.49}
		pal.deckR = 0.88
		pal.deckM = 0.04
	case mhlpdMatSteel:
		pal.deck = [3]float32{0.36, 0.40, 0.45}
		pal.deckR = 0.42
		pal.deckM = 0.78
	case mhlpdMatMarston:
		pal.deck = [3]float32{0.31, 0.34, 0.26}
		pal.deckR = 0.72
		pal.deckM = 0.45
	case mhlpdMatComposite:
		pal.deck = [3]float32{0.20, 0.23, 0.28}
		pal.deckR = 0.46
		pal.deckM = 0.62
	}

	return pal
}

func mhlpdBuildScene(opts mhlpdOptions) (*scenemodel.Built, mhlpdReport, error) {
	if !mhlpdValidStyle(opts.Style) {
		return nil, mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: unknown style %q", opts.Style)
	}
	if !mhlpdValidShape(opts.Shape) {
		return nil, mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: unknown shape %q", opts.Shape)
	}
	effMat := mhlpdResolveMaterial(opts.Style, opts.Material)
	if !mhlpdValidMaterial(effMat) {
		return nil, mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: unknown material %q", opts.Material)
	}
	effWidth := opts.Width
	if effWidth <= 0 {
		effWidth = opts.Diameter
	}

	rx := effWidth * 0.5
	rz := opts.Diameter * 0.5
	pts, _, _ := mhlpdDeckPolygon(rx, rz, opts.Shape)

	b := mhlpdNewBuckets()
	rng := mhlpdNewRNG(opts.Seed)

	switch opts.Style {
	case mhlpdStyleRooftop:
		mhlpdBuildRooftop(b, pts, rx, rz, opts, rng)
	case mhlpdStyleMilitary:
		mhlpdBuildMilitary(b, pts, rx, rz, opts, rng)
	case mhlpdStyleScifi:
		mhlpdBuildScifi(b, pts, rx, rz, opts, rng)
	default:
		return nil, mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: unknown style %q", opts.Style)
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

	pal := mhlpdStylePalette(opts.Style, effMat, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mhlpdSpecMat struct {
		mesh *mhlpdSubmesh
		mat  scenemodel.Material
	}
	specs := []mhlpdSpecMat{
		{b.deck, makeMat("helipad_landing_deck", pal.deck, pal.deckR, pal.deckM, math3d.Vec3{})},
		{b.structure, makeMat("helipad_support_structure", pal.structure, pal.structureR, pal.structureM, math3d.Vec3{})},
		{b.marking, makeMat("helipad_touchdown_marking", pal.marking, pal.markingR, 0.04, math3d.Vec3{})},
		{b.netting, makeMat("helipad_safety_netting", pal.netting, pal.nettingR, pal.nettingM, math3d.Vec3{})},
		{b.accent, makeMat("helipad_safety_accent", pal.accent, pal.accentR, 0.12, math3d.Vec3{})},
		{b.equipment, makeMat("helipad_service_equipment", pal.equipment, pal.equipmentR, pal.equipmentM, math3d.Vec3{})},
		{b.beacon, makeMat("helipad_touchdown_beacon", pal.beaconCol, 0.18, 0.05, pal.beaconEm)},
		{b.warning, makeMat("helipad_obstruction_light", pal.warningCol, 0.18, 0.05, pal.warningEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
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
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("helipad_platform")
	if err := root.AddChild(node); err != nil {
		return nil, mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"helipad_platform": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "helipad_platform",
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

	rep := mhlpdReport{
		Style:       opts.Style,
		Shape:       opts.Shape,
		Material:    effMat,
		Diameter:    opts.Diameter,
		Width:       effWidth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mhlpdCleanVec3(bMin),
		BoundsMax:   mhlpdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhlpdWriteGLB(outPath string, opts mhlpdOptions) (mhlpdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhlpdReport{}, errors.New("gen mesh helipadprop: output path is required")
	}
	built, rep, err := mhlpdBuildScene(opts)
	if err != nil {
		return mhlpdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: mkdir: %w", err)
	}
	if err := mhlpdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhlpdReport{}, fmt.Errorf("gen mesh helipadprop: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhlpdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhelipadprop-*.tmp")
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

func mhlpdCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
