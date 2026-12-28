package meshcat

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mctpsDefaultStyle = "onager"
	mctpsDefaultArm   = 0.35
	mctpsDefaultLit   = true
	mctpsDefaultSeed  = int64(1)
)

type mctpsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Arm    float64
	Lit    bool
	Seed   int64
}

type mctpsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Arm         float64    `json:"arm"`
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

type mctpsResult struct {
	clikit.Result
	mctpsReport
}

// mctpsStyles maps the -style values of gen mesh catapult that build the Roman torsion onager, iron-banded mangonel and fire-pot incendiary launcher kiln gen mesh catapultsiege made, before it was merged into catapult, to that builder's own style names.
var mctpsStyles = map[string]string{"torsion-onager": "onager", "iron-mangonel": "mangonel", "firepot": "firepot"}

// mctpsOnly are the flags that only those styles read.
var mctpsOnly = []string{"width", "lit"}

// mctpsArmMin and mctpsArmSpan turn -arm-angle in degrees into the builder's arm factor: the arm rises from 22 degrees cocked to 82 degrees fired, as factor 0 to 1.
const (
	mctpsArmMin  = 22.0
	mctpsArmSpan = 60.0
)

// mctpsFlags are those styles' own flags.
type mctpsFlags struct {
	width float64
	lit   bool
}

func (f *mctpsFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style torsion-onager, iron-mangonel or firepot, overall chassis `width` in metres (0 uses the style default)")
	fs.BoolVar(&f.lit, "lit", mctpsDefaultLit, "with -style torsion-onager, iron-mangonel or firepot, light the incendiary fire-pot and brazier embers")
}

// mctpsArgs are the catapult flags those styles read besides their own.
type mctpsArgs struct {
	style          string
	length, height float64
	armAngle       float64
	seed           int64
	out            string
	asJSON         bool
	flags          mctpsFlags
}

func mctpsPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mctpsRun builds -style torsion-onager, iron-mangonel or firepot with that builder's own defaults for every flag left unset: the style's own size, the arm at 43 degrees (factor 0.35) and seed 1.
func mctpsRun(a *clikit.IO, set map[string]bool, v mctpsArgs) error {
	for _, name := range []string{"loaded", "wood-color", "metal-color", "stone-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	if !strings.EqualFold(filepath.Ext(v.out), ".glb") {
		return clikit.Usagef("-o must end in .glb, got %q", v.out)
	}
	width := v.flags.width
	depth := mctpsPick(set, "length", v.length, 0)
	height := mctpsPick(set, "height", v.height, 0)
	if set["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
		return clikit.Usagef("-width must be finite and > 0, got %v", width)
	}
	if set["length"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
		return clikit.Usagef("-length must be finite and > 0 with -style %s, got %v", v.style, depth)
	}
	if set["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
		return clikit.Usagef("-height must be finite and > 0 with -style %s, got %v", v.style, height)
	}
	arm := mctpsDefaultArm
	if set["arm-angle"] {
		if math.IsNaN(v.armAngle) || math.IsInf(v.armAngle, 0) || v.armAngle < mctpsArmMin || v.armAngle > mctpsArmMin+mctpsArmSpan {
			return clikit.Usagef("-arm-angle must be finite and in [%g, %g] with -style %s, got %v", mctpsArmMin, mctpsArmMin+mctpsArmSpan, v.style, v.armAngle)
		}
		arm = (v.armAngle - mctpsArmMin) / mctpsArmSpan
	}

	opts := mctpsOptions{
		Style:  mctpsStyles[v.style],
		Width:  width,
		Depth:  depth,
		Height: height,
		Arm:    arm,
		Lit:    v.flags.lit,
		Seed:   mctpsPick(set, "seed", v.seed, mctpsDefaultSeed),
	}

	built, rep, err := mctpsBuildScene(opts)
	if err != nil {
		return err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return fmt.Errorf("gen mesh catapult: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(v.out), 0o755); err != nil {
		return fmt.Errorf("gen mesh catapult: mkdir: %w", err)
	}
	if err := mediaexr.WriteFile(v.out, glbBytes); err != nil {
		return fmt.Errorf("gen mesh catapult: write %s: %w", v.out, err)
	}
	rep.Output = v.out
	rep.Style = v.style

	doc := mctpsResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcatapult"},
		mctpsReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, arm=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Arm, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

type mctpsStyleSpec struct {
	defaultWidth  float64
	defaultDepth  float64
	defaultHeight float64
}

func mctpsStyleSpecFor(style string) (mctpsStyleSpec, bool) {
	switch style {
	case "onager":
		return mctpsStyleSpec{defaultWidth: 2.1, defaultDepth: 3.2, defaultHeight: 2.2}, true
	case "mangonel":
		return mctpsStyleSpec{defaultWidth: 2.6, defaultDepth: 4.0, defaultHeight: 2.9}, true
	case "firepot":
		return mctpsStyleSpec{defaultWidth: 2.5, defaultDepth: 3.8, defaultHeight: 2.75}, true
	default:
		return mctpsStyleSpec{}, false
	}
}

type mctpsVec3 struct {
	x, y, z float64
}

func mctpsV3(x, y, z float64) mctpsVec3 { return mctpsVec3{x: x, y: y, z: z} }

func (v mctpsVec3) add(o mctpsVec3) mctpsVec3 { return mctpsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mctpsVec3) sub(o mctpsVec3) mctpsVec3 { return mctpsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mctpsVec3) scale(s float64) mctpsVec3 { return mctpsVec3{v.x * s, v.y * s, v.z * s} }
func (v mctpsVec3) dot(o mctpsVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mctpsVec3) cross(o mctpsVec3) mctpsVec3 {
	return mctpsVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mctpsVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mctpsVec3) norm() mctpsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mctpsVec3{0, 1, 0}
	}
	return mctpsVec3{v.x / l, v.y / l, v.z / l}
}

func mctpsLerp3(a, b mctpsVec3, t float64) mctpsVec3 {
	return mctpsVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

// mctpsRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mctpsRNG struct {
	state uint64
}

func mctpsNewRNG(seed int64) *mctpsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mctpsRNG{state: s}
}

func (r *mctpsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctpsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mctpsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mctpsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mctpsSubmesh) addVertex(p, n mctpsVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mctpsSubmesh) addQuad(p0, p1, p2, p3 mctpsVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mctpsSubmesh) addTri(p0, p1, p2 mctpsVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mctpsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mctpsV3(x0, y0, z1), mctpsV3(x1, y0, z1), mctpsV3(x1, y1, z1), mctpsV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mctpsV3(x1, y0, z0), mctpsV3(x0, y0, z0), mctpsV3(x0, y1, z0), mctpsV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	m.addQuad(mctpsV3(x1, y0, z1), mctpsV3(x1, y0, z0), mctpsV3(x1, y1, z0), mctpsV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	m.addQuad(mctpsV3(x0, y0, z0), mctpsV3(x0, y0, z1), mctpsV3(x0, y1, z1), mctpsV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mctpsV3(x0, y1, z1), mctpsV3(x1, y1, z1), mctpsV3(x1, y1, z0), mctpsV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mctpsV3(x0, y0, z0), mctpsV3(x1, y0, z0), mctpsV3(x1, y0, z1), mctpsV3(x0, y0, z1), 0, 0, sx, sz)
}

// addOrientedBox places a box aligned to the right-handed orthonormal frame (right, up, fwd).
func (m *mctpsSubmesh) addOrientedBox(center, right, up, fwd mctpsVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	r := right.norm()
	u := up.norm()
	f := fwd.norm()
	pt := func(lx, ly, lz float64) mctpsVec3 {
		return center.add(r.scale(lx)).add(u.scale(ly)).add(f.scale(lz))
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	// +fwd
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, sx, sy)
	// -fwd
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, sx, sy)
	// +right
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, sz, sy)
	// -right
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, sz, sy)
	// +up
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, sx, sz)
	// -up
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, sx, sz)
}

func mctpsOrthoBasis(dir mctpsVec3) (mctpsVec3, mctpsVec3) {
	d := dir.norm()
	up := mctpsV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.94 {
		up = mctpsV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func (m *mctpsSubmesh) addBeam(p0, p1 mctpsVec3, w, d float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || w <= 0 || d <= 0 {
		return
	}
	u, v := mctpsOrthoBasis(diff)
	hu := u.scale(w * 0.5)
	hv := v.scale(d * 0.5)

	c0 := p0.sub(hu).sub(hv)
	c1 := p0.add(hu).sub(hv)
	c2 := p0.add(hu).add(hv)
	c3 := p0.sub(hu).add(hv)

	c4 := p1.sub(hu).sub(hv)
	c5 := p1.add(hu).sub(hv)
	c6 := p1.add(hu).add(hv)
	c7 := p1.sub(hu).add(hv)

	m.addQuad(c0, c1, c5, c4, 0, 0, w, length)
	m.addQuad(c1, c2, c6, c5, 0, 0, d, length)
	m.addQuad(c2, c3, c7, c6, 0, 0, w, length)
	m.addQuad(c3, c0, c4, c7, 0, 0, d, length)
	m.addQuad(c3, c2, c1, c0, 0, 0, w, d)
	m.addQuad(c4, c5, c6, c7, 0, 0, w, d)
}

func (m *mctpsSubmesh) addCylinder(p0, p1 mctpsVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 5 {
		segs = 5
	}
	axis := diff.norm()
	u, v := mctpsOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		n := radDir.add(axis.scale(slope)).norm()
		uf := float64(i) / float64(segs)

		m.addVertex(p0.add(radDir.scale(r0)), n, uf, 0)
		m.addVertex(p1.add(radDir.scale(r1)), n, uf, length)
	}

	for i := 0; i < segs; i++ {
		b0 := baseIdx + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.indices = append(m.indices, b0, b1, t1, b0, t1, t0)
	}

	if capBottom && r0 > 1e-6 {
		bn := axis.scale(-1)
		cIdx := m.addVertex(p0, bn, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			m.addVertex(p0.add(radDir.scale(r0)), bn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capTop && r1 > 1e-6 {
		tn := axis
		cIdx := m.addVertex(p1, tn, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			m.addVertex(p1.add(radDir.scale(r1)), tn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addHollowRing builds a thick wheel rim/tire ring along axis centered at center.
func (m *mctpsSubmesh) addHollowRing(center, axis mctpsVec3, innerR, outerR, width float64, segs int) {
	if innerR <= 0 || outerR <= innerR || width <= 0 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	ax := axis.norm()
	u, v := mctpsOrthoBasis(ax)
	hw := width * 0.5
	pNeg := center.sub(ax.scale(hw))
	pPos := center.add(ax.scale(hw))

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		r0 := u.scale(math.Cos(a0)).add(v.scale(math.Sin(a0)))
		r1 := u.scale(math.Cos(a1)).add(v.scale(math.Sin(a1)))

		o0n := pNeg.add(r0.scale(outerR))
		o1n := pNeg.add(r1.scale(outerR))
		o1p := pPos.add(r1.scale(outerR))
		o0p := pPos.add(r0.scale(outerR))

		i0n := pNeg.add(r0.scale(innerR))
		i1n := pNeg.add(r1.scale(innerR))
		i1p := pPos.add(r1.scale(innerR))
		i0p := pPos.add(r0.scale(innerR))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer tread surface.
		m.addQuad(o0n, o1n, o1p, o0p, u0, 0, u1, width)
		// Inner rim bore.
		m.addQuad(i1n, i0n, i0p, i1p, u0, 0, u1, width)
		// +axis cheek.
		m.addQuad(i0p, o0p, o1p, i1p, u0, 0, u1, outerR-innerR)
		// -axis cheek.
		m.addQuad(o0n, i0n, i1n, o1n, u0, 0, u1, outerR-innerR)
	}
}

func (m *mctpsSubmesh) addTorusArc(center, axis mctpsVec3, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || endAng <= startAng {
		return
	}
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	ax := axis.norm()
	u, v := mctpsOrthoBasis(ax)

	baseIdx := uint32(len(m.positions))
	stride := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		t := float64(i) / float64(majorSegs)
		phi := startAng + (endAng-startAng)*t
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := u.scale(cp).add(v.scale(sp))
		ringCenter := center.add(rad.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			s := float64(j) / float64(minorSegs)
			theta := 2.0 * math.Pi * s
			ct, st := math.Cos(theta), math.Sin(theta)
			n := rad.scale(ct).add(ax.scale(st)).norm()
			p := ringCenter.add(n.scale(minorR))
			m.addVertex(p, n, t, s)
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

func (m *mctpsSubmesh) addSphere(center mctpsVec3, radius float64, stacks, slices int) {
	if radius <= 0 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	baseIdx := uint32(len(m.positions))
	stride := slices + 1
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := 2.0 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			n := mctpsV3(nx, ny, nz).norm()
			p := center.add(n.scale(radius))
			m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, c, b, a, d, c)
		}
	}
}

// addFacetedBoulder builds a carved, faceted siege boulder using deterministic radial displacement.
func (m *mctpsSubmesh) addFacetedBoulder(center mctpsVec3, radius float64, rng *mctpsRNG) {
	if radius <= 0 {
		return
	}
	const stacks, slices = 7, 10
	phaseA := rng.rangeF(0, 2.0*math.Pi)
	phaseB := rng.rangeF(0, 2.0*math.Pi)
	phaseC := rng.rangeF(0, 2.0*math.Pi)

	pts := make([][]mctpsVec3, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		pts[i] = make([]mctpsVec3, slices+1)
		for j := 0; j <= slices; j++ {
			jj := j % slices
			theta := 2.0 * math.Pi * float64(jj) / float64(slices)
			dx := sp * math.Cos(theta)
			dy := cp
			dz := sp * math.Sin(theta)
			bump := 1.0 +
				0.085*math.Sin(dx*3.2+phaseA)*math.Cos(dz*2.7+phaseB) +
				0.055*math.Cos(dy*4.1+phaseC) +
				0.04*math.Sin((dx+dy-dz)*4.5+phaseA)
			r := radius * bump
			pts[i][j] = center.add(mctpsV3(dx*r, dy*r*0.94, dz*r))
		}
	}

	for i := 0; i < stacks; i++ {
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)
		for j := 0; j < slices; j++ {
			u0 := float64(j) / float64(slices)
			u1 := float64(j+1) / float64(slices)
			p00 := pts[i][j]
			p10 := pts[i+1][j]
			p11 := pts[i+1][j+1]
			p01 := pts[i][j+1]
			if i > 0 {
				m.addTri(p00, p01, p11, u0, v0, u1, v0, u1, v1)
			}
			if i < stacks-1 {
				m.addTri(p00, p11, p10, u0, v0, u1, v1, u0, v1)
			}
		}
	}
}

// addLathe revolves a (axialDist, radius) profile around axis starting from origin.
func (m *mctpsSubmesh) addLathe(origin, axis mctpsVec3, profile [][2]float64, segs int, capStart, capEnd bool) {
	if len(profile) < 2 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	ax := axis.norm()

	for s := 0; s < len(profile)-1; s++ {
		y0, r0 := profile[s][0], profile[s][1]
		y1, r1 := profile[s+1][0], profile[s+1][1]
		if r0 <= 1e-6 && r1 <= 1e-6 {
			continue
		}
		p0 := origin.add(ax.scale(y0))
		p1 := origin.add(ax.scale(y1))
		if p1.sub(p0).len() < 1e-6 {
			continue
		}
		m.addCylinder(p0, p1, r0, r1, segs, capStart && s == 0, capEnd && s == len(profile)-2)
	}
}

func (m *mctpsSubmesh) addTubePath(pts []mctpsVec3, radius float64, radialSegs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if radialSegs < 5 {
		radialSegs = 5
	}
	nPts := len(pts)
	baseIdx := uint32(len(m.positions))
	stride := radialSegs + 1

	var prevU mctpsVec3
	for i := 0; i < nPts; i++ {
		var tangent mctpsVec3
		switch {
		case i == 0:
			tangent = pts[1].sub(pts[0]).norm()
		case i == nPts-1:
			tangent = pts[nPts-1].sub(pts[nPts-2]).norm()
		default:
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		var u, v mctpsVec3
		if i == 0 {
			u, v = mctpsOrthoBasis(tangent)
		} else {
			u = prevU.sub(tangent.scale(prevU.dot(tangent)))
			if u.len() < 1e-6 {
				u, v = mctpsOrthoBasis(tangent)
			} else {
				u = u.norm()
				v = tangent.cross(u).norm()
			}
		}
		prevU = u

		vf := float64(i) / float64(nPts-1)
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			n := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
			p := pts[i].add(n.scale(radius))
			m.addVertex(p, n, float64(j)/float64(radialSegs), vf)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, c, b, a, d, c)
		}
	}
}

func (m *mctpsSubmesh) addCatenaryCable(p0, p1 mctpsVec3, sag, radius float64, steps, radialSegs int) {
	if steps < 4 {
		steps = 4
	}
	pts := make([]mctpsVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := mctpsLerp3(p0, p1, t)
		p.y -= 4.0 * sag * t * (1.0 - t)
		pts[i] = p
	}
	m.addTubePath(pts, radius, radialSegs)
}

// addRatchetGear adds a toothed iron ratchet wheel for the windlass and torsion drum.
func (m *mctpsSubmesh) addRatchetGear(center, axis mctpsVec3, rootR, tipR, width float64, teeth int) {
	if teeth < 6 || rootR <= 0 || tipR <= rootR || width <= 0 {
		return
	}
	ax := axis.norm()
	u, v := mctpsOrthoBasis(ax)
	m.addCylinder(center.sub(ax.scale(width*0.5)), center.add(ax.scale(width*0.5)), rootR, rootR, teeth, true, true)
	toothW := (2.0 * math.Pi * rootR / float64(teeth)) * 0.48
	toothH := tipR - rootR
	for i := 0; i < teeth; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		rad := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
		tan := ax.cross(rad).norm()
		tc := center.add(rad.scale(rootR + toothH*0.42))
		m.addOrientedBox(tc, ax, rad, tan, width*0.92, toothH, toothW)
	}
}

type mctpsGeometry struct {
	woodFrame mctpsSubmesh
	woodTrim  mctpsSubmesh
	iron      mctpsSubmesh
	bronze    mctpsSubmesh
	rope      mctpsSubmesh
	leather   mctpsSubmesh
	stone     mctpsSubmesh
	clay      mctpsSubmesh
	emberGlow mctpsSubmesh
}

// addWheel builds a heavy iron-rimmed wooden siege wheel (spoked or solid-banded) centered at center with axle along X.
func (g *mctpsGeometry) addWheel(center mctpsVec3, radius, thickness float64, spokes int, solidCore bool, useBronzeHub bool, spiked bool) {
	ax := mctpsV3(1, 0, 0)
	tireThick := radius * 0.11
	felloeThick := radius * 0.18
	innerFelloeR := radius - tireThick - felloeThick
	if innerFelloeR < radius*0.35 {
		innerFelloeR = radius * 0.35
	}

	// Outer forged iron tire rim.
	g.iron.addHollowRing(center, ax, radius-tireThick, radius, thickness*1.04, 20)
	// Wooden felloe ring.
	g.woodTrim.addHollowRing(center, ax, innerFelloeR, radius-tireThick+0.004, thickness*0.96, 20)

	if solidCore {
		// Solid Roman siege wheel disc with cross battens.
		g.woodFrame.addCylinder(
			center.sub(ax.scale(thickness*0.38)),
			center.add(ax.scale(thickness*0.38)),
			innerFelloeR+0.01, innerFelloeR+0.01, 16, true, true,
		)
		for k := 0; k < 2; k++ {
			ang := float64(k) * math.Pi * 0.5
			dir := mctpsV3(0, math.Cos(ang), math.Sin(ang))
			g.iron.addBeam(
				center.sub(dir.scale(innerFelloeR*0.96)).add(ax.scale(thickness*0.44)),
				center.add(dir.scale(innerFelloeR*0.96)).add(ax.scale(thickness*0.44)),
				thickness*0.18, radius*0.09,
			)
			g.iron.addBeam(
				center.sub(dir.scale(innerFelloeR*0.96)).sub(ax.scale(thickness*0.44)),
				center.add(dir.scale(innerFelloeR*0.96)).sub(ax.scale(thickness*0.44)),
				thickness*0.18, radius*0.09,
			)
		}
	} else {
		// Spoked medieval siege wheel.
		if spokes < 6 {
			spokes = 6
		}
		spokeR := radius * 0.068
		for i := 0; i < spokes; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(spokes)
			dir := mctpsV3(0, math.Cos(ang), math.Sin(ang))
			p0 := center.add(dir.scale(radius * 0.18))
			p1 := center.add(dir.scale(innerFelloeR + 0.02))
			g.woodTrim.addBeam(p0, p1, thickness*0.52, spokeR*1.5)
		}
	}

	// Central wooden wheel nave / hub with iron binding bands.
	hubR := radius * 0.23
	g.woodFrame.addCylinder(
		center.sub(ax.scale(thickness*0.72)),
		center.add(ax.scale(thickness*0.72)),
		hubR, hubR, 12, true, true,
	)
	for _, s := range []float64{-0.52, 0.52} {
		g.iron.addCylinder(
			center.add(ax.scale(thickness*(s-0.12))),
			center.add(ax.scale(thickness*(s+0.12))),
			hubR*1.08, hubR*1.08, 12, true, true,
		)
	}

	// Outer hubcap and iron axle linchpin.
	capMesh := &g.iron
	if useBronzeHub {
		capMesh = &g.bronze
	}
	sign := 1.0
	if center.x < 0 {
		sign = -1.0
	}
	outerFace := center.add(ax.scale(sign * thickness * 0.72))
	capMesh.addCylinder(outerFace, outerFace.add(ax.scale(sign*thickness*0.24)), hubR*0.62, hubR*0.42, 10, true, true)
	// Linchpin through axle stub.
	pinCenter := outerFace.add(ax.scale(sign * thickness * 0.16))
	g.iron.addBox(pinCenter.x, pinCenter.y, pinCenter.z, 0.024, hubR*1.15, 0.024)

	// Optional armored tire studs for firepot style.
	if spiked {
		const studs = 12
		for i := 0; i < studs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(studs)
			dir := mctpsV3(0, math.Cos(ang), math.Sin(ang))
			p0 := center.add(dir.scale(radius - 0.005))
			p1 := center.add(dir.scale(radius + 0.032))
			g.iron.addCylinder(p0, p1, 0.024, 0.011, 6, false, true)
		}
	}
}

// addCornerBracket adds an L-shaped wrought-iron or bronze corner bracket with bolt heads.
func (g *mctpsGeometry) addCornerBracket(corner mctpsVec3, sx, sz, armLen, plateH, plateT float64, useBronze bool) {
	target := &g.iron
	if useBronze {
		target = &g.bronze
	}
	// Wing along X.
	target.addBox(corner.x-sx*armLen*0.5, corner.y, corner.z+sz*plateT*0.5, armLen, plateH, plateT)
	// Wing along Z.
	target.addBox(corner.x+sx*plateT*0.5, corner.y, corner.z-sz*armLen*0.5, plateT, plateH, armLen)
	// Rivet bolts.
	for _, f := range []float64{0.28, 0.72} {
		g.iron.addSphere(mctpsV3(corner.x-sx*armLen*f, corner.y, corner.z+sz*(plateT+0.008)), 0.016, 4, 6)
		g.iron.addSphere(mctpsV3(corner.x+sx*(plateT+0.008), corner.y, corner.z-sz*armLen*f), 0.016, 4, 6)
	}
}

// addTorsionSkein builds the thick twisted rope bundle spanning between the side rails with tension ratchets.
func (g *mctpsGeometry) addTorsionSkein(y, z, railSpan, skeinR float64, useBronzeWashers bool) {
	halfSpan := railSpan * 0.5
	// Core wound rope bundle composed of twisted cord cylinders around the central axis.
	g.rope.addCylinder(mctpsV3(-halfSpan, y, z), mctpsV3(halfSpan, y, z), skeinR*0.86, skeinR*0.86, 14, true, true)
	const strands = 8
	for i := 0; i < strands; i++ {
		ang0 := 2.0 * math.Pi * float64(i) / float64(strands)
		const steps = 10
		pts := make([]mctpsVec3, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			x := -halfSpan + railSpan*t
			ang := ang0 + t*math.Pi*1.35
			r := skeinR * 0.78
			pts[s] = mctpsV3(x, y+math.Cos(ang)*r, z+math.Sin(ang)*r)
		}
		g.rope.addTubePath(pts, skeinR*0.24, 6)
	}

	// Outer tension capstan washers (modiolus) and iron locking keys on both side rails.
	washerMesh := &g.iron
	if useBronzeWashers {
		washerMesh = &g.bronze
	}
	for _, side := range []float64{-1, 1} {
		wx := side * (halfSpan + 0.045)
		washerMesh.addCylinder(
			mctpsV3(wx-side*0.04, y, z),
			mctpsV3(wx+side*0.05, y, z),
			skeinR*1.12, skeinR*0.95, 12, true, true,
		)
		// Transverse iron tension pin bar across the washer face.
		g.iron.addBox(wx+side*0.058, y, z, 0.032, skeinR*1.95, 0.042)
		// Small ratchet teeth collar.
		g.iron.addRatchetGear(mctpsV3(wx+side*0.02, y, z), mctpsV3(1, 0, 0), skeinR*0.92, skeinR*1.12, 0.032, 10)
	}
}

// addWindlass builds the rear ratchet windlass drum, toothed gear, locking pawl, crank levers, and pull rope.
func (g *mctpsGeometry) addWindlass(y, z, railSpan, drumR float64, armRingPos mctpsVec3, armFactor float64) {
	halfSpan := railSpan * 0.5
	// Main wooden windlass axle/drum.
	g.woodTrim.addCylinder(mctpsV3(-halfSpan-0.18, y, z), mctpsV3(halfSpan+0.18, y, z), drumR*0.58, drumR*0.58, 12, true, true)
	g.woodFrame.addCylinder(mctpsV3(-halfSpan*0.72, y, z), mctpsV3(halfSpan*0.72, y, z), drumR, drumR, 14, true, true)

	// Wound rope coils around the drum center.
	const coils = 7
	coilSpan := railSpan * 0.42
	for i := 0; i < coils; i++ {
		cx := -coilSpan*0.5 + coilSpan*float64(i)/float64(coils-1)
		g.rope.addTorusArc(mctpsV3(cx, y, z), mctpsV3(1, 0, 0), drumR+0.018, 0.022, 0, 2.0*math.Pi, 14, 6)
	}

	// Side bearing iron brackets on chassis rails.
	for _, side := range []float64{-1, 1} {
		bx := side * halfSpan
		g.iron.addBox(bx, y-drumR*0.45, z, 0.06, drumR*1.6, drumR*1.4)
		// Ratchet gear on right side, iron collar on left.
		if side > 0 {
			g.iron.addRatchetGear(mctpsV3(bx-0.065, y, z), mctpsV3(1, 0, 0), drumR*1.12, drumR*1.42, 0.042, 12)
			// Locking pawl resting against the ratchet teeth.
			g.iron.addBeam(mctpsV3(bx-0.065, y+drumR*1.55, z+drumR*1.1), mctpsV3(bx-0.065, y+drumR*1.22, z+drumR*0.18), 0.036, 0.048)
		} else {
			g.iron.addCylinder(mctpsV3(bx+0.03, y, z), mctpsV3(bx+0.08, y, z), drumR*1.12, drumR*1.12, 12, true, true)
		}

		// Four-spoke crank levers / capstan handles at outer drum ends.
		cx := side * (halfSpan + 0.16)
		g.iron.addCylinder(mctpsV3(cx-0.035, y, z), mctpsV3(cx+0.035, y, z), drumR*0.85, drumR*0.85, 10, true, true)
		handleLen := drumR * 3.4
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + 0.35
			dir := mctpsV3(0, math.Cos(ang), math.Sin(ang))
			p0 := mctpsV3(cx, y, z).add(dir.scale(drumR * 0.55))
			p1 := mctpsV3(cx, y, z).add(dir.scale(handleLen))
			g.woodTrim.addCylinder(p0, p1, 0.028, 0.022, 8, false, true)
		}
	}

	// Pull-down rope from windlass drum top to the throwing arm's iron ring.
	drumTop := mctpsV3(0, y+drumR+0.02, z)
	sag := 0.015 + 0.14*armFactor*armFactor
	g.rope.addCatenaryCable(drumTop, armRingPos, sag, 0.022, 10, 6)
}

// addThrowingArm builds the pivoted oak throwing arm with iron straps, tip cradle/cup/sling, and payload.
// Returns the world position of the pull-rope attachment ring on the underside of the arm.
func (g *mctpsGeometry) addThrowingArm(
	style string,
	pivot mctpsVec3,
	armLen, armW, armH float64,
	armFactor float64,
	lit bool,
	rng *mctpsRNG,
) mctpsVec3 {
	// Elevation angle from -Z upward toward +Y: 22 deg (cocked) .. 82 deg (fired).
	theta := (22.0 + 60.0*armFactor) * math.Pi / 180.0
	dir := mctpsV3(0, math.Sin(theta), -math.Cos(theta)).norm()
	right := mctpsV3(1, 0, 0)
	upArm := right.cross(dir).norm()

	// Butt extension slightly past the torsion pivot for counterweight stability.
	buttLen := armLen * 0.12
	totalLen := armLen + buttLen
	beamCenter := pivot.add(dir.scale((armLen - buttLen) * 0.5))

	// Main tapered oak throwing spar (two sections for subtle taper).
	midSplit := armLen * 0.52
	lowerCenter := pivot.add(dir.scale((midSplit - buttLen) * 0.5))
	g.woodFrame.addOrientedBox(lowerCenter, right, upArm, dir, armW, armH, midSplit+buttLen)

	upperLen := armLen - midSplit
	upperCenter := pivot.add(dir.scale(midSplit + upperLen*0.5))
	g.woodFrame.addOrientedBox(upperCenter, right, upArm, dir, armW*0.86, armH*0.86, upperLen)

	// Forged iron reinforcing straps wrapped along the arm.
	for _, frac := range []float64{0.18, 0.42, 0.66, 0.84} {
		sc := pivot.add(dir.scale(armLen * frac))
		wScale := 1.0
		if frac > 0.52 {
			wScale = 0.86
		}
		g.iron.addOrientedBox(sc, right, upArm, dir, armW*wScale+0.026, armH*wScale+0.026, 0.065)
	}
	// Longitudinal iron spine strip along the upper face.
	g.iron.addOrientedBox(beamCenter.add(upArm.scale(armH*0.5+0.008)), right, upArm, dir, armW*0.42, 0.018, totalLen*0.82)

	// Underside pull-rope iron ring.
	ringPos := pivot.add(dir.scale(armLen * 0.68)).sub(upArm.scale(armH*0.5 + 0.045))
	g.iron.addTorusArc(ringPos, right, 0.048, 0.014, 0, 2.0*math.Pi, 12, 6)

	tip := pivot.add(dir.scale(armLen))

	switch style {
	case "onager":
		// Roman legionary iron release hook + leather-and-rope sling pouch holding a carved limestone boulder.
		hookBase := tip.add(dir.scale(0.04))
		g.iron.addCylinder(tip.sub(dir.scale(0.06)), hookBase.add(upArm.scale(0.14)), 0.026, 0.016, 8, true, true)
		// Twin sling ropes draping down from tip to leather pouch.
		pouchCenter := tip.sub(upArm.scale(0.26)).add(dir.scale(0.14))
		for _, sx := range []float64{-1, 1} {
			a0 := tip.add(right.scale(sx * armW * 0.45))
			a1 := pouchCenter.add(right.scale(sx * 0.16))
			g.rope.addCatenaryCable(a0, a1, 0.04, 0.016, 6, 5)
		}
		// Leather sling cradle wrap.
		g.leather.addOrientedBox(pouchCenter.sub(upArm.scale(0.12)), right, upArm, dir, 0.34, 0.045, 0.30)
		g.leather.addOrientedBox(pouchCenter.add(right.scale(0.17)), right, upArm, dir, 0.04, 0.20, 0.28)
		g.leather.addOrientedBox(pouchCenter.sub(right.scale(0.17)), right, upArm, dir, 0.04, 0.20, 0.28)
		// Carved stone boulder seated inside the leather sling pouch.
		g.stone.addFacetedBoulder(pouchCenter.add(upArm.scale(0.04)), 0.19, rng)

	case "mangonel":
		// Large hollowed wooden & iron-banded spoon-cup loaded with a heavy carved siege boulder.
		cupLen := armLen * 0.24
		cupW := armW * 3.1
		cupD := armH * 2.15
		wallT := 0.048
		cupCenter := tip.add(dir.scale(cupLen * 0.36)).add(upArm.scale(cupD * 0.28))

		// Cup floor.
		g.woodTrim.addOrientedBox(cupCenter.sub(upArm.scale(cupD*0.5-wallT*0.5)), right, upArm, dir, cupW, wallT, cupLen)
		// Cup side walls (hollowed interior).
		for _, sx := range []float64{-1, 1} {
			g.woodTrim.addOrientedBox(cupCenter.add(right.scale(sx*(cupW*0.5-wallT*0.5))), right, upArm, dir, wallT, cupD, cupLen)
		}
		// Cup back & front lips.
		g.woodTrim.addOrientedBox(cupCenter.add(dir.scale(cupLen*0.5-wallT*0.5)), right, upArm, dir, cupW, cupD, wallT)
		g.woodTrim.addOrientedBox(cupCenter.sub(dir.scale(cupLen*0.5-wallT*0.5)), right, upArm, dir, cupW, cupD*0.72, wallT)
		// Forged iron rim band wrapping the spoon-cup.
		g.iron.addOrientedBox(cupCenter.add(upArm.scale(cupD*0.5-0.02)).add(dir.scale(cupLen*0.5+0.008)), right, upArm, dir, cupW+0.03, 0.048, 0.022)
		for _, sx := range []float64{-1, 1} {
			g.iron.addOrientedBox(cupCenter.add(upArm.scale(cupD*0.5-0.02)).add(right.scale(sx*(cupW*0.5+0.008))), right, upArm, dir, 0.022, 0.048, cupLen+0.03)
		}
		// Heavy faceted siege boulder seated inside the cup.
		boulderR := math.Min(cupW, cupLen) * 0.42
		g.stone.addFacetedBoulder(cupCenter.add(upArm.scale(boulderR*0.28)), boulderR, rng)

	case "firepot":
		// Iron-caged incendiary cradle holding a terracotta fire-pot with glowing pitch/ember core.
		cradleW := armW * 2.85
		cradleLen := armLen * 0.22
		cradleCenter := tip.add(dir.scale(cradleLen * 0.34)).add(upArm.scale(armH * 0.95))

		// Iron base plate and curved iron retaining ribs.
		g.iron.addOrientedBox(cradleCenter.sub(upArm.scale(0.14)), right, upArm, dir, cradleW, 0.036, cradleLen)
		g.iron.addTorusArc(cradleCenter.add(upArm.scale(0.05)), upArm, cradleW*0.48, 0.022, 0, 2.0*math.Pi, 16, 6)
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			rad := right.scale(math.Cos(ang)).add(dir.scale(math.Sin(ang)))
			p0 := cradleCenter.sub(upArm.scale(0.14)).add(rad.scale(cradleW * 0.34))
			p1 := cradleCenter.add(upArm.scale(0.12)).add(rad.scale(cradleW * 0.48))
			g.iron.addBeam(p0, p1, 0.032, 0.024)
		}

		// Terracotta incendiary fire-pot amphora.
		potR := cradleW * 0.40
		potBase := cradleCenter.sub(upArm.scale(0.12))
		potProfile := [][2]float64{
			{0.00, potR * 0.46},
			{potR * 0.35, potR * 0.88},
			{potR * 0.85, potR * 1.02},
			{potR * 1.35, potR * 0.78},
			{potR * 1.68, potR * 0.44},
			{potR * 1.92, potR * 0.56},
		}
		g.clay.addLathe(potBase, upArm, potProfile, 14, true, false)
		// Twin clay amphora handles.
		for _, sx := range []float64{-1, 1} {
			hCenter := potBase.add(upArm.scale(potR * 1.28)).add(right.scale(sx * potR * 0.78))
			g.clay.addTorusArc(hCenter, dir, potR*0.26, 0.022, 0, 2.0*math.Pi, 10, 5)
		}
		// Glowing pitch/ember core & flame plume inside the pot mouth.
		mouthPos := potBase.add(upArm.scale(potR * 1.88))
		g.emberGlow.addSphere(mouthPos, potR*0.42, 6, 10)
		if lit {
			g.emberGlow.addCylinder(mouthPos, mouthPos.add(upArm.scale(potR*0.82)), potR*0.34, 0.02, 8, false, true)
		}
	}

	return ringPos
}

// addHangingBrazier adds a wrought-iron jib arm and hanging fire-brazier with glowing coals.
func (g *mctpsGeometry) addHangingBrazier(mount mctpsVec3, outDir mctpsVec3, lit bool) {
	out := outDir.norm()
	armTip := mount.add(out.scale(0.36)).add(mctpsV3(0, 0.14, 0))
	g.iron.addBeam(mount, armTip, 0.036, 0.036)
	g.iron.addBeam(mount.sub(mctpsV3(0, 0.22, 0)), mctpsLerp3(mount, armTip, 0.65), 0.028, 0.028)

	// Hanging chain links.
	basketTop := armTip.sub(mctpsV3(0, 0.28, 0))
	g.iron.addCylinder(armTip, basketTop, 0.012, 0.012, 6, true, true)

	// Iron fire-basket cage.
	bR := 0.16
	bH := 0.24
	bBottom := basketTop.sub(mctpsV3(0, bH, 0))
	g.iron.addTorusArc(basketTop, mctpsV3(0, 1, 0), bR, 0.015, 0, 2.0*math.Pi, 12, 6)
	g.iron.addCylinder(bBottom, bBottom.add(mctpsV3(0, 0.028, 0)), bR*0.62, bR*0.68, 10, true, true)
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		p0 := bBottom.add(mctpsV3(math.Cos(ang)*bR*0.65, 0.02, math.Sin(ang)*bR*0.65))
		p1 := basketTop.add(mctpsV3(math.Cos(ang)*bR, 0, math.Sin(ang)*bR))
		g.iron.addCylinder(p0, p1, 0.012, 0.012, 6, false, false)
	}
	// Coals / glowing embers inside the brazier.
	coalCenter := bBottom.add(mctpsV3(0, bH*0.48, 0))
	g.emberGlow.addSphere(coalCenter, bR*0.72, 6, 8)
	if lit {
		g.emberGlow.addCylinder(coalCenter.add(mctpsV3(0, 0.04, 0)), basketTop.add(mctpsV3(0, 0.14, 0)), bR*0.48, 0.015, 7, false, true)
	}
}

// addPitchBarrel adds a coopered wooden pitch barrel with iron hoops strapped to the deck.
func (g *mctpsGeometry) addPitchBarrel(baseCenter mctpsVec3, radius, height float64) {
	prof := [][2]float64{
		{0.00, radius * 0.82},
		{height * 0.22, radius * 0.96},
		{height * 0.50, radius * 1.00},
		{height * 0.78, radius * 0.96},
		{height, radius * 0.82},
	}
	g.woodTrim.addLathe(baseCenter, mctpsV3(0, 1, 0), prof, 14, true, true)
	// Four iron barrel hoops.
	for _, f := range []float64{0.14, 0.36, 0.64, 0.86} {
		r := radius * (1.0 - 0.16*math.Abs(f-0.5)*2.0)
		y := baseCenter.y + height*f
		g.iron.addTorusArc(mctpsV3(baseCenter.x, y, baseCenter.z), mctpsV3(0, 1, 0), r+0.008, 0.013, 0, 2.0*math.Pi, 14, 5)
	}
	// Tap spigot on the front.
	g.iron.addCylinder(
		baseCenter.add(mctpsV3(0, height*0.26, radius*0.92)),
		baseCenter.add(mctpsV3(0, height*0.26, radius*1.22)),
		0.022, 0.016, 6, false, true,
	)
}

func mctpsBuildCatapult(g *mctpsGeometry, style string, w, d, h, armFactor float64, lit bool, rng *mctpsRNG) {
	// Proportions derived from w, d, h.
	wheelR := math.Min(h*0.20, d*0.13)
	if style == "onager" {
		wheelR = math.Min(h*0.18, d*0.12)
	}
	wheelT := wheelR * 0.34
	axleY := wheelR
	railH := math.Max(0.14, h*0.085)
	railW := math.Max(0.13, w*0.075)
	deckY := axleY + railH*0.75

	// Inner chassis rail center X (wheels sit outside the rails).
	railHalfX := w*0.5 - wheelT*0.95 - railW*0.5
	if railHalfX < railW*1.6 {
		railHalfX = railW * 1.6
	}
	railSpan := railHalfX * 2.0
	halfD := d * 0.5

	// 1. Heavy mortise-and-tenon oak chassis frame (side rails + crossbeams + tenon pegs).
	for _, side := range []float64{-1, 1} {
		rx := side * railHalfX
		g.woodFrame.addBox(rx, deckY, 0, railW, railH, d)
		// Mangonel gets double-stacked upper rail reinforcement.
		if style == "mangonel" {
			g.woodFrame.addBox(rx, deckY+railH*0.82, 0, railW*0.92, railH*0.64, d*0.86)
		}
		// Firepot gets riveted dark iron armor side plates along the rails.
		if style == "firepot" {
			g.iron.addBox(rx+side*(railW*0.5+0.016), deckY, 0, 0.028, railH*0.88, d*0.92)
			for i := 0; i < 6; i++ {
				rz := -halfD*0.82 + d*0.82*float64(i)/5.0
				g.iron.addSphere(mctpsV3(rx+side*(railW*0.5+0.032), deckY, rz), 0.018, 4, 6)
			}
		}
	}

	// Transverse mortise-and-tenon crossbeams with protruding tenon ends.
	crossZs := []float64{-halfD * 0.82, -halfD * 0.28, halfD * 0.28, halfD * 0.82}
	for _, cz := range crossZs {
		g.woodFrame.addBox(0, deckY, cz, railSpan+railW*1.55, railH*0.78, railW*0.95)
		// Wedged wooden tenon pins on outer rail faces.
		for _, side := range []float64{-1, 1} {
			g.woodTrim.addBox(side*(railHalfX+railW*0.68), deckY, cz, 0.035, railH*1.05, 0.035)
		}
	}

	// Deck planking across the rear and center bay.
	plankCount := 7
	plankStartZ := -halfD * 0.78
	plankEndZ := halfD * 0.14
	plankStep := (plankEndZ - plankStartZ) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := plankStartZ + (float64(i)+0.5)*plankStep
		jitter := rng.rangeF(-0.004, 0.004)
		g.woodTrim.addBox(0, deckY+railH*0.42+jitter, pz, railSpan-railW*0.9, 0.042, plankStep*0.86)
	}

	// Corner brackets (bronze on Roman onager, forged iron on mangonel/firepot).
	useBronze := style == "onager"
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			corner := mctpsV3(sx*(railHalfX+railW*0.5), deckY, sz*halfD)
			g.addCornerBracket(corner, sx, sz, railW*2.2, railH*0.92, 0.024, useBronze)
		}
	}

	// 2. Two heavy axles and four iron-rimmed siege wheels grounded at Y=0.
	axleZs := []float64{-halfD * 0.64, halfD * 0.64}
	wheelCenterX := railHalfX + railW*0.5 + wheelT*0.68
	spokes := 8
	solidCore := style == "onager"
	spiked := style == "firepot"
	for _, az := range axleZs {
		// Square timber axle beam with cylindrical wheel spindles.
		g.woodFrame.addBox(0, axleY, az, railSpan+railW*0.8, railH*0.66, railW*0.86)
		g.woodTrim.addCylinder(mctpsV3(-wheelCenterX-wheelT*0.7, axleY, az), mctpsV3(wheelCenterX+wheelT*0.7, axleY, az), wheelR*0.12, wheelR*0.12, 10, true, true)
		// Iron axle strap U-bolts securing axle to chassis rails.
		for _, side := range []float64{-1, 1} {
			g.iron.addBox(side*railHalfX, (axleY+deckY)*0.5, az, railW*1.16, deckY-axleY+railH*0.55, 0.055)
		}
		// Left and right wheels.
		for _, side := range []float64{-1, 1} {
			g.addWheel(mctpsV3(side*wheelCenterX, axleY, az), wheelR, wheelT, spokes, solidCore, useBronze, spiked)
		}
	}

	// 3. Braced A-frame upright crossbar with leather-wrapped impact cushion.
	pivotY := deckY + railH*0.52
	if style == "mangonel" {
		pivotY = deckY + railH*1.15
	}
	pivotZ := halfD * 0.14
	frameTopY := h
	crossbarY := frameTopY - railH*0.72
	// Position crossbar just forward of the arm's 82-deg stop line so arm=1.0 kisses the cushion cleanly.
	armStopRad := 82.0 * math.Pi / 180.0
	armAtCrossZ := pivotZ - (crossbarY-pivotY)/math.Tan(armStopRad)
	crossbarZ := armAtCrossZ + railW*1.35

	uprightW := railW * 0.92
	for _, side := range []float64{-1, 1} {
		rx := side * railHalfX
		// Main vertical/slightly-raked upright post.
		pBot := mctpsV3(rx, deckY+railH*0.3, crossbarZ+0.04)
		pTop := mctpsV3(rx, frameTopY, crossbarZ)
		g.woodFrame.addBeam(pBot, pTop, uprightW, uprightW)

		// Front and rear A-frame diagonal timber braces.
		g.woodFrame.addBeam(mctpsV3(rx, deckY+railH*0.3, halfD*0.84), mctpsV3(rx, frameTopY-railH*0.5, crossbarZ+0.04), uprightW*0.86, uprightW*0.86)
		g.woodFrame.addBeam(mctpsV3(rx, deckY+railH*0.3, -halfD*0.38), mctpsV3(rx, frameTopY-railH*0.7, crossbarZ-0.04), uprightW*0.86, uprightW*0.86)

		// Iron gusset straps at the top upright junction.
		g.iron.addBox(rx, crossbarY, crossbarZ, uprightW*1.18, railH*1.25, uprightW*1.18)
	}

	// Heavy horizontal impact crossbar beam spanning the uprights.
	g.woodFrame.addBox(0, crossbarY, crossbarZ, railSpan+railW*1.4, railH*1.05, railW*1.05)

	// Leather-wrapped impact cushion pad mounted on the rear (-Z) face of the crossbar.
	cushionW := railSpan * 0.56
	cushionR := railH * 0.62
	cushionZ := crossbarZ - railW*0.52 - cushionR*0.55
	g.leather.addCylinder(
		mctpsV3(-cushionW*0.5, crossbarY, cushionZ),
		mctpsV3(cushionW*0.5, crossbarY, cushionZ),
		cushionR, cushionR, 12, true, true,
	)
	// Leather binding straps wrapping the cushion to the crossbar.
	for _, fx := range []float64{-0.36, 0.0, 0.36} {
		g.leather.addBox(cushionW*fx, crossbarY, crossbarZ-railW*0.18, 0.048, railH*1.22, railW*1.55)
	}

	// 4. Wound torsion rope skein drum spanning between the side rails.
	skeinR := math.Max(0.11, railH*0.72)
	g.addTorsionSkein(pivotY, pivotZ, railSpan, skeinR, useBronze)

	// 5. Long iron-strapped throwing arm pivoted by -arm.
	armLen := math.Max(d*0.64, (frameTopY-pivotY)*1.18)
	armW := railW * 0.84
	armH := railH * 0.78
	ringPos := g.addThrowingArm(style, mctpsV3(0, pivotY, pivotZ), armLen, armW, armH, armFactor, lit, rng)

	// 6. Rear ratchet windlass drum with crank levers & pull rope.
	windlassY := deckY + railH*0.95
	windlassZ := -halfD * 0.72
	drumR := math.Max(0.095, railH*0.64)
	g.addWindlass(windlassY, windlassZ, railSpan, drumR, ringPos, armFactor)

	// 7. Distinct per-style siege details.
	switch style {
	case "onager":
		// Roman legionary bronze front insignia plaque & boss studs on the crossbar.
		g.bronze.addBox(0, crossbarY, crossbarZ+railW*0.56, railSpan*0.42, railH*0.76, 0.026)
		for _, sx := range []float64{-1, 1} {
			g.bronze.addSphere(mctpsV3(sx*railSpan*0.16, crossbarY, crossbarZ+railW*0.60), 0.032, 6, 8)
		}
		// Compact front bronze ramming bumper caps on rail noses.
		for _, side := range []float64{-1, 1} {
			g.bronze.addBox(side*railHalfX, deckY, halfD+0.03, railW*1.08, railH*0.92, 0.055)
		}
		// Optional corner fire-brazier when -lit is enabled.
		if lit {
			g.addHangingBrazier(mctpsV3(railHalfX+railW*0.5, frameTopY*0.76, crossbarZ), mctpsV3(1, 0, 0.2), true)
		}

	case "mangonel":
		// Angled medieval timber + iron side shields (mantlets) protecting the siege crew.
		shieldH := (frameTopY - deckY) * 0.62
		shieldD := d * 0.44
		for _, side := range []float64{-1, 1} {
			sx := side * (railHalfX + railW*0.62)
			sy := deckY + railH*0.8 + shieldH*0.46
			sz := halfD * 0.16
			g.woodTrim.addBox(sx, sy, sz, 0.055, shieldH, shieldD)
			// Horizontal iron shield straps.
			for _, fy := range []float64{-0.32, 0.32} {
				g.iron.addBox(sx+side*0.032, sy+shieldH*fy, sz, 0.022, 0.058, shieldD*0.96)
			}
		}
		// Spare siege boulder rack on the rear deck.
		rackZ := -halfD * 0.36
		g.woodFrame.addBox(0, deckY+railH*0.58, rackZ, railSpan*0.52, 0.08, 0.38)
		g.stone.addFacetedBoulder(mctpsV3(-0.18, deckY+railH*0.62+0.15, rackZ), 0.16, rng)
		g.stone.addFacetedBoulder(mctpsV3(0.18, deckY+railH*0.62+0.15, rackZ), 0.15, rng)
		// Optional hanging brazier on right upright when -lit is enabled.
		if lit {
			g.addHangingBrazier(mctpsV3(railHalfX+railW*0.5, frameTopY*0.78, crossbarZ), mctpsV3(1, 0, 0.25), true)
		}

	case "firepot":
		// Armored front iron glacis shield sloped at the front of the chassis.
		glacisCenter := mctpsV3(0, deckY+railH*1.45, halfD*0.76)
		glacisUp := mctpsV3(0, 0.88, -0.47).norm()
		glacisFwd := mctpsV3(0, 0.47, 0.88).norm()
		g.iron.addOrientedBox(glacisCenter, mctpsV3(1, 0, 0), glacisUp, glacisFwd, railSpan+railW*1.1, railH*3.2, 0.045)

		// Coopered pitch barrel strapped to the rear-left deck.
		barrelBase := mctpsV3(-railHalfX*0.42, deckY+railH*0.44, -halfD*0.32)
		g.addPitchBarrel(barrelBase, math.Min(railSpan*0.18, 0.24), 0.56)

		// Hanging iron fire-brazier suspended from the right A-frame upright.
		g.addHangingBrazier(mctpsV3(railHalfX+railW*0.5, frameTopY*0.78, crossbarZ), mctpsV3(1, 0, 0.25), lit)

		// Spare clay fire-pot resting on the rear-right deck.
		spareBase := mctpsV3(railHalfX*0.42, deckY+railH*0.44, -halfD*0.32)
		spareProf := [][2]float64{
			{0.00, 0.09},
			{0.10, 0.16},
			{0.22, 0.17},
			{0.34, 0.11},
			{0.40, 0.13},
		}
		g.clay.addLathe(spareBase, mctpsV3(0, 1, 0), spareProf, 12, true, true)
	}
}

func mctpsWoodFrameMaterial(style string) scenemodel.Material {
	switch style {
	case "mangonel":
		return scenemodel.Material{
			Name:      "catapult_wood_frame",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.15, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.0,
		}
	case "firepot":
		// Dark charred siege oak.
		return scenemodel.Material{
			Name:      "catapult_wood_frame",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.12, Z: 0.10, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.0,
		}
	default: // Roman seasoned oak.
		return scenemodel.Material{
			Name:      "catapult_wood_frame",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.29, Z: 0.18, W: 1.0},
			Roughness: 0.80,
			Metallic:  0.0,
		}
	}
}

func mctpsEmberMaterial(lit bool) scenemodel.Material {
	if lit {
		return scenemodel.Material{
			Name:      "catapult_ember_glow",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.46, Z: 0.10, W: 1.0},
			Emissive:  math3d.Vec3{X: 3.2, Y: 1.35, Z: 0.24},
			Roughness: 0.30,
			Metallic:  0.0,
		}
	}
	return scenemodel.Material{
		Name:      "catapult_ember_ash",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.13, W: 1.0},
		Roughness: 0.94,
		Metallic:  0.0,
	}
}

func mctpsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mctpsBuildScene(opts mctpsOptions) (*scenemodel.Built, mctpsReport, error) {
	spec, ok := mctpsStyleSpecFor(opts.Style)
	if !ok {
		return nil, mctpsReport{}, fmt.Errorf("gen mesh catapult: unknown style %q", opts.Style)
	}
	w := opts.Width
	if w <= 0 {
		w = spec.defaultWidth
	}
	d := opts.Depth
	if d <= 0 {
		d = spec.defaultDepth
	}
	h := opts.Height
	if h <= 0 {
		h = spec.defaultHeight
	}

	rng := mctpsNewRNG(opts.Seed)
	var geom mctpsGeometry
	mctpsBuildCatapult(&geom, opts.Style, w, d, h, opts.Arm, opts.Lit, rng)

	allSubmeshes := []*mctpsSubmesh{
		&geom.woodFrame,
		&geom.woodTrim,
		&geom.iron,
		&geom.bronze,
		&geom.rope,
		&geom.leather,
		&geom.stone,
		&geom.clay,
		&geom.emberGlow,
	}

	// Ground strictly on Y=0.
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	for _, sm := range allSubmeshes {
		for i := range sm.positions {
			sm.positions[i].Y = float32(float64(sm.positions[i].Y) - minY)
		}
	}

	type mctpsSlot struct {
		mesh *mctpsSubmesh
		mat  scenemodel.Material
	}

	emberMat := mctpsEmberMaterial(opts.Lit)
	slots := []mctpsSlot{
		{
			mesh: &geom.woodFrame,
			mat:  mctpsWoodFrameMaterial(opts.Style),
		},
		{
			mesh: &geom.woodTrim,
			mat: scenemodel.Material{
				Name:      "catapult_wood_trim",
				BaseColor: math3d.Vec4{X: 0.50, Y: 0.37, Z: 0.24, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		{
			mesh: &geom.iron,
			mat: scenemodel.Material{
				Name:      "catapult_forged_iron",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.84,
			},
		},
		{
			mesh: &geom.bronze,
			mat: scenemodel.Material{
				Name:      "catapult_legion_bronze",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.54, Z: 0.26, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.86,
			},
		},
		{
			mesh: &geom.rope,
			mat: scenemodel.Material{
				Name:      "catapult_torsion_rope",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.55, Z: 0.36, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			mesh: &geom.leather,
			mat: scenemodel.Material{
				Name:      "catapult_oiled_leather",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.10, W: 1.0},
				Roughness: 0.66,
				Metallic:  0.02,
			},
		},
		{
			mesh: &geom.stone,
			mat: scenemodel.Material{
				Name:      "catapult_siege_stone",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.54, Z: 0.50, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			mesh: &geom.clay,
			mat: scenemodel.Material{
				Name:      "catapult_firepot_clay",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.26, Z: 0.16, W: 1.0},
				Roughness: 0.64,
				Metallic:  0.0,
			},
		},
		{
			mesh: &geom.emberGlow,
			mat:  emberMat,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("catapult_siege")
	if err := root.AddChild(node); err != nil {
		return nil, mctpsReport{}, fmt.Errorf("gen mesh catapult: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"catapult_siege": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "catapult_siege",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mctpsReport{
		Style:       opts.Style,
		Width:       w,
		Depth:       d,
		Height:      h,
		Arm:         opts.Arm,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mctpsCleanVec3(bMin),
		BoundsMax:   mctpsCleanVec3(bMax),
	}
	return built, rep, nil
}
