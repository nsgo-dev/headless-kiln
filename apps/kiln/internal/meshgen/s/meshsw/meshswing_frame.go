package meshsw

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mswfrDefaultWidth  = 3.2
	mswfrDefaultDepth  = 2.0
	mswfrDefaultHeight = 2.5
	mswfrDefaultSeats  = 2
	mswfrDefaultSwing  = 0.0
	mswfrDefaultSeed   = int64(1)

	mswfrMinSeats = 1
	mswfrMaxSeats = 4
	mswfrMinSwing = -30.0
	mswfrMaxSwing = 30.0
)

type mswfrOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	seats  int
	swing  float64
	seed   int64
}

type mswfrReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seats     int        `json:"seats"`
	Swing     float64    `json:"swing"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mswfrResult struct {
	clikit.Result
	mswfrReport
}

// mswfrStyles maps the -style values of gen mesh swing that build the playground steel A-frame swing set, garden timber porch swing arbor and rustic tire-swing stand kiln gen mesh swingframe made, before it was merged into swing, to that builder's own style names.
var mswfrStyles = map[string]string{"steel-aframe": "park", "porch-arbor": "porch", "tire-stand": "tire"}

// mswfrOnly are the flags that only those styles read.
var mswfrOnly = []string{"depth", "seed"}

// mswfrFlags are those styles' own flags.
type mswfrFlags struct {
	depth float64
	seed  int64
}

func (f *mswfrFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.depth, "depth", mswfrDefaultDepth, "with -style steel-aframe, porch-arbor or tire-stand, overall A-frame base `depth` in meters (> 0)")
	fs.Int64Var(&f.seed, "seed", mswfrDefaultSeed, "with -style steel-aframe, porch-arbor or tire-stand, deterministic PRNG `seed` for subtle structural variation")
}

// mswfrArgs are the swing flags those styles read besides their own.
type mswfrArgs struct {
	style  string
	width  float64
	height float64
	seats  int
	swing  float64
	out    string
	asJSON bool
	flags  mswfrFlags
}

// mswfrRun builds -style steel-aframe, porch-arbor or tire-stand with that builder's own defaults for the flags left unset: -width 3.2, -depth 2, -height 2.5, -seats 2, -swing-angle 0 and -seed 1; -swing-angle takes -30 to 30 degrees with them.
func mswfrRun(a *clikit.IO, set map[string]bool, v mswfrArgs) error {
	for _, name := range []string{"frame-color", "seat-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	style := mswfrStyles[v.style]
	width, height, seats, swing := mswfrDefaultWidth, mswfrDefaultHeight, mswfrDefaultSeats, mswfrDefaultSwing
	if set["width"] {
		width = v.width
	}
	if set["height"] {
		height = v.height
	}
	if set["seats"] {
		seats = v.seats
	}
	if set["swing-angle"] {
		swing = v.swing
	}
	depth, seed := v.flags.depth, v.flags.seed

	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0, got %v", width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0, got %v", height)
	}
	if seats < mswfrMinSeats || seats > mswfrMaxSeats {
		return clikit.Usagef("-seats must be in [%d, %d], got %d", mswfrMinSeats, mswfrMaxSeats, seats)
	}
	if math.IsNaN(swing) || math.IsInf(swing, 0) || swing < mswfrMinSwing || swing > mswfrMaxSwing {
		return clikit.Usagef("-swing-angle must be in [%.0f, %.0f] with -style %s, got %v", mswfrMinSwing, mswfrMaxSwing, v.style, swing)
	}

	opts := mswfrOptions{
		style:  style,
		width:  width,
		depth:  depth,
		height: height,
		seats:  seats,
		swing:  swing,
		seed:   seed,
	}

	rep, err := mswfrWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mswfrResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshswing"},
		mswfrReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, w=%.2f, d=%.2f, h=%.2f, seats=%d, swing=%.1f, seed=%d, verts=%d, tris=%d, mats=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Seats, rep.Swing, rep.Seed,
			rep.Vertices, rep.Triangles, rep.Materials)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// ---------------------------------------------------------------------------
// Math & deterministic PRNG helpers
// ---------------------------------------------------------------------------

type mswfrVec3 struct {
	x, y, z float64
}

func mswfrAdd(a, b mswfrVec3) mswfrVec3           { return mswfrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mswfrSub(a, b mswfrVec3) mswfrVec3           { return mswfrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mswfrScale(a mswfrVec3, s float64) mswfrVec3 { return mswfrVec3{a.x * s, a.y * s, a.z * s} }
func mswfrDot(a, b mswfrVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mswfrCross(a, b mswfrVec3) mswfrVec3 {
	return mswfrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mswfrLen(a mswfrVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mswfrNorm(a mswfrVec3) mswfrVec3 {
	l := mswfrLen(a)
	if l < 1e-12 {
		return mswfrVec3{0, 1, 0}
	}
	return mswfrVec3{a.x / l, a.y / l, a.z / l}
}

func mswfrLerp(a, b mswfrVec3, t float64) mswfrVec3 {
	return mswfrVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mswfrBasis(axis mswfrVec3) (mswfrVec3, mswfrVec3, mswfrVec3) {
	w := mswfrNorm(axis)
	ref := mswfrVec3{0, 1, 0}
	if math.Abs(mswfrDot(w, ref)) > 0.92 {
		ref = mswfrVec3{1, 0, 0}
	}
	u := mswfrNorm(mswfrCross(ref, w))
	v := mswfrCross(w, u)
	return u, v, w
}

// mswfrSwingPoint rotates a point around a horizontal X-axis pivot at (x, pivotY, pivotZ)
// by angleRad (positive swings forward into +Z).
func mswfrSwingPoint(p mswfrVec3, pivotY, pivotZ, angleRad float64) mswfrVec3 {
	dy := p.y - pivotY
	dz := p.z - pivotZ
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	// Hanging down is dy < 0; positive angleRad pushes +Z when dy < 0.
	return mswfrVec3{
		x: p.x,
		y: pivotY + dy*c - dz*s,
		z: pivotZ + (-dy)*s + dz*c,
	}
}

// mswfrSwingDir rotates a direction vector around the X-axis by angleRad matching mswfrSwingPoint.
func mswfrSwingDir(d mswfrVec3, angleRad float64) mswfrVec3 {
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	return mswfrVec3{
		x: d.x,
		y: d.y*c - d.z*s,
		z: (-d.y)*s + d.z*c,
	}
}

// mswfrRNG is a deterministic xorshift64* PRNG for repeatable procedural detail.
type mswfrRNG struct {
	state uint64
}

func mswfrNewRNG(seed int64) *mswfrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mswfrRNG{state: s}
}

func (r *mswfrRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mswfrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mswfrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// ---------------------------------------------------------------------------

type mswfrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mswfrSubmesh) addVertex(p, n mswfrVec3, u, v float64) uint32 {
	un := mswfrNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(un.x), Y: float32(un.y), Z: float32(un.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mswfrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mswfrSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addOrientedBox appends a closed 6-face box centered at center with orthonormal axes ax, ay, az
// and full dimensions sx, sy, sz.
func (m *mswfrSubmesh) addOrientedBox(center, ax, ay, az mswfrVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ux := mswfrNorm(ax)
	uy := mswfrNorm(ay)
	uz := mswfrNorm(az)
	// Ensure right-handed frame so triangle winding faces outward.
	if mswfrDot(mswfrCross(ux, uy), uz) < 0 {
		uz = mswfrScale(uz, -1)
	}

	pt := func(fx, fy, fz float64) mswfrVec3 {
		return mswfrAdd(center, mswfrAdd(mswfrScale(ux, fx*hx), mswfrAdd(mswfrScale(uy, fy*hy), mswfrScale(uz, fz*hz))))
	}

	faces := []struct {
		n  mswfrVec3
		p0 mswfrVec3
		p1 mswfrVec3
		p2 mswfrVec3
		p3 mswfrVec3
	}{
		// +Z
		{uz, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1)},
		// -Z
		{mswfrScale(uz, -1), pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1)},
		// +X
		{ux, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1)},
		// -X
		{mswfrScale(ux, -1), pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1)},
		// +Y
		{uy, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1)},
		// -Y
		{mswfrScale(uy, -1), pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1)},
	}

	for _, f := range faces {
		i0 := m.addVertex(f.p0, f.n, 0, 0)
		i1 := m.addVertex(f.p1, f.n, 1, 0)
		i2 := m.addVertex(f.p2, f.n, 1, 1)
		i3 := m.addVertex(f.p3, f.n, 0, 1)
		m.addQuad(i0, i1, i2, i3)
	}
}

func (m *mswfrSubmesh) addBox(center mswfrVec3, sx, sy, sz float64) {
	m.addOrientedBox(center, mswfrVec3{1, 0, 0}, mswfrVec3{0, 1, 0}, mswfrVec3{0, 0, 1}, sx, sy, sz)
}

// addBeam creates a rectangular beam spanning from p0 to p1 with cross-section (width along side, thickness along upHint).
func (m *mswfrSubmesh) addBeam(p0, p1 mswfrVec3, width, thickness float64, upHint mswfrVec3) {
	delta := mswfrSub(p1, p0)
	length := mswfrLen(delta)
	if length < 1e-6 {
		return
	}
	ax := mswfrNorm(delta)
	if math.Abs(mswfrDot(ax, mswfrNorm(upHint))) > 0.95 {
		upHint = mswfrVec3{1, 0, 0}
	}
	az := mswfrNorm(mswfrCross(ax, upHint))
	ay := mswfrNorm(mswfrCross(az, ax))
	center := mswfrLerp(p0, p1, 0.5)
	m.addOrientedBox(center, ax, ay, az, length, thickness, width)
}

// addCylinder appends a cylinder/frustum between p0 (radius r0) and p1 (radius r1).
func (m *mswfrSubmesh) addCylinder(p0, p1 mswfrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := mswfrSub(p1, p0)
	length := mswfrLen(delta)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mswfrBasis(delta)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mswfrAdd(mswfrScale(u, ca), mswfrScale(v, sa))
		nrm := mswfrNorm(mswfrAdd(radDir, mswfrScale(w, slope)))
		q0 := mswfrAdd(p0, mswfrScale(radDir, r0))
		q1 := mswfrAdd(p1, mswfrScale(radDir, r1))
		ring0[i] = m.addVertex(q0, nrm, t, 0)
		ring1[i] = m.addVertex(q1, nrm, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mswfrScale(w, -1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mswfrAdd(mswfrScale(u, ca), mswfrScale(v, sa))
			q := mswfrAdd(p0, mswfrScale(radDir, r0))
			capVerts[i] = m.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(c0, capVerts[j], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		c1 := m.addVertex(p1, w, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mswfrAdd(mswfrScale(u, ca), mswfrScale(v, sa))
			q := mswfrAdd(p1, mswfrScale(radDir, r1))
			capVerts[i] = m.addVertex(q, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(c1, capVerts[i], capVerts[j])
		}
	}
}

// addSphere appends a UV sphere centered at center with given radius.
func (m *mswfrSubmesh) addSphere(center mswfrVec3, radius float64, stacks, slices int) {
	if radius <= 1e-6 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dir := mswfrVec3{cp * ct, sp, cp * st}
			pos := mswfrAdd(center, mswfrScale(dir, radius))
			grid[i][j] = m.addVertex(pos, dir, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			if i > 0 {
				m.addTri(a, c, b)
			}
			if i < stacks-1 {
				m.addTri(a, d, c)
			}
		}
	}
}

// addTorus appends a closed torus centered at center with ring normal along axis.
func (m *mswfrSubmesh) addTorus(center, axis mswfrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	u, v, w := mswfrBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		fu := float64(i) / float64(majorSegs)
		theta := fu * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mswfrAdd(mswfrScale(u, ct), mswfrScale(v, st))
		ringCenter := mswfrAdd(center, mswfrScale(radDir, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			fv := float64(j) / float64(minorSegs)
			phi := fv * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mswfrAdd(mswfrScale(radDir, cp), mswfrScale(w, sp))
			pos := mswfrAdd(ringCenter, mswfrScale(nrm, minorR))
			grid[i][j] = m.addVertex(pos, nrm, fu, fv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addOvalLink appends an elongated chain link oriented along dir with link plane normal planeN.
func (m *mswfrSubmesh) addOvalLink(center, dir, planeN mswfrVec3, halfLen, halfWid, wireR float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	ax := mswfrNorm(dir)
	az := mswfrNorm(planeN)
	ay := mswfrNorm(mswfrCross(az, ax))
	az = mswfrNorm(mswfrCross(ax, ay))

	tubeSegs := 6
	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		fu := float64(i) / float64(segs)
		theta := fu * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		// Ellipse centerline in (ax, ay) plane.
		cPos := mswfrAdd(center, mswfrAdd(mswfrScale(ax, ct*halfLen), mswfrScale(ay, st*halfWid)))
		// Tangent along ellipse.
		tang := mswfrNorm(mswfrAdd(mswfrScale(ax, -st*halfLen), mswfrScale(ay, ct*halfWid)))
		outRad := mswfrNorm(mswfrCross(tang, az))
		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			fv := float64(j) / float64(tubeSegs)
			phi := fv * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mswfrAdd(mswfrScale(outRad, cp), mswfrScale(az, sp))
			pos := mswfrAdd(cPos, mswfrScale(nrm, wireR))
			grid[i][j] = m.addVertex(pos, nrm, fu, fv)
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addChain generates alternating 90-degree rotated galvanized oval links from p0 to p1.
func (m *mswfrSubmesh) addChain(p0, p1 mswfrVec3, linkPitch, linkWidth, wireR float64) {
	delta := mswfrSub(p1, p0)
	dist := mswfrLen(delta)
	if dist < 1e-4 {
		return
	}
	dir := mswfrNorm(delta)
	u, v, _ := mswfrBasis(dir)
	count := int(math.Round(dist / linkPitch))
	if count < 2 {
		count = 2
	}
	step := dist / float64(count)
	halfLen := step * 0.64
	halfWid := linkWidth * 0.5
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		c := mswfrLerp(p0, p1, t)
		planeN := u
		if i%2 == 1 {
			planeN = v
		}
		m.addOvalLink(c, dir, planeN, halfLen, halfWid, wireR, 10)
	}
}

// ---------------------------------------------------------------------------
// Material buckets
// ---------------------------------------------------------------------------

type mswfrMaterials struct {
	powderSteel     *mswfrSubmesh
	yokeSteel       *mswfrSubmesh
	galvChain       *mswfrSubmesh
	rubberBelt      *mswfrSubmesh
	cedarTimber     *mswfrSubmesh
	slattedWood     *mswfrSubmesh
	cushionFabric   *mswfrSubmesh
	cushionStripe   *mswfrSubmesh
	concreteFooting *mswfrSubmesh
	barkTimber      *mswfrSubmesh
}

func mswfrNewMaterials() *mswfrMaterials {
	return &mswfrMaterials{
		powderSteel:     &mswfrSubmesh{},
		yokeSteel:       &mswfrSubmesh{},
		galvChain:       &mswfrSubmesh{},
		rubberBelt:      &mswfrSubmesh{},
		cedarTimber:     &mswfrSubmesh{},
		slattedWood:     &mswfrSubmesh{},
		cushionFabric:   &mswfrSubmesh{},
		cushionStripe:   &mswfrSubmesh{},
		concreteFooting: &mswfrSubmesh{},
		barkTimber:      &mswfrSubmesh{},
	}
}

// ---------------------------------------------------------------------------
// Style 1: park (Playground Steel A-Frame Swing Set)
// ---------------------------------------------------------------------------

func mswfrBuildPark(mats *mswfrMaterials, opts mswfrOptions, rng *mswfrRNG) {
	w := opts.width
	d := opts.depth
	h := opts.height

	halfW := w * 0.5
	halfD := d * 0.5
	footH := math.Min(0.11, h*0.05)
	footR := math.Min(0.11, math.Min(w, d)*0.055)
	legR := math.Max(0.032, math.Min(0.048, h*0.017))
	beamR := legR * 1.18
	braceR := legR * 0.72

	topY := h - beamR
	// Slight inward splay on A-frame ends for classic playground silhouette.
	splayInset := math.Min(0.18, w*0.06)
	apexHalfW := halfW - splayInset
	if apexHalfW < w*0.32 {
		apexHalfW = w * 0.32
	}

	// 1. Concrete footings, bolted base plates, and A-frame steel legs on left & right sides.
	for _, side := range []float64{-1, 1} {
		apex := mswfrVec3{side * apexHalfW, topY, 0}
		legBaseX := side * halfW

		var legMids [2]mswfrVec3
		for zi, zSign := range []float64{-1, 1} {
			footPos := mswfrVec3{legBaseX, 0, zSign * halfD}
			footTop := mswfrVec3{legBaseX, footH, zSign * halfD}

			// Concrete footing pier grounded cleanly at y = 0.
			mats.concreteFooting.addCylinder(footPos, footTop, footR*1.12, footR*0.95, 14, true, true)
			// Bolted gunmetal base flange plate on top of concrete pier.
			plateTop := mswfrVec3{legBaseX, footH + 0.018, zSign * halfD}
			mats.yokeSteel.addCylinder(footTop, plateTop, footR*0.78, footR*0.78, 12, true, true)
			// 4 galvanized anchor bolts around base plate.
			for bi := 0; bi < 4; bi++ {
				ba := float64(bi)*math.Pi*0.5 + math.Pi*0.25
				bx := legBaseX + math.Cos(ba)*footR*0.56
				bz := zSign*halfD + math.Sin(ba)*footR*0.56
				mats.galvChain.addCylinder(
					mswfrVec3{bx, footH + 0.014, bz},
					mswfrVec3{bx, footH + 0.036, bz},
					0.008, 0.008, 6, false, true,
				)
			}

			// Angled tubular steel A-frame leg.
			legStart := mswfrVec3{legBaseX, footH + 0.012, zSign * halfD}
			mats.powderSteel.addCylinder(legStart, apex, legR, legR, 14, false, false)

			legMids[zi] = mswfrLerp(legStart, apex, 0.46)
		}

		// Horizontal side cross-brace connecting front and rear A-frame legs.
		mats.powderSteel.addCylinder(legMids[0], legMids[1], braceR, braceR, 12, true, true)
		// Welded collar sleeves at cross-brace joints.
		for _, mp := range legMids {
			mats.yokeSteel.addSphere(mp, legR*1.25, 8, 10)
		}

		// Heavy bolted cast-steel apex yoke bracket joining the two legs and top beam.
		yokeW := beamR * 3.8
		yokeH := beamR * 3.1
		yokeD := beamR * 3.4
		mats.yokeSteel.addBox(mswfrVec3{apex.x, apex.y - beamR*0.18, 0}, yokeW, yokeH, yokeD)
		// Leg sockets on the yoke bracket.
		for _, zSign := range []float64{-1, 1} {
			legDir := mswfrNorm(mswfrSub(mswfrVec3{legBaseX, footH, zSign * halfD}, apex))
			sockEnd := mswfrAdd(apex, mswfrScale(legDir, beamR*3.4))
			mats.yokeSteel.addCylinder(apex, sockEnd, legR*1.32, legR*1.24, 12, false, true)
		}
		// Galvanized through-bolts on apex yoke.
		for _, bz := range []float64{-yokeD * 0.34, yokeD * 0.34} {
			mats.galvChain.addCylinder(
				mswfrVec3{apex.x - yokeW*0.56, apex.y - beamR*0.2, bz},
				mswfrVec3{apex.x + yokeW*0.56, apex.y - beamR*0.2, bz},
				0.011, 0.011, 8, true, true,
			)
		}

		// Diagonal knee brace from upper leg inward to top beam.
		kneeLeg := mswfrLerp(mswfrVec3{legBaseX, footH, 0}, apex, 0.72)
		kneeBeam := mswfrVec3{apex.x - side*math.Min(0.42, w*0.13), topY, 0}
		// Connect from both front/rear legs at 78% height to top beam collar.
		_ = kneeLeg
		for _, zSign := range []float64{-1, 1} {
			lp := mswfrLerp(mswfrVec3{legBaseX, footH, zSign * halfD}, apex, 0.80)
			mats.powderSteel.addCylinder(lp, kneeBeam, braceR*0.72, braceR*0.72, 10, true, true)
		}
		mats.yokeSteel.addCylinder(
			mswfrVec3{kneeBeam.x - 0.035, topY, 0},
			mswfrVec3{kneeBeam.x + 0.035, topY, 0},
			beamR*1.25, beamR*1.25, 12, true, true,
		)
	}

	// 2. Top horizontal steel beam with overhanging end-caps.
	overhang := math.Min(0.14, w*0.045)
	beamP0 := mswfrVec3{-apexHalfW - overhang, topY, 0}
	beamP1 := mswfrVec3{apexHalfW + overhang, topY, 0}
	mats.powderSteel.addCylinder(beamP0, beamP1, beamR, beamR, 16, true, true)
	mats.yokeSteel.addSphere(beamP0, beamR*1.04, 8, 12)
	mats.yokeSteel.addSphere(beamP1, beamR*1.04, 8, 12)

	// 3. Swing bays (1..4 seats) with clevis hangers, galvanized chains & curved rubber belt seats.
	usableSpan := (apexHalfW - math.Min(0.45, w*0.15)) * 2.0
	if usableSpan < w*0.40 {
		usableSpan = w * 0.40
	}
	seatCount := opts.seats
	baySpan := usableSpan / float64(seatCount)
	seatW := math.Min(0.44, baySpan*0.56)
	if seatW < 0.24 {
		seatW = 0.24
	}
	seatD := math.Min(0.16, d*0.09)
	seatThick := 0.016

	pivotY := topY - beamR*1.55
	seatRestY := math.Max(0.46, h*0.23)
	if seatRestY > pivotY-0.55 {
		seatRestY = pivotY - 0.55
	}
	baseSwingRad := opts.swing * math.Pi / 180.0

	for s := 0; s < seatCount; s++ {
		cx := -usableSpan*0.5 + (float64(s)+0.5)*baySpan
		// Subtle deterministic per-seat micro-offset when multiple seats exist.
		microDeg := 0.0
		if seatCount > 1 {
			microDeg = rng.rangeF(-1.2, 1.2)
		}
		swingRad := baseSwingRad + microDeg*math.Pi/180.0
		if swingRad < mswfrMinSwing*math.Pi/180.0 {
			swingRad = mswfrMinSwing * math.Pi / 180.0
		}
		if swingRad > mswfrMaxSwing*math.Pi/180.0 {
			swingRad = mswfrMaxSwing * math.Pi / 180.0
		}

		// Two chain attachment X positions slightly wider than seat width for gentle V-taper.
		topChainOff := seatW*0.5 + 0.03
		seatChainOff := seatW * 0.5

		for _, xSign := range []float64{-1, 1} {
			hx := cx + xSign*topChainOff
			// Heavy-duty clevis hanger clamp around top beam.
			mats.yokeSteel.addCylinder(
				mswfrVec3{hx - 0.024, topY, 0},
				mswfrVec3{hx + 0.024, topY, 0},
				beamR*1.28, beamR*1.28, 12, true, true,
			)
			// Hanging clevis tab underneath clamp.
			mats.yokeSteel.addBox(mswfrVec3{hx, topY - beamR*1.22, 0}, 0.032, beamR*0.95, 0.042)
			// Pivot bolt & shackle ring.
			mats.galvChain.addCylinder(
				mswfrVec3{hx - 0.024, pivotY, 0},
				mswfrVec3{hx + 0.024, pivotY, 0},
				0.008, 0.008, 8, true, true,
			)
			mats.galvChain.addTorus(mswfrVec3{hx, pivotY - 0.022, 0}, mswfrVec3{0, 0, 1}, 0.020, 0.0055, 10, 6)

			// Chain bottom end before swing deflection.
			chainTop := mswfrVec3{hx, pivotY - 0.035, 0}
			seatEndRest := mswfrVec3{cx + xSign*seatChainOff, seatRestY + 0.055, 0}
			chainBot := mswfrSwingPoint(seatEndRest, pivotY, 0, swingRad)

			// Linked galvanized chain.
			mats.galvChain.addChain(chainTop, chainBot, 0.048, 0.024, 0.0052)

			// Triangular steel bracket connecting chain to rubber belt seat.
			brBotRest := mswfrVec3{cx + xSign*seatChainOff, seatRestY + 0.012, 0}
			brBot := mswfrSwingPoint(brBotRest, pivotY, 0, swingRad)
			mats.galvChain.addCylinder(chainBot, brBot, 0.009, 0.012, 8, true, true)
			// Riveted metal end-plate clamping the rubber belt.
			plateCenter := mswfrSwingPoint(mswfrVec3{cx + xSign*(seatChainOff-0.018), seatRestY + 0.008, 0}, pivotY, 0, swingRad)
			plateAy := mswfrSwingDir(mswfrVec3{0, 1, 0}, swingRad)
			plateAz := mswfrSwingDir(mswfrVec3{0, 0, 1}, swingRad)
			mats.galvChain.addOrientedBox(plateCenter, mswfrVec3{1, 0, 0}, plateAy, plateAz, 0.042, seatThick+0.008, seatD*0.92)
		}

		// Flexible curved rubber belt seat (7-segment catenary dip along X).
		segs := 7
		dip := 0.036
		for i := 0; i < segs; i++ {
			t0 := float64(i)/float64(segs)*2.0 - 1.0
			t1 := float64(i+1)/float64(segs)*2.0 - 1.0
			tm := (t0 + t1) * 0.5

			x0 := cx + t0*seatChainOff
			x1 := cx + t1*seatChainOff
			y0 := seatRestY - dip*(1.0-t0*t0)
			y1 := seatRestY - dip*(1.0-t1*t1)
			xm := (x0 + x1) * 0.5
			ym := (y0 + y1) * 0.5

			segLen := math.Hypot(x1-x0, y1-y0) * 1.04
			segAxRest := mswfrNorm(mswfrVec3{x1 - x0, y1 - y0, 0})
			segAzRest := mswfrVec3{0, 0, 1}
			segAyRest := mswfrNorm(mswfrCross(segAzRest, segAxRest))
			_ = tm

			pos := mswfrSwingPoint(mswfrVec3{xm, ym, 0}, pivotY, 0, swingRad)
			ax := mswfrSwingDir(segAxRest, swingRad)
			ay := mswfrSwingDir(segAyRest, swingRad)
			az := mswfrSwingDir(segAzRest, swingRad)

			mats.rubberBelt.addOrientedBox(pos, ax, ay, az, segLen, seatThick, seatD)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: porch (Garden Timber Porch Swing Arbor)
// ---------------------------------------------------------------------------

func mswfrBuildPorch(mats *mswfrMaterials, opts mswfrOptions, rng *mswfrRNG) {
	w := opts.width
	d := opts.depth
	h := opts.height

	halfW := w * 0.5
	halfD := d * 0.5

	postW := math.Max(0.085, math.Min(0.13, w*0.038))
	footH := math.Min(0.11, h*0.05)
	footW := postW * 1.85

	pergolaH := math.Min(0.24, h*0.10)
	headerY := h - pergolaH
	headerH := postW * 1.35
	headerThick := postW * 0.62

	// Slight inward taper for sturdy cedar A-frame posts.
	topHalfW := halfW - math.Min(0.16, w*0.05)
	topHalfD := math.Min(0.26, halfD*0.26)
	overhangX := math.Min(0.32, w*0.10)

	// 1. Concrete piers, dark steel post shoes, cedar A-frame posts, tie-beams & knee braces.
	for _, side := range []float64{-1, 1} {
		baseX := side * halfW
		topX := side * topHalfW
		var midPosts [2]mswfrVec3
		var upperPosts [2]mswfrVec3

		for zi, zSign := range []float64{-1, 1} {
			baseZ := zSign * halfD
			topZ := zSign * topHalfD

			// Concrete pier block grounded at y = 0.
			mats.concreteFooting.addBox(mswfrVec3{baseX, footH * 0.5, baseZ}, footW, footH, footW)
			// Dark gunmetal steel post-base anchor shoe.
			mats.yokeSteel.addBox(mswfrVec3{baseX, footH + 0.045, baseZ}, postW*1.16, 0.09, postW*1.16)

			// Sloping square cedar A-frame post.
			p0 := mswfrVec3{baseX, footH + 0.02, baseZ}
			p1 := mswfrVec3{topX, headerY + headerH*0.2, topZ}
			mats.cedarTimber.addBeam(p0, p1, postW, postW, mswfrVec3{1, 0, 0})

			midPosts[zi] = mswfrLerp(p0, p1, 0.44)
			upperPosts[zi] = mswfrLerp(p0, p1, 0.78)
		}

		// Lower and upper horizontal cedar side tie-beams.
		mats.cedarTimber.addBeam(midPosts[0], midPosts[1], postW*0.68, postW*0.85, mswfrVec3{0, 1, 0})
		mats.cedarTimber.addBeam(upperPosts[0], upperPosts[1], postW*0.72, postW*0.95, mswfrVec3{0, 1, 0})

		// Decorative vertical lattice pickets between the two side tie-beams.
		for pi := 0; pi < 3; pi++ {
			t := float64(pi+1) / 4.0
			lp := mswfrLerp(midPosts[0], midPosts[1], t)
			up := mswfrLerp(upperPosts[0], upperPosts[1], t)
			mats.slattedWood.addBeam(lp, up, postW*0.28, postW*0.28, mswfrVec3{1, 0, 0})
		}

		// Diagonal timber knee braces into the top header beam.
		for _, zSign := range []float64{-1, 1} {
			braceStart := mswfrLerp(mswfrVec3{baseX, footH, zSign * halfD}, mswfrVec3{topX, headerY, zSign * topHalfD}, 0.72)
			braceEnd := mswfrVec3{topX - side*math.Min(0.45, w*0.15), headerY - headerH*0.15, zSign * topHalfD}
			mats.cedarTimber.addBeam(braceStart, braceEnd, postW*0.58, postW*0.62, mswfrVec3{0, 1, 0})
		}

		// Dark steel carriage-bolt gusset plates at upper A-frame junction.
		mats.yokeSteel.addBox(mswfrVec3{topX, headerY, 0}, postW*1.25, headerH*0.75, topHalfD*2.0+postW*0.6)
	}

	// 2. Double cedar header beams & slatted pergola rafters on top.
	headerSpan := (topHalfW + overhangX) * 2.0
	for _, zSign := range []float64{-1, 1} {
		hz := zSign * (topHalfD + postW*0.55)
		mats.cedarTimber.addBox(mswfrVec3{0, headerY, hz}, headerSpan, headerH, headerThick)
	}
	// Central load-bearing cedar beam for the swing eye-bolts.
	mats.cedarTimber.addBox(mswfrVec3{0, headerY, 0}, headerSpan*0.96, headerH*1.05, postW*0.95)

	// Slatted pergola transverse rafters resting on the header beams.
	rafterD := math.Min(d*0.68, topHalfD*2.0+0.68)
	rafterH := math.Max(0.055, pergolaH*0.52)
	rafterW := math.Max(0.036, postW*0.42)
	rafterY := headerY + headerH*0.5 + rafterH*0.5
	rafterCount := 7 + int(math.Round(w*1.2))
	if rafterCount < 7 {
		rafterCount = 7
	}
	if rafterCount > 15 {
		rafterCount = 15
	}
	for i := 0; i < rafterCount; i++ {
		t := float64(i) / float64(rafterCount-1)
		rx := -headerSpan*0.48 + t*headerSpan*0.96
		// Subtle deterministic wood thickness variation.
		rw := rafterW * rng.rangeF(0.96, 1.04)
		mats.cedarTimber.addBox(mswfrVec3{rx, rafterY, 0}, rw, rafterH, rafterD)
	}
	// Top longitudinal pergola purlin slats.
	purlinH := math.Max(0.025, pergolaH*0.22)
	purlinY := rafterY + rafterH*0.5 + purlinH*0.5
	for _, zp := range []float64{-0.38, -0.13, 0.13, 0.38} {
		mats.slattedWood.addBox(mswfrVec3{0, purlinY, zp * rafterD}, headerSpan*0.94, purlinH, rafterW*0.85)
	}

	// 3. Hanging wooden porch bench swing with Y-harness chains & tufted striped cushion.
	benchW := math.Min(w*0.58, 1.65)
	if benchW < 0.90 {
		benchW = math.Max(0.65, w*0.56)
	}
	benchD := math.Min(d*0.34, 0.62)
	if benchD < 0.42 {
		benchD = 0.42
	}
	backH := math.Min(0.56, h*0.23)

	pivotY := headerY - headerH*0.52
	seatY := math.Max(0.48, h*0.22)
	if seatY > pivotY-0.75 {
		seatY = pivotY - 0.75
	}
	swingRad := opts.swing * math.Pi / 180.0

	// Helper to transform bench-local points by swingRad around (x, pivotY, 0).
	xform := func(p mswfrVec3) mswfrVec3 {
		return mswfrSwingPoint(p, pivotY, 0, swingRad)
	}
	dirX := mswfrVec3{1, 0, 0}
	dirY := mswfrSwingDir(mswfrVec3{0, 1, 0}, swingRad)
	dirZ := mswfrSwingDir(mswfrVec3{0, 0, 1}, swingRad)

	// Eye-bolts & Y-harness galvanized chains on left and right sides of the bench.
	harnessTopX := benchW*0.5 + 0.05
	ySplitY := seatY + backH*0.95
	for _, side := range []float64{-1, 1} {
		hx := side * harnessTopX
		// Top steel mounting plate & eye-bolt under central header beam.
		mats.yokeSteel.addBox(mswfrVec3{hx, headerY - headerH*0.52, 0}, 0.075, 0.022, 0.075)
		mats.galvChain.addCylinder(
			mswfrVec3{hx, headerY - headerH*0.52, 0},
			mswfrVec3{hx, pivotY - 0.025, 0},
			0.009, 0.009, 8, false, true,
		)
		mats.galvChain.addTorus(mswfrVec3{hx, pivotY - 0.032, 0}, mswfrVec3{0, 0, 1}, 0.020, 0.0055, 10, 6)

		chainTop := mswfrVec3{hx, pivotY - 0.044, 0}
		splitPt := xform(mswfrVec3{hx, ySplitY, 0})
		// Upper single chain from eye-bolt down to Y-ring.
		mats.galvChain.addChain(chainTop, splitPt, 0.046, 0.024, 0.005)
		mats.galvChain.addTorus(splitPt, dirX, 0.022, 0.0055, 10, 6)

		// Front and rear lower chains forming Y-harness to armrest brackets.
		frontAttach := xform(mswfrVec3{side * (benchW*0.5 + 0.015), seatY + 0.24, benchD * 0.42})
		rearAttach := xform(mswfrVec3{side * (benchW*0.5 + 0.015), seatY + backH*0.72, -benchD * 0.42})
		mats.galvChain.addChain(splitPt, frontAttach, 0.044, 0.022, 0.0046)
		mats.galvChain.addChain(splitPt, rearAttach, 0.044, 0.022, 0.0046)

		// Hardware shackles at bench attachment points.
		mats.yokeSteel.addSphere(frontAttach, 0.016, 6, 8)
		mats.yokeSteel.addSphere(rearAttach, 0.016, 6, 8)
	}

	// Under-seat structural cedar frame rails.
	mats.cedarTimber.addOrientedBox(xform(mswfrVec3{0, seatY - 0.028, benchD * 0.42}), dirX, dirY, dirZ, benchW, 0.055, 0.048)
	mats.cedarTimber.addOrientedBox(xform(mswfrVec3{0, seatY - 0.028, -benchD * 0.42}), dirX, dirY, dirZ, benchW, 0.055, 0.048)
	for _, xFrac := range []float64{-0.48, 0.0, 0.48} {
		mats.cedarTimber.addOrientedBox(xform(mswfrVec3{xFrac * benchW, seatY - 0.028, 0}), dirX, dirY, dirZ, 0.048, 0.052, benchD*0.92)
	}

	// Slatted honey-cedar bench seat planks.
	seatSlats := 6
	slatPitch := (benchD * 0.90) / float64(seatSlats)
	for i := 0; i < seatSlats; i++ {
		sz := -benchD*0.45 + (float64(i)+0.5)*slatPitch
		mats.slattedWood.addOrientedBox(xform(mswfrVec3{0, seatY + 0.008, sz}), dirX, dirY, dirZ, benchW-0.04, 0.022, slatPitch*0.78)
	}

	// Reclined backrest frame (tilted back 12 degrees) with vertical wooden slats & top crown rail.
	backTilt := 12.0 * math.Pi / 180.0
	bDirY := mswfrSwingDir(mswfrVec3{0, math.Cos(backTilt), -math.Sin(backTilt)}, swingRad)
	bDirZ := mswfrSwingDir(mswfrVec3{0, math.Sin(backTilt), math.Cos(backTilt)}, swingRad)

	backPt := func(lx, ly, lz float64) mswfrVec3 {
		// Origin at rear edge of seat.
		ry := ly*math.Cos(backTilt) + lz*math.Sin(backTilt)
		rz := -ly*math.Sin(backTilt) + lz*math.Cos(backTilt)
		return xform(mswfrVec3{lx, seatY + ry, -benchD*0.44 + rz})
	}

	// Side backrest stiles & top/bottom rails.
	for _, side := range []float64{-1, 1} {
		mats.cedarTimber.addOrientedBox(backPt(side*(benchW*0.5-0.028), backH*0.5, 0), dirX, bDirY, bDirZ, 0.052, backH, 0.042)
	}
	mats.cedarTimber.addOrientedBox(backPt(0, backH-0.028, 0), dirX, bDirY, bDirZ, benchW, 0.058, 0.044)
	mats.cedarTimber.addOrientedBox(backPt(0, 0.055, 0), dirX, bDirY, bDirZ, benchW-0.06, 0.044, 0.038)

	// Vertical backrest slats.
	backSlats := 11
	for i := 0; i < backSlats; i++ {
		t := float64(i+1) / float64(backSlats+1)
		bx := (t - 0.5) * (benchW - 0.14)
		mats.slattedWood.addOrientedBox(backPt(bx, backH*0.50, 0), dirX, bDirY, bDirZ, 0.046, backH-0.12, 0.020)
	}

	// Left and right armrests with front support posts & side spindles.
	armY := seatY + 0.23
	for _, side := range []float64{-1, 1} {
		ax := side * (benchW*0.5 - 0.022)
		mats.slattedWood.addOrientedBox(xform(mswfrVec3{ax, armY, 0.02}), dirX, dirY, dirZ, 0.068, 0.032, benchD*0.92)
		mats.cedarTimber.addOrientedBox(xform(mswfrVec3{ax, seatY + 0.115, benchD * 0.40}), dirX, dirY, dirZ, 0.046, 0.22, 0.046)
		// Side armrest spindles.
		for _, zf := range []float64{-0.18, 0.02, 0.20} {
			mats.slattedWood.addOrientedBox(xform(mswfrVec3{ax, seatY + 0.115, zf * benchD}), dirX, dirY, dirZ, 0.024, 0.20, 0.024)
		}
	}

	// Tufted striped seat & backrest cushions.
	cushW := benchW - 0.14
	cushD := benchD * 0.78
	cushH := 0.072
	mats.cushionFabric.addOrientedBox(xform(mswfrVec3{0, seatY + 0.020 + cushH*0.5, 0.04}), dirX, dirY, dirZ, cushW, cushH, cushD)

	// Contrasting woven accent stripes & tufted buttons along seat cushion.
	stripeCount := 5
	for i := 0; i < stripeCount; i++ {
		sx := -cushW*0.38 + float64(i)*(cushW*0.76/float64(stripeCount-1))
		mats.cushionStripe.addOrientedBox(xform(mswfrVec3{sx, seatY + 0.020 + cushH*0.5, 0.04}), dirX, dirY, dirZ, 0.036, cushH+0.006, cushD+0.004)
		// Tufted button on top surface.
		mats.cushionStripe.addSphere(xform(mswfrVec3{sx, seatY + 0.020 + cushH + 0.004, 0.04}), 0.014, 6, 8)
	}

	// Backrest cushion with stripes.
	backCushH := backH * 0.64
	backCushT := 0.056
	mats.cushionFabric.addOrientedBox(backPt(0, 0.09+backCushH*0.5, 0.048), dirX, bDirY, bDirZ, cushW*0.96, backCushH, backCushT)
	for i := 0; i < stripeCount; i++ {
		sx := -cushW*0.36 + float64(i)*(cushW*0.72/float64(stripeCount-1))
		mats.cushionStripe.addOrientedBox(backPt(sx, 0.09+backCushH*0.5, 0.048), dirX, bDirY, bDirZ, 0.034, backCushH+0.005, backCushT+0.005)
	}
}

// ---------------------------------------------------------------------------
// Style 3: tire (Rustic Heavy-Timber Tire-Swing Stand)
// ---------------------------------------------------------------------------

func mswfrBuildTire(mats *mswfrMaterials, opts mswfrOptions, rng *mswfrRNG) {
	w := opts.width
	d := opts.depth
	h := opts.height

	halfW := w * 0.5
	halfD := d * 0.5

	logR := math.Max(0.055, math.Min(0.088, math.Min(w, h)*0.030))
	ridgeR := logR * 1.15
	footH := math.Min(0.12, h*0.05)
	footR := logR * 1.95

	topY := h - ridgeR
	apexHalfW := halfW - math.Min(0.24, w*0.08)
	if apexHalfW < w*0.30 {
		apexHalfW = w * 0.30
	}

	// 1. Concrete footings, rustic heavy-timber A-frame logs, cross-bars & iron gussets.
	for _, side := range []float64{-1, 1} {
		apex := mswfrVec3{side * apexHalfW, topY, 0}
		baseX := side * halfW
		var legMids [2]mswfrVec3

		for zi, zSign := range []float64{-1, 1} {
			footPos := mswfrVec3{baseX, 0, zSign * halfD}
			footTop := mswfrVec3{baseX, footH, zSign * halfD}

			// Heavy cast concrete footing pier grounded at y = 0.
			mats.concreteFooting.addCylinder(footPos, footTop, footR*1.10, footR*0.96, 12, true, true)
			// Forged iron anchor strap collar around log base.
			mats.yokeSteel.addCylinder(
				mswfrVec3{baseX, footH - 0.005, zSign * halfD},
				mswfrVec3{baseX, footH + 0.09, zSign * halfD},
				logR*1.16, logR*1.14, 12, true, true,
			)

			// Heavy rustic timber A-frame log (slight natural taper from base to apex).
			legStart := mswfrVec3{baseX, footH + 0.01, zSign * halfD}
			// Extend slightly past apex for traditional crossed-log timber framing.
			legDir := mswfrNorm(mswfrSub(apex, legStart))
			legTip := mswfrAdd(apex, mswfrScale(legDir, logR*1.6))
			mats.cedarTimber.addCylinder(legStart, legTip, logR*1.06, logR*0.92, 12, false, true)
			// Bark-toned log end cap disk.
			mats.barkTimber.addCylinder(
				mswfrAdd(apex, mswfrScale(legDir, logR*1.45)),
				mswfrAdd(apex, mswfrScale(legDir, logR*1.64)),
				logR*0.91, logR*0.86, 12, false, true,
			)

			legMids[zi] = mswfrLerp(legStart, apex, 0.42)
		}

		// Rustic timber horizontal cross-bar with overhanging log ends.
		crossDir := mswfrNorm(mswfrSub(legMids[1], legMids[0]))
		crossP0 := mswfrSub(legMids[0], mswfrScale(crossDir, logR*1.4))
		crossP1 := mswfrAdd(legMids[1], mswfrScale(crossDir, logR*1.4))
		mats.barkTimber.addCylinder(crossP0, crossP1, logR*0.72, logR*0.72, 10, true, true)

		// Bolted black iron gusset plates & lag bolts at apex.
		mats.yokeSteel.addBox(mswfrVec3{apex.x, apex.y - ridgeR*0.35, 0}, logR*2.8, logR*2.4, logR*2.6)
		for _, bz := range []float64{-logR * 0.9, logR * 0.9} {
			mats.galvChain.addCylinder(
				mswfrVec3{apex.x - logR*1.55, apex.y - ridgeR*0.35, bz},
				mswfrVec3{apex.x + logR*1.55, apex.y - ridgeR*0.35, bz},
				0.012, 0.012, 8, true, true,
			)
		}

		// Diagonal rustic log knee braces from upper legs to central ridge beam.
		kneeTarget := mswfrVec3{apex.x - side*math.Min(0.55, w*0.18), topY, 0}
		for _, zSign := range []float64{-1, 1} {
			lp := mswfrLerp(mswfrVec3{baseX, footH, zSign * halfD}, apex, 0.72)
			mats.barkTimber.addCylinder(lp, kneeTarget, logR*0.64, logR*0.62, 10, true, true)
		}
		// Iron collar strap where knee braces meet ridge beam.
		mats.yokeSteel.addCylinder(
			mswfrVec3{kneeTarget.x - 0.045, topY, 0},
			mswfrVec3{kneeTarget.x + 0.045, topY, 0},
			ridgeR*1.16, ridgeR*1.16, 12, true, true,
		)
	}

	// 2. Heavy timber ridge beam spanning the top with overhanging chamfered ends.
	overhang := math.Min(0.28, w*0.09)
	ridgeP0 := mswfrVec3{-apexHalfW - overhang, topY, 0}
	ridgeP1 := mswfrVec3{apexHalfW + overhang, topY, 0}
	mats.cedarTimber.addCylinder(ridgeP0, ridgeP1, ridgeR, ridgeR, 14, true, true)
	mats.barkTimber.addCylinder(ridgeP0, mswfrVec3{ridgeP0.x + 0.04, topY, 0}, ridgeR*0.98, ridgeR*1.02, 14, true, false)
	mats.barkTimber.addCylinder(mswfrVec3{ridgeP1.x - 0.04, topY, 0}, ridgeP1, ridgeR*1.02, ridgeR*0.98, 14, false, true)

	// 3. Central 360-degree forged steel swivel hanger assembly.
	mats.yokeSteel.addCylinder(
		mswfrVec3{-0.065, topY, 0},
		mswfrVec3{0.065, topY, 0},
		ridgeR*1.20, ridgeR*1.20, 14, true, true,
	)
	pivotY := topY - ridgeR*1.45
	mats.yokeSteel.addBox(mswfrVec3{0, topY - ridgeR*1.05, 0}, 0.09, ridgeR*0.95, 0.09)
	mats.galvChain.addCylinder(
		mswfrVec3{0, topY - ridgeR*1.10, 0},
		mswfrVec3{0, pivotY - 0.02, 0},
		0.016, 0.016, 10, false, true,
	)
	mats.galvChain.addSphere(mswfrVec3{0, pivotY - 0.025, 0}, 0.024, 8, 10)
	// Forged master swivel ring where the 3 chains converge.
	swivelRingCenter := mswfrVec3{0, pivotY - 0.055, 0}
	mats.galvChain.addTorus(swivelRingCenter, mswfrVec3{0, 0, 1}, 0.032, 0.0075, 12, 6)

	// 4. Horizontal treaded rubber tire suspended by 3 converging galvanized chains.
	tireMajorR := math.Min(0.32, math.Min(w, d)*0.16)
	if tireMajorR < 0.18 {
		tireMajorR = 0.18
	}
	tireMinorR := tireMajorR * 0.36
	tireRestY := math.Max(0.52, h*0.24)
	if tireRestY > pivotY-0.65 {
		tireRestY = pivotY - 0.65
	}
	swingRad := opts.swing * math.Pi / 180.0
	yawOffset := rng.rangeF(0, 2*math.Pi/3.0)

	xform := func(p mswfrVec3) mswfrVec3 {
		return mswfrSwingPoint(p, pivotY, 0, swingRad)
	}
	tireCenter := xform(mswfrVec3{0, tireRestY, 0})
	tireAxis := mswfrSwingDir(mswfrVec3{0, 1, 0}, swingRad)
	tireDirX := mswfrVec3{1, 0, 0}
	tireDirZ := mswfrSwingDir(mswfrVec3{0, 0, 1}, swingRad)

	// Main sculpted rubber torus tire body.
	mats.rubberBelt.addTorus(tireCenter, tireAxis, tireMajorR, tireMinorR, 28, 14)

	// Recessed bead lips on upper & lower inner rim edges.
	for _, ySign := range []float64{-1, 1} {
		lipCenter := mswfrAdd(tireCenter, mswfrScale(tireAxis, ySign*tireMinorR*0.62))
		mats.rubberBelt.addTorus(lipCenter, tireAxis, tireMajorR-tireMinorR*0.72, tireMinorR*0.24, 24, 8)
	}

	// Lugged outer tire tread blocks around perimeter.
	treadCount := 24
	outerR := tireMajorR + tireMinorR*0.92
	for i := 0; i < treadCount; i++ {
		ang := float64(i)/float64(treadCount)*2*math.Pi + yawOffset
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mswfrAdd(mswfrScale(tireDirX, ca), mswfrScale(tireDirZ, sa))
		tangDir := mswfrAdd(mswfrScale(tireDirX, -sa), mswfrScale(tireDirZ, ca))

		// Alternating staggered upper/lower chevron tread lugs.
		for _, row := range []float64{-0.36, 0.36} {
			lugPos := mswfrAdd(tireCenter, mswfrAdd(mswfrScale(radDir, outerR), mswfrScale(tireAxis, row*tireMinorR)))
			mats.rubberBelt.addOrientedBox(lugPos, radDir, tireAxis, tangDir, tireMinorR*0.22, tireMinorR*0.58, (2*math.Pi*outerR/float64(treadCount))*0.56)
		}
	}

	// 3 symmetrically spaced galvanized eye-bolts & converging chains at 120 degrees.
	chainStart := mswfrVec3{0, pivotY - 0.080, 0}
	eyeBoltR := tireMajorR * 0.92
	for i := 0; i < 3; i++ {
		ang := yawOffset + float64(i)*(2*math.Pi/3.0)
		ex := math.Cos(ang) * eyeBoltR
		ez := math.Sin(ang) * eyeBoltR

		boltBaseRest := mswfrVec3{ex, tireRestY + tireMinorR*0.86, ez}
		boltTopRest := mswfrVec3{ex, tireRestY + tireMinorR*1.28, ez}
		boltBase := xform(boltBaseRest)
		boltTop := xform(boltTopRest)

		// Washer & eye-bolt on upper tire sidewall.
		mats.galvChain.addCylinder(boltBase, mswfrLerp(boltBase, boltTop, 0.25), 0.024, 0.024, 10, true, true)
		mats.galvChain.addCylinder(boltBase, boltTop, 0.009, 0.009, 8, false, true)
		mats.galvChain.addTorus(boltTop, mswfrNorm(mswfrSub(boltTop, tireCenter)), 0.018, 0.005, 10, 6)

		// Converging galvanized chain from master swivel ring to tire eye-bolt.
		mats.galvChain.addChain(chainStart, boltTop, 0.048, 0.024, 0.0052)
	}
}

// ---------------------------------------------------------------------------
// Scene assembly & GLB export
// ---------------------------------------------------------------------------

func mswfrBuildScene(opts mswfrOptions) (*scenemodel.Built, mswfrReport, error) {
	mats := mswfrNewMaterials()
	rng := mswfrNewRNG(opts.seed)

	switch opts.style {
	case "park":
		mswfrBuildPark(mats, opts, rng)
	case "porch":
		mswfrBuildPorch(mats, opts, rng)
	case "tire":
		mswfrBuildTire(mats, opts, rng)
	default:
		return nil, mswfrReport{}, fmt.Errorf("gen mesh swingframe: unsupported style %q", opts.style)
	}

	// Deterministic subtle powder-coat steel hue choice for park style based on seed.
	steelColor := math3d.Vec4{X: 0.14, Y: 0.36, Z: 0.24, W: 1.0}
	switch ((opts.seed % 3) + 3) % 3 {
	case 0:
		steelColor = math3d.Vec4{X: 0.14, Y: 0.36, Z: 0.24, W: 1.0} // classic park forest green
	case 1:
		steelColor = math3d.Vec4{X: 0.14, Y: 0.31, Z: 0.56, W: 1.0} // playground cobalt blue
	case 2:
		steelColor = math3d.Vec4{X: 0.66, Y: 0.16, Z: 0.15, W: 1.0} // heritage red
	}

	type mswfrMatDef struct {
		sub *mswfrSubmesh
		mat scenemodel.Material
	}
	matDefs := []mswfrMatDef{
		{
			sub: mats.powderSteel,
			mat: scenemodel.Material{
				Name:      "swing_powder_steel",
				BaseColor: steelColor,
				Roughness: 0.38,
				Metallic:  0.35,
			},
		},
		{
			sub: mats.yokeSteel,
			mat: scenemodel.Material{
				Name:      "swing_yoke_steel",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.80,
			},
		},
		{
			sub: mats.galvChain,
			mat: scenemodel.Material{
				Name:      "swing_galv_chain",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.rubberBelt,
			mat: scenemodel.Material{
				Name:      "swing_rubber_belt",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.10, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.cedarTimber,
			mat: scenemodel.Material{
				Name:      "swing_cedar_timber",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.27, Z: 0.14, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.slattedWood,
			mat: scenemodel.Material{
				Name:      "swing_slatted_wood",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.40, Z: 0.21, W: 1.0},
				Roughness: 0.64,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.cushionFabric,
			mat: scenemodel.Material{
				Name:      "swing_cushion_fabric",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.83, Z: 0.74, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.cushionStripe,
			mat: scenemodel.Material{
				Name:      "swing_cushion_stripe",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.30, Z: 0.44, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.concreteFooting,
			mat: scenemodel.Material{
				Name:      "swing_concrete_footing",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.57, Z: 0.54, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barkTimber,
			mat: scenemodel.Material{
				Name:      "swing_bark_timber",
				BaseColor: math3d.Vec4{X: 0.32, Y: 0.20, Z: 0.12, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
	}

	root := scene3d.NewNode("main")
	nodeName := "swingframe_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mswfrReport{}, fmt.Errorf("gen mesh swingframe: build scene graph: %w", err)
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

	rep := mswfrReport{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Seats:     opts.seats,
		Swing:     opts.swing,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mswfrCleanVec3(bMin),
		BoundsMax: mswfrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mswfrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mswfrWriteGLB(outPath string, opts mswfrOptions) (mswfrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mswfrReport{}, errors.New("gen mesh swingframe: output path is required")
	}

	built, rep, err := mswfrBuildScene(opts)
	if err != nil {
		return mswfrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mswfrReport{}, fmt.Errorf("gen mesh swingframe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mswfrReport{}, fmt.Errorf("gen mesh swingframe: mkdir: %w", err)
	}
	if err := mswfrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mswfrReport{}, fmt.Errorf("gen mesh swingframe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mswfrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshswingframe-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
