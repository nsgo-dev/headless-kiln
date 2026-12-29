package meshho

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
	mhwgStyleHayWagon  = "haywagon"
	mhwgStyleBuckboard = "buckboard"
	mhwgStyleCarriage  = "carriage"

	mhwgDefaultStyle = mhwgStyleHayWagon
	mhwgDefaultSeed  = int64(1)
)

var MeshhorsewagonCommand = &clikit.Command{
	Name:    "meshhorsewagon",
	Summary: "Generate procedural medieval farm hay wagon, frontier buckboard cargo wagon, and royal enclosed town carriage GLBs",
	Define:  mhwgDefine,
}

type mhwgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Spokes int
	Steer  float64
	Cargo  bool
	Lit    bool
	Seed   int64
}

type mhwgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Spokes    int        `json:"spokes"`
	Steer     float64    `json:"steer"`
	Cargo     bool       `json:"cargo"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhwgResult struct {
	clikit.Result
	mhwgReport
}

func mhwgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		spokes  int
		steer   float64
		cargo   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhwgDefaultStyle, "wagon `style`: haywagon, buckboard, or carriage; kiln gen mesh wagon makes covered wagons and caravans; kiln gen mesh carriage is the full version of carriage")
	fs.Float64Var(&width, "width", 0, "wagon body `width` in meters (0 uses style default, otherwise 0.8..3.2)")
	fs.Float64Var(&depth, "depth", 0, "wagon body `depth` in meters (0 uses style default, otherwise 1.5..6.0)")
	fs.Float64Var(&height, "height", 0, "overall wagon `height` in meters (0 uses style default, otherwise 1.0..4.0)")
	fs.IntVar(&spokes, "spokes", 0, "spokes per `wheel` (0 uses style default, otherwise 6..20)")
	fs.Float64Var(&steer, "steer", 0, "front axle steering `angle` in degrees (-35..35)")
	fs.BoolVar(&cargo, "cargo", true, "include style-specific cargo, crates, hay bales, luggage, and lamps")
	fs.BoolVar(&lit, "lit", true, "enable warm emissive glow on hanging lanterns and brass coach lamps")
	fs.Int64Var(&seed, "seed", mhwgDefaultSeed, "deterministic PRNG `seed` for cargo and spoke variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh horsewagon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh horsewagon needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mhwgValidStyle(styleNorm) {
			return clikit.Usagef("-style must be haywagon, buckboard, or carriage, got %q", style)
		}

		if !mhwgIsFinite(width) || (width != 0 && (width < 0.8 || width > 3.2)) {
			return clikit.Usagef("-width must be 0 or finite in [0.8, 3.2], got %v", width)
		}
		if !mhwgIsFinite(depth) || (depth != 0 && (depth < 1.5 || depth > 6.0)) {
			return clikit.Usagef("-depth must be 0 or finite in [1.5, 6.0], got %v", depth)
		}
		if !mhwgIsFinite(height) || (height != 0 && (height < 1.0 || height > 4.0)) {
			return clikit.Usagef("-height must be 0 or finite in [1.0, 4.0], got %v", height)
		}
		if spokes != 0 && (spokes < 6 || spokes > 20) {
			return clikit.Usagef("-spokes must be 0 or in [6, 20], got %d", spokes)
		}
		if !mhwgIsFinite(steer) || steer < -35 || steer > 35 {
			return clikit.Usagef("-steer must be finite in [-35, 35], got %v", steer)
		}

		opts := mhwgOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Spokes: spokes,
			Steer:  steer,
			Cargo:  cargo,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhwgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhwgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhorsewagon"},
			mhwgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, spokes=%d, steer=%.1f, cargo=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Spokes, rep.Steer,
				rep.Cargo, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhwgValidStyle(s string) bool {
	switch s {
	case mhwgStyleHayWagon, mhwgStyleBuckboard, mhwgStyleCarriage:
		return true
	default:
		return false
	}
}

type mhwgStyleDefaults struct {
	width  float64
	depth  float64
	height float64
	spokes int
}

func mhwgDefaultsForStyle(style string) mhwgStyleDefaults {
	switch style {
	case mhwgStyleBuckboard:
		return mhwgStyleDefaults{width: 1.48, depth: 3.10, height: 1.68, spokes: 14}
	case mhwgStyleCarriage:
		return mhwgStyleDefaults{width: 1.72, depth: 3.70, height: 2.38, spokes: 16}
	default:
		return mhwgStyleDefaults{width: 1.65, depth: 3.60, height: 2.05, spokes: 12}
	}
}

type mhwgVec3 struct {
	x, y, z float64
}

func mhwgV3(x, y, z float64) mhwgVec3 {
	return mhwgVec3{x: x, y: y, z: z}
}

func (v mhwgVec3) add(o mhwgVec3) mhwgVec3 {
	return mhwgVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mhwgVec3) sub(o mhwgVec3) mhwgVec3 {
	return mhwgVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mhwgVec3) mul(s float64) mhwgVec3 {
	return mhwgVec3{v.x * s, v.y * s, v.z * s}
}

func (v mhwgVec3) dot(o mhwgVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mhwgVec3) cross(o mhwgVec3) mhwgVec3 {
	return mhwgVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mhwgVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mhwgVec3) norm() mhwgVec3 {
	l := v.len()
	if l < 1e-12 {
		return mhwgVec3{0, 1, 0}
	}
	return mhwgVec3{v.x / l, v.y / l, v.z / l}
}

func mhwgRotY(p, pivot mhwgVec3, rad float64) mhwgVec3 {
	if math.Abs(rad) < 1e-12 {
		return p
	}
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	c, s := math.Cos(rad), math.Sin(rad)
	return mhwgVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

func mhwgRotEuler(p mhwgVec3, rx, ry, rz float64) mhwgVec3 {
	// Z -> X -> Y intrinsic rotation for local prop placement.
	if math.Abs(rz) > 1e-12 {
		c, s := math.Cos(rz), math.Sin(rz)
		p = mhwgVec3{p.x*c - p.y*s, p.x*s + p.y*c, p.z}
	}
	if math.Abs(rx) > 1e-12 {
		c, s := math.Cos(rx), math.Sin(rx)
		p = mhwgVec3{p.x, p.y*c - p.z*s, p.y*s + p.z*c}
	}
	if math.Abs(ry) > 1e-12 {
		c, s := math.Cos(ry), math.Sin(ry)
		p = mhwgVec3{p.x*c + p.z*s, p.y, -p.x*s + p.z*c}
	}
	return p
}

func mhwgBasis(dir mhwgVec3) (mhwgVec3, mhwgVec3, mhwgVec3) {
	d := dir.norm()
	up := mhwgV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.95 {
		up = mhwgV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v, d
}

type mhwgRNG struct {
	state uint64
}

func mhwgNewRNG(seed int64) *mhwgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mhwgRNG{state: s}
}

func (r *mhwgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhwgRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mhwgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mhwgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhwgSubmesh) addVertex(p, n mhwgVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhwgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhwgSubmesh) addQuad(p0, p1, p2, p3 mhwgVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mhwgSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(mhwgV3(cx, cy, cz), mhwgV3(sx, sy, sz), 0, 0, 0)
}

func (m *mhwgSubmesh) addOrientedBox(center, size mhwgVec3, rx, ry, rz float64) {
	if size.x <= 0 || size.y <= 0 || size.z <= 0 {
		return
	}
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mhwgVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = mhwgRotEuler(corners[i], rx, ry, rz).add(center)
	}
	// +Z front
	m.addQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, size.x, size.y)
	// -Z back
	m.addQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, size.x, size.y)
	// +X right
	m.addQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, size.z, size.y)
	// -X left
	m.addQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, size.z, size.y)
	// +Y top
	m.addQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, size.x, size.z)
	// -Y bottom
	m.addQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, size.x, size.z)
}

func (m *mhwgSubmesh) addTaperedBeam(p0, p1 mhwgVec3, w0, h0, w1, h1 float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	u, v, _ := mhwgBasis(axis)
	hw0, hh0 := w0*0.5, h0*0.5
	hw1, hh1 := w1*0.5, h1*0.5

	a0 := p0.add(u.mul(-hw0)).add(v.mul(-hh0))
	a1 := p0.add(u.mul(hw0)).add(v.mul(-hh0))
	a2 := p0.add(u.mul(hw0)).add(v.mul(hh0))
	a3 := p0.add(u.mul(-hw0)).add(v.mul(hh0))

	b0 := p1.add(u.mul(-hw1)).add(v.mul(-hh1))
	b1 := p1.add(u.mul(hw1)).add(v.mul(-hh1))
	b2 := p1.add(u.mul(hw1)).add(v.mul(hh1))
	b3 := p1.add(u.mul(-hw1)).add(v.mul(hh1))

	m.addQuad(a0, a1, b1, b0, 0, 0, w0, length)
	m.addQuad(a1, a2, b2, b1, 0, 0, h0, length)
	m.addQuad(a2, a3, b3, b2, 0, 0, w0, length)
	m.addQuad(a3, a0, b0, b3, 0, 0, h0, length)
	m.addQuad(a0, a3, a2, a1, 0, 0, w0, h0)
	m.addQuad(b0, b1, b2, b3, 0, 0, w1, h1)
}

func (m *mhwgSubmesh) addBeam(p0, p1 mhwgVec3, w, h float64) {
	m.addTaperedBeam(p0, p1, w, h, w, h)
}

func (m *mhwgSubmesh) addCylinder(p0, p1 mhwgVec3, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, d := mhwgBasis(axis)
	ring0 := make([]mhwgVec3, segs)
	ring1 := make([]mhwgVec3, segs)
	radDir := make([]mhwgVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := u.mul(ca).add(v.mul(sa))
		radDir[i] = rd
		ring0[i] = p0.add(rd.mul(r0))
		ring1[i] = p1.add(rd.mul(r1))
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0 := radDir[i].add(d.mul(slope)).norm()
		n1 := radDir[j].add(d.mul(slope)).norm()

		if r0 > 1e-6 && r1 > 1e-6 {
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(ring1[j], n1, u1, length)
			v3 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
			m.addTri(v0, v2, v3)
		} else if r1 <= 1e-6 {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(p1, nMid, (u0+u1)*0.5, length)
			m.addTri(v0, v1, v2)
		} else {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(p0, nMid, (u0+u1)*0.5, 0)
			v1 := m.addVertex(ring1[j], n1, u1, length)
			v2 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
		}
	}

	if r0 > 1e-6 {
		negD := d.mul(-1)
		cIdx := m.addVertex(p0, negD, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring0[i], negD, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}
	if r1 > 1e-6 {
		cIdx := m.addVertex(p1, d, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring1[i], d, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

// addRingBand builds a rectangular cross-section ring (wheel felloe, iron tire, turntable ring)
// centered at center with axle axisNorm, inner radius rIn, outer radius rOut, and axial width width.
func (m *mhwgSubmesh) addRingBand(center, axisNorm mhwgVec3, rIn, rOut, width float64, segs int) {
	if segs < 8 || rOut <= rIn || width <= 0 {
		return
	}
	u, v, d := mhwgBasis(axisNorm)
	hw := width * 0.5

	inA := make([]mhwgVec3, segs)
	inB := make([]mhwgVec3, segs)
	outA := make([]mhwgVec3, segs)
	outB := make([]mhwgVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		rd := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		inA[i] = center.add(rd.mul(rIn)).add(d.mul(-hw))
		inB[i] = center.add(rd.mul(rIn)).add(d.mul(hw))
		outA[i] = center.add(rd.mul(rOut)).add(d.mul(-hw))
		outB[i] = center.add(rd.mul(rOut)).add(d.mul(hw))
	}

	circumOut := 2.0 * math.Pi * rOut
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		t0 := float64(i) / float64(segs) * circumOut
		t1 := float64(i+1) / float64(segs) * circumOut
		// Outer rim
		m.addQuad(outA[i], outA[j], outB[j], outB[i], t0, 0, t1, width)
		// Inner rim
		m.addQuad(inB[i], inB[j], inA[j], inA[i], t0, 0, t1, width)
		// -d cheek
		m.addQuad(inA[i], inA[j], outA[j], outA[i], t0, 0, t1, rOut-rIn)
		// +d cheek
		m.addQuad(outB[i], outB[j], inB[j], inB[i], t0, 0, t1, rOut-rIn)
	}
}

// addCurvedStrip sweeps a rectangular bar (w x h) along a polyline of points.
func (m *mhwgSubmesh) addCurvedStrip(pts []mhwgVec3, w, h float64) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addBeam(pts[i], pts[i+1], w, h)
	}
}

// addCurvedRod sweeps a cylinder of radius r along a polyline of points.
func (m *mhwgSubmesh) addCurvedRod(pts []mhwgVec3, r float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], r, r, segs)
	}
}

// scaleUniformOrAniso scales all vertices by (sx, sy, sz) and transforms normals by inverse-transpose.
func (m *mhwgSubmesh) scale(sx, sy, sz float64) {
	if math.Abs(sx-1) < 1e-9 && math.Abs(sy-1) < 1e-9 && math.Abs(sz-1) < 1e-9 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range m.positions {
		p := m.positions[i]
		m.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y) * sy),
			Z: float32(float64(p.Z) * sz),
		}
		n := m.normals[i]
		nx := float64(n.X) * invX
		ny := float64(n.Y) * invY
		nz := float64(n.Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-12 {
			nx /= nl
			ny /= nl
			nz /= nl
		}
		m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

type mhwgMeshSet struct {
	oak     *mhwgSubmesh
	timber  *mhwgSubmesh
	lacquer *mhwgSubmesh
	leather *mhwgSubmesh
	iron    *mhwgSubmesh
	brass   *mhwgSubmesh
	hay     *mhwgSubmesh
	glass   *mhwgSubmesh
	glow    *mhwgSubmesh
	crate   *mhwgSubmesh
}

func mhwgNewMeshSet() *mhwgMeshSet {
	return &mhwgMeshSet{
		oak:     &mhwgSubmesh{},
		timber:  &mhwgSubmesh{},
		lacquer: &mhwgSubmesh{},
		leather: &mhwgSubmesh{},
		iron:    &mhwgSubmesh{},
		brass:   &mhwgSubmesh{},
		hay:     &mhwgSubmesh{},
		glass:   &mhwgSubmesh{},
		glow:    &mhwgSubmesh{},
		crate:   &mhwgSubmesh{},
	}
}

func (ms *mhwgMeshSet) all() []*mhwgSubmesh {
	return []*mhwgSubmesh{
		ms.oak, ms.timber, ms.lacquer, ms.leather, ms.iron,
		ms.brass, ms.hay, ms.glass, ms.glow, ms.crate,
	}
}

// mhwgAddSpokedWheel builds an authentic iron-rimmed spoked oak wheel centered at center
// with axle direction axisDir, outer tire radius outerR, tire thickness tireThick, and rim width rimW.
func mhwgAddSpokedWheel(ms *mhwgMeshSet, center, axisDir mhwgVec3, outerR, rimW float64, spokes int, phase float64, lacqueredHub bool) {
	d := axisDir.norm()
	u, v, _ := mhwgBasis(d)

	tireThick := math.Max(0.016, outerR*0.032)
	felloeThick := math.Max(0.042, outerR*0.095)
	rTireIn := outerR - tireThick
	rFelloeIn := rTireIn - felloeThick
	hubR := math.Max(0.075, outerR*0.16)
	hubHalfLen := rimW*1.35 + 0.04

	// Forged iron outer tire
	mhwgSegs := 28
	ms.iron.addRingBand(center, d, rTireIn, outerR, rimW, mhwgSegs)
	// Wooden felloe ring
	ms.oak.addRingBand(center, d, rFelloeIn, rTireIn+0.002, rimW*0.92, mhwgSegs)

	// Turned wooden hub (nave)
	hubMat := ms.oak
	if lacqueredHub {
		hubMat = ms.lacquer
	}
	hubIn := center.add(d.mul(-hubHalfLen))
	hubOut := center.add(d.mul(hubHalfLen))
	ms.timber.addCylinder(hubIn, center.add(d.mul(-hubHalfLen*0.4)), hubR*0.76, hubR, 14)
	hubMat.addCylinder(center.add(d.mul(-hubHalfLen*0.4)), center.add(d.mul(hubHalfLen*0.4)), hubR, hubR, 14)
	hubMat.addCylinder(center.add(d.mul(hubHalfLen*0.4)), hubOut, hubR, hubR*0.72, 14)

	// Iron hub bands & brass outer hub cap
	ms.iron.addCylinder(center.add(d.mul(-hubHalfLen*0.85)), center.add(d.mul(-hubHalfLen*0.62)), hubR*0.88, hubR*0.92, 14)
	ms.iron.addCylinder(center.add(d.mul(hubHalfLen*0.58)), center.add(d.mul(hubHalfLen*0.82)), hubR*0.90, hubR*0.84, 14)
	ms.brass.addCylinder(hubOut, center.add(d.mul(hubHalfLen+0.035)), hubR*0.60, hubR*0.42, 12)

	// Radial wooden spokes (slight dish outward for historical wheel authenticity)
	spokeR0 := math.Max(0.014, outerR*0.032)
	spokeR1 := math.Max(0.011, outerR*0.024)
	for i := 0; i < spokes; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/float64(spokes)
		rd := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		p0 := center.add(rd.mul(hubR * 0.78)).add(d.mul(rimW * 0.08))
		p1 := center.add(rd.mul(rFelloeIn + 0.015))
		ms.oak.addCylinder(p0, p1, spokeR0, spokeR1, 8)
	}
}

// mhwgAddSteerableFrontAxle builds a steerable front axle with fifth-wheel ring, hound braces,
// splinter bar, whippletree, twin curved draft shafts, and two spoked front wheels.
func mhwgAddSteerableFrontAxle(ms *mhwgMeshSet, kingpin mhwgVec3, trackHalf, wheelR, rimW, shaftLen float64, spokes int, steerRad, phaseL, phaseR float64, lacqueredHub bool) {
	rot := func(p mhwgVec3) mhwgVec3 {
		return mhwgRotY(p, kingpin, steerRad)
	}

	axleY := wheelR
	// Main front axle beam
	axL := rot(mhwgV3(-trackHalf+0.04, axleY, kingpin.z))
	axR := rot(mhwgV3(trackHalf-0.04, axleY, kingpin.z))
	ms.timber.addBeam(axL, axR, 0.095, 0.095)

	// Iron axle spindles
	spL := rot(mhwgV3(-trackHalf-0.12, axleY, kingpin.z))
	spR := rot(mhwgV3(trackHalf+0.12, axleY, kingpin.z))
	ms.iron.addCylinder(axL, spL, 0.032, 0.028, 10)
	ms.iron.addCylinder(axR, spR, 0.032, 0.028, 10)

	// Fifth-wheel turntable ring above front axle
	ringCenter := mhwgV3(kingpin.x, axleY+0.11, kingpin.z)
	ms.iron.addRingBand(ringCenter, mhwgV3(0, 1, 0), 0.20, 0.25, 0.032, 20)
	// Kingpin bolt
	ms.iron.addCylinder(mhwgV3(kingpin.x, axleY-0.05, kingpin.z), mhwgV3(kingpin.x, axleY+0.20, kingpin.z), 0.024, 0.024, 10)
	// Front bolster above axle
	bolL := rot(mhwgV3(-trackHalf*0.62, axleY+0.075, kingpin.z))
	bolR := rot(mhwgV3(trackHalf*0.62, axleY+0.075, kingpin.z))
	ms.timber.addBeam(bolL, bolR, 0.09, 0.07)

	// Splinter bar (crossbar ahead of front axle) & hound braces
	splinterZ := kingpin.z + wheelR*0.85 + 0.16
	splL := rot(mhwgV3(-trackHalf*0.72, axleY+0.06, splinterZ))
	splR := rot(mhwgV3(trackHalf*0.72, axleY+0.06, splinterZ))
	ms.timber.addBeam(splL, splR, 0.075, 0.065)

	// Diagonal hound braces connecting axle to splinter bar
	ms.timber.addBeam(rot(mhwgV3(-trackHalf*0.48, axleY+0.02, kingpin.z)), rot(mhwgV3(-trackHalf*0.32, axleY+0.06, splinterZ)), 0.055, 0.055)
	ms.timber.addBeam(rot(mhwgV3(trackHalf*0.48, axleY+0.02, kingpin.z)), rot(mhwgV3(trackHalf*0.32, axleY+0.06, splinterZ)), 0.055, 0.055)

	// Whippletree & iron singletree hooks
	wtL := rot(mhwgV3(-0.34, axleY+0.09, splinterZ+0.09))
	wtR := rot(mhwgV3(0.34, axleY+0.09, splinterZ+0.09))
	ms.oak.addTaperedBeam(rot(mhwgV3(0, axleY+0.09, splinterZ+0.09)), wtL, 0.055, 0.045, 0.036, 0.034)
	ms.oak.addTaperedBeam(rot(mhwgV3(0, axleY+0.09, splinterZ+0.09)), wtR, 0.055, 0.045, 0.036, 0.034)
	ms.iron.addCylinder(rot(mhwgV3(0, axleY+0.06, splinterZ)), rot(mhwgV3(0, axleY+0.09, splinterZ+0.09)), 0.016, 0.016, 8)
	ms.iron.addCylinder(wtL, rot(mhwgV3(-0.36, axleY+0.09, splinterZ+0.15)), 0.012, 0.012, 8)
	ms.iron.addCylinder(wtR, rot(mhwgV3(0.36, axleY+0.09, splinterZ+0.15)), 0.012, 0.012, 8)

	// Twin wooden draft tongue shafts extending forward (+Z)
	shaftSpacing := math.Min(0.42, trackHalf*0.56)
	for _, side := range []float64{-1, 1} {
		pts := make([]mhwgVec3, 6)
		for i := 0; i < 6; i++ {
			t := float64(i) / 5.0
			x := side * (shaftSpacing + 0.06*math.Sin(t*math.Pi) - 0.04*t)
			y := axleY + 0.06 + 0.24*math.Sin(t*math.Pi*0.72) + 0.14*t
			z := splinterZ + t*shaftLen
			pts[i] = rot(mhwgV3(x, y, z))
		}
		for i := 0; i < len(pts)-1; i++ {
			r0 := 0.030 - 0.008*float64(i)/5.0
			r1 := 0.030 - 0.008*float64(i+1)/5.0
			ms.oak.addCylinder(pts[i], pts[i+1], r0, r1, 10)
		}
		// Iron/brass tip ferrule
		tipStart := pts[len(pts)-2].add(pts[len(pts)-1].sub(pts[len(pts)-2]).mul(0.65))
		if lacqueredHub {
			ms.brass.addCylinder(tipStart, pts[len(pts)-1], 0.024, 0.022, 10)
		} else {
			ms.iron.addCylinder(tipStart, pts[len(pts)-1], 0.024, 0.022, 10)
		}
		// Shaft hinge bracket at splinter bar
		ms.iron.addBox(pts[0].x, pts[0].y, pts[0].z, 0.06, 0.08, 0.08)
	}

	// Front left & right wheels (axis rotated by steerRad)
	axisL := mhwgRotY(mhwgV3(-1, 0, 0), mhwgV3(0, 0, 0), steerRad)
	axisR := mhwgRotY(mhwgV3(1, 0, 0), mhwgV3(0, 0, 0), steerRad)
	wL := rot(mhwgV3(-trackHalf, axleY, kingpin.z))
	wR := rot(mhwgV3(trackHalf, axleY, kingpin.z))
	mhwgAddSpokedWheel(ms, wL, axisL, wheelR, rimW, spokes, phaseL, lacqueredHub)
	mhwgAddSpokedWheel(ms, wR, axisR, wheelR, rimW, spokes, phaseR, lacqueredHub)
}

// mhwgAddHangingLantern builds a detailed brass-and-iron hexagonal lantern suspended from hookPos.
func mhwgAddHangingLantern(ms *mhwgMeshSet, hookPos mhwgVec3, scale float64, lit bool) {
	topY := hookPos.y - 0.05*scale
	// Suspension ring & bail
	ms.iron.addCylinder(hookPos, mhwgV3(hookPos.x, topY, hookPos.z), 0.009*scale, 0.009*scale, 8)
	// Tiered brass chimney cap
	ms.brass.addCylinder(mhwgV3(hookPos.x, topY-0.05*scale, hookPos.z), mhwgV3(hookPos.x, topY, hookPos.z), 0.085*scale, 0.026*scale, 6)
	ms.brass.addCylinder(mhwgV3(hookPos.x, topY-0.07*scale, hookPos.z), mhwgV3(hookPos.x, topY-0.05*scale, hookPos.z), 0.10*scale, 0.085*scale, 6)

	// Glass lantern body
	bodyBotY := topY - 0.25*scale
	bodyTopY := topY - 0.07*scale
	ms.glass.addCylinder(mhwgV3(hookPos.x, bodyBotY, hookPos.z), mhwgV3(hookPos.x, bodyTopY, hookPos.z), 0.068*scale, 0.082*scale, 6)

	// 4 vertical iron cage ribs
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		pBot := mhwgV3(hookPos.x+math.Cos(ang)*0.074*scale, bodyBotY, hookPos.z+math.Sin(ang)*0.074*scale)
		pTop := mhwgV3(hookPos.x+math.Cos(ang)*0.088*scale, bodyTopY, hookPos.z+math.Sin(ang)*0.088*scale)
		ms.iron.addCylinder(pBot, pTop, 0.007*scale, 0.007*scale, 6)
	}

	// Emissive flame core inside
	flameBot := bodyBotY + 0.03*scale
	flameTop := bodyTopY - 0.03*scale
	if lit {
		ms.glow.addCylinder(mhwgV3(hookPos.x, flameBot, hookPos.z), mhwgV3(hookPos.x, flameTop, hookPos.z), 0.038*scale, 0.022*scale, 8)
	} else {
		ms.iron.addCylinder(mhwgV3(hookPos.x, flameBot, hookPos.z), mhwgV3(hookPos.x, flameBot+0.05*scale, hookPos.z), 0.024*scale, 0.018*scale, 8)
	}

	// Bottom brass reservoir & finial
	ms.brass.addCylinder(mhwgV3(hookPos.x, bodyBotY-0.04*scale, hookPos.z), mhwgV3(hookPos.x, bodyBotY, hookPos.z), 0.055*scale, 0.085*scale, 6)
	ms.brass.addCylinder(mhwgV3(hookPos.x, bodyBotY-0.08*scale, hookPos.z), mhwgV3(hookPos.x, bodyBotY-0.04*scale, hookPos.z), 0.006*scale, 0.030*scale, 6)
}

// mhwgBuildHayWagon constructs a medieval wooden farm hay wagon:
// open-slatted ladder-sided rack bed, 4 iron-rimmed spoked oak wheels, steerable front axle,
// twin draft tongue shafts, driver's plank bench, piled golden hay bales & hanging lantern.
func mhwgBuildHayWagon(ms *mhwgMeshSet, spokes int, steerRad float64, cargo, lit bool, rng *mhwgRNG) {
	rearR := 0.62
	frontR := 0.48
	rimW := 0.085
	trackHalf := 0.78
	rearZ := -1.10
	frontZ := 1.08

	// Rear solid oak axle & spindles
	ms.timber.addBeam(mhwgV3(-trackHalf+0.04, rearR, rearZ), mhwgV3(trackHalf-0.04, rearR, rearZ), 0.11, 0.11)
	ms.iron.addCylinder(mhwgV3(-trackHalf+0.04, rearR, rearZ), mhwgV3(-trackHalf-0.13, rearR, rearZ), 0.036, 0.032, 10)
	ms.iron.addCylinder(mhwgV3(trackHalf-0.04, rearR, rearZ), mhwgV3(trackHalf+0.13, rearR, rearZ), 0.036, 0.032, 10)
	// Rear bolster block
	ms.timber.addBox(0, rearR+0.10, rearZ, trackHalf*1.45, 0.10, 0.11)
	// Rear iron U-straps
	for _, sx := range []float64{-0.52, 0.52} {
		ms.iron.addBox(sx, rearR+0.05, rearZ, 0.04, 0.22, 0.13)
	}

	// Longitudinal reach pole & diagonal rear hound braces
	ms.timber.addBeam(mhwgV3(0, rearR+0.04, rearZ-0.12), mhwgV3(0, frontR+0.12, frontZ+0.08), 0.09, 0.09)
	ms.timber.addBeam(mhwgV3(-0.46, rearR+0.04, rearZ), mhwgV3(0, (rearR+frontR)*0.5+0.08, -0.05), 0.065, 0.065)
	ms.timber.addBeam(mhwgV3(0.46, rearR+0.04, rearZ), mhwgV3(0, (rearR+frontR)*0.5+0.08, -0.05), 0.065, 0.065)

	// Rear wheels
	mhwgAddSpokedWheel(ms, mhwgV3(-trackHalf, rearR, rearZ), mhwgV3(-1, 0, 0), rearR, rimW, spokes, rng.rangeF(0, 0.5), false)
	mhwgAddSpokedWheel(ms, mhwgV3(trackHalf, rearR, rearZ), mhwgV3(1, 0, 0), rearR, rimW, spokes, rng.rangeF(0, 0.5), false)

	// Steerable front axle + twin draft tongue shafts
	mhwgAddSteerableFrontAxle(ms, mhwgV3(0, frontR, frontZ), trackHalf, frontR, rimW*0.92, 1.55, spokes, steerRad, rng.rangeF(0, 0.5), rng.rangeF(0, 0.5), false)

	// Bed frame sills & cross-beams
	bedY := rearR + 0.21
	bedHalfW := 0.58
	bedZ0 := -1.78
	bedZ1 := 1.66
	bedLen := bedZ1 - bedZ0
	bedCenterZ := (bedZ0 + bedZ1) * 0.5

	// Front spacer bolster so bed sits level above smaller front wheels
	ms.timber.addBox(0, (frontR+0.12+bedY)*0.5, frontZ, trackHalf*1.25, bedY-(frontR+0.12), 0.14)

	// Twin longitudinal main bed sills
	for _, sx := range []float64{-bedHalfW + 0.06, bedHalfW - 0.06} {
		ms.timber.addBox(sx, bedY-0.045, bedCenterZ, 0.09, 0.09, bedLen)
	}
	// Cross-beams
	for i := 0; i < 6; i++ {
		z := bedZ0 + 0.14 + float64(i)*(bedLen-0.28)/5.0
		ms.timber.addBox(0, bedY-0.025, z, bedHalfW*2.04, 0.06, 0.08)
	}

	// Planked oak bed floor (7 longitudinal planks)
	numPlanks := 7
	plankW := (bedHalfW * 2.0) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		px := -bedHalfW + plankW*(float64(i)+0.5)
		ms.oak.addBox(px, bedY+0.02, bedCenterZ, plankW-0.012, 0.036, bedLen)
	}

	// Open-slatted flared ladder-sided hay racks (left & right)
	rackH := 0.78
	flareX := 0.22
	numStanchions := 6
	for _, side := range []float64{-1, 1} {
		// Vertical/flared stanchions
		for i := 0; i < numStanchions; i++ {
			t := float64(i) / float64(numStanchions-1)
			z := bedZ0 + 0.12 + t*(bedLen-0.24)
			p0 := mhwgV3(side*(bedHalfW-0.02), bedY+0.01, z)
			p1 := mhwgV3(side*(bedHalfW+flareX), bedY+rackH, z)
			ms.oak.addBeam(p0, p1, 0.052, 0.048)
			// Iron stake pocket at base
			ms.iron.addBox(side*(bedHalfW+0.01), bedY+0.02, z, 0.065, 0.09, 0.075)
		}
		// 3 horizontal ladder side rails
		for _, frac := range []float64{0.28, 0.60, 0.94} {
			rx := side * (bedHalfW - 0.02 + flareX*frac)
			ry := bedY + 0.01 + rackH*frac
			ms.oak.addBeam(mhwgV3(rx, ry, bedZ0+0.04), mhwgV3(rx, ry, bedZ1-0.04), 0.042, 0.075)
		}
		// Iron corner tie straps
		for _, ez := range []float64{bedZ0 + 0.10, bedZ1 - 0.10} {
			ms.iron.addBox(side*(bedHalfW+flareX*0.92), bedY+rackH*0.92, ez, 0.06, 0.06, 0.07)
		}
	}

	// Front slatted headboard & rear slatted tailboard
	for _, ez := range []float64{bedZ0 + 0.06, bedZ1 - 0.06} {
		for _, frac := range []float64{0.24, 0.56, 0.88} {
			hw := bedHalfW + flareX*frac
			ry := bedY + rackH*frac
			ms.oak.addBox(0, ry, ez, hw*2.0, 0.075, 0.038)
		}
		// Iron hinge straps on tailgate/headboard
		for _, sx := range []float64{-0.36, 0.36} {
			ms.iron.addBox(sx, bedY+rackH*0.45, ez, 0.045, rackH*0.86, 0.052)
		}
	}

	// Driver's elevated plank bench & sloped footboard at front
	benchZ := bedZ1 - 0.18
	benchY := bedY + rackH + 0.05
	ms.oak.addBox(0, benchY, benchZ, (bedHalfW+flareX)*1.96, 0.048, 0.34)
	// Bench backrest rail
	ms.oak.addBox(0, benchY+0.24, benchZ-0.15, (bedHalfW+flareX)*1.86, 0.09, 0.036)
	for _, sx := range []float64{-0.56, 0.56} {
		ms.iron.addBeam(mhwgV3(sx, benchY, benchZ-0.14), mhwgV3(sx, benchY+0.27, benchZ-0.15), 0.026, 0.026)
		// Under-bench iron support brackets
		ms.iron.addBeam(mhwgV3(sx, bedY+rackH*0.65, benchZ+0.08), mhwgV3(sx, benchY-0.02, benchZ+0.08), 0.03, 0.03)
	}
	// Sloped footboard extending ahead of front headboard
	ms.oak.addOrientedBox(mhwgV3(0, bedY+0.34, bedZ1+0.18), mhwgV3(bedHalfW*1.82, 0.036, 0.38), -0.45, 0, 0)
	for _, sx := range []float64{-0.42, 0.42} {
		ms.iron.addBeam(mhwgV3(sx, bedY+0.02, bedZ1-0.02), mhwgV3(sx, bedY+0.28, bedZ1+0.28), 0.03, 0.03)
	}

	if cargo {
		// Piled golden hay bales inside the ladder rack (2-tier mounded stack)
		type baleSpec struct {
			cx, cy, cz, sx, sy, sz float64
		}
		bales := []baleSpec{
			// Bottom tier
			{-0.28, bedY + 0.25, -1.20, 0.56, 0.42, 0.88},
			{0.28, bedY + 0.25, -1.16, 0.56, 0.42, 0.88},
			{-0.29, bedY + 0.25, -0.26, 0.58, 0.42, 0.90},
			{0.29, bedY + 0.25, -0.22, 0.58, 0.42, 0.90},
			{-0.27, bedY + 0.25, 0.68, 0.56, 0.42, 0.86},
			{0.27, bedY + 0.25, 0.72, 0.56, 0.42, 0.86},
			// Middle tier (wider because of flared hay racks)
			{-0.33, bedY + 0.65, -0.86, 0.62, 0.40, 0.92},
			{0.33, bedY + 0.65, -0.82, 0.62, 0.40, 0.92},
			{-0.33, bedY + 0.65, 0.14, 0.62, 0.40, 0.92},
			{0.33, bedY + 0.65, 0.18, 0.62, 0.40, 0.92},
			// Top crown hay bales
			{0.0, bedY + 1.00, -0.78, 0.76, 0.38, 0.92},
			{0.0, bedY + 1.00, 0.18, 0.74, 0.36, 0.88},
		}
		for _, b := range bales {
			jy := rng.rangeF(-0.07, 0.07)
			jx := rng.rangeF(-0.04, 0.04)
			jz := rng.rangeF(-0.04, 0.04)
			c := mhwgV3(b.cx+rng.rangeF(-0.02, 0.02), b.cy, b.cz+rng.rangeF(-0.02, 0.02))
			ms.hay.addOrientedBox(c, mhwgV3(b.sx, b.sy, b.sz), jx, jy, jz)
			// Twine binding straps around each hay bale
			for _, tz := range []float64{-b.sz * 0.26, b.sz * 0.26} {
				strapOff := mhwgRotEuler(mhwgV3(0, 0, tz), jx, jy, jz)
				ms.timber.addOrientedBox(c.add(strapOff), mhwgV3(b.sx+0.018, b.sy+0.018, 0.022), jx, jy, jz)
			}
		}

		// Hanging farm lantern on curved forged-iron shepherd's crook bracket at front-right
		postBase := mhwgV3(bedHalfW+flareX+0.01, bedY+rackH-0.06, bedZ1-0.08)
		crookPts := []mhwgVec3{
			postBase,
			postBase.add(mhwgV3(0.04, 0.26, 0.04)),
			postBase.add(mhwgV3(0.11, 0.42, 0.12)),
			postBase.add(mhwgV3(0.18, 0.46, 0.22)),
			postBase.add(mhwgV3(0.22, 0.40, 0.28)),
		}
		ms.iron.addCurvedRod(crookPts, 0.014, 8)
		mhwgAddHangingLantern(ms, crookPts[len(crookPts)-1], 1.0, lit)
	}
}

// mhwgBuildBuckboard constructs an Old West frontier spring-seat buckboard utility wagon:
// elliptic leaf springs, low slatted cargo bed, spring-mounted bench seat, iron handbrake lever,
// wooden supply crates, staved water keg & side frontier lantern.
func mhwgBuildBuckboard(ms *mhwgMeshSet, spokes int, steerRad float64, cargo, lit bool, rng *mhwgRNG) {
	rearR := 0.56
	frontR := 0.46
	rimW := 0.062
	trackHalf := 0.72
	rearZ := -0.96
	frontZ := 0.94

	// Rear axle & spindles
	ms.timber.addBeam(mhwgV3(-trackHalf+0.04, rearR, rearZ), mhwgV3(trackHalf-0.04, rearR, rearZ), 0.085, 0.085)
	ms.iron.addCylinder(mhwgV3(-trackHalf+0.04, rearR, rearZ), mhwgV3(-trackHalf-0.10, rearR, rearZ), 0.028, 0.024, 10)
	ms.iron.addCylinder(mhwgV3(trackHalf-0.04, rearR, rearZ), mhwgV3(trackHalf+0.10, rearR, rearZ), 0.028, 0.024, 10)

	// Full-elliptic forged-iron leaf springs over rear axle (left & right)
	bedY := rearR + 0.24
	for _, side := range []float64{-1, 1} {
		sx := side * (trackHalf - 0.18)
		lowerPts := make([]mhwgVec3, 7)
		upperPts := make([]mhwgVec3, 7)
		for i := 0; i < 7; i++ {
			t := float64(i)/6.0*2.0 - 1.0 // -1..1
			z := rearZ + t*0.36
			arch := (1.0 - t*t) * 0.085
			lowerPts[i] = mhwgV3(sx, rearR+0.13-arch, z)
			upperPts[i] = mhwgV3(sx, rearR+0.13+arch, z)
		}
		ms.iron.addCurvedStrip(lowerPts, 0.048, 0.024)
		ms.iron.addCurvedStrip(upperPts, 0.048, 0.024)
	}

	// Longitudinal reach rails
	for _, sx := range []float64{-0.22, 0.22} {
		ms.timber.addBeam(mhwgV3(sx, rearR+0.04, rearZ), mhwgV3(sx, frontR+0.12, frontZ), 0.055, 0.055)
	}

	// Rear wheels
	mhwgAddSpokedWheel(ms, mhwgV3(-trackHalf, rearR, rearZ), mhwgV3(-1, 0, 0), rearR, rimW, spokes, rng.rangeF(0, 0.5), false)
	mhwgAddSpokedWheel(ms, mhwgV3(trackHalf, rearR, rearZ), mhwgV3(1, 0, 0), rearR, rimW, spokes, rng.rangeF(0, 0.5), false)

	// Steerable front axle + curved draft shafts
	mhwgAddSteerableFrontAxle(ms, mhwgV3(0, frontR, frontZ), trackHalf, frontR, rimW*0.92, 1.48, spokes, steerRad, rng.rangeF(0, 0.5), rng.rangeF(0, 0.5), false)

	// Front leaf spring block bridging front fifth-wheel to buckboard bed
	ms.iron.addBox(0, (frontR+0.12+bedY)*0.5, frontZ, trackHalf*1.12, 0.06, 0.08)
	for _, sx := range []float64{-0.46, 0.46} {
		ms.iron.addBeam(mhwgV3(sx, frontR+0.14, frontZ), mhwgV3(sx, bedY-0.02, frontZ), 0.045, 0.045)
	}

	// Buckboard low slatted cargo bed
	bedHalfW := 0.56
	bedZ0 := -1.52
	bedZ1 := 1.42
	bedLen := bedZ1 - bedZ0
	bedCenterZ := (bedZ0 + bedZ1) * 0.5

	// Outer timber frame & deck planks
	for _, sx := range []float64{-bedHalfW + 0.04, bedHalfW - 0.04} {
		ms.timber.addBox(sx, bedY-0.035, bedCenterZ, 0.075, 0.075, bedLen)
	}
	numPlanks := 6
	plankW := (bedHalfW * 2.0) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		px := -bedHalfW + plankW*(float64(i)+0.5)
		ms.oak.addBox(px, bedY+0.015, bedCenterZ, plankW-0.01, 0.03, bedLen)
	}

	// Low slatted sideboards (classic frontier buckboard height ~0.34m)
	sideH := 0.34
	for _, side := range []float64{-1, 1} {
		sx := side * (bedHalfW - 0.018)
		// 2 slatted horizontal side planks
		ms.oak.addBox(sx, bedY+0.11, bedCenterZ-0.12, 0.032, 0.12, bedLen-0.24)
		ms.oak.addBox(sx, bedY+0.26, bedCenterZ-0.12, 0.032, 0.11, bedLen-0.24)
		// 5 upright iron-pocketed side stakes
		for i := 0; i < 5; i++ {
			z := bedZ0 + 0.08 + float64(i)*(bedLen-0.38)/4.0
			ms.timber.addBox(side*(bedHalfW+0.015), bedY+sideH*0.5, z, 0.04, sideH+0.04, 0.042)
			ms.iron.addBox(side*(bedHalfW+0.025), bedY+0.02, z, 0.048, 0.075, 0.055)
		}
	}

	// Hinged rear tailgate with iron straps & retaining chains
	ms.oak.addBox(0, bedY+0.18, bedZ0+0.02, bedHalfW*1.96, 0.30, 0.032)
	for _, sx := range []float64{-0.38, 0.38} {
		ms.iron.addBox(sx, bedY+0.17, bedZ0+0.015, 0.04, 0.30, 0.045)
	}

	// Angled front dashboard & iron top rail
	ms.oak.addOrientedBox(mhwgV3(0, bedY+0.28, bedZ1-0.06), mhwgV3(bedHalfW*1.94, 0.44, 0.036), 0.24, 0, 0)
	ms.iron.addBeam(mhwgV3(-bedHalfW, bedY+0.50, bedZ1), mhwgV3(bedHalfW, bedY+0.50, bedZ1), 0.024, 0.024)
	// Iron side entry stirrup steps
	for _, side := range []float64{-1, 1} {
		sx := side * (bedHalfW + 0.12)
		ms.iron.addBeam(mhwgV3(side*bedHalfW, bedY-0.02, bedZ1-0.46), mhwgV3(sx, bedY-0.22, bedZ1-0.46), 0.026, 0.026)
		ms.iron.addBox(sx, bedY-0.22, bedZ1-0.46, 0.16, 0.024, 0.14)
	}

	// Spring-mounted driver's bench seat with padded leather cushion
	seatZ := bedZ1 - 0.72
	seatY := bedY + 0.44
	// Twin curved forged-iron leaf springs under seat
	for _, sx := range []float64{-0.42, 0.42} {
		sPts := []mhwgVec3{
			{sx, bedY + 0.04, seatZ - 0.22},
			{sx, bedY + 0.20, seatZ - 0.28},
			{sx, bedY + 0.36, seatZ - 0.14},
			{sx, seatY - 0.03, seatZ + 0.06},
			{sx, bedY + 0.26, seatZ + 0.20},
			{sx, bedY + 0.04, seatZ + 0.14},
		}
		ms.iron.addCurvedStrip(sPts, 0.042, 0.018)
	}
	// Seat box, leather cushion, backrest & side iron armrests
	ms.oak.addBox(0, seatY, seatZ, bedHalfW*1.92, 0.055, 0.42)
	ms.leather.addBox(0, seatY+0.055, seatZ+0.01, bedHalfW*1.82, 0.07, 0.38)
	ms.oak.addOrientedBox(mhwgV3(0, seatY+0.26, seatZ-0.21), mhwgV3(bedHalfW*1.88, 0.30, 0.04), -0.16, 0, 0)
	ms.leather.addOrientedBox(mhwgV3(0, seatY+0.26, seatZ-0.185), mhwgV3(bedHalfW*1.76, 0.24, 0.04), -0.16, 0, 0)
	for _, side := range []float64{-1, 1} {
		armX := side * (bedHalfW - 0.04)
		armPts := []mhwgVec3{
			{armX, seatY + 0.02, seatZ + 0.16},
			{armX, seatY + 0.22, seatZ + 0.12},
			{armX, seatY + 0.26, seatZ - 0.18},
		}
		ms.iron.addCurvedRod(armPts, 0.014, 8)
	}

	// Forged-iron handbrake lever & ratchet quadrant on right side of driver's seat
	hbX := bedHalfW + 0.065
	hbPivot := mhwgV3(hbX, bedY+0.20, seatZ+0.12)
	// Ratchet quadrant arc
	quadPts := make([]mhwgVec3, 8)
	for i := 0; i < 8; i++ {
		ang := -0.4 + float64(i)/7.0*1.1
		quadPts[i] = hbPivot.add(mhwgV3(0, math.Cos(ang)*0.22, math.Sin(ang)*0.22))
	}
	ms.iron.addCurvedStrip(quadPts, 0.018, 0.032)
	// Tall brake lever & brass grip
	hbTop := hbPivot.add(mhwgV3(0.02, 0.56, 0.18))
	ms.iron.addCylinder(hbPivot, hbTop, 0.015, 0.012, 8)
	ms.brass.addCylinder(hbTop.add(mhwgV3(0, -0.08, -0.025)), hbTop.add(mhwgV3(0.005, 0.03, 0.01)), 0.018, 0.020, 10)
	// Brake linkage rod running back to rear-right brake shoe
	shoePos := mhwgV3(trackHalf, rearR+0.02, rearZ+rearR+0.04)
	ms.iron.addCylinder(hbPivot, mhwgV3(hbX, bedY-0.06, rearZ+rearR+0.04), 0.012, 0.012, 8)
	ms.iron.addBeam(mhwgV3(-trackHalf, rearR+0.02, rearZ+rearR+0.05), shoePos, 0.032, 0.032)
	ms.timber.addBox(trackHalf, rearR+0.02, rearZ+rearR+0.02, 0.09, 0.18, 0.06)
	ms.timber.addBox(-trackHalf, rearR+0.02, rearZ+rearR+0.02, 0.09, 0.18, 0.06)

	if cargo {
		// Wooden supply crates with cross-bracing & iron corner brackets
		mhwgAddSupplyCrate(ms, mhwgV3(-0.22, bedY+0.26, -0.96), 0.52, 0.44, 0.56, rng.rangeF(-0.08, 0.08))
		mhwgAddSupplyCrate(ms, mhwgV3(0.24, bedY+0.22, -0.92), 0.40, 0.36, 0.46, rng.rangeF(-0.10, 0.10))
		mhwgAddSupplyCrate(ms, mhwgV3(-0.16, bedY+0.20, -0.26), 0.46, 0.32, 0.52, rng.rangeF(-0.07, 0.07))

		// Staved wooden water keg strapped to right cargo bed
		kegCenter := mhwgV3(0.28, bedY+0.24, -0.22)
		mhwgAddWaterKeg(ms, kegCenter, 0.21, 0.48)

		// Rolled canvas/hay bedroll behind seat
		rollP0 := mhwgV3(-0.44, bedY+0.14, 0.18)
		rollP1 := mhwgV3(0.42, bedY+0.14, 0.20)
		ms.hay.addCylinder(rollP0, rollP1, 0.11, 0.11, 12)
		for _, frac := range []float64{0.25, 0.75} {
			sp := rollP0.add(rollP1.sub(rollP0).mul(frac))
			ms.leather.addCylinder(sp.add(mhwgV3(-0.02, 0, 0)), sp.add(mhwgV3(0.02, 0, 0)), 0.118, 0.118, 12)
		}

		// Frontier side lantern mounted on front-left dashboard post
		lampPost := mhwgV3(-bedHalfW-0.04, bedY+0.50, bedZ1-0.06)
		ms.iron.addBeam(mhwgV3(-bedHalfW, bedY+0.36, bedZ1-0.06), lampPost.add(mhwgV3(-0.06, 0.24, 0.06)), 0.02, 0.02)
		mhwgAddHangingLantern(ms, lampPost.add(mhwgV3(-0.06, 0.24, 0.06)), 0.85, lit)
	}
}

func mhwgAddSupplyCrate(ms *mhwgMeshSet, center mhwgVec3, sx, sy, sz, yaw float64) {
	ms.crate.addOrientedBox(center, mhwgV3(sx, sy, sz), 0, yaw, 0)
	// Dark timber outer framing ribs on top/bottom & corners
	for _, dy := range []float64{-sy*0.5 + 0.03, sy*0.5 - 0.03} {
		off := mhwgV3(0, dy, 0)
		ms.timber.addOrientedBox(center.add(off), mhwgV3(sx+0.025, 0.055, sz+0.025), 0, yaw, 0)
	}
	for _, dx := range []float64{-sx*0.5 + 0.03, sx*0.5 - 0.03} {
		for _, dz := range []float64{-sz*0.5 + 0.03, sz*0.5 - 0.03} {
			off := mhwgRotEuler(mhwgV3(dx, 0, dz), 0, yaw, 0)
			ms.timber.addOrientedBox(center.add(off), mhwgV3(0.055, sy+0.01, 0.055), 0, yaw, 0)
			// Iron corner brackets
			ms.iron.addOrientedBox(center.add(off).add(mhwgV3(0, sy*0.42, 0)), mhwgV3(0.068, 0.07, 0.068), 0, yaw, 0)
		}
	}
}

func mhwgAddWaterKeg(ms *mhwgMeshSet, center mhwgVec3, radius, length float64) {
	// Horizontal barrel along Z with slight belly bulge
	segs := 14
	z0 := center.z - length*0.5
	z1 := center.z - length*0.22
	z2 := center.z + length*0.22
	z3 := center.z + length*0.5
	rEnd := radius * 0.86
	ms.crate.addCylinder(mhwgV3(center.x, center.y, z0), mhwgV3(center.x, center.y, z1), rEnd, radius, segs)
	ms.crate.addCylinder(mhwgV3(center.x, center.y, z1), mhwgV3(center.x, center.y, z2), radius, radius, segs)
	ms.crate.addCylinder(mhwgV3(center.x, center.y, z2), mhwgV3(center.x, center.y, z3), radius, rEnd, segs)

	// 4 forged iron barrel hoops
	for _, f := range []float64{-0.42, -0.18, 0.18, 0.42} {
		hz := center.z + f*length
		hr := radius
		if math.Abs(f) > 0.3 {
			hr = radius * 0.92
		}
		ms.iron.addRingBand(mhwgV3(center.x, center.y, hz), mhwgV3(0, 0, 1), hr-0.005, hr+0.012, 0.026, segs)
	}
	// Brass tap spigot at rear end
	ms.brass.addCylinder(mhwgV3(center.x, center.y-0.04, z0-0.06), mhwgV3(center.x, center.y-0.04, z0), 0.016, 0.022, 8)
	ms.brass.addCylinder(mhwgV3(center.x, center.y-0.08, z0-0.05), mhwgV3(center.x, center.y-0.02, z0-0.05), 0.012, 0.012, 8)
	// Leather tie-down cradle straps
	ms.leather.addBox(center.x, center.y-radius*0.85, center.z, radius*1.8, 0.04, length*0.65)
}

// mhwgBuildCarriage constructs a noble fantasy / Victorian enclosed 4-wheeled town carriage:
// curved lacquered cabin, arched glazed side windows, brass coach lamps, C-springs,
// folding iron entry steps, elevated coachman's box seat & rear luggage trunk.
func mhwgBuildCarriage(ms *mhwgMeshSet, spokes int, steerRad float64, cargo, lit bool, rng *mhwgRNG) {
	rearR := 0.64
	frontR := 0.46
	rimW := 0.065
	trackHalf := 0.80
	rearZ := -1.16
	frontZ := 1.12

	// Rear axle & spindles
	ms.timber.addBeam(mhwgV3(-trackHalf+0.04, rearR, rearZ), mhwgV3(trackHalf-0.04, rearR, rearZ), 0.09, 0.09)
	ms.iron.addCylinder(mhwgV3(-trackHalf+0.04, rearR, rearZ), mhwgV3(-trackHalf-0.11, rearR, rearZ), 0.032, 0.026, 10)
	ms.iron.addCylinder(mhwgV3(trackHalf-0.04, rearR, rearZ), mhwgV3(trackHalf+0.11, rearR, rearZ), 0.032, 0.026, 10)

	// Swept arched central perch beam connecting rear & front undercarriage
	perchPts := []mhwgVec3{
		{0, rearR + 0.06, rearZ - 0.16},
		{0, rearR - 0.06, rearZ + 0.36},
		{0, rearR - 0.10, 0.0},
		{0, frontR + 0.12, frontZ - 0.30},
		{0, frontR + 0.14, frontZ + 0.08},
	}
	ms.timber.addCurvedStrip(perchPts, 0.09, 0.08)

	// Four dramatic curved forged-iron C-springs (front & rear, left & right)
	for _, side := range []float64{-1, 1} {
		sx := side * 0.56
		// Rear C-spring curling backward and up
		rSpring := []mhwgVec3{
			{sx, rearR + 0.05, rearZ},
			{sx, rearR + 0.22, rearZ - 0.24},
			{sx, rearR + 0.52, rearZ - 0.32},
			{sx, rearR + 0.78, rearZ - 0.18},
			{sx, rearR + 0.84, rearZ + 0.06},
		}
		ms.iron.addCurvedStrip(rSpring, 0.046, 0.026)
		// Leather suspension brace from rear C-spring tip to cabin
		ms.leather.addBeam(rSpring[len(rSpring)-1], mhwgV3(sx, rearR+0.26, -0.78), 0.055, 0.022)

		// Front C-spring curling forward and up
		fSpring := []mhwgVec3{
			{sx, frontR + 0.14, frontZ - 0.06},
			{sx, frontR + 0.34, frontZ + 0.18},
			{sx, frontR + 0.62, frontZ + 0.22},
			{sx, frontR + 0.84, frontZ + 0.04},
			{sx, frontR + 0.86, frontZ - 0.18},
		}
		ms.iron.addCurvedStrip(fSpring, 0.044, 0.024)
		ms.leather.addBeam(fSpring[len(fSpring)-1], mhwgV3(sx, rearR+0.26, 0.64), 0.055, 0.022)
	}

	// Rear & steerable front wheels (lacquered hubs, fine 16-spoke carriage wheels)
	mhwgAddSpokedWheel(ms, mhwgV3(-trackHalf, rearR, rearZ), mhwgV3(-1, 0, 0), rearR, rimW, spokes, rng.rangeF(0, 0.5), true)
	mhwgAddSpokedWheel(ms, mhwgV3(trackHalf, rearR, rearZ), mhwgV3(1, 0, 0), rearR, rimW, spokes, rng.rangeF(0, 0.5), true)
	mhwgAddSteerableFrontAxle(ms, mhwgV3(0, frontR, frontZ), trackHalf, frontR, rimW*0.92, 1.50, spokes, steerRad, rng.rangeF(0, 0.5), rng.rangeF(0, 0.5), true)

	// Curved lacquered enclosed cabin (centered around z = -0.10)
	cabZ := -0.10
	cabFloorY := rearR + 0.16
	cabWaistY := cabFloorY + 0.54
	cabTopY := cabFloorY + 1.32
	cabHalfWBot := 0.56
	cabHalfWMid := 0.66
	cabHalfWTop := 0.62
	cabHalfLBot := 0.70
	cabHalfLMid := 0.84
	cabHalfLTop := 0.78

	// Lower boat-bellied lacquered cabin body (curved flared lower hull)
	ms.lacquer.addBox(0, cabFloorY+0.06, cabZ, cabHalfWBot*2.0, 0.12, cabHalfLBot*2.0)
	// Lower tapered side panels (4 segments from floor to waist)
	for i := 0; i < 4; i++ {
		t0 := float64(i) / 4.0
		t1 := float64(i+1) / 4.0
		y0 := cabFloorY + 0.10 + t0*(cabWaistY-cabFloorY-0.10)
		y1 := cabFloorY + 0.10 + t1*(cabWaistY-cabFloorY-0.10)
		w0 := cabHalfWBot + (cabHalfWMid-cabHalfWBot)*math.Sin(t0*math.Pi*0.5)
		w1 := cabHalfWBot + (cabHalfWMid-cabHalfWBot)*math.Sin(t1*math.Pi*0.5)
		l0 := cabHalfLBot + (cabHalfLMid-cabHalfLBot)*math.Sin(t0*math.Pi*0.5)
		l1 := cabHalfLBot + (cabHalfLMid-cabHalfLBot)*math.Sin(t1*math.Pi*0.5)
		wAvg := (w0 + w1) * 0.5
		lAvg := (l0 + l1) * 0.5
		ms.lacquer.addBox(0, (y0+y1)*0.5, cabZ, wAvg*2.0, (y1-y0)+0.008, lAvg*2.0)
	}

	// Burnished brass beltline molding around waist
	ms.brass.addBox(0, cabWaistY+0.02, cabZ, cabHalfWMid*2.0+0.04, 0.045, cabHalfLMid*2.0+0.04)

	// Upper cabin corner pillars & glazed window bays
	pillarH := cabTopY - cabWaistY
	pillarMidY := (cabWaistY + cabTopY) * 0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (cabHalfWTop - 0.04)
			pz := cabZ + sz*(cabHalfLTop-0.04)
			ms.lacquer.addBox(px, pillarMidY, pz, 0.11, pillarH, 0.11)
			ms.brass.addBox(px+sx*0.02, pillarMidY, pz+sz*0.02, 0.03, pillarH*0.92, 0.03)
		}
		// Door stile mullions flanking the central arched door window
		for _, dz := range []float64{-0.30, 0.30} {
			ms.lacquer.addBox(sx*(cabHalfWTop-0.03), pillarMidY, cabZ+dz, 0.08, pillarH, 0.08)
		}
	}

	// Arched glazed side windows (left & right doors + quarter windows) & brass arches
	winH := pillarH - 0.14
	winY := cabWaistY + 0.06 + winH*0.5
	for _, side := range []float64{-1, 1} {
		gx := side * (cabHalfWTop - 0.025)
		// Main door glass pane & side quarter glass panes
		ms.glass.addBox(gx, winY, cabZ, 0.028, winH, 0.52)
		ms.glass.addBox(gx, winY, cabZ-0.52, 0.028, winH*0.86, 0.30)
		ms.glass.addBox(gx, winY, cabZ+0.52, 0.028, winH*0.86, 0.30)

		// Curved brass arch trim over main door window
		archPts := make([]mhwgVec3, 9)
		for i := 0; i < 9; i++ {
			ang := math.Pi * float64(i) / 8.0
			archPts[i] = mhwgV3(side*(cabHalfWTop+0.008), cabTopY-0.14+math.Sin(ang)*0.11, cabZ+math.Cos(ang)*0.27)
		}
		ms.brass.addCurvedStrip(archPts, 0.026, 0.026)

		// Recessed door handle & royal crest medallion on lower door panel
		ms.brass.addBox(side*(cabHalfWMid+0.025), cabWaistY-0.04, cabZ+0.20, 0.04, 0.024, 0.11)
		ms.brass.addCylinder(
			mhwgV3(side*(cabHalfWMid-0.01), cabFloorY+0.34, cabZ),
			mhwgV3(side*(cabHalfWMid+0.025), cabFloorY+0.34, cabZ),
			0.11, 0.09, 12,
		)

		// Folding forged-iron entry step below each door
		stepX0 := side * cabHalfWBot
		stepX1 := side * (cabHalfWBot + 0.24)
		ms.iron.addBeam(mhwgV3(stepX0, cabFloorY, cabZ-0.14), mhwgV3(stepX1, cabFloorY-0.36, cabZ-0.14), 0.024, 0.024)
		ms.iron.addBeam(mhwgV3(stepX0, cabFloorY, cabZ+0.14), mhwgV3(stepX1, cabFloorY-0.36, cabZ+0.14), 0.024, 0.024)
		ms.iron.addBox(side*(cabHalfWBot+0.20), cabFloorY-0.36, cabZ, 0.16, 0.024, 0.34)
		ms.iron.addBox(side*(cabHalfWBot+0.11), cabFloorY-0.18, cabZ, 0.14, 0.022, 0.32)
	}

	// Front & rear upper glazed windows + solid lacquered surround
	for _, fz := range []float64{cabZ - cabHalfLTop + 0.03, cabZ + cabHalfLTop - 0.03} {
		ms.glass.addBox(0, winY, fz, cabHalfWTop*1.45, winH*0.84, 0.028)
		ms.lacquer.addBox(0, cabTopY-0.05, fz, cabHalfWTop*1.96, 0.11, 0.08)
	}

	// Gently cambered domed dark-timber roof with brass gallery railing
	roofLayers := 4
	for i := 0; i < roofLayers; i++ {
		t := float64(i) / float64(roofLayers-1)
		ry := cabTopY + 0.03 + t*0.14
		rw := (cabHalfWTop + 0.06) * (1.0 - 0.16*t*t)
		rl := (cabHalfLTop + 0.08) * (1.0 - 0.14*t*t)
		ms.timber.addBox(0, ry, cabZ, rw*2.0, 0.055, rl*2.0)
	}
	// Brass roof trim & gallery rail
	ms.brass.addBox(0, cabTopY+0.02, cabZ, (cabHalfWTop+0.07)*2.0, 0.03, (cabHalfLTop+0.09)*2.0)
	railY := cabTopY + 0.24
	railW := cabHalfWTop - 0.06
	railL := cabHalfLTop - 0.08
	ms.brass.addBeam(mhwgV3(-railW, railY, cabZ-railL), mhwgV3(railW, railY, cabZ-railL), 0.02, 0.02)
	ms.brass.addBeam(mhwgV3(-railW, railY, cabZ+railL), mhwgV3(railW, railY, cabZ+railL), 0.02, 0.02)
	ms.brass.addBeam(mhwgV3(-railW, railY, cabZ-railL), mhwgV3(-railW, railY, cabZ+railL), 0.02, 0.02)
	ms.brass.addBeam(mhwgV3(railW, railY, cabZ-railL), mhwgV3(railW, railY, cabZ+railL), 0.02, 0.02)
	for _, sx := range []float64{-railW, railW} {
		for _, sz := range []float64{cabZ - railL, cabZ, cabZ + railL} {
			ms.brass.addCylinder(mhwgV3(sx, cabTopY+0.15, sz), mhwgV3(sx, railY+0.03, sz), 0.014, 0.012, 8)
		}
	}

	// Elevated coachman's box seat at front
	boxZ := cabZ + cabHalfLMid + 0.34
	boxY := cabWaistY + 0.16
	ms.lacquer.addBox(0, boxY-0.14, boxZ, 0.92, 0.32, 0.46)
	ms.brass.addBox(0, boxY+0.02, boxZ, 0.95, 0.03, 0.49)
	ms.leather.addBox(0, boxY+0.075, boxZ-0.02, 0.88, 0.09, 0.42)
	ms.leather.addBox(0, boxY+0.18, boxZ-0.21, 0.86, 0.14, 0.08)
	// Coachman footboard & iron side grab rails
	ms.timber.addOrientedBox(mhwgV3(0, boxY-0.26, boxZ+0.36), mhwgV3(0.84, 0.04, 0.38), -0.42, 0, 0)
	for _, side := range []float64{-1, 1} {
		ms.iron.addBeam(mhwgV3(side*0.44, cabFloorY+0.24, cabZ+cabHalfLBot), mhwgV3(side*0.44, boxY-0.28, boxZ+0.18), 0.038, 0.038)
		ms.iron.addBeam(mhwgV3(side*0.46, boxY+0.04, boxZ+0.16), mhwgV3(side*0.46, boxY+0.28, boxZ-0.18), 0.016, 0.016)
	}

	if cargo {
		// Pair of ornate brass coach lamps flanking the coachman's box
		for _, side := range []float64{-1, 1} {
			lampAnchor := mhwgV3(side*(cabHalfWTop+0.04), cabWaistY+0.38, cabZ+cabHalfLTop-0.02)
			lampPos := lampAnchor.add(mhwgV3(side*0.16, 0.14, 0.14))
			ms.iron.addCurvedRod([]mhwgVec3{
				lampAnchor,
				lampAnchor.add(mhwgV3(side*0.10, -0.02, 0.08)),
				lampPos,
			}, 0.014, 8)
			mhwgAddHangingLantern(ms, lampPos.add(mhwgV3(0, 0.14, 0)), 0.92, lit)
		}

		// Rear forged-iron luggage rack & leather-strapped travel trunk
		rackZ := cabZ - cabHalfLMid - 0.30
		rackY := cabFloorY + 0.24
		ms.iron.addBox(0, rackY, rackZ, 0.96, 0.04, 0.44)
		for _, sx := range []float64{-0.42, 0.42} {
			ms.iron.addBeam(mhwgV3(sx, cabFloorY+0.16, cabZ-cabHalfLBot), mhwgV3(sx, rackY, rackZ-0.18), 0.03, 0.03)
		}
		trunkCenter := mhwgV3(0, rackY+0.24, rackZ)
		ms.crate.addBox(trunkCenter.x, trunkCenter.y, trunkCenter.z, 0.84, 0.42, 0.38)
		// Domed trunk lid
		ms.crate.addCylinder(
			mhwgV3(-0.42, trunkCenter.y+0.21, trunkCenter.z),
			mhwgV3(0.42, trunkCenter.y+0.21, trunkCenter.z),
			0.18, 0.18, 12,
		)
		// Leather trunk straps & brass lock clasps
		for _, sx := range []float64{-0.24, 0.24} {
			ms.leather.addBox(sx, trunkCenter.y+0.05, trunkCenter.z, 0.055, 0.56, 0.41)
			ms.brass.addBox(sx, trunkCenter.y+0.12, trunkCenter.z-0.20, 0.065, 0.065, 0.025)
		}
	}
}

func mhwgBuildScene(opts mhwgOptions) (*scenemodel.Built, mhwgReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mhwgValidStyle(style) {
		return nil, mhwgReport{}, fmt.Errorf("gen mesh horsewagon: invalid style %q", opts.Style)
	}
	defs := mhwgDefaultsForStyle(style)

	width := opts.Width
	if width <= 0 {
		width = defs.width
	}
	depth := opts.Depth
	if depth <= 0 {
		depth = defs.depth
	}
	height := opts.Height
	if height <= 0 {
		height = defs.height
	}
	spokes := opts.Spokes
	if spokes <= 0 {
		spokes = defs.spokes
	}

	rng := mhwgNewRNG(opts.Seed)
	ms := mhwgNewMeshSet()
	steerRad := opts.Steer * math.Pi / 180.0

	switch style {
	case mhwgStyleHayWagon:
		mhwgBuildHayWagon(ms, spokes, steerRad, opts.Cargo, opts.Lit, rng)
	case mhwgStyleBuckboard:
		mhwgBuildBuckboard(ms, spokes, steerRad, opts.Cargo, opts.Lit, rng)
	case mhwgStyleCarriage:
		mhwgBuildCarriage(ms, spokes, steerRad, opts.Cargo, opts.Lit, rng)
	}

	// Apply requested dimension scaling relative to style defaults while keeping y=0 grounded.
	sx := width / defs.width
	sy := height / defs.height
	sz := depth / defs.depth
	for _, sub := range ms.all() {
		sub.scale(sx, sy, sz)
	}

	// Shift slightly if needed so minY is exactly 0.0 (accounts for wheel tire polygon chords).
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if mhwgIsFinite(minY) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	glowEm := math3d.Vec3{}
	glowCol := math3d.Vec4{X: 0.35, Y: 0.32, Z: 0.28, W: 1}
	if opts.Lit {
		glowEm = math3d.Vec3{X: 2.6, Y: 1.55, Z: 0.42}
		glowCol = math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.48, W: 1}
	}

	type matEntry struct {
		sub *mhwgSubmesh
		mat scenemodel.Material
	}
	matDefs := []matEntry{
		{
			sub: ms.oak,
			mat: scenemodel.Material{
				Name:      "oak_wood",
				BaseColor: math3d.Vec4{X: 0.40, Y: 0.27, Z: 0.15, W: 1},
				Metallic:  0.04,
				Roughness: 0.78,
			},
		},
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "dark_timber",
				BaseColor: math3d.Vec4{X: 0.21, Y: 0.14, Z: 0.08, W: 1},
				Metallic:  0.05,
				Roughness: 0.74,
			},
		},
		{
			sub: ms.lacquer,
			mat: scenemodel.Material{
				Name:      "coach_lacquer",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.07, Z: 0.09, W: 1},
				Metallic:  0.16,
				Roughness: 0.24,
			},
		},
		{
			sub: ms.leather,
			mat: scenemodel.Material{
				Name:      "leather_upholstery",
				BaseColor: math3d.Vec4{X: 0.17, Y: 0.11, Z: 0.08, W: 1},
				Metallic:  0.04,
				Roughness: 0.58,
			},
		},
		{
			sub: ms.iron,
			mat: scenemodel.Material{
				Name:      "forged_iron",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.22, W: 1},
				Metallic:  0.86,
				Roughness: 0.38,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "burnished_brass",
				BaseColor: math3d.Vec4{X: 0.79, Y: 0.59, Z: 0.21, W: 1},
				Metallic:  0.90,
				Roughness: 0.26,
			},
		},
		{
			sub: ms.hay,
			mat: scenemodel.Material{
				Name:      "golden_hay",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.62, Z: 0.24, W: 1},
				Metallic:  0.0,
				Roughness: 0.92,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "carriage_glass",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.28, W: 1},
				Metallic:  0.12,
				Roughness: 0.08,
			},
		},
		{
			sub: ms.glow,
			mat: scenemodel.Material{
				Name:      "lantern_glow",
				BaseColor: glowCol,
				Emissive:  glowEm,
				Metallic:  0.0,
				Roughness: 0.20,
			},
		},
		{
			sub: ms.crate,
			mat: scenemodel.Material{
				Name:      "crate_wood",
				BaseColor: math3d.Vec4{X: 0.55, Y: 0.41, Z: 0.23, W: 1},
				Metallic:  0.02,
				Roughness: 0.82,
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("horse_wagon")
	if err := root.AddChild(node); err != nil {
		return nil, mhwgReport{}, fmt.Errorf("gen mesh horsewagon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"horse_wagon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "horse_wagon",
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

	rep := mhwgReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Spokes:    spokes,
		Steer:     opts.Steer,
		Cargo:     opts.Cargo,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhwgCleanVec3(bMin),
		BoundsMax: mhwgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhwgWriteGLB(outPath string, opts mhwgOptions) (mhwgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhwgReport{}, errors.New("gen mesh horsewagon: output path is required")
	}
	built, rep, err := mhwgBuildScene(opts)
	if err != nil {
		return mhwgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhwgReport{}, fmt.Errorf("gen mesh horsewagon: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhwgReport{}, fmt.Errorf("gen mesh horsewagon: mkdir: %w", err)
	}
	if err := mhwgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhwgReport{}, fmt.Errorf("gen mesh horsewagon: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhwgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhwgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhwgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhwgCleanZero(v[0]), mhwgCleanZero(v[1]), mhwgCleanZero(v[2])}
}

func mhwgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhorsewagon-*.tmp")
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
